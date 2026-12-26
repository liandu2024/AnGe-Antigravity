package main

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestExplicitPairingWithExistingSession(t *testing.T) {
	store, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const token = "fake-test-cookie"
	if err := store.AddDevice(auth.PairedDevice{
		DeviceID: "device", DeviceName: "test", Platform: "ios",
		TokenHash: auth.HashToken(token), CreatedAt: time.Now(), LastSeenAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	ah := auth.NewAuthHandler(store, auth.NewPairingManager(), "127.0.0.1", 58900, false)
	defer ah.Close()
	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	defer p.Shutdown()
	cfg := auth.EngineRuntimeConfig{
		ChatGPTEnabled: true, DefaultEngine: auth.EngineChatGPT, EffectiveDefaultEngine: auth.EngineChatGPT,
	}
	router := buildRouterWithOptions(store, ah, p, disc, time.Now(), web.Handler(), auth.AuthPolicy{},
		routerOptions{EngineConfigFn: func() auth.EngineRuntimeConfig { return cfg }})
	for _, tc := range []struct {
		url, cookie string
		wantForm    bool
	}{
		{"/?pair_code=fresh", "", true},
		{"/?pair_code=fresh", "expired", true},
		{"/?pair_code=fresh", token, true},
		{"/chatgpt?pair_code=fresh", token, true},
		{"/chatgpt?code=fresh", token, true},
		{"/chatgpt?gw=GB", token, false},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		req.Host = "gw.example.com"
		req.RemoteAddr = "203.0.113.8:54321"
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: auth.DeviceCookieName, Value: tc.cookie})
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		form := strings.Contains(rec.Body.String(), `id="f"`)
		workbench := strings.Contains(rec.Body.String(), "ChatGPT · Codex")
		if rec.Code != http.StatusOK || form != tc.wantForm || workbench == tc.wantForm {
			t.Errorf("%s cookie=%t status=%d form=%t workbench=%t", tc.url, tc.cookie != "", rec.Code, form, workbench)
		}
	}
}

func TestRelayPairingEntryPrefersFreshCodeOverSavedSession(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required to run relay shell JavaScript")
	}
	html := renderDesktopRelayShellHTML("en")
	initStart := strings.LastIndex(html, "var qs = new URLSearchParams(location.search);")
	initEnd := strings.Index(html, "function showPair(msg)")
	start := strings.LastIndex(html, "if (window.__MGY_E2EE__ && window.__MGY_E2EE__.isPortalRedirecting")
	end := strings.LastIndex(html, "})();")
	if initStart < 0 || initEnd <= initStart || start < 0 || end <= start {
		t.Fatal("could not locate relay shell entry code")
	}
	source := `
const assert = require("node:assert/strict");
function run(search, saved) {
  const input = {}, history = {replaceState() {}}, location = {search, pathname: "/", hash: ""};
  const window = {__MGY_E2EE__: {getCreds: () => saved}};
  const calls = [];
  function loadDesktopWorkbench() {calls.push("workbench")}
  function showPair() {calls.push("pair")}
` + html[initStart:initEnd] + html[start:end] + `
  return [calls, input.value];
}
assert.deepEqual(run("?pair_code=fresh", true), [["pair"], "fresh"]);
assert.deepEqual(run("?code=fresh", true), [["pair"], "fresh"]);
assert.deepEqual(run("", true), [["workbench"], undefined]);
assert.deepEqual(run("", false), [["pair"], undefined]);
`
	if out, err := exec.Command(node, "-e", source).CombinedOutput(); err != nil {
		t.Fatalf("relay shell: %v\n%s", err, out)
	}
}
