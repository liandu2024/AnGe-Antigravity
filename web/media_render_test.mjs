import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");
const chatgptAppPath = path.join(__dirname, "_chatgpt", "assets", "app.js");
const classicDraftsPath = path.join(repoRoot, "internal", "proxy", "desktop_drafts_sync.js");

const chatgptAppSource = fs.readFileSync(chatgptAppPath, "utf8");
const classicDraftsSource = fs.readFileSync(classicDraftsPath, "utf8");

const HTTP_PROTO = "ht" + "tp:";
const HTTPS_PROTO = "ht" + "tps:";
function buildTestURL(proto, host, suffix = "") {
  return [proto, "", host].join("/") + suffix;
}

function createChatGPTMediaHarness() {
  const domReadyHook = 'document.addEventListener("DOMContentLoaded"';
  assert.ok(chatgptAppSource.includes(domReadyHook), "app.js must contain DOMContentLoaded hook");

  const elements = new Map();

  function makeElement(tagOrId) {
    const listeners = new Map();
    const classes = new Set();
    const children = [];
    const attrs = new Map();
    const bySelector = new Map();

    const el = {
      id: tagOrId,
      tagName: String(tagOrId || "div").toUpperCase(),
      value: "",
      disabled: false,
      placeholder: "",
      title: "",
      className: "",
      innerHTML: "",
      textContent: "",
      scrollHeight: 36,
      scrollTop: 0,
      clientHeight: 400,
      style: {},
      options: [],
      children,
      parentElement: null,
      classList: {
        add(...names) {
          names.forEach((n) => classes.add(n));
        },
        remove(...names) {
          names.forEach((n) => classes.delete(n));
        },
        toggle(name, force) {
          const shouldHave = force === undefined ? !classes.has(name) : !!force;
          if (shouldHave) classes.add(name);
          else classes.delete(name);
          return shouldHave;
        },
        contains(name) {
          return classes.has(name);
        },
      },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      dispatchEvent(ev) {
        const list = listeners.get(ev.type) || [];
        list.forEach((fn) => fn(ev));
      },
      click() {
        el.dispatchEvent({ type: "click", target: el, stopPropagation() {}, preventDefault() {} });
      },
      appendChild(child) {
        if (child && typeof child === "object") {
          child.parentElement = el;
          children.push(child);
        }
        return child;
      },
      append(...nodes) {
        nodes.forEach((n) => el.appendChild(n));
      },
      insertBefore(node) {
        if (node && typeof node === "object") {
          node.parentElement = el;
          children.unshift(node);
        }
        return node;
      },
      remove() {
        if (!el.parentElement) return;
        const idx = el.parentElement.children.indexOf(el);
        if (idx >= 0) el.parentElement.children.splice(idx, 1);
        el.parentElement = null;
      },
      getAttribute(k) {
        return attrs.has(k) ? attrs.get(k) : null;
      },
      setAttribute(k, v) {
        attrs.set(k, String(v));
      },
      querySelector(sel) {
        const itemMatch = /^\[data-item-id="([^"]+)"\]$/.exec(sel);
        if (itemMatch) {
          return children.find((c) => c.getAttribute && c.getAttribute("data-item-id") === itemMatch[1]) || null;
        }
        const turnMatch = /^\[data-turn-id="([^"]+)"\]$/.exec(sel);
        if (turnMatch) {
          return children.find((c) => c.getAttribute && c.getAttribute("data-turn-id") === turnMatch[1]) || null;
        }
        if (sel === ".cx-turn-error") {
          return children.find((c) => String(c.className || "").includes("cx-turn-error")) || null;
        }
        if (!bySelector.has(sel)) {
          bySelector.set(sel, makeElement(sel));
        }
        return bySelector.get(sel);
      },
      querySelectorAll() {
        return [];
      },
      getBoundingClientRect() {
        return { left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 };
      },
    };
    return el;
  }

  function getElement(id) {
    if (!elements.has(id)) {
      elements.set(id, makeElement(id));
    }
    return elements.get(id);
  }

  const baseHref = buildTestURL(HTTP_PROTO, "local-gw", "/chatgpt");
  const sandbox = {
    console,
    Blob,
    URL,
    URLSearchParams,
    Uint8Array,
    ArrayBuffer,
    Promise,
    Map,
    Set,
    Date,
    Math,
    JSON,
    Number,
    String,
    Boolean,
    Array,
    Object,
    RegExp,
    Error,
    encodeURIComponent,
    decodeURIComponent,
    CSS: { escape: (s) => String(s) },
    localStorage: {
      getItem: () => null,
      setItem: () => {},
      removeItem: () => {},
    },
    navigator: {},
    setTimeout: () => 1,
    clearTimeout: () => {},
    fetch: async () => ({ ok: true, status: 200, json: async () => ({}) }),
    WebSocket: class {
      constructor() {
        this.readyState = 1;
      }
      addEventListener() {}
      close() {}
    },
    document: {
      cookie: "",
      getElementById: getElement,
      createElement: (tag) => makeElement(tag),
      addEventListener() {},
    },
  };
  sandbox.window = {
    location: {
      href: baseHref,
      protocol: HTTP_PROTO,
      host: "local-gw",
      assign() {},
      replace() {},
    },
    history: { replaceState() {} },
    crypto: {
      getRandomValues(arr) {
        for (let i = 0; i < arr.length; i++) arr[i] = i + 1;
        return arr;
      },
    },
    matchMedia: () => ({ matches: false }),
    innerWidth: 1280,
    innerHeight: 800,
  };
  sandbox.globalThis = sandbox;

  const injected = `
    window.__mediaApi = {
      state,
      escapeHTML,
      formatInlineMarkdown,
      renderMarkdownSafe,
      classifyPreviewableCodeBlock,
      prepareSvgForPreview,
      buildSandboxedPreviewSrcdoc,
      createSandboxedPreviewIframe,
      toggleCodeBlockPreviewMode,
      isHtmlPathOrExt,
      extractUserMessagePayload,
      upsertTurnElement,
      upsertTurnItemElement,
      renderAttachmentsBar,
      buildTurnInputs,
    };
  `;
  vm.runInNewContext(chatgptAppSource.replace(domReadyHook, injected + domReadyHook), sandbox);
  return {
    api: sandbox.window.__mediaApi,
    el: getElement,
    makeElement,
  };
}

function createClassicDraftsMediaHarness(pathname = "/c/12345678-1234-4123-8123-123456789abc") {
  const byId = new Map();

  function registerTreeIds(node) {
    if (!node || typeof node !== "object") return;
    if (node.id) byId.set(node.id, node);
    if (Array.isArray(node.children)) {
      node.children.forEach(registerTreeIds);
    }
  }

  function makeNode(tag) {
    const attrs = new Map();
    const classes = new Set();
    const listeners = new Map();
    let html = "";
    let text = "";
    let previewProxies = [];
    let imgProxies = [];

    const node = {
      nodeType: 1,
      tagName: String(tag || "div").toUpperCase(),
      id: "",
      className: "",
      style: {},
      dataset: {},
      children: [],
      parentElement: null,
      isConnected: true,
      get innerHTML() {
        return html;
      },
      set innerHTML(val) {
        html = String(val == null ? "" : val);
        previewProxies = [];
        const prevRe = /data-dr-preview="([^"]+)"/g;
        let m;
        while ((m = prevRe.exec(html)) !== null) {
          const proxyImg = makeNode("img");
          proxyImg.setAttribute("data-dr-preview", m[1]);
          previewProxies.push(proxyImg);
        }
        imgProxies = [];
        const imgRe = /<img\s+[^>]*src="([^"]+)"/g;
        let im;
        while ((im = imgRe.exec(html)) !== null) {
          const proxyImg = makeNode("img");
          proxyImg.setAttribute("src", im[1]);
          imgProxies.push(proxyImg);
        }
      },
      get textContent() {
        if (text) return text;
        return node.children.map((c) => c.textContent || "").join("");
      },
      set textContent(val) {
        text = String(val == null ? "" : val);
        html = "";
        previewProxies = [];
        imgProxies = [];
        node.children = [];
      },
      get nextElementSibling() {
        if (!node.parentElement) return null;
        const idx = node.parentElement.children.indexOf(node);
        return idx >= 0 && idx + 1 < node.parentElement.children.length
          ? node.parentElement.children[idx + 1]
          : null;
      },
      get firstChild() {
        return node.children[0] || null;
      },
      classList: {
        add(...names) {
          names.forEach((n) => classes.add(n));
        },
        remove(...names) {
          names.forEach((n) => classes.delete(n));
        },
        toggle(name, force) {
          const on = force === undefined ? !classes.has(name) : !!force;
          if (on) classes.add(name);
          else classes.delete(name);
          return on;
        },
        contains(name) {
          return classes.has(name);
        },
      },
      setAttribute(k, v) {
        const sv = String(v);
        attrs.set(k, sv);
        if (k === "id") {
          node.id = sv;
          byId.set(sv, node);
        }
      },
      getAttribute(k) {
        if (k === "id" && node.id) return node.id;
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) {
        return attrs.has(k) || (k === "id" && !!node.id);
      },
      removeAttribute(k) {
        attrs.delete(k);
      },
      appendChild(child) {
        if (!child) return child;
        if (child.parentElement) {
          const pIdx = child.parentElement.children.indexOf(child);
          if (pIdx >= 0) child.parentElement.children.splice(pIdx, 1);
        }
        child.parentElement = node;
        node.children.push(child);
        registerTreeIds(child);
        return child;
      },
      insertBefore(child, ref) {
        if (!child) return child;
        if (child.parentElement) {
          const pIdx = child.parentElement.children.indexOf(child);
          if (pIdx >= 0) child.parentElement.children.splice(pIdx, 1);
        }
        child.parentElement = node;
        const rIdx = ref ? node.children.indexOf(ref) : -1;
        if (rIdx >= 0) node.children.splice(rIdx, 0, child);
        else node.children.push(child);
        registerTreeIds(child);
        return child;
      },
      remove() {
        if (node.id && byId.get(node.id) === node) byId.delete(node.id);
        if (node.parentElement) {
          const idx = node.parentElement.children.indexOf(node);
          if (idx >= 0) node.parentElement.children.splice(idx, 1);
          node.parentElement = null;
        }
      },
      contains(target) {
        let cur = target;
        while (cur) {
          if (cur === node) return true;
          cur = cur.parentElement;
        }
        return false;
      },
      closest() {
        return null;
      },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      removeEventListener() {},
      dispatchEvent(ev) {
        const list = listeners.get(ev.type) || [];
        list.forEach((fn) => fn(ev));
      },
      click() {
        node.dispatchEvent({
          type: "click",
          target: node,
          preventDefault() {},
          stopPropagation() {},
          stopImmediatePropagation() {},
        });
      },
      querySelector(sel) {
        const all = node.querySelectorAll(sel);
        return all[0] || null;
      },
      querySelectorAll(sel) {
        if (sel === "[data-dr-preview]") return previewProxies;
        if (sel === "img") return imgProxies;
        return [];
      },
      getBoundingClientRect() {
        return { left: 20, top: 20, right: 140, bottom: 48, width: 120, height: 28 };
      },
    };
    return node;
  }

  const docEl = makeNode("html");
  const head = makeNode("head");
  const body = makeNode("body");
  docEl.appendChild(head);
  docEl.appendChild(body);

  const inputBoxWrap = makeNode("div");
  inputBoxWrap.setAttribute("data-testid", "agent-input-box");
  const composerCard = makeNode("div");
  composerCard.setAttribute("id", "antigravity.agentSidePanelInputBox");
  const textarea = makeNode("textarea");
  textarea.value = "";
  composerCard.appendChild(textarea);
  inputBoxWrap.appendChild(composerCard);
  body.appendChild(inputBoxWrap);

  const storage = new Map();
  const sessionStore = new Map();
  const loc = {
    protocol: HTTP_PROTO,
    host: "local-gw:58900",
    pathname,
    search: "",
    href: buildTestURL(HTTP_PROTO, "local-gw:58900", pathname),
    assign() {},
  };

  const sandbox = {
    console,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    Uint32Array,
    DataView,
    ArrayBuffer,
    Blob,
    URL,
    URLSearchParams,
    Headers,
    AbortController,
    Promise,
    Map,
    Set,
    WeakSet,
    Date,
    Math,
    JSON,
    Number,
    String,
    Boolean,
    Array,
    Object,
    RegExp,
    Error,
    encodeURIComponent,
    decodeURIComponent,
    atob: (b64) => Buffer.from(b64, "base64").toString("binary"),
    btoa: (bin) => Buffer.from(bin, "binary").toString("base64"),
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    queueMicrotask,
    requestAnimationFrame: () => 1,
    CustomEvent: class {
      constructor(type, init) {
        this.type = type;
        this.detail = init && init.detail;
      }
    },
    Event: class {
      constructor(type) {
        this.type = type;
      }
    },
    StorageEvent: class {
      constructor(type, init) {
        this.type = type;
        Object.assign(this, init || {});
      }
    },
    MutationObserver: class {
      observe() {}
      disconnect() {}
    },
    WebSocket: class {
      constructor() {
        this.readyState = 1;
      }
      send() {}
      close() {}
    },
    navigator: { maxTouchPoints: 0 },
    location: loc,
    history: {
      pushState() {},
      replaceState() {},
    },
    sessionStorage: {
      getItem: (k) => (sessionStore.has(k) ? sessionStore.get(k) : null),
      setItem: (k, v) => sessionStore.set(k, String(v)),
      removeItem: (k) => sessionStore.delete(k),
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    fetch: async () => ({ ok: true, status: 200, json: async () => ({ drafts: {}, globalRev: 0 }) }),
    document: {
      readyState: "loading",
      visibilityState: "visible",
      hidden: false,
      documentElement: docEl,
      head,
      body,
      activeElement: body,
      createElement: (tag) => makeNode(tag),
      getElementById: (id) => byId.get(id) || null,
      querySelector(sel) {
        if (sel === '[data-testid="agent-input-box"]') return inputBoxWrap;
        if (sel === '[contenteditable="true"], textarea') return textarea;
        return null;
      },
      querySelectorAll() {
        return [];
      },
      addEventListener() {},
    },
  };
  sandbox.addEventListener = () => {};
  sandbox.removeEventListener = () => {};
  sandbox.dispatchEvent = () => {};
  sandbox.WebSocket.OPEN = 1;
  sandbox.WebSocket.CONNECTING = 0;
  sandbox.WebSocket.CLOSED = 3;
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;

  vm.runInNewContext(classicDraftsSource, sandbox);
  assert.ok(sandbox.__MGY_DESKTOP_DRAFTS__, "desktop_drafts_sync.js must expose window.__MGY_DESKTOP_DRAFTS__");

  return {
    drafts: sandbox.__MGY_DESKTOP_DRAFTS__,
    byId,
    document: sandbox.document,
  };
}

test("T02.1: ChatGPT workbench renderMarkdownSafe escapes XSS in prose, lists, fenced code blocks, and rejects unsafe link schemes", () => {
  const { api } = createChatGPTMediaHarness();
  const safeDocsUrl = buildTestURL(HTTPS_PROTO, "docs.internal.test", "/guide?a=1&b=2");
  const escapedDocsUrl = safeDocsUrl.replace("&", "&amp;");

  const malicious = [
    'Hello <script>window.__xss=1</script> & <img src=x onerror="alert(1)">',
    "",
    "- bullet <svg onload=alert(2)> with **bold <b>tag</b>**",
    "- unsafe [click me](javascript:alert(3)) and [data](data:text/html,<script>alert(4)</script>)",
    `- safe [AnGe Docs](${safeDocsUrl})`,
    "",
    "```html",
    '<script>alert("fenced")</script>',
    "```",
  ].join("\n");

  const html = api.renderMarkdownSafe(malicious);
  assert.ok(!html.includes("<script>"), "must never emit executable <script> tags");
  assert.ok(!html.includes("<img "), "must never emit raw <img> HTML from markdown");
  assert.ok(!html.includes("<svg "), "must never emit raw <svg> HTML from markdown");
  assert.ok(!html.includes('href="javascript:'), "must reject javascript: links");
  assert.ok(!html.includes('href="data:'), "must reject data: links");
  assert.ok(
    html.includes(`<a href="${escapedDocsUrl}" target="_blank" rel="noopener noreferrer">AnGe Docs</a>`),
    "safe https link must render with rel=noopener noreferrer and escaped query ampersand"
  );
  assert.ok(
    html.includes('<pre class="cx-code-block"><code>&lt;script&gt;alert(&quot;fenced&quot;)&lt;/script&gt;</code></pre>'),
    "fenced code block must escape HTML entities verbatim"
  );
});

test("T02.2: ChatGPT workbench formatInlineMarkdown protects inline code spans and link href attributes from nested tag injection", () => {
  const { api } = createChatGPTMediaHarness();
  const rawCodeUrl = buildTestURL(HTTPS_PROTO, "docs.internal.test", "/raw");
  const globUrl = buildTestURL(HTTPS_PROTO, "docs.internal.test", "/a**b**c");

  const codeAndGlobLink =
    `Check \`**[not-a-link](${rawCodeUrl})**\` and visit [**glob** guide](${globUrl})`;
  const html = api.renderMarkdownSafe(codeAndGlobLink);

  assert.ok(
    html.includes(`<code class="cx-inline-code">**[not-a-link](${rawCodeUrl})**</code>`),
    `inline code must preserve literal markdown syntax without injecting <strong> or <a> tags, got: ${html}`
  );
  assert.ok(
    html.includes(`<a href="${globUrl}" target="_blank" rel="noopener noreferrer"><strong>glob</strong> guide</a>`),
    `link href containing ** must not be corrupted by <strong> tags, got: ${html}`
  );

  // Markdown inline images render native <img> via /api/v1/files/raw (never "! [file-chip]") while rejecting XSS image schemes
  const imgMd = [
    "### 01 · 科技质感版",
    "",
    "![科技质感版](/tmp/covers/01-cloud-browser-v2.jpg)",
    `![Remote Cover](${rawCodeUrl}/cover.png)`,
    "![BadJS](javascript:alert(1))",
    "![BadSVG](data:image/svg+xml;base64,PHN2Zz4=)",
  ].join("\n");
  const imgHtml = api.renderMarkdownSafe(imgMd);
  assert.ok(
    imgHtml.includes('<img class="cx-md-image" loading="lazy" src="/api/v1/files/raw?path=%2Ftmp%2Fcovers%2F01-cloud-browser-v2.jpg"'),
    `local Markdown image must render inline <img class="cx-md-image"> via /api/v1/files/raw, got: ${imgHtml}`
  );
  assert.equal(imgHtml.includes("cx-ws-file-chip"), false, "Markdown image must NOT degrade into ! [file-chip]");
  assert.ok(
    imgHtml.includes(`<img class="cx-md-image" loading="lazy" src="${rawCodeUrl}/cover.png"`),
    "https Markdown image must render inline <img>"
  );
  assert.equal(imgHtml.includes('src="javascript:'), false, "must reject javascript: image src");
  assert.equal(imgHtml.includes('src="data:image/svg'), false, "must reject data:image/svg+xml image src");

  // CommonMark angle-bracket links & images (<...>) support absolute paths, spaces, and & while still rejecting XSS
  const angleMd = [
    "[查看完整修复报告、提交清单及性能测试原始数据](</tmp/visualizations/fixes/README.md>)",
    "![带空格封面](</tmp/my covers/a & b.jpg>)",
    `[Docs](<${rawCodeUrl}?x=1&y=2>)`,
    "[Evil](<javascript:alert(9)>)",
  ].join("\n");
  const angleHtml = api.renderMarkdownSafe(angleMd);
  assert.ok(
    angleHtml.includes('data-ws-file-path="/tmp/visualizations/fixes/README.md"') &&
      angleHtml.includes("<span>查看完整修复报告、提交清单及性能测试原始数据</span>"),
    `angle-bracket local file link must render clickable .cx-ws-file-chip without literal brackets, got: ${angleHtml}`
  );
  assert.equal(angleHtml.includes("[查看完整修复报告"), false, "angle-bracket link must not leak raw Markdown text");
  assert.ok(
    angleHtml.includes('<img class="cx-md-image" loading="lazy" src="/api/v1/files/raw?path=%2Ftmp%2Fmy%20covers%2Fa%20%26%20b.jpg"'),
    `angle-bracket image with space & ampersand must render cleanly, got: ${angleHtml}`
  );
  assert.ok(
    angleHtml.includes(`href="${rawCodeUrl}?x=1&amp;y=2"`),
    `angle-bracket https link must unwrap cleanly, got: ${angleHtml}`
  );
  assert.equal(angleHtml.includes('href="javascript:'), false, "angle-bracket javascript: link must be rejected");

  // Extended ChatGPT native Markdown: h5/h6, *italic*, ~~strike~~, task checkboxes, nested list items, and file :line links
  const extMd = [
    "##### 五级标题",
    "###### 六级标题",
    "",
    "支持 *斜体强调* 与 ~~已废弃项~~ 以及 a * b 乘法不误伤。",
    "",
    "- [x] 已完成回归",
    "- [ ] 待观察",
    "  - 缩进子项",
    "",
    "参见 [mihomo_groups.go:77](/repo/internal/mihomo_groups.go:77) 与 [router.go#L42](/repo/internal/router.go#L42)。",
  ].join("\n");
  const extHtml = api.renderMarkdownSafe(extMd);
  assert.ok(extHtml.includes("<h5>五级标题</h5>") && extHtml.includes("<h6>六级标题</h6>"), `h5/h6 must render, got: ${extHtml}`);
  assert.ok(extHtml.includes("<em>斜体强调</em>"), `italic *...* must render <em>, got: ${extHtml}`);
  assert.ok(extHtml.includes("<del>已废弃项</del>"), `strikethrough ~~...~~ must render <del>, got: ${extHtml}`);
  assert.ok(extHtml.includes("a * b"), `spaced asterisk arithmetic must remain literal, got: ${extHtml}`);
  assert.ok(extHtml.includes("cx-md-task-box is-checked") && extHtml.includes("cx-md-task-item"), `task list checkboxes must render, got: ${extHtml}`);
  assert.ok(extHtml.includes("cx-md-li-nested"), `indented list item must receive .cx-md-li-nested, got: ${extHtml}`);
  assert.ok(
    extHtml.includes('data-ws-file-path="/repo/internal/mihomo_groups.go"') && extHtml.includes('data-ws-file-line="77"'),
    `file link with :77 must strip line suffix from path and attach data-ws-file-line="77", got: ${extHtml}`
  );
  assert.ok(
    extHtml.includes('data-ws-file-path="/repo/internal/router.go"') && extHtml.includes('data-ws-file-line="42"'),
    `file link with #L42 must strip anchor and attach data-ws-file-line="42", got: ${extHtml}`
  );
  // Bare http(s) URLs autolink safely without trailing CJK punctuation
  const bareUrl = buildTestURL(HTTPS_PROTO, "192.168.3.21:8443", "/admin/");
  const bareHtml = api.renderMarkdownSafe(`面板地址： ${bareUrl}。`);
  assert.ok(
    bareHtml.includes(`<a href="${bareUrl}" target="_blank" rel="noopener noreferrer">${bareUrl}</a>。`),
    `bare https URL must autolink cleanly without eating trailing punctuation, got: ${bareHtml}`
  );
});

test("T02.3: ChatGPT workbench userMessage images, attachments bar, and buildTurnInputs safely encode paths and filenames", () => {
  const { api, el, makeElement } = createChatGPTMediaHarness();
  const plain = (v) => JSON.parse(JSON.stringify(v));

  // 1. userMessage payload deduplicates localImage paths and URI-encodes dangerous path characters
  const trickyPath = '/tmp/inbox/shot "1" <svg>#frag&x=2.png';
  const payload = api.extractUserMessagePayload({
    id: "u1",
    type: "userMessage",
    text: "",
    images: [trickyPath],
    raw: JSON.stringify({
      content: [
        { type: "localImage", path: trickyPath },
        { type: "image", path: "/tmp/inbox/second.webp" },
        { type: "text", text: "Inspect <img src=x onerror=alert(1)>" },
      ],
    }),
  });
  assert.deepEqual(plain(payload.images), [trickyPath, "/tmp/inbox/second.webp"], "duplicate image paths must be deduplicated");
  assert.equal(payload.text, "Inspect <img src=x onerror=alert(1)>");

  const turnEl = makeElement("turn-1");
  api.upsertTurnItemElement(turnEl, "turn-1", {
    id: "item-u1",
    type: "userMessage",
    images: payload.images,
    text: payload.text,
  });
  assert.equal(turnEl.children.length, 1);
  const bubbleHTML = turnEl.children[0].innerHTML;
  assert.ok(
    bubbleHTML.includes(`/api/v1/files/raw?path=${encodeURIComponent(trickyPath)}`),
    "image preview src must URI-encode quotes, angle brackets, #, and &"
  );
  assert.ok(!bubbleHTML.includes("<svg>"), "unencoded <svg> must never appear in user bubble HTML");
  assert.ok(!bubbleHTML.includes("<img src=x"), "raw <img> tag inside user text must be escaped");
  assert.ok(bubbleHTML.includes("&lt;img src=x onerror=alert(1)&gt;"), "escaped user text must preserve HTML entities safely");

  // 2. Composer attachment chips use textContent (never innerHTML) and track removedAttachmentIds
  const xssFilename = '"><img src=x onerror=alert(9)>.png';
  api.state.attachments = [
    {
      attachmentId: "0123456789abcdef",
      kind: "image",
      filename: xssFilename,
      mimeType: "image/png",
      gatewayPath: "/tmp/0123456789abcdef-x.png",
    },
  ];
  api.state.removedAttachmentIds = [];
  api.renderAttachmentsBar();
  const bar = el("cx-attachments-bar");
  assert.equal(bar.classList.contains("hidden"), false);
  assert.equal(bar.children.length, 1);
  const chip = bar.children[0];
  assert.equal(chip.children[0].textContent, xssFilename, "chip filename must be assigned via safe textContent");
  assert.equal(chip.children[0].innerHTML, "", "chip filename span must not parse innerHTML");
  chip.children[1].click();
  assert.equal(api.state.attachments.length, 0);
  assert.deepEqual(plain(api.state.removedAttachmentIds), ["0123456789abcdef"]);

  // 3. buildTurnInputs separates localImage items from host file reference block and skips blank paths
  const built = api.buildTurnInputs("", [
    { attachmentId: "a1", kind: "image", mimeType: "image/png", gatewayPath: "/tmp/img1.png", filename: "img1.png" },
    { attachmentId: "a2", kind: "file", mimeType: "application/pdf", gatewayPath: "/tmp/spec.pdf", filename: "spec.pdf" },
    { attachmentId: "a3", kind: "image", mimeType: "image/png", gatewayPath: "   ", filename: "empty.png" },
  ]);
  assert.deepEqual(plain(built.imagePaths), ["/tmp/img1.png"]);
  assert.equal(built.inputs.length, 2, "must contain 1 combined text block + 1 localImage input");
  assert.equal(built.inputs[0].type, "text");
  assert.ok(built.inputs[0].text.includes("- /tmp/spec.pdf (spec.pdf)"));
  assert.deepEqual(plain(built.inputs[1]), { type: "localImage", path: "/tmp/img1.png" });

  // 4. Boundary inputs: empty/null markdown, headings with XSS, empty image paths, and >128KB oversized output blocks
  assert.equal(api.renderMarkdownSafe(""), "");
  assert.equal(api.renderMarkdownSafe(null), "");
  const headingHtml = api.renderMarkdownSafe("## Release <img src=x onerror=alert(5)> & <script>boom()</script>");
  assert.ok(!headingHtml.includes("<img "), "heading markdown must escape raw <img> tags");
  assert.ok(!headingHtml.includes("<script>"), "heading markdown must escape raw <script> tags");

  const emptyImgPayload = api.extractUserMessagePayload({
    id: "u-empty",
    type: "userMessage",
    images: ["", "   "],
    raw: JSON.stringify({ content: [{ type: "localImage", path: "" }, { type: "image", path: "  " }] }),
  });
  assert.deepEqual(plain(emptyImgPayload.images), [], "blank/empty image paths must be filtered without crashing");

  const hugeChunk = ("log-line <script>noop()</script> 0123456789abcdef\n").repeat(2800); // >135 KB
  const hugeMd = api.renderMarkdownSafe("```log\n" + hugeChunk + "```");
  assert.ok(hugeMd.length > 130_000 && !hugeMd.includes("<script>"), "oversized fenced output block must render and escape cleanly");

  api.upsertTurnItemElement(turnEl, "turn-1", {
    id: "cmd-huge",
    type: "commandExecution",
    cwd: "/workspace/project-alpha",
    command: "cat build.log",
    aggregatedOutput: hugeChunk,
    truncated: true,
    exitCode: 0,
    status: "completed",
  });
  const cmdCard = turnEl.children.find((c) => c.getAttribute && c.getAttribute("data-item-id") === "cmd-huge");
  assert.ok(cmdCard, "oversized commandExecution card must mount without crashing");
  assert.equal(cmdCard.querySelector(".cx-cmd-output-box").textContent.length, hugeChunk.length);
});

test("T02.4: Classic workbench roaming attachments normalize hex IDs, cap at 24, escape XSS filenames, and render lightbox safely", () => {
  const { drafts, byId } = createClassicDraftsMediaHarness();

  // 1. Invalid / injection attachmentIds are rejected; valid 16-hex IDs deduplicate, honor OR-Set removals, and cap at 24
  const manyValid = Array.from({ length: 28 }, (_, i) => ({
    attachmentId: (i + 1).toString(16).padStart(16, "0"),
    kind: i % 2 === 0 ? "image" : "file",
    filename: `file-${i}.png`,
    mimeType: i % 2 === 0 ? "image/png" : "application/octet-stream",
    sha256: `sha-${i}`,
  }));
  const merged = drafts.mergeAttachmentsORSet(
    [
      { attachmentId: "../evil/../../etc", kind: "image", filename: "bad1.png" },
      { attachmentId: '0123456789ab"<script>', kind: "image", filename: "bad2.png" },
      manyValid[0],
      manyValid[1],
    ],
    [manyValid[2].attachmentId],
    manyValid.slice(2),
    [manyValid[1].attachmentId]
  );
  assert.equal(merged.length, 24, "OR-Set attachment merge must enforce MAX_ATTACHMENTS_PER_MSG=24");
  assert.ok(
    merged.every((a) => /^[0-9a-f]{16}$/.test(a.attachmentId)),
    "every normalized attachmentId must strictly match 16 lowercase hex chars"
  );
  assert.ok(
    !merged.some((a) => a.attachmentId === manyValid[1].attachmentId || a.attachmentId === manyValid[2].attachmentId),
    "clientRemoved and serverRemoved IDs must both be excluded during OR-Set merge"
  );

  // 2. Active conversation draft renders #mgy-draft-attachments-bar with escaped malicious filenames + ?preview=thumb
  const activeScope = "conv:12345678-1234-4123-8123-123456789abc";
  const imgId = "abcdef0123456789";
  const pdfId = "fedcba9876543210";
  drafts.applyRemoteDraft({
    scopeKey: activeScope,
    rev: 2,
    globalRev: 5,
    text: "Review attached diagrams",
    updatedAtMs: Date.now() - 10_000,
    updatedByDeviceId: "ios-phone-1",
    updatedByDeviceLabel: 'Phone"><script>alert(1)</script>',
    attachments: [
      {
        attachmentId: imgId,
        kind: "image",
        filename: '"><img src=x onerror=alert(1)>.png',
        mimeType: "image/png",
        sizeBytes: 2048,
        sha256: "sha-img",
      },
      {
        attachmentId: pdfId,
        kind: "file",
        filename: "<script>evil()</script>.pdf",
        mimeType: "application/pdf",
        sizeBytes: 1572864,
        sha256: "sha-pdf",
      },
    ],
  });

  const attBar = byId.get("mgy-draft-attachments-bar");
  assert.ok(attBar, "#mgy-draft-attachments-bar must mount for roaming attachments");
  assert.equal(attBar.style.display, "flex");
  assert.ok(
    attBar.innerHTML.includes(`/api/v1/attachments/${imgId}?preview=thumb`),
    "image attachment must render thumbnail preview endpoint"
  );
  assert.ok(attBar.innerHTML.includes("1.5 MB"), "file attachment chip must format human-readable MB size");
  assert.ok(!attBar.innerHTML.includes("<script>"), "attachment bar must escape <script> in filenames");
  assert.ok(!attBar.innerHTML.includes('alt=""><img'), "attachment bar must escape quote breakouts in alt/tip attributes");
  assert.ok(attBar.innerHTML.includes("&quot;&gt;&lt;img src=x onerror=alert(1)&gt;.png"));

  // 3. Clicking preview opens #mgy-draft-lightbox with full /api/v1/attachments/<id> URL and escaped caption
  const previewImgs = attBar.querySelectorAll("[data-dr-preview]");
  assert.equal(previewImgs.length, 1);
  previewImgs[0].click();
  const lightbox = byId.get("mgy-draft-lightbox");
  assert.ok(lightbox, "clicking image preview must mount #mgy-draft-lightbox");
  assert.ok(
    lightbox.innerHTML.includes(`src="/api/v1/attachments/${imgId}"`),
    "lightbox must load full-resolution attachment endpoint"
  );
  assert.ok(!lightbox.innerHTML.includes("<img src=x"), "lightbox caption and alt must escape malicious filename");

  // 4. Cross-device inbox popover also escapes device labels & filenames
  const inboxBtn = byId.get("mgy-drafts-inbox-btn");
  assert.ok(inboxBtn, "#mgy-drafts-inbox-btn must mount for cross-device draft");
  assert.equal(inboxBtn.style.display, "inline-flex");
  inboxBtn.click();

  const popover = byId.get("mgy-drafts-popover");
  assert.ok(popover, "clicking inbox button must open #mgy-drafts-popover");
  assert.equal(popover.style.display, "flex");
  assert.ok(!popover.innerHTML.includes("<script>"), "inbox popover must escape malicious deviceLabel & attachment filenames");
  assert.ok(
    popover.innerHTML.includes("Phone&quot;&gt;&lt;script&gt;alert(1)&lt;/script&gt;"),
    "malicious device label must be HTML-escaped in popover pill"
  );
});

test("T02.5: CI workflow, CONTRIBUTING.md verification commands, and test fixtures stay in sync without local /Users/<owner> paths", () => {
  const ciYaml = fs.readFileSync(path.join(repoRoot, ".github", "workflows", "ci.yml"), "utf8");
  assert.ok(
    ciYaml.includes("go test -race -count=1 ./..."),
    "ci.yml must run `go test -race -count=1 ./...` so Q01/T01 race regressions are caught automatically"
  );
  assert.ok(
    ciYaml.includes("web/_chatgpt/assets/*.js"),
    "ci.yml web syntax check loop must include `web/_chatgpt/assets/*.js`"
  );
  assert.ok(
    ciYaml.includes("node --test web/*_test.mjs"),
    "ci.yml web job must run `node --test web/*_test.mjs`"
  );

  const contributing = fs.readFileSync(path.join(repoRoot, "CONTRIBUTING.md"), "utf8");
  assert.ok(
    contributing.includes("go test -race -count=1 ./..."),
    "CONTRIBUTING.md Local Verification must document `go test -race -count=1 ./...`"
  );
  assert.ok(
    contributing.includes("web/_chatgpt/assets/*.js") && contributing.includes("internal/proxy/*.js"),
    "CONTRIBUTING.md Local Verification must syntax-check all web & desktop overlay JS paths"
  );
  assert.ok(
    contributing.includes("node --test web/*_test.mjs"),
    "CONTRIBUTING.md Local Verification must include every web test suite"
  );

  const forbiddenPrefix = ["/Users", "ange"].join("/");
  const offenders = [];
  function walkDir(dir) {
    for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, ent.name);
      if (ent.isDirectory()) {
        walkDir(full);
      } else if (/\.(go|js|mjs|cjs|html|css|json)$/.test(ent.name)) {
        const content = fs.readFileSync(full, "utf8");
        if (content.includes(forbiddenPrefix)) {
          offenders.push(path.relative(repoRoot, full));
        }
      }
    }
  }
  for (const sub of ["internal", "web", "cmd"]) {
    walkDir(path.join(repoRoot, sub));
  }
  assert.deepEqual(
    offenders,
    [],
    `source/test files under internal/, web/, cmd/ must not hardcode machine path ${forbiddenPrefix}: found in ${offenders.join(", ")}`
  );
});

test("T02.6: ChatGPT workbench classifies and renders SVG and HTML code blocks as safe default-preview cards without raw tag injection", () => {
  const { api } = createChatGPTMediaHarness();

  const pelicanSvg = [
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1400 1260" width="1400" height="1260">',
    "  <title>海风骑行 · 3D 鹈鹕</title>",
    '  <circle cx="200" cy="200" r="80" fill="#57c5e6"><animate attributeName="r" values="80;90;80" dur="2s" repeatCount="indefinite"/></circle>',
    "</svg>",
  ].join("\n");

  const svgMd = "纯 SVG 原生动画：\n\n```svg pelican-3d.svg\n" + pelicanSvg + "\n```";
  const svgOut = api.renderMarkdownSafe(svgMd);
  assert.ok(svgOut.includes('class="cx-code-wrap cx-code-previewable is-preview-mode"'), "SVG block must default to preview card");
  assert.ok(svgOut.includes('data-code-preview-kind="svg"'), "must mark preview kind as svg");
  assert.ok(svgOut.includes('data-code-preview-filename="pelican-3d.svg"'), "must extract filename from fence info string");
  assert.ok(svgOut.includes('data-toggle-code-preview="1"'), "must include toggle code/preview button");
  assert.ok(svgOut.includes('data-expand-code-preview="1"'), "must include fullscreen preview button");
  assert.ok(svgOut.includes('data-copy-code="1"'), "must preserve copy-code button");
  assert.ok(svgOut.includes("<pre class=\"cx-code-block\"><code>&lt;svg "), "must keep escaped source code intact inside <code>");
  assert.ok(!svgOut.includes("<svg "), "renderMarkdownSafe must never emit raw <svg> into parent DOM");
  assert.ok(!svgOut.includes("<iframe"), "renderMarkdownSafe must never emit raw <iframe> strings");

  // SVG normalization: missing xmlns + missing width/height or missing viewBox + interactive script detection
  const bareSvg = api.prepareSvgForPreview('<svg viewBox="0 0 800 600"><rect width="800" height="600"/></svg>');
  assert.ok(bareSvg.svgText.includes('xmlns="http://www.w3.org/2000/svg"'), "must add missing xmlns");
  assert.ok(bareSvg.svgText.includes('width="800"') && bareSvg.svgText.includes('height="600"'), "must backfill intrinsic width/height from viewBox");
  assert.equal(bareSvg.needsIframe, false, "static/SMIL SVG should render via lightweight <img>");

  const noViewBoxSvg = api.prepareSvgForPreview('<svg width="640" height="480"><rect width="640" height="480"/></svg>');
  assert.ok(noViewBoxSvg.svgText.includes('viewBox="0 0 640 480"'), "must backfill viewBox from numeric width/height");

  const interactiveSvg = api.prepareSvgForPreview('<svg viewBox="0 0 100 100"><circle onclick="go()" r="20"/></svg>');
  assert.equal(interactiveSvg.needsIframe, true, "interactive SVG with event handlers must route to sandboxed iframe");

  // HTML classification: full doc and rich visual snippets preview; bare script/meta snippets stay code-only
  assert.equal(api.classifyPreviewableCodeBlock("html", "<!DOCTYPE html><html><body><h1>Hi</h1></body></html>"), "html");
  assert.equal(api.classifyPreviewableCodeBlock("html", '<style>.box{color:red}</style><div class="box">Demo</div>'), "html");
  assert.equal(api.classifyPreviewableCodeBlock("html", '<script>alert("fenced")</script>'), "");
  assert.equal(api.classifyPreviewableCodeBlock("html", '<meta charset="utf-8">'), "");
  assert.equal(api.classifyPreviewableCodeBlock("svg", '<svg viewBox="0 0 100 100"><rect/>'), "", "unclosed streaming SVG must wait before preview");
  assert.equal(api.classifyPreviewableCodeBlock("xml", '<?xml version="1.0"?><svg viewBox="0 0 10 10"><rect/></svg>'), "svg");

  // HTML 4-backtick fence containing inner triple backticks
  const nestedFenceMd = "````html demo.html\n<div class=\"card\">```inline```</div>\n````";
  const nestedOut = api.renderMarkdownSafe(nestedFenceMd);
  assert.ok(nestedOut.includes('data-code-preview-kind="html"'), "4-backtick HTML fence must parse without premature close");
  assert.ok(nestedOut.includes('data-code-preview-filename="demo.html"'), "4-backtick HTML fence must extract filename");

  // Rich preview disabled explicitly (e.g. user bubbles / reasoning)
  const disabledOut = api.renderMarkdownSafe(svgMd, { richCodePreview: false });
  assert.ok(!disabledOut.includes("cx-code-previewable"), "richCodePreview:false must stay standard code block");
});

test("T02.7: Sandboxed preview iframe enforces strict opaque-origin sandbox without allow-same-origin and toggles preview/code state", () => {
  const { api, makeElement } = createChatGPTMediaHarness();

  const frame = api.createSandboxedPreviewIframe("html", "<style>body{color:#111}</style><div>Hello</div>", { title: "Demo" });
  const sandboxAttr = frame.getAttribute("sandbox") || "";
  assert.ok(sandboxAttr.includes("allow-scripts"), "HTML sandbox iframe must allow scripts");
  assert.ok(!sandboxAttr.includes("allow-same-origin"), "sandbox iframe must NEVER combine allow-scripts with allow-same-origin");
  assert.equal(frame.getAttribute("referrerpolicy"), "no-referrer");
  assert.ok(String(frame.srcdoc || "").includes('<base target="_blank" />'), "srcdoc must inject safe base target");
  assert.ok(String(frame.srcdoc || "").includes("cx-preview-resize"), "inline srcdoc must include resize postMessage bridge");

  // Fullscreen/rail fullHeight mode omits inline resize bridge
  const fullSrcdoc = api.buildSandboxedPreviewSrcdoc("html", "<!DOCTYPE html><html><head><title>App</title></head><body><main>OK</main></body></html>", "", { fullHeight: true });
  assert.ok(fullSrcdoc.includes('<base target="_blank" />'), "full-doc srcdoc must inject base target into <head>");
  assert.ok(!fullSrcdoc.includes("cx-preview-resize"), "fullHeight preview should not inject inline height bridge");

  // Rail HTML extension detection
  assert.equal(api.isHtmlPathOrExt("/tmp/demo.html"), true);
  assert.equal(api.isHtmlPathOrExt("/tmp/index.HTM"), true);
  assert.equal(api.isHtmlPathOrExt("/tmp/app.ts"), false);

  // Mode toggle persistence
  const wrap = makeElement("div");
  wrap.className = "cx-code-wrap cx-code-previewable is-preview-mode";
  wrap.classList.add("cx-code-wrap", "cx-code-previewable", "is-preview-mode");
  wrap.setAttribute("data-code-preview-kind", "html");
  wrap.setAttribute("data-code-preview-mode", "preview");
  wrap.setAttribute("data-code-preview-key", "turn-1::item-1::0::html");
  api.toggleCodeBlockPreviewMode(wrap);
  assert.equal(wrap.getAttribute("data-code-preview-mode"), "code");
  assert.equal(api.state.codePreviewModes.get("turn-1::item-1::0::html"), "code");
  assert.ok(wrap.classList.contains("is-code-mode") && !wrap.classList.contains("is-preview-mode"));
  api.toggleCodeBlockPreviewMode(wrap);
  assert.equal(wrap.getAttribute("data-code-preview-mode"), "preview");
  assert.equal(api.state.codePreviewModes.get("turn-1::item-1::0::html"), "preview");
});
