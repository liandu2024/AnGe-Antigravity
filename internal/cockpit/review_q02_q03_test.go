package cockpit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func isolateReviewQ02Q03Env(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	t.Setenv("COCKPIT_DATA_DIR", dir)
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)
	InvalidateQuotaCache()
	ResetQuotaEstimateCaches()
	ResetAutoSwitchForTest()
	t.Cleanup(func() {
		InvalidateQuotaCache()
		ResetQuotaEstimateCaches()
		ResetAutoSwitchForTest()
	})
	return dir
}

func TestQ02_SelectAutoSwitchCandidateSkipsPlaceholdersAndInvalidAccounts(t *testing.T) {
	dir := isolateReviewQ02Q03Env(t)

	now := time.Now().UTC().Truncate(time.Second)
	futureReset := now.Add(3 * time.Hour).Format(time.RFC3339)

	// 1. Direct candidate selection: 100% placeholder / stale fallback / unmarshaled synthetic placeholder
	// must never outrank a real 70% measured backup account.
	cur := &AccountQuota{
		ID:        "current",
		Email:     "cur@example.invalid",
		IsCurrent: true,
		UpdatedAt: now.UnixMilli(),
		Gemini5h:  &QuotaMetric{RemainingFraction: 0.05, RemainingPercent: 5, ResetTime: futureReset},
	}
	resp := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   cur,
		Accounts: []AccountQuota{
			*cur,
			{ID: "no-reading", Email: "placeholder@example.invalid", UpdatedAt: now.UnixMilli(), Gemini5h: placeholderReadyMetric()},
			{ID: "stale-fallback", Email: "stale@example.invalid", UpdatedAt: now.UnixMilli(), Gemini5h: &QuotaMetric{
				RemainingFraction: 0.95, RemainingPercent: 95, ResetTime: futureReset, IsCachedFallback: true, IsStale: true,
			}},
			{ID: "json-placeholder", Email: "json-ph@example.invalid", UpdatedAt: now.UnixMilli(), Gemini5h: &QuotaMetric{
				RemainingFraction: 1.0, RemainingPercent: 100, ResetFriendly: "就绪",
			}},
			{ID: "measured", Email: "measured@example.invalid", UpdatedAt: now.UnixMilli(), Gemini5h: &QuotaMetric{
				RemainingFraction: 0.70, RemainingPercent: 70, ResetTime: futureReset,
			}},
		},
	}

	cfg := DefaultAutoSwitchConfig()
	cfg.Enabled = true
	cfg.TargetBucket = AutoSwitchBucketGemini5h
	cfg.ThresholdPercent = 10

	selected, remPct := selectAutoSwitchCandidate(resp, cfg, 5)
	if selected == nil {
		t.Fatalf("expected measured candidate to be selected, got nil")
	}
	if selected.ID != "measured" || remPct != 70 {
		t.Fatalf("expected candidate 'measured' (70%%), got %q (%.1f%%)", selected.ID, remPct)
	}

	// Also verify candidate_order strategy skips placeholder even when listed first.
	orderCfg := cfg
	orderCfg.Strategy = AutoSwitchStrategyCandidateOrder
	orderCfg.Candidates = []string{"no-reading", "stale-fallback", "measured"}
	selectedOrder, _ := selectAutoSwitchCandidate(resp, orderCfg, 5)
	if selectedOrder == nil || selectedOrder.ID != "measured" {
		t.Fatalf("expected candidate_order to skip placeholders and select 'measured', got %+v", selectedOrder)
	}

	// 2. When all backup candidates are unmeasured placeholders, return nil and do not switch.
	onlyPlaceholders := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   cur,
		Accounts: []AccountQuota{
			*cur,
			{ID: "ph-1", Email: "ph1@example.invalid", Gemini5h: placeholderReadyMetric()},
			{ID: "ph-2", Email: "ph2@example.invalid", Gemini5h: &QuotaMetric{
				RemainingFraction: 0.90, RemainingPercent: 90, IsStale: true,
			}},
		},
	}
	if cand, _ := selectAutoSwitchCandidate(onlyPlaceholders, cfg, 5); cand != nil {
		t.Fatalf("expected nil candidate when all backups are placeholders/stale, got %q", cand.ID)
	}

	enabled := true
	bucket := AutoSwitchBucketGemini5h
	thresh := 10.0
	debounceZero := 0
	if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{
		Enabled:          &enabled,
		TargetBucket:     &bucket,
		ThresholdPercent: &thresh,
		DebounceSec:      &debounceZero,
	}); err != nil {
		t.Fatalf("UpdateAutoSwitchConfig: %v", err)
	}
	switchedID := ""
	st := EvaluateAutoSwitch(onlyPlaceholders, "cur@example.invalid", AutoSwitchRuntime{
		IsBusy:        func() bool { return false },
		SwitchAccount: func(accountID string) error { switchedID = accountID; return nil },
		Now:           func() time.Time { return now },
	})
	if switchedID != "" || st.State != "no_candidates" {
		t.Fatalf("expected no_candidates without switching, got state=%+v switchedID=%q", st, switchedID)
	}

	// 3. End-to-end GetQuotas() integration: unprobed backup (no cache file -> 100% placeholder),
	// disabled backup (95% cache), and forbidden backup (92% cache) must all be excluded in favor of 68% measured backup.
	accountsDir := filepath.Join(dir, "accounts")
	cacheDir := filepath.Join(dir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(accountsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	indexJSON := `{
		"current_account_id": "acc-cur",
		"accounts": [
			{"id": "acc-cur", "email": "cur@example.invalid", "name": "Cur"},
			{"id": "acc-unprobed", "email": "unprobed@example.invalid", "name": "Unprobed"},
			{"id": "acc-disabled", "email": "disabled@example.invalid", "name": "Disabled"},
			{"id": "acc-forbidden", "email": "forbidden@example.invalid", "name": "Forbidden"},
			{"id": "acc-real", "email": "real@example.invalid", "name": "Real"}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, legacyAccountsIndexName), []byte(indexJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	writeAcctDetail := func(id, email string, disabled, forbidden bool) {
		doc := map[string]any{
			"id":       id,
			"email":    email,
			"disabled": disabled,
			"token": map[string]any{
				"access_token":  "tok-" + id,
				"refresh_token": "ref-" + id,
			},
			"quota": map[string]any{
				"subscription_tier": "g1-pro-tier",
				"is_forbidden":      forbidden,
			},
		}
		b, _ := json.Marshal(doc)
		if err := os.WriteFile(filepath.Join(accountsDir, id+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeCache := func(email string, frac float64) {
		h := sha256.Sum256([]byte(email))
		p := filepath.Join(cacheDir, hex.EncodeToString(h[:])+".json")
		doc := map[string]any{
			"updatedAt": now.UnixMilli(),
			"payload": map[string]any{
				"subscription_tier": "g1-pro-tier",
				"quota_summary": map[string]any{
					"groups": []map[string]any{
						{
							"buckets": []map[string]any{
								{"bucketId": "gemini-5h", "remainingFraction": frac, "resetTime": futureReset},
							},
						},
					},
				},
			},
		}
		b, _ := json.Marshal(doc)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeAcctDetail("acc-cur", "cur@example.invalid", false, false)
	writeAcctDetail("acc-unprobed", "unprobed@example.invalid", false, false)
	writeAcctDetail("acc-disabled", "disabled@example.invalid", true, false)
	writeAcctDetail("acc-forbidden", "forbidden@example.invalid", false, true)
	writeAcctDetail("acc-real", "real@example.invalid", false, false)

	writeCache("cur@example.invalid", 0.05)
	// Intentionally NO cache file for unprobed@example.invalid -> GetQuotas fills placeholderReadyMetric() (100%).
	writeCache("disabled@example.invalid", 0.95)
	writeCache("forbidden@example.invalid", 0.92)
	writeCache("real@example.invalid", 0.68)

	InvalidateQuotaCache()
	diskResp, err := GetQuotas("cur@example.invalid")
	if err != nil {
		t.Fatalf("GetQuotas: %v", err)
	}
	diskResp.CockpitInstalled = true
	diskCand, diskRem := selectAutoSwitchCandidate(diskResp, cfg, 5)
	if diskCand == nil || diskCand.ID != "acc-real" || diskRem != 68 {
		t.Fatalf("expected GetQuotas candidate 'acc-real' (68%%), got %+v (%.1f%%)", diskCand, diskRem)
	}
}

func TestQ03_TokenUsageEstimateIsolatedAcrossAccountSwitchHistoryAndRestart(t *testing.T) {
	now := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	resetAt := now.Add(3 * time.Hour).Format(time.RFC3339)

	makeResp := func(id, email string) *CockpitQuotaResponse {
		cur := AccountQuota{
			ID:               id,
			Email:            email,
			SubscriptionTier: "PRO",
			IsCurrent:        true,
			Gemini5h: &QuotaMetric{
				RemainingFraction: 0.50,
				RemainingPercent:  50,
				ResetTime:         resetAt,
			},
		}
		return &CockpitQuotaResponse{
			CurrentAccount: &cur,
			Accounts:       []AccountQuota{cur},
		}
	}

	t.Run("record_before_any_quota_read_then_switch_to_B", func(t *testing.T) {
		isolateReviewQ02Q03Env(t)
		// Exact reproduce.py vector: event recorded in previous epoch without reading A's quota first.
		RecordPoolUsageEvent(now.Add(-5*time.Minute), "gemini-4-carbon", 1000, 0, 0, "rid-pre-switch-1")
		BumpAccountEpoch()

		respB := makeResp("account-b", "b@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respB, now)
		if got := respB.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 0 {
			t.Fatalf("account B inherited %d tokens from previous epoch (want 0)", got)
		}
	})

	t.Run("record_before_A_quota_read_then_bind_A_switch_B_switch_back_A_and_restart", func(t *testing.T) {
		isolateReviewQ02Q03Env(t)
		// Event recorded in A's epoch before A's first quota evaluation, then A is evaluated in that same epoch.
		RecordPoolUsageEvent(now.Add(-10*time.Minute), "gemini-4-carbon", 1000, 0, 0, "rid-a-early")

		respA1 := makeResp("account-a", "a@example.invalid")
		ApplyQuotaTokenEstimates(respA1, now)
		if got := respA1.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 1000 {
			t.Fatalf("account A initial EstCycleUsedTokens = %d, want 1000", got)
		}

		// Switch to Account B.
		BumpAccountEpoch()
		respB := makeResp("account-b", "b@example.invalid")
		ApplyQuotaTokenEstimates(respB, now)
		if got := respB.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 0 {
			t.Fatalf("account B EstCycleUsedTokens = %d after switch, want 0", got)
		}

		// Consume 400 tokens while Account B is active.
		RecordPoolUsageEvent(now.Add(-2*time.Minute), "gemini-4-carbon", 400, 0, 0, "rid-b-live")
		respB2 := makeResp("account-b", "b@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respB2, now)
		if got := respB2.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 400 {
			t.Fatalf("account B own EstCycleUsedTokens = %d, want 400", got)
		}

		// Switch back to Account A -> must still show 1000 (not 1400 and not 0).
		BumpAccountEpoch()
		respA2 := makeResp("account-a", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respA2, now)
		if got := respA2.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 1000 {
			t.Fatalf("account A after switching back EstCycleUsedTokens = %d, want 1000", got)
		}

		// Simulate gateway restart by clearing in-memory caches and reloading from disk.
		ResetQuotaEstimateCaches()

		respAAfterRestart := makeResp("account-a", "a@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respAAfterRestart, now)
		if got := respAAfterRestart.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 1000 {
			t.Fatalf("account A after disk reload EstCycleUsedTokens = %d, want 1000", got)
		}

		BumpAccountEpoch()
		respBAfterRestart := makeResp("account-b", "b@example.invalid")
		ApplyQuotaTokenEstimatesReadOnly(respBAfterRestart, now)
		if got := respBAfterRestart.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 400 {
			t.Fatalf("account B after disk reload EstCycleUsedTokens = %d, want 400", got)
		}
	})

	t.Run("transcript_history_backfill_and_legacy_disk_events_ stay_unknown", func(t *testing.T) {
		dir := isolateReviewQ02Q03Env(t)

		// Seed a legacy v1 quota_usage_events.json without account_key fields.
		legacyTS := time.Now().Add(-20 * time.Minute).UTC()
		legacyJSON := `{"version":1,"coverage_start_ms":` +
			jsonNumber(legacyTS.Add(-time.Hour).UnixMilli()) +
			`,"events":[{"ts":` + jsonNumber(legacyTS.UnixMilli()) + `,"pool":"gemini_main","tokens":777,"rid":"rid-legacy-v1"}]}`
		if err := os.WriteFile(filepath.Join(dir, poolUsageEventsFilename), []byte(legacyJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		ResetQuotaEstimateCaches()

		// Activate Account B first, then trigger transcript history backfill.
		liveNow := time.Now().UTC().Truncate(time.Second)
		liveReset := liveNow.Add(3 * time.Hour).Format(time.RFC3339)
		respB := &CockpitQuotaResponse{
			CurrentAccount: &AccountQuota{
				ID:               "account-b",
				Email:            "b@example.invalid",
				SubscriptionTier: "PRO",
				IsCurrent:        true,
				Gemini5h:         &QuotaMetric{RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: liveReset},
			},
		}
		ApplyQuotaTokenEstimates(respB, liveNow)
		if got := respB.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 0 {
			t.Fatalf("legacy unattributed disk event leaked into account B: got %d, want 0", got)
		}

		// Write a transcript.jsonl containing a recent turn (no account info exists in transcript logs).
		transcriptPath := filepath.Join(dir, "transcript.jsonl")
		stepLine := `{"type":"PLANNER_RESPONSE","step_index":1,"created_at":"` +
			liveNow.Add(-5*time.Minute).Format(time.RFC3339) +
			`","model":"gemini-4-carbon-high","input_tokens":1500,"output_tokens":500,"responseId":"rid-backfill-1"}` + "\n"
		if err := os.WriteFile(transcriptPath, []byte(stepLine), 0o600); err != nil {
			t.Fatal(err)
		}
		recs := parseTranscriptFileCached(transcriptPath, "conv-backfill-1", "desktop", nil)
		if len(recs) != 1 {
			t.Fatalf("expected 1 parsed transcript record, got %d", len(recs))
		}

		respBAfterBackfill := &CockpitQuotaResponse{
			CurrentAccount: &AccountQuota{
				ID:               "account-b",
				Email:            "b@example.invalid",
				SubscriptionTier: "PRO",
				IsCurrent:        true,
				Gemini5h:         &QuotaMetric{RemainingFraction: 0.8, RemainingPercent: 80, ResetTime: liveReset},
			},
		}
		ApplyQuotaTokenEstimatesReadOnly(respBAfterBackfill, liveNow)
		if got := respBAfterBackfill.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 0 {
			t.Fatalf("transcript backfill leaked %d unattributed tokens into account B, want 0", got)
		}
	})
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
