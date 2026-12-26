package proxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type taskTimingRecord struct {
	lastUserSubmitAt       time.Time
	wasRunning             bool
	completedAt            time.Time
	completedStepCnt       int
	completedInputTs       string
	seenUnreadCompletedAt  time.Time
	firstViewedCompletedAt time.Time
	firstViewedAt          time.Time
	firstViewedFromUnread  bool
	lastSeenAt             time.Time
}

type persistedCompletedView struct {
	CompletedAtMs   int64 `json:"completedAtMs"`
	FirstViewedAtMs int64 `json:"firstViewedAtMs"`
	FromUnread      bool  `json:"fromUnread,omitempty"`
}

var (
	taskTimingMu            sync.RWMutex
	taskTimingRecords       = make(map[string]*taskTimingRecord)
	completedViewsLoaded    bool
	completedViewsStorePath string // optional test override; empty => default ~/.multigravity/completed_task_views.json
)

const (
	maxTaskTimingEntries             = 2048
	sameCompletionTolerance          = 5 * time.Second
	coldStartAutoViewGraceWindow     = 10 * time.Minute
	completedViewsRetentionWindow    = 14 * 24 * time.Hour
	completedViewsDefaultFileName    = "completed_task_views.json"
)

func resolveCompletedViewsPathLocked() string {
	if completedViewsStorePath != "" {
		return completedViewsStorePath
	}
	if testing.Testing() {
		return ""
	}
	if custom := strings.TrimSpace(os.Getenv("AGY_DATA_DIR")); custom != "" {
		return filepath.Join(custom, completedViewsDefaultFileName)
	}
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")); custom != "" {
		return filepath.Join(custom, completedViewsDefaultFileName)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".agy", completedViewsDefaultFileName)
}

func loadCompletedViewsLocked() {
	if completedViewsLoaded {
		return
	}
	completedViewsLoaded = true
	p := resolveCompletedViewsPathLocked()
	if p == "" {
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) == 0 {
		return
	}
	var disk map[string]persistedCompletedView
	if err := json.Unmarshal(raw, &disk); err != nil {
		return
	}
	now := time.Now().UTC()
	for id, e := range disk {
		if id == "" || e.CompletedAtMs <= 0 || e.FirstViewedAtMs <= 0 {
			continue
		}
		compAt := time.UnixMilli(e.CompletedAtMs).UTC()
		viewAt := time.UnixMilli(e.FirstViewedAtMs).UTC()
		if now.Sub(viewAt) > completedViewsRetentionWindow {
			continue
		}
		rec := taskTimingRecords[id]
		if rec == nil {
			rec = &taskTimingRecord{lastSeenAt: now}
			taskTimingRecords[id] = rec
		}
		rec.firstViewedCompletedAt = compAt
		rec.firstViewedAt = viewAt
		rec.firstViewedFromUnread = e.FromUnread
	}
}

func saveCompletedViewsLocked(now time.Time) {
	p := resolveCompletedViewsPathLocked()
	if p == "" {
		return
	}
	cutoff := now.Add(-completedViewsRetentionWindow)
	disk := make(map[string]persistedCompletedView)
	for id, rec := range taskTimingRecords {
		if rec == nil || rec.firstViewedAt.IsZero() || rec.firstViewedCompletedAt.IsZero() {
			continue
		}
		if rec.firstViewedAt.Before(cutoff) {
			continue
		}
		disk[id] = persistedCompletedView{
			CompletedAtMs:   rec.firstViewedCompletedAt.UnixMilli(),
			FirstViewedAtMs: rec.firstViewedAt.UnixMilli(),
			FromUnread:      rec.firstViewedFromUnread,
		}
	}
	payload, err := json.Marshal(disk)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, p)
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// recordUserSubmitTime records the exact wall-clock timestamp when a user submits a new message
// via SendUserCascadeMessage so running tasks sort immediately from newest user submit to oldest.
func recordUserSubmitTime(cascadeID string, at time.Time) {
	id := strings.TrimSpace(cascadeID)
	if id == "" || at.IsZero() {
		return
	}
	ts := at.UTC()
	taskTimingMu.Lock()
	defer taskTimingMu.Unlock()

	rec := taskTimingRecords[id]
	if rec == nil {
		rec = &taskTimingRecord{}
		taskTimingRecords[id] = rec
	}
	if ts.After(rec.lastUserSubmitAt) {
		rec.lastUserSubmitAt = ts
	}
	rec.wasRunning = true
	rec.completedAt = time.Time{}
	rec.seenUnreadCompletedAt = time.Time{}
	rec.lastSeenAt = ts
	pruneTaskTimingRecordsLocked(ts)
}

// recordCascadeActivityWithoutUserInput refreshes running/liveness tracking for preserved-draft tool
// operations (such as /compact with X-Mgy-Preserve-Draft: 1) WITHOUT advancing lastUserSubmitAt so
// subsequent GET /gateway/drafts calls never mistake the tool command for a draft-sending user turn.
func recordCascadeActivityWithoutUserInput(cascadeID string, at time.Time) {
	id := strings.TrimSpace(cascadeID)
	if id == "" || at.IsZero() {
		return
	}
	ts := at.UTC()
	taskTimingMu.Lock()
	defer taskTimingMu.Unlock()

	rec := taskTimingRecords[id]
	if rec == nil {
		rec = &taskTimingRecord{}
		taskTimingRecords[id] = rec
	}
	rec.wasRunning = true
	rec.completedAt = time.Time{}
	rec.seenUnreadCompletedAt = time.Time{}
	rec.lastSeenAt = ts
	pruneTaskTimingRecordsLocked(ts)
}

func resetTaskTimingStore() {
	taskTimingMu.Lock()
	taskTimingRecords = make(map[string]*taskTimingRecord)
	completedViewsLoaded = false
	taskTimingMu.Unlock()
}

// snapshotLastUserInputMs returns a copy of known lastUserSubmitAt timestamps (in Unix ms)
// for the requested cascade IDs under taskTimingMu.RLock().
func snapshotLastUserInputMs(cids []string) map[string]int64 {
	if len(cids) == 0 {
		return nil
	}
	taskTimingMu.RLock()
	defer taskTimingMu.RUnlock()
	if len(taskTimingRecords) == 0 {
		return nil
	}
	var out map[string]int64
	for _, cid := range cids {
		if rec := taskTimingRecords[cid]; rec != nil && !rec.lastUserSubmitAt.IsZero() {
			if out == nil {
				out = make(map[string]int64, len(cids))
			}
			out[cid] = rec.lastUserSubmitAt.UnixMilli()
		}
	}
	return out
}

func pruneTaskTimingRecordsLocked(now time.Time) {
	if len(taskTimingRecords) <= maxTaskTimingEntries {
		return
	}
	cutoff := now.Add(-7 * 24 * time.Hour)
	for id, rec := range taskTimingRecords {
		if rec == nil || rec.lastSeenAt.Before(cutoff) {
			delete(taskTimingRecords, id)
		}
	}
}

func isRunningCascadeStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CASCADE_RUN_STATUS_RUNNING", "CASCADE_RUN_STATUS_BUSY", "CASCADE_RUN_STATUS_CANCELING":
		return true
	default:
		return false
	}
}

func isWaitingCascadeStatus(status string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(status)), "WAITING")
}

func isErrorCascadeStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CASCADE_RUN_STATUS_ERROR", "CASCADE_RUN_STATUS_FAILED":
		return true
	default:
		return false
	}
}

func hasSummaryWaitingSteps(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	switch ws := s["waitingSteps"].(type) {
	case []interface{}:
		return len(ws) > 0
	case []json.RawMessage:
		return len(ws) > 0
	default:
		return false
	}
}

func hasSummaryNonIdleHint(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if v, _ := s["notFullyIdle"].(bool); v {
		return true
	}
	return summaryStepCount(s["backgroundTaskCount"]) > 0
}

func isSummaryErrorState(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if v, _ := s["hasError"].(bool); v {
		return true
	}
	status, _ := s["status"].(string)
	return isErrorCascadeStatus(status)
}

func isSummaryRunningState(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	status, _ := s["status"].(string)
	if v, _ := s["needsInput"].(bool); v {
		return true
	}
	if isWaitingCascadeStatus(status) || hasSummaryWaitingSteps(s) {
		return true
	}
	if isSummaryErrorState(s) {
		return false
	}
	if isRunningCascadeStatus(status) {
		return true
	}
	if v, _ := s["hasRunningTasks"].(bool); v {
		return true
	}
	if v, _ := s["hasRunningSubagents"].(bool); v {
		return true
	}
	if summaryStepCount(s["swarmWorkingCount"]) > 0 {
		return true
	}
	if hasSummaryNonIdleHint(s) {
		return true
	}
	return false
}

func extractSummaryAnnotationView(s map[string]interface{}) (viewAt time.Time, markedUnread bool, archived bool) {
	if s == nil {
		return time.Time{}, false, false
	}
	ann, ok := s["annotations"].(map[string]interface{})
	if !ok || ann == nil {
		return time.Time{}, false, false
	}
	markedUnread, _ = ann["markedAsUnread"].(bool)
	archived, _ = ann["archived"].(bool)
	if rawView, _ := ann["lastUserViewTime"].(string); rawView != "" {
		if parsed, err := parseTime(rawView); err == nil {
			viewAt = parsed.UTC()
		}
	}
	return viewAt, markedUnread, archived
}

// enrichTaskTimings ensures every trajectory summary exposes authoritative lastUserInputTime
// (newest user message submit time), completedTime (task completion time, protected from
// post-completion metadata mutations like rename/move/mark-read), and completedFirstViewedTime
// (locked first read timestamp after completion so re-opening never resets the dismiss timer
// and viewing old history never resurrects dismissed tasks into the Completed list).
func enrichTaskTimings(summaries map[string]map[string]interface{}, now time.Time) {
	if len(summaries) == 0 {
		return
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}

	taskTimingMu.Lock()
	defer taskTimingMu.Unlock()

	loadCompletedViewsLocked()
	viewsDirty := false

	for id, s := range summaries {
		if s == nil {
			continue
		}
		rec := taskTimingRecords[id]
		if rec == nil {
			rec = &taskTimingRecord{}
			taskTimingRecords[id] = rec
		}
		rec.lastSeenAt = now

		// 1. Authoritative lastUserInputTime: max(upstream lastUserInputTime, gateway recorded user submit time).
		upstreamInputStr, _ := s["lastUserInputTime"].(string)
		var upstreamInputAt time.Time
		if upstreamInputStr != "" {
			if parsed, err := parseTime(upstreamInputStr); err == nil {
				upstreamInputAt = parsed.UTC()
			}
		}
		if !rec.lastUserSubmitAt.IsZero() && (upstreamInputAt.IsZero() || rec.lastUserSubmitAt.After(upstreamInputAt)) {
			upstreamInputAt = rec.lastUserSubmitAt
			upstreamInputStr = rec.lastUserSubmitAt.Format(time.RFC3339Nano)
			s["lastUserInputTime"] = upstreamInputStr
		} else if !upstreamInputAt.IsZero() && upstreamInputAt.After(rec.lastUserSubmitAt) {
			rec.lastUserSubmitAt = upstreamInputAt
		}

		// 2. Authoritative completedTime: captured on RUNNING -> IDLE transition or locked per completed turn.
		running := isSummaryRunningState(s)
		stepCnt := summaryStepCount(s["stepCount"])
		modStr, _ := s["lastModifiedTime"].(string)
		var modAt time.Time
		if modStr != "" {
			if parsed, err := parseTime(modStr); err == nil {
				modAt = parsed.UTC()
			}
		}

		if running {
			rec.wasRunning = true
			rec.completedAt = time.Time{}
			rec.seenUnreadCompletedAt = time.Time{}
			delete(s, "completedTime")
			delete(s, "completedFirstViewedTime")
			continue
		}

		// Transitioned from running -> non-running, or new steps/user-turn finished while idle.
		turnChanged := rec.completedAt.IsZero() ||
			(stepCnt > 0 && stepCnt != rec.completedStepCnt) ||
			(upstreamInputStr != "" && upstreamInputStr != rec.completedInputTs)

		if rec.wasRunning {
			// Task just completed: prefer upstream lastModifiedTime when fresh, else wall-clock transition time.
			comp := modAt
			if comp.IsZero() || now.Sub(comp) > 30*time.Second {
				comp = now
			}
			rec.completedAt = comp
			rec.completedStepCnt = stepCnt
			rec.completedInputTs = upstreamInputStr
			rec.wasRunning = false
		} else if turnChanged {
			if !modAt.IsZero() {
				rec.completedAt = modAt
			} else if !upstreamInputAt.IsZero() {
				rec.completedAt = upstreamInputAt
			}
			rec.completedStepCnt = stepCnt
			rec.completedInputTs = upstreamInputStr
		}

		if !rec.completedAt.IsZero() {
			s["completedTime"] = rec.completedAt.Format(time.RFC3339Nano)
		} else if modStr != "" {
			s["completedTime"] = modStr
		}

		// 3. Authoritative completedFirstViewedTime: lock the first time the user viewed this
		// completed turn so repeated opens never extend the dismiss countdown and old completed
		// conversations viewed from Projects never resurrect into the Completed tasks list.
		serverViewAt, markedUnread, archived := extractSummaryAnnotationView(s)
		if archived {
			delete(s, "completedFirstViewedTime")
			continue
		}
		completionRef := rec.completedAt
		if completionRef.IsZero() {
			completionRef = modAt
		}
		if completionRef.IsZero() {
			delete(s, "completedFirstViewedTime")
			continue
		}

		// Compare unread against lastModifiedTime/completionRef matching client unread rules.
		unreadCutoff := completionRef
		if modAt.After(unreadCutoff) {
			unreadCutoff = modAt
		}
		isUnread := markedUnread || serverViewAt.IsZero() || unreadCutoff.After(serverViewAt)

		if isUnread {
			rec.seenUnreadCompletedAt = completionRef
			if !rec.firstViewedCompletedAt.IsZero() && completionRef.Sub(rec.firstViewedCompletedAt) > sameCompletionTolerance {
				rec.firstViewedCompletedAt = time.Time{}
				rec.firstViewedAt = time.Time{}
				rec.firstViewedFromUnread = false
				viewsDirty = true
			}
			delete(s, "completedFirstViewedTime")
			continue
		}

		// Read completed turn: keep existing locked firstViewedAt for the same completion turn.
		hasLockedForTurn := !rec.firstViewedAt.IsZero() &&
			!rec.firstViewedCompletedAt.IsZero() &&
			absDuration(rec.firstViewedCompletedAt.Sub(completionRef)) <= sameCompletionTolerance

		if !hasLockedForTurn {
			fromUnread := !rec.seenUnreadCompletedAt.IsZero() &&
				absDuration(rec.seenUnreadCompletedAt.Sub(completionRef)) <= sameCompletionTolerance
			if fromUnread {
				rec.firstViewedAt = serverViewAt
				rec.firstViewedFromUnread = true
			} else if serverViewAt.Sub(completionRef) <= coldStartAutoViewGraceWindow {
				// Watched live or opened right after completion before gateway saw unread state.
				rec.firstViewedAt = serverViewAt
				rec.firstViewedFromUnread = false
			} else {
				// Cold-start historical conversation re-opened long after completion: pin anchor to
				// completionRef so revisiting old history from Projects never resurrects it.
				rec.firstViewedAt = completionRef
				rec.firstViewedFromUnread = false
			}
			rec.firstViewedCompletedAt = completionRef
			viewsDirty = true
		}

		if !rec.firstViewedAt.IsZero() {
			s["completedFirstViewedTime"] = rec.firstViewedAt.UTC().Format(time.RFC3339Nano)
		}
	}
	pruneTaskTimingRecordsLocked(now)
	if viewsDirty {
		saveCompletedViewsLocked(now)
	}
}
