package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"antigravity-mobile/internal/e2ee"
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

func TestAdminConsole_E2EESessionTokenHeaderAndUIPrefsPassThrough(t *testing.T) {
	ac, store, _, _ := setupTestAdminConsole(t)

	// 1) Plaintext direct setup MUST NOT expose session_token in JSON body (HttpOnly cookie only).
	setupBody := `{"password":"StrongAdminPass#2026","confirm_password":"StrongAdminPass#2026"}`
	reqDirectSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(setupBody))
	reqDirectSetup.Host = "127.0.0.1:58900"
	reqDirectSetup.RemoteAddr = "127.0.0.1:51234"
	reqDirectSetup.Header.Set("Content-Type", "application/json")
	reqDirectSetup.Header.Set("Sec-Fetch-Site", "same-origin")
	recDirectSetup := httptest.NewRecorder()
	ac.HandleHTTP(recDirectSetup, reqDirectSetup)
	if recDirectSetup.Code != http.StatusOK {
		t.Fatalf("direct setup status=%d body=%s", recDirectSetup.Code, recDirectSetup.Body.String())
	}
	var directSetupJSON map[string]any
	if err := json.Unmarshal(recDirectSetup.Body.Bytes(), &directSetupJSON); err != nil {
		t.Fatalf("unmarshal direct setup: %v", err)
	}
	if _, leaked := directSetupJSON["session_token"]; leaked {
		t.Fatalf("plaintext direct setup must NOT expose session_token: %v", directSetupJSON)
	}
	var adminCookie *http.Cookie
	for _, c := range recDirectSetup.Result().Cookies() {
		if c.Name == AdminSessionCookieName && c.Value != "" {
			adminCookie = c
		}
	}
	if adminCookie == nil || !adminCookie.HttpOnly {
		t.Fatalf("expected HttpOnly %s cookie on direct setup", AdminSessionCookieName)
	}

	// 2) Plaintext direct login MUST NOT expose session_token either.
	loginBody := `{"password":"StrongAdminPass#2026"}`
	reqDirectLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", strings.NewReader(loginBody))
	reqDirectLogin.Host = "127.0.0.1:58900"
	reqDirectLogin.RemoteAddr = "127.0.0.1:51235"
	reqDirectLogin.Header.Set("Content-Type", "application/json")
	reqDirectLogin.Header.Set("Sec-Fetch-Site", "same-origin")
	recDirectLogin := httptest.NewRecorder()
	ac.HandleHTTP(recDirectLogin, reqDirectLogin)
	if recDirectLogin.Code != http.StatusOK {
		t.Fatalf("direct login status=%d body=%s", recDirectLogin.Code, recDirectLogin.Body.String())
	}
	var directLoginJSON map[string]any
	_ = json.Unmarshal(recDirectLogin.Body.Bytes(), &directLoginJSON)
	if _, leaked := directLoginJSON["session_token"]; leaked {
		t.Fatalf("plaintext direct login must NOT expose session_token: %v", directLoginJSON)
	}

	// 3) E2EE-tunneled login MUST return session_token, and X-Admin-Session header must authenticate admin endpoints.
	reqE2EELogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", strings.NewReader(loginBody))
	reqE2EELogin = reqE2EELogin.WithContext(e2ee.WithE2EEDecrypted(reqE2EELogin.Context(), "dev_test"))
	reqE2EELogin.Host = "127.0.0.1:58900"
	reqE2EELogin.RemoteAddr = "127.0.0.1:51236"
	reqE2EELogin.Header.Set("Content-Type", "application/json")
	reqE2EELogin.Header.Set("Sec-Fetch-Site", "same-origin")
	recE2EELogin := httptest.NewRecorder()
	ac.HandleHTTP(recE2EELogin, reqE2EELogin)
	if recE2EELogin.Code != http.StatusOK {
		t.Fatalf("e2ee login status=%d body=%s", recE2EELogin.Code, recE2EELogin.Body.String())
	}
	var e2eeLoginJSON map[string]any
	if err := json.Unmarshal(recE2EELogin.Body.Bytes(), &e2eeLoginJSON); err != nil {
		t.Fatalf("unmarshal e2ee login: %v", err)
	}
	sessTok, _ := e2eeLoginJSON["session_token"].(string)
	if strings.TrimSpace(sessTok) == "" {
		t.Fatalf("E2EE login must return non-empty session_token, got %v", e2eeLoginJSON)
	}

	reqStatusHdr := httptest.NewRequest(http.MethodGet, "/api/v1/admin/status", nil)
	reqStatusHdr = reqStatusHdr.WithContext(e2ee.WithE2EEDecrypted(reqStatusHdr.Context(), "dev_test"))
	reqStatusHdr.Header.Set(AdminSessionHeaderName, sessTok)
	recStatusHdr := httptest.NewRecorder()
	ac.HandleHTTP(recStatusHdr, reqStatusHdr)
	if recStatusHdr.Code != http.StatusOK || !strings.Contains(recStatusHdr.Body.String(), `"authenticated":true`) {
		t.Fatalf("expected authenticated:true with %s header, got code=%d body=%s", AdminSessionHeaderName, recStatusHdr.Code, recStatusHdr.Body.String())
	}

	// 4) AuthMiddlewareWithPolicy + AdminSessionValidator allows ONLY /gateway/ui-prefs and /gateway/ui-preferences
	//    for valid admin sessions (both cookie and X-Admin-Session), while rejecting other endpoints with 401.
	protected := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}), AuthPolicy{
		AdminSessionValidator: ac.HasValidSession,
	})

	for _, uiPath := range []string{"/gateway/ui-prefs", "/gateway/ui-preferences"} {
		reqGet := httptest.NewRequest(http.MethodGet, uiPath, nil)
		reqGet.Host = "127.0.0.1:58900"
		reqGet.AddCookie(adminCookie)
		recGet := httptest.NewRecorder()
		protected.ServeHTTP(recGet, reqGet)
		if recGet.Code != http.StatusOK {
			t.Fatalf("admin cookie GET %s expected 200, got %d (%s)", uiPath, recGet.Code, recGet.Body.String())
		}

		reqPost := httptest.NewRequest(http.MethodPost, uiPath, strings.NewReader(`{}`))
		reqPost.Host = "127.0.0.1:58900"
		reqPost.Header.Set("Sec-Fetch-Site", "same-origin")
		reqPost.AddCookie(adminCookie)
		recPost := httptest.NewRecorder()
		protected.ServeHTTP(recPost, reqPost)
		if recPost.Code != http.StatusOK {
			t.Fatalf("admin cookie same-origin POST %s expected 200, got %d (%s)", uiPath, recPost.Code, recPost.Body.String())
		}

		reqCSRF := httptest.NewRequest(http.MethodPost, uiPath, strings.NewReader(`{}`))
		reqCSRF.Host = "127.0.0.1:58900"
		reqCSRF.Header.Set("Sec-Fetch-Site", "cross-site")
		reqCSRF.AddCookie(adminCookie)
		recCSRF := httptest.NewRecorder()
		protected.ServeHTTP(recCSRF, reqCSRF)
		if recCSRF.Code != http.StatusForbidden {
			t.Fatalf("admin cookie cross-site POST %s expected 403, got %d", uiPath, recCSRF.Code)
		}

		reqHdrPut := httptest.NewRequest(http.MethodPut, uiPath, strings.NewReader(`{}`))
		reqHdrPut = reqHdrPut.WithContext(e2ee.WithE2EEDecrypted(reqHdrPut.Context(), "dev_test"))
		reqHdrPut.Host = "127.0.0.1:58900"
		reqHdrPut.Header.Set(AdminSessionHeaderName, sessTok)
		recHdrPut := httptest.NewRecorder()
		protected.ServeHTTP(recHdrPut, reqHdrPut)
		if recHdrPut.Code != http.StatusOK {
			t.Fatalf("X-Admin-Session PUT %s expected 200, got %d (%s)", uiPath, recHdrPut.Code, recHdrPut.Body.String())
		}
	}

	for _, forbiddenPath := range []string{"/gateway/drafts", "/gateway/codex/threads", "/api/v1/files/raw"} {
		reqOther := httptest.NewRequest(http.MethodGet, forbiddenPath, nil)
		reqOther.Host = "127.0.0.1:58900"
		reqOther.AddCookie(adminCookie)
		reqOther.Header.Set(AdminSessionHeaderName, sessTok)
		recOther := httptest.NewRecorder()
		protected.ServeHTTP(recOther, reqOther)
		if recOther.Code != http.StatusUnauthorized {
			t.Fatalf("admin session must NOT bypass paired-device auth on %s: got %d", forbiddenPath, recOther.Code)
		}
	}

	// 5) Changing password bumps PasswordVersion and immediately invalidates old X-Admin-Session token!
	chgBody := `{"current_password":"StrongAdminPass#2026","new_password":"NewerAdminPass#2027","confirm_password":"NewerAdminPass#2027"}`
	reqChg := httptest.NewRequest(http.MethodPost, "/api/v1/admin/password", strings.NewReader(chgBody))
	reqChg = reqChg.WithContext(e2ee.WithE2EEDecrypted(reqChg.Context(), "dev_test"))
	reqChg.Host = "127.0.0.1:58900"
	reqChg.RemoteAddr = "127.0.0.1:51237"
	reqChg.Header.Set("Content-Type", "application/json")
	reqChg.Header.Set("Sec-Fetch-Site", "same-origin")
	reqChg.Header.Set(AdminSessionHeaderName, sessTok)
	recChg := httptest.NewRecorder()
	ac.HandleHTTP(recChg, reqChg)
	if recChg.Code != http.StatusOK {
		t.Fatalf("e2ee change password status=%d body=%s", recChg.Code, recChg.Body.String())
	}
	var chgJSON map[string]any
	_ = json.Unmarshal(recChg.Body.Bytes(), &chgJSON)
	newSessTok, _ := chgJSON["session_token"].(string)
	if strings.TrimSpace(newSessTok) == "" || newSessTok == sessTok {
		t.Fatalf("expected rotated session_token on E2EE password change, got %q", newSessTok)
	}

	reqOld := httptest.NewRequest(http.MethodGet, "/gateway/ui-prefs", nil)
	reqOld.Header.Set(AdminSessionHeaderName, sessTok)
	recOld := httptest.NewRecorder()
	protected.ServeHTTP(recOld, reqOld)
	if recOld.Code != http.StatusUnauthorized {
		t.Fatalf("revoked X-Admin-Session must fail with 401 after password change, got %d", recOld.Code)
	}

	reqNew := httptest.NewRequest(http.MethodGet, "/gateway/ui-prefs", nil)
	reqNew.Header.Set(AdminSessionHeaderName, newSessTok)
	recNew := httptest.NewRecorder()
	protected.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("rotated X-Admin-Session expected 200, got %d", recNew.Code)
	}
}
