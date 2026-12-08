package proxy

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSidecarUI_RewriteHTMLAndCSS(t *testing.T) {
	prefix := "/gateway/sidecar-ui/swarm/swarm_board"
	rawHTML := `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <script src="/preload.js"></script>
  <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Google+Sans+Flex">
  <link rel="stylesheet" href="//cdn.example.com/external.css">
  <link rel="stylesheet" href="/styles.css">
  <link rel="stylesheet" href="/hive.css">
</head>
<body>
  <script src="/app.js"></script>
</body>
</html>`

	out := string(rewriteSidecarHTML([]byte(rawHTML), prefix))
	for _, want := range []string{
		`window.__MGY_SIDECAR_PREFIX__`,
		`src="/gateway/sidecar-ui/swarm/swarm_board/preload.js"`,
		`href="/gateway/sidecar-ui/swarm/swarm_board/styles.css"`,
		`href="/gateway/sidecar-ui/swarm/swarm_board/hive.css"`,
		`src="/gateway/sidecar-ui/swarm/swarm_board/app.js"`,
		`href="https://fonts.googleapis.com/css2?family=Google+Sans+Flex"`,
		`href="//cdn.example.com/external.css"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected rewritten HTML to contain %q\nactual:\n%s", want, out)
		}
	}

	shimIdx := strings.Index(out, "window.__MGY_SIDECAR_PREFIX__")
	preloadIdx := strings.Index(out, "/gateway/sidecar-ui/swarm/swarm_board/preload.js")
	if shimIdx < 0 || preloadIdx < 0 || shimIdx > preloadIdx {
		t.Fatalf("expected runtime shim before preload.js (shim=%d, preload=%d)", shimIdx, preloadIdx)
	}

	rawCSS := `body { background: url(/bg.png); font: url('/fonts/a.woff2'); ext: url("//cdn.example.com/x.png"); }`
	cssOut := string(rewriteSidecarCSS([]byte(rawCSS), prefix))
	if !strings.Contains(cssOut, `url(/gateway/sidecar-ui/swarm/swarm_board/bg.png)`) {
		t.Fatalf("expected unquoted CSS url rewritten, got: %s", cssOut)
	}
	if !strings.Contains(cssOut, `url('/gateway/sidecar-ui/swarm/swarm_board/fonts/a.woff2')`) {
		t.Fatalf("expected quoted CSS url rewritten, got: %s", cssOut)
	}
	if !strings.Contains(cssOut, `url("//cdn.example.com/x.png")`) {
		t.Fatalf("expected protocol-relative CSS url untouched, got: %s", cssOut)
	}
}

func TestSidecarUI_CookieFilterAndSetCookiePath(t *testing.T) {
	if !shouldStripSidecarCookie("agy_dt") || !shouldStripSidecarCookie("agy_sidecar_st") ||
		!shouldStripSidecarCookie("csrftoken") || !shouldStripSidecarCookie("mgy_lang") {
		t.Fatalf("expected gateway auth/csrf cookies to be stripped")
	}
	if shouldStripSidecarCookie("agy_sidecar_swarm_swarm_board") || shouldStripSidecarCookie("plugin_pref") {
		t.Fatalf("expected sidecar-owned cookies to be preserved")
	}

	rawSetCookie := "agy_sidecar_swarm_swarm_board=abc123; Path=/; HttpOnly; SameSite=Lax"
	rewritten := rewriteSidecarSetCookiePath(rawSetCookie, "/gateway/sidecar-ui/swarm/swarm_board")
	want := "agy_sidecar_swarm_swarm_board=abc123; Path=/gateway/sidecar-ui/swarm/swarm_board/; HttpOnly; SameSite=Lax"
	if rewritten != want {
		t.Fatalf("unexpected rewritten Set-Cookie:\ngot:  %q\nwant: %q", rewritten, want)
	}
}

func TestSidecarUI_PortMappingAndSSRFGuard(t *testing.T) {
	var seenCookie, seenToken, seenOrigin string
	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookie = r.Header.Get("Cookie")
		seenToken = r.URL.Query().Get("token")
		seenOrigin = r.Header.Get("Origin")
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Set-Cookie", "agy_sidecar_swarm_swarm_board=tok123; Path=/; HttpOnly; SameSite=Lax")
			w.Header().Set("X-Frame-Options", "DENY")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<!doctype html><html><head><script src="/preload.js"></script></head><body>ok</body></html>`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok:" + r.URL.Path))
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	invalidateSidecarUICache()
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{
						"sidecarId": "swarm/swarm_board",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
						"baseUrl":   "http://localhost:" + strconv.Itoa(sidecarPort) + "?token=secret-sidecar-tok",
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	// 1. Valid sidecar port redirects to canonical /gateway/sidecar-ui/<sidecarId>/
	reqPort := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/"+strconv.Itoa(sidecarPort)+"/?conversationId=c1&ticket=t1", nil)
	recPort := httptest.NewRecorder()
	p.HandleSidecarUI(recPort, reqPort)
	if recPort.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 for valid _port mapping, got %d", recPort.Code)
	}
	if loc := recPort.Header().Get("Location"); loc != "/gateway/sidecar-ui/swarm/swarm_board/?conversationId=c1" {
		t.Fatalf("unexpected _port redirect location: %q", loc)
	}

	// 2. Unknown / arbitrary loopback port must be rejected (anti-SSRF)
	reqBadPort := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/58900/", nil)
	recBadPort := httptest.NewRecorder()
	p.HandleSidecarUI(recBadPort, reqBadPort)
	if recBadPort.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for non-sidecar port, got %d", recBadPort.Code)
	}

	// 3. Proxied HTML rewrites asset paths, strips upstream X-Frame-Options, scopes Set-Cookie, preserves sidecar cookie, injects token
	reqHTML := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/swarm/swarm_board/?conversationId=c1", nil)
	reqHTML.Header.Set("Origin", "https://agy.example.com:4433")
	reqHTML.AddCookie(&http.Cookie{Name: "agy_dt", Value: "gw-secret"})
	reqHTML.AddCookie(&http.Cookie{Name: "agy_sidecar_swarm_swarm_board", Value: "tok123"})
	recHTML := httptest.NewRecorder()
	p.HandleSidecarUI(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("expected 200 for proxied sidecar HTML, got %d", recHTML.Code)
	}
	if recHTML.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("expected upstream X-Frame-Options stripped by proxy")
	}
	if sc := recHTML.Header().Get("Set-Cookie"); !strings.Contains(sc, "Path=/gateway/sidecar-ui/swarm/swarm_board/") {
		t.Fatalf("expected scoped Set-Cookie path, got %q", sc)
	}
	if !strings.Contains(seenCookie, "agy_sidecar_swarm_swarm_board=tok123") || strings.Contains(seenCookie, "agy_dt") {
		t.Fatalf("unexpected upstream Cookie header: %q", seenCookie)
	}
	if seenToken != "secret-sidecar-tok" {
		t.Fatalf("expected upstream token injected, got %q", seenToken)
	}
	if !strings.HasPrefix(seenOrigin, "http://localhost:") {
		t.Fatalf("expected upstream Origin rewritten to localhost sidecar origin, got %q", seenOrigin)
	}
	if !strings.Contains(recHTML.Body.String(), `/gateway/sidecar-ui/swarm/swarm_board/preload.js`) {
		t.Fatalf("expected rewritten preload.js in body, got %s", recHTML.Body.String())
	}
}

func TestDesktopSidecarIframeFixJS(t *testing.T) {
	if !strings.Contains(desktopSidecarIframeFixJS, "/gateway/sidecar-ui/_port/") ||
		!strings.Contains(desktopSidecarIframeFixJS, "HTMLIFrameElement") {
		t.Fatalf("desktopSidecarIframeFixJS missing expected iframe rewrite logic")
	}
}

func TestSidecarUI_RewriteSrcsetAndPreserveDataAttrs(t *testing.T) {
	prefix := "/gateway/sidecar-ui/swarm/swarm_board"
	rawHTML := `<!DOCTYPE html><html><head></head><body>
  <img src="/api/frame?conversationId=c1&amp;path=%2FUsers%2Fdemo%2Fshot.png&amp;seq=43"
       srcset="/img/a.png 1x, /img/w_400,h_300/b.png 2x, data:image/png;base64,iVBORw0KGgo= 3x"
       data-src="/must/stay/untouched.png"
       data-reel="{&quot;src&quot;:&quot;/api/frame?seq=43&quot;}">
  <video poster="/thumbs/p.jpg" src="/clips/v.mp4"></video>
  <object data="/svg/diagram.svg"></object>
</body></html>`

	out := string(rewriteSidecarHTML([]byte(rawHTML), prefix))
	for _, want := range []string{
		`src="/gateway/sidecar-ui/swarm/swarm_board/api/frame?conversationId=c1&amp;path=%2FUsers%2Fdemo%2Fshot.png&amp;seq=43"`,
		`srcset="/gateway/sidecar-ui/swarm/swarm_board/img/a.png 1x, /gateway/sidecar-ui/swarm/swarm_board/img/w_400,h_300/b.png 2x, data:image/png;base64,iVBORw0KGgo= 3x"`,
		`data-src="/must/stay/untouched.png"`,
		`data-reel="{&quot;src&quot;:&quot;/api/frame?seq=43&quot;}"`,
		`poster="/gateway/sidecar-ui/swarm/swarm_board/thumbs/p.jpg"`,
		`src="/gateway/sidecar-ui/swarm/swarm_board/clips/v.mp4"`,
		`data="/gateway/sidecar-ui/swarm/swarm_board/svg/diagram.svg"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected rewritten HTML to contain %q\nactual:\n%s", want, out)
		}
	}
}

func TestSidecarUI_RuntimeShimDOMImageAndInnerHTML(t *testing.T) {
	prefix := "/gateway/sidecar-ui/swarm/swarm_board"
	shimTag := sidecarRuntimeShimScript(prefix)
	for _, want := range []string{
		"HTMLImageElement",
		"HTMLScriptElement",
		"HTMLLinkElement",
		"HTMLSourceElement",
		"HTMLMediaElement",
		"HTMLIFrameElement",
		"rwSrcset",
		"innerHTML",
		"outerHTML",
		"insertAdjacentHTML",
		"MutationObserver",
	} {
		if !strings.Contains(shimTag, want) {
			t.Fatalf("sidecarRuntimeShimScript missing %q", want)
		}
	}

	// Execute the generated shim script in Node.js with mock DOM prototypes to verify
	// exact runtime behavior for img.src assignment, innerHTML insertion, srcset, and MutationObserver.
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH; skipping JS runtime verification")
	}
	jsBody := strings.TrimSuffix(strings.TrimPrefix(shimTag, "<script>"), "</script>")
	harness := `
const assert = require("assert");
const vm = require("vm");

function makeProto(props) {
  function Ctor(tag) { this.tagName = tag; this._props = {}; this._attrs = {}; }
  for (const p of props) {
    Object.defineProperty(Ctor.prototype, p, {
      configurable: true,
      enumerable: true,
      get() { return this._props[p] || ""; },
      set(v) { this._props[p] = v; }
    });
  }
  return Ctor;
}

function Element(tag) { this.tagName = tag || "DIV"; this._attrs = {}; this._html = ""; this._outer = ""; this._adj = []; }
Element.prototype.setAttribute = function(k, v) { this._attrs[k] = v; };
Element.prototype.getAttribute = function(k) { return this._attrs[k] || null; };
Element.prototype.setAttributeNS = function(ns, k, v) { this._attrs[ns + ":" + k] = v; };
Element.prototype.getAttributeNS = function(ns, k) { return this._attrs[ns + ":" + k] || null; };
Object.defineProperty(Element.prototype, "innerHTML", {
  configurable: true, enumerable: true,
  get() { return this._html; },
  set(v) { this._html = v; }
});
Object.defineProperty(Element.prototype, "outerHTML", {
  configurable: true, enumerable: true,
  get() { return this._outer; },
  set(v) { this._outer = v; }
});
Element.prototype.insertAdjacentHTML = function(pos, text) { this._adj.push({ pos, text }); };

const HTMLImageElement = makeProto(["src", "srcset"]);
const HTMLScriptElement = makeProto(["src"]);
const HTMLLinkElement = makeProto(["href"]);
const HTMLSourceElement = makeProto(["src", "srcset"]);
const HTMLMediaElement = makeProto(["src"]);
const HTMLVideoElement = makeProto(["poster"]);
const HTMLIFrameElement = makeProto(["src"]);
const HTMLEmbedElement = makeProto(["src"]);
const HTMLObjectElement = makeProto(["data"]);
const HTMLFormElement = makeProto(["action"]);

let observerCb = null;
class MutationObserver {
  constructor(cb) { observerCb = cb; }
  observe() {}
}

const sandbox = {
  URL,
  location: { href: "https://agy.example.com:4433/gateway/sidecar-ui/swarm/swarm_board/?conversationId=c1", host: "agy.example.com:4433" },
  navigator: {},
  document: { documentElement: { nodeType: 1, tagName: "HTML", getAttribute: () => null, querySelectorAll: () => [] }, addEventListener() {} },
  Element,
  HTMLImageElement,
  HTMLScriptElement,
  HTMLLinkElement,
  HTMLSourceElement,
  HTMLMediaElement,
  HTMLVideoElement,
  HTMLIFrameElement,
  HTMLEmbedElement,
  HTMLObjectElement,
  HTMLFormElement,
  MutationObserver,
};
sandbox.window = sandbox;

vm.runInNewContext(` + strconv.Quote(jsBody) + `, sandbox);

const P = "/gateway/sidecar-ui/swarm/swarm_board";

// 1. HTMLImageElement.prototype.src & srcset setters (Swarm scrub + fullscreen lightbox)
const img = new HTMLImageElement("IMG");
img.src = "/api/frame?conversationId=40b51ef5&path=%2FUsers%2Fdemo%2Fdesktop.png&seq=43";
assert.strictEqual(img.src, P + "/api/frame?conversationId=40b51ef5&path=%2FUsers%2Fdemo%2Fdesktop.png&seq=43");
// Idempotent when already prefixed
img.src = img.src;
assert.strictEqual(img.src, P + "/api/frame?conversationId=40b51ef5&path=%2FUsers%2Fdemo%2Fdesktop.png&seq=43");
// Same-host absolute URL rewritten, external / blob / data untouched
img.src = "https://agy.example.com:4433/api/frame?seq=1";
assert.strictEqual(img.src, "https://agy.example.com:4433" + P + "/api/frame?seq=1");
img.src = "blob:https://agy.example.com:4433/abc-123";
assert.strictEqual(img.src, "blob:https://agy.example.com:4433/abc-123");
img.src = "data:image/png;base64,iVBORw0KGgo=";
assert.strictEqual(img.src, "data:image/png;base64,iVBORw0KGgo=");
img.src = "https://cdn.example.com/pic.png";
assert.strictEqual(img.src, "https://cdn.example.com/pic.png");
img.srcset = "/img/1.png 1x, /img/2.png 2x, data:image/png;base64,AAA 3x";
assert.strictEqual(img.srcset, P + "/img/1.png 1x, " + P + "/img/2.png 2x, data:image/png;base64,AAA 3x");

// 2. Other element prototype setters
const scr = new HTMLScriptElement("SCRIPT");
scr.src = "/chunk.js";
assert.strictEqual(scr.src, P + "/chunk.js");
const lnk = new HTMLLinkElement("LINK");
lnk.href = "/extra.css";
assert.strictEqual(lnk.href, P + "/extra.css");
const srcEl = new HTMLSourceElement("SOURCE");
srcEl.src = "/vid.mp4";
srcEl.srcset = "/pic.webp 1x";
assert.strictEqual(srcEl.src, P + "/vid.mp4");
assert.strictEqual(srcEl.srcset, P + "/pic.webp 1x");
const med = new HTMLMediaElement("AUDIO");
med.src = "/beep.mp3";
assert.strictEqual(med.src, P + "/beep.mp3");
const ifr = new HTMLIFrameElement("IFRAME");
ifr.src = "/subframe";
assert.strictEqual(ifr.src, P + "/subframe");

// 3. Element.prototype.innerHTML (Swarm Overview reelCard + openReel filmstrip)
const host = new Element("DIV");
host.innerHTML = '<section class="o2-reel" data-reel="{&quot;src&quot;:&quot;/api/frame?seq=43&quot;}"><div class="o2-rstage"><img class="o2-rnow" src="/api/frame?conversationId=c1&amp;path=%2FUsers%2Fdemo%2Fdesktop.png&amp;seq=43" alt=""><img class="o2-rimg" data-src="/keep" src="/api/frame?conversationId=c1&amp;seq=43" alt="a &gt; b"></div></section>';
assert(host.innerHTML.includes('data-reel="{&quot;src&quot;:&quot;/api/frame?seq=43&quot;}"'), "data-reel JSON must stay intact");
assert(host.innerHTML.includes('data-src="/keep"'), "data-src must stay intact");
assert(host.innerHTML.includes('class="o2-rnow" src="' + P + '/api/frame?conversationId=c1&amp;path=%2FUsers%2Fdemo%2Fdesktop.png&amp;seq=43"'), "o2-rnow src must be rewritten");
assert(host.innerHTML.includes('src="' + P + '/api/frame?conversationId=c1&amp;seq=43"'), "o2-rimg src must be rewritten");

// 4. insertAdjacentHTML & outerHTML
host.insertAdjacentHTML("beforeend", '<img src="/api/frame?seq=99" srcset="/a.png 1x, /b.png 2x">');
assert(host._adj[0].text.includes('src="' + P + '/api/frame?seq=99"'));
assert(host._adj[0].text.includes('srcset="' + P + '/a.png 1x, ' + P + '/b.png 2x"'));

// 5. MutationObserver fallback fixes dynamically added DOM img nodes (e.g. DOMParser / cloneNode)
assert(typeof observerCb === "function", "MutationObserver must be registered");
const orphanImg = new Element("IMG");
orphanImg.nodeType = 1;
orphanImg._attrs.src = "/api/frame?seq=77";
orphanImg._attrs.srcset = "/x.png 1x, /y.png 2x";
observerCb([{ type: "childList", addedNodes: [orphanImg] }]);
assert.strictEqual(orphanImg._attrs.src, P + "/api/frame?seq=77");
assert.strictEqual(orphanImg._attrs.srcset, P + "/x.png 1x, " + P + "/y.png 2x");
`
	cmd := exec.Command(nodeBin, "-e", harness)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("sidecar runtime shim JS harness failed: %v\noutput:\n%s", runErr, string(out))
	}
}

func TestSidecarUI_ProxyPNGFrameAndEncodedPath(t *testing.T) {
	// Minimal valid 1x1 PNG payload
	fakePNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}
	wantShotPath := "/Users/demo/.gemini/antigravity/brain/ecd8f9a8-98d4-4e6d-aea6-6ddad913af59/desktop_final_projects_verified.png"

	var gotConv, gotPath, gotSeq, gotRawURI string
	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRawURI = r.RequestURI
		if r.URL.Path == "/api/frame" {
			gotConv = r.URL.Query().Get("conversationId")
			gotPath = r.URL.Query().Get("path")
			gotSeq = r.URL.Query().Get("seq")
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "private, max-age=3600")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(fakePNG)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/files/") {
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(fakePNG)
			return
		}
		http.NotFound(w, r)
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	invalidateSidecarUICache()
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{
						"sidecarId": "swarm/swarm_board",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
						"baseUrl":   "http://localhost:" + strconv.Itoa(sidecarPort) + "?token=tok-frame",
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	// 1. Proxied /api/frame returns HTTP 200 + image/png + exact PNG bytes and lossless path query param
	frameURL := "/gateway/sidecar-ui/swarm/swarm_board/api/frame?conversationId=40b51ef5-cc84-4550-b2c0-6b54fc3b9ea0&path=" +
		url.QueryEscape(wantShotPath) + "&seq=43"
	req := httptest.NewRequest(http.MethodGet, frameURL, nil)
	rec := httptest.NewRecorder()
	p.HandleSidecarUI(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for proxied /api/frame, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected Content-Type image/png, got %q", ct)
	}
	if !bytes.Equal(rec.Body.Bytes(), fakePNG) {
		t.Fatalf("proxied PNG bytes corrupted (got %d bytes, want %d bytes)", rec.Body.Len(), len(fakePNG))
	}
	if gotConv != "40b51ef5-cc84-4550-b2c0-6b54fc3b9ea0" || gotPath != wantShotPath || gotSeq != "43" {
		t.Fatalf("upstream query mismatch: conv=%q path=%q seq=%q", gotConv, gotPath, gotSeq)
	}

	// 2. Percent-encoded slash (%2F) inside sub-path is preserved when forwarded upstream
	encReq := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/swarm/swarm_board/files/dir%2Fshot.png", nil)
	encRec := httptest.NewRecorder()
	p.HandleSidecarUI(encRec, encReq)
	if encRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for encoded sub-path, got %d", encRec.Code)
	}
	if !strings.HasPrefix(gotRawURI, "/files/dir%2Fshot.png") {
		t.Fatalf("expected upstream RequestURI to preserve %%2F, got %q", gotRawURI)
	}
}

func TestApplyModelToCascadeConfig_StripsPlanExecuteMixin(t *testing.T) {
	cfgObj := map[string]interface{}{
		"plannerConfig": map[string]interface{}{
			"planModel": "MODEL_PLACEHOLDER_M535",
			"modelName": "gemini-pro-orchestrator-neon-xhigh",
			"planExecuteConfig": map[string]interface{}{
				"executionModel": "MODEL_PLACEHOLDER_M525",
			},
			"declarativeMixinConfig": map[string]interface{}{
				"tools": []interface{}{
					map[string]interface{}{"name": "read_file", "builtin": true},
					map[string]interface{}{"name": "enter_plan_mode", "builtin": true},
					map[string]interface{}{"name": "exit_plan_mode", "builtin": true},
				},
				"preInvocationHooks": []interface{}{
					map[string]interface{}{"name": "message_delivery", "builtin": true},
					map[string]interface{}{"name": "plan_mode_review", "builtin": true},
				},
				"preToolHooks": []interface{}{
					map[string]interface{}{"name": "auto_run_safety_gate", "builtin": true},
					map[string]interface{}{"name": "plan_mode_gate", "builtin": true},
				},
				"promptSections": []interface{}{
					map[string]interface{}{"builtinName": "identity"},
					map[string]interface{}{"builtinName": "plan_execute_protocol"},
				},
			},
		},
	}

	out := applyModelToCascadeConfig(cfgObj, "MODEL_PLACEHOLDER_M535", "gemini-4-neon-xhigh")
	if cascadeConfigHasPlanExecute(out) {
		t.Fatalf("expected planExecuteConfig cleared when switching to regular model")
	}
	if cascadeConfigHasPlanExecuteMixin(out) {
		t.Fatalf("expected Plan & Execute mixin components stripped when switching to regular model")
	}

	outMap := out.(map[string]interface{})
	pCfg := outMap["plannerConfig"].(map[string]interface{})
	if _, exists := pCfg["declarativeMixinConfig"]; exists {
		t.Fatalf("expected server-expanded declarativeMixinConfig removed when switching to regular model, got %#v", pCfg["declarativeMixinConfig"])
	}

	// Switching back to Orchestrator should populate planExecuteConfig and drop stale stripped declarativeMixinConfig.
	liveModels.setWithOrchestrator(
		nil,
		map[string]ModelOption{},
		map[string]ModelOption{},
		"",
		map[string]orchestratorSpec{
			"gemini-pro-orchestrator-neon-xhigh": {
				ID:               "gemini-pro-orchestrator-neon-xhigh",
				PlannerModelID:   "gemini-4-neon-xhigh",
				PlannerEnum:      "MODEL_PLACEHOLDER_M535",
				ExecutionModelID: "gemini-4-hydrogen-high",
				ExecutionEnum:    "MODEL_PLACEHOLDER_M525",
			},
		},
		map[string]string{"MODEL_PLACEHOLDER_M535": "gemini-pro-orchestrator-neon-xhigh"},
	)
	outBack := applyModelToCascadeConfig(out, "", "gemini-pro-orchestrator-neon-xhigh")
	if !cascadeConfigHasPlanExecute(outBack) {
		t.Fatalf("expected planExecuteConfig populated when switching back to Orchestrator")
	}
	pCfgBack := outBack.(map[string]interface{})["plannerConfig"].(map[string]interface{})
	if _, exists := pCfgBack["declarativeMixinConfig"]; exists {
		t.Fatalf("expected stale stripped declarativeMixinConfig removed when switching back to Orchestrator")
	}
}

func TestParseMcpAppURIDetailAndBridge(t *testing.T) {
	explicit, hostFallback, clean := parseMcpAppURIDetail("ui://stitch.googleapis.com/project-viewer?serverName=stitch")
	if explicit != "stitch" || hostFallback != "stitch.googleapis.com" || clean != "ui://stitch.googleapis.com/project-viewer" {
		t.Fatalf("unexpected detail parse: explicit=%q host=%q clean=%q", explicit, hostFallback, clean)
	}

	explicit2, host2, clean2 := parseMcpAppURIDetail("ui://stitch.googleapis.com/project-viewer?id=42&serverName=stitch")
	if explicit2 != "stitch" || host2 != "stitch.googleapis.com" || clean2 != "ui://stitch.googleapis.com/project-viewer?id=42" {
		t.Fatalf("unexpected detail parse with extra query: explicit=%q host=%q clean=%q", explicit2, host2, clean2)
	}

	var gotURIs []string
	var gotServers []string
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasSuffix(r.URL.Path, "/GetMcpAppResource") {
			uriVal, _ := body["uri"].(string)
			snVal, _ := body["serverName"].(string)
			gotURIs = append(gotURIs, uriVal)
			gotServers = append(gotServers, snVal)
			if uriVal != "ui://stitch.googleapis.com/project-viewer" || snVal != "stitch" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"unknown","message":"Requested entity was not found."}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"contents":[{"uri":"ui://stitch.googleapis.com/project-viewer","mimeType":"text/html","text":"<div>Stitch Viewer</div>"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	// 1. /api/v1/files/content?uri=ui://stitch.googleapis.com/project-viewer?serverName=stitch
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri=ui%3A%2F%2Fstitch.googleapis.com%2Fproject-viewer%3FserverName%3Dstitch", nil)
	rec1 := httptest.NewRecorder()
	p.HandleFileContent(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("HandleFileContent expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	var fc FileContentResult
	if err := json.Unmarshal(rec1.Body.Bytes(), &fc); err != nil {
		t.Fatalf("unmarshal FileContentResult: %v", err)
	}
	if fc.Content != "<div>Stitch Viewer</div>" {
		t.Fatalf("unexpected content: %q", fc.Content)
	}
	if fc.Filename != "project-viewer" {
		t.Fatalf("expected clean filename project-viewer, got %q", fc.Filename)
	}
	if len(gotURIs) == 0 || gotURIs[0] != "ui://stitch.googleapis.com/project-viewer" || gotServers[0] != "stitch" {
		t.Fatalf("unexpected upstream GetMcpAppResource payload: uris=%v servers=%v", gotURIs, gotServers)
	}

	// 2. HandleMcpApp /gateway/mcp/app/resource with host != serverName must NOT false-403.
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/resource", strings.NewReader(`{"uri":"ui://stitch.googleapis.com/project-viewer","serverName":"stitch"}`))
	rec2 := httptest.NewRecorder()
	p.HandleMcpApp(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("HandleMcpApp expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}

	// 3. Explicit query serverName mismatch with payload serverName MUST return 403.
	req3 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/resource", strings.NewReader(`{"uri":"ui://stitch.googleapis.com/project-viewer?serverName=stitch","serverName":"other"}`))
	rec3 := httptest.NewRecorder()
	p.HandleMcpApp(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("HandleMcpApp expected 403 on explicit mismatch, got %d: %s", rec3.Code, rec3.Body.String())
	}
}

func TestMcpAppHostWrapperContextAndToolCallBridge(t *testing.T) {
	// Reset local test entries safely via unique values
	step1 := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_MCP_TOOL",
		Status: "CORTEX_STEP_STATUS_DONE",
		McpTool: &struct {
			ServerName    string `json:"serverName,omitempty"`
			ToolName      string `json:"toolName,omitempty"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
			ToolCall      *struct {
				ID            string `json:"id,omitempty"`
				Name          string `json:"name,omitempty"`
				ArgumentsJson string `json:"argumentsJson,omitempty"`
			} `json:"toolCall,omitempty"`
			ResultString string `json:"resultString,omitempty"`
			AppView      *struct {
				ResourceURI        string `json:"resourceUri,omitempty"`
				CallToolResultJSON string `json:"callToolResultJson,omitempty"`
			} `json:"appView,omitempty"`
		}{
			ServerName:    "stitch",
			ToolName:      "generate_screen_from_text",
			ArgumentsJson: `{"projectId":"proj-1","prompt":"hi</script>"}`,
			AppView: &struct {
				ResourceURI        string `json:"resourceUri,omitempty"`
				CallToolResultJSON string `json:"callToolResultJson,omitempty"`
			}{
				ResourceURI:        "ui://stitch.googleapis.com/project-viewer",
				CallToolResultJSON: `{"structuredContent":{"projectId":"proj-1","outputComponents":[{"design":{"screens":[{"id":"scr-1"}]}}]}}`,
			},
		},
	}
	step2 := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_MCP_TOOL",
		Status: "CORTEX_STEP_STATUS_DONE",
		McpTool: &struct {
			ServerName    string `json:"serverName,omitempty"`
			ToolName      string `json:"toolName,omitempty"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
			ToolCall      *struct {
				ID            string `json:"id,omitempty"`
				Name          string `json:"name,omitempty"`
				ArgumentsJson string `json:"argumentsJson,omitempty"`
			} `json:"toolCall,omitempty"`
			ResultString string `json:"resultString,omitempty"`
			AppView      *struct {
				ResourceURI        string `json:"resourceUri,omitempty"`
				CallToolResultJSON string `json:"callToolResultJson,omitempty"`
			} `json:"appView,omitempty"`
		}{
			ServerName:    "stitch",
			ToolName:      "generate_screen_from_text",
			ArgumentsJson: `{"projectId":"proj-1","prompt":"setup"}`,
			AppView: &struct {
				ResourceURI        string `json:"resourceUri,omitempty"`
				CallToolResultJSON string `json:"callToolResultJson,omitempty"`
			}{
				ResourceURI:        "ui://stitch.googleapis.com/project-viewer",
				CallToolResultJSON: `{"structuredContent":{"projectId":"proj-1","outputComponents":[{"design":{"screens":[{"id":"scr-2"}]}}]}}`,
			},
		},
	}

	msgs, _ := buildTrajectoryMessagesWithCascade([]TrajectoryStep{step1, step2}, "cas-stitch-1")
	if len(msgs) != 1 || msgs[0].Type != "tools" || len(msgs[0].ToolDetails) != 2 {
		t.Fatalf("expected 2 MCP tool steps collapsed into 1 single-line tools group, got %+v", msgs)
	}
	if msgs[0].ToolDetails[0].Title != "generate_screen_from_text" || msgs[0].ToolDetails[1].Title != "generate_screen_from_text" {
		t.Fatalf("expected tool titles preserved, got %+v", msgs[0].ToolDetails)
	}
	// Context cache is still populated per (cascade, step) for explicit/on-demand MCP App rendering
	embedURI := "ui://stitch.googleapis.com/project-viewer?serverName=stitch&mgyCascade=cas-stitch-1&mgyStep=0"

	var capturedCallPayload map[string]interface{}
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"html":"<!DOCTYPE html><html><head><title>Stitch Project Viewer</title></head><body><div id='root'></div><script>console.log('app');</script></body></html>"}`))
		case strings.HasSuffix(r.URL.Path, "/CallMcpAppTool"):
			capturedCallPayload = body
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"callToolResultJson":"{\"content\":[{\"type\":\"text\",\"text\":\"{\\\"title\\\":\\\"Admin\\\"}\"}],\"structuredContent\":{\"title\":\"Admin\"}}"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// 1. /api/v1/files/content returns Host Wrapper HTML with safe inline JSON & tool-result delivery
	reqFC := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+strings.ReplaceAll(embedURI, "&", "%26"), nil)
	recFC := httptest.NewRecorder()
	p.HandleFileContent(recFC, reqFC)
	if recFC.Code != http.StatusOK {
		t.Fatalf("HandleFileContent status=%d body=%s", recFC.Code, recFC.Body.String())
	}
	var fc FileContentResult
	if err := json.Unmarshal(recFC.Body.Bytes(), &fc); err != nil {
		t.Fatalf("unmarshal FileContentResult: %v", err)
	}
	if !strings.Contains(fc.Content, `id="mgy-mcp-app-host-wrapper"`) ||
		!strings.Contains(fc.Content, "ui/initialize") ||
		!strings.Contains(fc.Content, "ui/notifications/tool-result") ||
		!strings.Contains(fc.Content, `"scr-1"`) {
		t.Fatalf("expected Host Wrapper HTML with embedded tool-result, got: %.500s", fc.Content)
	}
	if strings.Contains(fc.Content, `hi</script>`) {
		t.Fatalf("raw </script> must be escaped inside inline JSON")
	}

	// 2. /gateway/mcp/app/call maps appUri/arguments -> appResourceUri/argumentsJson/cascadeId and unwraps callToolResultJson
	callBody := map[string]interface{}{
		"toolName":   "get_project",
		"arguments":  map[string]interface{}{"name": "projects/proj-1"},
		"appUri":     embedURI,
		"serverName": "stitch",
	}
	callBytes, _ := json.Marshal(callBody)
	reqCall := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/call", strings.NewReader(string(callBytes)))
	recCall := httptest.NewRecorder()
	p.HandleMcpApp(recCall, reqCall)
	if recCall.Code != http.StatusOK {
		t.Fatalf("HandleMcpApp call status=%d body=%s", recCall.Code, recCall.Body.String())
	}
	if capturedCallPayload["appResourceUri"] != "ui://stitch.googleapis.com/project-viewer" {
		t.Fatalf("expected appResourceUri cleaned, got %v", capturedCallPayload["appResourceUri"])
	}
	if capturedCallPayload["argumentsJson"] != `{"name":"projects/proj-1"}` {
		t.Fatalf("expected argumentsJson stringified, got %v", capturedCallPayload["argumentsJson"])
	}
	if capturedCallPayload["cascadeId"] != "cas-stitch-1" {
		t.Fatalf("expected cascadeId hydrated from ctx cache, got %v", capturedCallPayload["cascadeId"])
	}
	var unwrapped map[string]interface{}
	if err := json.Unmarshal(recCall.Body.Bytes(), &unwrapped); err != nil {
		t.Fatalf("unmarshal unwrapped CallToolResult: %v", err)
	}
	if _, hasSC := unwrapped["structuredContent"]; !hasSC {
		t.Fatalf("expected unwrapped CallToolResult with structuredContent, got %s", recCall.Body.String())
	}
}

func TestMcpAppHostWrapper_HtmlEscapedURI_Step430Enrich_AndFrameRoute(t *testing.T) {
	// 1. HTML-entity-escaped URIs (&amp; / &amp;amp;) must preserve mgyAppCtx, mgyCascade, mgyStep and clean URI.
	rawAmpURI := "ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyAppCtx=ctx430&amp;mgyCascade=cas-amp-1&amp;mgyStep=430"
	if got := extractMcpAppCtxID(rawAmpURI); got != "ctx430" {
		t.Fatalf("extractMcpAppCtxID(&amp;) = %q, want ctx430", got)
	}
	gotCid, gotStep, hasStep := extractMcpAppCascadeAndStep(rawAmpURI)
	if gotCid != "cas-amp-1" || !hasStep || gotStep != 430 {
		t.Fatalf("extractMcpAppCascadeAndStep(&amp;) = (%q, %d, %v), want (cas-amp-1, 430, true)", gotCid, gotStep, hasStep)
	}
	expSrv, hostFb, cleanURI := parseMcpAppURIDetail(rawAmpURI)
	if expSrv != "stitch" || hostFb != "stitch.googleapis.com" || cleanURI != "ui://stitch.googleapis.com/project-viewer" {
		t.Fatalf("parseMcpAppURIDetail(&amp;) = (%q, %q, %q)", expSrv, hostFb, cleanURI)
	}

	doubleAmpURI := "ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;amp;mgyAppCtx=ctx433&amp;amp;mgyStep=433"
	if got := extractMcpAppCtxID(doubleAmpURI); got != "ctx433" {
		t.Fatalf("extractMcpAppCtxID(&amp;amp;) = %q, want ctx433", got)
	}

	// 2. Step 430 (create_design_system_from_design_md): tool-result has only assetId, tool-input has projectId.
	step430Args := `{"deviceType":"DESKTOP","projectId":"12756483427929584526"}`
	step430Res := `{"_meta":{"ui":{"resourceUri":"ui://stitch.googleapis.com/project-viewer"}},"content":[{"type":"text","text":"{\"assetId\":\"7abcc001\"}"}],"structuredContent":{"assetId":"7abcc001"}}`
	enriched := normalizeMcpAppToolResultForHost(step430Args, step430Res)
	var enrichedObj map[string]interface{}
	if err := json.Unmarshal([]byte(enriched), &enrichedObj); err != nil {
		t.Fatalf("unmarshal enriched Step 430 result: %v", err)
	}
	sc, _ := enrichedObj["structuredContent"].(map[string]interface{})
	if sc == nil || sc["projectId"] != "12756483427929584526" || sc["assetId"] != "7abcc001" {
		t.Fatalf("expected structuredContent enriched with projectId while keeping assetId, got: %#v", sc)
	}

	// Error results must NOT be mutated.
	errRes := normalizeMcpAppToolResultForHost(step430Args, `{"isError":true,"content":[{"type":"text","text":"boom"}]}`)
	if strings.Contains(errRes, "12756483427929584526") {
		t.Fatalf("isError tool-result must not be enriched with projectId: %s", errRes)
	}

	// 3. Wrap HTML assertions: postMessage un-hijack, Android bridge names, resize min 160, fullscreen & PWA resize, theme class.
	wrappedDark := wrapMcpAppHostHTMLWithTheme(
		`<!DOCTYPE html><html><head><title>Stitch Project Viewer</title></head><body><div id="root"></div><script></script></body></html>`,
		&mcpAppEmbedContext{
			ServerName:         "stitch",
			ResourceURI:        "ui://stitch.googleapis.com/project-viewer",
			ToolName:           "create_design_system_from_design_md",
			ArgumentsJSON:      step430Args,
			CallToolResultJSON: step430Res,
		},
		"dark",
	)
	for _, want := range []string{
		`<html lang="en" class="dark">`,
		`function handleChildMessage(msg)`,
		`window.postMessage = function(data)`,
		`window.AndroidAgentEmbedBridge`,
		`AndroidAgentEmbedBridge.postSize`,
		`mgy:embed-resize`,
		`Math.max(160, Math.min(Math.ceil(h), 520))`,
		`window.innerHeight >= 600`,
		`"100vh"`,
		`"projectId":"12756483427929584526"`,
	} {
		if !strings.Contains(wrappedDark, want) {
			t.Fatalf("wrappedDark missing expected token %q", want)
		}
	}

	// 4. Cold-cache hydration by (cascadeID, stepIndex) + GET/HEAD /gateway/mcp/app/frame + &amp; in /api/v1/files/content.
	// Seed an unrelated latestByKey entry first to verify exact (cascadeID, stepIndex) lookup hydrates instead of returning stale latestByKey.
	mcpAppCtxCache.Put(mcpAppEmbedContext{
		ServerName:         "stitch",
		ResourceURI:        "ui://stitch.googleapis.com/project-viewer",
		ToolName:           "generate_screen_from_text",
		CascadeID:          "cas-other",
		StepIndex:          99,
		HasStepIndex:       true,
		ArgumentsJSON:      `{"projectId":"other-proj"}`,
		CallToolResultJSON: `{"structuredContent":{"projectId":"other-proj","outputComponents":[]}}`,
	})

	var trajHits int
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"html":"<!DOCTYPE html><html><head><title>Stitch Project Viewer</title></head><body><div id='root'></div><script></script></body></html>"}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			trajHits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"trajectory": {
					"cascadeId": "cas-cold-430",
					"steps": [
						{
							"type": "CORTEX_STEP_TYPE_MCP_TOOL",
							"status": "CORTEX_STEP_STATUS_DONE",
							"mcpTool": {
								"serverName": "stitch",
								"toolCall": {"name": "create_design_system_from_design_md", "argumentsJson": "{\"projectId\":\"12756483427929584526\"}"},
								"appView": {"resourceUri": "ui://stitch.googleapis.com/project-viewer", "callToolResultJson": "{\"content\":[{\"type\":\"text\",\"text\":\"{\\\"assetId\\\":\\\"asset-step0\\\"}\"}],\"structuredContent\":{\"assetId\":\"asset-step0\"}}"}
							}
						},
						{
							"type": "CORTEX_STEP_TYPE_MCP_TOOL",
							"status": "CORTEX_STEP_STATUS_DONE",
							"mcpTool": {
								"serverName": "stitch",
								"toolCall": {"name": "generate_screen_from_text", "argumentsJson": "{\"projectId\":\"12756483427929584526\",\"prompt\":\"screen-step1\"}"},
								"appView": {"resourceUri": "ui://stitch.googleapis.com/project-viewer", "callToolResultJson": "{\"structuredContent\":{\"projectId\":\"12756483427929584526\",\"outputComponents\":[{\"design\":{\"screens\":[{\"id\":\"scr-step1\"}]}}]}}"}
							}
						}
					]
				}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// 4a. GET /gateway/mcp/app/frame with mgyStep=0 & cascade_id=cas-cold-430 hydrates cold cache and returns step 0 enriched with projectId!
	frameURI := "ui://stitch.googleapis.com/project-viewer?serverName=stitch&mgyStep=0"
	reqFrame := httptest.NewRequest(http.MethodGet, "/gateway/mcp/app/frame?uri="+strings.ReplaceAll(strings.ReplaceAll(frameURI, ":", "%3A"), "&", "%26")+"&cascade_id=cas-cold-430&theme=dark", nil)
	recFrame := httptest.NewRecorder()
	p.HandleMcpApp(recFrame, reqFrame)
	if recFrame.Code != http.StatusOK {
		t.Fatalf("/gateway/mcp/app/frame status=%d body=%s", recFrame.Code, recFrame.Body.String())
	}
	if ct := recFrame.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected text/html Content-Type, got %q", ct)
	}
	if cc := recFrame.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	if trajHits == 0 {
		t.Fatalf("expected cold exact lookup to hydrate cascade trajectory")
	}
	bodyFrame := recFrame.Body.String()
	if !strings.Contains(bodyFrame, `<html lang="en" class="dark">`) ||
		!strings.Contains(bodyFrame, `"asset-step0"`) ||
		!strings.Contains(bodyFrame, `"projectId":"12756483427929584526"`) ||
		strings.Contains(bodyFrame, `"other-proj"`) {
		t.Fatalf("unexpected /gateway/mcp/app/frame HTML for step 0: %.600s", bodyFrame)
	}

	// 4b. HEAD /gateway/mcp/app/frame returns 200 with empty body.
	reqHead := httptest.NewRequest(http.MethodHead, "/gateway/mcp/app/frame?uri="+strings.ReplaceAll(strings.ReplaceAll(frameURI, ":", "%3A"), "&", "%26")+"&cascade_id=cas-cold-430", nil)
	recHead := httptest.NewRecorder()
	p.HandleMcpApp(recHead, reqHead)
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 {
		t.Fatalf("HEAD /gateway/mcp/app/frame status=%d bodyLen=%d", recHead.Code, recHead.Body.Len())
	}

	// 4c. Invalid method / non-ui URI / serverName mismatch on /gateway/mcp/app/frame.
	recMethod := httptest.NewRecorder()
	p.HandleMcpApp(recMethod, httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/frame?uri=ui://stitch/v", nil))
	if recMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /gateway/mcp/app/frame expected 405, got %d", recMethod.Code)
	}
	recBadURI := httptest.NewRecorder()
	p.HandleMcpApp(recBadURI, httptest.NewRequest(http.MethodGet, "/gateway/mcp/app/frame?uri=https://evil.example", nil))
	if recBadURI.Code != http.StatusBadRequest {
		t.Fatalf("non-ui:// /gateway/mcp/app/frame expected 400, got %d", recBadURI.Code)
	}
	recMismatch := httptest.NewRecorder()
	p.HandleMcpApp(recMismatch, httptest.NewRequest(http.MethodGet, "/gateway/mcp/app/frame?uri=ui%3A%2F%2Fstitch.googleapis.com%2Fproject-viewer%3FserverName%3Dstitch&serverName=other", nil))
	if recMismatch.Code != http.StatusForbidden {
		t.Fatalf("mismatched serverName /gateway/mcp/app/frame expected 403, got %d", recMismatch.Code)
	}

	// 4d. iOS /api/v1/files/content request with literal &amp; and NO cascade_id query param still resolves exact step 0 via mgyCascade + mgyStep!
	iosAmpURI := "ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyCascade=cas-cold-430&amp;mgyStep=0"
	reqIOS := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(iosAmpURI, ":", "%3A"), "&", "%26"), ";", "%3B"), nil)
	recIOS := httptest.NewRecorder()
	p.HandleFileContent(recIOS, reqIOS)
	if recIOS.Code != http.StatusOK {
		t.Fatalf("iOS &amp; /api/v1/files/content status=%d body=%s", recIOS.Code, recIOS.Body.String())
	}
	var iosFC FileContentResult
	if err := json.Unmarshal(recIOS.Body.Bytes(), &iosFC); err != nil {
		t.Fatalf("unmarshal ios FileContentResult: %v", err)
	}
	if !strings.Contains(iosFC.Content, `"asset-step0"`) || !strings.Contains(iosFC.Content, `"projectId":"12756483427929584526"`) {
		t.Fatalf("expected iOS &amp; request to hit exact step 0 with enriched projectId, got: %.600s", iosFC.Content)
	}
}

func TestMcpAppHostWrapper_SlowToolCallAndHydrationExceedingMediumClientTimeout(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		// Sleep longer than mediumClient.Timeout (40ms), but well within handler ctx timeout.
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/CallMcpAppTool"):
			_, _ = w.Write([]byte(`{"callToolResultJson":"{\"content\":[{\"type\":\"text\",\"text\":\"{\\\"image\\\":\\\"iVBORw0KGgo=\\\"}\"}]}"}`))
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			_, _ = w.Write([]byte(`{"html":"<!DOCTYPE html><html><head><title>Stitch</title></head><body><script></script></body></html>"}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"cas-slow-hyd","steps":[{"type":"CORTEX_STEP_TYPE_MCP_TOOL","status":"CORTEX_STEP_STATUS_DONE","mcpTool":{"serverName":"stitch","toolCall":{"name":"generate_screen_from_text","argumentsJson":"{\"projectId\":\"slow-proj\"}"},"appView":{"resourceUri":"ui://stitch.googleapis.com/project-viewer","callToolResultJson":"{\"structuredContent\":{\"projectId\":\"slow-proj\",\"outputComponents\":[]}}"}}}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	// Simulate production's distinct mediumClient (10s cap) vs longClient/streamClient (long/no cap)
	// without mutating shared srv.Client() pointer used by longClient.
	mc := *p.mediumClient
	mc.Timeout = 40 * time.Millisecond
	p.mediumClient = &mc

	// 1. Slow /gateway/mcp/app/call (e.g. download_file) must NOT be aborted by mediumClient.Timeout.
	reqCall := httptest.NewRequest(
		http.MethodPost,
		"/gateway/mcp/app/call",
		strings.NewReader(`{"toolName":"download_file","arguments":{"name":"projects/1/files/img"},"appUri":"ui://stitch.googleapis.com/project-viewer?serverName=stitch","serverName":"stitch"}`),
	)
	recCall := httptest.NewRecorder()
	p.HandleMcpApp(recCall, reqCall)
	if recCall.Code != http.StatusOK {
		t.Fatalf("slow /gateway/mcp/app/call expected 200, got %d: %s", recCall.Code, recCall.Body.String())
	}
	if !strings.Contains(recCall.Body.String(), "iVBORw0KGgo=") {
		t.Fatalf("unexpected slow download_file body: %s", recCall.Body.String())
	}

	// 2. Slow /gateway/mcp/app/frame (GetMcpAppResource + cold GetCascadeTrajectory hydration) must also succeed.
	reqFrame := httptest.NewRequest(
		http.MethodGet,
		"/gateway/mcp/app/frame?uri=ui%3A%2F%2Fstitch.googleapis.com%2Fproject-viewer%3FserverName%3Dstitch%26mgyStep%3D0&cascade_id=cas-slow-hyd",
		nil,
	)
	recFrame := httptest.NewRecorder()
	p.HandleMcpApp(recFrame, reqFrame)
	if recFrame.Code != http.StatusOK {
		t.Fatalf("slow /gateway/mcp/app/frame expected 200, got %d: %s", recFrame.Code, recFrame.Body.String())
	}
	if !strings.Contains(recFrame.Body.String(), `"slow-proj"`) {
		t.Fatalf("expected hydrated slow-proj context in frame HTML, got: %.500s", recFrame.Body.String())
	}
}

func TestMcpAppHostWrapper_ColdHydrationExceeding8MiBTrajectory(t *testing.T) {
	// Build a >9 MiB GetCascadeTrajectory payload (exceeding callUpstreamRPC's 8 MiB LimitReader)
	// with the target Stitch MCP App step placed AFTER the 9 MiB padding step.
	bigPad := strings.Repeat("A", 9*1024*1024)
	bigPayload := `{"trajectory":{"cascadeId":"cas-big-9mb","steps":[` +
		`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"` + bigPad + `"}},` +
		`{"type":"CORTEX_STEP_TYPE_MCP_TOOL","status":"CORTEX_STEP_STATUS_DONE","mcpTool":{` +
		`"serverName":"stitch",` +
		`"toolCall":{"name":"create_design_system_from_design_md","argumentsJson":"{\"projectId\":\"proj-after-9mb\"}"},` +
		`"appView":{"resourceUri":"ui://stitch.googleapis.com/project-viewer","callToolResultJson":"{\"content\":[{\"type\":\"text\",\"text\":\"{\\\"assetId\\\":\\\"asset-after-9mb\\\"}\"}],\"structuredContent\":{\"assetId\":\"asset-after-9mb\"}}"}` +
		`}}]}}`

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			_, _ = w.Write([]byte(`{"html":"<!DOCTYPE html><html><head><title>Stitch Project Viewer</title></head><body><div id='root'></div><script></script></body></html>"}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(bigPayload))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// Simulate iOS cold-cache request with literal &amp;, mgyCascade + mgyStep=1, and NO cascade_id query param.
	iosAmpURI := "ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyCascade=cas-big-9mb&amp;mgyStep=1"
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/files/content?uri="+strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(iosAmpURI, ":", "%3A"), "&", "%26"), ";", "%3B"),
		nil,
	)
	rec := httptest.NewRecorder()
	p.HandleFileContent(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cold >9MiB /api/v1/files/content status=%d body=%s", rec.Code, rec.Body.String())
	}
	var fc FileContentResult
	if err := json.Unmarshal(rec.Body.Bytes(), &fc); err != nil {
		t.Fatalf("unmarshal FileContentResult: %v", err)
	}
	if !strings.Contains(fc.Content, `"asset-after-9mb"`) || !strings.Contains(fc.Content, `"projectId":"proj-after-9mb"`) {
		t.Fatalf("expected >9MiB cold hydration to populate step 1 with enriched projectId, got: %.600s", fc.Content)
	}
}
