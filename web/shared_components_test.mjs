import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const uiPrefsSrc = fs.readFileSync(path.join(__dirname, "js", "ui-prefs.js"), "utf8");
const tooltipSrc = fs.readFileSync(path.join(__dirname, "js", "tooltip.js"), "utf8");
const customSelectSrc = fs.readFileSync(path.join(__dirname, "js", "custom-select.js"), "utf8");
const lightboxSrc = fs.readFileSync(path.join(__dirname, "js", "lightbox.js"), "utf8");
const nextPromptBarSrc = fs.readFileSync(path.join(__dirname, "js", "next-prompt-bar.js"), "utf8");

function createDOMSandbox(opts = {}) {
  const storageMap = opts.storage || new Map();
  const timers = new Map();
  let nextTimerId = 1;
  let systemDark = Boolean(opts.systemDark);
  const mediaListeners = [];
  const winListeners = new Map();
  const docListeners = new Map();
  const fetchCalls = [];
  const cookieJar = new Map();

  function parseCookieWrite(raw) {
    const str = String(raw || "");
    const parts = str.split(";").map((s) => s.trim());
    if (!parts.length) return;
    const eq = parts[0].indexOf("=");
    if (eq < 0) return;
    const name = parts[0].slice(0, eq).trim();
    const val = parts[0].slice(eq + 1).trim();
    const maxAgeZero = parts.some((p) => /^max-age=0$/i.test(p));
    if (maxAgeZero || val === "") {
      cookieJar.delete(name);
    } else {
      cookieJar.set(name, val);
    }
  }

  function serializeCookies() {
    return [...cookieJar.entries()].map(([k, v]) => `${k}=${v}`).join("; ");
  }

  function matchesSingleSelector(el, sel) {
    if (!el || el.nodeType !== 1 || !sel) return false;
    const s = sel.trim();
    if (s === ":focus-visible") return doc.activeElement === el;
    if (s.startsWith("#")) return el.id === s.slice(1);
    if (s.startsWith(".")) return el.classList.contains(s.slice(1));
    const attrMatch = /^([a-zA-Z0-9_-]*)\[([a-zA-Z0-9_-]+)(?:="([^"]*)")?\]$/.exec(s);
    if (attrMatch) {
      const [, tagPart, attrName, attrVal] = attrMatch;
      if (tagPart && el.tagName.toLowerCase() !== tagPart.toLowerCase()) return false;
      if (!el.hasAttribute(attrName)) return false;
      if (attrVal !== undefined) return el.getAttribute(attrName) === attrVal;
      return true;
    }
    return el.tagName.toLowerCase() === s.toLowerCase();
  }

  function matchesAnySelector(el, selectorList) {
    return String(selectorList || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean)
      .some((s) => matchesSingleSelector(el, s));
  }

  function walkDescendants(root, out = []) {
    if (!root || !Array.isArray(root.children)) return out;
    for (const ch of root.children) {
      out.push(ch);
      walkDescendants(ch, out);
    }
    return out;
  }

  function makeElement(tagName) {
    const tag = String(tagName || "div").toUpperCase();
    const attrs = new Map();
    const classes = new Set();
    const listeners = new Map();
    const styleProps = new Map();
    const children = [];
    let text = "";
    let html = "";
    let rect = { left: 100, top: 120, right: 260, bottom: 152, width: 160, height: 32 };

    const style = {
      setProperty(k, v) {
        styleProps.set(k, String(v));
        style[k] = String(v);
      },
      getPropertyValue(k) {
        return styleProps.get(k) || style[k] || "";
      },
    };

    const el = {
      nodeType: 1,
      tagName: tag,
      id: "",
      type: "",
      disabled: false,
      dataset: {},
      style,
      children,
      parentNode: null,
      parentElement: null,
      offsetWidth: 160,
      offsetHeight: 32,
      clientWidth: 160,
      scrollWidth: 160,
      clientHeight: 32,
      scrollHeight: 32,
      get isConnected() {
        let cur = el;
        while (cur) {
          if (cur === doc.documentElement || cur === doc.body || cur === doc.head) return true;
          cur = cur.parentNode;
        }
        return false;
      },
      get className() {
        return [...classes].join(" ");
      },
      set className(v) {
        classes.clear();
        String(v || "")
          .split(/\s+/)
          .filter(Boolean)
          .forEach((c) => classes.add(c));
      },
      get textContent() {
        if (children.length > 0 && !text) {
          return children.map((c) => c.textContent || "").join("");
        }
        return text;
      },
      set textContent(v) {
        text = String(v == null ? "" : v);
        children.forEach((c) => {
          c.parentNode = null;
          c.parentElement = null;
        });
        children.length = 0;
      },
      get innerHTML() {
        return html;
      },
      set innerHTML(v) {
        html = String(v == null ? "" : v);
      },
      get title() {
        return attrs.get("title") || "";
      },
      set title(v) {
        if (v === "" || v == null) {
          attrs.set("title", String(v || ""));
        } else {
          attrs.set("title", String(v));
        }
      },
      classList: {
        add(...ns) {
          ns.filter(Boolean).forEach((n) => classes.add(n));
        },
        remove(...ns) {
          ns.forEach((n) => classes.delete(n));
        },
        contains(n) {
          return classes.has(n);
        },
        toggle(n, force) {
          const should = force === undefined ? !classes.has(n) : Boolean(force);
          if (should) classes.add(n);
          else classes.delete(n);
          return should;
        },
      },
      setAttribute(k, v) {
        const val = String(v);
        attrs.set(k, val);
        if (k === "id") el.id = val;
        if (k === "class") el.className = val;
        if (k.startsWith("data-")) {
          const camel = k
            .slice(5)
            .replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          el.dataset[camel] = val;
        }
      },
      getAttribute(k) {
        if (k === "id" && el.id) return el.id;
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) {
        if (k === "id" && el.id) return true;
        return attrs.has(k);
      },
      removeAttribute(k) {
        attrs.delete(k);
        if (k === "id") el.id = "";
      },
      appendChild(child) {
        if (!child) return child;
        if (child.parentNode) {
          child.remove();
        }
        child.parentNode = el;
        child.parentElement = el;
        children.push(child);
        return child;
      },
      removeChild(child) {
        const idx = children.indexOf(child);
        if (idx >= 0) {
          children.splice(idx, 1);
          child.parentNode = null;
          child.parentElement = null;
        }
        return child;
      },
      remove() {
        if (el.parentNode) {
          el.parentNode.removeChild(el);
        }
      },
      contains(target) {
        let cur = target;
        while (cur) {
          if (cur === el) return true;
          cur = cur.parentNode;
        }
        return false;
      },
      matches(sel) {
        return matchesAnySelector(el, sel);
      },
      closest(sel) {
        let cur = el;
        while (cur && cur.nodeType === 1) {
          if (matchesAnySelector(cur, sel)) return cur;
          cur = cur.parentElement;
        }
        return null;
      },
      querySelector(sel) {
        const all = walkDescendants(el);
        return all.find((n) => matchesAnySelector(n, sel)) || null;
      },
      querySelectorAll(sel) {
        const all = walkDescendants(el);
        return all.filter((n) => matchesAnySelector(n, sel));
      },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      removeEventListener(type, fn) {
        const arr = listeners.get(type);
        if (!arr) return;
        const idx = arr.indexOf(fn);
        if (idx >= 0) arr.splice(idx, 1);
      },
      dispatchEvent(ev) {
        const payload = Object.assign(
          {
            target: el,
            currentTarget: el,
            defaultPrevented: false,
            preventDefault() {
              this.defaultPrevented = true;
            },
            stopPropagation() {},
            stopImmediatePropagation() {},
          },
          ev || {}
        );
        const own = [...(listeners.get(payload.type) || [])];
        own.forEach((fn) => fn(payload));
        return !payload.defaultPrevented;
      },
      click() {
        el.dispatchEvent({ type: "click", target: el });
      },
      focus() {
        doc.activeElement = el;
      },
      setRect(nextRect) {
        rect = Object.assign({}, rect, nextRect);
        if (nextRect.width !== undefined) el.offsetWidth = nextRect.width;
        if (nextRect.height !== undefined) el.offsetHeight = nextRect.height;
      },
      getBoundingClientRect() {
        return Object.assign({}, rect);
      },
    };
    return el;
  }

  const doc = {
    readyState: "complete",
    activeElement: null,
    documentElement: null,
    head: null,
    body: null,
    get cookie() {
      return serializeCookies();
    },
    set cookie(v) {
      parseCookieWrite(v);
    },
    createElement: (t) => makeElement(t),
    createElementNS: (_ns, t) => makeElement(t),
    getElementById(id) {
      const roots = [doc.head, doc.body, doc.documentElement].filter(Boolean);
      for (const r of roots) {
        if (r.id === id) return r;
        const hit = walkDescendants(r).find((n) => n.id === id);
        if (hit) return hit;
      }
      return null;
    },
    querySelector(sel) {
      return doc.documentElement.querySelector(sel);
    },
    querySelectorAll(sel) {
      return doc.documentElement.querySelectorAll(sel);
    },
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = docListeners.get(type);
      if (!arr) return;
      const idx = arr.indexOf(fn);
      if (idx >= 0) arr.splice(idx, 1);
    },
    dispatchDocEvent(type, extra = {}) {
      const ev = Object.assign(
        {
          type,
          defaultPrevented: false,
          preventDefault() {
            this.defaultPrevented = true;
          },
          stopPropagation() {},
          stopImmediatePropagation() {},
        },
        extra
      );
      for (const fn of [...(docListeners.get(type) || [])]) {
        fn(ev);
      }
      return ev;
    },
  };

  doc.documentElement = makeElement("html");
  doc.head = makeElement("head");
  doc.body = makeElement("body");
  doc.documentElement.appendChild(doc.head);
  doc.documentElement.appendChild(doc.body);

  const defaultFetch = async (url, init = {}) => {
    fetchCalls.push({
      url: String(url),
      method: (init.method || "GET").toUpperCase(),
      keepalive: Boolean(init.keepalive),
      body: init.body ? JSON.parse(init.body) : null,
    });
    return {
      ok: true,
      status: 200,
      json: async () => ({}),
    };
  };

  const baseHref = ["ht" + "tp:", "", "local-gw", "chatgpt?lang=en"].join("/");

  const win = {
    innerWidth: opts.innerWidth || 1280,
    innerHeight: opts.innerHeight || 800,
    document: doc,
    localStorage: {
      getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
      setItem: (k, v) => storageMap.set(k, String(v)),
      removeItem: (k) => storageMap.delete(k),
    },
    location: {
      href: baseHref,
      replace(u) {
        this.href = String(u);
      },
    },
    matchMedia(query) {
      return {
        media: query,
        get matches() {
          return query.includes("dark") ? systemDark : false;
        },
        addEventListener(_ev, fn) {
          mediaListeners.push(fn);
        },
      };
    },
    getComputedStyle() {
      return { overflowX: "visible", overflowY: "visible", textOverflow: "clip" };
    },
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = winListeners.get(type);
      if (!arr) return;
      const idx = arr.indexOf(fn);
      if (idx >= 0) arr.splice(idx, 1);
    },
    dispatchWinEvent(type, extra = {}) {
      const ev = Object.assign({ type }, extra);
      for (const fn of [...(winListeners.get(type) || [])]) {
        fn(ev);
      }
    },
    fetch: async (url, init = {}) => {
      if (!opts.fetch) return defaultFetch(url, init);
      fetchCalls.push({
        url: String(url),
        method: (init.method || "GET").toUpperCase(),
        keepalive: Boolean(init.keepalive),
        body: init.body ? JSON.parse(init.body) : null,
      });
      return opts.fetch(url, init);
    },
    CustomEvent: class CustomEvent {
      constructor(type, init = {}) {
        this.type = type;
        this.bubbles = Boolean(init.bubbles);
        this.detail = init.detail;
      }
    },
    Event: class Event {
      constructor(type, init = {}) {
        this.type = type;
        this.bubbles = Boolean(init.bubbles);
      }
    },
    setTimeout(fn, ms) {
      const id = nextTimerId++;
      timers.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    URL,
    URLSearchParams,
    Promise,
    JSON,
    Math,
    Date,
    Number,
    String,
    Boolean,
    Array,
    Object,
    RegExp,
    Error,
    encodeURIComponent,
    decodeURIComponent,
  };
  win.window = win;
  win.globalThis = win;

  return {
    win,
    doc,
    storageMap,
    cookieJar,
    timers,
    fetchCalls,
    makeElement,
    setSystemDark(next) {
      systemDark = Boolean(next);
      mediaListeners.forEach((fn) => fn({ matches: systemDark }));
    },
    runTimers() {
      for (const [id, entry] of [...timers.entries()]) {
        timers.delete(id);
        entry.fn();
      }
    },
  };
}

test("AgyUIPrefs: 6-tier corner radius formula (r=0, r=18, r=32, clamp), theme switching, language persistence, remote init, storage sync, and optimistic rollback", async () => {
  let failSavePrefs = false;
  const h = createDOMSandbox({
    systemDark: false,
    fetch: async (url, init = {}) => {
      const m = (init.method || "GET").toUpperCase();
      if (m === "GET" && url === "/gateway/ui-prefs") {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            globalCornerRadius: 22,
            sendMessageShortcut: "modEnter",
            completedTaskDismissMinutes: 45,
          }),
        };
      }
      if (m === "GET" && url === "/gateway/ui-preferences") {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            appTheme: "dark",
            appLanguage: "ja",
            updatedAtMs: 1700000005000,
          }),
        };
      }
      if (m === "PUT" && url === "/gateway/ui-prefs" && failSavePrefs) {
        return {
          ok: false,
          status: 500,
          json: async () => ({ error: "disk write error" }),
        };
      }
      return {
        ok: true,
        status: 200,
        json: async () => (init.body ? JSON.parse(init.body) : {}),
      };
    },
  });

  vm.runInNewContext(uiPrefsSrc, h.win);
  const prefs = h.win.AgyUIPrefs;
  assert.ok(prefs, "window.AgyUIPrefs must be defined");

  // 1) Immediate default radius=18 applied on load
  const rootStyle = h.doc.documentElement.style;
  assert.equal(rootStyle.getPropertyValue("--agy-radius-base"), "18px");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-field"), "18px");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-card"), "19px");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-panel"), "21px");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-micro"), "8px");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-shell"), "29px");

  // 2) Boundary r=0 -> all 6 tiers strictly 0px
  const t0 = { ...prefs.applyRadius(0) };
  assert.deepEqual(t0, {
    radius: 0,
    base: "0px",
    field: "0px",
    card: "0px",
    panel: "0px",
    micro: "0px",
    shell: "0px",
  });
  assert.equal(rootStyle.getPropertyValue("--agy-radius-shell"), "0px");

  // 3) Boundary r=32 and clamping above 32 / below 0
  const t32 = { ...prefs.applyRadius(99) };
  assert.deepEqual(t32, {
    radius: 32,
    base: "32px",
    field: "32px",
    card: "33px",
    panel: "35px",
    micro: "8px",
    shell: "42px",
  });
  assert.equal(prefs.computeRadiusTiers(-5).radius, 0);

  // 4) Explicit light / dark / system theme switching + matchMedia listener
  prefs.applyTheme("dark");
  assert.equal(h.doc.documentElement.getAttribute("data-theme"), "dark");
  assert.equal(h.doc.documentElement.classList.contains("dark"), true);
  assert.equal(rootStyle.getPropertyValue("color-scheme"), "dark");
  assert.equal(h.storageMap.get("mgy_ui_theme_v1"), "dark");

  prefs.applyTheme("light");
  assert.equal(h.doc.documentElement.getAttribute("data-theme"), "light");
  assert.equal(h.doc.documentElement.classList.contains("dark"), false);
  assert.equal(rootStyle.getPropertyValue("color-scheme"), "light");

  prefs.applyTheme("system");
  assert.equal(h.doc.documentElement.getAttribute("data-theme"), "light");
  h.setSystemDark(true);
  assert.equal(h.doc.documentElement.getAttribute("data-theme"), "dark");
  assert.equal(h.doc.documentElement.classList.contains("dark"), true);

  // 5) Language contract: zh -> mgy_lang=zh, localStorage=zh-CN, POST /gateway/ui-preferences with keepalive:true; auto clears cookie
  h.fetchCalls.length = 0;
  const langRes = await prefs.applyLanguage("zh");
  assert.equal(langRes.ok, true);
  assert.equal(prefs.getLanguage(), "zh");
  assert.equal(h.cookieJar.get("mgy_lang"), "zh");
  assert.equal(h.storageMap.get("antigravity_language"), "zh-CN");
  assert.equal(h.fetchCalls.length, 1);
  assert.equal(h.fetchCalls[0].url, "/gateway/ui-preferences");
  assert.equal(h.fetchCalls[0].method, "POST");
  assert.equal(h.fetchCalls[0].keepalive, true);
  assert.deepEqual({ ...h.fetchCalls[0].body }, { appLanguage: "zh-CN" });

  await prefs.applyLanguage("auto");
  assert.equal(h.cookieJar.has("mgy_lang"), false);
  assert.equal(h.storageMap.has("antigravity_language"), false);
  assert.equal(h.fetchCalls.at(-1).body.appLanguage, "system");

  // 6) init() merges remote /gateway/ui-prefs and /gateway/ui-preferences & notifies subscriber
  const events = [];
  const unsub = prefs.subscribe((snap, reason) => events.push({ snap, reason }));
  const initSnap = await prefs.init();
  assert.equal(initSnap.globalCornerRadius, 22);
  assert.equal(initSnap.sendMessageShortcut, "modEnter");
  assert.equal(initSnap.completedTaskDismissMinutes, 45);
  assert.equal(initSnap.appTheme, "dark");
  assert.equal(initSnap.language, "ja");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-base"), "22px");
  assert.ok(events.some((e) => e.reason === "remote"));

  // Cross-tab storage sync
  h.storageMap.set("mgy_ui_prefs_v1", JSON.stringify({ globalCornerRadius: 14 }));
  h.win.dispatchWinEvent("storage", { key: "mgy_ui_prefs_v1" });
  assert.equal(rootStyle.getPropertyValue("--agy-radius-base"), "14px");

  // 7) savePrefs optimistic apply & rollback on backend error
  failSavePrefs = true;
  const failedSave = await prefs.savePrefs({ globalCornerRadius: 28 });
  assert.equal(failedSave.ok, false);
  assert.match(failedSave.error, /disk write error/);
  assert.equal(prefs.getState().globalCornerRadius, 14, "failed savePrefs must roll back optimistic radius");
  assert.equal(rootStyle.getPropertyValue("--agy-radius-base"), "14px");
  // 8) Same-device AntiGravity live theme (mgy_ag_live_theme_v1) takes precedence over stale remote appTheme from other devices
  const hDevice = createDOMSandbox({
    systemDark: true,
    fetch: async (url) => {
      if (url === "/gateway/ui-prefs") {
        return { ok: true, status: 200, json: async () => ({ globalCornerRadius: 18 }) };
      }
      if (url === "/gateway/ui-preferences") {
        return {
          ok: true,
          status: 200,
          json: async () => ({ appTheme: "light", appLanguage: "system", updatedAtMs: 1798236003634 }),
        };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    },
  });
  hDevice.storageMap.set("mgy_ui_theme_v1", "light");
  hDevice.storageMap.set("mgy_ag_live_theme_v1", "dark");
  vm.runInNewContext(uiPrefsSrc, hDevice.win);
  const alignedSnap = await hDevice.win.AgyUIPrefs.init();
  assert.equal(alignedSnap.resolvedTheme, "dark", "same-device AntiGravity dark theme must override stale remote light appTheme");
  assert.equal(hDevice.doc.documentElement.getAttribute("data-theme"), "dark");
  unsub();
});

test("AgySelect: zero <select> DOM, declarative mount (.value, .options, events), keyboard navigation, and viewport flip positioning", () => {
  const h = createDOMSandbox({ innerWidth: 640, innerHeight: 420 });
  vm.runInNewContext(customSelectSrc, h.win);
  const AgySelect = h.win.AgySelect;
  assert.ok(AgySelect, "window.AgySelect must be defined");

  const trigger = h.makeElement("button");
  trigger.id = "model-picker";
  trigger.setRect({ left: 540, top: 380, right: 632, bottom: 412, width: 92, height: 32 });
  h.doc.body.appendChild(trigger);

  const changeEvents = [];
  trigger.addEventListener("change", (ev) => {
    changeEvents.push(ev.detail ? ev.detail.value : trigger.value);
  });

  const ctrl = AgySelect.mount(trigger, {
    options: [
      { type: "group", label: "主选模型" },
      { value: "gpt-5.4", label: "GPT-5.4", subtitle: "高精度推理", badge: "推荐" },
      { value: "gpt-5.4-mini", label: "GPT-5.4 Mini", subtitle: "低延迟" },
      { value: "legacy", label: "Legacy", disabled: true },
    ],
    value: "gpt-5.4",
    footer: { label: "查看额度使用", onClick: () => changeEvents.push("footer-clicked") },
  });

  // Zero <select> or <option> HTML tags anywhere in document
  assert.equal(h.doc.querySelectorAll("select").length, 0, "must never create <select> DOM");
  assert.equal(h.doc.querySelectorAll("option").length, 0, "must never create <option> DOM");

  assert.equal(trigger.value, "gpt-5.4");
  assert.equal(trigger.dataset.value, "gpt-5.4");
  assert.equal(trigger.options.length, 3);
  assert.equal(trigger.selectedIndex, 0);
  assert.ok(trigger.textContent.includes("GPT-5.4"));

  // Click trigger to open popover -> flips to top because bottom=412 is near innerHeight=420
  trigger.click();
  assert.equal(AgySelect.isOpen(), true);
  assert.equal(trigger.classList.contains("is-open"), true);
  assert.equal(trigger.getAttribute("aria-expanded"), "true");

  const pop = h.doc.getElementById("mgy-sc-select-popover");
  assert.ok(pop, "popover #mgy-sc-select-popover must be mounted");
  assert.equal(pop.getAttribute("data-placement"), "top", "near-bottom trigger must flip popover to top");
  const leftPx = parseInt(pop.style.left, 10);
  assert.ok(leftPx >= 8 && leftPx + 160 <= 640 - 8, `popover left (${leftPx}) must be clamped inside viewport`);

  // Keyboard navigation: ArrowDown skips disabled item / wraps cleanly, Enter selects gpt-5.4-mini
  h.doc.dispatchDocEvent("keydown", { key: "ArrowDown" });
  h.doc.dispatchDocEvent("keydown", { key: "Enter" });

  assert.equal(AgySelect.isOpen(), false, "Enter selection must close popover");
  assert.equal(trigger.value, "gpt-5.4-mini");
  assert.equal(trigger.dataset.value, "gpt-5.4-mini");
  assert.equal(trigger.selectedIndex, 1);
  assert.deepEqual(changeEvents, ["gpt-5.4-mini"]);

  // Reopen & press Escape -> closes without changing value and restores focus to trigger
  ctrl.open();
  assert.equal(AgySelect.isOpen(), true);
  h.doc.dispatchDocEvent("keydown", { key: "Escape" });
  assert.equal(AgySelect.isOpen(), false);
  assert.equal(h.doc.activeElement, trigger);

  // Programmatic setOptions + setValue
  ctrl.setOptions(["low", "medium", "high"], "high");
  assert.equal(trigger.value, "high");
  assert.equal(trigger.options.length, 3);
  ctrl.destroy();

  // Imperative open() supports leadingIcon (Antigravity folder icon parity) and AgySelect.isOpenFor(trigger)
  const projBtn = h.makeElement("button");
  projBtn.id = "proj-trigger";
  h.doc.body.appendChild(projBtn);
  AgySelect.open({
    trigger: projBtn,
    preferPlacement: "top",
    value: "/workspace/new-chat",
    items: [
      {
        value: "/workspace/new-chat",
        label: "new-chat",
        leadingIcon: '<svg width="14" height="14"></svg>',
      },
    ],
  });
  assert.equal(AgySelect.isOpenFor(projBtn), true);
  assert.equal(projBtn.classList.contains("is-open"), true);
  assert.equal(projBtn.getAttribute("aria-expanded"), "true");
  assert.equal(AgySelect.isOpenFor(trigger), false);
  const projPop = h.doc.getElementById("mgy-sc-select-popover");
  assert.ok(projPop.querySelector(".mgy-sc-select-leading"), "leadingIcon must mount .mgy-sc-select-leading before option title");
  assert.ok(projPop.querySelector(".mgy-sc-select-check"), "selected project must render trailing checkmark");
  // Calling AgySelect.open() a second time on the same open trigger auto-toggles closed & syncs aria-expanded
  const toggledRes = AgySelect.open({ trigger: projBtn, items: [{ value: "/workspace/new-chat", label: "new-chat" }] });
  assert.equal(toggledRes, null, "2nd direct AgySelect.open() on same trigger must toggle closed");
  assert.equal(AgySelect.isOpenFor(projBtn), false);
  assert.equal(projBtn.classList.contains("is-open"), false);
  assert.equal(projBtn.getAttribute("aria-expanded"), "false");
});

test("AgyLightbox: [data-testid='media-modal'] DOM contract, single & multi-image gallery switching, zoom clamping, and Escape/close callback", () => {
  const h = createDOMSandbox();
  vm.runInNewContext(lightboxSrc, h.win);
  const AgyLightbox = h.win.AgyLightbox;
  assert.ok(AgyLightbox, "window.AgyLightbox must be defined");

  const openerBtn = h.makeElement("button");
  h.doc.body.appendChild(openerBtn);

  let closedCount = 0;
  AgyLightbox.open({
    items: [
      { src: "/api/v1/files/raw?path=/a.png", title: "a.png", filename: "a.png" },
      { src: "/api/v1/files/raw?path=/b.png", title: "b.png", filename: "b.png" },
      { src: "/api/v1/files/raw?path=/c.png", title: "c.png", filename: "c.png" },
    ],
    index: 1,
    triggerEl: openerBtn,
    onClose: () => {
      closedCount += 1;
    },
  });

  assert.equal(AgyLightbox.isOpen(), true);
  const root = h.doc.getElementById("mgy-media-lightbox-root");
  assert.ok(root, "lightbox root must mount");
  assert.ok(root.querySelector('[data-testid="modal-backdrop"]'));
  assert.ok(root.querySelector('[data-testid="media-modal"]'));
  assert.ok(root.querySelector('[data-testid="media-modal-header"]'));
  assert.ok(root.querySelector('[data-testid="media-modal-download"]'));
  assert.ok(root.querySelector('[data-testid="media-modal-close"]'));
  assert.ok(root.querySelector('[data-testid="media-modal-stage"]'));
  assert.ok(root.querySelector('[data-testid="media-modal-zoom-controls"]'));

  const img = root.querySelector('[data-testid="media-modal-image"]');
  const counter = root.querySelector('[data-testid="media-modal-counter"]');
  const titlePill = root.querySelector('[data-testid="media-modal-filename"]');
  assert.equal(img.getAttribute("src"), "/api/v1/files/raw?path=/b.png");
  assert.equal(titlePill.textContent, "b.png");
  assert.equal(counter.textContent, "2 / 3");

  // Gallery navigation via ArrowRight -> wraps 2 -> 3 -> 1
  h.doc.dispatchDocEvent("keydown", { key: "ArrowRight" });
  assert.equal(counter.textContent, "3 / 3");
  assert.equal(img.getAttribute("src"), "/api/v1/files/raw?path=/c.png");

  root.querySelector('[data-testid="media-modal-next"]').click();
  assert.equal(counter.textContent, "1 / 3");
  assert.equal(img.getAttribute("src"), "/api/v1/files/raw?path=/a.png");

  // Mouse wheel zoom works across both stage and modal container with preventDefault & single handling
  const resetDefaultBtn = root.querySelector('[data-testid="mgy-media-modal-reset-default"]');
  assert.ok(resetDefaultBtn, "footer must render [data-testid='mgy-media-modal-reset-default'] button to the right of zoom controls");
  assert.equal(resetDefaultBtn.textContent, "恢复默认");
  assert.equal(resetDefaultBtn.disabled, true, "reset-default button must start disabled at 100%");

  let wheelPrevented = false;
  const modalNode = root.querySelector('[data-testid="media-modal"]');
  modalNode.dispatchEvent({
    type: "wheel",
    deltaY: -120,
    deltaMode: 0,
    clientX: 400,
    clientY: 300,
    preventDefault() { wheelPrevented = true; },
    stopPropagation() {},
  });
  assert.equal(wheelPrevented, true, "wheel event on media-modal must preventDefault");
  assert.ok(AgyLightbox.getState().zoom > 1.2, "scrolling wheel up must zoom in image");
  assert.equal(resetDefaultBtn.disabled, false, "reset-default button must activate when zoom != 100%");
  const afterUpZoom = AgyLightbox.getState().zoom;
  modalNode.dispatchEvent({
    type: "wheel",
    deltaY: 120,
    deltaMode: 0,
    clientX: 400,
    clientY: 300,
    preventDefault() {},
    stopPropagation() {},
  });
  assert.ok(AgyLightbox.getState().zoom < afterUpZoom, "scrolling wheel down must zoom out image");
  assert.equal(resetDefaultBtn.disabled, true, "scrolling back to 100% must re-disable reset-default button");

  // Zoom clamping [0.25, 8] + reset-default button state + reset + click-blank-to-close

  AgyLightbox.zoomTo(50);
  assert.equal(AgyLightbox.getState().zoom, 8);
  assert.equal(root.querySelector('[data-testid="media-modal-zoom-reset"]').textContent, "800%");
  assert.equal(root.querySelector('[data-testid="media-modal-zoom-in"]').disabled, true);
  assert.equal(resetDefaultBtn.disabled, false);

  AgyLightbox.zoomTo(0.01);
  assert.equal(AgyLightbox.getState().zoom, 0.25);
  assert.equal(root.querySelector('[data-testid="media-modal-zoom-out"]').disabled, true);
  assert.equal(resetDefaultBtn.disabled, false);

  resetDefaultBtn.click();
  assert.equal(AgyLightbox.getState().zoom, 1);
  assert.equal(root.querySelector('[data-testid="media-modal-zoom-reset"]').textContent, "100%");
  assert.equal(resetDefaultBtn.disabled, true, "reset-default button must become disabled/greyed out at 100%");

  // Re-zoom and verify Escape closes modal, invokes onClose, and restores focus to triggerEl
  AgyLightbox.zoomTo(1.5);
  assert.equal(resetDefaultBtn.disabled, false);
  h.doc.dispatchDocEvent("keydown", { key: "0" });
  assert.equal(AgyLightbox.getState().zoom, 1);
  assert.equal(resetDefaultBtn.disabled, true);

  h.doc.dispatchDocEvent("keydown", { key: "Escape" });
  assert.equal(AgyLightbox.isOpen(), false);
  assert.equal(h.doc.getElementById("mgy-media-lightbox-root"), null);
  assert.equal(closedCount, 1);
  assert.equal(h.doc.activeElement, openerBtn);

  // Re-open and verify clicking blank stage area closes lightbox (even while zoomed > 100%)
  AgyLightbox.open({ src: "/api/v1/files/raw?uri=file:///solo.png", title: "solo.png", triggerEl: openerBtn });
  const root2 = h.doc.getElementById("mgy-media-lightbox-root");
  assert.equal(root2.querySelector('[data-testid="mgy-media-modal-reset-default"]').disabled, true, "new lightbox must start disabled at 100%");
  AgyLightbox.zoomTo(1.6);
  assert.equal(root2.querySelector('[data-testid="mgy-media-modal-reset-default"]').disabled, false);
  root2.querySelector('[data-testid="media-modal-stage"]').dispatchEvent({ type: "click", target: root2.querySelector('[data-testid="media-modal-stage"]'), preventDefault() {}, stopPropagation() {} });
  assert.equal(AgyLightbox.isOpen(), false, "clicking blank area around image must close lightbox");

  // Single-finger horizontal swipe switches gallery images and mobile nav buttons stay vertically centered
  const styleEl = h.doc.getElementById("mgy-media-lightbox-style");
  assert.ok(styleEl && !styleEl.textContent.includes("top: auto;"), "mobile lightbox prev/next buttons must stay vertically centered (never bottom-pinned)");
  AgyLightbox.open({
    items: [
      { src: "/api/v1/files/raw?uri=file:///swipe1.png", title: "swipe1.png" },
      { src: "/api/v1/files/raw?uri=file:///swipe2.png", title: "swipe2.png" },
    ],
    index: 0,
    triggerEl: openerBtn,
  });
  const root3 = h.doc.getElementById("mgy-media-lightbox-root");
  const stage3 = root3.querySelector('[data-testid="media-modal-stage"]');
  stage3.dispatchEvent({ type: "touchstart", touches: [{ clientX: 280, clientY: 300 }], preventDefault() {}, stopPropagation() {} });
  stage3.dispatchEvent({ type: "touchmove", touches: [{ clientX: 180, clientY: 306 }], preventDefault() {}, stopPropagation() {} });
  stage3.dispatchEvent({ type: "touchend", touches: [], preventDefault() {}, stopPropagation() {} });
  assert.equal(AgyLightbox.getState().index, 1, "swiping left must advance to next image");
  stage3.dispatchEvent({ type: "touchstart", touches: [{ clientX: 120, clientY: 300 }], preventDefault() {}, stopPropagation() {} });
  stage3.dispatchEvent({ type: "touchmove", touches: [{ clientX: 240, clientY: 305 }], preventDefault() {}, stopPropagation() {} });
  stage3.dispatchEvent({ type: "touchend", touches: [], preventDefault() {}, stopPropagation() {} });
  assert.equal(AgyLightbox.getState().index, 0, "swiping right must go back to previous image");
  AgyLightbox.close();
});

test("AgyTooltip: absorbs native [title] into data-mgy-tip, shows after 110ms hover delay, flips near top edge, and hides on click/hide()", () => {
  const h = createDOMSandbox();
  const iconBtn = h.makeElement("button");
  iconBtn.setAttribute("title", "刷新设备状态");
  iconBtn.setAttribute("aria-label", "刷新设备状态");
  iconBtn.setRect({ left: 100, top: 6, right: 132, bottom: 38, width: 32, height: 32 });
  h.doc.body.appendChild(iconBtn);

  vm.runInNewContext(tooltipSrc, h.win);
  const AgyTooltip = h.win.AgyTooltip;
  assert.ok(AgyTooltip, "window.AgyTooltip must be defined");

  // Initial scrub on install() must absorb [title] -> [data-mgy-tip] and remove native title
  assert.equal(iconBtn.hasAttribute("title"), false, "native title attribute must be stripped");
  assert.equal(iconBtn.getAttribute("data-mgy-tip"), "刷新设备状态");

  // Dynamic element with native [title] hovered via pointerover also gets absorbed & shown after 110ms
  const dynBtn = h.makeElement("button");
  dynBtn.setAttribute("title", "复制连接地址");
  dynBtn.setRect({ left: 200, top: 6, right: 232, bottom: 38, width: 32, height: 32 });
  h.doc.body.appendChild(dynBtn);

  h.doc.dispatchDocEvent("pointerover", { target: dynBtn, pointerType: "mouse" });
  assert.equal(dynBtn.hasAttribute("title"), false);
  assert.equal(dynBtn.getAttribute("data-mgy-tip"), "复制连接地址");
  assert.equal(AgyTooltip.isVisible(), false, "must wait 110ms before initial reveal");

  h.runTimers();
  assert.equal(AgyTooltip.isVisible(), true);
  const tipEl = h.doc.getElementById("mgy-global-tooltip");
  assert.ok(tipEl);
  assert.equal(tipEl.textContent, "复制连接地址");
  assert.equal(tipEl.classList.contains("is-visible"), true);
  assert.equal(tipEl.getAttribute("data-placement"), "bottom", "target at top=6px must flip tooltip below");

  // Click immediately hides tooltip
  h.doc.dispatchDocEvent("click", { target: dynBtn });
  assert.equal(AgyTooltip.isVisible(), false);
  assert.equal(tipEl.classList.contains("is-visible"), false);
});

test("/admin unification: anti-flicker --agy-radius-shell + theme init, shared scripts order, zero native title attributes, 4-layer Deep Slate-Blue dark palette, and switch/seg geometry", () => {
  const adminHTML = fs.readFileSync(path.join(__dirname, "admin.html"), "utf8");
  const adminCSS = fs.readFileSync(path.join(__dirname, "admin.css"), "utf8");
  const adminJS = fs.readFileSync(path.join(__dirname, "admin.js"), "utf8");

  // 1) admin.html anti-flicker head script & script order
  assert.ok(adminHTML.includes("--agy-radius-shell"), "admin.html inline script must compute --agy-radius-shell");
  assert.ok(adminHTML.includes("mgy_ui_theme_v1"), "admin.html inline script must read mgy_ui_theme_v1");
  const idxToast = adminHTML.indexOf('/js/toast.js');
  const idxPrefs = adminHTML.indexOf('/js/ui-prefs.js');
  const idxTip = adminHTML.indexOf('/js/tooltip.js');
  const idxAdmin = adminHTML.indexOf('/admin.js');
  assert.ok(idxToast > 0 && idxPrefs > idxToast && idxTip > idxPrefs && idxAdmin > idxTip, "shared JS modules must load before admin.js");
  assert.equal(/\stitle="/i.test(adminHTML), false, "admin.html must migrate all native title attributes to data-mgy-tip");
  assert.ok(adminHTML.includes('data-mgy-tip="'), "admin.html must use data-mgy-tip");

  // 2) admin.css 4-layer Deep Slate-Blue dark palette & component alignment
  const lowCSS = adminCSS.toLowerCase();
  for (const oldHex of ["#0b0c0e", "#141519", "#1d1f25"]) {
    assert.equal(lowCSS.includes(oldHex), false, `admin.css must not retain legacy dark hex ${oldHex}`);
  }
  for (const reqToken of [
    "#131c2e",
    "#1e293b",
    "#263449",
    "#2b3b52",
    "rgba(148, 179, 218, 0.22)",
    "rgba(148, 179, 218, 0.28)",
    "rgba(148, 179, 218, 0.32)",
    "rgba(148, 179, 218, 0.38)",
    "#edf2f7",
    "#cbd5e1",
    "#a8b8cc",
    "#94a3b8",
    "#2dd4bf",
    "html:not([data-theme=\"light\"])",
    "width: 40px;",
    "height: 22px;",
    "translatex(18px)",
    "var(--agy-radius-panel, 21px)",
  ]) {
    assert.ok(lowCSS.includes(reqToken.toLowerCase()), `admin.css missing required Antigravity token/rule: ${reqToken}`);
  }
  assert.equal(lowCSS.includes("transition: all") || lowCSS.includes("transition:all"), false);

  // 3) admin.js calls AgyUIPrefs.init() & uses data-mgy-tip instead of dot.title
  assert.ok(adminJS.includes("window.AgyUIPrefs.init()"), "admin.js must initialize AgyUIPrefs on startup");
  assert.equal(adminJS.includes('dot.title ='), false, "admin.js must use data-mgy-tip instead of dot.title");
});

test("/admin v2 role-split sidebar (用户与权限 / OIDC 登录 / 个人安全与会话), compact #card-appearance, hash routing, ?embed=1 mode & zero retired E2EE/QR assets", () => {
  const adminHTML = fs.readFileSync(path.join(__dirname, "admin.html"), "utf8");
  const adminCSS = fs.readFileSync(path.join(__dirname, "admin.css"), "utf8");
  const adminJS = fs.readFileSync(path.join(__dirname, "admin.js"), "utf8");

  // 1) Shared scripts load before admin.js; retired e2ee.js is absent
  assert.equal(adminHTML.includes("/js/e2ee.js"), false, "admin.html must not load retired /js/e2ee.js");
  const idxToast = adminHTML.indexOf('/js/toast.js?v=2');
  const idxPrefs = adminHTML.indexOf('/js/ui-prefs.js?v=6');
  const idxTip = adminHTML.indexOf('/js/tooltip.js?v=2');
  const idxSelect = adminHTML.indexOf('/js/custom-select.js?v=10');
  const idxAdmin = adminHTML.indexOf('/admin.js?v=18');
  assert.ok(
    idxToast > 0 && idxPrefs > idxToast && idxTip > idxPrefs && idxSelect > idxTip && idxAdmin > idxSelect,
    "admin.html must load toast.js?v=2 -> ui-prefs.js?v=6 -> tooltip.js?v=2 -> custom-select.js?v=10 -> admin.js?v=18"
  );
  assert.ok(adminHTML.includes('href="/admin.css?v=18"'), "admin.html must load /admin.css?v=18");
  assert.ok(
    adminHTML.includes('<meta name="theme-color" content="#fafafa" media="(prefers-color-scheme: light)" />') &&
      adminHTML.includes('<meta name="theme-color" content="#131c2e" media="(prefers-color-scheme: dark)" />'),
    "admin.html must declare light/dark theme-color metas matching app shell"
  );

  // 2) Zero native <select> and zero native title= in admin.html; unified role-split sidebar navigation
  assert.equal(/<select\b/i.test(adminHTML), false, "admin.html must have zero native <select>");
  assert.equal(/\stitle="/i.test(adminHTML), false, "admin.html must have zero native title=");
  for (const hook of [
    'id="admin-nav-wrap"',
    'id="admin-nav-indicator"',
    'data-gw-tab="engines"',
    'data-gw-tab="users"',
    'data-gw-tab="oidc"',
    'data-gw-tab="network"',
    'data-gw-tab="appearance"',
    'data-gw-tab="system"',
    'data-gw-tab="security"',
    'data-gw-tab="about"',
    'id="users-pending-pill"',
    "接入平台",
    "用户与权限",
    "OIDC 登录",
    "网络地址",
    "外观与任务",
    "提醒与文件限制",
    "我的信息",
    'id="profile-form"',
    'id="me-profile-display-name"',
    'id="me-profile-email"',
    'id="me-oidc-goto-config-btn"',
    "关于",
    'id="card-engines"',
    'id="card-users"',
    'id="card-oidc"',
    'id="card-network"',
    'id="card-appearance"',
    "主题模式",
    "全局圆角",
    "恢复默认",
    "控件",
    "卡片",
    "面板",
    "保留时间",
    "发送快捷键",
    "Enter 发送",
    'id="embed-close-btn"',
  ]) {
    assert.ok(adminHTML.includes(hook), `admin.html missing unified sidebar / appearance / RBAC / embed hook: ${hook}`);
  }
  assert.equal(adminHTML.includes("appearance-columns"), false, "#card-appearance must not use tall 2-col .appearance-columns");
  assert.equal(adminHTML.includes("radius-preview-panel"), false, "#card-appearance must not render tall .radius-preview-panel box");

  // 3) admin.css unified sidebar layout, single-column settings cards, universal input coverage, and embed/unified-embed rules
  assert.match(adminCSS, /\.mgy-sc-sidebar\s*\{[^}]*width:\s*224px/s, "admin.css must align 224px left sidebar with project settings center");
  assert.ok(
    adminCSS.includes(".input-wrap input") && adminCSS.includes('input[type="email"]') && adminCSS.includes('input[type="search"]'),
    "admin.css must style .input-wrap input as well as email/search inputs uniformly"
  );
  assert.match(
    adminCSS,
    /\.mgy-sc-acct-footer\s*\{[^}]*height:\s*68px[^}]*border-top:\s*1px\s+solid\s+var\(--border\)/s,
    "admin.css .mgy-sc-acct-footer must align 1:1 with 68px full-bleed sidebar account footer"
  );
  assert.ok(adminCSS.includes("is-embed"), "admin.css must style ?embed=1 mode");
  assert.ok(adminCSS.includes("is-unified-embed"), "admin.css must hide duplicate topbar under ?embed=1&unified=1");

  // 4) admin.js tab switching, hash/tab routing, postMessage bridge, AgySelect, cookie-only auth (zero localStorage token)
  assert.ok(adminJS.includes("setActiveGatewayTab") || adminJS.includes("switchGatewayTab"), "admin.js must implement gateway sidebar tab switching");
  assert.ok(adminJS.includes("users-pending-pill"), "admin.js must sync #users-pending-pill badge");
  assert.ok(adminJS.includes("appearance") && adminJS.includes("users") && adminJS.includes("oidc") && adminJS.includes("system") && adminJS.includes("about"), "admin.js must handle all unified v2 tabs");
  assert.ok(adminJS.includes("mgy:admin-close"), "admin.js must post mgy:admin-close");
  assert.ok(adminJS.includes("mgy:admin-meta"), "admin.js must post mgy:admin-meta with live port/version");
  assert.ok(adminJS.includes("mgy:admin-navigate"), "admin.js must accept parent mgy:admin-navigate messages");
  assert.ok(adminJS.includes("mgy:admin-updated"), "admin.js must post mgy:admin-updated on preference/engine updates");
  assert.ok(adminJS.includes("AgySelect"), "admin.js must use shared AgySelect for completedTaskDismissMinutes and file limits");
  assert.equal(
    /localStorage\.setItem\([^)]*session_token|sessionStorage\.setItem\([^)]*session_token|localStorage\.setItem\([^)]*adminSession/i.test(adminJS),
    false,
    "admin.js must NEVER store session tokens in localStorage or sessionStorage"
  );

  // 5) AgyUIPrefs exposes getPrefs() alias alongside getState()
  const h = createDOMSandbox();
  vm.runInNewContext(uiPrefsSrc, h.win);
  assert.equal(typeof h.win.AgyUIPrefs.getPrefs, "function", "AgyUIPrefs must expose getPrefs()");
  assert.equal(h.win.AgyUIPrefs.getPrefs().completedTaskDismissMinutes, 30);
});

test("/admin unified modal embed & responsive layout: ?unified=1 hides duplicate topbar, standalone keeps logout & back links, mobile switches to horizontal pills, and iOS safe-area is preserved", () => {
  const adminHTML = fs.readFileSync(path.join(__dirname, "admin.html"), "utf8");
  const adminCSS = fs.readFileSync(path.join(__dirname, "admin.css"), "utf8");
  const chatgptCSS = fs.readFileSync(path.join(__dirname, "_chatgpt", "assets", "app.css"), "utf8");

  // 1) Unified embed hides duplicate topbar; standalone keeps topbar + logout inside security tab
  assert.match(
    adminCSS,
    /html\.is-unified-embed\s+\.top-bar[^{]*\{[^}]*display:\s*none\s*!important/s,
    "admin.css must hide standalone .top-bar under html.is-unified-embed"
  );
  assert.ok(adminHTML.includes('id="logout-btn"'), "admin.html must keep #logout-btn in security settings");
  assert.ok(adminHTML.includes('id="change-password-form"'), "admin.html must embed inline #change-password-form in security settings");

  // 2) Mobile (< 840px) hides 224px sidebar and reveals horizontal .mgy-sc-mobile-pills + safe-area padding
  assert.match(
    adminCSS,
    /@media\s*\(max-width:\s*839px\)\s*\{[\s\S]*?\.mgy-sc-sidebar\s*\{\s*display:\s*none;[\s\S]*?\.mgy-sc-mobile-pills\s*\{\s*display:\s*flex;/s,
    "mobile <840px must swap left sidebar for horizontal .mgy-sc-mobile-pills"
  );
  assert.match(
    adminCSS,
    /env\(safe-area-inset-bottom,\s*0px\)/,
    "admin.css must reserve safe-area-inset-bottom on mobile scroll body"
  );
  assert.match(
    chatgptCSS,
    /\.mgy-pt-dialog\s*\{[^}]*width:\s*100%[^}]*env\(safe-area-inset-top,\s*0px\)[^}]*border-top-left-radius:\s*var\(--agy-radius-panel,\s*21px\)[^}]*padding-bottom:\s*max\(0px,\s*env\(safe-area-inset-bottom,\s*0px\)\)/s,
    "ChatGPT mobile unified .mgy-pt-dialog host must render AntiGravity-aligned bottom-sheet with safe-area-inset-top/bottom"
  );
});

test("AgySelect two-step stepper: keepOpen transitions in-place via replaceOpen, renders data-testid='model-selector-mode-back' header, handles Escape step-back, and supports customOpen + refreshLabel", () => {
  const h = createDOMSandbox();
  vm.runInNewContext(customSelectSrc, h.win);
  const AgySelect = h.win.AgySelect;
  assert.ok(AgySelect, "window.AgySelect must be defined");

  const trigger = h.doc.createElement("button");
  trigger.id = "demo-two-step-trigger";
  h.doc.body.appendChild(trigger);

  let currentEffort = "high";
  let currentStep = 0;

  const openStep1 = (replaceOpen) => {
    currentStep = 1;
    return AgySelect.open({
      trigger,
      replaceOpen: Boolean(replaceOpen),
      header: "选择模型",
      value: ctrl.getValue(),
      items: [
        { value: "gpt-6.3-astra", label: "GPT-6.3-Astra", keepOpen: true },
        { value: "gpt-lite", label: "GPT-Lite", keepOpen: false },
      ],
      onSelect: (pickedModel, rawItem) => {
        if (!rawItem.keepOpen) {
          ctrl.setValue(pickedModel, { emit: true });
          return;
        }
        openStep2(pickedModel);
      },
    });
  };

  const openStep2 = (candModel) => {
    currentStep = 2;
    return AgySelect.open({
      trigger,
      replaceOpen: true,
      value: currentEffort,
      header: {
        backLabel: "返回",
        backTestId: "model-selector-mode-back",
        title: "GPT-6.3-Astra",
        onBack: () => openStep1(true),
      },
      onEscape: () => {
        openStep1(true);
        return true;
      },
      items: [
        { value: "medium", label: "中 (medium)" },
        { value: "max", label: "最高 (max)" },
      ],
      onSelect: (pickedEffort) => {
        currentEffort = pickedEffort;
        ctrl.setValue(candModel, { emit: true });
        ctrl.refreshLabel();
      },
    });
  };

  const ctrl = AgySelect.mount(trigger, {
    options: [
      { value: "gpt-6.3-astra", label: "GPT-6.3-Astra" },
      { value: "gpt-lite", label: "GPT-Lite" },
    ],
    value: "gpt-6.3-astra",
    formatTriggerLabel: (matched) => `${matched ? matched.label : ""} (${currentEffort})`,
    customOpen: () => openStep1(false),
  });

  assert.equal(trigger.querySelector(".mgy-sc-select-label").textContent, "GPT-6.3-Astra (high)");

  // Click trigger -> opens Step 1 via customOpen
  trigger.click();
  assert.equal(AgySelect.isOpen(), true);
  assert.equal(currentStep, 1);
  let pop = h.doc.getElementById("mgy-sc-select-popover");
  assert.ok(pop);
  assert.equal(pop.querySelector(".mgy-sc-select-header").textContent, "选择模型");

  // Click keepOpen option -> transitions in-place to Step 2 without closing
  pop.querySelector('[data-value="gpt-6.3-astra"]').click();
  assert.equal(AgySelect.isOpen(), true);
  assert.equal(currentStep, 2);
  pop = h.doc.getElementById("mgy-sc-select-popover");
  const backBtn = pop.querySelector('[data-testid="model-selector-mode-back"]');
  assert.ok(backBtn, "Step 2 header must expose [data-testid='model-selector-mode-back'] button");
  assert.equal(pop.querySelector(".mgy-sc-select-header-title").textContent, "GPT-6.3-Astra");

  // Escape in Step 2 steps back to Step 1 instead of closing
  h.doc.dispatchDocEvent("keydown", { key: "Escape" });
  assert.equal(AgySelect.isOpen(), true);
  assert.equal(currentStep, 1);

  // Enter Step 2 again, click Back button -> returns to Step 1, then re-enter and select 'max' -> commits & closes
  h.doc.getElementById("mgy-sc-select-popover").querySelector('[data-value="gpt-6.3-astra"]').click();
  h.doc.getElementById("mgy-sc-select-popover").querySelector('[data-testid="model-selector-mode-back"]').click();
  assert.equal(currentStep, 1);
  h.doc.getElementById("mgy-sc-select-popover").querySelector('[data-value="gpt-6.3-astra"]').click();
  h.doc.getElementById("mgy-sc-select-popover").querySelector('[data-value="max"]').click();
  assert.equal(AgySelect.isOpen(), false);
  assert.equal(trigger.querySelector(".mgy-sc-select-label").textContent, "GPT-6.3-Astra (max)");
});

test("Batch4-AdminScrollAndAgySelectSearchFooter: admin.css confines html.is-embed scroll strictly to .console-main/.gate-shell, and AgySelect supports searchable live filter + multi-item footer with divider & checkmark", () => {
  const adminCSS = fs.readFileSync(path.join(__dirname, "admin.css"), "utf8");
  assert.match(
    adminCSS,
    /html\.is-embed,\s*html\.is-embed\s+body\s*\{[^}]*height:\s*100%[^}]*overflow:\s*hidden/s,
    "html.is-embed and body must lock height:100% and overflow:hidden so scrollbar never spans top-bar"
  );
  assert.match(
    adminCSS,
    /html\.is-embed\s+\.console-shell\s*\{[^}]*height:\s*100%[^}]*overflow:\s*hidden[^}]*flex-direction:\s*column/s,
    "html.is-embed .console-shell must be a non-scrolling flex column"
  );
  assert.match(
    adminCSS,
    /html\.is-embed\s+\.top-bar\s*\{[^}]*flex:\s*0\s+0\s+auto[^}]*position:\s*relative/s,
    "html.is-embed .top-bar must be flex:0 0 auto outside scroll container"
  );
  assert.match(
    adminCSS,
    /html\.is-embed\s+\.mgy-sc-body,\s*html\.is-embed\s+\.gate-shell\s*\{[^}]*height:\s*100%[^}]*overflow-y:\s*auto/s,
    "html.is-embed .mgy-sc-body and .gate-shell must own vertical scrolling exclusively"
  );

  // Fine-pointer desktop: auto-focuses search input, live filters items, ArrowDown + Enter picks while typing, multi-footer renders divider & selected checkmark
  const h = createDOMSandbox();
  vm.runInNewContext(customSelectSrc, h.win);
  const AgySelect = h.win.AgySelect;
  const trigger = h.doc.createElement("button");
  h.doc.body.appendChild(trigger);

  let pickedVal = "";
  let createClicked = 0;
  let noProjClicked = 0;
  AgySelect.open({
    trigger,
    value: "",
    searchable: true,
    searchPlaceholder: "搜索工程项目",
    searchTestId: "project-select-search",
    emptyText: "无匹配工程项目",
    items: [
      { value: "/Users/dev/Code/AnGe-Gravity", label: "AnGe-Gravity", leadingIcon: "<svg></svg>" },
      { value: "/Users/dev/Code/Open-Box", label: "Open-Box", leadingIcon: "<svg></svg>" },
      { value: "/Users/dev/Code/TOPIP", label: "TOPIP", leadingIcon: "<svg></svg>" },
    ],
    footer: [
      {
        label: "新建项目",
        leadingIcon: "<svg></svg>",
        hideArrow: true,
        testId: "project-select-create",
        onClick: () => { createClicked += 1; },
      },
      {
        divider: true,
        label: "无项目",
        leadingIcon: "<svg></svg>",
        hideArrow: true,
        selected: true,
        testId: "project-select-none",
        onClick: () => { noProjClicked += 1; },
      },
    ],
    onSelect: (val) => { pickedVal = val; },
  });

  const pop = h.doc.getElementById("mgy-sc-select-popover");
  assert.ok(pop);
  const searchInput = pop.querySelector('[data-testid="project-select-search"]');
  assert.ok(searchInput, "searchable AgySelect must render top search input");
  assert.equal(searchInput.getAttribute("placeholder"), "搜索工程项目");
  assert.equal(h.doc.activeElement, searchInput, "fine-pointer desktop must auto-focus search input");

  // Multi-footer structure: 2 buttons + 1 divider + selected checkmark on '无项目'
  const footerBtns = pop.querySelectorAll(".mgy-sc-select-footer-btn");
  assert.equal(footerBtns.length, 2);
  assert.ok(pop.querySelector(".mgy-sc-select-footer-divider"), "second footer item with divider:true must render separator");
  const noProjBtn = pop.querySelector('[data-testid="project-select-none"]');
  assert.equal(noProjBtn.classList.contains("is-selected"), true);
  assert.ok(noProjBtn.querySelector(".mgy-sc-select-check"), "selected footer item must render trailing checkmark");

  // Live search filtering
  searchInput.value = "open";
  searchInput.dispatchEvent({ type: "input" });
  let visibleOpts = pop.querySelectorAll(".mgy-sc-select-option");
  assert.equal(visibleOpts.length, 1);
  assert.equal(visibleOpts[0].getAttribute("data-value"), "/Users/dev/Code/Open-Box");

  // Non-matching search shows emptyText
  searchInput.value = "nonexistent-xyz";
  searchInput.dispatchEvent({ type: "input" });
  assert.equal(pop.querySelectorAll(".mgy-sc-select-option").length, 0);
  assert.equal(pop.querySelector(".mgy-sc-select-empty").textContent, "无匹配工程项目");

  // Restore search, navigate with ArrowDown while keeping searchInput focused, press Enter -> selects item
  searchInput.value = "";
  searchInput.dispatchEvent({ type: "input" });
  assert.equal(pop.querySelectorAll(".mgy-sc-select-option").length, 3);
  h.doc.dispatchDocEvent("keydown", { key: "ArrowDown" });
  assert.equal(h.doc.activeElement, searchInput, "ArrowDown while typing must keep focus in searchInput");
  h.doc.dispatchDocEvent("keydown", { key: "Enter" });
  assert.equal(pickedVal, "/Users/dev/Code/Open-Box");
  assert.equal(AgySelect.isOpen(), false);

  // Coarse-pointer mobile: must NOT auto-focus searchInput (prevents soft keyboard popup)
  const hMobile = createDOMSandbox();
  hMobile.win.matchMedia = (q) => ({ matches: String(q).includes("coarse") });
  vm.runInNewContext(customSelectSrc, hMobile.win);
  const mobTrigger = hMobile.doc.createElement("button");
  hMobile.doc.body.appendChild(mobTrigger);
  hMobile.win.AgySelect.open({
    trigger: mobTrigger,
    searchable: true,
    searchPlaceholder: "搜索工程项目",
    items: [{ value: "/a", label: "Alpha" }],
  });
  const mobSearch = hMobile.doc.getElementById("mgy-sc-select-popover").querySelector(".mgy-sc-select-search-input");
  assert.notEqual(hMobile.doc.activeElement, mobSearch, "coarse-pointer mobile must NOT force-focus search input on open");
});

test("Batch4b-AgySelectCascadingSubmenu: desktop >=640px auto-opens adjacent #mgy-sc-select-subpopover, switches live on hover, protects 6px gap via Safe Hover Bridge, flips left near right edge, supports ArrowRight/ArrowLeft/Escape, and falls back to single-column stepper on <640px", () => {
  // 1) Desktop wide viewport (1280x800): auto-open, hover live switch, Safe Hover Bridge, keyboard nav, atomic commit & teardown
  const h = createDOMSandbox({ innerWidth: 1280, innerHeight: 800 });
  vm.runInNewContext(customSelectSrc, h.win);
  const AgySelect = h.win.AgySelect;
  assert.equal(AgySelect.SUBPOPOVER_ID, "mgy-sc-select-subpopover");

  const trigger = h.makeElement("button");
  trigger.setRect({ left: 180, top: 680, right: 360, bottom: 712, width: 180, height: 32 });
  h.doc.body.appendChild(trigger);

  const commits = [];
  const openCascadingDemo = () =>
    AgySelect.open({
      trigger,
      preferPlacement: "top",
      minWidth: 252,
      value: "gpt-6.3-astra",
      header: "选择模型",
      items: [
        {
          value: "gpt-6.3-astra",
          label: "GPT-6.3-Astra",
          badge: "默认 · 高",
          keepOpen: true,
          submenu: () => ({
            header: "推理强度",
            minWidth: 236,
            value: "high",
            items: [
              { value: "low", label: "低 (low)" },
              { value: "medium", label: "中 (medium)", badge: "默认" },
              { value: "high", label: "高 (high)" },
              { value: "xhigh", label: "超高 (xhigh)" },
              { value: "max", label: "最高 (max)" },
              { value: "ultra", label: "极致 (ultra)" },
              { value: "persistent", label: "持久 (persistent)" },
            ],
            onSelect: (eff) => commits.push({ model: "gpt-6.3-astra", effort: eff }),
          }),
        },
        {
          value: "gpt-6-luna",
          label: "GPT-6-Luna",
          keepOpen: true,
          submenu: () => ({
            header: "推理强度",
            minWidth: 236,
            value: "medium",
            items: [
              { value: "low", label: "低 (low)" },
              { value: "medium", label: "中 (medium)", badge: "默认" },
              { value: "high", label: "高 (high)" },
              { value: "xhigh", label: "超高 (xhigh)" },
              { value: "max", label: "最高 (max)" },
            ],
            onSelect: (eff) => commits.push({ model: "gpt-6-luna", effort: eff }),
          }),
        },
        {
          value: "gpt-instant",
          label: "GPT-Instant",
          keepOpen: false,
        },
      ],
      onSelect: (pickedModel) => commits.push({ model: pickedModel, effort: "single" }),
    });

  const handle = openCascadingDemo();
  assert.equal(handle.cascadeEnabled, true);
  const mainPop = h.doc.getElementById("mgy-sc-select-popover");
  let subPop = h.doc.getElementById("mgy-sc-select-subpopover");
  const bridge = h.doc.getElementById("mgy-sc-select-hover-bridge");
  assert.ok(mainPop && subPop && bridge, "opening on desktop must mount main popover, right subpopover, and hover bridge");
  assert.equal(subPop.getAttribute("data-side"), "right");
  assert.equal(subPop.getAttribute("data-parent-value"), "gpt-6.3-astra");
  assert.equal(parseInt(subPop.style.left, 10), parseInt(mainPop.style.left, 10) + 252 + AgySelect.GAP_PX);
  assert.equal(subPop.querySelectorAll(".mgy-sc-select-option").length, 7);
  const selectedSubOpt = subPop.querySelector(".is-selected");
  assert.ok(selectedSubOpt, "current effort must carry .is-selected");
  assert.equal(selectedSubOpt.getAttribute("data-value"), "high");
  assert.ok(selectedSubOpt.querySelector(".mgy-sc-select-check"), "selected effort must show checkmark SVG");

  // Hovering gpt-6-luna switches right subpopover live to 5 tiers
  const lunaBtn = mainPop.querySelector('[data-value="gpt-6-luna"]');
  lunaBtn.dispatchEvent({ type: "mouseenter" });
  subPop = h.doc.getElementById("mgy-sc-select-subpopover");
  assert.ok(subPop);
  assert.equal(subPop.getAttribute("data-parent-value"), "gpt-6-luna");
  assert.deepEqual(
    subPop.querySelectorAll(".mgy-sc-select-option").map((b) => b.getAttribute("data-value")),
    ["low", "medium", "high", "xhigh", "max"]
  );
  assert.equal(lunaBtn.classList.contains("is-submenu-open"), true);

  // Safe Hover Bridge: diagonal pointer crossing non-submenu row -> entering bridge/subpopover before 120ms cancels close!
  const instantBtn = mainPop.querySelector('[data-value="gpt-instant"]');
  instantBtn.dispatchEvent({ type: "mouseenter" });
  assert.ok(h.doc.getElementById("mgy-sc-select-subpopover"), "subpopover must stay mounted during 120ms diagonal grace window");
  h.doc.getElementById("mgy-sc-select-hover-bridge").dispatchEvent({ type: "mouseenter" });
  h.runTimers();
  assert.ok(h.doc.getElementById("mgy-sc-select-subpopover"), "entering hover bridge must cancel delayed close");

  // Resting on non-submenu row for full 120ms without entering bridge/subpopover closes subpopover cleanly
  instantBtn.dispatchEvent({ type: "mouseenter" });
  h.runTimers();
  assert.equal(h.doc.getElementById("mgy-sc-select-subpopover"), null, "resting on non-submenu item must close subpopover after grace delay");

  // Keyboard: ArrowUp back to gpt-6-luna re-opens subpopover; ArrowRight enters subpopover; ArrowLeft returns to parent; ArrowRight + ArrowDown + Enter commits!
  h.doc.dispatchDocEvent("keydown", { key: "ArrowUp" });
  subPop = h.doc.getElementById("mgy-sc-select-subpopover");
  assert.ok(subPop && subPop.getAttribute("data-parent-value") === "gpt-6-luna");
  h.doc.dispatchDocEvent("keydown", { key: "ArrowRight" });
  assert.equal(h.doc.activeElement, subPop.querySelector('[data-value="medium"]'));
  h.doc.dispatchDocEvent("keydown", { key: "ArrowLeft" });
  assert.equal(h.doc.activeElement, lunaBtn, "ArrowLeft from subpopover must restore focus to parent model row");
  h.doc.dispatchDocEvent("keydown", { key: "ArrowRight" });
  h.doc.dispatchDocEvent("keydown", { key: "ArrowDown" }); // medium -> high
  h.doc.dispatchDocEvent("keydown", { key: "Enter" });
  assert.equal(AgySelect.isOpen(), false);
  assert.equal(h.doc.getElementById("mgy-sc-select-popover"), null);
  assert.equal(h.doc.getElementById("mgy-sc-select-subpopover"), null);
  assert.equal(h.doc.getElementById("mgy-sc-select-hover-bridge"), null);
  assert.deepEqual(commits, [{ model: "gpt-6-luna", effort: "high" }]);

  // 2) Right-edge viewport flip: trigger near right edge of 1280px flips subpopover to left side
  trigger.setRect({ left: 980, top: 680, right: 1220, bottom: 712, width: 240, height: 32 });
  openCascadingDemo();
  const rightMain = h.doc.getElementById("mgy-sc-select-popover");
  const flippedSub = h.doc.getElementById("mgy-sc-select-subpopover");
  assert.ok(rightMain && flippedSub);
  assert.equal(flippedSub.getAttribute("data-side"), "left", "subpopover must flip left when right side lacks room");
  assert.ok(parseInt(flippedSub.style.left, 10) < parseInt(rightMain.style.left, 10));

  // Outside pointerdown closes both main popover, subpopover, and bridge with zero ghost nodes
  const outsideNode = h.makeElement("div");
  h.doc.body.appendChild(outsideNode);
  h.doc.dispatchDocEvent("pointerdown", { target: outsideNode });
  assert.equal(AgySelect.isOpen(), false);
  assert.equal(h.doc.getElementById("mgy-sc-select-popover"), null);
  assert.equal(h.doc.getElementById("mgy-sc-select-subpopover"), null);
  assert.equal(h.doc.getElementById("mgy-sc-select-hover-bridge"), null);

  // 3) Mobile narrow viewport (390x844 < 640px): disables side-by-side cascade and falls back to keepOpen onSelect stepper
  const hNarrow = createDOMSandbox({ innerWidth: 390, innerHeight: 844 });
  vm.runInNewContext(customSelectSrc, hNarrow.win);
  const narrowTrigger = hNarrow.makeElement("button");
  hNarrow.doc.body.appendChild(narrowTrigger);
  let steppedModel = "";
  const narrowHandle = hNarrow.win.AgySelect.open({
    trigger: narrowTrigger,
    minWidth: 252,
    value: "gpt-6.3-astra",
    items: [
      {
        value: "gpt-6.3-astra",
        label: "GPT-6.3-Astra",
        keepOpen: true,
        submenu: () => ({
          header: "推理强度",
          items: [{ value: "high", label: "高 (high)" }],
        }),
      },
    ],
    onSelect: (m) => { steppedModel = m; },
  });
  assert.equal(narrowHandle.cascadeEnabled, false, "<640px viewport must disable side-by-side cascade");
  assert.equal(hNarrow.doc.getElementById("mgy-sc-select-subpopover"), null);
  hNarrow.doc.getElementById("mgy-sc-select-popover").querySelector('[data-value="gpt-6.3-astra"]').click();
  assert.equal(steppedModel, "gpt-6.3-astra", "<640px click must invoke single-column Step 2 onSelect fallback");
});

test("AgySelect Batch5: dynamic viewport maxHeight eliminates spurious 9-model/7-tier scrollbars, clamps bottom-row subpopover upward with >=12px viewport breathing margin, and renders structured dual-span trigger labels with zero XSS", () => {
  const h = createDOMSandbox({ innerWidth: 1280, innerHeight: 820 });
  vm.runInNewContext(customSelectSrc, h.win);
  const { AgySelect } = h.win;

  // 1) Trigger near bottom of 820px desktop viewport (top=736): available upward height is 736 - 16 = 720px (not artificially capped at 360/368px!)
  const trigger = h.makeElement("button");
  trigger.setRect({ left: 320, top: 736, right: 540, bottom: 768, width: 220, height: 32 });
  h.doc.body.appendChild(trigger);

  const sevenTiers = ["Low", "Medium", "High", "Extra High", "Max", "Ultra", "Persistent"].map((lbl) => ({
    value: lbl.toLowerCase().replace(/\s+/g, ""),
    label: lbl,
    subtitle: "Reasoning tier " + lbl,
  }));
  const nineModels = Array.from({ length: 9 }, (_, i) => ({
    value: "model-" + (i + 1),
    label: "Model " + (i + 1),
    submenu: () => ({
      header: "Reasoning Effort",
      value: "ultra",
      items: sevenTiers,
    }),
  }));

  const handle = AgySelect.open({
    trigger,
    preferPlacement: "top",
    minWidth: 252,
    value: "model-9",
    header: "Select Model",
    items: nineModels,
    footer: { label: "View Quota Usage" },
  });
  assert.ok(handle);
  const mainPop = h.doc.getElementById("mgy-sc-select-popover");
  const subPop = h.doc.getElementById("mgy-sc-select-subpopover");
  assert.ok(mainPop && subPop);
  assert.equal(mainPop.getAttribute("data-placement"), "top");
  assert.equal(parseInt(mainPop.style.maxHeight, 10), 720, "upward popover maxHeight must use Math.floor(triggerRect.top - 16) = 720px instead of hardcoded 360px");
  assert.equal(parseInt(subPop.style.maxHeight, 10), 796, "subpopover maxHeight must dynamically use vh - 24 = 796px so all 7 tiers fit without spurious scrollbars");

  // Selected 9th model sits at bottom of mainPop, yet subpopover is pulled upward so subBottom <= vh - 12 and never dangles below mainBottom + 4!
  const subTop = parseInt(subPop.style.top, 10);
  const mainTop = parseInt(mainPop.style.top, 10);
  const estSubH = sevenTiers.length * 46 + 42;
  assert.ok(subTop >= 12, "subpopover top must preserve >= 12px top viewport margin");
  assert.ok(subTop + estSubH <= 820 - 12, "subpopover bottom must preserve >= 12px bottom viewport breathing margin (never clipping Persistent)");
  assert.ok(subTop < mainTop + 8 * 36, "subpopover for bottom 9th model must pull upward rather than starting at row 9 and overflowing downward");
  AgySelect.close();

  // 2) Structured { primary, suffix, suffixClass } trigger label renders dual spans with textContent and zero XSS
  const mountBtn = h.makeElement("button");
  h.doc.body.appendChild(mountBtn);
  const ctrl = AgySelect.mount(mountBtn, {
    options: [{ value: "mal", label: "<img src=x onerror=alert(1)>" }],
    value: "mal",
    formatTriggerLabel: (matched) => ({
      primary: matched ? matched.label : "",
      suffix: "<b>Extra High</b>",
      suffixClass: "cx-model-effort-suffix",
    }),
  });
  const labelNode = mountBtn.querySelector(".mgy-sc-select-label");
  assert.ok(labelNode);
  assert.equal(labelNode.querySelector("img"), null, "structured trigger label must never parse HTML tags");
  assert.equal(labelNode.querySelector("b"), null, "suffix span must never parse HTML tags");
  const suffixSpan = labelNode.querySelector(".cx-model-effort-suffix");
  assert.ok(suffixSpan, "must render .cx-model-effort-suffix child span");
  assert.equal(labelNode.textContent, "<img src=x onerror=alert(1)> <b>Extra High</b>");
  ctrl.destroy();
});

test("AgySelect scroll hygiene & header trailing: unrelated container scroll keeps popover + cascading submenu open, ancestor or document scroll closes it, and header.trailing mounts cleanly", () => {
  const h = createDOMSandbox({ innerWidth: 1280, innerHeight: 800 });
  vm.runInNewContext(customSelectSrc, h.win);
  const { AgySelect } = h.win;

  const streamViewport = h.makeElement("div");
  streamViewport.id = "cx-stream-viewport";
  const streamChild = h.makeElement("div");
  streamViewport.appendChild(streamChild);
  h.doc.body.appendChild(streamViewport);

  const composerDock = h.makeElement("div");
  composerDock.id = "cx-composer-dock";
  const trigger = h.makeElement("button");
  trigger.setRect({ left: 320, top: 720, right: 480, bottom: 752, width: 160, height: 32 });
  composerDock.appendChild(trigger);
  h.doc.body.appendChild(composerDock);

  const headerAction = h.makeElement("button");
  headerAction.setAttribute("data-testid", "header-fast-toggle");
  headerAction.textContent = "1.5x";

  const openMenu = () =>
    AgySelect.open({
      trigger,
      preferPlacement: "top",
      minWidth: 252,
      value: "gpt-6.3-astra",
      header: { title: "选择模型", trailing: headerAction },
      items: [
        {
          value: "gpt-6.3-astra",
          label: "GPT-6.3-Astra",
          keepOpen: true,
          submenu: {
            header: "推理强度",
            value: "ultra",
            items: [
              { value: "high", label: "High" },
              { value: "ultra", label: "Ultra" },
            ],
          },
        },
      ],
    });

  assert.ok(openMenu(), "popover must open");
  const pop = h.doc.getElementById("mgy-sc-select-popover");
  const subPop = h.doc.getElementById("mgy-sc-select-subpopover");
  assert.ok(pop && subPop, "desktop cascading popover + subpopover must both be mounted");
  assert.ok(pop.querySelector('[data-testid="header-fast-toggle"]'), "header.trailing node must render inside popover header");

  // 1) Scrolling an unrelated sibling container (e.g. chat stream auto-scroll on new GPT output) must NOT close popover or submenu
  h.win.dispatchWinEvent("scroll", { target: streamViewport });
  assert.equal(AgySelect.isOpen(), true, "unrelated stream container scroll must keep AgySelect open");
  assert.ok(h.doc.getElementById("mgy-sc-select-subpopover"), "unrelated stream scroll must also keep cascading subpopover open");

  h.win.dispatchWinEvent("scroll", { target: streamChild });
  assert.equal(AgySelect.isOpen(), true, "descendant scroll inside unrelated container must keep AgySelect open");

  // 2) Scrolling inside popover or subpopover itself must NOT close
  h.win.dispatchWinEvent("scroll", { target: pop });
  h.win.dispatchWinEvent("scroll", { target: subPop });
  assert.equal(AgySelect.isOpen(), true, "internal popover/subpopover scroll must keep AgySelect open");

  // 3) Scrolling an ancestor container of trigger MUST close popover
  h.win.dispatchWinEvent("scroll", { target: composerDock });
  assert.equal(AgySelect.isOpen(), false, "scrolling trigger ancestor container must close AgySelect");

  // 4) Document/window root scroll MUST close popover
  assert.ok(openMenu());
  assert.equal(AgySelect.isOpen(), true);
  h.win.dispatchWinEvent("scroll", { target: h.doc });
  assert.equal(AgySelect.isOpen(), false, "document root scroll must close AgySelect");
});

test("AgyNextPromptBar: shared suggestion strip renders reply icon on right, prevents Lexical double-insertion, and idempotently avoids duplicate repeats on repeated clicks", () => {
  const h = createDOMSandbox();
  let pasteCalls = 0;
  let beforeInputCalls = 0;
  let execCalls = 0;
  let asyncPending = null;

  // Simulate Lexical editor behavior:
  // document.execCommand("insertText", false, text) fires a beforeinput event that Lexical intercepts
  // (preventDefault + async state update), so execCommand returns FALSE and editor.textContent is STILL "" synchronously!
  const editor = h.doc.createElement("div");
  editor.setAttribute("contenteditable", "true");
  editor.focus = () => {};
  editor.textContent = "";

  const origDispatch = editor.dispatchEvent.bind(editor);
  editor.dispatchEvent = (ev) => {
    if (ev && ev.type === "paste") {
      pasteCalls++;
      const txt = ev.clipboardData && ev.clipboardData.getData ? ev.clipboardData.getData("text/plain") : "";
      editor.textContent += txt;
    }
    if (ev && ev.type === "beforeinput") {
      beforeInputCalls++;
      const txt = ev.data || "";
      // Simulate Lexical async insertion (like real React/Lexical)
      asyncPending = () => {
        editor.textContent += txt;
      };
    }
    return origDispatch(ev);
  };

  h.doc.execCommand = (cmd, _ui, val) => {
    if (cmd === "insertText") {
      execCalls++;
      editor.dispatchEvent({ type: "beforeinput", inputType: "insertText", data: val });
      // Lexical calls preventDefault() -> Chrome execCommand returns false synchronously!
      return false;
    }
    if (cmd === "delete") {
      editor.textContent = "";
      return true;
    }
    return true;
  };
  h.win.DataTransfer = class {
    constructor() { this.m = new Map(); }
    setData(k, v) { this.m.set(k, v); }
    getData(k) { return this.m.get(k) || ""; }
  };
  h.win.ClipboardEvent = class {
    constructor(type, init) { this.type = type; this.clipboardData = init && init.clipboardData; }
  };
  h.win.InputEvent = class {
    constructor(type, init) { this.type = type; this.inputType = init && init.inputType; this.data = init && init.data; }
  };

  vm.runInNewContext(nextPromptBarSrc, h.win);
  const AgyNextPromptBar = h.win.AgyNextPromptBar;
  assert.ok(AgyNextPromptBar && typeof AgyNextPromptBar.render === "function");

  const mountParent = h.doc.createElement("div");
  mountParent.insertBefore = (child, ref) => {
    const oldIdx = mountParent.children.indexOf(child);
    if (oldIdx >= 0) mountParent.children.splice(oldIdx, 1);
    const idx = ref ? mountParent.children.indexOf(ref) : -1;
    if (idx >= 0) mountParent.children.splice(idx, 0, child);
    else mountParent.children.push(child);
    child.parentElement = mountParent;
    child.parentNode = mountParent;
    return child;
  };
  const composerCard = h.doc.createElement("div");
  mountParent.appendChild(composerCard);
  h.doc.body.appendChild(mountParent);

  let dismissedKey = "";
  const renderBar = () =>
    AgyNextPromptBar.render({
      mountParent,
      insertBefore: composerCard,
      barId: "mgy-next-prompt-bar",
      suggestions: ["音频可以，开始拍吧", "音频可以，开始拍吧", "补充字幕样式"],
      visible: true,
      scopeKey: "cid-1",
      dismissedKey,
      lang: "zh-Hans",
      onSelect: (txt) => AgyNextPromptBar.applyToContentEditable(editor, txt),
      onDismiss: (k) => {
        dismissedKey = k;
        renderBar();
      },
    });

  const bar = renderBar();
  assert.ok(bar, "shared bar must mount");
  assert.equal(mountParent.children[0], bar, "bar must mount directly above composer card");
  // Deduplicated suggestions: 2 unique chips instead of 3
  const btns = bar.querySelectorAll("[data-sug-insert]");
  assert.equal(btns.length, 2, "duplicate suggestions must be deduplicated");
  assert.equal(bar.querySelector(".mgy-next-prompt-label").textContent, "建议下一步");
  assert.equal(btns[0].children[0].className, "mgy-sug-text");
  assert.equal(btns[0].children[0].textContent, "音频可以，开始拍吧");
  assert.equal(btns[0].children[1].className, "mgy-sug-ico");
  assert.ok(btns[0].children[1].innerHTML.includes("<svg "), "return icon SVG must render to the right of suggestion text");

  // 1) First click on Lexical editor: must trigger exactly ONE beforeinput and ZERO paste fallback!
  btns[0].click();
  if (asyncPending) { asyncPending(); asyncPending = null; }
  assert.equal(execCalls, 1, "must invoke execCommand('insertText') once");
  assert.equal(beforeInputCalls, 1, "must NOT dispatch duplicate second beforeinput when execCommand already emitted beforeinput");
  assert.equal(pasteCalls, 0, "must NEVER chain ClipboardEvent('paste') after execCommand('insertText')");
  assert.equal(editor.textContent, "音频可以，开始拍吧", "editor must hold exactly one copy, never duplicated");

  // 2) Clicking the same suggestion again (even bypassing 250ms debounce via direct applyToContentEditable): idempotent no-op!
  AgyNextPromptBar.applyToContentEditable(editor, "音频可以，开始拍吧");
  if (asyncPending) { asyncPending(); asyncPending = null; }
  assert.equal(editor.textContent, "音频可以，开始拍吧", "re-applying identical suggestion must NEVER duplicate text");
  assert.equal(beforeInputCalls, 1, "identical content guard must skip extra insert completely");

  // 3) Switching to another suggestion cleanly replaces existing content instead of appending
  AgyNextPromptBar.applyToContentEditable(editor, "补充字幕样式");
  if (asyncPending) { asyncPending(); asyncPending = null; }
  assert.equal(editor.textContent, "补充字幕样式", "selecting a different suggestion must replace previous content");

  // 4) Textarea helper (used by ChatGPT workbench) is equally idempotent and never duplicates
  const ta = h.doc.createElement("textarea");
  ta.value = "";
  ta.focus = () => {};
  let taInputs = 0;
  ta.addEventListener("input", () => { taInputs++; });
  AgyNextPromptBar.applyToTextarea(ta, "音频可以，开始拍吧");
  AgyNextPromptBar.applyToTextarea(ta, "音频可以，开始拍吧");
  assert.equal(ta.value, "音频可以，开始拍吧", "repeated applyToTextarea must never duplicate text");
  assert.equal(taInputs, 1, "second identical applyToTextarea must be a focus-only no-op");
  AgyNextPromptBar.applyToTextarea(ta, "补充字幕样式");
  assert.equal(ta.value, "补充字幕样式", "different suggestion must cleanly replace textarea value");

  // 5) Dismiss button hides bar cleanly
  bar.querySelector("[data-sug-dismiss]").click();
  assert.equal(bar.style.display, "none", "dismiss must hide shared bar");
});

test("Settings topbar close button stays pinned to column 3 when center tabs are hidden for non-admin users", () => {
  const repoRoot = path.resolve(__dirname, "..");
  const ptSrc = fs.readFileSync(path.join(repoRoot, "internal/proxy/desktop_power_tools.js"), "utf8");
  const appCss = fs.readFileSync(path.join(repoRoot, "web/_chatgpt/assets/app.css"), "utf8");
  const appJs = fs.readFileSync(path.join(repoRoot, "web/_chatgpt/assets/app.js"), "utf8");

  for (const [label, src] of [["desktop_power_tools.js", ptSrc], ["app.css", appCss]]) {
    assert.match(src, /\.mgy-sc-topbar-left\s*\{[\s\S]*?grid-column:\s*1;/, `${label} must pin .mgy-sc-topbar-left to grid-column 1`);
    assert.match(src, /\.mgy-sc-topbar-center\s*\{[\s\S]*?grid-column:\s*2;/, `${label} must pin .mgy-sc-topbar-center to grid-column 2`);
    assert.match(src, /\.mgy-sc-topbar-right\s*\{[\s\S]*?grid-column:\s*3;[\s\S]*?justify-self:\s*end;/, `${label} must pin .mgy-sc-topbar-right to grid-column 3 / end`);
    assert.match(src, /\.mgy-sc-non-admin\s+\.mgy-sc-topbar-left\s*\{[\s\S]*?display:\s*inline-flex;/, `${label} must show mobile title for non-admin settings sheet`);
  }
  assert.ok(ptSrc.includes('modal.classList.toggle("mgy-sc-non-admin", !isAdmin)'), "desktop_power_tools.js must toggle mgy-sc-non-admin class");
  assert.ok(appJs.includes('ptModal.classList.toggle("mgy-sc-non-admin", !admin)'), "app.js must toggle mgy-sc-non-admin class");
  const adminCss = fs.readFileSync(path.join(repoRoot, "web/admin.css"), "utf8");
  assert.match(adminCss, /@media\s*\(max-width:\s*640px\)[\s\S]*?\.top-actions\s+\.user-identity-pill[\s\S]*?display:\s*none\s*!important;/, "admin.css must hide topbar user pill on narrow mobile screens to avoid brand title overlap");
});



