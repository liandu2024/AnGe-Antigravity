package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	oidcStateTTL           = 10 * time.Minute
	oidcMaxPendingStates   = 500
	oidcProviderCacheTTL   = 10 * time.Minute
	oidcCallbackFlightTTL  = 20 * time.Second
	oidcMaxCallbackFlights = 200
	mobileExchangeTTL      = 60 * time.Second
	mobileMaxExchangeCode  = 200
)

type pendingOIDCState struct {
	Nonce               string
	IDPVerifier         string
	Mode                string // "login" | "bind"
	BindUserID          string
	Client              string // "web" | "mobile"
	MobileCodeChallenge string
	RedirectURI         string
	NextURL             string
	IssuerURL           string
	CreatedAt           time.Time
}

type pendingMobileExchange struct {
	UserID        string
	CodeChallenge string
	ClientType    string
	ClientName    string
	CreatedAt     time.Time
}

// OIDCTestResult summarizes a live OIDC Discovery probe.
type OIDCTestResult struct {
	OK                    bool   `json:"ok"`
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri,omitempty"`
	UserInfoEndpoint      string `json:"userinfo_endpoint,omitempty"`
}

type cachedOIDCProvider struct {
	provider  *oidc.Provider
	fetchedAt time.Time
}

type oidcProviderCacheKey struct {
	issuer       string
	allowPrivate bool
}

type oidcCallbackOutcome struct {
	state        pendingOIDCState
	redirectURL  string
	errCode      string
	errMsg       string
	errField     string
	loginUserID  string
	loginCreated bool
}

type oidcCallbackFlight struct {
	code      string
	createdAt time.Time
	done      chan struct{}
	outcome   oidcCallbackOutcome
	delivered bool
}

// OIDCManager coordinates single-provider OIDC Discovery, Authorization Code + PKCE flows,
// state/nonce tracking, and mobile system-browser PKCE one-time code handoff.
type OIDCManager struct {
	mu              sync.Mutex
	states          map[string]pendingOIDCState
	callbackFlights map[string]*oidcCallbackFlight
	mobileCodes     map[string]pendingMobileExchange
	providers       map[oidcProviderCacheKey]cachedOIDCProvider
	httpClients     map[bool]*http.Client
	httpClientHook  func(allowPrivate bool) *http.Client // optional test override
}

// NewOIDCManager initializes an OIDCManager.
func NewOIDCManager() *OIDCManager {
	return &OIDCManager{
		states:          make(map[string]pendingOIDCState),
		callbackFlights: make(map[string]*oidcCallbackFlight),
		mobileCodes:     make(map[string]pendingMobileExchange),
		providers:       make(map[oidcProviderCacheKey]cachedOIDCProvider),
		httpClients:     make(map[bool]*http.Client),
	}
}

func isCloudMetadataOrLinkLocal(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Explicitly block AWS/GCP/Azure metadata IP 169.254.169.254 and Alibaba 100.100.100.200.
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 169 && v4[1] == 254 {
			return true
		}
		if v4[0] == 100 && v4[1] == 100 && v4[2] == 100 && v4[3] == 200 {
			return true
		}
	}
	return false
}

func isBlockedOIDCIP(ip net.IP, allowPrivate bool) bool {
	if isCloudMetadataOrLinkLocal(ip) {
		return true
	}
	if ip.IsLoopback() {
		return !allowPrivate
	}
	if ip.IsPrivate() {
		return !allowPrivate
	}
	return false
}

func (m *OIDCManager) newHTTPClient(allowPrivate bool) *http.Client {
	if m != nil && m.httpClientHook != nil {
		return m.httpClientHook(allowPrivate)
	}
	if m != nil {
		m.mu.Lock()
		if existing, ok := m.httpClients[allowPrivate]; ok && existing != nil {
			m.mu.Unlock()
			return existing
		}
		m.mu.Unlock()
	}
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses resolved for %s", host)
			}
			var allowedIP net.IP
			for _, ipAddr := range ips {
				if isBlockedOIDCIP(ipAddr.IP, allowPrivate) {
					return nil, fmt.Errorf("blocked OIDC target IP %s (SSRF policy)", ipAddr.IP.String())
				}
				if allowedIP == nil {
					allowedIP = ipAddr.IP
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(allowedIP.String(), port))
		},
	}
	cli := &http.Client{
		Transport: tr,
		Timeout:   20 * time.Second,
	}
	if m != nil {
		m.mu.Lock()
		if m.httpClients == nil {
			m.httpClients = make(map[bool]*http.Client)
		}
		if existing, ok := m.httpClients[allowPrivate]; ok && existing != nil {
			m.mu.Unlock()
			return existing
		}
		m.httpClients[allowPrivate] = cli
		m.mu.Unlock()
	}
	return cli
}

// getProvider returns a cached *oidc.Provider for (issuer, allowPrivate) when fresh,
// avoiding redundant Discovery + TLS handshakes on every callback while keeping JWKS cached.
func (m *OIDCManager) getProvider(ctx context.Context, issuerURL string, allowPrivate bool, forceRefresh bool) (*oidc.Provider, error) {
	iss := normalizeIssuerURL(issuerURL)
	key := oidcProviderCacheKey{issuer: iss, allowPrivate: allowPrivate}
	if !forceRefresh && m != nil {
		m.mu.Lock()
		if cached, ok := m.providers[key]; ok && cached.provider != nil && time.Since(cached.fetchedAt) < oidcProviderCacheTTL {
			m.mu.Unlock()
			return cached.provider, nil
		}
		m.mu.Unlock()
	}

	reqCtx := oidc.ClientContext(ctx, m.newHTTPClient(allowPrivate))
	provider, err := oidc.NewProvider(reqCtx, iss)
	if err != nil {
		return nil, err
	}
	if m != nil {
		m.mu.Lock()
		if m.providers == nil {
			m.providers = make(map[oidcProviderCacheKey]cachedOIDCProvider)
		}
		m.providers[key] = cachedOIDCProvider{
			provider:  provider,
			fetchedAt: time.Now(),
		}
		m.mu.Unlock()
	}
	return provider, nil
}

func randomURLToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ResolveOIDCRedirectURI computes the canonical OIDC callback URL.
func ResolveOIDCRedirectURI(r *http.Request, publicURL string) string {
	if pub := strings.TrimRight(strings.TrimSpace(publicURL), "/"); pub != "" {
		return pub + "/api/v1/auth/oidc/callback"
	}
	if r == nil {
		return ""
	}
	scheme := "http"
	if IsHTTPSRequest(r) {
		scheme = "https"
	}
	host := strings.TrimSpace(EffectiveRequestHost(r))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host + "/api/v1/auth/oidc/callback"
}

// TestDiscovery probes the OIDC Discovery document and returns discovered endpoints.
func (m *OIDCManager) TestDiscovery(ctx context.Context, issuerURL string, allowPrivate bool) (*OIDCTestResult, error) {
	iss := normalizeIssuerURL(issuerURL)
	if iss == "" {
		return nil, errors.New("Issuer URL 不能为空")
	}
	u, err := url.Parse(iss)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, errors.New("Issuer URL 格式无效")
	}

	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	provider, err := m.getProvider(probeCtx, iss, allowPrivate, true)
	if err != nil {
		return nil, fmt.Errorf("OIDC 自动发现失败: %w", err)
	}
	var claims struct {
		Issuer                string `json:"issuer"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		JWKSURI               string `json:"jwks_uri"`
		UserInfoEndpoint      string `json:"userinfo_endpoint"`
	}
	_ = provider.Claims(&claims)
	ep := provider.Endpoint()
	res := &OIDCTestResult{
		OK:                    true,
		Issuer:                firstNonEmptyStr(claims.Issuer, iss),
		AuthorizationEndpoint: firstNonEmptyStr(claims.AuthorizationEndpoint, ep.AuthURL),
		TokenEndpoint:         firstNonEmptyStr(claims.TokenEndpoint, ep.TokenURL),
		JWKSURI:               claims.JWKSURI,
		UserInfoEndpoint:      claims.UserInfoEndpoint,
	}
	return res, nil
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (m *OIDCManager) pruneStatesLocked(now time.Time) {
	for k, st := range m.states {
		if now.Sub(st.CreatedAt) > oidcStateTTL {
			delete(m.states, k)
		}
	}
	if len(m.states) >= oidcMaxPendingStates {
		var oldestKey string
		var oldestTime time.Time
		for k, st := range m.states {
			if oldestKey == "" || st.CreatedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = st.CreatedAt
			}
		}
		if oldestKey != "" {
			delete(m.states, oldestKey)
		}
	}
}

func (m *OIDCManager) pruneCallbackFlightsLocked(now time.Time) {
	for k, fl := range m.callbackFlights {
		if now.Sub(fl.createdAt) > oidcCallbackFlightTTL {
			delete(m.callbackFlights, k)
		}
	}
	if len(m.callbackFlights) >= oidcMaxCallbackFlights {
		var oldestKey string
		var oldestTime time.Time
		for k, fl := range m.callbackFlights {
			if oldestKey == "" || fl.createdAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = fl.createdAt
			}
		}
		if oldestKey != "" {
			delete(m.callbackFlights, oldestKey)
		}
	}
}

func (m *OIDCManager) pruneMobileCodesLocked(now time.Time) {
	for k, mc := range m.mobileCodes {
		if now.Sub(mc.CreatedAt) > mobileExchangeTTL {
			delete(m.mobileCodes, k)
		}
	}
	if len(m.mobileCodes) >= mobileMaxExchangeCode {
		var oldestKey string
		var oldestTime time.Time
		for k, mc := range m.mobileCodes {
			if oldestKey == "" || mc.CreatedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = mc.CreatedAt
			}
		}
		if oldestKey != "" {
			delete(m.mobileCodes, oldestKey)
		}
	}
}

// StartAuth initiates an OIDC Authorization Code + PKCE (S256) + state + nonce redirect.
func (m *OIDCManager) StartAuth(
	w http.ResponseWriter,
	r *http.Request,
	cfg OIDCConfig,
	clientSecret string,
	publicURL string,
	mode string,
	bindUserID string,
) {
	if !cfg.Enabled || strings.TrimSpace(cfg.IssuerURL) == "" || strings.TrimSpace(cfg.ClientID) == "" {
		redirectOIDCStartError(w, r, mode, "oidc_disabled", "管理员尚未启用或完整配置 OIDC 登录")
		return
	}

	clientKind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("client")))
	if clientKind != "mobile" {
		clientKind = "web"
	}
	mobileChallenge := strings.TrimSpace(r.URL.Query().Get("code_challenge"))
	if clientKind == "mobile" && len(mobileChallenge) < 32 {
		writeAuthJSON(w, http.StatusBadRequest, map[string]string{
			"error": "mobile OIDC login requires a valid PKCE S256 code_challenge",
		})
		return
	}

	redirectURI := ResolveOIDCRedirectURI(r, publicURL)
	if redirectURI == "" {
		redirectOIDCStartError(w, r, mode, "oidc_redirect_uri_invalid", "无法解析 OIDC 回调地址，请先在网络地址中配置反向代理地址")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	provider, err := m.getProvider(ctx, cfg.IssuerURL, cfg.AllowPrivateDiscovery, false)
	if err != nil {
		auditWarn("OIDC_DISCOVERY_FAILED", "issuer", cfg.IssuerURL, "err", err)
		redirectOIDCStartError(w, r, mode, "oidc_discovery_failed", "连接 OIDC 提供方失败，请稍后重试或联系管理员")
		return
	}

	state, err1 := randomURLToken(24)
	nonce, err2 := randomURLToken(24)
	if err1 != nil || err2 != nil {
		redirectOIDCStartError(w, r, mode, "internal_error", "无法生成 OIDC 会话参数")
		return
	}
	idpVerifier := oauth2.GenerateVerifier()

	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	oauthCfg := oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       scopes,
	}

	m.mu.Lock()
	m.pruneStatesLocked(time.Now())
	m.states[state] = pendingOIDCState{
		Nonce:               nonce,
		IDPVerifier:         idpVerifier,
		Mode:                mode,
		BindUserID:          bindUserID,
		Client:              clientKind,
		MobileCodeChallenge: mobileChallenge,
		RedirectURI:         redirectURI,
		NextURL:             oidcNextURL(r.URL.Query().Get("next")),
		IssuerURL:           normalizeIssuerURL(cfg.IssuerURL),
		CreatedAt:           time.Now(),
	}
	m.mu.Unlock()

	authOpts := []oauth2.AuthCodeOption{
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(idpVerifier),
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("prompt")), "login") {
		authOpts = append(authOpts, oauth2.SetAuthURLParam("prompt", "login"))
	}

	authURL := oauthCfg.AuthCodeURL(state, authOpts...)
	auditInfo("OIDC_AUTH_START", "client", clientKind, "mode", mode, "ip", ExtractClientIP(r))
	http.Redirect(w, r, authURL, http.StatusFound)
}

// HandleCallback processes GET /api/v1/auth/oidc/callback.
func (m *OIDCManager) HandleCallback(
	w http.ResponseWriter,
	r *http.Request,
	users *UsersStore,
	sessions *SessionStore,
) {
	startedAt := time.Now()
	clientIP := ExtractClientIP(r)
	q := r.URL.Query()
	stateKey := strings.TrimSpace(q.Get("state"))
	if stateKey == "" {
		auditWarn("OIDC_CALLBACK_INVALID_STATE", "reason", "missing_state", "ip", clientIP)
		pendingOIDCState{}.redirectError(w, r, "oidc_invalid_state", "OIDC 登录状态无效或已过期，请重新登录")
		return
	}

	errCode := strings.TrimSpace(q.Get("error"))
	code := strings.TrimSpace(q.Get("code"))

	var (
		st          pendingOIDCState
		flight      *oidcCallbackFlight
		joined      bool
		stateExists bool
	)

	m.mu.Lock()
	now := time.Now()
	m.pruneCallbackFlightsLocked(now)
	if existingState, ok := m.states[stateKey]; ok {
		delete(m.states, stateKey)
		st = existingState
		stateExists = true
		if errCode == "" && code != "" && now.Sub(st.CreatedAt) <= oidcStateTTL {
			flight = &oidcCallbackFlight{
				code:      code,
				createdAt: now,
				done:      make(chan struct{}),
			}
			if m.callbackFlights == nil {
				m.callbackFlights = make(map[string]*oidcCallbackFlight)
			}
			m.callbackFlights[stateKey] = flight
		}
	} else if existingFlight, ok := m.callbackFlights[stateKey]; ok &&
		!existingFlight.delivered &&
		now.Sub(existingFlight.createdAt) <= oidcCallbackFlightTTL &&
		code != "" &&
		subtle.ConstantTimeCompare([]byte(existingFlight.code), []byte(code)) == 1 {
		// Client aborted its first callback connection (e.g. Android Custom Tabs / browser retry)
		// and re-sent the exact same (state, code) pair; attach to the in-flight/completed exchange.
		flight = existingFlight
		joined = true
	}
	m.mu.Unlock()

	if joined && flight != nil {
		select {
		case <-flight.done:
		case <-r.Context().Done():
			auditWarn("OIDC_CALLBACK_CLIENT_CANCELED", "stage", "joined_wait", "ip", clientIP, "elapsed_ms", time.Since(startedAt).Milliseconds())
			return
		}
		m.deliverCallbackOutcome(w, r, stateKey, flight, sessions, clientIP, startedAt, true)
		return
	}

	if !stateExists || time.Since(st.CreatedAt) > oidcStateTTL {
		auditWarn("OIDC_CALLBACK_STATE_EXPIRED", "ip", clientIP, "ua", r.UserAgent(), "sec_purpose", r.Header.Get("Sec-Purpose"))
		st.redirectError(w, r, "oidc_state_expired", "OIDC 登录状态已过期，请重试")
		return
	}

	if errCode != "" {
		desc := strings.TrimSpace(q.Get("error_description"))
		auditWarn("OIDC_PROVIDER_ERROR", "error", errCode, "desc", desc, "client", st.Client, "ip", clientIP)
		st.redirectError(w, r, "oidc_provider_error", firstNonEmptyStr(desc, errCode))
		return
	}

	if code == "" {
		auditWarn("OIDC_CALLBACK_MISSING_CODE", "client", st.Client, "ip", clientIP)
		st.redirectError(w, r, "oidc_missing_code", "OIDC 回调缺少授权码")
		return
	}

	// Execute IdP discovery, token exchange, ID token verification, and user lookup/provisioning
	// on a detached server context so a premature mobile browser disconnect cannot abort the
	// one-time authorization code exchange mid-flight.
	go func() {
		flight.outcome = m.completeCallbackExchange(st, code, users, clientIP)
		close(flight.done)
	}()

	select {
	case <-flight.done:
	case <-r.Context().Done():
		auditWarn("OIDC_CALLBACK_CLIENT_CANCELED", "client", st.Client, "ip", clientIP, "ua", r.UserAgent(), "sec_fetch_mode", r.Header.Get("Sec-Fetch-Mode"), "sec_purpose", r.Header.Get("Sec-Purpose"), "elapsed_ms", time.Since(startedAt).Milliseconds())
		return
	}

	m.deliverCallbackOutcome(w, r, stateKey, flight, sessions, clientIP, startedAt, false)
}

func (m *OIDCManager) completeCallbackExchange(
	st pendingOIDCState,
	code string,
	users *UsersStore,
	clientIP string,
) oidcCallbackOutcome {
	cfg, secret, err := users.OIDCConfigRuntime()
	if err != nil || !cfg.Enabled || normalizeIssuerURL(cfg.IssuerURL) != st.IssuerURL {
		return oidcCallbackOutcome{state: st, errCode: "oidc_config_changed", errMsg: "OIDC 配置已变更或已停用，请重新发起登录"}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	httpClient := m.newHTTPClient(cfg.AllowPrivateDiscovery)
	ctx = oidc.ClientContext(ctx, httpClient)

	provider, err := m.getProvider(ctx, st.IssuerURL, cfg.AllowPrivateDiscovery, false)
	if err != nil {
		auditWarn("OIDC_CALLBACK_DISCOVERY_FAILED", "client", st.Client, "ip", clientIP, "err", err)
		return oidcCallbackOutcome{state: st, errCode: "oidc_discovery_failed", errMsg: "验证 OIDC 提供方失败"}
	}

	oauthCfg := oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: secret,
		RedirectURL:  st.RedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       cfg.Scopes,
	}

	tok, err := oauthCfg.Exchange(ctx, code, oauth2.VerifierOption(st.IDPVerifier))
	if err != nil {
		auditWarn("OIDC_TOKEN_EXCHANGE_FAILED", "client", st.Client, "ip", clientIP, "err", err)
		return oidcCallbackOutcome{state: st, errCode: "oidc_exchange_failed", errMsg: "OIDC 换取令牌失败，请检查 Client Secret 与回调地址配置"}
	}

	rawIDToken, ok := tok.Extra("id_token").(string)
	if !ok || strings.TrimSpace(rawIDToken) == "" {
		return oidcCallbackOutcome{state: st, errCode: "oidc_missing_id_token", errMsg: "OIDC 提供方未返回 id_token"}
	}

	verifier := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID})
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		auditWarn("OIDC_ID_TOKEN_INVALID", "client", st.Client, "ip", clientIP, "err", err)
		return oidcCallbackOutcome{state: st, errCode: "oidc_invalid_token", errMsg: "OIDC 身份令牌校验失败"}
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(st.Nonce)) != 1 {
		auditWarn("OIDC_NONCE_MISMATCH", "client", st.Client, "ip", clientIP)
		return oidcCallbackOutcome{state: st, errCode: "oidc_nonce_mismatch", errMsg: "OIDC 安全校验失败（nonce 不匹配）"}
	}

	var claims struct {
		Sub               string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Name              string `json:"name"`
		Email             string `json:"email"`
		EmailVerified     bool   `json:"email_verified"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return oidcCallbackOutcome{state: st, errCode: "oidc_claims_invalid", errMsg: "无法解析 OIDC 用户声明"}
	}
	sub := firstNonEmptyStr(claims.Sub, idToken.Subject)
	issuer := normalizeIssuerURL(firstNonEmptyStr(idToken.Issuer, st.IssuerURL))

	// Explicit self-binding flow for an already authenticated user.
	if st.Mode == "bind" && st.BindUserID != "" {
		if _, err := users.BindOIDCToUser(st.BindUserID, issuer, sub, verifiedOIDCEmail(claims.Email, claims.EmailVerified)); err != nil {
			codeName := "oidc_bind_failed"
			if errors.Is(err, ErrOIDCAlreadyBound) {
				codeName = "oidc_already_bound"
			}
			return oidcCallbackOutcome{state: st, errCode: codeName, errMsg: "OIDC 账号绑定失败"}
		}
		auditInfo("OIDC_BIND_SUCCESS", "user_id", st.BindUserID, "issuer", issuer, "ip", clientIP)
		return oidcCallbackOutcome{state: st, redirectURL: "/admin?oidc_bound=1#security"}
	}

	// Standard login / zero-permission auto-provisioning flow.
	user, created, err := users.FindOrProvisionOIDCUser(
		issuer,
		sub,
		claims.PreferredUsername,
		claims.Name,
		claims.Email,
		claims.EmailVerified,
	)
	if err != nil {
		var conflictErr *OIDCConflictError
		switch {
		case errors.As(err, &conflictErr):
			auditWarn("OIDC_CONFLICT_REJECTED", "field", conflictErr.Field, "client", st.Client, "ip", clientIP)
			return oidcCallbackOutcome{state: st, errCode: "oidc_conflict", errField: conflictErr.Field}
		case errors.Is(err, ErrUserDisabled):
			auditWarn("OIDC_LOGIN_DISABLED", "sub", sub, "client", st.Client, "ip", clientIP)
			return oidcCallbackOutcome{state: st, errCode: "user_disabled", errMsg: "该账号已被管理员禁用"}
		case errors.Is(err, ErrOIDCPendingCapReached):
			auditWarn("OIDC_PENDING_CAP_REACHED", "client", st.Client, "ip", clientIP)
			return oidcCallbackOutcome{state: st, errCode: "oidc_pending_limit", errMsg: "待分配权限的新增 OIDC 账号数量已达上限，请联系管理员清理或授权"}
		default:
			auditError("OIDC_PROVISION_ERROR", "err", err)
			return oidcCallbackOutcome{state: st, errCode: "oidc_login_failed", errMsg: "OIDC 登录失败"}
		}
	}

	if created {
		auditInfo("OIDC_USER_PROVISIONED_ZERO_PERM", "user_id", user.ID, "username", user.Username, "issuer", issuer, "client", st.Client, "ip", clientIP)
	} else {
		auditInfo("OIDC_LOGIN_SUCCESS", "user_id", user.ID, "username", user.Username, "client", st.Client, "ip", clientIP)
	}
	return oidcCallbackOutcome{
		state:        st,
		loginUserID:  user.ID,
		loginCreated: created,
	}
}

func (m *OIDCManager) deliverCallbackOutcome(
	w http.ResponseWriter,
	r *http.Request,
	stateKey string,
	flight *oidcCallbackFlight,
	sessions *SessionStore,
	clientIP string,
	startedAt time.Time,
	reused bool,
) {
	if r.Context().Err() != nil {
		auditWarn("OIDC_CALLBACK_CLIENT_CANCELED", "stage", "before_deliver", "client", flight.outcome.state.Client, "ip", clientIP, "elapsed_ms", time.Since(startedAt).Milliseconds())
		return
	}

	// Claim single-use delivery atomically so concurrent duplicate requests can never double-issue sessions or codes.
	m.mu.Lock()
	if flight.delivered {
		m.mu.Unlock()
		auditWarn("OIDC_CALLBACK_STATE_EXPIRED", "reason", "already_delivered", "ip", clientIP)
		flight.outcome.state.redirectError(w, r, "oidc_state_expired", "OIDC 登录状态已过期，请重试")
		return
	}
	flight.delivered = true
	delete(m.callbackFlights, stateKey)
	m.mu.Unlock()

	out := flight.outcome
	st := out.state
	if out.errCode != "" {
		st.redirectFailure(w, r, out.errCode, out.errMsg, out.errField)
		return
	}
	if out.redirectURL != "" {
		http.Redirect(w, r, out.redirectURL, http.StatusFound)
		return
	}

	// Mobile client: issue 60s single-use PKCE-bound exchange code and redirect back to custom scheme.
	if st.Client == "mobile" {
		exCode, err := randomURLToken(32)
		if err != nil {
			st.redirectError(w, r, "internal_error", "无法签发移动端回调凭据")
			return
		}
		clientType := detectMobileClientType(r.UserAgent())
		m.mu.Lock()
		m.pruneMobileCodesLocked(time.Now())
		m.mobileCodes[exCode] = pendingMobileExchange{
			UserID:        out.loginUserID,
			CodeChallenge: st.MobileCodeChallenge,
			ClientType:    clientType,
			CreatedAt:     time.Now(),
		}
		m.mu.Unlock()

		auditInfo("MOBILE_OIDC_REDIRECT", "user_id", out.loginUserID, "client", clientType, "reused_flight", reused, "elapsed_ms", time.Since(startedAt).Milliseconds(), "ip", clientIP)
		target := "agy://auth/callback?code=" + url.QueryEscape(exCode)
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	// Use the local destination recorded before leaving the gateway.
	_, rawTok, err := sessions.CreateSession(out.loginUserID, "web", "", r.UserAgent(), clientIP)
	if err != nil {
		st.redirectError(w, r, "session_error", "签发会话失败")
		return
	}
	SetSessionCookie(w, r, rawTok)
	http.Redirect(w, r, firstNonEmptyStr(st.NextURL, "/"), http.StatusFound)
}

func detectMobileClientType(ua string) string {
	low := strings.ToLower(ua)
	if strings.Contains(low, "android") {
		return "android"
	}
	return "ios"
}

// HandleMobileExchange handles POST /api/v1/auth/mobile-exchange inside the mobile WebView.
func (m *OIDCManager) HandleMobileExchange(
	w http.ResponseWriter,
	r *http.Request,
	users *UsersStore,
	sessions *SessionStore,
	loginView func(*UserRecord, string) UserPublicView,
) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	setJSONReadDeadline(w)

	var req struct {
		Code         string `json:"code"`
		CodeVerifier string `json:"code_verifier"`
		ClientType   string `json:"client_type,omitempty"`
		ClientName   string `json:"client_name,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_json", "请求参数无效")
		return
	}
	code := strings.TrimSpace(req.Code)
	verifier := strings.TrimSpace(req.CodeVerifier)
	if code == "" || len(verifier) < 32 {
		writeAuthError(w, http.StatusBadRequest, "invalid_exchange", "交换码或 PKCE 校验码无效")
		return
	}

	m.mu.Lock()
	entry, ok := m.mobileCodes[code]
	if ok {
		delete(m.mobileCodes, code)
	}
	m.mu.Unlock()

	if !ok || time.Since(entry.CreatedAt) > mobileExchangeTTL {
		auditWarn("MOBILE_OIDC_EXCHANGE_EXPIRED", "ip", ExtractClientIP(r))
		writeAuthError(w, http.StatusUnauthorized, "exchange_expired", "移动端 OIDC 交换码无效或已过期，请重新登录")
		return
	}

	// Verify PKCE S256: base64url(sha256(verifier)) == entry.CodeChallenge
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(computed), []byte(entry.CodeChallenge)) != 1 {
		auditWarn("MOBILE_OIDC_PKCE_MISMATCH", "ip", ExtractClientIP(r))
		writeAuthError(w, http.StatusUnauthorized, "pkce_mismatch", "PKCE 校验失败")
		return
	}

	user, exists := users.GetUserByID(entry.UserID)
	if !exists || !user.Enabled {
		writeAuthError(w, http.StatusForbidden, "user_disabled", "账号不存在或已被管理员禁用")
		return
	}

	ct := firstNonEmptyStr(req.ClientType, entry.ClientType, "ios")
	rec, rawTok, err := sessions.CreateSession(user.ID, ct, req.ClientName, r.UserAgent(), ExtractClientIP(r))
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "session_error", "创建登录会话失败")
		return
	}
	SetSessionCookie(w, r, rawTok)
	auditInfo("MOBILE_OIDC_EXCHANGE_SUCCESS", "user_id", user.ID, "session_id", rec.SessionID, "client", ct, "ip", ExtractClientIP(r))
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"session_id": rec.SessionID,
		"user":       loginView(user, rec.SessionID),
	})
}

// oidcNextURL accepts the gateway's browser entry points and conversation links.
// Keep the original query and fragment, including any encoded thread or node IDs.
func oidcNextURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n\t") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host != "" || u.IsAbs() || strings.ContainsAny(u.Path, "\\\r\n\t") {
		return ""
	}
	entry := strings.TrimSuffix(u.Path, "/")
	if entry == "" && u.Path == "/" {
		return raw
	}
	if entry != path.Clean(u.Path) {
		return ""
	}
	switch entry {
	case "/admin", "/chatgpt", "/desktop", "/history", "/index.html", "/pwa":
		return raw
	}
	if strings.HasPrefix(entry, "/c/") {
		return raw
	}
	return ""
}

func redirectOIDCStartError(w http.ResponseWriter, r *http.Request, mode, code, msg string) {
	q := r.URL.Query()
	st := pendingOIDCState{
		Mode:    mode,
		Client:  strings.ToLower(strings.TrimSpace(q.Get("client"))),
		NextURL: oidcNextURL(q.Get("next")),
	}
	st.redirectError(w, r, code, msg)
}

func (st pendingOIDCState) redirectError(w http.ResponseWriter, r *http.Request, code, msg string) {
	st.redirectFailure(w, r, code, msg, "")
}

func (st pendingOIDCState) redirectFailure(w http.ResponseWriter, r *http.Request, code, msg, field string) {
	if st.Mode == "bind" {
		http.Redirect(w, r, "/admin?oidc_error="+url.QueryEscape(code)+"#security", http.StatusFound)
		return
	}
	q := make(url.Values)
	if field != "" {
		q.Set("conflict_field", field)
	}
	if st.Client == "mobile" {
		q.Set("error", code)
		if msg != "" {
			q.Set("message", msg)
		}
		http.Redirect(w, r, "agy://auth/callback?"+q.Encode(), http.StatusFound)
		return
	}
	q.Set("auth_error", code)
	if st.NextURL != "" {
		q.Set("next", st.NextURL)
	}
	http.Redirect(w, r, "/auth?"+q.Encode(), http.StatusFound)
}

// ComputePKCEChallenge computes RFC 7636 S256 code_challenge from verifier (helper for tests/CLI).
func ComputePKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
