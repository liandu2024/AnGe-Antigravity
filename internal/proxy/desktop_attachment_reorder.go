package proxy

import (
	"bytes"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"antigravity-mobile/web"
)

// desktopAttachmentReorderScriptRaw reuses the single shared source in web/js/attachment-reorder.js.
var desktopAttachmentReorderScriptRaw = web.AttachmentReorderJS()

type desktopAttachmentReorderPatch struct {
	name string
	re   *regexp.Regexp
	repl string
}

// desktopAttachmentReorderPatches hooks Antigravity Desktop's composer attachment strip
// (`KQd` / `[data-testid="input-attachment"]`) so long-press drag-and-drop reorders the
// authoritative React `selectedMedia` array in-place (preserving mediaId object identities,
// updating localStorage drafts, and sending media in the exact visual order).
// All signatures capture volatile minified identifiers dynamically and fail open if drifted.
var desktopAttachmentReorderPatches = []desktopAttachmentReorderPatch{
	{
		name: "kqd_register_hook",
		re: regexp.MustCompile(
			`var ([a-zA-Z0-9_$]+)=\(\{selectedMedia:([a-zA-Z0-9_$]+),setSelectedMedia:([a-zA-Z0-9_$]+)\}\)=>\{` +
				`var \[([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\]=\(0,([a-zA-Z0-9_$]+)\.useState\)\(null\),` +
				`\[([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\]=\(0,[a-zA-Z0-9_$]+\.useState\)\(!1\),` +
				`([a-zA-Z0-9_$]+)=\(0,[a-zA-Z0-9_$]+\.useId\)\(\),`,
		),
		repl: `var ${1}=({selectedMedia:${2},setSelectedMedia:${3}})=>{` +
			`var [${4},${5}]=(0,${6}.useState)(null),` +
			`[${7},${8}]=(0,${6}.useState)(!1),` +
			`${9}=(0,${6}.useId)(),_mgyAttGrp=${9};` +
			`(0,${6}.useEffect)(()=>{` +
			`window.__mgyRegisterAttachmentReorder?window.__mgyRegisterAttachmentReorder(_mgyAttGrp,${2},${3}):(window.__mgyAttReorderPending=window.__mgyAttReorderPending||new Map).set(_mgyAttGrp,{media:${2},setSelectedMedia:${3}});` +
			`return()=>{window.__mgyUnregisterAttachmentReorder?window.__mgyUnregisterAttachmentReorder(_mgyAttGrp,${3}):window.__mgyAttReorderPending&&window.__mgyAttReorderPending.delete(_mgyAttGrp)}` +
			`},[_mgyAttGrp,${2},${3}]);var `,
	},
	{
		name: "kqd_audio_item_attrs",
		re: regexp.MustCompile(
			`if\(([a-zA-Z0-9_$]+)\.mimeType\.startsWith\("audio/"\)\)return ([a-zA-Z0-9_$]+)\.createElement\(([a-zA-Z0-9_$]+),\{key:([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+\),media:[a-zA-Z0-9_$]+,onRemove:([a-zA-Z0-9_$]+)=>\{([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+),[a-zA-Z0-9_$]+\)\}\}\);`,
		),
		repl: `if(${1}.mimeType.startsWith("audio/"))return ${2}.createElement("div",{key:${4}(${1}),className:"inline-flex items-center","data-mgy-att-group":_mgyAttGrp,"data-mgy-att-idx":${7},"data-mgy-att-audio":"1"},${2}.createElement(${3},{media:${1},onRemove:${5}=>{${6}(${7},${5})}}));`,
	},
	{
		name: "kqd_input_attachment_attrs",
		re:   regexp.MustCompile(`"data-testid":"input-attachment","data-tooltip-id":([a-zA-Z0-9_$]+)`),
		repl: `"data-testid":"input-attachment","data-tooltip-id":${1},"data-mgy-att-group":_mgyAttGrp,"data-mgy-att-idx":Number(String(${1}).slice(String(${1}).lastIndexOf("-attachment-")+12))`,
	},
}

func patchDesktopAttachmentReorder(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	pairs := make([]string, 0, len(desktopAttachmentReorderPatches)*2)
	var missed []string
	for _, p := range desktopAttachmentReorderPatches {
		matches := p.re.FindAllSubmatchIndex(raw, 2)
		if len(matches) != 1 {
			missed = append(missed, p.name+"(count="+strconv.Itoa(len(matches))+")")
			continue
		}
		loc := matches[0]
		oldSnippet := string(raw[loc[0]:loc[1]])
		if bytes.Count(raw, []byte(oldSnippet)) != 1 {
			missed = append(missed, p.name+"(ambiguous)")
			continue
		}
		expanded := string(p.re.Expand(nil, []byte(p.repl), raw, loc))
		pairs = append(pairs, oldSnippet, expanded)
	}
	// All-or-nothing: only apply when the core register hook and input-attachment attrs both matched,
	// so `_mgyAttGrp` is never referenced without declaration.
	if len(missed) > 0 {
		slog.Warn("[DesktopAttReorder] Skipping bundle injection because upstream signatures drifted",
			"missed_count", len(missed),
			"total_patches", len(desktopAttachmentReorderPatches),
			"missed", strings.Join(missed, ", "),
		)
		return raw
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(raw)))
}
