package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func newTestV2Auth(t *testing.T, dir string) (*auth.UsersStore, *auth.SessionStore, *auth.AccountHandler, *http.Cookie, string) {
	t.Helper()
	users, err := auth.NewUsersStore(dir)
	if err != nil {
		t.Fatalf("NewUsersStore: %v", err)
	}
	sessions, err := auth.NewSessionStore(dir)
	if err != nil {
		t.Fatalf("NewSessionStore: %v", err)
	}
	t.Cleanup(sessions.Close)

	admin, err := users.InitAdmin("StrongAdmin#2026", "StrongAdmin#2026")
	if err != nil {
		t.Fatalf("InitAdmin: %v", err)
	}
	_, rawTok, err := sessions.CreateSession(admin.ID, "web", "TestBrowser", "test-ua", "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	acctHandler := auth.NewAccountHandler(users, sessions, "2.0.0-test")
	t.Cleanup(acctHandler.Close)
	cookie := &http.Cookie{Name: auth.SessionCookieName, Value: rawTok}
	return users, sessions, acctHandler, cookie, rawTok
}

func setupTestRouter(t *testing.T) http.Handler {
	tmpDir := t.TempDir()
	users, sessions, acctHandler, _, _ := newTestV2Auth(t, tmpDir)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	startTime := time.Now()
	webHandler := web.Handler()

	return buildRouter(users, sessions, acctHandler, p, insp, startTime, webHandler, auth.AccountAuthPolicy{})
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

	for _, p := range []string{"/auth", "/auth.css", "/auth.js", "/js/toast.js", "/js/custom-select.js", "/sw.js", "/manifest.json", "/manifest-en.json", "/manifest-desktop.json", "/favicon.ico", "/icons/icon-192.png"} {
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
	users, sessions, acctHandler, adminCookie, _ := newTestV2Auth(t, tmpDir)

	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	t.Cleanup(p.Shutdown)
	router := buildRouter(users, sessions, acctHandler, p, disc, time.Now(), web.Handler(), auth.AccountAuthPolicy{})

	const pcUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	const mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"

	// Unauthenticated GET / redirects 302 -> /auth
	reqAnon := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
	reqAnon.RemoteAddr = "127.0.0.1:50000"
	rrAnon := httptest.NewRecorder()
	router.ServeHTTP(rrAnon, reqAnon)
	if rrAnon.Code != http.StatusFound || !strings.HasPrefix(rrAnon.Header().Get("Location"), "/auth") {
		t.Fatalf("unauthenticated GET / expected 302 -> /auth, got %d loc=%q", rrAnon.Code, rrAnon.Header().Get("Location"))
	}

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
			reqPC.AddCookie(adminCookie)
			rrPC := httptest.NewRecorder()
			router.ServeHTTP(rrPC, reqPC)
			if rrPC.Code != http.StatusOK || !strings.Contains(rrPC.Body.String(), "/gateway/desktop-bundle.js") {
				t.Fatalf("PC GET / status = %d body=%s", rrPC.Code, rrPC.Body.String())
			}

			// 2. Mobile browser hitting GET / also receives unified workbench
			reqMob := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
			reqMob.RemoteAddr = "127.0.0.1:50002"
			reqMob.Header.Set("User-Agent", mobileUA)
			reqMob.AddCookie(adminCookie)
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
				reqMissingWB.AddCookie(adminCookie)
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
	reqMobRoot.AddCookie(adminCookie)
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
	reqMobConvo.AddCookie(adminCookie)
	rrMobConvo := httptest.NewRecorder()
	router.ServeHTTP(rrMobConvo, reqMobConvo)
	if rrMobConvo.Code != http.StatusOK || !strings.Contains(rrMobConvo.Body.String(), "/gateway/desktop-bundle.js") {
		t.Fatalf("iPhone GET /c/conv-1 must serve unified workbench, status=%d", rrMobConvo.Code)
	}

	reqLegacyPWA := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/pwa", nil)
	reqLegacyPWA.RemoteAddr = "127.0.0.1:50012"
	reqLegacyPWA.Header.Set("User-Agent", pcUA)
	reqLegacyPWA.AddCookie(adminCookie)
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
	users, sessions, acctHandler, adminCookie, _ := newTestV2Auth(t, tmpDir)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouter(users, sessions, acctHandler, p, insp, time.Now(), web.Handler(), auth.AccountAuthPolicy{})

	for _, withAuth := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "203.0.113.10:54321"
		if withAuth {
			req.AddCookie(adminCookie)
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

func TestPushTokenCrossUserProtection(t *testing.T) {
	tmpDir := t.TempDir()
	users, sessions, acctHandler, _, _ := newTestV2Auth(t, tmpDir)

	userA, err := users.CreateUser(auth.CreateUserInput{
		Username: "alice",
		Password: "AlicePassword#123",
		Permissions: auth.UserPermissions{
			Platforms: auth.PlatformPermissions{Antigravity: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	userB, err := users.CreateUser(auth.CreateUserInput{
		Username: "bob",
		Password: "BobPassword#123",
		Permissions: auth.UserPermissions{
			Platforms: auth.PlatformPermissions{Antigravity: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, tokB, err := sessions.CreateSession(userB.ID, "ios", "Bob iPhone", "ios-ua", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	pushStore, err := notifier.NewPushDeviceStore(filepath.Join(tmpDir, "push_devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = pushStore.UpsertAlertToken("dev_a", "ios", strings.Repeat("ab", 32), "production", nil, nil)
	_ = pushStore.BindOwner("dev_a", userA.ID, "sess_a")

	notif := notifier.NewNotifier(config.NotificationConfig{APNSEnabled: true})
	notif.AttachPushStore(pushStore)
	notif.AttachAPNsClient(notifier.NewAPNsRelayClient("https://apns.mock.invalid", pushStore), false)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(users, sessions, acctHandler, p, insp, time.Now(), web.Handler(), auth.AccountAuthPolicy{}, routerOptions{
		Notifier: notif,
	})

	// 1. User B attempting to modify User A's push device dev_a -> 403 Forbidden
	postCross := httptest.NewRequest(http.MethodPost, "/api/v1/device/push-token", strings.NewReader(`{"platform":"ios","token_type":"alert","device_id":"dev_a","token":"abcd"}`))
	postCross.RemoteAddr = "203.0.113.10:12345"
	postCross.Header.Set("Authorization", "Bearer "+tokB)
	rrCross := httptest.NewRecorder()
	router.ServeHTTP(rrCross, postCross)
	if rrCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user push token update, got %d: %s", rrCross.Code, rrCross.Body.String())
	}

	// 2. User B attempting to delete User A's push device dev_a -> 403 Forbidden
	delCross := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev_a", nil)
	delCross.RemoteAddr = "192.168.1.88:5555"
	delCross.Header.Set("Authorization", "Bearer "+tokB)
	rrDel := httptest.NewRecorder()
	router.ServeHTTP(rrDel, delCross)
	if rrDel.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user push token deletion, got %d: %s", rrDel.Code, rrDel.Body.String())
	}

	// 3. Unauthenticated LAN caller attempting to delete dev_a -> 401 Unauthorized
	delAnon := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev_a", nil)
	delAnon.RemoteAddr = "192.168.1.88:5555"
	rrAnon := httptest.NewRecorder()
	router.ServeHTTP(rrAnon, delAnon)
	if rrAnon.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated LAN push token deletion, got %d: %s", rrAnon.Code, rrAnon.Body.String())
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

func TestV2AuthModeRetiredEndpointsAndRoleGating(t *testing.T) {
	tmpDir := t.TempDir()
	users, sessions, acctHandler, adminCookie, _ := newTestV2Auth(t, tmpDir)

	// Create a ChatGPT-only user and a zero-permission user
	gptUser, err := users.CreateUser(auth.CreateUserInput{
		Username: "gptonly",
		Password: "UserPass#2026",
		Permissions: auth.UserPermissions{
			Platforms: auth.PlatformPermissions{Antigravity: false, ChatGPT: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, gptTok, err := sessions.CreateSession(gptUser.ID, "web", "Chrome", "ua", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	gptCookie := &http.Cookie{Name: auth.SessionCookieName, Value: gptTok}

	zeroUser, err := users.CreateUser(auth.CreateUserInput{
		Username: "pendinguser",
		Password: "UserPass#2026",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, zeroTok, err := sessions.CreateSession(zeroUser.ID, "web", "Chrome", "ua", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	zeroCookie := &http.Cookie{Name: auth.SessionCookieName, Value: zeroTok}

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(users, sessions, acctHandler, p, insp, time.Now(), web.Handler(), auth.AccountAuthPolicy{}, routerOptions{
		EngineConfigFn: func() auth.EngineRuntimeConfig {
			return auth.EngineRuntimeConfig{
				AntigravityEnabled:     true,
				ChatGPTEnabled:         true,
				DefaultEngine:          auth.EngineAntigravity,
				EffectiveDefaultEngine: auth.EngineAntigravity,
			}
		},
	})

	// 1. /api/v1/version & /healthz advertise auth_mode=accounts_v2 and min_client_version=2.0.0
	for _, ep := range []string{"/api/v1/version", "/healthz"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", ep, rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v", ep, err)
		}
		if body["auth_mode"] != auth.AuthModeAccountsV2 || body["min_client_version"] != auth.MinClientVersionV2 {
			t.Fatalf("%s missing v2 auth metadata: %+v", ep, body)
		}
	}

	// 2. Retired QR pairing, legacy devices, and E2EE relay endpoints return 410 Gone
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/auth/pair"},
		{http.MethodPost, "/api/v1/e2ee/rpc"},
		{http.MethodGet, "/api/v1/e2ee/ws"},
		{http.MethodGet, "/api/v1/devices"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusGone {
			t.Fatalf("%s %s expected 410 Gone, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 3. ChatGPT-only user hitting / or /desktop redirects to /chatgpt
	for _, path := range []string{"/", "/desktop"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(gptCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/chatgpt" {
			t.Fatalf("gpt-only user GET %s expected 302 -> /chatgpt, got %d loc=%q", path, rec.Code, rec.Header().Get("Location"))
		}
	}

	// 4. Zero-permission user hitting / redirects to /auth?pending=1
	reqZero := httptest.NewRequest(http.MethodGet, "/", nil)
	reqZero.AddCookie(zeroCookie)
	recZero := httptest.NewRecorder()
	router.ServeHTTP(recZero, reqZero)
	if recZero.Code != http.StatusFound || !strings.HasPrefix(recZero.Header().Get("Location"), "/auth") {
		t.Fatalf("zero-perm user GET / expected 302 -> /auth, got %d loc=%q", recZero.Code, recZero.Header().Get("Location"))
	}

	// 5. Non-admin hitting /api/v1/cockpit/quotas receives 403 Forbidden
	reqQuota := httptest.NewRequest(http.MethodGet, "/api/v1/cockpit/quotas", nil)
	reqQuota.AddCookie(gptCookie)
	recQuota := httptest.NewRecorder()
	router.ServeHTTP(recQuota, reqQuota)
	if recQuota.Code != http.StatusForbidden {
		t.Fatalf("non-admin GET /api/v1/cockpit/quotas expected 403, got %d: %s", recQuota.Code, recQuota.Body.String())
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

	users, sessions, acctHandler, _, testTok := newTestV2Auth(t, tmp)

	insp := noopInspector{}
	p := proxy.NewProxy(insp)

	router := buildRouter(users, sessions, acctHandler, p, insp, time.Now(), web.Handler(), auth.AccountAuthPolicy{})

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
	users, sessions, acctHandler, _, testTok := newTestV2Auth(t, tmpDir)

	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	t.Cleanup(p.Shutdown)
	disc.emit(inspector.InstanceInfo{
		PID: 9201, Port: lsPort, CSRFToken: "tok-i18n", IsHealthy: true,
		Version: "2.41.1", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"),
	})
	router := buildRouter(users, sessions, acctHandler, p, disc, time.Now(), web.Handler(), auth.AccountAuthPolicy{})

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

	badReq := httptest.NewRequest(http.MethodGet, "/i18n/nested/en.json", nil)
	badReq.RemoteAddr = "127.0.0.1:50000"
	badReq.Header.Set("Authorization", "Bearer "+testTok)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusNotFound {
		t.Fatalf("authenticated GET /i18n/nested/en.json expected 404, got %d (ct=%q)", badRec.Code, badRec.Header().Get("Content-Type"))
	}
}




