package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestThreadReadHTTPSharesOnlyMatchingInFlightReads(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	var reads atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	s := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method != "thread/read" {
			return `"result":{}`
		}
		if reads.Add(1) == 1 {
			close(started)
			<-release
		}
		return `"result":{"thread":{"id":"same","status":"idle","name":"test"}}`
	})
	h := NewHandler(s)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	first, leave := context.WithCancel(ctx)
	defer leave()
	read := func(ctx context.Context) <-chan error {
		ch := make(chan error, 1)
		go func() {
			td, err := h.readThreadForHTTP(ctx, "same")
			if err == nil && (td == nil || td.Name != "test") {
				err = fmt.Errorf("wrong detail: %+v", td)
			}
			ch <- err
		}()
		return ch
	}
	a := read(first)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	b := read(ctx)
	for {
		h.readMu.Lock()
		waiters := 0
		for _, flight := range h.reads {
			waiters = max(waiters, flight.waiters)
		}
		h.readMu.Unlock()
		if waiters == 2 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("concurrent reads were not coalesced")
		case <-time.After(time.Millisecond):
		}
	}
	leave()
	if err := <-a; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled client: %v", err)
	}
	close(release)
	if err := <-b; err != nil || reads.Load() != 1 {
		t.Fatalf("remaining client: %v, reads=%d", err, reads.Load())
	}
	if err := <-read(ctx); err != nil || reads.Load() != 2 {
		t.Fatalf("fresh read: %v, reads=%d", err, reads.Load())
	}
}

func TestLargeThreadOverlapsHeaderAndPageReads(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	s := NewService(ServiceConfig{})
	reqReader, reqWriter := io.Pipe()
	resReader, resWriter := io.Pipe()
	conn := newRPCConn(reqWriter, resReader, nil, nil, nil)
	s.mu.Lock()
	s.conn, s.enabled = conn, true
	s.mu.Unlock()
	t.Cleanup(func() {
		_ = conn.Close()
		_ = reqReader.Close()
		_ = resWriter.Close()
		_ = resReader.Close()
		s.State().Close()
	})
	s.markThreadOversized("large")
	go func() {
		dec := json.NewDecoder(reqReader)
		var msgs [2]rpcEnvelope
		for i := range msgs {
			if dec.Decode(&msgs[i]) != nil {
				return
			}
		}
		// Wait for both requests before replying in reverse order.
		for i := 1; i >= 0; i-- {
			body := `{"thread":{"id":"large","name":"header","status":"idle"}}`
			if msgs[i].Method == "thread/turns/list" {
				body = `{"data":[{"id":"turn","status":"completed"}],"nextCursor":"older"}`
			}
			_, _ = fmt.Fprintf(resWriter, "{\"id\":%s,\"result\":%s}\n", msgs[i].ID, body)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	td, err := s.ReadThread(ctx, "large")
	if err != nil || td.Name != "header" || len(td.Turns) != 1 || td.Turns[0].ID != "turn" || td.NextHistoryCursor == "" {
		t.Fatalf("header and page not assembled concurrently: %+v %v", td, err)
	}
}

func TestRolloutTimingTailExpandsForEarlierPages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-timing.jsonl")
	lines := `{"timestamp":"2026-12-30T00:00:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"previous"}}
` + strings.Repeat("a", 2<<20) + "\n" + `{"timestamp":"2026-12-30T00:00:04Z","type":"event_msg","payload":{"type":"user_message","turn_id":"previous"}}
{"timestamp":"2026-12-30T00:00:05Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"previous"}}
{"timestamp":"2026-12-30T00:00:06Z","type":"event_msg","payload":{"type":"task_started","turn_id":"latest"}}
`
	if err := os.WriteFile(path, []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}
	byID, ordered := loadRolloutTurnTimings(path, map[string]bool{"latest": true})
	if !byID["latest"].sawStart || byID["previous"].sawStart || len(ordered) != 0 {
		t.Fatalf("expected only a tail read, got %+v, %+v", byID, ordered)
	}
	td := ThreadDetail{ID: "timing", Path: path, Turns: []TurnSnapshot{{ID: "previous", Status: "completed"}}}
	enrichTurnsTimestampsFromRollout(&td)
	if td.Turns[0].StartedAtMs != parseRolloutISOToMs("2026-12-30T00:00:00Z") || td.Turns[0].CompletedAtMs != parseRolloutISOToMs("2026-12-30T00:00:05Z") {
		t.Fatalf("tail cache treated a steer as original start: %+v", td.Turns)
	}
}

func TestRolloutLookupUsesServiceHomeAndThreadListPath(t *testing.T) {
	for i := 1; i <= 2; i++ {
		home := t.TempDir()
		s := NewService(ServiceConfig{CodexHome: home})
		defer s.State().Close()
		dir := filepath.Join(home, "sessions")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "rollout-same.jsonl")
		if err := os.WriteFile(path, []byte(strings.Repeat("a", i)), 0600); err != nil {
			t.Fatal(err)
		}
		if got := s.rolloutFileSizeBytes("same"); got != int64(i) {
			t.Fatalf("service %d read size %d", i, got)
		}
		s.listMu.Lock()
		s.threadsCacheData = []ThreadDetail{{ID: "from-list", Path: path}}
		s.listMu.Unlock()
		if got := s.rolloutFileSizeBytes("from-list"); got != int64(i) {
			t.Fatalf("ignored listed path, got %d", got)
		}
	}
}

func TestAcceptedSteerPayloadAndDeliveryBudget(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	defer st.Close()
	st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"root","turn":{"id":"x","status":"inProgress"}}`))
	st.HandleNotification("item/completed", json.RawMessage(`{"threadId":"root","turnId":"x","item":{"id":"earlier","type":"userMessage","content":[{"type":"mention","name":"a","path":"/a"}]}}`))
	st.RecordAcceptedSteer("root", "x", "b", []TurnInputItem{{Type: "mention", Name: "b", Path: "/b"}})
	snap := st.ActiveTurnSnapshot("root")
	if snap == nil || len(snap.PendingSteers) != 1 {
		t.Fatalf("earlier, unrelated mention swallowed steer: %+v", snap)
	}
	pending := TurnSnapshot{ID: "x", PendingSteers: []TurnItemSnapshot{{Type: "userMessage", Text: strings.Repeat("q", maxSubscriberQueueBytes)}}}
	if wsEventApproxBytes(WSEvent{Type: "turn_updated", Turn: &pending}) <= maxSubscriberQueueBytes || approxTurnSnapshotJSONBytes(&pending) <= maxSubscriberQueueBytes {
		t.Fatal("pending inputs are missing from delivery budgets")
	}
	tr := TurnSnapshot{ID: "x", Status: "completed"}
	for i := 0; i < 8; i++ {
		tr.Items = append(tr.Items, TurnItemSnapshot{Type: "agentMessage", ID: fmt.Sprint(i), Text: strings.Repeat("q", 400<<10)})
	}
	last := boundTurnForWSBroadcast(tr)
	raw, err := json.Marshal(WSEvent{Type: "turn_updated", Turn: &last})
	if err != nil || len(raw) > maxSubscriberQueueBytes || len(last.Items) == 0 || last.Items[len(last.Items)-1].ID != "7" || !last.Truncated {
		t.Fatalf("terminal event failed, size %d, kept %d, err %v", len(raw), len(last.Items), err)
	}
}

func TestSubagentClassificationRepairReleasesParent(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	defer st.Close()
	st.MarkSubagentThread("misclassified", "root")
	st.mu.Lock()
	st.setSubagentActiveLocked("root", "misclassified", true)
	st.mu.Unlock()
	st.EnrichThreadListItem(&ThreadDetail{ID: "misclassified", Source: json.RawMessage("null")})
	if !st.IsSubagentThread("misclassified") {
		t.Fatal("null source cannot prove a top-level thread")
	}
	st.EnrichThreadListItem(&ThreadDetail{ID: "misclassified", Source: json.RawMessage(`"cli"`)})
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.hasActiveSubagentsLocked("root") || st.subagentThreads["misclassified"] {
		t.Fatal("corrected root classification still blocks the old parent's completion")
	}
}
