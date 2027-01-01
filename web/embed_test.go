package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode"
)

func get(t *testing.T, h http.Handler, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlerETagAndGzip(t *testing.T) {
	h := Handler()

	plain := get(t, h, "/js/custom-select.js", nil)
	if plain.Code != 200 || plain.Header().Get("ETag") == "" || plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("plain: code=%d etag=%q enc=%q", plain.Code, plain.Header().Get("ETag"), plain.Header().Get("Content-Encoding"))
	}

	gz := get(t, h, "/js/custom-select.js", map[string]string{"Accept-Encoding": "gzip"})
	if gz.Header().Get("Content-Encoding") != "gzip" || gz.Header().Get("Content-Length") == "" {
		t.Fatalf("gzip headers: %v", gz.Header())
	}
	zr, err := gzip.NewReader(gz.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(zr)
	if string(got) != plain.Body.String() {
		t.Fatal("gunzipped body differs from identity body")
	}
	if gz.Header().Get("ETag") == plain.Header().Get("ETag") {
		t.Fatal("gzip and identity representations must have distinct ETags")
	}

	// Conditional request -> 304 with no body.
	cond := get(t, h, "/js/custom-select.js", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": gz.Header().Get("ETag")})
	if cond.Code != http.StatusNotModified || cond.Body.Len() != 0 {
		t.Fatalf("conditional: code=%d bodyLen=%d", cond.Code, cond.Body.Len())
	}

	// Range bypasses gzip.
	rng := get(t, h, "/js/custom-select.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	if rng.Code != http.StatusPartialContent || rng.Header().Get("Content-Encoding") != "" {
		t.Fatalf("range: code=%d enc=%q", rng.Code, rng.Header().Get("Content-Encoding"))
	}
}

func TestHandlerManifestsAnd404(t *testing.T) {
	h := Handler()
	if rec := get(t, h, "/some/unknown/route", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown route must 404: %d", rec.Code)
	}
	if rec := get(t, h, "/missing.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: %d", rec.Code)
	}
	if rec := get(t, h, "/sw.js", nil); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache, must-revalidate" {
		t.Fatalf("sw.js code=%d cache-control=%q", rec.Code, rec.Header().Get("Cache-Control"))
	} else {
		swBody := rec.Body.String()
		if !containsAll(swBody, `ange-gravity-v71`, `application/json`, `Response.redirect(resp.url, 302)`) {
			t.Fatalf("sw.js must bump cache version to v70, normalize redirected navigation responses, and guard JSON assets against poisoned HTML caching")
		}
		if strings.Contains(swBody, "/js/e2ee.js") || strings.Contains(swBody, "fetchViaRelayE2EE") {
			t.Fatalf("sw.js must not reference retired E2EE relay script or bridge")
		}
	}
	for _, p := range []string{
		"/manifest.json",
		"/manifest-zh-hant.json",
		"/manifest-en.json",
		"/manifest-ja.json",
		"/manifest-tr.json",
		"/manifest-desktop.json",
		"/manifest-desktop-zh-hant.json",
		"/manifest-desktop-en.json",
		"/manifest-desktop-ja.json",
		"/manifest-desktop-tr.json",
		"/js/toast.js",
		"/js/ui-prefs.js",
		"/js/tooltip.js",
		"/js/custom-select.js",
		"/js/lightbox.js",
		"/js/next-prompt-bar.js",
		"/js/attachment-reorder.js",
		"/favicon.ico",
		"/icons/icon-192.png",
		"/auth.html",
		"/auth.css",
		"/auth.js",
		"/admin.html",
		"/admin.css",
		"/admin.js",
		"/chatgpt.html",
		"/_chatgpt/assets/app.css",
		"/_chatgpt/assets/app.js",
	} {
		rec := get(t, h, p, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", p, rec.Code)
		}
		if len(p) > 9 && p[:9] == "/manifest" {
			body := rec.Body.String()
			if !containsAll(body, `"name": "AnGe-Gravity"`, `"short_name": "AnGe-Gravity"`, `"start_url": "/"`) {
				t.Fatalf("manifest %s missing unified AnGe-Gravity fields: %s", p, body)
			}
		}
	}
}

func TestStitchV2AdminAndChatGPTWorkbenchContracts(t *testing.T) {
	h := Handler()

	// 1. /admin console DOM hooks (v2.0.0 multi-user RBAC & OIDC), password/secret eye+copy controls, and zero noise pills
	adminHTML := get(t, h, "/admin.html", nil).Body.String()
	if !containsAll(
		adminHTML,
		`网关管理`,
		`id="admin-nav-wrap"`,
		`data-gw-tab="engines"`,
		`data-gw-tab="users"`,
		`data-gw-tab="oidc"`,
		`data-gw-tab="network"`,
		`data-gw-tab="appearance"`,
		`data-gw-tab="system"`,
		`data-gw-tab="security"`,
		`data-gw-tab="about"`,
		`接入平台`,
		`用户与权限`,
		`OIDC 登录`,
		`网络地址`,
		`外观与任务`,
		`提醒与文件限制`,
		`我的信息`,
		`id="profile-form"`,
		`id="me-profile-display-name"`,
		`id="me-profile-email"`,
		`id="me-oidc-goto-config-btn"`,
		`id="sidebar-acct-footer"`,
		`id="sidebar-acct-btn"`,
		`id="sidebar-logout-btn"`,
		`id="card-appearance"`,
		`id="card-users"`,
		`id="card-oidc"`,
		`id="user-drawer-backdrop"`,
		`id="create-user-modal"`,
		`/admin.css?v=17`,
		`/admin.js?v=17`,
		`id="sys-upload-limit-select"`,
		`/js/ui-prefs.js?v=6`,
		`/js/custom-select.js?v=10`,
		`<meta name="theme-color" content="#fafafa" media="(prefers-color-scheme: light)" />`,
		`<meta name="theme-color" content="#131c2e" media="(prefers-color-scheme: dark)" />`,
		`默认打开平台`,
		`id="toggle-engine-antigravity"`,
		`id="toggle-engine-chatgpt"`,
		`id="chatgpt-takeover-btn"`,
		`id="takeover-confirm-modal"`,
		`id="change-password-form"`,
		`data-toggle-pwd="cur-pwd"`,
		`data-copy-pwd="cur-pwd"`,
		`data-toggle-pwd="new-pwd"`,
		`data-copy-pwd="new-pwd"`,
		`data-toggle-pwd="new-pwd-confirm"`,
		`data-copy-pwd="new-pwd-confirm"`,
		`id="oidc-reveal-secret-btn"`,
		`id="oidc-copy-secret-btn"`,
	) {
		t.Fatal("admin.html missing required unified sidebar gateway settings, v2 RBAC/OIDC, or password/secret eye+copy hooks")
	}
	for _, bannedNoise := range []string{"GATEWAY /", "HOT-RELOAD", "SESSION REVOCATION", "/js/e2ee.js", `data-gw-tab="pairing"`, `data-gw-tab="devices"`} {
		if strings.Contains(adminHTML, bannedNoise) {
			t.Fatalf("admin.html still contains legacy noise or retired v1 hook %q", bannedNoise)
		}
	}

	// 1b. /auth unified login/setup/pending page contracts
	authHTML := get(t, h, "/auth.html", nil).Body.String()
	if !containsAll(
		authHTML,
		`id="setup-form"`,
		`id="login-form"`,
		`id="view-pending"`,
		`id="oidc-login-btn"`,
		`data-toggle-pwd="setup-password"`,
		`data-copy-pwd="setup-password"`,
		`data-toggle-pwd="setup-confirm"`,
		`data-copy-pwd="setup-confirm"`,
		`data-toggle-pwd="login-password"`,
		`data-copy-pwd="login-password"`,
		`/js/toast.js`,
	) {
		t.Fatal("auth.html missing unified setup/login/pending or password eye+copy hooks")
	}

	adminJS := get(t, h, "/admin.js", nil).Body.String()
	if !containsAll(
		adminJS,
		`/api/v1/admin/engines/preflight`,
		`/api/v1/admin/engines/chatgpt/takeover`,
		`/api/v1/admin/users`,
		`/api/v1/admin/oidc/reveal-secret`,
		`至少需保留一个启用中的平台`,
		`antigravityEnabled`,
		`chatgptEnabled`,
		`defaultEngine`,
	) {
		t.Fatal("admin.js missing preflight gate, takeover, RBAC users, OIDC reveal-secret, or engine config persistence hooks")
	}

	// 2. /chatgpt self-hosted workbench contracts (Phase 2 Antigravity 1:1 parity & zero native controls)
	reqPage := httptest.NewRequest(http.MethodGet, "/chatgpt", nil)
	recPage := httptest.NewRecorder()
	ServeChatGPTPage(recPage, reqPage)
	if recPage.Code != http.StatusOK {
		t.Fatalf("ServeChatGPTPage status=%d", recPage.Code)
	}
	chatgptHTML := recPage.Body.String()
	lowerChatgptHTML := strings.ToLower(chatgptHTML)
	if strings.Contains(lowerChatgptHTML, "<select") {
		t.Fatal("chatgpt.html must contain zero native <select> elements")
	}
	if strings.Contains(lowerChatgptHTML, "title=") {
		t.Fatal("chatgpt.html must contain zero native title= attributes")
	}
	if strings.Contains(chatgptHTML, "/js/e2ee.js") {
		t.Fatal("chatgpt.html must not load retired /js/e2ee.js")
	}

	scriptOrder := []string{
		`<script src="/js/toast.js`,
		`<script src="/js/ui-prefs.js`,
		`<script src="/js/tooltip.js`,
		`<script src="/js/custom-select.js`,
		`<script src="/js/lightbox.js`,
		`<script src="/js/next-prompt-bar.js`,
		`<script src="/js/attachment-reorder.js`,
		`/_chatgpt/assets/app.js`,
	}
	prevScriptIdx := -1
	for _, marker := range scriptOrder {
		idx := strings.Index(chatgptHTML, marker)
		if idx < 0 || idx <= prevScriptIdx {
			t.Fatalf("chatgpt.html script order broken at %q (idx=%d prev=%d)", marker, idx, prevScriptIdx)
		}
		prevScriptIdx = idx
	}
	if !containsAll(
		chatgptHTML,
		`/_chatgpt/assets/app.css?v=58`,
		`/_chatgpt/assets/app.js?v=72`,
		`/js/lightbox.js?v=10`,
		`/js/next-prompt-bar.js?v=1`,
		`/js/attachment-reorder.js?v=1`,
		`id="cx-active-title-input"`,
		`id="cx-queued-bar"`,
		`id="cx-fast-mode-btn"`,
		`id="cx-turn-outline-btn"`,
		`id="cx-outline-popover"`,
		`id="cx-projects-expand-toggle"`,
		`id="cx-sidebar-nav-grid"`,
		`id="cx-nav-automations-btn"`,
		`id="cx-nav-plugins-btn"`,
		`id="cx-automations-view"`,
		`id="cx-plugins-view"`,
		`id="cx-conversation-navigator"`,
		`id="cx-convo-nav-card"`,
		`data-testid="conversation-navigator"`,
		`id="cx-composer-branch-btn"`,
		`id="cx-voice-btn"`,
		`id="mgy-pt-sheet-grip"`,
		`id="cx-search-sheet-grip"`,
		`data-ios-standalone`,
		`data-sc-val="danger-full-access"`,
		`/js/ui-prefs.js?v=6`,
		`/js/custom-select.js?v=10`,
		`<meta name="theme-color" content="#fafafa" media="(prefers-color-scheme: light)" />`,
		`<meta name="theme-color" content="#131c2e" media="(prefers-color-scheme: dark)" />`,
		`class="cx-empty-icon"`,
		`我们要构建什么？`,
		`id="cx-composer-palette"`,
		`id="cx-floating-composer-host"`,
		`id="cx-floating-composer-pill"`,
		`id="mgy-pt-nav-indicator"`,
		`data-sc-top-tab="gateway"`,
		`data-sc-top-tab="antigravity"`,
		`data-sc-top-tab="chatgpt"`,
		`id="mgy-pt-account-footer"`,
		`id="mgy-pt-page-general"`,
		`id="mgy-pt-page-permissions"`,
		`id="mgy-pt-page-memory"`,
		`id="mgy-pt-page-extensions"`,
		`id="cx-scroll-top-btn"`,
		`id="cx-scroll-bottom-btn"`,
		`id="cx-sidebar-resizer"`,
		`id="cx-engine-trigger"`,
		`id="cx-engine-menu"`,
		`id="cx-search-modal"`,
		`id="cx-takeover-pill-btn"`,
		`id="cx-new-thread-btn"`,
		`id="cx-thread-search"`,
		`id="cx-approvals-slot"`,
		`id="cx-model-select"`,
		`id="cx-effort-select"`,
		`id="cx-sandbox-select"`,
		`id="mgy-desktop-quota-card"`,
		`id="mgy-desktop-footer-row"`,
		`id="mgy-desktop-lang-select"`,
		`id="cx-right-rail"`,
		`id="mgy-pt-modal"`,
		`id="cx-composer-input"`,
		`仅显示本机 ChatGPT.app 中的 Work / Codex 本地代码项目任务`,
	) {
		t.Fatal("chatgpt.html missing required Antigravity parity workbench DOM hooks")
	}

	appCSS := get(t, h, "/_chatgpt/assets/app.css", nil).Body.String()
	if strings.Contains(appCSS, ".cx-inline-error") || strings.Contains(appCSS, ".cx-turn-error") {
		t.Fatal("app.css must not contain legacy inline error classes (.cx-inline-error / .cx-turn-error)")
	}

	appJS := get(t, h, "/_chatgpt/assets/app.js", nil).Body.String()
	if !containsAll(
		appJS,
		`/api/v1/auth/ws-ticket`,
		`/gateway/codex/ws`,
		`/gateway/events`,
		`/gateway/codex/takeover`,
		`/gateway/drafts`,
		`/api/v1/attachments`,
		`turn_already_completed`,
		`setEffortSelectValue`,
		`"minimal"`,
		`"max"`,
		`wasHealthy`,
		`window.__agyOpenCascade`,
		`mgy-open-cascade`,
		`/desktop/c/`,
	) {
		t.Fatal("app.js missing dual WS, takeover, roaming drafts, 409 steer guard, effort tiers, or cross-engine deep link hooks")
	}

	// 3. Enforce Stitch v2 Design System Redlines across all Wave 2 frontend files:
	//    Zero banned Indigo/Violet hexes, zero `transition: all`, zero Emoji UI icons.
	checkedAssets := []string{
		"/js/toast.js",
		"/js/ui-prefs.js",
		"/js/tooltip.js",
		"/js/custom-select.js",
		"/js/lightbox.js",
		"/auth.html",
		"/auth.css",
		"/auth.js",
		"/admin.html",
		"/admin.css",
		"/admin.js",
		"/chatgpt.html",
		"/_chatgpt/assets/app.css",
		"/_chatgpt/assets/app.js",
	}
	bannedSubstrings := []string{
		"#6366f1",
		"#4f46e5",
		"#5856d6",
		"#5e5ce6",
		"#8b5cf6",
		"#7c3aed",
		"transition: all",
		"transition:all",
	}
	for _, assetPath := range checkedAssets {
		raw := get(t, h, assetPath, nil).Body.String()
		lower := strings.ToLower(raw)
		for _, bad := range bannedSubstrings {
			if strings.Contains(lower, bad) {
				t.Fatalf("%s contains banned design anti-pattern %q", assetPath, bad)
			}
		}
		if r, ok := findDisallowedEmoji(raw); ok {
			t.Fatalf("%s contains disallowed Emoji rune U+%04X (%q)", assetPath, r, string(r))
		}
	}
}

func TestReview23_AdminToastAndConfirmModalContracts(t *testing.T) {
	h := Handler()

	adminHTML := get(t, h, "/admin.html", nil).Body.String()
	adminCSS := get(t, h, "/admin.css", nil).Body.String()
	adminJS := get(t, h, "/admin.js", nil).Body.String()
	toastJS := get(t, h, "/js/toast.js", nil).Body.String()

	// 1) Shared AgyToast 3000ms contract and script loading order in admin.html
	if !containsAll(toastJS, `DURATION_MS = 3000`, `EXIT_MS = 180`, `AgyToast`) {
		t.Fatal("toast.js missing 3000ms duration, 180ms smooth exit, or AgyToast export")
	}
	toastScriptIdx := strings.Index(adminHTML, `<script src="/js/toast.js`)
	adminScriptIdx := strings.Index(adminHTML, `<script src="/admin.js`)
	if toastScriptIdx < 0 || adminScriptIdx < 0 || toastScriptIdx > adminScriptIdx {
		t.Fatalf("admin.html must load /js/toast.js before /admin.js (toast=%d admin=%d)", toastScriptIdx, adminScriptIdx)
	}

	// 2) Zero layout-pushing inline error boxes in admin.html, while keeping status dots and permanent descriptions
	for _, removedID := range []string{
		`id="setup-error"`,
		`id="login-error"`,
		`id="ag-block-reason"`,
		`id="cx-block-reason"`,
		`id="pwd-modal-error"`,
		`id="takeover-modal-error"`,
	} {
		if strings.Contains(adminHTML, removedID) {
			t.Fatalf("admin.html still contains inline layout-pushing error box %s", removedID)
		}
	}
	if !containsAll(
		adminHTML,
		`id="ag-preflight-dot"`,
		`id="cx-preflight-dot"`,
		`id="status-badge"`,
		`id="switch-sole-antigravity-btn"`,
		`id="switch-sole-chatgpt-btn"`,
		`id="toast-container"`,
	) {
		t.Fatal("admin.html missing status indicator dots, sole-switch buttons, or toast-container")
	}

	// 3) Top-center out-of-flow green/red toast styling in admin.css
	lowerCSS := strings.ToLower(adminCSS)
	if !containsAll(lowerCSS, `position: fixed`, `left: 50%`, `translatex(-50%)`, `#15803d`, `#b91c1c`, `.is-leaving`) {
		t.Fatal("admin.css missing top-center fixed positioning, green/red semantic colors, or .is-leaving smooth exit")
	}

	// 4) Zero native confirm/alert/prompt in admin.js & strict preservation of probe slice anchors
	for _, bannedDialog := range []string{"window.confirm", "window.alert", "window.prompt", "confirm(", "alert(", "prompt("} {
		if strings.Contains(adminJS, bannedDialog) {
			t.Fatalf("admin.js must not invoke native browser dialog %q", bannedDialog)
		}
	}
	sliceStart := strings.Index(adminJS, "  function buildConfigPostBody")
	sliceEnd := strings.Index(adminJS, "  async function handleDefaultEngineChange")
	if sliceStart < 0 || sliceEnd <= sliceStart {
		t.Fatalf("admin.js broke required 2-space-indented probe slice anchors (start=%d end=%d)", sliceStart, sliceEnd)
	}
}

func findDisallowedEmoji(s string) (rune, bool) {
	for _, r := range s {
		switch {
		case r >= 0x1F300 && r <= 0x1FAFF:
			return r, true
		case r >= 0x2600 && r <= 0x27BF:
			// Allow standard geometric/typographic bullets or checkmarks only if non-emoji; block emoji pictographs
			if unicode.IsSymbol(r) {
				return r, true
			}
		}
	}
	return 0, false
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
