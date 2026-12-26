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
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/config"
)

type r4F03Recorder struct {
	mu       sync.Mutex
	payloads []PushPayload
	webpush  [][]byte
}

func (r *r4F03Recorder) Send(_ context.Context, p PushPayload) error {
	r.mu.Lock()
	r.payloads = append(r.payloads, p)
	r.mu.Unlock()
	return nil
}

func (r *r4F03Recorder) Snapshot() []PushPayload {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PushPayload, len(r.payloads))
	copy(out, r.payloads)
	return out
}

type r4WebPushMultiCaptureTransport struct {
	mu     sync.Mutex
	bodies [][]byte
}

func (rt *r4WebPushMultiCaptureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		_ = req.Body.Close()
		rt.mu.Lock()
		rt.bodies = append(rt.bodies, b)
		rt.mu.Unlock()
	}
	return &http.Response{
		StatusCode: http.StatusCreated,
		Header:     make(http.Header),
		Body:       io.NopCloser(http.NoBody),
		Request:    req,
	}, nil
}

func TestReview24R4_F03_LocalAndForwardedCanonicalRouting(t *testing.T) {
	rec := &r4F03Recorder{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, rec)
	n.SetGatewayIdentity("GW", "Hub")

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
	wpRT := &r4WebPushMultiCaptureTransport{}
	wp.allowHTTPURL = true
	wp.client = &http.Client{Transport: wpRT}
	endpointURL := (&url.URL{Scheme: "https", Host: "push.ange-gravity.invalid", Path: "/wpush/sub-r4-f03"}).String()
	if err := wp.Upsert(WebPushSubscription{
		Endpoint: endpointURL,
		P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
		DeviceID: "dev-r4-f03",
		Lang:     "zh",
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	n.AttachWebPushClient(wp)

	// 1. Local notification must carry explicit SourceNodeID="local" and node=local in both raw URL and WebPush payload.
	if err := n.NotifyEngineTaskEvent(EngineTaskNotification{
		Engine:      "chatgpt",
		Kind:        "action",
		RawThreadID: "shared",
		DedupSuffix: "local-1",
	}); err != nil {
		t.Fatalf("NotifyEngineTaskEvent local-1: %v", err)
	}

	// 2. Forwarded notifications from verified SourceNodeID="node-B" must overwrite/strip any stale or conflicting node/gw aliases.
	forwardedCases := []struct {
		id    string
		extra string
	}{
		{"remote-1", ""},
		{"remote-2", "&node=node-A"},
		{"remote-3", "&mgy_node=node-A"},
		{"remote-4", "&mgy%5Fnode=node-A&nodeId=local&gateway_id=child"},
	}
	for _, ev := range forwardedCases {
		if err := n.DispatchForwardedPush(context.Background(), PushPayload{
			Title:        "test",
			Body:         "test",
			CascadeID:    "cx_shared",
			Category:     "antigravity_action",
			SourceNodeID: "node-B",
			EventID:      ev.id,
			URL:          "/chatgpt?thread=shared&gw=child" + ev.extra,
		}); err != nil {
			t.Fatalf("DispatchForwardedPush %s: %v", ev.id, err)
		}
	}

	got := rec.Snapshot()
	if len(got) != 5 {
		t.Fatalf("got %d captured payloads, want 5", len(got))
	}

	wantNodes := map[string]string{
		"local-1":  "local",
		"remote-1": "node-B",
		"remote-2": "node-B",
		"remote-3": "node-B",
		"remote-4": "node-B",
	}

	for _, p := range got {
		wantNode := wantNodes[p.EventID]
		if p.SourceNodeID != wantNode {
			t.Fatalf("%s: SourceNodeID = %q, want %q", p.EventID, p.SourceNodeID, wantNode)
		}
		node, gw := extractWebPushRoutingParams(p)
		if node != wantNode || gw != "GW" {
			t.Fatalf("%s: extractWebPushRoutingParams = (%q, %q), want (%q, \"GW\")", p.EventID, node, gw, wantNode)
		}
		u, err := url.Parse(p.URL)
		if err != nil {
			t.Fatalf("%s: url.Parse(%q): %v", p.EventID, p.URL, err)
		}
		q := u.Query()
		if u.Path != "/chatgpt" || q.Get("thread") != "shared" || q.Get("node") != wantNode || q.Get("gw") != "GW" {
			t.Fatalf("%s: raw URL = %q, want thread=shared, node=%s, gw=GW", p.EventID, p.URL, wantNode)
		}
		if q.Get("mgy_node") != "" || q.Get("nodeId") != "" || q.Get("gateway_id") != "" || strings.Contains(p.URL, "node-A") || strings.Contains(p.URL, "child") {
			t.Fatalf("%s: raw URL leaked stale alias: %q", p.EventID, p.URL)
		}
	}

	wpRT.mu.Lock()
	wpBodies := append([][]byte(nil), wpRT.bodies...)
	wpRT.mu.Unlock()
	if len(wpBodies) != 5 {
		t.Fatalf("got %d WebPush deliveries, want 5", len(wpBodies))
	}
	for _, ct := range wpBodies {
		plain, err := decryptWebPushAES128GCMForTest(uaPriv, authSecret, ct)
		if err != nil {
			t.Fatalf("decrypt WebPush: %v", err)
		}
		var wpMsg map[string]any
		if err := json.Unmarshal(plain, &wpMsg); err != nil {
			t.Fatalf("unmarshal WebPush: %v", err)
		}
		evID, _ := wpMsg["event_id"].(string)
		wantNode := wantNodes[evID]
		if wpMsg["node"] != wantNode || wpMsg["gw"] != "GW" || wpMsg["gateway_id"] != "GW" {
			t.Fatalf("WebPush %s fields = %#v, want node=%q gw=GW", evID, wpMsg, wantNode)
		}
		wpURL, _ := wpMsg["url"].(string)
		u, err := url.Parse(wpURL)
		if err != nil || u.Query().Get("node") != wantNode || u.Query().Get("gw") != "GW" || strings.Contains(wpURL, "node-A") {
			t.Fatalf("WebPush %s url = %q, want node=%s and gw=GW", evID, wpURL, wantNode)
		}
	}
}

func TestReview24R4_F03_UnverifiedConflictingURLAliasesNeverPickFirst(t *testing.T) {
	p1 := PushPayload{
		CascadeID: "cx_shared",
		URL:       "/chatgpt?thread=shared&node=node-A&mgy_node=node-B&gw=GW",
	}
	if node, _ := extractWebPushRoutingParams(p1); node != "" {
		t.Fatalf("conflicting unverified URL node aliases silently picked %q; must never pick first alias", node)
	}

	p2 := PushPayload{
		CascadeID: "cx_shared",
		URL:       "/chatgpt?thread=shared&mgy%5Fnode=node-A&nodeId=node-B&gw=GW",
	}
	if node, _ := extractWebPushRoutingParams(p2); node != "" {
		t.Fatalf("conflicting percent-encoded URL node aliases silently picked %q; must never pick first alias", node)
	}

	rec := &r4F03Recorder{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, rec)
	n.SetGatewayIdentity("GW", "Hub")
	err := n.DispatchForwardedPush(context.Background(), PushPayload{
		Title:     "unverified",
		Body:      "conflict",
		CascadeID: "cx_shared",
		Category:  "antigravity_action",
		EventID:   "conflict-no-source",
		URL:       "/chatgpt?thread=shared&node=node-A&mgy_node=node-B",
	})
	if err == nil {
		t.Fatalf("expected DispatchForwardedPush without SourceNodeID and conflicting URL aliases to fail")
	}
	if len(rec.Snapshot()) != 0 {
		t.Fatalf("expected 0 deliveries on conflicting unverified forwarded push, got %d", len(rec.Snapshot()))
	}
}
