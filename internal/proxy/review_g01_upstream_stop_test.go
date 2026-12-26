package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

type g01RoundTripFunc func(*http.Request) (*http.Response, error)

type mockComparableTransport struct {
	fn func(*http.Request) (*http.Response, error)
}

func (m *mockComparableTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return m.fn(r)
}

func (f g01RoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func installMockProxyTransport(p *Proxy, rt http.RoundTripper) {
	if fn, ok := rt.(g01RoundTripFunc); ok {
		rt = &mockComparableTransport{fn: fn}
	}
	p.shortClient = &http.Client{Transport: rt, Timeout: 2 * time.Second}
	p.mediumClient = &http.Client{Transport: rt, Timeout: 5 * time.Second}
	p.longClient = &http.Client{Transport: rt, Timeout: 10 * time.Second}
	p.streamClient = &http.Client{Transport: rt}
}

func TestG01_StopOfflineClearsProxyUpstreamAndClosesSummariesStream(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	insp := inspector.NewInspector(time.Hour)
	insp.ConfigureHermeticScanForTest(1001, 49101, "https", "tok-g01")
	p := NewProxy(insp)

	var activeStreams atomic.Int32
	var totalStreams atomic.Int32
	streamStarted := make(chan struct{}, 4)
	streamExited := make(chan struct{}, 4)

	installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			totalStreams.Add(1)
			activeStreams.Add(1)
			pr, pw := io.Pipe()
			go func() {
				defer func() {
					activeStreams.Add(-1)
					_ = pw.Close()
					select {
					case streamExited <- struct{}{}:
					default:
					}
				}()
				payload, _ := json.Marshal(map[string]any{
					"updates": map[string]any{
						"cid-g01": map[string]any{
							"summary":   "G01 Session",
							"stepCount": 2,
							"status":    "CASCADE_RUN_STATUS_IDLE",
						},
					},
				})
				_, _ = pw.Write(encodeConnectEnvelope(payload))
				select {
				case streamStarted <- struct{}{}:
				default:
				}
				<-r.Context().Done()
			}()
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/connect+json")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       pr,
				Request:    r,
			}, nil
		default:
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(bytes.NewReader([]byte(`{}`))),
				Request:    r,
			}, nil
		}
	}))

	insp.SetManagedCandidateProvider(func() *inspector.ManagedCandidate {
		return &inspector.ManagedCandidate{PID: 1001, CSRFToken: "tok-g01", IsCLI: true}
	})
	// Direct update via healthy InstanceInfo as triggered by Inspector discovery.
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1001,
		Port:      49101,
		Scheme:    "https",
		CSRFToken: "tok-g01",
		IsHealthy: true,
	})

	select {
	case <-streamStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("JetboxSubscribeToSummaries stream did not start")
	}

	deadline := time.Now().Add(time.Second)
	for !p.IsReactiveSummariesLive() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !p.IsReactiveSummariesLive() {
		t.Fatal("expected reactive summaries stream to be live")
	}

	// Stopping Inspector must notify Proxy offline, clear active upstream, and terminate the summaries stream.
	insp.Start() // attach running state using hermetic in-memory mocks
	insp.Stop()

	if port, tok := p.ActiveUpstream(); port != 0 || tok != "" {
		t.Fatalf("G01: expected ActiveUpstream cleared on Stop(), got port=%d token=%q", port, tok)
	}

	stopDeadline := time.Now().Add(1500 * time.Millisecond)
	for (activeStreams.Load() != 0 || p.IsReactiveSummariesLive()) && time.Now().Before(stopDeadline) {
		select {
		case <-streamExited:
		case <-time.After(10 * time.Millisecond):
		}
	}
	if activeStreams.Load() != 0 || p.IsReactiveSummariesLive() {
		t.Fatalf("G01: expected 0 active summary streams and IsReactiveSummariesLive=false, got active=%d live=%v", activeStreams.Load(), p.IsReactiveSummariesLive())
	}

	// Re-connecting once must start only a single summaries subscription stream.
	beforeReconnectTotal := totalStreams.Load()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1002,
		Port:      49102,
		Scheme:    "https",
		CSRFToken: "tok-g01-2",
		IsHealthy: true,
	})
	select {
	case <-streamStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("re-enabled JetboxSubscribeToSummaries stream did not start")
	}
	time.Sleep(40 * time.Millisecond)
	if got := totalStreams.Load() - beforeReconnectTotal; got != 1 || activeStreams.Load() != 1 {
		t.Fatalf("G01: expected exactly 1 new summaries stream on re-enable, got delta=%d active=%d", got, activeStreams.Load())
	}
	p.summariesHub.StopAll()
	_ = context.Background()
}
