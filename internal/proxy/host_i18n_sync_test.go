package proxy

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestRewriteSidecarHTMLWithLangSwarmLocalization(t *testing.T) {
	sample := []byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <title>Swarm</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Google+Sans+Flex">
  <link rel="stylesheet" href="/styles.css">
</head>
<body>
  <div id="board" data-testid="swarm-board">
    <button data-tab="overview">Overview</button>
    <button data-tab="feed">Board</button>
    <button data-tab="members">Members</button>
    <button data-tab="graph">Graph</button>
  </div>
</body>
</html>`)

	zhHTML := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangZh))
	if !strings.Contains(zhHTML, "window.__MGY_SIDECAR_PREFIX__") {
		t.Fatalf("expected sidecar prefix shim to be injected")
	}
	if !strings.Contains(zhHTML, "window.__MGY_SIDECAR_L10N__") {
		t.Fatalf("expected sidecar l10n script to be injected for zh")
	}
	for _, want := range []string{"概览", "消息板", "成员", "关系图", "已完成任务", "刚刚发出消息", "正在等待", "匀速回放", "蜂巢"} {
		if !strings.Contains(zhHTML, want) {
			t.Fatalf("expected Swarm zh translation %q in injected sidecar script", want)
		}
	}

	enHTML := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangEn))
	if strings.Contains(enHTML, "window.__MGY_SIDECAR_L10N__") {
		t.Fatalf("expected en sidecar HTML not to inject l10n script")
	}

	// Self-localized usage-monitor sidecar must not be double-localized.
	umSample := []byte(`<!DOCTYPE html><html><head><title>Usage Monitor</title></head><body><div data-um-root="1"></div></body></html>`)
	umHTML := string(rewriteSidecarHTMLWithLang(umSample, "/gateway/sidecar-ui/usage-monitor/panel", i18n.LangZh))
	if strings.Contains(umHTML, "window.__MGY_SIDECAR_L10N__") {
		t.Fatalf("expected usage-monitor sidecar to be skipped from double localization")
	}
}

func TestHostI18nSyncLoadsLocalPackAndBundleFallback(t *testing.T) {
	tmpHome := t.TempDir()
	packDir := filepath.Join(tmpHome, ".gemini", "antigravity", "sidecar_data", "usage-monitor", "panel", "data", "host-i18n", "packs")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	packJSON := `{
		"locale": "zh-CN",
		"version": "1.0.9",
		"base": {
			"exact": {
				"Overview": "概览",
				"Custom Host Label": "本机自定义译文",
				"unsafe_id": "不应替换"
			},
			"patterns": []
		},
		"modes": {
			"deep": {
				"exact": {
					"Even pacing": "匀速回放"
				},
				"patterns": []
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(packDir, "zh-CN.json"), []byte(packJSON), 0o644); err != nil {
		t.Fatalf("write pack: %v", err)
	}

	t.Setenv("HOME", tmpHome)
	hostI18nCacheMu.Lock()
	hostI18nCache = make(map[string]*cachedHostI18nPack)
	hostI18nCacheMu.Unlock()
	t.Cleanup(func() {
		hostI18nCacheMu.Lock()
		hostI18nCache = make(map[string]*cachedHostI18nPack)
		hostI18nCacheMu.Unlock()
	})

	if tr, ok := lookupHostI18nBundleLiteral(i18n.LangZh, "Custom Host Label"); !ok || tr != "本机自定义译文" {
		t.Fatalf("expected synced host-i18n literal, got ok=%v tr=%q", ok, tr)
	}
	if _, ok := lookupHostI18nBundleLiteral(i18n.LangZh, "unsafe_id"); ok {
		t.Fatalf("expected snake_case identifier to be filtered out from main.js bundle sync")
	}

	// Verify LocalizeMainJSForLang uses synced host-i18n pack in safe UI child context but never in === compare.
	jsIn := []byte(`F.createElement("span",null,"Custom Host Label"); if (x==="Custom Host Label") {}`)
	jsOut := string(LocalizeMainJSForLang(jsIn, i18n.LangZh))
	if !strings.Contains(jsOut, `F.createElement("span",null,"本机自定义译文")`) {
		t.Fatalf("expected safe UI child literal to translate via host-i18n pack, got: %s", jsOut)
	}
	if !strings.Contains(jsOut, `if (x==="Custom Host Label")`) {
		t.Fatalf("expected === compare operand to stay untouched, got: %s", jsOut)
	}
}

func TestHostI18nDesktopSettingsAndBrowserLocalization(t *testing.T) {
	// Run with empty HOME so built-in desktop settings/browser dictionaries are verified without a host pack.
	t.Setenv("HOME", t.TempDir())
	hostI18nCacheMu.Lock()
	hostI18nCache = make(map[string]*cachedHostI18nPack)
	hostI18nCacheMu.Unlock()
	t.Cleanup(func() {
		hostI18nCacheMu.Lock()
		hostI18nCache = make(map[string]*cachedHostI18nPack)
		hostI18nCacheMu.Unlock()
	})

	// 1. Static main.js literal pass translates new Browser settings phrases across zh / zh-Hant / ja
	sample := []byte(`
		const a = F.createElement("h1",null,"Browser Subagent");
		const b = F.createElement("p",null,"Configure built-in browser, link opening, and browser subagent preferences.");
		const c = F.createElement("span",null,"Browser JavaScript execution policy");
		const d = F.createElement("span",null,"Browser actuation rules");
		const e = { placeholder: "Search settings" };
	`)
	for _, tc := range []struct {
		lang  string
		wants []string
	}{
		{i18n.LangZh, []string{"浏览器子智能体", "配置内置浏览器、链接打开方式与浏览器子智能体偏好。", "浏览器 JavaScript 执行策略", "浏览器操作规则", "搜索设置"}},
		{i18n.LangZhHant, []string{"瀏覽器子代理", "設定內建瀏覽器、連結開啟方式與瀏覽器子代理偏好設定。", "瀏覽器 JavaScript 執行策略", "瀏覽器操控規則", "搜尋設定"}},
		{i18n.LangJa, []string{"ブラウザサブエージェント", "内蔵ブラウザ、リンクの開き方、ブラウザサブエージェントの設定を行います。", "ブラウザ JavaScript 実行ポリシー", "ブラウザ操作ルール", "設定を検索"}},
	} {
		out := string(LocalizeMainJSForLang(sample, tc.lang))
		for _, w := range tc.wants {
			if !strings.Contains(out, w) {
				t.Errorf("LocalizeMainJSForLang[%s] missing %q, got: %s", tc.lang, w, out)
			}
		}
		domJS := desktopHostI18nSyncJS(tc.lang)
		if strings.Contains(domJS, "`") || strings.Contains(strings.ToLower(domJS), "</script") {
			t.Fatalf("desktopHostI18nSyncJS(%s) contains unsafe backtick or script close", tc.lang)
		}
		for _, w := range tc.wants {
			if !strings.Contains(domJS, w) {
				t.Errorf("desktopHostI18nSyncJS[%s] missing %q", tc.lang, w)
			}
		}
	}

	if desktopHostI18nSyncJS(i18n.LangEn) != "" {
		t.Fatalf("expected empty desktopHostI18nSyncJS for en")
	}

	// 2. Runtime Node DOM simulation: settings sidebar + placeholder + browser page translate,
	// while data-testid, #mgy-ange-settings-panel, and external project folder named "Models" stay untouched.
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	domJS := desktopHostI18nSyncJS(i18n.LangZh)
	cmdCheck := exec.Command(nodePath, "--check", "-")
	cmdCheck.Stdin = strings.NewReader(domJS)
	if out, err := cmdCheck.CombinedOutput(); err != nil {
		t.Fatalf("node --check failed for desktopHostI18nSyncJS: %v\n%s", err, string(out))
	}

	harness := `
const assert = require("assert");
class N {
  constructor(t, tag) {
    this.nodeType = t;
    this.tagName = tag ? tag.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attrs = {};
    this.className = "";
    this._v = "";
  }
  get id() { return this.attrs.id || ""; }
  set id(v) { this.attrs.id = String(v); }
  get nodeValue() { return this._v; }
  set nodeValue(v) { this._v = String(v); }
  get textContent() { return this.nodeType === 3 ? this._v : this.childNodes.map(c => c.textContent).join(""); }
  set textContent(v) { this.childNodes = []; const tn = new N(3); tn.nodeValue = String(v); this.appendChild(tn); }
  appendChild(c) { c.parentElement = this; this.childNodes.push(c); return c; }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (s === "input[placeholder]") return this.tagName === "INPUT" && this.getAttribute("placeholder") !== null;
      const m = /^\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/.exec(s);
      if (m) return this.getAttribute(m[1]) === (m[2] ?? m[3]);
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
    const walk = (n) => { for (const c of n.childNodes) { if (c.nodeType === 1) { if (c.matches(sel)) out.push(c); walk(c); } } };
    walk(this);
    return out;
  }
}

const docEl = new N(1, "html");
const body = new N(1, "body");
docEl.appendChild(body);

// External project named "Models" outside settings dialog
const extProj = new N(1, "span");
extProj.textContent = "Models";
body.appendChild(extProj);

// Settings dialog
const dialog = new N(1, "div");
dialog.setAttribute("role", "dialog");
const sidebar = new N(1, "div");
sidebar.setAttribute("data-testid", "settings-sidebar");
const searchInput = new N(1, "input");
searchInput.setAttribute("placeholder", "Search settings");
sidebar.appendChild(searchInput);

const navLabels = ["General", "Appearance", "Shortcuts", "Notifications", "Models", "Browser"];
const navBtns = {};
for (const lbl of navLabels) {
  const b = new N(1, "button");
  b.setAttribute("data-testid", "settings-nav-item-" + lbl);
  const sp = new N(1, "span");
  sp.textContent = lbl;
  b.appendChild(sp);
  sidebar.appendChild(b);
  navBtns[lbl] = b;
}
dialog.appendChild(sidebar);

const rightPane = new N(1, "div");
const h1 = new N(1, "h1"); h1.textContent = "Browser Subagent";
const sub = new N(1, "p"); sub.textContent = "Configure built-in browser, link opening, and browser subagent preferences.";
const r1 = new N(1, "div"); r1.textContent = "Browser JavaScript execution policy";
const r2 = new N(1, "div"); r2.textContent = "Browser actuation rules";
rightPane.appendChild(h1); rightPane.appendChild(sub); rightPane.appendChild(r1); rightPane.appendChild(r2);

const angePanel = new N(1, "div");
angePanel.id = "mgy-ange-settings-panel";
const angeText = new N(1, "span"); angeText.textContent = "Browser";
angePanel.appendChild(angeText);
rightPane.appendChild(angePanel);

dialog.appendChild(rightPane);
body.appendChild(dialog);

global.NodeFilter = { SHOW_TEXT: 4 };
global.window = global;
global.document = {
  readyState: "complete",
  documentElement: docEl,
  body,
  createTreeWalker: (root) => {
    const list = [];
    const walk = (n) => { if (n.nodeType === 3) list.push(n); for (const c of n.childNodes) walk(c); };
    walk(root);
    let idx = 0;
    return { nextNode: () => (idx < list.length ? list[idx++] : null) };
  }
};
` + domJS + `
assert.strictEqual(searchInput.getAttribute("placeholder"), "搜索设置");
assert.strictEqual(navBtns.General.textContent, "常规");
assert.strictEqual(navBtns.Appearance.textContent, "外观");
assert.strictEqual(navBtns.Shortcuts.textContent, "快捷键");
assert.strictEqual(navBtns.Notifications.textContent, "通知");
assert.strictEqual(navBtns.Models.textContent, "模型");
assert.strictEqual(navBtns.Browser.textContent, "浏览器");
assert.strictEqual(navBtns.Browser.getAttribute("data-testid"), "settings-nav-item-Browser", "data-testid must never be mutated");
assert.strictEqual(h1.textContent, "浏览器子智能体");
assert.strictEqual(sub.textContent, "配置内置浏览器、链接打开方式与浏览器子智能体偏好。");
assert.strictEqual(r1.textContent, "浏览器 JavaScript 执行策略");
assert.strictEqual(r2.textContent, "浏览器操作规则");
assert.strictEqual(extProj.textContent, "Models", "external project folder named Models must not be renamed");
assert.strictEqual(angeText.textContent, "Browser", "#mgy-ange-settings-panel must stay protected");
console.log("HOST_I18N_SETTINGS_OK");
`
	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node host-i18n settings simulation failed: %v\n%s", err, string(out))
	}
	if !bytes.Contains(out, []byte("HOST_I18N_SETTINGS_OK")) {
		t.Fatalf("unexpected simulation output: %s", string(out))
	}
}
