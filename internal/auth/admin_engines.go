package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

const (
	EngineAntigravity = "antigravity"
	EngineChatGPT     = "chatgpt"

	ErrCodeAtLeastOneEngineRequired = "err_at_least_one_engine_required"
	ErrCodeEnginePreflightFailed    = "engine_preflight_failed"
)

// ErrAtLeastOneEngineRequired is returned when an update attempts to disable all engines simultaneously.
var ErrAtLeastOneEngineRequired = errors.New("至少需保留一个启用中的平台")

// EngineRuntimeConfig represents the normalized, effective multi-engine configuration.
type EngineRuntimeConfig struct {
	AntigravityEnabled     bool   `json:"antigravityEnabled"`
	ChatGPTEnabled         bool   `json:"chatgptEnabled"`
	DefaultEngine          string `json:"defaultEngine"`
	EffectiveDefaultEngine string `json:"effectiveDefaultEngine"`
	CodexBinPath           string `json:"codexBinPath,omitempty"`
}

// EnabledEngines returns the ordered list of currently enabled engine identifiers.
func (c EngineRuntimeConfig) EnabledEngines() []string {
	out := make([]string, 0, 2)
	if c.AntigravityEnabled {
		out = append(out, EngineAntigravity)
	}
	if c.ChatGPTEnabled {
		out = append(out, EngineChatGPT)
	}
	return out
}

// EnginePreflightResult reports real-time host readiness and takeover state for a single engine.
type EnginePreflightResult struct {
	Engine        string `json:"engine"`
	CanEnable     bool   `json:"canEnable"`
	State         string `json:"state"`                   // "ready" | "installed_idle" | "needs_takeover" | "unavailable"
	TakeoverState string `json:"takeoverState,omitempty"` // "attached" | "unattached_stdio" | "app_closed"
	ReasonCode    string `json:"reasonCode,omitempty"`
	Summary       string `json:"summary"`
	Version       string `json:"version,omitempty"`
	AccountType   string `json:"accountType,omitempty"`
	PlanType      string `json:"planType,omitempty"`
	CheckedAt     int64  `json:"checkedAt,omitempty"`
}

// EnginePreflightFunc probes host readiness for one engine ("antigravity" or "chatgpt") or all engines ("").
type EnginePreflightFunc func(ctx context.Context, engine string, codexBinPath string) map[string]EnginePreflightResult

// EngineTakeoverFunc restarts a standalone stdio ChatGPT.app into the shared Codex daemon and returns fresh preflight.
type EngineTakeoverFunc func(ctx context.Context) (EnginePreflightResult, error)

// EngineConfigChangedFunc notifies the gateway process when engine switches change at runtime.
type EngineConfigChangedFunc func(cfg EngineRuntimeConfig)

func boolPtr(v bool) *bool {
	b := v
	return &b
}

// NormalizeEngineConfig applies the multi-engine migration, non-empty validation/self-healing,
// and default-engine fallback invariants to an AdminConsoleConfig.
//
// When selfHealOnDiskLoad is true (startup disk load), an invalid double-false file is automatically
// healed back to antigravity=true, defaultEngine="antigravity" with a warning log instead of failing boot.
// When selfHealOnDiskLoad is false (API writes), double-false returns ErrAtLeastOneEngineRequired.
func NormalizeEngineConfig(cfg AdminConsoleConfig, selfHealOnDiskLoad bool) (EngineRuntimeConfig, AdminConsoleConfig, bool, error) {
	outCfg := cfg
	mutated := false

	agy := true
	if outCfg.AntigravityEnabled != nil {
		agy = *outCfg.AntigravityEnabled
	}
	chatgpt := false
	if outCfg.ChatGPTEnabled != nil {
		chatgpt = *outCfg.ChatGPTEnabled
	}

	if !agy && !chatgpt {
		if !selfHealOnDiskLoad {
			return EngineRuntimeConfig{}, cfg, false, ErrAtLeastOneEngineRequired
		}
		slog.Warn("[AdminConsole] ⚠️ 检测到配置文件中两个引擎均被禁用，已自动自愈回退为启用 Antigravity")
		agy = true
		chatgpt = false
		outCfg.AntigravityEnabled = boolPtr(true)
		outCfg.ChatGPTEnabled = boolPtr(false)
		outCfg.DefaultEngine = EngineAntigravity
		mutated = true
	}

	def := strings.ToLower(strings.TrimSpace(outCfg.DefaultEngine))
	if def != EngineAntigravity && def != EngineChatGPT {
		def = EngineAntigravity
		if outCfg.DefaultEngine != "" {
			outCfg.DefaultEngine = def
			mutated = true
		}
	}

	effective := def
	if def == EngineAntigravity && !agy && chatgpt {
		def = EngineChatGPT
		effective = EngineChatGPT
		if outCfg.DefaultEngine != EngineChatGPT {
			outCfg.DefaultEngine = EngineChatGPT
			mutated = true
		}
	} else if def == EngineChatGPT && !chatgpt && agy {
		def = EngineAntigravity
		effective = EngineAntigravity
		if outCfg.DefaultEngine != EngineAntigravity {
			outCfg.DefaultEngine = EngineAntigravity
			mutated = true
		}
	} else if outCfg.DefaultEngine == "" {
		outCfg.DefaultEngine = def
	}

	codexBin := strings.TrimSpace(outCfg.CodexBinPath)
	if codexBin != outCfg.CodexBinPath {
		outCfg.CodexBinPath = codexBin
		mutated = true
	}

	rt := EngineRuntimeConfig{
		AntigravityEnabled:     agy,
		ChatGPTEnabled:         chatgpt,
		DefaultEngine:          def,
		EffectiveDefaultEngine: effective,
		CodexBinPath:           codexBin,
	}
	return rt, outCfg, mutated, nil
}

// SetEngineHooks wires live preflight probing, ChatGPT desktop takeover, and in-process hot-toggle callbacks.
func (ac *AdminConsole) SetEngineHooks(
	preflightFn EnginePreflightFunc,
	takeoverFn EngineTakeoverFunc,
	onChangedFn EngineConfigChangedFunc,
) {
	if ac == nil {
		return
	}
	ac.mu.Lock()
	ac.preflightFn = preflightFn
	ac.takeoverFn = takeoverFn
	ac.onEngineChanged = onChangedFn
	ac.mu.Unlock()
}

// EngineConfig returns the current normalized engine runtime configuration.
func (ac *AdminConsole) EngineConfig() EngineRuntimeConfig {
	if ac == nil {
		rt, _, _, _ := NormalizeEngineConfig(AdminConsoleConfig{}, true)
		return rt
	}
	ac.mu.RLock()
	cfg := ac.cfg
	ac.mu.RUnlock()
	rt, _, _, _ := NormalizeEngineConfig(cfg, true)
	return rt
}

func (ac *AdminConsole) runPreflightSnapshot(ctx context.Context, engine string, codexBinPath string) map[string]EnginePreflightResult {
	ac.mu.RLock()
	fn := ac.preflightFn
	if strings.TrimSpace(codexBinPath) == "" {
		codexBinPath = strings.TrimSpace(ac.cfg.CodexBinPath)
	}
	ac.mu.RUnlock()
	if fn == nil {
		return map[string]EnginePreflightResult{}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	res := fn(ctx, engine, codexBinPath)
	if res == nil {
		return map[string]EnginePreflightResult{}
	}
	return res
}

func (ac *AdminConsole) handleEnginesPreflight(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, r.Method == http.MethodPost) {
		return
	}

	engine := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("engine")))
	codexBin := strings.TrimSpace(r.URL.Query().Get("codexBinPath"))
	if r.Method == http.MethodPost && r.Body != nil {
		var body struct {
			Engine       string `json:"engine"`
			CodexBinPath string `json:"codexBinPath"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body)
		if engine == "" {
			engine = strings.ToLower(strings.TrimSpace(body.Engine))
		}
		if codexBin == "" {
			codexBin = strings.TrimSpace(body.CodexBinPath)
		}
	}
	if engine != "" && engine != EngineAntigravity && engine != EngineChatGPT {
		writeAdminJSON(w, http.StatusBadRequest, map[string]any{
			"code":  "invalid_engine",
			"error": "未知平台标识，仅支持 antigravity 或 chatgpt",
		})
		return
	}

	results := ac.runPreflightSnapshot(r.Context(), engine, codexBin)
	resp := map[string]any{
		"ok":        true,
		"engines":   ac.EngineConfig(),
		"preflight": results,
	}
	if engine != "" {
		if single, ok := results[engine]; ok {
			resp["result"] = single
		}
	}
	writeAdminJSON(w, http.StatusOK, resp)
}

func (ac *AdminConsole) handleChatGPTTakeover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}
	ac.mu.RLock()
	fn := ac.takeoverFn
	ac.mu.RUnlock()
	if fn == nil {
		writeAdminJSON(w, http.StatusServiceUnavailable, map[string]any{
			"code":  "takeover_unavailable",
			"error": "当前网关未挂载 ChatGPT · Codex 接管控制器",
		})
		return
	}

	res, err := fn(r.Context())
	if err != nil {
		writeAdminJSON(w, http.StatusInternalServerError, map[string]any{
			"code":      "takeover_failed",
			"error":     err.Error(),
			"preflight": res,
		})
		return
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"preflight": res,
	})
}
