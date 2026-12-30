package notifier

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestWatcherReconcilesStaleRunningSummaryWhenTrajectoryDetailsAlreadyIdle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	const cid = "cid-stale-summary-idle-details"
	var (
		mu            sync.Mutex
		detailsStatus = "CASCADE_RUN_STATUS_RUNNING"
		detailsSteps  = []map[string]any{
			{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
			{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_GENERATING", "plannerResponse": map[string]any{"response": "处理中"}},
		}
		summarySteps = 2
	)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			mu.Lock()
			sc := summarySteps
			mu.Unlock()
			// Upstream summary remains STUCK on RUNNING + notFullyIdle=true even after details finish.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":      "添加运行时长显示",
						"status":       "CASCADE_RUN_STATUS_RUNNING",
						"notFullyIdle": true,
						"stepCount":    sc,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			mu.Lock()
			st := detailsStatus
			steps := detailsSteps
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": st,
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"summary":      "添加运行时长显示",
					"steps":        steps,
				},
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	p.SetTestUpstream(port, "tok")

	sender := &captureSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true, Group: "Antigravity"}, sender)

	curTime := time.Date(2026, 12, 28, 10, 48, 0, 0, time.UTC)
	w := NewWatcher(p, n)
	w.nowFunc = func() time.Time { return curTime }
	w.stallThreshold = 8 * time.Minute
	w.stallBgThreshold = 15 * time.Minute

	// Initial sync + active RUNNING scan.
	w.scanOnce()
	curTime = curTime.Add(10 * time.Second)
	if rc := w.scanOnce(); rc != 1 {
		t.Fatalf("expected runningCount=1 while details are RUNNING, got %d", rc)
	}

	// Task finishes in GetCascadeTrajectory (IDLE + final deliverable), while summary stays stuck at RUNNING!
	mu.Lock()
	detailsStatus = "CASCADE_RUN_STATUS_IDLE"
	detailsSteps = []map[string]any{
		{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
		{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "已完成运行时长显示修改并通过全部测试。"}},
	}
	summarySteps = 2
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)

	curTime = curTime.Add(30 * time.Second)
	rcAfterDone := w.scanOnce()
	if rcAfterDone != 0 {
		t.Fatalf("expected runningCount=0 once authoritative details are IDLE, got %d", rcAfterDone)
	}

	// Advance past 8m stall window: MUST fire completion once and MUST NEVER fire task_stall_alert.
	curTime = curTime.Add(10 * time.Minute)
	proxy.ClearTrajectoryCache(cid)
	if rcLater := w.scanOnce(); rcLater != 0 {
		t.Fatalf("expected runningCount=0 10m after completion, got %d", rcLater)
	}

	completedCount := 0
	stallCount := 0
	for _, msg := range sender.sent {
		switch msg.Category {
		case "antigravity_complete":
			completedCount++
		case "task_stall_alert":
			stallCount++
		}
	}
	if stallCount != 0 {
		t.Fatalf("expected 0 stall alerts for completed task with stale RUNNING summary, got %d (all=%+v)", stallCount, sender.sent)
	}
	if completedCount != 1 {
		t.Fatalf("expected 1 completion notification once authoritative details became IDLE, got %d (all=%+v)", completedCount, sender.sent)
	}
}
