package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

type captureGatewayPushSender struct {
	mu       sync.Mutex
	payloads []notifier.PushPayload
}

func (c *captureGatewayPushSender) Send(_ context.Context, p notifier.PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
	return nil
}

func (c *captureGatewayPushSender) Snapshot() []notifier.PushPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]notifier.PushPayload(nil), c.payloads...)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestC13_GatewayEngineRuntimeCodexRetryAndApprovalDedup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)

	sender := &captureGatewayPushSender{}
	notif := notifier.NewNotifierWithSender(config.NotificationConfig{
		Enabled:       true,
		SoundAction:   "default",
		SoundComplete: "complete",
	}, sender)
	notif.SetGatewayIdentity("gw-c13", "Local Mac")

	insp := inspector.NewInspector(time.Hour)
	p := proxy.NewProxy(insp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctrl := newEngineRuntimeController(engineRuntimeDeps{
		RootCtx:  ctx,
		Headless: false,
		Proxy:    p,
		Notifier: notif,
		Version:  "1.7.0-test",
	}, auth.EngineRuntimeConfig{
		AntigravityEnabled:     false,
		ChatGPTEnabled:         true,
		DefaultEngine:          auth.EngineChatGPT,
		EffectiveDefaultEngine: auth.EngineChatGPT,
	})
	defer ctrl.Shutdown()

	st := ctrl.CodexService().State()

	// 1. Transient willRetry:true error followed by completed turn must emit exactly 1 "done" push (0 "error" pushes).
	st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"thr_retry","turn":{"id":"turn_r1","status":"inProgress"}}`))
	st.HandleNotification("error", json.RawMessage(`{"threadId":"thr_retry","turnId":"turn_r1","willRetry":true,"error":{"message":"rate limit retrying"}}`))
	st.HandleNotification("item/completed", json.RawMessage(`{"threadId":"thr_retry","turnId":"turn_r1","item":{"id":"m1","type":"agentMessage","text":"Retry succeeded cleanly"}}`))
	st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"thr_retry","turn":{"id":"turn_r1","status":"completed","error":null}}`))
	_ = ctrl.CodexService().FlushAlerts(context.Background())

	got1 := sender.Snapshot()
	if len(got1) != 1 || got1[0].Category != "antigravity_complete" {
		t.Fatalf("C13: expected 1 antigravity_complete push after willRetry:true -> completed, got %d: %+v", len(got1), got1)
	}

	// 2. Two distinct approvals on the same thread with identical >32-char command text must deliver 2 pushes,
	// while duplicate delivery of the first approval must deliver 0 extra pushes.
	sameLongCmd := "cargo test --workspace --all-targets -- --nocapture"
	reqA := json.RawMessage(fmt.Sprintf(`{"threadId":"thr_appr","turnId":"t1","itemId":"i1","command":%q}`, sameLongCmd))
	reqB := json.RawMessage(fmt.Sprintf(`{"threadId":"thr_appr","turnId":"t1","itemId":"i2","command":%q}`, sameLongCmd))

	st.HandleServerRequest(json.RawMessage(`501`), "item/commandExecution/requestApproval", reqA)
	st.HandleServerRequest(json.RawMessage(`501`), "item/commandExecution/requestApproval", reqA) // duplicate
	st.HandleServerRequest(json.RawMessage(`502`), "item/commandExecution/requestApproval", reqB) // distinct
	_ = ctrl.CodexService().FlushAlerts(context.Background())

	got2 := sender.Snapshot()
	if len(got2) != 3 {
		t.Fatalf("C13: expected 3 total pushes (1 done + 2 distinct action approvals), got %d: %+v", len(got2), got2)
	}
	if got2[1].Category != "antigravity_action" || got2[2].Category != "antigravity_action" {
		t.Fatalf("C13: expected both approvals to push antigravity_action, got %+v", got2[1:])
	}
}

func TestC14_ColdStartGPTOnlyAndEngineSwitchShareSingleNotifier(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)

	// Intercept any FCM HTTP calls purely in memory (zero TCP sockets).
	var fcmDelivered atomic.Int32
	origTransport := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Host, "fcm.mock.invalid") {
			fcmDelivered.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"success":1,"failure":0}`)),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true,"status":200}`)),
		}, nil
	})
	defer func() { http.DefaultTransport = origTransport }()

	runScenario := func(t *testing.T, name string, initialCfg auth.EngineRuntimeConfig, switchConfigs []auth.EngineRuntimeConfig) {
		t.Helper()
		subDir := filepath.Join(dir, name)
		fcmDelivered.Store(0)

		authStore, err := auth.NewAuthStore(filepath.Join(subDir, "devices.json"))
		if err != nil {
			t.Fatalf("NewAuthStore: %v", err)
		}
		defer authStore.Close()

		rawTok := "tok-" + name
		if err := authStore.AddDevice(auth.PairedDevice{
			DeviceID:   "dev-" + name,
			DeviceName: "Test Phone",
			Platform:   "android",
			TokenHash:  auth.HashToken(rawTok),
			CreatedAt:  time.Now(),
			LastSeenAt: time.Now(),
		}); err != nil {
			t.Fatalf("AddDevice: %v", err)
		}

		authHandler := auth.NewAuthHandler(authStore, auth.NewPairingManager(), "127.0.0.1", 58900, false)
		defer authHandler.Close()

		insp := inspector.NewInspector(time.Hour)
		p := proxy.NewProxy(insp)
		p.SetGatewayIdentity("gw-"+name, "Mac")

		pushStore, err := notifier.NewPushDeviceStore(filepath.Join(subDir, "push_devices.json"))
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		apnsRelayURL := "https:" + "//apns.mock.invalid"
		fcmEndpointURL := "https:" + "//fcm.mock.invalid/fcm/send"
		notif := notifier.NewNotifier(config.NotificationConfig{
			Enabled:     false,
			APNSEnabled: true,
			FCMEnabled:  true,
			FCMEndpoint: fcmEndpointURL,
			FCMServerKey: "mock-server-key",
		})
		notif.SetGatewayIdentity("gw-"+name, "Mac")
		notif.SetAlertPreferencesStore(notifier.NewAlertPreferencesStore(filepath.Join(subDir, "prefs.json")))
		notif.AttachPushStore(pushStore)
		apnsClient := notifier.NewAPNsRelayClient(apnsRelayURL, pushStore)
		notif.AttachAPNsClient(apnsClient, false)
		wpClient, err := notifier.NewWebPushClient(
			filepath.Join(subDir, "vapid.json"),
			filepath.Join(subDir, "webpush_subs.json"),
			"mailto:test@ange-gravity.local",
		)
		if err != nil {
			t.Fatalf("NewWebPushClient: %v", err)
		}
		notif.AttachWebPushClient(wpClient)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// Note: Do NOT manually call p.SetNotificationSink(notif) in the test; engineCtrl / router setup MUST bind it
		// even when AntigravityEnabled == false (GPT-only cold start)!
		ctrl := newEngineRuntimeController(engineRuntimeDeps{
			RootCtx:         ctx,
			Headless:        false,
			Inspector:       insp,
			Proxy:           p,
			Notifier:        notif,
			Version:         "1.7.0-test",
			CLIBinPath:      filepath.Join(subDir, "nonexistent-agy"),
			LaunchctlRunner: func(context.Context, bool) error { return nil },
		}, initialCfg)
		defer ctrl.Shutdown()
		ctrl.RequestAntigravityWatcher()
		// Avoid spawning real codex daemon in unit test by pointing CodexBinPath to a missing path.
		initialCfg.CodexBinPath = filepath.Join(subDir, "nonexistent-codex")
		ctrl.ApplyConfig(initialCfg)

		router := buildRouterWithOptions(
			authStore,
			authHandler,
			p,
			insp,
			time.Now(),
			web.Handler(),
			auth.AuthPolicy{ListenLoopback: false},
			routerOptions{
				CodexService:   ctrl.CodexService(),
				EngineConfigFn: ctrl.Config,
			},
		)

		doAuthed := func(method, target, body string) *httptest.ResponseRecorder {
			var rdr io.Reader
			if body != "" {
				rdr = strings.NewReader(body)
			}
			req := httptest.NewRequest(method, target, rdr)
			req.RemoteAddr = "198.51.100.42:52000"
			req.Header.Set("Authorization", "Bearer "+rawTok)
			if body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec
		}

		// 1. Proxy sink must already be the exact shared Notifier instance on cold start!
		if gotSink, _ := p.NotificationSink().(*notifier.Notifier); gotSink != notif {
			t.Fatalf("[%s] C14: p.NotificationSink() = %p, want shared notif %p", name, gotSink, notif)
		}

		// 2. WebPush VAPID key & subscription registration must succeed (not 503).
		recVapid := doAuthed(http.MethodGet, "/api/v1/push/vapid-key", "")
		if recVapid.Code != http.StatusOK {
			t.Fatalf("[%s] C14: GET /api/v1/push/vapid-key = %d (%s), want 200", name, recVapid.Code, recVapid.Body.String())
		}
		uaPriv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		var pubBytes [65]byte
		pubBytes[0] = 0x04
		uaPriv.PublicKey.X.FillBytes(pubBytes[1:33])
		uaPriv.PublicKey.Y.FillBytes(pubBytes[33:65])
		p256dh := base64.RawURLEncoding.EncodeToString(pubBytes[:])
		authSec := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef"))
		wpEndpoint := "https:" + "//webpush.mock.invalid/sub/" + name
		recWebSub := doAuthed(http.MethodPost, "/api/v1/push/web-subscribe", fmt.Sprintf(`{"endpoint":%q,"keys":{"p256dh":%q,"auth":%q}}`, wpEndpoint, p256dh, authSec))
		if recWebSub.Code != http.StatusOK {
			t.Fatalf("[%s] C14: POST /api/v1/push/web-subscribe = %d (%s), want 200", name, recWebSub.Code, recWebSub.Body.String())
		}

		// 3. Android FCM token registration must bind onto the SAME shared notif (never creating a 2nd Notifier!).
		recFCM := doAuthed(http.MethodPost, "/api/v1/device/push-token", `{"platform":"android","fcm_token":"fcm_tok_1234567890","lang":"zh"}`)
		if recFCM.Code != http.StatusOK {
			t.Fatalf("[%s] C14: POST /api/v1/device/push-token (android) = %d (%s), want 200", name, recFCM.Code, recFCM.Body.String())
		}
		if gotSink, _ := p.NotificationSink().(*notifier.Notifier); gotSink != notif {
			t.Fatalf("[%s] C14: Android FCM registration replaced Notifier (%p != %p)!", name, gotSink, notif)
		}

		// 4. Updating alert preferences via POST /api/v1/push/preferences must update the shared notif (not 503).
		recPrefs := doAuthed(http.MethodPost, "/api/v1/push/preferences", `{"task_completion":false}`)
		if recPrefs.Code != http.StatusOK {
			t.Fatalf("[%s] C14: POST /api/v1/push/preferences = %d (%s), want 200", name, recPrefs.Code, recPrefs.Body.String())
		}
		if notif.AlertPreferences().TaskCompletion {
			t.Fatalf("[%s] C14: expected shared notif TaskCompletion=false after POST /api/v1/push/preferences", name)
		}

		// 5. Dynamic engine switches must keep the exact same single Notifier wired end-to-end.
		for _, nextCfg := range switchConfigs {
			nextCfg.CodexBinPath = filepath.Join(subDir, "nonexistent-codex")
			ctrl.ApplyConfig(nextCfg)
			if gotSink, _ := p.NotificationSink().(*notifier.Notifier); gotSink != notif {
				t.Fatalf("[%s] C14: engine switch detached or replaced Notifier (%p != %p)", name, gotSink, notif)
			}
		}

		// 6. Trigger Codex completion ("done", suppressed by task_completion=false) then approval ("action", delivered 1x).
		st := ctrl.CodexService().State()
		st.StartAlerts()
		st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"thr_c14","turn":{"id":"t1","status":"inProgress"}}`))
		st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"thr_c14","turn":{"id":"t1","status":"completed"}}`))
		_ = ctrl.CodexService().FlushAlerts(context.Background())
		if got := fcmDelivered.Load(); got != 0 {
			t.Fatalf("[%s] C14: expected 0 FCM pushes for done when task_completion=false, got %d", name, got)
		}

		st.HandleServerRequest(json.RawMessage(`8801`), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"thr_c14","turnId":"t2","itemId":"i1","command":"go test ./..."}`))
		_ = ctrl.CodexService().FlushAlerts(context.Background())
		if got := fcmDelivered.Load(); got != 1 {
			t.Fatalf("[%s] C14: expected exactly 1 FCM push for Codex approval on shared Notifier, got %d", name, got)
		}
	}

	gptOnly := auth.EngineRuntimeConfig{AntigravityEnabled: false, ChatGPTEnabled: true, DefaultEngine: auth.EngineChatGPT, EffectiveDefaultEngine: auth.EngineChatGPT}
	agyOnly := auth.EngineRuntimeConfig{AntigravityEnabled: true, ChatGPTEnabled: false, DefaultEngine: auth.EngineAntigravity, EffectiveDefaultEngine: auth.EngineAntigravity}
	dualCfg := auth.EngineRuntimeConfig{AntigravityEnabled: true, ChatGPTEnabled: true, DefaultEngine: auth.EngineChatGPT, EffectiveDefaultEngine: auth.EngineChatGPT}

	t.Run("gpt_only_cold_start", func(t *testing.T) {
		runScenario(t, "gpt_only", gptOnly, nil)
	})
	t.Run("antigravity_only_cold_start", func(t *testing.T) {
		runScenario(t, "agy_only", agyOnly, nil)
	})
	t.Run("dual_engine_and_dynamic_switches", func(t *testing.T) {
		runScenario(t, "dual_switch", gptOnly, []auth.EngineRuntimeConfig{dualCfg, agyOnly, gptOnly})
	})
}

func TestC15_RelayChatGPTBootstrapPreservesThreadAndFollowsInnerRedirects(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dir)

	authStore, err := auth.NewAuthStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	e2eeID, err := e2ee.LoadOrCreateIdentity(dir)
	if err != nil {
		t.Fatalf("LoadOrCreateIdentity: %v", err)
	}

	deviceID := "dev-relay-c15"
	rawTok := "relay-tok-c15"
	aesKey := bytes.Repeat([]byte{0x42}, e2ee.KeySize)
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   deviceID,
		DeviceName: "Relay Browser",
		Platform:   "web",
		TokenHash:  auth.HashToken(rawTok),
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(aesKey),
		E2EEReady:  true,
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	authHandler := auth.NewAuthHandler(authStore, auth.NewPairingManager(), "127.0.0.1", 58900, false)
	defer authHandler.Close()
	authHandler.SetE2EEIdentity(e2eeID)
	authHandler.SetForceE2EE(true)

	insp := inspector.NewInspector(time.Hour)
	p := proxy.NewProxy(insp)

	curCfg := auth.EngineRuntimeConfig{
		AntigravityEnabled:     true,
		ChatGPTEnabled:         true,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	}

	router := buildRouterWithOptions(
		authStore,
		authHandler,
		p,
		insp,
		time.Now(),
		web.Handler(),
		auth.AuthPolicy{ListenLoopback: false},
		routerOptions{
			EngineConfigFn: func() auth.EngineRuntimeConfig { return curCfg },
		},
	)
	relayHandler := wrapForceE2EEHandler(router, false)

	// 1. Outer relay GET /chatgpt?thread=demo in dual-engine mode returns 200 E2EE bootstrap shell
	// that dynamically selects /chatgpt (NEVER hardcoded var target = "/desktop" + ...).
	outerReq := httptest.NewRequest(http.MethodGet, "/chatgpt?thread=demo", nil)
	outerReq.RemoteAddr = "203.0.113.55:443"
	outerReq.Header.Set("X-Forwarded-Proto", "https")
	outerRec := httptest.NewRecorder()
	relayHandler.ServeHTTP(outerRec, outerReq)
	if outerRec.Code != http.StatusOK {
		t.Fatalf("C15: outer relay GET /chatgpt?thread=demo status = %d, want 200", outerRec.Code)
	}
	shellHTML := outerRec.Body.String()
	if strings.Contains(shellHTML, `var target = "/desktop"`) {
		t.Fatalf("C15: relay bootstrap shell still hardcodes /desktop target instead of honoring /chatgpt entry path")
	}
	if !strings.Contains(shellHTML, `"/chatgpt"`) || !strings.Contains(shellHTML, "replaceState") {
		t.Fatalf("C15: relay bootstrap shell must support /chatgpt entry target and history.replaceState redirect sync")
	}

	// Helper to execute an encrypted inner GET over POST /api/v1/e2ee/rpc (zero sockets).
	var reqSeq atomic.Uint64
	doEncryptedInnerGet := func(innerPath string) (int, map[string]string, string) {
		t.Helper()
		seq := reqSeq.Add(1)
		innerReq := e2ee.InnerHTTPRequest{
			Method: http.MethodGet,
			Path:   innerPath,
			Headers: map[string]string{
				"Authorization": "Bearer " + rawTok,
				"Accept":        "text/html",
			},
			TSMs:  time.Now().UnixMilli(),
			ReqID: fmt.Sprintf("c15-req-%016x", seq),
		}
		plain, err := json.Marshal(innerReq)
		if err != nil {
			t.Fatalf("marshal innerReq: %v", err)
		}
		cipherBytes, err := e2ee.Encrypt(aesKey, plain, e2ee.FrameAAD(deviceID, "c2s"))
		if err != nil {
			t.Fatalf("e2ee.Encrypt: %v", err)
		}
		rpcReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(cipherBytes))
		rpcReq.RemoteAddr = "203.0.113.55:443"
		rpcReq.Header.Set("X-Forwarded-Proto", "https")
		rpcReq.Header.Set(e2ee.HeaderDeviceID, deviceID)
		rpcRec := httptest.NewRecorder()
		relayHandler.ServeHTTP(rpcRec, rpcReq)
		if rpcRec.Code != http.StatusOK {
			t.Fatalf("outer /api/v1/e2ee/rpc status = %d: %s", rpcRec.Code, rpcRec.Body.String())
		}
		respPlain, err := e2ee.Decrypt(aesKey, rpcRec.Body.Bytes(), e2ee.FrameAAD(deviceID, "s2c"))
		if err != nil {
			t.Fatalf("e2ee.Decrypt: %v", err)
		}
		var innerResp e2ee.InnerHTTPResponse
		if err := json.Unmarshal(respPlain, &innerResp); err != nil {
			t.Fatalf("unmarshal InnerHTTPResponse: %v", err)
		}
		var decodedBody []byte
		if innerResp.BodyB64 != "" {
			decodedBody, _ = base64.StdEncoding.DecodeString(innerResp.BodyB64)
		}
		return innerResp.Status, innerResp.Headers, string(decodedBody)
	}

	// 2. Dual-engine inner encrypted GET /chatgpt?thread=demo returns ChatGPT · Codex HTML directly.
	stChatDual, _, bodyChatDual := doEncryptedInnerGet("/chatgpt?thread=demo")
	if stChatDual != http.StatusOK || !strings.Contains(bodyChatDual, "<title>ChatGPT · Codex</title>") {
		t.Fatalf("C15: dual-engine inner GET /chatgpt?thread=demo status=%d, expected ChatGPT · Codex shell", stChatDual)
	}

	// 3. Switch to GPT-only mode: inner GET /?thread=demo and inner GET /desktop?thread=demo must redirect 302
	// to /chatgpt?thread=demo (preserving ?thread=demo!), and following that target returns ChatGPT · Codex HTML.
	curCfg = auth.EngineRuntimeConfig{
		AntigravityEnabled:     false,
		ChatGPTEnabled:         true,
		DefaultEngine:          auth.EngineChatGPT,
		EffectiveDefaultEngine: auth.EngineChatGPT,
	}

	for _, startPath := range []string{"/?thread=demo", "/desktop?thread=demo"} {
		st, hdrs, _ := doEncryptedInnerGet(startPath)
		loc := hdrs["Location"]
		if loc == "" {
			loc = hdrs["location"]
		}
		if st != http.StatusFound || loc != "/chatgpt?thread=demo" {
			t.Fatalf("C15: GPT-only inner GET %s -> status=%d Location=%q, want 302 Location=/chatgpt?thread=demo", startPath, st, loc)
		}
		stFollow, _, bodyFollow := doEncryptedInnerGet(loc)
		if stFollow != http.StatusOK || !strings.Contains(bodyFollow, "<title>ChatGPT · Codex</title>") {
			t.Fatalf("C15: following encrypted redirect %s -> status=%d, expected ChatGPT · Codex shell", loc, stFollow)
		}
	}
}
