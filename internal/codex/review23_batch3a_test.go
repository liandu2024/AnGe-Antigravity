package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func review23PipeService(t *testing.T, server func(rpcEnvelope) string) *Service {
	t.Helper()
	s := NewService(ServiceConfig{GOOS: "darwin"})
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	conn := newRPCConn(c2sW, s2cR, s.State().HandleNotification, s.State().HandleServerRequest, nil)
	s.mu.Lock()
	s.conn = conn
	s.enabled = true
	s.mu.Unlock()
	t.Cleanup(func() {
		_ = conn.Close()
		_ = s2cW.Close()
		_ = c2sR.Close()
		_ = s2cR.Close()
		s.State().Close()
	})
	go func() {
		dec := json.NewDecoder(c2sR)
		for {
			var e rpcEnvelope
			if err := dec.Decode(&e); err != nil {
				return
			}
			if resp := server(e); resp != "" {
				_, _ = fmt.Fprintf(s2cW, "{\"id\":%s,%s}\n", e.ID, resp)
			}
		}
	}()
	return s
}

func TestReview23_C02_PaginationReadFailureContradictionAndDrainGate(t *testing.T) {
	t.Run("paginated_loaded_list_discovers_active_turn_on_page_2", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/loaded/list":
				if !strings.Contains(string(e.Params), `"cursor"`) {
					return `"result":{"data":["x"],"nextCursor":"page2"}`
				}
				return `"result":{"data":["y"],"nextCursor":""}`
			case "thread/resume":
				if strings.Contains(string(e.Params), `"x"`) {
					return `"result":{"thread":{"id":"x","turns":[{"id":"x1","status":"completed"}]}}`
				}
				return `"result":{"thread":{"id":"y","turns":[{"id":"y1","status":"inProgress"}]}}`
			}
			return `"result":{}`
		})
		s.bootstrapConnectedState(context.Background(), s.conn)
		if got := s.State().ActiveTurnID("y"); got != "y1" {
			t.Fatalf("C02: expected page-2 active turn y1 to be calibrated, got %q", got)
		}
		if s.State().CanSafelyRotateDaemon() {
			t.Fatalf("C02: CanSafelyRotateDaemon() = true while page-2 thread y is running turn y1")
		}
	})

	t.Run("duplicate_cursor_cycle_marks_uncalibrated", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/loaded/list" {
				return `"result":{"data":["x"],"nextCursor":"loop_cursor"}`
			}
			if e.Method == "thread/resume" {
				return `"result":{"thread":{"id":"x","turns":[{"id":"x1","status":"completed"}]}}`
			}
			return `"result":{}`
		})
		s.bootstrapConnectedState(context.Background(), s.conn)
		if s.State().IsActivityCalibrated() || s.State().CanSafelyRotateDaemon() {
			t.Fatalf("C02: duplicate nextCursor cycle must stay uncalibrated, got calibrated=%v canRotate=%v",
				s.State().IsActivityCalibrated(), s.State().CanSafelyRotateDaemon())
		}
	})

	t.Run("thread_read_failure_or_active_status_contradiction_stays_uncalibrated", func(t *testing.T) {
		var failRead atomic.Bool
		failRead.Store(true)
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/loaded/list":
				return `"result":{"data":["y"]}`
			case "thread/resume":
				if failRead.Load() {
					return `"result":{"thread":{"id":"y","status":{"type":"active"}}}`
				}
				return `"result":{"thread":{"id":"y","status":{"type":"idle"}}}`
			case "thread/read":
				if failRead.Load() {
					return `"error":{"code":-32000,"message":"temporary error"}`
				}
				return `"result":{"thread":{"id":"y","status":{"type":"idle"},"turns":[{"id":"y1","status":"completed"}]}}`
			}
			return `"result":{}`
		})
		s.bootstrapConnectedState(context.Background(), s.conn)
		if s.State().IsActivityCalibrated() || s.State().CanSafelyRotateDaemon() {
			t.Fatalf("C02: failed thread/read on active thread y must NOT mark calibrated! calibrated=%v canRotate=%v",
				s.State().IsActivityCalibrated(), s.State().CanSafelyRotateDaemon())
		}

		// Once transient read failure clears, retry calibration can succeed and allow rotation.
		failRead.Store(false)
		s.bootstrapConnectedState(context.Background(), s.conn)
		if !s.State().IsActivityCalibrated() || !s.State().CanSafelyRotateDaemon() {
			t.Fatalf("C02: expected clean idle calibration to allow rotation, calibrated=%v canRotate=%v",
				s.State().IsActivityCalibrated(), s.State().CanSafelyRotateDaemon())
		}
	})

	t.Run("draining_never_triggers_restart_while_uncalibrated", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string { return `"result":{}` })
		s.mu.Lock()
		s.drainingForUpgrade = true
		s.mu.Unlock()
		s.State().HandleNotification("turn/completed", json.RawMessage(`{"threadId":"x","turn":{"id":"x1","status":"completed"}}`))
		select {
		case restart := <-s.reconnectCh:
			if restart {
				t.Fatalf("C02: draining triggered daemon restart while IsActivityCalibrated=%v", s.State().IsActivityCalibrated())
			}
		default:
		}
	})
}

func TestReview23_C03_ConcurrentLateTurnDeltaCompletionAndEpochIsolation(t *testing.T) {
	s := NewStateStore(StateCallbacks{})
	defer s.Close()

	s.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t1","status":"inProgress"}}`))
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","delta":"first-"}`))
	s.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t2","status":"inProgress"}}`))
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t2","itemId":"m2","delta":"second"}`))

	// Late delta for t1 must append ONLY to t1's m1 and NEVER flip ActiveTurnID("a") away from t2!
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","delta":"late"}`))
	if got := s.ActiveTurnID("a"); got != "t2" {
		t.Fatalf("C03: late delta for t1 flipped ActiveTurnID(\"a\") to %q, want \"t2\"", got)
	}

	// Late turn/completed for t1 must terminate ONLY t1 while ActiveTurnID("a") remains "t2"!
	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t1","status":"completed"}}`))
	if got := s.ActiveTurnID("a"); got != "t2" {
		t.Fatalf("C03: late turn/completed for t1 wiped ActiveTurnID(\"a\")=%q, want \"t2\"", got)
	}

	// Completed t1 must preserve "first-late" and never accept post-completion resurrection deltas.
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","delta":"-ghost"}`))
	td := ThreadDetail{
		ID: "a",
		Turns: []TurnSnapshot{
			{ID: "t1", Status: "inProgress"},
			{ID: "t2", Status: "inProgress"},
		},
	}
	s.MergeThreadDetail(&td)
	if !td.IsRunning || td.ActiveTurnID != "t2" {
		t.Fatalf("C03: expected thread a still running t2, got IsRunning=%v ActiveTurnID=%q", td.IsRunning, td.ActiveTurnID)
	}
	var gotT1, gotT2 string
	for _, tr := range td.Turns {
		if tr.ID == "t1" && len(tr.Items) > 0 {
			gotT1 = tr.Items[0].Text
			if tr.Status != "completed" {
				t.Fatalf("C03: expected t1 status=completed, got %q", tr.Status)
			}
		}
		if tr.ID == "t2" && len(tr.Items) > 0 {
			gotT2 = tr.Items[0].Text
		}
	}
	if gotT1 != "first-late" || gotT2 != "second" {
		t.Fatalf("C03: unexpected turn texts t1=%q (want \"first-late\") t2=%q (want \"second\")", gotT1, gotT2)
	}

	// Legitimate first-frame delta before turn/started on idle thread "b" must still display.
	s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"b","turnId":"tb1","itemId":"mb1","delta":"early"}`))
	if got := s.ActiveTurnID("b"); got != "tb1" {
		t.Fatalf("C03: first-frame delta on idle thread b did not register tb1: got %q", got)
	}

	// Late notification from an older connection epoch must be ignored without mutating current state.
	oldEpoch := s.CurrentConnEpoch()
	curEpoch := s.AdvanceConnEpoch()
	s.HandleNotificationForEpoch(oldEpoch, "turn/started", json.RawMessage(`{"threadId":"c","turn":{"id":"tc_stale","status":"inProgress"}}`))
	if got := s.ActiveTurnID("c"); got != "" {
		t.Fatalf("C03: stale connEpoch=%d notification mutated current epoch=%d state: got %q", oldEpoch, curEpoch, got)
	}
	s.HandleNotificationForEpoch(curEpoch, "turn/started", json.RawMessage(`{"threadId":"c","turn":{"id":"tc_live","status":"inProgress"}}`))
	if got := s.ActiveTurnID("c"); got != "tc_live" {
		t.Fatalf("C03: current connEpoch=%d notification failed to start tc_live: got %q", curEpoch, got)
	}
}

func TestReview23_C04_TurnStartAttributionAndPartialThreadRecovery(t *testing.T) {
	// The in-memory peer deliberately drops only the turn/start reply.
	// Allow preceding thread/start and thread/resume to complete under -race.
	t.Run("unrelated_desktop_turn_returns_unknown_error_while_syncing_running_state", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/resume":
				return `"result":{"thread":{"id":"a"}}`
			case "turn/start":
				return ""
			case "thread/read":
				return `"result":{"thread":{"id":"a","turns":[{"id":"other","status":"inProgress","items":[{"id":"o","type":"userMessage","text":"OTHER DESKTOP REQUEST"}]}]}}`
			}
			return `"result":{}`
		})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		got, err := s.StartTurn(ctx, StartTurnParams{ThreadID: "a", Prompt: "USER MOBILE REQUEST"}, false)
		if err == nil {
			t.Fatalf("C04: unrelated desktop turn falsely confirmed mobile StartTurn! got=%+v", got)
		}
		if !errors.Is(err, ErrTurnStartOutcomeUnknown) {
			t.Fatalf("C04: expected ErrTurnStartOutcomeUnknown, got %v", err)
		}
		if active := s.State().ActiveTurnID("a"); active != "other" {
			t.Fatalf("C04: expected local running state synced to \"other\", got %q", active)
		}
	})

	t.Run("start_thread_first_turn_timeout_returns_created_thread_identity_in_http_error", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/start":
				return `"result":{"thread":{"id":"thr_created_99","name":"Created Thread","cwd":"/repo"}}`
			case "thread/resume":
				return `"result":{"thread":{"id":"thr_created_99"}}`
			case "turn/start":
				return ""
			case "thread/read":
				return `"result":{"thread":{"id":"thr_created_99","turns":[]}}`
			}
			return `"result":{}`
		})
		h := NewHandler(s)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		req := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads", strings.NewReader(`{"cwd":"/repo","prompt":"init project"}`)).WithContext(ctx)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code >= 200 && rec.Code < 300 {
			t.Fatalf("C04: expected non-2xx error when first turn outcome is unknown, got %d %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Error  string        `json:"error"`
			Thread *ThreadDetail `json:"thread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal response: %v (%s)", err, rec.Body.String())
		}
		if body.Thread == nil || body.Thread.ID != "thr_created_99" {
			t.Fatalf("C04: expected created thread thr_created_99 in error payload for client recovery, got %s", rec.Body.String())
		}
	})
}

func TestReview23_C18_ProcessExecutableVerificationRejectsArgsHelpersReuseAndUnverified(t *testing.T) {
	const bundle = "/Applications/ChatGPT.app"
	const mainExe = "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"
	const pyCmd = "/usr/bin/python3 script.py --app=/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"
	procs := []ProcessEntry{{PID: 123, Command: pyCmd, ElapsedSec: 150}}

	targets, order := findChatGPTMainTargets(procs, bundle)
	if len(targets) != 0 || len(order) != 0 {
		t.Fatalf("C18: python --app=.../ChatGPT must NOT match findChatGPTMainTargets: targets=%+v order=%v", targets, order)
	}

	// Even if a caller manually passes a forged target snapshot, defaultQuitChatGPTApp MUST send 0 signals!
	forgedTargets := map[int]ProcessTarget{
		123: {PID: 123, ExePath: mainExe, InitialElapsedSec: 150},
	}
	var signaled []int
	svc := NewService(ServiceConfig{
		GOOS:             "darwin",
		ProcessSignaler:  func(pid int, _ syscall.Signal) error { signaled = append(signaled, pid); return nil },
		QuitGraceTimeout: time.Millisecond,
		QuitPollInterval: time.Millisecond,
		QuitPostTermWait: time.Millisecond,
	})
	_ = svc.defaultQuitChatGPTApp(context.Background(), func(context.Context) ([]ProcessEntry, error) {
		return procs, nil
	}, bundle, forgedTargets, []int{123})
	if len(signaled) > 0 {
		t.Fatalf("C18: defaultQuitChatGPTApp signaled %v for python command %q", signaled, pyCmd)
	}

	// When ProcessVerifier reports spoofed/unreadable kernel executable image, abort with error and 0 signals!
	spoofedProcs := []ProcessEntry{{PID: 888, Command: mainExe, ElapsedSec: 200}}
	spoofTargets, spoofOrder := findChatGPTMainTargets(spoofedProcs, bundle)
	var spoofSignaled []int
	svcVerifierFail := NewService(ServiceConfig{
		GOOS:               "darwin",
		AppleScriptQuitter: func(context.Context, string) error { return nil },
		ProcessVerifier: func(_ context.Context, entry ProcessEntry, _ string) error {
			return fmt.Errorf("proc_pidpath mismatch for pid %d: real=/usr/bin/python3", entry.PID)
		},
		ProcessSignaler:  func(pid int, _ syscall.Signal) error { spoofSignaled = append(spoofSignaled, pid); return nil },
		QuitGraceTimeout: time.Millisecond,
		QuitPollInterval: time.Millisecond,
		QuitPostTermWait: time.Millisecond,
	})
	qErr := svcVerifierFail.defaultQuitChatGPTApp(context.Background(), func(context.Context) ([]ProcessEntry, error) {
		return spoofedProcs, nil
	}, bundle, spoofTargets, spoofOrder)
	if qErr == nil || len(spoofSignaled) != 0 {
		t.Fatalf("C18: expected ProcessVerifier failure to abort with 0 signals, got err=%v signaled=%v", qErr, spoofSignaled)
	}

	// Verify real macOS kernel executable inspection against our own running test binary (positive + negative).
	if selfExe, err := os.Executable(); err == nil && selfExe != "" {
		if vErr := verifyDarwinProcessExecutableOS(context.Background(), os.Getpid(), selfExe); vErr != nil {
			t.Fatalf("C18: expected verifyDarwinProcessExecutableOS to match os.Executable()=%q, got %v", selfExe, vErr)
		}
		if vErr := verifyDarwinProcessExecutableOS(context.Background(), os.Getpid(), mainExe); vErr == nil {
			t.Fatalf("C18: expected verifyDarwinProcessExecutableOS to reject os.Getpid() against %q", mainExe)
		}
	}
}

func TestReview23_C05_AlertWorkerLifecycleIsolationAcrossCloseAndRestart(t *testing.T) {
	oldStarted := make(chan struct{})
	oldDone := make(chan struct{})
	newStarted := make(chan struct{})
	newDone := make(chan struct{})
	dismissed := make(chan struct{})

	s := NewStateStore(StateCallbacks{
		OnAlert: func(_, _, _, summary string, _ int, _ bool) {
			if summary == "old" {
				close(oldStarted)
				<-oldDone
			} else if summary == "new" {
				close(newStarted)
				<-newDone
			}
		},
		OnDismissApproval: func(_, _ string) {
			close(dismissed)
		},
	})
	defer s.Close()

	s.enqueueAlert("action", "a", "", "old", 0, false)
	<-oldStarted
	// Close times out after 150ms while "old" is still blocked; StartAlerts starts a fresh lifecycle.
	s.Close()
	s.StartAlerts()

	s.enqueueAlert("action", "a", "", "new", 0, false)
	<-newStarted
	s.enqueueDismissApproval("a", "key")

	// Unblock old worker while "new" is still running: old worker must NOT steal OnDismissApproval from new queue!
	close(oldDone)
	select {
	case <-dismissed:
		t.Fatal("C05: old worker consumed OnDismissApproval from new lifecycle before new OnAlert finished")
	case <-time.After(80 * time.Millisecond):
	}

	close(newDone)
	select {
	case <-dismissed:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("C05: new worker did not deliver OnDismissApproval after new OnAlert completed")
	}
}

func TestReview23_C08_C17_DisconnectRetainsPendingDelayedReplayRebindsAndCanonicalDiff(t *testing.T) {
	t.Run("disconnect_retains_pending_approval", func(t *testing.T) {
		s := NewStateStore(StateCallbacks{})
		defer s.Close()
		s.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","command":"echo hi"}`))
		if before := len(s.PendingApprovals("")); before != 1 {
			t.Fatalf("expected 1 pending approval before disconnect, got %d", before)
		}
		s.HandleTransportDisconnect()
		if after := len(s.PendingApprovals("")); after != 1 {
			t.Fatalf("C08: HandleTransportDisconnect dropped pending approval: got %d, want 1", after)
		}
	})

	t.Run("delayed_replay_after_reconnect_rebinds_in_place_and_allows_resubmit", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/loaded/list":
				return `"result":{"data":["a"]}`
			case "thread/resume":
				return `"result":{"thread":{"id":"a","status":{"type":"active","activeFlags":["waitingOnApproval"]},"turns":[{"id":"t1","status":"inProgress"}]}}`
			}
			return `"result":{}`
		})
		st := s.State()
		req := json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"cmd1","command":"echo 1"}`)
		st.HandleServerRequest(json.RawMessage("101"), "item/commandExecution/requestApproval", req)

		oldSink := &c04BufferSink{}
		oldConn := &rpcConn{stdin: oldSink, pending: make(map[string]*pendingCall), doneCh: make(chan struct{})}
		if _, err := st.SubmitApproval(oldConn, "a_t1_cmd1", "accept", nil, false); err != nil {
			t.Fatalf("initial SubmitApproval: %v", err)
		}

		st.HandleTransportDisconnect()
		s.bootstrapConnectedState(context.Background(), s.conn)
		// Delayed replay on new connection using the SAME numeric RPC ID 101!
		st.HandleServerRequest(json.RawMessage("101"), "item/commandExecution/requestApproval", req)

		pending := st.PendingApprovals("a")
		if len(pending) != 1 {
			t.Fatalf("C17: expected exact 1 pending approval after delayed replay, got %d (%+v)", len(pending), pending)
		}
		newSink := &c04BufferSink{}
		newConn := &rpcConn{stdin: newSink, pending: make(map[string]*pendingCall), doneCh: make(chan struct{})}
		if _, err := st.SubmitApproval(newConn, "a_t1_cmd1", "accept", nil, false); err != nil {
			t.Fatalf("C17: expected rebound approval to be submittable on newConn, got %v", err)
		}
		if newSink.Len() == 0 {
			t.Fatal("C17: expected JSON-RPC response written to newConn after rebind")
		}
	})

	t.Run("canonical_path_and_turn_isolation_for_file_change_preview", func(t *testing.T) {
		diff := "diff --git a/foo.txt b/foo.txt\n--- a/foo.txt\n+++ b/foo.txt\n+RIGHT\ndiff --git a/other/foo.txt b/other/foo.txt\n--- a/other/foo.txt\n+++ b/other/foo.txt\n+WRONG\n"
		_, preview, unavail := resolvePerItemFileChangePreviewInputs(nil, "/repo/foo.txt", "", nil, diff, "", "/repo")
		if unavail || !strings.Contains(preview, "+RIGHT") || strings.Contains(preview, "+WRONG") {
			t.Fatalf("C17: canonical path preview mismatch: unavail=%v preview=%q", unavail, preview)
		}

		// Ambiguous relative path without wsPath must mark previewUnavailable=true instead of guessing!
		_, ambPreview, ambUnavail := resolvePerItemFileChangePreviewInputs(nil, "foo.txt", "", nil, diff, "", "")
		if !ambUnavail || ambPreview != "" {
			t.Fatalf("C17: ambiguous relative foo.txt without cwd must set previewUnavailable=true, got unavail=%v preview=%q", ambUnavail, ambPreview)
		}

		// Wrong-turn isolation: t1 approval must NOT read t2's active item with same itemId!
		st := NewStateStore(StateCallbacks{})
		defer st.Close()
		st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t2","status":"inProgress"}}`))
		st.HandleNotification("item/started", json.RawMessage(`{"threadId":"a","turnId":"t2","item":{"id":"cmd","type":"fileChange","changes":[{"path":"new.txt","diff":"+t2_wrong_turn_change"}]}}`))
		st.HandleServerRequest(json.RawMessage("1"), "item/fileChange/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"cmd"}`))
		appr := st.PendingApprovals("a")
		if len(appr) != 1 || appr[0].Preview == nil {
			t.Fatalf("expected 1 approval with preview struct, got %+v", appr)
		}
		if strings.Contains(appr[0].Preview.DiffPreview, "t2_wrong_turn_change") || !appr[0].Preview.PreviewUnavailable {
			t.Fatalf("C17: t1 approval leaked t2 item diff! preview=%+v", appr[0].Preview)
		}
	})
}

func TestReview23_C06_C09_AtomicSeqOffsetsSubscriberByteBudgetAndUTF8Boundary(t *testing.T) {
	t.Run("snapshot_plus_subsequent_delta_never_duplicates_pre_snapshot_chunk", func(t *testing.T) {
		s := NewStateStore(StateCallbacks{})
		defer s.Close()
		sub, unsub := s.Subscribe()
		defer unsub()

		s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","delta":"A"}`))
		td := ThreadDetail{ID: "a"}
		s.MergeThreadDetail(&td)
		s.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"m1","delta":"B"}`))

		ev := sub.Drain()
		out := td.Turns[0].Items[0].Text
		for _, e := range ev {
			if e.Seq > td.Seq {
				out += e.Delta
			}
		}
		if out != "AB" {
			t.Fatalf("C06: snapshot(%q, seq=%d) + post-snapshot deltas(%+v) = %q, want \"AB\"",
				td.Turns[0].Items[0].Text, td.Seq, ev, out)
		}
	})

	t.Run("subscriber_command_output_batch_and_total_byte_budget_are_bounded", func(t *testing.T) {
		s := NewStateStore(StateCallbacks{})
		defer s.Close()
		sub, unsub := s.Subscribe()
		defer unsub()

		chunk32K := strings.Repeat("q", 32*1024)
		raw := mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"itemId":   "cmd1",
			"delta":    chunk32K,
		})
		for i := 0; i < 128; i++ {
			s.HandleNotification("item/commandExecution/outputDelta", raw)
		}
		ev := sub.Drain()
		if len(ev) != 1 || len(ev[0].Delta) > cmdOutputHeadMaxBytes+cmdOutputTailMaxBytes+1024 {
			t.Fatalf("C06Memory: expected 1 bounded commandOutput event <= %d bytes, got len(ev)=%d bytes=%d",
				cmdOutputHeadMaxBytes+cmdOutputTailMaxBytes+1024, len(ev), len(ev[0].Delta))
		}

		// Now flood 24 distinct items x 128 KiB (> 2 MiB total) + an approval request without draining:
		// total drained bytes must remain bounded and approval must NOT be lost!
		big128K := strings.Repeat("z", 128*1024)
		s.HandleServerRequest(json.RawMessage("77"), "item/commandExecution/requestApproval",
			json.RawMessage(`{"threadId":"a","turnId":"t1","itemId":"appr1","command":"make deploy"}`))
		for i := 0; i < 24; i++ {
			s.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t1",
				"itemId":   fmt.Sprintf("msg_%d", i),
				"delta":    big128K,
			}))
		}
		ev2 := sub.Drain()
		totalBytes := 0
		sawApproval := false
		for _, e := range ev2 {
			totalBytes += len(e.Delta)
			if e.Type == "approval_requested" && e.Approval != nil && e.Approval.ApprovalKey == "a_t1_appr1" {
				sawApproval = true
			}
			if e.Type == "resync_required" {
				for _, pa := range e.PendingApprovals {
					if pa != nil && pa.ApprovalKey == "a_t1_appr1" {
						sawApproval = true
					}
				}
			}
		}
		if totalBytes > 2<<20+256*1024 {
			t.Fatalf("C06Memory: subscriber total queued delta bytes %d exceeded 2 MiB budget", totalBytes)
		}
		if !sawApproval {
			t.Fatalf("C06Memory: subscriber byte-budget compaction lost pending approval a_t1_appr1! events=%d", len(ev2))
		}
	})

	t.Run("bounded_command_buffer_preserves_utf8_rune_boundaries", func(t *testing.T) {
		b := newBoundedCommandBuffer()
		b.Append(strings.Repeat("测", 120000))
		out, trunc := b.String()
		if !trunc {
			t.Fatal("expected truncated=true")
		}
		if !utf8.ValidString(out) {
			t.Fatalf("C09: boundedOutputBuffer produced invalid UTF-8 string (len=%d)", len(out))
		}
	})
}

func TestReview23_C12_OversizedThreadExcludeTurnsResume(t *testing.T) {
	var sawResume atomic.Bool
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/loaded/list":
			return `"result":{"data":["a"]}`
		case "thread/resume":
			sawResume.Store(true)
			if !strings.Contains(string(e.Params), `"excludeTurns":true`) {
				t.Errorf("C12: known oversized thread received unbounded resume params: %s", string(e.Params))
			}
			return `"result":{"thread":{"id":"a","turns":[{"id":"t1","status":"completed"}]}}`
		}
		return `"result":{}`
	})
	s.markThreadOversized("a")
	s.bootstrapConnectedState(context.Background(), s.conn)
	if !sawResume.Load() {
		t.Fatal("expected thread/resume call during bootstrapConnectedState")
	}

	// Also verify ensureThreadResumedOnConn on a fresh connection sends excludeTurns:true for oversized thread.
	s2 := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method == "thread/resume" {
			if !strings.Contains(string(e.Params), `"excludeTurns":true`) {
				t.Errorf("C12: ensureThreadResumedOnConn sent unbounded resume for oversized thread: %s", string(e.Params))
			}
			return `"result":{"thread":{"id":"a"}}`
		}
		return `"result":{}`
	})
	s2.markThreadOversized("a")
	if err := s2.ResumeThread(context.Background(), "a"); err != nil {
		t.Fatalf("ResumeThread failed: %v", err)
	}
	_ = os.Getpid()
}

func TestReview23_PerfGuard_C08_C09_HeapAndSlowQueue(t *testing.T) {
	// 1) C08: 64 turns x 64 KiB + ResetSessionState -> 0 B retained command body;
	//    and 500 turns x 64 KiB + 3 unresolved approvals -> GC surviving HeapAlloc & pendingApprovals == 3.
	t.Run("C08_64TurnsResetZeroBytes_And_500TurnsGCWith3PendingApprovals", func(t *testing.T) {
		s64 := NewStateStore(StateCallbacks{})
		defer s64.Close()
		chunk64K := strings.Repeat("X", 64<<10)
		for n := 0; n < 64; n++ {
			turnID := fmt.Sprintf("t64_%d", n)
			s64.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
				"threadId": "thr_64",
				"turnId":   turnID,
				"itemId":   "cmd",
				"delta":    chunk64K,
			}))
			s64.HandleNotification("turn/completed", mustJSON(map[string]any{
				"threadId": "thr_64",
				"turn":     map[string]any{"id": turnID, "status": "completed"},
			}))
		}
		preResetTurns, preResetCmdBytes := retainedRecentTurnCommandBytes(s64)
		s64.ResetSessionState()
		postResetTurns, postResetCmdBytes := retainedRecentTurnCommandBytes(s64)
		if postResetTurns != 0 || postResetCmdBytes != 0 {
			t.Fatalf("C08: expected 0 turns and 0 B retained after 64x64KiB reset, got turns=%d bytes=%d",
				postResetTurns, postResetCmdBytes)
		}

		// 500 turns x 64 KiB + 3 unresolved approvals (2 Pending + 1 Submitting)
		s500 := NewStateStore(StateCallbacks{})
		defer s500.Close()

		for k := 1; k <= 3; k++ {
			s500.HandleServerRequest(
				json.RawMessage(fmt.Sprintf(`"rpc-unresolved-%d"`, k)),
				"item/commandExecution/requestApproval",
				mustJSON(map[string]any{
					"threadId": fmt.Sprintf("thr_unres_%d", k),
					"turnId":   fmt.Sprintf("turn_unres_%d", k),
					"itemId":   fmt.Sprintf("item_unres_%d", k),
					"command":  fmt.Sprintf("deploy --step=%d", k),
				}),
			)
		}
		submittingConn := &rpcConn{
			stdin:   &c04BufferSink{},
			pending: make(map[string]*pendingCall),
			doneCh:  make(chan struct{}),
		}
		if _, err := s500.SubmitApproval(submittingConn, "thr_unres_3_turn_unres_3_item_unres_3", "accept", nil, false); err != nil {
			t.Fatalf("seed 3rd approval submitting state: %v", err)
		}

		runtime.GC()
		runtime.GC()
		var baseMS runtime.MemStats
		runtime.ReadMemStats(&baseMS)

		var heapAfter100, heapAfter500 uint64
		for i := 0; i < 500; i++ {
			turnID := fmt.Sprintf("turn_500_%03d", i)
			rpcID := fmt.Sprintf(`"rpc_done_%03d"`, i)
			itemID := fmt.Sprintf("cmd_%03d", i)
			s500.HandleNotification("turn/started", mustJSON(map[string]any{
				"threadId": "thr_500",
				"turn":     map[string]any{"id": turnID, "status": "inProgress"},
			}))
			s500.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
				"threadId": "thr_500",
				"turnId":   turnID,
				"itemId":   itemID,
				"delta":    chunk64K,
			}))
			s500.HandleServerRequest(json.RawMessage(rpcID), "item/commandExecution/requestApproval", mustJSON(map[string]any{
				"threadId": "thr_500",
				"turnId":   turnID,
				"itemId":   itemID,
				"command":  "go test ./...",
			}))
			s500.HandleNotification("serverRequest/resolved", mustJSON(map[string]any{
				"threadId":  "thr_500",
				"requestId": json.RawMessage(rpcID),
			}))
			s500.HandleNotification("turn/completed", mustJSON(map[string]any{
				"threadId": "thr_500",
				"turn":     map[string]any{"id": turnID, "status": "completed"},
			}))
			if i == 99 {
				runtime.GC()
				runtime.GC()
				var ms100 runtime.MemStats
				runtime.ReadMemStats(&ms100)
				heapAfter100 = ms100.HeapAlloc
			}
		}

		runtime.GC()
		runtime.GC()
		var ms500 runtime.MemStats
		runtime.ReadMemStats(&ms500)
		heapAfter500 = ms500.HeapAlloc

		retainedTurns500, retainedCmd500 := retainedRecentTurnCommandBytes(s500)
		pendingLeft := s500.PendingApprovals("")
		s500.mu.Lock()
		resolvedRetained := len(s500.resolvedApprovalOrder)
		s500.mu.Unlock()

		t.Logf("PERF_GUARD C08 64x64KiB=(preResetTurns=%d,preResetCmdBytes=%d,postResetTurns=%d,postResetCmdBytes=%d) | 500x64KiB=(baseHeapBytes=%d,heap100Bytes=%d,heap500Bytes=%d,recentTurns=%d,retainedCmdBytes=%d,resolvedRetained=%d,pendingApprovals=%d)",
			preResetTurns, preResetCmdBytes, postResetTurns, postResetCmdBytes,
			baseMS.HeapAlloc, heapAfter100, heapAfter500, retainedTurns500, retainedCmd500, resolvedRetained, len(pendingLeft))

		if len(pendingLeft) != 3 {
			t.Fatalf("C08: unresolved approvals MUST NEVER be evicted! got pending=%d, want 3", len(pendingLeft))
		}
		if retainedTurns500 > 8 || retainedCmd500 > 256<<10 {
			t.Fatalf("C08: unbounded recentTurns/cmdBytes after 500 turns: turns=%d cmdBytes=%d", retainedTurns500, retainedCmd500)
		}
		if resolvedRetained > 256 {
			t.Fatalf("C08: resolved approvals exceeded 256 cap: got %d", resolvedRetained)
		}
	})

	// 2) C09: Slow subscriber (never draining channel during 4 MiB output burst) peak queued bytes <= 2 MiB
	//    while preserving all unresolved approvals.
	t.Run("C09_SlowClient4MiBStreamMaxQueuedBytesWithin2MiBBudget", func(t *testing.T) {
		s := NewStateStore(StateCallbacks{})
		defer s.Close()

		slowSub, unsubSlow := s.Subscribe()
		defer unsubSlow()

		measureSlowQueueBytes := func() int {
			slowSub.mu.Lock()
			defer slowSub.mu.Unlock()
			return slowSub.immediateBytes + slowSub.trailingBytesLocked()
		}

		for k := 1; k <= 3; k++ {
			s.HandleServerRequest(
				json.RawMessage(fmt.Sprintf(`"rpc-slow-appr-%d"`, k)),
				"item/commandExecution/requestApproval",
				mustJSON(map[string]any{
					"threadId": "thr_slow",
					"turnId":   "turn_slow",
					"itemId":   fmt.Sprintf("appr_%d", k),
					"command":  fmt.Sprintf("approval-cmd-%d", k),
				}),
			)
		}

		// Phase A: 4 MiB continuous commandExecution output on single item (128 x 32 KiB) without draining.
		chunk32K := strings.Repeat("C", 32<<10)
		var peakSingleItemBytes int
		for i := 0; i < 128; i++ {
			s.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
				"threadId": "thr_slow",
				"turnId":   "turn_slow",
				"itemId":   "cmd_single_4m",
				"delta":    chunk32K,
			}))
			if q := measureSlowQueueBytes(); q > peakSingleItemBytes {
				peakSingleItemBytes = q
			}
		}

		// Phase B: Additional 4 MiB across 32 distinct items x 128 KiB without draining (total 8 MiB injected!).
		chunk128K := strings.Repeat("D", 128<<10)
		peakOverallBytes := peakSingleItemBytes
		for i := 0; i < 32; i++ {
			s.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
				"threadId": "thr_slow",
				"turnId":   "turn_slow",
				"itemId":   fmt.Sprintf("cmd_multi_%02d", i),
				"delta":    chunk128K,
			}))
			if q := measureSlowQueueBytes(); q > peakOverallBytes {
				peakOverallBytes = q
			}
		}

		drained := slowSub.Drain()
		drainedDeltaBytes := 0
		seenApprovals := make(map[string]bool)
		for _, ev := range drained {
			drainedDeltaBytes += len(ev.Delta)
			if ev.Type == "approval_requested" && ev.Approval != nil {
				seenApprovals[ev.Approval.ApprovalKey] = true
			}
			if ev.Type == "resync_required" {
				for _, pa := range ev.PendingApprovals {
					if pa != nil {
						seenApprovals[pa.ApprovalKey] = true
					}
				}
			}
		}
		storePending := len(s.PendingApprovals("thr_slow"))

		t.Logf("PERF_GUARD C09 slowClient budgetBytes=%d peakSingle4MiBQueuedBytes=%d peakMultiItemQueuedBytes=%d drainedEvents=%d drainedDeltaBytes=%d approvalsInEvents=%d approvalsInStore=%d",
			maxSubscriberQueueBytes, peakSingleItemBytes, peakOverallBytes, len(drained), drainedDeltaBytes, len(seenApprovals), storePending)

		if peakSingleItemBytes > 2<<20 || peakOverallBytes > 2<<20 {
			t.Fatalf("C09: slow subscriber queue exceeded 2 MiB budget! singlePeak=%d overallPeak=%d budget=%d",
				peakSingleItemBytes, peakOverallBytes, 2<<20)
		}
		if storePending != 3 || len(seenApprovals) != 3 {
			t.Fatalf("C09: slow subscriber compaction lost approvals! storePending=%d eventApprovals=%d (want 3)",
				storePending, len(seenApprovals))
		}
	})
}
