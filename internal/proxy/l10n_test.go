package proxy

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestPatchMainJS_DisposeGC(t *testing.T) {
	input := []byte(`_scheduleGc(a,b){b.gcTimer!==void 0&&clearTimeout(b.gcTimer);b.gcTimer=setTimeout(()=>{this.JSC$7815__states.get(a)===b&&b.holds<=0&&this._disposeEntry(a)},3E4)}`)
	output := PatchMainJS(input)
	if !bytes.Contains(output, []byte(`this._disposeEntry(a)},0)`)) {
		t.Fatalf("expected output to contain this._disposeEntry(a)},0), got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`3E4`)) {
		t.Fatalf("expected 3E4 to be replaced with 0, got: %s", string(output))
	}
}

func TestPatchMainJS_DisposeGC_DifferentVar(t *testing.T) {
	input := []byte(`_scheduleGc(x,y){y.gcTimer!==void 0&&clearTimeout(y.gcTimer);y.gcTimer=setTimeout(()=>{this._states.get(x)===y&&y.holds<=0&&this._disposeEntry(x)},30000)}`)
	output := PatchMainJS(input)
	if !bytes.Contains(output, []byte(`this._disposeEntry(x)},0)`)) {
		t.Fatalf("expected output to contain this._disposeEntry(x)},0), got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`30000`)) {
		t.Fatalf("expected 30000 to be replaced with 0, got: %s", string(output))
	}
}

func TestPatchMainJS_DisableOnboarding(t *testing.T) {
	input := []byte(`const a = "features:{onboarding:{feature:{enabled:!0,screens:[7]}}}"; const b = "onboarding:{feature:{enabled:!0,screens:[2,\n7,1,8]}"; const c = "q=!p?.length||p.includes(2);"; const d = "hasOnboardingScreens:f,";`)
	output := PatchMainJS(input)

	if bytes.Contains(output, []byte(`q=!p?.length||p.includes(2)`)) {
		t.Errorf("expected q=!p?.length||p.includes(2) to be replaced, got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`q=!1;`)) {
		t.Errorf("expected q=!1;, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`hasOnboardingScreens:f`)) {
		t.Errorf("expected hasOnboardingScreens:f to be replaced, got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`hasOnboardingScreens:!1,`)) {
		t.Errorf("expected hasOnboardingScreens:!1,, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`onboarding:{feature:{enabled:!0,screens:[7]}`)) {
		t.Errorf("expected onboarding screens:[7] to be disabled, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`onboarding:{feature:{enabled:!0,screens:[2,\n7,1,8]}`)) {
		t.Errorf("expected onboarding screens:[2,7,1,8] to be disabled, got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`onboarding:{feature:{enabled:!1,screens:[]}`)) {
		t.Errorf("expected onboarding to have enabled:!1, got: %s", string(output))
	}

	// Antigravity 2.37.0 renamed minified onboarding identifiers (p/c/g instead of q/p/f)
	input237 := []byte(`var p=!c?.length||c.includes(2);return{hasOnboardingScreens:g,foo:1};`)
	out237 := PatchMainJS(input237)
	if !bytes.Contains(out237, []byte(`var p=!1;`)) || !bytes.Contains(out237, []byte(`hasOnboardingScreens:!1,`)) {
		t.Errorf("2.37.0 onboarding patch failed, got: %s", string(out237))
	}
}

func TestPatchMainJS_GoogleFontsImportPreservesMermaidCSS(t *testing.T) {
	input := []byte(
		"function A7(a,b){return[\"<style>\",`  ${[`@import url('https://fonts.googleapis.com/css2?family=${encodeURIComponent(a)}:wght@400;500;600;700&amp;display=swap');`,...(b?[\"@import url('https://fonts.googleapis.com/css2?family=JetBrains+Mono:wght@400;500&amp;display=swap');\"]:[])].join(\"\\n  \")}`,`  text { font-family: '${a}', system-ui, sans-serif; }`,\"  svg {\\n    /* Derived from --bg and --fg */\\n    --_node-fill: var(--surface);\\n  }\\n\\x3c/style>\"].join(\"\\n\")}" +
			` const dq = '@import url("https://fonts.googleapis.com/css2?family=Inter");';` +
			` const unq = "@import url(https://fonts.googleapis.com/css2?family=Roboto);";`,
	)
	output := PatchMainJS(input)

	if bytes.Contains(output, []byte(`fonts.googleapis.com`)) {
		t.Fatalf("expected all Google Fonts @import URLs to be stripped, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`/* @import disabled */ /*`)) {
		t.Fatalf("must not leave an unclosed CSS comment after disabling @import, got: %s", string(output))
	}
	if opens, closes := bytes.Count(output, []byte("/*")), bytes.Count(output, []byte("*/")); opens != closes {
		t.Fatalf("unbalanced CSS comments (/*=%d, */=%d) in output: %s", opens, closes, string(output))
	}
	for _, want := range []string{
		"`/* @import disabled */`",
		`"/* @import disabled */"`,
		`text { font-family: '${a}', system-ui, sans-serif; }`,
		`svg {\n    /* Derived from --bg and --fg */\n    --_node-fill: var(--surface);`,
	} {
		if !bytes.Contains(output, []byte(want)) {
			t.Errorf("expected output to preserve %q, got: %s", want, string(output))
		}
	}
}

func TestPatchMainJSUnifiesAnGeGravityBrand(t *testing.T) {
	input := []byte(
		`let l=T_d(),m=X_d(),n={nameShort:m,nameLong:m,aliasName:l,applicationName:l};` +
			`var w6b=uE("app.name","Antigravity");uE("app.description","Google Antigravity - Experience liftoff");`,
	)

	out := PatchMainJS(input)
	if !bytes.Contains(out, []byte(`{nameShort:"AnGe-Gravity",nameLong:"AnGe-Gravity",aliasName:l,applicationName:l}`)) {
		t.Fatalf("expected product nameShort/nameLong patched to AnGe-Gravity while preserving aliasName, got: %s", string(out))
	}
	if !bytes.Contains(out, []byte(`("app.name","AnGe-Gravity")`)) {
		t.Fatalf("expected app.name patched to AnGe-Gravity, got: %s", string(out))
	}
	if !bytes.Contains(out, []byte(`("app.description","AnGe-Gravity - Experience liftoff")`)) {
		t.Fatalf("expected app.description patched to AnGe-Gravity, got: %s", string(out))
	}
}

func TestPatchMainJS_HighResImageUploadAndFullResPreview(t *testing.T) {
	sample := []byte(
		`let {inlineData:B,mimeType:C}=t(await r(wPb(q,1048576,1024))),{inlineData:D}=t(await r(wPb(q,10240,320)));` +
			`Promise.all([bO(N,"image/png",1048576,1024),bO(N,"image/png", 10240,320)]);` +
			`if(!P&&(w.width>1024||w.height>1024)&&typeof d.resize==="function")try{d=d.resize(w.width>=w.height?{width:1024,quality:"good"}:{height:1024,quality:"good"})}catch{}` +
			`var da=!(!b||!Z||fa||aa(ba)||!ca||AA(ca)||f||W||!I||z!=="readFile"&&!ca.startsWith("file:"));(0,F.useEffect)(()=>{if(da&&ca&&I){var ea=!0,ia=ca.includes("://")?ca:ca.startsWith("/")?` + "`file://${ca}`:`file:///${ca}`" + `;}});` +
			`const unrelated=1048576;`,
	)

	out := string(PatchMainJS(sample))
	for _, want := range []string{
		`wPb(q,4194304,2048)`,
		`wPb(q,10240,320)`,
		`bO(N,"image/png",4194304,2048),bO(N,"image/png", 10240,320)`,
		`(w.width>2048||w.height>2048)`,
		`{width:2048,quality:"good"}:{height:2048,quality:"good"}`,
		`z!=="readFile"&&!ca.startsWith("file:")&&!ca.startsWith("/")&&!/^[a-zA-Z]:[\\/]/.test(ca))`,
		`const unrelated=1048576;`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing expected high-res image patch %q in output:\n%s", want, out)
		}
	}
}

func TestPatchMainJS_MediaModalWheelAndPinchZoom(t *testing.T) {
	sample := []byte(
		`var XG=[.5,.75,1,1.5,2,3,4],Gsb=XG[0],Hsb=XG[XG.length-1],Isb={x:0,y:0},Jsb=({src:a,keyHandlerRef:l})=>{var [m,n]=(0,F.useState)({zoom:1,pan:Isb}),[p,q]=(0,F.useState)(!1),r=m.zoom,t=m.pan,v=r>1?t:Isb,u=(0,F.useRef)(null),x=(0,F.useRef)(null),y=(0,F.useCallback)(()=>{x.current=null;q(!1)},[]),z=(0,F.useCallback)(D=>{y();n(G=>{var H=D(G.zoom);H=Math.min(Hsb,Math.max(Gsb,H));return{zoom:H,pan:H<=1?Isb:` + "\n" +
			`G.pan}})},[y]),A=(0,F.useCallback)(()=>{z(D=>XG.find(G=>G>D+.001)??Hsb)},[z]),B=(0,F.useCallback)(()=>{z(D=>[...XG].reverse().find(G=>G<D-.001)??Gsb)},[z]),C=(0,F.useCallback)(()=>{z(()=>1)},[z]);(0,F.useEffect)(()=>{l.current=D=>{return!1};return()=>{l.current=null}},[l,A,B,C]);(0,F.useEffect)(()=>{var D=u.current;if(D){var G=H=>{if(H.ctrlKey||H.metaKey)H.preventDefault(),` + "\n" +
			`z(J=>J*Math.exp(-H.deltaY*.01))};D.addEventListener("wheel",G,{passive:!1});return()=>{D.removeEventListener("wheel",G)}}},[z]);return null};`,
	)

	out := string(PatchMainJS(sample))
	for _, want := range []string{
		`_mgyZRef=(0,F.useRef)(m)`,
		`dataset.mgyZoom=String(`,
		`_st.style.touchAction="none"`,
		`_st.addEventListener("wheel",_onWheel,{passive:!1})`,
		`_st.addEventListener("touchstart",_onTS,{passive:!1,capture:!0})`,
		`_st.addEventListener("touchmove",_onTM,{passive:!1,capture:!0})`,
		`_st.addEventListener("contextmenu",_onCtx,!0)`,
		`_st.addEventListener("gesturestart",_onGest,{passive:!1})`,
		`_st.addEventListener("dblclick",_onDbl,!0)`,
		`_lastTap`,
		`if(_mgyZRef.current.zoom<1)`,
		`Math.min(Hsb,Math.max(Gsb,`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing expected wheel/pinch zoom patch %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, `if(H.ctrlKey||H.metaKey)H.preventDefault()`) {
		t.Fatalf("expected legacy ctrl/meta-only wheel guard to be replaced")
	}
}

func TestPatchMainJS_EnableUpstreamI18nCatalog(t *testing.T) {
	// Antigravity 2.41.x signature
	sample241 := []byte(`let Y=gNe(a?.client),U=b.getAppVariant(v,a?.client),X=dRe({enabled:MQe(T,()=>Y.then(vb=>vb.storageService)),appConfigLocale:window.__APP_CONFIG__?.locale||void 0}),W=d(await c(U));`)
	out241 := string(PatchMainJS(sample241))
	want241 := `X=dRe({enabled:!0,appConfigLocale:window.__APP_CONFIG__?.locale||void 0})`
	if !strings.Contains(out241, want241) {
		t.Fatalf("[2.41] expected upstream i18n catalog boot to force enabled:!0; got:\n%s", out241)
	}

	// Antigravity 2.43.x signature (with storageService + autoSwitchMode:"post_tos")
	sample243 := []byte(`fa=s7e(U,aa,ja),ha=p6e({enabled:fa,storageService:aa(),appConfigLocale:window.__APP_CONFIG__?.locale||void 0,autoSwitchMode:"post_tos"});`)
	out243 := string(PatchMainJS(sample243))
	want243 := `ha=p6e({enabled:!0,storageService:aa(),appConfigLocale:window.__APP_CONFIG__?.locale||void 0,autoSwitchMode:"post_tos"})`
	if !strings.Contains(out243, want243) {
		t.Fatalf("[2.43] expected upstream i18n catalog boot to force enabled:!0; got:\n%s", out243)
	}
}

func TestPatchMainJS_RootMediaModalBridge(t *testing.T) {
	sample := []byte(
		`var uH=({media:a,isOpen:b,onClose:c,src:d,error:f,mediaType:g,originalFilePath:h,caption:i,itemKey:j,finalFocus:k})=>{return{media:a,isOpen:b,onClose:c,src:d,error:f,mediaType:g,originalFilePath:h,caption:i,itemKey:j,finalFocus:k}};` +
			`function InnerWrap(q,p){return H.createElement(RootProv,{settingsSyncedState:q.settingsSyncedState},` + "\n" +
			`H.createElement(Sjd,null),H.createElement(nZc,null),p);}`,
	)

	out := PatchMainJS(sample)
	outStr := string(out)
	for _, want := range []string{
		`window.__MGY_MEDIA_MODAL_HOST_COMP__`,
		`window.__mgyOpenMediaModal`,
		`window.__mgyCloseMediaModal`,
		`H.createElement(uH,{media:null,isOpen:!0,`,
		`H.createElement(Sjd,null),H.createElement(nZc,null),H.createElement(`,
	} {
		if !strings.Contains(outStr, want) {
			t.Fatalf("missing expected root MediaModal bridge fragment %q in output:\n%s", want, outStr)
		}
	}
	// Idempotency: patching twice must not duplicate or mutate output.
	out2 := PatchMainJS(out)
	if !bytes.Equal(out, out2) {
		t.Fatalf("PatchMainJS is not idempotent for MediaModal bridge")
	}

	// Verify minified identifiers containing '$' do not break replacement expansion.
	dollarSample := []byte(
		`var M$1=({media:a,isOpen:b,onClose:c,src:d,error:f,mediaType:g,originalFilePath:h})=>null;` +
			`function W($q,$p){return R$.createElement(Prov,{settingsSyncedState:$q.settingsSyncedState},R$.createElement(A$1,null),R$.createElement(B$2,null),$p);}`,
	)
	dollarOut := string(PatchMainJS(dollarSample))
	if !strings.Contains(dollarOut, `R$.createElement(M$1,{media:null,isOpen:!0,`) {
		t.Fatalf("expected $-containing minified identifiers to be preserved; got:\n%s", dollarOut)
	}

	// Missing either anchor must be a safe no-op.
	onlyDef := []byte(`var uH=({media:a,isOpen:b,onClose:c,src:d,error:f,mediaType:g,originalFilePath:h})=>null;`)
	if !bytes.Equal(PatchMainJS(onlyDef), onlyDef) {
		t.Fatalf("expected no-op when root host anchor is missing")
	}
	onlyHost := []byte(`function InnerWrap(q,p){return H.createElement(RootProv,{settingsSyncedState:q.settingsSyncedState},H.createElement(Sjd,null),H.createElement(nZc,null),p);}`)
	if !bytes.Equal(PatchMainJS(onlyHost), onlyHost) {
		t.Fatalf("expected no-op when MediaModal definition anchor is missing")
	}

	// Antigravity 2.42+ variant: const/comma declaration, reordered MediaModal props, extra provider prop & 3 sibling null-prop elements.
	v242Sample := []byte(
		`const X0=1,V242Modal=({isOpen:b,media:a,src:d,onClose:c,zoomVariant:z,originalFilePath:h})=>null;` +
			`function Wrap242(q,p){return R.createElement(RootProv,{settingsSyncedState:q.settingsSyncedState,themeMode:q.themeMode},R.createElement(A1,null),R.createElement(B2,null),R.createElement(C3,null),p);}`,
	)
	v242Out := string(PatchMainJS(v242Sample))
	if !strings.Contains(v242Out, `R.createElement(V242Modal,{media:null,isOpen:!0,`) ||
		!strings.Contains(v242Out, `R.createElement(C3,null),R.createElement((window.__MGY_MEDIA_MODAL_HOST_COMP__`) {
		t.Fatalf("expected V242 MediaModal & RootProv variant to be bridged; got:\n%s", v242Out)
	}
	if !bytes.Equal(PatchMainJS([]byte(v242Out)), []byte(v242Out)) {
		t.Fatalf("expected V242 MediaModal bridge to remain idempotent")
	}

	// Syntax & runtime behavior check via Node.js.
	if _, err := exec.LookPath("node"); err == nil {
		patched := string(PatchMainJS(sample))
		harness := `const window = {};
let stateVal = null;
let effectCleanups = [];
const RootProv = "RootProv", Sjd = "Sjd", nZc = "nZc";
const H = {
  useState(init) { return [stateVal, (v) => { stateVal = typeof v === "function" ? v(stateVal) : v; }]; },
  useEffect(fn) { const c = fn(); if (typeof c === "function") effectCleanups.push(c); },
  createElement(type, props, ...children) { return { type, props, children }; },
};
` + patched + `
const tree = InnerWrap({ settingsSyncedState: {} }, "child");
const hostEl = tree.children[2];
if (typeof hostEl.type !== "function") throw new Error("host element type not a function");
if (hostEl.type !== window.__MGY_MEDIA_MODAL_HOST_COMP__) throw new Error("host component not cached");
const r0 = hostEl.type();
if (r0 !== null) throw new Error("expected null when closed");
if (typeof window.__mgyOpenMediaModal !== "function") throw new Error("__mgyOpenMediaModal not registered");
window.__mgyOpenMediaModal({ src: "https://example.com/a.png", originalFilePath: "diagram.png" });
const r1 = hostEl.type();
if (!r1 || r1.type !== uH) throw new Error("expected uH element when open");
if (r1.props.src !== "https://example.com/a.png" || r1.props.mediaType !== "image" || r1.props.originalFilePath !== "diagram.png" || r1.props.isOpen !== true || r1.props.media !== null || r1.props.caption !== undefined) {
  throw new Error("unexpected modal props: " + JSON.stringify(r1.props));
}
window.__mgyCloseMediaModal();
const r2 = hostEl.type();
if (r2 !== null) throw new Error("expected null after close");
for (const fn of effectCleanups) fn();
if (window.__mgyOpenMediaModal !== undefined || window.__mgyCloseMediaModal !== undefined) throw new Error("cleanup failed");
console.log("OK");`
		cmd := exec.Command("node", "-e", harness)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("node validation failed: %v\noutput: %s", err, string(out))
		}
	}
}

func TestPatchMainJS_QueuedDeliveryAltEnterNeverBypassesQueue(t *testing.T) {
	sample := []byte(
		`function r0(){var a=Ml(mj.QUEUED_MESSAGE_DELIVERY_STRATEGY),b=qk().get("inputComponent")?.sendImmediatelyByDefault??!1;return iac(a)?a:b?O.MessageDeliveryStrategy.NEXT_INVOCATION:O.MessageDeliveryStrategy.WHEN_IDLE}` +
			`function vae(a){if(a.steerOnly||a.isNotFullyIdle===!1)return O.MessageDeliveryStrategy.NEXT_INVOCATION;var b=a.deliveryStrategyPreference??O.MessageDeliveryStrategy.WHEN_IDLE;b===O.MessageDeliveryStrategy.UNSPECIFIED&&(b=O.MessageDeliveryStrategy.WHEN_IDLE);a.triggerEvent?.altKey&&(b=b===O.MessageDeliveryStrategy.WHEN_IDLE?O.MessageDeliveryStrategy.NEXT_INVOCATION:O.MessageDeliveryStrategy.WHEN_IDLE);return b}` +
			`function Iee({K,M,I,L,q,h,N,P,Q,R,S,z}){var p=H.useMemo(()=>{if(q==="recording")return "rec";if(!M)return "send";var V=K===O.MessageDeliveryStrategy.NEXT_INVOCATION,Y=V?R:S;return H.createElement("div",{className:"flex flex-col gap-0.5 text-sm text-left max-w-[320px]"},H.createElement("div",null,V?Q:R," ",N),H.createElement("div",{className:"opacity-75"},Y," (",P,")"))},[K,q,N,P,M,Q,R,S]);var T=K===O.MessageDeliveryStrategy.NEXT_INVOCATION,U=T?O.MessageDeliveryStrategy.NEXT_INVOCATION:O.MessageDeliveryStrategy.WHEN_IDLE,X=T?O.MessageDeliveryStrategy.WHEN_IDLE:O.MessageDeliveryStrategy.NEXT_INVOCATION;var b=H.useCallback(()=>M?[{id:"send-primary",label:T?Q:R,accelerator:L?"CmdOrCtrl+Enter":"Enter",disabled:!I,onClick:()=>{h(U)}},{id:"send-secondary",label:T?R:S,accelerator:"Alt+Enter",disabled:!I,onClick:()=>{h(X)}}]:[],[T,U,X,M,I,h,L,Q,R,S]);return {tooltip:p,menu:b(),btn:H.createElement(zEb,{ref:z,"data-testid":"send-button",onClick:V=>{!M||!V.altKey||V.ctrlKey||V.metaKey||V.shiftKey?h():h(X)},disabled:!I,"data-tooltip-id":"input-send-button-send-tooltip"})}}` +
			`function ComposerBox({m,Pc,ec,Wy,Ak,xh,kn,rj,Yb,bl,Wd,$a,tj}){var Ce=(0,H.useCallback)(async(Tc,le)=>{try{let Fg=()=>!m&&Pc.audioPhase==="idle"&&ec.current.length===0&&Wy(le.getEditorState()),Fk=Tc.altKey&&!Tc.shiftKey&&!Tc.metaKey&&!Tc.ctrlKey&&Ak&&xh.length>0&&Fg(),Ph=Fk?kn?.reason:rj;Ph?Yb({title:Ph,tag:"send-disabled-reason"}):Fk?bl(xh[0].msgId,xh[0].step):Wd||$a&&Fg()||await tj(le,Tc)}finally{}},[Ak,kn,rj,Yb,Wd,tj,m,Pc.audioPhase,xh,bl,$a]);return Ce}`,
	)

	// Verify patching works cleanly and stays idempotent.
	out := PatchMainJS(sample)
	outStr := string(out)
	if strings.Contains(outStr, `O.MessageDeliveryStrategy.WHEN_IDLE?O.MessageDeliveryStrategy.NEXT_INVOCATION:O.MessageDeliveryStrategy.WHEN_IDLE`) {
		t.Fatalf("vae altKey flip was not patched:\n%s", outStr)
	}
	if strings.Contains(outStr, `accelerator:"Alt+Enter"`) {
		t.Fatalf("Iee send-secondary accelerator was not guarded:\n%s", outStr)
	}
	if !strings.Contains(outStr, `!M||!T||!V.altKey||V.ctrlKey||V.metaKey||V.shiftKey?h():h(X)`) {
		t.Fatalf("Iee send-button Alt+Click guard missing:\n%s", outStr)
	}
	if !strings.Contains(outStr, `_mgyQPrefRef.current!==O.MessageDeliveryStrategy.WHEN_IDLE&&Tc.altKey`) {
		t.Fatalf("empty composer Alt+Enter queue-promote guard missing:\n%s", outStr)
	}
	if out2 := PatchMainJS(out); !bytes.Equal(out, out2) {
		t.Fatalf("PatchMainJS is not idempotent for queued delivery alt-key patch")
	}

	// Verify minified identifiers containing '$' are handled cleanly without corrupting replacements.
	dollarVariant := []byte(
		`function $r0(){var a=Ml(mj.QUEUED_MESSAGE_DELIVERY_STRATEGY);return a}` +
			`function $vae($a){if($a.steerOnly||$a.isNotFullyIdle===!1)return $O.MessageDeliveryStrategy.NEXT_INVOCATION;var $b=$a.deliveryStrategyPreference??$O.MessageDeliveryStrategy.WHEN_IDLE;$a.triggerEvent?.altKey&&($b=$b===$O.MessageDeliveryStrategy.WHEN_IDLE?$O.MessageDeliveryStrategy.NEXT_INVOCATION:$O.MessageDeliveryStrategy.WHEN_IDLE);return $b}`,
	)
	dollarOut := string(PatchMainJS(dollarVariant))
	wantDollar := `$a.triggerEvent?.altKey&&$b!==$O.MessageDeliveryStrategy.WHEN_IDLE&&($b=$O.MessageDeliveryStrategy.WHEN_IDLE)`
	if !strings.Contains(dollarOut, wantDollar) {
		t.Fatalf("expected $-identifier vae patch %q, got:\n%s", wantDollar, dollarOut)
	}

	// Runtime verification via Node.js: test vae, Iee button/tooltip/menu, and empty-composer Alt+Enter.
	if _, err := exec.LookPath("node"); err == nil {
		patched := string(PatchMainJS(sample))
		harness := `
const O = { MessageDeliveryStrategy: { UNSPECIFIED: 0, NEXT_INVOCATION: 1, WHEN_IDLE: 2 } };
const mj = { QUEUED_MESSAGE_DELIVERY_STRATEGY: "q" };
let currentPref = O.MessageDeliveryStrategy.WHEN_IDLE;
function Ml() { return currentPref; }
function qk() { return { get() { return { sendImmediatelyByDefault: false }; } }; }
function iac(v) { return v === 1 || v === 2; }
const zEb = "SendButton";
const H = {
  useMemo(fn) { return fn(); },
  useCallback(fn) { return fn; },
  useRef(init) { return { current: init }; },
  createElement(type, props, ...children) { return { type, props, children }; },
};
` + patched + `
const assertEq = (a, b, msg) => { if (a !== b) throw new Error(msg + ": got " + JSON.stringify(a) + " want " + JSON.stringify(b)); };

// 1. Preference = WHEN_IDLE (Queue), conversation running (isNotFullyIdle=true)
assertEq(vae({ deliveryStrategyPreference: 2, isNotFullyIdle: true, triggerEvent: { metaKey: true, altKey: false } }), 2, "Cmd+Enter must queue");
assertEq(vae({ deliveryStrategyPreference: 2, isNotFullyIdle: true, triggerEvent: { metaKey: false, altKey: true } }), 2, "Option+Enter must queue when preference is WHEN_IDLE");
assertEq(vae({ deliveryStrategyPreference: 2, isNotFullyIdle: true, triggerEvent: { metaKey: true, altKey: true } }), 2, "Cmd+Option+Enter must queue when preference is WHEN_IDLE");
assertEq(vae({ deliveryStrategyPreference: 2, isNotFullyIdle: true, triggerEvent: { ctrlKey: true, altKey: false } }), 2, "Ctrl+Enter must queue");
assertEq(vae({ deliveryStrategyPreference: 2, isNotFullyIdle: true, triggerEvent: undefined }), 2, "Click send must queue");
// Idle conversation must still send NEXT_INVOCATION to start turn immediately
assertEq(vae({ deliveryStrategyPreference: 2, isNotFullyIdle: false, triggerEvent: { altKey: true } }), 1, "Idle conversation must start immediately");

// 2. Preference = NEXT_INVOCATION (Send immediately), conversation running: Option+Enter still allows temporary queue
assertEq(vae({ deliveryStrategyPreference: 1, isNotFullyIdle: true, triggerEvent: { metaKey: true, altKey: false } }), 1, "Cmd+Enter sends immediately when preference is NEXT_INVOCATION");
assertEq(vae({ deliveryStrategyPreference: 1, isNotFullyIdle: true, triggerEvent: { metaKey: false, altKey: true } }), 2, "Option+Enter still temporarily queues when preference is NEXT_INVOCATION");

// 3. Iee send-button Alt+Click, tooltip & right-click menu when preference = WHEN_IDLE
let btnCalls = [];
const ieeQueue = Iee({ K: 2, M: true, I: true, L: true, q: "idle", h: (ov) => btnCalls.push(ov), N: "⌘⏎", P: "⌥⏎", Q: "Send now", R: "Queue", S: "Send now", z: null });
ieeQueue.btn.props.onClick({ altKey: true, ctrlKey: false, metaKey: false, shiftKey: false });
assertEq(btnCalls.length, 1, "Alt+Click must call h");
assertEq(btnCalls[0], undefined, "Alt+Click when preference is WHEN_IDLE must not pass NEXT_INVOCATION override");
assertEq(ieeQueue.tooltip.children[1], null, "Tooltip must not advertise Option+Enter immediate send when preference is WHEN_IDLE");
assertEq(ieeQueue.menu[1].accelerator, undefined, "Secondary menu item must not advertise Alt+Enter when preference is WHEN_IDLE");
ieeQueue.menu[1].onClick();
assertEq(btnCalls[1], 1, "Explicit right-click menu Send Now still works");

// 4. Iee when preference = NEXT_INVOCATION
btnCalls = [];
const ieeImm = Iee({ K: 1, M: true, I: true, L: true, q: "idle", h: (ov) => btnCalls.push(ov), N: "⌘⏎", P: "⌥⏎", Q: "Send now", R: "Queue", S: "Send now", z: null });
ieeImm.btn.props.onClick({ altKey: true, ctrlKey: false, metaKey: false, shiftKey: false });
assertEq(btnCalls[0], 2, "Alt+Click when preference is NEXT_INVOCATION still queues");
if (!ieeImm.tooltip.children[1]) throw new Error("Tooltip secondary hint should remain visible when preference is NEXT_INVOCATION");
assertEq(ieeImm.menu[1].accelerator, "Alt+Enter", "Secondary menu accelerator should remain Alt+Enter when preference is NEXT_INVOCATION");

// 5. Empty composer + queued message + Option+Enter must NOT promote queued item when preference = WHEN_IDLE
(async () => {
  let promoted = 0, submitted = 0;
  currentPref = O.MessageDeliveryStrategy.WHEN_IDLE;
  const ceQueue = ComposerBox({
    m: false, Pc: { audioPhase: "idle" }, ec: { current: [] }, Wy: () => true,
    Ak: true, xh: [{ msgId: "q1", step: {} }], kn: null, rj: null, Yb: () => {},
    bl: () => { promoted++; }, Wd: false, $a: true, tj: async () => { submitted++; },
  });
  await ceQueue({ altKey: true, shiftKey: false, metaKey: false, ctrlKey: false }, { getEditorState: () => ({}) });
  assertEq(promoted, 0, "Empty composer Option+Enter must not force-send queued message when preference is WHEN_IDLE");
  assertEq(submitted, 0, "Empty composer must not submit empty payload");

  currentPref = O.MessageDeliveryStrategy.NEXT_INVOCATION;
  const ceImm = ComposerBox({
    m: false, Pc: { audioPhase: "idle" }, ec: { current: [] }, Wy: () => true,
    Ak: true, xh: [{ msgId: "q1", step: {} }], kn: null, rj: null, Yb: () => {},
    bl: () => { promoted++; }, Wd: false, $a: true, tj: async () => { submitted++; },
  });
  await ceImm({ altKey: true, shiftKey: false, metaKey: false, ctrlKey: false }, { getEditorState: () => ({}) });
  assertEq(promoted, 1, "Empty composer Option+Enter still works when preference is NEXT_INVOCATION");
  console.log("OK");
})().catch((e) => { console.error(e); process.exit(1); });
`
		cmd := exec.Command("node", "-e", harness)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("node runtime validation failed: %v\noutput: %s", err, string(out))
		}
	}
}
