package auth

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// mockOIDCProvider spins up a real RS256 OIDC provider supporting Discovery, JWKS, PKCE S256, and Token Exchange.
type mockOIDCProvider struct {
	srv          *httptest.Server
	privKey      *rsa.PrivateKey
	kid          string
	nextClaims   map[string]any
	authCodes    map[string]mockAuthCode
	expectClient string
	issuerSuffix string
}

type mockAuthCode struct {
	Nonce         string
	CodeChallenge string
	Claims        map[string]any
}

func newMockOIDCProvider(t *testing.T, clientID string) *mockOIDCProvider {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	m := &mockOIDCProvider{
		privKey:      priv,
		kid:          "test-key-1",
		authCodes:    make(map[string]mockAuthCode),
		expectClient: clientID,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		iss := m.srv.URL
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                iss + m.issuerSuffix,
			"authorization_endpoint":                iss + "/authorize",
			"token_endpoint":                        iss + "/token",
			"jwks_uri":                              iss + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		pub := &m.privKey.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{
					"kty": "RSA",
					"use": "sig",
					"alg": "RS256",
					"kid": m.kid,
					"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
				},
			},
		})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code := "mock_code_" + q.Get("state")[:8]
		claimsCopy := make(map[string]any, len(m.nextClaims))
		for k, v := range m.nextClaims {
			claimsCopy[k] = v
		}
		m.authCodes[code] = mockAuthCode{
			Nonce:         q.Get("nonce"),
			CodeChallenge: q.Get("code_challenge"),
			Claims:        claimsCopy,
		}
		redir := q.Get("redirect_uri") + "?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(q.Get("state"))
		http.Redirect(w, r, redir, http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		code := r.FormValue("code")
		verifier := r.FormValue("code_verifier")
		ac, ok := m.authCodes[code]
		if !ok {
			http.Error(w, "invalid_grant", http.StatusBadRequest)
			return
		}
		if ac.CodeChallenge != "" && ComputePKCEChallenge(verifier) != ac.CodeChallenge {
			http.Error(w, "pkce_mismatch", http.StatusBadRequest)
			return
		}
		idToken := m.signIDToken(ac.Claims, ac.Nonce)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     idToken,
		})
	})
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockOIDCProvider) signIDToken(extra map[string]any, nonce string) string {
	hdr, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": m.kid})
	now := time.Now().Unix()
	payload := map[string]any{
		"iss":   m.srv.URL + m.issuerSuffix,
		"aud":   m.expectClient,
		"iat":   now,
		"exp":   now + 600,
		"nonce": nonce,
	}
	for k, v := range extra {
		payload[k] = v
	}
	pl, _ := json.Marshal(payload)
	signingInput := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pl)
	h := sha256.Sum256([]byte(signingInput))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, m.privKey, crypto.SHA256, h[:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOIDCWebZeroPermProvisionConflictAndMobilePKCE(t *testing.T) {
	dir := t.TempDir()
	users, err := NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sessions.Close()

	if _, err := users.InitAdmin("AdminPassword123", "AdminPassword123"); err != nil {
		t.Fatal(err)
	}

	idp := newMockOIDCProvider(t, "agy-client")
	en := true
	iss := idp.srv.URL
	cid := "agy-client"
	sec := "client-secret-123"
	allowPriv := true
	if _, _, err := users.SetOIDCConfig(UpdateOIDCInput{
		Enabled:               &en,
		IssuerURL:             &iss,
		ClientID:              &cid,
		ClientSecret:          &sec,
		AllowPrivateDiscovery: &allowPriv,
	}); err != nil {
		t.Fatal(err)
	}

	h := NewAccountHandler(users, sessions, "2.0.0")
	defer h.Close()
	h.oidcMgr.httpClientHook = func(bool) *http.Client { return idp.srv.Client() }

	gwMux := http.NewServeMux()
	gwMux.HandleFunc("/api/v1/auth/", h.HandleAuthRoutes)
	gwSrv := httptest.NewServer(gwMux)
	defer gwSrv.Close()
	h.SetHooks(func() string { return gwSrv.URL }, nil, func() (string, string) { return "gw_test", "TestGW" }, nil, nil)

	// 1. Live Discovery test passes.
	disc, err := h.oidcMgr.TestDiscovery(t.Context(), iss, true)
	if err != nil || !disc.OK || disc.Issuer != iss {
		t.Fatalf("TestDiscovery failed: res=%+v err=%v", disc, err)
	}

	// 2. Web OIDC flow: brand-new external user "alice" -> auto-created with ZERO permissions + agy_sess cookie.
	idp.nextClaims = map[string]any{
		"sub":                "sub-alice-001",
		"preferred_username": "alice",
		"name":               "Alice Chen",
		"email":              "alice@studio.dev",
		"email_verified":     true,
	}
	noFollow := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	r1, err := noFollow.Get(gwSrv.URL + "/api/v1/auth/oidc/start?client=web")
	if err != nil || r1.StatusCode != http.StatusFound {
		t.Fatalf("start failed: %v status=%d", err, r1.StatusCode)
	}
	r2, err := noFollow.Get(r1.Header.Get("Location"))
	if err != nil || r2.StatusCode != http.StatusFound {
		t.Fatalf("authorize failed: %v status=%d", err, r2.StatusCode)
	}
	r3, err := noFollow.Get(r2.Header.Get("Location"))
	if err != nil || r3.StatusCode != http.StatusFound || r3.Header.Get("Location") != "/" {
		t.Fatalf("callback failed: %v status=%d loc=%q", err, r3.StatusCode, r3.Header.Get("Location"))
	}
	var sessCookie *http.Cookie
	for _, c := range r3.Cookies() {
		if c.Name == SessionCookieName {
			sessCookie = c
		}
	}
	if sessCookie == nil || sessCookie.Value == "" {
		t.Fatal("expected agy_sess cookie after Web OIDC login")
	}
	alice, ok := users.GetUserByUsername("alice")
	if !ok || alice.Permissions.Platforms.Antigravity || alice.Permissions.Platforms.ChatGPT || alice.Permissions.ProjectMode != ProjectModeNone {
		t.Fatalf("expected zero-perm alice, got ok=%v user=%+v", ok, alice)
	}

	// 3. Duplicate username "admin" from a different OIDC sub -> REJECTED with oidc_conflict (never merged!).
	idp.nextClaims = map[string]any{
		"sub":                "sub-attacker-999",
		"preferred_username": "admin",
		"email":              "attacker@evil.test",
		"email_verified":     true,
	}
	c1, _ := noFollow.Get(gwSrv.URL + "/api/v1/auth/oidc/start?client=web")
	c2, _ := noFollow.Get(c1.Header.Get("Location"))
	c3, _ := noFollow.Get(c2.Header.Get("Location"))
	if loc := c3.Header.Get("Location"); !strings.Contains(loc, "auth_error=oidc_conflict") {
		t.Fatalf("expected oidc_conflict redirect, got %q", loc)
	}
	if len(c3.Cookies()) != 0 {
		t.Fatal("conflict must not set session cookie")
	}

	// 4. Mobile OIDC PKCE flow -> agy://auth/callback?code=... -> mobile-exchange with PKCE verifier!
	idp.nextClaims = map[string]any{
		"sub":                "sub-alice-001",
		"preferred_username": "alice",
		"email":              "alice@studio.dev",
		"email_verified":     true,
	}
	verifier := "mobile-pkce-verifier-0123456789abcdef0123456789"
	challenge := ComputePKCEChallenge(verifier)
	m1, _ := noFollow.Get(gwSrv.URL + "/api/v1/auth/oidc/start?client=mobile&code_challenge=" + url.QueryEscape(challenge))
	m2, _ := noFollow.Get(m1.Header.Get("Location"))
	m3, _ := noFollow.Get(m2.Header.Get("Location"))
	mobileLoc := m3.Header.Get("Location")
	if !strings.HasPrefix(mobileLoc, "agy://auth/callback?code=") {
		t.Fatalf("expected agy:// mobile callback, got %q", mobileLoc)
	}
	uLoc, _ := url.Parse(mobileLoc)
	exCode := uLoc.Query().Get("code")

	// Wrong verifier must fail (and consume code).
	badBody, _ := json.Marshal(map[string]string{"code": exCode, "code_verifier": "wrong-verifier-0123456789abcdef0123456789"})
	badResp, _ := http.Post(gwSrv.URL+"/api/v1/auth/mobile-exchange", "application/json", bytes.NewReader(badBody))
	if badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong PKCE verifier, got %d", badResp.StatusCode)
	}

	// Use a fresh mobile login each time. The WebView uses this first response
	// to choose between the pending screen and the requested workbench.
	checkMobile := func(wantAccess bool) {
		t.Helper()
		start := gwSrv.URL + "/api/v1/auth/oidc/start?client=mobile&code_challenge=" + url.QueryEscape(challenge)
		for i := 0; i < 3; i++ {
			resp, err := noFollow.Get(start)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusFound {
				t.Fatalf("mobile redirect %d: status %d", i, resp.StatusCode)
			}
			start = resp.Header.Get("Location")
		}
		loc, err := url.Parse(start)
		if err != nil || loc.Query().Get("code") == "" {
			t.Fatal("missing mobile exchange code")
		}
		body, _ := json.Marshal(map[string]string{"code": loc.Query().Get("code"), "code_verifier": verifier, "client_type": "ios"})
		resp, err := http.Post(gwSrv.URL+"/api/v1/auth/mobile-exchange", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("mobile exchange status %d", resp.StatusCode)
		}
		var result struct {
			User UserPublicView `json:"user"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		if result.User.ID != alice.ID || result.User.HasAnyAccess != wantAccess || result.User.SessionCount == 0 {
			t.Fatalf("mobile login has_any_access=%v, want %v, sessions=%d", result.User.HasAnyAccess, wantAccess, result.User.SessionCount)
		}
		for _, c := range resp.Cookies() {
			if c.Name == SessionCookieName && c.Value != "" {
				return
			}
		}
		t.Fatal("expected agy_sess cookie on mobile-exchange success")
	}
	checkMobile(false)
	perms := alice.Permissions
	perms.Platforms.ChatGPT = true
	if _, _, _, err := users.UpdateUser(alice.ID, UpdateUserInput{Permissions: &perms}); err != nil {
		t.Fatal(err)
	}
	h.SetWorkbenchEngines(func() EngineRuntimeConfig { return EngineRuntimeConfig{AntigravityEnabled: true} })
	checkMobile(false)
	h.SetWorkbenchEngines(func() EngineRuntimeConfig { return EngineRuntimeConfig{ChatGPTEnabled: true} })
	checkMobile(true)
}

// Exercise HTTP-level login and binding with a provider whose issuer ends in "/".
func TestOIDCIssuerAndReturnDestinations(t *testing.T) {
	provider := newMockOIDCProvider(t, "app-test")
	provider.issuerSuffix = "/"
	issuer := provider.srv.URL + provider.issuerSuffix
	dir := t.TempDir()
	users, err := NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.InitAdmin("demo admin", "demo admin"); err != nil {
		t.Fatal(err)
	}
	enabled := true
	configured := " " + issuer + " "
	view, _, err := users.SetOIDCConfig(UpdateOIDCInput{
		Enabled: &enabled, IssuerURL: &configured, ClientID: &provider.expectClient, AllowPrivateDiscovery: &enabled,
	})
	if err != nil || view.IssuerURL != issuer {
		t.Fatalf("issuer did not round trip: %q, %v", view.IssuerURL, err)
	}
	users, err = NewUsersStore(dir)
	if err != nil || users.OIDCConfigView().IssuerURL != issuer {
		t.Fatalf("issuer not preserved after restart: %v", err)
	}
	sessions, err := NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sessions.Close)
	h := NewAccountHandler(users, sessions, "2.0.0")
	t.Cleanup(h.Close)
	h.oidcMgr.httpClientHook = func(bool) *http.Client { return provider.srv.Client() }
	discovered, err := h.oidcMgr.TestDiscovery(t.Context(), issuer, true)
	if err != nil || discovered.Issuer != issuer {
		t.Fatalf("discovery did not retain the issuer: %v", err)
	}
	const gateway = "https://gateway.test"
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	flow := func(claims map[string]any, next, bindSession string) *url.URL {
		t.Helper()
		provider.nextClaims = claims
		start := httptest.NewRequest(http.MethodGet, gateway+"/api/v1/auth/oidc/start?next="+url.QueryEscape(next), nil)
		if bindSession != "" {
			start.URL.RawQuery += "&mode=bind"
			start.AddCookie(&http.Cookie{Name: SessionCookieName, Value: bindSession})
		}
		rec := httptest.NewRecorder()
		h.HandleAuthRoutes(rec, start)
		authURL := rec.Header().Get("Location")
		if rec.Code != http.StatusFound || !strings.HasPrefix(authURL, provider.srv.URL+"/authorize?") {
			t.Fatalf("expected authorization request to local provider, got %d %s", rec.Code, authURL)
		}
		resp, err := browser.Get(authURL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		callback := resp.Header.Get("Location")
		if resp.StatusCode != http.StatusFound || !strings.HasPrefix(callback, gateway+"/api/v1/auth/oidc/callback?") {
			t.Fatalf("unexpected callback %d %s", resp.StatusCode, callback)
		}
		rec = httptest.NewRecorder()
		h.HandleAuthRoutes(rec, httptest.NewRequest(http.MethodGet, callback, nil))
		dst, err := url.Parse(rec.Header().Get("Location"))
		if rec.Code != http.StatusFound || err != nil {
			t.Fatalf("invalid callback result: %d %v", rec.Code, err)
		}
		if bindSession == "" && dst.Path != "/auth" && len(rec.Result().Cookies()) != 1 {
			t.Fatal("expected one session cookie after login")
		}
		return dst
	}

	const next = "/chatgpt?thread=demo%2Ftask&node=remote#messages"
	const contact = "account@example.test"
	owner, err := users.CreateUser(CreateUserInput{Username: "account", Email: contact, Password: "demo value"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		verified any
	}{
		{"missing", nil}, {"unverified", false}, {"verified", true},
	} {
		claims := map[string]any{"sub": "external-" + tc.name, "preferred_username": tc.name, "email": contact}
		if tc.verified != nil {
			claims["email_verified"] = tc.verified
		}
		dst := flow(claims, next, "")
		account, exists := users.GetUserByUsername(tc.name)
		if tc.verified == true {
			if exists || dst.Path != "/auth" || dst.Query().Get("auth_error") != "oidc_conflict" ||
				dst.Query().Get("conflict_field") != "email" || dst.Query().Get("next") != next {
				t.Fatalf("expected a top-level email conflict and original destination: %s", dst)
			}
			continue
		}
		if dst.String() != next || !exists || account.Email != "" || account.OIDCBinding == nil ||
			account.OIDCBinding.Email != "" || account.OIDCBinding.Issuer != issuer {
			t.Fatalf("%s: unexpected email, issuer or destination: %s", tc.name, dst)
		}
	}
	claims := map[string]any{"sub": "external-missing", "preferred_username": "missing", "email": "verified@example.test", "email_verified": true}
	before, ok := users.GetUserByUsername("missing")
	if !ok {
		t.Fatal("missing external account")
	}
	if err := users.ReloadFromDisk(); err != nil {
		t.Fatal(err)
	}
	if _, invalidated, err := users.SetOIDCConfig(UpdateOIDCInput{IssuerURL: &issuer}); err != nil || invalidated != 0 {
		t.Fatalf("unchanged issuer invalidated existing bindings: %d, %v", invalidated, err)
	}
	if dst := flow(claims, "/admin#security", ""); dst.String() != "/admin#security" {
		t.Fatalf("fragment was lost: %s", dst)
	}
	reused, ok := users.GetUserByID(before.ID)
	if !ok || reused.OIDCBinding == nil || reused.OIDCBinding.Email != "verified@example.test" {
		t.Fatal("existing binding was not reused and updated")
	}
	if dst := flow(claims, "https://outside.test/", ""); dst.String() != "/" {
		t.Fatalf("expected fallback to root: %s", dst)
	}
	_, rawSession, err := sessions.CreateSession(owner.ID, "web", "Browser", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if dst := flow(claims, next, rawSession); dst.String() != "/admin?oidc_error=oidc_already_bound#security" {
		t.Fatalf("wrong binding conflict destination: %s", dst)
	}
	unverifiedIdentity := map[string]any{"sub": "external-linked", "email": "different@example.test"}
	if dst := flow(unverifiedIdentity, next, rawSession); dst.String() != "/admin?oidc_bound=1#security" {
		t.Fatalf("wrong binding success destination: %s", dst)
	}
	linked, ok := users.GetUserByID(owner.ID)
	if !ok || linked.OIDCBinding == nil || linked.OIDCBinding.Email != "" || linked.Email != contact {
		t.Fatal("binding must preserve the local contact and omit unverified identity email")
	}
	if _, invalidated, err := users.SetOIDCConfig(UpdateOIDCInput{IssuerURL: &provider.srv.URL}); err != nil || invalidated != 3 {
		t.Fatalf("a change to the issuer identifier must invalidate old bindings: %d, %v", invalidated, err)
	}
	if _, _, err := users.SetOIDCConfig(UpdateOIDCInput{IssuerURL: &issuer}); err != nil {
		t.Fatal(err)
	}
	for i := range MaxPendingOIDCUsers {
		name := "pending" + strconv.Itoa(i)
		if _, _, err := users.FindOrProvisionOIDCUser(issuer, name, name, "", "", false); err != nil {
			t.Fatal(err)
		}
	}
	limited := flow(map[string]any{"sub": "one-more"}, next, "")
	if limited.Path != "/auth" || limited.Query().Get("auth_error") != "oidc_pending_limit" || limited.Query().Get("next") != next {
		t.Fatalf("pending limit lost the error or return path: %s", limited)
	}
}

func TestOIDCErrorDestinations(t *testing.T) {
	mgr := NewOIDCManager()
	rec := httptest.NewRecorder()
	start := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/start?next=%2Fdesktop", nil)
	mgr.StartAuth(rec, start, OIDCConfig{}, "", "", "login", "")
	if dst := rec.Header().Get("Location"); dst != "/auth?auth_error=oidc_disabled&next=%2Fdesktop" {
		t.Fatalf("wrong start error destination: %s", dst)
	}
	for _, tc := range []struct {
		mode, client, want string
	}{
		{"login", "web", "/auth?auth_error=oidc_provider_error&next=%2Fdesktop"},
		{"bind", "web", "/admin?oidc_error=oidc_provider_error#security"},
		{"login", "mobile", "agy://auth/callback?error=oidc_provider_error&message=cancelled"},
	} {
		mgr.states["state"] = pendingOIDCState{Mode: tc.mode, Client: tc.client, NextURL: "/desktop", CreatedAt: time.Now()}
		rec := httptest.NewRecorder()
		callback := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?state=state&error=cancelled", nil)
		mgr.HandleCallback(rec, callback, nil, nil)
		if dst := rec.Header().Get("Location"); dst != tc.want {
			t.Fatalf("%s %s: got %s, want %s", tc.client, tc.mode, dst, tc.want)
		}
	}
}

func TestOIDCNextURL(t *testing.T) {
	for _, target := range []string{"/", "/admin#security", "/chatgpt/?thread=demo&node=lab", "/c/cx_demo?gw=test", "/desktop?lang=en"} {
		if got := oidcNextURL(target); got != target {
			t.Errorf("changed destination %q to %q", target, got)
		}
	}
	for _, target := range []string{"", "relative", "//outside.test", "https://outside.test", "/auth", "/login#security", "/api/v1/auth/oidc/start", "/c/../auth", "/%2Foutside.test"} {
		if got := oidcNextURL(target); got != "" {
			t.Errorf("unexpected destination for %q: %q", target, got)
		}
	}
}

func TestOIDCCallbackSurvivesClientDisconnectAndCachesProvider(t *testing.T) {
	dir := t.TempDir()
	users, err := NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sessions.Close()
	if _, err := users.InitAdmin("AdminPassword123", "AdminPassword123"); err != nil {
		t.Fatal(err)
	}

	var discoveryHits atomic.Int32
	var tokenHits atomic.Int32
	tokenStarted := make(chan struct{}, 1)
	releaseToken := make(chan struct{})

	idp := newMockOIDCProvider(t, "agy-mobile-client")
	baseHandler := idp.srv.Config.Handler
	idp.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			discoveryHits.Add(1)
		case "/token":
			tokenHits.Add(1)
			select {
			case tokenStarted <- struct{}{}:
			default:
			}
			<-releaseToken
		}
		baseHandler.ServeHTTP(w, r)
	})

	en := true
	iss := idp.srv.URL
	cid := "agy-mobile-client"
	sec := "secret-mobile-xyz"
	allowPriv := true
	if _, _, err := users.SetOIDCConfig(UpdateOIDCInput{
		Enabled:               &en,
		IssuerURL:             &iss,
		ClientID:              &cid,
		ClientSecret:          &sec,
		AllowPrivateDiscovery: &allowPriv,
	}); err != nil {
		t.Fatal(err)
	}

	idp.nextClaims = map[string]any{
		"sub":                "sub-android-001",
		"preferred_username": "android_user",
		"name":               "Android User",
		"email":              "android@studio.dev",
		"email_verified":     true,
	}

	h := NewAccountHandler(users, sessions, "2.0.0")
	defer h.Close()
	h.oidcMgr.httpClientHook = func(bool) *http.Client { return idp.srv.Client() }
	h.SetHooks(func() string { return "https://gw.example.test" }, nil, func() (string, string) { return "gw_test", "TestGW" }, nil, nil)

	verifier := "android-pkce-verifier-0123456789abcdef0123456789"
	challenge := ComputePKCEChallenge(verifier)

	// 1. StartAuth warms the provider cache (1 discovery hit).
	startRec := httptest.NewRecorder()
	startReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/start?client=mobile&code_challenge="+url.QueryEscape(challenge), nil)
	h.HandleAuthRoutes(startRec, startReq)
	if startRec.Code != http.StatusFound {
		t.Fatalf("start status = %d", startRec.Code)
	}
	if got := discoveryHits.Load(); got != 1 {
		t.Fatalf("expected 1 discovery hit after StartAuth, got %d", got)
	}

	// Follow authorize on mock IdP to obtain real callback URL (?code=...&state=...).
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	authResp, err := noFollow.Get(startRec.Header().Get("Location"))
	if err != nil || authResp.StatusCode != http.StatusFound {
		t.Fatalf("authorize failed: err=%v status=%d", err, authResp.StatusCode)
	}
	authResp.Body.Close()
	callbackURL, err := url.Parse(authResp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	callbackPath := callbackURL.RequestURI()

	// 2. First callback request disconnects mid-token-exchange (simulates Android Chrome Custom Tabs cancel).
	cbCtx1, cancel1 := context.WithCancel(context.Background())
	cbReq1 := httptest.NewRequest(http.MethodGet, callbackPath, nil).WithContext(cbCtx1)
	cbReq1.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 10; K) Chrome/159.0.0.0 Mobile Safari/537.36")
	cbRec1 := httptest.NewRecorder()
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		h.HandleAuthRoutes(cbRec1, cbReq1)
	}()

	// Wait until /token starts, then abort client connection #1 and allow IdP /token to finish.
	select {
	case <-tokenStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for token exchange to start")
	}
	cancel1()
	<-done1
	close(releaseToken)

	// Provider cache must have prevented any second discovery call during callback!
	if got := discoveryHits.Load(); got != 1 {
		t.Fatalf("expected HandleCallback to reuse cached OIDC provider (1 total discovery), got %d", got)
	}

	// 3. Forged request with the same state but wrong code MUST be rejected.
	wrongCodeURL := "/api/v1/auth/oidc/callback?state=" + url.QueryEscape(callbackURL.Query().Get("state")) + "&code=wrong_code"
	wrongRec := httptest.NewRecorder()
	h.HandleAuthRoutes(wrongRec, httptest.NewRequest(http.MethodGet, wrongCodeURL, nil))
	if loc := wrongRec.Header().Get("Location"); !strings.Contains(loc, "oidc_state_expired") {
		t.Fatalf("wrong code for in-flight state must be rejected, got %q", loc)
	}

	// 4. Retried request with the exact same (state, code) succeeds and receives agy://auth/callback?code=...
	cbReq2 := httptest.NewRequest(http.MethodGet, callbackPath, nil)
	cbReq2.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 10; K) Chrome/159.0.0.0 Mobile Safari/537.36")
	cbRec2 := httptest.NewRecorder()
	h.HandleAuthRoutes(cbRec2, cbReq2)
	if cbRec2.Code != http.StatusFound {
		t.Fatalf("retried callback status = %d", cbRec2.Code)
	}
	loc2 := cbRec2.Header().Get("Location")
	if !strings.HasPrefix(loc2, "agy://auth/callback?code=") {
		t.Fatalf("expected agy:// mobile callback on retry, got %q", loc2)
	}
	if got := tokenHits.Load(); got != 1 {
		t.Fatalf("expected IdP /token to be exchanged exactly once, got %d", got)
	}

	// 5. Third replay of the exact same (state, code) after delivery MUST be rejected (strict single delivery).
	cbRec3 := httptest.NewRecorder()
	h.HandleAuthRoutes(cbRec3, httptest.NewRequest(http.MethodGet, callbackPath, nil))
	if loc3 := cbRec3.Header().Get("Location"); !strings.Contains(loc3, "oidc_state_expired") {
		t.Fatalf("post-delivery replay must be rejected, got %q", loc3)
	}

	// 6. Complete mobile-exchange with the received single-use code + PKCE verifier.
	parsedLoc2, _ := url.Parse(loc2)
	exBody, _ := json.Marshal(map[string]string{
		"code":          parsedLoc2.Query().Get("code"),
		"code_verifier": verifier,
		"client_type":   "android",
	})
	exRec := httptest.NewRecorder()
	h.HandleAuthRoutes(exRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/mobile-exchange", bytes.NewReader(exBody)))
	if exRec.Code != http.StatusOK {
		t.Fatalf("mobile-exchange status = %d body=%s", exRec.Code, exRec.Body.String())
	}

	// 7. TestDiscovery forces a fresh provider fetch.
	if _, err := h.oidcMgr.TestDiscovery(context.Background(), iss, true); err != nil {
		t.Fatalf("TestDiscovery failed: %v", err)
	}
	if got := discoveryHits.Load(); got != 2 {
		t.Fatalf("expected TestDiscovery to force refresh (2 total discovery hits), got %d", got)
	}
}
