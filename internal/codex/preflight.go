package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
)

// ProcessEntry represents one host process parsed from `ps`.
type ProcessEntry struct {
	PID        int
	PPID       int
	ElapsedSec int64
	Command    string
}

// PreflightOptions customizes Codex environment probing (and allows 100% deterministic offline unit tests).
type PreflightOptions struct {
	CodexBinPath      string
	CodexHome         string
	HomeDir           string
	GOOS              string
	ChatGPTAppPath    string
	ActiveBridgeConns int64
	ProcessLister     func(ctx context.Context) ([]ProcessEntry, error)
	Now               func() time.Time
	CachedAccount     *AccountInfo
	CachedVersion     string
}

func resolveHomeDir(explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if envHome := strings.TrimSpace(os.Getenv("HOME")); envHome != "" {
		return envHome
	}
	if h, err := os.UserHomeDir(); err == nil && strings.TrimSpace(h) != "" {
		return h
	}
	return ""
}

// ResolveCodexHome returns `$CODEX_HOME` or `~/.codex`.
func ResolveCodexHome(explicitCodexHome, homeDir string) string {
	if s := strings.TrimSpace(explicitCodexHome); s != "" {
		return filepath.Clean(s)
	}
	if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
		return filepath.Clean(env)
	}
	home := resolveHomeDir(homeDir)
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".codex")
}

// ControlDirPath returns `<codexHome>/app-server-control`.
func ControlDirPath(codexHome string) string {
	if strings.TrimSpace(codexHome) == "" {
		return ""
	}
	return filepath.Join(codexHome, "app-server-control")
}

// ControlSocketPath returns `<codexHome>/app-server-control/app-server-control.sock`.
func ControlSocketPath(codexHome string) string {
	dir := ControlDirPath(codexHome)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "app-server-control.sock")
}

func isExecutableFile(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" {
		return false
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" && fi.Mode()&0111 == 0 {
		return false
	}
	return true
}

// ResolveCodexBinary locates the colocated or system `codex` executable in strict priority order:
//  1. Explicit CodexBinPath override
//  2. macOS /Applications/ChatGPT.app & ~/Applications/ChatGPT.app embedded CodexCLI
//  3. Common POSIX install dirs & PATH
func ResolveCodexBinary(explicitPath, homeDir, chatGPTAppPath string) (string, error) {
	if exp := strings.Trim(strings.TrimSpace(explicitPath), `"'`); exp != "" {
		if isExecutableFile(exp) {
			return filepath.Clean(exp), nil
		}
		return "", fmt.Errorf("指定的 codex 路径不存在或不可执行: %s", exp)
	}

	home := resolveHomeDir(homeDir)
	var appBundles []string
	if customApp := strings.TrimSpace(chatGPTAppPath); customApp != "" {
		appBundles = append(appBundles, customApp)
	} else {
		appBundles = append(appBundles, "/Applications/ChatGPT.app")
		if home != "" {
			appBundles = append(appBundles, filepath.Join(home, "Applications", "ChatGPT.app"))
		}
	}

	var candidates []string
	for _, app := range appBundles {
		candidates = append(candidates,
			filepath.Join(app, "Contents", "Resources", "codex-cli", "CodexCLI.app", "Contents", "MacOS", "codex"),
			filepath.Join(app, "Contents", "Resources", "codex-cli", "bin", "codex"),
		)
	}

	candidates = append(candidates,
		"/opt/homebrew/bin/codex",
		"/usr/local/bin/codex",
	)
	if home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "codex"),
			filepath.Join(home, ".cargo", "bin", "codex"),
			filepath.Join(home, ".bun", "bin", "codex"),
		)
	}

	for _, c := range candidates {
		if isExecutableFile(c) {
			return filepath.Clean(c), nil
		}
	}
	if looked, err := exec.LookPath("codex"); err == nil && isExecutableFile(looked) {
		return filepath.Clean(looked), nil
	}
	return "", fmt.Errorf("未找到 ChatGPT.app 内置或系统安装的 codex 可执行文件")
}

// ProbePreflight executes the 4-step ChatGPT · Codex runtime readiness and takeover inspection.
func ProbePreflight(ctx context.Context, opts PreflightOptions) auth.EnginePreflightResult {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	nowMs := now.UnixMilli()

	goos := strings.TrimSpace(opts.GOOS)
	if goos == "" {
		goos = runtime.GOOS
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// Step 1: OS capability & binary resolution
	if goos == "windows" {
		return auth.EnginePreflightResult{
			Engine:     auth.EngineChatGPT,
			CanEnable:  false,
			State:      "unavailable",
			ReasonCode: ReasonChatGPTAppNotFound,
			Summary:    "Windows 平台暂不支持 Unix Socket 共享守护桌面接管模式",
			CheckedAt:  nowMs,
		}
	}

	binPath, binErr := ResolveCodexBinary(opts.CodexBinPath, opts.HomeDir, opts.ChatGPTAppPath)
	if binErr != nil {
		return auth.EnginePreflightResult{
			Engine:     auth.EngineChatGPT,
			CanEnable:  false,
			State:      "unavailable",
			ReasonCode: ReasonChatGPTAppNotFound,
			Summary:    "未检测到本机 ChatGPT.app 或可执行 codex CLI",
			CheckedAt:  nowMs,
		}
	}

	codexHome := ResolveCodexHome(opts.CodexHome, opts.HomeDir)

	// Step 2: Version & `app-server --help` daemon/proxy capability check
	versionStr := strings.TrimSpace(opts.CachedVersion)
	if versionStr == "" {
		verOut, err := runShortCommand(ctx, 3*time.Second, codexHome, binPath, "--version")
		if err != nil {
			return auth.EnginePreflightResult{
				Engine:     auth.EngineChatGPT,
				CanEnable:  false,
				State:      "unavailable",
				ReasonCode: ReasonChatGPTAppNotFound,
				Summary:    "无法执行 codex --version，请检查客户端完整性",
				CheckedAt:  nowMs,
			}
		}
		versionStr = firstLine(verOut)
	}

	helpOut, helpErr := runShortCommand(ctx, 3*time.Second, codexHome, binPath, "app-server", "--help")
	helpLower := strings.ToLower(helpOut)
	if helpErr != nil || !strings.Contains(helpLower, "daemon") || !strings.Contains(helpLower, "proxy") {
		return auth.EnginePreflightResult{
			Engine:     auth.EngineChatGPT,
			CanEnable:  false,
			State:      "unavailable",
			ReasonCode: ReasonDaemonUnsupported,
			Version:    versionStr,
			Summary:    "当前 codex 版本过旧，不支持 app-server daemon / proxy 共享守护协议",
			CheckedAt:  nowMs,
		}
	}

	// Step 3: Account login state verification (`auth.json` + `account/read` read-only check)
	authPath := filepath.Join(codexHome, "auth.json")
	if fi, err := os.Stat(authPath); err != nil || fi.IsDir() || fi.Size() <= 2 {
		return auth.EnginePreflightResult{
			Engine:     auth.EngineChatGPT,
			CanEnable:  false,
			State:      "unavailable",
			ReasonCode: ReasonAuthLoggedOut,
			Version:    versionStr,
			Summary:    "未登录 · 请先在本机 ChatGPT.app 完成账号登录",
			CheckedAt:  nowMs,
		}
	}

	acc := opts.CachedAccount
	if acc == nil {
		probedAcc, probeErr := probeAccountViaStdio(ctx, 4*time.Second, codexHome, binPath)
		if probeErr != nil || probedAcc == nil {
			return auth.EnginePreflightResult{
				Engine:     auth.EngineChatGPT,
				CanEnable:  false,
				State:      "unavailable",
				ReasonCode: ReasonAuthLoggedOut,
				Version:    versionStr,
				Summary:    "未登录 · 请先在本机 ChatGPT.app 完成账号登录",
				CheckedAt:  nowMs,
			}
		}
		acc = probedAcc
	}

	// Step 4: Desktop live takeover attachment check
	takeoverState := detectDesktopTakeoverState(ctx, opts, codexHome, now)
	state := "ready"
	summary := "运行条件就绪 · 支持后台直连与桌面自动接管"
	switch takeoverState {
	case TakeoverAttached:
		state = "ready"
		summary = "运行条件就绪 · 桌面已实时接管"
	case TakeoverUnattachedStdio:
		state = "needs_takeover"
		summary = "已登录 · 桌面端需重启一次开启手机实时接管"
	case TakeoverAppClosed:
		state = "ready"
		summary = "运行条件就绪 · 支持后台直连与桌面自动接管"
	}

	return auth.EnginePreflightResult{
		Engine:        auth.EngineChatGPT,
		CanEnable:     true,
		State:         state,
		TakeoverState: takeoverState,
		Summary:       summary,
		Version:       versionStr,
		AccountType:   acc.Type,
		PlanType:      acc.PlanType,
		CheckedAt:     nowMs,
	}
}

// ProcessTarget captures the verified identity snapshot of a target ChatGPT main process before quitting.
type ProcessTarget struct {
	PID               int
	ExePath           string
	InitialElapsedSec int64
}

// matchChatGPTMainExecutable parses ONLY the leading executable path at position 0 of a `ps` command line,
// strictly rejecting paths appearing as arguments to other programs (python/vim/grep/Spot) and rejecting
// helper/renderer/framework sub-bundles (Contents/Frameworks, ChatGPT Helper, Spot.app, CodexCLI.app).
func matchChatGPTMainExecutable(commandLine, appBundle string) (string, bool) {
	trimmed := filepath.ToSlash(strings.TrimLeft(commandLine, " \t"))
	if trimmed == "" {
		return "", false
	}

	var explicitExe string
	if cleanBundle := strings.TrimSpace(appBundle); cleanBundle != "" {
		explicitExe = filepath.ToSlash(filepath.Clean(filepath.Join(cleanBundle, "Contents", "MacOS", "ChatGPT")))
	}

	isDisallowedSubBundle := func(exe string) bool {
		return strings.Contains(exe, "/Contents/Frameworks/") ||
			strings.Contains(exe, "ChatGPT Helper") ||
			strings.Contains(exe, "/Spot.app/") ||
			strings.Contains(exe, "/CodexCLI.app/")
	}

	hasArgBoundaryAt := func(s string, end int) bool {
		if end > len(s) {
			return false
		}
		if end == len(s) {
			return true
		}
		b := s[end]
		return b == ' ' || b == '\t'
	}

	// Quoted executable at position 0
	if trimmed[0] == '"' {
		closeIdx := strings.IndexByte(trimmed[1:], '"')
		if closeIdx <= 0 {
			return "", false
		}
		quotedExe := filepath.Clean(trimmed[1 : 1+closeIdx])
		quotedExe = filepath.ToSlash(quotedExe)
		if !hasArgBoundaryAt(trimmed, closeIdx+2) || isDisallowedSubBundle(quotedExe) {
			return "", false
		}
		if explicitExe != "" {
			if quotedExe == explicitExe {
				return quotedExe, true
			}
			return "", false
		}
		if strings.HasSuffix(quotedExe, "/ChatGPT.app/Contents/MacOS/ChatGPT") {
			return quotedExe, true
		}
		return "", false
	}

	// Unquoted executable MUST start with '/' (macOS main app executable absolute path)
	if trimmed[0] != '/' {
		return "", false
	}

	if explicitExe != "" {
		if strings.HasPrefix(trimmed, explicitExe) && hasArgBoundaryAt(trimmed, len(explicitExe)) && !isDisallowedSubBundle(explicitExe) {
			return explicitExe, true
		}
		return "", false
	}

	const suffix = "/ChatGPT.app/Contents/MacOS/ChatGPT"
	idx := strings.Index(trimmed, suffix)
	if idx < 0 {
		return "", false
	}
	end := idx + len(suffix)
	if !hasArgBoundaryAt(trimmed, end) {
		return "", false
	}
	prefixBefore := trimmed[:idx]
	// Reject any command line where another binary or flag precedes the bundle path
	// (e.g. "/usr/bin/python3 script.py --app=/Applications/ChatGPT.app/Contents/MacOS/ChatGPT").
	if strings.Contains(prefixBefore, " /") ||
		strings.Contains(prefixBefore, "\t/") ||
		strings.Contains(prefixBefore, ".app/") ||
		strings.Contains(prefixBefore, "=") ||
		strings.Contains(prefixBefore, " -") ||
		strings.Contains(prefixBefore, "\t-") {
		return "", false
	}
	for _, sysPrefix := range []string{"/usr/bin/", "/bin/", "/sbin/", "/usr/sbin/", "/usr/local/bin/", "/opt/homebrew/bin/"} {
		if strings.HasPrefix(prefixBefore, sysPrefix) {
			return "", false
		}
	}
	exePath := filepath.ToSlash(filepath.Clean(trimmed[:end]))
	if isDisallowedSubBundle(exePath) {
		return "", false
	}
	return exePath, true
}

func expectedChatGPTMainExecutable(appBundle string) string {
	cleanBundle := strings.TrimSpace(appBundle)
	if cleanBundle == "" {
		cleanBundle = "/Applications/ChatGPT.app"
	}
	return filepath.ToSlash(filepath.Clean(filepath.Join(cleanBundle, "Contents", "MacOS", "ChatGPT")))
}

func canonicalResolvedPath(p string) string {
	clean := filepath.Clean(strings.TrimSpace(p))
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && strings.TrimSpace(resolved) != "" {
		clean = filepath.Clean(resolved)
	}
	return filepath.ToSlash(clean)
}

// verifyDarwinProcessExecutableOS queries the OS kernel's mapped executable image path for pid
// (`lsof -a -p <pid> -d txt -Fn`, with `ps -p <pid> -o comm=` fallback) to confirm pid's real
// executable binary is expectedExe rather than a script/interpreter passing expectedExe as an argument.
func verifyDarwinProcessExecutableOS(ctx context.Context, pid int, expectedExe string) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid %d", pid)
	}
	want := canonicalResolvedPath(expectedExe)
	if want == "" {
		return fmt.Errorf("expected executable path is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	pidStr := strconv.Itoa(pid)
	if out, err := exec.CommandContext(cctx, "lsof", "-a", "-p", pidStr, "-d", "txt", "-Fn").Output(); err == nil {
		var txtPaths []string
		for _, ln := range strings.Split(string(out), "\n") {
			ln = strings.TrimSpace(ln)
			if strings.HasPrefix(ln, "n/") {
				txtPaths = append(txtPaths, canonicalResolvedPath(ln[1:]))
			}
		}
		if len(txtPaths) > 0 {
			primary := txtPaths[0]
			if primary == want {
				return nil
			}
			return fmt.Errorf("process %d real executable is %q, want %q", pid, primary, want)
		}
	}

	outPS, errPS := exec.CommandContext(cctx, "ps", "-p", pidStr, "-o", "comm=").Output()
	if errPS != nil {
		return fmt.Errorf("failed to inspect real executable for pid %d: %w", pid, errPS)
	}
	actualComm := canonicalResolvedPath(firstLine(string(outPS)))
	if actualComm == "" {
		return fmt.Errorf("process %d disappeared or reported empty executable", pid)
	}
	if actualComm != want {
		return fmt.Errorf("process %d comm executable is %q, want %q", pid, actualComm, want)
	}
	return nil
}

func findChatGPTMainTargets(procs []ProcessEntry, appBundle string) (map[int]ProcessTarget, []int) {
	targets := make(map[int]ProcessTarget)
	var ordered []int
	for _, p := range procs {
		if p.PID <= 0 {
			continue
		}
		exePath, ok := matchChatGPTMainExecutable(p.Command, appBundle)
		if !ok {
			continue
		}
		if _, dup := targets[p.PID]; !dup {
			ordered = append(ordered, p.PID)
		}
		targets[p.PID] = ProcessTarget{
			PID:               p.PID,
			ExePath:           exePath,
			InitialElapsedSec: p.ElapsedSec,
		}
	}
	return targets, ordered
}

func detectDesktopTakeoverState(ctx context.Context, opts PreflightOptions, codexHome string, now time.Time) string {
	lister := opts.ProcessLister
	if lister == nil {
		lister = listHostProcessesPS
	}
	procs, err := lister(ctx)
	if err != nil || len(procs) == 0 {
		return TakeoverAppClosed
	}

	appBundle := strings.TrimSpace(opts.ChatGPTAppPath)
	if appBundle == "" {
		appBundle = "/Applications/ChatGPT.app"
	}

	chatGPTPIDs := make(map[int]ProcessEntry)
	byPID := make(map[int]ProcessEntry, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
		if _, ok := matchChatGPTMainExecutable(p.Command, appBundle); ok {
			chatGPTPIDs[p.PID] = p
		}
	}
	if len(chatGPTPIDs) == 0 {
		return TakeoverAppClosed
	}

	sockPath := ControlSocketPath(codexHome)
	sockFi, sockErr := os.Stat(sockPath)
	sockExists := sockErr == nil

	isSpotBundleProcess := func(cmd string) bool {
		return strings.Contains(strings.ToLower(filepath.ToSlash(cmd)), "/spot.app/")
	}

	isDescendantOfChatGPT := func(p ProcessEntry) bool {
		cur := p
		for depth := 0; depth < 8; depth++ {
			if isSpotBundleProcess(cur.Command) {
				return false
			}
			if _, ok := chatGPTPIDs[cur.PID]; ok {
				return true
			}
			if cur.PPID <= 1 {
				return false
			}
			parent, exists := byPID[cur.PPID]
			if exists && isSpotBundleProcess(parent.Command) {
				return false
			}
			if _, ok := chatGPTPIDs[cur.PPID]; ok {
				return true
			}
			if !exists {
				return false
			}
			cur = parent
		}
		return false
	}

	// Inspect whether ChatGPT.app spawned a private standalone stdio `app-server` child
	// (contains `app-server`, not `daemon`, and not `proxy --sock`), or started before the shared control socket.
	for _, p := range procs {
		if _, isAppBin := chatGPTPIDs[p.PID]; isAppBin {
			continue
		}
		cmdLower := strings.ToLower(p.Command)
		if !strings.Contains(cmdLower, "app-server") {
			continue
		}
		if !isDescendantOfChatGPT(p) {
			continue
		}
		isDaemon := strings.Contains(cmdLower, "app-server daemon")
		isProxy := strings.Contains(cmdLower, "app-server proxy")
		if !isDaemon && !isProxy {
			return TakeoverUnattachedStdio
		}
		if isProxy && sockExists && p.ElapsedSec > 0 {
			procStart := now.Add(-time.Duration(p.ElapsedSec) * time.Second)
			if procStart.Before(sockFi.ModTime().Add(-5 * time.Second)) {
				return TakeoverUnattachedStdio
			}
		}
	}

	if opts.ActiveBridgeConns > 0 {
		return TakeoverAttached
	}
	if !sockExists {
		// ChatGPT.app is open while shared control socket doesn't exist yet -> desktop is NOT attached to shared daemon.
		return TakeoverUnattachedStdio
	}
	return TakeoverAttached
}

func hasExplicitAttachedAppServerChild(procs []ProcessEntry, appBundle string) bool {
	if len(procs) == 0 {
		return false
	}
	if strings.TrimSpace(appBundle) == "" {
		appBundle = "/Applications/ChatGPT.app"
	}
	chatGPTPIDs := make(map[int]ProcessEntry)
	byPID := make(map[int]ProcessEntry, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
		if _, ok := matchChatGPTMainExecutable(p.Command, appBundle); ok {
			chatGPTPIDs[p.PID] = p
		}
	}
	if len(chatGPTPIDs) == 0 {
		return false
	}
	isSpot := func(cmd string) bool {
		return strings.Contains(strings.ToLower(filepath.ToSlash(cmd)), "/spot.app/")
	}
	isDesc := func(p ProcessEntry) bool {
		cur := p
		for depth := 0; depth < 8; depth++ {
			if isSpot(cur.Command) {
				return false
			}
			if _, ok := chatGPTPIDs[cur.PID]; ok {
				return true
			}
			if cur.PPID <= 1 {
				return false
			}
			parent, exists := byPID[cur.PPID]
			if exists && isSpot(parent.Command) {
				return false
			}
			if _, ok := chatGPTPIDs[cur.PPID]; ok {
				return true
			}
			if !exists {
				return false
			}
			cur = parent
		}
		return false
	}
	for _, p := range procs {
		if _, isMain := chatGPTPIDs[p.PID]; isMain {
			continue
		}
		cmdLower := strings.ToLower(p.Command)
		if !strings.Contains(cmdLower, "app-server") || !isDesc(p) {
			continue
		}
		if strings.Contains(cmdLower, "app-server daemon") || strings.Contains(cmdLower, "app-server proxy") {
			return true
		}
	}
	return false
}

func runShortCommand(ctx context.Context, timeout time.Duration, codexHome string, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, args...)
	if strings.TrimSpace(codexHome) != "" {
		cmd.Env = append(os.Environ(), "CODEX_HOME="+codexHome)
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

// probeAccountViaStdio runs a short-lived `<codex> app-server --listen stdio://` read-only handshake
// (`initialize` -> `initialized` -> `account/read`) without logging or exposing any credential material.
func probeAccountViaStdio(ctx context.Context, timeout time.Duration, codexHome, binPath string) (*AccountInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cctx, binPath, "app-server", "--listen", "stdio://")
	if strings.TrimSpace(codexHome) != "" {
		cmd.Env = append(os.Environ(), "CODEX_HOME="+codexHome)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = stdin.Close()
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		}
	}()

	writeMsg := func(v any) error {
		b, mErr := json.Marshal(v)
		if mErr != nil {
			return mErr
		}
		b = append(b, '\n')
		_, wErr := stdin.Write(b)
		return wErr
	}

	initReq := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": InitializeParams{
			ClientInfo:   ClientInfo{Name: "ange-gravity", Version: "1.8.0"},
			Capabilities: Capabilities{ExperimentalAPI: true},
		},
	}
	if err := writeMsg(initReq); err != nil {
		return nil, err
	}

	reader := bufio.NewReaderSize(stdout, 64*1024)
	readRespForID := func(wantID int) (json.RawMessage, error) {
		for {
			line, rErr := reader.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) > 0 {
				var env struct {
					ID     *int            `json:"id"`
					Result json.RawMessage `json:"result"`
					Error  *struct {
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal(line, &env) == nil && env.ID != nil && *env.ID == wantID {
					if env.Error != nil {
						return nil, fmt.Errorf("rpc error: %s", env.Error.Message)
					}
					return env.Result, nil
				}
			}
			if rErr != nil {
				return nil, rErr
			}
		}
	}

	if _, err := readRespForID(1); err != nil {
		return nil, err
	}
	if err := writeMsg(map[string]any{
		"jsonrpc": "2.0",
		"method":  "initialized",
		"params":  map[string]any{},
	}); err != nil {
		return nil, err
	}
	if err := writeMsg(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "account/read",
		"params":  map[string]any{},
	}); err != nil {
		return nil, err
	}

	rawAcc, err := readRespForID(2)
	if err != nil {
		return nil, err
	}
	var parsed AccountReadResult
	if err := json.Unmarshal(rawAcc, &parsed); err != nil {
		return nil, err
	}
	if parsed.Account == nil || (strings.TrimSpace(parsed.Account.Type) == "" && strings.TrimSpace(parsed.Account.Email) == "" && strings.TrimSpace(parsed.Account.PlanType) == "") {
		return nil, fmt.Errorf("account is nil")
	}
	return parsed.Account, nil
}

func listHostProcessesPS(ctx context.Context) ([]ProcessEntry, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "ps", "-ax", "-o", "pid=,ppid=,etime=,command=").Output()
	if err != nil {
		return nil, err
	}
	return ParsePSOutput(string(out)), nil
}

// ParsePSOutput parses `ps -ax -o pid=,ppid=,etime=,command=` lines into ProcessEntry structs.
func ParsePSOutput(raw string) []ProcessEntry {
	lines := strings.Split(raw, "\n")
	out := make([]ProcessEntry, 0, len(lines))
	for _, line := range lines {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		f1, rest, ok := nextField(s)
		if !ok {
			continue
		}
		f2, rest, ok := nextField(rest)
		if !ok {
			continue
		}
		f3, cmdStr, ok := nextField(rest)
		if !ok {
			continue
		}
		pid, err1 := strconv.Atoi(f1)
		ppid, err2 := strconv.Atoi(f2)
		if err1 != nil || err2 != nil || pid <= 0 {
			continue
		}
		out = append(out, ProcessEntry{
			PID:        pid,
			PPID:       ppid,
			ElapsedSec: parseElapsedSeconds(f3),
			Command:    strings.TrimSpace(cmdStr),
		})
	}
	return out
}

func nextField(s string) (field, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", false
	}
	idx := strings.IndexAny(s, " \t")
	if idx < 0 {
		return s, "", true
	}
	return s[:idx], strings.TrimLeft(s[idx:], " \t"), true
}

// parseElapsedSeconds parses POSIX `ps` etime (`[[dd-]hh:]mm:ss`).
func parseElapsedSeconds(etime string) int64 {
	s := strings.TrimSpace(etime)
	if s == "" {
		return 0
	}
	var days int64
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		d, err := strconv.ParseInt(s[:dash], 10, 64)
		if err == nil && d > 0 {
			days = d
		}
		s = s[dash+1:]
	}
	parts := strings.Split(s, ":")
	var total int64
	for _, p := range parts {
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return 0
		}
		total = total*60 + v
	}
	return days*86400 + total
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}
