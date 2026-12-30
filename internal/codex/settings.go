package codex

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

const (
	maxCodexSettingsBodyBytes = 512 * 1024
	maxAgentsMDBytes          = 128 * 1024
	maxConfigTOMLBytes        = 2 * 1024 * 1024
	maxSkillPreviewBytes      = 4096
)

var (
	ErrInvalidCodexSettings = errors.New("invalid_codex_settings")
	ErrSymlinkedConfig      = errors.New("refusing_symlinked_codex_file")
)

// CodexDesktopSettings represents non-sensitive desktop/workbench behavior settings under `[desktop]`.
type CodexDesktopSettings struct {
	FollowUpQueueMode                    string `json:"followUpQueueMode"`
	ConversationDetailMode               string `json:"conversationDetailMode"`
	PreventSleepWhileRunning             bool   `json:"preventSleepWhileRunning"`
	ShowContextWindowUsage               bool   `json:"showContextWindowUsage"`
	ComposerPlainTextMode                bool   `json:"composerPlainTextMode"`
	KeepRemoteControlAwakeWhilePluggedIn bool   `json:"keepRemoteControlAwakeWhilePluggedIn"`
	AmbientSuggestionsEnabled            bool   `json:"ambientSuggestionsEnabled"`
}

// CodexGeneralSettings represents non-sensitive model, reasoning, search, and desktop preferences.
type CodexGeneralSettings struct {
	Model                 string               `json:"model"`
	ModelReasoningEffort  string               `json:"modelReasoningEffort"`
	ModelVerbosity        string               `json:"modelVerbosity"`
	ModelReasoningSummary string               `json:"modelReasoningSummary"`
	WebSearch             string               `json:"webSearch"`
	Desktop               CodexDesktopSettings `json:"desktop"`
}

// CodexTrustedProject represents a `[projects."<path>"]` trust entry.
type CodexTrustedProject struct {
	Path       string `json:"path"`
	TrustLevel string `json:"trustLevel"`
}

// CodexPermissionsSettings represents approval policy, sandbox mode, and project trust levels.
type CodexPermissionsSettings struct {
	ApprovalPolicy  string                `json:"approvalPolicy"`
	SandboxMode     string                `json:"sandboxMode"`
	TrustedProjects []CodexTrustedProject `json:"trustedProjects"`
}

// CodexMemorySettings represents `[features]`, `[memories]`, `[agents]` concurrency/depth, and `~/.codex/AGENTS.md`.
type CodexMemorySettings struct {
	FeaturesMemories     bool   `json:"featuresMemories"`
	GenerateMemories     bool   `json:"generateMemories"`
	UseMemories          bool   `json:"useMemories"`
	FeaturesMultiAgent   bool   `json:"featuresMultiAgent"`
	MaxConcurrentThreads int    `json:"maxConcurrentThreads"`
	MaxDepth             int    `json:"maxDepth"`
	AgentsMD             string `json:"agentsMd"`
	AgentsMDTruncated    bool   `json:"agentsMdTruncated,omitempty"`
}

// CodexMCPServerSummary exposes ONLY sanitized, secret-free MCP server metadata.
type CodexMCPServerSummary struct {
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Transport string `json:"transport"`
	Summary   string `json:"summary"`
}

// CodexPluginSummary exposes `[plugins.<id>]` status without credentials.
type CodexPluginSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Marketplace string `json:"marketplace,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// CodexSkillSummary represents a read-only local skill discovered under `~/.codex/skills`.
type CodexSkillSummary struct {
	Name        string `json:"name"`
	Dir         string `json:"dir"`
	Scope       string `json:"scope,omitempty"`
	Description string `json:"description,omitempty"`
}

// CodexExtensionsSettings groups sanitized MCP servers, plugins, and read-only local skills.
type CodexExtensionsSettings struct {
	MCPServers []CodexMCPServerSummary `json:"mcpServers"`
	Plugins    []CodexPluginSummary    `json:"plugins"`
	Skills     []CodexSkillSummary     `json:"skills"`
}

// CodexSettingsSnapshot is returned by `GET /gateway/codex/settings` and `PATCH /gateway/codex/settings`.
type CodexSettingsSnapshot struct {
	OK           bool                     `json:"ok,omitempty"`
	General      CodexGeneralSettings     `json:"general"`
	Permissions  CodexPermissionsSettings `json:"permissions"`
	Memory       CodexMemorySettings      `json:"memory"`
	Extensions   CodexExtensionsSettings  `json:"extensions"`
	ConfigPath   string                   `json:"configPath"`
	AgentsMDPath string                   `json:"agentsMdPath"`
	UpdatedAtMs  int64                    `json:"updatedAtMs"`
}

// CodexDesktopSettingsPatch holds optional pointer fields for `[desktop]`.
type CodexDesktopSettingsPatch struct {
	FollowUpQueueMode                    *string `json:"followUpQueueMode,omitempty"`
	ConversationDetailMode               *string `json:"conversationDetailMode,omitempty"`
	PreventSleepWhileRunning             *bool   `json:"preventSleepWhileRunning,omitempty"`
	ShowContextWindowUsage               *bool   `json:"showContextWindowUsage,omitempty"`
	ComposerPlainTextMode                *bool   `json:"composerPlainTextMode,omitempty"`
	KeepRemoteControlAwakeWhilePluggedIn *bool   `json:"keepRemoteControlAwakeWhilePluggedIn,omitempty"`
	AmbientSuggestionsEnabled            *bool   `json:"ambientSuggestionsEnabled,omitempty"`
}

// CodexGeneralSettingsPatch holds optional pointer fields for `general`.
type CodexGeneralSettingsPatch struct {
	Model                 *string                    `json:"model,omitempty"`
	ModelReasoningEffort  *string                    `json:"modelReasoningEffort,omitempty"`
	ModelVerbosity        *string                    `json:"modelVerbosity,omitempty"`
	ModelReasoningSummary *string                    `json:"modelReasoningSummary,omitempty"`
	WebSearch             *string                    `json:"webSearch,omitempty"`
	Desktop               *CodexDesktopSettingsPatch `json:"desktop,omitempty"`
}

// CodexProjectTrustPatch updates or removes `[projects."<path>"] trust_level`.
type CodexProjectTrustPatch struct {
	Path       string `json:"path"`
	TrustLevel string `json:"trustLevel"` // "trusted", "untrusted", or "remove"
}

// CodexPermissionsSettingsPatch holds optional pointer fields for `permissions`.
type CodexPermissionsSettingsPatch struct {
	ApprovalPolicy *string                  `json:"approvalPolicy,omitempty"`
	SandboxMode    *string                  `json:"sandboxMode,omitempty"`
	ProjectTrust   []CodexProjectTrustPatch `json:"projectTrust,omitempty"`
}

// CodexMemorySettingsPatch holds optional pointer fields for `memory`.
type CodexMemorySettingsPatch struct {
	FeaturesMemories     *bool   `json:"featuresMemories,omitempty"`
	GenerateMemories     *bool   `json:"generateMemories,omitempty"`
	UseMemories          *bool   `json:"useMemories,omitempty"`
	FeaturesMultiAgent   *bool   `json:"featuresMultiAgent,omitempty"`
	MaxConcurrentThreads *int    `json:"maxConcurrentThreads,omitempty"`
	MaxDepth             *int    `json:"maxDepth,omitempty"`
	AgentsMD             *string `json:"agentsMd,omitempty"`
}

// CodexExtensionsSettingsPatch toggles existing plugins or MCP servers by name/id (whitelist boolean only).
type CodexExtensionsSettingsPatch struct {
	PluginEnabled    map[string]bool `json:"pluginEnabled,omitempty"`
	MCPServerEnabled map[string]bool `json:"mcpServerEnabled,omitempty"`
}

// CodexSettingsPatch is the whitelist-only payload accepted by `PATCH /gateway/codex/settings`.
type CodexSettingsPatch struct {
	General     *CodexGeneralSettingsPatch     `json:"general,omitempty"`
	Permissions *CodexPermissionsSettingsPatch `json:"permissions,omitempty"`
	Memory      *CodexMemorySettingsPatch      `json:"memory,omitempty"`
	Extensions  *CodexExtensionsSettingsPatch  `json:"extensions,omitempty"`
}

func (h *Handler) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		snap, err := h.svc.GetCodexSettings()
		if err != nil {
			if errors.Is(err, ErrSymlinkedConfig) {
				writeCodexError(w, http.StatusForbidden, ErrSymlinkedConfig.Error(), err.Error())
				return
			}
			writeCodexError(w, http.StatusInternalServerError, "codex_settings_read_failed", err.Error())
			return
		}
		writeCodexJSON(w, http.StatusOK, snap)

	case http.MethodPatch:
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权修改 Codex 配置")
			return
		}
		rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxCodexSettingsBodyBytes+1))
		if err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "读取请求体失败")
			return
		}
		if len(rawBody) > maxCodexSettingsBodyBytes {
			writeCodexError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "配置请求体超出大小限制")
			return
		}
		var patch CodexSettingsPatch
		dec := json.NewDecoder(bytes.NewReader(rawBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&patch); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求包含未知或无效的配置字段: "+err.Error())
			return
		}
		snap, err := h.svc.UpdateCodexSettings(patch)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidCodexSettings):
				writeCodexError(w, http.StatusBadRequest, ErrInvalidCodexSettings.Error(), err.Error())
			case errors.Is(err, ErrSymlinkedConfig):
				writeCodexError(w, http.StatusForbidden, ErrSymlinkedConfig.Error(), err.Error())
			default:
				writeCodexError(w, http.StatusInternalServerError, "codex_settings_write_failed", err.Error())
			}
			return
		}
		snap.OK = true
		writeCodexJSON(w, http.StatusOK, snap)

	default:
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
	}
}

var settingsFileMu syncMutexMap

type syncMutexMap struct {
	mu syncSettingsLock
}

type syncSettingsLock struct {
	ch chan struct{}
}

func (l *syncSettingsLock) Lock() {
	if l.ch == nil {
		return
	}
	l.ch <- struct{}{}
}

func (l *syncSettingsLock) Unlock() {
	if l.ch == nil {
		return
	}
	<-l.ch
}

func init() {
	settingsFileMu.mu.ch = make(chan struct{}, 1)
}

// GetCodexSettings reads non-sensitive whitelist settings from `<codexHome>/config.toml`,
// `<codexHome>/AGENTS.md` (<= 128 KiB), and `<codexHome>/skills` (read-only).
// SECURITY: Never reads or touches `auth.json` or any secret/env/header keys.
func (s *Service) GetCodexSettings() (CodexSettingsSnapshot, error) {
	settingsFileMu.mu.Lock()
	defer settingsFileMu.mu.Unlock()
	return s.readCodexSettingsUnlocked()
}

func (s *Service) readCodexSettingsUnlocked() (CodexSettingsSnapshot, error) {
	codexHome := s.codexHome()
	if strings.TrimSpace(codexHome) == "" {
		return CodexSettingsSnapshot{}, errors.New("无法解析 CODEX_HOME 目录")
	}
	if err := verifyNotSymlinkIfExists(codexHome); err != nil {
		return CodexSettingsSnapshot{}, err
	}

	cfgPath := filepath.Join(codexHome, "config.toml")
	rawTOML, err := readRegularFileBounded(cfgPath, maxConfigTOMLBytes)
	if err != nil {
		return CodexSettingsSnapshot{}, err
	}

	snap := defaultCodexSettingsSnapshot()
	if len(rawTOML) > 0 {
		applyParsedTOMLToSnapshot(string(rawTOML), &snap)
	}

	agentsPath := filepath.Join(codexHome, "AGENTS.md")
	agentsText, truncated, aErr := readRegularUTF8Preview(agentsPath, maxAgentsMDBytes)
	if aErr != nil {
		return CodexSettingsSnapshot{}, aErr
	}
	snap.Memory.AgentsMD = agentsText
	snap.Memory.AgentsMDTruncated = truncated
	snap.Extensions.Skills = scanCodexSkillsReadOnly(filepath.Join(codexHome, "skills"))
	snap.UpdatedAtMs = time.Now().UnixMilli()
	return snap, nil
}

func defaultCodexSettingsSnapshot() CodexSettingsSnapshot {
	return CodexSettingsSnapshot{
		General: CodexGeneralSettings{
			Model:                 "",
			ModelReasoningEffort:  "",
			ModelVerbosity:        "medium",
			ModelReasoningSummary: "auto",
			WebSearch:             "cached",
			Desktop: CodexDesktopSettings{
				FollowUpQueueMode:                    "queue",
				ConversationDetailMode:               "default",
				PreventSleepWhileRunning:             false,
				ShowContextWindowUsage:               true,
				ComposerPlainTextMode:                false,
				KeepRemoteControlAwakeWhilePluggedIn: false,
				AmbientSuggestionsEnabled:            true,
			},
		},
		Permissions: CodexPermissionsSettings{
			ApprovalPolicy:  "on-request",
			SandboxMode:     "workspace-write",
			TrustedProjects: []CodexTrustedProject{},
		},
		Memory: CodexMemorySettings{
			FeaturesMemories:     false,
			GenerateMemories:     true,
			UseMemories:          true,
			FeaturesMultiAgent:   false,
			MaxConcurrentThreads: 4,
			MaxDepth:             2,
			AgentsMD:             "",
		},
		Extensions: CodexExtensionsSettings{
			MCPServers: []CodexMCPServerSummary{},
			Plugins:    []CodexPluginSummary{},
			Skills:     []CodexSkillSummary{},
		},
		ConfigPath:   "~/.codex/config.toml",
		AgentsMDPath: "~/.codex/AGENTS.md",
	}
}

// UpdateCodexSettings validates a whitelist-only patch, surgically updates `<codexHome>/config.toml`
// while preserving all comments and unmanaged sections (`mcp_servers.*.env`, `marketplaces`, etc.),
// and atomically writes `<codexHome>/AGENTS.md` when requested.
func (s *Service) UpdateCodexSettings(patch CodexSettingsPatch) (CodexSettingsSnapshot, error) {
	updates, agentsMDUpdate, err := validateAndBuildTOMLUpdates(patch)
	if err != nil {
		return CodexSettingsSnapshot{}, err
	}

	settingsFileMu.mu.Lock()
	defer settingsFileMu.mu.Unlock()

	codexHome := s.codexHome()
	if strings.TrimSpace(codexHome) == "" {
		return CodexSettingsSnapshot{}, errors.New("无法解析 CODEX_HOME 目录")
	}
	if err := verifyNotSymlinkIfExists(codexHome); err != nil {
		return CodexSettingsSnapshot{}, err
	}
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		return CodexSettingsSnapshot{}, err
	}

	cfgPath := filepath.Join(codexHome, "config.toml")
	existingTOMLBytes, err := readRegularFileBounded(cfgPath, maxConfigTOMLBytes)
	if err != nil {
		return CodexSettingsSnapshot{}, err
	}

	// Resolve plugin & MCP server toggle targets only against existing sections in config.toml
	// so arbitrary unconfigured section names cannot be injected via extension toggles.
	if patch.Extensions != nil && (len(patch.Extensions.PluginEnabled) > 0 || len(patch.Extensions.MCPServerEnabled) > 0) {
		extUpdates, extErr := resolveExtensionToggleUpdates(string(existingTOMLBytes), patch.Extensions)
		if extErr != nil {
			return CodexSettingsSnapshot{}, extErr
		}
		updates = append(updates, extUpdates...)
	}
	if len(updates) > 0 {
		updates = alignDesktopAliasTOMLUpdates(string(existingTOMLBytes), updates)
	}

	// Validate the input and complete candidate before touching either file.
	// Parser diagnostics may contain credentials, so do not expose them to clients.
	var patchedTOML string
	if len(updates) > 0 {
		var original, candidate map[string]any
		if toml.Unmarshal(existingTOMLBytes, &original) != nil {
			return CodexSettingsSnapshot{}, fmt.Errorf("%w: config.toml 无法解析，已保留原文件", ErrInvalidCodexSettings)
		}
		patchedTOML = patchTOMLDocument(string(existingTOMLBytes), updates)
		if len(patchedTOML) > maxConfigTOMLBytes || toml.Unmarshal([]byte(patchedTOML), &candidate) != nil || !tomlUpdatesApplied(candidate, updates) {
			return CodexSettingsSnapshot{}, fmt.Errorf("%w: 无法安全更新 config.toml，已保留原文件", ErrInvalidCodexSettings)
		}
	}

	if agentsMDUpdate != nil {
		agentsPath := filepath.Join(codexHome, "AGENTS.md")
		if _, truncated, rErr := readRegularUTF8Preview(agentsPath, maxAgentsMDBytes); rErr != nil {
			return CodexSettingsSnapshot{}, rErr
		} else if truncated {
			return CodexSettingsSnapshot{}, fmt.Errorf("%w: AGENTS.md 超过 128KB 上限，已拒绝覆盖保护原文件", ErrInvalidCodexSettings)
		}
		if err := atomicWriteRegularFile(agentsPath, []byte(*agentsMDUpdate), 0o600); err != nil {
			return CodexSettingsSnapshot{}, err
		}
	}

	if len(updates) > 0 {
		if err := atomicWriteRegularFile(cfgPath, []byte(patchedTOML), 0o600); err != nil {
			return CodexSettingsSnapshot{}, err
		}
	}

	return s.readCodexSettingsUnlocked()
}

type tomlFieldUpdate struct {
	sectionPath []string
	key         string
	rawValue    string
	deleteKey   bool
}

func validateSafeModelIdentifier(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if len(v) > 128 {
		return "", fmt.Errorf("%w: 模型标识过长", ErrInvalidCodexSettings)
	}
	for _, r := range v {
		ok := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.' || r == ':' || r == '/'
		if !ok {
			return "", fmt.Errorf("%w: 无效的模型标识 %q", ErrInvalidCodexSettings, v)
		}
	}
	return v, nil
}

func validateEnumString(field, raw string, allowed ...string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	for _, a := range allowed {
		if v == a {
			return a, nil
		}
	}
	return "", fmt.Errorf("%w: %s 取值无效 (%q)", ErrInvalidCodexSettings, field, raw)
}

func validateAndBuildTOMLUpdates(patch CodexSettingsPatch) ([]tomlFieldUpdate, *string, error) {
	var updates []tomlFieldUpdate
	var agentsMDUpdate *string

	if g := patch.General; g != nil {
		if g.Model != nil {
			m, err := validateSafeModelIdentifier(*g.Model)
			if err != nil {
				return nil, nil, err
			}
			if m == "" {
				updates = append(updates, tomlFieldUpdate{key: "model", deleteKey: true})
			} else {
				updates = append(updates, tomlFieldUpdate{key: "model", rawValue: formatTOMLBasicString(m)})
			}
		}
		if g.ModelReasoningEffort != nil {
			rawEff := strings.TrimSpace(*g.ModelReasoningEffort)
			if rawEff == "" {
				updates = append(updates, tomlFieldUpdate{key: "model_reasoning_effort", deleteKey: true})
			} else {
				eff, err := validateEnumString("modelReasoningEffort", rawEff,
					"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent")
				if err != nil {
					return nil, nil, err
				}
				updates = append(updates, tomlFieldUpdate{key: "model_reasoning_effort", rawValue: formatTOMLBasicString(eff)})
			}
		}
		if g.ModelVerbosity != nil {
			v, err := validateEnumString("modelVerbosity", *g.ModelVerbosity, "low", "medium", "high")
			if err != nil {
				return nil, nil, err
			}
			updates = append(updates, tomlFieldUpdate{key: "model_verbosity", rawValue: formatTOMLBasicString(v)})
		}
		if g.ModelReasoningSummary != nil {
			v, err := validateEnumString("modelReasoningSummary", *g.ModelReasoningSummary, "auto", "concise", "detailed", "none")
			if err != nil {
				return nil, nil, err
			}
			updates = append(updates, tomlFieldUpdate{key: "model_reasoning_summary", rawValue: formatTOMLBasicString(v)})
		}
		if g.WebSearch != nil {
			v, err := validateEnumString("webSearch", *g.WebSearch, "live", "cached", "disabled")
			if err != nil {
				return nil, nil, err
			}
			updates = append(updates, tomlFieldUpdate{key: "web_search", rawValue: formatTOMLBasicString(v)})
		}
		if d := g.Desktop; d != nil {
			sec := []string{"desktop"}
			if d.FollowUpQueueMode != nil {
				v, err := validateEnumString("followUpQueueMode", *d.FollowUpQueueMode, "queue", "steer")
				if err != nil {
					return nil, nil, err
				}
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "follow_up_queue_mode", rawValue: formatTOMLBasicString(v)})
			}
			if d.ConversationDetailMode != nil {
				v, err := validateEnumString("conversationDetailMode", *d.ConversationDetailMode, "default", "compact", "detailed")
				if err != nil {
					return nil, nil, err
				}
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "conversation_detail_mode", rawValue: formatTOMLBasicString(v)})
			}
			if d.PreventSleepWhileRunning != nil {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "prevent_sleep_while_running", rawValue: formatTOMLBool(*d.PreventSleepWhileRunning)})
			}
			if d.ShowContextWindowUsage != nil {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "show_context_window_usage", rawValue: formatTOMLBool(*d.ShowContextWindowUsage)})
			}
			if d.ComposerPlainTextMode != nil {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "composer_plain_text_mode", rawValue: formatTOMLBool(*d.ComposerPlainTextMode)})
			}
			if d.KeepRemoteControlAwakeWhilePluggedIn != nil {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "keep_remote_control_awake_while_plugged_in", rawValue: formatTOMLBool(*d.KeepRemoteControlAwakeWhilePluggedIn)})
			}
			if d.AmbientSuggestionsEnabled != nil {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "ambient_suggestions_enabled", rawValue: formatTOMLBool(*d.AmbientSuggestionsEnabled)})
			}
		}
	}

	if p := patch.Permissions; p != nil {
		if p.ApprovalPolicy != nil {
			ap, err := validateEnumString("approvalPolicy", *p.ApprovalPolicy, "untrusted", "on-failure", "on-request", "never")
			if err != nil {
				return nil, nil, err
			}
			updates = append(updates, tomlFieldUpdate{key: "approval_policy", rawValue: formatTOMLBasicString(ap)})
		}
		if p.SandboxMode != nil {
			sb, err := validateEnumString("sandboxMode", *p.SandboxMode, "read-only", "workspace-write", "danger-full-access")
			if err != nil {
				return nil, nil, err
			}
			updates = append(updates, tomlFieldUpdate{key: "sandbox_mode", rawValue: formatTOMLBasicString(sb)})
		}
		for _, pt := range p.ProjectTrust {
			cleanPath := strings.TrimSpace(pt.Path)
			if cleanPath == "" || !filepath.IsAbs(cleanPath) || strings.ContainsAny(cleanPath, "\r\n\x00") {
				return nil, nil, fmt.Errorf("%w: 项目路径必须为有效的绝对路径", ErrInvalidCodexSettings)
			}
			cleanPath = filepath.Clean(cleanPath)
			tl, err := validateEnumString("trustLevel", pt.TrustLevel, "trusted", "untrusted", "remove")
			if err != nil {
				return nil, nil, err
			}
			sec := []string{"projects", cleanPath}
			if tl == "remove" {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "trust_level", deleteKey: true})
			} else {
				updates = append(updates, tomlFieldUpdate{sectionPath: sec, key: "trust_level", rawValue: formatTOMLBasicString(tl)})
			}
		}
	}

	if m := patch.Memory; m != nil {
		if m.FeaturesMemories != nil {
			updates = append(updates, tomlFieldUpdate{sectionPath: []string{"features"}, key: "memories", rawValue: formatTOMLBool(*m.FeaturesMemories)})
		}
		if m.FeaturesMultiAgent != nil {
			updates = append(updates, tomlFieldUpdate{sectionPath: []string{"features"}, key: "multi_agent", rawValue: formatTOMLBool(*m.FeaturesMultiAgent)})
		}
		if m.GenerateMemories != nil {
			updates = append(updates, tomlFieldUpdate{sectionPath: []string{"memories"}, key: "generate_memories", rawValue: formatTOMLBool(*m.GenerateMemories)})
		}
		if m.UseMemories != nil {
			updates = append(updates, tomlFieldUpdate{sectionPath: []string{"memories"}, key: "use_memories", rawValue: formatTOMLBool(*m.UseMemories)})
		}
		if m.MaxConcurrentThreads != nil {
			n := *m.MaxConcurrentThreads
			if n < 1 || n > 32 {
				return nil, nil, fmt.Errorf("%w: maxConcurrentThreads 必须在 1..32 之间", ErrInvalidCodexSettings)
			}
			updates = append(updates, tomlFieldUpdate{sectionPath: []string{"agents"}, key: "max_threads", rawValue: strconv.Itoa(n)})
		}
		if m.MaxDepth != nil {
			d := *m.MaxDepth
			if d < 1 || d > 8 {
				return nil, nil, fmt.Errorf("%w: maxDepth 必须在 1..8 之间", ErrInvalidCodexSettings)
			}
			updates = append(updates, tomlFieldUpdate{sectionPath: []string{"agents"}, key: "max_depth", rawValue: strconv.Itoa(d)})
		}
		if m.AgentsMD != nil {
			txt := strings.ReplaceAll(*m.AgentsMD, "\r\n", "\n")
			if len(txt) > maxAgentsMDBytes {
				return nil, nil, fmt.Errorf("%w: AGENTS.md 内容不能超过 128KB", ErrInvalidCodexSettings)
			}
			if !utf8.ValidString(txt) || strings.ContainsRune(txt, '\x00') {
				return nil, nil, fmt.Errorf("%w: AGENTS.md 必须为有效 UTF-8 文本", ErrInvalidCodexSettings)
			}
			agentsMDUpdate = &txt
		}
	}

	return updates, agentsMDUpdate, nil
}

func resolveExtensionToggleUpdates(existingTOML string, ext *CodexExtensionsSettingsPatch) ([]tomlFieldUpdate, error) {
	entries := parseTOMLEntries(existingTOML)
	knownPlugins := make(map[string]bool)
	knownMCP := make(map[string]struct {
		hasDisabledKey bool
	})
	for _, e := range entries {
		if len(e.section) == 2 && e.section[0] == "plugins" && e.section[1] != "" {
			knownPlugins[e.section[1]] = true
		}
		if len(e.section) == 2 && e.section[0] == "mcp_servers" && e.section[1] != "" {
			info := knownMCP[e.section[1]]
			if e.key == "disabled" {
				info.hasDisabledKey = true
			}
			knownMCP[e.section[1]] = info
		}
	}

	var out []tomlFieldUpdate
	if len(ext.PluginEnabled) > 0 {
		keys := make([]string, 0, len(ext.PluginEnabled))
		for k := range ext.PluginEnabled {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, id := range keys {
			cleanID := strings.TrimSpace(id)
			if cleanID == "" || !knownPlugins[cleanID] {
				return nil, fmt.Errorf("%w: 未找到已配置的插件 %q", ErrInvalidCodexSettings, id)
			}
			out = append(out, tomlFieldUpdate{
				sectionPath: []string{"plugins", cleanID},
				key:         "enabled",
				rawValue:    formatTOMLBool(ext.PluginEnabled[id]),
			})
		}
	}
	if len(ext.MCPServerEnabled) > 0 {
		keys := make([]string, 0, len(ext.MCPServerEnabled))
		for k := range ext.MCPServerEnabled {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, name := range keys {
			cleanName := strings.TrimSpace(name)
			info, exists := knownMCP[cleanName]
			if cleanName == "" || !exists {
				return nil, fmt.Errorf("%w: 未找到已配置的 MCP 服务器 %q", ErrInvalidCodexSettings, name)
			}
			enabled := ext.MCPServerEnabled[name]
			out = append(out, tomlFieldUpdate{
				sectionPath: []string{"mcp_servers", cleanName},
				key:         "enabled",
				rawValue:    formatTOMLBool(enabled),
			})
			if info.hasDisabledKey {
				out = append(out, tomlFieldUpdate{
					sectionPath: []string{"mcp_servers", cleanName},
					key:         "disabled",
					deleteKey:   true,
				})
			}
		}
	}
	return out, nil
}

// =========================================================================
// Safe Sanitized TOML Reader & Surgical Lossless TOML Patcher (Pure Go)
// =========================================================================

func normalizeDesktopConversationDetailMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "compact", "steps_summary", "summary":
		return "compact"
	case "detailed", "steps_execution", "full", "all":
		return "detailed"
	case "default", "steps_commands", "standard":
		return "default"
	default:
		return "default"
	}
}

func formatDesktopConversationDetailModeForExisting(mode, existingRawVal string) string {
	if s, ok := parseTOMLStringValue(existingRawVal); ok && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(s)), "STEPS_") {
		switch mode {
		case "compact":
			return formatTOMLBasicString("STEPS_SUMMARY")
		case "detailed":
			return formatTOMLBasicString("STEPS_EXECUTION")
		default:
			return formatTOMLBasicString("STEPS_COMMANDS")
		}
	}
	return formatTOMLBasicString(mode)
}

// alignDesktopAliasTOMLUpdates preserves and synchronizes official Codex Desktop camelCase/kebab-case
// keys under `[desktop]` (e.g., `followUpQueueMode`, `conversationDetailMode`, `show-context-window-usage`)
// when present in config.toml so gateway settings and Codex.app stay strictly in sync without duplicating keys.
func alignDesktopAliasTOMLUpdates(existingTOML string, updates []tomlFieldUpdate) []tomlFieldUpdate {
	if len(updates) == 0 || strings.TrimSpace(existingTOML) == "" {
		return updates
	}
	desktopAliases := map[string][]string{
		"follow_up_queue_mode":                       {"follow_up_queue_mode", "followUpQueueMode", "follow-up-queue-mode"},
		"conversation_detail_mode":                   {"conversation_detail_mode", "conversationDetailMode", "conversation-detail-mode"},
		"prevent_sleep_while_running":                {"prevent_sleep_while_running", "preventSleepWhileRunning", "prevent-sleep-while-running"},
		"show_context_window_usage":                  {"show_context_window_usage", "showContextWindowUsage", "show-context-window-usage"},
		"composer_plain_text_mode":                   {"composer_plain_text_mode", "composerPlainTextMode", "composer-plain-text-mode"},
		"keep_remote_control_awake_while_plugged_in": {"keep_remote_control_awake_while_plugged_in", "keepRemoteControlAwakeWhilePluggedIn", "keep-remote-control-awake-while-plugged-in"},
		"ambient_suggestions_enabled":                {"ambient_suggestions_enabled", "ambientSuggestionsEnabled", "ambient-suggestions-enabled"},
	}
	existingDesktopVals := make(map[string]string)
	for _, e := range parseTOMLEntries(existingTOML) {
		if len(e.section) == 1 && e.section[0] == "desktop" {
			existingDesktopVals[e.key] = e.rawVal
		}
	}
	if len(existingDesktopVals) == 0 {
		return updates
	}
	out := make([]tomlFieldUpdate, 0, len(updates))
	for _, u := range updates {
		if len(u.sectionPath) != 1 || u.sectionPath[0] != "desktop" || u.deleteKey {
			out = append(out, u)
			continue
		}
		aliases, ok := desktopAliases[u.key]
		if !ok {
			out = append(out, u)
			continue
		}
		matched := make([]string, 0, len(aliases))
		for _, alias := range aliases {
			if _, exists := existingDesktopVals[alias]; exists {
				matched = append(matched, alias)
			}
		}
		if len(matched) == 0 {
			out = append(out, u)
			continue
		}
		for _, alias := range matched {
			copyU := u
			copyU.key = alias
			if u.key == "conversation_detail_mode" {
				if mode, ok := parseTOMLStringValue(u.rawValue); ok {
					copyU.rawValue = formatDesktopConversationDetailModeForExisting(mode, existingDesktopVals[alias])
				}
			}
			out = append(out, copyU)
		}
	}
	return out
}

type tomlParsedEntry struct {
	section []string
	key     string
	rawVal  string
}

func applyParsedTOMLToSnapshot(doc string, snap *CodexSettingsSnapshot) {
	entries := parseTOMLEntries(doc)

	type rawMCP struct {
		enabledSet  bool
		enabledVal  bool
		disabledSet bool
		disabledVal bool
		command     string
		rawURL      string
	}
	type rawPlugin struct {
		enabledSet  bool
		enabledVal  bool
		marketplace string
	}

	projectsMap := make(map[string]string)
	mcpOrder := make([]string, 0)
	mcpMap := make(map[string]*rawMCP)
	pluginOrder := make([]string, 0)
	pluginMap := make(map[string]*rawPlugin)
	hasRootWebSearch := false
	var featWebSearch *bool

	for _, e := range entries {
		switch len(e.section) {
		case 0:
			switch e.key {
			case "model":
				if s, ok := parseTOMLStringValue(e.rawVal); ok {
					snap.General.Model = strings.TrimSpace(s)
				}
			case "model_reasoning_effort":
				if s, ok := parseTOMLStringValue(e.rawVal); ok {
					snap.General.ModelReasoningEffort = strings.ToLower(strings.TrimSpace(s))
				}
			case "model_verbosity":
				if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
					snap.General.ModelVerbosity = strings.ToLower(strings.TrimSpace(s))
				}
			case "model_reasoning_summary":
				if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
					snap.General.ModelReasoningSummary = strings.ToLower(strings.TrimSpace(s))
				}
			case "web_search":
				if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
					snap.General.WebSearch = normalizeWebSearchMode(s)
					hasRootWebSearch = true
				} else if b, ok := parseTOMLBoolValue(e.rawVal); ok {
					if b {
						snap.General.WebSearch = "live"
					} else {
						snap.General.WebSearch = "disabled"
					}
					hasRootWebSearch = true
				}
			case "approval_policy":
				if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
					snap.Permissions.ApprovalPolicy = strings.ToLower(strings.TrimSpace(s))
				}
			case "sandbox_mode":
				if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
					snap.Permissions.SandboxMode = strings.ToLower(strings.TrimSpace(s))
				}
			}

		case 1:
			switch e.section[0] {
			case "desktop":
				switch e.key {
				case "follow_up_queue_mode", "followUpQueueMode", "follow-up-queue-mode":
					if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
						v := strings.ToLower(strings.TrimSpace(s))
						if v == "queue" || v == "steer" {
							snap.General.Desktop.FollowUpQueueMode = v
						}
					}
				case "conversation_detail_mode", "conversationDetailMode", "conversation-detail-mode":
					if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
						snap.General.Desktop.ConversationDetailMode = normalizeDesktopConversationDetailMode(s)
					}
				case "prevent_sleep_while_running", "preventSleepWhileRunning", "prevent-sleep-while-running":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.General.Desktop.PreventSleepWhileRunning = b
					}
				case "show_context_window_usage", "showContextWindowUsage", "show-context-window-usage":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.General.Desktop.ShowContextWindowUsage = b
					}
				case "composer_plain_text_mode", "composerPlainTextMode", "composer-plain-text-mode":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.General.Desktop.ComposerPlainTextMode = b
					}
				case "keep_remote_control_awake_while_plugged_in", "keepRemoteControlAwakeWhilePluggedIn", "keep-remote-control-awake-while-plugged-in":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.General.Desktop.KeepRemoteControlAwakeWhilePluggedIn = b
					}
				case "ambient_suggestions_enabled", "ambientSuggestionsEnabled", "ambient-suggestions-enabled":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.General.Desktop.AmbientSuggestionsEnabled = b
					}
				}

			case "features":
				switch e.key {
				case "memories":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.Memory.FeaturesMemories = b
					}
				case "multi_agent":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.Memory.FeaturesMultiAgent = b
					}
				case "web_search_request":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						val := b
						featWebSearch = &val
					}
				}

			case "memories":
				switch e.key {
				case "generate_memories":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.Memory.GenerateMemories = b
					}
				case "use_memories":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						snap.Memory.UseMemories = b
					}
				}

			case "agents":
				switch e.key {
				case "max_threads", "max_concurrent_threads":
					if n, ok := parseTOMLIntValue(e.rawVal); ok && n > 0 {
						snap.Memory.MaxConcurrentThreads = n
					}
				case "max_depth":
					if n, ok := parseTOMLIntValue(e.rawVal); ok && n > 0 {
						snap.Memory.MaxDepth = n
					}
				}
			}

		case 2:
			switch e.section[0] {
			case "projects":
				projPath := strings.TrimSpace(e.section[1])
				if projPath != "" && e.key == "trust_level" {
					if s, ok := parseTOMLStringValue(e.rawVal); ok && s != "" {
						projectsMap[projPath] = strings.ToLower(strings.TrimSpace(s))
					}
				}

			case "mcp_servers":
				srvName := strings.TrimSpace(e.section[1])
				if srvName == "" {
					continue
				}
				rec, exists := mcpMap[srvName]
				if !exists {
					rec = &rawMCP{}
					mcpMap[srvName] = rec
					mcpOrder = append(mcpOrder, srvName)
				}
				// SECURITY: Strictly inspect ONLY `enabled`, `disabled`, `command`, `url`.
				// All other keys (`env`, `args`, `http_headers`, `bearer_token_env_var`, `api_key`, `token`, etc.)
				// and subtables (`[mcp_servers.<name>.env]`) are completely ignored!
				switch e.key {
				case "enabled":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						rec.enabledSet = true
						rec.enabledVal = b
					}
				case "disabled":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						rec.disabledSet = true
						rec.disabledVal = b
					}
				case "command":
					if s, ok := parseTOMLStringValue(e.rawVal); ok {
						rec.command = s
					}
				case "url":
					if s, ok := parseTOMLStringValue(e.rawVal); ok {
						rec.rawURL = s
					}
				}

			case "plugins":
				plugID := strings.TrimSpace(e.section[1])
				if plugID == "" {
					continue
				}
				rec, exists := pluginMap[plugID]
				if !exists {
					rec = &rawPlugin{enabledVal: true}
					pluginMap[plugID] = rec
					pluginOrder = append(pluginOrder, plugID)
				}
				switch e.key {
				case "enabled":
					if b, ok := parseTOMLBoolValue(e.rawVal); ok {
						rec.enabledSet = true
						rec.enabledVal = b
					}
				case "marketplace":
					if s, ok := parseTOMLStringValue(e.rawVal); ok {
						rec.marketplace = strings.TrimSpace(s)
					}
				}
			}
		}
	}

	if !hasRootWebSearch && featWebSearch != nil {
		if *featWebSearch {
			snap.General.WebSearch = "live"
		} else {
			snap.General.WebSearch = "disabled"
		}
	}

	if len(projectsMap) > 0 {
		paths := make([]string, 0, len(projectsMap))
		for p := range projectsMap {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			snap.Permissions.TrustedProjects = append(snap.Permissions.TrustedProjects, CodexTrustedProject{
				Path:       p,
				TrustLevel: projectsMap[p],
			})
		}
	}

	for _, srvName := range mcpOrder {
		rec := mcpMap[srvName]
		enabled := true
		if rec.enabledSet {
			enabled = rec.enabledVal
		} else if rec.disabledSet && rec.disabledVal {
			enabled = false
		}
		transport, summary := sanitizeMCPTransportSummary(rec.command, rec.rawURL)
		snap.Extensions.MCPServers = append(snap.Extensions.MCPServers, CodexMCPServerSummary{
			Name:      srvName,
			Enabled:   enabled,
			Transport: transport,
			Summary:   summary,
		})
	}

	for _, plugID := range pluginOrder {
		rec := pluginMap[plugID]
		displayName := plugID
		marketplace := rec.marketplace
		if atIdx := strings.IndexByte(plugID, '@'); atIdx > 0 {
			displayName = plugID[:atIdx]
			if marketplace == "" {
				marketplace = plugID[atIdx+1:]
			}
		}
		enabled := true
		if rec.enabledSet {
			enabled = rec.enabledVal
		}
		snap.Extensions.Plugins = append(snap.Extensions.Plugins, CodexPluginSummary{
			ID:          plugID,
			Name:        displayName,
			Marketplace: marketplace,
			Enabled:     enabled,
		})
	}
}

func normalizeWebSearchMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "live", "true", "enabled", "always":
		return "live"
	case "disabled", "false", "off", "none":
		return "disabled"
	case "cached":
		return "cached"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func sanitizeMCPTransportSummary(rawCommand, rawURL string) (transport string, summary string) {
	if uStr := strings.TrimSpace(rawURL); uStr != "" {
		u, err := url.Parse(uStr)
		if err != nil || u.Host == "" {
			return "http", "remote endpoint"
		}
		cleanPath := u.Path
		if len(cleanPath) > 48 {
			cleanPath = cleanPath[:48] + "…"
		}
		return "http", u.Scheme + "://" + u.Host + cleanPath
	}
	if cmdStr := strings.TrimSpace(rawCommand); cmdStr != "" {
		// Extract only the executable basename (never arguments or inline env assignments).
		fields := strings.Fields(cmdStr)
		exe := cmdStr
		if len(fields) > 0 {
			exe = fields[0]
		}
		base := filepath.Base(exe)
		if base == "." || base == "/" || base == "" {
			base = "stdio"
		}
		return "stdio", base
	}
	return "stdio", "stdio"
}

type tomlMultilineTracker struct {
	inTripleBasic   bool
	inTripleLiteral bool
	bracketDepth    int
	braceDepth      int
}

func (t *tomlMultilineTracker) active() bool {
	return t.inTripleBasic || t.inTripleLiteral || t.bracketDepth > 0 || t.braceDepth > 0
}

func (t *tomlMultilineTracker) advance(fragment string) {
	s := fragment
	i := 0
	inSingleBasic := false
	inSingleLiteral := false

	for i < len(s) {
		if t.inTripleBasic {
			if s[i] == '\\' && i+1 < len(s) {
				i += 2
				continue
			}
			if strings.HasPrefix(s[i:], `"""`) {
				t.inTripleBasic = false
				i += 3
				continue
			}
			i++
			continue
		}
		if t.inTripleLiteral {
			if strings.HasPrefix(s[i:], `'''`) {
				t.inTripleLiteral = false
				i += 3
				continue
			}
			i++
			continue
		}
		if inSingleBasic {
			if s[i] == '\\' && i+1 < len(s) {
				i += 2
				continue
			}
			if s[i] == '"' {
				inSingleBasic = false
			}
			i++
			continue
		}
		if inSingleLiteral {
			if s[i] == '\'' {
				inSingleLiteral = false
			}
			i++
			continue
		}

		if s[i] == '#' {
			// Rest of line is a comment
			return
		}
		if strings.HasPrefix(s[i:], `"""`) {
			t.inTripleBasic = true
			i += 3
			continue
		}
		if strings.HasPrefix(s[i:], `'''`) {
			t.inTripleLiteral = true
			i += 3
			continue
		}
		if s[i] == '"' {
			inSingleBasic = true
			i++
			continue
		}
		if s[i] == '\'' {
			inSingleLiteral = true
			i++
			continue
		}
		if s[i] == '[' {
			t.bracketDepth++
		} else if s[i] == ']' && t.bracketDepth > 0 {
			t.bracketDepth--
		} else if s[i] == '{' {
			t.braceDepth++
		} else if s[i] == '}' && t.braceDepth > 0 {
			t.braceDepth--
		}
		i++
	}
}

func stripTOMLLineComment(line string) string {
	inBasic := false
	inLiteral := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inBasic {
			if c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == '"' {
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if c == '\'' {
				inLiteral = false
			}
			continue
		}
		if c == '"' {
			inBasic = true
			continue
		}
		if c == '\'' {
			inLiteral = true
			continue
		}
		if c == '#' {
			return line[:i]
		}
	}
	return line
}

func splitTOMLCommentSuffix(line string) (codePart, commentPart string) {
	inBasic := false
	inLiteral := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inBasic {
			if c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == '"' {
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if c == '\'' {
				inLiteral = false
			}
			continue
		}
		if c == '"' {
			inBasic = true
			continue
		}
		if c == '\'' {
			inLiteral = true
			continue
		}
		if c == '#' {
			trimmedCode := strings.TrimRight(line[:i], " \t")
			wsPrefix := line[len(trimmedCode):i]
			return trimmedCode, wsPrefix + line[i:]
		}
	}
	return strings.TrimRight(line, " \t"), ""
}

func parseTOMLHeaderLine(line string) (path []string, isArrayTable bool, ok bool) {
	clean := strings.TrimSpace(stripTOMLLineComment(line))
	if !strings.HasPrefix(clean, "[") || !strings.HasSuffix(clean, "]") {
		return nil, false, false
	}
	if strings.HasPrefix(clean, "[[") && strings.HasSuffix(clean, "]]") {
		inner := strings.TrimSpace(clean[2 : len(clean)-2])
		segs, valid := splitTOMLDottedKey(inner)
		if !valid || len(segs) == 0 {
			return nil, false, false
		}
		return segs, true, true
	}
	inner := strings.TrimSpace(clean[1 : len(clean)-1])
	segs, valid := splitTOMLDottedKey(inner)
	if !valid || len(segs) == 0 {
		return nil, false, false
	}
	return segs, false, true
}

func splitTOMLDottedKey(raw string) ([]string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	var segs []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return nil, false
		}
		var seg string
		if s[i] == '"' {
			j := i + 1
			var buf strings.Builder
			closed := false
			for j < len(s) {
				if s[j] == '\\' && j+1 < len(s) {
					esc := s[j+1]
					switch esc {
					case '"', '\\', '/':
						buf.WriteByte(esc)
					case 'n':
						buf.WriteByte('\n')
					case 't':
						buf.WriteByte('\t')
					case 'r':
						buf.WriteByte('\r')
					default:
						buf.WriteByte(esc)
					}
					j += 2
					continue
				}
				if s[j] == '"' {
					closed = true
					j++
					break
				}
				buf.WriteByte(s[j])
				j++
			}
			if !closed {
				return nil, false
			}
			seg = buf.String()
			i = j
		} else if s[i] == '\'' {
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return nil, false
			}
			seg = s[i+1 : i+1+j]
			i = i + 1 + j + 1
		} else {
			j := i
			for j < len(s) && s[j] != '.' && s[j] != ' ' && s[j] != '\t' {
				c := s[j]
				validBare := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
				if !validBare {
					return nil, false
				}
				j++
			}
			if j == i {
				return nil, false
			}
			seg = s[i:j]
			i = j
		}
		segs = append(segs, seg)
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i < len(s) {
			if s[i] != '.' {
				return nil, false
			}
			i++
			if i >= len(s) {
				return nil, false
			}
		}
	}
	return segs, len(segs) > 0
}

func parseTOMLKeyAssignmentLine(line string) (indent string, keySegs []string, rawValuePart string, ok bool) {
	trimmedLeft := strings.TrimLeft(line, " \t")
	indent = line[:len(line)-len(trimmedLeft)]
	if trimmedLeft == "" || trimmedLeft[0] == '#' || trimmedLeft[0] == '[' {
		return "", nil, "", false
	}
	inBasic := false
	inLiteral := false
	eqIdx := -1
	for i := 0; i < len(trimmedLeft); i++ {
		c := trimmedLeft[i]
		if inBasic {
			if c == '\\' && i+1 < len(trimmedLeft) {
				i++
				continue
			}
			if c == '"' {
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if c == '\'' {
				inLiteral = false
			}
			continue
		}
		if c == '"' {
			inBasic = true
			continue
		}
		if c == '\'' {
			inLiteral = true
			continue
		}
		if c == '#' {
			return "", nil, "", false
		}
		if c == '=' {
			eqIdx = i
			break
		}
	}
	if eqIdx <= 0 {
		return "", nil, "", false
	}
	segs, valid := splitTOMLDottedKey(trimmedLeft[:eqIdx])
	if !valid || len(segs) == 0 {
		return "", nil, "", false
	}
	return indent, segs, trimmedLeft[eqIdx+1:], true
}

// Check the logical destinations, including removals. A syntactically valid
// document could still contain a write under a different table.
func tomlUpdatesApplied(doc map[string]any, updates []tomlFieldUpdate) bool {
	seen := map[string]bool{}
	for i := len(updates) - 1; i >= 0; i-- {
		u := updates[i]
		id := canonicalSectionID(u.sectionPath) + "." + u.key
		if seen[id] {
			continue
		}
		seen[id] = true
		section := doc
		for _, part := range u.sectionPath {
			section, _ = section[part].(map[string]any)
		}
		value, ok := section[u.key]
		if u.deleteKey {
			if ok {
				return false
			}
			continue
		}
		if !ok {
			return false
		}
		// All whitelisted values are strings, booleans, or integers.
		encoded, err := json.Marshal(value)
		if err != nil || string(encoded) != u.rawValue {
			return false
		}
	}
	return true
}

// Split at the TOML parser's key offsets, never at commas in string values,
// nested tables or arrays. Preserve the exact text of unmanaged fields.
func inlineTOMLFields(raw string) ([]string, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "{") || !strings.HasSuffix(raw, "}") {
		return nil, false
	}
	var parser unstable.Parser
	parser.Reset([]byte("v=" + raw))
	if !parser.NextExpression() {
		return nil, false
	}
	value := parser.Expression().Value()
	if value.Kind != unstable.InlineTable {
		return nil, false
	}
	var fields []string
	last := -1
	for i := value.Children(); i.Next(); {
		keys := i.Node().Key()
		if !keys.Next() {
			return nil, false
		}
		offset := int(keys.Node().Raw.Offset) - 2
		if last >= 0 {
			fields = append(fields, strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw[last:offset]), ",")))
		}
		last = offset
	}
	if last >= 0 {
		fields = append(fields, strings.TrimSpace(raw[last:len(raw)-1]))
	}
	return fields, true
}

func appendTOMLEntry(out []tomlParsedEntry, section []string, key, raw string) []tomlParsedEntry {
	if fields, inline := inlineTOMLFields(raw); inline && len(section) < 2 {
		for _, field := range fields {
			_, path, val, ok := parseTOMLKeyAssignmentLine(field)
			if !ok {
				continue
			}
			sub := append(append([]string(nil), section...), key)
			sub = append(sub, path[:len(path)-1]...)
			out = appendTOMLEntry(out, sub, path[len(path)-1], strings.TrimSpace(val))
		}
		return out
	}
	return append(out, tomlParsedEntry{section: section, key: key, rawVal: raw})
}

func parseTOMLEntries(doc string) []tomlParsedEntry {
	normalized := strings.ReplaceAll(doc, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var out []tomlParsedEntry
	var curSection []string
	inArrayTable := false
	var tracker tomlMultilineTracker

	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if tracker.active() {
			tracker.advance(ln)
			continue
		}
		if hdrPath, isArr, isHdr := parseTOMLHeaderLine(ln); isHdr {
			curSection = hdrPath
			inArrayTable = isArr
			continue
		}
		_, keySegs, rhs, isKV := parseTOMLKeyAssignmentLine(ln)
		if !isKV {
			continue
		}
		tracker.advance(rhs)
		valLines := []string{strings.TrimSpace(stripTOMLLineComment(rhs))}
		for tracker.active() && i+1 < len(lines) {
			i++
			tracker.advance(lines[i])
			valLines = append(valLines, lines[i])
		}
		if inArrayTable {
			continue
		}
		fullSection := make([]string, 0, len(curSection)+len(keySegs)-1)
		fullSection = append(fullSection, curSection...)
		if len(keySegs) > 1 {
			fullSection = append(fullSection, keySegs[:len(keySegs)-1]...)
		}
		leafKey := keySegs[len(keySegs)-1]
		out = appendTOMLEntry(out, fullSection, leafKey, strings.TrimSpace(strings.Join(valLines, "\n")))
	}
	return out
}

func parseTOMLStringValue(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 6 && strings.HasPrefix(s, `"""`) && strings.HasSuffix(s, `"""`) {
		body := strings.TrimPrefix(s[3:len(s)-3], "\n")
		return body, true
	}
	if len(s) >= 6 && strings.HasPrefix(s, `'''`) && strings.HasSuffix(s, `'''`) {
		body := strings.TrimPrefix(s[3:len(s)-3], "\n")
		return body, true
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var out string
		if err := json.Unmarshal([]byte(s), &out); err == nil {
			return out, true
		}
		segs, ok := splitTOMLDottedKey(s)
		if ok && len(segs) == 1 {
			return segs[0], true
		}
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1], true
	}
	return "", false
}

func parseTOMLBoolValue(raw string) (bool, bool) {
	switch strings.TrimSpace(raw) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

func parseTOMLIntValue(raw string) (int, bool) {
	clean := strings.ReplaceAll(strings.TrimSpace(raw), "_", "")
	n, err := strconv.Atoi(clean)
	if err != nil {
		return 0, false
	}
	return n, true
}

func formatTOMLBasicString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func formatTOMLBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func isBareTOMLKey(seg string) bool {
	if seg == "" {
		return false
	}
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func formatTOMLSectionHeader(path []string) string {
	return "[" + formatTOMLKeyPath(path) + "]"
}

func formatTOMLKeyPath(path []string) string {
	parts := make([]string, 0, len(path))
	for _, seg := range path {
		if isBareTOMLKey(seg) {
			parts = append(parts, seg)
		} else {
			parts = append(parts, formatTOMLBasicString(seg))
		}
	}
	return strings.Join(parts, ".")
}

func canonicalSectionID(path []string) string {
	if len(path) == 0 {
		return ""
	}
	b, _ := json.Marshal(path)
	return string(b)
}

// patchTOMLDocument surgically updates, inserts, or removes whitelisted keys inside a TOML document
// while keeping comments, unmanaged fields, and original table syntax.
func patchTOMLDocument(existing string, updates []tomlFieldUpdate) string {
	if len(updates) == 0 {
		return existing
	}

	type pendingSection struct {
		path    []string
		order   []string
		updates map[string]tomlFieldUpdate
	}

	secOrder := make([]string, 0)
	secMap := make(map[string]*pendingSection)
	for _, u := range updates {
		sid := canonicalSectionID(u.sectionPath)
		ps, ok := secMap[sid]
		if !ok {
			ps = &pendingSection{
				path:    append([]string(nil), u.sectionPath...),
				updates: make(map[string]tomlFieldUpdate),
			}
			secMap[sid] = ps
			secOrder = append(secOrder, sid)
		}
		if _, seen := ps.updates[u.key]; !seen {
			ps.order = append(ps.order, u.key)
		}
		ps.updates[u.key] = u
	}

	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	var lines []string
	if strings.TrimSpace(normalized) != "" {
		lines = strings.Split(normalized, "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
	}

	type sectionSpan struct {
		path      []string
		sid       string
		isArray   bool
		startLine int // -1 for root
		endLine   int // exclusive
	}

	var spans []sectionSpan
	curSpan := sectionSpan{sid: "", startLine: -1, endLine: len(lines)}
	var tracker tomlMultilineTracker

	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if tracker.active() {
			tracker.advance(ln)
			continue
		}
		if hdrPath, isArr, isHdr := parseTOMLHeaderLine(ln); isHdr {
			curSpan.endLine = i
			spans = append(spans, curSpan)
			curSpan = sectionSpan{
				path:      hdrPath,
				sid:       canonicalSectionID(hdrPath),
				isArray:   isArr,
				startLine: i,
				endLine:   len(lines),
			}
			continue
		}
		if _, _, rhs, isKV := parseTOMLKeyAssignmentLine(ln); isKV {
			tracker.advance(rhs)
		}
	}
	curSpan.endLine = len(lines)
	spans = append(spans, curSpan)

	lastStandardSpanBySID := make(map[string]int)
	for idx, sp := range spans {
		if !sp.isArray {
			lastStandardSpanBySID[sp.sid] = idx
		}
	}

	// Both block and inline assignments can use dotted keys. Resolve a
	// field against the complete table path, keeping its original spelling.
	var modify func([]string, []string, string, string) (string, bool)
	modify = func(parent, keys []string, lhs, rhs string) (string, bool) {
		full := append(append([]string(nil), parent...), keys...)
		leaf := full[len(full)-1]
		if ps := secMap[canonicalSectionID(full[:len(full)-1])]; ps != nil {
			if upd, ok := ps.updates[leaf]; ok {
				delete(ps.updates, leaf)
				if upd.deleteKey {
					return "", true
				}
				_, suffix := splitTOMLCommentSuffix(rhs)
				return lhs + " " + upd.rawValue + suffix, true
			}
		}
		if len(full) > 2 || !strings.HasPrefix(strings.TrimSpace(rhs), "{") {
			return "", false
		}
		code, suffix := splitTOMLCommentSuffix(rhs)
		fields, ok := inlineTOMLFields(code)
		if !ok {
			return "", false
		}
		changed := false
		var result []string
		for _, field := range fields {
			_, path, value, valid := parseTOMLKeyAssignmentLine(field)
			if valid {
				if edit, matched := modify(full, path, field[:len(field)-len(value)], value); matched {
					changed, field = true, edit
				}
			}
			if field != "" {
				result = append(result, field)
			}
		}
		if ps := secMap[canonicalSectionID(full)]; ps != nil {
			for _, key := range ps.order {
				if u, pending := ps.updates[key]; pending && !u.deleteKey {
					result = append(result, key+" = "+u.rawValue)
					delete(ps.updates, key)
					changed = true
				}
			}
		}
		if !changed {
			return "", false
		}
		return lhs + " { " + strings.Join(result, ", ") + " }" + suffix, true
	}

	var outLines []string
	for spanIdx, sp := range spans {
		if sp.isArray {
			start := sp.startLine
			if start < 0 {
				start = 0
			}
			outLines = append(outLines, lines[start:sp.endLine]...)
			continue
		}

		var blockOut []string
		bodyStart := 0
		if sp.startLine >= 0 {
			blockOut = append(blockOut, lines[sp.startLine])
			bodyStart = sp.startLine + 1
		}

		dotted := make(map[string]string)
		var blockTracker tomlMultilineTracker
		for i := bodyStart; i < sp.endLine; i++ {
			ln := lines[i]
			_, keySegs, rhs, isKV := parseTOMLKeyAssignmentLine(ln)
			if !isKV {
				blockOut = append(blockOut, ln)
				continue
			}

			// Consume all continuation lines belonging to this key assignment.
			endKV := i
			blockTracker.advance(rhs)
			for blockTracker.active() && endKV+1 < sp.endLine {
				endKV++
				blockTracker.advance(lines[endKV])
			}

			for n := 1; n < len(keySegs); n++ {
				table := append(append([]string(nil), sp.path...), keySegs[:n]...)
				dotted[canonicalSectionID(table)] = formatTOMLKeyPath(keySegs[:n]) + "."
			}
			if edit, matched := modify(sp.path, keySegs, ln[:len(ln)-len(rhs)], rhs); matched {
				if edit != "" {
					blockOut = append(blockOut, edit)
				}
				i = endKV
				continue
			}

			blockOut = append(blockOut, lines[i:endKV+1]...)
			i = endKV
		}

		// Insert remaining non-delete keys at the end of the last matching section block (before trailing blank lines).
		if lastStandardSpanBySID[sp.sid] == spanIdx {
			var toInsert []string
			for _, sid := range secOrder {
				prefix, isDotted := dotted[sid]
				if sid != sp.sid && !isDotted {
					continue
				}
				ps := secMap[sid]
				for _, k := range ps.order {
					upd, remaining := ps.updates[k]
					if !remaining {
						continue
					}
					delete(ps.updates, k)
					if !upd.deleteKey {
						toInsert = append(toInsert, prefix+upd.key+" = "+upd.rawValue)
					}
				}
			}
			if len(toInsert) > 0 {
				insertAt := len(blockOut)
				minIdx := 0
				if sp.startLine >= 0 {
					minIdx = 1
				}
				for insertAt > minIdx && strings.TrimSpace(blockOut[insertAt-1]) == "" {
					insertAt--
				}
				merged := make([]string, 0, len(blockOut)+len(toInsert)+1)
				merged = append(merged, blockOut[:insertAt]...)
				merged = append(merged, toInsert...)
				if sp.startLine < 0 && insertAt == len(blockOut) && sp.endLine < len(lines) {
					merged = append(merged, "")
				}
				merged = append(merged, blockOut[insertAt:]...)
				blockOut = merged
			}
		}

		// If a `[projects."..."]` section had all its keys deleted and has zero remaining key/comment lines, prune empty header.
		if sp.startLine >= 0 && secMap[sp.sid] != nil && strings.HasPrefix(sp.sid, `["projects",`) && isHeaderOnlyBlock(blockOut) {
			continue
		}

		outLines = append(outLines, blockOut...)
	}

	// Append brand-new sections that did not exist in the original TOML file.
	for _, sid := range secOrder {
		if sid == "" {
			continue
		}
		ps := secMap[sid]
		var newLines []string
		for _, k := range ps.order {
			upd, remaining := ps.updates[k]
			if !remaining || upd.deleteKey {
				continue
			}
			delete(ps.updates, k)
			newLines = append(newLines, upd.key+" = "+upd.rawValue)
		}
		if len(newLines) == 0 {
			continue
		}
		if len(outLines) > 0 && strings.TrimSpace(outLines[len(outLines)-1]) != "" {
			outLines = append(outLines, "")
		}
		outLines = append(outLines, formatTOMLSectionHeader(ps.path))
		outLines = append(outLines, newLines...)
	}

	if len(outLines) == 0 {
		return ""
	}
	return strings.Join(outLines, "\n") + "\n"
}

func isHeaderOnlyBlock(block []string) bool {
	if len(block) == 0 {
		return true
	}
	for i := 1; i < len(block); i++ {
		if strings.TrimSpace(block[i]) != "" {
			return false
		}
	}
	return true
}

// =========================================================================
// Safe Filesystem Helpers & Read-Only `~/.codex/skills` Discovery
// =========================================================================

func verifyNotSymlinkIfExists(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrSymlinkedConfig, filepath.Base(path))
	}
	return nil
}

func readRegularFileBounded(path string, maxBytes int64) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", ErrSymlinkedConfig, filepath.Base(path))
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("配置文件不是常规文件: %s", filepath.Base(path))
	}
	if fi.Size() > maxBytes {
		return nil, fmt.Errorf("配置文件体积超过安全限制 (%d bytes)", maxBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("配置文件体积超过安全限制 (%d bytes)", maxBytes)
	}
	return data, nil
}

func readRegularUTF8Preview(path string, maxBytes int) (text string, truncated bool, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "", false, fmt.Errorf("%w: %s", ErrSymlinkedConfig, filepath.Base(path))
	}
	if !fi.Mode().IsRegular() {
		return "", false, fmt.Errorf("目标文件不是常规文件: %s", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)+1))
	if err != nil {
		return "", false, err
	}
	if len(raw) > maxBytes {
		truncated = true
		raw = raw[:maxBytes]
		for len(raw) > 0 && !utf8.Valid(raw) {
			raw = raw[:len(raw)-1]
		}
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n"), truncated, nil
}

func atomicWriteRegularFile(targetPath string, content []byte, perm os.FileMode) error {
	if err := verifyNotSymlinkIfExists(targetPath); err != nil {
		return err
	}
	dir := filepath.Dir(targetPath)
	if err := verifyNotSymlinkIfExists(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	tmpPath := fmt.Sprintf("%s.tmp.%d.%s", targetPath, os.Getpid(), hex.EncodeToString(rnd[:]))
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	writeOK := false
	defer func() {
		_ = f.Close()
		if !writeOK {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := f.Write(content); err != nil {
		return err
	}
	if err := f.Chmod(perm); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := verifyNotSymlinkIfExists(targetPath); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return err
	}
	writeOK = true
	return nil
}

func scanCodexSkillsReadOnly(skillsRoot string) []CodexSkillSummary {
	out := []CodexSkillSummary{}
	fi, err := os.Lstat(skillsRoot)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return out
	}

	collectDir := func(parentDir, scopeLabel string) {
		entries, rErr := os.ReadDir(parentDir)
		if rErr != nil {
			return
		}
		for _, ent := range entries {
			if len(out) >= 128 {
				return
			}
			name := ent.Name()
			if name == "" || strings.HasPrefix(name, ".") {
				continue
			}
			subPath := filepath.Join(parentDir, name)
			sfi, lErr := os.Lstat(subPath)
			if lErr != nil || sfi.Mode()&os.ModeSymlink != 0 || !sfi.IsDir() {
				continue
			}
			skillMD := filepath.Join(subPath, "SKILL.md")
			preview, _, pErr := readRegularUTF8Preview(skillMD, maxSkillPreviewBytes)
			if pErr != nil {
				continue
			}
			// Include skill folder if SKILL.md exists or folder exists directly under skillsRoot
			if preview == "" && scopeLabel != "user" {
				continue
			}
			if preview == "" {
				if _, stErr := os.Lstat(skillMD); stErr != nil {
					// Check if directory contains any markdown or prompt file; otherwise still list user skill dir cleanly
				}
			}
			parsedName, parsedDesc := parseSkillMetadataSummary(name, preview)
			relDir := name
			if scopeLabel == "system" {
				relDir = ".system/" + name
			}
			out = append(out, CodexSkillSummary{
				Name:        parsedName,
				Dir:         relDir,
				Scope:       scopeLabel,
				Description: parsedDesc,
			})
		}
	}

	collectDir(skillsRoot, "user")
	sysDir := filepath.Join(skillsRoot, ".system")
	if sfi, sErr := os.Lstat(sysDir); sErr == nil && sfi.Mode()&os.ModeSymlink == 0 && sfi.IsDir() {
		collectDir(sysDir, "system")
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope == "user"
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func parseSkillMetadataSummary(fallbackName, rawMD string) (name, desc string) {
	name = fallbackName
	s := strings.TrimSpace(rawMD)
	if s == "" {
		return name, ""
	}
	lines := strings.Split(s, "\n")
	idx := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		idx = 1
		for idx < len(lines) {
			ln := strings.TrimSpace(lines[idx])
			if ln == "---" {
				idx++
				break
			}
			if k, v, ok := strings.Cut(ln, ":"); ok {
				key := strings.ToLower(strings.TrimSpace(k))
				val := strings.Trim(strings.TrimSpace(v), `"'`)
				if key == "name" && val != "" && len(val) <= 80 {
					name = val
				} else if key == "description" && val != "" && val != "|" && val != ">" {
					desc = val
				}
			}
			idx++
		}
	}
	if desc == "" {
		for ; idx < len(lines); idx++ {
			ln := strings.TrimSpace(lines[idx])
			if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "```") {
				continue
			}
			desc = ln
			break
		}
	}
	if utf8.RuneCountInString(desc) > 140 {
		runes := []rune(desc)
		desc = string(runes[:140]) + "…"
	}
	return name, desc
}
