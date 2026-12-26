package cockpit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestReview23R3B4_Q03_FixedSlotRingBufferSteadyStateAllocAndSemantics(t *testing.T) {
	dir := isolateReviewQ02Q03Env(t)
	now := time.Now().UTC().Truncate(time.Second)
	futureReset := now.Add(3 * time.Hour).Format(time.RFC3339)

	makeResp := func(id, email string) *CockpitQuotaResponse {
		cur := AccountQuota{
			ID:               id,
			Email:            email,
			SubscriptionTier: "PRO",
			IsCurrent:        true,
			UpdatedAt:        now.UnixMilli(),
			Gemini5h: &QuotaMetric{
				RemainingFraction: 0.6,
				RemainingPercent:  60,
				ResetTime:         futureReset,
			},
		}
		return &CockpitQuotaResponse{
			CockpitInstalled: true,
			CurrentAccount:   &cur,
			Accounts:         []AccountQuota{cur},
		}
	}

	// 1) Fill 8,000 events including an out-of-order historical expired event (>8d old) and verify exact ring rollover + dedup map cleanup.
	RecordHistoricalPoolUsageEvent(now.Add(-9*24*time.Hour), "gemini-4-carbon", 999, 0, 0, "expired-out-of-order")
	for i := 0; i < poolUsageMaxEvents; i++ {
		ts := now.Add(-time.Duration((poolUsageMaxEvents-i)%3600) * time.Second) // non-monotonic timestamps inside retention window
		RecordHistoricalPoolUsageEvent(ts, "gemini-4-carbon", 10, 0, 0, fmt.Sprintf("rid-%d", i))
	}

	// Measure steady-state allocations at full 8,000 capacity over 200 rollover inserts!
	var steadySeq int64 = 100000
	allocsPerInsert := testing.AllocsPerRun(200, func() {
		// Use deterministic rolling IDs outside 0..7999 so every call exercises full-capacity eviction + map insert/delete.
		steadySeq++
		RecordHistoricalPoolUsageEvent(now, "gemini-4-carbon", 10, 0, 0, "steady-"+strconv.FormatInt(steadySeq, 10))
	})
	// AllocsPerRun measures allocation count (must NOT rebuild 8000-element slice + 8000-entry map, which took >=50 allocs/op!).
	if allocsPerInsert > 6 {
		t.Fatalf("Q03 steady-state full-capacity insert performed %.1f allocs/op (want <= 6, O(1) slot overwrite without slice/map rebuild)", allocsPerInsert)
	}

	// Also assert exact heap bytes/op at full 8,000 capacity via testing.Benchmark (< 10 KiB/op required; target < 1 KiB/op).
	bm := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			RecordHistoricalPoolUsageEvent(now, "gemini-4-carbon", 10, 0, 0, fmt.Sprintf("bm-full-%d", i))
		}
	})
	if gotBytes := bm.AllocedBytesPerOp(); gotBytes >= 10*1024 {
		t.Fatalf("Q03 steady-state 8,000-capacity AllocedBytesPerOp = %d B/op (%d allocs/op), want < 10240 B/op",
			gotBytes, bm.AllocsPerOp())
	}

	// 2) Verify evicted older RID is deleted from poolUsageSeenRIDs while latest 8,000 RIDs remain deduplicated,
	//    and historical->live upgrade, live->historical dedup, AccountEpoch isolation, and disk persistence reload all hold!
	isolateReviewQ02Q03Env(t)
	_ = dir
	reloadDir := isolateReviewQ02Q03Env(t)

	respA := makeResp("acc-a", "a@example.invalid")
	ApplyQuotaTokenEstimatesReadOnly(respA, now)

	// Fill 8,000 historical events [fill-0 .. fill-7999], then push 5 new events to evict fill-0..fill-4.
	for i := 0; i < poolUsageMaxEvents; i++ {
		RecordHistoricalPoolUsageEvent(now.Add(-30*time.Minute), "gemini-4-carbon", 1, 0, 0, fmt.Sprintf("fill-%d", i))
	}
	// Historical-first -> live upgrade on fill-7999 (still in ring!) must upgrade attribution to acc-a without adding a duplicate event.
	RecordPoolUsageEvent(now.Add(-30*time.Minute), "gemini-4-carbon", 1, 0, 0, "fill-7999")
	// Live-first -> historical duplicate on live-only-1 (evicts fill-0) must count once (500 tokens) for acc-a.
	RecordPoolUsageEvent(now.Add(-20*time.Minute), "gemini-4-carbon", 500, 0, 0, "live-only-1")
	RecordHistoricalPoolUsageEvent(now.Add(-20*time.Minute), "gemini-4-carbon", 500, 0, 0, "live-only-1")

	ApplyQuotaTokenEstimatesReadOnly(respA, now)
	if got := respA.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 501 {
		t.Fatalf("Q03 account A EstCycleUsedTokens = %d, want 501 (1 upgraded + 500 live deduplicated)", got)
	}

	// Evicted fill-0 must no longer sit in poolUsageSeenRIDs, so re-recording fill-0 as live now adds +200 tokens cleanly.
	RecordPoolUsageEvent(now.Add(-10*time.Minute), "gemini-4-carbon", 200, 0, 0, "fill-0")
	ApplyQuotaTokenEstimatesReadOnly(respA, now)
	if got := respA.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 701 {
		t.Fatalf("Q03 re-inserting evicted fill-0 should count +200 -> 701, got %d", got)
	}

	// Switch account epoch to B -> B must see 0 tokens from A's epoch!
	BumpAccountEpoch()
	respB := makeResp("acc-b", "b@example.invalid")
	ApplyQuotaTokenEstimatesReadOnly(respB, now)
	if got := respB.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 0 {
		t.Fatalf("Q03 account B EstCycleUsedTokens = %d, want 0", got)
	}

	// Flush to disk, verify JSON schema compatibility, reset in-memory caches, and reload for A -> still exact 701 without re-doubling!
	FlushPoolUsage()
	rawDisk, err := os.ReadFile(filepath.Join(reloadDir, poolUsageEventsFilename))
	if err != nil {
		t.Fatalf("read persisted pool usage JSON: %v", err)
	}
	var disk poolUsageDiskState
	if err := json.Unmarshal(rawDisk, &disk); err != nil {
		t.Fatalf("unmarshal persisted pool usage JSON: %v", err)
	}
	if disk.Version != poolUsageDiskVersion || len(disk.Events) != poolUsageMaxEvents {
		t.Fatalf("persisted version=%d len=%d, want version=%d len=%d",
			disk.Version, len(disk.Events), poolUsageDiskVersion, poolUsageMaxEvents)
	}

	ResetQuotaEstimateCaches()
	BumpAccountEpoch()
	respAReloaded := makeResp("acc-a", "a@example.invalid")
	ApplyQuotaTokenEstimatesReadOnly(respAReloaded, now)
	// Duplicate historical replay after restart must still be deduplicated!
	RecordHistoricalPoolUsageEvent(now.Add(-20*time.Minute), "gemini-4-carbon", 500, 0, 0, "live-only-1")
	ApplyQuotaTokenEstimatesReadOnly(respAReloaded, now)
	if got := respAReloaded.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 701 {
		t.Fatalf("Q03 after restart + historical replay account A EstCycleUsedTokens = %d, want 701", got)
	}
}
