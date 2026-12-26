package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func isolateAdminTestEnv(t *testing.T) (dataDir string, workDir string) {
	t.Helper()
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	dataDir = filepath.Join(root, "data")
	workDir = filepath.Join(root, "work")
	for _, d := range []string{homeDir, dataDir, workDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("AGY_DATA_DIR", dataDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg-config"))
	t.Setenv("XDG_DATA_DIR", filepath.Join(root, "xdg-data-dir"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg-data-home"))
	for _, k := range []string{"AGY_ENV", "MULTIGRAVITY_ENV"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	t.Chdir(workDir)
	return dataDir, workDir
}

func setupTestAdminConsole(t *testing.T) (*AdminConsole, *AuthStore, *AuthHandler, string) {
	t.Helper()
	dir, _ := isolateAdminTestEnv(t)
	store, err := NewAuthStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	mgr := NewPairingManager()
	handler := NewAuthHandler(store, mgr, "127.0.0.1", 58900, false)
	handler.SetEndpoints("192.168.10.10", "")
	t.Cleanup(handler.Close)

	ac, err := NewAdminConsole(dir, handler, 58900, "1.3.0-test")
	if err != nil {
		t.Fatalf("NewAdminConsole: %v", err)
	}
	t.Cleanup(ac.Close)

	envPath := filepath.Join(dir, ".env")
	ac.envUpdater = func(updates map[string]string) (string, error) {
		for k, v := range updates {
			t.Setenv(k, v)
		}
		return envPath, nil
	}
	return ac, store, handler, dir
}

func extractCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestAdminConsole_SetupPasswordPolicyPersistenceAndCSRF(t *testing.T) {
	ac, _, _, dir := setupTestAdminConsole(t)

	// 1. Uninitialized status check
	reqStatus := httptest.NewRequest(http.MethodGet, "/api/v1/admin/status", nil)
	recStatus := httptest.NewRecorder()
	ac.HandleHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("status HTTP = %d", recStatus.Code)
	}
	var statusResp map[string]any
	if err := json.Unmarshal(recStatus.Body.Bytes(), &statusResp); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if statusResp["initialized"] != false || statusResp["authenticated"] != false {
		t.Fatalf("expected uninitialized and unauthenticated, got %v", statusResp)
	}

	// 2. Unauthenticated config & pair access must fail with 401
	reqUnauthCfg := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	recUnauthCfg := httptest.NewRecorder()
	ac.HandleHTTP(recUnauthCfg, reqUnauthCfg)
	if recUnauthCfg.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated config, got %d", recUnauthCfg.Code)
	}

	reqUnauthPair := httptest.NewRequest(http.MethodPost, "/api/v1/admin/pair", nil)
	recUnauthPair := httptest.NewRecorder()
	ac.HandleHTTP(recUnauthPair, reqUnauthPair)
	if recUnauthPair.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated pair, got %d", recUnauthPair.Code)
	}

	// 3. Password validation: <4 rejected, mismatch rejected, "1234" numeric accepted without extra policy
	reqShort := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"123","confirm_password":"123"}`))
	reqShort.RemoteAddr = "127.0.0.1:41000"
	recShort := httptest.NewRecorder()
	ac.HandleHTTP(recShort, reqShort)
	if recShort.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for 3-char password, got %d", recShort.Code)
	}

	reqMismatch := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"1234","confirm_password":"1235"}`))
	reqMismatch.RemoteAddr = "127.0.0.1:41000"
	recMismatch := httptest.NewRecorder()
	ac.HandleHTTP(recMismatch, reqMismatch)
	if recMismatch.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for mismatch password, got %d", recMismatch.Code)
	}

	// Cross-site Origin must be rejected with 403
	reqCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"1234","confirm_password":"1234"}`))
	reqCSRF.RemoteAddr = "127.0.0.1:41000"
	reqCSRF.Host = "127.0.0.1:58900"
	reqCSRF.Header.Set("Origin", "https://evil.example")
	recCSRF := httptest.NewRecorder()
	ac.HandleHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site origin, got %d", recCSRF.Code)
	}

	// Valid setup with 4-digit password "1234"
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"1234","confirm_password":"1234"}`))
	reqSetup.RemoteAddr = "127.0.0.1:41000"
	reqSetup.Host = "127.0.0.1:58900"
	reqSetup.Header.Set("Origin", "http://127.0.0.1:58900")
	recSetup := httptest.NewRecorder()
	ac.HandleHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("setup expected 200, got %d: %s", recSetup.Code, recSetup.Body.String())
	}

	sessCookie := extractCookie(recSetup, AdminSessionCookieName)
	if sessCookie == nil || sessCookie.Value == "" || !sessCookie.HttpOnly || sessCookie.MaxAge < 86400*365 {
		t.Fatalf("expected long-lived HttpOnly cookie, got %+v", sessCookie)
	}

	// File permissions and zero plaintext leakage on disk
	cfgPath := filepath.Join(dir, AdminConsoleConfigFilename)
	fi, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat admin_console.json: %v", err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("expected mode 0600, got %o", fi.Mode().Perm())
	}
	rawDisk, _ := os.ReadFile(cfgPath)
	if strings.Contains(string(rawDisk), `"1234"`) {
		t.Fatalf("admin_console.json must not store plaintext password")
	}

	// Second setup call must be rejected with 409
	reqReSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"9999","confirm_password":"9999"}`))
	reqReSetup.RemoteAddr = "127.0.0.1:41000"
	recReSetup := httptest.NewRecorder()
	ac.HandleHTTP(recReSetup, reqReSetup)
	if recReSetup.Code != http.StatusConflict {
		t.Fatalf("expected 409 on repeat setup, got %d", recReSetup.Code)
	}

	// Authenticated config read
	reqCfg := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	reqCfg.AddCookie(sessCookie)
	recCfg := httptest.NewRecorder()
	ac.HandleHTTP(recCfg, reqCfg)
	if recCfg.Code != http.StatusOK {
		t.Fatalf("authenticated config expected 200, got %d", recCfg.Code)
	}

	// Logout -> re-login with wrong & right password
	reqLogout := httptest.NewRequest(http.MethodPost, "/api/v1/admin/logout", nil)
	reqLogout.AddCookie(sessCookie)
	recLogout := httptest.NewRecorder()
	ac.HandleHTTP(recLogout, reqLogout)
	if recLogout.Code != http.StatusOK {
		t.Fatalf("logout expected 200, got %d", recLogout.Code)
	}
	cleared := extractCookie(recLogout, AdminSessionCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected logout cookie MaxAge < 0, got %+v", cleared)
	}

	reqBadLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", strings.NewReader(`{"password":"0000"}`))
	recBadLogin := httptest.NewRecorder()
	ac.HandleHTTP(recBadLogin, reqBadLogin)
	if recBadLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", recBadLogin.Code)
	}

	reqGoodLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/login", strings.NewReader(`{"password":"1234"}`))
	recGoodLogin := httptest.NewRecorder()
	ac.HandleHTTP(recGoodLogin, reqGoodLogin)
	if recGoodLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 on correct password, got %d: %s", recGoodLogin.Code, recGoodLogin.Body.String())
	}
	cookieAfterLogin := extractCookie(recGoodLogin, AdminSessionCookieName)
	if cookieAfterLogin == nil || cookieAfterLogin.Value == "" {
		t.Fatalf("expected session cookie after login")
	}

	// Change password invalidates old session cookie and issues a fresh one
	reqChg := httptest.NewRequest(http.MethodPost, "/api/v1/admin/password", strings.NewReader(`{"current_password":"1234","new_password":"abcd","confirm_password":"abcd"}`))
	reqChg.AddCookie(cookieAfterLogin)
	recChg := httptest.NewRecorder()
	ac.HandleHTTP(recChg, reqChg)
	if recChg.Code != http.StatusOK {
		t.Fatalf("change password expected 200, got %d: %s", recChg.Code, recChg.Body.String())
	}
	newCookie := extractCookie(recChg, AdminSessionCookieName)
	if newCookie == nil || newCookie.Value == "" {
		t.Fatalf("expected fresh session cookie after password change")
	}

	reqOldCookie := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	reqOldCookie.AddCookie(cookieAfterLogin)
	recOldCookie := httptest.NewRecorder()
	ac.HandleHTTP(recOldCookie, reqOldCookie)
	if recOldCookie.Code != http.StatusUnauthorized {
		t.Fatalf("expected old cookie invalidated after password change, got %d", recOldCookie.Code)
	}

	reqNewCookie := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	reqNewCookie.AddCookie(newCookie)
	recNewCookie := httptest.NewRecorder()
	ac.HandleHTTP(recNewCookie, reqNewCookie)
	if recNewCookie.Code != http.StatusOK {
		t.Fatalf("expected new cookie accepted, got %d", recNewCookie.Code)
	}
}

func TestAdminConsole_ConfigHotReloadQRAndDevices(t *testing.T) {
	ac, store, handler, dir := setupTestAdminConsole(t)

	// Setup password first
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"pass","confirm_password":"pass"}`))
	reqSetup.RemoteAddr = "127.0.0.1:41000"
	recSetup := httptest.NewRecorder()
	ac.HandleHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d", recSetup.Code)
	}
	cookie := extractCookie(recSetup, AdminSessionCookieName)

	// Seed a paired device
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-phone-1",
		DeviceName: "Pixel 9",
		Platform:   "android",
		TokenHash:  HashToken("tok-1"),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
		LastSeenIP: "192.168.10.55",
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	// Save custom public URL + LAN IP + prefer_public_direct
	saveBody := `{"public_url":"https://gw.example.com:4433/extra","lan_host":"192.168.10.20","prefer_public_direct":true,"qr_compat_mode":"compat"}`
	reqSave := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", strings.NewReader(saveBody))
	reqSave.AddCookie(cookie)
	recSave := httptest.NewRecorder()
	ac.HandleHTTP(recSave, reqSave)
	if recSave.Code != http.StatusOK {
		t.Fatalf("save config expected 200, got %d: %s", recSave.Code, recSave.Body.String())
	}

	// Endpoints returned by AuthHandler must now contain both custom public HTTPS & LAN HTTP
	eps := handler.GetEndpointsForDevice(true)
	if len(eps) < 2 || eps[0].URL != "https://gw.example.com:4433" || eps[1].URL != "http://192.168.10.20:58900" {
		t.Fatalf("unexpected endpoints after save: %+v", eps)
	}
	if os.Getenv("DDNS_HOST") != "gw.example.com" || !strings.Contains(os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"), "https://gw.example.com:4433") {
		t.Fatalf("expected env hot-reloaded, DDNS_HOST=%q ALLOWED_ORIGINS=%q", os.Getenv("DDNS_HOST"), os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"))
	}

	// Re-create AdminConsole from disk to verify persistence across restarts
	handler2 := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	defer handler2.Close()
	ac2, err := NewAdminConsole(dir, handler2, 58900, "1.3.0-test")
	if err != nil {
		t.Fatalf("reload AdminConsole: %v", err)
	}
	defer ac2.Close()
	if pub, pref := handler2.PublicAccess(); pub != "https://gw.example.com:4433" || !pref {
		t.Fatalf("expected persisted public access after reload, got pub=%q pref=%v", pub, pref)
	}

	// Generate QR in compat mode vs e2ee mode
	SetDefaultE2EEPubKey("BTestE2EEPublicKeyBase64UrlEncodedPayload1234567890123456789012345678901234567890")
	defer SetDefaultE2EEPubKey("")

	reqCompat := httptest.NewRequest(http.MethodPost, "/api/v1/admin/pair", strings.NewReader(`{"mode":"compat"}`))
	reqCompat.AddCookie(cookie)
	recCompat := httptest.NewRecorder()
	ac.HandleHTTP(recCompat, reqCompat)
	if recCompat.Code != http.StatusOK {
		t.Fatalf("pair compat expected 200, got %d: %s", recCompat.Code, recCompat.Body.String())
	}
	var compatResp struct {
		URI        string `json:"uri"`
		SVG        string `json:"svg"`
		MatrixSize int    `json:"matrix_size"`
		PublicURL  string `json:"public_url"`
		LANURL     string `json:"lan_url"`
	}
	if err := json.Unmarshal(recCompat.Body.Bytes(), &compatResp); err != nil {
		t.Fatalf("unmarshal compat pair: %v", err)
	}
	if !strings.Contains(compatResp.URI, "host=gw.example.com") ||
		!strings.Contains(compatResp.URI, "port=4433") ||
		!strings.Contains(compatResp.URI, "ssl=1") ||
		!strings.Contains(compatResp.URI, "lan="+url.QueryEscape(compatResp.LANURL)) ||
		strings.Contains(compatResp.URI, "pk=") ||
		strings.Contains(compatResp.URI, "platform=") {
		t.Fatalf("unexpected compat URI: %s (lan_url=%s)", compatResp.URI, compatResp.LANURL)
	}
	if !strings.Contains(compatResp.SVG, `shape-rendering="crispEdges"`) ||
		!strings.Contains(compatResp.SVG, `fill="#000000"`) ||
		!strings.Contains(compatResp.SVG, `fill="#FFFFFF"`) {
		t.Fatalf("expected crisp monochrome SVG QR, got: %.200s", compatResp.SVG)
	}

	reqE2EE := httptest.NewRequest(http.MethodPost, "/api/v1/admin/pair", strings.NewReader(`{"mode":"e2ee"}`))
	reqE2EE.AddCookie(cookie)
	recE2EE := httptest.NewRecorder()
	ac.HandleHTTP(recE2EE, reqE2EE)
	if recE2EE.Code != http.StatusOK {
		t.Fatalf("pair e2ee expected 200, got %d", recE2EE.Code)
	}
	var e2eeResp struct {
		URI        string `json:"uri"`
		MatrixSize int    `json:"matrix_size"`
	}
	if err := json.Unmarshal(recE2EE.Body.Bytes(), &e2eeResp); err != nil {
		t.Fatalf("unmarshal e2ee pair: %v", err)
	}
	if !strings.Contains(e2eeResp.URI, "pk=") {
		t.Fatalf("expected pk in e2ee URI, got %s", e2eeResp.URI)
	}
	if compatResp.MatrixSize >= e2eeResp.MatrixSize {
		t.Fatalf("expected compat mode matrix (%d) strictly smaller/sparser than e2ee (%d)", compatResp.MatrixSize, e2eeResp.MatrixSize)
	}

	// Revoke paired device via admin API
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/devices/dev-phone-1", nil)
	reqDel.AddCookie(cookie)
	recDel := httptest.NewRecorder()
	ac.HandleHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete device expected 200, got %d: %s", recDel.Code, recDel.Body.String())
	}
	if len(store.ListDevices()) != 0 {
		t.Fatalf("expected 0 devices left after revocation")
	}
}
