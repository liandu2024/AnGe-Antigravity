package proxy

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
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

func TestSwarmSidecarAITranslate_MicrotaskCoalesceAndScrollEnd(t *testing.T) {
	js := swarmSidecarAITranslateJSRaw
	for _, needle := range []string{
		"microScanPending: false",
		"if (relevant && !state.microScanPending)",
		`"onscrollend" in window`,
		`window.addEventListener("scrollend"`,
		"{ capture: true, passive: true }",
	} {
		if !strings.Contains(js, needle) {
			t.Fatalf("swarm_sidecar_ai_translate.js missing smoothness optimization: %q", needle)
		}
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	// Behavioral Node test: microtask coalescing + scrollend vs Safari fallback trailing debounce
	runCase := func(withScrollEnd bool) {
		flag := "false"
		if withScrollEnd {
			flag = "true"
		}
		harness := `
const assert = require("assert");
const winListeners = new Map();
const observers = [];
let scanQsaCalls = 0;

const fakeBody = {
  nodeType: 1,
  id: "",
  isConnected: true,
  closest: () => null,
  appendChild() {},
  querySelectorAll() { scanQsaCalls++; return []; },
  querySelector: () => null
};

global.window = global;
if (` + flag + `) {
  global.onscrollend = null;
}
global.innerHeight = 800;
global.addEventListener = (t, fn, opts) => {
  if (!winListeners.has(t)) winListeners.set(t, []);
  winListeners.get(t).push({ fn, opts });
};
global.removeEventListener = () => {};
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; observers.push(this); }
  observe() {}
  disconnect() {}
};
global.document = {
  readyState: "complete",
  hidden: false,
  documentElement: { getAttribute: () => "zh" },
  body: fakeBody,
  getElementById: () => null,
  createElement: () => ({ id: "", style: {}, setAttribute() {}, addEventListener() {} }),
  querySelector: () => null,
  querySelectorAll: () => { scanQsaCalls++; return []; },
  addEventListener: () => {},
  createTreeWalker: () => ({ nextNode: () => null })
};
global.fetch = async () => ({
  ok: true,
  status: 200,
  json: async () => ({
    available: true,
    enabled: true,
    swarmTranslateEnabled: true,
    titleTranslateLang: "zh"
  })
});
` + js + `

(async () => {
  await new Promise((r) => setTimeout(r, 80));
  assert.ok(observers.length >= 1, "MutationObserver must be active when swarm translation is enabled");

  // 1. Five MutationObserver batches in the same tick coalesce into 1 microtask scan
  scanQsaCalls = 0;
  const mutEl = { nodeType: 1, id: "msg-1", closest: () => null };
  for (let i = 0; i < 5; i++) {
    observers[0].cb([{ type: "childList", target: mutEl }]);
  }
  await Promise.resolve();
  await Promise.resolve();
  const oneScanCalls = scanQsaCalls;
  assert.ok(oneScanCalls > 0, "coalesced microtask must invoke scanSwarmDOM once");
  // Compare against a single batch to confirm 5 batches cost the exact same as 1 batch
  scanQsaCalls = 0;
  observers[0].cb([{ type: "childList", target: mutEl }]);
  await Promise.resolve();
  await Promise.resolve();
  assert.strictEqual(oneScanCalls, scanQsaCalls, "5 same-tick MutationObserver bursts must coalesce to 1 scan");

  // 2. Verify scrollend vs fallback passive trailing scroll debounce
  if (` + flag + `) {
    const se = winListeners.get("scrollend") || [];
    assert.strictEqual(se.length, 1, "must bind scrollend when supported");
    assert.deepStrictEqual(se[0].opts, { capture: true, passive: true });
    assert.strictEqual((winListeners.get("scroll") || []).length, 0, "must not bind scroll when scrollend is supported");
    scanQsaCalls = 0;
    se[0].fn({});
    await new Promise((r) => setTimeout(r, 120));
    assert.ok(scanQsaCalls > 0, "scrollend must trigger deferred scan");
  } else {
    const sc = winListeners.get("scroll") || [];
    assert.strictEqual(sc.length, 1, "must bind scroll fallback when scrollend is absent");
    assert.deepStrictEqual(sc[0].opts, { capture: true, passive: true });
    scanQsaCalls = 0;
    sc[0].fn({});
    await new Promise((r) => setTimeout(r, 80));
    assert.strictEqual(scanQsaCalls, 0, "trailing debounce must NOT scan mid-scroll");
    sc[0].fn({}); // resets 160ms trailing timer
    await new Promise((r) => setTimeout(r, 100));
    assert.strictEqual(scanQsaCalls, 0, "reset trailing timer must still defer scan");
    await new Promise((r) => setTimeout(r, 160));
    assert.ok(scanQsaCalls > 0, "trailing fallback must scan once scrolling rests");
  }

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
		cmd := exec.Command(nodeBin, "-")
		cmd.Stdin = strings.NewReader(harness)
		if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
			t.Fatalf("swarm sidecar behavioral test (withScrollEnd=%v) failed: err=%v\n%s", withScrollEnd, err, string(out))
		}
	}

	runCase(true)
	runCase(false)
}
