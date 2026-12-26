package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/config"
)

func review23URL(scheme, sub string) string {
	return scheme + ":" + "//" + sub + ".example" + ".com"
}

func setupInitializedReview23Admin(t *testing.T) (*AdminConsole, *AuthStore, *AuthHandler, *http.Cookie, string) {
	t.Helper()
	ac, store, handler, dir := setupTestAdminConsole(t)

	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"pass","confirm_password":"pass"}`))
	reqSetup.RemoteAddr = "127.0.0.1:41000"
	recSetup := httptest.NewRecorder()
	ac.HandleHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("setup expected 200, got %d: %s", recSetup.Code, recSetup.Body.String())
	}
	cookie := extractCookie(recSetup, AdminSessionCookieName)
	if cookie == nil {
		t.Fatal("missing admin session cookie after setup")
	}
	return ac, store, handler, cookie, dir
}

func postReview23AdminConfig(ac *AdminConsole, cookie *http.Cookie, rawJSON string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", strings.NewReader(rawJSON))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	ac.HandleHTTP(rec, req)
	return rec
}

func TestReview23_A01_GPTOnlyHostMinimalDiffAndSoleSwitch(t *testing.T) {
	ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)

	var agyPreflights atomic.Int32
	var cxPreflights atomic.Int32
	var callbackCount atomic.Int32
	var lastCallbackCfg EngineRuntimeConfig
	var cbMu sync.Mutex

	ac.SetEngineHooks(
		func(_ context.Context, engine string, _ string) map[string]EnginePreflightResult {
			if engine == EngineAntigravity {
				agyPreflights.Add(1)
			}
			if engine == EngineChatGPT {
				cxPreflights.Add(1)
			}
			return map[string]EnginePreflightResult{
				EngineAntigravity: {
					Engine:     EngineAntigravity,
					State:      "unavailable",
					CanEnable:  false,
					ReasonCode: "antigravity_missing",
					Summary:    "未检测到 Antigravity",
				},
				EngineChatGPT: {
					Engine:    EngineChatGPT,
					State:     "ready",
					CanEnable: true,
					Summary:   "运行条件就绪",
				},
			}
		},
		nil,
		func(cfg EngineRuntimeConfig) {
			callbackCount.Add(1)
			cbMu.Lock()
			lastCallbackCfg = cfg
			cbMu.Unlock()
		},
	)

	// 1) Enabling ChatGPT via minimal diff {"chatgptEnabled":true} on a GPT-only host where
	// Antigravity is enabled by default MUST NOT preflight existing Antigravity.
	rec1 := postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
	if rec1.Code != http.StatusOK {
		t.Fatalf("enable chatgpt expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	if callbackCount.Load() != 1 {
		t.Fatalf("expected 1 engine callback after enabling chatgpt, got %d", callbackCount.Load())
	}

	// 2) Saving network fields without engine keys MUST NOT run preflight or fire engine callback.
	beforeAgyPF := agyPreflights.Load()
	draftURL := review23URL("https", "draft")
	netBody := `{"public_url":"` + draftURL + `","lan_host":"192.168.10.11","prefer_public_direct":false,"qr_compat_mode":"compat"}`
	recNet := postReview23AdminConfig(ac, cookie, netBody)
	if recNet.Code != http.StatusOK {
		t.Fatalf("network save expected 200, got %d: %s", recNet.Code, recNet.Body.String())
	}
	if agyPreflights.Load() != beforeAgyPF {
		t.Fatalf("network save must not trigger targeted Antigravity preflight")
	}
	if callbackCount.Load() != 1 {
		t.Fatalf("network-only save must not trigger engine callback, got %d", callbackCount.Load())
	}
	if gotPub, gotPref := handler.PublicAccess(); gotPub != draftURL || gotPref != false {
		t.Fatalf("unexpected public access after network save: pub=%q pref=%v", gotPub, gotPref)
	}

	// 3) Idempotent repeat of {"chatgptEnabled":true} fires 0 extra engine callbacks.
	recNoop := postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
	if recNoop.Code != http.StatusOK {
		t.Fatalf("idempotent chatgptEnabled expected 200, got %d", recNoop.Code)
	}
	if callbackCount.Load() != 1 {
		t.Fatalf("no-op engine POST must fire 0 extra callbacks, got %d", callbackCount.Load())
	}

	// 4) Disabling unavailable Antigravity {"antigravityEnabled":false} succeeds and heals defaultEngine to "chatgpt".
	recDisableAg := postReview23AdminConfig(ac, cookie, `{"antigravityEnabled":false}`)
	if recDisableAg.Code != http.StatusOK {
		t.Fatalf("disable antigravity expected 200, got %d: %s", recDisableAg.Code, recDisableAg.Body.String())
	}
	if callbackCount.Load() != 2 {
		t.Fatalf("expected 2nd engine callback after disabling antigravity, got %d", callbackCount.Load())
	}
	finalCfg := ac.EngineConfig()
	if finalCfg.AntigravityEnabled || !finalCfg.ChatGPTEnabled || finalCfg.DefaultEngine != EngineChatGPT || finalCfg.EffectiveDefaultEngine != EngineChatGPT {
		t.Fatalf("unexpected final engine config: %+v", finalCfg)
	}
	cbMu.Lock()
	gotCb := lastCallbackCfg
	cbMu.Unlock()
	if gotCb != finalCfg {
		t.Fatalf("callback config %+v != finalCfg %+v", gotCb, finalCfg)
	}

	// 5) Omitted network fields remain intact when updating prefer_direct alias, while explicit empty strings clear them.
	recAlias := postReview23AdminConfig(ac, cookie, `{"prefer_direct":true}`)
	if recAlias.Code != http.StatusOK {
		t.Fatalf("prefer_direct alias expected 200, got %d", recAlias.Code)
	}
	if gotPub, gotPref := handler.PublicAccess(); gotPub != draftURL || !gotPref {
		t.Fatalf("omitted public_url must be preserved: got pub=%q pref=%v", gotPub, gotPref)
	}
	recClear := postReview23AdminConfig(ac, cookie, `{"public_url":"","lan_host":""}`)
	if recClear.Code != http.StatusOK {
		t.Fatalf("explicit empty string clear expected 200, got %d: %s", recClear.Code, recClear.Body.String())
	}
	if gotPub, _ := handler.PublicAccess(); gotPub != "" {
		t.Fatalf("explicit empty public_url must clear saved URL, got %q", gotPub)
	}

	// 6) Fresh GPT-only host single-POST sole switch {"antigravityEnabled":false,"chatgptEnabled":true,"defaultEngine":"chatgpt"}.
	acSole, _, _, cookieSole, _ := setupInitializedReview23Admin(t)
	acSole.SetEngineHooks(func(_ context.Context, engine string, _ string) map[string]EnginePreflightResult {
		if engine == EngineAntigravity {
			t.Errorf("sole switch to chatgpt must not run blocking preflight on disabled antigravity")
		}
		return map[string]EnginePreflightResult{
			EngineAntigravity: {Engine: EngineAntigravity, State: "unavailable", CanEnable: false},
			EngineChatGPT:     {Engine: EngineChatGPT, State: "ready", CanEnable: true},
		}
	}, nil, nil)
	recSole := postReview23AdminConfig(acSole, cookieSole, `{"antigravityEnabled":false,"chatgptEnabled":true,"defaultEngine":"chatgpt"}`)
	if recSole.Code != http.StatusOK {
		t.Fatalf("single-POST sole switch expected 200, got %d: %s", recSole.Code, recSole.Body.String())
	}
	soleCfg := acSole.EngineConfig()
	if soleCfg.AntigravityEnabled || !soleCfg.ChatGPTEnabled || soleCfg.DefaultEngine != EngineChatGPT {
		t.Fatalf("unexpected sole switch config: %+v (dir=%s)", soleCfg, dir)
	}
}

func TestReview23_A02_SlowPreflightConcurrentNetworkMergeAndDiskReload(t *testing.T) {
	ac, store, handler, cookie, dir := setupInitializedReview23Admin(t)

	oldURL := review23URL("https", "old")
	newURL := review23URL("https", "new")

	recInitNet := postReview23AdminConfig(ac, cookie, `{"public_url":"`+oldURL+`","lan_host":"192.168.10.10"}`)
	if recInitNet.Code != http.StatusOK {
		t.Fatalf("seed network config failed: %d", recInitNet.Code)
	}

	inPreflight := make(chan struct{})
	releasePreflight := make(chan struct{})
	var once sync.Once
	ac.SetEngineHooks(func(_ context.Context, engine string, _ string) map[string]EnginePreflightResult {
		if engine == EngineChatGPT {
			once.Do(func() {
				close(inPreflight)
				<-releasePreflight
			})
		}
		return map[string]EnginePreflightResult{
			EngineAntigravity: {Engine: EngineAntigravity, State: "ready", CanEnable: true},
			EngineChatGPT:     {Engine: EngineChatGPT, State: "ready", CanEnable: true},
		}
	}, nil, nil)

	engineDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		engineDone <- postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
	}()

	<-inPreflight

	// Concurrent network save MUST complete without waiting for slow preflight and MUST NOT be overwritten later.
	recNet := postReview23AdminConfig(ac, cookie, `{"public_url":"`+newURL+`","lan_host":"192.168.10.11"}`)
	if recNet.Code != http.StatusOK {
		close(releasePreflight)
		t.Fatalf("concurrent network save expected 200, got %d: %s", recNet.Code, recNet.Body.String())
	}

	close(releasePreflight)
	recEng := <-engineDone
	if recEng.Code != http.StatusOK {
		t.Fatalf("slow engine enable expected 200, got %d: %s", recEng.Code, recEng.Body.String())
	}

	// Verify live memory, AuthHandler endpoints, and process environment.
	if handler.PublicURL() != newURL || handler.LANHost() != "192.168.10.11" {
		t.Fatalf("live handler mismatch: pub=%q lan=%q", handler.PublicURL(), handler.LANHost())
	}
	if os.Getenv("MULTIGRAVITY_PUBLIC_URL") != newURL || os.Getenv("MULTIGRAVITY_LAN_IPV4") != "192.168.10.11" {
		t.Fatalf("env mismatch: PUBLIC_URL=%q LAN_IPV4=%q", os.Getenv("MULTIGRAVITY_PUBLIC_URL"), os.Getenv("MULTIGRAVITY_LAN_IPV4"))
	}

	// Rebuild AdminConsole from disk to verify persisted admin_console.json was never clobbered by pre-preflight snapshot.
	handlerReloaded := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	t.Cleanup(handlerReloaded.Close)
	acReloaded, err := NewAdminConsole(dir, handlerReloaded, 58900, "1.3.0-test")
	if err != nil {
		t.Fatalf("NewAdminConsole reload: %v", err)
	}
	t.Cleanup(acReloaded.Close)

	if handlerReloaded.PublicURL() != newURL || handlerReloaded.LANHost() != "192.168.10.11" {
		t.Fatalf("reloaded disk config clobbered: pub=%q lan=%q", handlerReloaded.PublicURL(), handlerReloaded.LANHost())
	}
	reloadedEng := acReloaded.EngineConfig()
	if !reloadedEng.AntigravityEnabled || !reloadedEng.ChatGPTEnabled {
		t.Fatalf("reloaded engine config mismatch: %+v", reloadedEng)
	}
}

func TestReview23_A02_FailureInjectionsAndMonotonicCallbacks(t *testing.T) {
	t.Run("PreflightFailureLeavesStateUntouchedWithZeroCallbacks", func(t *testing.T) {
		ac, _, _, cookie, dir := setupInitializedReview23Admin(t)
		var callbacks atomic.Int32
		ac.SetEngineHooks(
			func(_ context.Context, _ string, _ string) map[string]EnginePreflightResult {
				return map[string]EnginePreflightResult{
					EngineAntigravity: {Engine: EngineAntigravity, State: "ready", CanEnable: true},
					EngineChatGPT:     {Engine: EngineChatGPT, State: "unavailable", CanEnable: false, Summary: "Codex 未登录"},
				}
			},
			nil,
			func(_ EngineRuntimeConfig) {
				callbacks.Add(1)
			},
		)

		cfgPath := filepath.Join(dir, AdminConsoleConfigFilename)
		beforeDisk, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf("read initial config: %v", err)
		}

		rec := postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on preflight failure, got %d: %s", rec.Code, rec.Body.String())
		}
		afterDisk, _ := os.ReadFile(cfgPath)
		if !bytes.Equal(beforeDisk, afterDisk) {
			t.Fatal("disk config must remain byte-for-byte unchanged on preflight failure")
		}
		if ac.EngineConfig().ChatGPTEnabled {
			t.Fatal("in-memory ChatGPTEnabled must remain false on preflight failure")
		}
		if callbacks.Load() != 0 {
			t.Fatalf("expected 0 callbacks on preflight failure, got %d", callbacks.Load())
		}
	})

	t.Run("EnvAndConfigWriteFailuresRollbackDiskMemoryAndEnv", func(t *testing.T) {
		ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)
		var callbacks atomic.Int32
		ac.SetEngineHooks(
			func(_ context.Context, _ string, _ string) map[string]EnginePreflightResult {
				return map[string]EnginePreflightResult{
					EngineAntigravity: {Engine: EngineAntigravity, State: "ready", CanEnable: true},
					EngineChatGPT:     {Engine: EngineChatGPT, State: "ready", CanEnable: true},
				}
			},
			nil,
			func(_ EngineRuntimeConfig) {
				callbacks.Add(1)
			},
		)

		envPath := filepath.Join(dir, ".env")
		if activePath := config.GetActiveEnvPath(); activePath != envPath {
			t.Fatalf("isolated active env path = %q, want %q", activePath, envPath)
		}
		seedURL := review23URL("https", "seed")
		badURL := review23URL("https", "broken")

		ac.envUpdater = func(updates map[string]string) (string, error) {
			var lines []string
			for k, v := range updates {
				lines = append(lines, k+"="+v)
				_ = os.Setenv(k, v)
			}
			if err := os.WriteFile(envPath, []byte(strings.Join(lines, "\n")+"\n"), 0600); err != nil {
				return envPath, err
			}
			return envPath, nil
		}

		recSeed := postReview23AdminConfig(ac, cookie, `{"public_url":"`+seedURL+`","lan_host":"192.168.10.20"}`)
		if recSeed.Code != http.StatusOK {
			t.Fatalf("seed save failed: %d: %s", recSeed.Code, recSeed.Body.String())
		}

		cfgPath := filepath.Join(dir, AdminConsoleConfigFilename)
		seedCfgBytes, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf("read seed cfg: %v", err)
		}
		seedEnvBytes, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatalf("read seed env: %v", err)
		}

		// Injection 1: envUpdater partially writes .env + mutates os.Getenv and returns an error.
		ac.envUpdater = func(updates map[string]string) (string, error) {
			_ = os.WriteFile(envPath, []byte("MULTIGRAVITY_PUBLIC_URL="+updates["MULTIGRAVITY_PUBLIC_URL"]+"\n"), 0600)
			_ = os.Setenv("MULTIGRAVITY_PUBLIC_URL", updates["MULTIGRAVITY_PUBLIC_URL"])
			return envPath, errors.New("simulated .env write failure")
		}
		recFailEnv := postReview23AdminConfig(ac, cookie, `{"public_url":"`+badURL+`","lan_host":"192.168.10.99","chatgptEnabled":true}`)
		if recFailEnv.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500 on .env failure, got %d: %s", recFailEnv.Code, recFailEnv.Body.String())
		}
		gotCfg1, _ := os.ReadFile(cfgPath)
		gotEnv1, _ := os.ReadFile(envPath)
		if !bytes.Equal(seedCfgBytes, gotCfg1) {
			t.Fatal("admin_console.json must remain byte-for-byte intact when .env write fails")
		}
		if !bytes.Equal(seedEnvBytes, gotEnv1) {
			t.Fatalf(".env must roll back byte-for-byte on envUpdater failure:\nwant=%q\ngot =%q", string(seedEnvBytes), string(gotEnv1))
		}
		if os.Getenv("MULTIGRAVITY_PUBLIC_URL") != seedURL || handler.PublicURL() != seedURL {
			t.Fatalf("env/runtime must roll back to %q, got env=%q handler=%q", seedURL, os.Getenv("MULTIGRAVITY_PUBLIC_URL"), handler.PublicURL())
		}
		if ac.EngineConfig().ChatGPTEnabled || callbacks.Load() != 0 {
			t.Fatalf("engine state/callbacks must not advance on .env failure: enabled=%v cb=%d", ac.EngineConfig().ChatGPTEnabled, callbacks.Load())
		}

		// Injection 2: envUpdater succeeds, then os.Rename(cfgTmpPath, ac.configPath) fails because ac.configPath was replaced by a non-empty directory.
		ac.envUpdater = func(updates map[string]string) (string, error) {
			_ = os.WriteFile(envPath, []byte("MULTIGRAVITY_PUBLIC_URL="+updates["MULTIGRAVITY_PUBLIC_URL"]+"\n"), 0600)
			_ = os.Setenv("MULTIGRAVITY_PUBLIC_URL", updates["MULTIGRAVITY_PUBLIC_URL"])
			_ = os.Remove(cfgPath)
			_ = os.MkdirAll(filepath.Join(cfgPath, "blocker"), 0700)
			return envPath, nil
		}
		recFailRename := postReview23AdminConfig(ac, cookie, `{"public_url":"`+badURL+`","chatgptEnabled":true}`)
		_ = os.RemoveAll(cfgPath)
		_ = os.WriteFile(cfgPath, seedCfgBytes, 0600)
		if recFailRename.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500 on config rename failure, got %d: %s", recFailRename.Code, recFailRename.Body.String())
		}
		gotEnv2, _ := os.ReadFile(envPath)
		if !bytes.Equal(seedEnvBytes, gotEnv2) {
			t.Fatalf(".env must roll back byte-for-byte when config rename fails:\nwant=%q\ngot =%q", string(seedEnvBytes), string(gotEnv2))
		}
		if os.Getenv("MULTIGRAVITY_PUBLIC_URL") != seedURL || handler.PublicURL() != seedURL {
			t.Fatalf("env/runtime must remain %q after config rename failure, got env=%q handler=%q", seedURL, os.Getenv("MULTIGRAVITY_PUBLIC_URL"), handler.PublicURL())
		}
		if ac.EngineConfig().ChatGPTEnabled || callbacks.Load() != 0 {
			t.Fatalf("engine state/callbacks must not advance on config rename failure: enabled=%v cb=%d", ac.EngineConfig().ChatGPTEnabled, callbacks.Load())
		}
	})

	t.Run("ConcurrentSameFieldAndCodexBinDependencyConflictReturns409", func(t *testing.T) {
		ac, _, _, cookie, _ := setupInitializedReview23Admin(t)
		var callbacks atomic.Int32

		pfEntered := make(chan struct{})
		pfRelease := make(chan struct{})
		var once sync.Once
		ac.SetEngineHooks(
			func(_ context.Context, engine string, codexBin string) map[string]EnginePreflightResult {
				if engine == EngineChatGPT && codexBin == "" {
					once.Do(func() {
						close(pfEntered)
						<-pfRelease
					})
				}
				return map[string]EnginePreflightResult{
					EngineAntigravity: {Engine: EngineAntigravity, State: "ready", CanEnable: true},
					EngineChatGPT:     {Engine: EngineChatGPT, State: "ready", CanEnable: codexBin == ""},
				}
			},
			nil,
			func(_ EngineRuntimeConfig) {
				callbacks.Add(1)
			},
		)

		slowEnableDone := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			slowEnableDone <- postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
		}()
		<-pfEntered

		// While slow enable preflight (verified against codexBin="") is in flight, another request changes codexBinPath.
		recBin := postReview23AdminConfig(ac, cookie, `{"codexBinPath":"/unverified/codex"}`)
		if recBin.Code != http.StatusOK {
			close(pfRelease)
			t.Fatalf("concurrent codexBinPath update expected 200, got %d: %s", recBin.Code, recBin.Body.String())
		}

		close(pfRelease)
		recSlow := <-slowEnableDone
		if recSlow.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict when preflight dependency codexBinPath mutated mid-flight, got %d: %s", recSlow.Code, recSlow.Body.String())
		}
		var conflictPayload map[string]any
		_ = json.Unmarshal(recSlow.Body.Bytes(), &conflictPayload)
		if conflictPayload["code"] != "config_conflict" || conflictPayload["retryable"] != true {
			t.Fatalf("expected retryable config_conflict payload, got %v", conflictPayload)
		}
		cur := ac.EngineConfig()
		if cur.ChatGPTEnabled || cur.CodexBinPath != "/unverified/codex" {
			t.Fatalf("conflict must preserve concurrent codexBinPath without enabling unverified ChatGPT: %+v", cur)
		}
		// Only the codexBinPath change fired 1 callback; the rejected 409 fired 0 callbacks.
		if callbacks.Load() != 1 {
			t.Fatalf("expected exactly 1 callback from codexBinPath update (0 from 409 conflict), got %d", callbacks.Load())
		}
	})

	t.Run("MonotonicEngineCallbackPreventsStaleOverwrite", func(t *testing.T) {
		ac, _, _, cookie, _ := setupInitializedReview23Admin(t)

		firstCbEntered := make(chan struct{})
		releaseFirstCb := make(chan struct{})
		var cbCalls atomic.Int32
		var observed []EngineRuntimeConfig
		var obsMu sync.Mutex

		ac.SetEngineHooks(
			func(_ context.Context, _ string, _ string) map[string]EnginePreflightResult {
				return map[string]EnginePreflightResult{
					EngineAntigravity: {Engine: EngineAntigravity, State: "ready", CanEnable: true},
					EngineChatGPT:     {Engine: EngineChatGPT, State: "ready", CanEnable: true},
				}
			},
			nil,
			func(cfg EngineRuntimeConfig) {
				n := cbCalls.Add(1)
				obsMu.Lock()
				observed = append(observed, cfg)
				obsMu.Unlock()
				if n == 1 {
					close(firstCbEntered)
					<-releaseFirstCb
				}
			},
		)

		req1Done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			req1Done <- postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
		}()
		<-firstCbEntered

		// While callback #1 is blocked outside ac.mu, commit gen=2 switching defaultEngine to "chatgpt".
		req2Done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			req2Done <- postReview23AdminConfig(ac, cookie, `{"defaultEngine":"chatgpt"}`)
		}()

		// Even if an older generation dispatch is replayed after gen=2, last observed callback MUST reflect DefaultEngine=="chatgpt".
		close(releaseFirstCb)
		rec1 := <-req1Done
		rec2 := <-req2Done
		if rec1.Code != http.StatusOK || rec2.Code != http.StatusOK {
			t.Fatalf("expected 200/200, got %d/%d", rec1.Code, rec2.Code)
		}

		// Explicitly invoke stale generation 1 dispatch to verify stale gen cannot roll back newer gen=2 state.
		ac.dispatchEngineChanged(1)

		obsMu.Lock()
		defer obsMu.Unlock()
		if len(observed) == 0 {
			t.Fatal("expected at least 1 engine callback")
		}
		last := observed[len(observed)-1]
		if !last.ChatGPTEnabled || last.DefaultEngine != EngineChatGPT {
			t.Fatalf("last applied engine callback must be newest state (defaultEngine=chatgpt), got %+v (all=%+v)", last, observed)
		}
	})
}
