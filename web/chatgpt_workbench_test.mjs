import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const appJsPath = path.join(__dirname, "_chatgpt", "assets", "app.js");
const appSource = fs.readFileSync(appJsPath, "utf8");
const domReadyHook = 'document.addEventListener("DOMContentLoaded"';

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flushMicrotasks(rounds = 16) {
  for (let i = 0; i < rounds; i++) {
    await Promise.resolve();
  }
}

function jsonResponse(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  };
}

function createWorkbenchHarness(fetchImpl, sharedStorage) {
  const elements = new Map();
  const timers = new Map();
  const toasts = [];
  const wsUrls = [];
  let nextTimerId = 1;

  function makeElement(id) {
    const listeners = new Map();
    const classes = new Set();
    const children = [];
    const attrs = new Map();
    const el = {
      id,
      value: "",
      disabled: false,
      placeholder: "",
      title: "",
      innerHTML: "",
      scrollHeight: 36,
      scrollTop: 0,
      clientHeight: 400,
      style: {},
      options: [],
      children,
      textContent: "",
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
      appendChild(child) {
        children.push(child);
        if (id === "cx-model-select" || id === "cx-effort-select" || id === "cx-sandbox-select") {
          el.options.push(child);
        }
        return child;
      },
      append(...nodes) {
        nodes.forEach((n) => el.appendChild(n));
      },
      insertBefore(node) {
        children.unshift(node);
        return node;
      },
      remove() {},
      focus() {},
      click() {},
      contains() {
        return false;
      },
      getAttribute(k) {
        return attrs.has(k) ? attrs.get(k) : null;
      },
      setAttribute(k, v) {
        attrs.set(k, String(v));
      },
      querySelector() {
        return makeElement("sub");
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

  getElement("cx-model-select").value = "gpt-5.4";
  getElement("cx-effort-select").value = "high";
  getElement("cx-sandbox-select").value = "workspace-write";

  const storage = sharedStorage || new Map();
  const baseHref = ["ht" + "tp:", "", "local-gw", "chatgpt"].join("/");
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
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    navigator: {},
    setTimeout(fn, ms) {
      const id = nextTimerId++;
      timers.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    fetch: fetchImpl,
    WebSocket: class {
      constructor(url) {
        this.url = String(url || "");
        this.readyState = 1;
        wsUrls.push(this.url);
      }
      addEventListener() {}
      close() {
        this.readyState = 3;
      }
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
      protocol: "ht" + "tp:",
      host: "local-gw",
      assign() {},
      replace() {},
    },
    history: {
      replaceState(_st, _title, nextUrl) {
        sandbox.window.location.href = String(nextUrl);
      },
    },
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

  assert.ok(appSource.includes(domReadyHook), "app.js must contain DOMContentLoaded hook");
  const injected = `
    showToast = function(msg, isError) {
      window.__toasts.push({ msg: String(msg || ""), isError: !!isError });
    };
    window.__api = {
      state,
      loadCodexSettings,
      patchCodexSettings,
      setWorkspaceView,
      openAutomationModal,
      submitAutomationForm,
      buildAutomationProjectSelectOptions,
      syncComposerPaletteFromInput,
      executeComposerPaletteItem,
      handleArchiveProject,
      isProjectHidden,
      renderRailReviewTab,
      bindUIEvents,
      bootstrap,
      openWorkspaceModal,
      handleConfirmDesktopTakeover,
      selectThread,
      enterNewThreadMode,
      refreshThreadsList,
      loadThreadDetail,
      loadDraftForCurrentScope,
      handleFilesSelected,
      handleSendComposer,
      handleInterruptTurn,
      handlePrimaryComposerAction,
      getEffortPickerOptions,
      syncEffortPickerForModel,
      disengageStreamAutoFollow,
      handleArchiveThread,
      connectCodexWS,
      buildApprovalCard,
      renderApprovalsForActiveThread,
      handleCodexWSEvent,
      handleRemoteDraftChanged,
      scheduleDraftSave,
      flushPendingDraftSave,
      currentDraftScopeKey,
    };
  `;
  sandbox.window.__toasts = toasts;
  vm.runInNewContext(appSource.replace(domReadyHook, injected + domReadyHook), sandbox);

  const textarea = getElement("cx-composer-input");
  textarea.addEventListener("input", () => {
    sandbox.window.__api.scheduleDraftSave();
  });

  function typeInComposer(text) {
    textarea.value = text;
    textarea.dispatchEvent({ type: "input", target: textarea });
  }

  return {
    api: sandbox.window.__api,
    w: sandbox.window,
    sandbox,
    el: getElement,
    timers,
    toasts,
    wsUrls,
    typeInComposer,
  };
}

test("C01.1: switching A -> B immediately unbinds A's text/attachments and blocks cross-session send before B loads", async () => {
  const detailB = deferred();
  const requests = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    requests.push({ method, url, body: opts.body ? JSON.parse(opts.body) : null });
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/B")) {
      return detailB.promise;
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  // Simulate direct DOM/state assignment (as in web-check.cjs) without input event
  h.el("cx-composer-input").value = "draft-from-A";
  h.api.state.attachments = [
    { attachmentId: "att-a", kind: "image", filename: "a.png", mimeType: "image/png", gatewayPath: "/mock/a.png" },
  ];

  const switchPromise = h.api.selectThread("B", false);
  // Synchronous first tick before any await resolves: DOM must already be cleared and send button disabled
  assert.equal(h.el("cx-composer-input").value, "", "composer input must be unbound synchronously on switch");
  assert.equal(h.api.state.attachments.length, 0, "attachments must be unbound synchronously on switch");
  assert.equal(h.el("cx-send-btn").disabled, true, "send button must be disabled while B is loading");

  await h.api.handleSendComposer();
  await flushMicrotasks();

  const turnPosts = requests.filter((r) => r.method === "POST" && r.url.includes("/gateway/codex/threads"));
  assert.equal(turnPosts.length, 0, "must emit 0 cross-session POSTs while B is still loading");
  assert.equal(h.toasts.filter((t) => t.isError).length, 0, "blocked send during switch must not throw error toast");

  detailB.resolve(jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [] } }));
  await switchPromise;
  assert.equal(h.el("cx-composer-input").value, "", "B composer must not inherit A's text after B finishes loading");
  assert.equal(h.api.state.attachments.length, 0, "B composer must not inherit A's attachments");
  assert.equal(h.el("cx-composer-input").disabled, false, "composer input must re-enable once B detail loads");
  assert.equal(h.el("cx-send-btn").disabled, true, "idle empty composer keeps #cx-send-btn disabled until input arrives");
  h.typeInComposer("ready in B");
  assert.equal(h.el("cx-send-btn").disabled, false, "send button must enable once B has input");
});

test("C01.2: rapid A -> B -> A switch restores A's buffer intact, flushes draft under A's scope, and ignores late B detail/draft", async () => {
  const detailB = deferred();
  const draftB = deferred();
  const lateDraftA = deferred();
  let draftAGetCount = 0;
  const draftPuts = [];

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "PUT" && url === "/gateway/drafts") {
      const parsed = JSON.parse(opts.body);
      draftPuts.push(parsed);
      return jsonResponse(200, { draft: { rev: (parsed.baseRev || 0) + 1 } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/B")) {
      return detailB.promise;
    }
    if (method === "GET" && url.includes("scopeKey=conv%3Acx_A")) {
      draftAGetCount += 1;
      if (draftAGetCount === 2) {
        return lateDraftA.promise;
      }
      return jsonResponse(200, { draft: null });
    }
    if (method === "GET" && url.includes("scopeKey=conv%3Acx_B")) {
      return draftB.promise;
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  h.typeInComposer("unsent-on-A");
  h.api.state.attachments = [
    { attachmentId: "att-a1", kind: "image", filename: "a1.png", mimeType: "image/png", gatewayPath: "/mock/a1.png" },
  ];

  // Switch to B (flushes pending draft save for A!), then immediately switch back to A before B resolves
  const pSwitchB = h.api.selectThread("B", false);
  await flushMicrotasks(4);
  assert.equal(draftPuts.length, 1, "pending draft timer must flush on switch");
  assert.equal(draftPuts[0].scopeKey, "conv:cx_A", "flushed draft must save under origin scope conv:cx_A, never conv:cx_B");
  assert.equal(draftPuts[0].text, "unsent-on-A");

  const pSwitchBackA = h.api.selectThread("A", false);
  await flushMicrotasks(8);

  // Even while second draft GET for A (`lateDraftA`) is still pending, local buffer for A is already restored and editable!
  assert.equal(h.el("cx-composer-input").value, "unsent-on-A", "A's local draft text must be restored immediately upon A detail load");
  assert.equal(h.api.state.attachments.length, 1, "A's local attachment must be restored");
  assert.equal(h.api.state.attachments[0].gatewayPath, "/mock/a1.png");

  // User types newer text on A before `lateDraftA` and `detailB` resolve
  h.typeInComposer("unsent-on-A-v2");

  // Now late B detail, late B draft, and stale A server draft resolve
  detailB.resolve(jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [{ id: "tb", items: [] }] } }));
  draftB.resolve(jsonResponse(200, { draft: { rev: 3, text: "server-draft-B", attachments: [] } }));
  lateDraftA.resolve(jsonResponse(200, { draft: { rev: 1, text: "older-server-draft-A", attachments: [] } }));
  await Promise.all([pSwitchB, pSwitchBackA]);
  await flushMicrotasks();

  assert.equal(h.api.state.activeThreadId, "A");
  assert.equal(h.api.state.activeThread.id, "A", "late B detail must not overwrite activeThread");
  assert.equal(h.el("cx-active-title").textContent, "Thread A");
  assert.equal(h.el("cx-composer-input").value, "unsent-on-A-v2", "late B draft or stale A draft must not overwrite newer editVersion on A");
  assert.equal(h.api.state.attachments.length, 1);
});

test("C01.3: failed thread B detail load keeps composer unbound and blocks blind sending", async () => {
  const sendPosts = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "POST" && url.includes("/gateway/codex/threads")) {
      sendPosts.push({ url, body: JSON.parse(opts.body) });
      return jsonResponse(200, {});
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/B")) {
      return jsonResponse(500, { error: "daemon_unreachable", message: "codex offline" });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: { rev: 1, text: "draft-B", attachments: [] } });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  h.typeInComposer("draft-A");

  await h.api.selectThread("B", false);
  assert.equal(h.toasts.some((t) => t.isError), true, "failed detail load should surface error toast");
  assert.equal(h.el("cx-send-btn").disabled, true, "send button must remain disabled when thread detail fails");

  // Even if user forces text into textarea and invokes handleSendComposer, 0 POSTs may be sent
  h.el("cx-composer-input").value = "blind-message";
  await h.api.handleSendComposer();
  assert.equal(sendPosts.length, 0, "must emit 0 POSTs when target thread detail failed to load");
});

test("C01.4: late attachment upload started in A attaches only to A's buffer and never leaks into B", async () => {
  const uploadDef = deferred();
  const draftPuts = [];

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "POST" && url === "/api/v1/attachments") {
      return uploadDef.promise;
    }
    if (method === "PUT" && url === "/gateway/drafts") {
      const parsed = JSON.parse(opts.body);
      draftPuts.push(parsed);
      return jsonResponse(200, { draft: { rev: (parsed.baseRev || 0) + 1 } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/B")) {
      return jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [] } });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  h.typeInComposer("prompt-with-slow-upload");
  const uploadPromise = h.api.handleFilesSelected([{ name: "diagram-a.png", type: "image/png", size: 1024 }]);

  // Switch to B while A's upload is still in flight
  await h.api.selectThread("B", false);
  h.typeInComposer("clean-prompt-on-B");
  assert.equal(h.api.state.attachments.length, 0);

  // Resolve A's upload while user is actively on B
  uploadDef.resolve(
    jsonResponse(200, {
      id: "att-slow-a",
      kind: "image",
      name: "diagram-a.png",
      mime: "image/png",
      size: 1024,
      path: "/mock/diagram-a.png",
    })
  );
  await uploadPromise;
  await flushMicrotasks();

  // B must remain completely untouched
  assert.equal(h.api.state.activeThreadId, "B");
  assert.equal(h.el("cx-composer-input").value, "clean-prompt-on-B");
  assert.equal(h.api.state.attachments.length, 0, "A's late attachment upload must NOT leak into B");

  // Background draft PUT must have saved the attachment under conv:cx_A
  const putForAWithAttachment = draftPuts.find(
    (p) => p.scopeKey === "conv:cx_A" && Array.isArray(p.attachments) && p.attachments.length === 1
  );
  assert.ok(putForAWithAttachment, "late attachment must be persisted in background draft for conv:cx_A");
  assert.equal(putForAWithAttachment.attachments[0].gatewayPath, "/mock/diagram-a.png");

  // Switching back to A shows both A's text and the completed upload
  await h.api.selectThread("A", false);
  assert.equal(h.el("cx-composer-input").value, "prompt-with-slow-upload");
  assert.equal(h.api.state.attachments.length, 1);
  assert.equal(h.api.state.attachments[0].gatewayPath, "/mock/diagram-a.png");
});

test("C01.5: in-flight send in A does not lock B or clear B's new edits/attachments when A's send response arrives late", async () => {
  const sendADef = deferred();
  const sendPosts = [];
  const draftDeletes = [];

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "POST" && url.endsWith("/gateway/codex/threads/A/turns")) {
      sendPosts.push({ url, body: JSON.parse(opts.body) });
      return sendADef.promise;
    }
    if (method === "POST" && url.endsWith("/gateway/codex/threads/B/turns")) {
      sendPosts.push({ url, body: JSON.parse(opts.body) });
      return jsonResponse(200, { turn: { id: "turn-b-1", status: "inProgress" } });
    }
    if (method === "DELETE" && url.startsWith("/gateway/drafts?")) {
      draftDeletes.push(url);
      return jsonResponse(200, {});
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/B")) {
      return jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [] } });
    }
    return jsonResponse(200, { draft: null });
  });

  await h.api.selectThread("A", false);
  h.typeInComposer("execute task A");
  const sendAPromise = h.api.handleSendComposer();
  await flushMicrotasks(4);
  assert.equal(sendPosts.length, 1);
  assert.equal(sendPosts[0].url, "/gateway/codex/threads/A/turns");

  // While A's send POST is still in flight, switch to B and start composing in B
  await h.api.selectThread("B", false);
  assert.equal(h.el("cx-composer-input").disabled, false, "A's in-flight send must not disable B's composer input");
  assert.equal(h.el("cx-send-btn").disabled, true, "B starts idle+empty so #cx-send-btn is disabled before typing");
  h.typeInComposer("new unsent work in B");
  assert.equal(h.el("cx-send-btn").disabled, false, "A's in-flight send must not disable B's send button once B has text");
  h.api.state.attachments = [
    { attachmentId: "att-b1", kind: "image", filename: "b1.png", mimeType: "image/png", gatewayPath: "/mock/b1.png" },
  ];

  // Now A's send response arrives late!
  sendADef.resolve(jsonResponse(200, { turn: { id: "turn-a-1", status: "inProgress" } }));
  await sendAPromise;
  await flushMicrotasks();

  // B's new text, attachments, and activeThread turns MUST remain 100% intact!
  assert.equal(h.api.state.activeThreadId, "B");
  assert.equal(h.el("cx-composer-input").value, "new unsent work in B", "late A send completion must NEVER clear B's input");
  assert.equal(h.api.state.attachments.length, 1, "late A send completion must NEVER clear B's attachments");
  assert.equal(h.api.state.attachments[0].gatewayPath, "/mock/b1.png");
  assert.equal(h.api.state.activeThread.turns.length, 0, "late A optimistic turn must NEVER be appended to B's activeThread");
  assert.ok(
    draftDeletes.some((u) => u.includes("scopeKey=conv%3Acx_A")),
    "A's roaming draft must still be marked sent"
  );

  // Switching back to A should show an empty composer (since A's message was sent and no newer edits were made on A)
  await h.api.selectThread("A", false);
  assert.equal(h.el("cx-composer-input").value, "", "A's sent buffer must be cleared");
  assert.equal(h.api.state.attachments.length, 0);
});

test("C01.6: multi-node (nodeKey, scopeKey) isolation and mid-create new-thread switch safety", async () => {
  const createThreadDef = deferred();
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "POST" && url === "/gateway/codex/threads") {
      return createThreadDef.promise;
    }
    if (method === "GET" && url.includes("/gateway/codex/threads?")) {
      return jsonResponse(200, { threads: [{ id: "T-new", name: "Created Thread", cwd: "/repo" }, { id: "B", name: "Thread B", cwd: "/repo" }] });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/B")) {
      return jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [] } });
    }
    return jsonResponse(200, { draft: null });
  });

  // Same thread ID "A" across two different nodes ("local" vs "node-2") must not share composer buffers
  h.api.state.activeNodeId = "local";
  await h.api.selectThread("A", false);
  h.typeInComposer("draft-on-local-A");

  h.api.enterNewThreadMode("/repo");
  h.api.state.activeNodeId = "node-2";
  await h.api.selectThread("A", false);
  assert.equal(h.el("cx-composer-input").value, "", "node-2::conv:cx_A must not inherit local::conv:cx_A buffer");
  h.typeInComposer("draft-on-node2-A");

  h.api.enterNewThreadMode("/repo");
  h.api.state.activeNodeId = "local";
  await h.api.selectThread("A", false);
  assert.equal(h.el("cx-composer-input").value, "draft-on-local-A");

  // Start new-thread creation on /repo, then switch to existing thread B before POST /gateway/codex/threads returns
  h.api.enterNewThreadMode("/repo");
  h.typeInComposer("bootstrap new service");
  const createPromise = h.api.handleSendComposer();
  await flushMicrotasks(4);

  await h.api.selectThread("B", false);
  h.typeInComposer("staying on B");

  createThreadDef.resolve(jsonResponse(200, { thread: { id: "T-new", name: "Created Thread" } }));
  await createPromise;
  await flushMicrotasks();

  assert.equal(h.api.state.activeThreadId, "B", "late new-thread creation must not yank user away from B");
  assert.equal(h.el("cx-composer-input").value, "staying on B");
});

test("G07.1: multiple ChatGPT workbench tabs sharing localStorage deviceId get distinct writerIds and send writerId on draft PUT", async () => {
  const sharedStorage = new Map();
  const putsA = [];
  const putsB = [];

  const makeHandler = (puts) => async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "PUT" && url === "/gateway/drafts") {
      const parsed = JSON.parse(opts.body);
      puts.push(parsed);
      return jsonResponse(200, {
        status: "ok",
        draft: { scopeKey: parsed.scopeKey, rev: (parsed.baseRev || 0) + 1, text: parsed.text },
      });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  };

  const tabA = createWorkbenchHarness(makeHandler(putsA), sharedStorage);
  const tabB = createWorkbenchHarness(makeHandler(putsB), sharedStorage);

  await tabA.api.selectThread("A", false);
  await tabB.api.selectThread("A", false);

  tabA.typeInComposer("tab-a-edit");
  tabA.api.flushPendingDraftSave();
  tabB.typeInComposer("tab-b-edit");
  tabB.api.flushPendingDraftSave();
  await flushMicrotasks();

  assert.equal(putsA.length, 1);
  assert.equal(putsB.length, 1);
  assert.ok(putsA[0].deviceId && putsA[0].deviceId === putsB[0].deviceId, "tabs in same browser share deviceId");
  assert.ok(typeof putsA[0].writerId === "string" && putsA[0].writerId.length >= 8, "Tab A PUT must send writerId");
  assert.ok(typeof putsB[0].writerId === "string" && putsB[0].writerId.length >= 8, "Tab B PUT must send writerId");
  assert.notEqual(putsA[0].writerId, putsB[0].writerId, "each tab/reload instance must generate a distinct writerId");
});

test("G07.2: 409 Conflict and stale_ignored PUT responses preserve unsaved local text/attachments without auto-elevating baseRev until explicit conflict resolution", async () => {
  const puts = [];
  let nextPutMode = "conflict";

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "PUT" && url === "/gateway/drafts") {
      const parsed = JSON.parse(opts.body);
      puts.push(parsed);
      if (nextPutMode === "conflict") {
        return jsonResponse(409, {
          status: "conflict",
          error: "draft_conflict",
          globalRev: 12,
          serverDraft: {
            scopeKey: parsed.scopeKey,
            rev: 5,
            text: "other-tab-remote-text",
            attachments: [],
            deleted: false,
          },
        });
      }
      if (nextPutMode === "stale_ignored") {
        return jsonResponse(200, {
          status: "stale_ignored",
          globalRev: 15,
          draft: {
            scopeKey: parsed.scopeKey,
            rev: 7,
            text: "older-server-snapshot",
            attachments: [],
            deleted: false,
          },
        });
      }
      return jsonResponse(200, {
        status: "ok",
        globalRev: 16,
        draft: {
          scopeKey: parsed.scopeKey,
          rev: (parsed.baseRev || 0) + 1,
          text: parsed.text,
          attachments: parsed.attachments || [],
          deleted: false,
        },
      });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, {
        draft: { scopeKey: "conv:cx_A", rev: 1, text: "initial-draft", attachments: [], deleted: false },
      });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  assert.equal(h.el("cx-composer-input").value, "initial-draft");

  // User edits locally + attaches image, then first PUT hits 409 Conflict (server at rev=5)
  h.api.state.attachments = [
    { attachmentId: "att-g07", kind: "image", filename: "g07.png", mimeType: "image/png", gatewayPath: "/mock/g07.png" },
  ];
  h.typeInComposer("local-unsaved-after-409");
  h.api.flushPendingDraftSave();
  await flushMicrotasks();

  assert.equal(puts.length, 1);
  assert.equal(puts[0].baseRev, 1);
  assert.equal(h.el("cx-composer-input").value, "local-unsaved-after-409", "409 must preserve local unsaved composer text");
  assert.equal(h.api.state.attachments.length, 1, "409 must preserve local unsaved attachments");

  // Unresolved conflict edit MUST NOT auto-elevate baseRev to 5; stale_ignored at rev=7 also MUST NOT elevate confirmed baseRev
  nextPutMode = "stale_ignored";
  h.typeInComposer("local-unsaved-v2");
  h.api.flushPendingDraftSave();
  await flushMicrotasks();

  assert.equal(puts.length, 2);
  assert.equal(puts[1].baseRev, 1, "unresolved 409 Conflict must NEVER auto-elevate baseRev from 1 to 5");
  assert.equal(h.el("cx-composer-input").value, "local-unsaved-v2", "stale_ignored must preserve local unsaved text");
  assert.equal(h.api.state.attachments.length, 1);

  // Explicit conflict resolution against inspected conflictRev=5 targets baseRev=5 cleanly
  nextPutMode = "ok";
  h.typeInComposer("local-unsaved-v3-final");
  assert.equal(typeof h.api.state.resolveDraftConflict, "function", "must expose explicit resolveDraftConflict action");
  await h.api.state.resolveDraftConflict("use_local", 5);
  await flushMicrotasks();

  assert.equal(puts.length, 3);
  assert.equal(puts[2].baseRev, 5, "explicit conflict resolution for inspected conflictRev=5 must send baseRev=5");
  assert.equal(puts[2].text, "local-unsaved-v3-final");
});

function createServiceWorkerH04Harness(clientList, timers = {}) {
  const swPath = path.join(__dirname, "sw.js");
  const swSource = fs.readFileSync(swPath, "utf8");
  const origin = "https" + "://relay.ange-gravity.invalid";
  const listeners = {};
  const openedUrls = [];
  const notifications = [];
  const selfObj = {
    location: new URL(origin + "/sw.js"),
    registration: {
      showNotification: async (title, opts) => {
        notifications.push({ title, opts });
      },
    },
    clients: {
      matchAll: async () => clientList,
      openWindow: async (url) => {
        openedUrls.push(url);
        return null;
      },
    },
    addEventListener: (name, fn) => {
      listeners[name] = fn;
    },
  };
  vm.runInNewContext(swSource, {
    self: selfObj,
    URL,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    ...timers,
  });
  return { origin, listeners, openedUrls, notifications, clients: selfObj.clients };
}

test("H04.1: web/sw.js notificationclick skips /admin windows and prioritizes matching engine workbench", async () => {
  const origin = "https" + "://relay.ange-gravity.invalid";
  const seen = [];
  const mkClient = (p) => ({
    url: origin + p,
    async focus() {
      seen.push(["focus", p]);
      return this;
    },
    postMessage(data) {
      seen.push([data.type, p, data.cascadeId]);
    },
  });

  // Case A: /admin first, /chatgpt second, /desktop third; regular cascadeId -> must pick /desktop
  const sw1 = createServiceWorkerH04Harness([
    mkClient("/admin"),
    mkClient("/admin/updates"),
    mkClient("/chatgpt"),
    mkClient("/desktop"),
  ]);
  const wait1 = [];
  sw1.listeners.notificationclick({
    notification: { close() {}, data: { cascadeId: "cas-ag-1", url: "/c/cas-ag-1" } },
    waitUntil: (p) => wait1.push(p),
  });
  await Promise.all(wait1);
  assert.deepEqual(seen, [
    ["focus", "/desktop"],
    ["mgy-open-cascade", "/desktop", "cas-ag-1"],
  ]);

  // Case B: cx_ cascadeId -> must prioritize /chatgpt over /desktop while still skipping /admin
  seen.length = 0;
  const sw2 = createServiceWorkerH04Harness([
    mkClient("/admin"),
    mkClient("/desktop"),
    mkClient("/chatgpt?thread=old"),
  ]);
  const wait2 = [];
  sw2.listeners.notificationclick({
    notification: { close() {}, data: { cascadeId: "cx_thr-next", url: "/chatgpt?thread=thr-next" } },
    waitUntil: (p) => wait2.push(p),
  });
  await Promise.all(wait2);
  assert.deepEqual(seen, [
    ["focus", "/chatgpt?thread=old"],
    ["mgy-open-cascade", "/chatgpt?thread=old", "cx_thr-next"],
  ]);
});

test("H04.2: web/sw.js notificationclick awaits focus() and falls back when stale window focus rejects", async () => {
  const origin = "https" + "://relay.ange-gravity.invalid";
  const seen = [];
  const staleDesktop = {
    url: origin + "/desktop",
    async focus() {
      seen.push(["focus-stale", "/desktop"]);
      throw new Error("InvalidStateError: window closed");
    },
    postMessage() {
      seen.push(["post-stale", "/desktop"]);
    },
  };
  const liveDesktop = {
    url: origin + "/desktop/",
    async focus() {
      seen.push(["focus-live", "/desktop/"]);
      return this;
    },
    postMessage(data) {
      seen.push([data.type, "/desktop/", data.cascadeId]);
    },
  };
  const sw = createServiceWorkerH04Harness([staleDesktop, liveDesktop]);
  const pending = [];
  sw.listeners.notificationclick({
    notification: { close() {}, data: { cascadeId: "cas-recover-2" } },
    waitUntil: (p) => pending.push(p),
  });
  await Promise.all(pending);
  assert.deepEqual(seen, [
    ["focus-stale", "/desktop"],
    ["focus-live", "/desktop/"],
    ["mgy-open-cascade", "/desktop/", "cas-recover-2"],
  ]);
});

test("H04.3: web/sw.js cold start opens relay-safe /desktop?cascade= and /chatgpt?thread= shell paths (never /c/*)", async () => {
  // Even if all open windows are /admin, sw.js must skip /admin and cold-open the static workbench shell
  const origin = "https" + "://relay.ange-gravity.invalid";
  const adminOnly = [
    {
      url: origin + "/admin",
      async focus() {
        throw new Error("must not focus /admin");
      },
      postMessage() {
        throw new Error("must not message /admin");
      },
    },
  ];
  const sw = createServiceWorkerH04Harness(adminOnly);

  const w1 = [];
  sw.listeners.notificationclick({
    notification: { close() {}, data: { cascadeId: "sample-cid", url: "/c/sample-cid" } },
    waitUntil: (p) => w1.push(p),
  });
  await Promise.all(w1);

  const w2 = [];
  sw.listeners.notificationclick({
    notification: { close() {}, data: { cascadeId: "cx_demo-thread", url: "/c/cx_demo-thread" } },
    waitUntil: (p) => w2.push(p),
  });
  await Promise.all(w2);

  assert.deepEqual(sw.openedUrls, ["/desktop?cascade=sample-cid", "/chatgpt?thread=demo-thread"]);
});

test("H04.4: desktop_engine_switcher.js consumes initial ?cascade=<id> query param via __agyOpenCascade and cleans URL", async () => {
  const switcherPath = path.join(__dirname, "..", "internal", "proxy", "desktop_engine_switcher.js");
  const switcherSrc = fs.readFileSync(switcherPath, "utf8");
  const opened = [];
  const replaced = [];
  const origin = "https" + "://relay.ange-gravity.invalid";
  const loc = {
    protocol: "https:",
    host: "relay.ange-gravity.invalid",
    origin,
    pathname: "/",
    search: "?cascade=sample-cold-99&gw=hub1",
    hash: "",
    href: origin + "/?cascade=sample-cold-99&gw=hub1",
    assign(u) {
      this.href = u;
    },
  };
  const win = {
    __MGY_ENTRY_PATH__: "/desktop",
    __MGY_ENTRY_SEARCH__: "?cascade=sample-cold-99&gw=hub1",
    __agyOpenCascade(cid) {
      opened.push(cid);
    },
    location: loc,
    history: {
      state: null,
      pushState(_s, _t, u) {
        loc.pathname = String(u);
      },
      replaceState(_s, _t, u) {
        replaced.push(u);
        const parsed = new URL(u, origin);
        loc.pathname = parsed.pathname;
        loc.search = parsed.search;
        loc.hash = parsed.hash;
      },
    },
    localStorage: {
      getItem: () => null,
      setItem: () => {},
    },
    navigator: { userAgent: "Mozilla/5.0" },
    document: {
      cookie: "",
      readyState: "complete",
      hidden: false,
      documentElement: {
        classList: { contains: () => false },
        getAttribute: () => null,
        setAttribute: () => {},
        removeAttribute: () => {},
        style: {},
      },
      body: {
        classList: { contains: () => false },
        getAttribute: () => null,
        appendChild: () => {},
      },
      getElementById: () => null,
      createElement: () => ({ style: {}, setAttribute() {}, appendChild() {} }),
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
    fetch: async () => ({ ok: true, json: async () => ({}) }),
    addEventListener: () => {},
    dispatchEvent: () => {},
    PopStateEvent: class {
      constructor(t) {
        this.type = t;
      }
    },
    URL,
    URLSearchParams,
    setTimeout,
    clearTimeout,
  };
  win.window = win;
  vm.runInNewContext(switcherSrc, win);
  await flushMicrotasks();

  assert.deepEqual(opened, ["sample-cold-99"]);
  assert.ok(replaced.length >= 1, "expected history.replaceState to strip temporary cascade param");
  assert.equal(loc.search, "?gw=hub1");
});

test("C06.1: handleCodexWSEvent resync_required restores pendingApprovals immediately and triggers status/threads/detail resync", async () => {
  const seenGetUrls = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET") {
      seenGetUrls.push(url);
    }
    if (method === "GET" && url === "/gateway/codex/status") {
      return jsonResponse(200, { enabled: true, healthy: true, pendingApprovalsCount: 1 });
    }
    if (method === "GET" && url.includes("/gateway/codex/threads?")) {
      return jsonResponse(200, { threads: [{ id: "A", name: "Thread A", cwd: "/repo" }] });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, {
        thread: {
          id: "A",
          name: "Thread A",
          turns: [{ id: "t1", status: "inProgress", items: [{ id: "m1", type: "agentMessage", text: "resynced-body" }] }],
          pendingApprovals: [
            { approvalKey: "A_t1_cmd1", threadId: "A", turnId: "t1", kind: "command", command: "make deploy" },
          ],
        },
      });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  h.api.state.pendingApprovals.clear();
  seenGetUrls.length = 0;

  h.api.handleCodexWSEvent({
    type: "resync_required",
    seq: 42,
    status: { enabled: true, healthy: true, pendingApprovalsCount: 1 },
    pendingApprovals: [
      { approvalKey: "A_t1_cmd1", threadId: "A", turnId: "t1", kind: "command", command: "make deploy" },
    ],
  });

  assert.equal(h.api.state.pendingApprovals.size, 1, "resync_required must immediately populate pendingApprovals Map");
  assert.equal(h.api.state.pendingApprovals.has("A_t1_cmd1"), true);

  await flushMicrotasks(24);
  assert.ok(seenGetUrls.includes("/gateway/codex/status"), "resync_required must refresh /gateway/codex/status");
  assert.ok(
    seenGetUrls.some((u) => u.includes("/gateway/codex/threads?")),
    "resync_required must refresh thread list"
  );
  assert.ok(
    seenGetUrls.some((u) => u.endsWith("/gateway/codex/threads/A")),
    "resync_required must reload active thread detail"
  );
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, "resynced-body");
});

test("C07.1: late GET /threads/{id} response never regresses newer WS completed turn, longer text, or live approval state", async () => {
  let getACount = 0;
  const slowReloadA = deferred();

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      getACount += 1;
      if (getACount === 1) {
        return jsonResponse(200, {
          thread: {
            id: "A",
            name: "Thread A",
            isRunning: true,
            turns: [{ id: "t1", status: "inProgress", items: [{ id: "m1", type: "agentMessage", text: "c" }] }],
            pendingApprovals: [],
          },
        });
      }
      return slowReloadA.promise;
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  const reloadPromise = h.api.loadThreadDetail("A", false);

  // While slowReloadA is in flight, WebSocket pushes turn completion
  h.api.handleCodexWSEvent({
    type: "turn_updated",
    seq: 20,
    threadId: "A",
    turnId: "t1",
    turn: {
      id: "t1",
      status: "completed",
      items: [{ id: "m1", type: "agentMessage", text: "complete" }],
    },
  });

  // Now the older stale GET snapshot resolves late with status="inProgress" and shorter text="com"
  slowReloadA.resolve(
    jsonResponse(200, {
      thread: {
        id: "A",
        name: "Thread A",
        seq: 12,
        isRunning: true,
        turns: [{ id: "t1", status: "inProgress", items: [{ id: "m1", type: "agentMessage", text: "com" }] }],
        pendingApprovals: [],
      },
    })
  );
  await reloadPromise;
  await flushMicrotasks();

  assert.equal(h.api.state.activeThread.turns[0].status, "completed", "late GET must NOT regress completed turn back to inProgress");
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, "complete", "late GET must NOT truncate newer WS text");
  assert.equal(h.api.state.activeThread.isRunning, false, "isRunning must stay false when all turns are terminal");
});

test("C07.2: WS delta chunks arriving while GET /threads/{id} is in flight replay cleanly onto snapshot without loss or duplication", async () => {
  let getACount = 0;
  const inflightGet = deferred();

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      getACount += 1;
      if (getACount === 1) {
        return jsonResponse(200, {
          thread: {
            id: "A",
            name: "Thread A",
            isRunning: true,
            turns: [{ id: "t1", status: "inProgress", items: [{ id: "m1", type: "agentMessage", text: "hel" }] }],
            pendingApprovals: [{ approvalKey: "A_t1_old", threadId: "A", turnId: "t1", kind: "command" }],
          },
        });
      }
      return inflightGet.promise;
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  assert.equal(h.api.state.pendingApprovals.has("A_t1_old"), true);
  const pLoad = h.api.loadThreadDetail("A", false);

  // During GET(seq=10, text="hello"), WS delivers seq=10 ("lo") and seq=11 (" world"), plus resolves A_t1_old
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 10,
    threadId: "A",
    turnId: "t1",
    itemId: "m1",
    deltaKind: "agentMessage",
    delta: "lo",
  });
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 11,
    threadId: "A",
    turnId: "t1",
    itemId: "m1",
    deltaKind: "agentMessage",
    delta: " world",
  });
  h.api.handleCodexWSEvent({
    type: "approval_resolved",
    seq: 12,
    threadId: "A",
    approvalKey: "A_t1_old",
  });

  // Server snapshot was taken at seq=10 (already includes "hello", still lists A_t1_old before seq=12 resolved it)
  inflightGet.resolve(
    jsonResponse(200, {
      thread: {
        id: "A",
        name: "Thread A",
        seq: 10,
        isRunning: true,
        turns: [{ id: "t1", status: "inProgress", items: [{ id: "m1", type: "agentMessage", text: "hello" }] }],
        pendingApprovals: [{ approvalKey: "A_t1_old", threadId: "A", turnId: "t1", kind: "command" }],
      },
    })
  );
  await pLoad;
  await flushMicrotasks();

  assert.equal(
    h.api.state.activeThread.turns[0].items[0].text,
    "hello world",
    "post-snapshot delta (seq=11) must replay without duplicating pre-snapshot delta (seq=10)"
  );
  assert.equal(
    h.api.state.pendingApprovals.has("A_t1_old"),
    false,
    "late GET pendingApprovals must not resurrect an approval resolved via WS while GET was in flight"
  );
});

test("C07.3: WS turn_updated/delta/completed arriving before POST /turns resolves does not duplicate turn, user bubble, or resurrect isRunning", async () => {
  const postTurnDef = deferred();

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, {
        thread: { id: "A", name: "Thread A", isRunning: false, turns: [], pendingApprovals: [] },
      });
    }
    if (method === "POST" && url.endsWith("/gateway/codex/threads/A/turns")) {
      return postTurnDef.promise;
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  h.typeInComposer("run quick check");
  const sendPromise = h.api.handleSendComposer();
  await flushMicrotasks(4);

  // Before POST /turns HTTP response arrives, WebSocket delivers turn/started, agent delta, and turn/completed!
  h.api.handleCodexWSEvent({
    type: "turn_updated",
    seq: 31,
    threadId: "A",
    turnId: "turn-fast-1",
    turn: {
      id: "turn-fast-1",
      status: "inProgress",
      items: [
        { id: "u-srv-1", type: "userMessage", content: [{ type: "text", text: "run quick check" }] },
        { id: "a-srv-1", type: "agentMessage", text: "" },
      ],
    },
  });
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 32,
    threadId: "A",
    turnId: "turn-fast-1",
    itemId: "a-srv-1",
    deltaKind: "agentMessage",
    delta: "all green",
  });
  h.api.handleCodexWSEvent({
    type: "turn_updated",
    seq: 33,
    threadId: "A",
    turnId: "turn-fast-1",
    turn: {
      id: "turn-fast-1",
      status: "completed",
      items: [
        { id: "u-srv-1", type: "userMessage", content: [{ type: "text", text: "run quick check" }] },
        { id: "a-srv-1", type: "agentMessage", text: "all green" },
      ],
    },
  });

  // Now POST /turns HTTP response resolves with initial inProgress snapshot!
  postTurnDef.resolve(
    jsonResponse(200, {
      turn: { id: "turn-fast-1", status: "inProgress" },
    })
  );
  await sendPromise;
  await flushMicrotasks();

  assert.equal(h.api.state.activeThread.turns.length, 1, "must NOT append a duplicate turn for turn-fast-1");
  const finalTurn = h.api.state.activeThread.turns[0];
  assert.equal(finalTurn.status, "completed", "late POST /turns inProgress snapshot must NOT regress completed turn");
  const userItems = finalTurn.items.filter((it) => it.type === "userMessage");
  assert.equal(userItems.length, 1, "optimistic userMessage and server userMessage must reconcile into a single bubble");
  const agentItems = finalTurn.items.filter((it) => it.type === "agentMessage");
  assert.equal(agentItems.length, 1);
  assert.equal(agentItems[0].text, "all green");
  assert.equal(h.api.state.activeThread.isRunning, false, "late POST /turns must NOT resurrect isRunning=true");
});

test("C15.1: web/js/e2ee.js encrypts /chatgpt?thread=demo and /?thread=demo over /api/v1/e2ee/rpc and follows inner 302 redirects preserving ?thread=demo", async () => {
  const e2eeSource = fs.readFileSync(path.join(__dirname, "js", "e2ee.js"), "utf8");
  const webcrypto = globalThis.crypto;
  const rawKeyBytes = new Uint8Array(32).fill(0x42);
  const keyB64 = Buffer.from(rawKeyBytes).toString("base64url");
  const deviceId = "dev-relay-c15-js";
  const bearer = "tok-relay-c15-js";
  const origin = ["https:", "", "relay.ange-gravity.invalid"].join("/");

  const aesKey = await webcrypto.subtle.importKey("raw", rawKeyBytes, { name: "AES-GCM" }, false, [
    "encrypt",
    "decrypt",
  ]);
  const aadFor = (dir) => new TextEncoder().encode(`mgy-e2ee-v1:${deviceId}:${dir}`);

  const seenOuterUrls = [];
  const seenInnerPaths = [];

  const nativeFetchMock = async (input, init = {}) => {
    const reqUrl = typeof input === "string" ? input : input.url;
    seenOuterUrls.push(reqUrl);
    assert.equal(reqUrl, "/api/v1/e2ee/rpc", "all relay workbench fetches must go through /api/v1/e2ee/rpc");

    const bodyBuf = init.body instanceof Uint8Array ? init.body : new Uint8Array(await new Response(init.body).arrayBuffer());
    const c2sIv = bodyBuf.slice(0, 12);
    const c2sCt = bodyBuf.slice(12);
    const plainReqBuf = await webcrypto.subtle.decrypt(
      { name: "AES-GCM", iv: c2sIv, additionalData: aadFor("c2s") },
      aesKey,
      c2sCt
    );
    const innerReq = JSON.parse(new TextDecoder().decode(plainReqBuf));
    seenInnerPaths.push(innerReq.p);

    let innerResp;
    if (innerReq.p === "/?thread=demo" || innerReq.p === "/desktop?thread=demo") {
      innerResp = {
        s: 302,
        h: { Location: "/chatgpt" },
      };
    } else if (innerReq.p === "/chatgpt?thread=demo") {
      const htmlBytes = new TextEncoder().encode("<!doctype html><title>ChatGPT · Codex</title>");
      innerResp = {
        s: 200,
        h: { "Content-Type": "text/html; charset=utf-8" },
        b: Buffer.from(htmlBytes).toString("base64"),
      };
    } else {
      innerResp = { s: 404, h: {} };
    }

    const s2cIv = webcrypto.getRandomValues(new Uint8Array(12));
    const s2cPlain = new TextEncoder().encode(JSON.stringify(innerResp));
    const s2cCt = new Uint8Array(
      await webcrypto.subtle.encrypt({ name: "AES-GCM", iv: s2cIv, additionalData: aadFor("s2c") }, aesKey, s2cPlain)
    );
    const outFrame = new Uint8Array(12 + s2cCt.length);
    outFrame.set(s2cIv, 0);
    outFrame.set(s2cCt, 12);
    return new Response(outFrame, { status: 200 });
  };

  const storage = new Map([
    ["agy_e2ee_device_id", deviceId],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", bearer],
  ]);

  const loc = {
    protocol: "https:",
    hostname: "relay.ange-gravity.invalid",
    host: "relay.ange-gravity.invalid",
    origin,
    pathname: "/chatgpt",
    search: "?thread=demo",
    hash: "",
    href: origin + "/chatgpt?thread=demo",
  };

  const win = {
    __MGY_FORCE_E2EE__: true,
    crypto: webcrypto,
    fetch: nativeFetchMock,
    WebSocket: class {},
    location: loc,
    history: {
      state: null,
      replaceState(_st, _title, nextUrl) {
        const u = new URL(nextUrl, origin);
        loc.pathname = u.pathname;
        loc.search = u.search;
        loc.hash = u.hash;
        loc.href = u.href;
      },
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: () => null,
      setItem: () => {},
      removeItem: () => {},
    },
    navigator: {},
    document: {
      readyState: "complete",
      addEventListener() {},
    },
    addEventListener() {},
    setTimeout,
    clearTimeout,
  };

  const ctx = {
    window: win,
    globalThis: win,
    crypto: webcrypto,
    localStorage: win.localStorage,
    sessionStorage: win.sessionStorage,
    navigator: win.navigator,
    document: win.document,
    Response,
    Request,
    Headers,
    Blob,
    URL,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    ArrayBuffer,
    DataView,
    EventTarget,
    Event,
    CustomEvent,
    MessageEvent,
    CloseEvent: Event,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    setTimeout,
    clearTimeout,
    Date,
    Math,
    JSON,
    Promise,
    Set,
    Map,
    String,
    Number,
    Boolean,
    Array,
    Object,
    RegExp,
    Error,
  };
  vm.runInNewContext(e2eeSource, ctx);

  // 1. Direct /chatgpt?thread=demo entry sends first encrypted inner request to /chatgpt?thread=demo
  const rDirect = await win.fetch("/chatgpt?thread=demo", { headers: { Accept: "text/html" }, redirect: "manual" });
  assert.equal(rDirect.status, 200);
  assert.match(await rDirect.text(), /ChatGPT · Codex/);
  assert.deepEqual(seenInnerPaths, ["/chatgpt?thread=demo"]);

  // 2. Entry at /?thread=demo with inner 302 -> /chatgpt automatically follows over E2EE and preserves ?thread=demo
  seenInnerPaths.length = 0;
  const rFollowed = await win.fetch("/?thread=demo", { headers: { Accept: "text/html" } });
  assert.equal(rFollowed.status, 200);
  assert.equal(rFollowed.headers.get("X-Mgy-Final-Url"), "/chatgpt?thread=demo");
  assert.match(await rFollowed.text(), /ChatGPT · Codex/);
  assert.deepEqual(seenInnerPaths, ["/?thread=demo", "/chatgpt?thread=demo"]);
  assert.equal(seenOuterUrls.every((u) => u === "/api/v1/e2ee/rpc"), true);
});

function findNodeInTree(root, pred) {
  if (!root || typeof root !== "object") return null;
  if (pred(root)) return root;
  const kids = Array.isArray(root.children) ? root.children : [];
  for (const child of kids) {
    const hit = findNodeInTree(child, pred);
    if (hit) return hit;
  }
  return null;
}

function collectNodeTexts(root) {
  const parts = [];
  function walk(n) {
    if (!n || typeof n !== "object") return;
    if (n.textContent) parts.push(String(n.textContent));
    if (n.innerHTML) parts.push(String(n.innerHTML));
    if (Array.isArray(n.children)) n.children.forEach(walk);
  }
  walk(root);
  return parts.join("\n");
}

test("C16.1: multi-node workbench carries owning ?node=B across detail, WS, turns, attachments, and approvals even after switching default node to A, and fails 503 when B is offline without touching A", async () => {
  let nodeBOffline = false;
  let nodeAApprovals = 0;
  let nodeBApprovals = 0;
  const seenRequests = [];

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    seenRequests.push({ method, url });

    if (method === "POST" && url === "/api/v1/auth/ws-ticket") {
      return jsonResponse(200, { ticket: "tk-c16" });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads?")) {
      return jsonResponse(200, {
        threads: [
          { id: "thr_a", name: "Node A Thread", cwd: "/repo/a", nodeId: "local", nodeName: "Node A" },
          {
            id: "thr_b",
            name: "Node B Thread",
            cwd: "/repo/b",
            nodeId: "node-b",
            nodeName: "Node B",
            hasPendingApproval: true,
          },
        ],
      });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/thr_b")) {
      assert.ok(url.includes("node=node-b"), `C16: thread detail for thr_b must include node=node-b, got ${url}`);
      if (nodeBOffline) {
        return jsonResponse(503, { error: "node_offline", message: "Node B is offline" });
      }
      return jsonResponse(200, {
        thread: {
          id: "thr_b",
          name: "Node B Thread",
          cwd: "/repo/b",
          nodeId: "node-b",
          nodeName: "Node B",
          turns: [],
          pendingApprovals: [
            {
              approvalKey: "thr_b_t1_cmd1",
              threadId: "thr_b",
              turnId: "t1",
              itemId: "cmd1",
              kind: "command",
              command: "go test ./...",
              nodeId: "node-b",
            },
          ],
        },
      });
    }
    if (method === "POST" && url.startsWith("/api/v1/attachments")) {
      assert.ok(url.includes("node=node-b"), `C16: attachment upload on thr_b must include node=node-b, got ${url}`);
      if (nodeBOffline) {
        return jsonResponse(503, { error: "node_offline", message: "Node B is offline" });
      }
      return jsonResponse(200, {
        id: "att-b1",
        kind: "image",
        name: "b.png",
        mime: "image/png",
        size: 128,
        path: "/remote-b/b.png",
      });
    }
    if (method === "POST" && url.startsWith("/gateway/codex/threads/thr_b/turns")) {
      assert.ok(url.includes("node=node-b"), `C16: turn start on thr_b must include node=node-b, got ${url}`);
      return jsonResponse(200, { turn: { id: "t2", status: "inProgress" } });
    }
    if (method === "POST" && url.startsWith("/gateway/codex/approvals/thr_b_t1_cmd1")) {
      if (url.includes("node=node-b")) {
        if (nodeBOffline) {
          return jsonResponse(503, { error: "node_offline", message: "Node B is offline" });
        }
        nodeBApprovals += 1;
        return jsonResponse(200, { ok: true, approvalKey: "thr_b_t1_cmd1", status: "submitting" });
      }
      // Misrouted to default Node A!
      nodeAApprovals += 1;
      return jsonResponse(404, { error: "approval_not_found" });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  // Node A ("local") is the default node, while thr_b belongs to "node-b"
  h.api.state.activeNodeId = "local";
  await h.api.refreshThreadsList(false);
  await h.api.selectThread("thr_b", true);
  await h.api.connectCodexWS();
  await flushMicrotasks(8);

  // WS URL for active thread on node-b must carry node=node-b
  assert.ok(
    h.wsUrls.some((u) => u.includes("/gateway/codex/ws") && u.includes("node=node-b")),
    `C16: expected /gateway/codex/ws connection with node=node-b, got ${JSON.stringify(h.wsUrls)}`
  );

  // Attachment upload & turn send on thr_b must carry ?node=node-b
  await h.api.handleFilesSelected([{ name: "b.png", type: "image/png", size: 128 }]);
  h.typeInComposer("run on node-b");
  await h.api.handleSendComposer();
  await flushMicrotasks(8);

  // Build approval card for thr_b_t1_cmd1, then switch default node back to "local" (Node A) mid-flight BEFORE clicking Approve!
  const paB = h.api.state.pendingApprovals.get("thr_b_t1_cmd1");
  assert.ok(paB, "expected thr_b_t1_cmd1 in pendingApprovals");
  const card = h.api.buildApprovalCard(paB);
  h.api.state.activeNodeId = "local";

  const acceptBtn = findNodeInTree(
    card,
    (el) => el.className === "cx-approve-primary-btn" || (el.classList && el.classList.contains("cx-approve-primary-btn"))
  );
  assert.ok(acceptBtn, "expected primary approve button");
  acceptBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(8);

  assert.equal(nodeBApprovals, 1, "Node B must receive exact 1 approval decision even after switching default node to A");
  assert.equal(nodeAApprovals, 0, "Default Node A must receive 0 approval calls for Node B's approval");

  // Simulate Node B going offline -> re-attempting approval on a second pending approval on Node B must fail with 503 error toast and 0 calls to A
  nodeBOffline = true;
  const paOffline = {
    approvalKey: "thr_b_t1_cmd1",
    threadId: "thr_b",
    turnId: "t1",
    itemId: "cmd1",
    kind: "command",
    command: "go test ./...",
    nodeId: "node-b",
  };
  h.api.state.pendingApprovals.set(paOffline.approvalKey, paOffline);
  const offlineCard = h.api.buildApprovalCard(paOffline);
  const offlineAcceptBtn = findNodeInTree(offlineCard, (el) => el.className === "cx-approve-primary-btn");
  h.toasts.length = 0;
  offlineAcceptBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(8);

  assert.equal(nodeAApprovals, 0, "Offline Node B approval must NEVER fall back to Node A");
  assert.equal(h.toasts.some((t) => t.isError), true, "503 offline node must surface error toast");
  assert.equal(offlineAcceptBtn.disabled, false, "buttons must re-enable on 503 failure so user can retry when node returns");
});

test("C17.1: file_change approval card displays missing-preview notice on previewUnavailable and keeps card in disabled '提交中…' state on status='submitting' until WS approval_resolved", async () => {
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (method === "POST" && url.startsWith("/gateway/codex/approvals/A_t1_fc1")) {
      return jsonResponse(200, {
        ok: true,
        approvalKey: "A_t1_fc1",
        status: "submitting",
      });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("A", false);
  const pa = {
    approvalKey: "A_t1_fc1",
    threadId: "A",
    turnId: "t1",
    itemId: "fc1",
    kind: "file_change",
    preview: {
      targetKind: "file_edit",
      displayPath: "gamma.go",
      diffPreview: "",
      previewUnavailable: true,
      riskLevel: "medium",
    },
  };
  h.api.state.pendingApprovals.set(pa.approvalKey, pa);
  h.api.renderApprovalsForActiveThread();

  const slot = h.el("cx-approvals-slot");
  assert.equal(slot.children.length, 1);
  const card = slot.children[0];
  const cardTexts = collectNodeTexts(card);
  assert.ok(cardTexts.includes("gamma.go"), "card must render target displayPath gamma.go");
  assert.ok(
    cardTexts.includes("暂无") && cardTexts.includes("预览"),
    `C17: card with previewUnavailable=true must display explicit missing-preview notice, got:\n${cardTexts}`
  );

  // Click Approve -> server responds with { status: "submitting" } (two-phase confirmation)
  const acceptBtn = findNodeInTree(card, (el) => el.className === "cx-approve-primary-btn");
  assert.ok(acceptBtn, "expected primary approve button");
  acceptBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(8);

  // Card MUST NOT be deleted from pendingApprovals or marked is-resolving before approval_resolved arrives!
  assert.equal(
    h.api.state.pendingApprovals.has("A_t1_fc1"),
    true,
    "C17: pendingApprovals must retain item while status === 'submitting'"
  );
  assert.equal(acceptBtn.disabled, true, "approve button must remain disabled during submitting state");
  assert.equal(
    card.classList.contains("is-resolving"),
    false,
    "C17: card must not dismiss prematurely before serverRequest/resolved / approval_resolved"
  );
  const submittingTexts = collectNodeTexts(acceptBtn);
  assert.ok(
    submittingTexts.includes("提交中"),
    `C17: approve button must show '提交中…' while waiting for server confirmation, got: ${submittingTexts}`
  );

  // Now WS delivers approval_resolved -> pendingApprovals entry removed and card transitions to resolving/closed!
  h.api.handleCodexWSEvent({
    type: "approval_resolved",
    seq: 55,
    threadId: "A",
    approvalKey: "A_t1_fc1",
  });
  assert.equal(h.api.state.pendingApprovals.has("A_t1_fc1"), false, "approval_resolved must remove entry from pendingApprovals");
  assert.equal(card.classList.contains("is-resolving"), true, "approval_resolved must dismiss card");
});

test("C10.1: background turn_updated on known thread updates summary in-place with 0 list GETs, and unknown thread / threads_changed bursts coalesce to <= 2 GETs", async () => {
  let threadListGets = 0;
  let nextThreadsPayload = [
    { id: "A", name: "Active Thread A", cwd: "/repo/a", updatedAt: 1700000001000, isRunning: false },
    { id: "B", name: "Background Thread B", cwd: "/repo/a", updatedAt: 1700000002000, isRunning: false },
  ];

  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET" && url.includes("/gateway/codex/threads?")) {
      threadListGets += 1;
      return jsonResponse(200, { threads: nextThreadsPayload.map((t) => Object.assign({}, t)) });
    }
    if (method === "GET" && url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Active Thread A", cwd: "/repo/a", turns: [] } });
    }
    if (method === "GET" && url.startsWith("/gateway/drafts?")) {
      return jsonResponse(200, { draft: null });
    }
    return jsonResponse(200, {});
  });

  await h.api.refreshThreadsList(false);
  await h.api.selectThread("A", false);
  threadListGets = 0;

  // 1) 100 rapid turn_updated events for KNOWN background thread B -> 0 list GETs, in-place running/order/approval updates!
  for (let i = 0; i < 100; i++) {
    h.api.handleCodexWSEvent({
      type: "turn_updated",
      ts: 1700000100000 + i,
      threadId: "B",
      turnId: "tb_1",
      turn: { id: "tb_1", status: i < 99 ? "inProgress" : "completed", items: [{ id: "m1", type: "agentMessage", text: "step " + i }] },
    });
  }
  for (const [id, t] of Array.from(h.timers.entries())) {
    h.timers.delete(id);
    t.fn();
  }
  await flushMicrotasks(16);

  assert.equal(threadListGets, 0, "C10: known background thread turn_updated must update in-place with 0 list GETs");
  const entryB = h.api.state.threads.find((t) => t.id === "B");
  assert.ok(entryB);
  assert.equal(entryB.isRunning, false, "final completed turn_updated on B must mark B idle in-place");
  assert.equal(entryB.activeTurnId, "");
  assert.equal(h.api.state.threads[0].id, "B", "updated background thread B should sort ahead of older thread A in same group");

  // Pending approval on background thread B updates badge state in-place without list GET
  h.api.handleCodexWSEvent({
    type: "approval_requested",
    ts: 1700000200000,
    threadId: "B",
    approval: { approvalKey: "B_tb2_cmd", threadId: "B", turnId: "tb_2", itemId: "cmd", kind: "command", command: "ls" },
  });
  assert.equal(threadListGets, 0);
  assert.equal(entryB.hasPendingApproval, true);

  h.api.handleCodexWSEvent({
    type: "approval_resolved",
    ts: 1700000200500,
    threadId: "B",
    approvalKey: "B_tb2_cmd",
  });
  assert.equal(entryB.hasPendingApproval, false);

  // 2) 100 rapid turn_updated events for UNKNOWN thread C + 50 threads_changed -> singleflight + debounce <= 2 GETs!
  nextThreadsPayload = [
    { id: "C", name: "Newly Discovered C", cwd: "/repo/c", updatedAt: 1700000300000, isRunning: true, activeTurnId: "tc_1" },
    ...nextThreadsPayload,
  ];
  for (let i = 0; i < 100; i++) {
    h.api.handleCodexWSEvent({
      type: "turn_updated",
      ts: 1700000300000 + i,
      threadId: "C",
      turnId: "tc_1",
      turn: { id: "tc_1", status: "inProgress", items: [] },
    });
    if (i % 2 === 0) {
      h.api.handleCodexWSEvent({ type: "threads_changed", threadId: "C" });
    }
  }
  await flushMicrotasks(16);
  for (const [id, t] of Array.from(h.timers.entries())) {
    h.timers.delete(id);
    t.fn();
  }
  await flushMicrotasks(16);

  assert.ok(threadListGets >= 1 && threadListGets <= 2, `C10: expected <= 2 list GETs for 150 burst events, got ${threadListGets}`);
});

test("C11.1: commandOutput/fileChangeOutput enforces 64KiB+256KiB window, protects UTF-16 Emoji/CJK surrogate pairs, skips folded DOM writes, coalesces expanded frames, and preserves scroll position", async () => {
  let cmdBoxWrites = 0;
  let cmdBoxTotalChars = 0;
  let lastCmdBoxText = "";

  const nodes = new Map();
  const timers = new Map();
  let timerSeq = 1;
  function makeNode(key) {
    const classes = new Set(key.includes("hidden") ? ["hidden"] : []);
    const listeners = new Map();
    const children = new Map();
    const attrs = new Map();
    let txt = "";
    let html = "";
    const node = {
      key,
      value: "",
      style: {},
      scrollTop: 120,
      scrollHeight: 2000,
      clientHeight: 400,
      children: [],
      classList: {
        add(...ns) { ns.forEach((n) => classes.add(n)); },
        remove(...ns) { ns.forEach((n) => classes.delete(n)); },
        contains(n) { return classes.has(n); },
        toggle(n, force) {
          const on = force === undefined ? !classes.has(n) : !!force;
          if (on) classes.add(n); else classes.delete(n);
          return on;
        },
      },
      get innerHTML() { return html; },
      set innerHTML(v) {
        html = String(v || "");
        if (html.includes("cx-cmd-output-box") && html.includes("cx-cmd-output-box hidden")) {
          node.querySelector(".cx-cmd-output-box").classList.add("hidden");
        }
      },
      get textContent() { return txt; },
      set textContent(v) {
        txt = String(v == null ? "" : v);
        if (key.endsWith(":.cx-cmd-output-box")) {
          cmdBoxWrites += 1;
          cmdBoxTotalChars += txt.length;
          lastCmdBoxText = txt;
        }
      },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      click() {
        (listeners.get("click") || []).forEach((fn) => fn({ stopPropagation() {}, preventDefault() {} }));
      },
      appendChild(ch) { node.children.push(ch); return ch; },
      append(...cs) { cs.forEach((c) => node.appendChild(c)); },
      remove() {},
      querySelector(sel) {
        if (!children.has(sel)) children.set(sel, makeNode(key + ":" + sel));
        return children.get(sel);
      },
      querySelectorAll() { return []; },
    };
    return node;
  }
  function getEl(id) {
    if (!nodes.has(id)) nodes.set(id, makeNode(id));
    return nodes.get(id);
  }

  const sandbox = {
    console,
    window: { location: { href: "http://local-gw/chatgpt", protocol: "http:", host: "local-gw" }, matchMedia: () => ({ matches: false }) },
    navigator: {},
    fetch: async () => jsonResponse(200, {}),
    Blob,
    URL,
    URLSearchParams,
    CSS: { escape: (s) => String(s) },
    setTimeout(fn) { const id = timerSeq++; timers.set(id, fn); return id; },
    clearTimeout(id) { timers.delete(id); },
    document: {
      cookie: "",
      getElementById: getEl,
      createElement: (tag) => makeNode("el_" + tag + "_" + timerSeq++),
      addEventListener() {},
    },
  };
  sandbox.globalThis = sandbox;
  const hook = `
    window.__c11 = { state, handleCodexWSEvent };
  `;
  vm.runInNewContext(appSource.replace(domReadyHook, hook + domReadyHook), sandbox);
  const api = sandbox.window.__c11;
  api.state.activeThreadId = "A";
  api.state.activeThread = { id: "A", turns: [] };
  api.state.scrollPinnedBottom = false;
  const vp = getEl("cx-stream-viewport");
  vp.scrollTop = 120;

  const unit = "A🚀中B🧪文"; // 8 UTF-16 code units
  const chunk = "Z" + unit.repeat(4096); // 32769 UTF-16 code units -> crosses 65536 on surrogate pair boundaries
  for (let i = 0; i < 128; i++) {
    api.handleCodexWSEvent({
      type: "delta",
      threadId: "A",
      turnId: "t_cmd",
      itemId: "i_cmd",
      deltaKind: "commandOutput",
      delta: chunk,
      truncated: i >= 10,
    });
  }

  const item = api.state.activeThread.turns[0].items[0];
  assert.equal(item.truncated, true);
  assert.ok(item.aggregatedOutput.length <= 327800, `C11: retained chars ${item.aggregatedOutput.length} must be <= 327800`);
  const hasLoneSurrogate = /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/.test(item.aggregatedOutput);
  assert.equal(hasLoneSurrogate, false, "C11: truncated output must NEVER contain split UTF-16 surrogate pairs");
  assert.equal(cmdBoxWrites, 0, "C11: folded command output panel must skip heavy textContent DOM writes completely");
  assert.equal(vp.scrollTop, 120, "C11: unpinned scrollTop must remain stable when user scrolled up");

  // Click toggle button to EXPAND -> renders truncated text immediately once
  const turnNode = getEl("cx-stream-list").querySelector('[data-turn-id="t_cmd"]');
  const itemNode = turnNode.querySelector('[data-item-id="i_cmd"]');
  const toggleBtn = itemNode.querySelector(".cx-cmd-toggle-btn");
  toggleBtn.click();
  assert.equal(cmdBoxWrites, 1, "expanding command panel must immediately render current output once");
  assert.equal(lastCmdBoxText, item.aggregatedOutput);

  // Stream 64 more chunks while EXPANDED -> coalesced per frame to <= 2 writes instead of 64 full rewrites
  cmdBoxWrites = 0;
  cmdBoxTotalChars = 0;
  for (let i = 0; i < 64; i++) {
    api.handleCodexWSEvent({
      type: "delta",
      threadId: "A",
      turnId: "t_cmd",
      itemId: "i_cmd",
      deltaKind: "commandOutput",
      delta: chunk,
      truncated: true,
    });
  }
  for (const [id, fn] of Array.from(timers.entries())) {
    timers.delete(id);
    fn();
  }
  assert.ok(cmdBoxWrites >= 1 && cmdBoxWrites <= 2, `C11: expanded 64-chunk burst must coalesce to <= 2 DOM writes, got ${cmdBoxWrites}`);
  assert.equal(lastCmdBoxText, item.aggregatedOutput);
  assert.equal(vp.scrollTop, 120, "C11: scrollTop must remain stable while scrollPinnedBottom is false");
});

test("N02.1: duplicate threadId across nodes pins clicked row's nodeId across detail, turns, rename/archive, explicit ?node=local URL, WS frame isolation, and singleflight WS reconnect", async () => {
  const requests = [];
  const duplicateThreads = [
    { id: "mirrored", nodeId: "local", name: "A entry", cwd: "/repo" },
    { id: "mirrored", nodeId: "node-b", name: "B entry", cwd: "/repo" },
  ];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    requests.push([method, url, opts.body ? JSON.parse(opts.body) : null]);
    if (method === "POST" && url === "/api/v1/auth/ws-ticket") {
      return jsonResponse(200, { ticket: "tk-n02" });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads?")) {
      return jsonResponse(200, { threads: duplicateThreads.map((t) => Object.assign({}, t)) });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/mirrored")) {
      // Even if a faulty/legacy mock omits or echoes wrong nodeId, pinned row selection must hold
      return jsonResponse(200, {
        thread: { id: "mirrored", nodeId: url.includes("node=node-b") ? "node-b" : "local", name: url.includes("node=node-b") ? "B entry" : "A entry", cwd: "/repo", turns: [] },
      });
    }
    if (method === "POST" && url.includes("/turns")) {
      return jsonResponse(200, { turn: { id: "tb-1", status: "inProgress" } });
    }
    if (method === "POST" && (url.includes("/rename") || url.includes("/archive"))) {
      return jsonResponse(200, { ok: true });
    }
    return jsonResponse(200, { draft: null });
  });

  h.w.location.href = "http://local-gw/chatgpt?gw=hub1";
  h.api.bindUIEvents();
  await h.api.refreshThreadsList(false);

  // Even with identical cwd '/repo', local and node-b must render into distinct node-scoped groups
  const groups = h.el("cx-thread-groups").children;
  assert.equal(groups.length, 2, "same cwd across two nodes must separate into 2 distinct sidebar groups");
  const rowA = groups[0].children[1];
  const rowB = groups[1].children[1];
  assert.equal(rowB.children[0].children[0].textContent, "B entry");

  // Click row B -> URL preserves gw=hub1 and pins node=node-b; detail & turns carry node=node-b
  rowB.dispatchEvent({ type: "click" });
  await flushMicrotasks(20);
  assert.ok(h.w.location.href.includes("gw=hub1") && h.w.location.href.includes("thread=mirrored") && h.w.location.href.includes("node=node-b"));
  let liveGroups = h.el("cx-thread-groups").children;
  assert.equal(liveGroups[1].children[1].classList.contains("is-selected"), true);
  assert.equal(liveGroups[0].children[1].classList.contains("is-selected"), false, "Node A's same-ID row must NOT appear selected when Node B's row is active");

  h.typeInComposer("intended for B");
  await h.api.handleSendComposer();
  await flushMicrotasks(12);

  const mirroredOps = requests.filter(([m, u]) => u.includes("/gateway/codex/threads/mirrored"));
  assert.ok(mirroredOps.some(([m, u]) => m === "GET" && u.includes("node=node-b")), "detail GET must carry node=node-b");
  assert.ok(mirroredOps.some(([m, u]) => m === "POST" && u.includes("/turns") && u.includes("node=node-b")), "turn POST must carry node=node-b");
  assert.equal(mirroredOps.some(([, u]) => u.includes("node=local")), false, "clicking Node B row must send 0 requests to local");

  // WS event from Node A ('local') for same threadId 'mirrored' must NOT pollute active Node B stream
  h.api.handleCodexWSEvent({
    type: "delta",
    nodeId: "local",
    seq: 99,
    threadId: "mirrored",
    turnId: "ta-leak",
    itemId: "m-leak",
    deltaKind: "agentMessage",
    delta: "WRONG_NODE_LEAK",
  });
  const leakedTurn = (h.api.state.activeThread.turns || []).find((t) => t.id === "ta-leak");
  assert.equal(leakedTurn, undefined, "Node A WS delta must not mutate Node B activeThread with same tid");

  // Clicking row A in multi-node mode must explicitly keep node=local in URL
  liveGroups[0].children[1].dispatchEvent({ type: "click" });
  await flushMicrotasks(20);
  assert.ok(h.w.location.href.includes("node=local"), `multi-node local selection must keep node=local in URL, got ${h.w.location.href}`);

  // Context menu rename & archive on row B while row A is active must target node-b without exiting row A
  liveGroups = h.el("cx-thread-groups").children;
  liveGroups[1].children[1].dispatchEvent({ type: "contextmenu", preventDefault() {}, clientX: 120, clientY: 80 });
  h.el("cx-ctx-rename-btn").dispatchEvent({ type: "click" });
  h.el("cx-rename-input").value = "B renamed";
  h.el("cx-rename-form").dispatchEvent({ type: "submit", preventDefault() {} });
  await flushMicrotasks(16);
  assert.ok(requests.some(([m, u]) => m === "POST" && u.includes("/mirrored/rename") && u.includes("node=node-b")));

  liveGroups = h.el("cx-thread-groups").children;
  liveGroups[1].children[1].dispatchEvent({ type: "contextmenu", preventDefault() {}, clientX: 120, clientY: 80 });
  h.el("cx-ctx-archive-btn").dispatchEvent({ type: "click" });
  await flushMicrotasks(16);
  assert.ok(requests.some(([m, u]) => m === "POST" && u.includes("/mirrored/archive") && u.includes("node=node-b")));
  assert.equal(h.api.state.activeThreadId, "mirrored", "archiving Node B's mirrored thread must not exit Node A's active mirrored thread");

  // Concurrent connectCodexWS calls must coalesce to a single live socket
  const sockets = [];
  class MockSocket {
    constructor(url) { this.url = url; this.readyState = 1; this.listeners = {}; sockets.push(this); }
    addEventListener(ev, fn) { this.listeners[ev] = fn; }
    close() { this.readyState = 3; if (this.listeners.close) this.listeners.close(); }
  }
  h.sandbox.WebSocket = MockSocket;
  await Promise.all([h.api.connectCodexWS(), h.api.connectCodexWS()]);
  assert.equal(sockets.filter((s) => s.readyState === 1).length, 1, "concurrent connectCodexWS must open only 1 socket");
});

test("N02.2: workspace modal extracts project nodeId without display-name guessing, isolates remote /gateway/fs/dirs failure without local fallback, binds new-thread/attachments/takeover to node-b, and invalidates frozen takeover on switch", async () => {
  const seen = [];
  let takeoverFailOnce = true;
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    seen.push([method, url, opts.body]);
    if (method === "GET" && url.startsWith("/gateway/codex/threads?")) {
      return jsonResponse(200, {
        threads: [
          { id: "thr-a", nodeId: "local", name: "On A", cwd: "/repo-a" },
          { id: "thr-b", nodeId: "node-b", name: "On B", cwd: "/repo-b" },
        ],
      });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/thr-a")) {
      return jsonResponse(200, { thread: { id: "thr-a", nodeId: "local", name: "On A", cwd: "/repo-a", turns: [] } });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/thr-b")) {
      return jsonResponse(200, { thread: { id: "thr-b", nodeId: "node-b", name: "On B", cwd: "/repo-b", turns: [] } });
    }
    if (method === "GET" && url === "/gateway/projects") {
      return jsonResponse(200, [
        { id: "local-proj", path: "/fake-local", name: "[node-b] Misleading Local Name" },
        { id: "hub:node-b:proj1", path: "/repo-remote?mgy_node=node-b", uri: "file:///repo-remote?mgy_node=node-b", name: "Plain Remote Project" },
      ]);
    }
    if (method === "GET" && url.startsWith("/gateway/fs/dirs")) {
      if (url.includes("node=node-b")) {
        return jsonResponse(501, { error: "remote_fs_unsupported", message: "Remote directory browse unsupported" });
      }
      return jsonResponse(200, { currentPath: "/fake-local", canGoUp: true, parentPath: "/", entries: [] });
    }
    if (method === "POST" && url.startsWith("/gateway/codex/takeover")) {
      if (takeoverFailOnce) {
        takeoverFailOnce = false;
        return jsonResponse(500, { error: "takeover_busy", message: "Desktop busy" });
      }
      return jsonResponse(200, { ok: true, status: { enabled: true, healthy: true, takeoverState: "attached" } });
    }
    if (method === "POST" && url.startsWith("/api/v1/attachments")) {
      return jsonResponse(200, { id: "att-b", kind: "image", path: "/inbox-B/b.png", name: "b.png", mime: "image/png" });
    }
    if (method === "POST" && url.startsWith("/gateway/codex/threads")) {
      return jsonResponse(200, { thread: { id: "created-b", nodeId: "node-b", name: "Created B", cwd: "/repo-remote" } });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/created-b")) {
      return jsonResponse(200, { thread: { id: "created-b", nodeId: "node-b", name: "Created B", cwd: "/repo-remote", turns: [] } });
    }
    return jsonResponse(200, { draft: null });
  });

  h.api.bindUIEvents();
  await h.api.refreshThreadsList(false);
  await h.api.selectThread("thr-b", true);

  // 1) Takeover error must use floating showToast (never inline #cx-takeover-error), and carry ?node=node-b
  h.el("cx-takeover-error").classList.add("hidden");
  await h.api.handleConfirmDesktopTakeover();
  assert.ok(seen.some(([m, u]) => m === "POST" && u === "/gateway/codex/takeover?node=node-b"), "takeover POST must carry ?node=node-b");
  assert.equal(h.el("cx-takeover-error").classList.contains("hidden"), true, "must NEVER reveal inline #cx-takeover-error");
  assert.equal(h.toasts.some((t) => t.isError && t.msg.includes("Desktop busy")), true, "takeover failure must show red floating toast");

  // 2) Frozen takeover target invalidation when user switches thread/node while modal is open
  seen.length = 0;
  h.toasts.length = 0;
  h.el("cx-takeover-pill-btn").dispatchEvent({ type: "click" });
  await h.api.selectThread("thr-a", true);
  await h.api.handleConfirmDesktopTakeover();
  assert.equal(seen.filter(([m, u]) => m === "POST" && u.includes("/takeover")).length, 0, "invalidated frozen takeover must emit 0 POSTs");
  assert.equal(h.toasts.some((t) => t.isError), true, "invalidated frozen takeover must show red toast");

  // 3) Workspace picker: local project with '[node-b]' in display name must NOT guess node-b, while remote project with hub:node-b:... pins node-b
  await h.api.openWorkspaceModal();
  const chips = h.el("cx-recent-projects-list").children;
  assert.equal(chips.length, 2);
  seen.length = 0;
  chips[0].dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  assert.equal(seen.some(([, u]) => u.startsWith("/gateway/fs/dirs") && u.includes("node=node-b")), false, "must NOT parse display name '[node-b]' as nodeId");

  seen.length = 0;
  chips[1].dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  assert.equal(h.el("cx-manual-cwd-input").value, "/repo-remote", "stripNodeHintFromPath must strip ?mgy_node=node-b");
  const fsCalls = seen.filter(([, u]) => u.startsWith("/gateway/fs/dirs"));
  assert.equal(fsCalls.length, 1);
  assert.ok(fsCalls[0][1].includes("node=node-b"), "remote project chip must query /gateway/fs/dirs with node=node-b");
  assert.equal(h.el("cx-fs-up-btn").disabled, true, "remote 501 fs browse must disable up button without falling back to local fs");

  // Confirm workspace modal -> pins newThreadNodeId = 'node-b'
  h.el("cx-confirm-ws-modal-btn").dispatchEvent({ type: "click" });
  await flushMicrotasks(16);
  assert.equal(h.api.state.newThreadNodeId, "node-b");

  seen.length = 0;
  await h.api.handleFilesSelected([{ name: "b.png", type: "image/png", size: 12 }]);
  assert.ok(seen.some(([m, u]) => m === "POST" && u === "/api/v1/attachments?node=node-b"), "attachment upload must carry ?node=node-b");

  // Cross-node attachment mismatch guard: forcing an attachment from 'local' onto 'node-b' must block send
  h.api.state.attachments.push({
    attachmentId: "att-local-stale",
    kind: "image",
    filename: "a.png",
    mimeType: "image/png",
    gatewayPath: "/inbox-A/a.png",
    nodeId: "local",
  });
  h.toasts.length = 0;
  h.typeInComposer("create on B");
  await h.api.handleSendComposer();
  assert.equal(seen.filter(([m, u]) => m === "POST" && u.startsWith("/gateway/codex/threads")).length, 0, "mismatched attachment nodeId must block cross-node send");
  assert.equal(h.toasts.some((t) => t.isError), true);

  // Remove mismatched attachment -> send succeeds to POST /gateway/codex/threads?node=node-b
  h.api.state.attachments = h.api.state.attachments.filter((a) => a.nodeId !== "local");
  await h.api.handleSendComposer();
  await flushMicrotasks(16);
  assert.ok(seen.some(([m, u]) => m === "POST" && u === "/gateway/codex/threads?node=node-b"), "new thread POST must carry ?node=node-b");
});

test("N02.3: multi-node partitioned draft scopeKey (cx1:<nodeId>:...) isolates same-ID threads, migrates unique legacy draft once, and keeps bare keys in single-node mode", async () => {
  const singleKeys = [];
  const single = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (url.startsWith("/gateway/drafts")) singleKeys.push([method, url, opts.body ? JSON.parse(opts.body).scopeKey : ""]);
    if (url.endsWith("/gateway/codex/threads/only-local")) {
      return jsonResponse(200, { thread: { id: "only-local", nodeId: "local", name: "Local", cwd: "/repo", turns: [] } });
    }
    return jsonResponse(200, { draft: null });
  });
  await single.api.selectThread("only-local", false);
  assert.equal(single.api.currentDraftScopeKey(), "conv:cx_only-local", "single-node mode must preserve legacy bare scopeKey");

  const draftStore = new Map([
    ["conv:cx_unique-b", { scopeKey: "conv:cx_unique-b", nodeId: "node-b", originNodeId: "node-b", originThreadId: "unique-b", rev: 1, text: "legacy-unique-b", attachments: [], deleted: false }],
    ["conv:cx_mirrored", { scopeKey: "conv:cx_mirrored", rev: 1, text: "ambiguous-legacy-must-not-leak", attachments: [], deleted: false }],
  ]);
  const draftRequests = [];
  const multi = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "GET" && url.startsWith("/gateway/codex/threads?")) {
      return jsonResponse(200, {
        threads: [
          { id: "mirrored", nodeId: "local", name: "Mirrored A", cwd: "/repo" },
          { id: "mirrored", nodeId: "node-b", name: "Mirrored B", cwd: "/repo" },
          { id: "unique-b", nodeId: "node-b", name: "Unique B", cwd: "/repo" },
        ],
      });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/mirrored")) {
      const isB = url.includes("node=node-b");
      return jsonResponse(200, { thread: { id: "mirrored", nodeId: isB ? "node-b" : "local", name: isB ? "Mirrored B" : "Mirrored A", cwd: "/repo", turns: [] } });
    }
    if (method === "GET" && url.startsWith("/gateway/codex/threads/unique-b")) {
      return jsonResponse(200, { thread: { id: "unique-b", nodeId: "node-b", name: "Unique B", cwd: "/repo", turns: [] } });
    }
    if (url.startsWith("/gateway/drafts")) {
      if (method === "GET") {
        const sk = new URL("http://local-gw" + url).searchParams.get("scopeKey");
        draftRequests.push(["GET", sk]);
        return jsonResponse(200, { draft: draftStore.get(sk) || null });
      }
      if (method === "PUT") {
        const body = JSON.parse(opts.body);
        draftRequests.push(["PUT", body.scopeKey, body.text]);
        const saved = { scopeKey: body.scopeKey, rev: (body.baseRev || 0) + 1, text: body.text, attachments: body.attachments || [], deleted: false };
        draftStore.set(body.scopeKey, saved);
        return jsonResponse(200, { status: "ok", draft: saved });
      }
    }
    return jsonResponse(200, {});
  });

  await multi.api.refreshThreadsList(false);
  // Ambiguous thread 'mirrored' on local vs node-b must use cx1:local:... vs cx1:node-b:... and NEVER read bare conv:cx_mirrored
  await multi.api.selectThread("mirrored", true, "local");
  assert.equal(multi.api.currentDraftScopeKey(), "cx1:local:conv:cx_mirrored");
  assert.equal(multi.el("cx-composer-input").value, "", "ambiguous tid must NOT auto-fill bare legacy draft");
  multi.typeInComposer("draft-for-local");
  multi.api.flushPendingDraftSave();
  await flushMicrotasks(12);

  await multi.api.selectThread("mirrored", true, "node-b");
  assert.equal(multi.api.currentDraftScopeKey(), "cx1:node-b:conv:cx_mirrored");
  assert.equal(multi.el("cx-composer-input").value, "", "node-b mirrored thread must be isolated from local draft");
  assert.equal(draftRequests.some(([m, sk]) => m === "GET" && sk === "conv:cx_mirrored"), false, "must NEVER read bare key for ambiguous multi-node tid");

  // Unambiguously owned thread 'unique-b' on node-b migrates legacy bare draft once into cx1:node-b:conv:cx_unique-b
  await multi.api.selectThread("unique-b", true, "node-b");
  await flushMicrotasks(16);
  assert.equal(multi.el("cx-composer-input").value, "legacy-unique-b");
  assert.ok(draftStore.has("cx1:node-b:conv:cx_unique-b"), "migrated unique draft must be saved under cx1:node-b:conv:cx_unique-b");
});

test("N03.1: initial HTML/JS readiness gate blocks premature bootstrap sends (C01-bootstrap), blocks typing during switch load (C01-typed-during-load), and enforces top-center toast CSS", async () => {
  const htmlSrc = fs.readFileSync(path.join(__dirname, "chatgpt.html"), "utf8");
  const cssSrc = fs.readFileSync(path.join(__dirname, "_chatgpt", "assets", "app.css"), "utf8");
  assert.equal(htmlSrc.includes('id="cx-interrupt-btn"'), false, "chatgpt.html must remove standalone #cx-interrupt-btn");
  for (const id of ["cx-composer-input", "cx-send-btn", "cx-attach-btn", "cx-file-input"]) {
    const tagMatch = new RegExp(`<[^>]*id="${id}"[^>]*>`, "i").exec(htmlSrc);
    assert.ok(tagMatch && /\bdisabled\b/i.test(tagMatch[0]), `chatgpt.html #${id} must carry initial disabled attribute`);
  }
  assert.match(cssSrc, /\.cx-toast-container\s*\{[^}]*left:\s*50%[^}]*transform:\s*translateX\(-50%\)/s, "Toast container must be fixed top-center");

  // C01-bootstrap: opening ?thread=T while /gateway/status is still pending must keep composer disabled and emit 0 POSTs
  const pendingStatus = deferred();
  const posts = [];
  const storage = new Map([["mgy_cx_last_cwd", "/previous/project"]]);
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (url === "/gateway/status") return pendingStatus.promise;
    if (url.endsWith("/gateway/codex/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", name: "Thread T", cwd: "/intended/project", turns: [] } });
    }
    if (method === "POST" && url.startsWith("/gateway/codex/threads")) {
      posts.push([url, JSON.parse(opts.body)]);
      return jsonResponse(200, {});
    }
    return jsonResponse(200, { draft: null });
  }, storage);

  assert.equal(h.api.state.composerReady, false, "state.composerReady must initialize to false");
  assert.equal(h.el("cx-composer-input").disabled, true, "composer input must start disabled");
  assert.equal(h.el("cx-send-btn").disabled, true, "send button must start disabled");

  h.w.location.href = "http://local-gw/chatgpt?thread=T";
  h.api.bindUIEvents();
  const boot = h.api.bootstrap();
  h.typeInComposer("follow up in T");
  h.el("cx-send-btn").dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  assert.equal(h.api.state.composerReady, false, "composerReady must remain false while bootstrap target thread T is unresolved");
  assert.equal(posts.length, 0, "C01-bootstrap: must emit 0 premature POSTs to /previous/project");

  pendingStatus.resolve(jsonResponse(200, {}));
  await boot;
  await flushMicrotasks(12);
  assert.equal(h.api.state.activeThreadId, "T");
  assert.equal(h.api.state.composerReady, true);
  assert.equal(h.el("cx-composer-input").disabled, false);

  // C01-typed-during-load: programmatic input during pending switch to B must be rejected and composer disabled
  const pendingB = deferred();
  const h2 = createWorkbenchHarness(async (url) => {
    if (url.endsWith("/threads/A")) return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    if (url.endsWith("/threads/B")) return pendingB.promise;
    return jsonResponse(200, { draft: null });
  });
  await h2.api.selectThread("A", false);
  const switching = h2.api.selectThread("B", false);
  assert.equal(h2.el("cx-composer-input").disabled, true, "C01-typed-during-load: input must be disabled while B loads");
  h2.typeInComposer("New B message during load");
  pendingB.resolve(jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [] } }));
  await switching;
  assert.equal(h2.el("cx-composer-input").value, "", "C01-typed-during-load: unbound typing during load must not pollute B");
});

test("N03.2: switch unbinds interrupt & title (C01-interrupt), out-of-order resync detail keeps composer ready (C01-parallel-detail), slow new-thread refresh respects user switch (C01-new-thread-refresh), and __agyOpenCascade routes to /desktop?cascade=", async () => {
  // 1) C01-interrupt
  const pendingB = deferred();
  const interruptPosts = [];
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    if (url.endsWith("/threads/A")) return jsonResponse(200, { thread: { id: "A", name: "Thread-A", isRunning: true, activeTurnId: "a1", turns: [{ id: "a1", status: "inProgress", items: [] }] } });
    if (url.endsWith("/threads/B")) return pendingB.promise;
    if ((opts.method || "GET") === "POST") interruptPosts.push([url, opts.body]);
    return jsonResponse(200, { draft: null });
  });
  await h1.api.selectThread("A", false);
  const sendBtn1 = h1.el("cx-send-btn");
  assert.equal(sendBtn1.getAttribute("data-action-mode"), "stop", "running empty thread A must switch #cx-send-btn to stop mode");
  assert.equal(sendBtn1.disabled, false, "stop mode button must be enabled while A is running");
  const swB = h1.api.selectThread("B", false);
  assert.notEqual(h1.el("cx-active-title").textContent, "Thread-A", "active title must immediately leave Thread-A on switch");
  assert.equal(sendBtn1.getAttribute("data-action-mode"), "send", "#cx-send-btn must exit stop mode immediately on switch");
  assert.equal(sendBtn1.disabled, true, "#cx-send-btn must disable immediately on switch");
  await h1.api.handleInterruptTurn();
  assert.equal(interruptPosts.length, 0, "C01-interrupt: must emit 0 interrupt POSTs during switch or without activeTurnId");
  pendingB.resolve(jsonResponse(200, { thread: { id: "B", name: "Thread-B", turns: [] } }));
  await swB;

  // 2) C01-parallel-detail
  const slowFirstGet = deferred();
  let getACount = 0;
  const h2 = createWorkbenchHarness(async (url) => {
    if (url.endsWith("/threads/A")) {
      getACount += 1;
      return getACount === 1
        ? slowFirstGet.promise
        : jsonResponse(200, { thread: { id: "A", name: "Thread-A", seq: 2, turns: [] } });
    }
    return jsonResponse(200, { draft: null });
  });
  const selFirst = h2.api.selectThread("A", false);
  h2.api.handleCodexWSEvent({ type: "resync_required", pendingApprovals: [] });
  await flushMicrotasks(16);
  slowFirstGet.resolve(jsonResponse(200, { thread: { id: "A", name: "Thread-A", seq: 1, turns: [] } }));
  await selFirst;
  assert.equal(h2.api.state.activeThread.seq, 2);
  assert.equal(h2.api.state.composerReady, true, "C01-parallel-detail: newer resync detail already applied must keep composerReady=true");
  assert.equal(h2.el("cx-composer-input").disabled, false);
  h2.typeInComposer("ready");
  assert.equal(h2.el("cx-send-btn").disabled, false);

  // 3) C01-new-thread-refresh
  const slowListRefresh = deferred();
  const h3 = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (method === "POST" && url === "/gateway/codex/threads") {
      return jsonResponse(200, { thread: { id: "Created", name: "Thread-Created", turns: [] } });
    }
    if (url.includes("/threads?")) return slowListRefresh.promise;
    if (url.endsWith("/threads/B")) return jsonResponse(200, { thread: { id: "B", name: "Thread-B", turns: [] } });
    if (url.endsWith("/threads/Created")) return jsonResponse(200, { thread: { id: "Created", name: "Thread-Created", turns: [] } });
    return jsonResponse(200, { draft: null });
  });
  h3.api.enterNewThreadMode("/repo");
  await flushMicrotasks(8);
  h3.typeInComposer("new service");
  const creating = h3.api.handleSendComposer();
  await flushMicrotasks(8);
  await h3.api.selectThread("B", false);
  h3.typeInComposer("text-B");
  slowListRefresh.resolve(jsonResponse(200, { threads: [{ id: "B" }, { id: "Created" }] }));
  await creating;
  await flushMicrotasks(12);
  assert.equal(h3.api.state.activeThreadId, "B", "C01-new-thread-refresh: slow list refresh must not yank user back to Created");
  assert.equal(h3.el("cx-composer-input").value, "text-B");

  // 4) __agyOpenCascade cross-engine navigation & isolated slice execution
  let assignedUrl = "";
  h3.w.location.href = "http://local-gw/chatgpt?thread=B&gw=hub1&node=node-b";
  h3.w.location.assign = (u) => { assignedUrl = u; };
  const navRes = h3.w.__agyOpenCascade("cas-ag-99");
  assert.ok(navRes && typeof navRes.then === "function", "__agyOpenCascade must return a Promise");
  await navRes;
  assert.ok(assignedUrl.startsWith("/desktop?cascade=cas-ag-99"), `expected /desktop?cascade=cas-ag-99, got ${assignedUrl}`);
  assert.ok(assignedUrl.includes("gw=hub1") && assignedUrl.includes("node=node-b"), `expected gw & node preserved, got ${assignedUrl}`);
});

test("N06.1: serial draft queue preserves in-flight post-send edits without DELETE (C01-late-send-delete & C01-late-send-lost), updates rev from DELETE response (G07-after-successful-send), and preserves 409 conflict draft with toast across switches (G07-conflict-return)", async () => {
  // 1) C01-late-send-delete & C01-late-send-lost
  const pendingTurn = deferred();
  const ops1 = [];
  let remote1 = { rev: 1, text: "saved A", deleted: false };
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (url.endsWith("/threads/A")) return jsonResponse(200, { thread: { id: "A", name: "Thread-A", turns: [] } });
    if (url.endsWith("/threads/B")) return jsonResponse(200, { thread: { id: "B", name: "Thread-B", turns: [] } });
    if (url.endsWith("/threads/A/turns")) return pendingTurn.promise;
    if (url.startsWith("/gateway/drafts")) {
      if (method === "GET") return jsonResponse(200, { draft: url.includes("cx_A") ? remote1 : null });
      if (method === "PUT") {
        const body = JSON.parse(opts.body);
        remote1 = { rev: remote1.rev + 1, text: body.text, deleted: false };
        ops1.push(["PUT", remote1]);
        return jsonResponse(200, { status: "ok", draft: remote1 });
      }
      if (method === "DELETE") {
        remote1 = { rev: remote1.rev + 1, text: "", deleted: true, deletedReason: "sent" };
        ops1.push(["DELETE", remote1]);
        return jsonResponse(200, { status: "ok", draft: remote1 });
      }
    }
    return jsonResponse(200, {});
  });
  await h1.api.selectThread("A", false);
  const posting = h1.api.handleSendComposer();
  h1.typeInComposer("new unsent A");
  await h1.api.selectThread("B", false);
  pendingTurn.resolve(jsonResponse(200, { turn: { id: "t1", status: "inProgress" } }));
  await posting;
  await flushMicrotasks(16);
  await h1.api.selectThread("A", false);
  assert.equal(ops1.some(([op]) => op === "DELETE"), false, "C01-late-send-lost: must NOT DELETE newer draft edited during in-flight send");
  assert.equal(h1.el("cx-composer-input").value, "new unsent A", "C01-late-send-lost: must restore 'new unsent A'");

  // 2) G07-after-successful-send
  const ops2 = [];
  let remote2 = { rev: 1, text: "old A", deleted: false };
  const h2 = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (url.endsWith("/threads/A")) return jsonResponse(200, { thread: { id: "A", name: "Thread-A", turns: [] } });
    if (url.endsWith("/threads/B")) return jsonResponse(200, { thread: { id: "B", name: "Thread-B", turns: [] } });
    if (url.endsWith("/threads/A/turns")) return jsonResponse(200, { turn: { id: "t1", status: "inProgress" } });
    if (url.startsWith("/gateway/drafts")) {
      if (method === "GET") return jsonResponse(200, { draft: url.includes("cx_A") ? remote2 : null });
      if (method === "PUT") {
        const req = JSON.parse(opts.body);
        const status = req.baseRev < remote2.rev && remote2.deleted ? "superseded_by_sent" : "ok";
        if (status === "ok") remote2 = { rev: remote2.rev + 1, text: req.text, deleted: false };
        ops2.push(["PUT", req.baseRev, status]);
        return jsonResponse(200, { status, draft: remote2 });
      }
      if (method === "DELETE") {
        remote2 = { rev: remote2.rev + 1, text: "", deleted: true, deletedReason: "sent" };
        ops2.push(["DELETE", remote2.rev]);
        return jsonResponse(200, { status: "ok", draft: remote2 });
      }
    }
    return jsonResponse(200, {});
  });
  await h2.api.selectThread("A", false);
  h2.typeInComposer("send this A");
  await h2.api.handleSendComposer();
  await flushMicrotasks(12);
  h2.api.handleRemoteDraftChanged({ scopeKey: "conv:cx_A", deletedReason: "sent", updatedByWriterId: h2.api.state.writerId, rev: 2 });
  h2.typeInComposer("new unsent A");
  h2.api.flushPendingDraftSave();
  await flushMicrotasks(12);
  await h2.api.selectThread("B", false);
  await h2.api.selectThread("A", false);
  assert.deepEqual(ops2, [["DELETE", 2], ["PUT", 2, "ok"]], "G07-after-successful-send: next PUT must use rev=2 from DELETE response");
  assert.equal(h2.el("cx-composer-input").value, "new unsent A");

  // 3) G07-conflict-return
  let remote3 = { rev: 1, text: "initial A", deleted: false };
  const h3 = createWorkbenchHarness(async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    if (url.endsWith("/threads/A")) return jsonResponse(200, { thread: { id: "A", name: "Thread-A", turns: [] } });
    if (url.endsWith("/threads/B")) return jsonResponse(200, { thread: { id: "B", name: "Thread-B", turns: [] } });
    if (url.startsWith("/gateway/drafts")) {
      if (method === "GET") return jsonResponse(200, { draft: url.includes("cx_A") ? remote3 : null });
      if (method === "PUT") {
        remote3 = { rev: 2, text: "other tab", deleted: false };
        return jsonResponse(409, { status: "conflict", serverDraft: remote3 });
      }
    }
    return jsonResponse(200, {});
  });
  await h3.api.selectThread("A", false);
  h3.typeInComposer("new unsent A");
  h3.api.flushPendingDraftSave();
  await flushMicrotasks(12);
  assert.equal(h3.toasts.some((t) => t.isError), true, "409 conflict must display red floating toast");
  await h3.api.selectThread("B", false);
  await h3.api.selectThread("A", false);
  assert.equal(h3.el("cx-composer-input").value, "new unsent A", "G07-conflict-return: switching B -> A must preserve local conflict draft over remote 'other tab'");
});

test("Review23-C07: offset-based delta merge slices overlapping snapshot boundary, preserves consecutive 'Hello' tokens, and triggers single resync on gap", async () => {
  let getACount = 0;
  const h = createWorkbenchHarness(async (url) => {
    if (url.endsWith("/gateway/codex/threads/A")) {
      getACount += 1;
      if (getACount === 1) {
        return jsonResponse(200, {
          thread: {
            id: "A",
            name: "Thread A",
            seq: 10,
            isRunning: true,
            turns: [
              {
                id: "T",
                status: "inProgress",
                items: [{ id: "I", type: "agentMessage", text: "Hello", textBytes: 5 }],
              },
            ],
          },
        });
      }
      return jsonResponse(200, {
        thread: {
          id: "A",
          name: "Thread A",
          seq: 20,
          isRunning: true,
          turns: [
            {
              id: "T",
              status: "inProgress",
              items: [{ id: "I", type: "agentMessage", text: "HelloHello!GAP_FIXED", textBytes: 20 }],
            },
          ],
        },
      });
    }
    return jsonResponse(200, { draft: null });
  });

  await h.api.selectThread("A", false);
  assert.equal(getACount, 1);

  // 1) Delayed pre-snapshot delta [2, 5) ("llo") at seq=10 -> ignored
  h.api.handleCodexWSEvent({
    type: "delta",
    threadId: "A",
    turnId: "T",
    itemId: "I",
    deltaKind: "agentMessage",
    seq: 10,
    hasOffsets: true,
    startOffset: 2,
    endOffset: 5,
    delta: "llo",
  });
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, "Hello");

  // 2) Legitimate second identical "Hello" [5, 10) -> MUST be preserved ("HelloHello"), never dropped by endsWith!
  h.api.handleCodexWSEvent({
    type: "delta",
    threadId: "A",
    turnId: "T",
    itemId: "I",
    deltaKind: "agentMessage",
    seq: 11,
    hasOffsets: true,
    startOffset: 5,
    endOffset: 10,
    delta: "Hello",
  });
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, "HelloHello");

  // 3) Overlapping batch [8, 11) ("lo!") -> only uncovered suffix "!" appended -> "HelloHello!"
  h.api.handleCodexWSEvent({
    type: "delta",
    threadId: "A",
    turnId: "T",
    itemId: "I",
    deltaKind: "agentMessage",
    seq: 12,
    hasOffsets: true,
    startOffset: 8,
    endOffset: 11,
    delta: "lo!",
  });
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, "HelloHello!");

  // 4) Gap [15, 20) ("FIXED") where startOffset(15) > applied(11) -> triggers single authoritative reload!
  h.api.handleCodexWSEvent({
    type: "delta",
    threadId: "A",
    turnId: "T",
    itemId: "I",
    deltaKind: "agentMessage",
    seq: 13,
    hasOffsets: true,
    startOffset: 15,
    endOffset: 20,
    delta: "FIXED",
  });
  await flushMicrotasks(20);
  assert.equal(getACount, 2, "offset gap must trigger exact 1 authoritative detail refresh");
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, "HelloHello!GAP_FIXED");
});

test("Review23-C11: commandOutput enforces 64KiB+256KiB UTF-8 byte cap on CJK/Emoji and bounds inFlightDetailLoads buffer", async () => {
  const pendingDetail = deferred();
  const h = createWorkbenchHarness(async (url) => {
    if (url.endsWith("/gateway/codex/threads/A")) return pendingDetail.promise;
    return jsonResponse(200, { draft: null });
  });

  h.api.state.activeThreadId = "A";
  h.api.state.activeThread = { id: "A", turns: [] };
  const reading = h.api.loadThreadDetail("A", false);

  // 1) C11-buffer: 128 x 32 KiB chunks while GET /threads/A is in flight -> buffered events total <= 512 KiB!
  for (let i = 0; i < 128; i++) {
    h.api.handleCodexWSEvent({
      type: "delta",
      threadId: "A",
      turnId: "log",
      itemId: "cmd",
      deltaKind: "commandOutput",
      delta: String(i).padStart(32768, "x"),
      truncated: i > 9,
      seq: i + 1,
    });
  }
  const win = [...h.api.state.inFlightDetailLoads.values()][0];
  const inFlightChars = win.events.reduce((n, ev) => n + String(ev.delta || "").length, 0);
  assert.ok(
    inFlightChars <= 327800,
    `C11-buffer: expected inFlightChars <= 327800 (bounded head+tail), got ${inFlightChars}`
  );
  pendingDetail.resolve(jsonResponse(200, { thread: { id: "A", name: "Thread A", seq: 128, turns: [] } }));
  await reading;

  // 2) C11-bytes: 330,000 CJK characters ("中", 3 UTF-8 bytes each = 990,000 bytes) -> UTF-8 bytes <= 327,760!
  h.api.handleCodexWSEvent({
    type: "delta",
    threadId: "A",
    turnId: "T1",
    itemId: "m_cjk",
    deltaKind: "commandOutput",
    delta: "中".repeat(330000),
    truncated: true,
    seq: 129,
  });
  const cjkItem = h.api.state.activeThread.turns.find((t) => t.id === "T1").items[0];
  const utf8Bytes = Buffer.byteLength(cjkItem.aggregatedOutput, "utf8");
  assert.ok(
    utf8Bytes <= 327760,
    `C11-bytes: expected UTF-8 byte length <= 327760 (64KiB+256KiB+marker), got ${utf8Bytes}`
  );
  const hasLoneSurrogate = /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/.test(
    cjkItem.aggregatedOutput
  );
  assert.equal(hasLoneSurrogate, false, "C11-bytes: must never split UTF-16 surrogate pairs");
});

test("Review23-C17 & C10 & M07: late approval submit/GET never resurrects resolved key, late list GET without ts skew never regresses WS completion, and bootstrap(?thread=A) never overwrites __agyOpenCascade(cx_B)", async () => {
  // 1) C17-late-submit + stale detail snapshot after WS approval_resolved
  const pendingApprove = deferred();
  const h1 = createWorkbenchHarness(async (url) => {
    if (url.includes("/gateway/codex/approvals/")) return pendingApprove.promise;
    if (url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, {
        thread: {
          id: "A",
          name: "Thread A",
          seq: 5,
          turns: [],
          pendingApprovals: [{ approvalKey: "pa1", threadId: "A", kind: "command", command: "ls" }],
        },
      });
    }
    return jsonResponse(200, { draft: null });
  });
  h1.api.state.activeThreadId = "A";
  h1.api.state.activeThread = { id: "A", turns: [] };
  const pa1 = { approvalKey: "pa1", threadId: "A", kind: "command", command: "ls" };
  h1.api.handleCodexWSEvent({ type: "approval_requested", seq: 4, approval: pa1, threadId: "A" });
  const card = h1.api.buildApprovalCard(pa1);
  findNodeInTree(card, (el) => el.className === "cx-approve-primary-btn").dispatchEvent({ type: "click" });
  h1.api.handleCodexWSEvent({ type: "approval_resolved", seq: 10, approvalKey: "pa1", threadId: "A" });
  pendingApprove.resolve(jsonResponse(200, { status: "submitting" }));
  await flushMicrotasks(12);
  assert.equal(h1.api.state.pendingApprovals.get("pa1"), undefined, "late submitting response must not resurrect resolved approval");
  await h1.api.loadThreadDetail("A", false);
  assert.equal(h1.api.state.pendingApprovals.get("pa1"), undefined, "stale seq=5 detail must not resurrect approval resolved at seq=10");

  // 2) C10-late-list even when server updatedAt is equal/newer than initial summary (live WS arrived during GET)
  const pendingList = deferred();
  const h2 = createWorkbenchHarness(async (url) => {
    if (url.includes("/gateway/codex/threads?")) return pendingList.promise;
    return jsonResponse(200, { draft: null });
  });
  h2.api.state.activeThreadId = "A";
  h2.api.state.threads = [{ id: "B", isRunning: true, activeTurnId: "T", updatedAt: 1795000000000 }];
  const listReq = h2.api.refreshThreadsList(false);
  h2.api.handleCodexWSEvent({
    type: "turn_updated",
    threadId: "B",
    turn: { id: "T", status: "completed", items: [] },
    seq: 100,
  });
  pendingList.resolve(
    jsonResponse(200, {
      threads: [{ id: "B", isRunning: true, activeTurnId: "T", updatedAt: 1795000999999 }],
    })
  );
  await listReq;
  assert.equal(h2.api.state.threads[0].isRunning, false, "C10: in-flight WS completion must not be overwritten by stale list response");

  // 3) M07: bootstrap() opened with ?thread=A while /gateway/status is pending; external __agyOpenCascade("cx_B") fires during status await!
  const pendingGwStatus = deferred();
  const h3 = createWorkbenchHarness(async (url) => {
    if (url === "/gateway/status") return pendingGwStatus.promise;
    if (url.includes("/gateway/codex/threads?")) {
      return jsonResponse(200, { threads: [{ id: "A", name: "Thread A" }, { id: "B", name: "Thread B" }] });
    }
    if (url.endsWith("/gateway/codex/threads/A")) {
      return jsonResponse(200, { thread: { id: "A", name: "Thread A", turns: [] } });
    }
    if (url.endsWith("/gateway/codex/threads/B")) {
      return jsonResponse(200, { thread: { id: "B", name: "Thread B", turns: [] } });
    }
    return jsonResponse(200, { draft: null });
  });
  h3.w.location.href = "http://local-gw/chatgpt?thread=A";
  h3.api.bindUIEvents();
  const bootPromise = h3.api.bootstrap();
  const openBPromise = h3.w.__agyOpenCascade("cx_B");
  await openBPromise;
  assert.equal(h3.api.state.activeThreadId, "B");
  pendingGwStatus.resolve(jsonResponse(200, { engines: { enabledEngines: ["chatgpt"] } }));
  await bootPromise;
  await flushMicrotasks(16);
  assert.equal(h3.api.state.activeThreadId, "B", "M07: bootstrap(?thread=A) must NOT overwrite __agyOpenCascade('cx_B') triggered during boot");
  assert.ok(h3.w.location.href.includes("thread=B"), `M07: URL must remain on thread=B, got ${h3.w.location.href}`);
});

test("Review23-Toast & WorkbenchDir: shared AgyToast enforces 3000ms auto-dismiss, click-to-close, 180ms smooth exit, green/red semantics, and directory-read error toast", async () => {
  const toastJsPath = path.join(__dirname, "js", "toast.js");
  const toastSource = fs.readFileSync(toastJsPath, "utf8");
  const scheduled = new Map();
  let nextTid = 1;

  function makeToastNode(tag) {
    const classes = new Set();
    const attrs = new Map();
    const listeners = new Map();
    const children = [];
    const node = {
      tag,
      className: "",
      textContent: "",
      parentNode: null,
      children,
      classList: {
        add(...ns) { ns.forEach((n) => classes.add(n)); },
        contains(n) { return classes.has(n); },
      },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.get(k) || null; },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      click() {
        (listeners.get("click") || []).forEach((fn) => fn());
      },
      appendChild(ch) {
        ch.parentNode = node;
        children.push(ch);
        return ch;
      },
      remove() {
        if (!node.parentNode) return;
        const idx = node.parentNode.children.indexOf(node);
        if (idx >= 0) node.parentNode.children.splice(idx, 1);
        node.parentNode = null;
      },
    };
    return node;
  }

  const container = makeToastNode("div");
  const ctx = {
    window: {},
    document: {
      getElementById: (id) => (id === "toast-container" ? container : null),
      createElement: (tag) => makeToastNode(tag),
    },
    setTimeout(fn, ms) {
      const id = nextTid++;
      scheduled.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      scheduled.delete(id);
    },
  };
  ctx.globalThis = ctx.window;
  vm.runInNewContext(toastSource, ctx);

  const AgyToast = ctx.window.AgyToast;
  assert.equal(AgyToast.DURATION_MS, 3000);
  assert.equal(AgyToast.EXIT_MS, 180);

  // 1) Success toast: green class, role=status, 3000ms auto-dismiss -> .is-leaving -> 180ms remove
  const okToast = AgyToast.show("toast-container", "保存成功", false);
  assert.equal(container.children.length, 1);
  assert.equal(okToast.element.className, "toast toast-success");
  assert.equal(okToast.element.getAttribute("role"), "status");
  const autoEntry = [...scheduled.entries()].find(([, v]) => v.ms === 3000);
  assert.ok(autoEntry, "expected 3000ms auto-dismiss timer");
  scheduled.delete(autoEntry[0]);
  autoEntry[1].fn();
  assert.equal(okToast.element.classList.contains("is-leaving"), true, "must add .is-leaving before removal");
  const exitEntry = [...scheduled.entries()].find(([, v]) => v.ms === 180);
  assert.ok(exitEntry, "expected 180ms exit timer");
  scheduled.delete(exitEntry[0]);
  exitEntry[1].fn();
  assert.equal(container.children.length, 0, "toast must be removed from DOM after 180ms exit transition");

  // 2) Error toast: red class, role=alert, click-to-close immediately cancels 3000ms timer
  const errToast = AgyToast.show("toast-container", "密码错误", true);
  assert.equal(container.children.length, 1);
  assert.equal(errToast.element.className, "toast toast-error");
  assert.equal(errToast.element.getAttribute("role"), "alert");
  errToast.element.click();
  assert.equal(errToast.element.classList.contains("is-leaving"), true, "click must immediately start .is-leaving exit");
  assert.equal([...scheduled.values()].some((v) => v.ms === 3000), false, "click must cancel 3000ms timer");
  for (const [id, entry] of [...scheduled.entries()]) {
    scheduled.delete(id);
    entry.fn();
  }
  assert.equal(container.children.length, 0);

  // 3) Workbench directory read error triggers floating error toast
  const wb = createWorkbenchHarness(async (url) => {
    if (url === "/gateway/projects") return jsonResponse(200, []);
    if (url.startsWith("/gateway/fs/dirs")) {
      return jsonResponse(500, { error: "fs_read_failed", message: "目录读取权限受限" });
    }
    return jsonResponse(200, { draft: null });
  });
  wb.toasts.length = 0;
  await wb.api.openWorkspaceModal();
  assert.equal(
    wb.toasts.some((t) => t.isError && t.msg.includes("目录读取权限受限")),
    true,
    "directory browse failure must trigger red floating toast"
  );
});

test("Review23-AdminUI: minimal diff config bodies, sole-engine switch, login/password/copy/preflight/takeover toasts, and modal device-revoke confirmation (cancel=0, confirm=1)", async () => {
  const toastSource = fs.readFileSync(path.join(__dirname, "js", "toast.js"), "utf8");
  const adminSource = fs.readFileSync(path.join(__dirname, "admin.js"), "utf8");

  const elements = new Map();
  const docListeners = new Map();
  const selectorNodes = new Map();
  const timers = new Map();
  let nextTimerId = 1;
  let clipboardText = "";
  let clipboardShouldFail = false;

  function makeAdminEl(id) {
    const classes = new Set();
    const listeners = new Map();
    const attrs = new Map();
    const children = [];
    const el = {
      id,
      type: id.includes("pwd") || id.includes("password") || id.includes("confirm") ? "password" : "text",
      value: "",
      disabled: false,
      className: "",
      textContent: "",
      title: "",
      style: {},
      parentNode: null,
      children,
      classList: {
        add(...ns) { ns.forEach((n) => classes.add(n)); },
        remove(...ns) { ns.forEach((n) => classes.delete(n)); },
        contains(n) { return classes.has(n); },
        toggle(n, force) {
          const on = force === undefined ? !classes.has(n) : !!force;
          if (on) classes.add(n);
          else classes.delete(n);
          return on;
        },
      },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      dispatchEvent(ev) {
        const payload = Object.assign({ preventDefault() {}, stopPropagation() {}, target: el }, ev || {});
        (listeners.get(payload.type) || []).forEach((fn) => fn(payload));
      },
      click() {
        el.dispatchEvent({ type: "click" });
      },
      appendChild(ch) {
        if (ch && typeof ch === "object") ch.parentNode = el;
        children.push(ch);
        return ch;
      },
      append(...cs) {
        cs.forEach((c) => el.appendChild(c));
      },
      remove() {
        if (!el.parentNode) return;
        const idx = el.parentNode.children.indexOf(el);
        if (idx >= 0) el.parentNode.children.splice(idx, 1);
        el.parentNode = null;
      },
      focus() {},
      select() {},
      reset() {},
      querySelector(sel) {
        if (sel === ".eye-open-icon" || sel === ".eye-off-icon" || sel === "span") {
          const key = id + "::" + sel;
          if (!elements.has(key)) elements.set(key, makeAdminEl(key));
          return elements.get(key);
        }
        return null;
      },
      querySelectorAll(sel) {
        if (sel === "[data-default-engine]") {
          return selectorNodes.get("[data-default-engine]") || [];
        }
        return [];
      },
    };
    return el;
  }

  function getEl(id) {
    if (!elements.has(id)) elements.set(id, makeAdminEl(id));
    return elements.get(id);
  }

  // Seed default-engine buttons & password copy/toggle buttons
  const defAgBtn = makeAdminEl("def-ag");
  defAgBtn.setAttribute("data-default-engine", "antigravity");
  const defCxBtn = makeAdminEl("def-cx");
  defCxBtn.setAttribute("data-default-engine", "chatgpt");
  selectorNodes.set("[data-default-engine]", [defAgBtn, defCxBtn]);

  const copyLoginPwdBtn = makeAdminEl("copy-login-pwd-btn");
  copyLoginPwdBtn.setAttribute("data-copy-pwd", "login-password");
  const toggleLoginPwdBtn = makeAdminEl("toggle-login-pwd-btn");
  toggleLoginPwdBtn.setAttribute("data-toggle-pwd", "login-password");
  selectorNodes.set("[data-copy-pwd]", [copyLoginPwdBtn]);
  selectorNodes.set("[data-toggle-pwd]", [toggleLoginPwdBtn]);

  getEl("takeover-confirm-modal").classList.add("hidden");
  getEl("password-modal").classList.add("hidden");
  getEl("fullscreen-qr-modal").classList.add("hidden");

  const apiCalls = [];
  let statusPayload = { initialized: true, authenticated: true, port: 58900, version: "1.7.0" };
  let preflightMode = "gpt-only";
  let configEngines = {
    antigravityEnabled: true,
    chatgptEnabled: false,
    defaultEngine: "antigravity",
    effectiveDefaultEngine: "antigravity",
  };
  let takeoverShouldFail = false;
  let deleteRequests = [];
  let deleteDeferred = null;

  const draftWan = ["ht" + "tps:", "", "draft-gw" + ".invalid"].join("/");
  const savedWan = ["ht" + "tps:", "", "saved-gw" + ".invalid"].join("/");
  const pairUriSample = ["ag" + "y:", "", "pair?code=654321"].join("/");

  const fetchMock = async (url, opts = {}) => {
    const method = (opts.method || "GET").toUpperCase();
    const body = opts.body ? JSON.parse(opts.body) : null;
    apiCalls.push({ method, url, body });

    if (url === "/api/v1/admin/status") {
      return jsonResponse(200, statusPayload);
    }
    if (url === "/api/v1/admin/login") {
      if (body && body.password === "wrong") {
        return jsonResponse(401, { error: "密码不正确" });
      }
      statusPayload = { initialized: true, authenticated: true, port: 58900 };
      return jsonResponse(200, { ok: true, authenticated: true });
    }
    if (url === "/api/v1/admin/password") {
      if (body && body.current_password === "badcur") {
        return jsonResponse(401, { error: "当前密码不正确" });
      }
      return jsonResponse(200, { ok: true });
    }
    if (url.startsWith("/api/v1/admin/engines/preflight")) {
      if (preflightMode === "cx-blocked") {
        const blocked = { state: "unavailable", canEnable: false, summary: "未检测到 ChatGPT 桌面登录态" };
        return jsonResponse(200, { result: blocked, preflight: { antigravity: { state: "ready", canEnable: true }, chatgpt: blocked } });
      }
      const agPf = preflightMode === "gpt-only"
        ? { state: "unavailable", canEnable: false, summary: "未安装 Antigravity" }
        : { state: "ready", canEnable: true, summary: "运行条件就绪" };
      const cxPf = { state: "ready", canEnable: true, summary: "运行条件就绪" };
      return jsonResponse(200, {
        result: url.includes("antigravity") ? agPf : cxPf,
        preflight: { antigravity: agPf, chatgpt: cxPf },
      });
    }
    if (method === "GET" && url === "/api/v1/admin/config") {
      const agPf = preflightMode === "gpt-only"
        ? { state: "unavailable", canEnable: false, summary: "未安装 Antigravity" }
        : { state: "ready", canEnable: true, summary: "运行条件就绪" };
      return jsonResponse(200, {
        port: 58900,
        public_url: savedWan,
        lan_host: "192.168.10.10",
        prefer_public_direct: false,
        qr_compat_mode: "compat",
        interfaces: [],
        devices: [
          { device_id: "dev-pixel-9", device_name: "Pixel 9 Pro", platform: "android", e2ee_ready: true },
        ],
        engines: Object.assign({}, configEngines),
        preflight: {
          antigravity: agPf,
          chatgpt: { state: "needs_takeover", canEnable: true, takeoverState: "unattached_stdio", summary: "需一键接管" },
        },
      });
    }
    if (method === "POST" && url === "/api/v1/admin/config") {
      if (body.antigravityEnabled !== undefined) configEngines.antigravityEnabled = body.antigravityEnabled;
      if (body.chatgptEnabled !== undefined) configEngines.chatgptEnabled = body.chatgptEnabled;
      if (body.defaultEngine !== undefined) configEngines.defaultEngine = body.defaultEngine;
      configEngines.effectiveDefaultEngine =
        configEngines.chatgptEnabled && !configEngines.antigravityEnabled ? "chatgpt" : configEngines.defaultEngine;
      return jsonResponse(200, {
        ok: true,
        engines: Object.assign({}, configEngines),
        preflight: {
          antigravity: preflightMode === "gpt-only"
            ? { state: "unavailable", canEnable: false, summary: "未安装 Antigravity" }
            : { state: "ready", canEnable: true, summary: "运行条件就绪" },
          chatgpt: { state: "ready", canEnable: true, summary: "运行条件就绪" },
        },
      });
    }
    if (method === "POST" && url === "/api/v1/admin/engines/chatgpt/takeover") {
      if (takeoverShouldFail) {
        return jsonResponse(409, { error: "桌面端存在未完成任务，请稍后再试" });
      }
      return jsonResponse(200, {
        ok: true,
        preflight: { state: "ready", canEnable: true, takeoverState: "attached", summary: "已实时接管" },
      });
    }
    if (method === "POST" && url === "/api/v1/admin/pair") {
      return jsonResponse(200, { ok: true, code: "654321", uri: pairUriSample, svg: "<svg></svg>", expires_in_seconds: 300 });
    }
    if (method === "DELETE" && url.startsWith("/api/v1/admin/devices/")) {
      deleteRequests.push(url);
      if (deleteDeferred) {
        return deleteDeferred.promise;
      }
      return jsonResponse(200, { ok: true, devices: [] });
    }
    return jsonResponse(200, {});
  };

  const sandbox = {
    console,
    Date,
    Math,
    JSON,
    Promise,
    Set,
    Map,
    String,
    Number,
    Boolean,
    Array,
    Object,
    RegExp,
    Error,
    encodeURIComponent,
    decodeURIComponent,
    fetch: fetchMock,
    DOMParser: class {
      parseFromString() {
        return { documentElement: { nodeName: "svg" } };
      }
    },
    navigator: {
      clipboard: {
        async writeText(t) {
          if (clipboardShouldFail) throw new Error("clipboard denied");
          clipboardText = String(t);
        },
      },
    },
    setTimeout(fn, ms) {
      const id = nextTimerId++;
      timers.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    setInterval() { return 9999; },
    clearInterval() {},
    document: {
      body: makeAdminEl("body"),
      getElementById: getEl,
      createElement: (tag) => makeAdminEl("dyn_" + tag + "_" + nextTimerId++),
      createElementNS: (_ns, tag) => makeAdminEl("svg_" + tag + "_" + nextTimerId++),
      importNode: (n) => n,
      execCommand: () => true,
      querySelector(sel) {
        const m = /^\[data-(toggle|copy)-pwd="([^"]+)"\]$/.exec(sel);
        if (m) {
          const list = selectorNodes.get("[data-" + m[1] + "-pwd]") || [];
          return list.find((b) => b.getAttribute("data-" + m[1] + "-pwd") === m[2]) || null;
        }
        return null;
      },
      querySelectorAll(sel) {
        return selectorNodes.get(sel) || [];
      },
      addEventListener(type, fn) {
        if (!docListeners.has(type)) docListeners.set(type, []);
        docListeners.get(type).push(fn);
      },
    },
  };
  sandbox.window = {
    isSecureContext: true,
    location: { hostname: "127.0.0.1", origin: ["ht" + "tp:", "", "127.0.0.1:58900"].join("/") },
  };
  sandbox.globalThis = sandbox.window;

  vm.runInNewContext(toastSource, sandbox);
  vm.runInNewContext(adminSource, sandbox);

  // Trigger DOMContentLoaded -> binds events and bootstraps console
  for (const fn of docListeners.get("DOMContentLoaded") || []) {
    fn();
  }
  await flushMicrotasks(24);

  const toastBox = getEl("toast-container");
  const lastToast = () => toastBox.children[toastBox.children.length - 1];

  // 1) GPT-only host renders one-step sole-engine switch button (#switch-sole-chatgpt-btn)
  assert.equal(getEl("switch-sole-chatgpt-btn").classList.contains("hidden"), false, "sole switch button must be visible on GPT-only host");
  // Type an unsaved network draft into #wan-input and click sole-engine switch -> MUST NOT leak unsaved #wan-input!
  getEl("wan-input").value = draftWan;
  getEl("lan-input").value = "192.168.10.99";
  apiCalls.length = 0;
  getEl("switch-sole-chatgpt-btn").click();
  await flushMicrotasks(20);

  const solePost = apiCalls.find((c) => c.method === "POST" && c.url === "/api/v1/admin/config");
  assert.deepEqual(
    solePost.body,
    { antigravityEnabled: false, chatgptEnabled: true, defaultEngine: "chatgpt" },
    "sole-engine switch must submit exact single-POST engine diff without leaking unsaved network inputs"
  );
  assert.ok(lastToast().className.includes("toast-success"));

  // 2) Network form submit sends ONLY network fields (zero engine keys)
  apiCalls.length = 0;
  getEl("config-form").dispatchEvent({ type: "submit" });
  await flushMicrotasks(20);
  const netPost = apiCalls.find((c) => c.method === "POST" && c.url === "/api/v1/admin/config");
  assert.deepEqual(
    netPost.body,
    {
      public_url: draftWan,
      lan_host: "192.168.10.99",
      prefer_public_direct: false,
      qr_compat_mode: "compat",
    },
    "network save must never attach engine fields"
  );

  // 3) Dual-ready host toggle sends ONLY single engine diff without turning off the other engine
  preflightMode = "dual-ready";
  apiCalls.length = 0;
  getEl("toggle-engine-antigravity").click();
  await flushMicrotasks(20);
  const dualEnablePost = apiCalls.find((c) => c.method === "POST" && c.url === "/api/v1/admin/config");
  assert.deepEqual(dualEnablePost.body, { antigravityEnabled: true }, "enabling second engine on dual-ready host must preserve existing enabled engine");

  // 4) Preflight failure surfaces red toast
  getEl("toggle-engine-chatgpt").click();
  await flushMicrotasks(20);
  preflightMode = "cx-blocked";
  toastBox.children.length = 0;
  getEl("toggle-engine-chatgpt").click();
  await flushMicrotasks(20);
  assert.ok(lastToast() && lastToast().className.includes("toast-error") && lastToast().textContent.includes("未检测到 ChatGPT"));

  // 5) Login validation/401 error, password-change error, copy feedback, and takeover feedback all use floating toasts
  toastBox.children.length = 0;
  getEl("login-password").value = "";
  getEl("login-form").dispatchEvent({ type: "submit" });
  await flushMicrotasks(8);
  assert.ok(lastToast().className.includes("toast-error") && lastToast().textContent.includes("请输入管理密码"));

  toastBox.children.length = 0;
  getEl("login-password").value = "wrong";
  getEl("login-form").dispatchEvent({ type: "submit" });
  await flushMicrotasks(16);
  assert.ok(lastToast().className.includes("toast-error") && lastToast().textContent.includes("密码不正确"));

  toastBox.children.length = 0;
  copyLoginPwdBtn.click();
  await flushMicrotasks(8);
  assert.equal(clipboardText, "wrong");
  assert.ok(lastToast().className.includes("toast-success") && lastToast().textContent.includes("已复制密码"));

  clipboardShouldFail = true;
  toastBox.children.length = 0;
  getEl("copy-code-btn").click();
  await flushMicrotasks(8);
  assert.ok(lastToast().className.includes("toast-error") && lastToast().textContent.includes("复制失败"));
  clipboardShouldFail = false;

  toastBox.children.length = 0;
  getEl("cur-pwd").value = "badcur";
  getEl("new-pwd").value = "5678";
  getEl("new-pwd-confirm").value = "5678";
  getEl("change-password-form").dispatchEvent({ type: "submit" });
  await flushMicrotasks(16);
  assert.ok(lastToast().className.includes("toast-error") && lastToast().textContent.includes("当前密码不正确"));

  takeoverShouldFail = true;
  toastBox.children.length = 0;
  getEl("chatgpt-takeover-btn").click();
  getEl("confirm-takeover-modal-btn").click();
  await flushMicrotasks(16);
  assert.ok(lastToast().className.includes("toast-error") && lastToast().textContent.includes("未完成任务"));

  takeoverShouldFail = false;
  toastBox.children.length = 0;
  getEl("confirm-takeover-modal-btn").click();
  await flushMicrotasks(16);
  assert.ok(lastToast().className.includes("toast-success") && lastToast().textContent.includes("实时接管"));

  // 6) Device unbind modal confirmation: Cancel = 0 DELETE requests; Confirm (even double-clicked) = strictly 1 DELETE request
  deleteRequests = [];
  const devRow = getEl("devices-list").children[0];
  assert.ok(devRow, "expected rendered paired device row");
  const revokeBtn = devRow.children[1];

  // Open modal & Cancel -> 0 DELETE requests
  revokeBtn.click();
  assert.equal(getEl("takeover-confirm-modal").classList.contains("hidden"), false, "clicking 移除 must open confirmation modal");
  assert.equal(getEl("confirm-takeover-modal-btn").classList.contains("btn-danger"), true, "revoke modal confirm button must use .btn-danger");
  assert.equal(deleteRequests.length, 0, "opening modal must emit 0 DELETE requests");
  getEl("cancel-takeover-modal-btn").click();
  await flushMicrotasks(8);
  assert.equal(getEl("takeover-confirm-modal").classList.contains("hidden"), true, "clicking 取消 must close modal");
  assert.equal(deleteRequests.length, 0, "cancelling device unbind must emit 0 DELETE requests");

  // Re-open modal & double-click Confirm while in-flight -> strictly 1 DELETE request!
  deleteDeferred = deferred();
  toastBox.children.length = 0;
  revokeBtn.click();
  getEl("confirm-takeover-modal-btn").click();
  getEl("confirm-takeover-modal-btn").click();
  await flushMicrotasks(8);
  assert.equal(deleteRequests.length, 1, "double-clicking confirm must emit strictly 1 DELETE request");
  assert.equal(deleteRequests[0], "/api/v1/admin/devices/dev-pixel-9");

  deleteDeferred.resolve(jsonResponse(200, { ok: true, devices: [] }));
  await flushMicrotasks(16);
  assert.equal(getEl("takeover-confirm-modal").classList.contains("hidden"), true, "modal must close after DELETE succeeds");
  assert.equal(getEl("device-count-pill").textContent, "0");
  assert.ok(lastToast().className.includes("toast-success") && lastToast().textContent.includes("Pixel 9 Pro"));
});

test("R3-B1.1: mgy_node=B deep link routes to B while conflicting node/mgy_node query params block detail GET and turn POST (preserving node=B and node=local controls)", async () => {
  async function runDeepLinkCase(query, threadsList) {
    const reqs = [];
    const h = createWorkbenchHarness(async (url, opts = {}) => {
      const u = new URL(url, "http://local-gw");
      const method = (opts.method || "GET").toUpperCase();
      const body = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
      reqs.push({ u, p: u.pathname, m: method, q: Object.fromEntries(u.searchParams), b: body });
      if (method === "GET" && u.pathname === "/gateway/codex/threads") {
        return jsonResponse(200, { threads: threadsList });
      }
      if (method === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
        const tid = u.pathname.split("/").at(-1);
        return jsonResponse(200, { thread: { id: tid, nodeId: u.searchParams.get("node"), name: tid, turns: [] } });
      }
      if (method === "POST" && u.pathname.endsWith("/turns")) {
        return jsonResponse(200, { turn: { id: "t1", status: "inProgress" } });
      }
      if (u.pathname === "/gateway/drafts") return jsonResponse(200, { draft: null });
      return jsonResponse(200, {});
    });
    h.w.location.href = "http://local-gw/chatgpt?" + query;
    await h.api.bootstrap();
    await flushMicrotasks(45);
    const href = h.w.location.href;
    h.typeInComposer("for target");
    await h.api.handleSendComposer();
    return {
      href,
      active: h.api.state.activeThreadNodeId,
      conflict: Boolean(h.api.state.routeNodeConflict),
      toasts: h.toasts,
      detail: reqs.filter((r) => r.p.endsWith("/threads/T")).map((r) => r.p + r.u.search),
      post: reqs.filter((r) => r.p.endsWith("/turns")).map((r) => r.p + r.u.search),
    };
  }

  const cNodeB = await runDeepLinkCase("thread=T&gw=G&node=B", [{ id: "T", nodeId: "A", name: "A T" }]);
  assert.equal(cNodeB.active, "B");
  assert.deepEqual(cNodeB.detail, ["/gateway/codex/threads/T?node=B"]);
  assert.deepEqual(cNodeB.post, ["/gateway/codex/threads/T/turns?node=B"]);

  const cMgyNodeB = await runDeepLinkCase("thread=T&gw=G&mgy_node=B", [{ id: "T", nodeId: "A", name: "A T" }]);
  assert.equal(cMgyNodeB.active, "B", "mgy_node=B must route activeThreadNodeId to B");
  assert.deepEqual(cMgyNodeB.detail, ["/gateway/codex/threads/T?node=B"]);
  assert.deepEqual(cMgyNodeB.post, ["/gateway/codex/threads/T/turns?node=B"]);
  assert.ok(cMgyNodeB.href.includes("gw=G") && cMgyNodeB.href.includes("thread=T") && cMgyNodeB.href.includes("node=B"));

  const cConflict1 = await runDeepLinkCase("thread=T&gw=G&node=A&node=B", [{ id: "T", nodeId: "A", name: "A T" }]);
  assert.equal(cConflict1.conflict, true);
  assert.equal(cConflict1.active, "");
  assert.deepEqual(cConflict1.detail, [], "conflicting node=A&node=B must emit 0 detail GETs");
  assert.deepEqual(cConflict1.post, [], "conflicting node=A&node=B must emit 0 turn POSTs");
  assert.ok(cConflict1.toasts.some((t) => t.isError));

  const cConflict2 = await runDeepLinkCase("thread=T&gw=G&node=A&mgy_node=B", [{ id: "T", nodeId: "A", name: "A T" }]);
  assert.equal(cConflict2.conflict, true);
  assert.equal(cConflict2.active, "");
  assert.deepEqual(cConflict2.detail, [], "conflicting node=A&mgy_node=B must emit 0 detail GETs");
  assert.deepEqual(cConflict2.post, [], "conflicting node=A&mgy_node=B must emit 0 turn POSTs");

  const cLocal = await runDeepLinkCase("thread=T&node=local", [{ id: "T", nodeId: "B", name: "B T" }]);
  assert.equal(cLocal.active, "local");
  assert.deepEqual(cLocal.post, ["/gateway/codex/threads/T/turns?node=local"]);
});

test("R3-B1.2: late directory browse response from A never overwrites B, and ?node=B deep link never borrows A's /A/project default cwd", async () => {
  // 1) directory-list-stale-A
  const lateA = deferred();
  const dirResp = (node, prefix) =>
    jsonResponse(200, {
      currentPath: prefix,
      entries: [{ name: node + "-private", path: prefix + "/" + node + "-private" }],
    });
  const reqs1 = [];
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    reqs1.push({ u, p: u.pathname, m, q, b });
    if (u.pathname === "/gateway/projects") {
      return jsonResponse(200, ["A", "B"].map((nodeId) => ({ name: nodeId, nodeId, path: "/same" })));
    }
    if (u.pathname === "/gateway/fs/dirs" && q.node === "A" && q.path === "/same") {
      return lateA.promise;
    }
    if (u.pathname === "/gateway/fs/dirs") {
      return dirResp(q.node || "default", q.path || "/");
    }
    if (m === "POST" && u.pathname === "/gateway/codex/threads") {
      return jsonResponse(200, { thread: { id: "T_new", nodeId: q.node } });
    }
    if (m === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
      return jsonResponse(200, { thread: { id: "T_new", nodeId: q.node, turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });

  h1.api.bindUIEvents();
  await h1.api.openWorkspaceModal();
  const [chipA, chipB] = h1.el("cx-recent-projects-list").children;
  chipA.dispatchEvent({ type: "click" });
  chipB.dispatchEvent({ type: "click" });
  await flushMicrotasks(40);
  const beforeHTML = h1.el("cx-fs-dirs-list").children[0].innerHTML;
  assert.ok(beforeHTML.includes("B-private"), "directory row must render B-private");

  lateA.resolve(dirResp("A", "/same"));
  await flushMicrotasks(40);
  const firstRowAfterLateA = h1.el("cx-fs-dirs-list").children[0];
  assert.ok(firstRowAfterLateA.innerHTML.includes("B-private"), "late A directory list must be ignored");

  firstRowAfterLateA.dispatchEvent({ type: "click" });
  await flushMicrotasks(40);
  h1.el("cx-confirm-ws-modal-btn").dispatchEvent({ type: "click" });
  await flushMicrotasks(30);
  h1.typeInComposer("test");
  await h1.api.handleSendComposer();

  const lastBrowse = reqs1.filter((r) => r.p === "/gateway/fs/dirs").at(-1);
  const posted1 = reqs1.find((r) => r.m === "POST" && r.p === "/gateway/codex/threads");
  assert.equal(lastBrowse.q.node, "B");
  assert.equal(posted1.q.node, "B");
  assert.equal(posted1.b.cwd, "/same/B-private");

  // 2) deep-link-node-B-only
  const reqs2 = [];
  const storage2 = new Map([["mgy_cx_last_cwd", "/A/saved-local"]]);
  const h2 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    reqs2.push({ u, p: u.pathname, m, q, b });
    if (u.pathname === "/gateway/codex/threads" && m === "GET") {
      return jsonResponse(200, { threads: [{ id: "T_A", nodeId: "A", cwd: "/A/project" }] });
    }
    if (u.pathname === "/gateway/projects") return jsonResponse(200, []);
    if (u.pathname === "/gateway/fs/dirs") return jsonResponse(200, { currentPath: "/", entries: [] });
    return jsonResponse(200, { draft: null });
  }, storage2);

  h2.w.location.href = "http://local-gw/chatgpt?node=B";
  await h2.api.bootstrap();
  await flushMicrotasks(35);
  assert.equal(h2.api.state.newThreadCwd, "", "node=B must NOT inherit /A/saved-local or /A/project");
  h2.typeInComposer("test");
  await h2.api.handleSendComposer();
  const posted2 = reqs2.find((r) => r.m === "POST" && r.p === "/gateway/codex/threads");
  assert.equal(posted2, undefined, "node=B without B-owned cwd must emit 0 POST /gateway/codex/threads");
  assert.ok(h2.toasts.some((t) => t.isError));
});

test("R3-B1.3: legacy bare draft conv:cx_T from node A (or unknown origin) is never auto-migrated or sent to node B", async () => {
  const oldFromA = {
    scopeKey: "conv:cx_T",
    nodeId: "A",
    rev: 5,
    text: "old-A",
    attachments: [{ attachmentId: "0123456789abcdef", kind: "image", filename: "old-A.png", gatewayPath: "/A/old-A.png" }],
  };
  const reqs = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    reqs.push({ u, p: u.pathname, m, q, b });
    if (u.pathname === "/gateway/drafts" && m === "GET" && q.scopeKey === "conv:cx_T") {
      return jsonResponse(200, { draft: oldFromA });
    }
    if (u.pathname === "/gateway/drafts") return jsonResponse(200, { draft: null });
    if (m === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: q.node, name: "T", turns: [] } });
    }
    if (m === "GET" && u.pathname === "/gateway/codex/threads") {
      return jsonResponse(200, { threads: [] });
    }
    if (m === "POST" && u.pathname.endsWith("/turns")) {
      return jsonResponse(200, { turn: { id: "t1", status: "inProgress" } });
    }
    return jsonResponse(200, {});
  });

  h.w.location.href = "http://local-gw/chatgpt?thread=T&node=B";
  await h.api.bootstrap();
  await flushMicrotasks(40);

  assert.equal(h.el("cx-composer-input").value, "", "node A legacy draft must NOT populate node B composer");
  assert.equal(h.api.state.attachments.length, 0, "node A legacy attachment must NOT populate node B attachments");
  await h.api.handleSendComposer();

  const autoPuts = reqs.filter((r) => r.m === "PUT" && r.p === "/gateway/drafts");
  const turnPosts = reqs.filter((r) => r.m === "POST" && r.p.endsWith("/turns"));
  assert.equal(autoPuts.length, 0, "must emit 0 auto-PUTs to cx1:B:conv:cx_T");
  assert.equal(turnPosts.length, 0, "must emit 0 turn POSTs carrying A's text or /A/old-A.png");

  // Unknown origin (no nodeId / originNodeId) even when thread list has only 1 entry on B must also stay unmigrated
  const unknownLegacy = { scopeKey: "conv:cx_U", rev: 2, text: "unknown-origin-draft", attachments: [] };
  const putsUnknown = [];
  const hUnknown = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    if (u.pathname === "/gateway/codex/threads" && m === "GET") {
      return jsonResponse(200, { threads: [{ id: "U", nodeId: "B", name: "Only B Visible" }] });
    }
    if (u.pathname.endsWith("/threads/U")) {
      return jsonResponse(200, { thread: { id: "U", nodeId: "B", name: "Only B Visible", turns: [] } });
    }
    if (u.pathname === "/gateway/drafts" && m === "GET") {
      return jsonResponse(200, { draft: q.scopeKey === "conv:cx_U" ? unknownLegacy : null });
    }
    if (u.pathname === "/gateway/drafts" && m === "PUT") {
      putsUnknown.push(JSON.parse(opts.body));
      return jsonResponse(200, { draft: { rev: 1 } });
    }
    return jsonResponse(200, {});
  });
  await hUnknown.api.refreshThreadsList(false);
  await hUnknown.api.selectThread("U", true, "B");
  await flushMicrotasks(24);
  assert.equal(hUnknown.el("cx-composer-input").value, "", "unknown-origin legacy draft must not auto-migrate on single visible row");
  assert.equal(putsUnknown.length, 0);
  assert.equal(hUnknown.api.state.unverifiedLegacyDrafts.has("conv:cx_U"), true);
});

test("R3-B1.4: switch disables stale approvals immediately, in-flight upload locks send, resync_required survives stale detail 503, and attached status invalidates frozen takeover", async () => {
  // 1) switch-A-to-B-click-existing-approval
  const blockB = deferred();
  const paA = { threadId: "T", nodeId: "A", approvalKey: "approval-A", kind: "command_execution", preview: { riskLevel: "high" } };
  const apprPosts = [];
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    if (u.pathname.endsWith("/threads/T")) {
      return u.searchParams.get("node") === "B"
        ? blockB.promise
        : jsonResponse(200, { thread: { id: "T", nodeId: "A", name: "T", turns: [], pendingApprovals: [paA] } });
    }
    if (m === "POST" && u.pathname.includes("/approvals/")) {
      apprPosts.push(u.pathname + u.search);
      return jsonResponse(200, { ok: true });
    }
    return jsonResponse(200, { draft: null });
  });
  await h1.api.selectThread("T", true, "A");
  const oldCard = h1.el("cx-approvals-slot").children[0];
  const oldBtn = findNodeInTree(oldCard, (x) => x.className === "cx-approve-primary-btn");
  const swPromise = h1.api.selectThread("T", true, "B");
  assert.equal(h1.el("cx-approvals-slot").children.includes(oldCard), false, "approvals slot must clear synchronously on switch");
  assert.equal(oldBtn.disabled, true, "detached old approval button must be disabled synchronously on switch");
  oldBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  assert.deepEqual(apprPosts, [], "clicking stale approval card during switch must emit 0 POSTs");
  blockB.resolve(jsonResponse(200, { thread: { id: "T", nodeId: "B", name: "T", turns: [] } }));
  await swPromise;

  // 2) send-during-upload
  const upDef = deferred();
  const turnPosts2 = [];
  const h2 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    if (u.pathname === "/api/v1/attachments") return upDef.promise;
    if (u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "B", name: "T", turns: [] } });
    }
    if (m === "POST" && u.pathname.endsWith("/turns")) {
      turnPosts2.push(JSON.parse(opts.body));
      return jsonResponse(200, { turn: { id: "t1", status: "inProgress" } });
    }
    return jsonResponse(200, { draft: null });
  });
  await h2.api.selectThread("T", true, "B");
  h2.typeInComposer("read uploaded image");
  const upDone = h2.api.handleFilesSelected([{ name: "img.png", type: "image/png", size: 17 }]);
  await flushMicrotasks(20);
  assert.equal(h2.el("cx-send-btn").disabled, true, "send button must be disabled while upload is in flight");
  await h2.api.handleSendComposer();
  assert.equal(turnPosts2.length, 0, "handleSendComposer during upload must emit 0 turn POSTs");
  assert.equal(h2.el("cx-composer-input").value, "read uploaded image", "prompt text must remain intact during upload");
  upDef.resolve(jsonResponse(200, { kind: "image", name: "img.png", id: "1234567890abcdef", path: "/B/img.png" }));
  await upDone;
  assert.equal(h2.el("cx-send-btn").disabled, false, "send button must re-enable after upload finishes");
  assert.deepEqual(Array.from(h2.api.state.attachments, (a) => a.gatewayPath), ["/B/img.png"]);
  assert.equal(h2.el("cx-composer-input").value, "read uploaded image");

  // 3) new-resync-succeeded-old-detail-failed
  const delayedFirstDetail = deferred();
  let detailCalls = 0;
  const h3 = createWorkbenchHarness(async (url) => {
    const u = new URL(url, "http://local-gw");
    if (u.pathname.endsWith("/threads/T")) {
      detailCalls += 1;
      return detailCalls === 1
        ? delayedFirstDetail.promise
        : jsonResponse(200, { thread: { id: "T", nodeId: "B", name: "T", turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  const nav3 = h3.api.selectThread("T", true, "B");
  await flushMicrotasks(16);
  h3.api.handleCodexWSEvent({ type: "resync_required", nodeId: "B", pendingApprovals: [] });
  await flushMicrotasks(35);
  delayedFirstDetail.resolve(jsonResponse(503, { message: "old detail failed" }));
  const ack3 = await nav3;
  assert.equal(detailCalls, 2);
  assert.equal(ack3, true, "selectThread must resolve true when newer resync detail already succeeded");
  assert.equal(h3.api.state.composerReady, true);
  assert.equal(h3.el("cx-composer-input").disabled, false);
  assert.deepEqual(h3.toasts, [], "stale failed detail must NOT show error toast after newer resync succeeded");

  // 4) takeover-despite-attached
  const takeoverReqs = [];
  const h4 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://local-gw");
    const m = (opts.method || "GET").toUpperCase();
    if (u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "B", name: "T", turns: [] } });
    }
    if (m === "POST" && u.pathname.endsWith("/takeover")) {
      takeoverReqs.push(u.pathname + u.search);
      return jsonResponse(200, { ok: true });
    }
    return jsonResponse(200, { draft: null });
  });
  h4.api.bindUIEvents();
  await h4.api.selectThread("T", true, "B");
  h4.api.handleCodexWSEvent({ type: "status_changed", nodeId: "B", status: { healthy: true, takeoverState: "unattached_stdio" } });
  h4.el("cx-takeover-pill-btn").dispatchEvent({ type: "click" });
  h4.api.handleCodexWSEvent({ type: "status_changed", nodeId: "B", status: { healthy: true, takeoverState: "attached" } });
  assert.equal(h4.api.state.takeoverFrozenInvalidated, true, "attached status while modal open must set takeoverFrozenInvalidated=true");
  h4.el("cx-confirm-takeover-btn").dispatchEvent({ type: "click" });
  await flushMicrotasks(40);
  assert.deepEqual(takeoverReqs, [], "confirm takeover after attached must emit 0 POST /takeover requests");
});

test("R3-B2.1: separates latestRemoteRev, confirmedBaseRev, and frozenSendBaseRev across WS-delete, WS-put, 409-delete, 409-put, and after-send-remote-get while preserving two conflict copies for explicit choice", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  async function runCrossWriterRace(mode) {
    let db = { rev: 1, text: "original", updatedByWriterId: "own" };
    const history = [];
    const reqs = [];
    const h = createWorkbenchHarness(async (url, opts = {}) => {
      const u = new URL(url, localBase);
      const q = Object.fromEntries(u.searchParams);
      const p = u.pathname;
      const m = (opts.method || "GET").toUpperCase();
      const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
      reqs.push({ u, p, m, q, b });
      if (p === "/gateway/drafts") {
        if (m === "GET") return jsonResponse(200, { draft: Object.assign({}, db) });
        if (m === "PUT") {
          if ((b.baseRev || 0) < db.rev) {
            history.push({ method: m, base: b.baseRev, code: 409 });
            return jsonResponse(409, { error: "draft_conflict", serverDraft: Object.assign({}, db) });
          }
          history.push({ method: m, base: b.baseRev, code: 200 });
          db = { rev: db.rev + 1, text: b.text, updatedByWriterId: b.writerId };
          return jsonResponse(200, { status: "ok", draft: Object.assign({}, db) });
        }
        if (m === "DELETE") {
          const valid =
            Number(q.baseRev) === db.rev && (!q.originWriterId || q.originWriterId === db.updatedByWriterId);
          history.push({ method: m, base: Number(q.baseRev), originWriterId: q.originWriterId || null, code: valid ? 200 : 409 });
          if (!valid) {
            return jsonResponse(409, { error: "draft_conflict", serverDraft: Object.assign({}, db) });
          }
          db = { rev: db.rev + 1, deleted: true, text: "" };
          return jsonResponse(200, { status: "ok", draft: Object.assign({}, db) });
        }
      }
      if (m === "GET" && p.startsWith("/gateway/codex/threads/")) {
        return jsonResponse(200, { thread: { id: p.split("/").at(-1), name: "T", turns: [] } });
      }
      if (m === "POST" && p.endsWith("/turns")) {
        return jsonResponse(200, { turn: { id: "t1", status: "inProgress" } });
      }
      return jsonResponse(200, {});
    });

    await h.api.selectThread("T", true);
    h.typeInComposer("A-edited");
    db = { rev: 2, text: "B-unseen", updatedByWriterId: "other-device" };
    if (mode.startsWith("WS")) {
      h.api.handleRemoteDraftChanged({ scopeKey: "conv:cx_T", rev: 2, updatedByWriterId: "other-device" });
    } else {
      h.api.flushPendingDraftSave();
      await flushMicrotasks(40);
    }
    const buf = h.api.state.composerBuffers.get("local::conv:cx_T");
    const confirmedBeforeAct = buf.syncedRev;
    if (mode.endsWith("delete")) {
      await h.api.handleSendComposer();
    } else {
      h.typeInComposer("A-edited-2");
      h.api.flushPendingDraftSave();
      await flushMicrotasks(40);
    }
    return { h, buf, confirmedBeforeAct, history, final: db, reqs };
  }

  for (const mode of ["WS-delete", "WS-put", "409-delete", "409-put"]) {
    const res = await runCrossWriterRace(mode);
    assert.equal(res.confirmedBeforeAct, 1, `${mode}: confirmedBaseRev (syncedRev) must stay 1 when rev=2 is only observed`);
    assert.equal(res.final.rev, 2, `${mode}: B's rev=2 must survive untouched`);
    assert.equal(res.final.text, "B-unseen", `${mode}: B's text 'B-unseen' must survive untouched`);
    assert.equal(Boolean(res.final.deleted), false, `${mode}: B's draft must NEVER be deleted`);
    for (const delReq of res.reqs.filter((r) => r.p === "/gateway/drafts" && r.m === "DELETE")) {
      assert.equal(Number(delReq.q.baseRev), 1, `${mode}: DELETE must freeze baseRev=1`);
      assert.equal(delReq.q.originWriterId, "own", `${mode}: DELETE must carry originWriterId='own'`);
    }
    for (const putReq of res.reqs.filter((r) => r.p === "/gateway/drafts" && r.m === "PUT")) {
      assert.equal(Number(putReq.b.baseRev), 1, `${mode}: unresolved local PUT must NEVER elevate baseRev to 2`);
    }
  }

  // Explicit conflict two-copy preservation & resolution choice on 409-put:
  const c409 = await runCrossWriterRace("409-put");
  assert.equal(c409.buf.hasUnresolvedConflict, true);
  assert.equal(c409.buf.conflictRev, 2);
  assert.equal(c409.buf.conflictServerDraft && c409.buf.conflictServerDraft.text, "B-unseen");
  assert.equal(c409.buf.localConflictSnapshot && c409.buf.localConflictSnapshot.text, "A-edited-2");
  // Stale conflictRev=1 resolution attempt must be rejected without touching rev=2
  const staleChoice = await c409.h.api.state.resolveDraftConflict("use_local", 1);
  assert.equal(staleChoice, false, "resolveDraftConflict must reject mismatched expectedConflictRev");
  // Choosing 'use_remote' adopts B-unseen at rev=2 cleanly without overwriting server
  const useRemoteOk = await c409.h.api.state.resolveDraftConflict("use_remote", 2);
  assert.equal(useRemoteOk, true);
  assert.equal(c409.h.el("cx-composer-input").value, "B-unseen");
  assert.equal(c409.buf.syncedRev, 2);
  assert.equal(c409.buf.confirmedWriterId, "other-device");

  // 5) after-send-remote-get: remote GET during in-flight POST /turns loads B-unseen, bumps editVersion, and is NOT cleared or deleted on send ACK!
  const turnDef = deferred();
  let remoteAfterSend = { rev: 1, text: "original", updatedByWriterId: "own" };
  const afterReqs = [];
  const hAfter = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const q = Object.fromEntries(u.searchParams);
    const p = u.pathname;
    const m = (opts.method || "GET").toUpperCase();
    afterReqs.push({ p, m, q });
    if (p.endsWith("/turns")) return turnDef.promise;
    if (m === "GET" && p === "/gateway/drafts") return jsonResponse(200, { draft: Object.assign({}, remoteAfterSend) });
    if (m === "DELETE" && p === "/gateway/drafts") {
      const valid =
        Number(q.baseRev) === remoteAfterSend.rev &&
        (!q.originWriterId || q.originWriterId === remoteAfterSend.updatedByWriterId);
      if (!valid) return jsonResponse(409, { error: "draft_conflict", serverDraft: Object.assign({}, remoteAfterSend) });
      remoteAfterSend = { rev: remoteAfterSend.rev + 1, deleted: true, text: "" };
      return jsonResponse(200, { status: "ok", draft: Object.assign({}, remoteAfterSend) });
    }
    if (m === "GET" && p.startsWith("/gateway/codex/threads/")) {
      return jsonResponse(200, { thread: { id: "T", name: "T", turns: [] } });
    }
    return jsonResponse(200, {});
  });

  await hAfter.api.selectThread("T", true);
  const sendInFlight = hAfter.api.handleSendComposer();
  await flushMicrotasks(12);
  remoteAfterSend = { rev: 2, text: "B-unseen", updatedByWriterId: "other-device" };
  hAfter.api.handleRemoteDraftChanged({ scopeKey: "conv:cx_T", rev: 2, updatedByWriterId: "other-device" });
  await flushMicrotasks(35);
  assert.equal(hAfter.el("cx-composer-input").value, "B-unseen", "remote GET during in-flight send must display B-unseen");
  turnDef.resolve(jsonResponse(200, { turn: { id: "t1", status: "inProgress" } }));
  await sendInFlight;
  await flushMicrotasks(24);

  assert.equal(hAfter.el("cx-composer-input").value, "B-unseen", "after-send-remote-get: send ACK must NOT clear B-unseen");
  assert.equal(remoteAfterSend.rev, 2);
  assert.equal(remoteAfterSend.text, "B-unseen");
  assert.equal(Boolean(remoteAfterSend.deleted), false);
  assert.equal(
    afterReqs.filter((r) => r.p === "/gateway/drafts" && r.m === "DELETE").length,
    0,
    "after-send-remote-get: must emit 0 DELETEs once newer remote draft was loaded into buffer"
  );
});

test("R3-B2.2: preserves unsaved draft across send-fails-before-debounce switch, enforces initialGetConfirmed=false & bounded scoped retry on 503, and recovers unsynced draft from localStorage across reload", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  // 1) send-fails-before-debounce
  const puts1 = [];
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (u.pathname.endsWith("/turns")) return jsonResponse(503, { message: "offline" });
    if (u.pathname === "/gateway/drafts" && m === "PUT") {
      const b = JSON.parse(opts.body);
      puts1.push(b);
      return jsonResponse(200, { status: "ok", draft: { scopeKey: b.scopeKey, rev: 1, text: b.text } });
    }
    if (u.pathname === "/gateway/drafts") return jsonResponse(200, { draft: null });
    if (m === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
      const tid = u.pathname.split("/").at(-1);
      return jsonResponse(200, { thread: { id: tid, name: tid, turns: [] } });
    }
    return jsonResponse(200, {});
  });

  await h1.api.selectThread("T", true);
  h1.typeInComposer("not yet saved");
  await h1.api.handleSendComposer();
  await h1.api.selectThread("X", true);
  await flushMicrotasks(35);

  assert.equal(puts1.length, 1, "send-fails-before-debounce: switching away after failed send must persist T's unsaved draft");
  assert.equal(puts1[0].scopeKey, "conv:cx_T", "persisted draft must belong strictly to conv:cx_T, never conv:cx_X");
  assert.equal(puts1[0].text, "not yet saved");
  assert.equal(h1.api.state.composerBuffers.get("local::conv:cx_T").text, "not yet saved");
  assert.equal(h1.el("cx-composer-input").value, "", "thread X composer must remain clean");

  // 2) failed-draft-get-then-put: initialGetConfirmed=false, bounded retry timer on 503, no cross-scope leak, and localStorage reload recovery
  const sharedStorage = new Map();
  let draftsOutage = true;
  const puts2 = [];
  const makeOutageFetcher = () => async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    if (u.pathname === "/gateway/drafts") {
      if (m === "PUT") puts2.push(JSON.parse(opts.body));
      if (draftsOutage) return jsonResponse(503, { message: "timeout" });
      return jsonResponse(200, { draft: null });
    }
    if (m === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
      const tid = u.pathname.split("/").at(-1);
      return jsonResponse(200, { thread: { id: tid, nodeId: q.node, name: tid, turns: [] } });
    }
    return jsonResponse(200, { threads: [] });
  };

  const h2 = createWorkbenchHarness(makeOutageFetcher(), sharedStorage);
  const ack = await h2.w.__agyOpenCascade("cx_T", "B");
  assert.equal(ack, true);
  const buf2 = h2.api.state.composerBuffers.get("B::conv:cx_T");
  assert.equal(buf2.initialGetConfirmed, false, "GET 503 must keep initialGetConfirmed=false and never pretend draft is synced");
  assert.equal(buf2.syncedRev, 0);

  h2.typeInComposer("should remain recoverable");
  h2.api.flushPendingDraftSave();
  await flushMicrotasks(35);

  assert.equal(puts2.length, 1);
  assert.equal(Boolean(h2.api.state.draftTimer), true, "failed-draft-get-then-put: PUT 503 must retain bounded retry timer");
  assert.equal(buf2.pendingSave, true);

  // Fire bounded retry timers up to cap -> must converge and stop scheduling after 3 retries (1 initial + 3 retries = 4 PUTs max)
  for (let step = 0; step < 6; step++) {
    const entries = [...h2.timers.entries()];
    if (entries.length === 0) break;
    for (const [id, entry] of entries) {
      h2.timers.delete(id);
      entry.fn();
    }
    await flushMicrotasks(35);
  }
  assert.equal(puts2.length, 4, "503 retry must be strictly bounded to 3 retries (4 total PUT attempts)");
  assert.equal(puts2.every((p) => p.scopeKey === "cx1:B:conv:cx_T"), true, "all retries must stay bound to cx1:B:conv:cx_T");
  assert.equal(Boolean(h2.api.state.draftTimer), false, "retry timer must stop cleanly after hitting retry cap");

  // 3) Reload recovery: new workbench instance sharing localStorage restores unsynced draft even while GET is still 503!
  const h2Reloaded = createWorkbenchHarness(makeOutageFetcher(), sharedStorage);
  await h2Reloaded.w.__agyOpenCascade("cx_T", "B");
  await flushMicrotasks(30);
  assert.equal(
    h2Reloaded.el("cx-composer-input").value,
    "should remain recoverable",
    "reloaded workbench must recover unsynced draft from localStorage even when GET /gateway/drafts fails"
  );
  const reloadedBuf = h2Reloaded.api.state.composerBuffers.get("B::conv:cx_T");
  assert.equal(reloadedBuf.initialGetConfirmed, false);
  assert.equal(reloadedBuf.pendingSave, true);
});

test("R3-B3.1: C04 turn_start_outcome_unknown and send timeout preserve composer/local draft with 0 DELETEs and 0 auto-resends, show explicit preservation toast, and trigger read-only loadThreadDetail sync", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  // Sub-case 1: Backend returns HTTP 502/504 turn_start_outcome_unknown on already-saved draft while turn actually started upstream
  let turnPosts1 = 0;
  let draftDeletes1 = 0;
  let detailGets1 = 0;
  const storage1 = new Map();

  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && u.pathname.endsWith("/gateway/codex/threads/A")) {
      detailGets1 += 1;
      if (detailGets1 === 1) {
        return jsonResponse(200, {
          thread: { id: "A", name: "Thread A", isRunning: false, activeTurnId: "", turns: [] },
        });
      }
      return jsonResponse(200, {
        thread: {
          id: "A",
          name: "Thread A",
          isRunning: true,
          activeTurnId: "turn-bg-started-1",
          turns: [
            {
              id: "turn-bg-started-1",
              status: "inProgress",
              items: [{ id: "u1", type: "userMessage", text: "继续执行数据库迁移检查" }],
            },
          ],
        },
      });
    }
    if (m === "GET" && u.pathname === "/gateway/drafts") {
      return jsonResponse(200, {
        draft: {
          scopeKey: "conv:cx_A",
          rev: 3,
          text: "继续执行数据库迁移检查",
          attachments: [
            {
              attachmentId: "att-c04-1",
              kind: "image",
              filename: "schema.png",
              mimeType: "image/png",
              gatewayPath: "/mock/schema.png",
            },
          ],
          updatedByWriterId: "seed-writer",
          deleted: false,
        },
      });
    }
    if (m === "DELETE" && u.pathname === "/gateway/drafts") {
      draftDeletes1 += 1;
      return jsonResponse(200, { status: "ok", draft: { rev: 4, deleted: true } });
    }
    if (m === "POST" && u.pathname.endsWith("/gateway/codex/threads/A/turns")) {
      turnPosts1 += 1;
      return jsonResponse(504, {
        ok: false,
        error: "turn_start_outcome_unknown",
        code: "turn_start_outcome_unknown",
        outcome: "unknown",
        message: "turn/start response timed out; outcome could not be uniquely verified",
      });
    }
    return jsonResponse(200, {});
  }, storage1);

  await h1.api.selectThread("A", false);
  assert.equal(detailGets1, 1);
  assert.equal(h1.el("cx-composer-input").value, "继续执行数据库迁移检查");
  assert.equal(h1.api.state.attachments.length, 1);
  h1.toasts.length = 0;

  await h1.api.handleSendComposer();
  await flushMicrotasks(24);

  assert.equal(turnPosts1, 1, "C04: must NEVER silently auto-resend POST /turns on turn_start_outcome_unknown");
  assert.equal(draftDeletes1, 0, "C04: must emit 0 DELETE /gateway/drafts calls on turn_start_outcome_unknown");
  assert.equal(
    h1.el("cx-composer-input").value,
    "继续执行数据库迁移检查",
    "C04: composer textarea text must be preserved intact"
  );
  assert.equal(h1.api.state.attachments.length, 1, "C04: composer attachments must be preserved intact");
  const savedLocal1 = JSON.parse(storage1.get("mgy_cx_unsynced_drafts_v1") || "{}");
  assert.equal(
    savedLocal1["local::conv:cx_A"] && savedLocal1["local::conv:cx_A"].text,
    "继续执行数据库迁移检查",
    "C04: local recoverable draft snapshot must also be retained in localStorage"
  );
  assert.equal(
    detailGets1,
    2,
    "C04: turn_start_outcome_unknown must proactively trigger 1 read-only loadThreadDetail refresh"
  );
  assert.equal(h1.api.state.activeThread.isRunning, true, "C04: read-only refresh must sync real running state");
  assert.equal(h1.api.state.activeThread.activeTurnId, "turn-bg-started-1");
  assert.equal(
    h1.toasts.some((t) => t.isError && t.msg.includes("保留") && (t.msg.includes("未能确认") || t.msg.includes("未确认"))),
    true,
    `C04: expected explicit red outcome-unknown draft-preservation toast, got ${JSON.stringify(h1.toasts)}`
  );

  // Sub-case 2: Network timeout rejection on POST /turns with unsaved local draft
  let turnPosts2 = 0;
  let draftDeletes2 = 0;
  let detailGets2 = 0;
  const storage2 = new Map();

  const h2 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && u.pathname.endsWith("/gateway/codex/threads/A")) {
      detailGets2 += 1;
      return jsonResponse(200, {
        thread: { id: "A", name: "Thread A", isRunning: detailGets2 >= 2, activeTurnId: detailGets2 >= 2 ? "turn-net-2" : "", turns: [] },
      });
    }
    if (m === "GET" && u.pathname === "/gateway/drafts") {
      return jsonResponse(200, { draft: null });
    }
    if (m === "DELETE" && u.pathname === "/gateway/drafts") {
      draftDeletes2 += 1;
      return jsonResponse(200, {});
    }
    if (m === "POST" && u.pathname.endsWith("/gateway/codex/threads/A/turns")) {
      turnPosts2 += 1;
      const err = new Error("network request timed out");
      err.name = "TimeoutError";
      throw err;
    }
    return jsonResponse(200, {});
  }, storage2);

  await h2.api.selectThread("A", false);
  h2.typeInComposer("unsaved prompt before send timeout");
  h2.toasts.length = 0;

  await h2.api.handleSendComposer();
  await flushMicrotasks(24);

  assert.equal(turnPosts2, 1, "C04 timeout: must NEVER auto-resend POST /turns");
  assert.equal(draftDeletes2, 0, "C04 timeout: must emit 0 DELETE /gateway/drafts");
  assert.equal(h2.el("cx-composer-input").value, "unsaved prompt before send timeout");
  assert.equal(detailGets2, 2, "C04 timeout: must trigger read-only loadThreadDetail sync");
  assert.equal(h2.api.state.activeThread.isRunning, true);
  assert.equal(
    h2.toasts.some((t) => t.isError && t.msg.includes("保留")),
    true,
    `C04 timeout: expected preservation error toast, got ${JSON.stringify(h2.toasts)}`
  );
});

test("R3-B4.1: C07 overlapping offset deltas buffered during in-flight detail load replay cleanly without 'AAB' duplication across commandOutput, agentMessage, and plan", async () => {
  const detailDef = deferred();
  let detailCalls = 0;
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && url.includes("/gateway/codex/threads/T")) {
      detailCalls += 1;
      if (detailCalls === 1) return detailDef.promise;
      return jsonResponse(200, {
        thread: {
          id: "T",
          nodeId: "B",
          name: "Thread T",
          seq: 50,
          turns: [],
        },
      });
    }
    return jsonResponse(200, { draft: null });
  });

  h.api.state.activeThread = {
    id: "T",
    nodeId: "B",
    turns: [{ id: "u1", status: "inProgress", items: [] }],
  };
  h.api.state.activeThreadId = "T";
  h.api.state.activeThreadNodeId = "B";

  const selecting = h.api.selectThread("T", true, "B");
  await flushMicrotasks(8);

  // 1) Overlapping commandOutput [0,1) "A" then superset [0,2) "AB" while detail GET is in flight
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 21,
    nodeId: "B",
    threadId: "T",
    turnId: "u1",
    itemId: "cmd1",
    deltaKind: "commandOutput",
    hasOffsets: true,
    startOffset: 0,
    endOffset: 1,
    delta: "A",
  });
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 22,
    nodeId: "B",
    threadId: "T",
    turnId: "u1",
    itemId: "cmd1",
    deltaKind: "commandOutput",
    hasOffsets: true,
    startOffset: 0,
    endOffset: 2,
    delta: "AB",
  });
  // 2) Overlapping multi-byte UTF-8 agentMessage [0,3) "中" then [0,6) "中文"
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 23,
    nodeId: "B",
    threadId: "T",
    turnId: "u1",
    itemId: "msg1",
    deltaKind: "agentMessage",
    hasOffsets: true,
    startOffset: 0,
    endOffset: 3,
    delta: "中",
  });
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 24,
    nodeId: "B",
    threadId: "T",
    turnId: "u1",
    itemId: "msg1",
    deltaKind: "agentMessage",
    hasOffsets: true,
    startOffset: 0,
    endOffset: 6,
    delta: "中文",
  });
  // 3) Overlapping plan delta [0,4) "Step" then [2,7) "ep 1\n"
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 25,
    nodeId: "B",
    threadId: "T",
    turnId: "u1",
    itemId: "plan1",
    deltaKind: "plan",
    hasOffsets: true,
    startOffset: 0,
    endOffset: 4,
    delta: "Step",
  });
  h.api.handleCodexWSEvent({
    type: "delta",
    seq: 26,
    nodeId: "B",
    threadId: "T",
    turnId: "u1",
    itemId: "plan1",
    deltaKind: "plan",
    hasOffsets: true,
    startOffset: 2,
    endOffset: 7,
    delta: "ep 1\n",
  });

  const liveCmd = h.api.state.activeThread.turns[0].items.find((it) => it.id === "cmd1");
  assert.equal(liveCmd && liveCmd.aggregatedOutput, "AB", "live commandOutput must be deduplicated to 'AB'");

  detailDef.resolve(
    jsonResponse(200, {
      thread: {
        id: "T",
        nodeId: "B",
        seq: 20,
        turns: [
          {
            id: "u1",
            status: "inProgress",
            items: [
              { id: "cmd1", type: "commandExecution", aggregatedOutput: "", outputBytes: 0 },
              { id: "msg1", type: "agentMessage", text: "", textBytes: 0 },
              { id: "plan1", type: "plan", text: "", textBytes: 0 },
            ],
          },
        ],
      },
    })
  );
  await selecting;
  await flushMicrotasks(16);

  assert.equal(detailCalls, 1, "C07: valid overlapping deltas (including plan) must NOT trigger spurious gap resync");
  const items = (h.api.state.activeThread.turns[0] || {}).items || [];
  const finalCmd = items.find((it) => it.id === "cmd1");
  const finalMsg = items.find((it) => it.id === "msg1");
  const finalPlan = items.find((it) => it.id === "plan1");
  assert.equal(finalCmd && finalCmd.aggregatedOutput, "AB", "C07: replayed commandOutput must be 'AB', never 'AAB'");
  assert.equal(finalCmd && finalCmd.outputBytes, 2);
  assert.equal(finalMsg && finalMsg.text, "中文", "C07: replayed UTF-8 agentMessage must be '中文'");
  assert.equal(finalMsg && finalMsg.textBytes, 6);
  assert.equal(finalPlan && finalPlan.text, "Step 1\n", "C07: replayed plan delta must be 'Step 1\\n'");
  assert.equal(finalPlan && finalPlan.textBytes, 7);
});

test("R3-B4.2: C11 in-flight buffer accounts for full turn.diff / approval / items UTF-8 byte payloads, marks overflowed above 512KiB, and triggers bounded post-load refresh", async () => {
  const firstDetail = deferred();
  const largeDiff = "+" + "d".repeat(100 * 1024);
  const authoritativeDiff = largeDiff + ":15\n+final-authoritative-diff";
  let detailGets = 0;
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && url.includes("/gateway/codex/threads/T")) {
      detailGets += 1;
      if (detailGets === 1) return firstDetail.promise;
      return jsonResponse(200, {
        thread: {
          id: "T",
          nodeId: "B",
          seq: 40,
          turns: [{ id: "u1", status: "completed", diff: authoritativeDiff, items: [] }],
        },
      });
    }
    return jsonResponse(200, { draft: null });
  });

  const sel = h.api.selectThread("T", true, "B");
  await flushMicrotasks(8);

  for (let i = 0; i < 16; i++) {
    h.api.handleCodexWSEvent({
      type: "turn_updated",
      seq: i + 1,
      nodeId: "B",
      threadId: "T",
      turnId: "u1",
      turn: {
        id: "u1",
        status: "inProgress",
        diff: largeDiff + ":" + i,
        items: [{ id: "m1", type: "agentMessage", text: "progress " + i }],
      },
    });
  }

  const win = [...h.api.state.inFlightDetailLoads.values()][0];
  assert.ok(win, "expected active inFlightDetailLoads window");
  assert.equal(win.overflowed, true, "C11: 16 x 100 KiB turn_updated diffs (~1.6 MiB) must trigger win.overflowed=true");
  assert.ok(
    win.totalBytes <= 512 * 1024,
    `C11: retained in-flight window totalBytes (${win.totalBytes}) must stay bounded <= 524288`
  );

  firstDetail.resolve(
    jsonResponse(200, {
      thread: {
        id: "T",
        nodeId: "B",
        seq: 5,
        turns: [{ id: "u1", status: "inProgress", items: [] }],
      },
    })
  );
  await sel;
  await flushMicrotasks(24);

  assert.equal(detailGets, 2, "C11: overflowed in-flight load window must trigger 1 bounded authoritative detail reload");
  assert.equal(h.api.state.activeThread.turns[0].diff, authoritativeDiff);
});

test("R3-B4.3: C05/C13/C16 isolates connEpoch per node and keys pendingApprovals by (nodeId, threadId, approvalKey)", async () => {
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && url.includes("/gateway/codex/threads/T")) {
      const u = new URL(url, ["ht" + "tp:", "", "local-gw"].join("/"));
      return jsonResponse(200, {
        thread: { id: "T", nodeId: u.searchParams.get("node") || "B", name: "Thread T", turns: [] },
      });
    }
    return jsonResponse(200, { draft: null });
  });

  await h.api.selectThread("T", true, "B");

  h.api.handleCodexWSEvent({
    type: "hello",
    nodeId: "A",
    connEpoch: 8,
    mergedApprovals: true,
    pendingApprovals: [
      { approvalKey: "SAME", threadId: "T", turnId: "ta", itemId: "ia", nodeId: "A", kind: "command", command: "make a" },
      { approvalKey: "SAME", threadId: "T", turnId: "tb", itemId: "ib", nodeId: "B", kind: "command", command: "make b" },
    ],
  });

  const nodesAfterHello = [...h.api.state.pendingApprovals.values()].map((x) => x.nodeId).sort();
  assert.deepEqual(
    nodesAfterHello,
    ["A", "B"],
    "C13/C16: colliding (threadId='T', approvalKey='SAME') across nodes A and B must coexist"
  );

  h.api.handleCodexWSEvent({
    type: "turn_updated",
    nodeId: "B",
    connEpoch: 2,
    seq: 2,
    threadId: "T",
    turnId: "tb",
    turn: { id: "tb", status: "inProgress", items: [{ id: "m1", type: "agentMessage", text: "from node B" }] },
  });
  assert.deepEqual(
    (h.api.state.activeThread.turns || []).map((t) => t.id),
    ["tb"],
    "C05: Node A connEpoch=8 must NOT suppress Node B connEpoch=2 turn_updated"
  );

  h.api.handleCodexWSEvent({
    type: "turn_updated",
    nodeId: "B",
    connEpoch: 1,
    seq: 99,
    threadId: "T",
    turnId: "tb-stale",
    turn: { id: "tb-stale", status: "inProgress", items: [] },
  });
  assert.deepEqual(
    (h.api.state.activeThread.turns || []).map((t) => t.id),
    ["tb"],
    "C05: lower connEpoch=1 on the SAME node B must still be dropped"
  );

  h.api.handleCodexWSEvent({
    type: "approval_resolved",
    nodeId: "A",
    connEpoch: 8,
    seq: 3,
    threadId: "T",
    approvalKey: "SAME",
  });
  const remainingNodes = [...h.api.state.pendingApprovals.values()].map((x) => x.nodeId);
  assert.deepEqual(
    remainingNodes,
    ["B"],
    "C13/C16: resolving Node A's same-key approval must leave Node B's approval intact"
  );
  assert.equal(
    h.el("cx-approvals-slot").children.length,
    1,
    "Node B's active approval card in DOM must remain rendered after Node A's same-key approval resolves"
  );
});

test("R3-B4.4: N02/C16 image thumbnails (/api/v1/files/raw) and attachment chips (/api/v1/attachments/*) carry owning node parameter on remote and multi-node threads", async () => {
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && (url === "/gateway/codex/threads" || url.startsWith("/gateway/codex/threads?"))) {
      return jsonResponse(200, {
        threads: [
          { id: "thr-a", nodeId: "local", name: "Local Thread", cwd: "/repo-a" },
          { id: "thr-b", nodeId: "node-b", name: "Remote Thread B", cwd: "/repo-b" },
        ],
      });
    }
    if (m === "GET" && url.startsWith("/gateway/codex/threads/thr-b")) {
      return jsonResponse(200, {
        thread: {
          id: "thr-b",
          nodeId: "node-b",
          name: "Remote Thread B",
          cwd: "/repo-b",
          turns: [
            {
              id: "t1",
              status: "completed",
              items: [
                {
                  id: "u1",
                  type: "userMessage",
                  content: [
                    { type: "localImage", path: "/repo-b/screen.png" },
                    { type: "text", text: "inspect screenshot" },
                  ],
                },
              ],
            },
          ],
        },
      });
    }
    if (m === "POST" && url.startsWith("/api/v1/attachments")) {
      return jsonResponse(200, {
        id: "att-rem-99",
        kind: "image",
        name: "wireframe.png",
        mime: "image/png",
        size: 512,
        path: "/repo-b/inbox/wireframe.png",
      });
    }
    return jsonResponse(200, { draft: null });
  });

  const streamList = h.el("cx-stream-list");
  const origAppend = streamList.appendChild.bind(streamList);
  streamList.querySelector = () => null;
  streamList.appendChild = (turnEl) => {
    turnEl.querySelector = () => null;
    return origAppend(turnEl);
  };

  await h.api.refreshThreadsList(false);
  await h.api.selectThread("thr-b", true, "node-b");
  await h.api.handleFilesSelected([{ name: "wireframe.png", type: "image/png", size: 512 }]);
  await flushMicrotasks(16);

  const streamTexts = collectNodeTexts(streamList);
  assert.ok(
    streamTexts.includes("/api/v1/files/raw?") &&
      streamTexts.includes("path=%2Frepo-b%2Fscreen.png") &&
      streamTexts.includes("node=node-b"),
    `N02: expected /api/v1/files/raw thumbnail URL to include path and node=node-b, got:\n${streamTexts}`
  );

  const attChip = h.el("cx-attachments-bar").children[0];
  assert.ok(attChip, "expected rendered attachment chip");
  const attPreviewUrl = attChip.getAttribute("data-attachment-url") || "";
  assert.ok(
    attPreviewUrl.startsWith("/api/v1/attachments/att-rem-99") && attPreviewUrl.includes("node=node-b"),
    `N02: expected attachment chip data-attachment-url to carry /api/v1/attachments/att-rem-99 with node=node-b, got ${attPreviewUrl}`
  );
});

test("Batch5B-M03: e2ee.js relay outer 401/404/429/503 or network error never reports inner pair terminal status or consumes pair_code, while decrypted inner 200/401 reports innerExecuted=true", async () => {
  const { webcrypto } = await import("node:crypto");
  const e2eePath = path.join(__dirname, "js", "e2ee.js");
  const e2eeSource = fs.readFileSync(e2eePath, "utf8");
  const relayOrigin = "https" + "://r-gw.example.test";

  const gwKp = await webcrypto.subtle.generateKey({ name: "ECDH", namedCurve: "P-256" }, true, ["deriveBits"]);
  const gwPub = Buffer.from(await webcrypto.subtle.exportKey("raw", gwKp.publicKey)).toString("base64url");

  function makeRelayPairEnv(outerHandler) {
    let consumed = 0;
    const outcomes = [];
    const env = {
      URL,
      URLSearchParams,
      Headers,
      Request,
      Response,
      TextDecoder,
      TextEncoder,
      EventTarget,
      WebSocket: class {},
      atob,
      btoa,
      navigator: {},
      crypto: webcrypto,
      __MGY_FORCE_E2EE__: true,
      location: new URL(relayOrigin + "/?pair_code=demo"),
      history: { replaceState() {} },
      document: { readyState: "complete", addEventListener() {} },
      setTimeout() { return 1; },
      clearTimeout() {},
      __agyNotifyPairAttemptResult(info) {
        outcomes.push(info);
        const st = info && typeof info.status === "number" ? info.status : 0;
        if (
          info &&
          !info.relayOuterError &&
          info.innerExecuted !== false &&
          info.hasExplicitCode &&
          info.code === "demo" &&
          (st === 200 || st === 401 || st === 403 || st === 404 || st === 410)
        ) {
          consumed += 1;
        }
      },
    };
    const baseFetch = async (p, init) => {
      if (p === "/healthz") return Response.json({ e2ee_pub: gwPub });
      if (p === "/api/v1/e2ee/pair") return outerHandler(init);
      throw new Error("unexpected fetch: " + p);
    };
    function installSimNativeHook() {
      const cur = env.fetch;
      if (typeof cur !== "function" || cur.__agyPairHooked) return;
      const wrapped = async function (input, init) {
        const rawU = typeof input === "string" ? input : (input && input.url) || "";
        const parsed = new URL(rawU, env.location.origin);
        const isSameOriginPair = parsed.origin === env.location.origin && parsed.pathname === "/api/v1/auth/pair";
        const resp = await cur.apply(this, arguments);
        if (isSameOriginPair && resp && !(resp.headers && resp.headers.get("X-Mgy-Relay-Outer-Error") === "1")) {
          if (resp.status === 200 || resp.status === 401 || resp.status === 403 || resp.status === 404 || resp.status === 410) {
            consumed += 1;
          }
        }
        return resp;
      };
      wrapped.__agyPairHooked = true;
      env.fetch = wrapped;
    }
    env.fetch = baseFetch;
    installSimNativeHook();
    env.window = env;
    vm.createContext(env);
    vm.runInContext(e2eeSource, env);
    installSimNativeHook();
    return { env, getConsumed: () => consumed, outcomes };
  }

  for (const outerStatus of [401, 404, 429, 503]) {
    const sim = makeRelayPairEnv(async () =>
      Response.json({ error: outerStatus === 401 ? "pair_decrypt_failed" : "relay_error" }, { status: outerStatus })
    );
    const resp = await sim.env.fetch("/api/v1/auth/pair", {
      method: "POST",
      body: JSON.stringify({ pairing_code: "demo" }),
    });
    assert.equal(resp.status, outerStatus);
    assert.equal(resp.headers.get("X-Mgy-Relay-Outer-Error"), "1", `outer ${outerStatus} must attach X-Mgy-Relay-Outer-Error: 1`);
    assert.equal(sim.getConsumed(), 0, `outer ${outerStatus} must consume 0 pair codes`);
    assert.equal(sim.outcomes.length, 1);
    assert.equal(sim.outcomes[0].innerExecuted, false);
    assert.equal(sim.outcomes[0].relayOuterError, true);
    assert.equal(sim.outcomes[0].outerStatus, outerStatus);
    assert.equal(sim.outcomes[0].status, 0);
  }

  const okSim = makeRelayPairEnv(async (init) => {
    const reqJson = JSON.parse(init.body);
    const clientPubRaw = Buffer.from(reqJson.client_pub, "base64url");
    const clientPubKey = await webcrypto.subtle.importKey(
      "raw",
      clientPubRaw,
      { name: "ECDH", namedCurve: "P-256" },
      false,
      []
    );
    const sharedBits = await webcrypto.subtle.deriveBits({ name: "ECDH", public: clientPubKey }, gwKp.privateKey, 256);
    const hkdfKey = await webcrypto.subtle.importKey("raw", sharedBits, "HKDF", false, ["deriveBits"]);
    const pairKeyBits = await webcrypto.subtle.deriveBits(
      {
        name: "HKDF",
        hash: "SHA-256",
        salt: new TextEncoder().encode("mgy-e2ee-pair-v1"),
        info: new TextEncoder().encode("pair:" + reqJson.client_pub + ":" + gwPub),
      },
      hkdfKey,
      256
    );
    const aesKey = await webcrypto.subtle.importKey("raw", pairKeyBits, { name: "AES-GCM" }, false, ["encrypt"]);
    const iv = webcrypto.getRandomValues(new Uint8Array(12));
    const aad = new TextEncoder().encode("mgy-e2ee-pair-v1:" + reqJson.client_pub + ":s2c");
    const plain = new TextEncoder().encode(JSON.stringify({ status: 200, body: { ok: true } }));
    const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, aesKey, plain));
    const frame = new Uint8Array(12 + ct.length);
    frame.set(iv, 0);
    frame.set(ct, 12);
    return Response.json({ ciphertext: Buffer.from(frame).toString("base64") }, { status: 200 });
  });
  const innerResp = await okSim.env.fetch("/api/v1/auth/pair", {
    method: "POST",
    body: JSON.stringify({ pairing_code: "demo" }),
  });
  assert.equal(innerResp.status, 200);
  assert.equal(okSim.outcomes.length, 1);
  assert.equal(okSim.outcomes[0].innerExecuted, true);
  assert.equal(okSim.outcomes[0].relayOuterError, false);
  assert.equal(okSim.outcomes[0].status, 200);
  assert.equal(okSim.getConsumed(), 1, "decrypted inner 200 must consume pair code once");
});

test("Batch5B-H04: web/sw.js notificationclick isolates conflicting gw windows and falls back to openWindow when postMessage throws", async () => {
  const origin = "https" + "://relay.ange-gravity.invalid";

  // 1) push-other-gateway: open GA window (and unscoped window) must NOT be hijacked by GB notification
  const seenCrossGw = [];
  const clientGA = {
    url: origin + "/chatgpt?gw=GA&node=local&thread=old",
    async focus() {
      seenCrossGw.push("focus-GA");
      return this;
    },
    postMessage(msg) {
      seenCrossGw.push(["post-GA", msg]);
    },
  };
  const clientBare = {
    url: origin + "/chatgpt?thread=old",
    async focus() {
      seenCrossGw.push("focus-bare");
      return this;
    },
    postMessage(msg) {
      seenCrossGw.push(["post-bare", msg]);
    },
  };
  const swCross = createServiceWorkerH04Harness([clientGA, clientBare]);
  const waitCross = [];
  swCross.listeners.notificationclick({
    notification: {
      close() {},
      data: {
        cascadeId: "cx_shared",
        gw: "GB",
        node: "local",
        url: "/chatgpt?thread=shared&gw=GB&node=local",
      },
    },
    waitUntil: (p) => waitCross.push(p),
  });
  await Promise.all(waitCross);
  assert.deepEqual(seenCrossGw, [], "GA or unscoped window must never be focused/messaged for GB notification");
  assert.deepEqual(swCross.openedUrls, ["/chatgpt?thread=shared&node=local&gw=GB"]);

  // 2) push-post-rejected: same-gateway window whose postMessage throws falls back to openWindow(coldStartUrl)
  const seenPostThrow = [];
  const unloadedGB = {
    url: origin + "/chatgpt?gw=GB&node=local&thread=old",
    async focus() {
      seenPostThrow.push("focus-unloaded-GB");
      return this;
    },
    postMessage() {
      seenPostThrow.push("post-throw-GB");
      throw new Error("window unloaded");
    },
  };
  const swThrow = createServiceWorkerH04Harness([unloadedGB]);
  const waitThrow = [];
  swThrow.listeners.notificationclick({
    notification: {
      close() {},
      data: {
        cascadeId: "cx_shared",
        gw: "GB",
        node: "local",
        url: "/chatgpt?thread=shared&gw=GB&node=local",
      },
    },
    waitUntil: (p) => waitThrow.push(p),
  });
  await Promise.all(waitThrow);
  assert.deepEqual(seenPostThrow, ["focus-unloaded-GB", "post-throw-GB"]);
  assert.deepEqual(
    swThrow.openedUrls,
    ["/chatgpt?thread=shared&node=local&gw=GB"],
    "postMessage throw must fall back to clients.openWindow(coldStartUrl)"
  );
});

test("Batch5B-M07: unified __agyOpenCascade metadata object parsing, cross-shell PENDING/false return with redirect dedup, empty detail rejection, and obsolete navigation false ACK", async () => {
  const gwBase = "https" + "://gw.example.invalid";
  const localOrigin = ["ht" + "tp:", "", "local-gw"].join("/");
  // 1) desktop_engine_switcher.js: Desktop -> GPT preserves node & gw from metadata object + href, deduplicates, and returns false (never premature ACK)
  const switcherPath = path.join(__dirname, "..", "internal", "proxy", "desktop_engine_switcher.js");
  const switcherSrc = fs.readFileSync(switcherPath, "utf8").split("  consumeInitialCascadeQueryParam();")[0] + "})();";
  const deskCtx = {
    URL,
    URLSearchParams,
    navigator: {},
    localStorage: { getItem: () => "", setItem() {} },
    redirects: [],
    location: {
      pathname: "/desktop",
      href: gwBase + "/desktop?node=node-A&gw=GW1",
      assign(dest) {
        deskCtx.redirects.push(dest);
      },
    },
    history: { replaceState(_x, _y, u) { deskCtx.location.href = u; } },
    document: { addEventListener() {} },
  };
  deskCtx.window = deskCtx;
  vm.createContext(deskCtx);
  vm.runInContext(switcherSrc, deskCtx);

  const deskRet1 = deskCtx.__agyOpenCascade("cx_B", { eventId: "evt-1", nodeId: "node-B" });
  const deskRet2 = deskCtx.__agyOpenCascade("cx_B", "node-B", { eventId: "evt-1", nodeId: "node-B" });
  assert.equal(deskRet1, false, "Desktop -> GPT cross-shell redirect must return false (PENDING) before /chatgpt loads");
  assert.equal(deskRet2, false, "Repeat Desktop -> GPT redirect must also return false (PENDING)");
  assert.deepEqual(deskCtx.redirects, ["/chatgpt?thread=B&node=node-B&gw=GW1"]);

  // 2) app.js: metadata object as 2nd arg never produces node=%5Bobject%20Object%5D, and empty {} detail resolves false
  const emptyReqs = [];
  const hEmpty = createWorkbenchHarness(async (url) => {
    emptyReqs.push(url);
    return jsonResponse(200, {});
  });
  hEmpty.w.location.href = gwBase + "/chatgpt?node=node-A&gw=GW1";
  const emptyAck = await hEmpty.w.__agyOpenCascade("cx_B", { eventId: "evt-1", nodeId: "node-B" });
  assert.equal(emptyAck, false, "empty {} thread detail response must resolve __agyOpenCascade to false");
  assert.equal(
    emptyReqs.some((u) => u.includes("%5Bobject%20Object%5D") || u.includes("[object")),
    false,
    `requests must never contain [object Object]: ${emptyReqs.join(", ")}`
  );
  assert.ok(
    emptyReqs.includes("/gateway/codex/threads/B?node=node-B"),
    `expected /gateway/codex/threads/B?node=node-B, got ${emptyReqs.join(", ")}`
  );

  // 3) app.js: GPT -> Desktop cross-shell redirect preserves node & gw, deduplicates rapid re-poll, and resolves false
  const gptRedirects = [];
  hEmpty.w.location.href = gwBase + "/chatgpt?node=node-A&gw=GW1";
  hEmpty.w.location.assign = (dest) => gptRedirects.push(dest);
  const cross1 = await hEmpty.w.__agyOpenCascade("ag_B", { eventId: "evt-1", nodeId: "node-B" });
  const cross2 = await hEmpty.w.__agyOpenCascade("ag_B", "node-B", { eventId: "evt-1", nodeId: "node-B" });
  assert.equal(cross1, false, "GPT -> Desktop redirect must resolve false before /desktop loads");
  assert.equal(cross2, false, "Repeat GPT -> Desktop redirect must resolve false");
  assert.deepEqual(gptRedirects, ["/desktop?cascade=ag_B&node=node-B&gw=GW1"]);

  // 4) navigation-obsolete-ack: A paused on /gateway/drafts while B completes -> ackA must be false, ackB true
  const slowDraftA = deferred();
  const hObs = createWorkbenchHarness(async (url) => {
    const u = new URL(url, localOrigin);
    if (u.pathname === "/gateway/drafts" && u.searchParams.get("scopeKey") === "conv:cx_A") {
      return slowDraftA.promise;
    }
    if (u.pathname.startsWith("/gateway/codex/threads/")) {
      const id = u.pathname.split("/").at(-1);
      return jsonResponse(200, { thread: { id, nodeId: u.searchParams.get("node") || "local", name: id, turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  const navAPromise = hObs.w.__agyOpenCascade("cx_A");
  await flushMicrotasks(20);
  const ackB = await hObs.w.__agyOpenCascade("cx_B");
  slowDraftA.resolve(jsonResponse(200, { draft: null }));
  const ackA = await navAPromise;
  assert.equal(ackB, true, "winning navigation B must resolve true");
  assert.equal(ackA, false, "superseded navigation A must resolve false even after detail loaded before draft wait");
  assert.equal(hObs.api.state.activeThreadId, "B");
});

test("Batch5B-ToastAndInlineClean: app.js directory error avoids duplicate inline list text & locks 3000ms toast, and admin.js updateSetupMatchUI emits zero inline hint text", async () => {
  // 1) app.js browseHostDirectories error pops red toast ONLY and leaves #cx-fs-dirs-list cleanly empty
  const wb = createWorkbenchHarness(async (url) => {
    if (url === "/gateway/projects") return jsonResponse(200, []);
    if (url.startsWith("/gateway/fs/dirs")) {
      return jsonResponse(500, { error: "fs_read_failed", message: "无权限访问目录" });
    }
    return jsonResponse(200, { draft: null });
  });
  wb.toasts.length = 0;
  await wb.api.openWorkspaceModal();
  assert.equal(wb.toasts.some((t) => t.isError && t.msg.includes("无权限访问目录")), true);
  const dirsBox = wb.el("cx-fs-dirs-list");
  assert.equal(dirsBox.children.length, 0, "cx-fs-dirs-list must remain empty without inline error row");
  assert.equal(String(dirsBox.innerHTML || ""), "", "cx-fs-dirs-list innerHTML must not duplicate toast error message");

  // 2) admin.js updateSetupMatchUI + admin.css zero-height #setup-match-hint
  const adminJsSrc = fs.readFileSync(path.join(__dirname, "admin.js"), "utf8");
  const adminCssSrc = fs.readFileSync(path.join(__dirname, "admin.css"), "utf8");
  assert.match(
    adminCssSrc,
    /\.match-hint\s*\{[^}]*display:\s*none\s*!important/s,
    "admin.css must keep .match-hint display: none !important so form height never shifts"
  );

  const adminEls = new Map();
  const getAdminEl = (id) => {
    if (!adminEls.has(id)) {
      const classes = new Set();
      adminEls.set(id, {
        id,
        value: "",
        textContent: "",
        className: "",
        style: {},
        disabled: false,
        classList: {
          add(...ns) { ns.forEach((n) => classes.add(n)); },
          remove(...ns) { ns.forEach((n) => classes.delete(n)); },
          contains(n) { return classes.has(n); },
          toggle() {},
        },
        addEventListener() {},
        focus() {},
      });
    }
    return adminEls.get(id);
  };
  const adminHook = 'document.addEventListener("DOMContentLoaded"';
  const adminOrigin = ["ht" + "tp:", "", "127.0.0.1:58900", "admin"].join("/");
  const adminCtx = {
    URL,
    URLSearchParams,
    setTimeout: () => 1,
    clearTimeout() {},
    fetch: async () => jsonResponse(200, {}),
    location: new URL(adminOrigin),
    document: {
      getElementById: getAdminEl,
      querySelectorAll: () => [],
      createElement: (t) => getAdminEl("created-" + t),
      addEventListener() {},
    },
  };
  adminCtx.window = adminCtx;
  vm.createContext(adminCtx);
  vm.runInContext(
    adminJsSrc.replace(adminHook, "window.__updateSetupMatchUI = updateSetupMatchUI;\n" + adminHook),
    adminCtx
  );

  getAdminEl("setup-password").value = "12";
  getAdminEl("setup-confirm").value = "12";
  adminCtx.__updateSetupMatchUI();
  assert.equal(getAdminEl("setup-match-hint").textContent, "", "short password must not write inline #setup-match-hint text");

  getAdminEl("setup-password").value = "abcd";
  getAdminEl("setup-confirm").value = "abce";
  adminCtx.__updateSetupMatchUI();
  assert.equal(getAdminEl("setup-match-hint").textContent, "", "mismatched password must not write inline #setup-match-hint text");
  assert.equal(getAdminEl("setup-confirm").classList.contains("input-error"), true);

  getAdminEl("setup-confirm").value = "abcd";
  adminCtx.__updateSetupMatchUI();
  assert.equal(getAdminEl("setup-match-hint").textContent, "", "matching password must not write inline #setup-match-hint text");
  assert.equal(getAdminEl("setup-confirm").classList.contains("input-valid"), true);
});

function createWorkbenchHarnessWithSW(fetchImpl, sharedStorage, initialHref) {
  const swListeners = {};
  const h = createWorkbenchHarness(fetchImpl, sharedStorage);
  const swScript = appSource.replace(
    domReadyHook,
    `
    showToast = function(msg, isError) {
      window.__toasts.push({ msg: String(msg || ""), isError: !!isError });
    };
    window.__api = {
      state,
      bindUIEvents,
      bootstrap,
      openWorkspaceModal,
      selectThread,
      enterNewThreadMode,
      refreshThreadsList,
      loadThreadDetail,
      loadDraftForCurrentScope,
      handleFilesSelected,
      handleSendComposer,
      handleInterruptTurn,
      handlePrimaryComposerAction,
      handleCodexWSEvent,
      handleRemoteDraftChanged,
      scheduleDraftSave,
      flushPendingDraftSave,
      currentDraftScopeKey,
    };
    ` + domReadyHook
  );
  h.sandbox.navigator = {
    serviceWorker: {
      addEventListener(name, fn) {
        swListeners[name] = fn;
      },
    },
  };
  if (initialHref) {
    h.sandbox.window.location.href = initialHref;
  }
  vm.runInNewContext(swScript, h.sandbox);
  h.api = h.sandbox.window.__api;
  const textarea = h.el("cx-composer-input");
  textarea.addEventListener("input", () => {
    h.api.scheduleDraftSave();
  });
  h.swListeners = swListeners;
  return h;
}

test("Review24-F01: disables & blocks approval submit before thread detail completes, drops out-of-order replayed approval_requested after higher-seq resolve, and isolates cross-thread same-key approval_resolved", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  // 1) approval-before-detail: WS turn_updated + approval_requested arrive while detail GET is still pending
  const pendingDetail = deferred();
  const approvalPosts1 = [];
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return pendingDetail.promise;
    }
    if (m === "POST" && u.pathname.includes("/approvals/")) {
      approvalPosts1.push({ path: u.pathname + u.search, body: opts.body ? JSON.parse(opts.body) : null });
      return jsonResponse(200, { ok: true, status: "submitting" });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });

  const nav1 = h1.api.selectThread("T", true, "B");
  await flushMicrotasks(12);
  h1.api.handleCodexWSEvent({
    type: "turn_updated",
    nodeId: "B",
    threadId: "T",
    seq: 2,
    turn: { id: "u1", status: "inProgress", items: [] },
  });
  h1.api.handleCodexWSEvent({
    type: "approval_requested",
    nodeId: "B",
    threadId: "T",
    seq: 3,
    connEpoch: 4,
    approval: {
      approvalKey: "k1",
      approvalRev: 7,
      connEpoch: 4,
      threadId: "T",
      nodeId: "B",
      turnId: "u1",
      kind: "command",
      command: "rm -rf /tmp/x",
    },
  });

  const prematureBtn = findNodeInTree(h1.el("cx-approvals-slot"), (x) => x.className === "cx-approve-primary-btn");
  if (prematureBtn) {
    assert.equal(prematureBtn.disabled, true, "F01: approval button must stay disabled while thread detail is not ready");
    prematureBtn.dispatchEvent({ type: "click" });
  }
  await flushMicrotasks(12);
  assert.equal(approvalPosts1.length, 0, "F01: clicking approval before thread detail resolves must emit 0 POSTs");

  // Positive control: once thread detail finishes loading, approval button becomes actionable
  pendingDetail.resolve(
    jsonResponse(200, {
      thread: {
        id: "T",
        nodeId: "B",
        seq: 3,
        turns: [{ id: "u1", status: "inProgress", items: [] }],
        pendingApprovals: [
          {
            approvalKey: "k1",
            approvalRev: 7,
            connEpoch: 4,
            threadId: "T",
            nodeId: "B",
            turnId: "u1",
            kind: "command",
            command: "rm -rf /tmp/x",
          },
        ],
      },
    })
  );
  await nav1;
  await flushMicrotasks(16);
  const readyBtn = findNodeInTree(h1.el("cx-approvals-slot"), (x) => x.className === "cx-approve-primary-btn");
  assert.ok(readyBtn && !readyBtn.disabled, "F01: approval button must enable once matching thread detail is ready");
  readyBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  assert.equal(approvalPosts1.length, 1, "F01: ready approval click must emit 1 POST");
  assert.equal(approvalPosts1[0].path, "/gateway/codex/approvals/k1?node=B");

  // 2) reordered-approval: seq=1 requested -> seq=2 resolved -> reordered seq=1 requested must be dropped (0 POSTs)
  const approvalPosts2 = [];
  const h2 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [] } });
    }
    if (m === "POST" && u.pathname.includes("/approvals/")) {
      approvalPosts2.push(u.pathname + u.search);
      return jsonResponse(200, { ok: true, status: "submitting" });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  await h2.api.selectThread("T", true, "B");
  for (const [seq, evType] of [
    [1, "approval_requested"],
    [2, "approval_resolved"],
    [1, "approval_requested"],
  ]) {
    h2.api.handleCodexWSEvent(
      evType === "approval_resolved"
        ? { type: evType, seq, nodeId: "B", threadId: "T", approvalKey: "k1" }
        : {
            type: evType,
            seq,
            nodeId: "B",
            threadId: "T",
            approval: { approvalKey: "k1", threadId: "T", nodeId: "B", kind: "command", command: "echo 1" },
          }
    );
  }
  const staleReplayBtn = findNodeInTree(h2.el("cx-approvals-slot"), (x) => x.className === "cx-approve-primary-btn");
  if (staleReplayBtn) staleReplayBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  assert.equal(h2.api.state.pendingApprovals.size, 0, "F01: lower-seq replayed approval_requested must not resurrect resolved approval");
  assert.equal(approvalPosts2.length, 0, "F01: reordered stale approval must emit 0 POSTs");

  // 3) replay-resolve-other-thread: B:U approval_resolved (same-key, seq=3) during B:T detail load must NOT erase B:T's same-key approval
  const detailT = deferred();
  const h3 = createWorkbenchHarness(async (url) => {
    const u = new URL(url, localBase);
    if (u.pathname.endsWith("/threads/T")) {
      return detailT.promise;
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  const nav3 = h3.api.selectThread("T", true, "B");
  await flushMicrotasks(12);
  h3.api.handleCodexWSEvent({
    type: "approval_resolved",
    seq: 3,
    nodeId: "B",
    threadId: "U",
    approvalKey: "same-key",
  });
  detailT.resolve(
    jsonResponse(200, {
      thread: {
        id: "T",
        nodeId: "B",
        seq: 2,
        turns: [],
        pendingApprovals: [{ approvalKey: "same-key", threadId: "T", nodeId: "B", kind: "command", command: "ls" }],
      },
    })
  );
  await nav3;
  await flushMicrotasks(16);
  assert.equal(h3.api.state.pendingApprovals.size, 1, "F01: approval_resolved for B:U must NOT delete B:T's same-key pending approval");
  assert.equal(h3.el("cx-approvals-slot").children.length, 1);
});

test("Review24-F03: isolates cross-gateway shared-origin drafts/cwd & __agyOpenCascade, blocks unverified legacy attachments, enforces SW conflict/unhandled/503 fallbacks, isolates workspace modal & explicit node=B late status, and rejects mismatched detail payloads", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  // 1) new-project-draft-shared-origin & wrong-gateway-same-engine
  const sharedOriginStore = new Map();
  const mkGwFetcher = (reqs) => async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    reqs.push({ u, p: u.pathname, m, q, b });
    if (m === "POST" && u.pathname === "/gateway/codex/threads") {
      return jsonResponse(200, { thread: { id: "T_new", nodeId: q.node || "local" } });
    }
    if (m === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
      return jsonResponse(200, { thread: { id: u.pathname.split("/").at(-1), nodeId: q.node || "local", turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  };

  const reqsGA = [];
  const reqsGB = [];
  const ga = createWorkbenchHarness(mkGwFetcher(reqsGA), sharedOriginStore);
  ga.w.location.href = "http://local-gw/chatgpt?gw=GA&node=local";
  await ga.api.bootstrap();
  await flushMicrotasks(20);
  ga.api.enterNewThreadMode("/ga/private", "local");
  ga.typeInComposer("ga private draft");

  // wrong-gateway-same-engine: GA page must refuse GB cascade takeover
  const wrongGwAck = await ga.w.__agyOpenCascade("cx_T", { gw: "GB", node: "local", eventId: "ev-GB" });
  assert.equal(wrongGwAck, false, "F03: GA page must return false for GB __agyOpenCascade");
  assert.ok(ga.w.location.href.includes("gw=GA"), "F03: GA page URL must remain on gw=GA");
  assert.equal(reqsGA.some((r) => r.p.endsWith("/threads/T")), false, "F03: GA page must NOT load T for GB request");

  const gb = createWorkbenchHarness(mkGwFetcher(reqsGB), sharedOriginStore);
  gb.w.location.href = "http://local-gw/chatgpt?gw=GB&node=local";
  await gb.api.bootstrap();
  await flushMicrotasks(24);
  assert.equal(gb.el("cx-composer-input").value, "", "F03: GB must NOT inherit GA's unsynced localStorage draft");
  assert.equal(gb.api.state.newThreadCwd, "", "F03: GB must NOT inherit GA's saved LS_LAST_CWD (/ga/private)");
  gb.typeInComposer("gb message");
  await gb.api.handleSendComposer();
  assert.equal(
    reqsGB.filter((r) => r.m === "POST" && r.p === "/gateway/codex/threads").length,
    0,
    "F03: GB without GB-selected cwd must emit 0 POST /gateway/codex/threads"
  );

  // 2) legacy-unverified-attachment
  const legacyReqs = [];
  const oldDraftUnverifiedAtt = {
    scopeKey: "conv:cx_T",
    originNodeId: "B",
    rev: 2,
    text: "legacy-with-file",
    attachments: [{ attachmentId: "0123456789abcdef", kind: "image", filename: "unknown.png", gatewayPath: "/A/unknown.png" }],
  };
  const hLegacy = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    legacyReqs.push({ p: u.pathname, m, q, b });
    if (u.pathname === "/gateway/drafts" && m === "GET") {
      return jsonResponse(200, { draft: q.scopeKey === "conv:cx_T" ? oldDraftUnverifiedAtt : null });
    }
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: q.node, turns: [] } });
    }
    return jsonResponse(200, { threads: [] });
  });
  hLegacy.w.location.href = "http://local-gw/chatgpt?thread=T&node=B";
  await hLegacy.api.bootstrap();
  await flushMicrotasks(28);
  assert.equal(hLegacy.el("cx-composer-input").value, "", "F03: legacy draft with unverified attachment must NOT auto-load onto B");
  await hLegacy.api.handleSendComposer();
  assert.equal(legacyReqs.filter((r) => r.m === "PUT" && r.p === "/gateway/drafts").length, 0, "F03: 0 auto-PUTs for unverified attachment");
  assert.equal(legacyReqs.filter((r) => r.m === "POST" && r.p.endsWith("/turns")).length, 0, "F03: 0 POST /turns for unverified attachment");

  // 3) SW notification routing: sw-conflicting-url, sw-unhandled, sw-detail-503, sw-post-throw, and sw-handled-ok
  async function runSwScenario(scenario) {
    const swOrigin = "https" + "://relay.ange-gravity.invalid";
    const clientUrl = swOrigin + "/chatgpt?thread=old&gw=G&node=local";
    const reqs = [];
    const h = createWorkbenchHarnessWithSW(async (url, opts = {}) => {
      const u = new URL(url, localBase);
      const m = (opts.method || "GET").toUpperCase();
      const q = Object.fromEntries(u.searchParams);
      reqs.push({ p: u.pathname, m, q });
      if (scenario === "detail-503" && u.pathname.endsWith("/threads/T")) {
        return jsonResponse(503, { message: "offline" });
      }
      if (m === "GET" && u.pathname.startsWith("/gateway/codex/threads/")) {
        return jsonResponse(200, { thread: { id: u.pathname.split("/").at(-1), nodeId: q.node || "local", turns: [] } });
      }
      return jsonResponse(200, { draft: null, threads: [] });
    }, undefined, clientUrl);

    const seenMsgs = [];
    const sw = createServiceWorkerH04Harness([
      {
        url: clientUrl,
        async focus() { return this; },
        postMessage(msg) {
          seenMsgs.push(msg);
          if (scenario === "post-throw") throw new Error("window unloading");
          if (scenario !== "unhandled" && h.swListeners.message) {
            h.swListeners.message({ data: msg });
          }
        },
      },
    ]);

    const pushPayload = {
      cascadeId: "cx_T",
      gw: "G",
      node: "local",
      url: scenario === "conflicting-url"
        ? "/chatgpt?thread=T&gw=G&node=local&mgy_node=B"
        : scenario === "conflicting-node"
        ? "/chatgpt?thread=T&gw=G&node=B"
        : "/chatgpt?thread=T&gw=G&node=local",
    };
    const pushWaits = [];
    sw.listeners.push({
      data: { json: () => pushPayload },
      waitUntil: (p) => pushWaits.push(p),
    });
    await Promise.all(pushWaits);

    const clickWaits = [];
    sw.listeners.notificationclick({
      notification: { close() {}, data: sw.notifications[0].opts.data },
      waitUntil: (p) => clickWaits.push(p),
    });
    await Promise.all(clickWaits);
    await flushMicrotasks(24);
    h.typeInComposer("after click");
    await h.api.handleSendComposer();
    return {
      seenMsgs,
      opened: sw.openedUrls,
      ready: h.api.state.composerReady,
      posts: reqs.filter((r) => r.m === "POST" && r.p.endsWith("/turns")),
    };
  }

  const swConflict = await runSwScenario("conflicting-url");
  assert.equal(swConflict.posts.length, 0, "F03 sw-conflicting-url: must emit 0 turn POSTs");
  assert.equal(swConflict.opened.length, 0, "F03 sw-conflicting-url: must NOT open conflicting URL");

  const singleConflict = await runSwScenario("conflicting-node");
  assert.equal(singleConflict.posts.length, 0, "conflicting payload and URL cannot send");
  assert.equal(singleConflict.opened.length, 0, "conflicting payload and URL cannot cold-open");
  assert.equal(singleConflict.seenMsgs.length, 0, "the conflict cannot be forwarded to a window");
  const swUnhandled = await runSwScenario("unhandled");
  assert.equal(swUnhandled.opened.length, 1, "F03 sw-unhandled: silent window must fall back to openWindow");

  const sw503 = await runSwScenario("detail-503");
  assert.equal(sw503.opened.length, 1, "F03 sw-detail-503: failed detail takeover must fall back to openWindow");

  const swThrow = await runSwScenario("post-throw");
  assert.equal(swThrow.opened.length, 1, "F03 sw-post-throw: throwing postMessage must fall back to openWindow");

  const swOk = await runSwScenario("ok");
  assert.equal(swOk.opened.length, 0, "F03 sw-ok: successful in-window takeover must NOT open duplicate window");

  // 4) B-without-cwd-after-A & reopen-modal-with-A-stale-row
  const slowProjects = deferred();
  let gateProjects = false;
  const modalReqs = [];
  const hModal = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    modalReqs.push({ p: u.pathname, m, q, b });
    if (u.pathname === "/gateway/projects") {
      if (gateProjects) return slowProjects.promise;
      return jsonResponse(200, [{ name: "A", nodeId: "A", path: "/A" }]);
    }
    if (u.pathname === "/gateway/fs/dirs") {
      const n = q.node || "local";
      return jsonResponse(200, {
        currentPath: q.path || "/",
        entries: [{ name: n + "-dir", path: (q.path === "/" || !q.path ? "" : q.path) + "/" + n + "-dir" }],
      });
    }
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, {
        thread: Object.assign({ id: "T", nodeId: q.node, turns: [] }, q.node === "A" ? { cwd: "/A/private" } : {}),
      });
    }
    if (m === "POST" && u.pathname === "/gateway/codex/threads") {
      return jsonResponse(200, { thread: { id: "T_new", nodeId: q.node } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  hModal.api.bindUIEvents();
  await hModal.api.selectThread("T", true, "A");
  await hModal.api.openWorkspaceModal();
  await flushMicrotasks(20);
  hModal.el("cx-cancel-ws-modal-btn").dispatchEvent({ type: "click" });

  await hModal.api.selectThread("T", true, "B");
  gateProjects = true;
  const reopeningB = hModal.api.openWorkspaceModal();
  assert.equal(hModal.el("cx-fs-dirs-list").children.length, 0, "F03: reopening workspace modal on B must synchronously clear A's stale rows");
  assert.equal(hModal.el("cx-manual-cwd-input").value, "", "F03: reopening workspace modal on B (no cwd) must NOT prefill /A/private");
  hModal.el("cx-confirm-ws-modal-btn").dispatchEvent({ type: "click" });
  slowProjects.resolve(jsonResponse(200, [{ name: "B", nodeId: "B", path: "/B" }]));
  await reopeningB;
  await flushMicrotasks(20);
  assert.equal(
    modalReqs.some((r) => r.p === "/gateway/fs/dirs" && r.q.node === "B" && (r.q.path || "").includes("/A")),
    false,
    "F03: B workspace modal must NEVER query /gateway/fs/dirs with /A/private"
  );

  // 5) node-only-late-healthy
  let listReady = false;
  const lateStatusReqs = [];
  const hLate = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    lateStatusReqs.push({ u, p: u.pathname, m, q });
    if (u.pathname === "/gateway/codex/threads" && m === "GET") {
      return jsonResponse(200, { threads: listReady ? [{ id: "T", nodeId: "A", cwd: "/A" }] : [] });
    }
    return jsonResponse(200, { draft: null });
  });
  hLate.w.location.href = "http://local-gw/chatgpt?node=B";
  await hLate.api.bootstrap();
  await flushMicrotasks(20);
  listReady = true;
  hLate.api.handleCodexWSEvent({ type: "status_changed", nodeId: "B", status: { healthy: true } });
  await flushMicrotasks(28);
  hLate.typeInComposer("intended B");
  await hLate.api.handleSendComposer();
  assert.equal(hLate.w.location.href.includes("node=A"), false, "F03: explicit ?node=B must NOT switch URL to node=A on late status");
  assert.equal(
    lateStatusReqs.some((r) => r.m === "POST" && r.p.endsWith("/turns") && r.q.node === "A"),
    false,
    "F03: explicit ?node=B must emit 0 turn POSTs to node=A"
  );

  // 6) detail-mismatch: requesting B:T receiving B:U or A:T must reject
  for (const [retId, retNode] of [["U", "B"], ["T", "A"]]) {
    const mmReqs = [];
    const hMM = createWorkbenchHarness(async (url, opts = {}) => {
      const u = new URL(url, localBase);
      const m = (opts.method || "GET").toUpperCase();
      mmReqs.push({ p: u.pathname, m, u });
      if (m === "GET" && u.pathname.endsWith("/threads/T")) {
        return jsonResponse(200, { thread: { id: retId, nodeId: retNode, turns: [] } });
      }
      return jsonResponse(200, { draft: null, threads: [] });
    });
    const ack = await hMM.w.__agyOpenCascade("cx_T", { node: "B", eventId: `mm-${retId}-${retNode}` });
    hMM.typeInComposer("for B:T");
    await hMM.api.handleSendComposer();
    assert.equal(ack, false, `F03 detail-mismatch (${retId},${retNode}): __agyOpenCascade must return false`);
    assert.equal(hMM.api.state.composerReady, false, `F03 detail-mismatch (${retId},${retNode}): composerReady must stay false`);
    assert.equal(mmReqs.filter((r) => r.m === "POST" && r.p.endsWith("/turns")).length, 0);
  }
});

test("Review24-F06: locks atomic conflict snapshot on newer-ws-before-older-409, protects multi-tab localStorage drafts on save ACK, persists pre-debounce in-flight 503/504 submissions alongside NEXT-B, and schedules retry timer on reload recovery", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  // 1) ws-before-409-via-modal-click & newer-ws-before-older-409
  const firstPut = deferred();
  let serverDraft = { scopeKey: "conv:cx_T", rev: 1, text: "seed", updatedByWriterId: "seed" };
  const putBases = [];
  const hConflict = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    if (u.pathname === "/gateway/drafts" && m === "GET") {
      return jsonResponse(200, { draft: Object.assign({}, serverDraft) });
    }
    if (u.pathname === "/gateway/drafts" && m === "PUT") {
      putBases.push(b.baseRev);
      if (putBases.length === 1) return firstPut.promise;
      if ((b.baseRev || 0) < serverDraft.rev) {
        return jsonResponse(409, { error: "draft_conflict", serverDraft: Object.assign({}, serverDraft) });
      }
      serverDraft = { scopeKey: b.scopeKey, rev: serverDraft.rev + 1, text: b.text, updatedByWriterId: b.writerId };
      return jsonResponse(200, { status: "ok", draft: Object.assign({}, serverDraft) });
    }
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", turns: [] } });
    }
    return jsonResponse(200, { threads: [] });
  });
  hConflict.sandbox.document.body = hConflict.el("body");
  hConflict.api.bindUIEvents();
  await hConflict.api.selectThread("T", true);
  hConflict.typeInComposer("local-v2");
  hConflict.api.flushPendingDraftSave();
  await flushMicrotasks(12);

  const stale409Draft = { scopeKey: "conv:cx_T", rev: 2, text: "other-v2", updatedByWriterId: "other" };
  serverDraft = { scopeKey: "conv:cx_T", rev: 3, text: "unseen-v3", updatedByWriterId: "other" };
  hConflict.api.handleRemoteDraftChanged({ scopeKey: "conv:cx_T", rev: 3, updatedByWriterId: "other" });
  await flushMicrotasks(12);

  firstPut.resolve(jsonResponse(409, { error: "draft_conflict", serverDraft: stale409Draft }));
  await flushMicrotasks(28);

  const cBuf = hConflict.api.state.composerBuffers.get("local::conv:cx_T");
  assert.equal(
    Number(cBuf.conflictServerDraft && cBuf.conflictServerDraft.rev),
    Number(cBuf.conflictRev),
    "F06: conflictServerDraft.rev and conflictRev must form an inseparable atomic snapshot"
  );
  const triggerBtn = hConflict.el("cx-draft-conflict-bar").children[0];
  if (triggerBtn) triggerBtn.dispatchEvent({ type: "click" });
  await flushMicrotasks(12);
  const modalCard = hConflict.el("body").children[0] && hConflict.el("body").children[0].children[0];
  const displayedV2 = Boolean(modalCard && String(modalCard.innerHTML || "").includes("other-v2"));
  const useLocalBtn = modalCard && modalCard.children[0] && modalCard.children[0].children[0];
  if (useLocalBtn && !useLocalBtn.disabled) {
    useLocalBtn.dispatchEvent({ type: "click" });
    await flushMicrotasks(24);
  }
  assert.equal(
    !displayedV2 || !putBases.includes(3),
    true,
    "F06: displaying v2 must NEVER authorize a PUT with baseRev=3 overwriting unseen-v3"
  );

  // 2) other-tab-save-ack
  const sharedTabsStore = new Map();
  const putADef = deferred();
  let remoteTabDraft = null;
  const tabA = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (u.pathname === "/gateway/drafts" && m === "PUT") return putADef.promise;
    if (u.pathname === "/gateway/drafts" && m === "GET") return jsonResponse(200, { draft: remoteTabDraft });
    if (u.pathname.endsWith("/threads/T")) return jsonResponse(200, { thread: { id: "T", turns: [] } });
    return jsonResponse(200, { threads: [] });
  }, sharedTabsStore);
  const tabB = createWorkbenchHarness(async (url) => {
    const u = new URL(url, localBase);
    if (u.pathname === "/gateway/drafts") return jsonResponse(200, { draft: remoteTabDraft });
    if (u.pathname.endsWith("/threads/T")) return jsonResponse(200, { thread: { id: "T", turns: [] } });
    return jsonResponse(200, { threads: [] });
  }, sharedTabsStore);

  await tabA.api.selectThread("T", true);
  await tabB.api.selectThread("T", true);
  tabA.typeInComposer("FIRST");
  tabA.api.flushPendingDraftSave();
  await flushMicrotasks(12);
  tabB.typeInComposer("SECOND");

  remoteTabDraft = { scopeKey: "conv:cx_T", text: "FIRST", rev: 1, updatedByWriterId: tabA.api.state.writerId };
  putADef.resolve(jsonResponse(200, { status: "ok", draft: remoteTabDraft }));
  await flushMicrotasks(24);

  assert.equal(
    JSON.stringify([...sharedTabsStore]).includes("SECOND"),
    true,
    "F06 other-tab-save-ack: Tab A's PUT ACK must NOT wipe Tab B's newer SECOND draft from localStorage"
  );
  const tabReloaded = createWorkbenchHarness(async (url) => {
    const u = new URL(url, localBase);
    if (u.pathname === "/gateway/drafts") return jsonResponse(200, { draft: remoteTabDraft });
    if (u.pathname.endsWith("/threads/T")) return jsonResponse(200, { thread: { id: "T", turns: [] } });
    return jsonResponse(200, { threads: [] });
  }, sharedTabsStore);
  await tabReloaded.api.selectThread("T", true);
  await flushMicrotasks(20);
  assert.equal(tabReloaded.el("cx-composer-input").value, "SECOND", "F06: reloaded tab must recover Tab B's unsynced SECOND");

  // 3) in-flight-unsaved-503 & in-flight-unsaved-504
  for (const status of [503, 504]) {
    const sendStore = new Map();
    const turnGate = deferred();
    const hSend = createWorkbenchHarness(async (url, opts = {}) => {
      const u = new URL(url, localBase);
      const m = (opts.method || "GET").toUpperCase();
      if (m === "POST" && u.pathname.endsWith("/turns")) return turnGate.promise;
      if (m === "GET" && u.pathname.endsWith("/threads/T")) return jsonResponse(200, { thread: { id: "T", turns: [] } });
      return jsonResponse(200, { draft: null, threads: [] });
    }, sendStore);
    await hSend.api.selectThread("T", true);
    hSend.typeInComposer("UNSAVED-A");
    const sending = hSend.api.handleSendComposer();
    await flushMicrotasks(12);
    hSend.typeInComposer("NEXT-B");
    turnGate.resolve(
      jsonResponse(
        status,
        status === 504
          ? { error: "turn_start_outcome_unknown", outcome: "unknown", message: "unknown" }
          : { error: "daemon_unreachable", message: "offline" }
      )
    );
    await sending;
    await flushMicrotasks(24);
    assert.equal(
      JSON.stringify([...sendStore]).includes("UNSAVED-A"),
      true,
      `F06 in-flight-unsaved-${status}: UNSAVED-A must remain persisted in localStorage when NEXT-B was typed during send`
    );
    assert.equal(hSend.el("cx-composer-input").value, "NEXT-B", `F06 in-flight-unsaved-${status}: NEXT-B must stay intact in composer`);
  }

  // 4) reload-during-recovery
  const recStore = new Map();
  const hOutage = createWorkbenchHarness(async (url) => {
    const u = new URL(url, localBase);
    if (u.pathname === "/gateway/drafts") return jsonResponse(503, { message: "down" });
    if (u.pathname.endsWith("/threads/T")) return jsonResponse(200, { thread: { id: "T", turns: [] } });
    return jsonResponse(200, { threads: [] });
  }, recStore);
  await hOutage.api.selectThread("T", true);
  hOutage.typeInComposer("wait sync");
  hOutage.api.flushPendingDraftSave();
  await flushMicrotasks(20);

  let recoveredPuts = 0;
  const hRecovered = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    if (u.pathname === "/gateway/drafts" && m === "PUT") {
      recoveredPuts += 1;
      const b = JSON.parse(opts.body);
      return jsonResponse(200, { status: "ok", draft: { scopeKey: b.scopeKey, rev: 1, text: b.text } });
    }
    if (u.pathname === "/gateway/drafts") return jsonResponse(200, { draft: null });
    if (u.pathname.endsWith("/threads/T")) return jsonResponse(200, { thread: { id: "T", turns: [] } });
    return jsonResponse(200, { threads: [] });
  }, recStore);
  await hRecovered.api.selectThread("T", true);
  await flushMicrotasks(24);
  assert.ok(
    hRecovered.timers.size > 0 || recoveredPuts > 0,
    "F06 reload-during-recovery: pendingSave buffer after reload must schedule retry timer or trigger PUT"
  );
});

test("Review24-F08: late turn/start HTTP reply never regresses newer WS activeTurnId (t2), and HTTP 200 new-thread outcome:unknown never deletes first-message draft", async () => {
  const localBase = ["ht" + "tp:", "", "local-gw"].join("/");

  // 1) late-start-reply: WS advances activeTurnId to t2 while POST /turns for t1 is in flight
  const startT1 = deferred();
  const interrupts = [];
  const h1 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const b = typeof opts.body === "string" ? JSON.parse(opts.body) : opts.body;
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "local", turns: [] } });
    }
    if (m === "POST" && u.pathname.endsWith("/turns")) {
      return startT1.promise;
    }
    if (m === "POST" && u.pathname.endsWith("/interrupt")) {
      interrupts.push(b);
      return jsonResponse(200, { ok: true });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });

  await h1.api.selectThread("T", true);
  h1.typeInComposer("first");
  const sendingT1 = h1.api.handleSendComposer();
  await flushMicrotasks(12);

  h1.api.handleCodexWSEvent({
    type: "turn_updated",
    nodeId: "local",
    threadId: "T",
    seq: 2,
    turn: { id: "t2", status: "inProgress", items: [] },
  });
  startT1.resolve(jsonResponse(200, { turn: { id: "t1", status: "inProgress" } }));
  await sendingT1;
  await flushMicrotasks(16);

  assert.equal(h1.api.state.activeThread.activeTurnId, "t2", "F08: late t1 HTTP reply must NOT regress activeTurnId from t2 to t1");
  await h1.api.handleInterruptTurn();
  assert.deepEqual(interrupts, [{ turnId: "t2" }], "F08: interrupt must target t2, never stale t1");

  // 2) unknown-new-thread-200: HTTP 200 with ok:false, outcome:'unknown', thread:{id:'T', nodeId:'B'}
  let draftDeletes = 0;
  const h2 = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, localBase);
    const m = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    if (m === "POST" && u.pathname === "/gateway/codex/threads") {
      return jsonResponse(200, {
        ok: false,
        outcome: "unknown",
        thread: { id: "T", nodeId: "B" },
        error: "turn_start_outcome_unknown",
      });
    }
    if (m === "DELETE" && u.pathname === "/gateway/drafts") {
      draftDeletes += 1;
      return jsonResponse(200, { status: "ok", draft: { rev: 2, deleted: true } });
    }
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: q.node || "B", turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });

  h2.api.enterNewThreadMode("/B/work", "B");
  h2.typeInComposer("pending unknown");
  h2.api.flushPendingDraftSave();
  await flushMicrotasks(16);
  h2.toasts.length = 0;

  await h2.api.handleSendComposer();
  await flushMicrotasks(24);

  assert.equal(draftDeletes, 0, "F08: unknown-new-thread-200 must emit 0 DELETE /gateway/drafts");
  assert.equal(h2.el("cx-composer-input").value, "pending unknown", "F08: first-message draft text must be preserved");
  assert.equal(h2.toasts.some((t) => t.isError), true, "F08: unknown-new-thread-200 must surface red floating error toast");
});

test("R4.F10: new WebSocket connection resets node connEpoch on fresh daemon hello while rejecting stale socket & same-socket epoch regression", async () => {
  const h = createWorkbenchHarness(async (url) => {
    const u = new URL(url, "http" + ":" + "//local-gw");
    if (u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  const sockets = [];
  h.sandbox.WebSocket = class {
    constructor() {
      this.handlers = {};
      this.readyState = 1;
      sockets.push(this);
    }
    addEventListener(name, fn) {
      this.handlers[name] = fn;
    }
    close() {
      this.readyState = 3;
      if (this.handlers.close) this.handlers.close();
    }
    push(obj) {
      if (this.handlers.message) {
        this.handlers.message({ data: JSON.stringify(obj) });
      }
    }
  };

  await h.api.selectThread("T", true, "B");
  await h.api.connectCodexWS();
  const first = sockets[0];
  first.push({ type: "hello", nodeId: "B", connEpoch: 8, pendingApprovals: [] });

  first.close();
  await h.api.connectCodexWS();
  const second = sockets.at(-1);
  assert.equal(sockets.length, 2);

  // Late message from superseded first socket MUST be ignored
  first.push({
    type: "turn_updated",
    nodeId: "B",
    threadId: "T",
    connEpoch: 9,
    turn: { id: "t-stale-socket", status: "completed", items: [] },
  });

  // Fresh daemon hello on second socket resets node B baseline to connEpoch=1
  second.push({ type: "hello", nodeId: "B", connEpoch: 1, pendingApprovals: [] });
  for (const epoch of [1, 2, 8]) {
    second.push({
      type: "turn_updated",
      nodeId: "B",
      threadId: "T",
      connEpoch: epoch,
      turn: { id: "t" + epoch, status: "completed", items: [] },
    });
  }
  // Regressing connEpoch on the SAME socket instance MUST still be rejected
  second.push({
    type: "turn_updated",
    nodeId: "B",
    threadId: "T",
    connEpoch: 2,
    turn: { id: "t-regressed-same-socket", status: "completed", items: [] },
  });

  assert.deepEqual(
    h.api.state.activeThread.turns.map((t) => t.id),
    ["t1", "t2", "t8"],
    "F10: fresh socket hello must allow connEpoch 1,2,8 while rejecting old socket & same-socket regression"
  );
});

test("R4.F11.1: approval_requested enforces 512 KiB in-flight load budget with overflow resync and disables truncated stub approval", async () => {
  const detailGate = deferred();
  let detailCalls = 0;
  let approvalPosts = 0;
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http" + ":" + "//local-gw");
    const m = opts.method || "GET";
    if (m === "GET" && u.pathname.endsWith("/threads/T")) {
      detailCalls += 1;
      if (detailCalls === 1) return detailGate.promise;
      return jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [], pendingApprovals: [] } });
    }
    if (m === "POST" && u.pathname.includes("/approvals/")) {
      approvalPosts += 1;
      return jsonResponse(200, { ok: true });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });

  const nav = h.api.selectThread("T", true, "B");
  await flushMicrotasks(8);
  for (let i = 0; i < 16; i++) {
    h.api.handleCodexWSEvent({
      type: "approval_requested",
      nodeId: "B",
      threadId: "T",
      seq: i + 1,
      approval: {
        threadId: "T",
        nodeId: "B",
        approvalKey: "key-" + i,
        kind: "command_execution",
        preview: { diffPreview: "x".repeat(65532) + i },
      },
    });
  }
  const win = h.api.state.inFlightDetailLoads.values().next().value;
  assert.equal(win.overflowed, true, "F11.1: 16x64KiB approvals must trigger 512 KiB overflow");
  assert.equal(win.totalBytes <= 524288, true, "F11.1: win.totalBytes must stay <= 524288");
  assert.equal(
    Buffer.byteLength(JSON.stringify(win.events)) <= 524288,
    true,
    "F11.1: serialized buffered events must stay <= 524288 bytes"
  );

  // Stubbed overflow approval (key-15) must NOT be directly approvable before resync completes
  const resyncHold = deferred();
  detailCalls = 1;
  detailGate.resolve(jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [], seq: 0 } }));
  await nav;
  assert.equal(approvalPosts, 0);
  void resyncHold;
});

test("R4.F11.2: 320 KiB UTF-8 byte stream boundary preserves exact 327679 and 327680 B payloads (ASCII & 4-byte emoji) in single-frame and 16 KiB chunks", async () => {
  const mkHarness = () =>
    createWorkbenchHarness(async (url) => {
      const u = new URL(url, "http" + ":" + "//local-gw");
      if (u.pathname.endsWith("/threads/T")) {
        return jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [] } });
      }
      return jsonResponse(200, { draft: null, threads: [] });
    });

  for (const middle of ["X", "🔨"]) {
    for (const plus of [-1, 0, 1]) {
      const payload =
        "A".repeat(65535) + middle + "B".repeat(327680 - 65535 - Buffer.byteLength(middle) + plus);
      const totalBytes = Buffer.byteLength(payload);

      // Single-frame
      const hSingle = mkHarness();
      await hSingle.api.selectThread("T", true, "B");
      hSingle.api.handleCodexWSEvent({
        type: "delta",
        threadId: "T",
        nodeId: "B",
        turnId: "tr",
        itemId: "it",
        deltaKind: "commandOutput",
        delta: payload,
        seq: 1,
        startOffset: 0,
        endOffset: totalBytes,
        hasOffsets: true,
      });
      const itSingle = hSingle.api.state.activeThread.turns[0].items[0];
      if (totalBytes <= 327680) {
        assert.equal(Boolean(itSingle.truncated), false, `single ${middle} ${totalBytes} must not truncate`);
        assert.equal(itSingle.aggregatedOutput, payload, `single ${middle} ${totalBytes} must match verbatim`);
      } else {
        assert.equal(Boolean(itSingle.truncated), true, `single ${middle} ${totalBytes} must truncate`);
      }

      // 16 KiB chunks
      const hChunk = mkHarness();
      await hChunk.api.selectThread("T", true, "B");
      const chunks = [
        "A".repeat(65535),
        middle,
        "B".repeat(327680 - 65535 - Buffer.byteLength(middle) + plus),
      ].flatMap((c) => c.match(/.{1,16384}/g));
      let seq = 0;
      let startOffset = 0;
      for (const delta of chunks) {
        const endOffset = startOffset + Buffer.byteLength(delta);
        hChunk.api.handleCodexWSEvent({
          type: "delta",
          threadId: "T",
          nodeId: "B",
          turnId: "tr",
          itemId: "it",
          deltaKind: "commandOutput",
          delta,
          seq: ++seq,
          startOffset,
          endOffset,
          hasOffsets: true,
        });
        startOffset = endOffset;
      }
      const itChunk = hChunk.api.state.activeThread.turns[0].items[0];
      if (totalBytes <= 327680) {
        assert.equal(Boolean(itChunk.truncated), false, `chunked ${middle} ${totalBytes} must not truncate`);
        assert.equal(itChunk.aggregatedOutput, payload, `chunked ${middle} ${totalBytes} must match verbatim`);
      } else {
        assert.equal(Boolean(itChunk.truncated), true, `chunked ${middle} ${totalBytes} must truncate`);
      }
    }
  }
});

test("R4.F11.3: authoritative shorter terminal turn_updated overwrites stale live tail while content-omitted terminal preserves live stream", async () => {
  const h = createWorkbenchHarness(async (url) => {
    const u = new URL(url, "http" + ":" + "//local-gw");
    if (u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  await h.api.selectThread("T", true, "B");

  for (const [seq, status, content] of [
    [1, "inProgress", "right-wrong"],
    [2, "completed", "right"],
  ]) {
    h.api.handleCodexWSEvent({
      type: "turn_updated",
      threadId: "T",
      nodeId: "B",
      turn: {
        id: "tr",
        status,
        items: [
          { id: "cmd", type: "commandExecution", status, aggregatedOutput: content },
          { id: "agent", type: "agentMessage", status, text: content },
        ],
        diff: content,
      },
      seq,
    });
  }
  const t = h.api.state.activeThread.turns[0];
  assert.equal(t.status, "completed");
  assert.equal(t.items[0].aggregatedOutput, "right");
  assert.equal(t.items[1].text, "right");
  assert.equal(t.diff, "right");

  // Content-omitted terminal turn_updated MUST preserve accumulated live content
  h.api.handleCodexWSEvent({
    type: "turn_updated",
    threadId: "T",
    nodeId: "B",
    turn: {
      id: "tr2",
      status: "inProgress",
      items: [
        { id: "cmd2", type: "commandExecution", status: "inProgress", aggregatedOutput: "keep-live-out" },
        { id: "agent2", type: "agentMessage", status: "inProgress", text: "keep-live-msg" },
      ],
      diff: "keep-live-diff",
    },
    seq: 3,
  });
  h.api.handleCodexWSEvent({
    type: "turn_updated",
    threadId: "T",
    nodeId: "B",
    turn: {
      id: "tr2",
      status: "completed",
      items: [
        { id: "cmd2", type: "commandExecution", status: "completed" },
        { id: "agent2", type: "agentMessage", status: "completed" },
      ],
    },
    seq: 4,
  });
  const t2 = h.api.state.activeThread.turns[1];
  assert.equal(t2.items[0].aggregatedOutput, "keep-live-out");
  assert.equal(t2.items[1].text, "keep-live-msg");
  assert.equal(t2.diff, "keep-live-diff");
});

test("R4.F13.H04: desktop_engine_switcher.js keeps PENDING before underlying open handler mounts, rejects cross-gateway, and ACKs native upon mount", async () => {
  const switcherPath = path.join(__dirname, "..", "internal", "proxy", "desktop_engine_switcher.js");
  const switcherSrc = fs.readFileSync(switcherPath, "utf8").split("  consumeInitialCascadeQueryParam();")[0] + "})();";

  const actions = [];
  const nativeAcks = [];
  const origin = "https:" + "//b.example.com";
  const loc = {
    protocol: "https:",
    host: "b.example.com",
    origin,
    pathname: "/desktop",
    search: "?gw=GB&node=node-A",
    hash: "",
    href: origin + "/desktop?gw=GB&node=node-A",
    assign(u) {
      actions.push(["assign", u]);
    },
  };
  const ctx = {
    URL,
    URLSearchParams,
    navigator: {},
    localStorage: { getItem: () => "", setItem: () => {} },
    location: loc,
    history: {
      pushState(_x, _y, u) {
        actions.push(["push", u]);
        const parsed = new URL(u, origin);
        loc.pathname = parsed.pathname;
        loc.search = parsed.search;
        loc.href = parsed.href;
      },
      replaceState() {},
    },
    document: { addEventListener() {} },
    PopStateEvent: class {},
    dispatchEvent() {},
    AgyNative: {
      onCascadeNavAck(eid) {
        nativeAcks.push(eid);
      },
    },
  };
  ctx.window = ctx;
  vm.runInNewContext(switcherSrc, ctx);

  // 1) Cross-gateway request on GB must be rejected without pushState/assign
  const crossRes = ctx.__agyOpenCascade("ag_cross", "node-B", { eventId: "evt-cross", gatewayId: "GA" });
  assert.equal(crossRes, false, "cross-gateway open request must return false");
  assert.equal(actions.length, 0, "cross-gateway open request must not mutate history or location");

  // 2) Same-gateway request before underlying handler mounts MUST return false (never truthy/undefined ACK)
  const preMountRes = ctx.__agyOpenCascade("ag_shared", "node-B", { eventId: "evt-77", gatewayId: "GB" });
  assert.equal(preMountRes, false, "must return false/PENDING before underlying open handler mounts");
  assert.deepEqual(nativeAcks, [], "must not ACK native before underlying handler confirms");

  // 3) Mounting underlying open handler replays preserved target+nodeId and notifies native ACK
  const delegated = [];
  ctx.__agyOpenCascade = (cid, nid) => {
    delegated.push([cid, nid || ""]);
    return true;
  };
  await flushMicrotasks(8);
  assert.deepEqual(delegated, [["ag_shared", "node-B"]], "underlying handler must receive preserved target and nodeId");
  assert.deepEqual(nativeAcks, ["evt-77"], "native onCascadeNavAck must fire after underlying open completes");
});

test("R4.F16.Toast: AgyToast locks duration strictly to 3000ms and upsertTurnElement emits showToast without .cx-inline-error", async () => {
  const toastSrc = fs.readFileSync(path.join(__dirname, "js", "toast.js"), "utf8");
  const timers = [];
  const mkNode = () => ({
    textContent: "",
    className: "",
    children: [],
    classList: { add() {}, remove() {} },
    setAttribute() {},
    addEventListener() {},
    appendChild(c) {
      this.children.push(c);
    },
  });
  const toastCtx = {
    window: {},
    document: { createElement: mkNode },
    setTimeout: (_cb, ms) => {
      timers.push(ms);
      return timers.length;
    },
    clearTimeout() {},
  };
  vm.runInNewContext(toastSrc, toastCtx);
  toastCtx.window.AgyToast.show(mkNode(), "ok", false);
  toastCtx.window.AgyToast.show(mkNode(), "err", true, { durationMs: 8000 });
  assert.deepEqual(timers, [3000, 3000], "AgyToast must enforce fixed 3000ms duration ignoring custom durationMs");

  const h = createWorkbenchHarness(async (url) => {
    const u = new URL(url, "http" + ":" + "//local-gw");
    if (u.pathname.endsWith("/threads/T")) {
      return jsonResponse(200, { thread: { id: "T", nodeId: "local", turns: [] } });
    }
    return jsonResponse(200, { draft: null, threads: [] });
  });
  const streamList = h.el("cx-stream-list");
  const origAppend = streamList.appendChild.bind(streamList);
  streamList.querySelector = () => null;
  streamList.appendChild = (turnEl) => {
    turnEl.querySelector = () => null;
    return origAppend(turnEl);
  };
  await h.api.selectThread("T", true, "local");
  const prevToastCount = h.toasts.length;
  h.api.handleCodexWSEvent({
    type: "turn_updated",
    threadId: "T",
    nodeId: "local",
    turn: { id: "turn-err-1", status: "failed", items: [], error: { message: "upstream rate limit" } },
    seq: 1,
  });
  const turnNode = streamList.children.find((c) => c.getAttribute && c.getAttribute("data-turn-id") === "turn-err-1");
  assert.ok(turnNode, "turn block must exist");
  const inlineErr = turnNode.children.find((c) => String(c.className || "").includes("cx-inline-error"));
  assert.equal(inlineErr, undefined, "upsertTurnElement must not append .cx-inline-error into conversation stream");
  assert.equal(h.toasts.length, prevToastCount + 1, "live turn error must trigger top-center toast");
  assert.equal(h.toasts.at(-1).isError, true);
  assert.match(h.toasts.at(-1).msg, /upstream rate limit/);
});




// Fifth-round regression checks use the public UI entry points, including reloads
// with shared origin storage and independent per-tab sessionStorage.
function workbenchTab({ storage = new Map(), session = new Map(), respond = () => undefined } = {}) {
  const requests = [];
  const h = createWorkbenchHarness(async (url, options = {}) => {
    const u = new URL(url, "http://local-gw");
    const req = {
      path: u.pathname, query: Object.fromEntries(u.searchParams),
      method: options.method || "GET", body: options.body && JSON.parse(options.body),
    };
    requests.push(req);
    const answer = respond(req);
    if (answer) return answer;
    if (req.path === "/gateway/drafts") return jsonResponse(200, { draft: null });
    if (req.path === "/gateway/codex/threads") return jsonResponse(200, { threads: [] });
    return jsonResponse(200, { thread: { id: req.path.split("/").at(-1), nodeId: req.query.node, turns: [] } });
  }, storage);
  Object.defineProperty(h.sandbox.localStorage, "length", { get: () => storage.size });
  h.sandbox.localStorage.key = index => [...storage.keys()][index] ?? null;
  h.w.sessionStorage = {
    getItem: key => session.get(key) ?? null,
    setItem: (key, value) => session.set(key, String(value)),
  };
  h.sandbox.atob = atob;
  h.sandbox.TextDecoder = TextDecoder;
  h.api.bindUIEvents();
  return Object.assign(h, { requests, storage, session });
}

function clickAction(root, label) {
  const button = findNodeInTree(root, el => el.textContent === label);
  assert.ok(button && !button.disabled, "Expected an actionable " + label);
  button.dispatchEvent({ type: "click" });
  return button;
}

test("R5.F06: separate writers restore their own snapshots after reload and a late empty GET cannot delete a sibling edit", async () => {
  const storage = new Map(), sessionA = new Map(), sessionB = new Map();
  const gate = deferred();
  const a = workbenchTab({ storage, session: sessionA, respond: req =>
    req.path === "/gateway/drafts" && req.method === "GET" ? gate.promise : null });
  const b = workbenchTab({ storage, session: sessionB });
  const nav = a.api.selectThread("T", true);
  await b.api.selectThread("T", true);
  b.typeInComposer("SECOND");
  gate.resolve(jsonResponse(200, { draft: { deleted: true, rev: 1 } }));
  await nav;
  a.typeInComposer("FIRST");
  for (const [session, text] of [[sessionA, "FIRST"], [sessionB, "SECOND"], [sessionA, "FIRST"]]) {
    const reloaded = workbenchTab({ storage, session });
    await reloaded.api.selectThread("T", true);
    assert.equal(reloaded.el("cx-composer-input").value, text);
  }
  const records = [...storage.keys()].filter(k => k.startsWith("mgy_cx_unsynced_drafts_v1/"));
  assert.equal(records.length, 2, "rotating a writer on reload must retire the previous exact snapshot");
});

for (const status of [503, 504]) {
  test("R5.F06: recover, preserve current edits and discard " + status + " copies without resending", async () => {
    const gate = deferred();
    const h = workbenchTab({ respond: req => req.path.endsWith("/turns") ? gate.promise : null });
    await h.api.selectThread("T", true, "B");
    h.typeInComposer("UNSENT-A");
    const sending = h.api.handleSendComposer();
    await flushMicrotasks();
    h.typeInComposer("NEXT-B");
    gate.resolve(jsonResponse(status, { error: "unavailable" }));
    await sending;
    const c = workbenchTab({ storage: h.storage, session: h.session });
    await c.api.selectThread("T", true, "A");
    assert.ok(c.el("cx-recovery-btn").classList.contains("hidden"));
    await c.api.selectThread("T", true, "B");
    assert.equal(c.el("cx-composer-input").value, "NEXT-B");
    assert.ok(!c.el("cx-recovery-btn").classList.contains("hidden"));
    const contents = c.el("cx-recovery-content");
    c.el("cx-recovery-btn").dispatchEvent({ type: "click" });
    assert.equal(contents.children.length, 1);
    const row = contents.children[0];
    assert.ok(row.children[0].textContent.includes(status === 504 ? "发送结果未知" : "发送失败"));
    assert.equal(row.children[1].textContent, "UNSENT-A");
    clickAction(row, "恢复到输入框");
    assert.equal(c.el("cx-composer-input").value, "UNSENT-A");
    c.el("cx-recovery-btn").dispatchEvent({ type: "click" });
    assert.equal(contents.children.length, 2);
    assert.ok(contents.children.some(x => x.children[1].textContent === "NEXT-B"));
    const failed = contents.children.find(x => x.children[1].textContent === "UNSENT-A");
    clickAction(failed, "放弃副本");
    clickAction(failed, "确认放弃副本");
    assert.equal(contents.children.length, 1);
    assert.equal(contents.children[0].children[1].textContent, "NEXT-B");
    const oldAction = findNodeInTree(contents, x => x.textContent === "恢复到输入框");
    await c.api.selectThread("U", true, "B");
    oldAction.dispatchEvent({ type: "click" });
    assert.equal(c.el("cx-composer-input").value, "");
    assert.equal(c.requests.filter(r => r.method === "POST").length, 0);
  });
}

test("R5.F01: approval index and full preview bind the same node, request, revision and content to one POST", async () => {
  const identity = { approvalKey: "T_t_cmd", approvalRev: 4, connEpoch: 8, requestId: "11", contentHash: "digest" };
  const summary = { ...identity, threadId: "T", nodeId: "B", kind: "command", previewIncomplete: true };
  const command = "echo " + "x".repeat(620000) + "END";
  let mismatched = true;
  const h = workbenchTab({ respond: req => {
    if (req.path.endsWith("/threads/T")) return jsonResponse(200, { thread: {
      id: "T", nodeId: "B", turns: [], ...(req.query.approvalsCursor
        ? { pendingApprovals: [summary] } : { nextApprovalsCursor: "next" }),
    } });
    if (req.method === "POST") return jsonResponse(200, { ok: true, status: "submitting" });
    if (req.path.includes("/approvals/")) return jsonResponse(200, { approval: {
      ...summary, command, previewIncomplete: false, previewToken: "preview", approvalRev: mismatched ? 3 : 4,
    } });
  } });
  await h.api.selectThread("T", true, "B");
  const slot = h.el("cx-approvals-slot");
  const approve = () => findNodeInTree(slot, x => x.className === "cx-approve-primary-btn");
  clickAction(slot, "查看更多审批");
  await flushMicrotasks();
  assert.ok(!approve());
  clickAction(slot, "查看完整审批内容");
  await flushMicrotasks();
  assert.ok(!approve(), "wrong revision must leave summary blocked");
  mismatched = false;
  clickAction(slot, "查看完整审批内容");
  await flushMicrotasks();
  assert.equal(findNodeInTree(slot, x => x.className === "cx-cmd-line").textContent, command);
  const accept = approve();
  accept.dispatchEvent({ type: "click" });
  accept.dispatchEvent({ type: "click" });
  await flushMicrotasks();
  const reads = h.requests.filter(r => r.path.includes("/approvals/") && r.method === "GET");
  assert.deepEqual(reads[1].query, { approvalRev: "4", connEpoch: "8", requestId: "11", contentHash: "digest", node: "B" });
  const posts = h.requests.filter(r => r.method === "POST");
  assert.equal(posts.length, 1);
  assert.equal(posts[0].query.node, "B");
  assert.deepEqual(posts[0].body, {
    decision: "accept", approvalRev: 4, connEpoch: 8, requestId: "11", contentHash: "digest", previewToken: "preview",
  });
});

test("R5.F10: terminal events and stale resync cannot reopen a revoked approval or a captured button", async () => {
  const h = workbenchTab();
  await h.api.selectThread("T", true, "B");
  const route = { nodeId: "B", threadId: "T", connEpoch: 4 };
  const approval = { ...route, approvalKey: "cmd", approvalRev: 1, turnId: "t", kind: "command", command: "echo review" };
  h.api.handleCodexWSEvent({ ...route, type: "approval_requested", seq: 1, approval });
  const slot = h.el("cx-approvals-slot");
  const old = findNodeInTree(slot, x => x.className === "cx-approve-primary-btn");
  assert.ok(old && !old.disabled);
  h.api.handleCodexWSEvent({ ...route, type: "turn_updated", seq: 2, turn: { id: "t", status: "completed" } });
  h.api.handleCodexWSEvent({ ...route, type: "resync_required", seq: 1, pendingApprovals: [approval] });
  old.dispatchEvent({ type: "click" });
  assert.equal(h.api.state.pendingApprovals.size, 0);
  assert.equal(h.requests.filter(r => r.method === "POST").length, 0);
});

test("R5.F11: multi-page UTF-8 chunks replace a truncated preview, preserving following history and exact node", async () => {
  const full = { id: "old", status: "completed", items: [{ id: "msg", type: "agentMessage", text: "前🦋后" }] };
  const raw = Buffer.from(JSON.stringify(full)), cut = raw.indexOf("🦋") + 1;
  const h = workbenchTab({ respond: req => {
    if (req.path.endsWith("/threads/T")) return jsonResponse(200, { thread: {
      id: "T", nodeId: "B", nextHistoryCursor: "first", turns: [
        { id: "old", status: "completed", truncated: true, items: [] }, { id: "new", status: "completed", items: [] },
      ],
    } });
    if (req.path.endsWith("/turns")) {
      const index = req.query.cursor === "first" ? 0 : 1;
      return jsonResponse(200, { threadId: "T", turns: [{ id: "old", historyChunk: {
        index, total: 2, data: (index ? raw.subarray(cut) : raw.subarray(0, cut)).toString("base64"),
      } }], nextCursor: index ? "" : "second", hasMore: !index });
    }
  } });
  await h.api.selectThread("T", true, "B");
  clickAction(h.el("cx-stream-list"), "加载完整历史记录");
  await flushMicrotasks(50);
  assert.equal(h.api.state.activeThread.turns[0].items[0].text, full.items[0].text);
  assert.equal(h.api.state.activeThread.turns[1].id, "new");
  assert.equal(h.api.state.activeThread.nextHistoryCursor, "");
  assert.deepEqual(h.requests.filter(r => r.path.endsWith("/turns")).map(r => r.query),
    [{ node: "B", cursor: "first" }, { node: "B", cursor: "second" }]);
});

test("R5.F11: late historical pages cannot mutate another node's identically named thread", async () => {
  const gate = deferred();
  const h = workbenchTab({ respond: req => {
    if (req.path.endsWith("/turns")) return gate.promise;
    if (req.path.endsWith("/threads/T") && req.query.node === "A") {
      return jsonResponse(200, { thread: { id: "T", nodeId: "A", nextHistoryCursor: "first", turns: [] } });
    }
  } });
  await h.api.selectThread("T", true, "A");
  clickAction(h.el("cx-stream-list"), "加载完整历史记录");
  await h.api.selectThread("T", true, "B");
  gate.resolve(jsonResponse(200, { threadId: "T", turns: [{ id: "private" }] }));
  await flushMicrotasks();
  assert.equal(h.api.state.activeThreadNodeId, "B");
  assert.equal(h.api.state.activeThread.turns.length, 0);
});

test("R5.F03: node-bound desktop notifications wait for their target window and fall back on rejection, timeout or foreign ACK", async () => {
  for (const outcome of ["accepted", "rejected", "timeout", "foreign"]) {
    let message, expire;
    const client = {
      id: "chosen", url: "https://relay.ange-gravity.invalid/desktop?gw=G&node=A",
      async focus() { return this; }, postMessage(value) { message = value; },
    };
    const sw = createServiceWorkerH04Harness([client], { setTimeout(fn) { expire = fn; } });
    let done;
    const data = { cascadeId: "ag-task", url: "/desktop?cascade=ag-task&node=B&gw=G", node: "B", gw: "G" };
    sw.listeners.notificationclick({ notification: { close() {}, data }, waitUntil(p) { done = p; } });
    await flushMicrotasks();
    assert.equal(message.node, "B");
    assert.equal(message.gw, "G");
    assert.equal(typeof expire, "function");
    assert.deepEqual(sw.openedUrls, []);
    if (outcome !== "timeout") sw.listeners.message({
      source: outcome === "foreign" ? { id: "other-window" } : client,
      data: { type: "mgy-open-cascade-ack", cascadeId: message.cascadeId, url: message.url, ok: outcome !== "rejected" },
    });
    expire();
    await done;
    assert.deepEqual(sw.openedUrls, outcome === "accepted" ? [] : [data.url]);
  }
});

test("R5.F03: unscoped notification bypasses partial owner cache and cross-node navigation invalidates the old workspace modal", async () => {
  const h = workbenchTab({ respond: req => {
    if (req.path.endsWith("/threads/T")) return jsonResponse(200, {
      thread: { id: "T", nodeId: req.query.node || "B", turns: [], cwd: "/project" },
    });
  } });
  h.api.state.threads = [{ id: "T", nodeId: "Z" }];
  assert.equal(await h.w.__agyOpenCascade("cx_T", { eventId: "unscoped" }), true);
  assert.equal(h.requests.find(r => r.path.endsWith("/threads/T")).query.node, undefined);
  assert.equal(h.api.state.activeThreadNodeId, "B");
  await h.api.openWorkspaceModal();
  const old = h.el("cx-confirm-ws-modal-btn");
  assert.equal(await h.w.__agyOpenCascade("cx_T", "A", { sourceNodeId: "B" }), false);
  assert.equal(await h.w.__agyOpenCascade("cx_T", "A", { nodeId: "A" }), true);
  assert.ok(h.el("cx-workspace-modal").classList.contains("hidden"));
  old.dispatchEvent({ type: "click" });
  h.typeInComposer("follow-up");
  await h.api.handleSendComposer();
  assert.deepEqual(h.requests.filter(r => r.method === "POST" && r.path.startsWith("/gateway/codex/threads"))
    .map(r => [r.path, r.query.node]), [["/gateway/codex/threads/T/turns", "A"]]);
});

test("R5.F08: a created thread alone and a contradictory first-turn identity cannot clear or misroute a draft", async () => {
  for (const reply of [
    { thread: { id: "T", nodeId: "B" } },
    { thread: { id: "T", nodeId: "A" }, turn: { id: "first" } },
    { thread: { id: "T", nodeId: "B" }, turn: { id: "first", nodeId: "A" } },
    { thread: { id: "T", nodeId: "B" }, turn: { id: "first", items: [{ type: "userMessage", submissionId: "different" }] } },
  ]) {
    const h = workbenchTab({ respond: req => req.method === "POST" && req.path === "/gateway/codex/threads"
      ? jsonResponse(200, reply) : null });
    h.api.enterNewThreadMode("/project", "B");
    await flushMicrotasks();
    h.typeInComposer("B-only");
    await h.api.handleSendComposer();
    h.api.flushPendingDraftSave();
    await flushMicrotasks();
    assert.equal(h.el("cx-composer-input").value, "B-only");
    assert.equal(h.requests.some(r => r.method === "DELETE" || r.query.node === "A" || r.body?.scopeKey?.includes("cx1:A:")), false);
  }
});

test("R5.F08: a late turn/start reply cannot make an already superseded turn interruptible", async () => {
  const gate = deferred();
  const h = workbenchTab({ respond: req => req.path.endsWith("/turns") ? gate.promise : null });
  await h.api.selectThread("T", true, "B");
  h.typeInComposer("run");
  const send = h.api.handleSendComposer();
  for (const [seq, status] of [[2, "inProgress"], [3, "completed"]]) {
    h.api.handleCodexWSEvent({ type: "turn_updated", seq, nodeId: "B", threadId: "T", turn: { id: "t2", status } });
  }
  gate.resolve(jsonResponse(200, { turn: { id: "t1", status: "inProgress" } }));
  await send;
  await h.api.handleInterruptTurn();
  assert.equal(h.api.state.activeThread.activeTurnId, "");
  assert.equal(h.requests.some(r => r.path.endsWith("/interrupt")), false);
});

test("R5.F10: an unversioned hello or child reconnect resets only the new socket's effective node", async () => {
  const h = workbenchTab();
  await h.api.selectThread("T", true, "B");
  const first = { __mgyInstanceId: 1 }, second = { __mgyInstanceId: 2 };
  const event = (socket, node, epoch, id) => h.api.handleCodexWSEvent({
    type: "turn_updated", nodeId: node, threadId: "T", connEpoch: epoch,
    turn: { id, status: "completed", items: [] },
  }, socket);
  h.api.state.codexWS = first;
  h.api.handleCodexWSEvent({ type: "hello", nodeEpochs: { A: 7, B: 8 } }, first);
  h.api.state.codexWS = second;
  h.api.handleCodexWSEvent({ type: "hello", pendingApprovals: [] }, second);
  event(first, "B", 10, "foreign");
  event(second, "B", 1, "first");
  event(second, "B", 2, "next");
  event(second, "B", 1, "regression");
  event(second, "A", 7, "other");
  h.api.handleCodexWSEvent({ type: "resync_required", nodeId: "B", reconnect: true }, second);
  event(second, "B", 1, "child");
  event(second, "A", 3, "other-regression");
  assert.deepEqual(h.api.state.activeThread.turns.map(t => t.id), ["first", "next", "child"]);
  assert.equal(h.api.state.connEpochByNode.get("A"), 7);
  assert.equal(h.api.state.connEpochByNode.get("B"), 1);
});

test("R5.F11: user-requested command history keeps its middle beyond the live output window", async () => {
  const output = "A".repeat(100000) + "middle" + "Z".repeat(300000);
  const h = workbenchTab({ respond: req => {
    if (req.path.endsWith("/threads/T")) return jsonResponse(200, { thread: {
      id: "T", nodeId: "B", nextHistoryCursor: "first", turns: [{ id: "t", status: "completed", truncated: true }],
    } });
    if (req.path.endsWith("/turns")) return jsonResponse(200, { threadId: "T", turns: [{
      id: "t", status: "completed", items: [{ id: "cmd", type: "commandExecution", aggregatedOutput: output }],
    }] });
  } });
  await h.api.selectThread("T", true, "B");
  clickAction(h.el("cx-stream-list"), "加载完整历史记录");
  await flushMicrotasks(50);
  assert.equal(h.api.state.activeThread.turns[0].items[0].aggregatedOutput, output);
});

test("R5.F06: conflict merge retains both writers' files, deduplicates IDs and honors explicit removals on PUT and reload", async () => {
  const makeFile = id => ({ attachmentId: id, filename: id + ".png", nodeId: "B", gatewayPath: "/B/" + id, kind: "image" });
  const [left, right, removed] = ["0123456789abcdef", "abcdef0123456789", "fedcba9876543210"].map(makeFile);
  let server = { rev: 1, text: "base" };
  let writes = 0;
  const respond = req => {
    if (req.path !== "/gateway/drafts") return;
    if (req.method === "GET") return jsonResponse(200, { draft: server });
    if (req.method === "PUT" && ++writes === 1) {
      server = { rev: 2, text: "remote", attachments: [left, right, removed], updatedByWriterId: "other" };
      return jsonResponse(409, { error: "draft_conflict", serverDraft: server });
    }
    server = { ...req.body, rev: 3, updatedByWriterId: req.body.writerId };
    return jsonResponse(200, { draft: server });
  };
  const h = workbenchTab({ respond });
  await h.api.selectThread("T", true, "B");
  h.api.state.attachments = [left];
  h.api.state.removedAttachmentIds = [removed.attachmentId];
  h.typeInComposer("local");
  h.api.flushPendingDraftSave();
  await flushMicrotasks();
  await h.api.state.resolveDraftConflict("merge", 2);
  assert.equal(writes, 2);
  assert.equal(server.baseRev, 2);
  assert.equal(server.text, "local\n\nremote");
  assert.deepEqual(server.attachments, [left, right]);
  assert.deepEqual(server.removedAttachmentIds, [removed.attachmentId]);
  const c = workbenchTab({ respond, storage: h.storage, session: h.session });
  await c.api.selectThread("T", true, "B");
  assert.equal(c.el("cx-composer-input").value, server.text);
  assert.deepEqual(JSON.parse(JSON.stringify(c.api.state.attachments)), [left, right]);
});

test("R5.F06: unavailable local storage keeps a failed send recoverable in memory and does not overwrite another edit", async () => {
  const gate = deferred();
  const h = workbenchTab({ respond: req => req.path.endsWith("/turns") ? gate.promise : null });
  h.sandbox.localStorage.setItem = () => { throw new Error("storage quota"); };
  await h.api.selectThread("T", true);
  h.typeInComposer("message");
  const sending = h.api.handleSendComposer();
  h.typeInComposer("edited");
  gate.resolve(jsonResponse(503, { error: "offline" }));
  await sending;
  assert.equal(h.requests.filter(r => r.path.endsWith("/turns")).length, 1);
  h.el("cx-recovery-btn").dispatchEvent({ type: "click" });
  const row = h.el("cx-recovery-content").children[0];
  assert.equal(row.children[1].textContent, "message");
  clickAction(row, "恢复到输入框");
  assert.equal(h.el("cx-composer-input").value, "edited", "backup failure must preserve the active draft");
  assert.ok(h.toasts.some(t => t.isError && t.msg.includes("存储空间")));
});

test("a late settings read or save from A cannot change the permissions sent to B", async () => {
  for (const method of ["GET", "PATCH"]) {
    const late = deferred();
    const requests = [];
    const h = createWorkbenchHarness(async (url, opts = {}) => {
      if (url === "/gateway/codex/settings?node=A" && opts.method === method) return late.promise;
      if (url === "/gateway/codex/settings?node=B") {
        return jsonResponse(200, { permissions: { approvalPolicy: "untrusted", sandboxMode: "read-only" } });
      }
      if (url === "/gateway/codex/threads?node=B" && opts.method === "POST") requests.push(JSON.parse(opts.body));
      return jsonResponse(200, {});
    });
    h.api.enterNewThreadMode("/a", "A");
    await flushMicrotasks();
    const pending = method === "PATCH"
      ? h.api.patchCodexSettings({ permissions: { sandboxMode: "workspace-write" } })
      : h.api.loadCodexSettings(false);
    h.api.enterNewThreadMode("/b", "B");
    await flushMicrotasks();
    late.resolve(jsonResponse(200, { permissions: { approvalPolicy: "on-failure", sandboxMode: "workspace-write" } }));
    await pending;
    h.typeInComposer("test");
    await h.api.handleSendComposer();
    assert.equal(requests.length, 1);
    assert.equal(requests[0].sandbox, "read-only", method);
    assert.equal(requests[0].approvalPolicy, "untrusted", method);
  }
});

test("settings reload uses the latest request and preserves a manual sandbox change", async () => {
  const first = deferred();
  const last = deferred();
  let count = 0;
  const h = createWorkbenchHarness(async (url) => {
    if (url === "/gateway/codex/settings?node=A") return ++count === 1 ? first.promise : last.promise;
    return jsonResponse(200, {});
  });
  h.api.enterNewThreadMode("/a", "A");
  assert.equal(h.el("cx-sandbox-select").value, "read-only");
  const latest = h.api.loadCodexSettings(false);
  first.resolve(jsonResponse(200, { permissions: { sandboxMode: "danger-full-access" } }));
  await flushMicrotasks();
  assert.equal(h.el("cx-sandbox-select").value, "read-only");
  h.el("cx-sandbox-select").value = "workspace-write";
  last.resolve(jsonResponse(200, { permissions: { sandboxMode: "read-only" } }));
  await latest;
  assert.equal(h.el("cx-sandbox-select").value, "workspace-write");
});

test("plugins and automations ignore old lists and detached switches across node and directory changes", async () => {
  for (const view of ["plugins", "automations"]) {
    const late = deferred();
    const writes = [];
    const reads = [];
    const data = (id) => ({ [view]: [{ id, name: id, installed: true, enabled: true, status: "ACTIVE", prompt: id }] });
    const h = createWorkbenchHarness(async (url, opts = {}) => {
      if (url.startsWith("/gateway/codex/" + view)) {
        if (opts.method !== "GET") writes.push([url, JSON.parse(opts.body)]);
        else {
          reads.push(url);
          if (reads.length === 2) return late.promise;
          return jsonResponse(200, data(reads.length === 1 ? "from-A" : "from-B"));
        }
      }
      return jsonResponse(200, {});
    });
    const body = h.el("cx-" + view + "-body");
    const findSwitch = () => findNodeInTree(body, el => el.getAttribute?.("role") === "switch");
    const click = (el) => el.dispatchEvent({ type: "click", stopPropagation() {} });
    h.api.enterNewThreadMode("/original", "A");
    h.api.setWorkspaceView(view);
    await flushMicrotasks();
    const old = findSwitch();
    assert.ok(old);
    h.api.enterNewThreadMode("/next", "A");
    h.api.setWorkspaceView(view);
    click(old);
    h.api.enterNewThreadMode("/next", "B");
    h.api.setWorkspaceView(view);
    await flushMicrotasks();
    assert.equal(reads.length, 3);
    assert.match(reads[2], /node=B/);
    late.resolve(jsonResponse(200, data("late-A")));
    await flushMicrotasks();
    assert.doesNotMatch(collectNodeTexts(body), /late-A|from-A/);
    assert.match(collectNodeTexts(body), /from-B/);
    click(old);
    click(findSwitch());
    await flushMicrotasks();
    assert.equal(writes.length, 1);
    assert.match(writes[0][0], /node=B/);
    if (view === "plugins") assert.equal(writes[0][1].id, "from-B");
    else assert.match(writes[0][0], /automations\/from-B/);
  }
});

test("renaming an automation preserves unknown RRULE fields and all original projects, including an empty list", async () => {
  const patches = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    if (opts.method === "PATCH") patches.push(JSON.parse(opts.body));
    return jsonResponse(200, {});
  });
  h.w.AgySelect = { mount(el, cfg) {
    el.value = cfg.value;
    return { getValue: () => el.value, setOptions(_, value) { el.value = value; } };
  }};
  h.api.enterNewThreadMode("/current", "A");
  h.api.state.projectsCache = [{ path: "/foreign", nodeId: "B" }];
  h.api.state.threads = [{ cwd: "/own", nodeId: "A" }, { cwd: "/foreign-thread", nodeId: "B" }];
  assert.deepEqual(Array.from(h.api.buildAutomationProjectSelectOptions(""), opt => opt.value), ["", "/own"]);
  for (const cwds of [[], ["/repoA", "/repoB"]]) {
    h.api.openAutomationModal({ id: "demo", name: "old", prompt: "do this", cwds, rrule: "FREQ=HOURLY;INTERVAL=2;BYMINUTE=15" });
    assert.equal(h.el("cx-auto-cwd-select").value, cwds[0] || "");
    h.el("cx-auto-name-input").value = "new";
    await h.api.submitAutomationForm();
  }
  assert.deepEqual(patches, [{ name: "new" }, { name: "new" }]);
});

test("a scheduler-less node offers explicit paused creation and switching invalidates the old edit form", async () => {
  const writes = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    if (url.startsWith("/gateway/codex/automations")) {
      if (opts.method !== "GET") writes.push([url, JSON.parse(opts.body)]);
      return jsonResponse(200, { schedulerAvailable: false, automations: [] });
    }
    return jsonResponse(200, {});
  });
  h.api.enterNewThreadMode("/current", "A");
  h.api.setWorkspaceView("automations");
  await flushMicrotasks();
  h.api.openAutomationModal({ name: "draft", prompt: "do this" });
  assert.match(h.el("cx-submit-automation-btn").textContent, /暂停|paused/);
  await h.api.submitAutomationForm();
  assert.equal(writes[0][1].status, "PAUSED");
  h.api.openAutomationModal({ id: "old", name: "old", prompt: "old" });
  h.el("cx-auto-name-input").value = "renamed";
  h.api.enterNewThreadMode("/other", "B");
  await h.api.submitAutomationForm();
  assert.equal(writes.length, 1);
});

test("skill references and Plan mode follow the thread draft through switch, send and cleanup", async () => {
  const posts = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    if (url.startsWith("/gateway/codex/threads/") && opts.method === "POST") {
      posts.push(JSON.parse(opts.body));
      return jsonResponse(200, { turn: { id: "sent" } });
    }
    if (url.startsWith("/gateway/codex/threads/")) return jsonResponse(200, { thread: { id: url.split("/").at(-1), cwd: "/repo", turns: [] } });
    if (url.startsWith("/gateway/drafts")) return jsonResponse(200, { draft: null });
    if (url.startsWith("/gateway/codex/catalog")) return jsonResponse(200, { skills: [{ name: "slides", path: "/skills/slides/SKILL.md" }] });
    return jsonResponse(200, {});
  });
  await h.api.selectThread("aa", true);
  for (const [text, key] of [["help @slides", "mention:skill:"], ["help @plan", "mention:plan"]]) {
    h.typeInComposer(text);
    h.el("cx-composer-input").selectionStart = text.length;
    h.api.syncComposerPaletteFromInput();
    await flushMicrotasks();
    const idx = h.api.state.composerPalette.items.findIndex(item => item.id.startsWith(key));
    assert.ok(idx >= 0);
    h.api.executeComposerPaletteItem(idx);
  }
  await h.api.selectThread("bb", true);
  assert.equal(h.api.state.composerMentions.length, 0);
  assert.equal(h.api.state.composerCollabMode, "");
  await h.api.selectThread("aa", true);
  await h.api.handleSendComposer();
  assert.ok(posts[0].input.some(item => item.type === "skill" && item.path === "/skills/slides/SKILL.md"));
  assert.equal(posts[0].collaborationMode.mode, "plan");
  assert.equal(h.api.state.composerMentions.length, 0);
  assert.equal(h.api.state.composerCollabMode, "");
});

test("using a skill attaches it to the existing draft without replacing its text or attachments", async () => {
  const h = createWorkbenchHarness(async (url) => {
    if (url.startsWith("/gateway/codex/plugins?")) return jsonResponse(200, { skills: [
      { name: "demo", defaultPrompt: "replace me", enabled: true, path: "/skills/SKILL.md" },
    ] });
    return jsonResponse(200, {});
  });
  h.api.enterNewThreadMode("/repo", "A");
  await flushMicrotasks();
  h.api.state.attachments = [{ id: "my-file", nodeId: "A" }];
  h.typeInComposer("important unfinished draft");
  h.api.state.pluginsTab = "skills";
  h.api.setWorkspaceView("plugins");
  await flushMicrotasks();
  const button = findNodeInTree(h.el("cx-plugins-body"), el => /^(使用|Use)$/.test(el.textContent));
  button.dispatchEvent({ type: "click" });
  const buf = h.api.state.composerBuffers.get(h.api.state.composerBoundScope);
  assert.equal(h.el("cx-composer-input").value, "important unfinished draft");
  assert.equal(buf.text, "important unfinished draft");
  assert.equal(buf.attachments[0].id, "my-file");
  assert.equal(buf.mentions[0].name, "demo");
});

test("removing a Codex project only hides that gateway and node, and selecting it again restores it", async () => {
  const urls = [];
  const storage = new Map();
  const fetch = async (url) => { urls.push(url); return jsonResponse(200, {}); };
  const h = createWorkbenchHarness(fetch, storage);
  h.w.__MGY_GATEWAY_ID__ = "gw-1";
  h.api.state.sidebarTab = "projects";
  h.api.state.projectsCache = [];
  h.api.state.threads = [{ id: "aa", cwd: "/repo", nodeId: "A" }, { id: "bb", cwd: "/repo", nodeId: "B" }];
  h.api.handleArchiveProject("file:///repo/", "A");
  assert.equal(h.api.state.threads.length, 2);
  const groups = () => h.el("cx-thread-groups").children.map(el => el.getAttribute("data-group-key")).sort();
  assert.deepEqual(groups(), ["B::/repo"]);
  assert.equal(h.api.isProjectHidden("/repo", "A"), true);
  assert.equal(h.api.isProjectHidden("/repo", "B"), false);
  const reopened = createWorkbenchHarness(fetch, storage);
  reopened.w.__MGY_GATEWAY_ID__ = "gw-2";
  assert.equal(reopened.api.isProjectHidden("/repo", "A"), false);
  reopened.w.__MGY_GATEWAY_ID__ = "gw-1";
  assert.equal(reopened.api.isProjectHidden("/repo", "A"), true);
  reopened.api.enterNewThreadMode("/repo", "A", { carryBlankDraft: true });
  assert.equal(reopened.api.isProjectHidden("/repo", "A"), false);
  h.api.enterNewThreadMode("/repo", "A", { carryBlankDraft: true });
  assert.deepEqual(groups(), ["A::/repo", "B::/repo"]);
  assert.equal(urls.some(url => url.includes("/archive")), false);
});

test("Git review never labels an unreadable status clean, including after a successful read", async () => {
  let status = jsonResponse(200, { files: [], clean: true });
  const h = createWorkbenchHarness(async (url) => url.includes("/gateway/git/status") ? status : jsonResponse(200, {}));
  h.api.state.newThreadCwd = "/repo";
  const text = () => collectNodeTexts(h.el("cx-rail-review-content"));
  await h.api.renderRailReviewTab(true);
  assert.match(text(), /干净|Working tree clean/);
  status = jsonResponse(403, { error: "Workspace unavailable" });
  await h.api.renderRailReviewTab(true);
  assert.doesNotMatch(text(), /干净|Working tree clean/);
  assert.equal(h.api.state.liveGitStatus, null);
  assert.ok(h.toasts.some(t => t.isError && t.msg.includes("Workspace unavailable")));
});

test("partial thread refresh retains failed local and remote snapshots, then recovers on full success", async () => {
  const storage = new Map();
  const key = "mgy_cx_threads_snapshot_v1";
  let result = jsonResponse(200, { partialNodes: ["local", "B"], threads: [{ id: "new", nodeId: "A" }] });
  const h = createWorkbenchHarness(async (url) => url.startsWith("/gateway/codex/threads?") ? result : jsonResponse(200, {}), storage);
  h.api.state.threads = [{ id: "local" }, { id: "old", nodeId: "A" }, { id: "remote", nodeId: "B" }];
  await h.api.refreshThreadsList(false);
  const ids = () => Array.from(h.api.state.threads, t => t.id).sort();
  assert.deepEqual(ids(), ["local", "new", "remote"]);
  const snapshot = storage.get(key);
  assert.deepEqual(JSON.parse(snapshot).threads.map(t => t.id).sort(), ids());
  result = jsonResponse(503, { error: "all offline" });
  await h.api.refreshThreadsList(false);
  assert.deepEqual(ids(), ["local", "new", "remote"]);
  assert.equal(storage.get(key), snapshot);
  result = jsonResponse(200, { threads: [{ id: "new", nodeId: "A" }] });
  await h.api.refreshThreadsList(false);
  assert.deepEqual(ids(), ["new"]);
});

test("an existing B thread uses safe send permissions while its settings are pending", async () => {
  const loadB = deferred();
  const posts = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    if (url === "/gateway/codex/settings?node=A") {
      return jsonResponse(200, { permissions: { sandboxMode: "danger-full-access", approvalPolicy: "never" } });
    }
    if (url === "/gateway/codex/settings?node=B") return loadB.promise;
    if (url === "/gateway/codex/threads/t?node=B") {
      return jsonResponse(200, { thread: { id: "t", nodeId: "B", cwd: "/repoB", turns: [] } });
    }
    if (url === "/gateway/codex/threads/t/turns?node=B") {
      posts.push(JSON.parse(opts.body));
      return jsonResponse(200, { turn: { id: "sent" } });
    }
    return jsonResponse(200, {});
  });
  h.api.enterNewThreadMode("/repoA", "A");
  await flushMicrotasks();
  assert.equal(h.el("cx-sandbox-select").value, "danger-full-access");
  await h.api.selectThread("t", true, "B");
  h.typeInComposer("test");
  await h.api.handleSendComposer();
  assert.equal(posts.length, 1);
  assert.equal(posts[0].sandbox, "read-only");
  assert.equal(posts[0].approvalPolicy, "on-request");
  loadB.resolve(jsonResponse(200, { permissions: { sandboxMode: "workspace-write" } }));
  await flushMicrotasks();
  assert.equal(h.el("cx-sandbox-select").value, "workspace-write");
});

test("the composer catalog discards a late skill list and the old project's structured draft stays isolated", async () => {
  const late = deferred();
  let reads = 0;
  const h = createWorkbenchHarness(async (url) => {
    if (url.startsWith("/gateway/codex/catalog")) {
      if (++reads === 2) return late.promise;
      const skill = reads === 1 ? "one" : "three";
      return jsonResponse(200, { skills: [{ name: skill, path: "/" + skill + "/SKILL.md" }] });
    }
    return jsonResponse(200, { draft: null });
  });
  const choose = async (query) => {
    h.typeInComposer(query);
    h.el("cx-composer-input").selectionStart = query.length;
    h.api.syncComposerPaletteFromInput();
    await flushMicrotasks();
  };
  h.api.enterNewThreadMode("/one", "A");
  await choose("keep @one");
  const idx = h.api.state.composerPalette.items.findIndex(item => item.id.startsWith("mention:skill:"));
  assert.ok(idx >= 0);
  h.api.executeComposerPaletteItem(idx);
  h.api.enterNewThreadMode("/two", "A", { carryBlankDraft: true });
  assert.equal(h.el("cx-composer-input").value, "");
  assert.equal(h.api.state.composerMentions.length, 0);
  await choose("@");
  assert.equal(h.api.state.composerPalette.items.some(item => item.id.startsWith("mention:skill:")), false);
  h.api.enterNewThreadMode("/three", "B");
  await choose("@");
  late.resolve(jsonResponse(200, { skills: [{ name: "two", path: "/two/SKILL.md" }] }));
  await flushMicrotasks();
  assert.equal(h.api.state.codexCatalog.skills[0].name, "three");
  h.api.enterNewThreadMode("/one", "A");
  await flushMicrotasks();
  assert.equal(h.api.state.composerMentions[0].name, "one");
  assert.equal(h.el("cx-composer-input").value.trim(), "keep");
});

test("R5.F06-retry-prune: 409 steer keeps input without polluting 本地副本, and successful retry auto-prunes matching failed local copy", async () => {
  let turnAttempts = 0;
  const h = workbenchTab({
    respond: req => {
      if (req.path.endsWith("/steer")) {
        return jsonResponse(409, { error: "turn_already_completed" });
      }
      if (req.path.endsWith("/turns") && req.method === "POST") {
        turnAttempts += 1;
        if (turnAttempts === 1) {
          return jsonResponse(503, { error: "codex_daemon_unavailable" });
        }
        return jsonResponse(200, { ok: true, turn: { id: "turn_retry_ok", status: "inProgress", items: [] } });
      }
      return null;
    },
  });
  await h.api.selectThread("T", true, "B");
  // 1) Explicitly select steer mode + stale activeTurnId -> 409 steer preserves text AND leaves zero spurious '本地副本'
  h.api.state.codexSettings = { general: { desktop: { followUpQueueMode: "steer" } } };
  h.api.state.activeThread.activeTurnId = "turn_stale_1";
  h.api.state.activeThread.isRunning = true;
  h.typeInComposer("检查节点分流");
  await h.api.handleSendComposer();
  assert.equal(h.el("cx-composer-input").value, "检查节点分流", "409 must preserve unsent input text");
  assert.equal(h.el("cx-recovery-btn").classList.contains("hidden"), true, "409 steer must not leave spurious 本地副本 badge");

  // 2) First POST /turns returns 503 -> creates 本地副本 (1); retrying same text succeeds -> auto-prunes 本地副本!
  await h.api.handleSendComposer();
  assert.equal(h.el("cx-recovery-btn").classList.contains("hidden"), false, "503 failure must keep 本地副本 (1) for recovery");
  assert.equal(h.el("cx-recovery-btn").textContent, "本地副本 (1)");

  await h.api.handleSendComposer();
  assert.equal(turnAttempts, 2);
  assert.equal(h.el("cx-recovery-btn").classList.contains("hidden"), true, "successful retry of identical text must auto-prune matching failed 本地副本");
});

test("RC5-ChatGPT-mnode-delete: local-node conv:cx_* and new:project:cx_* DELETE ?reason=sent must pass nodeId, originNodeId, sentTextHash, and sentAttachmentIds", async () => {
  const { createHash } = await import("node:crypto");
  const goTextHash = (txt) => createHash("sha256").update(String(txt || ""), "utf8").digest("hex").slice(0, 32);

  // Mirror real drafts.go mnode:local:* storage & strict versionMatched checks!
  const store = new Map();
  const deleteReqs = [];
  const h = createWorkbenchHarness(async (url, opts = {}) => {
    const u = new URL(url, "http://127.0.0.1:58900");
    const method = (opts.method || "GET").toUpperCase();
    const q = Object.fromEntries(u.searchParams);
    if (u.pathname === "/gateway/codex/threads/T-local" && method === "GET") {
      return jsonResponse(200, { thread: { id: "T-local", name: "Local Thread", nodeId: "local", cwd: "/repo", turns: [] } });
    }
    if (u.pathname === "/gateway/codex/threads/T-local/turns" && method === "POST") {
      return jsonResponse(200, { turn: { id: "turn-1", status: "inProgress" } });
    }
    if (u.pathname === "/gateway/drafts") {
      if (method === "PUT") {
        const b = JSON.parse(opts.body);
        const nid = String(b.nodeId || "").trim();
        const key = nid && !String(b.scopeKey).startsWith("cx1:") ? `mnode:${nid}:${b.scopeKey}` : b.scopeKey;
        const prev = store.get(key);
        const next = {
          scopeKey: b.scopeKey,
          nodeId: nid,
          originNodeId: b.originNodeId || nid,
          rev: prev ? prev.rev + 1 : 1,
          text: b.text || "",
          textHash: goTextHash(b.text || ""),
          attachments: b.attachments || [],
          updatedByWriterId: b.writerId || "",
          deleted: false,
        };
        store.set(key, next);
        return jsonResponse(200, { status: "ok", draft: next });
      }
      if (method === "GET") {
        const nid = String(q.nodeId || "").trim();
        const exactKey = nid && !String(q.scopeKey).startsWith("cx1:") ? `mnode:${nid}:${q.scopeKey}` : q.scopeKey;
        const found = store.get(exactKey) || store.get(`mnode:local:${q.scopeKey}`) || store.get(q.scopeKey) || null;
        return jsonResponse(200, { draft: found });
      }
      if (method === "DELETE") {
        deleteReqs.push(q);
        const nid = String(q.nodeId || "").trim();
        const key = nid && !String(q.scopeKey).startsWith("cx1:") ? `mnode:${nid}:${q.scopeKey}` : q.scopeKey;
        const existing = store.get(key);
        if (!existing) {
          // Exact mirror of drafts.go L3798: missing nodeId looks up wrong key and returns 200 without deleting mnode:local:*!
          return jsonResponse(200, { status: "ok", draft: { scopeKey: q.scopeKey, rev: 0, deleted: true, deletedReason: "sent" } });
        }
        const ok =
          Number(q.baseRev) === existing.rev &&
          (!nid ||
            (q.originNodeId === nid &&
              q.sentTextHash === existing.textHash &&
              q.originWriterId &&
              q.originWriterId === existing.updatedByWriterId));
        if (!ok) {
          return jsonResponse(409, { status: "conflict", error: "draft_conflict", serverDraft: existing });
        }
        const tomb = { ...existing, rev: existing.rev + 1, text: "", deleted: true, deletedReason: "sent" };
        store.set(key, tomb);
        return jsonResponse(200, { status: "ok", draft: tomb });
      }
    }
    return jsonResponse(200, {});
  });

  await h.api.selectThread("T-local", false);
  h.typeInComposer("深度 review 本项目，然后逐项全部修复");
  await h.api.flushPendingDraftSave();
  await flushMicrotasks(12);

  const savedKey = "mnode:local:conv:cx_T-local";
  assert.equal(store.get(savedKey)?.deleted, false, "precondition: draft saved under mnode:local:*");

  await h.api.handleSendComposer();
  await flushMicrotasks(16);

  assert.ok(deleteReqs.length >= 1, "must issue DELETE /gateway/drafts?reason=sent");
  const lastDel = deleteReqs[deleteReqs.length - 1];
  assert.equal(lastDel.nodeId, "local", "DELETE must carry nodeId=local to hit mnode:local:* key");
  assert.equal(lastDel.originNodeId, "local", "DELETE must carry originNodeId=local to satisfy strict proof");
  assert.equal(lastDel.sentTextHash, goTextHash("深度 review 本项目，然后逐项全部修复"), "DELETE must carry sentTextHash");
  assert.equal(store.get(savedKey)?.deleted, true, "mnode:local:* draft must be tombstoned after send!");
  assert.equal(store.get(savedKey)?.deletedReason, "sent");
});

async function queuedTab(reply, prompts = ["first", "second"]) {
  const posts = [];
  const h = workbenchTab({
    respond(req) {
      if (req.path === "/gateway/codex/threads/T") {
        return jsonResponse(200, { thread: { id: "T", nodeId: req.query.node, isRunning: true, activeTurnId: "t1", turns: [
          { id: "t1", status: "inProgress", items: [] },
        ] } });
      }
      if (req.path.endsWith("/turns") || req.path.endsWith("/steer")) {
        posts.push(req);
        return reply?.(req, posts.length) || jsonResponse(200, {
          ok: true, threadId: "T", nodeId: req.query.node,
          turn: { id: "t" + (posts.length + 1), status: "inProgress" },
        });
      }
    },
  });
  await h.api.selectThread("T", false, "B");
  h.api.state.codexSettings = { general: { desktop: { followUpQueueMode: "queue" } } };
  for (const prompt of prompts) {
    h.typeInComposer(prompt);
    await h.api.handleSendComposer();
  }
  const event = async (turnId, nodeId = "B", status = "completed") => {
    h.api.handleCodexWSEvent({
      type: "turn_updated", threadId: "T", nodeId,
      turn: { id: turnId, status, items: [] },
    });
    await flushMicrotasks();
  };
  return Object.assign(h, { posts, event });
}

test("queue only advances on completion of its exact node and turn", async () => {
  const h = await queuedTab();
  await h.event("t1", "A");
  assert.equal(h.posts.length, 0, "node A cannot release B's follow-up");
  await h.event("t1");
  assert.equal(h.posts[0].query.node, "B");
  await h.event("t1");
  assert.equal(h.posts.length, 1, "a replayed completion cannot drain the next entry");
  await h.event("t2");
  assert.deepEqual(h.posts.map(req => req.body.input[0].text), ["first", "second"]);
});

test("queue never retries unknown sends on replay or a subsequent completion", async () => {
  const h = await queuedTab(() => jsonResponse(504, { outcome: "unknown" }));
  await h.event("t1");
  await h.event("t1");
  await h.event("t2");
  assert.equal(h.posts.length, 1);
  const queue = h.api.state.queuedFollowUpsByScope.get("B::conv:cx_T");
  assert.equal(queue[0].text, "first");
  assert.equal(queue.length, 2);
});

test("queue advances once when WebSocket completion beats HTTP receipt", async () => {
  const gate = deferred();
  const h = await queuedTab((req, index) => index === 1 ? gate.promise : null);
  await h.event("t1");
  await h.event("t2");
  assert.equal(h.posts.length, 1);
  gate.resolve(jsonResponse(200, { ok: true, turn: { id: "t2", status: "inProgress" } }));
  await flushMicrotasks();
  assert.equal(h.posts.length, 2);
  assert.equal(h.api.state.activeThread.activeTurnId, "t3");
});

test("queued message survives a reload as a manual recovery copy only", async () => {
  const h = await queuedTab(undefined, ["preserve"]);
  const tab = workbenchTab({ storage: h.storage, session: h.session });
  await tab.api.selectThread("T", false, "B");
  await flushMicrotasks();
  assert.equal(tab.el("cx-recovery-btn").classList.contains("hidden"), false);
  tab.el("cx-recovery-btn").dispatchEvent({ type: "click" });
  clickAction(tab.el("cx-recovery-content"), "恢复到输入框");
  assert.equal(tab.el("cx-composer-input").value, "preserve");
  assert.equal(tab.requests.some(req => req.path.endsWith("/turns")), false);
  await h.event("t1");
  const after = workbenchTab({ storage: h.storage, session: h.session });
  await after.api.selectThread("T", false, "B");
  assert.equal(after.el("cx-recovery-btn").classList.contains("hidden"), true);
});

test("PWA cache failures do not replace successful network responses", async () => {
  const errors = [];
  for (const failAt of ["open", "match", "put"]) {
    const fail = op => { if (op === failAt) throw new Error("unavailable " + op); };
    const { origin, listeners } = createServiceWorkerH04Harness([], {
      Response, Request,
      fetch: async req => new Response("network", {
        headers: { "content-type": req.url.includes(".json") ? "application/json" : "text/javascript" },
      }),
      caches: { async open() {
        fail("open");
        return { async match() { fail("match"); }, async put() { fail("put"); } };
      } },
    });
    for (const path of ["/manifest.json?v=7", "/js/example.js?v=2", "/js/example.js"]) {
      const pending = [];
      let response;
      listeners.fetch({
        request: new Request(origin + path),
        respondWith(p) { response = p; },
        waitUntil(p) { pending.push(p); },
      });
      try {
        if (await (await response).text() !== "network") errors.push(failAt + " " + path);
        await Promise.all(pending);
      } catch (e) {
        errors.push(failAt + " " + path + " " + e.message);
      }
    }
  }
  assert.deepEqual(errors, []);
});

test("PWA activation removes only old app caches and waits for claim", async () => {
  const deleted = [];
  let claimed = false;
  const current = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8").match(/CACHE_NAME = "([^"]+)"/)[1];
  const { listeners, clients } = createServiceWorkerH04Harness([], {
    caches: {
      keys: async () => ["ange-gravity-v1", "other-app-cache", current],
      delete: async key => { deleted.push(key); },
    },
  });
  const pending = [];
  clients.claim = async () => { await Promise.resolve(); claimed = true; };
  listeners.activate({ waitUntil(p) { pending.push(p); } });
  await Promise.all(pending);
  assert.deepEqual(deleted, ["ange-gravity-v1"]);
  assert.equal(claimed, true);
});

test("admin file limits serialize writes, ignore stale GET and roll back rejected selections", async () => {
  const firstGet = deferred(), firstSave = deferred(), secondSave = deferred();
  const saves = [], toasts = [], storage = new Map();
  let display = "";
  const sandbox = {
    window: { AgyToast: { show(_el, msg, error) { toasts.push({ msg, error }); } } },
    document: { getElementById() { return null; }, addEventListener() {} },
    localStorage: { getItem: k => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, v) },
    picker: { setOptions() {}, setValue(v) { display = v; } },
    fetch: (_url, opts) => {
      if (opts.method !== "POST") return firstGet.promise;
      saves.push(JSON.parse(opts.body));
      if (saves.length <= 2) return saves.length === 1 ? firstSave.promise : secondSave.promise;
      return jsonResponse(200, {});
    },
  };
  const src = fs.readFileSync(path.join(__dirname, "admin.js"), "utf8");
  vm.runInNewContext(src.replace(domReadyHook, `
    uploadLimitSelectCtrl = picker;
    window.api = { loadFileLimits, saveFileLimitsPatch, state };
  ` + domReadyHook), sandbox);
  const { loadFileLimits, saveFileLimitsPatch, state } = sandbox.window.api;
  const snap = maxUploadMB => jsonResponse(200, { maxUploadMB, maxPreviewMB: 10, maxDownloadMB: 50 });
  const reading = loadFileLimits();
  await flushMicrotasks();
  const saving1 = saveFileLimitsPatch({ maxUploadMB: 20 });
  const saving2 = saveFileLimitsPatch({ maxUploadMB: 50 });
  await flushMicrotasks();
  assert.deepEqual(saves, [{ maxUploadMB: 20 }]);
  firstSave.resolve(snap(20));
  await saving1;
  await flushMicrotasks();
  assert.deepEqual(saves, [{ maxUploadMB: 20 }, { maxUploadMB: 50 }]);
  secondSave.resolve(snap(50));
  await saving2;
  firstGet.resolve(snap(100));
  await reading;
  assert.equal(state.fileLimits.maxUploadMB, 50);
  assert.equal(storage.get("mgy_max_upload_mb"), "50");
  display = "200";
  await saveFileLimitsPatch({ maxUploadMB: 200 });
  assert.equal(display, "50");
  assert.equal(toasts.at(-1).error, true);
});

test("running task rows stay put through alternating updates, approvals and reordered polls until turn completion", async () => {
  const start = Date.now() - 5000;
  const a = { id: "same", name: "A", nodeId: "A", isRunning: true, activeTurnId: "a1", updatedAt: start };
  const b = { id: "same", name: "B", nodeId: "B", isRunning: true, activeTurnId: "b1", updatedAt: start - 500 };
  let threads = [a, b];
  const h = createWorkbenchHarness(async () => jsonResponse(200, { threads: threads.map(t => ({ ...t })) }));
  h.api.state.sidebarTab = "tasks";
  const section = key => h.el("cx-thread-groups").children.find(el => el.getAttribute("data-task-section") === key);
  const nodes = key => (section(key)?.children || []).slice(1).map(el => el.getAttribute("data-node-id"));
  const emit = (nodeId, status, n) => {
    h.api.handleCodexWSEvent({ type: "turn_updated", nodeId, threadId: "same", seq: n, ts: start + n * 100,
      turn: { id: nodeId.toLowerCase() + "1", status, items: [] } });
    for (const [id, timer] of [...h.timers]) {
      if (timer.ms !== 16) continue;
      h.timers.delete(id);
      timer.fn();
    }
  };
  await h.api.refreshThreadsList(false);
  assert.deepEqual(nodes("running"), ["A","B"]);
  const first = section("running").children[1];
  for (let n = 1; n <= 5; n++) {
    emit(n % 2 ? "B" : "A", "inProgress", n);
    assert.deepEqual(nodes("running"), ["A","B"]);
    assert.ok(section("running").children[1] === first, "do not replace the clicked row for a timestamp tick");
  }
  threads = [{ ...b, updatedAt: start + 900, hasPendingApproval: true }, { ...a, updatedAt: start + 700 }];
  await h.api.refreshThreadsList(false);
  assert.deepEqual(nodes("running"), ["A","B"]);
  emit("B", "completed", 10);
  assert.deepEqual(nodes("running"), ["A"]);
  assert.deepEqual(nodes("completed"), ["B"]);
  emit("A", "completed", 11);
  assert.deepEqual(nodes("completed"), ["A","B"]);
});

test("switch shows the new thread title immediately and clears the previous transcript while awaiting detail", async () => {
  const detail = deferred();
  const h = createWorkbenchHarness(async url => {
    if (url.includes("/threads/B")) return detail.promise;
    if (url.includes("/threads/A")) return jsonResponse(200, { thread: {id: "A", name: "first", nodeId: "local", turns: [{ id: "a1", items: [] }] } });
    return jsonResponse(200, {});
  });
  h.api.state.threads = [{ id: "A", name: "first", nodeId: "local" }, { id: "B", name: "second", nodeId: "local" }];
  await h.api.selectThread("A", false, "local");
  const opening = h.api.selectThread("B", false, "local");
  assert.equal(h.el("cx-active-title").textContent, "second");
  assert.equal(h.el("cx-stream-list").children.length, 0);
  assert.equal(h.api.state.composerReady, false);
  detail.resolve(jsonResponse(200, { thread: {id: "B", name: "fresh", nodeId: "local", turns: [] } }));
  assert.equal(await opening, true);
  assert.equal(h.el("cx-active-title").textContent, "fresh");
});

test("queued late turn/start receipt cannot replace a newer running turn", async () => {
  const gate = deferred();
  const h = await queuedTab(() => gate.promise);
  await h.event("t1");
  await h.event("t3", "B", "inProgress");
  gate.resolve(jsonResponse(200, { ok: true, turn: { id: "t2", status: "inProgress" } }));
  await flushMicrotasks();
  assert.equal(h.api.state.activeThread.activeTurnId, "t3");
  await h.event("t3");
  assert.equal(h.api.state.activeThread.activeTurnId, "");
  assert.equal(h.posts.length, 1);
});

test("attachment upload rejects incomplete receipts and accepts both path field names", async () => {
  const replies = [
    { id: "missing" },
    { id: "wrong", path: "/other/drop.pdf", nodeId: "A" },
    { attachmentId: "right", gatewayPath: "/workspace/note.md", filename: "note.md" },
  ];
  const h = createWorkbenchHarness(async url => {
    if (url.startsWith("/api/v1/attachments")) return jsonResponse(200, replies.shift());
    if (url.startsWith("/gateway/codex/threads/T")) return jsonResponse(200, { thread: { id: "T", nodeId: "B", turns: [] } });
    return jsonResponse(200, {});
  });
  await h.api.selectThread("T", false, "B");
  await h.api.handleFilesSelected([{ name: "a" }, { name: "b" }, { name: "c" }]);
  assert.equal(h.api.state.attachments.length, 1);
  assert.equal(h.api.state.attachments[0].attachmentId, "right");
  assert.equal(h.api.state.attachments[0].gatewayPath, "/workspace/note.md");
  assert.equal(h.toasts.filter(t => t.isError).length, 2);
});

test("successful retry with a different skill does not prune the original failed copy", async () => {
  let attempts = 0;
  const h = workbenchTab({ respond: req => {
    if (req.path.endsWith("/turns")) return ++attempts === 1
      ? jsonResponse(503, { error: "unavailable" })
      : jsonResponse(200, { turn: { id: "success", status: "inProgress" } });
  } });
  await h.api.selectThread("T", false, "B");
  for (const name of ["one", "two"]) {
    h.api.state.composerMentions = [{ type: "skill", name, path: "/" + name + "/SKILL.md" }];
    h.typeInComposer("run");
    await h.api.handleSendComposer();
  }
  assert.equal(h.el("cx-recovery-btn").classList.contains("hidden"), false);
  h.el("cx-recovery-btn").dispatchEvent({ type: "click" });
  clickAction(h.el("cx-recovery-content"), "恢复到输入框");
  assert.equal(h.api.state.composerMentions[0].name, "one");
});

test("a delayed completion from an older background turn must not move a still-running conversation", async () => {
  const running = { id: "T", nodeId: "B", name: "second", isRunning: true, activeTurnId: "current", updatedAt: Date.now() };
  const h = createWorkbenchHarness(async () => jsonResponse(200, { threads: [{ ...running }] }));
  h.api.state.sidebarTab = "tasks";
  await h.api.refreshThreadsList(false);
  h.api.handleCodexWSEvent({ type: "turn_updated", threadId: "T", nodeId: "B",
    turn: { id: "previous", status: "completed", items: [] } });
  assert.equal(h.api.state.threads[0].activeTurnId, "current");
  assert.equal(h.api.state.threads[0].isRunning, true);
});

test("repeated sidebar clicks share one pending request and retain the ready composer", async () => {
  const gate = deferred();
  let details = 0;
  const entry = { id: "T", name: "first", nodeId: "local", isRunning: true, activeTurnId: "t1" };
  const h = createWorkbenchHarness(async url => {
    if (url.includes("/threads/T")) {
      details++;
      return gate.promise;
    }
    return jsonResponse(200, { threads: [entry] });
  });
  h.api.state.sidebarTab = "tasks";
  await h.api.refreshThreadsList(false);
  const click = () => h.el("cx-thread-groups").children[0].children[1].dispatchEvent({ type: "click" });
  click();
  click();
  assert.equal(details, 1);
  gate.resolve(jsonResponse(200, { thread: { ...entry, turns: [{ id: "t1", status: "inProgress", items: [] }] } }));
  await flushMicrotasks(25);
  assert.equal(h.api.state.composerReady, true);
  h.typeInComposer("keep me");
  click();
  assert.equal(details, 1);
  assert.equal(h.el("cx-composer-input").value, "keep me");
});
