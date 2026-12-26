package notifier

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"sync"
	"testing"

	"antigravity-mobile/internal/config"
)

type r3B4CaptureSender struct {
	mu       sync.Mutex
	payloads []PushPayload
}

func (c *r3B4CaptureSender) Send(_ context.Context, p PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
	return nil
}

func (c *r3B4CaptureSender) Snapshot() []PushPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]PushPayload, len(c.payloads))
	copy(out, c.payloads)
	return out
}

func TestReview23R3B4_H04_ForwardedPushOverwritesChildGwAndPreservesPathAndNode(t *testing.T) {
	capSender := &r3B4CaptureSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, capSender)
	n.SetGatewayIdentity("gw-hub", "Hub Main")

	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, authSecret)
	dir := t.TempDir()
	wp, err := NewWebPushClient(filepath.Join(dir, "vapid.json"), filepath.Join(dir, "subs.json"), "mailto:test@ange-gravity.local")
	if err != nil {
		t.Fatal(err)
	}
	captureRT := &webPushCaptureTransport{}
	wp.allowHTTPURL = true
	wp.client = &http.Client{Transport: captureRT}
	endpointURL := (&url.URL{Scheme: "https", Host: "push.ange-gravity.invalid", Path: "/wpush/sub-r3-b4"}).String()
	if err := wp.Upsert(WebPushSubscription{
		Endpoint: endpointURL,
		P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
		DeviceID: "dev-r3-b4",
		Lang:     "zh",
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	n.AttachWebPushClient(wp)

	var seenWebEvents []WebAlertEvent
	n.SetWebAlertEventSink(func(ev WebAlertEvent) {
		seenWebEvents = append(seenWebEvents, ev)
	})

	err = n.DispatchForwardedPush(context.Background(), PushPayload{
		Title:        "[NodeB] Approve",
		Body:         "run tests",
		Category:     "antigravity_action",
		CascadeID:    "cx_same",
		EventID:      "ev-child-1",
		SourceNodeID: "node-b",
		GatewayID:    "gw-child",
		URL:          "/chatgpt?thread=same&gw=gw-child",
	})
	if err != nil {
		t.Fatalf("DispatchForwardedPush: %v", err)
	}

	if len(seenWebEvents) != 1 || !seenWebEvents[0].Forwarded {
		t.Fatalf("expected 1 WebAlertEvent with Forwarded=true, got %+v", seenWebEvents)
	}

	got := capSender.Snapshot()
	if len(got) != 1 {
		t.Fatalf("expected 1 captured push payload, got %d", len(got))
	}
	p := got[0]
	if p.GatewayID != "gw-hub" {
		t.Fatalf("p.GatewayID = %q, want %q", p.GatewayID, "gw-hub")
	}
	u, err := url.Parse(p.URL)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", p.URL, err)
	}
	if u.Path != "/chatgpt" ||
		u.Query().Get("thread") != "same" ||
		u.Query().Get("gw") != "gw-hub" ||
		u.Query().Get("node") != "node-b" {
		t.Fatalf("H04 forwarded push URL = %q, want /chatgpt with thread=same, gw=gw-hub, node=node-b", p.URL)
	}

	plain, err := decryptWebPushAES128GCMForTest(uaPriv, authSecret, captureRT.lastBody)
	if err != nil {
		t.Fatalf("decrypt webpush: %v", err)
	}
	var wpBody map[string]any
	if err := json.Unmarshal(plain, &wpBody); err != nil {
		t.Fatalf("unmarshal webpush json: %v", err)
	}
	if wpBody["gateway_id"] != "gw-hub" {
		t.Fatalf("webpush gateway_id = %v, want gw-hub", wpBody["gateway_id"])
	}
	wpURL, _ := wpBody["url"].(string)
	wpParsed, err := url.Parse(wpURL)
	if err != nil || wpParsed.Query().Get("gw") != "gw-hub" || wpParsed.Query().Get("node") != "node-b" {
		t.Fatalf("webpush url = %q, want gw=gw-hub and node=node-b", wpURL)
	}
}
