package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/e2ee"
)

func TestFileTransferPrefsAndStreamingDownloadLimits(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	ResetFileTransferPrefsCache()
	t.Cleanup(ResetFileTransferPrefsCache)

	p := &Proxy{}

	// 1. Default limits: MaxPreviewMB=0 (unlimited), MaxDownloadMB=0 (unlimited on direct LAN/reverse proxy; Relay hard-capped at 64 MiB)
	getRec := httptest.NewRequest(http.MethodGet, "/gateway/file-limits", nil)
	w1 := httptest.NewRecorder()
	p.HandleFileLimits(w1, getRec)
	if w1.Code != http.StatusOK {
		t.Fatalf("GET /gateway/file-limits status = %d", w1.Code)
	}
	var prefs FileTransferPrefs
	if err := json.Unmarshal(w1.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs.MaxUploadMB != 0 || prefs.MaxPreviewMB != 0 || prefs.MaxDownloadMB != 0 {
		t.Fatalf("unexpected default prefs: %+v", prefs)
	}

	// 2. Update limits via POST and verify maxUploadMB persistence + preview clamps <= download when download > 0
	postBody := []byte(`{"maxUploadMB":500,"maxPreviewMB":100,"maxDownloadMB":32}`)
	w2 := httptest.NewRecorder()
	p.HandleFileLimits(w2, httptest.NewRequest(http.MethodPost, "/gateway/file-limits", bytes.NewReader(postBody)))
	if w2.Code != http.StatusOK {
		t.Fatalf("POST /gateway/file-limits status = %d: %s", w2.Code, w2.Body.String())
	}
	if got := GetActiveFileTransferPrefs(); got.MaxUploadMB != 500 || got.MaxPreviewMB != 32 || got.MaxDownloadMB != 32 {
		t.Fatalf("clamped prefs = %+v, want 500 / 32 / 32", got)
	}

	postBody2 := []byte(`{"maxUploadMB":0,"maxPreviewMB":20,"maxDownloadMB":200}`)
	w2b := httptest.NewRecorder()
	p.HandleFileLimits(w2b, httptest.NewRequest(http.MethodPost, "/gateway/file-limits", bytes.NewReader(postBody2)))
	if w2b.Code != http.StatusOK {
		t.Fatalf("POST /gateway/file-limits status = %d: %s", w2b.Code, w2b.Body.String())
	}
	if got := GetActiveFileTransferPrefs(); got.MaxUploadMB != 0 || got.MaxPreviewMB != 20 || got.MaxDownloadMB != 200 {
		t.Fatalf("updated prefs = %+v, want 0 / 20 / 200", got)
	}

	// 3. Verify patchDesktopFileLimits replaces all 5 real Antigravity 2.37.0 signatures cleanly
	// (including renamed minified vars f5a and var pa=WE(ag(a)))
	real237Snippets := strings.Join([]string{
		`let g,h=f5a.test(a.path.split("#")[0].split("?")[0]),k=h?209715200:20971520;try{g=u5a(await v5a(b.stat(a.toString(),{...c,maxContentBytes:h?0:20971520})))}catch(e){}`,
		"if(g&&g.size>k)return{type:\"error\",error:`File exceeds the ${k/1048576}MB display limit (${Math.ceil(g.size/1048576)}MB), so it can't be opened or downloaded here.`};",
		`if(m+n.byteLength>209715200)throw Error("File exceeds the 200MB display limit, so it can't be opened or downloaded here.");`,
		"a.type===\"error\"&&a.error&&F.createElement(\"p\",{className:\" text-secondary-foreground mt-4 max-w-full px-16\"},\na.error)",
		`if(r?.type==="exists"&&r.data.kind==="binary"&&a){var pa=WE(ag(a));}`,
	}, "\n")
	patched := string(patchDesktopFileLimits([]byte(real237Snippets)))
	for _, want := range []string{
		"_mgyStatMax=Math.min(k,20971520)",
		"window.__mgyPreviewLimitBytes",
		"window.__mgyPreviewBlockedMsg",
		"_mgySrbCap=window.__mgyPreviewLimitBytes",
		"window.__mgyRenderDirectDownloadBtn(F,a.mgyDownloadUri,a.mgyConvId,a.mgyFileSize)",
		`window.__mgyTriggerDirectDownload(a,(typeof n!=="undefined"&&n!=null?n:(typeof p!=="undefined"?p:void 0)),r?.version?.size)`,
		"var pa=WE(ag(a))",
	} {
		if !strings.Contains(patched, want) {
			t.Fatalf("expected %q in patched 2.37.0 bundle, got:\n%s", want, patched)
		}
	}

	// 3b. Verify patchDesktopFileLimits also matches Antigravity's newer String(...) concat + newline error_blocked_msg format,
	// newer stat_preview_limit (with intermediate iC() var & `;` reassignment), and header menu download (trigger_header_direct_download).
	concatSnippet := strings.Join([]string{
		`let h,k=iC(a.toString(),d),l=Feb.test(a.path.split("#")[0].split("?")[0]);d=l?209715200:20971520;try{h=g(await f(b.stat(k,{...c,maxContentBytes:l?0:20971520})))}catch(m){}`,
		"if(h&&h.size>d)return{type:\"error\",error:\"File exceeds the \"+String(d/1048576)+\"MB display limit (\"+\nString(Math.ceil(h.size/1048576))+\"MB), so it can't be opened or downloaded here.\"};",
		"if(K&&K.type===\"exists\"&&I){var Ga=\nNC(GC(I));if(K.data.kind===\"text\")Ha(await Ca(q.downloadText(K.data.contents,Ga)));else{var La=Ha(await Ca(fetch(K.data.blobUrl)));}}",
	}, "\n")
	patchedConcat := string(patchDesktopFileLimits([]byte(concatSnippet)))
	for _, want := range []string{
		"let h,k=iC(a.toString(),d),l=Feb.test(a.path.split(\"#\")[0].split(\"?\")[0]);d=window.__mgyPreviewLimitBytes",
		";let _mgyStatMax=Math.min(d,20971520);try{h=g(await f(b.stat(k,{...c,maxContentBytes:l?0:_mgyStatMax})))}",
		"window.__mgyPreviewBlockedMsg(h.size,d)",
		"mgyDownloadUri:a.toString()",
		"mgyFileSize:h.size",
		"window.__mgyResolveDirectMediaUrl(a,c?.conversationId,h)",
		"if(window.__mgyTriggerDirectDownload&&window.__mgyTriggerDirectDownload(I,void 0,K?.version?.size))return;",
	} {
		if !strings.Contains(patchedConcat, want) {
			t.Fatalf("expected %q in patched newer upstream bundle, got:\n%s", want, patchedConcat)
		}
	}
	// Strict idempotency on second pass
	if again := string(patchDesktopFileLimits([]byte(patchedConcat))); again != patchedConcat {
		t.Fatalf("patchDesktopFileLimits is not idempotent:\nfirst:  %s\nsecond: %s", patchedConcat, again)
	}

	// 3c. Verify Antigravity 2.42 i18n error_blocked_msg + all 6 single-file upload limits + inline video >20MB + total_size 20MB patches
	real242UploadSnippets := strings.Join([]string{
		"if(k&&k.size>d)return{type:\"error\",error:chrome.i18n.getMessage(\"4945442819310020669\",[String(Math.ceil(k.size/\n1048576)),String(d/1048576)])};",
		`if(r.size>10485760){let B=chrome.i18n.getMessage("610967531784482389",["10"]);` + "\n" + `d?.(B);k?.({kind:"file_size",maxBytes:10485760});l(ch.VALIDATION_CHECK_FAILED,Error("PDF file size exceeds 10MB limit"))}`,
		`if(r.size>10485760){let B=chrome.i18n.getMessage("991299085971887970",["10"]);d?.(B);k?.({kind:"file_size",maxBytes:10485760});l(ch.VALIDATION_CHECK_FAILED,Error("Document file size exceeds 10MB limit"))}`,
		`if(r.size>20971520){let B=chrome.i18n.getMessage("5767043745073513726",["20"]);d?.(B);k?.({kind:"file_size",maxBytes:20971520});l(ch.VALIDATION_CHECK_FAILED,Error("Zip file size exceeds 20MB limit"))}`,
		`if(r.size>1048576){let B=chrome.i18n.getMessage("3872005962243715210",["1"]);d?.(B);k?.({kind:"file_size",maxBytes:1048576});` + "\n" + `l(ch.VALIDATION_CHECK_FAILED,Error("Text file size exceeds 1MB limit"))}`,
		`else if(C.includes(r.type.toLowerCase())){if(!m(r,r.type.toLowerCase()))try{let {blob:B,durationSeconds:D}=u(await t(z3a(r)))}catch(B){}}`,
		`if(r.size>20971520){let B=chrome.i18n.getMessage("389552619918299204",["20"]);d?.(B);k?.({kind:"file_size",maxBytes:20971520});l(ch.VALIDATION_CHECK_FAILED,Error("Audio file size exceeds 20MB limit"))}`,
		`if(r.size>20971520){let D=chrome.i18n.getMessage("7501041895565946202",["20"]);d?.(D);k?.({kind:"file_size",maxBytes:20971520});l(ch.VALIDATION_CHECK_FAILED,Error("File size exceeds 20MB limit"))}`,
		`function J3a(a){return a.reduce((b,c)=>b+G3a(c),0)>20971520}`,
		`J3a(Tc)&&Ab({kind:"total_size",maxBytes:20971520})`,
	}, "\n")
	patched242 := string(patchDesktopFileLimits([]byte(real242UploadSnippets)))
	if got := strings.Count(patched242, `window.__mgyHandleOversizeUpload(r,"single")`); got != 6 {
		t.Fatalf("expected all 6 single-file upload limit branches patched, got %d:\n%s", got, patched242)
	}
	for _, want := range []string{
		"window.__mgyPreviewBlockedMsg(k.size,d)",
		`window.__mgyHandleOversizeUpload(r,"video")`,
		`function J3a(a){return a.reduce((b,c)=>b+G3a(c),0)>(window.__mgyUploadLimitBytes?window.__mgyUploadLimitBytes():20971520)}`,
		`J3a(Tc)&&Ab({kind:"total_size",maxBytes:(window.__mgyUploadLimitBytes?window.__mgyUploadLimitBytes():20971520)})`,
	} {
		if !strings.Contains(patched242, want) {
			t.Fatalf("expected %q in patched 2.42 upload bundle, got:\n%s", want, patched242)
		}
	}
	if again242 := string(patchDesktopFileLimits([]byte(patched242))); again242 != patched242 {
		t.Fatalf("2.42 upload patch is not idempotent:\nfirst:  %s\nsecond: %s", patched242, again242)
	}

	// 4. Verify HandleFileRaw ?download=1 forces attachment disposition & X-File-Size
	inboxDir := filepath.Join(tmpDir, "inbox")
	t.Setenv("MGY_INBOX_DIR", inboxDir)
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	samplePath := filepath.Join(inboxDir, "demo.mp4")
	if err := os.WriteFile(samplePath, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	wDl := httptest.NewRecorder()
	reqDl := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+samplePath+"&download=1", nil)
	p.HandleFileRaw(wDl, reqDl)
	if wDl.Code != http.StatusOK {
		t.Fatalf("HandleFileRaw status = %d: %s", wDl.Code, wDl.Body.String())
	}
	if !strings.HasPrefix(wDl.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("expected attachment Content-Disposition, got %q", wDl.Header().Get("Content-Disposition"))
	}
	if wDl.Header().Get("X-File-Size") != "10" {
		t.Fatalf("expected X-File-Size=10, got %q", wDl.Header().Get("X-File-Size"))
	}

	// 5. Verify localized 413 preview_limit_exceeded response honors lang=en
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(5), MaxDownloadMB: intPtr(0)})
	bigPath := filepath.Join(inboxDir, "big6mb.bin")
	if err := os.WriteFile(bigPath, make([]byte, 6*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	w413 := httptest.NewRecorder()
	req413 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+bigPath+"&inline_guard=1&lang=en", nil)
	p.HandleFileRaw(w413, req413)
	if w413.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >5MB inline_guard, got %d: %s", w413.Code, w413.Body.String())
	}
	if w413.Header().Get("X-Mgy-Error") != "preview_limit_exceeded" {
		t.Fatalf("expected X-Mgy-Error=preview_limit_exceeded, got %q", w413.Header().Get("X-Mgy-Error"))
	}
	if !strings.Contains(w413.Body.String(), "exceeds the current inline preview limit") {
		t.Fatalf("expected localized EN preview_limit_exceeded message, got %s", w413.Body.String())
	}

	// 6. Verify text preview (readFileContentFromResolvedPath) stays capped at 10MB even when MaxPreviewMB=50
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(50), MaxDownloadMB: intPtr(0)})
	bigTxtPath := filepath.Join(inboxDir, "big11mb.txt")
	if err := os.WriteFile(bigTxtPath, bytes.Repeat([]byte("a"), 11*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileContentFromResolvedPath(bigTxtPath); err == nil || !strings.Contains(err.Error(), "10MB preview limit") {
		t.Fatalf("expected 10MB cap for text JSON preview even when MaxPreviewMB=50, got err=%v", err)
	}

	// 7. Verify dual-channel contract: LAN honors user limit (>64 MiB allowed when configured),
	//    while Relay always enforces 64 MiB hard ceiling (even with Range headers) and honors tighter user caps (<64 MiB).
	hugePath := filepath.Join(inboxDir, "huge70mb.mp4")
	hf, err := os.Create(hugePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := hf.Truncate(70 << 20); err != nil {
		_ = hf.Close()
		t.Fatal(err)
	}
	_ = hf.Close()

	// 7a. LAN with MaxDownloadMB=200 allows a 70 MiB Range request (not capped by relay 64 MiB)
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(20), MaxDownloadMB: intPtr(200)})
	wLan := httptest.NewRecorder()
	reqLan := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+hugePath+"&download=1", nil)
	reqLan.Header.Set("Range", "bytes=0-15")
	p.HandleFileRaw(wLan, reqLan)
	if wLan.Code != http.StatusPartialContent {
		t.Fatalf("LAN 70MiB Range with MaxDownloadMB=200: got %d (%s), want 206", wLan.Code, wLan.Body.String())
	}

	// 7b. Relay with MaxDownloadMB=200 rejects 70 MiB file even with small Range header
	wRelay := httptest.NewRecorder()
	reqRelay := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+hugePath+"&download=1&lang=en", nil)
	reqRelay = reqRelay.WithContext(e2ee.WithRelayTransport(reqRelay.Context()))
	reqRelay.Header.Set("Range", "bytes=0-15")
	p.HandleFileRaw(wRelay, reqRelay)
	if wRelay.Code != http.StatusRequestEntityTooLarge || wRelay.Header().Get("X-Mgy-Error") != "relay_response_too_large" {
		t.Fatalf("Relay 70MiB Range: got %d / %q (%s), want 413 relay_response_too_large",
			wRelay.Code, wRelay.Header().Get("X-Mgy-Error"), wRelay.Body.String())
	}

	// 7c. Relay with stricter user MaxDownloadMB=20 rejects a 25 MiB file with download_limit_exceeded
	medPath := filepath.Join(inboxDir, "med25mb.bin")
	mf, err := os.Create(medPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := mf.Truncate(25 << 20); err != nil {
		_ = mf.Close()
		t.Fatal(err)
	}
	_ = mf.Close()

	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxDownloadMB: intPtr(20)})
	wRelayStrict := httptest.NewRecorder()
	reqRelayStrict := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+medPath+"&download=1&lang=en", nil)
	reqRelayStrict = reqRelayStrict.WithContext(e2ee.WithRelayTransport(reqRelayStrict.Context()))
	p.HandleFileRaw(wRelayStrict, reqRelayStrict)
	if wRelayStrict.Code != http.StatusRequestEntityTooLarge || wRelayStrict.Header().Get("X-Mgy-Error") != "download_limit_exceeded" {
		t.Fatalf("Relay 25MiB with MaxDownloadMB=20: got %d / %q (%s), want 413 download_limit_exceeded",
			wRelayStrict.Code, wRelayStrict.Header().Get("X-Mgy-Error"), wRelayStrict.Body.String())
	}

	// 7d. LAN with MaxDownloadMB=20 also rejects 25 MiB file with download_limit_exceeded
	wLanStrict := httptest.NewRecorder()
	reqLanStrict := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+medPath+"&download=1&lang=zh-Hans", nil)
	p.HandleFileRaw(wLanStrict, reqLanStrict)
	if wLanStrict.Code != http.StatusRequestEntityTooLarge || wLanStrict.Header().Get("X-Mgy-Error") != "download_limit_exceeded" {
		t.Fatalf("LAN 25MiB with MaxDownloadMB=20: got %d / %q (%s), want 413 download_limit_exceeded",
			wLanStrict.Code, wLanStrict.Header().Get("X-Mgy-Error"), wLanStrict.Body.String())
	}
}

func intPtr(v int) *int { return &v }

func TestDesktopMediaPreviewLimitTiersInNode(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}
	js := `
const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const src = fs.readFileSync("desktop_power_tools.js", "utf8");

function runWith(maxPreviewMB, maxDownloadMB, opts = {}) {
  const isRelay = !!opts.isRelay;
  const hostname = opts.hostname || (isRelay ? "r-demo.example.com" : "127.0.0.1");
  const protocol = opts.protocol || (isRelay ? "https:" : "http:");
  const headOk = opts.headOk !== false;
  const store = new Map();
  if (opts.maxUploadMB != null) store.set("mgy_max_upload_mb", String(opts.maxUploadMB));
  if (maxPreviewMB != null) store.set("mgy_max_preview_mb", String(maxPreviewMB));
  if (maxDownloadMB != null) store.set("mgy_max_download_mb", String(maxDownloadMB));
  const headUrls = [];
  const clickedAnchors = [];
  const sandbox = {
    console, Date, Math, Number, String, Boolean, Array, Object, Map, Set, RegExp, Error, URL, URLSearchParams,
    setTimeout: () => 0, clearTimeout: () => {}, setInterval: () => 0, clearInterval: () => {},
    requestAnimationFrame: () => 0, cancelAnimationFrame: () => {},
    MutationObserver: class { observe() {} disconnect() {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    Element: class { setAttribute() {} },
    HTMLElement: class {},
    HTMLIFrameElement: class {},
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
    location: {
      protocol,
      hostname,
      host: hostname,
      pathname: "/c/test",
      search: "",
    },
    navigator: { userAgent: "Mozilla/5.0" },
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
      removeItem: (k) => store.delete(k),
    },
    document: {
      readyState: "complete",
      visibilityState: "visible",
      head: { appendChild() {} },
      body: { appendChild() {}, classList: { contains: () => false } },
      documentElement: { lang: "zh-CN", setAttribute() {}, style: { setProperty() {} } },
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener() {},
      createElement: (tag) => {
        const el = {
          tagName: String(tag || "").toUpperCase(),
          attrs: {},
          setAttribute(k, v) { this.attrs[k] = v; },
          appendChild() {},
          addEventListener() {},
          click() { clickedAnchors.push(this); },
          remove() {},
          style: {},
          classList: { add() {}, remove() {}, toggle() {} },
        };
        return el;
      },
    },
    fetch: async (url, init) => {
      if (init && init.method === "HEAD") {
        headUrls.push(url);
        return { ok: headOk, status: headOk ? 200 : 403 };
      }
      return { ok: false, status: 500, json: async () => ({}) };
    },
    addEventListener() {},
  };
  sandbox.window = sandbox;
  vm.runInNewContext(src, sandbox);
  return {
    win: sandbox.window,
    headUrls,
    clickedAnchors,
    normalBytes: sandbox.window.__mgyPreviewLimitBytes(false),
    mediaBytes: sandbox.window.__mgyPreviewLimitBytes(true),
  };
}

(async () => {
  // 1. Default (0 = unlimited preview, 0 = unlimited download) on localhost / LAN / public-IP reverse proxy:
  const dLocal = runWith(null, null, {});
  assert.strictEqual(dLocal.normalBytes, Number.MAX_SAFE_INTEGER);
  assert.strictEqual(dLocal.mediaBytes, Number.MAX_SAFE_INTEGER);

  const dPublicReverseProxy = runWith(0, 0, { protocol: "https:", hostname: "203.0.113.42" });
  assert.strictEqual(dPublicReverseProxy.normalBytes, Number.MAX_SAFE_INTEGER);
  assert.strictEqual(dPublicReverseProxy.mediaBytes, Number.MAX_SAFE_INTEGER);

  const dCustomDomainProxy = runWith(0, 0, { protocol: "https:", hostname: "agy.example.com" });
  assert.strictEqual(dCustomDomainProxy.normalBytes, Number.MAX_SAFE_INTEGER);
  assert.strictEqual(dCustomDomainProxy.mediaBytes, Number.MAX_SAFE_INTEGER);

  // 2. Default (0/0) on E2EE Relay: still hard-capped at 64 MiB
  const dRelay = runWith(0, 0, { isRelay: true });
  assert.strictEqual(dRelay.normalBytes / 1048576, 64);
  assert.strictEqual(dRelay.mediaBytes / 1048576, 64);

  // 3. Explicit 20MB cap on LAN: general=20MB, media(.mp4)=200MB; on Relay: media=64MB
  const explicit20 = runWith(20, 0, {});
  assert.strictEqual(explicit20.normalBytes / 1048576, 20);
  assert.strictEqual(explicit20.mediaBytes / 1048576, 200);
  const explicit20Relay = runWith(20, 0, { isRelay: true });
  assert.strictEqual(explicit20Relay.normalBytes / 1048576, 20);
  assert.strictEqual(explicit20Relay.mediaBytes / 1048576, 64);

  // 4. Explicit tighter cap below 20MB (10MB): both honor 10MB
  const tight10 = runWith(10, 0, {});
  assert.strictEqual(tight10.normalBytes / 1048576, 10);
  assert.strictEqual(tight10.mediaBytes / 1048576, 10);

  // 5. Explicit maxDownloadMB=50 clamps unlimited preview to 50MB
  const clamp50 = runWith(0, 50, {});
  assert.strictEqual(clamp50.normalBytes / 1048576, 50);
  assert.strictEqual(clamp50.mediaBytes / 1048576, 50);

  // 6. Zero-RAM direct media streaming resolver (__mgyResolveDirectMediaUrl)
  const localUri = { scheme: "file", authority: "", path: "/tmp/seg01.mp4", toString: () => "file:///tmp/seg01.mp4" };
  const streamUrl = await dPublicReverseProxy.win.__mgyResolveDirectMediaUrl(localUri, "conv-1", { size: 500 * 1048576, mtime: 12345 });
  assert.ok(streamUrl && streamUrl.startsWith("/api/v1/files/raw?"), "mp4 on public-IP reverse proxy must resolve to /api/v1/files/raw stream");
  assert.ok(streamUrl.includes("uri=%2Ftmp%2Fseg01.mp4") && streamUrl.includes("cascade_id=conv-1") && streamUrl.includes("v=12345"));

  // HEAD 403 -> cleanly falls back to null (so upstream readFile handles it)
  const denied = runWith(0, 0, { headOk: false });
  assert.strictEqual(await denied.win.__mgyResolveDirectMediaUrl(localUri, "conv-1", { size: 30 * 1048576 }), null);

  // Remote SSH/VM URI -> null (must not hit local disk)
  const remoteUri = { scheme: "vscode-remote", authority: "ssh-remote+box", path: "/tmp/seg01.mp4", toString: () => "vscode-remote://ssh-remote+box/tmp/seg01.mp4" };
  assert.strictEqual(await dLocal.win.__mgyResolveDirectMediaUrl(remoteUri, "conv-1", { size: 30 * 1048576 }), null);

  // E2EE Relay -> null
  assert.strictEqual(await dRelay.win.__mgyResolveDirectMediaUrl(localUri, "conv-1", { size: 30 * 1048576 }), null);

  // Text file -> null (uses normal editor readFile)
  const txtUri = { scheme: "file", authority: "", path: "/tmp/notes.md", toString: () => "file:///tmp/notes.md" };
  assert.strictEqual(await dLocal.win.__mgyResolveDirectMediaUrl(txtUri, "conv-1", { size: 1000 }), null);

  // Large archive (.zip) -> direct URL (avoids buffering gigabytes into JS RAM just to show unsupported-preview + download)
  const zipUri = { scheme: "file", authority: "", path: "/tmp/release.zip", toString: () => "file:///tmp/release.zip" };
  const zipUrl = await dLocal.win.__mgyResolveDirectMediaUrl(zipUri, "conv-1", { size: 900 * 1048576, mtime: 99 });
  assert.ok(zipUrl && zipUrl.includes("release.zip"), "archive binary should resolve via zero-RAM direct URL");

  // 7. __mgyTriggerDirectDownload handles local file:/// (including %23 literal '#' & Windows drive) and falls back cleanly (false) on remote/virtual schemes
  assert.strictEqual(dLocal.win.__mgyTriggerDirectDownload("vscode-remote://ssh-remote+box/tmp/release.zip", "conv-1", 1024), false);
  assert.strictEqual(dLocal.win.__mgyTriggerDirectDownload("blob:https://example.com/uuid", "conv-1", 1024), false);
  assert.strictEqual(dLocal.win.__mgyTriggerDirectDownload("untitled:Untitled-1", "conv-1", 1024), false);
  assert.strictEqual(dLocal.clickedAnchors.length, 0);
  assert.strictEqual(dLocal.win.__mgyTriggerDirectDownload("file:///tmp/Report%20%231.zip#L1", "conv-1", 1024), true);
  assert.strictEqual(dLocal.clickedAnchors.length, 1);
  assert.ok(dLocal.clickedAnchors[0].href.startsWith("/api/v1/files/raw?") && dLocal.clickedAnchors[0].href.includes("download=1"));
  assert.ok(dLocal.clickedAnchors[0].href.includes("Report+%231.zip") || dLocal.clickedAnchors[0].href.includes("Report%20%231.zip"), "literal %23 must not be truncated");
  assert.strictEqual(dLocal.clickedAnchors[0].attrs.download, "");
  assert.strictEqual(dLocal.win.__mgyTriggerDirectDownload("file:///C:/Users/demo/release.zip", "conv-1", 1024), true);
  assert.strictEqual(dLocal.clickedAnchors.length, 2);
  assert.ok(dLocal.clickedAnchors[1].href.includes("%2FC%3A%2FUsers%2Fdemo%2Frelease.zip"));

  // 8. Upload limit tiers (__mgyUploadLimitBytes / __mgyUploadLimitMB)
  assert.strictEqual(dLocal.win.__mgyUploadLimitMB(), 0);
  assert.strictEqual(dLocal.win.__mgyUploadLimitBytes(), Number.MAX_SAFE_INTEGER);
  assert.strictEqual(dRelay.win.__mgyUploadLimitMB(), 64);
  assert.strictEqual(dRelay.win.__mgyUploadLimitBytes(), 64 * 1048576);
  const up500Lan = runWith(0, 0, { maxUploadMB: 500 });
  assert.strictEqual(up500Lan.win.__mgyUploadLimitMB(), 500);
  assert.strictEqual(up500Lan.win.__mgyUploadLimitBytes(), 500 * 1048576);
  const up500Relay = runWith(0, 0, { maxUploadMB: 500, isRelay: true });
  assert.strictEqual(up500Relay.win.__mgyUploadLimitMB(), 64);
  assert.strictEqual(up500Relay.win.__mgyUploadLimitBytes(), 64 * 1048576);
  const up20Relay = runWith(0, 0, { maxUploadMB: 20, isRelay: true });
  assert.strictEqual(up20Relay.win.__mgyUploadLimitMB(), 20);
  assert.strictEqual(up20Relay.win.__mgyUploadLimitBytes(), 20 * 1048576);

  process.stdout.write("OK");
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", js)
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("TestDesktopMediaPreviewLimitTiersInNode failed: err=%v out=%s", err, string(out))
	}
}

func TestPreviewOnlyPatchKeepsInheritedUploadLimitAfterRestart(t *testing.T) {
	setupInbox(t)
	t.Setenv("MGY_MAX_UPLOAD_MB", "2")
	p := &Proxy{}
	if _, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxDownloadMB: intPtr(50)}); err != nil {
		t.Fatal(err)
	}
	ResetFileTransferPrefsCache()
	t.Setenv("MGY_MAX_UPLOAD_MB", "3")
	if got := GetActiveFileTransferPrefs().MaxUploadMB; got != 3 {
		t.Fatalf("preview/download-only change lost env fallback after restart, got %d", got)
	}
	if _, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxUploadMB: intPtr(0)}); err != nil {
		t.Fatal(err)
	}
	ResetFileTransferPrefsCache()
	if got := GetActiveFileTransferPrefs().MaxUploadMB; got != 0 {
		t.Fatalf("explicit unlimited setting lost after restart, got %d", got)
	}
}
