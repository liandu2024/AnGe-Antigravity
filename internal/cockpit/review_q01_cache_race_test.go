package cockpit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestQ01_FallbackResponseDoesNotShareOrMutateCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, legacyAccountsIndexName), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()
	ResetQuotaEstimateCaches()
	// Drain pending asynchronous writes before t.Setenv and t.TempDir are unwound.
	t.Cleanup(ResetQuotaEstimateCaches)

	origGem5h := &QuotaMetric{RemainingFraction: 0.5, RemainingPercent: 50, ResetTime: "2026-12-22T12:00:00Z", ResetFriendly: "2h"}
	origClaude5h := &QuotaMetric{RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: "2026-12-22T12:00:00Z", ResetFriendly: "2h"}
	origGemW := &QuotaMetric{RemainingFraction: 0.7, RemainingPercent: 70, ResetTime: "2026-12-25T12:00:00Z", ResetFriendly: "3d"}
	origClaudeW := &QuotaMetric{RemainingFraction: 0.9, RemainingPercent: 90, ResetTime: "2026-12-25T12:00:00Z", ResetFriendly: "3d"}
	origArgon := &QuotaMetric{RemainingFraction: 0.6, RemainingPercent: 60, ResetTime: "2026-12-25T12:00:00Z", ResetFriendly: "3d"}

	cachedCur := &AccountQuota{
		ID:               "acc-cur",
		Email:            "cur@example.invalid",
		Name:             "Current",
		SubscriptionTier: "PRO",
		IsCurrent:        true,
		Gemini5h:         origGem5h,
		GeminiWeekly:     origGemW,
		Claude5h:         origClaude5h,
		ClaudeWeekly:     origClaudeW,
		Gemini4Argon:     origArgon,
		BankedResets: []BankedQuotaReset{
			{ResetID: "r1", Claimable: true, RemainingCount: 2, BucketIDs: []string{"gemini-5h"}},
		},
		ModelAvailabilities: []ModelAvailability{
			{ModelID: "gemini-4-carbon", State: "AVAILABLE", Explanation: "ok"},
		},
	}
	backupGem5h := &QuotaMetric{RemainingFraction: 0.4, RemainingPercent: 40}
	cachedSnapshot := &CockpitQuotaResponse{
		CurrentAccount: cachedCur,
		Accounts: []AccountQuota{
			*cachedCur,
			{
				ID:               "acc-bak",
				Email:            "bak@example.invalid",
				SubscriptionTier: "PRO",
				Gemini5h:         backupGem5h,
				BankedResets:     []BankedQuotaReset{{ResetID: "rb", RemainingCount: 1, BucketIDs: []string{"3p-5h"}}},
			},
		},
		UpdatedAt: 1700000000000,
	}
	if !writeQuotaCacheIfEpoch("", CurrentAccountEpoch(), cachedSnapshot, time.Minute) {
		t.Fatal("failed to seed quota cache")
	}

	first, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatalf("first BuildQuotaResponse: %v", err)
	}
	if first.CurrentAccount == cachedCur {
		t.Fatalf("fallback response shares cached CurrentAccount pointer")
	}
	if first.CurrentAccount.Gemini5h == origGem5h {
		t.Fatalf("fallback response shares cached Gemini5h metric pointer")
	}
	if len(first.Accounts) != 2 || first.Accounts[1].Gemini5h == backupGem5h {
		t.Fatalf("fallback response shares backup account Gemini5h metric pointer")
	}

	// Record usage after first response; second BuildQuotaResponse must NOT mutate first or cachedCur.
	now := time.Now()
	RecordPoolUsageEvent(now, "gemini-4-carbon", 12345, 0, 0, "rid-q01-1")
	firstTokensBefore := first.CurrentAccount.Gemini5h.EstCycleUsedTokens

	second, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatalf("second BuildQuotaResponse: %v", err)
	}
	if first.CurrentAccount.Gemini5h.EstCycleUsedTokens != firstTokensBefore {
		t.Fatalf("second BuildQuotaResponse mutated first response: got %d, want %d",
			first.CurrentAccount.Gemini5h.EstCycleUsedTokens, firstTokensBefore)
	}
	if cachedCur.Gemini5h != origGem5h || origGem5h.EstCycleUsedTokens != 0 {
		t.Fatalf("cached snapshot was mutated in place: cachedCur.Gemini5h=%p orig=%p tokens=%d",
			cachedCur.Gemini5h, origGem5h, origGem5h.EstCycleUsedTokens)
	}
	if second.CurrentAccount.Gemini5h.EstCycleUsedTokens != 12345 {
		t.Fatalf("expected second response to reflect 12345 tokens, got %d", second.CurrentAccount.Gemini5h.EstCycleUsedTokens)
	}

	// Mutating nested slices in `first` must not affect `second` or `cachedCur`.
	first.CurrentAccount.BankedResets[0].DisplayLabel = "mutated-label"
	first.CurrentAccount.BankedResets[0].BucketIDs[0] = "mutated-bucket"
	first.CurrentAccount.ModelAvailabilities[0].Explanation = "mutated-exp"
	if second.CurrentAccount.BankedResets[0].DisplayLabel == "mutated-label" ||
		second.CurrentAccount.BankedResets[0].BucketIDs[0] == "mutated-bucket" ||
		second.CurrentAccount.ModelAvailabilities[0].Explanation == "mutated-exp" {
		t.Fatalf("mutating first response leaked into second response via shared slice backing array")
	}

	// Partial live overlay (live summary missing weekly buckets -> markCachedFallback) must also leave cache untouched.
	partialLive := &AccountQuota{
		ID:               "live:cur@example.invalid",
		Email:            "cur@example.invalid",
		SubscriptionTier: "PRO",
		Gemini5h:         &QuotaMetric{RemainingFraction: 0.25, RemainingPercent: 25},
		UpdatedAt:        now.UnixMilli(),
	}
	if !writeQuotaCacheIfEpoch("cur@example.invalid", CurrentAccountEpoch(), cachedSnapshot, time.Minute) {
		t.Fatal("failed to seed email quota cache")
	}
	third, err := BuildQuotaResponse(partialLive, "cur@example.invalid")
	if err != nil {
		t.Fatalf("partial live BuildQuotaResponse: %v", err)
	}
	if !third.CurrentAccount.GeminiWeekly.IsStale || origGemW.IsStale {
		t.Fatalf("expected stale fallback flag on third response only, third=%v orig=%v",
			third.CurrentAccount.GeminiWeekly.IsStale, origGemW.IsStale)
	}
}

func TestQ01_ConcurrentBuildAndMarshalFallbackRace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, legacyAccountsIndexName), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()
	ResetQuotaEstimateCaches()
	// Drain pending asynchronous writes before t.Setenv and t.TempDir are unwound.
	t.Cleanup(ResetQuotaEstimateCaches)

	acc := &AccountQuota{
		ID:        "mock",
		Email:     "race@example.invalid",
		IsCurrent: true,
		Gemini5h:  &QuotaMetric{RemainingFraction: 0.5, RemainingPercent: 50},
		Claude5h:  &QuotaMetric{RemainingFraction: 0.75, RemainingPercent: 75},
	}
	seed := &CockpitQuotaResponse{
		CurrentAccount: acc,
		Accounts:       []AccountQuota{*acc},
	}
	if !writeQuotaCacheIfEpoch("", CurrentAccountEpoch(), seed, time.Minute) {
		t.Fatal("failed to seed quota cache")
	}
	a, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.CurrentAccount == acc {
		t.Fatalf("fallback shares cached CurrentAccount pointer")
	}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 80; i++ {
			if _, err := json.Marshal(a); err != nil {
				t.Errorf("marshal initial response: %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 80; i++ {
			resp, err := BuildQuotaResponse(nil, "")
			if err != nil {
				t.Errorf("BuildQuotaResponse: %v", err)
				return
			}
			if _, err := json.Marshal(resp); err != nil {
				t.Errorf("marshal concurrent response: %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 80; i++ {
			q, err := GetQuotas()
			if err != nil {
				t.Errorf("GetQuotas: %v", err)
				return
			}
			if _, err := json.Marshal(q); err != nil {
				t.Errorf("marshal GetQuotas: %v", err)
				return
			}
		}
	}()
	wg.Wait()
}
