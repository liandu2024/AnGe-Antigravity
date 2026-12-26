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
	"testing"
)

type webPushCaptureTransport struct {
	lastBody []byte
}

func (rt *webPushCaptureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		rt.lastBody, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	return &http.Response{
		StatusCode: http.StatusCreated,
		Header:     make(http.Header),
		Body:       io.NopCloser(http.NoBody),
		Request:    req,
	}, nil
}

func TestH04_WebPushDefaultOpenURLUsesRelaySafeWorkbenchQuery(t *testing.T) {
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

	endpointURL := (&url.URL{Scheme: "https", Host: "push.ange-gravity.invalid", Path: "/wpush/sub-h04"}).String()
	if err := wp.Upsert(WebPushSubscription{
		Endpoint: endpointURL,
		P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
		DeviceID: "dev-h04",
		Lang:     "zh",
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	cases := []struct {
		name      string
		cascadeID string
		wantURL   string
	}{
		{
			name:      "antigravity cascade uses /desktop?cascade=",
			cascadeID: "sample-cid-123",
			wantURL:   "/desktop?cascade=sample-cid-123",
		},
		{
			name:      "codex thread uses /chatgpt?thread=",
			cascadeID: "cx_thread-demo-42",
			wantURL:   "/chatgpt?thread=thread-demo-42",
		},
		{
			name:      "empty cascade falls back to root /",
			cascadeID: "",
			wantURL:   "/",
		},
	}

	for _, tc := range cases {
		captureRT.lastBody = nil
		if err := wp.Send(context.Background(), PushPayload{
			Title:     "状态更新",
			Body:      "测试 H04 深链",
			Category:  "antigravity_complete",
			CascadeID: tc.cascadeID,
		}); err != nil {
			t.Fatalf("%s: Send failed: %v", tc.name, err)
		}
		plain, err := decryptWebPushAES128GCMForTest(uaPriv, authSecret, captureRT.lastBody)
		if err != nil {
			t.Fatalf("%s: decrypt failed: %v", tc.name, err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(plain, &decoded); err != nil {
			t.Fatalf("%s: unmarshal failed: %v", tc.name, err)
		}
		if got := decoded["url"]; got != tc.wantURL {
			t.Fatalf("%s: url = %v, want %q (payload=%#v)", tc.name, got, tc.wantURL, decoded)
		}
	}
}
