package notifier

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

type r4ControlledSender struct {
	calls    atomic.Int32
	entered  chan struct{}
	unblock  chan struct{}
	failNext atomic.Bool
}

func (s *r4ControlledSender) Send(_ context.Context, _ PushPayload) error {
	s.calls.Add(1)
	if s.entered != nil {
		select {
		case s.entered <- struct{}{}:
		default:
		}
	}
	if s.unblock != nil {
		<-s.unblock
	}
	if s.failNext.Swap(false) {
		return errors.New("simulated transient push failure")
	}
	return nil
}

func TestReview24R4_F10_ConcurrentForwardedPushSingleflightAndRetryOnFailure(t *testing.T) {
	t.Run("concurrent_same_event_id_coalesces_to_single_send_and_distinct_id_delivers", func(t *testing.T) {
		s := &r4ControlledSender{
			entered: make(chan struct{}, 4),
			unblock: make(chan struct{}),
		}
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, s)
		n.SetGatewayIdentity("gw-hub", "Hub")

		p1 := PushPayload{
			SourceNodeID: "node-b",
			Category:     "antigravity_action",
			CascadeID:    "cx_same",
			EventID:      "one",
			Title:        "Approval Needed",
			Body:         "Approve command",
		}

		done := make(chan error, 2)
		go func() { done <- n.DispatchForwardedPush(context.Background(), p1) }()
		select {
		case <-s.entered:
		case <-time.After(time.Second):
			close(s.unblock)
			t.Fatal("timed out waiting for first send")
		}

		go func() { done <- n.DispatchForwardedPush(context.Background(), p1) }()
		select {
		case <-s.entered:
			close(s.unblock)
			t.Fatal("duplicate concurrent sender.Send executed for identical event identity")
		case <-time.After(120 * time.Millisecond):
		}

		close(s.unblock)
		for i := 0; i < 2; i++ {
			if err := <-done; err != nil {
				t.Fatalf("concurrent DispatchForwardedPush failed: %v", err)
			}
		}
		if got := s.calls.Load(); got != 1 {
			t.Fatalf("concurrent overlapping sends = %d, want 1", got)
		}

		// Subsequent serial replay of EventID "one" must add 0 sends.
		if err := n.DispatchForwardedPush(context.Background(), p1); err != nil {
			t.Fatalf("serial replay failed: %v", err)
		}
		if got := s.calls.Load(); got != 1 {
			t.Fatalf("after serial replay sends = %d, want 1", got)
		}

		// Distinct EventID "two" on same thread must deliver once.
		p2 := p1
		p2.EventID = "two"
		if err := n.DispatchForwardedPush(context.Background(), p2); err != nil {
			t.Fatalf("distinct event two failed: %v", err)
		}
		if got := s.calls.Load(); got != 2 {
			t.Fatalf("after distinct event two sends = %d, want 2", got)
		}
	})

	t.Run("failed_send_is_not_marked_completed_and_allows_retry", func(t *testing.T) {
		s := &r4ControlledSender{}
		s.failNext.Store(true)
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, s)
		n.SetGatewayIdentity("gw-hub", "Hub")

		p := PushPayload{
			SourceNodeID: "node-b",
			Category:     "antigravity_action",
			CascadeID:    "cx_retry",
			EventID:      "ev-retry-1",
		}
		if err := n.DispatchForwardedPush(context.Background(), p); err == nil {
			t.Fatal("expected error on simulated first send failure")
		}
		if err := n.DispatchForwardedPush(context.Background(), p); err != nil {
			t.Fatalf("expected retry after failure to succeed, got: %v", err)
		}
		if got := s.calls.Load(); got != 2 {
			t.Fatalf("expected 2 total calls (1 fail + 1 successful retry), got %d", got)
		}
	})
}
