package proxy

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func TestDesktopBrandNameUnifiedToAnGeGravity(t *testing.T) {
	// 1. 启动等待页五语言均使用官方 Logo + AnGe-Gravity 四行布局，不残留 Multigravity
	for _, tc := range []struct {
		lang       string
		wantTitle  string
		wantStatus string
		wantReason string
	}{
		{i18n.LangZh, "AnGe-Gravity · 正在连接…", "正在连接…", "智能体服务（language_server）启动中，就绪后自动进入"},
		{i18n.LangZhHant, "AnGe-Gravity · 正在連線…", "正在連線…", "智能體服務（language_server）啟動中，就緒後自動進入"},
		{i18n.LangEn, "AnGe-Gravity · Connecting…", "Connecting…", "Starting agent service (language_server), entering automatically when ready"},
		{i18n.LangJa, "AnGe-Gravity · 接続中…", "接続中…", "エージェントサービス（language_server）を起動中、準備完了後に自動で開きます"},
		{i18n.LangTr, "AnGe-Gravity · Bağlanılıyor…", "Bağlanılıyor…", "Ajan hizmeti (language_server) başlatılıyor, hazır olduğunda otomatik açılacak"},
	} {
		html := string(desktopConnectingSplashHTML(tc.lang))
		if !strings.Contains(html, tc.wantTitle) {
			t.Errorf("splash[%s] missing title %q, got: %s", tc.lang, tc.wantTitle, html)
		}
		if !strings.Contains(html, `<h1 class="splash-brand" data-row="brand">AnGe-Gravity</h1>`) {
			t.Errorf("splash[%s] missing Row 2 brand heading AnGe-Gravity", tc.lang)
		}
		if !strings.Contains(html, tc.wantStatus) {
			t.Errorf("splash[%s] missing Row 3 status %q, got: %s", tc.lang, tc.wantStatus, html)
		}
		if !strings.Contains(html, tc.wantReason) {
			t.Errorf("splash[%s] missing Row 4 reason %q, got: %s", tc.lang, tc.wantReason, html)
		}
		if strings.Contains(html, "Multigravity") {
			t.Errorf("splash[%s] should not contain legacy Multigravity brand, got: %s", tc.lang, html)
		}
	}

	// 2. main.js 多语言词典中的品牌词条统一为 AnGe-Gravity
	sample := []byte(`const brand = "Google Antigravity"; const item = { title: "Antigravity" }; const desc = "Manage Antigravity app settings.";`)
	for _, lang := range []string{i18n.LangZh, i18n.LangZhHant, i18n.LangJa} {
		out := string(LocalizeMainJSForLang(sample, lang))
		if !strings.Contains(out, `"AnGe-Gravity"`) {
			t.Errorf("LocalizeMainJSForLang[%s] expected AnGe-Gravity brand, got: %s", lang, out)
		}
		if strings.Contains(out, "Multigravity") {
			t.Errorf("LocalizeMainJSForLang[%s] should not output legacy Multigravity, got: %s", lang, out)
		}
	}
	enOut := LocalizeMainJSForLang(sample, i18n.LangEn)
	if containsHan(enOut) {
		t.Errorf("LocalizeMainJSForLang[en] must not contain Han characters, got: %s", string(enOut))
	}
}

func TestDesktopTasksTabScriptI18NAndSyntaxSafety(t *testing.T) {
	cases := []struct {
		lang            string
		tabTasks        string
		tabProj         string
		inProgress      string
		completed       string
		waiting         string
		ctxThisComputer string
		ctxNoProject    string
		ctxConnected    string
		ctxCopyPath     string
	}{
		{i18n.LangZh, "任务", "项目", "进行中", "已完成", "待审批", "本机", "无项目", "已连接", "复制路径"},
		{i18n.LangZhHant, "任務", "專案", "進行中", "已完成", "待審批", "這部電腦", "無專案", "已連線", "複製路徑"},
		{i18n.LangEn, "Tasks", "Projects", "In Progress", "Completed", "Needs approval", "This Computer", "No Project", "Connected", "Copy path"},
		{i18n.LangJa, "タスク", "プロジェクト", "進行中", "完了", "承認待ち", "このPC", "プロジェクトなし", "接続済み", "パスをコピー"},
		{"fr-FR", "Tasks", "Projects", "In Progress", "Completed", "Needs approval", "This Computer", "No Project", "Connected", "Copy path"},
	}

	nodePath, nodeErr := exec.LookPath("node")

	for _, tc := range cases {
		js := desktopTasksTabJS(tc.lang)

		if strings.Contains(js, "`") {
			t.Fatalf("desktopTasksTabJS(%q) must not contain backticks", tc.lang)
		}
		if strings.Contains(strings.ToLower(js), "</script") {
			t.Fatalf("desktopTasksTabJS(%q) must not contain literal </script tag", tc.lang)
		}
		for _, r := range js {
			if r >= 0x1F300 && r <= 0x1FAFF {
				t.Fatalf("desktopTasksTabJS(%q) must not contain emoji rune U+%X", tc.lang, r)
			}
			if unicode.Is(unicode.So, r) && r > 0x2600 {
				t.Fatalf("desktopTasksTabJS(%q) must not contain decorative symbol U+%X", tc.lang, r)
			}
		}

		for _, mustHave := range []string{
			tc.tabTasks,
			tc.tabProj,
			tc.inProgress,
			tc.completed,
			tc.waiting,
			tc.ctxThisComputer,
			tc.ctxNoProject,
			tc.ctxConnected,
			tc.ctxCopyPath,
			"AnGe-Gravity",
			"#0F766E",
			"#B45309",
			"mgy-desktop-tasks-host",
			"data-mgy-native-projects-node",
			"ag_last_view_",
			"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
			"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
			"Connect-Protocol-Version",
			"x-codeium-csrf-token",
			"mgy-convo-context-bar",
			"mgy-convo-location-trigger",
			"mgy-convo-project-trigger",
			"mgy-convo-branch-trigger",
			"antigravity.agentSidePanelInputBox",
			"input-box-bottom-toolbar",
			".surface-composer:not(.agy-floating-composer-pill) > :has(~ .surface-composer-card) [data-testid='input-box-bottom-toolbar']",
			"location-selector-trigger",
			"project-selector-trigger",
			"/gateway/status",
			"/gateway/git/status",
			"/gateway/git/branches",
			"/gateway/git/checkout",
			"/gateway/ui-prefs",
			"mgy_ui_prefs_v1",
			"mgy-global-radius-style",
			"--agy-radius-base",
			"--agy-radius-field",
			"--agy-radius-card",
			"--agy-radius-panel",
			"--agy-radius-micro",
			"--radius-2xl",
			"--sdk-border-radius-md",
			"mgy:ui-prefs",
			"lastUserInputTime",
			"completedTime",
			"data-mgy-running",
			"data-mgy-has-running",
			"[data-sidebar-row-id].pl-5",
			"padding-left: 30px !important;",
			"mgy-blue-dot-ripple",
			"mgy-folder-blue-pulse",
			"__mgyMountAngeSettingsTab",
			"__mgyUnmountAngeSettingsTab",
			"mgy-ange-settings-panel",
			"mgy-ange-dismiss-trigger",
			"mgy-ange-dismiss-popover",
		} {
			if !strings.Contains(js, mustHave) {
				t.Errorf("desktopTasksTabJS(%q) missing expected token %q", tc.lang, mustHave)
			}
		}

		if strings.Contains(js, `createElement("select")`) || strings.Contains(strings.ToLower(js), "<select") {
			t.Fatalf("desktopTasksTabJS(%q) must not create native <select> elements", tc.lang)
		}

		langJS := desktopLangSwitcherJS(tc.lang, tc.lang)
		if strings.Contains(langJS, "`") {
			t.Fatalf("desktopLangSwitcherJS(%q) must not contain backticks", tc.lang)
		}
		if strings.Contains(strings.ToLower(langJS), "</script") {
			t.Fatalf("desktopLangSwitcherJS(%q) must not contain literal </script tag", tc.lang)
		}
		if strings.Contains(langJS, "%!(") {
			t.Fatalf("desktopLangSwitcherJS(%q) has fmt.Sprintf formatting error", tc.lang)
		}
		if strings.Contains(langJS, `createElement("select")`) || strings.Contains(strings.ToLower(langJS), "<select") {
			t.Fatalf("desktopLangSwitcherJS(%q) must use Onyx custom dropdown instead of native <select>", tc.lang)
		}
		for _, r := range langJS {
			if r >= 0x1F300 && r <= 0x1FAFF {
				t.Fatalf("desktopLangSwitcherJS(%q) must not contain emoji rune U+%X", tc.lang, r)
			}
		}

		if nodeErr == nil && nodePath != "" {
			cmd := exec.Command(nodePath, "--check", "-")
			cmd.Stdin = strings.NewReader(js)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("node --check failed for tasksTabJS lang=%s: %v\n%s", tc.lang, err, string(out))
			}
			cmdLang := exec.Command(nodePath, "--check", "-")
			cmdLang.Stdin = strings.NewReader(langJS)
			if out, err := cmdLang.CombinedOutput(); err != nil {
				t.Fatalf("node --check failed for langSwitcherJS lang=%s: %v\n%s", tc.lang, err, string(out))
			}
		}
	}
}

func TestHandleDesktopIndexInjectsBrandAndTasksTab(t *testing.T) {
	ClearDesktopStaticCache()
	defer ClearDesktopStaticCache()

	upstreamHTML := `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>Antigravity</title>
  <link rel="icon" href="/icon.png" />
  <script>window.__APP_CONFIG__ = {"csrfToken":"old-token","productName":"antigravity"};</script>
</head>
<body><div id="root"></div><script src="/main.js"></script></body>
</html>`

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(upstreamHTML))
	}))
	defer ts.Close()

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse TLS server url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	p := &Proxy{
		activePort:  port,
		activeToken: "live-csrf-token-123",
		shortClient: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}

	for _, tc := range []struct {
		queryLang    string
		wantLang     string
		wantManifest string
		wantTab1     string
		wantTab2     string
	}{
		{"zh", `lang="zh-CN"`, `/manifest.json?v=7`, `"tabTasks":"任务"`, `"tabProjects":"项目"`},
		{"zh-Hant", `lang="zh-Hant"`, `/manifest-zh-hant.json?v=7`, `"tabTasks":"任務"`, `"tabProjects":"專案"`},
		{"en", `lang="en"`, `/manifest-en.json?v=7`, `"tabTasks":"Tasks"`, `"tabProjects":"Projects"`},
		{"ja", `lang="ja"`, `/manifest-ja.json?v=7`, `"tabTasks":"タスク"`, `"tabProjects":"プロジェクト"`},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?lang="+tc.queryLang, nil)
		rr := httptest.NewRecorder()
		p.HandleDesktopIndex(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("[%s] unexpected status %d: %s", tc.queryLang, rr.Code, rr.Body.String())
		}
		body := rr.Body.String()
		if !strings.Contains(body, "<title>AnGe-Gravity</title>") {
			t.Errorf("[%s] expected <title>AnGe-Gravity</title>", tc.queryLang)
		}
		if !strings.Contains(body, `<meta name="apple-mobile-web-app-title" content="AnGe-Gravity" />`) {
			t.Errorf("[%s] expected apple-mobile-web-app-title=AnGe-Gravity", tc.queryLang)
		}
		if !strings.Contains(body, `<meta name="application-name" content="AnGe-Gravity" />`) {
			t.Errorf("[%s] expected application-name=AnGe-Gravity", tc.queryLang)
		}
		if strings.Contains(body, `AnGe-Gravity Native`) {
			t.Errorf("[%s] must not contain legacy AnGe-Gravity Native branding", tc.queryLang)
		}
		if !strings.Contains(body, `<link rel="manifest" href="`+tc.wantManifest+`" />`) {
			t.Errorf("[%s] expected unified manifest link %s", tc.queryLang, tc.wantManifest)
		}
		if !strings.Contains(body, `<meta name="apple-mobile-web-app-status-bar-style" content="default" />`) {
			t.Errorf("[%s] expected default iOS status bar style", tc.queryLang)
		}
		if !strings.Contains(body, `location.pathname === "/desktop" || location.pathname === "/desktop/" || location.pathname === "/pwa" || location.pathname === "/pwa/"`) {
			t.Errorf("[%s] expected legacy /desktop & /pwa entry normalization", tc.queryLang)
		}
		if strings.Contains(body, `location.replace("/?view=pwa")`) {
			t.Errorf("[%s] must not redirect iPadOS to removed PWA", tc.queryLang)
		}
		if !strings.Contains(body, `document.documentElement.setAttribute("data-ios-standalone", "1")`) {
			t.Errorf("[%s] expected iOS standalone crispness attribute bootstrap", tc.queryLang)
		}
		if !strings.Contains(body, `html[data-ios-standalone="1"] [data-testid="mobile-title-bar"]`) ||
			!strings.Contains(body, `padding-top: calc(env(safe-area-inset-top, 0px) + 12px) !important;`) ||
			!strings.Contains(body, `[data-testid="mobile-title-bar"] [data-testid="breadcrumb-segment"]`) {
			t.Errorf("[%s] expected iOS standalone top bar crispness & Liquid Glass feather-zone clearance CSS", tc.queryLang)
		}
		if !strings.Contains(body, `[data-testid="media-modal-header"] {`) ||
			!strings.Contains(body, `padding-top: calc(env(safe-area-inset-top, 0px) + 14px) !important;`) ||
			!strings.Contains(body, `[data-testid="media-modal"] div:has(> [data-testid="media-modal-zoom-controls"]) {`) ||
			!strings.Contains(body, `padding-bottom: calc(env(safe-area-inset-bottom, 0px) + 16px) !important;`) {
			t.Errorf("[%s] expected media lightbox safe-area header & zoom-controls clearance CSS", tc.queryLang)
		}
		if !strings.Contains(body, `[data-testid="mobile-layout"] #mgy-convo-context-bar [data-testid="mgy-convo-branch-trigger"]`) ||
			!strings.Contains(body, `[data-testid="mobile-layout"] .surface-composer [data-testid="branch-pill-trigger"]`) {
			t.Errorf("[%s] expected portrait phone git branch trigger hiding CSS", tc.queryLang)
		}
		if strings.Contains(body, `font-size: 15px !important;`) {
			t.Errorf("[%s] desktop HTML must not force root html font-size: 15px !important (must align with native 16px root)", tc.queryLang)
		}
		if strings.Contains(body, `--text-base: calc(0.8667rem`) {
			t.Errorf("[%s] desktop HTML must not shrink global --text-base or strip --app-mobile-font-offset", tc.queryLang)
		}
		if !strings.Contains(body, `[data-markdown-root],`) ||
			!strings.Contains(body, `--text-lg: calc(0.9375rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));`) ||
			!strings.Contains(body, `--text-xl: calc(1rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));`) ||
			!strings.Contains(body, `--text-2xl: calc(1.125rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));`) {
			t.Errorf("[%s] expected markdown-scoped 1-notch heading scale preserving --app-mobile-font-offset", tc.queryLang)
		}
		if strings.Contains(body, "<title>Multigravity</title>") || strings.Contains(body, `content="Multigravity"`) {
			t.Errorf("[%s] found legacy Multigravity title metadata", tc.queryLang)
		}
		// 内部协议字段 productName 保持向后兼容
		if !strings.Contains(body, `"productName":"multigravity"`) {
			t.Errorf("[%s] expected internal productName compatibility field", tc.queryLang)
		}
		if !strings.Contains(body, tc.wantLang) {
			t.Errorf("[%s] expected %s in html", tc.queryLang, tc.wantLang)
		}
		if !strings.Contains(body, tc.wantTab1) || !strings.Contains(body, tc.wantTab2) {
			t.Errorf("[%s] expected localized tabs %s / %s", tc.queryLang, tc.wantTab1, tc.wantTab2)
		}
		if !strings.Contains(body, `"csrfToken":"live-csrf-token-123"`) {
			t.Errorf("[%s] expected live csrfToken injected", tc.queryLang)
		}
		if strings.Contains(body, `replace(BRAND_TITLE_SUFFIX_RE, "" + BRAND_NAME)`) {
			t.Errorf("[%s] regexp replacement corrupted title separator replacement", tc.queryLang)
		}
		if !strings.Contains(body, `return sep + BRAND_NAME`) {
			t.Errorf("[%s] expected literal title callback preserved in final HTML", tc.queryLang)
		}
		if !strings.Contains(body, `data-mgy-lang-trigger`) || !strings.Contains(body, `mgy-desktop-lang-popover`) {
			t.Errorf("[%s] expected custom Onyx language popover injected in desktop HTML", tc.queryLang)
		}
		if strings.Contains(body, `createElement("select")`) {
			t.Errorf("[%s] desktop HTML must not inject native <select> elements", tc.queryLang)
		}
	}
}

func TestDesktopTasksTabBehaviorInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangZh)

	// 在无外部依赖的纯 Node 环境下搭建轻量 DOM 仿真，实测挂载、品牌替换边界、分类、点击乐观已读与上报
	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = {};
    this._nodeValue = "";
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) {
    this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean));
  }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  click() { (this.listeners.click || []).forEach(fn => fn({ target: this })); }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrEq = /^\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/.exec(s);
      if (attrEq) return this.getAttribute(attrEq[1]) === (attrEq[2] ?? attrEq[3]);
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur.nodeType === 1 && cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition(other) {
    const order = [];
    const walk = (n) => { order.push(n); for (const c of n.childNodes) walk(c); };
    walk(document.documentElement);
    const a = order.indexOf(this), b = order.indexOf(other);
    if (a < b) return 4; // DOCUMENT_POSITION_FOLLOWING
    if (a > b) return 2; // DOCUMENT_POSITION_PRECEDING
    return 0;
  }
}

global.Node = { DOCUMENT_POSITION_FOLLOWING: 4 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.PopStateEvent = class PopStateEvent { constructor(type, init) { this.type = type; this.state = init && init.state; } };

const store = {};
global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

// 构建模拟桌面端 .bg-sidebar DOM
const sidebar = new FakeNode(1, "aside");
sidebar.className = "bg-sidebar";
body.appendChild(sidebar);

const header = new FakeNode(1, "div");
const brandSpan = new FakeNode(1, "span");
brandSpan.appendChild(new FakeNode(3));
brandSpan.childNodes[0].nodeValue = "Multigravity";
header.appendChild(brandSpan);
sidebar.appendChild(header);

const newBtn = new FakeNode(1, "button");
newBtn.textContent = "+ 新建会话";
sidebar.appendChild(newBtn);

const nav = new FakeNode(1, "nav");
const autoBtn = new FakeNode(1, "button");
autoBtn.textContent = "自动化";
const extBtn = new FakeNode(1, "button");
extBtn.textContent = "扩展与技能";
nav.appendChild(autoBtn);
nav.appendChild(extBtn);
sidebar.appendChild(nav);

const projectsSection = new FakeNode(1, "div");
const projectsHeader = new FakeNode(1, "div");
const projectsLabel = new FakeNode(1, "span");
projectsLabel.textContent = "项目";
projectsHeader.appendChild(projectsLabel);
projectsSection.appendChild(projectsHeader);

const projFolder = new FakeNode(1, "div");
const projNameSpan = new FakeNode(1, "span");
projNameSpan.textContent = "MultiGravity";
projFolder.appendChild(projNameSpan);
const nativeLink = new FakeNode(1, "a");
nativeLink.setAttribute("href", "/c/done-unread-1");
nativeLink.textContent = "移动端文件链接跳转";
let nativeClicked = 0;
nativeLink.addEventListener("click", () => {
  nativeClicked++;
  global.location.pathname = "/c/done-unread-1";
});
projFolder.appendChild(nativeLink);
projectsSection.appendChild(projFolder);
sidebar.appendChild(projectsSection);

const footer = new FakeNode(1, "div");
const settingsBtn = new FakeNode(1, "button");
settingsBtn.textContent = "系统设置";
footer.appendChild(settingsBtn);
sidebar.appendChild(footer);

global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "Multigravity",
  cookie: "csrfToken=tok-xyz",
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: () => {},
  createTreeWalker: (root) => {
    const list = [];
    const walk = (n) => {
      if (n.nodeType === 3) list.push(n);
      for (const c of n.childNodes) walk(c);
    };
    walk(root);
    let idx = 0;
    return { nextNode: () => (idx < list.length ? list[idx++] : null) };
  }
};

global.location = {
  protocol: "http:",
  host: "127.0.0.1:8080",
  origin: "http://127.0.0.1:8080",
  pathname: "/",
  assign: (u) => { global.location.pathname = u; }
};
global.history = {
  pushState: (_s, _u, url) => { global.location.pathname = url; },
  replaceState: (_s, _u, url) => { global.location.pathname = url; }
};

const now = Date.now();
const fetchCalls = [];
let mockSummaries = {
  "run-1": {
    summary: "三端布局与交互重构",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_RUNNING",
    lastModifiedTime: new Date(now - 20000).toISOString()
  },
  "wait-1": {
    summary: "添加官网直连开关",
    workspaceName: "Open-Box",
    status: "CASCADE_RUN_STATUS_IDLE",
    needsInput: true,
    lastModifiedTime: new Date(now - 120000).toISOString()
  },
  "swarm-1": {
    summary: "蜂群并发审计",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    swarmWorkingCount: 2,
    lastModifiedTime: new Date(now - 60000).toISOString()
  },
  "done-unread-1": {
    summary: "移动端文件链接跳转",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(now - 300000).toISOString(),
    annotations: { lastUserViewTime: new Date(now - 900000).toISOString() }
  },
  "done-marked-unread": {
    summary: "手工标未读任务",
    workspaceName: "DownMan",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(now - 600000).toISOString(),
    annotations: { markedAsUnread: true, lastUserViewTime: new Date(now - 10000).toISOString() }
  },
  "done-read": {
    summary: "已经看过的任务",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(now - 3600000).toISOString(),
    annotations: { lastUserViewTime: new Date(now - 2700000).toISOString() }
  },
  "archived-1": {
    summary: "已归档任务",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(now - 10000).toISOString(),
    annotations: { archived: true, markedAsUnread: true }
  },
  "btw-1": {
    summary: "旁路快问",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_RUNNING",
    isSideQuestion: true,
    lastModifiedTime: new Date(now - 10000).toISOString()
  },
  "sub-1": {
    summary: "内部子代理",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_RUNNING",
    isSubagent: true,
    lastModifiedTime: new Date(now - 10000).toISOString()
  }
};
global.fetch = async (url, init) => {
  fetchCalls.push({ url, init });
  if (url.includes("GetAllCascadeTrajectories")) {
    return {
      ok: true,
      status: 200,
      json: async () => ({ trajectorySummaries: JSON.parse(JSON.stringify(mockSummaries)) })
    };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};

let lastWs = null;
class FakeWebSocket {
  constructor(url) {
    this.url = url;
    this.readyState = 1;
    lastWs = this;
    setTimeout(() => { if (this.onopen) this.onopen(); }, 0);
  }
  close() { this.readyState = 3; }
}
FakeWebSocket.OPEN = 1;
FakeWebSocket.CONNECTING = 0;
global.WebSocket = FakeWebSocket;

global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok-xyz", productName: "multigravity" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(250, 250, 250)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};
global.setInterval = () => 1;

// 执行被测注入脚本
` + js + `

(async () => {
  await new Promise(r => setTimeout(r, 30));

  // 1. 品牌词标更新为 AnGe-Gravity，但项目列表中的 MultiGravity 保持原样
  assert.strictEqual(brandSpan.textContent, "AnGe-Gravity", "header brand must become AnGe-Gravity");
  assert.strictEqual(document.title, "AnGe-Gravity", "document.title must become AnGe-Gravity");
  assert.strictEqual(projNameSpan.textContent, "MultiGravity", "project folder name MultiGravity must remain untouched");

  // 2. 宿主挂载位置：位于扩展与技能(nav)之后、Projects 区块之前；footer 绝不被隐藏标记
  const host = document.getElementById("mgy-desktop-tasks-host");
  assert.ok(host, "host element must be mounted");
  const idxNav = sidebar.children.indexOf(nav);
  const idxHost = sidebar.children.indexOf(host);
  const idxProj = sidebar.children.indexOf(projectsSection);
  assert.ok(idxNav < idxHost && idxHost < idxProj, "host must sit strictly between nav and projectsSection");
  assert.strictEqual(projectsSection.getAttribute("data-mgy-native-projects-node"), "1");
  assert.strictEqual(footer.getAttribute("data-mgy-native-projects-node"), null, "footer must never be marked hidden");

  // 3. 校验三页签顺序（任务、已完成、项目），切到「任务」页签并持久化 localStorage
  const allTabs = host.querySelectorAll(".mgy-tab-btn");
  assert.deepStrictEqual(
    allTabs.map(b => b.getAttribute("data-mgy-tab")),
    ["tasks", "completed", "projects"],
    "tabs bar must render exactly 3 tabs in order: tasks, completed, projects"
  );
  const tabTasks = host.querySelector("[data-mgy-tab='tasks']");
  const tabCompleted = host.querySelector("[data-mgy-tab='completed']");
  assert.ok(tabTasks, "tasks tab button must exist");
  assert.ok(tabCompleted, "completed tab button must exist");
  assert.strictEqual(tabCompleted.textContent, "已完成", "completed tab label must be 已完成");
  tabTasks.click();
  assert.strictEqual(sidebar.getAttribute("data-mgy-sidebar-tab"), "tasks");
  assert.strictEqual(localStorage.getItem("mgy_desktop_sidebar_tab"), "tasks");

  await new Promise(r => setTimeout(r, 20));

  // 4. 校验「进行中」(3: 按提交/活跃时间从新到旧 run-1 -> swarm-1 -> wait-1) 与「已完成」(2: done-unread-1, done-marked-unread)
  const panel = document.getElementById("mgy-desktop-tasks-panel");
  const sections = panel.querySelectorAll(".mgy-task-section");
  assert.strictEqual(sections.length, 2, "must render exactly 2 sections");
  assert.ok(sections[0].textContent.includes("进行中3"), "in-progress section must show count 3");
  assert.ok(sections[1].textContent.includes("已完成2"), "completed-unread section must show count 2");

  const inProgRows = sections[0].querySelectorAll(".mgy-task-row");
  assert.deepStrictEqual(
    inProgRows.map(r => r.getAttribute("data-mgy-task-id")),
    ["run-1", "swarm-1", "wait-1"],
    "in-progress tasks must sort strictly newest-to-oldest"
  );
  assert.ok(inProgRows[2].textContent.includes("待审批"), "waiting row must display 待审批 label");

  const doneRows = sections[1].querySelectorAll(".mgy-task-row");
  const doneIds = doneRows.map(r => r.getAttribute("data-mgy-task-id"));
  assert.deepStrictEqual(doneIds, ["done-unread-1", "done-marked-unread"]);

  // 5. 点击未读已完成任务：默认 30 分钟留存策略下留在「已完成」且去掉蓝色未读圆点、写 localStorage、发 UpdateConversationAnnotations、触发原生跳转
  assert.ok(doneRows[0].querySelector(".mgy-dot-unread"), "unread completed row must display blue unread dot");
  doneRows[0].click();
  assert.ok(Number(localStorage.getItem("ag_last_view_done-unread-1")) > 0, "must write ag_last_view_");
  const afterSections = panel.querySelectorAll(".mgy-task-section");
  const afterDoneRows = afterSections[1].querySelectorAll(".mgy-task-row");
  const afterDoneIds = afterDoneRows.map(r => r.getAttribute("data-mgy-task-id"));
  assert.deepStrictEqual(afterDoneIds, ["done-unread-1", "done-marked-unread"], "clicked completed task must remain in Completed under default 30m retention");
  assert.strictEqual(afterDoneRows[0].getAttribute("data-mgy-task-unread"), "0", "clicked completed task must transition to read state");
  assert.strictEqual(afterDoneRows[0].classList.contains("is-read"), true, "clicked completed task must have is-read class");
  assert.strictEqual(afterDoneRows[0].querySelector(".mgy-dot-unread"), null, "clicked completed task must remove blue unread dot");
  assert.strictEqual(document.getElementById("mgy-desktop-tasks-tab-count").textContent, "5", "tasks badge count must match visible tasks (3 in-progress + 2 completed)");
  assert.strictEqual(nativeClicked, 1, "must trigger native conversation click when available");

  const readCall = fetchCalls.find(c => c.url.includes("UpdateConversationAnnotations"));
  assert.ok(readCall, "must invoke UpdateConversationAnnotations RPC");
  const readBody = JSON.parse(readCall.init.body);
  assert.deepStrictEqual(readBody.cascadeIds, ["done-unread-1"]);
  assert.strictEqual(readBody.annotations.markedAsUnread, false);
  assert.ok(readBody.annotations.lastUserViewTime, "must send lastUserViewTime");
  assert.strictEqual(readCall.init.headers["Connect-Protocol-Version"], "1");
  assert.strictEqual(readCall.init.headers["x-codeium-csrf-token"], "tok-xyz");

  // 6. 再点剩下的未读已完成任务（不在原生 DOM 中）：去掉蓝点并留在「已完成」，同时通过路由切换打开
  const remainingDone = panel.querySelectorAll(".mgy-task-section")[1].querySelectorAll(".mgy-task-row");
  remainingDone[1].click();
  const afterSecondRows = panel.querySelectorAll(".mgy-task-section")[1].querySelectorAll(".mgy-task-row");
  assert.strictEqual(afterSecondRows.length, 2, "both recently read completed tasks remain under default 30m retention");
  assert.strictEqual(afterSecondRows[1].querySelector(".mgy-dot-unread"), null, "second clicked task must also clear unread dot");
  await new Promise(r => setTimeout(r, 120));
  assert.strictEqual(global.location.pathname, "/c/done-marked-unread", "must navigate via history/route fallback");

  // 6.5 切到「已完成」页签：仅展示全部已完成任务（含已读历史项 done-read，不含进行中/待审批/归档/子代理），按完成时间从新到旧排序
  tabCompleted.click();
  assert.strictEqual(sidebar.getAttribute("data-mgy-sidebar-tab"), "completed");
  assert.strictEqual(localStorage.getItem("mgy_desktop_sidebar_tab"), "completed");
  const completedTabRows = panel.querySelectorAll(".mgy-task-row");
  assert.deepStrictEqual(
    completedTabRows.map(r => r.getAttribute("data-mgy-task-id")),
    ["done-unread-1", "done-marked-unread", "done-read"],
    "completed tab must list only completed tasks sorted newest-to-oldest by completion time"
  );
  assert.strictEqual(panel.querySelectorAll(".mgy-task-section").length, 0, "completed tab must render flat list without redundant section header");
  // 所有无状态圆点的已完成项必须统一带 .is-no-dot 留出前面圆点空档，确保文字与带未读圆点行严格对齐
  for (const row of completedTabRows) {
    const hasDot = Boolean(row.querySelector(".mgy-task-dot"));
    assert.strictEqual(row.classList.contains("is-no-dot"), !hasDot, "row without status dot must carry .is-no-dot for uniform left alignment");
  }

  // 点击历史已读项 done-read 正常跳转，且切回「任务」页签后绝不复活到「任务」页签
  completedTabRows[2].click();
  await new Promise(r => setTimeout(r, 120));
  assert.strictEqual(global.location.pathname, "/c/done-read", "clicking history item in completed tab must navigate to conversation");
  tabTasks.click();

  // 7. 模拟服务端仅剩已超过 30 分钟的已读任务后通过 /gateway/events WS 推送 changed，验证「任务」页签为空且「已完成」页签仍保留该历史任务
  assert.ok(lastWs && lastWs.url.endsWith("/gateway/events"), "must subscribe /gateway/events WS");
  mockSummaries = {
    "done-read": mockSummaries["done-read"]
  };
  lastWs.onmessage({ data: JSON.stringify({ type: "changed", rev: 2 }) });
  await new Promise(r => setTimeout(r, 360));
  assert.strictEqual(panel.querySelectorAll(".mgy-task-section").length, 0, "empty state must have no sections");
  assert.ok(panel.textContent.includes("暂无进行中或未查看的已完成任务"), "must render empty state copy");

  tabCompleted.click();
  assert.deepStrictEqual(
    panel.querySelectorAll(".mgy-task-row").map(r => r.getAttribute("data-mgy-task-id")),
    ["done-read"],
    "completed tab must still show historical completed task even when tasks tab is empty"
  );

  // 8. 切回「项目」页签并记住到 localStorage
  const tabProjects = host.querySelector("[data-mgy-tab='projects']");
  assert.ok(tabProjects, "projects tab button must exist");
  tabProjects.click();
  assert.strictEqual(sidebar.getAttribute("data-mgy-sidebar-tab"), "projects");
  assert.strictEqual(localStorage.getItem("mgy_desktop_sidebar_tab"), "projects");

  console.log("NODE_SIM_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node behavior simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_SIM_OK")) {
		t.Fatalf("unexpected simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabEnglishCustomizationsAndHeaderIconsInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangEn)

	// 覆盖 3 项关键回归：
	// 1) 英文原词 "Customizations"（role="button"）+ 含右侧筛选/新建图标的 Projects 标题行 + 平铺项目列表兄弟节点；
	// 2) sidebar 内位于 stopAnchor 后的直接文本节点 "Multigravity" 不得被 syncBrandWordmark 误替换；
	// 3) 原生项目树跳转（history.pushState）进入 markedAsUnread:true 已完成会话后，切到 Tasks 页签即刻清理无残留，
	//    且 WAITING / hasRunningSubagents / swarmWorkingCount 会话导航后仍留在 In Progress。
	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = {};
    this._nodeValue = "";
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  click() { (this.listeners.click || []).forEach(fn => fn({ target: this })); }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrEq = /^\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/.exec(s);
      if (attrEq) return this.getAttribute(attrEq[1]) === (attrEq[2] ?? attrEq[3]);
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur.nodeType === 1 && cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition(other) {
    if (this === other) return 0;
    if (this.nodeType === 1 && this.contains(other)) return 16 | 4; // CONTAINED_BY | FOLLOWING (standard bitmask for ancestor->descendant is 20)
    if (other.nodeType === 1 && other.contains(this)) return 8 | 2;  // CONTAINS | PRECEDING
    const order = [];
    const walk = (n) => { order.push(n); for (const c of n.childNodes) walk(c); };
    walk(document.documentElement);
    const a = order.indexOf(this), b = order.indexOf(other);
    if (a < b) return 4; // DOCUMENT_POSITION_FOLLOWING
    if (a > b) return 2; // DOCUMENT_POSITION_PRECEDING
    return 0;
  }
}

global.Node = {
  DOCUMENT_POSITION_PRECEDING: 2,
  DOCUMENT_POSITION_FOLLOWING: 4,
  DOCUMENT_POSITION_CONTAINS: 8,
  DOCUMENT_POSITION_CONTAINED_BY: 16
};
global.NodeFilter = { SHOW_TEXT: 4 };
global.PopStateEvent = class PopStateEvent { constructor(type, init) { this.type = type; this.state = init && init.state; } };

const store = {};
global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

// 构造真实英文上游侧栏 DOM：
// .bg-sidebar > [header("Antigravity"), newBtn("New Conversation"), nav(div[role="button"]"Customizations"),
//                projectsHeader(span"Projects" + filterBtn + newFolderBtn), projectList(MultiGravity),
//                directTrailingText("Multigravity"), footer("Settings")]
const sidebar = new FakeNode(1, "aside");
sidebar.className = "bg-sidebar";
body.appendChild(sidebar);

const header = new FakeNode(1, "div");
const wsText = new FakeNode(3);
wsText.nodeValue = "   \n  ";
header.appendChild(wsText);
const brandSpan = new FakeNode(1, "span");
brandSpan.textContent = "Antigravity";
header.appendChild(brandSpan);
sidebar.appendChild(header);

const newBtn = new FakeNode(1, "button");
newBtn.textContent = "New Conversation";
sidebar.appendChild(newBtn);

const nav = new FakeNode(1, "div");
const custItem = new FakeNode(1, "div");
custItem.setAttribute("role", "button");
custItem.textContent = "Customizations";
nav.appendChild(custItem);
sidebar.appendChild(nav);

// Projects 标题行：含右侧 filter + create_new_folder 两个按钮（children.length === 3）
const projectsHeader = new FakeNode(1, "div");
const projectsLabel = new FakeNode(1, "span");
projectsLabel.textContent = "Projects";
const filterBtn = new FakeNode(1, "button");
filterBtn.textContent = "filter";
const addProjBtn = new FakeNode(1, "button");
addProjBtn.textContent = "new";
projectsHeader.appendChild(projectsLabel);
projectsHeader.appendChild(filterBtn);
projectsHeader.appendChild(addProjBtn);
sidebar.appendChild(projectsHeader);

const projectList = new FakeNode(1, "div");
const projFolderName = new FakeNode(1, "span");
projFolderName.textContent = "MultiGravity";
projectList.appendChild(projFolderName);
sidebar.appendChild(projectList);

// 放在 stopAnchor 之后的 sidebar 直接文本节点，验证不会因 parent.compareDocumentPosition 误判被替换
const trailingDirectText = new FakeNode(3);
trailingDirectText.nodeValue = "Multigravity";
sidebar.appendChild(trailingDirectText);

const footer = new FakeNode(1, "div");
const settingsBtn = new FakeNode(1, "button");
settingsBtn.textContent = "Settings";
footer.appendChild(settingsBtn);
sidebar.appendChild(footer);

global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "My Chat - Multigravity",
  cookie: "csrfToken=tok-en",
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: () => {},
  createTreeWalker: (root) => {
    const list = [];
    const walk = (n) => {
      if (n.nodeType === 3) list.push(n);
      for (const c of n.childNodes) walk(c);
    };
    walk(root);
    let idx = 0;
    return { nextNode: () => (idx < list.length ? list[idx++] : null) };
  }
};

global.location = {
  protocol: "http:",
  host: "127.0.0.1:8080",
  origin: "http://127.0.0.1:8080",
  pathname: "/",
  assign: (u) => { global.location.pathname = u; }
};
global.history = {
  pushState: (_s, _u, url) => { global.location.pathname = url; },
  replaceState: (_s, _u, url) => { global.location.pathname = url; }
};

const now = Date.now();
global.fetch = async (url) => {
  if (url.includes("GetAllCascadeTrajectories")) {
    return {
      ok: true,
      status: 200,
      json: async () => ({
        trajectorySummaries: {
          "waiting-status": {
            summary: "Awaiting user confirmation",
            workspaceName: "MultiGravity",
            status: "CASCADE_RUN_STATUS_WAITING_FOR_USER",
            lastModifiedTime: new Date(now - 30000).toISOString()
          },
          "subagent-active": {
            summary: "Running subagent audit",
            workspaceName: "MultiGravity",
            status: "CASCADE_RUN_STATUS_IDLE",
            hasRunningSubagents: true,
            lastModifiedTime: new Date(now - 60000).toISOString()
          },
          "marked-unread": {
            summary: "Finished refactor",
            workspaceName: "Open-Box",
            status: "CASCADE_RUN_STATUS_IDLE",
            lastModifiedTime: new Date(now - 300000).toISOString(),
            annotations: { markedAsUnread: true, lastUserViewTime: new Date(now - 10000).toISOString() }
          }
        }
      })
    };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};

class FakeWebSocket {
  constructor(url) { this.url = url; this.readyState = 1; }
  close() { this.readyState = 3; }
}
FakeWebSocket.OPEN = 1;
FakeWebSocket.CONNECTING = 0;
global.WebSocket = FakeWebSocket;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok-en", productName: "multigravity" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(15, 17, 23)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};
global.setInterval = () => 1;

` + js + `

(async () => {
  await new Promise(r => setTimeout(r, 30));

  // 1. 品牌与 document.title 后缀正确替换为 AnGe-Gravity，但 stopAnchor 之后的直接文本节点与项目名不受影响
  assert.strictEqual(brandSpan.textContent, "AnGe-Gravity", "EN brand wordmark must become AnGe-Gravity");
  assert.strictEqual(document.title, "My Chat - AnGe-Gravity", "title suffix must become AnGe-Gravity");
  assert.strictEqual(trailingDirectText.nodeValue, "Multigravity", "direct text node after stopAnchor must stay intact");
  assert.strictEqual(projFolderName.textContent, "MultiGravity", "project name MultiGravity must stay intact");

  // 2. 匹配到英文 "Customizations" (role="button")，host 严格插在 projectsHeader 整行之前，而非 projectsHeader 内部
  const host = document.getElementById("mgy-desktop-tasks-host");
  assert.ok(host, "host must be mounted");
  assert.strictEqual(host.parentElement, sidebar, "host must mount as sibling of projectsHeader, not inside it");
  assert.strictEqual(host.getAttribute("data-mgy-theme"), "dark", "dark background luma must set data-mgy-theme=dark");
  const idxNav = sidebar.children.indexOf(nav);
  const idxHost = sidebar.children.indexOf(host);
  const idxProjHeader = sidebar.children.indexOf(projectsHeader);
  const idxProjList = sidebar.children.indexOf(projectList);
  assert.ok(idxNav < idxHost && idxHost < idxProjHeader && idxProjHeader < idxProjList, "exact sibling ordering must hold");
  assert.strictEqual(projectsHeader.getAttribute("data-mgy-native-projects-node"), "1", "projectsHeader must be hidden in tasks tab");
  assert.strictEqual(projectList.getAttribute("data-mgy-native-projects-node"), "1", "projectList sibling must be hidden in tasks tab");
  assert.strictEqual(footer.getAttribute("data-mgy-native-projects-node"), null, "footer must never be hidden");

  // 3. 在原生项目树触发路由切换到 markedAsUnread:true 的已完成会话 -> 立即清除内存 markedAsUnread 与写入 optimisticReadAt
  history.pushState({}, "", "/c/marked-unread");
  await new Promise(r => setTimeout(r, 20));
  // 也测试路由切到 WAITING / hasRunningSubagents 进行中会话后不会被清掉或误标
  history.pushState({}, "", "/c/waiting-status");
  await new Promise(r => setTimeout(r, 20));
  history.pushState({}, "", "/c/subagent-active");
  await new Promise(r => setTimeout(r, 20));

  host.querySelector("[data-mgy-tab='tasks']").click();
  await new Promise(r => setTimeout(r, 20));

  const panel = document.getElementById("mgy-desktop-tasks-panel");
  const sections = panel.querySelectorAll(".mgy-task-section");
  assert.strictEqual(sections.length, 2, "In Progress + recently read Completed section should both appear under default 30m retention");
  assert.ok(sections[0].textContent.includes("In Progress2"), "both WAITING and hasRunningSubagents tasks must stay in In Progress");
  const completedRows = sections[1].querySelectorAll(".mgy-task-row");
  assert.strictEqual(completedRows.length, 1, "recently viewed marked-unread stays in Completed as read");
  assert.strictEqual(completedRows[0].getAttribute("data-mgy-task-id"), "marked-unread");
  assert.strictEqual(completedRows[0].getAttribute("data-mgy-task-unread"), "0", "marked-unread viewed natively must be read");
  assert.strictEqual(completedRows[0].querySelector(".mgy-dot-unread"), null, "read completed row must have no blue dot");
  assert.ok(Number(localStorage.getItem("ag_last_view_marked-unread")) > 0, "native route view must persist ag_last_view_");
  assert.strictEqual(localStorage.getItem("ag_last_view_waiting-status"), null, "WAITING task must not be marked viewed locally");
  assert.strictEqual(localStorage.getItem("ag_last_view_subagent-active"), null, "hasRunningSubagents task must not be marked viewed locally");

  console.log("NODE_EN_SIM_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node EN behavior simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_EN_SIM_OK")) {
		t.Fatalf("unexpected EN simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabRealUpstreamShellLayoutInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangZh)

	// 1:1 复刻真实 Antigravity 2.37.0 桌面端 DOM：
	// - 左上角词标位于 .bg-sidebar 外侧的独立浮动顶栏 div.absolute.left-0.top-0.z-50
	// - 页面中存在多个嵌套 .bg-sidebar（外层侧栏 + 内部项目标题行）
	// - 原生列表为 [data-testid="conversation-list-sidebar"]，且当前分组标题为 "Conversations (Archived)"
	// - 会话项为 <div data-cascade-id="run-1"><a href="/c/run-1"> 嵌套，无 <main> 标签
	// - 暗色皮肤使用 body.theme-dark
	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = {};
    this._nodeValue = "";
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  click() { (this.listeners.click || []).forEach(fn => fn({ target: this })); }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrEq = /^\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/.exec(s);
      if (attrEq) return this.getAttribute(attrEq[1]) === (attrEq[2] ?? attrEq[3]);
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur.nodeType === 1 && cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition(other) {
    if (this === other) return 0;
    if (this.nodeType === 1 && this.contains(other)) return 16 | 4;
    if (other.nodeType === 1 && other.contains(this)) return 8 | 2;
    const order = [];
    const walk = (n) => { order.push(n); for (const c of n.childNodes) walk(c); };
    walk(document.documentElement);
    const a = order.indexOf(this), b = order.indexOf(other);
    if (a < b) return 4;
    if (a > b) return 2;
    return 0;
  }
}

global.Node = {
  DOCUMENT_POSITION_PRECEDING: 2,
  DOCUMENT_POSITION_FOLLOWING: 4,
  DOCUMENT_POSITION_CONTAINS: 8,
  DOCUMENT_POSITION_CONTAINED_BY: 16
};
global.NodeFilter = { SHOW_TEXT: 4 };
global.PopStateEvent = class PopStateEvent { constructor(type, init) { this.type = type; this.state = init && init.state; } };

const store = {};
global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
body.className = "theme-standalone theme-dark";
docEl.appendChild(head);
docEl.appendChild(body);

const shell = new FakeNode(1, "div");
shell.className = "flex-1 flex min-w-0 min-h-0 relative agy-inset-shell";
body.appendChild(shell);

// 1. 独立浮动顶栏（位于 .bg-sidebar 之外）
const topBar = new FakeNode(1, "div");
topBar.className = "absolute left-0 top-0 flex items-center shrink-0 z-50";
const topBarInner = new FakeNode(1, "div");
topBarInner.className = "flex items-center pl-2";
const brandWrap = new FakeNode(1, "span");
brandWrap.className = "flex items-center gap-1.5 shrink-0 pl-2 pr-1.5 mr-1";
const brandTextSpan = new FakeNode(1, "span");
brandTextSpan.className = "font-semibold truncate text-lg";
brandTextSpan.textContent = "Multigravity";
brandWrap.appendChild(brandTextSpan);
const toggleSidebarBtn = new FakeNode(1, "button");
toggleSidebarBtn.setAttribute("aria-label", "切换侧边栏");
topBarInner.appendChild(brandWrap);
topBarInner.appendChild(toggleSidebarBtn);
topBar.appendChild(topBarInner);
shell.appendChild(topBar);

// 2. 侧边栏外层 .bg-sidebar
const sidebar = new FakeNode(1, "div");
sidebar.className = "h-full w-full flex flex-col pb-2 bg-sidebar";
shell.appendChild(sidebar);

const topSpacer = new FakeNode(1, "div");
topSpacer.className = "shrink-0 flex items-center pr-2";
sidebar.appendChild(topSpacer);

const navOuter = new FakeNode(1, "div");
navOuter.className = "px-2";
const navItems = new FakeNode(1, "div");
navItems.setAttribute("data-testid", "sidebar-navigation-items");
const btnNew = new FakeNode(1, "a");
btnNew.setAttribute("href", "/");
btnNew.textContent = "新建会话";
const btnExt = new FakeNode(1, "a");
btnExt.setAttribute("href", "/customizations");
btnExt.textContent = "扩展与技能";
navItems.appendChild(btnNew);
navItems.appendChild(btnExt);
navOuter.appendChild(navItems);
sidebar.appendChild(navOuter);

const upperDivider = new FakeNode(1, "div");
upperDivider.className = "mt-3 mx-2 h-px shrink-0";
sidebar.appendChild(upperDivider);

// 3. 原生滚动列表（使用非 "Projects" 分组文案 + 真实两层 flex-1/relative 包裹 + 内部嵌套 .bg-sidebar + div[data-cascade-id] 包裹 a[href]）
const scrollBranch = new FakeNode(1, "div");
scrollBranch.className = "flex-1 min-h-0 overflow-y-auto outline-none flex flex-col py-3";
const scrollRelative = new FakeNode(1, "div");
scrollRelative.className = "relative h-full w-full";
const scrollList = new FakeNode(1, "div");
scrollList.setAttribute("data-testid", "conversation-list-sidebar");
scrollList.setAttribute("data-sidebar-scroll-container", "true");
scrollRelative.appendChild(scrollList);
scrollBranch.appendChild(scrollRelative);
const innerSectionHeader = new FakeNode(1, "div");
innerSectionHeader.className = "bg-sidebar";
const sectionTitle = new FakeNode(1, "span");
sectionTitle.textContent = "Conversations (Archived)";
innerSectionHeader.appendChild(sectionTitle);
scrollList.appendChild(innerSectionHeader);

const projHeader = new FakeNode(1, "div");
projHeader.className = "bg-sidebar pt-1";
const projName = new FakeNode(1, "span");
projName.textContent = "MultiGravity";
projHeader.appendChild(projName);
scrollList.appendChild(projHeader);

let outerDivClicks = 0;
let innerAnchorClicks = 0;
const convRow = new FakeNode(1, "div");
convRow.setAttribute("data-testid", "conversation-row-sidebar");
convRow.setAttribute("data-cascade-id", "run-real-1");
convRow.addEventListener("click", () => { outerDivClicks++; });
const convAnchor = new FakeNode(1, "a");
convAnchor.setAttribute("href", "/c/run-real-1");
convAnchor.addEventListener("click", () => {
  innerAnchorClicks++;
  global.history.pushState({}, "", "/c/run-real-1");
});
convRow.appendChild(convAnchor);
scrollList.appendChild(convRow);
sidebar.appendChild(scrollBranch);

const bottomDivider = new FakeNode(1, "div");
bottomDivider.className = "mx-2 h-px shrink-0";
sidebar.appendChild(bottomDivider);

const footer = new FakeNode(1, "div");
const settingsBtn = new FakeNode(1, "button");
settingsBtn.textContent = "系统设置";
footer.appendChild(settingsBtn);
sidebar.appendChild(footer);

// 4. 右侧工作区（无 <main> 标签，与真实 2.37.0 一致）
const rightPane = new FakeNode(1, "div");
rightPane.textContent = "Hey Ge, what should we build today?";
shell.appendChild(rightPane);

let assignCalls = 0;
global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "UI布局和标签优化 - MultiGravity - Multigravity",
  cookie: "csrfToken=tok-real",
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: () => {},
  createTreeWalker: (root) => {
    const list = [];
    const walk = (n) => {
      if (n.nodeType === 3) list.push(n);
      for (const c of n.childNodes) walk(c);
    };
    walk(root);
    let idx = 0;
    return { nextNode: () => (idx < list.length ? list[idx++] : null) };
  }
};

global.location = {
  protocol: "http:",
  host: "127.0.0.1:58900",
  origin: "http://127.0.0.1:58900",
  pathname: "/",
  assign: (u) => { assignCalls++; global.location.pathname = u; }
};
global.history = {
  pushState: (_s, _u, url) => { global.location.pathname = url; },
  replaceState: (_s, _u, url) => { global.location.pathname = url; }
};

const now = Date.now();
global.fetch = async (url) => {
  if (url.includes("GetAllCascadeTrajectories")) {
    return {
      ok: true,
      status: 200,
      json: async () => ({
        trajectorySummaries: {
          "run-real-1": {
            summary: "UI布局和标签优化",
            workspaceName: "MultiGravity",
            status: "CASCADE_RUN_STATUS_RUNNING",
            lastModifiedTime: new Date(now - 5000).toISOString()
          }
        }
      })
    };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};

class FakeWebSocket {
  constructor(url) { this.url = url; this.readyState = 1; }
  close() { this.readyState = 3; }
}
FakeWebSocket.OPEN = 1;
FakeWebSocket.CONNECTING = 0;
global.WebSocket = FakeWebSocket;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok-real", productName: "multigravity" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(250, 250, 250)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};
global.setInterval = () => 1;

` + js + `

(async () => {
  await new Promise(r => setTimeout(r, 30));

  // 1. 外部顶栏词标与 document.title 均精准替换为 AnGe-Gravity，且不破坏 " - " 与项目名 MultiGravity
  assert.strictEqual(brandTextSpan.textContent, "AnGe-Gravity", "external top-left wordmark must become AnGe-Gravity");
  assert.strictEqual(projName.textContent, "MultiGravity", "project folder MultiGravity must remain untouched");
  assert.strictEqual(document.title, "UI布局和标签优化 - MultiGravity - AnGe-Gravity", "title suffix must preserve separator and project name");

  // 2. body.theme-dark 必须识别为 dark，且精准挂载在 sidebar 直接子分支 scrollBranch 之前、不隐藏底部分隔线和 Footer
  const host = document.getElementById("mgy-desktop-tasks-host");
  assert.ok(host, "host must mount via data-testid=conversation-list-sidebar even under Conversations (Archived)");
  assert.strictEqual(host.parentElement, sidebar, "host must mount directly under outer .bg-sidebar");
  assert.strictEqual(host.nextElementSibling, scrollBranch, "host must sit directly above scrollBranch");
  assert.strictEqual(host.getAttribute("data-mgy-theme"), "dark", "body.theme-dark must sync data-mgy-theme=dark");
  assert.strictEqual(scrollBranch.getAttribute("data-mgy-native-projects-node"), "1", "scrollBranch must be hidden in tasks tab");
  assert.strictEqual(bottomDivider.getAttribute("data-mgy-native-projects-node"), null, "bottom divider should remain visible");
  assert.strictEqual(footer.getAttribute("data-mgy-native-projects-node"), null, "footer must remain visible");

  // 3. 切到任务页签并点击任务：必须命中内层 <a href="/c/run-real-1"> 而非外层 div[data-cascade-id]，且零硬刷新
  host.querySelector("[data-mgy-tab='tasks']").click();
  await new Promise(r => setTimeout(r, 20));
  const rowBtn = document.getElementById("mgy-desktop-tasks-panel").querySelector(".mgy-task-row");
  assert.ok(rowBtn, "task row must exist");
  rowBtn.click();
  await new Promise(r => setTimeout(r, 450));
  assert.strictEqual(innerAnchorClicks, 1, "must click inner anchor rather than outer data-cascade-id div");
  assert.strictEqual(outerDivClicks, 0, "must not click outer div when inner anchor exists");
  assert.strictEqual(assignCalls, 0, "SPA click navigation must not trigger hard reload via location.assign");
  assert.strictEqual(global.location.pathname, "/c/run-real-1");

  console.log("NODE_REAL_SHELL_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node real shell simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_REAL_SHELL_OK")) {
		t.Fatalf("unexpected real shell simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabConversationContextBarInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangZh)

	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = {};
    this._nodeValue = "";
    this.disabled = false;
    this.title = "";
    this._rect = { left: 48, right: 168, top: 520, bottom: 548, width: 120, height: 28 };
  }
  get parentNode() { return this.parentElement; }
  get isConnected() { return docEl.contains(this); }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get previousElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx > 0 ? ch[idx - 1] : null;
  }
  get nextSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.childNodes.indexOf(this);
    return idx >= 0 && idx + 1 < this.parentElement.childNodes.length ? this.parentElement.childNodes[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) child.parentElement.removeChild(child);
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) this.childNodes.splice(idx, 1);
    child.parentElement = null;
    return child;
  }
  remove() {
    if (this.parentElement) this.parentElement.removeChild(this);
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) child.parentElement.removeChild(child);
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  dispatchEvent(ev) {
    const evt = Object.assign({ preventDefault() {}, stopPropagation() {} }, ev, { target: ev.target || this });
    (this.listeners[evt.type] || []).forEach(fn => fn(evt));
  }
  click() { this.dispatchEvent({ type: "click", target: this }); }
  getBoundingClientRect() { return this._rect; }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrPrefix = /^([a-z0-9]*)\[([^=\]]+)\^=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrPrefix) {
        if (attrPrefix[1] && this.tagName !== attrPrefix[1].toUpperCase()) return false;
        const val = this.getAttribute(attrPrefix[2]) || "";
        return val.startsWith(attrPrefix[3] ?? attrPrefix[4]);
      }
      const attrEq = /^([a-z0-9]*)\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrEq) {
        if (attrEq[1] && this.tagName !== attrEq[1].toUpperCase()) return false;
        return this.getAttribute(attrEq[2]) === (attrEq[3] ?? attrEq[4]);
      }
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur.nodeType === 1 && cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition() { return 4; }
}

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

// Top-bar breadcrumb for Layer 3 fallback tests
const header = new FakeNode(1, "header");
const breadcrumbProj = new FakeNode(1, "span");
breadcrumbProj.setAttribute("data-testid", "conversation-project-breadcrumb");
breadcrumbProj.textContent = "DocsSite";
header.appendChild(breadcrumbProj);
body.appendChild(header);

// Main conversation composer box nested inside real Antigravity 2.37.0 aux-pane-split > conversation-view
const auxPaneSplit = new FakeNode(1, "div");
auxPaneSplit.setAttribute("data-testid", "aux-pane-split");
const convoView = new FakeNode(1, "div");
convoView.setAttribute("data-testid", "conversation-view");
const mainComposer = new FakeNode(1, "div");
mainComposer.id = "antigravity.agentSidePanelInputBox";
mainComposer.className = "surface-composer relative flex flex-col p-px rounded-2xl bg-card-border";
const mainCard = new FakeNode(1, "div");
mainCard.className = "surface-composer-card";
mainComposer.appendChild(mainCard);
convoView.appendChild(mainComposer);
auxPaneSplit.appendChild(convoView);
body.appendChild(auxPaneSplit);

// Aux-pane floating window with a composer that must NEVER be touched
const auxPane = new FakeNode(1, "div");
auxPane.className = "aux-pane";
const auxComposer = new FakeNode(1, "div");
auxComposer.id = "antigravity.agentSidePanelInputBox";
auxComposer.className = "surface-composer relative flex flex-col p-px rounded-2xl bg-card-border";
const auxCard = new FakeNode(1, "div");
auxCard.className = "surface-composer-card";
auxComposer.appendChild(auxCard);
auxPane.appendChild(auxComposer);
body.appendChild(auxPane);

const docListeners = {};
const winListeners = {};
const observers = [];
const copiedTexts = [];

global.Node = { DOCUMENT_POSITION_FOLLOWING: 4, DOCUMENT_POSITION_CONTAINS: 8, DOCUMENT_POSITION_CONTAINED_BY: 16 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.KeyboardEvent = function(type, init) { return Object.assign({ type }, init || {}); };
global.MouseEvent = function(type, init) { return Object.assign({ type }, init || {}); };
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; observers.push(this); }
  observe() {}
  trigger(muts) { this.cb(muts); }
};
Object.defineProperty(global, "navigator", {
  value: {
    clipboard: {
      writeText: async (txt) => { copiedTexts.push(txt); }
    }
  },
  configurable: true
});

global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "UI布局和标签优化 - MultiGravity - AnGe-Gravity",
  cookie: "csrfToken=tok-ctx",
  documentElement: docEl,
  head,
  body,
  activeElement: body,
  createElement: (tag) => new FakeNode(1, tag),
  createElementNS: (_ns, tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  createTreeWalker: () => ({ nextNode: () => null }),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (sel) => docEl.querySelector(sel),
  querySelectorAll: (sel) => docEl.querySelectorAll(sel),
  addEventListener: (ev, fn) => { (docListeners[ev] = docListeners[ev] || []).push(fn); },
  dispatchEvent: (ev) => { (docListeners[ev.type] || []).forEach(fn => fn(ev)); }
};

global.location = {
  protocol: "http:",
  host: "127.0.0.1:58900",
  origin: "http://127.0.0.1:58900",
  pathname: "/c/conv-git",
  assign: (u) => { global.location.pathname = u; }
};
global.history = {
  pushState: (_s, _u, url) => { global.location.pathname = url; },
  replaceState: (_s, _u, url) => { global.location.pathname = url; }
};
global.localStorage = { _m: {}, getItem(k) { return this._m[k] ?? null; }, setItem(k, v) { this._m[k] = String(v); } };
global.window = {
  __APP_CONFIG__: { csrfToken: "tok-ctx" },
  innerWidth: 1280,
  innerHeight: 800,
  location: global.location,
  history: global.history,
  getComputedStyle: () => ({ backgroundColor: "rgb(255, 255, 255)" }),
  addEventListener: (ev, fn) => { (winListeners[ev] = winListeners[ev] || []).push(fn); },
  dispatchEvent: (ev) => { (winListeners[ev.type] || []).forEach(fn => fn(ev)); }
};
global.setInterval = () => 1;

let gwStatusCalls = 0;
let gitStatusCalls = [];
let gitBranchesCalls = [];
let gitCheckoutCalls = [];
let moveCalls = [];
let currentRepoState = {
  "conv-git": { hasRepo: true, branch: "main", branches: ["main", "feat/context-bar", "fix/scroll"] },
  "conv-nogit": { hasRepo: false, branch: "", branches: [] }
};

global.fetch = async (url, init) => {
  const u = String(url);
  if (u.includes("GetAllCascadeTrajectories")) {
    return {
      ok: true,
      status: 200,
      json: async () => ({
        trajectorySummaries: {
          "conv-git": {
            summary: "Context Bar Demo",
            status: "CASCADE_RUN_STATUS_IDLE",
            workspaceName: "MultiGravity",
            trajectoryMetadata: {
              projectId: "proj-mg",
              workspaceUris: ["file:///Users/demo/Code/MultiGravity"]
            }
          }
        }
      })
    };
  }
  if (u === "/gateway/status") {
    gwStatusCalls++;
    return {
      ok: true,
      status: 200,
      json: async () => ({
        status: "connected",
        os: "darwin",
        gateway_name: "AnGe-MacBook"
      })
    };
  }
  if (u === "/gateway/projects") {
    return {
      ok: true,
      status: 200,
      json: async () => ([
        { id: "proj-mg", name: "MultiGravity", uri: "file:///Users/demo/Code/MultiGravity", path: "/Users/demo/Code/MultiGravity" },
        { id: "proj-beta", name: "BetaRepo", alias: "Beta Alias", uri: "file:///Users/demo/Code/Beta", path: "/Users/demo/Code/Beta" }
      ])
    };
  }
  if (u === "/gateway/git/status") {
    const bodyObj = JSON.parse(init.body || "{}");
    gitStatusCalls.push(bodyObj);
    const st = currentRepoState[bodyObj.cascadeId];
    if (!st || !st.hasRepo) {
      return { ok: false, status: 422, json: async () => ({ error: "not a git repository" }) };
    }
    return {
      ok: true,
      status: 200,
      json: async () => ({ repoName: "MultiGravity", branch: st.branch, clean: true })
    };
  }
  if (u === "/gateway/git/branches") {
    const bodyObj = JSON.parse(init.body || "{}");
    gitBranchesCalls.push(bodyObj);
    const st = currentRepoState[bodyObj.cascadeId];
    return {
      ok: true,
      status: 200,
      json: async () => ({ ok: true, current: st.branch, branches: st.branches })
    };
  }
  if (u === "/gateway/git/checkout") {
    const bodyObj = JSON.parse(init.body || "{}");
    gitCheckoutCalls.push(bodyObj);
    const st = currentRepoState[bodyObj.cascadeId];
    st.branch = bodyObj.branch;
    return {
      ok: true,
      status: 200,
      json: async () => ({ ok: true, current: st.branch, branches: st.branches })
    };
  }
  if (u === "/gateway/conversations/move-project") {
    const bodyObj = JSON.parse(init.body || "{}");
    moveCalls.push(bodyObj);
    if (bodyObj.projectId === "outside-of-project") {
      currentRepoState[bodyObj.cascadeId] = { hasRepo: false, branch: "", branches: [] };
      return {
        ok: true,
        status: 200,
        json: async () => ({ ok: true, cascadeId: bodyObj.cascadeId, projectId: "outside-of-project", workspaceUri: "", workspaceName: "" })
      };
    }
    currentRepoState[bodyObj.cascadeId] = { hasRepo: true, branch: "develop", branches: ["develop", "main"] };
    return {
      ok: true,
      status: 200,
      json: async () => ({
        ok: true,
        cascadeId: bodyObj.cascadeId,
        projectId: "proj-beta",
        workspaceUri: "file:///Users/demo/Code/Beta",
        workspaceName: "Beta Alias"
      })
    };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};
global.window.fetch = global.fetch;

` + js + `

(async () => {
  await new Promise(r => setTimeout(r, 40));

  // 1. Verify mounted directly before .surface-composer-card in main composer, never in aux-pane
  const bar = document.getElementById("mgy-convo-context-bar");
  assert.ok(bar, "context bar must be mounted on /c/<id>");
  assert.strictEqual(bar.parentElement, mainComposer, "context bar must live in main composer");
  assert.strictEqual(bar.nextElementSibling, mainCard, "context bar must sit directly before .surface-composer-card");
  assert.strictEqual(auxComposer.querySelector("#mgy-convo-context-bar"), null, "aux-pane composer must never be touched");
  assert.ok(bar.classList.contains("py-1") && bar.classList.contains("pl-1") && bar.classList.contains("pr-2"), "bar must carry native toolbar spacing classes");

  const locBtn = bar.querySelector('[data-testid="mgy-convo-location-trigger"]');
  const projBtn = bar.querySelector('[data-testid="mgy-convo-project-trigger"]');
  const branchBtn = bar.querySelector('[data-testid="mgy-convo-branch-trigger"]');
  assert.ok(locBtn && projBtn && branchBtn, "all 3 trigger buttons must exist");
  assert.strictEqual(locBtn.textContent, "本机");
  assert.strictEqual(locBtn.querySelectorAll("svg").length, 2, "location button must have monitor + chevron SVGs");
  assert.strictEqual(projBtn.textContent, "MultiGravity");
  assert.strictEqual(projBtn.querySelectorAll("svg").length, 2, "project button must have folder + chevron SVGs");
  assert.strictEqual(branchBtn.textContent, "main");
  assert.strictEqual(branchBtn.style.display, "", "git repo branch trigger must be visible");
  assert.strictEqual(branchBtn.classList.contains("mgy-ctx-hidden"), false);
  assert.strictEqual(branchBtn.querySelectorAll("svg").length, 2, "branch button must have git-branch + chevron SVGs");
  assert.strictEqual(gitStatusCalls.length, 1, "expected 1 initial /gateway/git/status fetch");

  // Re-trigger MutationObserver with both own-node and external mutations -> must not duplicate bar or re-fetch git within 30s
  observers.forEach(o => o.trigger([
    { type: "childList", target: mainComposer, addedNodes: [bar], removedNodes: [] },
    { type: "childList", target: body, addedNodes: [new FakeNode(1, "div")], removedNodes: [] }
  ]));
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(document.querySelectorAll("#mgy-convo-context-bar").length, 1, "must never duplicate context bar");
  assert.strictEqual(gitStatusCalls.length, 1, "git status must be cached for 30s per cascadeId");

  // 2. Location popover: host name, connection status, copy workspace path, cache & auto-close (Escape / outside / resize)
  locBtn.click();
  await new Promise(r => setTimeout(r, 25));
  const locPop = document.getElementById("mgy-convo-context-popover");
  assert.ok(locPop, "location popover must open");
  assert.strictEqual(locPop.getAttribute("data-testid"), "mgy-convo-location-popover");
  assert.ok(locPop.classList.contains("agy-overlay") && locPop.classList.contains("surface-glass"), "popover must use native surface-glass classes");
  assert.ok(parseInt(locPop.style.top, 10) < locBtn.getBoundingClientRect().top, "popover must position directly above trigger");
  assert.ok(locPop.textContent.includes("AnGe-MacBook"), "popover must show gateway_name");
  assert.ok(locPop.textContent.includes("已连接"), "popover must show connected status");
  assert.ok(locPop.textContent.includes("/Users/demo/Code/MultiGravity"), "popover must show project directory path");

  const copyBtn = locPop.querySelector('[data-testid="mgy-convo-copy-path-btn"]');
  assert.ok(copyBtn, "copy path button must exist");
  copyBtn.click();
  await new Promise(r => setTimeout(r, 15));
  assert.deepStrictEqual(copiedTexts, ["/Users/demo/Code/MultiGravity"], "clicking path must copy workspace directory");
  assert.ok(copyBtn.textContent.includes("已复制"), "copy button must show copied feedback");

  // Escape closes popover
  document.dispatchEvent({ type: "keydown", key: "Escape" });
  assert.strictEqual(document.getElementById("mgy-convo-context-popover"), null, "Escape must close popover");

  // Re-open uses cached /gateway/status; outside pointerdown closes popover
  locBtn.click();
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(gwStatusCalls, 1, "/gateway/status must be cached");
  document.dispatchEvent({ type: "pointerdown", target: body });
  assert.strictEqual(document.getElementById("mgy-convo-context-popover"), null, "outside pointerdown must close popover");

  // Resize closes popover
  locBtn.click();
  await new Promise(r => setTimeout(r, 15));
  assert.ok(document.getElementById("mgy-convo-context-popover"));
  window.dispatchEvent({ type: "resize" });
  assert.strictEqual(document.getElementById("mgy-convo-context-popover"), null, "window resize must close popover");

  // 3. Branch popover: fetch branches, mark current checked/disabled, checkout other branch & update display
  branchBtn.click();
  await new Promise(r => setTimeout(r, 25));
  const brPop = document.getElementById("mgy-convo-context-popover");
  assert.ok(brPop && brPop.getAttribute("data-testid") === "mgy-convo-branch-popover", "branch popover must open");
  assert.strictEqual(gitBranchesCalls.length, 1);
  assert.strictEqual(gitBranchesCalls[0].cascadeId, "conv-git");
  const brOpts = brPop.querySelectorAll('[data-testid="mgy-convo-branch-option"]');
  assert.strictEqual(brOpts.length, 3);
  assert.strictEqual(brOpts[0].disabled, true, "current branch main must be disabled");
  assert.strictEqual(brOpts[0].querySelectorAll("svg").length, 2, "current branch must show branch + check SVGs");
  assert.strictEqual(brOpts[1].disabled, false);

  brOpts[1].click();
  await new Promise(r => setTimeout(r, 25));
  assert.strictEqual(gitCheckoutCalls.length, 1);
  assert.deepStrictEqual(gitCheckoutCalls[0], { cascadeId: "conv-git", branch: "feat/context-bar" });
  assert.strictEqual(branchBtn.textContent, "feat/context-bar", "branch trigger must update immediately after checkout");
  assert.strictEqual(document.getElementById("mgy-convo-context-popover"), null, "branch popover must close after checkout");

  // 4. Project popover: verifies AgySelect reuse when mounted, plus fallback path
  let agySelectOpenCalls = [];
  let agySelectOpen = false;
  window.AgySelect = {
    open(cfg) { agySelectOpenCalls.push(cfg); agySelectOpen = true; },
    isOpenFor() { return agySelectOpen; },
    close() { agySelectOpen = false; }
  };
  projBtn.click();
  await new Promise(r => setTimeout(r, 25));
  assert.ok(agySelectOpenCalls.length >= 1, "project popover must delegate directly to shared window.AgySelect.open");
  const lastSelCfg = agySelectOpenCalls[agySelectOpenCalls.length - 1];
  assert.strictEqual(lastSelCfg.searchable, true, "shared AgySelect project picker must enable searchable top bar");
  assert.ok(Array.isArray(lastSelCfg.footer) && lastSelCfg.footer.some(f => f.testId === "mgy-convo-project-new-option"), "shared AgySelect footer must expose 新建项目");
  assert.ok(lastSelCfg.footer.some(f => f.testId === "mgy-convo-project-outside-option"), "shared AgySelect footer must expose 移出项目");
  window.AgySelect.close();
  delete window.AgySelect;

  // Fallback path (when AgySelect is absent in minimal environments)
  projBtn.click();
  await new Promise(r => setTimeout(r, 25));
  const prjPop = document.getElementById("mgy-convo-context-popover");
  assert.ok(prjPop && prjPop.getAttribute("data-testid") === "mgy-convo-project-popover", "project popover must open");
  const prjOpts = prjPop.querySelectorAll('[data-testid="mgy-convo-project-option"]');
  assert.strictEqual(prjOpts.length, 2);
  assert.strictEqual(prjOpts[0].disabled, true, "current project must be disabled with checkmark");
  assert.strictEqual(prjOpts[0].querySelectorAll("svg").length, 2);
  assert.strictEqual(prjOpts[1].disabled, false);
  const newPrjOpt = prjPop.querySelector('[data-testid="mgy-convo-project-new-option"]');
  assert.ok(newPrjOpt, "new-project option must appear in composer project popover");
  let openedNewProjectOpts = null;
  window.__mgyOpenNewProjectModal = (opts) => { openedNewProjectOpts = opts; };
  newPrjOpt.click();
  assert.ok(openedNewProjectOpts && openedNewProjectOpts.cascadeId === "conv-git", "clicking new-project option must invoke __mgyOpenNewProjectModal");
  assert.strictEqual(document.getElementById("mgy-convo-context-popover"), null, "project popover must close when opening new-project modal");
  projBtn.click();
  await new Promise(r => setTimeout(r, 25));
  const prjPopAfterNew = document.getElementById("mgy-convo-context-popover");
  const prjOptsAfterNew = prjPopAfterNew.querySelectorAll('[data-testid="mgy-convo-project-option"]');
  assert.ok(prjPopAfterNew.querySelector('[data-testid="mgy-convo-project-outside-option"]'), "outside-of-project option must appear");

  const prevGitCalls = gitStatusCalls.length;
  prjOptsAfterNew[1].click();
  await new Promise(r => setTimeout(r, 40));
  assert.strictEqual(moveCalls.length, 1);
  assert.strictEqual(moveCalls[0].projectId, "proj-beta");
  assert.strictEqual(projBtn.textContent, "Beta Alias", "project button must immediately reflect moved project");
  assert.ok(gitStatusCalls.length > prevGitCalls, "git cache must be cleared and refreshed after moving project");
  assert.strictEqual(branchBtn.textContent, "develop", "branch must refresh to new project branch");

  // Move out to outside-of-project -> label becomes 无项目 and branch button hides
  projBtn.click();
  await new Promise(r => setTimeout(r, 25));
  const outBtn = document.getElementById("mgy-convo-context-popover").querySelector('[data-testid="mgy-convo-project-outside-option"]');
  assert.ok(outBtn, "outside option must exist");
  outBtn.click();
  await new Promise(r => setTimeout(r, 40));
  assert.strictEqual(projBtn.textContent, "无项目", "moving outside project must display 无项目");
  assert.strictEqual(branchBtn.classList.contains("mgy-ctx-hidden"), true, "non-git / outside project must hide branch trigger");
  assert.strictEqual(branchBtn.style.display, "none");

  // 5. Route switch to non-git conversation not in itemsMap -> closes popover, resolves Layer 3 breadcrumb, hides branch
  projBtn.click();
  await new Promise(r => setTimeout(r, 15));
  assert.ok(document.getElementById("mgy-convo-context-popover"));
  history.pushState({}, "", "/c/conv-nogit");
  await new Promise(r => setTimeout(r, 40));
  assert.strictEqual(document.getElementById("mgy-convo-context-popover"), null, "SPA route switch must close popover");
  assert.strictEqual(projBtn.textContent, "DocsSite", "Layer 3 breadcrumb fallback must resolve DocsSite");
  assert.strictEqual(branchBtn.classList.contains("mgy-ctx-hidden"), true, "non-git workspace must hide branch button");
  assert.strictEqual(branchBtn.style.display, "none");

  // 6. Switch back to "/" new conversation -> immediately unmount context bar
  history.pushState({}, "", "/");
  await new Promise(r => setTimeout(r, 30));
  assert.strictEqual(document.getElementById("mgy-convo-context-bar"), null, "must remove injected bar on / new conversation");

  // Switch back to /c/conv-git -> re-mount cleanly
  currentRepoState["conv-git"] = { hasRepo: true, branch: "main", branches: ["main"] };
  history.pushState({}, "", "/c/conv-git");
  await new Promise(r => setTimeout(r, 35));
  assert.ok(document.getElementById("mgy-convo-context-bar"), "must re-mount on /c/<id>");

  // 7. Native toolbar guards: any of the 3 native testids removes injected bar and prevents duplication
  for (const nativeTid of ["input-box-bottom-toolbar", "location-selector-trigger", "project-selector-trigger"]) {
    const nativeEl = document.createElement("div");
    nativeEl.setAttribute("data-testid", nativeTid);
    mainComposer.insertBefore(nativeEl, mainCard);
    observers.forEach(o => o.trigger([{ type: "childList", target: mainComposer, addedNodes: [nativeEl], removedNodes: [] }]));
    await new Promise(r => setTimeout(r, 20));
    assert.strictEqual(document.getElementById("mgy-convo-context-bar"), null, "must unmount when native " + nativeTid + " appears");
    nativeEl.remove();
    observers.forEach(o => o.trigger([{ type: "childList", target: mainComposer, addedNodes: [], removedNodes: [nativeEl] }]));
    await new Promise(r => setTimeout(r, 20));
    assert.ok(document.getElementById("mgy-convo-context-bar"), "must re-mount once native " + nativeTid + " disappears");
  }

  // 8. Archived prompt bar protection
  const archBanner = document.createElement("div");
  archBanner.setAttribute("data-testid", "archived-conversation-banner");
  mainComposer.insertBefore(archBanner, mainCard);
  observers.forEach(o => o.trigger([{ type: "childList", target: mainComposer, addedNodes: [archBanner], removedNodes: [] }]));
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(document.getElementById("mgy-convo-context-bar"), null, "must not mount on archived conversation banner");

  console.log("NODE_CONTEXT_BAR_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node context bar simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_CONTEXT_BAR_OK")) {
		t.Fatalf("unexpected context bar simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabAnGeSettingsAndGlobalRadiusInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangZh)

	harness := `
const assert = require("assert");

class FakeStyle {
  constructor() { this._vars = {}; }
  setProperty(k, v) { this._vars[k] = String(v); }
  getPropertyValue(k) { return this._vars[k] || ""; }
}

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.captureListeners = {};
    this.bubbleListeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = new FakeStyle();
    this._nodeValue = "";
    this.value = "";
    this.disabled = false;
    this.selected = false;
    this.scrollTop = 0;
  }
  get parentNode() { return this.parentElement; }
  get isConnected() { return docEl.contains(this); }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get nextSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.childNodes.indexOf(this);
    return idx >= 0 && idx + 1 < this.parentElement.childNodes.length ? this.parentElement.childNodes[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) child.parentElement.removeChild(child);
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) this.childNodes.splice(idx, 1);
    child.parentElement = null;
    return child;
  }
  remove() { if (this.parentElement) this.parentElement.removeChild(this); }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) child.parentElement.removeChild(child);
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn, capture) {
    const bag = capture ? this.captureListeners : this.bubbleListeners;
    (bag[ev] = bag[ev] || []).push(fn);
  }
  dispatchEvent(ev) {
    let stopped = false;
    const evt = Object.assign({
      preventDefault() {},
      stopPropagation() { stopped = true; },
      target: this
    }, ev);
    const chain = [];
    let cur = this;
    while (cur) { chain.unshift(cur); cur = cur.parentElement; }
    for (const n of chain) {
      if (stopped) break;
      (n.captureListeners[evt.type] || []).forEach(fn => fn(evt));
    }
    for (let i = chain.length - 1; i >= 0; i--) {
      if (stopped) break;
      (chain[i].bubbleListeners[evt.type] || []).forEach(fn => fn(evt));
    }
  }
  click() { this.dispatchEvent({ type: "click", target: this }); }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrEq = /^([a-z0-9]*)\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrEq) {
        if (attrEq[1] && this.tagName !== attrEq[1].toUpperCase()) return false;
        return this.getAttribute(attrEq[2]) === (attrEq[3] ?? attrEq[4]);
      }
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur.nodeType === 1 && cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition() { return 4; }
}

const store = {
  // Pre-seed localStorage with 24px to verify zero-flicker synchronous init before GET /gateway/ui-prefs completes
  "mgy_ui_prefs_v1": JSON.stringify({ version: 1, completedTaskDismissMinutes: 30, globalCornerRadius: 24, updatedAt: 1000 })
};
global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

// Mock sidecar iframe to verify real-time postMessage radius broadcasts
const iframeMessages = [];
const sidecarFrame = new FakeNode(1, "iframe");
sidecarFrame.contentWindow = {
  postMessage: (msg, origin) => { iframeMessages.push({ msg, origin }); }
};
body.appendChild(sidecarFrame);

const docListeners = {};
const winListeners = {};
const observers = [];

global.Node = { DOCUMENT_POSITION_FOLLOWING: 4, DOCUMENT_POSITION_CONTAINS: 8, DOCUMENT_POSITION_CONTAINED_BY: 16 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; observers.push(this); }
  observe() {}
  trigger(muts) { this.cb(muts); }
};
global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "AnGe-Gravity",
  cookie: "csrfToken=tok-settings",
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  createElementNS: (_ns, tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  createTreeWalker: () => ({ nextNode: () => null }),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: (ev, fn) => { (docListeners[ev] = docListeners[ev] || []).push(fn); },
  dispatchEvent: (ev) => { (docListeners[ev.type] || []).forEach(fn => fn(ev)); }
};
global.location = {
  protocol: "http:",
  host: "127.0.0.1:8080",
  origin: "http://127.0.0.1:8080",
  pathname: "/",
  assign: (u) => { global.location.pathname = u; }
};
global.history = { pushState: () => {}, replaceState: () => {} };

let serverPrefs = { version: 1, completedTaskDismissMinutes: 30, globalCornerRadius: 18, updatedAt: 2000 };
const putCalls = [];
let getPrefsCalls = 0;

global.fetch = async (url, init) => {
  const u = String(url);
  if (u === "/gateway/ui-prefs") {
    const method = (init && init.method) || "GET";
    if (method === "GET") {
      getPrefsCalls++;
      return { ok: true, status: 200, json: async () => Object.assign({}, serverPrefs) };
    }
    if (method === "PUT") {
      const bodyObj = JSON.parse(init.body || "{}");
      putCalls.push(bodyObj);
      if (typeof bodyObj.completedTaskDismissMinutes === "number") {
        serverPrefs.completedTaskDismissMinutes = bodyObj.completedTaskDismissMinutes;
      }
      if (typeof bodyObj.globalCornerRadius === "number") {
        serverPrefs.globalCornerRadius = bodyObj.globalCornerRadius;
      }
      if (typeof bodyObj.sendMessageShortcut === "string") {
        serverPrefs.sendMessageShortcut = bodyObj.sendMessageShortcut;
      }
      serverPrefs.updatedAt += 100;
      return { ok: true, status: 200, json: async () => Object.assign({}, serverPrefs) };
    }
  }
  if (u.includes("GetAllCascadeTrajectories")) {
    return { ok: true, status: 200, json: async () => ({ trajectorySummaries: {} }) };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};

let lastWs = null;
class FakeWebSocket {
  constructor(url) { this.url = url; this.readyState = 1; lastWs = this; }
  close() { this.readyState = 3; }
}
FakeWebSocket.OPEN = 1;
FakeWebSocket.CONNECTING = 0;
global.WebSocket = FakeWebSocket;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok-settings" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(255, 255, 255)" });
global.window.addEventListener = (ev, fn) => { (winListeners[ev] = winListeners[ev] || []).push(fn); };
global.window.dispatchEvent = (ev) => { (winListeners[ev.type] || []).forEach(fn => fn(ev)); };
global.setInterval = () => 1;

` + js + `

// Synchronous check BEFORE any async fetch settles: must already apply cached 24px radius (zero flicker)
assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-base"), "24px", "sync zero-flicker base radius must be 24px");
assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "24px", "sync zero-flicker field radius must be 24px");
assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-card"), "25px", "sync zero-flicker card radius must be 25px");
assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-panel"), "27px", "sync zero-flicker panel radius must be 27px");
assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-micro"), "8px", "sync zero-flicker micro radius must be 8px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-xs"), "8px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-sm"), "8px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-md"), "24px");
assert.strictEqual(docEl.style.getPropertyValue("--radius"), "24px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-lg"), "25px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-xl"), "25px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-2xl"), "27px");
assert.strictEqual(docEl.style.getPropertyValue("--radius-3xl"), "27px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-border-radius-xs"), "8px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-border-radius-md"), "24px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-action-button-border-radius"), "24px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-nav-button-border-radius"), "24px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-border-radius-lg"), "25px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-comment-border-radius"), "25px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-toolbar-border-radius"), "25px");
assert.strictEqual(docEl.style.getPropertyValue("--sdk-sidebar-border-radius"), "25px");
assert.ok(iframeMessages.length >= 1, "must postMessage initial radius to sidecar iframes");
assert.deepStrictEqual(iframeMessages[iframeMessages.length - 1], { msg: { type: "mgy:ui-prefs", globalCornerRadius: 24 }, origin: "*" });
const radiusStyle = document.getElementById("mgy-global-radius-style");
assert.ok(radiusStyle && radiusStyle.textContent.includes(":not(.rounded-full)"), "global radius style must keep dot-level exclusions");
assert.ok(radiusStyle.textContent.includes("button.rounded-full:not([role='radio'])"), "interactive rounded-full buttons must align with --agy-radius-field");
assert.ok(radiusStyle.textContent.includes("[data-testid='send-button']"), "composer send/stop button must align with --agy-radius-field");
assert.ok(radiusStyle.textContent.includes("html body[data-agy-theme] .surface-composer"), "must override high-specificity .surface-composer");
assert.ok(radiusStyle.textContent.includes("html body[data-agy-theme] .surface-composer > .surface-composer-card"), "must override .surface-composer-card");
assert.ok(radiusStyle.textContent.includes("div.flex-1.min-h-0.flex.flex-col[style*='border-radius']"), "must override inline border-radius workspace frame");
assert.ok(radiusStyle.textContent.includes("--agy-radius-shell"), "must apply concentric --agy-radius-shell on outer workspace frame");
assert.ok(radiusStyle.textContent.includes("var(--agy-radius-shell, 29px) 0 0 var(--agy-radius-shell, 29px)"), "must flatten split seam to 0px on left pane when aux split open");
assert.ok(radiusStyle.textContent.includes("0 var(--agy-radius-shell, 29px) var(--agy-radius-shell, 29px) 0"), "must flatten split seam to 0px on right pane when aux split open");
assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-shell"), "36px", "shell radius at 24px base must strictly exceed panel radius (27px)");
assert.ok(radiusStyle.textContent.includes(".rounded-\\[22px\\]"), "must override Tailwind arbitrary radius classes");
assert.ok(radiusStyle.textContent.includes("[data-testid='step-plan-chip']"), "must override step-plan-chip");

(async () => {
  await new Promise(r => setTimeout(r, 30));

  // 1. Startup GET /gateway/ui-prefs synced authoritative server default (18px)
  assert.ok(getPrefsCalls >= 1, "must fetch GET /gateway/ui-prefs on boot");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "18px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-card"), "19px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-panel"), "21px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-micro"), "8px");

  // 2. Mount simulated Antigravity Settings modal dialog
  const dialog = new FakeNode(1, "div");
  dialog.setAttribute("role", "dialog");
  dialog.className = "flex rounded-2xl";

  const settingsSidebar = new FakeNode(1, "div");
  settingsSidebar.setAttribute("data-testid", "settings-sidebar");
  const searchInput = new FakeNode(1, "input");
  searchInput.setAttribute("placeholder", "Search settings");
  settingsSidebar.appendChild(searchInput);

  const navList = new FakeNode(1, "div");
  const navItems = ["General", "Appearance", "Shortcuts", "Notifications", "Models", "Browser"];
  const navBtnMap = {};
  let browserRowWrap = null;
  for (const name of navItems) {
    const rowWrap = new FakeNode(1, "div");
    rowWrap.className = "relative group/nav-item mx-2";
    const btn = new FakeNode(1, "button");
    btn.setAttribute("data-testid", "settings-nav-item-" + name);
    btn.className = name === "Browser"
      ? "flex items-center gap-1.5 w-full px-2 py-1 rounded-lg cursor-pointer border-none text-left transition-all outline-none bg-sidebar-secondary font-medium"
      : "flex items-center gap-1.5 w-full px-2 py-1 rounded-lg cursor-pointer border-none text-left transition-all outline-none hover:bg-sidebar-muted";
    const sp = new FakeNode(1, "span");
    sp.textContent = name;
    btn.appendChild(sp);
    rowWrap.appendChild(btn);
    navList.appendChild(rowWrap);
    navBtnMap[name] = btn;
    if (name === "Browser") browserRowWrap = rowWrap;
  }

  const projectsGroupHead = new FakeNode(1, "div");
  projectsGroupHead.textContent = "Projects";
  navList.appendChild(projectsGroupHead);
  settingsSidebar.appendChild(navList);

  const rightPane = new FakeNode(1, "div");
  rightPane.className = "grow w-full overflow-y-auto";
  const closeBtn = new FakeNode(1, "button");
  closeBtn.setAttribute("aria-label", "Close");
  rightPane.appendChild(closeBtn);
  const nativeBrowserContent = new FakeNode(1, "div");
  nativeBrowserContent.className = "max-w-[720px]";
  nativeBrowserContent.style.display = "block";
  nativeBrowserContent.textContent = "Browser Subagent native content";
  rightPane.appendChild(nativeBrowserContent);

  dialog.appendChild(settingsSidebar);
  dialog.appendChild(rightPane);
  body.appendChild(dialog);

  observers.forEach(o => o.trigger([{ type: "childList", target: body, addedNodes: [dialog], removedNodes: [] }]));
  await new Promise(r => setTimeout(r, 25));

  // 3. Verify sidebar localization without touching data-testid
  assert.strictEqual(searchInput.getAttribute("placeholder"), "搜索设置", "settings search placeholder must localize");
  assert.strictEqual(navBtnMap.General.textContent, "常规");
  assert.strictEqual(navBtnMap.Browser.textContent, "浏览器");
  assert.strictEqual(navBtnMap.Browser.getAttribute("data-testid"), "settings-nav-item-Browser", "data-testid must remain unchanged");
  assert.strictEqual(projectsGroupHead.textContent, "项目", "Projects section title must localize");

  // 4. Native settings sidebar no longer injects a duplicate AnGe-Gravity nav item (moved into Unified Control Center)
  const angeBtn = settingsSidebar.querySelector('[data-testid="settings-nav-item-ange-gravity"]');
  assert.strictEqual(angeBtn, null, "settings-nav-item-ange-gravity must not be injected into native settings sidebar");

  // 5. Mount AnGe-Gravity settings inside Unified Control Center container via __mgyMountAngeSettingsTab
  assert.strictEqual(typeof window.__mgyMountAngeSettingsTab, "function", "__mgyMountAngeSettingsTab must be exposed");
  assert.strictEqual(typeof window.__mgyUnmountAngeSettingsTab, "function", "__mgyUnmountAngeSettingsTab must be exposed");
  const controlCenterMount = new FakeNode(1, "div");
  controlCenterMount.id = "mgy-sc-ange-mount";
  body.appendChild(controlCenterMount);
  window.__mgyMountAngeSettingsTab(controlCenterMount);
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(nativeBrowserContent.style.display, "block", "native settings content must remain untouched");

  const panel = document.getElementById("mgy-ange-settings-panel");
  assert.ok(panel && panel.parentElement === controlCenterMount, "#mgy-ange-settings-panel must mount in Unified Control Center container");
  assert.strictEqual(panel.classList.contains("is-embedded"), true, "mounted panel must carry is-embedded class");
  const summary = panel.querySelector('[data-testid="mgy-ange-radius-summary"]');
  const resetBtn = panel.querySelector('[data-testid="mgy-ange-radius-reset"]');
  assert.strictEqual(summary.textContent, "控件 18px · 卡片 19px · 面板 21px");
  assert.strictEqual(resetBtn.style.display, "none", "reset button must stay hidden at default 18px");

  // 6. Test presets 12 / 24, input 0 (right angle), stepper +, and Reset default -> PUT /gateway/ui-prefs
  panel.querySelector('[data-testid="mgy-ange-radius-preset-12"]').click();
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "12px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-card"), "13px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-panel"), "15px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-micro"), "5px");
  assert.strictEqual(summary.textContent, "控件 12px · 卡片 13px · 面板 15px");
  assert.strictEqual(resetBtn.style.display, "", "reset button must appear when non-default");
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { globalCornerRadius: 12 });

  panel.querySelector('[data-testid="mgy-ange-radius-preset-24"]').click();
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "24px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-card"), "25px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-panel"), "27px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-micro"), "8px");
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { globalCornerRadius: 24 });

  const radiusInput = panel.querySelector('[data-testid="mgy-ange-radius-input"]');
  radiusInput.value = "0";
  radiusInput.dispatchEvent({ type: "change" });
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-base"), "0px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "0px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-card"), "0px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-panel"), "0px");
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-micro"), "0px");
  assert.strictEqual(docEl.style.getPropertyValue("--radius-2xl"), "0px");
  assert.strictEqual(docEl.style.getPropertyValue("--sdk-border-radius-lg"), "0px");
  assert.strictEqual(summary.textContent, "控件 0px · 卡片 0px · 面板 0px");
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { globalCornerRadius: 0 });
  assert.deepStrictEqual(iframeMessages[iframeMessages.length - 1], { msg: { type: "mgy:ui-prefs", globalCornerRadius: 0 }, origin: "*" });

  // Dynamically mounted sidecar iframe must immediately receive current radius via postMessage
  const lateFrameMessages = [];
  const lateFrame = new FakeNode(1, "iframe");
  lateFrame.contentWindow = { postMessage: (msg, origin) => { lateFrameMessages.push({ msg, origin }); } };
  body.appendChild(lateFrame);
  observers.forEach(o => o.trigger([{ type: "childList", target: body, addedNodes: [lateFrame], removedNodes: [] }]));
  assert.deepStrictEqual(lateFrameMessages[lateFrameMessages.length - 1], { msg: { type: "mgy:ui-prefs", globalCornerRadius: 0 }, origin: "*" });

  panel.querySelector('[data-testid="mgy-ange-radius-inc"]').click();
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "1px", "stepper must update radius locally with 0ms latency");
  await new Promise(r => setTimeout(r, 240));
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { globalCornerRadius: 1 }, "stepper must sync PUT /gateway/ui-prefs after debounce");

  resetBtn.click();
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "18px");
  assert.strictEqual(resetBtn.style.display, "none", "reset button hides again at 18px");
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { globalCornerRadius: 18 });

  // 6b. Custom Onyx dismiss retention dropdown: ZERO native <select>, opens role=listbox popover, supports selection & Escape/outside close
  assert.strictEqual(panel.querySelectorAll("select").length, 0, "AnGe-Gravity settings must contain zero native <select> elements");
  const dismissTrigger = panel.querySelector('[data-testid="mgy-ange-dismiss-trigger"]');
  assert.ok(dismissTrigger && dismissTrigger.tagName === "BUTTON", "dismiss control must be a custom Onyx button trigger");
  assert.strictEqual(dismissTrigger.getAttribute("data-mgy-dismiss-value"), "30");
  assert.ok(dismissTrigger.textContent.includes("30 分钟"), "trigger must show current retention label");

  dismissTrigger.click();
  const dismissPop = document.getElementById("mgy-ange-dismiss-popover");
  assert.ok(dismissPop && dismissPop.getAttribute("role") === "listbox", "clicking trigger must open role=listbox popover");
  assert.strictEqual(dismissTrigger.getAttribute("aria-expanded"), "true");
  const dismissOpts = dismissPop.querySelectorAll('[data-testid="mgy-ange-dismiss-option"]');
  assert.strictEqual(dismissOpts.length, 8, "must display all 8 retention options");
  const selectedOpt = dismissOpts.find(o => o.getAttribute("aria-selected") === "true");
  assert.ok(selectedOpt && selectedOpt.getAttribute("data-value") === "30", "30m option must be marked aria-selected");
  assert.strictEqual(selectedOpt.querySelectorAll("svg").length, 1, "selected option must render checkmark SVG");

  // Select 15 minutes -> closes popover, updates trigger label, PUTs /gateway/ui-prefs
  const opt15 = dismissOpts.find(o => o.getAttribute("data-value") === "15");
  opt15.click();
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(document.getElementById("mgy-ange-dismiss-popover"), null, "selecting option must close popover");
  assert.strictEqual(dismissTrigger.getAttribute("data-mgy-dismiss-value"), "15");
  assert.ok(dismissTrigger.textContent.includes("15 分钟"));
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { completedTaskDismissMinutes: 15 });

  // Open again and close via Escape & outside click
  dismissTrigger.click();
  assert.ok(document.getElementById("mgy-ange-dismiss-popover"));
  document.dispatchEvent({ type: "keydown", key: "Escape", stopPropagation() {} });
  assert.strictEqual(document.getElementById("mgy-ange-dismiss-popover"), null, "Escape must close dismiss popover");

  dismissTrigger.click();
  assert.ok(document.getElementById("mgy-ange-dismiss-popover"));
  document.dispatchEvent({ type: "pointerdown", target: body });
  assert.strictEqual(document.getElementById("mgy-ange-dismiss-popover"), null, "outside click must close dismiss popover");

  // 6b. Native sendMessageShortcut localStorage bridge -> PUT /gateway/ui-prefs
  localStorage.setItem("sendMessageShortcut", "modEnter");
  await new Promise(r => setTimeout(r, 20));
  assert.deepStrictEqual(putCalls[putCalls.length - 1], { sendMessageShortcut: "modEnter" }, "native localStorage sendMessageShortcut change must sync to gateway");
  assert.strictEqual(serverPrefs.sendMessageShortcut, "modEnter");

  // 7. Cross-device WS push with newer uiPrefsUpdatedAt automatically refreshes radius, custom trigger & native sendMessageShortcut
  const dispatchedStorageEvents = [];
  window.dispatchEvent = (ev) => {
    if (ev && ev.type === "storage") dispatchedStorageEvents.push(ev);
    (winListeners[ev.type] || []).forEach(fn => fn(ev));
  };
  serverPrefs = { version: 1, completedTaskDismissMinutes: 60, globalCornerRadius: 24, sendMessageShortcut: "enter", updatedAt: serverPrefs.updatedAt + 500 };
  lastWs.onmessage({ data: JSON.stringify({ type: "beat", rev: 5, uiPrefsUpdatedAt: serverPrefs.updatedAt }) });
  await new Promise(r => setTimeout(r, 30));
  assert.strictEqual(docEl.style.getPropertyValue("--agy-radius-field"), "24px", "WS beat with newer uiPrefsUpdatedAt must sync radius");
  assert.strictEqual(dismissTrigger.getAttribute("data-mgy-dismiss-value"), "60", "WS sync must update custom dismiss trigger value");
  assert.ok(dismissTrigger.textContent.includes("1 小时"), "WS sync must update custom dismiss trigger label");
  assert.strictEqual(localStorage.getItem("sendMessageShortcut"), "enter", "WS sync must update native localStorage sendMessageShortcut");
  assert.ok(dispatchedStorageEvents.some(e => e.key === "sendMessageShortcut" && e.newValue === "enter"), "WS sync must notify native storage listeners");

  // 8. Unmount via __mgyUnmountAngeSettingsTab -> removes panel and closes popover cleanly
  window.__mgyUnmountAngeSettingsTab();
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(document.getElementById("mgy-ange-settings-panel"), null, "AnGe-Gravity panel must unmount cleanly");
  assert.strictEqual(document.getElementById("mgy-ange-dismiss-popover"), null, "unmount must close dismiss popover");

  // 9. Re-mount and remove container -> sync cleans up internal state
  window.__mgyMountAngeSettingsTab(controlCenterMount);
  assert.ok(document.getElementById("mgy-ange-settings-panel"));
  controlCenterMount.remove();
  observers.forEach(o => o.trigger([{ type: "childList", target: body, addedNodes: [], removedNodes: [controlCenterMount] }]));
  await new Promise(r => setTimeout(r, 20));
  assert.strictEqual(document.getElementById("mgy-ange-settings-panel"), null, "removing control center container must clean up panel");

  console.log("NODE_ANGE_SETTINGS_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node AnGe settings simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_ANGE_SETTINGS_OK")) {
		t.Fatalf("unexpected AnGe settings simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabCompletedDelayedDismissalInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangZh)

	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = { setProperty() {}, getPropertyValue() { return ""; } };
    this._nodeValue = "";
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  click() { (this.listeners.click || []).forEach(fn => fn({ target: this })); }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrEq = /^\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/.exec(s);
      if (attrEq) return this.getAttribute(attrEq[1]) === (attrEq[2] ?? attrEq[3]);
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) { if (cur.nodeType === 1 && cur.matches(sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition() { return 4; }
}

// Controllable clock so we can deterministically test 30m auto-expiry and -1 never-dismiss
let fakeNow = 1733200000000;
const origDateNow = Date.now;
Date.now = () => fakeNow;

const store = { "mgy_desktop_sidebar_tab": "tasks" };
global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

const sidebar = new FakeNode(1, "aside");
sidebar.className = "bg-sidebar";
body.appendChild(sidebar);
const nav = new FakeNode(1, "nav");
const extBtn = new FakeNode(1, "button");
extBtn.textContent = "扩展与技能";
nav.appendChild(extBtn);
sidebar.appendChild(nav);
const projSec = new FakeNode(1, "div");
const projLbl = new FakeNode(1, "span");
projLbl.textContent = "项目";
projSec.appendChild(projLbl);
sidebar.appendChild(projSec);

global.Node = { DOCUMENT_POSITION_FOLLOWING: 4 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.PopStateEvent = class PopStateEvent { constructor(type, init) { this.type = type; this.state = init && init.state; } };
global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "AnGe-Gravity",
  cookie: "csrfToken=tok-ret",
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: () => {},
  createTreeWalker: () => ({ nextNode: () => null })
};
global.location = {
  protocol: "http:",
  host: "127.0.0.1:8080",
  origin: "http://127.0.0.1:8080",
  pathname: "/",
  assign: (u) => { global.location.pathname = u; }
};
global.history = {
  pushState: (_s, _u, url) => { global.location.pathname = url; },
  replaceState: (_s, _u, url) => { global.location.pathname = url; }
};

const MIN = 60 * 1000;
const DAY = 24 * 60 * MIN;
let serverPrefs = { version: 1, completedTaskDismissMinutes: 30, globalCornerRadius: 18, updatedAt: 1000 };
let summaries = {
  "unread-1": {
    summary: "新完成任务",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 5 * MIN).toISOString(),
    annotations: { lastUserViewTime: new Date(fakeNow - 20 * MIN).toISOString() }
  },
  "recent-read-10m": {
    summary: "10分钟前刚看过",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 15 * MIN).toISOString(),
    annotations: { lastUserViewTime: new Date(fakeNow - 10 * MIN).toISOString() }
  },
  "expired-read-35m": {
    summary: "35分钟前已看过",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 40 * MIN).toISOString(),
    annotations: { lastUserViewTime: new Date(fakeNow - 35 * MIN).toISOString() }
  },
  "old-proj-chat": {
    summary: "三天前的历史旧对话",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 3 * DAY).toISOString(),
    annotations: { lastUserViewTime: new Date(fakeNow - 1 * MIN).toISOString() }
  },
  "old-unread-clicked": {
    summary: "三天前手工标未读",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 3 * DAY).toISOString(),
    annotations: { markedAsUnread: true, lastUserViewTime: new Date(fakeNow - 3 * DAY + 5 * MIN).toISOString() }
  },
  "archived-recent": {
    summary: "已归档近期任务",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 5 * MIN).toISOString(),
    annotations: { archived: true, lastUserViewTime: new Date(fakeNow - 2 * MIN).toISOString() }
  }
};

global.fetch = async (url, init) => {
  const u = String(url);
  if (u === "/gateway/ui-prefs") {
    return { ok: true, status: 200, json: async () => Object.assign({}, serverPrefs) };
  }
  if (u.includes("UpdateConversationAnnotations")) {
    const bodyObj = JSON.parse((init && init.body) || "{}");
    for (const cid of (bodyObj.cascadeIds || [])) {
      if (summaries[cid]) {
        summaries[cid].annotations = Object.assign({}, summaries[cid].annotations || {}, bodyObj.annotations || {});
      }
    }
    return { ok: true, status: 200, json: async () => ({}) };
  }
  if (u.includes("GetAllCascadeTrajectories")) {
    return { ok: true, status: 200, json: async () => ({ trajectorySummaries: JSON.parse(JSON.stringify(summaries)) }) };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};

let lastWs = null;
class FakeWebSocket {
  constructor(url) { this.url = url; this.readyState = 1; lastWs = this; }
  close() { this.readyState = 3; }
}
FakeWebSocket.OPEN = 1;
FakeWebSocket.CONNECTING = 0;
global.WebSocket = FakeWebSocket;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok-ret" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(250, 250, 250)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};

const intervalCallbacks = [];
global.setInterval = (fn, ms) => { intervalCallbacks.push({ fn, ms }); return intervalCallbacks.length; };

` + js + `

(async () => {
  await new Promise(r => setTimeout(r, 30));

  const panel = document.getElementById("mgy-desktop-tasks-panel");
  const getCompletedRows = () => {
    const secs = panel.querySelectorAll(".mgy-task-section");
    return secs.length > 0 ? secs[secs.length - 1].querySelectorAll(".mgy-task-row") : [];
  };
  const getBadge = () => document.getElementById("mgy-desktop-tasks-tab-count").textContent;

  // 1. Initial under default 30m:
  //    Should include: unread-1 (unread dot), recent-read-10m (read, no dot), old-unread-clicked (unread dot)
  //    Should exclude: expired-read-35m (>30m), old-proj-chat (old), archived-recent (archived)
  let rows = getCompletedRows();
  assert.deepStrictEqual(rows.map(r => r.getAttribute("data-mgy-task-id")), ["unread-1", "recent-read-10m", "old-unread-clicked"]);
  assert.strictEqual(getBadge(), "3", "tab badge count must equal visible count 3");
  assert.ok(rows[0].querySelector(".mgy-dot-unread"), "unread-1 has blue dot");
  assert.strictEqual(rows[1].querySelector(".mgy-dot-unread"), null, "recent-read-10m has no blue dot");
  assert.strictEqual(rows[1].classList.contains("is-read"), true);
  assert.ok(rows[2].querySelector(".mgy-dot-unread"), "old-unread-clicked has blue dot");

  // 2. Open old-proj-chat (3 days old) via Projects tree route -> MUST NOT sneak into Completed
  history.pushState({}, "", "/c/old-proj-chat");
  await new Promise(r => setTimeout(r, 20));
  rows = getCompletedRows();
  assert.deepStrictEqual(rows.map(r => r.getAttribute("data-mgy-task-id")), ["unread-1", "recent-read-10m", "old-unread-clicked"], "opening 3-day-old conversation from project tree must not enter Completed");

  // 3. Click unread-1 & old-unread-clicked inside Completed -> stay retained without blue dot
  rows[0].click();
  rows = getCompletedRows();
  assert.deepStrictEqual(rows.map(r => r.getAttribute("data-mgy-task-id")), ["unread-1", "recent-read-10m", "old-unread-clicked"]);
  assert.strictEqual(rows[0].querySelector(".mgy-dot-unread"), null, "clicked unread-1 drops blue dot");
  assert.strictEqual(rows[0].getAttribute("data-mgy-task-unread"), "0");

  rows[2].click();
  rows = getCompletedRows();
  assert.deepStrictEqual(rows.map(r => r.getAttribute("data-mgy-task-id")), ["unread-1", "recent-read-10m", "old-unread-clicked"], "old-unread-clicked clicked inside Completed stays via locallyClickedCompletedAt");
  assert.strictEqual(rows[2].querySelector(".mgy-dot-unread"), null, "old-unread-clicked drops blue dot");

  // 4. Advance clock by 21 minutes -> recent-read-10m (now 31m since view) auto-dismisses via periodic timer; unread-1 & old-unread-clicked (21m < 30m) stay
  const relTimer = intervalCallbacks.find(t => t.ms === 20000);
  assert.ok(relTimer, "must register 20s periodic expiry check timer");
  fakeNow += 21 * MIN;
  relTimer.fn();
  rows = getCompletedRows();
  assert.deepStrictEqual(rows.map(r => r.getAttribute("data-mgy-task-id")), ["unread-1", "old-unread-clicked"]);
  assert.strictEqual(getBadge(), "2");

  // 5. Advance clock another 10 minutes (31m total since click) -> remaining read tasks auto-dismiss completely
  fakeNow += 10 * MIN;
  relTimer.fn();
  assert.strictEqual(getCompletedRows().length, 0, "all expired read tasks must auto-dismiss after 30m");
  assert.strictEqual(getBadge(), "");

  // 6. Switch to dismissMinutes = 0 via WS uiPrefs sync -> clicking a new unread task immediately removes it
  summaries["unread-zero"] = {
    summary: "零分钟测试",
    workspaceName: "MultiGravity",
    status: "CASCADE_RUN_STATUS_IDLE",
    lastModifiedTime: new Date(fakeNow - 1 * MIN).toISOString(),
    annotations: { lastUserViewTime: new Date(fakeNow - 10 * MIN).toISOString() }
  };
  serverPrefs = { version: 1, completedTaskDismissMinutes: 0, globalCornerRadius: 18, updatedAt: 2000 };
  lastWs.onmessage({ data: JSON.stringify({ type: "changed", rev: 10, uiPrefsUpdatedAt: 2000 }) });
  await new Promise(r => setTimeout(r, 380));
  rows = getCompletedRows();
  assert.deepStrictEqual(rows.map(r => r.getAttribute("data-mgy-task-id")), ["unread-zero"]);
  rows[0].click();
  assert.strictEqual(getCompletedRows().length, 0, "dismissMinutes=0 must immediately dismiss clicked completed task");
  assert.strictEqual(getBadge(), "");

  // 7. Switch to dismissMinutes = -1 (never auto-dismiss) & advance clock 10 hours:
  //    recent completions stay forever (no blue dot), archived & old-proj-chat remain excluded
  serverPrefs = { version: 1, completedTaskDismissMinutes: -1, globalCornerRadius: 18, updatedAt: 3000 };
  lastWs.onmessage({ data: JSON.stringify({ type: "beat", rev: 11, uiPrefsUpdatedAt: 3000 }) });
  await new Promise(r => setTimeout(r, 40));
  fakeNow += 10 * 60 * MIN;
  relTimer.fn();
  rows = getCompletedRows();
  const keptIds = rows.map(r => r.getAttribute("data-mgy-task-id"));
  assert.ok(keptIds.includes("unread-zero") && keptIds.includes("unread-1") && keptIds.includes("recent-read-10m"), "dismissMinutes=-1 must keep recent completed tasks even after 10h");
  assert.strictEqual(keptIds.includes("old-proj-chat"), false, "old conversation from project tree must never enter Completed even under -1");
  assert.strictEqual(keptIds.includes("archived-recent"), false, "archived conversation must never enter Completed even under -1");
  for (const r of rows) {
    assert.strictEqual(r.querySelector(".mgy-dot-unread"), null, "read retained tasks under -1 must not show blue dot");
  }

  Date.now = origDateNow;
  console.log("NODE_DELAYED_DISMISS_OK");
  process.exit(0);
})().catch(err => {
  Date.now = origDateNow;
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node delayed dismissal simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_DELAYED_DISMISS_OK")) {
		t.Fatalf("unexpected delayed dismissal simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabExactSortingAndProjectPulseInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopTasksTabJS(i18n.LangZh)

	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
    this.style = { setProperty() {}, getPropertyValue() { return ""; } };
    this._nodeValue = "";
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  click() { (this.listeners.click || []).forEach(fn => fn({ target: this })); }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrPrefix = /^([a-z0-9]*)\[([^=\]]+)\^=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrPrefix) {
        if (attrPrefix[1] && this.tagName !== attrPrefix[1].toUpperCase()) return false;
        const val = this.getAttribute(attrPrefix[2]) || "";
        return val.startsWith(attrPrefix[3] ?? attrPrefix[4]);
      }
      const attrEq = /^([a-z0-9]*)\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrEq) {
        if (attrEq[1] && this.tagName !== attrEq[1].toUpperCase()) return false;
        return this.getAttribute(attrEq[2]) === (attrEq[3] ?? attrEq[4]);
      }
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) { if (cur.nodeType === 1 && cur.matches(sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition() { return 4; }
}

const store = { "mgy_desktop_sidebar_tab": "tasks" };
global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

const sidebar = new FakeNode(1, "aside");
sidebar.className = "bg-sidebar";
body.appendChild(sidebar);

const nav = new FakeNode(1, "nav");
const extBtn = new FakeNode(1, "button");
extBtn.textContent = "扩展与技能";
nav.appendChild(extBtn);
sidebar.appendChild(nav);

const scrollList = new FakeNode(1, "div");
scrollList.setAttribute("data-testid", "conversation-list-sidebar");

// Project A (Expanded): 1 running row + 1 idle row
const projASec = new FakeNode(1, "div");
projASec.setAttribute("data-sidebar-section-drop-id", "proj-a");
const projABtn = new FakeNode(1, "button");
projABtn.setAttribute("data-testid", "project-header");
projABtn.setAttribute("data-project-label", "AlphaProj");
projABtn.setAttribute("data-project-icon", "folder");
projABtn.appendChild(new FakeNode(1, "svg"));
projASec.appendChild(projABtn);

const rowRunA = new FakeNode(1, "div");
rowRunA.setAttribute("data-testid", "conversation-row-sidebar");
rowRunA.setAttribute("data-cascade-id", "ip-newest-input");
projASec.appendChild(rowRunA);

const rowIdleA = new FakeNode(1, "div");
rowIdleA.setAttribute("data-testid", "conversation-row-sidebar");
rowIdleA.setAttribute("data-cascade-id", "done-newest-comp");
projASec.appendChild(rowIdleA);
scrollList.appendChild(projASec);

// Project B (Collapsed): 0 conversation rows in DOM, but has running task in itemsMap
const projBSec = new FakeNode(1, "div");
projBSec.setAttribute("data-sidebar-section-drop-id", "proj-b");
const projBBtn = new FakeNode(1, "button");
projBBtn.setAttribute("data-testid", "project-header");
projBBtn.setAttribute("data-project-label", "BetaCollapsed");
projBBtn.setAttribute("data-project-icon", "folder");
projBBtn.appendChild(new FakeNode(1, "svg"));
projBSec.appendChild(projBBtn);
scrollList.appendChild(projBSec);

// Project C (Idle): no running tasks
const projCSec = new FakeNode(1, "div");
projCSec.setAttribute("data-sidebar-section-drop-id", "proj-c");
const projCBtn = new FakeNode(1, "button");
projCBtn.setAttribute("data-testid", "project-header");
projCBtn.setAttribute("data-project-label", "GammaIdle");
projCBtn.setAttribute("data-project-icon", "folder");
projCBtn.appendChild(new FakeNode(1, "svg"));
projCSec.appendChild(projCBtn);
scrollList.appendChild(projCSec);

sidebar.appendChild(scrollList);

const observers = [];
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; observers.push(this); }
  observe() {}
  trigger(muts) { this.cb(muts); }
};
global.Node = { DOCUMENT_POSITION_FOLLOWING: 4 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.PopStateEvent = class PopStateEvent { constructor(type, init) { this.type = type; this.state = init && init.state; } };
global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "AnGe-Gravity",
  cookie: "csrfToken=tok-sort",
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  createElementNS: (_ns, tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = String(t); return n; },
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: () => {},
  createTreeWalker: () => ({ nextNode: () => null })
};
global.location = {
  protocol: "http:",
  host: "127.0.0.1:8080",
  origin: "http://127.0.0.1:8080",
  pathname: "/",
  assign: (u) => { global.location.pathname = u; }
};
global.history = { pushState: () => {}, replaceState: () => {} };

const now = Date.now();
const MIN = 60 * 1000;
let summaries = {
  // In Progress tasks:
  // 1. ip-newest-input: newest lastUserInputTime (1m ago), even though lastModifiedTime is 10m ago
  "ip-newest-input": {
    summary: "最新用户提交任务",
    workspaceName: "AlphaProj",
    status: "CASCADE_RUN_STATUS_RUNNING",
    lastUserInputTime: new Date(now - 1 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 10 * MIN).toISOString(),
    trajectoryMetadata: { projectId: "proj-a" }
  },
  // 2. ip-tie-higher-mod & ip-tie-lower-mod: same lastUserInputTime (3m ago), break tie by lastModifiedTime desc
  "ip-tie-lower-mod": {
    summary: "平手较早修改",
    workspaceName: "AlphaProj",
    status: "CASCADE_RUN_STATUS_RUNNING",
    lastUserInputTime: new Date(now - 3 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 4 * MIN).toISOString(),
    trajectoryMetadata: { projectId: "proj-a" }
  },
  "ip-tie-higher-mod": {
    summary: "平手较新修改",
    workspaceName: "AlphaProj",
    status: "CASCADE_RUN_STATUS_RUNNING",
    lastUserInputTime: new Date(now - 3 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 2 * MIN).toISOString(),
    trajectoryMetadata: { projectId: "proj-a" }
  },
  // 3. ip-older-input-waiting: older lastUserInputTime (5m ago), newer lastModifiedTime (10s ago), needsInput=true
  "ip-older-input-waiting": {
    summary: "较早提交但待审批",
    workspaceName: "BetaCollapsed",
    status: "CASCADE_RUN_STATUS_IDLE",
    needsInput: true,
    lastUserInputTime: new Date(now - 5 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 10000).toISOString(),
    trajectoryMetadata: { projectId: "proj-b" }
  },
  // 4. ip-created-fallback: no lastUserInputTime, falls back to createdTime (8m ago)
  "ip-created-fallback": {
    summary: "仅创建时间兜底",
    workspaceName: "BetaCollapsed",
    status: "CASCADE_RUN_STATUS_RUNNING",
    createdTime: new Date(now - 8 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 5000).toISOString(),
    trajectoryMetadata: { projectId: "proj-b" }
  },

  // Completed tasks:
  // 1. done-newest-comp: completedTime 2m ago
  "done-newest-comp": {
    summary: "刚刚完成任务",
    workspaceName: "AlphaProj",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: new Date(now - 2 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 2 * MIN).toISOString(),
    annotations: { markedAsUnread: true }
  },
  // 2. done-tie-a & done-tie-b: identical completedTime (10m ago), deterministic id asc
  "done-tie-b": {
    summary: "完成平手B",
    workspaceName: "GammaIdle",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: new Date(now - 10 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 10 * MIN).toISOString(),
    annotations: { markedAsUnread: true }
  },
  "done-tie-a": {
    summary: "完成平手A",
    workspaceName: "GammaIdle",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: new Date(now - 10 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 10 * MIN).toISOString(),
    annotations: { markedAsUnread: true }
  },
  // 3. done-older-comp-edited: completedTime 20m ago, but lastModifiedTime bumped to 5s ago by rename/edit
  "done-older-comp-edited": {
    summary: "较早完成但刚被重命名",
    workspaceName: "GammaIdle",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: new Date(now - 20 * MIN).toISOString(),
    lastModifiedTime: new Date(now - 5000).toISOString(),
    annotations: { markedAsUnread: true }
  }
};

global.fetch = async (url) => {
  const u = String(url);
  if (u.includes("GetAllCascadeTrajectories")) {
    return { ok: true, status: 200, json: async () => ({ trajectorySummaries: JSON.parse(JSON.stringify(summaries)) }) };
  }
  if (u === "/gateway/ui-prefs") {
    return { ok: true, status: 200, json: async () => ({ version: 1, completedTaskDismissMinutes: 30, globalCornerRadius: 18, updatedAt: 1000 }) };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};

let lastWs = null;
class FakeWebSocket {
  constructor(url) { this.url = url; this.readyState = 1; lastWs = this; }
  close() { this.readyState = 3; }
}
FakeWebSocket.OPEN = 1;
FakeWebSocket.CONNECTING = 0;
global.WebSocket = FakeWebSocket;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok-sort" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(250, 250, 250)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};
global.setInterval = () => 1;

` + js + `

(async () => {
  await new Promise(r => setTimeout(r, 40));

  // 1. Exact task sorting in Tasks tab
  const panel = document.getElementById("mgy-desktop-tasks-panel");
  const sections = panel.querySelectorAll(".mgy-task-section");
  assert.strictEqual(sections.length, 2, "must have In Progress and Completed sections");

  const inProgIds = sections[0].querySelectorAll(".mgy-task-row").map(r => r.getAttribute("data-mgy-task-id"));
  assert.deepStrictEqual(inProgIds, [
    "ip-newest-input",
    "ip-tie-higher-mod",
    "ip-tie-lower-mod",
    "ip-older-input-waiting",
    "ip-created-fallback"
  ], "In Progress must sort strictly by lastUserInputMs || createdMs || lastModMs desc, tie-break by lastModMs desc then id");

  const doneIds = sections[1].querySelectorAll(".mgy-task-row").map(r => r.getAttribute("data-mgy-task-id"));
  assert.deepStrictEqual(doneIds, [
    "done-newest-comp",
    "done-tie-a",
    "done-tie-b",
    "done-older-comp-edited"
  ], "Completed must sort strictly by completedMs || lastModMs || lastUserInputMs || createdMs desc, tie-break by id");

  // 2. Project tab running blue dot & animated folder pulse (expanded + collapsed + idle)
  assert.strictEqual(rowRunA.getAttribute("data-mgy-running"), "1", "running conversation row must get data-mgy-running=1");
  assert.strictEqual(rowIdleA.getAttribute("data-mgy-running"), null, "idle conversation row must not get data-mgy-running");
  assert.strictEqual(projABtn.getAttribute("data-mgy-has-running"), "1", "expanded project with running task must get data-mgy-has-running=1");
  assert.strictEqual(projBBtn.getAttribute("data-mgy-has-running"), "1", "collapsed project with running task must also get data-mgy-has-running=1");
  assert.strictEqual(projCBtn.getAttribute("data-mgy-has-running"), null, "idle project must not get data-mgy-has-running");

  // 3. Virtual scroll dynamically adds a running row inside Project A -> MutationObserver marks it automatically
  const virtualRow = new FakeNode(1, "div");
  virtualRow.setAttribute("data-testid", "conversation-row-sidebar");
  virtualRow.setAttribute("data-cascade-id", "ip-tie-higher-mod");
  projASec.appendChild(virtualRow);
  observers.forEach(o => o.trigger([{ type: "childList", target: projASec, addedNodes: [virtualRow], removedNodes: [] }]));
  await new Promise(r => setTimeout(r, 30));
  assert.strictEqual(virtualRow.getAttribute("data-mgy-running"), "1", "virtual-scrolled running row must receive data-mgy-running=1");

  // 4. Own attribute mutations on data-mgy-running / data-mgy-has-running must be ignored without loop
  observers.forEach(o => o.trigger([
    { type: "attributes", target: rowRunA, attributeName: "data-mgy-running" },
    { type: "attributes", target: projABtn, attributeName: "data-mgy-has-running" }
  ]));

  // 5. All running tasks in collapsed Project B finish -> WS changed clears data-mgy-has-running
  summaries["ip-older-input-waiting"].needsInput = false;
  summaries["ip-created-fallback"].status = "CASCADE_RUN_STATUS_IDLE";
  lastWs.onmessage({ data: JSON.stringify({ type: "changed", rev: 9 }) });
  await new Promise(r => setTimeout(r, 380));
  assert.strictEqual(projBBtn.getAttribute("data-mgy-has-running"), null, "project header pulse must clear once all its tasks stop running");
  assert.strictEqual(projABtn.getAttribute("data-mgy-has-running"), "1", "Project A still running must remain highlighted");

  // 6. Verify CSS rules exist for full-width aligned indented rows, blue dot, ripple keyframes, and folder pulse keyframes
  const styleEl = document.getElementById("mgy-desktop-tasks-css");
  assert.ok(styleEl && styleEl.textContent.includes(".bg-sidebar [data-sidebar-row-id].pl-5 {\n  padding-left: 0 !important;\n}"), "indented sidebar wrapper must reset outer pl-5 so selected pill spans full width");
  assert.ok(styleEl.textContent.includes(".bg-sidebar [data-sidebar-row-id].pl-5 [data-testid='conversation-row-sidebar'] {\n  padding-left: 30px !important;\n}"), "indented conversation row must shift inner padding-left to 30px so blue dot at left:13px never overlaps title text");
  assert.ok(styleEl.textContent.includes(".bg-sidebar [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\])"), "unindented running rows must reserve leading padding for blue dot");
  assert.ok(styleEl.textContent.includes("mgy-blue-dot-ripple"), "must define mgy-blue-dot-ripple keyframes");
  assert.ok(styleEl.textContent.includes("mgy-folder-blue-pulse"), "must define mgy-folder-blue-pulse keyframes");
  assert.ok(styleEl.textContent.includes(".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate"), "running project label text must adopt folder highlight color");
  assert.ok(styleEl.textContent.includes(".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'] svg path"), "running project folder icon must switch to solid filled path");
  assert.ok(styleEl.textContent.includes("mgy-folder-ripple"), "running project folder icon must have radiating ripple animation");
  assert.ok(styleEl.textContent.includes("prefers-reduced-motion"), "must support prefers-reduced-motion");

  console.log("NODE_SORT_PULSE_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node exact sorting & project pulse simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_SORT_PULSE_OK")) {
		t.Fatalf("unexpected sorting/pulse simulation output: %s", string(out))
	}
}

func TestDesktopOnyxLangSwitcherInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping runtime DOM behavior simulation")
	}

	js := desktopLangSwitcherJS(i18n.LangZh, "zh")

	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c)
    };
    this.style = {};
    this._nodeValue = "";
    this.title = "";
    this._rect = { left: 140, right: 224, top: 720, bottom: 748, width: 84, height: 28 };
  }
  get parentNode() { return this.parentElement; }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  appendChild(child) {
    if (child.parentElement) child.parentElement.removeChild(child);
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) this.childNodes.splice(idx, 1);
    child.parentElement = null;
    return child;
  }
  remove() { if (this.parentElement) this.parentElement.removeChild(this); }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) child.parentElement.removeChild(child);
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  dispatchEvent(ev) {
    const evt = Object.assign({ preventDefault() {}, stopPropagation() {}, target: this }, ev);
    (this.listeners[evt.type] || []).forEach(fn => fn(evt));
  }
  click() { this.dispatchEvent({ type: "click", target: this }); }
  focus() { global.document.activeElement = this; }
  getBoundingClientRect() { return this._rect; }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.includes(" ")) {
        const parts = s.split(/\s+/);
        const last = parts[parts.length - 1];
        if (!this.matches(last)) return false;
        let cur = this.parentElement;
        while (cur) {
          if (cur.matches(parts[0])) return true;
          cur = cur.parentElement;
        }
        return false;
      }
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrEq = /^([a-z0-9]*)\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrEq) {
        if (attrEq[1] && this.tagName !== attrEq[1].toUpperCase()) return false;
        return this.getAttribute(attrEq[2]) === (attrEq[3] ?? attrEq[4]);
      }
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) { if (cur.nodeType === 1 && cur.matches(sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
}

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

const sidebar = new FakeNode(1, "aside");
sidebar.className = "bg-sidebar";
const footer = new FakeNode(1, "div");
const settingsBtn = new FakeNode(1, "button");
settingsBtn.textContent = "系统设置";
footer.appendChild(settingsBtn);
sidebar.appendChild(footer);
body.appendChild(sidebar);

const docListeners = {};
const winListeners = {};
const cookies = [];
const store = {};
const replacedUrls = [];

global.localStorage = {
  getItem: (k) => (Object.prototype.hasOwnProperty.call(store, k) ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};
global.document = {
  readyState: "complete",
  documentElement: docEl,
  head,
  body,
  activeElement: body,
  set cookie(v) { cookies.push(v); },
  get cookie() { return cookies[cookies.length - 1] || ""; },
  createElement: (tag) => new FakeNode(1, tag),
  createElementNS: (_ns, tag) => new FakeNode(1, tag),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: (ev, fn) => { (docListeners[ev] = docListeners[ev] || []).push(fn); },
  dispatchEvent: (ev) => { (docListeners[ev.type] || []).forEach(fn => fn(ev)); }
};
global.location = {
  href: "http://127.0.0.1:8080/?lang=zh&foo=1",
  replace: (u) => { replacedUrls.push(u); }
};
global.window = {
  innerWidth: 1280,
  innerHeight: 800,
  getComputedStyle: () => ({ backgroundColor: "rgb(250, 250, 250)" }),
  addEventListener: (ev, fn) => { (winListeners[ev] = winListeners[ev] || []).push(fn); },
  dispatchEvent: (ev) => { (winListeners[ev.type] || []).forEach(fn => fn(ev)); }
};

` + js + `

// 1. Verify custom Onyx button mounted next to Settings, ZERO native <select>
assert.strictEqual(docEl.querySelectorAll("select").length, 0, "must render zero native <select> tags");
const trig = document.getElementById("mgy-desktop-lang-select");
assert.ok(trig && trig.tagName === "BUTTON", "#mgy-desktop-lang-select must be a custom <button>");
assert.strictEqual(trig.getAttribute("data-mgy-lang-trigger"), "1");
assert.strictEqual(trig.getAttribute("aria-haspopup"), "listbox");
assert.strictEqual(trig.getAttribute("data-value"), "zh");
assert.strictEqual(trig.textContent, "简体中文");
assert.strictEqual(trig.querySelectorAll("svg").length, 1, "trigger must render chevron SVG");

// Verify CSS uses dynamic --agy-radius-field / --agy-radius-card
const langCss = document.getElementById("mgy-desktop-lang-css");
assert.ok(langCss && langCss.textContent.includes("var(--agy-radius-field"), "lang trigger CSS must use --agy-radius-field");
assert.ok(langCss.textContent.includes("var(--agy-radius-card"), "lang popover CSS must use --agy-radius-card");

// 2. Click opens upward Onyx popover on document.body with 5 options + checkmark on current lang
trig.click();
const pop = document.getElementById("mgy-desktop-lang-popover");
assert.ok(pop && pop.parentElement === body, "popover must mount directly on document.body");
assert.strictEqual(pop.getAttribute("role"), "listbox");
assert.strictEqual(trig.getAttribute("aria-expanded"), "true");
assert.ok(parseInt(pop.style.top, 10) < trig.getBoundingClientRect().top, "popover must open upward above sidebar footer trigger");

const options = pop.querySelectorAll('[role="option"]');
assert.strictEqual(options.length, 6, "must render all 6 language options (auto/en/ja/tr/zh/zh-Hant)");
assert.deepStrictEqual(options.map(o => o.getAttribute("data-lang-value")), ["auto", "en", "ja", "tr", "zh", "zh-Hant"]);
const zhOpt = options.find(o => o.getAttribute("data-lang-value") === "zh");
assert.strictEqual(zhOpt.getAttribute("aria-selected"), "true");
assert.strictEqual(zhOpt.querySelectorAll("svg").length, 1, "active language must show checkmark SVG");

// 3. Escape & outside pointerdown close popover
document.dispatchEvent({ type: "keydown", key: "Escape", stopPropagation() {} });
assert.strictEqual(document.getElementById("mgy-desktop-lang-popover"), null, "Escape must close lang popover");
assert.strictEqual(trig.getAttribute("aria-expanded"), "false");

trig.click();
assert.ok(document.getElementById("mgy-desktop-lang-popover"));
document.dispatchEvent({ type: "pointerdown", target: body });
assert.strictEqual(document.getElementById("mgy-desktop-lang-popover"), null, "outside click must close lang popover");

// 4. Selecting Japanese updates cookie + localStorage + strips ?lang= and navigates
trig.click();
const jaOpt = document.getElementById("mgy-desktop-lang-popover").querySelector('[data-lang-value="ja"]');
jaOpt.click();
assert.strictEqual(document.getElementById("mgy-desktop-lang-popover"), null, "selecting option must close popover");
assert.ok(cookies[cookies.length - 1].includes("mgy_lang=ja"), "must persist mgy_lang=ja cookie");
assert.strictEqual(store.antigravity_language, "ja");
assert.strictEqual(replacedUrls[replacedUrls.length - 1], "http://127.0.0.1:8080/?foo=1", "must strip ?lang query param");

// 5. Selecting Auto clears cookie and localStorage
trig.click();
const autoOpt = document.getElementById("mgy-desktop-lang-popover").querySelector('[data-lang-value="auto"]');
autoOpt.click();
assert.ok(cookies[cookies.length - 1].includes("Max-Age=0"), "selecting auto must clear cookie");
assert.strictEqual(store.antigravity_language, undefined, "selecting auto must clear antigravity_language");

console.log("NODE_LANG_SWITCHER_OK");
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node Onyx lang switcher simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_LANG_SWITCHER_OK")) {
		t.Fatalf("unexpected Onyx lang switcher simulation output: %s", string(out))
	}
}

func TestDesktopTasksTabNonIdleAndWaitingStepsSignals(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node binary not available in PATH")
	}
	js := desktopTasksTabJS("zh")

	harness := `
const assert = require("assert");
class FakeEl {
  constructor(tag) {
    this.tagName = String(tag || "div").toUpperCase();
    this.children = [];
    this.parentElement = null;
    this.attrs = Object.create(null);
    this.style = {};
    this._html = "";
    this._text = "";
    this.listeners = Object.create(null);
    this.classList = {
      _set: new Set(),
      add(...cs) { cs.forEach(c => this._set.add(c)); },
      remove(...cs) { cs.forEach(c => this._set.delete(c)); },
      toggle(c, f) { if (f === undefined) { if (this._set.has(c)) { this._set.delete(c); return false; } this._set.add(c); return true; } if (f) this._set.add(c); else this._set.delete(c); return !!f; },
      contains(c) { return this._set.has(c); }
    };
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  setAttribute(k, v) { this.attrs[k] = String(v); if (k === "id") this.id = String(v); if (k === "class") this.className = v; }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  appendChild(ch) { if (ch) { ch.parentElement = this; this.children.push(ch); } return ch; }
  insertBefore(ch, ref) { if (!ch) return ch; ch.parentElement = this; const idx = this.children.indexOf(ref); if (idx >= 0) this.children.splice(idx, 0, ch); else this.children.push(ch); return ch; }
  remove() { if (this.parentElement) { const i = this.parentElement.children.indexOf(this); if (i >= 0) this.parentElement.children.splice(i, 1); this.parentElement = null; } }
  addEventListener(t, fn) { (this.listeners[t] = this.listeners[t] || []).push(fn); }
  removeEventListener() {}
  get innerHTML() { return this._html; }
  set innerHTML(v) { this._html = String(v || ""); }
  get textContent() { return this._text; }
  set textContent(v) { this._text = String(v || ""); }
  closest() { return null; }
  querySelector() { return null; }
  querySelectorAll() { return []; }
  getBoundingClientRect() { return { top: 100, left: 0, width: 260, height: 600, right: 260, bottom: 700 }; }
}
const head = new FakeEl("head");
const body = new FakeEl("body");
global.document = {
  documentElement: new FakeEl("html"),
  head, body,
  cookie: "",
  visibilityState: "visible",
  createElement: (tag) => new FakeEl(tag),
  getElementById: () => null,
  querySelector: () => null,
  querySelectorAll: () => [],
  addEventListener: () => {}
};
global.MutationObserver = class { observe() {} disconnect() {} };
global.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
global.location = { protocol: "http:", host: "127.0.0.1:8080", origin: "http://127.0.0.1:8080", pathname: "/", search: "" };
global.history = { pushState: () => {}, replaceState: () => {} };
global.fetch = async () => ({ ok: true, status: 200, json: async () => ({}) });
global.WebSocket = class { constructor() { this.readyState = 1; } close() {} };
global.WebSocket.OPEN = 1;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok", productName: "multigravity" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(15, 17, 23)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};
global.setInterval = () => 1;
global.setTimeout = () => 1;
global.clearTimeout = () => {};
global.clearInterval = () => {};

// Expose inspectTaskActivity & classifyTasks from IIFE for direct contract verification
const patched = ` + strconv.Quote(js) + `.replace(
  "function inspectTaskActivity(raw) {",
  "window.__testInspectTaskActivity = inspectTaskActivity; window.__testClassifyTasks = classifyTasks; function inspectTaskActivity(raw) {"
);
eval(patched);

const now = Date.now();
const iso = (deltaMs) => new Date(now + deltaMs).toISOString();
const classified = window.__testClassifyTasks({
  "not-fully-idle": { summary: "Logo", status: "CASCADE_RUN_STATUS_IDLE", notFullyIdle: true, lastModifiedTime: iso(-5000) },
  "bg-count": { summary: "Build", status: "CASCADE_RUN_STATUS_IDLE", backgroundTaskCount: 1, lastModifiedTime: iso(-6000) },
  "waiting-steps": { summary: "Approve", status: "CASCADE_RUN_STATUS_RUNNING", waitingSteps: [{ stepIndex: 1 }], lastModifiedTime: iso(-7000) },
  "busy-run": { summary: "Busy", status: "CASCADE_RUN_STATUS_BUSY", lastModifiedTime: iso(-8000) },
  "canceling-run": { summary: "Canceling", status: "CASCADE_RUN_STATUS_CANCELING", lastModifiedTime: iso(-9000) },
  "non-daemon-list": { summary: "Cmd", status: "CASCADE_RUN_STATUS_IDLE", runningTasks: [{ id: "t1", isDaemon: false }], lastModifiedTime: iso(-9500) },
  "daemon-only": { summary: "Dev", status: "CASCADE_RUN_STATUS_IDLE", notFullyIdle: true, backgroundTaskCount: 1, runningTasks: [{ id: "d1", isDaemon: true }], lastModifiedTime: iso(-9800) },
  "err-task": { summary: "Failed", status: "CASCADE_RUN_STATUS_ERROR", hasError: true, notFullyIdle: true, lastModifiedTime: iso(-10000) },
});

const inProgIds = classified.inProgress.map((e) => e.id).sort();
assert.deepStrictEqual(inProgIds, ["bg-count", "busy-run", "canceling-run", "non-daemon-list", "not-fully-idle", "waiting-steps"]);
const waitEntry = classified.inProgress.find((e) => e.id === "waiting-steps");
assert.strictEqual(waitEntry.needsAction, true, "waitingSteps must mark needsAction=true");
assert.strictEqual(waitEntry.isRunning, false, "needsAction and isRunning must be mutually exclusive");
assert.strictEqual(classified.completedUnread.some((e) => e.id === "not-fully-idle"), false);
assert.strictEqual(classified.completedUnread.some((e) => e.id === "daemon-only"), true, "pure daemon task must not stay in progress");
assert.strictEqual(classified.completedUnread.some((e) => e.id === "err-task"), true, "errored unread task preserves existing contract");
console.log("NODE_NON_IDLE_SIGNALS_OK");
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node non-idle signals test failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_NON_IDLE_SIGNALS_OK")) {
		t.Fatalf("unexpected output: %s", string(out))
	}
}

func TestDesktopTasksTabMobileHomeBrandAndLayoutInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node binary not available in PATH")
	}
	js := desktopTasksTabJS("zh")

	harness := `
const assert = require("assert");
function matchSingle(el, sel) {
  sel = sel.trim();
  if (!sel || !el || el.nodeType !== 1) return false;
  if (sel.startsWith("#")) return el.id === sel.slice(1);
  if (sel.startsWith(".")) return el.classList.contains(sel.slice(1));
  const attrEq = /^([a-zA-Z0-9_-]*)\[([a-zA-Z0-9_-]+)=["']([^"']*)["']\]$/.exec(sel);
  if (attrEq) {
    if (attrEq[1] && el.tagName !== attrEq[1].toUpperCase()) return false;
    return el.getAttribute(attrEq[2]) === attrEq[3];
  }
  const attrOnly = /^([a-zA-Z0-9_-]*)\[([a-zA-Z0-9_-]+)\]$/.exec(sel);
  if (attrOnly) {
    if (attrOnly[1] && el.tagName !== attrOnly[1].toUpperCase()) return false;
    return el.getAttribute(attrOnly[2]) !== null;
  }
  return el.tagName === sel.toUpperCase();
}
function matchSelector(el, selector) {
  return selector.split(",").some((part) => {
    const tokens = part.trim().split(/\s+/).filter(Boolean);
    if (!tokens.length) return false;
    if (!matchSingle(el, tokens[tokens.length - 1])) return false;
    let cur = el.parentElement;
    for (let i = tokens.length - 2; i >= 0; i--) {
      let found = false;
      while (cur) {
        if (matchSingle(cur, tokens[i])) { found = true; cur = cur.parentElement; break; }
        cur = cur.parentElement;
      }
      if (!found) return false;
    }
    return true;
  });
}
class FakeEl {
  constructor(tag) {
    this.nodeType = 1;
    this.tagName = String(tag || "div").toUpperCase();
    this.children = [];
    this.parentElement = null;
    this.attrs = Object.create(null);
    this.style = {};
    this._text = "";
    this.listeners = Object.create(null);
    this.classList = {
      _set: new Set(),
      add(...cs) { cs.forEach(c => this._set.add(c)); },
      remove(...cs) { cs.forEach(c => this._set.delete(c)); },
      toggle(c, f) { if (f === undefined) { if (this._set.has(c)) { this._set.delete(c); return false; } this._set.add(c); return true; } if (f) this._set.add(c); else this._set.delete(c); return !!f; },
      contains(c) { return this._set.has(c); }
    };
  }
  get parentNode() { return this.parentElement; }
  get firstChild() { return this.children[0] || null; }
  get firstElementChild() { return this.children[0] || null; }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const i = this.parentElement.children.indexOf(this);
    return i >= 0 && i + 1 < this.parentElement.children.length ? this.parentElement.children[i + 1] : null;
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  setAttribute(k, v) { this.attrs[k] = String(v); if (k === "id") this.id = String(v); if (k === "class") this.className = v; }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  contains(node) {
    let cur = node;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  appendChild(ch) {
    if (!ch) return ch;
    if (ch.parentElement) ch.parentElement.removeChild(ch);
    ch.parentElement = this;
    this.children.push(ch);
    return ch;
  }
  removeChild(ch) {
    const i = this.children.indexOf(ch);
    if (i >= 0) { this.children.splice(i, 1); ch.parentElement = null; }
    return ch;
  }
  insertBefore(ch, ref) {
    if (!ch) return ch;
    if (ch.parentElement) ch.parentElement.removeChild(ch);
    ch.parentElement = this;
    const idx = this.children.indexOf(ref);
    if (idx >= 0) this.children.splice(idx, 0, ch);
    else this.children.push(ch);
    return ch;
  }
  remove() { if (this.parentElement) this.parentElement.removeChild(this); }
  addEventListener(t, fn) { (this.listeners[t] = this.listeners[t] || []).push(fn); }
  removeEventListener() {}
  click() { (this.listeners.click || []).forEach(fn => fn({ target: this, preventDefault() {}, stopPropagation() {} })); }
  get textContent() { return this._text || this.children.map(c => c.textContent).join(""); }
  set textContent(v) { this._text = String(v || ""); this.children = []; }
  get innerHTML() { return this._html || ""; }
  set innerHTML(v) { this._html = String(v || ""); if (v === "") this.children = []; }
  closest(sel) {
    let cur = this;
    while (cur) { if (matchSelector(cur, sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const ch of n.children) {
        if (matchSelector(ch, sel)) out.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  getBoundingClientRect() { return { top: 0, left: 0, width: 390, height: 844, right: 390, bottom: 844 }; }
}

const docEl = new FakeEl("html");
const head = new FakeEl("head");
const body = new FakeEl("body");
docEl.appendChild(head);
docEl.appendChild(body);

// Build exact upstream Mobile Layout (ece -> i0d title bar with S3a wrapper + Q7d mobile home)
const mobileLayout = new FakeEl("div");
mobileLayout.setAttribute("data-testid", "mobile-layout");
const titleBar = new FakeEl("div");
titleBar.setAttribute("data-testid", "mobile-title-bar");
const leftSlot = new FakeEl("div");
const s3aWrap = new FakeEl("div");
s3aWrap.className = "w-full h-full relative !h-[18px] !w-[18px] shrink-0 mx-2";
const s3aSvg = new FakeEl("svg");
s3aSvg.setAttribute("viewBox", "0 0 96 96");
s3aWrap.appendChild(s3aSvg);
leftSlot.appendChild(s3aWrap);
const rightSlot = new FakeEl("div");
const searchBtn = new FakeEl("button");
searchBtn.setAttribute("data-testid", "mobile-search-conversations");
const settingsBtn = new FakeEl("button");
settingsBtn.setAttribute("data-testid", "mobile-open-settings");
rightSlot.appendChild(searchBtn);
rightSlot.appendChild(settingsBtn);
titleBar.appendChild(leftSlot);
titleBar.appendChild(rightSlot);

const homeScroll = new FakeEl("div");
homeScroll.setAttribute("data-sidebar-scroll-container", "true");
const navBranch = new FakeEl("div");
const navItems = new FakeEl("div");
navItems.setAttribute("data-testid", "sidebar-navigation-items");
const autoBtn = new FakeEl("button");
autoBtn.setAttribute("data-testid", "automations-button");
autoBtn.textContent = "自动化";
const plugBtn = new FakeEl("a");
plugBtn.setAttribute("data-testid", "plugins-button");
plugBtn.textContent = "插件";
navItems.appendChild(autoBtn);
navItems.appendChild(plugBtn);
navBranch.appendChild(navItems);

const listBranch = new FakeEl("div");
const listInner = new FakeEl("div");
const convList = new FakeEl("div");
convList.setAttribute("data-testid", "conversation-list-sidebar");

const openBoxSec = new FakeEl("div");
openBoxSec.setAttribute("data-sidebar-section-drop-id", "proj-open-box");
const openBoxBtn = new FakeEl("button");
openBoxBtn.setAttribute("data-testid", "project-header");
openBoxBtn.setAttribute("data-project-label", "Open-Box");
openBoxBtn.setAttribute("data-project-icon", "folder");
openBoxBtn.setAttribute("aria-expanded", "true");
openBoxBtn.textContent = "Open-Box";
openBoxSec.appendChild(openBoxBtn);
const runRowWrap = new FakeEl("div");
runRowWrap.setAttribute("data-sidebar-row-id", "run-1");
const runRow = new FakeEl("div");
runRow.setAttribute("data-testid", "conversation-row-sidebar");
runRow.setAttribute("data-cascade-id", "run-1");
runRowWrap.appendChild(runRow);
openBoxSec.appendChild(runRowWrap);

const idleProjSec = new FakeEl("div");
idleProjSec.setAttribute("data-sidebar-section-drop-id", "proj-ange");
const idleProjBtn = new FakeEl("button");
idleProjBtn.setAttribute("data-testid", "project-header");
idleProjBtn.setAttribute("data-project-label", "AnGe-Gravity");
idleProjBtn.setAttribute("data-project-icon", "folder");
idleProjBtn.setAttribute("aria-expanded", "false");
idleProjBtn.textContent = "AnGe-Gravity";
idleProjSec.appendChild(idleProjBtn);
const idleRowWrap = new FakeEl("div");
idleRowWrap.setAttribute("data-sidebar-row-id", "done-1");
const idleRow = new FakeEl("div");
idleRow.setAttribute("data-testid", "conversation-row-sidebar");
idleRow.setAttribute("data-cascade-id", "done-1");
idleRowWrap.appendChild(idleRow);
idleProjSec.appendChild(idleRowWrap);

convList.appendChild(openBoxSec);
convList.appendChild(idleProjSec);
listInner.appendChild(convList);
listBranch.appendChild(listInner);

homeScroll.appendChild(navBranch);
homeScroll.appendChild(listBranch);
mobileLayout.appendChild(titleBar);
mobileLayout.appendChild(homeScroll);
body.appendChild(mobileLayout);

const store = Object.create(null);
global.document = {
  documentElement: docEl,
  head, body,
  title: "Antigravity",
  cookie: "",
  visibilityState: "visible",
  createElement: (tag) => new FakeEl(tag),
  createTextNode: (v) => ({ nodeType: 3, textContent: String(v || ""), parentElement: null, children: [] }),
  createTreeWalker: () => ({ nextNode: () => null }),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (sel) => docEl.querySelector(sel),
  querySelectorAll: (sel) => docEl.querySelectorAll(sel),
  addEventListener: () => {}
};
global.MutationObserver = class { observe() {} disconnect() {} };
global.localStorage = {
  getItem: (k) => (k in store ? store[k] : null),
  setItem: (k, v) => { store[k] = String(v); },
  removeItem: (k) => { delete store[k]; }
};
global.location = { protocol: "http:", host: "127.0.0.1:58900", origin: "http://127.0.0.1:58900", pathname: "/", search: "" };
global.history = { pushState: () => {}, replaceState: () => {} };
const now = Date.now();
const iso = (d) => new Date(now + d).toISOString();
global.fetch = async (url) => {
  if (String(url).includes("GetAllCascadeTrajectories")) {
    return {
      ok: true, status: 200,
      json: async () => ({
        trajectorySummaries: {
          "run-1": { summary: "OPEN-BOX 节点BUG修复", status: "CASCADE_RUN_STATUS_RUNNING", lastUserInputTime: iso(-60000), lastModifiedTime: iso(-30000), workspaces: [{ workspaceFolderAbsoluteUri: "file:///Users/demo/Code/Open-Box" }] },
          "done-1": { summary: "网页翻译功能失效问题", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: iso(-120000), workspaces: [{ workspaceFolderAbsoluteUri: "file:///Users/demo/Code/AnGe-Gravity" }] }
        }
      })
    };
  }
  return { ok: true, status: 200, json: async () => ({}) };
};
global.WebSocket = class { constructor() { this.readyState = 1; } close() {} };
global.WebSocket.OPEN = 1;
global.window = global;
global.window.__APP_CONFIG__ = { csrfToken: "tok", productName: "Antigravity" };
global.window.getComputedStyle = () => ({ backgroundColor: "rgb(255, 255, 255)" });
global.window.addEventListener = () => {};
global.window.dispatchEvent = () => {};
global.requestAnimationFrame = (fn) => setTimeout(fn, 0);

const patched = ` + strconv.Quote(js) + `.replace(
  "function mountOrSyncSidebar() {",
  "window.__testMountOrSyncSidebar = mountOrSyncSidebar; function mountOrSyncSidebar() {"
);
eval(patched);

(async () => {
  await new Promise(r => setTimeout(r, 40));

  // 1. Mobile title bar replaces Antigravity S3a logo with [AnGe-Gravity icon] AnGe-Gravity
  assert.strictEqual(s3aWrap.getAttribute("data-mgy-mobile-orig-logo"), "1", "S3a Antigravity logo wrapper must be non-destructively hidden");
  const brand = document.getElementById("mgy-mobile-brand-header");
  assert.ok(brand && leftSlot.contains(brand), "mobile brand header must mount into title bar left slot");
  const logoImg = brand.querySelector(".mgy-mobile-brand-logo");
  const brandTitle = brand.querySelector(".mgy-mobile-brand-title");
  assert.strictEqual(logoImg.src, "/icons/icon.svg?v=6");
  assert.strictEqual(brandTitle.textContent, "AnGe-Gravity");

  // 2. Mobile home conversation list mounts PC Tasks Tab host between navBranch and listBranch, defaulting to "tasks"
  assert.strictEqual(homeScroll.getAttribute("data-mgy-mobile-home-sidebar"), "1");
  assert.strictEqual(homeScroll.getAttribute("data-mgy-sidebar-tab"), "tasks", "fresh mobile home must default to PC tasks tab style");
  const host = document.getElementById("mgy-desktop-tasks-host");
  assert.ok(host && homeScroll.contains(host), "PC tasks host must mount into mobile home scroll container");
  assert.strictEqual(homeScroll.children.indexOf(navBranch), 0);
  assert.strictEqual(homeScroll.children.indexOf(host), 1);
  assert.strictEqual(homeScroll.children.indexOf(listBranch), 2);
  assert.strictEqual(listBranch.getAttribute("data-mgy-native-projects-node"), "1", "native status list branch must be marked hidden on tasks tab");

  // 3. Task panel renders both In-Progress and Completed rows matching PC style
  const panel = document.getElementById("mgy-desktop-tasks-panel");
  const rows = panel.querySelectorAll(".mgy-task-row");
  assert.strictEqual(rows.length, 2, "must render running and completed task rows on mobile home");

  // 4. Switching tabs updates mobile home sidebar attribute and syncs PC-parity running folder/row indicators
  host.querySelector('[data-mgy-tab="projects"]').click();
  assert.strictEqual(homeScroll.getAttribute("data-mgy-sidebar-tab"), "projects");
  assert.strictEqual(openBoxBtn.getAttribute("data-mgy-has-running"), "1", "running mobile project folder must get data-mgy-has-running=1");
  assert.strictEqual(idleProjBtn.getAttribute("data-mgy-has-running"), null, "idle mobile project folder must not get data-mgy-has-running");
  assert.strictEqual(runRow.getAttribute("data-mgy-running"), "1", "running mobile conversation row must get data-mgy-running=1");
  assert.strictEqual(idleRow.getAttribute("data-mgy-running"), null, "idle mobile conversation row must not get data-mgy-running");
  const styleEl = document.getElementById("mgy-desktop-tasks-css");
  assert.ok(styleEl, "desktop tasks stylesheet must be injected on mobile home");
  assert.ok(styleEl.textContent.includes("[data-mgy-mobile-home-sidebar='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate"), "mobile running project label CSS must mirror PC");
  assert.ok(styleEl.textContent.includes("[data-mgy-mobile-home-sidebar='1'] button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'] svg path"), "mobile running project closed folder filled CSS must mirror PC");
  assert.ok(styleEl.textContent.includes("[data-mgy-mobile-home-sidebar='1'] button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'][aria-expanded='true'] svg path"), "mobile running project open folder filled CSS must mirror PC");
  assert.ok(styleEl.textContent.includes("[data-mgy-mobile-home-sidebar='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after"), "mobile running project folder ripple CSS must mirror PC");
  assert.ok(styleEl.textContent.includes("[data-mgy-mobile-home-sidebar='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before"), "mobile running row dot CSS must mirror PC");
  assert.ok(styleEl.textContent.includes("[data-mgy-mobile-home-sidebar='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after"), "mobile running row ripple CSS must mirror PC");
  host.querySelector('[data-mgy-tab="tasks"]').click();
  assert.strictEqual(homeScroll.getAttribute("data-mgy-sidebar-tab"), "tasks");

  // 5. Navigating from Mobile Home to a Chat removes #mgy-mobile-brand-header cleanly
  leftSlot.children = [];
  rightSlot.children = [];
  const backBtn = new FakeEl("button");
  backBtn.setAttribute("data-testid", "mobile-back-to-home");
  leftSlot.appendChild(backBtn);
  mobileLayout.removeChild(homeScroll);
  window.__testMountOrSyncSidebar();
  assert.strictEqual(document.getElementById("mgy-mobile-brand-header"), null, "brand header must unmount on non-home chat screens");

  console.log("NODE_MOBILE_HOME_OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node mobile home test failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("NODE_MOBILE_HOME_OK")) {
		t.Fatalf("unexpected output: %s", string(out))
	}
}

func TestDesktopTasksTab_NarrowedObserversAndRafSplitSync(t *testing.T) {
	js := desktopTasksTabJS(i18n.LangZh)

	for _, needle := range []string{
		"function flushAuxPaneSplitSync()",
		"window.requestAnimationFrame(flushAuxPaneSplitSync)",
		"contain: layout style;",
		"function syncAuxSplitStyleObserver()",
		"function syncSidebarAttrObserver(sidebar)",
		"var themeAttrObs = new MutationObserver(handleDomMutations);",
		`if (state.activeTab === "projects") {`,
	} {
		if !strings.Contains(js, needle) {
			t.Fatalf("desktop_tasks_tab_script.go missing smoothness optimization: %q", needle)
		}
	}

	// Subtree-wide root observer must NOT watch `style` or `class` attributes globally
	if strings.Contains(js, `attributeFilter: ["class", "data-theme", "style"]`) {
		t.Fatalf("desktop_tasks_tab_script.go must not observe style/class attributes across the entire document subtree")
	}

	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	// Behavioral Node test: narrowed observers, <title> childList rebranding, rAF aux-pane-split sync, and hidden-tab relTimeTimer badge refresh
	harness := `
const assert = require("assert");
const observers = [];
const intervals = [];
const rafQueue = [];

class FakeEl {
  constructor(tag) {
    this.nodeType = 1;
    this.tagName = String(tag || "div").toUpperCase();
    this.attrs = new Map();
    this.children = [];
    this.parentElement = null;
    this.parentNode = null;
    this.style = {};
    this.dataset = {};
    this.textContent = "";
    this.innerHTML = "";
    this.isConnected = true;
    this.classList = {
      _set: new Set(),
      add(...xs) { xs.forEach((x) => this._set.add(x)); },
      remove(...xs) { xs.forEach((x) => this._set.delete(x)); },
      contains(x) { return this._set.has(x); },
      toggle(x, f) { if (f === undefined ? !this._set.has(x) : f) this._set.add(x); else this._set.delete(x); }
    };
  }
  get id() { return this.attrs.get("id") || ""; }
  set id(v) { this.attrs.set("id", String(v)); }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) { this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get childNodes() { return this.children; }
  get firstChild() { return this.children[0] || null; }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const i = this.parentElement.children.indexOf(this);
    return i >= 0 ? (this.parentElement.children[i + 1] || null) : null;
  }
  setAttribute(k, v) {
    this.attrs.set(k, String(v));
    if (k === "class") this.className = v;
  }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  hasAttribute(k) { return this.attrs.has(k); }
  removeAttribute(k) { this.attrs.delete(k); }
  appendChild(c) {
    if (c.parentElement) c.parentElement.removeChild(c);
    c.parentElement = this;
    c.parentNode = this;
    this.children.push(c);
    return c;
  }
  insertBefore(c, ref) {
    if (c.parentElement) c.parentElement.removeChild(c);
    c.parentElement = this;
    c.parentNode = this;
    const idx = ref ? this.children.indexOf(ref) : -1;
    if (idx >= 0) this.children.splice(idx, 0, c);
    else this.children.push(c);
    return c;
  }
  removeChild(c) {
    const i = this.children.indexOf(c);
    if (i >= 0) this.children.splice(i, 1);
    c.parentElement = null;
    c.parentNode = null;
    return c;
  }
  remove() { if (this.parentElement) this.parentElement.removeChild(this); }
  contains(n) {
    let cur = n;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").map((s) => s.trim()).some((part) => {
      if (part.startsWith("#")) return this.id === part.slice(1);
      if (part.startsWith(".")) return this.classList.contains(part.slice(1));
      const m = part.match(/^\[([^=\]]+)(?:=["']?([^"'\]]+)["']?)?\]$/);
      if (m) return m[2] !== undefined ? this.getAttribute(m[1]) === m[2] : this.hasAttribute(m[1]);
      return this.tagName === part.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) { if (cur.matches(sel)) return cur; cur = cur.parentElement; }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (node) => {
      if (!node || !Array.isArray(node.children)) return;
      for (const c of node.children) {
        if (c.matches && c.matches(sel)) out.push(c);
        walk(c);
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  addEventListener() {}
  removeEventListener() {}
  getBoundingClientRect() { return { left: 0, top: 0, width: this._rectW || 0, height: 300, right: this._rectW || 0, bottom: 300 }; }
}

const docEl = new FakeEl("html");
const head = new FakeEl("head");
const titleEl = new FakeEl("title");
head.appendChild(titleEl);
const body = new FakeEl("body");
docEl.appendChild(head);
docEl.appendChild(body);

const sidebar = new FakeEl("aside");
sidebar.className = "bg-sidebar";
const nav = new FakeEl("nav");
sidebar.appendChild(nav);
const projectsAnchor = new FakeEl("div");
projectsAnchor.setAttribute("data-testid", "conversation-list-sidebar");
sidebar.appendChild(projectsAnchor);
body.appendChild(sidebar);

const auxSplit = new FakeEl("div");
auxSplit.setAttribute("data-testid", "aux-pane-split");
const pane0 = new FakeEl("div");
const pane1 = new FakeEl("div");
const auxPane = new FakeEl("div");
auxPane._rectW = 0;
auxSplit.appendChild(pane0);
auxSplit.appendChild(pane1);
auxSplit.appendChild(auxPane);
body.appendChild(auxSplit);

global.window = global;
global.addEventListener = () => {};
global.removeEventListener = () => {};
global.dispatchEvent = () => {};
global.history = { pushState() {}, replaceState() {} };
global.Node = { DOCUMENT_POSITION_FOLLOWING: 4 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.location = { protocol: "http:", host: "127.0.0.1:8080", origin: "http://127.0.0.1:8080", pathname: "/", search: "", href: "http://127.0.0.1:8080/" };
global.localStorage = { _m: new Map(), getItem(k) { return this._m.get(k) || null; }, setItem(k, v) { this._m.set(k, String(v)); }, removeItem(k) { this._m.delete(k); } };
global.matchMedia = () => ({ matches: false });
global.getComputedStyle = () => ({ display: "block", visibility: "visible", color: "rgb(20,20,20)" });
global.requestAnimationFrame = (fn) => { rafQueue.push(fn); return rafQueue.length; };
global.setInterval = (fn, ms) => { intervals.push({ fn, ms }); return intervals.length; };
global.clearInterval = () => {};
global.WebSocket = class { close() {} };
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; this.calls = []; observers.push(this); }
  observe(target, opts) { this.calls.push({ target, opts }); }
  disconnect() { this.disconnected = true; }
};
let docTitle = "My Task - Antigravity";
global.document = {
  readyState: "complete",
  visibilityState: "visible",
  cookie: "",
  get title() { return docTitle; },
  set title(v) { docTitle = String(v); },
  documentElement: docEl,
  head,
  body,
  createElement: (tag) => new FakeEl(tag),
  createElementNS: (_ns, tag) => new FakeEl(tag),
  createTextNode: (t) => ({ nodeType: 3, nodeValue: String(t) }),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (s) => docEl.querySelector(s),
  querySelectorAll: (s) => docEl.querySelectorAll(s),
  addEventListener: () => {},
  createTreeWalker: () => ({ nextNode: () => null })
};
global.fetch = async (url) => {
  if (String(url).includes("GetAllCascadeTrajectories")) {
    return {
      ok: true,
      status: 200,
      headers: { get: () => "" },
      json: async () => ({
        trajectorySummaries: {
          "run-1": { summary: "Running", status: "CASCADE_RUN_STATUS_RUNNING", lastModifiedTime: new Date().toISOString() }
        }
      })
    };
  }
  return { ok: true, status: 200, headers: { get: () => "" }, json: async () => ({}) };
};

` + js + `

(async () => {
  await new Promise((r) => setTimeout(r, 30));

  // 1. Verify root subtree observer only observes childList (no attributes)
  const rootObs = observers.find((o) => o.calls.some((c) => c.target === docEl && c.opts && c.opts.subtree === true));
  assert.ok(rootObs, "root subtree MutationObserver must exist");
  assert.strictEqual(rootObs.calls[0].opts.attributes, undefined, "root subtree observer must NOT observe attributes");
  assert.strictEqual(rootObs.calls[0].opts.childList, true);

  // 2. Verify <title> childList mutation rebrands "Antigravity" -> "AnGe-Gravity"
  docTitle = "New Chat - Antigravity";
  rootObs.cb([{ type: "childList", target: titleEl, addedNodes: [], removedNodes: [] }]);
  while (rafQueue.length) rafQueue.shift()();
  await new Promise((r) => setTimeout(r, 20));
  while (rafQueue.length) rafQueue.shift()();
  assert.strictEqual(docTitle, "New Chat - AnGe-Gravity", "<title> childList mutation must trigger syncDocumentTitle rebranding");

  // 3. Verify auxSplitAttrObs observes aux-pane-split style and coalesces via rAF (not synchronous before rAF)
  const auxObs = observers.find((o) => o.calls.some((c) => c.target === auxPane && c.opts && c.opts.attributeFilter && c.opts.attributeFilter.includes("style")));
  assert.ok(auxObs, "auxSplitAttrObs must observe aux-pane-split direct children style");
  auxPane._rectW = 360;
  auxObs.cb([{ type: "attributes", attributeName: "style", target: auxPane }]);
  assert.strictEqual(auxSplit.getAttribute("data-mgy-split-open"), null, "aux split sync must wait for rAF instead of running synchronously");
  while (rafQueue.length) rafQueue.shift()();
  assert.strictEqual(auxSplit.getAttribute("data-mgy-split-open"), "1", "rAF flush must update data-mgy-split-open");

  // 4. Verify relTimeTimer on "projects" tab updates badge without rebuilding #mgy-desktop-tasks-panel DOM
  const relTimer = intervals.find((x) => x.ms === 20000);
  assert.ok(relTimer, "20s relTimeTimer must be registered");
  const panel = document.getElementById("mgy-desktop-tasks-panel");
  const badge = document.getElementById("mgy-desktop-tasks-tab-count");
  assert.ok(panel && badge, "tasks panel and badge must be mounted");
  let panelRebuilt = false;
  Object.defineProperty(panel, "innerHTML", {
    get() { return ""; },
    set() { panelRebuilt = true; }
  });
  badge.textContent = "";
  relTimer.fn();
  assert.strictEqual(panelRebuilt, false, "relTimeTimer on projects tab must NOT rebuild hidden tasks panel DOM");
  assert.strictEqual(badge.textContent, "1", "relTimeTimer on projects tab must still refresh numeric badge count");

  console.log("TASKS_SMOOTHNESS_OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("TASKS_SMOOTHNESS_OK")) {
		t.Fatalf("tasks tab smoothness behavioral test failed: err=%v\n%s", err, string(out))
	}
}

func TestDesktopTasksTab_ProjectsFixedGroupAndHiddenHeaderToolbar(t *testing.T) {
	js := desktopTasksTabJS(i18n.LangZh)
	for _, needle := range []string{
		`window.localStorage.getItem("projectsGroupBy") !== "project"`,
		`window.localStorage.setItem("projectsGroupBy", "project")`,
		`window.localStorage.getItem("projectsFolderSortBy") !== "last_updated"`,
		`window.localStorage.setItem("projectsFolderSortBy", "last_updated")`,
		`"sidebar_collapsed_sections"`,
		`"mgy_ag_expanded_projects_v1"`,
		`mgy-projects-expand-toggle`,
		`function toggleAllProjectsExpanded()`,
		`function applyProjectsCollapsePolicy(sidebar)`,
		`function enforceProjectsGroupView(sidebar)`,
		`data-mgy-hide-main-sec`,
	} {
		if !strings.Contains(js, needle) {
			t.Fatalf("desktop_tasks_tab_script.go missing fixed project-view contract %q", needle)
		}
	}
	for _, cssNeedle := range []string{
		`[data-testid="conversation-list-sidebar"] [data-sidebar-section-drop-id="main-section-header"]`,
		`[data-testid="conversation-list-sidebar"] [data-testid="sidebar-add-project-button"]`,
		`[data-testid="conversation-list-sidebar"] [data-testid="customize-sidebar-button"]`,
	} {
		if !strings.Contains(desktopUnifiedThemeCSS, cssNeedle) {
			t.Fatalf("proxy_desktop_static.go missing hidden projects section-header CSS %q", cssNeedle)
		}
	}
}
