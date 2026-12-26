package codex

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type alertDropCounter interface {
	DroppedAlertCount() uint64
}

type alertFlusher interface {
	FlushAlerts(ctx context.Context) error
}

type wireWSEvent struct {
	WSEvent
	Seq uint64 `json:"seq"`
}

func dialInMemoryCodexWS(t *testing.T, h *Handler) (*websocket.Conn, func()) {
	t.Helper()
	memLn := newMemUnixListener("mem-codex-ws")
	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(memLn) }()

	dialer := websocket.Dialer{
		NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return memLn.Dial(ctx)
		},
	}
	wsURL := "ws:" + "//local-gw/gateway/codex/ws"
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		_ = srv.Close()
		_ = memLn.Close()
		t.Fatalf("dial in-memory codex ws failed: %v", err)
	}
	cleanup := func() {
		_ = conn.Close()
		_ = srv.Close()
		_ = memLn.Close()
	}
	return conn, cleanup
}

func TestC05_SlowAlertCallbackNeverBlocksSharedRPCAndPreservesThreadAlertOrder(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sR.Close()
	defer s2cW.Close()

	firstAlertEntered := make(chan struct{})
	releaseFirstAlert := make(chan struct{})
	var releaseOnce sync.Once
	unblockAlert := func() {
		releaseOnce.Do(func() { close(releaseFirstAlert) })
	}
	defer unblockAlert()

	var (
		eventsMu sync.Mutex
		events   []string
	)

	svc := NewService(ServiceConfig{
		GOOS: "darwin",
		OnAlert: func(kind, rawThreadID, _, _ string, _ int, _ bool) {
			select {
			case <-firstAlertEntered:
			default:
				close(firstAlertEntered)
				<-releaseFirstAlert
			}
			eventsMu.Lock()
			events = append(events, "alert:"+kind+":"+rawThreadID)
			eventsMu.Unlock()
		},
		OnDismissApproval: func(rawThreadID, approvalKey string) {
			eventsMu.Lock()
			events = append(events, "dismiss:"+rawThreadID+":"+approvalKey)
			eventsMu.Unlock()
		},
	})
	defer svc.Stop()

	conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
	defer conn.Close()
	svc.mu.Lock()
	svc.enabled = true
	svc.conn = conn
	svc.mu.Unlock()

	// Fast mock shared daemon responder over io.Pipe
	go func() {
		dec := json.NewDecoder(c2sR)
		for {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if err := dec.Decode(&msg); err != nil {
				return
			}
			if len(msg.ID) == 0 || msg.Method == "" {
				continue
			}
			var result any
			switch msg.Method {
			case "model/list":
				result = map[string]any{
					"data": []map[string]any{
						{"id": "gpt-5.4", "model": "gpt-5.4", "displayName": "GPT-5.4", "isDefault": true},
					},
				}
			case "thread/resume":
				result = map[string]any{"thread": map[string]any{"id": "thr_other"}}
			case "turn/start":
				result = map[string]any{"turn": map[string]any{"id": "turn_other_1", "status": "inProgress"}}
			default:
				result = map[string]any{}
			}
			b, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"result":  result,
			})
			_, _ = s2cW.Write(append(b, '\n'))
		}
	}()

	writeFromDaemon := func(v any) {
		b, _ := json.Marshal(v)
		_, _ = s2cW.Write(append(b, '\n'))
	}

	// 1. Daemon sends approval request on thr_slow -> triggers slow OnAlert (blocks until releaseFirstAlert)
	go func() {
		writeFromDaemon(map[string]any{
			"jsonrpc": "2.0",
			"id":      701,
			"method":  "item/commandExecution/requestApproval",
			"params": map[string]any{
				"threadId": "thr_slow",
				"turnId":   "t1",
				"itemId":   "i1",
				"command":  "make test",
			},
		})
		writeFromDaemon(map[string]any{
			"jsonrpc": "2.0",
			"method":  "serverRequest/resolved",
			"params":  map[string]any{"requestId": 701, "threadId": "thr_slow"},
		})
		writeFromDaemon(map[string]any{
			"jsonrpc": "2.0",
			"method":  "turn/completed",
			"params": map[string]any{
				"threadId": "thr_slow",
				"turn":     map[string]any{"id": "t1", "status": "completed"},
			},
		})
	}()

	select {
	case <-firstAlertEntered:
	case <-time.After(1 * time.Second):
		t.Fatal("C05: first OnAlert did not start")
	}

	// 2. While OnAlert is completely blocked (simulating a 5s slow push channel), concurrent RPCs on another
	// thread MUST complete in < 200ms without waiting on OnAlert!
	start := time.Now()
	rpcCtx, rpcCancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer rpcCancel()

	models, err := svc.ListModels(rpcCtx)
	if err != nil || len(models) != 1 {
		t.Fatalf("C05: ListModels blocked by slow push callback (elapsed=%v): err=%v models=%+v", time.Since(start), err, models)
	}
	turnSnap, err := svc.StartTurn(rpcCtx, StartTurnParams{ThreadID: "thr_other", Prompt: "hello"}, false)
	elapsed := time.Since(start)
	if err != nil || turnSnap == nil || turnSnap.ID != "turn_other_1" {
		t.Fatalf("C05: StartTurn blocked by slow push callback (elapsed=%v): err=%v turn=%+v", elapsed, err, turnSnap)
	}
	if elapsed >= 200*time.Millisecond {
		t.Fatalf("C05: concurrent RPCs took %v (>= 200ms) while push callback was slow", elapsed)
	}

	// 3. Release slow push channel and verify strict FIFO ordering: action -> dismiss -> done on thr_slow.
	unblockAlert()
	if fl, ok := any(svc.State()).(alertFlusher); ok {
		fCtx, fCancel := context.WithTimeout(context.Background(), 1*time.Second)
		_ = fl.FlushAlerts(fCtx)
		fCancel()
	} else {
		time.Sleep(80 * time.Millisecond)
	}

	eventsMu.Lock()
	gotEvents := append([]string(nil), events...)
	eventsMu.Unlock()

	wantPrefix := []string{
		"alert:action:thr_slow",
		"dismiss:thr_slow:thr_slow_t1_i1",
		"alert:done:thr_slow",
	}
	if len(gotEvents) < len(wantPrefix) {
		t.Fatalf("C05: expected ordered alerts %v, got %v", wantPrefix, gotEvents)
	}
	for i, w := range wantPrefix {
		if gotEvents[i] != w {
			t.Fatalf("C05: alert order mismatch at %d: got %v, want prefix %v", i, gotEvents, wantPrefix)
		}
	}

	// 4. Verify bounded backlog overflow increments observable DroppedAlertCount() without blocking producer.
	blockOverflow := make(chan struct{})
	overflowEntered := make(chan struct{})
	store2 := NewStateStore(StateCallbacks{
		OnAlert: func(_, _, _, _ string, _ int, _ bool) {
			select {
			case <-overflowEntered:
			default:
				close(overflowEntered)
				<-blockOverflow
			}
		},
	})
	defer store2.Close()
	for i := 0; i < 320; i++ {
		store2.HandleNotification("error", mustJSON(map[string]any{
			"threadId": "thr_flood",
			"message":  "transient overflow test",
		}))
	}
	close(blockOverflow)
	dc, ok := any(store2).(alertDropCounter)
	if !ok {
		t.Fatal("C05: StateStore does not expose DroppedAlertCount() uint64")
	}
	if dc.DroppedAlertCount() == 0 {
		t.Fatal("C05: expected DroppedAlertCount() > 0 when bounded alert queue overflows 256 items")
	}
}

func TestC06_SlowWSSubscriberNeverLosesApprovalAndPreservesDeltaSnapshotOrder(t *testing.T) {
	t.Run("slow_subscriber_saturation_preserves_approval_or_emits_resync_with_pending_approvals", func(t *testing.T) {
		svc := NewService(ServiceConfig{GOOS: "darwin"})
		defer svc.Stop()
		svc.mu.Lock()
		svc.enabled = true
		svc.mu.Unlock()
		h := NewHandler(svc)

		slowWS, cleanupSlow := dialInMemoryCodexWS(t, h)
		defer cleanupSlow()

		fastWS, cleanupFast := dialInMemoryCodexWS(t, h)
		defer cleanupFast()

		// Read initial hello on both connections.
		var helloSlow, helloFast wireWSEvent
		_ = slowWS.SetReadDeadline(time.Now().Add(1 * time.Second))
		if err := slowWS.ReadJSON(&helloSlow); err != nil || helloSlow.Type != "hello" {
			t.Fatalf("slowWS hello failed: %v (%+v)", err, helloSlow)
		}
		_ = fastWS.SetReadDeadline(time.Now().Add(1 * time.Second))
		if err := fastWS.ReadJSON(&helloFast); err != nil || helloFast.Type != "hello" {
			t.Fatalf("fastWS hello failed: %v (%+v)", err, helloFast)
		}

		// Drain fastWS concurrently to prove fast subscriber never stalls on slowWS.
		fastGotApproval := make(chan string, 1)
		go func() {
			for {
				var ev wireWSEvent
				if err := fastWS.ReadJSON(&ev); err != nil {
					return
				}
				if ev.Type == "approval_requested" && ev.Approval != nil {
					select {
					case fastGotApproval <- ev.Approval.ApprovalKey:
					default:
					}
				}
			}
		}()

		// Flood 300 immediate events while slowWS is NOT reading, then trigger an approval request!
		for i := 0; i < 300; i++ {
			svc.State().HandleNotification("thread/started", mustJSON(map[string]any{
				"thread": map[string]any{"id": "thr_noise"},
			}))
		}
		svc.State().HandleServerRequest(
			json.RawMessage(`9901`),
			"item/commandExecution/requestApproval",
			mustJSON(map[string]any{
				"threadId": "thr_important",
				"turnId":   "turn_imp",
				"itemId":   "item_imp",
				"command":  "deploy.sh",
			}),
		)
		wantKey := "thr_important_turn_imp_item_imp"

		select {
		case gotKey := <-fastGotApproval:
			if gotKey != wantKey {
				t.Fatalf("fastWS got approval %q, want %q", gotKey, wantKey)
			}
		case <-time.After(300 * time.Millisecond):
			t.Fatal("C06: fastWS was delayed or lost approval_requested while slowWS was saturated")
		}

		// Now drain slowWS: it MUST receive either approval_requested(wantKey) OR resync_required carrying wantKey in PendingApprovals!
		sawApproval := false
		sawResyncWithApproval := false
		var lastSeq uint64
		_ = slowWS.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		for {
			var ev wireWSEvent
			if err := slowWS.ReadJSON(&ev); err != nil {
				break
			}
			if ev.Seq > 0 {
				if ev.Seq <= lastSeq {
					t.Fatalf("C06: non-monotonic WSEvent.Seq on slowWS: prev=%d cur=%d (type=%s)", lastSeq, ev.Seq, ev.Type)
				}
				lastSeq = ev.Seq
			}
			if ev.Type == "approval_requested" && ev.Approval != nil && ev.Approval.ApprovalKey == wantKey {
				sawApproval = true
			}
			if ev.Type == "resync_required" {
				for _, pa := range ev.PendingApprovals {
					if pa != nil && pa.ApprovalKey == wantKey {
						sawResyncWithApproval = true
					}
				}
			}
		}
		if !sawApproval && !sawResyncWithApproval {
			t.Fatalf("C06: slowWS silently lost approval %q after queue overflow (sawApproval=%v, sawResyncWithApproval=%v)",
				wantKey, sawApproval, sawResyncWithApproval)
		}
	})

	t.Run("sandwich_delta_snapshot_delta_strictly_ordered_without_regression", func(t *testing.T) {
		svc := NewService(ServiceConfig{GOOS: "darwin"})
		defer svc.Stop()
		svc.mu.Lock()
		svc.enabled = true
		svc.mu.Unlock()
		h := NewHandler(svc)

		ws, cleanup := dialInMemoryCodexWS(t, h)
		defer cleanup()

		var hello wireWSEvent
		_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
		if err := ws.ReadJSON(&hello); err != nil || hello.Type != "hello" {
			t.Fatalf("hello failed: %v", err)
		}

		// Start turn, then emit delta("hel") -> item/completed("hel") -> delta("lo") within the same 40ms window!
		svc.State().HandleNotification("turn/started", json.RawMessage(`{"threadId":"thr_ord","turn":{"id":"t1","status":"inProgress"}}`))
		for {
			var startEv wireWSEvent
			_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
			if err := ws.ReadJSON(&startEv); err != nil {
				t.Fatalf("expected initial turn_updated, read failed: %v", err)
			}
			if startEv.Type == "turn_updated" {
				break
			}
		}

		svc.State().HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"thr_ord","turnId":"t1","itemId":"m1","delta":"hel"}`))
		svc.State().HandleNotification("item/completed", json.RawMessage(`{"threadId":"thr_ord","turnId":"t1","item":{"id":"m1","type":"agentMessage","text":"hel"}}`))
		svc.State().HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"thr_ord","turnId":"t1","itemId":"m1","delta":"lo"}`))

		var frames []string
		clientText := ""
		var prevSeq uint64
		_ = ws.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		for len(frames) < 3 {
			var ev wireWSEvent
			if err := ws.ReadJSON(&ev); err != nil {
				break
			}
			if ev.Seq == 0 || ev.Seq <= prevSeq {
				t.Fatalf("C06: expected strictly increasing non-zero WSEvent.Seq, prev=%d got=%d on %+v", prevSeq, ev.Seq, ev)
			}
			prevSeq = ev.Seq
			switch ev.Type {
			case "delta":
				frames = append(frames, "delta:"+ev.Delta)
				clientText += ev.Delta
			case "turn_updated":
				txt := ""
				if ev.Turn != nil && len(ev.Turn.Items) > 0 {
					txt = ev.Turn.Items[0].Text
				}
				frames = append(frames, "turn_updated:"+txt)
				clientText = txt
			}
		}

		wantFrames := []string{"delta:hel", "turn_updated:hel", "delta:lo"}
		if len(frames) != len(wantFrames) {
			t.Fatalf("C06: got frames %v (clientText=%q), want %v", frames, clientText, wantFrames)
		}
		for i := range wantFrames {
			if frames[i] != wantFrames[i] {
				t.Fatalf("C06: frame[%d] = %q, want %q (all=%v, clientText=%q)", i, frames[i], wantFrames[i], frames, clientText)
			}
		}
		if clientText != "hello" {
			t.Fatalf("C06: client text regressed to %q, want \"hello\"", clientText)
		}
	})
}
