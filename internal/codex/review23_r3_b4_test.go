package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestReview23R3_B4_C06_C07_SnapshotMergeLiveDeltaOffsetsAndAuthoritativeCompleted(t *testing.T) {
	t.Run("overlap_with_running_thread_advances_memory_text_and_utf8_offset", func(t *testing.T) {
		st := NewStateStore(StateCallbacks{})
		defer st.Close()

		st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t"}}`))
		td := ThreadDetail{
			ID: "a",
			Turns: []TurnSnapshot{
				{
					ID:     "t",
					Status: "inProgress",
					Items: []TurnItemSnapshot{
						{ID: "m", Type: "agentMessage", Text: "abc"},
					},
				},
			},
		}
		st.MergeThreadDetail(&td)
		if td.Turns[0].Items[0].TextBytes != 3 {
			t.Fatalf("expected merged snapshot TextBytes=3, got %d", td.Turns[0].Items[0].TextBytes)
		}

		sub, unsub := st.Subscribe()
		defer unsub()
		st.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"m","delta":"d"}`))
		events := sub.Drain()
		if len(events) != 1 {
			t.Fatalf("expected 1 delta event, got %+v", events)
		}
		ev := events[0]
		snap := st.ActiveTurnSnapshot("a")
		if ev.StartOffset != 3 || ev.EndOffset != 4 || snap == nil || len(snap.Items) == 0 || snap.Items[0].Text != "abcd" {
			gotText := ""
			if snap != nil && len(snap.Items) > 0 {
				gotText = snap.Items[0].Text
			}
			t.Fatalf("C06/C07 overlap mismatch: delta=[%d,%d) activeText=%q (want [3,4) and \"abcd\")",
				ev.StartOffset, ev.EndOffset, gotText)
		}
	})

	t.Run("late_delta_before_resume_deduplicates_overlap_without_double_append", func(t *testing.T) {
		st := NewStateStore(StateCallbacks{})
		defer st.Close()

		st.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"m","delta":"c"}`))
		td := ThreadDetail{
			ID: "a",
			Turns: []TurnSnapshot{
				{
					ID:     "t",
					Status: "inProgress",
					Items: []TurnItemSnapshot{
						{ID: "m", Type: "agentMessage", Text: "abc"},
					},
				},
			},
		}
		st.MergeThreadDetail(&td)
		if td.Turns[0].Items[0].Text != "abc" || td.Turns[0].Items[0].TextBytes != 3 {
			t.Fatalf("expected merged td item Text=\"abc\" TextBytes=3, got %q (%d)",
				td.Turns[0].Items[0].Text, td.Turns[0].Items[0].TextBytes)
		}

		sub, unsub := st.Subscribe()
		defer unsub()
		st.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"m","delta":"d"}`))
		events := sub.Drain()
		if len(events) != 1 {
			t.Fatalf("expected 1 delta event, got %+v", events)
		}
		ev := events[0]
		snap := st.ActiveTurnSnapshot("a")
		if ev.StartOffset != 3 || ev.EndOffset != 4 || snap == nil || len(snap.Items) == 0 || snap.Items[0].Text != "abcd" {
			gotText := ""
			if snap != nil && len(snap.Items) > 0 {
				gotText = snap.Items[0].Text
			}
			t.Fatalf("C06/C07 after-resume mismatch: delta=[%d,%d) activeText=%q (want [3,4) and \"abcd\")",
				ev.StartOffset, ev.EndOffset, gotText)
		}
	})

	t.Run("live_stream_ahead_of_stale_snapshot_preserves_ahead_text_and_offset", func(t *testing.T) {
		st := NewStateStore(StateCallbacks{})
		defer st.Close()

		st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t"}}`))
		st.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"m","delta":"abcd"}`))

		td := ThreadDetail{
			ID: "a",
			Turns: []TurnSnapshot{
				{
					ID:     "t",
					Status: "inProgress",
					Items: []TurnItemSnapshot{
						{ID: "m", Type: "agentMessage", Text: "abc"},
					},
				},
			},
		}
		st.MergeThreadDetail(&td)
		if td.Turns[0].Items[0].Text != "abcd" || td.Turns[0].Items[0].TextBytes != 4 {
			t.Fatalf("expected ahead live text \"abcd\" (4 B) preserved on GET snapshot, got %q (%d)",
				td.Turns[0].Items[0].Text, td.Turns[0].Items[0].TextBytes)
		}

		sub, unsub := st.Subscribe()
		defer unsub()
		st.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"m","delta":"e"}`))
		ev := sub.Drain()[0]
		snap := st.ActiveTurnSnapshot("a")
		if ev.StartOffset != 4 || ev.EndOffset != 5 || snap.Items[0].Text != "abcde" {
			t.Fatalf("expected next delta [4,5) and \"abcde\", got [%d,%d) and %q",
				ev.StartOffset, ev.EndOffset, snap.Items[0].Text)
		}
	})

	t.Run("item_completed_adopts_authoritative_command_and_message_body_over_late_fragment", func(t *testing.T) {
		st := NewStateStore(StateCallbacks{})
		defer st.Close()

		st.HandleNotification("item/commandExecution/outputDelta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","delta":"tail"}`))
		st.HandleNotification("item/completed", json.RawMessage(`{"threadId":"a","turnId":"t","item":{"id":"cmd","type":"commandExecution","aggregatedOutput":"head-tail","status":"completed"}}`))

		st.HandleNotification("item/agentMessage/delta", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"msg","delta":"tail"}`))
		st.HandleNotification("item/completed", json.RawMessage(`{"threadId":"a","turnId":"t","item":{"id":"msg","type":"agentMessage","text":"head-tail","status":"completed"}}`))

		snap := st.ActiveTurnSnapshot("a")
		if snap == nil || len(snap.Items) != 2 {
			t.Fatalf("expected 2 items in active turn snapshot, got %+v", snap)
		}
		if snap.Items[0].AggregatedOutput != "head-tail" || snap.Items[0].OutputBytes != 9 {
			t.Fatalf("C06/C07 command completed mismatch: got %q bytes=%d, want \"head-tail\" bytes=9",
				snap.Items[0].AggregatedOutput, snap.Items[0].OutputBytes)
		}
		if snap.Items[1].Text != "head-tail" || snap.Items[1].TextBytes != 9 {
			t.Fatalf("C06/C07 message completed mismatch: got %q bytes=%d, want \"head-tail\" bytes=9",
				snap.Items[1].Text, snap.Items[1].TextBytes)
		}
	})
}

func TestReview23R3_B4_C09_BoundedCommandBufferExactBoundariesUTF8AndEmoji(t *testing.T) {
	const limit = cmdOutputHeadMaxBytes + cmdOutputTailMaxBytes // 327,680 B

	t.Run("exact_limit_minus_1_with_straddling_emoji_and_cjk_not_truncated", func(t *testing.T) {
		// 4-byte emoji straddling headMax (65536): 65535 'A' + 4 B '🔨' + 262140 'B' = 327,679 B
		sEmoji := strings.Repeat("A", cmdOutputHeadMaxBytes-1) + "🔨" + strings.Repeat("B", cmdOutputTailMaxBytes-4)
		if len(sEmoji) != limit-1 {
			t.Fatalf("bad fixture len=%d, want %d", len(sEmoji), limit-1)
		}
		b1 := newBoundedCommandBuffer()
		b1.Append(sEmoji)
		got1, trunc1 := b1.String()
		if trunc1 || got1 != sEmoji || !utf8.ValidString(got1) {
			t.Fatalf("limit-1 emoji truncated=%v equal=%v validUTF8=%v", trunc1, got1 == sEmoji, utf8.ValidString(got1))
		}

		// 3-byte CJK '测' straddling headMax (65536): 65535 'A' + 3 B '测' + 262141 'B' = 327,679 B
		sCJK := strings.Repeat("A", cmdOutputHeadMaxBytes-1) + "测" + strings.Repeat("B", cmdOutputTailMaxBytes-3)
		if len(sCJK) != limit-1 {
			t.Fatalf("bad CJK fixture len=%d, want %d", len(sCJK), limit-1)
		}
		b2 := newBoundedCommandBuffer()
		b2.Append(sCJK)
		got2, trunc2 := b2.String()
		if trunc2 || got2 != sCJK || !utf8.ValidString(got2) {
			t.Fatalf("limit-1 CJK truncated=%v equal=%v validUTF8=%v", trunc2, got2 == sCJK, utf8.ValidString(got2))
		}
	})

	t.Run("exact_limit_327680_single_and_multi_chunk_not_truncated_and_preserves_emoji", func(t *testing.T) {
		s := strings.Repeat("A", cmdOutputHeadMaxBytes-1) + "🔨" + strings.Repeat("B", cmdOutputTailMaxBytes-3)
		if len(s) != limit {
			t.Fatalf("bad fixture len=%d, want %d", len(s), limit)
		}

		bSingle := newBoundedCommandBuffer()
		bSingle.Append(s)
		gotSingle, truncSingle := bSingle.String()
		if truncSingle || gotSingle != s || !strings.Contains(gotSingle, "🔨") || !utf8.ValidString(gotSingle) {
			t.Fatalf("exact limit single-chunk: truncated=%v equal=%v hasEmoji=%v validUTF8=%v",
				truncSingle, gotSingle == s, strings.Contains(gotSingle, "🔨"), utf8.ValidString(gotSingle))
		}

		bChunked := newBoundedCommandBuffer()
		bChunked.Append(s[:65536]) // splits right after 1st byte of 🔨
		bChunked.Append(s[65536:131072])
		bChunked.Append(s[131072:])
		gotChunked, truncChunked := bChunked.String()
		if truncChunked || gotChunked != s || !strings.Contains(gotChunked, "🔨") || !utf8.ValidString(gotChunked) {
			t.Fatalf("exact limit multi-chunk: truncated=%v equal=%v hasEmoji=%v validUTF8=%v",
				truncChunked, gotChunked == s, strings.Contains(gotChunked, "🔨"), utf8.ValidString(gotChunked))
		}
	})

	t.Run("limit_plus_1_327681_truncates_with_clean_utf8_on_both_head_and_tail_boundaries", func(t *testing.T) {
		// Place 4-byte '🔨' straddling byte 65535..65539 so head ends mid-rune AND dropped byte 1 leaves
		// orphan continuation bytes at start of tail!
		// Total = 65535 ('A') + 4 ('🔨') + 262139 ('B') + 3 ('测') = 327,681 B (limit + 1).
		sEmoji := strings.Repeat("A", cmdOutputHeadMaxBytes-1) + "🔨" + strings.Repeat("B", cmdOutputTailMaxBytes-5) + "测"
		if len(sEmoji) != limit+1 {
			t.Fatalf("bad limit+1 fixture len=%d, want %d", len(sEmoji), limit+1)
		}
		b1 := newBoundedCommandBuffer()
		b1.Append(sEmoji)
		got1, trunc1 := b1.String()
		if !trunc1 {
			t.Fatalf("expected truncated=true at limit+1 (%d B)", len(sEmoji))
		}
		if !utf8.ValidString(got1) {
			t.Fatalf("limit+1 emoji produced invalid UTF-8!")
		}
		if !strings.HasSuffix(got1, "测") {
			t.Fatalf("expected tail suffix '测' preserved intact, got tail=%q", got1[max(0, len(got1)-16):])
		}

		// Place 3-byte '测' straddling headMax AND another '测' straddling the 1-byte drop point!
		// head takes 65535 'A' + 1st byte of '测' (65536). Remaining p has 2 bytes of first '测' + '中' (3 B) + ...
		// Total = 327,681 B -> p has 262,145 B -> drops 1st byte of p, leaving 1 continuation byte of '测' at start of tail!
		sCJK := strings.Repeat("A", cmdOutputHeadMaxBytes-1) + "测" + "中" + strings.Repeat("B", cmdOutputTailMaxBytes-4)
		if len(sCJK) != limit+1 {
			t.Fatalf("bad CJK limit+1 fixture len=%d, want %d", len(sCJK), limit+1)
		}
		b2 := newBoundedCommandBuffer()
		b2.Append(sCJK)
		got2, trunc2 := b2.String()
		if !trunc2 || !utf8.ValidString(got2) {
			t.Fatalf("limit+1 CJK: truncated=%v validUTF8=%v", trunc2, utf8.ValidString(got2))
		}
	})
}

func TestReview23R3_B4_C12_LargeHistoryDedupSingleflightResumeDegradeAndOverlappingRPCID(t *testing.T) {
	t.Run("large_9mib_history_omits_duplicate_raw_and_bounds_response_well_under_hub_16mib", func(t *testing.T) {
		out9M := strings.Repeat("A", 9<<20)
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/read" {
				return fmt.Sprintf(`"result":{"thread":{"id":"a","turns":[`+
					`{"id":"t_big","status":"completed","items":[{"id":"cmd","type":"commandExecution","command":"cat big.log","aggregatedOutput":%q}]},`+
					`{"id":"t_companion","status":"completed","items":[{"id":"m_ok","type":"agentMessage","text":"part1-part2"}]}`+
					`]}}`, out9M)
			}
			return `"result":{}`
		})

		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/a", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET /gateway/codex/threads/a status=%d body=%s", w.Code, w.Body.String())
		}
		if w.Body.Len() > 8<<20 {
			t.Fatalf("C12: 9 MiB completed command response size=%d bytes, want <= 8 MiB (Hub limit 16 MiB)", w.Body.Len())
		}

		var resp struct {
			Thread ThreadDetail `json:"thread"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if len(resp.Thread.Turns) != 2 {
			t.Fatalf("expected 2 turns, got %d", len(resp.Thread.Turns))
		}
		bigItem := resp.Thread.Turns[0].Items[0]
		if len(bigItem.Raw) != 0 {
			t.Fatalf("C12: structured commandExecution item retained redundant Raw (%d bytes)", len(bigItem.Raw))
		}
		if !bigItem.Truncated || bigItem.OutputBytes != int64(len(out9M)) {
			t.Fatalf("C12: expected Truncated=true OutputBytes=%d, got Truncated=%v OutputBytes=%d",
				len(out9M), bigItem.Truncated, bigItem.OutputBytes)
		}
		if companion := resp.Thread.Turns[1].Items[0].Text; companion != "part1-part2" {
			t.Fatalf("C12: companion item text corrupted: got %q, want \"part1-part2\"", companion)
		}
	})

	t.Run("concurrent_resume_merges_inflight_calls_per_conn_and_thread", func(t *testing.T) {
		var requests atomic.Int32
		started := make(chan struct{})
		release := make(chan struct{})
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/resume" {
				if requests.Add(1) == 1 {
					close(started)
					<-release
				}
				return `"result":{"thread":{"id":"a"}}`
			}
			return `"result":{}`
		})

		shortCtx, shortCancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
		defer shortCancel()
		longCtx, longCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer longCancel()

		errShortCh := make(chan error, 1)
		errLong1Ch := make(chan error, 1)
		errLong2Ch := make(chan error, 1)

		go func() { errLong1Ch <- s.ResumeThread(longCtx, "a") }()
		select {
		case <-started:
		case <-longCtx.Done():
			t.Fatal("timed out waiting for first thread/resume")
		}

		// Launch a short-timeout caller and another long-timeout caller concurrently while flight is in progress.
		go func() { errShortCh <- s.ResumeThread(shortCtx, "a") }()
		go func() { errLong2Ch <- s.ResumeThread(longCtx, "a") }()

		// Wait for shortCtx to time out: it must return DeadlineExceeded WITHOUT aborting the shared flight!
		if shortErr := <-errShortCh; !errors.Is(shortErr, context.DeadlineExceeded) {
			t.Fatalf("expected short-ctx caller to return DeadlineExceeded, got %v", shortErr)
		}

		close(release)
		if err := <-errLong1Ch; err != nil {
			t.Fatalf("long caller 1 failed: %v", err)
		}
		if err := <-errLong2Ch; err != nil {
			t.Fatalf("long caller 2 failed: %v", err)
		}
		if got := requests.Load(); got != 1 {
			t.Fatalf("C12: concurrent ResumeThread sent %d RPC requests on same conn, want 1", got)
		}
	})

	t.Run("resume_unsupported_reports_truthful_static_header_degradation", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/read":
				return `"result":{"thread":{"id":"a","status":{"type":"active"}}}`
			case "thread/turns/list":
				return `"error":{"code":-32601,"message":"unimplemented"}`
			case "thread/resume":
				return `"error":{"code":-32602,"message":"unsupported option excludeTurns"}`
			}
			return `"result":{}`
		})
		s.State().SetLoadedThreads([]string{"a"})
		s.markThreadOversized("a")

		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/a", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 degraded response, got %d %s", w.Code, w.Body.String())
		}
		if s.conn.isThreadResumed("a") {
			t.Fatal("thread a must NOT be marked resumed after -32602 error")
		}
		if strings.Contains(w.Body.String(), "保留会话头与实时增量输出") {
			t.Fatalf("C12: resume failed yet degraded notice still claims live incremental output: %s", w.Body.String())
		}
	})

	t.Run("overlapping_bidirectional_rpc_id_never_fails_outgoing_call", func(t *testing.T) {
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		defer c2sR.Close()
		defer s2cW.Close()

		conn := newRPCConn(c2sW, s2cR, nil, nil, nil)
		defer conn.Close()

		callStarted := make(chan json.RawMessage, 1)
		go func() {
			dec := json.NewDecoder(c2sR)
			for {
				var env rpcEnvelope
				if err := dec.Decode(&env); err != nil {
					return
				}
				if env.Method == "turn/start" {
					callStarted <- append(json.RawMessage(nil), env.ID...)
				}
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		type turnReply struct {
			Turn TurnSnapshot `json:"turn"`
		}
		resCh := make(chan error, 1)
		var gotReply turnReply
		go func() {
			resCh <- conn.Call(ctx, "turn/start", map[string]any{"threadId": "a"}, &gotReply)
		}()

		outID := <-callStarted // id == 1

		// 1. Server sends an oversized incoming server request with the SAME numeric id (1)!
		_, _ = fmt.Fprintf(s2cW, `{"jsonrpc":"2.0","method":"item/fileChange/requestApproval","id":%s,"params":{"blob":"`, string(outID))
		chunk := []byte(strings.Repeat("X", 64<<10))
		for written := 0; written < defaultStdioMaxLineBytes+128*1024; written += len(chunk) {
			_, _ = s2cW.Write(chunk)
		}
		_, _ = s2cW.Write([]byte("\"}}\n"))

		// 2. Server sends the real response for outgoing turn/start id=1: outgoing Call MUST succeed!
		_, _ = fmt.Fprintf(s2cW, `{"jsonrpc":"2.0","id":%s,"result":{"turn":{"id":"turn_ok_1","status":"inProgress"}}}`+"\n", string(outID))

		if err := <-resCh; err != nil {
			t.Fatalf("C12: oversized incoming server request with same id=%s killed outgoing turn/start: %v", string(outID), err)
		}
		if gotReply.Turn.ID != "turn_ok_1" {
			t.Fatalf("expected turn_ok_1, got %+v", gotReply)
		}
	})
}

func TestReview23R3_B4_C08_ReconnectApprovalAuthorityTerminalIdempotencyAndEmptyResync(t *testing.T) {
	t.Run("empty_loaded_list_without_authoritative_thread_evidence_keeps_pending_and_blocks_rotation", func(t *testing.T) {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			return `"result":{"data":[]}`
		})
		st := s.State()
		st.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`))
		st.HandleTransportDisconnect()
		s.bootstrapConnectedState(context.Background(), s.conn)

		if n := len(st.PendingApprovals("")); n != 1 {
			t.Fatalf("C08: empty loaded/list wiped pending approval without thread authority! pending=%d", n)
		}
		if st.CanSafelyRotateDaemon() {
			t.Fatal("C08: CanSafelyRotateDaemon() = true while disconnected approval lacks terminal evidence")
		}

		// Contrast: when thread/read provides authoritative terminal turn status, approval resolves and rotation unblocks.
		sAuth := review23PipeService(t, func(e rpcEnvelope) string {
			switch e.Method {
			case "thread/loaded/list":
				return `"result":{"data":[]}`
			case "thread/read":
				return `"result":{"thread":{"id":"a","status":"idle","turns":[{"id":"t","status":"completed"}]}}`
			}
			return `"result":{}`
		})
		stAuth := sAuth.State()
		stAuth.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`))
		stAuth.HandleTransportDisconnect()
		sAuth.bootstrapConnectedState(context.Background(), sAuth.conn)

		if n := len(stAuth.PendingApprovals("")); n != 0 {
			t.Fatalf("C08: authoritative completed turn on thread/read should resolve stale disconnected approval, pending=%d", n)
		}
		if !stAuth.CanSafelyRotateDaemon() {
			t.Fatal("C08: expected CanSafelyRotateDaemon() = true after authoritative completed turn calibration")
		}
	})

	t.Run("get_before_terminal_cleans_approvals_releases_activity_and_fires_done_alert_once", func(t *testing.T) {
		var (
			mu           sync.Mutex
			active       bool
			actionAlerts int
			doneAlerts   int
			dismissCalls int
		)
		st := NewStateStore(StateCallbacks{
			OnActivityChange: func(a bool) {
				mu.Lock()
				active = a
				mu.Unlock()
			},
			OnAlert: func(kind, _, _, _ string, _ int, _ bool) {
				mu.Lock()
				switch kind {
				case "action":
					actionAlerts++
				case "done":
					doneAlerts++
				}
				mu.Unlock()
			},
			OnDismissApproval: func(_, _ string) {
				mu.Lock()
				dismissCalls++
				mu.Unlock()
			},
		})
		defer st.Close()

		st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"a","turn":{"id":"t"}}`))
		st.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`))
		st.MergeThreadDetail(&ThreadDetail{ID: "a", Turns: []TurnSnapshot{{ID: "t", Status: "completed"}}})
		st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t","status":"completed"}}`))
		// Duplicate turn/completed must NOT fire a second done alert!
		st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t","status":"completed"}}`))
		_ = st.FlushAlerts(context.Background())

		mu.Lock()
		gotActive := active
		gotAction := actionAlerts
		gotDone := doneAlerts
		gotDismiss := dismissCalls
		mu.Unlock()

		if n := len(st.PendingApprovals("")); n != 0 || gotActive || gotDone != 1 || gotAction != 1 || gotDismiss != 1 {
			t.Fatalf("C08 GET-before-terminal mismatch: pending=%d active=%v doneAlerts=%d actionAlerts=%d dismiss=%d (want 0, false, 1, 1, 1)",
				n, gotActive, gotDone, gotAction, gotDismiss)
		}
	})

	t.Run("resync_required_always_serializes_explicit_empty_pending_approvals_array", func(t *testing.T) {
		st := NewStateStore(StateCallbacks{})
		defer st.Close()

		st.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`))
		sub, unsub := st.Subscribe()
		defer unsub()
		st.HandleNotification("serverRequest/resolved", json.RawMessage(`{"threadId":"a","requestId":1}`))
		for i := 0; i < 256; i++ {
			st.HandleNotification("item/agentMessage/delta", mustJSON(map[string]any{
				"threadId": "a",
				"turnId":   "t",
				"itemId":   fmt.Sprint(i),
				"delta":    "x",
			}))
		}
		sawResync := false
		for _, ev := range sub.Drain() {
			if ev.Type == "resync_required" {
				sawResync = true
				body, err := json.Marshal(ev)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(body), `"pendingApprovals":[]`) {
					t.Fatalf("C08: resync_required omitted authoritative empty pendingApprovals: %s", string(body))
				}
			}
		}
		if !sawResync {
			t.Fatal("expected resync_required event")
		}
	})
}

func TestReview23R3_B4_C05_AlertGenerationAndOrphanedSlowNotifyDismissOrdering(t *testing.T) {
	t.Run("slow_notify_across_close_and_restart_delivers_notify_before_dismiss", func(t *testing.T) {
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		delivered := make(chan string, 2)
		st := NewStateStore(StateCallbacks{
			OnAlert: func(_, _, _, _ string, _ int, _ bool) {
				close(started)
				<-release
				delivered <- "notify"
				close(done)
			},
			OnDismissApproval: func(_, _ string) {
				delivered <- "dismiss"
			},
		})
		defer st.Close()

		st.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`))
		<-started
		st.Close()
		st.StartAlerts()
		st.HandleNotification("serverRequest/resolved", json.RawMessage(`{"threadId":"a","requestId":1}`))
		_ = st.FlushAlerts(context.Background())
		close(release)
		<-done

		a := <-delivered
		var b string
		select {
		case b = <-delivered:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for deferred dismiss delivery")
		}
		if a != "notify" || b != "dismiss" {
			t.Fatalf("C05: expected [notify, dismiss], got [%s, %s]", a, b)
		}
	})

	t.Run("slow_old_notify_across_reset_new_notify_and_dismiss_delivers_dismiss_last", func(t *testing.T) {
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		delivered := make(chan string, 3)
		var calls atomic.Int32
		st := NewStateStore(StateCallbacks{
			OnAlertDedup: func(_, _, _, _ string, _ int, _ bool, _ string) {
				if calls.Add(1) == 1 {
					close(started)
					<-release
					delivered <- "old notify"
					close(done)
				} else {
					delivered <- "new notify"
				}
			},
			OnDismissApproval: func(_, _ string) {
				delivered <- "dismiss"
			},
		})
		defer st.Close()

		const req = `{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`
		st.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(req))
		<-started
		st.ResetSessionState()
		st.Close()
		st.StartAlerts()
		st.HandleServerRequest(json.RawMessage("2"), "item/commandExecution/requestApproval", json.RawMessage(req))
		st.HandleNotification("serverRequest/resolved", json.RawMessage(`{"threadId":"a","requestId":2}`))
		_ = st.FlushAlerts(context.Background())
		close(release)
		<-done

		var got [3]string
		for i := 0; i < 3; i++ {
			select {
			case got[i] = <-delivered:
			case <-time.After(time.Second):
				t.Fatalf("timed out waiting for delivery #%d (got so far: %v)", i+1, got[:i])
			}
		}
		if got[2] != "dismiss" {
			t.Fatalf("C05: expected dismiss last after both notifies, got %v", got)
		}
	})

	t.Run("slow_old_notify_returning_while_new_approval_still_pending_never_dismisses_active_approval", func(t *testing.T) {
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		var dismissCount atomic.Int32
		var calls atomic.Int32
		st := NewStateStore(StateCallbacks{
			OnAlertDedup: func(_, _, _, _ string, _ int, _ bool, _ string) {
				if calls.Add(1) == 1 {
					close(started)
					<-release
					close(done)
				}
			},
			OnDismissApproval: func(_, _ string) {
				dismissCount.Add(1)
			},
		})
		defer st.Close()

		const req = `{"threadId":"a","turnId":"t","itemId":"cmd","command":"echo x"}`
		st.HandleServerRequest(json.RawMessage("1"), "item/commandExecution/requestApproval", json.RawMessage(req))
		<-started
		st.ResetSessionState()
		st.Close()
		st.StartAlerts()
		// Request 2 arrives and remains PENDING (not resolved!).
		st.HandleServerRequest(json.RawMessage("2"), "item/commandExecution/requestApproval", json.RawMessage(req))
		_ = st.FlushAlerts(context.Background())

		close(release)
		<-done
		time.Sleep(30 * time.Millisecond)

		if got := dismissCount.Load(); got != 0 {
			t.Fatalf("C05: old slow notify returning dismissed active pending request #2! dismissCount=%d", got)
		}
		if n := len(st.PendingApprovals("a")); n != 1 {
			t.Fatalf("expected request #2 still pending, got %d", n)
		}
	})
}

func TestReview23R3_B4_C17_GitDiffSinglePrefixStripExactRepoABMatching(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	defer st.Close()
	st.RememberThreadMeta("a", "repo-ab", "/repo")

	combinedDiff := strings.Join([]string{
		"diff --git a/mod.go b/mod.go",
		"--- a/mod.go",
		"+++ b/mod.go",
		"@@ -1 +1 @@",
		"-old",
		"+RIGHT_ROOT_MOD",
		"diff --git a/a/mod.go b/a/mod.go",
		"--- a/a/mod.go",
		"+++ b/a/mod.go",
		"@@ -1 +1 @@",
		"-old",
		"+SUBDIR_A_MOD",
		"diff --git a/b/mod.go b/b/mod.go",
		"--- a/b/mod.go",
		"+++ b/b/mod.go",
		"@@ -1 +1 @@",
		"-old",
		"+SUBDIR_B_MOD",
	}, "\n")

	st.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
		"threadId": "a",
		"turnId":   "t",
		"diff":     combinedDiff,
	}))

	st.HandleServerRequest(json.RawMessage("41"), "item/fileChange/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i_root","path":"/repo/mod.go","startedAtMs":1}`))
	st.HandleServerRequest(json.RawMessage("42"), "item/fileChange/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i_sub_a","path":"/repo/a/mod.go","startedAtMs":2}`))
	st.HandleServerRequest(json.RawMessage("43"), "item/fileChange/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i_sub_b","path":"/repo/b/mod.go","startedAtMs":3}`))

	approvals := st.PendingApprovals("a")
	if len(approvals) != 3 {
		t.Fatalf("expected 3 pending approvals, got %d", len(approvals))
	}

	pRoot := approvals[0].Preview
	if !strings.Contains(pRoot.DiffPreview, "+RIGHT_ROOT_MOD") ||
		strings.Contains(pRoot.DiffPreview, "+SUBDIR_A_MOD") ||
		strings.Contains(pRoot.DiffPreview, "+SUBDIR_B_MOD") {
		t.Fatalf("C17: /repo/mod.go preview mixed subdir diffs: %q", pRoot.DiffPreview)
	}

	pSubA := approvals[1].Preview
	if !strings.Contains(pSubA.DiffPreview, "+SUBDIR_A_MOD") ||
		strings.Contains(pSubA.DiffPreview, "+RIGHT_ROOT_MOD") ||
		strings.Contains(pSubA.DiffPreview, "+SUBDIR_B_MOD") {
		t.Fatalf("C17: /repo/a/mod.go preview mixed other diffs: %q", pSubA.DiffPreview)
	}

	pSubB := approvals[2].Preview
	if !strings.Contains(pSubB.DiffPreview, "+SUBDIR_B_MOD") ||
		strings.Contains(pSubB.DiffPreview, "+RIGHT_ROOT_MOD") ||
		strings.Contains(pSubB.DiffPreview, "+SUBDIR_A_MOD") {
		t.Fatalf("C17: /repo/b/mod.go preview mixed other diffs: %q", pSubB.DiffPreview)
	}
}
