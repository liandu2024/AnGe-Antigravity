package proxy

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func containsHan(b []byte) bool {
	for _, r := range string(b) {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestResolveDesktopLangPrecedence(t *testing.T) {
	prev := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prev)

	// 1. Accept-Language weighted negotiation
	reqJa := httptest.NewRequest(http.MethodGet, "/", nil)
	reqJa.Header.Set("Accept-Language", "en-US;q=0.7, ja-JP;q=0.9, zh-CN;q=0.5")
	if got := ResolveDesktopLang(reqJa); got != i18n.LangJa {
		t.Fatalf("Accept-Language ja highest weight: got %q, want ja", got)
	}

	reqZhTW := httptest.NewRequest(http.MethodGet, "/", nil)
	reqZhTW.Header.Set("Accept-Language", "zh-TW,zh-Hant;q=0.9,en-US;q=0.7")
	if got := ResolveDesktopLang(reqZhTW); got != i18n.LangZhHant {
		t.Fatalf("Accept-Language zh-TW highest weight: got %q, want zh-Hant", got)
	}

	reqZhHK := httptest.NewRequest(http.MethodGet, "/?lang=zh-HK", nil)
	if got := ResolveDesktopLang(reqZhHK); got != i18n.LangZhHant {
		t.Fatalf("?lang=zh-HK: got %q, want zh-Hant", got)
	}

	reqTr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTr.Header.Set("Accept-Language", "en-US;q=0.7, tr-TR;q=0.95, zh-CN;q=0.5")
	if got := ResolveDesktopLang(reqTr); got != i18n.LangTr {
		t.Fatalf("Accept-Language tr-TR highest weight: got %q, want tr", got)
	}

	reqTrQuery := httptest.NewRequest(http.MethodGet, "/?lang=tr-TR", nil)
	if got := ResolveDesktopLang(reqTrQuery); got != i18n.LangTr {
		t.Fatalf("?lang=tr-TR: got %q, want tr", got)
	}
	if got := ResolveDesktopLangPref(reqTrQuery); got != i18n.LangTr {
		t.Fatalf("ResolveDesktopLangPref(?lang=tr-TR): got %q, want tr", got)
	}

	reqTrCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTrCookie.Header.Set("Accept-Language", "en-US,en;q=0.9")
	reqTrCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "tr"})
	if got := ResolveDesktopLang(reqTrCookie); got != i18n.LangTr {
		t.Fatalf("cookie tr should override Accept-Language en, got %q", got)
	}

	reqFr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqFr.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	if got := ResolveDesktopLang(reqFr); got != i18n.LangEn {
		t.Fatalf("non-zh/ja Accept-Language should map to en, got %q", got)
	}

	// 2. Cookie overrides Accept-Language
	reqCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCookie.Header.Set("Accept-Language", "ja-JP,ja;q=0.9")
	reqCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "en"})
	if got := ResolveDesktopLang(reqCookie); got != i18n.LangEn {
		t.Fatalf("cookie en should override Accept-Language ja, got %q", got)
	}

	// 3. Explicit ?lang= overrides cookie
	reqQuery := httptest.NewRequest(http.MethodGet, "/?lang=zh", nil)
	reqQuery.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "en"})
	if got := ResolveDesktopLang(reqQuery); got != i18n.LangZh {
		t.Fatalf("?lang=zh should override cookie en, got %q", got)
	}

	// 3b. Explicit non-zh/ja ?lang= or cookie maps to en (never falls through to zh)
	reqUnknownQuery := httptest.NewRequest(http.MethodGet, "/?lang=ko-KR", nil)
	if got := ResolveDesktopLang(reqUnknownQuery); got != i18n.LangEn {
		t.Fatalf("?lang=ko-KR should fall back to en, got %q", got)
	}
	reqUnknownCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUnknownCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "de-DE"})
	if got := ResolveDesktopLang(reqUnknownCookie); got != i18n.LangEn {
		t.Fatalf("cookie de-DE should fall back to en, got %q", got)
	}

	// 4. Empty Accept-Language falls back to gateway active lang
	reqEmpty := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := ResolveDesktopLang(reqEmpty); got != i18n.LangZh {
		t.Fatalf("empty Accept-Language should fall back to gateway lang zh, got %q", got)
	}
}

func TestLocalizeMainJSForLang_Trilingual(t *testing.T) {
	sample := []byte(`const a = "New Conversation"; const b = { text: "Settings", label: "Automations" }; const c = "This Computer"; const d = "@import url('https://fonts.googleapis.com/css2');"; this._disposeEntry(a)},3E4);`)

	// English: patches applied, zero Chinese characters, native English preserved
	enOut := LocalizeMainJSForLang(sample, i18n.LangEn)
	if containsHan(enOut) {
		t.Fatalf("EN bundle must contain zero Han chars, got: %s", string(enOut))
	}
	if !bytes.Contains(enOut, []byte(`"New Conversation"`)) || !bytes.Contains(enOut, []byte(`text: "Settings"`)) {
		t.Fatalf("EN bundle should preserve native English strings, got: %s", string(enOut))
	}
	if bytes.Contains(enOut, []byte(`fonts.googleapis.com`)) || !bytes.Contains(enOut, []byte(`this._disposeEntry(a)},0)`)) {
		t.Fatalf("EN bundle must still apply runtime patches, got: %s", string(enOut))
	}

	// Japanese: Japanese strings applied, patches applied
	jaOut := LocalizeMainJSForLang(sample, i18n.LangJa)
	if !bytes.Contains(jaOut, []byte(`"新しい会話"`)) || !bytes.Contains(jaOut, []byte(`text: "設定"`)) || !bytes.Contains(jaOut, []byte(`"このPC"`)) {
		t.Fatalf("JA bundle missing expected Japanese translations: %s", string(jaOut))
	}
	if bytes.Contains(jaOut, []byte(`新建会话`)) || bytes.Contains(jaOut, []byte(`系统设置`)) {
		t.Fatalf("JA bundle leaked Chinese strings: %s", string(jaOut))
	}

	// Traditional Chinese: authentic Taiwan/HK strings applied, zero Simplified Chinese leakage
	zhHantOut := LocalizeMainJSForLang(sample, i18n.LangZhHant)
	if !bytes.Contains(zhHantOut, []byte(`"新增對話"`)) || !bytes.Contains(zhHantOut, []byte(`text: "系統設定"`)) || !bytes.Contains(zhHantOut, []byte(`"這部電腦"`)) {
		t.Fatalf("ZH-HANT bundle missing expected Traditional Chinese translations: %s", string(zhHantOut))
	}
	if bytes.Contains(zhHantOut, []byte(`新建会话`)) || bytes.Contains(zhHantOut, []byte(`系统设置`)) {
		t.Fatalf("ZH-HANT bundle leaked Simplified Chinese strings: %s", string(zhHantOut))
	}

	// Turkish: Turkish strings applied, patches applied, zero Chinese/Japanese leakage
	trOut := LocalizeMainJSForLang(sample, i18n.LangTr)
	if containsHan(trOut) {
		t.Fatalf("TR bundle must contain zero Han chars, got: %s", string(trOut))
	}
	if !bytes.Contains(trOut, []byte(`"Yeni Sohbet"`)) || !bytes.Contains(trOut, []byte(`text: "Ayarlar"`)) || !bytes.Contains(trOut, []byte(`"Bu Bilgisayar"`)) {
		t.Fatalf("TR bundle missing expected Turkish translations: %s", string(trOut))
	}
	if bytes.Contains(trOut, []byte(`fonts.googleapis.com`)) || !bytes.Contains(trOut, []byte(`this._disposeEntry(a)},0)`)) {
		t.Fatalf("TR bundle must still apply runtime patches, got: %s", string(trOut))
	}

	// Chinese: existing behavior preserved
	zhOut := LocalizeMainJSForLang(sample, i18n.LangZh)
	if !bytes.Contains(zhOut, []byte(`"新建会话"`)) || !bytes.Contains(zhOut, []byte(`text: "系统设置"`)) {
		t.Fatalf("ZH bundle missing expected Chinese translations: %s", string(zhOut))
	}
}

func TestLocalizeRPCResponseForLang(t *testing.T) {
	body := []byte(`{"groups":[{"displayName":"Gemini Models","description":"You have used some of your weekly limit, it will fully refresh in 2 days, 4 hours."}]}`)
	path := "/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary"

	enOut := LocalizeRPCResponseForLang(path, body, i18n.LangEn)
	if string(enOut) != string(body) {
		t.Fatalf("EN RPC response should remain verbatim English, got: %s", string(enOut))
	}

	// Empty or unsupported locale must also stay verbatim English (never fall back to Chinese)
	for _, fallbackLang := range []string{"", "ko-KR", "fr-FR"} {
		out := LocalizeRPCResponseForLang(path, body, fallbackLang)
		if string(out) != string(body) || containsHan(out) {
			t.Fatalf("RPC response for %q should remain verbatim English, got: %s", fallbackLang, string(out))
		}
	}

	jaOut := LocalizeRPCResponseForLang(path, body, i18n.LangJa)
	if !strings.Contains(string(jaOut), "Gemini モデル") || !strings.Contains(string(jaOut), "2日 4時間後に完全リセットされます。") {
		t.Fatalf("JA RPC response mismatch: %s", string(jaOut))
	}

	zhHantOut := LocalizeRPCResponseForLang(path, body, i18n.LangZhHant)
	if !strings.Contains(string(zhHantOut), "Gemini 模型群") || !strings.Contains(string(zhHantOut), "每週額度") || !strings.Contains(string(zhHantOut), "2 天 4 小時 後完全重新整理。") {
		t.Fatalf("ZH-HANT RPC response mismatch: %s", string(zhHantOut))
	}
	if strings.Contains(string(zhHantOut), "每周额度") || strings.Contains(string(zhHantOut), "完全刷新") {
		t.Fatalf("ZH-HANT RPC response leaked Simplified Chinese: %s", string(zhHantOut))
	}

	trOut := LocalizeRPCResponseForLang(path, body, i18n.LangTr)
	if !strings.Contains(string(trOut), "Gemini Modelleri") || !strings.Contains(string(trOut), "2 gün 4 saat içinde tamamen yenilenecek.") {
		t.Fatalf("TR RPC response mismatch: %s", string(trOut))
	}
	if containsHan(trOut) {
		t.Fatalf("TR RPC response leaked Han chars: %s", string(trOut))
	}

	zhOut := LocalizeRPCResponseForLang(path, body, i18n.LangZh)
	if !strings.Contains(string(zhOut), "Gemini 模型群") {
		t.Fatalf("ZH RPC response mismatch: %s", string(zhOut))
	}
}

func TestDesktopStaticTurkishHelpers(t *testing.T) {
	splash := string(desktopConnectingSplashHTML(i18n.LangTr))
	if !strings.Contains(splash, `<html lang="tr">`) || !strings.Contains(splash, "AnGe-Gravity Başlatılıyor...") {
		t.Fatalf("TR splash mismatch: %s", splash)
	}
	inter := desktopTextInterceptorJS(i18n.LangTr)
	if !strings.Contains(inter, `"Yeni Sohbet"`) || !strings.Contains(inter, `"Düşünüyor..."`) {
		t.Fatalf("TR text interceptor mismatch: %s", inter)
	}
	switcher := desktopLangSwitcherJS(i18n.LangTr, i18n.LangTr)
	for _, want := range []string{`["tr", "Türkçe"]`, `"Otomatik"`, `"Dil"`, `Ayarlar`} {
		if !strings.Contains(switcher, want) {
			t.Fatalf("TR desktop switcher missing %q: %s", want, switcher)
		}
	}
}

func TestDesktopTextInterceptorSafetyAndThemePresetFix(t *testing.T) {
	// T2-001: No createTextNode hijack, full ancestor closest() guard, no bare programming keywords in DOM interceptor dict
	for _, lang := range []string{i18n.LangZh, i18n.LangZhHant, i18n.LangJa, i18n.LangTr} {
		js := desktopTextInterceptorJS(lang)
		if strings.Contains(js, "Document.prototype.createTextNode") {
			t.Fatalf("desktopTextInterceptorJS(%q) must NOT hijack Document.prototype.createTextNode (T2-001)", lang)
		}
		if !strings.Contains(js, "el.closest(") || !strings.Contains(js, "[contenteditable='true']") || !strings.Contains(js, ".monaco-editor") {
			t.Fatalf("desktopTextInterceptorJS(%q) missing full ancestor closest() safety guard (T2-001)", lang)
		}
		for _, forbiddenKey := range []string{`"None":`, `"Delete":`, `"Status":`, `"Read":`, `"Pin":`, `"Running":`, `"Created":`, `"Updated":`, `"Repo":`, `"Environment":`, `"Folders":`, `"Skills":`, `"Rules":`} {
			if strings.Contains(js, forbiddenKey) {
				t.Fatalf("desktopTextInterceptorJS(%q) must NOT include bare programming keyword %s in global DOM interceptor dict (T2-001)", lang, forbiddenKey)
			}
		}
	}
	if enJS := desktopTextInterceptorJS(i18n.LangEn); enJS != "" {
		t.Fatalf("desktopTextInterceptorJS(en) must be empty, got %d bytes", len(enJS))
	}

	// T2-003: desktopThemePresetFixJS only maps known legacy zh names and NEVER resets unknown/plugin presets to null
	if strings.Contains(desktopThemePresetFixJS, "return null") {
		t.Fatal("desktopThemePresetFixJS must NOT overwrite unknown/plugin theme presets to null (T2-003)")
	}
	if !strings.Contains(desktopThemePresetFixJS, `"深邃炭黑": "Default Dark"`) || !strings.Contains(desktopThemePresetFixJS, `return v;`) {
		t.Fatal("desktopThemePresetFixJS must reverse-map legacy zh names and pass unknown presets through")
	}

	// T2-011: desktopLangSwitcherJS syncs language selection to /gateway/ui-preferences
	sw := desktopLangSwitcherJS(i18n.LangZh, "zh")
	if !strings.Contains(sw, "/gateway/ui-preferences") || !strings.Contains(sw, "appLanguage") {
		t.Fatal("desktopLangSwitcherJS must sync selected language to /gateway/ui-preferences (T2-011)")
	}
}

func TestHandleDesktopBundleAndIndexContracts(t *testing.T) {
	p := &Proxy{}

	// 1. T4-003 / OPT-02: HandleDesktopBundle serves gzipped JS with immutable cache headers & 304 support
	reqGz := httptest.NewRequest(http.MethodGet, "/gateway/desktop-bundle.js", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	p.HandleDesktopBundle(recGz, reqGz)
	if recGz.Code != http.StatusOK {
		t.Fatalf("HandleDesktopBundle status = %d", recGz.Code)
	}
	if ct := recGz.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if cc := recGz.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "max-age=31536000") {
		t.Fatalf("unexpected Cache-Control: %q", cc)
	}
	if recGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", recGz.Header().Get("Content-Encoding"))
	}
	etag := recGz.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag")
	}
	gr, err := gzip.NewReader(bytes.NewReader(recGz.Body.Bytes()))
	if err != nil {
		t.Fatalf("invalid gzip body: %v", err)
	}
	unzipped, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	bundleStr := string(unzipped)
	for _, marker := range []string{"__MGY_DESKTOP_AI_ASSIST_INIT__", "__MGY_DESKTOP_POWER_TOOLS_LOADED__", "__MGY_DESKTOP_DRAFTS_SYNC_LOADED__"} {
		if !strings.Contains(bundleStr, marker) {
			t.Fatalf("HandleDesktopBundle missing combined script marker %q", marker)
		}
	}

	// Conditional 304 Not Modified
	req304 := httptest.NewRequest(http.MethodGet, "/gateway/desktop-bundle.js", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	p.HandleDesktopBundle(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec304.Code)
	}

	// 2. Verify HandleDesktopIndex externalizes the 3 big scripts, injects Google Fonts blocker (T4-010),
	// and restricts desktopThemePresetFixJS to zh ONLY (T2-003).
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter"><script src="/main.js"></script></head><body><div id="root"></div></body></html>`))
	}))
	defer upstream.Close()
	p.shortClient = upstream.Client()
	p.mu.Lock()
	p.activePort = upstream.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "tok"
	p.mu.Unlock()

	for _, tc := range []struct {
		lang         string
		wantThemeFix bool
	}{
		{i18n.LangZh, true},
		{i18n.LangEn, false},
		{i18n.LangZhHant, false},
		{i18n.LangJa, false},
		{i18n.LangTr, false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?lang="+tc.lang, nil)
		rec := httptest.NewRecorder()
		p.HandleDesktopIndex(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HandleDesktopIndex(%s) status = %d", tc.lang, rec.Code)
		}
		html := rec.Body.String()
		if !strings.Contains(html, `<script defer src="/gateway/desktop-bundle.js?v=`) {
			t.Fatalf("HandleDesktopIndex(%s) must reference external /gateway/desktop-bundle.js?v=", tc.lang)
		}
		if strings.Contains(html, "__MGY_DESKTOP_AI_ASSIST_INIT__") || strings.Contains(html, "__MGY_DESKTOP_POWER_TOOLS_LOADED__") {
			t.Fatalf("HandleDesktopIndex(%s) must NOT inline raw 576KB scripts into HTML (T4-003)", tc.lang)
		}
		if !strings.Contains(html, "mgy-system-fonts-css") || !strings.Contains(html, "isBlockedFontLink") {
			t.Fatalf("HandleDesktopIndex(%s) missing T4-010 system fonts CSS or runtime Google Fonts DOM blocker", tc.lang)
		}
		if strings.Contains(html, `href="https://fonts.googleapis.com/css2?family=Inter"`) {
			t.Fatalf("HandleDesktopIndex(%s) failed to strip static Google Fonts stylesheet", tc.lang)
		}
		hasThemeFix := strings.Contains(html, "LEGACY_ZH_TO_EN")
		if hasThemeFix != tc.wantThemeFix {
			t.Fatalf("HandleDesktopIndex(%s) hasThemeFix=%v, want %v (T2-003)", tc.lang, hasThemeFix, tc.wantThemeFix)
		}
		if !strings.Contains(html, `.surface-composer > :has(~ .surface-composer-card) [data-testid="input-box-bottom-toolbar"]`) {
			t.Fatalf("HandleDesktopIndex(%s) missing nested new-conversation context bar divider selector", tc.lang)
		}
		if strings.Contains(html, `.surface-composer > :has(> [data-testid="input-box-bottom-toolbar"])`) {
			t.Fatalf("HandleDesktopIndex(%s) must NOT restrict native new-conversation context bar selector to direct child >", tc.lang)
		}
		if !strings.Contains(html, `.agy-home .pb-6:has(.surface-composer:not(.agy-floating-composer-pill))`) {
			t.Fatalf("HandleDesktopIndex(%s) missing new-conversation bottom-padding parity rule aligning pb-6 to pb-4", tc.lang)
		}
		if !strings.Contains(html, `.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card [data-lexical-editor="true"]`) ||
			!strings.Contains(html, `.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card [data-lexical-placeholder="true"]`) {
			t.Fatalf("HandleDesktopIndex(%s) missing composer editor/placeholder horizontal alignment rules", tc.lang)
		}
		if !strings.Contains(html, `.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card > .relative.w-full > .border-b.border-border:has([data-testid="input-attachment"])`) {
			t.Fatalf("HandleDesktopIndex(%s) missing symmetric attachment preview bar inset rule", tc.lang)
		}
		if !strings.Contains(html, `.surface-composer.agy-floating-composer-pill > .surface-composer-card {`) {
			t.Fatalf("HandleDesktopIndex(%s) missing uniform 8px padding rule for floating composer pill card", tc.lang)
		}
		if !strings.Contains(html, `[data-testid="aux-pane-floating-composer-host"]`) {
			t.Fatalf("HandleDesktopIndex(%s) missing hide rule for maximized file/side-panel floating composer", tc.lang)
		}
		for _, want := range []string{
			`padding: 0 8px 8px !important;`,
			`padding: 8px 0 !important;`,
			`top: 8px !important;`,
			`margin: 0 -8px 0 -8px !important;`,
			`padding: 8px !important;`,
			`padding: 0 !important;`,
			`padding-bottom: 8px !important;`,
			`[data-testid="queued-messages-card"]`,
			`--card-gap: 8px !important;`,
			`--card-gap-left: 0px !important;`,
			`height: 44px !important;`,
			`[data-testid="sidebar-navigation-items"]`,
			`grid-template-columns: repeat(2, minmax(0, 1fr)) !important;`,
			`[data-testid="automations-button"]`,
			`[data-testid="plugins-button"]`,
			`[data-testid="automations-shortcut"]`,
			`padding: 8px 7px 0 8px !important;`,
			`[data-testid="overview-panel-host"]:has(> [data-testid="overview-panel-host-sibling"]:not([data-ending-style])) [data-testid="conversation-view"]`,
			`--overview-panel-reserve: 336px;`,
			`[data-testid="autoscroll-viewport"]`,
			`padding-top: 8px !important;`,
			`padding-left: calc(var(--conversation-nav-reserve, 0px) + 8px) !important;`,
			`padding-right: calc(var(--overview-panel-reserve, 0px) + 8px) !important;`,
			`[data-testid="overview-panel-host-gutter"]`,
			`[data-testid="planner-response-text"]`,
			`[data-testid="agent-response"] .px-2:has(> [data-markdown-root])`,
			`padding: 8px 0 !important;`,
			`[data-testid="worked-for-collapsible"]`,
			`[data-testid="tool-group-collapsible"]`,
			`.inline-pill`,
			`padding: 4px 8px 4px 4px !important;`,
			`body [data-markdown-root] :not(pre) > code`,
			`[data-testid="conversation-list-sidebar"][data-sidebar-scroll-container="true"]`,
			`[data-testid="side-panel-new-tab-view"]`,
			`[data-testid="overview-panel"]`,
			`[data-testid="step-plan"]`,
			`[data-testid="changed-files-card-header"]`,
			`[data-testid="changed-files-card-review"]`,
			`[data-testid="user-message-bubble"]`,
			`[data-testid="user-message-media-scroll"] > div`,
			`[data-testid="user-input-step"] div:has(> [data-testid="user-message-media-scroll"])`,
			`@layer components`,
			`row-gap: 0 !important;`,
			`body [data-markdown-root] > :not(style) + :not(style)`,
			`margin-top: 16px !important;`,
			`body [data-markdown-root] li > :is(ul, ol, pre, blockquote, table)`,
			`body [data-markdown-root] :is(li, blockquote) > :is(ul, ol):not(.contains-task-list):not(:has(> li.task-list-item))`,
			`padding-inline-start: calc(var(--spacing, 0.25rem) * 4) !important;`,
			`margin-top: 8px !important;`,
			`body [data-markdown-root] li.task-checked > .task-checked-content`,
			`[data-testid="artifact-view"] [data-print-root]`,
			`[data-testid="agent-response"] .bleed-contain:has(> div > .group\/terminal-card)`,
			`max-height: none !important;`,
			`body [data-testid="cascade-system-message-toolbar"] [data-testid="idle-status-text"]`,
			`[data-testid="turn-cards-container"]:empty`,
			`[data-testid="remote-automation-oauth-consent-callout"]`,
			`.sticky:has([data-testid="plugins-tabs"]) + div`,
			`[data-testid="customizations-marketplace"]`,
			`body [data-markdown-root] pre:has(> div)`,
			`body [data-markdown-root] pre > .md-code-surface`,
			`[role="tooltip"]`,
			`.settings-modal-container .max-w-2xl`,
			`padding: 16px 16px 24px !important;`,
			`.settings-modal-container .bg-sidebar`,
			`padding: 16px 0 12px 0 !important;`,
			`padding: 16px 8px 8px !important;`,
			`.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > :first-child`,
			`--sash-line-top: 44px !important;`,
			`width: 1px !important;`,
			`box-shadow: inset 1px 0 0 var(--sash-line) !important;`,
			`.agy-inset-shell .agy-sheet[data-sheet-inset]:not([data-side-panel-maximized]) [data-side-panel-strip]`,
			`padding-left: max(var(--card-gap, 8px), calc(var(--static-cluster-width, 150px) - var(--sidebar-width, 0px) + var(--card-gap, 8px))) !important;`,
		} {
			if !strings.Contains(html, want) {
				t.Fatalf("HandleDesktopIndex(%s) missing unified 8px desktop rhythm rule: %q", tc.lang, want)
			}
		}
	}
}

func TestDesktopAIAssistScriptContracts(t *testing.T) {
	js := desktopAIAssistScriptRaw
	for _, want := range []string{
		// T5-014: no flash before prefs resolve + opt-in false defaults
		"if (!state.loaded)",
		"stepPlanTranslateEnabled: false",
		"focusTranslateEnabled: false",
		"chapterTitleTranslateEnabled: false",
		"nextPromptEnabled: false",
		// T2-007: live 2.37.0 completed-turn + overview selectors
		`[data-testid="agent-response"]`,
		`[data-testid="system-message-row"]`,
		`[data-testid="artifact-row"]`,
		`[data-testid="side-question-row"]`,
		// T2-008: inline placeholder serialization & rehydration
		"function queueProseBlock(",
		"function applyTranslatedProseBlock(",
		`"[[MGY_"`,
		// T2-012: instant toggle-OFF restore
		"function restoreDisabledTranslations(",
		"translatedTextNodes: new Set()",
		"translatedBlocks: new Set()",
		"thoughtPanels: new Set()",
		// T1-004: scoped high-contrast dark/light dock tokens
		"body.dark #mgy-desktop-sidebar-extras",
		"--mgy-dock-ink: #f4f4f5;",
		"--mgy-dock-hover-ink: #ffffff;",
		// OPT-07: conditional root MutationObserver
		"syncTranslationObserver",
		"translationObs.disconnect()",
		"bootMountObs.disconnect()",
		// 5-language Turkish support & Antigravity Built-in GetModelResponse quota notice
		"const IS_TR = UI_LANG === \"tr\"",
		"mgy-ai-builtin-notice",
		"GetModelResponse",
		// Expanded sidebar quota rows use aligned 4-column grid with non-truncating countdown column
		"grid-template-columns: 3.1em minmax(28px, 1fr) 2.8em minmax(5.0em, max-content);",
		"text-align: right;",
		// Sidebar quota card defaults to collapsed compact summary unless explicitly expanded ("0")
		`localStorage.getItem(QUOTA_COLLAPSE_KEY) !== "0"`,
		`catch (_) { return true; }`,
		// PC Artifact Document View manual Translate / Original toggle button & isolated chunked state machine
		`function mountArtifactViewTranslateButtons(`,
		`function toggleArtifactViewTranslate(`,
		`function restoreArtifactViewTranslation(`,
		`function isArtifactDocAlreadyTargetLang(`,
		`function collectArtifactViewUnits(`,
		`data-mgy-art-tr-btn`,
		`desktop.artifact_view`,
		`ART_INLINE_FMT_TAGS`,
		`RE_PROSE_LABEL_WORD`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("desktop_ai_assist.js missing expected contract %q", want)
		}
	}
	if strings.Contains(js, "opacity: 0.72;") {
		t.Fatal("desktop_ai_assist.js must NOT keep low-contrast opacity: 0.72 on .mgy-dock-qcd (T1-004)")
	}
}

func TestPatchDesktopSidebarSectionScroll(t *testing.T) {
	in := []byte(`var Ia=Ca.type==="section-header",Ha=Ia&&ta.index===Aa;if(Ha)Ma={position:"sticky",top:` + "`${m}px`" + `,zIndex:Ma,width:"100%"};else{Ma={position:"absolute"}}`)
	got := string(patchDesktopSidebarSectionScroll(in))
	if !strings.Contains(got, `if(!1)Ma={position:"sticky",top:`+"`${m}px`"+`,zIndex:Ma,width:"100%"};else{`) {
		t.Fatalf("expected sticky branch disabled, got: %s", got)
	}
	if strings.Contains(got, `if(Ha)Ma={position:"sticky"`) {
		t.Fatalf("sticky branch still active: %s", got)
	}
}

func TestPatchDesktopMobileHomeComposer(t *testing.T) {
	in := []byte(`F.createElement(L4,{conversationId:void 0,isLoading:!1,dropdownPlacement:"top-start",openConversationOptimistically:c,showBottomToolbar:!0,aboveContent:F.createElement(OKd,null),initialQuery:f})`)
	got := string(patchDesktopMobileHomeComposer(in))
	want := `showBottomToolbar:!0,toolbarPlacement:"top",renderToolbarLeading:__mgyV=>F.createElement(OKd,{menuSide:"top",afterProjectContent:__mgyV})`
	if !strings.Contains(got, want) {
		t.Fatalf("expected mobile home composer patched to top toolbar with afterProjectContent, got: %s", got)
	}
	if strings.Contains(got, "aboveContent:") {
		t.Fatalf("aboveContent should be replaced by toolbarPlacement+renderToolbarLeading, got: %s", got)
	}
	// Already-top desktop home call must remain untouched
	desktopIn := []byte(`showBottomToolbar:!0,toolbarPlacement:"top",renderToolbarLeading:v=>F.createElement(OKd,{menuSide:"top",afterProjectContent:v})`)
	if string(patchDesktopMobileHomeComposer(desktopIn)) != string(desktopIn) {
		t.Fatalf("desktop home composer should not be modified")
	}
}

func TestPatchDesktopBaseUIAnimationAbort(t *testing.T) {
	in := []byte(`function TF(a,b=!1){var c=FF();return DE((d,f=null)=>{function g(){Promise.all(k.getAnimations().map(m=>m.finished)).then(()=>{f?.aborted||zo.flushSync(d)}).catch(()=>{var m=k.getAnimations();!f?.aborted&&m.length>0&&m.some(n=>n.pending||n.playState!=="finished")&&g()})}c.cancel()})}`)
	got := string(patchDesktopBaseUIAnimationAbort(in))
	want := `Promise.all(k.getAnimations().map(m=>m.finished)).then(()=>{f?.aborted||zo.flushSync(d)}).catch(()=>{var m=k.getAnimations();f?.aborted||(m.length>0&&m.some(n=>n.pending||n.playState!=="finished")?g():zo.flushSync(d))})`
	if !strings.Contains(got, want) {
		t.Fatalf("expected Base UI TF animation-abort catch patched to flushSync on empty animations, got:\n%s", got)
	}

	// Execute the exact patched catch logic in Node to verify all 3 behavioral branches:
	// (1) aborted animation + empty getAnimations() + !signal.aborted => flushSync(d) IS called
	// (2) aborted animation + signal.aborted === true => flushSync(d) is NOT called
	// (3) aborted animation + replacement running animation => retries g(), then flushSync(d)
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return
	}
	script := `
const assert = require("assert");
const snippet = ` + "`" + want + "`" + `;
async function runCase(setup) {
  let flushCount = 0;
  let retries = 0;
  const zo = { flushSync(fn) { flushCount++; fn(); } };
  const d = () => {};
  const { k, f } = setup();
  function g() {
    retries++;
    eval(snippet);
  }
  g();
  await new Promise((r) => setTimeout(r, 30));
  return { flushCount, retries };
}
(async () => {
  // Case 1: OS photo picker suspends WebView -> animation rejects AbortError -> getAnimations() is empty
  const c1 = await runCase(() => {
    let calls = 0;
    const anim = { finished: Promise.reject(new Error("AbortError")), pending: false, playState: "idle" };
    return {
      k: { getAnimations: () => (++calls === 1 ? [anim] : []) },
      f: { aborted: false },
    };
  });
  assert.strictEqual(c1.flushCount, 1, "Case 1 must unmount via flushSync when animations abort with empty list");
  assert.strictEqual(c1.retries, 1);

  // Case 2: Signal aborted (sheet reopened before close finished) => MUST NOT unmount
  const c2 = await runCase(() => {
    let calls = 0;
    const anim = { finished: Promise.reject(new Error("AbortError")), pending: false, playState: "idle" };
    return {
      k: { getAnimations: () => (++calls === 1 ? [anim] : []) },
      f: { aborted: true },
    };
  });
  assert.strictEqual(c2.flushCount, 0, "Case 2 must not unmount when AbortSignal is aborted");

  // Case 3: Replacement animation still running => retries g(), then unmounts when finished
  const c3 = await runCase(() => {
    let calls = 0;
    const abortedAnim = { finished: Promise.reject(new Error("AbortError")), pending: false, playState: "idle" };
    const nextAnim = { finished: Promise.resolve(), pending: false, playState: "running" };
    return {
      k: { getAnimations: () => { calls++; return calls === 1 ? [abortedAnim] : calls <= 3 ? [nextAnim] : []; } },
      f: { aborted: false },
    };
  });
  assert.strictEqual(c3.retries, 2, "Case 3 must retry g() while replacement animation is running");
  assert.strictEqual(c3.flushCount, 1, "Case 3 must unmount once replacement animation finishes");
  process.stdout.write("OK");
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", script)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("Base UI TF animation-abort Node verification failed: err=%v out=%s", err, string(out))
	}
}

func TestPatchDesktopOverviewPanel(t *testing.T) {
	p9bIn := `var G=d!=="off"&&b!=="dropdown"&&n!=="small"&&a!==void 0,I=G&&d!=="always",K=I&&q!==!1&&t===a,J=d!==void 0&&d!=="off";g=g(d==="always"||d==="whenOpen"&&G&&q!==!1?a:void 0);var M=J?g.hasContent:f,N=J?g.hydrated:!0,O=I&&q===!0||q!==!1&&(M||K),Q=b==="dropdown"?E:n==="small"?D:O,P=Q&&d!=="always"&&a!==void 0&&t===a;`
	g6dIn := `function G6d(){var a=336,b=0;var c=` + "`${a}px`" + `;return{reservePx:a,gutterReservePx:b,container:{paddingRight:c,transition:"padding-right 500ms var(--ease-expo-out)"},scrollArea:{marginRight:` + "`calc(-1 * ${c})`" + `,transition:"margin-right 500ms var(--ease-expo-out)"}}}`
	raw := []byte(p9bIn + "\n" + g6dIn)

	got := patchDesktopOverviewPanel(raw)
	gotStr := string(got)

	wantP9b := `O=q===!0&&(I||M||K),Q=b==="dropdown"?E:n==="small"?D:O`
	if !strings.Contains(gotStr, wantP9b) {
		t.Fatalf("expected overview panel no-auto-open patch %q, got:\n%s", wantP9b, gotStr)
	}
	if strings.Contains(gotStr, `O=I&&q===!0||q!==!1&&(M||K)`) {
		t.Fatalf("old auto-open expression still present:\n%s", gotStr)
	}

	wantG6d := `container:{paddingRight:c,"--overview-panel-reserve":c,transition:"padding-right 500ms var(--ease-expo-out)"}`
	if !strings.Contains(gotStr, wantG6d) {
		t.Fatalf("expected overview reserve CSS variable patch %q, got:\n%s", wantG6d, gotStr)
	}

	// Patch must be strictly idempotent
	if again := string(patchDesktopOverviewPanel(got)); again != gotStr {
		t.Fatalf("patchDesktopOverviewPanel is not idempotent:\nfirst:  %s\nsecond: %s", gotStr, again)
	}

	// Execute patched logic in Node to verify all visibility, toggle, and reserve branches
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return
	}
	patchedP9b := string(patchDesktopOverviewPanel([]byte(p9bIn)))
	patchedG6d := string(patchDesktopOverviewPanel([]byte(g6dIn)))
	script := `
const assert = require("assert");
const p9bBody = ` + strconv.Quote(patchedP9b) + `;
const g6dBody = ` + strconv.Quote(patchedG6d) + `;
function evalP9b({ a = "c1", b = "inline", d = "whenOpen", f = true, n = "medium", q = undefined, t = undefined, D = false, E = false, hasContent = true }) {
  let g = () => ({ hasContent, hydrated: true });
  eval(p9bBody);
  let setOpen = null;
  const r = (val) => { setOpen = val; };
  const v = () => {};
  const toggle = () => {
    if (b === "dropdown" || n === "small") return;
    if (O) { v(void 0); (M || q === !0) && r(!1); }
    else { (M || I) && r(!0); }
  };
  return { O, Q, I, M, toggle, getSetOpen: () => setOpen };
}

// 1. Default untouched conversation (q === undefined) with content on medium/large MUST stay closed
assert.strictEqual(evalP9b({ n: "medium", q: undefined, hasContent: true }).Q, false, "medium must not auto-open");
assert.strictEqual(evalP9b({ n: "large", q: undefined, hasContent: true }).Q, false, "large must not auto-open");
assert.strictEqual(evalP9b({ n: "medium", d: "always", q: undefined, hasContent: true }).Q, false, "outputs mode must not auto-open");

// 2. Explicit user toggle from closed (q === undefined) calls r(true), then renders open
const closed = evalP9b({ n: "medium", q: undefined, hasContent: true });
closed.toggle();
assert.strictEqual(closed.getSetOpen(), true, "clicking toggle when closed must dispatch open=true");
assert.strictEqual(evalP9b({ n: "medium", q: true, hasContent: true }).Q, true, "explicit q=true must open");
assert.strictEqual(evalP9b({ n: "medium", q: true, hasContent: false }).Q, true, "explicit q=true must open in SE mode even before content");

// 3. Explicit user toggle from open (q === true) calls r(false), then renders closed
const opened = evalP9b({ n: "medium", q: true, hasContent: true });
opened.toggle();
assert.strictEqual(opened.getSetOpen(), false, "clicking toggle when open must dispatch open=false");
assert.strictEqual(evalP9b({ n: "medium", q: false, hasContent: true }).Q, false, "explicit q=false must stay closed");

// 4. Small breakpoint overlay & dropdown remain controlled by D / E
assert.strictEqual(evalP9b({ n: "small", q: true, D: false }).Q, false, "small closed overlay");
assert.strictEqual(evalP9b({ n: "small", q: undefined, D: true }).Q, true, "small explicit open overlay");
assert.strictEqual(evalP9b({ b: "dropdown", q: true, E: false }).Q, false, "dropdown closed");
assert.strictEqual(evalP9b({ b: "dropdown", q: undefined, E: true }).Q, true, "dropdown open");

// 5. G6d exposes --overview-panel-reserve matching paddingRight
const g6dRes = eval("(function(){" + g6dBody + ";return G6d();})()");
assert.strictEqual(g6dRes.container.paddingRight, "336px");
assert.strictEqual(g6dRes.container["--overview-panel-reserve"], "336px");
process.stdout.write("OK");
`
	cmd := exec.Command(nodeBin, "-e", script)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("Overview panel Node verification failed: err=%v out=%s", err, string(out))
	}
}

func TestPatchDesktopMediaPlaybackDefaults(t *testing.T) {
	fileViewer := `var kGd=({videoUrl:a,panelScope:b})=>{var c=pGd(b),d=useRef(null),f=useRef(c);useEffect(()=>{var g=f.current;f.current=c;g!==c&&(g=d.current)&&(c?g.play()?.catch(()=>{}):g.pause())},[c]);return F.createElement("video",{ref:d,src:a,controls:!0,autoPlay:c,muted:!0,loop:!0,playsInline:!0,className:"max-w-full"})};`
	artifactViewer := `useEffect(()=>{var q=p.current;p.current=c;q!==c&&(q=g.current)&&(c?q.play()?.catch(()=>{}):q.pause())},[c]);F.createElement("video",{ref:g,src:m,controls:!0,autoPlay:c,muted:!0,loop:!0,playsInline:!0,className:"w-full"})`
	mediaModal := `(0,F.useEffect)(()=>{var wa=g.current;if(wa)return wa.play().catch(ma=>{ma instanceof DOMException&&ma.name==="NotAllowedError"&&(wa.muted=!0,wa.play().catch(WG))}),()=>{X(!0);wa.pause()}},[a,X]);`
	inlineCard := "F.createElement(\"video\",{src:m,controls:!f,\nmuted:!0,playsInline:!0,preload:\"metadata\"})"
	nuxLoop := `F.createElement("video",{src:a.videoUrl,autoPlay:!0,loop:!0,muted:!0,playsInline:!0,className:"h-auto"})`
	streamVideo := `F.createElement("video",{ref:a.setVideoElement,autoPlay:!0,playsInline:!0,muted:!0,"data-testid":"remote-stream-video"})`
	raw := []byte(strings.Join([]string{fileViewer, artifactViewer, mediaModal, inlineCard, nuxLoop, streamVideo}, "\n"))

	got := patchDesktopMediaPlaybackDefaults(raw)
	gotStr := string(got)

	if !strings.Contains(gotStr, `F.createElement("video",{ref:d,src:a,controls:!0,preload:"metadata",loop:!1,playsInline:!0,className:"max-w-full"})`) {
		t.Fatalf("expected file viewer video paused, unmuted & single-play by default, got:\n%s", gotStr)
	}
	if !strings.Contains(gotStr, `F.createElement("video",{ref:g,src:m,controls:!0,preload:"metadata",loop:!1,playsInline:!0,className:"w-full"})`) {
		t.Fatalf("expected artifact viewer video paused, unmuted & single-play by default, got:\n%s", gotStr)
	}
	if !strings.Contains(gotStr, `&&(g=d.current)&&(!c&&g.pause())`) || !strings.Contains(gotStr, `&&(q=g.current)&&(!c&&q.pause())`) {
		t.Fatalf("expected visibility effect to pause on hide without auto-playing on show, got:\n%s", gotStr)
	}
	if !strings.Contains(gotStr, `if(wa)return ()=>{X(!0);wa.pause()}`) || strings.Contains(gotStr, `NotAllowedError`) {
		t.Fatalf("expected media modal mount effect to stop auto-playing and retain cleanup pause, got:\n%s", gotStr)
	}
	if !strings.Contains(gotStr, `F.createElement("video",{src:m,controls:!f,muted:!!f,playsInline:!0,preload:"metadata"})`) {
		t.Fatalf("expected inline chat video muted only when thumbnail (muted:!!f), got:\n%s", gotStr)
	}
	// Non-interactive background/stream videos MUST remain untouched
	if !strings.Contains(gotStr, nuxLoop) || !strings.Contains(gotStr, streamVideo) {
		t.Fatalf("background/stream videos must remain untouched, got:\n%s", gotStr)
	}
	// Strict idempotency
	if again := string(patchDesktopMediaPlaybackDefaults(got)); again != gotStr {
		t.Fatalf("patchDesktopMediaPlaybackDefaults is not idempotent:\nfirst:  %s\nsecond: %s", gotStr, again)
	}

	// Verify animated image binary detector & desktop_power_tools.js syntax in Node
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		return
	}
	if out, err := exec.Command(nodeBin, "--check", "desktop_power_tools.js").CombinedOutput(); err != nil {
		t.Fatalf("desktop_power_tools.js syntax check failed: %v\n%s", err, string(out))
	}
	// Extract isAnimatedImageBytes from desktopPowerToolsScriptRaw and test real binary headers
	startIdx := strings.Index(desktopPowerToolsScriptRaw, "function isAnimatedImageBytes(")
	endIdx := strings.Index(desktopPowerToolsScriptRaw, "function isSameOriginOrLocalImageUrl(")
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatal("failed to locate isAnimatedImageBytes in desktop_power_tools.js")
	}
	fnSrc := desktopPowerToolsScriptRaw[startIdx:endIdx]
	script := fnSrc + `
const assert = require("assert");
const bytes = (arr) => new Uint8Array(arr);

// 1. Static WebP (VP8 chunk) -> false
assert.strictEqual(isAnimatedImageBytes(bytes([0x52,0x49,0x46,0x46, 0x10,0,0,0, 0x57,0x45,0x42,0x50, 0x56,0x50,0x38,0x20, 4,0,0,0, 0,0,0,0]), false), false);
// 2. Static WebP (VP8X without animation bit) -> false
assert.strictEqual(isAnimatedImageBytes(bytes([0x52,0x49,0x46,0x46, 0x16,0,0,0, 0x57,0x45,0x42,0x50, 0x56,0x50,0x38,0x58, 10,0,0,0, 0x10,0,0,0,0,0,0,0,0,0]), false), false);
// 3. Animated WebP (VP8X with bit 1 = 0x02) -> true
assert.strictEqual(isAnimatedImageBytes(bytes([0x52,0x49,0x46,0x46, 0x16,0,0,0, 0x57,0x45,0x42,0x50, 0x56,0x50,0x38,0x58, 10,0,0,0, 0x12,0,0,0,0,0,0,0,0,0]), false), true);
// 4. Static 1-frame GIF89a -> false
const gif1 = bytes([
  0x47,0x49,0x46,0x38,0x39,0x61, 1,0,1,0, 0x00,0,0,
  0x2C, 0,0,0,0,1,0,1,0, 0x00, 2, 1,0x44, 0,
  0x3B
]);
assert.strictEqual(isAnimatedImageBytes(gif1, false), false);
// 5. Animated 2-frame GIF89a -> true
const gif2 = bytes([
  0x47,0x49,0x46,0x38,0x39,0x61, 1,0,1,0, 0x00,0,0,
  0x2C, 0,0,0,0,1,0,1,0, 0x00, 2, 1,0x44, 0,
  0x2C, 0,0,0,0,1,0,1,0, 0x00, 2, 1,0x44, 0,
  0x3B
]);
assert.strictEqual(isAnimatedImageBytes(gif2, false), true);
// 6. Truncated GIF with NETSCAPE2.0 loop extension -> true when truncated
const gifLoopTrunc = bytes([
  0x47,0x49,0x46,0x38,0x39,0x61, 1,0,1,0, 0x00,0,0,
  0x21,0xFF, 11, 0x4E,0x45,0x54,0x53,0x43,0x41,0x50,0x45,0x32,0x2E,0x30, 3,1,0,0, 0,
  0x2C, 0,0,0,0,1,0,1,0, 0x00, 2, 2,0x44,0x45
]);
assert.strictEqual(isAnimatedImageBytes(gifLoopTrunc, true), true);
// 7. Static PNG (IHDR + IDAT) -> false
const pngStatic = bytes([
  0x89,0x50,0x4E,0x47,0x0D,0x0A,0x1A,0x0A,
  0,0,0,0, 0x49,0x48,0x44,0x52, 0,0,0,0,
  0,0,0,0, 0x49,0x44,0x41,0x54, 0,0,0,0
]);
assert.strictEqual(isAnimatedImageBytes(pngStatic, false), false);
// 8. Animated APNG (IHDR + acTL numFrames=3 + IDAT) -> true
const pngAnim = bytes([
  0x89,0x50,0x4E,0x47,0x0D,0x0A,0x1A,0x0A,
  0,0,0,0, 0x49,0x48,0x44,0x52, 0,0,0,0,
  0,0,0,8, 0x61,0x63,0x54,0x4C, 0,0,0,3, 0,0,0,0, 0,0,0,0,
  0,0,0,0, 0x49,0x44,0x41,0x54, 0,0,0,0
]);
assert.strictEqual(isAnimatedImageBytes(pngAnim, false), true);
// 9. Animated WebP with ANIM chunk directly (no VP8X) -> true
assert.strictEqual(isAnimatedImageBytes(bytes([0x52,0x49,0x46,0x46, 0x10,0,0,0, 0x57,0x45,0x42,0x50, 0x41,0x4E,0x49,0x4D, 6,0,0,0, 0,0,0,0,0,0]), false), true);
// 10. APNG with acTL numFrames=1 -> false
const pngSingleFrameActl = bytes([
  0x89,0x50,0x4E,0x47,0x0D,0x0A,0x1A,0x0A,
  0,0,0,0, 0x49,0x48,0x44,0x52, 0,0,0,0,
  0,0,0,8, 0x61,0x63,0x54,0x4C, 0,0,0,1, 0,0,0,0, 0,0,0,0,
  0,0,0,0, 0x49,0x44,0x41,0x54, 0,0,0,0
]);
assert.strictEqual(isAnimatedImageBytes(pngSingleFrameActl, false), false);
// 11. Complete 1-frame GIF with NETSCAPE2.0 (truncated=false) -> false
assert.strictEqual(isAnimatedImageBytes(gifLoopTrunc, false), false);
// 12. JPEG bytes -> false
assert.strictEqual(isAnimatedImageBytes(bytes([0xFF,0xD8,0xFF,0xE0,0,0x10,0x4A,0x46,0x49,0x46,0,1,1,0]), false), false);

// 13. GIF single-play rewrite: strips NETSCAPE2.0 loop block and computes duration (4cs=40ms + 0cs->100ms = 140ms)
const gifLoop2 = bytes([
  0x47,0x49,0x46,0x38,0x39,0x61, 1,0,1,0, 0x00,0,0,
  0x21,0xFF, 11, 0x4E,0x45,0x54,0x53,0x43,0x41,0x50,0x45,0x32,0x2E,0x30, 3,1,0,0, 0,
  0x21,0xF9, 4, 0x00, 4,0, 0, 0,
  0x2C, 0,0,0,0,1,0,1,0, 0x00, 2, 1,0x44, 0,
  0x21,0xF9, 4, 0x00, 0,0, 0, 0,
  0x2C, 0,0,0,0,1,0,1,0, 0x00, 2, 1,0x44, 0,
  0x3B
]);
const gifOut = rewriteAnimatedImageBytesSinglePlay(gifLoop2);
assert.ok(gifOut && gifOut.mime === "image/gif" && gifOut.frames === 2);
assert.strictEqual(gifOut.durationMs, 140);
assert.strictEqual(Buffer.from(gifOut.bytes).includes(Buffer.from("NETSCAPE2.0")), false);
assert.strictEqual(isAnimatedImageBytes(gifOut.bytes, false), true);

// 14. WebP single-play rewrite: patches ANIM loop_count=1 and sums ANMF durations (250ms + 5ms->100ms = 350ms)
const webpAnim = bytes([
  0x52,0x49,0x46,0x46, 56,0,0,0, 0x57,0x45,0x42,0x50,
  0x41,0x4E,0x49,0x4D, 6,0,0,0, 0,0,0,0, 0,0,
  0x41,0x4E,0x4D,0x46, 16,0,0,0, 0,0,0, 0,0,0, 0,0,0, 0,0,0, 250,0,0, 0,
  0x41,0x4E,0x4D,0x46, 16,0,0,0, 0,0,0, 0,0,0, 0,0,0, 0,0,0, 5,0,0, 0
]);
const webpOut = rewriteAnimatedImageBytesSinglePlay(webpAnim);
assert.ok(webpOut && webpOut.mime === "image/webp" && webpOut.frames === 2);
assert.strictEqual(webpOut.durationMs, 350);
assert.strictEqual(webpOut.bytes[24], 1);
assert.strictEqual(webpOut.bytes[25], 0);

// 15. APNG single-play rewrite: patches acTL num_plays=1, recomputes valid CRC32, sums fcTL durations (500 + 250 = 750ms)
const apngBuf = bytes([
  0x89,0x50,0x4E,0x47,0x0D,0x0A,0x1A,0x0A,
  0,0,0,8, 0x61,0x63,0x54,0x4C, 0,0,0,2, 0,0,0,0, 0,0,0,0,
  0,0,0,26, 0x66,0x63,0x54,0x4C,
    0,0,0,0, 0,0,0,1, 0,0,0,1, 0,0,0,0, 0,0,0,0, 0,1, 0,2, 0,0, 0,0,0,0,
  0,0,0,26, 0x66,0x63,0x54,0x4C,
    0,0,0,1, 0,0,0,1, 0,0,0,1, 0,0,0,0, 0,0,0,0, 0,1, 0,4, 0,0, 0,0,0,0,
  0,0,0,0, 0x49,0x45,0x4E,0x44, 0,0,0,0
]);
const apngOut = rewriteAnimatedImageBytesSinglePlay(apngBuf);
assert.ok(apngOut && apngOut.mime === "image/png" && apngOut.frames === 2);
assert.strictEqual(apngOut.durationMs, 750);
assert.strictEqual(apngOut.bytes[23], 1);
const expectedCrc = mgyCrc32(apngOut.bytes, 12, 12);
const gotCrc = ((apngOut.bytes[24] << 24) | (apngOut.bytes[25] << 16) | (apngOut.bytes[26] << 8) | apngOut.bytes[27]) >>> 0;
assert.strictEqual(gotCrc, expectedCrc);

// 16. SVG static vs SMIL vs CSS single-play rewriting
assert.strictEqual(analyzeAndRewriteAnimatedSvg('<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>').animated, false);
assert.strictEqual(analyzeAndRewriteAnimatedSvg('<svg><!-- <animate dur="1s" repeatCount="indefinite"/> --><style>.a{animation:none;}</style><rect/></svg>').animated, false);

const smilRes = analyzeAndRewriteAnimatedSvg('<svg><circle r="5"><animate attributeName="r" dur="2s" repeatCount="indefinite"/><animateTransform begin="0.5s" dur="1.5s" repeatCount="3" fill="remove"/></circle></svg>');
assert.strictEqual(smilRes.animated, true);
assert.strictEqual(smilRes.durationMs, 2000);
assert.ok(!smilRes.svg.includes('repeatCount="indefinite"') && !smilRes.svg.includes('repeatCount="3"'));
assert.ok(smilRes.svg.includes('repeatCount="1"'));
assert.ok(smilRes.svg.includes('fill="freeze"'));

const cssRes = analyzeAndRewriteAnimatedSvg('<svg><style>@keyframes spin{to{transform:rotate(360deg)}} .d{animation: spin 1.2s cubic-bezier(0.16, 1, 0.3, 1) infinite;}</style><rect class="d"/></svg>');
assert.strictEqual(cssRes.animated, true);
assert.strictEqual(cssRes.durationMs, 1200);
assert.ok(cssRes.svg.includes("cubic-bezier(0.16, 1, 0.3, 1)"));
assert.ok(cssRes.svg.includes("1 forwards"));
assert.ok(!cssRes.svg.includes("infinite"));

const cssLongRes = analyzeAndRewriteAnimatedSvg('<svg><style>.p{animation-name:pulse;animation-duration:800ms;animation-delay:200ms;animation-iteration-count:infinite;}</style></svg>');
assert.strictEqual(cssLongRes.animated, true);
assert.strictEqual(cssLongRes.durationMs, 1000);
assert.ok(cssLongRes.svg.includes("animation-iteration-count:1") || cssLongRes.svg.includes("animation-iteration-count: 1"));
assert.ok(cssLongRes.svg.includes("animation-fill-mode: forwards"));

process.stdout.write("OK");
`
	if out, err := exec.Command(nodeBin, "-e", script).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("isAnimatedImageBytes/single-play Node verification failed: err=%v out=%s", err, string(out))
	}

	// Verify interactive <video controls> / <audio> loop suppression guard in Node
	guardStart := strings.Index(desktopPowerToolsScriptRaw, "const singlePlayMediaBound = new WeakSet();")
	guardEnd := strings.Index(desktopPowerToolsScriptRaw, "function syncInteractiveMediaSinglePlay()")
	if guardStart < 0 || guardEnd <= guardStart {
		t.Fatal("failed to locate enforceSinglePlayOnMediaEl in desktop_power_tools.js")
	}
	guardScript := desktopPowerToolsScriptRaw[guardStart:guardEnd] + `
const assert = require("assert");
function makeEl(tag, opts) {
  const attrs = new Set(opts.attrs || []);
  const listeners = {};
  return {
    tagName: tag,
    isConnected: true,
    controls: !!opts.controls,
    loop: !!opts.loop,
    autoplay: !!opts.autoplay,
    closest: () => null,
    hasAttribute: (k) => attrs.has(k),
    removeAttribute: (k) => attrs.delete(k),
    addEventListener: (k, fn) => { (listeners[k] ||= []).push(fn); },
    _attrs: attrs,
    _emit: (k) => (listeners[k] || []).forEach((fn) => fn())
  };
}
const vInteractive = makeEl("VIDEO", { controls: true, loop: true, attrs: ["controls", "loop"] });
enforceSinglePlayOnMediaEl(vInteractive);
assert.strictEqual(vInteractive.loop, false);
assert.strictEqual(vInteractive._attrs.has("loop"), false);
vInteractive.loop = true;
vInteractive._emit("play");
assert.strictEqual(vInteractive.loop, false);

const aInteractive = makeEl("AUDIO", { controls: true, loop: true, autoplay: true, attrs: ["controls", "loop", "autoplay"] });
enforceSinglePlayOnMediaEl(aInteractive);
assert.strictEqual(aInteractive.loop, false);
assert.strictEqual(aInteractive.autoplay, false);
assert.strictEqual(aInteractive._attrs.has("autoplay"), false);

const vBackground = makeEl("VIDEO", { controls: false, loop: true, attrs: ["loop"] });
enforceSinglePlayOnMediaEl(vBackground);
assert.strictEqual(vBackground.loop, true);
assert.strictEqual(vBackground._attrs.has("loop"), true);
process.stdout.write("OK");
`
	if out, err := exec.Command(nodeBin, "-e", guardScript).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("enforceSinglePlayOnMediaEl Node verification failed: err=%v out=%s", err, string(out))
	}
}

func TestDesktopI18nCatalogStaticPathAndProxy(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/i18n/en.json", true},
		{"/i18n/zh-CN.json", true},
		{"/i18n/zh-TW.json", true},
		{"/i18n/ja.json", true},
		{"/i18n/tr.json", true},
		{"/i18n/en-XA.json", true},
		{"/i18n/", false},
		{"/i18n/.json", false},
		{"/i18n/en.js", false},
		{"/i18n/zh_CN.json", false},
		{"/i18n/sub/en.json", false},
		{"/i18n/../main.js", false},
	} {
		if got := IsDesktopStaticPath(tc.path); got != tc.want {
			t.Errorf("IsDesktopStaticPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/i18n/zh-CN.json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"707767197206337651":{"message":"新建对话"},"2096247590136943930":{"message":"设置"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	p := &Proxy{}
	p.mediumClient = upstream.Client()
	p.mu.Lock()
	p.activePort = upstream.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "tok-i18n"
	p.mu.Unlock()

	req := httptest.NewRequest(http.MethodGet, "/i18n/zh-CN.json?v=2247c7df-test", nil)
	rec := httptest.NewRecorder()
	p.HandleDesktopStatic(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleDesktopStatic(/i18n/zh-CN.json) status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(strings.ToLower(rec.Header().Get("Content-Type")), "application/json") {
		t.Fatalf("HandleDesktopStatic(/i18n/zh-CN.json) Content-Type = %q, want application/json", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), `"新建对话"`) {
		t.Fatalf("HandleDesktopStatic(/i18n/zh-CN.json) unexpected body: %s", rec.Body.String())
	}

	// Invalid /i18n/ paths must never reach upstream and must return 404.
	badReq := httptest.NewRequest(http.MethodGet, "/i18n/not-json.txt", nil)
	badRec := httptest.NewRecorder()
	p.HandleDesktopStatic(badRec, badReq)
	if badRec.Code != http.StatusNotFound {
		t.Fatalf("HandleDesktopStatic(/i18n/not-json.txt) status = %d, want 404", badRec.Code)
	}
}

func TestHandleDesktopIndex_VersionedAssetsLocaleAndOfficialLabels(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head>` +
			`<script>window.__APP_CONFIG__ = {"productName":"antigravity","csrfToken":"old","appVersion":"2.41.1","releaseChannel":"stable","devMode":false};</script>` +
			`<link rel="stylesheet" href="/jetbox.css?v=4374f81b" />` +
			`<link rel="stylesheet" href="/compiled_tailwind.css?v=ad35c2ed" />` +
			`</head><body><div id="root"></div>` +
			`<script defer src="/prism_bundle.js?v=87de4f69"></script>` +
			`<script src="/main.js?v=2247c7df"></script>` +
			`</body></html>`))
	}))
	defer upstream.Close()

	p := &Proxy{}
	p.shortClient = upstream.Client()
	p.mu.Lock()
	p.activePort = upstream.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "tok-241"
	p.mu.Unlock()

	for _, tc := range []struct {
		lang       string
		wantLocale string
	}{
		{i18n.LangZh, "zh-CN"},
		{i18n.LangZhHant, "zh-TW"},
		{i18n.LangJa, "ja"},
		{i18n.LangTr, "tr"},
		{i18n.LangEn, "en"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?lang="+tc.lang, nil)
		rec := httptest.NewRecorder()
		p.HandleDesktopIndex(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HandleDesktopIndex(%s) status=%d", tc.lang, rec.Code)
		}
		html := rec.Body.String()
		wantLocaleJSON := fmt.Sprintf(`"locale":%q`, tc.wantLocale)
		if !strings.Contains(html, wantLocaleJSON) {
			t.Fatalf("HandleDesktopIndex(%s) missing %s in __APP_CONFIG__", tc.lang, wantLocaleJSON)
		}
		wantMainSrc := fmt.Sprintf(`src="/main.js?v=2247c7df-%s&lang=%s"`, desktopAssetVersion, tc.lang)
		if !strings.Contains(html, wantMainSrc) {
			t.Fatalf("HandleDesktopIndex(%s) expected rewritten versioned main.js %q", tc.lang, wantMainSrc)
		}
		for _, wantAsset := range []string{
			fmt.Sprintf(`src="/prism_bundle.js?v=87de4f69-%s"`, desktopAssetVersion),
			fmt.Sprintf(`href="/jetbox.css?v=4374f81b-%s"`, desktopAssetVersion),
			fmt.Sprintf(`href="/compiled_tailwind.css?v=ad35c2ed-%s"`, desktopAssetVersion),
		} {
			if !strings.Contains(html, wantAsset) {
				t.Fatalf("HandleDesktopIndex(%s) expected rewritten versioned asset %q", tc.lang, wantAsset)
			}
		}
	}

	// Verify official Antigravity 2.41.1 localized labels match sidebar & lang-switcher regexes.
	langJS := desktopLangSwitcherJS(i18n.LangZh, i18n.LangZh)
	if !strings.Contains(langJS, `设置|`) && !strings.Contains(langJS, `|设置`) {
		t.Fatalf("desktopLangSwitcherJS settingsRe must match official zh-CN Settings label '设置'")
	}
	tasksJS := desktopTasksTabJS(i18n.LangZh)
	for _, wantTok := range []string{"新建对话", "发起新对话", "插件", "对话", "设置", "搜索对话", "显示\\/隐藏边栏", "Otomasyonlar", "Projeler"} {
		if !strings.Contains(tasksJS, wantTok) {
			t.Fatalf("desktopTasksTabJS missing official 2.41.1 label token %q", wantTok)
		}
	}
}
