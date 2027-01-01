package hub

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/codex"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
)

func newR3B4Hub(t *testing.T, headless bool, n *notifier.Notifier) (*Hub, *c16InMemTransport, NodeConfig) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	h, err := NewHub(Options{
		HubID:            "gw-hub",
		HubName:          "NodeA",
		Headless:         headless,
		DataDir:          t.TempDir(),
		Secret:           "r3-b4-secret",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
		Notifier:         n,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Stop)
	tr := newC16InMemTransport()
	h.probeClient.Transport = tr
	h.listClient.Transport = tr
	h.rpcClient.Transport = tr
	h.streamClient.Transport = tr

	const hostB = "192.168.250.61:58900"
	nodeB, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-b",
		Name:           "NodeB",
		BaseURL:        review23TestBaseURL(hostB),
		Token:          "tok-r3-b4-b",
		EnabledEngines: []string{"antigravity", "chatgpt"},
		Static:         true,
		Enabled:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return h, tr, nodeB
}

func TestReview23R3B4_N02_RemoteAttachmentRoutingAndConsumedTicketStripping(t *testing.T) {
	h, tr, nodeB := newR3B4Hub(t, false, nil)
	const hostB = "192.168.250.61:58900"

	mkAuthStores := func() (*auth.UsersStore, *auth.SessionStore) {
		dir := t.TempDir()
		u, err := auth.NewUsersStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := u.InitAdmin("StrongPass123", "StrongPass123"); err != nil {
			t.Fatal(err)
		}
		s, err := auth.NewSessionStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return u, s
	}
	hubUsers, hubSessions := mkAuthStores()
	nodeBUsers, nodeBSessions := mkAuthStores()

	var localCalls, remoteCalls atomic.Int32
	var seenRemoteQueries []string

	remoteInner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteCalls.Add(1)
		seenRemoteQueries = append(seenRemoteQueries, r.URL.RawQuery)
		_, _ = io.WriteString(w, "REMOTE_OK")
	})
	remoteAuthed := auth.AccountAuthMiddleware(
		nodeBUsers,
		nodeBSessions,
		auth.AccountAuthPolicy{
			HubTokenValidator: func(tok string) (string, bool) {
				return "hub-controller:test", tok == nodeB.Token
			},
		},
		remoteInner,
	)
	tr.register(hostB, remoteAuthed)

	localInner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		localCalls.Add(1)
		_, _ = io.WriteString(w, "LOCAL_OK")
	})
	hubWrapped := h.WrapHandler(localInner)
	hubAuthed := auth.AccountAuthMiddleware(hubUsers, hubSessions, auth.AccountAuthPolicy{}, hubWrapped)

	// 1) GET and HEAD /api/v1/attachments/<id>?node=node-b&preview=thumb -> forwarded to B (localCalls == 0)!
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req := httptest.NewRequest(method, "/api/v1/attachments/att-1234?node=node-b&preview=thumb", nil)
		rec := httptest.NewRecorder()
		hubWrapped.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("N02 %s remote attachment: status=%d body=%q, want 200", method, rec.Code, rec.Body.String())
		}
	}
	if localCalls.Load() != 0 || remoteCalls.Load() != 2 {
		t.Fatalf("N02 remote attachment routing: local=%d remote=%d, want local=0 remote=2", localCalls.Load(), remoteCalls.Load())
	}

	// 2) GET /api/v1/files/raw?uri=file:///repo/img.png&node=node-b&ticket=<one-time> -> Hub consumes ticket and strips it before forwarding to B!
	sessRec, _, err := hubSessions.CreateSession(auth.BuiltInAdminUserID, "web", "test", "test-ua", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	tkRaw, err := hubSessions.IssueWSTicket(sessRec.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	reqRaw := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri=file%3A%2F%2F%2Frepo%2Fimg.png&node=node-b&ticket="+url.QueryEscape(tkRaw), nil)
	recRaw := httptest.NewRecorder()
	hubAuthed.ServeHTTP(recRaw, reqRaw)
	if recRaw.Code != http.StatusOK {
		t.Fatalf("N02 /api/v1/files/raw with one-time ticket via Hub: status=%d body=%q, want 200", recRaw.Code, recRaw.Body.String())
	}

	// Replaying the already-consumed ticket directly against Hub MUST still fail with 401 Unauthorized!
	reqReplay := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri=file%3A%2F%2F%2Frepo%2Fimg.png&node=node-b&ticket="+url.QueryEscape(tkRaw), nil)
	recReplay := httptest.NewRecorder()
	hubAuthed.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusUnauthorized {
		t.Fatalf("N02 replaying consumed media ticket against Hub: status=%d, want 401", recReplay.Code)
	}

	for _, rq := range seenRemoteQueries {
		if strings.Contains(rq, "ticket=") {
			t.Fatalf("N02 forwarded remote query %q still leaked consumed ticket parameter!", rq)
		}
	}
}

func TestReview23R3B4_H02_C13_H04_CrossChannelExactEventIDDedupLocalPreservationAndGwOverride(t *testing.T) {
	capSender := &review23PushCaptureSender{}
	n := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, capSender)
	n.SetGatewayIdentity("gw-hub", "Hub")

	h, _, nodeB := newR3B4Hub(t, false, n)
	n.SetWebAlertEventSink(func(ev notifier.WebAlertEvent) {
		if !ev.Forwarded {
			h.EmitAlertWithID(LocalNodeID, ev.Kind, ev.CascadeID, ev.EventID, ev.Title, ev.Body, "", "", "", 0)
		}
	})

	sub, unsub := h.events.subscribe()
	defer unsub()
	handler := h.WrapHandler(http.NotFoundHandler())

	postRemotePush := func(eventID string) {
		raw, _ := json.Marshal(NodeEventPayload{
			Type:      "push",
			NodeID:    nodeB.ID,
			NodeName:  nodeB.Name,
			CascadeID: "cx_same",
			EventID:   eventID,
			Category:  "antigravity_action",
			Title:     "Approve",
			Body:      "same",
			URL:       "/chatgpt?thread=same&gw=gw-child",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(string(raw)))
		req.Header.Set(HeaderHubToken, nodeB.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("postRemotePush(%s) HTTP %d: %s", eventID, rec.Code, rec.Body.String())
		}
	}

	// 1) Cross-channel same-text distinct eventIDs: Push#one -> WS#two -> Push#two -> Push#one MUST emit [one, two]!
	postRemotePush("one")
	h.reconcileRemoteWatcherFrame(nodeB, hubEventsFrame{
		Type: "alert",
		Alert: &hubAlertPayload{
			Kind:      "action",
			CascadeID: "cx_same",
			EventID:   "two",
			Title:     "Approve",
			Body:      "same",
		},
	})
	postRemotePush("two")
	postRemotePush("one")

	var gotRemoteIDs []string
	for len(sub.alerts) > 0 {
		gotRemoteIDs = append(gotRemoteIDs, (<-sub.alerts).EventID)
	}
	if len(gotRemoteIDs) != 2 || gotRemoteIDs[0] != "one" || gotRemoteIDs[1] != "two" {
		t.Fatalf("H02/C13: expected cross-channel exact eventID dedup [one two], got %v", gotRemoteIDs)
	}

	// 2) Genuine local alert with identical text ("Approve" / "same") right after remote forwarded push MUST NOT be swallowed!
	if !h.EmitAlertWithID(LocalNodeID, "action", "cx_same", "local-two", "Approve", "same", "", "", "", 0) {
		t.Fatalf("H02: genuine local notification 'local-two' was wrongly swallowed by forwarded echo credits")
	}
	if len(sub.alerts) != 1 {
		t.Fatalf("H02: expected 1 local alert queued on sub.alerts, got %d", len(sub.alerts))
	}

	// 3) Outgoing forwarded pushes must rewrite URL gw=gw-child -> gw=gw-hub matching payload.GatewayID!
	deadline := time.Now().Add(time.Second)
	for len(capSender.Snapshot()) < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	pushes := capSender.Snapshot()
	if len(pushes) != 2 {
		t.Fatalf("H04: expected 2 unique pushes (one, two), got %d", len(pushes))
	}
	for i, p := range pushes {
		u, err := url.Parse(p.URL)
		if err != nil {
			t.Fatalf("push[%d] parse URL %q: %v", i, p.URL, err)
		}
		if p.GatewayID != "gw-hub" || u.Query().Get("gw") != "gw-hub" || u.Query().Get("node") != "node-b" {
			t.Fatalf("H04 push[%d]: gatewayId=%q url=%q, want gatewayId=gw-hub, gw=gw-hub, node=node-b", i, p.GatewayID, p.URL)
		}
	}
}

func TestReview23R3B4_C08_C16_ParallelHandshakeBudgetAndAuthoritativeEmptyResync(t *testing.T) {
	h, tr, _ := newR3B4Hub(t, true, nil)
	const (
		hostB = "192.168.250.61:58900"
		hostC = "192.168.250.62:58900"
	)
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-c",
		Name:           "NodeC",
		BaseURL:        review23TestBaseURL(hostC),
		Token:          "tok-r3-b4-c",
		EnabledEngines: []string{"chatgpt"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatal(err)
	}

	bResync := make(chan struct{})
	cResync := make(chan struct{})
	bClearAll := make(chan struct{})
	cClearAll := make(chan struct{})

	for _, host := range []string{hostB, hostC} {
		host := host
		tr.register(host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/gateway/codex/status" {
				if host == hostC {
					time.Sleep(450 * time.Millisecond)
				}
				_, _ = io.WriteString(w, `{"enabled":true,"healthy":true,"pendingApprovalsCount":1}`)
				return
			}
			if host == hostC {
				time.Sleep(450 * time.Millisecond)
			}
			ws, err := hubWSUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			key := "B"
			ch1, ch2 := bResync, bClearAll
			if host == hostC {
				key = "C"
				ch1, ch2 = cResync, cClearAll
			}
			initPending := []*codex.PendingApproval{{ApprovalKey: key, ThreadID: "same"}}
			if err := ws.WriteJSON(codex.WSEvent{Type: "hello", PendingApprovals: initPending}); err != nil {
				return
			}
			select {
			case <-ch1:
			case <-h.rootCtx.Done():
				return
			}
			nextPending := initPending
			if host == hostB {
				nextPending = nil // omitempty omits pendingApprovals on wire -> authoritative empty!
			}
			_ = ws.WriteJSON(codex.WSEvent{
				Type:             "resync_required",
				PendingApprovals: nextPending,
				Status:           &codex.StatusSnapshot{PendingApprovalsCount: len(nextPending)},
			})

			select {
			case <-ch2:
			case <-h.rootCtx.Done():
				return
			}
			_ = ws.WriteJSON(codex.WSEvent{
				Type:             "resync_required",
				PendingApprovals: nil,
				Status:           &codex.StatusSnapshot{PendingApprovalsCount: 0},
			})
			<-h.rootCtx.Done()
		}))
	}

	h.wsDialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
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

	start := time.Now()
	ws, code, closeWS := dialInMemoryHubHTTPWS(t, h.WrapHandler(http.NotFoundHandler()), "/gateway/codex/ws")
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("WS upgrade status=%d, want 101", code)
	}
	defer closeWS()

	readFrame := func() (codex.WSEvent, []byte, []string) {
		_ = ws.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		_, raw, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("ReadMessage: %v", err)
		}
		var ev codex.WSEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		keys := make([]string, 0, len(ev.PendingApprovals))
		for _, pa := range ev.PendingApprovals {
			keys = append(keys, pa.ApprovalKey)
		}
		return ev, raw, keys
	}

	ev0, _, keys0 := readFrame()
	elapsed := time.Since(start)
	if elapsed > 650*time.Millisecond {
		t.Fatalf("C08/C16: parallel WS+status handshake took %s (want <= 650ms)", elapsed)
	}
	if ev0.Type != "hello" || len(keys0) != 2 {
		t.Fatalf("C08/C16: initial hello type=%q keys=%v, want hello with [B C]", ev0.Type, keys0)
	}

	// Node B resyncs with nil PendingApprovals -> B must be cleared, leaving only [C]; then Node C resyncs with [C] -> still [C] (B never resurrects)!
	close(bResync)
	_, _, keysAfterB := readFrame()
	if len(keysAfterB) != 1 || keysAfterB[0] != "C" {
		t.Fatalf("C08/C16: after Node B empty resync_required, merged keys=%v, want [C]", keysAfterB)
	}
	close(cResync)
	_, _, keysAfterC := readFrame()
	if len(keysAfterC) != 1 || keysAfterC[0] != "C" {
		t.Fatalf("C08/C16: after Node C resync_required, merged keys=%v, want [C] (Node B's stale approval resurrected!)", keysAfterC)
	}

	// Both empty -> JSON wire output MUST explicitly include "pendingApprovals":[]!
	close(bClearAll)
	_, _, _ = readFrame()
	close(cClearAll)
	_, rawEmpty, keysAllEmpty := readFrame()
	if len(keysAllEmpty) != 0 || !strings.Contains(string(rawEmpty), `"pendingApprovals":[]`) {
		t.Fatalf("C08/C16: all-empty merged resync must serialize explicit \"pendingApprovals\":[], got %s", string(rawEmpty))
	}
}
