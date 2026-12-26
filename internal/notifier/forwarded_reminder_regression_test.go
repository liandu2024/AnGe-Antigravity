package notifier

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestForwardedPushRespectsHubRedaction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatal(err)
	}
	if err = store.UpsertAlertToken("mock-a", "ios", strings.Repeat("a", 64), "sandbox", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err = store.UpdateLanguage("mock-a", "en"); err != nil {
		t.Fatal(err)
	}
	rt := &nativePushRecorder{}
	n := NewNotifier(config.NotificationConfig{Enabled: true, PushRedact: true, FCMEndpoint: "https://fcm.invalid/mock"})
	n.SetGatewayIdentity("gw-hub", "Hub")
	apns := NewAPNsRelayClient("https://apns.invalid", store)
	apns.client.Transport = rt
	n.AttachAPNsClient(apns, false)
	if err = n.UpsertFCMDevice("mock-android", "mock-android-token", "en", nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	n.Senders()[0].(*FCMClient).client.Transport = rt
	const private = "SampleProject /tmp/example"
	p := PushPayload{SourceNodeID: "node-b", Category: "antigravity_action_high", CascadeID: "cx_test", EventID: "plain", Title: private, Body: private}
	for _, id := range []string{"plain", "localized"} {
		p.EventID = id
		if id == "localized" {
			p.Localize = func(string) (string, string) {
				t.Error("used the child node's localized push text")
				return private, private
			}
		}
		if err = n.DispatchForwardedPush(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	if err = n.NotifyEngineTaskEvent(EngineTaskNotification{Kind: "done", RawThreadID: "direct", SessionTitle: private, Summary: private, StepCount: 17}); err != nil {
		t.Fatal(err)
	}
	if len(rt.alerts) != 3 || len(rt.fcm) != 3 {
		t.Fatalf("APNs=%d FCM=%d", len(rt.alerts), len(rt.fcm))
	}
	for i, a := range rt.alerts {
		f := rt.fcm[i].Data
		for _, v := range []string{a.Title, a.Body, f["title"], f["body"]} {
			if v == "" || strings.Contains(v, private) {
				t.Fatalf("unexpected push text %q", v)
			}
		}
		if i < 2 {
			if a.Body != msgRedactedActionBodyFor("en", "", true) || f["body"] != a.Body || a.NodeID != "node-b" || f["nodeId"] != "node-b" || a.GatewayID != "gw-hub" || f["gatewayId"] != "gw-hub" || a.CascadeID != "cx_test" || f["cascadeId"] != "cx_test" {
				t.Fatal("lost redacted risk or notification routing")
			}
		} else if !strings.Contains(a.Body, "17") || !strings.Contains(f["body"], "17") {
			t.Fatal("lost direct event progress")
		}
	}
}

func TestReminderNextCycleAndPartialRetries(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("STALL_ALERT_MINUTES", "8")
	for _, kind := range []string{"stall", "cockpit", "cache_miss"} {
		t.Run(kind, func(t *testing.T) {
			first, second := &mockSender{}, &mockSender{fail: true}
			n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, first)
			n.senders = append(n.senders, second)
			send := func() error {
				switch kind {
				case "stall":
					return n.NotifyStallAlert("abc", "test", 9, 123)
				case "cockpit":
					return n.NotifyCockpitStatus(18081, true)
				default:
					return n.sendCacheMissPush("abc", "test", 5, 250000)
				}
			}
			if err := send(); err == nil {
				t.Fatal("expected partial sender failure")
			}
			second.setFail(false)
			var wg sync.WaitGroup
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := send(); err != nil {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			if first.count.Load() != 1 || second.count.Load() != 2 {
				t.Fatalf("retry first=%d second=%d", first.count.Load(), second.count.Load())
			}
			for _, cache := range []*DedupCache{n.dedup, n.channelReceipts} {
				cache.mu.Lock()
				for k, v := range cache.entries {
					v.notifiedAt = v.notifiedAt.Add(-65 * time.Minute)
					cache.entries[k] = v
				}
				cache.mu.Unlock()
			}
			if err := send(); err != nil {
				t.Fatal(err)
			}
			a, b := first.snapshot(), second.snapshot()
			if len(a) != 2 || len(b) != 2 {
				t.Fatalf("missing next reminder first=%d second=%d", len(a), len(b))
			}
			if a[0].EventID == "" || a[0].EventID != b[0].EventID || a[1].EventID != b[1].EventID || a[0].EventID == a[1].EventID {
				t.Fatal("retry and renewal event IDs not distinguished")
			}
		})
	}
}
