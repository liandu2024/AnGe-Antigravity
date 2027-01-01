package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
)

const (
	DefaultCompletedTaskDismissMinutes = 30
	MinCompletedTaskDismissMinutes     = -1 // -1 means never auto-dismiss
	MaxCompletedTaskDismissMinutes     = 1440

	DefaultGlobalCornerRadius = 18
	MinGlobalCornerRadius     = 0
	MaxGlobalCornerRadius     = 32

	SendMessageShortcutEnter    = "enter"
	SendMessageShortcutModEnter = "modEnter"

	ConversationWidthCompact  = "40rem"
	ConversationWidthStandard = "48rem"
	ConversationWidthWide     = "60rem"
	ConversationWidthFull     = "100%"
)

// UIPrefs stores AnGe-Gravity cross-device UI preferences synced across Desktop, Web/PWA, iOS and Android.
type UIPrefs struct {
	Version                     int    `json:"version"`
	CompletedTaskDismissMinutes int    `json:"completedTaskDismissMinutes"`
	GlobalCornerRadius          int    `json:"globalCornerRadius"`
	SendMessageShortcut         string `json:"sendMessageShortcut"`
	ConversationWidth           string `json:"conversationWidth"`
	UpdatedAt                   int64  `json:"updatedAt"`
}

var (
	localUIPrefsMu    sync.RWMutex
	uiPrefsCacheByLoc = make(map[string]UIPrefs)
)

func defaultUIPrefs() UIPrefs {
	return UIPrefs{
		Version:                     1,
		CompletedTaskDismissMinutes: DefaultCompletedTaskDismissMinutes,
		GlobalCornerRadius:          DefaultGlobalCornerRadius,
		SendMessageShortcut:         "",
		UpdatedAt:                   0,
	}
}

func getUIPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "ui_prefs.json")
}

func validateCompletedTaskDismissMinutes(v int) error {
	if v < MinCompletedTaskDismissMinutes || v > MaxCompletedTaskDismissMinutes {
		return fmt.Errorf("completedTaskDismissMinutes must be between %d and %d", MinCompletedTaskDismissMinutes, MaxCompletedTaskDismissMinutes)
	}
	return nil
}

func validateGlobalCornerRadius(v int) error {
	if v < MinGlobalCornerRadius || v > MaxGlobalCornerRadius {
		return fmt.Errorf("globalCornerRadius must be between %d and %d", MinGlobalCornerRadius, MaxGlobalCornerRadius)
	}
	return nil
}

func normalizeSendMessageShortcut(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "enter":
		return SendMessageShortcutEnter, true
	case "modenter":
		return SendMessageShortcutModEnter, true
	default:
		return "", false
	}
}

func validateSendMessageShortcut(v string) (string, error) {
	norm, ok := normalizeSendMessageShortcut(v)
	if !ok {
		return "", fmt.Errorf("sendMessageShortcut must be %q or %q", SendMessageShortcutEnter, SendMessageShortcutModEnter)
	}
	return norm, nil
}

func normalizeConversationWidth(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "40rem", "2", "compact":
		return ConversationWidthCompact, true
	case "48rem", "1", "standard", "default":
		return ConversationWidthStandard, true
	case "60rem", "3", "wide":
		return ConversationWidthWide, true
	case "100%", "4", "full":
		return ConversationWidthFull, true
	default:
		return "", false
	}
}

func validateConversationWidth(v string) (string, error) {
	norm, ok := normalizeConversationWidth(v)
	if !ok {
		return "", fmt.Errorf("conversationWidth must be one of %q, %q, %q, %q", ConversationWidthCompact, ConversationWidthStandard, ConversationWidthWide, ConversationWidthFull)
	}
	return norm, nil
}

func clampUIPrefs(p UIPrefs) UIPrefs {
	if p.Version == 0 {
		p.Version = 1
	}
	if p.CompletedTaskDismissMinutes < MinCompletedTaskDismissMinutes {
		p.CompletedTaskDismissMinutes = MinCompletedTaskDismissMinutes
	} else if p.CompletedTaskDismissMinutes > MaxCompletedTaskDismissMinutes {
		p.CompletedTaskDismissMinutes = MaxCompletedTaskDismissMinutes
	}
	if p.GlobalCornerRadius < MinGlobalCornerRadius {
		p.GlobalCornerRadius = MinGlobalCornerRadius
	} else if p.GlobalCornerRadius > MaxGlobalCornerRadius {
		p.GlobalCornerRadius = MaxGlobalCornerRadius
	}
	if p.SendMessageShortcut != "" {
		if norm, ok := normalizeSendMessageShortcut(p.SendMessageShortcut); ok {
			p.SendMessageShortcut = norm
		} else {
			p.SendMessageShortcut = ""
		}
	}
	if p.ConversationWidth != "" {
		if norm, ok := normalizeConversationWidth(p.ConversationWidth); ok {
			p.ConversationWidth = norm
		} else {
			p.ConversationWidth = ""
		}
	}
	return p
}

func readUIPrefsAtLocked(filePath string) (UIPrefs, error) {
	if cached, ok := uiPrefsCacheByLoc[filePath]; ok {
		return cached, nil
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			def := defaultUIPrefs()
			uiPrefsCacheByLoc[filePath] = def
			return def, nil
		}
		return defaultUIPrefs(), fmt.Errorf("failed to read ui prefs: %w", err)
	}

	// Distinguish omitted fields from explicit 0 values by decoding into pointers.
	var raw struct {
		Version                     *int    `json:"version"`
		CompletedTaskDismissMinutes *int    `json:"completedTaskDismissMinutes"`
		GlobalCornerRadius          *int    `json:"globalCornerRadius"`
		SendMessageShortcut         *string `json:"sendMessageShortcut"`
		ConversationWidth           *string `json:"conversationWidth"`
		UpdatedAt                   *int64  `json:"updatedAt"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return defaultUIPrefs(), fmt.Errorf("failed to parse ui prefs: %w", err)
	}

	prefs := defaultUIPrefs()
	if raw.Version != nil && *raw.Version > 0 {
		prefs.Version = *raw.Version
	}
	if raw.CompletedTaskDismissMinutes != nil {
		prefs.CompletedTaskDismissMinutes = *raw.CompletedTaskDismissMinutes
	}
	if raw.GlobalCornerRadius != nil {
		prefs.GlobalCornerRadius = *raw.GlobalCornerRadius
	}
	if raw.SendMessageShortcut != nil {
		prefs.SendMessageShortcut = *raw.SendMessageShortcut
	}
	if raw.ConversationWidth != nil {
		prefs.ConversationWidth = *raw.ConversationWidth
	}
	if raw.UpdatedAt != nil {
		prefs.UpdatedAt = *raw.UpdatedAt
	}
	prefs = clampUIPrefs(prefs)
	uiPrefsCacheByLoc[filePath] = prefs
	return prefs, nil
}

func writeUIPrefsAtLocked(filePath string, prefs UIPrefs) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create data directory: %w", err)
	}
	prefs = clampUIPrefs(prefs)
	buf, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode ui prefs: %w", err)
	}
	tmpFile := fmt.Sprintf("%s.tmp.%d", filePath, time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, buf, 0o600); err != nil {
		return fmt.Errorf("failed to write temp ui prefs file: %w", err)
	}
	if err := os.Rename(tmpFile, filePath); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to replace ui prefs file: %w", err)
	}
	uiPrefsCacheByLoc[filePath] = prefs
	return nil
}

func resetUIPrefsCache() {
	localUIPrefsMu.Lock()
	uiPrefsCacheByLoc = make(map[string]UIPrefs)
	localUIPrefsMu.Unlock()
}

func loadUIPrefsAt(filePath string) (UIPrefs, error) {
	localUIPrefsMu.RLock()
	if cached, ok := uiPrefsCacheByLoc[filePath]; ok {
		localUIPrefsMu.RUnlock()
		return cached, nil
	}
	localUIPrefsMu.RUnlock()

	localUIPrefsMu.Lock()
	defer localUIPrefsMu.Unlock()
	return readUIPrefsAtLocked(filePath)
}

// loadUIPrefs returns the persisted AnGe-Gravity UI preferences or defaults.
func loadUIPrefs() (UIPrefs, error) {
	return loadUIPrefsAt(getUIPrefsFilePath())
}

// GetActiveUIPrefs returns the persisted AnGe-Gravity UI preferences (such as GlobalCornerRadius),
// falling back to defaults if unavailable.
func GetActiveUIPrefs() UIPrefs {
	prefs, err := loadUIPrefs()
	if err != nil {
		return defaultUIPrefs()
	}
	return prefs
}

// currentUIPrefsUpdatedAt returns the latest UI prefs update timestamp in Unix ms for /gateway/events sync frames.
func currentUIPrefsUpdatedAt() int64 {
	prefs, err := loadUIPrefs()
	if err != nil {
		return 0
	}
	return prefs.UpdatedAt
}

func updateUIPrefsAt(filePath string, dismissMinutes *int, cornerRadius *int, sendMessageShortcut *string, conversationWidth *string) (UIPrefs, bool, error) {
	if dismissMinutes != nil {
		if err := validateCompletedTaskDismissMinutes(*dismissMinutes); err != nil {
			return UIPrefs{}, false, err
		}
	}
	if cornerRadius != nil {
		if err := validateGlobalCornerRadius(*cornerRadius); err != nil {
			return UIPrefs{}, false, err
		}
	}
	var normShortcut string
	if sendMessageShortcut != nil {
		var err error
		normShortcut, err = validateSendMessageShortcut(*sendMessageShortcut)
		if err != nil {
			return UIPrefs{}, false, err
		}
	}
	var normWidth string
	if conversationWidth != nil {
		var err error
		normWidth, err = validateConversationWidth(*conversationWidth)
		if err != nil {
			return UIPrefs{}, false, err
		}
	}

	localUIPrefsMu.Lock()
	defer localUIPrefsMu.Unlock()

	cur, err := readUIPrefsAtLocked(filePath)
	if err != nil {
		// Recover from a corrupted file by falling back to defaults before saving the valid update.
		cur = defaultUIPrefs()
	}

	next := cur
	changed := false
	if dismissMinutes != nil && *dismissMinutes != cur.CompletedTaskDismissMinutes {
		next.CompletedTaskDismissMinutes = *dismissMinutes
		changed = true
	}
	if cornerRadius != nil && *cornerRadius != cur.GlobalCornerRadius {
		next.GlobalCornerRadius = *cornerRadius
		changed = true
	}
	if sendMessageShortcut != nil && normShortcut != cur.SendMessageShortcut {
		next.SendMessageShortcut = normShortcut
		changed = true
	}
	if conversationWidth != nil && normWidth != cur.ConversationWidth {
		next.ConversationWidth = normWidth
		changed = true
	}
	if !changed && cur.UpdatedAt > 0 {
		return cur, false, nil
	}

	nowMs := time.Now().UnixMilli()
	if nowMs <= cur.UpdatedAt {
		nowMs = cur.UpdatedAt + 1
	}
	next.Version = 1
	next.UpdatedAt = nowMs
	if err := writeUIPrefsAtLocked(filePath, next); err != nil {
		return UIPrefs{}, false, err
	}
	return next, true, nil
}

// updateUIPrefs applies partial updates to persisted AnGe-Gravity UI preferences.
func updateUIPrefs(dismissMinutes *int, cornerRadius *int, sendMessageShortcut *string, conversationWidth *string) (UIPrefs, bool, error) {
	return updateUIPrefsAt(getUIPrefsFilePath(), dismissMinutes, cornerRadius, sendMessageShortcut, conversationWidth)
}

func resetUIPrefsAt(filePath string) (UIPrefs, error) {
	localUIPrefsMu.Lock()
	defer localUIPrefsMu.Unlock()

	cur, _ := readUIPrefsAtLocked(filePath)
	nowMs := time.Now().UnixMilli()
	if nowMs <= cur.UpdatedAt {
		nowMs = cur.UpdatedAt + 1
	}
	next := defaultUIPrefs()
	next.UpdatedAt = nowMs
	if err := writeUIPrefsAtLocked(filePath, next); err != nil {
		return UIPrefs{}, err
	}
	return next, nil
}

// resetUIPrefs restores default AnGe-Gravity UI preferences and removes any custom override file.
func resetUIPrefs() (UIPrefs, error) {
	return resetUIPrefsAt(getUIPrefsFilePath())
}

// HandleUIPrefs handles GET, PUT/POST, and DELETE /gateway/ui-prefs.
func (p *Proxy) HandleUIPrefs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var pr *auth.Principal
	if p != nil {
		var okPr bool
		pr, okPr = p.resolveLivePrincipal(r)
		if !okPr {
			writePolicyUnauthorized(w, "登录态已失效或账号已停用")
			return
		}
	}
	filePath := userScopedDataPath(pr, "ui_prefs.json")
	switch r.Method {
	case http.MethodGet:
		prefs, err := loadUIPrefsAt(filePath)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, prefs)

	case http.MethodPut, http.MethodPost:
		var req struct {
			CompletedTaskDismissMinutes *int    `json:"completedTaskDismissMinutes"`
			GlobalCornerRadius          *int    `json:"globalCornerRadius"`
			SendMessageShortcut         *string `json:"sendMessageShortcut"`
			ConversationWidth           *string `json:"conversationWidth"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		if req.CompletedTaskDismissMinutes == nil && req.GlobalCornerRadius == nil && req.SendMessageShortcut == nil && req.ConversationWidth == nil {
			prefs, err := loadUIPrefsAt(filePath)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeWorkflowTemplatesJSON(w, http.StatusOK, prefs)
			return
		}
		prefs, changed, err := updateUIPrefsAt(filePath, req.CompletedTaskDismissMinutes, req.GlobalCornerRadius, req.SendMessageShortcut, req.ConversationWidth)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if changed && p != nil {
			p.events.notifyChanged()
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, prefs)

	case http.MethodDelete:
		prefs, err := resetUIPrefsAt(filePath)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if p != nil {
			p.events.notifyChanged()
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, prefs)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// sidecarGlobalRadiusScript returns an inline script injected into proxied sidecar HTML documents
// (such as Swarm Board iframe) so every card, frame, button, and input inside sidecar panes
// follows the user's synced AnGe-Gravity globalCornerRadius preference in real time.
func sidecarGlobalRadiusScript() string {
	return `<script>(function(){` +
		`if(window.__MGY_SIDECAR_RADIUS__)return;window.__MGY_SIDECAR_RADIUS__=true;` +
		`var KEY="mgy_ui_prefs_v1";var DEF=18;var rawFetch=typeof window.fetch==="function"?window.fetch.bind(window):null;` +
		`function clampR(v){var n=parseInt(v,10);if(isNaN(n))return DEF;return Math.max(0,Math.min(32,n));}` +
		`function ensureStyle(){` +
		`var el=document.getElementById("mgy-sidecar-global-radius-style");if(el)return el;` +
		`el=document.createElement("style");el.id="mgy-sidecar-global-radius-style";` +
		`el.textContent=` +
		`":root{--r-sm:var(--agy-radius-micro,8px)!important;--r-md:var(--agy-radius-field,18px)!important;--r-lg:var(--agy-radius-card,19px)!important;` +
		`--radius-xs:var(--agy-radius-micro,8px)!important;--radius-sm:var(--agy-radius-micro,8px)!important;--radius-md:var(--agy-radius-field,18px)!important;` +
		`--radius-lg:var(--agy-radius-card,19px)!important;--radius-xl:var(--agy-radius-card,19px)!important;--radius-2xl:var(--agy-radius-panel,21px)!important;--radius-3xl:var(--agy-radius-panel,21px)!important;--radius:var(--agy-radius-field,18px)!important;}"+` +
		`".pane .o2-reel,.pane .o2-goal,.pane .o2-run,.pane .hv-view.zoomed,.pane .hv-card,.gif-modal-card,.modal,.dialog{border-radius:var(--agy-radius-panel,21px)!important;}"+` +
		`".pane .o2-th,.pane .o2-card,.pane .o2-prog,.pane .o2-lead,.pane .o2-mrow.bees,.pane .o2-stall,.pane .o2-ask,.pane .hv-row,.o2-tvstage,.shot-wrap,.shot-frame,.shot-card,.card,.panel,.thread,.thread-card,.post,.member-card,.feed-item,.overview-card,.hero-card,.goal-card,.timeline-card,.popover,.dropdown,.replay-caption,.raw,.toast,.feed .msg:not(.msg-system){border-radius:var(--agy-radius-card,19px)!important;}"+` +
		`".ov-label,.thread-head,.card-head{border-radius:var(--agy-radius-card,19px) var(--agy-radius-card,19px) 0 0!important;}"+` +
		`".ov-frame,.ov-plain,.thread-foot,.card-foot{border-radius:0 0 var(--agy-radius-card,19px) var(--agy-radius-card,19px)!important;}"+` +
		`".ov-label.hidden + .ov-frame,.ov-label.hidden ~ .ov-plain{border-radius:var(--agy-radius-card,19px)!important;}"+` +
		`".pane .o2-rstage,.pane .o2-rstage img,.ov-frame img,.ov-plain img,.shot-wrap img,.shot-frame img,.shot-card img,.gif-modal-img,.o2-tvimg,.pane .o2-thh,.pane .o2-btn,.pane .o2-more,.pane.embedded .b,.pane .o2-m,.pane .o2-tile,.pane .o2-tile.lg,.pane .o2-mav.bee,.msg-av.bee,.pane .o2-msearch,.pane .o2-mret,.pane .o2-onb-i,.pane .o2-rtag,.pane .o2-rexp,.o2-tvx,.o2-tvnav,.ov-sys,.ov-notice,.msg.target{border-radius:var(--agy-radius-field,18px)!important;}"+` +
		`"button:not(.dot):not([class*='dot']):not(.o2-st):not(.o2-thd):not(.o2-rundot):not(.o2-rknob):not(.o2-rthumb):not([role='switch']):not(.rounded-full),select,input:not([type='range']):not([type='checkbox']):not([type='radio']),textarea,.chip,.tag,.pill-btn,.icon-btn,.ghost-btn,.seg,.seg-btn,.tab-pill{border-radius:var(--agy-radius-field,18px)!important;}"+` +
		`".tab-badge,.badge,.ov-phase,.msg-channel,.o2-tvth,.o2-tvth span,.pane .hv-key i.hv-sw,code,kbd,.code-chip,.count-badge{border-radius:var(--agy-radius-micro,8px)!important;}"+` +
		`"[class*='rounded-']:not(.rounded-full):not([class*='rounded-full']){border-radius:var(--agy-radius-card,19px)!important;}";` +
		`(document.head||document.documentElement).appendChild(el);return el;` +
		`}` +
		`function applyR(raw){` +
		`var r=clampR(raw);` +
		`var field=r===0?0:r,card=r===0?0:r+1,panel=r===0?0:r+3,micro=r===0?0:Math.min(8,Math.max(4,Math.round(r*0.45)));` +
		`var root=document.documentElement;if(!root)return;` +
		`var s=root.style;` +
		`s.setProperty("--agy-radius-base",r+"px");` +
		`s.setProperty("--agy-radius-field",field+"px");` +
		`s.setProperty("--agy-radius-card",card+"px");` +
		`s.setProperty("--agy-radius-panel",panel+"px");` +
		`s.setProperty("--agy-radius-micro",micro+"px");` +
		`s.setProperty("--r-sm",micro+"px");` +
		`s.setProperty("--r-md",field+"px");` +
		`s.setProperty("--r-lg",card+"px");` +
		`s.setProperty("--radius-xs",micro+"px");` +
		`s.setProperty("--radius-sm",micro+"px");` +
		`s.setProperty("--radius-md",field+"px");` +
		`s.setProperty("--radius-lg",card+"px");` +
		`s.setProperty("--radius-xl",card+"px");` +
		`s.setProperty("--radius-2xl",panel+"px");` +
		`s.setProperty("--radius-3xl",panel+"px");` +
		`s.setProperty("--radius",field+"px");` +
		`ensureStyle();` +
		`}` +
		`function readLocal(){try{var raw=localStorage.getItem(KEY);if(raw){var o=JSON.parse(raw);if(o&&typeof o.globalCornerRadius==="number")return o.globalCornerRadius;}}catch(_){}return DEF;}` +
		`function fetchRemote(){try{var fn=rawFetch||window.fetch;if(typeof fn!=="function")return;fn("/gateway/ui-prefs",{cache:"no-store",credentials:"same-origin"}).then(function(r){return r&&r.ok?r.json():null;}).then(function(d){if(d&&typeof d.globalCornerRadius==="number")applyR(d.globalCornerRadius);}).catch(function(){});}catch(_){}}` +
		`applyR(readLocal());` +
		`if(document.readyState==="loading"){document.addEventListener("DOMContentLoaded",function(){ensureStyle();applyR(readLocal());},{once:true});}` +
		`fetchRemote();` +
		`window.addEventListener("storage",function(e){if(e&&e.key===KEY)applyR(readLocal());});` +
		`window.addEventListener("message",function(e){try{var d=e&&e.data;if(d&&d.type==="mgy:ui-prefs"&&typeof d.globalCornerRadius==="number"){applyR(d.globalCornerRadius);}}catch(_){}});` +
		`document.addEventListener("visibilitychange",function(){if(!document.hidden)fetchRemote();});` +
		`})();</script>`
}
