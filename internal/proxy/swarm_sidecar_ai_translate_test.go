package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestSwarmSidecarAITranslateInjectionAndEndpoint(t *testing.T) {
	p := &Proxy{}

	// 1. Endpoint serves JS with ETag and 304 support
	req := httptest.NewRequest(http.MethodGet, "/gateway/swarm-ai-translate.js", nil)
	rec := httptest.NewRecorder()
	p.HandleSwarmSidecarAITranslateJS(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected non-empty ETag header")
	}
	body := rec.Body.String()
	for _, want := range []string{
		"__MGY_SWARM_AI_TRANSLATE__",
		"/gateway/ai-assist/prefs",
		"/gateway/ai-assist/translate",
		"desktop.swarm_board",
		"mgy-swarm-tr-toggle",
		"mgy-ai-prefs-updated",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("swarm_sidecar_ai_translate.js missing %q", want)
		}
	}

	req304 := httptest.NewRequest(http.MethodGet, "/gateway/swarm-ai-translate.js", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	p.HandleSwarmSidecarAITranslateJS(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec304.Code)
	}

	// 2. Swarm sidecar HTML receives /gateway/swarm-ai-translate.js for both zh and en UI langs
	swarmHTML := []byte(`<!DOCTYPE html><html><head><title>Swarm</title></head><body><div data-testid="swarm-board"></div></body></html>`)
	zhOut := string(rewriteSidecarHTMLWithLang(swarmHTML, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangZh))
	if !strings.Contains(zhOut, "/gateway/swarm-ai-translate.js?v=") {
		t.Fatalf("expected Swarm sidecar HTML (zh) to inject /gateway/swarm-ai-translate.js")
	}
	enOut := string(rewriteSidecarHTMLWithLang(swarmHTML, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangEn))
	if !strings.Contains(enOut, "/gateway/swarm-ai-translate.js?v=") {
		t.Fatalf("expected Swarm sidecar HTML (en) to inject /gateway/swarm-ai-translate.js")
	}

	// 3. Non-Swarm sidecar HTML (usage-monitor / powertools) does NOT receive /gateway/swarm-ai-translate.js
	otherHTML := []byte(`<!DOCTYPE html><html><head><title>Usage Monitor</title></head><body><div id="app"></div></body></html>`)
	otherOut := string(rewriteSidecarHTMLWithLang(otherHTML, "/gateway/sidecar-ui/usage-monitor/panel", i18n.LangZh))
	if strings.Contains(otherOut, "/gateway/swarm-ai-translate.js") {
		t.Fatalf("expected non-Swarm sidecar HTML not to inject /gateway/swarm-ai-translate.js")
	}
}

func TestAllTranslatorsRespectTargetLangIncludingEnglishAndKorean(t *testing.T) {
	// English target must translate non-English text while skipping English text (0 LLM calls).
	if !stepDetailNeedsTranslation("修复网关反向代理配置", "en") {
		t.Fatalf("expected Chinese text to need translation when targetLang=en")
	}
	if stepDetailNeedsTranslation("Fix gateway reverse proxy config", "en") {
		t.Fatalf("expected English text to be skipped when targetLang=en")
	}
	if !liveTextNeedsTranslation("正在运行单元测试", "en") {
		t.Fatalf("expected Chinese focus to need translation when targetLang=en")
	}
	if liveTextNeedsTranslation("Running unit tests", "en") {
		t.Fatalf("expected English focus to be skipped when targetLang=en")
	}
	if !swarmTextNeedsTranslation("完成蜂群协作板自动翻译", "en") {
		t.Fatalf("expected Chinese swarm text to need translation when targetLang=en")
	}
	if swarmTextNeedsTranslation("Completed swarm board auto translation", "en") {
		t.Fatalf("expected English swarm text to be skipped when targetLang=en")
	}

	// resolveStepDetailTargetLang and resolveLiveTranslateTargetLang allow explicit "en" target.
	prefs := AIAssistPrefs{TitleTranslateLang: "en"}
	if lang, name, ok := resolveStepDetailTargetLang(prefs, "en", ""); !ok || lang != "en" || name != "English" {
		t.Fatalf("resolveStepDetailTargetLang(en) = (%q, %q, %v), want (en, English, true)", lang, name, ok)
	}
	if lang, name, ok := resolveLiveTranslateTargetLang(prefs, ""); !ok || lang != "en" || name != "English" {
		t.Fatalf("resolveLiveTranslateTargetLang(en) = (%q, %q, %v), want (en, English, true)", lang, name, ok)
	}

	// Korean fast tool activity path
	if tr, ok := translateSwarmToolActivityFast("Read store.go", "ko", false); !ok || tr != "읽기: store.go" {
		t.Fatalf("translateSwarmToolActivityFast(ko) = (%q, %v), want (읽기: store.go, true)", tr, ok)
	}

	// UI subtitles must NOT hardcode 简体中文 / 繁體中文
	if strings.Contains(desktopAIAssistScriptRaw, "翻译为简体中文") || strings.Contains(desktopAIAssistScriptRaw, "翻譯為繁體中文") {
		t.Fatalf("desktop_ai_assist.js must not hardcode 简体中文/繁體中文 in feature subtitles")
	}
	// Desktop outline drawer must wire /gateway/cascade/chapters
	if !strings.Contains(desktopPowerToolsScriptRaw, "/gateway/cascade/chapters") {
		t.Fatalf("desktop_power_tools.js must wire /gateway/cascade/chapters for outline chapter titles")
	}
}
