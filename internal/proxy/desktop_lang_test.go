package proxy

import (
	"bytes"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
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
			`[data-testid="overview-panel-host"]`,
			`--overview-panel-reserve: 0px !important;`,
			`[data-testid="autoscroll-viewport"]`,
			`padding-top: 8px !important;`,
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
		// Expanded sidebar quota rows use fixed 4-column grid so bars/pct/countdown align vertically
		"grid-template-columns: 3.3em minmax(48px, 1fr) 2.8em 4.1em;",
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
