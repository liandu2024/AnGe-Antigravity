package proxy

import (
	"os/exec"
	"strings"
	"testing"
)

func buildSampleAttachmentStripBundle() string {
	return `function GQd(a){return a}
function JQd({media:a,onRemove:b}){var c=(0,F.useRef)(null);return F.createElement("div",{ref:c},F.createElement("div",{className:"max-w-full"},F.createElement(Otd,{media:a,onRemove:()=>{b(c.current)}})))}
var KQd=({selectedMedia:a,setSelectedMedia:b})=>{var [c,d]=(0,F.useState)(null),[f,g]=(0,F.useState)(!1),h=(0,F.useId)(),k=Xk();if(a.length===0)return null;var r=x=>{b(a.filter((y,z)=>z!==x))};return F.createElement(F.Fragment,null,a.map((x,y)=>{if(x.mimeType.startsWith("audio/"))return F.createElement(JQd,{key:GQd(x),media:x,onRemove:O=>{r(y,O)}});var J=` + "`${h}-attachment-${y}`" + `;return F.createElement("div",{className:"group relative","data-testid":"input-attachment","data-tooltip-id":J})}))};`
}

func TestPatchDesktopAttachmentReorderMatchesAndFailsOpen(t *testing.T) {
	sample := []byte(buildSampleAttachmentStripBundle())
	patched := string(patchDesktopAttachmentReorder(sample))

	for _, needle := range []string{
		`_mgyAttGrp=h;`,
		`window.__mgyRegisterAttachmentReorder`,
		`window.__mgyUnregisterAttachmentReorder`,
		`"data-mgy-att-group":_mgyAttGrp,"data-mgy-att-idx":y,"data-mgy-att-audio":"1"`,
		`"data-testid":"input-attachment","data-tooltip-id":J,"data-mgy-att-group":_mgyAttGrp,"data-mgy-att-idx":Number(String(J).slice(String(J).lastIndexOf("-attachment-")+12))`,
	} {
		if !strings.Contains(patched, needle) {
			t.Fatalf("patched attachment bundle missing %q\ngot:\n%s", needle, patched)
		}
	}

	// Verify syntax validity of patched JS with Node when available.
	if nodeBin, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command(nodeBin, "--check", "-")
		cmd.Stdin = strings.NewReader(patched)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("patched attachment bundle failed node --check: %v\n%s", err, string(out))
		}
	}

	// Drifted bundle must fail open cleanly without dangling _mgyAttGrp references.
	drifted := []byte(`var X=()=>F.createElement("div",{"data-testid":"input-attachment","data-tooltip-id":J});`)
	outDrifted := string(patchDesktopAttachmentReorder(drifted))
	if outDrifted != string(drifted) {
		t.Fatalf("expected drifted bundle to remain untouched, got %s", outDrifted)
	}
	if strings.Contains(outDrifted, "_mgyAttGrp") {
		t.Fatalf("drifted bundle must not contain dangling _mgyAttGrp reference")
	}
}

func TestDesktopAttachmentReorderBehavior(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	harness := `
const assert = require("assert");
global.window = global;
const rootClasses = new Set();
global.document = {
  documentElement: { classList: { add(c) { rootClasses.add(c); }, remove(c) { rootClasses.delete(c); }, contains(c) { return rootClasses.has(c); } }, appendChild() {} },
  head: { appendChild() {} },
  body: { appendChild() {} },
  getElementById: () => null,
  createElement: () => ({ id: "", textContent: "" }),
  querySelectorAll: () => [],
  querySelector: () => null,
  addEventListener: () => {}
};
global.addEventListener = () => {};
global.matchMedia = () => ({ matches: false });
` + desktopAttachmentReorderScriptRaw + `

const api = window.__MGY_ATT_REORDER_TEST_API__;
assert.ok(api, "test API exposed");

// 1. Native React state reorder preserves exact object identities (prevents upstream mediaId deletion)
const imgA = { mediaId: "m1", uri: "a.png" };
const imgB = { mediaId: "m2", uri: "b.png" };
const fileC = { mediaId: "m3", uri: "c.pdf" };
let state = [imgA, imgB, fileC];
const setter = (updater) => {
  state = typeof updater === "function" ? updater(state) : updater;
};
api.registerGroup(":r1:", state, setter);
assert.strictEqual(api.reorderNativeGroup(":r1:", 0, 2), true);
assert.strictEqual(state[0], imgB);
assert.strictEqual(state[1], fileC);
assert.strictEqual(state[2], imgA);

// Move back 2 -> 0
assert.strictEqual(api.reorderNativeGroup(":r1:", 2, 0), true);
assert.strictEqual(state[0], imgA);
assert.strictEqual(state[1], imgB);
assert.strictEqual(state[2], fileC);

// Out-of-bounds / no-op rejected cleanly
assert.strictEqual(api.reorderNativeGroup(":r1:", 1, 1), false);
assert.strictEqual(api.reorderNativeGroup(":r1:", 0, 9), false);

// Unregister respects setter identity
api.unregisterGroup(":r1:", () => {});
assert.strictEqual(api.reorderNativeGroup(":r1:", 0, 1), true, "wrong setter must not unregister");
api.unregisterGroup(":r1:", setter);
assert.strictEqual(api.reorderNativeGroup(":r1:", 0, 1), false, "matching setter unregisters");

// 2. FLIP index mapping math
// Move 0 -> 2: [A,B,C,D] => [B,C,A,D] (newIdx 0<-1, 1<-2, 2<-0, 3<-3)
assert.deepStrictEqual([0, 1, 2, 3].map((i) => api.mapNewIndexToOld(i, 0, 2)), [1, 2, 0, 3]);
// Move 3 -> 1: [A,B,C,D] => [A,D,B,C] (newIdx 0<-0, 1<-3, 2<-1, 3<-2)
assert.deepStrictEqual([0, 1, 2, 3].map((i) => api.mapNewIndexToOld(i, 3, 1)), [0, 3, 1, 2]);

// 3. 2D hit-testing across both single-row and multi-row flex-wrap strips
const mkEl = (left, top, width, height) => ({
  getBoundingClientRect: () => ({ left, top, width, height, right: left + width, bottom: top + height })
});
const wrappedItems = [
  mkEl(10, 10, 44, 44),  // 0 (row 0)
  mkEl(62, 10, 44, 44),  // 1 (row 0)
  mkEl(114, 10, 44, 44), // 2 (row 0)
  mkEl(10, 62, 44, 44),  // 3 (row 1)
  mkEl(62, 62, 44, 44),  // 4 (row 1)
];
assert.strictEqual(api.findDropTargetIndex(wrappedItems, 0, 90, 30), 1, "dragging right past center of item 1");
assert.strictEqual(api.findDropTargetIndex(wrappedItems, 0, 30, 82), 3, "dragging down onto row 1 item 3");
assert.strictEqual(api.findDropTargetIndex(wrappedItems, 4, 20, 30), 0, "dragging up-left onto row 0 item 0");
assert.strictEqual(api.findDropTargetIndex(wrappedItems, 1, 200, 30), 2, "past right edge snaps to last item on that row");

console.log("ATT_REORDER_BEHAVIOR_OK");
`

	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("desktop_attachment_reorder.js behavioral test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "ATT_REORDER_BEHAVIOR_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

func TestDesktopAttachmentReorderDynamicTouchMoveLifecycle(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	harness := `
const assert = require("assert");
const docListeners = new Map();
const winListeners = new Map();
let activeNonPassiveTouchMoves = 0;

function extractCapture(opts) {
  return typeof opts === "boolean" ? opts : Boolean(opts && opts.capture);
}
function addL(map, type, fn, opts) {
  if (!map.has(type)) map.set(type, []);
  const cap = extractCapture(opts);
  const passive = Boolean(opts && typeof opts === "object" && opts.passive === false) ? false : true;
  map.get(type).push({ fn, cap, passive });
  if (map === docListeners && type === "touchmove" && passive === false) {
    activeNonPassiveTouchMoves++;
  }
}
function removeL(map, type, fn, opts) {
  const arr = map.get(type);
  if (!arr) return;
  const cap = extractCapture(opts);
  const idx = arr.findIndex((x) => x.fn === fn && x.cap === cap);
  if (idx >= 0) {
    const [removed] = arr.splice(idx, 1);
    if (map === docListeners && type === "touchmove" && removed.passive === false) {
      activeNonPassiveTouchMoves--;
    }
  }
}

function makeEl(attrs) {
  const map = new Map(Object.entries(attrs || {}));
  const classes = new Set();
  const el = {
    nodeType: 1,
    isConnected: true,
    style: {},
    parentNode: { removeChild() {} },
    classList: {
      add: (c) => classes.add(c),
      remove: (c) => classes.delete(c),
      contains: (c) => classes.has(c)
    },
    getAttribute: (k) => (map.has(k) ? map.get(k) : null),
    setAttribute: (k, v) => map.set(k, String(v)),
    removeAttribute: (k) => map.delete(k),
    closest: (sel) => (sel.includes("data-mgy-att-group") && map.has("data-mgy-att-group") ? el : null),
    getBoundingClientRect: () => ({ left: 10, top: 20, width: 60, height: 60, right: 70, bottom: 80 }),
    cloneNode: () => makeEl(Object.fromEntries(map)),
    remove: () => {}
  };
  return el;
}

const chip0 = makeEl({ "data-mgy-att-group": "g1", "data-mgy-att-idx": "0" });
const chip1 = makeEl({ "data-mgy-att-group": "g1", "data-mgy-att-idx": "1" });
const plainText = makeEl({ "data-testid": "chat-body" });
const origSetTimeout = global.setTimeout;
let scheduledLongPress = null;
global.setTimeout = (fn, ms) => {
  if (ms >= 200) {
    scheduledLongPress = fn;
    return 999;
  }
  return origSetTimeout(fn, ms);
};
global.clearTimeout = () => { scheduledLongPress = null; };
global.requestAnimationFrame = (fn) => fn();
global.CSS = { escape: (s) => String(s) };
global.CustomEvent = function(type, init) { return { type, detail: init && init.detail }; };
global.window = global;
global.addEventListener = (t, fn, opts) => addL(winListeners, t, fn, opts);
global.removeEventListener = (t, fn, opts) => removeL(winListeners, t, fn, opts);
global.dispatchEvent = () => {};
global.matchMedia = () => ({ matches: true });
const rootClasses = new Set();
global.document = {
  documentElement: { classList: { add(c) { rootClasses.add(c); }, remove(c) { rootClasses.delete(c); }, contains(c) { return rootClasses.has(c); } }, appendChild() {} },
  head: { appendChild() {} },
  body: { appendChild() {} },
  getElementById: () => null,
  createElement: () => ({ id: "", textContent: "" }),
  querySelectorAll: (sel) => (sel.includes('data-mgy-att-group="g1"') ? [chip0, chip1] : []),
  querySelector: () => null,
  addEventListener: (t, fn, opts) => addL(docListeners, t, fn, opts),
  removeEventListener: (t, fn, opts) => removeL(docListeners, t, fn, opts)
};
` + desktopAttachmentReorderScriptRaw + `

window.__MGY_ATT_REORDER_TEST_API__.registerGroup("g1", [{ id: "a" }, { id: "b" }], () => {});

// 1. Idle boot and non-chip touches must have ZERO non-passive touchmove listeners
assert.strictEqual(activeNonPassiveTouchMoves, 0, "idle state must not attach non-passive touchmove listener");
const downHandlers = docListeners.get("pointerdown") || [];
downHandlers.forEach((h) => h.fn({ isPrimary: true, pointerType: "touch", pointerId: 1, clientX: 5, clientY: 5, target: plainText }));
assert.strictEqual(activeNonPassiveTouchMoves, 0, "non-chip touch must not attach touchmove listener");

// 2. Pressing a chip attaches non-passive touchmove early (before long-press timer for iOS WKWebView),
//    does NOT preventDefault during pending, and detaches if user scrolls away (> MOVE_CANCEL_PX)
downHandlers.forEach((h) => h.fn({ isPrimary: true, pointerType: "touch", pointerId: 6, clientX: 25, clientY: 35, target: chip0 }));
assert.strictEqual(activeNonPassiveTouchMoves, 1, "pending chip press must bind 1 non-passive touchmove");
let preventedDuringPending = false;
(docListeners.get("touchmove") || []).forEach((h) => h.fn({ cancelable: true, preventDefault() { preventedDuringPending = true; } }));
assert.strictEqual(preventedDuringPending, false, "pending touchmove must NOT preventDefault before drag activates");
(winListeners.get("pointermove") || []).forEach((h) => h.fn({ pointerId: 6, clientX: 25, clientY: 80 }));
assert.strictEqual(activeNonPassiveTouchMoves, 0, "cancelling pending press via scroll movement must detach touchmove (capture-strict)");

// 3. Long-press into activeDrag keeps 1 listener, prevents default only when cancelable !== false
downHandlers.forEach((h) => h.fn({ isPrimary: true, pointerType: "touch", pointerId: 7, clientX: 25, clientY: 35, target: chip0 }));
assert.ok(typeof scheduledLongPress === "function", "long-press timer scheduled");
scheduledLongPress();
assert.strictEqual(activeNonPassiveTouchMoves, 1, "active drag must keep exactly 1 non-passive touchmove listener");

let prevented = false;
(docListeners.get("touchmove") || []).forEach((h) => h.fn({ cancelable: true, preventDefault() { prevented = true; } }));
assert.strictEqual(prevented, true, "active drag cancelable touchmove must call preventDefault");

let preventedNonCancelable = false;
(docListeners.get("touchmove") || []).forEach((h) => h.fn({ cancelable: false, preventDefault() { preventedNonCancelable = true; } }));
assert.strictEqual(preventedNonCancelable, false, "non-cancelable touchmove must NOT call preventDefault");

// 4. pointerup finishes drag and detaches non-passive touchmove back to 0 (capture-strict)
(winListeners.get("pointerup") || []).forEach((h) => h.fn({ pointerId: 7 }));
assert.strictEqual(activeNonPassiveTouchMoves, 0, "pointerup must detach non-passive touchmove listener");

// 5. pagehide exit path also detaches cleanly
downHandlers.forEach((h) => h.fn({ isPrimary: true, pointerType: "touch", pointerId: 8, clientX: 25, clientY: 35, target: chip0 }));
scheduledLongPress();
assert.strictEqual(activeNonPassiveTouchMoves, 1);
(winListeners.get("pagehide") || []).forEach((h) => h.fn({}));
assert.strictEqual(activeNonPassiveTouchMoves, 0, "pagehide must detach non-passive touchmove listener");

// 6. Desktop mouse drag starts immediately after >=6px travel (no need to wait 220ms), whereas touch travel >8px cancels to preserve scrolling
downHandlers.forEach((h) => h.fn({ isPrimary: true, pointerType: "mouse", button: 0, pointerId: 9, clientX: 20, clientY: 35, target: chip0 }));
(winListeners.get("pointermove") || []).forEach((h) => h.fn({ pointerId: 9, clientX: 30, clientY: 35 }));
assert.strictEqual(document.documentElement.classList.contains("mgy-att-dragging"), true, "mouse travel >=6px must start drag immediately");
(winListeners.get("pointerup") || []).forEach((h) => h.fn({ pointerId: 9 }));
assert.strictEqual(document.documentElement.classList.contains("mgy-att-dragging"), false, "mouse pointerup must end drag");

downHandlers.forEach((h) => h.fn({ isPrimary: true, pointerType: "touch", pointerId: 10, clientX: 20, clientY: 35, target: chip0 }));
(winListeners.get("pointermove") || []).forEach((h) => h.fn({ pointerId: 10, clientX: 35, clientY: 35 }));
assert.strictEqual(document.documentElement.classList.contains("mgy-att-dragging"), false, "touch travel >8px before 220ms must yield to scroll");
assert.strictEqual(activeNonPassiveTouchMoves, 0, "cancelled touch pending must detach touchmove listener");

process.stdout.write("OK");
process.exit(0);
`
	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dynamic touchmove lifecycle test failed: %v\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}
