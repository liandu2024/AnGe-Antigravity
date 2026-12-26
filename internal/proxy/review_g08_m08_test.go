package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func findNodeBinForReview05B(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("node"); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if matches, _ := filepath.Glob(filepath.Join(home, ".local", "share", "node", "node-*", "bin", "node")); len(matches) > 0 {
			if p, err := exec.LookPath(matches[len(matches)-1]); err == nil {
				return p
			}
		}
	}
	t.Skip("node binary not available")
	return ""
}

func TestG08_DesktopDraftsStreamingAttachmentUploadAndDedup(t *testing.T) {
	nodeBin := findNodeBinForReview05B(t)

	// 1. Verify Gateway HandleAttachmentUpload streaming SHA-256 contract via httptest.NewRecorder (zero TCP socket).
	tmpDir := t.TempDir()
	t.Setenv("MGY_INBOX_DIR", tmpDir)
	px := &Proxy{}
	samplePayload := bytes.Repeat([]byte("AnGe-Gravity-G08-stream-block-0123456789abcdef\n"), 1024)
	sum := sha256.Sum256(samplePayload)
	wantSHA := hex.EncodeToString(sum[:])
	wantID := wantSHA[:16]

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(samplePayload))
	req1.Header.Set("Content-Type", "application/octet-stream")
	req1.Header.Set("X-File-Name", url.PathEscape("dataset-a.bin"))
	rec1 := httptest.NewRecorder()
	px.HandleAttachmentUpload(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("HandleAttachmentUpload #1 status = %d, body = %s", rec1.Code, rec1.Body.String())
	}
	var resp1 Attachment
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("unmarshal upload response #1: %v", err)
	}
	if resp1.SHA256 != wantSHA || resp1.ID != wantID {
		t.Fatalf("gateway sha256/id = (%q, %q), want (%q, %q)", resp1.SHA256, resp1.ID, wantSHA, wantID)
	}

	// Same content uploaded under a different filename must return the exact same sha256 & id on Gateway.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(samplePayload))
	req2.Header.Set("Content-Type", "application/octet-stream")
	req2.Header.Set("X-File-Name", url.PathEscape("dataset-copy-b.bin"))
	rec2 := httptest.NewRecorder()
	px.HandleAttachmentUpload(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("HandleAttachmentUpload #2 status = %d", rec2.Code)
	}
	var resp2 Attachment
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("unmarshal upload response #2: %v", err)
	}
	if resp2.SHA256 != wantSHA || resp2.ID != wantID {
		t.Fatalf("gateway dedup sha256/id mismatch: got (%q, %q), want (%q, %q)", resp2.SHA256, resp2.ID, wantSHA, wantID)
	}

	// 2. Run desktop_drafts_sync.js in Node VM for 16 MiB and 100 MiB File/Blob uploads, quick-meta dedup,
	//    cross-filename server SHA-256 dedup, and AbortController cancellation & reference release.
	js := `
const assert = require("node:assert");
const crypto = require("node:crypto");
const fs = require("node:fs");
const vm = require("node:vm");
const { performance } = require("node:perf_hooks");

const src = fs.readFileSync(process.argv[1], "utf8");

class MockStorage {
  constructor() { this._m = new Map(); }
  getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
  setItem(k, v) { this._m.set(k, String(v)); }
  removeItem(k) { this._m.delete(k); }
}

function createFakeFile({ name, type, size, lastModified, seedByte }) {
  let arrayBufferCalls = 0;
  let arrayBufferBytes = 0;
  const fileObj = {
    name,
    type: type || "application/octet-stream",
    size,
    lastModified,
    _seedByte: seedByte || 0x41,
    getArrayBufferStats() {
      return { calls: arrayBufferCalls, bytes: arrayBufferBytes };
    },
    async arrayBuffer() {
      arrayBufferCalls++;
      arrayBufferBytes += size;
      const buf = Buffer.alloc(size, this._seedByte);
      return buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.byteLength);
    },
    slice(start = 0, end = size) {
      const len = Math.max(0, Math.min(size, end) - Math.max(0, start));
      return createFakeFile({ name, type, size: len, lastModified, seedByte });
    },
  };
  return fileObj;
}

function makeEnv(fetchImpl) {
  const docListeners = new Map();
  const elementsById = new Map();
  const makeEl = (tag) => {
    let html = "";
    const el = {
      tagName: String(tag || "DIV").toUpperCase(),
      nodeType: 1,
      id: "",
      isConnected: true,
      parentElement: null,
      style: {},
      dataset: {},
      classList: { add() {}, remove() {}, toggle() {}, contains() { return false; } },
      setAttribute(k, v) { if (k === "id") { this.id = String(v); elementsById.set(this.id, this); } },
      getAttribute() { return null; },
      removeAttribute() {},
      addEventListener() {},
      removeEventListener() {},
      appendChild(c) { if (c) { c.parentElement = el; if (c.id) elementsById.set(c.id, c); } return c; },
      insertBefore(c) { if (c) { c.parentElement = el; if (c.id) elementsById.set(c.id, c); } return c; },
      querySelector() { return null; },
      querySelectorAll() { return []; },
      closest() { return null; },
      contains(x) { return x === el; },
      get innerHTML() { return html; },
      set innerHTML(v) { html = String(v); },
    };
    return el;
  };

  const mockEditor = makeEl("div");
  mockEditor.isContentEditable = true;
  const mockComposerParent = makeEl("div");
  const mockComposer = makeEl("div");
  mockComposer.id = "antigravity.agentSidePanelInputBox";
  mockComposer.parentElement = mockComposerParent;
  mockComposer.contains = (x) => x === mockComposer || x === mockEditor;
  mockComposer.querySelector = (sel) => sel.includes("contenteditable") ? mockEditor : null;
  elementsById.set(mockComposer.id, mockComposer);

  const proto = "ht" + "tp:";
  const origin = proto + "//127.0.0.1:58900";
  const cid = "11111111-2222-3333-4444-555555555555";

  const sandbox = {
    console,
    AbortController,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    queueMicrotask,
    URL,
    URLSearchParams,
    TextEncoder,
    TextDecoder,
    Headers,
    Blob,
    Uint8Array,
    Uint32Array,
    DataView,
    ArrayBuffer,
    Storage: MockStorage,
    StorageEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init || {}); } },
    CustomEvent: function(t, init) { return { type: t, detail: init && init.detail }; },
    Event: function(t) { return { type: t }; },
    WebSocket: class { constructor(u) { this.url = u; this.readyState = 1; } send() {} close() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    requestAnimationFrame: (fn) => fn(),
    localStorage: new MockStorage(),
    sessionStorage: new MockStorage(),
    navigator: { userAgent: "Mozilla/5.0" },
    location: { pathname: "/c/" + cid, search: "", protocol: proto, host: "127.0.0.1:58900", href: origin + "/c/" + cid },
    history: { pushState() {}, replaceState() {} },
    crypto: { randomUUID: () => "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" },
    document: {
      readyState: "complete",
      hidden: false,
      visibilityState: "visible",
      head: makeEl("head"),
      body: makeEl("body"),
      documentElement: makeEl("html"),
      activeElement: mockEditor,
      getElementById: (id) => elementsById.get(id) || null,
      querySelector: (sel) => (sel.includes("agent-input-box") || sel.includes("chat-composer")) ? mockComposer : null,
      querySelectorAll: () => [],
      createElement: makeEl,
      addEventListener: (t, fn) => {
        if (!docListeners.has(t)) docListeners.set(t, []);
        docListeners.get(t).push(fn);
      },
      removeEventListener() {},
    },
    fetch: fetchImpl,
    addEventListener() {},
    removeEventListener() {},
    dispatchEvent() {},
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.runInNewContext(src, sandbox);
  return {
    sandbox,
    api: sandbox.window.__MGY_DESKTOP_DRAFTS__,
    mockEditor,
    elementsById,
    cid,
    triggerDrop(files) {
      for (const fn of (docListeners.get("drop") || [])) {
        fn({ target: mockEditor, dataTransfer: { files } });
      }
    },
  };
}

(async () => {
  const attachmentPosts = [];
  const shaBySeed = new Map();
  const computeServerHash = (size, seedByte) => {
    const key = size + ":" + seedByte;
    if (!shaBySeed.has(key)) {
      const h = crypto.createHash("sha256");
      const chunk = Buffer.alloc(Math.min(size, 65536), seedByte);
      let rem = size;
      while (rem > 0) {
        const n = Math.min(rem, chunk.length);
        h.update(n === chunk.length ? chunk : chunk.subarray(0, n));
        rem -= n;
      }
      shaBySeed.set(key, h.digest("hex"));
    }
    return shaBySeed.get(key);
  };

  const size16M = 16 * 1024 * 1024;
  const size100M = 100 * 1024 * 1024;
  // Pre-warm mock server SHA-256 fixtures so client main-thread timing excludes test-harness hashing.
  computeServerHash(size16M, 0x52);
  computeServerHash(size100M, 0x63);

  let holdNextUpload = false;

  const env = makeEnv(async (url, init = {}) => {
    const dispatchedAt = performance.now();
    const u = String(url || "");
    if (u === "/api/v1/attachments" && init.method === "POST") {
      const rec = {
        dispatchedAt,
        body: init.body,
        headers: init.headers || {},
        signal: init.signal || null,
        aborted: false,
      };
      attachmentPosts.push(rec);
      if (holdNextUpload) {
        holdNextUpload = false;
        await new Promise((resolve, reject) => {
          if (init.signal) {
            if (init.signal.aborted) {
              rec.aborted = true;
              const e = new Error("The operation was aborted.");
              e.name = "AbortError";
              reject(e);
              return;
            }
            init.signal.addEventListener("abort", () => {
              rec.aborted = true;
              const e = new Error("The operation was aborted.");
              e.name = "AbortError";
              reject(e);
            }, { once: true });
          }
        });
      }
      const bodySize = rec.body && (typeof rec.body.size === "number" ? rec.body.size : rec.body.byteLength || rec.body.length || 0);
      const seed = (rec.body && rec.body._seedByte) || 0x41;
      const sha = computeServerHash(bodySize, seed);
      const rawName = decodeURIComponent(String((init.headers && init.headers["X-File-Name"]) || "upload.bin"));
      return {
        ok: true,
        status: 200,
        headers: new Headers({ "content-type": "application/json" }),
        json: async () => ({
          id: sha.slice(0, 16),
          path: "/tmp/att/" + sha.slice(0, 16) + "-" + rawName,
          name: rawName,
          size: bodySize,
          mime: String((init.headers && init.headers["Content-Type"]) || "application/octet-stream"),
          sha256: sha,
          kind: "file",
          estimatedTokens: 0,
        }),
      };
    }
    return {
      ok: true,
      status: 200,
      headers: new Headers({ "content-type": "application/json" }),
      json: async () => ({ globalRev: 1, drafts: {} }),
    };
  });

  // Measure 16 MiB client main-thread upload dispatch
  const file16M = createFakeFile({
    name: "recording-16m.mp4",
    type: "video/mp4",
    size: size16M,
    lastModified: 1734860000123,
    seedByte: 0x52,
  });

  const t0_16 = performance.now();
  await env.api.handleComposerFilesCaptured([file16M]);
  const complete16Ms = performance.now() - t0_16;
  const elapsed16Ms = attachmentPosts[0].dispatchedAt - t0_16;
  const stats16 = file16M.getArrayBufferStats();

  // Measure 100 MiB client main-thread upload dispatch
  const file100M = createFakeFile({
    name: "archive-100m.tar",
    type: "application/x-tar",
    size: size100M,
    lastModified: 1734860000456,
    seedByte: 0x63,
  });
  const t0_100 = performance.now();
  await env.api.handleComposerFilesCaptured([file100M]);
  const complete100Ms = performance.now() - t0_100;
  const elapsed100Ms = attachmentPosts[1].dispatchedAt - t0_100;
  const stats100 = file100M.getArrayBufferStats();

  const metrics = {
    upload16M_complete_ms: Number(complete16Ms.toFixed(3)),
    upload100M_complete_ms: Number(complete100Ms.toFixed(3)),
    upload16M_ms: Number(elapsed16Ms.toFixed(3)),
    upload16M_arrayBufferCalls: stats16.calls,
    upload16M_arrayBufferBytes: stats16.bytes,
    upload16M_streamedDirectly: Boolean(attachmentPosts[0] && attachmentPosts[0].body === file16M),
    upload100M_ms: Number(elapsed100Ms.toFixed(3)),
    upload100M_arrayBufferCalls: stats100.calls,
    upload100M_arrayBufferBytes: stats100.bytes,
    upload100M_streamedDirectly: Boolean(attachmentPosts[1] && attachmentPosts[1].body === file100M),
  };
  console.log("G08_METRICS=" + JSON.stringify(metrics));

  assert.strictEqual(stats16.calls, 0, "16 MiB file must NEVER call file.arrayBuffer() on main thread");
  assert.strictEqual(stats16.bytes, 0, "16 MiB file must copy 0 ArrayBuffer bytes on main thread");
  assert.strictEqual(attachmentPosts[0].body, file16M, "16 MiB file must be passed directly as fetch body");
  assert.ok(attachmentPosts[0].signal, "16 MiB upload must pass AbortController signal to fetch");
  assert.ok(elapsed16Ms < 5.0, "16 MiB client upload prep must be < 5ms, got " + elapsed16Ms);

  assert.strictEqual(stats100.calls, 0, "100 MiB file must NEVER call file.arrayBuffer() on main thread");
  assert.strictEqual(stats100.bytes, 0, "100 MiB file must copy 0 ArrayBuffer bytes on main thread");
  assert.strictEqual(attachmentPosts[1].body, file100M, "100 MiB file must be passed directly as fetch body");
  assert.ok(elapsed100Ms < 5.0, "100 MiB client upload prep must be < 5ms, got " + elapsed100Ms);

  // 1) In-flight coalescing on the exact same File object reference: two concurrent calls issue ONLY 1 POST (0 arrayBuffer calls)
  const postCountBeforeCoalesce = attachmentPosts.length;
  const [coalDesc1, coalDesc2] = await Promise.all([
    env.api.uploadFileAsAttachment(file16M),
    env.api.uploadFileAsAttachment(file16M),
  ]);
  assert.ok(coalDesc1 && coalDesc2 && coalDesc1.sha256 === computeServerHash(size16M, 0x52), "same File object coalescing must return valid descriptor");
  assert.strictEqual(coalDesc1.attachmentId, coalDesc2.attachmentId, "coalesced concurrent uploads must share attachmentId");
  assert.strictEqual(attachmentPosts.length - postCountBeforeCoalesce, 1, "concurrent uploadFileAsAttachment on the exact same File reference must issue ONLY 1 POST");
  assert.strictEqual(file16M.getArrayBufferStats().calls, 0, "same File reference coalescing must call arrayBuffer() 0 times");

  // 2) Distinct File object with identical (name + size + lastModified + type) MUST stream a real POST (0 arrayBuffer calls) for Gateway SHA-256 dedup
  const postCountBeforeSameMeta = attachmentPosts.length;
  const sameMetaFile = createFakeFile({
    name: "recording-16m.mp4",
    type: "video/mp4",
    size: size16M,
    lastModified: 1734860000123,
    seedByte: 0x52,
  });
  const quickStart = performance.now();
  const quickDesc = await env.api.uploadFileAsAttachment(sameMetaFile);
  const quickCompleteMs = performance.now() - quickStart;
  const quickMs = attachmentPosts[postCountBeforeSameMeta].dispatchedAt - quickStart;
  console.log("G08_SAME_META=" + JSON.stringify({ dispatch_ms: quickMs, complete_ms: quickCompleteMs }));
  assert.ok(quickDesc && quickDesc.sha256 === computeServerHash(size16M, 0x52), "distinct File object upload must return authoritative gateway SHA-256 descriptor");
  assert.strictEqual(attachmentPosts.length - postCountBeforeSameMeta, 1, "distinct File object with identical metadata MUST stream 1 real POST to Gateway");
  assert.strictEqual(attachmentPosts[attachmentPosts.length - 1].body, sameMetaFile, "distinct File object must stream directly as fetch body");
  assert.strictEqual(sameMetaFile.getArrayBufferStats().calls, 0, "distinct File object must call arrayBuffer() 0 times");
  assert.ok(quickMs < 5.0, "streaming POST dispatch must be < 5ms, got " + quickMs);

  // Server SHA-256 dedup: different filename & lastModified with IDENTICAL content deduplicates cleanly in scope
  const renamedSameContent = createFakeFile({
    name: "recording-16m-renamed.mp4",
    type: "video/mp4",
    size: size16M,
    lastModified: 1734869999999,
    seedByte: 0x52,
  });
  env.triggerDrop([renamedSameContent]);
  await new Promise((r) => setTimeout(r, 20));
  const scopeSt = env.api.getScopeState("conv:" + env.cid);
  assert.strictEqual(
    scopeSt.attachments.filter((a) => a.sha256 === computeServerHash(size16M, 0x52)).length,
    1,
    "identical-content file with different name must deduplicate by authoritative gateway sha256"
  );

  // AbortController cancellation: canceling an in-flight large upload immediately aborts fetch & releases reference without error banner
  holdNextUpload = true;
  let cancelableFile = createFakeFile({
    name: "cancel-me-80m.bin",
    type: "application/octet-stream",
    size: 80 * 1024 * 1024,
    lastModified: 1734870000001,
    seedByte: 0x77,
  });
  const inflightPromise = env.api.uploadFileAsAttachment(cancelableFile);
  await new Promise((r) => setImmediate(r));
  const activeIds = env.api.getActiveUploadIds();
  assert.strictEqual(activeIds.length, 1, "expected 1 active upload id while upload is in flight");
  const lastPost = attachmentPosts[attachmentPosts.length - 1];
  assert.strictEqual(lastPost.aborted, false);

  const canceledCount = env.api.cancelAllAttachmentUploads();
  assert.strictEqual(canceledCount, 1, "cancelAllAttachmentUploads must abort the active upload");
  assert.strictEqual(lastPost.aborted, true, "AbortSignal must fire immediately on cancel");
  const cancelResult = await inflightPromise;
  assert.strictEqual(cancelResult, null, "aborted upload must resolve to null cleanly");
  assert.strictEqual(env.api.getActiveUploadIds().length, 0, "active upload registry must release reference immediately after abort");
  const errBanner = env.elementsById.get("mgy-draft-upload-err");
  assert.ok(!errBanner || errBanner.style.display === "none", "user-initiated upload cancel must NOT display error banner");

  // Short draft text signature still uses synchronous sha256Hex intact
  assert.strictEqual(env.api.sha256TextPrefix("hello world").length, 32);

  console.log("G08_PASS");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	scriptPath := filepath.Join("desktop_drafts_sync.js")
	cmd := exec.Command(nodeBin, "-e", js, scriptPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("TestG08 failed: %v\nOutput:\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "G08_PASS") {
		t.Fatalf("expected G08_PASS in output, got:\n%s", string(out))
	}
	t.Logf("G08 output:\n%s", strings.TrimSpace(string(out)))
}

func TestM08_IOSThemeObserverRootOnlyAndFrameCoalescing(t *testing.T) {
	nodeBin := findNodeBinForReview05B(t)
	swiftPath := filepath.Join("..", "..", "ios", "Multigravity", "DesktopWorkbenchWebView.swift")

	js := `
const assert = require("node:assert");
const fs = require("node:fs");
const vm = require("node:vm");

const swiftSrc = fs.readFileSync(process.argv[1], "utf8");
const startMarker = 'private static let nativeBridgeScript: String = """';
const startIdx = swiftSrc.indexOf(startMarker);
assert.ok(startIdx >= 0, "Could not locate nativeBridgeScript in DesktopWorkbenchWebView.swift");
const afterStart = swiftSrc.indexOf("\n", startIdx) + 1;
const endIdx = swiftSrc.indexOf('\n    """', afterStart);
assert.ok(endIdx > afterStart, "Could not locate closing triple-quote of nativeBridgeScript");

// Un-indent 4 spaces and unescape Swift multi-line string literal escapes (\\ -> \, \" -> ", \(appMarketingVersion) -> 1.7.0)
const rawLines = swiftSrc.slice(afterStart, endIdx).split("\n").map((l) => l.startsWith("    ") ? l.slice(4) : l);
const bridgeJS = rawLines
  .join("\n")
  .replace(/\\\(appMarketingVersion\)/g, "1.7.0")
  .replace(/\\\\/g, "\\")
  .replace(/\\"/g, '"');

function runBridgeScenario({ readyState = "complete", hasInitialBody = true, search = "" } = {}) {
  const nativeMessages = [];
  const docListeners = new Map();
  const winListeners = new Map();
  const allObservers = [];
  const elementsById = new Map();
  let rafQueue = [];
  let computedStyleCalls = 0;

  function isDescendant(node, ancestor) {
    let cur = node ? node.parentElement : null;
    while (cur) {
      if (cur === ancestor) return true;
      cur = cur.parentElement;
    }
    return false;
  }

  function notifyMutation(record) {
    for (const obs of allObservers) {
      if (obs._disconnected) continue;
      for (const reg of obs._regs) {
        const opts = reg.options || {};
        const sameTarget = record.target === reg.target;
        const inTree = sameTarget || (Boolean(opts.subtree) && isDescendant(record.target, reg.target));
        if (!inTree) continue;
        if (record.type === "attributes") {
          if (!opts.attributes) continue;
          if (Array.isArray(opts.attributeFilter) && !opts.attributeFilter.includes(record.attributeName)) {
            continue;
          }
          obs._enqueue(record);
          break;
        } else if (record.type === "childList") {
          if (!opts.childList) continue;
          obs._enqueue(record);
          break;
        }
      }
    }
  }

  class SimMutationObserver {
    constructor(cb) {
      this._cb = cb;
      this._regs = [];
      this._queue = [];
      this._scheduled = false;
      this._disconnected = false;
      allObservers.push(this);
    }
    observe(target, options = {}) {
      this._disconnected = false;
      this._regs.push({ target, options });
    }
    disconnect() {
      this._disconnected = true;
      this._regs = [];
      this._queue = [];
    }
    _enqueue(rec) {
      this._queue.push(rec);
      if (!this._scheduled) {
        this._scheduled = true;
        queueMicrotask(() => {
          this._scheduled = false;
          if (this._disconnected || this._queue.length === 0) return;
          const batch = this._queue.splice(0, this._queue.length);
          this._cb(batch, this);
        });
      }
    }
  }

  function createNode(tag, parent = null) {
    const attrs = new Map();
    const classes = new Set();
    let bgColor = "";
    const node = {
      tagName: String(tag || "DIV").toUpperCase(),
      nodeType: 1,
      parentElement: parent,
      children: [],
      disabled: false,
      value: "",
      _bgColor: "",
      style: {
        set cssText(v) {
          attrs.set("style", String(v));
          notifyMutation({ type: "attributes", target: node, attributeName: "style" });
        },
        get cssText() {
          return attrs.get("style") || "";
        },
      },
      get className() {
        return Array.from(classes).join(" ");
      },
      set className(v) {
        classes.clear();
        String(v || "").split(/\s+/).filter(Boolean).forEach((c) => classes.add(c));
        attrs.set("class", node.className);
        notifyMutation({ type: "attributes", target: node, attributeName: "class" });
      },
      classList: {
        add(...cs) {
          cs.forEach((c) => classes.add(c));
          attrs.set("class", node.className);
          notifyMutation({ type: "attributes", target: node, attributeName: "class" });
        },
        remove(...cs) {
          cs.forEach((c) => classes.delete(c));
          attrs.set("class", node.className);
          notifyMutation({ type: "attributes", target: node, attributeName: "class" });
        },
        contains(c) {
          return classes.has(c);
        },
      },
      setAttribute(name, val) {
        const k = String(name);
        const v = String(val);
        attrs.set(k, v);
        if (k === "id") {
          elementsById.set(v, node);
        }
        if (k === "class") {
          classes.clear();
          v.split(/\s+/).filter(Boolean).forEach((c) => classes.add(c));
        }
        notifyMutation({ type: "attributes", target: node, attributeName: k });
      },
      getAttribute(name) {
        const k = String(name);
        return attrs.has(k) ? attrs.get(k) : null;
      },
      appendChild(child) {
        child.parentElement = node;
        node.children.push(child);
        notifyMutation({ type: "childList", target: node, addedNodes: [child], removedNodes: [] });
        return child;
      },
      setComputedBg(rgb) {
        bgColor = rgb;
      },
      _getComputedBg() {
        return bgColor;
      },
    };
    if (parent) {
      parent.children.push(node);
    }
    return node;
  }

  const rootEl = createNode("html", null);
  rootEl.setComputedBg("rgb(250, 250, 250)");
  let bodyEl = null;
  if (hasInitialBody) {
    bodyEl = createNode("body", rootEl);
    bodyEl.setComputedBg("rgb(250, 250, 250)");
  }

  let mqDark = false;
  const mqListeners = [];

  const sandbox = {
    console,
    URLSearchParams,
    Promise,
    setTimeout,
    clearTimeout,
    queueMicrotask,
    MutationObserver: SimMutationObserver,
    requestAnimationFrame(fn) {
      rafQueue.push(fn);
      return rafQueue.length;
    },
    getComputedStyle(el) {
      computedStyleCalls++;
      return {
        backgroundColor: (el && typeof el._getComputedBg === "function" && el._getComputedBg()) || "rgba(0, 0, 0, 0)",
      };
    },
    matchMedia() {
      return {
        get matches() { return mqDark; },
        addEventListener(ev, fn) { if (ev === "change") mqListeners.push(fn); },
      };
    },
    webkit: {
      messageHandlers: {
        agyNative: {
          postMessage(msg) { nativeMessages.push(msg); },
        },
      },
    },
    location: {
      pathname: "/",
      search,
      hash: "",
    },
    history: {
      state: null,
      replaceState(_st, _title, nextUrl) {
        const q = String(nextUrl).indexOf("?");
        sandbox.location.search = q >= 0 ? String(nextUrl).slice(q) : "";
      },
    },
    fetch: async () => ({ status: 200, ok: true }),
    document: {
      readyState,
      documentElement: rootEl,
      get body() { return bodyEl; },
      getElementById(id) { return elementsById.get(id) || null; },
      addEventListener(ev, fn) {
        if (!docListeners.has(ev)) docListeners.set(ev, []);
        docListeners.get(ev).push(fn);
      },
    },
    addEventListener(ev, fn) {
      if (!winListeners.has(ev)) winListeners.set(ev, []);
      winListeners.get(ev).push(fn);
    },
  };
  sandbox.window = sandbox;
  vm.runInNewContext(bridgeJS, sandbox);

  async function flushMicrotasksAndFrame() {
    await new Promise((r) => setImmediate(r));
    while (rafQueue.length > 0) {
      const batch = rafQueue.splice(0, rafQueue.length);
      for (const fn of batch) fn(16.67);
      await new Promise((r) => setImmediate(r));
    }
  }

  return {
    sandbox,
    rootEl,
    getBody: () => bodyEl,
    mountBody() {
      if (!bodyEl) {
        bodyEl = createNode("body", rootEl);
        bodyEl.setComputedBg("rgb(250, 250, 250)");
      }
      return bodyEl;
    },
    createNode,
    nativeMessages,
    allObservers,
    getComputedStyleCalls: () => computedStyleCalls,
    flushMicrotasksAndFrame,
    fireDOMContentLoaded() {
      sandbox.document.readyState = "interactive";
      for (const fn of (docListeners.get("DOMContentLoaded") || [])) fn();
    },
  };
}

(async () => {
  // 1. Primary benchmark: 1,000 child DOM class/style streaming mutation batches
  const env1 = runBridgeScenario({ readyState: "complete", hasInitialBody: true });
  const initialCalls = env1.getComputedStyleCalls();
  assert.strictEqual(initialCalls, 1, "expected 1 initial getComputedStyle on boot, got " + initialCalls);

  const chatContainer = env1.createNode("div", env1.getBody());
  const streamingMsg = env1.createNode("div", chatContainer);
  const codeBlock = env1.createNode("pre", streamingMsg);

  for (let i = 0; i < 1000; i++) {
    streamingMsg.setAttribute("class", "prose-chunk token-" + i);
    codeBlock.setAttribute("style", "opacity: 1; max-height: " + (100 + i) + "px;");
    await env1.flushMicrotasksAndFrame();
  }
  const afterChildBatchesCalls = env1.getComputedStyleCalls();

  // 2. Two real root dark/light theme transitions (each mutating multiple root/body attributes in the same frame!)
  // Frame 1: switch to dark (3 simultaneous attribute mutations on body + html -> must coalesce into 1 getComputedStyle!)
  env1.getBody().setComputedBg("rgb(19, 28, 46)");
  env1.getBody().classList.add("theme-dark");
  env1.rootEl.setAttribute("data-theme", "dark");
  env1.rootEl.setAttribute("style", "color-scheme: dark;");
  await env1.flushMicrotasksAndFrame();
  const afterDarkSwitchCalls = env1.getComputedStyleCalls();

  // Frame 2: switch back to light (3 simultaneous attribute mutations -> coalesced into 1 getComputedStyle!)
  env1.getBody().setComputedBg("rgb(250, 250, 250)");
  env1.getBody().classList.remove("theme-dark");
  env1.getBody().classList.add("theme-light");
  env1.rootEl.setAttribute("data-mgy-theme", "light");
  await env1.flushMicrotasksAndFrame();
  const afterTwoThemeSwitchesCalls = env1.getComputedStyleCalls();

  const metrics = {
    initial_getComputedStyle: initialCalls,
    after_1000_child_batches_getComputedStyle: afterChildBatchesCalls,
    extra_calls_during_1000_child_batches: afterChildBatchesCalls - initialCalls,
    after_2_root_theme_switches_getComputedStyle: afterTwoThemeSwitchesCalls,
    theme_messages: env1.nativeMessages.filter((m) => m.type === "theme"),
  };
  console.log("M08_METRICS=" + JSON.stringify(metrics));

  // Verify no attribute MutationObserver uses subtree: true!
  for (const obs of env1.allObservers) {
    for (const reg of obs._regs) {
      if (reg.options && reg.options.attributes) {
        assert.strictEqual(Boolean(reg.options.subtree), false, "Theme attribute MutationObserver MUST use subtree: false");
      }
    }
  }

  assert.strictEqual(
    afterChildBatchesCalls,
    1,
    "1,000 child class/style batches must trigger 0 extra getComputedStyle calls (expected total 1, got " + afterChildBatchesCalls + ")"
  );
  assert.strictEqual(
    afterDarkSwitchCalls,
    2,
    "3 same-frame root/body dark theme attribute mutations must coalesce into 1 reportTheme() call (expected total 2, got " + afterDarkSwitchCalls + ")"
  );
  assert.strictEqual(
    afterTwoThemeSwitchesCalls,
    3,
    "1,000 child batches + 2 real root theme switches must total 3 getComputedStyle calls, got " + afterTwoThemeSwitchesCalls
  );

  const themeMsgs = env1.nativeMessages.filter((m) => m.type === "theme");
  assert.strictEqual(themeMsgs.length, 3, "expected initial light + dark + light theme native messages");
  assert.strictEqual(themeMsgs[0].isDark, false);
  assert.strictEqual(themeMsgs[1].isDark, true);
  assert.strictEqual(themeMsgs[2].isDark, false);

  // 3. Delayed body mount (atDocumentStart when document.body is initially null until DOMContentLoaded)
  const envDelayed = runBridgeScenario({ readyState: "loading", hasInitialBody: false });
  const mountedBody = envDelayed.mountBody();
  envDelayed.fireDOMContentLoaded();
  await envDelayed.flushMicrotasksAndFrame();
  mountedBody.setComputedBg("rgb(19, 28, 46)");
  mountedBody.setAttribute("data-agy-theme", "dark");
  await envDelayed.flushMicrotasksAndFrame();
  const delayedThemes = envDelayed.nativeMessages.filter((m) => m.type === "theme");
  assert.ok(delayedThemes.some((m) => m.isDark === true), "DOMContentLoaded body observer must detect body theme change");

  console.log("M08_PASS");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command(nodeBin, "-e", js, swiftPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("TestM08 failed: %v\nOutput:\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "M08_PASS") {
		t.Fatalf("expected M08_PASS in output, got:\n%s", string(out))
	}
	t.Logf("M08 output:\n%s", strings.TrimSpace(string(out)))
}
