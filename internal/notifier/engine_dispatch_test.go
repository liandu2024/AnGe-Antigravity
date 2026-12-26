package notifier

import (
	"context"
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"time"
)

type capturePushSender struct {
	mu       sync.Mutex
	payloads []PushPayload
}

func (c *capturePushSender) Send(_ context.Context, p PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
	return nil
}

func TestNotifyEngineTaskEvent_CodexPrefixDeepLinkAndEnrichSkip(t *testing.T) {
	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{
		Enabled:       true,
		SoundAction:   "default",
		SoundComplete: "complete",
	}, sender)
	n.SetGatewayIdentity("gw_test_1", "Mac Studio")

	var webAlerts []proxy.EventsAlert
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	n.SetWebAlertSink(func(kind, cascadeID, title, body string) {
		webAlerts = append(webAlerts, p.EnrichAlert(kind, cascadeID, title, body))
	})

	// 1. Action (high-risk approval)
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "action",
		RawThreadID:  "thr_abc_123",
		SessionTitle: "Refactor Codex Bridge",
		Summary:      "rm -rf ./dist",
		IsHighRisk:   true,
		DedupSuffix:  "req_9001",
	}); err != nil {
		t.Fatalf("NotifyEngineTaskEvent action: %v", err)
	}

	// Duplicate with same DedupSuffix must be deduplicated
	_ = n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "action",
		RawThreadID:  "thr_abc_123",
		SessionTitle: "Refactor Codex Bridge",
		Summary:      "rm -rf ./dist",
		IsHighRisk:   true,
		DedupSuffix:  "req_9001",
	})

	// 2. Completion ("done")
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "done",
		RawThreadID:  "cx_thr_abc_123",
		SessionTitle: "Refactor Codex Bridge",
		Summary:      "All Wave 1 tests passed.",
		StepCount:    4,
		DedupSuffix:  "turn_1",
	}); err != nil {
		t.Fatalf("NotifyEngineTaskEvent done: %v", err)
	}

	sender.mu.Lock()
	got := append([]PushPayload(nil), sender.payloads...)
	sender.mu.Unlock()

	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated pushes, got %d", len(got))
	}
	if got[0].CascadeID != "cx_thr_abc_123" ||
		!strings.Contains(got[0].Title, "[ChatGPT · Codex]") ||
		!strings.HasPrefix(got[0].URL, "/chatgpt?thread=thr_abc_123") ||
		got[0].Category != "antigravity_action_high" {
		t.Fatalf("unexpected action push payload: %+v", got[0])
	}
	if got[1].CascadeID != "cx_thr_abc_123" ||
		!strings.Contains(got[1].Title, "[ChatGPT · Codex]") ||
		got[1].Category != "antigravity_complete" {
		t.Fatalf("unexpected done push payload: %+v", got[1])
	}
	if len(webAlerts) != 2 || webAlerts[0].CascadeID != "cx_thr_abc_123" || webAlerts[0].Summary == "" {
		t.Fatalf("expected enriched web alerts preserving cx_ summary without LS query, got %+v", webAlerts)
	}
}
