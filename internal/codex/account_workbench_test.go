package codex

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestSelectedProjectPathAssignments(t *testing.T) {
	h, svc, _, _, bob := setupCodexPolicyTest(t)
	allowed := stringsTrimPrefixLocal(bob.Permissions.ProjectKeys[0])
	raw := fmt.Sprintf(`{"local-projects":{"uuid-a":{"rootPaths":[%q]},"uuid-b":{"rootPaths":["/other"]}},"thread-project-assignments":{"alpha":{"projectId":"uuid-a"},"beta":{"projectId":"uuid-b"}}}`, allowed)
	if err := os.WriteFile(filepath.Join(svc.codexHome(), ".codex-global-state.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	pr := auth.NewPrincipalFromUser(*bob, "test")
	snap := h.filterProjectsSnapshot(pr, svc.ListNativeProjects(t.Context()))
	if len(snap.Projects) != 1 || len(snap.ThreadProjectMap) != 1 || snap.ThreadProjectMap["alpha"] != allowed {
		t.Fatalf("missing path assignment: %+v", snap)
	}
	id, path, _, ok := svc.ResolveThreadProjectInfo(t.Context(), "cx_alpha")
	if !ok || id != "uuid-a" || path != allowed {
		t.Fatalf("wrong project %q %q %v", id, path, ok)
	}
}

func TestSelectedAlertUsesThreadHeaderAndNativeRoots(t *testing.T) {
	svc := review23PipeService(t, func(e rpcEnvelope) string {
		var params struct {
			ThreadID     string
			IncludeTurns bool
		}
		if e.Method != "thread/read" || json.Unmarshal(e.Params, &params) != nil || params.IncludeTurns {
			t.Errorf("unexpected alert lookup: %s %s", e.Method, e.Params)
		}
		return `"result":{"thread":{"id":"t1","cwd":"/secondary"}}`
	})
	svc.cfg.CodexHome = t.TempDir()
	raw := `{"local-projects":{"uuid-a":{"rootPaths":["/repo","/secondary"]}}}`
	if err := os.WriteFile(filepath.Join(svc.codexHome(), ".codex-global-state.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	id, path, roots, ok := svc.ResolveThreadProjectInfo(t.Context(), "cx_t1")
	if !ok || id != "uuid-a" || path != "/repo" || len(roots) != 2 {
		t.Fatalf("wrong project %q %q %v %v", id, path, roots, ok)
	}
	if _, _, _, ok := svc.ResolveThreadProjectInfo(t.Context(), "cx_unknown"); ok {
		t.Fatal("mismatched thread cannot confirm assignment")
	}
}

func TestCodexOnlyMemberCreatesFirstNativeProject(t *testing.T) {
	h, svc, users, _, bob := setupCodexPolicyTest(t)
	if svc.ListNativeProjects(t.Context()).HasNativeProjects {
		t.Fatal("expected new native store")
	}
	dir := filepath.Join(users.AllowedProjectRoots()[0], "first")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	create := func() NativeProjectMutationResult {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, withCodexUser(httptest.NewRequest(http.MethodPost, "/gateway/codex/projects/create", strings.NewReader(fmt.Sprintf(`{"path":%q}`, dir))), bob))
		var got NativeProjectMutationResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Project == nil || got.Snapshot == nil || len(got.Snapshot.Projects) != 1 || got.Snapshot.Projects[0].Path != dir {
			t.Fatalf("create returned %d %s", rec.Code, rec.Body)
		}
		return got
	}
	create()
	if _, err := svc.CreateNativeProject(t.Context(), "other", []string{t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if !create().AlreadyExists {
		t.Fatal("existing project must be reusable")
	}
}

func TestSelectedThreadListFillsPageAndRetainsCursor(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	var calls atomic.Int32
	svc := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method != "thread/list" {
			return `"result":{}`
		}
		calls.Add(1)
		var q struct {
			Limit  int
			Cursor string
		}
		if err := json.Unmarshal(e.Params, &q); err != nil {
			t.Error(err)
		}
		switch q.Cursor {
		case "":
			return `"result":{"data":[{"id":"hidden","cwd":"/other"}],"nextCursor":"page2"}`
		case "page2":
			return `"result":{"data":[{"id":"t1","cwd":"/repo"}],"nextCursor":"page3"}`
		case "page3":
			if q.Limit != 1 {
				t.Errorf("requested %d more for one remaining slot", q.Limit)
			}
			return `"result":{"data":[{"id":"t2","cwd":"/repo"}],"nextCursor":"page4"}`
		case "page4":
			return `"result":{"data":[{"id":"t3","cwd":"/repo"}],"nextCursor":"page4"}`
		}
		return `"result":{"data":[]}`
	})
	svc.cfg.CodexHome = t.TempDir()
	h := NewHandler(svc)
	member := &auth.UserRecord{ID: "member", Role: auth.RoleUser, Permissions: auth.UserPermissions{Platforms: auth.PlatformPermissions{ChatGPT: true}, ProjectMode: auth.ProjectModeSelected, ProjectKeys: []string{auth.CanonicalLocalProjectKey("local", "/repo")}}}
	page := func(cursor string) ([]ThreadDetail, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, withCodexUser(httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=2&cursor="+cursor, nil), member))
		var got struct {
			Threads    []ThreadDetail
			NextCursor string
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("threads returned %d %s", rec.Code, rec.Body)
		}
		return got.Threads, got.NextCursor
	}
	rows, next := page("")
	if len(rows) != 2 || rows[0].ID != "t1" || rows[1].ID != "t2" || next != "page4" || calls.Load() != 3 {
		t.Fatalf("unexpected page: %+v cursor=%s calls=%d", rows, next, calls.Load())
	}
	if !h.canPrincipalAccessThread(t.Context(), auth.NewPrincipalFromUser(*member, "sess"), "t2") {
		t.Fatal("newly listed item cannot be opened")
	}
	rows, next = page(next)
	if len(rows) != 1 || rows[0].ID != "t3" || next != "" {
		t.Fatalf("unexpected final page: %+v cursor=%s", rows, next)
	}
}

func TestSelectedThreadListStopsAtPageBudget(t *testing.T) {
	var calls atomic.Int32
	svc := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method != "thread/list" {
			return `"result":{}`
		}
		return `"result":{"data":[{"id":"hidden","cwd":"/other"}],"nextCursor":"` + strconv.Itoa(int(calls.Add(1))) + `"}`
	})
	svc.cfg.CodexHome = t.TempDir()
	pr := auth.NewPrincipalFromUser(auth.UserRecord{ID: "member", Role: auth.RoleUser, Permissions: auth.UserPermissions{ProjectMode: auth.ProjectModeSelected, ProjectKeys: []string{auth.CanonicalLocalProjectKey("local", "/repo")}}}, "session")
	rows, next, err := NewHandler(svc).listVisibleThreads(t.Context(), pr, 50, "", false)
	if err != nil || len(rows) != 0 || calls.Load() != 8 || next != "8" {
		t.Fatalf("rows=%d next=%s calls=%d err=%v", len(rows), next, calls.Load(), err)
	}
}

func TestSelectedMemberColdStartThreadDetailFallbackAndSubdir(t *testing.T) {
	home := t.TempDir()
	allowedRoot := filepath.Join(home, "Target")
	allowedSub := filepath.Join(allowedRoot, "mobile")
	deniedRoot := filepath.Join(home, "Other")
	for _, d := range []string{allowedSub, deniedRoot} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	svc := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method != "thread/read" {
			return `"result":{}`
		}
		var params struct {
			ThreadID     string `json:"threadId"`
			IncludeTurns bool   `json:"includeTurns"`
		}
		_ = json.Unmarshal(e.Params, &params)
		switch params.ThreadID {
		case "thr-target-root":
			return fmt.Sprintf(`"result":{"thread":{"id":"thr-target-root","cwd":%q,"name":"Target Task","turns":[]}}`, allowedRoot)
		case "thr-target-sub":
			return fmt.Sprintf(`"result":{"thread":{"id":"thr-target-sub","cwd":%q,"name":"Target Sub","turns":[]}}`, allowedSub)
		case "thr-other":
			return fmt.Sprintf(`"result":{"thread":{"id":"thr-other","cwd":%q,"name":"Other Task","turns":[]}}`, deniedRoot)
		default:
			return `"error":{"code":-32000,"message":"thread not found"}`
		}
	})
	svc.cfg.CodexHome = t.TempDir()
	rawState := fmt.Sprintf(`{"local-projects":{"uuid-target":{"id":"uuid-target","name":"Target","rootPaths":[%q]},"uuid-other":{"id":"uuid-other","name":"Other","rootPaths":[%q]}}}`, allowedRoot, deniedRoot)
	if err := os.WriteFile(filepath.Join(svc.codexHome(), ".codex-global-state.json"), []byte(rawState), 0o600); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(svc)
	member := &auth.UserRecord{
		ID:       "usr_member_cold",
		Username: "member",
		Role:     auth.RoleUser,
		Enabled:  true,
		Permissions: auth.UserPermissions{
			Platforms:   auth.PlatformPermissions{ChatGPT: true},
			ProjectMode: auth.ProjectModeSelected,
			ProjectKeys: []string{auth.CanonicalLocalProjectKey(auth.LocalNodeID, allowedRoot)},
		},
	}

	// Cold start: threadsCacheData and threadCwds are BOTH empty, and threads are NOT in thread-project-assignments.
	for _, tid := range []string{"thr-target-root", "thr-target-sub"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, withCodexUser(httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/"+tid, nil), member))
		if rec.Code != http.StatusOK {
			t.Fatalf("cold-start GET /gateway/codex/threads/%s expected 200, got %d: %s", tid, rec.Code, rec.Body.String())
		}
	}

	// Unauthorized thread must still fail closed with 403 project_forbidden.
	recDeny := httptest.NewRecorder()
	h.ServeHTTP(recDeny, withCodexUser(httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/thr-other", nil), member))
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("cold-start GET unauthorized thread expected 403, got %d: %s", recDeny.Code, recDeny.Body.String())
	}
}
