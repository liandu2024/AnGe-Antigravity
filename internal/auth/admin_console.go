package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
)

const (
	// AdminSessionCookieName stores the long-lived HMAC-signed admin session cookie.
	AdminSessionCookieName = "mgy_admin_sess"
	// AdminSessionMaxAge keeps the administrator logged in persistently across browser restarts (365 days).
	AdminSessionMaxAge = 86400 * 365
	// AdminConsoleConfigFilename is stored under the Multigravity data dir (~/.multigravity/) with mode 0600.
	AdminConsoleConfigFilename = "admin_console.json"

	adminPBKDF2Iterations = 120000
	adminPBKDF2KeyLen     = 32
	adminMinPasswordRunes = 4
)

// AdminConsoleConfig represents the persisted configuration of the standalone /admin console.
type AdminConsoleConfig struct {
	PasswordHash       string    `json:"password_hash,omitempty"`
	PasswordSalt       string    `json:"password_salt,omitempty"`
	PasswordVersion    int       `json:"password_version,omitempty"`
	SessionSecret      string    `json:"session_secret,omitempty"`
	PublicURL          string    `json:"public_url,omitempty"`
	LANHost            string    `json:"lan_host,omitempty"`
	PreferPublicDirect bool      `json:"prefer_public_direct"`
	QRCompatMode       string    `json:"qr_compat_mode,omitempty"` // "compat" (default) | "e2ee"
	UpdatedAt          time.Time `json:"updated_at,omitempty"`
}

// AdminConsole manages password setup, persistent cookie sessions, dynamic network config,
// and Android high-compatibility QR pairing for the standalone /admin web UI.
type AdminConsole struct {
	mu          sync.RWMutex
	configPath  string
	authHandler *AuthHandler
	gatewayPort int
	version     string
	cfg         AdminConsoleConfig
	limiter     *RateLimiter
	envUpdater  func(map[string]string) (string, error)
}

type adminSessionPayload struct {
	V   int   `json:"v"`
	IAT int64 `json:"iat"`
	EXP int64 `json:"exp"`
}

// NewAdminConsole initializes the admin console backed by `<dataDir>/admin_console.json`.
// It intentionally does NOT create a default password file on first boot so users can complete
// the two-step password initialization on first visit to /admin.
func NewAdminConsole(dataDir string, authHandler *AuthHandler, gatewayPort int, version string) (*AdminConsole, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.GetDataDir()
	}
	if gatewayPort <= 0 && authHandler != nil {
		gatewayPort = authHandler.Port()
	}
	if gatewayPort <= 0 {
		gatewayPort = 58900
	}

	ac := &AdminConsole{
		configPath:  filepath.Join(dataDir, AdminConsoleConfigFilename),
		authHandler: authHandler,
		gatewayPort: gatewayPort,
		version:     strings.TrimSpace(version),
		cfg: AdminConsoleConfig{
			PreferPublicDirect: true,
			QRCompatMode:       "compat",
		},
		limiter:    NewRateLimiter(),
		envUpdater: config.UpdateEnvVariables,
	}

	if data, err := os.ReadFile(ac.configPath); err == nil {
		var loaded AdminConsoleConfig
		if err := json.Unmarshal(data, &loaded); err == nil {
			if loaded.QRCompatMode == "" {
				loaded.QRCompatMode = "compat"
			}
			ac.cfg = loaded
		}
	}

	ac.applySavedRuntimeConfigLocked()
	return ac, nil
}

// Close releases background rate-limiter resources.
func (ac *AdminConsole) Close() {
	if ac != nil && ac.limiter != nil {
		ac.limiter.Close()
	}
}

func (ac *AdminConsole) isInitializedLocked() bool {
	return strings.TrimSpace(ac.cfg.PasswordHash) != "" && strings.TrimSpace(ac.cfg.PasswordSalt) != ""
}

func (ac *AdminConsole) applySavedRuntimeConfigLocked() {
	if ac.authHandler == nil {
		return
	}
	pubURL := strings.TrimRight(strings.TrimSpace(ac.cfg.PublicURL), "/")
	lanHost := strings.TrimSpace(ac.cfg.LANHost)
	if lanHost != "" {
		ddnsHost := ac.authHandler.DDNSHost()
		if pubURL != "" {
			if _, hostOnly, err := normalizePublicURL(pubURL); err == nil && hostOnly != "" {
				ddnsHost = hostOnly
			}
		}
		ac.authHandler.SetEndpoints(lanHost, ddnsHost)
		_ = os.Setenv("MULTIGRAVITY_LAN_IPV4", lanHost)
	}
	if pubURL != "" {
		ac.authHandler.SetPublicAccess(pubURL, ac.cfg.PreferPublicDirect)
		if _, hostOnly, err := normalizePublicURL(pubURL); err == nil && hostOnly != "" {
			_ = os.Setenv("DDNS_HOST", hostOnly)
		}
		ensureEnvAllowedOrigin(pubURL)
	} else {
		ac.authHandler.SetPublicAccess("", ac.cfg.PreferPublicDirect)
	}
}

func (ac *AdminConsole) saveLocked() error {
	dir := filepath.Dir(ac.configPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ac.cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmpPath := ac.configPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, ac.configPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Chmod(ac.configPath, 0600)
}

// pbkdf2SHA256 derives key material per RFC 2898 using HMAC-SHA256 from Go stdlib only.
func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hashLen = 32
	numBlocks := (keyLen + hashLen - 1) / hashLen
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		prf := hmac.New(sha256.New, password)
		_, _ = prf.Write(salt)
		var be [4]byte
		be[0] = byte(block >> 24)
		be[1] = byte(block >> 16)
		be[2] = byte(block >> 8)
		be[3] = byte(block)
		_, _ = prf.Write(be[:])
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)

		for i := 2; i <= iterations; i++ {
			prf.Reset()
			_, _ = prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func hashAdminPassword(password string, salt []byte) string {
	dk := pbkdf2SHA256([]byte(password), salt, adminPBKDF2Iterations, adminPBKDF2KeyLen)
	return hex.EncodeToString(dk)
}

func verifyAdminPassword(password, saltHex, hashHex string) bool {
	salt, err1 := hex.DecodeString(strings.TrimSpace(saltHex))
	want, err2 := hex.DecodeString(strings.TrimSpace(hashHex))
	if err1 != nil || err2 != nil || len(salt) == 0 || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, adminPBKDF2Iterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func randomHexBytes(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (ac *AdminConsole) issueSessionTokenLocked() (string, error) {
	if strings.TrimSpace(ac.cfg.SessionSecret) == "" {
		sec, err := randomHexBytes(32)
		if err != nil {
			return "", err
		}
		ac.cfg.SessionSecret = sec
	}
	secretBytes, err := hex.DecodeString(ac.cfg.SessionSecret)
	if err != nil || len(secretBytes) == 0 {
		sec, err := randomHexBytes(32)
		if err != nil {
			return "", err
		}
		ac.cfg.SessionSecret = sec
		secretBytes, _ = hex.DecodeString(sec)
	}

	now := time.Now().Unix()
	payload := adminSessionPayload{
		V:   ac.cfg.PasswordVersion,
		IAT: now,
		EXP: now + AdminSessionMaxAge,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(encoded))
	sig := hex.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (ac *AdminConsole) verifySessionCookie(r *http.Request) bool {
	c, err := r.Cookie(AdminSessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false
	}
	parts := strings.SplitN(strings.TrimSpace(c.Value), ".", 2)
	if len(parts) != 2 {
		return false
	}
	encoded, gotSigHex := parts[0], parts[1]

	ac.mu.RLock()
	initialized := ac.isInitializedLocked()
	secretHex := ac.cfg.SessionSecret
	pwdVer := ac.cfg.PasswordVersion
	ac.mu.RUnlock()

	if !initialized || secretHex == "" {
		return false
	}
	secretBytes, err := hex.DecodeString(secretHex)
	if err != nil || len(secretBytes) == 0 {
		return false
	}
	gotSig, err := hex.DecodeString(gotSigHex)
	if err != nil || len(gotSig) == 0 {
		return false
	}

	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(encoded))
	wantSig := mac.Sum(nil)
	if subtle.ConstantTimeCompare(gotSig, wantSig) != 1 {
		return false
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	var payload adminSessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	if payload.V != pwdVer {
		return false
	}
	if time.Now().Unix() > payload.EXP {
		return false
	}
	return true
}

func setAdminSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     AdminSessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
		MaxAge:   AdminSessionMaxAge,
	})
}

func clearAdminSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     AdminSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
		MaxAge:   -1,
	})
}

func writeAdminJSON(w http.ResponseWriter, status int, v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeAdminError(w http.ResponseWriter, status int, msg string) {
	writeAdminJSON(w, status, map[string]string{"error": msg})
}

func normalizePublicURL(raw string) (normalized string, hostOnly string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, parseErr := url.Parse(s)
	if parseErr != nil {
		return "", "", fmt.Errorf("公网地址格式无效")
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", "", fmt.Errorf("公网地址必须以 http:// 或 https:// 开头")
	}
	if u.User != nil {
		return "", "", fmt.Errorf("公网地址不允许包含用户名或密码")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" || strings.ContainsAny(host, " \t\r\n/\\") {
		return "", "", fmt.Errorf("公网域名或 IP 无效")
	}
	u.Path = ""
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	u.Scheme = scheme
	norm := strings.TrimRight(u.String(), "/")
	return norm, strings.Trim(host, "[]"), nil
}

func normalizeLANHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || strings.TrimSpace(u.Hostname()) == "" {
			return "", fmt.Errorf("局域网地址格式无效")
		}
		s = strings.TrimSpace(u.Hostname())
	} else {
		// Strip accidental path suffix before host:port splitting
		if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
		if h, _, err := net.SplitHostPort(s); err == nil && strings.TrimSpace(h) != "" {
			s = strings.TrimSpace(h)
		}
	}
	s = strings.Trim(s, "[]")
	if s == "" || strings.ContainsAny(s, " \t\r\n/\\?#") {
		return "", fmt.Errorf("局域网 IP 或主机名无效")
	}
	return s, nil
}

func ensureEnvAllowedOrigin(origin string) {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return
	}
	cur := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"))
	var items []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(cur, ",") {
		p := strings.TrimRight(strings.TrimSpace(part), "/")
		if p != "" && !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			items = append(items, p)
		}
	}
	if !seen[strings.ToLower(origin)] {
		items = append(items, origin)
		_ = os.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", strings.Join(items, ","))
	}
}

func mergeAllowedOriginsEnv(oldOrigin, newOrigin string) string {
	oldLower := strings.ToLower(strings.TrimRight(strings.TrimSpace(oldOrigin), "/"))
	newClean := strings.TrimRight(strings.TrimSpace(newOrigin), "/")
	cur := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"))

	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(cur, ",") {
		p := strings.TrimRight(strings.TrimSpace(part), "/")
		if p == "" {
			continue
		}
		lower := strings.ToLower(p)
		if oldLower != "" && lower == oldLower && strings.ToLower(newClean) != oldLower {
			continue
		}
		if !seen[lower] {
			seen[lower] = true
			out = append(out, p)
		}
	}
	if newClean != "" && !seen[strings.ToLower(newClean)] {
		out = append(out, newClean)
	}
	return strings.Join(out, ",")
}

func (ac *AdminConsole) syncEnvOnConfigSave(oldPublicURL, newPublicURL, newHostOnly, lanHost string) error {
	mergedOrigins := mergeAllowedOriginsEnv(oldPublicURL, newPublicURL)
	updates := map[string]string{
		"MULTIGRAVITY_PUBLIC_URL":      newPublicURL,
		"MULTIGRAVITY_ALLOWED_ORIGINS": mergedOrigins,
		"DDNS_HOST":                    newHostOnly,
	}
	if lanHost != "" {
		updates["MULTIGRAVITY_LAN_IPV4"] = lanHost
	}

	// Update in-process env immediately even for empty values (config.UpdateEnvVariables only
	// sets keys present in updates, skipping empty appends; ensure os.Setenv clears removed host).
	for k, v := range updates {
		_ = os.Setenv(k, v)
	}
	if ac.envUpdater != nil {
		if _, err := ac.envUpdater(updates); err != nil {
			return err
		}
	}
	return nil
}

func isHostLoopbackOrPrivate(host string) bool {
	h := strings.Trim(strings.TrimSpace(host), "[]")
	if h == "" || strings.EqualFold(h, "localhost") || strings.HasSuffix(strings.ToLower(h), ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return false
}

func detectSuggestedPublicURL(r *http.Request, ddnsHost string) string {
	for _, envName := range []string{"MULTIGRAVITY_PUBLIC_URL", "MGY_PUBLIC_URL", "PUBLIC_URL"} {
		if raw := strings.TrimSpace(os.Getenv(envName)); raw != "" {
			if norm, hostOnly, err := normalizePublicURL(raw); err == nil && norm != "" && !isHostLoopbackOrPrivate(hostOnly) {
				return norm
			}
		}
	}
	for _, envName := range []string{"MULTIGRAVITY_ALLOWED_ORIGINS", "ALLOWED_ORIGINS"} {
		for _, item := range strings.Split(os.Getenv(envName), ",") {
			if norm, hostOnly, err := normalizePublicURL(item); err == nil && norm != "" && !isHostLoopbackOrPrivate(hostOnly) {
				return norm
			}
		}
	}
	if ddnsHost != "" && !isHostLoopbackOrPrivate(ddnsHost) {
		if norm, _, err := normalizePublicURL(ddnsHost); err == nil && norm != "" {
			return norm
		}
	}
	if envDDNS := strings.TrimSpace(os.Getenv("DDNS_HOST")); envDDNS != "" && !isHostLoopbackOrPrivate(envDDNS) {
		if norm, _, err := normalizePublicURL(envDDNS); err == nil && norm != "" {
			return norm
		}
	}
	if r != nil {
		effHost := EffectiveRequestHost(r)
		if effHost == "" {
			effHost = strings.TrimSpace(r.Host)
		}
		if effHost != "" {
			hostname := effHost
			if h, _, err := net.SplitHostPort(hostname); err == nil {
				hostname = h
			}
			if !isHostLoopbackOrPrivate(hostname) {
				scheme := "http://"
				if IsHTTPSRequest(r) {
					scheme = "https://"
				}
				if norm, _, err := normalizePublicURL(scheme + effHost); err == nil && norm != "" {
					return norm
				}
			}
		}
	}
	return ""
}

func (ac *AdminConsole) canSetupFromRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOW_REMOTE_ADMIN_SETUP"))); v == "1" || v == "true" || v == "yes" {
		return true
	}
	if adminTok := strings.TrimSpace(GetAdminToken()); adminTok != "" && ConstantTimeTokenEquals(BearerToken(r), adminTok) {
		return true
	}
	if IsProxiedRequest(r) {
		return false
	}
	return IsLoopbackAddr(r.RemoteAddr) || IsPrivateLANAddr(r.RemoteAddr)
}

// HandleHTTP serves all `/api/v1/admin/*` endpoints with independent password session auth.
func (ac *AdminConsole) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	if ac == nil {
		writeAdminError(w, http.StatusServiceUnavailable, "admin console disabled")
		return
	}
	setJSONReadDeadline(w)

	switch r.URL.Path {
	case "/api/v1/admin/status":
		ac.handleStatus(w, r)
	case "/api/v1/admin/setup":
		ac.handleSetup(w, r)
	case "/api/v1/admin/login":
		ac.handleLogin(w, r)
	case "/api/v1/admin/logout":
		ac.handleLogout(w, r)
	case "/api/v1/admin/password":
		ac.handleChangePassword(w, r)
	case "/api/v1/admin/config":
		ac.handleConfig(w, r)
	case "/api/v1/admin/pair":
		ac.handlePair(w, r)
	default:
		if strings.HasPrefix(r.URL.Path, "/api/v1/admin/devices/") {
			ac.handleDeleteDevice(w, r)
			return
		}
		http.NotFound(w, r)
	}
}

func (ac *AdminConsole) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ac.mu.RLock()
	initialized := ac.isInitializedLocked()
	ac.mu.RUnlock()

	authed := initialized && ac.verifySessionCookie(r)
	gwName := ""
	if ac.authHandler != nil {
		_, gwName = ac.authHandler.GatewayIdentity()
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"initialized":   initialized,
		"authenticated": authed,
		"setup_allowed": initialized || ac.canSetupFromRequest(r),
		"version":       ac.version,
		"port":          ac.gatewayPort,
		"gateway_name":  gwName,
	})
}

func (ac *AdminConsole) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return
	}
	if !ac.canSetupFromRequest(r) {
		writeAdminError(w, http.StatusForbidden, "出于安全限制，请在本机或私网直连打开 /admin 完成首次管理员密码初始化（或携带 MULTIGRAVITY_ADMIN_TOKEN）")
		return
	}
	rateKey := RateLimitKeyIP(ExtractClientIP(r))
	if ac.limiter != nil && !ac.limiter.Allow("admin-setup:"+rateKey, 10, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeAdminError(w, http.StatusTooManyRequests, "操作过于频繁，请稍后再试")
		return
	}

	var req struct {
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "请求参数无效")
		return
	}

	// 仅限制长度 >= 4 位，不强制任何大小写或特殊字符策略
	if utf8.RuneCountInString(req.Password) < adminMinPasswordRunes {
		writeAdminError(w, http.StatusBadRequest, "密码长度至少需要 4 位")
		return
	}
	if req.Password != req.ConfirmPassword {
		writeAdminError(w, http.StatusBadRequest, "两次输入的密码不一致")
		return
	}

	saltBytes := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, saltBytes); err != nil {
		writeAdminError(w, http.StatusInternalServerError, "无法生成随机盐")
		return
	}
	saltHex := hex.EncodeToString(saltBytes)
	hashHex := hashAdminPassword(req.Password, saltBytes)

	ac.mu.Lock()
	if ac.isInitializedLocked() {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusConflict, "管理员密码已初始化，请直接登录")
		return
	}
	ac.cfg.PasswordSalt = saltHex
	ac.cfg.PasswordHash = hashHex
	ac.cfg.PasswordVersion = 1
	ac.cfg.UpdatedAt = time.Now()
	token, err := ac.issueSessionTokenLocked()
	if err == nil {
		err = ac.saveLocked()
	}
	ac.mu.Unlock()

	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存管理员配置失败: %v", err))
		return
	}

	setAdminSessionCookie(w, r, token)
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"initialized":   true,
		"authenticated": true,
	})
}

func (ac *AdminConsole) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return
	}
	rateKey := RateLimitKeyIP(ExtractClientIP(r))
	if ac.limiter != nil && !ac.limiter.Allow("admin-login:"+rateKey, 10, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeAdminError(w, http.StatusTooManyRequests, "登录尝试过于频繁，请 1 分钟后再试")
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "请求参数无效")
		return
	}

	ac.mu.Lock()
	if !ac.isInitializedLocked() {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusConflict, "请先初始化管理员密码")
		return
	}
	ok := verifyAdminPassword(req.Password, ac.cfg.PasswordSalt, ac.cfg.PasswordHash)
	if !ok {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusUnauthorized, "密码不正确")
		return
	}
	var saveNeeded bool
	if strings.TrimSpace(ac.cfg.SessionSecret) == "" {
		saveNeeded = true
	}
	token, err := ac.issueSessionTokenLocked()
	if err == nil && saveNeeded {
		err = ac.saveLocked()
	}
	ac.mu.Unlock()

	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("签发会话失败: %v", err))
		return
	}

	setAdminSessionCookie(w, r, token)
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"authenticated": true,
	})
}

func (ac *AdminConsole) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return
	}
	clearAdminSessionCookie(w, r)
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"authenticated": false,
	})
}

func (ac *AdminConsole) requireAuthenticated(w http.ResponseWriter, r *http.Request, checkCSRF bool) bool {
	if checkCSRF && !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return false
	}
	if !ac.verifySessionCookie(r) {
		writeAdminError(w, http.StatusUnauthorized, "未登录或登录态已失效，请重新输入管理密码")
		return false
	}
	return true
}

func (ac *AdminConsole) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	if utf8.RuneCountInString(req.NewPassword) < adminMinPasswordRunes {
		writeAdminError(w, http.StatusBadRequest, "新密码长度至少需要 4 位")
		return
	}
	if req.NewPassword != req.ConfirmPassword {
		writeAdminError(w, http.StatusBadRequest, "两次输入的新密码不一致")
		return
	}

	saltBytes := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, saltBytes); err != nil {
		writeAdminError(w, http.StatusInternalServerError, "无法生成随机盐")
		return
	}
	saltHex := hex.EncodeToString(saltBytes)
	hashHex := hashAdminPassword(req.NewPassword, saltBytes)

	ac.mu.Lock()
	if !verifyAdminPassword(req.CurrentPassword, ac.cfg.PasswordSalt, ac.cfg.PasswordHash) {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusUnauthorized, "当前密码不正确")
		return
	}
	ac.cfg.PasswordSalt = saltHex
	ac.cfg.PasswordHash = hashHex
	ac.cfg.PasswordVersion++
	if ac.cfg.PasswordVersion <= 0 {
		ac.cfg.PasswordVersion = 1
	}
	ac.cfg.UpdatedAt = time.Now()
	token, err := ac.issueSessionTokenLocked()
	if err == nil {
		err = ac.saveLocked()
	}
	ac.mu.Unlock()

	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("修改密码失败: %v", err))
		return
	}

	setAdminSessionCookie(w, r, token)
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok": true,
	})
}

type adminDeviceView struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"`
	LastSeenIP string    `json:"last_seen_ip"`
	LastSeenAt time.Time `json:"last_seen_at"`
	CreatedAt  time.Time `json:"created_at"`
	E2EEReady  bool      `json:"e2ee_ready"`
}

func (ac *AdminConsole) listDeviceViews() []adminDeviceView {
	if ac.authHandler == nil {
		return []adminDeviceView{}
	}
	raw := ac.authHandler.ListPairedDevices()
	out := make([]adminDeviceView, 0, len(raw))
	for _, d := range raw {
		out = append(out, adminDeviceView{
			DeviceID:   d.DeviceID,
			DeviceName: d.DeviceName,
			Platform:   d.Platform,
			LastSeenIP: d.LastSeenIP,
			LastSeenAt: d.LastSeenAt,
			CreatedAt:  d.CreatedAt,
			E2EEReady:  d.E2EEReady,
		})
	}
	return out
}

func (ac *AdminConsole) buildConfigSnapshot(r *http.Request) map[string]any {
	ac.mu.RLock()
	cfg := ac.cfg
	ac.mu.RUnlock()

	ifaces := DetectAllLANInterfaces(ac.gatewayPort)
	lanHost := strings.TrimSpace(cfg.LANHost)
	if lanHost == "" && ac.authHandler != nil {
		lanHost = ac.authHandler.LANHost()
	}
	if lanHost == "" && len(ifaces) > 0 {
		lanHost = ifaces[0].IP
	}

	lanURL := ""
	if lanHost != "" {
		if strings.Contains(lanHost, ":") {
			lanURL = fmt.Sprintf("http://[%s]:%d", lanHost, ac.gatewayPort)
		} else {
			lanURL = fmt.Sprintf("http://%s:%d", lanHost, ac.gatewayPort)
		}
	}

	ddnsHost := ""
	pubURL := ""
	gwID, gwName := "", ""
	if ac.authHandler != nil {
		ddnsHost = ac.authHandler.DDNSHost()
		pubURL = ac.authHandler.PublicURL()
		gwID, gwName = ac.authHandler.GatewayIdentity()
	}

	detectedPublicURL := detectSuggestedPublicURL(r, ddnsHost)
	savedPublicURL := strings.TrimSpace(cfg.PublicURL)
	if savedPublicURL == "" && pubURL != "" {
		savedPublicURL = pubURL
	}
	compatMode := strings.ToLower(strings.TrimSpace(cfg.QRCompatMode))
	if compatMode != "e2ee" {
		compatMode = "compat"
	}

	return map[string]any{
		"public_url":           savedPublicURL,
		"detected_public_url":  detectedPublicURL,
		"lan_host":             lanHost,
		"lan_url":              lanURL,
		"prefer_public_direct": cfg.PreferPublicDirect,
		"qr_compat_mode":       compatMode,
		"interfaces":           ifaces,
		"devices":              ac.listDeviceViews(),
		"port":                 ac.gatewayPort,
		"version":              ac.version,
		"gateway_id":           gwID,
		"gateway_name":         gwName,
	}
}

func (ac *AdminConsole) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !ac.requireAuthenticated(w, r, false) {
			return
		}
		writeAdminJSON(w, http.StatusOK, ac.buildConfigSnapshot(r))

	case http.MethodPost:
		if !ac.requireAuthenticated(w, r, true) {
			return
		}
		var req struct {
			PublicURL          string `json:"public_url"`
			LANHost            string `json:"lan_host"`
			PreferPublicDirect *bool  `json:"prefer_public_direct"`
			QRCompatMode       string `json:"qr_compat_mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeAdminError(w, http.StatusBadRequest, "配置请求体无效")
			return
		}

		normPublicURL, hostOnly, err := normalizePublicURL(req.PublicURL)
		if err != nil {
			writeAdminError(w, http.StatusBadRequest, err.Error())
			return
		}
		normLANHost, err := normalizeLANHost(req.LANHost)
		if err != nil {
			writeAdminError(w, http.StatusBadRequest, err.Error())
			return
		}

		ac.mu.Lock()
		oldPublicURL := ac.cfg.PublicURL
		ac.cfg.PublicURL = normPublicURL
		ac.cfg.LANHost = normLANHost
		if req.PreferPublicDirect != nil {
			ac.cfg.PreferPublicDirect = *req.PreferPublicDirect
		}
		if mode := strings.ToLower(strings.TrimSpace(req.QRCompatMode)); mode == "e2ee" || mode == "compat" {
			ac.cfg.QRCompatMode = mode
		} else if ac.cfg.QRCompatMode == "" {
			ac.cfg.QRCompatMode = "compat"
		}
		ac.cfg.UpdatedAt = time.Now()
		preferDirect := ac.cfg.PreferPublicDirect
		errSave := ac.saveLocked()
		ac.mu.Unlock()

		if errSave != nil {
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", errSave))
			return
		}

		if err := ac.syncEnvOnConfigSave(oldPublicURL, normPublicURL, hostOnly, normLANHost); err != nil {
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("同步 .env 配置失败: %v", err))
			return
		}
		if ac.authHandler != nil {
			effectiveLAN := normLANHost
			if effectiveLAN == "" {
				effectiveLAN = ac.authHandler.LANHost()
			}
			ac.authHandler.SetEndpoints(effectiveLAN, hostOnly)
			ac.authHandler.SetPublicAccess(normPublicURL, preferDirect)
		}

		resp := ac.buildConfigSnapshot(r)
		resp["ok"] = true
		writeAdminJSON(w, http.StatusOK, resp)

	default:
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (ac *AdminConsole) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}

	var req struct {
		Mode      string `json:"mode"`
		PublicURL string `json:"public_url"`
		LANHost   string `json:"lan_host"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
	}

	if ac.authHandler == nil {
		writeAdminError(w, http.StatusServiceUnavailable, "pairing service unavailable")
		return
	}

	ac.mu.RLock()
	cfg := ac.cfg
	ac.mu.RUnlock()

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "compat" && mode != "e2ee" {
		mode = strings.ToLower(strings.TrimSpace(cfg.QRCompatMode))
	}
	if mode != "e2ee" {
		mode = "compat"
	}

	pubURL := strings.TrimSpace(req.PublicURL)
	if pubURL != "" {
		if norm, _, err := normalizePublicURL(pubURL); err == nil {
			pubURL = norm
		}
	} else {
		pubURL = strings.TrimSpace(cfg.PublicURL)
		if pubURL == "" {
			pubURL = detectSuggestedPublicURL(r, ac.authHandler.DDNSHost())
		}
		if pubURL == "" {
			if p := strings.TrimSpace(ac.authHandler.PublicURL()); p != "" {
				pubURL = p
			}
		}
	}

	lanHost := strings.TrimSpace(req.LANHost)
	if lanHost != "" {
		if normLAN, err := normalizeLANHost(lanHost); err == nil {
			lanHost = normLAN
		}
	} else {
		lanHost = strings.TrimSpace(cfg.LANHost)
		if lanHost == "" {
			lanHost = ac.authHandler.LANHost()
		}
		if lanHost == "" {
			if ifaces := DetectAllLANInterfaces(ac.gatewayPort); len(ifaces) > 0 {
				lanHost = ifaces[0].IP
			}
		}
	}

	session, err := ac.authHandler.IssuePairingSession(DefaultPairingTTL)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("生成配对码失败: %v", err))
		return
	}

	uri, resolvedPubURL, resolvedLANURL := BuildAdminPairingURI(AdminPairingURIOptions{
		Code:        session.Code,
		PublicURL:   pubURL,
		LANHost:     lanHost,
		GatewayPort: ac.gatewayPort,
		E2EEPubKey:  ac.authHandler.E2EEPubKey(),
		CompatMode:  mode,
	})

	svg, matrixSize, err := GenerateHighCompatQRSVG(uri)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("生成二维码失败: %v", err))
		return
	}

	expiresInSec := int(time.Until(session.ExpiresAt).Seconds())
	if expiresInSec < 1 {
		expiresInSec = int(DefaultPairingTTL.Seconds())
	}

	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"code":               session.Code,
		"uri":                uri,
		"svg":                svg,
		"matrix_size":        matrixSize,
		"mode":               mode,
		"expires_at":         session.ExpiresAt,
		"expires_in_seconds": expiresInSec,
		"public_url":         resolvedPubURL,
		"lan_url":            resolvedLANURL,
	})
}

func (ac *AdminConsole) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}
	if ac.authHandler == nil {
		writeAdminError(w, http.StatusServiceUnavailable, "device store unavailable")
		return
	}

	targetID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/devices/"))
	if targetID == "" {
		writeAdminError(w, http.StatusBadRequest, "device_id is required")
		return
	}
	if err := ac.authHandler.RemovePairedDevice(targetID); err != nil {
		writeAdminError(w, http.StatusNotFound, err.Error())
		return
	}

	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"device_id": targetID,
		"devices":   ac.listDeviceViews(),
	})
}
