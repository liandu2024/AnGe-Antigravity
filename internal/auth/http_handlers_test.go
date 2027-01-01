package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAccountAuthMiddlewareNoLoopbackBypassAndHandlers(t *testing.T) {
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

	h := NewAccountHandler(users, sessions, "2.0.0")
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/", h.HandleAuthRoutes)
	mux.HandleFunc("/api/v1/admin/", func(w http.ResponseWriter, r *http.Request) {
		if !h.HandleAdminUserAndOIDCRoutes(w, r) {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/v1/internal/cli/", h.HandleInternalCLIRoutes)
	mux.HandleFunc("/gateway/protected", func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFromContext(r.Context())
		if !ok {
			http.Error(w, "no principal", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"user": p.Username, "role": p.Role})
	})

	router := AccountAuthMiddleware(users, sessions, AccountAuthPolicy{}, mux)

	// 1. Even from 127.0.0.1 loopback, unauthenticated /gateway/protected MUST return 401 (zero localhost bypass!).
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/gateway/protected", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated loopback request, got %d", rec.Code)
	}

	// 2. Retired /api/v1/auth/pair returns 410 Gone.
	pairReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/auth/pair", nil)
	pairRec := httptest.NewRecorder()
	router.ServeHTTP(pairRec, pairReq)
	if pairRec.Code != http.StatusGone {
		t.Fatalf("expected 410 Gone on retired pairing route, got %d", pairRec.Code)
	}

	// 3. First-run admin setup works even over reverse proxy (no setup_token gate per author decision).
	setupBody, _ := json.Marshal(map[string]string{
		"password":         "AdminStrong123!",
		"confirm_password": "AdminStrong123!",
	})
	setupReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/auth/setup", bytes.NewReader(setupBody))
	setupReq.Header.Set("X-Forwarded-Proto", "https")
	setupReq.Header.Set("X-Forwarded-For", "203.0.113.5")
	setupRec := httptest.NewRecorder()
	router.ServeHTTP(setupRec, setupReq)
	if setupRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on proxied initial setup, got %d: %s", setupRec.Code, setupRec.Body.String())
	}
	var adminCookie *http.Cookie
	for _, c := range setupRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			adminCookie = c
		}
	}
	if adminCookie == nil {
		t.Fatal("missing agy_sess cookie after setup")
	}

	// 4. Repeat setup returns 409 Conflict.
	setupReq2 := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/auth/setup", bytes.NewReader(setupBody))
	setupRec2 := httptest.NewRecorder()
	router.ServeHTTP(setupRec2, setupReq2)
	if setupRec2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on repeat setup, got %d", setupRec2.Code)
	}

	// 5. Authenticated admin accesses /gateway/protected cleanly.
	okReq := httptest.NewRequest(http.MethodGet, "https://agy.example.com/gateway/protected", nil)
	okReq.AddCookie(adminCookie)
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for authenticated admin, got %d", okRec.Code)
	}

	// 6. Admin saves OIDC secret & reveals it via Web cookie (no-store); Bearer must be rejected for reveal!
	oidcBody, _ := json.Marshal(map[string]any{
		"enabled":       false,
		"issuer_url":    "https://auth.example.com",
		"client_id":     "cid-1",
		"client_secret": "top-secret-oidc-999",
	})
	oReq := httptest.NewRequest(http.MethodPut, "https://agy.example.com/api/v1/admin/oidc", bytes.NewReader(oidcBody))
	oReq.AddCookie(adminCookie)
	oRec := httptest.NewRecorder()
	router.ServeHTTP(oRec, oReq)
	if oRec.Code != http.StatusOK {
		t.Fatalf("expected 200 saving OIDC, got %d: %s", oRec.Code, oRec.Body.String())
	}

	revReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/admin/oidc/reveal-secret", nil)
	revReq.AddCookie(adminCookie)
	revRec := httptest.NewRecorder()
	router.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK || revRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 200 no-store on reveal-secret, got %d cc=%q", revRec.Code, revRec.Header().Get("Cache-Control"))
	}
	var revPayload map[string]any
	_ = json.Unmarshal(revRec.Body.Bytes(), &revPayload)
	if revPayload["client_secret"] != "top-secret-oidc-999" {
		t.Fatalf("unexpected revealed secret: %+v", revPayload)
	}

	// Bearer token on reveal-secret must be rejected (Web session only).
	revBearerReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/admin/oidc/reveal-secret", nil)
	revBearerReq.Header.Set("Authorization", "Bearer "+adminCookie.Value)
	revBearerRec := httptest.NewRecorder()
	router.ServeHTTP(revBearerRec, revBearerReq)
	if revBearerRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Bearer reveal-secret, got %d", revBearerRec.Code)
	}

	// 7. Create regular user, log in, then disable user -> immediate 401 on subsequent request!
	createBody, _ := json.Marshal(map[string]any{
		"username": "bob",
		"password": "BobPassword123!",
		"permissions": map[string]any{
			"platforms":                  map[string]bool{"antigravity": true, "chatgpt": false},
			"project_mode":               "selected",
			"can_create_project":         false,
			"antigravity_max_permission": "auto",
			"codex_max_sandbox":          "read-only",
		},
	})
	cuReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/admin/users", bytes.NewReader(createBody))
	cuReq.AddCookie(adminCookie)
	cuRec := httptest.NewRecorder()
	router.ServeHTTP(cuRec, cuReq)
	if cuRec.Code != http.StatusCreated {
		t.Fatalf("create user failed: %d %s", cuRec.Code, cuRec.Body.String())
	}
	var cuResp struct {
		User UserPublicView `json:"user"`
	}
	_ = json.Unmarshal(cuRec.Body.Bytes(), &cuResp)

	loginBody, _ := json.Marshal(map[string]string{"username": "bob", "password": "BobPassword123!"})
	lReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/auth/login", bytes.NewReader(loginBody))
	lRec := httptest.NewRecorder()
	router.ServeHTTP(lRec, lReq)
	if lRec.Code != http.StatusOK {
		t.Fatalf("bob login failed: %d %s", lRec.Code, lRec.Body.String())
	}
	var bobCookie *http.Cookie
	for _, c := range lRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			bobCookie = c
		}
	}

	// Bob cannot access admin APIs -> 403.
	bobAdmReq := httptest.NewRequest(http.MethodGet, "https://agy.example.com/api/v1/admin/users", nil)
	bobAdmReq.AddCookie(bobCookie)
	bobAdmRec := httptest.NewRecorder()
	router.ServeHTTP(bobAdmRec, bobAdmReq)
	if bobAdmRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin accessing /api/v1/admin/users, got %d", bobAdmRec.Code)
	}

	// Admin disables bob -> bob's existing cookie immediately returns 401.
	disBody, _ := json.Marshal(map[string]any{"enabled": false})
	disReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/admin/users/"+cuResp.User.ID, bytes.NewReader(disBody))
	disReq.AddCookie(adminCookie)
	disRec := httptest.NewRecorder()
	router.ServeHTTP(disRec, disReq)
	if disRec.Code != http.StatusOK {
		t.Fatalf("disable bob failed: %d %s", disRec.Code, disRec.Body.String())
	}

	bobAfterReq := httptest.NewRequest(http.MethodGet, "https://agy.example.com/gateway/protected", nil)
	bobAfterReq.AddCookie(bobCookie)
	bobAfterRec := httptest.NewRecorder()
	router.ServeHTTP(bobAfterRec, bobAfterReq)
	if bobAfterRec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled bob must immediately get 401, got %d", bobAfterRec.Code)
	}

	// 8. Internal CLI reset-password works ONLY on direct loopback + admin_token and revokes admin sessions.
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "cli-secret-token-xyz")
	cliBody, _ := json.Marshal(map[string]string{"username": "admin", "new_password": "NewAdminPassword99!"})
	// Proxied call rejected -> 403.
	proxCliReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/internal/cli/reset-password", bytes.NewReader(cliBody))
	proxCliReq.RemoteAddr = "127.0.0.1:50000"
	proxCliReq.Header.Set("X-Forwarded-For", "198.51.100.1")
	proxCliReq.Header.Set("Authorization", "Bearer cli-secret-token-xyz")
	proxCliRec := httptest.NewRecorder()
	router.ServeHTTP(proxCliRec, proxCliReq)
	if proxCliRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on proxied CLI RPC, got %d", proxCliRec.Code)
	}
	// Direct loopback call succeeds and invalidates old adminCookie.
	dirCliReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/internal/cli/reset-password", bytes.NewReader(cliBody))
	dirCliReq.RemoteAddr = "127.0.0.1:50000"
	dirCliReq.Header.Set("Authorization", "Bearer cli-secret-token-xyz")
	dirCliRec := httptest.NewRecorder()
	router.ServeHTTP(dirCliRec, dirCliReq)
	if dirCliRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on direct loopback CLI reset-password, got %d: %s", dirCliRec.Code, dirCliRec.Body.String())
	}
	oldAdmReq := httptest.NewRequest(http.MethodGet, "https://agy.example.com/gateway/protected", nil)
	oldAdmReq.AddCookie(adminCookie)
	oldAdmRec := httptest.NewRecorder()
	router.ServeHTTP(oldAdmRec, oldAdmReq)
	if oldAdmRec.Code != http.StatusUnauthorized {
		t.Fatalf("old admin cookie must be revoked after CLI password reset, got %d", oldAdmRec.Code)
	}
}

func TestHandleMePatchOwnProfile(t *testing.T) {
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

	h := NewAccountHandler(users, sessions, "2.0.0")
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/", h.HandleAuthRoutes)
	mux.HandleFunc("/api/v1/admin/", func(w http.ResponseWriter, r *http.Request) {
		if !h.HandleAdminUserAndOIDCRoutes(w, r) {
			http.NotFound(w, r)
		}
	})
	router := AccountAuthMiddleware(users, sessions, AccountAuthPolicy{}, mux)

	// Setup admin
	setupBody, _ := json.Marshal(map[string]string{"password": "AdminStrong123!", "confirm_password": "AdminStrong123!"})
	setupReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/auth/setup", bytes.NewReader(setupBody))
	setupRec := httptest.NewRecorder()
	router.ServeHTTP(setupRec, setupReq)
	var adminCookie *http.Cookie
	for _, c := range setupRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			adminCookie = c
		}
	}

	// Create member alice
	cuBody, _ := json.Marshal(map[string]any{
		"username":     "alice",
		"display_name": "Alice",
		"email":        "alice@example.com",
		"password":     "AliceStrong123!",
		"permissions": map[string]any{
			"platforms": map[string]bool{"antigravity": true, "chatgpt": true},
		},
	})
	cuReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/admin/users", bytes.NewReader(cuBody))
	cuReq.AddCookie(adminCookie)
	cuRec := httptest.NewRecorder()
	router.ServeHTTP(cuRec, cuReq)
	if cuRec.Code != http.StatusCreated {
		t.Fatalf("create alice failed: %d %s", cuRec.Code, cuRec.Body.String())
	}

	loginBody, _ := json.Marshal(map[string]string{"username": "alice", "password": "AliceStrong123!"})
	lReq := httptest.NewRequest(http.MethodPost, "https://agy.example.com/api/v1/auth/login", bytes.NewReader(loginBody))
	lRec := httptest.NewRecorder()
	router.ServeHTTP(lRec, lReq)
	var aliceCookie *http.Cookie
	for _, c := range lRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			aliceCookie = c
		}
	}

	// 1. Unauthenticated PATCH -> 401
	unauthReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/auth/me", bytes.NewBufferString(`{"display_name":"Nope"}`))
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated PATCH /api/v1/auth/me, got %d", unauthRec.Code)
	}

	// 2. Cross-origin CSRF rejected -> 403
	csrfReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/auth/me", bytes.NewBufferString(`{"display_name":"Evil"}`))
	csrfReq.Header.Set("Origin", "https://evil.invalid")
	csrfReq.AddCookie(aliceCookie)
	csrfRec := httptest.NewRecorder()
	router.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin PATCH /api/v1/auth/me, got %d", csrfRec.Code)
	}

	// 3. Regular user updates own display_name & email cleanly
	patchReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/auth/me", bytes.NewBufferString(`{"display_name":"林晓","email":"linxiao@example.com"}`))
	patchReq.Header.Set("Origin", "https://agy.example.com")
	patchReq.AddCookie(aliceCookie)
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating alice profile, got %d: %s", patchRec.Code, patchRec.Body.String())
	}
	var patchResp struct {
		OK   bool           `json:"ok"`
		User UserPublicView `json:"user"`
	}
	_ = json.Unmarshal(patchRec.Body.Bytes(), &patchResp)
	if !patchResp.OK || patchResp.User.DisplayName != "林晓" || patchResp.User.Email != "linxiao@example.com" || patchResp.User.Role != RoleUser {
		t.Fatalf("unexpected updated profile: %+v", patchResp)
	}

	// 4. Admin cannot reuse alice's email -> 409 Conflict
	dupReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/auth/me", bytes.NewBufferString(`{"email":"LINXIAO@example.com"}`))
	dupReq.Header.Set("Origin", "https://agy.example.com")
	dupReq.AddCookie(adminCookie)
	dupRec := httptest.NewRecorder()
	router.ServeHTTP(dupRec, dupReq)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate email, got %d: %s", dupRec.Code, dupRec.Body.String())
	}

	// 5. Invalid email -> 400; clearing nickname falls back to username
	badEmailReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/auth/me", bytes.NewBufferString(`{"email":"not-an-email"}`))
	badEmailReq.Header.Set("Origin", "https://agy.example.com")
	badEmailReq.AddCookie(adminCookie)
	badEmailRec := httptest.NewRecorder()
	router.ServeHTTP(badEmailRec, badEmailReq)
	if badEmailRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid email, got %d", badEmailRec.Code)
	}

	clearReq := httptest.NewRequest(http.MethodPatch, "https://agy.example.com/api/v1/auth/me", bytes.NewBufferString(`{"display_name":"  ","email":""}`))
	clearReq.Header.Set("Origin", "https://agy.example.com")
	clearReq.AddCookie(aliceCookie)
	clearRec := httptest.NewRecorder()
	router.ServeHTTP(clearRec, clearReq)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("expected 200 clearing profile fields, got %d: %s", clearRec.Code, clearRec.Body.String())
	}
	var clearResp struct {
		User UserPublicView `json:"user"`
	}
	_ = json.Unmarshal(clearRec.Body.Bytes(), &clearResp)
	if clearResp.User.DisplayName != "alice" || clearResp.User.Email != "" {
		t.Fatalf("expected fallback to username and cleared email, got %+v", clearResp.User)
	}
}
