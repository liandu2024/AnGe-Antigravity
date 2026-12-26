package inspector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/localtls"
)

// InstanceInfo contains discovered runtime information about Antigravity language_server.
type InstanceInfo struct {
	PID          int       `json:"pid"`
	Port         int       `json:"port"`
	Scheme       string    `json:"scheme,omitempty"`
	CSRFToken    string    `json:"-"`
	DiscoveredAt time.Time `json:"discovered_at"`
	IsHealthy    bool      `json:"is_healthy"`
	// Version is the Antigravity version when the discovery source reports it (daemon files); otherwise
	// callers can look it up from the process with LookupProcessDetails.
	Version string `json:"version,omitempty"`
	// AppDataDir is the discovered Antigravity data directory (e.g. ~/.gemini/antigravity or
	// ~/.gemini/antigravity-cli) when known from daemon discovery files. Never serialized to JSON.
	AppDataDir string `json:"-"`
	// IsCLI reports whether this upstream instance is Antigravity CLI (`agy` / `antigravity-cli`)
	// rather than Antigravity Desktop. Never serialized to JSON.
	IsCLI bool `json:"-"`
}

func normalizeUpstreamScheme(scheme string) string {
	if strings.EqualFold(strings.TrimSpace(scheme), "http") {
		return "http"
	}
	return "https"
}

// UpstreamScheme returns the HTTP transport scheme ("https" or "http") for this instance.
// Empty defaults to "https" for backward compatibility.
func (info InstanceInfo) UpstreamScheme() string {
	return normalizeUpstreamScheme(info.Scheme)
}

// UpstreamWSScheme returns the WebSocket transport scheme ("wss" or "ws") for this instance.
func (info InstanceInfo) UpstreamWSScheme() string {
	if info.UpstreamScheme() == "http" {
		return "ws"
	}
	return "wss"
}

// BaseURL returns the loopback base URL (e.g. "https://127.0.0.1:55846" or "http://127.0.0.1:55846").
func (info InstanceInfo) BaseURL() string {
	if info.Port <= 0 {
		return ""
	}
	return fmt.Sprintf("%s://127.0.0.1:%d", info.UpstreamScheme(), info.Port)
}

// Diagnostic failure reasons reported by Inspector when no healthy language_server is connected.
const (
	ReasonNone                  = ""
	ReasonAntigravityNotRunning = "antigravity_not_running"
	ReasonLSNotReady            = "ls_not_ready"
	ReasonLSAccessDenied        = "ls_access_denied"
	ReasonCLIMissingCSRF        = "cli_missing_csrf"
)

// UpstreamDiscoverer defines the contract for discovering and monitoring Antigravity language_server instances.
type UpstreamDiscoverer interface {
	Current() *InstanceInfo
	Scan() *InstanceInfo
	Start()
	Stop()
	OnUpdate(fn func(InstanceInfo))
}

// ForceScanner is optionally implemented by UpstreamDiscoverer to bypass exponential backoff
// on user-initiated rescan or on-demand request recovery.
type ForceScanner interface {
	ForceScan() *InstanceInfo
}

// BackoffResetter is optionally implemented by UpstreamDiscoverer to clear exponential
// failed-scan backoff and ForceScan cooldown (for example right after an account switch
// restarts the upstream daemon).
type BackoffResetter interface {
	ResetBackoff()
}

// EpochUpdateRegistrar is optionally implemented by UpstreamDiscoverer so subscribers can
// bind each update notification to the Inspector generation epoch captured at publication time
// and re-verify under their own state lock that the epoch is still active before writing.
type EpochUpdateRegistrar interface {
	OnEpochUpdate(fn func(epoch uint64, info InstanceInfo))
	IsPublishEpochActive(epoch uint64) bool
}

var (
	_ UpstreamDiscoverer          = (*Inspector)(nil)
	_ ForceScanner                = (*Inspector)(nil)
	_ BackoffResetter             = (*Inspector)(nil)
	_ EpochUpdateRegistrar        = (*Inspector)(nil)
	_ FailureReasonReporter       = (*Inspector)(nil)
	_ ExternalCLIConflictReporter = (*Inspector)(nil)
)

// FailureReasonReporter is optionally implemented by UpstreamDiscoverer to expose the latest
// sanitized discovery failure reason (never contains paths, PIDs, or tokens).
type FailureReasonReporter interface {
	LastFailureReason() string
}

// ExternalCLIConflictReporter is optionally implemented by UpstreamDiscoverer to report
// external Antigravity CLI (`agy` / `antigravity-cli`) processes running without an accessible
// `--csrf_token` (or daemon discovery file), which would cause a split-brain dual-process conflict
// if a second managed CLI instance is started alongside them.
type ExternalCLIConflictReporter interface {
	ExternalCLIMissingCSRFPIDs() []int
	RefreshExternalCLIMissingCSRFPIDs(excludePID int) []int
}

// ManagedCandidate describes a gateway-managed local upstream process (for example an
// `agy --csrf_token=<uuid> remote-control serve` subprocess owned by CLISupervisor) whose
// PID and CSRF token are already known in-process without scanning the full OS process table.
type ManagedCandidate struct {
	PID        int
	CSRFToken  string
	AppDataDir string
	IsCLI      bool
}

type processCandidate struct {
	PID       int
	CSRFToken string
	Priority  int
	IsCLI     bool
}

type processScanResult struct {
	Candidates   []processCandidate
	AppRunning   bool
	AccessDenied bool
	Err          error
}

type instanceMeta struct {
	pid        int
	port       int
	scheme     string
	csrfToken  string
	fromDaemon bool
	sourceRank int
	priority   int
	isHub      bool
}

func (m instanceMeta) matches(info *InstanceInfo) bool {
	return info != nil &&
		m.pid == info.PID &&
		m.port == info.Port &&
		normalizeUpstreamScheme(m.scheme) == info.UpstreamScheme() &&
		m.csrfToken == info.CSRFToken
}

// Inspector monitors and discovers Antigravity language_server instances.
type Inspector struct {
	scanMu       sync.Mutex
	mu           sync.RWMutex
	current      *InstanceInfo
	currentMeta  instanceMeta
	pollInterval time.Duration
	httpClient   *http.Client
	stopCh       chan struct{}
	runCtx       context.Context
	runCancel    context.CancelFunc
	epoch        uint64
	running      bool
	stopped      bool
	listeners    []func(uint64, InstanceInfo)

	// PERF-3: exponential backoff for the expensive ps+lsof full-scan path.
	failedScanMu      sync.Mutex
	failedScanAt      time.Time     // time of last failed full-scan
	failedBackoff     time.Duration // current backoff duration
	lastForceScanAt   time.Time     // cooldown timestamp for ForceScan
	forceScanCooldown time.Duration // minimum gap between forced full-scans (default 1.5s)

	initialScanDone            bool
	lastFailureReason          string
	lastLoggedReason           string
	externalCLIMissingCSRFPIDs []int
	lastExternalCLIRefreshAt   time.Time

	managedCandidateFn func() *ManagedCandidate

	// Optional test seams; nil in production (falls back to OS implementations).
	findCandidatesFn   func(context.Context) processScanResult
	findPortsFn        func(context.Context, int) ([]int, error)
	verifyPortFn       func(int, string) bool
	verifyPortSchemeFn func(string, int, string) bool
	lookupCmdlinesFn   func([]int) map[int]string
}

// NewInspector creates a new instance inspector.
func NewInspector(pollInterval time.Duration) *Inspector {
	if pollInterval <= 0 {
		pollInterval = 5 * time.Second
	}

	tr := &http.Transport{
		TLSClientConfig:     localtls.ClientConfig(),
		DialContext:         localtls.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        50,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     30 * time.Second,
	}

	return &Inspector{
		pollInterval: pollInterval,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   2 * time.Second,
		},
		stopCh:            make(chan struct{}),
		forceScanCooldown: 1500 * time.Millisecond,
	}
}

// LastFailureReason returns the latest sanitized failure reason when disconnected ("" when healthy).
func (i *Inspector) LastFailureReason() string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.current != nil && i.current.IsHealthy && i.current.Port > 0 {
		return ReasonNone
	}
	return i.lastFailureReason
}

func cloneIntSlice(in []int) []int {
	if len(in) == 0 {
		return nil
	}
	out := make([]int, len(in))
	copy(out, in)
	return out
}

func intSlicesEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for idx := range a {
		if a[idx] != b[idx] {
			return false
		}
	}
	return true
}

func collectExternalCLIMissingCSRFPIDs(cands []processCandidate, excludePIDs map[int]struct{}) []int {
	if len(cands) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(cands))
	var out []int
	for _, cand := range cands {
		if !cand.IsCLI || cand.CSRFToken != "" || cand.Priority <= 0 || cand.PID <= 0 {
			continue
		}
		if _, excluded := excludePIDs[cand.PID]; excluded {
			continue
		}
		if _, dup := seen[cand.PID]; dup {
			continue
		}
		seen[cand.PID] = struct{}{}
		out = append(out, cand.PID)
	}
	sort.Ints(out)
	return out
}

// ExternalCLIMissingCSRFPIDs returns the most recently observed external `agy` / `antigravity-cli`
// PIDs running without an accessible `--csrf_token` (sorted ascending).
func (i *Inspector) ExternalCLIMissingCSRFPIDs() []int {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return cloneIntSlice(i.externalCLIMissingCSRFPIDs)
}

func (i *Inspector) setExternalCLIMissingCSRFPIDs(pids []int) {
	normalized := cloneIntSlice(pids)
	sort.Ints(normalized)

	i.mu.Lock()
	prev := i.externalCLIMissingCSRFPIDs
	changed := !intSlicesEqual(prev, normalized)
	i.externalCLIMissingCSRFPIDs = normalized
	i.lastExternalCLIRefreshAt = time.Now()
	isHealthyCLI := i.current != nil && i.current.IsHealthy && i.current.IsCLI
	curPID := 0
	if i.current != nil {
		curPID = i.current.PID
	}
	i.mu.Unlock()

	if changed && len(prev) > 0 && len(normalized) == 0 && isHealthyCLI {
		connectedPrevConflict := false
		for _, pid := range prev {
			if pid == curPID {
				connectedPrevConflict = true
				break
			}
		}
		if !connectedPrevConflict {
			slog.Info("[Inspector] ✅ 外部无 --csrf_token 的 agy 进程已退出，当前已恢复单进程模式")
		}
	}
}

// RefreshExternalCLIMissingCSRFPIDs performs a lightweight process-table check for external
// `agy remote-control serve` processes running without `--csrf_token` (or daemon discovery files),
// excluding excludePID, any currently connected healthy PID, any gateway-managed CLI PID, and any
// PID backed by a daemon discovery file. Safe to call concurrently with Scan().
func (i *Inspector) RefreshExternalCLIMissingCSRFPIDs(excludePID int) []int {
	if upstreamCSRFTokenOverride() != "" {
		return i.ExternalCLIMissingCSRFPIDs()
	}

	var procRes processScanResult
	if i.findCandidatesFn != nil {
		procRes = i.findCandidatesFn(context.Background())
	} else {
		procRes = i.findProcessCandidates(context.Background())
	}

	exclude := make(map[int]struct{})
	if excludePID > 0 {
		exclude[excludePID] = struct{}{}
	}
	if managed := i.getManagedCandidate(); managed != nil && managed.PID > 0 {
		exclude[managed.PID] = struct{}{}
	}
	i.mu.RLock()
	if i.current != nil && i.current.IsHealthy && i.current.PID > 0 {
		exclude[i.current.PID] = struct{}{}
	}
	i.mu.RUnlock()

	for _, dc := range discoverDaemonCandidates(i.lookupCmdlines) {
		if dc.PID > 0 && strings.TrimSpace(dc.CSRFToken) != "" {
			exclude[dc.PID] = struct{}{}
		}
	}

	pids := collectExternalCLIMissingCSRFPIDs(procRes.Candidates, exclude)
	i.setExternalCLIMissingCSRFPIDs(pids)
	return cloneIntSlice(pids)
}

// OnUpdate registers a listener callback called when instance info changes.
func (i *Inspector) OnUpdate(fn func(InstanceInfo)) {
	if fn == nil {
		return
	}
	i.OnEpochUpdate(func(_ uint64, info InstanceInfo) {
		fn(info)
	})
}

// OnEpochUpdate registers a listener callback receiving the Inspector generation epoch captured at publication.
func (i *Inspector) OnEpochUpdate(fn func(epoch uint64, info InstanceInfo)) {
	if fn == nil {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.listeners = append(i.listeners, fn)
}

// IsEpochActive reports whether the Inspector is actively started in the given generation epoch.
func (i *Inspector) IsEpochActive(epoch uint64) bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.running && !i.stopped && i.epoch == epoch
}

// IsPublishEpochActive reports whether an update published under epoch is still valid to apply.
// Once Start() has run (epoch > 0), it requires running && !stopped && i.epoch == epoch;
// for standalone unstarted unit-test scans (epoch == 0), it permits publication only while !stopped && i.epoch == 0.
func (i *Inspector) IsPublishEpochActive(epoch uint64) bool {
	if epoch > 0 {
		return i.IsEpochActive(epoch)
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	return !i.stopped && i.epoch == 0
}

// Current returns the current instance info (copy).
func (i *Inspector) Current() *InstanceInfo {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.current == nil {
		return nil
	}
	cp := *i.current
	return &cp
}

// Start begins periodic background discovery. Safe to call repeatedly across dynamic /admin engine toggles.
func (i *Inspector) Start() {
	i.mu.Lock()
	if i.running {
		i.mu.Unlock()
		return
	}
	if i.runCancel != nil {
		i.runCancel()
	}
	i.epoch++
	startEpoch := i.epoch
	runCtx, runCancel := context.WithCancel(context.Background())
	stopCh := make(chan struct{})
	i.runCtx = runCtx
	i.runCancel = runCancel
	i.stopCh = stopCh
	i.running = true
	i.stopped = false
	i.mu.Unlock()

	// Immediate first discovery bound to this generation.
	i.scanForEpoch(false, startEpoch, runCtx)
	i.mu.Lock()
	if !i.running || i.epoch != startEpoch {
		i.mu.Unlock()
		return
	}
	i.initialScanDone = true
	i.mu.Unlock()

	go func(stop <-chan struct{}, ep uint64, ctx context.Context) {
		ticker := time.NewTicker(i.pollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				i.scanForEpoch(false, ep, ctx)
			}
		}
	}(stopCh, startEpoch, runCtx)
}

// Stop halts the inspector polling loop, cancels in-flight scans, advances the generation epoch
// so late results cannot resurrect stale instances, clears cached online state, and synchronously
// notifies subscribers of the offline transition. Safe to call multiple times.
func (i *Inspector) Stop() {
	i.mu.Lock()
	i.epoch++
	stopEpoch := i.epoch
	i.stopped = true
	stopCh := i.stopCh
	wasRunning := i.running
	hadCurrent := i.current != nil
	runCancel := i.runCancel
	i.running = false
	i.stopCh = nil
	i.runCtx = nil
	i.runCancel = nil
	i.current = nil
	i.currentMeta = instanceMeta{}
	i.lastFailureReason = ReasonNone
	i.lastLoggedReason = ReasonNone
	var listeners []func(uint64, InstanceInfo)
	if wasRunning || hadCurrent {
		listeners = append([]func(uint64, InstanceInfo){}, i.listeners...)
	}
	i.mu.Unlock()

	if runCancel != nil {
		runCancel()
	}
	if wasRunning && stopCh != nil {
		close(stopCh)
	}
	for _, fn := range listeners {
		fn(stopEpoch, InstanceInfo{})
	}
}

// ConfigureHermeticScanForTest stubs out OS process/port/loopback probes for cross-package unit tests
// so Start() never invokes host `ps`/`lsof` or loopback TCP connections.
func (i *Inspector) ConfigureHermeticScanForTest(pid, port int, scheme, csrfToken string) {
	i.mu.Lock()
	i.findCandidatesFn = func(context.Context) processScanResult {
		if pid <= 0 {
			return processScanResult{}
		}
		return processScanResult{
			Candidates: []processCandidate{{PID: pid, CSRFToken: csrfToken, Priority: 4, IsCLI: true}},
			AppRunning: true,
		}
	}
	i.findPortsFn = func(_ context.Context, targetPID int) ([]int, error) {
		if targetPID == pid && port > 0 {
			return []int{port}, nil
		}
		return nil, nil
	}
	i.verifyPortSchemeFn = func(gotScheme string, gotPort int, gotToken string) bool {
		return gotPort == port && normalizeUpstreamScheme(gotScheme) == normalizeUpstreamScheme(scheme) && gotToken == csrfToken
	}
	i.lookupCmdlinesFn = func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, p := range pids {
			if p == pid {
				out[p] = "agy --csrf_token=" + csrfToken + " remote-control serve"
			}
		}
		return out
	}
	i.mu.Unlock()
}

var (
	csrfRegex = regexp.MustCompile(`--csrf_token[=\s]+([0-9a-fA-F-]+)`)
	lsofRegex = regexp.MustCompile(`:(\d+)\s+\(LISTEN\)`)
)

func (i *Inspector) currentScanContext() (uint64, context.Context, bool) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.stopped && !i.running {
		return 0, nil, false
	}
	ctx := i.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return i.epoch, ctx, true
}

func (i *Inspector) isEpochActiveLocked(scanEpoch uint64) bool {
	if i.stopped || i.epoch != scanEpoch {
		return false
	}
	if scanEpoch > 0 && !i.running {
		return false
	}
	return true
}

// Scan performs one inspection pass to detect and verify the language_server instance.
// Daemon discovery files (~/.gemini/antigravity/daemon/{hub,ls}_*.json) are checked first so
// that an authoritative desktop/daemon instance under $HOME always takes precedence and can
// immediately preempt any fallback process discovered during a desktop restart window.
func (i *Inspector) Scan() *InstanceInfo {
	return i.scan(false)
}

// ForceScan performs an on-demand inspection pass that bypasses the exponential failed-scan
// backoff (subject to a short cooldown to prevent subprocess storms under request bursts).
func (i *Inspector) ForceScan() *InstanceInfo {
	return i.scan(true)
}

// ResetBackoff clears the exponential failed-scan backoff and ForceScan cooldown so the next
// Scan() or ForceScan() immediately probes for a newly restarted Antigravity instance.
func (i *Inspector) ResetBackoff() {
	i.failedScanMu.Lock()
	i.failedBackoff = 0
	i.failedScanAt = time.Time{}
	i.lastForceScanAt = time.Time{}
	i.failedScanMu.Unlock()
}

// SetManagedCandidateProvider registers an optional provider for a gateway-managed local
// upstream process (such as `agy --csrf_token=<uuid> remote-control serve` started by
// CLISupervisor). Passing nil clears the provider.
func (i *Inspector) SetManagedCandidateProvider(fn func() *ManagedCandidate) {
	i.mu.Lock()
	i.managedCandidateFn = fn
	i.mu.Unlock()
}

func (i *Inspector) getManagedCandidate() *ManagedCandidate {
	i.mu.RLock()
	fn := i.managedCandidateFn
	i.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func upstreamCSRFTokenOverride() string {
	if v := strings.TrimSpace(os.Getenv("MGY_UPSTREAM_CSRF_TOKEN")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN"))
}

func defaultCLIDataDir() string {
	if customDir := strings.TrimSpace(os.Getenv("MGY_ANTIGRAVITY_DATA_DIR")); customDir != "" {
		return filepath.Clean(customDir)
	}
	if customDir := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR")); customDir != "" {
		return filepath.Clean(customDir)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity-cli")
}

func managedCandidatePriority(mc *ManagedCandidate) (bool, int) {
	if mc == nil || mc.PID <= 0 || strings.TrimSpace(mc.CSRFToken) == "" {
		return false, 0
	}
	if mc.IsCLI {
		return ClassifyLanguageServerCmdline("agy --csrf_token=00000000-0000-4000-8000-000000000000 remote-control serve")
	}
	return true, 4
}

func (i *Inspector) probeManagedCandidate(ctx context.Context, mc *ManagedCandidate, prio int) (*InstanceInfo, instanceMeta) {
	if mc == nil || mc.PID <= 0 || strings.TrimSpace(mc.CSRFToken) == "" || ctx.Err() != nil {
		return nil, instanceMeta{}
	}
	findPorts := i.findListeningPorts
	if i.findPortsFn != nil {
		findPorts = i.findPortsFn
	}
	ports, err := findPorts(ctx, mc.PID)
	if err != nil || len(ports) == 0 || ctx.Err() != nil {
		return nil, instanceMeta{}
	}
	token := strings.TrimSpace(mc.CSRFToken)
	appDataDir := strings.TrimSpace(mc.AppDataDir)
	if appDataDir == "" && mc.IsCLI {
		appDataDir = defaultCLIDataDir()
	}
	for _, port := range ports {
		for _, scheme := range i.probeSchemes() {
			if ctx.Err() != nil {
				return nil, instanceMeta{}
			}
			if i.verifySchemeCtx(ctx, scheme, port, token) {
				return &InstanceInfo{
						PID:          mc.PID,
						Port:         port,
						Scheme:       scheme,
						CSRFToken:    token,
						DiscoveredAt: time.Now(),
						IsHealthy:    true,
						AppDataDir:   appDataDir,
						IsCLI:        mc.IsCLI || IsAntigravityCLIDataDir(appDataDir),
					}, instanceMeta{
						pid:        mc.PID,
						port:       port,
						scheme:     scheme,
						csrfToken:  token,
						fromDaemon: false,
						priority:   prio,
					}
			}
		}
	}
	return nil, instanceMeta{}
}

func (i *Inspector) probeSchemes() []string {
	if i.verifyPortSchemeFn == nil && i.verifyPortFn != nil {
		return []string{"https"}
	}
	return []string{"https", "http"}
}

func (i *Inspector) verify(port int, csrfToken string) bool {
	return i.verifyScheme("https", port, csrfToken)
}

func (i *Inspector) verifyScheme(scheme string, port int, csrfToken string) bool {
	return i.verifySchemeCtx(context.Background(), scheme, port, csrfToken)
}

func (i *Inspector) verifySchemeCtx(ctx context.Context, scheme string, port int, csrfToken string) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	scheme = normalizeUpstreamScheme(scheme)
	if i.verifyPortSchemeFn != nil {
		return i.verifyPortSchemeFn(scheme, port, csrfToken)
	}
	if i.verifyPortFn != nil {
		return i.verifyPortFn(port, csrfToken)
	}
	return i.verifyPortSchemeCtx(ctx, scheme, port, csrfToken)
}

func (i *Inspector) lookupCmdlines(pids []int) map[int]string {
	if i.lookupCmdlinesFn != nil {
		return i.lookupCmdlinesFn(pids)
	}
	return lookupProcessCmdlinesBatch(pids)
}

func (i *Inspector) scan(force bool) *InstanceInfo {
	scanEpoch, scanCtx, ok := i.currentScanContext()
	if !ok {
		return nil
	}
	return i.scanForEpoch(force, scanEpoch, scanCtx)
}

func (i *Inspector) scanForEpoch(force bool, scanEpoch uint64, scanCtx context.Context) *InstanceInfo {
	if scanCtx == nil {
		scanCtx = context.Background()
	}
	i.scanMu.Lock()
	defer i.scanMu.Unlock()

	i.mu.RLock()
	if !i.isEpochActiveLocked(scanEpoch) || scanCtx.Err() != nil {
		i.mu.RUnlock()
		return nil
	}
	var curr *InstanceInfo
	if i.current != nil {
		cp := *i.current
		curr = &cp
	}
	currMeta := i.currentMeta
	i.mu.RUnlock()

	managed := i.getManagedCandidate()
	managedOK, managedPrio := managedCandidatePriority(managed)

	// Evaluate whether the currently connected instance is still healthy and not excluded.
	currHealthy := false
	currValidMeta := false
	if curr != nil && curr.IsHealthy && curr.Port > 0 {
		currExcluded := false
		currCmdline := ""
		if curr.PID > 0 {
			cmdlines := i.lookupCmdlines([]int{curr.PID})
			currCmdline = strings.TrimSpace(cmdlines[curr.PID])
		}
		if currCmdline != "" {
			ok, prio := ClassifyDaemonProcessCmdline(currCmdline)
			if !ok {
				currExcluded = true
			} else if currMeta.matches(curr) {
				currMeta.priority = prio
				currValidMeta = true
			} else {
				currMeta = instanceMeta{
					pid:        curr.PID,
					port:       curr.Port,
					scheme:     curr.UpstreamScheme(),
					csrfToken:  curr.CSRFToken,
					fromDaemon: false,
					priority:   prio,
				}
				currValidMeta = true
			}
		} else if managedOK && curr.PID == managed.PID && curr.CSRFToken == strings.TrimSpace(managed.CSRFToken) {
			currMeta = instanceMeta{
				pid:        curr.PID,
				port:       curr.Port,
				scheme:     curr.UpstreamScheme(),
				csrfToken:  curr.CSRFToken,
				fromDaemon: false,
				priority:   managedPrio,
			}
			currValidMeta = true
		} else if currMeta.matches(curr) {
			currValidMeta = true
		}

		if !currExcluded && i.verifySchemeCtx(scanCtx, curr.UpstreamScheme(), curr.Port, curr.CSRFToken) {
			currHealthy = true
		}
	}
	if !currValidMeta && curr != nil {
		currMeta = instanceMeta{
			pid:        curr.PID,
			port:       curr.Port,
			scheme:     curr.UpstreamScheme(),
			csrfToken:  curr.CSRFToken,
			fromDaemon: false,
		}
	}

	if scanCtx.Err() != nil {
		return nil
	}

	// 1. Collect daemon discovery candidates ({hub,ls}_*.json) once for this scan pass.
	daemonCands := discoverDaemonCandidates(i.lookupCmdlines)

	// 1a. If a gateway-managed CLI candidate (e.g. `agy --csrf_token=<uuid> remote-control serve`)
	// strictly outranks both any daemon candidate and the current instance (for example under
	// MGY_PREFER_TARGET=cli when Desktop App is also running), probe its known PID directly first.
	probedManaged := false
	if managedOK {
		sameAsManaged := currHealthy && curr != nil &&
			curr.PID == managed.PID &&
			curr.CSRFToken == strings.TrimSpace(managed.CSRFToken)
		higherOrEqualDaemon := len(daemonCands) > 0 && daemonCands[0].Priority >= managedPrio
		shouldTryManagedFirst := !sameAsManaged && !higherOrEqualDaemon && (!currHealthy || managedPrio > currMeta.priority)
		if shouldTryManagedFirst {
			probedManaged = true
			if mInfo, mMeta := i.probeManagedCandidate(scanCtx, managed, managedPrio); mInfo != nil {
				if !i.updateWithMetaForEpoch(scanEpoch, mInfo, mMeta) {
					return nil
				}
				i.failedScanMu.Lock()
				i.failedBackoff = 0
				i.failedScanMu.Unlock()
				return mInfo
			}
		}
	}

	// 1b. Authoritative fast path: check daemon discovery files ({hub,ls}_*.json),
	// respecting process exclusions, priority ordering, and stickiness for a healthy current instance.
	if dInfo, dMeta := i.findFromDaemonWithCandidates(daemonCands, curr, currMeta, currHealthy); dInfo != nil {
		if !i.updateWithMetaForEpoch(scanEpoch, dInfo, dMeta) {
			return nil
		}
		i.failedScanMu.Lock()
		i.failedBackoff = 0
		i.failedScanMu.Unlock()
		return dInfo
	}

	// Stick with the current healthy, non-excluded instance when no strictly higher-precedence
	// daemon or managed candidate superseded it.
	if currHealthy {
		i.mu.RLock()
		stillActive := i.isEpochActiveLocked(scanEpoch)
		hasConflict := len(i.externalCLIMissingCSRFPIDs) > 0
		lastRefresh := i.lastExternalCLIRefreshAt
		i.mu.RUnlock()
		if !stillActive || scanCtx.Err() != nil {
			return nil
		}
		if hasConflict && time.Since(lastRefresh) >= 30*time.Second {
			i.RefreshExternalCLIMissingCSRFPIDs(curr.PID)
		}
		return curr
	}

	// 1c. If daemon files were absent or stale and we have not yet probed the active managed
	// candidate (for example because a higher-priority daemon file turned out to be stale), probe
	// the managed PID directly before entering the expensive process-table fallback scan.
	if managedOK && !probedManaged {
		if mInfo, mMeta := i.probeManagedCandidate(scanCtx, managed, managedPrio); mInfo != nil {
			if !i.updateWithMetaForEpoch(scanEpoch, mInfo, mMeta) {
				return nil
			}
			i.failedScanMu.Lock()
			i.failedBackoff = 0
			i.failedScanMu.Unlock()
			return mInfo
		}
	}

	// PERF-3: exponential backoff for periodic scans; ForceScan bypasses the long 40s backoff
	// while still enforcing a short cooldown to prevent concurrent request storms.
	i.failedScanMu.Lock()
	if force {
		cooldown := i.forceScanCooldown
		if cooldown <= 0 {
			cooldown = 1500 * time.Millisecond
		}
		if !i.lastForceScanAt.IsZero() && time.Since(i.lastForceScanAt) < cooldown {
			i.failedScanMu.Unlock()
			return nil
		}
		i.lastForceScanAt = time.Now()
	} else if i.failedBackoff > 0 && time.Since(i.failedScanAt) < i.failedBackoff {
		i.failedScanMu.Unlock()
		return nil
	}
	i.failedScanMu.Unlock()

	var procRes processScanResult
	if i.findCandidatesFn != nil {
		procRes = i.findCandidatesFn(scanCtx)
	} else {
		procRes = i.findProcessCandidates(scanCtx)
	}
	if scanCtx.Err() != nil {
		return nil
	}
	i.mu.RLock()
	if !i.isEpochActiveLocked(scanEpoch) {
		i.mu.RUnlock()
		return nil
	}
	i.mu.RUnlock()

	findPorts := i.findListeningPorts
	if i.findPortsFn != nil {
		findPorts = i.findPortsFn
	}

	envCSRF := upstreamCSRFTokenOverride()
	cliMissingCSRF := false
	daemonPIDs := make(map[int]struct{}, len(daemonCands))
	for _, dc := range daemonCands {
		if dc.PID > 0 && strings.TrimSpace(dc.CSRFToken) != "" {
			daemonPIDs[dc.PID] = struct{}{}
		}
	}
	var observedMissingCSRFPIDs []int

	for _, cand := range procRes.Candidates {
		if scanCtx.Err() != nil {
			return nil
		}
		ports, err := findPorts(scanCtx, cand.PID)
		if err != nil || len(ports) == 0 {
			continue
		}

		tokensToTry := []string{cand.CSRFToken}
		if cand.CSRFToken == "" && envCSRF != "" {
			tokensToTry = []string{envCSRF, ""}
		}

		for _, port := range ports {
			for _, token := range tokensToTry {
				for _, scheme := range i.probeSchemes() {
					if scanCtx.Err() != nil {
						return nil
					}
					if i.verifySchemeCtx(scanCtx, scheme, port, token) {
						appDataDir := ""
						if cand.IsCLI {
							appDataDir = defaultCLIDataDir()
						}
						info := &InstanceInfo{
							PID:          cand.PID,
							Port:         port,
							Scheme:       scheme,
							CSRFToken:    token,
							DiscoveredAt: time.Now(),
							IsHealthy:    true,
							AppDataDir:   appDataDir,
							IsCLI:        cand.IsCLI || IsAntigravityCLIDataDir(appDataDir),
						}
						if !i.updateWithMetaForEpoch(scanEpoch, info, instanceMeta{
							pid:        cand.PID,
							port:       port,
							scheme:     scheme,
							csrfToken:  token,
							fromDaemon: false,
							priority:   cand.Priority,
						}) {
							return nil
						}
						i.failedScanMu.Lock()
						i.failedBackoff = 0
						i.failedScanMu.Unlock()
						if envCSRF == "" {
							exclude := make(map[int]struct{}, len(daemonPIDs)+2)
							for pid := range daemonPIDs {
								exclude[pid] = struct{}{}
							}
							exclude[cand.PID] = struct{}{}
							if managed != nil && managed.PID > 0 {
								exclude[managed.PID] = struct{}{}
							}
							i.setExternalCLIMissingCSRFPIDs(collectExternalCLIMissingCSRFPIDs(procRes.Candidates, exclude))
						} else {
							i.setExternalCLIMissingCSRFPIDs(nil)
						}
						return info
					}
				}
			}
		}

		// A running agy/antigravity-cli process listening on a local TCP port with no daemon
		// discovery file and no --csrf_token (nor MGY_UPSTREAM_CSRF_TOKEN) generates its CSRF
		// token only in memory, so verification cannot succeed until started with --csrf_token
		// or managed by aggy (`aggy -cli` / MGY_AUTO_START_CLI=1).
		if cand.IsCLI && cand.CSRFToken == "" && envCSRF == "" {
			cliMissingCSRF = true
			if cand.Priority > 0 && cand.PID > 0 {
				if _, isDaemon := daemonPIDs[cand.PID]; !isDaemon && (managed == nil || cand.PID != managed.PID) {
					observedMissingCSRFPIDs = append(observedMissingCSRFPIDs, cand.PID)
				}
			}
		}
	}

	i.mu.RLock()
	if !i.isEpochActiveLocked(scanEpoch) || scanCtx.Err() != nil {
		i.mu.RUnlock()
		return nil
	}
	i.mu.RUnlock()

	i.setExternalCLIMissingCSRFPIDs(observedMissingCSRFPIDs)

	reason := ReasonAntigravityNotRunning
	switch {
	case procRes.AccessDenied:
		reason = ReasonLSAccessDenied
	case cliMissingCSRF:
		reason = ReasonCLIMissingCSRF
	case len(procRes.Candidates) > 0 || procRes.AppRunning:
		reason = ReasonLSNotReady
	}
	if !i.markUnhealthyWithReasonForEpoch(scanEpoch, reason) {
		return nil
	}
	i.recordFailedScan()
	return nil
}

// recordFailedScan advances the exponential backoff after a full-scan failure.
// Backoff sequence: 5s → 10s → 20s → 40s (capped).
func (i *Inspector) recordFailedScan() {
	const maxBackoff = 40 * time.Second
	i.failedScanMu.Lock()
	defer i.failedScanMu.Unlock()
	i.failedScanAt = time.Now()
	if i.failedBackoff == 0 {
		i.failedBackoff = 5 * time.Second
	} else {
		i.failedBackoff *= 2
		if i.failedBackoff > maxBackoff {
			i.failedBackoff = maxBackoff
		}
	}
}

func (i *Inspector) markUnhealthy() {
	i.markUnhealthyWithReason(ReasonAntigravityNotRunning)
}

func (i *Inspector) markUnhealthyWithReason(reason string) {
	i.mu.RLock()
	ep := i.epoch
	i.mu.RUnlock()
	_ = i.markUnhealthyWithReasonForEpoch(ep, reason)
}

func (i *Inspector) markUnhealthyWithReasonForEpoch(scanEpoch uint64, reason string) bool {
	i.mu.Lock()
	if !i.isEpochActiveLocked(scanEpoch) {
		i.mu.Unlock()
		return false
	}
	var notify bool
	var listeners []func(uint64, InstanceInfo)
	var disconnected InstanceInfo

	if i.current != nil && i.current.IsHealthy {
		i.current.IsHealthy = false
		disconnected = *i.current
		notify = true
		listeners = append([]func(uint64, InstanceInfo){}, i.listeners...)
		slog.Warn("[Inspector] ⚠️  Antigravity 实例已断开")
	}

	if reason != "" {
		i.lastFailureReason = reason
		if reason != i.lastLoggedReason {
			i.lastLoggedReason = reason
			switch reason {
			case ReasonLSAccessDenied:
				slog.Warn("[Inspector] ⚠️  检测到 language_server 进程但无权读取命令行（Windows 管理员权限隔离）；请以管理员身份运行 aggy 或普通权限启动 Antigravity")
			case ReasonCLIMissingCSRF:
				conflictPIDs := cloneIntSlice(i.externalCLIMissingCSRFPIDs)
				slog.Warn("[Inspector] ⚠️  检测到外部 Antigravity CLI (agy remote-control serve) 正在运行，但未生成 daemon/*.json 且启动参数缺少 --csrf_token（Token 仅在内存中，aggy 无法直接复用）；请按需二选一避免双进程分脑：方案 A（aggy 唯一托管）先停掉外部旧 agy 服务再运行 `aggy -cli` 或在 ~/.agy/.env 配置 MGY_AUTO_START_CLI=1；方案 B（外部独立托管，重启/升级 aggy 不中断任务）为外部 agy 传入随机 --csrf_token 启动并配置 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0（详见 docs/agy_cli_guide.md）", "external_pids", conflictPIDs)
			case ReasonLSNotReady:
				slog.Info("[Inspector] ⏳ 检测到 Antigravity 已启动，等待 language_server 本地服务就绪...")
			}
		}
	}
	i.mu.Unlock()

	if notify {
		for _, fn := range listeners {
			if !i.IsPublishEpochActive(scanEpoch) {
				break
			}
			fn(scanEpoch, disconnected)
		}
	}
	return true
}

func (i *Inspector) update(newInfo *InstanceInfo) {
	i.updateWithMeta(newInfo, instanceMeta{})
}

func (i *Inspector) updateWithMeta(newInfo *InstanceInfo, meta instanceMeta) {
	i.mu.RLock()
	ep := i.epoch
	i.mu.RUnlock()
	_ = i.updateWithMetaForEpoch(ep, newInfo, meta)
}

func (i *Inspector) updateWithMetaForEpoch(scanEpoch uint64, newInfo *InstanceInfo, meta instanceMeta) bool {
	i.mu.Lock()
	if !i.isEpochActiveLocked(scanEpoch) {
		i.mu.Unlock()
		return false
	}
	var notify bool
	var listeners []func(uint64, InstanceInfo)

	if i.current == nil ||
		i.current.PID != newInfo.PID ||
		i.current.Port != newInfo.Port ||
		i.current.UpstreamScheme() != newInfo.UpstreamScheme() ||
		i.current.CSRFToken != newInfo.CSRFToken ||
		!i.current.IsHealthy {
		if i.current != nil || i.initialScanDone {
			slog.Info(fmt.Sprintf("[Inspector] ✅ 已连接 Antigravity 实例 (PID %d, %s://127.0.0.1:%d)", newInfo.PID, newInfo.UpstreamScheme(), newInfo.Port))
		}
		notify = true
		listeners = append([]func(uint64, InstanceInfo){}, i.listeners...)
	}
	i.current = newInfo
	i.currentMeta = meta
	i.lastFailureReason = ReasonNone
	i.lastLoggedReason = ReasonNone
	i.mu.Unlock()

	if notify {
		for _, fn := range listeners {
			if !i.IsPublishEpochActive(scanEpoch) {
				break
			}
			fn(scanEpoch, *newInfo)
		}
	}
	return true
}

// verifyPort checks if the HTTPS port responds positively to GetStatus RPC with the CSRF token.
func (i *Inspector) verifyPort(port int, csrfToken string) bool {
	return i.verifyPortScheme("https", port, csrfToken)
}

// verifyPortScheme checks if the loopback port responds positively to GetStatus RPC using scheme ("https" or "http").
func (i *Inspector) verifyPortScheme(scheme string, port int, csrfToken string) bool {
	return i.verifyPortSchemeCtx(context.Background(), scheme, port, csrfToken)
}

func (i *Inspector) verifyPortSchemeCtx(ctx context.Context, scheme string, port int, csrfToken string) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetStatus", normalizeUpstreamScheme(scheme), port)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString("{}"))
	if err != nil {
		return false
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("x-codeium-csrf-token", csrfToken)
	}

	resp, err := i.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	return resp.StatusCode == http.StatusOK
}

type daemonDiscoveryInfo struct {
	PID       int    `json:"pid"`
	HTTPSPort int    `json:"httpsPort"`
	HTTPPort  int    `json:"httpPort"`
	LSPPort   int    `json:"lspPort"`
	LSVersion string `json:"lsVersion"`
	CSRFToken string `json:"csrfToken"`
}

var daemonDirOverride string

func isPathWithinDir(parent, child string) bool {
	if parent == "" || child == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// DaemonDiscoveryDirs returns the ordered, symlink-deduplicated list of daemon discovery directories
// to scan for {hub,ls}_*.json files. Precedence:
//  1. MGY_ANTIGRAVITY_DATA_DIR / MULTIGRAVITY_ANTIGRAVITY_DATA_DIR (explicit user override)
//  2. ANTIGRAVITY_APP_DATA_DIR/daemon (when within the current $HOME)
//  3. ~/.gemini/antigravity/daemon (Desktop / primary)
//  4. ~/.gemini/antigravity-cli/daemon (Antigravity CLI / agy fallback)
func DaemonDiscoveryDirs() []string {
	if daemonDirOverride != "" {
		return []string{daemonDirOverride}
	}

	home, _ := os.UserHomeDir()
	var candidates []string
	if customDir := strings.TrimSpace(os.Getenv("MGY_ANTIGRAVITY_DATA_DIR")); customDir != "" {
		candidates = append(candidates, filepath.Join(filepath.Clean(customDir), "daemon"))
	} else if customDir := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR")); customDir != "" {
		candidates = append(candidates, filepath.Join(filepath.Clean(customDir), "daemon"))
	}
	if envDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envDir != "" && (home == "" || isPathWithinDir(home, envDir)) {
		candidates = append(candidates, filepath.Join(filepath.Clean(envDir), "daemon"))
	}
	if home != "" {
		desktopDir := filepath.Join(home, ".gemini", "antigravity", "daemon")
		cliDir := filepath.Join(home, ".gemini", "antigravity-cli", "daemon")
		if preferredTarget() == "cli" {
			candidates = append(candidates, cliDir, desktopDir)
		} else {
			candidates = append(candidates, desktopDir, cliDir)
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	dirs := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		key := filepath.Clean(dir)
		if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != "" {
			key = filepath.Clean(resolved)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		dirs = append(dirs, dir)
	}
	return dirs
}

// DaemonEndpoint describes a single probeable loopback endpoint advertised by a daemon discovery file.
type DaemonEndpoint struct {
	Port   int
	Scheme string
}

// DaemonCandidate represents a parsed, exclusion-filtered, and prioritized daemon discovery file
// entry from {hub,ls}_*.json under DaemonDiscoveryDirs().
type DaemonCandidate struct {
	Path        string
	AppDataDir  string
	SourceRank  int
	IsHub       bool
	ModTime     time.Time
	PID         int
	HTTPSPort   int
	HTTPPort    int
	CSRFToken   string
	LSVersion   string
	CommandLine string
	Priority    int
}

// Endpoints returns the ordered probeable loopback endpoints for this candidate, preferring HTTPS
// when available (Antigravity <= 2.41) and falling back to plain HTTP (Antigravity >= 2.42 where httpsPort is 0).
func (c DaemonCandidate) Endpoints() []DaemonEndpoint {
	var eps []DaemonEndpoint
	if c.HTTPSPort > 0 {
		eps = append(eps, DaemonEndpoint{Port: c.HTTPSPort, Scheme: "https"})
	}
	if c.HTTPPort > 0 {
		eps = append(eps, DaemonEndpoint{Port: c.HTTPPort, Scheme: "http"})
	}
	return eps
}

// DiscoverDaemonCandidates reads all {hub,ls}_*.json discovery files under DaemonDiscoveryDirs(),
// resolves their owning process command lines, excludes entries matching ShouldExcludeProcessCmdline
// (MGY_EXCLUDE_PROCESS_PATTERNS / MGY_EXCLUDE_HEADLESS), and sorts the remaining candidates by:
//  1. SourceRank ascending (explicit data dir > primary desktop dir > cli dir, or cli first under MGY_PREFER_TARGET=cli)
//  2. Process priority descending (Desktop GUI language_server > generic language_server > agy --hub/CLI > headless > unknown)
//  3. hub_*.json ahead of ls_*.json
//  4. File modTime descending
func DiscoverDaemonCandidates() []DaemonCandidate {
	return discoverDaemonCandidates(lookupProcessCmdlinesBatch)
}

func discoverDaemonCandidates(lookupCmdlines func([]int) map[int]string) []DaemonCandidate {
	daemonDirs := DaemonDiscoveryDirs()
	if len(daemonDirs) == 0 {
		return nil
	}

	type rawEntry struct {
		path       string
		dir        string
		sourceRank int
		isHub      bool
		modTime    time.Time
		info       daemonDiscoveryInfo
	}

	seenFiles := make(map[string]struct{})
	var rawEntries []rawEntry
	var pids []int
	seenPIDs := make(map[int]struct{})

	for rank, daemonDir := range daemonDirs {
		for _, pattern := range []string{"hub_*.json", "ls_*.json"} {
			matches, err := filepath.Glob(filepath.Join(daemonDir, pattern))
			if err != nil {
				continue
			}
			for _, f := range matches {
				key := filepath.Clean(f)
				if resolved, err := filepath.EvalSymlinks(f); err == nil && resolved != "" {
					key = filepath.Clean(resolved)
				}
				if _, dup := seenFiles[key]; dup {
					continue
				}
				seenFiles[key] = struct{}{}

				st, err := os.Stat(f)
				if err != nil || st.IsDir() {
					continue
				}
				data, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				var d daemonDiscoveryInfo
				if err := json.Unmarshal(data, &d); err != nil || (d.HTTPSPort <= 0 && d.HTTPPort <= 0) {
					continue
				}
				rawEntries = append(rawEntries, rawEntry{
					path:       f,
					dir:        daemonDir,
					sourceRank: rank,
					isHub:      strings.HasPrefix(filepath.Base(f), "hub_"),
					modTime:    st.ModTime(),
					info:       d,
				})
				if d.PID > 0 {
					if _, seen := seenPIDs[d.PID]; !seen {
						seenPIDs[d.PID] = struct{}{}
						pids = append(pids, d.PID)
					}
				}
			}
		}
	}
	if len(rawEntries) == 0 {
		return nil
	}

	var cmdlines map[int]string
	if len(pids) > 0 && lookupCmdlines != nil {
		cmdlines = lookupCmdlines(pids)
	}

	candidates := make([]DaemonCandidate, 0, len(rawEntries))
	for _, entry := range rawEntries {
		cmdline := strings.TrimSpace(cmdlines[entry.info.PID])
		ok, prio := ClassifyDaemonProcessCmdline(cmdline)
		if !ok {
			continue
		}
		appDataDir := ""
		if daemonDirOverride == "" {
			appDataDir = filepath.Dir(entry.dir)
		}
		candidates = append(candidates, DaemonCandidate{
			Path:        entry.path,
			AppDataDir:  appDataDir,
			SourceRank:  entry.sourceRank,
			IsHub:       entry.isHub,
			ModTime:     entry.modTime,
			PID:         entry.info.PID,
			HTTPSPort:   entry.info.HTTPSPort,
			HTTPPort:    entry.info.HTTPPort,
			CSRFToken:   entry.info.CSRFToken,
			LSVersion:   entry.info.LSVersion,
			CommandLine: cmdline,
			Priority:    prio,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	sort.Slice(candidates, func(a, b int) bool {
		if candidates[a].SourceRank != candidates[b].SourceRank {
			return candidates[a].SourceRank < candidates[b].SourceRank
		}
		if candidates[a].Priority != candidates[b].Priority {
			return candidates[a].Priority > candidates[b].Priority
		}
		if candidates[a].IsHub != candidates[b].IsHub {
			return candidates[a].IsHub
		}
		if !candidates[a].ModTime.Equal(candidates[b].ModTime) {
			return candidates[a].ModTime.After(candidates[b].ModTime)
		}
		return candidates[a].Path < candidates[b].Path
	})

	return candidates
}

// daemonCandidatePreemptsCurrent reports whether cand has strictly higher precedence than a
// currently healthy, non-excluded instance. File modTime alone never preempts a healthy instance.
func daemonCandidatePreemptsCurrent(cand DaemonCandidate, currMeta instanceMeta) bool {
	if !currMeta.fromDaemon {
		return cand.Priority >= currMeta.priority
	}
	if cand.SourceRank != currMeta.sourceRank {
		return cand.SourceRank < currMeta.sourceRank
	}
	if cand.Priority != currMeta.priority {
		return cand.Priority > currMeta.priority
	}
	return cand.IsHub && !currMeta.isHub
}

// findFromDaemon inspects {hub,ls}_*.json written under ~/.gemini/antigravity/daemon and
// ~/.gemini/antigravity-cli/daemon by Antigravity Desktop, daemon, or CLI (agy) modes.
// When currHealthy is true, it preserves stickiness and only returns a candidate that strictly
// outranks currMeta (or upgrades a fallback connection to its authoritative daemon metadata).
func (i *Inspector) findFromDaemon(curr *InstanceInfo, currMeta instanceMeta, currHealthy bool) (*InstanceInfo, instanceMeta) {
	return i.findFromDaemonWithCandidates(discoverDaemonCandidates(i.lookupCmdlines), curr, currMeta, currHealthy)
}

func (i *Inspector) findFromDaemonWithCandidates(candidates []DaemonCandidate, curr *InstanceInfo, currMeta instanceMeta, currHealthy bool) (*InstanceInfo, instanceMeta) {
	if len(candidates) == 0 {
		return nil, instanceMeta{}
	}

	// If the currently healthy daemon instance is present in this snapshot, refresh its live
	// sourceRank/priority/isHub so runtime env changes (e.g. MGY_PREFER_TARGET) take effect cleanly.
	if currHealthy && curr != nil && currMeta.fromDaemon {
		currScheme := curr.UpstreamScheme()
		for _, cand := range candidates {
			matched := false
			for _, ep := range cand.Endpoints() {
				if cand.PID == curr.PID && ep.Port == curr.Port && ep.Scheme == currScheme && cand.CSRFToken == curr.CSRFToken {
					currMeta.sourceRank = cand.SourceRank
					currMeta.priority = cand.Priority
					currMeta.isHub = cand.IsHub
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
	}

	for _, cand := range candidates {
		for _, ep := range cand.Endpoints() {
			sameAsCurrent := currHealthy && curr != nil &&
				cand.PID == curr.PID &&
				ep.Port == curr.Port &&
				ep.Scheme == curr.UpstreamScheme() &&
				cand.CSRFToken == curr.CSRFToken

			if currHealthy {
				if sameAsCurrent {
					if currMeta.fromDaemon {
						// Already connected to this instance and no higher-precedence candidate verified.
						return nil, instanceMeta{}
					}
					if !daemonCandidatePreemptsCurrent(cand, currMeta) {
						return nil, instanceMeta{}
					}
					// Upgrade fallback connection metadata in place (already verified healthy).
					return &InstanceInfo{
							PID:          cand.PID,
							Port:         ep.Port,
							Scheme:       ep.Scheme,
							CSRFToken:    cand.CSRFToken,
							DiscoveredAt: curr.DiscoveredAt,
							IsHealthy:    true,
							Version:      cand.LSVersion,
							AppDataDir:   cand.AppDataDir,
							IsCLI:        IsAntigravityCLIProcess("", cand.CommandLine) || IsAntigravityCLIDataDir(cand.AppDataDir),
						}, instanceMeta{
							pid:        cand.PID,
							port:       ep.Port,
							scheme:     ep.Scheme,
							csrfToken:  cand.CSRFToken,
							fromDaemon: true,
							sourceRank: cand.SourceRank,
							priority:   cand.Priority,
							isHub:      cand.IsHub,
						}
				}

				if !daemonCandidatePreemptsCurrent(cand, currMeta) {
					if currMeta.fromDaemon {
						// Candidates are sorted in non-increasing order of (SourceRank, Priority, IsHub),
						// so no later candidate can preempt currMeta either.
						return nil, instanceMeta{}
					}
					break
				}
			}

			if i.verifyScheme(ep.Scheme, ep.Port, cand.CSRFToken) {
				return &InstanceInfo{
						PID:          cand.PID,
						Port:         ep.Port,
						Scheme:       ep.Scheme,
						CSRFToken:    cand.CSRFToken,
						DiscoveredAt: time.Now(),
						IsHealthy:    true,
						Version:      cand.LSVersion,
						AppDataDir:   cand.AppDataDir,
						IsCLI:        IsAntigravityCLIProcess("", cand.CommandLine) || IsAntigravityCLIDataDir(cand.AppDataDir),
					}, instanceMeta{
						pid:        cand.PID,
						port:       ep.Port,
						scheme:     ep.Scheme,
						csrfToken:  cand.CSRFToken,
						fromDaemon: true,
						sourceRank: cand.SourceRank,
						priority:   cand.Priority,
						isHub:      cand.IsHub,
					}
			}
		}
	}
	return nil, instanceMeta{}
}
