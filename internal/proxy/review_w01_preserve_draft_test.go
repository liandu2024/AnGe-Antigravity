package proxy

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"
)

func makeTinyValidPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func readServerDraftSnapshot(scopeKey string) (RoamingDraft, bool) {
	draftsMu.Lock()
	defer draftsMu.Unlock()
	ensureDraftsLoadedLocked()
	d, ok := draftsStore[scopeKey]
	if !ok || d == nil {
		return RoamingDraft{}, false
	}
	return *cloneDraft(d), true
}

func TestW01_SendUserCascadeMessagePreserveDraftHeader(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// 1. Upload a real PNG attachment into Inbox
	pngBytes := makeTinyValidPNG(t)
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(pngBytes))
	upReq.Header.Set("X-File-Name", url.PathEscape("draft-shot.png"))
	upReq.Header.Set("Content-Type", "image/png")
	upRec := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("HandleAttachmentUpload status = %d, body = %s", upRec.Code, upRec.Body.String())
	}
	var uploaded Attachment
	if err := json.Unmarshal(upRec.Body.Bytes(), &uploaded); err != nil || uploaded.ID == "" {
		t.Fatalf("decode uploaded attachment: %v body=%s", err, upRec.Body.String())
	}

	// 2. Save roaming draft (text + image attachment) for conv:cid-w01
	const cid = "cid-w01"
	const scopeKey = "conv:" + cid
	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scopeKey,
		"baseRev":     0,
		"deviceId":    "desk-w01",
		"writerId":    "writer-w01",
		"deviceLabel": "Desktop Web",
		"text":        "unsent prompt before compact",
		"attachments": []map[string]any{
			{
				"attachmentId": uploaded.ID,
				"kind":         "image",
				"filename":     "draft-shot.png",
				"mimeType":     "image/png",
				"sizeBytes":    len(pngBytes),
				"sha256":       uploaded.SHA256,
			},
		},
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}
	initialDraft, ok := readServerDraftSnapshot(scopeKey)
	if !ok || initialDraft.Rev != 1 || initialDraft.Deleted {
		t.Fatalf("unexpected initial draft: ok=%v draft=%+v", ok, initialDraft)
	}

	var upstreamStatus int
	var lastUpstreamHeader http.Header
	var lastUpstreamBody map[string]any
	mockUpstreamRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastUpstreamHeader = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		lastUpstreamBody = nil
		_ = json.Unmarshal(raw, &lastUpstreamBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(upstreamStatus)
		if upstreamStatus >= 200 && upstreamStatus < 300 {
			_, _ = w.Write([]byte(`{}`))
		} else {
			_, _ = w.Write([]byte(`{"error":"upstream failed"}`))
		}
	})

	// Case A: Tool-triggered /compact WITH X-Mgy-Preserve-Draft: 1 and upstream 200 OK
	upstreamStatus = http.StatusOK
	compactReq1 := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-w01","items":[{"text":"/compact"}]}`),
	)
	compactReq1.Header.Set("Content-Type", "application/json")
	compactReq1.Header.Set("X-Mgy-Preserve-Draft", "1")
	compactRec1 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(
		compactRec1,
		compactReq1,
		mockUpstreamRP,
		"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		44444,
		"csrf-tok",
	)
	if compactRec1.Code != http.StatusOK {
		t.Fatalf("compact 200 status = %d body = %s", compactRec1.Code, compactRec1.Body.String())
	}
	if got := lastUpstreamHeader.Get("X-Mgy-Preserve-Draft"); got != "" {
		t.Errorf("upstream request MUST strip X-Mgy-Preserve-Draft header, got %q", got)
	}
	if _, hasMedia := lastUpstreamBody["media"]; hasMedia {
		t.Errorf("preserve-draft request must not attach draft media, got %+v", lastUpstreamBody["media"])
	}
	after200, ok := readServerDraftSnapshot(scopeKey)
	if !ok || after200.Deleted || after200.Rev != 1 || after200.Text != "unsent prompt before compact" || len(after200.Attachments) != 1 {
		t.Fatalf("after 200 preserve-draft send, expected intact rev=1 draft with 1 attachment, got ok=%v draft=%+v", ok, after200)
	}

	// Case B: Tool-triggered synthetic command WITH X-Mgy-Preserve-Draft: 1 and upstream 500 Internal Server Error
	upstreamStatus = http.StatusInternalServerError
	compactReq2 := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-w01","items":[{"text":"/compact now"}]}`),
	)
	compactReq2.Header.Set("Content-Type", "application/json")
	compactReq2.Header.Set("X-Mgy-Preserve-Draft", "1")
	compactRec2 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(
		compactRec2,
		compactReq2,
		mockUpstreamRP,
		"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		44444,
		"csrf-tok",
	)
	if compactRec2.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from upstream failure, got %d", compactRec2.Code)
	}
	if got := lastUpstreamHeader.Get("X-Mgy-Preserve-Draft"); got != "" {
		t.Errorf("upstream 500 request MUST strip X-Mgy-Preserve-Draft header, got %q", got)
	}
	after500, ok := readServerDraftSnapshot(scopeKey)
	if !ok || after500.Deleted || after500.Rev != 1 || after500.Text != "unsent prompt before compact" || len(after500.Attachments) != 1 {
		t.Fatalf("after 500 preserve-draft send, expected intact rev=1 draft with 1 attachment, got ok=%v draft=%+v", ok, after500)
	}

	// Case C: Normal user send WITHOUT X-Mgy-Preserve-Draft -> attaches PNG media & marks draft sent ONCE (rev 1 -> 2)
	upstreamStatus = http.StatusOK
	normalPayload, _ := json.Marshal(map[string]any{
		"cascadeId": cid,
		"items":     []map[string]any{{"text": "unsent prompt before compact"}},
		"attachments": []map[string]any{
			{"id": uploaded.ID},
		},
	})
	normalReq := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		bytes.NewReader(normalPayload),
	)
	normalReq.Header.Set("Content-Type", "application/json")
	normalReq.Header.Set(HeaderMgyDraftBaseRev, "1")
	normalReq.Header.Set(HeaderMgyDraftOriginWriter, "writer-w01")
	normalReq.Header.Set("Connect-Protocol-Version", "1")
	normalRec := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(
		normalRec,
		normalReq,
		mockUpstreamRP,
		"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		44444,
		"csrf-tok",
	)
	if normalRec.Code != http.StatusOK {
		t.Fatalf("normal send status = %d body = %s", normalRec.Code, normalRec.Body.String())
	}
	mediaSlice, _ := lastUpstreamBody["media"].([]any)
	if len(mediaSlice) != 1 {
		t.Fatalf("expected normal send to attach 1 staged media item, got %+v", lastUpstreamBody["media"])
	}
	afterNormal, ok := readServerDraftSnapshot(scopeKey)
	if !ok || !afterNormal.Deleted || afterNormal.DeletedReason != "sent" {
		t.Fatalf("expected normal send to mark draft sent, got ok=%v draft=%+v", ok, afterNormal)
	}
	if afterNormal.Rev != 2 {
		t.Fatalf("expected normal send to mark draft sent ONCE (rev 1 -> 2), got rev=%d", afterNormal.Rev)
	}
}

func TestW01_DesktopPowerToolsCompactPreservesDraftsAndPendingSyncInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	js := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const draftsSrc = fs.readFileSync("desktop_drafts_sync.js", "utf8");
const toolsSrc = fs.readFileSync("desktop_power_tools.js", "utf8");
const startSend = toolsSrc.indexOf("async function sendCascadeDirectText(");
const stopSend = toolsSrc.indexOf("function fillComposerText(", startSend);
assert.ok(startSend > 0 && stopSend > startSend, "locate sendCascadeDirectText");
const directSendFnSrc = toolsSrc.slice(startSend, stopSend);

function makeEnv(sendStatusFn) {
  const storageMap = new Map();
  const sessionMap = new Map();
  const sendCalls = [];
  const putCalls = [];
  const deleteCalls = [];
  const timers = new Map();
  let nextTimerId = 1;

  class MockStorage {
    constructor(m) { this._m = m; }
    getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }
    setItem(k, v) { this._m.set(k, String(v)); }
    removeItem(k) { this._m.delete(k); }
  }

  const fakeEditable = {
    nodeType: 1,
    tagName: "TEXTAREA",
    value: "",
    contains: () => false,
    focus() {},
    blur() {},
    dispatchEvent() {},
  };

  const fakeComposer = {
    nodeType: 1,
    isConnected: true,
    parentElement: null,
    querySelector: (sel) => (sel.includes("textarea") ? fakeEditable : null),
    querySelectorAll: () => [],
    contains: (el) => el === fakeEditable,
  };

  const fakeBody = {
    nodeType: 1,
    appendChild() {},
    insertBefore() {},
    querySelector: () => null,
    querySelectorAll: () => [],
    classList: { contains: () => false, add() {}, remove() {} },
    getAttribute: () => null,
    contains: () => false,
    dataset: {},
    style: {},
  };
  fakeComposer.parentElement = fakeBody;

  const cid = "12121212-3434-4567-89ab-cdef01234567";
  const sandbox = {
    console,
    AbortController,
    Headers,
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
    WeakSet,
    Date,
    Math,
    JSON,
    crypto: { randomUUID: () => "11111111-2222-4333-8444-555555555555" },
    Storage: MockStorage,
    StorageEvent: class { constructor(t, init) { Object.assign(this, { type: t }, init || {}); } },
    CustomEvent: function(type, init) { return { type, detail: init && init.detail }; },
    Event: function(type) { return { type }; },
    MutationObserver: class { observe() {} disconnect() {} },
    WebSocket: class { constructor() { this.readyState = 1; } send() {} close() {} },
    setTimeout(fn, ms) {
      const id = nextTimerId++;
      timers.set(id, { fn, ms });
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (fn) => fn(),
    queueMicrotask,
    localStorage: new MockStorage(storageMap),
    sessionStorage: new MockStorage(sessionMap),
    navigator: { userAgent: "Mozilla/5.0" },
    location: { pathname: "/c/" + cid, search: "", protocol: "https:", host: "local-gw" },
    history: { pushState() {}, replaceState() {} },
    fetch: async (input, init) => {
      const url = typeof input === "string" ? input : String((input && input.url) || "");
      const method = String((init && init.method) || "GET").toUpperCase();
      if (method === "POST" && url.includes("/SendUserCascadeMessage")) {
        const hdrs = new Headers((init && init.headers) || undefined);
        const bodyObj = JSON.parse(String((init && init.body) || "{}"));
        sendCalls.push({
          url,
          preserveHeader: hdrs.get("x-mgy-preserve-draft") || "",
          body: bodyObj,
        });
        const stCode = sendStatusFn(sendCalls.length, bodyObj, hdrs);
        return {
          ok: stCode >= 200 && stCode < 300,
          status: stCode,
          headers: new Headers(
            stCode >= 200 && stCode < 300
              ? { "content-type": "application/json", "x-mgy-send-status": "accepted" }
              : { "content-type": "application/json" }
          ),
          json: async () => ({}),
        };
      }
      if (method === "PUT" && url.includes("/gateway/drafts")) {
        const parsed = JSON.parse(String((init && init.body) || "{}"));
        putCalls.push({ parsed, signal: init && init.signal });
        return {
          ok: true,
          status: 200,
          headers: new Headers({ "content-type": "application/json" }),
          json: async () => ({
            status: "ok",
            globalRev: 10 + putCalls.length,
            draft: {
              scopeKey: parsed.scopeKey,
              rev: (parsed.baseRev || 0) + 1,
              globalRev: 10 + putCalls.length,
              text: parsed.text || "",
              attachments: parsed.attachments || [],
              deleted: false,
              updatedByDeviceId: parsed.deviceId,
              updatedAtMs: Date.now(),
            },
          }),
        };
      }
      if (method === "DELETE" && url.includes("/gateway/drafts")) {
        deleteCalls.push(url);
      }
      return {
        ok: true,
        status: 200,
        headers: new Headers({ "content-type": "application/json" }),
        json: async () => ({ globalRev: 1, drafts: {} }),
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
      getElementById: (id) => (id === "antigravity.agentSidePanelInputBox" ? fakeComposer : null),
      createElement: () => ({
        id: "",
        style: {},
        dataset: {},
        classList: { add() {}, remove() {}, toggle() {} },
        setAttribute() {},
        getAttribute: () => null,
        appendChild() {},
        insertBefore() {},
        addEventListener() {},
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
  vm.runInNewContext(draftsSrc + "\n" + directSendFnSrc + "\nwindow.__directSend = sendCascadeDirectText;", sandbox);
  return { sandbox, api: sandbox.__MGY_DESKTOP_DRAFTS__, cid, sendCalls, putCalls, deleteCalls, timers };
}

(async () => {
  let nextStatus = 200;
  const env = makeEnv(() => nextStatus);
  for (const [id, entry] of Array.from(env.timers.entries())) {
    if (entry.ms < 100) {
      env.timers.delete(id);
      entry.fn();
    }
  }
  for (let i = 0; i < 12; i++) {
    await Promise.resolve();
  }
  const sk = "conv:" + env.cid;

  // Seed draft with unsent text + image attachment AND schedule a pending debounce push timer
  env.api.applyRemoteDraft({
    scopeKey: sk,
    rev: 2,
    text: "initial draft",
    attachments: [{
      attachmentId: "0123456789abcdef",
      kind: "image",
      filename: "unsent.png",
      mimeType: "image/png",
      sha256: "a".repeat(64),
    }],
    updatedAtMs: Date.now() - 1000,
  });
  const timersBeforeEdit = new Set(env.timers.keys());
  env.sandbox.document.getElementById("antigravity.agentSidePanelInputBox").querySelector("textarea").value = "unsent draft with pending timer";
  env.api.onLiveComposerEdited({ text: "unsent draft with pending timer", userInitiated: true });
  const stBefore = env.api.getScopeState(sk);
  assert.equal(stBefore.dirty, true, "draft must be dirty with pending push timer");
  let pushTimerId = null;
  for (const [id, entry] of env.timers.entries()) {
    if (!timersBeforeEdit.has(id) && entry.ms >= 400 && entry.ms <= 2000) {
      pushTimerId = id;
      break;
    }
  }
  assert.ok(pushTimerId !== null, "expected pending debounce push timer");

  // 1. Click "压缩上下文" -> sendCascadeDirectText(cid, "/compact") with HTTP 200
  nextStatus = 200;
  const ok200 = await env.sandbox.__directSend(env.cid, "/compact");
  assert.equal(ok200, true);
  assert.equal(env.sendCalls.length, 1);
  assert.equal(env.sendCalls[0].preserveHeader, "1", "sendCascadeDirectText must set X-Mgy-Preserve-Draft: 1");
  assert.deepEqual(env.sendCalls[0].body, {
    cascadeId: env.cid,
    items: [{ text: "/compact" }],
  }, "compact JSON body must NOT include attachments or extra unknown keys");
  assert.equal(env.timers.has(pushTimerId), true, "pending draft sync timer must NOT be canceled by sendCascadeDirectText");
  const stAfter200 = env.api.getScopeState(sk);
  assert.equal(stAfter200.deleted, false, "draft must NOT be marked deleted after /compact 200");
  assert.equal(stAfter200.text, "unsent draft with pending timer", "draft text must remain untouched");
  assert.equal(stAfter200.attachments.length, 1, "draft image attachment must remain untouched");

  // 2. Click "压缩上下文" -> sendCascadeDirectText(cid, "/compact") with HTTP 500 failure
  nextStatus = 500;
  const ok500 = await env.sandbox.__directSend(env.cid, "/compact");
  assert.equal(ok500, false);
  assert.equal(env.sendCalls.length, 2);
  assert.equal(env.sendCalls[1].preserveHeader, "1");
  assert.deepEqual(env.sendCalls[1].body, {
    cascadeId: env.cid,
    items: [{ text: "/compact" }],
  });
  assert.equal(env.timers.has(pushTimerId), true, "pending draft sync timer must survive /compact 500");
  const stAfter500 = env.api.getScopeState(sk);
  assert.equal(stAfter500.deleted, false);
  assert.equal(stAfter500.text, "unsent draft with pending timer");
  assert.equal(stAfter500.attachments.length, 1);

  // Fire specifically the pending debounce push timer -> confirms pending PUT still syncs cleanly!
  const pushEntry = env.timers.get(pushTimerId);
  assert.ok(pushEntry, "pending debounce push timer must still exist");
  env.timers.delete(pushTimerId);
  pushEntry.fn();
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(env.putCalls.length, 1, "pending draft sync timer must still flush PUT to /gateway/drafts");
  assert.equal(env.putCalls[0].parsed.text, "unsent draft with pending timer");
  assert.equal(env.putCalls[0].parsed.attachments.length, 1);

  // 3. Normal user send WITHOUT X-Mgy-Preserve-Draft (even if user manually sends "/compact" or normal text)
  nextStatus = 200;
  const normalRes = await env.sandbox.fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ cascadeId: env.cid, items: [{ text: "unsent draft with pending timer" }] }),
  });
  assert.equal(normalRes.ok, true);
  assert.equal(env.sendCalls.length, 3);
  assert.equal(env.sendCalls[2].preserveHeader, "");
  assert.deepEqual(env.sendCalls[2].body.attachments, [{ id: "0123456789abcdef" }], "normal send must attach roaming draft attachment");
  const stAfterNormal = env.api.getScopeState(sk);
  assert.equal(stAfterNormal.deleted, true, "normal send must clear local draft");
  assert.equal(stAfterNormal.deletedReason, "sent");
  assert.equal(stAfterNormal.text, "");
  assert.equal(stAfterNormal.attachments.length, 0);

  process.stdout.write("OK");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("W01 JS regression test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", string(out))
	}
}
