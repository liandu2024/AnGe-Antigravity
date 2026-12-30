package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Local replay of a long, still growing session. Exercise the normal
// ReadThread path with a local RPC pipe and the same JSONL on every run.
func TestReadThreadGrowingRolloutReplay(t *testing.T) {
	sizeMiB, iterations := 9, 2
	if os.Getenv("AGY_RUN_ROLLOUT_REPLAY") == "1" {
		sizeMiB, iterations = 128, 5
	}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	sessions := filepath.Join(home, "sessions", "2026", "12", "30")
	if err := os.MkdirAll(sessions, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sessions, "rollout-thread1.jsonl")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	row := `{"type":"response_item","payload":{"type":"message","content":"` + strings.Repeat("x", 8192) + `"}}` + "\n"
	chunk := strings.Repeat(row, 128)
	for i := 0; i < sizeMiB; i++ {
		if _, err := f.WriteString(chunk); err != nil {
			t.Fatal(err)
		}
	}
	var turns []string
	for i := 0; i < 20; i++ {
		if _, err := fmt.Fprintf(f, `{"timestamp":"2026-12-30T07:00:%02dZ","type":"event_msg","payload":{"type":"task_started","turn_id":"turn%d"}}
{"timestamp":"2026-12-30T07:00:%02dZ","type":"event_msg","payload":{"type":"item_completed","turn_id":"turn%d","item":{"type":"userMessage","id":"user%d","content":[{"type":"text","text":"test"}]}}}
{"timestamp":"2026-12-30T07:00:%02dZ","type":"event_msg","payload":{"type":"item_completed","turn_id":"turn%d","item":{"type":"agentMessage","id":"reply%d","text":"reply"}}}
{"timestamp":"2026-12-30T07:00:%02dZ","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn%d"}}
`, i, i, i, i, i, i, i, i, i, i); err != nil {
			t.Fatal(err)
		}
		turns = append(turns, fmt.Sprintf(`{"id":"turn%d","status":"completed","items":[{"id":"user%d","type":"userMessage","text":"test"}]}`, i, i))
	}
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/read":
			return `"result":{"thread":{"id":"thread1","status":"idle"}}`
		case "thread/turns/list":
			return `"result":{"data":[` + strings.Join(turns, ",") + `]}`
		}
		return `"result":{}`
	})
	for i := 0; i < iterations; i++ {
		if _, err := f.WriteString(row); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		td, err := s.ReadThread(t.Context(), "thread1")
		elapsed := time.Since(start)
		if err != nil || td == nil || len(td.Turns) != 20 || td.Turns[0].StartedAtMs == 0 || len(td.Turns[19].Items) != 2 {
			t.Fatalf("read %d: %+v %v", i, td, err)
		}
		t.Logf("read %d: %v", i, elapsed)
	}
}
