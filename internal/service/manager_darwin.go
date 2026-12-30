//go:build darwin

package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/macosapp"
)

type darwinManager struct {
	homeDir   string
	dataDir   string
	plistPath string
	logPath   string
}

// NewManager returns the macOS launchd (LaunchAgent) service manager.
func NewManager() (Manager, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	dataDir := config.GetDataDir()
	return &darwinManager{
		homeDir:   home,
		dataDir:   dataDir,
		plistPath: DarwinPlistPath(home),
		logPath:   DefaultLogPath(dataDir),
	}, nil
}

func (m *darwinManager) BackendName() string { return "macOS launchd (LaunchAgent)" }
func (m *darwinManager) ServiceName() string { return DefaultDarwinLabel }
func (m *darwinManager) ConfigPath() string  { return m.plistPath }
func (m *darwinManager) LogPath() string     { return m.logPath }

func (m *darwinManager) domainTarget() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func (m *darwinManager) Install(ctx context.Context, cfg InstallConfig) (InstallResult, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = m.dataDir
	}
	if strings.TrimSpace(cfg.LogPath) == "" {
		cfg.LogPath = m.logPath
	}
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return InstallResult{}, err
	}
	args, err := BuildServiceArgs(norm, true)
	if err != nil {
		return InstallResult{}, err
	}

	plistContent, err := RenderDarwinPlist(norm, m.homeDir)
	if err != nil {
		return InstallResult{}, err
	}

	if err := os.MkdirAll(filepath.Dir(m.plistPath), 0755); err != nil {
		return InstallResult{}, fmt.Errorf("create LaunchAgents directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(norm.LogPath), 0700); err != nil {
		return InstallResult{}, fmt.Errorf("create log directory: %w", err)
	}

	// Never boot out a label unless its installed launch agent belongs to us.
	previous, err := m.installedService()
	if err != nil {
		return InstallResult{}, err
	}
	if previous.Installed {
		if err := bootoutDarwinService(ctx, m.migrationEnv(), previous.ConfigPath, previous.Name); err != nil {
			return InstallResult{}, err
		}
	}

	tmpPath := m.plistPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(plistContent), 0600); err != nil {
		return InstallResult{}, fmt.Errorf("write LaunchAgent plist: %w", err)
	}
	if err := os.Rename(tmpPath, m.plistPath); err != nil {
		_ = os.Remove(tmpPath)
		return InstallResult{}, fmt.Errorf("install LaunchAgent plist: %w", err)
	}

	started := false
	if !norm.NoStart {
		if err := m.Start(ctx); err != nil {
			return InstallResult{}, err
		}
		started = true
	}

	return InstallResult{
		Backend:    m.BackendName(),
		Name:       m.ServiceName(),
		ConfigPath: m.plistPath,
		LogPath:    norm.LogPath,
		BinaryPath: norm.BinaryPath,
		Args:       args,
		Started:    started,
	}, nil
}

func (m *darwinManager) installedService() (Status, error) {
	path, _, _ := findInstalledDarwinPlist(m.homeDir)
	st := Status{Backend: m.BackendName(), Name: m.ServiceName(), ConfigPath: path, LogPath: m.logPath, State: "not installed"}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	info, err := parseDarwinPlistInspection(raw)
	if err != nil || !isOwnedDarwinPlist(path, m.homeDir, info) {
		return st, ErrForeignService
	}
	st.Installed, st.State, st.Name, st.BinaryPath = true, "stopped", info.label, info.progArgs[0]
	st.Port, _ = extractServicePortAndHTTPModeFromArgs(info.progArgs[1:])
	return st, nil
}

func (m *darwinManager) Uninstall(ctx context.Context) (bool, error) {
	st, err := m.installedService()
	if err != nil || !st.Installed {
		return false, err
	}

	if err := bootoutDarwinService(ctx, m.migrationEnv(), st.ConfigPath, st.Name); err != nil {
		return false, err
	}
	if err := macosapp.ConfigureCodexBridge(ctx, m.dataDir, ""); err != nil {
		return false, fmt.Errorf("restore Codex launch environment: %w", err)
	}
	if err := os.Remove(st.ConfigPath); err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("remove LaunchAgent plist: %w", err)
	}
	return true, nil
}

func resolveDarwinPlistPortAndHTTPCheck(plistPath string) (int, bool) {
	raw, err := os.ReadFile(plistPath)
	if err != nil {
		return extractServicePortAndHTTPModeFromArgs(nil)
	}
	info, err := parseDarwinPlistInspection(raw)
	if err != nil || len(info.progArgs) <= 1 {
		return extractServicePortAndHTTPModeFromArgs(nil)
	}
	return extractServicePortAndHTTPModeFromArgs(info.progArgs[1:])
}

func (m *darwinManager) migrationEnv() MigrationEnv {
	curBin, _ := ResolveBinaryPath("")
	bakBin, targetBin := resolveUpgradeBackupEnv(curBin)
	return MigrationEnv{
		HomeDir:             m.homeDir,
		DataDir:             m.dataDir,
		NewBinaryPath:       curBin,
		UID:                 os.Getuid(),
		RunCmd:              runCmd,
		OldBinaryBackupPath: bakBin,
		TargetBinaryPath:    targetBin,
		VerifyRunning: BuildProductionServiceVerifier(ProductionVerifyOptions{
			BinaryPath: curBin,
			StatusFn:   m.Status,
			RunCmd:     runCmd,
			ResolvePortFn: func() (int, bool) {
				return resolveDarwinPlistPortAndHTTPCheck(m.plistPath)
			},
		}),
	}
}

func (m *darwinManager) Start(ctx context.Context) error {
	_, err := StartDarwinWithMigration(ctx, m.migrationEnv())
	return err
}

func (m *darwinManager) Stop(ctx context.Context) error {
	st, err := m.installedService()
	if err != nil {
		return err
	}
	if !st.Installed {
		return ErrNotInstalled
	}
	return bootoutDarwinService(ctx, m.migrationEnv(), st.ConfigPath, st.Name)
}

func (m *darwinManager) Restart(ctx context.Context) error {
	_, err := RestartDarwinWithMigration(ctx, m.migrationEnv())
	return err
}

func (m *darwinManager) Status(ctx context.Context) (Status, error) {
	st, err := m.installedService()
	if err != nil || !st.Installed {
		return st, err
	}
	if out, err := runCmd(ctx, 5*time.Second, "launchctl", "print", m.domainTarget()+"/"+st.Name); err == nil {
		running, pid, state := parseLaunchctlPrint(out)
		st.Running = running
		st.PID = pid
		if state != "" {
			st.State = state
		}
		st.Detail = "RunAtLoad + KeepAlive"
		return st, nil
	}

	if out, err := runCmd(ctx, 5*time.Second, "launchctl", "list", st.Name); err == nil {
		if pid := parseLaunchctlListPID(out); pid > 0 {
			st.Running = true
			st.PID = pid
			st.State = "running"
		} else {
			st.State = "loaded (idle)"
		}
	}
	st.Detail = "RunAtLoad + KeepAlive"
	return st, nil
}

func runCmd(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).CombinedOutput()
	return string(out), err
}

func parseLaunchctlPrint(out string) (running bool, pid int, state string) {
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "state = ") {
			state = strings.TrimSpace(strings.TrimPrefix(line, "state = "))
			if strings.EqualFold(state, "running") {
				running = true
			}
		} else if strings.HasPrefix(line, "pid = ") {
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "pid = "))); err == nil && n > 0 {
				pid = n
				running = true
			}
		}
	}
	return running, pid, state
}

func parseLaunchctlListPID(out string) int {
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.Contains(line, `"PID"`) {
			parts := strings.Split(line, "=")
			if len(parts) == 2 {
				val := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(parts[1]), ";"))
				if n, err := strconv.Atoi(val); err == nil && n > 0 {
					return n
				}
			}
		}
	}
	return 0
}
