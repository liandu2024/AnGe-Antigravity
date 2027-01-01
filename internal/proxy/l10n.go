package proxy

import (
	"bytes"
	"regexp"
)

// Gateway-level runtime patches for the upstream desktop workbench bundle (main.js).
//
// Antigravity 2.41+ ships complete official /i18n/<locale>.json message catalogs (en, zh-CN,
// zh-TW, ja, tr, etc.), so main.js is no longer rewritten with per-language string dictionaries.
// PatchMainJS applies only language-independent runtime/UX patches once per upstream port and
// the result is shared across all locales.

var reDisposeGC = regexp.MustCompile(`(this\._disposeEntry\([a-zA-Z0-9_$]+\)\s*\}\s*,\s*)(?:3E4|30000)(\s*\))`)
var reDisposeGCV2 = regexp.MustCompile(`(\b[a-zA-Z0-9_$]+\.gcTimer=setTimeout\(\(\)=>\{[a-zA-Z0-9_$]+\.[a-zA-Z0-9_$]+\.get\([a-zA-Z0-9_$]+\)===[a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+\.holds<=0&&[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\)\},)(?:3E4|30000)(\))`)
var reOnboardingFeature = regexp.MustCompile(`onboarding:\{feature:\{enabled:!0,screens:\[[^\]]*\]\}`)
var reOnboardingNeedCheck = regexp.MustCompile(`\b([a-zA-Z0-9_$]+)=![a-zA-Z0-9_$]+\?\.length\|\|[a-zA-Z0-9_$]+\.includes\(2\)`)
var reHasOnboardingScreens = regexp.MustCompile(`hasOnboardingScreens:[a-zA-Z0-9_$]+`)
var reGoogleFontsImport = regexp.MustCompile(`@import\s+url\(\s*(?:'https://fonts\.googleapis\.com/[^'\r\n]*'|"https://fonts\.googleapis\.com/[^"\r\n]*"|\\'https://fonts\.googleapis\.com/[^'\r\n]*\\'|\\"https://fonts\.googleapis\.com/[^"\r\n]*\\"|https://fonts\.googleapis\.com/[^)\s\r\n]*)\s*\)\s*;?`)
var reDesktopAppVariantBrand = regexp.MustCompile(`\{nameShort:[A-Za-z0-9_$]+,nameLong:[A-Za-z0-9_$]+,aliasName:`)

// Enable upstream Antigravity 2.41+ / 2.43+ chrome.i18n catalog loader immediately so it honors
// window.__APP_CONFIG__.locale (synced with AnGe-Gravity's language preference) without
// waiting on or being gated off by upstream Mendel `enable-i18n`.
var reDesktopI18nEnable = regexp.MustCompile(`(\{enabled:)(?:[^{}\n]{1,160}?)((?:,storageService:[^,}\n]{1,80})?,appConfigLocale:window\.__APP_CONFIG__\?\.locale\|\|void 0(?:,[^{}\n]{1,120})?\})`)

// Anti-flicker patches for Desktop Web conversation switching (language-independent):
//  1. Expand initial slice from 50 -> 250 steps (and pagination batch 50 -> 250) so switching to a
//     conversation loads the full visible history in one shot instead of 5-6 sequential waterfalls
//     that leave content centered/mid-screen before jumping down to the bottom.
var reInitialStepsSlice = regexp.MustCompile(`(\{startIndex:)-50(\},[a-zA-Z0-9_$]+=\{startIndex:-1\},[a-zA-Z0-9_$]+=\{startIndex:0,endIndexExclusive:0\},[a-zA-Z0-9_$]+=\{expansion:\{)minBatchSize:15,multiplier:\.5,maxBatchSize:50(\})`)

//  2. Stabilize toolGroupCollapsible React key when older steps prepend at r[0] (previously keyed
//     by r[0], causing React to unmount/remount j4 on every pagination chunk and flash opacity 0->1).
var reToolGroupKey = regexp.MustCompile(`(\w+)=(\w+)\((\w+)\[0\]\?\.metadata\);(\w+)\.push\(\{type:"toolGroupCollapsible",key:` + "`tools-\\$\\{\\w+>=0\\?\\w+:`pos\\$\\{(\\w+)\\}`\\}`" + `,steps:\w+,debugMode:(\w+),isActive:(\w+),isRunning:(\w+),focus:(\w+\.focus)\}\)`)

// 3. Stabilize subagentGroupCollapsible React key by last step index instead of first step index.
var reSubagentGroupKey = regexp.MustCompile(`(\w+)=(\w+)\((\w+)\[0\]\?\.metadata\);(\w+)\.push\(\{type:"subagentGroupCollapsible",key:\w+>=0\?` + "`subagent-group-\\$\\{\\w+\\}`" + `:` + "`subagent-group-pos-\\$\\{\\w+\\.length\\}`" + `,steps:\w+\}\)`)

//  4. Initialize j4 collapsible expanded & opacity state from isActive on mount to eliminate
//     the 1-frame opacity:0 + translateY(-6px) flash when opening an active conversation.
var reJ4InitState = regexp.MustCompile(`var \[(\w+),(\w+)\]=\(0,(\w+)\.useState\)\((\w+)\);(\w+)=typeof \w+==="function"\?\w+\(\w+\):\w+;var (\w+)=(\w+)\?\?\(typeof \w+==="string"\?\w+:void 0\);\w+=\(0,\w+\.useRef\)\(\w+\);\w+&&\(\w+\.current=!0\);var \[(\w+),(\w+)\]=\(0,\w+\.useState\)\(!1\);(\w+)!==void 0&&\w+!==\w+&&\(\w+\(\w+\),\w+\(\w+\)\);`)
var reJ4OpacityInit = regexp.MustCompile(`var \[(\w+),(\w+)\]=\(0,(\w+)\.useState\)\((\w+)\);\(0,\w+\.useEffect\)\(\(\)=>\{(\w+)\?requestAnimationFrame\(\(\)=>\w+\(!0\)\):\w+\(!1\)\},\[\w+\]\);`)

// 5. Raise desktop screenshot/image upload cap from 1024px/1MB to 2048px/4MB while keeping 320px thumbnails intact.
var reDesktopUploadImageLimit = regexp.MustCompile(`(\b[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,)1048576,1024(\)[\s\S]{0,120},10240,320\))`)
var reDesktopPngUploadLimit = regexp.MustCompile(`(\b[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,"image/png",)1048576,1024(\),[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,"image/png",\s*10240,320\))`)
var reDesktopNativeScreenshotLimit = regexp.MustCompile(`(\([a-zA-Z0-9_$]+\.width>)1024(\|\|[a-zA-Z0-9_$]+\.height>)1024(\)&&typeof [a-zA-Z0-9_$]+\.resize==="function"\)try\{[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\.resize\([a-zA-Z0-9_$]+\.width>=[a-zA-Z0-9_$]+\.height\?\{width:)1024(,quality:"good"\}:\{height:)1024(,quality:"good"\})`)

// 6. Allow desktop Web media lightbox (AJ) to load full-resolution images via ReadFile when media.uri
// is a raw local absolute path (e.g. "/Users/.../.user_uploaded/media_*.jpg") without "file:" prefix;
// otherwise upstream falls back to stretching the 320px (~12KB) thumbnail across the whole screen.
var reDesktopMediaModalReadFileGuard = regexp.MustCompile(`(\|\|[a-zA-Z0-9_$]+!=="readFile"&&!([a-zA-Z0-9_$]+)\.startsWith\("file:"\))(\);\([0-9]+,[a-zA-Z0-9_$]+\.useEffect\)\(\(\)=>\{if\([a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+\)\{var [a-zA-Z0-9_$]+=!0,[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\.includes\("://"\))`)

// 7. Upgrade desktop Web media lightbox image viewer (Jsb) so PC supports plain mouse-wheel zoom
// (anchored to the cursor, alongside Ctrl/Meta trackpad pinch) and mobile supports two-finger pinch zoom
// & pan while blocking browser page zoom via touch-action:none.
var reDesktopMediaModalWheelPinch = regexp.MustCompile(`(var \[([A-Za-z0-9_$]+),([A-Za-z0-9_$]+)\]=\(0,([A-Za-z0-9_$]+)\.useState\)\(\{zoom:1,pan:([A-Za-z0-9_$]+)\}\),\[([A-Za-z0-9_$]+),([A-Za-z0-9_$]+)\]=\(0,[A-Za-z0-9_$]+\.useState\)\(!1\),[\s\S]{0,180}?([A-Za-z0-9_$]+)=\(0,[A-Za-z0-9_$]+\.useRef\)\(null\),([A-Za-z0-9_$]+)=\(0,[A-Za-z0-9_$]+\.useRef\)\(null\),([A-Za-z0-9_$]+)=\(0,[A-Za-z0-9_$]+\.useCallback\)\(\(\)=>\{[A-Za-z0-9_$]+\.current=null;[A-Za-z0-9_$]+\(!1\)\},\[\]\),([A-Za-z0-9_$]+)=\(0,[A-Za-z0-9_$]+\.useCallback\)\([A-Za-z0-9_$]+=>\{[A-Za-z0-9_$]+\(\);[A-Za-z0-9_$]+\([A-Za-z0-9_$]+=>\{var [A-Za-z0-9_$]+=[A-Za-z0-9_$]+\([A-Za-z0-9_$]+\.zoom\);[A-Za-z0-9_$]+=Math\.min\(([A-Za-z0-9_$]+),Math\.max\(([A-Za-z0-9_$]+),[A-Za-z0-9_$]+\)\);[\s\S]{0,600}?)\(0,[A-Za-z0-9_$]+\.useEffect\)\(\(\)=>\{var [A-Za-z0-9_$]+=[A-Za-z0-9_$]+\.current;if\([A-Za-z0-9_$]+\)\{var [A-Za-z0-9_$]+=[A-Za-z0-9_$]+=>\{if\([A-Za-z0-9_$]+\.ctrlKey\|\|[A-Za-z0-9_$]+\.metaKey\)[A-Za-z0-9_$]+\.preventDefault\(\),\s*[A-Za-z0-9_$]+\([A-Za-z0-9_$]+=>[A-Za-z0-9_$]+\*Math\.exp\(-[A-Za-z0-9_$]+\.deltaY\*\.01\)\)\};[A-Za-z0-9_$]+\.addEventListener\("wheel",[A-Za-z0-9_$]+,\{passive:!1\}\);return\(\)=>\{[A-Za-z0-9_$]+\.removeEventListener\("wheel",[A-Za-z0-9_$]+\)\}\}\},\[[A-Za-z0-9_$]+\]\);`)

// 8. Bridge upstream MediaModal into the root Provider tree and expose window.__mgyOpenMediaModal /
// window.__mgyCloseMediaModal so external UI entry points (e.g. image viewer preview button) reuse
// the exact same unified media lightbox.
var reDesktopMediaModalDef = regexp.MustCompile(`(?:var|let|const|,)\s*([A-Za-z0-9_$]+)=\(\{([^{}()]{0,360})\}\)=>`)
var reDesktopRootMediaModalHost = regexp.MustCompile(`settingsSyncedState:([A-Za-z0-9_$]+)\.settingsSyncedState\},\s*([A-Za-z0-9_$]+)\.createElement\(([A-Za-z0-9_$]+),null\),\s*([A-Za-z0-9_$]+)\.createElement\(([A-Za-z0-9_$]+),null\),\s*([A-Za-z0-9_$]+)\)`)
var reDesktopRootMediaModalHostV2 = regexp.MustCompile(`(settingsSyncedState:[A-Za-z0-9_$]+\.settingsSyncedState(?:,[^{}]*)?\},\s*(?:([A-Za-z0-9_$]+)\.createElement\([A-Za-z0-9_$]+,null\),\s*)+)([A-Za-z0-9_$]+)\)`)

// 9. Honor the user's "Queue" (WHEN_IDLE) preference for both Cmd+Enter and Option+Enter:
// upstream Antigravity flips WHEN_IDLE -> NEXT_INVOCATION whenever triggerEvent.altKey is true
// (Option+Enter / Cmd+Option+Enter / Alt+Click send button) and also force-promotes the head
// queued message on empty-composer Option+Enter. Keep Option+Enter / Cmd+Enter strictly queued
// whenever WHEN_IDLE is selected, while preserving Option+Enter temporary queueing when the user
// chooses "Send immediately" (NEXT_INVOCATION) and preserving explicit menu/queue "Send now".
var reQueuedAltKeyFlip = regexp.MustCompile(`([A-Za-z_$][\w$]*)\.triggerEvent\?\.altKey&&\(([A-Za-z_$][\w$]*)=([A-Za-z_$][\w$]*)===([A-Za-z_$][\w$]*)\.MessageDeliveryStrategy\.WHEN_IDLE\?([A-Za-z_$][\w$]*)\.MessageDeliveryStrategy\.NEXT_INVOCATION:([A-Za-z_$][\w$]*)\.MessageDeliveryStrategy\.WHEN_IDLE\)`)
var reQueuedPrefFnDef = regexp.MustCompile(`function ([A-Za-z_$][\w$]*)\(\)\{var [A-Za-z_$][\w$]*=[A-Za-z_$][\w$]*\([A-Za-z_$][\w$]*\.QUEUED_MESSAGE_DELIVERY_STRATEGY\)`)
var reQueuedSendButtonTooltip = regexp.MustCompile(`(var ([A-Za-z_$][\w$]*)=[A-Za-z_$][\w$]*===[A-Za-z_$][\w$]*\.MessageDeliveryStrategy\.NEXT_INVOCATION,([A-Za-z_$][\w$]*)=[A-Za-z_$][\w$]*\?[A-Za-z_$][\w$]*:[A-Za-z_$][\w$]*;return [A-Za-z_$][\w$]*\.createElement\("div",\{className:"flex flex-col gap-0\.5 text-sm text-left max-w-\[320px\]"\},[A-Za-z_$][\w$]*\.createElement\("div",null,[A-Za-z_$][\w$]*\?[A-Za-z_$][\w$]*:[A-Za-z_$][\w$]*," ",[A-Za-z_$][\w$]*\),)([A-Za-z_$][\w$]*\.createElement\("div",\{className:"opacity-75"\},[A-Za-z_$][\w$]*," \(",[A-Za-z_$][\w$]*,"\)"\))(\)\})`)
var reQueuedSendSecondary = regexp.MustCompile(`(var ([A-Za-z_$][\w$]*)=[A-Za-z_$][\w$]*===[A-Za-z_$][\w$]*\.MessageDeliveryStrategy\.NEXT_INVOCATION,[A-Za-z_$][\w$]*=[A-Za-z_$][\w$]*\?[A-Za-z_$][\w$]*\.MessageDeliveryStrategy\.NEXT_INVOCATION:[A-Za-z_$][\w$]*\.MessageDeliveryStrategy\.WHEN_IDLE,[A-Za-z_$][\w$]*=[A-Za-z_$][\w$]*\?[A-Za-z_$][\w$]*\.MessageDeliveryStrategy\.WHEN_IDLE:[A-Za-z_$][\w$]*\.MessageDeliveryStrategy\.NEXT_INVOCATION;[\s\S]{0,400}?id:"send-secondary",label:[A-Za-z_$][\w$]*\?[A-Za-z_$][\w$]*:[A-Za-z_$][\w$]*,accelerator:)"Alt\+Enter"`)
var reQueuedSendButtonOnClick = regexp.MustCompile(`("data-testid":"send-button",onClick:([A-Za-z_$][\w$]*)=>\{!([A-Za-z_$][\w$]*)\|\|!)([A-Za-z_$][\w$]*\.altKey\|\|[A-Za-z_$][\w$]*\.ctrlKey\|\|[A-Za-z_$][\w$]*\.metaKey\|\|[A-Za-z_$][\w$]*\.shiftKey\?[A-Za-z_$][\w$]*\(\):[A-Za-z_$][\w$]*\([A-Za-z_$][\w$]*\)\})`)
var reQueuedEmptyAltPromote = regexp.MustCompile(`(var [A-Za-z_$][\w$]*=\(0,([A-Za-z_$][\w$]*)\.useCallback\)\(async\(([A-Za-z_$][\w$]*),[A-Za-z_$][\w$]*\)=>\{[\s\S]{0,180}?[A-Za-z_$][\w$]*=)([A-Za-z_$][\w$]*\.altKey&&![A-Za-z_$][\w$]*\.shiftKey&&![A-Za-z_$][\w$]*\.metaKey&&![A-Za-z_$][\w$]*\.ctrlKey&&[A-Za-z_$][\w$]*&&[A-Za-z_$][\w$]*\.length>0&&[A-Za-z_$][\w$]*\(\))`)

// findAnchoredSubmatchIndexes runs re only inside [pos-before, pos+len(anchor)+after]
// windows around verbatim occurrences of anchor, returning deduplicated match index slices
// in full-data coordinates. This avoids linear regex scans across 15MB+ minified bundles
// when patterns begin with identifier character classes.
func findAnchoredSubmatchIndexes(data, anchor []byte, re *regexp.Regexp, before, after, limit int) [][]int {
	if len(anchor) == 0 {
		return re.FindAllSubmatchIndex(data, limit)
	}
	var out [][]int
	i := 0
	for i < len(data) {
		j := bytes.Index(data[i:], anchor)
		if j < 0 {
			break
		}
		pos := i + j
		lo := pos - before
		if lo < 0 {
			lo = 0
		}
		hi := pos + len(anchor) + after
		if hi > len(data) {
			hi = len(data)
		}
		for _, sub := range re.FindAllSubmatchIndex(data[lo:hi], -1) {
			start := lo + sub[0]
			if len(out) > 0 {
				prev := out[len(out)-1]
				if start < prev[1] {
					continue
				}
			}
			shifted := make([]int, len(sub))
			for k, idx := range sub {
				if idx >= 0 {
					shifted[k] = lo + idx
				} else {
					shifted[k] = -1
				}
			}
			out = append(out, shifted)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
		i = pos + len(anchor)
	}
	return out
}

// replaceAnchoredRegex replaces all matches of re near verbatim occurrences of anchor.
func replaceAnchoredRegex(data, anchor []byte, re *regexp.Regexp, repl []byte, before, after int) []byte {
	matches := findAnchoredSubmatchIndexes(data, anchor, re, before, after, -1)
	if len(matches) == 0 {
		return data
	}
	out := make([]byte, 0, len(data))
	last := 0
	for _, loc := range matches {
		out = append(out, data[last:loc[0]]...)
		out = re.Expand(out, repl, data, loc)
		last = loc[1]
	}
	return append(out, data[last:]...)
}

// PatchMainJS applies essential non-language runtime patches to upstream main.js
// (stripping blocking Google Fonts imports, eliminating the 30s session-switch stream GC stall,
// and neutralizing web onboarding redirect traps) while leaving UI copy in pristine native English.
func PatchMainJS(data []byte) []byte {
	// Strip blocking Google Fonts stylesheet imports to eliminate 15-30s browser render lock.
	// Replace the entire @import statement with a self-contained closed CSS comment so it never
	// leaves an unclosed `/*` that would swallow subsequent SVG <style> rules (e.g. Mermaid vars).
	if bytes.Contains(data, []byte("fonts.googleapis.com/")) {
		data = replaceAnchoredRegex(data, []byte("fonts.googleapis.com/"), reGoogleFontsImport, []byte("/* @import disabled */"), 32, 260)
	}

	// Immediately abort old conversation StreamAgentStateUpdates streams upon session switch.
	// Upstream TrajectoriesContextProvider sets a 30-second delay (3E4 ms) in _scheduleGc
	// before calling _disposeEntry(session) and aborting the stream's AbortController.
	// In HTTP/1.1 (plain HTTP to localhost/LAN), Chrome caps concurrent connections at 6 per origin.
	// When switching sessions, these lingering long-lived streams saturate Chrome's connection pool,
	// causing subsequent requests (and new session streams) to stall in browser queue for exactly 30 seconds.
	// Replacing 3E4 with 0 ensures the previous conversation's stream AbortController aborts on the next event loop tick.
	if bytes.Contains(data, []byte("this._disposeEntry(a)},3E4)")) {
		data = bytes.ReplaceAll(data, []byte("this._disposeEntry(a)},3E4)"), []byte("this._disposeEntry(a)},0)"))
	} else if bytes.Contains(data, []byte("this._disposeEntry(")) {
		data = replaceAnchoredRegex(data, []byte("this._disposeEntry("), reDisposeGC, []byte("${1}0${2}"), 8, 96)
	}
	// Antigravity 2.38.0+: devirtualized TrajectoriesContextProvider _scheduleGc helper
	// (`c.gcTimer=setTimeout(()=>{a.JSC$...__states.get(b)===c&&c.holds<=0&&cub(a,b)},3E4)`).
	if bytes.Contains(data, []byte(".gcTimer=setTimeout(")) {
		data = replaceAnchoredRegex(data, []byte(".gcTimer=setTimeout("), reDisposeGCV2, []byte("${1}0${2}"), 64, 240)
	}

	// Completely disable web onboarding / login redirect trap in main.js.
	// When accessed via browser, upstream main.js enables onboarding screens [2, 7, 1, 8] or [7]
	// and checks `q = !p?.length || p.includes(2)`. If transient auth validation latency occurs
	// or before JetboxSubscribeToState sets agentOnboardingCompleted=2, TanStack router or the
	// auth listener immediately redirects to `/onboarding?login=true` ("安全声明与数据使用"),
	// where it gets trapped because `c.login` prevents automatic redirection back to `/`.
	// Neutralizing `q = !1` / `p = !1`, `hasOnboardingScreens: !1`, and disabling onboarding
	// feature flags prevents any web redirection to /onboarding across minified variable renames.
	data = replaceAnchoredRegex(data, []byte(".includes(2)"), reOnboardingNeedCheck, []byte("${1}=!1"), 96, 16)
	if bytes.Contains(data, []byte("hasOnboardingScreens:")) {
		data = reHasOnboardingScreens.ReplaceAll(data, []byte("hasOnboardingScreens:!1"))
	}
	if bytes.Contains(data, []byte("onboarding:{feature:{enabled:!0,screens:[")) {
		data = reOnboardingFeature.ReplaceAll(data, []byte("onboarding:{feature:{enabled:!1,screens:[]}"))
	}

	// Unify desktop visible product brand (product.nameShort / product.nameLong / app.name)
	// to AnGe-Gravity across all locales while keeping internal aliasName/applicationName compatible.
	data = replaceAnchoredRegex(data, []byte(",aliasName:"), reDesktopAppVariantBrand, []byte(`{nameShort:"AnGe-Gravity",nameLong:"AnGe-Gravity",aliasName:`), 128, 16)
	data = bytes.ReplaceAll(data, []byte(`("app.name","Antigravity")`), []byte(`("app.name","AnGe-Gravity")`))
	data = bytes.ReplaceAll(data, []byte(`("app.description","Google Antigravity - Experience liftoff")`), []byte(`("app.description","AnGe-Gravity - Experience liftoff")`))

	// Enable Antigravity 2.41+ / 2.43+ official i18n catalog loader using window.__APP_CONFIG__.locale.
	data = replaceAnchoredRegex(data, []byte(",appConfigLocale:window.__APP_CONFIG__?.locale||void 0"), reDesktopI18nEnable, []byte("${1}!0${2}"), 220, 140)

	// Eliminate multi-flash & mid-screen layout jump when switching to long/active conversations.
	data = replaceAnchoredRegex(data, []byte("minBatchSize:15,multiplier:.5,maxBatchSize:50}"), reInitialStepsSlice, []byte("${1}-250${2}minBatchSize:50,multiplier:1,maxBatchSize:250${3}"), 180, 16)
	data = replaceAnchoredRegex(data, []byte(`{type:"toolGroupCollapsible",key:`), reToolGroupKey, []byte(`${1}=${2}(${3}[${3}.length-1]?.metadata);${4}.push({type:"toolGroupCollapsible",key:${8}?"tools-active":`+"`tools-end-$${${1}>=0?${1}:`pos$${${5}}`}`"+`,steps:${3},debugMode:${6},isActive:${7},isRunning:${8},focus:${9}})`), 120, 260)
	data = replaceAnchoredRegex(data, []byte(`{type:"subagentGroupCollapsible",key:`), reSubagentGroupKey, []byte(`${1}=${2}(${3}[${3}.length-1]?.metadata);${4}.push({type:"subagentGroupCollapsible",key:${1}>=0?`+"`subagent-group-$${${1}}`"+`:`+"`subagent-group-pos-$${${4}.length}`"+`,steps:${3}})`), 120, 260)
	data = replaceAnchoredRegex(data, []byte(`==="function"?`), reJ4InitState, []byte(`var _j4i=${10}!==void 0?${10}:${4};var [${1},${2}]=(0,${3}.useState)(_j4i);${5}=typeof ${5}==="function"?${5}(${1}):${5};var ${6}=${7}??(typeof ${5}==="string"?${5}:void 0);${7}=(0,${3}.useRef)(_j4i);${1}&&(${7}.current=!0);var [${8},${9}]=(0,${3}.useState)(${10}??!1);${10}!==void 0&&${10}!==${8}&&(${9}(${10}),${2}(${10}));`), 128, 320)
	data = replaceAnchoredRegex(data, []byte("?requestAnimationFrame(()=>"), reJ4OpacityInit, []byte(`var [${1},${2}]=(0,${3}.useState)(${5});(0,${3}.useEffect)(()=>{${5}?requestAnimationFrame(()=>${2}(!0)):${2}(!1)},[${5}]);`), 160, 128)

	// Preserve sharp text on desktop screenshot/image uploads (2048px / 4MB instead of 1024px / 1MB)
	// and allow full-res ReadFile loading in the media lightbox for bare local absolute paths.
	data = replaceAnchoredRegex(data, []byte(",10240,320)"), reDesktopUploadImageLimit, []byte("${1}4194304,2048${2}"), 200, 16)
	data = replaceAnchoredRegex(data, []byte(`"image/png",1048576,1024)`), reDesktopPngUploadLimit, []byte("${1}4194304,2048${2}"), 64, 128)
	data = replaceAnchoredRegex(data, []byte(`,quality:"good"}:{height:1024,quality:"good"}`), reDesktopNativeScreenshotLimit, []byte("${1}2048${2}2048${3}2048${4}2048${5}"), 280, 16)
	data = replaceAnchoredRegex(data, []byte(`!=="readFile"&&!`), reDesktopMediaModalReadFileGuard, []byte(`${1}&&!${2}.startsWith("/")&&!/^[a-zA-Z]:[\\/]/.test(${2})${3}`), 64, 240)
	data = replaceAnchoredRegex(data, []byte(`.addEventListener("wheel",`), reDesktopMediaModalWheelPinch, []byte(`${1}var _mgyZRef=(0,${4}.useRef)(${2});_mgyZRef.current=${2};if(${8}.current)${8}.current.dataset.mgyZoom=String(${2}.zoom);(0,${4}.useEffect)(()=>{var _st=${8}.current;if(!_st)return;_st.style.touchAction="none";_st.style.webkitTouchCallout="none";_st.dataset.mgyZoom=String(_mgyZRef.current.zoom);var _pinch=null,_tpan=null,_tap=null,_lastTap=null,_pinchEndAt=0,_lastTouchAt=0,_clampPan=(_z,_px,_py,_rc)=>{var _mx=Math.max(0,(_rc.width*(_z-1))/(2*_z))+_rc.width*.25,_my=Math.max(0,(_rc.height*(_z-1))/(2*_z))+_rc.height*.25;return{x:Math.max(-_mx,Math.min(_mx,_px)),y:Math.max(-_my,Math.min(_my,_py))}},_tm=_ts=>{var _a=_ts[0],_b=_ts[1];return{d:Math.hypot(_b.clientX-_a.clientX,_b.clientY-_a.clientY),mx:(_a.clientX+_b.clientX)/2,my:(_a.clientY+_b.clientY)/2}},_onWheel=_e=>{_e.preventDefault();_e.stopPropagation();${10}();var _rdy=_e.deltaMode===1?_e.deltaY*24:_e.deltaMode===2?_e.deltaY*240:_e.deltaY,_dy=Math.max(-260,Math.min(260,_rdy));if(!_dy)return;var _fac=(_e.ctrlKey||_e.metaKey)?Math.exp(-_dy*.01):Math.exp(-_dy*.0028),_rc=_st.getBoundingClientRect(),_ox=_e.clientX-(_rc.left+_rc.width/2),_oy=_e.clientY-(_rc.top+_rc.height/2);${3}(_prev=>{var _oz=_prev.zoom,_op=_oz>1?_prev.pan:${5},_nz=Math.min(${12},Math.max(${13},_oz*_fac));if(Math.abs(_nz-_oz)<1e-4)return _prev;if(_nz<=1)return{zoom:_nz,pan:${5}};return{zoom:_nz,pan:_clampPan(_nz,_op.x+_ox*(1/_nz-1/_oz),_op.y+_oy*(1/_nz-1/_oz),_rc)}})},_onTS=_e=>{var _now=Date.now();_lastTouchAt=_now;if(_e.touches.length>=2){_e.preventDefault();_e.stopPropagation();_tap=null;_tpan=null;${9}.current=null;${7}(!0);var _m=_tm(_e.touches),_c=_mgyZRef.current;_pinch={d0:Math.max(10,_m.d),mx0:_m.mx,my0:_m.my,z0:_c.zoom,p0:_c.zoom>1?_c.pan:${5}}}else if(_e.touches.length===1){var _t=_e.touches[0],_c1=_mgyZRef.current;_tap={x:_t.clientX,y:_t.clientY,t:_now,moved:!1};if(_c1.zoom>1.02){_e.stopPropagation();${9}.current=null;_tpan={sx:_t.clientX,sy:_t.clientY,px:_c1.pan.x,py:_c1.pan.y,moved:!1}}else{_tpan=null}}},_onTM=_e=>{_lastTouchAt=Date.now();if(_pinch&&_e.touches.length>=2){_e.preventDefault();_e.stopPropagation();${9}.current=null;var _m=_tm(_e.touches),_rc=_st.getBoundingClientRect(),_cx=_rc.left+_rc.width/2,_cy=_rc.top+_rc.height/2,_nz=Math.min(${12},Math.max(${13},_pinch.z0*(_m.d/_pinch.d0)));if(_nz<=1){${3}({zoom:_nz,pan:${5}})}else{var _nx=_pinch.p0.x+(_m.mx-_cx)/_nz-(_pinch.mx0-_cx)/_pinch.z0,_ny=_pinch.p0.y+(_m.my-_cy)/_nz-(_pinch.my0-_cy)/_pinch.z0;${3}({zoom:_nz,pan:_clampPan(_nz,_nx,_ny,_rc)})}}else if(_pinch){_e.preventDefault();_e.stopPropagation()}else if(_tpan&&_e.touches.length===1){var _t1=_e.touches[0],_dx=_t1.clientX-_tpan.sx,_dy=_t1.clientY-_tpan.sy;if(!_tpan.moved&&(Math.abs(_dx)>3||Math.abs(_dy)>3)){_tpan.moved=!0;_tap=null;${7}(!0)}if(_tpan.moved){_e.preventDefault();_e.stopPropagation();${9}.current=null;var _cz=_mgyZRef.current.zoom,_rc1=_st.getBoundingClientRect();if(_cz>1.02){${3}({zoom:_cz,pan:_clampPan(_cz,_tpan.px+_dx/_cz,_tpan.py+_dy/_cz,_rc1)})}}}else if(_tap&&_e.touches.length===1){var _t2=_e.touches[0];if(Math.hypot(_t2.clientX-_tap.x,_t2.clientY-_tap.y)>12)_tap.moved=!0}},_onTE=_e=>{var _now=Date.now();_lastTouchAt=_now;if(_pinch&&_e.touches.length===1){_pinch=null;_pinchEndAt=_now;var _cur=_mgyZRef.current;if(_cur.zoom>1.02){var _rem=_e.touches[0];_tpan={sx:_rem.clientX,sy:_rem.clientY,px:_cur.pan.x,py:_cur.pan.y,moved:!0}}else{${7}(!1);if(_cur.zoom<1)${3}({zoom:1,pan:${5}})}}else if(_pinch&&_e.touches.length===0){_pinch=null;_pinchEndAt=_now;${7}(!1);if(_mgyZRef.current.zoom<1)${3}({zoom:1,pan:${5}})}else if(_tpan&&_e.touches.length===0){var _wasMoved=_tpan.moved;_tpan=null;${7}(!1);if(_wasMoved)_pinchEndAt=_now}if(_e.touches.length===0&&_tap){var _tp=_tap;_tap=null;if(!_tp.moved&&_now-_tp.t<260&&_now-_pinchEndAt>260){if(_lastTap&&_now-_lastTap.t<300&&Math.hypot(_tp.x-_lastTap.x,_tp.y-_lastTap.y)<28){_lastTap=null;_pinchEndAt=_now;${7}(!1);var _cur2=_mgyZRef.current;if(_cur2.zoom>1.05){${3}({zoom:1,pan:${5}})}else{var _rc2=_st.getBoundingClientRect(),_tz=Math.min(${12},2.5),_cx2=_rc2.left+_rc2.width/2,_cy2=_rc2.top+_rc2.height/2;${3}({zoom:_tz,pan:_clampPan(_tz,(_cx2-_tp.x)*(1-1/_tz),(_cy2-_tp.y)*(1-1/_tz),_rc2)})}}else{_lastTap={x:_tp.x,y:_tp.y,t:_now}}}}},_onGest=_e=>{_e.preventDefault()},_onCtx=_e=>{if(_pinch||Date.now()-_lastTouchAt<1500||_e.pointerType==="touch"||_e.pointerType==="pen"||(_e.sourceCapabilities&&_e.sourceCapabilities.firesTouchEvents)){_e.preventDefault();_e.stopPropagation();if(typeof _e.stopImmediatePropagation==="function")_e.stopImmediatePropagation()}},_onClk=_e=>{if(Date.now()-_pinchEndAt<380){_e.stopPropagation();_e.preventDefault()}},_onDbl=_e=>{if(Date.now()-_pinchEndAt<450||Date.now()-_lastTouchAt<450){_e.stopPropagation();_e.preventDefault()}};_st.addEventListener("wheel",_onWheel,{passive:!1});_st.addEventListener("touchstart",_onTS,{passive:!1,capture:!0});_st.addEventListener("touchmove",_onTM,{passive:!1,capture:!0});_st.addEventListener("touchend",_onTE,{passive:!0,capture:!0});_st.addEventListener("touchcancel",_onTE,{passive:!0,capture:!0});_st.addEventListener("gesturestart",_onGest,{passive:!1});_st.addEventListener("gesturechange",_onGest,{passive:!1});_st.addEventListener("contextmenu",_onCtx,!0);_st.addEventListener("click",_onClk,!0);_st.addEventListener("dblclick",_onDbl,!0);return()=>{_st.removeEventListener("wheel",_onWheel);_st.removeEventListener("touchstart",_onTS,!0);_st.removeEventListener("touchmove",_onTM,!0);_st.removeEventListener("touchend",_onTE,!0);_st.removeEventListener("touchcancel",_onTE,!0);_st.removeEventListener("gesturestart",_onGest);_st.removeEventListener("gesturechange",_onGest);_st.removeEventListener("contextmenu",_onCtx,!0);_st.removeEventListener("click",_onClk,!0);_st.removeEventListener("dblclick",_onDbl,!0)}},[${11},${10}]);`), 1600, 180)

	// Bridge upstream MediaModal into the root Provider tree and expose window.__mgyOpenMediaModal /
	// window.__mgyCloseMediaModal (idempotent and minified-identifier agnostic).
	if !bytes.Contains(data, []byte("__mgyOpenMediaModal")) && bytes.Contains(data, []byte("originalFilePath:")) {
		modalIdent := ""
		for _, loc := range findAnchoredSubmatchIndexes(data, []byte("originalFilePath:"), reDesktopMediaModalDef, 420, 420, -1) {
			if len(loc) >= 6 && loc[4] >= 0 && loc[5] >= 0 {
				params := data[loc[4]:loc[5]]
				if bytes.Contains(params, []byte("media:")) &&
					bytes.Contains(params, []byte("isOpen:")) &&
					bytes.Contains(params, []byte("onClose:")) &&
					bytes.Contains(params, []byte("originalFilePath:")) {
					modalIdent = string(data[loc[2]:loc[3]])
					break
				}
			}
		}
		if modalIdent != "" {
			buildHostComp := func(reactIdent string) string {
				return "(window.__MGY_MEDIA_MODAL_HOST_COMP__||(window.__MGY_MEDIA_MODAL_HOST_COMP__=function(){" +
					"var _s=" + reactIdent + ".useState(null),_st=_s[0],_set=_s[1];" +
					reactIdent + ".useEffect(function(){" +
					"var _open=function(o){if(!o||typeof o.src!==\"string\"||!o.src){_set(null);return}_set({src:o.src,mediaType:o.mediaType||\"image\",originalFilePath:typeof o.originalFilePath===\"string\"?o.originalFilePath:void 0,title:typeof o.title===\"string\"?o.title:void 0,description:typeof o.description===\"string\"?o.description:void 0,itemKey:o.itemKey||o.src,finalFocus:o.finalFocus})};" +
					"var _close=function(){_set(null)};" +
					"window.__mgyOpenMediaModal=_open;window.__mgyCloseMediaModal=_close;" +
					"return function(){if(window.__mgyOpenMediaModal===_open)delete window.__mgyOpenMediaModal;if(window.__mgyCloseMediaModal===_close)delete window.__mgyCloseMediaModal}" +
					"},[]);" +
					"if(!_st||!_st.src)return null;" +
					"return " + reactIdent + ".createElement(" + modalIdent + ",{media:null,isOpen:!0,onClose:function(){_set(null)},src:_st.src,mediaType:_st.mediaType,originalFilePath:_st.originalFilePath,caption:_st.title?{title:_st.title,description:_st.description}:void 0,itemKey:_st.itemKey,finalFocus:_st.finalFocus})}))"
			}
			if reDesktopRootMediaModalHost.Match(data) {
				data = reDesktopRootMediaModalHost.ReplaceAllFunc(data, func(match []byte) []byte {
					sub := reDesktopRootMediaModalHost.FindSubmatch(match)
					if len(sub) < 7 {
						return match
					}
					settingsObj := string(sub[1])
					reactIdent := string(sub[2])
					firstChild := string(sub[3])
					reactIdent2 := string(sub[4])
					secondChild := string(sub[5])
					childrenArg := string(sub[6])
					hostComp := buildHostComp(reactIdent)
					return []byte("settingsSyncedState:" + settingsObj + ".settingsSyncedState}," +
						reactIdent + ".createElement(" + firstChild + ",null)," +
						reactIdent2 + ".createElement(" + secondChild + ",null)," +
						reactIdent + ".createElement(" + hostComp + ",null)," +
						childrenArg + ")")
				})
			} else if reDesktopRootMediaModalHostV2.Match(data) {
				data = reDesktopRootMediaModalHostV2.ReplaceAllFunc(data, func(match []byte) []byte {
					sub := reDesktopRootMediaModalHostV2.FindSubmatch(match)
					if len(sub) < 4 {
						return match
					}
					prefix := string(sub[1])
					reactIdent := string(sub[2])
					childrenArg := string(sub[3])
					hostComp := buildHostComp(reactIdent)
					return []byte(prefix + reactIdent + ".createElement(" + hostComp + ",null)," + childrenArg + ")")
				})
			}
		}
	}
	data = patchQueuedDeliveryAltOverride(data)
	return data
}

func patchQueuedDeliveryAltOverride(data []byte) []byte {
	enumNS := ""
	if bytes.Contains(data, []byte(".MessageDeliveryStrategy.WHEN_IDLE")) {
		locs := findAnchoredSubmatchIndexes(data, []byte(".MessageDeliveryStrategy.WHEN_IDLE"), reQueuedAltKeyFlip, 180, 180, -1)
		if len(locs) > 0 {
			out := make([]byte, 0, len(data))
			last := 0
			changed := false
			for _, loc := range locs {
				out = append(out, data[last:loc[0]]...)
				match := data[loc[0]:loc[1]]
				if len(loc) >= 14 &&
					bytes.Equal(data[loc[4]:loc[5]], data[loc[6]:loc[7]]) &&
					bytes.Equal(data[loc[8]:loc[9]], data[loc[10]:loc[11]]) &&
					bytes.Equal(data[loc[8]:loc[9]], data[loc[12]:loc[13]]) {
					argIdent := string(data[loc[2]:loc[3]])
					stratIdent := string(data[loc[4]:loc[5]])
					ns := string(data[loc[8]:loc[9]])
					enumNS = ns
					out = append(out, []byte(argIdent+".triggerEvent?.altKey&&"+stratIdent+"!=="+ns+".MessageDeliveryStrategy.WHEN_IDLE&&("+stratIdent+"="+ns+".MessageDeliveryStrategy.WHEN_IDLE)")...)
					changed = true
				} else {
					out = append(out, match...)
				}
				last = loc[1]
			}
			if changed {
				data = append(out, data[last:]...)
			}
		}
	}

	if bytes.Contains(data, []byte(`"send-secondary"`)) && bytes.Contains(data, []byte(`"data-testid":"send-button"`)) {
		if locs := findAnchoredSubmatchIndexes(data, []byte(`id:"send-secondary"`), reQueuedSendSecondary, 700, 160, 1); len(locs) > 0 && len(locs[0]) >= 6 {
			loc := locs[0]
			isImmIdent := string(data[loc[4]:loc[5]])
			secEnd := loc[1]
			winEnd := secEnd + 3200
			if winEnd > len(data) {
				winEnd = len(data)
			}
			if btnLoc := reQueuedSendButtonOnClick.FindSubmatchIndex(data[secEnd:winEnd]); len(btnLoc) >= 10 {
				evIdent := string(data[secEnd+btnLoc[4] : secEnd+btnLoc[5]])
				altTail := data[secEnd+btnLoc[8] : secEnd+btnLoc[9]]
				if bytes.HasPrefix(altTail, []byte(evIdent+".altKey")) {
					out := make([]byte, 0, len(data)+len(isImmIdent)*2+24)
					out = append(out, data[:loc[3]]...)
					out = append(out, []byte(isImmIdent+`?"Alt+Enter":void 0`)...)
					out = append(out, data[secEnd:secEnd+btnLoc[3]]...)
					out = append(out, []byte(isImmIdent+"||!")...)
					out = append(out, data[secEnd+btnLoc[8]:]...)
					data = out
				}
			}
		}
	}

	if bytes.Contains(data, []byte("flex flex-col gap-0.5 text-sm text-left max-w-[320px]")) {
		locs := findAnchoredSubmatchIndexes(data, []byte("flex flex-col gap-0.5 text-sm text-left max-w-[320px]"), reQueuedSendButtonTooltip, 260, 360, -1)
		if len(locs) > 0 {
			out := make([]byte, 0, len(data)+64)
			last := 0
			for _, loc := range locs {
				out = append(out, data[last:loc[0]]...)
				if len(loc) >= 12 {
					isImmIdent := string(data[loc[4]:loc[5]])
					out = append(out, data[loc[2]:loc[3]]...)
					out = append(out, []byte(isImmIdent+"?")...)
					out = append(out, data[loc[8]:loc[9]]...)
					out = append(out, []byte(":null")...)
					out = append(out, data[loc[10]:loc[11]]...)
				} else {
					out = append(out, data[loc[0]:loc[1]]...)
				}
				last = loc[1]
			}
			data = append(out, data[last:]...)
		}
	}

	if enumNS != "" && !bytes.Contains(data, []byte("_mgyQPrefRef")) && bytes.Contains(data, []byte("QUEUED_MESSAGE_DELIVERY_STRATEGY")) {
		if prefLocs := findAnchoredSubmatchIndexes(data, []byte("QUEUED_MESSAGE_DELIVERY_STRATEGY"), reQueuedPrefFnDef, 120, 16, 1); len(prefLocs) > 0 && len(prefLocs[0]) >= 4 {
			prefFn := string(data[prefLocs[0][2]:prefLocs[0][3]])
			locs := findAnchoredSubmatchIndexes(data, []byte(".altKey&&!"), reQueuedEmptyAltPromote, 360, 220, -1)
			if len(locs) > 0 {
				out := make([]byte, 0, len(data)+256)
				last := 0
				changed := false
				for _, loc := range locs {
					out = append(out, data[last:loc[0]]...)
					if len(loc) >= 10 {
						reactIdent := string(data[loc[4]:loc[5]])
						evIdent := string(data[loc[6]:loc[7]])
						if bytes.HasPrefix(data[loc[8]:loc[9]], []byte(evIdent+".altKey&&")) {
							prefix := "var _mgyQPrefRef=(0," + reactIdent + ".useRef)(void 0);_mgyQPrefRef.current=" + prefFn + "();"
							guard := "_mgyQPrefRef.current!==" + enumNS + ".MessageDeliveryStrategy.WHEN_IDLE&&"
							out = append(out, []byte(prefix)...)
							out = append(out, data[loc[2]:loc[3]]...)
							out = append(out, []byte(guard)...)
							out = append(out, data[loc[8]:loc[9]]...)
							changed = true
							last = loc[1]
							continue
						}
					}
					out = append(out, data[loc[0]:loc[1]]...)
					last = loc[1]
				}
				if changed {
					data = append(out, data[last:]...)
				}
			}
		}
	}

	return data
}
