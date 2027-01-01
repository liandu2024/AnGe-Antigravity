package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/macosapp"
)

var ErrServiceUnavailable = errors.New("codex engine is not connected")
var ErrSteerOutcomeUnknown = errors.New("turn_steer_outcome_unknown")

// PartialThreadCreatedError is returned by StartThread when thread/start succeeded (`Thread.ID != ""`)
// while the initial turn/start failed or timed out with unknown outcome (C04), allowing the client to
// recover into the created thread instead of creating duplicate threads on retry.
type PartialThreadCreatedError struct {
	Thread *ThreadDetail
	Err    error
}

func (e *PartialThreadCreatedError) Error() string {
	if e == nil || e.Err == nil {
		return "thread created but initial turn failed"
	}
	return e.Err.Error()
}

func (e *PartialThreadCreatedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ServiceConfig configures the supervised ChatGPT / Codex engine service.
type ServiceConfig struct {
	CodexBinPath     string
	CodexHome        string
	HomeDir          string
	DataDir          string
	LocalBridgeHost  string
	LocalBridgePort  int
	GOOS             string
	ChatGPTAppPath           string
	GatewayVersion           string
	SentinelInterval         time.Duration
	DisableAutoRestartDaemon bool // never run `codex app-server daemon restart` automatically on startup/upgrade sentinel

	OnActivityChange  func(active bool)
	OnAlert           func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool)
	OnAlertDedup      func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string)
	OnDismissApproval func(rawThreadID, approvalKey string)
	OnStatusChanged   func()

	// Optional test seams (nil uses production OS implementations).
	LaunchctlRunner        func(ctx context.Context, set bool) error
	LaunchctlEnvRunner     func(ctx context.Context, set bool, env map[string]string) error
	ProcessLister          func(ctx context.Context) ([]ProcessEntry, error)
	ProcessVerifier        func(ctx context.Context, entry ProcessEntry, expectedExe string) error
	DesktopQuitter         func(ctx context.Context, appBundle string, mainPIDs []int) error
	DesktopOpener          func(ctx context.Context, appBundle string) error
	UnixSocketDialer       func(ctx context.Context, sockPath string) (net.Conn, error)
	AppleScriptQuitter     func(ctx context.Context, appBundle string) error
	ProcessSignaler        func(pid int, sig syscall.Signal) error
	QuitGraceTimeout       time.Duration
	QuitPollInterval       time.Duration
	QuitPostTermWait       time.Duration
	TakeoverVerifyTimeout  time.Duration
	TakeoverVerifyInterval time.Duration
	TakeoverStableWindow   time.Duration
}

// Service supervises the shared `codex app-server daemon`, maintains the `proxy --sock`
// JSON-RPC 2.0 connection, monitors Sparkle bundle updates, and serves REST/WS requests.
const (
	loadedThreadsShortTTL         = 400 * time.Millisecond
	threadsHotCacheFreshTTL       = 2500 * time.Millisecond
	threadsHotCachePrewarmLimit   = 50
	threadsBgRefreshTimeout       = 15 * time.Second
	threadsBgFailCooldown         = 10 * time.Second
	bootstrapTotalTimeout         = 15 * time.Second
	bootstrapThreadReadTimeout    = 3500 * time.Millisecond
	bootstrapAccountReadTimeout   = 2 * time.Second
	rateLimitsReadTimeout         = 10 * time.Second
	rateLimitsAutoRefreshCooldown = 15 * time.Second
	rateLimitsStaleTTL            = 5 * time.Minute
	maxLoadedListPages            = 64
	calibrationRetryDelay         = 1 * time.Second

	NoProjectSentinel       = "outside-of-project"
	NoProjectScratchDirName = "codex-scratch"
)

// largeRolloutBootstrapThresholdBytes guards background bootstrap calibration against pulling
// large histories over the single shared RPC WebSocket for idle threads.
// oversizedRolloutThresholdBytes marks truly huge rollouts (>=32 MiB) as oversized proactively
// so they never risk exceeding the 64 MiB WebSocket safety ceiling.
var (
	largeRolloutBootstrapThresholdBytes int64 = 8 << 20  // 8 MiB
	oversizedRolloutThresholdBytes      int64 = 32 << 20 // 32 MiB
)

type listThreadsFlight struct {
	done       chan struct{}
	data       []ThreadDetail
	nextCursor string
	err        error
}

type resumeThreadFlight struct {
	done    chan struct{}
	waiters int
	cancel  context.CancelFunc
	thread  ThreadDetail
	err     error
}

type Service struct {
	cfg   ServiceConfig
	state *StateStore

	nextSubmissionSeq         atomic.Uint64
	takeoverRefreshing        atomic.Bool
	bridgeActiveConns         atomic.Int64
	bridgeLastConnectedUnixMs atomic.Int64

	bridgeKeyMu  sync.Mutex
	bridgeKeyHex string

	taskReadsMu     sync.Mutex
	taskReadsLoaded bool
	taskReads       TaskReadsSnapshot
	userTaskReads   map[string]*TaskReadsSnapshot

	authMu       sync.RWMutex
	usersStore   *auth.UsersStore
	sessionStore *auth.SessionStore

	mu                      sync.RWMutex
	enabled                 bool
	running                 bool
	cancel                  context.CancelFunc
	connRootCtx             context.Context
	calibRetryCancel        context.CancelFunc
	calibFailStreak         int
	loopDone                chan struct{}
	reconnectCh             chan bool // true => also restart daemon before reconnecting proxy
	conn                    *rpcConn
	resolvedBinPath         string
	codexVersion            string
	daemonVersion           string
	attemptedAlignSig       string
	lastError               string
	reasonCode              string
	takeoverState           string
	drainingForUpgrade      bool
	binModTime              time.Time
	binSize                 int64
	sockInode               uint64
	account                 *AccountInfo
	rateLimits              *RateLimitsSnapshot
	rateLimitsRefreshing    chan struct{}
	quotaGeneration         uint64
	quotaRolloutNotBeforeMs int64
	rateLimitsLastAttemptAt time.Time
	oversizedThreads        map[string]bool

	idleReconcileMu           sync.Mutex
	idleReconciling           map[string]bool
	idleReconcileTimers       map[string]*time.Timer
	idleReconcileDelay        time.Duration
	finalAnswerReconcileDelay time.Duration

	listMu                 sync.Mutex
	listFlights            map[string]*listThreadsFlight
	loadedListConn         *rpcConn
	loadedListFetchedAt    time.Time
	threadsCacheConn       *rpcConn
	threadsCacheData       []ThreadDetail
	threadsCacheNextCursor string
	threadsCacheLimit      int
	threadsCacheAt         time.Time
	threadsCacheValid      bool
	threadsCacheDirty      bool
	threadsBgRefreshing    bool
	threadsBgLastFailedAt  time.Time
	threadsBgLastFailConn  *rpcConn

	resumeMu      sync.Mutex
	resumeFlights map[string]*resumeThreadFlight

	subagentProbeMu    sync.Mutex
	subagentProbeCache map[string]bool

	autoTitleMu        sync.Mutex
	autoTitleGen       func(ctx context.Context, prompt string) (string, bool)
	autoTitleAttempted map[string]bool
	autoTitleNamed     map[string]bool
}

// NewService creates a new Codex engine service (initially stopped until Start is called).
func NewService(cfg ServiceConfig) *Service {
	if strings.TrimSpace(cfg.GOOS) == "" {
		cfg.GOOS = runtime.GOOS
	}
	if strings.TrimSpace(cfg.GatewayVersion) == "" {
		cfg.GatewayVersion = "1.8.0"
	}
	if cfg.SentinelInterval <= 0 {
		cfg.SentinelInterval = 15 * time.Second
	}

	s := &Service{
		cfg:                cfg,
		takeoverState:      TakeoverAppClosed,
		reconnectCh:        make(chan bool, 1),
		oversizedThreads:   make(map[string]bool),
		listFlights:        make(map[string]*listThreadsFlight),
		resumeFlights:      make(map[string]*resumeThreadFlight),
		autoTitleAttempted: make(map[string]bool),
		autoTitleNamed:     make(map[string]bool),
	}
	s.state = NewStateStore(StateCallbacks{
		OnActivityChange:  cfg.OnActivityChange,
		OnAlert:           cfg.OnAlert,
		OnAlertDedup:      cfg.OnAlertDedup,
		OnDismissApproval: cfg.OnDismissApproval,
		OnStatusChanged: func() {
			s.broadcastStatusChanged()
			s.maybeFinishDraining()
			if cfg.OnStatusChanged != nil {
				cfg.OnStatusChanged()
			}
		},
		OnAllTurnsIdle:      s.onAllTurnsIdle,
		OnNewThread:         s.onNewThreadObserved,
		OnThreadsDirty:      s.markThreadsCacheDirtyAndRefresh,
		CheckSubagentThread: s.isThreadSubagentFallback,
	})
	return s
}

// State returns the underlying StateStore.
func (s *Service) State() *StateStore {
	return s.state
}

// SetAutoTitleGenerator registers a callback that generates concise ChatGPT.app-style short titles
// for newly created or recent unnamed long Codex conversations, persisting via thread/name/set.
func (s *Service) SetAutoTitleGenerator(fn func(ctx context.Context, prompt string) (string, bool)) {
	if s == nil {
		return
	}
	s.autoTitleMu.Lock()
	s.autoTitleGen = fn
	s.autoTitleMu.Unlock()
}

func (s *Service) markThreadExplicitlyNamed(rawID string) {
	if s == nil || rawID == "" {
		return
	}
	s.autoTitleMu.Lock()
	if s.autoTitleNamed == nil {
		s.autoTitleNamed = make(map[string]bool)
	}
	if s.autoTitleAttempted == nil {
		s.autoTitleAttempted = make(map[string]bool)
	}
	s.autoTitleNamed[rawID] = true
	s.autoTitleAttempted[rawID] = true
	s.autoTitleMu.Unlock()
}

func (s *Service) hasCachedThreadName(rawID string) bool {
	if s == nil || rawID == "" {
		return false
	}
	s.listMu.Lock()
	defer s.listMu.Unlock()
	if !s.threadsCacheValid {
		return false
	}
	for i := range s.threadsCacheData {
		if RawThreadID(s.threadsCacheData[i].ID) == rawID {
			return strings.TrimSpace(s.threadsCacheData[i].Name) != ""
		}
	}
	return false
}

func extractTextFromTurnInputs(inputs []TurnInputItem) string {
	var parts []string
	for _, it := range inputs {
		if it.Type == "text" {
			if txt := strings.TrimSpace(it.Text); txt != "" {
				parts = append(parts, txt)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func (s *Service) scheduleAutoThreadTitle(threadID, rawPrompt string) {
	if s == nil {
		return
	}
	rawID := RawThreadID(threadID)
	prompt := strings.TrimSpace(rawPrompt)
	if rawID == "" || prompt == "" {
		return
	}
	s.autoTitleMu.Lock()
	gen := s.autoTitleGen
	if gen == nil || s.autoTitleNamed[rawID] || s.autoTitleAttempted[rawID] {
		s.autoTitleMu.Unlock()
		return
	}
	if s.autoTitleAttempted == nil {
		s.autoTitleAttempted = make(map[string]bool)
	}
	s.autoTitleAttempted[rawID] = true
	s.autoTitleMu.Unlock()

	if s.hasCachedThreadName(rawID) {
		s.markThreadExplicitlyNamed(rawID)
		return
	}

	go func() {
		genCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		shortTitle, ok := gen(genCtx, prompt)
		shortTitle = strings.TrimSpace(shortTitle)
		if !ok || shortTitle == "" {
			return
		}
		// Never overwrite if the user or native ChatGPT.app named this thread while generation ran.
		s.autoTitleMu.Lock()
		alreadyNamed := s.autoTitleNamed[rawID]
		s.autoTitleMu.Unlock()
		if alreadyNamed || s.hasCachedThreadName(rawID) {
			return
		}
		renameCtx, rCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer rCancel()
		if err := s.RenameThread(renameCtx, rawID, shortTitle); err != nil {
			slog.Warn("[Codex] auto short title rename failed", "threadId", rawID, "err", err)
			return
		}
		slog.Info("[Codex] auto-titled conversation", "threadId", rawID, "title", shortTitle)
	}()
}

// maybeAutoTitleRecentLongThreads gently backfills concise short titles for recent (<24h)
// unnamed conversations whose raw preview exceeds 36 runes (e.g. long voice transcripts).
func (s *Service) maybeAutoTitleRecentLongThreads(threads []ThreadDetail) {
	if s == nil || len(threads) == 0 {
		return
	}
	s.autoTitleMu.Lock()
	hasGen := s.autoTitleGen != nil
	s.autoTitleMu.Unlock()
	if !hasGen {
		return
	}
	cutoffMs := time.Now().Add(-24 * time.Hour).UnixMilli()
	scheduled := 0
	for i := range threads {
		if scheduled >= 2 {
			break
		}
		t := &threads[i]
		rawID := RawThreadID(t.ID)
		if rawID == "" {
			continue
		}
		if strings.TrimSpace(t.Name) != "" {
			s.markThreadExplicitlyNamed(rawID)
			continue
		}
		preview := strings.TrimSpace(t.Preview)
		if utf8.RuneCountInString(preview) <= 36 {
			continue
		}
		if ts := threadLastActivityMs(t); ts > 0 && ts < cutoffMs {
			continue
		}
		s.autoTitleMu.Lock()
		skip := s.autoTitleNamed[rawID] || s.autoTitleAttempted[rawID]
		s.autoTitleMu.Unlock()
		if skip {
			continue
		}
		s.scheduleAutoThreadTitle(rawID, preview)
		scheduled++
	}
}

// DroppedAlertCount returns the number of alert notifications evicted due to bounded queue saturation.
func (s *Service) DroppedAlertCount() uint64 {
	if s == nil || s.state == nil {
		return 0
	}
	return s.state.DroppedAlertCount()
}

// FlushAlerts waits until all currently queued alert notifications finish delivering.
func (s *Service) FlushAlerts(ctx context.Context) error {
	if s == nil || s.state == nil {
		return nil
	}
	return s.state.FlushAlerts(ctx)
}

// SetCodexBinPath updates an explicit codex binary path override from /admin.
func (s *Service) SetCodexBinPath(binPath string) {
	clean := strings.TrimSpace(binPath)
	s.mu.Lock()
	changed := s.cfg.CodexBinPath != clean
	s.cfg.CodexBinPath = clean
	if changed {
		s.attemptedAlignSig = ""
	}
	running := s.running
	s.mu.Unlock()
	if changed && running {
		s.triggerReconnect(false)
	}
}

// IsEnabled reports whether the ChatGPT / Codex engine is currently enabled.
func (s *Service) IsEnabled() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enabled
}

// IsHealthy reports whether the engine is enabled and actively connected to the shared Codex daemon.
func (s *Service) IsHealthy() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enabled && s.conn != nil
}

// Start enables and launches the shared daemon supervisor and Sparkle upgrade sentinel.
func (s *Service) Start(parentCtx context.Context) error {
	if s == nil {
		return nil
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	s.state.StartAlerts()
	s.mu.Lock()
	s.enabled = true
	if s.running {
		s.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})
	s.running = true
	s.cancel = cancel
	s.loopDone = done
	s.reconnectCh = make(chan bool, 1)
	s.mu.Unlock()

	if err := s.setLaunchctlEnv(ctx, true); err != nil {
		slog.Warn("[Codex] launchctl setenv warning", "engine", EngineName, "err", err)
	}
	if err := s.ensureControlDir(); err != nil {
		slog.Warn("[Codex] app-server-control directory check failed", "engine", EngineName, "err", err)
	}

	go s.runSupervisor(ctx, done)
	return nil
}

func (s *Service) cancelCalibrationRetry() {
	if s == nil {
		return
	}
	s.mu.Lock()
	fn := s.calibRetryCancel
	s.calibRetryCancel = nil
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (s *Service) scheduleCalibrationRetry(_ context.Context, conn *rpcConn) {
	if s == nil || conn == nil || conn.isClosed() {
		return
	}
	s.mu.Lock()
	if !s.running || s.conn != conn {
		s.mu.Unlock()
		return
	}
	if s.calibRetryCancel != nil {
		s.calibRetryCancel()
		s.calibRetryCancel = nil
	}
	baseCtx := s.connRootCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	rCtx, rCancel := context.WithCancel(baseCtx)
	s.calibRetryCancel = rCancel
	s.calibFailStreak++
	streak := s.calibFailStreak
	s.mu.Unlock()

	delay := calibrationRetryDelay
	if streak >= 3 {
		shift := min(streak-2, 4) // 2x, 4x, 8x, 16x (capped at 15x below)
		mult := min(1<<shift, 15)
		delay = time.Duration(mult) * calibrationRetryDelay
	}

	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-rCtx.Done():
			return
		case <-conn.Done():
			return
		case <-timer.C:
		}
		if rCtx.Err() != nil || !s.isCurrentConn(conn) || s.state.IsActivityCalibrated() {
			return
		}
		s.bootstrapConnectedState(rCtx, conn)
	}()
}

// Stop cleanly terminates the `proxy --sock` child process and background loops WITHOUT unsetting
// launchctl environment variables (preserving desktop daemon attachment across `aggy service restart`).
func (s *Service) Stop() {
	if s == nil {
		return
	}
	s.cancelCalibrationRetry()
	s.mu.Lock()
	if !s.running {
		s.connRootCtx = nil
		s.mu.Unlock()
		if s.state != nil {
			s.state.Close()
		}
		return
	}
	cancel := s.cancel
	done := s.loopDone
	conn := s.conn
	s.running = false
	s.cancel = nil
	s.connRootCtx = nil
	s.conn = nil
	s.drainingForUpgrade = false
	s.mu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	s.state.ResetSessionState()
	s.state.Close()
}

// DisableAndStop is called when the administrator explicitly disables ChatGPT · Codex in `/admin`:
// it stops the proxy supervisor and restores the launch environment owned by this bridge.
func (s *Service) DisableAndStop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.enabled = false
	s.mu.Unlock()

	s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.setLaunchctlEnv(ctx, false); err != nil {
		slog.Warn("[Codex] launchctl restore warning", "engine", EngineName, "err", err)
	}
	s.broadcastStatusChanged()
}

// Preflight runs a live 4-step readiness and takeover probe using this Service's configuration.
func (s *Service) Preflight(ctx context.Context, overrideBinPath string) auth.EnginePreflightResult {
	s.mu.RLock()
	binPath := strings.TrimSpace(overrideBinPath)
	if binPath == "" {
		binPath = s.cfg.CodexBinPath
	}
	var cachedAcc *AccountInfo
	if s.conn != nil && s.account != nil {
		cp := *s.account
		cachedAcc = &cp
	}
	cachedVer := ""
	if s.conn != nil && s.codexVersion != "" && binPath == s.cfg.CodexBinPath {
		cachedVer = s.codexVersion
	}
	opts := PreflightOptions{
		CodexBinPath:      binPath,
		CodexHome:         s.cfg.CodexHome,
		HomeDir:           s.cfg.HomeDir,
		GOOS:              s.cfg.GOOS,
		ChatGPTAppPath:    s.cfg.ChatGPTAppPath,
		ActiveBridgeConns: s.ActiveBridgeConns(),
		ProcessLister:     s.cfg.ProcessLister,
		CachedAccount:     cachedAcc,
		CachedVersion:     cachedVer,
	}
	s.mu.RUnlock()

	res := ProbePreflight(ctx, opts)
	if res.TakeoverState != "" {
		s.mu.Lock()
		s.takeoverState = res.TakeoverState
		s.mu.Unlock()
	}
	return res
}

// Status builds a real-time StatusSnapshot for GET /gateway/codex/status and /gateway/status.
func (s *Service) Status(ctx context.Context) StatusSnapshot {
	if s == nil {
		return StatusSnapshot{
			Enabled:       false,
			Healthy:       false,
			State:         "disabled",
			TakeoverState: TakeoverAppClosed,
		}
	}
	activeTurns, pendingApprovals, loadedThreads := s.state.Counts()

	s.mu.RLock()
	enabled := s.enabled
	connected := s.conn != nil
	ver := s.codexVersion
	dVer := s.daemonVersion
	reason := s.reasonCode
	lastErr := s.lastError
	takeover := s.takeoverState
	draining := s.drainingForUpgrade
	var accCopy *AccountInfo
	if s.account != nil {
		cp := *s.account
		accCopy = &cp
	}
	var rlCopy *RateLimitsSnapshot
	if s.rateLimits != nil {
		cp := *s.rateLimits
		rlCopy = &cp
	}
	opts := PreflightOptions{
		CodexBinPath:      s.cfg.CodexBinPath,
		CodexHome:         s.cfg.CodexHome,
		HomeDir:           s.cfg.HomeDir,
		GOOS:              s.cfg.GOOS,
		ChatGPTAppPath:    s.cfg.ChatGPTAppPath,
		ActiveBridgeConns: s.ActiveBridgeConns(),
		ProcessLister:     s.cfg.ProcessLister,
	}
	s.mu.RUnlock()

	if !enabled {
		return StatusSnapshot{
			Enabled:       false,
			Healthy:       false,
			Connected:     false,
			State:         "disabled",
			TakeoverState: TakeoverAppClosed,
			Summary:       "ChatGPT · Codex 未启用",
		}
	}

	if ctx != nil {
		codexHome := ResolveCodexHome(opts.CodexHome, opts.HomeDir)
		takeover = detectDesktopTakeoverState(ctx, opts, codexHome, time.Now())
		if ctx.Err() == nil {
			s.mu.Lock()
			s.takeoverState = takeover
			s.mu.Unlock()
		}
	}
	if takeover == "" {
		takeover = TakeoverAppClosed
	}

	state := "unavailable"
	summary := lastErr
	if connected {
		switch takeover {
		case TakeoverUnattachedStdio:
			state = "needs_takeover"
			summary = "已登录 · 桌面端需重启一次开启手机实时接管"
		case TakeoverAttached:
			state = "ready"
			summary = "运行条件就绪 · 桌面已实时接管"
		default:
			state = "ready"
			summary = "运行条件就绪 · 支持后台直连与桌面自动接管"
		}
		reason = ""
	} else {
		if reason == "" {
			reason = ReasonDaemonOffline
		}
		if summary == "" {
			summary = "正在连接共享 Codex App-Server 守护进程…"
		}
	}

	return StatusSnapshot{
		Enabled:               enabled,
		Healthy:               enabled && connected,
		Connected:             connected,
		Version:               ver,
		DaemonVersion:         dVer,
		TakeoverState:         takeover,
		State:                 state,
		ReasonCode:            reason,
		Summary:               summary,
		PendingApprovalsCount: pendingApprovals,
		ActiveTurnsCount:      activeTurns,
		LoadedThreadsCount:    loadedThreads,
		DrainingForUpgrade:    draining,
		Account:               accCopy,
		RateLimits:            rlCopy,
	}
}

func (s *Service) broadcastStatusChanged() {
	snap := s.Status(nil)
	s.state.broadcastImmediate(WSEvent{
		Type:   "status_changed",
		TS:     time.Now().UnixMilli(),
		Status: &snap,
	})
}

func (s *Service) setLaunchctlEnv(ctx context.Context, set bool) error {
	var wsURL string
	if set {
		wsURL = s.DesktopLaunchWSURL()
	}
	env := map[string]string{
		"CODEX_APP_SERVER_USE_LOCAL_DAEMON": "1",
		"CODEX_APP_SERVER_WS_URL":           wsURL,
	}
	if s.cfg.LaunchctlEnvRunner != nil {
		return s.cfg.LaunchctlEnvRunner(ctx, set, env)
	}
	if s.cfg.LaunchctlRunner != nil {
		return s.cfg.LaunchctlRunner(ctx, set)
	}
	if s.cfg.GOOS != "darwin" || s.cfg.LocalBridgePort <= 0 {
		return nil
	}
	if !set {
		return macosapp.ConfigureCodexBridge(ctx, s.cfg.DataDir, "")
	}
	target := wsURL
	if target == "" {
		target = macosapp.NativeLocalDaemonTarget
	}
	return macosapp.ConfigureCodexBridge(ctx, s.cfg.DataDir, target)
}

func (s *Service) codexHome() string {
	s.mu.RLock()
	ch := s.cfg.CodexHome
	hd := s.cfg.HomeDir
	s.mu.RUnlock()
	return ResolveCodexHome(ch, hd)
}

func (s *Service) ensureControlDir() error {
	ch := s.codexHome()
	if ch == "" {
		return fmt.Errorf("cannot resolve CODEX_HOME")
	}
	if err := os.MkdirAll(ch, 0700); err != nil {
		return err
	}
	ctrlDir := ControlDirPath(ch)
	if fi, err := os.Lstat(ctrlDir); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlinked app-server-control directory: %s", ctrlDir)
		}
		if !fi.IsDir() {
			return fmt.Errorf("app-server-control path is not a directory: %s", ctrlDir)
		}
	} else if os.IsNotExist(err) {
		if mkErr := os.MkdirAll(ctrlDir, 0700); mkErr != nil {
			return mkErr
		}
	} else {
		return err
	}
	return os.Chmod(ctrlDir, 0700)
}

func (s *Service) isCurrentConn(conn *rpcConn) bool {
	if s == nil || conn == nil || conn.isClosed() {
		return false
	}
	s.mu.RLock()
	cur := s.conn
	s.mu.RUnlock()
	return cur == conn
}

func (s *Service) isCurrentOrUnboundConn(conn *rpcConn) bool {
	if s == nil || conn == nil || conn.isClosed() {
		return false
	}
	s.mu.RLock()
	cur := s.conn
	s.mu.RUnlock()
	return cur == nil || cur == conn
}

// canSafelyRotateConn serves as the unified restart gate (C02): the connection must still be the
// active current generation AND StateStore must confirm calibration, zero active/open turns, and zero pending approvals.
func (s *Service) canSafelyRotateConn(conn *rpcConn) bool {
	return s.isCurrentConn(conn) && s.state != nil && s.state.CanSafelyRotateDaemon()
}

func (s *Service) triggerReconnect(restartDaemon bool) {
	s.mu.RLock()
	ch := s.reconnectCh
	s.mu.RUnlock()
	if ch == nil {
		return
	}
	select {
	case ch <- restartDaemon:
	default:
		if restartDaemon {
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- true:
			default:
			}
		}
	}
}

func (s *Service) maybeFinishDraining() {
	if s == nil {
		return
	}
	s.mu.RLock()
	draining := s.drainingForUpgrade
	conn := s.conn
	s.mu.RUnlock()
	if !draining || !s.canSafelyRotateConn(conn) {
		return
	}
	s.mu.Lock()
	if !s.drainingForUpgrade || s.conn != conn {
		s.mu.Unlock()
		return
	}
	s.drainingForUpgrade = false
	s.mu.Unlock()

	slog.Info("[Codex] 活跃 Turn 已完成且已校准确认空闲，执行排空后滚动升级切换", "engine", EngineName)
	s.triggerReconnect(true)
}

func (s *Service) onAllTurnsIdle() {
	s.maybeFinishDraining()
}

func (s *Service) onNewThreadObserved(threadID string) {
	tid := RawThreadID(threadID)
	if tid == "" {
		return
	}
	s.listMu.Lock()
	s.loadedListFetchedAt = time.Time{}
	s.threadsCacheDirty = true
	s.listMu.Unlock()
	s.markThreadsCacheDirtyAndRefresh()
	// Threads created by this connection via StartThread are already loaded & subscribed on
	// the active RPC stream; skip redundant thread/resume calls that race with rollout creation.
	if conn, err := s.activeConn(); err == nil && conn != nil && conn.isThreadResumed(tid) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.ResumeThread(ctx, tid)
	}()
}

func (s *Service) runSupervisor(ctx context.Context, done chan struct{}) {
	defer close(done)

	sentinelCtx, cancelSentinel := context.WithCancel(ctx)
	defer cancelSentinel()
	go s.runSentinelLoop(sentinelCtx)

	backoffs := []time.Duration{
		150 * time.Millisecond,
		300 * time.Millisecond,
		600 * time.Millisecond,
		1200 * time.Millisecond,
		2000 * time.Millisecond,
	}
	attempt := 0
	forceRestartDaemon := false

	for {
		if ctx.Err() != nil {
			return
		}

		connectedAt, wantDaemonRestart, err := s.connectAndServeOnce(ctx, forceRestartDaemon)
		forceRestartDaemon = wantDaemonRestart
		if ctx.Err() != nil {
			return
		}

		if err != nil {
			slog.Warn("[Codex] proxy session disconnected", "engine", EngineName, "attempt", attempt+1, "err", err)
		}
		if !connectedAt.IsZero() && time.Since(connectedAt) >= 3*time.Second {
			attempt = 0
		}

		if forceRestartDaemon || errors.Is(err, ErrOversizedRPCMessage) {
			if errors.Is(err, ErrOversizedRPCMessage) {
				attempt = 0
			}
			continue
		}

		delay := backoffs[len(backoffs)-1]
		if attempt < len(backoffs) {
			delay = backoffs[attempt]
		}
		attempt++

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case restartReq := <-s.reconnectCh:
			timer.Stop()
			if restartReq && !s.state.CanSafelyRotateDaemon() && !forceRestartDaemon {
				s.mu.Lock()
				s.drainingForUpgrade = true
				s.mu.Unlock()
			} else {
				forceRestartDaemon = forceRestartDaemon || restartReq
			}
		case <-timer.C:
		}
	}
}

type daemonVersionInfo struct {
	Running             bool
	Status              string
	AppServerVersion    string
	ManagedCodexVersion string
	CLIVersion          string
	DaemonVersion       string
	Version             string
}

func (d daemonVersionInfo) displayVersion() string {
	return firstNonEmptyStr(
		strings.TrimSpace(d.AppServerVersion),
		strings.TrimSpace(d.DaemonVersion),
		strings.TrimSpace(d.Version),
		strings.TrimSpace(d.ManagedCodexVersion),
		strings.TrimSpace(d.CLIVersion),
	)
}

func parseDaemonVersionInfo(raw string) daemonVersionInfo {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return daemonVersionInfo{}
	}
	type daemonVerJSON struct {
		Status              string `json:"status"`
		AppServerVersion    string `json:"appServerVersion"`
		ManagedCodexVersion string `json:"managedCodexVersion"`
		CLIVersion          string `json:"cliVersion"`
		DaemonVersion       string `json:"daemonVersion"`
		Version             string `json:"version"`
	}
	tryParse := func(candidate string) (daemonVersionInfo, bool) {
		candidate = strings.TrimSpace(candidate)
		if !strings.HasPrefix(candidate, "{") {
			return daemonVersionInfo{}, false
		}
		var parsed daemonVerJSON
		if err := json.Unmarshal([]byte(candidate), &parsed); err != nil {
			return daemonVersionInfo{}, false
		}
		if strings.TrimSpace(parsed.Status) == "" &&
			strings.TrimSpace(parsed.AppServerVersion) == "" &&
			strings.TrimSpace(parsed.ManagedCodexVersion) == "" &&
			strings.TrimSpace(parsed.CLIVersion) == "" &&
			strings.TrimSpace(parsed.DaemonVersion) == "" &&
			strings.TrimSpace(parsed.Version) == "" {
			return daemonVersionInfo{}, false
		}
		st := strings.ToLower(strings.TrimSpace(parsed.Status))
		isRunning := st == "running" || st == "alreadyrunning" || st == "already_running"
		return daemonVersionInfo{
			Running:             isRunning,
			Status:              strings.TrimSpace(parsed.Status),
			AppServerVersion:    strings.TrimSpace(parsed.AppServerVersion),
			ManagedCodexVersion: strings.TrimSpace(parsed.ManagedCodexVersion),
			CLIVersion:          strings.TrimSpace(parsed.CLIVersion),
			DaemonVersion:       strings.TrimSpace(parsed.DaemonVersion),
			Version:             strings.TrimSpace(parsed.Version),
		}, true
	}

	if info, ok := tryParse(trimmed); ok {
		return info
	}
	for _, line := range strings.Split(trimmed, "\n") {
		if info, ok := tryParse(line); ok {
			return info
		}
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "not running") || strings.Contains(lower, "not_running") {
		return daemonVersionInfo{Running: false}
	}
	fl := firstLine(raw)
	return daemonVersionInfo{
		Running:          true,
		AppServerVersion: fl,
		Version:          fl,
	}
}

func daemonVersionNeedsRestart(codexVer string, info daemonVersionInfo) bool {
	if !info.Running {
		return false
	}
	managed := strings.TrimSpace(info.ManagedCodexVersion)
	appVer := strings.TrimSpace(info.AppServerVersion)
	cliVer := strings.TrimSpace(info.CLIVersion)
	cVer := strings.TrimSpace(codexVer)
	if managed != "" {
		if appVer != "" && !versionsMatch(managed, appVer) {
			return true
		}
		// When the CLI binary itself was just upgraded, daemon version may still report
		// an older cliVersion alongside managedCodexVersion == appServerVersion (e.g. C02).
		// Trigger one alignment restart (guarded by recordPostRestartAlignment against loops),
		// while skipping restarts when cliVersion already matches codexVer (e.g. 0.180.0-alpha + 0.179.0).
		if cliVer != "" && cVer != "" && !versionsMatch(cVer, cliVer) {
			return true
		}
		return false
	}
	target := firstNonEmptyStr(appVer, strings.TrimSpace(info.DaemonVersion), strings.TrimSpace(info.Version))
	return cVer != "" && target != "" && !versionsMatch(cVer, target)
}

func daemonAlignSignature(codexVer string, info daemonVersionInfo) string {
	return strings.TrimSpace(codexVer) + "|" + strings.TrimSpace(info.ManagedCodexVersion) + "|" + strings.TrimSpace(info.displayVersion())
}

func (s *Service) shouldAutoAlignDaemon(codexVer string, info daemonVersionInfo) bool {
	if s.cfg.DisableAutoRestartDaemon {
		return false
	}
	if !daemonVersionNeedsRestart(codexVer, info) {
		s.mu.Lock()
		s.attemptedAlignSig = ""
		s.mu.Unlock()
		return false
	}
	sig := daemonAlignSignature(codexVer, info)
	s.mu.RLock()
	exhausted := s.attemptedAlignSig != "" && s.attemptedAlignSig == sig
	s.mu.RUnlock()
	return !exhausted
}

func (s *Service) recordPostRestartAlignment(codexVer string, preInfo, postInfo daemonVersionInfo) {
	if !daemonVersionNeedsRestart(codexVer, postInfo) {
		s.mu.Lock()
		s.attemptedAlignSig = ""
		s.mu.Unlock()
		return
	}
	preVer := preInfo.displayVersion()
	postVer := postInfo.displayVersion()
	if preVer != "" && postVer != "" && versionsMatch(preVer, postVer) {
		sig := daemonAlignSignature(codexVer, postInfo)
		s.mu.Lock()
		s.attemptedAlignSig = sig
		s.mu.Unlock()
	}
}

func (s *Service) ensureDaemonReady(ctx context.Context, forceRestart bool) (binPath, codexVer, daemonVer string, err error) {
	binPath, codexVer, daemonVer, _, err = s.ensureDaemonReadyWithInfo(ctx, forceRestart)
	return binPath, codexVer, daemonVer, err
}

func (s *Service) ensureDaemonReadyWithInfo(ctx context.Context, forceRestart bool) (binPath, codexVer, daemonVer string, info daemonVersionInfo, err error) {
	s.mu.RLock()
	expBin := s.cfg.CodexBinPath
	homeDir := s.cfg.HomeDir
	appPath := s.cfg.ChatGPTAppPath
	s.mu.RUnlock()

	binPath, err = ResolveCodexBinary(expBin, homeDir, appPath)
	if err != nil {
		s.setErrorState(ReasonChatGPTAppNotFound, err.Error())
		return "", "", "", daemonVersionInfo{}, err
	}
	if err := s.ensureControlDir(); err != nil {
		s.setErrorState(ReasonDaemonOffline, err.Error())
		return "", "", "", daemonVersionInfo{}, err
	}

	codexHome := s.codexHome()
	verOut, vErr := runShortCommand(ctx, 3*time.Second, codexHome, binPath, "--version")
	if vErr != nil {
		s.setErrorState(ReasonChatGPTAppNotFound, vErr.Error())
		return "", "", "", daemonVersionInfo{}, vErr
	}
	codexVer = firstLine(verOut)

	activeTurns, pendingApprovals, _ := s.state.Counts()
	dOut, dErr := runShortCommand(ctx, 4*time.Second, codexHome, binPath, "app-server", "daemon", "version")
	dRunning, parsedDaemonVer := parseDaemonVersionOutput(dOut)
	info = parseDaemonVersionInfo(dOut)
	daemonVer = parsedDaemonVer

	if forceRestart && !s.cfg.DisableAutoRestartDaemon && activeTurns == 0 && pendingApprovals == 0 {
		preInfo := info
		if _, rErr := runShortCommand(ctx, 6*time.Second, codexHome, binPath, "app-server", "daemon", "restart"); rErr != nil {
			if _, sErr := runShortCommand(ctx, 6*time.Second, codexHome, binPath, "app-server", "daemon", "start"); sErr != nil {
				s.setErrorState(ReasonDaemonOffline, fmt.Sprintf("重启共享守护进程失败: %v", rErr))
				return "", "", "", daemonVersionInfo{}, rErr
			}
		}
		dOut2, _ := runShortCommand(ctx, 3*time.Second, codexHome, binPath, "app-server", "daemon", "version")
		if _, v2 := parseDaemonVersionOutput(dOut2); v2 != "" {
			daemonVer = v2
		}
		if info2 := parseDaemonVersionInfo(dOut2); info2.Running {
			info = info2
		}
		s.recordPostRestartAlignment(codexVer, preInfo, info)
	} else if dErr != nil || !dRunning {
		if outStart, sErr := runShortCommand(ctx, 6*time.Second, codexHome, binPath, "app-server", "daemon", "start"); sErr != nil {
			msg := fmt.Sprintf("拉起 codex app-server daemon 失败: %v (%s)", sErr, firstLine(outStart))
			s.setErrorState(ReasonDaemonOffline, msg)
			return "", "", "", daemonVersionInfo{}, errors.New(msg)
		}
		dOut2, _ := runShortCommand(ctx, 3*time.Second, codexHome, binPath, "app-server", "daemon", "version")
		if _, v2 := parseDaemonVersionOutput(dOut2); v2 != "" {
			daemonVer = v2
		}
		if info2 := parseDaemonVersionInfo(dOut2); info2.Running {
			info = info2
		}
	} else if s.shouldAutoAlignDaemon(codexVer, info) && s.state.CanSafelyRotateDaemon() {
		preInfo := info
		slog.Info("[Codex] 检测到驻留 daemon 版本与托管版本不一致且已确认空闲，执行自动重启对齐",
			"engine", EngineName, "codex_version", codexVer, "managed_version", info.ManagedCodexVersion, "daemon_version", daemonVer)
		_, _ = runShortCommand(ctx, 6*time.Second, codexHome, binPath, "app-server", "daemon", "restart")
		dOut2, _ := runShortCommand(ctx, 3*time.Second, codexHome, binPath, "app-server", "daemon", "version")
		if _, v2 := parseDaemonVersionOutput(dOut2); v2 != "" {
			daemonVer = v2
		}
		if info2 := parseDaemonVersionInfo(dOut2); info2.Running {
			info = info2
		}
		s.recordPostRestartAlignment(codexVer, preInfo, info)
	}

	return binPath, codexVer, daemonVer, info, nil
}

func parseDaemonVersionOutput(raw string) (running bool, version string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false, ""
	}

	type daemonVerJSON struct {
		Status              string `json:"status"`
		AppServerVersion    string `json:"appServerVersion"`
		ManagedCodexVersion string `json:"managedCodexVersion"`
		CLIVersion          string `json:"cliVersion"`
	}
	tryParseJSON := func(candidate string) (bool, bool, string) {
		candidate = strings.TrimSpace(candidate)
		if !strings.HasPrefix(candidate, "{") {
			return false, false, ""
		}
		var parsed daemonVerJSON
		if err := json.Unmarshal([]byte(candidate), &parsed); err != nil {
			return false, false, ""
		}
		if strings.TrimSpace(parsed.Status) == "" &&
			strings.TrimSpace(parsed.AppServerVersion) == "" &&
			strings.TrimSpace(parsed.ManagedCodexVersion) == "" &&
			strings.TrimSpace(parsed.CLIVersion) == "" {
			return false, false, ""
		}
		st := strings.ToLower(strings.TrimSpace(parsed.Status))
		isRunning := st == "running" || st == "alreadyrunning" || st == "already_running"
		ver := firstNonEmptyStr(
			strings.TrimSpace(parsed.AppServerVersion),
			strings.TrimSpace(parsed.ManagedCodexVersion),
			strings.TrimSpace(parsed.CLIVersion),
		)
		return true, isRunning, ver
	}

	if ok, isRun, ver := tryParseJSON(trimmed); ok {
		return isRun, ver
	}
	for _, line := range strings.Split(trimmed, "\n") {
		if ok, isRun, ver := tryParseJSON(line); ok {
			return isRun, ver
		}
	}

	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "not running") || strings.Contains(lower, "not_running") {
		return false, ""
	}
	return true, firstLine(raw)
}

func extractSemverToken(s string) string {
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	isPreChar := func(b byte) bool {
		return (b >= '0' && b <= '9') ||
			(b >= 'a' && b <= 'z') ||
			(b >= 'A' && b <= 'Z') ||
			b == '.' || b == '-'
	}
	n := len(s)
	for i := 0; i < n; i++ {
		if !isDigit(s[i]) {
			continue
		}
		if i > 0 && (isDigit(s[i-1]) || s[i-1] == '.') {
			continue
		}
		j := i
		for j < n && isDigit(s[j]) {
			j++
		}
		if j >= n || s[j] != '.' {
			continue
		}
		j++
		d2 := j
		for j < n && isDigit(s[j]) {
			j++
		}
		if j == d2 || j >= n || s[j] != '.' {
			continue
		}
		j++
		d3 := j
		for j < n && isDigit(s[j]) {
			j++
		}
		if j == d3 {
			continue
		}
		end := j
		if end < n && s[end] == '-' {
			p := end + 1
			for p < n && isPreChar(s[p]) {
				p++
			}
			trimmedPre := strings.TrimRight(s[end+1:p], ".-")
			if trimmedPre != "" {
				end = end + 1 + len(trimmedPre)
			}
		}
		return s[i:end]
	}
	return ""
}

func versionsMatch(a, b string) bool {
	va := extractSemverToken(a)
	if va == "" {
		va = strings.TrimPrefix(strings.TrimSpace(a), "v")
	}
	vb := extractSemverToken(b)
	if vb == "" {
		vb = strings.TrimPrefix(strings.TrimSpace(b), "v")
	}
	return va == "" || vb == "" || va == vb
}

func (s *Service) setErrorState(code, msg string) {
	s.mu.Lock()
	s.reasonCode = code
	s.lastError = msg
	s.mu.Unlock()
}

func (s *Service) connectAndServeOnce(ctx context.Context, forceRestartDaemon bool) (connectedAt time.Time, nextRestartDaemon bool, err error) {
	binPath, codexVer, daemonVer, daemonInfo, dErr := s.ensureDaemonReadyWithInfo(ctx, forceRestartDaemon)
	if dErr != nil {
		return time.Time{}, false, dErr
	}

	codexHome := s.codexHome()
	sockPath := ControlSocketPath(codexHome)
	s.mu.RLock()
	customUnixDialer := s.cfg.UnixSocketDialer
	s.mu.RUnlock()

	connEpoch := s.state.AdvanceConnEpoch()
	onNotify := func(method string, params json.RawMessage) {
		if connEpoch == s.state.CurrentConnEpoch() {
			switch method {
			case "account/updated":
				s.mu.Lock()
				s.clearAccountLocked()
				s.mu.Unlock()
				s.broadcastStatusChanged()
				s.EnsureRateLimitsFresh()
			case "account/rateLimits/updated":
				s.handleRateLimitsUpdatedNotification(params)
			}
		}
		s.state.HandleNotificationForEpoch(connEpoch, method, params)
		if connEpoch == s.state.CurrentConnEpoch() {
			switch method {
			case "thread/status/changed":
				var p struct {
					ThreadID string          `json:"threadId"`
					Status   json.RawMessage `json:"status"`
				}
				if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
					tid := RawThreadID(p.ThreadID)
					if classifyThreadStatus(p.Status).knownIdle {
						if curTurnID := s.state.ActiveTurnID(tid); curTurnID != "" {
							s.scheduleIdleTurnReconcile(connEpoch, tid, curTurnID, s.effectiveIdleReconcileDelay())
						}
					}
				}
			case "item/completed":
				var p struct {
					ThreadID string `json:"threadId"`
					TurnID   string `json:"turnId"`
					Item     struct {
						Type  string `json:"type"`
						Phase string `json:"phase"`
					} `json:"item"`
				}
				if json.Unmarshal(params, &p) == nil && p.ThreadID != "" &&
					p.Item.Type == "agentMessage" && strings.EqualFold(strings.TrimSpace(p.Item.Phase), "final_answer") {
					tid := RawThreadID(p.ThreadID)
					if curTurnID := s.state.ActiveTurnID(tid); curTurnID != "" && (p.TurnID == "" || p.TurnID == curTurnID) {
						s.scheduleIdleTurnReconcile(connEpoch, tid, curTurnID, s.effectiveFinalAnswerReconcileDelay())
					}
				}
			}
		}
	}
	onRequest := func(rawID json.RawMessage, method string, params json.RawMessage) {
		s.state.HandleServerRequestForEpoch(connEpoch, rawID, method, params)
	}

	var conn *rpcConn
	if sfi, stErr := os.Stat(sockPath); stErr == nil && (sfi.Mode()&os.ModeSocket != 0 || customUnixDialer != nil) {
		dCtx, dCancel := context.WithTimeout(ctx, 8*time.Second)
		var (
			wsConn  *rpcConn
			dialErr error
		)
		if customUnixDialer != nil {
			wsConn, dialErr = dialUnixWebSocketRPCConnWithDialer(
				dCtx,
				sockPath,
				customUnixDialer,
				onNotify,
				onRequest,
				nil,
			)
		} else {
			wsConn, dialErr = dialUnixWebSocketRPCConn(
				dCtx,
				sockPath,
				onNotify,
				onRequest,
				nil,
			)
		}
		dCancel()
		if dialErr != nil {
			s.setErrorState(ReasonDaemonOffline, fmt.Sprintf("连接共享 Unix Socket WebSocket 失败: %v", dialErr))
			return time.Time{}, false, dialErr
		}
		conn = wsConn
		defer conn.Close()
	} else {
		cmd := exec.Command(binPath, "app-server", "proxy", "--sock", sockPath)
		if codexHome != "" {
			cmd.Env = append(os.Environ(), "CODEX_HOME="+codexHome)
		}
		stdin, pErr := cmd.StdinPipe()
		if pErr != nil {
			return time.Time{}, false, pErr
		}
		stdout, outErr := cmd.StdoutPipe()
		if outErr != nil {
			return time.Time{}, false, outErr
		}
		cmd.Stderr = io.Discard

		if startErr := cmd.Start(); startErr != nil {
			s.setErrorState(ReasonDaemonOffline, startErr.Error())
			return time.Time{}, false, startErr
		}

		reapChild := func() {
			_ = stdin.Close()
			waitCh := make(chan struct{})
			go func() {
				_ = cmd.Wait()
				close(waitCh)
			}()
			select {
			case <-waitCh:
			case <-time.After(1500 * time.Millisecond):
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
				<-waitCh
			}
		}
		defer reapChild()

		conn = newRPCConn(
			stdin,
			stdout,
			onNotify,
			onRequest,
			nil,
		)
		defer conn.Close()
	}

	hCtx, hCancel := context.WithTimeout(ctx, 8*time.Second)
	_, hErr := conn.Handshake(hCtx, s.cfg.GatewayVersion)
	hCancel()
	if hErr != nil {
		s.setErrorState(ReasonDaemonOffline, fmt.Sprintf("JSON-RPC initialize 握手失败: %v", hErr))
		return time.Time{}, false, hErr
	}

	var binMod time.Time
	var binSz int64
	if fi, stErr := os.Stat(binPath); stErr == nil {
		binMod = fi.ModTime()
		binSz = fi.Size()
	}
	var sockIno uint64
	if sfi, stErr := os.Stat(sockPath); stErr == nil {
		sockIno = fileInode(sfi)
	}

	s.mu.Lock()
	s.clearAccountLocked()
	s.conn = conn
	s.calibFailStreak = 0
	s.connRootCtx = ctx
	s.resolvedBinPath = binPath
	s.codexVersion = codexVer
	s.daemonVersion = daemonVer
	s.lastError = ""
	s.reasonCode = ""
	s.binModTime = binMod
	s.binSize = binSz
	s.sockInode = sockIno
	s.mu.Unlock()

	defer func() {
		s.cancelCalibrationRetry()
		s.mu.Lock()
		if s.conn == conn {
			s.conn = nil
			s.connRootCtx = nil
		}
		stillRunning := s.running
		s.mu.Unlock()
		if stillRunning {
			s.state.HandleTransportDisconnect()
		} else {
			s.state.ResetSessionState()
		}
		s.broadcastStatusChanged()
	}()

	connectedAt = time.Now()
	slog.Info("[Codex] ✅ 已连接共享 codex app-server daemon",
		"engine", EngineName,
		"version", codexVer,
		"sock", sockPath,
	)

	// Sync account, rate limits, and calibrate all loaded desktop threads and in-flight turns.
	s.bootstrapConnectedState(ctx, conn)

	if s.shouldAutoAlignDaemon(codexVer, daemonInfo) && !forceRestartDaemon {
		if s.isCurrentConn(conn) && s.state.reserveRotation(connEpoch) {
			slog.Info("[Codex] 已校准确认共享 daemon 空闲，执行版本对齐重启",
				"engine", EngineName, "codex_version", codexVer, "managed_version", daemonInfo.ManagedCodexVersion, "daemon_version", daemonVer)
			return connectedAt, true, nil
		}
		s.mu.Lock()
		s.drainingForUpgrade = true
		s.mu.Unlock()
		slog.Info("[Codex] 检测到 daemon 版本不一致但存在运行中任务或尚未确认空闲，进入排空等待状态",
			"engine", EngineName, "codex_version", codexVer, "managed_version", daemonInfo.ManagedCodexVersion, "daemon_version", daemonVer)
	}

	s.broadcastStatusChanged()
	if s.cfg.OnStatusChanged != nil {
		s.cfg.OnStatusChanged()
	}

	for {
		select {
		case <-ctx.Done():
			return connectedAt, false, ctx.Err()
		case restartReq := <-s.reconnectCh:
			if restartReq && (!s.isCurrentConn(conn) || !s.state.reserveRotation(connEpoch)) {
				s.mu.Lock()
				s.drainingForUpgrade = true
				s.mu.Unlock()
				s.broadcastStatusChanged()
				continue
			}
			return connectedAt, restartReq, nil
		case <-conn.Done():
			return connectedAt, false, conn.disconnectReason()
		}
	}
}

type threadStatusInfo struct {
	present           bool
	knownActive       bool
	knownIdle         bool
	waitingOnApproval bool
	unrecognized      bool
}

func classifyThreadStatusString(raw string) (active, idle, waiting, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "active", "inprogress", "in_progress", "running":
		return true, false, false, true
	case "waitingonapproval", "waiting_on_approval":
		return false, false, true, true
	case "idle", "notloaded", "not_loaded", "completed", "archived", "dormant", "ready":
		return false, true, false, true
	default:
		return false, false, false, false
	}
}

func classifyThreadStatus(raw json.RawMessage) threadStatusInfo {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return threadStatusInfo{}
	}
	info := threadStatusInfo{present: true}
	var strVal string
	if json.Unmarshal(trimmed, &strVal) == nil {
		act, idl, wait, ok := classifyThreadStatusString(strVal)
		if !ok {
			info.unrecognized = true
			return info
		}
		info.knownActive = act
		info.knownIdle = idl
		info.waitingOnApproval = wait
		return info
	}
	var obj struct {
		Type        string   `json:"type"`
		ActiveFlags []string `json:"activeFlags"`
	}
	if json.Unmarshal(trimmed, &obj) != nil {
		info.unrecognized = true
		return info
	}
	for _, fl := range obj.ActiveFlags {
		if strings.EqualFold(strings.TrimSpace(fl), "waitingOnApproval") {
			info.waitingOnApproval = true
			break
		}
	}
	act, idl, wait, ok := classifyThreadStatusString(obj.Type)
	if !ok {
		if !info.waitingOnApproval {
			info.unrecognized = true
		}
		return info
	}
	info.knownActive = act
	if wait {
		info.waitingOnApproval = true
	}
	if idl && !info.waitingOnApproval {
		info.knownIdle = true
	}
	return info
}

func parseThreadStatusFlags(raw json.RawMessage) (isActive bool, waitingOnApproval bool) {
	info := classifyThreadStatus(raw)
	return info.knownActive, info.waitingOnApproval
}

func hasSyntheticTruncatedTurnOnly(turns []TurnSnapshot) bool {
	return len(turns) == 1 && turns[0].ID == "history_truncated_notice"
}

func (s *Service) bootstrapConnectedState(ctx context.Context, conn *rpcConn) {
	if s == nil || conn == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	boundary := s.state.calibrationBoundary()
	bCtx, cancel := context.WithTimeout(ctx, bootstrapTotalTimeout)
	defer cancel()

	// Start rate-limits fetch asynchronously with a full 10s network budget, waiting briefly
	// (up to bootstrapAccountReadTimeout) so fast responses are ready immediately while slow
	// proxy networks finish in the background without blocking thread calibration.
	rlDone := s.refreshRateLimitsAsync(conn, true)
	if rlDone != nil {
		rlWait := time.NewTimer(bootstrapAccountReadTimeout)
		select {
		case <-rlDone:
			rlWait.Stop()
		case <-rlWait.C:
			s.seedRateLimitsFromRolloutsIfEmpty()
		case <-bCtx.Done():
			rlWait.Stop()
		}
	}

	var (
		allLoadedIDs  []string
		seenLoadedIDs = make(map[string]bool)
		seenCursors   = make(map[string]bool)
		cursor        string
		allCalibrated = true
	)
	for page := 0; page < maxLoadedListPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var loadedPage struct {
			Data       json.RawMessage `json:"data"`
			NextCursor string          `json:"nextCursor"`
		}
		if err := conn.Call(bCtx, "thread/loaded/list", params, &loadedPage); err != nil {
			allCalibrated = false
			break
		}
		// F08: Missing `data` (`{}`) or `{"data":null}` is NOT an authoritative empty list `[]`.
		trimmedData := bytes.TrimSpace(loadedPage.Data)
		if len(trimmedData) == 0 || string(trimmedData) == "null" || trimmedData[0] != '[' {
			allCalibrated = false
			break
		}
		var pageIDs []string
		if err := json.Unmarshal(trimmedData, &pageIDs); err != nil {
			allCalibrated = false
			break
		}
		for _, tid := range pageIDs {
			rawID := RawThreadID(tid)
			if rawID == "" {
				allCalibrated = false
				continue
			}
			if !seenLoadedIDs[rawID] {
				seenLoadedIDs[rawID] = true
				allLoadedIDs = append(allLoadedIDs, rawID)
			}
		}
		next := strings.TrimSpace(loadedPage.NextCursor)
		if next == "" {
			break
		}
		if seenCursors[next] || page == maxLoadedListPages-1 {
			allCalibrated = false
			break
		}
		seenCursors[next] = true
		cursor = next
	}

	if len(allLoadedIDs) > 0 || allCalibrated {
		s.state.SetLoadedThreads(allLoadedIDs)
		if allCalibrated {
			s.listMu.Lock()
			s.loadedListConn = conn
			s.loadedListFetchedAt = time.Now()
			s.listMu.Unlock()
		}
	}

	waitingMap := make(map[string]bool)
	verifiedIdleThreads := make(map[string]bool)
	loadedSet := make(map[string]bool, len(allLoadedIDs))
	for _, id := range allLoadedIDs {
		loadedSet[id] = true
	}

	for _, rawID := range allLoadedIDs {
		// For very large historical sessions (e.g. 12MB–250MB rollouts), probe lightweight header
		// status first (and proactively mark >=32 MiB rollouts oversized) so background calibration
		// never floods the single shared RPC WebSocket with hundreds of MiB of history.
		if largeRolloutBootstrapThresholdBytes > 0 {
			if rolloutBytes := s.rolloutFileSizeBytes(rawID); rolloutBytes >= largeRolloutBootstrapThresholdBytes {
				if oversizedRolloutThresholdBytes > 0 && rolloutBytes >= oversizedRolloutThresholdBytes {
					s.markThreadOversized(rawID)
				}
				if !s.state.HasActiveOrPendingWorkForThread(rawID) {
					hdrCtx, hdrCancel := context.WithTimeout(bCtx, 5*time.Second)
					var hdrRes struct {
						Thread *ThreadDetail `json:"thread"`
					}
					hdrErr := conn.Call(hdrCtx, "thread/read", map[string]any{
						"threadId":     rawID,
						"includeTurns": false,
						"excludeTurns": true,
					}, &hdrRes)
					hdrCancel()
					if hdrErr == nil && hdrRes.Thread != nil && RawThreadID(hdrRes.Thread.ID) == rawID {
						hdrStatus := classifyThreadStatus(hdrRes.Thread.Status)
						s.state.RememberThreadMeta(rawID, firstNonEmptyStr(hdrRes.Thread.Name, hdrRes.Thread.Preview), hdrRes.Thread.Cwd)
						if hdrStatus.knownIdle && !hdrStatus.knownActive && !hdrStatus.waitingOnApproval && !hdrStatus.unrecognized {
							verifiedIdleThreads[rawID] = true
							continue
						}
					} else if errors.Is(hdrErr, context.DeadlineExceeded) {
						// Avoid immediately following a slow header read with an even heavier thread/resume
						// on the same busy WebSocket; retry cleanly with backoff.
						allCalibrated = false
						continue
					}
				}
			}
		}

		resumedThread, rErr := s.resumeThreadSingleflight(bCtx, conn, rawID)
		if rErr != nil && !isIgnorableResumeError(rErr) {
			// A freshly created thread present in thread/loaded/list before its first turn has no
			// persisted rollout file yet; if there is no active turn or pending approval on it,
			// treat it as an unmaterialized idle thread instead of looping calibration forever.
			if isUnmaterializedThreadError(rErr) && !s.state.HasActiveOrPendingWorkForThread(rawID) {
				verifiedIdleThreads[rawID] = true
				continue
			}
			allCalibrated = false
			continue
		}

		resStatus := classifyThreadStatus(resumedThread.Status)
		if resStatus.unrecognized {
			allCalibrated = false
		}
		if resStatus.waitingOnApproval {
			waitingMap[rawID] = true
		}

		if rErr == nil {
			if resumedThread.ID == "" {
				resumedThread.ID = rawID
			}
			s.state.RememberThreadMeta(rawID, firstNonEmptyStr(resumedThread.Name, resumedThread.Preview), resumedThread.Cwd)
			if len(resumedThread.Turns) > 0 {
				if resStatus.knownIdle && !resStatus.waitingOnApproval {
					verifiedIdleThreads[rawID] = true
				}
				if resStatus.knownIdle || s.state.HasActiveOrPendingWorkForThread(rawID) || waitingMap[rawID] {
					continue
				}
			}
		}

		if !s.state.HasActiveOrPendingWorkForThread(rawID) {
			rCtx, rCancel := context.WithTimeout(bCtx, bootstrapThreadReadTimeout)
			if s.isThreadOversized(rawID) {
				tdDeg, degErr := s.readThreadBoundedFallback(rCtx, conn, rawID)
				rCancel()
				if degErr != nil {
					allCalibrated = false
					continue
				}
				if tdDeg != nil {
					degStatus := classifyThreadStatus(tdDeg.Status)
					if degStatus.unrecognized {
						allCalibrated = false
					}
					if degStatus.waitingOnApproval {
						waitingMap[rawID] = true
					}
					latestActive := degStatus.knownActive || (!degStatus.present && resStatus.knownActive)
					if (latestActive || (!degStatus.knownIdle && !resStatus.knownIdle)) && !s.state.HasActiveOrPendingWorkForThread(rawID) && !waitingMap[rawID] {
						allCalibrated = false
					} else if degStatus.knownIdle && !latestActive && !degStatus.waitingOnApproval {
						verifiedIdleThreads[rawID] = true
					}
				}
				continue
			}

			wmRead := s.state.CaptureThreadReadWatermark(rawID)
			var readRes struct {
				Thread *ThreadDetail `json:"thread"`
			}
			readErr := conn.Call(rCtx, "thread/read", map[string]any{
				"threadId":     rawID,
				"includeTurns": true,
			}, &readRes)
			rCancel()
			if readErr != nil && bCtx.Err() == nil && (errors.Is(readErr, context.DeadlineExceeded) || isUnmaterializedThreadError(readErr)) {
				if errors.Is(readErr, context.DeadlineExceeded) {
					s.markThreadOversized(rawID)
				}
				// Large histories can exceed includeTurns=true timeout and brand-new empty threads have
				// no materialized turns yet; probe lightweight header status so calibration can settle.
				hdrCtx, hdrCancel := context.WithTimeout(bCtx, 2*time.Second)
				var hdrRes struct {
					Thread *ThreadDetail `json:"thread"`
				}
				hdrErr := conn.Call(hdrCtx, "thread/read", map[string]any{
					"threadId":     rawID,
					"includeTurns": false,
					"excludeTurns": true,
				}, &hdrRes)
				hdrCancel()
				if hdrErr == nil && hdrRes.Thread != nil {
					readRes.Thread = hdrRes.Thread
					readErr = nil
				}
			}
			if readErr == nil && readRes.Thread != nil {
				if RawThreadID(readRes.Thread.ID) != rawID {
					allCalibrated = false
					continue
				}
				rdStatus := classifyThreadStatus(readRes.Thread.Status)
				if rdStatus.unrecognized {
					allCalibrated = false
				}
				if rdStatus.waitingOnApproval {
					waitingMap[rawID] = true
				}
				s.state.MergeThreadDetailWithWatermark(readRes.Thread, &wmRead)
				// F08: Carry forward resStatus.knownActive when thread/read omits status (`active_then_missing`);
				// contradictory active evidence without an observed active turn or explicit idle status blocks calibration!
				latestActive := rdStatus.knownActive || (!rdStatus.present && resStatus.knownActive)
				if (latestActive || (!rdStatus.knownIdle && !resStatus.knownIdle)) && !s.state.HasActiveOrPendingWorkForThread(rawID) && !waitingMap[rawID] {
					allCalibrated = false
				} else if rdStatus.knownIdle && !latestActive && !rdStatus.waitingOnApproval {
					verifiedIdleThreads[rawID] = true
				}
			} else {
				if readErr != nil && isOversizedHistoryError(readErr) {
					s.markThreadOversized(rawID)
					fbCtx, fbCancel := context.WithTimeout(bCtx, 800*time.Millisecond)
					tdDeg, degErr := s.readThreadBoundedFallback(fbCtx, conn, rawID)
					fbCancel()
					if degErr == nil && tdDeg != nil {
						degStatus := classifyThreadStatus(tdDeg.Status)
						if degStatus.unrecognized {
							allCalibrated = false
						}
						if degStatus.waitingOnApproval {
							waitingMap[rawID] = true
						}
						latestActive := degStatus.knownActive || (!degStatus.present && resStatus.knownActive)
						if (latestActive || (!degStatus.knownIdle && !resStatus.knownIdle)) && !s.state.HasActiveOrPendingWorkForThread(rawID) && !waitingMap[rawID] {
							allCalibrated = false
						} else if degStatus.knownIdle && !latestActive && !degStatus.waitingOnApproval {
							verifiedIdleThreads[rawID] = true
						}
						continue
					}
				}
				allCalibrated = false
			}
		}
	}

	// C08 & F08: `thread/loaded/list` carries NO authority over disconnected pending server requests.
	// Explicitly probe any unloaded thread still holding a disconnected approval before reconciling.
	for _, rawID := range s.state.DisconnectedApprovalThreadIDs() {
		if loadedSet[rawID] || bCtx.Err() != nil {
			continue
		}
		rCtx, rCancel := context.WithTimeout(bCtx, 800*time.Millisecond)
		wmDisc := s.state.CaptureThreadReadWatermark(rawID)
		var readRes struct {
			Thread *ThreadDetail `json:"thread"`
		}
		readErr := conn.Call(rCtx, "thread/read", map[string]any{
			"threadId":     rawID,
			"includeTurns": true,
		}, &readRes)
		rCancel()
		if readErr == nil {
			if readRes.Thread == nil || RawThreadID(readRes.Thread.ID) != rawID {
				continue
			}
			rdStatus := classifyThreadStatus(readRes.Thread.Status)
			if rdStatus.unrecognized {
				allCalibrated = false
				continue
			}
			if rdStatus.waitingOnApproval {
				waitingMap[rawID] = true
			}
			s.state.MergeThreadDetailWithWatermark(readRes.Thread, &wmDisc)
			if rdStatus.knownActive && !s.state.HasActiveOrPendingWorkForThread(rawID) && !waitingMap[rawID] {
				allCalibrated = false
				continue
			}
			if rdStatus.knownIdle && !rdStatus.waitingOnApproval {
				verifiedIdleThreads[rawID] = true
			}
		} else if isAuthoritativeThreadNotFoundError(readErr) {
			verifiedIdleThreads["deleted:"+rawID] = true
		} else {
			allCalibrated = false
		}
	}

	// A loaded list alone cannot establish the fate of a dispatched write.
	// Only a fresh read of the owning thread may retire its permit.
	confirmed := make(map[uint64]bool)
	for _, w := range boundary.uncertain {
		if bCtx.Err() != nil || w.threadID == "" || w.submissionID == "" {
			break
		}
		var res struct {
			Thread *ThreadDetail `json:"thread"`
		}
		wm := s.state.CaptureThreadReadWatermark(w.threadID)
		if wm.ConnEpoch != boundary.epoch {
			return
		}
		err := conn.Call(bCtx, "thread/read", map[string]any{"threadId": w.threadID, "includeTurns": true}, &res)
		if err != nil || res.Thread == nil || RawThreadID(res.Thread.ID) != w.threadID {
			continue
		}
		status := classifyThreadStatus(res.Thread.Status)
		if !status.knownIdle || status.waitingOnApproval {
			continue
		}
		found, valid := false, true
		for _, tr := range res.Thread.Turns {
			matches, conflict := turnSubmissionIdentity(tr, w.submissionID)
			if !matches {
				continue
			}
			if found || conflict || tr.ID == "" || (tr.ThreadID != "" && RawThreadID(tr.ThreadID) != w.threadID) ||
				!isTurnStatusTerminal(tr.Status) || s.state.WasTurnKnownBeforeSeq(w.threadID, tr.ID, w.knownBefore) {
				valid = false
				break
			}
			found = true
		}
		if found && valid {
			s.state.MergeThreadDetailWithWatermark(res.Thread, &wm)
			confirmed[w.id] = true
		}
	}
	if !s.isCurrentOrUnboundConn(conn) || boundary.epoch != s.state.CurrentConnEpoch() {
		return
	}
	if allCalibrated && bCtx.Err() == nil && s.state.commitCalibration(boundary, waitingMap, confirmed) {
		s.mu.Lock()
		s.calibFailStreak = 0
		s.mu.Unlock()
		// A later dispatch may already have scheduled a new retry. An older
		// pending timer checks IsActivityCalibrated before doing any work.
		s.state.ReconcileApprovalsOnReconnectWithEvidence(nil, verifiedIdleThreads)
		s.maybeFinishDraining()
		s.refreshThreadsCacheAsync(conn)
	} else {
		s.state.SetActivityCalibrated(false)
		s.scheduleCalibrationRetry(ctx, conn)
		s.listMu.Lock()
		needInitialPrewarm := !s.threadsCacheValid || s.threadsCacheConn != conn
		s.listMu.Unlock()
		if needInitialPrewarm {
			s.refreshThreadsCacheAsync(conn)
		}
	}
}

func (s *Service) runSentinelLoop(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.SentinelInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkBundleAndSocketSentinel()
		}
	}
}

func (s *Service) checkBundleAndSocketSentinel() {
	s.mu.RLock()
	conn := s.conn
	binPath := s.resolvedBinPath
	prevMod := s.binModTime
	prevSz := s.binSize
	prevIno := s.sockInode
	s.mu.RUnlock()

	if conn == nil || binPath == "" || !s.state.IsActivityCalibrated() {
		return
	}

	binChanged := false
	if fi, err := os.Stat(binPath); err == nil {
		if (!prevMod.IsZero() && !fi.ModTime().Equal(prevMod)) || (prevSz > 0 && fi.Size() != prevSz) {
			binChanged = true
		}
	}

	sockChanged := false
	sockPath := ControlSocketPath(s.codexHome())
	if sfi, err := os.Stat(sockPath); err == nil {
		curIno := fileInode(sfi)
		if prevIno != 0 && curIno != 0 && curIno != prevIno {
			sockChanged = true
		}
	} else if prevIno != 0 {
		sockChanged = true
	}

	if !binChanged && !sockChanged {
		return
	}

	if binChanged {
		s.mu.Lock()
		s.attemptedAlignSig = ""
		s.mu.Unlock()
	}

	if binChanged && s.cfg.DisableAutoRestartDaemon && !sockChanged {
		return
	}

	if !s.canSafelyRotateConn(conn) {
		s.mu.Lock()
		alreadyDraining := s.drainingForUpgrade
		s.drainingForUpgrade = true
		s.mu.Unlock()
		if !alreadyDraining {
			slog.Info("[Codex] 检测到客户端升级或 Socket 变更，当前存在运行中 Turn 或待审批，已进入排空等待状态",
				"engine", EngineName, "bin_changed", binChanged, "sock_changed", sockChanged)
			s.broadcastStatusChanged()
		}
		return
	}

	restartDaemon := binChanged && !s.cfg.DisableAutoRestartDaemon
	slog.Info("[Codex] 检测到客户端二进制或共享 Socket 变更，立即热轮转连接",
		"engine", EngineName, "bin_changed", binChanged, "sock_changed", sockChanged, "restart_daemon", restartDaemon)
	s.triggerReconnect(restartDaemon)
}

// TakeoverDesktop gracefully quits a standalone stdio `/Applications/ChatGPT.app` instance and
// relaunches it in the background (`open -g -a`) with `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1` active
// so the desktop UI attaches directly to the shared `codex app-server daemon`.
func (s *Service) TakeoverDesktop(ctx context.Context) (auth.EnginePreflightResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := s.setLaunchctlEnv(ctx, true); err != nil {
		slog.Warn("[Codex] takeover launchctl setenv warning", "engine", EngineName, "err", err)
	}
	if _, _, _, err := s.ensureDaemonReady(ctx, false); err != nil {
		return s.Preflight(ctx, ""), err
	}

	s.mu.RLock()
	appBundle := strings.TrimSpace(s.cfg.ChatGPTAppPath)
	lister := s.cfg.ProcessLister
	quitter := s.cfg.DesktopQuitter
	opener := s.cfg.DesktopOpener
	verifyTimeout := s.cfg.TakeoverVerifyTimeout
	verifyInterval := s.cfg.TakeoverVerifyInterval
	stableWindow := s.cfg.TakeoverStableWindow
	s.mu.RUnlock()

	if appBundle == "" {
		appBundle = "/Applications/ChatGPT.app"
	}
	if lister == nil {
		lister = listHostProcessesPS
	}
	if verifyTimeout <= 0 {
		verifyTimeout = 10 * time.Second
	}
	if verifyInterval <= 0 {
		verifyInterval = 300 * time.Millisecond
	}
	if stableWindow <= 0 {
		stableWindow = 2500 * time.Millisecond
	}

	procs, lErr := lister(ctx)
	if lErr != nil {
		return s.Preflight(ctx, ""), fmt.Errorf("查询进程列表失败: %w", lErr)
	}
	initialTargets, mainPIDs := findChatGPTMainTargets(procs, appBundle)
	relaunched := false
	var relaunchAt time.Time
	if len(mainPIDs) > 0 {
		if quitter != nil {
			if err := quitter(ctx, appBundle, mainPIDs); err != nil {
				return s.Preflight(ctx, ""), err
			}
		} else {
			if err := s.defaultQuitChatGPTApp(ctx, lister, appBundle, initialTargets, mainPIDs); err != nil {
				return s.Preflight(ctx, ""), err
			}
		}

		if opener != nil {
			if err := opener(ctx, appBundle); err != nil {
				return s.Preflight(ctx, ""), err
			}
			relaunched = true
			relaunchAt = time.Now()
		} else if s.cfg.GOOS == "darwin" {
			oCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
			out, err := exec.CommandContext(oCtx, "open", "-g", "-a", appBundle).CombinedOutput()
			cancel()
			if err != nil {
				return s.Preflight(ctx, ""), fmt.Errorf("重新拉起 ChatGPT.app 失败: %w (%s)", err, firstLine(string(out)))
			}
			relaunched = true
			relaunchAt = time.Now()
		}
	}

	s.mu.RLock()
	shouldWake := s.running && s.enabled && s.conn == nil
	s.mu.RUnlock()
	if shouldWake {
		s.triggerReconnect(false)
		_ = s.waitActiveConnReady(ctx, 5*time.Second)
	}

	// Eliminate the 1-second fake-green race: after relaunching ChatGPT.app, wait until either
	// (a) ChatGPT.app connects via the loopback WebSocket bridge (bridgeActiveConns > 0),
	// (b) an explicit attached daemon/proxy child is observed,
	// (c) ChatGPT.app runs stably for >= stableWindow (2.5s) in TakeoverAttached without spawning private stdio,
	// or (d) ChatGPT.app relapses into spawning a private stdio app-server (return honest TakeoverUnattachedStdio).
	if relaunched {
		codexHome := s.codexHome()
		deadline := time.Now().Add(verifyTimeout)
		mainSeenAt := time.Time{}
		for ctx.Err() == nil {
			curProcs, pErr := lister(ctx)
			activeConns := s.ActiveBridgeConns()
			if pErr == nil {
				curMainPIDs := findChatGPTMainPIDs(curProcs, appBundle)
				if len(curMainPIDs) == 0 {
					if opener != nil {
						// Unit test mock opener did not synthesize a post-relaunch process entry (e.g. C18).
						break
					}
				} else {
					if mainSeenAt.IsZero() {
						mainSeenAt = time.Now()
					}
					snapshotLister := func(context.Context) ([]ProcessEntry, error) { return curProcs, nil }
					st := detectDesktopTakeoverState(ctx, PreflightOptions{
						ChatGPTAppPath:    appBundle,
						ActiveBridgeConns: activeConns,
						ProcessLister:     snapshotLister,
					}, codexHome, time.Now())
					if st == TakeoverUnattachedStdio {
						break
					}
					if st == TakeoverAttached {
						if activeConns > 0 || hasExplicitAttachedAppServerChild(curProcs, appBundle) {
							break
						}
						sinceRef := relaunchAt
						if !mainSeenAt.IsZero() && mainSeenAt.After(sinceRef) {
							sinceRef = mainSeenAt
						}
						if time.Since(sinceRef) >= stableWindow {
							break
						}
					}
				}
			}
			if time.Now().After(deadline) {
				break
			}
			timer := time.NewTimer(verifyInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
	}

	res := s.Preflight(ctx, "")
	if res.TakeoverState == TakeoverUnattachedStdio {
		res.State = "needs_takeover"
		res.Summary = "桌面 ChatGPT.app 重启后仍拉起了私有 stdio app-server（未接入本机共享守护），请确认网关端口可访问后重试"
	}
	s.broadcastStatusChanged()
	return res, nil
}

func (s *Service) waitActiveConnReady(ctx context.Context, maxWait time.Duration) error {
	if s == nil || maxWait <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if conn, err := s.activeConn(); err == nil && conn != nil && !conn.isClosed() {
		return nil
	}
	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if conn, err := s.activeConn(); err == nil && conn != nil && !conn.isClosed() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return ErrServiceUnavailable
		case <-ticker.C:
		}
	}
}

func findChatGPTMainPIDs(procs []ProcessEntry, appBundle string) []int {
	_, ordered := findChatGPTMainTargets(procs, appBundle)
	return ordered
}

func filterVerifiedSnapshotTargets(
	curProcs []ProcessEntry,
	appBundle string,
	initialTargets map[int]ProcessTarget,
	initialOrder []int,
) []ProcessEntry {
	if len(curProcs) == 0 || len(initialTargets) == 0 {
		return nil
	}
	expectedExe := expectedChatGPTMainExecutable(appBundle)
	byPID := make(map[int]ProcessEntry, len(curProcs))
	for _, p := range curProcs {
		byPID[p.PID] = p
	}
	var verified []ProcessEntry
	for _, pid := range initialOrder {
		snap, inSnap := initialTargets[pid]
		if !inSnap || snap.ExePath != expectedExe {
			continue
		}
		cur, exists := byPID[pid]
		if !exists {
			continue
		}
		curExe, ok := matchChatGPTMainExecutable(cur.Command, appBundle)
		if !ok || curExe != expectedExe || curExe != snap.ExePath {
			continue
		}
		if cur.ElapsedSec < snap.InitialElapsedSec {
			continue
		}
		verified = append(verified, cur)
	}
	return verified
}

func (s *Service) verifyProcessTargetExecutable(ctx context.Context, entry ProcessEntry, appBundle string) error {
	expectedExe := expectedChatGPTMainExecutable(appBundle)
	curExe, ok := matchChatGPTMainExecutable(entry.Command, appBundle)
	if !ok || curExe != expectedExe {
		return fmt.Errorf("拒绝向非主程序进程 PID %d 发送信号 (command=%q, want=%q)", entry.PID, entry.Command, expectedExe)
	}
	if s.cfg.ProcessVerifier != nil {
		if err := s.cfg.ProcessVerifier(ctx, entry, expectedExe); err != nil {
			return fmt.Errorf("无法确认 PID %d 的真实可执行文件身份 (%q): %w", entry.PID, expectedExe, err)
		}
		return nil
	}
	if s.cfg.ProcessSignaler == nil && s.cfg.ProcessLister == nil && s.cfg.GOOS == "darwin" {
		if err := verifyDarwinProcessExecutableOS(ctx, entry.PID, expectedExe); err != nil {
			return fmt.Errorf("无法确认 PID %d 的真实可执行文件身份 (%q): %w", entry.PID, expectedExe, err)
		}
	}
	return nil
}

func (s *Service) defaultQuitChatGPTApp(
	ctx context.Context,
	lister func(context.Context) ([]ProcessEntry, error),
	appBundle string,
	initialTargets map[int]ProcessTarget,
	initialOrder []int,
) error {
	if len(initialTargets) == 0 || len(initialOrder) == 0 {
		return nil
	}
	if lister == nil {
		return fmt.Errorf("进程查询器未配置")
	}

	// C18 Step 1: Query and strictly verify target process executable identity BEFORE issuing any
	// AppleScript quit command or OS signal.
	preProcs, preErr := lister(ctx)
	if preErr != nil {
		return fmt.Errorf("退出前读取进程列表失败: %w", preErr)
	}
	preVerified := filterVerifiedSnapshotTargets(preProcs, appBundle, initialTargets, initialOrder)
	if len(preVerified) == 0 {
		return nil
	}
	for _, entry := range preVerified {
		if vErr := s.verifyProcessTargetExecutable(ctx, entry, appBundle); vErr != nil {
			return vErr
		}
	}

	var osaErr error
	if s.cfg.AppleScriptQuitter != nil {
		osaErr = s.cfg.AppleScriptQuitter(ctx, appBundle)
	} else if s.cfg.ProcessSignaler == nil && s.cfg.GOOS == "darwin" {
		qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		osaErr = exec.CommandContext(qCtx, "osascript", "-e", `tell application "ChatGPT" to quit`).Run()
		cancel()
	}

	graceWait := s.cfg.QuitGraceTimeout
	if graceWait <= 0 {
		graceWait = 4 * time.Second
	}
	effectiveGrace := graceWait
	if osaErr != nil {
		effectiveGrace = min(graceWait, 300*time.Millisecond)
	}
	pollStep := s.cfg.QuitPollInterval
	if pollStep <= 0 {
		pollStep = 150 * time.Millisecond
	}
	postWait := s.cfg.QuitPostTermWait
	if postWait <= 0 {
		postWait = 5 * time.Second
	}
	sendSignal := s.cfg.ProcessSignaler
	if sendSignal == nil {
		sendSignal = func(pid int, sig syscall.Signal) error {
			proc, err := os.FindProcess(pid)
			if err != nil || proc == nil {
				return err
			}
			return proc.Signal(sig)
		}
	}

	waitExited := func(maxWait time.Duration) ([]ProcessEntry, error) {
		deadline := time.Now().Add(maxWait)
		for {
			curProcs, err := lister(ctx)
			if err != nil {
				return nil, fmt.Errorf("等待进程退出期间读取进程列表失败: %w", err)
			}
			alive := filterVerifiedSnapshotTargets(curProcs, appBundle, initialTargets, initialOrder)
			if len(alive) == 0 {
				return nil, nil
			}
			if time.Now().After(deadline) {
				return alive, nil
			}
			time.Sleep(pollStep)
		}
	}

	stillAlive, waitErr := waitExited(effectiveGrace)
	if waitErr != nil {
		return waitErr
	}
	if len(stillAlive) > 0 {
		// Re-query process table and re-verify executable identity right before signaling to guard against
		// last-millisecond exit or PID reuse.
		curProcs, err := lister(ctx)
		if err != nil {
			return fmt.Errorf("发信号前重读进程列表失败，已中止发送信号: %w", err)
		}
		verifiedEntries := filterVerifiedSnapshotTargets(curProcs, appBundle, initialTargets, initialOrder)
		for _, entry := range verifiedEntries {
			if vErr := s.verifyProcessTargetExecutable(ctx, entry, appBundle); vErr != nil {
				return vErr
			}
		}
		var sigErrs []error
		for _, entry := range verifiedEntries {
			if sErr := sendSignal(entry.PID, syscall.SIGTERM); sErr != nil && !errors.Is(sErr, os.ErrProcessDone) && !errors.Is(sErr, syscall.ESRCH) {
				sigErrs = append(sigErrs, fmt.Errorf("PID %d SIGTERM 失败: %w", entry.PID, sErr))
			}
		}
		if len(verifiedEntries) > 0 {
			remaining, postErr := waitExited(postWait)
			if postErr != nil {
				return postErr
			}
			if len(remaining) > 0 {
				var alivePIDs []int
				for _, entry := range remaining {
					if vErr := s.verifyProcessTargetExecutable(ctx, entry, appBundle); vErr != nil {
						return fmt.Errorf("退出后复核残留进程 PID %d 身份失败: %w", entry.PID, vErr)
					}
					alivePIDs = append(alivePIDs, entry.PID)
				}
				if len(sigErrs) > 0 {
					return fmt.Errorf("终止旧 ChatGPT.app 实例失败（目标进程仍存活 %v）: %w", alivePIDs, errors.Join(sigErrs...))
				}
				return fmt.Errorf("旧 ChatGPT.app 实例在 SIGTERM 后仍未退出 (PID=%v)", alivePIDs)
			}
		}
		if len(sigErrs) > 0 {
			finalProcs, fErr := lister(ctx)
			if fErr != nil {
				return fmt.Errorf("发信号报错后复查进程列表失败: %w", errors.Join(append(sigErrs, fErr)...))
			}
			if rem := filterVerifiedSnapshotTargets(finalProcs, appBundle, initialTargets, initialOrder); len(rem) > 0 {
				return fmt.Errorf("终止旧 ChatGPT.app 实例失败: %w", errors.Join(sigErrs...))
			}
		}
	}
	return nil
}

func (s *Service) activeConn() (*rpcConn, error) {
	if s == nil {
		return nil, ErrServiceUnavailable
	}
	s.mu.RLock()
	conn := s.conn
	s.mu.RUnlock()
	if conn == nil {
		return nil, ErrServiceUnavailable
	}
	return conn, nil
}

// =========================================================================
// Typed JSON-RPC v2 Client Operations
// =========================================================================

func (s *Service) ListModels(ctx context.Context) ([]ModelInfo, error) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, err
	}
	var res struct {
		Data []ModelInfo `json:"data"`
	}
	if err := conn.Call(ctx, "model/list", map[string]any{"limit": 50}, &res); err != nil {
		return nil, err
	}
	return res.Data, nil
}

// Account and quota are one snapshot. A stale response from the old daemon
// or a request started before an account switch must not repopulate it.
func (s *Service) clearAccountLocked() {
	if s.account != nil || s.rateLimits != nil {
		s.quotaRolloutNotBeforeMs = time.Now().UnixMilli()
	}
	s.quotaGeneration++
	s.account = nil
	s.rateLimits = nil
	s.rateLimitsRefreshing = nil
	s.rateLimitsLastAttemptAt = time.Time{}
}

func (s *Service) readAccountOnConn(ctx context.Context, conn *rpcConn) (*AccountInfo, uint64, error) {
	s.mu.Lock()
	if s.conn != conn {
		s.mu.Unlock()
		return nil, 0, ErrConnClosed
	}
	s.quotaGeneration++
	gen := s.quotaGeneration
	s.mu.Unlock()

	var res AccountReadResult
	if err := conn.Call(ctx, "account/read", map[string]any{}, &res); err != nil {
		return nil, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != conn || gen != s.quotaGeneration {
		return nil, 0, ErrServiceUnavailable
	}
	if res.Account == nil {
		s.clearAccountLocked()
		// Avoid polling a logged-out daemon on every status request. A real
		// account/updated notification clears this cooldown immediately.
		s.rateLimitsLastAttemptAt = time.Now()
		return nil, 0, nil
	}
	if s.account != nil && *s.account != *res.Account {
		// Local rollout snapshots carry no account ID. Ignore data that
		// predates this switch, even when the new quota RPC times out.
		s.quotaRolloutNotBeforeMs = time.Now().UnixMilli()
		s.rateLimits = nil
	}
	cp := *res.Account
	s.account = &cp
	return res.Account, gen, nil
}

func (s *Service) ReadAccount(ctx context.Context) (*AccountInfo, error) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, err
	}
	acc, _, err := s.readAccountOnConn(ctx, conn)
	return acc, err
}

func (s *Service) ReadRateLimits(ctx context.Context) (*RateLimitsSnapshot, error) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, err
	}
	return s.readQuotaOnConn(ctx, conn, false)
}

func (s *Service) readQuotaOnConn(ctx context.Context, conn *rpcConn, fallback bool) (*RateLimitsSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	accCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	account, gen, err := s.readAccountOnConn(accCtx, conn)
	cancel()
	if err != nil || account == nil {
		return nil, err
	}
	var snap RateLimitsSnapshot
	rlCtx, cancel := context.WithTimeout(ctx, rateLimitsReadTimeout)
	err = conn.Call(rlCtx, "account/rateLimits/read", map[string]any{}, &snap)
	cancel()
	var local *RateLimitsSnapshot
	if err != nil && fallback {
		local = loadLatestRateLimitsFromRollouts(s.codexHome())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != conn || gen != s.quotaGeneration {
		return nil, ErrServiceUnavailable
	}
	if err == nil {
		snap.UpdatedAtMs = time.Now().UnixMilli()
		s.rateLimits = &snap
	} else if !fallback {
		return nil, err
	} else if local != nil && local.UpdatedAtMs > s.quotaRolloutNotBeforeMs &&
		(s.rateLimits == nil || local.UpdatedAtMs > s.rateLimits.UpdatedAtMs) {
		s.rateLimits = local
	}
	if s.rateLimits == nil {
		return nil, err
	}
	cp := *s.rateLimits
	return &cp, nil
}

func (s *Service) handleRateLimitsUpdatedNotification(params json.RawMessage) {
	if s == nil || len(params) == 0 {
		return
	}
	var raw struct {
		RateLimits          json.RawMessage `json:"rateLimits"`
		RateLimitsByLimitID json.RawMessage `json:"rateLimitsByLimitId"`
	}
	if json.Unmarshal(params, &raw) != nil {
		return
	}
	if len(bytes.TrimSpace(raw.RateLimits)) == 0 && len(bytes.TrimSpace(raw.RateLimitsByLimitID)) == 0 {
		return
	}
	s.mu.Lock()
	if s.account == nil || s.conn == nil {
		s.mu.Unlock()
		return
	}
	s.rateLimits = &RateLimitsSnapshot{
		RateLimits:          raw.RateLimits,
		RateLimitsByLimitID: raw.RateLimitsByLimitID,
		UpdatedAtMs:         time.Now().UnixMilli(),
	}
	s.mu.Unlock()
	s.broadcastStatusChanged()
}

func (s *Service) seedRateLimitsFromRolloutsIfEmpty() *RateLimitsSnapshot {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	existing, gen, account := s.rateLimits, s.quotaGeneration, s.account
	s.mu.RUnlock()
	if account == nil {
		return nil
	}
	if existing != nil {
		cp := *existing
		return &cp
	}
	snap := loadLatestRateLimitsFromRollouts(s.codexHome())
	if snap == nil {
		return nil
	}
	s.mu.Lock()
	if gen != s.quotaGeneration || snap.UpdatedAtMs <= s.quotaRolloutNotBeforeMs {
		s.mu.Unlock()
		return nil
	}
	if s.rateLimits == nil {
		cp := *snap
		s.rateLimits = &cp
		existing = s.rateLimits
	} else {
		existing = s.rateLimits
	}
	cp := *existing
	s.mu.Unlock()
	return &cp
}

// EnsureRateLimitsFresh seeds missing rate limits from local rollouts immediately and triggers
// a bounded, cooldown-protected background RPC refresh when cached limits are absent or stale.
func (s *Service) EnsureRateLimitsFresh() {
	if s == nil {
		return
	}
	s.mu.RLock()
	enabled := s.enabled
	conn := s.conn
	rl := s.rateLimits
	s.mu.RUnlock()
	if !enabled || conn == nil {
		return
	}
	if rl == nil {
		s.seedRateLimitsFromRolloutsIfEmpty()
		s.refreshRateLimitsAsync(conn, false)
	} else if rl.UpdatedAtMs > 0 && time.Since(time.UnixMilli(rl.UpdatedAtMs)) >= rateLimitsStaleTTL {
		s.refreshRateLimitsAsync(conn, false)
	}
}

// RefreshRateLimits actively queries `account/rateLimits/read` (with generous timeout) and falls
// back to the freshest local rollout `token_count.rate_limits` snapshot if upstream RPC times out.
func (s *Service) RefreshRateLimits(ctx context.Context) (*RateLimitsSnapshot, error) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, err
	}
	snap, err := s.readQuotaOnConn(ctx, conn, true)
	s.broadcastStatusChanged()
	return snap, err
}

func (s *Service) refreshRateLimitsAsync(conn *rpcConn, force bool) <-chan struct{} {
	if s == nil || conn == nil {
		return nil
	}
	now := time.Now()
	s.mu.Lock()
	if s.rateLimitsRefreshing != nil || s.conn != conn {
		s.mu.Unlock()
		return nil
	}
	if !force && !s.rateLimitsLastAttemptAt.IsZero() && now.Sub(s.rateLimitsLastAttemptAt) < rateLimitsAutoRefreshCooldown {
		s.mu.Unlock()
		return nil
	}
	done := make(chan struct{})
	s.rateLimitsRefreshing = done
	s.rateLimitsLastAttemptAt = now
	rootCtx := s.connRootCtx
	s.mu.Unlock()

	if rootCtx == nil {
		rootCtx = context.Background()
	}
	go func() {
		defer close(done)
		defer func() {
			s.mu.Lock()
			if s.rateLimitsRefreshing == done {
				s.rateLimitsRefreshing = nil
			}
			s.mu.Unlock()
		}()
		_, _ = s.readQuotaOnConn(rootCtx, conn, true)
		if s.isCurrentConn(conn) {
			s.broadcastStatusChanged()
		}
	}()
	return done
}

func (s *Service) effectiveIdleReconcileDelay() time.Duration {
	s.idleReconcileMu.Lock()
	d := s.idleReconcileDelay
	s.idleReconcileMu.Unlock()
	if d > 0 {
		return d
	}
	return 350 * time.Millisecond
}

func (s *Service) effectiveFinalAnswerReconcileDelay() time.Duration {
	s.idleReconcileMu.Lock()
	d := s.finalAnswerReconcileDelay
	s.idleReconcileMu.Unlock()
	if d > 0 {
		return d
	}
	return 1500 * time.Millisecond
}

// scheduleIdleTurnReconcile debounces a short verification read when upstream signals
// thread.status=idle or final_answer item completion without a matching turn/completed frame.
func (s *Service) scheduleIdleTurnReconcile(connEpoch uint64, rawID, expectedTurnID string, delay time.Duration) {
	if s == nil || rawID == "" || expectedTurnID == "" {
		return
	}
	if delay <= 0 {
		delay = 350 * time.Millisecond
	}
	s.idleReconcileMu.Lock()
	if s.idleReconcileTimers == nil {
		s.idleReconcileTimers = make(map[string]*time.Timer)
	}
	if prev := s.idleReconcileTimers[rawID]; prev != nil {
		prev.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(delay, func() {
		s.idleReconcileMu.Lock()
		if s.idleReconcileTimers[rawID] != t {
			s.idleReconcileMu.Unlock()
			return
		}
		delete(s.idleReconcileTimers, rawID)
		s.idleReconcileMu.Unlock()

		if connEpoch != 0 && s.state.CurrentConnEpoch() != connEpoch {
			return
		}
		curTurnID := s.state.ActiveTurnID(rawID)
		if curTurnID == "" || curTurnID != expectedTurnID {
			return
		}
		conn, err := s.activeConn()
		if err != nil || conn == nil {
			return
		}
		s.reconcileIdleActiveThreadAsync(conn, rawID)
	})
	s.idleReconcileTimers[rawID] = t
	s.idleReconcileMu.Unlock()
}

func (s *Service) reconcileIdleActiveThreadAsync(conn *rpcConn, rawID string) {
	if s == nil || conn == nil || rawID == "" {
		return
	}
	s.idleReconcileMu.Lock()
	if s.idleReconciling == nil {
		s.idleReconciling = make(map[string]bool)
	}
	if s.idleReconciling[rawID] {
		s.idleReconcileMu.Unlock()
		return
	}
	s.idleReconciling[rawID] = true
	s.idleReconcileMu.Unlock()

	s.mu.RLock()
	rootCtx := s.connRootCtx
	s.mu.RUnlock()
	if rootCtx == nil {
		rootCtx = context.Background()
	}
	go func() {
		defer func() {
			s.idleReconcileMu.Lock()
			delete(s.idleReconciling, rawID)
			s.idleReconcileMu.Unlock()
		}()
		rCtx, cancel := context.WithTimeout(rootCtx, 10*time.Second)
		defer cancel()
		if !s.isCurrentOrUnboundConn(conn) {
			return
		}
		_, _ = s.ReadThread(rCtx, rawID)
	}()
}

func (s *Service) isThreadOversized(rawID string) bool {
	if s == nil || rawID == "" {
		return false
	}
	s.mu.RLock()
	over := s.oversizedThreads[rawID]
	s.mu.RUnlock()
	return over
}

func (s *Service) markThreadOversized(rawID string) {
	if s == nil || rawID == "" {
		return
	}
	s.mu.Lock()
	if s.oversizedThreads == nil {
		s.oversizedThreads = make(map[string]bool)
	}
	s.oversizedThreads[rawID] = true
	s.mu.Unlock()
}

func isOversizedHistoryError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrOversizedRPCMessage) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "read limit") ||
		strings.Contains(msg, "message too big") ||
		strings.Contains(msg, "message too large") ||
		strings.Contains(msg, "response too large") ||
		strings.Contains(msg, "exceeded safety read limit")
}

func isAuthoritativeThreadNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(rpcErr.Message))
	return (rpcErr.Code == -32602 || rpcErr.Code == -32004 || rpcErr.Code == 404) &&
		(msg == "thread not found" || msg == "no such thread" || msg == "unknown thread" || msg == "thread_not_found")
}

func isThreadClosingRPCError(err error) bool {
	if err == nil {
		return false
	}
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(rpcErr.Message))
	return strings.Contains(msg, "is closing") && strings.Contains(msg, "retry")
}

func (s *Service) markOversizedIfLargeRollout(rawID string) {
	if s == nil || rawID == "" || s.isThreadOversized(rawID) {
		return
	}
	thresh := largeRolloutBootstrapThresholdBytes
	if thresh <= 0 {
		return
	}
	if s.rolloutFileSizeBytes(rawID) >= thresh {
		s.markThreadOversized(rawID)
	}
}

func (s *Service) ensureThreadResumedOnConn(ctx context.Context, conn *rpcConn, rawID string) error {
	if conn != nil && conn.isThreadResumed(rawID) {
		return nil
	}
	s.markOversizedIfLargeRollout(rawID)
	_, err := s.resumeThreadSingleflight(ctx, conn, rawID)
	return err
}

func (s *Service) resumeThreadSingleflight(ctx context.Context, conn *rpcConn, rawID string) (ThreadDetail, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if conn == nil {
		return ThreadDetail{}, ErrServiceUnavailable
	}
	rawID = RawThreadID(rawID)
	if rawID == "" {
		return ThreadDetail{}, fmt.Errorf("threadId is required")
	}
	if conn.isThreadResumed(rawID) {
		return ThreadDetail{ID: rawID}, nil
	}

	resumeWatermark := s.state.CaptureThreadReadWatermark(rawID)
	sfKey := fmt.Sprintf("%p:%s", conn, rawID)
	s.resumeMu.Lock()
	if conn.isThreadResumed(rawID) {
		s.resumeMu.Unlock()
		return ThreadDetail{ID: rawID}, nil
	}
	if s.resumeFlights == nil {
		s.resumeFlights = make(map[string]*resumeThreadFlight)
	}
	flight, exists := s.resumeFlights[sfKey]
	if exists {
		flight.waiters++
		s.resumeMu.Unlock()
	} else {
		flightCtx, flightCancel := context.WithCancel(context.Background())
		flight = &resumeThreadFlight{
			done:    make(chan struct{}),
			waiters: 1,
			cancel:  flightCancel,
		}
		s.resumeFlights[sfKey] = flight
		s.resumeMu.Unlock()

		go func() {
			defer func() {
				flightCancel()
				s.resumeMu.Lock()
				delete(s.resumeFlights, sfKey)
				s.resumeMu.Unlock()
				close(flight.done)
			}()

			var resumeRes struct {
				Thread ThreadDetail `json:"thread"`
			}
			params := map[string]any{"threadId": rawID}
			if s.isThreadOversized(rawID) {
				params["excludeTurns"] = true
				params["includeTurns"] = false
			}
			err := conn.Call(flightCtx, "thread/resume", params, &resumeRes)
			if err != nil && isOversizedHistoryError(err) && !s.isThreadOversized(rawID) {
				s.markThreadOversized(rawID)
				err = conn.Call(flightCtx, "thread/resume", map[string]any{
					"threadId":     rawID,
					"excludeTurns": true,
					"includeTurns": false,
				}, &resumeRes)
			}
			if err == nil && ((resumeRes.Thread.ID != "" && RawThreadID(resumeRes.Thread.ID) != rawID) ||
				(resumeRes.Thread.ID == "" && (len(resumeRes.Thread.Turns) != 0 || len(resumeRes.Thread.Status) != 0))) {
				err = errors.New("thread/resume returned mismatched thread identity")
			}
			if err == nil && (!s.isCurrentOrUnboundConn(conn) || s.state.CurrentConnEpoch() != resumeWatermark.ConnEpoch) {
				err = ErrConnClosed
			}
			if err == nil || isAlreadyResumedError(err) {
				conn.markThreadResumed(rawID)
				if err == nil {
					if resumeRes.Thread.Name != "" || resumeRes.Thread.Preview != "" || resumeRes.Thread.Cwd != "" {
						s.state.RememberThreadMeta(rawID, firstNonEmptyStr(resumeRes.Thread.Name, resumeRes.Thread.Preview), resumeRes.Thread.Cwd)
					}
					if len(resumeRes.Thread.Turns) > 0 {
						// Match thread/read, including interrupted turns that continue under
						// the same ID. Merge only once, with the original RPC watermark.
						s.state.MergeThreadDetailWithWatermark(&resumeRes.Thread, &resumeWatermark)
					}
				}
			}
			flight.thread = resumeRes.Thread
			flight.err = err
		}()
	}

	select {
	case <-flight.done:
		return flight.thread, flight.err
	case <-ctx.Done():
		s.resumeMu.Lock()
		flight.waiters--
		shouldCancel := flight.waiters <= 0
		s.resumeMu.Unlock()
		if shouldCancel && flight.cancel != nil {
			flight.cancel()
		}
		return ThreadDetail{}, ctx.Err()
	}
}

func (s *Service) waitReconnectedActiveConn(ctx context.Context, deadConn *rpcConn) (*rpcConn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	deadlineTimer := time.NewTimer(2500 * time.Millisecond)
	defer deadlineTimer.Stop()
	ticker := time.NewTicker(15 * time.Millisecond)
	defer ticker.Stop()
	for {
		if conn, err := s.activeConn(); err == nil && conn != nil && conn != deadConn && !conn.isClosed() {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadlineTimer.C:
			return nil, ErrServiceUnavailable
		case <-ticker.C:
		}
	}
}

func (s *Service) readThreadBoundedFallback(ctx context.Context, conn *rpcConn, rawID string) (*ThreadDetail, error) {
	wm := s.state.CaptureThreadReadWatermark(rawID)
	// The header and newest page are independent read-only RPCs. Dispatch
	// both before waiting so a large conversation needs only one round trip.
	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var turnsRes struct {
		NextCursor string         `json:"nextCursor"`
		Data       []TurnSnapshot `json:"data"`
		Turns      []TurnSnapshot `json:"turns"`
	}
	turnsDone := make(chan error, 1)
	go func() {
		turnsDone <- conn.Call(readCtx, "thread/turns/list", map[string]any{
			"threadId": rawID,
			"limit":    20,
		}, &turnsRes)
	}()
	var hdrRes struct {
		Thread ThreadDetail `json:"thread"`
	}
	var td ThreadDetail
	if err := conn.Call(ctx, "thread/read", map[string]any{
		"threadId":     rawID,
		"includeTurns": false,
		"excludeTurns": true,
	}, &hdrRes); err != nil {
		if !isOversizedHistoryError(err) {
			return nil, err
		}
		// Even excludeTurns:true returned an oversized payload (e.g. older daemon ignoring excludeTurns):
		// synthesize thread metadata from StateStore cache while keeping the shared connection alive!
		cachedTitle, cachedCwd := s.state.CachedThreadMeta(rawID)
		td = ThreadDetail{
			ID:   rawID,
			Name: cachedTitle,
			Cwd:  cachedCwd,
		}
	} else {
		td = hdrRes.Thread
	}
	if RawThreadID(td.ID) != rawID {
		return nil, errors.New("thread/read returned mismatched thread identity")
	}
	td.ID = rawID

	tErr := <-turnsDone
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if tErr == nil {
		if len(turnsRes.Data) > 0 {
			td.Turns = turnsRes.Data
		} else if len(turnsRes.Turns) > 0 {
			td.Turns = turnsRes.Turns
		}
		if len(td.Turns) > 0 {
			path := s.rolloutPath(rawID, td.Path)
			if path != "" {
				enrichTurnSnapshotsFromRollout(rawID, path, td.Turns)
			}
			normalizeTurnsChronologicalOrder(td.Turns)
			if path != "" {
				enrichTurnItemsFromRolloutTail(rawID, path, td.Turns)
			}
		}
	}
	statusActive, statusWaiting := parseThreadStatusFlags(td.Status)
	s.state.MergeThreadDetailWithWatermark(&td, &wm)
	if td.IsLoaded || td.IsRunning || statusActive || statusWaiting {
		_ = s.ensureThreadResumedOnConn(ctx, conn, rawID)
	}
	if len(td.Turns) == 0 {
		noticeText := "⚠️ 该长会话完整历史体积超出单次安全传输上限，已自动切换为轻量分段保护模式（保留会话头与实时增量输出）。"
		if !conn.isThreadResumed(rawID) {
			noticeText = "⚠️ 该长会话完整历史体积超出单次安全传输上限，且当前守护进程不支持轻量恢复订阅，已降级为静态会话头只读模式（实时增量输出不可用）。"
		}
		td.Turns = []TurnSnapshot{
			{
				ID:     "history_truncated_notice",
				Status: "completed",
				Items: []TurnItemSnapshot{
					{
						ID:        "history_truncated_msg",
						Type:      "agentMessage",
						Text:      noticeText,
						TextBytes: int64(len(noticeText)),
					},
				},
			},
		}
	}
	boundThreadDetailForDelivery(&td)
	if tErr == nil && td.NextHistoryCursor == "" && turnsRes.NextCursor != "" {
		td.HistoryTruncated = true
		td.NextHistoryCursor = historyPosition{Upstream: true, Source: turnsRes.NextCursor}.encode()
	}
	return &td, nil
}

func cloneSlimThreadsForCache(src []ThreadDetail) []ThreadDetail {
	if len(src) == 0 {
		return []ThreadDetail{}
	}
	out := make([]ThreadDetail, len(src))
	for i := range src {
		cp := src[i]
		cp.Turns = nil
		cp.PendingApprovals = nil
		out[i] = cp
	}
	return out
}

func (s *Service) canServeThreadsFromHotCacheLocked(conn *rpcConn, limit int) bool {
	if !s.threadsCacheValid || s.threadsCacheConn != conn {
		return false
	}
	if limit == s.threadsCacheLimit {
		return true
	}
	if s.threadsCacheNextCursor == "" && limit >= len(s.threadsCacheData) {
		return true
	}
	return false
}

func (s *Service) markThreadsCacheDirty() {
	if s == nil {
		return
	}
	s.listMu.Lock()
	s.threadsCacheDirty = true
	s.listMu.Unlock()
}

func (s *Service) markThreadsCacheDirtyAndRefresh() {
	if s == nil {
		return
	}
	s.markThreadsCacheDirty()
	if conn, err := s.activeConn(); err == nil && conn != nil {
		s.refreshThreadsCacheAsync(conn)
	}
}

func (s *Service) upsertThreadIntoCache(td ThreadDetail) {
	if s == nil {
		return
	}
	rawID := RawThreadID(td.ID)
	if rawID == "" {
		return
	}
	cp := td
	cp.ID = rawID
	cp.Turns = nil
	cp.PendingApprovals = nil

	s.listMu.Lock()
	defer s.listMu.Unlock()
	s.threadsCacheDirty = true
	if !s.threadsCacheValid {
		return
	}
	existingIdx := -1
	for i := range s.threadsCacheData {
		if RawThreadID(s.threadsCacheData[i].ID) == rawID {
			existingIdx = i
			break
		}
	}
	if existingIdx >= 0 {
		prev := s.threadsCacheData[existingIdx]
		if cp.Name == "" {
			cp.Name = prev.Name
		}
		if cp.Preview == "" {
			cp.Preview = prev.Preview
		}
		if cp.Cwd == "" {
			cp.Cwd = prev.Cwd
		}
		next := make([]ThreadDetail, 0, len(s.threadsCacheData))
		next = append(next, cp)
		next = append(next, s.threadsCacheData[:existingIdx]...)
		next = append(next, s.threadsCacheData[existingIdx+1:]...)
		s.threadsCacheData = next
		return
	}
	next := make([]ThreadDetail, 0, len(s.threadsCacheData)+1)
	next = append(next, cp)
	next = append(next, s.threadsCacheData...)
	if s.threadsCacheLimit > 0 && len(next) > s.threadsCacheLimit {
		next = next[:s.threadsCacheLimit]
	}
	s.threadsCacheData = next
}

func (s *Service) removeThreadFromCache(threadID string) {
	if s == nil {
		return
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return
	}
	s.listMu.Lock()
	defer s.listMu.Unlock()
	s.threadsCacheDirty = true
	if !s.threadsCacheValid || len(s.threadsCacheData) == 0 {
		return
	}
	next := make([]ThreadDetail, 0, len(s.threadsCacheData))
	for i := range s.threadsCacheData {
		if RawThreadID(s.threadsCacheData[i].ID) != rawID {
			next = append(next, s.threadsCacheData[i])
		}
	}
	s.threadsCacheData = next
}

func (s *Service) renameThreadInCache(threadID, cleanName string) {
	if s == nil {
		return
	}
	rawID := RawThreadID(threadID)
	if rawID == "" || cleanName == "" {
		return
	}
	s.listMu.Lock()
	defer s.listMu.Unlock()
	s.threadsCacheDirty = true
	if !s.threadsCacheValid {
		return
	}
	for i := range s.threadsCacheData {
		if RawThreadID(s.threadsCacheData[i].ID) == rawID {
			s.threadsCacheData[i].Name = cleanName
		}
	}
}

func (s *Service) refreshThreadsCacheAsync(conn *rpcConn) {
	if s == nil || conn == nil || conn.isClosed() || !s.isCurrentOrUnboundConn(conn) {
		return
	}
	s.listMu.Lock()
	if s.threadsBgRefreshing {
		s.threadsCacheDirty = true
		s.listMu.Unlock()
		return
	}
	if s.threadsBgLastFailConn == conn && !s.threadsBgLastFailedAt.IsZero() && time.Since(s.threadsBgLastFailedAt) < threadsBgFailCooldown {
		s.threadsCacheDirty = true
		s.listMu.Unlock()
		return
	}
	s.threadsBgRefreshing = true
	targetLimit := max(s.threadsCacheLimit, threadsHotCachePrewarmLimit)
	s.listMu.Unlock()

	go func() {
		defer func() {
			s.listMu.Lock()
			s.threadsBgRefreshing = false
			s.listMu.Unlock()
		}()
		if conn.isClosed() || !s.isCurrentOrUnboundConn(conn) {
			return
		}
		s.mu.RLock()
		baseCtx := s.connRootCtx
		s.mu.RUnlock()
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		bgCtx, cancel := context.WithTimeout(baseCtx, threadsBgRefreshTimeout)
		stopWatch := make(chan struct{})
		go func() {
			select {
			case <-conn.Done():
				cancel()
			case <-stopWatch:
			}
		}()
		defer func() {
			close(stopWatch)
			cancel()
		}()
		_, _, refreshErr := s.fetchThreadsListSingleflight(bgCtx, conn, targetLimit, "")
		s.listMu.Lock()
		if refreshErr != nil && !conn.isClosed() && s.isCurrentOrUnboundConn(conn) {
			s.threadsBgLastFailedAt = time.Now()
			s.threadsBgLastFailConn = conn
		} else if refreshErr == nil {
			s.threadsBgLastFailedAt = time.Time{}
			s.threadsBgLastFailConn = nil
		}
		s.listMu.Unlock()
	}()
}

func parseThreadAnyTimestampMs(raw any) int64 {
	switch v := raw.(type) {
	case nil:
		return 0
	case int64:
		if v <= 0 {
			return 0
		}
		if v < 1_000_000_000_000 {
			return v * 1000
		}
		return v
	case int:
		return parseThreadAnyTimestampMs(int64(v))
	case float64:
		if v <= 0 {
			return 0
		}
		if v < 1e12 {
			return int64(v * 1000)
		}
		return int64(v)
	case json.Number:
		if iv, err := v.Int64(); err == nil {
			return parseThreadAnyTimestampMs(iv)
		}
		if fv, err := v.Float64(); err == nil {
			return parseThreadAnyTimestampMs(fv)
		}
		return 0
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0
		}
		if iv, err := strconv.ParseInt(s, 10, 64); err == nil {
			return parseThreadAnyTimestampMs(iv)
		}
		if fv, err := strconv.ParseFloat(s, 64); err == nil {
			return parseThreadAnyTimestampMs(fv)
		}
		if ts, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return ts.UnixMilli()
		}
		if ts, err := time.Parse(time.RFC3339, s); err == nil {
			return ts.UnixMilli()
		}
		return 0
	default:
		return 0
	}
}

func threadLastActivityMs(td *ThreadDetail) int64 {
	if td == nil {
		return 0
	}
	u := parseThreadAnyTimestampMs(td.UpdatedAt)
	c := parseThreadAnyTimestampMs(td.CreatedAt)
	if u >= c {
		return u
	}
	return c
}

func sortThreadsByLastActivityDesc(threads []ThreadDetail) {
	if len(threads) <= 1 {
		return
	}
	sort.SliceStable(threads, func(i, j int) bool {
		return threadLastActivityMs(&threads[i]) > threadLastActivityMs(&threads[j])
	})
}

func (s *Service) ListThreads(ctx context.Context, limit int, cursor string) ([]ThreadDetail, string, error) {
	return s.ListThreadsWithOptions(ctx, limit, cursor, false)
}

func (s *Service) ListThreadsWithOptions(ctx context.Context, limit int, cursor string, forceRefresh bool) ([]ThreadDetail, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := s.activeConn()
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	cleanCursor := strings.TrimSpace(cursor)
	if cleanCursor == "" && !forceRefresh {
		s.listMu.Lock()
		if s.canServeThreadsFromHotCacheLocked(conn, limit) {
			out := cloneSlimThreadsForCache(s.threadsCacheData)
			nextCur := s.threadsCacheNextCursor
			cacheFetchedAtMs := s.threadsCacheAt.UnixMilli()
			needBg := s.threadsCacheDirty || time.Since(s.threadsCacheAt) >= threadsHotCacheFreshTTL
			s.listMu.Unlock()
			for i := range out {
				s.state.EnrichThreadListItemWithCacheTime(&out[i], cacheFetchedAtMs)
			}
			ApplyNativeProjectOverlay(out, s.ListNativeProjects(ctx))
			sortThreadsByLastActivityDesc(out)
			if needBg {
				s.refreshThreadsCacheAsync(conn)
			}
			return out, nextCur, nil
		}
		s.listMu.Unlock()
	}
	return s.fetchThreadsListSingleflight(ctx, conn, limit, cleanCursor)
}

func (s *Service) fetchThreadsListSingleflight(ctx context.Context, conn *rpcConn, limit int, cleanCursor string) ([]ThreadDetail, string, error) {
	sfKey := fmt.Sprintf("%p:%d:%s", conn, limit, cleanCursor)

	s.listMu.Lock()
	if existing, ok := s.listFlights[sfKey]; ok {
		s.listMu.Unlock()
		select {
		case <-existing.done:
			if existing.err != nil {
				return nil, "", existing.err
			}
			out := cloneSlimThreadsForCache(existing.data)
			for i := range out {
				s.state.EnrichThreadListItem(&out[i])
			}
			ApplyNativeProjectOverlay(out, s.ListNativeProjects(ctx))
			sortThreadsByLastActivityDesc(out)
			return out, existing.nextCursor, nil
		case <-ctx.Done():
			return nil, "", ctx.Err()
		}
	}
	flight := &listThreadsFlight{done: make(chan struct{})}
	if s.listFlights == nil {
		s.listFlights = make(map[string]*listThreadsFlight)
	}
	s.listFlights[sfKey] = flight
	needLoadedRefresh := s.loadedListConn != conn || time.Since(s.loadedListFetchedAt) >= loadedThreadsShortTTL
	flightStartedDirty := s.threadsCacheDirty
	s.listMu.Unlock()

	defer func() {
		s.listMu.Lock()
		delete(s.listFlights, sfKey)
		s.listMu.Unlock()
		close(flight.done)
	}()

	// Refresh all paginated loaded thread IDs best-effort with short-TTL sharing across bursts.
	if needLoadedRefresh {
		var (
			allLoaded   []string
			seenLoaded  = make(map[string]bool)
			seenCursors = make(map[string]bool)
			lCursor     string
			lOK         = true
		)
		for page := 0; page < maxLoadedListPages; page++ {
			lParams := map[string]any{}
			if lCursor != "" {
				lParams["cursor"] = lCursor
			}
			var loadedPage struct {
				Data       []string `json:"data"`
				NextCursor string   `json:"nextCursor"`
			}
			if conn.Call(ctx, "thread/loaded/list", lParams, &loadedPage) != nil {
				lOK = false
				break
			}
			for _, id := range loadedPage.Data {
				if rawID := RawThreadID(id); rawID != "" && !seenLoaded[rawID] {
					seenLoaded[rawID] = true
					allLoaded = append(allLoaded, rawID)
				}
			}
			next := strings.TrimSpace(loadedPage.NextCursor)
			if next == "" {
				break
			}
			if seenCursors[next] || page == maxLoadedListPages-1 {
				lOK = false
				break
			}
			seenCursors[next] = true
			lCursor = next
		}
		if lOK {
			s.state.SetLoadedThreads(allLoaded)
			s.listMu.Lock()
			s.loadedListConn = conn
			s.loadedListFetchedAt = time.Now()
			s.listMu.Unlock()
		}
	}

	params := map[string]any{
		"limit":   limit,
		"sortKey": "updated_at",
	}
	if cleanCursor != "" {
		params["cursor"] = cleanCursor
	}
	var res struct {
		Data       []ThreadDetail `json:"data"`
		NextCursor string         `json:"nextCursor"`
	}
	listFetchStartAt := time.Now()
	if callErr := conn.Call(ctx, "thread/list", params, &res); callErr != nil {
		flight.err = callErr
		return nil, "", callErr
	}
	filtered := make([]ThreadDetail, 0, len(res.Data))
	for i := range res.Data {
		td := res.Data[i]
		if IsSubagentThread(&td) {
			s.state.MarkSubagentThread(td.ID, firstNonEmptyStr(td.ParentThreadID, td.AttachedToThreadID))
			continue
		}
		filtered = append(filtered, td)
	}
	slimData := cloneSlimThreadsForCache(filtered)
	flight.data = slimData
	flight.nextCursor = res.NextCursor

	if cleanCursor == "" && s.isCurrentOrUnboundConn(conn) {
		s.listMu.Lock()
		if !s.threadsCacheValid || s.threadsCacheConn != conn || limit >= s.threadsCacheLimit {
			s.threadsCacheConn = conn
			s.threadsCacheData = cloneSlimThreadsForCache(slimData)
			s.threadsCacheNextCursor = strings.TrimSpace(res.NextCursor)
			s.threadsCacheLimit = limit
			s.threadsCacheAt = listFetchStartAt
			s.threadsCacheValid = true
			if flightStartedDirty {
				s.threadsCacheDirty = false
			}
		}
		s.listMu.Unlock()
	}

	out := cloneSlimThreadsForCache(slimData)
	listFetchStartMs := listFetchStartAt.UnixMilli()
	nowMs := time.Now().UnixMilli()
	for i := range out {
		if classifyThreadStatus(out[i].Status).knownIdle && s.state.ShouldReconcileIdleActiveTurn(out[i].ID, nowMs, 4000) {
			s.reconcileIdleActiveThreadAsync(conn, out[i].ID)
		}
		s.state.EnrichThreadListItemWithCacheTime(&out[i], listFetchStartMs)
	}
	ApplyNativeProjectOverlay(out, s.ListNativeProjects(ctx))
	sortThreadsByLastActivityDesc(out)
	s.maybeAutoTitleRecentLongThreads(out)
	return out, res.NextCursor, nil
}

func (s *Service) ReadThread(ctx context.Context, threadID string) (*ThreadDetail, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := s.activeConn()
	if err != nil {
		return nil, err
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return nil, fmt.Errorf("threadId is required")
	}

	s.markOversizedIfLargeRollout(rawID)
	if s.isThreadOversized(rawID) {
		return s.readThreadBoundedFallback(ctx, conn, rawID)
	}

	wm := s.state.CaptureThreadReadWatermark(rawID)
	var res struct {
		Thread ThreadDetail `json:"thread"`
	}
	if err := conn.Call(ctx, "thread/read", map[string]any{
		"threadId":     rawID,
		"includeTurns": true,
	}, &res); err != nil {
		if isOversizedHistoryError(err) {
			s.markThreadOversized(rawID)
			nextConn := conn
			if nextConn.isClosed() {
				var wErr error
				nextConn, wErr = s.waitReconnectedActiveConn(ctx, conn)
				if wErr != nil {
					return nil, err
				}
			}
			return s.readThreadBoundedFallback(ctx, nextConn, rawID)
		}
		if isUnmaterializedThreadError(err) {
			// Brand-new threads have no rollout/turns materialized before their first turn.
			// Fall back to lightweight header read (or cached metadata) so the workbench composer stays usable.
			var hdrRes struct {
				Thread ThreadDetail `json:"thread"`
			}
			if hErr := conn.Call(ctx, "thread/read", map[string]any{
				"threadId":     rawID,
				"includeTurns": false,
				"excludeTurns": true,
			}, &hdrRes); hErr == nil && (hdrRes.Thread.ID == "" || RawThreadID(hdrRes.Thread.ID) == rawID) {
				res.Thread = hdrRes.Thread
				res.Thread.ID = rawID
			} else if isUnmaterializedThreadError(hErr) {
				cachedTitle, cachedCwd := s.state.CachedThreadMeta(rawID)
				res.Thread = ThreadDetail{
					ID:    rawID,
					Name:  cachedTitle,
					Cwd:   cachedCwd,
					Turns: []TurnSnapshot{},
				}
			} else {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	td := res.Thread
	if RawThreadID(td.ID) != rawID {
		return nil, errors.New("thread/read returned mismatched thread identity")
	}
	td.ID = rawID
	s.state.MergeThreadDetailWithWatermark(&td, &wm)

	if td.IsLoaded || td.IsRunning {
		_ = s.ensureThreadResumedOnConn(ctx, conn, rawID)
	}
	s.enrichRolloutTiming(rawID, td.Path, td.Turns)
	boundThreadDetailForDelivery(&td)
	return &td, nil
}

const (
	maxDeliveredThreadTotalBytes = 6 << 20   // 6 MiB target << 16 MiB Hub ceiling
	maxDeliveredItemTextBytes    = 512 << 10 // 512 KiB JSON-encoded per completed history message
	maxDeliveredTurnDiffBytes    = 256 << 10 // 256 KiB JSON-encoded per completed turn diff
	safeDeliveredTurnsBudget     = maxDeliveredThreadTotalBytes - (384 << 10)
)

func approxTurnSnapshotJSONBytes(tr *TurnSnapshot) int {
	if tr == nil {
		return 0
	}
	total := 192 + len(tr.ID) + len(tr.Status) + len(tr.NextItemsCursor) +
		exactJSONStringEncodedLen(tr.Diff) +
		exactJSONRawEncodedLen(tr.Plan) +
		exactJSONRawEncodedLen(tr.Error) +
		exactJSONRawEncodedLen(tr.TokenUsage)
	for i := range tr.Items {
		total += turnItemApproxJSONBytes(&tr.Items[i])
	}
	for i := range tr.PendingSteers {
		total += turnItemApproxJSONBytes(&tr.PendingSteers[i])
	}
	return total
}

func approxThreadDetailJSONBytes(td *ThreadDetail) int {
	if td == nil {
		return 0
	}
	total := 512 + len(td.ID) + len(td.CascadeID) + len(td.NextHistoryCursor) +
		exactJSONStringEncodedLen(td.Name) +
		exactJSONStringEncodedLen(td.Preview) +
		exactJSONStringEncodedLen(td.Cwd) +
		exactJSONRawEncodedLen(td.Status) +
		exactJSONRawEncodedLen(td.TokenUsage)
	for _, pa := range td.PendingApprovals {
		total += pendingApprovalApproxBytes(pa)
	}
	for i := range td.Turns {
		total += approxTurnSnapshotJSONBytes(&td.Turns[i])
	}
	return total
}

func boundSingleTurnForDelivery(tr *TurnSnapshot, isRunningTurn bool) {
	if tr == nil {
		return
	}
	const cmdLimit = cmdOutputHeadMaxBytes + cmdOutputTailMaxBytes
	diffCap := maxDeliveredTurnDiffBytes
	if isRunningTurn {
		diffCap = 1 << 20
	}
	if exactJSONStringEncodedLen(tr.Diff) > diffCap {
		orig := len(tr.Diff)
		marker := fmt.Sprintf("\n... [历史 Diff 超长已截断（原始 %d 字节），可通过分页按需检索] ...\n", orig)
		tr.Diff, _ = boundUTF8HeadTailByJSONBytes(tr.Diff, diffCap/4, (diffCap*3)/4, marker)
		tr.Truncated = true
	}
	if exactJSONRawEncodedLen(tr.Plan) > diffCap {
		tr.Plan = nil
		tr.Truncated = true
	}
	if exactJSONRawEncodedLen(tr.Error) > diffCap {
		tr.Error = nil
		tr.Truncated = true
	}
	if exactJSONRawEncodedLen(tr.TokenUsage) > diffCap {
		tr.TokenUsage = nil
		tr.Truncated = true
	}
	if len(tr.Items) == 0 {
		return
	}
	items := make([]TurnItemSnapshot, len(tr.Items))
	copy(items, tr.Items)
	textCap := maxDeliveredItemTextBytes
	if isRunningTurn {
		textCap = 2 << 20
	}
	for j := range items {
		it := &items[j]
		if exactJSONStringEncodedLen(it.AggregatedOutput) > cmdLimit {
			origBytes := max(it.OutputBytes, int64(len(it.AggregatedOutput)))
			marker := fmt.Sprintf("\n... [历史输出超长已截断（原始 %d 字节），保留首 64KB 与尾 256KB；完整分段可通过分页检索] ...\n", origBytes)
			it.AggregatedOutput, _ = boundUTF8HeadTailByJSONBytes(it.AggregatedOutput, cmdOutputHeadMaxBytes, cmdOutputTailMaxBytes, marker)
			it.Truncated = true
			it.OutputBytes = origBytes
		} else if len(it.AggregatedOutput) > 0 && it.OutputBytes == 0 && !it.Truncated {
			it.OutputBytes = int64(len(it.AggregatedOutput))
		}
		if exactJSONStringEncodedLen(it.Text) > textCap {
			origBytes := max(it.TextBytes, int64(len(it.Text)))
			marker := fmt.Sprintf("\n... [历史消息超长已截断（原始 %d 字节），可通过分页检索] ...\n", origBytes)
			it.Text, _ = boundUTF8HeadTailByJSONBytes(it.Text, textCap/4, (textCap*3)/4, marker)
			it.TextBytes = origBytes
			it.Truncated = true
		} else if len(it.Text) > 0 && it.TextBytes == 0 {
			it.TextBytes = int64(len(it.Text))
		}
		if exactJSONStringEncodedLen(it.Command) > maxDeliveredTurnDiffBytes {
			it.Command, _ = boundUTF8HeadTailByJSONBytes(it.Command, 32<<10, 32<<10, " … [命令超长已截断] ")
			it.Truncated = true
		}
		if len(it.CommandActions) > 0 {
			const maxActionStrBytes = 4096
			const maxActionsCount = 64
			actCopied := false
			if len(it.CommandActions) > maxActionsCount {
				it.CommandActions = append([]CommandActionSnapshot(nil), it.CommandActions[:maxActionsCount]...)
				actCopied = true
				it.Truncated = true
			}
			for k := range it.CommandActions {
				act := it.CommandActions[k]
				changed := false
				if exactJSONStringEncodedLen(act.Command) > maxActionStrBytes {
					act.Command, _ = boundUTF8HeadTailByJSONBytes(act.Command, 1024, 1024, " … ")
					changed = true
				}
				if exactJSONStringEncodedLen(act.Path) > maxActionStrBytes {
					act.Path, _ = boundUTF8HeadTailByJSONBytes(act.Path, 1024, 1024, " … ")
					changed = true
				}
				if exactJSONStringEncodedLen(act.Name) > maxActionStrBytes {
					act.Name, _ = boundUTF8HeadTailByJSONBytes(act.Name, 1024, 1024, " … ")
					changed = true
				}
				if exactJSONStringEncodedLen(act.Query) > maxActionStrBytes {
					act.Query, _ = boundUTF8HeadTailByJSONBytes(act.Query, 1024, 1024, " … ")
					changed = true
				}
				if changed {
					if !actCopied {
						it.CommandActions = append([]CommandActionSnapshot(nil), it.CommandActions...)
						actCopied = true
					}
					it.CommandActions[k] = act
				}
			}
		}
		if exactJSONRawEncodedLen(it.Changes) > diffCap {
			it.Changes = nil
			it.Truncated = true
		}
		if exactJSONRawEncodedLen(it.Raw) > maxDeliveredTurnDiffBytes {
			it.Raw = nil
			it.Truncated = true
		}
		if len(it.Summary) > 0 {
			sumCopied := false
			for k := range it.Summary {
				if exactJSONStringEncodedLen(it.Summary[k]) > diffCap {
					if !sumCopied {
						it.Summary = append([]string(nil), it.Summary...)
						sumCopied = true
					}
					orig := len(it.Summary[k])
					it.Summary[k], _ = boundUTF8HeadTailByJSONBytes(it.Summary[k], diffCap/4, (diffCap*3)/4, fmt.Sprintf("\n... [摘要超长已截断（原始 %d 字节）] ...\n", orig))
					it.Truncated = true
				}
			}
		}
		if len(it.Content) > 0 {
			cntCopied := false
			for k := range it.Content {
				if exactJSONStringEncodedLen(it.Content[k]) > diffCap {
					if !cntCopied {
						it.Content = append([]string(nil), it.Content...)
						cntCopied = true
					}
					orig := len(it.Content[k])
					it.Content[k], _ = boundUTF8HeadTailByJSONBytes(it.Content[k], diffCap/4, (diffCap*3)/4, fmt.Sprintf("\n... [内容超长已截断（原始 %d 字节）] ...\n", orig))
					it.Truncated = true
				}
			}
		}
	}
	tr.Items = items
}

func segmentSingleTurnItemsForBudget(tr *TurnSnapshot, itemBudget int) (cursor string, segmented bool) {
	if tr == nil || len(tr.Items) <= 1 {
		return "", false
	}
	origTotal := len(tr.Items)
	if tr.TotalItems > origTotal {
		origTotal = tr.TotalItems
	}
	keepFrom := len(tr.Items) - 1
	keptBytes := turnItemApproxJSONBytes(&tr.Items[keepFrom])
	for keepFrom > 0 {
		nextBytes := turnItemApproxJSONBytes(&tr.Items[keepFrom-1])
		if keptBytes+nextBytes > itemBudget {
			break
		}
		keptBytes += nextBytes
		keepFrom--
	}
	if keepFrom <= 0 {
		return "", false
	}
	turnID := strings.TrimSpace(tr.ID)
	if turnID == "" {
		turnID = "latest"
	}
	cursor = fmt.Sprintf("turn:%s:before_item:%d", turnID, keepFrom)
	noticeText := fmt.Sprintf("⚠️ 本轮较早的 %d 条步骤因单次响应体积保护已分段省略；可通过 GET /gateway/codex/threads/{id}/turns?cursor=%s 继续拉取。", keepFrom, cursor)
	noticeItem := TurnItemSnapshot{
		ID:        "turn_items_paginated_notice",
		Type:      "agentMessage",
		Text:      noticeText,
		TextBytes: int64(len(noticeText)),
	}
	segmentedItems := make([]TurnItemSnapshot, 0, 1+(len(tr.Items)-keepFrom))
	segmentedItems = append(segmentedItems, noticeItem)
	segmentedItems = append(segmentedItems, tr.Items[keepFrom:]...)
	tr.Items = segmentedItems
	tr.Truncated = true
	tr.HasMoreItems = true
	tr.NextItemsCursor = cursor
	tr.TotalItems = origTotal
	tr.OmittedItems += keepFrom
	return cursor, true
}

// boundThreadDetailForDelivery bounds oversized historical items and overall turn-list payload size
// by exact JSON-encoded byte count (including HTML escaping such as `<` -> `\u003c`) before HTTP/RPC
// serialization so `GET /gateway/codex/threads/{id}` always stays strictly <= maxDeliveredThreadTotalBytes (6 MiB).
func boundThreadDetailForDelivery(td *ThreadDetail) {
	if td == nil {
		return
	}
	if len(td.PendingApprovals) > 0 {
		td.PendingApprovals, td.NextApprovalsCursor = boundedApprovals(td.PendingApprovals, 512<<10)
	}
	if len(td.Turns) == 0 {
		return
	}
	sourceCount := len(td.Turns)
	sourceTurns := td.Turns
	turns := make([]TurnSnapshot, len(td.Turns))
	copy(turns, td.Turns)

	lastIncomplete := -1
	totalApprox := 0
	for i := range turns {
		tr := &turns[i]
		isRunningTurn := td.ActiveTurnID != "" && tr.ID == td.ActiveTurnID && td.IsRunning
		boundSingleTurnForDelivery(tr, isRunningTurn)
		for j := range tr.Items {
			if tr.Items[j].Truncated {
				tr.Truncated = true
				break
			}
		}
		if tr.Truncated {
			lastIncomplete = i
		}
		totalApprox += approxTurnSnapshotJSONBytes(tr)
	}

	if totalApprox > safeDeliveredTurnsBudget && len(turns) > 1 {
		keepFrom := len(turns) - 1
		keptBytes := approxTurnSnapshotJSONBytes(&turns[keepFrom])
		for keepFrom > 0 {
			nextBytes := approxTurnSnapshotJSONBytes(&turns[keepFrom-1])
			if keptBytes+nextBytes > safeDeliveredTurnsBudget {
				break
			}
			keptBytes += nextBytes
			keepFrom--
		}
		if keepFrom > 0 {
			omittedCount := keepFrom
			firstKeptID := turns[keepFrom].ID
			cursor := fmt.Sprintf("before_turn:%d", keepFrom)
			td.HistoryTruncated = true
			td.NextHistoryCursor = cursor
			noticeMsg := fmt.Sprintf("⚠️ 历史较早的 %d 个轮次因单次响应体积保护已省略（当前自轮次 %s 起展示）；可通过 cursor=%s 分页查看较早历史。", omittedCount, firstKeptID, cursor)
			noticeTurn := TurnSnapshot{
				ID:     "history_paginated_notice",
				Status: "completed",
				Items: []TurnItemSnapshot{
					{
						ID:        "history_paginated_msg",
						Type:      "agentMessage",
						Text:      noticeMsg,
						TextBytes: int64(len(noticeMsg)),
					},
				},
			}
			bounded := make([]TurnSnapshot, 0, 1+(len(turns)-keepFrom))
			bounded = append(bounded, noticeTurn)
			bounded = append(bounded, turns[keepFrom:]...)
			turns = bounded
		}
	}

	td.Turns = turns

	// Single-turn (or latest-turn) intra-turn item segmentation when a single turn exceeds budget.
	if approxThreadDetailJSONBytes(td) > maxDeliveredThreadTotalBytes-(128<<10) && len(td.Turns) > 0 {
		lastIdx := len(td.Turns) - 1
		lastTurnBytes := approxTurnSnapshotJSONBytes(&td.Turns[lastIdx])
		overheadBytes := approxThreadDetailJSONBytes(td) - lastTurnBytes
		itemBudget := max(safeDeliveredTurnsBudget-overheadBytes-4096, 512<<10)
		if cur, ok := segmentSingleTurnItemsForBudget(&td.Turns[lastIdx], itemBudget); ok {
			td.HistoryTruncated = true
			td.NextHistoryCursor = cur
		}
	}

	// A field clipped inside an otherwise small turn still needs a
	// continuation. Re-read the full source, never a second clipped preview.
	if lastIncomplete >= 0 {
		td.HistoryTruncated = true
		// Replay through the most recent clipped turn, including any earlier
		// whole-turn omissions or a partially shown final turn.
		if td.NextHistoryCursor != "" {
			lastIncomplete = sourceCount - 1
		}
		td.NextHistoryCursor = historyPosition{TurnID: sourceTurns[lastIncomplete].ID, End: lastIncomplete + 1}.encode()
	}
	if raw, err := json.Marshal(map[string]any{"thread": td}); err == nil && len(raw) > maxDeliveredThreadTotalBytes {
		tr := td.Turns[len(td.Turns)-1]
		td.NextHistoryCursor = historyPosition{TurnID: tr.ID, End: sourceCount}.encode()
		td.HistoryTruncated = true
		td.Turns = []TurnSnapshot{{ID: tr.ID, Status: tr.Status, Truncated: true, HasMoreItems: true, TotalItems: len(tr.Items), NextItemsCursor: td.NextHistoryCursor}}
	}
}

type CreateThreadParams struct {
	Cwd                string          `json:"cwd,omitempty"`
	Model              string          `json:"model,omitempty"`
	Sandbox            string          `json:"sandbox,omitempty"`
	ApprovalPolicy     string          `json:"approvalPolicy,omitempty"`
	Prompt             string          `json:"prompt,omitempty"`
	Input              []TurnInputItem `json:"input,omitempty"`
	Effort             string          `json:"effort,omitempty"`
	ServiceTier        string          `json:"serviceTier,omitempty"`
	CollaborationMode  json.RawMessage `json:"collaborationMode,omitempty"`
	ClientSubmissionID string          `json:"clientSubmissionId,omitempty"`
}

func clampSandboxMode(raw string, isGuestLAN bool) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "workspace-write":
		return MaxRemoteSandboxMode, nil
	case "read-only":
		return "read-only", nil
	case "danger-full-access":
		if isGuestLAN {
			return "", ErrGuestSessionForbidden
		}
		return "danger-full-access", nil
	default:
		return MaxRemoteSandboxMode, nil
	}
}

func normalizeApprovalPolicy(raw string, sandbox string, isGuestLAN bool) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if isGuestLAN {
		if s == "never" {
			return "", ErrGuestSessionForbidden
		}
		return "on-request", nil
	}
	switch s {
	case "untrusted", "on-failure", "on-request", "never":
		return s, nil
	case "":
		if sandbox == "danger-full-access" {
			return "never", nil
		}
		return "on-request", nil
	default:
		return "", fmt.Errorf("无效的 approvalPolicy 取值: %q", raw)
	}
}

func IsNoProjectCwd(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, NoProjectSentinel) {
		return true
	}
	norm := strings.TrimRight(strings.ReplaceAll(s, "\\", "/"), "/")
	if norm == "" {
		return true
	}
	return norm == NoProjectScratchDirName || strings.HasSuffix(norm, "/"+NoProjectScratchDirName)
}

func (s *Service) ensureNoProjectScratchDir() (string, error) {
	candidates := make([]string, 0, 4)
	if home := strings.TrimSpace(s.cfg.HomeDir); home != "" {
		candidates = append(candidates, filepath.Join(home, ".gemini", "antigravity", NoProjectScratchDirName))
	}
	if dataDir := strings.TrimSpace(s.cfg.DataDir); dataDir != "" {
		candidates = append(candidates, filepath.Join(dataDir, NoProjectScratchDirName))
	}
	if len(candidates) == 0 {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			candidates = append(candidates, filepath.Join(home, ".gemini", "antigravity", NoProjectScratchDirName))
		}
	}
	candidates = append(candidates, filepath.Join(os.TempDir(), "ange-gravity-"+NoProjectScratchDirName, NoProjectScratchDirName))

	var lastErr error
	for _, dir := range candidates {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o700); err == nil {
			return dir, nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no writable scratch directory candidate")
	}
	return "", lastErr
}

func (s *Service) StartThread(ctx context.Context, p CreateThreadParams, isGuestLAN bool) (*ThreadDetail, *TurnSnapshot, error) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, nil, err
	}
	sandbox, sErr := clampSandboxMode(p.Sandbox, isGuestLAN)
	if sErr != nil {
		return nil, nil, sErr
	}
	approvalPolicy, aErr := normalizeApprovalPolicy(p.ApprovalPolicy, sandbox, isGuestLAN)
	if aErr != nil {
		return nil, nil, aErr
	}

	rpcParams := map[string]any{
		"sandbox":        sandbox,
		"approvalPolicy": approvalPolicy,
	}
	rawCwd := strings.TrimSpace(p.Cwd)
	if rawCwd == "" || strings.EqualFold(rawCwd, NoProjectSentinel) {
		scratchDir, scratchErr := s.ensureNoProjectScratchDir()
		if scratchErr != nil {
			return nil, nil, fmt.Errorf("初始化无项目默认工作目录失败: %w", scratchErr)
		}
		rpcParams["cwd"] = scratchDir
	} else {
		rpcParams["cwd"] = rawCwd
	}
	if model := strings.TrimSpace(p.Model); model != "" {
		rpcParams["model"] = model
	}
	if tier := strings.TrimSpace(p.ServiceTier); tier != "" {
		rpcParams["serviceTier"] = tier
	}

	inputs := normalizeTurnInputs(p.Prompt, p.Input)
	var createPermit uint64
	if len(inputs) > 0 {
		createPermit = s.state.BeginInFlightTurnWrite("", p.ClientSubmissionID)
		if createPermit == 0 {
			return nil, nil, ErrServiceUnavailable
		}
		defer func() {
			if createPermit != 0 {
				s.state.EndInFlightTurnWrite(createPermit, false)
			}
		}()
	}

	if !s.isCurrentConn(conn) {
		return nil, nil, ErrServiceUnavailable
	}
	var res struct {
		Thread *ThreadDetail `json:"thread"`
	}
	if err := conn.Call(ctx, "thread/start", rpcParams, &res); err != nil {
		return nil, nil, err
	}
	if res.Thread == nil || strings.TrimSpace(res.Thread.ID) == "" {
		return nil, nil, fmt.Errorf("thread/start returned missing thread id")
	}
	td := *res.Thread
	// thread/start creates and attaches the thread directly on this RPC connection, before any rollout
	// file exists on disk. Marking it resumed prevents an immediate redundant thread/resume call from
	// failing with "no rollout found for thread id ...".
	conn.markThreadResumed(td.ID)
	if strings.TrimSpace(td.Cwd) == "" {
		if assignedCwd, ok := rpcParams["cwd"].(string); ok && assignedCwd != "" {
			td.Cwd = assignedCwd
		}
	}
	s.state.RememberThreadModelEffort(td.ID, p.Model, p.Effort)
	s.state.MergeThreadDetail(&td)

	var firstTurn *TurnSnapshot
	if len(inputs) > 0 && td.ID != "" {
		turnSnap, tErr := s.StartTurn(ctx, StartTurnParams{
			ThreadID:           td.ID,
			Input:              inputs,
			Model:              p.Model,
			Effort:             p.Effort,
			ServiceTier:        p.ServiceTier,
			CollaborationMode:  p.CollaborationMode,
			Sandbox:            sandbox,
			ApprovalPolicy:     approvalPolicy,
			ClientSubmissionID: p.ClientSubmissionID,
		}, isGuestLAN)
		// Release outer creation permit after StartTurn has either registered its own active turn or marked unknown outcome.
		if createPermit != 0 {
			pID := createPermit
			createPermit = 0
			s.state.EndInFlightTurnWrite(pID, false)
		}
		if tErr != nil {
			s.state.MergeThreadDetail(&td)
			s.upsertThreadIntoCache(td)
			s.refreshThreadsCacheAsync(conn)
			tdCopy := td
			return &td, nil, &PartialThreadCreatedError{
				Thread: &tdCopy,
				Err:    tErr,
			}
		}
		firstTurn = turnSnap
		s.state.MergeThreadDetail(&td)
	}
	s.upsertThreadIntoCache(td)
	s.refreshThreadsCacheAsync(conn)
	if len(inputs) > 0 && td.ID != "" && strings.TrimSpace(td.Name) == "" {
		s.scheduleAutoThreadTitle(td.ID, extractTextFromTurnInputs(inputs))
	}
	return &td, firstTurn, nil
}

// ResumeThread attaches to an existing loaded thread WITHOUT overriding its model/sandbox/approval config.
func (s *Service) ResumeThread(ctx context.Context, threadID string) error {
	conn, err := s.activeConn()
	if err != nil {
		return err
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return fmt.Errorf("threadId is required")
	}
	return s.ensureThreadResumedOnConn(ctx, conn, rawID)
}

func (s *Service) ArchiveThread(ctx context.Context, threadID string) error {
	conn, err := s.activeConn()
	if err != nil {
		return err
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return fmt.Errorf("threadId is required")
	}
	var ignore json.RawMessage
	if err := conn.Call(ctx, "thread/archive", map[string]any{"threadId": rawID}, &ignore); err != nil {
		return err
	}
	s.removeThreadFromCache(rawID)
	s.refreshThreadsCacheAsync(conn)
	s.state.broadcastImmediate(WSEvent{Type: "threads_changed", TS: time.Now().UnixMilli(), ThreadID: rawID})
	return nil
}

func (s *Service) RenameThread(ctx context.Context, threadID, name string) error {
	conn, err := s.activeConn()
	if err != nil {
		return err
	}
	rawID := RawThreadID(threadID)
	cleanName := strings.TrimSpace(name)
	if rawID == "" || cleanName == "" {
		return fmt.Errorf("threadId and name are required")
	}
	var ignore json.RawMessage
	if err := conn.Call(ctx, "thread/name/set", map[string]any{
		"threadId": rawID,
		"name":     cleanName,
	}, &ignore); err != nil {
		return err
	}
	s.markThreadExplicitlyNamed(rawID)
	s.state.RememberThreadMeta(rawID, cleanName, "")
	s.renameThreadInCache(rawID, cleanName)
	s.state.broadcastImmediate(WSEvent{Type: "threads_changed", TS: time.Now().UnixMilli(), ThreadID: rawID})
	return nil
}

type StartTurnParams struct {
	ThreadID           string          `json:"threadId"`
	Prompt             string          `json:"prompt,omitempty"`
	Input              []TurnInputItem `json:"input,omitempty"`
	Model              string          `json:"model,omitempty"`
	Effort             string          `json:"effort,omitempty"`
	ServiceTier        string          `json:"serviceTier,omitempty"`
	CollaborationMode  json.RawMessage `json:"collaborationMode,omitempty"`
	Sandbox            string          `json:"sandbox,omitempty"`
	ApprovalPolicy     string          `json:"approvalPolicy,omitempty"`
	ClientSubmissionID string          `json:"clientSubmissionId,omitempty"`
}

func normalizeTurnInputs(prompt string, items []TurnInputItem) []TurnInputItem {
	out := make([]TurnInputItem, 0, len(items)+1)
	if txt := strings.TrimSpace(prompt); txt != "" {
		out = append(out, TurnInputItem{Type: "text", Text: txt})
	}
	for _, it := range items {
		switch it.Type {
		case "text":
			if strings.TrimSpace(it.Text) != "" {
				out = append(out, TurnInputItem{Type: "text", Text: strings.TrimSpace(it.Text)})
			}
		case "localImage":
			if strings.TrimSpace(it.Path) != "" {
				out = append(out, TurnInputItem{Type: "localImage", Path: strings.TrimSpace(it.Path)})
			}
		case "skill":
			if strings.TrimSpace(it.Name) != "" && strings.TrimSpace(it.Path) != "" {
				out = append(out, TurnInputItem{
					Type: "skill",
					Name: strings.TrimSpace(it.Name),
					Path: strings.TrimSpace(it.Path),
				})
			}
		case "mention":
			if strings.TrimSpace(it.Name) != "" && strings.TrimSpace(it.Path) != "" {
				out = append(out, TurnInputItem{
					Type: "mention",
					Name: strings.TrimSpace(it.Name),
					Path: strings.TrimSpace(it.Path),
				})
			}
		}
	}
	return out
}

func isAlreadyResumedError(err error) bool {
	if err == nil {
		return true
	}
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(rpcErr.Message))
	return strings.Contains(msg, "already loaded") ||
		strings.Contains(msg, "already resumed") ||
		strings.Contains(msg, "already subscribed")
}

func isMethodNotFoundRPCError(err error) bool {
	var rpcErr *RPCError
	return errors.As(err, &rpcErr) && rpcErr != nil && rpcErr.Code == -32601
}

func isIgnorableResumeError(err error) bool {
	return isAlreadyResumedError(err) || isMethodNotFoundRPCError(err)
}

// isUnmaterializedThreadError detects Codex App Server responses for freshly created threads
// that are loaded in daemon memory before their first turn has materialized a rollout file on disk.
func isUnmaterializedThreadError(err error) bool {
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(rpcErr.Message))
	return strings.Contains(msg, "no rollout found") ||
		strings.Contains(msg, "not materialized")
}

// turnMatchesSubmittedInputs verifies whether a daemon TurnSnapshot's initial userMessage item(s)
// match the text and localImage inputs submitted by this StartTurn request (C04).
func turnMatchesSubmittedInputs(turn TurnSnapshot, inputs []TurnInputItem) bool {
	if len(inputs) == 0 || len(turn.Items) == 0 {
		return false
	}
	var wantTexts []string
	var wantImages []string
	hasStructuredContext := false
	for _, in := range inputs {
		switch in.Type {
		case "text":
			if txt := strings.TrimSpace(in.Text); txt != "" {
				wantTexts = append(wantTexts, txt)
			}
		case "localImage":
			if p := strings.TrimSpace(in.Path); p != "" {
				wantImages = append(wantImages, filepath.ToSlash(filepath.Clean(p)))
			}
		case "skill", "mention":
			if strings.TrimSpace(in.Name) != "" && strings.TrimSpace(in.Path) != "" {
				hasStructuredContext = true
			}
		}
	}
	wantJoined := strings.TrimSpace(strings.Join(wantTexts, "\n"))
	if wantJoined == "" && len(wantImages) == 0 && !hasStructuredContext {
		return false
	}

	var gotTexts []string
	var gotImages []string
	sawInitialUserMsg := false
	for _, it := range turn.Items {
		isUser := strings.EqualFold(it.Type, "userMessage") || strings.EqualFold(it.Type, "user_message")
		if !isUser {
			if sawInitialUserMsg {
				break
			}
			continue
		}
		sawInitialUserMsg = true
		if txt := strings.TrimSpace(it.Text); txt != "" {
			gotTexts = append(gotTexts, txt)
		}
		for _, img := range it.Images {
			if p := strings.TrimSpace(img); p != "" {
				gotImages = append(gotImages, filepath.ToSlash(filepath.Clean(p)))
			}
		}
	}
	if !sawInitialUserMsg {
		return false
	}
	gotJoined := strings.TrimSpace(strings.Join(gotTexts, "\n"))
	if wantJoined != "" && wantJoined != gotJoined {
		return false
	}
	if wantJoined == "" && !hasStructuredContext && gotJoined != "" {
		return false
	}
	if len(wantImages) != len(gotImages) {
		return false
	}
	for i := range wantImages {
		if wantImages[i] != gotImages[i] {
			return false
		}
	}
	return true
}

func extractRawSubmissionID(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var meta struct {
		ClientSubmissionID  string `json:"clientSubmissionId"`
		ClientUserMessageID string `json:"clientUserMessageId"`
		SubmissionID        string `json:"submissionId"`
	}
	if json.Unmarshal(raw, &meta) == nil {
		return firstNonEmptyStr(meta.ClientSubmissionID, meta.ClientUserMessageID, meta.SubmissionID)
	}
	return ""
}

func consistentSubmissionIDs(expected string, candidates ...string) bool {
	for _, id := range candidates {
		if id = strings.TrimSpace(id); id != "" && id != expected {
			return false
		}
	}
	return true
}

// Distinguish a missing correlation ID from contradictory evidence. Never
// choose a matching item while ignoring another owner's explicit identity.
func turnSubmissionIdentity(tr TurnSnapshot, expected string) (matched, conflict bool) {
	check := func(id string) {
		if id = strings.TrimSpace(id); id == "" {
			return
		}
		if id == expected {
			matched = true
		} else {
			conflict = true
		}
	}
	check(tr.ClientSubmissionID)
	check(tr.ClientUserMessageID)
	check(tr.SubmissionID)
	for _, it := range tr.Items {
		if !strings.EqualFold(it.Type, "userMessage") && !strings.EqualFold(it.Type, "user_message") {
			continue
		}
		check(it.ClientSubmissionID)
		check(extractRawSubmissionID(it.Raw))
		if it.submissionConflict {
			conflict = true
		}
	}
	return
}

func turnMatchesSubmissionProof(turn TurnSnapshot, submissionID string, inputs []TurnInputItem) bool {
	matched, conflict := turnSubmissionIdentity(turn, strings.TrimSpace(submissionID))
	return matched && !conflict && (len(turn.Items) == 0 || turnMatchesSubmittedInputs(turn, inputs))
}

func parseValidatedTurnStartReply(raw json.RawMessage, expectedThread, expectedSubmissionID string) (*TurnSnapshot, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" || trimmed[0] != '{' {
		return nil, false
	}
	var env struct {
		TurnRaw             json.RawMessage `json:"turn"`
		ThreadID            string          `json:"threadId"`
		ClientSubmissionID  string          `json:"clientSubmissionId"`
		ClientUserMessageID string          `json:"clientUserMessageId"`
		SubmissionID        string          `json:"submissionId"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, false
	}
	turnTrim := bytes.TrimSpace(env.TurnRaw)
	if len(turnTrim) == 0 || string(turnTrim) == "null" || turnTrim[0] != '{' {
		return nil, false
	}
	var parsedTurn TurnSnapshot
	if err := json.Unmarshal(turnTrim, &parsedTurn); err != nil {
		return nil, false
	}
	turnID := strings.TrimSpace(parsedTurn.ID)
	if turnID == "" {
		return nil, false
	}
	if (env.ThreadID != "" && RawThreadID(env.ThreadID) != expectedThread) ||
		(parsedTurn.ThreadID != "" && RawThreadID(parsedTurn.ThreadID) != expectedThread) ||
		!consistentSubmissionIDs(expectedSubmissionID, env.ClientSubmissionID, env.ClientUserMessageID, env.SubmissionID) {
		return nil, false
	}
	if _, conflict := turnSubmissionIdentity(parsedTurn, expectedSubmissionID); conflict {
		return nil, false
	}
	parsedTurn.ID = turnID
	return &parsedTurn, true
}

func (s *Service) reconcileUnknownTurnStart(
	rawThreadID string,
	prevActiveTurnID string,
	watermarkKnownTurnSeq uint64,
	submissionID string,
	inputs []TurnInputItem,
) (recovered *TurnSnapshot, readSucceeded bool) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, false
	}
	pCtx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var td ThreadDetail
	if s.isThreadOversized(rawThreadID) {
		tdPtr, dErr := s.readThreadBoundedFallback(pCtx, conn, rawThreadID)
		if dErr != nil || tdPtr == nil {
			return nil, false
		}
		if RawThreadID(tdPtr.ID) != rawThreadID {
			return nil, true
		}
		td = *tdPtr
	} else {
		wm := s.state.CaptureThreadReadWatermark(rawThreadID)
		var readRes struct {
			Thread *ThreadDetail `json:"thread"`
		}
		if rErr := conn.Call(pCtx, "thread/read", map[string]any{
			"threadId":     rawThreadID,
			"includeTurns": true,
		}, &readRes); rErr != nil {
			if isOversizedHistoryError(rErr) {
				s.markThreadOversized(rawThreadID)
			}
			return nil, false
		}
		if readRes.Thread == nil || RawThreadID(readRes.Thread.ID) != rawThreadID {
			// F08: Thread ID missing or mismatched (e.g. requested "a", read "b") -> refuse to merge or confirm!
			return nil, true
		}
		td = *readRes.Thread
		// The live mirror may add or fill in submission identifiers. Reject
		// contradictory wire evidence before allowing that merge.
		for _, tr := range td.Turns {
			matches, conflict := turnSubmissionIdentity(tr, submissionID)
			if (matches && conflict) || (tr.ThreadID != "" && RawThreadID(tr.ThreadID) != rawThreadID) {
				return nil, true
			}
		}
		s.state.MergeThreadDetailWithWatermark(&td, &wm)
	}

	// F08: Confirm ONLY when the matching submission proof maps to a SINGLE unique turn on this exact thread.
	var matched *TurnSnapshot
	for i := range td.Turns {
		cand := td.Turns[i]
		candID := strings.TrimSpace(cand.ID)
		if candID == "" || candID == "history_truncated_notice" || candID == "history_paginated_notice" {
			continue
		}
		matchedID, conflict := turnSubmissionIdentity(cand, submissionID)
		if !matchedID {
			continue
		}
		if conflict || (cand.ThreadID != "" && RawThreadID(cand.ThreadID) != rawThreadID) || !turnMatchesSubmissionProof(cand, submissionID, inputs) {
			return nil, true
		}
		if candID == prevActiveTurnID || s.state.WasTurnKnownBeforeSeq(rawThreadID, candID, watermarkKnownTurnSeq) {
			return nil, true
		}
		if matched != nil && matched.ID != candID {
			return nil, true
		}
		cp := cand
		matched = &cp
	}
	return matched, true
}

func (s *Service) StartTurn(ctx context.Context, p StartTurnParams, isGuestLAN bool) (*TurnSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := s.activeConn()
	if err != nil {
		return nil, err
	}
	rawID := RawThreadID(p.ThreadID)
	if rawID == "" {
		return nil, fmt.Errorf("threadId is required")
	}
	inputs := normalizeTurnInputs(p.Prompt, p.Input)
	if len(inputs) == 0 {
		return nil, fmt.Errorf("turn input cannot be empty")
	}
	sandbox, sErr := clampSandboxMode(p.Sandbox, isGuestLAN)
	if sErr != nil {
		return nil, sErr
	}
	var turnApprovalPolicy string
	if strings.TrimSpace(p.ApprovalPolicy) != "" || p.Sandbox != "" {
		ap, aErr := normalizeApprovalPolicy(p.ApprovalPolicy, sandbox, isGuestLAN)
		if aErr != nil {
			return nil, aErr
		}
		turnApprovalPolicy = ap
	}

	// Ensure thread is resumed/loaded once per connection generation before starting turn; abort on blocking errors.
	// Allow unmaterialized/no-rollout threads (e.g. freshly created empty threads in daemon memory) to proceed
	// directly to turn/start, which materializes the first turn and rollout cleanly.
	// Briefly retry transient "thread is closing" daemon states instead of immediately failing user submission.
	var rErr error
	for attempt := 0; attempt < 5; attempt++ {
		rErr = s.ensureThreadResumedOnConn(ctx, conn, rawID)
		if rErr == nil || isIgnorableResumeError(rErr) || isUnmaterializedThreadError(rErr) {
			rErr = nil
			break
		}
		if !isThreadClosingRPCError(rErr) || attempt == 4 {
			break
		}
		select {
		case <-ctx.Done():
			rErr = ctx.Err()
		case <-time.After(200 * time.Millisecond):
			continue
		}
		break
	}
	if rErr != nil {
		return nil, rErr
	}

	submissionID := strings.TrimSpace(p.ClientSubmissionID)
	if submissionID == "" {
		submissionID = fmt.Sprintf("subm_%d_%d", time.Now().UnixNano(), s.nextSubmissionSeq.Add(1))
	}

	rpcParams := map[string]any{
		"threadId":            rawID,
		"input":               inputs,
		"clientSubmissionId":  submissionID,
		"clientUserMessageId": submissionID,
	}
	if model := strings.TrimSpace(p.Model); model != "" {
		rpcParams["model"] = model
	}
	if effort := strings.TrimSpace(p.Effort); effort != "" {
		rpcParams["effort"] = effort
	}
	if tier := strings.TrimSpace(p.ServiceTier); tier != "" {
		rpcParams["serviceTier"] = tier
	}
	if cm := strings.TrimSpace(string(p.CollaborationMode)); cm != "" && cm != "null" {
		rpcParams["collaborationMode"] = p.CollaborationMode
	}
	if p.Sandbox != "" {
		sbType := "workspaceWrite"
		switch sandbox {
		case "read-only":
			sbType = "readOnly"
		case "danger-full-access":
			sbType = "dangerFullAccess"
		}
		rpcParams["sandboxPolicy"] = map[string]any{"type": sbType}
	}
	if turnApprovalPolicy != "" {
		rpcParams["approvalPolicy"] = turnApprovalPolicy
	}

	wmBefore := s.state.CaptureThreadReadWatermark(rawID)
	prevActive := wmBefore.ActiveTurnID
	writePermit := s.state.BeginInFlightTurnWrite(rawID, submissionID)
	if writePermit == 0 || !s.isCurrentConn(conn) {
		s.state.EndInFlightTurnWrite(writePermit, false)
		return nil, ErrServiceUnavailable
	}

	var rawRes json.RawMessage
	sent, err := conn.callWithSent(ctx, "turn/start", rpcParams, &rawRes)
	if err != nil {
		var rpcErr *RPCError
		if sent && !errors.As(err, &rpcErr) {
			if recovered, readOK := s.reconcileUnknownTurnStart(rawID, prevActive, wmBefore.KnownTurnSeq, submissionID, inputs); recovered != nil {
				s.state.EndInFlightTurnWrite(writePermit, false)
				return recovered, nil
			} else if !readOK {
				if liveUnique := s.state.UniqueLiveTurnForSubmissionWithWatermark(rawID, prevActive, wmBefore.KnownTurnSeq, func(cand TurnSnapshot) bool {
					return turnMatchesSubmissionProof(cand, submissionID, inputs)
				}); liveUnique != nil {
					s.state.EndInFlightTurnWrite(writePermit, false)
					return liveUnique, nil
				}
			}
			s.state.EndInFlightTurnWrite(writePermit, true)
			s.scheduleCalibrationRetry(ctx, conn)
			return nil, fmt.Errorf("%w: %w", ErrTurnStartOutcomeUnknown, err)
		}
		s.state.EndInFlightTurnWrite(writePermit, false)
		return nil, err
	}

	validTurn, ok := parseValidatedTurnStartReply(rawRes, rawID, submissionID)
	if !ok || s.state.CurrentConnEpoch() != wmBefore.ConnEpoch || !s.isCurrentConn(conn) ||
		s.state.WasTurnKnownBeforeSeq(rawID, validTurn.ID, wmBefore.KnownTurnSeq) {
		s.state.EndInFlightTurnWrite(writePermit, true)
		s.scheduleCalibrationRetry(ctx, conn)
		return nil, fmt.Errorf("%w: invalid or mismatched turn/start receipt", ErrTurnStartOutcomeUnknown)
	}
	conn.markThreadResumed(rawID)
	s.state.RememberThreadModelEffort(rawID, p.Model, p.Effort)
	s.state.ApplyTurnStartReply(rawID, *validTurn, wmBefore, submissionID)
	s.state.EndInFlightTurnWrite(writePermit, false)
	if !s.hasCachedThreadName(rawID) {
		s.scheduleAutoThreadTitle(rawID, extractTextFromTurnInputs(inputs))
	}
	return validTurn, nil
}

// SteerTurn injects an in-flight steering prompt into expectedTurnID; if expectedTurnID already finished,
// returns ErrTurnAlreadyCompleted so the HTTP handler responds with 409 and preserves the user's draft.
func (s *Service) SteerTurn(
	ctx context.Context,
	threadID, expectedTurnID, prompt string,
	input []TurnInputItem,
	clientUserMsgID string,
) error {
	conn, err := s.activeConn()
	if err != nil {
		return err
	}
	rawID := RawThreadID(threadID)
	expTurn := strings.TrimSpace(expectedTurnID)
	if rawID == "" || expTurn == "" {
		return fmt.Errorf("threadId and expectedTurnId are required")
	}
	inputs := normalizeTurnInputs(prompt, input)
	if len(inputs) == 0 {
		return fmt.Errorf("steer input cannot be empty")
	}

	curActiveTurn := s.state.ActiveTurnID(rawID)
	if curActiveTurn == "" || curActiveTurn != expTurn {
		return ErrTurnAlreadyCompleted
	}

	rpcParams := map[string]any{
		"threadId":       rawID,
		"expectedTurnId": expTurn,
		"input":          inputs,
	}
	if strings.TrimSpace(clientUserMsgID) != "" {
		rpcParams["clientUserMessageId"] = strings.TrimSpace(clientUserMsgID)
	}
	var raw json.RawMessage
	sent, err := conn.callWithSent(ctx, "turn/steer", rpcParams, &raw)
	if err != nil {
		var rpcErr *RPCError
		if errors.As(err, &rpcErr) {
			msgLower := strings.ToLower(rpcErr.Message)
			if strings.Contains(msgLower, "turn") && (strings.Contains(msgLower, "complete") || strings.Contains(msgLower, "not active") || strings.Contains(msgLower, "mismatch") || strings.Contains(msgLower, "expected")) {
				return ErrTurnAlreadyCompleted
			}
		} else if sent {
			return fmt.Errorf("%w: %w", ErrSteerOutcomeUnknown, err)
		}
		return err
	}
	// Older daemons acknowledge with {}. Explicit identity or outcome
	// evidence must agree before the workbench can clear its draft.
	var receipt struct {
		ThreadID            string          `json:"threadId"`
		TurnID              string          `json:"turnId"`
		ClientUserMessageID string          `json:"clientUserMessageId"`
		OK                  *bool           `json:"ok"`
		Outcome             string          `json:"outcome"`
		Error               json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &receipt) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) ||
		(receipt.ThreadID != "" && RawThreadID(receipt.ThreadID) != rawID) ||
		(receipt.TurnID != "" && strings.TrimSpace(receipt.TurnID) != expTurn) ||
		(clientUserMsgID != "" && !consistentSubmissionIDs(strings.TrimSpace(clientUserMsgID), receipt.ClientUserMessageID)) ||
		(receipt.OK != nil && !*receipt.OK) || strings.EqualFold(strings.TrimSpace(receipt.Outcome), "unknown") ||
		(len(receipt.Error) != 0 && string(receipt.Error) != "null") {
		return ErrSteerOutcomeUnknown
	}
	s.state.RecordAcceptedSteer(rawID, expTurn, clientUserMsgID, inputs)
	return nil
}

func (s *Service) InterruptTurn(ctx context.Context, threadID, turnID string) error {
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return fmt.Errorf("threadId is required")
	}
	tID := strings.TrimSpace(turnID)
	if tID == "" {
		return ErrTurnIDRequired
	}
	conn, err := s.activeConn()
	if err != nil {
		return err
	}
	activeID := s.state.ActiveTurnID(rawID)
	if activeID == "" || activeID != tID {
		return ErrTurnIDMismatch
	}
	var ignore json.RawMessage
	if err := conn.Call(ctx, "turn/interrupt", map[string]any{
		"threadId": rawID,
		"turnId":   tID,
	}, &ignore); err != nil {
		var rpcErr *RPCError
		if errors.As(err, &rpcErr) {
			msgLower := strings.ToLower(rpcErr.Message)
			if strings.Contains(msgLower, "turn") && (strings.Contains(msgLower, "complete") || strings.Contains(msgLower, "not active") || strings.Contains(msgLower, "mismatch") || strings.Contains(msgLower, "not running")) {
				return ErrTurnIDMismatch
			}
		}
		return err
	}
	return nil
}

func (s *Service) SubmitApproval(
	approvalKey string,
	decision string,
	answers json.RawMessage,
	isGuestLAN bool,
) (res ApprovalSubmitResult, err error) {
	return s.SubmitApprovalWithExpectation(approvalKey, decision, answers, isGuestLAN, ApprovalSubmitExpectation{})
}

func (s *Service) SubmitApprovalWithExpectation(
	approvalKey string,
	decision string,
	answers json.RawMessage,
	isGuestLAN bool,
	exp ApprovalSubmitExpectation,
) (res ApprovalSubmitResult, err error) {
	conn, _ := s.activeConn()
	return s.state.SubmitApprovalWithExpectation(conn, approvalKey, decision, answers, isGuestLAN, exp)
}

// QuotaSummary builds an optional Cockpit-compatible quota view from cached/live Codex account & rate-limit state.
func (s *Service) QuotaSummary(ctx context.Context) map[string]any {
	if s == nil || !s.IsEnabled() {
		return nil
	}
	s.mu.RLock()
	connected := s.conn != nil
	acc := s.account
	rl := s.rateLimits
	ver := s.codexVersion
	s.mu.RUnlock()

	if connected && (acc == nil || rl == nil) && ctx != nil {
		qCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		_, _ = s.RefreshRateLimits(qCtx)
		cancel()
		s.mu.RLock()
		acc, rl = s.account, s.rateLimits
		connected = s.conn != nil
		s.mu.RUnlock()
	}

	out := map[string]any{
		"enabled":   true,
		"connected": connected,
		"version":   ver,
	}
	if acc != nil {
		out["account"] = acc
	}
	if rl != nil {
		out["rateLimits"] = rl.RateLimits
		if len(rl.RateLimitsByLimitID) > 0 {
			out["rateLimitsByLimitId"] = rl.RateLimitsByLimitID
		}
		out["updatedAtMs"] = rl.UpdatedAtMs
	}
	return out
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
