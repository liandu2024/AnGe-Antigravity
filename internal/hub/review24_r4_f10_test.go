package hub

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
)

func TestReview24R4_F10_HubPreUpgradeResyncReplacesNodeApprovals(t *testing.T) {
	h, tr, _ := buildReview23R3Hub(t, true)
	const chost = "192.168.250.53:58900"
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-c",
		Name:           "NodeC",
		BaseURL:        "http://" + chost,
		Token:          "fake-c",
		EnabledEngines: []string{"chatgpt"},
		Enabled:        true,
		Static:         true,
	}); err != nil {
		t.Fatal(err)
	}

	bCleared := make(chan struct{})
	cTriggerResync := make(chan struct{})

	for _, host := range []string{review23R3HostB, chost} {
		host := host
		tr.register(host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/gateway/codex/status" {
				_, _ = io.WriteString(w, `{"enabled":true,"healthy":true}`)
				return
			}
			ws, err := hubWSUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()

			if host == review23R3HostB {
				_ = ws.WriteJSON(map[string]any{
					"type":             "hello",
					"pendingApprovals": []any{map[string]any{"threadId": "t", "approvalKey": "B"}},
				})
				_ = ws.WriteJSON(map[string]any{
					"type":             "resync_required",
					"pendingApprovals": []any{},
				})
				close(bCleared)
			} else {
				select {
				case <-bCleared:
				case <-h.rootCtx.Done():
					return
				}
				time.Sleep(35 * time.Millisecond)
				list := []any{map[string]any{"threadId": "t", "approvalKey": "C"}}
				_ = ws.WriteJSON(map[string]any{
					"type":             "hello",
					"pendingApprovals": list,
				})
				select {
				case <-cTriggerResync:
				case <-h.rootCtx.Done():
					return
				}
				_ = ws.WriteJSON(map[string]any{
					"type":             "resync_required",
					"pendingApprovals": list,
				})
			}
			<-h.rootCtx.Done()
		}))
	}

	h.wsDialContext = func(_ context.Context, _, addr string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			br := bufio.NewReader(b)
			req, err := http.ReadRequest(br)
			if err != nil {
				return
			}
			tr.handlerFor(addr).ServeHTTP(newPipeHijackResponseWriter(b, br), req.WithContext(h.rootCtx))
		}()
		return a, nil
	}

	ws, code, closeWS := dialInMemoryHubHTTPWS(t, h.WrapHandler(http.NotFoundHandler()), "/gateway/codex/ws")
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("WS status = %d, want 101", code)
	}
	defer closeWS()

	readFrame := func() (string, string, []string) {
		var f struct {
			Type    string `json:"type"`
			NodeID  string `json:"nodeId"`
			Pending []struct {
				Key string `json:"approvalKey"`
			} `json:"pendingApprovals"`
		}
		_ = ws.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		if err := ws.ReadJSON(&f); err != nil {
			t.Fatalf("ReadJSON: %v", err)
		}
		keys := make([]string, 0, len(f.Pending))
		for _, p := range f.Pending {
			keys = append(keys, p.Key)
		}
		return f.Type, f.NodeID, keys
	}

	if typ, _, keys := readFrame(); typ != "hello" {
		t.Fatalf("first frame = %q, want hello", typ)
	} else {
		for _, k := range keys {
			if k == "B" {
				t.Fatalf("pre-upgrade cleared B leaked into initial hello: %v", keys)
			}
		}
	}

	close(cTriggerResync)
	sawNodeCResync := false
	for i := 0; i < 8; i++ {
		typ, nid, keys := readFrame()
		if typ == "resync_required" && nid == "node-c" {
			sawNodeCResync = true
			if len(keys) != 1 || keys[0] != "C" {
				t.Fatalf("resync_required for node-c resurrected B or lost C: got %v, want [C]", keys)
			}
			break
		}
	}
	if !sawNodeCResync {
		t.Fatal("did not observe resync_required for node-c")
	}
}

func TestReview24R4_F10_HubRealNodeWSAndPushCrossChannelDedup(t *testing.T) {
	h, tr, b := buildReview23R3Hub(t, true)
	const hubHost = "192.168.250.17:58900"
	tr.register(hubHost, h.WrapHandler(http.NotFoundHandler()))

	a, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         b.Name,
		HTTPPort:         58900,
		AdvertiseBaseURL: b.BaseURL,
		HubURL:           "http://" + hubHost,
		HubSecret:        "test-only",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.creds.NodeID = b.ID
	a.creds.NodeName = b.Name
	a.hubURL = "http://" + hubHost
	a.nodeToken = b.Token
	a.joined = true
	a.mu.Unlock()
	a.client = &http.Client{Transport: tr}

	n := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &nodePushRelaySender{agent: a})
	p := new(proxy.Proxy)
	n.SetWebAlertEventSink(func(ev notifier.WebAlertEvent) {
		if ev.Forwarded {
			return
		}
		al := p.EnrichAlert(ev.Kind, ev.CascadeID, ev.Title, ev.Body)
		p.BroadcastAlertEventWithMeta(al)
	})

	ws, code, closeWS := dialInMemoryHubHTTPWS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Origin")
		r.Header.Set(HeaderHubForwarded, "1")
		p.HandleEvents(w, r)
	}), "/gateway/events")
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("node /gateway/events status = %d", code)
	}
	defer closeWS()

	readFrame := func() hubEventsFrame {
		var f hubEventsFrame
		_ = ws.SetReadDeadline(time.Now().Add(time.Second))
		if err := ws.ReadJSON(&f); err != nil {
			t.Fatalf("ReadJSON: %v", err)
		}
		return f
	}
	if readFrame().Type != "hello" {
		t.Fatal("missing hello")
	}

	sub, unsub := h.events.subscribe()
	defer unsub()

	for _, id := range []string{"one", "two"} {
		if err := n.NotifyEngineTaskEvent(notifier.EngineTaskNotification{
			Engine:      "chatgpt",
			Kind:        "action",
			RawThreadID: "same",
			Summary:     "Approve",
			DedupSuffix: id,
		}); err != nil {
			t.Fatalf("NotifyEngineTaskEvent(%s): %v", id, err)
		}
		frame := readFrame()
		if frame.Type != "alert" || frame.Alert == nil {
			t.Fatalf("unexpected WS frame: %+v", frame)
		}
		h.reconcileRemoteWatcherFrame(b, frame)
	}

	var gotIDs []string
	for len(sub.alerts) > 0 {
		gotIDs = append(gotIDs, (<-sub.alerts).EventID)
	}
	if len(gotIDs) != 2 || gotIDs[0] != "one" || gotIDs[1] != "two" {
		t.Fatalf("Hub alerts = %q, want [\"one\" \"two\"]", gotIDs)
	}
}
