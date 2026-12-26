package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"hash/crc64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/localtls"
)

const (
	// DefaultDarwinLabel is the macOS LaunchAgent label for the agy gateway service.
	DefaultDarwinLabel = "com.agy.gateway"
	// DefaultLinuxUnit is the Linux systemd user service unit for the agy gateway service.
	DefaultLinuxUnit = "agy.service"
	// DefaultWindowsTaskName is the Windows Task Scheduler task name for the agy gateway service.
	DefaultWindowsTaskName = "AgyGateway"
)

var (
	// ErrNotInstalled is returned when start/stop/restart is invoked before the service is installed.
	ErrNotInstalled = errors.New("service is not installed")
	// ErrElevationRequired indicates Administrator privileges are required (Windows Task Scheduler).
	ErrElevationRequired = errors.New("administrator privileges required")
	// ErrUnsupportedPlatform indicates the host OS has no native service manager implementation.
	ErrUnsupportedPlatform = errors.New("unsupported platform")
)

// InstallConfig defines how mgy should be registered with the OS service manager.
type InstallConfig struct {
	BinaryPath       string
	DataDir          string
	LogPath          string
	Mode             string // "run" (default), "hub", or "node"
	Port             int    // 0 means inherit MULTIGRAVITY_PORT / default 58900 dynamically
	Host             string // empty means inherit MULTIGRAVITY_HOST dynamically
	EnableIPv6       bool   // Passes -ipv6 for explicit IPv4/IPv6 dual-stack listening
	Headless         bool   // Hub mode only: passes -headless
	Name             string // Hub/Node mode: passes -name
	HubURL           string // Node mode: passes -hub
	NoDiscovery      bool   // Passes -no-discovery
	WindowsLogonOnly bool   // Windows only: InteractiveToken + AtLogOn instead of S4U + AtStartup
	NoStart          bool   // Register auto-start without starting immediately
}

// InstallResult describes the outcome of installing the native background service.
type InstallResult struct {
	Backend    string
	Name       string
	ConfigPath string
	LogPath    string
	BinaryPath string
	Args       []string
	Started    bool
	Note       string
}

// Status summarizes the state of the OS-managed background service.
type Status struct {
	Backend    string
	Name       string
	ConfigPath string
	LogPath    string
	BinaryPath string
	Installed  bool
	Running    bool
	PID        int
	Port       int
	State      string
	Detail     string
}

// Manager manages the native auto-start background service for the current OS.
type Manager interface {
	BackendName() string
	ServiceName() string
	ConfigPath() string
	LogPath() string
	Install(ctx context.Context, cfg InstallConfig) (InstallResult, error)
	Uninstall(ctx context.Context) (removed bool, err error)
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Restart(ctx context.Context) error
	Status(ctx context.Context) (Status, error)
}

// DefaultLogPath returns the standard service log file path under dataDir.
func DefaultLogPath(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.GetDataDir()
	}
	return filepath.Join(dataDir, "logs", "service.log")
}

// BootErrLogPath returns the dedicated early-boot/crash stderr capture file path
// alongside logPath (e.g. ~/.agy/logs/service.boot.err), keeping OS service stderr
// separate from the in-process bounded rotating logPath to eliminate double-writes.
func BootErrLogPath(logPath string) string {
	trimmed := strings.TrimSpace(logPath)
	if trimmed == "" {
		trimmed = DefaultLogPath("")
	}
	if strings.Contains(trimmed, `\`) && !strings.Contains(trimmed, "/") {
		idx := strings.LastIndex(trimmed, `\`)
		if idx >= 0 {
			return trimmed[:idx+1] + "service.boot.err"
		}
		return "service.boot.err"
	}
	return filepath.Join(filepath.Dir(trimmed), "service.boot.err")
}

// NormalizeMode validates and normalizes the gateway run mode ("run", "hub", or "node").
func NormalizeMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "run", "standalone", "default":
		return "run", nil
	case "hub":
		return "hub", nil
	case "node":
		return "node", nil
	default:
		return "", fmt.Errorf("invalid service mode %q (expected run, hub, or node)", raw)
	}
}

func containsUnsafeControl(s string) bool {
	for _, r := range s {
		if r == 0 || r == '\r' || r == '\n' {
			return true
		}
	}
	return false
}

// NormalizeInstallConfig fills default paths and validates fields before manifest generation.
func NormalizeInstallConfig(cfg InstallConfig) (InstallConfig, error) {
	mode, err := NormalizeMode(cfg.Mode)
	if err != nil {
		return cfg, err
	}
	cfg.Mode = mode

	if cfg.Port < 0 || cfg.Port > 65535 {
		return cfg, fmt.Errorf("invalid port %d (must be 0..65535)", cfg.Port)
	}

	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = config.GetDataDir()
	}
	if strings.TrimSpace(cfg.LogPath) == "" {
		cfg.LogPath = DefaultLogPath(cfg.DataDir)
	}

	for field, val := range map[string]string{
		"binary":  cfg.BinaryPath,
		"dataDir": cfg.DataDir,
		"logPath": cfg.LogPath,
		"host":    cfg.Host,
		"name":    cfg.Name,
		"hub":     cfg.HubURL,
	} {
		if containsUnsafeControl(val) {
			return cfg, fmt.Errorf("field %s contains invalid control characters", field)
		}
	}
	if strings.TrimSpace(cfg.BinaryPath) == "" {
		return cfg, fmt.Errorf("binary path is required")
	}
	return cfg, nil
}

// BuildServiceArgs constructs the CLI arguments passed to the mgy binary by the OS service manager.
func BuildServiceArgs(cfg InstallConfig, includeLogFile bool) ([]string, error) {
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return nil, err
	}

	args := []string{norm.Mode, "-qr=false"}
	if norm.Port > 0 {
		args = append(args, "-port", strconv.Itoa(norm.Port))
	}
	if h := strings.TrimSpace(norm.Host); h != "" {
		args = append(args, "-host", h)
	}
	if norm.EnableIPv6 {
		args = append(args, "-ipv6")
	}
	if norm.Mode == "hub" && norm.Headless {
		args = append(args, "-headless")
	}
	if (norm.Mode == "hub" || norm.Mode == "node") && strings.TrimSpace(norm.Name) != "" {
		args = append(args, "-name", strings.TrimSpace(norm.Name))
	}
	if norm.Mode == "node" && strings.TrimSpace(norm.HubURL) != "" {
		args = append(args, "-hub", strings.TrimSpace(norm.HubURL))
	}
	if norm.NoDiscovery {
		args = append(args, "-no-discovery")
	}
	if includeLogFile && strings.TrimSpace(norm.LogPath) != "" {
		args = append(args, "-log-file", norm.LogPath)
	}
	return args, nil
}

// ResolveBinaryPath resolves the aggy executable path to register in the service definition.
func ResolveBinaryPath(override string) (string, error) {
	candidate := strings.TrimSpace(override)
	if candidate == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("resolve current executable: %w", err)
		}
		candidate = exe
		if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
			candidate = resolved
		}
		if runtime.GOOS == "windows" {
			candidate = WindowsGatewayPath(candidate)
		}
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve binary path %q: %w", candidate, err)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("binary not accessible at %s: %w", abs, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("binary path is a directory: %s", abs)
	}
	return abs, nil
}

// WindowsGatewayPath resolves current and legacy per-user install locations to
// the executable shared by the service and the self-updater.
func WindowsGatewayPath(exePath string) string {
	switch strings.ToLower(filepath.Base(exePath)) {
	case "aggy.exe", "mgy.exe":
	default:
		return exePath
	}
	// The executable has already passed through EvalSymlinks. Profile and
	// AppData directories may themselves be junctions.
	sameDir := func(dir string) bool {
		if strings.EqualFold(filepath.Dir(exePath), dir) {
			return true
		}
		a, aErr := os.Stat(filepath.Dir(exePath))
		b, bErr := os.Stat(dir)
		return aErr == nil && bErr == nil && os.SameFile(a, b)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		local := filepath.Join(home, ".local", "bin")
		if sameDir(local) {
			return preferWindowsLocalBin(exePath)
		}
	}
	if dir := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); dir != "" {
		apps := filepath.Join(dir, "Microsoft", "WindowsApps")
		if sameDir(apps) {
			return preferWindowsLocalBin(exePath)
		}
	}
	return exePath
}

func preferWindowsLocalBin(exePath string) string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return exePath
	}
	for _, binName := range []string{"aggy.exe", "mgy.exe"} {
		canonical := filepath.Join(home, ".local", "bin", binName)
		if fi, err := os.Lstat(canonical); err == nil && fi.Mode().IsRegular() {
			return canonical
		}
	}
	return exePath
}

// IsInstalled reports whether the native background service is currently registered.
func IsInstalled(ctx context.Context) bool {
	mgr, err := NewManager()
	if err != nil {
		return false
	}
	st, err := mgr.Status(ctx)
	return err == nil && st.Installed
}

// ProbeHealth checks whether a local mgy gateway is answering /healthz on the given port.
func ProbeHealth(port int) (healthy bool, version string) {
	return ProbeHealthWithTimeout(port, 900*time.Millisecond)
}

// ProbeHealthWithTimeout shares one deadline across both loopback families.
func ProbeHealthWithTimeout(port int, timeout time.Duration) (healthy bool, version string) {
	if port <= 0 {
		port = 58900
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	client := &http.Client{
		Transport: localtls.NewLoopbackTransport(),
	}
	defer client.CloseIdleConnections()
	// Service manifests may only tell us the port. An IPv6-only listener
	// cannot be reached through the legacy IPv4 probe.
	hosts := []string{"127.0.0.1", "[::1]"}
	if strings.Trim(strings.TrimSpace(os.Getenv("MULTIGRAVITY_HOST")), "[]") == "::1" {
		hosts[0], hosts[1] = hosts[1], hosts[0]
	}
	for _, host := range hosts {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s:%d/healthz", host, port), nil)
		if err != nil {
			return false, ""
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if ok, version := readHealthResponse(resp); ok {
			return true, version
		}
	}
	return false, ""
}

func readHealthResponse(resp *http.Response) (bool, string) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, ""
	}
	var payload struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err == nil {
		return payload.Status == "ok", strings.TrimSpace(payload.Version)
	}
	return false, ""
}

func tailSingleFile(path string, n int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const maxRead int64 = 512 * 1024
	start := int64(0)
	if fi.Size() > maxRead {
		start = fi.Size() - maxRead
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if start > 0 {
		// Drop the partial first line when seeking into the middle of the file.
		if idx := bytes.IndexByte(raw, '\n'); idx >= 0 {
			raw = raw[idx+1:]
		}
	}

	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, nil
}

// TailLogs reads up to the last n lines from path (bounded to the trailing 512 KiB),
// seamlessly backfilling from path+".1" right after a rotation boundary and surfacing
// non-empty startup/crash diagnostics from BootErrLogPath(path) so recent errors are
// never hidden behind older service.log entries.
func TailLogs(path string, n int) ([]string, error) {
	if n <= 0 {
		n = 80
	}

	var bootLines []string
	bootPath := BootErrLogPath(path)
	if filepath.Clean(bootPath) != filepath.Clean(path) {
		if rawBoot, bErr := tailSingleFile(bootPath, n); bErr == nil {
			for _, bl := range rawBoot {
				if strings.TrimSpace(bl) != "" {
					bootLines = append(bootLines, bl)
				}
			}
		}
	}

	lines, err := tailSingleFile(path, n)
	if err != nil {
		if os.IsNotExist(err) {
			if prev, pErr := tailSingleFile(path+".1", n); pErr == nil {
				return mergeTailWithBootErr(prev, bootLines, n), nil
			}
			if len(bootLines) > 0 {
				return mergeTailWithBootErr(nil, bootLines, n), nil
			}
		}
		return nil, err
	}
	if len(lines) < n {
		need := n - len(lines)
		if prev, pErr := tailSingleFile(path+".1", need); pErr == nil && len(prev) > 0 {
			merged := make([]string, 0, len(prev)+len(lines))
			merged = append(merged, prev...)
			merged = append(merged, lines...)
			lines = merged
		}
	}
	return mergeTailWithBootErr(lines, bootLines, n), nil
}

func mergeTailWithBootErr(mainLines, bootLines []string, n int) []string {
	if len(bootLines) == 0 {
		if len(mainLines) > n {
			return mainLines[len(mainLines)-n:]
		}
		return mainLines
	}
	if len(mainLines) == 0 {
		if len(bootLines) > n {
			return bootLines[len(bootLines)-n:]
		}
		return bootLines
	}
	maxBoot := len(bootLines)
	if n == 1 {
		maxBoot = 1
	} else if maxBoot > n/2 {
		maxBoot = n / 2
	}
	keepBoot := bootLines[len(bootLines)-maxBoot:]
	maxMain := n - len(keepBoot)
	keepMain := mainLines
	if maxMain <= 0 {
		keepMain = nil
	} else if len(keepMain) > maxMain {
		keepMain = keepMain[len(keepMain)-maxMain:]
	}
	out := make([]string, 0, len(keepMain)+len(keepBoot))
	out = append(out, keepMain...)
	out = append(out, keepBoot...)
	return out
}

func drainLogHandle(f *os.File, offset *int64, out io.Writer) error {
	if f == nil {
		return nil
	}
	if _, err := f.Seek(*offset, io.SeekStart); err != nil {
		return nil
	}
	for {
		chunk, err := io.ReadAll(io.LimitReader(f, 1024*1024))
		if len(chunk) > 0 {
			*offset += int64(len(chunk))
			if _, wErr := out.Write(chunk); wErr != nil {
				return wErr
			}
		}
		if err != nil || len(chunk) < 1024*1024 {
			break
		}
	}
	return nil
}

// Preserve a running checksum of the bytes already shown. Ordinary appends only
// hash their new bytes. An equal-size edit needs a full comparison, once per
// changed timestamp. Unchanged files never require content reads.
type logContentAnchor struct {
	modTime    time.Time
	sum        hash.Hash64
	head, tail []byte
}

var logChecksumTable = crc64.MakeTable(crc64.ECMA)

func logChecksum(f *os.File, size int64) hash.Hash64 {
	h := crc64.New(logChecksumTable)
	if _, err := io.CopyN(h, io.NewSectionReader(f, 0, size), size); err != nil {
		return nil
	}
	return h
}

func (a *logContentAnchor) update(f *os.File, fi os.FileInfo, offset int64) {
	if fi != nil {
		a.modTime = fi.ModTime()
	}
	if a.sum == nil {
		a.sum = logChecksum(f, offset)
	}
	// Check boundaries on growth to catch truncate-and-refill between polls.
	n := min(offset, int64(256))
	a.head = make([]byte, n)
	a.tail = make([]byte, n)
	_, _ = f.ReadAt(a.head, 0)
	_, _ = f.ReadAt(a.tail, offset-n)
}

func (a *logContentAnchor) rewritten(f *os.File, fi os.FileInfo, offset int64) bool {
	if fi.Size() < offset {
		return true
	}
	if offset == 0 {
		return false
	}
	if fi.Size() == offset {
		if fi.ModTime().Equal(a.modTime) {
			return false
		}
		sum := logChecksum(f, offset)
		if sum == nil || a.sum == nil || sum.Sum64() != a.sum.Sum64() {
			return true
		}
		a.modTime = fi.ModTime()
		return false
	}
	buf := make([]byte, len(a.head))
	_, err := f.ReadAt(buf, 0)
	if err != nil || !bytes.Equal(buf, a.head) {
		return true
	}
	_, err = f.ReadAt(buf, offset-int64(len(a.tail)))
	return err != nil || !bytes.Equal(buf, a.tail)
}

func (a *logContentAnchor) drain(f *os.File, offset *int64, out io.Writer) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if a.rewritten(f, fi, *offset) {
		*offset = 0
		*a = logContentAnchor{}
	}
	if fi.Size() == *offset {
		return nil
	}
	if a.sum == nil {
		a.sum = logChecksum(f, *offset)
	}
	writer := out
	if a.sum != nil {
		writer = io.MultiWriter(out, a.sum)
	}
	if err := drainLogHandle(f, offset, writer); err != nil {
		return err
	}
	a.update(f, fi, *offset)
	return nil
}

// FollowLogs streams the requested tail and subsequent writes, following both
// in-place edits and replacements by a different file.
func FollowLogs(ctx context.Context, path string, initialLines int, out io.Writer) error {
	var curFile *os.File
	var curInfo os.FileInfo
	var offset int64
	var anchor logContentAnchor

	if f, err := os.Open(path); err == nil {
		if fi, sErr := f.Stat(); sErr == nil {
			curFile = f
			curInfo = fi
			offset = fi.Size()
			anchor.update(curFile, fi, offset)
		} else {
			_ = f.Close()
		}
	}
	defer func() {
		if curFile != nil {
			_ = curFile.Close()
		}
	}()

	lines, err := TailLogs(path, initialLines)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, wErr := fmt.Fprintln(out, line); wErr != nil {
			return wErr
		}
	}

	select {
	case <-ctx.Done():
		return nil
	default:
	}

	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if curFile != nil {
				if err := anchor.drain(curFile, &offset, out); err != nil {
					return err
				}
			}
			pathInfo, err := os.Stat(path)
			if err != nil || (curInfo != nil && os.SameFile(curInfo, pathInfo)) {
				continue
			}
			newFile, err := os.Open(path)
			if err != nil {
				continue
			}
			newInfo, err := newFile.Stat()
			if err != nil {
				_ = newFile.Close()
				continue
			}
			if curFile != nil {
				if err := anchor.drain(curFile, &offset, out); err != nil {
					_ = newFile.Close()
					return err
				}
				_ = curFile.Close()
			}
			curFile, curInfo, offset, anchor = newFile, newInfo, 0, logContentAnchor{}
			if err := anchor.drain(curFile, &offset, out); err != nil {
				return err
			}
		}
	}
}
