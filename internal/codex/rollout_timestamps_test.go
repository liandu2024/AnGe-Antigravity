package codex

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnrichTurnsTimestampsFromRollout(t *testing.T) {
	tmp := t.TempDir()
	rolloutPath := filepath.Join(tmp, "rollout-2026-12-25T19-57-00-thr_rollout_1.jsonl")
	content := "" +
		`{"timestamp":"2026-12-25T11:57:01.100Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn_1"}}` + "\n" +
		`{"timestamp":"2026-12-25T11:57:40.500Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn_1"}}` + "\n" +
		`{"timestamp":"2026-12-25T12:15:10.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn_2"}}` + "\n" +
		`{"timestamp":"2026-12-25T12:16:05.250Z","type":"response_item","payload":{"type":"agent_message"}}` + "\n" +
		`{"timestamp":"2026-12-25T12:16:20.750Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn_2"}}` + "\n"
	if err := os.WriteFile(rolloutPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write rollout: %v", err)
	}

	td := &ThreadDetail{
		ID:   "thr_rollout_1",
		Path: rolloutPath,
		Turns: []TurnSnapshot{
			{ID: "turn_1", Status: "completed"},
			{ID: "turn_2", Status: "completed"},
		},
	}
	enrichTurnsTimestampsFromRollout(td)

	mustMs := func(raw string) int64 {
		ts, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t.Fatalf("parse %s: %v", raw, err)
		}
		return ts.UnixMilli()
	}

	if td.Turns[0].StartedAtMs != mustMs("2026-12-25T11:57:01.100Z") {
		t.Fatalf("turn_1 startedAtMs=%d want=%d", td.Turns[0].StartedAtMs, mustMs("2026-12-25T11:57:01.100Z"))
	}
	if td.Turns[0].CompletedAtMs != mustMs("2026-12-25T11:57:40.500Z") {
		t.Fatalf("turn_1 completedAtMs=%d want=%d", td.Turns[0].CompletedAtMs, mustMs("2026-12-25T11:57:40.500Z"))
	}
	if td.Turns[1].StartedAtMs != mustMs("2026-12-25T12:15:10.000Z") {
		t.Fatalf("turn_2 startedAtMs=%d want=%d", td.Turns[1].StartedAtMs, mustMs("2026-12-25T12:15:10.000Z"))
	}
	if td.Turns[1].CompletedAtMs != mustMs("2026-12-25T12:16:20.750Z") {
		t.Fatalf("turn_2 completedAtMs=%d want=%d", td.Turns[1].CompletedAtMs, mustMs("2026-12-25T12:16:20.750Z"))
	}
}
