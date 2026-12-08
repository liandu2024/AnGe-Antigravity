package proxy

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestPowertoolsNativeI18nSyncAndRoute(t *testing.T) {
	tmpHome := t.TempDir()
	libDir := filepath.Join(tmpHome, ".gemini", "config", "plugins", "agy-powertools", "lib")
	localesDir := filepath.Join(libDir, "locales")
	if err := os.MkdirAll(localesDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	nativeJS := `(() => {
  const pairs = [["Knowledge Work", "日常工作"], ["Software Engineering", "软件开发"]];
  const excluded = ` + "`" + `[data-agy-powertools-root],[data-project-label]` + "`" + `;
  const attrExcluded = ` + "`" + `[data-agy-powertools-root],[data-project-label]` + "`" + `;
  globalThis.__testLoadedLang = globalThis.__agyInitialSettings?.language;
})();`
	zhTwJS := `export function toZhTw(s) { return s.replace("软件开发", "軟體開發"); }`
	jaJS := `export default { "lang": "ja", "entries": { "Knowledge Work": "ナレッジワーク" } };`

	if err := os.WriteFile(filepath.Join(libDir, "native-i18n.js"), []byte(nativeJS), 0o644); err != nil {
		t.Fatalf("write native-i18n.js: %v", err)
	}
	if err := os.WriteFile(filepath.Join(libDir, "zh-tw.mjs"), []byte(zhTwJS), 0o644); err != nil {
		t.Fatalf("write zh-tw.mjs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localesDir, "ja.mjs"), []byte(jaJS), 0o644); err != nil {
		t.Fatalf("write ja.mjs: %v", err)
	}

	t.Setenv("HOME", tmpHome)
	resetPowertoolsI18nCache()
	t.Cleanup(resetPowertoolsI18nCache)

	// 1. Script tag emitted for zh/zh-Hant/ja and skipped for en.
	zhTag := powertoolsNativeI18nScriptTag(i18n.LangZh)
	if !strings.Contains(zhTag, `/gateway/host-native-i18n.js?lang=zh&v=`) {
		t.Fatalf("unexpected zh script tag: %s", zhTag)
	}
	if enTag := powertoolsNativeI18nScriptTag(i18n.LangEn); enTag != "" {
		t.Fatalf("expected empty tag for en, got %q", enTag)
	}

	// 2. HTTP handler serves zh bundle with protected MultiGravity selectors and zh-tw helper.
	p := &Proxy{}
	req := httptest.NewRequest(http.MethodGet, "/gateway/host-native-i18n.js?lang=zh", nil)
	rec := httptest.NewRecorder()
	p.HandleHostNativeI18nJS(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"language":"zh-CN"`,
		`function toZhTw(s)`,
		`"日常工作"`,
		`#mgy-ange-settings-panel`,
		`#mgy-desktop-lang-popover`,
		`[data-no-i18n]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in served bundle", want)
		}
	}
	if strings.Contains(body, "export function") {
		t.Fatalf("export keyword must be stripped for classic browser script execution")
	}

	// 3. ETag 304 negotiation works.
	etag := rec.Header().Get("ETag")
	req304 := httptest.NewRequest(http.MethodGet, "/gateway/host-native-i18n.js?lang=zh", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	p.HandleHostNativeI18nJS(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for matching ETag, got %d", rec304.Code)
	}

	// 4. Japanese bundle injects __agyLocalePack from locales/ja.mjs.
	reqJa := httptest.NewRequest(http.MethodGet, "/gateway/host-native-i18n.js?lang=ja", nil)
	recJa := httptest.NewRecorder()
	p.HandleHostNativeI18nJS(recJa, reqJa)
	if !strings.Contains(recJa.Body.String(), `"language":"ja"`) || !strings.Contains(recJa.Body.String(), `globalThis.__agyLocalePack=`) || !strings.Contains(recJa.Body.String(), `ナレッジワーク`) {
		t.Fatalf("expected ja locale pack in bundle, got: %s", recJa.Body.String())
	}

	// 5. Sidecar HTML injection includes host-native-i18n.js for zh and skips for en/usage-monitor.
	sample := []byte(`<!DOCTYPE html><html><head><title>Swarm</title></head><body><div>Knowledge Work</div></body></html>`)
	zhSidecar := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangZh))
	if !strings.Contains(zhSidecar, "/gateway/host-native-i18n.js?lang=zh") {
		t.Fatalf("expected sidecar HTML to include host-native-i18n.js for zh")
	}
	enSidecar := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangEn))
	if strings.Contains(enSidecar, "/gateway/host-native-i18n.js") {
		t.Fatalf("expected en sidecar HTML not to include host-native-i18n.js")
	}
}
