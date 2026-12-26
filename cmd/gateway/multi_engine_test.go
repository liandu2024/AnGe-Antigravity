package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/codex"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestMultiEngineRouting_RedirectsDeepLinksReadyzStatusAndQuotas(t *testing.T) {
	dir := t.TempDir()
	store, err := auth.NewAuthStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	rawTok := "paired-device-tok-wave1"
	if err := store.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-1",
		DeviceName: "iPhone 17 Pro",
		Platform:   "ios",
		TokenHash:  auth.HashToken(rawTok),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	authHandler := auth.NewAuthHandler(store, auth.NewPairingManager(), "127.0.0.1", 58900, false)
	defer authHandler.Close()

	insp := inspector.NewInspector(time.Hour)
	p := proxy.NewProxy(insp)
	codexSvc := codex.NewService(codex.ServiceConfig{
		HomeDir:        dir,
		CodexHome:      filepath.Join(dir, ".codex"),
		GOOS:           "darwin",
		GatewayVersion: "1.8.0-test",
	})

	curCfg := auth.EngineRuntimeConfig{
		AntigravityEnabled:     true,
		ChatGPTEnabled:         false,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	}

	p.SetEnginesStatusProvider(func() *proxy.GatewayEnginesStatus {
		return &proxy.GatewayEnginesStatus{
			EnabledEngines: curCfg.EnabledEngines(),
			DefaultEngine:  curCfg.EffectiveDefaultEngine,
			Antigravity: proxy.GatewayAntigravityEngine{
				Enabled: curCfg.AntigravityEnabled,
				Healthy: false,
			},
			ChatGPT: proxy.GatewayChatGPTEngine{
				Enabled:          curCfg.ChatGPTEnabled,
				Healthy:          curCfg.ChatGPTEnabled,
				TakeoverState:    codex.TakeoverAttached,
				PendingApprovals: 3,
				RunningCount:     1,
				Version:          "codex-cli 0.179.0",
			},
		}
	})

	router := buildRouterWithOptions(
		store,
		authHandler,
		p,
		insp,
		time.Now(),
		web.Handler(),
		auth.AuthPolicy{ListenLoopback: true},
		routerOptions{
			CodexService:   codexSvc,
			EngineConfigFn: func() auth.EngineRuntimeConfig { return curCfg },
		},
	)

	// 1. When chatgpt is disabled: GET /chatgpt -> 302 /desktop
	reqChatDisabled := httptest.NewRequest(http.MethodGet, "/chatgpt", nil)
	reqChatDisabled.RemoteAddr = "127.0.0.1:54321"
	recChatDisabled := httptest.NewRecorder()
	router.ServeHTTP(recChatDisabled, reqChatDisabled)
	if recChatDisabled.Code != http.StatusFound || recChatDisabled.Header().Get("Location") != "/desktop" {
		t.Fatalf("expected 302 -> /desktop when chatgpt disabled, got %d loc=%q", recChatDisabled.Code, recChatDisabled.Header().Get("Location"))
	}

	// 2. Deep-link GET /c/cx_thr_xyz99 -> 302 /chatgpt?thread=thr_xyz99
	reqDeepLink := httptest.NewRequest(http.MethodGet, "/c/cx_thr_xyz99?gw=gw1", nil)
	reqDeepLink.RemoteAddr = "127.0.0.1:54321"
	recDeepLink := httptest.NewRecorder()
	router.ServeHTTP(recDeepLink, reqDeepLink)
	if recDeepLink.Code != http.StatusFound || recDeepLink.Header().Get("Location") != "/chatgpt?thread=thr_xyz99&gw=gw1" {
		t.Fatalf("expected /c/cx_ deep-link 302 -> /chatgpt?thread=thr_xyz99&gw=gw1, got %d loc=%q", recDeepLink.Code, recDeepLink.Header().Get("Location"))
	}

	// 3. Switch config to ChatGPT-only (Antigravity disabled):
	curCfg = auth.EngineRuntimeConfig{
		AntigravityEnabled:     false,
		ChatGPTEnabled:         true,
		DefaultEngine:          auth.EngineChatGPT,
		EffectiveDefaultEngine: auth.EngineChatGPT,
	}

	reqDeskDisabled := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	reqDeskDisabled.RemoteAddr = "127.0.0.1:54321"
	recDeskDisabled := httptest.NewRecorder()
	router.ServeHTTP(recDeskDisabled, reqDeskDisabled)
	if recDeskDisabled.Code != http.StatusFound || recDeskDisabled.Header().Get("Location") != "/chatgpt" {
		t.Fatalf("expected 302 -> /chatgpt when antigravity disabled, got %d loc=%q", recDeskDisabled.Code, recDeskDisabled.Header().Get("Location"))
	}

	reqChatOK := httptest.NewRequest(http.MethodGet, "/chatgpt", nil)
	reqChatOK.Host = "127.0.0.1:58900"
	reqChatOK.RemoteAddr = "127.0.0.1:54321"
	recChatOK := httptest.NewRecorder()
	router.ServeHTTP(recChatOK, reqChatOK)
	if recChatOK.Code != http.StatusOK || !strings.Contains(recChatOK.Body.String(), "ChatGPT · Codex") {
		t.Fatalf("expected 200 /chatgpt HTML, got %d body=%.120s", recChatOK.Code, recChatOK.Body.String())
	}

	// Relay static whitelist verification for /_chatgpt/assets/app.js?v=1
	relayHandler := e2ee.RelayGuardMiddleware(router)
	reqRelayAsset := httptest.NewRequest(http.MethodGet, "/_chatgpt/assets/app.js?v=1", nil)
	reqRelayAsset = reqRelayAsset.WithContext(e2ee.WithRelayTransport(context.Background()))
	recRelayAsset := httptest.NewRecorder()
	relayHandler.ServeHTTP(recRelayAsset, reqRelayAsset)
	if recRelayAsset.Code != http.StatusOK || !strings.Contains(recRelayAsset.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected 200 immutable asset over relay static whitelist, got %d cc=%q", recRelayAsset.Code, recRelayAsset.Header().Get("Cache-Control"))
	}

	// /gateway/status reports connected + structured engines badge counts when ChatGPT is healthy & Antigravity disabled
	reqStatus := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	reqStatus.Header.Set("Authorization", "Bearer "+rawTok)
	reqStatus.RemoteAddr = "198.51.100.20:51111"
	recStatus := httptest.NewRecorder()
	router.ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status = %d: %s", recStatus.Code, recStatus.Body.String())
	}
	var gwSt proxy.GatewayStatus
	if err := json.Unmarshal(recStatus.Body.Bytes(), &gwSt); err != nil {
		t.Fatalf("decode /gateway/status: %v", err)
	}
	if gwSt.Status != "connected" || gwSt.Engines == nil ||
		gwSt.Engines.Antigravity.Enabled || !gwSt.Engines.ChatGPT.Enabled ||
		gwSt.Engines.ChatGPT.PendingApprovals != 3 {
		t.Fatalf("unexpected multi-engine /gateway/status: %+v (engines=%+v)", gwSt, gwSt.Engines)
	}

	// /api/v1/cockpit/quotas?engine=chatgpt succeeds without Antigravity upstream
	_ = os.MkdirAll(filepath.Join(dir, ".codex"), 0700)
	reqQuotas := httptest.NewRequest(http.MethodGet, "/api/v1/cockpit/quotas?engine=chatgpt", nil)
	reqQuotas.Header.Set("Authorization", "Bearer "+rawTok)
	reqQuotas.RemoteAddr = "198.51.100.20:51111"
	recQuotas := httptest.NewRecorder()
	router.ServeHTTP(recQuotas, reqQuotas)
	if recQuotas.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/cockpit/quotas?engine=chatgpt = %d: %s", recQuotas.Code, recQuotas.Body.String())
	}

	// 4. Dual-engine root `/` 3-tier preference: explicit ?engine= > mgy_active_engine cookie > /admin defaultEngine
	curCfg = auth.EngineRuntimeConfig{
		AntigravityEnabled:     true,
		ChatGPTEnabled:         true,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	}

	// 4a. Default is Antigravity, but device cookie remembers "chatgpt" -> GET / redirects 302 to /chatgpt
	reqRootCookieChat := httptest.NewRequest(http.MethodGet, "/", nil)
	reqRootCookieChat.Host = "127.0.0.1:58900"
	reqRootCookieChat.RemoteAddr = "127.0.0.1:54321"
	reqRootCookieChat.AddCookie(&http.Cookie{Name: "mgy_active_engine", Value: "chatgpt"})
	recRootCookieChat := httptest.NewRecorder()
	router.ServeHTTP(recRootCookieChat, reqRootCookieChat)
	if recRootCookieChat.Code != http.StatusFound || recRootCookieChat.Header().Get("Location") != "/chatgpt" {
		t.Fatalf("expected GET / with mgy_active_engine=chatgpt cookie to 302 -> /chatgpt, got %d loc=%q", recRootCookieChat.Code, recRootCookieChat.Header().Get("Location"))
	}

	// 4b. Explicit ?engine=antigravity overrides mgy_active_engine=chatgpt cookie
	reqRootExplicitAg := httptest.NewRequest(http.MethodGet, "/?engine=antigravity", nil)
	reqRootExplicitAg.Host = "127.0.0.1:58900"
	reqRootExplicitAg.RemoteAddr = "127.0.0.1:54321"
	reqRootExplicitAg.AddCookie(&http.Cookie{Name: "mgy_active_engine", Value: "chatgpt"})
	recRootExplicitAg := httptest.NewRecorder()
	router.ServeHTTP(recRootExplicitAg, reqRootExplicitAg)
	if recRootExplicitAg.Code == http.StatusFound {
		t.Fatalf("expected GET /?engine=antigravity NOT to redirect to /chatgpt, got 302 -> %q", recRootExplicitAg.Header().Get("Location"))
	}

	// 4c. Default is ChatGPT, but device cookie remembers "antigravity" -> GET / stays on Antigravity
	curCfg.DefaultEngine = auth.EngineChatGPT
	curCfg.EffectiveDefaultEngine = auth.EngineChatGPT
	reqRootCookieAg := httptest.NewRequest(http.MethodGet, "/", nil)
	reqRootCookieAg.Header.Set("Authorization", "Bearer "+rawTok)
	reqRootCookieAg.RemoteAddr = "198.51.100.20:51111"
	reqRootCookieAg.AddCookie(&http.Cookie{Name: "mgy_active_engine", Value: "antigravity"})
	recRootCookieAg := httptest.NewRecorder()
	router.ServeHTTP(recRootCookieAg, reqRootCookieAg)
	if recRootCookieAg.Code == http.StatusFound {
		t.Fatalf("expected GET / with mgy_active_engine=antigravity cookie NOT to redirect to /chatgpt, got 302 -> %q", recRootCookieAg.Header().Get("Location"))
	}
}
