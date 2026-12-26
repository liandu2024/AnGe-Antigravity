package notifier

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/config"
)

type flakyChannelSender struct {
	name  string
	mu    sync.Mutex
	fail  bool
	calls atomic.Int32
	sent  atomic.Int32
}

func (s *flakyChannelSender) Send(_ context.Context, _ PushPayload) error {
	s.calls.Add(1)
	s.mu.Lock()
	shouldFail := s.fail
	s.mu.Unlock()
	if shouldFail {
		return errors.New(s.name + ": simulated channel error")
	}
	s.sent.Add(1)
	return nil
}

func (s *flakyChannelSender) setFail(v bool) {
	s.mu.Lock()
	s.fail = v
	s.mu.Unlock()
}

func TestReview23_C13_PartialChannelRetrySkipsAlreadySucceededSender(t *testing.T) {
	senderA := &flakyChannelSender{name: "channel-A", fail: false}
	senderB := &flakyChannelSender{name: "channel-B", fail: true}

	n := NewNotifierWithSender(config.NotificationConfig{
		Enabled:       true,
		SoundAction:   "default",
		SoundComplete: "complete",
	}, senderA)
	n.AddSender(senderB)

	var webSinkCalls atomic.Int32
	n.SetWebAlertSink(func(_, _, _, _ string) {
		webSinkCalls.Add(1)
	})

	ev := EngineTaskNotification{
		Engine:       "chatgpt",
		Kind:         "action",
		RawThreadID:  "thr_partial_retry",
		SessionTitle: "Release Build",
		Summary:      "go test ./...",
		DedupSuffix:  "appr-partial-1",
	}

	// Attempt 1: channel-A and webAlertSink succeed, channel-B fails -> must return non-nil error so retry occurs.
	err1 := n.NotifyEngineTaskEvent(ev)
	if err1 == nil {
		t.Fatalf("C13: expected partial channel failure on attempt 1 to return error for retry, got nil")
	}
	if senderA.sent.Load() != 1 || senderB.sent.Load() != 0 || webSinkCalls.Load() != 1 {
		t.Fatalf("C13: unexpected attempt 1 counts: senderA.sent=%d senderB.sent=%d webSink=%d",
			senderA.sent.Load(), senderB.sent.Load(), webSinkCalls.Load())
	}

	// Flip channel-A to fail and channel-B to succeed: retry of the same event must NOT re-call or re-fail on channel-A or webSink!
	senderA.setFail(true)
	senderB.setFail(false)
	if err2 := n.NotifyEngineTaskEvent(ev); err2 != nil {
		t.Fatalf("C13: retry after partial channel success failed: %v (must skip already-succeeded channel-A)", err2)
	}
	if senderA.calls.Load() != 1 {
		t.Fatalf("C13: already-succeeded channel-A was called %d times, want 1", senderA.calls.Load())
	}
	if senderB.sent.Load() != 1 {
		t.Fatalf("C13: recovered channel-B sent=%d, want 1", senderB.sent.Load())
	}
	if webSinkCalls.Load() != 1 {
		t.Fatalf("C13: webAlertSink called %d times across partial retry, want 1", webSinkCalls.Load())
	}

	// Attempt 3 after all channels succeeded: deduplicated cleanly with zero extra calls.
	if err3 := n.NotifyEngineTaskEvent(ev); err3 != nil {
		t.Fatalf("C13: duplicate after full delivery returned error: %v", err3)
	}
	if senderA.calls.Load() != 1 || senderB.calls.Load() != 2 {
		t.Fatalf("C13: unexpected calls on post-success duplicate: senderA=%d senderB=%d",
			senderA.calls.Load(), senderB.calls.Load())
	}
}

func TestReview23_H04_WebPushAndSWPreserveNodeAndGwParams(t *testing.T) {
	t.Run("go_webpush_preserves_node_and_gw_query_params", func(t *testing.T) {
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

		endpointURL := (&url.URL{Scheme: "https", Host: "push.ange-gravity.invalid", Path: "/wpush/sub-r23"}).String()
		if err := wp.Upsert(WebPushSubscription{
			Endpoint: endpointURL,
			P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
			Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
			DeviceID: "dev-r23",
			Lang:     "zh",
		}); err != nil {
			t.Fatalf("Upsert: %v", err)
		}

		if err := wp.Send(context.Background(), PushPayload{
			Title:     "[Node B] 等待审批",
			Body:      "cargo test",
			Category:  "antigravity_action",
			CascadeID: "cx_b",
			GatewayID: "g1",
			URL:       "/chatgpt?thread=b&node=node-b&gw=g1",
		}); err != nil {
			t.Fatalf("Send: %v", err)
		}

		plain, err := decryptWebPushAES128GCMForTest(uaPriv, authSecret, captureRT.lastBody)
		if err != nil {
			t.Fatalf("decrypt: %v", err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(plain, &decoded); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		gotURL, _ := decoded["url"].(string)
		parsed, err := url.Parse(gotURL)
		if err != nil {
			t.Fatalf("parse url %q: %v", gotURL, err)
		}
		if parsed.Path != "/chatgpt" ||
			parsed.Query().Get("thread") != "b" ||
			parsed.Query().Get("node") != "node-b" ||
			parsed.Query().Get("gw") != "g1" {
			t.Fatalf("H04: WebPush url = %q, want /chatgpt with thread=b, node=node-b, gw=g1", gotURL)
		}
	})

	t.Run("sw_js_cold_start_and_cross_engine_warm_click_preserve_node_and_gw", func(t *testing.T) {
		nodePath, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node not available in PATH")
		}
		swPath := filepath.Clean(filepath.Join("..", "..", "web", "sw.js"))
		script := `
const fs = require("node:fs");
const vm = require("node:vm");
const code = fs.readFileSync(process.argv[1], "utf8");

async function runScenario(existingClients, pushData) {
  const listeners = {};
  let shown = null;
  const opened = [];
  const focused = [];
  const ctx = {
    URL, URLSearchParams, TextEncoder, TextDecoder, Headers,
    Response: class { constructor(b, i = {}) { this.body = b; this.status = i.status || 200; this.headers = new Headers(i.headers || {}); } },
    Request: class { constructor(u) { this.url = u; } },
     indexedDB: { open() { return {}; } },
    caches: { open: async () => ({ addAll: async () => {}, match: async () => null, put: async () => {} }), keys: async () => [], delete: async () => {} },
    crypto: { getRandomValues: (a) => a, subtle: {} },
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
  };
  ctx.self = {
    location: new URL("https://r-hub.ange-gravity.invalid/sw.js"),
    navigator: { language: "zh-CN" },
    crypto: ctx.crypto,
    skipWaiting() {},
    addEventListener(type, fn) { listeners[type] = fn; },
    registration: { showNotification: async (title, opts) => { shown = { title, opts }; } },
    clients: {
      claim() {},
      matchAll: async () => existingClients,
      openWindow: async (u) => { opened.push(u); return { url: u }; },
    },
  };
  vm.runInNewContext(code, ctx);
  const waits = [];
  listeners.push({
    data: { json: () => pushData, text: () => JSON.stringify(pushData) },
    waitUntil(p) { waits.push(p); },
  });
  await Promise.all(waits);
  waits.length = 0;
  listeners.notificationclick({
    notification: { data: shown.opts.data, close() {} },
    waitUntil(p) { waits.push(p); },
  });
  await Promise.all(waits);
  return { shownUrl: shown.opts.data.url, opened, focused };
}

(async () => {
  const cold = await runScenario([], {
    title: "Approve",
    body: "check",
    url: "/chatgpt?thread=b&node=node-b&gw=g1",
  });
  const chatClient = {
    url: "https://r-hub.ange-gravity.invalid/chatgpt?node=node-b",
    focused: false,
    messages: [],
    async focus() { this.focused = true; },
    postMessage(m) { this.messages.push(m); },
  };
  const warmCross = await runScenario([chatClient], {
    title: "AG Ready",
    body: "done",
    cascade_id: "cas-demo",
    url: "/desktop?cascade=cas-demo&node=node-a&gw=g1",
  });
  console.log(JSON.stringify({ cold, warmCross, chatClientFocused: chatClient.focused }));
})().catch((e) => { console.error(e); process.exit(1); });
`
		cmd := exec.Command(nodePath, "-e", script, swPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node sw.js check failed: %v\n%s", err, string(out))
		}
		var res struct {
			Cold struct {
				ShownURL string   `json:"shownUrl"`
				Opened   []string `json:"opened"`
			} `json:"cold"`
			WarmCross struct {
				ShownURL string   `json:"shownUrl"`
				Opened   []string `json:"opened"`
			} `json:"warmCross"`
			ChatClientFocused bool `json:"chatClientFocused"`
		}
		if err := json.Unmarshal(out, &res); err != nil {
			t.Fatalf("unmarshal node output %q: %v", string(out), err)
		}

		if len(res.Cold.Opened) != 1 {
			t.Fatalf("H04 cold start: expected 1 openWindow call, got %+v", res.Cold)
		}
		uCold, err := url.Parse(res.Cold.Opened[0])
		if err != nil || uCold.Path != "/chatgpt" ||
			uCold.Query().Get("thread") != "b" ||
			uCold.Query().Get("node") != "node-b" ||
			uCold.Query().Get("gw") != "g1" {
			t.Fatalf("H04 cold start opened %q, want /chatgpt?thread=b&node=node-b&gw=g1", res.Cold.Opened[0])
		}

		if len(res.WarmCross.Opened) != 1 || res.ChatClientFocused {
			t.Fatalf("H04 warm cross-engine click: expected openWindow(/desktop?...) without focusing mismatched /chatgpt tab, got opened=%v chatFocused=%t",
				res.WarmCross.Opened, res.ChatClientFocused)
		}
		uWarm, err := url.Parse(res.WarmCross.Opened[0])
		if err != nil || uWarm.Path != "/desktop" ||
			uWarm.Query().Get("cascade") != "cas-demo" ||
			uWarm.Query().Get("node") != "node-a" ||
			uWarm.Query().Get("gw") != "g1" ||
			strings.HasPrefix(uWarm.Path, "/desktop/c/") {
			t.Fatalf("H04 warm cross-engine opened %q, want /desktop?cascade=cas-demo&node=node-a&gw=g1", res.WarmCross.Opened[0])
		}
	})
}
