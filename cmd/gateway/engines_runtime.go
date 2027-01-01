package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/codex"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/power"
	"antigravity-mobile/internal/proxy"
)

type engineRuntimeDeps struct {
	RootCtx         context.Context
	Headless        bool
	CLIFlag         bool
	PreferCLI       bool
	CLIBinPath      string
	DataDir         string
	LocalBridgeHost string
	LocalBridgePort int
	Inspector       *inspector.Inspector
	Proxy           *proxy.Proxy
	Notifier        *notifier.Notifier
	PowerGuard      *power.Guard
	Version         string
	QuotaEnabled    bool
	LaunchctlRunner func(ctx context.Context, set bool) error
}

// engineRuntimeController manages on-demand lifecycle start/stop of Antigravity and ChatGPT · Codex
// background components, preflight hooks, and aggregated multi-engine status snapshots.
type engineRuntimeController struct {
	deps     engineRuntimeDeps
	codexSvc *codex.Service
	cfgSnap  atomic.Pointer[auth.EngineRuntimeConfig]

	mu           sync.RWMutex
	cfg          auth.EngineRuntimeConfig
	agyRunning   bool
	agyCancel    context.CancelFunc
	cliSup       *inspector.CLISupervisor
	watcher      *notifier.Watcher
	quotaAlerter *cockpit.QuotaAlerterHandle
	wantWatcher  bool
}

func newEngineRuntimeController(deps engineRuntimeDeps, initialCfg auth.EngineRuntimeConfig) *engineRuntimeController {
	if deps.RootCtx == nil {
		deps.RootCtx = context.Background()
	}
	ctrl := &engineRuntimeController{
		deps: deps,
		cfg:  initialCfg,
	}
	snap := initialCfg
	ctrl.cfgSnap.Store(&snap)

	autoRestartDaemon := false
	for _, envKey := range []string{"MGY_CODEX_AUTO_RESTART_DAEMON", "MULTIGRAVITY_CODEX_AUTO_RESTART_DAEMON"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(envKey))) {
		case "1", "true", "on", "yes":
			autoRestartDaemon = true
		}
	}

	ctrl.codexSvc = codex.NewService(codex.ServiceConfig{
		CodexBinPath:             initialCfg.CodexBinPath,
		DataDir:                  deps.DataDir,
		LocalBridgeHost:          deps.LocalBridgeHost,
		LocalBridgePort:          deps.LocalBridgePort,
		GatewayVersion:           deps.Version,
		LaunchctlRunner:          deps.LaunchctlRunner,
		DisableAutoRestartDaemon: !autoRestartDaemon,
		OnActivityChange: func(active bool) {
			if deps.PowerGuard != nil {
				deps.PowerGuard.SetSourceActive(auth.EngineChatGPT, active)
			}
		},
		OnAlertDedup: func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string) {
			if deps.Notifier != nil {
				if err := deps.Notifier.NotifyEngineTaskEvent(notifier.EngineTaskNotification{
					Engine:       auth.EngineChatGPT,
					Kind:         kind,
					RawThreadID:  rawThreadID,
					SessionTitle: threadTitle,
					Summary:      summary,
					StepCount:    stepCount,
					IsHighRisk:   isHighRisk,
					DedupSuffix:  dedupKey,
					SourceNodeID: "local",
				}); err != nil {
					slog.Warn("[Codex] push alert failed", "kind", kind, "thread_id", rawThreadID, "err", err)
				}
			}
		},
		OnDismissApproval: func(rawThreadID, approvalKey string) {
			if deps.Notifier != nil {
				_ = deps.Notifier.NotifyDismissApproval(codex.FormatCascadeID(rawThreadID), approvalKey)
			}
		},
	})

	if deps.Proxy != nil {
		if deps.Notifier != nil {
			deps.Proxy.SetNotificationSink(deps.Notifier)
		}
		deps.Proxy.SetEnginesStatusProvider(ctrl.BuildEnginesStatus)
		deps.Proxy.SetAntigravityEngineEnabled(initialCfg.AntigravityEnabled)
	}
	if !initialCfg.AntigravityEnabled && deps.Inspector != nil {
		deps.Inspector.Stop()
	}
	return ctrl
}

func (c *engineRuntimeController) CodexService() *codex.Service {
	if c == nil {
		return nil
	}
	return c.codexSvc
}

func (c *engineRuntimeController) Config() auth.EngineRuntimeConfig {
	if c == nil {
		rt, _, _, _ := auth.NormalizeEngineConfig(auth.AdminConsoleConfig{}, true)
		return rt
	}
	if snap := c.cfgSnap.Load(); snap != nil {
		return *snap
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfg
}

func (c *engineRuntimeController) EnabledEngines() []string {
	return c.Config().EnabledEngines()
}

func (c *engineRuntimeController) ActiveQuotaAlerter() *cockpit.QuotaAlerterHandle {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.quotaAlerter
}

func (c *engineRuntimeController) CLISupervisor() *inspector.CLISupervisor {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cliSup
}

// RequestAntigravityWatcher marks that the Antigravity notification/sleep watcher is desired
// whenever Antigravity is enabled, and starts it immediately if Antigravity is already running.
func (c *engineRuntimeController) RequestAntigravityWatcher() {
	if c == nil || c.deps.Headless {
		return
	}
	c.mu.Lock()
	c.wantWatcher = true
	canStartNow := c.agyRunning && c.watcher == nil && c.agyCancel != nil
	c.mu.Unlock()
	if canStartNow {
		c.ApplyConfig(c.Config())
	}
}

// ApplyConfig reconciles running background services to match the given EngineRuntimeConfig.
func (c *engineRuntimeController) ApplyConfig(next auth.EngineRuntimeConfig) {
	if c == nil {
		return
	}

	c.mu.Lock()
	c.cfg = next
	snap := next
	c.cfgSnap.Store(&snap)
	if c.codexSvc != nil {
		c.codexSvc.SetCodexBinPath(next.CodexBinPath)
	}

	if !c.deps.Headless {
		if next.AntigravityEnabled {
			c.startAntigravityLocked()
		} else {
			c.stopAntigravityLocked()
		}
	}
	c.mu.Unlock()

	if !c.deps.Headless && c.codexSvc != nil {
		if next.ChatGPTEnabled {
			if err := c.codexSvc.Start(c.deps.RootCtx); err != nil {
				slog.Warn("[Engines] failed to start ChatGPT · Codex engine", "err", err)
			}
		} else if c.codexSvc.IsEnabled() {
			c.codexSvc.DisableAndStop()
		}
	}
}

func (c *engineRuntimeController) startAntigravityLocked() {
	if c.deps.Proxy != nil {
		c.deps.Proxy.SetAntigravityEngineEnabled(true)
	}
	agyCtx := c.deps.RootCtx
	if !c.agyRunning {
		var cancel context.CancelFunc
		agyCtx, cancel = context.WithCancel(c.deps.RootCtx)
		c.agyCancel = cancel
		c.agyRunning = true

		if c.deps.Inspector != nil {
			c.deps.Inspector.Start()
		}
		if c.deps.CLIFlag && c.deps.Inspector != nil {
			cliSup := inspector.NewCLISupervisor(inspector.CLISupervisorConfig{
				BinaryPath: c.deps.CLIBinPath,
				PreferCLI:  c.deps.PreferCLI,
				Inspector:  c.deps.Inspector,
			})
			c.deps.Inspector.SetManagedCandidateProvider(cliSup.ManagedCandidate)
			cliSup.Start(agyCtx)
			c.cliSup = cliSup
		}
		if c.deps.Proxy != nil {
			c.deps.Proxy.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
				Headless:           c.deps.Headless,
				CLISupervisor:      c.cliSup,
				DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
			})
			go c.deps.Proxy.StartDesktopFocusWatcher(agyCtx)
		}
		if err := cockpit.EnsureCockpitAntigravityConfig(); err != nil {
			slog.Info("[Cockpit] Note: EnsureCockpitAntigravityConfig", "err", err)
		}
		if c.deps.QuotaEnabled && c.deps.Notifier != nil && c.deps.Proxy != nil {
			c.quotaAlerter = c.startQuotaAlerterWithCtxLocked(agyCtx)
		}
		c.ensureWatcherWithCtxLocked(agyCtx)
		slog.Info("[Engines] Antigravity 后台组件已启用")
		return
	}
	// Already running; if RequestAntigravityWatcher flipped wantWatcher=true later, ensure watcher is started.
	if c.watcher == nil && c.wantWatcher {
		// Create a child context tied to existing agyCancel cycle by re-checking root.
		wCtx, prevCancel := context.WithCancel(c.deps.RootCtx)
		oldCancel := c.agyCancel
		c.agyCancel = func() {
			prevCancel()
			if oldCancel != nil {
				oldCancel()
			}
		}
		c.ensureWatcherWithCtxLocked(wCtx)
	}
}

func (c *engineRuntimeController) ensureWatcherWithCtxLocked(agyCtx context.Context) {
	if c.watcher != nil || !c.wantWatcher || c.deps.Proxy == nil || c.deps.Notifier == nil {
		return
	}
	c.deps.Proxy.SetNotificationSink(c.deps.Notifier)
	w := notifier.NewWatcher(c.deps.Proxy, c.deps.Notifier)
	if c.deps.PowerGuard != nil {
		pg := c.deps.PowerGuard
		w.SetOnActivityChange(func(active bool) {
			pg.SetSourceActive(auth.EngineAntigravity, active)
		})
	}
	w.Start(agyCtx)
	c.watcher = w
}

func (c *engineRuntimeController) startQuotaAlerterWithCtxLocked(agyCtx context.Context) *cockpit.QuotaAlerterHandle {
	p := c.deps.Proxy
	notif := c.deps.Notifier
	insp := c.deps.Inspector

	alertCfg := cockpit.QuotaAlertConfigFromEnv()
	alertCfg.StatePath = filepath.Join(config.GetDataDir(), "quota_alert_state.json")
	alertCfg.LiveEmail = func() string {
		email, _, _ := p.GetActiveUserStatus()
		return email
	}
	alertCfg.FetchQuota = func() (*cockpit.CockpitQuotaResponse, string, error) {
		resp, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(p, false)
		if err != nil || !hasLive {
			return nil, "", err
		}
		return resp, liveEmail, nil
	}
	alertCfg.Notify = func(a cockpit.QuotaAlert) {
		if err := notif.NotifyQuotaAlertLocalized(a.Level, a.StateKey, a.Title, a.Body, a.Localize); err != nil {
			slog.Warn("[QuotaAlert] push failed", "err", err)
		}
	}
	alertCfg.OnSnapshot = func(q *cockpit.CockpitQuotaResponse, liveEmail string) {
		p.ObserveLiveAccountEmail(liveEmail)
		cockpit.EvaluateAutoSwitch(q, liveEmail, cockpit.AutoSwitchRuntime{
			IsBusy: func() bool {
				c.mu.RLock()
				w := c.watcher
				c.mu.RUnlock()
				if w == nil {
					return false
				}
				_, idle := w.IdleSince()
				return !idle
			},
			SwitchAccount: func(accountID string) error {
				if err := cockpit.SwitchAccount(accountID); err != nil {
					return err
				}
				if insp != nil {
					insp.ResetBackoff()
					insp.ForceScan()
				}
				p.FinalizeAccountSwitch(agyCtx, accountID, "auto_switch")
				return nil
			},
			Notify: alertCfg.Notify,
		})
	}
	return cockpit.StartQuotaAlerter(agyCtx, alertCfg)
}

func (c *engineRuntimeController) stopAntigravityLocked() {
	if c.deps.Proxy != nil {
		c.deps.Proxy.SetAntigravityEngineEnabled(false)
	}
	if !c.agyRunning {
		if c.deps.Inspector != nil {
			c.deps.Inspector.SetManagedCandidateProvider(nil)
			c.deps.Inspector.Stop()
		}
		if c.deps.Proxy != nil {
			c.deps.Proxy.ClearUpstream()
		}
		return
	}
	c.agyRunning = false
	if c.agyCancel != nil {
		c.agyCancel()
		c.agyCancel = nil
	}
	if c.deps.Inspector != nil {
		c.deps.Inspector.SetManagedCandidateProvider(nil)
		c.deps.Inspector.Stop()
	}
	if c.cliSup != nil {
		c.cliSup.Stop()
		c.cliSup = nil
	}
	if c.deps.Proxy != nil {
		c.deps.Proxy.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
			Headless:           c.deps.Headless,
			CLISupervisor:      nil,
			DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
		})
		c.deps.Proxy.ClearUpstream()
	}
	c.watcher = nil
	c.quotaAlerter = nil
	if c.deps.PowerGuard != nil {
		c.deps.PowerGuard.SetSourceActive(auth.EngineAntigravity, false)
	}
	slog.Info("[Engines] Antigravity 后台轮询组件已停止")
}

// Shutdown cleanly stops all active engine supervisors on gateway process exit
// without clearing persistent macOS launchctl user-session environment variables.
func (c *engineRuntimeController) Shutdown() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.stopAntigravityLocked()
	c.mu.Unlock()
	if c.codexSvc != nil {
		c.codexSvc.Stop()
	}
}

// Preflight implements auth.EnginePreflightFunc for /admin.
func (c *engineRuntimeController) Preflight(ctx context.Context, engine string, codexBinOverride string) map[string]auth.EnginePreflightResult {
	out := make(map[string]auth.EnginePreflightResult, 2)
	target := strings.ToLower(strings.TrimSpace(engine))
	if target == "" || target == auth.EngineAntigravity {
		var disc inspector.UpstreamDiscoverer
		if c.deps.Inspector != nil {
			disc = c.deps.Inspector
		}
		out[auth.EngineAntigravity] = inspector.ProbeAntigravityPreflight(disc, c.deps.CLIBinPath)
	}
	if target == "" || target == auth.EngineChatGPT {
		if c.codexSvc != nil {
			out[auth.EngineChatGPT] = c.codexSvc.Preflight(ctx, codexBinOverride)
		} else {
			out[auth.EngineChatGPT] = codex.ProbePreflight(ctx, codex.PreflightOptions{
				CodexBinPath: codexBinOverride,
			})
		}
	}
	return out
}

// TakeoverChatGPT implements auth.EngineTakeoverFunc for POST /api/v1/admin/engines/chatgpt/takeover.
func (c *engineRuntimeController) TakeoverChatGPT(ctx context.Context) (auth.EnginePreflightResult, error) {
	if c == nil || c.codexSvc == nil {
		return auth.EnginePreflightResult{
			Engine:    auth.EngineChatGPT,
			CanEnable: false,
			State:     "unavailable",
			Summary:   "Codex 服务未初始化",
		}, codex.ErrServiceUnavailable
	}
	return c.codexSvc.TakeoverDesktop(ctx)
}

// BuildEnginesStatus constructs the structured `engines` snapshot for /gateway/status and /gateway/events.
func (c *engineRuntimeController) BuildEnginesStatus() *proxy.GatewayEnginesStatus {
	cfg := c.Config()

	agyHealthy := false
	if cfg.AntigravityEnabled && c.deps.Inspector != nil {
		if cur := c.deps.Inspector.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			agyHealthy = true
		}
	}

	var cxSnap codex.StatusSnapshot
	if c.codexSvc != nil && cfg.ChatGPTEnabled {
		cxSnap = c.codexSvc.Status(nil)
	}

	return &proxy.GatewayEnginesStatus{
		EnabledEngines: cfg.EnabledEngines(),
		DefaultEngine:  cfg.EffectiveDefaultEngine,
		Antigravity: proxy.GatewayAntigravityEngine{
			Enabled: cfg.AntigravityEnabled,
			Healthy: agyHealthy,
		},
		ChatGPT: proxy.GatewayChatGPTEngine{
			Enabled:          cfg.ChatGPTEnabled,
			Healthy:          cfg.ChatGPTEnabled && cxSnap.Healthy,
			TakeoverState:    cxSnap.TakeoverState,
			PendingApprovals: cxSnap.PendingApprovalsCount,
			RunningCount:     cxSnap.ActiveTurnsCount,
			Version:          cxSnap.Version,
		},
	}
}
