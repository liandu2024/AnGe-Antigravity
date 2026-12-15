package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func newSlashTranslatorTestProxy(t *testing.T, dataDir string) *Proxy {
	t.Helper()
	t.Setenv("AGY_DATA_DIR", dataDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	return NewProxy(inspector.NewInspector(time.Second))
}

func TestSlashCommandTranslatePrefsDefaultEnvAndPersistence(t *testing.T) {
	t.Setenv("MGY_AI_SLASH_COMMAND_TRANSLATE", "")
	dir := t.TempDir()

	p := newSlashTranslatorTestProxy(t, dir)
	if p.AIAssistPrefs().SlashCommandTranslateEnabled {
		t.Fatal("expected SlashCommandTranslateEnabled default to be false")
	}

	// Patch ON via HTTP endpoint and confirm persistence across proxy restart.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"slashCommandTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST prefs => %d: %s", rec.Code, rec.Body.String())
	}
	var status AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode prefs status: %v", err)
	}
	if !status.Prefs.SlashCommandTranslateEnabled {
		t.Fatal("expected SlashCommandTranslateEnabled=true in response")
	}

	p2 := newSlashTranslatorTestProxy(t, dir)
	if !p2.AIAssistPrefs().SlashCommandTranslateEnabled {
		t.Fatal("expected SlashCommandTranslateEnabled=true persisted to disk")
	}

	// Env override applies when no disk file exists.
	t.Setenv("MGY_AI_SLASH_COMMAND_TRANSLATE", "1")
	pEnv := newSlashTranslatorTestProxy(t, t.TempDir())
	if !pEnv.AIAssistPrefs().SlashCommandTranslateEnabled {
		t.Fatal("expected MGY_AI_SLASH_COMMAND_TRANSLATE=1 to default toggle ON")
	}
}

func TestSlashDescTranslateStrictGateZeroCallsWhenDisabled(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	var calls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		return `[{"i":0,"t":"审查动画与动效代码"}]`, nil
	}

	// Enable other translation toggles (stepDetail, focus, stepPlan, swarm) + builtin engine,
	// leaving slashCommandTranslateEnabled OFF.
	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		StepDetailTranslateEnabled: &on,
		FocusTranslateEnabled:      &on,
		StepPlanTranslateEnabled:   &on,
		SwarmTranslateEnabled:      &on,
		EngineMode:                 &builtin,
		TitleTranslateLang:         &lang,
	})
	if err != nil {
		t.Fatalf("update prefs: %v", err)
	}

	// Even with force=true, slash_desc must issue 0 model calls when disabled.
	body := `{"client":"desktop","sourceModule":"desktop.slash_menu","targetLang":"zh-Hans","force":true,"items":[{"id":"sd0","kind":"slash_desc","text":"Reviews animation and motion code against a high craft bar."}]}`
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("translate => %d: %s", rec.Code, rec.Body.String())
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 model calls when slashCommandTranslateEnabled=false, got %d", calls.Load())
	}
	var resp AIAssistTranslateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Translations) != 0 {
		t.Fatalf("expected empty translations when disabled, got %+v", resp.Translations)
	}

	// Mixed batch containing slash_desc must also be gated when slashCommandTranslateEnabled=false,
	// even with force=true and sourceModule=desktop.settings_test (no settings_test bypass).
	mixedBody := `{"client":"desktop","sourceModule":"desktop.settings_test","targetLang":"zh-Hans","force":true,"items":[{"id":"t0","kind":"thought","text":"Inspecting configuration values now."},{"id":"sd0","kind":"slash_desc","text":"Reviews animation and motion code against a high craft bar."}]}`
	recMixed := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recMixed, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(mixedBody)))
	if calls.Load() != 0 {
		t.Fatalf("expected 0 model calls for mixed batch containing slash_desc when disabled (even with force+settings_test), got %d", calls.Load())
	}

	entries, _, _, _, _ := p.translationLogs.list(10, "slash_command", "", "skipped")
	if len(entries) == 0 || entries[0].Error != "slashCommandTranslateEnabled=false" {
		t.Fatalf("expected skipped slash_command translation log, got %+v", entries)
	}
}

func TestSlashDescTranslateBatchCacheDiskPersistenceAndEviction(t *testing.T) {
	dataDir := t.TempDir()

	p := newSlashTranslatorTestProxy(t, dataDir)
	var calls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		return `[{"i":0,"t":"按照高标准审查动画和动效代码"},{"i":1,"t":"评估 REA 逆向工程暴露面并规划防护加固"}]`, nil
	}

	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	payload := `{"client":"desktop","sourceModule":"desktop.slash_menu","targetLang":"zh-Hans","items":[` +
		`{"id":"sd0","kind":"slash_desc","text":"Reviews animation and motion code against a high craft bar."},` +
		`{"id":"sd1","kind":"slash_desc","text":"Evaluate REA reverse-engineering exposure and plan defensive hardening for a software artifact."},` +
		`{"id":"sd2","kind":"slash_desc","text":"已经是中文描述，无需再次翻译"}]}`

	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("translate => %d: %s", rec.Code, rec.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 batched LLM call for 2 English items (skipping Chinese), got %d", calls.Load())
	}
	var resp AIAssistTranslateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Translations["sd0"] != "按照高标准审查动画和动效代码" || resp.Translations["sd1"] != "评估 REA 逆向工程暴露面并规划防护加固" {
		t.Fatalf("unexpected translations: %+v", resp.Translations)
	}
	if _, skippedPresent := resp.Translations["sd2"]; skippedPresent {
		t.Fatalf("already-Chinese item should be skipped, got %q", resp.Translations["sd2"])
	}

	// Flush isolated cache to disk and verify step_detail_translations.json stays untouched.
	p.slashDescTranslator.flushToDisk()
	if _, err := os.Stat(filepath.Join(dataDir, "slash_command_translations.json")); err != nil {
		t.Fatalf("expected isolated slash_command_translations.json on disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "step_detail_translations.json")); !os.IsNotExist(err) {
		t.Fatalf("step_detail_translations.json must remain isolated and untouched, err=%v", err)
	}

	// Second Proxy instance loads from disk and answers with 0 LLM calls.
	p2 := newSlashTranslatorTestProxy(t, dataDir)
	var calls2 atomic.Int32
	p2.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls2.Add(1)
		return "", errors.New("should not call model on disk cache hit")
	}
	rec2 := httptest.NewRecorder()
	p2.HandleAIAssistTranslate(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	if calls2.Load() != 0 {
		t.Fatalf("expected 0 LLM calls on disk cache hit, got %d", calls2.Load())
	}
	var resp2 AIAssistTranslateResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("decode resp2: %v", err)
	}
	if resp2.Translations["sd0"] != "按照高标准审查动画和动效代码" {
		t.Fatalf("expected disk-cached translation, got %+v", resp2.Translations)
	}

	// Verify eviction bounds cache cleanly when exceeding slashDescCacheMaxEntries.
	st := &p2.slashDescTranslator
	st.mu.Lock()
	st.ensureLoadedLocked()
	base := time.Now().UTC()
	for i := 0; i < slashDescCacheMaxEntries+25; i++ {
		k := fmt.Sprintf("slash_desc|zh-hans|%08d", i)
		v := fmt.Sprintf("译文条目 %d", i)
		st.cache[k] = liveTextCacheEntry{
			Translated: v,
			UpdatedAt:  base.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339Nano),
		}
		st.totalBytes += len(k) + len(v) + 48
	}
	st.evictIfNeededLocked()
	gotLen := len(st.cache)
	st.mu.Unlock()
	if gotLen > slashDescCacheMaxEntries {
		t.Fatalf("expected eviction to cap entries <= %d, got %d", slashDescCacheMaxEntries, gotLen)
	}
}

func TestSlashDescTranslateSingleFlightDedup(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return `[{"i":0,"t":"反向查询动画术语词典"}]`, nil
	}

	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	payload := `{"client":"ios","sourceModule":"ios.slash_picker","targetLang":"zh-Hans","items":[{"id":"sd0","kind":"slash_desc","text":"Reverse-lookup glossary for web animation terms."}]}`

	var wg sync.WaitGroup
	results := make([]string, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
		var r AIAssistTranslateResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		results[0] = r.Translations["sd0"]
	}()
	<-started
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
		var r AIAssistTranslateResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		results[1] = r.Translations["sd0"]
	}()
	time.Sleep(40 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("expected singleflight dedup to issue 1 LLM call, got %d", calls.Load())
	}
	if results[0] != "反向查询动画术语词典" || results[1] != "反向查询动画术语词典" {
		t.Fatalf("both callers must receive translated result, got %v", results)
	}
}

func TestSlashDescTranslateFailBackoffClearedOnLangChangeAndEnable(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	var calls atomic.Int32
	failMode := atomic.Bool{}
	failMode.Store(true)
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		if failMode.Load() {
			return "", errors.New("transient model failure")
		}
		return `[{"i":0,"t":"按照标准审查代码变更"}]`, nil
	}

	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	payload := `{"client":"android","sourceModule":"android.slash_picker","targetLang":"zh-Hans","items":[{"id":"sd0","kind":"slash_desc","text":"Reviews staged changes and drafts commit messages."}]}`

	// 1. First call fails and records failBackoff.
	rec1 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec1, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	firstCalls := calls.Load()
	if firstCalls == 0 {
		t.Fatal("expected at least 1 call on initial attempt")
	}

	// 2. Immediate retry is suppressed by failBackoff.
	failMode.Store(false)
	rec2 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	if calls.Load() != firstCalls {
		t.Fatalf("expected backoff to suppress immediate retry, calls went %d -> %d", firstCalls, calls.Load())
	}

	// 3. Toggling OFF then ON via HandleAIAssistPrefs clears backoff and allows translation immediately.
	p.HandleAIAssistPrefs(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"slashCommandTranslateEnabled":false}`)))
	p.HandleAIAssistPrefs(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"slashCommandTranslateEnabled":true}`)))

	rec3 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec3, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	var resp3 AIAssistTranslateResponse
	_ = json.Unmarshal(rec3.Body.Bytes(), &resp3)
	if resp3.Translations["sd0"] != "按照标准审查代码变更" {
		t.Fatalf("expected retry after backoff clear to succeed, got %+v", resp3.Translations)
	}

	// 4. Switching target language via HandleAIAssistPrefs also clears failBackoff immediately.
	failMode.Store(true)
	payload2 := `{"client":"android","sourceModule":"android.slash_picker","targetLang":"zh-Hans","items":[{"id":"sd1","kind":"slash_desc","text":"Audits accessibility semantics and keyboard focus."}]}`
	p.HandleAIAssistTranslate(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload2)))
	callsAfterFail2 := calls.Load()
	failMode.Store(false)
	p.HandleAIAssistTranslate(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload2)))
	if calls.Load() != callsAfterFail2 {
		t.Fatalf("expected second backoff to suppress retry before lang change")
	}
	p.HandleAIAssistPrefs(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"titleTranslateLang":"ja","titleTranslateLangName":"Japanese"}`)))
	rec4 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec4, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload2)))
	var resp4 AIAssistTranslateResponse
	_ = json.Unmarshal(rec4.Body.Bytes(), &resp4)
	if resp4.Translations["sd1"] != "按照标准审查代码变更" {
		t.Fatalf("expected target language change to clear failBackoff and succeed, got %+v", resp4.Translations)
	}
}

func TestSlashCommandsEndpointHydratesTranslatedDescriptionPreservingEnglish(t *testing.T) {
	t.Setenv("AGY_DATA_DIR", t.TempDir())
	var slashCalls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &slashCalls, &sent)
	var llmCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		llmCalls.Add(1)
		return `[{"i":0,"t":"仔细规划执行方案"}]`, nil
	}

	// Seed cache directly via slash_desc API after enabling toggle.
	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})
	seedBody := `{"targetLang":"zh-Hans","items":[{"id":"p1","kind":"slash_desc","text":"Plan carefully"}]}`
	p.HandleAIAssistTranslate(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(seedBody)))
	if llmCalls.Load() != 1 {
		t.Fatalf("expected 1 seed LLM call, got %d", llmCalls.Load())
	}

	// GET /gateway/slash-commands hydrates translatedDescription at 0ms (0 extra LLM calls) while keeping original English description.
	recOn := httptest.NewRecorder()
	reqOn := httptest.NewRequest(http.MethodGet, "/gateway/slash-commands", nil)
	reqOn.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	p.ServeHTTP(recOn, reqOn)
	if recOn.Code != http.StatusOK {
		t.Fatalf("GET /gateway/slash-commands => %d: %s", recOn.Code, recOn.Body.String())
	}
	if llmCalls.Load() != 1 {
		t.Fatalf("GET /gateway/slash-commands must never block or issue LLM calls, got total=%d", llmCalls.Load())
	}
	var resOn SlashCommandsResponse
	if err := json.Unmarshal(recOn.Body.Bytes(), &resOn); err != nil {
		t.Fatalf("decode resOn: %v", err)
	}
	var planOn *SlashCommandOption
	for i := range resOn.Commands {
		if resOn.Commands[i].Name == "plan" {
			planOn = &resOn.Commands[i]
			break
		}
	}
	if planOn == nil {
		t.Fatal("plan command missing")
	}
	if planOn.Description != "Plan carefully" {
		t.Fatalf("original English description must remain untouched for search, got %q", planOn.Description)
	}
	if planOn.TranslatedDescription != "仔细规划执行方案" || planOn.TranslatedLang != "zh-Hans" {
		t.Fatalf("expected cached translatedDescription & translatedLang=zh-Hans, got (%q, %q)", planOn.TranslatedDescription, planOn.TranslatedLang)
	}

	// Explicit POST JSON targetLang overrides an English Accept-Language header cleanly.
	recExplicit := httptest.NewRecorder()
	reqExplicit := httptest.NewRequest(http.MethodPost, "/gateway/slash-commands", strings.NewReader(`{"targetLang":"zh-Hans"}`))
	reqExplicit.Header.Set("Accept-Language", "en-US,en;q=0.9")
	p.ServeHTTP(recExplicit, reqExplicit)
	var resExplicit SlashCommandsResponse
	_ = json.Unmarshal(recExplicit.Body.Bytes(), &resExplicit)
	var planExplicit *SlashCommandOption
	for i := range resExplicit.Commands {
		if resExplicit.Commands[i].Name == "plan" {
			planExplicit = &resExplicit.Commands[i]
			break
		}
	}
	if planExplicit == nil || planExplicit.TranslatedDescription != "仔细规划执行方案" || planExplicit.TranslatedLang != "zh-Hans" {
		t.Fatalf("expected explicit POST targetLang=zh-Hans to hydrate despite en-US header, got %+v", planExplicit)
	}

	// Explicit ?targetLang=ja does NOT leak zh-Hans translation when ja cache is empty.
	recJa := httptest.NewRecorder()
	reqJa := httptest.NewRequest(http.MethodGet, "/gateway/slash-commands?targetLang=ja", nil)
	reqJa.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	p.ServeHTTP(recJa, reqJa)
	var resJa SlashCommandsResponse
	_ = json.Unmarshal(recJa.Body.Bytes(), &resJa)
	for _, c := range resJa.Commands {
		if c.Name == "plan" && (c.TranslatedDescription != "" || c.TranslatedLang != "") {
			t.Fatalf("expected no zh-Hans bleed for ?targetLang=ja, got (%q, %q)", c.TranslatedDescription, c.TranslatedLang)
		}
	}

	// Turning toggle OFF omits translatedDescription immediately.
	off := false
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{SlashCommandTranslateEnabled: &off})
	recOff := httptest.NewRecorder()
	reqOff := httptest.NewRequest(http.MethodGet, "/gateway/slash-commands", nil)
	reqOff.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	p.ServeHTTP(recOff, reqOff)
	var resOff SlashCommandsResponse
	_ = json.Unmarshal(recOff.Body.Bytes(), &resOff)
	for _, c := range resOff.Commands {
		if c.Name == "plan" && c.TranslatedDescription != "" {
			t.Fatalf("expected empty translatedDescription when toggle is OFF, got %q", c.TranslatedDescription)
		}
	}
}

func TestSlashDescTranslateByteBudgetEviction(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	st := &p.slashDescTranslator
	st.mu.Lock()
	st.ensureLoadedLocked()
	bigVal := strings.Repeat("译", 4000) // ~12 KB UTF-8 per entry
	base := time.Now().UTC()
	for i := 0; i < 220; i++ {
		k := fmt.Sprintf("slash_desc|zh-hans|byte%06d", i)
		st.cache[k] = liveTextCacheEntry{
			Translated: bigVal,
			UpdatedAt:  base.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339Nano),
		}
		st.totalBytes += len(k) + len(bigVal) + 48
	}
	st.evictIfNeededLocked()
	gotBytes := st.totalBytes
	gotEntries := len(st.cache)
	st.mu.Unlock()
	if gotBytes > slashDescCacheMaxBytes {
		t.Fatalf("expected byte-budget eviction <= %d, got %d", slashDescCacheMaxBytes, gotBytes)
	}
	if gotEntries == 0 || gotEntries >= 220 {
		t.Fatalf("expected partial oldest-first eviction, got %d entries", gotEntries)
	}
}

func TestSlashDescTranslateMultiChunkSingleRetryAndChunkedFallback(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	// 1. Multi-chunk (>8 items) + bounded single-item retry when 1 item is dropped in chunk 0.
	var mu sync.Mutex
	var primaryChunkSizes []int
	singleRetries := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if strings.Contains(prompt, "Output ONLY the translated description") {
			singleRetries++
			return `单条补译说明文本`, nil
		}
		var arr []struct {
			I int    `json:"i"`
			T string `json:"t"`
		}
		const inputMarker = "Input:\n"
		if idx := strings.LastIndex(prompt, inputMarker); idx >= 0 {
			_ = json.Unmarshal([]byte(prompt[idx+len(inputMarker):]), &arr)
		}
		primaryChunkSizes = append(primaryChunkSizes, len(arr))
		var out []map[string]any
		for i := range arr {
			// Deliberately omit index 7 in the first 8-item chunk to trigger bounded single-item retry.
			if len(arr) == 8 && i == 7 {
				continue
			}
			out = append(out, map[string]any{"i": i, "t": fmt.Sprintf("命令说明译文第%d项", i)})
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}

	var items []AIAssistTranslateItem
	for i := 0; i < 10; i++ {
		items = append(items, AIAssistTranslateItem{
			ID:   fmt.Sprintf("m%d", i),
			Kind: "slash_desc",
			Text: fmt.Sprintf("Performs automated check number %d on workspace files.", i),
		})
	}
	bodyBytes, _ := json.Marshal(AIAssistTranslateRequest{
		Client:       "desktop",
		SourceModule: "desktop.slash_menu",
		TargetLang:   "zh-Hans",
		Items:        items,
	})
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(string(bodyBytes))))
	var resp AIAssistTranslateResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Translations) != 10 {
		t.Fatalf("expected all 10 items translated, got %d: %+v", len(resp.Translations), resp.Translations)
	}
	if len(primaryChunkSizes) != 2 || primaryChunkSizes[0] != 8 || primaryChunkSizes[1] != 2 {
		t.Fatalf("expected primary chunk sizes [8 2], got %v", primaryChunkSizes)
	}
	if singleRetries != 1 || resp.Translations["m7"] != "单条补译说明文本" {
		t.Fatalf("expected exactly 1 bounded single-item retry for m7, retries=%d, m7=%q", singleRetries, resp.Translations["m7"])
	}

	// 2. When primary fails completely across 10 new items, fallback model must also dispatch in chunks of <= 8.
	primaryModel := p.ResolveAIAssistModel(context.Background())
	var fallbackChunkSizes []int
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if modelEnum == primaryModel.Enum {
			return "", errors.New("primary overloaded")
		}
		var arr []struct {
			I int    `json:"i"`
			T string `json:"t"`
		}
		const inputMarker = "Input:\n"
		if idx := strings.LastIndex(prompt, inputMarker); idx >= 0 {
			_ = json.Unmarshal([]byte(prompt[idx+len(inputMarker):]), &arr)
		}
		fallbackChunkSizes = append(fallbackChunkSizes, len(arr))
		var out []map[string]any
		for i := range arr {
			out = append(out, map[string]any{"i": i, "t": fmt.Sprintf("回退模型译文第%d项", i)})
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}
	var fbItems []AIAssistTranslateItem
	for i := 0; i < 10; i++ {
		fbItems = append(fbItems, AIAssistTranslateItem{
			ID:   fmt.Sprintf("fb%d", i),
			Kind: "slash_desc",
			Text: fmt.Sprintf("Fallback validation workflow description number %d.", i),
		})
	}
	fbBody, _ := json.Marshal(AIAssistTranslateRequest{
		Client:       "ios",
		SourceModule: "ios.slash_picker",
		TargetLang:   "zh-Hans",
		Items:        fbItems,
	})
	recFB := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recFB, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(string(fbBody))))
	var respFB AIAssistTranslateResponse
	_ = json.Unmarshal(recFB.Body.Bytes(), &respFB)
	if len(respFB.Translations) != 10 {
		t.Fatalf("expected fallback to translate all 10 items, got %d", len(respFB.Translations))
	}
	if len(fallbackChunkSizes) != 2 || fallbackChunkSizes[0] != 8 || fallbackChunkSizes[1] != 2 {
		t.Fatalf("expected chunked fallback sizes [8 2], got %v", fallbackChunkSizes)
	}
}

func TestSlashDescTranslateRuneBudgetContinueServesTrailingCacheHits(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	// Seed trailing item into cache first.
	cachedText := "Already cached trailing command description."
	p.slashDescTranslator.mu.Lock()
	p.slashDescTranslator.ensureLoadedLocked()
	p.slashDescTranslator.putLocked(makeSlashDescCacheKey("zh-Hans", cachedText), "尾部已缓存译文")
	p.slashDescTranslator.mu.Unlock()

	var seenPrompts atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		seenPrompts.Add(1)
		var arr []struct {
			I int    `json:"i"`
			T string `json:"t"`
		}
		if idx := strings.LastIndex(prompt, "Input:\n"); idx >= 0 {
			_ = json.Unmarshal([]byte(prompt[idx+len("Input:\n"):]), &arr)
		}
		var out []map[string]any
		for i := range arr {
			out = append(out, map[string]any{"i": i, "t": fmt.Sprintf("超长译文%d", i)})
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}

	// Each item is capped at 800 runes by normalizeSlashDescText; 11 x 780 = 8580 runes (> 8000 batch cap),
	// so items 0..9 (7800 runes) are translated, item 10 is deferred, and trailing cached item c is STILL returned.
	items := make([]AIAssistTranslateItem, 0, 12)
	for i := 0; i < 11; i++ {
		txt := fmt.Sprintf("Long command description %02d ", i) + strings.Repeat("alpha ", 125)
		items = append(items, AIAssistTranslateItem{
			ID:   fmt.Sprintf("u%d", i),
			Kind: "slash_desc",
			Text: txt,
		})
	}
	items = append(items, AIAssistTranslateItem{ID: "c", Kind: "slash_desc", Text: cachedText})

	reqBody, _ := json.Marshal(AIAssistTranslateRequest{
		Client:       "desktop",
		SourceModule: "desktop.slash_menu",
		TargetLang:   "zh-Hans",
		Items:        items,
	})
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(string(reqBody))))
	var resp AIAssistTranslateResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Translations["u0"] == "" || resp.Translations["u9"] == "" {
		t.Fatalf("expected first 10 items within 8000-rune budget translated, got count=%d", len(resp.Translations))
	}
	if _, overflowPresent := resp.Translations["u10"]; overflowPresent {
		t.Fatalf("expected item u10 deferred due to 8000-rune budget, got %q", resp.Translations["u10"])
	}
	if resp.Translations["c"] != "尾部已缓存译文" {
		t.Fatalf("expected trailing cached item c to still be returned despite rune cap, got %+v", resp.Translations)
	}
}

func TestSlashDescTranslateDetachedContextCancellationStillWarmsCache(t *testing.T) {
	p := newSlashTranslatorTestProxy(t, t.TempDir())
	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	started := make(chan struct{})
	release := make(chan struct{})
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		close(started)
		<-release
		return `[{"i":0,"t":"取消请求后仍写入缓存"}]`, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	body := `{"targetLang":"zh-Hans","items":[{"id":"x0","kind":"slash_desc","text":"Detached cancellation cache warming description."}]}`
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)).WithContext(ctx)
	doneReq := make(chan struct{})
	go func() {
		defer close(doneReq)
		p.HandleAIAssistTranslate(httptest.NewRecorder(), req)
	}()

	<-started
	cancel()
	<-doneReq
	close(release)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if tr, hit := p.lookupSlashDescTranslation("zh-Hans", "Detached cancellation cache warming description."); hit && tr == "取消请求后仍写入缓存" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected detached background goroutine to populate slashDescTranslator cache after client context cancellation")
}

func TestSlashDescMixedKindIsolationWhenEnabled(t *testing.T) {
	dataDir := t.TempDir()
	p := newSlashTranslatorTestProxy(t, dataDir)
	on := true
	builtin := AIAssistEngineBuiltin
	lang := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		StepDetailTranslateEnabled:   &on,
		SlashCommandTranslateEnabled: &on,
		EngineMode:                   &builtin,
		TitleTranslateLang:           &lang,
	})

	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		if strings.Contains(prompt, "slash-command, skill, or MCP") {
			return `[{"i":0,"t":"斜杠命令专属译文"}]`, nil
		}
		return `[{"i":0,"t":"步骤详情专属译文"}]`, nil
	}

	mixed := `{"client":"desktop","sourceModule":"desktop.mixed","targetLang":"zh-Hans","items":[` +
		`{"id":"t0","kind":"thought","text":"Inspecting mixed step detail reasoning now."},` +
		`{"id":"sd0","kind":"slash_desc","text":"Reviews mixed slash command description isolation."}]}`
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(mixed)))
	var resp AIAssistTranslateResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Translations["t0"] != "步骤详情专属译文" || resp.Translations["sd0"] != "斜杠命令专属译文" {
		t.Fatalf("expected both partitioned kinds translated, got %+v", resp.Translations)
	}

	p.slashDescTranslator.flushToDisk()
	p.stepDetailTranslator.flushToDisk()
	slashBytes, err := os.ReadFile(filepath.Join(dataDir, "slash_command_translations.json"))
	if err != nil {
		t.Fatalf("read slash_command_translations.json: %v", err)
	}
	if !strings.Contains(string(slashBytes), "斜杠命令专属译文") || strings.Contains(string(slashBytes), "步骤详情专属译文") {
		t.Fatalf("slash_command_translations.json isolation violated: %s", string(slashBytes))
	}
	stepBytes, err := os.ReadFile(filepath.Join(dataDir, "step_detail_translations.json"))
	if err != nil {
		t.Fatalf("read step_detail_translations.json: %v", err)
	}
	if !strings.Contains(string(stepBytes), "步骤详情专属译文") || strings.Contains(string(stepBytes), "斜杠命令专属译文") {
		t.Fatalf("step_detail_translations.json isolation violated: %s", string(stepBytes))
	}
}
