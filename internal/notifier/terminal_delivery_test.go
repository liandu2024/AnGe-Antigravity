package notifier

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/config"
)

type terminalTestSender struct {
	firstErr error
	calls    atomic.Int32
}

func (s *terminalTestSender) Send(_ context.Context, _ PushPayload) error {
	if s.calls.Add(1) == 1 {
		return s.firstErr
	}
	return nil
}

func TestTerminalDeliveryRetriesOnlyBeforeConnection(t *testing.T) {
	dial := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("unavailable")}
	for _, tc := range []struct {
		name      string
		err       error
		wantCalls int32
	}{
		{"dial", dial, 2},
		{"read", &net.OpError{Op: "read", Net: "tcp", Err: io.ErrUnexpectedEOF}, 1},
		{"timeout", context.DeadlineExceeded, 1},
		{"mixed", errors.Join(dial, io.ErrUnexpectedEOF), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			ok := &terminalTestSender{}
			transient := &terminalTestSender{firstErr: tc.err}
			n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, ok)
			n.AddSender(transient)
			err := n.NotifyCompleted("cid-"+tc.name, "Done", 2)
			if (err == nil) != (tc.wantCalls == 2) || transient.calls.Load() != tc.wantCalls || ok.calls.Load() != 1 {
				t.Fatalf("sends: successful=%d failed=%d err=%v", ok.calls.Load(), transient.calls.Load(), err)
			}
		})
	}
}

type terminalUnknownTransport struct{ calls atomic.Int32 }

func (s *terminalUnknownTransport) RoundTrip(*http.Request) (*http.Response, error) {
	s.calls.Add(1)
	return nil, io.ErrUnexpectedEOF
}

func TestTerminalDeliveryNoTransportReplayOnUnknownResponse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rt := &terminalUnknownTransport{}
	n := NewNotifier(config.NotificationConfig{Enabled: true, FCMEnabled: true, FCMEndpoint: "https://fcm.invalid/test", FCMDeviceToken: "test"})
	n.Senders()[0].(*FCMClient).client.Transport = rt
	if err := n.NotifyFailed("cid-uncertain", "Failed", 2); err == nil || rt.calls.Load() != 1 {
		t.Fatalf("FCM transport calls=%d err=%v", rt.calls.Load(), err)
	}
}
