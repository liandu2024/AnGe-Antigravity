package hub

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestN01_ExplicitTargetCollectionConflictAmbiguityAndPayloadGuards(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-n01",
		HubName:          "NodeA-Hub",
		DataDir:          t.TempDir(),
		Secret:           "n01-secret",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var (
		localCalls    atomic.Int32
		onlineCalls   atomic.Int32
		disabledCalls atomic.Int32

		remoteMu        sync.Mutex
		lastOnlineBody  map[string]any
		lastOnlineQuery string
	)

	onlineURL := attachMockRemoteNode(t, h, 31, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/projects" && r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `[{"id":"unique","path":"/unique-b"}]`)
			return
		}
		onlineCalls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		remoteMu.Lock()
		lastOnlineBody = parsed
		lastOnlineQuery = r.URL.RawQuery
		remoteMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m-online", "cascadeId": "cid-n01-online"})
	}))
	disabledURL := attachMockRemoteNode(t, h, 32, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		disabledCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m-disabled"})
	}))

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "m-online",
		Name:           "OnlineNodeB",
		BaseURL:        onlineURL,
		EnabledEngines: []string{"antigravity", "chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode m-online: %v", err)
	}
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "m-disabled",
		Name:           "DisabledNode",
		BaseURL:        disabledURL,
		EnabledEngines: []string{"antigravity", "chatgpt"},
		Static:         true,
		Enabled:        false,
	}); err != nil {
		t.Fatalf("UpsertNode m-disabled: %v", err)
	}

	localMock := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/projects" && r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "[]")
			return
		}
		localCalls.Add(1)
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	})
	handler := h.WrapHandler(localMock)

	execReq := func(t *testing.T, label string, req *http.Request, wantStatus int, wantLocal, wantOnline, wantDisabled int32) *httptest.ResponseRecorder {
		t.Helper()
		bLocal := localCalls.Load()
		bOnline := onlineCalls.Load()
		bDisabled := disabledCalls.Load()

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		dLocal := localCalls.Load() - bLocal
		dOnline := onlineCalls.Load() - bOnline
		dDisabled := disabledCalls.Load() - bDisabled
		if rec.Code != wantStatus || dLocal != wantLocal || dOnline != wantOnline || dDisabled != wantDisabled {
			t.Fatalf("%s: status=%d (want %d) local=%d (want %d) online=%d (want %d) disabled=%d (want %d) body=%s",
				label, rec.Code, wantStatus, dLocal, wantLocal, dOnline, wantOnline, dDisabled, wantDisabled, rec.Body.String())
		}
		return rec
	}

	// Seed local workspace & project caches (matches probes/hub.go.txt & P0.md#n01 rows 1-3)
	h.indexWorkspace("/repo", LocalNodeID)
	h.indexProjectID("X", LocalNodeID)

	t.Run("row1_cached_local_repo_explicit_json_node_routes_to_remote", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?workspace=/repo&extra=keep",
			strings.NewReader(`{"nodeId":"m-online","repoPath":"/repo","branch":"feat-b"}`))
		req.Header.Set("Content-Type", "application/json")
		execReq(t, "Row1 cached /repo on A + explicit JSON nodeId=m-online", req, http.StatusOK, 0, 1, 0)
		remoteMu.Lock()
		gotBody := lastOnlineBody
		gotQuery := lastOnlineQuery
		remoteMu.Unlock()
		if _, hasNodeID := gotBody["nodeId"]; hasNodeID {
			t.Fatalf("Row1: expected nodeId stripped from forwarded JSON, got %+v", gotBody)
		}
		if gotBody["repoPath"] != "/repo" || gotBody["branch"] != "feat-b" {
			t.Fatalf("Row1: expected repoPath=/repo & branch=feat-b preserved, got %+v", gotBody)
		}
		parsedQ, qErr := url.ParseQuery(gotQuery)
		if qErr != nil || parsedQ.Get("workspace") != "/repo" || parsedQ.Get("extra") != "keep" || parsedQ.Has("node") || parsedQ.Has("mgy_node") {
			t.Fatalf("Row1: expected workspace=/repo & extra=keep preserved and node stripped, got %q (err=%v)", gotQuery, qErr)
		}

		reqBothSame := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?node=m-online&workspace=/repo&extra=keep",
			strings.NewReader(`{"nodeId":"m-online","repoPath":"/repo","branch":"feat-b2"}`))
		reqBothSame.Header.Set("Content-Type", "application/json")
		execReq(t, "Row1 query+JSON same m-online strips node query & preserves workspace", reqBothSame, http.StatusOK, 0, 1, 0)
		remoteMu.Lock()
		gotQuery2 := lastOnlineQuery
		remoteMu.Unlock()
		parsedQ2, qErr2 := url.ParseQuery(gotQuery2)
		if qErr2 != nil || parsedQ2.Get("workspace") != "/repo" || parsedQ2.Get("extra") != "keep" || parsedQ2.Has("node") {
			t.Fatalf("Row1 query strip check failed: got %q (err=%v)", gotQuery2, qErr2)
		}
	})

	t.Run("row2_cached_local_repo_explicit_json_unknown_node_404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?workspace=/repo",
			strings.NewReader(`{"nodeId":"gone","repoPath":"/repo","branch":"feature"}`))
		req.Header.Set("Content-Type", "application/json")
		execReq(t, "Row2 cached /repo on A + JSON nodeId=gone", req, http.StatusNotFound, 0, 0, 0)
	})

	t.Run("row3_cached_local_project_explicit_uri_unknown_node_404", func(t *testing.T) {
		for _, path := range []string{"/gateway/git/checkout", "/gateway/cascade/new", "/gateway/worktree/create"} {
			req := httptest.NewRequest(http.MethodPost, path,
				strings.NewReader(`{"projectId":"X","repoPath":"/repo","branch":"feature","workspaceUri":"file:///repo?mgy_node=gone"}`))
			req.Header.Set("Content-Type", "application/json")
			execReq(t, "Row3 "+path+" cached projectId=X + workspaceUri mgy_node=gone", req, http.StatusNotFound, 0, 0, 0)
		}
	})

	t.Run("purged_cascade_never_falls_back_to_cached_repoPath", func(t *testing.T) {
		h.indexCascade("cas-removed", "node-removed")
		h.purgeNodeIndices("node-removed")
		for _, path := range []string{"/gateway/git/discard", "/gateway/git/checkout", "/gateway/worktree/create"} {
			req := httptest.NewRequest(http.MethodPost, path,
				strings.NewReader(`{"cascadeId":"cas-removed","repoPath":"/repo","paths":["test.txt"]}`))
			req.Header.Set("Content-Type", "application/json")
			execReq(t, "Purged cas-removed "+path+" with cached repoPath=/repo", req, http.StatusNotFound, 0, 0, 0)
		}
	})

	t.Run("row4_conflicting_explicit_targets_400_and_same_alias_coexists", func(t *testing.T) {
		conflictCases := []struct {
			label string
			build func() *http.Request
		}{
			{
				label: "query ?node=m-online vs JSON nodeId=local",
				build: func() *http.Request {
					r := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?node=m-online",
						strings.NewReader(`{"nodeId":"local","repoPath":"/repo","branch":"main"}`))
					r.Header.Set("Content-Type", "application/json")
					return r
				},
			},
			{
				label: "duplicate query ?node=m-online&node=local",
				build: func() *http.Request {
					return httptest.NewRequest(http.MethodPost, "/gateway/cascade/new?node=m-online&node=local",
						strings.NewReader(`{"prompt":"hi"}`))
				},
			},
			{
				label: "query ?node=m-online&mgy_node=local",
				build: func() *http.Request {
					return httptest.NewRequest(http.MethodPost, "/gateway/worktree/create?node=m-online&mgy_node=local",
						strings.NewReader(`{"branch":"wt"}`))
				},
			},
			{
				label: "header X-Mgy-Node=m-online vs JSON nodeId=local",
				build: func() *http.Request {
					r := httptest.NewRequest(http.MethodPost, "/gateway/git/discard",
						strings.NewReader(`{"nodeId":"local","files":["a.go"]}`))
					r.Header.Set("Content-Type", "application/json")
					r.Header.Set("X-Mgy-Node", "m-online")
					return r
				},
			},
			{
				label: "encoded projectId m-online vs workspaceUri mgy_node=local",
				build: func() *http.Request {
					b, _ := json.Marshal(map[string]any{
						"projectId":    EncodeNodeProjectID("m-online", "p1"),
						"workspaceUri": "file:///repo?mgy_node=local",
						"prompt":       "hi",
					})
					return httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", bytes.NewReader(b))
				},
			},
			{
				label: "workspaceUris[] with two distinct node hints",
				build: func() *http.Request {
					b, _ := json.Marshal(map[string]any{
						"workspaceUris": []string{
							"file:///a?mgy_node=m-online",
							"file:///b?mgy_node=local",
						},
					})
					r := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", bytes.NewReader(b))
					r.Header.Set("Content-Type", "application/json")
					return r
				},
			},
			{
				label: "SendUserCascadeMessage query ?node=m-online vs JSON nodeId=local",
				build: func() *http.Request {
					r := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?node=m-online",
						strings.NewReader(`{"nodeId":"local","cascadeId":"c1","items":[{"text":"hi"}]}`))
					r.Header.Set("Content-Type", "application/json")
					return r
				},
			},
		}
		for _, tc := range conflictCases {
			execReq(t, "Row4 conflict: "+tc.label, tc.build(), http.StatusBadRequest, 0, 0, 0)
		}

		reqSameAlias := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?node=LOCAL&mgy_node=hub-n01",
			strings.NewReader(`{"nodeId":"local","repoPath":"/repo","branch":"main"}`))
		reqSameAlias.Header.Set("Content-Type", "application/json")
		reqSameAlias.Header.Set("X-Mgy-Node", "Local")
		execReq(t, "Coexisting identical explicit local aliases", reqSameAlias, http.StatusNoContent, 1, 0, 0)
	})

	t.Run("row5_cached_local_repo_explicit_disabled_node_503", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?workspace=/repo",
			strings.NewReader(`{"projectId":"X","workspaceUri":"file:///repo?mgy_node=m-disabled","branch":"feat"}`))
		req.Header.Set("Content-Type", "application/json")
		execReq(t, "Row5 cached /repo + projectId=X but explicit m-disabled", req, http.StatusServiceUnavailable, 0, 0, 0)
	})

	t.Run("row6_multi_node_shared_workspace_and_project_409", func(t *testing.T) {
		h.indexWorkspace("/repo", "m-online")
		h.indexProjectID("shared-proj", LocalNodeID)
		h.indexProjectID("shared-proj", "m-online")

		ambiguousCases := []struct {
			label string
			req   *http.Request
		}{
			{
				label: "git/checkout shared repoPath=/repo",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/git/checkout", strings.NewReader(`{"repoPath":"/repo","branch":"main"}`)),
			},
			{
				label: "git/discard shared query ?workspace=/repo",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/git/discard?workspace=/repo", strings.NewReader(`{"files":["a.go"]}`)),
			},
			{
				label: "worktree/create shared workspaceUri=file:///repo",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/worktree/create", strings.NewReader(`{"workspaceUri":"file:///repo","branch":"wt-1"}`)),
			},
			{
				label: "cascade/new shared workspaceUri=file:///repo",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(`{"workspaceUri":"file:///repo","prompt":"hi"}`)),
			},
			{
				label: "cascade/new shared raw projectId=shared-proj",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(`{"projectId":"shared-proj","prompt":"hi"}`)),
			},
			{
				label: "StartCascade shared workspaceUris=[file:///repo]",
				req:   httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", strings.NewReader(`{"workspaceUris":["file:///repo"]}`)),
			},
			{
				label: "projects/alias shared path=/repo",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/projects/alias", strings.NewReader(`{"path":"/repo","alias":"MyRepo"}`)),
			},
			{
				label: "fs/dirs shared ?path=/repo",
				req:   httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?path=/repo", nil),
			},
			{
				label: "fs/mkdir shared parentPath=/repo",
				req:   httptest.NewRequest(http.MethodPost, "/gateway/fs/mkdir", strings.NewReader(`{"parentPath":"/repo","name":"sub"}`)),
			},
		}
		for _, tc := range ambiguousCases {
			if tc.req.Method != http.MethodGet {
				tc.req.Header.Set("Content-Type", "application/json")
			}
			execReq(t, "Row6 ambiguous: "+tc.label, tc.req, http.StatusConflict, 0, 0, 0)
		}
	})

	t.Run("row7_unique_workspace_pure_chat_and_binary_proto_passthrough", func(t *testing.T) {
		h.indexWorkspace("/unique-b", "m-online")
		reqUniqueB := httptest.NewRequest(http.MethodPost, "/gateway/git/checkout", strings.NewReader(`{"repoPath":"/unique-b","branch":"main"}`))
		reqUniqueB.Header.Set("Content-Type", "application/json")
		execReq(t, "Row7 unique workspace /unique-b routes to m-online", reqUniqueB, http.StatusOK, 0, 1, 0)

		reqPureChat := httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(`{"prompt":"pure chat without workspace"}`))
		reqPureChat.Header.Set("Content-Type", "application/json")
		execReq(t, "Row7 unscoped pure chat routes to default local", reqPureChat, http.StatusNoContent, 1, 0, 0)

		protoFrame := []byte{0x00, 0x00, 0x00, 0x00, 0x02, 0x08, 0x01}
		reqBinaryProto := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", bytes.NewReader(protoFrame))
		reqBinaryProto.Header.Set("Content-Type", "application/connect+proto")
		execReq(t, "Row7 binary application/connect+proto StartCascade skips JSON unmarshal guard", reqBinaryProto, http.StatusNoContent, 1, 0, 0)
	})

	t.Run("payload_guards_oversized_413_and_malformed_json_400", func(t *testing.T) {
		oversizedJSON := `{"prompt":"` + strings.Repeat("x", (5<<20)+32) + `"}`
		for _, path := range []string{"/gateway/git/checkout", "/gateway/cascade/new", "/gateway/worktree/create", "/gateway/codex/threads"} {
			reqBig := httptest.NewRequest(http.MethodPost, path, strings.NewReader(oversizedJSON))
			reqBig.Header.Set("Content-Type", "application/json")
			execReq(t, "Oversized >5MiB "+path, reqBig, http.StatusRequestEntityTooLarge, 0, 0, 0)
		}

		corruptedJSON := `{"repoPath":"/unique-b","branch":`
		for _, path := range []string{
			"/gateway/git/checkout",
			"/gateway/worktree/create",
			"/gateway/cascade/new",
			"/gateway/projects/alias",
			"/gateway/codex/threads",
			"/api/exa.language_server_pb.LanguageServerService/StartCascade",
		} {
			reqBad := httptest.NewRequest(http.MethodPost, path, strings.NewReader(corruptedJSON))
			reqBad.Header.Set("Content-Type", "application/json")
			execReq(t, "Malformed JSON "+path, reqBad, http.StatusBadRequest, 0, 0, 0)
		}
	})

	t.Run("antigravity_cascade_hijack_guard_preserved", func(t *testing.T) {
		if !h.indexCascade("ag-cid-local", LocalNodeID) {
			t.Fatalf("expected initial indexCascade for ag-cid-local to succeed")
		}
		if h.indexCascade("ag-cid-local", "m-online") {
			t.Fatalf("expected non-cx Antigravity cascade overwrite by active m-online to be blocked")
		}
		if owner, ok := h.lookupCascadeNode("ag-cid-local"); !ok || owner != LocalNodeID {
			t.Fatalf("expected ag-cid-local still owned by local, got owner=%q ok=%v", owner, ok)
		}
	})
}
