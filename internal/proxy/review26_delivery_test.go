package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestReview26OfflineSendReceipts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const cid = "11111111-2222-3333-4444-555555555555"
	const client = "msg-26"
	large := strings.Repeat("x", 300*1024)
	for _, tc := range []struct {
		name, body, header, ledger, status string
		code                               int
	}{
		{"large-json", `{"cascadeId":"` + cid + `","items":[{"text":"` + large + `"}]}`, client, SendLedgerStateDelivered, SendStatusReplayedAccepted, 200},
		{"ids-after-media", `{"media":[{"inlineData":"` + large + `"}],"cascadeId":"` + cid + `","clientMessageId":"` + client + `"}`, "", SendLedgerStateDelivered, SendStatusReplayedAccepted, 200},
		{"proto", "\x0a\x24" + cid + "\x12\x04\x0a\x02ok", client, SendLedgerStateDelivered, SendStatusReplayedAccepted, 200},
		{"unknown", `{"items":[{"text":"` + large + `"}],"cascadeId":"` + cid + `"}`, client, SendLedgerStateUnknown, SendStatusUnknown, 502},
		{"unreadable", `{"cascadeId":"` + cid + `","items":[`, client, SendLedgerStateDelivered, SendStatusUnknown, 503},
		{"conflict", `{"items":[{"text":"` + large + `"}],"cascadeId":"` + cid + `","clientMessageId":"other"}`, client, SendLedgerStateDelivered, SendStatusNotForwarded, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Proxy{lastConnectedPort: 4100, lastConnectedScheme: "https", lastConnectedToken: "t"}
			target := p.sendUpstreamTargetFor("https", 4100, "t")
			e, _ := p.acquireOrJoinSendIdempotency("", target, cid, client)
			p.completeSendIdempotency("", target, cid, client, e, tc.ledger, 200, nil, []byte("{}"))
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(tc.body))
			req.Header.Set("X-Client-Message-Id", tc.header)
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)
			if got := rec.Header().Get(HeaderMgySendStatus); rec.Code != tc.code || got != tc.status {
				t.Fatalf("status %d %q, want %d %q", rec.Code, got, tc.code, tc.status)
			}
			if known, state := p.lookupSendDeliveryReceipt("", cid, client); !known || state != tc.ledger {
				t.Fatalf("receipt changed to %v %q", known, state)
			}
		})
	}
}

func TestReview26ActiveSlotAfterSameProcessReconnect(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := &Proxy{activePort: 4100, activeScheme: "https", activeToken: "t", lastConnectedPort: 4100, lastConnectedScheme: "https", lastConnectedToken: "t", lastConnectedPID: 31000}
	started := make(chan struct{}, 2)
	p.streamClient = &http.Client{Transport: g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/StreamAgentStateUpdates") {
			started <- struct{}{}
		}
		return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	})}
	defer p.ClearUpstream()
	rel := p.agentStateHub.Acquire(p, "case1")
	defer rel()
	for _, phase := range []string{"initial", "reconnected"} {
		if phase == "reconnected" {
			p.updateUpstream(inspector.InstanceInfo{})
			p.updateUpstream(inspector.InstanceInfo{IsHealthy: true, PID: 31000, Scheme: "https", Port: 4100, CSRFToken: "t"})
		}
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s stream failed to start for existing subscriber", phase)
		}
	}
}
