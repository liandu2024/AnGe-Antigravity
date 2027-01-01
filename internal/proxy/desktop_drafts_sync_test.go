package proxy

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDesktopDraftsSyncScriptEmbeddingAndSafety(t *testing.T) {
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja", ""} {
		script := desktopDraftsSyncScript(lang)
		if len(script) < 4000 {
			t.Fatalf("desktopDraftsSyncScript(%q) unexpectedly short: %d bytes", lang, len(script))
		}
		if strings.Contains(strings.ToLower(script), "</script>") {
			t.Fatalf("desktopDraftsSyncScript(%q) contains unescaped </script> tag", lang)
		}
		if !strings.Contains(script, "__MGY_DESKTOP_DRAFTS_SYNC_LOADED__") {
			t.Fatalf("desktopDraftsSyncScript(%q) missing idempotency guard", lang)
		}
	}

	// Verify escaping when raw source contains </script>
	orig := desktopDraftsSyncScriptRaw
	t.Cleanup(func() { desktopDraftsSyncScriptRaw = orig })
	desktopDraftsSyncScriptRaw = `console.log("</script></SCRIPT>");`
	escaped := desktopDraftsSyncScript("zh")
	if strings.Contains(strings.ToLower(escaped), "</script>") {
		t.Fatalf("desktopDraftsSyncScript failed to escape </script>: %s", escaped)
	}
	if !strings.Contains(escaped, `<\/script>`) || !strings.Contains(escaped, `<\/SCRIPT>`) {
		t.Fatalf("expected escaped script closing tags, got: %s", escaped)
	}
}

func TestDesktopDraftsSyncScriptKeyHooks(t *testing.T) {
	script := desktopDraftsSyncScript("zh")

	required := []string{
		// Storage & Identity
		`"conversation-input-drafts"`,
		`"mgy_draft_device_id"`,
		`"Desktop Web"`,
		`new StorageEvent("storage"`,
		// Scope Mapping
		`"conv:"`,
		`"new:home"`,
		`"new:project:"`,
		`"session:"`,
		// Endpoints & Realtime WS
		`"/gateway/drafts"`,
		`"/api/v1/attachments"`,
		`?preview=thumb`,
		`/gateway/events`,
		`drafts_changed`,
		// Lexical RichText Sidecar
		`extractPlainTextFromLexical`,
		`buildLexicalEditorStateFromText`,
		`"lexical-v1"`,
		`baseTextHash`,
		// SendUserCascadeMessage Attachment + draftScopeKey Injection
		`SendUserCascadeMessage`,
		`draftScopeKey`,
		// 4-Rule Conflict Resolution & Focus Protection
		`superseded_by_sent`,
		`removedAttachmentIds`,
		`keepalive`,
		`isComposerFocused`,
		`mergeAttachmentsORSet`,
		// UI Surfaces (Inbox Popover, Attachments Bar, Conflict Banner)
		`跨端草稿箱`,
		`使用远端版本`,
		`保留当前并覆盖`,
		`合并两版`,
		`mgy-drafts-inbox-btn`,
		`mgy-drafts-popover`,
		`mgy-draft-attachments-bar`,
		`mgy-draft-conflict-bar`,
	}
	for _, needle := range required {
		if !strings.Contains(script, needle) {
			t.Errorf("desktopDraftsSyncScript missing expected hook/token: %q", needle)
		}
	}
}

func TestDesktopDraftsSyncJSSHA256MatchesGoHashDraftText(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	samples := []string{
		"",
		"hello world",
		"跨端草稿同步测试 🚀\n第二行内容",
		strings.Repeat("abc123你好", 200),
	}

	for _, sample := range samples {
		want := hashDraftText(sample)
		js := `
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");
class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}
const sandbox = {
  setTimeout: () => 0, clearTimeout: () => {}, setInterval: () => 0,
  URLSearchParams, TextEncoder, TextDecoder, Headers,
  Uint8Array, Uint32Array, DataView, ArrayBuffer,
  Storage: MockStorage,
  StorageEvent: class {},
  WebSocket: class { close() {} },
  location: { pathname: "/", search: "", protocol: "http:", host: "127.0.0.1:58900" },
  history: { pushState: () => {}, replaceState: () => {} },
  document: {
    readyState: "complete", hidden: false, visibilityState: "visible",
    head: { appendChild: () => {} }, body: null, documentElement: null, activeElement: null,
    getElementById: () => null, querySelector: () => null, addEventListener: () => {},
    createElement: () => ({ setAttribute: () => {}, addEventListener: () => {}, style: {}, dataset: {}, classList: { add(){}, remove(){}, toggle(){} } }),
  },
  MutationObserver: class { observe() {} },
  requestAnimationFrame: (fn) => fn(),
  localStorage: new MockStorage(),
  crypto: { randomUUID: () => "11111111-2222-3333-4444-555555555555" },
  fetch: async () => ({ ok: true, status: 200, json: async () => ({}) }),
  addEventListener: () => {},
};
sandbox.window = sandbox;
vm.runInNewContext(src, sandbox);
process.stdout.write(sandbox.window.__MGY_DESKTOP_DRAFTS__.sha256TextPrefix(process.argv[1]));
`
		cmd := exec.Command(nodeBin, "-e", js, sample)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node execution failed for sample %q: %v (%s)", sample, err, string(out))
		}
		got := strings.TrimSpace(string(out))
		if got != want {
			t.Fatalf("sha256TextPrefix(%q) = %q, want Go hashDraftText = %q", sample, got, want)
		}
	}
}

func TestDesktopDraftsThemePerfContracts(t *testing.T) {
	drScript := desktopDraftsSyncScript("zh")

	// T1-001: Dark theme selectors match Antigravity 2.37.0 body.dark & color-scheme: dark
	for _, sel := range []string{
		":root:has(> body.dark)",
		"body.dark",
		"body.dark-theme",
		"body.theme-dark",
		`html[style*="color-scheme: dark"]`,
		`[data-theme="dark"]`,
	} {
		if !strings.Contains(drScript, sel) {
			t.Errorf("drafts_sync missing dark theme selector %q", sel)
		}
	}

	// T4-006: Shared events bus factory
	if !strings.Contains(drScript, "__MGY_GET_EVENTS_BUS__") {
		t.Errorf("drafts_sync missing shared __MGY_GET_EVENTS_BUS__ factory")
	}

	// T3-008 & T3-012 & T3-015 checks
	if !strings.Contains(drScript, "MAX_ATTACHMENTS_PER_MSG = 24") {
		t.Errorf("desktop_drafts_sync.js MAX_ATTACHMENTS_PER_MSG must be 24")
	}
	if strings.Contains(drScript, "readLocalDraftsStore") {
		t.Errorf("desktop_drafts_sync.js still references undefined readLocalDraftsStore")
	}
	if !strings.Contains(drScript, `CONFLICT_MERGE_DIVIDER = "\n\n---\n\n"`) {
		t.Errorf("desktop_drafts_sync.js missing unified CONFLICT_MERGE_DIVIDER")
	}
}

func TestDesktopDraftsSyncBehavioralStateMachineInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const draftsSrc = fs.readFileSync("desktop_drafts_sync.js", "utf8");

class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}

let globalUuidCounter = 0;

function makeSandbox(opts = {}) {
  const wsInstances = [];
  const docListeners = new Map();
  const winListeners = new Map();
  const fetchCalls = [];
  const elementsById = new Map();
  const localStorage = opts.localStorage || new MockStorage();
  const sessionStorage = opts.sessionStorage || new MockStorage();

  // Mock Lexical 2.37.0 editor WITHOUT parseEditorState, WITH update/getEditorState/_nodeMap/registerUpdateListener
  let editorText = opts.initialEditorText || "";
  const lexicalListeners = [];
  let rootCleared = false;
  const mockRoot = {
    clear() { editorText = ""; rootCleared = true; },
    select() {},
  };
  const makeEditorState = (txt) => ({
    _nodeMap: new Map([["root", mockRoot]]),
    toJSON() {
      const lines = txt ? txt.split("\n") : [""];
      return {
        root: {
          type: "root",
          version: 1,
          children: lines.map((l) => ({
            type: "paragraph",
            version: 1,
            children: l ? [{ type: "text", text: l, version: 1 }] : [],
          })),
        },
      };
    },
  });
  const mockLexical = {
    getEditorState() { return makeEditorState(editorText); },
    update(fn, updateOpts) {
      fn();
      const tags = new Set(updateOpts && updateOpts.tag ? [updateOpts.tag] : []);
      const es = makeEditorState(editorText);
      for (const l of lexicalListeners) {
        l({ editorState: es, tags, dirtyElements: new Set(["root"]), dirtyLeaves: new Set(["t1"]) });
      }
    },
    registerUpdateListener(fn) {
      lexicalListeners.push(fn);
      return () => {};
    },
    dispatchCommand() { return false; },
    _emitUserEdit(nextText) {
      editorText = nextText;
      const es = makeEditorState(editorText);
      for (const l of lexicalListeners) {
        l({ editorState: es, tags: new Set(), dirtyElements: new Set(["root"]), dirtyLeaves: new Set(["t1"]) });
      }
    },
  };

  const nativeAttEls = [];
  const mockEditorEl = {
    tagName: "DIV",
    nodeType: 1,
    isContentEditable: true,
    __lexicalEditor: mockLexical,
    get innerText() { return editorText; },
    get textContent() { return editorText; },
    firstElementChild: null,
    focus() {},
    blur() {},
    contains(x) { return x === mockEditorEl; },
    dispatchEvent(ev) {
      if (ev && ev.type === "paste" && ev.clipboardData) {
        const pasted = ev.clipboardData.getData("text/plain") || "";
        editorText = editorText + pasted;
      }
      return true;
    },
  };
  const mockComposerParent = {
    insertBefore(child) { if (child.id) elementsById.set(child.id, child); child.parentElement = mockComposerParent; },
    appendChild(child) { if (child.id) elementsById.set(child.id, child); child.parentElement = mockComposerParent; },
  };
  const mockComposerBox = {
    id: "antigravity.agentSidePanelInputBox",
    nodeType: 1,
    isConnected: true,
    parentElement: mockComposerParent,
    contains(x) { return x === mockComposerBox || x === mockEditorEl || nativeAttEls.includes(x); },
    querySelector(sel) {
      if (sel.includes("contenteditable")) return mockEditorEl;
      return null;
    },
    querySelectorAll(sel) {
      if (sel.includes("input-attachment")) return nativeAttEls.filter((e) => e.isConnected);
      return [];
    },
  };
  elementsById.set(mockComposerBox.id, mockComposerBox);

  class MockWS {
    constructor(url) {
      this.url = url;
      this.readyState = 1; // OPEN
      this.sent = [];
      wsInstances.push(this);
    }
    send(d) { this.sent.push(d); }
    close() { this.readyState = 3; }
  }
  MockWS.OPEN = 1;
  MockWS.CONNECTING = 0;
  MockWS.CLOSED = 3;

  const makeEl = (tag) => {
    const el = {
      tagName: String(tag || "DIV").toUpperCase(),
      nodeType: 1,
      id: "",
      style: {},
      dataset: {},
      _attrs: new Map(),
      _html: "",
      isConnected: true,
      parentElement: null,
      classList: {
        _s: new Set(),
        add(c) { this._s.add(c); },
        remove(c) { this._s.delete(c); },
        toggle(c, v) { if (v) this._s.add(c); else this._s.delete(c); },
        contains(c) { return this._s.has(c); },
      },
      setAttribute(k, v) { this._attrs.set(k, String(v)); if (k === "id") { this.id = String(v); elementsById.set(this.id, this); } },
      getAttribute(k) { return this._attrs.has(k) ? this._attrs.get(k) : null; },
      removeAttribute(k) { this._attrs.delete(k); },
      addEventListener() {},
      querySelector() { return null; },
      querySelectorAll() { return []; },
      appendChild(c) { if (c && c.id) elementsById.set(c.id, c); c.parentElement = el; },
      insertBefore(c) { if (c && c.id) elementsById.set(c.id, c); c.parentElement = el; },
      closest() { return null; },
      remove() { this.isConnected = false; if (this.id) elementsById.delete(this.id); },
      get innerHTML() { return this._html; },
      set innerHTML(v) { this._html = String(v); },
    };
    return el;
  };

  const sandbox = {
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
    setInterval: () => 0,
    clearInterval: () => {},
    queueMicrotask: (fn) => Promise.resolve().then(fn),
    URL, URLSearchParams, TextEncoder, TextDecoder, Headers, Blob,
    Uint8Array, Uint32Array, DataView, ArrayBuffer,
    Storage: MockStorage,
    StorageEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    CustomEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    Event: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    DataTransfer: class {
      constructor() { this._d = new Map(); }
      setData(k, v) { this._d.set(k, String(v)); }
      getData(k) { return this._d.get(k) || ""; }
    },
    ClipboardEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    PopStateEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init); } },
    Element: class { setAttribute() {} },
    HTMLIFrameElement: class {},
    CSS: { escape: (s) => String(s) },
    navigator: { clipboard: { writeText: async () => {} } },
    WebSocket: MockWS,
    location: { pathname: opts.pathname || "/c/11111111-1111-1111-1111-111111111111", search: "", protocol: "http:", host: "127.0.0.1:58900", href: "http://127.0.0.1:58900/c/11111111-1111-1111-1111-111111111111" },
    history: { pushState: () => {}, replaceState: () => {} },
    getSelection: () => ({ removeAllRanges() {}, addRange() {} }),
    document: {
      readyState: "complete",
      hidden: false,
      visibilityState: "visible",
      head: makeEl("head"),
      body: makeEl("body"),
      documentElement: makeEl("html"),
      activeElement: null,
      getElementById(id) { return elementsById.get(id) || null; },
      querySelector(sel) {
        if (sel.includes("agent-input-box") || sel.includes("chat-composer")) return mockComposerBox;
        return null;
      },
      querySelectorAll() { return []; },
      createElement: makeEl,
      createRange: () => ({ setStart() {}, setEnd() {}, selectNodeContents() {}, collapse() {} }),
      execCommand(cmd, _ui, val) {
        if (cmd === "delete") { editorText = ""; return true; }
        if (cmd === "insertText") { editorText = editorText + String(val || ""); return true; }
        return true;
      },
      addEventListener(t, fn) {
        if (!docListeners.has(t)) docListeners.set(t, []);
        docListeners.get(t).push(fn);
      },
      removeEventListener() {},
    },
    MutationObserver: class { observe() {} disconnect() {} },
    requestAnimationFrame: (fn) => fn(),
    localStorage,
    sessionStorage,
    crypto: { randomUUID: () => "aaaaaaaa-bbbb-cccc-dddd-" + String(++globalUuidCounter).padStart(12, "0") },
    fetch: async (url, init) => {
      fetchCalls.push({ url, init });
      if (opts.fetchHandler) return opts.fetchHandler(url, init);
      return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({}) };
    },
    addEventListener(t, fn) {
      if (!winListeners.has(t)) winListeners.set(t, []);
      winListeners.get(t).push(fn);
    },
    removeEventListener() {},
    dispatchEvent() {},
  };
  sandbox.window = sandbox;
  return {
    sandbox, wsInstances, fetchCalls, mockLexical, mockEditorEl, mockComposerBox,
    nativeAttEls, elementsById, getEditorText: () => editorText, setEditorText: (v) => { editorText = v; },
    wasRootCleared: () => rootCleared, resetRootCleared: () => { rootCleared = false; },
    triggerWinEvent(t, ev) { (winListeners.get(t) || []).forEach((fn) => fn(ev || {})); },
    triggerDocEvent(t, ev) { (docListeners.get(t) || []).forEach((fn) => fn(ev || {})); },
  };
}

(async () => {
  // 1. T3-005 + T4-006: Per-tab sessionStorage DEVICE_ID (desk-*) & Shared ONE /gateway/events WebSocket!
  const sharedLS = new MockStorage();
  const tabA = makeSandbox({ localStorage: sharedLS });
  vm.runInNewContext(draftsSrc, tabA.sandbox);

  const tabB = makeSandbox({ localStorage: sharedLS });
  vm.runInNewContext(draftsSrc, tabB.sandbox);

  const idA = tabA.sandbox.window.__MGY_DESKTOP_DRAFTS__.deviceId;
  const idB = tabB.sandbox.window.__MGY_DESKTOP_DRAFTS__.deviceId;
  assert.ok(idA.startsWith("desk-"), "Tab A deviceId should start with desk-, got: " + idA);
  assert.ok(idB.startsWith("desk-"), "Tab B deviceId should start with desk-, got: " + idB);
  assert.notStrictEqual(idA, idB, "Separate tabs sharing localStorage must have distinct sessionStorage deviceIds");
  assert.strictEqual(sharedLS.getItem("mgy_draft_device_id"), null, "DEVICE_ID must live in sessionStorage, not shared localStorage");
  assert.strictEqual(tabA.wsInstances.length, 1, "power_tools + drafts_sync must share ONE /gateway/events WebSocket, got: " + tabA.wsInstances.length);
  assert.strictEqual(tabA.sandbox.window.__MGY_GET_EVENTS_BUS__().isOpen(), true);
  let sessionChecks = 0;
  tabB.sandbox.window.__MGY_CHECK_DESKTOP_SESSION__ = async () => {
    sessionChecks++;
    tabB.sandbox.window.__MGY_DESKTOP_SESSION_ENDED__ = true;
    return false;
  };
  tabB.wsInstances[0].close();
  await tabB.wsInstances[0].onclose();
  tabB.triggerWinEvent("online");
  tabB.sandbox.window.__MGY_GET_EVENTS_BUS__().reconnect();
  assert.strictEqual(sessionChecks, 1, "disconnect must recheck the account before retrying");
  assert.strictEqual(tabB.wsInstances.length, 1, "expired session must stop reconnects");

  // 2. T3-002: applyTextToLiveEditor on Lexical 2.37.0 without parseEditorState
  const api = tabA.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  tabA.setEditorText("Old local text");
  tabA.resetRootCleared();
  api.applyTextToLiveEditor("Fresh remote text", { userInitiated: true });
  assert.strictEqual(tabA.wasRootCleared(), true, "Lexical root.clear() must be invoked before inserting replacement text");
  assert.strictEqual(tabA.getEditorText(), "Fresh remote text", "Use Remote must replace, never append");

  // Merge Both must write merged text ONCE with unified divider "\n\n---\n\n"
  const cid = "11111111-1111-1111-1111-111111111111";
  const sk = "conv:" + cid;
  const st = api.getScopeState(sk);
  tabA.setEditorText("Local paragraph");
  st.text = "Local paragraph";
  st.conflict = {
    serverDraft: { scopeKey: sk, rev: 5, text: "Remote paragraph", attachments: [] },
    localText: "Local paragraph",
    localAttachments: [],
    mergedAttachments: [],
  };
  api.resolveConflictMergeBoth(sk);
  assert.strictEqual(tabA.getEditorText(), "Local paragraph\n\n---\n\nRemote paragraph", "Merge Both must not duplicate local text");

  // Authoritative sent clear must completely empty editor
  api.applyTextToLiveEditor("", { userInitiated: true });
  assert.strictEqual(tabA.getEditorText(), "", "Sent clear must leave editor completely empty");

  // 3. T3-003: F5 reload with SAME sessionStorage DEVICE_ID & persisted rev MUST hydrate text + attachments!
  const reloadLS = new MockStorage();
  const reloadSS = new MockStorage();
  reloadSS.setItem("mgy_draft_device_id", "desk-same-tab-f5");
  reloadLS.setItem("mgy_draft_revs", JSON.stringify({ [sk]: { rev: 4, textHash: api.sha256TextPrefix("Saved before F5"), attSig: "" } }));
  const tabReload = makeSandbox({ localStorage: reloadLS, sessionStorage: reloadSS });
  vm.runInNewContext(draftsSrc, tabReload.sandbox);
  const rApi = tabReload.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  const imgAtt = { attachmentId: "0123456789abcdef", kind: "image", filename: "shot.png", mimeType: "image/png", sizeBytes: 1234, sha256: "a".repeat(64) };
  rApi.applyRemoteDraft({
    scopeKey: sk,
    rev: 4,
    text: "Saved before F5",
    textHash: rApi.sha256TextPrefix("Saved before F5"),
    attachments: [imgAtt],
    updatedByDeviceId: "desk-same-tab-f5",
    deleted: false,
  }, { isInitialBoot: true });
  const rSt = rApi.getScopeState(sk);
  assert.strictEqual(rSt.text, "Saved before F5", "Initial boot must hydrate own text after F5 reload");
  assert.strictEqual(rSt.attachments.length, 1, "Initial boot must hydrate own attachments after F5 reload");
  assert.strictEqual(tabReload.getEditorText(), "Saved before F5", "Initial boot must hydrate live editor");

  // 4. T3-001 & T3-004: Native attachment reconciliation prevents duplicates & bidirectional removal works!
  let nativeRemoveClicked = false;
  const nativeChip = {
    isConnected: true,
    getAttribute(k) { return k === "title" ? "shot.png" : null; },
    querySelector(sel) {
      if (sel === "img") return { getAttribute(k) { return k === "alt" ? "shot.png" : ""; } };
      if (sel.includes("button")) return { click() { nativeRemoveClicked = true; nativeChip.isConnected = false; } };
      return null;
    },
    textContent: "shot.png",
  };
  tabReload.nativeAttEls.push(nativeChip);
  const rec = rApi.reconcileNativeDisplayedAttachments(sk, rSt.attachments);
  assert.strictEqual(rec.matchedIds.has("0123456789abcdef"), true, "Native attachment should match and suppress duplicate roaming chip");

  // Bidirectional removal from roaming bar -> clicks native remove button & marks removedAttachmentIds
  rApi.removeAttachmentFromScope(sk, "0123456789abcdef", { syncNative: true });
  assert.strictEqual(nativeRemoveClicked, true, "Removing attachment must click native composer remove button");
  assert.strictEqual(rSt.attachments.length, 0, "Attachment must be removed from scope state");
  assert.ok(rSt.removedAttachmentIds.includes("0123456789abcdef"), "Attachment ID must be recorded in removedAttachmentIds");

  // 5. T3-006 & T3-007: Lexical update listener detects multiline Markdown paste with ZERO 650ms blackout + popstate flush!
  tabReload.mockLexical._emitUserEdit("# Heading\n- item 1\n- item 2");
  assert.strictEqual(rSt.text, "# Heading\n- item 1\n- item 2", "Lexical update listener must immediately capture multiline Markdown paste");
  assert.strictEqual(rSt.dirty, true, "Multiline paste must mark draft dirty");
  // Simulate popstate immediately after typing last char
  tabReload.mockLexical._emitUserEdit("abcZ");
  tabReload.sandbox.location.pathname = "/c/22222222-2222-2222-2222-222222222222";
  tabReload.triggerWinEvent("popstate");
  const putCall = tabReload.fetchCalls.find((c) => c.url === "/gateway/drafts" && c.init && c.init.method === "PUT" && String(c.init.body || "").includes("abcZ"));
  assert.ok(putCall, "popstate must flush the very last typed character 'abcZ' without truncation");

  // 6. T3-008: Attachment cap is 24
  assert.strictEqual(rApi.MAX_ATTACHMENTS_PER_MSG, 24);
  const many = Array.from({ length: 26 }, (_, i) => ({
    attachmentId: i.toString(16).padStart(16, "0"),
    kind: "file",
    filename: "f" + i + ".txt",
    sha256: i.toString(16).padStart(64, "0"),
  }));
  assert.strictEqual(rApi.mergeAttachmentsORSet([], [], many, []).length, 24, "OR-Set merge cap must be 24");

  // 7. T3-009: /connect-websocket SendUserCascadeMessage (with payload > 512B) cancels push WITHOUT wiping local draft prematurely
  const wsTab = makeSandbox();
  vm.runInNewContext(draftsSrc, wsTab.sandbox);
  const wsApi = wsTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  const wsSt = wsApi.getScopeState(sk);
  wsSt.text = "Pending WS message";
  wsSt.dirty = true;
  const connectWs = new wsTab.sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  const bigBuf = new Uint8Array(2048);
  const marker = new TextEncoder().encode("SendUserCascadeMessage");
  bigBuf.set(marker, 1024); // beyond old 512B cap!
  connectWs.send(bigBuf.buffer);
  assert.strictEqual(wsSt.text, "Pending WS message", "WS send must NOT prematurely wipe local draft before server confirmation");
  assert.strictEqual(wsSt.deleted, false, "WS send must NOT prematurely mark draft deleted before server confirmation");

  // 8. T3-012: getActiveDrafts reads localStorage via readLocalDraftsMap without ReferenceError
  const localOnlyLS = new MockStorage();
  const localCid = "33333333-3333-3333-3333-333333333333";
  localOnlyLS.setItem("conversation-input-drafts", JSON.stringify({
    [localCid]: { editorStateJson: rApi.buildLexicalEditorStateFromText("Unsynced local draft"), media: [] },
  }));
  const tabLocal = makeSandbox({ localStorage: localOnlyLS });
  vm.runInNewContext(draftsSrc, tabLocal.sandbox);
  const activeDrafts = tabLocal.sandbox.window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts();
  assert.ok(activeDrafts.some((d) => d.cascadeId === localCid && d.text === "Unsynced local draft"), "getActiveDrafts must include purely local unsynced drafts via readLocalDraftsMap()");

  // 9. T3-013: Upload 413 error surfaces visible #mgy-draft-upload-err banner instead of silently failing
  const errTab = makeSandbox({
    fetchHandler: async (url) => {
      if (url === "/api/v1/attachments") {
        return {
          ok: false,
          status: 413,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({ error: "payload_too_large", message: "File exceeds 25 MB limit" }),
        };
      }
      return { ok: true, status: 200, headers: new Headers({ "content-type": "application/json" }), json: async () => ({}) };
    },
  });
  vm.runInNewContext(draftsSrc, errTab.sandbox);
  const pasteListeners = [];
  // Dispatch paste with a mock File via document paste handler
  const fakeFile = {
    name: "huge.png",
    type: "image/png",
    size: 1024,
    arrayBuffer: async () => new Uint8Array([1, 2, 3, 4]).buffer,
  };
  errTab.triggerDocEvent("paste", {
    target: errTab.mockEditorEl,
    clipboardData: { files: [fakeFile] },
  });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  const errBanner = errTab.elementsById.get("mgy-draft-upload-err");
  assert.ok(errBanner && errBanner.style.display === "flex" && errBanner.innerHTML.includes("File exceeds 25 MB limit"), "413 upload error must surface visible error banner");

  // 10. P0 Regression: F5 reload boot hydration race MUST NEVER overwrite server draft with stale localStorage or empty mount!
  const raceLS = new MockStorage();
  const raceSS = new MockStorage();
  const raceCid = "44444444-4444-4444-4444-444444444444";
  const raceSk = "conv:" + raceCid;
  const fullText = "A very long prompt with 557 bytes of user ideas that must never be lost on refresh";
  raceSS.setItem("mgy_draft_device_id", "desk-f5-race-device");
  raceLS.setItem("mgy_draft_revs", JSON.stringify({ [raceSk]: { rev: 56, textHash: rApi.sha256TextPrefix(fullText), attSig: "att1" } }));
  const raceTab = makeSandbox({
    localStorage: raceLS,
    sessionStorage: raceSS,
    fetchHandler: () => new Promise(() => {}), // keep initial GET pending while Lexical mounts!
  });
  raceTab.sandbox.location.pathname = "/c/" + raceCid;
  vm.runInNewContext(draftsSrc, raceTab.sandbox);
  const raceApi = raceTab.sandbox.window.__MGY_DESKTOP_DRAFTS__;
  // Simulate React/Lexical mounting stale 299B text AND empty "" BEFORE initial pull returns:
  raceTab.mockLexical._emitUserEdit("Old stale 299B text from 10 minutes ago");
  raceTab.mockLexical._emitUserEdit("");
  const raceSt = raceApi.getScopeState(raceSk);
  assert.strictEqual(raceSt.dirty, false, "Pre-boot Lexical mount emissions must NEVER mark scope dirty");
  assert.strictEqual(raceTab.fetchCalls.filter((c) => c.init && c.init.method === "PUT").length, 0, "Pre-boot Lexical mount must NEVER schedule/send PUT");
  // Now initial boot pull completes with authoritative rev=56 (fullText + 2 images) from SAME deviceId:
  const raceAtt1 = { attachmentId: "1111222233334444", kind: "image", filename: "a.png", mimeType: "image/png", sizeBytes: 100, sha256: "b".repeat(64) };
  const raceAtt2 = { attachmentId: "5555666677778888", kind: "image", filename: "b.png", mimeType: "image/png", sizeBytes: 200, sha256: "c".repeat(64) };
  raceApi.applyRemoteDraft({
    scopeKey: raceSk,
    rev: 56,
    text: fullText,
    textHash: raceApi.sha256TextPrefix(fullText),
    attachments: [raceAtt1, raceAtt2],
    updatedByDeviceId: "desk-f5-race-device",
    deleted: false,
  }, { isInitialBoot: true });
  assert.strictEqual(raceSt.text, fullText, "Initial boot pull must hydrate full 557B text even with same deviceId");
  assert.strictEqual(raceSt.attachments.length, 2, "Initial boot pull must hydrate both images");
  assert.strictEqual(raceTab.getEditorText(), fullText, "Live editor must show full 557B text after F5");

  // Also verify: after boot, an empty Lexical update on an unhydrated empty scope (st.text === "")
  // must NEVER emit clear:true even if persistedRevs has a non-empty lastSyncedTextHash!
  const emptyCid = "55555555-5555-5555-5555-555555555555";
  const emptySk = "conv:" + emptyCid;
  raceTab.sandbox.location.pathname = "/c/" + emptyCid;
  const emptySt = raceApi.getScopeState(emptySk);
  emptySt.rev = 10;
  emptySt.text = "";
  emptySt.lastSyncedTextHash = raceApi.sha256TextPrefix("Non-empty on server");
  raceTab.mockLexical._emitUserEdit("");
  assert.strictEqual(emptySt.dirty, false, "Empty Lexical emission on unhydrated empty RAM scope must NEVER mark dirty/clear");

  process.stdout.write("OK");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node behavioral test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", string(out))
	}
}

func TestDesktopDraftsMobileFilePickerFocusRecoveryInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");

class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}

const docListeners = new Map();
const winListeners = new Map();
const timers = [];

let canceledAnims = 0;
let sheetStuck = true;
let openDialogExists = false;
const rootAttrs = new Map([["data-base-ui-inert", ""], ["aria-hidden", "true"]]);
const mockRoot = {
  hasAttribute: (k) => rootAttrs.has(k),
  getAttribute: (k) => rootAttrs.has(k) ? rootAttrs.get(k) : null,
  removeAttribute: (k) => rootAttrs.delete(k),
};
const stuckSheet = {
  getAnimations: () => sheetStuck ? [{ cancel() { canceledAnims++; } }] : [],
  closest: () => null,
};

let blurCount = 0;
let focusCount = 0;
const mockComposer = {
  nodeType: 1,
  contains(node) { return node === mockComposer || node === mockEditor; },
  querySelector(sel) { return (sel.includes("contenteditable") || sel.includes("data-lexical-editor")) ? mockEditor : null; },
  closest() { return null; },
};
const mockEditor = {
  nodeType: 1,
  tagName: "DIV",
  isContentEditable: true,
  isConnected: true,
  textContent: "",
  innerText: "",
  contains(node) { return node === mockEditor; },
  closest(sel) {
    if (sel.includes("surface-composer")) return mockComposer;
    return null;
  },
  blur() {
    blurCount++;
    if (sandbox.document.activeElement === mockEditor) sandbox.document.activeElement = mockBody;
  },
  focus() {
    focusCount++;
    sandbox.document.activeElement = mockEditor;
  },
};
const mockBody = { tagName: "BODY", appendChild() {}, removeChild() {}, contains() { return false; }, closest() { return null; } };

const sandbox = {
  console,
  Date,
  setTimeout: (fn, ms) => { timers.push({ fn, ms, cleared: false }); return timers.length; },
  clearTimeout: (id) => { if (timers[id - 1]) timers[id - 1].cleared = true; },
  setInterval: () => 0,
  clearInterval: () => {},
  URLSearchParams, TextEncoder, TextDecoder, Headers,
  Uint8Array, Uint32Array, DataView, ArrayBuffer,
  Storage: MockStorage,
  StorageEvent: class {},
  WebSocket: class { close() {} },
  navigator: { maxTouchPoints: 5, userAgent: "iPhone" },
  matchMedia: (q) => ({ matches: q.includes("pointer: coarse") }),
  location: { pathname: "/c/test-mobile-upload", search: "", protocol: "http:", host: "127.0.0.1:58900" },
  history: { pushState: () => {}, replaceState: () => {} },
  document: {
    readyState: "complete",
    hidden: false,
    visibilityState: "visible",
    head: { appendChild: () => {} },
    body: mockBody,
    documentElement: null,
    activeElement: mockBody,
    getElementById: (id) => (id === "root" ? mockRoot : null),
    querySelector: (sel) => {
      if (sel.includes("data-lexical-editor") || sel.includes("contenteditable")) return mockEditor;
      if (sel.includes("chat-composer") || sel.includes("agent-input-box") || sel.includes("surface-composer")) return mockComposer;
      if (sel.includes("not([data-closed])")) return openDialogExists ? {} : null;
      if (sel.includes("data-ending-style")) return sheetStuck ? stuckSheet : null;
      return null;
    },
    querySelectorAll: (sel) => {
      if (sel.includes("data-ending-style")) return sheetStuck ? [stuckSheet] : [];
      return [];
    },
    addEventListener: (ev, fn) => {
      if (!docListeners.has(ev)) docListeners.set(ev, []);
      docListeners.get(ev).push(fn);
    },
    createElement: () => ({
      setAttribute: () => {}, addEventListener: () => {}, style: {}, dataset: {},
      classList: { add(){}, remove(){}, toggle(){} },
    }),
  },
  MutationObserver: class { observe() {} },
  requestAnimationFrame: (fn) => fn(),
  localStorage: new MockStorage(),
  sessionStorage: new MockStorage(),
  crypto: { randomUUID: () => "11111111-2222-3333-4444-555555555555" },
  fetch: async () => ({ ok: true, status: 200, json: async () => ({ drafts: [] }) }),
  addEventListener: (ev, fn) => {
    if (!winListeners.has(ev)) winListeners.set(ev, []);
    winListeners.get(ev).push(fn);
  },
};
sandbox.window = sandbox;
vm.runInNewContext(src, sandbox);

const api = sandbox.window.__MGY_DESKTOP_DRAFTS__;
assert.strictEqual(typeof api.unstickClosedMobileSheets, "function");

// 1. Open dialog guard: if a real open dialog exists, inert on #root must NOT be stripped.
openDialogExists = true;
api.unstickClosedMobileSheets(true);
assert.strictEqual(canceledAnims, 1, "must cancel animation on stuck closed sheet");
assert.strictEqual(rootAttrs.has("data-base-ui-inert"), true, "must preserve #root inert while an open dialog exists");

// 2. No open dialog + stuck closed sheet => cancels animation AND clears #root inert/aria-hidden fallback.
openDialogExists = false;
api.unstickClosedMobileSheets(true);
assert.strictEqual(canceledAnims, 2);
assert.strictEqual(rootAttrs.has("data-base-ui-inert"), false, "must clear stuck data-base-ui-inert when no open dialog exists");
assert.strictEqual(rootAttrs.has("aria-hidden"), false, "must clear stuck aria-hidden when no open dialog exists");

// 3. Simulate mobile file-picker click + return with Base UI non-gesture zombie focus on editor.
api.onMobileFilePickerClicked();
sandbox.document.activeElement = mockEditor; // Base UI finalFocus programmatically focused editor
api.onMobileFilePickerReturned("change");
for (const t of timers.slice()) {
  if (!t.cleared) t.fn();
}
assert.ok(blurCount >= 1, "post-return timer must blur non-gesture zombie focus on editor");
assert.strictEqual(sandbox.document.activeElement, mockBody, "editor must be blurred so next tap fires fresh native focus");

// 4. Simulate user tapping editor while still zombie-focused (before timers fired):
//    pointerdown records zombie state -> trusted click runs blur + focus cycle!
blurCount = 0;
focusCount = 0;
api.onMobileFilePickerClicked();
api.onMobileFilePickerReturned("change");
sandbox.document.activeElement = mockEditor; // zombie focused before tap
for (const fn of (docListeners.get("pointerdown") || [])) {
  fn({ target: mockEditor, isTrusted: true, preventDefault(){}, stopPropagation(){}, stopImmediatePropagation(){} });
}
for (const fn of (docListeners.get("click") || [])) {
  fn({ target: mockEditor, isTrusted: true, preventDefault(){}, stopPropagation(){}, stopImmediatePropagation(){} });
}
assert.strictEqual(blurCount, 1, "trusted click on zombie-focused editor must blur first");
assert.strictEqual(focusCount, 1, "trusted click on zombie-focused editor must immediately refocus inside gesture");
assert.strictEqual(sandbox.document.activeElement, mockEditor);

// 5. Simulate healthy tap (editor was NOT focused before pointerdown, native tap focuses it before click):
//    must NOT needlessly blur+refocus and cause caret flicker!
blurCount = 0;
focusCount = 0;
api.onMobileFilePickerClicked();
api.onMobileFilePickerReturned("change");
sandbox.document.activeElement = mockBody; // clean unfocused state before tap
for (const fn of (docListeners.get("pointerdown") || [])) {
  fn({ target: mockEditor, isTrusted: true, preventDefault(){}, stopPropagation(){}, stopImmediatePropagation(){} });
}
sandbox.document.activeElement = mockEditor; // browser focused editor natively during tap
for (const fn of (docListeners.get("click") || [])) {
  fn({ target: mockEditor, isTrusted: true, preventDefault(){}, stopPropagation(){}, stopImmediatePropagation(){} });
}
assert.strictEqual(blurCount, 0, "healthy fresh tap must NOT trigger redundant blur");
assert.strictEqual(focusCount, 0, "healthy fresh tap must NOT trigger redundant focus");

process.stdout.write("OK");
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mobile file-picker focus recovery test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", string(out))
	}
}

func TestDesktopDraftsSync_OnDomMutatedDoesNotSpamDraftsChanged(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	js := `
const assert = require("assert");
const vm = require("vm");
const fs = require("fs");

const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");
const storageMap = new Map();
const observers = [];
let draftsChangedCount = 0;

const fakeBody = {
  nodeType: 1,
  isConnected: true,
  style: {},
  appendChild() {},
  querySelector: () => null,
  querySelectorAll: () => [],
  closest: () => null,
  getAttribute: () => null,
  contains: () => false
};

const sandbox = {
  console,
  setTimeout,
  clearTimeout,
  setInterval: () => 1,
  clearInterval: () => {},
  requestAnimationFrame: (fn) => fn(),
  CustomEvent: function(type, init) { return { type, detail: init && init.detail }; },
  Event: function(type) { return { type }; },
  MutationObserver: class {
    constructor(cb) { this.cb = cb; observers.push(this); }
    observe() {}
    disconnect() {}
  },
  localStorage: {
    getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
    setItem: (k, v) => storageMap.set(k, String(v)),
    removeItem: (k) => storageMap.delete(k)
  },
  navigator: { userAgent: "Mozilla/5.0" },
  location: { pathname: "/c/test-stream-1", href: "http://127.0.0.1/c/test-stream-1", origin: "http://127.0.0.1", protocol: "http:", host: "127.0.0.1" },
  fetch: async () => ({ ok: true, status: 200, json: async () => ({ drafts: [] }) }),
  document: {
    readyState: "complete",
    visibilityState: "visible",
    cookie: "",
    documentElement: fakeBody,
    head: fakeBody,
    body: fakeBody,
    getElementById: () => null,
    createElement: () => ({ id: "", style: {}, dataset: {}, classList: { add(){}, remove(){}, toggle(){} }, setAttribute(){}, appendChild(){}, addEventListener(){}, getBoundingClientRect: () => ({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 }) }),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {}
  },
  addEventListener: () => {},
  removeEventListener: () => {},
  dispatchEvent: (ev) => {
    if (ev && ev.type === "mgy-drafts-changed") draftsChangedCount++;
  },
  innerWidth: 1280,
  innerHeight: 800
};
sandbox.window = sandbox;
sandbox.globalThis = sandbox;

vm.runInNewContext(src, sandbox);

(async () => {
  await new Promise((r) => setTimeout(r, 90));
  const baselineCount = draftsChangedCount;
  assert.ok(observers.length >= 1, "drafts MutationObserver must be registered");

  // Simulate 5 streaming DOM mutations when NO draft content changed
  const streamingNode = { nodeType: 1, getAttribute: () => null, closest: () => null };
  for (let i = 0; i < 5; i++) {
    observers[0].cb([{ type: "childList", target: streamingNode, addedNodes: [streamingNode], removedNodes: [] }]);
    await new Promise((r) => setTimeout(r, 20));
  }
  await new Promise((r) => setTimeout(r, 90));
  assert.strictEqual(draftsChangedCount, baselineCount, "streaming DOM mutations must not spam mgy-drafts-changed when draft state is unchanged");

  // Real user edit MUST still dispatch mgy-drafts-changed
  sandbox.__MGY_DESKTOP_DRAFTS__.onLiveComposerEdited({ text: "teh draft", userInitiated: true });
  await new Promise((r) => setTimeout(r, 90));
  assert.strictEqual(draftsChangedCount, baselineCount + 1, "real draft edit must dispatch mgy-drafts-changed");

  // Equal-length typo fix without updatedAtMs bump MUST still change signature and dispatch mgy-drafts-changed
  sandbox.__MGY_DESKTOP_DRAFTS__.onLiveComposerEdited({ text: "the draft", userInitiated: true });
  await new Promise((r) => setTimeout(r, 90));
  assert.strictEqual(draftsChangedCount, baselineCount + 2, "equal-length content edit must not be suppressed by signature");

  // Same-length localStorage.inputDrafts edit past byte 64 MUST also change signature
  const prefix = "{\"conv:test-stream-1\":{\"editorStateJson\":\"{\\\"root\\\":{\\\"children\\\":[{\\\"text\\\":\\\"";
  storageMap.set("inputDrafts", prefix + "alpha_payload_1\\\"}]}}\"}}");
  sandbox.__MGY_DESKTOP_DRAFTS__.onLiveComposerEdited({ text: "the draft", userInitiated: true });
  // Trigger renderAllUI via applyRemoteDraft on same scope to evaluate signature
  sandbox.__MGY_DESKTOP_DRAFTS__.applyRemoteDraft({
    scopeKey: "conv:other-1",
    rev: 1,
    text: "att test",
    attachments: [{ id: "att-1", filename: "a.png", mimeType: "image/png", sizeBytes: 100 }]
  });
  await new Promise((r) => setTimeout(r, 90));
  const afterAtt1 = draftsChangedCount;
  assert.ok(afterAtt1 >= baselineCount + 3, "remote draft with attachment must dispatch");

  // Equal-count attachment swap MUST change signature via attachmentsSignature
  sandbox.__MGY_DESKTOP_DRAFTS__.applyRemoteDraft({
    scopeKey: "conv:other-1",
    rev: 2,
    text: "att test",
    attachments: [{ id: "att-2", filename: "b.png", mimeType: "image/png", sizeBytes: 100 }]
  });
  await new Promise((r) => setTimeout(r, 90));
  assert.strictEqual(draftsChangedCount, afterAtt1 + 1, "equal-count attachment swap must dispatch mgy-drafts-changed");

  // Mutating localStorage inputDrafts past byte 64 with identical length must also change signature
  storageMap.set("inputDrafts", prefix + "alpha_payload_2\\\"}]}}\"}}");
  sandbox.__MGY_DESKTOP_DRAFTS__.applyRemoteDraft({
    scopeKey: "conv:other-1",
    rev: 2,
    text: "att test",
    attachments: [{ id: "att-2", filename: "b.png", mimeType: "image/png", sizeBytes: 100 }]
  });
  await new Promise((r) => setTimeout(r, 90));
  assert.strictEqual(draftsChangedCount, afterAtt1 + 2, "inputDrafts mutation past byte 64 must dispatch mgy-drafts-changed");

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("drafts streaming cascade test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestDesktopDraftsSync_WsSendLinkedNewProjectClearedOnConvSentTombstone(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");

const storageMap = new Map();
const deleteCalls = [];

class FakeWS {
  constructor(url) { this.url = url; }
  send() {}
}

const fakeBody = {
  nodeType: 1,
  appendChild: () => {},
  querySelector: () => null,
  querySelectorAll: () => [],
  classList: { contains: () => false, add() {}, remove() {} },
  getAttribute: () => null,
  dataset: {},
  style: {}
};

const sandbox = {
  console,
  URL,
  URLSearchParams,
  TextEncoder,
  TextDecoder,
  Uint8Array,
  ArrayBuffer,
  Promise,
  Map,
  Set,
  Date,
  Math,
  JSON,
  WebSocket: FakeWS,
  setTimeout,
  clearTimeout,
  setInterval: () => 1,
  clearInterval: () => {},
  requestAnimationFrame: (fn) => fn(),
  CustomEvent: function(type, init) { return { type, detail: init && init.detail }; },
  Event: function(type) { return { type }; },
  MutationObserver: class { observe() {} disconnect() {} },
  localStorage: {
    getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
    setItem: (k, v) => storageMap.set(k, String(v)),
    removeItem: (k) => storageMap.delete(k)
  },
  navigator: { userAgent: "Mozilla/5.0" },
  location: { pathname: "/", href: "http://127.0.0.1/?project=proj-ws-1", origin: "http://127.0.0.1", protocol: "http:", host: "127.0.0.1", search: "?project=proj-ws-1" },
  fetch: async (url, init) => {
    const method = (init && init.method) || "GET";
    if (method === "DELETE" && String(url).includes("/gateway/drafts")) {
      deleteCalls.push(String(url));
    }
    return { ok: true, status: 200, json: async () => ({ drafts: [] }) };
  },
  document: {
    readyState: "complete",
    visibilityState: "visible",
    cookie: "",
    documentElement: fakeBody,
    head: fakeBody,
    body: fakeBody,
    getElementById: () => null,
    createElement: () => ({ id: "", style: {}, dataset: {}, classList: { add(){}, remove(){}, toggle(){} }, setAttribute(){}, appendChild(){}, addEventListener(){}, getBoundingClientRect: () => ({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 }) }),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {}
  },
  addEventListener: () => {},
  removeEventListener: () => {},
  dispatchEvent: () => {},
  innerWidth: 1280,
  innerHeight: 800
};
sandbox.window = sandbox;
sandbox.globalThis = sandbox;

vm.runInNewContext(src, sandbox);

(async () => {
  await new Promise((r) => setTimeout(r, 60));
  const api = sandbox.__MGY_DESKTOP_DRAFTS__;

  // 1. Seed active new:project:proj-ws-1 draft matching ?project=proj-ws-1
  api.applyRemoteDraft({
    scopeKey: "new:project:proj-ws-1",
    rev: 5,
    text: "image-only or huge-payload home prompt",
    updatedAtMs: Date.now()
  });

  // 2. Simulate /connect-websocket SendUserCascadeMessage for newly created cascadeId
  const ws = new sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
  ws.send(JSON.stringify({
    streamId: "11111111-2222-4333-8444-555555555555",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    payload: { cascadeId: "63af1892-3ba6-44be-a8a9-6cdb85eb52bf", items: [] }
  }));

  // 3. Server confirms the send with conv:<cid> sent tombstone ONLY (e.g. >64KB media before text)
  api.applyRemoteDraft({
    scopeKey: "conv:63af1892-3ba6-44be-a8a9-6cdb85eb52bf",
    rev: 1,
    deleted: true,
    deletedReason: "sent"
  });

  // Wait past the short grace window for fallback DELETE on linked source scope
  await new Promise((r) => setTimeout(r, 220));
  assert.ok(
    deleteCalls.some((u) => u.includes("scopeKey=new%3Aproject%3Aproj-ws-1") && u.includes("reason=sent")),
    "expected linked new:project:proj-ws-1 draft to be deleted with reason=sent after conv sent tombstone; got: " + JSON.stringify(deleteCalls)
  );

  // 4. Second scenario: if server ALSO immediately tombstones new:project:proj-ws-1 within grace window, NO redundant DELETE is sent.
  deleteCalls.length = 0;
  api.applyRemoteDraft({
    scopeKey: "new:project:proj-ws-1",
    rev: 7,
    text: "already matched on server",
    updatedAtMs: Date.now()
  });
  ws.send(JSON.stringify({
    streamId: "22222222-3333-4444-8555-666666666666",
    type: "start",
    procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
    payload: { cascadeId: "74bf2903-4cb7-45cf-b9ba-7dec96fc63c0", items: [{ text: "already matched on server" }] }
  }));
  api.applyRemoteDraft({
    scopeKey: "conv:74bf2903-4cb7-45cf-b9ba-7dec96fc63c0",
    rev: 1,
    deleted: true,
    deletedReason: "sent"
  });
  api.applyRemoteDraft({
    scopeKey: "new:project:proj-ws-1",
    rev: 8,
    deleted: true,
    deletedReason: "sent"
  });
  await new Promise((r) => setTimeout(r, 220));
  assert.strictEqual(deleteCalls.length, 0, "must not send redundant DELETE when server already tombstoned source scope: " + JSON.stringify(deleteCalls));

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ws send linked source scope test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestDesktopDraftsSync_QueuedMessageEditPreservesTextAcrossSentRaces(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");

function createScenarioSandbox(opts = {}) {
  const storageMap = new Map();
  const docListeners = new Map();
  const winListeners = new Map();
  const putCalls = [];
  let editorText = "";
  let updateListeners = [];

  const mockLexical = {
    getEditorState() {
      const text = editorText;
      return {
        toJSON() {
          return {
            root: {
              type: "root",
              version: 1,
              children: [{
                type: "paragraph",
                version: 1,
                children: text ? [{ type: "text", text, version: 1 }] : []
              }]
            }
          };
        }
      };
    },
    parseEditorState(obj) {
      return { __parsedObj: obj };
    },
    setEditorState(parsed, setOpts) {
      const obj = parsed && parsed.__parsedObj ? parsed.__parsedObj : parsed;
      const children = obj && obj.root && Array.isArray(obj.root.children) ? obj.root.children : [];
      editorText = children.map((p) => (p.children || []).map((c) => c.text || "").join("")).join("\n");
      const tags = new Set();
      if (setOpts && setOpts.tag) tags.add(setOpts.tag);
      const dirtyElements = new Map([["root", false]]);
      const dirtyLeaves = new Set();
      const es = mockLexical.getEditorState();
      for (const fn of updateListeners) {
        fn({ editorState: es, tags, dirtyElements, dirtyLeaves });
      }
    },
    registerUpdateListener(fn) {
      updateListeners.push(fn);
      return () => { updateListeners = updateListeners.filter((x) => x !== fn); };
    }
  };

  const mockEditorEl = {
    nodeType: 1,
    tagName: "DIV",
    isContentEditable: true,
    __lexicalEditor: mockLexical,
    contains(n) { return n === mockEditorEl; },
    focus() { doc.activeElement = mockEditorEl; },
    blur() { if (doc.activeElement === mockEditorEl) doc.activeElement = fakeBody; },
    getAttribute: () => null,
    querySelector: () => null,
    querySelectorAll: () => [],
    closest: () => null,
    get innerText() { return editorText; },
    get textContent() { return editorText; }
  };

  const mockComposerEl = {
    nodeType: 1,
    tagName: "DIV",
    isConnected: true,
    contains(n) { return n === mockComposerEl || n === mockEditorEl; },
    querySelector(sel) {
      if (sel.includes("contenteditable") || sel.includes("lexical")) return mockEditorEl;
      return null;
    },
    querySelectorAll: () => [],
    parentElement: null
  };

  const fakeBody = {
    nodeType: 1,
    tagName: "BODY",
    appendChild: () => {},
    insertBefore: () => {},
    querySelector: () => null,
    querySelectorAll: () => [],
    classList: { contains: () => false, add() {}, remove() {} },
    getAttribute: () => null,
    dataset: {},
    style: {},
    contains: () => false
  };
  mockComposerEl.parentElement = fakeBody;

  class FakeWS {
    constructor(url) { this.url = url; this.readyState = 1; }
    send() {}
    close() {}
  }

  class FakeStorageEvent {
    constructor(type, init) { this.type = type; Object.assign(this, init || {}); }
  }

  const doc = {
    readyState: "complete",
    visibilityState: "visible",
    cookie: "",
    activeElement: mockEditorEl,
    documentElement: fakeBody,
    head: fakeBody,
    body: fakeBody,
    getElementById(id) {
      if (id === "antigravity.agentSidePanelInputBox") return mockComposerEl;
      return null;
    },
    createElement: () => ({
      id: "",
      style: {},
      dataset: {},
      classList: { add(){}, remove(){}, toggle(){} },
      setAttribute(){},
      getAttribute: () => null,
      appendChild(){},
      addEventListener(){},
      querySelector: () => null,
      querySelectorAll: () => [],
      getBoundingClientRect: () => ({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 })
    }),
    querySelector(sel) {
      if (sel.includes("lexical")) return mockEditorEl;
      if (sel.includes("agent-input-box") || sel.includes("chat-composer")) return mockComposerEl;
      return null;
    },
    querySelectorAll: () => [],
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener() {}
  };

  const cid = opts.cid || "eae286d7-1ab9-45e3-b847-ef136354f556";

  const sandbox = {
    console,
    URL,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    ArrayBuffer,
    Promise,
    Map,
    Set,
    Date,
    Math,
    JSON,
    WebSocket: FakeWS,
    StorageEvent: FakeStorageEvent,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (fn) => fn(),
    queueMicrotask,
    CustomEvent: function(type, init) { return { type, detail: init && init.detail }; },
    Event: function(type) { return { type }; },
    MutationObserver: class { observe() {} disconnect() {} },
    localStorage: {
      getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
      setItem: (k, v) => storageMap.set(k, String(v)),
      removeItem: (k) => storageMap.delete(k)
    },
    sessionStorage: {
      getItem: () => null,
      setItem: () => {}
    },
    navigator: { userAgent: "Mozilla/5.0" },
    location: {
      pathname: "/c/" + cid,
      href: "http://127.0.0.1/c/" + cid,
      origin: "http://127.0.0.1",
      protocol: "http:",
      host: "127.0.0.1",
      search: ""
    },
    fetch: async (url, init) => {
      const method = String((init && init.method) || "GET").toUpperCase();
      if (method === "PUT" && String(url).includes("/gateway/drafts")) {
        const body = JSON.parse(String(init.body || "{}"));
        putCalls.push(body);
        if (typeof opts.onPut === "function") {
          return opts.onPut(body, putCalls.length);
        }
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            globalRev: 2000 + putCalls.length,
            draft: {
              scopeKey: body.scopeKey,
              rev: (body.baseRev || 0) + 1,
              globalRev: 2000 + putCalls.length,
              text: body.text,
              textHash: "",
              attachments: body.attachments || [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false
            }
          })
        };
      }
      if (typeof opts.onFetch === "function") {
        const res = await opts.onFetch(url, init);
        if (res) return res;
      }
      return { ok: true, status: 200, json: async () => ({ globalRev: 100, drafts: {} }) };
    },
    document: doc,
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener() {},
    dispatchEvent: () => {},
    innerWidth: 1280,
    innerHeight: 800
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.runInNewContext(src, sandbox);

  return {
    sandbox,
    api: sandbox.__MGY_DESKTOP_DRAFTS__,
    putCalls,
    getEditorText: () => editorText,
    simulateQueuedEditClick(restoredText) {
      const editBtn = {
        nodeType: 1,
        tagName: "BUTTON",
        closest(sel) {
          if (sel && sel.includes('data-queued-action="edit"')) return editBtn;
          return null;
        }
      };
      for (const fn of (docListeners.get("click") || [])) {
        fn({ target: editBtn, isTrusted: true, preventDefault() {}, stopPropagation() {}, stopImmediatePropagation() {} });
      }
      const parsed = mockLexical.parseEditorState(sandbox.__MGY_DESKTOP_DRAFTS__.buildLexicalEditorStateFromText(restoredText));
      mockLexical.setEditorState(parsed, { tag: "queued-message-edit" });
    },
    simulateUserType(nextText) {
      const parsed = mockLexical.parseEditorState(sandbox.__MGY_DESKTOP_DRAFTS__.buildLexicalEditorStateFromText(nextText));
      mockLexical.setEditorState(parsed, {});
    },
    simulateWsSend(cascadeId) {
      const ws = new sandbox.WebSocket("ws://127.0.0.1:58900/connect-websocket");
      ws.send(JSON.stringify({
        streamId: "11111111-2222-4333-8444-555555555555",
        type: "start",
        procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
        payload: { cascadeId, items: [{ text: "sent" }] }
      }));
    }
  };
}

(async () => {
  const cid = "eae286d7-1ab9-45e3-b847-ef136354f556";
  const sk = "conv:" + cid;
  const restored = "这里能增加支持点选吗？点选当前屏幕的颜色值？";

  // Scenario A: Replaying an ALREADY-CONSUMED sent tombstone (incomingRev === st.rev)
  // while user has clicked Edit on a queued message MUST NOT wipe the restored text!
  {
    const env = createScenarioSandbox({ cid });
    await new Promise((r) => setTimeout(r, 30));
    env.api.applyRemoteDraft({
      scopeKey: sk,
      rev: 1433,
      globalRev: 15568,
      deleted: true,
      deletedReason: "sent",
      updatedByDeviceId: "gateway",
      updatedAtMs: Date.now() - 5000
    });
    assert.strictEqual(env.api.getScopeState(sk).rev, 1433);
    env.simulateQueuedEditClick(restored);
    assert.strictEqual(env.getEditorText(), restored);

    // Same rev=1433 sent tombstone returned again by a scopeKey pull before debounce PUT fires
    env.api.applyRemoteDraft({
      scopeKey: sk,
      rev: 1433,
      globalRev: 15568,
      deleted: true,
      deletedReason: "sent",
      updatedByDeviceId: "gateway",
      updatedAtMs: Date.now() - 5000
    });
    assert.strictEqual(env.getEditorText(), restored, "Scenario A: replaying same-rev sent tombstone must NOT wipe restored queued-edit text");
    assert.strictEqual(env.api.getScopeState(sk).dirty, true, "Scenario A: restored draft must remain dirty so it syncs");
  }

  // Scenario B: User sends queued message via /connect-websocket (st.rev=1432), immediately clicks Edit
  // before Gateway's sent tombstone (rev=1433) arrives, then rev=1433 arrives asynchronously -> MUST NOT wipe!
  {
    const env = createScenarioSandbox({ cid });
    await new Promise((r) => setTimeout(r, 30));
    const st = env.api.getScopeState(sk);
    st.rev = 1432;
    st.text = restored;
    env.simulateWsSend(cid);
    env.simulateQueuedEditClick(restored);
    assert.strictEqual(env.getEditorText(), restored);

    // Late sent tombstone from the just-sent message arrives 200ms after user clicked Edit
    env.api.applyRemoteDraft({
      scopeKey: sk,
      rev: 1433,
      globalRev: 15568,
      deleted: true,
      deletedReason: "sent",
      updatedByDeviceId: "gateway",
      updatedAtMs: Date.now()
    });
    assert.strictEqual(env.getEditorText(), restored, "Scenario B: late sent tombstone racing queued-message-edit must NOT wipe restored text");
    assert.strictEqual(env.api.getScopeState(sk).rev, 1433, "Scenario B: st.rev must advance to absorbed tombstone rev=1433");
    assert.strictEqual(env.api.getScopeState(sk).dirty, true, "Scenario B: restored text must stay dirty to sync as rev=1434");
  }

  // Scenario C: Stale baseRev=1432 PUT after queued-message-edit gets superseded_by_sent (rev=1433)
  // -> MUST NOT wipe editor; must advance rev to 1433 and retry PUT cleanly!
  {
    const env = createScenarioSandbox({
      cid,
      onPut: async (body, callNo) => {
        if (callNo === 1 && body.baseRev < 1433) {
          return {
            ok: true,
            status: 200,
            json: async () => ({
              status: "superseded_by_sent",
              globalRev: 15568,
              draft: {
                scopeKey: sk,
                rev: 1433,
                globalRev: 15568,
                deleted: true,
                deletedReason: "sent",
                updatedByDeviceId: "gateway",
                updatedAtMs: Date.now()
              }
            })
          };
        }
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            globalRev: 15569,
            draft: {
              scopeKey: sk,
              rev: 1434,
              globalRev: 15569,
              text: body.text,
              textHash: "",
              attachments: [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false
            }
          })
        };
      }
    });
    await new Promise((r) => setTimeout(r, 30));
    env.api.getScopeState(sk).rev = 1432;
    env.simulateWsSend(cid);
    env.simulateQueuedEditClick(restored);
    await env.api.flush();
    await new Promise((r) => setTimeout(r, 30));

    assert.strictEqual(env.getEditorText(), restored, "Scenario C: superseded_by_sent after queued-message-edit must NOT wipe editor");
    assert.strictEqual(env.putCalls.length, 2, "Scenario C: must retry PUT once with updated baseRev=1433; got " + JSON.stringify(env.putCalls));
    assert.strictEqual(env.putCalls[1].baseRev, 1433, "Scenario C: retried PUT must send baseRev=1433");
    assert.strictEqual(env.api.getScopeState(sk).rev, 1434, "Scenario C: scope rev must reach 1434 after retry");
  }

  // Scenario D: Regression guard — normal cross-device sent tombstone (NO queued-message-edit) MUST still clear old draft!
  {
    const env = createScenarioSandbox({ cid });
    await new Promise((r) => setTimeout(r, 30));
    env.api.applyRemoteDraft({
      scopeKey: sk,
      rev: 20,
      globalRev: 200,
      text: "Draft synced before phone sent it",
      updatedByDeviceId: "ios-phone",
      updatedAtMs: Date.now() - 10000,
      deleted: false
    });
    assert.strictEqual(env.getEditorText(), "Draft synced before phone sent it");
    env.api.applyRemoteDraft({
      scopeKey: sk,
      rev: 21,
      globalRev: 201,
      deleted: true,
      deletedReason: "sent",
      updatedByDeviceId: "gateway",
      updatedAtMs: Date.now()
    });
    assert.strictEqual(env.getEditorText(), "", "Scenario D: legitimate cross-device sent tombstone must still clear editor");
  }

  // Scenario E: Regression guard — after queued-message-edit, if user re-sends the edited message,
  // the NEW sent tombstone MUST clear the editor cleanly!
  {
    const env = createScenarioSandbox({ cid });
    await new Promise((r) => setTimeout(r, 30));
    env.api.getScopeState(sk).rev = 1433;
    env.simulateQueuedEditClick(restored);
    assert.strictEqual(env.getEditorText(), restored);
    env.simulateWsSend(cid);
    env.api.applyRemoteDraft({
      scopeKey: sk,
      rev: 1434,
      globalRev: 15570,
      deleted: true,
      deletedReason: "sent",
      updatedByDeviceId: "gateway",
      updatedAtMs: Date.now()
    });
    assert.strictEqual(env.getEditorText(), "", "Scenario E: re-sending after queued edit must clear editor when new sent tombstone arrives");
  }

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("queued message edit preservation test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestDesktopDraftsSync_ExtractPlainTextFromLexicalContextScopeItemMention(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");

class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}

const sandbox = {
  console,
  setTimeout: () => 0, clearTimeout: () => {}, setInterval: () => 0, clearInterval: () => {},
  URLSearchParams, TextEncoder, TextDecoder, Headers,
  Uint8Array, Uint32Array, DataView, ArrayBuffer,
  Storage: MockStorage,
  StorageEvent: class {},
  WebSocket: class { close() {} },
  location: { pathname: "/", search: "", protocol: "http:", host: "127.0.0.1:58900" },
  history: { pushState: () => {}, replaceState: () => {} },
  document: {
    readyState: "complete", hidden: false, visibilityState: "visible",
    head: { appendChild: () => {} }, body: null, documentElement: null, activeElement: null,
    getElementById: () => null, querySelector: () => null, querySelectorAll: () => [], addEventListener: () => {},
    createElement: () => ({ setAttribute: () => {}, addEventListener: () => {}, style: {}, dataset: {}, classList: { add(){}, remove(){}, toggle(){} } }),
  },
  MutationObserver: class { observe() {} },
  requestAnimationFrame: (fn) => fn(),
  localStorage: new MockStorage(),
  sessionStorage: new MockStorage(),
  crypto: { randomUUID: () => "11111111-2222-3333-4444-555555555555" },
  fetch: async () => ({ ok: true, status: 200, json: async () => ({}) }),
  addEventListener: () => {},
};
sandbox.window = sandbox;
vm.runInNewContext(src, sandbox);

const { extractPlainTextFromLexical } = sandbox.window.__MGY_DESKTOP_DRAFTS__;

// 1. Exact Antigravity 2.41+ reproduction: contextScopeItemMention + serialized slashCommand
const slashLexical = {
  root: {
    type: "root",
    version: 1,
    children: [{
      type: "paragraph",
      version: 1,
      children: [
        {
          trigger: "@",
          value: "contextScopeItemMention",
          data: {
            mentionText: "gemini-app",
            data: "{\"slashCommand\":{\"info\":{\"name\":\"gemini-app\",\"type\":\"SLASH_COMMAND_TYPE_SKILL\"}}}"
          },
          type: "contextScopeItemMention",
          version: 1
        },
        {
          type: "text",
          text: " 这里单独做一个 预览 的图标，点击可以预览这张图片（调用统一的预览模块）",
          version: 1
        }
      ]
    }]
  }
};
const gotSlash = extractPlainTextFromLexical(slashLexical);
assert.strictEqual(
  gotSlash,
  "/gemini-app 这里单独做一个 预览 的图标，点击可以预览这张图片（调用统一的预览模块）",
  "slashCommand contextScopeItemMention must extract as '/gemini-app ...', got: " + gotSlash
);
assert.ok(!gotSlash.includes("contextScopeItemMention"), "must never emit literal @contextScopeItemMention");

// 2. Slash command whose mentionText already starts with '/' must not double-prefix '//'
const preSlashed = {
  root: {
    type: "root",
    version: 1,
    children: [{
      type: "paragraph",
      version: 1,
      children: [
        {
          trigger: "/",
          value: "contextScopeItemMention",
          data: {
            mentionText: "/code-review",
            slashCommand: { info: { name: "code-review" } }
          },
          type: "contextScopeItemMention",
          version: 1
        },
        { type: "text", text: " 检查这个 PR", version: 1 }
      ]
    }]
  }
};
assert.strictEqual(extractPlainTextFromLexical(preSlashed), "/code-review 检查这个 PR");

// 3. Regular contextScopeItemMention (file/symbol mention, NO slashCommand) -> '@<mentionText>'
const fileContextMention = {
  root: {
    type: "root",
    version: 1,
    children: [{
      type: "paragraph",
      version: 1,
      children: [
        {
          trigger: "@",
          value: "contextScopeItemMention",
          data: {
            mentionText: "internal/proxy/drafts.go",
            data: "{\"file\":{\"relativePath\":\"internal/proxy/drafts.go\"}}"
          },
          type: "contextScopeItemMention",
          version: 1
        },
        { type: "text", text: " 请检查这里的匹配逻辑", version: 1 }
      ]
    }]
  }
};
assert.strictEqual(
  extractPlainTextFromLexical(fileContextMention),
  "@internal/proxy/drafts.go 请检查这里的匹配逻辑"
);

// 4. Malformed data.data JSON string must not throw and must still extract '@<mentionText>'
const malformedInnerJson = {
  root: {
    type: "root",
    version: 1,
    children: [{
      type: "paragraph",
      version: 1,
      children: [
        {
          trigger: "@",
          value: "contextScopeItemMention",
          data: {
            mentionText: "broken-meta.ts",
            data: "{invalid json slashCommand"
          },
          type: "contextScopeItemMention",
          version: 1
        },
        { type: "text", text: " ok", version: 1 }
      ]
    }]
  }
};
assert.strictEqual(extractPlainTextFromLexical(malformedInnerJson), "@broken-meta.ts ok");

// 5. Legacy trigger + value mention node remains backward-compatible
const legacyMention = {
  root: {
    type: "root",
    version: 1,
    children: [{
      type: "paragraph",
      version: 1,
      children: [
        { trigger: "@", value: "README.md", type: "mention", version: 1 },
        { type: "text", text: " update docs", version: 1 }
      ]
    }]
  }
};
assert.strictEqual(extractPlainTextFromLexical(legacyMention), "@README.md update docs");

process.stdout.write("OK");
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Lexical contextScopeItemMention extraction test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestDesktopDraftsSync_RoutePreemptionNewProjectSendAndOldConvAntiFalsePositive(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");

function splitPathAndQuery(relPath) {
  const s = String(relPath || "/");
  const qIdx = s.indexOf("?");
  if (qIdx < 0) return { pathname: s || "/", search: "" };
  return { pathname: s.slice(0, qIdx) || "/", search: s.slice(qIdx) };
}

function makeRouteEnv(initialRelPath, customFetch) {
  const storageMap = new Map();
  const deleteCalls = [];
  const putCalls = [];
  const sendRpcCalls = [];

  class MockStorage {
    getItem(k) { return storageMap.has(k) ? storageMap.get(k) : null; }
    setItem(k, v) { storageMap.set(k, String(v)); }
    removeItem(k) { storageMap.delete(k); }
  }
  const ls = new MockStorage();
  const ss = new MockStorage();

  class FakeWS {
    constructor(url) { this.url = url; this.readyState = 1; }
    send() {}
    close() {}
  }

  const initParts = splitPathAndQuery(initialRelPath);
  const loc = {
    pathname: initParts.pathname,
    search: initParts.search,
    protocol: "http:",
    host: "127.0.0.1:58900",
  };
  const applyRelPathToLocation = (nextRel) => {
    const parts = splitPathAndQuery(nextRel);
    loc.pathname = parts.pathname;
    loc.search = parts.search;
  };

  const fakeBody = {
    nodeType: 1,
    appendChild: () => {},
    insertBefore: () => {},
    querySelector: () => null,
    querySelectorAll: () => [],
    classList: { contains: () => false, add() {}, remove() {} },
    getAttribute: () => null,
    contains: () => false,
    dataset: {},
    style: {},
  };

  const sandbox = {
    console,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    Headers,
    Uint8Array,
    Uint32Array,
    DataView,
    ArrayBuffer,
    Promise,
    Map,
    Set,
    Date,
    Math,
    JSON,
    Storage: MockStorage,
    StorageEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init || {}); } },
    CustomEvent: function(type, init) { return { type, detail: init && init.detail }; },
    Event: function(type) { return { type }; },
    MutationObserver: class { observe() {} disconnect() {} },
    WebSocket: FakeWS,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (fn) => fn(),
    queueMicrotask,
    localStorage: ls,
    sessionStorage: ss,
    navigator: { userAgent: "Mozilla/5.0" },
    location: loc,
    history: {
      pushState(_state, _title, relUrl) { if (relUrl !== undefined) applyRelPathToLocation(relUrl); },
      replaceState(_state, _title, relUrl) { if (relUrl !== undefined) applyRelPathToLocation(relUrl); },
    },
    fetch: async (input, init) => {
      const url = typeof input === "string" ? input : String((input && input.url) || "");
      const method = String((init && init.method) || "GET").toUpperCase();
      if (method === "DELETE" && url.includes("/gateway/drafts")) {
        deleteCalls.push(url);
      } else if (method === "PUT" && url.includes("/gateway/drafts")) {
        const parsed = JSON.parse(String((init && init.body) || "{}"));
        putCalls.push(parsed);
        if (customFetch) {
          const customRes = await customFetch(url, method, parsed, init);
          if (customRes) return customRes;
        }
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({
            status: "ok",
            globalRev: 100 + putCalls.length,
            draft: {
              scopeKey: parsed.scopeKey,
              rev: (parsed.baseRev || 0) + 1,
              globalRev: 100 + putCalls.length,
              text: parsed.text || "",
              attachments: parsed.attachments || [],
              deleted: Boolean(parsed.clear),
              deletedReason: parsed.reason || "",
              updatedByDeviceId: parsed.deviceId,
              updatedAtMs: Date.now(),
            },
          }),
        };
      } else if (method === "POST" && url.includes("/SendUserCascadeMessage")) {
        const rawBody = init && init.body !== undefined ? String(init.body) : "";
        sendRpcCalls.push({ url, rawBody, parsed: rawBody.startsWith("{") ? JSON.parse(rawBody) : null });
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({}),
        };
      }
      return {
        ok: true,
        status: 200,
        headers: new Headers({ "content-type": "application/json" }),
        json: async () => ({ globalRev: 10, drafts: {} }),
      };
    },
    document: {
      readyState: "complete",
      visibilityState: "visible",
      cookie: "",
      documentElement: fakeBody,
      head: fakeBody,
      body: fakeBody,
      activeElement: fakeBody,
      getElementById: () => null,
      createElement: () => ({
        id: "",
        style: {},
        dataset: {},
        classList: { add(){}, remove(){}, toggle(){} },
        setAttribute(){},
        getAttribute: () => null,
        appendChild(){},
        insertBefore(){},
        addEventListener(){},
        querySelector: () => null,
        querySelectorAll: () => [],
        getBoundingClientRect: () => ({ left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 }),
      }),
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      removeEventListener: () => {},
    },
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => {},
    innerWidth: 1280,
    innerHeight: 800,
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.runInNewContext(src, sandbox);
  return { sandbox, api: sandbox.__MGY_DESKTOP_DRAFTS__, storageMap, deleteCalls, putCalls, sendRpcCalls };
}

(async () => {
  // ---- Scenario 1: Route pre-emption before /connect-websocket SendUserCascadeMessage ----
  {
    let resolveDelayedPut = null;
    const delayedPutGate = new Promise((r) => { resolveDelayedPut = r; });
    const projId = "08a09701-0830-4d4b-b006-8e213f0c9d77";
    const projScope = "new:project:" + projId;
    const newCid = "6ae06dda-84ec-44da-8856-826ea5c02a8f";

    const env = makeRouteEnv("/?project=" + projId, async (_url, _method, parsed) => {
      if (parsed.scopeKey === projScope) {
        await delayedPutGate;
      }
      return null;
    });
    await new Promise((r) => setTimeout(r, 40));

    const promptText = "/gemini-app 这里单独做一个 预览 的图标，点击可以预览这张图片（调用统一的预览模块）";
    env.api.onLiveComposerEdited({ text: promptText, userInitiated: true });
    env.storageMap.set("conversation-input-drafts", JSON.stringify({
      "__home__": { editorStateJson: env.api.buildLexicalEditorStateFromText(promptText), media: [] }
    }));

    // Upstream StartCascade finishes and pre-emptively pushes route /c/<newCid> BEFORE SendUserCascadeMessage!
    env.sandbox.history.pushState({}, "", "/c/" + newCid);

    // Upstream immediately sends SendUserCascadeMessage over /connect-websocket on the /c/<newCid> route
    const ws = new env.sandbox.WebSocket("/connect-websocket");
    ws.send(JSON.stringify({
      streamId: "9d30cb89-1e81-4611-af70-6199fec34985",
      type: "start",
      procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      payload: { cascadeId: newCid, items: [{ text: " 这里单独做一个 预览 的图标" }] }
    }));

    // Let the in-flight route-leave PUT resolve AFTER onWsSendDetected — must NOT resurrect draft!
    resolveDelayedPut();
    await new Promise((r) => setTimeout(r, 30));

    // Gateway broadcasts conv:<newCid> sent tombstone
    env.api.applyRemoteDraft({
      scopeKey: "conv:" + newCid,
      rev: 1,
      deleted: true,
      deletedReason: "sent"
    });

    await new Promise((r) => setTimeout(r, 200));

    const projSt = env.api.getScopeState(projScope);
    assert.strictEqual(projSt.deleted, true, "Scenario 1: source new:project draft must be marked deleted");
    assert.strictEqual(projSt.deletedReason, "sent", "Scenario 1: source new:project deletedReason must be 'sent'");
    assert.ok(
      env.deleteCalls.some((u) => u.includes("scopeKey=" + encodeURIComponent(projScope)) && u.includes("reason=sent")),
      "Scenario 1: must send DELETE ?scopeKey=new:project:...&reason=sent; got: " + JSON.stringify(env.deleteCalls)
    );
    const lsDrafts = JSON.parse(env.storageMap.get("conversation-input-drafts") || "{}");
    assert.strictEqual(lsDrafts["__home__"], undefined, "Scenario 1: localStorage __home__ entry must be cleared");
  }

  // ---- Scenario 2: Route pre-emption before window.fetch JSON SendUserCascadeMessage ----
  {
    const projId = "proj-fetch-preempt-2";
    const projScope = "new:project:" + projId;
    const newCid = "77777777-8888-4999-8aaa-bbbbbbbbbbbb";
    const env = makeRouteEnv("/?project=" + projId);
    await new Promise((r) => setTimeout(r, 40));

    env.api.applyRemoteDraft({
      scopeKey: projScope,
      rev: 3,
      text: "/gemini-app fetch route preempt test",
      attachments: [{ attachmentId: "0123456789abcdef", kind: "image", filename: "paste.png", mimeType: "image/png", sha256: "f".repeat(64) }],
      updatedAtMs: Date.now()
    });
    env.storageMap.set("conversation-input-drafts", JSON.stringify({
      "__home__": { editorStateJson: env.api.buildLexicalEditorStateFromText("/gemini-app fetch route preempt test"), media: [] }
    }));

    // Pre-emptive route switch to /c/<newCid> without manual editing on /c/<newCid>
    env.sandbox.history.pushState({}, "", "/c/" + newCid);

    const res = await env.sandbox.fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cascadeId: newCid, items: [{ text: "fetch route preempt test" }] })
    });
    assert.strictEqual(res.ok, true);
    assert.strictEqual(env.sendRpcCalls.length, 1);
    assert.strictEqual(
      env.sendRpcCalls[0].parsed.draftScopeKey,
      projScope,
      "Scenario 2: fetch JSON SendUserCascadeMessage must inject draftScopeKey of pre-empted new:project scope"
    );
    assert.deepStrictEqual(
      env.sendRpcCalls[0].parsed.attachments,
      [{ id: "0123456789abcdef" }],
      "Scenario 2: roaming attachment from pre-empted new:project scope must be auto-attached"
    );
    const projSt = env.api.getScopeState(projScope);
    assert.strictEqual(projSt.deleted, true, "Scenario 2: source new:project scope must be marked deleted locally");
    assert.strictEqual(projSt.deletedReason, "sent");
  }

  // ---- Scenario 3 (CRITICAL ANTI-FALSE-POSITIVE): Manual switch to existing /c/<oldCid> + user edit ----
  {
    const projId = "proj-keep-safe";
    const projScope = "new:project:" + projId;
    const oldCid = "12121212-3434-4567-89ab-cdef01234567";
    const env = makeRouteEnv("/?project=" + projId);
    await new Promise((r) => setTimeout(r, 40));

    const savedHomeDraft = "留着稍后发送的新建项目草稿，绝不能被旧会话发送误删";
    env.api.applyRemoteDraft({
      scopeKey: projScope,
      rev: 4,
      text: savedHomeDraft,
      updatedByDeviceId: "ios-other",
      updatedAtMs: Date.now()
    });

    // User clicks existing conversation /c/<oldCid> in sidebar
    env.sandbox.history.pushState({}, "", "/c/" + oldCid);

    // User types a message in the existing conversation composer -> sets userEditedCurrentRoute = true
    env.api.onLiveComposerEdited({ text: "在旧会话里新打字回复的内容", userInitiated: true });

    // Send via /connect-websocket + receive conv:<oldCid> sent tombstone
    const ws = new env.sandbox.WebSocket("/connect-websocket");
    ws.send(JSON.stringify({
      streamId: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
      type: "start",
      procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
      payload: { cascadeId: oldCid, items: [{ text: "在旧会话里新打字回复的内容" }] }
    }));
    env.api.applyRemoteDraft({
      scopeKey: "conv:" + oldCid,
      rev: 10,
      deleted: true,
      deletedReason: "sent"
    });
    await new Promise((r) => setTimeout(r, 220));

    const projStAfterWs = env.api.getScopeState(projScope);
    assert.strictEqual(projStAfterWs.deleted, false, "Scenario 3 (WS): new:project draft MUST NOT be deleted when user edited on /c/<oldCid>");
    assert.strictEqual(projStAfterWs.text, savedHomeDraft, "Scenario 3 (WS): new:project draft text must remain intact");
    assert.strictEqual(
      env.deleteCalls.some((u) => u.includes(encodeURIComponent(projScope))),
      false,
      "Scenario 3 (WS): must NEVER send DELETE for new:project draft; got: " + JSON.stringify(env.deleteCalls)
    );

    // Repeat check for window.fetch JSON SendUserCascadeMessage after switching from new:project to another old conv and editing
    env.sandbox.history.pushState({}, "", "/?project=" + projId);
    const oldCid2 = "23232323-4545-4678-89ab-cdef01234567";
    env.sandbox.history.pushState({}, "", "/c/" + oldCid2);
    env.api.onLiveComposerEdited({ text: "第二个旧会话手动输入的内容", userInitiated: true });
    await env.sandbox.fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cascadeId: oldCid2, items: [{ text: "第二个旧会话手动输入的内容" }] })
    });
    assert.strictEqual(env.sendRpcCalls.length, 1);
    assert.strictEqual(
      env.sendRpcCalls[0].parsed.draftScopeKey,
      undefined,
      "Scenario 3 (fetch): must NEVER inject draftScopeKey when user manually edited on /c/<oldCid>"
    );
    assert.strictEqual(env.api.getScopeState(projScope).deleted, false, "Scenario 3 (fetch): new:project draft must remain untouched");
  }

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("route preemption & anti-false-positive test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

func TestDesktopDraftsSync_Antigravity242NewChatSubmitUnmountAndRaceDefense(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_drafts_sync.js", "utf8");

function createSelectorMatcher() {
  return function matchesSingle(node, singleSel) {
    if (!node || node.nodeType !== 1) return false;
    const s = singleSel.trim();
    if (!s) return false;
    if (s.includes(" ")) {
      const parts = s.split(/\s+/);
      const leaf = parts[parts.length - 1];
      if (!matchesSingle(node, leaf)) return false;
      let cur = node.parentElement;
      for (let i = parts.length - 2; i >= 0; i--) {
        while (cur && !matchesSingle(cur, parts[i])) {
          cur = cur.parentElement;
        }
        if (!cur) return false;
        cur = cur.parentElement;
      }
      return true;
    }
    const attrRe = /\[([a-zA-Z0-9_-]+)(?:="([^"]*)")?\]/g;
    let m;
    while ((m = attrRe.exec(s)) !== null) {
      const attrName = m[1];
      const wantVal = m[2];
      const gotVal = node.getAttribute ? node.getAttribute(attrName) : null;
      if (wantVal === undefined) {
        if (gotVal === null) return false;
      } else if (gotVal !== wantVal) {
        return false;
      }
    }
    const stripped = s.replace(/\[[^\]]+\]/g, "");
    if (!stripped) return true;
    const classParts = stripped.split(".");
    const tagPart = classParts[0];
    if (tagPart && tagPart !== "*" && String(node.tagName || "").toUpperCase() !== tagPart.toUpperCase()) {
      return false;
    }
    for (let i = 1; i < classParts.length; i++) {
      const cls = classParts[i];
      if (cls && (!node.classList || !node.classList.contains(cls))) {
        return false;
      }
    }
    return true;
  };
}

function makeAntigravity242Env(opts = {}) {
  const storageMap = opts.sharedStorageMap || new Map();
  const sessionMap = new Map();
  const docListeners = [];
  const winListeners = new Map();
  const putCalls = [];
  const deleteCalls = [];
  const elementsById = new Map();
  let homeComposerMounted = true;
  let autocompleteOpen = false;
  let editorText = "";

  class MockStorage {
    constructor(backing) { this._m = backing; }
    getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
    setItem(k, v) { this._m.set(k, String(v)); }
    removeItem(k) { this._m.delete(k); }
  }
  const ls = new MockStorage(storageMap);
  const ss = new MockStorage(sessionMap);

  function makeDomEl(tag, attrs = {}, classes = [], parent = null) {
    const attrMap = new Map(Object.entries(attrs).map(([k, v]) => [k, String(v)]));
    const classSet = new Set(classes);
    const children = [];
    const el = {
      nodeType: 1,
      tagName: String(tag || "DIV").toUpperCase(),
      id: attrs.id ? String(attrs.id) : "",
      disabled: false,
      isConnected: true,
      parentElement: parent,
      style: {},
      dataset: {},
      classList: {
        add(c) { classSet.add(c); },
        remove(c) { classSet.delete(c); },
        toggle(c, v) { if (v) classSet.add(c); else classSet.delete(c); },
        contains(c) { return classSet.has(c); },
      },
      setAttribute(k, v) {
        attrMap.set(k, String(v));
        if (k === "id") { this.id = String(v); elementsById.set(this.id, this); }
      },
      getAttribute(k) { return attrMap.has(k) ? attrMap.get(k) : null; },
      hasAttribute(k) { return attrMap.has(k); },
      removeAttribute(k) { attrMap.delete(k); },
      appendChild(c) {
        if (!c) return c;
        c.parentElement = el;
        children.push(c);
        if (c.id) elementsById.set(c.id, c);
        return c;
      },
      insertBefore(c) {
        if (!c) return c;
        c.parentElement = el;
        children.unshift(c);
        if (c.id) elementsById.set(c.id, c);
        return c;
      },
      contains(target) {
        let cur = target;
        while (cur) {
          if (cur === el) return true;
          cur = cur.parentElement;
        }
        return false;
      },
      matches(selectorGroup) {
        const matchOne = createSelectorMatcher();
        return String(selectorGroup || "").split(",").some((part) => matchOne(el, part));
      },
      closest(selectorGroup) {
        let cur = el;
        while (cur && cur.nodeType === 1) {
          if (cur.matches(selectorGroup)) return cur;
          cur = cur.parentElement;
        }
        return null;
      },
      addEventListener() {},
      removeEventListener() {},
      querySelector() { return null; },
      querySelectorAll() { return []; },
      getBoundingClientRect: () => ({ left: 100, top: 20, right: 220, bottom: 48, width: 120, height: 28 }),
    };
    if (parent) parent.appendChild(el);
    if (el.id) elementsById.set(el.id, el);
    return el;
  }

  const fakeBody = makeDomEl("body");
  const titlebar = makeDomEl("div", { "data-testid": "pane-titlebar-toolbar" }, [], fakeBody);
  const homeComposer = makeDomEl("div", { id: "antigravity.agentSidePanelInputBox", "data-testid": "chat-composer" }, ["surface-composer"], fakeBody);
  const editorEl = makeDomEl("div", { contenteditable: "true", "data-lexical-editor": "true" }, [], homeComposer);
  editorEl.isContentEditable = true;
  Object.defineProperty(editorEl, "innerText", { get: () => editorText });
  Object.defineProperty(editorEl, "textContent", { get: () => editorText });

  const mockLexical = {
    getEditorState() {
      return {
        toJSON() {
          const lines = editorText ? editorText.split("\n") : [""];
          return {
            root: {
              type: "root",
              version: 1,
              children: lines.map((line) => ({
                type: "paragraph",
                version: 1,
                children: line ? [{ type: "text", text: line, version: 1 }] : [],
              })),
            },
          };
        },
      };
    },
    registerUpdateListener() { return () => {}; },
  };
  editorEl.__lexicalEditor = mockLexical;

  // Antigravity 2.42+ send button DOM: [data-testid="chat-composer-send-wrapper"] > button.agy-send-button > svg > path
  // (button data-testid is dynamic, NOT hardcoded to "send-button")
  const sendWrapper = makeDomEl("div", { "data-testid": "chat-composer-send-wrapper" }, [], homeComposer);
  const agySendBtn = makeDomEl("button", { type: "button", "data-testid": "custom-dynamic-send-id" }, ["agy-send-button"], sendWrapper);
  const agySendSvg = makeDomEl("svg", {}, [], agySendBtn);
  const agySendSvgPath = makeDomEl("path", {}, [], agySendSvg);

  // Stop-and-send button variant: [data-testid="chat-composer-stop-and-send"].agy-stop-and-send-button
  const stopAndSendBtn = makeDomEl("button", { type: "button", "data-testid": "chat-composer-stop-and-send" }, ["agy-stop-and-send-button"], homeComposer);

  const autocompleteMenu = makeDomEl("div", { role: "listbox" }, [], fakeBody);

  homeComposer.querySelector = (sel) => {
    if (!homeComposerMounted) return null;
    if (sel.includes("contenteditable") || sel.includes("data-lexical-editor")) return editorEl;
    return null;
  };

  class FakeWS {
    constructor(url) { this.url = url; this.readyState = 1; }
    send() {}
    close() {}
  }

  const loc = {
    pathname: opts.initialPath || "/",
    search: opts.initialSearch || "",
    protocol: "https:",
    host: "local-gateway",
  };

  const doc = {
    readyState: "complete",
    hidden: false,
    visibilityState: "visible",
    cookie: "",
    documentElement: fakeBody,
    head: fakeBody,
    body: fakeBody,
    activeElement: editorEl,
    getElementById(id) {
      if (id === "antigravity.agentSidePanelInputBox") {
        return homeComposerMounted ? homeComposer : null;
      }
      return elementsById.get(id) || null;
    },
    createElement: (tag) => makeDomEl(tag),
    querySelector(sel) {
      if (sel.includes("pane-titlebar-toolbar")) return titlebar;
      if (sel.includes("agent-input-box") || sel.includes("chat-composer") || sel.includes("surface-composer")) {
        return homeComposerMounted ? homeComposer : null;
      }
      if (sel.includes("data-lexical-editor")) {
        return homeComposerMounted ? editorEl : null;
      }
      return null;
    },
    querySelectorAll(sel) {
      if (sel.includes('role="listbox"')) {
        return autocompleteOpen ? [autocompleteMenu] : [];
      }
      return [];
    },
    addEventListener(type, fn, options) {
      const capture = typeof options === "boolean" ? options : Boolean(options && options.capture);
      docListeners.push({ type, fn, capture });
    },
    removeEventListener() {},
  };

  const sandbox = {
    console,
    AbortController,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    Headers,
    Uint8Array,
    Uint32Array,
    DataView,
    ArrayBuffer,
    Promise,
    Map,
    Set,
    WeakSet,
    Date,
    Math,
    JSON,
    Storage: MockStorage,
    StorageEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init || {}); } },
    CustomEvent: function(type, init) { return { type, detail: init && init.detail }; },
    Event: function(type) { return { type }; },
    MutationObserver: class { observe() {} disconnect() {} },
    WebSocket: FakeWS,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (fn) => fn(),
    queueMicrotask,
    localStorage: ls,
    sessionStorage: ss,
    navigator: { userAgent: "Mozilla/5.0" },
    location: loc,
    history: {
      pushState(_s, _t, relUrl) {
        if (relUrl !== undefined) {
          const q = String(relUrl).indexOf("?");
          loc.pathname = q >= 0 ? String(relUrl).slice(0, q) : String(relUrl);
          loc.search = q >= 0 ? String(relUrl).slice(q) : "";
        }
      },
      replaceState(_s, _t, relUrl) {
        if (relUrl !== undefined) {
          const q = String(relUrl).indexOf("?");
          loc.pathname = q >= 0 ? String(relUrl).slice(0, q) : String(relUrl);
          loc.search = q >= 0 ? String(relUrl).slice(q) : "";
        }
      },
    },
    fetch: async (input, init) => {
      const url = typeof input === "string" ? input : String((input && input.url) || "");
      const method = String((init && init.method) || "GET").toUpperCase();
      if (method === "POST" && url.includes("SendUserCascadeMessage")) {
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({ messageId: "accepted" }),
        };
      }
      if (method === "DELETE" && url.includes("/gateway/drafts")) {
        deleteCalls.push({ url, init });
        if (opts.onDelete) {
          const custom = await opts.onDelete(url, init);
          if (custom) return custom;
        }
        const qs = new URLSearchParams(url.split("?")[1] || "");
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({
            status: "ok",
            globalRev: 500 + deleteCalls.length,
            draft: {
              scopeKey: qs.get("scopeKey") || "new:home",
              rev: 10 + deleteCalls.length,
              globalRev: 500 + deleteCalls.length,
              text: "",
              deleted: true,
              deletedReason: qs.get("reason") || "sent",
              updatedAtMs: Date.now(),
            },
          }),
        };
      }
      if (method === "PUT" && url.includes("/gateway/drafts")) {
        const parsed = JSON.parse(String((init && init.body) || "{}"));
        const rec = { body: parsed, signal: init && init.signal };
        putCalls.push(rec);
        if (opts.onPut) {
          const custom = await opts.onPut(parsed, init, putCalls.length);
          if (custom) return custom;
        }
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({
            status: "ok",
            globalRev: 200 + putCalls.length,
            draft: {
              scopeKey: parsed.scopeKey,
              rev: (parsed.baseRev || 0) + 1,
              globalRev: 200 + putCalls.length,
              text: parsed.text || "",
              attachments: parsed.attachments || [],
              deleted: Boolean(parsed.clear),
              deletedReason: parsed.reason || "",
              updatedByDeviceId: parsed.deviceId,
              updatedByDeviceLabel: parsed.deviceLabel,
              updatedAtMs: Date.now(),
            },
          }),
        };
      }
      return {
        ok: true,
        status: 200,
        headers: new Headers({ "content-type": "application/json" }),
        json: async () => ({ globalRev: 10, drafts: {} }),
      };
    },
    document: doc,
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener() {},
    dispatchEvent() {},
    innerWidth: 1280,
    innerHeight: 800,
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.runInNewContext(src, sandbox);

  function dispatchDocEvent(type, props = {}, targetOverride = null, targetStopsBubble = false) {
    let propagationStopped = false;
    let defaultPrevented = Boolean(props.defaultPrevented);
    const ev = Object.assign({
      type,
      target: targetOverride || editorEl,
      isTrusted: true,
      get defaultPrevented() { return defaultPrevented; },
      preventDefault() { defaultPrevented = true; },
      stopPropagation() { propagationStopped = true; },
      stopImmediatePropagation() { propagationStopped = true; },
    }, props);
    for (const l of docListeners) {
      if (l.type === type && l.capture) {
        l.fn(ev);
      }
    }
    if (targetStopsBubble) {
      ev.stopPropagation();
    }
    if (!propagationStopped) {
      for (const l of docListeners) {
        if (l.type === type && !l.capture) {
          l.fn(ev);
        }
      }
    }
    return ev;
  }

  function dispatchWinEvent(type, ev = {}) {
    for (const fn of (winListeners.get(type) || [])) {
      fn(ev);
    }
  }

  return {
    sandbox,
    api: sandbox.__MGY_DESKTOP_DRAFTS__,
    storageMap,
    putCalls,
    deleteCalls,
    elementsById,
    editorEl,
    agySendBtn,
    agySendSvgPath,
    stopAndSendBtn,
    setEditorText(txt) { editorText = txt; },
    setHomeComposerMounted(v) {
      homeComposerMounted = v;
      homeComposer.isConnected = v;
      editorEl.isConnected = v;
      if (!v) doc.activeElement = fakeBody;
    },
    setAutocompleteOpen(v) { autocompleteOpen = v; },
    dispatchDocEvent,
    dispatchWinEvent,
  };
}

(async () => {
  // ---- Scenario 1: / input -> click chat-composer-send-wrapper > button.agy-send-button -> pushState /c/new-id + immediate unmount + blur ----
  {
    const env = makeAntigravity242Env({ initialPath: "/" });
    await new Promise((r) => setTimeout(r, 40));
    const prompt = "36分钟前提交开启对话的首页任务提示词（绝不能在跨端草稿箱残留或复活）";
    env.setEditorText(prompt);
    env.dispatchDocEvent("input", {}, env.editorEl);
    env.storageMap.set("conversation-input-drafts", JSON.stringify({
      "__home__": { editorStateJson: env.api.buildLexicalEditorStateFromText(prompt), media: [] }
    }));

    // Let initial PUT save rev=1 on server (matching real user typing >800ms before clicking send)
    await env.api.flush();
    assert.strictEqual(env.putCalls.length, 1, "Scenario 1: initial draft PUT should succeed before send");
    assert.strictEqual(env.api.getScopeState("new:home").deleted, false);

    // User types one more punctuation character (arming debounce timer) and immediately clicks inner SVG path of button.agy-send-button:
    // Browser event sequence: pointerdown(svgPath) -> focusout(editorEl, relatedTarget: null) -> click(svgPath)
    env.setEditorText(prompt + "！");
    env.dispatchDocEvent("input", {}, env.editorEl);
    const putCountBeforeClick = env.putCalls.length;

    env.dispatchDocEvent("pointerdown", { button: 0 }, env.agySendSvgPath);
    env.dispatchDocEvent("focusout", { relatedTarget: null }, env.editorEl);
    env.dispatchDocEvent("click", { button: 0 }, env.agySendSvgPath);

    // Upstream immediately pushes /c/new-id and unmounts home Composer WITHOUT firing an empty input event!
    const newCid = "88888888-9999-4aaa-8bbb-cccccccccccc";
    env.sandbox.history.pushState({}, "", "/c/" + newCid);
    env.setHomeComposerMounted(false);
    env.dispatchWinEvent("blur");
    env.sandbox.document.visibilityState = "hidden";
    env.dispatchDocEvent("visibilitychange", {});

    await new Promise((r) => setTimeout(r, 60));

    // Phase 1 (before upstream SendUserCascadeMessage confirmation): 0 extra PUTs, 0 pre-send DELETEs, inbox badge hidden at 0 without flicker
    assert.strictEqual(
      env.putCalls.length,
      putCountBeforeClick,
      "Scenario 1 (pre-confirm): focusout / pushState / unmount / blur / visibilitychange must issue ZERO PUTs after send click"
    );
    assert.strictEqual(
      env.deleteCalls.length,
      0,
      "Scenario 1 (pre-confirm): must issue ZERO pre-send DELETEs before upstream SendUserCascadeMessage confirms"
    );
    assert.strictEqual(env.api.getInboxDrafts().length, 0, "Scenario 1 (pre-confirm): inbox badge on /c/new-id must stay hidden at 0 during submit transition");
    const preConfirmBadgeBtn = env.elementsById.get("mgy-drafts-inbox-btn");
    assert.ok(!preConfirmBadgeBtn || preConfirmBadgeBtn.style.display === "none", "Scenario 1 (pre-confirm): #mgy-drafts-inbox-btn must not flicker");

    // Phase 2: Host SendUserCascadeMessage completes with 200 OK -> conditional DELETE & sent tombstone cleanup
    const sendRes1 = await env.sandbox.fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cascadeId: newCid, items: [{ text: prompt + "！" }] }),
    });
    assert.strictEqual(sendRes1.ok, true);
    await new Promise((r) => setTimeout(r, 30));

    assert.ok(
      env.deleteCalls.some((d) => d.url.includes("scopeKey=new%3Ahome") && d.url.includes("reason=sent") && d.url.includes("baseRev=1") && !d.url.includes("force=1")),
      "Scenario 1 (post-confirm): must issue conditional DELETE /gateway/drafts?scopeKey=new:home&reason=sent&baseRev=1; got: " + JSON.stringify(env.deleteCalls.map((d) => d.url))
    );
    const homeSt = env.api.getScopeState("new:home");
    assert.strictEqual(homeSt.deleted, true, "Scenario 1: new:home state must be deleted after send confirmation");
    assert.strictEqual(homeSt.deletedReason, "sent", "Scenario 1: new:home deletedReason must be sent");
    const lsDrafts = JSON.parse(env.storageMap.get("conversation-input-drafts") || "{}");
    assert.strictEqual(lsDrafts["__home__"], undefined, "Scenario 1: localStorage __home__ must be removed");
    assert.strictEqual(env.api.getInboxDrafts().length, 0, "Scenario 1: inbox list on /c/new-id must have 0 items");
    const badgeBtn = env.elementsById.get("mgy-drafts-inbox-btn");
    assert.ok(!badgeBtn || badgeBtn.style.display === "none", "Scenario 1: #mgy-drafts-inbox-btn badge must be hidden (0)");
  }

  // ---- Scenario 2: Capture-phase Enter submit when Lexical calls stopPropagation() + Shift+Enter / listbox guards + stop-and-send ----
  {
    const env = makeAntigravity242Env({ initialPath: "/" });
    await new Promise((r) => setTimeout(r, 40));
    const prompt = "按 Enter 提交且 Lexical 内部 stopPropagation 的首页提示词";
    env.setEditorText(prompt);
    env.dispatchDocEvent("input", {}, env.editorEl);
    env.storageMap.set("conversation-input-drafts", JSON.stringify({
      "__home__": { editorStateJson: env.api.buildLexicalEditorStateFromText(prompt), media: [] }
    }));

    // Guard 2a: Shift+Enter must NOT trigger submit delete
    env.dispatchDocEvent("keydown", { key: "Enter", shiftKey: true, isComposing: false }, env.editorEl, true);
    assert.strictEqual(env.deleteCalls.length, 0, "Scenario 2a: Shift+Enter must NOT clear draft");
    assert.strictEqual(env.api.getScopeState("new:home").deleted, false);

    // Guard 2b: Enter while autocomplete [role="listbox"] is open must NOT trigger submit delete
    env.setAutocompleteOpen(true);
    env.dispatchDocEvent("keydown", { key: "Enter", shiftKey: false, isComposing: false }, env.editorEl, true);
    assert.strictEqual(env.deleteCalls.length, 0, "Scenario 2b: Enter with open autocomplete listbox must NOT clear draft");
    env.setAutocompleteOpen(false);

    // Real Enter submit where Lexical calls stopPropagation() before bubble phase:
    env.dispatchDocEvent("keydown", { key: "Enter", shiftKey: false, isComposing: false }, env.editorEl, true);
    const enterCid = "77777777-6666-4555-8444-333333333333";
    env.sandbox.history.pushState({}, "", "/c/" + enterCid);
    env.setHomeComposerMounted(false);
    await new Promise((r) => setTimeout(r, 50));

    // Before SendUserCascadeMessage confirmation: 0 route-leave PUTs, 0 pre-send DELETEs, 0 inbox badge flicker
    assert.strictEqual(env.putCalls.length, 0, "Scenario 2c (pre-confirm): route jump after Enter must NOT flush new:home via PUT");
    assert.strictEqual(env.deleteCalls.length, 0, "Scenario 2c (pre-confirm): Enter must NOT pre-delete new:home before send confirms");
    assert.strictEqual(env.api.getInboxDrafts().length, 0, "Scenario 2c (pre-confirm): inbox badge count on /c/enterCid must stay 0 without flicker");

    // Gateway broadcasts conv:<enterCid> sent tombstone confirming the new chat's first message
    env.api.applyRemoteDraft({
      scopeKey: "conv:" + enterCid,
      rev: 1,
      deleted: true,
      deletedReason: "sent",
    });
    await new Promise((r) => setTimeout(r, 30));

    assert.strictEqual(env.api.getScopeState("new:home").deleted, true, "Scenario 2c (post-confirm): capture-phase Enter + confirmation must clear new:home despite stopPropagation()");
    assert.strictEqual(env.api.getScopeState("new:home").deletedReason, "sent");
    assert.ok(
      env.deleteCalls.some((d) => d.url.includes("scopeKey=new%3Ahome") && d.url.includes("reason=sent") && !d.url.includes("force=1")),
      "Scenario 2c (post-confirm): must issue conditional DELETE ?scopeKey=new:home&reason=sent; got: " + JSON.stringify(env.deleteCalls.map((d) => d.url))
    );
    assert.strictEqual(JSON.parse(env.storageMap.get("conversation-input-drafts") || "{}")["__home__"], undefined, "Scenario 2c: localStorage __home__ must be cleared");
    assert.strictEqual(env.api.getInboxDrafts().length, 0, "Scenario 2c: inbox badge count on /c/enterCid must remain 0");

    // Also verify [data-testid="chat-composer-stop-and-send"] (agy-stop-and-send-button) on /c/enterCid
    const delCountBefore2d = env.deleteCalls.length;
    env.setHomeComposerMounted(true);
    const followUpPrompt = "运行中点击停止并发送的追问内容";
    env.setEditorText(followUpPrompt);
    env.dispatchDocEvent("input", {}, env.editorEl);
    env.dispatchDocEvent("click", { button: 0 }, env.stopAndSendBtn);
    assert.strictEqual(env.deleteCalls.length, delCountBefore2d, "Scenario 2d (pre-confirm): stop-and-send click must wait for upstream confirmation before DELETE");

    const sendRes2d = await env.sandbox.fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cascadeId: enterCid, items: [{ text: followUpPrompt }] }),
    });
    assert.strictEqual(sendRes2d.ok, true);
    await new Promise((r) => setTimeout(r, 30));

    assert.strictEqual(env.api.getScopeState("conv:" + enterCid).deleted, true, "Scenario 2d (post-confirm): chat-composer-stop-and-send must clear active conv draft upon confirmation");
    assert.strictEqual(env.api.getScopeState("conv:" + enterCid).deletedReason, "sent");
    assert.ok(
      env.deleteCalls.some((d) => d.url.includes("scopeKey=conv%3A" + enterCid) && d.url.includes("reason=sent") && !d.url.includes("force=1")),
      "Scenario 2d (post-confirm): must issue conditional DELETE for conv:<enterCid>; got: " + JSON.stringify(env.deleteCalls.map((d) => d.url))
    );
  }

  // ---- Scenario 3: In-flight PUT resolving AFTER DELETE must be aborted & rejected (never resurrecting draft) ----
  {
    let resolveInFlightPut = null;
    let capturedPutSignal = null;
    const env = makeAntigravity242Env({
      initialPath: "/",
      onPut: async (parsed, init) => {
        capturedPutSignal = init && init.signal;
        return await new Promise((resolve) => {
          resolveInFlightPut = () => resolve({
            ok: true,
            status: 200,
            headers: new Headers({ "content-type": "application/json" }),
            json: async () => ({
              status: "ok",
              globalRev: 300,
              draft: {
                scopeKey: parsed.scopeKey,
                rev: 1,
                globalRev: 300,
                text: parsed.text,
                deleted: false,
                updatedByDeviceId: parsed.deviceId,
                updatedByDeviceLabel: "Desktop Web",
                updatedAtMs: Date.now() - 200,
              },
            }),
          });
        });
      },
    });
    await new Promise((r) => setTimeout(r, 40));
    const racePrompt = "提交前 200ms 刚刚发出的在途 PUT 草稿";
    env.setEditorText(racePrompt);
    env.dispatchDocEvent("input", {}, env.editorEl);
    env.storageMap.set("conversation-input-drafts", JSON.stringify({
      "__home__": { editorStateJson: env.api.buildLexicalEditorStateFromText(racePrompt), media: [] }
    }));

    // Kick off in-flight PUT (stays pending on network)
    const pendingFlushPromise = env.api.flush();
    await new Promise((r) => setTimeout(r, 20));
    assert.strictEqual(env.putCalls.length, 1, "Scenario 3: in-flight PUT started");
    assert.ok(capturedPutSignal, "Scenario 3: PUT must carry AbortController signal");
    assert.strictEqual(capturedPutSignal.aborted, false);

    // User clicks Send and jumps to /c/race-cid while PUT is still in flight
    const raceCid = "99999999-aaaa-4bbb-8ccc-dddddddddddd";
    env.dispatchDocEvent("pointerdown", { button: 0 }, env.agySendBtn);
    env.dispatchDocEvent("click", { button: 0 }, env.agySendBtn);
    env.sandbox.history.pushState({}, "", "/c/" + raceCid);
    env.setHomeComposerMounted(false);
    await new Promise((r) => setTimeout(r, 30));

    // Before SendUserCascadeMessage confirmation: in-flight PUT is immediately aborted, 0 extra PUTs, 0 pre-send DELETEs, 0 badge flicker
    assert.strictEqual(capturedPutSignal.aborted, true, "Scenario 3: submit must immediately abort in-flight PUT via AbortController");
    assert.strictEqual(env.putCalls.length, 1, "Scenario 3 (pre-confirm): route jump after send click must issue ZERO extra PUTs");
    assert.strictEqual(env.deleteCalls.length, 0, "Scenario 3 (pre-confirm): must issue ZERO pre-send DELETEs before confirmation");
    assert.strictEqual(env.api.getInboxDrafts().length, 0, "Scenario 3 (pre-confirm): inbox count must stay hidden at 0 during transition");

    // Host SendUserCascadeMessage confirms 200 OK -> conditional DELETE & tombstone
    const sendRes3 = await env.sandbox.fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cascadeId: raceCid, items: [{ text: racePrompt }] }),
    });
    assert.strictEqual(sendRes3.ok, true);
    await new Promise((r) => setTimeout(r, 20));
    assert.ok(
      env.deleteCalls.some((d) => d.url.includes("scopeKey=new%3Ahome") && d.url.includes("reason=sent") && !d.url.includes("force=1")),
      "Scenario 3 (post-confirm): must issue conditional DELETE ?scopeKey=new:home&reason=sent; got: " + JSON.stringify(env.deleteCalls.map((d) => d.url))
    );

    // Even if a proxy/polyfill still resolves the stale PUT promise AFTER DELETE finished, it MUST be ignored!
    resolveInFlightPut();
    await pendingFlushPromise;
    await new Promise((r) => setTimeout(r, 40));

    const homeSt = env.api.getScopeState("new:home");
    assert.strictEqual(homeSt.deleted, true, "Scenario 3: late-resolving PUT must NEVER resurrect deleted new:home");
    assert.strictEqual(homeSt.deletedReason, "sent", "Scenario 3: new:home deletedReason must remain sent");
    assert.strictEqual(homeSt.text, "", "Scenario 3: resurrected text must stay empty");
    assert.strictEqual(JSON.parse(env.storageMap.get("conversation-input-drafts") || "{}")["__home__"], undefined, "Scenario 3: localStorage __home__ must be removed");
    assert.strictEqual(env.api.getInboxDrafts().length, 0, "Scenario 3: inbox count must remain 0");
  }

  // ---- Scenario 4: E2EE __MGY_ON_WS_SEND__ hook & Cross-Tab storage event tombstone sync ----
  {
    const sharedMap = new Map();
    const tabA = makeAntigravity242Env({ initialPath: "/", sharedStorageMap: sharedMap });
    const tabB = makeAntigravity242Env({ initialPath: "/c/12345678-1234-4321-8123-123456789abc", sharedStorageMap: sharedMap });
    await new Promise((r) => setTimeout(r, 40));

    const sharedPrompt = "E2EE 与跨标签页同步的新建对话草稿";
    tabB.api.applyRemoteDraft({
      scopeKey: "new:home",
      rev: 3,
      globalRev: 50,
      text: sharedPrompt,
      updatedByDeviceId: tabA.api.deviceId,
      updatedByDeviceLabel: "Desktop Web",
      updatedAtMs: Date.now() - 60000,
      deleted: false,
    });
    assert.strictEqual(tabB.api.getInboxDrafts().length, 1, "Scenario 4: Tab B initially sees 1 inbox draft for new:home");

    tabA.setEditorText(sharedPrompt);
    tabA.dispatchDocEvent("input", {}, tabA.editorEl);
    assert.strictEqual(typeof tabA.sandbox.__MGY_ON_WS_SEND__, "function", "Scenario 4: __MGY_ON_WS_SEND__ hook must be registered for E2EEWebSocket");

    // Simulate E2EEWebSocket sending StartCascade + SendUserCascadeMessage frames from / before route jump
    const e2eeCid = "fedcba98-7654-4321-8fed-cba987654321";
    tabA.sandbox.__MGY_ON_WS_SEND__(
      "/connect-websocket",
      JSON.stringify({ streamId: "11111111-2222-4333-8444-555555555555", type: "start", procedure: "/exa.language_server_pb.LanguageServerService/StartCascade" })
    );
    tabA.sandbox.history.pushState({}, "", "/c/" + e2eeCid);
    tabA.setHomeComposerMounted(false);
    tabA.sandbox.__MGY_ON_WS_SEND__(
      "/connect-websocket",
      JSON.stringify({
        streamId: "22222222-3333-4444-8555-666666666666",
        type: "start",
        procedure: "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
        payload: { cascadeId: e2eeCid, items: [{ text: sharedPrompt }] }
      })
    );
    assert.strictEqual(tabA.putCalls.length, 0, "Scenario 4: E2EE StartCascade -> pushState must suppress route-leave PUT on new:home");

    // Server confirms conv:<e2eeCid> sent tombstone -> Tab A clears linked new:home and writes mgy_draft_revs tombstone
    tabA.api.applyRemoteDraft({
      scopeKey: "conv:" + e2eeCid,
      rev: 1,
      deleted: true,
      deletedReason: "sent",
    });
    await new Promise((r) => setTimeout(r, 180));
    assert.strictEqual(tabA.api.getScopeState("new:home").deleted, true, "Scenario 4: Tab A linked new:home must be marked deleted");

    // Browser delivers cross-tab localStorage "storage" event for mgy_draft_revs to Tab B
    tabB.dispatchWinEvent("storage", {
      key: "mgy_draft_revs",
      newValue: sharedMap.get("mgy_draft_revs") || "{}",
    });
    assert.strictEqual(tabB.api.getScopeState("new:home").deleted, true, "Scenario 4: Tab B must immediately sync new:home tombstone via storage event");
    assert.strictEqual(tabB.api.getInboxDrafts().length, 0, "Scenario 4: Tab B inbox badge must drop to 0");
  }

  // ---- Scenario 5 (Core Regression Guard): Normal unsubmitted navigation / -> /c/old-id MUST preserve draft! ----
  {
    const env = makeAntigravity242Env({ initialPath: "/" });
    await new Promise((r) => setTimeout(r, 40));
    const unsubmittedDraft = "写了一半还没提交、切去别的会话查资料的首页草稿";
    env.setEditorText(unsubmittedDraft);
    env.dispatchDocEvent("input", {}, env.editorEl);

    // User clicks an existing conversation in sidebar WITHOUT clicking send or pressing Enter
    env.sandbox.history.pushState({}, "", "/c/11112222-3333-4444-8555-666677778888");
    env.setHomeComposerMounted(false);
    await new Promise((r) => setTimeout(r, 50));

    assert.strictEqual(env.deleteCalls.length, 0, "Scenario 5: unsubmitted route switch must NEVER send DELETE");
    assert.ok(
      env.putCalls.some((p) => p.body.scopeKey === "new:home" && p.body.text === unsubmittedDraft && p.body.clear === false),
      "Scenario 5: unsubmitted route switch must flush PUT for new:home; got: " + JSON.stringify(env.putCalls.map((p) => p.body))
    );
    const homeSt = env.api.getScopeState("new:home");
    assert.strictEqual(homeSt.deleted, false, "Scenario 5: unsubmitted new:home draft must remain active");
    assert.strictEqual(homeSt.text, unsubmittedDraft);
    assert.strictEqual(env.api.getInboxDrafts().length, 1, "Scenario 5: on /c/old-id, unsubmitted new:home draft must show 1 item in Cross-Device Drafts");
    const badgeBtn = env.elementsById.get("mgy-drafts-inbox-btn");
    assert.ok(badgeBtn && badgeBtn.style.display === "inline-flex" && badgeBtn.innerHTML.includes(">1<"), "Scenario 5: inbox badge must display 1");
  }

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Antigravity 2.42+ new-chat submit & race defense test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}
