package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestReview23_C14_C15_HeadlessHubRemoteChatGPTEntryAndOfflineNodeStaysOnChatGPT(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)

	users, sessions, acctHandler, adminCookie, _ := newTestV2Auth(t, dir)

	insp := inspector.NewInspector(time.Hour)
	p := proxy.NewProxy(insp)

	hubMgr, err := hub.NewHub(hub.Options{
		HubID:            "hub-headless-r23",
		HubName:          "Headless NAS Hub",
		Headless:         true,
		DataDir:          filepath.Join(dir, "hub"),
		Secret:           "r23-hub-secret",
		DisableDiscovery: true,
		Proxy:            p,
		Inspector:        insp,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	nodeBaseURL := (&url.URL{Scheme: "http", Host: "192.168.250.61:58900"}).String()
	nodeCfg, err := hubMgr.Store().UpsertNode(hub.NodeConfig{
		ID:             "node-b",
		Name:           "Node B",
		BaseURL:        nodeBaseURL,
		Token:          "tok-node-b",
		EnabledEngines: []string{"chatgpt"},
		Static:         true,
		Enabled:        true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	// Local Hub has ChatGPTEnabled == false (headless hub with no local Codex daemon).
	localEngCfg := auth.EngineRuntimeConfig{
		AntigravityEnabled:     false,
		ChatGPTEnabled:         false,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	}

	router := buildRouterWithOptions(
		users,
		sessions,
		acctHandler,
		p,
		insp,
		time.Now(),
		web.Handler(),
		auth.AccountAuthPolicy{},
		routerOptions{
			HubMgr:         hubMgr,
			EngineConfigFn: func() auth.EngineRuntimeConfig { return localEngCfg },
		},
	)

	// A non-admin account must get the same decision from the page and the
	// account APIs, even when the Hub does not run any engines locally.
	permissions := auth.ZeroPermissions()
	permissions.Platforms.ChatGPT = true
	permissions.ProjectMode = auth.ProjectModeAll
	member, err := users.CreateUser(auth.CreateUserInput{Username: "remote-member", Password: "example-test", Permissions: permissions})
	if err != nil {
		t.Fatal(err)
	}
	_, raw, err := sessions.CreateSession(member.ID, "web", "test", "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	checkAccess := func(want bool) {
		t.Helper()
		for _, path := range []string{"/api/v1/auth/me", "/api/v1/auth/status", "/chatgpt"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = "127.0.0.1:58900"
			req.RemoteAddr = "127.0.0.1:54321"
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: raw})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if path == "/chatgpt" {
				if (rec.Code == 200) != want {
					t.Errorf("%s availability=%d, want allowed=%v", path, rec.Code, want)
				}
				continue
			}
			var body struct {
				HasAccess bool                     `json:"has_any_access"`
				Platforms auth.PlatformPermissions `json:"effective_platforms"`
				Default   string                   `json:"default_engine"`
				Effective string                   `json:"effective_default_engine"`
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.HasAccess != want || body.Platforms.ChatGPT != want || body.Platforms.Antigravity {
				t.Errorf("%s response status=%d capabilities=%+v, want only remote ChatGPT=%v", path, rec.Code, body, want)
			}
			if (body.Default+body.Effective == auth.EngineChatGPT) != want {
				t.Errorf("%s: wrong default engine", path)
			}
		}
	}
	checkAccess(true)
	// Refreshing the local engine hook must not remove remote capabilities.
	acctHandler.SetHooks(nil, func() auth.EngineRuntimeConfig { return localEngCfg }, nil, nil, nil)
	checkAccess(true)

	// 1. Enabled remote node-b supports chatgpt -> GET /chatgpt?thread=b&node=node-b and GET /chatgpt
	// MUST serve 200 ChatGPT · Codex HTML shell (NEVER 302 redirect to /desktop!).
	for _, target := range []string{"/chatgpt?thread=b&node=node-b", "/chatgpt"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("C14/C15: Headless Hub GET %s returned status=%d Location=%q, want 200 ChatGPT shell",
				target, rec.Code, rec.Header().Get("Location"))
		}
		if !strings.Contains(rec.Body.String(), "ChatGPT · Codex") {
			t.Fatalf("C14/C15: Headless Hub GET %s body missing ChatGPT workbench HTML", target)
		}
	}

	// 2. Disable remote node-b:
	// - Explicit GET /chatgpt?thread=b&node=node-b MUST stay on /chatgpt (200 HTML shell) so frontend displays node-unavailable error instead of silently jumping to /desktop!
	// - Unscoped GET /chatgpt (with zero enabled ChatGPT nodes left) redirects 302 -> /desktop.
	nodeCfg.Enabled = false
	if _, err := hubMgr.Store().UpsertNode(nodeCfg); err != nil {
		t.Fatalf("disable node-b: %v", err)
	}
	checkAccess(false)
	reqDisabledExplicit := httptest.NewRequest(http.MethodGet, "/chatgpt?thread=b&node=node-b", nil)
	reqDisabledExplicit.Host = "127.0.0.1:58900"
	reqDisabledExplicit.RemoteAddr = "127.0.0.1:54321"
	reqDisabledExplicit.AddCookie(adminCookie)
	recDisabledExplicit := httptest.NewRecorder()
	router.ServeHTTP(recDisabledExplicit, reqDisabledExplicit)
	if recDisabledExplicit.Code != http.StatusOK || !strings.Contains(recDisabledExplicit.Body.String(), "ChatGPT · Codex") {
		t.Fatalf("C14/C15: explicit ?node=node-b when node-b disabled returned status=%d Location=%q, want 200 /chatgpt shell",
			recDisabledExplicit.Code, recDisabledExplicit.Header().Get("Location"))
	}

	reqDisabledUnscoped := httptest.NewRequest(http.MethodGet, "/chatgpt", nil)
	reqDisabledUnscoped.Host = "127.0.0.1:58900"
	reqDisabledUnscoped.RemoteAddr = "127.0.0.1:54321"
	reqDisabledUnscoped.AddCookie(adminCookie)
	recDisabledUnscoped := httptest.NewRecorder()
	router.ServeHTTP(recDisabledUnscoped, reqDisabledUnscoped)
	if recDisabledUnscoped.Code != http.StatusFound || recDisabledUnscoped.Header().Get("Location") != "/desktop" {
		t.Fatalf("C14/C15: unscoped /chatgpt with zero enabled ChatGPT nodes returned status=%d Location=%q, want 302 /desktop",
			recDisabledUnscoped.Code, recDisabledUnscoped.Header().Get("Location"))
	}
}
