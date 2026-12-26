//go:build linux

package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
)

type linuxManager struct {
	homeDir  string
	dataDir  string
	unitPath string
	logPath  string
}

// NewManager returns the Linux systemd (--user) service manager.
func NewManager() (Manager, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	dataDir := config.GetDataDir()
	return &linuxManager{
		homeDir:  home,
		dataDir:  dataDir,
		unitPath: LinuxUnitPath(home),
		logPath:  DefaultLogPath(dataDir),
	}, nil
}

func (m *linuxManager) BackendName() string { return "Linux systemd (--user)" }
func (m *linuxManager) ServiceName() string { return DefaultLinuxUnit }
func (m *linuxManager) ConfigPath() string  { return m.unitPath }
func (m *linuxManager) LogPath() string     { return m.logPath }

func (m *linuxManager) Install(ctx context.Context, cfg InstallConfig) (InstallResult, error) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return InstallResult{}, fmt.Errorf("systemctl not found in PATH: %w", err)
	}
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

	unitContent, err := RenderLinuxUnit(norm, m.homeDir)
	if err != nil {
		return InstallResult{}, err
	}

	if err := os.MkdirAll(filepath.Dir(m.unitPath), 0755); err != nil {
		return InstallResult{}, fmt.Errorf("create systemd user directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(norm.LogPath), 0700); err != nil {
		return InstallResult{}, fmt.Errorf("create log directory: %w", err)
	}

	if _, err := m.installedService(); err != nil {
		return InstallResult{}, err
	}
	tmpPath := m.unitPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(unitContent), 0600); err != nil {
		return InstallResult{}, fmt.Errorf("write systemd unit: %w", err)
	}
	if err := os.Rename(tmpPath, m.unitPath); err != nil {
		_ = os.Remove(tmpPath)
		return InstallResult{}, fmt.Errorf("install systemd unit: %w", err)
	}

	if out, err := runSystemctl(ctx, "daemon-reload"); err != nil {
		return InstallResult{}, fmt.Errorf("systemctl --user daemon-reload failed: %w (%s)", err, strings.TrimSpace(out))
	}

	started := false
	if norm.NoStart {
		if out, err := runSystemctl(ctx, "enable", DefaultLinuxUnit); err != nil {
			return InstallResult{}, fmt.Errorf("systemctl --user enable failed: %w (%s)", err, strings.TrimSpace(out))
		}
	} else {
		if out, err := runSystemctl(ctx, "enable", "--now", DefaultLinuxUnit); err != nil {
			return InstallResult{}, fmt.Errorf("systemctl --user enable --now failed: %w (%s)", err, strings.TrimSpace(out))
		}
		// Ensure updated flags/binary take effect even if unit was already active.
		_, _ = runSystemctl(ctx, "restart", DefaultLinuxUnit)
		started = true
	}

	note := ""
	if u, err := user.Current(); err == nil && u.Username != "" {
		lingerPath := filepath.Join("/var/lib/systemd/linger", u.Username)
		if _, err := os.Stat(lingerPath); os.IsNotExist(err) {
			note = fmt.Sprintf("For boot-before-login persistence on headless servers, run: loginctl enable-linger %s", u.Username)
		}
	}

	return InstallResult{
		Backend:    m.BackendName(),
		Name:       m.ServiceName(),
		ConfigPath: m.unitPath,
		LogPath:    norm.LogPath,
		BinaryPath: norm.BinaryPath,
		Args:       args,
		Started:    started,
		Note:       note,
	}, nil
}

func (m *linuxManager) installedService() (Status, error) {
	path, unit, _, _ := findInstalledLinuxUnit(m.homeDir)
	st := Status{Backend: m.BackendName(), Name: unit, ConfigPath: path, LogPath: m.logPath, State: "not installed"}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	bin, owned := isOwnedLinuxUnit(path, m.homeDir, string(raw))
	if !owned {
		return st, ErrForeignService
	}
	st.Installed, st.State, st.BinaryPath = true, "inactive", bin
	st.Port, _ = linuxUnitPortAndHTTPCheck(raw)
	return st, nil
}

func (m *linuxManager) Uninstall(ctx context.Context) (bool, error) {
	st, err := m.installedService()
	if err != nil || !st.Installed {
		return false, err
	}
	if out, err := runSystemctl(ctx, "disable", "--now", st.Name); err != nil {
		return false, fmt.Errorf("disable %s: %w (%s)", st.Name, err, strings.TrimSpace(out))
	}
	if err := os.Remove(st.ConfigPath); err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("remove systemd unit: %w", err)
	}
	_, err = runSystemctl(ctx, "daemon-reload")
	return true, err
}

func resolveLinuxUnitPortAndHTTPCheck(unitPath string) (int, bool) {
	raw, err := os.ReadFile(unitPath)
	if err != nil {
		return extractServicePortAndHTTPModeFromArgs(nil)
	}
	return linuxUnitPortAndHTTPCheck(raw)
}

func linuxUnitPortAndHTTPCheck(raw []byte) (int, bool) {
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "ExecStart=") {
			if _, rest, ok := splitSystemdExecStartValue(strings.TrimPrefix(line, "ExecStart=")); ok {
				return extractServicePortAndHTTPModeFromArgs(strings.Fields(rest))
			}
		}
	}
	return extractServicePortAndHTTPModeFromArgs(nil)
}

func (m *linuxManager) verifyRollback(ctx context.Context, unit, binary string, active, enabled bool) error {
	st, err := m.Status(ctx)
	if err != nil {
		return err
	}
	if !st.Installed || st.Name != unit || st.BinaryPath != binary || st.Running != active ||
		isLinuxUnitEnabled(ctx, m.migrationEnv(), unit) != enabled {
		return fmt.Errorf("rollback did not restore %s (active=%t, enabled=%t, binary=%s)", unit, active, enabled, binary)
	}
	if active {
		actual, err := os.Stat(fmt.Sprintf("/proc/%d/exe", st.PID))
		if err != nil {
			return err
		}
		expected, err := os.Stat(binary)
		if err != nil {
			return err
		}
		if !os.SameFile(actual, expected) {
			return fmt.Errorf("rollback PID %d does not run %s", st.PID, binary)
		}
	}
	return nil
}

func (m *linuxManager) migrationEnv() MigrationEnv {
	curBin, _ := ResolveBinaryPath("")
	bakBin, targetBin := resolveUpgradeBackupEnv(curBin)
	runner := func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
		cctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		out, err := exec.CommandContext(cctx, name, args...).CombinedOutput()
		return string(out), err
	}
	return MigrationEnv{
		HomeDir:             m.homeDir,
		DataDir:             m.dataDir,
		NewBinaryPath:       curBin,
		RunCmd:              runner,
		OldBinaryBackupPath: bakBin,
		TargetBinaryPath:    targetBin,
		VerifyRestoredLinux: m.verifyRollback,
		VerifyRunning: BuildProductionServiceVerifier(ProductionVerifyOptions{
			BinaryPath: curBin,
			StatusFn:   m.Status,
			RunCmd:     runner,
			ResolvePortFn: func() (int, bool) {
				return resolveLinuxUnitPortAndHTTPCheck(m.unitPath)
			},
		}),
	}
}

func (m *linuxManager) Start(ctx context.Context) error {
	_, err := StartLinuxWithMigration(ctx, m.migrationEnv())
	return err
}

func (m *linuxManager) Stop(ctx context.Context) error {
	st, err := m.installedService()
	if err != nil {
		return err
	}
	if !st.Installed {
		return ErrNotInstalled
	}
	if out, err := runSystemctl(ctx, "stop", st.Name); err != nil {
		return fmt.Errorf("systemctl --user stop failed: %w (%s)", err, strings.TrimSpace(out))
	}
	return nil
}

func (m *linuxManager) Restart(ctx context.Context) error {
	_, err := RestartLinuxWithMigration(ctx, m.migrationEnv())
	return err
}

func (m *linuxManager) Status(ctx context.Context) (Status, error) {
	st, err := m.installedService()
	if err != nil || !st.Installed {
		return st, err
	}
	out, err := runSystemctl(ctx, "show", "--no-pager",
		"-p", "ActiveState",
		"-p", "SubState",
		"-p", "MainPID",
		"-p", "UnitFileState",
		st.Name)
	if err == nil {
		var activeState, subState, unitState string
		for _, line := range strings.Split(out, "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			switch k {
			case "ActiveState":
				activeState = v
			case "SubState":
				subState = v
			case "MainPID":
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					st.PID = n
				}
			case "UnitFileState":
				unitState = v
			}
		}
		if activeState != "" {
			st.State = activeState
			if subState != "" {
				st.State = fmt.Sprintf("%s (%s)", activeState, subState)
			}
			st.Running = activeState == "active" && st.PID > 0
		}
		if unitState != "" {
			st.Detail = "unit=" + unitState + ", Restart=always"
		}
	}
	return st, nil
}

func runSystemctl(ctx context.Context, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	fullArgs := append([]string{"--user"}, args...)
	out, err := exec.CommandContext(cctx, "systemctl", fullArgs...).CombinedOutput()
	return string(out), err
}
