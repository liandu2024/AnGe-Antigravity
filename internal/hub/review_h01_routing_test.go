package hub

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type inMemoryNodeTransport struct {
	mu       sync.RWMutex
	handlers map[string]http.Handler
	fallback http.RoundTripper
}

func (t *inMemoryNodeTransport) register(baseURL string, h http.Handler) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return
	}
	t.mu.Lock()
	if t.handlers == nil {
		t.handlers = make(map[string]http.Handler)
	}
	t.handlers[u.Host] = h
	t.mu.Unlock()
}

func (t *inMemoryNodeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.RLock()
	h := t.handlers[req.URL.Host]
	fb := t.fallback
	t.mu.RUnlock()
	if h == nil {
		if fb != nil {
			return fb.RoundTrip(req)
		}
		rec := httptest.NewRecorder()
		writeJSONError(rec, http.StatusBadGateway, "unregistered mock remote host: "+req.URL.Host)
		return rec.Result(), nil
	}
	var bodyCopy []byte
	if req.Body != nil {
		bodyCopy, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	cloned := req.Clone(req.Context())
	cloned.RequestURI = req.URL.RequestURI()
	cloned.Body = io.NopCloser(bytes.NewReader(bodyCopy))
	cloned.ContentLength = int64(len(bodyCopy))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, cloned)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// attachMockRemoteNode registers an in-memory RoundTripper on Hub clients (zero TCP port binding).
func attachMockRemoteNode(t *testing.T, h *Hub, hostOctet byte, handler http.Handler) string {
	t.Helper()
	u := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(net.IPv4(192, 168, 250, hostOctet).String(), "58900"),
	}
	baseURL := u.String()
	rt, ok := h.rpcClient.Transport.(*inMemoryNodeTransport)
	if !ok {
		rt = &inMemoryNodeTransport{fallback: h.transport}
		h.probeClient.Transport = rt
		h.listClient.Transport = rt
		h.rpcClient.Transport = rt
		h.streamClient.Transport = rt
	}
	rt.register(baseURL, handler)
	return baseURL
}

func TestH01_UnknownDeletedAndDisabledNodesNeverFallThroughToLocal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-h01",
		HubName:          "H01Hub",
		DataDir:          t.TempDir(),
		Secret:           "h01-secret",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var remoteEnabledCalls atomic.Int32
	var remoteDisabledCalls atomic.Int32
	var lastRemoteBody map[string]any
	var lastRemoteQuery string
	var remoteMu sync.Mutex

	enabledURL := attachMockRemoteNode(t, h, 1, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteEnabledCalls.Add(1)
		body, _ := io.ReadAll(r.Body)
		var parsed map[string]any
		_ = json.Unmarshal(body, &parsed)
		remoteMu.Lock()
		lastRemoteBody = parsed
		lastRemoteQuery = r.URL.RawQuery
		remoteMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m-online", "cascadeId": "cid-from-m-online"})
	}))
	disabledURL := attachMockRemoteNode(t, h, 2, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		remoteDisabledCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m-disabled"})
	}))
	deletedURL := attachMockRemoteNode(t, h, 3, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m-deleted"})
	}))

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m-online",
		Name:    "OnlineMac",
		BaseURL: enabledURL,
		Static:  true,
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode m-online: %v", err)
	}
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m-disabled",
		Name:    "DisabledMac",
		BaseURL: disabledURL,
		Static:  true,
		Enabled: false,
	}); err != nil {
		t.Fatalf("UpsertNode m-disabled: %v", err)
	}
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m-deleted",
		Name:    "DeletedMac",
		BaseURL: deletedURL,
		Static:  true,
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode m-deleted: %v", err)
	}
	if !h.Store().RemoveNode("m-deleted") {
		t.Fatalf("RemoveNode m-deleted failed")
	}
	h.purgeNodeIndices("m-deleted")

	var localCalls atomic.Int32
	localMock := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		localCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	handler := h.WrapHandler(localMock)

	sampleRepoURI := (&url.URL{Scheme: "file", Path: "/repo"}).String()
	sampleFileURI := (&url.URL{Scheme: "file", Path: "/repo/main.go"}).String()
	remoteRepoURI := (&url.URL{Scheme: "file", Path: "/remote/repo"}).String()

	type routeSpec struct {
		name      string
		method    string
		path      string
		baseQuery string
		makeBody  func(extra map[string]any) string
	}

	routes := []routeSpec{
		{
			name:   "cascade/new",
			method: http.MethodPost,
			path:   "/gateway/cascade/new",
			makeBody: func(extra map[string]any) string {
				m := map[string]any{"prompt": "hi"}
				for k, v := range extra {
					m[k] = v
				}
				b, _ := json.Marshal(m)
				return string(b)
			},
		},
		{
			name:   "git/checkout",
			method: http.MethodPost,
			path:   "/gateway/git/checkout",
			makeBody: func(extra map[string]any) string {
				m := map[string]any{"branch": "feature-never-run-locally"}
				for k, v := range extra {
					m[k] = v
				}
				b, _ := json.Marshal(m)
				return string(b)
			},
		},
		{
			name:   "git/discard",
			method: http.MethodPost,
			path:   "/gateway/git/discard",
			makeBody: func(extra map[string]any) string {
				m := map[string]any{"files": []string{"README.md"}}
				for k, v := range extra {
					m[k] = v
				}
				b, _ := json.Marshal(m)
				return string(b)
			},
		},
		{
			name:   "SendUserCascadeMessage",
			method: http.MethodPost,
			path:   "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			makeBody: func(extra map[string]any) string {
				m := map[string]any{"items": []map[string]any{{"text": "hello"}}}
				for k, v := range extra {
					m[k] = v
				}
				b, _ := json.Marshal(m)
				return string(b)
			},
		},
		{
			name:   "attachments",
			method: http.MethodPost,
			path:   "/api/v1/attachments",
			makeBody: func(extra map[string]any) string {
				if len(extra) == 0 {
					return "raw-attachment-bytes"
				}
				b, _ := json.Marshal(extra)
				return string(b)
			},
		},
		{
			name:      "files/content",
			method:    http.MethodGet,
			path:      "/api/v1/files/content",
			baseQuery: "uri=" + url.QueryEscape(sampleFileURI),
			makeBody: func(extra map[string]any) string {
				if len(extra) == 0 {
					return ""
				}
				m := map[string]any{"uri": sampleFileURI}
				for k, v := range extra {
					m[k] = v
				}
				b, _ := json.Marshal(m)
				return string(b)
			},
		},
		{
			name:   "slash-commands",
			method: http.MethodPost,
			path:   "/gateway/slash-commands",
			makeBody: func(extra map[string]any) string {
				m := map[string]any{}
				for k, v := range extra {
					m[k] = v
				}
				b, _ := json.Marshal(m)
				return string(b)
			},
		},
	}

	assertRejected := func(t *testing.T, label string, req *http.Request, wantStatus int) {
		t.Helper()
		beforeLocal := localCalls.Load()
		beforeDisabled := remoteDisabledCalls.Load()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Errorf("%s: status = %d, want %d (body=%s)", label, rec.Code, wantStatus, rec.Body.String())
		}
		if got := localCalls.Load() - beforeLocal; got != 0 {
			t.Errorf("%s: localCalls delta = %d, want 0", label, got)
		}
		if got := remoteDisabledCalls.Load() - beforeDisabled; got != 0 {
			t.Errorf("%s: disabled remoteCalls delta = %d, want 0", label, got)
		}
	}

	// 1. Unknown ("gone") and deleted ("m-deleted") nodes -> 404 Not Found, localCalls == 0
	for _, badNode := range []string{"gone", "m-deleted"} {
		for _, rt := range routes {
			// (a) ?node=<badNode>
			q1 := "node=" + url.QueryEscape(badNode)
			if rt.baseQuery != "" {
				q1 = rt.baseQuery + "&" + q1
			}
			req1 := httptest.NewRequest(rt.method, rt.path+"?"+q1, strings.NewReader(rt.makeBody(nil)))
			assertRejected(t, rt.name+"?node="+badNode, req1, http.StatusNotFound)

			// (b) ?mgy_node=<badNode>
			q2 := "mgy_node=" + url.QueryEscape(badNode)
			if rt.baseQuery != "" {
				q2 = rt.baseQuery + "&" + q2
			}
			req2 := httptest.NewRequest(rt.method, rt.path+"?"+q2, strings.NewReader(rt.makeBody(nil)))
			assertRejected(t, rt.name+"?mgy_node="+badNode, req2, http.StatusNotFound)

			// (c) JSON body {"nodeId": "<badNode>"}
			bodyMethod := rt.method
			if bodyMethod == http.MethodGet {
				bodyMethod = http.MethodPost
			}
			targetURL := rt.path
			if rt.baseQuery != "" {
				targetURL += "?" + rt.baseQuery
			}
			req3 := httptest.NewRequest(bodyMethod, targetURL, strings.NewReader(rt.makeBody(map[string]any{"nodeId": badNode})))
			req3.Header.Set("Content-Type", "application/json")
			assertRejected(t, rt.name+" body nodeId="+badNode, req3, http.StatusNotFound)
		}
	}

	// 2. Disabled ("m-disabled") node -> 503 Service Unavailable, localCalls == 0
	for _, rt := range routes {
		q1 := "node=m-disabled"
		if rt.baseQuery != "" {
			q1 = rt.baseQuery + "&" + q1
		}
		req1 := httptest.NewRequest(rt.method, rt.path+"?"+q1, strings.NewReader(rt.makeBody(nil)))
		assertRejected(t, rt.name+"?node=m-disabled", req1, http.StatusServiceUnavailable)

		q2 := "mgy_node=m-disabled"
		if rt.baseQuery != "" {
			q2 = rt.baseQuery + "&" + q2
		}
		req2 := httptest.NewRequest(rt.method, rt.path+"?"+q2, strings.NewReader(rt.makeBody(nil)))
		assertRejected(t, rt.name+"?mgy_node=m-disabled", req2, http.StatusServiceUnavailable)

		bodyMethod := rt.method
		if bodyMethod == http.MethodGet {
			bodyMethod = http.MethodPost
		}
		targetURL := rt.path
		if rt.baseQuery != "" {
			targetURL += "?" + rt.baseQuery
		}
		req3 := httptest.NewRequest(bodyMethod, targetURL, strings.NewReader(rt.makeBody(map[string]any{"nodeId": "m-disabled"})))
		req3.Header.Set("Content-Type", "application/json")
		assertRejected(t, rt.name+" body nodeId=m-disabled", req3, http.StatusServiceUnavailable)
	}

	// 3. Encoded projectId & AppendNodeHintToURI for unknown (404) and disabled (503) nodes
	for _, tc := range []struct {
		nodeID string
		want   int
	}{
		{nodeID: "gone", want: http.StatusNotFound},
		{nodeID: "m-deleted", want: http.StatusNotFound},
		{nodeID: "m-disabled", want: http.StatusServiceUnavailable},
	} {
		encProj := EncodeNodeProjectID(tc.nodeID, "proj1")
		hintURI := AppendNodeHintToURI(sampleRepoURI, tc.nodeID)
		fileHintURI := AppendNodeHintToURI(sampleFileURI, tc.nodeID)

		for _, path := range []string{"/gateway/cascade/new", "/gateway/git/checkout", "/gateway/git/discard"} {
			bProj, _ := json.Marshal(map[string]any{"projectId": encProj})
			assertRejected(t, path+" encoded projectId "+tc.nodeID,
				httptest.NewRequest(http.MethodPost, path, bytes.NewReader(bProj)), tc.want)

			bURI, _ := json.Marshal(map[string]any{"workspaceUri": hintURI})
			assertRejected(t, path+" hinted workspaceUri "+tc.nodeID,
				httptest.NewRequest(http.MethodPost, path, bytes.NewReader(bURI)), tc.want)
		}

		assertRejected(t, "files/content hinted uri "+tc.nodeID,
			httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(fileHintURI), nil), tc.want)

		bSlash, _ := json.Marshal(map[string]any{"projectId": encProj})
		assertRejected(t, "slash-commands encoded projectId "+tc.nodeID,
			httptest.NewRequest(http.MethodPost, "/gateway/slash-commands", bytes.NewReader(bSlash)), tc.want)
	}

	if localCalls.Load() != 0 {
		t.Fatalf("expected 0 total localCalls after all error cases, got %d", localCalls.Load())
	}

	// 4. Positive control: normal local requests hit local handler (204, localCalls increments)
	recLocalDefault := httptest.NewRecorder()
	handler.ServeHTTP(recLocalDefault, httptest.NewRequest(http.MethodPost, "/gateway/git/checkout", strings.NewReader(`{"branch":"main"}`)))
	if recLocalDefault.Code != http.StatusNoContent || localCalls.Load() != 1 {
		t.Fatalf("expected default local request -> 204 & localCalls=1, got code=%d localCalls=%d", recLocalDefault.Code, localCalls.Load())
	}

	recLocalExplicit := httptest.NewRecorder()
	handler.ServeHTTP(recLocalExplicit, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new?node=local", strings.NewReader(`{"prompt":"local"}`)))
	if recLocalExplicit.Code != http.StatusNoContent || localCalls.Load() != 2 {
		t.Fatalf("expected explicit ?node=local -> 204 & localCalls=2, got code=%d localCalls=%d", recLocalExplicit.Code, localCalls.Load())
	}

	// 5. Positive control: enabled remote node m-online forwards cleanly without hitting local, stripping Hub hints
	beforeLocal := localCalls.Load()
	remotePayload, _ := json.Marshal(map[string]any{
		"nodeId":       "m-online",
		"projectId":    EncodeNodeProjectID("m-online", "proj-real"),
		"workspaceUri": AppendNodeHintToURI(remoteRepoURI, "m-online"),
		"branch":       "feat/ok",
	})
	recRemote := httptest.NewRecorder()
	handler.ServeHTTP(recRemote, httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?node=m-online", bytes.NewReader(remotePayload)))
	if recRemote.Code != http.StatusOK {
		t.Fatalf("expected enabled remote node -> 200, got %d body=%s", recRemote.Code, recRemote.Body.String())
	}
	if localCalls.Load() != beforeLocal {
		t.Fatalf("remote node request must not touch local handler: localCalls=%d want=%d", localCalls.Load(), beforeLocal)
	}
	if remoteEnabledCalls.Load() != 1 {
		t.Fatalf("expected remoteEnabledCalls=1, got %d", remoteEnabledCalls.Load())
	}
	remoteMu.Lock()
	gotBody := lastRemoteBody
	gotQuery := lastRemoteQuery
	remoteMu.Unlock()
	if _, exists := gotBody["nodeId"]; exists {
		t.Errorf("expected nodeId stripped before forwarding to remote node, got %+v", gotBody)
	}
	if gotBody["projectId"] != "proj-real" || gotBody["workspaceUri"] != remoteRepoURI {
		t.Errorf("expected Hub hints stripped from forwarded body, got %+v", gotBody)
	}
	if strings.Contains(gotQuery, "node=") || strings.Contains(gotQuery, "mgy_node=") {
		t.Errorf("expected node query hint stripped before forwarding, got query=%q", gotQuery)
	}
}

func TestH01_HeadlessModeRejectsLocalAndEmptyClusterWith503(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	sampleFileURI := (&url.URL{Scheme: "file", Path: "/repo/a.go"}).String()

	// Case A: Headless Hub with NO available remote nodes (1 disabled node only)
	hEmpty, err := NewHub(Options{
		HubID:            "hub-headless-empty",
		HubName:          "HeadlessEmpty",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: false},
	})
	if err != nil {
		t.Fatalf("NewHub headless empty: %v", err)
	}
	defer hEmpty.Stop()

	disabledURL := attachMockRemoteNode(t, hEmpty, 4, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	_, _ = hEmpty.Store().UpsertNode(NodeConfig{
		ID:      "m-off",
		Name:    "OffNode",
		BaseURL: disabledURL,
		Static:  true,
		Enabled: false,
	})

	var localCalls atomic.Int32
	localMock := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		localCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	emptyHandler := hEmpty.WrapHandler(localMock)

	unscopedReqs := []*http.Request{
		httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(`{"prompt":"hi"}`)),
		httptest.NewRequest(http.MethodPost, "/gateway/git/checkout", strings.NewReader(`{"branch":"main"}`)),
		httptest.NewRequest(http.MethodPost, "/gateway/git/discard", strings.NewReader(`{"files":["a.go"]}`)),
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", strings.NewReader(`{}`)),
		httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("file-bytes")),
		httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(sampleFileURI), nil),
		httptest.NewRequest(http.MethodGet, "/gateway/slash-commands", nil),
	}
	for _, req := range unscopedReqs {
		rec := httptest.NewRecorder()
		emptyHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("headless empty %s %s: status=%d, want 503 (body=%s)", req.Method, req.URL.String(), rec.Code, rec.Body.String())
		}
		if localCalls.Load() != 0 {
			t.Fatalf("headless empty %s %s touched local handler (localCalls=%d)", req.Method, req.URL.String(), localCalls.Load())
		}
	}

	// Case B: Headless Hub WITH an enabled remote node, but caller explicitly asks for ?node=local or {"nodeId":"local"}
	hWithRemote, err := NewHub(Options{
		HubID:            "hub-headless-with-remote",
		HubName:          "HeadlessWithRemote",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: false},
	})
	if err != nil {
		t.Fatalf("NewHub headless with remote: %v", err)
	}
	defer hWithRemote.Stop()

	var remoteCalls atomic.Int32
	onlineURL := attachMockRemoteNode(t, hWithRemote, 5, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		remoteCalls.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	_, _ = hWithRemote.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "M1",
		BaseURL: onlineURL,
		Static:  true,
		Enabled: true,
	})
	remoteHandler := hWithRemote.WrapHandler(localMock)

	explicitLocalReqs := []*http.Request{
		httptest.NewRequest(http.MethodPost, "/gateway/cascade/new?node=local", strings.NewReader(`{"prompt":"hi"}`)),
		httptest.NewRequest(http.MethodPost, "/gateway/git/checkout?mgy_node=local", strings.NewReader(`{"branch":"main"}`)),
		httptest.NewRequest(http.MethodPost, "/gateway/git/discard", strings.NewReader(`{"nodeId":"local","files":["a.go"]}`)),
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?node=local", strings.NewReader(`{"cascadeId":"c1","items":[{"text":"hi"}]}`)),
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"nodeId":"local","cascadeId":"c1","items":[{"text":"hi"}]}`)),
		httptest.NewRequest(http.MethodPost, "/api/v1/attachments?node=local", strings.NewReader("bytes")),
		httptest.NewRequest(http.MethodGet, "/api/v1/files/content?node=local&uri="+url.QueryEscape(sampleFileURI), nil),
		httptest.NewRequest(http.MethodGet, "/gateway/slash-commands?node=local", nil),
	}
	for _, req := range explicitLocalReqs {
		rec := httptest.NewRecorder()
		remoteHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("headless explicit local %s %s: status=%d, want 503 (body=%s)", req.Method, req.URL.String(), rec.Code, rec.Body.String())
		}
		if localCalls.Load() != 0 || remoteCalls.Load() != 0 {
			t.Fatalf("headless explicit local %s %s must hit neither local nor remote (local=%d remote=%d)",
				req.Method, req.URL.String(), localCalls.Load(), remoteCalls.Load())
		}
	}
}
