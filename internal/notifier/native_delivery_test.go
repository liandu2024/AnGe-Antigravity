package notifier

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/config"
)

type nativePushRecorder struct {
	mu         sync.Mutex
	alerts     []APNsRelayAlertRequest
	fcm        []FCMPayload
	failSecond bool
}

func (rt *nativePushRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	status, body := 200, `{"ok":true,"status":200}`
	if req.URL.Path == "/v1/push/alert" {
		var msg APNsRelayAlertRequest
		if err := json.NewDecoder(req.Body).Decode(&msg); err != nil {
			return nil, err
		}
		rt.alerts = append(rt.alerts, msg)
		if rt.failSecond && strings.HasPrefix(msg.DeviceToken, "b") {
			status = 408
			body = `{"ok":false,"reason":"RequestTimeout","status":408}`
		}
	} else {
		var msg FCMPayload
		if err := json.NewDecoder(req.Body).Decode(&msg); err != nil {
			return nil, err
		}
		rt.fcm = append(rt.fcm, msg)
		body = `{"success":1}`
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestForwardedNativePushIdentityAndDeviceReceipts(t *testing.T) {
	for _, name := range []string{"missing-url", "invalid-url", "canonical-control", "registration-between-replays", "partial-target-retry"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			store, err := NewPushDeviceStore("")
			if err != nil {
				t.Fatal(err)
			}
			add := func(id string) {
				if err := store.UpsertAlertToken("mock-"+id, "ios", strings.Repeat(id, 64), "sandbox", nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			add("a")
			rt := &nativePushRecorder{}
			if name == "partial-target-retry" {
				add("b")
				rt.failSecond = true
			}
			n := NewNotifier(config.NotificationConfig{Enabled: true, FCMEndpoint: "https://fcm.invalid/mock"})
			n.SetGatewayIdentity("gw-hub", "Hub")
			apns := NewAPNsRelayClient("https://apns.invalid", store)
			apns.client.Transport = rt
			n.AttachAPNsClient(apns, false)
			register := func() {
				if err := n.UpsertFCMDevice("mock-android", "mock-android-token", "en", nil, nil, ""); err != nil {
					t.Fatal(err)
				}
				n.Senders()[0].(*FCMClient).client.Transport = rt
			}
			if name != "registration-between-replays" && name != "partial-target-retry" {
				register()
			}
			p := PushPayload{SourceNodeID: "node-B", Category: "antigravity_action", CascadeID: "cx_same", EventID: "event1", URL: "/chatgpt?thread=same&node=node-A&gw=child"}
			if name == "missing-url" {
				p.URL = ""
			}
			if name == "invalid-url" {
				p.URL = "/chatgpt?thread=same&node=node-A&gw=child#bad%zz"
			}
			err1 := n.DispatchForwardedPush(context.Background(), p)
			if name == "registration-between-replays" {
				register()
			}
			rt.failSecond = false
			err2 := n.DispatchForwardedPush(context.Background(), p)
			if (err1 != nil) != (name == "partial-target-retry") || err2 != nil {
				t.Fatalf("unexpected delivery results: %v, %v", err1, err2)
			}
			var callsA, callsB int
			for _, msg := range rt.alerts {
				if strings.HasPrefix(msg.DeviceToken, "a") {
					callsA++
				} else {
					callsB++
				}
				if msg.NodeID != p.SourceNodeID || msg.EventID != p.EventID || msg.GatewayID != "gw-hub" || msg.CascadeID != p.CascadeID {
					t.Error("APNs metadata lost verified origin or event ID")
				}
				checkNativePushURL(t, msg.URL)
			}
			if name == "partial-target-retry" {
				if callsA != 1 || callsB != 2 {
					t.Errorf("A calls=%d, B calls=%d, expected 1 and 2", callsA, callsB)
				}
				return
			}
			if callsA != 1 || callsB != 0 || len(rt.fcm) != 1 {
				t.Fatalf("APNs A=%d B=%d, FCM calls=%d", callsA, callsB, len(rt.fcm))
			}
			f := rt.fcm[0].Data
			if f["nodeId"] != p.SourceNodeID || f["eventId"] != p.EventID || f["gatewayId"] != "gw-hub" || f["cascadeId"] != p.CascadeID {
				t.Error("FCM metadata lost verified origin or event ID")
			}
			checkNativePushURL(t, f["url"])
		})
	}
}

func checkNativePushURL(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || u.Path != "/chatgpt" || u.Query().Get("thread") != "same" || u.Query().Get("gw") != "gw-hub" || u.Query().Get("node") != "node-B" || strings.Contains(raw, "node-A") || strings.Contains(raw, "child") {
		t.Errorf("bad forwarded notification URL %q", raw)
	}
}

func TestForwardedPushRejectsURLOnlyIdentity(t *testing.T) {
	rec := &r4F03Recorder{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, rec)
	n.SetGatewayIdentity("gw-hub", "Hub")
	for _, raw := range []string{"", "/chatgpt?thread=same&node=node-A"} {
		if err := n.DispatchForwardedPush(context.Background(), PushPayload{CascadeID: "cx_same", URL: raw}); err == nil {
			t.Fatalf("unverified source was accepted for URL %q", raw)
		}
	}
	if len(rec.Snapshot()) != 0 {
		t.Fatal("unverified push reached sender")
	}
}
