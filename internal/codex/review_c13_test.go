package codex

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestC13_WillRetryTransientErrorAndTerminalDedup(t *testing.T) {
	t.Run("willRetry_true_then_completed_emits_single_done_synchronously", func(t *testing.T) {
		// Exact reproduce.py TestReviewLifecycle signature & synchronous next-line read (no external sleep/mutex).
		var alerts []string
		s := NewStateStore(StateCallbacks{
			OnAlert: func(kind, _, _, _ string, _ int, _ bool) {
				alerts = append(alerts, kind)
			},
		})
		defer s.Close()

		begin := json.RawMessage(`{"threadId":"a","turn":{"id":"t","status":"inProgress"}}`)
		end := json.RawMessage(`{"threadId":"a","turn":{"id":"t","status":"completed","error":null}}`)
		s.HandleNotification("turn/started", begin)
		s.HandleNotification("error", json.RawMessage(`{"threadId":"a","turnId":"t","willRetry":true,"error":{"message":"transient"}}`))
		s.HandleNotification("turn/completed", end)

		if len(alerts) != 1 || alerts[0] != "done" {
			t.Fatalf("C13: retry then completed alerts = %v, want [done]", alerts)
		}
	})

	t.Run("willRetry_false_and_failed_turn_completed_emits_single_error", func(t *testing.T) {
		var (
			mu     sync.Mutex
			alerts []string
		)
		s := NewStateStore(StateCallbacks{
			OnAlert: func(kind, _, _, summary string, _ int, _ bool) {
				mu.Lock()
				alerts = append(alerts, kind+":"+summary)
				mu.Unlock()
			},
		})
		defer s.Close()

		s.HandleNotification("turn/started", json.RawMessage(`{"threadId":"thr_fail","turn":{"id":"t_fail","status":"inProgress"}}`))
		s.HandleNotification("error", json.RawMessage(`{"threadId":"thr_fail","turnId":"t_fail","willRetry":true,"error":{"message":"retrying-1"}}`))
		s.HandleNotification("error", json.RawMessage(`{"threadId":"thr_fail","turnId":"t_fail","willRetry":false,"error":{"message":"permanent-boom"}}`))
		// Duplicate non-retry error + terminal failed turn/completed for the same turnId must NOT double-alert.
		s.HandleNotification("error", json.RawMessage(`{"threadId":"thr_fail","turnId":"t_fail","willRetry":false,"error":{"message":"permanent-boom"}}`))
		s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"thr_fail","turn":{"id":"t_fail","status":"failed","error":{"message":"permanent-boom"}}}`))
		_ = s.FlushAlerts(nil)

		mu.Lock()
		got := append([]string(nil), alerts...)
		mu.Unlock()
		if len(got) != 1 || got[0] != "error:permanent-boom" {
			t.Fatalf("C13: expected exactly 1 terminal error alert for t_fail, got %v", got)
		}
	})

	t.Run("same_thread_same_command_two_approvals_vs_duplicate_delivery", func(t *testing.T) {
		var (
			mu     sync.Mutex
			alerts []string
		)
		s := NewStateStore(StateCallbacks{
			OnAlert: func(kind, tid, _, summary string, _ int, _ bool) {
				mu.Lock()
				alerts = append(alerts, kind+":"+tid+":"+summary)
				mu.Unlock()
			},
		})
		defer s.Close()

		sameCmd := "git push --force-with-lease origin feature/" + strings.Repeat("x", 40)
		req1 := mustJSON(map[string]any{
			"threadId": "thr_same",
			"turnId":   "turn_1",
			"itemId":   "item_1",
			"command":  sameCmd,
		})
		req2 := mustJSON(map[string]any{
			"threadId": "thr_same",
			"turnId":   "turn_1",
			"itemId":   "item_2",
			"command":  sameCmd,
		})

		// First approval + duplicate re-delivery of exact same approval request
		s.HandleServerRequest(json.RawMessage(`101`), "item/commandExecution/requestApproval", req1)
		s.HandleServerRequest(json.RawMessage(`101`), "item/commandExecution/requestApproval", req1)

		// Second distinct approval on the same thread with identical command text
		s.HandleServerRequest(json.RawMessage(`102`), "item/commandExecution/requestApproval", req2)
		_ = s.FlushAlerts(nil)

		mu.Lock()
		count := len(alerts)
		mu.Unlock()
		if count != 2 {
			t.Fatalf("C13: expected 2 callbacks (1 for req1 + 0 for duplicate req1 + 1 for req2), got %d (%v)", count, alerts)
		}
	})

	t.Run("wsSubscriber_immediateCh_direct_channel_read_compat", func(t *testing.T) {
		s := NewStateStore(StateCallbacks{})
		defer s.Close()
		sub, unsub := s.Subscribe()
		defer unsub()

		for i := 0; i < 64; i++ {
			s.broadcastImmediate(WSEvent{Type: "turn_updated"})
		}
		s.HandleServerRequest(
			json.RawMessage("42"),
			"item/commandExecution/requestApproval",
			json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i","command":"echo mock"}`),
		)

		if cap(sub.immediateCh) < 256 || len(sub.immediateCh) != 65 {
			t.Fatalf("C13: wsSubscriber.immediateCh cap=%d len=%d, want cap>=256 len=65", cap(sub.immediateCh), len(sub.immediateCh))
		}
		received := false
		for len(sub.immediateCh) > 0 {
			if (<-sub.immediateCh).Type == "approval_requested" {
				received = true
			}
		}
		if !received || len(s.PendingApprovals("")) != 1 {
			t.Fatalf("C13: expected approval_requested via <-sub.immediateCh (received=%v, pending=%d)", received, len(s.PendingApprovals("")))
		}
	})
}
