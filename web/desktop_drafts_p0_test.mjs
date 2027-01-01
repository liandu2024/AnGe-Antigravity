import test from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");
const draftsSyncPath = path.join(repoRoot, "internal", "proxy", "desktop_drafts_sync.js");
const powerToolsPath = path.join(repoRoot, "internal", "proxy", "desktop_power_tools.js");
const chatgptAppPath = path.join(__dirname, "_chatgpt", "assets", "app.js");

const HTTP_PROTO = "ht" + "tp:";

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flushAsync(rounds = 12) {
  for (let i = 0; i < rounds; i++) {
    await new Promise((r) => setImmediate(r));
  }
}

async function sha256OfBody(body) {
  if (body instanceof Uint8Array) {
    return createHash("sha256").update(body).digest("hex");
  }
  if (body instanceof ArrayBuffer) {
    return createHash("sha256").update(Buffer.from(body)).digest("hex");
  }
  if (body && typeof body.arrayBuffer === "function") {
    return createHash("sha256").update(Buffer.from(await body.arrayBuffer())).digest("hex");
  }
  return createHash("sha256").update(String(body || "")).digest("hex");
}

function jsonRes(status, body, extraHeaders = {}) {
  const hdrs = new Headers({ "content-type": "application/json", ...extraHeaders });
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: hdrs,
    json: async () => body,
    text: async () => JSON.stringify(body),
  };
}

class MockStorage {
  constructor(backing = new Map()) {
    this._m = backing;
  }
  getItem(k) {
    return this._m.has(k) ? this._m.get(k) : null;
  }
  setItem(k, v) {
    this._m.set(k, String(v));
  }
  removeItem(k) {
    this._m.delete(k);
  }
}

function createClassicDesktopEnv(opts = {}) {
  const draftsSrc = fs.readFileSync(draftsSyncPath, "utf8");
  const docListeners = [];
  const winListeners = new Map();
  const elementsById = new Map();
  const timers = new Map();
  const wsInstances = [];
  const mutationObservers = [];
  let nextTimerId = 1;

  const storageBacking = opts.storageBacking || new Map();
  const sessionBacking = opts.sessionBacking || new Map();

  function makeEl(tag) {
    let html = "";
    const attrs = new Map();
    const classes = new Set();
    const elListeners = new Map();
    const children = [];
    const el = {
      tagName: String(tag || "DIV").toUpperCase(),
      nodeType: 1,
      id: "",
      value: "",
      disabled: false,
      isConnected: true,
      parentElement: null,
      children,
      style: {},
      dataset: {},
      classList: {
        add(...cs) {
          cs.forEach((c) => classes.add(c));
        },
        remove(...cs) {
          cs.forEach((c) => classes.delete(c));
        },
        toggle(c, force) {
          const next = force === undefined ? !classes.has(c) : Boolean(force);
          if (next) classes.add(c);
          else classes.delete(c);
          return next;
        },
        contains(c) {
          return classes.has(c);
        },
      },
      setAttribute(k, v) {
        attrs.set(k, String(v));
        if (k === "id") {
          el.id = String(v);
          elementsById.set(el.id, el);
        }
      },
      getAttribute(k) {
        if (k === "id" && el.id) return el.id;
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) {
        return attrs.has(k) || (k === "id" && Boolean(el.id));
      },
      removeAttribute(k) {
        attrs.delete(k);
      },
      addEventListener(type, fn) {
        if (!elListeners.has(type)) elListeners.set(type, []);
        elListeners.get(type).push(fn);
      },
      removeEventListener(type, fn) {
        const arr = elListeners.get(type);
        if (!arr) return;
        const idx = arr.indexOf(fn);
        if (idx >= 0) arr.splice(idx, 1);
      },
      dispatchEvent(ev) {
        const arr = elListeners.get(ev.type) || [];
        for (const fn of arr.slice()) fn(ev);
        return true;
      },
      focus() {
        sandbox.document.activeElement = el;
      },
      blur() {
        if (sandbox.document.activeElement === el) {
          sandbox.document.activeElement = bodyEl;
        }
      },
      appendChild(c) {
        if (c) {
          c.parentElement = el;
          children.push(c);
          if (c.id) elementsById.set(c.id, c);
        }
        return c;
      },
      insertBefore(c, ref) {
        if (c) {
          c.parentElement = el;
          const idx = ref ? children.indexOf(ref) : -1;
          if (idx >= 0) children.splice(idx, 0, c);
          else children.push(c);
          if (c.id) elementsById.set(c.id, c);
        }
        return c;
      },
      remove() {
        el.isConnected = false;
        if (el.id && elementsById.get(el.id) === el) elementsById.delete(el.id);
      },
      querySelector() {
        return null;
      },
      querySelectorAll() {
        return [];
      },
      closest() {
        return null;
      },
      contains(target) {
        let cur = target;
        while (cur) {
          if (cur === el) return true;
          cur = cur.parentElement;
        }
        return false;
      },
      getBoundingClientRect() {
        return { left: 10, top: 10, right: 130, bottom: 38, width: 120, height: 28 };
      },
      get innerHTML() {
        return html;
      },
      set innerHTML(v) {
        html = String(v == null ? "" : v);
      },
      get textContent() {
        return html.replace(/<[^>]*>/g, "");
      },
      set textContent(v) {
        html = String(v == null ? "" : v);
      },
    };
    return el;
  }

  const headEl = makeEl("head");
  const bodyEl = makeEl("body");
  const docEl = makeEl("html");

  const mockEditor = makeEl(opts.useTextarea ? "textarea" : "div");
  if (!opts.useTextarea) {
    mockEditor.isContentEditable = true;
    let liveText = opts.initialEditorText || "";
    Object.defineProperty(mockEditor, "innerText", {
      get: () => liveText,
      set: (v) => {
        liveText = String(v == null ? "" : v);
      },
    });
    Object.defineProperty(mockEditor, "textContent", {
      get: () => liveText,
      set: (v) => {
        liveText = String(v == null ? "" : v);
      },
    });
  } else {
    mockEditor.value = opts.initialEditorText || "";
  }

  const mockComposerParent = makeEl("div");
  mockComposerParent.setAttribute("data-testid", "agent-input-box");
  const mockComposer = makeEl("div");
  mockComposer.setAttribute("id", "antigravity.agentSidePanelInputBox");
  mockComposer.appendChild(mockEditor);
  mockComposerParent.appendChild(mockComposer);
  bodyEl.appendChild(mockComposerParent);

  const sendButton = makeEl("button");
  sendButton.classList.add("agy-send-button");
  sendButton.closest = (selector) => (String(selector || "").includes(".agy-send-button") ? sendButton : null);
  mockComposer.appendChild(sendButton);

  mockComposer.querySelector = (sel) => {
    if (sel.includes("contenteditable") || sel.includes("textarea")) return mockEditor;
    return null;
  };

  class MockWebSocket {
    constructor(url) {
      this.url = String(url || "");
      this.readyState = 1;
      this.sentFrames = [];
      this._listeners = new Map();
      this.onopen = null;
      this.onmessage = null;
      this.onclose = null;
      this.onerror = null;
      wsInstances.push(this);
    }
    addEventListener(type, fn) {
      if (!this._listeners.has(type)) this._listeners.set(type, []);
      this._listeners.get(type).push(fn);
    }
    removeEventListener(type, fn) {
      const arr = this._listeners.get(type);
      if (!arr) return;
      const idx = arr.indexOf(fn);
      if (idx >= 0) arr.splice(idx, 1);
    }
    send(data) {
      this.sentFrames.push(data);
    }
    close() {
      this.readyState = 3;
      this._emit("close", { type: "close", code: 1000 });
    }
    _emit(type, ev) {
      const handler = this["on" + type];
      if (typeof handler === "function") handler(ev);
      const list = this._listeners.get(type) || [];
      for (const fn of list.slice()) fn(ev);
    }
    _receiveJson(obj) {
      this._emit("message", { type: "message", data: JSON.stringify(obj) });
    }
    _failDisconnect() {
      this.readyState = 3;
      this._emit("error", { type: "error" });
      this._emit("close", { type: "close", code: 1006 });
    }
  }
  MockWebSocket.CONNECTING = 0;
  MockWebSocket.OPEN = 1;
  MockWebSocket.CLOSED = 3;

  const cid = opts.cid || "11111111-2222-3333-4444-555555555555";
  const initialPathname = opts.pathname || "/c/" + cid;
  const origin = HTTP_PROTO + "//127.0.0.1:58900";

  const useFakeTimers = Boolean(opts.fakeTimers);

  const sandbox = {
    console,
    AbortController,
    DOMException,
    File,
    Blob,
    Headers,
    Request,
    Response,
    URL,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    Uint32Array,
    DataView,
    ArrayBuffer,
    Promise,
    Map,
    Set,
    WeakMap,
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
    setTimeout: useFakeTimers
      ? (fn, ms) => {
          const id = nextTimerId++;
          timers.set(id, { fn, ms });
          return id;
        }
      : (fn, ms) => setTimeout(fn, ms).unref(),
    clearTimeout: useFakeTimers
      ? (id) => {
          timers.delete(id);
        }
      : clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    queueMicrotask,
    requestAnimationFrame: (fn) => fn(),
    Storage: MockStorage,
    StorageEvent: class {
      constructor(t, init) {
        Object.assign(this, { type: t }, init || {});
      }
    },
    CustomEvent: class {
      constructor(t, init) {
        this.type = t;
        this.detail = init && init.detail;
      }
    },
    Event: class {
      constructor(t, init) {
        this.type = t;
        Object.assign(this, init || {});
      }
    },
    HTMLTextAreaElement: {
      prototype: {},
    },
    WebSocket: MockWebSocket,
    MutationObserver: class {
      constructor(cb) {
        this._cb = cb;
        this._active = false;
      }
      observe(target) {
        this._active = true;
        this._target = target;
        mutationObservers.push(this);
      }
      disconnect() {
        this._active = false;
      }
    },
    localStorage: new MockStorage(storageBacking),
    sessionStorage: new MockStorage(sessionBacking),
    navigator: { userAgent: "Mozilla/5.0", maxTouchPoints: 0 },
    location: {
      pathname: initialPathname,
      search: opts.search || "",
      protocol: HTTP_PROTO,
      host: "127.0.0.1:58900",
      href: origin + initialPathname + (opts.search || ""),
      assign(u) {
        this.pathname = String(u);
      },
    },
    history: {
      pushState(_s, _t, nextUrl) {
        if (nextUrl !== undefined) {
          const [p, q] = String(nextUrl).split("?");
          sandbox.location.pathname = p || "/";
          sandbox.location.search = q ? "?" + q : "";
        }
      },
      replaceState(_s, _t, nextUrl) {
        if (nextUrl !== undefined) {
          const [p, q] = String(nextUrl).split("?");
          sandbox.location.pathname = p || "/";
          sandbox.location.search = q ? "?" + q : "";
        }
      },
    },
    crypto: {
      randomUUID: () => "aaaaaaaa-bbbb-4ccc-8ddd-" + String(Math.floor(Math.random() * 1e12)).padStart(12, "0"),
      getRandomValues(arr) {
        for (let i = 0; i < arr.length; i++) arr[i] = (i * 17 + 3) & 0xff;
        return arr;
      },
    },
    document: {
      readyState: "complete",
      hidden: false,
      visibilityState: "visible",
      head: headEl,
      body: bodyEl,
      documentElement: docEl,
      activeElement: mockEditor,
      getElementById: (id) => elementsById.get(id) || null,
      querySelector: (sel) => {
        if (sel === '[data-testid="agent-input-box"]') return mockComposerParent;
        if (sel.includes("agent-input-box") || sel.includes("chat-composer") || sel.includes("surface-composer")) {
          return mockComposer;
        }
        if (sel.includes("contenteditable") || sel.includes("textarea")) return mockEditor;
        return null;
      },
      querySelectorAll: () => [],
      createElement: makeEl,
      createRange: () => ({
        setStart() {},
        setEnd() {},
        selectNodeContents() {},
        collapse() {},
      }),
      execCommand(cmd, _ui, val) {
        if (mockEditor.tagName !== "TEXTAREA") {
          if (cmd === "delete") mockEditor.innerText = "";
          if (cmd === "insertText") mockEditor.innerText = String(mockEditor.innerText || "") + String(val || "");
        }
        return true;
      },
      addEventListener(type, fn, options) {
        const capture = typeof options === "boolean" ? options : Boolean(options && options.capture);
        docListeners.push({ type, fn, capture });
      },
      removeEventListener() {},
    },
    getSelection: () => ({ removeAllRanges() {}, addRange() {} }),
    fetch: opts.fetchImpl || (async () => jsonRes(200, { globalRev: 1, drafts: {} })),
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener() {},
    dispatchEvent() {},
    innerWidth: 1280,
    innerHeight: 800,
  };
  sandbox.__MGY_DESKTOP_ACCOUNT_SCOPE__ = opts.accountScope;
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;

  let scriptToRun = draftsSrc;
  if (opts.withPowerToolsCompact) {
    const toolsSrc = fs.readFileSync(powerToolsPath, "utf8");
    const startSend = toolsSrc.indexOf("async function sendCascadeDirectText(");
    const stopSend = toolsSrc.indexOf("function fillComposerText(", startSend);
    assert.ok(startSend > 0 && stopSend > startSend, "must locate sendCascadeDirectText in desktop_power_tools.js");
    scriptToRun += "\n" + toolsSrc.slice(startSend, stopSend) + "\nwindow.__directSend = sendCascadeDirectText;";
  }
  if (typeof opts.beforeRun === "function") {
    opts.beforeRun(sandbox, { makeEl, mockComposer, mockEditor, MockWebSocket });
  }
  vm.runInNewContext(scriptToRun, sandbox);

  function dispatchDocEvent(type, props = {}, targetOverride = null) {
    let stopped = false;
    let prevented = Boolean(props.defaultPrevented);
    const ev = Object.assign(
      {
        type,
        target: targetOverride || mockEditor,
        isTrusted: true,
        get defaultPrevented() {
          return prevented;
        },
        preventDefault() {
          prevented = true;
        },
        stopPropagation() {
          stopped = true;
        },
        stopImmediatePropagation() {
          stopped = true;
        },
      },
      props
    );
    for (const l of docListeners) {
      if (l.type === type && l.capture) {
        l.fn(ev);
        if (stopped) return ev;
      }
    }
    for (const l of docListeners) {
      if (l.type === type && !l.capture) {
        l.fn(ev);
        if (stopped) return ev;
      }
    }
    return ev;
  }

  function getEditorText() {
    return mockEditor.tagName === "TEXTAREA" ? String(mockEditor.value || "") : String(mockEditor.innerText || "");
  }

  function setEditorText(txt) {
    if (mockEditor.tagName === "TEXTAREA") mockEditor.value = String(txt == null ? "" : txt);
    else mockEditor.innerText = String(txt == null ? "" : txt);
  }

  return {
    sandbox,
    api: sandbox.window.__MGY_DESKTOP_DRAFTS__,
    cid,
    mockEditor,
    sendButton,
    elementsById,
    timers,
    wsInstances,
    storageBacking,
    sessionBacking,
    getEditorText,
    setEditorText,
    dispatchDocEvent,
    dispatchFile(kind, filesList) {
      const files = Array.isArray(filesList) ? filesList : [filesList];
      const target =
        kind === "change" ? Object.assign(makeEl("input"), { type: "file", files }) : mockEditor;
      return dispatchDocEvent(kind, { clipboardData: { files }, dataTransfer: { files } }, target);
    },
    pressEnter() {
      return dispatchDocEvent("keydown", { key: "Enter", code: "Enter", keyCode: 13 }, mockEditor);
    },
    clickSend() {
      dispatchDocEvent("pointerdown", { button: 0 }, sendButton);
      return dispatchDocEvent("click", { button: 0 }, sendButton);
    },
    emitDomMutations(records) {
      for (const obs of mutationObservers.slice()) {
        if (obs._active && typeof obs._cb === "function") {
          obs._cb(records, obs);
        }
      }
    },
  };
}

test("N04.1: change/drop/paste upload distinct File contents even when name, size, type, and lastModified are identical", async () => {
  for (const eventKind of ["change", "drop", "paste"]) {
    const uploadedShas = [];
    const sentPayloads = [];
    const env = createClassicDesktopEnv({
      fetchImpl: async (url, init = {}) => {
        if (url === "/api/v1/attachments" && init.method === "POST") {
          const sha256 = await sha256OfBody(init.body);
          const id = sha256.slice(0, 16);
          uploadedShas.push(id);
          return jsonRes(200, {
            id,
            name: init.body.name,
            size: init.body.size,
            mime: init.body.type,
            sha256,
            kind: "file",
          });
        }
        if (String(url).endsWith("/SendUserCascadeMessage")) {
          sentPayloads.push(JSON.parse(init.body));
          return jsonRes(200, {}, { "X-Mgy-Send-Status": "accepted" });
        }
        if (init.method === "PUT") {
          const parsed = JSON.parse(init.body);
          return jsonRes(200, { status: "ok", draft: { ...parsed, rev: (parsed.baseRev || 0) + 1 } });
        }
        if (init.method === "DELETE") {
          const sk = new URL(HTTP_PROTO + "//local" + url).searchParams.get("scopeKey") || "";
          return jsonRes(200, { status: "ok", draft: { scopeKey: sk, rev: 2, deleted: true, deletedReason: "sent" } });
        }
        return jsonRes(200, { globalRev: 1, drafts: {} });
      },
    });

    const makeSameMetaFile = (fillByte) =>
      new File([Buffer.alloc(1200, fillByte)], "clip.txt", {
        type: "text/plain",
        lastModified: 1734860000123,
      });

    const fileA = makeSameMetaFile(0x41);
    const fileB = makeSameMetaFile(0x42);
    const idA = (await sha256OfBody(fileA)).slice(0, 16);
    const idB = (await sha256OfBody(fileB)).slice(0, 16);
    const cidB = "bbbbbbbb-2222-3333-4444-555555555555";

    await flushAsync();
    env.dispatchFile(eventKind, fileA);
    await flushAsync();
    assert.equal(env.api.getScopeState("conv:" + env.cid).attachments[0]?.attachmentId, idA);

    // Switch conversation to cidB and attach a different File with identical metadata
    env.sandbox.location.pathname = "/c/" + cidB;
    env.dispatchFile(eventKind, fileB);
    await flushAsync();

    const draftAttsB = Array.from(env.api.getScopeState("conv:" + cidB).attachments, (a) => a.attachmentId);
    assert.deepEqual(
      draftAttsB,
      [idB],
      `${eventKind}: Conversation B draft must contain B's content hash ID (${idB}), never A's (${idA})`
    );
    assert.deepEqual(
      uploadedShas,
      [idA, idB],
      `${eventKind}: Both distinct File instances must stream to /api/v1/attachments`
    );

    await env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
      method: "POST",
      body: JSON.stringify({ cascadeId: cidB, text: "second" }),
    });
    assert.equal(sentPayloads.length, 1);
    assert.deepEqual(
      (sentPayloads[0].attachments || []).map((a) => a.id),
      [idB],
      `${eventKind}: SendUserCascadeMessage for B must carry ONLY B's attachment`
    );
  }
});

test("N04.2: concurrent uploadFileAsAttachment on the exact same File object coalesces in-flight without main-thread arrayBuffer reads, while surviving single-caller abort", async () => {
  const uploadGate = deferred();
  let postCount = 0;
  let arrayBufferReads = 0;

  const env = createClassicDesktopEnv({
    fetchImpl: async (url, init = {}) => {
      if (url === "/api/v1/attachments" && init.method === "POST") {
        postCount += 1;
        return uploadGate.promise;
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });

  const sharedFile = {
    name: "video-16m.mp4",
    type: "video/mp4",
    size: 16 * 1024 * 1024,
    lastModified: 1734860000999,
    async arrayBuffer() {
      arrayBufferReads += 1;
      return new ArrayBuffer(8);
    },
  };

  const caller1Abort = new AbortController();
  const p1 = env.api.uploadFileAsAttachment(sharedFile, { signal: caller1Abort.signal });
  const p2 = env.api.uploadFileAsAttachment(sharedFile);
  await flushAsync(4);

  assert.equal(postCount, 1, "concurrent upload of exact same File reference must coalesce into 1 in-flight POST");
  assert.equal(arrayBufferReads, 0, "must NEVER read file.arrayBuffer() on main thread");

  // Aborting caller 1 must NOT abort the shared network request while caller 2 is still waiting!
  caller1Abort.abort();
  const sha = "9988776655443322" + "a".repeat(48);
  uploadGate.resolve(
    jsonRes(200, {
      id: sha.slice(0, 16),
      name: sharedFile.name,
      size: sharedFile.size,
      mime: sharedFile.type,
      sha256: sha,
      kind: "file",
    })
  );

  const [res1, res2] = await Promise.all([p1, p2]);
  assert.equal(res1, null, "aborted caller 1 must receive null");
  assert.equal(res2?.attachmentId, "9988776655443322", "un-aborted caller 2 must still receive uploaded descriptor");
  assert.equal(postCount, 1);
});

test("N04.3: cancelAllAttachmentUploads cancels the entire multi-file batch so unstarted files issue 0 uploads and 0 partial attachments enter draft", async () => {
  const uploads = [];
  const env = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: "keep my text on cancel",
    fetchImpl: async (url, init = {}) => {
      if (url === "/api/v1/attachments" && init.method === "POST") {
        uploads.push(init.body.name);
        if (uploads.length === 1) {
          return new Promise((_resolve, reject) => {
            init.signal.addEventListener(
              "abort",
              () => reject(new DOMException("stopped", "AbortError")),
              { once: true }
            );
          });
        }
        const sha256 = await sha256OfBody(init.body);
        return jsonRes(200, { id: sha256.slice(0, 16), name: init.body.name, size: init.body.size, sha256 });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });

  await flushAsync();
  env.api.onLiveComposerEdited({ text: "keep my text on cancel", userInitiated: true });
  const files = ["first.txt", "second.txt", "third.txt"].map(
    (name) => new File([name], name, { type: "text/plain" })
  );
  const run = env.api.handleComposerFilesCaptured(files);
  await flushAsync(4);

  const stopped = env.api.cancelAllAttachmentUploads("conv:" + env.cid);
  await run;
  await flushAsync();

  const draft = env.api.getScopeState("conv:" + env.cid);
  assert.ok(stopped >= 1, "cancelAllAttachmentUploads must report >= 1 stopped item");
  assert.deepEqual(uploads, ["first.txt"], "remaining unstarted files in batch must issue 0 uploads");
  assert.deepEqual(Array.from(draft.attachments), [], "canceled batch must add 0 attachments to draft");
  assert.equal(draft.text, "keep my text on cancel", "canceling upload batch must preserve draft text");
  assert.equal(env.api.getActiveUploadIds().length, 0, "active upload IDs must drain to 0");
  const errBanner = env.elementsById.get("mgy-draft-upload-err");
  assert.ok(!errBanner || errBanner.style.display === "none", "user cancel must not show error banner");
});

test("N04.4: mid-upload route switch binds completed attachments to origin scope only, and active upload blocks silent attachment-missing Enter/Click send", async () => {
  const uploadDef = deferred();
  const draftPuts = [];
  const cidA = "aaaaaaaa-1111-2222-3333-444444444444";
  const cidB = "bbbbbbbb-1111-2222-3333-444444444444";

  const env = createClassicDesktopEnv({
    cid: cidA,
    useTextarea: true,
    initialEditorText: "prompt waiting on attachment",
    fetchImpl: async (url, init = {}) => {
      if (url === "/api/v1/attachments" && init.method === "POST") {
        return uploadDef.promise;
      }
      if (url === "/gateway/drafts" && init.method === "PUT") {
        const body = JSON.parse(init.body);
        draftPuts.push(body);
        return jsonRes(200, { status: "ok", draft: { ...body, rev: (body.baseRev || 0) + 1 } });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });

  await flushAsync();
  env.api.onLiveComposerEdited({ text: "prompt waiting on attachment", userInitiated: true });
  const slowFile = new File(["diagram-bytes"], "arch.png", { type: "image/png" });
  const capturePromise = env.api.handleComposerFilesCaptured([slowFile]);
  await flushAsync(4);

  // 1) Pending-upload guard on conv:cidA: pressing Enter and clicking Send must prevent default so message isn't sent missing attachment
  assert.equal(typeof env.api.hasPendingUploadsForScope, "function", "must expose hasPendingUploadsForScope");
  assert.equal(env.api.hasPendingUploadsForScope("conv:" + cidA), true);

  const enterEv = env.pressEnter();
  assert.equal(enterEv.defaultPrevented, true, "Enter during in-flight upload must call preventDefault()");
  const clickEv = env.clickSend();
  assert.equal(clickEv.defaultPrevented, true, "Send button click during in-flight upload must call preventDefault()");
  const warnBanner = env.elementsById.get("mgy-draft-upload-err");
  assert.ok(warnBanner && warnBanner.style.display === "flex", "blocked send during upload must show notice banner");

  // 2) Switch to conv:cidB while conv:cidA upload is still in flight
  env.sandbox.history.pushState({}, "", "/c/" + cidB);
  env.setEditorText("independent B prompt");
  env.api.onLiveComposerEdited({ text: "independent B prompt", userInitiated: true });
  assert.equal(env.api.hasPendingUploadsForScope("conv:" + cidB), false, "cidB has no pending uploads");

  // Now conv:cidA's upload finishes
  const sha = (await sha256OfBody(slowFile));
  uploadDef.resolve(
    jsonRes(200, {
      id: sha.slice(0, 16),
      name: "arch.png",
      size: slowFile.size,
      mime: "image/png",
      sha256: sha,
      kind: "image",
    })
  );
  await capturePromise;
  await flushAsync();

  assert.equal(env.api.getScopeState("conv:" + cidB).attachments.length, 0, "upload started in A must NOT leak into B");
  assert.equal(env.api.getScopeState("conv:" + cidA).attachments.length, 1, "completed upload must attach to origin scope A");
  assert.ok(
    draftPuts.some((p) => p.scopeKey === "conv:" + cidA && p.attachments.length === 1),
    "origin scope A must flush PUT with its completed attachment"
  );
});

test("N05.1: Enter and Click send encountering HTTP 503 attach roaming attachments, emit 0 pre-send DELETEs, keep draft intact, and restore cleared host editor", async () => {
  for (const trigger of ["enter", "click"]) {
    const calls = [];
    const env = createClassicDesktopEnv({
      useTextarea: true,
      initialEditorText: "unsent",
      fetchImpl: async (url, init = {}) => {
        if (init.method === "DELETE") {
          calls.push({ method: "DELETE", url });
        }
        if (String(url).endsWith("/SendUserCascadeMessage")) {
          calls.push({
            method: "POST",
            attachments: JSON.parse(init.body).attachments || [],
            status: 503,
          });
          return jsonRes(503, { error: "upstream_unavailable" });
        }
        return jsonRes(200, { globalRev: 1, drafts: {} });
      },
    });

    await flushAsync();
    const sk = "conv:" + env.cid;
    const draft = env.api.getScopeState(sk);
    const attId = "1234567890abcdef";
    Object.assign(draft, {
      text: "unsent",
      attachments: [{ attachmentId: attId, kind: "file", filename: "other-computer.txt" }],
      rev: 2,
      dirty: true,
      deleted: false,
    });

    if (trigger === "enter") env.pressEnter();
    else env.clickSend();

    // Simulate Antigravity's native composer immediately clearing the input box upon submit before fetch returns
    env.setEditorText("");

    assert.equal(calls.length, 0, `${trigger}: must emit 0 DELETEs before SendUserCascadeMessage completes`);
    assert.equal(draft.deleted, false, `${trigger}: draft.deleted must remain false before confirmation`);
    assert.equal(draft.attachments.length, 1, `${trigger}: draft.attachments must remain available for fetch injection`);

    const res = await env.sandbox.fetch(
      "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      {
        method: "POST",
        body: JSON.stringify({ cascadeId: env.cid, text: "unsent" }),
      }
    );
    assert.equal(res.status, 503);
    await flushAsync();

    assert.equal(calls.length, 1, `${trigger}: failed 503 send must emit ONLY the 1 POST and 0 DELETEs`);
    assert.equal(calls[0].attachments[0]?.id, attId, `${trigger}: POST must carry roaming attachment ${attId}`);
    assert.equal(draft.deleted, false, `${trigger}: 503 must preserve draft.deleted === false`);
    assert.equal(draft.text, "unsent", `${trigger}: 503 must preserve draft.text`);
    assert.equal(draft.attachments.length, 1, `${trigger}: 503 must preserve draft.attachments`);
    assert.equal(
      env.getEditorText(),
      "unsent",
      `${trigger}: 503 must automatically restore frozen text back into cleared native editor`
    );
  }
});

test("N05.2: X-Mgy-Send-Status superseded/dedup_skipped preserves draft, single-source attachment isolation blocks cross-scope pollution, and /compact (X-Mgy-Preserve-Draft: 1) preserves draft", async () => {
  let nextSendHeaders = { "X-Mgy-Send-Status": "superseded" };
  const deletes = [];
  const sends = [];

  const env = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: "draft-target",
    withPowerToolsCompact: true,
    fetchImpl: async (url, init = {}) => {
      const method = String(init.method || "GET").toUpperCase();
      if (method === "DELETE" && String(url).startsWith("/gateway/drafts")) {
        deletes.push(String(url));
        const qs = new URL(HTTP_PROTO + "//local" + url).searchParams;
        const baseRev = Number(qs.get("baseRev") || 0);
        return jsonRes(200, {
          status: "ok",
          draft: {
            scopeKey: qs.get("scopeKey"),
            rev: baseRev + 1,
            deleted: true,
            deletedReason: "sent",
          },
        });
      }
      if (method === "POST" && String(url).includes("/SendUserCascadeMessage")) {
        const hdrs = new Headers(init.headers || {});
        sends.push({
          preserve: hdrs.get("x-mgy-preserve-draft") || "",
          body: JSON.parse(init.body),
        });
        return jsonRes(200, {}, nextSendHeaders);
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });

  await flushAsync();
  const targetSk = "conv:" + env.cid;
  const targetAtt = "aaaa111122223333";
  const unrelatedHomeAtt = "bbbb444455556666";
  const unrelatedOtherAtt = "cccc777788889999";

  // Populate target scope AND unrelated scopes in scopeStates
  Object.assign(env.api.getScopeState(targetSk), {
    rev: 4,
    text: "draft-target",
    attachments: [{ attachmentId: targetAtt, kind: "file", filename: "target.txt" }],
    deleted: false,
  });
  Object.assign(env.api.getScopeState("new:home"), {
    rev: 2,
    text: "unrelated home draft",
    attachments: [{ attachmentId: unrelatedHomeAtt, kind: "file", filename: "home.txt" }],
    deleted: false,
  });
  Object.assign(env.api.getScopeState("conv:99999999-8888-7777-6666-555555555555"), {
    rev: 3,
    text: "unrelated conv draft",
    attachments: [{ attachmentId: unrelatedOtherAtt, kind: "file", filename: "other.txt" }],
    deleted: false,
  });

  // 1) /compact with X-Mgy-Preserve-Draft: 1 -> 0 attachments injected, 0 DELETEs, draft untouched
  const compactOk = await env.sandbox.__directSend(env.cid, "/compact");
  assert.equal(compactOk, true);
  assert.equal(sends.length, 1);
  assert.equal(sends[0].preserve, "1");
  assert.equal(sends[0].body.attachments, undefined, "/compact must NOT carry roaming draft attachments");
  assert.equal(deletes.length, 0, "/compact must emit 0 DELETEs");

  // 2) HTTP 200 with X-Mgy-Send-Status: superseded -> NOT accepted: 0 DELETEs, draft & editor restored!
  nextSendHeaders = { "X-Mgy-Send-Status": "superseded" };
  env.pressEnter();
  env.setEditorText("");
  await env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, text: "draft-target" }),
  });
  await flushAsync();
  assert.deepEqual(
    sends[1].body.attachments,
    [{ id: targetAtt }],
    "must inject ONLY primary scope attachment, never unrelated new:home or other conv attachments"
  );
  assert.equal(deletes.length, 0, "X-Mgy-Send-Status: superseded must emit 0 DELETEs");
  assert.equal(env.api.getScopeState(targetSk).deleted, false);
  assert.equal(env.getEditorText(), "draft-target", "superseded response must restore cleared editor");

  // 3) HTTP 200 with X-Mgy-Send-Status: dedup_skipped -> NOT accepted: 0 DELETEs, draft preserved!
  nextSendHeaders = { "X-Mgy-Send-Status": "dedup_skipped" };
  env.clickSend();
  env.setEditorText("");
  await env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, text: "draft-target" }),
  });
  await flushAsync();
  assert.equal(deletes.length, 0, "X-Mgy-Send-Status: dedup_skipped must emit 0 DELETEs");
  assert.equal(env.api.getScopeState(targetSk).deleted, false);
  assert.equal(env.getEditorText(), "draft-target");

  // 4) HTTP 200 with X-Mgy-Send-Status: accepted -> clears ONLY targetSk via conditional baseRev=4 DELETE (NO force=1)
  nextSendHeaders = { "X-Mgy-Send-Status": "accepted" };
  env.pressEnter();
  env.setEditorText("");
  await env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, text: "draft-target" }),
  });
  await flushAsync();

  assert.equal(deletes.length, 1, "accepted send must emit 1 conditional DELETE for targetSk");
  const delParams = new URL(HTTP_PROTO + "//local" + deletes[0]).searchParams;
  assert.equal(delParams.get("scopeKey"), targetSk);
  assert.equal(delParams.get("reason"), "sent");
  assert.equal(delParams.get("baseRev"), "4", "conditional DELETE must carry frozen baseRev=4");
  assert.equal(delParams.get("force"), null, "reason=sent DELETE must NEVER carry force=1");
  assert.equal(env.api.getScopeState(targetSk).deleted, true);
  assert.equal(env.api.getScopeState(targetSk).rev, 5, "st.rev must advance to DELETE tombstone rev=5");
  assert.equal(env.api.getScopeState("new:home").deleted, false, "unrelated new:home draft must remain intact");
});

test("N05.3: /connect-websocket mid-stream disconnect or error preserves draft with 0 DELETEs, while matching streamId end confirms conditional DELETE", async () => {
  const deletes = [];
  const env = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: "ws-unsent-prompt",
    fetchImpl: async (url, init = {}) => {
      if (init.method === "DELETE" && String(url).startsWith("/gateway/drafts")) {
        deletes.push(String(url));
        const qs = new URL(HTTP_PROTO + "//local" + url).searchParams;
        return jsonRes(200, {
          status: "ok",
          draft: {
            scopeKey: qs.get("scopeKey"),
            rev: Number(qs.get("baseRev") || 0) + 1,
            deleted: true,
            deletedReason: "sent",
          },
        });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });

  await flushAsync();
  const sk = "conv:" + env.cid;
  const st = env.api.getScopeState(sk);
  Object.assign(st, {
    rev: 3,
    text: "ws-unsent-prompt",
    attachments: [{ attachmentId: "fedcba9876543210", kind: "image", filename: "ws.png", mimeType: "image/png" }],
    deleted: false,
  });

  // 1) Outbound WS frame followed by mid-stream disconnect (NO terminal end frame) -> 0 DELETEs, draft & editor restored!
  const ws1 = new env.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  env.pressEnter();
  env.setEditorText("");
  ws1.send(
    JSON.stringify({
      streamId: "stream-drop-1",
      type: "start",
      procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      payload: { cascadeId: env.cid, items: [{ text: "ws-unsent-prompt" }] },
    })
  );
  assert.equal(deletes.length, 0);
  assert.equal(st.deleted, false, "outbound WS frame must NOT prematurely delete draft");

  // Unrelated streamId end frame must NOT confirm stream-drop-1!
  ws1._receiveJson({ streamId: "unrelated-stream-99", type: "end" });
  assert.equal(deletes.length, 0, "unrelated streamId end frame must NOT clear draft");
  assert.equal(st.deleted, false);

  // Socket drops before stream-drop-1 receives end
  ws1._failDisconnect();
  await flushAsync();
  assert.equal(deletes.length, 0, "WS disconnect without end frame must emit 0 DELETEs");
  assert.equal(st.deleted, false);
  assert.equal(st.text, "ws-unsent-prompt");
  assert.equal(st.attachments.length, 1);
  assert.equal(env.getEditorText(), "ws-unsent-prompt", "WS disconnect must restore cleared live editor");

  // 2) Outbound WS frame followed by matching streamId terminal end frame (no error) -> conditional baseRev=3 DELETE
  const ws2 = new env.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  env.pressEnter();
  env.setEditorText("");
  ws2.send(
    JSON.stringify({
      streamId: "stream-ok-2",
      type: "start",
      procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      payload: { cascadeId: env.cid, items: [{ text: "ws-unsent-prompt" }] },
    })
  );
  ws2._receiveJson({ streamId: "stream-ok-2", type: "end", flags: 2 });
  await flushAsync();

  assert.equal(deletes.length, 1, "matching streamId terminal end must issue 1 conditional DELETE");
  const qs = new URL(HTTP_PROTO + "//local" + deletes[0]).searchParams;
  assert.equal(qs.get("scopeKey"), sk);
  assert.equal(qs.get("baseRev"), "3");
  assert.equal(qs.get("force"), null, "WS post-send DELETE must NOT carry force=1");
  assert.equal(st.deleted, true);
  assert.equal(st.rev, 4);
});

test("N06.1: post-send tombstone advances rev for immediate next PUT, mid-send typing is preserved without DELETE wipe, and stale baseRev DELETE 409 does not force-delete newer cross-tab draft", async () => {
  const ops = [];
  const sendGate = deferred();
  let serverDraft = {
    scopeKey: "conv:11111111-2222-3333-4444-555555555555",
    rev: 1,
    text: "first turn prompt",
    attachments: [],
    deleted: false,
  };

  const env = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: "first turn prompt",
    fetchImpl: async (url, init = {}) => {
      const method = String(init.method || "GET").toUpperCase();
      if (method === "POST" && String(url).endsWith("/SendUserCascadeMessage")) {
        return sendGate.promise;
      }
      if (method === "PUT" && url === "/gateway/drafts") {
        const body = JSON.parse(init.body);
        if (serverDraft.deleted && body.baseRev < serverDraft.rev) {
          ops.push(["PUT_SUPERSEDED", body.baseRev, serverDraft.rev]);
          return jsonRes(200, { status: "superseded_by_sent", draft: { ...serverDraft } });
        }
        serverDraft = {
          scopeKey: body.scopeKey,
          rev: serverDraft.rev + 1,
          text: body.text,
          attachments: body.attachments || [],
          deleted: false,
        };
        ops.push(["PUT_OK", body.baseRev, serverDraft.rev, body.text]);
        return jsonRes(200, { status: "ok", draft: { ...serverDraft } });
      }
      if (method === "DELETE" && String(url).startsWith("/gateway/drafts")) {
        const qs = new URL(HTTP_PROTO + "//local" + url).searchParams;
        const reason = qs.get("reason");
        const force = qs.get("force");
        const baseRev = Number(qs.get("baseRev") || 0);
        ops.push(["DELETE", reason, baseRev, force]);
        if (reason === "sent") {
          assert.equal(force, null, "reason=sent DELETE must never set force=1");
          if (baseRev !== serverDraft.rev) {
            return jsonRes(409, { status: "conflict", serverDraft: { ...serverDraft } });
          }
          serverDraft = {
            scopeKey: serverDraft.scopeKey,
            rev: serverDraft.rev + 1,
            text: "",
            attachments: [],
            deleted: true,
            deletedReason: "sent",
          };
          return jsonRes(200, { status: "ok", draft: { ...serverDraft } });
        }
        return jsonRes(200, { status: "ok", draft: { scopeKey: serverDraft.scopeKey, rev: serverDraft.rev + 1, deleted: true, deletedReason: "deleted" } });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });

  await flushAsync();
  const sk = "conv:" + env.cid;
  env.api.applyRemoteDraft(serverDraft);

  // Part A: Normal send at rev=1 -> DELETE(baseRev=1) returns rev=2 -> immediate next draft PUT uses baseRev=2 and succeeds on 1st try!
  env.pressEnter();
  env.setEditorText("");
  const send1 = env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, text: "first turn prompt" }),
  });
  sendGate.resolve(jsonRes(200, {}, { "X-Mgy-Send-Status": "accepted" }));
  await send1;
  await flushAsync();

  assert.equal(env.api.getScopeState(sk).rev, 2, "scope rev must advance to 2 from DELETE tombstone");
  env.setEditorText("second turn follow-up");
  env.api.onLiveComposerEdited({ text: "second turn follow-up", userInitiated: true });
  await env.api.flush();
  await flushAsync();

  assert.deepEqual(ops, [
    ["DELETE", "sent", 1, null],
    ["PUT_OK", 2, 3, "second turn follow-up"],
  ]);

  // Part B: Mid-send typing! User sends rev=3, and while SendUserCascadeMessage is in flight, types "third turn typed mid-flight"
  ops.length = 0;
  const send2Gate = deferred();
  sendGate.promise = send2Gate.promise;
  env.pressEnter();
  const send2 = env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, text: "second turn follow-up" }),
  });
  await flushAsync(2);

  // User types new follow-up BEFORE send2 resolves
  env.setEditorText("third turn typed mid-flight");
  env.api.onLiveComposerEdited({ text: "third turn typed mid-flight", userInitiated: true });

  send2Gate.resolve(jsonRes(200, {}, { "X-Mgy-Send-Status": "accepted" }));
  await send2;
  await flushAsync();
  await env.api.flush();
  await flushAsync();

  assert.equal(env.getEditorText(), "third turn typed mid-flight", "mid-flight typing must NOT be wiped when prior send finishes");
  assert.equal(env.api.getScopeState(sk).text, "third turn typed mid-flight");
  assert.equal(env.api.getScopeState(sk).deleted, false);
  assert.equal(
    ops.some((o) => o[0] === "DELETE"),
    false,
    "must NOT issue sent DELETE that wipes newer local editVersion typed mid-send"
  );
  assert.equal(serverDraft.text, "third turn typed mid-flight");

  // Part C: Cross-tab baseRev lag (Tab B advances serverDraft to rev=8 while Tab A sends from baseRev=4) -> 409, no force retry!
  ops.length = 0;
  const st = env.api.getScopeState(sk);
  assert.equal(st.rev, 4);
  serverDraft = {
    scopeKey: sk,
    rev: 8,
    text: "newer unsent draft saved on Tab B",
    attachments: [],
    deleted: false,
  };
  const send3Gate = deferred();
  sendGate.promise = send3Gate.promise;
  env.pressEnter();
  env.setEditorText("");
  const send3 = env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, text: "third turn typed mid-flight" }),
  });
  send3Gate.resolve(jsonRes(200, {}, { "X-Mgy-Send-Status": "accepted" }));
  await send3;
  await flushAsync();

  assert.deepEqual(ops, [["DELETE", "sent", 4, null]], "must send conditional DELETE once with baseRev=4 and never retry with force=1");
  assert.equal(serverDraft.rev, 8, "Tab B's rev=8 draft on server must survive untouched");
  assert.equal(serverDraft.text, "newer unsent draft saved on Tab B");
  assert.equal(st.rev, 8, "Tab A must align its known rev to serverDraft.rev=8 after 409");
});

test("P0.Joint.1: dual-chain joint scenario (Node B upload -> switch to A edit -> B delayed receipt -> A /compact -> reconnect) preserves A new draft and clears only B sent version", async () => {
  // Shared Gateway state machine enforcing SHA-256 content IDs and conditional baseRev DELETE
  const gatewayDrafts = new Map();
  let globalRev = 10;
  const sendBDef = deferred();
  const codexTurnBDef = deferred();

  const gatewayFetch = async (url, init = {}) => {
    const u = String(url || "");
    const method = String(init.method || "GET").toUpperCase();

    if (method === "POST" && u.startsWith("/api/v1/attachments")) {
      const sha = await sha256OfBody(init.body);
      const id = sha.slice(0, 16);
      const isNodeB = u.includes("node=node-b");
      const name = (init.body && init.body.name) || "upload.bin";
      return jsonRes(200, {
        id,
        name,
        size: (init.body && init.body.size) || 128,
        mime: (init.body && init.body.type) || "image/png",
        sha256: sha,
        kind: "image",
        nodeId: isNodeB ? "node-b" : "local",
        path: (isNodeB ? "/node-b-inbox/" : "/local-inbox/") + id + "-" + name,
      });
    }

    if (u.startsWith("/gateway/drafts")) {
      if (method === "GET") {
        const parsedUrl = new URL(HTTP_PROTO + "//local-gw" + u);
        const sk = parsedUrl.searchParams.get("scopeKey");
        if (sk) {
          return jsonRes(200, { globalRev, draft: gatewayDrafts.get(sk) || null });
        }
        return jsonRes(200, {
          globalRev,
          drafts: Object.fromEntries(gatewayDrafts.entries()),
        });
      }
      if (method === "PUT") {
        const body = JSON.parse(init.body);
        const cur = gatewayDrafts.get(body.scopeKey);
        if (cur && !cur.deleted && Number(body.baseRev || 0) < cur.rev && !body.force) {
          return jsonRes(409, { status: "conflict", globalRev, serverDraft: { ...cur } });
        }
        const next = {
          scopeKey: body.scopeKey,
          rev: (cur ? cur.rev : 0) + 1,
          globalRev: ++globalRev,
          text: body.text || "",
          attachments: body.attachments || [],
          deleted: Boolean(body.clear),
          deletedReason: body.reason || "",
          updatedByDeviceId: body.deviceId,
          updatedByWriterId: body.writerId,
          updatedAtMs: Date.now(),
        };
        gatewayDrafts.set(body.scopeKey, next);
        return jsonRes(200, { status: "ok", globalRev, draft: { ...next } });
      }
      if (method === "DELETE") {
        const qs = new URL(HTTP_PROTO + "//local-gw" + u).searchParams;
        const sk = qs.get("scopeKey") || "";
        const reason = qs.get("reason") || "deleted";
        const force = qs.get("force");
        const baseRev = Number(qs.get("baseRev") || 0);
        const cur = gatewayDrafts.get(sk);
        if (reason === "sent") {
          assert.equal(force, null, `joint scenario: DELETE reason=sent for ${sk} must NOT pass force=1`);
          if (cur && baseRev !== cur.rev) {
            return jsonRes(409, { status: "conflict", globalRev, serverDraft: { ...cur } });
          }
        }
        const tomb = {
          scopeKey: sk,
          rev: (cur ? cur.rev : 0) + 1,
          globalRev: ++globalRev,
          text: "",
          attachments: [],
          deleted: true,
          deletedReason: reason,
          updatedAtMs: Date.now(),
        };
        gatewayDrafts.set(sk, tomb);
        return jsonRes(200, { status: "ok", globalRev, draft: { ...tomb } });
      }
    }

    if (method === "POST" && u.includes("/SendUserCascadeMessage")) {
      const hdrs = new Headers(init.headers || {});
      if (hdrs.get("x-mgy-preserve-draft") === "1") {
        return jsonRes(200, {});
      }
      return sendBDef.promise;
    }

    // ChatGPT/Codex endpoints for dual-chain verification
    if (method === "GET" && u.startsWith("/gateway/codex/threads?")) {
      return jsonRes(200, {
        threads: [
          { id: "shared-tid", nodeId: "local", name: "Local A", cwd: "/repo" },
          { id: "shared-tid", nodeId: "node-b", name: "Remote B", cwd: "/repo" },
        ],
      });
    }
    if (method === "GET" && u.startsWith("/gateway/codex/threads/shared-tid")) {
      const isB = u.includes("node=node-b");
      return jsonRes(200, {
        thread: {
          id: "shared-tid",
          nodeId: isB ? "node-b" : "local",
          name: isB ? "Remote B" : "Local A",
          cwd: "/repo",
          turns: [],
          pendingApprovals: isB
            ? [{ approvalKey: "app-b", threadId: "shared-tid", turnId: "tb", kind: "command", command: "ls", nodeId: "node-b" }]
            : [{ approvalKey: "app-a", threadId: "shared-tid", turnId: "ta", kind: "command", command: "pwd", nodeId: "local" }],
        },
      });
    }
    if (method === "POST" && u.startsWith("/gateway/codex/threads/shared-tid/turns")) {
      assert.ok(u.includes("node=node-b"), "Codex turn start for B must target node=node-b");
      return codexTurnBDef.promise;
    }
    return jsonRes(200, {});
  };

  // --- Chain 1: Classic Desktop Workbench ---
  const cidA = "aaaaaaaa-0000-4000-8000-111111111111";
  const cidB = "bbbbbbbb-0000-4000-8000-222222222222";
  const classic = createClassicDesktopEnv({
    cid: cidB,
    useTextarea: true,
    withPowerToolsCompact: true,
    fetchImpl: gatewayFetch,
  });
  await flushAsync();

  // B uploads attachment + saves draft rev=1, then triggers send (delayed in flight)
  const fileB = new File([Buffer.alloc(512, 0x5b)], "spec.png", { type: "image/png", lastModified: 1734860000555 });
  await classic.api.handleComposerFilesCaptured([fileB]);
  classic.setEditorText("deploy B");
  classic.api.onLiveComposerEdited({ text: "deploy B", userInitiated: true });
  await classic.api.flush();
  await flushAsync();
  assert.equal(gatewayDrafts.get("conv:" + cidB)?.rev, 2);

  classic.pressEnter();
  const classicSendB = classic.sandbox.fetch(
    "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    {
      method: "POST",
      body: JSON.stringify({ cascadeId: cidB, text: "deploy B" }),
    }
  );

  // Switch to A, upload same-named different-content fileA, edit new draft, and run /compact!
  classic.sandbox.history.pushState({}, "", "/c/" + cidA);
  const fileA = new File([Buffer.alloc(512, 0x41)], "spec.png", { type: "image/png", lastModified: 1734860000555 });
  await classic.api.handleComposerFilesCaptured([fileA]);
  classic.setEditorText("work on A stays safe");
  classic.api.onLiveComposerEdited({ text: "work on A stays safe", userInitiated: true });
  await classic.api.flush();
  await flushAsync();

  const revABeforeCompact = gatewayDrafts.get("conv:" + cidA)?.rev;
  assert.ok(revABeforeCompact >= 1);

  // --- Chain 2: ChatGPT / Codex Workbench in parallel ---
  const appSrc = fs.readFileSync(chatgptAppPath, "utf8");
  const domHook = 'document.addEventListener("DOMContentLoaded"';
  const cxEls = new Map();
  const makeCxEl = (id) => {
    const ls = new Map();
    const cls = new Set();
    const el = {
      id,
      value: "",
      disabled: false,
      style: {},
      options: [],
      children: [],
      textContent: "",
      innerHTML: "",
      classList: {
        add(...ns) { ns.forEach((n) => cls.add(n)); },
        remove(...ns) { ns.forEach((n) => cls.delete(n)); },
        toggle(n, f) { const on = f === undefined ? !cls.has(n) : !!f; if (on) cls.add(n); else cls.delete(n); return on; },
        contains(n) { return cls.has(n); },
      },
      addEventListener(t, fn) { if (!ls.has(t)) ls.set(t, []); ls.get(t).push(fn); },
      dispatchEvent(ev) { (ls.get(ev.type) || []).forEach((fn) => fn(ev)); },
      appendChild(c) { el.children.push(c); return c; },
      append(...cs) { cs.forEach((c) => el.appendChild(c)); },
      insertBefore(c) { el.children.unshift(c); return c; },
      remove() {},
      focus() {},
      click() {},
      contains: () => false,
      getAttribute: () => null,
      setAttribute() {},
      querySelector: () => makeCxEl("sub"),
      querySelectorAll: () => [],
      getBoundingClientRect: () => ({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 }),
    };
    return el;
  };
  const getCxEl = (id) => {
    if (!cxEls.has(id)) cxEls.set(id, makeCxEl(id));
    return cxEls.get(id);
  };
  getCxEl("cx-model-select").value = "gpt-5.4";
  getCxEl("cx-effort-select").value = "high";
  getCxEl("cx-sandbox-select").value = "workspace-write";
  const cxStore = new Map();
  const cxSandbox = {
    console,
    Blob,
    File,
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
    localStorage: new MockStorage(cxStore),
    navigator: {},
    setTimeout: (fn, ms) => setTimeout(fn, ms).unref(),
    clearTimeout,
    fetch: gatewayFetch,
    WebSocket: class {
      constructor() { this.readyState = 1; }
      addEventListener() {}
      close() {}
    },
    document: {
      cookie: "",
      getElementById: getCxEl,
      createElement: (t) => makeCxEl(t),
      addEventListener() {},
    },
  };
  cxSandbox.window = {
    location: { href: HTTP_PROTO + "//local-gw/chatgpt", protocol: HTTP_PROTO, host: "local-gw", assign() {}, replace() {} },
    history: { replaceState(_s, _t, u) { cxSandbox.window.location.href = String(u); } },
    crypto: { getRandomValues(a) { for (let i = 0; i < a.length; i++) a[i] = i + 1; return a; } },
    matchMedia: () => ({ matches: false }),
    innerWidth: 1280,
    innerHeight: 800,
  };
  cxSandbox.globalThis = cxSandbox;
  vm.runInNewContext(
    appSrc.replace(
      domHook,
      `showToast = () => {}; window.__cx = { state, refreshThreadsList, selectThread, handleFilesSelected, handleSendComposer, scheduleDraftSave, flushPendingDraftSave, handleCodexWSEvent }; ` +
        domHook
    ),
    cxSandbox
  );
  const cx = cxSandbox.window.__cx;
  cx.state.authMe = { gateway_id: "test-gw", user: { id: "joint-user", acl_version: 1 } };
  await cx.refreshThreadsList(false);
  await cx.selectThread("shared-tid", true, "node-b");
  await cx.handleFilesSelected([new File(["b-img"], "b.png", { type: "image/png" })]);
  getCxEl("cx-composer-input").value = "codex task B";
  cx.scheduleDraftSave();
  await cx.flushPendingDraftSave();
  await flushAsync();
  const cxSendB = cx.handleSendComposer();
  await flushAsync(4);

  // Switch Codex workbench to Local A and compose new draft
  await cx.selectThread("shared-tid", true, "local");
  getCxEl("cx-composer-input").value = "codex draft A stays intact";
  cx.scheduleDraftSave();
  await cx.flushPendingDraftSave();
  await flushAsync();

  // Delayed receipts for B arrive on BOTH chains + A runs /compact + WS reconnects
  await classic.sandbox.__directSend(cidA, "/compact");
  sendBDef.resolve(jsonRes(200, {}, { "X-Mgy-Send-Status": "accepted" }));
  codexTurnBDef.resolve(jsonRes(200, { turn: { id: "turn-b-ok", status: "inProgress" } }));
  await Promise.all([classicSendB, cxSendB]);
  await flushAsync();

  // Simulate /gateway/events reconnect pull on Classic + resync_required on Codex
  await classic.api.refresh();
  cx.handleCodexWSEvent({
    type: "resync_required",
    pendingApprovals: [
      { approvalKey: "app-a", threadId: "shared-tid", turnId: "ta", kind: "command", command: "pwd", nodeId: "local" },
    ],
  });
  await flushAsync(16);

  // Verify final persisted & UI states across both chains
  const persistedClassicA = gatewayDrafts.get("conv:" + cidA);
  const persistedClassicB = gatewayDrafts.get("conv:" + cidB);
  assert.equal(persistedClassicA.deleted, false, "Classic A draft must survive B send + A /compact + reconnect");
  assert.equal(persistedClassicA.text, "work on A stays safe");
  assert.equal(persistedClassicA.rev, revABeforeCompact, "/compact must not bump or delete A's draft rev");
  assert.equal(
    persistedClassicA.attachments[0]?.attachmentId,
    (await sha256OfBody(fileA)).slice(0, 16),
    "Classic A attachment must be A's content hash, never B's"
  );
  assert.equal(persistedClassicB.deleted, true, "Classic B draft must be tombstoned after B's accepted receipt");
  assert.equal(persistedClassicB.deletedReason, "sent");

  assert.equal(getCxEl("cx-composer-input").value, "codex draft A stays intact", "Codex A draft must survive B's late send receipt & resync");
  assert.equal(gatewayDrafts.get("cx1:local:conv:cx_shared-tid")?.deleted, false);
  assert.equal(gatewayDrafts.get("cx1:node-b:conv:cx_shared-tid")?.deleted, true);
  assert.equal(cx.state.pendingApprovals.has("app-a"), true);
  assert.equal(cx.state.pendingApprovals.has("app-b"), false, "Node B approval must not leak into Local A");
});

// ============================================================================
// Third Review Batch 2.1 (N04 / N05 / N06 / W01 / G07 / G08) Formal Regressions
// ============================================================================

async function createR3B2DesktopEnv({ withAtt = false } = {}) {
  const sendUrl = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage";
  const msg = "origin A draft";
  const later = "B newer unsent edit";
  const sends = [];
  const deletes = [];
  const puts = [];
  const gate = deferred();

  const env = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: msg,
    fetchImpl: async (reqUrl, init = {}) => {
      if (init.method === "POST" && String(reqUrl).includes("SendUserCascadeMessage")) {
        const hdrs = new Headers(init.headers || {});
        sends.push({
          id: hdrs.get("x-client-message-id"),
          mgyId: hdrs.get("x-mgy-client-msg-id"),
          draftScope: hdrs.get("x-mgy-draft-scope"),
          exclusiveScope: hdrs.get("x-mgy-draft-exclusive-scope"),
          body: JSON.parse(init.body),
        });
        return gate.promise;
      }
      if (init.method === "DELETE") {
        const q = new URL("http://example" + reqUrl).searchParams;
        deletes.push(Object.fromEntries(q));
        return jsonRes(200, {
          status: "ok",
          draft: {
            scopeKey: q.get("scopeKey"),
            rev: Number(q.get("baseRev") || 0) + 1,
            deleted: true,
            deletedReason: "sent",
          },
        });
      }
      if (init.method === "PUT") {
        const b = JSON.parse(init.body);
        puts.push(b);
        return jsonRes(200, {
          status: "ok",
          draft: { ...b, rev: Number(b.baseRev || 0) + 1 },
        });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync();
  const sk = "conv:" + env.cid;
  env.api.applyRemoteDraft({
    scopeKey: sk,
    rev: 1,
    text: msg,
    deleted: false,
    updatedByWriterId: "origin-A",
    attachments: withAtt
      ? [{ attachmentId: "1111111111111111", kind: "image", filename: "A.png", mimeType: "image/png" }]
      : [],
  });
  const st = env.api.getScopeState(sk);
  const send = async () => {
    env.pressEnter();
    env.setEditorText("");
    env.sandbox.fetch(sendUrl, {
      method: "POST",
      body: JSON.stringify({ cascadeId: env.cid, items: [{ text: msg }] }),
    });
    await flushAsync();
  };
  const accept = async (status = "accepted", respBody = {}) => {
    const hdrs = status ? { "X-Mgy-Send-Status": status } : {};
    gate.resolve(jsonRes(200, respBody, hdrs));
    await flushAsync();
  };
  const edit = () => {
    env.setEditorText(later);
    env.api.onLiveComposerEdited({ text: later, userInitiated: true });
  };
  return { env, sk, st, sends, deletes, puts, gate, sendUrl, msg, later, send, accept, edit };
}

test("Review23R3_B2.1: WS terminal statusCode 503 preserves draft without issuing DELETE", async () => {
  const { env, st, deletes, sendUrl, msg } = await createR3B2DesktopEnv();
  const ws = new env.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  env.pressEnter();
  env.setEditorText("");
  ws.send(
    JSON.stringify({
      streamId: "s-503",
      type: "start",
      procedure: sendUrl,
      payload: { cascadeId: env.cid, items: [{ text: msg }] },
    })
  );
  ws._receiveJson({ streamId: "s-503", type: "end", statusCode: 503 });
  await flushAsync();
  assert.equal(deletes.length, 0);
  assert.equal(st.deleted, false);
  assert.equal(st.text, msg);
});

test("Review23R3_B2.2: cross-tab localStorage rev bump while send is in flight never inflates DELETE baseRev", async () => {
  const { env, sk, deletes, send, accept } = await createR3B2DesktopEnv();
  await send();
  const revs = JSON.parse(env.storageBacking.get("mgy_draft_revs") || "{}");
  env.storageBacking.set("mgy_draft_revs", JSON.stringify({ ...revs, [sk]: { ...revs[sk], rev: 2, globalRev: 2 } }));
  await accept("accepted");
  assert.equal(deletes.length, 1);
  assert.equal(deletes[0].baseRev, "1");
});

test("Review23R3_B2.3: gateway sent tombstone arriving after in-flight local edit never clears newer text", async () => {
  const { env, sk, st, puts, send, edit, accept, later } = await createR3B2DesktopEnv();
  await send();
  edit();
  assert.equal(st.text, later);
  env.api.applyRemoteDraft({
    scopeKey: sk,
    rev: 2,
    globalRev: 2,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    text: "",
    updatedAtMs: Date.now(),
  });
  await flushAsync();
  await accept("accepted");
  await env.api.flush();
  await flushAsync();
  assert.equal(st.deleted, false);
  assert.equal(st.text, later);
  assert.equal(puts.at(-1)?.text, later);
});

test("Review23R3_B2.4: remote update or focused GET between Enter and fetch never swaps frozen attachment", async () => {
  // 1) Blurred applyRemoteDraft between pressEnter and fetch
  const ctx1 = await createR3B2DesktopEnv({ withAtt: true });
  ctx1.env.pressEnter();
  ctx1.env.setEditorText("");
  ctx1.env.mockEditor.blur();
  ctx1.env.api.applyRemoteDraft({
    scopeKey: ctx1.sk,
    rev: 2,
    text: ctx1.later,
    updatedByWriterId: "other-B",
    attachments: [{ attachmentId: "2222222222222222", kind: "image", filename: "B.png", mimeType: "image/png" }],
  });
  ctx1.env.sandbox.fetch(ctx1.sendUrl, {
    method: "POST",
    body: JSON.stringify({ cascadeId: ctx1.env.cid, items: [{ text: ctx1.msg }] }),
  });
  await ctx1.accept("accepted");
  await flushAsync();
  assert.equal(ctx1.sends[0].body.attachments[0].id, "1111111111111111");
  assert.equal(ctx1.deletes[0]?.baseRev, "1");

  // 2) Focused real GET refresh() between pressEnter and fetch
  let nextDraft = null;
  let postedBody = null;
  const msg = "origin A draft";
  const env2 = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: msg,
    fetchImpl: async (reqUrl, init = {}) => {
      if (init.method === "POST" && String(reqUrl).includes("SendUserCascadeMessage")) {
        postedBody = JSON.parse(init.body);
        return jsonRes(503, {});
      }
      return nextDraft
        ? jsonRes(200, { globalRev: nextDraft.rev, drafts: { [nextDraft.scopeKey]: nextDraft } })
        : jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync();
  const sk2 = "conv:" + env2.cid;
  const att = (id) => ({ attachmentId: id, kind: "image", filename: id + ".png", mimeType: "image/png" });
  nextDraft = { scopeKey: sk2, rev: 1, text: msg, deleted: false, updatedByWriterId: "origin-A", attachments: [att("1111111111111111")] };
  await env2.api.refresh();
  await flushAsync();
  assert.equal(env2.api.getScopeState(sk2).attachments[0].attachmentId, "1111111111111111");
  env2.pressEnter();
  nextDraft = { ...nextDraft, rev: 2, updatedByWriterId: "origin-B", attachments: [att("2222222222222222")] };
  await env2.api.refresh();
  await flushAsync();
  await env2.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    body: JSON.stringify({ cascadeId: env2.cid, items: [{ text: msg }] }),
  });
  await flushAsync();
  assert.equal(postedBody.attachments[0].id, "1111111111111111");
});

test("Review23R3_B2.5: headerless empty 200 {} does not clear draft or issue DELETE", async () => {
  const { st, send, deletes, accept } = await createR3B2DesktopEnv();
  await send();
  await accept("");
  assert.equal(deletes.length, 0);
  assert.equal(st.deleted, false);
});

test("Review23R3_B2.6: canceling scope A upload preserves coalesced shared File upload for scope B", async () => {
  const gate = deferred();
  let uploadCalls = 0;
  let sharedSignal = null;
  const env = createClassicDesktopEnv({
    useTextarea: true,
    fetchImpl: async (reqUrl, init = {}) => {
      if (init.method === "POST" && String(reqUrl).includes("/attachments")) {
        uploadCalls++;
        sharedSignal = init.signal;
        return gate.promise;
      }
      if (init.method === "PUT") {
        const b = JSON.parse(init.body);
        return jsonRes(200, { status: "ok", draft: { ...b, rev: 1 } });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync();
  const file = new File(["x"], "one.txt", { type: "text/plain" });
  const skA = "conv:" + env.cid;
  const skB = "conv:22222222-2222-2222-2222-222222222222";
  const first = env.api.handleComposerFilesCaptured([file]);
  env.sandbox.history.pushState(null, "", "/c/" + skB.slice(5));
  const second = env.api.handleComposerFilesCaptured([file]);
  await flushAsync();
  assert.equal(uploadCalls, 1);
  assert.equal(env.api.hasPendingUploadsForScope(skA), true);
  assert.equal(env.api.hasPendingUploadsForScope(skB), true);

  env.api.cancelAllAttachmentUploads(skA);
  assert.equal(env.api.hasPendingUploadsForScope(skA), false);
  assert.equal(env.api.hasPendingUploadsForScope(skB), true);
  assert.equal(Boolean(sharedSignal && sharedSignal.aborted), false);

  gate.resolve(jsonRes(200, { id: "1111111111111111", name: "one.txt", size: 1 }));
  await first;
  await second;
  await flushAsync();
  assert.equal(env.api.getScopeState(skA).attachments.length, 0);
  assert.equal(env.api.getScopeState(skB).attachments.length, 1);
});

test("Review23R3_B2.7: sending resumed new:home draft inside conv:<cid> only deletes new:home and preserves conv:<cid>", async () => {
  const { env, sk, sends, deletes, accept, sendUrl } = await createR3B2DesktopEnv({ withAtt: true });
  const src = "new:home";
  env.api.applyRemoteDraft({
    scopeKey: src,
    rev: 7,
    text: "resumed home message",
    deleted: false,
    updatedByWriterId: "writer-C",
    attachments: [{ attachmentId: "3333333333333333", kind: "file", filename: "C.txt", mimeType: "text/plain" }],
  });
  env.api.resumeDraft(src);
  await flushAsync();
  env.pressEnter();
  env.setEditorText("");
  env.sandbox.fetch(sendUrl, {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, items: [{ text: "resumed home message" }] }),
  });
  await accept("accepted");
  await flushAsync();
  assert.equal(sends[0].exclusiveScope, "1");
  assert.equal(deletes.some((d) => d.scopeKey === sk), false);
  assert.equal(deletes.some((d) => d.scopeKey === src && d.baseRev === "7"), true);
});

test("Review23R3_B2.8: 503 before first debounced save with concurrent newer edit preserves both newer edit and recoverable failed submission across reload", async () => {
  const sendUrl = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage";
  const msg = "origin A draft";
  const later = "B newer unsent edit";
  const bodySent = [];
  const putBodies = [];
  const gate = deferred();
  let serverDraft = null;

  const fetchImpl = async (reqUrl, init = {}) => {
    if (init.method === "POST" && String(reqUrl).includes("SendUserCascadeMessage")) {
      bodySent.push(JSON.parse(init.body));
      return gate.promise;
    }
    if (init.method === "PUT") {
      const b = JSON.parse(init.body);
      putBodies.push(b);
      serverDraft = {
        scopeKey: b.scopeKey,
        rev: (serverDraft?.rev || 0) + 1,
        text: b.text,
        deleted: false,
        attachments: b.attachments || [],
      };
      return jsonRes(200, { status: "ok", draft: serverDraft });
    }
    return jsonRes(200, { globalRev: 1, drafts: serverDraft ? { [serverDraft.scopeKey]: serverDraft } : {} });
  };

  const env = createClassicDesktopEnv({ useTextarea: true, initialEditorText: "", fetchImpl });
  await flushAsync();
  env.setEditorText(msg);
  env.api.onLiveComposerEdited({ text: msg, userInitiated: true });
  env.pressEnter();
  env.setEditorText("");
  const sent = env.sandbox.fetch(sendUrl, {
    method: "POST",
    body: JSON.stringify({ cascadeId: env.cid, items: [{ text: msg }] }),
  });
  await flushAsync();
  assert.equal(bodySent.length, 1);
  assert.equal(putBodies.length, 0);

  env.setEditorText(later);
  env.api.onLiveComposerEdited({ text: later, userInitiated: true });
  gate.resolve(jsonRes(503, {}));
  await sent;
  await flushAsync();
  await env.api.flush();
  await flushAsync();

  const reloaded = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: "",
    fetchImpl,
    storageBacking: env.storageBacking,
    sessionBacking: env.sessionBacking,
  });
  await flushAsync();
  const visible = reloaded.api.getActiveDrafts();
  const recoverable = reloaded.api.getRecoverableSubmissions("conv:" + env.cid);
  assert.equal(recoverable.length, 1);
  assert.equal(recoverable[0].text, msg);
  const persisted = JSON.stringify([visible, serverDraft, [...env.storageBacking], [...env.sessionBacking]]);
  assert.ok(persisted.includes(later), "newer edit should survive");
  assert.ok(persisted.includes(msg), "unaccepted first submission should have recoverable copy");
});

test("Batch5B-DesktopDraftsTopCenterToast: upload errors and send-block warnings use body-mounted top-center fixed 3000ms two-color floating toast without pushing composer layout", async () => {
  const scheduledTimers = [];
  const origSetTimeout = globalThis.setTimeout;
  const env = createClassicDesktopEnv({
    useTextarea: true,
    initialEditorText: "draft with oversized upload",
    fetchImpl: async (url, init = {}) => {
      if (url === "/api/v1/attachments" && init.method === "POST") {
        return jsonRes(413, { error: "payload_too_large", message: "File exceeds 25 MB limit" });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync();

  const origSandboxSetTimeout = env.sandbox.setTimeout;
  env.sandbox.setTimeout = (fn, ms, ...rest) => {
    scheduledTimers.push({ fn, ms });
    return origSandboxSetTimeout(fn, ms, ...rest);
  };

  const hugeFile = new File(["oversized-payload"], "huge.bin", { type: "application/octet-stream" });
  await env.api.handleComposerFilesCaptured([hugeFile]);
  await flushAsync(4);

  const toastEl = env.elementsById.get("mgy-draft-upload-err");
  assert.ok(toastEl, "expected #mgy-draft-upload-err floating toast element");
  assert.equal(toastEl.style.display, "flex");
  assert.equal(
    toastEl.parentElement,
    env.sandbox.document.body,
    "floating toast must mount directly on document.body (never inserted inside composer mountParent)"
  );
  assert.equal(toastEl.classList.contains("is-error"), true, "upload failure must apply red .is-error class");
  assert.equal(toastEl.classList.contains("is-success"), false);
  assert.equal(
    scheduledTimers.some((t) => t.ms === 8000),
    false,
    "legacy 8000ms banner timer must be completely removed"
  );
  assert.equal(
    scheduledTimers.some((t) => t.ms === 3000),
    true,
    "floating toast must auto-dismiss after fixed 3000ms"
  );

  // Verify CSS enforces top-center position: fixed, left: 50%, translateX(-50%), and green/red two-color palette
  const cssEl = env.elementsById.get("mgy-drafts-sync-css");
  assert.ok(cssEl && cssEl.textContent.includes("position: fixed"), "toast CSS must be position: fixed");
  assert.ok(cssEl.textContent.includes("left: 50%"), "toast CSS must center horizontally at left: 50%");
  assert.ok(cssEl.textContent.includes("#15803D") || cssEl.textContent.includes("#15803d"), "must define opaque green success toast");
  assert.ok(cssEl.textContent.includes("#B91C1C") || cssEl.textContent.includes("#b91c1c"), "must define opaque red error toast");

  // Verify green success toast variant and click-to-dismiss immediate exit
  assert.equal(typeof env.api.showDraftToast, "function", "must expose showDraftToast(msg, isError) for two-color notifications");
  env.api.showDraftToast("草稿已恢复", false);
  assert.equal(toastEl.classList.contains("is-success"), true, "normal feedback must use green .is-success class");
  assert.equal(toastEl.classList.contains("is-error"), false);
  assert.equal(toastEl.getAttribute("role"), "status");

  toastEl.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
  assert.equal(toastEl.classList.contains("is-leaving"), true, "clicking floating toast must immediately trigger smooth exit");
  void origSetTimeout;
});

test("R4 F04/F05/F07: Enter immediately persists frozen snapshot, mid-flight edit+attachment swap sends original frozen copy and preserves newer B draft", async () => {
  const cid = "11111111-2222-3333-4444-555555555555";
  const sk = "conv:" + cid;
  const backing = new Map();
  let uploadCount = 0;
  let capturedSend = null;
  let serverDraft = {
    scopeKey: sk,
    rev: 1,
    text: "origin A draft",
    updatedByWriterId: "A",
    attachments: [{ attachmentId: "1111111111111111", filename: "a.png", kind: "image", mimeType: "image/png" }],
  };

  const env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    initialEditorText: "origin A draft",
    storageBacking: backing,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (u.includes("/gateway/drafts") && (!init.method || init.method === "GET")) {
        return jsonRes(200, { globalRev: serverDraft.rev, drafts: { [sk]: serverDraft } });
      }
      if (u.includes("/attachments") && init.method === "POST") {
        uploadCount++;
        return jsonRes(200, {
          id: uploadCount === 1 ? "2222222222222222" : "3333333333333333",
          attachmentId: uploadCount === 1 ? "2222222222222222" : "3333333333333333",
          filename: "b.png",
          kind: "image",
          mimeType: "image/png",
        });
      }
      if (u.includes("/gateway/drafts") && init.method === "PUT") {
        const b = JSON.parse(init.body);
        serverDraft = {
          ...serverDraft,
          rev: serverDraft.rev + 1,
          text: b.text,
          updatedByWriterId: b.writerId,
          attachments: b.attachments || [],
        };
        return jsonRes(200, { status: "updated", draft: serverDraft });
      }
      if (u.includes("/gateway/drafts") && init.method === "DELETE") {
        return jsonRes(409, { status: "conflict", serverDraft });
      }
      if (u.includes("SendUserCascadeMessage")) {
        const hdrs = new Headers(init.headers || {});
        capturedSend = {
          clientId: hdrs.get("x-client-message-id"),
          baseRev: hdrs.get("x-mgy-draft-base-rev"),
          originWriter: hdrs.get("x-mgy-draft-origin-writer"),
          body: JSON.parse(init.body),
        };
        return jsonRes(200, { messageId: "msg-1" }, { "X-Mgy-Send-Status": "accepted" });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync();
  env.api.applyRemoteDraft(serverDraft);

  env.pressEnter();
  env.setEditorText("");

  // Immediately after Enter (before fetch!), reloading from same localStorage must recover staged submission
  const reloadedBeforeFetch = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    storageBacking: backing,
    fetchImpl: async () => jsonRes(200, { globalRev: 1, drafts: {} }),
  });
  await flushAsync();
  const staged = reloadedBeforeFetch.api.getRecoverableSubmissions(sk);
  assert.equal(staged.length, 1, "Enter must immediately persist recoverable submission before async transport");
  assert.equal(staged[0].text, "origin A draft");
  assert.equal(staged[0].attachments?.[0]?.attachmentId, "1111111111111111");

  // User continues editing B and replaces attachment before host transport fires fetch
  env.setEditorText("B newer unsent edit");
  env.api.onLiveComposerEdited({ text: "B newer unsent edit", userInitiated: true });
  env.api.removeAttachmentFromScope(sk, "1111111111111111");
  env.dispatchFile("paste", new File(["next-image"], "b.png", { type: "image/png" }));
  await flushAsync();
  await env.api.flushScopeNow(sk);

  await env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    headers: { "Content-Type": "application/json", "Connect-Protocol-Version": "1" },
    body: JSON.stringify({ cascadeId: cid, items: [{ text: "origin A draft" }] }),
  });
  await flushAsync();

  assert.ok(capturedSend && capturedSend.clientId, "outgoing send must include frozen X-Client-Message-Id");
  assert.equal(capturedSend.baseRev, "1", "outgoing send must use frozen baseRev=1 rather than newer B rev");
  assert.equal(capturedSend.originWriter, "A", "outgoing send must preserve frozen originWriter=A");
  assert.deepEqual(
    Array.from(capturedSend.body.attachments || [], (a) => a.id || a.attachmentId),
    ["1111111111111111"],
    "outgoing send must attach frozen 1111111111111111 rather than newer 2222222222222222"
  );
  const stAfter = env.api.getScopeState(sk);
  assert.equal(stAfter.text, "B newer unsent edit");
  assert.deepEqual(
    Array.from(stAfter.attachments || [], (a) => a.attachmentId),
    ["2222222222222222"],
    "newer B edit and attachment 2222222222222222 must remain intact after frozen A send completes"
  );
});

test("R4 F05: Drafts Inbox UI popover renders clickable restore button that restores failed submission + attachments and survives reload", async () => {
  const cid = "11111111-2222-3333-4444-555555555555";
  const sk = "conv:" + cid;
  const backing = new Map();
  let gatewaySavedDraft = null;

  const env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    initialEditorText: "draft with attachment via UI restore",
    storageBacking: backing,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (u.includes("/gateway/drafts") && (!init.method || init.method === "GET")) {
        return jsonRes(200, {
          globalRev: gatewaySavedDraft ? gatewaySavedDraft.rev : 1,
          drafts: gatewaySavedDraft ? { [sk]: gatewaySavedDraft } : {},
        });
      }
      if (u.includes("/gateway/drafts") && init.method === "PUT") {
        const b = JSON.parse(init.body);
        gatewaySavedDraft = {
          scopeKey: sk,
          rev: Number(b.baseRev) + 1,
          text: b.text,
          textHash: "restored-hash",
          updatedByWriterId: b.writerId,
          updatedByDeviceId: b.deviceId,
          attachments: b.attachments || [],
        };
        return jsonRes(200, { status: "updated", draft: gatewaySavedDraft });
      }
      if (u.includes("SendUserCascadeMessage")) {
        return jsonRes(503, { error: "unknown" }, { "X-Mgy-Send-Status": "unknown" });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync();

  env.api.applyRemoteDraft({
    scopeKey: sk,
    rev: 1,
    text: "draft with attachment via UI restore",
    textHash: "h1",
    updatedByWriterId: "A",
    attachments: [{ attachmentId: "1111111111111111", filename: "ui-restore.png", kind: "image", mimeType: "image/png" }],
  });
  env.pressEnter();
  env.setEditorText("");
  await env.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cascadeId: cid, items: [{ text: "draft with attachment via UI restore" }] }),
  });
  await flushAsync();

  const [failed] = env.api.getRecoverableSubmissions(sk);
  assert.ok(failed && failed.clientMsgId, "503 send must be recorded as recoverable");
  env.setEditorText("");
  const stCleared = env.api.getScopeState(sk);
  stCleared.text = "";
  stCleared.attachments = [];
  if (typeof env.api.renderAllUI === "function") env.api.renderAllUI();

  const inboxBtn = env.elementsById.get("mgy-drafts-inbox-btn");
  assert.ok(inboxBtn && inboxBtn.style.display !== "none", "Drafts Inbox button must be visible when recoverable submission exists");
  inboxBtn.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
  await flushAsync();

  const popover = env.elementsById.get("mgy-drafts-popover");
  assert.ok(popover && popover.style.display === "flex", "clicking #mgy-drafts-inbox-btn must open #mgy-drafts-popover");

  const restoreBtn = env.elementsById.get("mgy-dr-restore-" + failed.clientMsgId);
  assert.ok(
    restoreBtn && popover.contains(restoreBtn),
    "Drafts Inbox popover must render clickable restore button for failed submission"
  );
  restoreBtn.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
  await flushAsync();

  const stRestored = env.api.getScopeState(sk);
  assert.equal(gatewaySavedDraft.rev, 2);
  assert.equal(stRestored.text, "draft with attachment via UI restore");
  assert.equal(Array.isArray(stRestored.attachments), true);
  assert.equal(stRestored.attachments[0]?.attachmentId, "1111111111111111");
  assert.equal(env.api.getRecoverableSubmissions(sk).length, 0, "recoverable copy removed only after restore & gateway save confirm");

  const reloaded = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    storageBacking: backing,
    fetchImpl: async (url) => {
      if (String(url).includes("/gateway/drafts")) {
        return jsonRes(200, { globalRev: gatewaySavedDraft ? gatewaySavedDraft.rev : 1, drafts: gatewaySavedDraft ? { [sk]: gatewaySavedDraft } : {} });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync();
  const stAfterReload = reloaded.api.getScopeState(sk);
  assert.equal(stAfterReload.text, "draft with attachment via UI restore");
  assert.equal(stAfterReload.attachments?.[0]?.attachmentId, "1111111111111111", "reloaded page must see restored attachment");
});

test("R4 F04/F05/F06/F07: cross-node isolation, force delete baseRev & 409 preservation, first quick send headers, replay protection, shared upload refcount, and WS negative terminals", async () => {
  const cid = "11111111-2222-3333-4444-555555555555";
  const sk = "conv:" + cid;
  let sentOnB = null;
  const envNodeB = createClassicDesktopEnv({
    cid,
    search: "?mgy_node=B",
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (u.includes("/gateway/drafts") && (!init.method || init.method === "GET")) {
        return jsonRes(200, {
          globalRev: 1,
          drafts: {
            [sk]: {
              scopeKey: sk,
              nodeId: "A",
              rev: 1,
              text: "draft from node A",
              updatedByWriterId: "writer-A",
              attachments: [{ attachmentId: "aaaaaaaaaaaaaaaa", nodeId: "A", filename: "a.png", kind: "image", mimeType: "image/png" }],
            },
          },
        });
      }
      if (u.includes("SendUserCascadeMessage")) {
        const hdrs = new Headers(init.headers || {});
        sentOnB = {
          clientId: hdrs.get("x-client-message-id"),
          originWriter: hdrs.get("x-mgy-draft-origin-writer"),
          body: JSON.parse(init.body),
        };
        return jsonRes(200, { messageId: "b-ok" }, { "X-Mgy-Send-Status": "accepted" });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync();
  assert.equal(envNodeB.api.getScopeState(sk).text, "", "node B must not load node A draft");

  envNodeB.setEditorText("quick first message on B");
  envNodeB.api.onLiveComposerEdited({ text: "quick first message on B", userInitiated: true });
  envNodeB.pressEnter();
  await envNodeB.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?mgy_node=B", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cascadeId: cid, items: [{ text: "quick first message on B" }] }),
  });
  await flushAsync();
  assert.ok(sentOnB && sentOnB.clientId, "first quick send must stamp X-Client-Message-Id");
  assert.ok(sentOnB.originWriter, "first quick send must stamp X-Mgy-Draft-Origin-Writer");
  assert.equal((sentOnB.body.attachments || []).length, 0, "node B send must NOT inject node A attachment");

  let lastDeleteUrl = "";
  const envF06 = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (u.includes("/gateway/drafts") && init.method === "DELETE") {
        lastDeleteUrl = u;
        return jsonRes(409, {
          status: "conflict",
          serverDraft: { scopeKey: sk, rev: 3, text: "B newer unseen v3", updatedByWriterId: "B" },
        });
      }
      return jsonRes(200, { globalRev: 2, drafts: { [sk]: { scopeKey: sk, rev: 2, text: "seen v2", updatedByWriterId: "B" } } });
    },
  });
  await flushAsync();
  await envF06.api.deleteRemoteDraft(sk);
  assert.equal(lastDeleteUrl.includes("baseRev=2"), true, "deleteRemoteDraft must carry seen baseRev=2");
  assert.equal(envF06.api.getScopeState(sk).deleted, false, "409 on deleteRemoteDraft must not wipe unseen v3");
  assert.equal(envF06.api.getScopeState(sk).text, "B newer unseen v3");

  const uploadGate = deferred();
  let uploadAborted = false;
  const envReplay = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (u.includes("/attachments") && init.method === "POST") {
        if (init.signal) {
          init.signal.addEventListener("abort", () => {
            uploadAborted = true;
          });
        }
        await uploadGate.promise;
        return jsonRes(200, { id: "4444444444444444", attachmentId: "4444444444444444", filename: "shared.png", kind: "image", mimeType: "image/png" });
      }
      if (u.includes("SendUserCascadeMessage")) {
        return jsonRes(200, { messageId: "old-1" }, { "X-Mgy-Send-Status": "replayed_accepted" });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync();

  const imgBytes = new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10]);
  const upA = envReplay.api.uploadBytesAsAttachment(imgBytes, "shared.png", "image/png", { scopeKey: "new:project:alpha" });
  const upB = envReplay.api.uploadBytesAsAttachment(imgBytes, "shared.png", "image/png", { scopeKey: "new:project:beta" });
  await flushAsync(4);
  assert.equal(envReplay.api.hasPendingUploadsForScope("new:project:alpha"), true);
  assert.equal(envReplay.api.hasPendingUploadsForScope("new:project:beta"), true);
  envReplay.api.cancelAllAttachmentUploads("new:project:alpha");
  assert.equal(uploadAborted, false, "canceling alpha must NOT abort shared underlying upload while beta still awaits");
  uploadGate.resolve();
  const [descA, descB] = await Promise.all([upA, upB]);
  await flushAsync();
  assert.equal(descA, null);
  assert.equal(descB?.attachmentId, "4444444444444444");

  envReplay.setEditorText("new draft typed after old message");
  envReplay.api.onLiveComposerEdited({ text: "new draft typed after old message", userInitiated: true });
  await flushAsync();
  await envReplay.sandbox.fetch("/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Client-Message-Id": "old-message-1" },
    body: JSON.stringify({ cascadeId: cid, items: [{ text: "old message" }] }),
  });
  await flushAsync();
  assert.equal(envReplay.api.getScopeState(sk).text, "new draft typed after old message", "replayed_accepted must preserve new draft");

  const ws = new envReplay.sandbox.WebSocket("ws://127.0.0.1:58900/exa.language_server_pb.LanguageServerService/Connect");
  ws.send(JSON.stringify({ streamId: "s-neg", method: "SendUserCascadeMessage", cascadeId: cid }));
  ws._receiveJson({ streamId: "s-neg", type: "end", httpStatus: 503 });
  ws._receiveJson({ streamId: "s-neg", type: "end", note: "x".repeat(70000), ok: false });
  await flushAsync();
  assert.equal(envReplay.api.getScopeState(sk).text, "new draft typed after old message");
});



const classicSendURL = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage";

function editClassicDraft(env, text) {
  env.setEditorText(text);
  env.api.onLiveComposerEdited({ text, userInitiated: true });
}

function sendClassicDraft(env, text) {
  env.setEditorText("");
  return env.sandbox.fetch(classicSendURL, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cascadeId: env.cid, items: [{ text }] }),
  });
}

async function restoreClassicDraft(env, id) {
  const click = (el) => {
    assert.ok(el);
    el.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
  };
  env.api.renderAllUI();
  click(env.elementsById.get("mgy-drafts-inbox-btn"));
  await flushAsync();
  click(env.elementsById.get("mgy-dr-restore-" + id));
  await flushAsync();
}

test("F05 a canceled Enter never claims the next request or rewrites its text", async () => {
  const sends = [];
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true,
    fetchImpl: async (url, init = {}) => {
      if (init.method === "POST") {
        sends.push({ id: new Headers(init.headers).get("x-client-message-id"), body: JSON.parse(init.body) });
        return jsonRes(200, { messageId: "delivered" });
      }
      return jsonRes(200, { drafts: {} });
    },
  });
  await flushAsync();
  const scope = "conv:" + env.cid;
  editClassicDraft(env, "never transmitted");
  env.pressEnter();
  const [first] = env.api.getRecoverableSubmissions(scope);
  editClassicDraft(env, "actual request");
  env.pressEnter();
  await sendClassicDraft(env, "actual request");
  await flushAsync();
  assert.equal(sends.length, 1);
  assert.equal(sends[0].body.items[0].text, "actual request");
  assert.ok(sends[0].id && sends[0].id !== first.clientMsgId);
  const remaining = env.api.getRecoverableSubmissions(scope);
  assert.equal(remaining.length, 1);
  assert.equal(remaining[0].clientMsgId, first.clientMsgId);
  assert.equal(remaining[0].text, "never transmitted");
});

test("F04 late replies and slow uploads belong to their source gateway and node", async () => {
  for (const destination of ["?gw=one&mgy_node=A", "?gw=one&mgy_node=B", "?gw=two&mgy_node=A"]) {
    const upload = deferred(), send = deferred();
    const deletes = [], sends = [], puts = [];
    const env = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true, search: "?gw=one&mgy_node=A",
      fetchImpl: async (url, init = {}) => {
        if (init.method === "DELETE") deletes.push(new URLSearchParams(String(url).split("?")[1]));
        if (init.method === "POST" && String(url).includes("/attachments")) return upload.promise;
        if (init.method === "POST") {
          sends.push(JSON.parse(init.body));
          return send.promise;
        }
        if (init.method === "PUT") {
          const body = JSON.parse(init.body);
          puts.push(body);
          return jsonRes(200, { status: "ok", draft: { ...body, rev: body.baseRev + 1 } });
        }
        return jsonRes(200, { drafts: {} });
      },
    });
    await flushAsync();
    const scope = "conv:" + env.cid;
    env.dispatchFile("paste", new File(["a"], "A-only.txt", { type: "text/plain" }));
    await flushAsync();
    env.sandbox.history.pushState({}, "", env.sandbox.location.pathname + destination);
    upload.resolve(jsonRes(200, { id: "1111111111111111", name: "A-only.txt", size: 1 }));
    await flushAsync();
    const expected = destination === "?gw=one&mgy_node=A" ? 1 : 0;
    assert.equal(env.api.getScopeState(scope).attachments.length, expected);
    editClassicDraft(env, "submit");
    env.pressEnter();
    const pending = sendClassicDraft(env, "submit");
    await flushAsync();
    assert.equal(sends.length, 1);
    assert.equal(sends[0].attachments?.length || 0, expected);
    if (!expected) assert.ok(puts.every(b => !b.attachments?.length));
    env.sandbox.history.pushState({}, "", env.sandbox.location.pathname + "?gw=three&mgy_node=C");
    editClassicDraft(env, "keep C");
    send.resolve(jsonRes(200, { messageId: "ack" }));
    await pending;
    await flushAsync();
    assert.equal(deletes.length, 0);
    assert.equal(env.api.getScopeState(scope).text, "keep C");
  }
});

test("F05 on reload an unresolved submission checks its receipt and remains restorable", async () => {
  const initial = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true,
    fetchImpl: async (url, init = {}) => init.method === "POST" ? new Promise(() => {}) : jsonRes(200, { drafts: {} }),
  });
  await flushAsync();
  const scope = "conv:" + initial.cid;
  editClassicDraft(initial, "interrupted");
  initial.pressEnter();
  void sendClassicDraft(initial, "interrupted");
  await flushAsync();
  const [interrupted] = initial.api.getRecoverableSubmissions(scope);
  for (const delivered of [false, true]) {
    const checks = [];
    const reload = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true,
      storageBacking: new Map(initial.storageBacking), sessionBacking: new Map(initial.sessionBacking),
      fetchImpl: async (url) => {
        if (String(url).includes("/gateway/delivery-receipt")) {
          checks.push(new URLSearchParams(String(url).split("?")[1]));
          return jsonRes(200, { known: true, state: delivered ? "delivered" : "unknown" });
        }
        return jsonRes(200, { drafts: {} });
      },
    });
    await flushAsync();
    assert.equal(checks.length, 1);
    assert.equal(checks[0].get("clientMsgId"), interrupted.clientMsgId);
    assert.equal(checks[0].get("cascadeId"), initial.cid);
    assert.equal(reload.api.getRecoverableSubmissions(scope).length, delivered ? 0 : 1);
    if (!delivered) {
      await restoreClassicDraft(reload, interrupted.clientMsgId);
      assert.equal(reload.api.getScopeState(scope).text, "interrupted");
    }
  }
});

test("F05 restore preserves displaced edits and requires a newer, exact saved copy", async () => {
  for (const result of ["conflict", "stale_ignored", "superseded_by_delete", "wrong-content", "wrong-files", "ok"]) {
    let restoring = false;
    const deletes = [];
    const env = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true,
      fetchImpl: async (url, init = {}) => {
        if (init.method === "DELETE") deletes.push(url);
        if (init.method === "POST") return jsonRes(200, { messageId: "invalid", ok: false, code: 13 });
        if (init.method === "PUT" && restoring) {
          const body = JSON.parse(init.body);
          const draft = { ...body, rev: body.baseRev + 1 };
          if (result === "conflict") return jsonRes(409, { status: result, serverDraft: { ...draft, text: "conflict" } });
          if (result === "wrong-content") return jsonRes(200, { status: "ok", draft: { ...draft, text: "different" } });
          if (result === "wrong-files") return jsonRes(200, { status: "ok", draft: { ...draft, attachments: [{ attachmentId: "1111111111111111" }] } });
          return jsonRes(200, { status: result, draft });
        }
        return jsonRes(200, { drafts: {} });
      },
    });
    await flushAsync();
    const scope = "conv:" + env.cid;
    editClassicDraft(env, "first");
    env.pressEnter();
    await sendClassicDraft(env, "first");
    await flushAsync();
    assert.equal(deletes.length, 0);
    const [first] = env.api.getRecoverableSubmissions(scope);
    editClassicDraft(env, "displaced");
    restoring = true;
    await restoreClassicDraft(env, first.clientMsgId);
    const copies = env.api.getRecoverableSubmissions(scope);
    assert.ok(copies.some(r => r.text === "displaced" && r.clientMsgId !== first.clientMsgId), result);
    assert.equal(copies.some(r => r.clientMsgId === first.clientMsgId), result !== "ok", result);
  }
});

test("F07 native protobuf carries the recoverable submission ID", async () => {
  const headers = [];
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true,
    fetchImpl: async (url, init = {}) => {
      if (init.method === "POST") {
        headers.push(new Headers(init.headers));
        return jsonRes(503, {});
      }
      return jsonRes(200, { drafts: {} });
    },
  });
  await flushAsync();
  editClassicDraft(env, "hello");
  env.pressEnter();
  env.setEditorText("");
  await env.sandbox.fetch(classicSendURL, {
    method: "POST",
    headers: { "Content-Type": "application/proto", "Connect-Protocol-Version": "1" },
    body: new TextEncoder().encode("\x0a\x24" + env.cid + "\x12\x07\x0a\x05hello"),
  });
  const [failed] = env.api.getRecoverableSubmissions("conv:" + env.cid);
  assert.equal(headers.length, 1);
  assert.ok(failed.clientMsgId);
  assert.equal(headers[0].get("x-client-message-id"), failed.clientMsgId);
});

test("F04 reading an asynchronous request body cannot move a send to another node", async () => {
  const requests = [];
  const env = createClassicDesktopEnv({
    search: "?mgy_node=A", useTextarea: true, fakeTimers: true,
    fetchImpl: async (url, init = {}) => {
      if (init.method === "POST") requests.push(url);
      return jsonRes(200, { drafts: {} });
    },
  });
  await flushAsync();
  editClassicDraft(env, "only for A");
  env.pressEnter();
  const body = deferred();
  const pending = env.sandbox.fetch(classicSendURL, { method: "POST", body: { arrayBuffer: () => body.promise } });
  env.sandbox.history.pushState({}, "", env.sandbox.location.pathname + "?mgy_node=B");
  editClassicDraft(env, "keep B");
  body.resolve(new TextEncoder().encode(JSON.stringify({ cascadeId: env.cid, items: [{ text: "only for A" }] })).buffer);
  await assert.rejects(pending, { name: "AbortError" });
  assert.equal(requests.length, 0);
  assert.equal(env.api.getScopeState("conv:" + env.cid).text, "keep B");
});

test("F07 a native synchronous exception cannot issue a second POST", async () => {
  let calls = 0;
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true,
    fetchImpl: (url, init = {}) => {
      if (init.method === "POST") {
        calls++;
        throw new Error("send interrupted");
      }
      return Promise.resolve(jsonRes(200, { drafts: {} }));
    },
  });
  await flushAsync();
  editClassicDraft(env, "preserve");
  env.pressEnter();
  await assert.rejects(sendClassicDraft(env, "preserve"), /send interrupted/);
  assert.equal(calls, 1);
  assert.equal(env.api.getRecoverableSubmissions("conv:" + env.cid)[0].text, "preserve");
});

const WS_PROTO = "w" + "s:";
const WSS_PROTO = "ws" + "s:";
const HTTPS_PROTO = "ht" + "tps:";
const shaPrefix = (s) => createHash("sha256").update(String(s || ""), "utf8").digest("hex").slice(0, 32);

test("R25.1: >64KB /connect-websocket JSON start frame with 200KB inlineData, double-Enter dedup, E2EEWebSocket 3rd-arg wsInstance, WS proof headers, and Blob terminal end frame clear draft and staged items", async () => {
  const cid = "be905e83-1111-4222-8333-444444444444";
  const scope = "conv:" + cid;
  const promptText = "请分析这张 200KB 截图中的报错原因并给出修复补丁";
  const imgBytes = Buffer.alloc(160 * 1024, 0xab);
  const imgSha = createHash("sha256").update(imgBytes).digest("hex");
  const attId = imgSha.slice(0, 16);
  const bigInlineB64 = imgBytes.toString("base64"); // ~218 KB (> 64 KB MAX_WS_SCAN_BYTES)
  const sentDeletes = [];

  let env;
  env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 1,
          drafts: {
            [scope]: {
              scopeKey: scope,
              rev: 1,
              globalRev: 1,
              text: promptText,
              textHash: shaPrefix(promptText),
              updatedByDeviceId: env.api.deviceId,
              updatedByWriterId: env.api.writerId,
              attachments: [{ attachmentId: attId, sha256: imgSha, filename: "shot.png", kind: "image", mimeType: "image/png" }],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
        sentDeletes.push(qs);
        return jsonRes(200, {
          status: "ok",
          draft: { scopeKey: scope, rev: 2, globalRev: 2, deleted: true, deletedReason: "sent" },
        });
      }
      return jsonRes(200, { status: "ok" });
    },
  });
  await flushAsync();

  env.setEditorText(promptText);
  // Double-Enter on same text before WS frame goes out
  env.pressEnter();
  env.pressEnter();
  env.setEditorText("");

  const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");
  // Place 218KB media[].inlineData BEFORE items[].text so items[].text is well past 64KB!
  const streamId = "stream-r25-big-frame";
  const rawStartFrame = JSON.stringify({
    streamId,
    type: "start",
    method: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    headers: { "x-existing": "1" },
    payload: {
      cascadeId: cid,
      media: [{ mimeType: "image/png", inlineData: bigInlineB64 }],
      items: [{ text: promptText }],
    },
  });
  assert.ok(rawStartFrame.length > 200 * 1024, "start frame must exceed 200KB");
  ws.send(rawStartFrame);

  // Outgoing WS start frame must carry injected X-Mgy-Draft-Base-Rev and X-Mgy-Draft-Origin-Writer headers
  const forwarded = JSON.parse(ws.sentFrames[0]);
  const fwdHeaders = new Headers(forwarded.headers || {});
  assert.equal(fwdHeaders.get("x-mgy-draft-base-rev"), "1", "WS start frame must inject X-Mgy-Draft-Base-Rev");
  assert.equal(fwdHeaders.get("x-mgy-draft-origin-writer"), env.api.writerId, "WS start frame must inject X-Mgy-Draft-Origin-Writer");

  // Deliver terminal end frame as a browser Blob (default WebSocket.binaryType = 'blob')
  const endBlob = new Blob([JSON.stringify({ streamId, type: "end" })], { type: "application/json" });
  ws._emit("message", { type: "message", data: endBlob });
  await flushAsync(20);

  assert.equal(sentDeletes.length, 1, "must issue DELETE ?reason=sent after Blob end frame");
  assert.equal(sentDeletes[0].get("reason"), "sent");
  assert.equal(sentDeletes[0].get("baseRev"), "1");
  assert.equal(env.api.getScopeState(scope).deleted, true, "draft must be marked deleted after WS end");
  assert.equal(env.api.getRecoverableSubmissions(scope).length, 0, "all duplicate-Enter staged/in_flight items must clear on accept");
});

test("R25.2: 800ms debounce tail edit, aborted in-flight loopback PUT rev+1, and cross-reload <800ms tweak all clear own draft cleanly while concurrent writer B rev+1 stays protected by 409", async () => {
  // Case A: 800ms debounce tail edit (<800ms before Enter, server still has base text at rev=1)
  {
    const cid = "aaaa1111-2222-4333-8444-555555555555";
    const scope = "conv:" + cid;
    let serverDraft = {
      scopeKey: scope,
      rev: 1,
      globalRev: 1,
      nodeId: "",
      text: "synced prefix",
      textHash: "",
      updatedByDeviceId: "desk-1",
      updatedByWriterId: "",
      attachments: [],
      deleted: false,
    };
    const deleteCalls = [];
    let env;
    env = createClassicDesktopEnv({
      cid,
      useTextarea: true,
      fakeTimers: true,
      fetchImpl: async (url, init = {}) => {
        await Promise.resolve();
        const u = String(url);
        if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
          serverDraft.updatedByWriterId = env.api.writerId;
          serverDraft.textHash = shaPrefix(serverDraft.text);
          return jsonRes(200, { globalRev: 1, drafts: { [scope]: { ...serverDraft } } });
        }
        if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
          const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
          deleteCalls.push(qs);
          if (
            Number(qs.get("baseRev")) === serverDraft.rev &&
            qs.get("originWriterId") === serverDraft.updatedByWriterId &&
            qs.get("sentTextHash") === serverDraft.textHash
          ) {
            serverDraft = { ...serverDraft, rev: 2, deleted: true, deletedReason: "sent" };
            return jsonRes(200, { status: "ok", draft: serverDraft });
          }
          return jsonRes(409, { status: "conflict", serverDraft });
        }
        return jsonRes(200, {});
      },
    });
    await flushAsync();
    const fullText = "synced prefix + unsynced tail";
    env.setEditorText(fullText);
    env.api.onLiveComposerEdited({ text: fullText, userInitiated: true });
    env.pressEnter();
    env.setEditorText("");
    const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");
    ws.send(JSON.stringify({
      streamId: "s-debounce",
      type: "start",
      method: "SendUserCascadeMessage",
      payload: { cascadeId: cid, items: [{ text: fullText }] },
    }));
    ws._receiveJson({ streamId: "s-debounce", type: "end" });
    await flushAsync(16);
    assert.equal(deleteCalls.length, 1);
    assert.equal(serverDraft.deleted, true, "debounce tail edit must clear server rev=1 without 409");
  }

  // Case B: Cross-reload draft from previous writer ("writer-prev", rev=3) tweaked <800ms before Enter
  {
    const cid = "bbbb1111-2222-4333-8444-555555555555";
    const scope = "conv:" + cid;
    let serverDraft = {
      scopeKey: scope,
      rev: 3,
      globalRev: 3,
      nodeId: "",
      text: "draft from before reload",
      textHash: "",
      updatedByDeviceId: "desk-prev",
      updatedByWriterId: "writer-prev-session",
      attachments: [],
      deleted: false,
    };
    let env;
    env = createClassicDesktopEnv({
      cid,
      useTextarea: true,
      fakeTimers: true,
      fetchImpl: async (url, init = {}) => {
        await Promise.resolve();
        const u = String(url);
        if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
          serverDraft.textHash = shaPrefix(serverDraft.text);
          return jsonRes(200, { globalRev: 3, drafts: { [scope]: { ...serverDraft } } });
        }
        if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
          const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
          if (
            Number(qs.get("baseRev")) === serverDraft.rev &&
            qs.get("originWriterId") === serverDraft.updatedByWriterId &&
            qs.get("sentTextHash") === serverDraft.textHash
          ) {
            serverDraft = { ...serverDraft, rev: 4, deleted: true, deletedReason: "sent" };
            return jsonRes(200, { status: "ok", draft: serverDraft });
          }
          return jsonRes(409, { status: "conflict", serverDraft });
        }
        return jsonRes(200, {});
      },
    });
    await flushAsync();
    const tweaked = "draft from before reload!";
    env.setEditorText(tweaked);
    env.api.onLiveComposerEdited({ text: tweaked, userInitiated: true });
    env.pressEnter();
    env.setEditorText("");
    const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");
    ws.send(JSON.stringify({
      streamId: "s-prev-writer",
      type: "start",
      method: "SendUserCascadeMessage",
      payload: { cascadeId: cid, items: [{ text: tweaked }] },
    }));
    ws._receiveJson({ streamId: "s-prev-writer", type: "end" });
    await flushAsync(16);
    assert.equal(serverDraft.deleted, true, "cross-reload <800ms tweak must preserve previous originWriterId and clear rev=3");
  }

  // Case C: Aborted in-flight loopback PUT already committed rev=2 on server (same WRITER_ID, clientSeq <= preSubmitMaxClientSeq) vs Writer-B rev=2
  for (const sameTabWriter of [true, false]) {
    const cid = sameTabWriter ? "cccc1111-2222-4333-8444-555555555555" : "dddd1111-2222-4333-8444-555555555555";
    const scope = "conv:" + cid;
    let serverDraft = null;
    const putHold = deferred();
    const deleteRevs = [];
    let env;
    env = createClassicDesktopEnv({
      cid,
      useTextarea: true,
      fakeTimers: true,
      fetchImpl: async (url, init = {}) => {
        await Promise.resolve();
        const u = String(url);
        if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
          serverDraft = {
            scopeKey: scope,
            rev: 1,
            globalRev: 1,
            nodeId: "",
            text: "v1",
            textHash: shaPrefix("v1"),
            updatedByDeviceId: env.api.deviceId,
            updatedByWriterId: env.api.writerId,
            clientSeq: 1,
            attachments: [],
            deleted: false,
          };
          return jsonRes(200, { globalRev: 1, drafts: { [scope]: { ...serverDraft } } });
        }
        if (init.method === "PUT" && u === "/gateway/drafts") {
          const body = JSON.parse(init.body);
          serverDraft = {
            scopeKey: scope,
            rev: 2,
            globalRev: 2,
            nodeId: "",
            text: sameTabWriter ? body.text : "concurrent device B edit",
            textHash: shaPrefix(sameTabWriter ? body.text : "concurrent device B edit"),
            updatedByDeviceId: sameTabWriter ? env.api.deviceId : "phone-B",
            updatedByWriterId: sameTabWriter ? env.api.writerId : "writer-phone-B",
            clientSeq: sameTabWriter ? body.clientSeq : 99,
            attachments: [],
            deleted: false,
          };
          return putHold.promise;
        }
        if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
          const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
          deleteRevs.push(Number(qs.get("baseRev")));
          if (
            Number(qs.get("baseRev")) === serverDraft.rev &&
            qs.get("originWriterId") === serverDraft.updatedByWriterId &&
            qs.get("sentTextHash") === serverDraft.textHash
          ) {
            serverDraft = { ...serverDraft, rev: serverDraft.rev + 1, deleted: true, deletedReason: "sent" };
            return jsonRes(200, { status: "ok", draft: serverDraft });
          }
          return jsonRes(409, { status: "conflict", serverDraft: { ...serverDraft } });
        }
        return jsonRes(200, {});
      },
    });
    await flushAsync();
    env.setEditorText("v2 in-flight");
    env.api.onLiveComposerEdited({ text: "v2 in-flight", userInitiated: true });
    void env.api.flushScopeNow(scope);
    await flushAsync(4);
    env.pressEnter();
    putHold.reject(Object.assign(new Error("Aborted"), { name: "AbortError" }));
    env.setEditorText("");
    const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");
    ws.send(JSON.stringify({
      streamId: "s-inflight",
      type: "start",
      method: "SendUserCascadeMessage",
      payload: { cascadeId: cid, items: [{ text: "v2 in-flight" }] },
    }));
    ws._receiveJson({ streamId: "s-inflight", type: "end" });
    await flushAsync(24);
    if (sameTabWriter) {
      assert.deepEqual(deleteRevs, [1, 2], "same-tab pre-submit PUT at rev=2 must trigger 1 controlled retry at rev=2");
      assert.equal(serverDraft.deleted, true, "same-tab rev=2 must be tombstoned cleanly");
    } else {
      assert.deepEqual(deleteRevs, [1], "other-writer rev=2 MUST NOT be retried (F04/F06)");
      assert.equal(serverDraft.deleted, false, "other-writer rev=2 MUST survive intact");
      assert.equal(serverDraft.text, "concurrent device B edit");
    }
  }
});

test("R25.3: SPA route switch conv:2ee00a84 -> conv:5745b6a8 with shared Lexical residual DOM, localStorage non-empty writeback, and image-only paste causes zero cross-conversation text leakage + Inbox card makes Open Chat primary", async () => {
  const cidA = "2ee00a84-1111-4222-8333-444444444444";
  const cidB = "5745b6a8-1111-4222-8333-444444444444";
  const textA = "这一句 60 字节的旧对话文本绝不能在路由切换贴图时串写到新对话";
  const putsByScope = [];

  const env = createClassicDesktopEnv({
    cid: cidA,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (u === "/api/v1/attachments" && init.method === "POST") {
        const sha = await sha256OfBody(init.body);
        return jsonRes(200, {
          id: sha.slice(0, 16),
          name: "pasted.png",
          size: init.body.size || 12,
          mime: "image/png",
          sha256: sha,
          kind: "image",
        });
      }
      if (u === "/gateway/drafts" && init.method === "PUT") {
        const body = JSON.parse(init.body);
        putsByScope.push(body);
        return jsonRes(200, { status: "ok", draft: { ...body, rev: (body.baseRev || 0) + 1 } });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync();

  // 1) User types in conv:2ee00a84 right before switching routes (<2s ago!)
  env.setEditorText(textA);
  env.dispatchDocEvent("keydown", { key: "a" });
  env.dispatchDocEvent("input", {});
  await flushAsync(4);
  assert.equal(env.api.getScopeState("conv:" + cidA).text, textA);

  // 2) SPA switches to /c/5745b6a8 while shared Lexical DOM still holds residual textA!
  env.sandbox.history.pushState({}, "", "/c/" + cidB);
  // Simulate Antigravity host echoing residual Lexical state into localStorage under new key cidB before/during route change
  const residualMap = {
    [cidA]: { editorStateJson: env.api.buildLexicalEditorStateFromText(textA), media: [] },
    [cidB]: { editorStateJson: env.api.buildLexicalEditorStateFromText(textA), media: [] },
  };
  env.sandbox.localStorage.setItem("conversation-input-drafts", JSON.stringify(residualMap));
  env.api.onLiveComposerEdited();

  // 3) User immediately pastes a screenshot (pure image, NO text/plain in clipboardData)
  const pngFile = new File(["png-binary-data"], "pasted.png", { type: "image/png" });
  env.dispatchDocEvent("paste", {
    clipboardData: {
      files: [pngFile],
      types: ["Files"],
      getData: () => "",
    },
  });
  await flushAsync(20);
  await env.api.flushScopeNow("conv:" + cidB);
  await flushAsync(10);

  const stB = env.api.getScopeState("conv:" + cidB);
  assert.equal(stB.text, "", "conv:5745b6a8 MUST NOT inherit residual textA from conv:2ee00a84");
  assert.equal(stB.attachments.length, 1, "pasted image attachment must still attach to conv:5745b6a8");
  assert.equal(
    putsByScope.some((p) => p.scopeKey === "conv:" + cidB && String(p.text || "").includes("60 字节")),
    false,
    "zero PUTs on conv:5745b6a8 may carry conv:2ee00a84 residual text"
  );

  // 4) Check Cross-Device Drafts Inbox popover button hierarchy for other conversation (isOtherConv)
  await env.api.applyRemoteDraft({
    scopeKey: "conv:" + cidA,
    rev: 2,
    globalRev: 2,
    text: textA,
    textHash: env.api.sha256TextPrefix(textA),
    updatedByDeviceId: "phone-other",
    updatedByDeviceLabel: "Phone",
    updatedAtMs: Date.now(),
    deleted: false,
  });
  const inboxBtn = env.elementsById.get("mgy-drafts-inbox-btn");
  assert.ok(inboxBtn, "inbox button must exist");
  inboxBtn.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
  const pop = env.elementsById.get("mgy-drafts-popover");
  assert.ok(pop, "inbox popover must render");
  assert.match(
    pop.innerHTML,
    /class="mgy-dr-btn primary"[^>]*data-dr-open="2ee00a84-1111-4222-8333-444444444444"/,
    "other-conv card must make Open Chat (data-dr-open) the .primary button"
  );
  assert.doesNotMatch(
    pop.innerHTML,
    /class="mgy-dr-btn primary"[^>]*data-dr-resume="conv:2ee00a84-1111-4222-8333-444444444444"/,
    "other-conv card must demote data-dr-resume out of .primary"
  );
  assert.ok(pop.innerHTML.includes("复制到此处"), "other-conv data-dr-resume label must explicitly read 复制到此处");
});

test("R25.4: Re-opening a conversation whose rendered user message bubbles already contain the remote draft text blocks auto-hydration and fires conditional DELETE ?reason=sent", async () => {
  const cid = "77778888-2222-4333-8444-555555555555";
  const scope = "conv:" + cid;
  const alreadySentText = "这段任务昨天已经发送并执行完毕了";
  const sentDeletes = [];
  let allowRemoteDraft = false;

  const env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    initialEditorText: "",
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        if (!allowRemoteDraft) return jsonRes(200, { globalRev: 1, drafts: {} });
        return jsonRes(200, {
          globalRev: 5,
          drafts: {
            [scope]: {
              scopeKey: scope,
              rev: 4,
              globalRev: 5,
              text: alreadySentText,
              textHash: env.api.sha256TextPrefix(alreadySentText),
              updatedByDeviceId: "desk-old",
              updatedByWriterId: "writer-old",
              attachments: [],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
        sentDeletes.push(qs);
        return jsonRes(200, {
          status: "ok",
          draft: { scopeKey: scope, rev: 5, globalRev: 6, deleted: true, deletedReason: "sent" },
        });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync(4);

  // Mount rendered user message bubble in DOM BEFORE pulling remote draft for this conversation
  const userBubble = env.sandbox.document.createElement("div");
  userBubble.setAttribute("data-testid", "user-message");
  userBubble.textContent = alreadySentText;
  env.sandbox.document.querySelectorAll = (sel) => {
    const s = String(sel || "");
    if (s.includes("user-message") || s.includes("agy-user-bubble")) return [userBubble];
    return [];
  };
  allowRemoteDraft = true;
  await env.api.pullDraftsFromGateway({ initial: false });
  await flushAsync(20);

  assert.equal(env.getEditorText(), "", "already-sent user message must NEVER be auto-hydrated back into empty composer");
  assert.equal(sentDeletes.length, 1, "must trigger conditional DELETE ?reason=sent auto-reconciliation");
  assert.equal(sentDeletes[0].get("baseRev"), "4");
  assert.equal(sentDeletes[0].get("originWriterId"), "writer-old");
  assert.equal(sentDeletes[0].get("sentTextHash"), env.api.sha256TextPrefix(alreadySentText));
  assert.equal(env.api.getScopeState(scope).deleted, true);
});

test("R25.5: Manual clear emits clear:true without reviving server attachments, clear/trash-delete 409 never reverse-hydrates old text into composer while preserving F06 unseen v3 + 3000ms red toast, and stale staged items are pruned", async () => {
  const cid = "99990000-2222-4333-8444-555555555555";
  const scope = "conv:" + cid;
  const attId = "1122334455667788";
  const putPayloads = [];
  let return409OnClearAndDelete = false;

  let env;
  env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    fakeTimers: true,
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 2,
          drafts: {
            [scope]: {
              scopeKey: scope,
              rev: 2,
              globalRev: 2,
              text: "old draft with image",
              textHash: shaPrefix("old draft with image"),
              updatedByDeviceId: "phone-1",
              updatedByWriterId: "writer-phone-1",
              attachments: [{ attachmentId: attId, filename: "old.png", kind: "image", mimeType: "image/png" }],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "PUT" && u === "/gateway/drafts") {
        const body = JSON.parse(init.body);
        putPayloads.push(body);
        if (return409OnClearAndDelete) {
          return jsonRes(409, {
            status: "conflict",
            serverDraft: {
              scopeKey: scope,
              rev: 3,
              globalRev: 3,
              text: "unseen v3 from phone",
              textHash: shaPrefix("unseen v3 from phone"),
              updatedByDeviceId: "phone-1",
              updatedByWriterId: "writer-phone-2",
              attachments: [],
              deleted: false,
            },
          });
        }
        return jsonRes(200, { status: "ok", draft: { ...body, rev: 3, deleted: Boolean(body.clear) } });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        return jsonRes(409, {
          status: "conflict",
          serverDraft: {
            scopeKey: scope,
            rev: 4,
            globalRev: 4,
            text: "unseen v4 on trash delete",
            textHash: shaPrefix("unseen v4 on trash delete"),
            updatedByDeviceId: "phone-1",
            updatedByWriterId: "writer-phone-3",
            attachments: [],
            deleted: false,
          },
        });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync(12);

  // 1) Simulate RAM attachments cleared in composer (st.attachments = []) + user clears editor text -> PUT must have clear: true & attachments: [] (not revived by non-clobber guard)
  const st = env.api.getScopeState(scope);
  st.attachments = [];
  env.setEditorText("");
  env.api.onLiveComposerEdited({ text: "", userInitiated: true });
  return409OnClearAndDelete = true;
  env.mockEditor.blur();
  await env.api.flushScopeNow(scope);
  await flushAsync(10);

  assert.ok(putPayloads.length >= 1, "clear flush must send PUT");
  const lastClearPut = putPayloads[putPayloads.length - 1];
  assert.equal(lastClearPut.clear, true, "emptying text when attachments=[] after user clear must send clear: true");
  assert.equal(lastClearPut.attachments.length, 0, "non-clobber guard must not revive server attachment when user cleared composer");
  assert.equal(env.getEditorText(), "", "clear PUT 409 must NOT reverse-hydrate remote text back into cleared editor");

  // 2) Trash delete in Drafts Inbox encountering 409 must preserve unseen v4 (deleted: false, F06), show red toast, and NEVER backfill composer!
  await env.api.deleteRemoteDraft(scope);
  await flushAsync(10);
  const stAfterDel409 = env.api.getScopeState(scope);
  assert.equal(stAfterDel409.deleted, false, "F06: 409 on deleteRemoteDraft must NOT mark local state deleted");
  assert.equal(stAfterDel409.rev, 4, "F06: 409 on deleteRemoteDraft must update seen rev to v4");
  assert.equal(env.getEditorText(), "", "deleteRemoteDraft 409 must NEVER reverse-hydrate remote text into composer");
  const toastEl = env.elementsById.get("mgy-draft-upload-err");
  assert.ok(toastEl && toastEl.style.display !== "none" && toastEl.textContent.trim().length > 0, "409 delete conflict must display top-center red toast");

  // 3) Stale 'staged' ghost item in mgy_recoverable_failed_sends_v1 (>30s old, not awaiting send) must be pruned automatically
  env.sandbox.localStorage.setItem(
    "mgy_recoverable_failed_sends_v1",
    JSON.stringify([
      {
        clientMsgId: "ghost-staged-old",
        scopeKey: scope,
        nodeId: "",
        targetCid: cid,
        text: "ghost staged text",
        attachments: [],
        status: "staged",
        createdAtMs: Date.now() - 120000,
        updatedAtMs: Date.now() - 120000,
      },
    ])
  );
  env.api.renderInboxBadgeAndPopover();
  assert.equal(env.api.getRecoverableSubmissions(scope).length, 0, "stale ghost 'staged' entry must be pruned");
});

test("R25.6: Real Antigravity 2.42 WS frame (procedure + map[string][]string array headers + native random payload.clientMessageId + >200KB canvas-resized media[].inlineData + thumbnail) injects array proof headers + Sent-Attachments and issues DELETE ?reason=sent while preserving F05 & explicit X-Client-Message-Id replay guards", async () => {
  const cid = "24200001-2222-4333-8444-555555555555";
  const scope = "conv:" + cid;
  const promptText = "实盘 2.42 发送 iPhone 大图与缩略图后必须清理草稿箱";
  const origBytes1 = Buffer.alloc(1024, 0x11);
  const origBytes2 = Buffer.alloc(1024, 0x22);
  const origSha1 = createHash("sha256").update(origBytes1).digest("hex");
  const origSha2 = createHash("sha256").update(origBytes2).digest("hex");
  const attId1 = origSha1.slice(0, 16);
  const attId2 = origSha2.slice(0, 16);

  // Simulate <canvas> resized PNG (>200KB combined) + 30KB thumbnail (completely different SHA-256 from original uploaded attachments)
  const canvasResizedB64A = Buffer.alloc(85 * 1024, 0xca).toString("base64");
  const canvasThumbB64A = Buffer.alloc(24 * 1024, 0xcb).toString("base64");
  const canvasResizedB64B = Buffer.alloc(85 * 1024, 0xcc).toString("base64");
  const canvasThumbB64B = Buffer.alloc(24 * 1024, 0xcd).toString("base64");

  const sentDeletes = [];
  const putCalls = [];
  let env;
  env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 2,
          drafts: {
            [scope]: {
              scopeKey: scope,
              rev: 2,
              globalRev: 2,
              text: promptText,
              textHash: shaPrefix(promptText),
              updatedByDeviceId: "iphone-17-pro",
              updatedByWriterId: "writer-iphone-242",
              attachments: [
                { attachmentId: attId2, sha256: origSha2, filename: "IMG_4298.png", kind: "image", mimeType: "image/png" },
                { attachmentId: attId1, sha256: origSha1, filename: "IMG_4297.png", kind: "image", mimeType: "image/png" },
              ],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "PUT" && u === "/gateway/drafts") {
        const b = JSON.parse(init.body);
        putCalls.push(b);
        return jsonRes(200, { status: "ok", draft: { ...b, rev: (b.baseRev || 0) + 1 } });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
        sentDeletes.push(qs);
        return jsonRes(200, {
          status: "ok",
          draft: { scopeKey: scope, rev: 3, globalRev: 3, deleted: true, deletedReason: "sent" },
        });
      }
      return jsonRes(200, { status: "ok" });
    },
  });
  await flushAsync(12);

  const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");

  // Guard 1: Explicit unmatched X-Client-Message-Id header (array form) MUST still be treated as external replay
  ws.send(
    JSON.stringify({
      streamId: "stream-explicit-replay",
      type: "start",
      procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      headers: {
        "Content-Type": ["application/json"],
        "X-Client-Message-Id": ["external-replay-msg-999"],
      },
      payload: {
        cascadeId: cid,
        clientMessageId: "99999999-aaaa-4bbb-8ccc-dddddddddddd",
        items: [{ text: promptText }],
      },
    })
  );
  const replayFwd = JSON.parse(ws.sentFrames[0]);
  assert.equal(replayFwd.headers["X-Mgy-Draft-Base-Rev"], undefined, "explicit unmatched X-Client-Message-Id must remain external replay");
  ws._receiveJson({ streamId: "stream-explicit-replay", type: "end" });
  await flushAsync(8);
  assert.equal(sentDeletes.length, 0, "external replay WS frame must issue 0 DELETEs");

  // User triggers submit (Enter), then Antigravity clears composer and sends real 2.42 frame with native random payload.clientMessageId
  env.setEditorText(promptText);
  env.pressEnter();
  env.setEditorText("");

  // Guard 2 (F05): If an unrelated native payload.clientMessageId frame carries DIFFERENT text than the staged Enter, it MUST NOT claim the staged draft!
  ws.send(
    JSON.stringify({
      streamId: "stream-f05-mismatch",
      type: "start",
      procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      headers: { "Content-Type": ["application/json"] },
      payload: {
        cascadeId: cid,
        clientMessageId: "f0500000-1111-4222-8333-444444444444",
        items: [{ text: "completely different wire text" }],
      },
    })
  );
  const mismatchFwd = JSON.parse(ws.sentFrames[1]);
  assert.equal(mismatchFwd.headers["X-Mgy-Draft-Base-Rev"], undefined, "F05: mismatched wire text with native payload.clientMessageId must NOT claim staged draft");

  // Real Antigravity 2.42 SendUserCascadeMessage frame matching staged draft
  const streamId = "stream-242-real";
  const nativeClientMsgUuid = "242f9a10-6b7c-4d8e-9f01-23456789abcd";
  const real242StartFrame = JSON.stringify({
    streamId,
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    headers: {
      "Content-Type": ["application/json"],
      "Connect-Protocol-Version": ["1"],
    },
    payload: {
      cascadeId: cid,
      clientMessageId: nativeClientMsgUuid,
      media: [
        { mimeType: "image/png", inlineData: canvasResizedB64A, thumbnail: canvasThumbB64A },
        { mimeType: "image/png", inlineData: canvasResizedB64B, thumbnail: canvasThumbB64B },
      ],
      items: [{ text: promptText }],
    },
  });
  assert.ok(real242StartFrame.length > 260 * 1024, "2.42 multi-image frame with thumbnail must exceed 260KB");
  ws.send(real242StartFrame);

  const forwarded = JSON.parse(ws.sentFrames[2]);
  assert.deepEqual(forwarded.headers["Content-Type"], ["application/json"]);
  assert.deepEqual(
    forwarded.headers["X-Mgy-Draft-Base-Rev"],
    ["2"],
    "injected X-Mgy-Draft-Base-Rev must use []string when frame.headers uses 2.42 map[string][]string"
  );
  assert.deepEqual(
    forwarded.headers["X-Mgy-Draft-Origin-Writer"],
    ["writer-iphone-242"],
    "injected X-Mgy-Draft-Origin-Writer must use []string"
  );
  const expectedSortedAtts = [attId1, attId2].sort().join(",");
  assert.deepEqual(
    forwarded.headers["X-Mgy-Draft-Sent-Attachments"],
    [expectedSortedAtts],
    "injected X-Mgy-Draft-Sent-Attachments must list sorted consumed attachment IDs as []string"
  );

  // Deliver terminal end frame -> must issue DELETE ?reason=sent without any false cleared PUT
  ws._receiveJson({ streamId, type: "end" });
  await flushAsync(20);

  assert.equal(
    putCalls.some((p) => p.clear === true || p.reason === "cleared"),
    false,
    "WS send must NEVER emit false cleared PUT"
  );
  assert.equal(sentDeletes.length, 1, "must issue 1 conditional DELETE ?reason=sent after 2.42 WS end");
  assert.equal(sentDeletes[0].get("reason"), "sent");
  assert.equal(sentDeletes[0].get("baseRev"), "2");
  assert.equal(sentDeletes[0].get("originWriterId"), "writer-iphone-242");
  assert.equal(
    sentDeletes[0].get("sentAttachmentIds").split(",").sort().join(","),
    expectedSortedAtts
  );
  assert.equal(env.api.getScopeState(scope).deleted, true);
  assert.equal(env.api.getScopeState(scope).deletedReason, "sent");
  assert.equal(env.api.getRecoverableSubmissions(scope).length, 0, "recoverable submission must clear on WS end");
});

test("R25.7: Delayed >3s user-message DOM rendering after pre-hydrated multi-image draft triggers MutationObserver reconciliation, fires DELETE ?reason=sent, clears Lexical editor text, and hides cross-device attachment bar", async () => {
  const cid = "24200002-2222-4333-8444-555555555555";
  const scope = "conv:" + cid;
  const staleSentText = "这两张 2.7MB 对话里的截图其实 3 秒前已经发过了";
  const attId1 = "aaaa1111bbbb2222";
  const attId2 = "cccc3333dddd4444";
  const sentDeletes = [];
  const renderedOuterMessages = [];

  const env = createClassicDesktopEnv({
    cid,
    useTextarea: false,
    initialEditorText: "",
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 3,
          drafts: {
            [scope]: {
              scopeKey: scope,
              rev: 3,
              globalRev: 3,
              text: staleSentText,
              textHash: shaPrefix(staleSentText),
              updatedByDeviceId: "iphone-other",
              updatedByDeviceLabel: "iPhone",
              updatedByWriterId: "writer-iphone-other",
              attachments: [
                { attachmentId: attId1, filename: "IMG_1.png", kind: "image", mimeType: "image/png" },
                { attachmentId: attId2, filename: "IMG_2.png", kind: "image", mimeType: "image/png" },
              ],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
        sentDeletes.push(qs);
        return jsonRes(200, {
          status: "ok",
          draft: { scopeKey: scope, rev: 4, globalRev: 4, deleted: true, deletedReason: "sent" },
        });
      }
      return jsonRes(200, {});
    },
  });

  // Attach a real-shaped Lexical editor adapter on mockEditor so applyTextToLiveEditor exercises Lexical state replacement
  let lexicalStateObj = env.api.buildLexicalEditorStateFromText("");
  env.mockEditor.__lexicalEditor = {
    getEditorState: () => ({ toJSON: () => lexicalStateObj }),
    parseEditorState: (obj) => (typeof obj === "string" ? JSON.parse(obj) : obj),
    setEditorState: (parsed) => {
      lexicalStateObj = parsed;
      env.mockEditor.innerText = env.api.extractPlainTextFromLexical(parsed);
    },
    registerUpdateListener: () => () => {},
  };

  // Wire querySelectorAll so outer user-message containers and nested bubble selectors reflect a deep multi-turn DOM
  const matchSelectorOnTree = (nodes, sel) => {
    const s = String(sel || "");
    const out = [];
    const visit = (node) => {
      if (!node || node.nodeType !== 1) return;
      const tid = node.getAttribute("data-testid") || "";
      const side = node.getAttribute("data-bubble-side") || "";
      const isOuter =
        (s.includes('[data-testid="user-message"]') && tid === "user-message") ||
        (s.includes('[data-testid="user-input-step"]') && tid === "user-input-step");
      const isInnerBubble =
        (s.includes('[data-testid="user-message-bubble"]') && tid === "user-message-bubble") ||
        (s.includes(".agy-user-bubble-frame") && node.classList.contains("agy-user-bubble-frame")) ||
        (s.includes(".agy-user-bubble") && node.classList.contains("agy-user-bubble")) ||
        (s.includes('[data-bubble-side="user"]') && side === "user");
      if (isOuter || isInnerBubble) out.push(node);
      for (const ch of node.children || []) visit(ch);
    };
    for (const n of nodes) visit(n);
    return out;
  };
  env.sandbox.document.querySelectorAll = (sel) => matchSelectorOnTree(renderedOuterMessages, sel);

  // Refresh drafts at t=10ms BEFORE any conversation trajectory DOM has rendered
  await env.api.pullDraftsFromGateway({ initial: false });
  await flushAsync(16);

  // Pre-hydrated state: Lexical editor holds staleSentText AND cross-device attachment bar is visible!
  assert.equal(env.getEditorText(), staleSentText, "before history loads, draft is hydrated into Lexical composer");
  const attBar = env.elementsById.get("mgy-draft-attachments-bar");
  assert.ok(attBar && attBar.style.display === "flex", "before history loads, cross-device attachment bar is displayed");
  assert.equal(sentDeletes.length, 0);

  // Helper to build a realistic nested Antigravity 2.42 user message DOM node (5 nested matching selectors per message!)
  const buildNestedUserMsg = (txt, mediaButtonCount) => {
    const step = env.sandbox.document.createElement("div");
    step.setAttribute("data-testid", "user-input-step");
    const msg = env.sandbox.document.createElement("div");
    msg.setAttribute("data-testid", "user-message");
    const bubbleTest = env.sandbox.document.createElement("div");
    bubbleTest.setAttribute("data-testid", "user-message-bubble");
    const frame = env.sandbox.document.createElement("div");
    frame.classList.add("agy-user-bubble-frame");
    const bubble = env.sandbox.document.createElement("div");
    bubble.classList.add("agy-user-bubble");
    bubble.setAttribute("data-bubble-side", "user");
    bubble.textContent = txt;

    const mediaScroll = env.sandbox.document.createElement("div");
    mediaScroll.setAttribute("data-testid", "user-message-media-scroll");
    const mediaPlaceholders = [];
    for (let i = 0; i < mediaButtonCount; i++) {
      const btn = env.sandbox.document.createElement("button");
      btn.setAttribute("type", "button");
      mediaScroll.appendChild(btn);
      mediaPlaceholders.push(btn);
    }

    frame.appendChild(bubble);
    bubbleTest.appendChild(frame);
    if (mediaButtonCount > 0) msg.appendChild(mediaScroll);
    msg.appendChild(bubbleTest);
    step.appendChild(msg);

    Object.defineProperty(step, "textContent", { get: () => txt });
    Object.defineProperty(msg, "textContent", { get: () => txt });
    const queryMedia = (sel) => {
      const s = String(sel || "");
      const res = [];
      if (s.includes('[data-testid="user-message-media-scroll"] > button')) {
        res.push(...mediaPlaceholders);
      } else if (s.includes('[data-testid="user-message-media-scroll"]') && mediaButtonCount > 0) {
        res.push(mediaScroll);
      }
      return res;
    };
    step.querySelectorAll = queryMedia;
    msg.querySelectorAll = queryMedia;
    bubble.closest = (s) => (String(s || "").includes("user-message") ? msg : null);
    frame.closest = bubble.closest;
    bubbleTest.closest = bubble.closest;
    msg.closest = (s) => (String(s || "").includes("user-input-step") ? step : msg);
    return step;
  };

  // Simulate 3s later: 2.7MB trajectory mounts the matched message + 5 newer follow-up turns AFTER it
  // (5 turns * 5 nested nodes = 25 inner nodes after the target turn, which previously overflowed the un-deduped 16-node window!)
  const matchedMsgNode = buildNestedUserMsg(staleSentText, 2); // 2 <button> placeholders inside user-message-media-scroll, 0 <img> yet!
  renderedOuterMessages.push(matchedMsgNode);
  for (let k = 1; k <= 5; k++) {
    renderedOuterMessages.push(buildNestedUserMsg(`后续第 ${k} 轮追问消息`, 0));
  }
  env.sandbox.document.body.appendChild(matchedMsgNode);
  env.emitDomMutations([{ type: "childList", target: env.sandbox.document.body, addedNodes: [matchedMsgNode], removedNodes: [] }]);
  await flushAsync(28);

  assert.equal(sentDeletes.length, 1, "delayed MutationObserver must reconcile rendered user message and fire DELETE ?reason=sent");
  assert.equal(sentDeletes[0].get("baseRev"), "3");
  assert.equal(sentDeletes[0].get("originWriterId"), "writer-iphone-other");
  assert.equal(
    sentDeletes[0].get("sentAttachmentIds").split(",").sort().join(","),
    [attId1, attId2].sort().join(",")
  );
  assert.equal(env.getEditorText(), "", "autoReconcileRendered MUST clear pre-hydrated Lexical editor text");
  assert.equal(attBar.style.display, "none", "autoReconcileRendered MUST hide #mgy-draft-attachments-bar");
  const inboxBtn = env.elementsById.get("mgy-drafts-inbox-btn");
  assert.ok(!inboxBtn || inboxBtn.style.display === "none", "autoReconcileRendered MUST clear cross-device inbox badge");
  assert.equal(env.api.getScopeState(scope).deleted, true);
  assert.equal(env.api.getScopeState(scope).attachments.length, 0);
});


test("R26.20 HTTP JSON uses one native ID for the payload, header and recovery record", async () => {
  const calls = [];
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true,
    fetchImpl: async (url, init = {}) => {
      if (init.method !== "POST") return jsonRes(200, { drafts: {} });
      const header = new Headers(init.headers).get("x-client-message-id");
      const body = JSON.parse(init.body);
      calls.push({ header, body });
      return jsonRes(503, {}, { "X-Mgy-Send-Status": "not_forwarded" });
    },
  });
  await flushAsync();
  const scope = "conv:" + env.cid;
  const nativeId = "242f9a10-6b7c-4d8e-9f01-23456789abcd";
  editClassicDraft(env, "hello");
  env.pressEnter();
  env.setEditorText("");
  await env.sandbox.fetch(classicSendURL, {
    method: "POST",
    headers: { "Content-Type": "application/json", "Connect-Protocol-Version": "1" },
    body: JSON.stringify({ cascadeId: env.cid, items: [{ text: "hello" }], clientMessageId: nativeId }),
  });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].header, nativeId);
  assert.equal(calls[0].body.clientMessageId, nativeId);
  const copies = env.api.getRecoverableSubmissions(scope);
  assert.equal(copies.length, 1);
  assert.equal(copies[0].clientMsgId, nativeId);
  assert.equal(copies[0].status, "failed_recoverable");
});

test("R26.21 lost HTTP reply reconciles by original ID on reload and before manual restore", async () => {
  for (const outcome of ["network", "unknown"]) {
    const calls = [];
    const initial = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true,
      fetchImpl: async (url, init = {}) => {
        if (init.method !== "POST") return jsonRes(200, { drafts: {} });
        calls.push(new Headers(init.headers).get("x-client-message-id"));
        if (outcome === "network") throw new TypeError("connection lost");
        return jsonRes(502, {}, { "X-Mgy-Send-Status": "unknown" });
      },
    });
    await flushAsync();
    editClassicDraft(initial, "interrupt");
    initial.pressEnter();
    const send = sendClassicDraft(initial, "interrupt");
    if (outcome === "network") await assert.rejects(send, /connection lost/);
    else await send;
    await flushAsync();
    const scope = "conv:" + initial.cid;
    assert.equal(calls.length, 1);
    assert.equal(initial.api.getRecoverableSubmissions(scope)[0].status, "in_flight");
    for (const deliveredOnBoot of [true, false]) {
      const checks = [];
      const reload = createClassicDesktopEnv({
        useTextarea: true, fakeTimers: true,
        storageBacking: new Map(initial.storageBacking), sessionBacking: new Map(initial.sessionBacking),
        fetchImpl: async (url, init = {}) => {
          if (init.method === "POST") calls.push("unexpected retry");
          if (String(url).includes("/gateway/delivery-receipt")) {
            checks.push(new URLSearchParams(String(url).split("?")[1]).get("clientMsgId"));
            return jsonRes(200, { known: true, state: deliveredOnBoot || checks.length > 1 ? "delivered" : "unknown" });
          }
          return jsonRes(200, { drafts: {} });
        }
      });
      await flushAsync();
      assert.deepEqual(checks, [calls[0]]);
      if (!deliveredOnBoot) {
        editClassicDraft(reload, "newer edit");
        assert.equal(await reload.api.restoreFailedSubmission(calls[0]), false);
        assert.deepEqual(checks, [calls[0], calls[0]]);
        assert.equal(reload.api.getScopeState(scope).text, "newer edit");
      }
      assert.equal(reload.api.getRecoverableSubmissions(scope).length, 0);
      assert.equal(calls.length, 1);
    }
  }
});

test("R27.1: Local >20MB video upload shows host-upload label and injects payload.attachments + X-Mgy-Draft-Attach-Ids into 2.42 Connect-WS SendUserCascadeMessage", async () => {
  const cid = "e3edfee6-49d6-496e-bf82-0e907f7bbbf1";
  const scope = "conv:" + cid;
  const attId = "a1c16cb408342b51";
  const attSha = "a1c16cb408342b51" + "0".repeat(48);
  const promptText = "我上传视频了";
  let env;
  env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if (init.method === "POST" && u.startsWith("/api/v1/attachments")) {
        return jsonRes(200, {
          id: attId,
          name: "grok-video.mp4",
          mime: "video/mp4",
          kind: "video",
          size: 145363663,
          sha256: attSha,
          path: "/Users/demo/Multigravity/Inbox/2026-12/a1c16cb408342b51-grok-video.mp4",
        });
      }
      if (init.method === "PUT" && u === "/gateway/drafts") {
        const b = JSON.parse(init.body);
        return jsonRes(200, { status: "ok", draft: { ...b, rev: (b.baseRev || 0) + 1 } });
      }
      return jsonRes(200, { drafts: {} });
    },
  });
  await flushAsync(10);

  // Capture a local 138.6MB video file (exceeds Antigravity native 20MB cap)
  const bigVideoFile = { name: "grok-video.mp4", type: "video/mp4", size: 145363663 };
  await env.api.handleComposerFilesCaptured([bigVideoFile]);
  await flushAsync(10);

  const bar = env.sandbox.document.getElementById("mgy-draft-attachments-bar");
  assert.ok(bar && bar.style.display !== "none", "large local upload bar must display immediately without waiting for native grace timer");
  assert.ok(bar.innerHTML.includes("已上传至本机 · 发送时自动附带"), "local-only direct upload must show host-upload label rather than cross-device sync label");
  assert.equal(bar.innerHTML.includes("已跨端同步"), false, "local-only direct upload must not show misleading cross-device sync label");

  env.setEditorText(promptText);
  env.pressEnter();
  env.setEditorText("");

  const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");
  ws.send(JSON.stringify({
    streamId: "stream-video-242",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    stream: false,
    headers: {
      "Content-Type": ["application/json"],
      "Connect-Protocol-Version": ["1"],
    },
    payload: {
      cascadeId: cid,
      clientMessageId: "video242-1111-4222-8333-444444444444",
      items: [{ text: promptText }],
    },
  }));

  assert.equal(ws.sentFrames.length, 1);
  const fwd = JSON.parse(ws.sentFrames[0]);
  assert.deepEqual(fwd.payload.attachments, [{ id: attId }], "Connect-WS SendUserCascadeMessage must inject gateway attachment IDs");
  assert.deepEqual(fwd.headers["X-Mgy-Draft-Attach-Ids"], [attId], "Connect-WS headers must include X-Mgy-Draft-Attach-Ids in 2.42 []string format");
  assert.deepEqual(fwd.headers["X-Mgy-Draft-Sent-Attachments"], [attId], "Connect-WS headers must include injected attachment ID in X-Mgy-Draft-Sent-Attachments");
});

test("RC1: React remount replacing [data-testid=input-attachment] DOM nodes must NOT wipe attachments from draft", async () => {
  const projectId = "e38839d6-e914-4bea-bb25-1257a5dc644a";
  const scope = "new:project:" + projectId;
  const att1 = {
    attachmentId: "d6daeeb80da1b813",
    filename: "PixPin_2026-12-28_10-36-42.png",
    kind: "image",
    mimeType: "image/png",
    sizeBytes: 297989,
    sha256: "d6daeeb80da1b813" + "a".repeat(48),
  };
  const att2 = {
    attachmentId: "65a9a85f30c081ec",
    filename: "PixPin_2026-12-28_10-37-03.png",
    kind: "image",
    mimeType: "image/png",
    sizeBytes: 506443,
    sha256: "65a9a85f30c081ec" + "b".repeat(48),
  };
  const putCalls = [];
  let nativeEls = [];
  let makeElRef = null;
  let mutationCb = null;

  const env = createClassicDesktopEnv({
    pathname: "/",
    search: "?project=" + projectId,
    useTextarea: false,
    beforeRun(sandbox, helpers) {
      makeElRef = helpers.makeEl;
      const makeAttNode = (filename) => {
        const el = helpers.makeEl("div");
        el.setAttribute("data-testid", "input-attachment");
        el.setAttribute("title", filename);
        const img = helpers.makeEl("img");
        img.setAttribute("alt", filename);
        el.appendChild(img);
        el.querySelector = (sel) => (sel === "img" ? img : null);
        return el;
      };
      nativeEls = [makeAttNode(att1.filename), makeAttNode(att2.filename)];
      helpers.mockComposer.querySelectorAll = (sel) =>
        String(sel || "").includes("input-attachment") ? nativeEls.filter((e) => e.isConnected) : [];
      const OrigMO = sandbox.MutationObserver;
      sandbox.MutationObserver = class extends OrigMO {
        constructor(cb) {
          super(cb);
          mutationCb = cb;
        }
      };
    },
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 2,
          drafts: {
            [scope]: {
              scopeKey: scope,
              rev: 2,
              globalRev: 2,
              text: "",
              textHash: shaPrefix(""),
              attachments: [att1, att2],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "PUT" && u === "/gateway/drafts") {
        const b = JSON.parse(init.body);
        putCalls.push(b);
        return jsonRes(200, {
          status: "ok",
          draft: { ...b, rev: (b.baseRev || 0) + 1, deleted: Boolean(b.clear) },
        });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync(12);

  // Trigger initial render so trackedNativeAttachments tracks the first pair of DOM nodes
  env.api.renderAllUI();
  assert.equal(env.api.getScopeState(scope).attachments.length, 2, "precondition: draft starts with 2 attachments");

  // Simulate React re-rendering the attachment strip: old DOM nodes detach, fresh DOM nodes with same files mount in same composer!
  nativeEls[0].isConnected = false;
  nativeEls[1].isConnected = false;
  const makeFreshAttNode = (filename) => {
    const el = makeElRef("div");
    el.setAttribute("data-testid", "input-attachment");
    el.setAttribute("title", filename);
    const img = makeElRef("img");
    img.setAttribute("alt", filename);
    el.appendChild(img);
    el.querySelector = (sel) => (sel === "img" ? img : null);
    return el;
  };
  nativeEls = [makeFreshAttNode(att1.filename), makeFreshAttNode(att2.filename)];

  // Fire MutationObserver callback (just like React committing the re-rendered strip)
  assert.ok(typeof mutationCb === "function", "MutationObserver must be installed");
  mutationCb([{ type: "childList", target: env.sandbox.document.body, addedNodes: [], removedNodes: [] }]);
  await flushAsync(12);

  assert.equal(
    putCalls.length,
    0,
    "React remount of [data-testid=input-attachment] must emit 0 destructive PUT/clear calls"
  );
  assert.equal(
    env.api.getScopeState(scope).attachments.length,
    2,
    "both attachments must remain intact in draft state after React DOM replacement"
  );

  // Now simulate user genuinely removing attachment 2 (only 1 native node remains connected)
  nativeEls[1].isConnected = false;
  mutationCb([{ type: "childList", target: env.sandbox.document.body, addedNodes: [], removedNodes: [] }]);
  await flushAsync(12);
  assert.equal(
    env.api.getScopeState(scope).attachments.length,
    1,
    "genuine native removal must still remove the detached attachment"
  );
  assert.equal(env.api.getScopeState(scope).attachments[0].attachmentId, att1.attachmentId);
});

test("RC2: E2EEWebSocket dual-hook (>15ms slow frame) must NEVER re-enter onWsSendDetected and wipe new:project sendCtx", async () => {
  const WS_PROTO = "w" + "s:";
  const projectId = "e38839d6-e914-4bea-bb25-1257a5dc644a";
  const projectScope = "new:project:" + projectId;
  const newCid = "27925854-9443-439b-a7cd-1c044a9400b9";
  const promptText = "图1 增加 图2 这个 运行时长 显示";
  const sentDeletes = [];
  let E2EEWSClass = null;

  const env = createClassicDesktopEnv({
    pathname: "/",
    search: "?project=" + projectId,
    useTextarea: true,
    beforeRun(sandbox, { MockWebSocket }) {
      // Simulate real e2ee.js E2EEWebSocket whose send() calls window.__MGY_ON_WS_SEND__
      // AND simulate a >20ms pause before calling __MGY_ON_WS_SEND__ (as on slow/large frames).
      class MockE2EEWebSocket extends MockWebSocket {
        send(data) {
          const origNow = sandbox.Date.now;
          // Advance Date.now by +30ms to guarantee the fragile 15ms timer cache expires
          sandbox.Date.now = () => origNow.call(sandbox.Date) + 30;
          try {
            if (typeof sandbox.window.__MGY_ON_WS_SEND__ === "function") {
              const next = sandbox.window.__MGY_ON_WS_SEND__(this.url, data, this);
              if (typeof next === "string" && typeof data === "string") data = next;
            }
          } finally {
            sandbox.Date.now = origNow;
          }
          super.send(data);
        }
      }
      E2EEWSClass = MockE2EEWebSocket;
      sandbox.window.__MGY_E2EE__ = { E2EEWebSocket: MockE2EEWebSocket };
    },
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 10,
          drafts: {
            [projectScope]: {
              scopeKey: projectScope,
              rev: 526,
              globalRev: 27217,
              text: promptText,
              textHash: shaPrefix(promptText),
              updatedByDeviceId: "desk-1",
              updatedByWriterId: "writer-e2ee-1",
              attachments: [],
              deleted: false,
            },
          },
        });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
        sentDeletes.push(qs);
        return jsonRes(200, {
          status: "ok",
          draft: { scopeKey: qs.get("scopeKey"), rev: 527, globalRev: 27218, deleted: true, deletedReason: "sent" },
        });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync(12);

  env.setEditorText(promptText);
  env.pressEnter();
  env.setEditorText("");

  const ws = new E2EEWSClass(WS_PROTO + "//relay.example/connect-websocket");
  ws.send(JSON.stringify({ streamId: "s-start", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/StartCascade", payload: {} }));
  env.sandbox.history.pushState({}, "", "/c/" + newCid);

  ws.send(JSON.stringify({
    streamId: "s-send-rc2",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    headers: { "Content-Type": ["application/json"] },
    payload: {
      cascadeId: newCid,
      clientMessageId: "bedec608-4f0a-4f9b-adf9-05b1317691d5",
      items: [{ text: promptText }],
    },
  }));

  const fwd = JSON.parse(ws.sentFrames[1]);
  assert.deepEqual(fwd.headers["X-Mgy-Draft-Scope"], [projectScope], "WS start frame must preserve X-Mgy-Draft-Scope");
  assert.deepEqual(fwd.headers["X-Mgy-Draft-Base-Rev"], ["526"], "WS start frame must carry X-Mgy-Draft-Base-Rev");
  assert.deepEqual(
    fwd.headers["X-Mgy-Draft-Synced-Text-Hash"],
    [shaPrefix(promptText)],
    "WS start frame must carry X-Mgy-Draft-Synced-Text-Hash"
  );

  // Upstream confirms send with terminal end frame -> MUST issue DELETE ?reason=sent for new:project:<id>!
  ws._receiveJson({ streamId: "s-send-rc2", type: "end" });
  await flushAsync(20);

  const projDelete = sentDeletes.find((q) => q.get("scopeKey") === projectScope && q.get("reason") === "sent");
  assert.ok(projDelete, "E2EEWebSocket send confirmation must issue DELETE ?reason=sent for new:project scope even when frame processing exceeds 15ms");
  assert.equal(projDelete.get("baseRev"), "526");
  assert.equal(env.api.getScopeState(projectScope).deleted, true);
  assert.equal(env.api.getScopeState(projectScope).deletedReason, "sent");
});

test("RC3: extractPlainTextFromLexical ignores Lexical ghost-text autocomplete nodes so ghost suggestions are never saved as drafts", async () => {
  const env = createClassicDesktopEnv({
    pathname: "/",
    useTextarea: false,
    fetchImpl: async () => jsonRes(200, { globalRev: 1, drafts: {} }),
  });
  await flushAsync(8);

  const ghostOnlyState = {
    root: {
      type: "root",
      version: 1,
      children: [
        {
          type: "paragraph",
          version: 1,
          children: [{ type: "ghost-text", text: "mesmo eu", version: 1 }],
        },
      ],
    },
  };
  assert.equal(
    env.api.extractPlainTextFromLexical(ghostOnlyState),
    "",
    "ghost-text autocomplete node must not be extracted as user draft text"
  );

  const mixedState = {
    root: {
      type: "root",
      version: 1,
      children: [
        {
          type: "paragraph",
          version: 1,
          children: [
            { type: "text", text: "hello ", version: 1 },
            { type: "ghost-text", text: "world suggestion", version: 1 },
          ],
        },
      ],
    },
  };
  assert.equal(
    env.api.extractPlainTextFromLexical(mixedState),
    "hello ",
    "mixed paragraph must preserve real user text while stripping ghost-text suggestion"
  );
});

test("RC4: In-flight own PUT advancing st.rev past frozenBaseRev before WS end must still clear draft cleanly instead of leaving dirty state", async () => {
  const WS_PROTO = "w" + "s:";
  const projectId = "e38839d6-e914-4bea-bb25-1257a5dc644a";
  const projectScope = "new:project:" + projectId;
  const newCid = "27925854-4444-439b-a7cd-1c044a9400d4";
  const sentDeletes = [];
  let putGate = deferred();
  let putSeqCaptured = 0;
  let serverDraft = {
    scopeKey: projectScope,
    rev: 525,
    globalRev: 27216,
    text: "图1 增加 图2 这个 运行",
    textHash: shaPrefix("图1 增加 图2 这个 运行"),
    updatedByDeviceId: "desk-rc4",
    updatedByWriterId: "",
    clientSeq: 1,
    attachments: [],
    deleted: false,
  };

  let env;
  env = createClassicDesktopEnv({
    pathname: "/",
    search: "?project=" + projectId,
    useTextarea: true,
    fetchImpl: async (url, init = {}) => {
      await Promise.resolve();
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        serverDraft.updatedByWriterId = env.api.writerId;
        return jsonRes(200, { globalRev: serverDraft.globalRev, drafts: { [projectScope]: { ...serverDraft } } });
      }
      if (init.method === "PUT" && u === "/gateway/drafts") {
        const b = JSON.parse(init.body);
        putSeqCaptured = Number(b.clientSeq || 0);
        // Simulate server committing rev=526 before client aborts on Enter
        serverDraft = {
          ...serverDraft,
          rev: 526,
          globalRev: 27217,
          text: b.text,
          textHash: shaPrefix(b.text),
          clientSeq: putSeqCaptured,
          updatedByWriterId: b.writerId,
        };
        await putGate.promise;
        return jsonRes(200, { status: "ok", draft: { ...serverDraft } });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts?")) {
        const qs = new URL(HTTP_PROTO + "//local" + u).searchParams;
        sentDeletes.push(qs);
        if (Number(qs.get("baseRev")) !== serverDraft.rev) {
          return jsonRes(409, { status: "conflict", error: "draft_conflict", serverDraft: { ...serverDraft } });
        }
        serverDraft = { ...serverDraft, rev: serverDraft.rev + 1, text: "", deleted: true, deletedReason: "sent" };
        return jsonRes(200, { status: "ok", draft: { ...serverDraft } });
      }
      return jsonRes(200, {});
    },
  });
  await flushAsync(12);

  // User finishes typing full text; PUT rev=526 starts and reaches server, but response is still in flight
  env.setEditorText("图1 增加 图2 这个 运行时长 显示");
  const st = env.api.getScopeState(projectScope);
  st.text = "图1 增加 图2 这个 运行时长 显示";
  st.dirty = true;
  const inflightPut = env.api.flushScopeNow(projectScope, { keepalive: false });
  await flushAsync(4);
  assert.equal(serverDraft.rev, 526, "precondition: server already committed rev=526");
  assert.equal(st.rev, 525, "precondition: client has not yet seen rev=526");

  // User hits Enter while PUT rev=526 is still in flight
  env.pressEnter();
  env.setEditorText("");
  putGate.resolve();
  await inflightPut;

  // Simulate another pull or state update revealing st.rev = 526 while st.dirty remained true
  st.rev = 526;
  st.serverDraft = { ...serverDraft };
  st.dirty = true;

  const ws = new env.sandbox.WebSocket(WS_PROTO + "//127.0.0.1:58900/connect-websocket");
  ws.send(JSON.stringify({ streamId: "s-start-4", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/StartCascade", payload: {} }));
  env.sandbox.history.pushState({}, "", "/c/" + newCid);
  ws.send(JSON.stringify({
    streamId: "s-send-rc4",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    headers: { "Content-Type": ["application/json"] },
    payload: {
      cascadeId: newCid,
      clientMessageId: "rc4-1111-4222-8333-444444444444",
      items: [{ text: "图1 增加 图2 这个 运行时长 显示" }],
    },
  }));

  const fwd = JSON.parse(ws.sentFrames[1]);
  assert.ok(
    Number(fwd.headers["X-Mgy-Draft-Pre-Submit-Seq"] && fwd.headers["X-Mgy-Draft-Pre-Submit-Seq"][0]) >= putSeqCaptured,
    "WS start frame must include X-Mgy-Draft-Pre-Submit-Seq covering pre-Enter own PUT"
  );

  ws._receiveJson({ streamId: "s-send-rc4", type: "end" });
  await flushAsync(24);

  assert.equal(serverDraft.deleted, true, "server draft rev=526 must be deleted via confirmed send or controlled 409 retry");
  assert.equal(serverDraft.deletedReason, "sent");
  assert.equal(env.api.getScopeState(projectScope).deleted, true, "local draft state must also be cleared");
});

test("RC6: Zombie local recoverable submission copies (in_flight / failed_recoverable) auto-prune on reload when server already holds a newer sent/deleted tombstone even under same-rev replay guard, while preserving genuine unsent failed copies", async () => {
  const projectScope = "new:project:e38839d6-e914-4bea-bb25-1257a5dc644a";
  const unsentScope = "conv:11112222-3333-4444-8555-666677778888";
  const storageBacking = new Map();
  const earlierMs = Date.now() - 10 * 3600 * 1000;
  const laterSentMs = Date.now() - 2 * 3600 * 1000;

  // Pre-seed localStorage: client already saw rev=534 deleted=true (triggers same-rev replay guard on reload),
  // yet two zombie recoverable copies from rev=525 remained stuck in mgy_recoverable_failed_sends_v1.
  storageBacking.set(
    "mgy_draft_revs",
    JSON.stringify({
      [projectScope]: { rev: 534, globalRev: 27741, deleted: true, deletedReason: "sent", updatedAtMs: laterSentMs },
    })
  );
  storageBacking.set(
    "mgy_recoverable_failed_sends_v1",
    JSON.stringify([
      {
        clientMsgId: "zombie-inflight-1",
        scopeKey: projectScope,
        nodeId: "",
        targetCid: "",
        text: "图1 增加 图2 这个 运行时长 显示",
        attachments: [],
        baseRev: 525,
        status: "in_flight",
        createdAtMs: earlierMs,
        updatedAtMs: earlierMs,
      },
      {
        clientMsgId: "zombie-failed-2",
        scopeKey: projectScope,
        nodeId: "",
        targetCid: "",
        text: "图1 增加 图2 这个 运行时长 显示",
        attachments: [],
        baseRev: 525,
        status: "failed_recoverable",
        createdAtMs: earlierMs,
        updatedAtMs: earlierMs,
      },
      {
        clientMsgId: "real-failed-keep",
        scopeKey: unsentScope,
        nodeId: "",
        targetCid: "11112222-3333-4444-8555-666677778888",
        text: "still unsent real failed message",
        attachments: [],
        baseRev: 3,
        status: "failed_recoverable",
        createdAtMs: laterSentMs,
        updatedAtMs: laterSentMs,
      },
    ])
  );

  const env = createClassicDesktopEnv({
    pathname: "/c/8f14c364-cce1-4256-ba1e-e47ed116e429",
    useTextarea: true,
    storageBacking,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if ((!init.method || init.method === "GET") && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, {
          globalRev: 27741,
          drafts: {
            [projectScope]: {
              scopeKey: projectScope,
              rev: 534,
              globalRev: 27741,
              text: "",
              textHash: shaPrefix(""),
              updatedAtMs: laterSentMs,
              deleted: true,
              deletedReason: "sent",
            },
            [unsentScope]: {
              scopeKey: unsentScope,
              rev: 4,
              globalRev: 27742,
              text: "newer unsent edit on unsentScope",
              textHash: shaPrefix("newer unsent edit on unsentScope"),
              updatedAtMs: laterSentMs + 1000,
              deleted: false,
            },
          },
        });
      }
      return jsonRes(200, {});
    },
  });

  await flushAsync(20);

  // Both zombie copies for projectScope must be pruned automatically even though st.rev === 534 hit same-rev guard
  assert.equal(
    env.api.getRecoverableSubmissions(projectScope).length,
    0,
    "sent tombstone rev=534 must auto-prune both in_flight and failed_recoverable zombie copies from baseRev=525"
  );
  // Genuine failed copy for unsentScope (where server draft is deleted=false) MUST remain intact
  const kept = env.api.getRecoverableSubmissions(unsentScope);
  assert.equal(kept.length, 1, "genuine failed_recoverable copy must survive when server draft is not deleted");
  assert.equal(kept[0].clientMsgId, "real-failed-keep");

  // Re-sending the same text on unsentScope with a brand-new clientMsgId must prune the old failed_recoverable copy on accept
  const envUnsent = createClassicDesktopEnv({
    cid: "11112222-3333-4444-8555-666677778888",
    useTextarea: true,
    storageBacking,
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (init.method === "POST" && u.includes("SendUserCascadeMessage")) {
        return jsonRes(200, { ok: true });
      }
      if (init.method === "DELETE" && u.startsWith("/gateway/drafts")) {
        return jsonRes(200, { status: "ok", draft: { scopeKey: unsentScope, rev: 5, deleted: true, deletedReason: "sent" } });
      }
      return jsonRes(200, { globalRev: 27742, drafts: {} });
    },
  });
  await flushAsync(10);
  editClassicDraft(envUnsent, "still unsent real failed message");
  envUnsent.pressEnter();
  await sendClassicDraft(envUnsent, "still unsent real failed message");
  await flushAsync(12);
  assert.equal(
    envUnsent.api.getRecoverableSubmissions(unsentScope).length,
    0,
    "re-sending identical text under a new clientMsgId must clear matching failed_recoverable copy on accept"
  );
});

test("P0-52: Option+Enter triggers the same upload-blocking and pre-submit freeze protection as Cmd+Enter", async () => {
  const cid = "52525252-1111-4222-8333-444455556666";
  const uploadGate = deferred();
  const env = createClassicDesktopEnv({
    cid,
    useTextarea: true,
    initialEditorText: "option enter upload test",
    fetchImpl: async (url, init = {}) => {
      const u = String(url);
      if (init.method === "POST" && u === "/api/v1/attachments") {
        await uploadGate.promise;
        return jsonRes(200, {
          attachment: {
            attachmentId: "att-opt-enter-1",
            name: "shot.png",
            mimeType: "image/png",
            sizeBytes: 128,
            sha256: "opt-enter-sha",
          },
        });
      }
      return jsonRes(200, { globalRev: 1, drafts: {} });
    },
  });
  await flushAsync(8);

  const file = new File(["png-bytes"], "shot.png", { type: "image/png" });
  const uploadPromise = env.api.handleComposerFilesCaptured([file]);
  await flushAsync(4);
  assert.equal(env.api.hasPendingUploadsForScope("conv:" + cid), true);

  const optEnterEv = env.dispatchDocEvent("keydown", {
    key: "Enter",
    code: "Enter",
    keyCode: 13,
    altKey: true,
    shiftKey: false,
    metaKey: false,
    ctrlKey: false,
  }, env.mockEditor);
  assert.equal(
    optEnterEv.defaultPrevented,
    true,
    "Option+Enter during in-flight attachment upload must be blocked identically to Cmd+Enter"
  );

  // Shift+Option+Enter is NOT a submit shortcut and should not be blocked as submit.
  const shiftOptEnterEv = env.dispatchDocEvent("keydown", {
    key: "Enter",
    code: "Enter",
    keyCode: 13,
    altKey: true,
    shiftKey: true,
    metaKey: false,
    ctrlKey: false,
  }, env.mockEditor);
  assert.equal(
    shiftOptEnterEv.defaultPrevented,
    false,
    "Shift+Option+Enter must not be treated as a submit trigger"
  );

  uploadGate.resolve();
  await uploadPromise;
  await flushAsync(6);
});

test("Trash delete keeps local text, files and retry state on failed or malformed replies", async () => {
  for (const result of [null, jsonRes(503, {}), jsonRes(200, {})]) {
    const env = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true,
      fetchImpl: async (_url, init = {}) => {
        if (init.method === "DELETE") {
          if (!result) throw new Error("offline");
          return result;
        }
        return jsonRes(200, { drafts: {} });
      },
    });
    await flushAsync();
    const scope = "conv:" + env.cid;
    editClassicDraft(env, "local only");
    const st = env.api.getScopeState(scope);
    st.attachments = [{ attachmentId: "abababababababab", filename: "one.txt" }];
    await env.api.deleteRemoteDraft(scope);
    assert.equal(st.text, "local only");
    assert.equal(st.attachments[0].filename, "one.txt");
    assert.equal(st.deleted, false);
    assert.equal(st.dirty, true);
    assert.ok(env.elementsById.get("mgy-draft-upload-err")?.textContent);
  }
});

test("A late trash response cannot wipe edits made during deletion or affect another gateway", async () => {
  for (const switched of [false, true]) {
    for (const status of [200, 409]) {
      const gate = deferred();
      const env = createClassicDesktopEnv({
        useTextarea: true, fakeTimers: true, search: "?gw=one",
        fetchImpl: async (_url, init = {}) => init.method === "DELETE" ? gate.promise : jsonRes(200, { drafts: {} }),
      });
      await flushAsync();
      const scope = "conv:" + env.cid;
      env.api.applyRemoteDraft({ scopeKey: scope, rev: 5, text: "delete me" });
      const pending = env.api.deleteRemoteDraft(scope);
      if (switched) {
        env.sandbox.history.pushState({}, "", env.sandbox.location.pathname + "?gw=two");
        await flushAsync();
      }
      editClassicDraft(env, "new edit");
      gate.resolve(status === 200
        ? jsonRes(200, { status: "ok", draft: { scopeKey: scope, rev: 6, deleted: true, deletedReason: "deleted" } })
        : jsonRes(409, { status: "conflict", serverDraft: { scopeKey: scope, rev: 6, text: "other device" } }));
      await pending;
      const st = env.api.getScopeState(scope);
      assert.equal(st.text, "new edit");
      assert.equal(env.getEditorText(), "new edit");
      assert.equal(st.dirty, true);
      assert.equal(st.deleted, false);
      assert.equal(st.rev, switched ? 0 : 6);
      if (!switched && status === 409) assert.equal(st.conflict?.serverDraft.text, "other device");
    }
  }
});

test("A successful retry clears only a matching failed copy, including its attachments", async () => {
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true,
    fetchImpl: async (_url, init = {}) => init.method === "POST" ?
      jsonRes(200, { ok: true }) : jsonRes(200, { drafts: {} }),
  });
  await flushAsync();
  const scope = "conv:" + env.cid;
  const copy = {
    scopeKey: scope, targetCid: env.cid, nodeId: "", text: "review this", status: "failed_recoverable",
    createdAtMs: Date.now() - 10000, updatedAtMs: Date.now() - 10000, baseRev: 1,
  };
  env.storageBacking.set("mgy_recoverable_failed_sends_v1", JSON.stringify([
    { ...copy, clientMsgId: "with-file", attachments: [{ attachmentId: "abababababababab", filename: "proof.txt" }] },
    { ...copy, clientMsgId: "no-file", attachments: [] },
    { ...copy, clientMsgId: "other-send", text: "keep me", attachments: [], status: "in_flight" },
  ]));
  editClassicDraft(env, copy.text);
  env.pressEnter();
  await sendClassicDraft(env, copy.text);
  await flushAsync();
  const ids = () => Array.from(env.api.getRecoverableSubmissions(scope), rec => rec.clientMsgId);
  assert.deepEqual(ids(), ["with-file", "other-send"]);
  env.api.applyRemoteDraft({ scopeKey: scope, rev: 2, deleted: true, deletedReason: "sent", updatedAtMs: Date.now() });
  assert.deepEqual(ids(), ["with-file", "other-send"]);
});

test("Switching gateways starts a full pull even if the previous gateway has not responded", async () => {
  const stalePull = deferred();
  let calls = 0;
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true, search: "?gw=one",
    fetchImpl: async () => {
      if (++calls === 1) return stalePull.promise;
      return jsonRes(200, { drafts: { [scope]: { scopeKey: scope, rev: 3, text: "second gateway" } } });
    },
  });
  const scope = "conv:" + env.cid;
  await flushAsync();
  env.sandbox.history.pushState({}, "", env.sandbox.location.pathname + "?gw=two");
  await flushAsync();
  assert.equal(env.api.getScopeState(scope).text, "second gateway");
  stalePull.resolve(jsonRes(200, { drafts: { [scope]: { scopeKey: scope, rev: 4, text: "first gateway" } } }));
  await flushAsync();
  assert.equal(env.api.getScopeState(scope).text, "second gateway");
});

test("Connect-WS never spends one inline image twice when sending a mixed native and roaming draft", async () => {
  const bytes = Buffer.from("inline image bytes");
  const inlineSHA = createHash("sha256").update(bytes).digest("hex");
  const image = { attachmentId: inlineSHA.slice(0, 16), sha256: inlineSHA, filename: "inline.png", kind: "image", mimeType: "image/png" };
  const remote = { attachmentId: "1111222233334444", filename: "from-phone.png", kind: "image", mimeType: "image/png" };
  for (const attachments of [[image, remote], [remote, image]]) {
    const env = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true, fetchImpl: async () => jsonRes(200, { drafts: {} }),
    });
    await flushAsync();
    env.api.applyRemoteDraft({ scopeKey: "conv:" + env.cid, rev: 1, text: "compare", attachments });
    env.setEditorText("compare");
    env.pressEnter();
    env.setEditorText("");
    const ws = new env.sandbox.WebSocket(WS_PROTO + "//localhost/connect-websocket");
    ws.send(JSON.stringify({
      streamId: "mixed", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      headers: { "Content-Type": ["application/json"] },
      payload: { cascadeId: env.cid, items: [{ text: "compare" }], media: [{ mimeType: "image/png", inlineData: bytes.toString("base64") }] },
    }));
    const frame = JSON.parse(ws.sentFrames[0]);
    assert.deepEqual(frame.payload.attachments, [{ id: remote.attachmentId }]);
    assert.deepEqual(frame.headers["X-Mgy-Draft-Attach-Ids"], [remote.attachmentId]);
  }
});

test("A different device sending its saved draft cannot discard unsynced local edits", async () => {
  const env = createClassicDesktopEnv({
    useTextarea: true, fakeTimers: true, fetchImpl: async () => jsonRes(200, { drafts: {} }),
  });
  await flushAsync();
  const scope = "conv:" + env.cid;
  env.api.applyRemoteDraft({ scopeKey: scope, rev: 5, text: "old shared draft" });
  editClassicDraft(env, "new unsaved text");
  env.api.applyRemoteDraft({ scopeKey: scope, rev: 6, deleted: true, deletedReason: "sent", updatedByDeviceId: "gateway" });
  const st = env.api.getScopeState(scope);
  assert.equal(st.text, "new unsaved text");
  assert.equal(st.deleted, false);
  assert.equal(st.dirty, true);
  assert.equal(st.rev, 6);
  assert.equal(env.getEditorText(), "new unsaved text");
});

test("Merged PUT applies the server extension unless typing continued, then it preserves both versions", async () => {
  for (const continuedEditing of [false, true]) {
    const gate = deferred();
    let sent;
    const env = createClassicDesktopEnv({
      useTextarea: true, fakeTimers: true,
      fetchImpl: async (_url, init = {}) => {
        if (init.method === "PUT") {
          sent = JSON.parse(init.body);
          return gate.promise;
        }
        return jsonRes(200, { drafts: {} });
      },
    });
    await flushAsync();
    const scope = "conv:" + env.cid;
    editClassicDraft(env, "base");
    const waiting = env.api.flushScopeNow(scope);
    await flushAsync();
    const st = env.api.getScopeState(scope);
    if (continuedEditing) {
      editClassicDraft(env, "base-local");
      st.attachments = [{ attachmentId: "abababababababab", filename: "later.txt" }];
    }
    env.mockEditor.blur();
    gate.resolve(jsonRes(200, {
      status: "merged",
      draft: { scopeKey: scope, rev: 3, text: "base-remote", updatedByWriterId: sent.writerId, attachments: [] },
    }));
    await waiting;
    assert.equal(st.rev, 3);
    assert.equal(st.text, continuedEditing ? "base-local" : "base-remote");
    assert.equal(env.getEditorText(), st.text);
    assert.equal(st.dirty, continuedEditing);
    if (continuedEditing) {
      assert.equal(st.conflict?.serverDraft.text, "base-remote");
      assert.equal(st.attachments[0].filename, "later.txt");
    }
  }
});

test("Project editor never guesses an ambiguous or missing ID, nor borrows another gateway's cache", async () => {
  const src = fs.readFileSync(powerToolsPath, "utf8");
  const start = src.indexOf("  const projModalState =");
  const end = src.indexOf("  async function fetchGatewayDirsSafe", start);
  assert.ok(start > 0 && end > start);
  let gw = "first";
  const first = [{ id: "one", name: "Work" }, { id: "two", name: "work", alias: "Other" }];
  const second = [{ id: "three", name: "Work" }];
  const wait = deferred();
  let response = jsonRes(200, first);
  const api = vm.runInNewContext(src.slice(start, end) + "\n({ matchLocalProjectFromList, fetchGatewayProjectsListSafe })", {
    currentMetaRoute: () => ({ gw, node: "" }), fetch: async () => response, window: { addEventListener() {} },
  });
  assert.equal(api.matchLocalProjectFromList(first, "two", "Work").id, "two");
  assert.equal(api.matchLocalProjectFromList(first, "", "Other").id, "two");
  assert.equal(api.matchLocalProjectFromList(first, "", "work"), null);
  assert.equal(api.matchLocalProjectFromList(second, "deleted-id", "Work"), null);
  assert.equal((await api.fetchGatewayProjectsListSafe(false))[0].id, "one");
  response = wait.promise;
  const late = api.fetchGatewayProjectsListSafe(true);
  gw = "second";
  response = jsonRes(200, second);
  assert.equal((await api.fetchGatewayProjectsListSafe(false))[0].id, "three");
  wait.resolve(jsonRes(200, first));
  assert.equal((await late).length, 0);
  response = jsonRes(503, {});
  assert.equal((await api.fetchGatewayProjectsListSafe(false))[0].id, "three");
  assert.equal((await api.fetchGatewayProjectsListSafe(true)).length, 0);
});

test("desktop draft local storage is scoped before the first account lookup", () => {
  const key = "conversation-input-drafts";
  const storageBacking = new Map([[key, "legacy"]]);
  function view(user, acl, gateway = "gw") {
    return createClassicDesktopEnv({
      storageBacking, fakeTimers: true, accountScope: [gateway, user, acl],
    }).sandbox.localStorage;
  }
  const first = view("first", 1);
  assert.equal(first.getItem(key), null);
  first.setItem(key, '{"new:home":{"text":"one"}}');
  assert.equal(view("second", 1).getItem(key), null);
  assert.equal(view("first", 2).getItem(key), null);
  assert.equal(view("first", 1, "other").getItem(key), null);
  assert.equal(view("first", 1).getItem(key), '{"new:home":{"text":"one"}}');
  assert.equal(storageBacking.get(key), "legacy");
});

test("expired-tombstone boot pull never resurrects stale localStorage drafts or persisted attachments", async () => {
  const activeCid = "11111111-2222-4333-8444-555555555555";
  const staleDeletedCid = "5dda4730-3adb-4a44-83a3-fce78e84e69c";
  const staleSyncedCid = "9c09d988-45bd-4dfc-bd3f-0b8a38620194";
  const staleBgCid = "907e4800-a5d8-4692-b3cd-3997046e7d65";
  const putScopes = [];
  const storageBacking = new Map();
  const oldAttMs = Date.now() - 7 * 24 * 60 * 60 * 1000;
  const makeLex = (text) => JSON.stringify({
    root: { children: [{ children: [{ text, type: "text", version: 1 }], type: "paragraph", version: 1 }], type: "root", version: 1 },
  });

  storageBacking.set("conversation-input-drafts", JSON.stringify({
    [staleDeletedCid]: { editorStateJson: makeLex(""), media: [] },
    [staleSyncedCid]: { editorStateJson: makeLex("gpt做了修复，直接发版"), media: [] },
    [staleBgCid]: { editorStateJson: makeLex("hello mobile test"), media: [] },
  }));
  storageBacking.set("mgy_local_draft_atts_v1", JSON.stringify({
    ["conv:" + staleDeletedCid]: [{
      attachmentId: "78fc12b4dffb06be",
      kind: "image",
      filename: "PixPin_old.png",
      mimeType: "image/png",
      addedAtMs: oldAttMs,
    }],
    ["conv:" + staleBgCid]: [{
      attachmentId: "a919365a5a7627a1",
      kind: "image",
      filename: "PixPin_ancient.png",
      mimeType: "image/png",
      addedAtMs: oldAttMs,
    }],
  }));
  storageBacking.set("mgy_draft_revs", JSON.stringify({
    ["conv:" + staleDeletedCid]: { rev: 34, deleted: true, deletedReason: "sent", updatedAtMs: oldAttMs },
    ["conv:" + staleSyncedCid]: { rev: 12, deleted: false, textHash: "ab6e8dc2fd053a8c6ed4d5d1a40d5f5d", updatedAtMs: oldAttMs },
  }));

  const env = createClassicDesktopEnv({
    cid: activeCid,
    storageBacking,
    fetchHandler: async (url, init = {}) => {
      const u = String(url || "");
      if (u.startsWith("/gateway/drafts") && (!init.method || init.method === "GET")) {
        return jsonRes(200, { globalRev: 35435, serverTimeMs: Date.now(), drafts: {} });
      }
      if (u.startsWith("/gateway/drafts") && init.method === "PUT") {
        const body = JSON.parse(init.body || "{}");
        putScopes.push(body.scopeKey);
        return jsonRes(200, { status: "ok", globalRev: 35436, draft: { ...body, rev: 1 } });
      }
      return jsonRes(200, { globalRev: 35435, drafts: {} });
    },
  });
  await flushAsync(20);

  assert.deepEqual(putScopes, [], "boot pull with expired tombstones must issue ZERO zombie PUTs");
  const afterAtts = JSON.parse(env.sandbox.localStorage.getItem("mgy_local_draft_atts_v1") || "{}");
  assert.equal(afterAtts["conv:" + staleDeletedCid], undefined, "stale deleted persisted attachment must be purged");
  assert.equal(afterAtts["conv:" + staleBgCid], undefined, "ancient >24h persisted attachment must be purged");

  // Also verify applyRemoteDraft(deleted=true) clears mgy_local_draft_atts_v1
  env.sandbox.localStorage.setItem("mgy_local_draft_atts_v1", JSON.stringify({
    ["conv:" + activeCid]: [{ attachmentId: "1122334455667788", kind: "image", filename: "a.png", addedAtMs: Date.now() }],
  }));
  env.api.applyRemoteDraft({
    scopeKey: "conv:" + activeCid,
    rev: 9,
    globalRev: 35440,
    deleted: true,
    deletedReason: "sent",
    updatedAtMs: Date.now(),
  });
  const afterRemoteDel = JSON.parse(env.sandbox.localStorage.getItem("mgy_local_draft_atts_v1") || "{}");
  assert.equal(afterRemoteDel["conv:" + activeCid], undefined, "applyRemoteDraft(deleted=true) must clear mgy_local_draft_atts_v1");

  // Background non-active localStorage media write must NOT trigger attachment upload or PUT
  const uploadUrls = [];
  env.sandbox.localStorage.setItem("conversation-input-drafts", JSON.stringify({
    [staleBgCid]: {
      editorStateJson: makeLex(""),
      media: [{ mimeType: "image/png", inlineData: "iVBORw0KGgo=", fileName: "bg.png" }],
    },
  }));
  await flushAsync(10);
  assert.deepEqual(putScopes, [], "background non-active localStorage media mutation must NOT resurrect draft");
  assert.equal(uploadUrls.length, 0);
});
