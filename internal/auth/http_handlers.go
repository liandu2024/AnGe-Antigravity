package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// AuthModeAccountsV2 advertises the v2.0.0 multi-user account auth mode on /api/v1/version & /api/v1/auth/status.
	AuthModeAccountsV2 = "accounts_v2"
	// MinClientVersionV2 is returned on 410 Gone pairing endpoints and status probes.
	MinClientVersionV2 = "2.0.0"
)

// AssignableProjectItem represents a project discovered on local or Hub nodes for admin RBAC assignment.
type AssignableProjectItem struct {
	ProjectKey string   `json:"project_key"`
	NodeID     string   `json:"node_id"`
	NodeName   string   `json:"node_name"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	URI        string   `json:"uri,omitempty"`
	RootPaths  []string `json:"root_paths,omitempty"`
	Engines    []string `json:"engines"` // ["antigravity"], ["chatgpt"], or ["antigravity", "chatgpt"]
}

// AccountHandler serves all unified v2.0.0 authentication, session, user RBAC, OIDC, and CLI recovery HTTP APIs.
type AccountHandler struct {
	mu       sync.RWMutex
	users    *UsersStore
	sessions *SessionStore
	oidcMgr  *OIDCManager
	limiter  *RateLimiter
	version  string

	getPublicURL           func() string
	getEnabledEngines      func() EngineRuntimeConfig
	workbenchEngines       func() EngineRuntimeConfig
	getGatewayIdentity     func() (id, name string)
	listAssignableProjects func(ctx context.Context) ([]AssignableProjectItem, error)
	onUserACLChanged       func(userID string, disabled bool)
}

// NewAccountHandler creates a unified AccountHandler backed by UsersStore and SessionStore.
func NewAccountHandler(users *UsersStore, sessions *SessionStore, version string) *AccountHandler {
	return &AccountHandler{
		users:    users,
		sessions: sessions,
		oidcMgr:  NewOIDCManager(),
		limiter:  NewRateLimiter(),
		version:  strings.TrimSpace(version),
	}
}

// Close releases background rate limiter goroutines.
func (h *AccountHandler) Close() {
	if h != nil && h.limiter != nil {
		h.limiter.Close()
	}
}

// Users returns the underlying UsersStore.
func (h *AccountHandler) Users() *UsersStore { return h.users }

// Sessions returns the underlying SessionStore.
func (h *AccountHandler) Sessions() *SessionStore { return h.sessions }

// OIDC returns the underlying OIDCManager.
func (h *AccountHandler) OIDC() *OIDCManager { return h.oidcMgr }

// SetHooks attaches runtime callbacks for gateway identity, enabled engines, public URL, assignable projects, and ACL changes.
func (h *AccountHandler) SetHooks(
	getPublicURL func() string,
	getEnabledEngines func() EngineRuntimeConfig,
	getGatewayIdentity func() (id, name string),
	listAssignableProjects func(ctx context.Context) ([]AssignableProjectItem, error),
	onUserACLChanged func(userID string, disabled bool),
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.getPublicURL = getPublicURL
	h.getEnabledEngines = getEnabledEngines
	h.getGatewayIdentity = getGatewayIdentity
	h.listAssignableProjects = listAssignableProjects
	h.onUserACLChanged = onUserACLChanged
}

func (h *AccountHandler) publicURL() string {
	h.mu.RLock()
	fn := h.getPublicURL
	h.mu.RUnlock()
	if fn != nil {
		return strings.TrimRight(strings.TrimSpace(fn()), "/")
	}
	return ""
}

// SetWorkbenchEngines supplies local and remote capabilities from the same
// resolver used by workbench entry pages.
func (h *AccountHandler) SetWorkbenchEngines(resolve func() EngineRuntimeConfig) {
	h.mu.Lock()
	h.workbenchEngines = resolve
	h.mu.Unlock()
}

func (h *AccountHandler) enabledEngines() EngineRuntimeConfig {
	h.mu.RLock()
	// Refreshing local runtime hooks must not discard the Hub resolver.
	fn := h.workbenchEngines
	if fn == nil {
		fn = h.getEnabledEngines
	}
	h.mu.RUnlock()
	if fn != nil {
		return fn()
	}
	rt, _, _, _ := NormalizeEngineConfig(AdminConsoleConfig{}, true)
	return rt
}

func (h *AccountHandler) gatewayIdentity() (string, string) {
	h.mu.RLock()
	fn := h.getGatewayIdentity
	h.mu.RUnlock()
	if fn != nil {
		return fn()
	}
	return "", ""
}

// SetSessionCookie writes the unified HttpOnly agy_sess cookie.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   IsHTTPSRequest(r),
		MaxAge:   int(DefaultSessionTTL.Seconds()),
	})
}

// ClearSessionCookie expires both agy_sess and any stale legacy cookies (agy_dt, mgy_admin_sess).
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	secure := IsHTTPSRequest(r)
	for _, name := range []string{SessionCookieName, DeviceCookieName, AdminSessionCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   secure,
			MaxAge:   -1,
		})
	}
}

func writeAuthJSON(w http.ResponseWriter, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeAuthError(w http.ResponseWriter, status int, code, msg string) {
	writeAuthJSON(w, status, map[string]any{
		"code":  code,
		"error": msg,
	})
}

// ExtractSessionToken extracts the unified user session token from Bearer header or agy_sess cookie.
func ExtractSessionToken(r *http.Request) (token string, viaCookie bool) {
	if r == nil {
		return "", false
	}
	if bt := BearerToken(r); bt != "" {
		return bt, false
	}
	if c, err := r.Cookie(SessionCookieName); err == nil {
		if v := strings.TrimSpace(c.Value); v != "" {
			return v, true
		}
	}
	return "", false
}

// ResolvePrincipal resolves an authenticated, enabled user Principal from r (session cookie/Bearer or WS ticket).
func (h *AccountHandler) ResolvePrincipal(r *http.Request) (*Principal, bool) {
	return h.resolvePrincipal(nil, r)
}

func (h *AccountHandler) resolvePrincipal(w http.ResponseWriter, r *http.Request) (*Principal, bool) {
	if h == nil || h.users == nil || h.sessions == nil || r == nil {
		return nil, false
	}
	if p, ok := PrincipalFromContext(r.Context()); ok && p != nil {
		return p, true
	}
	tok, viaCookie := ExtractSessionToken(r)
	if tok == "" {
		return nil, false
	}
	sess, ok := h.sessions.ValidateToken(tok)
	if !ok || sess == nil {
		return nil, false
	}
	user, exists := h.users.GetUserByID(sess.UserID)
	if !exists || !user.Enabled {
		return nil, false
	}
	if w != nil {
		if !viaCookie {
			tok = ""
		}
		h.sessions.recordActivity(w, r, sess, tok)
	}
	return NewPrincipalFromUser(*user, sess.SessionID), true
}

// RequestAuthorized reports whether r carries a valid authenticated user session.
func (h *AccountHandler) RequestAuthorized(r *http.Request) bool {
	p, ok := h.ResolvePrincipal(r)
	return ok && p != nil
}

// IsInitialized reports whether the built-in admin account has been initialized.
func (h *AccountHandler) IsInitialized() bool {
	return h != nil && h.users != nil && h.users.IsInitialized()
}

// HandleRetiredPairing returns 410 Gone for obsolete v1.x QR pairing endpoints.
func HandleRetiredPairing(w http.ResponseWriter, r *http.Request) {
	writeAuthJSON(w, http.StatusGone, map[string]any{
		"code":               "pairing_retired",
		"error":              "扫码配对模式已下线，请升级至 v2.0.0 并使用账号密码或 OIDC 登录",
		"upgrade_required":   true,
		"auth_mode":          AuthModeAccountsV2,
		"min_client_version": MinClientVersionV2,
	})
}

// HandleAuthRoutes dispatches `/api/v1/auth/*` endpoints.
func (h *AccountHandler) HandleAuthRoutes(w http.ResponseWriter, r *http.Request) {
	if h == nil {
		writeAuthError(w, http.StatusServiceUnavailable, "auth_unavailable", "认证服务未就绪")
		return
	}
	path := r.URL.Path
	switch {
	case path == "/api/v1/auth/status":
		h.handleStatus(w, r)
	case path == "/api/v1/auth/setup":
		h.handleSetup(w, r)
	case path == "/api/v1/auth/login":
		h.handleLogin(w, r)
	case path == "/api/v1/auth/logout":
		h.handleLogout(w, r)
	case path == "/api/v1/auth/me":
		h.handleMe(w, r)
	case path == "/api/v1/auth/password":
		h.handleOwnPassword(w, r)
	case path == "/api/v1/auth/sessions":
		h.handleOwnSessions(w, r)
	case strings.HasPrefix(path, "/api/v1/auth/sessions/"):
		h.handleRevokeOwnSession(w, r)
	case path == "/api/v1/auth/ws-ticket":
		h.handleWSTicket(w, r)
	case path == "/api/v1/auth/oidc/start":
		h.handleOIDCStart(w, r)
	case path == "/api/v1/auth/oidc/callback":
		h.oidcMgr.HandleCallback(w, r, h.users, h.sessions)
	case path == "/api/v1/auth/oidc/unbind":
		h.handleSelfUnbindOIDC(w, r)
	case path == "/api/v1/auth/mobile-exchange":
		h.oidcMgr.HandleMobileExchange(w, r, h.users, h.sessions, h.loginView)
	case path == "/api/v1/auth/pair" || path == "/api/v1/auth/session" || path == "/api/v1/auth/unpair":
		HandleRetiredPairing(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *AccountHandler) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	initialized := h.users.IsInitialized()
	p, authed := h.resolvePrincipal(w, r)
	oidcView := h.users.OIDCConfigView()
	gwID, gwName := h.gatewayIdentity()

	resp := map[string]any{
		"initialized":        initialized,
		"authenticated":      initialized && authed,
		"oidc_enabled":       oidcView.Enabled && oidcView.IssuerURL != "" && oidcView.ClientID != "",
		"oidc_display_name":  oidcView.DisplayName,
		"version":            h.version,
		"auth_mode":          AuthModeAccountsV2,
		"min_client_version": MinClientVersionV2,
		"gateway_id":         gwID,
		"gateway_name":       gwName,
	}
	if initialized && authed && p != nil {
		resp["username"] = p.Username
		resp["role"] = p.Role
		platforms, defaultEngine, hasAccess := h.effectiveAccess(p)
		resp["has_any_access"] = hasAccess
		resp["effective_platforms"] = platforms
		resp["default_engine"] = defaultEngine
	}
	writeAuthJSON(w, http.StatusOK, resp)
}

func (h *AccountHandler) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	setJSONReadDeadline(w)
	if !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	ipKey := RateLimitKeyIP(ExtractClientIP(r))
	if h.limiter != nil && !h.limiter.Allow("setup:"+ipKey, 10, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeAuthError(w, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
		return
	}

	var req struct {
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
		ClientType      string `json:"client_type,omitempty"`
		ClientName      string `json:"client_name,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
		return
	}

	admin, err := h.users.InitAdmin(req.Password, req.ConfirmPassword)
	if err != nil {
		switch {
		case errors.Is(err, ErrAlreadyInitialized):
			writeAuthError(w, http.StatusConflict, "already_initialized", "管理员密码已初始化，请直接登录")
		case errors.Is(err, ErrWeakPassword):
			writeAuthError(w, http.StatusBadRequest, "weak_password", "管理员密码长度至少需要 8 位")
		case errors.Is(err, ErrPasswordMismatch):
			writeAuthError(w, http.StatusBadRequest, "password_mismatch", "两次输入的密码不一致")
		default:
			writeAuthError(w, http.StatusInternalServerError, "setup_failed", fmt.Sprintf("初始化失败: %v", err))
		}
		return
	}

	rec, rawTok, err := h.sessions.CreateSession(admin.ID, req.ClientType, req.ClientName, r.UserAgent(), ExtractClientIP(r))
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "session_error", "创建登录会话失败")
		return
	}
	SetSessionCookie(w, r, rawTok)
	auditInfo("ADMIN_INITIALIZED", "user_id", admin.ID, "session_id", rec.SessionID, "ip", ExtractClientIP(r))

	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"initialized":   true,
		"authenticated": true,
		"session_id":    rec.SessionID,
		"user":          h.loginView(admin, rec.SessionID),
	})
}

func (h *AccountHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	setJSONReadDeadline(w)
	if !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}

	var req struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		ClientType string `json:"client_type,omitempty"`
		ClientName string `json:"client_name,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
		return
	}

	clientIP := ExtractClientIP(r)
	ipKey := RateLimitKeyIP(clientIP)
	uname := NormalizeUsername(req.Username)
	// Dual-key rate limit: (IP) and (IP, username) — never globally locks out admin across IPs.
	if h.limiter != nil {
		if !h.limiter.Allow("login:ip:"+ipKey, 30, time.Minute) ||
			(uname != "" && !h.limiter.Allow("login:acct:"+ipKey+":"+uname, 10, time.Minute)) {
			auditWarn("LOGIN_RATE_LIMITED", "username", uname, "ip", clientIP)
			w.Header().Set("Retry-After", "60")
			writeAuthError(w, http.StatusTooManyRequests, "rate_limited", "登录尝试过于频繁，请 1 分钟后再试")
			return
		}
	}

	user, err := h.users.AuthenticatePassword(uname, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotInitialized):
			writeAuthError(w, http.StatusConflict, "not_initialized", "请先初始化管理员密码")
		case errors.Is(err, ErrUserDisabled):
			auditWarn("LOGIN_DISABLED", "username", uname, "ip", clientIP)
			writeAuthError(w, http.StatusForbidden, "user_disabled", "该账号已被管理员禁用")
		default:
			auditWarn("LOGIN_FAILED", "username", uname, "ip", clientIP)
			writeAuthError(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码不正确")
		}
		return
	}

	rec, rawTok, err := h.sessions.CreateSession(user.ID, req.ClientType, req.ClientName, r.UserAgent(), clientIP)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "session_error", "签发会话失败")
		return
	}
	SetSessionCookie(w, r, rawTok)
	auditInfo("LOGIN_SUCCESS", "user_id", user.ID, "username", user.Username, "session_id", rec.SessionID, "ip", clientIP)

	gwID, gwName := h.gatewayIdentity()
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"authenticated": true,
		"session_id":    rec.SessionID,
		"gateway_id":    gwID,
		"gateway_name":  gwName,
		"user":          h.loginView(user, rec.SessionID),
	})
}

// All sign-in paths must return the same live access decision as /auth/me.
func (h *AccountHandler) loginView(user *UserRecord, sessionID string) UserPublicView {
	view := user.ToPublicView(len(h.sessions.ListUserSessions(user.ID, sessionID)))
	_, _, view.HasAnyAccess = h.effectiveAccess(NewPrincipalFromUser(*user, sessionID))
	return view
}

func (h *AccountHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	if p, ok := h.ResolvePrincipal(r); ok && p != nil && p.SessionID != "" {
		if _, err := h.sessions.RevokeSession(p.SessionID); err != nil && !errors.Is(err, errSessionNotFound) {
			auditWarn("LOGOUT_REVOKE_FAILED", "user_id", p.UserID)
			writeAuthError(w, http.StatusInternalServerError, "session_revoke_failed", "退出失败，会话仍有效，请重试")
			return
		}
		auditInfo("LOGOUT_SUCCESS", "user_id", p.UserID, "session_id", p.SessionID, "ip", ExtractClientIP(r))
	}
	ClearSessionCookie(w, r)
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"authenticated": false,
	})
}

func (h *AccountHandler) effectiveAccess(p *Principal) (PlatformPermissions, string, bool) {
	engCfg := h.enabledEngines()
	effectivePlatforms := PlatformPermissions{
		Antigravity: engCfg.AntigravityEnabled && p.CanAccessPlatform(EngineAntigravity),
		ChatGPT:     engCfg.ChatGPTEnabled && p.CanAccessPlatform(EngineChatGPT),
	}
	defaultEngine := engCfg.EffectiveDefaultEngine
	switch {
	case !effectivePlatforms.Antigravity && !effectivePlatforms.ChatGPT:
		defaultEngine = ""
	case !effectivePlatforms.Antigravity:
		defaultEngine = EngineChatGPT
	case !effectivePlatforms.ChatGPT || defaultEngine != EngineChatGPT:
		defaultEngine = EngineAntigravity
	}
	return effectivePlatforms, defaultEngine, p.IsAdmin() || effectivePlatforms.Antigravity || effectivePlatforms.ChatGPT
}

func isValidOptionalEmail(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	if len(s) > 254 || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at >= len(s)-1 || strings.IndexByte(s[at+1:], '@') >= 0 {
		return false
	}
	domain := s[at+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func (h *AccountHandler) handleMe(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.handleGetMe(w, r)
	case http.MethodPatch:
		h.handleUpdateOwnProfile(w, r)
	default:
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *AccountHandler) handleGetMe(w http.ResponseWriter, r *http.Request) {
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	user, exists := h.users.GetUserByID(p.UserID)
	if !exists || !user.Enabled {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "账号不存在或已停用")
		return
	}

	effectivePlatforms, defaultEngine, hasAccess := h.effectiveAccess(p)

	gwID, gwName := h.gatewayIdentity()
	oidcView := h.users.OIDCConfigView()
	sessions := h.sessions.ListUserSessions(user.ID, p.SessionID)
	view := user.ToPublicView(len(sessions))
	view.HasAnyAccess = hasAccess

	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":                         true,
		"session_id":                 p.SessionID,
		"user":                       view,
		"effective_platforms":        effectivePlatforms,
		"effective_default_engine":   defaultEngine,
		"has_any_access":             hasAccess,
		"can_create_project":         p.CanCreateProject(),
		"antigravity_max_permission": p.Permissions.AntigravityMaxPermission,
		"codex_max_sandbox":          p.Permissions.CodexMaxSandbox,
		"oidc_enabled":               oidcView.Enabled && oidcView.IssuerURL != "" && oidcView.ClientID != "",
		"oidc_display_name":          oidcView.DisplayName,
		"gateway_id":                 gwID,
		"gateway_name":               gwName,
		"version":                    h.version,
	})
}

func (h *AccountHandler) handleUpdateOwnProfile(w http.ResponseWriter, r *http.Request) {
	setJSONReadDeadline(w)
	if BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	var req struct {
		DisplayName *string `json:"display_name"`
		Email       *string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
		return
	}
	if req.DisplayName == nil && req.Email == nil {
		writeAuthError(w, http.StatusBadRequest, "empty_update", "请提供需要更新的个人资料")
		return
	}
	if req.DisplayName != nil {
		dn := strings.TrimSpace(*req.DisplayName)
		if strings.ContainsAny(dn, "\r\n\t") || len([]rune(dn)) > 64 {
			writeAuthError(w, http.StatusBadRequest, "invalid_display_name", "昵称长度不能超过 64 个字符，且不能包含换行符")
			return
		}
	}
	if req.Email != nil && !isValidOptionalEmail(*req.Email) {
		writeAuthError(w, http.StatusBadRequest, "invalid_email", "邮箱格式无效")
		return
	}

	updated, err := h.users.UpdateOwnProfile(p.UserID, req.DisplayName, req.Email)
	if err != nil {
		switch {
		case errors.Is(err, ErrUserNotFound), errors.Is(err, ErrUserDisabled):
			writeAuthError(w, http.StatusUnauthorized, "unauthorized", "账号不存在或已停用")
		case errors.Is(err, ErrUserAlreadyExists):
			writeAuthError(w, http.StatusConflict, "email_conflict", "该邮箱已被其他账号使用")
		default:
			writeAuthError(w, http.StatusInternalServerError, "update_profile_failed", err.Error())
		}
		return
	}

	_, _, hasAccess := h.effectiveAccess(p)
	sessions := h.sessions.ListUserSessions(updated.ID, p.SessionID)
	view := updated.ToPublicView(len(sessions))
	view.HasAnyAccess = hasAccess
	auditInfo("OWN_PROFILE_UPDATED", "user_id", p.UserID, "ip", ExtractClientIP(r))

	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"user": view,
	})
}

// The credential/account mutation and the session file are separate commits.
// Report a partial result so callers never retry the first step blindly.
func writePartialRevocationError(w http.ResponseWriter, userID, action string) {
	auditWarn("SESSION_REVOKE_FAILED", "user_id", userID, "action", action)
	msg := action + "，但会话未能全部撤销。请检查存储并重试下线操作"
	writeAuthJSON(w, http.StatusInternalServerError, map[string]any{
		"ok": false, "code": "session_revoke_failed", "partial_success": true,
		"error": msg, "message": msg,
	})
}

func (h *AccountHandler) handleOwnPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	setJSONReadDeadline(w)
	if BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
		return
	}
	if _, err := h.users.ChangeOwnPassword(p.UserID, req.CurrentPassword, req.NewPassword, req.ConfirmPassword); err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			writeAuthError(w, http.StatusUnauthorized, "invalid_password", "当前密码不正确")
		case errors.Is(err, ErrWeakPassword):
			writeAuthError(w, http.StatusBadRequest, "weak_password", "新密码长度至少需要 8 位")
		case errors.Is(err, ErrPasswordMismatch):
			writeAuthError(w, http.StatusBadRequest, "password_mismatch", "两次输入的新密码不一致")
		default:
			writeAuthError(w, http.StatusInternalServerError, "change_password_failed", err.Error())
		}
		return
	}
	// Revoke all other sessions for this user, keeping the current browser/app signed in.
	revoked, err := h.sessions.RevokeUserSessions(p.UserID, p.SessionID)
	if err != nil {
		h.sessions.ActiveConns().CloseUser(p.UserID, p.SessionID)
		writePartialRevocationError(w, p.UserID, "密码已更新")
		return
	}
	auditInfo("OWN_PASSWORD_CHANGED", "user_id", p.UserID, "revoked_other_sessions", revoked, "ip", ExtractClientIP(r))
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":                     true,
		"revoked_other_sessions": revoked,
	})
}

func (h *AccountHandler) handleOwnSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"sessions": h.sessions.ListUserSessions(p.UserID, p.SessionID),
	})
}

func (h *AccountHandler) handleRevokeOwnSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	p, ok := h.ResolvePrincipal(r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	targetSID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/auth/sessions/"), "/")
	if targetSID == "" {
		writeAuthError(w, http.StatusBadRequest, "missing_session_id", "缺少会话 ID")
		return
	}
	sess, exists := h.sessions.GetSession(targetSID)
	if !exists || sess.UserID != p.UserID {
		writeAuthError(w, http.StatusNotFound, "session_not_found", "未找到该登录会话")
		return
	}
	if _, err := h.sessions.RevokeSession(targetSID); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "revoke_failed", err.Error())
		return
	}
	if targetSID == p.SessionID {
		ClearSessionCookie(w, r)
	}
	auditInfo("OWN_SESSION_REVOKED", "user_id", p.UserID, "target_session_id", targetSID, "ip", ExtractClientIP(r))
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"session_id": targetSID,
	})
}

func (h *AccountHandler) handleWSTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil || p.SessionID == "" {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	if h.limiter != nil && !h.limiter.Allow("wsticket:"+p.SessionID, 60, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeAuthError(w, http.StatusTooManyRequests, "rate_limited", "请求过于频繁")
		return
	}
	ticket, err := h.sessions.IssueWSTicket(p.SessionID)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "ticket_failed", "签发票据失败")
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ticket":     ticket,
		"expires_in": 30,
	})
}

func (h *AccountHandler) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	bindUserID := ""
	if mode == "bind" {
		p, ok := h.resolvePrincipal(w, r)
		if !ok || p == nil {
			http.Redirect(w, r, "/auth?auth_error=login_required", http.StatusFound)
			return
		}
		bindUserID = p.UserID
	} else {
		mode = "login"
	}
	cfg, secret, err := h.users.OIDCConfigRuntime()
	if err != nil {
		redirectOIDCStartError(w, r, mode, "oidc_secret_error", "读取 OIDC 凭据失败")
		return
	}
	h.oidcMgr.StartAuth(w, r, cfg, secret, h.publicURL(), mode, bindUserID)
}

func (h *AccountHandler) handleSelfUnbindOIDC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return
	}
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return
	}
	u, err := h.users.UnbindOIDC(p.UserID, true)
	if err != nil {
		if errors.Is(err, ErrPasswordRequiredBeforeUnbind) {
			writeAuthError(w, http.StatusBadRequest, "password_required", "请先设置本地密码后再解绑 OIDC，以免锁死账号")
			return
		}
		writeAuthError(w, http.StatusInternalServerError, "unbind_failed", err.Error())
		return
	}
	auditInfo("OIDC_SELF_UNBOUND", "user_id", p.UserID, "ip", ExtractClientIP(r))
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"user": u.ToPublicView(0),
	})
}

// requireWebAdmin enforces an authenticated Web admin session + CSRF check on mutating admin routes.
func (h *AccountHandler) requireWebAdmin(w http.ResponseWriter, r *http.Request, checkCSRF bool) (*Principal, bool) {
	if checkCSRF && BearerToken(r) == "" && !CookieWriteCSRFOK(r) {
		writeAuthError(w, http.StatusForbidden, "csrf_rejected", "跨站请求已被拒绝")
		return nil, false
	}
	p, ok := h.resolvePrincipal(w, r)
	if !ok || p == nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理员账号")
		return nil, false
	}
	if p.Role != RoleAdmin {
		auditWarn("ADMIN_API_FORBIDDEN", "user_id", p.UserID, "path", r.URL.Path, "ip", ExtractClientIP(r))
		writeAuthError(w, http.StatusForbidden, "admin_required", "仅管理员可执行此操作")
		return nil, false
	}
	return p, true
}

// HandleAdminUserAndOIDCRoutes handles `/api/v1/admin/users*`, `/api/v1/admin/oidc*`,
// `/api/v1/admin/projects/assignable`, and `/api/v1/admin/project-roots`.
func (h *AccountHandler) HandleAdminUserAndOIDCRoutes(w http.ResponseWriter, r *http.Request) bool {
	if h == nil {
		return false
	}
	path := r.URL.Path
	switch {
	case path == "/api/v1/admin/users":
		h.handleAdminUsersRoot(w, r)
		return true
	case strings.HasPrefix(path, "/api/v1/admin/users/"):
		h.handleAdminUserItem(w, r)
		return true
	case path == "/api/v1/admin/project-roots":
		h.handleAdminProjectRoots(w, r)
		return true
	case path == "/api/v1/admin/projects/assignable":
		h.handleAdminAssignableProjects(w, r)
		return true
	case path == "/api/v1/admin/oidc":
		h.handleAdminOIDC(w, r)
		return true
	case path == "/api/v1/admin/oidc/test":
		h.handleAdminOIDCTest(w, r)
		return true
	case path == "/api/v1/admin/oidc/reveal-secret":
		h.handleAdminOIDCRevealSecret(w, r)
		return true
	default:
		return false
	}
}

func (h *AccountHandler) handleAdminUsersRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := h.requireWebAdmin(w, r, false); !ok {
			return
		}
		counts := h.sessions.CountUserSessions()
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":                    true,
			"users":                 h.users.ListUsers(counts),
			"allowed_project_roots": h.users.AllowedProjectRoots(),
		})
	case http.MethodPost:
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		setJSONReadDeadline(w)
		var req CreateUserInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
			return
		}
		created, err := h.users.CreateUser(req)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidUsername):
				writeAuthError(w, http.StatusBadRequest, "invalid_username", "用户名需为 2-64 位小写字母、数字、点、下划线或短横线，且不能为 admin")
			case errors.Is(err, ErrWeakPassword):
				writeAuthError(w, http.StatusBadRequest, "weak_password", "密码长度至少需要 8 位")
			case errors.Is(err, ErrUserAlreadyExists):
				writeAuthError(w, http.StatusConflict, "user_exists", "用户名或邮箱已存在")
			default:
				writeAuthError(w, http.StatusInternalServerError, "create_user_failed", err.Error())
			}
			return
		}
		auditInfo("ADMIN_USER_CREATED", "by", adminP.UserID, "target_user_id", created.ID, "username", created.Username, "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusCreated, map[string]any{
			"ok":   true,
			"user": created.ToPublicView(0),
		})
	default:
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *AccountHandler) handleAdminUserItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/users/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	targetID := parts[0]
	sub := ""
	if len(parts) >= 2 {
		sub = parts[1]
	}

	// Sub-actions: /reset-password, /unbind-oidc, /sessions
	switch sub {
	case "reset-password":
		if r.Method != http.MethodPost {
			writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		setJSONReadDeadline(w)
		var req struct {
			NewPassword string `json:"new_password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
			return
		}
		u, err := h.users.ResetUserPasswordByID(targetID, req.NewPassword)
		if err != nil {
			if errors.Is(err, ErrWeakPassword) {
				writeAuthError(w, http.StatusBadRequest, "weak_password", "新密码长度至少需要 8 位")
				return
			}
			if errors.Is(err, ErrUserNotFound) {
				writeAuthError(w, http.StatusNotFound, "user_not_found", "用户不存在")
				return
			}
			writeAuthError(w, http.StatusInternalServerError, "reset_failed", err.Error())
			return
		}
		keepSID := ""
		if u.ID == adminP.UserID {
			keepSID = adminP.SessionID
		}
		revoked, err := h.sessions.RevokeUserSessions(u.ID, keepSID)
		if err != nil {
			h.sessions.ActiveConns().CloseUser(u.ID, keepSID)
			writePartialRevocationError(w, u.ID, "密码已更新")
			return
		}
		auditInfo("ADMIN_PASSWORD_RESET", "by", adminP.UserID, "target_user_id", u.ID, "revoked_sessions", revoked, "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"revoked_sessions": revoked,
		})
		return

	case "unbind-oidc":
		if r.Method != http.MethodPost {
			writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		u, err := h.users.UnbindOIDC(targetID, false)
		if err != nil {
			if errors.Is(err, ErrUserNotFound) {
				writeAuthError(w, http.StatusNotFound, "user_not_found", "用户不存在")
				return
			}
			writeAuthError(w, http.StatusInternalServerError, "unbind_failed", err.Error())
			return
		}
		auditInfo("ADMIN_OIDC_UNBOUND", "by", adminP.UserID, "target_user_id", u.ID, "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"user": u.ToPublicView(len(h.sessions.ListUserSessions(u.ID, ""))),
		})
		return

	case "sessions":
		if r.Method == http.MethodGet {
			if _, ok := h.requireWebAdmin(w, r, false); !ok {
				return
			}
			writeAuthJSON(w, http.StatusOK, map[string]any{
				"ok":       true,
				"sessions": h.sessions.ListUserSessions(targetID, ""),
			})
			return
		}
		if r.Method == http.MethodDelete {
			adminP, ok := h.requireWebAdmin(w, r, true)
			if !ok {
				return
			}
			keepSID := ""
			if targetID == adminP.UserID {
				keepSID = adminP.SessionID
			}
			revoked, err := h.sessions.RevokeUserSessions(targetID, keepSID)
			if err != nil {
				writeAuthError(w, http.StatusInternalServerError, "revoke_failed", err.Error())
				return
			}
			auditInfo("ADMIN_KICKED_USER_SESSIONS", "by", adminP.UserID, "target_user_id", targetID, "revoked", revoked, "ip", ExtractClientIP(r))
			writeAuthJSON(w, http.StatusOK, map[string]any{
				"ok":               true,
				"revoked_sessions": revoked,
			})
			return
		}
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}

	if sub != "" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodPatch, http.MethodPut:
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		setJSONReadDeadline(w)
		var req UpdateUserInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
			return
		}
		updated, aclChanged, disabledNow, err := h.users.UpdateUser(targetID, req)
		if err != nil {
			switch {
			case errors.Is(err, ErrUserNotFound):
				writeAuthError(w, http.StatusNotFound, "user_not_found", "用户不存在")
			case errors.Is(err, ErrCannotModifyBuiltInAdmin):
				writeAuthError(w, http.StatusBadRequest, "protected_admin", "不能禁用或降级内置超级管理员账号")
			case errors.Is(err, ErrUserAlreadyExists):
				writeAuthError(w, http.StatusConflict, "email_exists", "该邮箱已被其他用户使用")
			default:
				writeAuthError(w, http.StatusInternalServerError, "update_failed", err.Error())
			}
			return
		}
		var revokeErr error
		if disabledNow {
			_, revokeErr = h.sessions.RevokeUserSessions(updated.ID, "")
		}
		if revokeErr != nil || (aclChanged && !disabledNow) {
			// Immediately drop live WS/SSE connections so clients reconnect with updated permissions.
			h.sessions.ActiveConns().CloseUser(updated.ID, "")
		}
		h.mu.RLock()
		cb := h.onUserACLChanged
		h.mu.RUnlock()
		if cb != nil && (aclChanged || disabledNow) {
			cb(updated.ID, disabledNow)
		}
		if revokeErr != nil {
			writePartialRevocationError(w, updated.ID, "账号已停用")
			return
		}
		auditInfo("ADMIN_USER_UPDATED", "by", adminP.UserID, "target_user_id", updated.ID, "acl_changed", aclChanged, "disabled", disabledNow, "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"user": updated.ToPublicView(len(h.sessions.ListUserSessions(updated.ID, ""))),
		})

	case http.MethodDelete:
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		if err := h.users.DeleteUser(targetID); err != nil {
			if errors.Is(err, ErrUserNotFound) {
				writeAuthError(w, http.StatusNotFound, "user_not_found", "用户不存在")
				return
			}
			if errors.Is(err, ErrCannotModifyBuiltInAdmin) {
				writeAuthError(w, http.StatusBadRequest, "protected_admin", "不能删除内置超级管理员账号")
				return
			}
			writeAuthError(w, http.StatusInternalServerError, "delete_failed", err.Error())
			return
		}
		_, revokeErr := h.sessions.RevokeUserSessions(targetID, "")
		h.mu.RLock()
		cb := h.onUserACLChanged
		h.mu.RUnlock()
		if cb != nil {
			cb(targetID, true)
		}
		if revokeErr != nil {
			h.sessions.ActiveConns().CloseUser(targetID, "")
			writePartialRevocationError(w, targetID, "账号已删除")
			return
		}
		auditInfo("ADMIN_USER_DELETED", "by", adminP.UserID, "target_user_id", targetID, "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"user_id": targetID,
		})

	default:
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *AccountHandler) handleAdminProjectRoots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := h.requireWebAdmin(w, r, false); !ok {
			return
		}
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":                    true,
			"allowed_project_roots": h.users.AllowedProjectRoots(),
		})
	case http.MethodPut, http.MethodPost:
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		setJSONReadDeadline(w)
		var req struct {
			AllowedProjectRoots []string `json:"allowed_project_roots"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
			return
		}
		saved, err := h.users.SetAllowedProjectRoots(req.AllowedProjectRoots)
		if err != nil {
			writeAuthError(w, http.StatusInternalServerError, "save_failed", err.Error())
			return
		}
		auditInfo("ADMIN_PROJECT_ROOTS_UPDATED", "by", adminP.UserID, "count", len(saved), "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":                    true,
			"allowed_project_roots": saved,
		})
	default:
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *AccountHandler) handleAdminAssignableProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if _, ok := h.requireWebAdmin(w, r, false); !ok {
		return
	}
	h.mu.RLock()
	fn := h.listAssignableProjects
	h.mu.RUnlock()
	if fn == nil {
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"projects": []AssignableProjectItem{},
		})
		return
	}
	items, err := fn(r.Context())
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "list_projects_failed", err.Error())
		return
	}
	if items == nil {
		items = []AssignableProjectItem{}
	}
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"projects": items,
	})
}

func (h *AccountHandler) handleAdminOIDC(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := h.requireWebAdmin(w, r, false); !ok {
			return
		}
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"oidc":         h.users.OIDCConfigView(),
			"callback_url": ResolveOIDCRedirectURI(r, h.publicURL()),
			"public_url":   h.publicURL(),
		})
	case http.MethodPut, http.MethodPost:
		adminP, ok := h.requireWebAdmin(w, r, true)
		if !ok {
			return
		}
		setJSONReadDeadline(w)
		var req UpdateOIDCInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
			return
		}
		view, invalidated, err := h.users.SetOIDCConfig(req)
		if err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_oidc_config", err.Error())
			return
		}
		auditInfo("ADMIN_OIDC_CONFIG_UPDATED", "by", adminP.UserID, "enabled", view.Enabled, "issuer", view.IssuerURL, "invalidated_bindings", invalidated, "ip", ExtractClientIP(r))
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":                   true,
			"oidc":                 view,
			"invalidated_bindings": invalidated,
			"callback_url":         ResolveOIDCRedirectURI(r, h.publicURL()),
		})
	default:
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *AccountHandler) handleAdminOIDCTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if _, ok := h.requireWebAdmin(w, r, true); !ok {
		return
	}
	setJSONReadDeadline(w)
	var req struct {
		IssuerURL             string `json:"issuer_url"`
		AllowPrivateDiscovery *bool  `json:"allow_private_discovery,omitempty"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
	cur := h.users.OIDCConfigView()
	iss := firstNonEmptyStr(req.IssuerURL, cur.IssuerURL)
	allowPriv := cur.AllowPrivateDiscovery
	if req.AllowPrivateDiscovery != nil {
		allowPriv = *req.AllowPrivateDiscovery
	}
	res, err := h.oidcMgr.TestDiscovery(r.Context(), iss, allowPriv)
	if err != nil {
		writeAuthError(w, http.StatusBadGateway, "oidc_test_failed", err.Error())
		return
	}
	writeAuthJSON(w, http.StatusOK, res)
}

func (h *AccountHandler) handleAdminOIDCRevealSecret(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	// Strictly Web admin session cookie only (no API keys), Cache-Control: no-store + audit log.
	if BearerToken(r) != "" {
		writeAuthError(w, http.StatusForbidden, "web_session_only", "密钥明文查看仅限 Web 管理员会话")
		return
	}
	adminP, ok := h.requireWebAdmin(w, r, true)
	if !ok {
		return
	}
	secret, err := h.users.RevealOIDCSecret()
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "reveal_failed", "无法解密 OIDC Client Secret")
		return
	}
	auditInfo("ADMIN_OIDC_SECRET_REVEALED", "by", adminP.UserID, "session_id", adminP.SessionID, "ip", ExtractClientIP(r))
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"client_secret": secret,
	})
}

// HandleInternalCLIRoutes handles strictly loopback-only `~/.agy/admin_token` CLI recovery RPCs
// (`/api/v1/internal/cli/reset-password`, `/api/v1/internal/cli/oidc-disable`).
func (h *AccountHandler) HandleInternalCLIRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if IsProxiedRequest(r) || !IsLoopbackAddr(r.RemoteAddr) {
		auditWarn("CLI_RPC_NON_LOOPBACK_DENIED", "ip", ExtractClientIP(r), "path", r.URL.Path)
		writeAuthError(w, http.StatusForbidden, "loopback_required", "internal CLI RPC requires direct loopback access")
		return
	}
	adminTok := strings.TrimSpace(GetAdminToken())
	if adminTok == "" || !ConstantTimeTokenEquals(BearerToken(r), adminTok) {
		auditWarn("CLI_RPC_UNAUTHORIZED", "ip", ExtractClientIP(r), "path", r.URL.Path)
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "valid admin_token required")
		return
	}

	setJSONReadDeadline(w)
	switch r.URL.Path {
	case "/api/v1/internal/cli/reset-password":
		var req struct {
			Username    string `json:"username"`
			NewPassword string `json:"new_password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeAuthError(w, http.StatusBadRequest, "invalid_json", "invalid json body")
			return
		}
		target := firstNonEmptyStr(req.Username, BuiltInAdminUsername)
		var u *UserRecord
		var err error
		if found, ok := h.users.GetUserByUsername(target); ok {
			u, err = h.users.ResetUserPasswordByID(found.ID, req.NewPassword)
		} else if NormalizeUsername(target) == BuiltInAdminUsername && !h.users.IsInitialized() {
			u, err = h.users.InitAdmin(req.NewPassword, req.NewPassword)
		} else {
			err = ErrUserNotFound
		}
		if err != nil {
			writeAuthError(w, http.StatusBadRequest, "reset_failed", err.Error())
			return
		}
		revoked, err := h.sessions.RevokeUserSessions(u.ID, "")
		if err != nil {
			h.sessions.ActiveConns().CloseUser(u.ID, "")
			writePartialRevocationError(w, u.ID, "密码已更新")
			return
		}
		auditInfo("CLI_PASSWORD_RESET", "target_user_id", u.ID, "username", u.Username, "revoked_sessions", revoked)
		writeAuthJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"username":         u.Username,
			"revoked_sessions": revoked,
		})

	case "/api/v1/internal/cli/oidc-disable":
		if err := h.users.DisableOIDC(); err != nil {
			writeAuthError(w, http.StatusInternalServerError, "disable_failed", err.Error())
			return
		}
		auditInfo("CLI_OIDC_DISABLED")
		writeAuthJSON(w, http.StatusOK, map[string]any{"ok": true})

	default:
		http.NotFound(w, r)
	}
}
