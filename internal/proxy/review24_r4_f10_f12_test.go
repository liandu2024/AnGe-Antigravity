package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
)

func TestReview24R4_F10_EventsAlertPreservesEventID(t *testing.T) {
	p := &Proxy{}
	t.Cleanup(p.Shutdown)

	sub, unsub := p.events.subscribe(func(context.Context, <-chan struct{}) {})
	defer unsub()

	al1 := p.EnrichAlert("done", "cx_thread_1", "Task 1", "Completed")
	al1.EventID = "evt-biz-one"
	p.BroadcastAlertEventWithMeta(al1)

	al2 := p.EnrichAlertWithID("action", "cx_thread_2", "evt-biz-two", "Task 2", "Needs approval")
	p.BroadcastAlertEventWithMeta(al2)

	var got []EventsAlert
	for i := 0; i < 2; i++ {
		select {
		case item := <-sub.alerts:
			got = append(got, item)
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for alert %d", i+1)
		}
	}

	if got[0].EventID != "evt-biz-one" || got[1].EventID != "evt-biz-two" {
		t.Fatalf("expected alert EventIDs [evt-biz-one, evt-biz-two], got [%q, %q]", got[0].EventID, got[1].EventID)
	}
	raw, err := json.Marshal(eventsFrame{Type: "alert", Rev: 1, TS: 1000, Alert: &got[0]})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"eventId":"evt-biz-one"`) {
		t.Fatalf("expected JSON frame to serialize alert.eventId, got %s", string(raw))
	}
}

func TestReview24R4_F12_UsageLateMetadataAfterSwitchAndStaleLiveStream(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"AGY_DATA_DIR", "MULTIGRAVITY_DATA_DIR", "COCKPIT_TOOLS_DATA_DIR"} {
		t.Setenv(k, dir)
	}
	cockpit.ResetQuotaEstimateCaches()
	defer cockpit.ResetQuotaEstimateCaches()

	makeMetaResp := func(r *http.Request, n int, rid string) *http.Response {
		raw := fmt.Sprintf(`{"generatorMetadata":[{"chatModel":{"model":"gemini-4-carbon","modelDisplayName":"Gemini 4","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"8192","estimatedTokensUsed":"%d"}},"usage":{"inputTokens":%d,"outputTokens":10,"responseId":"%s"}}}]}`, n, n, rid)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw)), Request: r}
	}

	// Part 1: Stale live stream usage on 49501 must NOT bleed into 49502 after upstream switch
	const liveCID = "r4-live-switch"
	bStreamSeen := make(chan struct{}, 1)
	startA := make(chan struct{})
	releaseA := make(chan struct{})

	tr := &mockComparableTransport{fn: func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/StreamAgentStateUpdates"):
			if r.URL.Port() == "49501" {
				raw := encodeConnectEnvelope([]byte(`{"update":{"contextWindowUsage":{"estimatedTokensUsed":100,"maxContextTokens":4096}}}`))
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{"Content-Type": {"application/connect+json"}},
					Body:       io.NopCloser(bytes.NewReader(raw)),
					Request:    r,
				}, nil
			}
			select {
			case bStreamSeen <- struct{}{}:
			default:
			}
			return &http.Response{StatusCode: 404, Header: make(http.Header), Body: http.NoBody, Request: r}, nil
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			if r.URL.Port() == "49501" {
				bodyBytes, _ := io.ReadAll(r.Body)
				if strings.Contains(string(bodyBytes), "r4-late-acct") {
					close(startA)
					<-releaseA
					return makeMetaResp(r, 100, "response-from-A"), nil
				}
				return makeMetaResp(r, 100, ""), nil
			}
			bodyBytes, _ := io.ReadAll(r.Body)
			if strings.Contains(string(bodyBytes), "r4-late-acct") {
				return makeMetaResp(r, 700, "response-from-B"), nil
			}
			return makeMetaResp(r, 700, ""), nil
		}
		return &http.Response{StatusCode: 404, Header: make(http.Header), Body: http.NoBody, Request: r}, nil
	}}
	client := &http.Client{Transport: tr}
	p := &Proxy{
		shortClient:  client,
		mediumClient: client,
		streamClient: client,
		activePort:   49501,
		activeToken:  "fake-a",
		activeScheme: "https",
	}
	t.Cleanup(p.Shutdown)

	rel := p.agentStateHub.Acquire(p, liveCID)
	defer rel()
	deadline := time.Now().Add(time.Second)
	for {
		used, maxTok, ok := p.agentStateHub.LiveContextUsage(liveCID, time.Second)
		if ok && used == 100 && maxTok == 4096 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("initial A live stream usage did not arrive")
		}
		time.Sleep(time.Millisecond)
	}

	// Part 2: Concurrent late metadata response from A while switching to B & account b@example.invalid
	bindAcct := func(email string) {
		cockpit.BumpAccountEpoch()
		cockpit.ApplyQuotaTokenEstimatesReadOnly(&cockpit.CockpitQuotaResponse{
			CurrentAccount: &cockpit.AccountQuota{Email: email},
		}, time.Now())
	}
	bindAcct("a@example.invalid")

	lateDone := make(chan *ContextMeterItem, 1)
	go func() { lateDone <- p.FetchContextMeter("r4-late-acct") }()
	select {
	case <-startA:
	case <-time.After(2 * time.Second):
		close(releaseA)
		t.Fatal("timed out waiting for A metadata request")
	}

	// Switch upstream 49501 -> 49502 and switch account a -> b
	p.mu.Lock()
	p.upstreamEpoch.Add(1)
	p.activePort = 49502
	p.activeToken = "fake-b"
	p.mu.Unlock()
	p.agentStateHub.OnUpstreamChanged(p, 49502)
	bindAcct("b@example.invalid")

	select {
	case <-bStreamSeen:
	case <-time.After(2 * time.Second):
		close(releaseA)
		t.Fatal("B stream did not restart on 49502")
	}

	meterLive := p.FetchContextMeter(liveCID)
	if meterLive == nil || meterLive.InputTokens != 700 || meterLive.UsedTokens != 700 || meterLive.MaxTokens != 8192 {
		close(releaseA)
		t.Fatalf("expected B metadata 700/8192 without stale A live usage, got %+v", meterLive)
	}

	meterB := p.FetchContextMeter("r4-late-acct")
	if meterB == nil || meterB.InputTokens != 700 {
		close(releaseA)
		t.Fatalf("expected B metadata 700, got %+v", meterB)
	}

	close(releaseA)
	if lateItem := <-lateDone; lateItem != nil {
		t.Fatalf("expected stale in-flight A metadata result to be discarded (nil), got %+v", lateItem)
	}

	cockpit.FlushPoolUsage()
	raw, err := os.ReadFile(filepath.Join(config.GetDataDir(), "quota_usage_events.json"))
	if err != nil {
		t.Fatalf("read quota_usage_events.json: %v", err)
	}
	var st struct {
		Events []struct {
			RID     string `json:"rid"`
			Tokens  int64  `json:"tokens"`
			Account string `json:"account_key"`
		} `json:"events"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	hasB := false
	for _, ev := range st.Events {
		if ev.RID == "response-from-A" && ev.Account == "b@example.invalid" {
			t.Fatalf("late A usage was erroneously charged to account B: %+v", ev)
		}
		if ev.RID == "response-from-B" && ev.Account == "b@example.invalid" && ev.Tokens == 710 {
			hasB = true
		}
	}
	if !hasB {
		t.Fatalf("expected B usage event (710 tokens) persisted for b@example.invalid, got %+v", st.Events)
	}
}
