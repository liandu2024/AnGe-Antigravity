package cockpit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReview23_Q01_SelectCandidateAndQuotaSnapshotDeepCopyIsolation(t *testing.T) {
	dir := isolateReviewQ02Q03Env(t)

	now := time.Now().UTC().Truncate(time.Second)
	futureReset := now.Add(2 * time.Hour).Format(time.RFC3339)

	origBackupMetric := &QuotaMetric{
		RemainingFraction: 0.75,
		RemainingPercent:  75,
		ResetTime:         futureReset,
	}
	cur := &AccountQuota{
		ID:        "cur-a",
		Email:     "a@example.invalid",
		IsCurrent: true,
		UpdatedAt: now.UnixMilli(),
		Gemini5h: &QuotaMetric{
			RemainingFraction: 0.10,
			RemainingPercent:  10,
			ResetTime:         futureReset,
		},
	}
	resp := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   cur,
		UpdatedAt:        now.UnixMilli(),
		Accounts: []AccountQuota{
			cloneAccountQuota(*cur),
			{
				ID:               "bak-b",
				Email:            "b@example.invalid",
				SubscriptionTier: "PRO",
				UpdatedAt:        now.UnixMilli(),
				Gemini5h:         origBackupMetric,
				BankedResets: []BankedQuotaReset{
					{ResetID: "br-1", Claimable: true, RemainingCount: 1, BucketIDs: []string{"gemini-5h"}},
				},
				ModelAvailabilities: []ModelAvailability{
					{ModelID: "gemini-4-carbon", State: "AVAILABLE"},
				},
			},
		},
	}

	cfg := DefaultAutoSwitchConfig()
	cfg.Enabled = true
	cfg.TargetBucket = AutoSwitchBucketGemini5h
	cfg.ThresholdPercent = 20

	chosen, rem := selectAutoSwitchCandidate(resp, cfg, 10)
	if chosen == nil || chosen.ID != "bak-b" || rem != 75 {
		t.Fatalf("expected bak-b (75%%), got %+v (%.1f%%)", chosen, rem)
	}
	if chosen.Gemini5h == origBackupMetric {
		t.Fatalf("Q01 violation: selectAutoSwitchCandidate returned shared QuotaMetric pointer")
	}
	chosen.Gemini5h.RemainingPercent = 12
	chosen.BankedResets[0].BucketIDs[0] = "mutated"
	chosen.ModelAvailabilities[0].State = "EXHAUSTED"
	if resp.Accounts[1].Gemini5h.RemainingPercent != 75 ||
		resp.Accounts[1].BankedResets[0].BucketIDs[0] != "gemini-5h" ||
		resp.Accounts[1].ModelAvailabilities[0].State != "AVAILABLE" {
		t.Fatalf("Q01 violation: mutating chosen candidate leaked into source snapshot: %+v", resp.Accounts[1])
	}

	// Verify GetQuotas cold cache miss also returns independent pointers between CurrentAccount and Accounts[0].
	indexJSON := `{"current_account_id":"cur-a","accounts":[{"id":"cur-a","email":"a@example.invalid","name":"A"}]}`
	if err := os.WriteFile(filepath.Join(dir, legacyAccountsIndexName), []byte(indexJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()
	coldResp, err := GetQuotas("a@example.invalid")
	if err != nil {
		t.Fatalf("GetQuotas cold miss: %v", err)
	}
	if coldResp.CurrentAccount == nil || len(coldResp.Accounts) != 1 ||
		coldResp.CurrentAccount.Gemini5h == coldResp.Accounts[0].Gemini5h {
		t.Fatalf("Q01 violation: GetQuotas cold miss shared CurrentAccount and Accounts[0] Gemini5h pointer")
	}

	// Concurrent selection + token estimation race check on shared snapshot copies.
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				snap := cloneQuotaResponse(resp)
				ApplyQuotaTokenEstimatesReadOnly(snap, now)
				c, _ := selectAutoSwitchCandidate(snap, cfg, 10)
				if c == nil || c.ID != "bak-b" {
					t.Errorf("worker %d iter %d unexpected candidate: %+v", id, i, c)
					return
				}
				c.Gemini5h.EstCycleUsedTokens = int64(i + 1)
			}
		}(g)
	}
	wg.Wait()
}

func TestReview23_Q02_FreshnessValidationOnDemandRefreshAndNoCandidates(t *testing.T) {
	isolateReviewQ02Q03Env(t)

	now := time.Now().UTC().Truncate(time.Second)
	futureReset := now.Add(time.Hour).Format(time.RFC3339)

	// 1. Exact second-review probe: 30d old 90% account with 29d old ResetTime must lose to fresh 70% account.
	cur := &AccountQuota{
		ID:        "A",
		Email:     "a@example.invalid",
		IsCurrent: true,
		UpdatedAt: now.UnixMilli(),
		Gemini5h: &QuotaMetric{
			RemainingFraction: 0.25,
			RemainingPercent:  25,
			ResetTime:         futureReset,
		},
	}
	resp := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   cur,
		Accounts: []AccountQuota{
			cloneAccountQuota(*cur),
			{
				ID:        "expired",
				Email:     "expired@example.invalid",
				UpdatedAt: now.Add(-30 * 24 * time.Hour).UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  90,
					RemainingFraction: 0.9,
					ResetTime:         now.Add(-29 * 24 * time.Hour).Format(time.RFC3339),
				},
			},
			{
				ID:        "already-reset",
				Email:     "reset@example.invalid",
				UpdatedAt: now.Add(-2 * time.Minute).UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  95,
					RemainingFraction: 0.95,
					ResetTime:         now.Add(-1 * time.Minute).Format(time.RFC3339),
				},
			},
			{
				ID:        "missing-updated-at",
				Email:     "noupdate@example.invalid",
				UpdatedAt: 0,
				Gemini5h: &QuotaMetric{
					RemainingPercent:  92,
					RemainingFraction: 0.92,
					ResetTime:         futureReset,
				},
			},
			{
				ID:        "missing-reset-time",
				Email:     "noreset@example.invalid",
				UpdatedAt: now.UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  91,
					RemainingFraction: 0.91,
					ResetTime:         "",
				},
			},
			{
				ID:        "stale-updated-at",
				Email:     "old@example.invalid",
				UpdatedAt: now.Add(-2 * time.Hour).UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  89,
					RemainingFraction: 0.89,
					ResetTime:         futureReset,
				},
			},
			{
				ID:          "forbidden-fresh",
				Email:       "forbidden@example.invalid",
				IsForbidden: true,
				UpdatedAt:   now.UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  98,
					RemainingFraction: 0.98,
					ResetTime:         futureReset,
				},
			},
			{
				ID:        "disabled-fresh",
				Email:     "disabled@example.invalid",
				Disabled:  true,
				UpdatedAt: now.UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  99,
					RemainingFraction: 0.99,
					ResetTime:         futureReset,
				},
			},
			{
				ID:        "placeholder-fresh",
				Email:     "ph@example.invalid",
				UpdatedAt: now.UnixMilli(),
				Gemini5h:  placeholderReadyMetric(),
			},
			{
				ID:        "fresh",
				Email:     "fresh@example.invalid",
				UpdatedAt: now.UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  70,
					RemainingFraction: 0.7,
					ResetTime:         futureReset,
				},
			},
		},
	}

	cfg := DefaultAutoSwitchConfig()
	cfg.Enabled = true
	cfg.TargetBucket = AutoSwitchBucketGemini5h
	cfg.ThresholdPercent = 30

	chosen, remPct := selectAutoSwitchCandidate(resp, cfg, 25)
	if chosen == nil || chosen.ID != "fresh" || remPct != 70 {
		gotID := "<nil>"
		if chosen != nil {
			gotID = chosen.ID
		}
		t.Fatalf("Q02 expected fresh (70%%), got %s (%.1f%%)", gotID, remPct)
	}

	// 2. When RefreshAccount succeeds on an expired candidate and returns fresh 88% quota, it becomes eligible;
	// when RefreshAccount fails or returns still-expired data, it is skipped.
	refreshedCalls := make(map[string]int)
	chosenAfterRefresh, remAfterRefresh := selectAutoSwitchCandidateAt(resp, cfg, 25, now, func(accountID string) (*AccountQuota, error) {
		refreshedCalls[accountID]++
		if accountID == "expired" {
			return &AccountQuota{
				ID:        "expired",
				Email:     "expired@example.invalid",
				UpdatedAt: now.UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  88,
					RemainingFraction: 0.88,
					ResetTime:         now.Add(4 * time.Hour).Format(time.RFC3339),
				},
			}, nil
		}
		return nil, errors.New("offline")
	})
	if chosenAfterRefresh == nil || chosenAfterRefresh.ID != "expired" || remAfterRefresh != 88 {
		t.Fatalf("expected refreshed candidate 'expired' (88%%), got %+v (%.1f%%)", chosenAfterRefresh, remAfterRefresh)
	}
	if refreshedCalls["disabled-fresh"] != 0 || refreshedCalls["forbidden-fresh"] != 0 {
		t.Fatalf("disabled/forbidden accounts must not be probed by RefreshAccount: %+v", refreshedCalls)
	}

	// 3. EvaluateAutoSwitch: current account expired/stale -> refresh first;
	//    (a) refresh fails -> stays watching (current_quota_stale), zero switch;
	//    (b) refresh confirms current cycle reset to 95% -> stays watching, zero switch;
	//    (c) refresh confirms current cycle genuinely at 10% AND all candidates fail refresh -> no_candidates;
	//    (d) candidate refresh succeeds -> switches cleanly!
	enabled := true
	bucket := AutoSwitchBucketGemini5h
	thresh := 30.0
	debounceZero := 0
	if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{
		Enabled:          &enabled,
		TargetBucket:     &bucket,
		ThresholdPercent: &thresh,
		DebounceSec:      &debounceZero,
	}); err != nil {
		t.Fatalf("UpdateAutoSwitchConfig: %v", err)
	}

	expiredCur := cloneAccountQuota(*cur)
	expiredCur.Gemini5h.ResetTime = now.Add(-5 * time.Minute).Format(time.RFC3339)
	allStaleBackupsResp := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   &expiredCur,
		Accounts: []AccountQuota{
			expiredCur,
			{
				ID:        "stale-bak",
				Email:     "stale-bak@example.invalid",
				UpdatedAt: now.Add(-3 * time.Hour).UnixMilli(),
				Gemini5h: &QuotaMetric{
					RemainingPercent:  90,
					RemainingFraction: 0.90,
					ResetTime:         futureReset,
				},
			},
		},
	}

	switchedTo := ""
	// (a) Refresh fails -> do not switch
	st := EvaluateAutoSwitch(allStaleBackupsResp, "a@example.invalid", AutoSwitchRuntime{
		IsBusy:         func() bool { return false },
		SwitchAccount:  func(accountID string) error { switchedTo = accountID; return nil },
		RefreshAccount: func(accountID string) (*AccountQuota, error) { return nil, errors.New("refresh failed") },
		Now:            func() time.Time { return now },
	})
	if switchedTo != "" || st.State != "watching" || st.Reason != "current_quota_stale" {
		t.Fatalf("expected watching/current_quota_stale when current refresh fails, got switchedTo=%q st=%+v", switchedTo, st)
	}

	// (b) Current account refresh reveals quota actually reset to 95% -> stays watching, no switch
	st = EvaluateAutoSwitch(allStaleBackupsResp, "a@example.invalid", AutoSwitchRuntime{
		IsBusy:        func() bool { return false },
		SwitchAccount: func(accountID string) error { switchedTo = accountID; return nil },
		RefreshAccount: func(accountID string) (*AccountQuota, error) {
			if accountID == "A" {
				return &AccountQuota{
					ID:        "A",
					Email:     "a@example.invalid",
					IsCurrent: true,
					UpdatedAt: now.UnixMilli(),
					Gemini5h:  &QuotaMetric{RemainingPercent: 95, RemainingFraction: 0.95, ResetTime: futureReset},
				}, nil
			}
			return nil, errors.New("unused")
		},
		Now: func() time.Time { return now },
	})
	if switchedTo != "" || st.State != "watching" || st.Reason != "" {
		t.Fatalf("expected watching when refreshed current account is healthy (95%%), got switchedTo=%q st=%+v", switchedTo, st)
	}

	// (c) Current account refresh confirms 10% low quota, but all backup candidates fail refresh -> no_candidates
	st = EvaluateAutoSwitch(allStaleBackupsResp, "a@example.invalid", AutoSwitchRuntime{
		IsBusy:        func() bool { return false },
		SwitchAccount: func(accountID string) error { switchedTo = accountID; return nil },
		RefreshAccount: func(accountID string) (*AccountQuota, error) {
			if accountID == "A" {
				return &AccountQuota{
					ID:        "A",
					Email:     "a@example.invalid",
					IsCurrent: true,
					UpdatedAt: now.UnixMilli(),
					Gemini5h:  &QuotaMetric{RemainingPercent: 10, RemainingFraction: 0.10, ResetTime: futureReset},
				}, nil
			}
			return nil, errors.New("backup offline")
		},
		Now: func() time.Time { return now },
	})
	if switchedTo != "" || st.State != "no_candidates" {
		t.Fatalf("expected no_candidates when all backups fail freshness/refresh, got switchedTo=%q st=%+v", switchedTo, st)
	}

	// (d) Both current account (10%) and backup candidate (82%) refresh cleanly -> switches to stale-bak!
	st = EvaluateAutoSwitch(allStaleBackupsResp, "a@example.invalid", AutoSwitchRuntime{
		IsBusy:        func() bool { return false },
		SwitchAccount: func(accountID string) error { switchedTo = accountID; return nil },
		RefreshAccount: func(accountID string) (*AccountQuota, error) {
			switch accountID {
			case "A":
				return &AccountQuota{
					ID:        "A",
					Email:     "a@example.invalid",
					IsCurrent: true,
					UpdatedAt: now.UnixMilli(),
					Gemini5h:  &QuotaMetric{RemainingPercent: 10, RemainingFraction: 0.10, ResetTime: futureReset},
				}, nil
			case "stale-bak":
				return &AccountQuota{
					ID:        "stale-bak",
					Email:     "stale-bak@example.invalid",
					UpdatedAt: now.UnixMilli(),
					Gemini5h:  &QuotaMetric{RemainingPercent: 82, RemainingFraction: 0.82, ResetTime: futureReset},
				}, nil
			default:
				return nil, errors.New("unexpected")
			}
		},
		Now: func() time.Time { return now },
	})
	if switchedTo != "stale-bak" || st.State != "switched" || st.LastToRemainingPct != 82 {
		t.Fatalf("expected switched to refreshed stale-bak (82%%), got switchedTo=%q st=%+v", switchedTo, st)
	}
}

func TestReview23_Q03_BidirectionalDedupAttributionEvictionAndOutOfLockCoalescedFlush(t *testing.T) {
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
				RemainingFraction: 0.5,
				RemainingPercent:  50,
				ResetTime:         futureReset,
			},
		}
		return &CockpitQuotaResponse{
			CockpitInstalled: true,
			CurrentAccount:   &cur,
			Accounts:         []AccountQuota{cur},
		}
	}

	t.Run("historical_then_live_upgrades_attribution_once_without_doubling", func(t *testing.T) {
		isolateReviewQ02Q03Env(t)

		respA := makeResp("A", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respA, now)

		// Historical unknown arrives first, then live arrives with the same trusted responseID.
		RecordHistoricalPoolUsageEvent(now.Add(-2*time.Minute), "gemini-4-carbon", 1000, 0, 0, "shared")
		RecordPoolUsageEvent(now.Add(-2*time.Minute), "gemini-4-carbon", 1000, 0, 0, "shared")

		// Unmatched historical event without live evidence must remain unknown (never claimed by A).
		RecordHistoricalPoolUsageEvent(now.Add(-1*time.Minute), "gemini-4-carbon", 777, 0, 0, "hist-only")

		ApplyQuotaTokenEstimatesReadOnly(respA, now)
		if got := respA.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 1000 {
			t.Fatalf("historical->live EstCycleUsedTokens = %d, want 1000", got)
		}

		// Switching to B must not inherit A's 1000 tokens or claim hist-only.
		BumpAccountEpoch()
		respB := makeResp("B", "b@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respB, now)
		if got := respB.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 0 {
			t.Fatalf("account B EstCycleUsedTokens = %d, want 0", got)
		}

		// Restart reload must preserve exact 1000 on A without doubling.
		ResetQuotaEstimateCaches()
		BumpAccountEpoch()
		respAReload := makeResp("A", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respAReload, now)
		if got := respAReload.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 1000 {
			t.Fatalf("after restart account A EstCycleUsedTokens = %d, want 1000", got)
		}
	})

	t.Run("live_then_historical_counts_once_and_keeps_attribution", func(t *testing.T) {
		isolateReviewQ02Q03Env(t)

		respA := makeResp("A", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respA, now)

		RecordPoolUsageEvent(now.Add(-3*time.Minute), "gemini-4-carbon", 1000, 0, 0, "shared-lh")
		RecordHistoricalPoolUsageEvent(now.Add(-3*time.Minute), "gemini-4-carbon", 1000, 0, 0, "shared-lh")

		ApplyQuotaTokenEstimatesReadOnly(respA, now)
		if got := respA.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 1000 {
			t.Fatalf("live->historical EstCycleUsedTokens = %d, want 1000", got)
		}
	})

	t.Run("dedup_index_converges_with_8000_retention_window_and_cutoff", func(t *testing.T) {
		isolateReviewQ02Q03Env(t)

		// Out-of-retention event (>8d old) must be pruned together with its dedup key.
		RecordHistoricalPoolUsageEvent(now.Add(-10*24*time.Hour), "gemini-4-carbon", 50, 0, 0, "expired-rid")

		for i := 0; i < poolUsageMaxEvents+50; i++ {
			RecordHistoricalPoolUsageEvent(now, "gemini-4-carbon", 1, 0, 0, fmt.Sprint("sample", i))
		}

		poolUsageMu.Lock()
		evCount := len(poolUsageState.Events)
		keyCount := len(poolUsageSeenRIDs)
		_, hasOldSample0 := poolUsageSeenRIDs["sample0"]
		_, hasExpiredRID := poolUsageSeenRIDs["expired-rid"]
		_, hasLatest := poolUsageSeenRIDs[fmt.Sprint("sample", poolUsageMaxEvents+49)]
		poolUsageMu.Unlock()

		if evCount != poolUsageMaxEvents || keyCount != poolUsageMaxEvents {
			t.Fatalf("expected events=%d and dedup keys=%d, got events=%d dedup keys=%d",
				poolUsageMaxEvents, poolUsageMaxEvents, evCount, keyCount)
		}
		if hasOldSample0 || hasExpiredRID || !hasLatest {
			t.Fatalf("unexpected dedup key presence: sample0=%v expired-rid=%v latest=%v",
				hasOldSample0, hasExpiredRID, hasLatest)
		}
	})

	t.Run("single_writer_persists_outside_poolUsageMu_and_coalesces_versions", func(t *testing.T) {
		dir := isolateReviewQ02Q03Env(t)

		firstWriteEntered := make(chan struct{})
		releaseFirstWrite := make(chan struct{})
		var hookCalls atomic.Int32

		setPoolUsageBeforeWriteHookForTest(func(_ string, _ uint64, _ int) {
			if hookCalls.Add(1) == 1 {
				close(firstWriteEntered)
				<-releaseFirstWrite
			}
		})
		t.Cleanup(func() {
			setPoolUsageBeforeWriteHookForTest(nil)
		})

		respA := makeResp("A", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respA, now)

		// First live event schedules background single-writer and enters pre-write hook.
		RecordPoolUsageEvent(now.Add(-5*time.Minute), "gemini-4-carbon", 100, 0, 0, "coalesce-1")
		select {
		case <-firstWriteEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for background single-writer to start")
		}

		// While the background writer is paused right before disk I/O, RecordPoolUsageEvent MUST NOT block
		// (proving poolUsageMu is NOT held during serialization/disk write!).
		doneInserts := make(chan struct{})
		go func() {
			for i := 2; i <= 5; i++ {
				RecordPoolUsageEvent(now.Add(-4*time.Minute), "gemini-4-carbon", 100, 0, 0, fmt.Sprintf("coalesce-%d", i))
			}
			close(doneInserts)
		}()
		select {
		case <-doneInserts:
		case <-time.After(time.Second):
			close(releaseFirstWrite)
			t.Fatal("RecordPoolUsageEvent blocked while disk write was paused (poolUsageMu held during I/O!)")
		}

		close(releaseFirstWrite)
		FlushPoolUsage()

		// All 5 mutations must coalesce cleanly into <= 2 writer passes and persist exact 500 tokens on disk.
		if gotCalls := hookCalls.Load(); gotCalls > 2 {
			t.Fatalf("expected coalesced single-writer passes <= 2 for 5 burst writes, got %d", gotCalls)
		}

		raw, err := os.ReadFile(filepath.Join(dir, poolUsageEventsFilename))
		if err != nil {
			t.Fatalf("read persisted %s: %v", poolUsageEventsFilename, err)
		}
		var disk poolUsageDiskState
		if err := json.Unmarshal(raw, &disk); err != nil {
			t.Fatalf("unmarshal persisted events: %v", err)
		}
		if len(disk.Events) != 5 {
			t.Fatalf("expected 5 persisted events on disk, got %d", len(disk.Events))
		}

		ResetQuotaEstimateCaches()
		BumpAccountEpoch()
		respAfterFlush := makeResp("A", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respAfterFlush, now)
		if got := respAfterFlush.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 500 {
			t.Fatalf("EstCycleUsedTokens after FlushPoolUsage + reload = %d, want 500", got)
		}
	})
}
