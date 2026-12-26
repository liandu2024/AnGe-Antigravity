package notifier

import (
	"testing"

	"antigravity-mobile/internal/config"
)

func TestC13_EngineDispatchDistinctApprovalsAndFallbackPrefixCollision(t *testing.T) {
	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{
		Enabled:       true,
		SoundAction:   "default",
		SoundComplete: "complete",
	}, sender)
	n.SetGatewayIdentity("gw_c13", "Mac Studio")

	// 1. Two independent approvals on the same thread with identical >32-char command text
	// and distinct DedupSuffix must both be delivered; duplicate DedupSuffix must be suppressed.
	sharedCmd := "git push --force-with-lease origin release/2026-12-22-shared-prefix-alpha"
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "action",
		RawThreadID:  "thr_c13",
		SessionTitle: "Release Prep",
		Summary:      sharedCmd,
		DedupSuffix:  "thr_c13_t1_i1:101",
	}); err != nil {
		t.Fatalf("first approval notify: %v", err)
	}
	// Duplicate delivery of the exact same approval
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "action",
		RawThreadID:  "thr_c13",
		SessionTitle: "Release Prep",
		Summary:      sharedCmd,
		DedupSuffix:  "thr_c13_t1_i1:101",
	}); err != nil {
		t.Fatalf("duplicate approval notify: %v", err)
	}
	// Second distinct approval with identical command summary
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "action",
		RawThreadID:  "thr_c13",
		SessionTitle: "Release Prep",
		Summary:      sharedCmd,
		DedupSuffix:  "thr_c13_t1_i2:102",
	}); err != nil {
		t.Fatalf("second approval notify: %v", err)
	}

	// 2. Even when DedupSuffix is omitted, two distinct summaries that share the same first 32 characters
	// must NOT collide into the same dedup key.
	cmdA := "kubectl rollout restart deployment/ange-gravity-gateway-canary-east-1"
	cmdB := "kubectl rollout restart deployment/ange-gravity-gateway-canary-west-2"
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:      "chatgpt",
		Kind:        "action",
		RawThreadID: "thr_c13_fallback",
		Summary:     cmdA,
	}); err != nil {
		t.Fatalf("fallback cmdA: %v", err)
	}
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:      "chatgpt",
		Kind:        "action",
		RawThreadID: "thr_c13_fallback",
		Summary:     cmdB,
	}); err != nil {
		t.Fatalf("fallback cmdB: %v", err)
	}

	sender.mu.Lock()
	got := len(sender.payloads)
	sender.mu.Unlock()
	if got != 4 {
		t.Fatalf("C13: expected 4 total pushes (2 distinct approvals + 2 distinct >32-char fallback commands), got %d", got)
	}
}
