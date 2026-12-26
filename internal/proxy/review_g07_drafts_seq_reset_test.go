package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type g07DraftPutResp struct {
	Status      string        `json:"status"`
	Error       string        `json:"error"`
	GlobalRev   uint64        `json:"globalRev"`
	Draft       *RoamingDraft `json:"draft"`
	ServerDraft *RoamingDraft `json:"serverDraft"`
}

func decodeG07DraftResp(t *testing.T, rec *httptest.ResponseRecorder) g07DraftPutResp {
	t.Helper()
	var out g07DraftPutResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response (status=%d): %v\nbody=%s", rec.Code, err, rec.Body.String())
	}
	return out
}

func TestG07_DraftsClientSeqResetMultiTabConflictAndTombstoneGuard(t *testing.T) {
	t.Run("reproduce_py_client_seq_reset_with_current_base_rev_must_apply", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		var rev uint64
		texts := []string{"before", "after"}
		seqs := []int{12, 1}
		for i, seq := range seqs {
			rec := doDraftPut(t, p, map[string]any{
				"scopeKey":          "conv:review",
				"deviceId":          "desk-example",
				"text":              texts[i],
				"clientSeq":         seq,
				"baseRev":           rev,
				"clientUpdatedAtMs": int64(1800000000000 + i),
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("step %d (seq=%d) status = %d, want 200; body=%s", i, seq, rec.Code, rec.Body.String())
			}
			resp := decodeG07DraftResp(t, rec)
			if resp.Status != "ok" {
				t.Fatalf("step %d (seq=%d) resp.Status = %q, want \"ok\"; body=%s", i, seq, resp.Status, rec.Body.String())
			}
			if resp.Draft == nil {
				t.Fatalf("step %d (seq=%d) nil draft in response", i, seq)
			}
			wantRev := uint64(i + 1)
			if resp.Draft.Rev != wantRev || resp.Draft.Text != texts[i] {
				t.Fatalf("G07: step %d (seq=%d, baseRev=%d) got rev=%d text=%q, want rev=%d text=%q",
					i, seq, rev, resp.Draft.Rev, resp.Draft.Text, wantRev, texts[i])
			}
			rev = resp.Draft.Rev
		}

		stored, ok := readServerDraftSnapshot("conv:review")
		if !ok || stored.Rev != 2 || stored.Text != "after" {
			t.Fatalf("G07: stored draft mismatch: ok=%v rev=%d text=%q", ok, stored.Rev, stored.Text)
		}
	})

	t.Run("same_writer_out_of_order_stale_put_returns_stale_ignored_without_overwriting", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)

		r1 := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-seq",
			"deviceId":          "desk-g07",
			"writerId":          "w-session-1",
			"text":              "latest-v1",
			"clientSeq":         2,
			"baseRev":           0,
			"clientUpdatedAtMs": int64(1800000001002),
		})
		if r1.Code != http.StatusOK {
			t.Fatalf("PUT v1 status = %d body=%s", r1.Code, r1.Body.String())
		}
		d1 := decodeG07DraftResp(t, r1)
		if d1.Draft == nil || d1.Draft.Rev != 1 {
			t.Fatalf("expected rev=1, got %+v", d1.Draft)
		}

		r2 := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-seq",
			"deviceId":          "desk-g07",
			"writerId":          "w-session-1",
			"text":              "latest-v2",
			"clientSeq":         3,
			"baseRev":           1,
			"clientUpdatedAtMs": int64(1800000001003),
		})
		if r2.Code != http.StatusOK {
			t.Fatalf("PUT v2 status = %d body=%s", r2.Code, r2.Body.String())
		}
		d2 := decodeG07DraftResp(t, r2)
		if d2.Draft == nil || d2.Draft.Rev != 2 || d2.Draft.Text != "latest-v2" {
			t.Fatalf("expected rev=2 latest-v2, got %+v", d2.Draft)
		}

		// Late out-of-order network arrival from the SAME writer session with older baseRev=0 and seq=1:
		// must NOT overwrite rev=2, and must report status="stale_ignored" (not pretend "ok"!).
		rStale := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-seq",
			"deviceId":          "desk-g07",
			"writerId":          "w-session-1",
			"text":              "stale-v0",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": int64(1800000001001),
		})
		if rStale.Code != http.StatusOK {
			t.Fatalf("stale PUT status = %d, want 200; body=%s", rStale.Code, rStale.Body.String())
		}
		dStale := decodeG07DraftResp(t, rStale)
		if dStale.Status != "stale_ignored" {
			t.Fatalf("G07: expected non-idempotent stale out-of-order PUT to return status=\"stale_ignored\", got %q", dStale.Status)
		}
		if dStale.Draft == nil || dStale.Draft.Rev != 2 || dStale.Draft.Text != "latest-v2" {
			t.Fatalf("G07: stale PUT corrupted server draft: %+v", dStale.Draft)
		}

		// Idempotent retry carrying identical text ("latest-v2") with older seq/baseRev returns status="ok".
		rIdem := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-seq",
			"deviceId":          "desk-g07",
			"writerId":          "w-session-1",
			"text":              "latest-v2",
			"clientSeq":         2,
			"baseRev":           1,
			"clientUpdatedAtMs": int64(1800000001002),
		})
		if rIdem.Code != http.StatusOK {
			t.Fatalf("idempotent PUT status = %d", rIdem.Code)
		}
		dIdem := decodeG07DraftResp(t, rIdem)
		if dIdem.Status != "ok" || dIdem.Draft == nil || dIdem.Draft.Rev != 2 {
			t.Fatalf("G07: expected idempotent retry to return status=\"ok\" rev=2, got status=%q draft=%+v", dIdem.Status, dIdem.Draft)
		}
	})

	t.Run("multi_tab_same_device_different_writer_concurrent_divergent_write_conflicts", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)

		// Tab A writes rev=1 with clientSeq=5
		rTabA := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-multitab",
			"deviceId":          "desk-shared-browser",
			"writerId":          "w-tab-a",
			"text":              "draft written in tab A",
			"clientSeq":         5,
			"baseRev":           0,
			"clientUpdatedAtMs": int64(1800000002010),
		})
		if rTabA.Code != http.StatusOK {
			t.Fatalf("Tab A PUT status = %d body=%s", rTabA.Code, rTabA.Body.String())
		}

		// Tab B (same deviceId, different writerId, clientSeq=1, stale baseRev=0) writes divergent text:
		// MUST NOT be silently swallowed by clientSeq=1 < 5 and MUST NOT blindly clobber Tab A; must return 409 Conflict!
		rTabBConflict := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-multitab",
			"deviceId":          "desk-shared-browser",
			"writerId":          "w-tab-b",
			"text":              "completely different draft in tab B",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": int64(1800000002005),
		})
		if rTabBConflict.Code != http.StatusConflict {
			t.Fatalf("G07: expected Tab B concurrent divergent write with baseRev=0 < 1 to return 409 Conflict, got %d body=%s",
				rTabBConflict.Code, rTabBConflict.Body.String())
		}
		dConflict := decodeG07DraftResp(t, rTabBConflict)
		if dConflict.Status != "conflict" || dConflict.ServerDraft == nil || dConflict.ServerDraft.Rev != 1 || dConflict.ServerDraft.Text != "draft written in tab A" {
			t.Fatalf("G07: unexpected 409 payload: %+v", dConflict)
		}

		// Once Tab B aligns baseRev=1 (even with clientSeq=2 < 5!), its edit applies cleanly as rev=2.
		rTabBAligned := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-multitab",
			"deviceId":          "desk-shared-browser",
			"writerId":          "w-tab-b",
			"text":              "merged draft after aligning baseRev=1",
			"clientSeq":         2,
			"baseRev":           1,
			"clientUpdatedAtMs": int64(1800000002020),
		})
		if rTabBAligned.Code != http.StatusOK {
			t.Fatalf("G07: expected aligned Tab B PUT (baseRev=1, seq=2) to succeed with 200, got %d body=%s",
				rTabBAligned.Code, rTabBAligned.Body.String())
		}
		dAligned := decodeG07DraftResp(t, rTabBAligned)
		if dAligned.Status != "ok" || dAligned.Draft == nil || dAligned.Draft.Rev != 2 || dAligned.Draft.Text != "merged draft after aligning baseRev=1" {
			t.Fatalf("G07: aligned Tab B PUT did not update draft: status=%q draft=%+v", dAligned.Status, dAligned.Draft)
		}
	})

	t.Run("sent_tombstone_blocks_delayed_put_but_allows_fresh_post_reload_edit_on_tombstone_rev", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		nowMs := time.Now().UnixMilli()

		rInit := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-sent",
			"deviceId":          "desk-sent",
			"writerId":          "w-before-reload",
			"text":              "prompt that was just submitted",
			"clientSeq":         8,
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 400,
		})
		if rInit.Code != http.StatusOK {
			t.Fatalf("initial PUT failed: %d", rInit.Code)
		}

		// Delete with reason=sent from same device (clientSeq=9 -> tomb rev=2)
		delURL := "/gateway/drafts?scopeKey=" + url.QueryEscape("conv:g07-sent") +
			"&reason=sent&deviceId=desk-sent&writerId=w-before-reload&baseRev=1&clientSeq=9&clientTsMs=" +
			url.QueryEscape(jsonNumberString(nowMs))
		delReq := httptest.NewRequest(http.MethodDelete, delURL, nil)
		delRec := httptest.NewRecorder()
		p.HandleDrafts(delRec, delReq)
		if delRec.Code != http.StatusOK {
			t.Fatalf("DELETE reason=sent failed: %d body=%s", delRec.Code, delRec.Body.String())
		}

		// Delayed pre-send PUT arrives late (baseRev=1 < tomb.Rev=2, clientSeq=8) -> MUST NOT resurrect!
		rLate := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-sent",
			"deviceId":          "desk-sent",
			"writerId":          "w-before-reload",
			"text":              "prompt that was just submitted",
			"clientSeq":         8,
			"baseRev":           1,
			"clientUpdatedAtMs": nowMs - 300,
		})
		if rLate.Code != http.StatusOK {
			t.Fatalf("late pre-send PUT status = %d", rLate.Code)
		}
		dLate := decodeG07DraftResp(t, rLate)
		if dLate.Status != "superseded_by_sent" || dLate.Draft == nil || !dLate.Draft.Deleted || dLate.Draft.Rev != 2 {
			t.Fatalf("G07: delayed pre-send PUT must be superseded_by_sent, got status=%q draft=%+v", dLate.Status, dLate.Draft)
		}

		// User reloads the page (clientSeq resets to 1!) and composes a brand-new follow-up on top of baseRev=2
		// (even without writerId for legacy compatibility): MUST apply cleanly as rev=3!
		rFresh := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:g07-sent",
			"deviceId":          "desk-sent",
			"text":              "brand new next-turn draft after reload",
			"clientSeq":         1,
			"baseRev":           2,
			"clientUpdatedAtMs": nowMs + 2500,
		})
		if rFresh.Code != http.StatusOK {
			t.Fatalf("fresh post-reload PUT status = %d body=%s", rFresh.Code, rFresh.Body.String())
		}
		dFresh := decodeG07DraftResp(t, rFresh)
		if dFresh.Status != "ok" || dFresh.Draft == nil || dFresh.Draft.Deleted || dFresh.Draft.Rev != 3 || dFresh.Draft.Text != "brand new next-turn draft after reload" {
			t.Fatalf("G07: fresh post-reload PUT after sent tombstone was falsely rejected: status=%q draft=%+v", dFresh.Status, dFresh.Draft)
		}
	})
}

func TestG07_DesktopDraftsSyncWriterIdAndStaleResponseGuardInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}

	js := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const draftsSrc = fs.readFileSync("desktop_drafts_sync.js", "utf8");

function makeDesktopTab(sharedLocalMap, sharedSessionMap, customPutHandler) {
  const putCalls = [];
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

  const cid = "88888888-4444-4567-89ab-cdef01234567";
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
    crypto: require("node:crypto").webcrypto,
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
    localStorage: new MockStorage(sharedLocalMap),
    sessionStorage: new MockStorage(sharedSessionMap),
    navigator: { userAgent: "Mozilla/5.0" },
    location: { pathname: "/c/" + cid, search: "", protocol: "https:", host: "local-gw" },
    history: { pushState() {}, replaceState() {} },
    fetch: async (input, init) => {
      const url = typeof input === "string" ? input : String((input && input.url) || "");
      const method = String((init && init.method) || "GET").toUpperCase();
      if (method === "PUT" && url.includes("/gateway/drafts")) {
        const parsed = JSON.parse(String((init && init.body) || "{}"));
        putCalls.push(parsed);
        return customPutHandler(parsed, putCalls.length);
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
      activeElement: fakeEditable,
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
  vm.runInNewContext(draftsSrc, sandbox);
  return { sandbox, api: sandbox.__MGY_DESKTOP_DRAFTS__, fakeEditable, cid, putCalls, timers };
}

(async () => {
  const sharedLocal = new Map();
  const sharedSession = new Map();

  let resolveFirstPut;
  const firstPutGate = new Promise((res) => { resolveFirstPut = res; });

  const tab1 = makeDesktopTab(sharedLocal, sharedSession, async (parsed, idx) => {
    if (idx === 1) {
      return firstPutGate;
    }
    return {
      ok: true,
      status: 200,
      headers: new Headers({ "content-type": "application/json" }),
      json: async () => ({
        status: "ok",
        globalRev: 20 + idx,
        draft: {
          scopeKey: parsed.scopeKey,
          rev: (parsed.baseRev || 0) + 1,
          globalRev: 20 + idx,
          text: parsed.text || "",
          attachments: parsed.attachments || [],
          deleted: false,
          updatedByDeviceId: parsed.deviceId,
          updatedByWriterId: parsed.writerId,
          updatedAtMs: Date.now(),
        },
      }),
    };
  });

  // Simulate F5 reload in the same tab (sharing sessionStorage & localStorage!)
  const tabReloaded = makeDesktopTab(sharedLocal, sharedSession, async (parsed) => ({
    ok: true,
    status: 200,
    headers: new Headers({ "content-type": "application/json" }),
    json: async () => ({ status: "ok", globalRev: 30, draft: { scopeKey: parsed.scopeKey, rev: 2, text: parsed.text } }),
  }));

  assert.equal(tab1.api.deviceId, tabReloaded.api.deviceId, "F5 reload in same tab keeps same deviceId");
  assert.ok(typeof tab1.api.writerId === "string" && tab1.api.writerId.length >= 8, "tab1 must expose per-load writerId");
  assert.ok(typeof tabReloaded.api.writerId === "string" && tabReloaded.api.writerId.length >= 8, "reloaded tab must expose per-load writerId");
  assert.notEqual(tab1.api.writerId, tabReloaded.api.writerId, "each page load MUST generate a distinct writerId");

  for (let i = 0; i < 8; i++) await Promise.resolve();
  const sk = "conv:" + tab1.cid;

  // User types v1 and starts flush (PUT #1 in flight)
  tab1.fakeEditable.value = "v1-initial";
  tab1.api.onLiveComposerEdited({ text: "v1-initial", userInitiated: true });
  const flush1 = tab1.api.flush();
  await Promise.resolve();
  assert.equal(tab1.putCalls.length, 1);
  assert.equal(tab1.putCalls[0].writerId, tab1.api.writerId, "PUT payload must include writerId");

  // While PUT #1 is in flight, user continues typing newer text "v2-newer-local"
  tab1.fakeEditable.value = "v2-newer-local";
  tab1.api.onLiveComposerEdited({ text: "v2-newer-local", userInitiated: true });

  // Server responds to PUT #1 with stale_ignored carrying an older snapshot "server-before" at rev=4
  resolveFirstPut({
    ok: true,
    status: 200,
    headers: new Headers({ "content-type": "application/json" }),
    json: async () => ({
      status: "stale_ignored",
      globalRev: 19,
      draft: {
        scopeKey: sk,
        rev: 4,
        globalRev: 19,
        text: "server-before",
        textHash: tab1.api.sha256TextPrefix("server-before"),
        attachments: [],
        deleted: false,
        updatedByDeviceId: tab1.api.deviceId,
        updatedAtMs: Date.now(),
      },
    }),
  });
  await flush1;
  for (let i = 0; i < 6; i++) await Promise.resolve();

  const stAfterStale = tab1.api.getScopeState(sk);
  assert.equal(stAfterStale.rev, 4, "stale_ignored response must align st.rev to server rev=4");
  assert.equal(stAfterStale.text, "v2-newer-local", "stale_ignored response must NEVER overwrite newer local st.text");
  assert.equal(tab1.fakeEditable.value, "v2-newer-local", "stale_ignored response must NEVER overwrite live composer");
  assert.equal(stAfterStale.dirty, true, "newer local edits must remain dirty after stale_ignored response");
  const lsRaw = sharedLocal.get("conversation-input-drafts") || "{}";
  assert.equal(lsRaw.includes("server-before"), false, "stale_ignored draft must NOT be written into native localStorage");

  // Next flush now uses aligned baseRev=4 and saves "v2-newer-local"!
  tab1.api.flush();
  for (let i = 0; i < 8; i++) await Promise.resolve();
  assert.equal(tab1.putCalls.length, 2);
  assert.equal(tab1.putCalls[1].baseRev, 4, "follow-up PUT must use aligned baseRev=4");
  assert.equal(tab1.putCalls[1].text, "v2-newer-local");

  process.stdout.write("OK");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("G07 Desktop JS regression test failed: %v\nOutput:\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", string(out))
	}
}
