package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

func TestReview23R3_ResolveExplicitWorkbenchQueryNode(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("AGY_DATA_DIR", filepath.Join(tmp, ".agy"))
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(tmp, ".multigravity"))

	cases := []struct {
		name         string
		rawURL       string
		wantNode     string
		wantConflict bool
	}{
		{name: "empty", rawURL: "http://local-gw/chatgpt?thread=T", wantNode: "", wantConflict: false},
		{name: "single_node", rawURL: "http://local-gw/chatgpt?thread=T&node=B", wantNode: "B", wantConflict: false},
		{name: "single_mgy_node", rawURL: "http://local-gw/chatgpt?thread=T&mgy_node=B", wantNode: "B", wantConflict: false},
		{name: "duplicate_same_node", rawURL: "http://local-gw/chatgpt?thread=T&node=B&mgy_node=B", wantNode: "B", wantConflict: false},
		{name: "conflict_two_nodes", rawURL: "http://local-gw/chatgpt?thread=T&node=A&node=B", wantNode: "", wantConflict: true},
		{name: "conflict_node_and_mgy_node", rawURL: "http://local-gw/chatgpt?thread=T&node=A&mgy_node=B", wantNode: "", wantConflict: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.rawURL)
			if err != nil {
				t.Fatalf("url.Parse(%q): %v", tc.rawURL, err)
			}
			gotNode, gotConflict := resolveExplicitWorkbenchQueryNode(u)
			if gotNode != tc.wantNode || gotConflict != tc.wantConflict {
				t.Fatalf("resolveExplicitWorkbenchQueryNode(%q) = (%q, %v), want (%q, %v)",
					tc.rawURL, gotNode, gotConflict, tc.wantNode, tc.wantConflict)
			}
		})
	}

	// Verify router rejects conflicting node query params on /chatgpt with 400 Bad Request
	store, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()
	pm := auth.NewPairingManager()
	ah := auth.NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer ah.Close()

	insp := noopInspector{}
	p := proxy.NewProxy(insp)
	defer p.Shutdown()

	router := buildRouterWithOptions(
		store,
		ah,
		p,
		insp,
		time.Now(),
		http.NotFoundHandler(),
		auth.AuthPolicy{ListenLoopback: true, TrustLAN: true},
		routerOptions{
			EngineConfigFn: func() auth.EngineRuntimeConfig {
				return auth.EngineRuntimeConfig{
					AntigravityEnabled:     true,
					ChatGPTEnabled:         true,
					DefaultEngine:          auth.EngineChatGPT,
					EffectiveDefaultEngine: auth.EngineChatGPT,
				}
			},
		},
	)

	for _, badPath := range []string{
		"/chatgpt?thread=T&gw=G&node=A&node=B",
		"/chatgpt?thread=T&gw=G&node=A&mgy_node=B",
	} {
		req := httptest.NewRequest(http.MethodGet, badPath, nil)
		req.RemoteAddr = "127.0.0.1:54321"
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s status = %d, want 400 Bad Request", badPath, rec.Code)
		}
	}
}
