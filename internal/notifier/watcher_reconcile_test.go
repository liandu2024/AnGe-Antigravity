package notifier

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestWatcherReconcilesActivityAndTerminalTransitions(t *testing.T) {
	const (
		running = "CASCADE_RUN_STATUS_RUNNING"
		idle    = "CASCADE_RUN_STATUS_IDLE"
	)
	type sample struct {
		summary, detail string
		steps           int
		archived        bool
	}
	for _, tc := range []struct {
		name        string
		states      []sample
		wantBusy    bool
		completions int
	}{
		{"empty baseline", []sample{{}}, false, 0},
		{"archived at startup", []sample{{running, running, 2, true}}, false, 0},
		{"archived while active", []sample{{running, running, 2, false}, {running, running, 2, true}}, false, 0},
		{"busy", []sample{{"CASCADE_RUN_STATUS_BUSY", running, 2, false}}, true, 0},
		{"canceling", []sample{{running, running, 2, false}, {"CASCADE_RUN_STATUS_CANCELING", running, 2, false}}, true, 0},
		{"unknown detail", []sample{{running, running, 2, false}, {running, "CASCADE_RUN_STATUS_UNSPECIFIED", 2, false}}, true, 0},
		{"late detail catches up", []sample{{running, running, 2, false}, {idle, running, 2, false}, {idle, idle, 2, false}}, false, 1},
		{"fast turn", []sample{{idle, idle, 1, false}, {running, idle, 2, false}, {running, idle, 2, false}}, false, 1},
		{"no duplicate historical alert", []sample{{idle, idle, 2, false}, {running, idle, 2, false}}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			cid := "watcher-" + strings.ReplaceAll(tc.name, " ", "-")
			var index atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				s := tc.states[index.Load()]
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
					rows := map[string]any{}
					if s.summary != "" {
						rows[cid] = map[string]any{"status": s.summary, "stepCount": s.steps, "annotations": map[string]bool{"archived": s.archived}}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"trajectorySummaries": rows})
				case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
					_ = json.NewEncoder(w).Encode(map[string]any{"status": s.detail, "trajectory": map[string]any{
						"trajectoryId": cid, "cascadeId": cid,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]string{"response": "finished"}},
						},
					}})
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			p := proxy.NewProxy(inspector.NewInspector(time.Hour))
			p.SetTestUpstream(server.Listener.Addr().(*net.TCPAddr).Port, "test")
			sender := &captureSender{}
			w := NewWatcher(p, NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender))
			var active bool
			w.SetOnActivityChange(func(b bool) { active = b })
			for i := range tc.states {
				index.Store(int32(i))
				proxy.ClearTrajectoryCache(cid)
				w.scanOnce()
			}
			if _, idle := w.IdleSince(); idle == tc.wantBusy || active != tc.wantBusy {
				t.Errorf("idle=%v, activity=%v, want busy=%v", idle, active, tc.wantBusy)
			}
			if len(sender.sent) != tc.completions {
				t.Errorf("sent=%d want=%d", len(sender.sent), tc.completions)
			}
		})
	}
}
