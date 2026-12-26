package main

import (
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

	authStore, err := auth.NewAuthStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	authHandler := auth.NewAuthHandler(authStore, auth.NewPairingManager(), "127.0.0.1", 58900, false)
	defer authHandler.Close()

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
		authStore,
		authHandler,
		p,
		insp,
		time.Now(),
		web.Handler(),
		auth.AuthPolicy{ListenLoopback: true},
		routerOptions{
			HubMgr:         hubMgr,
			EngineConfigFn: func() auth.EngineRuntimeConfig { return localEngCfg },
		},
	)

	// 1. Enabled remote node-b supports chatgpt -> GET /chatgpt?thread=b&node=node-b and GET /chatgpt
	// MUST serve 200 ChatGPT · Codex HTML shell (NEVER 302 redirect to /desktop!).
	for _, target := range []string{"/chatgpt?thread=b&node=node-b", "/chatgpt"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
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
	reqDisabledExplicit := httptest.NewRequest(http.MethodGet, "/chatgpt?thread=b&node=node-b", nil)
	reqDisabledExplicit.Host = "127.0.0.1:58900"
	reqDisabledExplicit.RemoteAddr = "127.0.0.1:54321"
	recDisabledExplicit := httptest.NewRecorder()
	router.ServeHTTP(recDisabledExplicit, reqDisabledExplicit)
	if recDisabledExplicit.Code != http.StatusOK || !strings.Contains(recDisabledExplicit.Body.String(), "ChatGPT · Codex") {
		t.Fatalf("C14/C15: explicit ?node=node-b when node-b disabled returned status=%d Location=%q, want 200 /chatgpt shell",
			recDisabledExplicit.Code, recDisabledExplicit.Header().Get("Location"))
	}

	reqDisabledUnscoped := httptest.NewRequest(http.MethodGet, "/chatgpt", nil)
	reqDisabledUnscoped.Host = "127.0.0.1:58900"
	reqDisabledUnscoped.RemoteAddr = "127.0.0.1:54321"
	recDisabledUnscoped := httptest.NewRecorder()
	router.ServeHTTP(recDisabledUnscoped, reqDisabledUnscoped)
	if recDisabledUnscoped.Code != http.StatusFound || recDisabledUnscoped.Header().Get("Location") != "/desktop" {
		t.Fatalf("C14/C15: unscoped /chatgpt with zero enabled ChatGPT nodes returned status=%d Location=%q, want 302 /desktop",
			recDisabledUnscoped.Code, recDisabledUnscoped.Header().Get("Location"))
	}
}
