package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReview24R4_F01_PendingApprovalRevisionAndStaleKeyRejection(t *testing.T) {
	t.Run("replaced_command_on_same_slot_invalidates_old_key_with_zero_wire_writes_and_accepts_new_key_once", func(t *testing.T) {
		var wireCount atomic.Int32
		wireCh := make(chan string, 4)
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if len(e.ID) > 0 && e.Method == "" {
				wireCount.Add(1)
				wireCh <- fmt.Sprintf("id=%s result=%s", string(e.ID), string(e.Result))
			}
			return `"result":{}`
		})

		sub, unsub := s.state.Subscribe()
		defer unsub()

		s.state.HandleServerRequest(
			json.RawMessage("11"),
			"item/commandExecution/requestApproval",
			json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo first"}`),
		)
		pending1 := s.state.PendingApprovals("a")
		if len(pending1) != 1 {
			t.Fatalf("expected 1 pending approval after rpc 11, got %d", len(pending1))
		}
		old := pending1[0]
		if old.ApprovalKey != "a_t_cmd" {
			t.Fatalf("expected initial slot key a_t_cmd, got %q", old.ApprovalKey)
		}

		// Replace on the same (threadId, turnId, itemId) with RPC 12 and new command "echo second".
		s.state.HandleServerRequest(
			json.RawMessage("12"),
			"item/commandExecution/requestApproval",
			json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo second"}`),
		)

		pending2 := s.state.PendingApprovals("a")
		if len(pending2) != 1 {
			t.Fatalf("expected exact 1 pending approval after replacement, got %d (%+v)", len(pending2), pending2)
		}
		cur := pending2[0]
		if cur.ApprovalKey == old.ApprovalKey {
			t.Fatalf("F01: replacement request reused old ApprovalKey %q instead of rotating key", cur.ApprovalKey)
		}
		if cur.ApprovalRev <= old.ApprovalRev || cur.ApprovalRev < 2 {
			t.Fatalf("F01: expected monotonic ApprovalRev >= 2 (old=%d new=%d)", old.ApprovalRev, cur.ApprovalRev)
		}
		if cur.Command != "echo second" {
			t.Fatalf("expected new command 'echo second', got %q", cur.Command)
		}

		// Verify WS subscriber observed approval_resolved for old key and approval_requested for new key.
		events := sub.Drain()
		sawOldResolved := false
		sawNewRequested := false
		for _, ev := range events {
			if ev.Type == "approval_resolved" && ev.ApprovalKey == old.ApprovalKey {
				sawOldResolved = true
			}
			if ev.Type == "approval_requested" && ev.ApprovalKey == cur.ApprovalKey {
				sawNewRequested = true
			}
		}
		if !sawOldResolved || !sawNewRequested {
			t.Fatalf("F01: expected WS revoke of old key (%t) and request of new key (%t), events=%+v",
				sawOldResolved, sawNewRequested, events)
		}

		// 1) Submitting stale old.ApprovalKey MUST fail with non-200 conflict/stale and 0 wire responses!
		h := NewHandler(s)
		wOld := httptest.NewRecorder()
		h.ServeHTTP(wOld, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/approvals/"+old.ApprovalKey,
			strings.NewReader(`{"decision":"accept"}`),
		))
		if wOld.Code == http.StatusOK || (wOld.Code != http.StatusConflict && wOld.Code != http.StatusGone) {
			t.Fatalf("F01: expected 409/410 when submitting superseded key %q, got HTTP %d body=%s",
				old.ApprovalKey, wOld.Code, wOld.Body.String())
		}
		select {
		case unexpected := <-wireCh:
			t.Fatalf("F01: stale approval key %q triggered wire decision: %s", old.ApprovalKey, unexpected)
		case <-time.After(60 * time.Millisecond):
		}
		if got := wireCount.Load(); got != 0 {
			t.Fatalf("F01: expected 0 wire writes on stale approval rejection, got %d", got)
		}

		// 2) Submitting current key with a stale approvalRev in request body MUST also fail with 409 and 0 wire writes!
		wStaleRev := httptest.NewRecorder()
		h.ServeHTTP(wStaleRev, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/approvals/"+cur.ApprovalKey,
			strings.NewReader(fmt.Sprintf(`{"decision":"accept","approvalRev":%d}`, old.ApprovalRev)),
		))
		if wStaleRev.Code != http.StatusConflict {
			t.Fatalf("F01: expected 409 when approvalRev mismatches, got HTTP %d body=%s",
				wStaleRev.Code, wStaleRev.Body.String())
		}
		if got := wireCount.Load(); got != 0 {
			t.Fatalf("F01: expected 0 wire writes on mismatched approvalRev, got %d", got)
		}

		// 3) Refresh & submit new key -> HTTP 200 and ONLY RPC 12 receives exact 1 decision!
		wNew := httptest.NewRecorder()
		h.ServeHTTP(wNew, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/approvals/"+cur.ApprovalKey,
			strings.NewReader(observedDecision(t, s, cur.ApprovalKey)),
		))
		if wNew.Code != http.StatusOK {
			t.Fatalf("F01: expected HTTP 200 for current approval key %q, got %d body=%s",
				cur.ApprovalKey, wNew.Code, wNew.Body.String())
		}
		select {
		case gotWire := <-wireCh:
			if !strings.Contains(gotWire, "id=12 ") || !strings.Contains(gotWire, `"decision":"accept"`) {
				t.Fatalf("F01: expected wire response for id=12 with accept, got %s", gotWire)
			}
		case <-time.After(300 * time.Millisecond):
			t.Fatal("F01: timed out waiting for wire response to id=12")
		}
		if got := wireCount.Load(); got != 1 {
			t.Fatalf("F01: expected exact 1 wire response after approving current key, got %d", got)
		}
	})

	t.Run("idempotent_replay_preserves_key_while_disconnect_payload_mutation_rotates_key", func(t *testing.T) {
		var wireCount atomic.Int32
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if len(e.ID) > 0 && e.Method == "" {
				wireCount.Add(1)
			}
			return `"result":{}`
		})

		req1 := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo safe","reason":"check","proposedExecpolicyAmendment":["echo"]}`)
		s.state.HandleServerRequest(json.RawMessage("21"), "item/commandExecution/requestApproval", req1)
		first := s.state.PendingApprovals("a")[0]

		// Exact live idempotent replay (same epoch, same RPC ID 21, identical payload) preserves key & rev.
		s.state.HandleServerRequest(json.RawMessage("21"), "item/commandExecution/requestApproval", req1)
		again := s.state.PendingApprovals("a")[0]
		if again.ApprovalKey != first.ApprovalKey || again.ApprovalRev != first.ApprovalRev {
			t.Fatalf("F01: identical live replay mutated key/rev: before=(%s,%d) after=(%s,%d)",
				first.ApprovalKey, first.ApprovalRev, again.ApprovalKey, again.ApprovalRev)
		}

		// Simulate disconnect followed by replay on same slot WITH DIFFERENT proposedExecpolicyAmendment!
		s.state.HandleTransportDisconnect()
		reqMutated := json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo safe","reason":"check","proposedExecpolicyAmendment":["rm"]}`)
		s.state.HandleServerRequest(json.RawMessage("21"), "item/commandExecution/requestApproval", reqMutated)
		afterDisc := s.state.PendingApprovals("a")
		if len(afterDisc) != 1 || afterDisc[0].ApprovalKey == first.ApprovalKey {
			t.Fatalf("F01: post-disconnect mutated payload must rotate key, got %+v", afterDisc)
		}

		// Old pre-disconnect key must be rejected with 0 wire writes.
		wOld := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(wOld, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/approvals/"+first.ApprovalKey,
			strings.NewReader(`{"decision":"accept"}`),
		))
		if wOld.Code == http.StatusOK || wireCount.Load() != 0 {
			t.Fatalf("F01: old key after mutated reconnect replay got HTTP %d wire=%d", wOld.Code, wireCount.Load())
		}
	})
}

func TestReview24R4_F08_CalibrationStrictnessAndPositiveControl(t *testing.T) {
	for _, c := range []struct {
		name, loaded, resumed, read string
		pending                     bool
	}{
		{"no_loaded_data", `{}`, `{}`, `{}`, false},
		{"null_loaded_data", `{"data":null}`, `{}`, `{}`, false},
		{"active_then_missing", `{"data":["a"]}`, `{"id":"a","status":"active"}`, `{"id":"a","turns":[{"id":"old","status":"completed"}]}`, false},
		{"loaded_unrelated_completed", `{"data":["a"]}`, `{"id":"a","turns":[{"id":"old","status":"completed"}]}`, `{}`, true},
		{"unloaded_unrelated_completed", `{"data":[]}`, `{}`, `{"id":"a","turns":[{"id":"old","status":"completed"}]}`, true},
		{"unloaded_unrecognised_status", `{"data":[]}`, `{}`, `{"id":"a","status":{"type":"unknown"}}`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := review23PipeService(t, func(e rpcEnvelope) string {
				switch e.Method {
				case "thread/loaded/list":
					return `"result":` + c.loaded
				case "thread/resume":
					return `"result":{"thread":` + c.resumed + `}`
				case "thread/read":
					return `"result":{"thread":` + c.read + `}`
				}
				return `"result":{}`
			})
			if c.pending {
				s.state.HandleServerRequest(
					json.RawMessage("11"),
					"item/commandExecution/requestApproval",
					json.RawMessage(`{"threadId":"a","turnId":"new","itemId":"cmd","command":"echo ok"}`),
				)
				s.state.HandleTransportDisconnect()
			}
			s.drainingForUpgrade = true
			s.bootstrapConnectedState(context.Background(), s.conn)
			restart := false
			select {
			case restart = <-s.reconnectCh:
			default:
			}
			n := len(s.state.PendingApprovals(""))
			if s.canSafelyRotateConn(s.conn) || restart || (c.pending && n != 1) {
				t.Fatalf("F08 calibration %s: calibrated=%t canRotate=%t restart=%t pending=%d (want canRotate=false restart=false pending=%v)",
					c.name, s.state.IsActivityCalibrated(), s.canSafelyRotateConn(s.conn), restart, n, c.pending)
			}
		})
	}

	t.Run("positive_authoritative_idle_with_target_turn_completed_allows_rotation", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/loaded/list":
				return `"result":{"data":[]}`
			case "thread/read":
				return `"result":{"thread":{"id":"a","status":"idle","turns":[{"id":"new","status":"completed"}]}}`
			}
			return `"result":{}`
		})
		s.state.HandleServerRequest(
			json.RawMessage("11"),
			"item/commandExecution/requestApproval",
			json.RawMessage(`{"threadId":"a","turnId":"new","itemId":"cmd","command":"echo ok"}`),
		)
		s.state.HandleTransportDisconnect()
		s.bootstrapConnectedState(context.Background(), s.conn)
		if !s.state.IsActivityCalibrated() || !s.canSafelyRotateConn(s.conn) || len(s.state.PendingApprovals("")) != 0 {
			t.Fatalf("expected authoritative target-turn completion + idle status to calibrate and clear approval: calibrated=%t canRotate=%t pending=%d",
				s.state.IsActivityCalibrated(), s.canSafelyRotateConn(s.conn), len(s.state.PendingApprovals("")))
		}
	})
}

func TestReview24R4_F08_InFlightAndUnknownTurnStartBlocksRotation(t *testing.T) {
	t.Run("inflight_turn_start_blocks_rotation_and_draining_restart", func(t *testing.T) {
		entered, release := make(chan struct{}), make(chan struct{})
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/resume":
				return `"result":{"thread":{"id":"a","status":"idle"}}`
			case "turn/start":
				close(entered)
				<-release
				return `"result":{"turn":{"id":"t","status":"inProgress"}}`
			}
			return `"result":{}`
		})
		s.state.MarkActivityCalibrated()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		started := make(chan error, 1)
		go func() {
			_, err := s.StartTurn(ctx, StartTurnParams{ThreadID: "a", Prompt: "hi"}, false)
			started <- err
		}()
		select {
		case <-entered:
		case <-ctx.Done():
			close(release)
			t.Fatal(ctx.Err())
		}
		s.mu.Lock()
		s.drainingForUpgrade = true
		s.mu.Unlock()
		s.maybeFinishDraining()
		canRotate := s.canSafelyRotateConn(s.conn)
		requested := false
		select {
		case requested = <-s.reconnectCh:
		default:
		}
		close(release)
		if err := <-started; err != nil {
			t.Fatal(err)
		}
		if canRotate || requested {
			t.Fatalf("F08: in-flight turn/start allowed rotation! canRotate=%t requested=%t", canRotate, requested)
		}
	})

	t.Run("unknown_turn_start_outcome_keeps_rotation_blocked_until_recalibrated", func(t *testing.T) {
		var finished atomic.Bool
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/resume":
				return `"result":{"thread":{"id":"a","status":"idle"}}`
			case "turn/start":
				return `"result":{}`
			case "thread/read":
				if finished.Load() {
					return `"result":{"thread":{"id":"a","status":"idle","turns":[{"id":"t","status":"completed","clientSubmissionId":"s"}]}}`
				}
				return `"result":{"thread":{"id":"a","status":"idle","turns":[]}}`
			case "thread/loaded/list":
				return `"result":{"data":[]}`
			}
			return `"result":{}`
		})
		s.state.MarkActivityCalibrated()
		_, err := s.StartTurn(context.Background(), StartTurnParams{ThreadID: "a", Prompt: "hi", ClientSubmissionID: "s"}, false)
		if err == nil {
			t.Fatal("expected invalid empty turn/start receipt to fail")
		}
		if s.canSafelyRotateConn(s.conn) {
			t.Fatal("F08: unknown turn/start outcome must block rotation until authoritative recalibration")
		}
		s.bootstrapConnectedState(context.Background(), s.conn)
		if s.canSafelyRotateConn(s.conn) {
			t.Fatal("an empty loaded list cannot confirm a dispatched turn")
		}
		finished.Store(true)
		s.bootstrapConnectedState(context.Background(), s.conn)
		if !s.canSafelyRotateConn(s.conn) {
			t.Fatal("expected matching terminal receipt and empty loaded list to unblock rotation")
		}
	})
}

func TestReview24R4_F08_ReceiptAndNewThreadVerification(t *testing.T) {
	for _, c := range []struct {
		name, result, read string
		accepted           bool
	}{
		{"normal_matching_submission", `{"turn":{"id":"fresh","status":"inProgress","clientSubmissionId":"one"}}`, "", true},
		{"normal_omitted_submission", `{"turn":{"id":"fresh2","status":"inProgress"}}`, "", true},
		{"null_result", `null`, "", false},
		{"missing_turn", `{}`, "", false},
		{"missing_turn_id", `{"turn":{"status":"inProgress"}}`, "", false},
		{"conflicting_submission", `{"turn":{"id":"other-turn","status":"inProgress","clientSubmissionId":"other"}}`, "", false},
		{"timeout_unique", "", `{"thread":{"id":"a","turns":[{"id":"ok","status":"completed","clientSubmissionId":"one","items":[{"type":"userMessage","text":"hi"}]}]}}`, true},
		{"timeout_wrong_thread", "", `{"thread":{"id":"b","turns":[{"id":"different","status":"completed","clientSubmissionId":"one","items":[{"type":"userMessage","text":"hi"}]}]}}`, false},
		{"timeout_ambiguous", "", `{"thread":{"id":"a","turns":[{"id":"a1","status":"completed","clientSubmissionId":"one","items":[{"type":"userMessage","text":"hi"}]},{"id":"a2","status":"completed","clientSubmissionId":"one","items":[{"type":"userMessage","text":"hi"}]}]}}`, false},
	} {
		t.Run("receipt_"+c.name, func(t *testing.T) {
			var startCalls atomic.Int32
			s := review23PipeService(t, func(e rpcEnvelope) string {
				switch e.Method {
				case "thread/resume":
					return `"result":{"thread":{"id":"a"}}`
				case "turn/start":
					startCalls.Add(1)
					if c.result == "" {
						return ""
					}
					return `"result":` + c.result
				case "thread/read":
					if c.read != "" {
						return `"result":` + c.read
					}
					return `"result":{"thread":{"id":"a","turns":[]}}`
				}
				return `"result":{}`
			})
			// Leave time for thread/resume under -race. Only the missing-receipt
			// cases depend on the deadline, not the other response assertions.
			timeout := 5 * time.Second
			if c.result == "" {
				timeout = time.Second
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			w := httptest.NewRecorder()
			NewHandler(s).ServeHTTP(w, httptest.NewRequest(
				http.MethodPost,
				"/gateway/codex/threads/a/turns",
				strings.NewReader(`{"prompt":"hi","clientSubmissionId":"one"}`),
			).WithContext(ctx))

			if startCalls.Load() != 1 {
				t.Fatalf("expected exact 1 turn/start RPC (never auto-replay), got %d", startCalls.Load())
			}
			if c.accepted {
				if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
					t.Fatalf("expected HTTP 200 ok:true for %s, got HTTP=%d body=%s", c.name, w.Code, w.Body.String())
				}
			} else {
				if w.Code == http.StatusOK || !strings.Contains(w.Body.String(), `"outcome":"unknown"`) {
					t.Fatalf("expected non-200 outcome:unknown for %s, got HTTP=%d body=%s", c.name, w.Code, w.Body.String())
				}
			}
		})
	}

	t.Run("new_thread_with_unconfirmed_first_turn_returns_non200_unknown_and_preserves_created_thread", func(t *testing.T) {
		var threadStarts, turnStarts atomic.Int32
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/start", "thread/resume":
				if e.Method == "thread/start" {
					threadStarts.Add(1)
				}
				return `"result":{"thread":{"id":"a"}}`
			case "turn/start":
				turnStarts.Add(1)
				return `"result":{}`
			}
			return `"result":{}`
		})
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/threads",
			strings.NewReader(`{"cwd":"/repo","prompt":"hi"}`),
		))
		if threadStarts.Load() != 1 || turnStarts.Load() != 1 {
			t.Fatalf("expected 1 thread/start and 1 turn/start, got %d and %d", threadStarts.Load(), turnStarts.Load())
		}
		if w.Code == http.StatusOK ||
			!strings.Contains(w.Body.String(), `"ok":false`) ||
			!strings.Contains(w.Body.String(), `"outcome":"unknown"`) ||
			!strings.Contains(w.Body.String(), `"id":"a"`) {
			t.Fatalf("F08 new thread unknown receipt: HTTP=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("new_thread_empty_or_valid_first_turn_succeeds_with_200", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/start", "thread/resume":
				return `"result":{"thread":{"id":"a"}}`
			case "turn/start":
				return `"result":{"turn":{"id":"t1","status":"inProgress","clientSubmissionId":"sub1"}}`
			}
			return `"result":{}`
		})
		h := NewHandler(s)

		wEmpty := httptest.NewRecorder()
		h.ServeHTTP(wEmpty, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads", strings.NewReader(`{"cwd":"/repo"}`)))
		if wEmpty.Code != http.StatusOK || !strings.Contains(wEmpty.Body.String(), `"id":"a"`) {
			t.Fatalf("empty thread creation failed: HTTP=%d body=%s", wEmpty.Code, wEmpty.Body.String())
		}

		wWithPrompt := httptest.NewRecorder()
		h.ServeHTTP(wWithPrompt, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/threads",
			strings.NewReader(`{"cwd":"/repo","prompt":"hello","clientSubmissionId":"sub1"}`),
		))
		if wWithPrompt.Code != http.StatusOK || !strings.Contains(wWithPrompt.Body.String(), `"id":"t1"`) {
			t.Fatalf("thread creation with valid turn failed: HTTP=%d body=%s", wWithPrompt.Code, wWithPrompt.Body.String())
		}
	})
}
