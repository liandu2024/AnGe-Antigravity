package hub

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

func TestHubMultiNodeProjectAndFilterIsolation(t *testing.T) {
	tmpDir := t.TempDir()
	projNodeA := filepath.Join(tmpDir, "work", "projA")
	projNodeB := filepath.Join(tmpDir, "work", "projB")
	_ = os.MkdirAll(projNodeA, 0o755)
	_ = os.MkdirAll(projNodeB, 0o755)

	users, err := auth.NewUsersStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	adminUser, err := users.InitAdmin("AdminPass123!", "AdminPass123!")
	if err != nil {
		t.Fatal(err)
	}
	alice, err := users.CreateUser(auth.CreateUserInput{
		Username: "alice",
		Password: "AlicePass123!",
		Permissions: auth.UserPermissions{
			Platforms:   auth.PlatformPermissions{Antigravity: true, ChatGPT: true},
			ProjectMode: auth.ProjectModeSelected,
			ProjectKeys: []string{auth.CanonicalLocalProjectKey("node-a", projNodeA)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewSessionStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	h, err := NewHub(Options{DataDir: tmpDir})
	if err != nil {
		t.Fatal(err)
	}
	h.SetAuthStores(users, sessions)

	prAlice := auth.NewPrincipalFromUser(*alice, "sess_alice")
	if !canPrincipalAccessHubProjectItem(prAlice, "node-a", proxy.ProjectItem{ID: "p1", Path: projNodeA}) {
		t.Fatal("alice should access projA on node-a")
	}
	if canPrincipalAccessHubProjectItem(prAlice, "node-b", proxy.ProjectItem{ID: "p1", Path: projNodeA}) {
		t.Fatal("alice must not access same path on unauthorized node-b")
	}
	if canPrincipalAccessHubProjectItem(prAlice, "node-a", proxy.ProjectItem{ID: "p2", Path: projNodeB}) {
		t.Fatal("alice must not access projB on node-a")
	}

	// Non-admin cannot pass isLocalAdminCaller even on 127.0.0.1!
	reqAliceLoopback := httptest.NewRequest(http.MethodPost, "/gateway/hub/nodes", nil)
	reqAliceLoopback.RemoteAddr = "127.0.0.1:54321"
	reqAliceLoopback = reqAliceLoopback.WithContext(auth.WithPrincipal(reqAliceLoopback.Context(), prAlice))
	if isLocalAdminCaller(reqAliceLoopback) {
		t.Fatal("non-admin must never pass isLocalAdminCaller even from 127.0.0.1")
	}

	prAdmin := auth.NewPrincipalFromUser(*adminUser, "sess_admin")
	reqAdminRemote := httptest.NewRequest(http.MethodPost, "/gateway/hub/nodes", nil)
	reqAdminRemote.RemoteAddr = "203.0.113.10:12345"
	reqAdminRemote = reqAdminRemote.WithContext(auth.WithPrincipal(reqAdminRemote.Context(), prAdmin))
	if !isLocalAdminCaller(reqAdminRemote) {
		t.Fatal("authenticated web admin should pass isLocalAdminCaller")
	}

	// Per-user Hub filter isolation.
	h.setActiveFilterForRequest(reqAdminRemote, LocalNodeID)
	h.setActiveFilterForRequest(reqAliceLoopback, "node-a")
	if got := h.activeFilterForRequest(reqAdminRemote); got != LocalNodeID {
		t.Fatalf("expected admin filter %q, got %q", LocalNodeID, got)
	}
	if got := h.activeFilterForRequest(reqAliceLoopback); got != "node-a" {
		t.Fatalf("expected alice filter node-a, got %q", got)
	}
}
