package hub

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/proxy"
)

func TestN02_MultiOwnerCodexAmbiguityProjectsNodeIDAndStrictFSDirs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-n02",
		HubName:          "NodeA-Local",
		Headless:         false,
		DataDir:          t.TempDir(),
		Secret:           "n02-secret",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	tr := newC16InMemTransport()
	h.probeClient.Transport = tr
	h.listClient.Transport = tr
	h.rpcClient.Transport = tr
	h.streamClient.Transport = tr

	var (
		localFSDirsCalls     atomic.Int32
		localFSMkdirCalls    atomic.Int32
		localCodexStartCalls atomic.Int32
		localCodexSameWrites atomic.Int32
		localCodexSameReads  atomic.Int32
		localCodexColdWrites atomic.Int32
		localCodexApprCalls  atomic.Int32
		localTakeoverCalls   atomic.Int32

		nodeBFSDirsCalls     atomic.Int32
		nodeBFSMkdirCalls    atomic.Int32
		nodeBCodexStartCalls atomic.Int32
		nodeBCodexSameWrites atomic.Int32
		nodeBCodexSameReads  atomic.Int32
		nodeBCodexColdWrites atomic.Int32
		nodeBCodexApprCalls  atomic.Int32
		nodeBTakeoverCalls   atomic.Int32

		fsQueryMu       sync.Mutex
		lastNodeBFSPath string
		lastNodeBFSQ    string
		nodeBFSUnimpl   atomic.Bool
	)

	const sharedApprovalKey = "same_turn_1_item_1"

	// Node A (Local)
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "NodeA-Local"})
	})
	localMux.HandleFunc("/gateway/projects", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, []proxy.ProjectItem{
			{ID: "proj-shared", Name: "repo", URI: "file:///repo", Path: "/repo", IsWorkspace: true},
		})
	})
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/ReadProjects", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"projects": []map[string]any{
				{"projectId": "proj-shared", "name": "repo", "workspaceUris": []string{"file:///repo"}},
			},
		})
	})
	localMux.HandleFunc("/gateway/fs/dirs", func(w http.ResponseWriter, _ *http.Request) {
		localFSDirsCalls.Add(1)
		writeJSON(w, http.StatusOK, proxy.LocalDirsResponse{
			OK:          true,
			CurrentPath: "/Users/node-a/Projects",
			Entries:     []proxy.LocalDirEntry{{Name: "from-node-a", Path: "/Users/node-a/Projects/from-node-a"}},
		})
	})
	localMux.HandleFunc("/gateway/fs/mkdir", func(w http.ResponseWriter, _ *http.Request) {
		localFSMkdirCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": "/Users/node-a/Projects/new"})
	})
	localMux.HandleFunc("/gateway/codex/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "healthy": true, "connected": true, "state": "ready"})
	})
	localMux.HandleFunc("/gateway/codex/takeover", func(w http.ResponseWriter, _ *http.Request) {
		localTakeoverCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "host": "local"})
	})
	localMux.HandleFunc("/gateway/codex/threads", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			localCodexStartCalls.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "thread": map[string]any{"id": "new_a", "cwd": "/repo"}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"threads": []map[string]any{
				{
					"id":                 "same",
					"cascadeId":          "cx_same",
					"name":               "Node A Same Thread",
					"cwd":                "/repo",
					"updatedAt":          1700000100,
					"hasPendingApproval": true,
				},
			},
		})
	})
	localMux.HandleFunc("/gateway/codex/threads/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/gateway/codex/threads/")
		switch {
		case rest == "same" && r.Method == http.MethodGet:
			localCodexSameReads.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{
				"thread": map[string]any{
					"id":        "same",
					"cascadeId": "cx_same",
					"cwd":       "/repo",
					"pendingApprovals": []map[string]any{
						{"approvalKey": sharedApprovalKey, "threadId": "same", "turnId": "turn_1", "itemId": "item_1"},
					},
				},
			})
		case strings.HasPrefix(rest, "same/"):
			localCodexSameWrites.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "handledBy": "local"})
		case rest == "cold_same" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"thread": map[string]any{"id": "cold_same", "cascadeId": "cx_cold_same"}})
		case strings.HasPrefix(rest, "cold_same/"):
			localCodexColdWrites.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "handledBy": "local"})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "thread_not_found"})
		}
	})
	localMux.HandleFunc("/gateway/codex/approvals/", func(w http.ResponseWriter, _ *http.Request) {
		localCodexApprCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "handledBy": "local"})
	})

	// Node B (Remote)
	const hostB = "192.168.250.42:58900"
	baseURLB := (&url.URL{Scheme: "http", Host: hostB}).String()
	nodeBMux := http.NewServeMux()
	nodeBMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "NodeB-Studio"})
	})
	nodeBMux.HandleFunc("/gateway/projects", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, []proxy.ProjectItem{
			{ID: "proj-shared", Name: "repo", URI: "file:///repo", Path: "/repo", IsWorkspace: true},
		})
	})
	nodeBMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/ReadProjects", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"projects": []map[string]any{
				{"projectId": "proj-shared", "name": "repo", "workspaceUris": []string{"file:///repo"}},
			},
		})
	})
	nodeBMux.HandleFunc("/gateway/fs/dirs", func(w http.ResponseWriter, r *http.Request) {
		nodeBFSDirsCalls.Add(1)
		fsQueryMu.Lock()
		lastNodeBFSPath = r.URL.Path
		lastNodeBFSQ = r.URL.RawQuery
		fsQueryMu.Unlock()
		if nodeBFSUnimpl.Load() {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, proxy.LocalDirsResponse{
			OK:          true,
			CurrentPath: "/srv/node-b/work",
			Entries:     []proxy.LocalDirEntry{{Name: "only-on-node-b", Path: "/srv/node-b/work/only-on-node-b"}},
		})
	})
	nodeBMux.HandleFunc("/gateway/fs/mkdir", func(w http.ResponseWriter, _ *http.Request) {
		nodeBFSMkdirCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": "/srv/node-b/work/created"})
	})
	nodeBMux.HandleFunc("/gateway/codex/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "healthy": true, "connected": true, "state": "ready"})
	})
	nodeBMux.HandleFunc("/gateway/codex/takeover", func(w http.ResponseWriter, _ *http.Request) {
		nodeBTakeoverCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "host": "node-b"})
	})
	nodeBMux.HandleFunc("/gateway/codex/threads", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			nodeBCodexStartCalls.Add(1)
			raw, _ := io.ReadAll(r.Body)
			var reqMap map[string]any
			_ = json.Unmarshal(raw, &reqMap)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":     true,
				"thread": map[string]any{"id": "new_b", "cwd": reqMap["cwd"]},
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"threads": []map[string]any{
				{
					"id":                 "same",
					"cascadeId":          "cx_same",
					"name":               "Node B Same Thread",
					"cwd":                "/repo",
					"updatedAt":          1700000200,
					"hasPendingApproval": true,
				},
			},
		})
	})
	nodeBMux.HandleFunc("/gateway/codex/threads/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/gateway/codex/threads/")
		switch {
		case rest == "same" && r.Method == http.MethodGet:
			nodeBCodexSameReads.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{
				"thread": map[string]any{
					"id":        "same",
					"cascadeId": "cx_same",
					"cwd":       "/repo",
					"pendingApprovals": []map[string]any{
						{"approvalKey": sharedApprovalKey, "threadId": "same", "turnId": "turn_1", "itemId": "item_1"},
					},
				},
			})
		case strings.HasPrefix(rest, "same/"):
			nodeBCodexSameWrites.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "handledBy": "node-b"})
		case rest == "cold_same" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"thread": map[string]any{"id": "cold_same", "cascadeId": "cx_cold_same"}})
		case strings.HasPrefix(rest, "cold_same/"):
			nodeBCodexColdWrites.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "handledBy": "node-b"})
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "thread_not_found"})
		}
	})
	nodeBMux.HandleFunc("/gateway/codex/approvals/", func(w http.ResponseWriter, _ *http.Request) {
		nodeBCodexApprCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "handledBy": "node-b"})
	})

	tr.register(hostB, nodeBMux)
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-b",
		Name:           "NodeB-Studio",
		BaseURL:        baseURLB,
		Token:          "tok-b",
		EnabledEngines: []string{"antigravity", "chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode node-b: %v", err)
	}
	h.ProbeAllNodes(context.Background())

	wrapped := h.WrapHandler(localMux)

	t.Run("projects_and_read_projects_emit_explicit_nodeId_and_nodeName", func(t *testing.T) {
		recProj := httptest.NewRecorder()
		wrapped.ServeHTTP(recProj, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
		if recProj.Code != http.StatusOK {
			t.Fatalf("GET /gateway/projects = %d: %s", recProj.Code, recProj.Body.String())
		}
		var rawProjects []map[string]any
		if err := json.Unmarshal(recProj.Body.Bytes(), &rawProjects); err != nil || len(rawProjects) != 2 {
			t.Fatalf("expected 2 aggregated projects, err=%v got=%+v", err, rawProjects)
		}
		projByNode := make(map[string]map[string]any)
		for _, p := range rawProjects {
			nid, _ := p["nodeId"].(string)
			projByNode[nid] = p
		}
		if projByNode[LocalNodeID] == nil || projByNode[LocalNodeID]["nodeName"] != "NodeA-Local" {
			t.Fatalf("expected local project with explicit nodeId=local & nodeName=NodeA-Local, got %+v", rawProjects)
		}
		if projByNode["node-b"] == nil || projByNode["node-b"]["nodeName"] != "NodeB-Studio" {
			t.Fatalf("expected node-b project with explicit nodeId=node-b & nodeName=NodeB-Studio, got %+v", rawProjects)
		}
		if projByNode["node-b"]["id"] != EncodeNodeProjectID("node-b", "proj-shared") ||
			!strings.Contains(projByNode["node-b"]["uri"].(string), "mgy_node=node-b") {
			t.Fatalf("expected remote project to preserve EncodeNodeProjectID & AppendNodeHintToURI, got %+v", projByNode["node-b"])
		}

		recReadProj := httptest.NewRecorder()
		wrapped.ServeHTTP(recReadProj, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/ReadProjects", strings.NewReader(`{}`)))
		if recReadProj.Code != http.StatusOK {
			t.Fatalf("POST ReadProjects = %d: %s", recReadProj.Code, recReadProj.Body.String())
		}
		var readProjEnv struct {
			Projects []map[string]any `json:"projects"`
		}
		if err := json.Unmarshal(recReadProj.Body.Bytes(), &readProjEnv); err != nil || len(readProjEnv.Projects) != 2 {
			t.Fatalf("expected 2 ReadProjects entries, err=%v body=%s", err, recReadProj.Body.String())
		}
		readByNode := make(map[string]map[string]any)
		for _, p := range readProjEnv.Projects {
			nid, _ := p["nodeId"].(string)
			readByNode[nid] = p
		}
		if readByNode[LocalNodeID] == nil || readByNode["node-b"] == nil || readByNode["node-b"]["nodeName"] != "NodeB-Studio" {
			t.Fatalf("ReadProjects must include explicit nodeId & nodeName on all items, got %+v", readProjEnv.Projects)
		}
	})

	t.Run("fs_dirs_and_mkdir_strict_node_forwarding_and_unimplemented_no_fallback", func(t *testing.T) {
		// Force seed /repo on both nodes even if subtest 1 failed early
		h.indexWorkspace("/repo", LocalNodeID)
		h.indexWorkspace("/repo", "node-b")

		recDirsB := httptest.NewRecorder()
		wrapped.ServeHTTP(recDirsB, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?node=node-b&path=%2Fsrv%2Fnode-b%2Fwork", nil))
		if recDirsB.Code != http.StatusOK || localFSDirsCalls.Load() != 0 || nodeBFSDirsCalls.Load() != 1 {
			t.Fatalf("/gateway/fs/dirs?node=node-b failed: code=%d local=%d nodeB=%d body=%s",
				recDirsB.Code, localFSDirsCalls.Load(), nodeBFSDirsCalls.Load(), recDirsB.Body.String())
		}
		if !strings.Contains(recDirsB.Body.String(), "only-on-node-b") {
			t.Fatalf("expected Node B directory entries, got %s", recDirsB.Body.String())
		}
		fsQueryMu.Lock()
		if lastNodeBFSPath != "/gateway/fs/dirs" || strings.Contains(lastNodeBFSQ, "node=") || !strings.Contains(lastNodeBFSQ, "path=%2Fsrv%2Fnode-b%2Fwork") {
			t.Fatalf("expected node stripped and path preserved on forwarded /gateway/fs/dirs, path=%q query=%q", lastNodeBFSPath, lastNodeBFSQ)
		}
		fsQueryMu.Unlock()

		recMkdirB := httptest.NewRecorder()
		wrapped.ServeHTTP(recMkdirB, httptest.NewRequest(http.MethodPost, "/gateway/fs/mkdir?node=node-b", strings.NewReader(`{"parentPath":"/srv/node-b/work","name":"created"}`)))
		if recMkdirB.Code != http.StatusOK || localFSMkdirCalls.Load() != 0 || nodeBFSMkdirCalls.Load() != 1 {
			t.Fatalf("/gateway/fs/mkdir?node=node-b failed: code=%d local=%d nodeB=%d", recMkdirB.Code, localFSMkdirCalls.Load(), nodeBFSMkdirCalls.Load())
		}

		recDirsGhost := httptest.NewRecorder()
		wrapped.ServeHTTP(recDirsGhost, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?node=ghost", nil))
		if recDirsGhost.Code != http.StatusNotFound || localFSDirsCalls.Load() != 0 {
			t.Fatalf("/gateway/fs/dirs?node=ghost expected 404 & local=0, got code=%d local=%d", recDirsGhost.Code, localFSDirsCalls.Load())
		}

		nodeBFSUnimpl.Store(true)
		recDirsUnimpl := httptest.NewRecorder()
		wrapped.ServeHTTP(recDirsUnimpl, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?node=node-b", nil))
		nodeBFSUnimpl.Store(false)
		if (recDirsUnimpl.Code != http.StatusNotImplemented && recDirsUnimpl.Code != http.StatusNotFound) || localFSDirsCalls.Load() != 0 {
			t.Fatalf("/gateway/fs/dirs?node=node-b unimplemented expected 501/404 & local=0, got code=%d local=%d body=%s",
				recDirsUnimpl.Code, localFSDirsCalls.Load(), recDirsUnimpl.Body.String())
		}
		if !json.Valid(recDirsUnimpl.Body.Bytes()) || strings.Contains(recDirsUnimpl.Body.String(), "from-node-a") {
			t.Fatalf("expected structured JSON error without local dir leak, got %s", recDirsUnimpl.Body.String())
		}

		tr.setOffline(hostB, true)
		recDirsOffline := httptest.NewRecorder()
		wrapped.ServeHTTP(recDirsOffline, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?node=node-b", nil))
		tr.setOffline(hostB, false)
		if recDirsOffline.Code != http.StatusServiceUnavailable || localFSDirsCalls.Load() != 0 {
			t.Fatalf("/gateway/fs/dirs?node=node-b offline expected 503 & local=0, got code=%d local=%d", recDirsOffline.Code, localFSDirsCalls.Load())
		}
	})

	t.Run("cold_colliding_codex_thread_probe_rejects_409", func(t *testing.T) {
		recColdAmb := httptest.NewRecorder()
		wrapped.ServeHTTP(recColdAmb, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/cold_same/turns", strings.NewReader(`{"prompt":"ambiguous"}`)))
		if recColdAmb.Code != http.StatusConflict || localCodexColdWrites.Load() != 0 || nodeBCodexColdWrites.Load() != 0 {
			t.Fatalf("cold colliding thread expected 409 & A=0 B=0, got code=%d A=%d B=%d body=%s",
				recColdAmb.Code, localCodexColdWrites.Load(), nodeBCodexColdWrites.Load(), recColdAmb.Body.String())
		}
	})

	t.Run("multi_owner_codex_threads_and_approvals_reject_409_until_scoped_or_disambiguated", func(t *testing.T) {
		recThreads := httptest.NewRecorder()
		wrapped.ServeHTTP(recThreads, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=50", nil))
		if recThreads.Code != http.StatusOK {
			t.Fatalf("GET /gateway/codex/threads = %d: %s", recThreads.Code, recThreads.Body.String())
		}
		for _, nid := range []string{LocalNodeID, "node-b"} {
			r := httptest.NewRecorder()
			wrapped.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/same?node="+nid, nil))
			if r.Code != http.StatusOK {
				t.Fatalf("scoped GET /gateway/codex/threads/same?node=%s = %d: %s", nid, r.Code, r.Body.String())
			}
		}

		beforeAReads := localCodexSameReads.Load()
		beforeBReads := nodeBCodexSameReads.Load()
		for _, tc := range []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodGet, "/gateway/codex/threads/same", ""},
			{http.MethodPost, "/gateway/codex/threads/same/turns", `{"prompt":"who gets this?"}`},
			{http.MethodPost, "/gateway/codex/threads/same/steer", `{"expectedTurnId":"turn_1","prompt":"steer"}`},
			{http.MethodPost, "/gateway/codex/threads/same/interrupt", `{"turnId":"turn_1"}`},
			{http.MethodPost, "/gateway/codex/threads/same/rename", `{"name":"Renamed"}`},
			{http.MethodPost, "/gateway/codex/threads/same/archive", `{}`},
		} {
			var rdr io.Reader
			if tc.body != "" {
				rdr = strings.NewReader(tc.body)
			}
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, rdr))
			if rec.Code != http.StatusConflict || localCodexSameWrites.Load() != 0 || nodeBCodexSameWrites.Load() != 0 {
				t.Fatalf("colliding thread %s %s without node expected 409 A=0 B=0, got code=%d A=%d B=%d body=%s",
					tc.method, tc.path, rec.Code, localCodexSameWrites.Load(), nodeBCodexSameWrites.Load(), rec.Body.String())
			}
		}
		if localCodexSameReads.Load() != beforeAReads || nodeBCodexSameReads.Load() != beforeBReads {
			t.Fatalf("unscoped GET /gateway/codex/threads/same must reject with 409 before reading either node: A=%d->%d B=%d->%d",
				beforeAReads, localCodexSameReads.Load(), beforeBReads, nodeBCodexSameReads.Load())
		}

		recScopedTurnB := httptest.NewRecorder()
		wrapped.ServeHTTP(recScopedTurnB, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/same/turns?node=node-b", strings.NewReader(`{"prompt":"for B"}`)))
		if recScopedTurnB.Code != http.StatusOK || localCodexSameWrites.Load() != 0 || nodeBCodexSameWrites.Load() != 1 {
			t.Fatalf("scoped turns?node=node-b expected 200 A=0 B=1, got code=%d A=%d B=%d",
				recScopedTurnB.Code, localCodexSameWrites.Load(), nodeBCodexSameWrites.Load())
		}

		recApprAmb := httptest.NewRecorder()
		wrapped.ServeHTTP(recApprAmb, httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+sharedApprovalKey, strings.NewReader(`{"decision":"accept"}`)))
		if recApprAmb.Code != http.StatusConflict || localCodexApprCalls.Load() != 0 || nodeBCodexApprCalls.Load() != 0 {
			t.Fatalf("colliding approvalKey without node expected 409 A=0 B=0, got code=%d A=%d B=%d body=%s",
				recApprAmb.Code, localCodexApprCalls.Load(), nodeBCodexApprCalls.Load(), recApprAmb.Body.String())
		}

		recApprScopedB := httptest.NewRecorder()
		wrapped.ServeHTTP(recApprScopedB, httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+sharedApprovalKey+"?node=node-b", strings.NewReader(`{"decision":"accept"}`)))
		if recApprScopedB.Code != http.StatusOK || localCodexApprCalls.Load() != 0 || nodeBCodexApprCalls.Load() != 1 {
			t.Fatalf("scoped approval?node=node-b expected 200 A=0 B=1, got code=%d A=%d B=%d",
				recApprScopedB.Code, localCodexApprCalls.Load(), nodeBCodexApprCalls.Load())
		}

		recArchiveB := httptest.NewRecorder()
		wrapped.ServeHTTP(recArchiveB, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/same/archive?node=node-b", strings.NewReader(`{}`)))
		if recArchiveB.Code != http.StatusOK || nodeBCodexSameWrites.Load() != 2 || localCodexSameWrites.Load() != 0 {
			t.Fatalf("scoped archive?node=node-b failed: code=%d A=%d B=%d", recArchiveB.Code, localCodexSameWrites.Load(), nodeBCodexSameWrites.Load())
		}
		recNowUniqueA := httptest.NewRecorder()
		wrapped.ServeHTTP(recNowUniqueA, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/same/turns", strings.NewReader(`{"prompt":"now uniquely A"}`)))
		if recNowUniqueA.Code != http.StatusOK || localCodexSameWrites.Load() != 1 || nodeBCodexSameWrites.Load() != 2 {
			t.Fatalf("after archiving node-b copy, unscoped same should uniquely route to local: code=%d A=%d B=%d body=%s",
				recNowUniqueA.Code, localCodexSameWrites.Load(), nodeBCodexSameWrites.Load(), recNowUniqueA.Body.String())
		}
	})

	t.Run("shared_cwd_thread_creation_rejects_409_without_explicit_node", func(t *testing.T) {
		h.indexWorkspace("/repo", LocalNodeID)
		h.indexWorkspace("/repo", "node-b")
		recStartAmb := httptest.NewRecorder()
		wrapped.ServeHTTP(recStartAmb, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads", strings.NewReader(`{"cwd":"/repo","input":[{"type":"text","text":"hi"}]}`)))
		if recStartAmb.Code != http.StatusConflict || localCodexStartCalls.Load() != 0 || nodeBCodexStartCalls.Load() != 0 {
			t.Fatalf("POST /gateway/codex/threads shared cwd=/repo expected 409 A=0 B=0, got code=%d A=%d B=%d body=%s",
				recStartAmb.Code, localCodexStartCalls.Load(), nodeBCodexStartCalls.Load(), recStartAmb.Body.String())
		}
		recStartScopedB := httptest.NewRecorder()
		wrapped.ServeHTTP(recStartScopedB, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads?node=node-b", strings.NewReader(`{"cwd":"/repo","input":[{"type":"text","text":"hi"}]}`)))
		if recStartScopedB.Code != http.StatusOK || localCodexStartCalls.Load() != 0 || nodeBCodexStartCalls.Load() != 1 {
			t.Fatalf("POST /gateway/codex/threads?node=node-b expected 200 A=0 B=1, got code=%d A=%d B=%d",
				recStartScopedB.Code, localCodexStartCalls.Load(), nodeBCodexStartCalls.Load())
		}
	})

	t.Run("takeover_requires_explicit_node_in_multinode_and_allows_standalone", func(t *testing.T) {
		recTakeoverUnscoped := httptest.NewRecorder()
		wrapped.ServeHTTP(recTakeoverUnscoped, httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover", nil))
		if (recTakeoverUnscoped.Code != http.StatusConflict && recTakeoverUnscoped.Code != http.StatusBadRequest) ||
			localTakeoverCalls.Load() != 0 || nodeBTakeoverCalls.Load() != 0 {
			t.Fatalf("unscoped takeover in multi-node mode expected 409/400 & A=0 B=0, got code=%d A=%d B=%d body=%s",
				recTakeoverUnscoped.Code, localTakeoverCalls.Load(), nodeBTakeoverCalls.Load(), recTakeoverUnscoped.Body.String())
		}

		recTakeoverB := httptest.NewRecorder()
		wrapped.ServeHTTP(recTakeoverB, httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover?node=node-b", nil))
		if recTakeoverB.Code != http.StatusOK || localTakeoverCalls.Load() != 0 || nodeBTakeoverCalls.Load() != 1 {
			t.Fatalf("takeover?node=node-b expected 200 A=0 B=1, got code=%d A=%d B=%d",
				recTakeoverB.Code, localTakeoverCalls.Load(), nodeBTakeoverCalls.Load())
		}

		recTakeoverLocal := httptest.NewRecorder()
		wrapped.ServeHTTP(recTakeoverLocal, httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover?node=local", nil))
		if recTakeoverLocal.Code != http.StatusOK || localTakeoverCalls.Load() != 1 || nodeBTakeoverCalls.Load() != 1 {
			t.Fatalf("takeover?node=local expected 200 A=1 B=1, got code=%d A=%d B=%d",
				recTakeoverLocal.Code, localTakeoverCalls.Load(), nodeBTakeoverCalls.Load())
		}

		hSingle, err := NewHub(Options{
			HubID:            "hub-single",
			HubName:          "StandaloneMac",
			Headless:         false,
			DataDir:          t.TempDir(),
			DisableDiscovery: true,
			Inspector:        &stubInspector{healthy: true, port: 44444},
		})
		if err != nil {
			t.Fatalf("NewHub single: %v", err)
		}
		defer hSingle.Stop()
		var singleTakeover atomic.Int32
		singleMux := http.NewServeMux()
		singleMux.HandleFunc("/gateway/codex/takeover", func(w http.ResponseWriter, _ *http.Request) {
			singleTakeover.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		})
		recSingleTakeover := httptest.NewRecorder()
		hSingle.WrapHandler(singleMux).ServeHTTP(recSingleTakeover, httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover", nil))
		if recSingleTakeover.Code != http.StatusOK || singleTakeover.Load() != 1 {
			t.Fatalf("single-node unscoped takeover expected 200 & calls=1, got code=%d calls=%d",
				recSingleTakeover.Code, singleTakeover.Load())
		}
	})
}
