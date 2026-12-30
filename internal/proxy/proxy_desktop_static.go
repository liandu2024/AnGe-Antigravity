package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/web"
)

// IsDesktopI18nCatalogPath checks whether path is a valid upstream Antigravity 2.41+
// i18n message catalog path (`/i18n/<locale>.json`, e.g. `/i18n/en.json`, `/i18n/zh-CN.json`).
func IsDesktopI18nCatalogPath(path string) bool {
	if !strings.HasPrefix(path, "/i18n/") || !strings.HasSuffix(path, ".json") {
		return false
	}
	locale := path[len("/i18n/") : len(path)-len(".json")]
	if len(locale) == 0 || len(locale) > 32 {
		return false
	}
	for i := 0; i < len(locale); i++ {
		c := locale[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return false
		}
	}
	return true
}

var zhLocalHostCompoundReplacer = strings.NewReplacer(
	"在此计算机上运行", "在本机运行",
	"在此计算机运行", "在本机运行",
	"在本机电脑上运行", "在本机运行",
	"在本机电脑运行", "在本机运行",
	"在本地计算机上运行", "在本机运行",
	"在本地计算机运行", "在本机运行",
	"在本地电脑上运行", "在本机运行",
	"在本地电脑运行", "在本机运行",

	"在此计算机上或", "在本机或",
	"在本机电脑上或", "在本机或",
	"在本地计算机上或", "在本机或",
	"在本地电脑上或", "在本机或",

	"在此计算机上的", "在本机的",
	"在本机电脑上的", "在本机的",
	"在本地计算机上的", "在本机的",
	"在本地电脑上的", "在本机的",

	"在此计算机上登录", "在本机登录",
	"在本机电脑上登录", "在本机登录",
	"在本地计算机上登录", "在本机登录",
	"在本地电脑上登录", "在本机登录",

	"在此计算机上检测", "在本机检测",
	"在本机电脑上检测", "在本机检测",
	"在本地计算机上检测", "在本机检测",
	"在本地电脑上检测", "在本机检测",

	"此计算机", "本机",
	"本机电脑", "本机",
	"本地计算机", "本机",
	"本地电脑", "本机",
)

func containsLegacyZhLocalHostTerm(s string) bool {
	return strings.Contains(s, "此计算机") ||
		strings.Contains(s, "本机电脑") ||
		strings.Contains(s, "本地计算机") ||
		strings.Contains(s, "本地电脑")
}

// normalizeZhLocalHostCopy unifies upstream/legacy Chinese labels and compound sentences
// denoting the current host computer (e.g. "此计算机", "本机电脑", "本地计算机", "本地电脑")
// to "本机" while preserving natural Chinese grammar.
func normalizeZhLocalHostCopy(s string) (string, bool) {
	if !containsLegacyZhLocalHostTerm(s) {
		return s, false
	}
	out := zhLocalHostCompoundReplacer.Replace(s)
	return out, out != s
}

func patchZhLocalHostJSONValue(v interface{}) (interface{}, bool) {
	switch val := v.(type) {
	case string:
		return normalizeZhLocalHostCopy(val)
	case map[string]interface{}:
		changed := false
		for k, sub := range val {
			if next, ok := patchZhLocalHostJSONValue(sub); ok {
				val[k] = next
				changed = true
			}
		}
		return val, changed
	case []interface{}:
		changed := false
		for i, sub := range val {
			if next, ok := patchZhLocalHostJSONValue(sub); ok {
				val[i] = next
				changed = true
			}
		}
		return val, changed
	default:
		return v, false
	}
}

// patchDesktopI18nCatalog rewrites upstream Antigravity /i18n/zh-CN.json entries
// (including flat strings, {message: "..."} objects, and nested structures) so host labels
// and compound phrases containing "此计算机" / "本机电脑" are normalized to "本机".
func patchDesktopI18nCatalog(path string, raw []byte) ([]byte, bool) {
	if path != "/i18n/zh-CN.json" || len(raw) == 0 {
		return raw, false
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || len(top) == 0 {
		return raw, false
	}
	changed := false
	for k, v := range top {
		var parsed interface{}
		if json.Unmarshal(v, &parsed) != nil {
			continue
		}
		if next, ok := patchZhLocalHostJSONValue(parsed); ok {
			if b, err := json.Marshal(next); err == nil {
				top[k] = b
				changed = true
			}
		}
	}
	if !changed {
		return raw, false
	}
	out, err := json.Marshal(top)
	if err != nil {
		return raw, false
	}
	return out, true
}

// IsDesktopStaticPath checks if a path belongs to upstream desktop workbench static assets.
func IsDesktopStaticPath(path string) bool {
	return path == "/main.js" ||
		path == "/jetbox.css" ||
		path == "/compiled_tailwind.css" ||
		path == "/prism_bundle.js" ||
		path == "/diff_worker.js" ||
		path == "/audio_processor.js" ||
		path == "/icon.png" ||
		strings.HasPrefix(path, "/symbols-icons/") ||
		IsDesktopI18nCatalogPath(path)
}

type desktopStaticCacheItem struct {
	contentType string
	etag        string
	rawBody     []byte
	gzipBody    []byte
}

const maxDesktopStaticCacheEntries = 256

type desktopStaticFlight struct {
	done   chan struct{}
	item   *desktopStaticCacheItem
	status int
	body   []byte
	err    error
}

var (
	desktopStaticCacheMu   sync.RWMutex
	desktopStaticCache     = make(map[string]*desktopStaticCacheItem)
	desktopRawMainJS       []byte
	desktopRawMainJSPort   int
	desktopStaticFlightsMu sync.Mutex
	desktopStaticFlights   = make(map[string]*desktopStaticFlight)

	desktopIndexCacheMu    sync.RWMutex
	desktopIndexCacheHTML  = make(map[string][]byte)
	desktopIndexCachePort  int
	desktopIndexCacheToken string

	desktopBundleOnce sync.Once
	desktopBundleItem *desktopBundleCache

	reDesktopCSRF           = regexp.MustCompile(`"csrfToken":"[^"]*"`)
	reDesktopProduct        = regexp.MustCompile(`"productName":"[^"]*"`)
	reDesktopLocale         = regexp.MustCompile(`"locale":"[^"]*"`)
	reDesktopMainJS         = regexp.MustCompile(`src="/main\.js(?:\?v=([A-Za-z0-9._-]+))?"`)
	reDesktopPrismJS        = regexp.MustCompile(`src="/prism_bundle\.js(?:\?v=([A-Za-z0-9._-]+))?"`)
	reDesktopJetboxCSS      = regexp.MustCompile(`href="/jetbox\.css(?:\?v=([A-Za-z0-9._-]+))?"`)
	reDesktopTailwindCSS    = regexp.MustCompile(`href="/compiled_tailwind\.css(?:\?v=([A-Za-z0-9._-]+))?"`)
	reDesktopTitle          = regexp.MustCompile(`(?i)<title>[^<]*</title>`)
	reDesktopPreconnect     = regexp.MustCompile(`(?s)<link\s+rel="preconnect"\s+href="https?://(?:fonts\.|[a-z0-9-]+\.)?gstatic\.com[^"]*"\s*(?:crossorigin)?\s*/?>\s*`)
	reDesktopFontPreconnect = regexp.MustCompile(`(?s)<link\s+rel="preconnect"\s+href="https?://fonts\.googleapis\.com[^"]*"\s*(?:crossorigin)?\s*/?>\s*`)
	reDesktopFontStylesheet = regexp.MustCompile(`(?is)<link\s+[^>]*href=["']https?://fonts\.(?:googleapis|gstatic)\.com[^"']*["'][^>]*>\s*`)
	reDesktopFavicon        = regexp.MustCompile(`(?s)<link\s+(?:[^"'<>]|"[^"]*"|'[^']*')*rel=["'](?:shortcut\s+)?icon["'](?:[^"'<>]|"[^"]*"|'[^']*')*/?\s*>`)
)

// desktopSidecarIframeFixJS rewrites loopback sidecar iframe URLs (e.g. http://localhost:57932/?token=...)
// to same-origin /gateway/sidecar-ui/_port/<port>/... so reverse proxies and HTTPS desktop sessions
// do not block sidecar panes (Swarm, Powertools, Usage Monitor) via mixed-content or CSP frame rules.
const desktopSidecarIframeFixJS = `
(() => {
  if (window.__MGY_SIDECAR_IFRAME_FIX__) return;
  window.__MGY_SIDECAR_IFRAME_FIX__ = true;
  const LOCAL_SIDECAR_RE = /^https?:\/\/(localhost|127\.0\.0\.1|\[::1\]):(\d+)(\/.*|\?.*|#.*)?$/i;
  function rewriteSidecarURL(raw) {
    if (typeof raw !== "string") return raw;
    const m = LOCAL_SIDECAR_RE.exec(raw.trim());
    if (!m) return raw;
    const port = m[2];
    if (location.port && port === location.port) return raw;
    let rest = m[3] || "/";
    if (rest.charAt(0) !== "/") rest = "/" + rest;
    return location.origin + "/gateway/sidecar-ui/_port/" + port + rest;
  }
  const desc = typeof HTMLIFrameElement !== "undefined"
    ? Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, "src")
    : null;
  if (desc && typeof desc.set === "function") {
    Object.defineProperty(HTMLIFrameElement.prototype, "src", {
      configurable: true,
      enumerable: desc.enumerable,
      get: desc.get,
      set(val) {
        return desc.set.call(this, rewriteSidecarURL(val));
      }
    });
  }
  if (typeof Element !== "undefined" && Element.prototype && typeof Element.prototype.setAttribute === "function") {
    const origSetAttr = Element.prototype.setAttribute;
    Element.prototype.setAttribute = function(name, val) {
      if (this && this.tagName === "IFRAME" && String(name || "").toLowerCase() === "src") {
        val = rewriteSidecarURL(val);
      }
      return origSetAttr.call(this, name, val);
    };
  }
  function fixIframe(el) {
    if (!el || el.tagName !== "IFRAME") return;
    const cur = el.getAttribute("src");
    if (!cur) return;
    const next = rewriteSidecarURL(cur);
    if (next !== cur) {
      el.setAttribute("src", next);
    }
  }
  function scan(root) {
    if (!root || typeof root.querySelectorAll !== "function") return;
    if (root.tagName === "IFRAME") fixIframe(root);
    const list = root.querySelectorAll("iframe[src]");
    for (let i = 0; i < list.length; i++) fixIframe(list[i]);
  }
  const obs = new MutationObserver((mutations) => {
    for (let i = 0; i < mutations.length; i++) {
      const m = mutations[i];
      if (m.type === "attributes" && m.target && m.target.tagName === "IFRAME") {
        fixIframe(m.target);
      } else if (m.addedNodes) {
        for (let j = 0; j < m.addedNodes.length; j++) {
          const n = m.addedNodes[j];
          if (n && n.nodeType === 1) scan(n);
        }
      }
    }
  });
  if (document.documentElement) {
    obs.observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["src"] });
    scan(document.documentElement);
  }
})();
`

type desktopBundleCache struct {
	version  string
	etag     string
	rawBody  []byte
	gzipBody []byte
}

func getDesktopBundle() *desktopBundleCache {
	desktopBundleOnce.Do(func() {
		raw := []byte(desktopAIAssistScriptRaw + "\n" + desktopPowerToolsScriptRaw + "\n" + desktopDraftsSyncScriptRaw + "\n" + desktopAttachmentReorderScriptRaw + "\n" + desktopMobileGesturesScriptRaw + "\n" + desktopEngineSwitcherScriptRaw + "\n")
		sum := sha256.Sum256(raw)
		ver := fmt.Sprintf("%x", sum[:4])
		etag := fmt.Sprintf(`"%x"`, sum[:8])

		var gzBuf bytes.Buffer
		gw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
		if err == nil {
			_, _ = gw.Write(raw)
			_ = gw.Close()
		}
		desktopBundleItem = &desktopBundleCache{
			version:  ver,
			etag:     etag,
			rawBody:  raw,
			gzipBody: gzBuf.Bytes(),
		}
	})
	return desktopBundleItem
}

// HandleDesktopBundle serves the combined, language-independent Desktop Web injected scripts
// (AI Assist + Power Tools + Roaming Drafts) with pre-compressed BestCompression gzip,
// content-addressed immutable caching, and conditional 304 validation.
func (p *Proxy) HandleDesktopBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	bundle := getDesktopBundle()
	const cacheControl = "public, max-age=31536000, immutable"

	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" {
		cleanINM := strings.TrimPrefix(inm, "W/")
		if inm == "*" || inm == bundle.etag || cleanINM == bundle.etag {
			w.Header().Set("ETag", bundle.etag)
			w.Header().Set("Cache-Control", cacheControl)
			w.Header().Set("Vary", "Accept-Encoding")
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("ETag", bundle.etag)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Vary", "Accept-Encoding")

	if web.AcceptsGzip(r) && len(bundle.gzipBody) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(bundle.gzipBody)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(bundle.gzipBody)
		}
		return
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(bundle.rawBody)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(bundle.rawBody)
	}
}

func putDesktopStaticCache(key string, item *desktopStaticCacheItem) {
	desktopStaticCacheMu.Lock()
	if len(desktopStaticCache) >= maxDesktopStaticCacheEntries {
		for k := range desktopStaticCache {
			if !strings.HasPrefix(k, "/main.js") {
				delete(desktopStaticCache, k)
				break
			}
		}
	}
	desktopStaticCache[key] = item
	desktopStaticCacheMu.Unlock()
}

// ClearDesktopStaticCache clears cached static assets when the upstream instance changes.
func ClearDesktopStaticCache() {
	desktopStaticCacheMu.Lock()
	desktopStaticCache = make(map[string]*desktopStaticCacheItem)
	desktopRawMainJS = nil
	desktopRawMainJSPort = 0
	desktopStaticCacheMu.Unlock()

	desktopIndexCacheMu.Lock()
	desktopIndexCacheHTML = make(map[string][]byte)
	desktopIndexCachePort = 0
	desktopIndexCacheToken = ""
	desktopIndexCacheMu.Unlock()
}

var reDesktopSidebarStickyHeader = regexp.MustCompile(`if\([A-Za-z_$][\w$]*\)([A-Za-z_$][\w$]*=\{position:"sticky",top:` + "`" + `\$\{[A-Za-z_$][\w$]*\}px` + "`" + `,zIndex:[A-Za-z_$][\w$]*,width:"100%"\};else\{)`)
var reDesktopMobileHomeComposer = regexp.MustCompile(`showBottomToolbar:!0,aboveContent:([A-Za-z_$][\w$]*)\.createElement\(([A-Za-z_$][\w$]*),null\)`)
var reDesktopBaseUIAnimCatch = regexp.MustCompile(`Promise\.all\(([A-Za-z_$][\w$]*)\.getAnimations\(\)\.map\(([A-Za-z_$][\w$]*)=>[A-Za-z_$][\w$]*\.finished\)\)\.then\(\(\)=>\{([A-Za-z_$][\w$]*)\?\.aborted\|\|([A-Za-z_$][\w$]*)\.flushSync\(([A-Za-z_$][\w$]*)\)\}\)\.catch\(\(\)=>\{var ([A-Za-z_$][\w$]*)=[A-Za-z_$][\w$]*\.getAnimations\(\);![A-Za-z_$][\w$]*\?\.aborted&&[A-Za-z_$][\w$]*\.length>0&&[A-Za-z_$][\w$]*\.some\(([A-Za-z_$][\w$]*)=>[A-Za-z_$][\w$]*\.pending\|\|[A-Za-z_$][\w$]*\.playState!=="finished"\)&&([A-Za-z_$][\w$]*)\(\)\}\)`)
var reDesktopOverviewNoAutoOpen = regexp.MustCompile(`(hasContent:[A-Za-z_$][\w$]*,[A-Za-z_$][\w$]*=[A-Za-z_$][\w$]*\?[A-Za-z_$][\w$]*\.hydrated:(?:!0|true),([A-Za-z_$][\w$]*)=)([A-Za-z_$][\w$]*)&&([A-Za-z_$][\w$]*)===(?:!0|true)\|\|[A-Za-z_$][\w$]*!==(?:!1|false)&&\(([A-Za-z_$][\w$]*)\|\|([A-Za-z_$][\w$]*)\)(,[A-Za-z_$][\w$]*=[A-Za-z_$][\w$]*==="dropdown"\?[A-Za-z_$][\w$]*:[A-Za-z_$][\w$]*==="small"\?[A-Za-z_$][\w$]*:[A-Za-z_$][\w$]*)`)
var reDesktopOverviewReserveVar = regexp.MustCompile(`(container:\{paddingRight:([A-Za-z_$][\w$]*),)(transition:"padding-right [^"]+"\},scrollArea:\{marginRight:` + "`" + `calc\(-1 \* \$\{[A-Za-z_$][\w$]*\}\)` + "`" + `)`)
var reDesktopVideoPlayerNoAutoPlay = regexp.MustCompile(`(\.createElement\("video",\{ref:[A-Za-z_$][\w$]*,src:[A-Za-z_$][\w$]*,controls:(?:!0|true),)\s*autoPlay:[A-Za-z_$][\w$]*,(?:\s*muted:(?:!0|true),)?loop:(?:!0|true),(playsInline:(?:!0|true))`)
var reDesktopVideoVisibilityAutoPlay = regexp.MustCompile(`&&\(([A-Za-z_$][\w$]*)=([A-Za-z_$][\w$]*)\.current\)&&\(([A-Za-z_$][\w$]*)\?[A-Za-z_$][\w$]*\.play\(\)\?\.catch\(\(\)=>\{\}\):[A-Za-z_$][\w$]*\.pause\(\)\)`)
var reDesktopMediaModalAutoPlay = regexp.MustCompile(`(if\([A-Za-z_$][\w$]*\)return\s*)[A-Za-z_$][\w$]*\.play\(\)\.catch\([A-Za-z_$][\w$]*=>\{[A-Za-z_$][\w$]* instanceof DOMException&&[A-Za-z_$][\w$]*\.name==="NotAllowedError"&&\([A-Za-z_$][\w$]*\.muted=(?:!0|true),[A-Za-z_$][\w$]*\.play\(\)\.catch\([A-Za-z_$][\w$]*\)\)\}\),(\(\)=>\{[A-Za-z_$][\w$]*\((?:!0|true)\);[A-Za-z_$][\w$]*\.pause\(\)\})`)
var reDesktopInlineVideoMuted = regexp.MustCompile(`(\.createElement\("video",\{src:[A-Za-z_$][\w$]*,controls:!([A-Za-z_$][\w$]*),)\s*muted:(?:!0|true),(playsInline:(?:!0|true),preload:"metadata")`)
var reDesktopMainScrollbarPortal = regexp.MustCompile(`(elementBelowRef:[A-Za-z_$][\w$]*,\s*scrollbarPortalContainer:)[A-Za-z_$][\w$]*(,\s*showScrollToTopButton:)`)
var reDesktopSubScrollbarPortal = regexp.MustCompile(`(showScrollToBottomButton:(?:!0|true),\s*scrollbarPortalContainer:)[A-Za-z_$][\w$]*(,\s*getDistanceFromBottom:)`)

// patchDesktopMediaPlaybackDefaults configures interactive media players (workspace file
// preview, artifact video viewer, media lightbox modal, and playable inline chat cards) to:
//  1. Start PAUSED by default (`preload:"metadata"`, no `autoPlay`, no mount/tab-focus `.play()`),
//     only playing when the user explicitly clicks Play, while still pausing when switching away.
//  2. Start UNMUTED by default (removes hardcoded `muted:!0` on interactive `<video controls>`).
//  3. Play ONCE without looping (`loop:!1` instead of upstream `loop:!0`).
//
// Non-interactive background/thumbnail/WebRTC `<video>` elements remain untouched.
func patchDesktopMediaPlaybackDefaults(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	out := reDesktopVideoPlayerNoAutoPlay.ReplaceAll(raw, []byte(`${1}preload:"metadata",loop:!1,${2}`))
	out = reDesktopVideoVisibilityAutoPlay.ReplaceAll(out, []byte(`&&(${1}=${2}.current)&&(!${3}&&${1}.pause())`))
	out = reDesktopMediaModalAutoPlay.ReplaceAll(out, []byte(`${1}${2}`))
	out = reDesktopInlineVideoMuted.ReplaceAll(out, []byte(`${1}muted:!!${2},${3}`))
	return out
}

// patchDesktopOverviewPanel fixes two upstream Overview Panel behaviors in main.js:
//  1. Upstream defaults the right-hand Overview panel to auto-open on medium/large viewports
//     whenever `overviewPanelOpen[cascadeId]` is undefined (`q !== false && (hasContent || customizeOpen)`),
//     causing the panel to pop open unprompted when switching conversations, spawning subagents/artifacts,
//     closing the side panel, or widening/maximizing the pane. Require explicit user open (`q === true`).
//  2. Upstream refactored overview reserve spacing from CSS custom properties to inline `paddingRight`
//     on `[data-testid="conversation-view"]` and `[data-testid="autoscroll-viewport"]`. Mirror the active
//     reserve width onto `--overview-panel-reserve` on `conversation-view` so our unified 8px horizontal
//     rhythm keeps the message stream and bottom composer dock pixel-aligned when Overview is opened.
func patchDesktopOverviewPanel(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	out := reDesktopOverviewNoAutoOpen.ReplaceAll(raw, []byte(`${1}${4}===!0&&(${3}||${5}||${6})${7}`))
	out = reDesktopOverviewReserveVar.ReplaceAll(out, []byte(`${1}"--overview-panel-reserve":${2},${3}`))
	return out
}

// patchDesktopBaseUIAnimationAbort fixes an upstream Base UI unmount deadlock on mobile:
// when a modal BottomSheet (such as the composer "+" context drawer) starts its 500ms CSS
// exit transition right as the native OS photo/file picker suspends the WebView, the Web
// Animations API rejects `animation.finished` with AbortError and leaves `getAnimations()`
// empty. Upstream's `.catch()` only retries when animations are still running, so
// `flushSync(forceUnmount)` is never called — leaving the closed off-screen dialog mounted
// with modal FloatingFocusManager stealing focus away from `[data-lexical-editor="true"]`.
func patchDesktopBaseUIAnimationAbort(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	return reDesktopBaseUIAnimCatch.ReplaceAll(
		raw,
		[]byte(`Promise.all($1.getAnimations().map($2=>$2.finished)).then(()=>{$3?.aborted||$4.flushSync($5)}).catch(()=>{var $6=$1.getAnimations();$3?.aborted||($6.length>0&&$6.some($7=>$7.pending||$7.playState!=="finished")?$8():$4.flushSync($5))})`),
	)
}

// patchDesktopSidebarSectionScroll disables sticky pinning on virtualized sidebar section headers
// (e.g. "项目" / "运行中") so the top section header scrolls together with the list items.
func patchDesktopSidebarSectionScroll(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	return reDesktopSidebarStickyHeader.ReplaceAll(raw, []byte(`if(!1)$1`))
}

// patchDesktopMobileHomeComposer promotes the git/worktree selector from the bottom of the
// mobile home composer card into the top host/workspace bar (toolbarPlacement:"top"), matching
// desktop home so host, workspace, and branch sit on a single row above the input box.
func patchDesktopMobileHomeComposer(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	return reDesktopMobileHomeComposer.ReplaceAll(
		raw,
		[]byte(`showBottomToolbar:!0,toolbarPlacement:"top",renderToolbarLeading:__mgyV=>$1.createElement($2,{menuSide:"top",afterProjectContent:__mgyV})`),
	)
}

// patchDesktopConversationScrollbar keeps the custom vertical overlay scrollbar mounted inside
// each conversation's `[data-autoscroll-overlay-host]` (between topbar and composer top edge)
// instead of portaling it to the outer `[data-testid="conversation-view"]` where it extended down
// past the bottom composer dock. Without `portalContainer`, upstream `WV`/`vEc` automatically
// computes thumb size, offset, click, and drag strictly from `autoscroll-viewport.clientHeight`.
func patchDesktopConversationScrollbar(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	out := reDesktopMainScrollbarPortal.ReplaceAll(raw, []byte(`${1}void 0${2}`))
	out = reDesktopSubScrollbarPortal.ReplaceAll(out, []byte(`${1}void 0${2}`))
	return out
}

func buildMainJSVariant(rawUpstream []byte, lang string) *desktopStaticCacheItem {
	localized := localizeMainJSCheckedForLang(patchDesktopConversationScrollbar(patchDesktopMediaPlaybackDefaults(patchDesktopOverviewPanel(patchDesktopAttachmentReorder(patchDesktopBaseUIAnimationAbort(patchDesktopMobileHomeComposer(patchDesktopSidebarSectionScroll(patchDesktopConversationOrder(patchDesktopFileLimits(rawUpstream), lang)))))))), lang)
	h := sha256.Sum256(localized)
	etag := fmt.Sprintf(`W/"%x-%s"`, h[:8], lang)

	var gzBuf bytes.Buffer
	gw, _ := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
	_, _ = gw.Write(localized)
	_ = gw.Close()

	return &desktopStaticCacheItem{
		contentType: "application/javascript; charset=utf-8",
		etag:        etag,
		rawBody:     localized,
		gzipBody:    gzBuf.Bytes(),
	}
}

// WarmupDesktopStatic proactively caches upstream main.js in memory and pre-builds the
// active gateway language variant so desktop page loads have near-zero latency.
func (p *Proxy) WarmupDesktopStatic(port int, token string) {
	if port == 0 || p.mediumClient == nil {
		return
	}
	targetURL := p.upstreamURL(port, "/main.js")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return
	}
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return
	}

	rawBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}

	desktopStaticCacheMu.Lock()
	desktopRawMainJS = rawBytes
	desktopRawMainJSPort = port
	desktopStaticCacheMu.Unlock()

	defaultLang := i18n.GetLang()
	item := buildMainJSVariant(rawBytes, defaultLang)
	putDesktopStaticCache("/main.js:"+defaultLang, item)
	slog.Info(fmt.Sprintf("[Proxy] ⚡ Pre-warmed desktop main.js [%s] (%d KB gzip)", defaultLang, len(item.gzipBody)/1024))

	// Best-effort pre-warm upstream Antigravity 2.41+ /i18n/<locale>.json catalog so first render is instant.
	if i18nPath := "/i18n/" + desktopUpstreamLocale(defaultLang) + ".json"; IsDesktopI18nCatalogPath(i18nPath) {
		i18nURL := p.upstreamURL(port, i18nPath)
		i18nCtx, i18nCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if i18nReq, err := http.NewRequestWithContext(i18nCtx, http.MethodGet, i18nURL, nil); err == nil {
			if token != "" {
				i18nReq.Header.Set("x-codeium-csrf-token", token)
			}
			if i18nResp, err := p.mediumClient.Do(i18nReq); err == nil {
				if i18nResp.StatusCode == http.StatusOK {
					if rawI18n, err := io.ReadAll(i18nResp.Body); err == nil && len(rawI18n) > 0 {
						patched := false
						rawI18n, patched = patchDesktopI18nCatalog(i18nPath, rawI18n)
						cType := i18nResp.Header.Get("Content-Type")
						if cType == "" {
							cType = "application/json; charset=utf-8"
						}
						etag := i18nResp.Header.Get("Etag")
						if etag == "" || patched {
							h := sha256.Sum256(rawI18n)
							etag = fmt.Sprintf(`W/"%x"`, h[:8])
						}
						var gzBuf bytes.Buffer
						gw, _ := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
						_, _ = gw.Write(rawI18n)
						_ = gw.Close()
						putDesktopStaticCache(i18nPath, &desktopStaticCacheItem{
							contentType: cType,
							etag:        etag,
							rawBody:     rawI18n,
							gzipBody:    gzBuf.Bytes(),
						})
						slog.Info(fmt.Sprintf("[Proxy] ⚡ Pre-warmed desktop %s (%d KB gzip)", i18nPath, len(gzBuf.Bytes())/1024))
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(i18nResp.Body, 4096))
				}
				_ = i18nResp.Body.Close()
			}
		}
		i18nCancel()
	}

	// Proactively pre-warm GetAuthStatus and GetCascadeNuxes in background so initial desktop load has 0ms latency
	go func() {
		isStillActive := func() bool {
			curPort, curToken := p.ActiveUpstream()
			return curPort == port && curToken == token
		}
		if !isStillActive() {
			return
		}

		// 1. Pre-warm GetAuthStatus (upstream Google Auth latency is 3.5s - 6.5s)
		authURL := p.upstreamLSURL(port, "GetAuthStatus")
		authCtx, authCancel := context.WithTimeout(context.Background(), 15*time.Second)
		authReq, err := http.NewRequestWithContext(authCtx, http.MethodPost, authURL, strings.NewReader("{}"))
		if err == nil {
			authReq.Header.Set("Content-Type", "application/json")
			authReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				authReq.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := p.mediumClient.Do(authReq)
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					if data, err := io.ReadAll(resp.Body); err == nil && len(data) > 0 && isStillActive() {
						p.authStatusCacheMu.Lock()
						if isStillActive() {
							p.authStatusCacheBody = data
							p.authStatusCacheHeaders = resp.Header.Clone()
							p.authStatusCachedAt = time.Now()
							slog.Info("[Proxy] ⚡ Pre-warmed GetAuthStatus cache (0ms first load)")
						}
						p.authStatusCacheMu.Unlock()
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				}
				_ = resp.Body.Close()
			}
		}
		authCancel()

		if !isStillActive() {
			return
		}

		// 2. Pre-warm GetCascadeNuxes (upstream latency 300-900ms)
		nuxClient := p.shortClient
		if nuxClient == nil {
			nuxClient = p.mediumClient
		}
		if nuxClient == nil {
			return
		}
		nuxURL := p.upstreamLSURL(port, "GetCascadeNuxes")
		nuxCtx, nuxCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer nuxCancel()
		nuxReq, err := http.NewRequestWithContext(nuxCtx, http.MethodPost, nuxURL, strings.NewReader("{}"))
		if err == nil {
			nuxReq.Header.Set("Content-Type", "application/json")
			nuxReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				nuxReq.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := nuxClient.Do(nuxReq)
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					if data, err := io.ReadAll(resp.Body); err == nil && len(data) > 0 && isStillActive() {
						p.nuxCacheMu.Lock()
						if isStillActive() {
							p.nuxCacheBody = data
							p.nuxCacheHeaders = resp.Header.Clone()
							p.nuxCachedAt = time.Now()
							slog.Info("[Proxy] ⚡ Pre-warmed GetCascadeNuxes cache (0ms first load)")
						}
						p.nuxCacheMu.Unlock()
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				}
				_ = resp.Body.Close()
			}
		}
	}()
}

// desktopStaticCacheControl lets browsers keep static assets for a day, except main.js: its
// content changes whenever the localization dictionaries or selected language change.
func desktopStaticCacheControl(path string) string {
	if path == "/main.js" || IsDesktopI18nCatalogPath(path) {
		return "no-cache"
	}
	return "public, max-age=86400, stale-while-revalidate=604800"
}

// HandleDesktopStatic serves desktop static assets with in-memory caching, pre-compressed gzip,
// per-language desktop bundle localization (zh / zh-Hant / en / ja / tr), and conditional 304 validation.
func (p *Proxy) HandleDesktopStatic(w http.ResponseWriter, r *http.Request) {
	p.mu.RLock()
	port := p.activePort
	token := p.activeToken
	p.mu.RUnlock()

	if port == 0 {
		http.Error(w, "Antigravity language_server is not connected", http.StatusServiceUnavailable)
		return
	}

	path := r.URL.Path
	if !IsDesktopStaticPath(path) {
		http.NotFound(w, r)
		return
	}
	lang := ""
	cacheKey := path
	if path == "/main.js" {
		lang = ResolveDesktopLang(r)
		cacheKey = "/main.js:" + lang
	}

	desktopStaticCacheMu.RLock()
	item := desktopStaticCache[cacheKey]
	cachedRawMain := desktopRawMainJS
	cachedRawPort := desktopRawMainJSPort
	desktopStaticCacheMu.RUnlock()

	if item == nil {
		flightKey := fmt.Sprintf("%d:%s", port, cacheKey)
		desktopStaticFlightsMu.Lock()
		fl, inFlight := desktopStaticFlights[flightKey]
		if !inFlight {
			fl = &desktopStaticFlight{done: make(chan struct{})}
			desktopStaticFlights[flightKey] = fl
			desktopStaticFlightsMu.Unlock()

			func() {
				defer func() {
					desktopStaticFlightsMu.Lock()
					delete(desktopStaticFlights, flightKey)
					desktopStaticFlightsMu.Unlock()
					close(fl.done)
				}()

				// Fast path for /main.js: if raw upstream bundle is already cached in memory for this port,
				// derive the requested language variant locally without re-fetching from upstream.
				if path == "/main.js" && cachedRawPort == port && len(cachedRawMain) > 0 {
					built := buildMainJSVariant(cachedRawMain, lang)
					putDesktopStaticCache(cacheKey, built)
					fl.item = built
					fl.status = http.StatusOK
					return
				}

				targetURL := p.upstreamURL(port, path)
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
				if err != nil {
					fl.err = err
					fl.status = http.StatusInternalServerError
					return
				}
				if token != "" {
					req.Header.Set("x-codeium-csrf-token", token)
				}
				resp, err := p.mediumClient.Do(req)
				if err != nil {
					fl.err = err
					fl.status = http.StatusBadGateway
					return
				}
				defer resp.Body.Close()

				rawBytes, readErr := io.ReadAll(resp.Body)
				if resp.StatusCode != http.StatusOK {
					fl.status = resp.StatusCode
					fl.body = rawBytes
					return
				}
				if readErr != nil {
					fl.err = readErr
					fl.status = http.StatusInternalServerError
					return
				}

				if path == "/main.js" {
					desktopStaticCacheMu.Lock()
					desktopRawMainJS = rawBytes
					desktopRawMainJSPort = port
					desktopStaticCacheMu.Unlock()

					built := buildMainJSVariant(rawBytes, lang)
					putDesktopStaticCache(cacheKey, built)
					fl.item = built
					fl.status = http.StatusOK
					return
				}

				patched := false
				if IsDesktopI18nCatalogPath(path) {
					rawBytes, patched = patchDesktopI18nCatalog(path, rawBytes)
				}
				cType := resp.Header.Get("Content-Type")
				if cType == "" {
					if strings.HasSuffix(path, ".json") {
						cType = "application/json; charset=utf-8"
					} else {
						cType = "application/javascript; charset=utf-8"
					}
				}
				etag := resp.Header.Get("Etag")
				if etag == "" || patched {
					h := sha256.Sum256(rawBytes)
					etag = fmt.Sprintf(`W/"%x"`, h[:8])
				}

				var gzBuf bytes.Buffer
				gw, _ := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
				_, _ = gw.Write(rawBytes)
				_ = gw.Close()

				built := &desktopStaticCacheItem{
					contentType: cType,
					etag:        etag,
					rawBody:     rawBytes,
					gzipBody:    gzBuf.Bytes(),
				}
				putDesktopStaticCache(cacheKey, built)
				fl.item = built
				fl.status = http.StatusOK
			}()
		} else {
			desktopStaticFlightsMu.Unlock()
			select {
			case <-fl.done:
			case <-r.Context().Done():
				return
			}
		}

		if fl.err != nil {
			http.Error(w, fl.err.Error(), fl.status)
			return
		}
		if fl.item == nil {
			status := fl.status
			if status == 0 {
				status = http.StatusBadGateway
			}
			w.WriteHeader(status)
			_, _ = w.Write(fl.body)
			return
		}
		item = fl.item
	}

	// 304 Not Modified validation
	if match := r.Header.Get("If-None-Match"); match != "" && (match == item.etag || match == "*") {
		w.Header().Set("ETag", item.etag)
		w.Header().Set("Cache-Control", desktopStaticCacheControl(path))
		if path == "/main.js" {
			w.Header().Set("Vary", "Accept-Encoding, Cookie, Accept-Language")
		}
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", item.contentType)
	w.Header().Set("ETag", item.etag)
	w.Header().Set("Cache-Control", desktopStaticCacheControl(path))
	if path == "/main.js" {
		w.Header().Set("Vary", "Accept-Encoding, Cookie, Accept-Language")
	} else {
		w.Header().Set("Vary", "Accept-Encoding")
	}

	if web.AcceptsGzip(r) && len(item.gzipBody) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(item.gzipBody)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(item.gzipBody)
	} else {
		w.Header().Set("Content-Length", strconv.Itoa(len(item.rawBody)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(item.rawBody)
	}
}

func desktopUpstreamLocale(lang string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return "zh-CN"
	case i18n.LangZhHant:
		return "zh-TW"
	case i18n.LangJa:
		return "ja"
	case i18n.LangTr:
		return "tr"
	default:
		return "en"
	}
}

func rewriteDesktopAssetTag(htmlStr string, re *regexp.Regexp, attrPrefix, version, extraQuery string) string {
	return re.ReplaceAllStringFunc(htmlStr, func(m string) string {
		sub := re.FindStringSubmatch(m)
		v := version
		if len(sub) > 1 && sub[1] != "" {
			v = sub[1] + "-" + version
		}
		return attrPrefix + "?v=" + v + extraQuery + `"`
	})
}

func desktopManifestHrefForLang(lang string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return "/manifest.json"
	case i18n.LangZhHant:
		return "/manifest-zh-hant.json"
	case i18n.LangJa:
		return "/manifest-ja.json"
	case i18n.LangTr:
		return "/manifest-tr.json"
	default:
		return "/manifest-en.json"
	}
}

// angeGravityOfficialLogoSVG embeds the official AnGe-Gravity vector mark (web/icons/icon.svg)
// at 48x48 so the connecting screen renders instantaneously even while upstream assets are offline.
const angeGravityOfficialLogoSVG = `<svg class="splash-logo-svg" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="48" height="48" aria-hidden="true">
  <defs>
    <filter id="mg-outer-blur" filterUnits="userSpaceOnUse" x="-128" y="-128" width="768" height="768" color-interpolation-filters="sRGB">
      <feGaussianBlur stdDeviation="35"/>
    </filter>
    <filter id="mg-inner-blur" filterUnits="userSpaceOnUse" x="0" y="140" width="512" height="360" color-interpolation-filters="sRGB">
      <feGaussianBlur stdDeviation="24"/>
    </filter>
    <linearGradient id="mg-outer-base" x1="15%" y1="95%" x2="85%" y2="10%">
      <stop offset="0%" stop-color="#4A9BFF"/>
      <stop offset="50%" stop-color="#3386FF"/>
      <stop offset="100%" stop-color="#3F8EFF"/>
    </linearGradient>
    <linearGradient id="mg-inner-base" x1="15%" y1="90%" x2="85%" y2="10%">
      <stop offset="0%" stop-color="#4DA2FF"/>
      <stop offset="50%" stop-color="#2E82FF"/>
      <stop offset="100%" stop-color="#4A8DFF"/>
    </linearGradient>
    <clipPath id="mg-clip-outer">
      <path d="M 256.00 98.16 C 312.43 98.16, 330.19 176.54, 349.00 254.91 C 362.59 321.79, 402.30 374.04, 416.93 392.85 C 421.11 399.12, 414.84 406.44, 404.39 405.39 C 399.16 405.39, 396.03 403.30, 392.89 401.21 C 316.61 349.53, 323.93 239.24, 256.00 239.24 C 188.07 239.24, 195.39 349.53, 119.11 401.21 C 115.97 403.30, 112.84 405.39, 107.61 405.39 C 97.16 406.44, 90.89 399.12, 95.07 392.85 C 109.70 374.04, 149.41 321.79, 163.00 254.91 C 181.81 176.54, 199.57 98.16, 256.00 98.16 Z"/>
    </clipPath>
    <clipPath id="mg-clip-inner">
      <path d="M 256.00 275.00 C 288.00 275.00, 300.00 312.00, 316.00 348.00 C 326.00 371.00, 342.00 386.00, 351.00 394.00 C 355.00 398.00, 351.00 404.00, 342.00 404.00 C 335.00 404.00, 329.00 400.00, 323.00 394.00 C 296.00 371.00, 286.00 332.00, 256.00 332.00 C 226.00 332.00, 216.00 371.00, 189.00 394.00 C 183.00 400.00, 177.00 404.00, 170.00 404.00 C 161.00 404.00, 157.00 398.00, 161.00 394.00 C 170.00 386.00, 186.00 371.00, 196.00 348.00 C 212.00 312.00, 224.00 275.00, 256.00 275.00 Z"/>
    </clipPath>
  </defs>
  <g transform="translate(256 256) scale(1.3800) translate(-256 -252)">
    <g clip-path="url(#mg-clip-outer)">
      <rect x="-128" y="-128" width="768" height="768" fill="url(#mg-outer-base)"/>
      <g filter="url(#mg-outer-blur)">
        <ellipse cx="256" cy="283" rx="138" ry="92" fill="#2E83FF" opacity="0.95"/>
        <ellipse cx="114" cy="384" rx="70" ry="54" fill="#62ACFF" opacity="0.72"/>
        <ellipse cx="398" cy="380" rx="72" ry="56" fill="#3B8BFF" opacity="0.88"/>
        <ellipse cx="174" cy="184" rx="60" ry="74" transform="rotate(-14 174 184)" fill="#45CC67"/>
        <ellipse cx="180" cy="236" rx="46" ry="40" fill="#29B9A6" opacity="0.52"/>
        <ellipse cx="222" cy="118" rx="56" ry="45" fill="#FBC418"/>
        <ellipse cx="262" cy="110" rx="50" ry="40" fill="#FC891F"/>
        <ellipse cx="318" cy="146" rx="62" ry="60" transform="rotate(14 318 146)" fill="#FB4D3A"/>
        <ellipse cx="324" cy="212" rx="48" ry="38" fill="#6D7DF2" opacity="0.46"/>
      </g>
    </g>
    <g clip-path="url(#mg-clip-inner)">
      <rect x="120" y="240" width="272" height="190" fill="url(#mg-inner-base)"/>
      <g filter="url(#mg-inner-blur)">
        <ellipse cx="208" cy="318" rx="48" ry="40" fill="#2AD0A2" opacity="0.56"/>
        <ellipse cx="256" cy="283" rx="46" ry="28" fill="#63BCFF" opacity="0.76"/>
        <ellipse cx="308" cy="320" rx="48" ry="40" fill="#707EF7" opacity="0.46"/>
        <ellipse cx="256" cy="350" rx="76" ry="44" fill="#2B80FF" opacity="0.84"/>
      </g>
    </g>
  </g>
</svg>`

const desktopConnectingSplashTemplate = `<!DOCTYPE html>
<html lang="__HTML_LANG__">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover" />
  <meta name="color-scheme" content="light dark" />
  <meta name="theme-color" content="#fafafa" media="(prefers-color-scheme: light)" />
  <meta name="theme-color" content="#131c2e" media="(prefers-color-scheme: dark)" />
  <meta name="apple-mobile-web-app-capable" content="yes" />
  <meta name="apple-mobile-web-app-status-bar-style" content="default" />
  <meta name="apple-mobile-web-app-title" content="AnGe-Gravity" />
  <meta name="application-name" content="AnGe-Gravity" />
  <title>__PAGE_TITLE__</title>
  <link rel="manifest" href="__MANIFEST_HREF__?v=7" />
  <link rel="icon" type="image/x-icon" href="/favicon.ico?v=6" />
  <link rel="icon" type="image/svg+xml" href="/icons/icon.svg?v=6" />
  <link rel="icon" type="image/png" sizes="32x32" href="/icons/favicon-32.png?v=6" />
  <link rel="icon" type="image/png" sizes="192x192" href="/icons/icon-192.png?v=6" />
  <link rel="apple-touch-icon" href="/icons/apple-touch-icon.png?v=6" />
  <style>
    :root {
      --splash-bg: #131c2e;
      --splash-ink: #edf2f7;
      --splash-status-ink: #e2e8f0;
      --splash-muted: #94a3b8;
      --splash-ring-track: rgba(148, 179, 218, 0.24);
      --splash-ring-head: #2dd4bf;
    }
    @media (prefers-color-scheme: light) {
      :root {
        --splash-bg: #fafafa;
        --splash-ink: #18181b;
        --splash-status-ink: #27272a;
        --splash-muted: #71717a;
        --splash-ring-track: rgba(24, 24, 27, 0.14);
        --splash-ring-head: #0f766e;
      }
    }
    *, *::before, *::after { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      width: 100%;
      height: 100%;
      background: var(--splash-bg);
      color: var(--splash-ink);
      font-family: "Google Sans Flex", "Google Sans", -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Noto Sans SC", "Hiragino Sans GB", "Helvetica Neue", Arial, sans-serif;
      -webkit-font-smoothing: antialiased;
    }
    body {
      min-height: 100vh;
      min-height: 100dvh;
      padding: calc(env(safe-area-inset-top, 0px) + 24px) 24px calc(env(safe-area-inset-bottom, 0px) + 24px);
      display: flex;
      align-items: center;
      justify-content: center;
    }
    .splash-stack {
      width: 100%;
      max-width: 320px;
      display: flex;
      flex-direction: column;
      align-items: center;
      text-align: center;
    }
    .splash-logo {
      width: 48px;
      height: 48px;
      display: flex;
      align-items: center;
      justify-content: center;
      flex-shrink: 0;
    }
    .splash-logo-svg {
      width: 48px;
      height: 48px;
      display: block;
    }
    .splash-brand {
      margin: 12px 0 0;
      font-size: 21px;
      font-weight: 600;
      line-height: 1.25;
      letter-spacing: -0.018em;
      color: var(--splash-ink);
      max-width: 100%;
      overflow-wrap: anywhere;
    }
    .splash-status {
      margin: 20px 0 0;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 8px;
      font-size: 14.5px;
      font-weight: 500;
      line-height: 1.4;
      color: var(--splash-status-ink);
    }
    .splash-ring {
      width: 14px;
      height: 14px;
      border-radius: 50%;
      border: 1.75px solid var(--splash-ring-track);
      border-top-color: var(--splash-ring-head);
      animation: splash-spin 0.85s linear infinite;
      flex-shrink: 0;
    }
    .splash-reason {
      margin: 8px 0 0;
      max-width: 300px;
      font-size: 12.5px;
      font-weight: 400;
      line-height: 1.55;
      color: var(--splash-muted);
      overflow-wrap: break-word;
    }
    @keyframes splash-spin {
      to { transform: rotate(360deg); }
    }
    @media (prefers-reduced-motion: reduce) {
      .splash-ring { animation-duration: 2.4s; }
    }
  </style>
</head>
<body>
  <main class="splash-stack" role="status" aria-live="polite">
    <div class="splash-logo" data-row="logo">__LOGO_SVG__</div>
    <h1 class="splash-brand" data-row="brand">AnGe-Gravity</h1>
    <div class="splash-status" data-row="status">
      <span class="splash-ring" aria-hidden="true"></span>
      <span class="splash-status-text">__STATUS_TEXT__</span>
    </div>
    <p class="splash-reason" data-row="reason">__REASON_TEXT__</p>
  </main>
  <script>setTimeout(() => location.reload(), 2000);</script>
</body>
</html>`

func desktopConnectingSplashHTML(lang string) []byte {
	return desktopConnectingSplashHTMLWithReason(lang, "")
}

func desktopConnectingSplashHTMLWithReason(lang, customReason string) []byte {
	htmlLang := "en"
	title := "AnGe-Gravity · Connecting…"
	statusText := "Connecting…"
	reasonText := "Starting agent service (language_server), entering automatically when ready"
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		htmlLang = "zh-CN"
		title = "AnGe-Gravity · 正在连接…"
		statusText = "正在连接…"
		reasonText = "智能体服务（language_server）启动中，就绪后自动进入"
	case i18n.LangZhHant:
		htmlLang = "zh-Hant"
		title = "AnGe-Gravity · 正在連線…"
		statusText = "正在連線…"
		reasonText = "智能體服務（language_server）啟動中，就緒後自動進入"
	case i18n.LangJa:
		htmlLang = "ja"
		title = "AnGe-Gravity · 接続中…"
		statusText = "接続中…"
		reasonText = "エージェントサービス（language_server）を起動中、準備完了後に自動で開きます"
	case i18n.LangTr:
		htmlLang = "tr"
		title = "AnGe-Gravity · Bağlanılıyor…"
		statusText = "Bağlanılıyor…"
		reasonText = "Ajan hizmeti (language_server) başlatılıyor, hazır olduğunda otomatik açılacak"
	}
	if trimmed := strings.TrimSpace(customReason); trimmed != "" {
		reasonText = trimmed
	}
	rendered := strings.NewReplacer(
		"__HTML_LANG__", html.EscapeString(htmlLang),
		"__PAGE_TITLE__", html.EscapeString(title),
		"__MANIFEST_HREF__", html.EscapeString(desktopManifestHrefForLang(lang)),
		"__LOGO_SVG__", angeGravityOfficialLogoSVG,
		"__STATUS_TEXT__", html.EscapeString(statusText),
		"__REASON_TEXT__", html.EscapeString(reasonText),
	).Replace(desktopConnectingSplashTemplate)
	return []byte(rendered)
}

func desktopTextInterceptorJS(lang string) string {
	const safeHooksJS = `
        const UNSAFE_SEL = "code, pre, textarea, input, script, style, [contenteditable='true'], [contenteditable=''], [role='textbox'], [role='combobox'], [data-markdown-root], [data-markdown-scope], .monaco-editor, .prism-code";
        const UNSAFE_ATTR_SEL = "code, pre, script, style, [data-markdown-root], [data-markdown-scope], .monaco-editor, .prism-code";
        function isSafeEl(el) {
          if (!el || el.nodeType !== 1) return false;
          if (el.isContentEditable) return false;
          if (typeof el.closest === "function" && el.closest(UNSAFE_SEL)) return false;
          return true;
        }
        function isSafeAttrEl(el) {
          if (!el || el.nodeType !== 1) return false;
          if (typeof el.closest === "function" && el.closest(UNSAFE_ATTR_SEL)) return false;
          return true;
        }
        const nvDesc = Object.getOwnPropertyDescriptor(Node.prototype, "nodeValue");
        if (nvDesc && nvDesc.set && nvDesc.configurable) {
          Object.defineProperty(Node.prototype, "nodeValue", {
            configurable: true,
            enumerable: nvDesc.enumerable,
            get: nvDesc.get,
            set: function(val) {
              if (this.nodeType === 3 && typeof val === "string" && isSafeEl(this.parentElement)) {
                val = translateText(val);
              }
              return nvDesc.set.call(this, val);
            }
          });
        }
        const tcDesc = Object.getOwnPropertyDescriptor(Node.prototype, "textContent");
        if (tcDesc && tcDesc.set && tcDesc.configurable) {
          Object.defineProperty(Node.prototype, "textContent", {
            configurable: true,
            enumerable: tcDesc.enumerable,
            get: tcDesc.get,
            set: function(val) {
              if (typeof val === "string" && val.length > 0 && val.length <= 520) {
                if ((this.nodeType === 1 && isSafeEl(this)) || (this.nodeType === 3 && isSafeEl(this.parentElement))) {
                  val = translateText(val);
                }
              }
              return tcDesc.set.call(this, val);
            }
          });
        }
        const origSetAttr = Element.prototype.setAttribute;
        Element.prototype.setAttribute = function(name, val) {
          if (typeof val === "string" && (name === "placeholder" || name === "title" || name === "aria-label") && isSafeAttrEl(this)) {
            val = translateText(val);
          }
          return origSetAttr.call(this, name, val);
        };`

	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic server-sent Chinese strings
      // (localizes quota, tier, and Mendel display strings arriving via /connect-websocket without touching code/composer)
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "输入任意内容，@ 提及，/ 触发指令",
          "Ask anything, @ to mention": "输入任意内容，@ 提及",
          ", / for actions": "，/ 触发指令",
          "No Model Selected": "未选择模型",
          "No Models Available": "无可用模型",
          "No models are available for your current project or organization.": "当前项目或组织暂无可用模型。",
          "No Project": "无项目",
          "Main Agent": "主智能体",
          "New Conversation": "新建会话",
          "New Workspace": "新建工作区",
          "Thinking...": "思考中...",
          "No conversations yet": "暂无会话",
          "Pinned Conversations": "置顶会话",
          "Knowledge Work": "知识工作模式",
          "Simplified interface for research, writing, and everyday tasks.": "精简界面，适合调研、写作与日常任务。",
          "Software Engineering": "软件工程模式",
          "Full interface for coding, developer tools, and managing agents.": "完整界面，适合编程、开发工具与多智能体管理。",
          "Gemini Models": "Gemini 模型群",
          "Claude and GPT models": "Claude 与 GPT 模型群",
          "Weekly Limit Remaining": "每周剩余额度",
          "Five Hour Limit Remaining": "5 小时剩余额度",
          "You are subscribed to the best Google AI plan.": "您已订阅最高级别的 Google AI 套餐。",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "同一分组内的模型共享每周额度与 5 小时额度。额度按 Token 成本等比例消耗，因此任务越短或使用越经济的模型，额度可用越久。5 小时额度用于平滑整体需求、在所有用户间公平分配全球算力，而每周额度则与您的个人套餐直接挂钩。",
          "Manage project folders and settings.": "管理项目文件夹与设置。",
          "Manage workspace folders and settings.": "管理工作区文件夹与设置。",
          "Mcp Tools": "MCP 工具",
          "Run until the specified goal is completely finished.": "持续运行直到指定目标全部完成。",
          "Compact the conversation now (summarize history to free up the context window).": "立即压缩当前会话（总结历史以释放上下文窗口）。",
          "Run an instruction on a recurring schedule or as a one-time timer.": "按周期计划或一次性定时执行指令。",
          "Invoke a browser agent for web tasks.": "调用浏览器智能体执行网页任务。",
          "Plan carefully before executing a task.": "执行任务前先进行详细规划。",
          "Interview me to align on a plan.": "通过互动提问与我对齐方案细节。",
          "Invoke a team of agents to autonomously tackle large projects.": "调用智能体团队自主协作完成大型项目。",
          "Persist a correction or setup so the agent remembers it in future tasks.": "保存纠正或配置，使智能体在后续任务中记住。",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "启动深度思考、多视角规划与严格验证的复杂任务工作流。",
          "Design and create a scheduled background automation.": "设计并创建后台定时自动化任务。",
          "Manage plugins — install, enable, disable, or create plugins.": "管理插件——安装、启用、禁用或创建插件。",
          "Copy Project Name": "复制项目名称",
          "Copy Workspace Name": "复制工作区名称",
          "Project Settings": "项目设置",
          "Workspace Settings": "工作区设置",
          "Delete Project": "删除项目",
          "Delete Workspace": "删除工作区",
          "Archive Project": "归档项目",
          "Archive Workspace": "归档工作区",
          "Pin Project": "置顶项目",
          "Unpin Project": "取消置顶项目",
          "Pin Workspace": "置顶工作区",
          "Unpin Workspace": "取消置顶工作区",
          "Custom Order": "自定义排序",
          "Manual Order": "手动排序",
          "Sort Projects": "项目排序",
          "Sort Workspaces": "工作区排序",
          "Auto Pin": "自动置顶",
          "This Computer": "本机",
          "This computer": "本机",
          "This Machine": "本机",
          "This machine": "本机",
          "Local Computer": "本机",
          "Local computer": "本机",
          "Local Machine": "本机",
          "Local machine": "本机",
          "此计算机": "本机",
          "本机电脑": "本机",
          "本地计算机": "本机",
          "本地电脑": "本机",
          "Switch to This Computer": "切换到本机",
          "Switch to this computer": "切换到本机",
          "切换到此计算机": "切换到本机",
          "切换到本机电脑": "切换到本机",
          "Clone from This Computer": "从本机克隆",
          "Clone from this computer": "从本机克隆",
          "从此计算机克隆": "从本机克隆",
          "从本机电脑克隆": "从本机克隆",
          "Runs on this computer": "在本机运行",
          "在此计算机上运行": "在本机运行",
          "在此计算机运行": "在本机运行",
          "在本机电脑上运行": "在本机运行",
          "在本机电脑运行": "在本机运行"
        };
        const reZhLegacyHost = /(?:此计算机|本机电脑|本地计算机|本地电脑)/;
        function normalizeZhHostCompound(s) {
          return s
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)(?:上运行|运行)/g, "在本机运行")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上或/g, "在本机或")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上的/g, "在本机的")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上登录/g, "在本机登录")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上检测/g, "在本机检测")
            .replace(/(?:此计算机|本机电脑|本地计算机|本地电脑)/g, "本机");
        }
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "天", hour: "小时", minute: "分钟", second: "秒" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (dict[tr]) return text.replace(tr, dict[tr]);
          if (reZhLegacyHost.test(tr)) {
            const normHost = normalizeZhHostCompound(tr);
            if (normHost !== tr) return text.replace(tr, normHost);
          }
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) { // 'Y'
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "全部" : "部分";
              const kind = m[2] === "weekly" ? "每周" : "5 小时";
              return text.replace(tr, "您已使用" + amt + " " + kind + "额度，将在 " + fmtDur(m[3]) + " 后完全刷新。");
            }
            if ((m = reYourPlan.exec(tr))) {
              return text.replace(tr, "当前套餐：" + m[1]);
            }
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) { // 'M'
            return text.replace(tr, "该分组包含的模型：" + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) { // 'A'
            return text.replace(tr, "可用 AI 点数：" + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangZhHant:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Traditional Chinese strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "輸入任意內容，@ 提及，/ 觸發指令",
          "Ask anything, @ to mention": "輸入任意內容，@ 提及",
          ", / for actions": "，/ 觸發指令",
          "No Model Selected": "未選擇模型",
          "No Models Available": "無可用模型",
          "No models are available for your current project or organization.": "目前專案或組織暫無可用模型。",
          "No Project": "無專案",
          "Main Agent": "主智能體",
          "New Conversation": "新增對話",
          "New Workspace": "新增工作區",
          "Thinking...": "思考中...",
          "No conversations yet": "暫無對話",
          "Pinned Conversations": "已釘選對話",
          "Search settings": "搜尋設定",
          "Knowledge Work": "知識工作模式",
          "Simplified interface for research, writing, and everyday tasks.": "精簡介面，適合調研、寫作與日常任務。",
          "Software Engineering": "軟體工程模式",
          "Full interface for coding, developer tools, and managing agents.": "完整介面，適合程式開發、開發工具與多代理管理。",
          "Gemini Models": "Gemini 模型群",
          "Claude and GPT models": "Claude 與 GPT 模型群",
          "Weekly Limit Remaining": "每週剩餘額度",
          "Five Hour Limit Remaining": "5 小時剩餘額度",
          "You are subscribed to the best Google AI plan.": "您已訂閱最高等級的 Google AI 方案。",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "同一分組內的模型共享每週額度與 5 小時額度。額度按 Token 成本等比例消耗，因此任務越短或使用越經濟的模型，額度可用越久。5 小時額度用於平滑整體需求、在所有使用者間公平分配全球算力，而每週額度則與您的個人方案直接掛鉤。",
          "Manage project folders and settings.": "管理專案資料夾與設定。",
          "Manage workspace folders and settings.": "管理工作區資料夾與設定。",
          "Mcp Tools": "MCP 工具",
          "Run until the specified goal is completely finished.": "持續執行直到指定目標全部完成。",
          "Compact the conversation now (summarize history to free up the context window).": "立即壓縮目前對話（總結歷史以釋放上下文視窗）。",
          "Run an instruction on a recurring schedule or as a one-time timer.": "依週期排程或一次性定時執行指令。",
          "Invoke a browser agent for web tasks.": "呼叫瀏覽器代理執行網頁任務。",
          "Plan carefully before executing a task.": "執行任務前先進行詳細規劃。",
          "Interview me to align on a plan.": "透過互動提問與我對齊方案細節。",
          "Invoke a team of agents to autonomously tackle large projects.": "呼叫代理團隊自主協作完成大型專案。",
          "Persist a correction or setup so the agent remembers it in future tasks.": "儲存糾正或設定，使代理在後續任務中記住。",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "啟動深度思考、多視角規劃與嚴格驗證的複雜任務工作流。",
          "Design and create a scheduled background automation.": "設計並建立背景定時自動化任務。",
          "Manage plugins — install, enable, disable, or create plugins.": "管理外掛程式——安裝、啟用、停用或建立外掛程式。",
          "Copy Project Name": "複製專案名稱",
          "Copy Workspace Name": "複製工作區名稱",
          "Project Settings": "專案設定",
          "Workspace Settings": "工作區設定",
          "Delete Project": "刪除專案",
          "Delete Workspace": "刪除工作區",
          "Archive Project": "封存專案",
          "Archive Workspace": "封存工作區",
          "Pin Project": "釘選專案",
          "Unpin Project": "取消釘選專案",
          "Pin Workspace": "釘選工作區",
          "Unpin Workspace": "取消釘選工作區",
          "Custom Order": "自訂排序",
          "Manual Order": "手動排序",
          "Sort Projects": "專案排序",
          "Sort Workspaces": "工作區排序",
          "Auto Pin": "自動釘選"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "天", hour: "小時", minute: "分鐘", second: "秒" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (dict[tr]) return text.replace(tr, dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "全部" : "部分";
              const kind = m[2] === "weekly" ? "每週" : "5 小時";
              return text.replace(tr, "您已使用" + amt + " " + kind + "額度，將在 " + fmtDur(m[3]) + " 後完全重新整理。");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, "目前方案：" + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, "該分組包含的模型：" + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, "可用 AI 點數：" + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangJa:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Japanese strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "何でも質問、@ でメンション、/ でコマンド",
          "Ask anything, @ to mention": "何でも質問、@ でメンション",
          ", / for actions": "、/ でコマンド",
          "No Model Selected": "モデル未選択",
          "No Models Available": "利用可能なモデルがありません",
          "No models are available for your current project or organization.": "現在のプロジェクトまたは組織で利用可能なモデルがありません。",
          "No Project": "プロジェクトなし",
          "Main Agent": "メインエージェント",
          "New Conversation": "新しい会話",
          "New Workspace": "新規ワークスペース",
          "Thinking...": "思考中...",
          "No conversations yet": "会話はまだありません",
          "Pinned Conversations": "ピン留めした会話",
          "Search settings": "設定を検索",
          "Knowledge Work": "ナレッジワーク",
          "Simplified interface for research, writing, and everyday tasks.": "調査・執筆・日常タスク向けのシンプルな画面。",
          "Software Engineering": "ソフトウェア開発",
          "Full interface for coding, developer tools, and managing agents.": "コーディング・開発ツール・エージェント管理向けのフル画面。",
          "Gemini Models": "Gemini モデル",
          "Claude and GPT models": "Claude・GPT モデル",
          "Weekly Limit Remaining": "週間残りクォータ",
          "Five Hour Limit Remaining": "5時間残りクォータ",
          "You are subscribed to the best Google AI plan.": "最上位の Google AI プランにご加入中です。",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "各グループ内のモデルは週間枠と5時間枠を共有します。クォータはトークンコストに応じて消費されるため、短いタスクやコスト効率の高いモデルを使うほど長持ちします。5時間枠は全体の需要を平準化し、週間枠はご利用プランに直接紐づきます。",
          "Manage project folders and settings.": "プロジェクトのフォルダと設定を管理します。",
          "Manage workspace folders and settings.": "ワークスペースのフォルダと設定を管理します。",
          "Mcp Tools": "MCP ツール",
          "Run until the specified goal is completely finished.": "指定した目標が完全に完了するまで実行し続けます。",
          "Compact the conversation now (summarize history to free up the context window).": "会話を今すぐ圧縮します（履歴を要約してコンテキスト枠を解放）。",
          "Run an instruction on a recurring schedule or as a one-time timer.": "定期スケジュールまたは1回限りのタイマーで指示を実行します。",
          "Invoke a browser agent for web tasks.": "Web タスク用にブラウザエージェントを起動します。",
          "Plan carefully before executing a task.": "タスクを実行する前に慎重に計画を立てます。",
          "Interview me to align on a plan.": "対話形式の質問で計画をすり合わせます。",
          "Invoke a team of agents to autonomously tackle large projects.": "エージェントチームを呼び出して大規模プロジェクトを自律的に進めます。",
          "Persist a correction or setup so the agent remembers it in future tasks.": "修正内容や設定を保存し、今後のタスクでエージェントが記憶できるようにします。",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "深い思考・多角的な計画・厳密な検証を行う高度なワークフローを実行します。",
          "Design and create a scheduled background automation.": "バックグラウンドの定期自動化タスクを設計・作成します。",
          "Manage plugins — install, enable, disable, or create plugins.": "プラグインのインストール・有効化・無効化・作成を管理します。",
          "Copy Project Name": "プロジェクト名をコピー",
          "Copy Workspace Name": "ワークスペース名をコピー",
          "Project Settings": "プロジェクト設定",
          "Workspace Settings": "ワークスペース設定",
          "Delete Project": "プロジェクトを削除",
          "Delete Workspace": "ワークスペースを削除",
          "Archive Project": "プロジェクトをアーカイブ",
          "Archive Workspace": "ワークスペースをアーカイブ",
          "Pin Project": "プロジェクトをピン留め",
          "Unpin Project": "プロジェクトのピン留め解除",
          "Pin Workspace": "ワークスペースをピン留め",
          "Unpin Workspace": "ワークスペースのピン留め解除",
          "Custom Order": "カスタム順",
          "Manual Order": "手動順",
          "Sort Projects": "プロジェクトの並び替え",
          "Sort Workspaces": "ワークスペースの並び替え",
          "Auto Pin": "自動ピン留め"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "日", hour: "時間", minute: "分", second: "秒" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (dict[tr]) return text.replace(tr, dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "すべて" : "一部";
              const kind = m[2] === "weekly" ? "週間" : "5時間";
              return text.replace(tr, kind + "枠の" + amt + "を使用しました。" + fmtDur(m[3]) + "後に完全リセットされます。");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, "現在のプラン：" + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, "このグループのモデル：" + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, "利用可能な AI クレジット：" + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangTr:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Turkish strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Her şeyi sor, bahsetmek için @, işlemler için /",
          "Ask anything, @ to mention": "Her şeyi sor, bahsetmek için @",
          ", / for actions": ", işlemler için /",
          "No Model Selected": "Model Seçilmedi",
          "No Models Available": "Kullanılabilir Model Yok",
          "No models are available for your current project or organization.": "Mevcut projeniz veya kuruluşunuz için kullanılabilir model yok.",
          "No Project": "Proje Yok",
          "Main Agent": "Ana Ajan",
          "New Conversation": "Yeni Sohbet",
          "New Workspace": "Yeni Çalışma Alanı",
          "Thinking...": "Düşünüyor...",
          "No conversations yet": "Henüz sohbet yok",
          "Pinned Conversations": "Sabitlenen Sohbetler",
          "Search settings": "Ayarlarda ara",
          "Knowledge Work": "Bilgi Çalışması",
          "Simplified interface for research, writing, and everyday tasks.": "Araştırma, yazma ve günlük görevler için sadeleştirilmiş arayüz.",
          "Software Engineering": "Yazılım Mühendisliği",
          "Full interface for coding, developer tools, and managing agents.": "Kodlama, geliştirici araçları ve ajan yönetimi için tam arayüz.",
          "Gemini Models": "Gemini Modelleri",
          "Claude and GPT models": "Claude ve GPT modelleri",
          "Weekly Limit Remaining": "Kalan Haftalık Kota",
          "Five Hour Limit Remaining": "Kalan 5 Saatlik Kota",
          "You are subscribed to the best Google AI plan.": "En üst düzey Google AI planına abonesiniz.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Her grup içindeki modeller haftalık ve 5 saatlik kotayı paylaşır. Kota, token maliyetiyle orantılı olarak tüketilir; bu nedenle kısa görevlerde veya daha verimli modellerde limitler daha uzun dayanır. 5 saatlik limit küresel kapasiteyi adil dağıtmak için talebi dengeler, haftalık limit ise doğrudan bireysel planınıza bağlıdır.",
          "Manage project folders and settings.": "Proje klasörlerini ve ayarlarını yönetin.",
          "Manage workspace folders and settings.": "Çalışma alanı klasörlerini ve ayarlarını yönetin.",
          "Mcp Tools": "MCP Araçları",
          "Run until the specified goal is completely finished.": "Belirtilen hedef tamamen tamamlanana kadar çalıştır.",
          "Compact the conversation now (summarize history to free up the context window).": "Sohbeti şimdi sıkıştır (bağlam penceresini boşaltmak için geçmişi özetle).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Bir talimatı yinelenen zamanlamada veya tek seferlik zamanlayıcıda çalıştır.",
          "Invoke a browser agent for web tasks.": "Web görevleri için tarayıcı ajanı başlat.",
          "Plan carefully before executing a task.": "Görevi yürütmeden önce dikkatlice planla.",
          "Interview me to align on a plan.": "Planı netleştirmek için bana sorular sor.",
          "Invoke a team of agents to autonomously tackle large projects.": "Büyük projeleri otonom çözmek için ajan ekibi başlat.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Ajanın gelecekteki görevlerde hatırlaması için düzeltmeyi veya kurulumu kaydet.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Derin düşünme, çoklu bakış açısı ve sıkı doğrulama içeren iş akışı çalıştır.",
          "Design and create a scheduled background automation.": "Zamanlanmış arka plan otomasyonu tasarla ve oluştur.",
          "Manage plugins — install, enable, disable, or create plugins.": "Eklentileri yönet — yükle, etkinleştir, devre dışı bırak veya oluştur.",
          "Copy Project Name": "Proje Adını Kopyala",
          "Copy Workspace Name": "Çalışma Alanı Adını Kopyala",
          "Project Settings": "Proje Ayarları",
          "Workspace Settings": "Çalışma Alanı Ayarları",
          "Delete Project": "Projeyi Sil",
          "Delete Workspace": "Çalışma Alanını Sil",
          "Archive Project": "Projeyi Arşivle",
          "Archive Workspace": "Çalışma Alanını Arşivle",
          "Pin Project": "Projeyi Sabitle",
          "Unpin Project": "Proje Sabitlemesini Kaldır",
          "Pin Workspace": "Çalışma Alanını Sabitle",
          "Unpin Workspace": "Çalışma Alanı Sabitlemesini Kaldır",
          "Custom Order": "Özel Sıra",
          "Manual Order": "Manuel Sıra",
          "Sort Projects": "Projeleri Sırala",
          "Sort Workspaces": "Çalışma Alanlarını Sırala",
          "Auto Pin": "Otomatik Sabitle"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "gün", hour: "saat", minute: "dakika", second: "saniye" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (dict[tr]) return text.replace(tr, dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "tamamını" : "bir kısmını";
              const kind = m[2] === "weekly" ? "Haftalık" : "5 saatlik";
              return text.replace(tr, kind + " limitinizin " + amt + " kullandınız, " + fmtDur(m[3]) + " içinde tamamen yenilenecek.");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, "Planınız: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, "Bu gruptaki modeller: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, "Kullanılabilir AI kredisi: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	default:
		return ""
	}
}

func desktopLangSwitcherJS(lang, pref string) string {
	autoLabel := "Auto"
	ariaLabel := "Language"
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		autoLabel = "自动"
		ariaLabel = "界面语言"
	case i18n.LangZhHant:
		autoLabel = "自動"
		ariaLabel = "介面語言"
	case i18n.LangJa:
		autoLabel = "自動"
		ariaLabel = "表示言語"
	case i18n.LangTr:
		autoLabel = "Otomatik"
		ariaLabel = "Dil"
	}
	return fmt.Sprintf(`      // Subtle Onyx-styled Desktop Workbench language selector (sidebar footer next to Settings)
      (() => {
        const currentPref = %q;
        const autoLabel = %q;
        const ariaLabel = %q;
        const settingsRe = /^(Settings|设置|系统设置|設定|系統設定|Ayarlar)$/;
        const STYLE_ID = "mgy-desktop-lang-css";
        const POPOVER_ID = "mgy-desktop-lang-popover";
        const SVG_NS = "http://www.w3.org/2000/svg";
        const opts = [
          ["auto", autoLabel],
          ["en", "English"],
          ["ja", "日本語"],
          ["tr", "Türkçe"],
          ["zh", "简体中文"],
          ["zh-Hant", "繁體中文"]
        ];
        let activePopover = null;
        let activeTrigger = null;
        let listenersBound = false;

        function resolveLabel(val) {
          for (let i = 0; i < opts.length; i++) {
            if (opts[i][0] === val) return opts[i][1];
          }
          return autoLabel;
        }

        function createSvg(size, d, cls, sw) {
          const svg = typeof document.createElementNS === "function"
            ? document.createElementNS(SVG_NS, "svg")
            : document.createElement("svg");
          svg.setAttribute("xmlns", SVG_NS);
          svg.setAttribute("width", String(size));
          svg.setAttribute("height", String(size));
          svg.setAttribute("viewBox", "0 0 24 24");
          svg.setAttribute("fill", "none");
          svg.setAttribute("stroke", "currentColor");
          svg.setAttribute("stroke-width", sw || "1.6");
          svg.setAttribute("stroke-linecap", "round");
          svg.setAttribute("stroke-linejoin", "round");
          svg.setAttribute("aria-hidden", "true");
          if (cls) svg.setAttribute("class", cls);
          const p = typeof document.createElementNS === "function"
            ? document.createElementNS(SVG_NS, "path")
            : document.createElement("path");
          p.setAttribute("d", d);
          svg.appendChild(p);
          return svg;
        }

        function detectDark(anchor) {
          const docEl = document.documentElement;
          const body = document.body;
          if (docEl && (docEl.classList.contains("dark") || docEl.classList.contains("theme-dark") || docEl.getAttribute("data-theme") === "dark" || (docEl.style && docEl.style.colorScheme === "dark"))) return true;
          if (body && (body.classList.contains("dark") || body.classList.contains("theme-dark") || body.getAttribute("data-theme") === "dark")) return true;
          let cur = anchor || body;
          for (let depth = 0; cur && depth < 6; depth++) {
            try {
              const bg = window.getComputedStyle(cur).backgroundColor;
              const m = /rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)(?:\s*,\s*([0-9.]+))?\s*\)/i.exec(bg || "");
              if (m) {
                const alpha = m[4] === undefined ? 1 : parseFloat(m[4]);
                if (!isNaN(alpha) && alpha >= 0.05) {
                  return (0.299 * parseInt(m[1], 10) + 0.587 * parseInt(m[2], 10) + 0.114 * parseInt(m[3], 10)) < 128;
                }
              }
            } catch (_) {}
            cur = cur.parentElement;
          }
          return false;
        }

        function ensureLangStyles() {
          if (document.getElementById(STYLE_ID)) return;
          const style = document.createElement("style");
          style.id = STYLE_ID;
          style.textContent = [
            "#mgy-desktop-lang-select {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  flex: 0 0 auto;",
            "  min-height: calc(28px * var(--app-font-scale, 1));",
            "  max-width: calc(120px * var(--app-font-scale, 1));",
            "  padding: calc(4px * var(--app-font-scale, 1)) 8px;",
            "  border: 1px solid transparent;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  background: transparent;",
            "  color: inherit;",
            "  opacity: 0.78;",
            "  font-family: inherit;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: 1.2;",
            "  font-weight: 500;",
            "  cursor: pointer;",
            "  outline: none;",
            "  box-sizing: border-box;",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 4px;",
            "  transition: opacity 140ms ease, background-color 140ms ease, border-color 140ms ease, box-shadow 140ms ease;",
            "}",
            "#mgy-desktop-lang-select:hover {",
            "  opacity: 1;",
            "  background: var(--sidebar-muted, rgba(10, 10, 12, 0.055));",
            "}",
            "#mgy-desktop-lang-select.is-open {",
            "  opacity: 1;",
            "  background: var(--sidebar-secondary, rgba(10, 10, 12, 0.08));",
            "  border-color: var(--border, rgba(10, 10, 12, 0.1));",
            "}",
            "#mgy-desktop-lang-select:focus {",
            "  outline: none !important;",
            "}",
            "#mgy-desktop-lang-select:focus-visible {",
            "  opacity: 1;",
            "  outline: none !important;",
            "  border-color: rgba(10, 10, 12, 0.28);",
            "  box-shadow: 0 0 0 2px rgba(10, 10, 12, 0.08);",
            "}",
            "html.dark #mgy-desktop-lang-select:hover, body.dark #mgy-desktop-lang-select:hover, body.theme-dark #mgy-desktop-lang-select:hover, #mgy-desktop-lang-select[data-mgy-theme='dark']:hover {",
            "  background: var(--sidebar-muted, rgba(255, 255, 255, 0.075));",
            "}",
            "html.dark #mgy-desktop-lang-select.is-open, body.dark #mgy-desktop-lang-select.is-open, body.theme-dark #mgy-desktop-lang-select.is-open, #mgy-desktop-lang-select[data-mgy-theme='dark'].is-open {",
            "  background: var(--sidebar-secondary, rgba(255, 255, 255, 0.11));",
            "  border-color: var(--border, rgba(255, 255, 255, 0.14));",
            "}",
            "html.dark #mgy-desktop-lang-select:focus-visible, body.dark #mgy-desktop-lang-select:focus-visible, body.theme-dark #mgy-desktop-lang-select:focus-visible, #mgy-desktop-lang-select[data-mgy-theme='dark']:focus-visible {",
            "  border-color: rgba(255, 255, 255, 0.32);",
            "  box-shadow: 0 0 0 2px rgba(255, 255, 255, 0.1);",
            "}",
            "#mgy-desktop-lang-select .mgy-lang-label {",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "  white-space: nowrap;",
            "  min-width: 0;",
            "}",
            "#mgy-desktop-lang-select .mgy-lang-chevron {",
            "  flex: 0 0 auto;",
            "  opacity: 0.72;",
            "  transition: transform 150ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "#mgy-desktop-lang-select.is-open .mgy-lang-chevron {",
            "  transform: rotate(180deg);",
            "}",
            "#" + POPOVER_ID + " {",
            "  position: fixed;",
            "  z-index: 8250;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "  background: var(--card, #FFFFFF);",
            "  color: var(--foreground, #0A0A0C);",
            "  border: 1px solid var(--border, rgba(10, 10, 12, 0.1));",
            "  border-radius: var(--agy-radius-card, 19px);",
            "  box-shadow: 0 10px 28px -6px rgba(0, 0, 0, 0.12), 0 4px 10px -4px rgba(0, 0, 0, 0.06);",
            "  padding: 8px;",
            "  min-width: calc(148px * var(--app-font-scale, 1));",
            "  max-width: min(calc(240px * var(--app-font-scale, 1)), calc(100vw - 16px));",
            "  max-height: calc(100dvh - 16px);",
            "  overflow-y: auto;",
            "  scrollbar-width: none;",
            "  -ms-overflow-style: none;",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 4px;",
            "  outline: none;",
            "}",
            "#" + POPOVER_ID + "::-webkit-scrollbar {",
            "  display: none;",
            "  width: 0;",
            "  height: 0;",
            "}",
            "#" + POPOVER_ID + "[data-mgy-theme='dark'], html.dark #" + POPOVER_ID + ", body.dark #" + POPOVER_ID + ", body.theme-dark #" + POPOVER_ID + ", html[style*='color-scheme: dark'] #" + POPOVER_ID + " {",
            "  background: var(--popover, #2B3B52);",
            "  color: var(--popover-foreground, #EDF2F7);",
            "  border-color: rgba(148, 179, 218, 0.38);",
            "  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
            "}",
            "#" + POPOVER_ID + " .mgy-lang-option {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  margin: 0;",
            "  width: 100%%;",
            "  min-height: calc(30px * var(--app-font-scale, 1));",
            "  padding: calc(6px * var(--app-font-scale, 1)) 10px;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  background: transparent;",
            "  color: inherit;",
            "  font-family: inherit;",
            "  font-size: var(--text-compact, calc(0.8125rem * var(--app-font-scale, 1)));",
            "  line-height: 1.25;",
            "  font-weight: 400;",
            "  text-align: left;",
            "  cursor: pointer;",
            "  outline: none;",
            "  box-sizing: border-box;",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "  transition: background-color 120ms ease, color 120ms ease;",
            "}",
            "#" + POPOVER_ID + " .mgy-lang-option:hover, #" + POPOVER_ID + " .mgy-lang-option:focus-visible {",
            "  background: var(--secondary, rgba(10, 10, 12, 0.06));",
            "  outline: none;",
            "}",
            "#" + POPOVER_ID + "[data-mgy-theme='dark'] .mgy-lang-option:hover, #" + POPOVER_ID + "[data-mgy-theme='dark'] .mgy-lang-option:focus-visible, html.dark #" + POPOVER_ID + " .mgy-lang-option:hover, body.dark #" + POPOVER_ID + " .mgy-lang-option:hover, body.theme-dark #" + POPOVER_ID + " .mgy-lang-option:hover, html[style*='color-scheme: dark'] #" + POPOVER_ID + " .mgy-lang-option:hover {",
            "  background: var(--secondary, rgba(74, 93, 128, 0.34));",
            "}",
            "#" + POPOVER_ID + " .mgy-lang-option.is-selected {",
            "  font-weight: 500;",
            "  background: var(--secondary, rgba(10, 10, 12, 0.045));",
            "}",
            "#" + POPOVER_ID + "[data-mgy-theme='dark'] .mgy-lang-option.is-selected, html.dark #" + POPOVER_ID + " .mgy-lang-option.is-selected, body.dark #" + POPOVER_ID + " .mgy-lang-option.is-selected, body.theme-dark #" + POPOVER_ID + " .mgy-lang-option.is-selected, html[style*='color-scheme: dark'] #" + POPOVER_ID + " .mgy-lang-option.is-selected {",
            "  background: var(--onyx-selected, rgba(74, 93, 128, 0.38));",
            "}"
          ].join("\n");
          (document.head || document.documentElement).appendChild(style);
        }

        function safeRemove(el) {
          if (!el) return;
          if (typeof el.remove === "function") { el.remove(); return; }
          const p = el.parentNode || el.parentElement;
          if (p && typeof p.removeChild === "function") p.removeChild(el);
        }

        function closeLangPopover(restoreFocus) {
          const trig = activeTrigger;
          if (trig) {
            trig.classList.remove("is-open");
            trig.setAttribute("aria-expanded", "false");
          }
          if (activePopover) safeRemove(activePopover);
          const stray = document.getElementById(POPOVER_ID);
          if (stray) safeRemove(stray);
          activePopover = null;
          if (restoreFocus && trig && typeof trig.focus === "function") {
            try { trig.focus(); } catch (_) {}
          }
        }

        function applyLangSelection(v) {
          const nextVal = v || "auto";
          const appLang = nextVal === "auto" ? "system" : (nextVal === "zh" ? "zh-CN" : nextVal);
          closeLangPopover(false);
          if (nextVal === "auto") {
            document.cookie = "mgy_lang=; Path=/; Max-Age=0; SameSite=Lax";
            try { localStorage.removeItem("antigravity_language"); } catch (_) {}
          } else {
            document.cookie = "mgy_lang=" + nextVal + "; Path=/; Max-Age=31536000; SameSite=Lax";
            try { localStorage.setItem("antigravity_language", appLang); } catch (_) {}
          }
          const u = new URL(location.href);
          u.searchParams.delete("lang");
          if (typeof fetch === "function") {
            try {
              fetch("/gateway/ui-preferences", {
                method: "POST",
                credentials: "same-origin",
                keepalive: true,
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ appLanguage: appLang })
              }).catch(() => {});
            } catch (_) {}
          }
          location.replace(u.toString());
        }

        function positionLangPopover(trig, pop) {
          if (!trig || !pop) return;
          const rect = trig.getBoundingClientRect ? trig.getBoundingClientRect() : { left: 120, right: 204, top: 720, bottom: 748, width: 84, height: 28 };
          const vw = window.innerWidth || (document.documentElement && document.documentElement.clientWidth) || 1024;
          const vh = window.innerHeight || (document.documentElement && document.documentElement.clientHeight) || 768;
          const popRect = pop.getBoundingClientRect ? pop.getBoundingClientRect() : { width: 156, height: 176 };
          const popW = Math.max(148, popRect.width || 156);
          const popH = popRect.height || 176;

          let left = rect.right - popW;
          if (left < 8) left = rect.left;
          if (left + popW > vw - 8) left = vw - popW - 8;
          if (left < 8) left = 8;

          let top = rect.top - popH - 6;
          if (top < 8) {
            const below = rect.bottom + 6;
            top = below + popH <= vh - 8 ? below : 8;
          }
          pop.style.left = Math.round(left) + "px";
          pop.style.top = Math.round(top) + "px";
        }

        function focusLangOption(delta, fromSelected) {
          if (!activePopover || typeof activePopover.querySelectorAll !== "function") return;
          const items = activePopover.querySelectorAll('[role="option"]');
          if (!items || items.length === 0) return;
          let targetIdx = 0;
          if (fromSelected) {
            for (let i = 0; i < items.length; i++) {
              if (items[i].getAttribute("aria-selected") === "true") { targetIdx = i; break; }
            }
            if (delta === -1) targetIdx = items.length - 1;
          } else {
            let curIdx = -1;
            for (let j = 0; j < items.length; j++) {
              if (items[j] === document.activeElement) { curIdx = j; break; }
            }
            targetIdx = curIdx < 0 ? (delta < 0 ? items.length - 1 : 0) : (curIdx + delta + items.length) %% items.length;
          }
          const el = items[targetIdx];
          if (el && typeof el.focus === "function") {
            try { el.focus(); } catch (_) {}
          }
        }

        function openLangPopover(trig) {
          closeLangPopover(false);
          ensureLangStyles();
          const dark = detectDark(trig);
          trig.setAttribute("data-mgy-theme", dark ? "dark" : "light");

          const pop = document.createElement("div");
          pop.id = POPOVER_ID;
          pop.className = "agy-overlay surface-glass mgy-lang-popover";
          pop.setAttribute("role", "listbox");
          pop.setAttribute("data-testid", POPOVER_ID);
          pop.setAttribute("aria-label", ariaLabel);
          pop.setAttribute("data-mgy-theme", dark ? "dark" : "light");
          pop.addEventListener("pointerdown", (e) => { e.stopPropagation(); });

          opts.forEach(([v, l]) => {
            const selected = v === currentPref;
            const item = document.createElement("button");
            item.type = "button";
            item.className = "mgy-lang-option" + (selected ? " is-selected" : "");
            item.setAttribute("role", "option");
            item.setAttribute("aria-selected", selected ? "true" : "false");
            item.setAttribute("data-lang-value", v);

            const txt = document.createElement("span");
            txt.textContent = l;
            item.appendChild(txt);
            if (selected) {
              item.appendChild(createSvg(14, "M20 6L9 17l-5-5", "mgy-lang-check shrink-0", "1.7"));
            }
            item.addEventListener("pointerdown", (e) => { e.stopPropagation(); });
            item.addEventListener("click", (e) => {
              e.preventDefault();
              e.stopPropagation();
              applyLangSelection(v);
            });
            item.addEventListener("keydown", (e) => {
              if (!e) return;
              if (e.key === "ArrowDown") { e.preventDefault(); e.stopPropagation(); focusLangOption(1, false); }
              else if (e.key === "ArrowUp") { e.preventDefault(); e.stopPropagation(); focusLangOption(-1, false); }
              else if (e.key === "Home") { e.preventDefault(); e.stopPropagation(); const f = pop.querySelector('[role="option"]'); if (f && f.focus) f.focus(); }
              else if (e.key === "End") { e.preventDefault(); e.stopPropagation(); const all = pop.querySelectorAll('[role="option"]'); const lst = all[all.length - 1]; if (lst && lst.focus) lst.focus(); }
              else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeLangPopover(true); }
              else if (e.key === "Tab") { closeLangPopover(false); }
              else if (e.key === "Enter" || e.key === " ") { e.preventDefault(); e.stopPropagation(); applyLangSelection(v); }
            });
            pop.appendChild(item);
          });

          (document.body || document.documentElement).appendChild(pop);
          activePopover = pop;
          activeTrigger = trig;
          trig.classList.add("is-open");
          trig.setAttribute("aria-expanded", "true");
          positionLangPopover(trig, pop);
        }

        function bindGlobalDismiss() {
          if (listenersBound) return;
          listenersBound = true;
          document.addEventListener("pointerdown", (e) => {
            if (!activePopover) return;
            const t = e && e.target;
            const insidePop = t && t.closest && t.closest("#" + POPOVER_ID);
            const insideTrig = t && t.closest && t.closest("#mgy-desktop-lang-select");
            if (!insidePop && !insideTrig) closeLangPopover(false);
          }, true);
          document.addEventListener("keydown", (e) => {
            if (e && e.key === "Escape" && activePopover) {
              e.stopPropagation();
              closeLangPopover(true);
            }
          }, true);
          window.addEventListener("resize", () => {
            if (activePopover) closeLangPopover(false);
          });
          window.addEventListener("scroll", (e) => {
            if (!activePopover) return;
            const t = e && e.target;
            if (t && (t === activePopover || (activePopover.contains && activePopover.contains(t)))) return;
            if (
              activeTrigger &&
              t &&
              t !== window &&
              t !== document &&
              t !== document.documentElement &&
              t !== document.body &&
              typeof t.contains === "function" &&
              !t.contains(activeTrigger)
            ) {
              return;
            }
            closeLangPopover(false);
          }, true);
        }

        function mountLangControl() {
          if (document.getElementById("mgy-desktop-lang-select")) return true;
          const btns = document.querySelectorAll(".bg-sidebar button");
          let settingsBtn = null;
          for (let i = btns.length - 1; i >= 0; i--) {
            const txt = (btns[i].textContent || "").trim();
            if (settingsRe.test(txt)) {
              settingsBtn = btns[i];
              break;
            }
          }
          if (!settingsBtn || !settingsBtn.parentElement) return false;
          ensureLangStyles();
          bindGlobalDismiss();
          const parent = settingsBtn.parentElement;
          const row = document.createElement("div");
          row.id = "mgy-desktop-footer-row";
          row.style.cssText = "display:flex;align-items:center;gap:8px;width:100%%;";
          parent.insertBefore(row, settingsBtn);
          row.appendChild(settingsBtn);
          settingsBtn.style.flex = "1 1 auto";
          settingsBtn.style.minWidth = "0";
          settingsBtn.style.width = "auto";

          const trig = document.createElement("button");
          trig.type = "button";
          trig.id = "mgy-desktop-lang-select";
          trig.setAttribute("data-mgy-lang-trigger", "1");
          trig.setAttribute("data-value", currentPref);
          trig.setAttribute("aria-label", ariaLabel);
          trig.setAttribute("aria-haspopup", "listbox");
          trig.setAttribute("aria-expanded", "false");
          trig.setAttribute("data-mgy-theme", detectDark(settingsBtn) ? "dark" : "light");
          trig.title = ariaLabel;

          const lbl = document.createElement("span");
          lbl.className = "mgy-lang-label";
          lbl.textContent = resolveLabel(currentPref);
          trig.appendChild(lbl);
          trig.appendChild(createSvg(12, "M6 9l6 6 6-6", "mgy-lang-chevron shrink-0", "1.6"));

          trig.addEventListener("pointerdown", (e) => { e.stopPropagation(); });
          trig.addEventListener("click", (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (activePopover) closeLangPopover(false);
            else openLangPopover(trig);
          });
          trig.addEventListener("keydown", (e) => {
            if (!e) return;
            if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              e.stopPropagation();
              if (!activePopover) openLangPopover(trig);
              focusLangOption(e.key === "ArrowUp" ? -1 : 0, true);
            } else if (e.key === "Escape" && activePopover) {
              e.preventDefault();
              e.stopPropagation();
              closeLangPopover(true);
            }
          });
          activeTrigger = trig;
          row.appendChild(trig);
          return true;
        }
        window.__mgyMountLangControl = mountLangControl;
        function start() {
          if (mountLangControl()) return;
          if (typeof MutationObserver === "undefined" || !document.documentElement) return;
          const obs = new MutationObserver(() => {
            if (mountLangControl()) obs.disconnect();
          });
          obs.observe(document.documentElement, { childList: true, subtree: true });
        }
        if (document.readyState === "loading") {
          document.addEventListener("DOMContentLoaded", start);
        } else {
          start();
        }
      })();`, pref, autoLabel, ariaLabel)
}

// HandleDesktopIndex serves the official desktop web index.html with live CSRF injection,
// per-language localization (zh / zh-Hant / en / ja / tr), fast memory caching, and tablet detection redirect.
func (p *Proxy) HandleDesktopIndex(w http.ResponseWriter, r *http.Request) {
	lang := ResolveDesktopLang(r)
	pref := ResolveDesktopLangPref(r)

	// Persist explicit ?lang= override in cookie so subsequent /main.js and RPC calls stay aligned.
	if q := strings.TrimSpace(r.URL.Query().Get("lang")); q != "" {
		isSecure := auth.IsHTTPSRequest(r)
		if pref == "auto" {
			http.SetCookie(w, &http.Cookie{
				Name:     DesktopLangCookieName,
				Value:    "",
				Path:     "/",
				MaxAge:   -1,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecure,
			})
		} else {
			http.SetCookie(w, &http.Cookie{
				Name:     DesktopLangCookieName,
				Value:    pref,
				Path:     "/",
				MaxAge:   86400 * 365,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecure,
			})
		}
	}

	p.mu.RLock()
	port := p.activePort
	token := p.activeToken
	p.mu.RUnlock()

	if port == 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Vary", "Cookie, Accept-Language")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(desktopConnectingSplashHTML(lang))
		return
	}

	effectiveToken := token
	if effectiveToken == "" {
		effectiveToken = "headless-csrf-token"
	}

	ptVer := powertoolsNativeI18nVersion(lang)
	cacheKey := lang + "|" + pref + "|" + ptVer

	// Fast path: serve cached transformed HTML if upstream port, token, lang, and pref are unchanged
	desktopIndexCacheMu.RLock()
	if desktopIndexCachePort == port && desktopIndexCacheToken == token {
		if cachedBytes, ok := desktopIndexCacheHTML[cacheKey]; ok && len(cachedBytes) > 0 {
			desktopIndexCacheMu.RUnlock()

			outBytes := bytes.Replace(cachedBytes, []byte("__MGY_SRV_MS__"), []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)), 1)
			http.SetCookie(w, &http.Cookie{
				Name:     "csrfToken",
				Value:    effectiveToken,
				Path:     "/",
				SameSite: http.SameSiteLaxMode,
				Secure:   auth.IsHTTPSRequest(r),
			})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Vary", "Cookie, Accept-Language")
			w.Header().Set("Content-Length", strconv.Itoa(len(outBytes)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(outBytes)
			return
		}
	}
	desktopIndexCacheMu.RUnlock()

	targetURL := p.upstreamURL(port, "/")
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.shortClient.Do(req)
	if err != nil {
		http.Error(w, "Upstream language_server error: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			// Upstream (e.g. headless agy CLI or IDE build without embedded Workbench HTML)
			// does not serve the Workbench UI at /; return 503 without caching 404.
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			http.Error(w, "Upstream workbench UI unavailable (HTTP "+strconv.Itoa(resp.StatusCode)+")", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, fmt.Sprintf("Upstream desktop index returned HTTP %d", resp.StatusCode), http.StatusBadGateway)
		return
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "Failed to read upstream response: "+err.Error(), http.StatusInternalServerError)
		return
	}

	htmlStr := string(bodyBytes)

	// 1. Ensure fresh CSRF token is injected into window.__APP_CONFIG__
	htmlStr = reDesktopCSRF.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`"csrfToken":%q`, effectiveToken))

	// Set cookie so ConnectRPC client and WebSocket can read it
	http.SetCookie(w, &http.Cookie{
		Name:     "csrfToken",
		Value:    effectiveToken,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		Secure:   auth.IsHTTPSRequest(r),
	})

	// 2. Keep internal productName compatible while unifying visible brand to AnGe-Gravity
	// and syncing upstream Antigravity 2.41+ i18n catalog locale with the resolved gateway language.
	upstreamLocale := desktopUpstreamLocale(lang)
	if reDesktopLocale.MatchString(htmlStr) {
		htmlStr = reDesktopLocale.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`"locale":%q`, upstreamLocale))
		htmlStr = reDesktopProduct.ReplaceAllLiteralString(htmlStr, `"productName":"multigravity"`)
	} else {
		htmlStr = reDesktopProduct.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`"productName":"multigravity","locale":%q`, upstreamLocale))
	}

	// 3. Align page title
	htmlStr = reDesktopTitle.ReplaceAllLiteralString(htmlStr, "<title>AnGe-Gravity</title>")

	// 4. Set <html lang="..."> matching resolved Desktop Web Console language
	htmlLang := "en"
	manifestHref := desktopManifestHrefForLang(lang)
	switch lang {
	case i18n.LangZh:
		htmlLang = "zh-CN"
	case i18n.LangZhHant:
		htmlLang = "zh-Hant"
	case i18n.LangJa:
		htmlLang = "ja"
	case i18n.LangTr:
		htmlLang = "tr"
	}
	htmlStr = strings.Replace(htmlStr, `<html lang="en">`, fmt.Sprintf(`<html lang="%s">`, htmlLang), 1)

	// 5. Remove blocking external preconnect & stylesheet links to Google font & gstatic CDNs
	htmlStr = reDesktopPreconnect.ReplaceAllString(htmlStr, "")
	htmlStr = reDesktopFontPreconnect.ReplaceAllString(htmlStr, "")
	htmlStr = reDesktopFontStylesheet.ReplaceAllString(htmlStr, "")

	// 6. Cache-busting + language-keyed query parameters on static assets
	// (supports both unversioned `<script src="/main.js">` and Antigravity 2.41+ `<script src="/main.js?v=HASH">`).
	htmlStr = rewriteDesktopAssetTag(htmlStr, reDesktopMainJS, `src="/main.js`, desktopAssetVersion, "&lang="+lang)
	htmlStr = rewriteDesktopAssetTag(htmlStr, reDesktopPrismJS, `src="/prism_bundle.js`, desktopAssetVersion, "")
	htmlStr = rewriteDesktopAssetTag(htmlStr, reDesktopJetboxCSS, `href="/jetbox.css`, desktopAssetVersion, "")
	htmlStr = rewriteDesktopAssetTag(htmlStr, reDesktopTailwindCSS, `href="/compiled_tailwind.css`, desktopAssetVersion, "")

	// 7. Icons, metadata, system font fallback, E2EE transport shim, bootstrap, telemetry/font blocker,
	//    ancestor-safe text interceptor, host i18n sync, lang switcher, tasks tab, zh-only legacy theme migration,
	//    sidecar iframe fix, rpc-mux, powertools i18n, and immutable external bundle (AI Assist + Power Tools + Roaming Drafts)
	themePresetFix := ""
	if lang == i18n.LangZh {
		themePresetFix = desktopThemePresetFixJS
	}
	bundleVer := getDesktopBundle().version
	multigravityIconsMeta := `    <link rel="icon" type="image/x-icon" href="/favicon.ico?v=6" />
    <link rel="icon" type="image/svg+xml" href="/icons/icon.svg?v=6" />
    <link rel="icon" type="image/png" sizes="32x32" href="/icons/favicon-32.png?v=6" />
    <link rel="icon" type="image/png" sizes="192x192" href="/icons/icon-192.png?v=6" />
    <link rel="apple-touch-icon" href="/icons/apple-touch-icon.png?v=6" />
    <link rel="manifest" href="` + manifestHref + `?v=7" />
    <meta name="color-scheme" content="light dark" />
    <meta name="apple-mobile-web-app-title" content="AnGe-Gravity" />
    <meta name="application-name" content="AnGe-Gravity" />
    <meta name="apple-mobile-web-app-capable" content="yes" />
    <meta name="apple-mobile-web-app-status-bar-style" content="default" />
    <meta name="theme-color" content="#ffffff" media="(prefers-color-scheme: light)" />
    <meta name="theme-color" content="#131c2e" media="(prefers-color-scheme: dark)" />
    <style id="mgy-system-fonts-css">:root,body{--agy-font-sans:"Google Sans Flex","Google Sans",-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Noto Sans SC","Hiragino Sans GB","Helvetica Neue",Arial,sans-serif;--agy-font-mono:"Google Sans Code","SF Mono","JetBrains Mono",ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace;--font-sans:var(--agy-font-sans);--font-mono:var(--agy-font-mono);--font-family:var(--agy-font-sans);}body{font-family:var(--agy-font-sans);}</style>
    <script src="/js/e2ee.js?v=6"></script>
    <script>
      window.__MGY_DESKTOP_LANG__ = ` + strconv.Quote(lang) + `;
      // Sync remote browser clock offset against this gateway host so live elapsed timers (0s / Thinking for Ns) never freeze when client/server clocks differ.
      (() => {
        const srvMs = __MGY_SRV_MS__;
        const diff = srvMs - Date.now();
        window.__MGY_CLOCK_OFFSET_MS__ = Math.abs(diff) > 1500 ? diff : 0;
        window.__mgyServerNow = function() { return Date.now() + (window.__MGY_CLOCK_OFFSET_MS__ || 0); };
      })();
      // Ensure csrfToken cookie is present even when HTML was decrypted inside E2EE RPC (where Set-Cookie is stripped)
      (() => {
        try {
          const tok = ` + strconv.Quote(effectiveToken) + `;
          if (tok) {
            document.cookie = "csrfToken=" + encodeURIComponent(tok) + "; Path=/; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
          }
          if ("serviceWorker" in navigator) {
            navigator.serviceWorker.register("/sw.js").then(() => {
              if (window.__MGY_E2EE__ && window.__MGY_E2EE__.syncSW) window.__MGY_E2EE__.syncSW();
            }).catch(() => {});
          }
        } catch (_) {}
      })();
      // Normalize legacy /desktop or /pwa entry paths (and /desktop/c/<cid> cross-engine deep links) to / or /c/<cid> before TanStack Router boots.
      (() => {
        window.__MGY_ENTRY_PATH__ = location.pathname;
        window.__MGY_ENTRY_SEARCH__ = location.search || "";
        if (location.pathname === "/desktop" || location.pathname === "/desktop/" || location.pathname === "/pwa" || location.pathname === "/pwa/") {
          try {
            history.replaceState(history.state, "", "/" + (location.search || "") + (location.hash || ""));
          } catch (_) {}
        } else if (location.pathname.indexOf("/desktop/c/") === 0) {
          try {
            history.replaceState(history.state, "", location.pathname.slice("/desktop".length) + (location.search || "") + (location.hash || ""));
          } catch (_) {}
        }
      })();
      // iOS 26/27 Standalone Web App crispness mitigation (WebKit Bug #317153 / #301994):
      // stamp data-ios-standalone="1" before first paint and nudge compositor once on load
      // so the Liquid Glass status-bar feather layer never washes out or blurs the top header.
      (() => {
        try {
          const isIOS = /iPhone|iPad|iPod/i.test(navigator.userAgent || "") ||
            (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
          const isStandalone = window.navigator.standalone === true ||
            Boolean(window.matchMedia && window.matchMedia("(display-mode: standalone)").matches) ||
            Boolean(window.__AGY_NATIVE_APP__ && window.__AGY_NATIVE_APP__.platform === "ios");
          if (isIOS && isStandalone) {
            document.documentElement.setAttribute("data-ios-standalone", "1");
            const nudge = () => {
              try {
                if (!document.body) return;
                const fixer = document.createElement("div");
                fixer.setAttribute("aria-hidden", "true");
                fixer.style.cssText = "position:fixed;inset:0;background:rgba(255,255,255,0.004);pointer-events:none;z-index:2147483647;";
                document.body.appendChild(fixer);
                void fixer.offsetWidth;
                setTimeout(() => { try { fixer.remove(); } catch (_) {} }, 260);
              } catch (_) {}
            };
            if (document.readyState === "complete") nudge();
            else window.addEventListener("load", nudge, { once: true });
          }
        } catch (_) {}
      })();
      // Proactively prevent trapping on /onboarding?login=true
      if (location.pathname === "/onboarding") {
        const q = new URLSearchParams(location.search);
        const target = q.get("redirect") || "/";
        location.replace(target.startsWith("/onboarding") ? "/" : target);
      }
      (() => {
        const origPush = history.pushState.bind(history);
        const origReplace = history.replaceState.bind(history);
        history.pushState = function(state, unused, url) {
          if (typeof url === "string" && url.includes("/onboarding")) {
            try {
              const u = new URL(url, location.origin);
              const target = u.searchParams.get("redirect") || "/";
              return origPush(state, unused, target.startsWith("/onboarding") ? "/" : target);
            } catch (_) {
              return origPush(state, unused, "/");
            }
          }
          return origPush(state, unused, url);
        };
        history.replaceState = function(state, unused, url) {
          if (typeof url === "string" && url.includes("/onboarding")) {
            try {
              const u = new URL(url, location.origin);
              const target = u.searchParams.get("redirect") || "/";
              return origReplace(state, unused, target.startsWith("/onboarding") ? "/" : target);
            } catch (_) {
              return origReplace(state, unused, "/");
            }
          }
          return origReplace(state, unused, url);
        };
      })();
      // Telemetry & external Google Fonts fast-stub (blocks runtime-inserted Google Fonts <link> + network calls so zero .woff2 requests leave the browser)
      (() => {
        const blocked = ['play.google.com', 'fonts.googleapis.com', 'fonts.gstatic.com'];
        const origFetch = window.fetch;
        window.fetch = function(input, init) {
          const url = typeof input === 'string' ? input : (input && input.url ? input.url : '');
          if (blocked.some(b => url.includes(b))) {
            return Promise.resolve(new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }));
          }
          return origFetch.apply(this, arguments);
        };
        if (navigator.sendBeacon) {
          const origBeacon = navigator.sendBeacon.bind(navigator);
          navigator.sendBeacon = function(url, data) {
            if (typeof url === 'string' && blocked.some(b => url.includes(b))) return true;
            return origBeacon(url, data);
          };
        }
        function isBlockedFontLink(node) {
          if (!node || node.nodeType !== 1 || node.tagName !== 'LINK') return false;
          const href = String((typeof node.getAttribute === 'function' ? node.getAttribute('href') : '') || node.href || '');
          return node.id === 'agy-new-themes-fonts' || href.includes('fonts.googleapis.com') || href.includes('fonts.gstatic.com');
        }
        function stubFontLinkLoad(node) {
          const fire = () => {
            try { node.dispatchEvent(new Event('load')); } catch (_) {}
            try { if (typeof node.onload === 'function') node.onload(new Event('load')); } catch (_) {}
          };
          if (typeof queueMicrotask === 'function') queueMicrotask(fire);
          else setTimeout(fire, 0);
        }
        const origAppendChild = Node.prototype.appendChild;
        Node.prototype.appendChild = function(child) {
          if (isBlockedFontLink(child)) {
            stubFontLinkLoad(child);
            return child;
          }
          return origAppendChild.call(this, child);
        };
        const origInsertBefore = Node.prototype.insertBefore;
        Node.prototype.insertBefore = function(child, refNode) {
          if (isBlockedFontLink(child)) {
            stubFontLinkLoad(child);
            return child;
          }
          return origInsertBefore.call(this, child, refNode);
        };
        if (Element.prototype && typeof Element.prototype.append === 'function') {
          const origAppend = Element.prototype.append;
          Element.prototype.append = function() {
            const kept = [];
            for (let i = 0; i < arguments.length; i++) {
              const arg = arguments[i];
              if (isBlockedFontLink(arg)) {
                stubFontLinkLoad(arg);
              } else {
                kept.push(arg);
              }
            }
            if (kept.length === 0) return;
            return origAppend.apply(this, kept);
          };
        }
      })();
` + desktopTextInterceptorJS(lang) + "\n" + desktopHostI18nSyncJS(lang) + "\n" + desktopLangSwitcherJS(lang, pref) + "\n" + desktopTasksTabJS(lang) + `
    </script>
    <script>` + themePresetFix + desktopSidecarIframeFixJS + desktopRPCMuxJS + `</script>` + powertoolsNativeI18nScriptTag(lang) + `
    <script defer src="/js/custom-select.js?v=10"></script>
    <script defer src="/js/next-prompt-bar.js?v=1"></script>
    <script defer src="/gateway/desktop-bundle.js?v=` + bundleVer + `"></script>`
	if reDesktopFavicon.MatchString(htmlStr) {
		htmlStr = reDesktopFavicon.ReplaceAllLiteralString(htmlStr, multigravityIconsMeta)
	} else {
		htmlStr = strings.Replace(htmlStr, "<head>", "<head>\n"+multigravityIconsMeta, 1)
	}
	if strings.Contains(htmlStr, "</head>") {
		htmlStr = strings.Replace(htmlStr, "</head>", desktopUnifiedThemeCSS+"\n</head>", 1)
	} else {
		htmlStr += desktopUnifiedThemeCSS
	}

	htmlBytes := []byte(htmlStr)
	desktopIndexCacheMu.Lock()
	if desktopIndexCachePort != port || desktopIndexCacheToken != token {
		desktopIndexCacheHTML = make(map[string][]byte)
		desktopIndexCachePort = port
		desktopIndexCacheToken = token
	}
	desktopIndexCacheHTML[cacheKey] = htmlBytes
	desktopIndexCacheMu.Unlock()

	outBytes := bytes.Replace(htmlBytes, []byte("__MGY_SRV_MS__"), []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)), 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Vary", "Cookie, Accept-Language")
	w.Header().Set("Content-Length", strconv.Itoa(len(outBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(outBytes)
}

const desktopUnifiedThemeCSS = `<style id="mgy-desktop-unified-theme-css">
/* AnGe-Gravity PC Workbench — Unified Swiss Editorial Theme (Aligned with .stitch/DESIGN.md, Global Corner Radius & Unified Font Stack) */
:root,
html,
body {
  --agy-font-sans: "Google Sans Flex", "Google Sans", -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Noto Sans SC", "Hiragino Sans GB", "Helvetica Neue", Arial, sans-serif;
  --agy-font-mono: "Google Sans Code", "SF Mono", "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  --font-sans: var(--agy-font-sans);
  --font-mono: var(--agy-font-mono);
  --font-family: var(--agy-font-sans);

  /* Align root & UI typography 1:1 with native Antigravity Web (16px root, 14px default --text-base,
     preserving --app-font-scale and narrow coarse-pointer --app-mobile-font-offset). */
}
/* Step down rendered Markdown headings (h3/h2/h1) by 1 notch without shrinking global UI chrome */
[data-markdown-root],
[data-markdown-scope] {
  --text-lg: calc(0.9375rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));
  --text-xl: calc(1rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));
  --text-2xl: calc(1.125rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));
}
/* Light Theme — strictly scoped so dark mode <html> never inherits light --foreground into Tailwind v4 --color-foreground */
html:has(> body.theme-light),
html[style*="color-scheme: light"],
html:not(.dark):not(.theme-dark):not([style*="color-scheme: dark"]):not(:has(> body.dark)):not(:has(> body.theme-dark)):not(:has(> body.dark-theme)),
body.theme-light {
  --background: #ffffff !important;
  --content: #ffffff !important;
  --card: #ffffff !important;
  --popover: #ffffff !important;
  --sidebar: #fafafa !important;
  --shell: #fafafa !important;
  --shell-canvas: #fafafa !important;
  --onyx-frame: #f4f4f5 !important;
  --onyx-raised: #ffffff !important;
  --onyx-well: #f4f4f5 !important;
  --onyx-selected: rgba(24, 24, 27, 0.068) !important;
  --foreground: #18181b !important;
  --card-foreground: #18181b !important;
  --popover-foreground: #18181b !important;
  --secondary-foreground: #3f3f46 !important;
  --muted-foreground: #5c5c66 !important;
  --placeholder: #71717a !important;
  --color-foreground: #18181b !important;
  --color-card-foreground: #18181b !important;
  --color-popover-foreground: #18181b !important;
  --color-secondary-foreground: #3f3f46 !important;
  --color-muted-foreground: #5c5c66 !important;
  --border: #e4e4e7 !important;
  --card-border: #d4d4d8 !important;
  --input: #d4d4d8 !important;
  --muted: rgba(24, 24, 27, 0.045) !important;
  --secondary: rgba(24, 24, 27, 0.068) !important;
  --sidebar-muted: rgba(24, 24, 27, 0.045) !important;
  --sidebar-secondary: rgba(24, 24, 27, 0.07) !important;
  --primary: #0f766e !important;
  --primary-foreground: #ffffff !important;
  --color-primary: #0f766e !important;
  --color-primary-foreground: #ffffff !important;
  --link: #0f766e !important;
  --accent: rgba(15, 118, 110, 0.09) !important;
  --accent-foreground: #0f766e !important;
  --ring: rgba(15, 118, 110, 0.28) !important;
  --editor-selection-background: rgba(15, 118, 110, 0.22) !important;
  --editor-comment-selection-background: rgba(15, 118, 110, 0.14) !important;
}
/* Dark Theme — Open-Box Deep Slate-Blue 4-tier hierarchy (#131c2e shell -> #1e293b canvas -> #263449 card -> #2b3b52 popover/modal) */
html:has(> body.theme-dark),
html:has(> body.dark),
html:has(> body.dark-theme),
html[style*="color-scheme: dark"],
html.dark,
html.theme-dark,
body.dark,
body.theme-dark,
body.dark-theme,
[data-theme="dark"] {
  --background: #1e293b !important;
  --color-background: #1e293b !important;
  --content: #1e293b !important;
  --card: #263449 !important;
  --color-card: #263449 !important;
  --popover: #2b3b52 !important;
  --color-popover: #2b3b52 !important;
  --sidebar: #131c2e !important;
  --color-sidebar: #131c2e !important;
  --shell: #131c2e !important;
  --shell-canvas: #131c2e !important;
  --onyx-frame: #1b2638 !important;
  --onyx-raised: #243349 !important;
  --onyx-well: #131c2e !important;
  --onyx-selected: rgba(74, 93, 128, 0.38) !important;
  --foreground: #edf2f7 !important;
  --card-foreground: #edf2f7 !important;
  --popover-foreground: #edf2f7 !important;
  --secondary-foreground: #cbd5e1 !important;
  --muted-foreground: #a8b8cc !important;
  --placeholder: #94a3b8 !important;
  --color-foreground: #edf2f7 !important;
  --color-card-foreground: #edf2f7 !important;
  --color-popover-foreground: #edf2f7 !important;
  --color-secondary-foreground: #cbd5e1 !important;
  --color-muted-foreground: #a8b8cc !important;
  --border: rgba(148, 179, 218, 0.22) !important;
  --color-border: rgba(148, 179, 218, 0.22) !important;
  --card-border: rgba(148, 179, 218, 0.32) !important;
  --color-card-border: rgba(148, 179, 218, 0.32) !important;
  --input: rgba(148, 179, 218, 0.34) !important;
  --muted: rgba(148, 179, 218, 0.11) !important;
  --color-muted: rgba(148, 179, 218, 0.11) !important;
  --secondary: rgba(74, 93, 128, 0.34) !important;
  --color-secondary: rgba(74, 93, 128, 0.34) !important;
  --sidebar-muted: rgba(148, 179, 218, 0.10) !important;
  --sidebar-secondary: rgba(74, 93, 128, 0.36) !important;
  --primary: #2dd4bf !important;
  --primary-foreground: #0f172a !important;
  --color-primary: #2dd4bf !important;
  --color-primary-foreground: #0f172a !important;
  --link: #2dd4bf !important;
  --accent: rgba(45, 212, 191, 0.16) !important;
  --color-accent: rgba(45, 212, 191, 0.16) !important;
  --accent-foreground: #2dd4bf !important;
  --ring: rgba(45, 212, 191, 0.34) !important;
  --editor-selection-background: rgba(45, 212, 191, 0.28) !important;
  --editor-comment-selection-background: rgba(45, 212, 191, 0.18) !important;
}
body, button, input, textarea, select {
  font-family: var(--agy-font-sans);
}
code, pre, kbd, samp {
  font-family: var(--agy-font-mono);
}

/* Global desktop button & fastpick safe-padding / nowrap guards (supports 0~32px global corner radius) */
.agy-fastpick {
  overflow: hidden !important;
  border-radius: var(--agy-radius-panel, 21px) !important;
}
.agy-fastpick > .box-border > div.flex,
.agy-fastpick > div:first-child > div.flex.items-center.w-full {
  height: auto !important;
  min-height: 44px !important;
  padding: 8px !important;
  gap: 8px !important;
  box-sizing: border-box !important;
}
.agy-fastpick > .box-border > div.flex input,
.agy-fastpick > div:first-child > div.flex.items-center.w-full input {
  padding-left: 4px !important;
  padding-right: 6px !important;
}
.agy-fastpick > .box-border > div.flex button.bg-primary,
.agy-fastpick > div:first-child > div.flex.items-center.w-full button.bg-primary {
  min-height: 32px !important;
  padding-left: 14px !important;
  padding-right: 14px !important;
  border-radius: var(--agy-radius-field, 18px) !important;
}
.agy-fastpick > .border-t {
  padding: 8px !important;
  box-sizing: border-box !important;
}
.agy-fastpick .agy-button,
.agy-fastpick button {
  white-space: nowrap !important;
  flex-shrink: 0 !important;
}
.agy-button {
  white-space: nowrap;
}

/* Primary New Conversation CTA in PC Sidebar — matches unified Swiss Editorial Charcoal Ink primary CTA and Automations button sizing */
.bg-sidebar [data-testid="new-conversation-button"] {
  background-color: #18181b !important;
  color: #ffffff !important;
  border: none !important;
  box-shadow: 0 1px 2px rgba(24, 24, 27, 0.08) !important;
  min-height: 0 !important;
  font-weight: 500 !important;
  transition: opacity 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 120ms cubic-bezier(0.16, 1, 0.3, 1);
}
.bg-sidebar [data-testid="new-conversation-button"]:hover {
  background-color: #18181b !important;
  opacity: 0.9;
}
.bg-sidebar [data-testid="new-conversation-button"]:active {
  transform: scale(0.985);
}
.bg-sidebar [data-testid="new-conversation-button"] svg,
.bg-sidebar [data-testid="new-conversation-button"] span {
  color: inherit !important;
}
html.dark .bg-sidebar [data-testid="new-conversation-button"],
body.dark .bg-sidebar [data-testid="new-conversation-button"],
body.theme-dark .bg-sidebar [data-testid="new-conversation-button"],
[data-theme="dark"] .bg-sidebar [data-testid="new-conversation-button"] {
  background-color: #edf2f7 !important;
  color: #0f172a !important;
  box-shadow: 0 2px 6px rgba(4, 10, 22, 0.34) !important;
}
html.dark .bg-sidebar [data-testid="new-conversation-button"]:hover,
body.dark .bg-sidebar [data-testid="new-conversation-button"]:hover,
body.theme-dark .bg-sidebar [data-testid="new-conversation-button"]:hover,
[data-theme="dark"] .bg-sidebar [data-testid="new-conversation-button"]:hover {
  background-color: #edf2f7 !important;
  opacity: 0.92;
}

/* Unify sidebar running dots & quota progress bars to single calibrated Deep Teal accent */
[data-mgy-mobile-home-sidebar="1"] .bg-blue-500,
[data-mgy-mobile-home-sidebar="1"] .bg-blue-600,
[data-mgy-mobile-home-sidebar="1"] .bg-sky-500,
[data-mgy-mobile-home-sidebar="1"] [class*="bg-blue-"],
[data-mgy-mobile-home-sidebar="1"] [class*="bg-sky-"],
.bg-sidebar .bg-blue-500,
.bg-sidebar .bg-blue-600,
.bg-sidebar .bg-sky-500,
.bg-sidebar [class*="bg-blue-"],
.bg-sidebar [class*="bg-sky-"] {
  background-color: var(--primary) !important;
}
#mgy-desktop-quota-card .mgy-dock-qfill {
  background-color: var(--primary) !important;
}
#mgy-desktop-quota-card .mgy-dock-qval.is-low ~ .mgy-dock-qtrack .mgy-dock-qfill,
#mgy-desktop-quota-card .mgy-dock-qfill[style*="dc2626"],
#mgy-desktop-quota-card .mgy-dock-qfill[style*="b91c1c"],
#mgy-desktop-quota-card .mgy-dock-qfill[style*="f87171"] {
  background-color: var(--mgy-dock-red, #b91c1c) !important;
}
#mgy-desktop-quota-card .mgy-dock-qfill[style*="b45309"],
#mgy-desktop-quota-card .mgy-dock-qfill[style*="fbbf24"],
#mgy-desktop-quota-card .mgy-dock-qfill[style*="d97706"] {
  background-color: var(--mgy-dock-orange, #b45309) !important;
}

/* Unified Single-Layer Crisp Composer Dock (keeps overflow:visible so @ / slash listbox popups never clip) */
.surface-composer,
.surface-composer:not(.agy-floating-composer-pill) {
  background-color: var(--card) !important;
  border: 1px solid var(--card-border) !important;
  border-radius: var(--agy-radius-panel, 21px) !important;
  box-shadow: 0 2px 10px -2px rgba(24, 24, 27, 0.06), 0 1px 2px rgba(24, 24, 27, 0.04) !important;
  padding: 0 !important;
  overflow: visible !important;
  transition: border-color 150ms cubic-bezier(0.16, 1, 0.3, 1), box-shadow 150ms cubic-bezier(0.16, 1, 0.3, 1);
}
.surface-composer:focus-within {
  border-color: var(--primary) !important;
  box-shadow: 0 0 0 3px var(--accent), 0 2px 10px -2px rgba(24, 24, 27, 0.06) !important;
}
.surface-composer > .surface-composer-card {
  background: transparent !important;
  border: none !important;
  box-shadow: none !important;
  border-radius: 0 0 max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) !important;
  padding: 0 8px 8px !important;
}
.surface-composer > .surface-composer-card:first-child {
  border-radius: max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) !important;
}
.surface-composer.agy-floating-composer-pill > .surface-composer-card {
  padding: 8px !important;
}
/* Strip outer 4px/5px double-bezel ring on native & custom floating composers (keep crisp single border + soft shadow) */
body[data-agy-theme] .agy-floating-composer-pill.surface-composer,
body[data-agy-theme] .agy-floating-composer-expanded .surface-composer {
  box-shadow: 0 12px 32px -10px rgb(10 10 12 / 0.16), 0 4px 12px -2px rgb(10 10 12 / 0.08) !important;
}
body[data-agy-theme].dark .agy-floating-composer-pill.surface-composer,
body[data-agy-theme].dark .agy-floating-composer-expanded .surface-composer,
html.dark body[data-agy-theme] .agy-floating-composer-pill.surface-composer,
html.dark body[data-agy-theme] .agy-floating-composer-expanded .surface-composer {
  box-shadow: 0 18px 44px -10px rgb(0 0 0 / 0.56), 0 4px 12px -2px rgb(0 0 0 / 0.34) !important;
}
/* Hide native aux-pane floating composer when a file / artifact side-panel tab is maximized (keeps code & docs unobstructed on PC & mobile) */
[data-testid="aux-pane-floating-composer-host"],
[data-testid="aux-pane-floating-composer"],
.agy-floating-composer-host {
  display: none !important;
  pointer-events: none !important;
}
/* Uniform 8px inset rhythm across top bar, attachment bar, editor, and footer controls */
.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card [data-lexical-editor="true"] {
  padding: 8px 0 !important;
}
.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card [data-lexical-placeholder="true"] {
  top: 8px !important;
  left: 0 !important;
  right: 0 !important;
}
.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card > .agy-composer-footer {
  padding: 0 !important;
}
/* Composer attachment preview bar: full-bleed divider with uniform 8px top/right/bottom/left inset */
.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card > .relative.w-full > .border-b.border-border:has(~ .w-full [data-lexical-editor="true"]),
.surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card > .relative.w-full > .border-b.border-border:has([data-testid="input-attachment"]) {
  width: auto !important;
  box-sizing: border-box !important;
  margin: 0 -8px 0 -8px !important;
  padding: 8px !important;
  gap: 8px !important;
}
.surface-composer #mgy-convo-context-bar,
.surface-composer [data-mgy-context-bar="1"],
.surface-composer > [data-testid="input-box-bottom-toolbar"]:has(~ .surface-composer-card),
.surface-composer > :has(~ .surface-composer-card) [data-testid="input-box-bottom-toolbar"] {
  background-color: var(--onyx-frame) !important;
  border-bottom: 1px solid var(--border) !important;
  padding: 8px !important;
  margin: 0 !important;
  border-radius: max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) 0 0 !important;
}
/* Align AntiGravity Slash (/) & Mention (@) Palette 1:1 with ChatGPT .cx-composer-palette
   (height, typography, row spacing, rounded pills, solid opaque elevation & anti-overlap z-index) */
div.relative:has([role="listbox"][data-mention-menu]),
.surface-composer:has([role="listbox"][data-mention-menu]) {
  z-index: 65 !important;
}
.surface-composer [role="listbox"] {
  padding: 8px !important;
  box-sizing: border-box !important;
}
.surface-composer [role="listbox"][data-mention-menu] {
  bottom: calc(100% + 8px) !important;
  margin-bottom: 0 !important;
  padding: 0 !important;
  z-index: 65 !important;
  background-color: var(--popover, var(--card, #ffffff)) !important;
  color: var(--popover-foreground, var(--foreground, #18181b)) !important;
  border: 1px solid var(--popover-border, var(--border, #e4e4e7)) !important;
  border-radius: var(--agy-radius-card, 19px) !important;
  box-shadow: 0 14px 34px -6px rgba(24, 24, 27, 0.14), 0 4px 10px -3px rgba(24, 24, 27, 0.06) !important;
  box-sizing: border-box !important;
}
.surface-composer [role="listbox"][data-mention-menu] > div.overflow-y-auto,
.surface-composer [role="listbox"][data-mention-menu] > div:first-child {
  max-height: min(360px, 48vh) !important;
  padding: 6px !important;
  display: flex !important;
  flex-direction: column !important;
  gap: 2px !important;
  overscroll-behavior: contain;
  mask-image: none !important;
  -webkit-mask-image: none !important;
  border-radius: 0 !important;
  box-sizing: border-box !important;
}
.surface-composer [role="listbox"][data-mention-menu] [role="option"] {
  border-radius: var(--agy-radius-field, 14px) !important;
  flex-shrink: 0 !important;
}
.surface-composer [role="listbox"][data-mention-menu] [role="option"] > div {
  min-height: 36px !important;
  padding: 7px 10px !important;
  gap: 9px !important;
  border-radius: var(--agy-radius-field, 14px) !important;
  align-items: center !important;
  transition: background-color 120ms cubic-bezier(0.16, 1, 0.3, 1) !important;
  box-sizing: border-box !important;
}
.surface-composer [role="listbox"][data-mention-menu] [role="option"][aria-selected="true"] > div,
.surface-composer [role="listbox"][data-mention-menu] [role="option"] > div:hover {
  background-color: var(--sidebar-muted, rgba(24, 24, 27, 0.045)) !important;
}
.surface-composer [role="listbox"][data-mention-menu] [role="option"] > div > span:first-child {
  width: 16px !important;
  height: 16px !important;
  justify-content: center !important;
  color: var(--muted-foreground) !important;
  flex-shrink: 0 !important;
}
.surface-composer [role="listbox"][data-mention-menu] [role="option"][aria-selected="true"] > div > span:first-child,
.surface-composer [role="listbox"][data-mention-menu] [role="option"] > div:hover > span:first-child {
  color: var(--foreground) !important;
}
.surface-composer [role="listbox"][data-mention-menu] [role="option"] svg {
  width: 16px !important;
  height: 16px !important;
  flex-shrink: 0 !important;
}
.surface-composer [role="listbox"][data-mention-menu] [data-testid="menu-option-label"] {
  font-size: 13.5px !important;
  font-weight: 500 !important;
  line-height: 1.4 !important;
  color: var(--foreground) !important;
}
.surface-composer [role="listbox"][data-mention-menu] [data-testid="menu-option-description"] {
  font-size: 12.5px !important;
  font-weight: 400 !important;
  line-height: 1.4 !important;
  color: var(--muted-foreground) !important;
  opacity: 1 !important;
}
@media (max-width: 839px) {
  .surface-composer [role="listbox"][data-mention-menu] > div.overflow-y-auto,
  .surface-composer [role="listbox"][data-mention-menu] > div:first-child {
    max-height: min(260px, 38dvh) !important;
    -webkit-overflow-scrolling: touch;
  }
  .surface-composer [role="listbox"][data-mention-menu] [role="option"] > div {
    min-height: 40px !important;
    padding: 8px 10px !important;
  }
}
/* Align New & Existing Conversation composer bottom & horizontal min-margins (narrow/split) to uniform 8px,
   while preserving upstream --conversation-nav-reserve (Full Width dot rail) and --overview-panel-reserve (sibling Overview panel) */
.agy-home .pb-6:has(.surface-composer:not(.agy-floating-composer-pill)),
[data-chat-drop-id] > .pb-6:has(.surface-composer:not(.agy-floating-composer-pill)),
.pb-4:has(.surface-composer:not(.agy-floating-composer-pill)) {
  padding-left: calc(var(--conversation-nav-reserve, 0px) + 8px) !important;
  padding-right: 8px !important;
  padding-bottom: 8px !important;
}
[data-testid="conversation-view"] > .pb-1:has(.surface-composer:not(.agy-floating-composer-pill)) {
  padding-left: calc(var(--conversation-nav-reserve, 0px) + 8px) !important;
  padding-right: 8px !important;
}
/* Fail-safe CSS fallback when Overview sibling panel is open (inline --overview-panel-reserve from main.js patch takes precedence) */
[data-testid="overview-panel-host"]:has(> [data-testid="overview-panel-host-sibling"]:not([data-ending-style])) [data-testid="conversation-view"] {
  --overview-panel-reserve: 336px;
}
[data-testid="conversation-view"] [data-testid="autoscroll-viewport"] {
  padding-top: 8px !important;
  padding-left: calc(var(--conversation-nav-reserve, 0px) + 8px) !important;
  padding-right: calc(var(--overview-panel-reserve, 0px) + 8px) !important;
}
[data-testid="bottom-sheet-backdrop"],
[data-testid="modal-backdrop"] {
  touch-action: none;
  overscroll-behavior: contain;
}
/* Align plain text, tables & icon toolbars flush to conversation column edges, while keeping safe horizontal padding inside rounded pills & hover bars */
[data-testid="planner-response-text"],
[data-testid="planner-response-debug-error"],
[data-testid="agent-response"] .px-2:has(> [data-markdown-root]),
[data-testid="agent-message-bubble"]:not(.bg-muted) {
  padding: 8px 0 !important;
}
[data-testid="cascade-system-message-toolbar"] {
  padding-left: 0 !important;
  padding-right: 0 !important;
}
[data-testid="cascade-system-message-toolbar"] > div {
  margin-left: 0 !important;
  margin-right: 0 !important;
}
/* Flush-left alignment with .surface-composer for borderless collapsible/status/loading/step rows in conversation stream;
   use crisp text highlight on hover instead of a flush grey pill so text aligns cleanly to the composer left edge */
[data-testid="worked-for-collapsible"],
[data-testid="tool-group-collapsible"],
[data-testid="progress-updates-collapsible"],
[data-testid="subagent-group-collapsible"],
[data-testid="thinking-collapsible-trigger"],
[data-testid="agent-loading"],
[data-testid="system-message-row"] button.w-full,
[data-testid="browser-subagent-incoming-message-row"] button.w-full,
[data-testid="autoscroll-viewport"] [data-testid="agent-response"] :is(button, div).group.flex.w-full.min-w-0.items-center.min-h-8.px-2:not(.border):not(.bg-card):not(.bg-muted):not(.bg-secondary),
[data-testid="autoscroll-viewport"] [data-testid="agent-response"] :is(button, div).w-full.rounded-lg[class*="hover:bg-"]:not(.border):not(.bg-card):not(.bg-muted):not(.bg-secondary) {
  padding-left: 0 !important;
  padding-right: 0 !important;
}
[data-testid="worked-for-collapsible"]:hover,
[data-testid="tool-group-collapsible"]:hover,
[data-testid="progress-updates-collapsible"]:hover,
[data-testid="subagent-group-collapsible"]:hover,
[data-testid="thinking-collapsible-trigger"]:hover,
[data-testid="system-message-row"] button.w-full:hover,
[data-testid="browser-subagent-incoming-message-row"] button.w-full:hover,
[data-testid="autoscroll-viewport"] [data-testid="agent-response"] :is(button, div).group.flex.w-full.min-w-0.items-center.min-h-8.px-2:not(.border):not(.bg-card):not(.bg-muted):not(.bg-secondary):hover,
[data-testid="autoscroll-viewport"] [data-testid="agent-response"] :is(button, div).w-full.rounded-lg[class*="hover:bg-"]:not(.border):not(.bg-card):not(.bg-muted):not(.bg-secondary):hover {
  background-color: transparent !important;
  color: var(--foreground) !important;
}
[data-testid="worked-for-collapsible"]:hover :is(span, svg),
[data-testid="tool-group-collapsible"]:hover :is(span, svg),
[data-testid="progress-updates-collapsible"]:hover :is(span, svg),
[data-testid="subagent-group-collapsible"]:hover :is(span, svg),
[data-testid="thinking-collapsible-trigger"]:hover :is(span, svg),
[data-testid="system-message-row"] button.w-full:hover :is(span, svg),
[data-testid="browser-subagent-incoming-message-row"] button.w-full:hover :is(span, svg),
[data-testid="autoscroll-viewport"] [data-testid="agent-response"] :is(button, div).group.flex.w-full.min-w-0.items-center.min-h-8.px-2:not(.border):not(.bg-card):not(.bg-muted):not(.bg-secondary):hover :is(span, svg) {
  color: var(--foreground) !important;
}
[data-testid="media-modal-stage"],
[data-testid="media-modal-image"] {
  touch-action: none !important;
  -webkit-touch-callout: none !important;
  -webkit-user-select: none !important;
  user-select: none !important;
}
[data-testid="breadcrumb-segment"],
[data-testid="mgy-convo-location-trigger"],
[data-testid="mgy-convo-project-trigger"],
[data-testid="mgy-convo-branch-trigger"],
[data-testid="model-selector-trigger"],
[data-testid="permissions-selector-trigger"],
[data-testid="conversation-list-sidebar"] button.w-full {
  padding-left: 8px !important;
  padding-right: 8px !important;
}
[data-testid="conversation-row-sidebar"] {
  padding-right: 8px !important;
}
.inline-pill {
  padding: 4px 8px 4px 4px !important;
  gap: 4px !important;
}
body [data-markdown-root] :not(pre) > code {
  padding-left: 6px !important;
  padding-right: 6px !important;
}
/* Global 8px card/popover/menu inset rhythm inside conversation & overlays */
[data-testid="step-plan"] {
  padding: 8px !important;
  margin-top: 16px !important;
  margin-bottom: 16px !important;
}
[data-testid="changed-files-card-header"] {
  padding: 8px !important;
  gap: 8px !important;
}
[data-testid="changed-files-card-review"] {
  min-height: 28px !important;
  padding: 4px 8px !important;
  gap: 6px !important;
  box-sizing: border-box !important;
}
[data-testid="changed-files-card"] > div:not([data-testid="changed-files-card-header"]) > div {
  padding: 8px !important;
  gap: 8px !important;
}
[data-testid="user-message-bubble"] {
  padding: 8px !important;
  gap: 8px !important;
}
[data-testid="user-message-media-scroll"] > div,
[data-testid="user-input-step"] div:has(> [data-testid="user-message-media-scroll"]),
[data-testid="user-input-step"] div:has(> [data-testid="user-message-media-scroll"]) > div:has(> .agy-user-bubble-frame) {
  gap: 8px !important;
}
[data-testid="turn-cards-container"]:not(:empty) {
  padding: 8px 0 !important;
  gap: 8px !important;
}
/* Global 16px rhythm between paragraphs/headings/blocks and 8px nested list spacing.
   Declared in @layer components (earlier than Tailwind @layer utilities in compiled_tailwind.css)
   so !important beats Tailwind utilities ([&_h3]:!mt-3 / [&_h3]:!mb-1 / gap-2 / mt-2) per CSS Cascade L5. */
@layer components {
  body [data-markdown-root] {
    row-gap: 0 !important;
    gap: 0 !important;
  }
  body [data-markdown-root] > :not(style),
  body [data-markdown-root] > :is(h1, h2, h3, h4, h5, h6, p, ul, ol, pre, blockquote, table, hr, div) {
    margin-top: 0 !important;
    margin-bottom: 0 !important;
  }
  body [data-markdown-root] > :not(style) + :not(style),
  body [data-markdown-root] > :not(style) + :is(h1, h2, h3, h4, h5, h6, p, ul, ol, pre, blockquote, table, hr, div) {
    margin-top: 16px !important;
  }
  body [data-markdown-root] li > :is(ul, ol, pre, blockquote, table),
  body [data-markdown-root] li > :is(pre, blockquote, table) + :not(style),
  body [data-markdown-root] blockquote > :not(style) + :is(pre, table) {
    margin-top: 8px !important;
    margin-bottom: 0 !important;
  }
  body [data-markdown-root] :is(li, blockquote) > :is(ul, ol):not(.contains-task-list):not(:has(> li.task-list-item)) {
    padding-inline-start: calc(var(--spacing, 0.25rem) * 4) !important;
  }
  body [data-markdown-root] li:not(.task-list-item) > :is(ul, ol).contains-task-list {
    padding-inline-start: 0 !important;
  }
  body [data-markdown-root] li.task-list-item > :is(ul, ol).contains-task-list {
    padding-inline-start: calc(var(--spacing, 0.25rem) * 6) !important;
  }
  body [data-markdown-root] :is(ul, ol) > li + li {
    margin-top: 8px !important;
  }
  body [data-markdown-root] :is(ul, ol) > li:has(> :is(ul, ol, pre, blockquote, table)) + li,
  body [data-markdown-root] :is(ul, ol) > li + li:has(> :is(ul, ol, pre, blockquote, table)),
  body [data-markdown-root] :is(ul, ol) > li:not(.task-list-item):has(> p) + li,
  body [data-markdown-root] :is(ul, ol) > li + li:not(.task-list-item):has(> p) {
    margin-top: 16px !important;
  }
  body [data-markdown-root] li.task-checked > .task-checked-content {
    opacity: 0.85 !important;
  }
  [data-testid="artifact-view"] [data-print-root],
  [data-side-panel-body] [data-print-root] {
    padding-top: 8px !important;
  }
  body [data-testid="step-plan-chip"] {
    padding-left: 8px !important;
    padding-right: 8px !important;
  }
  /* Edge-to-edge alignment for expanded system-message / terminal output cards,
     and remove outer M2 200px double-scroll + faded mask clipping when card renders its own scrollable <pre> */
  [data-testid="system-message-row"] > .relative > .bleed-contain,
  [data-testid="browser-subagent-incoming-message-row"] > .relative > .bleed-contain,
  [data-testid="agent-response"] .bleed-contain:has(> div > .group\/terminal-card),
  [data-testid="agent-response"] .bleed-contain:has(> div > .pl-2 > .group\/terminal-card) {
    padding-left: 0 !important;
    padding-right: 0 !important;
  }
  [data-testid="system-message-row"] > .relative > .bleed-contain > div > .pl-2,
  [data-testid="browser-subagent-incoming-message-row"] > .relative > .bleed-contain > div > .pl-2,
  [data-testid="agent-response"] .bleed-contain > div > .pl-2:has(> .group\/terminal-card) {
    padding-left: 0 !important;
    padding-right: 0 !important;
  }
  [data-testid="agent-response"] .bleed-contain:has(> div > .group\/terminal-card),
  [data-testid="agent-response"] .bleed-contain:has(> div > .pl-2 > .group\/terminal-card) {
    padding-top: 4px !important;
    max-height: none !important;
    overflow: visible !important;
    mask-image: none !important;
    -webkit-mask-image: none !important;
  }
  [data-testid="turn-cards-container"]:empty {
    display: none !important;
  }
  body [data-testid="cascade-system-message-toolbar"] [data-testid="idle-status-text"] {
    margin-top: calc(8px - var(--spacing, 0.25rem) * 0.5) !important;
    margin-bottom: 0 !important;
  }
  body [data-testid="cascade-system-message-toolbar"]:has(> [data-testid="idle-status-text"]) > :not([data-testid="idle-status-text"]) {
    padding-top: 8px !important;
  }
  body [data-testid="cascade-system-message-toolbar"]:not(:has(> [data-testid="idle-status-text"])) > div {
    padding-top: calc(8px - var(--spacing, 0.25rem) * 0.5) !important;
  }
  /* Automations page (/sidecars): align OAuth banner left/right with container px-3,
     enforce 16px section rhythm and 8px compact item spacing */
  div.flex.flex-col:has(> [data-testid="remote-automation-oauth-consent-callout"]),
  div.flex.flex-col:has(> div > [data-testid="sidecar-list"]),
  div.flex.flex-col:has(> div > div > [data-testid="sidecar-new-button"]) {
    row-gap: 16px !important;
  }
  div:has(> [data-testid="sidecar-new-button"]) {
    gap: 8px !important;
  }
  [data-testid="remote-automation-oauth-consent-callout"] {
    margin-left: calc(var(--spacing, 0.25rem) * 3) !important;
    margin-right: calc(var(--spacing, 0.25rem) * 3) !important;
    padding: 8px 12px !important;
    gap: 8px !important;
  }
  [data-testid="sidecar-list"] {
    row-gap: 8px !important;
  }
  [data-testid="sidecar-list"] > [data-testid="automation-group"]:first-child {
    padding-top: 0 !important;
    padding-bottom: 0 !important;
  }
  [data-testid="sidecar-list"] > [data-testid="automation-group"]:not(:first-child) {
    padding-top: 8px !important;
    padding-bottom: 0 !important;
  }
  [data-testid="sidecar-row"] {
    padding-top: 8px !important;
    padding-bottom: 8px !important;
  }
  /* Plugins / Customizations page (/customizations): 16px between sections, 8px within sections/grids */
  .sticky:has([data-testid="plugins-tabs"]) > div {
    row-gap: 16px !important;
    padding-bottom: 16px !important;
  }
  .sticky:has([data-testid="plugins-tabs"]) + div {
    padding-top: 0 !important;
  }
  [data-testid="customizations-marketplace"],
  [data-testid="customizations-marketplace"] > div,
  [data-testid="customizations-marketplace"] > div > div.flex.flex-col {
    row-gap: 16px !important;
  }
  [data-testid="customizations-marketplace"] section:not([data-testid="featured-carousel"]) {
    row-gap: 8px !important;
  }
  [data-testid="customizations-marketplace"] section:not([data-testid="featured-carousel"]) .grid {
    gap: 8px !important;
  }
  footer[data-testid="marketplace-footer"] {
    margin-top: 0 !important;
    padding-top: 16px !important;
  }
  div:has(> [data-testid="customizations-installed-plugins"]),
  div:has(> [data-testid="customizations-installed-plugins"]) > div.flex.flex-col {
    row-gap: 16px !important;
  }
  div:has(> [data-testid="customizations-installed-plugins"]) section {
    row-gap: 8px !important;
  }
  div:has(> [data-testid="customizations-installed-plugins"]) section > div.flex.flex-col,
  div:has(> [data-testid="customizations-installed-plugins"]) section .grid {
    gap: 8px !important;
  }
  [data-testid="customization-card"] {
    padding-top: 8px !important;
    padding-bottom: 8px !important;
  }
  [role="tooltip"] {
    border-radius: var(--agy-radius-field, 18px) !important;
    font-size: var(--text-sm, calc(0.8125rem * var(--app-font-scale, 1))) !important;
  }
  select:not(.mgy-sc-select-native-hidden) {
    border-radius: var(--agy-radius-field, 18px) !important;
    font-size: var(--text-compact, calc(0.875rem * var(--app-font-scale, 1))) !important;
  }
}
body [data-markdown-root] pre:not(:has(> div)) {
  padding: 8px !important;
}
body [data-markdown-root] pre:has(> div) {
  padding: 0 !important;
}
body [data-markdown-root] pre > .md-code-surface {
  margin-top: 0 !important;
  margin-bottom: 0 !important;
}
.agy-overlay[role="menu"],
.agy-overlay[role="listbox"],
[data-radix-popper-content-wrapper] > [role="menu"],
[data-radix-popper-content-wrapper] > [role="listbox"] {
  padding: 8px !important;
}
/* Unified inset/item spacing & 16px top safe-area / section rhythm across Native System Settings modal */
.settings-modal-container .bg-sidebar > .overflow-y-auto,
[data-testid="settings-sidebar"] > .overflow-y-auto {
  padding: 16px 0 12px 0 !important;
  gap: 8px !important;
}
.settings-modal-container .bg-sidebar > .overflow-y-auto:has(> .sticky.top-0 input),
[data-testid="settings-sidebar"] > .overflow-y-auto:has(> .sticky.top-0 input) {
  padding-top: 0 !important;
}
.settings-modal-container .bg-sidebar .sticky.top-0.bg-sidebar,
[data-testid="settings-sidebar"] .sticky.top-0.bg-sidebar {
  padding: 16px 8px 8px !important;
}
.settings-modal-container .bg-sidebar .px-4 {
  padding-left: 16px !important;
  padding-right: 16px !important;
}
.settings-modal-container .bg-sidebar .px-4.mt-2 {
  margin-top: 16px !important;
}
.settings-modal-container .bg-sidebar .flex.flex-col.gap-0\.5 {
  gap: 8px !important;
}
.settings-modal-container .bg-sidebar .mx-2 {
  margin-left: 8px !important;
  margin-right: 8px !important;
}
.settings-modal-container .bg-sidebar button[data-testid^="settings-nav-item-"] {
  padding: 8px !important;
  gap: 8px !important;
}
.settings-modal-container .bg-sidebar button.mx-4 {
  margin-left: 8px !important;
  margin-right: 8px !important;
  padding: 8px !important;
}
.settings-modal-container .bg-sidebar > .border-t {
  padding: 8px 0 !important;
}
.settings-modal-container .max-w-2xl {
  padding: 16px 16px 24px !important;
  gap: 16px !important;
}
.settings-modal-container .max-w-2xl > .mb-2 {
  margin-bottom: 0 !important;
  gap: 8px !important;
}
.settings-modal-container .max-w-2xl .flex.flex-col.gap-8,
.settings-modal-container .max-w-2xl .flex.flex-col.gap-6 {
  gap: 16px !important;
}
.settings-modal-container .max-w-2xl .space-y-2 > .flex.flex-col.gap-1 {
  margin-bottom: 8px !important;
  gap: 8px !important;
}
.settings-modal-container .max-w-2xl .space-y-2 > :not(.flex.flex-col.gap-1) + * {
  margin-top: 8px !important;
}
.settings-modal-container .max-w-2xl #project4kMode {
  gap: 8px !important;
}
.settings-modal-container .max-w-2xl [data-testid^="mode-option-"] > * {
  margin-top: 0 !important;
  margin-bottom: 0 !important;
}
.settings-modal-container .max-w-2xl [data-testid^="mode-option-"],
.settings-modal-container .max-w-2xl .p-4,
.settings-modal-container .max-w-2xl .p-3,
.settings-modal-container .max-w-2xl .p-3\.5,
.settings-modal-container .max-w-2xl .p-2:has(#mgy-desktop-conversation-order),
.settings-modal-container .max-w-2xl .py-2.px-3,
.settings-modal-container .max-w-2xl .py-3.px-4,
.settings-modal-container .max-w-2xl .px-3.py-2,
.settings-modal-container .max-w-2xl .px-4.py-3,
.settings-modal-container .max-w-2xl [data-testid="telemetry-setting-row"] {
  padding: 8px !important;
  gap: 8px !important;
}
.settings-modal-container .max-w-2xl :has(> #mgy-desktop-conversation-order) {
  margin-top: 0 !important;
  margin-bottom: 16px !important;
}
.settings-modal-container .max-w-2xl .mt-auto.pt-4 {
  padding-top: 16px !important;
}
/* Unified 8px inset & vertical rhythm for Overview Popover / Gutter / Sibling Panel */
[data-testid="overview-panel-host-overlay"],
[data-testid="overview-panel-host-gutter"],
[data-testid="overview-panel-host-sibling"] {
  top: 8px !important;
  right: 8px !important;
}
[data-testid="overview-panel"] {
  padding: 8px 4px !important;
  gap: 8px !important;
  box-sizing: border-box !important;
}
[data-testid="overview-panel"] > div:first-child {
  padding: 0 4px !important;
}
[data-testid="overview-panel"] > div:first-child > div {
  padding: 0 !important;
  gap: 8px !important;
}
[data-testid="overview-panel"] > div:first-child .ml-auto {
  margin-top: 0 !important;
  margin-bottom: 0 !important;
}
[data-testid="overview-panel"] > .overflow-y-auto > div:first-child {
  padding: 0 !important;
  gap: 8px !important;
}
[data-testid="overview-panel"] > .overflow-y-auto > div:first-child:not(:last-child) {
  padding-bottom: 8px !important;
}
[data-testid="overview-panel"] > .overflow-y-auto > div + div {
  padding: 8px 0 0 0 !important;
  margin: 0 !important;
  display: flex !important;
  flex-direction: column !important;
  gap: 8px !important;
}
[data-testid="overview-panel"] > .overflow-y-auto > div + div > button:first-child {
  padding: 0 4px !important;
  gap: 8px !important;
}
[data-testid="overview-panel"] > .overflow-y-auto > div + div .flex.flex-col {
  gap: 8px !important;
}
[data-testid="overview-panel"] button[data-testid^="overview-panel-row-"],
[data-testid="overview-panel"] [data-testid="background-task-row"] {
  padding: 6px 4px !important;
  gap: 8px !important;
}
/* Unified 8px inset & vertical rhythm for Auxiliary Side Panel (Overview / New Tab View) */
.agy-inset-shell .agy-sheet[data-sheet-inset]:not([data-side-panel-maximized]) [data-side-panel-strip] {
  padding-left: 8px !important;
  box-sizing: border-box !important;
}
[data-testid="side-panel-new-tab-view"] {
  padding: 8px !important;
  box-sizing: border-box !important;
}
[data-testid="side-panel-new-tab-view"] > div {
  max-width: none !important;
  gap: 8px !important;
}
[data-testid="side-panel-new-tab-view"] > div > div:first-child {
  gap: 8px !important;
}
[data-testid="side-panel-new-tab-view"] .overflow-y-auto > div.flex.flex-col {
  gap: 8px !important;
}
[data-testid="side-panel-new-tab-view"] .flex.flex-col:has(> [data-testid^="new-tab-card-"]) {
  gap: 8px !important;
}
[data-testid="side-panel-new-tab-view"] [data-testid^="new-tab-card-"] {
  padding-left: 8px !important;
  padding-right: 8px !important;
}
[data-testid="side-panel-new-tab-view"] .flex.flex-col:has([data-testid="background-task-row"]) {
  gap: 8px !important;
}
[data-testid="side-panel-new-tab-view"] .p-1:has([data-testid="background-task-row"]) {
  padding: 0 !important;
  display: flex !important;
  flex-direction: column !important;
  gap: 8px !important;
}
[data-testid="side-panel-new-tab-view"] .p-1:has([data-testid="background-task-row"]) > div:first-child {
  padding: 0 8px !important;
}
[data-testid="side-panel-new-tab-view"] [data-testid="background-task-row"] {
  padding-left: 8px !important;
  padding-right: 8px !important;
}
[data-testid="side-panel-new-tab-view"] .p-1:has([data-testid="background-task-row"]) > button:last-child {
  padding-left: 8px !important;
  padding-right: 8px !important;
}
/* Unified 8px inset rhythm on Queued Messages card & its gap above composer */
[data-testid="queued-messages-card"] {
  padding: 8px !important;
  gap: 8px !important;
  box-sizing: border-box !important;
}
[data-testid="queued-messages-card"]:has([data-testid="queued-messages-expand-button"][aria-expanded="false"]) {
  gap: 0 !important;
}
[data-testid="queued-messages-card"] [data-queued-msg-id] {
  padding-top: 0 !important;
  padding-bottom: 0 !important;
  min-height: 28px !important;
}
[data-testid="queued-messages-card"] [data-queued-msg-id] + [data-queued-msg-id] {
  margin-top: 8px !important;
}
:has(> [data-testid="queued-messages-card"]) {
  margin-bottom: 8px !important;
  gap: 8px !important;
}
html.dark .surface-composer,
body.dark .surface-composer,
body.theme-dark .surface-composer,
[data-theme="dark"] .surface-composer {
  box-shadow: 0 8px 24px -4px rgba(4, 10, 22, 0.48), inset 0 1px 0 rgba(255, 255, 255, 0.05) !important;
}

/* Unified PC Inset Workspace Card & Global 8px Rhythm: consistent 8px outer margins, split gap, top bar & sidebar spacing */
.agy-inset-shell {
  --card-gap: 8px !important;
  --card-radius: var(--agy-radius-shell, var(--agy-radius-panel, 20px)) !important;
  --card-edge: var(--border, #e4e4e7) !important;
  --sash-line-top: 44px !important;
}
[data-split-panes] .agy-inset-shell {
  --sash-line-top: 44px !important;
}
.agy-inset-shell[data-headerless] {
  --sash-line-top: 0px !important;
}
/* Sidebar expanded: 7px sidebar right-pad + 1px sash + 0px card-gap-left = exact 8px between sidebar content and main card, keeping sidebar scrollbar flush to the main card left border without overlapping icons */
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body] .agy-layout-vars {
  --card-gap-left: 0px !important;
  --card-gap-right: var(--card-gap) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset][data-sidebar-closed] [data-main-content-body],
.agy-inset-shell .agy-sheet[data-sheet-inset][data-sidebar-closed] [data-main-content-body] .agy-layout-vars {
  --card-gap-left: var(--card-gap) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset]:is([data-side-panel-docked], [data-side-panel-maximized]) [data-main-content-body],
.agy-inset-shell .agy-sheet[data-sheet-inset]:is([data-side-panel-docked], [data-side-panel-maximized]) [data-main-content-body] .agy-layout-vars,
.agy-inset-shell .agy-sheet[data-sheet-inset]:has([data-testid="aux-pane-split"][data-mgy-split-open="1"]) [data-main-content-body],
.agy-inset-shell .agy-sheet[data-sheet-inset]:has([data-testid="aux-pane-split"][data-mgy-split-open="1"]) [data-main-content-body] .agy-layout-vars {
  --card-gap-right: 0px !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body],
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body] .agy-layout-vars {
  --card-gap-left: 0px !important;
  --card-gap-right: var(--card-gap) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset][data-side-panel-maximized] [data-side-panel-body],
.agy-inset-shell .agy-sheet[data-sheet-inset][data-side-panel-maximized] [data-side-panel-body] .agy-layout-vars {
  --card-gap-left: var(--card-gap) !important;
  --card-gap-right: var(--card-gap) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body] {
  margin: 0 var(--card-gap-right) var(--card-gap) var(--card-gap-left) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body]::after,
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body]::after,
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-hoisted-slot-rim="side"] {
  box-shadow: inset 0 0 0 1px var(--card-edge) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset]:is([data-side-panel-docked], [data-side-panel-maximized]) [data-main-content-body]::after,
.agy-inset-shell .agy-sheet[data-sheet-inset]:has([data-testid="aux-pane-split"][data-mgy-split-open="1"]) [data-main-content-body]::after {
  right: -1px !important;
}
/* Crisp 1px split-pane dividers & flush 44px-aligned hover/drag highlight (zero 1.5px glow or top overhang) */
.agy-inset-shell .agy-sheet[data-sheet-inset] > [data-split-root] > [data-split-sash],
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-testid="aux-pane-split"] > [data-split-sash] {
  width: 0 !important;
  background-color: transparent !important;
  background-image: none !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset] > [data-split-root] > [data-split-sash] [data-sash-handle]::before,
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-testid="aux-pane-split"] > [data-split-sash] [data-sash-handle]::before {
  top: var(--sash-line-top, 44px) !important;
  bottom: var(--card-gap, 8px) !important;
  left: calc(50% - 0.5px) !important;
  width: 1px !important;
  border-radius: 0 !important;
  box-shadow: none !important;
  clip-path: none !important;
}
.agy-inset-shell :is(
  .agy-sheet[data-sheet-inset] [data-main-content-body],
  [data-split-panes] .agy-sheet[data-sheet-inset] [data-tiling-pane][data-edge-left],
  .agy-sheet[data-side-panel-maximized] [data-side-panel-body]
)::before {
  box-shadow: inset 1px 0 0 var(--sash-line) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-header] {
  padding-left: 0px !important;
  box-sizing: border-box !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset][data-sidebar-closed] [data-main-content-header] {
  padding-left: var(--card-gap) !important;
}
.agy-inset-shell .agy-sheet[data-sheet-inset][data-side-panel-maximized] [data-side-panel-strip] {
  padding-left: max(var(--card-gap, 8px), calc(var(--static-cluster-width, 150px) - var(--sidebar-width, 0px) + var(--card-gap, 8px))) !important;
  box-sizing: border-box !important;
}
/* Uniform 44px top bar (28px controls + 8px top + 8px bottom) across left/right chrome & headers */
/* IMPORTANT: :has([data-testid="sidebar-navigation-items"]) matches ONLY the root sidebar shell, never nested .bg-sidebar sticky headers */
.agy-inset-shell > .absolute.left-0.top-0,
.agy-inset-shell > .absolute.right-0,
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > :first-child,
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-header],
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-header] > div,
.agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-strip] {
  height: 44px !important;
  min-height: 44px !important;
}
.agy-inset-shell > .absolute.left-0.top-0 > div {
  padding-left: 8px !important;
}
.agy-inset-shell > .absolute.left-0.top-0 > div > span:first-child {
  padding-left: 8px !important;
}
.agy-inset-shell > .absolute.right-0 > div {
  padding-right: 8px !important;
}
.agy-inset-shell > .absolute.left-0.top-0 button.agy-button-icon-lg,
.agy-inset-shell > .absolute.right-0 button.agy-button-icon-lg {
  width: 28px !important;
  height: 28px !important;
  min-height: 28px !important;
}
.agy-inset-shell [data-main-content-header] .agy-layout-vars,
.agy-inset-shell [data-main-content-header] [data-testid="pane-titlebar-toolbar"] {
  height: 28px !important;
  min-height: 28px !important;
}
/* Uniform 8px sidebar outer left margin, 7px right margin (+ 1px sash = exact 8px to main card so scrollbar hugs right edge cleanly), and unified vertical spacing */
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) {
  padding-bottom: 8px !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > .px-2 {
  padding-left: 8px !important;
  padding-right: 7px !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="sidebar-navigation-items"] {
  gap: 8px !important;
}
/* Place Automations & Plugins side-by-side in one equal-width 2-column row across both PC sidebar and mobile home
   (compatible with Antigravity 2.40+ wrapping sidebar plugins-button in a div.group.relative container). */
[data-testid="sidebar-navigation-items"]:has(> [data-testid="automations-button"]):has([data-testid="plugins-button"], a[href$="/customizations"]) {
  display: grid !important;
  grid-template-columns: repeat(2, minmax(0, 1fr)) !important;
  gap: 8px !important;
  align-items: stretch !important;
}
[data-testid="sidebar-navigation-items"]:has(> [data-testid="automations-button"]):has([data-testid="plugins-button"], a[href$="/customizations"]) > * {
  grid-column: 1 / -1 !important;
}
[data-testid="sidebar-navigation-items"]:has(> [data-testid="automations-button"]):has([data-testid="plugins-button"], a[href$="/customizations"]) > :is([data-testid="automations-button"], [data-testid="plugins-button"], a[href$="/customizations"], :has(> [data-testid="plugins-button"]), :has(> a[href$="/customizations"])) {
  grid-column: span 1 !important;
  width: 100% !important;
  min-width: 0 !important;
  box-sizing: border-box !important;
}
[data-testid="sidebar-navigation-items"]:has(> [data-testid="automations-button"]):has([data-testid="plugins-button"], a[href$="/customizations"]) :is([data-testid="automations-button"], [data-testid="plugins-button"], a[href$="/customizations"]) {
  width: 100% !important;
  min-width: 0 !important;
  box-sizing: border-box !important;
  justify-content: flex-start !important;
  gap: 6px !important;
  padding-left: 8px !important;
  padding-right: 8px !important;
}
[data-testid="sidebar-navigation-items"]:has(> [data-testid="automations-button"]):has([data-testid="plugins-button"], a[href$="/customizations"]) > [data-testid="automations-button"] [data-testid="automations-shortcut"] {
  display: none !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > .mt-3.h-px.shrink-0:has(+ #mgy-desktop-tasks-host) {
  margin-top: 16px !important;
  height: 0 !important;
  border: none !important;
  background: transparent !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > .overflow-y-auto.py-3 {
  padding: 16px 0 8px 0 !important;
  gap: 8px !important;
}
/* Prevent dual nested scrollbars: only the active [data-sidebar-scroll-container="true"] scrolls,
   and include the top 16px inset + section header ("项目") inside the scrollable area */
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > .overflow-y-auto.py-3:not([data-sidebar-scroll-container="true"]) {
  overflow: hidden !important;
  padding: 0 !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"] {
  padding-left: 8px !important;
  padding-right: 7px !important;
  box-sizing: border-box !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"][data-sidebar-scroll-container="true"] {
  padding-top: 16px !important;
  padding-bottom: 8px !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"]:not([data-sidebar-scroll-container="true"]) {
  overflow: visible !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-sidebar-scroll-container="true"] {
  scrollbar-width: none !important;
  -ms-overflow-style: none !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-sidebar-scroll-container="true"]::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
  height: 0 !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"] [data-testid="section-header"] > div {
  padding-top: 0 !important;
  padding-bottom: 0 !important;
}
/* Projects tab defaults to fixed project-grouped view: hide redundant section header + add/customize controls (TanStack Virtual collapses its 0px slot automatically) */
[data-testid="conversation-list-sidebar"] [data-sidebar-section-drop-id="main-section-header"],
[data-testid="conversation-list-sidebar"] [data-testid="section-header"][data-section-id="main-section-header"],
[data-testid="conversation-list-sidebar"] [data-testid="sidebar-add-project-button"],
[data-testid="conversation-list-sidebar"] [data-testid="customize-sidebar-button"] {
  display: none !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"] [data-index] {
  padding-top: 0 !important;
  padding-bottom: 8px !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"] [data-index]:not(:has(button, a, h3, [data-testid])) {
  padding-bottom: 0 !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) [data-testid="conversation-list-sidebar"] [data-index]:not(:has(button, a, h3, [data-testid])) > div {
  height: 8px !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > .mx-2.h-px.shrink-0 {
  height: 1px !important;
  min-height: 1px !important;
  max-height: 1px !important;
  border: none !important;
  box-shadow: none !important;
  background-color: var(--card-edge, var(--border, #e4e4e7)) !important;
  margin-left: 8px !important;
  margin-right: 7px !important;
}
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > div:has(> #mgy-desktop-sidebar-extras),
.agy-inset-shell .bg-sidebar:has([data-testid="sidebar-navigation-items"]) > div:has(> #mgy-desktop-footer-row) {
  padding: 8px 7px 0 8px !important;
  gap: 8px !important;
}

/* Dark Theme Structural Separation: crisp left/center/right column boundaries & high-contrast floating modals/palettes */
html:has(> body.theme-dark) .agy-inset-shell,
html[style*="color-scheme: dark"] .agy-inset-shell,
body.theme-dark .agy-inset-shell,
body.dark .agy-inset-shell {
  --card-edge: rgba(148, 179, 218, 0.28) !important;
}
html:has(> body.theme-dark) .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
html:has(> body.theme-dark) .agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body],
html[style*="color-scheme: dark"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
html[style*="color-scheme: dark"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body],
body.theme-dark .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
body.theme-dark .agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body],
body.dark .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
body.dark .agy-inset-shell .agy-sheet[data-sheet-inset] [data-side-panel-body] {
  box-shadow: 0 8px 20px -10px rgba(4, 10, 22, 0.48) !important;
}
html:has(> body.theme-dark) [data-testid="overview-panel-host-gutter"],
html[style*="color-scheme: dark"] [data-testid="overview-panel-host-gutter"],
body.theme-dark [data-testid="overview-panel-host-gutter"],
body.dark [data-testid="overview-panel-host-gutter"],
html:has(> body.theme-dark) [data-testid="overview-panel-host-sibling"],
html[style*="color-scheme: dark"] [data-testid="overview-panel-host-sibling"],
body.theme-dark [data-testid="overview-panel-host-sibling"],
body.dark [data-testid="overview-panel-host-sibling"] {
  background-color: #243349 !important;
  border: 1px solid rgba(148, 179, 218, 0.34) !important;
  box-shadow: 0 14px 36px rgba(4, 10, 22, 0.56), inset 0 1px 0 rgba(255, 255, 255, 0.06) !important;
}
html:has(> body.theme-dark) div.absolute.inset-0:has(.agy-fastpick),
html:has(> body.theme-dark) div.fixed.inset-0:has(.agy-fastpick),
html[style*="color-scheme: dark"] div.absolute.inset-0:has(.agy-fastpick),
html[style*="color-scheme: dark"] div.fixed.inset-0:has(.agy-fastpick),
body.theme-dark div.absolute.inset-0:has(.agy-fastpick),
body.theme-dark div.fixed.inset-0:has(.agy-fastpick) {
  background-color: rgba(7, 13, 26, 0.56) !important;
  backdrop-filter: blur(3px) !important;
  -webkit-backdrop-filter: blur(3px) !important;
}
html:has(> body.theme-dark) .agy-fastpick,
html:has(> body.theme-dark) .surface-glass,
html:has(> body.theme-dark) [role="dialog"],
html:has(> body.theme-dark) [role="menu"],
html:has(> body.theme-dark) .surface-composer [role="listbox"],
html:has(> body.theme-dark) [data-radix-popper-content-wrapper] > *,
html:has(> body.theme-dark) #mgy-drafts-popover,
html:has(> body.theme-dark) #mgy-outline-popover,
html:has(> body.theme-dark) #mgy-ctx-popover,
html:has(> body.theme-dark) #mgy-desktop-lang-popover,
html:has(> body.theme-dark) #mgy-move-project-submenu,
html:has(> body.theme-dark) #mgy-convo-context-popover,
html:has(> body.theme-dark) #mgy-ange-dismiss-popover,
html:has(> body.theme-dark) #mgy-sc-select-popover,
html:has(> body.theme-dark) #mgy-global-tooltip,
html[style*="color-scheme: dark"] .agy-fastpick,
html[style*="color-scheme: dark"] .surface-glass,
html[style*="color-scheme: dark"] [role="dialog"],
html[style*="color-scheme: dark"] [role="menu"],
html[style*="color-scheme: dark"] .surface-composer [role="listbox"],
html[style*="color-scheme: dark"] [data-radix-popper-content-wrapper] > *,
html[style*="color-scheme: dark"] #mgy-drafts-popover,
html[style*="color-scheme: dark"] #mgy-outline-popover,
html[style*="color-scheme: dark"] #mgy-ctx-popover,
html[style*="color-scheme: dark"] #mgy-desktop-lang-popover,
html[style*="color-scheme: dark"] #mgy-move-project-submenu,
html[style*="color-scheme: dark"] #mgy-convo-context-popover,
html[style*="color-scheme: dark"] #mgy-ange-dismiss-popover,
html[style*="color-scheme: dark"] #mgy-sc-select-popover,
html[style*="color-scheme: dark"] #mgy-global-tooltip,
body.theme-dark .agy-fastpick,
body.theme-dark .surface-glass,
body.theme-dark [role="dialog"],
body.theme-dark [role="menu"],
body.theme-dark .surface-composer [role="listbox"],
body.theme-dark [data-radix-popper-content-wrapper] > *,
body.theme-dark #mgy-drafts-popover,
body.theme-dark #mgy-outline-popover,
body.theme-dark #mgy-ctx-popover,
body.theme-dark #mgy-desktop-lang-popover,
body.theme-dark #mgy-move-project-submenu,
body.theme-dark #mgy-convo-context-popover,
body.theme-dark #mgy-ange-dismiss-popover,
body.theme-dark #mgy-sc-select-popover,
body.theme-dark #mgy-global-tooltip {
  background-color: #2b3b52 !important;
  border-color: rgba(148, 179, 218, 0.38) !important;
  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08) !important;
}
html:has(> body.theme-dark) .agy-inset-shell .bg-background.rounded-xl,
html:has(> body.theme-dark) .agy-inset-shell .bg-background.rounded-2xl,
html[style*="color-scheme: dark"] .agy-inset-shell .bg-background.rounded-xl,
html[style*="color-scheme: dark"] .agy-inset-shell .bg-background.rounded-2xl,
body.theme-dark .agy-inset-shell .bg-background.rounded-xl,
body.theme-dark .agy-inset-shell .bg-background.rounded-2xl {
  border-color: rgba(148, 179, 218, 0.24) !important;
  box-shadow: 0 2px 10px rgba(4, 10, 22, 0.36) !important;
}
html:has(> body.theme-dark) .agy-user-bubble,
html[style*="color-scheme: dark"] .agy-user-bubble,
body.theme-dark .agy-user-bubble,
body.dark .agy-user-bubble {
  background-color: #263449 !important;
  border: 1px solid rgba(148, 179, 218, 0.28) !important;
}
/* Harmonize native conversation order select inside System Settings with Antigravity dropdown pills */
#mgy-desktop-conversation-order {
  appearance: none !important;
  -webkit-appearance: none !important;
  min-width: 112px;
  height: 32px;
  padding: 0 28px 0 12px !important;
  border-radius: var(--agy-radius-field, 16px) !important;
  border: 1px solid var(--border) !important;
  background-color: var(--onyx-frame) !important;
  color: var(--foreground) !important;
  font-size: var(--text-sm, 13px) !important;
  font-weight: 500 !important;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 24 24' fill='none' stroke='%2371717a' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpolyline points='6 9 12 15 18 9'/%3E%3C/svg%3E");
  background-repeat: no-repeat;
  background-position: right 10px center;
  cursor: pointer;
  transition: border-color 150ms cubic-bezier(0.16, 1, 0.3, 1), background-color 150ms cubic-bezier(0.16, 1, 0.3, 1);
}
#mgy-desktop-conversation-order:hover {
  border-color: var(--card-border) !important;
}
#mgy-desktop-conversation-order:focus {
  outline: none !important;
  border-color: var(--primary) !important;
  box-shadow: 0 0 0 3px var(--accent) !important;
}
/* Clean inset workspace sheet border & subtle elevation */
.agy-inset-shell .bg-background.rounded-xl,
.agy-inset-shell .bg-background.rounded-2xl {
  border-color: var(--border) !important;
  box-shadow: 0 1px 2px rgba(24, 24, 27, 0.04);
}
/* Media Lightbox Header, Stage & Zoom Controls:
   - Respect safe-area insets (iPhone Dynamic Island / iOS 26 Liquid Glass status-bar blur curtain + bottom Home Indicator)
     so top-right Copy/Download/Close buttons sit cleanly below the status bar and stay sharp and clickable.
   - Align outer spacing symmetrically (16px on mobile, balanced on desktop) with comfortable touch targets. */
[data-testid="media-modal-header"] {
  position: relative !important;
  z-index: 20 !important;
  height: auto !important;
  min-height: 56px !important;
  padding-top: calc(env(safe-area-inset-top, 0px) + 12px) !important;
  padding-bottom: 12px !important;
  padding-left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px)) !important;
  padding-right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) !important;
  box-sizing: border-box !important;
}
[data-testid="media-modal-header"] > div {
  gap: 8px !important;
}
[data-testid="media-modal-header"] button {
  width: 32px !important;
  height: 32px !important;
  border-radius: var(--agy-radius-field, 18px) !important;
  background-color: var(--card, #ffffff) !important;
  border-color: var(--border, #e4e4e7) !important;
  color: var(--foreground, #18181b) !important;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.14);
  backdrop-filter: none !important;
  -webkit-backdrop-filter: none !important;
  touch-action: manipulation !important;
  cursor: pointer;
}
[data-testid="media-modal-header"] button svg {
  width: 18px !important;
  height: 18px !important;
}
[data-testid="media-modal-stage"] > div {
  padding-top: 8px !important;
  padding-bottom: 8px !important;
  padding-left: max(24px, calc(env(safe-area-inset-left, 0px) + 24px)) !important;
  padding-right: max(24px, calc(env(safe-area-inset-right, 0px) + 24px)) !important;
}
[data-testid="media-modal"] > div:has(video) {
  padding-top: 8px !important;
  padding-bottom: calc(env(safe-area-inset-bottom, 0px) + 24px) !important;
  padding-left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px)) !important;
  padding-right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) !important;
}
[data-testid="media-modal"] div:has(> [data-testid="media-modal-zoom-controls"]) {
  position: relative !important;
  z-index: 20 !important;
  align-items: center !important;
  height: auto !important;
  min-height: 56px !important;
  padding-top: 12px !important;
  padding-bottom: calc(env(safe-area-inset-bottom, 0px) + 14px) !important;
  padding-left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px)) !important;
  padding-right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) !important;
  box-sizing: border-box !important;
}
[data-testid="media-modal-footer"] {
  position: relative !important;
  z-index: 20 !important;
  padding-bottom: calc(env(safe-area-inset-bottom, 0px) + 14px) !important;
}
[data-testid="media-modal-title"] {
  bottom: calc(env(safe-area-inset-bottom, 0px) + 4.75rem) !important;
}
[data-testid="media-modal-zoom-controls"] {
  box-sizing: border-box !important;
  padding: 2px !important;
  gap: 2px !important;
  border-radius: var(--agy-radius-field, 18px) !important;
}
[data-testid="media-modal-zoom-controls"] button,
[data-testid="media-modal-zoom-controls"] button.rounded-full:not([role="radio"]) {
  height: 28px !important;
  border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 2px)) !important;
  touch-action: manipulation !important;
}
[data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-out"],
[data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-in"] {
  width: 28px !important;
}
[data-testid="media-modal-zoom-controls"] button svg {
  width: 16px !important;
  height: 16px !important;
}
@media (max-width: 640px) {
  [data-testid="media-modal-header"] {
    padding-top: calc(env(safe-area-inset-top, 0px) + 14px) !important;
    padding-bottom: 12px !important;
    padding-left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px)) !important;
    padding-right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) !important;
  }
  [data-testid="media-modal-header"] > div {
    gap: 10px !important;
  }
  [data-testid="media-modal-header"] button {
    width: 38px !important;
    height: 38px !important;
  }
  [data-testid="media-modal-header"] button svg {
    width: 19px !important;
    height: 19px !important;
  }
  [data-testid="media-modal-stage"] > div {
    padding-top: 8px !important;
    padding-bottom: 8px !important;
    padding-left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px)) !important;
    padding-right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) !important;
  }
  [data-testid="media-modal"] div:has(> [data-testid="media-modal-zoom-controls"]) {
    padding-top: 12px !important;
    padding-bottom: calc(env(safe-area-inset-bottom, 0px) + 16px) !important;
  }
  [data-testid="media-modal-zoom-controls"] {
    padding: 3px !important;
    gap: 3px !important;
  }
  [data-testid="media-modal-zoom-controls"] button,
  [data-testid="media-modal-zoom-controls"] button.rounded-full:not([role="radio"]) {
    height: 32px !important;
  }
  [data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-out"],
  [data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-in"] {
    width: 32px !important;
  }
  [data-testid="media-modal-previous"],
  [data-testid="media-modal-next"] {
    top: 50% !important;
    bottom: auto !important;
    transform: translateY(-50%) !important;
    width: 38px !important;
    height: 38px !important;
    z-index: 25 !important;
  }
  [data-testid="media-modal-previous"] {
    left: max(10px, calc(env(safe-area-inset-left, 0px) + 10px)) !important;
  }
  [data-testid="media-modal-next"] {
    right: max(10px, calc(env(safe-area-inset-right, 0px) + 10px)) !important;
  }
}
[data-testid="media-modal-header"] button:hover:not(:disabled),
button.bg-card[class*="hover:bg-secondary"]:hover:not(:disabled) {
  background-color: #f4f4f5 !important;
  border-color: var(--card-border, #d4d4d8) !important;
  color: var(--foreground, #18181b) !important;
}
[data-testid="media-modal-header"] button:active:not(:disabled),
button.bg-card[class*="hover:bg-secondary"]:active:not(:disabled) {
  background-color: #e4e4e7 !important;
}
html:has(> body.theme-dark) [data-testid="media-modal-header"] button:hover:not(:disabled),
html[style*="color-scheme: dark"] [data-testid="media-modal-header"] button:hover:not(:disabled),
html.dark [data-testid="media-modal-header"] button:hover:not(:disabled),
body.theme-dark [data-testid="media-modal-header"] button:hover:not(:disabled),
body.dark [data-testid="media-modal-header"] button:hover:not(:disabled),
html:has(> body.theme-dark) button.bg-card[class*="hover:bg-secondary"]:hover:not(:disabled),
html[style*="color-scheme: dark"] button.bg-card[class*="hover:bg-secondary"]:hover:not(:disabled),
html.dark button.bg-card[class*="hover:bg-secondary"]:hover:not(:disabled),
body.theme-dark button.bg-card[class*="hover:bg-secondary"]:hover:not(:disabled),
body.dark button.bg-card[class*="hover:bg-secondary"]:hover:not(:disabled) {
  background-color: #334560 !important;
  border-color: rgba(148, 179, 218, 0.42) !important;
  color: #edf2f7 !important;
}
html:has(> body.theme-dark) [data-testid="media-modal-header"] button:active:not(:disabled),
html[style*="color-scheme: dark"] [data-testid="media-modal-header"] button:active:not(:disabled),
html.dark [data-testid="media-modal-header"] button:active:not(:disabled),
body.theme-dark [data-testid="media-modal-header"] button:active:not(:disabled),
body.dark [data-testid="media-modal-header"] button:active:not(:disabled),
html:has(> body.theme-dark) button.bg-card[class*="hover:bg-secondary"]:active:not(:disabled),
html[style*="color-scheme: dark"] button.bg-card[class*="hover:bg-secondary"]:active:not(:disabled),
html.dark button.bg-card[class*="hover:bg-secondary"]:active:not(:disabled),
body.theme-dark button.bg-card[class*="hover:bg-secondary"]:active:not(:disabled),
body.dark button.bg-card[class*="hover:bg-secondary"]:active:not(:disabled) {
  background-color: #3c5170 !important;
}
/* Mobile & iOS 26/27 Standalone top title bar crispness (WebKit Bug #317153 / #301994):
   Keep header strictly opaque with foreground contrast and clear the Liquid Glass status-bar feather zone. */
[data-testid="mobile-title-bar"] {
  background-color: var(--background, #ffffff) !important;
  backdrop-filter: none !important;
  -webkit-backdrop-filter: none !important;
  -webkit-font-smoothing: antialiased;
}
[data-testid="mobile-title-bar"] [data-testid="breadcrumb-segment"] {
  color: var(--foreground, #18181b) !important;
  font-weight: 500 !important;
  opacity: 1 !important;
}
[data-testid="mobile-title-bar"] button:not(:disabled) {
  color: var(--foreground, #18181b) !important;
  opacity: 1 !important;
}
html[data-ios-standalone="1"] [data-testid="mobile-layout"] [data-main-content-header] {
  position: sticky !important;
  top: 0 !important;
  z-index: 20 !important;
  background-color: var(--background, #ffffff) !important;
}
html[data-ios-standalone="1"] [data-testid="mobile-title-bar"] {
  position: sticky !important;
  top: 0 !important;
  z-index: 20 !important;
  padding-top: calc(env(safe-area-inset-top, 0px) + 12px) !important;
  height: calc(48px + env(safe-area-inset-top, 0px) + 12px) !important;
}
html[data-ios-standalone="1"] [data-testid="mobile-title-bar"][data-mobile-titlebar-nested="true"] {
  height: calc(60px + env(safe-area-inset-top, 0px) + 12px) !important;
}
/* Mobile-wide hide for "Local Checkout" (environment-selector-trigger) & empty outer flex wrappers (vge / Xae),
   leaving desktop (>560px fine-pointer outside [data-testid="mobile-layout"]) completely untouched */
[data-testid="mobile-layout"] [data-testid="environment-selector-trigger"],
[data-testid="mobile-layout"] div:has(
  > [data-testid="environment-selector-trigger"],
  > div > [data-testid="environment-selector-trigger"],
  > div > div > [data-testid="environment-selector-trigger"]
):not([data-testid="mobile-layout"]):not([data-testid="conversation-view"]):not([data-testid="input-box-bottom-toolbar"]):not(#mgy-convo-context-bar):not([data-mgy-context-bar="1"]):not(.surface-composer):not(.surface-composer-card):not(.agy-composer-footer):not(:has([data-testid="location-selector-trigger"])):not(:has([data-testid="project-selector-trigger"])):not(:has([data-testid="workspace-selector-trigger"])):not(:has([data-testid="mgy-convo-location-trigger"])):not(:has([data-testid="mgy-convo-project-trigger"])):not(:has([data-lexical-editor="true"])):not(:has([data-testid="send-button"])):not(:has(input, textarea, select, a, [contenteditable="true"])):not(:has(button:not([data-testid="environment-selector-trigger"]))):not(:has([role="button"]:not([data-testid="environment-selector-trigger"]))) {
  display: none !important;
}
@media (hover: none) and (pointer: coarse) {
  [data-testid="environment-selector-trigger"],
  div:has(
    > [data-testid="environment-selector-trigger"],
    > div > [data-testid="environment-selector-trigger"],
    > div > div > [data-testid="environment-selector-trigger"]
  ):not([data-testid="mobile-layout"]):not([data-testid="conversation-view"]):not([data-testid="input-box-bottom-toolbar"]):not(#mgy-convo-context-bar):not([data-mgy-context-bar="1"]):not(.surface-composer):not(.surface-composer-card):not(.agy-composer-footer):not(:has([data-testid="location-selector-trigger"])):not(:has([data-testid="project-selector-trigger"])):not(:has([data-testid="workspace-selector-trigger"])):not(:has([data-testid="mgy-convo-location-trigger"])):not(:has([data-testid="mgy-convo-project-trigger"])):not(:has([data-lexical-editor="true"])):not(:has([data-testid="send-button"])):not(:has(input, textarea, select, a, [contenteditable="true"])):not(:has(button:not([data-testid="environment-selector-trigger"]))):not(:has([role="button"]:not([data-testid="environment-selector-trigger"]))) {
    display: none !important;
  }
}
/* Portrait phone composer declutter (uses max-width:560px so iOS virtual keyboard height resize never reverts portrait rules) */
@media (max-width: 560px) {
  [data-testid="mobile-layout"] #mgy-convo-context-bar [data-testid="mgy-convo-branch-trigger"],
  [data-testid="mobile-layout"] .surface-composer [data-testid="branch-pill-trigger"],
  [data-testid="mobile-layout"] .surface-composer [data-testid="jj-worktree-selector-trigger"],
  .surface-composer #mgy-convo-context-bar [data-testid="mgy-convo-branch-trigger"],
  .surface-composer [data-testid="branch-pill-trigger"],
  .surface-composer [data-testid="jj-worktree-selector-trigger"],
  [data-testid="environment-selector-trigger"],
  div:has(
    > [data-testid="environment-selector-trigger"],
    > div > [data-testid="environment-selector-trigger"],
    > div > div > [data-testid="environment-selector-trigger"]
  ):not([data-testid="mobile-layout"]):not([data-testid="conversation-view"]):not([data-testid="input-box-bottom-toolbar"]):not(#mgy-convo-context-bar):not([data-mgy-context-bar="1"]):not(.surface-composer):not(.surface-composer-card):not(.agy-composer-footer):not(:has([data-testid="location-selector-trigger"])):not(:has([data-testid="project-selector-trigger"])):not(:has([data-testid="workspace-selector-trigger"])):not(:has([data-testid="mgy-convo-location-trigger"])):not(:has([data-testid="mgy-convo-project-trigger"])):not(:has([data-lexical-editor="true"])):not(:has([data-testid="send-button"])):not(:has(input, textarea, select, a, [contenteditable="true"])):not(:has(button:not([data-testid="environment-selector-trigger"]):not([data-testid="branch-pill-trigger"]):not([data-testid="jj-worktree-selector-trigger"]))):not(:has([role="button"]:not([data-testid="environment-selector-trigger"]):not([data-testid="branch-pill-trigger"]):not([data-testid="jj-worktree-selector-trigger"]))) {
    display: none !important;
  }
}
</style>`
