package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJetboxStaleRunningReconciledByFreshGetAllCascadeTrajectories(t *testing.T) {
	doneStream := make(chan struct{})
	t.Cleanup(func() { close(doneStream) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)

			// Live Jetbox stream holds two stale RUNNING entries (dropped final IDLE flip),
			// one synced IDLE entry carrying rich backgroundTaskCount/notFullyIdle fields,
			// and one freshly finished IDLE entry that must not bounce back to RUNNING.
			payload, _ := json.Marshal(map[string]any{
				"updates": map[string]any{
					"cid-stuck": map[string]any{
						"summary":          "添加运行时长显示",
						"stepCount":        120,
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"notFullyIdle":     true,
						"lastModifiedTime": "2026-12-28T02:48:00Z",
					},
					"cid-stuck-same-step": map[string]any{
						"summary":          "同步骤停留在运行中",
						"stepCount":        129,
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"notFullyIdle":     true,
						"lastModifiedTime": "2026-12-28T02:48:53Z",
					},
					"cid-bg-idle": map[string]any{
						"summary":             "文件下载同名处理",
						"stepCount":           406,
						"status":              "CASCADE_RUN_STATUS_IDLE",
						"notFullyIdle":        true,
						"backgroundTaskCount": 1,
						"lastModifiedTime":    "2026-12-28T03:17:11Z",
					},
					"cid-just-finished": map[string]any{
						"summary":          "刚完成的会话",
						"stepCount":        10,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T03:00:00Z",
					},
				},
			})
			_, _ = w.Write(encodeConnectEnvelope(payload))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneStream:
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					"cid-stuck": map[string]any{
						"summary":          "添加运行时长显示",
						"stepCount":        129,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T02:48:53Z",
					},
					"cid-stuck-same-step": map[string]any{
						"summary":          "同步骤停留在运行中",
						"stepCount":        129,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T02:48:53Z",
					},
					"cid-bg-idle": map[string]any{
						"summary":          "文件下载同名处理",
						"stepCount":        406,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T03:17:11Z",
					},
					"cid-just-finished": map[string]any{
						"summary":          "刚完成的会话",
						"stepCount":        10,
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"lastModifiedTime": "2026-12-28T03:00:00Z",
					},
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(func() { p.summariesHub.StopAll() })

	raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesRaw failed: %v", err)
	}
	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	// 1. Stale Jetbox RUNNING entries must be reconciled to IDLE from fresher GAT, stripping stale notFullyIdle.
	for _, id := range []string{"cid-stuck", "cid-stuck-same-step"} {
		got := env.TrajectorySummaries[id]
		if got["status"] != "CASCADE_RUN_STATUS_IDLE" {
			t.Fatalf("%s: expected reconciled IDLE status from GAT, got %v (full=%v)", id, got["status"], got)
		}
		if got["notFullyIdle"] == true {
			t.Fatalf("%s: expected stale notFullyIdle stripped after GAT reconcile, got %v", id, got)
		}
	}

	// 2. Reconciled entries must also be healed inside summariesHub so subsequent snapshots never bounce back.
	hubSnap, isLive := p.summariesHub.SnapshotEntries(port)
	if !isLive {
		t.Fatal("expected summariesHub to remain live")
	}
	for _, id := range []string{"cid-stuck", "cid-stuck-same-step"} {
		var m map[string]any
		if err := json.Unmarshal(hubSnap[id], &m); err != nil {
			t.Fatalf("unmarshal hubSnap[%s]: %v", id, err)
		}
		if m["status"] != "CASCADE_RUN_STATUS_IDLE" {
			t.Fatalf("hubSnap[%s]: expected healed status IDLE in summariesHub, got %v", id, m["status"])
		}
	}

	// 3. Synced IDLE entry with rich Jetbox backgroundTaskCount/notFullyIdle must keep Jetbox fields intact.
	bgIdle := env.TrajectorySummaries["cid-bg-idle"]
	if bgIdle["notFullyIdle"] != true || bgIdle["backgroundTaskCount"] != float64(1) {
		t.Fatalf("cid-bg-idle: expected Jetbox rich fields preserved, got %v", bgIdle)
	}

	// 4. Freshly IDLE Jetbox entry must NOT regress to RUNNING from an equal-progress lagging GAT response.
	justFin := env.TrajectorySummaries["cid-just-finished"]
	if justFin["status"] != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("cid-just-finished: expected IDLE preserved without regression to RUNNING, got %v", justFin)
	}
}

func TestReactiveDeltaBurstsDoNotStarveGATReconciliation(t *testing.T) {
	origInterval := allTrajectoriesGATReconcileInterval
	allTrajectoriesGATReconcileInterval = 80 * time.Millisecond
	t.Cleanup(func() { allTrajectoriesGATReconcileInterval = origInterval })

	doneStream := make(chan struct{})
	t.Cleanup(func() { close(doneStream) })

	pushDelta := make(chan map[string]any, 16)
	var (
		mu             sync.Mutex
		gatOnlyStatus  = "CASCADE_RUN_STATUS_RUNNING"
		gatOnlySteps   = 100
		gatOnlyModTime = "2026-12-28T02:48:00Z"
		gatHits        atomic.Int32
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)

			// Jetbox ONLY contains cid-busy-other; cid-gat-only is absent from Jetbox (mirrors conversation_summaries.db omission).
			initPayload, _ := json.Marshal(map[string]any{
				"updates": map[string]any{
					"cid-busy-other": map[string]any{
						"summary":          "Busy Sibling",
						"stepCount":        1,
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"lastModifiedTime": "2026-12-28T02:48:00Z",
					},
				},
			})
			_, _ = w.Write(encodeConnectEnvelope(initPayload))
			if flusher != nil {
				flusher.Flush()
			}
			for {
				select {
				case upd := <-pushDelta:
					b, _ := json.Marshal(map[string]any{"updates": upd})
					_, _ = w.Write(encodeConnectEnvelope(b))
					if flusher != nil {
						flusher.Flush()
					}
				case <-r.Context().Done():
					return
				case <-doneStream:
					return
				}
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			gatHits.Add(1)
			mu.Lock()
			st, sc, mt := gatOnlyStatus, gatOnlySteps, gatOnlyModTime
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					"cid-gat-only": map[string]any{
						"summary":          "GAT-only Session",
						"stepCount":        sc,
						"status":           st,
						"lastModifiedTime": mt,
					},
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(func() { p.summariesHub.StopAll() })

	// 1. Initial fetch caches cid-gat-only as RUNNING.
	raw1, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("initial fetch failed: %v", err)
	}
	if !bytes.Contains(raw1, []byte(`"CASCADE_RUN_STATUS_RUNNING"`)) {
		t.Fatalf("expected cid-gat-only RUNNING initially, got %s", string(raw1))
	}

	// 2. cid-gat-only finishes in GAT, while cid-busy-other spams Jetbox deltas every 20ms (faster than 1s TTL).
	mu.Lock()
	gatOnlyStatus = "CASCADE_RUN_STATUS_IDLE"
	gatOnlySteps = 129
	gatOnlyModTime = "2026-12-28T02:48:53Z"
	mu.Unlock()

	for i := 2; i <= 7; i++ {
		pushDelta <- map[string]any{
			"cid-busy-other": map[string]any{
				"summary":          "Busy Sibling",
				"stepCount":        i,
				"status":           "CASCADE_RUN_STATUS_RUNNING",
				"lastModifiedTime": "2026-12-28T02:49:00Z",
			},
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 3. Even though a reactive delta arrived <20ms ago (keeping s.fetchedAt < allTrajectoriesTTL),
	//    GAT reconcile interval has elapsed so fetchAllTrajectoriesRaw must reconcile cid-gat-only to IDLE.
	raw2, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("second fetch failed: %v", err)
	}
	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw2, &env); err != nil {
		t.Fatalf("unmarshal raw2: %v", err)
	}
	if got := env.TrajectorySummaries["cid-gat-only"]["status"]; got != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected cid-gat-only reconciled to IDLE despite sibling Jetbox deltas, got %v (gatHits=%d)", got, gatHits.Load())
	}
}

func TestApplyTrajectoryDetailsAndSummaryEnrichmentDowngradeStaleRunningAndGuardDaemons(t *testing.T) {
	t.Run("applyTrajectoryDetailsToSummary_downgrades_stale_running_to_idle", func(t *testing.T) {
		summary := map[string]any{
			"summary":         "添加运行时长显示",
			"status":          "CASCADE_RUN_STATUS_RUNNING",
			"notFullyIdle":    true,
			"hasRunningTasks": true,
			"stepCount":       129,
		}
		details := TrajectoryDetails{
			CascadeID:  "cid-stale-run",
			Status:     "CASCADE_RUN_STATUS_IDLE",
			TotalSteps: 129,
			Steps: []TrajectoryStep{
				{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
				{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", Status: "CORTEX_STEP_STATUS_DONE"},
			},
		}
		applyTrajectoryDetailsToSummary(summary, "cid-stale-run", details, nil, map[string]bool{})

		if summary["status"] != "CASCADE_RUN_STATUS_IDLE" {
			t.Fatalf("expected stale RUNNING downgraded to IDLE, got %v", summary["status"])
		}
		if summary["hasRunningTasks"] == true {
			t.Fatalf("expected stale hasRunningTasks cleared, got %v", summary)
		}
		if summary["notFullyIdle"] == true {
			t.Fatalf("expected stale notFullyIdle cleared, got %v", summary)
		}
	})

	t.Run("ApplySummaryEnrichmentToMap_and_computeGatewaySummary_suppress_daemon_only_and_stale_running", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "summary_enrichment.json")
		defaultSummaryEnrichment.ResetForTest(storePath)
		t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

		modTime := "2026-12-28T03:19:34Z"
		// Record pure standing-daemon session (e.g. Open-Box local mirror server with IsDaemon=true).
		defaultSummaryEnrichment.RecordFromDetails("cid-daemon-enr", 2472, modTime, "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
			CascadeID:  "cid-daemon-enr",
			Status:     "CASCADE_RUN_STATUS_IDLE",
			TotalSteps: 2472,
			RunningTasks: []RunningTaskItem{
				{ID: "task-2276", IsDaemon: true},
			},
		}, false)

		// Record stale-running session whose authoritative details are IDLE with 0 tasks.
		defaultSummaryEnrichment.RecordFromDetails("cid-stale-enr", 129, modTime, "CASCADE_RUN_STATUS_RUNNING", TrajectoryDetails{
			CascadeID:  "cid-stale-enr",
			Status:     "CASCADE_RUN_STATUS_IDLE",
			TotalSteps: 129,
		}, false)

		// 1. Verify ApplySummaryEnrichmentToMap suppresses notFullyIdle/backgroundTaskCount on daemon-only session.
		daemonSum := map[string]any{
			"summary":             "Open-Box",
			"status":              "CASCADE_RUN_STATUS_IDLE",
			"stepCount":           2472,
			"lastModifiedTime":    modTime,
			"notFullyIdle":        true,
			"backgroundTaskCount": 1,
		}
		entryDaemon, ok := defaultSummaryEnrichment.GetFresh("cid-daemon-enr", 2472, modTime, "CASCADE_RUN_STATUS_IDLE")
		if !ok {
			t.Fatal("expected daemon enrichment cache hit")
		}
		ApplySummaryEnrichmentToMap(daemonSum, entryDaemon, map[string]bool{})
		if daemonSum["notFullyIdle"] == true || daemonSum["backgroundTaskCount"] != nil {
			t.Fatalf("expected ApplySummaryEnrichmentToMap to strip daemon-only notFullyIdle/backgroundTaskCount, got %v", daemonSum)
		}

		// 2. Verify ApplySummaryEnrichmentToMap downgrades stale RUNNING summary using authoritative IDLE enrichment.
		staleSum := map[string]any{
			"summary":          "添加运行时长显示",
			"status":           "CASCADE_RUN_STATUS_RUNNING",
			"stepCount":        129,
			"lastModifiedTime": modTime,
			"notFullyIdle":     true,
		}
		entryStale, ok := defaultSummaryEnrichment.GetFresh("cid-stale-enr", 129, modTime, "CASCADE_RUN_STATUS_RUNNING")
		if !ok {
			t.Fatal("expected stale-running enrichment cache hit")
		}
		ApplySummaryEnrichmentToMap(staleSum, entryStale, map[string]bool{})
		if staleSum["status"] != "CASCADE_RUN_STATUS_IDLE" || staleSum["notFullyIdle"] == true {
			t.Fatalf("expected ApplySummaryEnrichmentToMap to downgrade stale RUNNING to IDLE and strip notFullyIdle, got %v", staleSum)
		}

		// 3. Verify computeGatewaySummary counts 0 running when served via SummaryEnrichmentStore (without RAM trajCache).
		p := &Proxy{activePort: 54321, activeToken: "tok"}
		p.allTrajectories.mu.Lock()
		p.allTrajectories.port = 54321
		p.allTrajectories.token = "tok"
		p.allTrajectories.body = []byte(`{"trajectorySummaries":{
			"cid-daemon-enr":{"summary":"Open-Box","status":"CASCADE_RUN_STATUS_IDLE","stepCount":2472,"lastModifiedTime":"2026-12-28T03:19:34Z","notFullyIdle":true,"backgroundTaskCount":1},
			"cid-stale-enr":{"summary":"添加运行时长显示","status":"CASCADE_RUN_STATUS_RUNNING","stepCount":129,"lastModifiedTime":"2026-12-28T03:19:34Z","notFullyIdle":true}
		}}`)
		p.allTrajectories.fetchedAt = time.Now()
		p.allTrajectories.mu.Unlock()

		gs := p.computeGatewaySummary(context.Background(), false)
		if gs == nil {
			t.Fatal("expected non-nil GatewaySummary")
		}
		if gs.RunningCount != 0 {
			t.Fatalf("expected RunningCount=0 for daemon-only + stale-running-confirmed-idle sessions, got %d (%+v)", gs.RunningCount, gs)
		}
	})
}

func TestSummaryEnrichmentDowngradePreservesErrorRecoveryTest(t *testing.T) {
	// Ensure non-running IDLE session with notFullyIdle=true and 0 running tasks is NOT stripped
	// (preserves unflushed async hint contract tested by gs-recovered).
	summary := map[string]any{
		"summary":      "Async Hint",
		"status":       "CASCADE_RUN_STATUS_IDLE",
		"notFullyIdle": true,
		"stepCount":    2,
	}
	details := TrajectoryDetails{
		CascadeID:  "cid-async-hint",
		Status:     "CASCADE_RUN_STATUS_IDLE",
		TotalSteps: 2,
	}
	applyTrajectoryDetailsToSummary(summary, "cid-async-hint", details, nil, map[string]bool{})
	if summary["notFullyIdle"] != true {
		t.Fatalf("expected IDLE summary with notFullyIdle=true and 0 runningTasks to keep notFullyIdle, got %v", summary)
	}
}

// Keep io import used if needed in future test cases.
var _ = io.EOF
