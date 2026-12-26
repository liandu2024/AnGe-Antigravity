package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func retainedRecentTurnCommandBytes(s *StateStore) (turnCount int, cmdBytes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	turnCount = len(s.recentTurns)
	for _, at := range s.recentTurns {
		if at == nil {
			continue
		}
		for _, it := range at.itemsByID {
			if it != nil && it.cmdOut != nil {
				cmdBytes += len(it.cmdOut.head) + len(it.cmdOut.tail)
			}
		}
	}
	return turnCount, cmdBytes
}

func TestC08_CompletedTurnPayloadEvictionResetAndResolvedApprovalCap(t *testing.T) {
	// Part 1: Exact reproduce.py 64 turns x 64 KiB + ResetSessionState() probe.
	s := NewStateStore(StateCallbacks{})
	defer s.Close()

	chunk64K := strings.Repeat("X", 64<<10)
	for n := 0; n < 64; n++ {
		id := fmt.Sprintf("t%d", n)
		s.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   id,
			"itemId":   "i",
			"delta":    chunk64K,
		}))
		s.HandleNotification("turn/completed", mustJSON(map[string]any{
			"threadId": "a",
			"turn":     map[string]any{"id": id, "status": "completed"},
		}))
	}

	preResetTurns, preResetBytes := retainedRecentTurnCommandBytes(s)
	s.ResetSessionState()
	postResetTurns, postResetBytes := retainedRecentTurnCommandBytes(s)
	t.Logf("OBS C08 before_reset=(turns=%d, cmdBytes=%d) after_reset=(turns=%d, cmdBytes=%d)",
		preResetTurns, preResetBytes, postResetTurns, postResetBytes)

	if preResetBytes > 256<<10 {
		t.Fatalf("C08: retained command bytes before reset = %d, want <= %d (256 KiB)", preResetBytes, 256<<10)
	}
	if postResetTurns != 0 || postResetBytes != 0 {
		t.Fatalf("C08: after ResetSessionState turns=%d retainedCommandBytes=%d, want 0 and 0", postResetTurns, postResetBytes)
	}

	// Part 2: Continuous session stress — 500 completed turns + 500 resolved approvals + 2 unresolved approvals.
	s2 := NewStateStore(StateCallbacks{})
	defer s2.Close()

	// Seed 1 ApprovalPending and 1 ApprovalSubmitting that must NEVER be evicted.
	s2.HandleServerRequest(json.RawMessage(`"rpc-keep-pending"`), "item/commandExecution/requestApproval", mustJSON(map[string]any{
		"threadId": "thr_keep_p",
		"turnId":   "turn_keep_p",
		"itemId":   "item_keep_p",
		"command":  "echo keep pending",
	}))
	s2.HandleServerRequest(json.RawMessage(`"rpc-keep-submitting"`), "item/commandExecution/requestApproval", mustJSON(map[string]any{
		"threadId": "thr_keep_s",
		"turnId":   "turn_keep_s",
		"itemId":   "item_keep_s",
		"command":  "echo keep submitting",
	}))
	sink := &c04BufferSink{}
	dummyConn := &rpcConn{
		stdin:   sink,
		pending: make(map[string]*pendingCall),
		doneCh:  make(chan struct{}),
	}
	if _, err := s2.SubmitApproval(dummyConn, "thr_keep_s_turn_keep_s_item_keep_s", "accept", nil, false); err != nil {
		t.Fatalf("seed ApprovalSubmitting failed: %v", err)
	}

	msg32K := strings.Repeat("M", 32<<10)
	var heapAfterBatch1, heapAfterBatch5 uint64
	for batch := 0; batch < 5; batch++ {
		for j := 0; j < 100; j++ {
			idx := batch*100 + j
			turnID := fmt.Sprintf("turn_%03d", idx)
			rpcID := fmt.Sprintf(`"rpc_res_%03d"`, idx)
			itemID := fmt.Sprintf("cmd_%03d", idx)

			s2.HandleNotification("turn/started", mustJSON(map[string]any{
				"threadId": "thr_stress",
				"turn":     map[string]any{"id": turnID, "status": "inProgress"},
			}))
			s2.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
				"threadId": "thr_stress",
				"turnId":   turnID,
				"itemId":   itemID,
				"delta":    chunk64K,
			}))
			s2.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
				"threadId": "thr_stress",
				"turnId":   turnID,
				"itemId":   "msg",
				"delta":    msg32K,
			}))
			s2.HandleServerRequest(json.RawMessage(rpcID), "item/commandExecution/requestApproval", mustJSON(map[string]any{
				"threadId": "thr_stress",
				"turnId":   turnID,
				"itemId":   itemID,
				"command":  "make test",
			}))
			s2.HandleNotification("serverRequest/resolved", mustJSON(map[string]any{
				"threadId":  "thr_stress",
				"requestId": json.RawMessage(rpcID),
			}))
			s2.HandleNotification("turn/completed", mustJSON(map[string]any{
				"threadId": "thr_stress",
				"turn":     map[string]any{"id": turnID, "status": "completed"},
			}))
		}
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		if batch == 0 {
			heapAfterBatch1 = ms.HeapAlloc
		}
		if batch == 4 {
			heapAfterBatch5 = ms.HeapAlloc
		}
	}

	s2.mu.Lock()
	totalApprovalsByKey := len(s2.approvalsByKey)
	totalApprovalsByRPC := len(s2.approvalsByRPCID)
	resolvedCount := 0
	for _, rec := range s2.approvalsByKey {
		if rec != nil && rec.casState == ApprovalResolved {
			resolvedCount++
		}
	}
	s2.mu.Unlock()
	stressTurns, stressCmdBytes := retainedRecentTurnCommandBytes(s2)
	pendingLeft := s2.PendingApprovals("")

	t.Logf("OBS C08 500-turn stress: recentTurns=%d cmdBytes=%d approvalsByKey=%d approvalsByRPCID=%d resolvedRetained=%d pending=%d heapBatch1=%d heapBatch5=%d",
		stressTurns, stressCmdBytes, totalApprovalsByKey, totalApprovalsByRPC, resolvedCount, len(pendingLeft), heapAfterBatch1, heapAfterBatch5)

	if stressTurns > 8 || stressCmdBytes > 256<<10 {
		t.Fatalf("C08: unbounded recentTurns after 500 turns: turns=%d cmdBytes=%d", stressTurns, stressCmdBytes)
	}
	if resolvedCount > 256 || totalApprovalsByKey > 258 || totalApprovalsByRPC > 258 {
		t.Fatalf("C08: resolved approvals not bounded: resolved=%d byKey=%d byRPC=%d (want <=256 resolved)",
			resolvedCount, totalApprovalsByKey, totalApprovalsByRPC)
	}
	if len(pendingLeft) != 2 {
		t.Fatalf("C08: unresolved approvals were evicted or corrupted! got %d pending, want 2", len(pendingLeft))
	}

	// Verify C03 invariant: late events for completed turns must NOT resurrect old turns.
	s2.HandleNotification("turn/started", mustJSON(map[string]any{
		"threadId": "thr_stress",
		"turn":     map[string]any{"id": "turn_499", "status": "inProgress"},
	}))
	s2.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
		"threadId": "thr_stress",
		"turnId":   "turn_499",
		"itemId":   "msg",
		"delta":    "late",
	}))
	if active := s2.ActiveTurnID("thr_stress"); active != "" {
		t.Fatalf("C08/C03: late notification resurrected completed turn_499: ActiveTurnID=%q", active)
	}
}

func BenchmarkC09StreamingDelta(b *testing.B) {
	raw := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i","delta":"0123456789abcdef"}`)
	for _, n := range []int{1024, 2048, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				s := NewStateStore(StateCallbacks{})
				for j := 0; j < n; j++ {
					s.HandleNotification("item/agentMessage/delta", raw)
				}
			}
		})
	}
}

func BenchmarkReviewDeltaWith4Subscribers(b *testing.B) {
	raw := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i","delta":"0123456789abcdef"}`)
	for _, n := range []int{1024, 2048, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				s := NewStateStore(StateCallbacks{})
				subs := make([]*wsSubscriber, 4)
				unsubs := make([]func(), 4)
				for k := 0; k < 4; k++ {
					subs[k], unsubs[k] = s.Subscribe()
				}
				for j := 0; j < n; j++ {
					s.HandleNotification("item/agentMessage/delta", raw)
				}
				for k := 0; k < 4; k++ {
					_ = subs[k].Drain()
					unsubs[k]()
				}
			}
		})
	}
}

func TestC09_StreamingDeltaBuilderAndSubscriberCoalescingExact64KiB(t *testing.T) {
	s := NewStateStore(StateCallbacks{})
	defer s.Close()

	const subsCount = 4
	subs := make([]*wsSubscriber, subsCount)
	for i := 0; i < subsCount; i++ {
		sub, unsub := s.Subscribe()
		defer unsub()
		subs[i] = sub
	}

	const seg = "0123456789abcdef"
	const count = 4096
	wantFull := strings.Repeat(seg, count)

	// Concurrently read snapshots while streaming 4096 deltas across agentMessage, reasoningSummary, and reasoningText.
	stopReaders := make(chan struct{})
	var readerWG sync.WaitGroup
	readerWG.Add(2)
	for r := 0; r < 2; r++ {
		go func() {
			defer readerWG.Done()
			for {
				select {
				case <-stopReaders:
					return
				default:
					if snap := s.ActiveTurnSnapshot("a"); snap != nil {
						for _, it := range snap.Items {
							_ = len(it.Text)
							for _, sm := range it.Summary {
								_ = len(sm)
							}
							for _, ct := range it.Content {
								_ = len(ct)
							}
						}
					}
				}
			}
		}()
	}

	msgRaw := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"m1","delta":"0123456789abcdef"}`)
	sumRaw := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"r1","summaryIndex":1,"delta":"0123456789abcdef"}`)
	txtRaw := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"r1","contentIndex":0,"delta":"0123456789abcdef"}`)

	for j := 0; j < count; j++ {
		s.HandleNotification("item/agentMessage/delta", msgRaw)
		s.HandleNotification("item/reasoning/summaryTextDelta", sumRaw)
		s.HandleNotification("item/reasoning/textDelta", txtRaw)
	}
	close(stopReaders)
	readerWG.Wait()

	snap := s.ActiveTurnSnapshot("a")
	if snap == nil || len(snap.Items) != 2 {
		t.Fatalf("expected active turn snapshot with 2 items, got %+v", snap)
	}
	if snap.Items[0].Text != wantFull {
		t.Fatalf("agentMessage length=%d, want %d", len(snap.Items[0].Text), len(wantFull))
	}
	if len(snap.Items[1].Summary) < 2 || snap.Items[1].Summary[1] != wantFull {
		t.Fatalf("reasoningSummary[1] length=%d, want %d", len(snap.Items[1].Summary), len(wantFull))
	}
	if len(snap.Items[1].Content) < 1 || snap.Items[1].Content[0] != wantFull {
		t.Fatalf("reasoningText[0] length=%d, want %d", len(snap.Items[1].Content), len(wantFull))
	}

	for idx, sub := range subs {
		events := sub.Drain()
		if len(events) != 3 {
			t.Fatalf("subscriber %d coalesced event count = %d, want 3 (one per distinct delta key)", idx, len(events))
		}
		for _, ev := range events {
			if ev.Delta != wantFull {
				t.Fatalf("subscriber %d deltaKind=%s length=%d, want %d", idx, ev.DeltaKind, len(ev.Delta), len(wantFull))
			}
		}
	}
}

func TestC10_ListThreadsSingleflightAndLoadedListShortTTL(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sR.Close()
	defer s2cW.Close()

	svc := NewService(ServiceConfig{GOOS: "darwin"})
	conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
	defer conn.Close()
	svc.mu.Lock()
	svc.enabled = true
	svc.conn = conn
	svc.mu.Unlock()

	var loadedCalls atomic.Int32
	var listCalls atomic.Int32
	var writeMu sync.Mutex
	reply := func(v any) {
		b, _ := json.Marshal(v)
		writeMu.Lock()
		_, _ = s2cW.Write(append(b, '\n'))
		writeMu.Unlock()
	}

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
			idCopy := append(json.RawMessage(nil), msg.ID...)
			method := msg.Method
			go func() {
				time.Sleep(35 * time.Millisecond)
				switch method {
				case "thread/loaded/list":
					loadedCalls.Add(1)
					reply(map[string]any{"jsonrpc": "2.0", "id": idCopy, "result": map[string]any{"data": []string{"thr_1"}}})
				case "thread/list":
					listCalls.Add(1)
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      idCopy,
						"result": map[string]any{
							"data": []map[string]any{
								{"id": "thr_1", "name": "Project Alpha", "cwd": "/tmp/alpha"},
							},
						},
					})
				}
			}()
		}
	}()

	const callers = 16
	var wg sync.WaitGroup
	wg.Add(callers)
	errs := make(chan error, callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			list, _, err := svc.ListThreads(ctx, 50, "")
			if err != nil {
				errs <- err
				return
			}
			if len(list) != 1 || !list[0].IsLoaded {
				errs <- fmt.Errorf("unexpected list result: %+v", list)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent ListThreads failed: %v", err)
	}

	gotLoaded := loadedCalls.Load()
	gotList := listCalls.Load()
	t.Logf("OBS C10 16 concurrent ListThreads -> thread/loaded/list=%d thread/list=%d", gotLoaded, gotList)
	if gotLoaded > 2 || gotList > 2 {
		t.Fatalf("C10: expected singleflight ListThreads RPCs <= 2, got loaded=%d list=%d", gotLoaded, gotList)
	}
}

func TestC12_PerConnResumeDedupOversizedNDJSONAndOversizedWSHistoryFallback(t *testing.T) {
	t.Run("PerConnResumeDedupAndReconnectReset", func(t *testing.T) {
		svc := NewService(ServiceConfig{GOOS: "darwin"})
		defer svc.Stop()

		var resumeCalls, started atomic.Int32
		attachMockPipeConn := func() (*rpcConn, func()) {
			c2sR, c2sW := io.Pipe()
			s2cR, s2cW := io.Pipe()
			conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
			svc.mu.Lock()
			svc.enabled = true
			svc.conn = conn
			svc.mu.Unlock()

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
					switch msg.Method {
					case "thread/read":
						b, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      msg.ID,
							"result": map[string]any{
								"thread": map[string]any{
									"id":    "thr_long",
									"name":  "Long Session",
									"turns": []map[string]any{{"id": "t1", "status": "completed"}},
								},
							},
						})
						_, _ = s2cW.Write(append(b, '\n'))
					case "thread/resume":
						resumeCalls.Add(1)
						b, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      msg.ID,
							"result":  map[string]any{"thread": map[string]any{"id": "thr_long"}},
						})
						_, _ = s2cW.Write(append(b, '\n'))
					case "turn/start":
						b, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      msg.ID,
							"result":  map[string]any{"turn": map[string]any{"id": fmt.Sprintf("new-turn-%d", started.Add(1)), "status": "inProgress"}},
						})
						_, _ = s2cW.Write(append(b, '\n'))
					}
				}
			}()
			cleanup := func() {
				_ = conn.Close()
				_ = c2sR.Close()
				_ = s2cW.Close()
			}
			return conn, cleanup
		}

		_, clean1 := attachMockPipeConn()
		svc.State().SetLoadedThreads([]string{"thr_long"})
		ctx := context.Background()

		// 3 ReadThread + 2 StartTurn calls on the SAME connection generation -> must emit at most 1 thread/resume!
		for i := 0; i < 3; i++ {
			if _, err := svc.ReadThread(ctx, "thr_long"); err != nil {
				t.Fatalf("ReadThread #%d failed: %v", i+1, err)
			}
		}
		for i := 0; i < 2; i++ {
			if _, err := svc.StartTurn(ctx, StartTurnParams{ThreadID: "thr_long", Prompt: "ping"}, false); err != nil {
				t.Fatalf("StartTurn #%d failed: %v", i+1, err)
			}
		}
		if got := resumeCalls.Load(); got != 1 {
			clean1()
			t.Fatalf("C12: expected exact 1 thread/resume within first connection generation, got %d", got)
		}
		clean1()

		// New connection generation -> must re-subscribe once (total = 2).
		_, clean2 := attachMockPipeConn()
		defer clean2()
		svc.State().SetLoadedThreads([]string{"thr_long"})
		if _, err := svc.ReadThread(ctx, "thr_long"); err != nil {
			t.Fatalf("ReadThread on 2nd conn failed: %v", err)
		}
		if _, err := svc.StartTurn(ctx, StartTurnParams{ThreadID: "thr_long", Prompt: "ping2"}, false); err != nil {
			t.Fatalf("StartTurn on 2nd conn failed: %v", err)
		}
		if got := resumeCalls.Load(); got != 2 {
			t.Fatalf("C12: expected thread/resume to fire once on new connection generation (total 2), got %d", got)
		}
	})

	t.Run("OversizedStdioNDJSONLineDrainsWithoutKillingSharedConn", func(t *testing.T) {
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		defer c2sR.Close()
		defer s2cW.Close()

		var liveDelta atomic.Value
		conn := newRPCConn(c2sW, s2cR, func(method string, params json.RawMessage) {
			if method == "item/agentMessage/delta" {
				liveDelta.Store(string(params))
			}
		}, nil, nil)
		defer conn.Close()

		go func() {
			dec := json.NewDecoder(c2sR)
			for {
				var msg struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
					Params struct {
						ThreadID string `json:"threadId"`
					} `json:"params"`
				}
				if err := dec.Decode(&msg); err != nil {
					return
				}
				if msg.Params.ThreadID == "thr_huge_stdio" {
					// Stream an 18 MiB single-line JSON response without allocating one giant string at once.
					_, _ = fmt.Fprintf(s2cW, `{"jsonrpc":"2.0","id":%s,"result":{"blob":"`, string(msg.ID))
					chunk := []byte(strings.Repeat("H", 64<<10))
					for written := 0; written < 18<<20; written += len(chunk) {
						_, _ = s2cW.Write(chunk)
					}
					_, _ = s2cW.Write([]byte("\"}}\n"))
				} else {
					b, _ := json.Marshal(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result":  map[string]any{"ok": true, "threadId": msg.Params.ThreadID},
					})
					_, _ = s2cW.Write(append(b, '\n'))
					notif, _ := json.Marshal(map[string]any{
						"jsonrpc": "2.0",
						"method":  "item/agentMessage/delta",
						"params":  map[string]any{"threadId": "thr_live", "turnId": "t1", "itemId": "m1", "delta": "still-alive"},
					})
					_, _ = s2cW.Write(append(notif, '\n'))
				}
			}
		}()

		ctx1, cancel1 := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel1()
		var out1 json.RawMessage
		err1 := conn.Call(ctx1, "thread/read", map[string]any{"threadId": "thr_huge_stdio"}, &out1)
		if !errors.Is(err1, ErrOversizedRPCMessage) {
			t.Fatalf("C12: expected ErrOversizedRPCMessage on oversized NDJSON line, got %v", err1)
		}
		if conn.isClosed() {
			t.Fatalf("C12: oversized NDJSON line must NOT kill shared rpcConn! err=%v", err1)
		}

		ctx2, cancel2 := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel2()
		var out2 struct {
			OK bool `json:"ok"`
		}
		if err2 := conn.Call(ctx2, "thread/read", map[string]any{"threadId": "thr_normal"}, &out2); err2 != nil || !out2.OK {
			t.Fatalf("C12: sibling RPC on shared stdio conn failed after oversized line: err=%v out=%+v", err2, out2)
		}
		deadline := time.Now().Add(500 * time.Millisecond)
		for liveDelta.Load() == nil && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if liveDelta.Load() == nil {
			t.Fatal("C12: expected shared stdio conn to continue dispatching notifications after oversized line")
		}
	})

	t.Run("OversizedWebSocketThreadDegradesToBoundedPaginationWhileSiblingStreamContinues", func(t *testing.T) {
		prevLimit := wsRPCReadLimitBytes.Swap(2 << 20)
		defer wsRPCReadLimitBytes.Store(prevLimit)
		tmp := t.TempDir()
		codexHome := filepath.Join(tmp, ".codex")
		ctrlDir := ControlDirPath(codexHome)
		if err := os.MkdirAll(ctrlDir, 0700); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
		ctrlSock := ControlSocketPath(codexHome)
		_ = os.WriteFile(ctrlSock, []byte("mem-sock"), 0600)

		binPath := filepath.Join(tmp, "mock-codex-c12")
		script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "codex-cli 0.179.0"; exit 0; fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "version" ]; then
  echo '{"status":"running","appServerVersion":"0.179.0"}'
  exit 0
fi
exit 0
`
		if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
			t.Fatal(err)
		}

		memLn := newMemUnixListener(ctrlSock)
		defer memLn.Close()

		var (
			includeTurnsCalls    atomic.Int32
			headerOnlyCalls      atomic.Int32
			turnsListCalls       atomic.Int32
			wsConnCount          atomic.Int32
			unboundedStreamResum atomic.Int32
			wsMu                 sync.Mutex
			activeWS             *websocket.Conn
		)

		pushActiveWS := func(v any) error {
			b, _ := json.Marshal(v)
			wsMu.Lock()
			ws := activeWS
			wsMu.Unlock()
			if ws == nil {
				return io.ErrClosedPipe
			}
			wsMu.Lock()
			defer wsMu.Unlock()
			return ws.WriteMessage(websocket.TextMessage, b)
		}

		upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		mux := http.NewServeMux()
		mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			wsConnCount.Add(1)
			wsMu.Lock()
			activeWS = ws
			wsMu.Unlock()
			defer func() {
				wsMu.Lock()
				if activeWS == ws {
					activeWS = nil
				}
				wsMu.Unlock()
				_ = ws.Close()
			}()

			replyRaw := func(b []byte) {
				wsMu.Lock()
				_ = ws.WriteMessage(websocket.TextMessage, b)
				wsMu.Unlock()
			}
			reply := func(v any) {
				b, _ := json.Marshal(v)
				replyRaw(b)
			}

			for {
				_, raw, rErr := ws.ReadMessage()
				if rErr != nil {
					return
				}
				var msg struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
					Params struct {
						ThreadID     string `json:"threadId"`
						IncludeTurns *bool  `json:"includeTurns"`
						ExcludeTurns *bool  `json:"excludeTurns"`
						Limit        int    `json:"limit"`
					} `json:"params"`
				}
				if json.Unmarshal(raw, &msg) != nil {
					continue
				}
				switch msg.Method {
				case "initialize":
					reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"userAgent": "codex-cli"}})
				case "account/read":
					reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"account": map[string]any{"type": "chatgpt"}}})
				case "account/rateLimits/read":
					reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
				case "thread/loaded/list":
					reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"data": []string{"thr_stream"}}})
				case "thread/resume":
					if msg.Params.ThreadID == "thr_stream" && (msg.Params.ExcludeTurns == nil || !*msg.Params.ExcludeTurns) {
						unboundedStreamResum.Add(1)
					}
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result":  map[string]any{"thread": map[string]any{"id": msg.Params.ThreadID, "name": "Live Stream", "turns": []map[string]any{{"id": "ts_1", "status": "inProgress"}}}},
					})
				case "thread/read":
					wantTurns := msg.Params.IncludeTurns == nil || *msg.Params.IncludeTurns
					if msg.Params.ExcludeTurns != nil && *msg.Params.ExcludeTurns {
						wantTurns = false
					}
					if (msg.Params.ThreadID == "thr_huge" || msg.Params.ThreadID == "thr_huge_nolist") && wantTurns {
						includeTurnsCalls.Add(1)
						huge := strings.Repeat("Z", 3<<20)
						b, _ := json.Marshal(map[string]any{
							"jsonrpc": "2.0",
							"id":      msg.ID,
							"result":  map[string]any{"thread": map[string]any{"id": msg.Params.ThreadID, "name": "Huge Thread", "preview": huge}},
						})
						replyRaw(b)
						continue
					}
					if (msg.Params.ThreadID == "thr_huge" || msg.Params.ThreadID == "thr_huge_nolist") && !wantTurns {
						headerOnlyCalls.Add(1)
						reply(map[string]any{
							"jsonrpc": "2.0",
							"id":      msg.ID,
							"result": map[string]any{
								"thread": map[string]any{
									"id":   msg.Params.ThreadID,
									"name": "Huge Historical Thread",
									"cwd":  "/tmp/huge",
								},
							},
						})
						continue
					}
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result": map[string]any{
							"thread": map[string]any{
								"id":    msg.Params.ThreadID,
								"name":  "Normal Thread",
								"turns": []map[string]any{{"id": "ts_1", "status": "inProgress"}},
							},
						},
					})
				case "thread/turns/list":
					turnsListCalls.Add(1)
					if msg.Params.ThreadID == "thr_huge_nolist" {
						reply(map[string]any{
							"jsonrpc": "2.0",
							"id":      msg.ID,
							"error":   map[string]any{"code": -32601, "message": "Method not found"},
						})
						continue
					}
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result": map[string]any{
							"data": []map[string]any{
								{
									"id":     "turn_recent_99",
									"status": "completed",
									"items":  []map[string]any{{"id": "m99", "type": "agentMessage", "text": "paginated tail turn"}},
								},
							},
						},
					})
				}
			}
		})

		srv := &http.Server{Handler: mux}
		go func() { _ = srv.Serve(memLn) }()
		defer srv.Close()

		svc := NewService(ServiceConfig{
			CodexBinPath:     binPath,
			CodexHome:        codexHome,
			HomeDir:          tmp,
			GOOS:             "darwin",
			SentinelInterval: 10 * time.Hour,
			LaunchctlRunner:  func(context.Context, bool) error { return nil },
			ProcessLister:    func(context.Context) ([]ProcessEntry, error) { return nil, nil },
			UnixSocketDialer: func(dCtx context.Context, _ string) (net.Conn, error) {
				return memLn.Dial(dCtx)
			},
		})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := svc.Start(ctx); err != nil {
			t.Fatal(err)
		}
		defer svc.Stop()

		deadline := time.Now().Add(3 * time.Second)
		for !svc.IsHealthy() && time.Now().Before(deadline) {
			time.Sleep(15 * time.Millisecond)
		}
		if !svc.IsHealthy() {
			t.Fatal("service failed to connect initially")
		}

		// Stream pre-oversize token on sibling thread thr_stream and wait until observed
		_ = pushActiveWS(map[string]any{
			"jsonrpc": "2.0",
			"method":  "item/agentMessage/delta",
			"params":  map[string]any{"threadId": "thr_stream", "turnId": "ts_1", "itemId": "ms_1", "delta": "part1-"},
		})
		deadline = time.Now().Add(1 * time.Second)
		for time.Now().Before(deadline) {
			if snap := svc.State().ActiveTurnSnapshot("thr_stream"); snap != nil && len(snap.Items) > 0 && snap.Items[0].Text == "part1-" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		// Now call ReadThread on thr_huge whose includeTurns=true payload exceeds WS read limit!
		rCtx, rCancel := context.WithTimeout(ctx, 4*time.Second)
		defer rCancel()
		tdHuge, errHuge := svc.ReadThread(rCtx, "thr_huge")
		if errHuge != nil || tdHuge == nil {
			t.Fatalf("C12: expected oversized thread ReadThread to gracefully degrade and succeed, got td=%+v err=%v", tdHuge, errHuge)
		}
		if tdHuge.Name != "Huge Historical Thread" || len(tdHuge.Turns) == 0 {
			t.Fatalf("C12: expected degraded thread header + paginated recent turns, got %+v", tdHuge)
		}

		// Second ReadThread on thr_huge MUST NOT touch includeTurns=true again (no reconnect loop!).
		tdHuge2, errHuge2 := svc.ReadThread(rCtx, "thr_huge")
		if errHuge2 != nil || tdHuge2 == nil {
			t.Fatalf("C12: second ReadThread on oversized thread failed: %v", errHuge2)
		}
		if gotInc := includeTurnsCalls.Load(); gotInc != 1 {
			t.Fatalf("C12: expected includeTurns=true to be attempted only once for thr_huge, got %d", gotInc)
		}
		if headerOnlyCalls.Load() < 2 || turnsListCalls.Load() < 2 {
			t.Fatalf("C12: expected degraded header+turns/list calls >= 2, got header=%d turnsList=%d",
				headerOnlyCalls.Load(), turnsListCalls.Load())
		}

		// Also verify graceful header-only fallback notice when upstream returns -32601 on thread/turns/list.
		tdNoList, errNoList := svc.ReadThread(rCtx, "thr_huge_nolist")
		if errNoList != nil || tdNoList == nil || len(tdNoList.Turns) == 0 || tdNoList.Turns[0].ID != "history_truncated_notice" {
			t.Fatalf("C12: expected header-only fallback notice when thread/turns/list unsupported, got td=%+v err=%v", tdNoList, errNoList)
		}

		// Sibling active stream thr_stream must NEVER have dropped the main shared connection and must equal "part1-part2"!
		if err := pushActiveWS(map[string]any{
			"jsonrpc": "2.0",
			"method":  "item/agentMessage/delta",
			"params":  map[string]any{"threadId": "thr_stream", "turnId": "ts_1", "itemId": "ms_1", "delta": "part2"},
		}); err != nil {
			t.Fatalf("C12: failed pushing delta to sibling thread after recovery: %v", err)
		}
		deadline = time.Now().Add(1 * time.Second)
		for time.Now().Before(deadline) {
			if snap := svc.State().ActiveTurnSnapshot("thr_stream"); snap != nil && len(snap.Items) > 0 && strings.HasSuffix(snap.Items[0].Text, "part2") {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		snapStream := svc.State().ActiveTurnSnapshot("thr_stream")
		if snapStream == nil || len(snapStream.Items) == 0 || snapStream.Items[0].Text != "part1-part2" {
			gotTxt := ""
			if snapStream != nil && len(snapStream.Items) > 0 {
				gotTxt = snapStream.Items[0].Text
			}
			t.Fatalf("C12: sibling stream lost in-flight tokens! got %q, want exact \"part1-part2\" (wsConnCount=%d resumes=%d)",
				gotTxt, wsConnCount.Load(), unboundedStreamResum.Load())
		}
		if gotConns := wsConnCount.Load(); gotConns != 1 {
			t.Fatalf("C12: main shared WS connection suffered %d unexpected disconnect/reconnects (wsConnCount=%d, want 1)", gotConns-1, gotConns)
		}
		if gotResumes := unboundedStreamResum.Load(); gotResumes != 1 {
			t.Fatalf("C12: expected exact 1 resume on thr_stream (0 duplicate unbounded resumes), got %d", gotResumes)
		}
	})
}
