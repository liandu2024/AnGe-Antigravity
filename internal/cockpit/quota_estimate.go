package cockpit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

const (
	poolUsageRetention           = 8 * 24 * time.Hour
	poolUsageMaxEvents           = 8000
	poolUsageFlushDebounce       = 250 * time.Millisecond
	poolUsageEventsFilename      = "quota_usage_events.json"
	poolUsageDiskVersion         = 2
	poolUsageAccountUnknown      = "unknown"
	poolUsageUntrustedRIDPrefix  = "histstep:"
	quotaCalFilename             = "quota_calibration.json"
	quotaCalTTL5h                = 14 * 24 * time.Hour
	quotaCalTTLWeekly            = 21 * 24 * time.Hour
	quotaMinUsedFracForCal       = 0.05
	quotaCalEarlyResetConfirmDur = 6 * time.Minute
)

type poolUsageEvent struct {
	TS           int64  `json:"ts"`
	Pool         string `json:"pool"` // "gemini_main" | "gemini_4_argon" | "claude"
	Tokens       int64  `json:"tokens"`
	ResponseID   string `json:"rid,omitempty"`
	AccountKey   string `json:"account_key,omitempty"`
	AccountEpoch uint64 `json:"account_epoch,omitempty"`
}

type poolUsageDiskState struct {
	Version         int              `json:"version"`
	CoverageStartMs int64            `json:"coverage_start_ms,omitempty"`
	Events          []poolUsageEvent `json:"events"`
}

type poolUsagePersistSnapshot struct {
	gen   uint64
	seq   uint64
	path  string
	state poolUsageDiskState
}

type bucketCalibrationEntry struct {
	LastResetMs         int64   `json:"last_reset_ms,omitempty"`
	LastFraction        float64 `json:"last_fraction"`
	ObservedFromStart   bool    `json:"observed_from_start,omitempty"`
	FullStartResetMs    int64   `json:"full_start_reset_ms,omitempty"`
	CalibratedTotalToks int64   `json:"calibrated_total_tokens,omitempty"`
	CalibratedAtMs      int64   `json:"calibrated_at_ms,omitempty"`
	CalibratedSampleCnt int     `json:"calibrated_sample_count,omitempty"`
}

type quotaCalibrationDiskState struct {
	Version int                               `json:"version"`
	Entries map[string]bucketCalibrationEntry `json:"entries"`
}

type pendingCalReset struct {
	resetMs     int64
	firstSeenMs int64
}

type poolUsageRIDRef struct {
	slot int
	seq  uint64
}

var (
	// Strict lock hierarchy when both locks are needed: poolUsageWriterMu -> poolUsageMu.
	// Never acquire poolUsageWriterMu while holding poolUsageMu.
	poolUsageWriterMu sync.Mutex
	poolUsageMu       sync.Mutex

	poolUsageLoaded       bool
	poolUsageDataDir      string
	poolUsagePath         string
	poolUsageState        poolUsageDiskState
	poolUsageHead         int
	poolUsageSlotSeq      []uint64
	poolUsageNextSeq      uint64
	poolUsageMinTS        int64
	poolUsageSeenRIDs     map[string]poolUsageRIDRef
	poolUsageLastFlush    time.Time
	poolUsageBoundEpoch   uint64
	poolUsageBoundAcct    string
	poolUsageDirty        bool
	poolUsageCacheGen     uint64
	poolUsageWriteSeq     uint64
	poolUsageFlushedSeq   uint64
	poolUsageDebounceTmr  *time.Timer
	poolUsageTimerArmed   bool
	poolUsageWakeCh       = make(chan struct{}, 1)
	poolUsageWorkerOnce   sync.Once
	poolUsageWriteHookMu  sync.RWMutex
	poolUsageBeforeWrite  func(path string, seq uint64, eventCount int)

	quotaCalMu            sync.Mutex
	quotaCalLoaded        bool
	quotaCalPath          string
	quotaCalEntries       map[string]bucketCalibrationEntry
	quotaCalPendingResets map[string]pendingCalReset
)

func ensurePoolUsageWorkerStarted() {
	poolUsageWorkerOnce.Do(func() {
		go func() {
			for range poolUsageWakeCh {
				persistPoolUsagePending()
			}
		}()
	})
}

func signalPoolUsageWorker() {
	ensurePoolUsageWorkerStarted()
	select {
	case poolUsageWakeCh <- struct{}{}:
	default:
	}
}

func setPoolUsageBeforeWriteHookForTest(fn func(path string, seq uint64, eventCount int)) {
	poolUsageWriteHookMu.Lock()
	poolUsageBeforeWrite = fn
	poolUsageWriteHookMu.Unlock()
}

func schedulePoolUsagePersistLocked(immediate bool) {
	if poolUsagePath == "" {
		return
	}
	ensurePoolUsageWorkerStarted()
	if immediate {
		if poolUsageDebounceTmr != nil {
			poolUsageDebounceTmr.Stop()
		}
		poolUsageTimerArmed = false
		signalPoolUsageWorker()
		return
	}
	if poolUsageTimerArmed {
		return
	}
	poolUsageTimerArmed = true
	if poolUsageDebounceTmr == nil {
		poolUsageDebounceTmr = time.AfterFunc(poolUsageFlushDebounce, signalPoolUsageWorker)
	} else {
		poolUsageDebounceTmr.Reset(poolUsageFlushDebounce)
	}
}

func exportChronologicalPoolUsageLocked() []poolUsageEvent {
	n := len(poolUsageState.Events)
	out := make([]poolUsageEvent, n)
	if n == 0 {
		return out
	}
	if poolUsageHead <= 0 || poolUsageHead >= n {
		copy(out, poolUsageState.Events)
		return out
	}
	firstPart := n - poolUsageHead
	copy(out[:firstPart], poolUsageState.Events[poolUsageHead:])
	copy(out[firstPart:], poolUsageState.Events[:poolUsageHead])
	return out
}

func snapshotPoolUsageForPersist() (poolUsagePersistSnapshot, bool) {
	poolUsageMu.Lock()
	defer poolUsageMu.Unlock()
	poolUsageTimerArmed = false
	if !poolUsageLoaded || !poolUsageDirty || poolUsagePath == "" || poolUsageFlushedSeq >= poolUsageWriteSeq {
		return poolUsagePersistSnapshot{}, false
	}
	eventsCopy := exportChronologicalPoolUsageLocked()
	return poolUsagePersistSnapshot{
		gen:  poolUsageCacheGen,
		seq:  poolUsageWriteSeq,
		path: poolUsagePath,
		state: poolUsageDiskState{
			Version:         poolUsageDiskVersion,
			CoverageStartMs: poolUsageState.CoverageStartMs,
			Events:          eventsCopy,
		},
	}, true
}

// persistPoolUsagePending serializes disk writes via a single writer outside poolUsageMu,
// coalescing intermediate mutations by monotonic sequence number so older snapshots never overwrite newer ones.
func persistPoolUsagePending() {
	poolUsageWriterMu.Lock()
	defer poolUsageWriterMu.Unlock()

	for {
		snap, ok := snapshotPoolUsageForPersist()
		if !ok {
			return
		}

		poolUsageWriteHookMu.RLock()
		hook := poolUsageBeforeWrite
		poolUsageWriteHookMu.RUnlock()
		if hook != nil {
			hook(snap.path, snap.seq, len(snap.state.Events))
		}

		// Re-check after hook/pre-write in case a newer sequence arrived or cache generation rotated,
		// coalescing directly to the highest available version before writing disk once.
		if latest, latestOK := snapshotPoolUsageForPersist(); latestOK {
			if latest.gen != snap.gen || latest.seq > snap.seq {
				snap = latest
			}
		} else {
			return
		}

		b, err := json.Marshal(snap.state)
		if err != nil {
			return
		}
		_ = os.MkdirAll(filepath.Dir(snap.path), 0o700)
		writeErr := writeFileAtomic0600(snap.path, b)

		poolUsageMu.Lock()
		if poolUsageCacheGen != snap.gen {
			poolUsageMu.Unlock()
			return
		}
		if writeErr != nil {
			poolUsageMu.Unlock()
			return
		}
		if snap.seq > poolUsageFlushedSeq {
			poolUsageFlushedSeq = snap.seq
			poolUsageLastFlush = time.Now()
		}
		done := poolUsageFlushedSeq >= poolUsageWriteSeq
		if done {
			poolUsageDirty = false
		}
		poolUsageMu.Unlock()

		if done {
			return
		}
	}
}

// FlushPoolUsage synchronously drains all pending quota usage event mutations to disk outside poolUsageMu.
// Safe to call during graceful shutdown and deterministic restart tests.
func FlushPoolUsage() {
	poolUsageMu.Lock()
	if poolUsageDebounceTmr != nil {
		poolUsageDebounceTmr.Stop()
	}
	poolUsageTimerArmed = false
	needFlush := poolUsageLoaded && poolUsageDirty && poolUsagePath != "" && poolUsageFlushedSeq < poolUsageWriteSeq
	poolUsageMu.Unlock()
	if !needFlush {
		return
	}
	persistPoolUsagePending()
}

// SchedulePoolUsagePersist schedules a coalesced out-of-lock background flush if dirty events exist.
func SchedulePoolUsagePersist() {
	poolUsageMu.Lock()
	if poolUsageLoaded && poolUsageDirty && poolUsagePath != "" && poolUsageFlushedSeq < poolUsageWriteSeq {
		schedulePoolUsagePersistLocked(false)
	}
	poolUsageMu.Unlock()
}

// ResetQuotaEstimateCaches clears in-memory usage events & calibration caches (used by tests).
// When called within the same active data directory (e.g. simulating a gateway restart),
// pending mutations are flushed before clearing in-memory state.
func ResetQuotaEstimateCaches() {
	wantPath := poolUsageFilePath()
	poolUsageMu.Lock()
	flushSameDir := poolUsageLoaded && poolUsageDirty && poolUsagePath != "" && poolUsagePath == wantPath && poolUsageFlushedSeq < poolUsageWriteSeq
	poolUsageMu.Unlock()
	if flushSameDir {
		FlushPoolUsage()
	}

	poolUsageWriterMu.Lock()
	poolUsageMu.Lock()
	if poolUsageDebounceTmr != nil {
		poolUsageDebounceTmr.Stop()
	}
	poolUsageTimerArmed = false
	poolUsageCacheGen++
	poolUsageWriteSeq = 0
	poolUsageFlushedSeq = 0
	poolUsageLoaded = false
	poolUsageDataDir = ""
	poolUsagePath = ""
	poolUsageState = poolUsageDiskState{}
	poolUsageHead = 0
	poolUsageSlotSeq = nil
	poolUsageNextSeq = 0
	poolUsageMinTS = 0
	poolUsageSeenRIDs = nil
	poolUsageLastFlush = time.Time{}
	poolUsageBoundEpoch = 0
	poolUsageBoundAcct = ""
	poolUsageDirty = false
	poolUsageMu.Unlock()
	poolUsageWriterMu.Unlock()

	quotaCalMu.Lock()
	quotaCalLoaded = false
	quotaCalPath = ""
	quotaCalEntries = nil
	quotaCalPendingResets = nil
	quotaCalMu.Unlock()
}

func normalizePoolAccountKey(acc *AccountQuota) string {
	if acc == nil {
		return ""
	}
	if email := strings.ToLower(strings.TrimSpace(acc.Email)); email != "" && email != poolUsageAccountUnknown {
		return email
	}
	if id := strings.ToLower(strings.TrimSpace(acc.ID)); id != "" && id != poolUsageAccountUnknown {
		return id
	}
	return ""
}

// PoolKeyForModel classifies a model display name / slug / enum into its Antigravity quota pool.
// Orchestrator (Argon) is explicitly routed to "gemini_main" so it never contaminates the standalone
// Gemini 4 Argon pool.
func PoolKeyForModel(rawModel string) string {
	rawTrim := strings.TrimSpace(rawModel)
	if rawTrim == "" || strings.EqualFold(rawTrim, "default") {
		return ""
	}
	rawLower := strings.ToLower(rawTrim)
	lower := rawLower
	if mapped, ok := knownModelDisplayNames[rawLower]; ok {
		lower = strings.ToLower(strings.TrimSpace(mapped))
	}
	if lower == "" || lower == "default" {
		return ""
	}
	if strings.Contains(lower, "claude") || strings.Contains(lower, "gpt") {
		return "claude"
	}
	if strings.Contains(lower, "orchestrator") || strings.Contains(rawLower, "orchestrator") {
		return "gemini_main"
	}
	if isArgonModelOrBucket(lower) || isArgonModelOrBucket(rawLower) {
		return "gemini_4_argon"
	}
	if strings.Contains(lower, "gemini") || strings.Contains(lower, "neon") ||
		strings.Contains(lower, "carbon") || strings.Contains(lower, "hydrogen") ||
		strings.Contains(lower, "flash") {
		return "gemini_main"
	}
	return ""
}

func poolUsageFilePath() string {
	dir := strings.TrimSpace(config.GetDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, poolUsageEventsFilename)
}

func quotaCalFilePath() string {
	dir := strings.TrimSpace(config.GetDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, quotaCalFilename)
}

func isTrustedPoolUsageResponseID(rid string) bool {
	return rid != "" && !strings.HasPrefix(rid, poolUsageUntrustedRIDPrefix)
}

func rebuildPoolUsageRingStateLocked() {
	n := len(poolUsageState.Events)
	poolUsageHead = 0
	poolUsageMinTS = 0
	if cap(poolUsageSlotSeq) < poolUsageMaxEvents {
		poolUsageSlotSeq = make([]uint64, n, poolUsageMaxEvents)
	} else {
		poolUsageSlotSeq = poolUsageSlotSeq[:n]
	}
	if poolUsageSeenRIDs == nil {
		poolUsageSeenRIDs = make(map[string]poolUsageRIDRef, n)
	} else {
		clear(poolUsageSeenRIDs)
	}
	for i := 0; i < n; i++ {
		ev := poolUsageState.Events[i]
		poolUsageNextSeq++
		seq := poolUsageNextSeq
		poolUsageSlotSeq[i] = seq
		if poolUsageMinTS == 0 || ev.TS < poolUsageMinTS {
			poolUsageMinTS = ev.TS
		}
		if ev.ResponseID != "" {
			poolUsageSeenRIDs[ev.ResponseID] = poolUsageRIDRef{slot: i, seq: seq}
		}
	}
}

func compactExpiredPoolUsageLocked(cutoff int64) bool {
	n := len(poolUsageState.Events)
	if n == 0 {
		poolUsageHead = 0
		poolUsageMinTS = 0
		return false
	}
	if poolUsageMinTS >= cutoff && n <= poolUsageMaxEvents {
		return false
	}

	newMinTS := int64(0)
	hasExpired := false
	for i := 0; i < n; i++ {
		ts := poolUsageState.Events[i].TS
		if ts < cutoff {
			hasExpired = true
			break
		}
		if newMinTS == 0 || ts < newMinTS {
			newMinTS = ts
		}
	}
	if !hasExpired && n <= poolUsageMaxEvents {
		poolUsageMinTS = newMinTS
		return false
	}

	ordered := make([]poolUsageEvent, 0, min(n, poolUsageMaxEvents))
	for i := 0; i < n; i++ {
		idx := (poolUsageHead + i) % n
		ev := poolUsageState.Events[idx]
		if ev.TS >= cutoff {
			ordered = append(ordered, ev)
		}
	}
	if len(ordered) > poolUsageMaxEvents {
		ordered = ordered[len(ordered)-poolUsageMaxEvents:]
	}
	// Reuse backing capacity when possible so no oversized slice allocation occurs.
	dst := poolUsageState.Events[:0]
	if cap(dst) < poolUsageMaxEvents {
		dst = make([]poolUsageEvent, 0, poolUsageMaxEvents)
	}
	dst = append(dst, ordered...)
	poolUsageState.Events = dst
	rebuildPoolUsageRingStateLocked()
	return true
}

func markPoolUsageMutatedLocked(immediate bool) {
	poolUsageDirty = true
	poolUsageWriteSeq++
	schedulePoolUsagePersistLocked(immediate)
}

func ensurePoolUsageLoadedLocked() {
	dir := strings.TrimSpace(config.GetDataDir())
	if poolUsageLoaded && dir == poolUsageDataDir {
		return
	}
	var want string
	if dir != "" {
		want = filepath.Join(dir, poolUsageEventsFilename)
	}
	if poolUsageDebounceTmr != nil {
		poolUsageDebounceTmr.Stop()
	}
	poolUsageTimerArmed = false
	poolUsageCacheGen++
	poolUsageWriteSeq = 0
	poolUsageFlushedSeq = 0
	poolUsageLoaded = true
	poolUsageDataDir = dir
	poolUsagePath = want
	poolUsageState = poolUsageDiskState{
		Version: poolUsageDiskVersion,
		Events:  make([]poolUsageEvent, 0, poolUsageMaxEvents),
	}
	poolUsageHead = 0
	poolUsageSlotSeq = make([]uint64, 0, poolUsageMaxEvents)
	poolUsageNextSeq = 0
	poolUsageMinTS = 0
	poolUsageSeenRIDs = make(map[string]poolUsageRIDRef)
	poolUsageBoundEpoch = 0
	poolUsageBoundAcct = ""
	poolUsageDirty = false
	if want == "" {
		return
	}
	raw, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var st poolUsageDiskState
	if err := json.Unmarshal(raw, &st); err != nil {
		return
	}
	cutoff := time.Now().Add(-poolUsageRetention).UnixMilli()
	capHint := len(st.Events)
	if capHint < poolUsageMaxEvents {
		capHint = poolUsageMaxEvents
	}
	kept := make([]poolUsageEvent, 0, capHint)
	seenIdx := make(map[string]int, len(st.Events))
	for _, ev := range st.Events {
		if ev.TS < cutoff || ev.Tokens <= 0 || ev.Pool == "" {
			continue
		}
		ev.ResponseID = strings.TrimSpace(ev.ResponseID)
		acct := strings.ToLower(strings.TrimSpace(ev.AccountKey))
		if acct == "" {
			// Legacy v1 events or pre-restart unbound events have unknown account attribution
			// and must never be claimed by a newly loaded/switched account.
			acct = poolUsageAccountUnknown
			ev.AccountEpoch = 0
		}
		ev.AccountKey = acct
		if ev.ResponseID != "" {
			if idx, dup := seenIdx[ev.ResponseID]; dup && idx >= 0 && idx < len(kept) {
				if kept[idx].AccountKey == poolUsageAccountUnknown &&
					acct != poolUsageAccountUnknown &&
					kept[idx].Pool == ev.Pool &&
					isTrustedPoolUsageResponseID(ev.ResponseID) {
					kept[idx].AccountKey = acct
					kept[idx].AccountEpoch = ev.AccountEpoch
				}
				continue
			}
			seenIdx[ev.ResponseID] = len(kept)
		}
		kept = append(kept, ev)
	}
	if len(kept) > poolUsageMaxEvents {
		trimmed := make([]poolUsageEvent, poolUsageMaxEvents)
		copy(trimmed, kept[len(kept)-poolUsageMaxEvents:])
		kept = trimmed
	}
	st.Version = poolUsageDiskVersion
	st.Events = kept
	poolUsageState = st
	rebuildPoolUsageRingStateLocked()
}

func onAccountEpochBumped(nextEpoch uint64) {
	poolUsageMu.Lock()
	if !poolUsageLoaded {
		poolUsageMu.Unlock()
		return
	}
	mutated := false
	for i := range poolUsageState.Events {
		if poolUsageState.Events[i].AccountKey == "" && poolUsageState.Events[i].AccountEpoch != nextEpoch {
			poolUsageState.Events[i].AccountKey = poolUsageAccountUnknown
			mutated = true
		}
	}
	poolUsageBoundEpoch = 0
	poolUsageBoundAcct = ""
	if mutated || poolUsageDirty {
		markPoolUsageMutatedLocked(true)
	}
	poolUsageMu.Unlock()
}

// UsageAttribution captures an atomic snapshot of the active AccountEpoch and bound account key
// at request initiation so late upstream responses cannot be charged to a newly switched account.
type UsageAttribution struct {
	AccountEpoch uint64
	AccountKey   string
	Captured     bool
}

// CaptureUsageAttribution atomically snapshots the active AccountEpoch and currently bound account
// key under poolUsageMu at the moment an upstream request starts.
func CaptureUsageAttribution() UsageAttribution {
	poolUsageMu.Lock()
	ensurePoolUsageLoadedLocked()
	ep := CurrentAccountEpoch()
	var acct string
	if poolUsageBoundEpoch == ep && poolUsageBoundAcct != "" {
		acct = poolUsageBoundAcct
	}
	poolUsageMu.Unlock()
	return UsageAttribution{
		AccountEpoch: ep,
		AccountKey:   acct,
		Captured:     true,
	}
}

// RecordPoolUsageEvent records a live timestamped token consumption event bound to the current
// active account (or active AccountEpoch until the epoch's account identity is bound).
func RecordPoolUsageEvent(ts time.Time, model string, input, cacheRead, output int64, responseID string) {
	recordPoolUsageEventInternal(ts, model, input, cacheRead, output, responseID, false, UsageAttribution{})
}

// RecordPoolUsageEventWithAttribution records a live token consumption event only if the current
// AccountEpoch and bound account key still match the UsageAttribution captured at request start.
func RecordPoolUsageEventWithAttribution(attr UsageAttribution, ts time.Time, model string, input, cacheRead, output int64, responseID string) {
	recordPoolUsageEventInternal(ts, model, input, cacheRead, output, responseID, false, attr)
}

// RecordHistoricalPoolUsageEvent records a backfilled transcript token usage event whose account
// ownership is unknown, ensuring historical transcript scans never attribute past usage to a newly switched account.
func RecordHistoricalPoolUsageEvent(ts time.Time, model string, input, cacheRead, output int64, responseID string) {
	recordPoolUsageEventInternal(ts, model, input, cacheRead, output, responseID, true, UsageAttribution{})
}

func recordPoolUsageEventInternal(ts time.Time, model string, input, cacheRead, output int64, responseID string, historical bool, attr UsageAttribution) {
	total := input + cacheRead + output
	if total <= 0 {
		return
	}
	pool := PoolKeyForModel(model)
	if pool == "" {
		return
	}
	now := time.Now()
	if ts.IsZero() {
		ts = now
	}
	tsMs := ts.UnixMilli()
	nowMs := now.UnixMilli()
	if tsMs > nowMs {
		nowMs = tsMs
	}
	cutoff := nowMs - int64(poolUsageRetention/time.Millisecond)
	rid := strings.TrimSpace(responseID)

	poolUsageMu.Lock()
	defer poolUsageMu.Unlock()
	ensurePoolUsageLoadedLocked()

	// Only scan/compact when at least one active event might have crossed the 8-day retention cutoff.
	if len(poolUsageState.Events) > 0 && poolUsageMinTS < cutoff {
		if compactExpiredPoolUsageLocked(cutoff) {
			markPoolUsageMutatedLocked(false)
		}
	}
	if tsMs < cutoff {
		return
	}

	var acctKey string
	var acctEpoch uint64
	if historical {
		acctKey = poolUsageAccountUnknown
		acctEpoch = 0
	} else {
		curEpoch := CurrentAccountEpoch()
		if attr.Captured {
			if attr.AccountEpoch != curEpoch {
				return
			}
			if attr.AccountKey != "" {
				if poolUsageBoundEpoch == curEpoch && poolUsageBoundAcct != "" && poolUsageBoundAcct != attr.AccountKey {
					return
				}
				acctKey = attr.AccountKey
			} else if poolUsageBoundEpoch == curEpoch && poolUsageBoundAcct != "" {
				acctKey = poolUsageBoundAcct
			}
			acctEpoch = attr.AccountEpoch
		} else {
			acctEpoch = curEpoch
			if poolUsageBoundEpoch == acctEpoch && poolUsageBoundAcct != "" {
				acctKey = poolUsageBoundAcct
			}
		}
	}

	if rid != "" {
		if ref, dup := poolUsageSeenRIDs[rid]; dup && ref.slot >= 0 && ref.slot < len(poolUsageState.Events) &&
			ref.slot < len(poolUsageSlotSeq) && poolUsageSlotSeq[ref.slot] == ref.seq &&
			poolUsageState.Events[ref.slot].ResponseID == rid {
			if !historical &&
				isTrustedPoolUsageResponseID(rid) &&
				poolUsageState.Events[ref.slot].AccountKey == poolUsageAccountUnknown &&
				poolUsageState.Events[ref.slot].Pool == pool {
				// Upgrade prior unattributed historical record in-place with live account/epoch evidence
				// without appending a duplicate event or double-counting tokens.
				poolUsageState.Events[ref.slot].AccountKey = acctKey
				poolUsageState.Events[ref.slot].AccountEpoch = acctEpoch
				evTS := poolUsageState.Events[ref.slot].TS
				if tsMs > 0 && (evTS <= 0 || tsMs < evTS) {
					evTS = tsMs
				}
				if poolUsageState.CoverageStartMs == 0 || evTS < poolUsageState.CoverageStartMs {
					poolUsageState.CoverageStartMs = evTS
				}
				markPoolUsageMutatedLocked(true)
			}
			return
		}
	}

	if !historical {
		if poolUsageState.CoverageStartMs == 0 || tsMs < poolUsageState.CoverageStartMs {
			poolUsageState.CoverageStartMs = tsMs
		}
	}

	newEv := poolUsageEvent{
		TS:           tsMs,
		Pool:         pool,
		Tokens:       total,
		ResponseID:   rid,
		AccountKey:   acctKey,
		AccountEpoch: acctEpoch,
	}
	poolUsageNextSeq++
	seq := poolUsageNextSeq
	var slot int
	if len(poolUsageState.Events) < poolUsageMaxEvents {
		slot = len(poolUsageState.Events)
		poolUsageState.Events = append(poolUsageState.Events, newEv)
		poolUsageSlotSeq = append(poolUsageSlotSeq, seq)
	} else {
		slot = poolUsageHead
		evict := poolUsageState.Events[slot]
		evictSeq := poolUsageSlotSeq[slot]
		if evict.ResponseID != "" {
			if ref, ok := poolUsageSeenRIDs[evict.ResponseID]; ok && ref.slot == slot && ref.seq == evictSeq {
				delete(poolUsageSeenRIDs, evict.ResponseID)
			}
		}
		poolUsageState.Events[slot] = newEv
		poolUsageSlotSeq[slot] = seq
		poolUsageHead = (slot + 1) % poolUsageMaxEvents
	}
	if poolUsageMinTS == 0 || tsMs < poolUsageMinTS {
		poolUsageMinTS = tsMs
	}
	if rid != "" {
		poolUsageSeenRIDs[rid] = poolUsageRIDRef{slot: slot, seq: seq}
	}

	markPoolUsageMutatedLocked(!historical)
}

func bindAndSnapshotPoolUsageEvents(acctKey string) (events []poolUsageEvent, acctCoverageStartMs int64) {
	poolUsageMu.Lock()
	ensurePoolUsageLoadedLocked()

	curEpoch := CurrentAccountEpoch()
	mutated := false
	if acctKey != "" && acctKey != poolUsageAccountUnknown {
		if poolUsageBoundEpoch != curEpoch || poolUsageBoundAcct == "" {
			// First account bound in curEpoch: retroactively bind any live events recorded earlier in curEpoch,
			// while sealing any leftover unbound events from older epochs as "unknown".
			poolUsageBoundEpoch = curEpoch
			poolUsageBoundAcct = acctKey
			for i := range poolUsageState.Events {
				if poolUsageState.Events[i].AccountKey == "" {
					if poolUsageState.Events[i].AccountEpoch == curEpoch {
						poolUsageState.Events[i].AccountKey = acctKey
					} else {
						poolUsageState.Events[i].AccountKey = poolUsageAccountUnknown
					}
					mutated = true
				}
			}
		} else if poolUsageBoundAcct != acctKey {
			// Account changed within the same epoch without BumpAccountEpoch: update active binding for
			// subsequent live events without re-attributing previously bound events.
			poolUsageBoundAcct = acctKey
		}
	}

	if mutated {
		markPoolUsageMutatedLocked(true)
	}

	events = exportChronologicalPoolUsageLocked()
	poolUsageMu.Unlock()

	for _, ev := range events {
		if acctKey != "" && acctKey != poolUsageAccountUnknown && ev.AccountKey == acctKey {
			if acctCoverageStartMs == 0 || ev.TS < acctCoverageStartMs {
				acctCoverageStartMs = ev.TS
			}
		}
	}
	return events, acctCoverageStartMs
}

func ensureQuotaCalLoadedLocked() {
	want := quotaCalFilePath()
	if quotaCalLoaded && quotaCalPath == want {
		return
	}
	quotaCalLoaded = true
	quotaCalPath = want
	quotaCalEntries = make(map[string]bucketCalibrationEntry)
	if want == "" {
		return
	}
	raw, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var st quotaCalibrationDiskState
	if err := json.Unmarshal(raw, &st); err != nil || st.Entries == nil {
		return
	}
	quotaCalEntries = st.Entries
}

func saveQuotaCalLocked() {
	if quotaCalPath == "" {
		return
	}
	b, err := json.Marshal(quotaCalibrationDiskState{
		Version: 1,
		Entries: quotaCalEntries,
	})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(quotaCalPath), 0o700)
	_ = writeFileAtomic0600(quotaCalPath, b)
}

func parseQuotaResetTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ApplyQuotaTokenEstimates computes estimated cycle-used and remaining tokens for the current account's
// quota buckets using observed pool token consumption and calibrated total pool capacity, updating
// persisted calibration state on disk.
func ApplyQuotaTokenEstimates(resp *CockpitQuotaResponse, now time.Time) {
	applyQuotaTokenEstimates(resp, now, true)
}

// ApplyQuotaTokenEstimatesReadOnly computes display token estimates from existing calibration state
// without mutating or persisting quota_calibration.json (used for non-live Cockpit fallback snapshots).
func ApplyQuotaTokenEstimatesReadOnly(resp *CockpitQuotaResponse, now time.Time) {
	applyQuotaTokenEstimates(resp, now, false)
}

func applyQuotaTokenEstimates(resp *CockpitQuotaResponse, now time.Time, allowPersist bool) {
	if resp == nil || resp.CurrentAccount == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	acc := resp.CurrentAccount
	if allowPersist && acc.SubscriptionTier != "" {
		SetLastKnownSubscriptionTier(acc.SubscriptionTier)
	}
	acctKey := normalizePoolAccountKey(acc)
	calAcctKey := acctKey
	if calAcctKey == "" {
		calAcctKey = "current"
	}

	events, coverageStartMs := bindAndSnapshotPoolUsageEvents(acctKey)
	isUltra := strings.Contains(strings.ToUpper(acc.SubscriptionTier), "ULTRA")

	type bucketSpec struct {
		key       string
		pool      string
		windowDur time.Duration
		calTTL    time.Duration
		metric    **QuotaMetric
	}
	argonDur := 168 * time.Hour
	if isUltra {
		argonDur = 5 * time.Hour
	}

	specs := []bucketSpec{
		{key: "gemini_5h", pool: "gemini_main", windowDur: 5 * time.Hour, calTTL: quotaCalTTL5h, metric: &acc.Gemini5h},
		{key: "gemini_weekly", pool: "gemini_main", windowDur: 168 * time.Hour, calTTL: quotaCalTTLWeekly, metric: &acc.GeminiWeekly},
		{key: "claude_5h", pool: "claude", windowDur: 5 * time.Hour, calTTL: quotaCalTTL5h, metric: &acc.Claude5h},
		{key: "claude_weekly", pool: "claude", windowDur: 168 * time.Hour, calTTL: quotaCalTTLWeekly, metric: &acc.ClaudeWeekly},
		{key: "gemini_4_argon", pool: "gemini_4_argon", windowDur: argonDur, calTTL: quotaCalTTLWeekly, metric: &acc.Gemini4Argon},
	}

	nowMs := now.UnixMilli()
	calDirty := false

	quotaCalMu.Lock()
	ensureQuotaCalLoadedLocked()

	for _, sp := range specs {
		m := *sp.metric
		if m == nil || m.IsPlaceholder {
			continue
		}
		// Copy metric so shared cache pointers are never mutated in place.
		cp := *m
		frac := cp.RemainingFraction
		if frac == 0 && cp.RemainingPercent > 0 {
			frac = cp.RemainingPercent / 100.0
		}
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}

		resetAt, hasReset := parseQuotaResetTime(cp.ResetTime)
		var resetMs int64
		var cycleStartMs int64
		if hasReset {
			resetMs = resetAt.UnixMilli()
			if resetMs > nowMs && time.Duration(resetMs-nowMs)*time.Millisecond <= sp.windowDur+5*time.Minute {
				cycleStartMs = resetAt.Add(-sp.windowDur).UnixMilli()
			}
		}
		if cycleStartMs == 0 {
			cycleStartMs = now.Add(-sp.windowDur).UnixMilli()
		}

		calKey := calAcctKey + "|" + sp.key
		prev, hasPrev := quotaCalEntries[calKey]
		bucketAllowPersist := allowPersist && !m.IsCachedFallback

		resetShifted := hasReset && hasPrev && prev.LastResetMs > 0 && (resetMs-prev.LastResetMs) > int64(10*time.Minute/time.Millisecond)
		// Guard weekly calibration against transient upstream shard flaps (e.g. a 5m cached 100% + future resetTime
		// that rolls back to the original cycle): require early forward weekly reset shifts to persist across the
		// language_server cache TTL (~6m) before committing LastResetMs / FullStartResetMs.
		earlyWeeklyShiftPending := false
		if bucketAllowPersist && sp.windowDur >= 24*time.Hour && resetShifted && nowMs < prev.LastResetMs-int64(2*time.Hour/time.Millisecond) {
			if quotaCalPendingResets == nil {
				quotaCalPendingResets = make(map[string]pendingCalReset)
			}
			pend, hasPend := quotaCalPendingResets[calKey]
			samePending := hasPend && math.Abs(float64(pend.resetMs-resetMs)) <= float64(2*time.Minute/time.Millisecond)
			if !samePending {
				quotaCalPendingResets[calKey] = pendingCalReset{resetMs: resetMs, firstSeenMs: nowMs}
				earlyWeeklyShiftPending = true
			} else if nowMs-pend.firstSeenMs < int64(quotaCalEarlyResetConfirmDur/time.Millisecond) {
				earlyWeeklyShiftPending = true
			} else {
				delete(quotaCalPendingResets, calKey)
			}
		} else if quotaCalPendingResets != nil {
			delete(quotaCalPendingResets, calKey)
		}
		if earlyWeeklyShiftPending {
			bucketAllowPersist = false
		}

		jumpedUp := hasPrev && (frac-prev.LastFraction) >= 0.04
		isNewCycle := resetShifted || jumpedUp

		// Self-heal if a prior unconfirmed future resetTime polluted FullStartResetMs and later rolled back.
		prevFullStart := prev.FullStartResetMs
		prevObservedFromStart := prev.ObservedFromStart
		if hasReset && prevFullStart > resetMs+int64(10*time.Minute/time.Millisecond) {
			prevFullStart = 0
			prevObservedFromStart = false
		}

		prevSameFullCycle := !isNewCycle && prevObservedFromStart &&
			(!hasReset || prevFullStart == resetMs)
		curObservedFull := hasReset && ((isNewCycle && !earlyWeeklyShiftPending) || (!hasPrev && frac >= 0.98) || prevSameFullCycle)
		observedFromStart := prevSameFullCycle || curObservedFull

		hasCollectorCoverage := hasReset && coverageStartMs > 0 && coverageStartMs <= cycleStartMs+int64(5*time.Minute/time.Millisecond)
		hasFullCoverage := hasReset && (observedFromStart || hasCollectorCoverage)

		var cycleUsed int64
		if acctKey != "" && acctKey != poolUsageAccountUnknown {
			for _, ev := range events {
				if ev.AccountKey == acctKey && ev.Pool == sp.pool && ev.TS >= cycleStartMs && ev.TS <= nowMs+60000 {
					cycleUsed += ev.Tokens
				}
			}
		}
		cp.EstCycleUsedTokens = cycleUsed

		nextEntry := prev
		nextEntry.FullStartResetMs = prevFullStart
		nextEntry.ObservedFromStart = prevObservedFromStart
		nextEntry.LastFraction = frac
		if hasReset {
			nextEntry.LastResetMs = resetMs
		}
		nextEntry.ObservedFromStart = observedFromStart
		if observedFromStart && hasReset {
			nextEntry.FullStartResetMs = resetMs
		}

		usedFrac := 1.0 - frac
		if bucketAllowPersist && hasFullCoverage && usedFrac >= quotaMinUsedFracForCal && cycleUsed > 0 {
			estTotal := int64(math.Round(float64(cycleUsed) / usedFrac))
			if estTotal > 0 {
				// Blend gently with prior calibration if available to dampen single-step jitter.
				if prev.CalibratedTotalToks > 0 && prev.CalibratedAtMs > 0 && time.Duration(nowMs-prev.CalibratedAtMs)*time.Millisecond <= sp.calTTL {
					estTotal = int64(math.Round(float64(estTotal)*0.65 + float64(prev.CalibratedTotalToks)*0.35))
				}
				estRem := int64(math.Round(float64(estTotal) * frac))
				cp.EstTotalTokens = estTotal
				cp.EstRemainingTokens = estRem
				cp.EstReliable = true

				nextEntry.CalibratedTotalToks = estTotal
				nextEntry.CalibratedAtMs = nowMs
				nextEntry.CalibratedSampleCnt++
			}
		} else if prev.CalibratedTotalToks > 0 && prev.CalibratedAtMs > 0 && time.Duration(nowMs-prev.CalibratedAtMs)*time.Millisecond <= sp.calTTL {
			estTotal := prev.CalibratedTotalToks
			estRem := int64(math.Round(float64(estTotal) * frac))
			cp.EstTotalTokens = estTotal
			cp.EstRemainingTokens = estRem
			cp.EstReliable = true
		}

		if bucketAllowPersist && (nextEntry != prev || !hasPrev) {
			quotaCalEntries[calKey] = nextEntry
			calDirty = true
		}
		*sp.metric = &cp
	}

	if allowPersist && calDirty {
		saveQuotaCalLocked()
	}
	quotaCalMu.Unlock()

	// Keep resp.Accounts in sync with updated resp.CurrentAccount without sharing metric pointers.
	for i := range resp.Accounts {
		if resp.Accounts[i].ID == acc.ID || (acc.Email != "" && strings.EqualFold(resp.Accounts[i].Email, acc.Email)) {
			resp.Accounts[i] = cloneAccountQuota(*acc)
		}
	}
}
