package codex

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type review23R3RPCMsg struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func review23R3PipeService(t *testing.T, handler func(msg review23R3RPCMsg, reply func(any))) (*Service, func()) {
	t.Helper()
	svc := NewService(ServiceConfig{GOOS: "darwin"})
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
	svc.mu.Lock()
	svc.conn = conn
	svc.enabled = true
	svc.mu.Unlock()

	var writeMu sync.Mutex
	reply := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		writeMu.Lock()
		_, _ = s2cW.Write(append(b, '\n'))
		writeMu.Unlock()
	}
	go func() {
		dec := json.NewDecoder(c2sR)
		for {
			var msg review23R3RPCMsg
			if err := dec.Decode(&msg); err != nil {
				return
			}
			handler(msg, reply)
		}
	}()

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			_ = conn.Close()
			_ = s2cW.Close()
			_ = c2sR.Close()
			_ = s2cR.Close()
			svc.Stop()
		})
	}
	return svc, cleanup
}

func assertSubscriberBudgetInvariant(t *testing.T, sub *wsSubscriber, label string) {
	t.Helper()
	sub.mu.Lock()
	imm := sub.immediateBytes
	tr := sub.trailingBytesLocked()
	total := imm + tr
	sub.mu.Unlock()
	if total > maxSubscriberQueueBytes {
		t.Fatalf("%s: subscriber queued bytes=%d (immediate=%d trailing=%d) exceeded maxSubscriberQueueBytes=%d",
			label, total, imm, tr, maxSubscriberQueueBytes)
	}
}

func TestReview23R3_C06_BoundedQueueZeroPanicAndBudgetConservation(t *testing.T) {
	t.Run("empty_single_exact_boundary_and_plus_one_byte_diff", func(t *testing.T) {
		store := NewStateStore(StateCallbacks{})
		defer store.Close()

		sub, unsub := store.Subscribe()
		defer unsub()

		// 1. Empty queue Drain returns nil and 0 bytes.
		if got := sub.Drain(); len(got) != 0 {
			t.Fatalf("expected empty drain on fresh subscriber, got %d events", len(got))
		}
		assertSubscriberBudgetInvariant(t, sub, "empty")

		// 2. Single normal turn/started event.
		store.HandleNotification("turn/started", mustJSON(map[string]any{
			"threadId": "a",
			"turn":     map[string]any{"id": "t1", "status": "inProgress"},
		}))
		assertSubscriberBudgetInvariant(t, sub, "single_turn_started")
		ev1 := sub.Drain()
		if len(ev1) != 1 || ev1[0].Type != "turn_updated" {
			t.Fatalf("expected 1 turn_updated event, got %+v", ev1)
		}

		// 3. Exact 2 MiB boundary event: compute exact diff length so wsEventApproxBytes == maxSubscriberQueueBytes.
		probeSnap := TurnSnapshot{ID: "t1", Status: "inProgress"}
		baseBytes := wsEventApproxBytes(WSEvent{
			Type:     "turn_updated",
			ThreadID: "a",
			TurnID:   "t1",
			Turn:     &probeSnap,
		})
		exactDiffLen := maxSubscriberQueueBytes - baseBytes
		store.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"diff":     strings.Repeat("e", exactDiffLen),
		}))
		assertSubscriberBudgetInvariant(t, sub, "exact_2MiB")
		evExact := sub.Drain()
		if len(evExact) != 1 || evExact[0].Type != "turn_updated" {
			t.Fatalf("expected exact 2 MiB frame to pass without resync_required, got %+v", evExact)
		}

		// 4. Single 2 MiB + 1 B turn/diff/updated onto an EMPTY subscriber queue:
		// must NOT exceed 2 MiB and must degrade to resync_required carrying latest Seq.
		store.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"diff":     strings.Repeat("x", exactDiffLen+1),
		}))
		assertSubscriberBudgetInvariant(t, sub, "empty_plus_one_byte")
		evOver1 := sub.Drain()
		if len(evOver1) != 1 || evOver1[0].Type != "resync_required" {
			t.Fatalf("expected single resync_required when single frame exceeds 2 MiB by 1 B, got %+v", evOver1)
		}
		if evOver1[0].Seq <= evExact[0].Seq {
			t.Fatalf("expected resync_required Seq (%d) > prior Seq (%d)", evOver1[0].Seq, evExact[0].Seq)
		}
	})

	t.Run("small_diff_then_oversized_same_turn_diff_never_panics", func(t *testing.T) {
		store := NewStateStore(StateCallbacks{})
		defer store.Close()

		sub, unsub := store.Subscribe()
		defer unsub()

		// Queue 48 B turn/diff/updated then 2 MiB + 1 B same-turn turn/diff/updated (reproduces TestThirdC06_LargeDiff).
		store.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"diff":     strings.Repeat("d", 48),
		}))
		store.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"diff":     strings.Repeat("D", maxSubscriberQueueBytes+1),
		}))
		assertSubscriberBudgetInvariant(t, sub, "small_then_oversized_diff")

		batch := sub.Drain()
		if len(batch) != 1 || batch[0].Type != "resync_required" {
			t.Fatalf("expected single resync_required event, got %+v", batch)
		}
		if batch[0].Seq != 2 {
			t.Fatalf("expected resync_required Seq=2, got %d", batch[0].Seq)
		}
	})

	t.Run("oversized_4MiB_first_delta_and_coalesced_deltas_respect_2MiB_budget", func(t *testing.T) {
		store := NewStateStore(StateCallbacks{})
		defer store.Close()

		sub, unsub := store.Subscribe()
		defer unsub()

		// 1. Single 4 MiB first delta (reproduces TestThirdC06_LargeEvent).
		store.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"itemId":   "m1",
			"delta":    strings.Repeat("A", 4<<20),
		}))
		assertSubscriberBudgetInvariant(t, sub, "4MiB_first_delta")
		d1 := sub.Drain()
		if len(d1) != 1 || d1[0].Type != "resync_required" || d1[0].Seq != 1 {
			t.Fatalf("expected resync_required with Seq=1 after 4 MiB delta, got %+v", d1)
		}

		// 2. Coalesced deltas crossing 2 MiB on merge branch must also stay <= 2 MiB and emit resync_required.
		chunk := strings.Repeat("B", (1<<20)+256*1024)
		store.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"itemId":   "m2",
			"delta":    chunk,
		}))
		assertSubscriberBudgetInvariant(t, sub, "coalesce_part1")
		store.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"itemId":   "m2",
			"delta":    chunk,
		}))
		assertSubscriberBudgetInvariant(t, sub, "coalesce_part2_overflow")
		d2 := sub.Drain()
		if len(d2) != 1 || d2[0].Type != "resync_required" || d2[0].Seq != 3 {
			t.Fatalf("expected resync_required with Seq=3 after coalesced delta overflow, got %+v", d2)
		}
	})

	t.Run("service_large_snapshot_slow_subscriber_isolated_from_healthy_subscriber", func(t *testing.T) {
		svc := NewService(ServiceConfig{GOOS: "darwin"})
		defer svc.Stop()

		slowSub, unsubSlow := svc.State().Subscribe()
		defer unsubSlow()
		fastSub, unsubFast := svc.State().Subscribe()
		defer unsubFast()

		// Register a pending approval carrying a large diff preview so resync_required must preserve approval metadata safely within budget.
		svc.State().HandleServerRequest(json.RawMessage(`901`), "item/fileChange/requestApproval", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"itemId":   "fc1",
			"path":     "big.go",
			"diff":     "@@ -1 +1 @@\n-" + strings.Repeat("o", 4096) + "\n+" + strings.Repeat("n", 4096),
		}))
		fastBatch1 := fastSub.Drain()
		if len(fastBatch1) < 1 || fastBatch1[0].Type != "approval_requested" {
			t.Fatalf("healthy subscriber missed approval_requested: %+v", fastBatch1)
		}

		// Accumulate > 2 MiB of agentMessage text in StateStore while fastSub drains each chunk and slowSub never drains,
		// then trigger item/completed snapshot > 2 MiB (reproduces TestThirdC06_ServiceLargeSnapshot).
		for i := 0; i < 3; i++ {
			svc.State().HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t1",
				"itemId":   "m1",
				"delta":    strings.Repeat("S", 900*1024),
			}))
			assertSubscriberBudgetInvariant(t, slowSub, "slow_during_stream")
			fastChunk := fastSub.Drain()
			if len(fastChunk) != 1 || fastChunk[0].Type != "delta" {
				t.Fatalf("healthy subscriber failed to receive live delta chunk %d: %+v", i, fastChunk)
			}
		}

		svc.State().HandleNotification("item/completed", mustJSON(map[string]any{
			"threadId": "a",
			"turnId":   "t1",
			"item":     map[string]any{"id": "m1", "type": "agentMessage"},
		}))
		assertSubscriberBudgetInvariant(t, slowSub, "slow_after_large_turn_snapshot")
		assertSubscriberBudgetInvariant(t, fastSub, "fast_after_large_turn_snapshot")

		slowEvents := slowSub.Drain()
		if len(slowEvents) != 1 || slowEvents[0].Type != "resync_required" {
			t.Fatalf("expected slow subscriber to collapse to 1 resync_required, got %+v", slowEvents)
		}
		if len(slowEvents[0].PendingApprovals) != 1 || slowEvents[0].PendingApprovals[0].ApprovalKey != "a_t1_fc1" {
			t.Fatalf("expected resync_required to preserve pending approval a_t1_fc1, got %+v", slowEvents[0].PendingApprovals)
		}
		if slowEvents[0].Seq != 6 {
			t.Fatalf("expected resync_required Seq=6, got %d", slowEvents[0].Seq)
		}
	})
}

func TestReview23R3_C04_ExactSubmissionOutcomeAndNoFalseClaim(t *testing.T) {
	t.Run("past_history_same_prompt_returns_unknown_non_200", func(t *testing.T) {
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "thread/resume", "thread/read":
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id": "a",
							"turns": []map[string]any{
								{
									"id":     "previous",
									"status": "completed",
									"items":  []map[string]any{{"id": "u0", "type": "userMessage", "text": "继续"}},
								},
							},
						},
					},
				})
			case "turn/start":
				// Timed out without RPC reply.
			}
		})
		defer cleanup()

		h := NewHandler(svc)
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
		defer cancel()
		req := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/a/turns", strings.NewReader(`{"prompt":"继续"}`)).WithContext(ctx)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("C04: past history turn with identical prompt must NOT return 200 OK! body=%s", rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "turn_start_outcome_unknown") {
			t.Fatalf("C04: expected turn_start_outcome_unknown error code, got status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("concurrent_desktop_same_prompt_and_same_text_different_image_return_unknown", func(t *testing.T) {
		var mode atomic.Int32 // 0 = desktop same text "继续", 1 = same text different image
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "thread/resume":
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"thread": map[string]any{"id": "a"}},
				})
			case "turn/start":
				// Timed out without RPC reply.
			case "thread/read":
				if mode.Load() == 0 {
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result": map[string]any{
							"thread": map[string]any{
								"id": "a",
								"turns": []map[string]any{
									{
										"id":     "other-desktop",
										"status": "inProgress",
										"items":  []map[string]any{{"id": "u1", "type": "userMessage", "text": "继续"}},
									},
								},
							},
						},
					})
				} else {
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result": map[string]any{
							"thread": map[string]any{
								"id": "a",
								"turns": []map[string]any{
									{
										"id":     "other-image-turn",
										"status": "inProgress",
										"items": []map[string]any{
											{
												"id":     "u2",
												"type":   "userMessage",
												"text":   "检查截图",
												"images": []string{"/tmp/desktop-b.png"},
											},
										},
									},
								},
							},
						},
					})
				}
			}
		})
		defer cleanup()

		h := NewHandler(svc)
		ctx1, cancel1 := context.WithTimeout(context.Background(), 80*time.Millisecond)
		defer cancel1()
		req1 := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/a/turns", strings.NewReader(`{"prompt":"继续"}`)).WithContext(ctx1)
		rec1 := httptest.NewRecorder()
		h.ServeHTTP(rec1, req1)
		if rec1.Code == http.StatusOK {
			t.Fatalf("C04: concurrent desktop turn with same prompt must NOT return 200 OK! body=%s", rec1.Body.String())
		}
		if got := svc.State().ActiveTurnID("a"); got != "other-desktop" {
			t.Fatalf("C04: expected local running turn to sync to other-desktop, got %q", got)
		}

		mode.Store(1)
		ctx2, cancel2 := context.WithTimeout(context.Background(), 80*time.Millisecond)
		defer cancel2()
		turn2, err2 := svc.StartTurn(ctx2, StartTurnParams{
			ThreadID: "a",
			Input: []TurnInputItem{
				{Type: "text", Text: "检查截图"},
				{Type: "localImage", Path: "/tmp/mobile-a.png"},
			},
		}, false)
		if !errors.Is(err2, ErrTurnStartOutcomeUnknown) || turn2 != nil {
			t.Fatalf("C04: same text with different image must return ErrTurnStartOutcomeUnknown, got turn=%+v err=%v", turn2, err2)
		}
	})

	t.Run("pre_canceled_ctx_does_not_send_and_unique_proof_or_direct_reply_succeeds", func(t *testing.T) {
		var (
			turnStartCount atomic.Int32
			directReply    atomic.Bool
			mu             sync.Mutex
			lastSubmID     string
		)
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "thread/resume":
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"thread": map[string]any{"id": "a"}},
				})
			case "turn/start":
				turnStartCount.Add(1)
				var p struct {
					ClientSubmissionID string `json:"clientSubmissionId"`
				}
				_ = json.Unmarshal(msg.Params, &p)
				mu.Lock()
				lastSubmID = p.ClientSubmissionID
				mu.Unlock()
				if directReply.Load() {
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"result": map[string]any{
							"turn": map[string]any{"id": "turn_direct_ok", "status": "inProgress"},
						},
					})
				}
			case "thread/read":
				mu.Lock()
				subm := lastSubmID
				mu.Unlock()
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id": "a",
							"turns": []map[string]any{
								{
									"id":                 "turn_proven_ok",
									"status":             "inProgress",
									"clientSubmissionId": subm,
									"items": []map[string]any{
										{
											"id":                 "u_ok",
											"type":               "userMessage",
											"text":               "带唯一凭据继续",
											"clientSubmissionId": subm,
										},
									},
								},
							},
						},
					},
				})
			}
		})
		defer cleanup()

		// 1. Pre-canceled ctx writes 0 turn/start RPCs.
		canceledCtx, cancelNow := context.WithCancel(context.Background())
		cancelNow()
		if _, err := svc.StartTurn(canceledCtx, StartTurnParams{ThreadID: "a", Prompt: "不会发出"}, false); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled on pre-canceled ctx, got %v", err)
		}
		if turnStartCount.Load() != 0 {
			t.Fatalf("expected 0 turn/start writes on pre-canceled ctx, got %d", turnStartCount.Load())
		}

		// 2. Timeout with matching X-Client-Message-Id unique proof recovers 200 OK.
		h := NewHandler(svc)
		ctxProof, cancelProof := context.WithTimeout(context.Background(), 80*time.Millisecond)
		defer cancelProof()
		reqProof := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/a/turns", strings.NewReader(`{"prompt":"带唯一凭据继续"}`)).WithContext(ctxProof)
		reqProof.Header.Set("X-Client-Message-Id", "client-msg-uuid-42")
		recProof := httptest.NewRecorder()
		h.ServeHTTP(recProof, reqProof)
		if recProof.Code != http.StatusOK || !strings.Contains(recProof.Body.String(), "turn_proven_ok") {
			t.Fatalf("expected 200 OK when daemon echoes matching unique clientSubmissionId, got code=%d body=%s", recProof.Code, recProof.Body.String())
		}

		// 3. Direct RPC reply returns 200 OK.
		directReply.Store(true)
		reqDirect := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/a/turns", strings.NewReader(`{"prompt":"正常直返"}`))
		recDirect := httptest.NewRecorder()
		h.ServeHTTP(recDirect, reqDirect)
		if recDirect.Code != http.StatusOK || !strings.Contains(recDirect.Body.String(), "turn_direct_ok") {
			t.Fatalf("expected 200 OK on direct turn/start RPC reply, got code=%d body=%s", recDirect.Code, recDirect.Body.String())
		}
	})
}

func TestReview23R3_C02_ActiveContradictionAndMultiRetrySelfHealing(t *testing.T) {
	t.Run("active_thread_with_only_old_completed_turns_stays_uncalibrated_and_blocks_restart", func(t *testing.T) {
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "account/read", "account/rateLimits/read":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			case "thread/loaded/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"data": []string{"a"}}})
			case "thread/resume":
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{"id": "a", "status": map[string]any{"type": "active"}},
					},
				})
			case "thread/read":
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":     "a",
							"status": map[string]any{"type": "active"},
							"turns":  []map[string]any{{"id": "prior", "status": "completed"}},
						},
					},
				})
			}
		})
		defer cleanup()

		svc.mu.Lock()
		svc.running = true
		svc.drainingForUpgrade = true
		conn := svc.conn
		svc.mu.Unlock()

		svc.bootstrapConnectedState(context.Background(), conn)
		if svc.State().IsActivityCalibrated() || svc.State().CanSafelyRotateDaemon() {
			t.Fatalf("C02: active status contradicted by only completed turns must NOT mark calibrated: calibrated=%v canRotate=%v",
				svc.State().IsActivityCalibrated(), svc.State().CanSafelyRotateDaemon())
		}
		select {
		case restart := <-svc.reconnectCh:
			if restart {
				t.Fatal("C02: drainingForUpgrade triggered daemon restart despite uncalibrated active thread!")
			}
		default:
		}
	})

	t.Run("two_consecutive_transient_failures_self_heal_on_third_attempt_and_stop_cancels", func(t *testing.T) {
		var attempts atomic.Int32
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "account/read", "account/rateLimits/read":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			case "thread/loaded/list":
				n := attempts.Add(1)
				if n <= 2 {
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      msg.ID,
						"error":   map[string]any{"code": -32000, "message": "transient busy"},
					})
					return
				}
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"data": []string{}}})
			}
		})
		defer cleanup()

		svc.mu.Lock()
		svc.running = true
		conn := svc.conn
		svc.mu.Unlock()

		svc.bootstrapConnectedState(context.Background(), conn)
		deadline := time.Now().Add(2*calibrationRetryDelay + 700*time.Millisecond)
		for (!svc.State().IsActivityCalibrated() || attempts.Load() < 3) && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
		}
		if !svc.State().IsActivityCalibrated() || attempts.Load() < 3 {
			t.Fatalf("C02: calibration retry stalled after 2 failures: attempts=%d calibrated=%v",
				attempts.Load(), svc.State().IsActivityCalibrated())
		}

		// Verify connection detach/Stop cancels any scheduled calibration retry cleanly.
		var postStopAttempts atomic.Int32
		svc2, cleanup2 := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "account/read", "account/rateLimits/read":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			case "thread/loaded/list":
				postStopAttempts.Add(1)
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"error":   map[string]any{"code": -32000, "message": "always fail"},
				})
			}
		})
		defer cleanup2()
		svc2.mu.Lock()
		svc2.running = true
		conn2 := svc2.conn
		svc2.mu.Unlock()
		svc2.bootstrapConnectedState(context.Background(), conn2)
		svc2.Stop()
		beforeWait := postStopAttempts.Load()
		time.Sleep(calibrationRetryDelay + 150*time.Millisecond)
		if afterWait := postStopAttempts.Load(); afterWait != beforeWait {
			t.Fatalf("C02: Stop() did not cancel scheduled calibration retry: before=%d after=%d", beforeWait, afterWait)
		}
	})
}

func TestReview23R3_C03_MonotonicActiveTurnNeverRegressesFromT2ToT1(t *testing.T) {
	t.Run("duplicate_turn_started_for_t1_keeps_t2_active", func(t *testing.T) {
		store := NewStateStore(StateCallbacks{})
		defer store.Close()

		store.HandleNotification("turn/started", mustJSON(map[string]any{
			"threadId": "a",
			"turn":     map[string]any{"id": "t1", "status": "inProgress"},
		}))
		store.HandleNotification("turn/started", mustJSON(map[string]any{
			"threadId": "a",
			"turn":     map[string]any{"id": "t2", "status": "inProgress"},
		}))
		store.HandleNotification("turn/started", mustJSON(map[string]any{
			"threadId": "a",
			"turn":     map[string]any{"id": "t1", "status": "inProgress"},
		}))
		if got := store.ActiveTurnID("a"); got != "t2" {
			t.Fatalf("C03: duplicate turn/started for older t1 regressed ActiveTurnID=%q, want \"t2\"", got)
		}
	})

	t.Run("late_turn_start_rpc_reply_for_t1_keeps_t2_active", func(t *testing.T) {
		var svc *Service
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "thread/resume":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"thread": map[string]any{"id": "a"}}})
			case "turn/start":
				// Before t1 RPC response arrives, t1 and newer t2 notifications arrive on the stream.
				svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
					"threadId": "a",
					"turn":     map[string]any{"id": "t1", "status": "inProgress"},
				}))
				svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
					"threadId": "a",
					"turn":     map[string]any{"id": "t2", "status": "inProgress"},
				}))
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"turn": map[string]any{"id": "t1", "status": "inProgress"}},
				})
			}
		})
		defer cleanup()

		if _, err := svc.StartTurn(context.Background(), StartTurnParams{ThreadID: "a", Prompt: "first"}, false); err != nil {
			t.Fatalf("StartTurn: %v", err)
		}
		if got := svc.State().ActiveTurnID("a"); got != "t2" {
			t.Fatalf("C03: late turn/start reply for t1 regressed ActiveTurnID=%q, want \"t2\"", got)
		}
	})

	t.Run("late_thread_read_snapshot_keeps_t2_active_and_preserves_t2_in_open_turns", func(t *testing.T) {
		var svc *Service
		svc, cleanup := review23R3PipeService(t, func(msg review23R3RPCMsg, reply func(any)) {
			switch msg.Method {
			case "thread/read":
				// While thread/read is in flight (initiated when t1 was NOT yet in openTurns),
				// live stream advances to t2 and streams delta onto t2!
				svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
					"threadId": "a",
					"turn":     map[string]any{"id": "t2", "status": "inProgress"},
				}))
				svc.State().HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
					"threadId": "a",
					"turnId":   "t2",
					"itemId":   "m2",
					"delta":    "live-t2-token",
				}))
				// Stale read reply only knows older unseen t1 inProgress.
				reply(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":    "a",
							"turns": []map[string]any{{"id": "t1", "status": "inProgress"}},
						},
					},
				})
			case "thread/resume":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"thread": map[string]any{"id": "a"}}})
			}
		})
		defer cleanup()

		td, err := svc.ReadThread(context.Background(), "a")
		if err != nil {
			t.Fatalf("ReadThread: %v", err)
		}
		if got := svc.State().ActiveTurnID("a"); got != "t2" {
			t.Fatalf("C03: stale thread/read regressed ActiveTurnID=%q, want \"t2\"", got)
		}
		svc.State().mu.Lock()
		t2InOpen := svc.State().openTurns["a:t2"]
		svc.State().mu.Unlock()
		if t2InOpen == nil {
			t.Fatal("C03: stale thread/read deleted t2 from openTurns!")
		}
		if td.ActiveTurnID != "t2" {
			t.Fatalf("C03: ReadThread merged detail ActiveTurnID=%q, want \"t2\"", td.ActiveTurnID)
		}
	})
}

func TestReview23R3_C18_ProcessVerifyBeforeQuitAndStrictLookupErrorHandling(t *testing.T) {
	const bundle = "/Applications/ChatGPT.app"
	mainExe := expectedChatGPTMainExecutable(bundle)

	t.Run("identity_verification_failure_aborts_before_applescript_quit_and_signal", func(t *testing.T) {
		var quitCount, sigCount atomic.Int32
		svc := NewService(ServiceConfig{
			GOOS:           "darwin",
			ChatGPTAppPath: bundle,
			AppleScriptQuitter: func(context.Context, string) error {
				quitCount.Add(1)
				return nil
			},
			ProcessVerifier: func(context.Context, ProcessEntry, string) error {
				return errors.New("codesign executable mismatch")
			},
			ProcessSignaler: func(int, syscall.Signal) error {
				sigCount.Add(1)
				return nil
			},
			QuitGraceTimeout: 15 * time.Millisecond,
			QuitPollInterval: 5 * time.Millisecond,
			QuitPostTermWait: 5 * time.Millisecond,
		})
		defer svc.Stop()

		procs := []ProcessEntry{{PID: 4321, Command: mainExe, ElapsedSec: 20}}
		targets, order := findChatGPTMainTargets(procs, bundle)
		err := svc.defaultQuitChatGPTApp(context.Background(), func(context.Context) ([]ProcessEntry, error) {
			return procs, nil
		}, bundle, targets, order)
		if err == nil {
			t.Fatal("C18: expected verification error when ProcessVerifier rejects target, got nil")
		}
		if quitCount.Load() != 0 || sigCount.Load() != 0 {
			t.Fatalf("C18: expected quit=0 signal=0 on pre-quit verification failure, got quit=%d signal=%d",
				quitCount.Load(), sigCount.Load())
		}
	})

	t.Run("process_table_lookup_failure_returns_error_instead_of_clean_exit", func(t *testing.T) {
		var sigCount atomic.Int32
		var callIdx atomic.Int32
		svc := NewService(ServiceConfig{
			GOOS:           "darwin",
			ChatGPTAppPath: bundle,
			AppleScriptQuitter: func(context.Context, string) error {
				return errors.New("osascript failed")
			},
			ProcessVerifier: func(context.Context, ProcessEntry, string) error {
				return nil
			},
			ProcessSignaler: func(int, syscall.Signal) error {
				sigCount.Add(1)
				return nil
			},
			QuitGraceTimeout: 15 * time.Millisecond,
			QuitPollInterval: 5 * time.Millisecond,
			QuitPostTermWait: 5 * time.Millisecond,
		})
		defer svc.Stop()

		procs := []ProcessEntry{{PID: 4322, Command: mainExe, ElapsedSec: 25}}
		targets, order := findChatGPTMainTargets(procs, bundle)

		// Case A: lister fails immediately.
		errImmediate := svc.defaultQuitChatGPTApp(context.Background(), func(context.Context) ([]ProcessEntry, error) {
			return nil, errors.New("ps execution failed")
		}, bundle, targets, order)
		if errImmediate == nil || sigCount.Load() != 0 {
			t.Fatalf("C18: immediate lister failure must return error with 0 signals, got err=%v sig=%d",
				errImmediate, sigCount.Load())
		}

		// Case B: pre-quit lister succeeds, then lister fails during waitExited.
		errMidWait := svc.defaultQuitChatGPTApp(context.Background(), func(context.Context) ([]ProcessEntry, error) {
			if callIdx.Add(1) == 1 {
				return procs, nil
			}
			return nil, errors.New("ps failed during wait")
		}, bundle, targets, order)
		if errMidWait == nil || sigCount.Load() != 0 {
			t.Fatalf("C18: mid-wait lister failure must return error with 0 signals, got err=%v sig=%d",
				errMidWait, sigCount.Load())
		}

		// Case C: TakeoverDesktop also fails closed if initial ProcessLister errors.
		tmp := t.TempDir()
		codexHome := filepath.Join(tmp, ".codex")
		_ = os.MkdirAll(codexHome, 0700)
		_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
		binPath := writeMockCodexBinary(t, filepath.Join(tmp, "bin"), true, true)
		svcTakeover := NewService(ServiceConfig{
			CodexBinPath:    binPath,
			CodexHome:       codexHome,
			HomeDir:         tmp,
			GOOS:            "darwin",
			ChatGPTAppPath:  bundle,
			LaunchctlRunner: func(context.Context, bool) error { return nil },
			ProcessLister: func(context.Context) ([]ProcessEntry, error) {
				return nil, errors.New("host process table unavailable")
			},
		})
		defer svcTakeover.Stop()
		if _, tErr := svcTakeover.TakeoverDesktop(context.Background()); tErr == nil {
			t.Fatal("C18: TakeoverDesktop must return error when ProcessLister fails")
		}
	})

	t.Run("mid_wait_pid_reuse_intercepted_before_sigterm", func(t *testing.T) {
		var quitCount, sigCount, verifyCalls atomic.Int32
		svc := NewService(ServiceConfig{
			GOOS:           "darwin",
			ChatGPTAppPath: bundle,
			AppleScriptQuitter: func(context.Context, string) error {
				quitCount.Add(1)
				return nil
			},
			ProcessVerifier: func(context.Context, ProcessEntry, string) error {
				if verifyCalls.Add(1) >= 2 {
					return errors.New("pid reused by unverified executable")
				}
				return nil
			},
			ProcessSignaler: func(int, syscall.Signal) error {
				sigCount.Add(1)
				return nil
			},
			QuitGraceTimeout: 12 * time.Millisecond,
			QuitPollInterval: 4 * time.Millisecond,
			QuitPostTermWait: 5 * time.Millisecond,
		})
		defer svc.Stop()

		procs := []ProcessEntry{{PID: 4323, Command: mainExe, ElapsedSec: 50}}
		targets, order := findChatGPTMainTargets(procs, bundle)
		err := svc.defaultQuitChatGPTApp(context.Background(), func(context.Context) ([]ProcessEntry, error) {
			return procs, nil
		}, bundle, targets, order)
		if err == nil {
			t.Fatal("C18: expected pre-signal re-verification failure when PID was reused, got nil")
		}
		if quitCount.Load() != 1 || sigCount.Load() != 0 {
			t.Fatalf("C18: expected quit=1 signal=0 when PID reuse detected before SIGTERM, got quit=%d signal=%d",
				quitCount.Load(), sigCount.Load())
		}
	})
}
