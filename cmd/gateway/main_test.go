package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"

	"github.com/gorilla/websocket"
)

func setupTestRouter(t *testing.T) http.Handler {
	tmpDir := t.TempDir()
	storePath := filepath.Join(tmpDir, "auth.json")
	authStore, err := auth.NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}
	t.Cleanup(authStore.Close)

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	startTime := time.Now()
	webHandler := web.Handler()

	return buildRouter(authStore, authHandler, p, insp, startTime, webHandler, auth.AuthPolicy{})
}

func TestHealthzEndpoint(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 from /healthz, got %d", rr.Code)
	}

	var resp map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %q", resp["status"])
	}
	if resp["os"] != runtime.GOOS {
		t.Errorf("expected os %q, got %q", runtime.GOOS, resp["os"])
	}
	if resp["platform"] != runtime.GOOS {
		t.Errorf("expected platform %q, got %q", runtime.GOOS, resp["platform"])
	}
}

func TestReadyzEndpoint(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	// Since inspector has no active language_server, status should be not_ready or 200 if active
	if rr.Code != http.StatusOK && rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 200 or 503 from /readyz, got %d", rr.Code)
	}

	var resp map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if _, ok := resp["status"]; !ok {
		t.Errorf("missing 'status' in readyz response: %+v", resp)
	}
	if resp["os"] != runtime.GOOS {
		t.Errorf("expected os %q, got %v", runtime.GOOS, resp["os"])
	}
	if resp["platform"] != runtime.GOOS {
		t.Errorf("expected platform %q, got %v", runtime.GOOS, resp["platform"])
	}
}

func TestSecurityHeaders(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("expected X-Content-Type-Options: nosniff, got %q", rr.Header().Get("X-Content-Type-Options"))
	}
	if rr.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("expected X-Frame-Options: DENY, got %q", rr.Header().Get("X-Frame-Options"))
	}
	if rr.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("expected Content-Security-Policy header")
	}
	if rr.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Errorf("expected Referrer-Policy: strict-origin-when-cross-origin, got %q", rr.Header().Get("Referrer-Policy"))
	}
	if rr.Header().Get("Strict-Transport-Security") != "" {
		t.Errorf("HSTS must not be set on plaintext HTTP, got %q", rr.Header().Get("Strict-Transport-Security"))
	}

	httpsReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	httpsReq.Header.Set("X-Forwarded-Proto", "https")
	httpsRR := httptest.NewRecorder()
	router.ServeHTTP(httpsRR, httpsReq)
	if httpsRR.Header().Get("Strict-Transport-Security") == "" {
		t.Errorf("expected HSTS when X-Forwarded-Proto is https")
	}
}

func TestGatewayStatusRequiresAuth(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	req.RemoteAddr = "192.168.1.50:12345"
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 from unauthenticated /gateway/status, got %d body=%s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "csrf_token") {
		t.Errorf("unauthenticated status must not leak csrf_token: %s", rr.Body.String())
	}
}

func TestUnauthorizedAPIRejected(t *testing.T) {
	router := setupTestRouter(t)

	// A non-whitelisted path should return 401 without auth token
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri=test", nil)
	// Non-loopback remote address
	req.RemoteAddr = "192.168.1.100:12345"
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized for remote request without token, got %d", rr.Code)
	}
}

func TestStaticWebAssetsAccessible(t *testing.T) {
	router := setupTestRouter(t)

	for _, p := range []string{"/js/e2ee.js", "/sw.js", "/manifest.json", "/manifest-en.json", "/manifest-desktop.json", "/favicon.ico", "/icons/icon-192.png"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected 200 for %s, got %d", p, rr.Code)
		}
	}
}

type stubMatrixDiscoverer struct {
	info      *inspector.InstanceInfo
	listeners []func(inspector.InstanceInfo)
}

func (s *stubMatrixDiscoverer) Current() *inspector.InstanceInfo {
	if s.info == nil {
		return nil
	}
	cp := *s.info
	return &cp
}
func (s *stubMatrixDiscoverer) Scan() *inspector.InstanceInfo { return s.Current() }
func (s *stubMatrixDiscoverer) Start()                        {}
func (s *stubMatrixDiscoverer) Stop()                         {}
func (s *stubMatrixDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {
	s.listeners = append(s.listeners, fn)
}
func (s *stubMatrixDiscoverer) emit(info inspector.InstanceInfo) {
	cp := info
	s.info = &cp
	for _, fn := range s.listeners {
		fn(cp)
	}
}

// TestRootRouteThreeModeMatrix verifies end-to-end unified `/` workbench routing across Desktop,
// IDE, and agy CLI upstreams for both PC and mobile clients, plus legacy /pwa redirect & AnGe-Gravity manifests.
func TestRootRouteThreeModeMatrix(t *testing.T) {
	proxy.ClearDesktopStaticCache()
	t.Cleanup(proxy.ClearDesktopStaticCache)

	var indexStatus int = http.StatusOK
	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if indexStatus != http.StatusOK {
				http.Error(w, "not found", indexStatus)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Antigravity</title><link rel="icon" href="/icon.png" /><script>window.__APP_CONFIG__={"csrfToken":"old","productName":"antigravity"};</script></head><body><script src="/main.js"></script></body></html>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("new auth store: %v", err)
	}
	t.Cleanup(authStore.Close)
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	t.Cleanup(p.Shutdown)
	router := buildRouter(authStore, authHandler, p, disc, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true})

	const pcUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	const mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"

	modes := []struct {
		name         string
		info         inspector.InstanceInfo
		upstreamCode int
	}{
		{
			name: "Desktop",
			info: inspector.InstanceInfo{
				PID: 9101, Port: lsPort, CSRFToken: "tok-desktop", IsHealthy: true,
				Version: "2.36.0", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"), IsCLI: false,
			},
			upstreamCode: http.StatusOK,
		},
		{
			name: "IDE",
			info: inspector.InstanceInfo{
				PID: 9102, Port: lsPort, CSRFToken: "tok-ide", IsHealthy: true,
				Version: "2.36.0", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"), IsCLI: false,
			},
			upstreamCode: http.StatusOK,
		},
		{
			name: "agy CLI",
			info: inspector.InstanceInfo{
				PID: 9103, Port: lsPort, CSRFToken: "tok-cli", IsHealthy: true,
				Version: "1.5.22", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity-cli"), IsCLI: true,
			},
			upstreamCode: http.StatusOK,
		},
	}

	for _, tc := range modes {
		t.Run(tc.name, func(t *testing.T) {
			proxy.ClearDesktopStaticCache()
			indexStatus = tc.upstreamCode
			disc.emit(tc.info)

			// 1. PC browser hitting GET / receives unified workbench
			reqPC := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
			reqPC.RemoteAddr = "127.0.0.1:50001"
			reqPC.Header.Set("User-Agent", pcUA)
			rrPC := httptest.NewRecorder()
			router.ServeHTTP(rrPC, reqPC)
			if rrPC.Code != http.StatusOK || !strings.Contains(rrPC.Body.String(), "/gateway/desktop-bundle.js") {
				t.Fatalf("PC GET / status = %d body=%s", rrPC.Code, rrPC.Body.String())
			}

			// 2. Mobile browser hitting GET / also receives unified workbench
			reqMob := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
			reqMob.RemoteAddr = "127.0.0.1:50002"
			reqMob.Header.Set("User-Agent", mobileUA)
			rrMob := httptest.NewRecorder()
			router.ServeHTTP(rrMob, reqMob)
			if rrMob.Code != http.StatusOK || !strings.Contains(rrMob.Body.String(), "/gateway/desktop-bundle.js") {
				t.Fatalf("expected mobile GET / to serve unified workbench, status=%d", rrMob.Code)
			}

			// 3. When upstream returns 404 for workbench HTML, respond 503 cleanly instead of looping to /?view=pwa
			if tc.info.IsCLI {
				proxy.ClearDesktopStaticCache()
				indexStatus = http.StatusNotFound
				reqMissingWB := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
				reqMissingWB.RemoteAddr = "127.0.0.1:50004"
				reqMissingWB.Header.Set("User-Agent", pcUA)
				rrMissingWB := httptest.NewRecorder()
				router.ServeHTTP(rrMissingWB, reqMissingWB)
				if rrMissingWB.Code != http.StatusServiceUnavailable {
					t.Fatalf("CLI with 404 upstream workbench should return 503, got %d loc=%q", rrMissingWB.Code, rrMissingWB.Header().Get("Location"))
				}
			}
		})
	}

	// 4. Unified Home Screen Web App ("AnGe-Gravity") + legacy /pwa & /desktop compatibility
	proxy.ClearDesktopStaticCache()
	indexStatus = http.StatusOK
	disc.emit(modes[0].info)

	reqMobRoot := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/desktop", nil)
	reqMobRoot.RemoteAddr = "127.0.0.1:50010"
	reqMobRoot.Header.Set("User-Agent", mobileUA)
	reqMobRoot.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	rrMobRoot := httptest.NewRecorder()
	router.ServeHTTP(rrMobRoot, reqMobRoot)
	if rrMobRoot.Code != http.StatusOK ||
		!strings.Contains(rrMobRoot.Body.String(), `/manifest.json?v=7`) ||
		!strings.Contains(rrMobRoot.Body.String(), `<meta name="apple-mobile-web-app-title" content="AnGe-Gravity" />`) ||
		strings.Contains(rrMobRoot.Body.String(), `AnGe-Gravity Native`) {
		t.Fatalf("GET /desktop must serve unified AnGe-Gravity HTML with /manifest.json?v=7, status=%d", rrMobRoot.Code)
	}

	reqMobConvo := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/c/conv-1", nil)
	reqMobConvo.RemoteAddr = "127.0.0.1:50011"
	reqMobConvo.Header.Set("User-Agent", mobileUA)
	rrMobConvo := httptest.NewRecorder()
	router.ServeHTTP(rrMobConvo, reqMobConvo)
	if rrMobConvo.Code != http.StatusOK || !strings.Contains(rrMobConvo.Body.String(), "/gateway/desktop-bundle.js") {
		t.Fatalf("iPhone GET /c/conv-1 must serve unified workbench, status=%d", rrMobConvo.Code)
	}

	reqLegacyPWA := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/pwa", nil)
	reqLegacyPWA.RemoteAddr = "127.0.0.1:50012"
	reqLegacyPWA.Header.Set("User-Agent", pcUA)
	rrLegacyPWA := httptest.NewRecorder()
	router.ServeHTTP(rrLegacyPWA, reqLegacyPWA)
	if rrLegacyPWA.Code != http.StatusFound || rrLegacyPWA.Header().Get("Location") != "/" {
		t.Fatalf("legacy GET /pwa must redirect 302 -> /, got status=%d loc=%q", rrLegacyPWA.Code, rrLegacyPWA.Header().Get("Location"))
	}

	for _, mfPath := range []string{"/manifest.json?v=7", "/manifest-desktop.json?v=6"} {
		reqMf := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900"+mfPath, nil)
		reqMf.RemoteAddr = "127.0.0.1:50013"
		rrMf := httptest.NewRecorder()
		router.ServeHTTP(rrMf, reqMf)
		if rrMf.Code != http.StatusOK ||
			!strings.Contains(rrMf.Body.String(), `"start_url": "/"`) ||
			!strings.Contains(rrMf.Body.String(), `"name": "AnGe-Gravity"`) ||
			!strings.Contains(rrMf.Body.String(), `"short_name": "AnGe-Gravity"`) ||
			strings.Contains(rrMf.Body.String(), `AnGe-Gravity Native`) {
			t.Fatalf("GET %s failed: status=%d body=%s", mfPath, rrMf.Code, rrMf.Body.String())
		}
	}
}

func TestOnboardingRedirect(t *testing.T) {
	router := setupTestRouter(t)

	// Test 1: Direct /onboarding?login=true redirects to /
	req := httptest.NewRequest(http.MethodGet, "/onboarding?login=true", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "/" {
		t.Errorf("expected Location '/', got %q", loc)
	}

	// Test 2: /onboarding with custom redirect parameter
	req2 := httptest.NewRequest(http.MethodGet, "/onboarding?login=true&redirect=/c/123", nil)
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", rr2.Code)
	}
	if loc := rr2.Header().Get("Location"); loc != "/c/123" {
		t.Errorf("expected Location '/c/123', got %q", loc)
	}

	// Test 3: Open redirect payloads must be sanitized to '/' (SEC-06)
	for _, evil := range []string{
		"https://evil.example.com",
		"//evil.example.com",
		`/\\evil.example.com`,
		`/\evil.example.com`,
		"/onboarding?login=true",
	} {
		reqEvil := httptest.NewRequest(http.MethodGet, "/onboarding?login=true&redirect="+evil, nil)
		rrEvil := httptest.NewRecorder()
		router.ServeHTTP(rrEvil, reqEvil)
		if rrEvil.Code != http.StatusTemporaryRedirect {
			t.Fatalf("expected 307 for redirect=%q, got %d", evil, rrEvil.Code)
		}
		if loc := rrEvil.Header().Get("Location"); loc != "/" {
			t.Errorf("open redirect payload %q escaped sanitizeLocalRedirect: Location=%q", evil, loc)
		}
	}
}

func TestNoCloudURLHeaderLeaked(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)
	devToken := "paired-device-secret-token"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-rp-test",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetPublicAccess("https://agy.example.com", true)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	for _, withAuth := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "203.0.113.10:54321"
		if withAuth {
			req.Header.Set("Authorization", "Bearer "+devToken)
		}
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if got := rr.Header().Get("X-Antigravity-Cloud-URL"); got != "" {
			t.Errorf("withAuth=%v: expected no X-Antigravity-Cloud-URL header, got %q", withAuth, got)
		}
	}
}

func TestExtractLangFlag(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		expectedLang string
		expectedArgs []string
	}{
		{
			name:         "no flag",
			args:         []string{"pair", "-port", "58900"},
			expectedLang: "",
			expectedArgs: []string{"pair", "-port", "58900"},
		},
		{
			name:         "separated flag",
			args:         []string{"--lang", "en", "pair"},
			expectedLang: "en",
			expectedArgs: []string{"pair"},
		},
		{
			name:         "equals flag",
			args:         []string{"run", "--lang=zh"},
			expectedLang: "zh",
			expectedArgs: []string{"run"},
		},
		{
			name:         "single dash equals flag",
			args:         []string{"-lang=en", "help"},
			expectedLang: "en",
			expectedArgs: []string{"help"},
		},
		{
			name:         "turkish separated flag",
			args:         []string{"--lang", "tr", "pair"},
			expectedLang: "tr",
			expectedArgs: []string{"pair"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := make([]string, len(tc.args))
			copy(args, tc.args)
			lang := extractLangFlag(&args)
			if lang != tc.expectedLang {
				t.Fatalf("expected lang %q, got %q", tc.expectedLang, lang)
			}
			if len(args) != len(tc.expectedArgs) {
				t.Fatalf("expected args %+v, got %+v", tc.expectedArgs, args)
			}
			for i := range args {
				if args[i] != tc.expectedArgs[i] {
					t.Errorf("arg[%d] expected %q, got %q", i, tc.expectedArgs[i], args[i])
				}
			}
		})
	}
}

func TestPushTokenCrossDeviceProtection(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	tokA := "tok_device_a_secret"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev_a",
		DeviceName: "Phone A",
		Platform:   "ios",
		TokenHash:  auth.HashToken(tokA),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true})

	// 1. Paired device dev_a attempting to modify dev_b's push token -> 403 Forbidden (LOW-01)
	postCross := httptest.NewRequest(http.MethodPost, "/api/v1/device/push-token", strings.NewReader(`{"platform":"ios","token_type":"alert","device_id":"dev_b","token":"abcd"}`))
	postCross.RemoteAddr = "203.0.113.10:12345"
	postCross.Header.Set("Authorization", "Bearer "+tokA)
	rrCross := httptest.NewRecorder()
	router.ServeHTTP(rrCross, postCross)
	if rrCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-device push token update, got %d: %s", rrCross.Code, rrCross.Body.String())
	}

	// 2. Unpaired TrustLAN synthetic caller attempting to delete dev_a's push token -> 403 Forbidden
	delLAN := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev_a", nil)
	delLAN.RemoteAddr = "192.168.1.88:5555"
	delLAN.Host = "192.168.1.1:58900"
	rrLAN := httptest.NewRecorder()
	router.ServeHTTP(rrLAN, delLAN)
	if rrLAN.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for TrustLAN push token deletion, got %d: %s", rrLAN.Code, rrLAN.Body.String())
	}
}

func TestNormalizeTopLevelCommand(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{"help", "help"},
		{"-h", "help"},
		{"-help", "help"},
		{"--help", "help"},
		{"version", "version"},
		{"-v", "version"},
		{"-version", "version"},
		{"--version", "version"},
		{"pair", "pair"},
		{"-port", "-port"},
	}
	for _, tc := range tests {
		if got := normalizeTopLevelCommand(tc.arg); got != tc.want {
			t.Errorf("normalizeTopLevelCommand(%q) = %q, want %q", tc.arg, got, tc.want)
		}
	}
}

func TestHealthz_HidesPubKeyOnlyWhenRelayAndDisableWeb(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	e2eeID, err := e2ee.LoadOrCreateIdentity(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetE2EEIdentity(e2eeID)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)

	// 1. Default relay (web enabled): /healthz MUST keep e2ee_pub for Web/PWA pairing.
	routerWebOn := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{}, routerOptions{
		RelayDisableWeb: false,
	})
	reqRelayOn := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqRelayOn = reqRelayOn.WithContext(e2ee.WithRelayTransport(reqRelayOn.Context()))
	rrOn := httptest.NewRecorder()
	routerWebOn.ServeHTTP(rrOn, reqRelayOn)
	if rrOn.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rrOn.Code)
	}
	var bodyOn map[string]any
	if err := json.NewDecoder(rrOn.Body).Decode(&bodyOn); err != nil {
		t.Fatal(err)
	}
	if bodyOn["e2ee_pub"] != e2eeID.PublicKeyB64() {
		t.Fatalf("expected e2ee_pub to remain visible when web enabled on relay, got %+v", bodyOn)
	}
	if bodyOn["e2ee_required"] != true {
		t.Fatalf("expected e2ee_required=true on relay transport, got %+v", bodyOn)
	}

	// 2. MGY_RELAY_DISABLE_WEB=1 on relay transport: hide e2ee_pub, version, os, platform; keep caps & e2ee=true.
	routerWebOff := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{}, routerOptions{
		RelayDisableWeb: true,
	})
	reqRelayOff := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqRelayOff = reqRelayOff.WithContext(e2ee.WithRelayTransport(reqRelayOff.Context()))
	rrOff := httptest.NewRecorder()
	routerWebOff.ServeHTTP(rrOff, reqRelayOff)
	if rrOff.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rrOff.Code)
	}
	if hdr := rrOff.Header().Get(e2ee.HeaderE2EECaps); hdr != e2ee.SupportedCaps {
		t.Fatalf("expected %s=%q, got %q", e2ee.HeaderE2EECaps, e2ee.SupportedCaps, hdr)
	}
	var bodyOff map[string]any
	if err := json.NewDecoder(rrOff.Body).Decode(&bodyOff); err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"e2ee_pub", "version", "os", "platform"} {
		if _, exists := bodyOff[hidden]; exists {
			t.Fatalf("expected %q hidden on relay /healthz when MGY_RELAY_DISABLE_WEB=1, got %+v", hidden, bodyOff)
		}
	}
	if bodyOff["e2ee"] != true || bodyOff["e2ee_required"] != true {
		t.Fatalf("expected e2ee=true and e2ee_required=true, got %+v", bodyOff)
	}

	// 3. Direct LAN/loopback request with MGY_RELAY_DISABLE_WEB=1 still exposes normal /healthz fields.
	reqLocal := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rrLocal := httptest.NewRecorder()
	routerWebOff.ServeHTTP(rrLocal, reqLocal)
	var bodyLocal map[string]any
	if err := json.NewDecoder(rrLocal.Body).Decode(&bodyLocal); err != nil {
		t.Fatal(err)
	}
	if bodyLocal["e2ee_pub"] != e2eeID.PublicKeyB64() {
		t.Fatalf("local /healthz should keep e2ee_pub even when MGY_RELAY_DISABLE_WEB=1, got %+v", bodyLocal)
	}
}

func TestWrapForceE2EEHandler_AllowsLocalLanTailscale_BlocksProxiedAndSupportsWS(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	e2eeID, err := e2ee.LoadOrCreateIdentity(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	devID := "dev-force-e2ee"
	devTok := "tok-force-e2ee-secret"
	devKey := bytes.Repeat([]byte{0x42}, 32)
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   devID,
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(devTok),
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(devKey),
		E2EEReady:  true,
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetE2EEIdentity(e2eeID)
	authHandler.SetForceE2EE(true)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)

	// Start isolated internal loopback WS listener just like runGatewayServerWithMode does when MGY_FORCE_E2EE=1.
	innerLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = innerLn.Close() })

	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{
		LocalWSAddr:     func() string { return innerLn.Addr().String() },
		RelayDisableWeb: true,
	})

	// Serve a simple WS echo endpoint on innerLn alongside raw router to prove e2ee.HandleWS dials without 426.
	innerMux := http.NewServeMux()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	innerMux.HandleFunc("/gateway/events", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		mt, msg, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(mt, append([]byte("echo:"), msg...))
		}
	})
	innerMux.Handle("/", router)
	innerSrv := &http.Server{Handler: innerMux}
	go innerSrv.Serve(innerLn)
	t.Cleanup(func() { _ = innerSrv.Close() })

	forced := wrapForceE2EEHandler(router, true)

	// 1. Direct loopback CLI request passes without 426.
	reqLoop := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	reqLoop.RemoteAddr = "127.0.0.1:54321"
	rrLoop := httptest.NewRecorder()
	forced.ServeHTTP(rrLoop, reqLoop)
	if rrLoop.Code != http.StatusOK {
		t.Fatalf("expected 200 for loopback request, got %d", rrLoop.Code)
	}

	// 2. Direct LAN and Tailscale CGNAT requests pass without 426.
	for _, addr := range []string{"192.168.50.10:12345", "100.100.42.5:12345"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = addr
		rr := httptest.NewRecorder()
		forced.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for direct private/Tailscale addr %s, got %d", addr, rr.Code)
		}
	}

	// 3. Proxied plaintext API request gets 426 Upgrade Required.
	reqProxied := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	reqProxied.RemoteAddr = "127.0.0.1:54321"
	reqProxied.Header.Set("X-Forwarded-For", "198.51.100.9")
	reqProxied.Header.Set("X-Forwarded-Proto", "https")
	rrProxied := httptest.NewRecorder()
	forced.ServeHTTP(rrProxied, reqProxied)
	if rrProxied.Code != http.StatusUpgradeRequired {
		t.Fatalf("expected 426 for proxied plaintext API under ForceE2EE, got %d body=%s", rrProxied.Code, rrProxied.Body.String())
	}

	// 4. Proxied static web shell gets 403 when RelayDisableWeb=true.
	reqWeb := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	reqWeb.RemoteAddr = "198.51.100.9:443"
	rrWeb := httptest.NewRecorder()
	forced.ServeHTTP(rrWeb, reqWeb)
	if rrWeb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for public web shell when RelayDisableWeb=true, got %d", rrWeb.Code)
	}

	// 5. E2EE WS tunnel through the ForceE2EE outer server succeeds because HandleWS dials isolated innerWSServer.
	outerSrv := httptest.NewServer(forced)
	t.Cleanup(outerSrv.Close)
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
	hdr := http.Header{
		"X-Forwarded-For":   []string{"198.51.100.9"},
		"X-Forwarded-Proto": []string{"https"},
	}
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial /api/v1/e2ee/ws under ForceE2EE failed: %v (resp=%v)", err, resp)
	}
	defer conn.Close()

	openPayload, _ := json.Marshal(e2ee.WSOpenFrame{
		Path:    "/gateway/events",
		Headers: map[string]string{"Authorization": "Bearer " + devTok},
		Seq:     "v1",
		TSMs:    time.Now().UnixMilli(),
		ReqID:   "ws-force-e2ee-test-01",
	})
	encOpen, err := e2ee.Encrypt(devKey, openPayload, e2ee.FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, encOpen); err != nil {
		t.Fatal(err)
	}
	c2sPlain := append([]byte{byte(websocket.TextMessage)}, []byte("ping")...)
	c2sEnc, err := e2ee.Encrypt(devKey, c2sPlain, e2ee.FrameSeqAAD(devID, "ws-c2s", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, c2sEnc); err != nil {
		t.Fatal(err)
	}
	_, encReply, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read encrypted ws reply failed: %v", err)
	}
	plainReply, err := e2ee.Decrypt(devKey, encReply, e2ee.FrameSeqAAD(devID, "ws-s2c", 0))
	if err != nil {
		t.Fatalf("decrypt ws reply with seq=0 failed: %v", err)
	}
	if got := string(plainReply[1:]); got != "echo:ping" {
		t.Fatalf("expected echo:ping, got %q", got)
	}
}

func TestRenderDesktopPairingHTML_FourLanguages(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	proxy.ResetUIPreferencesCache()
	t.Cleanup(proxy.ResetUIPreferencesCache)

	zhHantHTML := renderDesktopPairingHTML("zh-TW")
	for _, want := range []string{
		`<html lang="zh-Hant"`,
		`id="langTrigger"`,
		`id="langMenu"`,
		`role="listbox"`,
		`data-lang="zh-Hant"><span>繁體中文</span>`,
		`需要配對此裝置`,
		`區域網路`,
		`電腦終端機`,
		`var curLang = "zh-Hant";`,
		`var(--agy-radius-panel`,
		`var(--agy-radius-field`,
		`#err:empty, #bootErr:empty { display: none; }`,
	} {
		if !strings.Contains(zhHantHTML, want) {
			t.Errorf("zh-TW pairing HTML missing %q", want)
		}
	}
	for _, forbidden := range []string{"局域网", "终端查看", "配对链接", "#0a84ff", "#4f46e5", "#6366f1", "#131313", "#1e1e20"} {
		if strings.Contains(zhHantHTML, forbidden) {
			t.Errorf("zh-TW pairing HTML leaked forbidden text/color %q", forbidden)
		}
	}

	for lang, wantHTML := range map[string]string{
		i18n.LangZh: `<html lang="zh-CN"`,
		i18n.LangEn: `<html lang="en"`,
		i18n.LangJa: `<html lang="ja"`,
		i18n.LangTr: `<html lang="tr"`,
	} {
		got := renderDesktopPairingHTML(lang)
		if !strings.Contains(got, wantHTML) {
			t.Errorf("pairing HTML for %q missing %q", lang, wantHTML)
		}
		if !strings.Contains(got, `data-lang="tr"><span>Türkçe</span>`) {
			t.Errorf("pairing HTML for %q missing Turkish option inside language dropdown", lang)
		}
		if !strings.Contains(got, `data-lang="auto">`) {
			t.Errorf("pairing HTML for %q missing Auto option inside language dropdown", lang)
		}
	}

	trHTML := renderDesktopPairingHTML("tr-TR")
	for _, want := range []string{
		`<html lang="tr"`,
		`data-lang="tr"><span>Türkçe</span>`,
		`Bu Cihazı Eşleştir`,
		`Eşleştir ve Devam Et`,
		`var curLang = "tr";`,
	} {
		if !strings.Contains(trHTML, want) {
			t.Errorf("tr-TR pairing HTML missing %q", want)
		}
	}

	trShell := renderDesktopRelayShellHTML("tr")
	for _, want := range []string{
		`<html lang="tr"`,
		`id="langTrigger"`,
		`data-lang="tr"><span>Türkçe</span>`,
		`Çalışma Alanına Bağlanılıyor…`,
		`Tarayıcıyı Yeniden Eşleştir`,
		`var curLang = "tr";`,
		`#131c2e`,
		`#2dd4bf`,
	} {
		if !strings.Contains(trShell, want) {
			t.Errorf("tr relay shell HTML missing %q", want)
		}
	}
	for _, forbidden := range []string{"#4f46e5", "#6366f1", ".lang-bar"} {
		if strings.Contains(trShell, forbidden) {
			t.Errorf("tr relay shell HTML leaked legacy selector/color %q", forbidden)
		}
	}

	// Verify Accept-Language: tr-TR resolves to Turkish desktop pairing page when AnGe-Gravity appLanguage is "system".
	req := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	req.Header.Set("Accept-Language", "tr-TR,tr;q=0.9,en;q=0.8")
	rec := httptest.NewRecorder()
	serveDesktopPairingPage(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<html lang="tr"`) || !strings.Contains(rec.Body.String(), `Bu Cihazı Eşleştir`) || !strings.Contains(rec.Body.String(), `data-lang-pref="auto"`) {
		t.Errorf("serveDesktopPairingPage with Accept-Language tr-TR returned status=%d without Turkish HTML/auto pref", rec.Code)
	}
}

func TestDesktopPairingPage_FollowsAnGeGravityLanguageRadiusAndThemeSettings(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	proxy.ResetUIPreferencesCache()
	t.Cleanup(proxy.ResetUIPreferencesCache)

	// Persist AnGe-Gravity globalCornerRadius = 14, appLanguage = "ja", appTheme = "dark"
	if err := os.WriteFile(filepath.Join(dataDir, "ui_prefs.json"), []byte(`{"version":1,"completedTaskDismissMinutes":30,"globalCornerRadius":14,"updatedAt":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "ui_preferences.json"), []byte(`{"appLanguage":"ja","appTheme":"dark","updatedAtMs":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	proxy.ResetUIPreferencesCache()

	// Even with Accept-Language: en-US, pairing page defaults to persisted AnGe-Gravity settings (ja + dark + 14px radius)
	req := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	rec := httptest.NewRecorder()
	serveDesktopPairingPage(rec, req)
	body := rec.Body.String()
	for _, want := range []string{
		`<html lang="ja" data-theme="dark" style="--agy-radius-base:14px;--agy-radius-field:14px;--agy-radius-card:15px;--agy-radius-panel:17px;--agy-radius-micro:6px">`,
		`data-lang-pref="ja"`,
		`id="langLabel">日本語</span>`,
		`このデバイスをペアリング`,
		`var serverTheme = "dark";`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("serveDesktopPairingPage missing persisted AnGe-Gravity preference %q", want)
		}
	}

	// Explicit mgy_lang=auto cookie overrides gateway fixed language back to browser Accept-Language
	reqAuto := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	reqAuto.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	reqAuto.AddCookie(&http.Cookie{Name: proxy.DesktopLangCookieName, Value: "auto"})
	recAuto := httptest.NewRecorder()
	serveDesktopPairingPage(recAuto, reqAuto)
	if !strings.Contains(recAuto.Body.String(), `<html lang="zh-CN" data-theme="dark"`) || !strings.Contains(recAuto.Body.String(), `data-lang-pref="auto"`) {
		t.Errorf("expected explicit mgy_lang=auto cookie to restore browser language negotiation")
	}

	// Verify 0px global corner radius + light theme on relay shell page
	if err := os.WriteFile(filepath.Join(dataDir, "ui_prefs.json"), []byte(`{"version":1,"completedTaskDismissMinutes":30,"globalCornerRadius":0,"updatedAt":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "ui_preferences.json"), []byte(`{"appLanguage":"zh-CN","appTheme":"light","updatedAtMs":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Trigger reload on new path by using a fresh temp dir for ui_prefs cache isolation
	dataDir0 := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir0)
	if err := os.WriteFile(filepath.Join(dataDir0, "ui_prefs.json"), []byte(`{"version":1,"completedTaskDismissMinutes":30,"globalCornerRadius":0,"updatedAt":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir0, "ui_preferences.json"), []byte(`{"appLanguage":"zh-CN","appTheme":"light","updatedAtMs":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	proxy.ResetUIPreferencesCache()

	recShell := httptest.NewRecorder()
	serveDesktopRelayShellPage(recShell, httptest.NewRequest(http.MethodGet, "/desktop", nil))
	shellBody := recShell.Body.String()
	for _, want := range []string{
		`<html lang="zh-CN" data-theme="light" style="--agy-radius-base:0px;--agy-radius-field:0px;--agy-radius-card:0px;--agy-radius-panel:0px;--agy-radius-micro:0px">`,
		`data-lang-pref="zh"`,
		`id="langLabel">简体中文</span>`,
		`var serverTheme = "light";`,
	} {
		if !strings.Contains(shellBody, want) {
			t.Errorf("serveDesktopRelayShellPage missing 0px/light/zh persisted preference %q", want)
		}
	}
}

func TestResolvePairedStreamDeviceID_TrustLANAndLocalhost(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	tokIOS := "tok_lan_ios_secret"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev_ios_real",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(tokIOS),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	// 1. TrustLAN synthetic context ("lan-...") with explicit Bearer token -> resolves real paired device ID.
	lanReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1", nil)
	lanReq.Header.Set("Authorization", "Bearer "+tokIOS)
	lanReq = lanReq.WithContext(context.WithValue(lanReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-192.168.1.42"}))
	if got := resolvePairedStreamDeviceID(lanReq, authStore); got != "dev_ios_real" {
		t.Fatalf("TrustLAN Bearer resolved %q, want dev_ios_real", got)
	}

	// 2. Localhost synthetic context ("admin-local") with WS ticket -> resolves real paired device ID.
	ticket, err := authStore.IssueWSTicket("dev_ios_real")
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	localTicketReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1&ticket="+ticket, nil)
	localTicketReq = localTicketReq.WithContext(context.WithValue(localTicketReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "admin-local"}))
	if got := resolvePairedStreamDeviceID(localTicketReq, authStore); got != "dev_ios_real" {
		t.Fatalf("Localhost WS ticket resolved %q, want dev_ios_real", got)
	}

	// 3. Real paired device already in context (e.g. via E2EE relay) -> returned directly without touching store.
	relayReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1", nil)
	relayReq = relayReq.WithContext(context.WithValue(relayReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "dev_ios_real"}))
	if got := resolvePairedStreamDeviceID(relayReq, authStore); got != "dev_ios_real" {
		t.Fatalf("Relay context resolved %q, want dev_ios_real", got)
	}

	// 4. Unpaired LAN browser without token -> falls back to synthetic LAN ID.
	anonLanReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1", nil)
	anonLanReq = anonLanReq.WithContext(context.WithValue(anonLanReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-192.168.1.99"}))
	if got := resolvePairedStreamDeviceID(anonLanReq, authStore); got != "lan-192.168.1.99" {
		t.Fatalf("Anonymous LAN fallback resolved %q, want lan-192.168.1.99", got)
	}
}

func TestFormatUpstreamBannerDesc(t *testing.T) {
	if got := formatUpstreamBannerDesc(true, nil, "", nil); !strings.Contains(got, "Hub") {
		t.Fatalf("headless banner = %q, want Hub mention", got)
	}
	managedCur := &inspector.InstanceInfo{PID: 4321, Port: 54321, IsHealthy: true}
	managedSt := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorRunning, PID: 4321}
	if got := formatUpstreamBannerDesc(false, managedCur, "", managedSt); !strings.Contains(got, "4321") || !strings.Contains(got, "CLI") {
		t.Fatalf("managed CLI connected banner = %q, want PID and CLI tag", got)
	}
	conflictSt := &inspector.CLISupervisorStatus{
		State:                inspector.CLISupervisorRunning,
		PID:                  4321,
		ExternalConflictPIDs: []int{12345},
	}
	if got := formatUpstreamBannerDesc(false, managedCur, "", conflictSt); !strings.Contains(got, "4321") || !strings.Contains(got, "12345") {
		t.Fatalf("managed CLI conflict banner = %q, want both managed PID 4321 and external PID 12345", got)
	}
	startingConflictSt := &inspector.CLISupervisorStatus{
		State:                inspector.CLISupervisorStarting,
		ExternalConflictPIDs: []int{12345},
	}
	if got := formatUpstreamBannerDesc(false, nil, "", startingConflictSt); !strings.Contains(got, "12345") {
		t.Fatalf("starting managed CLI conflict banner = %q, want external PID 12345", got)
	}
	missSt := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorBinaryMissing}
	if got := formatUpstreamBannerDesc(false, nil, "", missSt); !strings.Contains(got, "MGY_CLI_BINARY") {
		t.Fatalf("missing binary banner = %q, want MGY_CLI_BINARY hint", got)
	}
	if got := formatUpstreamBannerDesc(false, nil, inspector.ReasonCLIMissingCSRF, nil); !strings.Contains(got, "csrf_token") || !strings.Contains(got, "MGY_AUTO_START_CLI") {
		t.Fatalf("cli_missing_csrf banner = %q, want csrf_token and MGY_AUTO_START_CLI hint", got)
	}
}

func TestFormatCLIConflictBanner(t *testing.T) {
	managedCur := &inspector.InstanceInfo{PID: 4321, Port: 54321, IsHealthy: true}
	cleanSt := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorRunning, PID: 4321}

	// 1. Clean single-process managed CLI or headless mode produces no warning noise.
	if got := formatCLIConflictBanner(false, managedCur, "", cleanSt, nil); got != "" {
		t.Fatalf("expected empty conflict banner for clean managed CLI, got %q", got)
	}
	if got := formatCLIConflictBanner(true, nil, inspector.ReasonCLIMissingCSRF, nil, []int{12345}); got != "" {
		t.Fatalf("expected empty conflict banner for headless mode, got %q", got)
	}

	// 2 & 3. Verify all 5 supported languages render dual-process & prevention notices cleanly.
	prevLang := i18n.GetLang()
	defer i18n.SetLang(prevLang)

	conflictSt := &inspector.CLISupervisorStatus{
		State:                inspector.CLISupervisorRunning,
		PID:                  4321,
		ExternalConflictPIDs: []int{12345},
	}
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja", "tr"} {
		i18n.SetLang(lang)

		desc := formatUpstreamBannerDesc(false, managedCur, "", conflictSt)
		if !strings.Contains(desc, "4321") || !strings.Contains(desc, "12345") || strings.Contains(desc, "%!") {
			t.Fatalf("[%s] conflict upstream banner invalid: %q", lang, desc)
		}

		dualNotice := formatCLIConflictBanner(false, managedCur, "", conflictSt, []int{12345})
		for _, want := range []string{"12345", "4321", "MGY_PREFER_TARGET=cli", "MGY_AUTO_START_CLI=0", "agy_cli_guide"} {
			if !strings.Contains(dualNotice, want) {
				t.Fatalf("[%s] dual-process conflict banner missing %q:\n%s", lang, want, dualNotice)
			}
		}
		if strings.Contains(dualNotice, "%!") {
			t.Fatalf("[%s] dual-process conflict banner has fmt formatting artifact:\n%s", lang, dualNotice)
		}

		preventNotice := formatCLIConflictBanner(false, nil, inspector.ReasonCLIMissingCSRF, nil, []int{24680})
		for _, want := range []string{"24680", "MGY_AUTO_START_CLI=1", "MGY_AUTO_START_CLI=0", "MGY_PREFER_TARGET=cli", "agy_cli_guide"} {
			if !strings.Contains(preventNotice, want) {
				t.Fatalf("[%s] split-brain prevention banner missing %q:\n%s", lang, want, preventNotice)
			}
		}
		if strings.Contains(preventNotice, "%!") {
			t.Fatalf("[%s] split-brain prevention banner has fmt formatting artifact:\n%s", lang, preventNotice)
		}
	}
}

func TestStandaloneHubStatusAndVoiceAndStepsRouting(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	authStore, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	const testTok = "tok-standalone-route-test"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-route-test",
		DeviceName: "TestMac",
		Platform:   "web",
		TokenHash:  auth.HashToken(testTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	insp := noopInspector{}
	p := proxy.NewProxy(insp)
	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, "127.0.0.1", 58900, false)
	defer authHandler.Close()

	policy := auth.AuthPolicy{TrustLAN: true, ListenLoopback: true}
	router := buildRouterWithHub(authStore, authHandler, p, insp, time.Now(), web.Handler(), policy, nil, nil)

	// 1. Standalone /gateway/hub/status returns 200 JSON (not 404)
	hubReq := httptest.NewRequest(http.MethodGet, "/gateway/hub/status", nil)
	hubReq.RemoteAddr = "127.0.0.1:50000"
	hubReq.Header.Set("Authorization", "Bearer "+testTok)
	hubRec := httptest.NewRecorder()
	router.ServeHTTP(hubRec, hubReq)
	if hubRec.Code != http.StatusOK {
		t.Fatalf("standalone /gateway/hub/status code=%d body=%s", hubRec.Code, hubRec.Body.String())
	}
	if !strings.Contains(hubRec.Body.String(), `"mode":"standalone"`) || !strings.Contains(hubRec.Body.String(), `"enabled":false`) {
		t.Fatalf("unexpected standalone hub status body: %s", hubRec.Body.String())
	}

	// 2. /voice/chats routes to proxy (NOT SPA index.html)
	voiceReq := httptest.NewRequest(http.MethodGet, "/voice/chats", nil)
	voiceReq.RemoteAddr = "127.0.0.1:50000"
	voiceReq.Header.Set("Authorization", "Bearer "+testTok)
	voiceRec := httptest.NewRecorder()
	router.ServeHTTP(voiceRec, voiceReq)
	if strings.Contains(strings.ToLower(voiceRec.Header().Get("Content-Type")), "text/html") || strings.Contains(voiceRec.Body.String(), "<!DOCTYPE html") {
		t.Fatalf("/voice/chats must NOT fall through to SPA index.html; got status=%d ct=%q", voiceRec.Code, voiceRec.Header().Get("Content-Type"))
	}

	// 3. /gateway/cascade/steps routes to HandleCascadeSteps (400 missing cascadeId, NOT 404)
	stepsReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps", nil)
	stepsReq.RemoteAddr = "127.0.0.1:50000"
	stepsReq.Header.Set("Authorization", "Bearer "+testTok)
	stepsRec := httptest.NewRecorder()
	router.ServeHTTP(stepsRec, stepsReq)
	if stepsRec.Code != http.StatusBadRequest {
		t.Fatalf("/gateway/cascade/steps missing cascadeId expected 400, got %d: %s", stepsRec.Code, stepsRec.Body.String())
	}
}

func TestRouter_DesktopI18nCatalogRouting(t *testing.T) {
	proxy.ClearDesktopStaticCache()
	t.Cleanup(proxy.ClearDesktopStaticCache)

	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/i18n/zh-CN.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"707767197206337651":{"message":"新建对话"}}`))
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Antigravity</title></head><body><script src="/main.js?v=2247c7df"></script></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("new auth store: %v", err)
	}
	t.Cleanup(authStore.Close)
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	t.Cleanup(p.Shutdown)
	disc.emit(inspector.InstanceInfo{
		PID: 9201, Port: lsPort, CSRFToken: "tok-i18n", IsHealthy: true,
		Version: "2.41.1", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"),
	})
	router := buildRouter(authStore, authHandler, p, disc, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true})

	// Valid i18n catalog MUST return upstream JSON, never SPA index.html.
	req := httptest.NewRequest(http.MethodGet, "/i18n/zh-CN.json?v=2247c7df", nil)
	req.RemoteAddr = "203.0.113.10:50000" // non-LAN unauthenticated browser (must bypass auth like /main.js)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /i18n/zh-CN.json code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(strings.ToLower(rec.Header().Get("Content-Type")), "application/json") {
		t.Fatalf("GET /i18n/zh-CN.json Content-Type=%q, want application/json", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), `"新建对话"`) {
		t.Fatalf("GET /i18n/zh-CN.json body=%s", rec.Body.String())
	}

	// Non-catalog path under /i18n/ MUST NOT bypass auth (401) and even when authenticated MUST return 404 (not SPA HTML).
	unauthBadReq := httptest.NewRequest(http.MethodGet, "/i18n/nested/en.json", nil)
	unauthBadReq.RemoteAddr = "127.0.0.1:50000"
	unauthBadRec := httptest.NewRecorder()
	router.ServeHTTP(unauthBadRec, unauthBadReq)
	if unauthBadRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /i18n/nested/en.json expected 401, got %d", unauthBadRec.Code)
	}

	const testTok = "tok-i18n-route-test"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-i18n-test",
		DeviceName: "TestMac",
		Platform:   "web",
		TokenHash:  auth.HashToken(testTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	badReq := httptest.NewRequest(http.MethodGet, "/i18n/nested/en.json", nil)
	badReq.RemoteAddr = "127.0.0.1:50000"
	badReq.Header.Set("Authorization", "Bearer "+testTok)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusNotFound {
		t.Fatalf("authenticated GET /i18n/nested/en.json expected 404, got %d (ct=%q)", badRec.Code, badRec.Header().Get("Content-Type"))
	}
}




