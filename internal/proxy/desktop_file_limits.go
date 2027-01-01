package proxy

import (
	"bytes"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
)

type desktopFileLimitPatch struct {
	name       string
	sentinel   *regexp.Regexp
	anchor     string
	before     int
	after      int
	re         *regexp.Regexp
	repl       string
	replaceAll bool
}

// desktopFileLimitPatches replaces Antigravity Desktop's hardcoded 20MB / 200MB in-memory
// readFile limits with user-configurable inline preview limits, blocks oversized inline preview
// cleanly without buffering into JS memory, and injects a zero-memory streaming download action
// backed by GET /api/v1/files/raw?download=1.
// Uses identifier-agnostic regexes for patches containing volatile minified variables (e.g.
// c5a->f5a, QE(Zf(a))->WE(ag(a))) so upstream releases keep matching cleanly.
var desktopFileLimitPatches = []desktopFileLimitPatch{
	{
		name:     "stat_preview_limit",
		sentinel: regexp.MustCompile(`_mgyStatMax=Math\.min\(`),
		anchor:   `?209715200:20971520;try{`,
		before:   260,
		after:    260,
		re:       regexp.MustCompile(`let ([a-zA-Z0-9_$]+),(?:([a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\(a\.toString\(\),[a-zA-Z0-9_$]+\),))?([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+)\.test\(a\.path\.split\("#"\)\[0\]\.split\("\?"\)\[0\]\)([,;])([a-zA-Z0-9_$]+)=[a-zA-Z0-9_$]+\?209715200:20971520;try\{[a-zA-Z0-9_$]+=([a-zA-Z0-9_$]+)\(await ([a-zA-Z0-9_$]+)\(b\.stat\(([a-zA-Z0-9_$]+|a\.toString\(\)),\{\.\.\.c,maxContentBytes:[a-zA-Z0-9_$]+\?0:20971520\}\)\)\)\}`),
		repl:     `let ${1},${2}${3}=${4}.test(a.path.split("#")[0].split("?")[0])${5}${6}=window.__mgyPreviewLimitBytes?window.__mgyPreviewLimitBytes(${3}):(${3}?209715200:20971520);let _mgyStatMax=Math.min(${6},20971520);try{${1}=${7}(await ${8}(b.stat(${9},{...c,maxContentBytes:${3}?0:_mgyStatMax})))}`,
	},
	{
		name:     "error_blocked_msg",
		sentinel: regexp.MustCompile(`window\.__mgyResolveDirectMediaUrl`),
		anchor:   `1048576`,
		before:   220,
		after:    340,
		re: regexp.MustCompile(
			`if\(([a-zA-Z0-9_$]+)&&[a-zA-Z0-9_$]+\.size>([a-zA-Z0-9_$]+)\)return\{type:"error",error:(?:` +
				"`File exceeds the \\$\\{[a-zA-Z0-9_$]+/\\s*1048576\\}MB display limit \\(\\$\\{Math\\.ceil\\([a-zA-Z0-9_$]+\\.size/\\s*1048576\\)\\}MB\\), so it can't be opened or downloaded here\\.`" +
				`|"File exceeds the "\+\s*String\([a-zA-Z0-9_$]+/\s*1048576\)\+\s*"MB display limit \("\+\s*String\(Math\.ceil\([a-zA-Z0-9_$]+\.size/\s*1048576\)\)\+\s*"MB\), so it can't be opened or downloaded here\."` +
				`|chrome\.i18n\.getMessage\("\d+",\[\s*String\(Math\.ceil\([a-zA-Z0-9_$]+\.size/\s*1048576\)\),\s*String\([a-zA-Z0-9_$]+/\s*1048576\)\s*\]\)` +
				`)\};`,
		),
		repl: "if(${1}&&${1}.size>${2})return{type:\"error\",error:window.__mgyPreviewBlockedMsg?window.__mgyPreviewBlockedMsg(${1}.size,${2}):`File exceeds the $${Math.round(${2}/1048576)}MB preview limit ($${Math.ceil(${1}.size/1048576)}MB). Inline preview is disabled; use Direct Download below.`,mgyDownloadUri:a.toString(),mgyFileSize:${1}.size,mgyConvId:c?.conversationId};var _mgyDirectUrl=window.__mgyResolveDirectMediaUrl?await window.__mgyResolveDirectMediaUrl(a,c?.conversationId,${1}):null;if(_mgyDirectUrl)return ${1}?.mtime?{type:\"exists\",data:{kind:\"binary\",blobUrl:_mgyDirectUrl},version:{mtime:${1}.mtime,size:${1}.size}}:{type:\"exists\",data:{kind:\"binary\",blobUrl:_mgyDirectUrl}};",
	},
	{
		name:     "srb_cap",
		sentinel: regexp.MustCompile(`_mgySrbCap=window\.__mgyPreviewLimitBytes`),
		anchor:   `File exceeds the 200MB display limit`,
		before:   120,
		after:    120,
		re:       regexp.MustCompile(`if\(([a-zA-Z0-9_$]+\+[a-zA-Z0-9_$]+\.byteLength)>209715200\)throw Error\("File exceeds the 200MB display limit, so it can't be opened or downloaded here\."\);`),
		repl:     `var _mgySrbCap=window.__mgyPreviewLimitBytes?window.__mgyPreviewLimitBytes(!0):209715200;if(${1}>_mgySrbCap)throw Error(window.__mgyPreviewBlockedMsg?window.__mgyPreviewBlockedMsg(${1},_mgySrbCap):"File exceeds the preview limit.");`,
	},
	{
		name:     "render_direct_download_btn",
		sentinel: regexp.MustCompile(`window\.__mgyRenderDirectDownloadBtn`),
		anchor:   `text-secondary-foreground mt-4 max-w-full px-16`,
		before:   120,
		after:    80,
		re:       regexp.MustCompile(`(a\.type==="error"&&a\.error&&([a-zA-Z0-9_$]+)\.createElement\("p",\{className:" text-secondary-foreground mt-4 max-w-full px-16"\},\na\.error\))`),
		repl:     `${1},a.type==="error"&&a.mgyDownloadUri&&window.__mgyRenderDirectDownloadBtn&&window.__mgyRenderDirectDownloadBtn(${2},a.mgyDownloadUri,a.mgyConvId,a.mgyFileSize)`,
	},
	{
		name:     "trigger_direct_download",
		sentinel: regexp.MustCompile(`window\.__mgyTriggerDirectDownload\(a,\(typeof n!=="undefined"`),
		anchor:   `?.type==="exists"&&`,
		before:   64,
		after:    180,
		re:       regexp.MustCompile(`if\(([a-zA-Z0-9_$]+)\?\.type==="exists"&&[a-zA-Z0-9_$]+\.data\.kind==="binary"&&a\)\{(var [a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\(a\)\))`),
		repl:     `if(a&&window.__mgyTriggerDirectDownload&&window.__mgyTriggerDirectDownload(a,(typeof n!=="undefined"&&n!=null?n:(typeof p!=="undefined"?p:void 0)),${1}?.version?.size))return;if(${1}?.type==="exists"&&${1}.data.kind==="binary"&&a){${2}`,
	},
	{
		name:     "trigger_header_direct_download",
		sentinel: regexp.MustCompile(`window\.__mgyTriggerDirectDownload\([a-zA-Z0-9_$]+,void 0,`),
		anchor:   `.downloadText(`,
		before:   280,
		after:    160,
		re:       regexp.MustCompile(`if\(([a-zA-Z0-9_$]+)&&[a-zA-Z0-9_$]+\.type==="exists"&&([a-zA-Z0-9_$]+)\)\{(var [a-zA-Z0-9_$]+=\s*[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\)\);if\([a-zA-Z0-9_$]+\.data\.kind==="text"\)[a-zA-Z0-9_$]+\(await [a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\.downloadText\([a-zA-Z0-9_$]+\.data\.contents,[a-zA-Z0-9_$]+\)\)\);else\{)`),
		repl:     `if(${1}&&${1}.type==="exists"&&${2}){${3}if(window.__mgyTriggerDirectDownload&&window.__mgyTriggerDirectDownload(${2},void 0,${1}?.version?.size))return;`,
	},
	{
		name:       "upload_single_file_limit",
		sentinel:   regexp.MustCompile(`window\.__mgyHandleOversizeUpload\([a-zA-Z0-9_$]+,"single"\)`),
		anchor:     `{kind:"file_size",maxBytes:`,
		before:     320,
		after:      280,
		re:         regexp.MustCompile(`if\(([a-zA-Z0-9_$]+)\.size>(1048576|10485760|20971520)\)\{([^{}]{0,260}\{kind:"file_size",maxBytes:(?:1048576|10485760|20971520)\}[^{}]{0,220})\}`),
		repl:       `if(${1}.size>${2}){if(window.__mgyHandleOversizeUpload&&window.__mgyHandleOversizeUpload(${1},"single"))return;${3}}`,
		replaceAll: true,
	},
	{
		name:     "upload_inline_video_limit",
		sentinel: regexp.MustCompile(`window\.__mgyHandleOversizeUpload\([a-zA-Z0-9_$]+,"video"\)`),
		anchor:   `.type.toLowerCase())){if(!`,
		before:   120,
		after:    160,
		re:       regexp.MustCompile(`else if\(([a-zA-Z0-9_$]+)\.includes\(([a-zA-Z0-9_$]+)\.type\.toLowerCase\(\)\)\)\{(if\(![a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\.type\.toLowerCase\(\)\)\)try\{let \{blob:)`),
		repl:     `else if(${1}.includes(${2}.type.toLowerCase())){if(${2}.size>20971520&&window.__mgyHandleOversizeUpload&&window.__mgyHandleOversizeUpload(${2},"video"))return;${3}`,
	},
	{
		name:     "upload_total_size_fn",
		sentinel: regexp.MustCompile(`,0\)>\(window\.__mgyUploadLimitBytes`),
		anchor:   `,0)>20971520}`,
		before:   220,
		after:    16,
		re:       regexp.MustCompile(`function ([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\)\{return ([a-zA-Z0-9_$]+)\.reduce\(\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)=>[a-zA-Z0-9_$]+\+([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+\),0\)>20971520\}`),
		repl:     `function ${1}(${2}){return ${3}.reduce((${4},${5})=>${4}+${6}(${5}),0)>(window.__mgyUploadLimitBytes?window.__mgyUploadLimitBytes():20971520)}`,
	},
	{
		name:     "upload_total_size_modal",
		sentinel: regexp.MustCompile(`kind:"total_size",maxBytes:\(window\.__mgyUploadLimitBytes`),
		anchor:   `{kind:"total_size",maxBytes:20971520})`,
		before:   120,
		after:    16,
		re:       regexp.MustCompile(`([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\)&&([a-zA-Z0-9_$]+)\(\{kind:"total_size",maxBytes:20971520\}\)`),
		repl:     `${1}(${2})&&${3}({kind:"total_size",maxBytes:(window.__mgyUploadLimitBytes?window.__mgyUploadLimitBytes():20971520)})`,
	},
}

func patchDesktopFileLimits(raw []byte) []byte {
	out := raw
	changed := false
	var missed []string
	for _, p := range desktopFileLimitPatches {
		if p.sentinel != nil && p.sentinel.Match(out) {
			continue
		}
		anchor := []byte(p.anchor)
		if p.replaceAll {
			next := replaceAnchoredRegex(out, anchor, p.re, []byte(p.repl), p.before, p.after)
			if len(next) == len(out) && bytes.Equal(next, out) {
				missed = append(missed, p.name+"(count=0)")
				continue
			}
			out = next
			changed = true
			continue
		}
		matches := findAnchoredSubmatchIndexes(out, anchor, p.re, p.before, p.after, 2)
		if len(matches) != 1 {
			missed = append(missed, p.name+"(count="+strconv.Itoa(len(matches))+")")
			continue
		}
		loc := matches[0]
		oldSnippet := out[loc[0]:loc[1]]
		if bytes.Count(out, oldSnippet) != 1 {
			missed = append(missed, p.name+"(ambiguous)")
			continue
		}
		expanded := p.re.Expand(nil, []byte(p.repl), out, loc)
		next := make([]byte, 0, len(out)-len(oldSnippet)+len(expanded))
		next = append(next, out[:loc[0]]...)
		next = append(next, expanded...)
		next = append(next, out[loc[1]:]...)
		out = next
		changed = true
	}
	if len(missed) > 0 {
		slog.Warn("[DesktopFileLimits] One or more bundle patches did not match cleanly",
			"missed_count", len(missed),
			"total_patches", len(desktopFileLimitPatches),
			"missed", strings.Join(missed, ", "),
		)
	}
	if !changed {
		return raw
	}
	return out
}
