package proxy

import (
	"strings"
	"testing"
	"time"
)

func TestTaskTimingTracksUserSubmitAndCompletionTransition(t *testing.T) {
	resetTaskTimingStore()
	t.Cleanup(resetTaskTimingStore)

	t0 := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	tSubmitA := t0.Add(2 * time.Minute)
	tSubmitB := t0.Add(5 * time.Minute)
	tCompleteA := t0.Add(6 * time.Minute)

	// Record user submit for B newer than A even before upstream updates lastUserInputTime.
	recordUserSubmitTime("cid-b", tSubmitB)

	summaries := map[string]map[string]interface{}{
		"cid-a": {
			"status":            "CASCADE_RUN_STATUS_RUNNING",
			"stepCount":         10,
			"lastUserInputTime": tSubmitA.Format(time.RFC3339Nano),
			"lastModifiedTime":  t0.Add(5*time.Minute + 30*time.Second).Format(time.RFC3339Nano),
		},
		"cid-b": {
			"status":            "CASCADE_RUN_STATUS_RUNNING",
			"stepCount":         4,
			"lastUserInputTime": t0.Add(1 * time.Minute).Format(time.RFC3339Nano),
			"lastModifiedTime":  t0.Add(5*time.Minute + 10*time.Second).Format(time.RFC3339Nano),
		},
	}

	enrichTaskTimings(summaries, t0.Add(5*time.Minute+30*time.Second))

	gotB, _ := summaries["cid-b"]["lastUserInputTime"].(string)
	if gotB != tSubmitB.Format(time.RFC3339Nano) {
		t.Fatalf("expected cid-b lastUserInputTime bumped to gateway submit time %s, got %s", tSubmitB.Format(time.RFC3339Nano), gotB)
	}
	if _, exists := summaries["cid-a"]["completedTime"]; exists {
		t.Fatalf("running task must not carry completedTime")
	}

	// Transition cid-a to IDLE -> completedTime locks to completion timestamp.
	summaries["cid-a"]["status"] = "CASCADE_RUN_STATUS_IDLE"
	summaries["cid-a"]["stepCount"] = 12
	summaries["cid-a"]["lastModifiedTime"] = tCompleteA.Format(time.RFC3339Nano)
	enrichTaskTimings(summaries, tCompleteA.Add(2*time.Second))

	gotComp, _ := summaries["cid-a"]["completedTime"].(string)
	if gotComp != tCompleteA.Format(time.RFC3339Nano) {
		t.Fatalf("expected cid-a completedTime=%s, got %s", tCompleteA.Format(time.RFC3339Nano), gotComp)
	}

	// Subsequent metadata-only edit (e.g. rename/move) bumping lastModifiedTime without new steps must NOT drift completedTime.
	summaries["cid-a"]["lastModifiedTime"] = tCompleteA.Add(20 * time.Minute).Format(time.RFC3339Nano)
	enrichTaskTimings(summaries, tCompleteA.Add(20*time.Minute))
	gotCompAfterMeta, _ := summaries["cid-a"]["completedTime"].(string)
	if gotCompAfterMeta != tCompleteA.Format(time.RFC3339Nano) {
		t.Fatalf("metadata-only edit must not shift completedTime, want %s got %s", tCompleteA.Format(time.RFC3339Nano), gotCompAfterMeta)
	}

	// Compact widget helper must preserve both timing fields.
	lite := compactSummariesForWidget(summaries)
	if lite["cid-a"]["completedTime"] == nil || lite["cid-b"]["lastUserInputTime"] == nil {
		t.Fatalf("compactSummariesForWidget dropped timing fields: %+v", lite)
	}
}

func TestTaskTimingLocksCompletedFirstViewedAndPreventsHistoryResurrection(t *testing.T) {
	resetTaskTimingStore()
	t.Cleanup(resetTaskTimingStore)

	tComp := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

	// 1. Task completes unread -> no completedFirstViewedTime yet.
	summaries := map[string]map[string]interface{}{
		"cid-unread": {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        8,
			"lastModifiedTime": tComp.Format(time.RFC3339Nano),
			"annotations": map[string]interface{}{
				"lastUserViewTime": tComp.Add(-10 * time.Minute).Format(time.RFC3339Nano),
			},
		},
		// 2. Old historical task completed 5 hours ago, re-opened 5m ago on cold start -> must pin to completion time (no resurrection).
		"cid-old-history": {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        12,
			"lastModifiedTime": tComp.Add(-5 * time.Hour).Format(time.RFC3339Nano),
			"annotations": map[string]interface{}{
				"lastUserViewTime": tComp.Add(20 * time.Minute).Format(time.RFC3339Nano),
			},
		},
		// 3. Task watched live: viewed 5s after completion -> locks to that first view time.
		"cid-live-watched": {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        6,
			"lastModifiedTime": tComp.Format(time.RFC3339Nano),
			"annotations": map[string]interface{}{
				"lastUserViewTime": tComp.Add(5 * time.Second).Format(time.RFC3339Nano),
			},
		},
	}

	enrichTaskTimings(summaries, tComp.Add(25*time.Minute))

	if _, exists := summaries["cid-unread"]["completedFirstViewedTime"]; exists {
		t.Fatalf("unread completed task must not expose completedFirstViewedTime")
	}
	gotOld, _ := summaries["cid-old-history"]["completedFirstViewedTime"].(string)
	if gotOld != tComp.Add(-5*time.Hour).Format(time.RFC3339Nano) {
		t.Fatalf("cold-start old history must pin completedFirstViewedTime to completion time, got %s", gotOld)
	}
	gotLive, _ := summaries["cid-live-watched"]["completedFirstViewedTime"].(string)
	if gotLive != tComp.Add(5*time.Second).Format(time.RFC3339Nano) {
		t.Fatalf("live-watched task must lock completedFirstViewedTime to initial view time, got %s", gotLive)
	}

	// User clicks cid-unread for the FIRST time 40m after completion -> locks to tFirstClick.
	tFirstClick := tComp.Add(40 * time.Minute)
	summaries["cid-unread"]["annotations"].(map[string]interface{})["lastUserViewTime"] = tFirstClick.Format(time.RFC3339Nano)
	enrichTaskTimings(summaries, tFirstClick.Add(2*time.Second))
	gotFirst, _ := summaries["cid-unread"]["completedFirstViewedTime"].(string)
	if gotFirst != tFirstClick.Format(time.RFC3339Nano) {
		t.Fatalf("expected cid-unread first viewed locked at %s, got %s", tFirstClick.Format(time.RFC3339Nano), gotFirst)
	}

	// User re-opens cid-unread 25m later -> completedFirstViewedTime MUST NOT move forward (no renewal!).
	tSecondClick := tFirstClick.Add(25 * time.Minute)
	summaries["cid-unread"]["annotations"].(map[string]interface{})["lastUserViewTime"] = tSecondClick.Format(time.RFC3339Nano)
	enrichTaskTimings(summaries, tSecondClick.Add(2*time.Second))
	gotAfterReopen, _ := summaries["cid-unread"]["completedFirstViewedTime"].(string)
	if gotAfterReopen != tFirstClick.Format(time.RFC3339Nano) {
		t.Fatalf("re-opening completed task must NEVER extend completedFirstViewedTime: want %s got %s", tFirstClick.Format(time.RFC3339Nano), gotAfterReopen)
	}

	// New turn completes on cid-unread -> old anchor clears while unread.
	tNewComp := tSecondClick.Add(15 * time.Minute)
	summaries["cid-unread"]["stepCount"] = 14
	summaries["cid-unread"]["lastModifiedTime"] = tNewComp.Format(time.RFC3339Nano)
	enrichTaskTimings(summaries, tNewComp.Add(2*time.Second))
	if _, exists := summaries["cid-unread"]["completedFirstViewedTime"]; exists {
		t.Fatalf("new completed turn should clear previous completedFirstViewedTime while unread")
	}
}

func TestRewriteSidecarHTMLInjectsGlobalRadiusSync(t *testing.T) {
	sample := []byte(`<!DOCTYPE html><html><head><title>Swarm</title></head><body><div class="card">ok</div></body></html>`)
	out := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", "en"))
	if !strings.Contains(out, "window.__MGY_SIDECAR_RADIUS__") {
		t.Fatalf("expected sidecar global radius sync script to be injected for all languages")
	}
	if !strings.Contains(out, "--r-md") || !strings.Contains(out, "--agy-radius-card") || !strings.Contains(out, "/gateway/ui-prefs") {
		t.Fatalf("expected sidecar global radius script to map --r-sm/--r-md/--r-lg and sync /gateway/ui-prefs")
	}
	for _, sel := range []string{".pane .o2-reel", ".pane .o2-rstage", ".pane .o2-th", ".pane .o2-rstage img"} {
		if !strings.Contains(out, sel) {
			t.Fatalf("expected sidecar global radius CSS to cover hive.css selector %q", sel)
		}
	}
}

func TestEnrichTaskTimings_NonIdleWaitingAndBusyStayInProgress(t *testing.T) {
	resetTaskTimingStore()
	t.Cleanup(resetTaskTimingStore)

	now := time.Date(2026, 12, 4, 0, 30, 0, 0, time.UTC)
	iso := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339Nano) }

	summaries := map[string]map[string]interface{}{
		"non-idle": {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"notFullyIdle":     true,
			"stepCount":        5,
			"lastModifiedTime": iso(-10 * time.Second),
		},
		"bg-tasks": {
			"status":              "CASCADE_RUN_STATUS_IDLE",
			"backgroundTaskCount": 2,
			"stepCount":           6,
			"lastModifiedTime":    iso(-15 * time.Second),
		},
		"wait-steps": {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"waitingSteps":     []interface{}{map[string]interface{}{"stepIndex": 3}},
			"stepCount":        4,
			"lastModifiedTime": iso(-20 * time.Second),
		},
		"busy-status": {
			"status":           "CASCADE_RUN_STATUS_BUSY",
			"stepCount":        4,
			"lastModifiedTime": iso(-5 * time.Second),
		},
		"canceling-status": {
			"status":           "CASCADE_RUN_STATUS_CANCELING",
			"stepCount":        4,
			"lastModifiedTime": iso(-5 * time.Second),
		},
		"errored-with-hint": {
			"status":           "CASCADE_RUN_STATUS_ERROR",
			"hasError":         true,
			"notFullyIdle":     true,
			"stepCount":        4,
			"lastModifiedTime": iso(-30 * time.Second),
		},
	}

	enrichTaskTimings(summaries, now)

	for _, id := range []string{"non-idle", "bg-tasks", "wait-steps", "busy-status", "canceling-status"} {
		if !isSummaryRunningState(summaries[id]) {
			t.Fatalf("expected %s to be classified as running/in-progress", id)
		}
		if _, hasComp := summaries[id]["completedTime"]; hasComp {
			t.Fatalf("expected %s to NOT receive completedTime while unfinished, got %v", id, summaries[id]["completedTime"])
		}
	}
	if isSummaryRunningState(summaries["errored-with-hint"]) {
		t.Fatalf("errored session must preserve existing contract and stay out of running state")
	}
	if _, hasComp := summaries["errored-with-hint"]["completedTime"]; !hasComp {
		t.Fatalf("errored session should retain completedTime under existing contract")
	}
}
