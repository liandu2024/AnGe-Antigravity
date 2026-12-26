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

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

type review23PushCaptureSender struct {
	mu       sync.Mutex
	payloads []notifier.PushPayload
}

func (s *review23PushCaptureSender) Send(_ context.Context, p notifier.PushPayload) error {
	s.mu.Lock()
	s.payloads = append(s.payloads, p)
	s.mu.Unlock()
	return nil
}

func (s *review23PushCaptureSender) Snapshot() []notifier.PushPayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]notifier.PushPayload, len(s.payloads))
	copy(out, s.payloads)
	return out
}

func review23TestBaseURL(host string) string {
	return (&url.URL{Scheme: "http", Host: host}).String()
}

func TestReview23_H02_C13_DistinctEventIDsAndNoForwardedEcho(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("same_text_distinct_event_ids_1_2_1_emit_two_alerts_on_hub_and_node", func(t *testing.T) {
		hubInstance, err := NewHub(Options{
			HubID:            "hub-r23-distinct",
			HubName:          "HeadlessHub",
			Headless:         true,
			DataDir:          t.TempDir(),
			Secret:           "r23-secret",
			DisableDiscovery: true,
		})
		if err != nil {
			t.Fatalf("NewHub: %v", err)
		}
		defer hubInstance.Stop()

		const hostNodeB = "192.168.250.31:58900"
		const hostHub = "192.168.250.10:58900"

		nodeCfg, err := hubInstance.Store().UpsertNode(NodeConfig{
			ID:             "node-b",
			Name:           "Node B",
			BaseURL:        review23TestBaseURL(hostNodeB),
			Token:          "tok-node-b-r23",
			EnabledEngines: []string{"chatgpt"},
			Static:         true,
			Enabled:        true,
		})
		if err != nil {
			t.Fatalf("UpsertNode: %v", err)
		}

		hubHandler := hubInstance.WrapHandler(http.NewServeMux())
		sub, unsub := hubInstance.events.subscribe()
		defer unsub()

		// Wire Node B's NodeAgent + Notifier in-memory -> Hub POST /api/v1/hub/internal/event (zero TCP ports).
		nodeAgent, err := NewNodeAgent(NodeAgentOptions{
			DataDir:          t.TempDir(),
			NodeName:         "Node B",
			HTTPPort:         58900,
			AdvertiseBaseURL: review23TestBaseURL(hostNodeB),
			HubURL:           review23TestBaseURL(hostHub),
			HubSecret:        "r23-secret",
			DisableDiscovery: true,
		})
		if err != nil {
			t.Fatalf("NewNodeAgent: %v", err)
		}
		nodeAgent.mu.Lock()
		nodeAgent.creds.NodeID = nodeCfg.ID
		nodeAgent.creds.NodeName = nodeCfg.Name
		nodeAgent.hubURL = review23TestBaseURL(hostHub)
		nodeAgent.nodeToken = nodeCfg.Token
		nodeAgent.joined = true
		nodeAgent.mu.Unlock()

		nodeAgent.client = &http.Client{
			Transport: roundTripFuncR23(func(req *http.Request) (*http.Response, error) {
				var bodyBytes []byte
				if req.Body != nil {
					bodyBytes, _ = io.ReadAll(req.Body)
					_ = req.Body.Close()
				}
				cloned := req.Clone(req.Context())
				cloned.RemoteAddr = "192.168.250.31:54123"
				cloned.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				cloned.ContentLength = int64(len(bodyBytes))
				rec := httptest.NewRecorder()
				hubHandler.ServeHTTP(rec, cloned)
				resp := rec.Result()
				resp.Request = req
				return resp, nil
			}),
		}

		nodeSender := &review23PushCaptureSender{}
		nodeNotif := notifier.NewNotifierWithSender(config.NotificationConfig{
			Enabled:       true,
			SoundAction:   "default",
			SoundComplete: "complete",
		}, nodeSender)
		nodeAgent.opts.Notifier = nodeNotif
		nodeAgent.ensureHubRelayEnabled()

		var localWebAlerts atomic.Int32
		nodeNotif.SetWebAlertSink(func(_, _, _, _ string) {
			localWebAlerts.Add(1)
		})

		// Dispatch identical text with business event IDs: 1, 2, 1.
		for _, suffix := range []string{"approval-1", "approval-2", "approval-1"} {
			if err := nodeNotif.NotifyEngineTaskEvent(notifier.EngineTaskNotification{
				Engine:       "chatgpt",
				Kind:         "action",
				RawThreadID:  "thr_same",
				SessionTitle: "Deploy",
				Summary:      "run cargo test --workspace",
				DedupSuffix:  suffix,
			}); err != nil {
				t.Fatalf("NotifyEngineTaskEvent(%s): %v", suffix, err)
			}
		}

		if got := localWebAlerts.Load(); got != 2 {
			t.Fatalf("expected 2 local web alerts for IDs [1, 2, 1], got %d", got)
		}
		if got := len(sub.alerts); got != 2 {
			t.Fatalf("H02/C13: expected 2 Hub WS alerts for same-text distinct event IDs [approval-1, approval-2, approval-1], got %d", got)
		}
	})

	t.Run("non_headless_hub_forwarded_remote_push_preserves_source_and_never_echoes_local_alert", func(t *testing.T) {
		extSender := &review23PushCaptureSender{}
		hubNotif := notifier.NewNotifierWithSender(config.NotificationConfig{
			Enabled:       true,
			SoundAction:   "default",
			SoundComplete: "complete",
		}, extSender)
		hubNotif.SetGatewayIdentity("gw-hub-1", "Office Hub")

		hubInstance, err := NewHub(Options{
			HubID:            "gw-hub-1",
			HubName:          "Office Hub",
			Headless:         false,
			DataDir:          t.TempDir(),
			Secret:           "r23-secret",
			DisableDiscovery: true,
			Notifier:         hubNotif,
			Inspector:        &stubInspector{healthy: true, port: 43111},
		})
		if err != nil {
			t.Fatalf("NewHub: %v", err)
		}
		defer hubInstance.Stop()

		// Production non-headless Hub callback bridge (mirroring cmd/gateway/main.go).
		var localEmitted atomic.Int32
		hubNotif.SetWebAlertEventSink(func(ev notifier.WebAlertEvent) {
			if ev.Forwarded {
				return
			}
			localEmitted.Add(1)
			hubInstance.EmitAlertWithID(LocalNodeID, ev.Kind, ev.CascadeID, ev.EventID, ev.Title, ev.Body, "", "", "", 0)
		})

		nodeCfg, err := hubInstance.Store().UpsertNode(NodeConfig{
			ID:             "node-b",
			Name:           "Node B",
			BaseURL:        review23TestBaseURL("192.168.250.32:58900"),
			Token:          "tok-node-b-nonheadless",
			EnabledEngines: []string{"chatgpt"},
			Static:         true,
			Enabled:        true,
		})
		if err != nil {
			t.Fatalf("UpsertNode: %v", err)
		}

		sub, unsub := hubInstance.events.subscribe()
		defer unsub()

		hubHandler := hubInstance.WrapHandler(http.NewServeMux())
		rawEv, _ := json.Marshal(NodeEventPayload{
			Type:      "push",
			NodeID:    nodeCfg.ID,
			NodeName:  nodeCfg.Name,
			Category:  "antigravity_action",
			CascadeID: "cx_thr_remote_1",
			Title:     "[ChatGPT · Codex] 等待审批确认",
			Body:      "go test ./...",
			URL:       "/chatgpt?thread=thr_remote_1",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", bytes.NewReader(rawEv))
		req.RemoteAddr = "192.168.250.32:55100"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderHubToken, nodeCfg.Token)
		rec := httptest.NewRecorder()
		hubHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /api/v1/hub/internal/event = %d: %s", rec.Code, rec.Body.String())
		}

		// Wait for external sender delivery via DispatchForwardedPush.
		deadline := time.Now().Add(1 * time.Second)
		for time.Now().Before(deadline) && len(extSender.Snapshot()) == 0 {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(40 * time.Millisecond)

		delivered := extSender.Snapshot()
		if len(delivered) != 1 {
			t.Fatalf("expected 1 external push dispatched on Hub, got %d", len(delivered))
		}
		if !strings.Contains(delivered[0].URL, "node=node-b") || !strings.Contains(delivered[0].URL, "gw=gw-hub-1") {
			t.Fatalf("expected forwarded push URL to preserve node=node-b and gw=gw-hub-1, got %q", delivered[0].URL)
		}
		if got := localEmitted.Load(); got != 0 {
			t.Fatalf("H02/C13: DispatchForwardedPush triggered local EmitAlertWithID %d times, want 0", got)
		}
		if got := len(sub.alerts); got != 1 {
			t.Fatalf("H02/C13: expected WS queued == 1 on non-headless Hub, got %d", got)
		}
	})
}

func TestReview23_H03_RemoteWatcherDecouplesSeenRevFromNotifiedListRev(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-r23-h03",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "r23-h03-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	node, err := h.Store().UpsertNode(NodeConfig{
		ID:      "node-b",
		Name:    "Node B",
		BaseURL: review23TestBaseURL("192.168.250.33:58900"),
		Token:   "tok-h03",
		Static:  true,
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	rev0 := h.events.currentRev()
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "hello", Rev: 10, Desktop: "ok"})
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{
		Type:  "drafts_changed",
		Rev:   11,
		Draft: &proxy.DraftChangeEvent{ScopeKey: "c:cas-h03", UpdatedAtMs: 100},
	})
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "changed", Rev: 11})
	// Reconnect hello + heartbeat at the same list revision 11 must NOT bump a second time.
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "hello", Rev: 11, Desktop: "ok"})
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "beat", Rev: 11, Desktop: "ok"})

	if delta := h.events.currentRev() - rev0; delta != 1 {
		t.Fatalf("H03: hello(10)->drafts_changed(11)->changed(11)->hello(11)->beat(11) produced hub rev delta=%d, want 1", delta)
	}

	// Alert and beat carrying a higher frame rev must NOT swallow the subsequent changed(12).
	rev1 := h.events.currentRev()
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{
		Type:  "alert",
		Rev:   12,
		Alert: &hubAlertPayload{Kind: "action", CascadeID: "cas-h03", Title: "Approve", Body: "cmd"},
	})
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "beat", Rev: 12, Desktop: "ok"})
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "changed", Rev: 12})
	if delta := h.events.currentRev() - rev1; delta != 1 {
		t.Fatalf("H03: alert(12)->beat(12)->changed(12) produced hub rev delta=%d, want 1", delta)
	}

	// Reconnect hello after missed list advance (12 -> 15) must bump once.
	rev2 := h.events.currentRev()
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "hello", Rev: 15, Desktop: "ok"})
	if delta := h.events.currentRev() - rev2; delta != 1 {
		t.Fatalf("H03: reconnect hello(15) after 12 produced hub rev delta=%d, want 1", delta)
	}

	// Remote node restart rollback (15 -> 1) on reconnect hello must also bump once.
	rev3 := h.events.currentRev()
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "hello", Rev: 1, Desktop: "ok"})
	if delta := h.events.currentRev() - rev3; delta != 1 {
		t.Fatalf("H03: reconnect hello(1) rollback from 15 produced hub rev delta=%d, want 1", delta)
	}
}

func TestReview23_C16_LargeResponseGuard16MiBBoundary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	const maxLimit = 16 << 20 // 16,777,216 bytes

	buildExactSizedThreadJSON := func(targetLen int) []byte {
		prefix := `{"thread":{"id":"thr_big","cascadeId":"cx_thr_big","blob":"`
		suffix := `"}}`
		fillLen := targetLen - len(prefix) - len(suffix)
		if fillLen < 0 {
			t.Fatalf("targetLen %d too small", targetLen)
		}
		var buf bytes.Buffer
		buf.Grow(targetLen)
		buf.WriteString(prefix)
		buf.Write(bytes.Repeat([]byte{'a'}, fillLen))
		buf.WriteString(suffix)
		return buf.Bytes()
	}

	bodyUnder := buildExactSizedThreadJSON(maxLimit - 1)
	bodyExact := buildExactSizedThreadJSON(maxLimit)
	bodyOver1 := buildExactSizedThreadJSON(maxLimit + 1)
	bodyOver17M := buildExactSizedThreadJSON(17 << 20)

	h, err := NewHub(Options{
		HubID:            "hub-r23-large",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "r23-large-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	const hostB = "192.168.250.41:58900"
	tr := newC16InMemTransport()
	nodeMux := http.NewServeMux()
	nodeMux.HandleFunc("/gateway/codex/threads/under", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bodyUnder)
	})
	nodeMux.HandleFunc("/gateway/codex/threads/exact", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bodyExact)
	})
	nodeMux.HandleFunc("/gateway/codex/threads/over1", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bodyOver1)
	})
	nodeMux.HandleFunc("/gateway/codex/threads/over17m", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bodyOver17M)
	})
	tr.register(hostB, nodeMux)
	h.probeClient.Transport = tr
	h.listClient.Transport = tr
	h.rpcClient.Transport = tr
	h.streamClient.Transport = tr

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-b",
		Name:           "Node B",
		BaseURL:        review23TestBaseURL(hostB),
		Token:          "tok-large",
		EnabledEngines: []string{"chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	wrapped := h.WrapHandler(http.NewServeMux())

	for _, name := range []string{"under", "exact"} {
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/"+name+"?node=node-b", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("C16 %s (<=16MiB): status = %d, want 200", name, rec.Code)
		}
		if !json.Valid(rec.Body.Bytes()) {
			t.Fatalf("C16 %s (<=16MiB): response is not valid JSON (len=%d)", name, rec.Body.Len())
		}
		var env struct {
			Thread struct {
				NodeID string `json:"nodeId"`
			} `json:"thread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Thread.NodeID != "node-b" {
			t.Fatalf("C16 %s (<=16MiB): expected stamped thread.nodeId=node-b, err=%v nodeId=%q", name, err, env.Thread.NodeID)
		}
	}

	for _, name := range []string{"over1", "over17m"} {
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/"+name+"?node=node-b", nil))
		if rec.Code == http.StatusOK {
			t.Fatalf("C16 %s (>16MiB): returned HTTP 200 (validJSON=%t, len=%d), MUST reject with structured 502/413 instead of truncated 200",
				name, json.Valid(rec.Body.Bytes()), rec.Body.Len())
		}
		if rec.Code != http.StatusBadGateway && rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("C16 %s (>16MiB): status = %d, want 502 or 413 (%s)", name, rec.Code, rec.Body.String())
		}
		var errEnv map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &errEnv); err != nil {
			t.Fatalf("C16 %s (>16MiB): error body must be valid JSON, got %q", name, rec.Body.String())
		}
		if errEnv["error"] != "upstream_response_too_large" {
			t.Fatalf("C16 %s (>16MiB): error = %v, want upstream_response_too_large (%s)", name, errEnv["error"], rec.Body.String())
		}
	}
}

func TestReview23_C16_AggregatedCodexWSSlowHelloAndPerNodeReconnect(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-r23-slowws",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "r23-slowws-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	const (
		hostSlow = "192.168.250.51:58900"
		hostFast = "192.168.250.52:58900"
	)
	tr := newC16InMemTransport()

	var (
		slowDials      atomic.Int32
		fastDials      atomic.Int32
		slowHelloWrite = make(chan error, 2)
		dropFastCh     = make(chan struct{})
	)

	slowMux := http.NewServeMux()
	slowMux.HandleFunc("/gateway/codex/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":               true,
			"healthy":               true,
			"connected":             true,
			"pendingApprovalsCount": 1,
		})
	})
	slowMux.HandleFunc("/gateway/codex/ws", func(w http.ResponseWriter, r *http.Request) {
		slowDials.Add(1)
		ws, uErr := hubWSUpgrader.Upgrade(w, r, nil)
		if uErr != nil {
			return
		}
		defer ws.Close()
		select {
		case <-time.After(450 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_ = ws.SetWriteDeadline(time.Now().Add(400 * time.Millisecond))
		wErr := ws.WriteJSON(map[string]any{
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
					"approvalKey": "late-approval",
					"threadId":    "thr_slow",
					"cascadeId":   "cx_thr_slow",
					"kind":        "command",
				},
			},
		})
		select {
		case slowHelloWrite <- wErr:
		default:
		}
		<-r.Context().Done()
	})

	fastMux := http.NewServeMux()
	fastMux.HandleFunc("/gateway/codex/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":               true,
			"healthy":               true,
			"connected":             true,
			"pendingApprovalsCount": 1,
		})
	})
	fastMux.HandleFunc("/gateway/codex/ws", func(w http.ResponseWriter, r *http.Request) {
		dialNum := fastDials.Add(1)
		ws, uErr := hubWSUpgrader.Upgrade(w, r, nil)
		if uErr != nil {
			return
		}
		defer ws.Close()

		apprKey := "early-approval"
		if dialNum >= 2 {
			apprKey = "reconnected-approval"
		}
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
					"approvalKey": apprKey,
					"threadId":    "thr_fast",
					"cascadeId":   "cx_thr_fast",
					"kind":        "command",
				},
			},
		})

		if dialNum == 1 {
			select {
			case <-time.After(650 * time.Millisecond):
				_ = ws.WriteJSON(map[string]any{
					"type":     "threads_changed",
					"threadId": "thr_fast",
				})
			case <-r.Context().Done():
				return
			}
			select {
			case <-dropFastCh:
				return
			case <-r.Context().Done():
				return
			}
		}
		<-r.Context().Done()
	})

	tr.register(hostSlow, slowMux)
	tr.register(hostFast, fastMux)
	h.probeClient.Transport = tr
	h.listClient.Transport = tr
	h.rpcClient.Transport = tr
	h.streamClient.Transport = tr

	var wsPipeWG sync.WaitGroup
	t.Cleanup(func() {
		h.Stop()
		wsPipeWG.Wait()
	})
	h.wsDialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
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
		ID:             "node-slow",
		Name:           "Node Slow",
		BaseURL:        review23TestBaseURL(hostSlow),
		Token:          "tok-slow",
		EnabledEngines: []string{"chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode slow: %v", err)
	}
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-fast",
		Name:           "Node Fast",
		BaseURL:        review23TestBaseURL(hostFast),
		Token:          "tok-fast",
		EnabledEngines: []string{"chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode fast: %v", err)
	}

	wrapped := h.WrapHandler(http.NewServeMux())
	wsConn, wsCode, closeWS := dialInMemoryHubHTTPWS(t, wrapped, "/gateway/codex/ws")
	if wsConn == nil || wsCode != http.StatusSwitchingProtocols {
		t.Fatalf("C16: /gateway/codex/ws upgrade status = %d, want 101", wsCode)
	}
	defer closeWS()

	seenEarly := false
	seenLate := false
	seenThreadsChanged := false

	inspectRaw := func(raw []byte) {
		s := string(raw)
		if strings.Contains(s, "early-approval") {
			seenEarly = true
		}
		if strings.Contains(s, "late-approval") {
			seenLate = true
		}
		if strings.Contains(s, `"threads_changed"`) {
			seenThreadsChanged = true
		}
	}

	deadline := time.Now().Add(1800 * time.Millisecond)
	for time.Now().Before(deadline) && (!seenEarly || !seenLate || !seenThreadsChanged) {
		_ = wsConn.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
		_, raw, rErr := wsConn.ReadMessage()
		if rErr != nil {
			break
		}
		inspectRaw(raw)
	}

	select {
	case wErr := <-slowHelloWrite:
		if wErr != nil {
			t.Fatalf("C16: slow node WriteJSON(hello) failed with %v (must NOT hit i/o timeout)", wErr)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("C16: timed out waiting for slow node hello write result")
	}

	if !seenEarly || !seenLate || !seenThreadsChanged {
		t.Fatalf("C16: aggregated WS lost events! seenEarly=%t seenLate=%t seenThreadsChanged=%t (slowDials=%d fastDials=%d)",
			seenEarly, seenLate, seenThreadsChanged, slowDials.Load(), fastDials.Load())
	}

	// Simulate single-node disconnect on node-fast: Hub must independently reconnect node-fast
	// and deliver reconnected-approval without disconnecting node-slow!
	close(dropFastCh)
	seenReconnected := false
	reconDeadline := time.Now().Add(1800 * time.Millisecond)
	for time.Now().Before(reconDeadline) && !seenReconnected {
		_ = wsConn.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
		_, raw, rErr := wsConn.ReadMessage()
		if rErr != nil {
			break
		}
		if strings.Contains(string(raw), "reconnected-approval") {
			seenReconnected = true
		}
	}
	if !seenReconnected {
		t.Fatalf("C16: expected node-fast to reconnect independently and surface reconnected-approval (fastDials=%d slowDials=%d)",
			fastDials.Load(), slowDials.Load())
	}
	if slowDials.Load() != 1 {
		t.Fatalf("C16: slow node should remain connected without unnecessary redial, got slowDials=%d", slowDials.Load())
	}
}

func TestReview23_H02_C13_Legacy4ArgWebAlertSinkProbesParity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("legacy_4arg_sink_on_non_headless_hub_fires_done_with_dup_false_and_ws_queued_1", func(t *testing.T) {
		notif := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, noopPushSender{})
		h, err := NewHub(Options{
			HubID:            "hub-verify",
			HubName:          "A",
			DataDir:          t.TempDir(),
			DisableDiscovery: true,
			Secret:           "fake-secret",
			Inspector:        &stubInspector{healthy: true, port: 55555},
			Notifier:         notif,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer h.Stop()

		node := NodeConfig{
			ID:             "node-b",
			Name:           "Node B",
			BaseURL:        review23TestBaseURL("192.168.250.22:58900"),
			Enabled:        true,
			Static:         true,
			EnabledEngines: []string{"chatgpt"},
			Token:          "simulated-token-b",
		}
		if _, err := h.Store().UpsertNode(node); err != nil {
			t.Fatal(err)
		}

		wrap := h.WrapHandler(http.NotFoundHandler())
		sub, unsub := h.events.subscribe()
		defer unsub()

		done := make(chan bool, 1)
		notif.SetWebAlertSink(func(kind, id, title, body string) {
			done <- h.EmitAlert(LocalNodeID, kind, id, title, body, "", "", "", 0)
		})

		payload, _ := json.Marshal(NodeEventPayload{
			Type:      "push",
			NodeID:    node.ID,
			Category:  "antigravity_action",
			CascadeID: "cx_thread",
			Title:     "Approve",
			Body:      "sample",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderHubToken, node.Token)
		rec := httptest.NewRecorder()
		wrap.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /api/v1/hub/internal/event status=%d body=%s", rec.Code, rec.Body.String())
		}

		select {
		case dup := <-done:
			if dup || len(sub.alerts) != 1 {
				t.Fatalf("expected dup == false && len(sub.alerts) == 1, got dup=%t alerts=%d", dup, len(sub.alerts))
			}
		case <-time.After(1 * time.Second):
			t.Fatal("timeout waiting for legacy 4-arg SetWebAlertSink callback on forwarded push")
		}
	})

	t.Run("legacy_4arg_sink_to_remote_watcher_ws_alert_without_event_id_emits_2_distinct_alerts", func(t *testing.T) {
		h, err := NewHub(Options{
			HubID:            "hub-verify",
			HubName:          "A",
			DataDir:          t.TempDir(),
			DisableDiscovery: true,
			Secret:           "fake-secret",
			Headless:         true,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer h.Stop()

		var n atomic.Int32
		sf := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, noopPushSender{})
		sf.SetWebAlertSink(func(kind, id, title, body string) {
			n.Add(1)
			h.reconcileRemoteWatcherFrame(
				NodeConfig{ID: "node-b", Name: "Node B"},
				hubEventsFrame{
					Type: "alert",
					Alert: &hubAlertPayload{
						Kind:      kind,
						CascadeID: id,
						Title:     title,
						Body:      body,
					},
				},
			)
		})

		sub, unsub := h.events.subscribe()
		defer unsub()

		for _, suffix := range []string{"approval-1", "approval-2", "approval-1"} {
			if err := sf.NotifyEngineTaskEvent(notifier.EngineTaskNotification{
				Engine:       "chatgpt",
				Kind:         "action",
				RawThreadID:  "thread",
				SessionTitle: "Demo",
				Summary:      "go test ./...",
				DedupSuffix:  suffix,
			}); err != nil {
				t.Fatal(err)
			}
		}

		if n.Load() != 2 || len(sub.alerts) != 2 {
			t.Fatalf("expected native sink calls == 2 && headless Hub WS alerts == 2, got n=%d alerts=%d", n.Load(), len(sub.alerts))
		}
	})
}

type roundTripFuncR23 func(*http.Request) (*http.Response, error)

func (f roundTripFuncR23) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

var _ = websocket.TextMessage
