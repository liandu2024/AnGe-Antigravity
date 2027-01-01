package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTurnItemSnapshot_NativeOutputFieldsUnmarshal(t *testing.T) {
	// 1) Reasoning item with object-array summary + encrypted_content
	rawReasoning := `{
		"id": "rs_1",
		"type": "reasoning",
		"summary": [
			{"type": "summary_text", "text": "**Check config**"},
			{"type": "summary_text", "text": "Verify routes"}
		],
		"encrypted_content": "gAAAAABnSecretCiphertextPayloadDoNotForward"
	}`
	var rs TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawReasoning), &rs); err != nil {
		t.Fatalf("unmarshal object-array summary reasoning failed: %v", err)
	}
	if len(rs.Summary) != 2 || rs.Summary[0] != "**Check config**" || rs.Summary[1] != "Verify routes" {
		t.Fatalf("unexpected Summary from object array: %#v", rs.Summary)
	}
	if !rs.HasEncryptedContent {
		t.Fatalf("expected HasEncryptedContent=true when encrypted_content is non-empty")
	}
	marshaledRS, err := json.Marshal(rs)
	if err != nil {
		t.Fatalf("marshal rs: %v", err)
	}
	if strings.Contains(string(marshaledRS), "gAAAAABnSecretCiphertextPayloadDoNotForward") {
		t.Fatalf("encrypted_content ciphertext must NOT be forwarded in serialized TurnItemSnapshot: %s", string(marshaledRS))
	}

	// 2) CommandExecution item with parsed_cmd + {secs, nanos} duration
	rawCmd := `{
		"id": "cmd_1",
		"type": "commandExecution",
		"command": "/bin/zsh -lc 'rg -n router cmd/gateway'",
		"cwd": "/Users/dev/Code/AnGe-Gravity",
		"status": "completed",
		"exitCode": 0,
		"duration": {"secs": 2, "nanos": 350000000},
		"parsed_cmd": [
			{"type": "search", "cmd": "rg -n router cmd/gateway", "query": "router", "path": "cmd/gateway"}
		]
	}`
	var cmdIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawCmd), &cmdIt); err != nil {
		t.Fatalf("unmarshal commandExecution failed: %v", err)
	}
	if cmdIt.DurationMs == nil || *cmdIt.DurationMs != 2350 {
		t.Fatalf("expected DurationMs=2350 from {secs:2,nanos:350000000}, got %v", cmdIt.DurationMs)
	}
	if len(cmdIt.CommandActions) != 1 || cmdIt.CommandActions[0].Type != "search" || cmdIt.CommandActions[0].Query != "router" || cmdIt.CommandActions[0].Command != "rg -n router cmd/gateway" {
		t.Fatalf("unexpected CommandActions from parsed_cmd: %#v", cmdIt.CommandActions)
	}

	// 3) AgentMessage with phase
	rawAgent := `{"id":"msg_1","type":"agentMessage","phase":"commentary","text":"Checking files first."}`
	var agIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawAgent), &agIt); err != nil {
		t.Fatalf("unmarshal agentMessage failed: %v", err)
	}
	if agIt.Phase != "commentary" {
		t.Fatalf("expected Phase=commentary, got %q", agIt.Phase)
	}

	// 4) Plan item with structured steps + explanation and empty text
	rawPlan := `{
		"id": "plan_1",
		"type": "plan",
		"explanation": "Execute in two steps",
		"steps": [
			{"step": "Update types.go", "status": "completed"},
			{"step": "Verify tests", "status": "inProgress"}
		]
	}`
	var planIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawPlan), &planIt); err != nil {
		t.Fatalf("unmarshal plan failed: %v", err)
	}
	if !strings.Contains(planIt.Text, "Update types.go") || !strings.Contains(planIt.Text, "Verify tests") {
		t.Fatalf("expected fallback readable text extracted from plan steps, got %q", planIt.Text)
	}
	if len(planIt.Raw) == 0 || string(planIt.Raw) == "{}" {
		t.Fatalf("expected structured plan Raw preserved (<=64KiB), got %s", string(planIt.Raw))
	}
}

func TestState_PlanDeltaSummaryPartAddedAndFieldPreservation(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	epoch := st.AdvanceConnEpoch()

	st.HandleNotificationForEpoch(epoch, "turn/started", json.RawMessage(`{
		"threadId": "thr_native",
		"turn": {"id": "turn_1", "status": "inProgress", "items": []}
	}`))

	// 1) item/started for reasoning with encryptedContent, followed by summaryPartAdded + summaryTextDelta
	st.HandleNotificationForEpoch(epoch, "item/started", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"item": {"id": "rs_live", "type": "reasoning", "summary": [], "encryptedContent": "cipher_blob"}
	}`))
	st.HandleNotificationForEpoch(epoch, "item/reasoning/summaryPartAdded", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"itemId": "rs_live",
		"summaryIndex": 1
	}`))
	st.HandleNotificationForEpoch(epoch, "item/reasoning/summaryTextDelta", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"itemId": "rs_live",
		"summaryIndex": 0,
		"delta": "**Step 1**"
	}`))
	st.HandleNotificationForEpoch(epoch, "item/reasoning/summaryTextDelta", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"itemId": "rs_live",
		"summaryIndex": 1,
		"delta": "Inspect handlers"
	}`))

	// 2) item/plan/delta streaming
	st.HandleNotificationForEpoch(epoch, "item/plan/delta", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"itemId": "pl_live",
		"delta": "1. Parse summary\n"
	}`))
	st.HandleNotificationForEpoch(epoch, "item/plan/delta", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"itemId": "pl_live",
		"delta": "2. Group commands"
	}`))

	// 3) commandExecution started with commandActions, then completed with durationMs
	st.HandleNotificationForEpoch(epoch, "item/started", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"item": {
			"id": "cmd_live",
			"type": "commandExecution",
			"command": "/bin/zsh -lc 'cat internal/codex/types.go'",
			"status": "inProgress",
			"commandActions": [{"type": "read", "command": "cat internal/codex/types.go", "name": "types.go", "path": "internal/codex/types.go"}]
		}
	}`))
	st.HandleNotificationForEpoch(epoch, "item/completed", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"item": {
			"id": "cmd_live",
			"type": "commandExecution",
			"status": "completed",
			"exitCode": 0,
			"durationMs": 1420
		}
	}`))

	// 4) agentMessage commentary
	st.HandleNotificationForEpoch(epoch, "item/completed", json.RawMessage(`{
		"threadId": "thr_native",
		"turnId": "turn_1",
		"item": {"id": "ag_1", "type": "agentMessage", "phase": "commentary", "text": "Reading types.go now."}
	}`))

	td := ThreadDetail{ID: "thr_native"}
	st.MergeThreadDetail(&td)
	boundThreadDetailForDelivery(&td)

	if len(td.Turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(td.Turns))
	}
	byID := map[string]TurnItemSnapshot{}
	for _, it := range td.Turns[0].Items {
		byID[it.ID] = it
	}

	rs := byID["rs_live"]
	if !rs.HasEncryptedContent || len(rs.Summary) < 2 || rs.Summary[0] != "**Step 1**" || rs.Summary[1] != "Inspect handlers" {
		t.Fatalf("reasoning state lost summary or HasEncryptedContent: %#v", rs)
	}
	pl := byID["pl_live"]
	if pl.Type != "plan" || pl.Text != "1. Parse summary\n2. Group commands" {
		t.Fatalf("item/plan/delta not accumulated: %#v", pl)
	}
	cmd := byID["cmd_live"]
	if len(cmd.CommandActions) != 1 || cmd.CommandActions[0].Name != "types.go" || cmd.DurationMs == nil || *cmd.DurationMs != 1420 {
		t.Fatalf("commandExecution lost CommandActions or DurationMs after completion/bounding: %#v", cmd)
	}
	ag := byID["ag_1"]
	if ag.Phase != "commentary" {
		t.Fatalf("agentMessage lost Phase after delivery bounding: %#v", ag)
	}
}

func TestTurnItemSnapshot_OversizedRawPreservesKeyMetadata(t *testing.T) {
	// 1) imageGeneration with >100KiB base64 result must strip huge base64 while preserving savedPath & revisedPrompt
	hugeBase64 := strings.Repeat("A", 120*1024)
	rawImgGen := `{
		"id": "ig_big",
		"type": "imageGeneration",
		"status": "completed",
		"savedPath": "/Users/dev/.codex/generated_images/cover_01.png",
		"revisedPrompt": "YouTube thumbnail dark navy flagship",
		"generationId": "gen_123",
		"result": "` + hugeBase64 + `"
	}`
	var ig TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawImgGen), &ig); err != nil {
		t.Fatalf("unmarshal oversized imageGeneration failed: %v", err)
	}
	if len(ig.Raw) == 0 || len(ig.Raw) > 64*1024 {
		t.Fatalf("expected compacted imageGeneration Raw in (0, 64KiB], got %d bytes", len(ig.Raw))
	}
	var igMap map[string]any
	if err := json.Unmarshal(ig.Raw, &igMap); err != nil {
		t.Fatalf("compacted imageGeneration Raw is not valid JSON: %v", err)
	}
	if igMap["savedPath"] != "/Users/dev/.codex/generated_images/cover_01.png" {
		t.Fatalf("savedPath lost after compaction: %#v", igMap)
	}
	if igMap["revisedPrompt"] != "YouTube thumbnail dark navy flagship" {
		t.Fatalf("revisedPrompt lost after compaction: %#v", igMap)
	}
	if _, hasHuge := igMap["result"]; hasHuge {
		t.Fatalf("oversized base64 result must be stripped from compacted imageGeneration Raw")
	}

	// 2) mcpToolCall with >100KiB result must preserve server, tool, status
	rawMCP := `{
		"id": "mcp_big",
		"type": "mcpToolCall",
		"server": "github",
		"tool": "list_pull_requests",
		"status": "completed",
		"arguments": {"repo": "AnGe-Gravity"},
		"result": "` + hugeBase64 + `"
	}`
	var mcpIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawMCP), &mcpIt); err != nil {
		t.Fatalf("unmarshal oversized mcpToolCall failed: %v", err)
	}
	var mcpMap map[string]any
	if err := json.Unmarshal(mcpIt.Raw, &mcpMap); err != nil {
		t.Fatalf("compacted mcpToolCall Raw invalid: %v", err)
	}
	if mcpMap["server"] != "github" || mcpMap["tool"] != "list_pull_requests" {
		t.Fatalf("mcpToolCall lost server/tool metadata: %#v", mcpMap)
	}

	// 3) webSearch with >100KiB blob must preserve query and compacted results
	rawWS := `{
		"id": "ws_big",
		"type": "webSearch",
		"query": "cloudflare workers kv limits",
		"status": "completed",
		"results": [
			{"title": "Workers KV Limits", "url": "https://developers.cloudflare.com/kv/platform/limits/", "domain": "developers.cloudflare.com", "snippet": "` + hugeBase64 + `"}
		]
	}`
	var wsIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawWS), &wsIt); err != nil {
		t.Fatalf("unmarshal oversized webSearch failed: %v", err)
	}
	var wsMap map[string]any
	if err := json.Unmarshal(wsIt.Raw, &wsMap); err != nil {
		t.Fatalf("compacted webSearch Raw invalid: %v", err)
	}
	if wsMap["query"] != "cloudflare workers kv limits" {
		t.Fatalf("webSearch lost query: %#v", wsMap)
	}
	resList, ok := wsMap["results"].([]any)
	if !ok || len(resList) != 1 {
		t.Fatalf("webSearch lost compacted results: %#v", wsMap)
	}
	firstRes, _ := resList[0].(map[string]any)
	if firstRes["url"] != "https://developers.cloudflare.com/kv/platform/limits/" || firstRes["title"] != "Workers KV Limits" {
		t.Fatalf("webSearch compacted result missing title/url: %#v", firstRes)
	}
}

func TestUserMessagePreservesMentionsAndSkillsAcrossDecodeAndRollout(t *testing.T) {
	// 1) TurnItemSnapshot.UnmarshalJSON preserves plugin mention & skill items from userMessage.content
	rawLive := `{
		"id": "u_mention_1",
		"type": "userMessage",
		"content": [
			{"type": "text", "text": "你全面review下 客户端"},
			{"type": "mention", "name": "egm", "path": "plugin://egm@egm"},
			{"type": "skill", "name": "slides", "path": "/Users/demo/.codex/skills/slides/SKILL.md"},
			{"type": "mention", "name": "egm", "path": "plugin://egm@egm"}
		]
	}`
	var liveIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawLive), &liveIt); err != nil {
		t.Fatalf("unmarshal live userMessage failed: %v", err)
	}
	if liveIt.Text != "你全面review下 客户端" {
		t.Fatalf("unexpected text: %q", liveIt.Text)
	}
	if len(liveIt.Mentions) != 2 {
		t.Fatalf("expected 2 deduplicated mentions, got %+v", liveIt.Mentions)
	}
	if liveIt.Mentions[0].Type != "mention" || liveIt.Mentions[0].Name != "egm" || liveIt.Mentions[0].Path != "plugin://egm@egm" {
		t.Fatalf("unexpected first mention: %+v", liveIt.Mentions[0])
	}
	if liveIt.Mentions[1].Type != "skill" || liveIt.Mentions[1].Name != "slides" {
		t.Fatalf("unexpected second mention: %+v", liveIt.Mentions[1])
	}

	// 2) parseRolloutCompletedItem preserves plugin mention from real Codex rollout JSONL UserMessage
	rawRollout := json.RawMessage(`{
		"type": "UserMessage",
		"id": "01a2b501-bce1-7df2-82d5-e2387ee07f31",
		"content": [
			{"type": "text", "text": "你全面review下 客户端", "text_elements": []},
			{"type": "mention", "name": "egm", "path": "plugin://egm@egm"}
		]
	}`)
	rolloutIt, ok := parseRolloutCompletedItem(rawRollout)
	if !ok {
		t.Fatalf("parseRolloutCompletedItem returned ok=false")
	}
	if rolloutIt.Text != "你全面review下 客户端" || len(rolloutIt.Mentions) != 1 || rolloutIt.Mentions[0].Path != "plugin://egm@egm" {
		t.Fatalf("rollout userMessage lost plugin mention: %+v", rolloutIt)
	}

	// 3) mergeTurnSnapshots carries mentions from live snapshot when base snapshot lacked them
	base := TurnSnapshot{
		ID:     "turn_1",
		Status: "completed",
		Items:  []TurnItemSnapshot{{ID: "u_mention_1", Type: "userMessage", Text: "你全面review下 客户端"}},
	}
	live := TurnSnapshot{
		ID:     "turn_1",
		Status: "completed",
		Items:  []TurnItemSnapshot{liveIt},
	}
	merged := mergeTurnSnapshots(base, live)
	if len(merged.Items) != 1 || len(merged.Items[0].Mentions) != 2 {
		t.Fatalf("mergeTurnSnapshots lost userMessage mentions: %+v", merged.Items)
	}
}

func TestStartTurnForwardsClientUserMessageIDAndRetriesThreadClosing(t *testing.T) {
	var resumeAttempts atomic.Int32
	var gotTurnParams map[string]any

	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/resume":
			n := resumeAttempts.Add(1)
			if n == 1 {
				return `"error":{"code":-32600,"message":"thread thr_retry is closing; retry thread/resume after the thread is closed"}`
			}
			return `"result":{"thread":{"id":"thr_retry","status":{"type":"idle"}}}`
		case "turn/start":
			_ = json.Unmarshal(e.Params, &gotTurnParams)
			return `"result":{"turn":{"id":"turn_ok_1","status":"inProgress","items":[{"id":"u_1","type":"userMessage","client_id":"subm_123","content":[{"type":"text","text":"hello"}]}]}}`
		}
		return `"result":{}`
	})

	turn, err := s.StartTurn(context.Background(), StartTurnParams{
		ThreadID:           "thr_retry",
		Prompt:             "hello",
		ClientSubmissionID: "subm_123",
	}, false)
	if err != nil {
		t.Fatalf("StartTurn failed after transient thread closing error: %v", err)
	}
	if turn == nil || turn.ID != "turn_ok_1" {
		t.Fatalf("unexpected turn result: %+v", turn)
	}
	if resumeAttempts.Load() != 2 {
		t.Fatalf("expected 2 thread/resume attempts (1 transient closing + 1 retry), got %d", resumeAttempts.Load())
	}
	if gotTurnParams["clientUserMessageId"] != "subm_123" {
		t.Fatalf("StartTurn must forward clientUserMessageId for Codex v2 protocol, got %+v", gotTurnParams)
	}
	if len(turn.Items) != 1 || turn.Items[0].ClientSubmissionID != "subm_123" {
		t.Fatalf("TurnItemSnapshot.UnmarshalJSON must map client_id -> ClientSubmissionID, got %+v", turn.Items)
	}
}

func TestState_MergeThreadDetailBroadcastsTurnUpdatedOnMissedCompletion(t *testing.T) {
	var doneAlerts atomic.Int32
	st := NewStateStore(StateCallbacks{
		OnAlert: func(kind, threadID, title, summary string, stepCount int, isHighRisk bool) {
			if kind == "done" && threadID == "thr_reconcile" {
				doneAlerts.Add(1)
			}
		},
	})
	epoch := st.AdvanceConnEpoch()
	st.HandleNotificationForEpoch(epoch, "turn/started", json.RawMessage(`{
		"threadId": "thr_reconcile",
		"turn": {"id": "turn_miss_1", "status": "inProgress", "items": []}
	}`))
	st.HandleNotificationForEpoch(epoch, "item/completed", json.RawMessage(`{
		"threadId": "thr_reconcile",
		"turnId": "turn_miss_1",
		"item": {"id": "am_final", "type": "agentMessage", "phase": "final_answer", "text": "审查完成。"}
	}`))

	sub, unsub := st.Subscribe()
	defer unsub()

	// Upstream missed turn/completed; ReadThread returns completed turn + idle thread status.
	td := &ThreadDetail{
		ID:     "thr_reconcile",
		Name:   "全面审查项目",
		Status: json.RawMessage(`{"type":"idle"}`),
		Turns: []TurnSnapshot{
			{
				ID:     "turn_miss_1",
				Status: "completed",
				Items: []TurnItemSnapshot{
					{ID: "am_final", Type: "agentMessage", Phase: "final_answer", Text: "审查完成。"},
				},
			},
		},
	}
	st.MergeThreadDetail(td)

	if st.ActiveTurnID("thr_reconcile") != "" {
		t.Fatalf("expected active turn cleared after MergeThreadDetail, still got %q", st.ActiveTurnID("thr_reconcile"))
	}
	events := sub.Drain()
	var gotTurnCompleted, gotThreadsChanged bool
	for _, ev := range events {
		if ev.Type == "turn_updated" && ev.Turn != nil && ev.Turn.ID == "turn_miss_1" && ev.Turn.Status == "completed" {
			gotTurnCompleted = true
		}
		if ev.Type == "threads_changed" && ev.ThreadID == "thr_reconcile" {
			gotThreadsChanged = true
		}
	}
	if !gotTurnCompleted {
		t.Fatalf("MergeThreadDetail closing a missed completion MUST broadcast turn_updated(completed); got events=%+v", events)
	}
	if !gotThreadsChanged {
		t.Fatalf("MergeThreadDetail closing a missed completion must also broadcast threads_changed; got events=%+v", events)
	}
	st.FlushAlerts(context.Background())
	if doneAlerts.Load() != 1 {
		t.Fatalf("expected exactly 1 done alert for reconciled turn, got %d", doneAlerts.Load())
	}

	// Oversized 260-item turn must stay strictly below maxSubscriberQueueBytes after boundTurnForWSBroadcast.
	bigItems := make([]TurnItemSnapshot, 0, 260)
	bigOut := strings.Repeat("X", 20000)
	for i := 0; i < 258; i++ {
		bigItems = append(bigItems, TurnItemSnapshot{
			ID:               fmt.Sprintf("cmd_%d", i),
			Type:             "commandExecution",
			Command:          "go test ./...",
			Status:           "completed",
			AggregatedOutput: bigOut,
		})
	}
	bigItems = append(bigItems, TurnItemSnapshot{
		ID:    "am_big_final",
		Type:  "agentMessage",
		Phase: "final_answer",
		Text:  "全部完成",
	})
	bounded := boundTurnForWSBroadcast(TurnSnapshot{ID: "turn_big", Status: "completed", Items: bigItems})
	evRaw, err := json.Marshal(WSEvent{Type: "turn_updated", ThreadID: "thr_reconcile", TurnID: "turn_big", Turn: &bounded})
	if err != nil {
		t.Fatalf("marshal bounded turn_updated: %v", err)
	}
	if len(evRaw) > maxSubscriberQueueBytes {
		t.Fatalf("bounded turn_updated exceeded maxSubscriberQueueBytes: %d > %d", len(evRaw), maxSubscriberQueueBytes)
	}
}

func TestService_ThreadStatusIdleReconcilesMissedTurnCompleted(t *testing.T) {
	var readCount atomic.Int32
	s := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method == "thread/read" {
			readCount.Add(1)
			return `"result":{"thread":{"id":"thr_idle_rec","name":"全面审查项目","status":{"type":"idle"},"turns":[{"id":"turn_stuck_1","status":"completed","items":[{"id":"a1","type":"agentMessage","phase":"final_answer","text":"审查完毕"}]}]}}`
		}
		return `"result":{}`
	})
	s.idleReconcileMu.Lock()
	s.idleReconcileDelay = 15 * time.Millisecond
	s.idleReconcileMu.Unlock()

	epoch := s.state.CurrentConnEpoch()
	s.state.HandleNotificationForEpoch(epoch, "turn/started", json.RawMessage(`{
		"threadId": "thr_idle_rec",
		"turn": {"id": "turn_stuck_1", "status": "inProgress", "items": []}
	}`))
	if s.state.ActiveTurnID("thr_idle_rec") != "turn_stuck_1" {
		t.Fatalf("expected turn_stuck_1 active")
	}

	sub, unsub := s.state.Subscribe()
	defer unsub()

	// Schedule reconciliation as triggered by thread/status/changed(idle) without turn/completed.
	s.scheduleIdleTurnReconcile(epoch, "thr_idle_rec", "turn_stuck_1", 15*time.Millisecond)

	deadline := time.Now().Add(2 * time.Second)
	gotCompleted := false
	for time.Now().Before(deadline) {
		for _, ev := range sub.Drain() {
			if ev.Type == "turn_updated" && ev.Turn != nil && ev.Turn.ID == "turn_stuck_1" && ev.Turn.Status == "completed" {
				gotCompleted = true
			}
		}
		if gotCompleted && s.state.ActiveTurnID("thr_idle_rec") == "" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !gotCompleted || s.state.ActiveTurnID("thr_idle_rec") != "" || readCount.Load() == 0 {
		t.Fatalf("expected idle reconcile to fetch thread/read and broadcast turn_updated(completed); gotCompleted=%v activeTurn=%q reads=%d",
			gotCompleted, s.state.ActiveTurnID("thr_idle_rec"), readCount.Load())
	}
}

func TestAgentMessagePreservesAsyncDeliveryAndQuestionsAcrossDecodeRolloutAndMerge(t *testing.T) {
	rawLive := `{
		"id": "call_6d5dc06a6674460991c7b767a5cacc2a",
		"type": "agentMessage",
		"phase": "final_answer",
		"delivery": "async",
		"text": "代码审查技能要求确认对比起点。",
		"questions": [
			{
				"title": "代码审查技能要求确认对比起点。",
				"options": ["以 v3.06 为起点", "从上次全面审查 v2.98 开始"]
			}
		]
	}`
	var liveIt TurnItemSnapshot
	if err := json.Unmarshal([]byte(rawLive), &liveIt); err != nil {
		t.Fatalf("unmarshal async agentMessage failed: %v", err)
	}
	if liveIt.Delivery != "async" || len(liveIt.Questions) != 1 || len(liveIt.Questions[0].Options) != 2 {
		t.Fatalf("live async agentMessage lost delivery/questions: %+v", liveIt)
	}

	rawRollout := json.RawMessage(`{
		"type": "AgentMessage",
		"id": "call_6d5dc06a6674460991c7b767a5cacc2a",
		"content": [{"type": "Text", "text": "代码审查技能要求确认对比起点。\n- 以 v3.06 为起点\n- 从上次全面审查 v2.98 开始"}],
		"phase": "final_answer",
		"delivery": "async",
		"questions": [{"title": "代码审查技能要求确认对比起点。", "options": ["以 v3.06 为起点", "从上次全面审查 v2.98 开始"]}]
	}`)
	rolloutIt, ok := parseRolloutCompletedItem(rawRollout)
	if !ok {
		t.Fatalf("parseRolloutCompletedItem returned ok=false")
	}
	if rolloutIt.Delivery != "async" || len(rolloutIt.Questions) != 1 || rolloutIt.Questions[0].Options[1] != "从上次全面审查 v2.98 开始" {
		t.Fatalf("rollout async agentMessage lost delivery/questions: %+v", rolloutIt)
	}

	base := TurnSnapshot{
		ID:     "turn_q",
		Status: "completed",
		Items:  []TurnItemSnapshot{{ID: liveIt.ID, Type: "agentMessage", Phase: "final_answer", Text: liveIt.Text}},
	}
	live := TurnSnapshot{
		ID:     "turn_q",
		Status: "completed",
		Items:  []TurnItemSnapshot{liveIt},
	}
	merged := mergeTurnSnapshots(base, live)
	if len(merged.Items) != 1 || merged.Items[0].Delivery != "async" || len(merged.Items[0].Questions) != 1 {
		t.Fatalf("mergeTurnSnapshots lost async delivery/questions: %+v", merged.Items)
	}
}
