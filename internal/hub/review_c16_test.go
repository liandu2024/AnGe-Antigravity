package hub

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

type c16InMemTransport struct {
	mu       sync.RWMutex
	handlers map[string]http.Handler
	offline  map[string]bool
}

func newC16InMemTransport() *c16InMemTransport {
	return &c16InMemTransport{
		handlers: make(map[string]http.Handler),
		offline:  make(map[string]bool),
	}
}

func (t *c16InMemTransport) register(host string, h http.Handler) {
	t.mu.Lock()
	t.handlers[host] = h
	t.mu.Unlock()
}

func (t *c16InMemTransport) setOffline(host string, off bool) {
	t.mu.Lock()
	t.offline[host] = off
	t.mu.Unlock()
}

func (t *c16InMemTransport) isOffline(host string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.offline[host]
}

func (t *c16InMemTransport) handlerFor(host string) http.Handler {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.handlers[host]
}

func (t *c16InMemTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Host
	if t.isOffline(host) {
		return nil, errors.New("connection refused: simulated offline node " + host)
	}
	h := t.handlerFor(host)
	if h == nil {
		return nil, errors.New("unregistered host " + host)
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

func dialInMemoryHubHTTPWS(t *testing.T, handler http.Handler, pathAndQuery string) (*websocket.Conn, int, func()) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	var srvWG sync.WaitGroup
	srvWG.Add(1)
	go func() {
		defer srvWG.Done()
		br := bufio.NewReader(serverConn)
		req, err := http.ReadRequest(br)
		if err != nil {
			_ = serverConn.Close()
			return
		}
		rw := newPipeHijackResponseWriter(serverConn, br)
		handler.ServeHTTP(rw, req)
		if !isWebSocketUpgrade(req) || rw.Header().Get("Upgrade") == "" {
			_ = serverConn.Close()
		}
	}()

	dialer := websocket.Dialer{
		NetDialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return clientConn, nil
		},
	}
	u := (&url.URL{Scheme: "ws", Host: "local-hub"}).String() + pathAndQuery
	hdr := make(http.Header)
	hdr.Set("Origin", (&url.URL{Scheme: "http", Host: "local-hub"}).String())
	ws, resp, err := dialer.Dial(u, hdr)
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
			if resp.Body != nil {
				_ = resp.Body.Close()
			}
		}
		_ = clientConn.Close()
		_ = serverConn.Close()
		srvWG.Wait()
		return nil, code, func() {}
	}
	cleanup := func() {
		_ = ws.Close()
		_ = clientConn.Close()
		_ = serverConn.Close()
		srvWG.Wait()
	}
	return ws, http.StatusSwitchingProtocols, cleanup
}

func TestC16_MultiNodeCodexThreadsDetailsWSApprovalsAndAttachments(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-c16",
		HubName:          "NodeA-Local",
		Headless:         false,
		DataDir:          t.TempDir(),
		Secret:           "c16-secret",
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
		nodeAApprovals   atomic.Int32
		nodeADetailThrB  atomic.Int32
		nodeAAttachments atomic.Int32

		nodeBApprovals   atomic.Int32
		nodeBTurns       atomic.Int32
		nodeBAttachments atomic.Int32
		nodeBMu          sync.Mutex
		nodeBLastDec     string
	)

	// Node A (Local default node)
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, proxy.GatewayStatus{
			Status:      "connected",
			GatewayName: "NodeA-Local",
		})
	})
	localMux.HandleFunc("/gateway/codex/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":               true,
			"healthy":               true,
			"connected":             true,
			"state":                 "ready",
			"takeoverState":         "attached",
			"pendingApprovalsCount": 0,
			"activeTurnsCount":      0,
		})
	})
	localMux.HandleFunc("/gateway/codex/threads", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"threads": []map[string]any{
				{
					"id":        "thr_a_1",
					"cascadeId": "cx_thr_a_1",
					"name":      "Node A Task",
					"cwd":       "/repo/node-a",
					"updatedAt": 1700000010,
				},
			},
		})
	})
	localMux.HandleFunc("/gateway/codex/threads/thr_b_1", func(w http.ResponseWriter, _ *http.Request) {
		nodeADetailThrB.Add(1)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "thread_not_found"})
	})
	localMux.HandleFunc("/gateway/codex/approvals/", func(w http.ResponseWriter, _ *http.Request) {
		nodeAApprovals.Add(1)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "approval_not_found"})
	})
	localMux.HandleFunc("/api/v1/attachments", func(w http.ResponseWriter, _ *http.Request) {
		nodeAAttachments.Add(1)
		writeJSON(w, http.StatusOK, proxy.Attachment{ID: "att-a", Name: "a.png", Path: "/node-a/a.png"})
	})

	// Node B (Remote node holding thr_b_1 and pending approval thr_b_1_turn_1_item_1)
	const hostB = "192.168.250.22:58900"
	baseURLB := (&url.URL{Scheme: "http", Host: hostB}).String()
	const apprKeyB = "thr_b_1_turn_1_item_1"

	nodeBWSFeed := make(chan map[string]any, 4)
	nodeBMux := http.NewServeMux()
	nodeBMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, proxy.GatewayStatus{
			Status:      "connected",
			GatewayName: "NodeB-Studio",
		})
	})
	nodeBMux.HandleFunc("/gateway/codex/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":               true,
			"healthy":               true,
			"connected":             true,
			"state":                 "ready",
			"takeoverState":         "attached",
			"pendingApprovalsCount": 1,
			"activeTurnsCount":      1,
		})
	})
	nodeBMux.HandleFunc("/gateway/codex/threads", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"threads": []map[string]any{
				{
					"id":                 "thr_b_1",
					"cascadeId":          "cx_thr_b_1",
					"name":               "Node B Active Session",
					"cwd":                "/repo/node-b",
					"updatedAt":          1700000050,
					"isRunning":          true,
					"hasPendingApproval": true,
				},
			},
		})
	})
	nodeBMux.HandleFunc("/gateway/codex/threads/thr_b_1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"thread": map[string]any{
				"id":                 "thr_b_1",
				"cascadeId":          "cx_thr_b_1",
				"name":               "Node B Active Session",
				"cwd":                "/repo/node-b",
				"isRunning":          true,
				"hasPendingApproval": true,
				"pendingApprovals": []map[string]any{
					{
						"approvalKey": apprKeyB,
						"kind":        "command",
						"threadId":    "thr_b_1",
						"cascadeId":   "cx_thr_b_1",
						"turnId":      "turn_1",
						"itemId":      "item_1",
						"command":     "go test ./...",
					},
				},
			},
		})
	})
	nodeBMux.HandleFunc("/gateway/codex/threads/thr_b_1/turns", func(w http.ResponseWriter, _ *http.Request) {
		nodeBTurns.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"turn": map[string]any{"id": "turn_2", "status": "inProgress"},
		})
	})
	nodeBMux.HandleFunc("/gateway/codex/approvals/"+apprKeyB, func(w http.ResponseWriter, r *http.Request) {
		nodeBApprovals.Add(1)
		var body struct {
			Decision string `json:"decision"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		nodeBMu.Lock()
		nodeBLastDec = body.Decision
		nodeBMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"approvalKey": apprKeyB,
			"status":      "submitting",
		})
	})
	nodeBMux.HandleFunc("/api/v1/attachments", func(w http.ResponseWriter, _ *http.Request) {
		nodeBAttachments.Add(1)
		writeJSON(w, http.StatusOK, proxy.Attachment{ID: "att-b", Name: "b.png", Path: "/node-b/b.png"})
	})
	nodeBMux.HandleFunc("/gateway/codex/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, uErr := hubWSUpgrader.Upgrade(w, r, nil)
		if uErr != nil {
			return
		}
		defer ws.Close()
		_ = ws.WriteJSON(map[string]any{
			"type": "hello",
			"ts":   time.Now().UnixMilli(),
			"status": map[string]any{
				"enabled":               true,
				"healthy":               true,
				"connected":             true,
				"pendingApprovalsCount": 1,
			},
			"pendingApprovals": []map[string]any{
				{
					"approvalKey": apprKeyB,
					"kind":        "command",
					"threadId":    "thr_b_1",
					"cascadeId":   "cx_thr_b_1",
					"turnId":      "turn_1",
					"itemId":      "item_1",
					"command":     "go test ./...",
				},
			},
		})
		for {
			select {
			case ev, ok := <-nodeBWSFeed:
				if !ok {
					return
				}
				if err := ws.WriteJSON(ev); err != nil {
					return
				}
			case <-r.Context().Done():
				return
			}
		}
	})

	tr.register(hostB, nodeBMux)

	// Wire zero-TCP in-memory wsDialContext for Hub -> remote node WS connections
	var wsPipeWG sync.WaitGroup
	t.Cleanup(func() {
		h.Stop()
		wsPipeWG.Wait()
	})
	h.wsDialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tr.isOffline(addr) {
			return nil, errors.New("connection refused: simulated offline ws host " + addr)
		}
		targetHandler := tr.handlerFor(addr)
		if targetHandler == nil {
			return nil, errors.New("unregistered ws host " + addr)
		}
		cConn, sConn := net.Pipe()
		wsPipeWG.Add(1)
		go func() {
			defer wsPipeWG.Done()
			br := bufio.NewReader(sConn)
			req, rErr := http.ReadRequest(br)
			if rErr != nil {
				_ = sConn.Close()
				return
			}
			if req.URL.Path == "/gateway/events" {
				// Keep background Hub /gateway/events watcher quiet during test
				rw := newPipeHijackResponseWriter(sConn, br)
				ws, uErr := hubWSUpgrader.Upgrade(rw, req, nil)
				if uErr != nil {
					_ = sConn.Close()
					return
				}
				defer ws.Close()
				_ = ws.WriteJSON(hubEventsFrame{Type: "hello", Rev: 1, Desktop: "ok"})
				<-h.rootCtx.Done()
				return
			}
			rw := newPipeHijackResponseWriter(sConn, br)
			reqCtx, cancelReq := context.WithCancel(h.rootCtx)
			go func() {
				<-h.rootCtx.Done()
				cancelReq()
			}()
			targetHandler.ServeHTTP(rw, req.WithContext(reqCtx))
			cancelReq()
			_ = sConn.Close()
		}()
		return cConn, nil
	}

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-b",
		Name:           "NodeB-Studio",
		BaseURL:        baseURLB,
		Token:          "tok-node-b",
		EnabledEngines: []string{"chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode node-b: %v", err)
	}
	h.ProbeAllNodes(context.Background())

	wrapped := h.WrapHandler(localMux)

	// 1. Aggregated GET /gateway/codex/threads returns both Node A and Node B threads tagged with nodeId
	recList := httptest.NewRecorder()
	wrapped.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=50", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/threads = %d: %s", recList.Code, recList.Body.String())
	}
	var listData struct {
		Threads []struct {
			ID       string `json:"id"`
			NodeID   string `json:"nodeId"`
			NodeName string `json:"nodeName"`
		} `json:"threads"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listData); err != nil {
		t.Fatalf("decode threads: %v", err)
	}
	if len(listData.Threads) != 2 {
		t.Fatalf("C16: expected 2 aggregated Codex threads across Node A + Node B, got %d: %s",
			len(listData.Threads), recList.Body.String())
	}
	byThreadNode := make(map[string]string)
	for _, item := range listData.Threads {
		byThreadNode[item.ID] = item.NodeID
	}
	if byThreadNode["thr_a_1"] != LocalNodeID || byThreadNode["thr_b_1"] != "node-b" {
		t.Fatalf("C16: expected nodeId mapping {thr_a_1:local, thr_b_1:node-b}, got %+v", byThreadNode)
	}

	// 2. Aggregated GET /gateway/codex/status includes Node B's pending approval & active turn counts
	recSt := httptest.NewRecorder()
	wrapped.ServeHTTP(recSt, httptest.NewRequest(http.MethodGet, "/gateway/codex/status", nil))
	if recSt.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/status = %d: %s", recSt.Code, recSt.Body.String())
	}
	var stData struct {
		PendingApprovalsCount int `json:"pendingApprovalsCount"`
		ActiveTurnsCount      int `json:"activeTurnsCount"`
	}
	_ = json.Unmarshal(recSt.Body.Bytes(), &stData)
	if stData.PendingApprovalsCount != 1 || stData.ActiveTurnsCount != 1 {
		t.Fatalf("C16: expected aggregated pendingApprovalsCount=1 activeTurnsCount=1, got %+v (%s)",
			stData, recSt.Body.String())
	}

	// 3. GET /gateway/codex/threads/thr_b_1 routes to Node B, tags thread & pendingApprovals with nodeId="node-b",
	// and indexes approvalKey -> node-b without touching Node A
	recDetail := httptest.NewRecorder()
	wrapped.ServeHTTP(recDetail, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/thr_b_1", nil))
	if recDetail.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/threads/thr_b_1 = %d: %s", recDetail.Code, recDetail.Body.String())
	}
	if nodeADetailThrB.Load() != 0 {
		t.Fatalf("C16: Node A received %d detail requests for Node B thread thr_b_1, want 0", nodeADetailThrB.Load())
	}
	var detailData struct {
		Thread struct {
			ID               string `json:"id"`
			NodeID           string `json:"nodeId"`
			PendingApprovals []struct {
				ApprovalKey string `json:"approvalKey"`
				NodeID      string `json:"nodeId"`
			} `json:"pendingApprovals"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(recDetail.Body.Bytes(), &detailData); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detailData.Thread.NodeID != "node-b" || len(detailData.Thread.PendingApprovals) != 1 || detailData.Thread.PendingApprovals[0].NodeID != "node-b" {
		t.Fatalf("C16: expected thread & pendingApprovals tagged with nodeId=node-b, got %+v", detailData.Thread)
	}

	// 4. Scoped WebSocket /gateway/codex/ws?node=node-b bridges directly to Node B and tags events with nodeId="node-b"
	wsConn, wsCode, closeWS := dialInMemoryHubHTTPWS(t, wrapped, "/gateway/codex/ws?node=node-b")
	if wsConn == nil || wsCode != http.StatusSwitchingProtocols {
		t.Fatalf("C16: expected WS upgrade 101 for /gateway/codex/ws?node=node-b, got code=%d", wsCode)
	}
	var helloFrame map[string]any
	_ = wsConn.SetReadDeadline(time.Now().Add(1 * time.Second))
	if err := wsConn.ReadJSON(&helloFrame); err != nil {
		closeWS()
		t.Fatalf("C16: failed reading hello from /gateway/codex/ws?node=node-b: %v", err)
	}
	if helloFrame["nodeId"] != "node-b" {
		closeWS()
		t.Fatalf("C16: expected hello frame nodeId=node-b, got %+v", helloFrame)
	}
	nodeBWSFeed <- map[string]any{
		"type":     "delta",
		"ts":       time.Now().UnixMilli(),
		"threadId": "thr_b_1",
		"turnId":   "turn_1",
		"itemId":   "msg_1",
		"delta":    "live-from-b",
	}
	var deltaFrame map[string]any
	_ = wsConn.SetReadDeadline(time.Now().Add(1 * time.Second))
	if err := wsConn.ReadJSON(&deltaFrame); err != nil || deltaFrame["delta"] != "live-from-b" || deltaFrame["nodeId"] != "node-b" {
		closeWS()
		t.Fatalf("C16: expected delta frame from node-b, got err=%v frame=%+v", err, deltaFrame)
	}
	closeWS()

	// 5. Switch Hub's active filter (default node) to Node A ("local"), then submit Node B's approval
	// BOTH with explicit ?node=node-b AND without ?node= (via approvalIndex): ONLY Node B must receive it (Node A == 0)!
	recFilter := httptest.NewRecorder()
	wrapped.ServeHTTP(recFilter, httptest.NewRequest(http.MethodPost, "/gateway/hub/filter", strings.NewReader(`{"node_id":"local"}`)))
	if recFilter.Code != http.StatusOK {
		t.Fatalf("set filter local = %d: %s", recFilter.Code, recFilter.Body.String())
	}

	recApprExplicit := httptest.NewRecorder()
	wrapped.ServeHTTP(recApprExplicit, httptest.NewRequest(
		http.MethodPost,
		"/gateway/codex/approvals/"+apprKeyB+"?node=node-b",
		strings.NewReader(`{"decision":"accept"}`),
	))
	if recApprExplicit.Code != http.StatusOK || nodeBApprovals.Load() != 1 || nodeAApprovals.Load() != 0 {
		t.Fatalf("C16: explicit ?node=node-b approval failed: code=%d nodeB=%d nodeA=%d body=%s",
			recApprExplicit.Code, nodeBApprovals.Load(), nodeAApprovals.Load(), recApprExplicit.Body.String())
	}

	recApprIndexed := httptest.NewRecorder()
	wrapped.ServeHTTP(recApprIndexed, httptest.NewRequest(
		http.MethodPost,
		"/gateway/codex/approvals/"+apprKeyB,
		strings.NewReader(`{"decision":"decline"}`),
	))
	if recApprIndexed.Code != http.StatusOK || nodeBApprovals.Load() != 2 || nodeAApprovals.Load() != 0 {
		t.Fatalf("C16: indexed approval without ?node= after switching default node to A misrouted! code=%d nodeB=%d nodeA=%d body=%s",
			recApprIndexed.Code, nodeBApprovals.Load(), nodeAApprovals.Load(), recApprIndexed.Body.String())
	}
	nodeBMu.Lock()
	gotLastDec := nodeBLastDec
	nodeBMu.Unlock()
	if gotLastDec != "decline" {
		t.Fatalf("C16: expected node B to receive decision=decline, got %q", gotLastDec)
	}

	// 6. Attachment upload with ?node=node-b routes strictly to Node B (Node A == 0)
	attReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments?node=node-b", strings.NewReader("png-bytes"))
	attReq.Header.Set("X-File-Name", "b.png")
	recAtt := httptest.NewRecorder()
	wrapped.ServeHTTP(recAtt, attReq)
	if recAtt.Code != http.StatusOK || nodeBAttachments.Load() != 1 || nodeAAttachments.Load() != 0 {
		t.Fatalf("C16: attachment ?node=node-b misrouted: code=%d nodeB=%d nodeA=%d",
			recAtt.Code, nodeBAttachments.Load(), nodeAAttachments.Load())
	}

	// 7. Unknown node -> 404 (Node A receives 0 calls)
	for _, p := range []string{
		"/gateway/codex/threads/thr_b_1?node=ghost",
		"/gateway/codex/approvals/" + apprKeyB + "?node=ghost",
	} {
		method := http.MethodGet
		var body io.Reader
		if strings.Contains(p, "/approvals/") {
			method = http.MethodPost
			body = strings.NewReader(`{"decision":"accept"}`)
		}
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, httptest.NewRequest(method, p, body))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("C16: %s %s expected 404 for unknown node, got %d (%s)", method, p, rec.Code, rec.Body.String())
		}
	}
	_, ghostWSCode, closeGhostWS := dialInMemoryHubHTTPWS(t, wrapped, "/gateway/codex/ws?node=ghost")
	closeGhostWS()
	if ghostWSCode != http.StatusNotFound {
		t.Fatalf("C16: /gateway/codex/ws?node=ghost expected 404, got %d", ghostWSCode)
	}

	// 8. Node B goes offline -> 503 Service Unavailable on detail, approval, turns, attachment, and WS (Node A receives 0 calls!)
	tr.setOffline(hostB, true)
	for _, tc := range []struct {
		method string
		url    string
		body   string
	}{
		{http.MethodGet, "/gateway/codex/threads/thr_b_1?node=node-b", ""},
		{http.MethodPost, "/gateway/codex/approvals/" + apprKeyB + "?node=node-b", `{"decision":"accept"}`},
		{http.MethodPost, "/gateway/codex/approvals/" + apprKeyB, `{"decision":"accept"}`},
		{http.MethodPost, "/gateway/codex/threads/thr_b_1/turns?node=node-b", `{"prompt":"hi"}`},
		{http.MethodPost, "/api/v1/attachments?node=node-b", "raw-bytes"},
	} {
		var rdr io.Reader
		if tc.body != "" {
			rdr = strings.NewReader(tc.body)
		}
		req := httptest.NewRequest(tc.method, tc.url, rdr)
		if strings.HasPrefix(tc.url, "/api/v1/attachments") {
			req.Header.Set("X-File-Name", "offline.png")
		}
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("C16: offline node-b %s %s expected 503, got %d (%s)", tc.method, tc.url, rec.Code, rec.Body.String())
		}
	}
	_, offWSCode, closeOffWS := dialInMemoryHubHTTPWS(t, wrapped, "/gateway/codex/ws?node=node-b")
	closeOffWS()
	if offWSCode != http.StatusServiceUnavailable {
		t.Fatalf("C16: offline node-b /gateway/codex/ws?node=node-b expected 503, got %d", offWSCode)
	}
	if nodeAApprovals.Load() != 0 || nodeADetailThrB.Load() != 0 || nodeAAttachments.Load() != 0 {
		t.Fatalf("C16: Node A must NEVER receive fallback traffic for Node B! approvals=%d detail=%d att=%d",
			nodeAApprovals.Load(), nodeADetailThrB.Load(), nodeAAttachments.Load())
	}
}
