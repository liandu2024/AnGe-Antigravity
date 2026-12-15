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
global.document = {
  documentElement: { classList: { add() {}, remove() {} }, appendChild() {} },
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
