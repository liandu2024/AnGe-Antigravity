package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestG02_SummariesDisconnectImmediatelyInvalidatesAndAllowsPollingOverwrite(t *testing.T) {

	const (
		port        = 49202
		token       = "tok-g02"
		activeID    = "cid-g02-active"
		unloadedID  = "cid-g02-unloaded-history"
	)

	var (
		mu             sync.Mutex
		upstreamStatus = "CASCADE_RUN_STATUS_RUNNING"
		upstreamSteps  = 3
	)

	var streamAttempt atomic.Int32
	stream1Ready := make(chan struct{})
	dropStream1 := make(chan struct{})
	allowReconnect := make(chan struct{})
	stream2Ready := make(chan struct{})
	closeStream2 := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-closeStream2:
		default:
			close(closeStream2)
		}
	})

	p := &Proxy{
		activePort:  port,
		activeToken: token,
	}
	t.Cleanup(func() { p.summariesHub.StopAll() })

	installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			n := streamAttempt.Add(1)
			if n == 1 {
				pr, pw := io.Pipe()
				go func() {
					defer pw.Close()
					mu.Lock()
					st, sc := upstreamStatus, upstreamSteps
					mu.Unlock()
					payload, _ := json.Marshal(map[string]any{
						"updates": map[string]any{
							activeID: map[string]any{
								"summary":             "Active Desktop Session",
								"stepCount":           sc,
								"status":              st,
								"notFullyIdle":        true,
								"backgroundTaskCount": 1,
								"lastModifiedTime":    "2026-12-22T10:00:00Z",
							},
							unloadedID: map[string]any{
								"summary":          "Unloaded Historical Session",
								"stepCount":        12,
								"status":           "CASCADE_RUN_STATUS_IDLE",
								"lastModifiedTime": "2026-12-20T08:00:00Z",
							},
						},
					})
					_, _ = pw.Write(encodeConnectEnvelope(payload))
					close(stream1Ready)
					select {
					case <-dropStream1:
						_ = pw.CloseWithError(io.ErrUnexpectedEOF)
					case <-r.Context().Done():
					}
				}()
				hdr := make(http.Header)
				hdr.Set("Content-Type", "application/connect+json")
				return &http.Response{StatusCode: http.StatusOK, Header: hdr, Body: pr, Request: r}, nil
			}

			// Reconnect attempts wait until allowReconnect is closed so we can test the disconnected backoff window deterministically.
			select {
			case <-allowReconnect:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			pr, pw := io.Pipe()
			go func() {
				defer pw.Close()
				// Simulate a 2-chunk initial burst on reconnect (100 dummy + target active/unloaded in chunk 2)
				// to verify reconnect does not briefly expose pre-disconnect RUNNING state or duplicate completion transitions.
				chunk1 := make(map[string]any, summariesInitialChunkSize)
				for i := 0; i < summariesInitialChunkSize; i++ {
					id := fmt.Sprintf("cid-g02-pad-%03d", i)
					chunk1[id] = map[string]any{
						"summary":          id,
						"stepCount":        1,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-19T00:00:00Z",
					}
				}
				p1, _ := json.Marshal(map[string]any{"updates": chunk1})
				_, _ = pw.Write(encodeConnectEnvelope(p1))

				mu.Lock()
				st, sc := upstreamStatus, upstreamSteps
				mu.Unlock()
				p2, _ := json.Marshal(map[string]any{
					"updates": map[string]any{
						activeID: map[string]any{
							"summary":             "Active Desktop Session",
							"stepCount":           sc,
							"status":              st,
							"notFullyIdle":        false,
							"backgroundTaskCount": 0,
							"lastModifiedTime":    "2026-12-22T10:02:00Z",
						},
						unloadedID: map[string]any{
							"summary":          "Unloaded Historical Session",
							"stepCount":        12,
							"status":           "CASCADE_RUN_STATUS_IDLE",
							"lastModifiedTime": "2026-12-20T08:00:00Z",
						},
					},
				})
				_, _ = pw.Write(encodeConnectEnvelope(p2))
				select {
				case <-stream2Ready:
				default:
					close(stream2Ready)
				}
				select {
				case <-closeStream2:
				case <-r.Context().Done():
				}
			}()
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/connect+json")
			return &http.Response{StatusCode: http.StatusOK, Header: hdr, Body: pr, Request: r}, nil

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			mu.Lock()
			st, sc := upstreamStatus, upstreamSteps
			mu.Unlock()
			// Upstream RAM only returns loaded activeID, NOT unloadedID.
			body, _ := json.Marshal(map[string]any{
				"trajectorySummaries": map[string]any{
					activeID: map[string]any{
						"summary":          "Active Desktop Session",
						"stepCount":        sc,
						"status":           st,
						"lastModifiedTime": "2026-12-22T10:02:00Z",
					},
				},
			})
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(bytes.NewReader(body)),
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

	// Track state transitions (RUNNING -> IDLE completion count) across live -> disconnect -> poll -> reconnect.
	lastObservedStatus := ""
	completionTransitions := 0
	observeActiveStatus := func(status string) {
		if lastObservedStatus == "CASCADE_RUN_STATUS_RUNNING" && status == "CASCADE_RUN_STATUS_IDLE" {
			completionTransitions++
		}
		lastObservedStatus = status
	}

	// 1. Initial fetch brings up JetboxSubscribeToSummaries stream 1 with RUNNING session + unloaded historical session.
	raw1, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
	if err != nil {
		t.Fatalf("initial fetchAllTrajectoriesRaw failed: %v", err)
	}
	<-stream1Ready
	if !p.IsReactiveSummariesLive() {
		t.Fatal("expected IsReactiveSummariesLive() == true while stream 1 is connected")
	}
	if _, isLive := p.summariesHub.SnapshotEntries(port); !isLive {
		t.Fatal("expected SnapshotEntries isLive == true while stream 1 is connected")
	}

	var env1 struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw1, &env1); err != nil {
		t.Fatalf("unmarshal raw1: %v", err)
	}
	if got := env1.TrajectorySummaries[activeID]["status"]; got != "CASCADE_RUN_STATUS_RUNNING" {
		t.Fatalf("expected initial active status RUNNING, got %v", got)
	}
	if _, ok := env1.TrajectorySummaries[unloadedID]; !ok {
		t.Fatalf("expected initial snapshot to contain unloaded historical session %s", unloadedID)
	}
	observeActiveStatus("CASCADE_RUN_STATUS_RUNNING")

	// 2. Stream 1 disconnects abruptly; meanwhile upstream desktop finishes the task (RUNNING -> IDLE, stepCount=5).
	mu.Lock()
	upstreamStatus = "CASCADE_RUN_STATUS_IDLE"
	upstreamSteps = 5
	mu.Unlock()
	close(dropStream1)

	deadline := time.Now().Add(time.Second)
	for p.IsReactiveSummariesLive() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if p.IsReactiveSummariesLive() {
		t.Fatal("G02: expected summariesHub to mark liveConnected=false immediately on stream disconnect")
	}
	if entries, isLive := p.summariesHub.SnapshotEntries(port); isLive {
		t.Fatalf("G02: expected SnapshotEntries to report isLive=false while disconnected (len=%d)", len(entries))
	}

	// 3. Poll conversation list immediately (within the 1s allTrajectoriesTTL window, WITHOUT calling invalidateAllTrajectories manually):
	//    - disconnect must have invalidated allTrajectories automatically;
	//    - GetAllCascadeTrajectories IDLE state must unconditionally overwrite stale RUNNING entry (including clearing stale notFullyIdle);
	//    - unloaded historical session must still be preserved!
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	p.handleGetAllCascadeTrajectories(rec, req, port, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("poll GetAllCascadeTrajectories HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var envPoll struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envPoll); err != nil {
		t.Fatalf("unmarshal poll response: %v", err)
	}
	activePoll := envPoll.TrajectorySummaries[activeID]
	if activePoll == nil {
		t.Fatalf("G02: active session %s missing after disconnected poll", activeID)
	}
	if got := activePoll["status"]; got != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("G02: expected disconnected poll to immediately reflect CASCADE_RUN_STATUS_IDLE, got %v (full=%v)", got, activePoll)
	}
	if activePoll["notFullyIdle"] == true {
		t.Fatalf("G02: expected stale notFullyIdle=true from dead stream to be overwritten, got %v", activePoll)
	}
	if _, ok := envPoll.TrajectorySummaries[unloadedID]; !ok {
		t.Fatalf("G02: expected unloaded historical session %s preserved during disconnected poll", unloadedID)
	}

	// Also verify Watcher's snapshot entrypoint sees IDLE immediately and records 1 RUNNING->IDLE completion transition.
	wSnap, err := p.FetchWatcherCascadeSnapshot(1500*time.Millisecond, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot failed: %v", err)
	}
	wStatus, _ := wSnap.Summaries[activeID]["status"].(string)
	if wStatus != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("G02: expected Watcher snapshot status IDLE while stream disconnected, got %q", wStatus)
	}
	observeActiveStatus(wStatus)
	if completionTransitions != 1 {
		t.Fatalf("G02: expected 1 completion transition on disconnected poll, got %d", completionTransitions)
	}

	// 4. Allow JetboxSubscribeToSummaries to reconnect and verify status never bounces back to RUNNING
	//    and completion transition count stays strictly 1.
	close(allowReconnect)
	select {
	case <-stream2Ready:
	case <-time.After(4 * time.Second):
		t.Fatal("G02: stream 2 did not reconnect")
	}
	deadline = time.Now().Add(time.Second)
	for !p.IsReactiveSummariesLive() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !p.IsReactiveSummariesLive() {
		t.Fatal("G02: expected IsReactiveSummariesLive() == true after stream 2 reconnects")
	}

	wSnapAfter, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot after reconnect failed: %v", err)
	}
	wStatusAfter, _ := wSnapAfter.Summaries[activeID]["status"].(string)
	if wStatusAfter != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("G02: expected status IDLE after reconnect, got %q", wStatusAfter)
	}
	observeActiveStatus(wStatusAfter)
	if completionTransitions != 1 {
		t.Fatalf("G02: expected completion transition count to stay 1 after reconnect, got %d", completionTransitions)
	}
	if _, ok := wSnapAfter.Summaries[unloadedID]; !ok {
		t.Fatalf("G02: expected unloaded historical session %s preserved after reconnect", unloadedID)
	}
}
