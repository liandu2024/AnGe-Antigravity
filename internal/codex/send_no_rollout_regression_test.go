package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStartThreadSkipsRedundantResumeAndSucceedsWhenRolloutNotYetMaterialized(t *testing.T) {
	var resumeCalls atomic.Int32
	var turnStartCalls atomic.Int32

	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/start":
			return `"result":{"thread":{"id":"thr_fresh_empty","cwd":"/tmp/demo"}}`
		case "thread/resume":
			resumeCalls.Add(1)
			return `"error":{"code":-32600,"message":"no rollout found for thread id thr_fresh_empty"}`
		case "turn/start":
			n := turnStartCalls.Add(1)
			return fmt.Sprintf(`"result":{"turn":{"id":"turn_first_%d","threadId":"thr_fresh_empty","status":"inProgress","clientSubmissionId":"sub_fresh_%d"}}`, n, n)
		}
		return `"result":{}`
	})

	td, firstTurn, err := s.StartThread(context.Background(), CreateThreadParams{
		Cwd:                "/tmp/demo",
		Prompt:             "review this project",
		ClientSubmissionID: "sub_fresh_1",
	}, false)
	if err != nil {
		t.Fatalf("StartThread failed on freshly started thread: %v", err)
	}
	if td == nil || td.ID != "thr_fresh_empty" {
		t.Fatalf("unexpected thread detail: %+v", td)
	}
	if firstTurn == nil || firstTurn.ID != "turn_first_1" {
		t.Fatalf("unexpected first turn: %+v", firstTurn)
	}
	if got := resumeCalls.Load(); got != 0 {
		t.Fatalf("StartThread must NOT invoke redundant thread/resume after thread/start, got %d calls", got)
	}
	if got := turnStartCalls.Load(); got != 1 {
		t.Fatalf("expected 1 turn/start call, got %d", got)
	}

	// Subsequent turn on the same connection must also skip thread/resume.
	secondTurn, err := s.StartTurn(context.Background(), StartTurnParams{
		ThreadID:           "thr_fresh_empty",
		Prompt:             "follow up",
		ClientSubmissionID: "sub_fresh_2",
	}, false)
	if err != nil {
		t.Fatalf("second StartTurn failed: %v", err)
	}
	if secondTurn == nil || secondTurn.ID == "" {
		t.Fatalf("unexpected second turn: %+v", secondTurn)
	}
	if got := resumeCalls.Load(); got != 0 {
		t.Fatalf("expected 0 thread/resume calls across both turns, got %d", got)
	}
}

func TestStartTurnProceedsWhenResumeReportsNoRolloutFound(t *testing.T) {
	var resumeCalls atomic.Int32
	var turnStartCalls atomic.Int32

	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/resume":
			resumeCalls.Add(1)
			return `"error":{"code":-32600,"message":"no rollout found for thread id thr_empty_loaded"}`
		case "turn/start":
			n := turnStartCalls.Add(1)
			return fmt.Sprintf(`"result":{"turn":{"id":"turn_empty_%d","threadId":"thr_empty_loaded","status":"inProgress","clientSubmissionId":"sub_empty_%d"}}`, n, n)
		}
		return `"result":{}`
	})

	turn1, err := s.StartTurn(context.Background(), StartTurnParams{
		ThreadID:           "thr_empty_loaded",
		Prompt:             "first prompt on pre-existing empty thread",
		ClientSubmissionID: "sub_empty_1",
	}, false)
	if err != nil {
		t.Fatalf("StartTurn should proceed past no-rollout resume error: %v", err)
	}
	if turn1 == nil || turn1.ID != "turn_empty_1" {
		t.Fatalf("unexpected turn1: %+v", turn1)
	}
	if got := resumeCalls.Load(); got != 1 {
		t.Fatalf("expected 1 initial resume probe, got %d", got)
	}

	// Once turn/start succeeds, connection marks thread resumed so subsequent sends skip resume.
	turn2, err := s.StartTurn(context.Background(), StartTurnParams{
		ThreadID:           "thr_empty_loaded",
		Prompt:             "second prompt",
		ClientSubmissionID: "sub_empty_2",
	}, false)
	if err != nil {
		t.Fatalf("second StartTurn failed: %v", err)
	}
	if turn2 == nil || turn2.ID != "turn_empty_2" {
		t.Fatalf("unexpected turn2: %+v", turn2)
	}
	if got := resumeCalls.Load(); got != 1 {
		t.Fatalf("expected connection to remember resumed state after first turn/start, got %d resume calls", got)
	}
}

func TestReadThreadFallsBackWhenThreadNotMaterializedYet(t *testing.T) {
	s := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method == "thread/read" {
			var p struct {
				IncludeTurns bool `json:"includeTurns"`
			}
			_ = json.Unmarshal(e.Params, &p)
			if p.IncludeTurns {
				return `"error":{"code":-32600,"message":"thread thr_unmat is not materialized yet; includeTurns is unavailable before first user message"}`
			}
			return `"result":{"thread":{"id":"thr_unmat","name":"New Empty Task","cwd":"/tmp/demo","status":"idle"}}`
		}
		return `"result":{}`
	})

	td, err := s.ReadThread(context.Background(), "thr_unmat")
	if err != nil {
		t.Fatalf("ReadThread should gracefully fall back for unmaterialized thread: %v", err)
	}
	if td == nil || td.ID != "thr_unmat" || td.Name != "New Empty Task" {
		t.Fatalf("unexpected thread detail: %+v", td)
	}
}

func TestBootstrapCalibrationHandlesUnmaterializedLoadedThreadWithoutLooping(t *testing.T) {
	var resumeCalls atomic.Int32
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/loaded/list":
			return `"result":{"data":["thr_empty_boot"]}`
		case "thread/resume":
			resumeCalls.Add(1)
			return `"error":{"code":-32600,"message":"no rollout found for thread id thr_empty_boot"}`
		case "thread/list":
			return `"result":{"data":[],"nextCursor":""}`
		}
		return `"result":{}`
	})

	s.bootstrapConnectedState(context.Background(), s.conn)
	if !s.State().IsActivityCalibrated() {
		t.Fatalf("expected bootstrapConnectedState to calibrate cleanly when loaded thread has no rollout yet (resumeCalls=%d)", resumeCalls.Load())
	}
	if got := resumeCalls.Load(); got != 1 {
		t.Fatalf("expected 1 resume attempt during calibration, got %d", got)
	}
	// Ensure no runaway calibration retry fires.
	time.Sleep(150 * time.Millisecond)
	if got := resumeCalls.Load(); got != 1 {
		t.Fatalf("unexpected retry loop on unmaterialized loaded thread: resumeCalls=%d", got)
	}
}

func TestBootstrapCalibrationSkipsHeavyResumeForIdleLargeRolloutThread(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	sessDir := filepath.Join(codexHome, "sessions", "2026", "12", "26")
	if err := os.MkdirAll(sessDir, 0755); err != nil {
		t.Fatal(err)
	}
	bigFile := filepath.Join(sessDir, "rollout-2026-12-26T12-00-00-thr_huge_idle.jsonl")
	if err := os.WriteFile(bigFile, make([]byte, 4096), 0644); err != nil {
		t.Fatal(err)
	}
	prevThresh := largeRolloutBootstrapThresholdBytes
	largeRolloutBootstrapThresholdBytes = 1024
	defer func() { largeRolloutBootstrapThresholdBytes = prevThresh }()

	var resumeCalls atomic.Int32
	var lightReadCalls atomic.Int32
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/loaded/list":
			return `"result":{"data":["thr_huge_idle"]}`
		case "thread/read":
			var p struct {
				IncludeTurns bool `json:"includeTurns"`
			}
			_ = json.Unmarshal(e.Params, &p)
			if p.IncludeTurns {
				t.Errorf("unexpected heavy thread/read(includeTurns=true) for idle large rollout thread")
			}
			lightReadCalls.Add(1)
			return `"result":{"thread":{"id":"thr_huge_idle","name":"Huge Session","cwd":"/tmp/demo","status":"idle"}}`
		case "thread/resume":
			resumeCalls.Add(1)
			return `"result":{"thread":{"id":"thr_huge_idle","status":"idle"}}`
		case "thread/list":
			return `"result":{"data":[],"nextCursor":""}`
		}
		return `"result":{}`
	})

	s.bootstrapConnectedState(context.Background(), s.conn)
	if !s.State().IsActivityCalibrated() {
		t.Fatal("expected bootstrap calibration to succeed via lightweight header probe for idle large rollout")
	}
	if got := lightReadCalls.Load(); got != 1 {
		t.Fatalf("expected 1 lightweight thread/read call, got %d", got)
	}
	if got := resumeCalls.Load(); got != 0 {
		t.Fatalf("expected 0 heavy thread/resume calls for idle large rollout, got %d", got)
	}
}

func TestReadThreadBoundedFallbackReversesNewestFirstTurnsToChronologicalOrder(t *testing.T) {
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/read":
			return `"result":{"thread":{"id":"thr_order","name":"Big Order Test","cwd":"/tmp/demo","status":"idle"}}`
		case "thread/turns/list":
			var p struct {
				Cursor string `json:"cursor"`
			}
			_ = json.Unmarshal(e.Params, &p)
			nextCur := `"cur_older_1"`
			if p.Cursor == "cur_older_1" {
				nextCur = `""`
			}
			// Upstream Codex returns newest-first (UUIDv7 descending).
			return `"result":{"data":[` +
				`{"id":"01a2b112-59cc-70b1-95f9-c5fd4f1e306b","status":"completed","items":[{"id":"u_new","type":"userMessage","text":"latest prompt"},{"id":"a_new","type":"agentMessage","text":"latest reply"}]},` +
				`{"id":"01a2b0af-ee84-7d51-ac7f-53ac3d0a999d","status":"completed","items":[{"id":"u_mid","type":"userMessage","text":"middle prompt"},{"id":"a_mid","type":"agentMessage","text":"middle reply"}]},` +
				`{"id":"01a29c1e-dc6d-7ce0-a05f-64fea7d6b477","status":"completed","items":[{"id":"u_old","type":"userMessage","text":"oldest prompt"},{"id":"a_old","type":"agentMessage","text":"oldest reply"}]}` +
				`],"nextCursor":` + nextCur + `}`
		}
		return `"result":{}`
	})
	s.markThreadOversized("thr_order")

	td, err := s.ReadThread(context.Background(), "thr_order")
	if err != nil {
		t.Fatalf("ReadThread oversized: %v", err)
	}
	if len(td.Turns) != 3 {
		t.Fatalf("expected 3 turns, got %d", len(td.Turns))
	}
	wantOrder := []string{
		"01a29c1e-dc6d-7ce0-a05f-64fea7d6b477",
		"01a2b0af-ee84-7d51-ac7f-53ac3d0a999d",
		"01a2b112-59cc-70b1-95f9-c5fd4f1e306b",
	}
	for i, wantID := range wantOrder {
		if td.Turns[i].ID != wantID {
			t.Fatalf("turn[%d].ID = %q, want %q (full order: %q, %q, %q)",
				i, td.Turns[i].ID, wantID, td.Turns[0].ID, td.Turns[1].ID, td.Turns[2].ID)
		}
	}

	// Verify pagination via ReadThreadHistoryPage also returns chronological order.
	page, _, _, err := s.ReadThreadHistoryPage(context.Background(), "thr_order", td.NextHistoryCursor, 20)
	if err != nil {
		t.Fatalf("ReadThreadHistoryPage: %v", err)
	}
	if len(page) != 3 || page[0].ID != wantOrder[0] || page[2].ID != wantOrder[2] {
		t.Fatalf("expected chronological history page, got %+v", page)
	}

	// Already chronological synthetic test turns without timestamps must remain untouched.
	chrono := []TurnSnapshot{{ID: "turn_1"}, {ID: "turn_2"}, {ID: "turn_3"}}
	normalizeTurnsChronologicalOrder(chrono)
	if chrono[0].ID != "turn_1" || chrono[2].ID != "turn_3" {
		t.Fatalf("chronological slice was unexpectedly reordered: %+v", chrono)
	}
}

func TestEnrichTurnItemsFromRolloutTailHydratesChronologicalProcessItems(t *testing.T) {
	dir := t.TempDir()
	rolloutPath := filepath.Join(dir, "rollout-2026-12-26T07-03-11-thr_tail_items.jsonl")
	lines := []string{
		`{"timestamp":"2026-12-26T07:03:11.501Z","ordinal":1,"type":"event_msg","payload":{"type":"item_completed","thread_id":"thr_tail_items","turn_id":"turn_live_1","item":{"type":"UserMessage","id":"u_1","content":[{"type":"text","text":"逐项全部修复\n"}]}}}`,
		`{"timestamp":"2026-12-26T07:03:14.509Z","ordinal":2,"type":"event_msg","payload":{"type":"item_completed","thread_id":"thr_tail_items","turn_id":"turn_live_1","item":{"type":"AgentMessage","id":"msg_1","phase":"commentary","content":[{"type":"Text","text":"我会按上轮清单逐项修复。"}]}}}`,
		`{"timestamp":"2026-12-26T07:03:41.040Z","ordinal":3,"type":"event_msg","payload":{"type":"item_completed","thread_id":"thr_tail_items","turn_id":"turn_live_1","item":{"type":"SubAgentActivity","id":"sa_1","kind":"started","model":"gpt-6.3-astra","reasoning_effort":"xhigh","agent_thread_id":"sub_1","agent_path":"/root/select545fix"}}}`,
		`{"timestamp":"2026-12-26T07:03:50.100Z","ordinal":4,"type":"event_msg","payload":{"type":"item_completed","thread_id":"thr_tail_items","turn_id":"turn_live_1","item":{"type":"CommandExecution","id":"cmd_1","command":["/bin/zsh","-lc","git status -sb"],"cwd":"file:///repo/demo","status":"completed","aggregated_output":"## main\n","exit_code":0,"duration":{"secs":1,"nanos":250000000}}}}`,
		`{"timestamp":"2026-12-26T07:05:44.515Z","ordinal":5,"type":"event_msg","payload":{"type":"item_completed","thread_id":"thr_tail_items","turn_id":"turn_live_1","item":{"type":"AgentMessage","id":"msg_2","phase":"commentary","content":[{"type":"Text","text":"已确认本地提交。"}]}}}`,
	}
	content := ""
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(rolloutPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write rollout: %v", err)
	}

	// Sparse turn returned by thread/turns/list (only userMessage).
	turns := []TurnSnapshot{
		{
			ID:     "turn_live_1",
			Status: "inProgress",
			Items: []TurnItemSnapshot{
				{ID: "u_1", Type: "userMessage", Text: "逐项全部修复\n"},
			},
		},
	}
	enrichTurnItemsFromRolloutTail("thr_tail_items", rolloutPath, turns)

	got := turns[0].Items
	wantIDs := []string{"u_1", "msg_1", "sa_1", "cmd_1", "msg_2"}
	if len(got) != len(wantIDs) {
		t.Fatalf("hydrated items len=%d, want %d: %+v", len(got), len(wantIDs), got)
	}
	for i, wid := range wantIDs {
		if got[i].ID != wid {
			t.Fatalf("items[%d].ID = %q, want %q", i, got[i].ID, wid)
		}
	}
	if got[1].Type != "agentMessage" || got[1].Phase != "commentary" || got[1].Text != "我会按上轮清单逐项修复。" {
		t.Fatalf("unexpected commentary item: %+v", got[1])
	}
	if got[2].Type != "subAgentActivity" || len(got[2].Raw) == 0 {
		t.Fatalf("unexpected subAgentActivity item: %+v", got[2])
	}
	var saRaw map[string]any
	if err := json.Unmarshal(got[2].Raw, &saRaw); err != nil || saRaw["agentThreadId"] != "sub_1" || saRaw["agentPath"] != "/root/select545fix" {
		t.Fatalf("subAgentActivity raw not normalized to camelCase: %s", string(got[2].Raw))
	}
	if got[3].Type != "commandExecution" || got[3].Cwd != "/repo/demo" || got[3].DurationMs == nil || *got[3].DurationMs != 1250 {
		t.Fatalf("unexpected commandExecution item: %+v", got[3])
	}
	if turns[0].StartedAtMs <= 0 {
		t.Fatalf("expected StartedAtMs hydrated from rollout")
	}
}

func TestMergeSnapshotIntoActiveTurnPreservesPrefixOrderAndEarliestStart(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	// Simulate mid-turn live events arriving after gateway restart (no userMessage yet, later startedAtMs).
	st.mu.Lock()
	at := &activeTurnState{
		threadID:    "thr_mid_restart",
		turnID:      "turn_mid_1",
		status:      "inProgress",
		itemsByID:   make(map[string]*activeItemState),
		startedAtMs: 1798269121717, // 15:12:01 (after restart)
	}
	cmd50 := at.ensureItem("cmd_50", "commandExecution")
	cmd50.snap.Status = "completed"
	msg51 := at.ensureItem("msg_51", "agentMessage")
	msg51.snap.Phase = "commentary"
	msg51.setAgentMessageText("直连恢复已改为每批最多 256 条。")
	cmd52 := at.ensureItem("cmd_52_live", "commandExecution")
	cmd52.snap.Status = "inProgress"

	// Now authoritative snapshot + rollout tail arrives with the true turn start & full prefix.
	cand := TurnSnapshot{
		ID:          "turn_mid_1",
		Status:      "inProgress",
		StartedAtMs: 1798268591331, // 15:03:11 (true start)
		Items: []TurnItemSnapshot{
			{ID: "u_0", Type: "userMessage", Text: "逐项全部修复"},
			{ID: "msg_1", Type: "agentMessage", Phase: "commentary", Text: "我会按上轮清单逐项修复。"},
			{ID: "cmd_50", Type: "commandExecution", Status: "completed"},
			{ID: "msg_51", Type: "agentMessage", Phase: "commentary", Text: "直连恢复已改为每批最多 256 条。"},
		},
	}
	mergeSnapshotIntoActiveTurnLocked(at, cand)
	snap := at.snapshot()
	st.mu.Unlock()

	if snap.StartedAtMs != 1798268591331 {
		t.Fatalf("StartedAtMs = %d, want earliest 1798268591331", snap.StartedAtMs)
	}
	wantIDs := []string{"u_0", "msg_1", "cmd_50", "msg_51", "cmd_52_live"}
	if len(snap.Items) != len(wantIDs) {
		t.Fatalf("snapshot items len=%d, want %d: %+v", len(snap.Items), len(wantIDs), snap.Items)
	}
	for i, wid := range wantIDs {
		if snap.Items[i].ID != wid {
			t.Fatalf("snap.Items[%d].ID = %q, want %q (full=%v)", i, snap.Items[i].ID, wid, at.itemOrder)
		}
	}

	// Also verify mergeTurnSnapshots preserves earliest StartedAtMs and does not append missing userMessage after mid-turn items.
	merged := mergeTurnSnapshots(
		TurnSnapshot{
			ID:          "turn_mid_1",
			Status:      "inProgress",
			StartedAtMs: 1798268591331,
			Items:       []TurnItemSnapshot{{ID: "cmd_50", Type: "commandExecution"}},
		},
		TurnSnapshot{
			ID:          "turn_mid_1",
			Status:      "inProgress",
			StartedAtMs: 1798269121717,
			Items:       []TurnItemSnapshot{{ID: "u_0", Type: "userMessage", Text: "逐项全部修复"}, {ID: "cmd_52_live", Type: "commandExecution"}},
		},
	)
	if merged.StartedAtMs != 1798268591331 {
		t.Fatalf("mergeTurnSnapshots StartedAtMs = %d, want earliest 1798268591331", merged.StartedAtMs)
	}
	if len(merged.Items) != 3 || merged.Items[0].ID != "u_0" || merged.Items[1].ID != "cmd_50" || merged.Items[2].ID != "cmd_52_live" {
		t.Fatalf("mergeTurnSnapshots misordered userMessage: %+v", merged.Items)
	}
}

func TestActiveThreadWithInterruptedSteeredTurnRemainsRunningAndStreamsLiveEvents(t *testing.T) {
	st := NewStateStore(StateCallbacks{})

	// 1. Thread list item with upstream status={"type":"active"} must report IsRunning=true
	// even before any activeTurns entry is populated in memory.
	listItem := ThreadDetail{
		ID:     "thr_steered_active",
		Status: json.RawMessage(`{"type":"active","activeFlags":[]}`),
	}
	st.EnrichThreadListItem(&listItem)
	if !listItem.IsRunning {
		t.Fatalf("expected active thread summary to set IsRunning=true, got false")
	}

	// 2. Detail read returns thread.status=active while last turn still carries stale status="interrupted"
	// (Codex App Server 0.180 quirk when a user steers/continues an interrupted turn with the same turn_id).
	// Even if a prior read had locked that turn as interrupted, it must re-activate cleanly.
	td := ThreadDetail{
		ID:     "thr_steered_active",
		Status: json.RawMessage(`{"type":"active","activeFlags":[]}`),
		Turns: []TurnSnapshot{
			{
				ID:            "turn_steer_1",
				Status:        "interrupted",
				StartedAtMs:   1798270187672,
				CompletedAtMs: 1798271152975,
				Items: []TurnItemSnapshot{
					{ID: "u_1", Type: "userMessage", Text: "深度 review 本项目"},
					{ID: "u_2", Type: "userMessage", Text: "继续"},
				},
			},
		},
	}
	st.MergeThreadDetail(&td)
	if !td.IsRunning || td.ActiveTurnID != "turn_steer_1" {
		t.Fatalf("expected active steered thread to hydrate running state, got isRunning=%v activeTurnId=%q", td.IsRunning, td.ActiveTurnID)
	}
	if td.Turns[0].Status != "inProgress" || td.Turns[0].CompletedAtMs != 0 {
		t.Fatalf("expected interrupted turn on active thread to flip back to inProgress/completedAtMs=0, got status=%q completed=%d", td.Turns[0].Status, td.Turns[0].CompletedAtMs)
	}

	// 3. Subsequent live item/completed events on the same turn_id must be accepted (not dropped as terminal).
	st.HandleNotification("item/completed", json.RawMessage(`{"threadId":"thr_steered_active","turnId":"turn_steer_1","item":{"id":"msg_live_after_steer","type":"agentMessage","phase":"commentary","text":"正在继续修复。"}}`))
	if got := st.ActiveTurnID("thr_steered_active"); got != "turn_steer_1" {
		t.Fatalf("ActiveTurnID = %q, want turn_steer_1", got)
	}
	td2 := ThreadDetail{
		ID:     "thr_steered_active",
		Status: json.RawMessage(`{"type":"active","activeFlags":[]}`),
		Turns: []TurnSnapshot{
			{ID: "turn_steer_1", Status: "interrupted", StartedAtMs: 1798270187672},
		},
	}
	st.MergeThreadDetail(&td2)
	foundLive := false
	for _, it := range td2.Turns[0].Items {
		if it.ID == "msg_live_after_steer" {
			foundLive = true
			break
		}
	}
	if !foundLive {
		t.Fatalf("expected live item after steered active turn to be preserved, got items=%+v", td2.Turns[0].Items)
	}

	// 4. Once a genuine turn/completed(status="completed") arrives, a stale cached active summary
	// fetched BEFORE that completion must NOT flip IsRunning back to true.
	beforeFinishMs := time.Now().UnixMilli() - 500
	st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"thr_steered_active","turn":{"id":"turn_steer_1","status":"completed"}}`))
	staleCached := ThreadDetail{
		ID:     "thr_steered_active",
		Status: json.RawMessage(`{"type":"active","activeFlags":[]}`),
	}
	st.EnrichThreadListItemWithCacheTime(&staleCached, beforeFinishMs)
	if staleCached.IsRunning {
		t.Fatalf("stale cached active summary fetched before turn/completed must NOT report IsRunning=true")
	}
}

func TestRolloutRateLimitsFallbackAndIdleActiveTurnReconcile(t *testing.T) {
	// 1. Verify rollout token_count.rate_limits fallback parses snake_case window into camelCase RateLimitsSnapshot.
	codexHome := t.TempDir()
	sessDir := filepath.Join(codexHome, "sessions", "2026", "12", "26")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	rolloutFile := filepath.Join(sessDir, "rollout-2026-12-26T16-05-00-thr_rl.jsonl")
	line := `{"timestamp":"2026-12-26T08:10:54.404Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"limit_id":"codex","plan_type":"pro","primary":{"used_percent":34.0,"window_minutes":10080,"resets_at":1798858094},"secondary":null}}}` + "\n"
	if err := os.WriteFile(rolloutFile, []byte(line), 0o600); err != nil {
		t.Fatalf("write rollout: %v", err)
	}
	snap := loadLatestRateLimitsFromRollouts(codexHome)
	if snap == nil || len(snap.RateLimits) == 0 {
		t.Fatalf("expected rollout rate limits fallback snapshot, got %+v", snap)
	}
	var parsed struct {
		LimitID  string `json:"limitId"`
		PlanType string `json:"planType"`
		Primary  struct {
			UsedPercent        float64 `json:"usedPercent"`
			WindowDurationMins int     `json:"windowDurationMins"`
			ResetsAt           int64   `json:"resetsAt"`
		} `json:"primary"`
	}
	if err := json.Unmarshal(snap.RateLimits, &parsed); err != nil {
		t.Fatalf("unmarshal normalized rateLimits: %v", err)
	}
	if parsed.PlanType != "pro" || parsed.Primary.UsedPercent != 34 || parsed.Primary.WindowDurationMins != 10080 {
		t.Fatalf("unexpected normalized rateLimits: %+v", parsed)
	}

	// 2. Verify MergeThreadDetail closing a stale open turn triggers OnThreadsDirty + threads_changed WS event,
	// and ShouldReconcileIdleActiveTurn detects idle-stale active turns cleanly.
	var dirtyCalls atomic.Int32
	st := NewStateStore(StateCallbacks{
		OnThreadsDirty: func() { dirtyCalls.Add(1) },
	})
	sub, unsub := st.Subscribe()
	defer unsub()

	st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"thr_done_silent","turn":{"id":"turn_s1","status":"inProgress"}}`))
	if st.ShouldReconcileIdleActiveTurn("thr_done_silent", time.Now().UnixMilli(), 4000) {
		t.Fatalf("brand-new active turn must not immediately trigger idle reconciliation")
	}
	if !st.ShouldReconcileIdleActiveTurn("thr_done_silent", time.Now().UnixMilli()+5000, 4000) {
		t.Fatalf("stale active turn with >4s inactivity should qualify for idle reconciliation")
	}

	dirtyCalls.Store(0)
	// Drain any earlier events from turn/started.
	for len(sub.immediateCh) > 0 {
		<-sub.immediateCh
	}

	completedDetail := ThreadDetail{
		ID:     "thr_done_silent",
		Status: json.RawMessage(`{"type":"idle"}`),
		Turns: []TurnSnapshot{
			{ID: "turn_s1", Status: "completed", CompletedAtMs: time.Now().UnixMilli()},
		},
	}
	st.MergeThreadDetail(&completedDetail)
	if completedDetail.IsRunning {
		t.Fatalf("expected completed detail to set IsRunning=false")
	}
	if dirtyCalls.Load() == 0 {
		t.Fatalf("expected MergeThreadDetail closing open turn to invoke OnThreadsDirty")
	}
	sawThreadsChanged := false
	for len(sub.immediateCh) > 0 {
		ev := <-sub.immediateCh
		if ev.Type == "threads_changed" && ev.ThreadID == "thr_done_silent" {
			sawThreadsChanged = true
		}
	}
	if !sawThreadsChanged {
		t.Fatalf("expected MergeThreadDetail closing open turn to broadcast threads_changed WS event")
	}
}

func TestRolloutOversizedCompactionBoundaryHydrationAndChronologicalSteerOrder(t *testing.T) {
	// Reproduce the real 250 MiB rollout failure where a 26+ MiB single `compacted` line pushes
	// the turn's opening UserMessage/commentary/MCP/FileChange items beyond the initial 24 MiB tail window.
	dir := t.TempDir()
	rolloutPath := filepath.Join(dir, "rollout-oversized-compaction.jsonl")
	f, err := os.Create(rolloutPath)
	if err != nil {
		t.Fatalf("create rollout: %v", err)
	}
	writeLine := func(s string) {
		if _, wErr := f.WriteString(s + "\n"); wErr != nil {
			t.Fatalf("write rollout line: %v", wErr)
		}
	}

	turnID := "01a2c57e-5a8b-7810-825c-dbf737471d2b"
	u1ID := "01a2c57e-5b38-72f2-be8b-6df84a521215"
	u2ID := "01a2c584-29d8-7370-9443-dba3168c2d4e"
	compID := "01a2c581-e64b-7f91-9814-1dd064a63c6f"

	writeLine(`{"timestamp":"2026-12-30T05:48:42.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"` + turnID + `"}}`)
	writeLine(`{"timestamp":"2026-12-30T05:48:42.243Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798609722243,"item":{"type":"UserMessage","id":"` + u1ID + `","content":[{"type":"text","text":"图1 原始需求"}]}}}`)
	writeLine(`{"timestamp":"2026-12-30T05:48:55.000Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798609735000,"item":{"type":"AgentMessage","id":"msg_open","phase":"commentary","content":[{"type":"Text","text":"我会按图里的弧线执行"}]}}}`)
	writeLine(`{"timestamp":"2026-12-30T05:49:10.000Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798609750000,"item":{"type":"McpToolCall","id":"mcp_1","server":"open-design","tool":"list_skills","status":"failed"}}}`)
	writeLine(`{"timestamp":"2026-12-30T05:52:03.000Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798609923000,"item":{"type":"FileChange","id":"fc_1","changes":{"/repo/a.vue":{"type":"update"}},"status":"completed"}}}`)
	// Write a 26 MiB compacted blob line so opening items are >26 MiB from EOF (>24 MiB initial tail window).
	bigPad := strings.Repeat("A", 26<<20)
	writeLine(`{"timestamp":"2026-12-30T05:54:59.276Z","type":"compacted","payload":{"message":"compacted","replacement_history":["` + bigPad + `"]}}`)
	writeLine(`{"timestamp":"2026-12-30T05:54:59.577Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798609954379,"item":{"type":"ContextCompaction","id":"` + compID + `"}}}`)
	writeLine(`{"timestamp":"2026-12-30T05:55:02.824Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798610102823,"item":{"type":"UserMessage","id":"` + u2ID + `","client_id":"cxs-steer-2","content":[{"type":"text","text":"要注意，太阳或月亮图层要在背景之后"}]}}}`)
	writeLine(`{"timestamp":"2026-12-30T05:55:29.546Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"` + turnID + `","started_at_ms":1798610128990,"item":{"type":"AgentMessage","id":"msg_after_steer","phase":"commentary","content":[{"type":"Text","text":"会把日月放在山丘后面"}]}}}`)
	if err := f.Close(); err != nil {
		t.Fatalf("close rollout: %v", err)
	}

	turns := []TurnSnapshot{
		{
			ID:     turnID,
			Status: "inProgress",
			Items: []TurnItemSnapshot{
				{ID: u1ID, Type: "userMessage", Text: "图1 原始需求"},
			},
		},
	}
	enrichTurnItemsFromRolloutTail("thr_oversized_compact", rolloutPath, turns)

	gotIDs := make([]string, 0, len(turns[0].Items))
	for _, it := range turns[0].Items {
		gotIDs = append(gotIDs, it.ID)
	}
	wantIDs := []string{u1ID, "msg_open", "mcp_1", "fc_1", compID, u2ID, "msg_after_steer"}
	if len(gotIDs) != len(wantIDs) {
		t.Fatalf("hydrated items len=%d got=%v want=%v", len(gotIDs), gotIDs, wantIDs)
	}
	for i := range wantIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Fatalf("hydrated item[%d]=%q want %q (full=%v)", i, gotIDs[i], wantIDs[i], gotIDs)
		}
	}

	// Defense-in-depth: even if mergeTurnSnapshots receives a truncated base starting at compID + later u2ID,
	// merging earlier u1ID must NEVER append u1ID after u2ID.
	partialBase := TurnSnapshot{
		ID:     turnID,
		Status: "inProgress",
		Items: []TurnItemSnapshot{
			{ID: compID, Type: "contextCompaction", CreatedAtMs: 1798609954379},
			{ID: u2ID, Type: "userMessage", CreatedAtMs: 1798610102823, Text: "后发插队"},
		},
	}
	sparseLive := TurnSnapshot{
		ID:     turnID,
		Status: "inProgress",
		Items: []TurnItemSnapshot{
			{ID: u1ID, Type: "userMessage", Text: "最早原始消息"},
		},
	}
	merged := mergeTurnSnapshots(partialBase, sparseLive)
	if len(merged.Items) != 3 || merged.Items[0].ID != u1ID || merged.Items[2].ID != u2ID {
		t.Fatalf("mergeTurnSnapshots inverted earlier userMessage behind mid-turn steer: %+v", merged.Items)
	}
}

func TestRecordAcceptedSteerBroadcastsAndAutoReconciles(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	sub, unsub := st.Subscribe()
	defer unsub()

	st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"thr_ps","turn":{"id":"turn_ps_1","status":"inProgress"}}`))
	for len(sub.immediateCh) > 0 {
		<-sub.immediateCh
	}

	// 1. Accepted steer immediately populates PendingSteers and broadcasts turn_updated
	st.RecordAcceptedSteer("thr_ps", "turn_ps_1", "cxs-steer-99", []TurnInputItem{
		{Type: "text", Text: "图层放在背景后面"},
		{Type: "localImage", Path: "/tmp/sky.png"},
	})
	select {
	case ev := <-sub.immediateCh:
		if ev.Type != "turn_updated" || ev.Turn == nil || len(ev.Turn.PendingSteers) != 1 {
			t.Fatalf("expected turn_updated with 1 pendingSteer, got %+v", ev)
		}
		ps := ev.Turn.PendingSteers[0]
		if ps.ClientSubmissionID != "cxs-steer-99" || ps.Text != "图层放在背景后面" || len(ps.Images) != 1 || ps.Images[0] != "/tmp/sky.png" {
			t.Fatalf("unexpected pendingSteer payload: %+v", ps)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for pendingSteer turn_updated broadcast")
	}

	// 2. Real item/completed with matching client_id auto-clears PendingSteers
	st.HandleNotification("item/completed", json.RawMessage(`{"threadId":"thr_ps","turnId":"turn_ps_1","item":{"id":"01a2c584-29d8-7370-9443-dba3168c2d4e","type":"userMessage","client_id":"cxs-steer-99","text":"图层放在背景后面","images":["/tmp/sky.png"]}}`))
	td := ThreadDetail{ID: "thr_ps", Turns: []TurnSnapshot{{ID: "turn_ps_1", Status: "inProgress"}}}
	st.MergeThreadDetail(&td)
	if len(td.Turns[0].PendingSteers) != 0 {
		t.Fatalf("expected PendingSteers to clear after matching real userMessage arrived, got %+v", td.Turns[0].PendingSteers)
	}
	if len(td.Turns[0].Items) != 1 || td.Turns[0].Items[0].ClientSubmissionID != "cxs-steer-99" {
		t.Fatalf("expected real userMessage in Items, got %+v", td.Turns[0].Items)
	}
}
