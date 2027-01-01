package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeadersMiddleware_AllowsSameOriginIframeForAdminOnly(t *testing.T) {
	inner := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, allowPath := range []string{
		"/admin",
		"/admin/",
		"/admin?embed=1",
		"/admin?embed=1&unified=1",
		"/chatgpt?mgy_settings_embed=chatgpt",
		"/desktop?mgy_settings_embed=antigravity",
	} {
		req := httptest.NewRequest(http.MethodGet, allowPath, nil)
		rec := httptest.NewRecorder()
		inner.ServeHTTP(rec, req)
		if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
			t.Fatalf("path %s expected X-Frame-Options=SAMEORIGIN, got %q", allowPath, got)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'self'") || strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("path %s expected CSP frame-ancestors 'self', got %q", allowPath, csp)
		}
	}

	for _, denyPath := range []string{
		"/",
		"/desktop",
		"/desktop?mgy_settings_embed=chatgpt",
		"/chatgpt",
		"/chatgpt?mgy_settings_embed=other",
		"/api/v1/admin/status",
	} {
		req := httptest.NewRequest(http.MethodGet, denyPath, nil)
		rec := httptest.NewRecorder()
		inner.ServeHTTP(rec, req)
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("path %s expected X-Frame-Options=DENY, got %q", denyPath, got)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("path %s expected CSP frame-ancestors 'none', got %q", denyPath, csp)
		}
	}
}

func TestAccountAuth_SessionCookieNoBodyLeakAndCSRF(t *testing.T) {
	dir, _ := isolateAdminTestEnv(t)
	users, err := NewUsersStore(dir)
	if err != nil {
		t.Fatalf("NewUsersStore: %v", err)
	}
	sessions, err := NewSessionStore(dir)
	if err != nil {
		t.Fatalf("NewSessionStore: %v", err)
	}
	acct := NewAccountHandler(users, sessions, "2.0.0-test")
	t.Cleanup(acct.Close)

	// 1) Setup MUST NOT expose session_token in JSON body (HttpOnly agy_sess cookie only).
	setupBody := `{"password":"StrongAdminPass#2026","confirm_password":"StrongAdminPass#2026"}`
	reqDirectSetup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(setupBody))
	reqDirectSetup.Host = "127.0.0.1:58900"
	reqDirectSetup.RemoteAddr = "127.0.0.1:51234"
	reqDirectSetup.Header.Set("Content-Type", "application/json")
	reqDirectSetup.Header.Set("Sec-Fetch-Site", "same-origin")
	recDirectSetup := httptest.NewRecorder()
	acct.HandleAuthRoutes(recDirectSetup, reqDirectSetup)
	if recDirectSetup.Code != http.StatusOK {
		t.Fatalf("direct setup status=%d body=%s", recDirectSetup.Code, recDirectSetup.Body.String())
	}
	var directSetupJSON map[string]any
	if err := json.Unmarshal(recDirectSetup.Body.Bytes(), &directSetupJSON); err != nil {
		t.Fatalf("unmarshal direct setup: %v", err)
	}
	if _, leaked := directSetupJSON["session_token"]; leaked {
		t.Fatalf("setup must NOT expose session_token: %v", directSetupJSON)
	}
	sessCookie := extractCookie(recDirectSetup, SessionCookieName)
	if sessCookie == nil || sessCookie.Value == "" || !sessCookie.HttpOnly {
		t.Fatalf("expected HttpOnly %s cookie on setup, got %+v", SessionCookieName, sessCookie)
	}

	// 2) Direct login MUST NOT expose session_token either.
	loginBody := `{"username":"admin","password":"StrongAdminPass#2026"}`
	reqDirectLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(loginBody))
	reqDirectLogin.Host = "127.0.0.1:58900"
	reqDirectLogin.RemoteAddr = "127.0.0.1:51235"
	reqDirectLogin.Header.Set("Content-Type", "application/json")
	reqDirectLogin.Header.Set("Sec-Fetch-Site", "same-origin")
	recDirectLogin := httptest.NewRecorder()
	acct.HandleAuthRoutes(recDirectLogin, reqDirectLogin)
	if recDirectLogin.Code != http.StatusOK {
		t.Fatalf("direct login status=%d body=%s", recDirectLogin.Code, recDirectLogin.Body.String())
	}
	var directLoginJSON map[string]any
	_ = json.Unmarshal(recDirectLogin.Body.Bytes(), &directLoginJSON)
	if _, leaked := directLoginJSON["session_token"]; leaked {
		t.Fatalf("direct login must NOT expose session_token: %v", directLoginJSON)
	}
	loginCookie := extractCookie(recDirectLogin, SessionCookieName)
	if loginCookie == nil || !loginCookie.HttpOnly {
		t.Fatalf("expected HttpOnly %s cookie on login", SessionCookieName)
	}

	// 3) AccountAuthMiddleware enforces authenticated session + same-origin CSRF on writes.
	protected := AccountAuthMiddleware(users, sessions, AccountAuthPolicy{}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	for _, uiPath := range []string{"/gateway/ui-prefs", "/gateway/ui-preferences"} {
		reqUnauth := httptest.NewRequest(http.MethodGet, uiPath, nil)
		reqUnauth.Host = "127.0.0.1:58900"
		recUnauth := httptest.NewRecorder()
		protected.ServeHTTP(recUnauth, reqUnauth)
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated GET %s expected 401, got %d", uiPath, recUnauth.Code)
		}

		reqGet := httptest.NewRequest(http.MethodGet, uiPath, nil)
		reqGet.Host = "127.0.0.1:58900"
		reqGet.AddCookie(loginCookie)
		recGet := httptest.NewRecorder()
		protected.ServeHTTP(recGet, reqGet)
		if recGet.Code != http.StatusOK {
			t.Fatalf("session cookie GET %s expected 200, got %d (%s)", uiPath, recGet.Code, recGet.Body.String())
		}

		reqPost := httptest.NewRequest(http.MethodPost, uiPath, strings.NewReader(`{}`))
		reqPost.Host = "127.0.0.1:58900"
		reqPost.Header.Set("Sec-Fetch-Site", "same-origin")
		reqPost.AddCookie(loginCookie)
		recPost := httptest.NewRecorder()
		protected.ServeHTTP(recPost, reqPost)
		if recPost.Code != http.StatusOK {
			t.Fatalf("session cookie same-origin POST %s expected 200, got %d (%s)", uiPath, recPost.Code, recPost.Body.String())
		}

		reqCSRF := httptest.NewRequest(http.MethodPost, uiPath, strings.NewReader(`{}`))
		reqCSRF.Host = "127.0.0.1:58900"
		reqCSRF.Header.Set("Sec-Fetch-Site", "cross-site")
		reqCSRF.AddCookie(loginCookie)
		recCSRF := httptest.NewRecorder()
		protected.ServeHTTP(recCSRF, reqCSRF)
		if recCSRF.Code != http.StatusForbidden {
			t.Fatalf("session cookie cross-site POST %s expected 403, got %d", uiPath, recCSRF.Code)
		}
	}

	// 4) Changing password revokes other sessions and rotates cookie cleanly.
	chgBody := `{"current_password":"StrongAdminPass#2026","new_password":"NewerAdminPass#2027","confirm_password":"NewerAdminPass#2027"}`
	reqChg := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password", strings.NewReader(chgBody))
	reqChg.Host = "127.0.0.1:58900"
	reqChg.RemoteAddr = "127.0.0.1:51237"
	reqChg.Header.Set("Content-Type", "application/json")
	reqChg.Header.Set("Sec-Fetch-Site", "same-origin")
	reqChg.AddCookie(loginCookie)
	recChg := httptest.NewRecorder()
	acct.HandleAuthRoutes(recChg, reqChg)
	if recChg.Code != http.StatusOK {
		t.Fatalf("change password status=%d body=%s", recChg.Code, recChg.Body.String())
	}

	// Earlier setup session must now be revoked (401).
	reqOld := httptest.NewRequest(http.MethodGet, "/gateway/ui-prefs", nil)
	reqOld.AddCookie(sessCookie)
	recOld := httptest.NewRecorder()
	protected.ServeHTTP(recOld, reqOld)
	if recOld.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session cookie must fail with 401 after password change, got %d", recOld.Code)
	}
}
