package codex

import (
	"encoding/json"
	"strings"
	"testing"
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
