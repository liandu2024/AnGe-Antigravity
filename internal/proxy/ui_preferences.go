package proxy

import (
	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// UIPreferences stores cross-device roaming UI & display preferences persisted on the Gateway.
// Intentionally excludes device-specific preferences (font size scale, light/dark appearance,
// lock-screen privacy, browser audio/notification permissions, voice mode, pairing credentials).
type UIPreferences struct {
	ShowToolDetails            bool   `json:"showToolDetails"`
	ShowRunningTasksExpanded   bool   `json:"showRunningTasksExpanded"`
	ShowAlwaysContextMeter     bool   `json:"showAlwaysContextMeter"`
	NewChatLaunchpadEnabled    bool   `json:"newChatLaunchpadEnabled"`
	WeeklyPaceCursor           bool   `json:"weeklyPaceCursor"`
	ModelPickerQuotaEnabled    bool   `json:"modelPickerQuotaEnabled"`
	ModelPickerQuotaWindow     string `json:"modelPickerQuotaWindow"` // "5h" | "weekly"
	ShowInputBarPermissionChip bool   `json:"showInputBarPermissionChip"`
	ConfirmBeforeStop          bool   `json:"confirmBeforeStop"`
	GroupByWorkspace           bool   `json:"groupByWorkspace"`

	SelectedQuotaBucket string `json:"selectedQuotaBucket"` // "auto" | "gemini_5h" | "gemini_weekly" | "claude_5h" | "claude_weekly"
	CockpitEmailMasked  bool   `json:"cockpitEmailMasked"`

	ShareCardSkinID string `json:"shareCardSkinId"` // "auto" | "default-dark" | "default-light" | "solarized-light" | "nord" | "tokyo-night" | "catppuccin-dark" | "everforest-dark"
	AppLanguage     string `json:"appLanguage"`     // "system" | "zh-CN" | "zh-Hant" | "en" | "ja" | "tr"
	AppTheme        string `json:"appTheme"`        // "system" | "light" | "dark"

	UpdatedAtMs int64 `json:"updatedAtMs"`
}

// UIPreferencesPatch supports safe partial updates across heterogeneous clients.
type UIPreferencesPatch struct {
	ShowToolDetails            *bool   `json:"showToolDetails,omitempty"`
	ShowRunningTasksExpanded   *bool   `json:"showRunningTasksExpanded,omitempty"`
	ShowAlwaysContextMeter     *bool   `json:"showAlwaysContextMeter,omitempty"`
	NewChatLaunchpadEnabled    *bool   `json:"newChatLaunchpadEnabled,omitempty"`
	WeeklyPaceCursor           *bool   `json:"weeklyPaceCursor,omitempty"`
	ModelPickerQuotaEnabled    *bool   `json:"modelPickerQuotaEnabled,omitempty"`
	ModelPickerQuotaWindow     *string `json:"modelPickerQuotaWindow,omitempty"`
	ShowInputBarPermissionChip *bool   `json:"showInputBarPermissionChip,omitempty"`
	ConfirmBeforeStop          *bool   `json:"confirmBeforeStop,omitempty"`
	GroupByWorkspace           *bool   `json:"groupByWorkspace,omitempty"`

	SelectedQuotaBucket *string `json:"selectedQuotaBucket,omitempty"`
	CockpitEmailMasked  *bool   `json:"cockpitEmailMasked,omitempty"`

	ShareCardSkinID *string `json:"shareCardSkinId,omitempty"`
	AppLanguage     *string `json:"appLanguage,omitempty"`
	AppTheme        *string `json:"appTheme,omitempty"`

	IfUnsetOnly bool `json:"ifUnsetOnly,omitempty"`
}

func defaultUIPreferences() UIPreferences {
	return UIPreferences{
		ShowToolDetails:            true,
		ShowRunningTasksExpanded:   true,
		ShowAlwaysContextMeter:     true,
		NewChatLaunchpadEnabled:    true,
		WeeklyPaceCursor:           true,
		ModelPickerQuotaEnabled:    true,
		ModelPickerQuotaWindow:     "5h",
		ShowInputBarPermissionChip: false,
		ConfirmBeforeStop:          false,
		GroupByWorkspace:           true,
		SelectedQuotaBucket:        "gemini_5h",
		CockpitEmailMasked:         false,
		ShareCardSkinID:            "auto",
		AppLanguage:                "system",
		AppTheme:                   "system",
		UpdatedAtMs:                0,
	}
}

var (
	uiPrefsMu         sync.Mutex
	uiPrefsStatesByPt = make(map[string]UIPreferences)
)

func uiPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "ui_preferences.json")
}

func normalizeQuotaWindow(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "weekly":
		return "weekly"
	default:
		return "5h"
	}
}

func normalizeQuotaBucket(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "auto", "gemini_5h", "gemini_weekly", "claude_5h", "claude_weekly":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return "gemini_5h"
	}
}

func normalizeShareCardSkin(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "auto", "default-dark", "default-light", "solarized-light", "nord", "tokyo-night", "catppuccin-dark", "everforest-dark":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return "auto"
	}
}

func normalizeAppLanguage(v string) string {
	raw := strings.TrimSpace(v)
	low := strings.ToLower(strings.ReplaceAll(raw, "_", "-"))
	switch {
	case low == "" || low == "system":
		return "system"
	case low == "zh-hant" || strings.HasPrefix(low, "zh-hant-") || low == "zh-tw" || low == "zh-hk" || low == "zh-mo":
		return "zh-Hant"
	case low == "zh" || low == "zh-cn" || strings.HasPrefix(low, "zh-hans"):
		return "zh-CN"
	case low == "en" || strings.HasPrefix(low, "en-"):
		return "en"
	case low == "ja" || strings.HasPrefix(low, "ja-"):
		return "ja"
	case low == "tr" || strings.HasPrefix(low, "tr-"):
		return "tr"
	default:
		return "system"
	}
}

func normalizeAppTheme(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "dark", "nord":
		return "dark"
	case "light":
		return "light"
	default:
		return "system"
	}
}

func loadUIPreferencesAtLocked(wantPath string) UIPreferences {
	if cached, ok := uiPrefsStatesByPt[wantPath]; ok {
		return cached
	}
	state := defaultUIPreferences()
	data, err := os.ReadFile(wantPath)
	if err == nil {
		var disk UIPreferencesPatch
		if json.Unmarshal(data, &disk) == nil {
			applyPatchToUIPrefs(&state, disk)
			var meta struct {
				UpdatedAtMs int64 `json:"updatedAtMs"`
			}
			if json.Unmarshal(data, &meta) == nil && meta.UpdatedAtMs > 0 {
				state.UpdatedAtMs = meta.UpdatedAtMs
			}
		}
	}
	uiPrefsStatesByPt[wantPath] = state
	return state
}

func applyPatchToUIPrefs(dst *UIPreferences, patch UIPreferencesPatch) {
	if patch.ShowToolDetails != nil {
		dst.ShowToolDetails = *patch.ShowToolDetails
	}
	if patch.ShowRunningTasksExpanded != nil {
		dst.ShowRunningTasksExpanded = *patch.ShowRunningTasksExpanded
	}
	if patch.ShowAlwaysContextMeter != nil {
		dst.ShowAlwaysContextMeter = *patch.ShowAlwaysContextMeter
	}
	if patch.NewChatLaunchpadEnabled != nil {
		dst.NewChatLaunchpadEnabled = *patch.NewChatLaunchpadEnabled
	}
	if patch.WeeklyPaceCursor != nil {
		dst.WeeklyPaceCursor = *patch.WeeklyPaceCursor
	}
	if patch.ModelPickerQuotaEnabled != nil {
		dst.ModelPickerQuotaEnabled = *patch.ModelPickerQuotaEnabled
	}
	if patch.ModelPickerQuotaWindow != nil {
		dst.ModelPickerQuotaWindow = normalizeQuotaWindow(*patch.ModelPickerQuotaWindow)
	}
	if patch.ShowInputBarPermissionChip != nil {
		dst.ShowInputBarPermissionChip = *patch.ShowInputBarPermissionChip
	}
	if patch.ConfirmBeforeStop != nil {
		dst.ConfirmBeforeStop = *patch.ConfirmBeforeStop
	}
	if patch.GroupByWorkspace != nil {
		dst.GroupByWorkspace = *patch.GroupByWorkspace
	}
	if patch.SelectedQuotaBucket != nil {
		dst.SelectedQuotaBucket = normalizeQuotaBucket(*patch.SelectedQuotaBucket)
	}
	if patch.CockpitEmailMasked != nil {
		dst.CockpitEmailMasked = *patch.CockpitEmailMasked
	}
	if patch.ShareCardSkinID != nil {
		dst.ShareCardSkinID = normalizeShareCardSkin(*patch.ShareCardSkinID)
	}
	if patch.AppLanguage != nil {
		dst.AppLanguage = normalizeAppLanguage(*patch.AppLanguage)
	}
	if patch.AppTheme != nil {
		dst.AppTheme = normalizeAppTheme(*patch.AppTheme)
	}
}

func saveUIPrefsAtLocked(targetPath string, state UIPreferences) error {
	if targetPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := targetPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, targetPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	uiPrefsStatesByPt[targetPath] = state
	return nil
}

// GetActiveUIPreferences returns the current roaming UI preferences snapshot.
func GetActiveUIPreferences() UIPreferences {
	return getUIPreferencesAt(uiPrefsFilePath())
}

func getUIPreferencesAt(filePath string) UIPreferences {
	uiPrefsMu.Lock()
	defer uiPrefsMu.Unlock()
	return loadUIPreferencesAtLocked(filePath)
}

// ResetUIPreferencesCache reloads ui_preferences.json on next access (used in tests).
func ResetUIPreferencesCache() {
	uiPrefsMu.Lock()
	uiPrefsStatesByPt = make(map[string]UIPreferences)
	uiPrefsMu.Unlock()
}

// ApplyUIPreferencesPatch merges partial updates into ~/.multigravity/ui_preferences.json.
func (p *Proxy) ApplyUIPreferencesPatch(patch UIPreferencesPatch) (UIPreferences, bool, error) {
	return p.applyUIPreferencesPatchAt(uiPrefsFilePath(), patch)
}

func (p *Proxy) applyUIPreferencesPatchAt(filePath string, patch UIPreferencesPatch) (UIPreferences, bool, error) {
	uiPrefsMu.Lock()
	cur := loadUIPreferencesAtLocked(filePath)

	if patch.IfUnsetOnly && cur.UpdatedAtMs > 0 {
		uiPrefsMu.Unlock()
		return cur, false, nil
	}

	before := cur
	applyPatchToUIPrefs(&cur, patch)
	changed := cur != before || cur.UpdatedAtMs == 0

	if changed {
		nowMs := time.Now().UnixMilli()
		if nowMs <= cur.UpdatedAtMs {
			nowMs = cur.UpdatedAtMs + 1
		}
		cur.UpdatedAtMs = nowMs
		if err := saveUIPrefsAtLocked(filePath, cur); err != nil {
			uiPrefsMu.Unlock()
			return UIPreferences{}, false, err
		}
	}

	out := cur
	uiPrefsMu.Unlock()

	if changed && p != nil {
		if before.AppLanguage != out.AppLanguage && filePath == uiPrefsFilePath() {
			p.clearTitleTranslateBackoff()
		}
		p.events.NotifyUIPreferencesChanged()
		p.events.requestCheck()
	}
	return out, changed, nil
}

// HandleUIPreferences serves GET and POST /gateway/ui-preferences.
func (p *Proxy) HandleUIPreferences(w http.ResponseWriter, r *http.Request) {
	var pr *auth.Principal
	if p != nil {
		var okPr bool
		pr, okPr = p.resolveLivePrincipal(r)
		if !okPr {
			writePolicyUnauthorized(w, "登录态已失效或账号已停用")
			return
		}
	}
	filePath := userScopedDataPath(pr, "ui_preferences.json")
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, getUIPreferencesAt(filePath))
	case http.MethodPost:
		var patch UIPreferencesPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		updated, _, err := p.applyUIPreferencesPatchAt(filePath, patch)
		if err != nil {
			writeJSONError(w, "failed to persist ui preferences: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONOK(w, updated)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
