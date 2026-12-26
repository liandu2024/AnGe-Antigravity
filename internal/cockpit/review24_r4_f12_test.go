package cockpit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReview24R4_F12_UsageAttributionRejectsEpochAndAccountSwitches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	ResetQuotaEstimateCaches()
	defer ResetQuotaEstimateCaches()

	sampleUsed := func(id string) int64 {
		now := time.Now()
		acct := AccountQuota{
			ID:        id,
			Email:     id + "@example.invalid",
			IsCurrent: true,
			UpdatedAt: now.UnixMilli(),
			Gemini5h: &QuotaMetric{
				RemainingFraction: 0.60,
				RemainingPercent:  60,
				ResetTime:         now.Add(3 * time.Hour).Format(time.RFC3339),
			},
		}
		resp := &CockpitQuotaResponse{
			CurrentAccount:   &acct,
			Accounts:         []AccountQuota{acct},
			CockpitInstalled: true,
		}
		ApplyQuotaTokenEstimatesReadOnly(resp, now)
		return int64(resp.CurrentAccount.Gemini5h.EstCycleUsedTokens)
	}

	// 1. Bind account A, capture attribution while A is active, then switch epoch to B before recording:
	_ = sampleUsed("a")
	attrA := CaptureUsageAttribution()
	if !attrA.Captured || attrA.AccountKey != "a@example.invalid" {
		t.Fatalf("expected captured attribution for a@example.invalid, got %+v", attrA)
	}

	BumpAccountEpoch()
	if got := sampleUsed("b"); got != 0 {
		t.Fatalf("expected 0 initial usage for account b, got %d", got)
	}

	// Late response from A arrives after switching to B -> MUST be discarded atomically!
	RecordPoolUsageEventWithAttribution(attrA, time.Now(), "gemini-4-carbon", 100, 0, 10, "rid-late-from-A")
	if got := sampleUsed("b"); got != 0 {
		t.Fatalf("expected late A usage to be rejected after epoch switch to B, got %d", got)
	}

	// 2. Request initiated and completed on B within same epoch & account -> MUST be recorded (710 tokens)!
	attrB := CaptureUsageAttribution()
	RecordPoolUsageEventWithAttribution(attrB, time.Now(), "gemini-4-carbon", 700, 0, 10, "rid-valid-B")
	if got := sampleUsed("b"); got != 710 {
		t.Fatalf("expected valid B usage 710, got %d", got)
	}

	// 3. Account switches within same epoch (without BumpAccountEpoch) -> late B response must not charge C!
	_ = sampleUsed("c")
	RecordPoolUsageEventWithAttribution(attrB, time.Now(), "gemini-4-carbon", 200, 0, 20, "rid-late-from-B")
	if got := sampleUsed("c"); got != 0 {
		t.Fatalf("expected late B usage rejected after same-epoch account switch to C, got %d", got)
	}

	FlushPoolUsage()
	raw, err := os.ReadFile(filepath.Join(dir, poolUsageEventsFilename))
	if err != nil {
		t.Fatalf("read persisted usage events: %v", err)
	}
	var disk poolUsageDiskState
	if err := json.Unmarshal(raw, &disk); err != nil {
		t.Fatalf("unmarshal persisted usage events: %v", err)
	}
	if len(disk.Events) != 1 || disk.Events[0].ResponseID != "rid-valid-B" || disk.Events[0].AccountKey != "b@example.invalid" || disk.Events[0].Tokens != 710 {
		t.Fatalf("unexpected persisted events: %+v", disk.Events)
	}
}
