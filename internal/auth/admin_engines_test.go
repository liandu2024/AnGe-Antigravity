package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeEngineConfig_MigrationValidationAndFallback(t *testing.T) {
	// 1. v1.7.0 zero-disruption migration (both nil -> antigravity=true, chatgpt=false, default="antigravity")
	rt, _, mutated, err := NormalizeEngineConfig(AdminConsoleConfig{}, false)
	if err != nil {
		t.Fatalf("unexpected error on nil defaults: %v", err)
	}
	if mutated || !rt.AntigravityEnabled || rt.ChatGPTEnabled || rt.DefaultEngine != EngineAntigravity || rt.EffectiveDefaultEngine != EngineAntigravity {
		t.Fatalf("unexpected v1.7.0 default migration: %+v (mutated=%v)", rt, mutated)
	}

	// 2. Reject double-false on API updates (selfHealOnDiskLoad=false)
	_, _, _, err = NormalizeEngineConfig(AdminConsoleConfig{
		AntigravityEnabled: boolPtr(false),
		ChatGPTEnabled:     boolPtr(false),
	}, false)
	if err == nil || err != ErrAtLeastOneEngineRequired {
		t.Fatalf("expected ErrAtLeastOneEngineRequired on double-false API update, got %v", err)
	}

	// 3. Self-heal double-false on disk load (selfHealOnDiskLoad=true)
	rtHealed, healedCfg, healed, err := NormalizeEngineConfig(AdminConsoleConfig{
		AntigravityEnabled: boolPtr(false),
		ChatGPTEnabled:     boolPtr(false),
		DefaultEngine:      EngineChatGPT,
	}, true)
	if err != nil || !healed {
		t.Fatalf("expected disk self-heal without error, got healed=%v err=%v", healed, err)
	}
	if !rtHealed.AntigravityEnabled || rtHealed.ChatGPTEnabled || rtHealed.EffectiveDefaultEngine != EngineAntigravity || healedCfg.DefaultEngine != EngineAntigravity {
		t.Fatalf("unexpected self-healed state: rt=%+v cfg=%+v", rtHealed, healedCfg)
	}

	// 4. DefaultEngine auto-fallback when pointing to a disabled engine
	rtOnlyChatGPT, normCfg, mutated, err := NormalizeEngineConfig(AdminConsoleConfig{
		AntigravityEnabled: boolPtr(false),
		ChatGPTEnabled:     boolPtr(true),
		DefaultEngine:      EngineAntigravity,
	}, false)
	if err != nil || !mutated {
		t.Fatalf("expected fallback mutation without error, got mutated=%v err=%v", mutated, err)
	}
	if rtOnlyChatGPT.AntigravityEnabled || !rtOnlyChatGPT.ChatGPTEnabled ||
		rtOnlyChatGPT.DefaultEngine != EngineChatGPT || rtOnlyChatGPT.EffectiveDefaultEngine != EngineChatGPT ||
		normCfg.DefaultEngine != EngineChatGPT {
		t.Fatalf("expected defaultEngine auto-switched to chatgpt, got rt=%+v cfg=%+v", rtOnlyChatGPT, normCfg)
	}
}

func TestAdminConsole_EnginesPreflightGateHotToggleAndTakeover(t *testing.T) {
	ac, _, _, dir := setupTestAdminConsole(t)

	envCalled := false
	ac.envUpdater = func(updates map[string]string) (string, error) {
		envCalled = true
		return filepath.Join(dir, ".env"), nil
	}

	// Initialize admin password
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"1234","confirm_password":"1234"}`))
	reqSetup.RemoteAddr = "127.0.0.1:41000"
	recSetup := httptest.NewRecorder()
	ac.HandleHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d", recSetup.Code)
	}
	cookie := extractCookie(recSetup, AdminSessionCookieName)

	chatgptReady := false
	takeoverCalls := 0
	var toggledHistory []EngineRuntimeConfig

	ac.SetEngineHooks(
		func(_ context.Context, engine string, _ string) map[string]EnginePreflightResult {
			out := map[string]EnginePreflightResult{}
			if engine == "" || engine == EngineAntigravity {
				out[EngineAntigravity] = EnginePreflightResult{
					Engine:    EngineAntigravity,
					CanEnable: true,
					State:     "ready",
					Summary:   "运行条件就绪 · Antigravity 服务在线",
				}
			}
			if engine == "" || engine == EngineChatGPT {
				if !chatgptReady {
					out[EngineChatGPT] = EnginePreflightResult{
						Engine:     EngineChatGPT,
						CanEnable:  false,
						State:      "unavailable",
						ReasonCode: "AUTH_LOGGED_OUT",
						Summary:    "未登录 · 请先在本机 ChatGPT.app 完成账号登录",
					}
				} else {
					out[EngineChatGPT] = EnginePreflightResult{
						Engine:        EngineChatGPT,
						CanEnable:     true,
						State:         "ready",
						TakeoverState: "attached",
						Summary:       "运行条件就绪 · 桌面已实时接管",
						Version:       "codex-cli 0.179.0",
					}
				}
			}
			return out
		},
		func(_ context.Context) (EnginePreflightResult, error) {
			takeoverCalls++
			return EnginePreflightResult{
				Engine:        EngineChatGPT,
				CanEnable:     true,
				State:         "ready",
				TakeoverState: "attached",
				Summary:       "运行条件就绪 · 桌面已实时接管",
			}, nil
		},
		func(cfg EngineRuntimeConfig) {
			toggledHistory = append(toggledHistory, cfg)
		},
	)

	// 1. GET /api/v1/admin/engines/preflight returns both engines
	reqPF := httptest.NewRequest(http.MethodGet, "/api/v1/admin/engines/preflight", nil)
	reqPF.AddCookie(cookie)
	recPF := httptest.NewRecorder()
	ac.HandleHTTP(recPF, reqPF)
	if recPF.Code != http.StatusOK {
		t.Fatalf("GET preflight expected 200, got %d: %s", recPF.Code, recPF.Body.String())
	}

	// 2. Enabling chatgpt while preflight CanEnable==false MUST fail with HTTP 400 engine_preflight_failed
	reqBlocked := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", strings.NewReader(`{"chatgptEnabled":true}`))
	reqBlocked.AddCookie(cookie)
	recBlocked := httptest.NewRecorder()
	ac.HandleHTTP(recBlocked, reqBlocked)
	if recBlocked.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when preflight blocks enabling chatgpt, got %d: %s", recBlocked.Code, recBlocked.Body.String())
	}
	var blockedResp map[string]any
	_ = json.Unmarshal(recBlocked.Body.Bytes(), &blockedResp)
	if blockedResp["code"] != ErrCodeEnginePreflightFailed || blockedResp["engine"] != EngineChatGPT {
		t.Fatalf("unexpected preflight failure body: %+v", blockedResp)
	}
	if len(toggledHistory) != 0 {
		t.Fatalf("blocked preflight must not fire onEngineChanged, got %+v", toggledHistory)
	}

	// 3. Disabling both engines MUST fail with HTTP 400 err_at_least_one_engine_required
	reqBothOff := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", strings.NewReader(`{"antigravityEnabled":false,"chatgptEnabled":false}`))
	reqBothOff.AddCookie(cookie)
	recBothOff := httptest.NewRecorder()
	ac.HandleHTTP(recBothOff, reqBothOff)
	if recBothOff.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when both engines disabled, got %d: %s", recBothOff.Code, recBothOff.Body.String())
	}
	var bothOffResp map[string]any
	_ = json.Unmarshal(recBothOff.Body.Bytes(), &bothOffResp)
	if bothOffResp["code"] != ErrCodeAtLeastOneEngineRequired {
		t.Fatalf("expected code %q, got %+v", ErrCodeAtLeastOneEngineRequired, bothOffResp)
	}

	// 4. Flip chatgpt preflight to ready -> enable chatgpt ONLY (disable antigravity) -> defaultEngine auto-switches & hot-callback fires without touching .env!
	chatgptReady = true
	reqSwitchOnlyChatGPT := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", strings.NewReader(`{"antigravityEnabled":false,"chatgptEnabled":true}`))
	reqSwitchOnlyChatGPT.AddCookie(cookie)
	recSwitch := httptest.NewRecorder()
	ac.HandleHTTP(recSwitch, reqSwitchOnlyChatGPT)
	if recSwitch.Code != http.StatusOK {
		t.Fatalf("expected 200 enabling chatgpt only, got %d: %s", recSwitch.Code, recSwitch.Body.String())
	}
	if envCalled {
		t.Fatal("engine-only config update must NOT invoke .env updater")
	}
	if len(toggledHistory) != 1 || toggledHistory[0].AntigravityEnabled || !toggledHistory[0].ChatGPTEnabled || toggledHistory[0].EffectiveDefaultEngine != EngineChatGPT {
		t.Fatalf("unexpected hot toggle callback state: %+v", toggledHistory)
	}

	// 5. POST /api/v1/admin/engines/chatgpt/takeover invokes takeover hook
	reqTakeover := httptest.NewRequest(http.MethodPost, "/api/v1/admin/engines/chatgpt/takeover", nil)
	reqTakeover.AddCookie(cookie)
	recTakeover := httptest.NewRecorder()
	ac.HandleHTTP(recTakeover, reqTakeover)
	if recTakeover.Code != http.StatusOK || takeoverCalls != 1 {
		t.Fatalf("expected 200 and takeoverCalls=1, got code=%d calls=%d body=%s", recTakeover.Code, takeoverCalls, recTakeover.Body.String())
	}

	// 6. Corrupt admin_console.json on disk to double-false and verify reload self-heals
	cfgPath := filepath.Join(dir, AdminConsoleConfigFilename)
	raw, _ := os.ReadFile(cfgPath)
	var rawMap map[string]any
	_ = json.Unmarshal(raw, &rawMap)
	rawMap["antigravityEnabled"] = false
	rawMap["chatgptEnabled"] = false
	corrupted, _ := json.Marshal(rawMap)
	_ = os.WriteFile(cfgPath, corrupted, 0600)

	acReloaded, err := NewAdminConsole(dir, nil, 58900, "1.8.0-test")
	if err != nil {
		t.Fatalf("reload NewAdminConsole: %v", err)
	}
	defer acReloaded.Close()
	reloadedEngines := acReloaded.EngineConfig()
	if !reloadedEngines.AntigravityEnabled || reloadedEngines.ChatGPTEnabled || reloadedEngines.EffectiveDefaultEngine != EngineAntigravity {
		t.Fatalf("expected self-healed antigravity=true after corrupted double-false disk load, got %+v", reloadedEngines)
	}
}
