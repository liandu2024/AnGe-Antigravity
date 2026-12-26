package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type c04BufferSink struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *c04BufferSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *c04BufferSink) Close() error { return nil }

func (s *c04BufferSink) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Len()
}

func (s *c04BufferSink) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

type c04GatedSink struct {
	enteredFirst chan struct{}
	releaseFirst chan struct{}
	closedCh     chan struct{}
	closeOnce    sync.Once

	mu     sync.Mutex
	writes []string
}

func newC04GatedSink() *c04GatedSink {
	return &c04GatedSink{
		enteredFirst: make(chan struct{}),
		releaseFirst: make(chan struct{}),
		closedCh:     make(chan struct{}),
	}
}

func (g *c04GatedSink) Write(p []byte) (int, error) {
	select {
	case <-g.closedCh:
		return 0, io.ErrClosedPipe
	default:
	}

	// Gate the first write until releaseFirst is closed.
	select {
	case <-g.enteredFirst:
	default:
		close(g.enteredFirst)
		select {
		case <-g.releaseFirst:
		case <-g.closedCh:
			return 0, io.ErrClosedPipe
		}
	}

	g.mu.Lock()
	g.writes = append(g.writes, string(p))
	g.mu.Unlock()
	return len(p), nil
}

func (g *c04GatedSink) Close() error {
	g.closeOnce.Do(func() { close(g.closedCh) })
	return nil
}

func (g *c04GatedSink) SnapshotWrites() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, len(g.writes))
	copy(out, g.writes)
	return out
}

// ============================================================================
// C02 Tests
// ============================================================================

func TestC02_MergeThreadDetailHydratesInProgressTurn(t *testing.T) {
	var activeSignal atomic.Bool
	s := NewStateStore(StateCallbacks{
		OnActivityChange: func(active bool) {
			activeSignal.Store(active)
		},
	})

	s.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"old_live","status":"inProgress"}}`))
	s.ResetSessionState()
	if activeSignal.Load() {
		t.Fatal("expected activeSignal=false immediately after ResetSessionState")
	}

	td := ThreadDetail{
		ID: "a",
		Turns: []TurnSnapshot{
			{ID: "hist_done", Status: "completed"},
			{
				ID:     "new",
				Status: "inProgress",
				Items: []TurnItemSnapshot{
					{ID: "msg_1", Type: "agentMessage", Text: "Hello "},
				},
			},
		},
	}
	s.MergeThreadDetail(&td)

	if !td.IsRunning || td.ActiveTurnID != "new" {
		t.Fatalf("MergeThreadDetail failed to recognize inProgress turn: IsRunning=%v ActiveTurnID=%q (want true, \"new\")", td.IsRunning, td.ActiveTurnID)
	}
	if got := s.ActiveTurnID("a"); got != "new" {
		t.Fatalf("StateStore.ActiveTurnID(\"a\") = %q, want \"new\"", got)
	}
	if !activeSignal.Load() {
		t.Fatal("expected PowerGuard OnActivityChange(true) when MergeThreadDetail hydrates an inProgress turn")
	}

	// Live delta arriving after hydration must append onto existing text without dropping "Hello ".
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"new","itemId":"msg_1","delta":"world!"}`))
	td2 := ThreadDetail{ID: "a"}
	s.MergeThreadDetail(&td2)
	if len(td2.Turns) != 1 || len(td2.Turns[0].Items) != 1 || td2.Turns[0].Items[0].Text != "Hello world!" {
		t.Fatalf("expected hydrated turn to preserve & append deltas, got %+v", td2.Turns)
	}
}

func TestC02_ReconnectCalibratesInFlightTurnAndDefersVersionMismatchRestart(t *testing.T) {
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	ctrlDir := ControlDirPath(codexHome)
	if err := os.MkdirAll(ctrlDir, 0700); err != nil {
		t.Fatalf("mkdir ctrlDir: %v", err)
	}
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	ctrlSock := ControlSocketPath(codexHome)
	if err := os.WriteFile(ctrlSock, []byte("mem-sock"), 0600); err != nil {
		t.Fatalf("write placeholder sock file: %v", err)
	}

	cliVerFile := filepath.Join(tmp, "cli_version.txt")
	daemonVerFile := filepath.Join(tmp, "daemon_version.txt")
	restartLogFile := filepath.Join(tmp, "daemon_restarts.log")
	_ = os.WriteFile(cliVerFile, []byte("0.178.0"), 0600)
	_ = os.WriteFile(daemonVerFile, []byte("0.178.0"), 0600)

	binPath := filepath.Join(tmp, "mock-codex-c02")
	script := fmt.Sprintf(`#!/bin/sh
CLI_VER=$(cat %q)
DAEMON_VER=$(cat %q)
if [ "$1" = "--version" ]; then
  echo "codex-cli $CLI_VER"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "--help" ]; then
  printf "Commands:\n  daemon\n  proxy\n"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "version" ]; then
  printf '{"status":"running","backend":"pid","managedCodexVersion":"%%s","cliVersion":"%%s","appServerVersion":"%%s"}\n' "$DAEMON_VER" "$DAEMON_VER" "$DAEMON_VER"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "restart" ]; then
  echo "restart" >> %q
  cp %q %q
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "start" ]; then
  exit 0
fi
exit 1
`, cliVerFile, daemonVerFile, restartLogFile, cliVerFile, daemonVerFile)
	if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
		t.Fatalf("write mock script: %v", err)
	}

	countRestarts := func() int {
		b, err := os.ReadFile(restartLogFile)
		if err != nil || len(bytes.TrimSpace(b)) == 0 {
			return 0
		}
		return len(strings.Split(strings.TrimSpace(string(b)), "\n"))
	}

	memLn := newMemUnixListener(ctrlSock)
	defer memLn.Close()

	var (
		wsMu         sync.Mutex
		wsWriteMu    sync.Mutex
		activeWS     *websocket.Conn
		turnStatus   = "inProgress"
		steeredTurns []string
		connCount    atomic.Int32
	)

	sendToActiveWS := func(v any) {
		b, _ := json.Marshal(v)
		wsMu.Lock()
		ws := activeWS
		wsMu.Unlock()
		if ws != nil {
			wsWriteMu.Lock()
			_ = ws.WriteMessage(websocket.TextMessage, b)
			wsWriteMu.Unlock()
		}
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		connCount.Add(1)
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

		reply := func(v any) {
			b, _ := json.Marshal(v)
			wsWriteMu.Lock()
			_ = ws.WriteMessage(websocket.TextMessage, b)
			wsWriteMu.Unlock()
		}

		for {
			_, raw, rErr := ws.ReadMessage()
			if rErr != nil {
				return
			}
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if json.Unmarshal(raw, &msg) != nil {
				continue
			}
			switch msg.Method {
			case "initialize":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"userAgent": "codex-cli"}})
			case "initialized":
			case "account/read":
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"account":            map[string]any{"type": "chatgpt", "email": "dev@example.com", "planType": "pro"},
						"requiresOpenaiAuth": false,
					},
				})
			case "account/rateLimits/read":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			case "thread/loaded/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"data": []string{"thr_desk"}}})
			case "thread/resume":
				// Simulate real codex daemon returning minimal thread metadata on resume while turns live in thread/read.
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{"id": "thr_desk", "name": "Desktop Running Task", "cwd": "/tmp/desk"},
					},
				})
			case "thread/read":
				wsMu.Lock()
				st := turnStatus
				wsMu.Unlock()
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":   "thr_desk",
							"name": "Desktop Running Task",
							"cwd":  "/tmp/desk",
							"turns": []map[string]any{
								{"id": "turn_desk_1", "status": st},
							},
						},
					},
				})
			case "turn/steer":
				var p struct {
					ExpectedTurnID string `json:"expectedTurnId"`
				}
				_ = json.Unmarshal(msg.Params, &p)
				wsMu.Lock()
				steeredTurns = append(steeredTurns, p.ExpectedTurnID)
				wsMu.Unlock()
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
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
		SentinelInterval: 10 * time.Hour, // disable periodic sentinel; we test reconnect + version mismatch directly
		LaunchctlRunner:  func(context.Context, bool) error { return nil },
		ProcessLister:    func(context.Context) ([]ProcessEntry, error) { return nil, nil },
		UnixSocketDialer: func(dCtx context.Context, _ string) (net.Conn, error) {
			return memLn.Dial(dCtx)
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	// Wait for initial connection + calibration of turn_desk_1.
	deadline := time.Now().Add(3 * time.Second)
	for (svc.State().ActiveTurnID("thr_desk") != "turn_desk_1" || !svc.IsHealthy()) && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if got := svc.State().ActiveTurnID("thr_desk"); got != "turn_desk_1" {
		t.Fatalf("initial connect did not calibrate active turn: got %q, want \"turn_desk_1\"", got)
	}

	// Simulate CLI binary upgrading to 0.179.0 while daemon is still 0.178.0 AND drop the RPC socket mid-turn!
	_ = os.WriteFile(cliVerFile, []byte("0.179.0"), 0600)
	prevConns := connCount.Load()
	wsMu.Lock()
	if activeWS != nil {
		_ = activeWS.Close()
	}
	wsMu.Unlock()

	// Wait for automatic reconnect to complete.
	deadline = time.Now().Add(3 * time.Second)
	for (connCount.Load() <= prevConns || !svc.IsHealthy() || svc.State().ActiveTurnID("thr_desk") != "turn_desk_1") && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}

	if restarts := countRestarts(); restarts != 0 {
		t.Fatalf("daemon must NOT be restarted while turn_desk_1 is inProgress! restarts=%d, want 0", restarts)
	}
	if got := svc.State().ActiveTurnID("thr_desk"); got != "turn_desk_1" {
		t.Fatalf("after reconnect, ActiveTurnID = %q, want \"turn_desk_1\"", got)
	}

	// SteerTurn must route to expectedTurnId="turn_desk_1" instead of failing with 409!
	if err := svc.SteerTurn(ctx, "thr_desk", "turn_desk_1", "keep going", nil, "u-1"); err != nil {
		t.Fatalf("SteerTurn after reconnect failed: %v (want nil)", err)
	}
	wsMu.Lock()
	gotSteers := append([]string(nil), steeredTurns...)
	wsMu.Unlock()
	if len(gotSteers) != 1 || gotSteers[0] != "turn_desk_1" {
		t.Fatalf("expected turn/steer forwarded with expectedTurnId=turn_desk_1, got %v", gotSteers)
	}

	// Complete turn_desk_1 -> service should now drain and perform the deferred daemon restart to 0.179.0!
	wsMu.Lock()
	turnStatus = "completed"
	wsMu.Unlock()
	sendToActiveWS(map[string]any{
		"jsonrpc": "2.0",
		"method":  "turn/completed",
		"params": map[string]any{
			"threadId": "thr_desk",
			"turn":     map[string]any{"id": "turn_desk_1", "status": "completed"},
		},
	})

	deadline = time.Now().Add(3 * time.Second)
	for (countRestarts() == 0 || svc.Status(nil).DaemonVersion != "0.179.0" || !svc.IsHealthy()) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if restarts := countRestarts(); restarts != 1 {
		t.Fatalf("expected exact 1 deferred daemon restart after turn_desk_1 completed, got %d (status=%+v)", restarts, svc.Status(nil))
	}
}

// ============================================================================
// C03 Tests
// ============================================================================

func TestC03_OutOfOrderAndDuplicateTurnLifecycleEvents(t *testing.T) {
	var (
		mu           sync.Mutex
		alerts       []string
		activeSignal bool
	)
	s := NewStateStore(StateCallbacks{
		OnActivityChange: func(active bool) {
			mu.Lock()
			activeSignal = active
			mu.Unlock()
		},
		OnAlert: func(kind, rawThreadID, _, _ string, _ int, _ bool) {
			mu.Lock()
			alerts = append(alerts, kind+":"+rawThreadID)
			mu.Unlock()
		},
	})

	// 1. Complete t1 BEFORE late turn/started arrives (out-of-order completion before start).
	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t1","status":"completed"}}`))
	if got := s.ActiveTurnID("a"); got != "" {
		t.Fatalf("after t1 completed, ActiveTurnID = %q, want empty", got)
	}

	// Late turn/started and late delta for already-completed t1 MUST NOT resurrect t1!
	s.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t1","status":"inProgress"}}`))
	if got := s.ActiveTurnID("a"); got != "" {
		t.Fatalf("late turn/started resurrected completed turn t1: ActiveTurnID = %q, want empty", got)
	}
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","delta":"late"}`))
	if got := s.ActiveTurnID("a"); got != "" {
		t.Fatalf("late delta resurrected completed turn t1: ActiveTurnID = %q, want empty", got)
	}

	// Duplicate turn/completed for t1 MUST NOT emit a duplicate OnAlert!
	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t1","status":"completed"}}`))
	mu.Lock()
	gotAlerts1 := append([]string(nil), alerts...)
	gotActive1 := activeSignal
	mu.Unlock()
	if len(gotAlerts1) != 1 || gotAlerts1[0] != "done:a" {
		t.Fatalf("expected exact 1 done alert for t1 despite duplicate completion, got %v", gotAlerts1)
	}
	if gotActive1 {
		t.Fatal("expected activeSignal=false while no turn is active")
	}

	// 2. Start t2 on thread "a", then deliver a late turn/completed for an older turn "t0" AND duplicate "t1":
	// t2 MUST remain active and keep PowerGuard active!
	s.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t2","status":"inProgress"}}`))
	if got := s.ActiveTurnID("a"); got != "t2" {
		t.Fatalf("expected ActiveTurnID=t2, got %q", got)
	}

	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t0","status":"completed"}}`))
	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t1","status":"completed"}}`))

	if got := s.ActiveTurnID("a"); got != "t2" {
		t.Fatalf("late turn/completed for older turn wiped active turn t2! ActiveTurnID = %q, want \"t2\"", got)
	}
	mu.Lock()
	gotActive2 := activeSignal
	mu.Unlock()
	if !gotActive2 {
		t.Fatal("expected activeSignal=true while t2 is still running")
	}

	// Completing t2 itself clears ActiveTurnID and turns activeSignal false.
	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t2","status":"completed"}}`))
	if got := s.ActiveTurnID("a"); got != "" {
		t.Fatalf("expected ActiveTurnID empty after t2 completed, got %q", got)
	}
	mu.Lock()
	gotActive3 := activeSignal
	mu.Unlock()
	if gotActive3 {
		t.Fatal("expected activeSignal=false after t2 completed")
	}
}

func TestC03_StartTurnPostResponseDoesNotResurrectCompletedTurn(t *testing.T) {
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

	doneServer := make(chan struct{})
	go func() {
		defer close(doneServer)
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
			case "thread/resume":
				b, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"thread": map[string]any{"id": "thr_fast"}},
				})
				_, _ = s2cW.Write(append(b, '\n'))
			case "turn/start":
				// Push turn/started + turn/completed BEFORE returning the turn/start RPC result!
				n1, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"method":  "turn/started",
					"params":  map[string]any{"threadId": "thr_fast", "turn": map[string]any{"id": "turn_fast_1", "status": "inProgress"}},
				})
				_, _ = s2cW.Write(append(n1, '\n'))
				n2, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"method":  "turn/completed",
					"params":  map[string]any{"threadId": "thr_fast", "turn": map[string]any{"id": "turn_fast_1", "status": "completed"}},
				})
				_, _ = s2cW.Write(append(n2, '\n'))
				time.Sleep(25 * time.Millisecond)
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"turn": map[string]any{"id": "turn_fast_1", "status": "inProgress"}},
				})
				_, _ = s2cW.Write(append(resp, '\n'))
				return
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := svc.StartTurn(ctx, StartTurnParams{ThreadID: "thr_fast", Prompt: "quick task"}, false)
	if err != nil {
		t.Fatalf("StartTurn failed: %v", err)
	}
	<-doneServer

	if got := svc.State().ActiveTurnID("thr_fast"); got != "" {
		t.Fatalf("StartTurn post-RPC fallback resurrected already-completed turn_fast_1! ActiveTurnID=%q, want empty", got)
	}
}

// ============================================================================
// C04 Tests
// ============================================================================

func TestC04_PreCanceledAndQueuedCanceledRPCWriteZeroBytes(t *testing.T) {
	// 1. Pre-canceled ctx on raw zero-initialized rpcConn (matches reproduce.py TestReviewCancel).
	sink := &c04BufferSink{}
	rawConn := &rpcConn{
		stdin:   sink,
		pending: make(map[string]*pendingCall),
	}
	preCtx, preCancel := context.WithCancel(context.Background())
	preCancel()

	err := rawConn.Call(preCtx, "turn/start", map[string]any{"threadId": "thr_mock"}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if sink.Len() != 0 {
		t.Fatalf("pre-canceled RPC MUST write 0 bytes, wrote %d bytes: %s", sink.Len(), sink.String())
	}

	// 2. Canceled while queued behind another writer holding the write lock -> 0 bytes written for caller 2.
	gated := newC04GatedSink()
	s2cR, s2cW := io.Pipe()
	defer s2cW.Close()
	conn := newRPCConn(gated, s2cR, nil, nil, nil)
	defer conn.Close()

	// Answer caller 1 as soon as gated writer is released.
	call1Done := make(chan error, 1)
	go func() {
		ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel1()
		call1Done <- conn.Call(ctx1, "account/read", map[string]any{}, nil)
	}()

	select {
	case <-gated.enteredFirst:
	case <-time.After(1 * time.Second):
		t.Fatal("caller 1 did not enter write")
	}

	// Queue caller 2 while caller 1 holds the write lock, then cancel caller 2 BEFORE releasing caller 1.
	ctx2, cancel2 := context.WithCancel(context.Background())
	call2Done := make(chan error, 1)
	go func() {
		call2Done <- conn.Call(ctx2, "turn/start", map[string]any{"threadId": "thr_queued"}, nil)
	}()
	time.Sleep(25 * time.Millisecond)
	cancel2()

	select {
	case err2 := <-call2Done:
		if !errors.Is(err2, context.Canceled) {
			t.Fatalf("expected caller 2 to abort with context.Canceled while queued, got %v", err2)
		}
	case <-time.After(400 * time.Millisecond):
		close(gated.releaseFirst)
		t.Fatal("caller 2 remained blocked on write lock after its context was canceled")
	}

	// Release caller 1 and send its RPC response so caller 1 completes cleanly.
	close(gated.releaseFirst)
	resp1, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{}})
	_, _ = s2cW.Write(append(resp1, '\n'))
	if err1 := <-call1Done; err1 != nil {
		t.Fatalf("caller 1 unexpected error: %v", err1)
	}

	writes := gated.SnapshotWrites()
	for _, w := range writes {
		if strings.Contains(w, "turn/start") || strings.Contains(w, "thr_queued") {
			t.Fatalf("canceled queued caller 2 MUST write 0 bytes, but found payload in wire writes: %s", w)
		}
	}
}

func TestC04_BlockedDownstreamWriteEnforcesDeadlineWithoutPermanentHang(t *testing.T) {
	// Downstream never reads from c2sR -> io.Pipe blocks immediately on Write!
	c2sR, c2sW := io.Pipe()
	defer c2sR.Close()
	s2cR, s2cW := io.Pipe()
	defer s2cW.Close()

	conn := newRPCConn(c2sW, s2cR, nil, nil, nil)
	defer conn.Close()

	ctx1, cancel1 := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel1()

	errCh := make(chan error, 1)
	go func() {
		errCh <- conn.Call(ctx1, "turn/start", map[string]any{
			"threadId": "thr_blocked",
			"padding":  strings.Repeat("X", 128*1024),
		}, nil)
	}()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected deadline error on blocked pipe write, got nil")
		}
	case <-time.After(600 * time.Millisecond):
		_ = c2sW.Close()
		_ = conn.Close()
		t.Fatal("conn.Call hung past write deadline on unresponsive downstream pipe")
	}

	// Subsequent call must NOT deadlock on the write lock.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel2()
	err2Ch := make(chan error, 1)
	go func() {
		err2Ch <- conn.Call(ctx2, "model/list", map[string]any{}, nil)
	}()
	select {
	case err2 := <-err2Ch:
		if err2 == nil {
			t.Fatal("expected subsequent call after hung pipe teardown to fail fast, got nil")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("subsequent call deadlocked after prior write timeout")
	}
}

func TestC04_StartTurnBlocksOnResumeFailureAndReconcilesUnknownTurnStart(t *testing.T) {
	// Part 1: Blocking ResumeThread error (e.g., thread not found) MUST stop StartTurn with 0 turn/start writes.
	c2sR1, c2sW1 := io.Pipe()
	s2cR1, s2cW1 := io.Pipe()
	defer c2sR1.Close()
	defer s2cW1.Close()

	svc1 := NewService(ServiceConfig{GOOS: "darwin"})
	conn1 := newRPCConn(c2sW1, s2cR1, svc1.State().HandleNotification, svc1.State().HandleServerRequest, nil)
	defer conn1.Close()
	svc1.mu.Lock()
	svc1.enabled = true
	svc1.conn = conn1
	svc1.mu.Unlock()

	var turnStartCalls1 atomic.Int32
	go func() {
		dec := json.NewDecoder(c2sR1)
		for {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if err := dec.Decode(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "thread/resume":
				b, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"error":   map[string]any{"code": -32602, "message": "thread not found"},
				})
				_, _ = s2cW1.Write(append(b, '\n'))
			case "turn/start":
				turnStartCalls1.Add(1)
				b, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"turn": map[string]any{"id": "turn_bad", "status": "inProgress"}},
				})
				_, _ = s2cW1.Write(append(b, '\n'))
			}
		}
	}()

	ctx1, cancel1 := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel1()
	_, err := svc1.StartTurn(ctx1, StartTurnParams{ThreadID: "thr_missing", Prompt: "hello"}, false)
	if err == nil {
		t.Fatal("expected StartTurn to return blocking ResumeThread error when thread is not found, got nil")
	}
	if got := turnStartCalls1.Load(); got != 0 {
		t.Fatalf("expected 0 turn/start RPCs after blocking ResumeThread error, got %d", got)
	}

	// Part 2a: turn/start times out and thread/read reveals an UNRELATED running turn (no matching userMessage):
	// local running state MUST recover to turn_other_desk, while StartTurn MUST return ErrTurnStartOutcomeUnknown
	// so the caller never clears an unconfirmed mobile draft!
	c2sR2, c2sW2 := io.Pipe()
	s2cR2, s2cW2 := io.Pipe()
	defer c2sR2.Close()
	defer s2cW2.Close()

	svc2 := NewService(ServiceConfig{GOOS: "darwin"})
	conn2 := newRPCConn(c2sW2, s2cR2, svc2.State().HandleNotification, svc2.State().HandleServerRequest, nil)
	defer conn2.Close()
	svc2.mu.Lock()
	svc2.enabled = true
	svc2.conn = conn2
	svc2.mu.Unlock()

	var (
		readPhase      atomic.Int32 // 0=unrelated, 1=same-text-no-proof, 2=unique-submission-proof
		muSubm         sync.Mutex
		lastSubmission string
	)
	go func() {
		dec := json.NewDecoder(c2sR2)
		for {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := dec.Decode(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "thread/resume":
				b, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"thread": map[string]any{"id": "thr_rec"}},
				})
				_, _ = s2cW2.Write(append(b, '\n'))
			case "turn/start":
				var p struct {
					ClientSubmissionID string `json:"clientSubmissionId"`
				}
				_ = json.Unmarshal(msg.Params, &p)
				muSubm.Lock()
				lastSubmission = p.ClientSubmissionID
				muSubm.Unlock()
				// Simulate response delayed/lost beyond caller's 90ms timeout.
			case "thread/read":
				phase := readPhase.Load()
				turnID := "turn_other_desk"
				userText := "unrelated desktop request"
				turnObj := map[string]any{
					"id":     turnID,
					"status": "inProgress",
					"items": []map[string]any{
						{"id": "u1", "type": "userMessage", "text": userText},
					},
				}
				switch phase {
				case 1:
					turnObj["id"] = "turn_same_text_desk"
					turnObj["items"] = []map[string]any{
						{"id": "u2", "type": "userMessage", "text": "run once"},
					}
				case 2:
					muSubm.Lock()
					submID := lastSubmission
					muSubm.Unlock()
					turnObj["id"] = "turn_rec_1"
					turnObj["clientSubmissionId"] = submID
					turnObj["items"] = []map[string]any{
						{
							"id":                 "u3",
							"type":               "userMessage",
							"text":               "run once",
							"clientSubmissionId": submID,
						},
					}
				}
				b, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":    "thr_rec",
							"turns": []map[string]any{turnObj},
						},
					},
				})
				_, _ = s2cW2.Write(append(b, '\n'))
			}
		}
	}()

	shortCtxUnrelated, shortCancelUnrelated := context.WithTimeout(context.Background(), 90*time.Millisecond)
	defer shortCancelUnrelated()
	unrelatedTurn, unrelatedErr := svc2.StartTurn(shortCtxUnrelated, StartTurnParams{ThreadID: "thr_rec", Prompt: "run once"}, false)
	if !errors.Is(unrelatedErr, ErrTurnStartOutcomeUnknown) || unrelatedTurn != nil {
		t.Fatalf("expected unrelated turn after timeout to return ErrTurnStartOutcomeUnknown (preserving draft), got turn=%+v err=%v", unrelatedTurn, unrelatedErr)
	}
	if got := svc2.State().ActiveTurnID("thr_rec"); got != "turn_other_desk" {
		t.Fatalf("expected local running state to sync to turn_other_desk despite unconfirmed caller turn, got %q", got)
	}

	// Part 2b-1: Same text ("run once") without a matching unique submission proof MUST NOT claim success,
	// returning ErrTurnStartOutcomeUnknown while syncing local active state to turn_same_text_desk!
	readPhase.Store(1)
	shortCtxSameText, shortCancelSameText := context.WithTimeout(context.Background(), 90*time.Millisecond)
	defer shortCancelSameText()
	sameTextTurn, sameTextErr := svc2.StartTurn(shortCtxSameText, StartTurnParams{ThreadID: "thr_rec", Prompt: "run once"}, false)
	if !errors.Is(sameTextErr, ErrTurnStartOutcomeUnknown) || sameTextTurn != nil {
		t.Fatalf("expected same-text turn without unique proof to return ErrTurnStartOutcomeUnknown, got turn=%+v err=%v", sameTextTurn, sameTextErr)
	}
	if got := svc2.State().ActiveTurnID("thr_rec"); got != "turn_same_text_desk" {
		t.Fatalf("expected local running state to sync to turn_same_text_desk, got %q", got)
	}

	// Part 2b-2: When thread/read carries the unique submission proof matching this StartTurn call,
	// StartTurn confirms delivery and recovers turn_rec_1.
	readPhase.Store(2)
	shortCtxMatch, shortCancelMatch := context.WithTimeout(context.Background(), 90*time.Millisecond)
	defer shortCancelMatch()
	recoveredTurn, recErr := svc2.StartTurn(shortCtxMatch, StartTurnParams{ThreadID: "thr_rec", Prompt: "run once"}, false)
	if recErr != nil || recoveredTurn == nil || recoveredTurn.ID != "turn_rec_1" {
		t.Fatalf("expected StartTurn to reconcile uniquely proven in-flight turn_rec_1 via thread/read after timeout, got turn=%+v err=%v", recoveredTurn, recErr)
	}
	if got := svc2.State().ActiveTurnID("thr_rec"); got != "turn_rec_1" {
		t.Fatalf("expected reconciled ActiveTurnID=turn_rec_1, got %q", got)
	}
}
