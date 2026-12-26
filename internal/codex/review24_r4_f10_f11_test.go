package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func TestReview24R4_F10_UnattributedCompletionAndIdentifiedCompletion(t *testing.T) {
	for _, identified := range []bool{false, true} {
		t.Run(fmt.Sprintf("identified_%t", identified), func(t *testing.T) {
			s := NewStateStore(StateCallbacks{})
			defer s.Close()

			for i := 1; i <= 2; i++ {
				turnID := fmt.Sprintf("t%d", i)
				s.HandleNotification("turn/started", mustJSON(map[string]any{
					"threadId": "a",
					"turn":     map[string]any{"id": turnID, "status": "inProgress"},
				}))
				s.HandleServerRequest(
					mustJSON(i),
					"item/commandExecution/requestApproval",
					mustJSON(map[string]any{
						"threadId": "a",
						"turnId":   turnID,
						"itemId":   "cmd",
						"command":  fmt.Sprintf("echo %d", i),
					}),
				)
			}

			turnPayload := map[string]any{"status": "completed"}
			if identified {
				turnPayload["id"] = "t1"
			}
			s.HandleNotification("turn/completed", mustJSON(map[string]any{
				"threadId": "a",
				"turn":     turnPayload,
			}))

			gotActive := s.ActiveTurnID("a")
			pending := s.PendingApprovals("a")
			if gotActive != "t2" {
				t.Fatalf("ActiveTurnID(\"a\") = %q, want \"t2\"", gotActive)
			}
			wantPending := 2
			if identified {
				wantPending = 1
			}
			if len(pending) != wantPending {
				t.Fatalf("len(PendingApprovals(\"a\")) = %d, want %d", len(pending), wantPending)
			}
		})
	}
}

func TestReview24R4_F10_ResumeAndReadTerminalConvergence(t *testing.T) {
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/resume", "thread/read":
			return `"result":{"thread":{"id":"a","status":"idle","turns":[{"id":"t","status":"completed"}]}}`
		}
		return `"result":{}`
	})

	s.state.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t","status":"inProgress"}}`))
	s.state.HandleServerRequest(json.RawMessage("11"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo ok"}`))

	if err := s.ResumeThread(context.Background(), "a"); err != nil {
		t.Fatalf("ResumeThread: %v", err)
	}
	td, err := s.ReadThread(context.Background(), "a")
	if err != nil {
		t.Fatalf("ReadThread: %v", err)
	}
	if td.IsRunning || len(td.PendingApprovals) != 0 || s.state.ActiveTurnID("a") != "" {
		t.Fatalf("failed to converge after Resume+Read: running=%t pending=%d active=%q turns=%s",
			td.IsRunning, len(td.PendingApprovals), s.state.ActiveTurnID("a"), mustJSON(td.Turns))
	}
	if len(td.Turns) == 0 || td.Turns[0].Status != "completed" {
		t.Fatalf("expected turn t status=completed, got %+v", td.Turns)
	}
}

func TestReview24R4_F10_QueuedAlertResolvedBeforeDispatchSkipsNotify(t *testing.T) {
	ready := make(chan struct{})
	release := make(chan struct{})
	delivered := make(chan string, 8)

	s := NewStateStore(StateCallbacks{
		OnAlertDedup: func(_, threadID, _, _ string, _ int, _ bool, _ string) {
			if threadID == "blocker" {
				close(ready)
				<-release
				return
			}
			delivered <- "notify:" + threadID
		},
		OnDismissApproval: func(threadID, _ string) {
			if threadID != "blocker" {
				delivered <- "dismiss:" + threadID
			}
		},
	})
	defer s.Close()

	s.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"blocker","turnId":"t","itemId":"cmd","command":"echo block"}`))
	<-ready

	// Request 2 is resolved while queued behind blocker; request 3 stays pending and must notify.
	s.HandleServerRequest(json.RawMessage("2"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo resolved"}`))
	s.HandleNotification("serverRequest/resolved", json.RawMessage(`{"threadId":"a","requestId":2}`))
	s.HandleServerRequest(json.RawMessage("3"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"b","turnId":"t","itemId":"cmd","command":"echo active"}`))

	if got := len(s.PendingApprovals("a")); got != 0 {
		close(release)
		t.Fatalf("pending for a before release = %d, want 0", got)
	}
	close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.FlushAlerts(ctx); err != nil {
		t.Fatalf("FlushAlerts: %v", err)
	}
	close(delivered)

	var gotEvents []string
	for ev := range delivered {
		gotEvents = append(gotEvents, ev)
		if ev == "notify:a" {
			t.Fatalf("already-resolved approval on thread a still emitted notify: %v", gotEvents)
		}
	}
	foundB := false
	for _, ev := range gotEvents {
		if ev == "notify:b" {
			foundB = true
		}
	}
	if !foundB {
		t.Fatalf("expected active approval on thread b to notify, got %v", gotEvents)
	}
}

func TestReview24R4_F10_GitDiffPreviewQuotedSpaceAndHunkIsolation(t *testing.T) {
	cases := []struct {
		name      string
		diff      string
		reqPath   string
		wantRight bool
	}{
		{
			name: "git_unquoted_path_with_space",
			diff: "diff --git a/other mod.go b/other mod.go\n--- a/other mod.go\n+++ b/other mod.go\n@@ -1 +1 @@\n-before\n+WRONG\n" +
				"diff --git a/mod.go b/mod.go\n--- a/mod.go\n+++ b/mod.go\n@@ -1 +1 @@\n-before\n+RIGHT\n",
			reqPath:   "/repo/mod.go",
			wantRight: true,
		},
		{
			name: "git_c_quoted_path_with_space",
			diff: "diff --git \"a/other\\tmod.go\" \"b/other\\tmod.go\"\n--- \"a/other\\tmod.go\"\n+++ \"b/other\\tmod.go\"\n@@ -1 +1 @@\n-before\n+WRONG\n" +
				"diff --git \"a/my mod.go\" \"b/my mod.go\"\n--- \"a/my mod.go\"\n+++ \"b/my mod.go\"\n@@ -1 +1 @@\n-before\n+RIGHT\n",
			reqPath:   "/repo/my mod.go",
			wantRight: true,
		},
		{
			name: "hunk_body_fake_header",
			diff: "diff --git a/other.go b/other.go\n--- a/other.go\n+++ b/other.go\n@@ -1 +1,2 @@\n-before\n+++ b/mod.go\n+WRONG\n" +
				"diff --git a/mod.go b/mod.go\n--- a/mod.go\n+++ b/mod.go\n@@ -1 +1 @@\n-before\n+RIGHT\n",
			reqPath:   "/repo/mod.go",
			wantRight: true,
		},
		{
			name:      "no_match_does_not_leak_unrelated_diff",
			diff:      "diff --git a/other.go b/other.go\n--- a/other.go\n+++ b/other.go\n@@ -1 +1 @@\n-before\n+WRONG\n",
			reqPath:   "/repo/missing.go",
			wantRight: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStateStore(StateCallbacks{})
			defer s.Close()
			s.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t",
				"diff":     tc.diff,
			}))
			s.HandleServerRequest(json.RawMessage("1"), "item/fileChange/requestApproval", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t",
				"itemId":   "f",
				"path":     tc.reqPath,
				"cwd":      "/repo",
			}))
			pending := s.PendingApprovals("a")
			if len(pending) != 1 || pending[0].Preview == nil {
				t.Fatalf("missing preview: %+v", pending)
			}
			got := pending[0].Preview.DiffPreview
			if strings.Contains(got, "WRONG") {
				t.Fatalf("preview leaked WRONG section: %q", got)
			}
			if tc.wantRight && !strings.Contains(got, "RIGHT") {
				t.Fatalf("preview missing RIGHT section: %q", got)
			}
			if !tc.wantRight && strings.TrimSpace(got) != "" {
				t.Fatalf("expected empty diff preview on unmatched file, got %q", got)
			}
		})
	}
}

func TestReview24R4_F10_QuitChatGPTAppStillAliveReturnsError(t *testing.T) {
	const bundle = "/fake/ChatGPT.app"
	entries := []ProcessEntry{{PID: 12345, Command: expectedChatGPTMainExecutable(bundle), ElapsedSec: 40}}
	targets, order := findChatGPTMainTargets(entries, bundle)

	for _, sigFail := range []bool{false, true} {
		t.Run(fmt.Sprintf("signal_error_%t", sigFail), func(t *testing.T) {
			var quitCalls, termCalls int
			s := NewService(ServiceConfig{
				GOOS: "darwin",
				ProcessVerifier: func(context.Context, ProcessEntry, string) error {
					return nil
				},
				AppleScriptQuitter: func(context.Context, string) error {
					quitCalls++
					return errors.New("simulated refusal")
				},
				ProcessSignaler: func(int, syscall.Signal) error {
					termCalls++
					if sigFail {
						return errors.New("simulated signal failure")
					}
					return nil
				},
				QuitGraceTimeout: time.Microsecond,
				QuitPostTermWait: time.Microsecond,
				QuitPollInterval: time.Microsecond,
			})
			defer s.Stop()

			err := s.defaultQuitChatGPTApp(
				context.Background(),
				func(context.Context) ([]ProcessEntry, error) { return entries, nil },
				bundle,
				targets,
				order,
			)
			if err == nil || quitCalls != 1 || termCalls != 1 {
				t.Fatalf("still-alive target must fail: err=%v quit=%d term=%d", err, quitCalls, termCalls)
			}
		})
	}
}

func TestReview24R4_F11_WSFrameAndResync2MiBBudgetAllTypes(t *testing.T) {
	for _, kind := range []string{"reason", "reasoning", "fileChange"} {
		t.Run(kind, func(t *testing.T) {
			s := NewStateStore(StateCallbacks{})
			defer s.Close()
			sub, unsub := s.Subscribe()
			defer unsub()

			payload := strings.Repeat("p", maxSubscriberQueueBytes+1)
			switch kind {
			case "reason":
				s.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", mustJSON(map[string]any{
					"threadId": "a",
					"turnId":   "t",
					"itemId":   "i",
					"command":  "echo ok",
					"reason":   payload,
				}))
			case "reasoning":
				s.HandleNotification("item/completed", mustJSON(map[string]any{
					"threadId": "a",
					"turnId":   "t",
					"item":     map[string]any{"id": "i", "type": "reasoning", "summary": []string{payload}},
				}))
			case "fileChange":
				s.HandleNotification("item/completed", mustJSON(map[string]any{
					"threadId": "a",
					"turnId":   "t",
					"item": map[string]any{
						"id":      "i",
						"type":    "fileChange",
						"changes": []any{map[string]any{"path": "x", "diff": payload}},
					},
				}))
			}

			sub.mu.Lock()
			charged := sub.immediateBytes + sub.trailingBytesLocked()
			sub.mu.Unlock()

			batch := sub.Drain()
			if len(batch) == 0 {
				t.Fatal("expected resync_required event")
			}
			rawJSON, err := json.Marshal(batch)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}
			if charged > maxSubscriberQueueBytes || len(rawJSON) > maxSubscriberQueueBytes || batch[0].Type != "resync_required" {
				t.Fatalf("budget exceeded: type=%s charged=%d json=%d limit=%d",
					batch[0].Type, charged, len(rawJSON), maxSubscriberQueueBytes)
			}
			if kind == "reason" {
				if len(batch[0].PendingApprovals) != 1 || batch[0].PendingApprovals[0].ApprovalKey == "" || batch[0].PendingApprovals[0].ThreadID != "a" {
					t.Fatalf("approval identity lost on bounded resync_required: %+v", batch[0].PendingApprovals)
				}
			}
		})
	}
}

func TestReview24R4_F11_HistoryActualJSONBudgetSingleTurnPaginationAndResumeMissingMethod(t *testing.T) {
	t.Run("html_escaped_single_turn_6x512KiB_stays_under_6MiB", func(t *testing.T) {
		items := make([]string, 6)
		for i := range items {
			items[i] = fmt.Sprintf(`{"id":"i%d","type":"agentMessage","text":"%s"}`, i, strings.Repeat("<", 512<<10))
		}
		raw := `"result":{"thread":{"id":"a","turns":[{"id":"t","status":"completed","items":[` + strings.Join(items, ",") + `]}]}}`
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/read" {
				return raw
			}
			return `"result":{}`
		})
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/a", nil))
		if w.Code != http.StatusOK || w.Body.Len() > maxDeliveredThreadTotalBytes {
			t.Fatalf("HTTP %d bodyLen=%d > limit=%d", w.Code, w.Body.Len(), maxDeliveredThreadTotalBytes)
		}
	})

	t.Run("single_turn_many_items_segments_with_cursor_and_reachable_page_endpoint", func(t *testing.T) {
		items := make([]string, 20)
		for i := range items {
			items[i] = fmt.Sprintf(`{"id":"item_%02d","type":"agentMessage","text":"%s"}`, i, strings.Repeat("A", 420<<10))
		}
		raw := `"result":{"thread":{"id":"a","turns":[{"id":"t_big","status":"completed","items":[` + strings.Join(items, ",") + `]}]}}`
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/read" {
				return raw
			}
			return `"result":{}`
		})
		h := NewHandler(s)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/a", nil))
		if w.Code != http.StatusOK || w.Body.Len() > maxDeliveredThreadTotalBytes {
			t.Fatalf("HTTP %d bodyLen=%d > limit=%d", w.Code, w.Body.Len(), maxDeliveredThreadTotalBytes)
		}
		var env struct {
			Thread struct {
				HistoryTruncated  bool           `json:"historyTruncated"`
				NextHistoryCursor string         `json:"nextHistoryCursor"`
				Turns             []TurnSnapshot `json:"turns"`
			} `json:"thread"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		cursor := env.Thread.NextHistoryCursor
		if cursor == "" {
			t.Fatalf("expected non-empty nextHistoryCursor on segmented single turn, got %+v", env.Thread)
		}
		wPage := httptest.NewRecorder()
		h.ServeHTTP(wPage, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/a/turns?cursor="+cursor, nil))
		if wPage.Code != http.StatusOK || wPage.Body.Len() > maxDeliveredThreadTotalBytes || !strings.Contains(wPage.Body.String(), "item_00") {
			t.Fatalf("expected reachable earlier items page <= 6MiB containing item_00, HTTP=%d len=%d", wPage.Code, wPage.Body.Len())
		}
	})

	t.Run("resume_missing_method_does_not_claim_live_resumed", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/read":
				return `"result":{"thread":{"id":"a","status":"active"}}`
			case "thread/turns/list", "thread/resume":
				return `"error":{"code":-32601,"message":"Method not found"}`
			}
			return `"result":{}`
		})
		s.state.SetLoadedThreads([]string{"a"})
		s.markThreadOversized("a")

		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/a", nil))
		if s.conn.isThreadResumed("a") {
			t.Fatalf("expected isThreadResumed(\"a\") == false when thread/resume returned -32601")
		}
		if strings.Contains(w.Body.String(), "保留会话头与实时增量输出") {
			t.Fatalf("response falsely claims live output subscription: %s", w.Body.String())
		}
	})
}

func TestReview24R4_F11_ShorterTerminalOverridesLiveAndOmittedPreserves(t *testing.T) {
	for _, kind := range []string{"agentMessage", "commandExecution"} {
		t.Run(kind+"_shorter_terminal_and_omitted_preserve", func(t *testing.T) {
			s := NewStateStore(StateCallbacks{})
			defer s.Close()

			deltaMethod := "item/agentMessage/delta"
			field := "text"
			if kind == "commandExecution" {
				deltaMethod = "item/commandExecution/outputDelta"
				field = "aggregatedOutput"
			}

			s.HandleNotification(deltaMethod, json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i1","delta":"right-wrong"}`))
			s.HandleNotification("item/completed", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t",
				"item":     map[string]any{"id": "i1", "type": kind, field: "right", "status": "completed"},
			}))

			// Omitted field on i2 must NOT wipe live delta!
			s.HandleNotification(deltaMethod, json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i2","delta":"keep-live"}`))
			s.HandleNotification("item/completed", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t",
				"item":     map[string]any{"id": "i2", "type": kind, "status": "completed"},
			}))

			snap := s.ActiveTurnSnapshot("a")
			if snap == nil || len(snap.Items) != 2 {
				t.Fatalf("unexpected snapshot: %+v", snap)
			}
			got1 := firstNonEmptyStr(snap.Items[0].Text, snap.Items[0].AggregatedOutput)
			bytes1 := max(snap.Items[0].TextBytes, snap.Items[0].OutputBytes)
			if got1 != "right" || bytes1 != 5 {
				t.Fatalf("expected shorter terminal 'right' (5B), got %q (%dB)", got1, bytes1)
			}
			got2 := firstNonEmptyStr(snap.Items[1].Text, snap.Items[1].AggregatedOutput)
			if got2 != "keep-live" {
				t.Fatalf("omitted terminal field wiped live output: got %q", got2)
			}
		})
	}

	// Boundary checks for 327,679, 327,680, 327,681 B (single frame & 16 KiB chunks + emoji at exact 320 KiB cap).
	const capBytes = cmdOutputHeadMaxBytes + cmdOutputTailMaxBytes // 327,680
	for _, totalLen := range []int{capBytes - 1, capBytes, capBytes + 1} {
		for _, chunked := range []bool{false, true} {
			t.Run(fmt.Sprintf("cmd_boundary_%d_chunked_%t", totalLen, chunked), func(t *testing.T) {
				s := NewStateStore(StateCallbacks{})
				defer s.Close()
				src := strings.Repeat("x", totalLen-4) + "🚀" // 4-byte UTF-8 emoji at tail boundary
				if !chunked {
					s.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
						"threadId": "a", "turnId": "t", "itemId": "cmd", "delta": src,
					}))
				} else {
					for off := 0; off < len(src); {
						end := min(off+(16<<10), len(src))
						for end < len(src) && end > off && !utf8.RuneStart(src[end]) {
							end--
						}
						s.HandleNotification("item/commandExecution/outputDelta", mustJSON(map[string]any{
							"threadId": "a", "turnId": "t", "itemId": "cmd", "delta": src[off:end],
						}))
						off = end
					}
				}
				snap := s.ActiveTurnSnapshot("a")
				if snap == nil || len(snap.Items) != 1 {
					t.Fatal("missing snapshot")
				}
				it := snap.Items[0]
				if totalLen <= capBytes {
					if it.Truncated || it.AggregatedOutput != src || it.OutputBytes != int64(totalLen) {
						t.Fatalf("len=%d chunked=%t: truncated=%t outLen=%d want=%d bytes=%d",
							totalLen, chunked, it.Truncated, len(it.AggregatedOutput), len(src), it.OutputBytes)
					}
				} else {
					if !it.Truncated || it.OutputBytes != int64(totalLen) || !strings.HasSuffix(it.AggregatedOutput, "🚀") {
						t.Fatalf("len=%d chunked=%t: expected truncated with emoji tail preserved, truncated=%t bytes=%d",
							totalLen, chunked, it.Truncated, it.OutputBytes)
					}
				}
			})
		}
	}
}

func TestReview24R4_F11_KnownTurnsConcurrentIsolationAndSubmissionWatermark(t *testing.T) {
	s := NewStateStore(StateCallbacks{})
	defer s.Close()

	baseTurns := make([]TurnSnapshot, 200)
	for i := range baseTurns {
		baseTurns[i] = TurnSnapshot{ID: fmt.Sprintf("turn-%d", i), Status: "completed"}
	}
	for th := 0; th < 64; th++ {
		s.RecordKnownTurns(fmt.Sprintf("thread-%d", th), baseTurns)
	}

	// Prime immutable COW snapshot and verify zero allocations on steady-state read.
	_ = s.KnownTurnIDsForThread("thread-0")
	allocs := testing.AllocsPerRun(50, func() {
		m := s.KnownTurnIDsForThread("thread-0")
		if len(m) != 200 {
			t.Fatalf("expected 200 turns, got %d", len(m))
		}
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op on steady-state KnownTurnIDsForThread, got %v", allocs)
	}

	// Multi-goroutine concurrent stress under -race: readers on thread-0 + writers on other threads + in-flight permit protection.
	permit := s.BeginInFlightTurnWrite("thread-0", "subm-keep")
	defer s.EndInFlightTurnWrite(permit, false)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				m := s.KnownTurnIDsForThread("thread-0")
				if len(m) < 200 || !m["turn-0"] || !m["turn-199"] {
					t.Errorf("corrupted thread-0 known turns: len=%d", len(m))
					return
				}
			}
		}()
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 150; i++ {
				tid := fmt.Sprintf("ephemeral-%d-%d", worker, i)
				s.RecordKnownTurns(tid, []TurnSnapshot{{ID: "t0", Status: "completed"}})
			}
		}(g)
	}
	wg.Wait()

	if len(s.KnownTurnIDsForThread("thread-0")) != 200 {
		t.Fatalf("in-flight protected thread-0 bucket was evicted or altered")
	}
}
