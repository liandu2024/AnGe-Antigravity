package codex

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/auth"
)

func setupCodexPolicyTest(t *testing.T) (*Handler, *Service, *auth.UsersStore, *auth.UserRecord, *auth.UserRecord) {
	t.Helper()
	tmpDir := t.TempDir()
	codexHome := filepath.Join(tmpDir, "codex_home")
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatal(err)
	}
	projAllowed := filepath.Join(tmpDir, "roots", "proj-allowed")
	projDenied := filepath.Join(tmpDir, "roots", "proj-denied")
	if err := os.MkdirAll(projAllowed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDenied, 0o755); err != nil {
		t.Fatal(err)
	}

	users, err := auth.NewUsersStore(tmpDir)
	if err != nil {
		t.Fatalf("NewUsersStore: %v", err)
	}
	adminUser, err := users.InitAdmin("AdminPass123!", "AdminPass123!")
	if err != nil {
		t.Fatalf("InitAdmin: %v", err)
	}
	if _, err := users.SetAllowedProjectRoots([]string{filepath.Join(tmpDir, "roots")}); err != nil {
		t.Fatalf("SetAllowedProjectRoots: %v", err)
	}
	bob, err := users.CreateUser(auth.CreateUserInput{
		Username: "bob",
		Password: "BobPassword123!",
		Permissions: auth.UserPermissions{
			Platforms: auth.PlatformPermissions{
				Antigravity: false,
				ChatGPT:     true,
			},
			ProjectMode:              auth.ProjectModeSelected,
			ProjectKeys:              []string{auth.CanonicalLocalProjectKey(auth.LocalNodeID, projAllowed)},
			CanCreateProject:         true,
			AntigravityMaxPermission: auth.AGPermStrict,
			CodexMaxSandbox:          auth.CodexSandboxReadOnly,
		},
	})
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	sessions, err := auth.NewSessionStore(tmpDir)
	if err != nil {
		t.Fatalf("NewSessionStore: %v", err)
	}

	svc := NewService(ServiceConfig{
		DataDir:   tmpDir,
		CodexHome: codexHome,
	})
	svc.enabled = true
	svc.SetAuthStores(users, sessions)
	h := NewHandler(svc)
	return h, svc, users, adminUser, bob
}

func withCodexUser(r *http.Request, u *auth.UserRecord) *http.Request {
	pr := auth.NewPrincipalFromUser(*u, "sess_"+u.ID)
	return r.WithContext(auth.WithPrincipal(r.Context(), pr))
}

func TestCodexPolicyGateAdminRoutesAndStatus(t *testing.T) {
	h, _, users, _, bob := setupCodexPolicyTest(t)

	// 1. Admin-only routes blocked for regular ChatGPT user.
	adminReqs := []*http.Request{
		httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover", nil),
		httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", bytes.NewBufferString(`{}`)),
		httptest.NewRequest(http.MethodGet, "/gateway/codex/plugins", nil),
		httptest.NewRequest(http.MethodGet, "/gateway/codex/automations", nil),
		httptest.NewRequest(http.MethodPost, "/gateway/codex/projects/delete", bytes.NewBufferString(`{}`)),
	}
	for _, r := range adminReqs {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, withCodexUser(r, bob))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403, got %d body=%s", r.Method, r.URL.Path, rec.Code, rec.Body.String())
		}
	}

	// 2. Status returns userMaxSandbox = read-only, isAdmin = false.
	stRec := httptest.NewRecorder()
	h.ServeHTTP(stRec, withCodexUser(httptest.NewRequest(http.MethodGet, "/gateway/codex/status", nil), bob))
	if stRec.Code != http.StatusOK {
		t.Fatalf("status expected 200, got %d %s", stRec.Code, stRec.Body.String())
	}
	var st StatusSnapshot
	if err := json.Unmarshal(stRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if st.UserMaxSandbox != auth.CodexSandboxReadOnly || st.IsAdmin == nil || *st.IsAdmin {
		t.Fatalf("unexpected status RBAC fields: %+v", st)
	}

	// 3. Antigravity-only user blocked from all Codex routes.
	agOnly, err := users.CreateUser(auth.CreateUserInput{
		Username: "agonly",
		Password: "AgPassword123!",
		Permissions: auth.UserPermissions{
			Platforms:   auth.PlatformPermissions{Antigravity: true, ChatGPT: false},
			ProjectMode: auth.ProjectModeAll,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	agRec := httptest.NewRecorder()
	h.ServeHTTP(agRec, withCodexUser(httptest.NewRequest(http.MethodGet, "/gateway/codex/status", nil), agOnly))
	if agRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for antigravity-only user on codex status, got %d", agRec.Code)
	}
}

func TestCodexSandboxCeilingAndThreadACL(t *testing.T) {
	h, _, _, _, bob := setupCodexPolicyTest(t)
	prBob := auth.NewPrincipalFromUser(*bob, "sess_bob")

	// 1. Omitted sandbox clamps down to read-only for read-only user.
	sb, ap, code, _, _ := clampAndValidateSandbox(prBob, "", "")
	if code != 0 || sb != auth.CodexSandboxReadOnly || ap != "on-request" {
		t.Fatalf("expected default clamped to read-only/on-request, got sb=%q ap=%q code=%d", sb, ap, code)
	}

	// 2. Requesting workspace-write or danger-full-access or approvalPolicy=never rejected with 403.
	if _, _, code, _, _ := clampAndValidateSandbox(prBob, "workspace-write", ""); code != http.StatusForbidden {
		t.Fatalf("expected 403 for workspace-write above read-only ceiling, got %d", code)
	}
	if _, _, code, _, _ := clampAndValidateSandbox(prBob, "read-only", "never"); code != http.StatusForbidden {
		t.Fatalf("expected 403 for approvalPolicy=never below full-access ceiling, got %d", code)
	}

	// 3. Thread list filtering hides denied project and projectless threads.
	tmpRoots := filepath.Dir(bob.Permissions.ProjectKeys[0])
	_ = tmpRoots
	threads := []ThreadDetail{
		{ID: "t1", Cwd: stringsTrimPrefixLocal(bob.Permissions.ProjectKeys[0])},
		{ID: "t2", Cwd: "/tmp/some-other-project"},
		{ID: "t3", Projectless: true},
	}
	filtered := h.filterThreadList(prBob, threads)
	if len(filtered) != 1 || filtered[0].ID != "t1" {
		t.Fatalf("expected only t1 visible to bob, got %+v", filtered)
	}
}

func stringsTrimPrefixLocal(key string) string {
	const pref = "node:local|root:"
	if len(key) > len(pref) && key[:len(pref)] == pref {
		return key[len(pref):]
	}
	return key
}

func TestCodexPerUserTaskReadsIsolation(t *testing.T) {
	h, _, _, adminUser, bob := setupCodexPolicyTest(t)

	// Admin writes a read entry.
	putAdmin := httptest.NewRequest(http.MethodPut, "/gateway/codex/task-reads", bytes.NewBufferString(`{"threadKey":"t-admin","clickedAt":1000,"completedMs":900}`))
	recA := httptest.NewRecorder()
	h.ServeHTTP(recA, withCodexUser(putAdmin, adminUser))
	if recA.Code != http.StatusOK {
		t.Fatalf("admin PUT task-reads failed: %d %s", recA.Code, recA.Body.String())
	}

	// Bob writes a different read entry.
	putBob := httptest.NewRequest(http.MethodPut, "/gateway/codex/task-reads", bytes.NewBufferString(`{"threadKey":"t-bob","clickedAt":2000,"completedMs":1900}`))
	recB := httptest.NewRecorder()
	h.ServeHTTP(recB, withCodexUser(putBob, bob))
	if recB.Code != http.StatusOK {
		t.Fatalf("bob PUT task-reads failed: %d %s", recB.Code, recB.Body.String())
	}

	// Bob should NOT see admin's task-reads.
	getBob := httptest.NewRecorder()
	h.ServeHTTP(getBob, withCodexUser(httptest.NewRequest(http.MethodGet, "/gateway/codex/task-reads", nil), bob))
	var bobSnap TaskReadsSnapshot
	if err := json.Unmarshal(getBob.Body.Bytes(), &bobSnap); err != nil {
		t.Fatal(err)
	}
	if _, leaked := bobSnap.Reads["t-admin"]; leaked {
		t.Fatalf("bob saw admin's task-reads: %+v", bobSnap.Reads)
	}
	if _, ok := bobSnap.Reads["t-bob"]; !ok {
		t.Fatalf("bob missing own task-read: %+v", bobSnap.Reads)
	}
}
