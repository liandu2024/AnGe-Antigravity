package proxy

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDesktopEngineSwitcher_BundledAndDesignGuards(t *testing.T) {
	bundle := getDesktopBundle()
	if bundle == nil || len(bundle.rawBody) == 0 {
		t.Fatal("getDesktopBundle returned empty bundle")
	}
	raw := string(bundle.rawBody)
	for _, want := range []string{
		"__MGY_DESKTOP_ENGINE_SWITCHER_LOADED__",
		"mgy-ag-engine-switcher",
		`setAttribute("data-no-i18n", "1")`,
		`setAttribute("data-agy-powertools-root", "1")`,
		"/chatgpt?thread=",
		"mgy-open-cascade",
		"mgy_active_engine",
		"env(safe-area-inset-top, 0px)",
		"padding-bottom: max(0px, env(safe-area-inset-bottom, 0px));",
		"background: #131C2E;",
		"background: #FAFAFA;",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("desktop bundle missing engine switcher token %q", want)
		}
	}

	lowerSwitcher := strings.ToLower(desktopEngineSwitcherScriptRaw)
	for _, banned := range []string{
		"#6366f1",
		"#4f46e5",
		"#5856d6",
		"#5e5ce6",
		"#8b5cf6",
		"transition: all",
		"transition:all",
	} {
		if strings.Contains(lowerSwitcher, banned) {
			t.Fatalf("desktop_engine_switcher.js contains banned token %q", banned)
		}
	}
	for _, r := range desktopEngineSwitcherScriptRaw {
		if r >= 0x1F300 && r <= 0x1FAFF {
			t.Fatalf("desktop_engine_switcher.js contains disallowed Emoji U+%04X", r)
		}
	}
}

func TestHandleDesktopIndex_NormalizesCrossEngineDeepLinkPath(t *testing.T) {
	ClearDesktopStaticCache()
	defer ClearDesktopStaticCache()

	const upstreamHTML = `<!doctype html><html lang="en"><head><title>Antigravity</title><link rel="icon" href="/icon.png"></head><body><div id="root"></div><script src="/main.js"></script></body></html>`
	p := &Proxy{
		activePort:  58900,
		activeToken: "tok-deep-link",
		shortClient: &http.Client{
			Transport: desktopStaticRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
					Body:       io.NopCloser(strings.NewReader(upstreamHTML)),
					Request:    req,
				}, nil
			}),
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/desktop/c/123e4567-e89b-12d3-a456-426614174000", nil)
	rec := httptest.NewRecorder()
	p.HandleDesktopIndex(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("HandleDesktopIndex status = %d", rec.Code)
	}
	html := rec.Body.String()
	for _, want := range []string{
		`window.__MGY_ENTRY_PATH__ = location.pathname;`,
		`location.pathname.indexOf("/desktop/c/") === 0`,
		`location.pathname.slice("/desktop".length)`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HandleDesktopIndex missing cross-engine deep-link normalizer snippet %q", want)
		}
	}
}

func TestDesktopEngineSwitcher_JSRuntimeBehavior(t *testing.T) {
	jsBin, err := exec.LookPath("node")
	if err != nil {
		const macJSC = "/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc"
		if st, statErr := os.Stat(macJSC); statErr == nil && !st.IsDir() {
			jsBin = macJSC
		} else {
			t.Skip("neither node nor JavaScriptCore jsc available")
		}
	}

	harness := fmt.Sprintf(`
const scriptSrc = %q;

function assertEq(actual, expected, msg) {
  if (actual !== expected) {
    throw new Error((msg || "assertEq failed") + ": got " + JSON.stringify(actual) + ", want " + JSON.stringify(expected));
  }
}
function assertOk(cond, msg) {
  if (!cond) {
    throw new Error(msg || "assertOk failed");
  }
}

let completed = false;

function createMockDOM(initialPath, initialSearch) {
  const storage = new Map();
  const elementsById = new Map();
  const swListeners = [];
  let assignedURL = "";
  let replacedURL = "";
  let delegatedCid = "";
  let busSubscriber = null;

  class MockElement {
    constructor(tag) {
      this.tagName = String(tag || "DIV").toUpperCase();
      this._id = "";
      this.className = "";
      this.textContent = "";
      this._innerHTML = "";
      this.style = {};
      this.attributes = new Map();
      this.children = [];
      this.parentNode = null;
      this.parentElement = null;
      this.isConnected = true;
      this.listeners = new Map();
      const self = this;
      this.classList = {
        _set: new Set(),
        add(...cls) { cls.forEach(c => this._set.add(c)); self.className = Array.from(this._set).join(" "); },
        remove(...cls) { cls.forEach(c => this._set.delete(c)); self.className = Array.from(this._set).join(" "); },
        contains(c) { return this._set.has(c); },
        toggle(c, force) {
          const has = force !== undefined ? !!force : !this._set.has(c);
          if (has) this._set.add(c); else this._set.delete(c);
          self.className = Array.from(this._set).join(" ");
          return has;
        }
      };
    }
    get id() { return this._id; }
    set id(v) {
      this._id = String(v || "");
      if (this._id) elementsById.set(this._id, this);
    }
    set innerHTML(val) {
      this._innerHTML = String(val || "");
      this.children = [];
      if (this._innerHTML.indexOf('id="mgy-ag-engine-trigger"') !== -1) {
        const btn = new MockElement("BUTTON");
        btn.id = "mgy-ag-engine-trigger";
        const dot = new MockElement("SPAN");
        dot.classList.add("mgy-ag-sw-dot", "is-ok");
        const name = new MockElement("SPAN");
        name.classList.add("mgy-ag-sw-name");
        name.textContent = "Antigravity";
        const badge = new MockElement("SPAN");
        badge.classList.add("mgy-ag-sw-badge", "is-hidden");
        btn.appendChild(dot);
        btn.appendChild(name);
        btn.appendChild(badge);
        this.appendChild(btn);
      }
    }
    get innerHTML() { return this._innerHTML; }
    setAttribute(k, v) {
      this.attributes.set(k, String(v));
      if (k === "id") this.id = String(v);
    }
    getAttribute(k) { return this.attributes.has(k) ? this.attributes.get(k) : null; }
    removeAttribute(k) { this.attributes.delete(k); }
    appendChild(ch) {
      if (ch.parentNode) ch.parentNode.removeChild(ch);
      ch.parentNode = this;
      ch.parentElement = this;
      ch.isConnected = true;
      this.children.push(ch);
      if (ch.id) elementsById.set(ch.id, ch);
      return ch;
    }
    insertBefore(ch, ref) {
      if (!ref) return this.appendChild(ch);
      if (ch.parentNode) ch.parentNode.removeChild(ch);
      const idx = this.children.indexOf(ref);
      ch.parentNode = this;
      ch.parentElement = this;
      ch.isConnected = true;
      if (idx >= 0) this.children.splice(idx, 0, ch);
      else this.children.push(ch);
      if (ch.id) elementsById.set(ch.id, ch);
      return ch;
    }
    removeChild(ch) {
      const idx = this.children.indexOf(ch);
      if (idx >= 0) this.children.splice(idx, 1);
      ch.parentNode = null;
      ch.parentElement = null;
      ch.isConnected = false;
      if (ch.id && elementsById.get(ch.id) === ch) elementsById.delete(ch.id);
      return ch;
    }
    get firstChild() { return this.children[0] || null; }
    get firstElementChild() { return this.children[0] || null; }
    get nextSibling() {
      if (!this.parentNode) return null;
      const idx = this.parentNode.children.indexOf(this);
      return idx >= 0 && idx + 1 < this.parentNode.children.length ? this.parentNode.children[idx + 1] : null;
    }
    addEventListener(ev, fn) {
      if (!this.listeners.has(ev)) this.listeners.set(ev, []);
      this.listeners.get(ev).push(fn);
    }
    click() {
      const fns = this.listeners.get("click") || [];
      fns.forEach(fn => fn({ preventDefault() {}, stopPropagation() {}, target: this }));
    }
    getBoundingClientRect() { return { left: 48, top: 8, right: 168, bottom: 38, width: 120, height: 30 }; }
    querySelector(sel) {
      if (sel.indexOf("#") === 0) return elementsById.get(sel.slice(1)) || null;
      if (sel.indexOf(".") === 0) {
        const cls = sel.slice(1);
        const walk = (node) => {
          for (const c of node.children) {
            if (c.classList.contains(cls)) return c;
            const found = walk(c);
            if (found) return found;
          }
          return null;
        };
        return walk(this);
      }
      return null;
    }
  }

  const docEl = new MockElement("HTML");
  const head = new MockElement("HEAD");
  const body = new MockElement("BODY");
  const shell = new MockElement("DIV");
  shell.classList.add("agy-inset-shell");
  const topLeft = new MockElement("DIV");
  topLeft.classList.add("absolute", "left-0", "top-0");
  const cluster = new MockElement("DIV");
  const hamburger = new MockElement("BUTTON");
  const brandSpan = new MockElement("SPAN");
  brandSpan.textContent = "AnGe-Gravity";
  cluster.appendChild(hamburger);
  cluster.appendChild(brandSpan);
  topLeft.appendChild(cluster);
  shell.appendChild(topLeft);
  body.appendChild(shell);

  let statusEngines = {
    enabledEngines: ["antigravity"],
    defaultEngine: "antigravity",
    antigravity: { enabled: true, healthy: true, pendingApprovals: 0 },
    chatgpt: { enabled: false, healthy: false, pendingApprovals: 0 }
  };

  const document = {
    readyState: "complete",
    hidden: false,
    cookie: "",
    documentElement: docEl,
    head,
    body,
    createElement(tag) { return new MockElement(tag); },
    getElementById(id) { return elementsById.get(id) || null; },
    querySelector(sel) {
      if (sel === ".agy-inset-shell") return shell;
      return null;
    },
    querySelectorAll(sel) {
      if (sel.indexOf("data-mgy-dual-brand-hidden") !== -1) {
        return brandSpan.getAttribute("data-mgy-dual-brand-hidden") === "1" ? [brandSpan] : [];
      }
      return [];
    },
    addEventListener() {}
  };

  const winListeners = new Map();
  const locationObj = {
    pathname: "/",
    search: initialSearch || "",
    protocol: "http:",
    host: "127.0.0.1:58900",
    origin: "http:" + "//" + "127.0.0.1:58900",
    assign(u) { assignedURL = u; },
    replace(u) { replacedURL = u; }
  };

  const localStorageObj = {
    getItem(k) { return storage.has(k) ? storage.get(k) : null; },
    setItem(k, v) { storage.set(k, String(v)); }
  };

  const navigatorObj = {
    serviceWorker: {
      addEventListener(ev, fn) { if (ev === "message") swListeners.push(fn); }
    }
  };

  const historyObj = { state: {}, pushState() {}, replaceState() {} };

  let accountStatus = 200;
  let accountBody = {session_id: "session-a", user: {id: "alice", acl_version: 1}};
  let checks = 0;
  const fetchFn = async (url) => {
    if (url === "/api/v1/auth/me") {
      checks++;
      return {ok: accountStatus === 200, status: accountStatus, json: async () => accountBody};
    }
    return {ok: true, json: async () => ({ engines: statusEngines })};
  };

  const windowObj = {
    __MGY_ENTRY_PATH__: initialPath || "/desktop",
    __MGY_ENTRY_SEARCH__: initialSearch || "",
    __agyOpenCascade(cid) { delegatedCid = cid; },
    __MGY_GET_EVENTS_BUS__() {
      return { subscribe(fn) { busSubscriber = fn; return () => {}; } };
    },
    innerWidth: 1280,
    innerHeight: 800,
    location: locationObj,
    localStorage: localStorageObj,
    navigator: navigatorObj,
    history: historyObj,
    matchMedia() { return { matches: false }; },
    fetch: fetchFn,
    addEventListener(ev, fn) {
      if (!winListeners.has(ev)) winListeners.set(ev, []);
      winListeners.get(ev).push(fn);
    },
    dispatchEvent(ev) {
      const type = ev && ev.type ? ev.type : String(ev || "");
      (winListeners.get(type) || []).forEach(fn => fn(ev));
    },
    emitMessage(data, origin) {
      (winListeners.get("message") || []).forEach(fn => fn({ origin: origin || locationObj.origin, data }));
    },
    requestAnimationFrame(fn) { fn(); }
  };
  windowObj.window = windowObj;
  windowObj.document = document;

  const runner = new Function(
    "window",
    "document",
    "location",
    "localStorage",
    "navigator",
    "history",
    "fetch",
    "requestAnimationFrame",
    scriptSrc
  );
  runner(
    windowObj,
    document,
    locationObj,
    localStorageObj,
    navigatorObj,
    historyObj,
    fetchFn,
    windowObj.requestAnimationFrame
  );

  return {
    windowObj,
    document,
    shell,
    cluster,
    hamburger,
    brandSpan,
    storage,
    setAccount: (status, body) => { accountStatus = status; accountBody = body; },
    getChecks: () => checks,
    getAssigned: () => assignedURL,
    getReplaced: () => replacedURL,
    getDelegated: () => delegatedCid,
    pushEngines: (eng) => { statusEngines = eng; if (busSubscriber) busSubscriber({ type: "beat", engines: eng }); },
    emitSW: (cid) => swListeners.forEach(fn => fn({ data: { type: "mgy-open-cascade", cascadeId: cid } }))
  };
}

function createMobileMockDOM(initialPath, initialSearch) {
  const elementsById = new Map();
  let busSubscriber = null;
  const winListeners = new Map();
  let mutationCallback = null;

  function matchesSingleSelector(el, rawSel) {
    const sel = rawSel.trim();
    if (!sel) return false;
    if (sel.indexOf("#") === 0) return el.id === sel.slice(1);
    if (sel.indexOf(".") === 0) return el.classList.contains(sel.slice(1));
    const exactTestId = sel.match(/^\[data-testid="([^"]+)"\]$/);
    if (exactTestId) return el.getAttribute("data-testid") === exactTestId[1];
    const btnAria = sel.match(/^button\[aria-label\*="([^"]+)"\]$/i);
    if (btnAria) {
      return el.tagName === "BUTTON" && String(el.getAttribute("aria-label") || "").indexOf(btnAria[1]) !== -1;
    }
    return el.tagName === sel.toUpperCase();
  }

  function queryInSubtree(root, selectorList) {
    const parts = String(selectorList || "").split(",").map(s => s.trim()).filter(Boolean);
    const walk = (node) => {
      for (const c of node.children) {
        for (const p of parts) {
          if (matchesSingleSelector(c, p)) return c;
        }
        const found = walk(c);
        if (found) return found;
      }
      return null;
    };
    return walk(root);
  }

  class MockElement {
    constructor(tag) {
      this.tagName = String(tag || "DIV").toUpperCase();
      this._id = "";
      this.className = "";
      this.textContent = "";
      this._innerHTML = "";
      this.style = {
        _props: new Map(),
        setProperty(k, v) { this._props.set(k, String(v)); },
        getPropertyValue(k) { return this._props.get(k) || ""; },
        removeProperty(k) { this._props.delete(k); }
      };
      this.attributes = new Map();
      this.children = [];
      this.parentNode = null;
      this.parentElement = null;
      this.isConnected = true;
      this.listeners = new Map();
      const self = this;
      this.classList = {
        _set: new Set(),
        add(...cls) { cls.forEach(c => this._set.add(c)); self.className = Array.from(this._set).join(" "); },
        remove(...cls) { cls.forEach(c => this._set.delete(c)); self.className = Array.from(this._set).join(" "); },
        contains(c) { return this._set.has(c); }
      };
    }
    get id() { return this._id; }
    set id(v) {
      this._id = String(v || "");
      if (this._id) elementsById.set(this._id, this);
    }
    set innerHTML(val) {
      this._innerHTML = String(val || "");
      this.children = [];
      if (this._innerHTML.indexOf('id="mgy-ag-engine-trigger"') !== -1) {
        const btn = new MockElement("BUTTON");
        btn.id = "mgy-ag-engine-trigger";
        const dot = new MockElement("SPAN");
        dot.classList.add("mgy-ag-sw-dot", "is-ok");
        const name = new MockElement("SPAN");
        name.classList.add("mgy-ag-sw-name");
        name.textContent = "Antigravity";
        const badge = new MockElement("SPAN");
        badge.classList.add("mgy-ag-sw-badge", "is-hidden");
        btn.appendChild(dot);
        btn.appendChild(name);
        btn.appendChild(badge);
        this.appendChild(btn);
      }
    }
    get innerHTML() { return this._innerHTML; }
    setAttribute(k, v) {
      this.attributes.set(k, String(v));
      if (k === "id") this.id = String(v);
    }
    getAttribute(k) { return this.attributes.has(k) ? this.attributes.get(k) : null; }
    removeAttribute(k) { this.attributes.delete(k); }
    appendChild(ch) {
      if (ch.parentNode) ch.parentNode.removeChild(ch);
      ch.parentNode = this;
      ch.parentElement = this;
      ch.isConnected = true;
      this.children.push(ch);
      if (ch.id) elementsById.set(ch.id, ch);
      return ch;
    }
    insertBefore(ch, ref) {
      if (!ref) return this.appendChild(ch);
      if (ch.parentNode) ch.parentNode.removeChild(ch);
      const idx = this.children.indexOf(ref);
      ch.parentNode = this;
      ch.parentElement = this;
      ch.isConnected = true;
      if (idx >= 0) this.children.splice(idx, 0, ch);
      else this.children.push(ch);
      if (ch.id) elementsById.set(ch.id, ch);
      return ch;
    }
    removeChild(ch) {
      const idx = this.children.indexOf(ch);
      if (idx >= 0) this.children.splice(idx, 1);
      ch.parentNode = null;
      ch.parentElement = null;
      ch.isConnected = false;
      if (ch.id && elementsById.get(ch.id) === ch) elementsById.delete(ch.id);
      return ch;
    }
    get firstChild() { return this.children[0] || null; }
    get firstElementChild() { return this.children[0] || null; }
    get nextSibling() {
      if (!this.parentNode) return null;
      const idx = this.parentNode.children.indexOf(this);
      return idx >= 0 && idx + 1 < this.parentNode.children.length ? this.parentNode.children[idx + 1] : null;
    }
    addEventListener(ev, fn) {
      if (!this.listeners.has(ev)) this.listeners.set(ev, []);
      this.listeners.get(ev).push(fn);
    }
    click() {
      const fns = this.listeners.get("click") || [];
      fns.forEach(fn => fn({ preventDefault() {}, stopPropagation() {}, target: this }));
    }
    getBoundingClientRect() { return { left: 12, top: 8, right: 152, bottom: 38, width: 140, height: 30 }; }
    querySelector(sel) { return queryInSubtree(this, sel); }
  }

  const docEl = new MockElement("HTML");
  const head = new MockElement("HEAD");
  const body = new MockElement("BODY");
  docEl.appendChild(head);
  docEl.appendChild(body);

  const mobileLayout = new MockElement("DIV");
  mobileLayout.setAttribute("data-testid", "mobile-layout");
  const mobileBar = new MockElement("DIV");
  mobileBar.setAttribute("data-testid", "mobile-title-bar");
  const leftSlot = new MockElement("DIV");
  const brandTitle = new MockElement("SPAN");
  brandTitle.textContent = "Antigravity";
  const actionBtn = new MockElement("BUTTON");
  leftSlot.appendChild(brandTitle);
  leftSlot.appendChild(actionBtn);
  mobileBar.appendChild(leftSlot);
  mobileLayout.appendChild(mobileBar);
  body.appendChild(mobileLayout);

  const dualEngines = {
    enabledEngines: ["antigravity", "chatgpt"],
    defaultEngine: "antigravity",
    antigravity: { enabled: true, healthy: true, pendingApprovals: 0 },
    chatgpt: { enabled: true, healthy: true, takeoverState: "attached", pendingApprovals: 0 }
  };

  const document = {
    readyState: "complete",
    hidden: false,
    cookie: "",
    documentElement: docEl,
    head,
    body,
    createElement(tag) { return new MockElement(tag); },
    getElementById(id) { return elementsById.get(id) || null; },
    querySelector(sel) { return queryInSubtree(docEl, sel); },
    querySelectorAll() { return []; },
    addEventListener() {}
  };

  const locationObj = {
    pathname: initialPath || "/desktop",
    search: initialSearch || "",
    protocol: "http:",
    host: "127.0.0.1:58900",
    assign() {},
    replace() {}
  };

  const historyObj = {
    state: {},
    pushState(st, _title, url) {
      this.state = st;
      if (typeof url === "string" && url) {
        const qIdx = url.indexOf("?");
        locationObj.pathname = qIdx === -1 ? url : url.slice(0, qIdx);
        locationObj.search = qIdx === -1 ? "" : url.slice(qIdx);
      }
    },
    replaceState(st, _title, url) {
      this.state = st;
      if (typeof url === "string" && url) {
        const qIdx = url.indexOf("?");
        locationObj.pathname = qIdx === -1 ? url : url.slice(0, qIdx);
        locationObj.search = qIdx === -1 ? "" : url.slice(qIdx);
      }
    }
  };

  class MockMutationObserver {
    constructor(cb) { mutationCallback = cb; }
    observe() {}
    disconnect() {}
  }

  const fetchFn = async () => ({
    ok: true,
    json: async () => ({ engines: dualEngines })
  });

  const windowObj = {
    __MGY_ENTRY_PATH__: initialPath || "/desktop",
    __MGY_ENTRY_SEARCH__: initialSearch || "",
    __MGY_GET_EVENTS_BUS__() {
      return { subscribe(fn) { busSubscriber = fn; return () => {}; } };
    },
    MutationObserver: MockMutationObserver,
    innerWidth: 390,
    innerHeight: 844,
    location: locationObj,
    localStorage: { getItem() { return null; }, setItem() {} },
    navigator: {},
    history: historyObj,
    matchMedia() { return { matches: false }; },
    fetch: fetchFn,
    addEventListener(ev, fn) {
      if (!winListeners.has(ev)) winListeners.set(ev, []);
      winListeners.get(ev).push(fn);
    },
    dispatchEvent(ev) {
      const type = ev && ev.type ? ev.type : String(ev || "");
      (winListeners.get(type) || []).forEach(fn => fn(ev));
    },
    requestAnimationFrame(fn) { fn(); }
  };
  windowObj.window = windowObj;
  windowObj.document = document;

  const runner = new Function(
    "window",
    "document",
    "location",
    "localStorage",
    "navigator",
    "history",
    "fetch",
    "requestAnimationFrame",
    "MutationObserver",
    scriptSrc
  );
  runner(
    windowObj,
    document,
    locationObj,
    windowObj.localStorage,
    windowObj.navigator,
    historyObj,
    fetchFn,
    windowObj.requestAnimationFrame,
    MockMutationObserver
  );

  return {
    document,
    mobileLayout,
    mobileBar,
    leftSlot,
    actionBtn,
    locationObj,
    historyObj,
    windowObj,
    MockElement,
    triggerMutation(target) {
      if (mutationCallback) mutationCallback([{ target: target || mobileBar }]);
    }
  };
}

let asyncError = null;
(async () => {
  const env = createMockDOM("/desktop", "");
  await Promise.resolve();
  await Promise.resolve();

  // 1. Single-engine mode: switcher automatically unmounts (all settings live in unified bottom-left Settings entry)
  assertEq(env.document.getElementById("mgy-ag-engine-switcher"), null, "single-engine mode must not mount platform switcher");
  assertEq(env.brandSpan.getAttribute("data-mgy-dual-brand-hidden"), null, "brandSpan remains visible when single-engine");

  // Programmatic forwarder delegates openGatewaySettingsModal -> window.__mgyOpenSettingsCenter({ topTab: "gateway", subTab })
  assertOk(typeof env.windowObj.__mgyOpenGatewaySettings === "function", "window.__mgyOpenGatewaySettings must be exposed");
  let delegatedOpenArg = null;
  let delegatedCloseCount = 0;
  env.windowObj.__mgyOpenSettingsCenter = (arg) => { delegatedOpenArg = arg; };
  env.windowObj.__mgyCloseUnifiedSettings = () => { delegatedCloseCount += 1; };
  env.windowObj.__mgyOpenGatewaySettings({ section: "appearance" });
  assertEq(delegatedOpenArg && delegatedOpenArg.topTab, "gateway", "gateway delegation must open gateway topTab");
  assertEq(delegatedOpenArg && delegatedOpenArg.subTab, "appearance", "section:appearance must map to subTab:appearance");

  // postMessage mgy:admin-close delegates to unified settings close
  env.windowObj.emitMessage({ type: "mgy:admin-close" });
  assertEq(delegatedCloseCount, 1, "mgy:admin-close postMessage must close unified settings modal");

  // 2. Dual-engine live event arrives (via mgy:admin-updated): switcher mounts at FIRST position, pending badge = 4
  env.windowObj.emitMessage({
    type: "mgy:admin-updated",
    kind: "engines",
    payload: {
      enabledEngines: ["antigravity", "chatgpt"],
      defaultEngine: "antigravity",
      antigravity: { enabled: true, healthy: true, pendingApprovals: 0 },
      chatgpt: { enabled: true, healthy: true, takeoverState: "attached", pendingApprovals: 4 }
    }
  });
  const sw = env.document.getElementById("mgy-ag-engine-switcher");
  assertOk(sw, "switcher must mount when both engines are enabled");
  assertEq(env.cluster.firstElementChild, sw, "PC desktop switcher MUST be firstElementChild before sidebar toggle");
  assertEq(env.cluster.children[1], env.hamburger, "hamburger button must follow switcher");
  assertEq(env.brandSpan.getAttribute("data-mgy-dual-brand-hidden"), "1", "brandSpan hidden when switcher mounted");
  const badge = sw.querySelector(".mgy-ag-sw-badge");
  assertEq(badge.textContent, "4", "pending badge count");
  assertEq(badge.classList.contains("is-hidden"), false, "pending badge visible");

  // Open dropdown & verify ONLY platform switch (ChatGPT · Codex) renders — AI Gateway Settings removed
  const trig = env.document.getElementById("mgy-ag-engine-trigger");
  trig.click();
  const switchBtn = env.document.getElementById("mgy-ag-switch-to-chatgpt");
  assertOk(switchBtn, "ChatGPT option must render in dual-engine popover");
  assertEq(env.document.getElementById("mgy-ag-open-gw-settings"), null, "AI Gateway Settings must NOT render in platform dropdown");
  switchBtn.click();
  assertEq(env.storage.get("mgy_active_engine"), "chatgpt", "active engine persisted");
  assertEq(env.getAssigned(), "/chatgpt", "switched to /chatgpt");

  // 3. Cross-engine notification deep-link: cx_ -> /chatgpt?thread=..., non-cx_ -> delegated
  env.windowObj.__agyOpenCascade("uuid-antigravity-123");
  assertEq(env.getDelegated(), "uuid-antigravity-123", "non-cx_ delegated to Antigravity");

  env.windowObj.__agyOpenCascade("cx_thr_codex_88");
  assertEq(env.getAssigned(), "/chatgpt?thread=thr_codex_88", "cx_ deep-linked to /chatgpt");

  env.emitSW("cx_thr_sw_99");
  assertEq(env.getAssigned(), "/chatgpt?thread=thr_sw_99", "SW mgy-open-cascade cx_ deep-linked");

  // 4. Turning off ChatGPT engine unmounts switcher cleanly and restores brandSpan
  env.pushEngines({
    enabledEngines: ["antigravity"],
    defaultEngine: "antigravity",
    antigravity: { enabled: true, healthy: true, pendingApprovals: 0 },
    chatgpt: { enabled: false, healthy: false, pendingApprovals: 3 }
  });
  assertEq(env.document.getElementById("mgy-ag-engine-switcher"), null, "switcher unmounts after disabling chatgpt");
  assertEq(env.brandSpan.getAttribute("data-mgy-dual-brand-hidden"), null, "brandSpan restored after disabling chatgpt");

  // 5. Mobile Home <-> Conversation Detail auto-hide & restore without fallbackFixed
  const mob = createMobileMockDOM("/desktop", "");
  await Promise.resolve();
  await Promise.resolve();

  const mobSwHome = mob.document.getElementById("mgy-ag-engine-switcher");
  assertOk(mobSwHome, "mobile home must mount switcher");
  assertEq(mob.leftSlot.firstElementChild, mobSwHome, "mobile home switcher must be first child in leftSlot");
  assertEq(mobSwHome.getAttribute("data-mgy-fallback"), null, "mobile home must not use fallbackFixed");

  // Enter conversation detail via back button DOM mutation
  const backBtn = new mob.MockElement("BUTTON");
  backBtn.setAttribute("data-testid", "mobile-back-to-home");
  mob.leftSlot.insertBefore(backBtn, mob.leftSlot.firstChild);
  mob.triggerMutation(mob.mobileBar);
  assertEq(mob.document.getElementById("mgy-ag-engine-switcher"), null, "mobile detail with back button must hide switcher");

  // Remove back button -> returns to mobile home and restores switcher immediately
  mob.leftSlot.removeChild(backBtn);
  mob.triggerMutation(mob.mobileBar);
  const mobSwRestored = mob.document.getElementById("mgy-ag-engine-switcher");
  assertOk(mobSwRestored, "returning to mobile home must restore switcher");
  assertEq(mobSwRestored.getAttribute("data-mgy-fallback"), null, "restored switcher must not be fallbackFixed");

  // Enter conversation detail via SPA history.pushState('/c/conv-1') even before back button renders
  mob.historyObj.pushState({}, "", "/c/conv-1");
  assertEq(mob.document.getElementById("mgy-ag-engine-switcher"), null, "mobile /c/conv-1 route must hide switcher without fallbackFixed");

  // Return to '/desktop' via history.pushState -> immediately restores switcher at leftSlot firstChild
  mob.historyObj.pushState({}, "", "/desktop");
  const mobSwAfterRouteBack = mob.document.getElementById("mgy-ag-engine-switcher");
  assertOk(mobSwAfterRouteBack, "pushState back to /desktop must restore mobile home switcher");
  assertEq(mob.leftSlot.firstElementChild, mobSwAfterRouteBack, "restored switcher placed first in leftSlot");
  assertEq(mobSwAfterRouteBack.getAttribute("data-mgy-fallback"), null, "never fallbackFixed");

  const session = createMockDOM("/desktop", "?tab=history");
  const sessionCheck = session.windowObj.__MGY_CHECK_DESKTOP_SESSION__;
  await sessionCheck();
  session.setAccount(503);
  assertEq(await sessionCheck(), true, "temporary errors must not suppress reconnect");
  assertEq(session.getReplaced(), "", "temporary outage must not redirect");
  session.windowObj.location.pathname = "/c/thread";
  session.windowObj.location.hash = "#last";
  session.setAccount(401);
  const before = session.getChecks();
  session.windowObj.dispatchEvent({ type: "pageshow", persisted: true });
  assertEq(await sessionCheck(), false, "revoke must suppress events reconnect");
  assertEq(session.getReplaced(), "/auth?next=" + encodeURIComponent("/c/thread?tab=history#last"), "preserve deep link on login");
  assertEq(await sessionCheck(), false, "closed session must stay closed");
  assertEq(session.getChecks(), before+1, "only one session check during redirect");

  const embed = createMockDOM("/desktop", "?mgy_settings_embed=antigravity");
  let parentURL = "";
  embed.windowObj.parent = {location: {
    origin: embed.windowObj.location.origin, pathname: "/chatgpt", search: "?thread=abc",
    replace(url) { parentURL = url; }
  }};
  await embed.windowObj.__MGY_CHECK_DESKTOP_SESSION__();
  embed.setAccount(401);
  assertEq(await embed.windowObj.__MGY_CHECK_DESKTOP_SESSION__(), false, "embedded socket must stop reconnecting");
  assertEq(parentURL, "/auth?next=" + encodeURIComponent("/chatgpt?thread=abc"), "login must preserve the parent workbench");
  assertEq(embed.getReplaced(), "", "do not render a login page inside settings");

  const changed = createMockDOM("/desktop", "?tab=one");
  await changed.windowObj.__MGY_CHECK_DESKTOP_SESSION__();
  changed.setAccount(200, {session_id: "session-b", user: {id: "bob", acl_version: 1}});
  changed.windowObj.dispatchEvent({ type: "storage", key: "agy_account_changed_v2" });
  await Promise.resolve();
  await Promise.resolve();
  assertEq(changed.getReplaced(), "/?tab=one", "account switch must reload the workbench");
  assertEq(changed.windowObj.__MGY_AUTH_ME__.user.id, "alice", "old view must not adopt the new identity");

  for (const allowed of [false, true]) {
    const root = createMockDOM("/", "");
    root.storage.set("mgy_active_engine", "chatgpt");
    root.setAccount(200, {session_id: "session-a", user: {id: "alice", acl_version: 1},
      effective_platforms: {antigravity: true, chatgpt: allowed}});
    root.pushEngines({antigravity: {enabled: true}, chatgpt: {enabled: true}});
    assertEq(root.getReplaced(), "", "wait for the signed-in member before applying platform preferences");
    await root.windowObj.__MGY_CHECK_DESKTOP_SESSION__();
    assertEq(root.getReplaced(), allowed ? "/chatgpt" : "", "respect the current member's platform permissions");
  }

  completed = true;
})().catch(err => {
  asyncError = err;
});

if (typeof drainMicrotasks === "function") {
  drainMicrotasks();
}
if (asyncError) {
  throw asyncError;
}
`, desktopEngineSwitcherScriptRaw)

	var cmd *exec.Cmd
	if strings.HasSuffix(jsBin, "/jsc") {
		tmpFile, err := os.CreateTemp(t.TempDir(), "switcher-harness-*.js")
		if err != nil {
			t.Fatalf("create temp harness: %v", err)
		}
		if _, err := tmpFile.WriteString(harness + "\nif (!completed) { throw new Error('async test did not finish'); }\n"); err != nil {
			t.Fatalf("write temp harness: %v", err)
		}
		_ = tmpFile.Close()
		cmd = exec.Command(jsBin, tmpFile.Name())
	} else {
		cmd = exec.Command(jsBin, "-e", harness+"\nprocess.on('beforeExit', () => { if (!completed) { process.exit(2); } });\n")
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("desktop_engine_switcher JS runtime test failed (%s): %v\n%s", jsBin, err, string(out))
	}
}
