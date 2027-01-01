package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

func workbenchMember(id string, nodes ...string) *auth.Principal {
	var keys []string
	for _, node := range nodes {
		keys = append(keys, auth.CanonicalLocalProjectKey(node, "/repo"))
	}
	return auth.NewPrincipalFromUser(auth.UserRecord{ID: id, Role: auth.RoleUser, Permissions: auth.UserPermissions{
		Platforms: auth.PlatformPermissions{Antigravity: true, ChatGPT: true}, ProjectMode: auth.ProjectModeSelected, ProjectKeys: keys,
	}}, "session-"+id)
}

func workbenchRequest(t *testing.T, handler http.Handler, pr *auth.Principal, path, body string) []byte {
	t.Helper()
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r = r.WithContext(auth.WithPrincipal(r.Context(), pr))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%s returned HTTP %d: %s", path, w.Code, w.Body)
	}
	return w.Body.Bytes()
}

func TestHubMemberFilterListsStatusAndPersistence(t *testing.T) {
	h, tr, node := buildReview23R3Hub(t, false)
	const projects = `{"hasNativeProjects":true,"projects":[{"id":"uuid-1","path":"/repo"},{"id":"uuid-2","path":"/other"}],"threadProjectMap":{"t1":"/repo","t2":"/other"}}`
	serve := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/codex/projects":
			_, _ = io.WriteString(w, projects)
		case "/gateway/projects":
			_, _ = io.WriteString(w, `[{"id":"uuid-1","name":"project","path":"/repo"}]`)
		case "/gateway/codex/threads":
			_, _ = io.WriteString(w, `{"threads":[{"id":"t1","cwd":"/repo"}]}`)
		case "/gateway/status":
			_, _ = io.WriteString(w, statusBothEngines)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	tr.register(review23R3HostB, serve)
	router := h.WrapHandler(serve)
	alice, bob := workbenchMember("alice", LocalNodeID, node.ID), workbenchMember("bob", LocalNodeID, node.ID)
	h.Store().SetActiveFilter(LocalNodeID)
	for _, tc := range []struct {
		pr   *auth.Principal
		node string
	}{{alice, node.ID}, {bob, LocalNodeID}} {
		workbenchRequest(t, router, tc.pr, "/gateway/hub/filter", fmt.Sprintf(`{"node_id":%q}`, tc.node))
	}
	for _, tc := range []struct {
		pr   *auth.Principal
		node string
	}{{alice, node.ID}, {bob, LocalNodeID}} {
		var snap codexProjectsSnapshot
		data := workbenchRequest(t, router, tc.pr, "/gateway/codex/projects", "")
		if json.Unmarshal(data, &snap) != nil || len(snap.Projects) != 1 || snap.Projects[0]["nodeId"] != tc.node || len(snap.ByNode) != 1 || snap.ByNode[tc.node].ThreadProjectMap["t1"] != "/repo" || len(snap.ByNode[tc.node].ThreadProjectMap) != 1 {
			t.Fatalf("unexpected projects for %s: %s", tc.pr.UserID, data)
		}
		for _, path := range []string{"/gateway/projects", "/gateway/codex/threads"} {
			data = workbenchRequest(t, router, tc.pr, path, "")
			if strings.Count(string(data), `"nodeId":`) != 1 || !strings.Contains(string(data), fmt.Sprintf(`"nodeId":%q`, tc.node)) {
				t.Fatalf("unexpected %s for %s: %s", path, tc.pr.UserID, data)
			}
		}
		var status HubStatusResponse
		data = workbenchRequest(t, router, tc.pr, "/gateway/hub/status", "")
		if json.Unmarshal(data, &status) != nil || status.ActiveFilter != tc.node {
			t.Fatalf("wrong status for %s: %s", tc.pr.UserID, data)
		}
		data = workbenchRequest(t, router, tc.pr, "/gateway/status?summary=1", "")
		var health proxy.GatewayStatus
		if json.Unmarshal(data, &health) != nil || health.Engines == nil || health.Engines.ChatGPT.RunningCount != 2 || health.Engines.Antigravity.PendingApprovals != 1 {
			t.Fatalf("unexpected engine totals for %s: %s", tc.pr.UserID, data)
		}
	}
	reopened, err := NewStore(filepath.Dir(h.store.path), "")
	if err != nil || reopened.userFilter(alice.UserID) != node.ID || reopened.userFilter(bob.UserID) != LocalNodeID {
		t.Fatalf("filters not persisted: %v", err)
	}
	if !reopened.RemoveNode(node.ID) || reopened.userFilter(alice.UserID) != "" || reopened.userFilter(bob.UserID) != LocalNodeID {
		t.Fatal("removing a node should clear only its selection")
	}
}

func TestHubSelectedPaginationKeepsMergeRemainder(t *testing.T) {
	h, tr, node := buildReview23R3Hub(t, false)
	pr := workbenchMember("member", LocalNodeID, node.ID)
	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"threads":[{"id":"local1","cwd":"/repo","updatedAt":40},{"id":"local2","cwd":"/repo","updatedAt":10}]}`)
	})
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = io.WriteString(w, `{"threads":[{"id":"hidden","cwd":"/other"}],"nextCursor":"later"}`)
		case "later":
			_, _ = io.WriteString(w, `{"threads":[{"id":"remote1","cwd":"/repo","updatedAt":30},{"id":"remote2","cwd":"/repo","updatedAt":20}]}`)
		default:
			t.Errorf("wrong remote cursor %q", r.URL.RawQuery)
		}
	}))
	router := h.WrapHandler(local)
	get := func(path string, want1, want2 string) string {
		t.Helper()
		data := workbenchRequest(t, router, pr, path, "")
		var page struct {
			Threads    []struct{ ID string }
			NextCursor string
		}
		if json.Unmarshal(data, &page) != nil || len(page.Threads) != 2 || page.Threads[0].ID != want1 || page.Threads[1].ID != want2 {
			t.Fatalf("expected %s/%s, got %s", want1, want2, data)
		}
		return page.NextCursor
	}
	const list = "/gateway/codex/threads?limit=2"
	cursor := get(list, "local1", "remote1")
	if cursor == "" {
		t.Fatal("missing continuation")
	}
	if next := get(list+"&cursor="+url.QueryEscape(cursor), "remote2", "local2"); next != "" {
		t.Fatalf("unexpected next cursor %q", next)
	}
	get(list+"&node="+node.ID, "remote1", "remote2")
}

func TestHubSelectedAlertsRequireConfirmedNodeAndProject(t *testing.T) {
	h, tr, node := buildReview23R3Hub(t, false)
	var lookups atomic.Int32
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lookups.Add(1)
		switch r.URL.Path {
		case "/gateway/codex/projects":
			_, _ = io.WriteString(w, `{"hasNativeProjects":true,"projects":[{"id":"uuid-1","path":"/repo","rootPaths":["/repo","/checkout"]}],"threadProjectMap":{"task":"/repo"},"projectlessThreadIds":["unassigned"]}`)
		case "/gateway/codex/threads/secondary":
			_, _ = io.WriteString(w, `{"thread":{"id":"secondary","cwd":"/checkout"}}`)
		case "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			_, _ = io.WriteString(w, `{"trajectorySummaries":{"ag":{"trajectoryMetadata":{"projectId":"different","workspaceUris":["file:///repo"]}}}}`)
		default:
			http.Error(w, "missing", 404)
		}
	}))
	h.SetProjectResolver(func(id, node string) (string, string, string, []string, bool) {
		if node != LocalNodeID {
			t.Errorf("remote task sent to local resolver")
		}
		return auth.EngineChatGPT, "uuid-1", "/repo", nil, id == "cx_task"
	})
	remotePr, localPr := workbenchMember("remote", node.ID), workbenchMember("local", LocalNodeID)
	sub, unsub := h.events.subscribe()
	defer unsub()
	check := func(nid, id string, local, remote bool) {
		t.Helper()
		h.broadcastAlertPayload(hubAlertPayload{Kind: "done", SourceNodeID: nid, CascadeID: id})
		al := <-sub.alerts
		if canReceiveHubAlert(localPr, al) != local || canReceiveHubAlert(remotePr, al) != remote {
			t.Errorf("bad delivery of %s on %s", id, nid)
		}
	}
	check(LocalNodeID, "cx_task", true, false)
	check(node.ID, "cx_task", false, true)
	check(node.ID, "ag", false, true)
	if lookups.Load() != 2 {
		t.Fatalf("expected one lookup per remote event, got %d", lookups.Load())
	}
	check(node.ID, "cx_secondary", false, true)
	check(node.ID, "cx_unassigned", false, false)
	check(node.ID, "unknown", false, false)
	check("missing-node", "cx_task", false, false)
}
