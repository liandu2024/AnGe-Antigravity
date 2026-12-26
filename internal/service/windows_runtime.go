package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// WindowsPlatformOps abstracts Win32 syscalls, registry operations, and external CLI invocations
// so Windows service lifecycle, migration, ownership checks, and rollback run through the exact
// same production controller in both manager_windows.go and cross-platform unit tests.
type WindowsPlatformOps struct {
	RunCmd               CommandRunner
	RunStdout            CommandRunner
	WriteManifest        ManifestWriteFunc
	FileExists           func(path string) bool
	ResolveBinaryPath    func(override string) (string, error)
	IsElevated           func() bool
	ResolveUserID        func(ctx context.Context) (string, error)
	FindConhostPath      func() string
	QueryHKCURun         func(valueName string) (string, bool)
	SetHKCURun           func(valueName, cmdLine string) error
	DeleteHKCURun        func(valueName string) (bool, error)
	FindRunningPIDs      func(ctx context.Context) []int
	StartDetachedProcess func(binPath string, args []string, workDir string) error
	Sleep                func(d time.Duration)
	VerifyRunning        func(ctx context.Context) error
	ProbeHealth          func(port int) (bool, string)
}

func (ops WindowsPlatformOps) withDefaults() WindowsPlatformOps {
	cp := ops
	if cp.WriteManifest == nil {
		cp.WriteManifest = atomicWriteManifestDefault
	}
	if cp.FileExists == nil {
		cp.FileExists = func(p string) bool {
			fi, err := os.Stat(p)
			return err == nil && !fi.IsDir()
		}
	}
	if cp.ResolveBinaryPath == nil {
		cp.ResolveBinaryPath = ResolveBinaryPath
	}
	if cp.IsElevated == nil {
		cp.IsElevated = func() bool { return false }
	}
	if cp.ResolveUserID == nil {
		cp.ResolveUserID = func(_ context.Context) (string, error) {
			return "", fmt.Errorf("ResolveUserID not configured")
		}
	}
	if cp.FindConhostPath == nil {
		cp.FindConhostPath = func() string { return "" }
	}
	if cp.QueryHKCURun == nil {
		cp.QueryHKCURun = func(_ string) (string, bool) { return "", false }
	}
	if cp.SetHKCURun == nil {
		cp.SetHKCURun = func(_, _ string) error { return fmt.Errorf("SetHKCURun not configured") }
	}
	if cp.DeleteHKCURun == nil {
		cp.DeleteHKCURun = func(_ string) (bool, error) { return false, nil }
	}
	if cp.FindRunningPIDs == nil {
		cp.FindRunningPIDs = func(_ context.Context) []int { return nil }
	}
	if cp.StartDetachedProcess == nil {
		cp.StartDetachedProcess = func(_ string, _ []string, _ string) error {
			return fmt.Errorf("StartDetachedProcess not configured")
		}
	}
	if cp.Sleep == nil {
		cp.Sleep = time.Sleep
	}
	if cp.RunStdout == nil {
		cp.RunStdout = cp.RunCmd
	}
	return cp
}

type windowsServiceController struct {
	dataDir       string
	taskName      string
	logPath       string
	activeBackend string
	ops           WindowsPlatformOps
}

func newWindowsServiceController(dataDir, taskName, logPath string, ops WindowsPlatformOps) *windowsServiceController {
	if strings.TrimSpace(taskName) == "" {
		taskName = DefaultWindowsTaskName
	}
	if strings.TrimSpace(logPath) == "" {
		logPath = DefaultLogPath(dataDir)
	}
	return &windowsServiceController{
		dataDir:  dataDir,
		taskName: taskName,
		logPath:  logPath,
		ops:      ops.withDefaults(),
	}
}

func (m *windowsServiceController) BackendName() string {
	if m.activeBackend != "" {
		return m.activeBackend
	}
	return WindowsBackendTaskScheduler
}
func (m *windowsServiceController) ServiceName() string { return m.taskName }
func (m *windowsServiceController) ConfigPath() string  { return `\` + m.taskName }
func (m *windowsServiceController) LogPath() string     { return m.logPath }

func (m *windowsServiceController) combinedRunner() CommandRunner {
	return func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
		if strings.EqualFold(name, "schtasks.exe") && len(args) > 0 && strings.EqualFold(args[0], "/query") {
			if m.ops.RunStdout != nil {
				return m.ops.RunStdout(ctx, timeout, name, args...)
			}
		}
		if strings.EqualFold(name, "powershell.exe") && m.ops.RunStdout != nil {
			return m.ops.RunStdout(ctx, timeout, name, args...)
		}
		if m.ops.RunCmd == nil {
			return "", fmt.Errorf("command runner not configured")
		}
		return m.ops.RunCmd(ctx, timeout, name, args...)
	}
}

func windowsServiceArgs(line string) []string {
	var args []string
	for {
		arg, rest, ok := splitFirstWindowsArg(line)
		if !ok {
			return args
		}
		args = append(args, arg)
		line = rest
	}
}

func (info windowsTaskInspection) serviceArgs() []string {
	if info.viaConhost {
		return windowsServiceArgs(info.argsSuffix)
	}
	return windowsServiceArgs(info.arguments)
}

func (m *windowsServiceController) resolveConfiguredPortAndHTTPMode(ctx context.Context) (int, bool) {
	if _, _, info, err := m.installedTask(ctx); err == nil {
		return extractServicePortAndHTTPModeFromArgs(info.serviceArgs())
	}
	if spec, err := LoadWindowsUserServiceSpec(m.dataDir); err == nil && len(spec.Args) > 0 {
		return extractServicePortAndHTTPModeFromArgs(spec.Args)
	}
	return extractServicePortAndHTTPModeFromArgs(nil)
}

func (m *windowsServiceController) migrationEnv() MigrationEnv {
	curBin, _ := m.ops.ResolveBinaryPath("")
	bakBin, targetBin := resolveUpgradeBackupEnv(curBin)
	verifyFn := m.ops.VerifyRunning
	if verifyFn == nil && (m.ops.ProbeHealth != nil ||
		strings.TrimSpace(os.Getenv("AGY_VERIFY_SERVICE_HEALTH")) == "1" ||
		strings.TrimSpace(os.Getenv("AGY_EXPECTED_VERSION")) != "") {
		verifyFn = BuildProductionServiceVerifier(ProductionVerifyOptions{
			BinaryPath:    curBin,
			StatusFn:      m.Status,
			RunCmd:        m.combinedRunner(),
			ProbeHealthFn: m.ops.ProbeHealth,
			ResolvePortFn: func() (int, bool) {
				return m.resolveConfiguredPortAndHTTPMode(context.Background())
			},
			SleepFn: m.ops.Sleep,
		})
	}
	return MigrationEnv{
		DataDir:             m.dataDir,
		NewBinaryPath:       curBin,
		RunCmd:              m.combinedRunner(),
		WriteManifest:       m.ops.WriteManifest,
		FileExists:          m.ops.FileExists,
		OldBinaryBackupPath: bakBin,
		TargetBinaryPath:    targetBin,
		VerifyRunning:       verifyFn,
		FindRunningPIDs:     m.ops.FindRunningPIDs,
		SleepFn:             m.ops.Sleep,
	}
}

type hkcuRunEntry struct {
	name    string
	cmdLine string
}

func (m *windowsServiceController) existingHKCURunEntries() []hkcuRunEntry {
	var entries []hkcuRunEntry
	seen := make(map[string]struct{}, 2)
	for _, rawName := range []string{m.taskName, LegacyWindowsTaskName} {
		name := strings.TrimSpace(rawName)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if val, ok := m.ops.QueryHKCURun(name); ok {
			entries = append(entries, hkcuRunEntry{name: name, cmdLine: val})
		}
	}
	return entries
}

// Only the active Run value is overwritten during install or migration. The
// original legacy value stays in place until the new service is verified.
func (m *windowsServiceController) restoreHKCU(ctx context.Context, dir string, original []byte, entries []hkcuRunEntry, restart bool) error {
	var err error
	if original != nil {
		err = atomicWriteManifestDefault(WindowsUserServiceSpecPath(dir), original, 0600)
	} else {
		err = RemoveWindowsUserServiceSpec(dir)
	}
	specRestored := err == nil
	current, exists := m.ops.QueryHKCURun(m.taskName)
	hadCurrent := false
	for _, entry := range entries {
		if strings.EqualFold(entry.name, m.taskName) {
			hadCurrent = true
			if !exists || current != entry.cmdLine {
				err = errors.Join(err, m.ops.SetHKCURun(entry.name, entry.cmdLine))
			}
		}
	}
	if !hadCurrent && exists {
		_, delErr := m.ops.DeleteHKCURun(m.taskName)
		err = errors.Join(err, delErr)
	}
	if restart && specRestored {
		err = errors.Join(err, m.startDetachedUserService(ctx))
	}
	return err
}

func (m *windowsServiceController) verifiedHKCU(dir string) (WindowsUserServiceSpec, []byte, []hkcuRunEntry, error) {
	entries := m.existingHKCURunEntries()
	spec, err := LoadWindowsUserServiceSpec(dir)
	if err != nil && !os.IsNotExist(err) || err == nil && !isOwnedWindowsUserSpec(spec) {
		return spec, nil, nil, ErrForeignService
	}
	hasSpec := err == nil
	for _, entry := range entries {
		if !isVerifiedOwnedWindowsRunCommand(entry.cmdLine, hasSpec, spec) {
			return spec, nil, nil, ErrForeignService
		}
	}
	var raw []byte
	if hasSpec {
		raw, err = os.ReadFile(WindowsUserServiceSpecPath(dir))
		if err != nil {
			return spec, nil, nil, err
		}
	}
	return spec, raw, entries, nil
}

// Use the same task priority as start/restart, and keep the selected name for all
// following calls. A foreign task must never fall through to a different backend.
func (m *windowsServiceController) installedTask(ctx context.Context) (string, []byte, windowsTaskInspection, error) {
	name, raw, _, found := queryInstalledWindowsTaskXML(ctx, m.ops.RunStdout)
	if !found {
		return "", nil, windowsTaskInspection{}, ErrNotInstalled
	}
	info, _, err := inspectWindowsTaskXML(raw)
	if err != nil || !isOwnedWindowsTask(name, info) {
		return name, nil, windowsTaskInspection{}, ErrForeignService
	}
	return name, raw, info, nil
}

func queryWindowsTaskStateWithRunner(ctx context.Context, runStdout CommandRunner, taskName string) string {
	name := strings.TrimSpace(taskName)
	if name == "" || runStdout == nil {
		return ""
	}
	encoded := EncodePowerShellCommand(BuildWindowsTaskStateCOMScript(name))
	if out, err := runStdout(ctx, 8*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded); err == nil {
		if state, _, ok := ParseWindowsTaskStateOutput(out); ok {
			return state
		}
	}
	escaped := strings.ReplaceAll(name, "'", "''")
	script := fmt.Sprintf("$ProgressPreference = 'SilentlyContinue'; (Get-ScheduledTask -TaskName '%s' -ErrorAction Stop).State.ToString()", escaped)
	out, err := runStdout(ctx, 8*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	if err != nil {
		return ""
	}
	if state, _, ok := ParseWindowsTaskStateOutput(out); ok {
		return state
	}
	return strings.TrimSpace(out)
}

func (m *windowsServiceController) registerTaskXML(ctx context.Context, cfg InstallConfig, spec WindowsTaskSpec) error {
	xmlText, err := RenderWindowsTaskXML(cfg, spec)
	if err != nil {
		return err
	}
	payload := EncodeUTF16LEWithBOM(xmlText)
	return registerWindowsTaskBytes(ctx, m.ops.RunCmd, m.taskName, payload)
}

func (m *windowsServiceController) Install(ctx context.Context, cfg InstallConfig) (InstallResult, error) {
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

	if err := os.MkdirAll(norm.DataDir, 0700); err != nil {
		return InstallResult{}, fmt.Errorf("create data directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(norm.LogPath), 0700); err != nil {
		return InstallResult{}, fmt.Errorf("create log directory: %w", err)
	}

	conhostPath := m.ops.FindConhostPath()
	elevated := m.ops.IsElevated()
	_, prevSpecBytes, entries, err := m.verifiedHKCU(norm.DataDir)
	if err != nil {
		return InstallResult{}, err
	}
	hadHKCU := len(entries) > 0 || prevSpecBytes != nil
	wasRunning := hadHKCU && len(m.ops.FindRunningPIDs(ctx)) > 0

	note := ""
	usedHKCURun := false

	if elevated {
		userID, uErr := m.ops.ResolveUserID(ctx)
		if uErr != nil {
			return InstallResult{}, uErr
		}
		spec := WindowsTaskSpec{
			UserID:      userID,
			LogonOnly:   norm.WindowsLogonOnly,
			ConhostPath: conhostPath,
		}
		if err := m.registerTaskXML(ctx, norm, spec); err != nil {
			if !norm.WindowsLogonOnly {
				fallbackSpec := WindowsTaskSpec{
					UserID:      userID,
					LogonOnly:   true,
					ConhostPath: conhostPath,
				}
				if fbErr := m.registerTaskXML(ctx, norm, fallbackSpec); fbErr != nil {
					return InstallResult{}, fmt.Errorf("register scheduled task failed (S4U: %v; Interactive fallback: %v)", err, fbErr)
				}
				note = "S4U registration was rejected by Windows account policy; automatically fell back to Interactive AtLogOn (headless)."
			} else {
				return InstallResult{}, err
			}
		}
	} else {
		var taskErr error
		if userID, uErr := m.ops.ResolveUserID(ctx); uErr == nil {
			userTaskSpec := WindowsTaskSpec{
				UserID:         userID,
				LogonOnly:      true,
				ConhostPath:    conhostPath,
				LeastPrivilege: true,
			}
			taskErr = m.registerTaskXML(ctx, norm, userTaskSpec)
		} else {
			taskErr = uErr
		}

		if taskErr == nil {
			note = "Standard-user mode: installed via Task Scheduler (LeastPrivilege + AtLogOn headless, no Admin required). Run as Administrator for pre-logon S4U startup."
		} else {
			if _, _, _, found := queryInstalledWindowsTaskXML(ctx, m.ops.RunStdout); found {
				return InstallResult{}, fmt.Errorf("%w: existing elevated scheduled task cannot be updated without Administrator rights (%v)", ErrElevationRequired, taskErr)
			}

			cmdLine, _, cErr := BuildWindowsRunCommandLine(norm, conhostPath)
			if cErr != nil {
				return InstallResult{}, cErr
			}
			userSpec := WindowsUserServiceSpec{
				Backend:     WindowsBackendHKCURun,
				Name:        m.taskName,
				Managed:     true,
				BinaryPath:  norm.BinaryPath,
				Args:        args,
				DataDir:     norm.DataDir,
				LogPath:     norm.LogPath,
				ConhostPath: conhostPath,
				CommandLine: cmdLine,
			}
			if wasRunning && !norm.NoStart {
				if err := m.stopDetachedUserService(ctx); err != nil {
					return InstallResult{}, err
				}
			}
			if err := SaveWindowsUserServiceSpec(norm.DataDir, userSpec); err != nil {
				return InstallResult{}, errors.Join(err, m.restoreHKCU(ctx, norm.DataDir, prevSpecBytes, entries, wasRunning && !norm.NoStart))
			}
			if err := m.ops.SetHKCURun(m.taskName, cmdLine); err != nil {
				installErr := fmt.Errorf("zero-admin install failed (Task Scheduler: %v; HKCU Run fallback: %w)", taskErr, err)
				return InstallResult{}, errors.Join(installErr, m.restoreHKCU(ctx, norm.DataDir, prevSpecBytes, entries, wasRunning && !norm.NoStart))
			}
			usedHKCURun = true
			note = "Standard-user mode: Task Scheduler creation was restricted; automatically registered via HKCU Run (headless AtLogOn, no Admin required)."
		}
	}

	if usedHKCURun {
		m.activeBackend = WindowsBackendHKCURun
	} else {
		m.activeBackend = WindowsBackendTaskScheduler
	}

	if !usedHKCURun && hadHKCU {
		// Preserve the previous spec until the old HKCU process has exited.
		if wasRunning && !norm.NoStart {
			if err := m.stopDetachedUserService(ctx); err != nil {
				return InstallResult{}, err
			}
		}
		if err := RemoveWindowsUserServiceSpec(norm.DataDir); err != nil {
			return InstallResult{}, err
		}
	}
	if !norm.NoStart {
		if usedHKCURun {
			if err := m.startDetachedUserService(ctx); err != nil {
				return InstallResult{}, errors.Join(err, m.restoreHKCU(ctx, norm.DataDir, prevSpecBytes, entries, wasRunning))
			}
			if verify := m.migrationEnv().VerifyRunning; verify != nil {
				if err := verify(ctx); err != nil {
					stopErr := m.stopDetachedUserService(ctx)
					return InstallResult{}, errors.Join(err, stopErr, m.restoreHKCU(ctx, norm.DataDir, prevSpecBytes, entries, wasRunning))
				}
			}
		} else {
			if m.ops.RunCmd != nil {
				_, _ = m.ops.RunCmd(ctx, 8*time.Second, "schtasks.exe", "/end", "/tn", m.taskName)
			}
			m.ops.Sleep(300 * time.Millisecond)
			if err := m.Start(ctx); err != nil {
				return InstallResult{}, err
			}
		}
	}
	for _, entry := range entries {
		if !usedHKCURun || !strings.EqualFold(entry.name, m.taskName) {
			if _, err := m.ops.DeleteHKCURun(entry.name); err != nil {
				return InstallResult{}, fmt.Errorf("remove previous HKCU Run entry: %w", err)
			}
		}
	}

	cfgPath := m.ConfigPath()
	backendName := WindowsBackendTaskScheduler
	if usedHKCURun {
		cfgPath = DefaultWindowsRunRegKey + `\` + m.taskName
		backendName = WindowsBackendHKCURun
	}

	return InstallResult{
		Backend:    backendName,
		Name:       m.ServiceName(),
		ConfigPath: cfgPath,
		LogPath:    norm.LogPath,
		BinaryPath: norm.BinaryPath,
		Args:       args,
		Started:    !norm.NoStart,
		Note:       note,
	}, nil
}

func extractWindowsRunExecutable(cmdLine string) (binTok string, argsRest string, ok bool) {
	trimmed := strings.TrimSpace(cmdLine)
	if trimmed == "" {
		return "", "", false
	}
	firstTok, rest, okFirst := splitFirstWindowsArg(trimmed)
	if !okFirst || strings.TrimSpace(firstTok) == "" {
		return "", "", false
	}
	if strings.EqualFold(crossBaseName(firstTok), "conhost.exe") {
		hTok, afterH, okH := splitFirstWindowsArg(rest)
		if !okH || !strings.EqualFold(hTok, "--headless") {
			return "", "", false
		}
		bTok, afterB, okB := splitFirstWindowsArg(afterH)
		if !okB || strings.TrimSpace(bTok) == "" {
			return "", "", false
		}
		return bTok, afterB, true
	}
	return firstTok, rest, true
}

func isVerifiedOwnedWindowsRunCommand(cmdLine string, hasSpec bool, spec WindowsUserServiceSpec) bool {
	bin, args, ok := extractWindowsRunExecutable(cmdLine)
	if !ok || !hasGatewayServiceArgs(strings.Fields(args)) {
		return false
	}
	if hasSpec {
		// A current command that disagrees with a saved installation must never fall
		// back to filename heuristics, even if both programs are called aggy.exe.
		if normalizeWindowsComparablePath(bin) != normalizeWindowsComparablePath(spec.BinaryPath) {
			return false
		}
		if saved := strings.TrimSpace(spec.CommandLine); saved != "" {
			_, savedArgs, ok := extractWindowsRunExecutable(saved)
			return ok && strings.TrimSpace(savedArgs) == strings.TrimSpace(args)
		}
		return true
	}
	return isExclusiveProjectBinaryName(bin) ||
		(isLegacyProjectBinaryName(bin) && (hasProjectPathFingerprint(args) || hasProjectPathFingerprint(bin)))
}

func (m *windowsServiceController) Uninstall(ctx context.Context) (bool, error) {
	taskName, _, _, taskErr := m.installedTask(ctx)
	if taskErr != nil && !errors.Is(taskErr, ErrNotInstalled) {
		return false, taskErr
	}
	hasTask := taskErr == nil

	_, original, hkcuEntries, err := m.verifiedHKCU(m.dataDir)
	if err != nil {
		return false, err
	}
	hasHKCU := len(hkcuEntries) > 0
	hasSpec := original != nil
	if !hasTask && !hasHKCU && !hasSpec {
		return false, nil
	}

	removedAny := false
	if hasHKCU || hasSpec {
		m.activeBackend = WindowsBackendHKCURun
		if !hasTask {
			if err := m.stopDetachedUserService(ctx); err != nil {
				return false, err
			}
		}
		for _, entry := range hkcuEntries {
			if deleted, err := m.ops.DeleteHKCURun(entry.name); err != nil {
				return removedAny, fmt.Errorf("remove HKCU Run entry %s failed: %w", entry.name, err)
			} else if deleted {
				removedAny = true
			}
		}
		if err := RemoveWindowsUserServiceSpec(m.dataDir); err != nil {
			return removedAny, err
		}
		removedAny = removedAny || hasSpec
	}

	if hasTask {
		m.activeBackend = WindowsBackendTaskScheduler
		if err := m.stopInstalledTask(ctx, taskName); err != nil {
			return removedAny, err
		}
		out, err := m.ops.RunCmd(ctx, 12*time.Second, "schtasks.exe", "/delete", "/tn", taskName, "/f")
		if err != nil {
			if !m.ops.IsElevated() {
				return removedAny, fmt.Errorf("%w: schtasks /delete failed: %v (%s)", ErrElevationRequired, err, strings.TrimSpace(out))
			}
			return removedAny, fmt.Errorf("schtasks /delete failed: %w (%s)", err, strings.TrimSpace(out))
		}
		removedAny = true
	}
	return removedAny, nil
}

func (m *windowsServiceController) Start(ctx context.Context) error {
	return m.startOrRestart(ctx, false)
}

func (m *windowsServiceController) Restart(ctx context.Context) error {
	return m.startOrRestart(ctx, true)
}

func (m *windowsServiceController) startOrRestart(ctx context.Context, isRestart bool) error {
	mEnv := m.migrationEnv()
	if _, _, _, found := queryInstalledWindowsTaskXML(ctx, mEnv.RunCmd); found {
		m.activeBackend = WindowsBackendTaskScheduler
		var err error
		if isRestart {
			_, err = RestartWindowsWithMigration(ctx, mEnv)
		} else {
			_, err = StartWindowsWithMigration(ctx, mEnv)
		}
		if err != nil {
			if !m.ops.IsElevated() && !errors.Is(err, ErrForeignService) && !errors.Is(err, ErrNotInstalled) {
				return fmt.Errorf("%w: scheduled task operation failed: %v", ErrElevationRequired, err)
			}
			return err
		}
		return nil
	}

	loadedSpec, origSpecBytes, entries, err := m.verifiedHKCU(m.dataDir)
	if err != nil {
		return err
	}
	hadOrigSpec := origSpecBytes != nil
	if len(entries) == 0 && !hadOrigSpec {
		return ErrNotInstalled
	}

	m.activeBackend = WindowsBackendHKCURun
	wasRunning := len(m.ops.FindRunningPIDs(ctx)) > 0
	needMigration := hadOrigSpec && shouldMigrateBinaryPath(loadedSpec.BinaryPath, mEnv.NewBinaryPath, m.ops.FileExists)
	// FindRunningPIDs resolves its expected image from the live spec on every
	// poll. Keep the original spec in place until the old process has exited.
	if isRestart || (needMigration && wasRunning) {
		if err := m.stopDetachedUserService(ctx); err != nil {
			return err
		}
		m.ops.Sleep(250 * time.Millisecond)
	}

	migrated := false
	if needMigration {
		rep, err := MigrateWindowsUserServiceSpecIfNeeded(m.dataDir, mEnv.NewBinaryPath, m.ops.FileExists, m.ops.SetHKCURun)
		if err != nil {
			if wasRunning {
				return errors.Join(err, m.startDetachedUserService(ctx))
			}
			return err
		}
		migrated = rep.Migrated
	}

	rollback := func(cause error) error {
		if !migrated {
			return cause
		}
		restoreBinaryBackupIfConfigured(mEnv)
		return errors.Join(cause, m.restoreHKCU(ctx, m.dataDir, origSpecBytes, entries, wasRunning))
	}
	if err := m.startDetachedUserService(ctx); err != nil {
		return rollback(err)
	}
	if mEnv.VerifyRunning != nil {
		if vErr := mEnv.VerifyRunning(ctx); vErr != nil {
			if migrated {
				vErr = errors.Join(vErr, m.stopDetachedUserService(ctx))
			}
			return rollback(vErr)
		}
	}
	// Remove a verified legacy entry only after the replacement is healthy.
	if migrated {
		for _, entry := range entries {
			if strings.EqualFold(entry.name, LegacyWindowsTaskName) {
				if _, err := m.ops.DeleteHKCURun(entry.name); err != nil {
					return fmt.Errorf("remove legacy HKCU Run entry: %w", err)
				}
			}
		}
	}
	return nil
}

func (m *windowsServiceController) stopInstalledTask(ctx context.Context, taskName string) error {
	if m.ops.RunCmd == nil {
		return errors.New("cannot stop scheduled task: command runner not configured")
	}
	err := stopWindowsScheduledTaskAndVerifyExited(ctx, m.combinedRunner(), m.ops.FindRunningPIDs, taskName, m.ops.Sleep)
	if err != nil && !m.ops.IsElevated() && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrElevationRequired, err)
	}
	return err
}

func (m *windowsServiceController) Stop(ctx context.Context) error {
	taskName, _, _, taskErr := m.installedTask(ctx)
	if taskErr != nil && !errors.Is(taskErr, ErrNotInstalled) {
		return taskErr
	}
	if taskErr == nil {
		m.activeBackend = WindowsBackendTaskScheduler
		return m.stopInstalledTask(ctx, taskName)
	}
	_, original, entries, err := m.verifiedHKCU(m.dataDir)
	if err != nil {
		return err
	}
	if len(entries) > 0 || original != nil {
		m.activeBackend = WindowsBackendHKCURun
		return m.stopDetachedUserService(ctx)
	}
	return ErrNotInstalled
}

func (m *windowsServiceController) Status(ctx context.Context) (Status, error) {
	st := Status{
		Backend:    WindowsBackendTaskScheduler,
		Name:       m.ServiceName(),
		ConfigPath: m.ConfigPath(),
		LogPath:    m.logPath,
		State:      "not installed",
	}

	taskName, rawXML, info, err := m.installedTask(ctx)
	if err != nil && !errors.Is(err, ErrNotInstalled) {
		return st, err
	}
	if err == nil {
		st.Name, st.ConfigPath = taskName, `\`+taskName
		st.BinaryPath = info.gatewayBin
		st.Port, _ = extractServicePortAndHTTPModeFromArgs(info.serviceArgs())
		m.activeBackend = WindowsBackendTaskScheduler
		st.Installed = true
		st.State = "Ready"

		if meta, pErr := ParseWindowsTaskXMLMetadata(rawXML); pErr == nil {
			var parts []string
			if meta.LogonType != "" {
				parts = append(parts, meta.LogonType)
			}
			if meta.RunLevel != "" {
				parts = append(parts, meta.RunLevel)
			}
			switch {
			case meta.HasBootTrigger && meta.HasLogonTrigger:
				parts = append(parts, "Boot+Logon")
			case meta.HasBootTrigger:
				parts = append(parts, "Boot")
			case meta.HasLogonTrigger:
				parts = append(parts, "Logon")
			}
			st.Detail = strings.Join(parts, " · ")
		}

		if state := queryWindowsTaskStateWithRunner(ctx, m.ops.RunStdout, taskName); state != "" {
			st.State = state
			st.Running = strings.EqualFold(state, "Running")
		}

		if st.Running {
			if pids := m.ops.FindRunningPIDs(ctx); len(pids) > 0 {
				st.PID = pids[0]
			}
		}
		return st, nil
	}

	if entries := m.existingHKCURunEntries(); len(entries) > 0 {
		entry := entries[0]
		spec, specErr := LoadWindowsUserServiceSpec(m.dataDir)
		if (specErr != nil && !os.IsNotExist(specErr)) || (specErr == nil && !isOwnedWindowsUserSpec(spec)) ||
			!isVerifiedOwnedWindowsRunCommand(entry.cmdLine, specErr == nil, spec) {
			return st, ErrForeignService
		}
		m.activeBackend = WindowsBackendHKCURun
		st.Backend = WindowsBackendHKCURun
		st.Name = entry.name
		st.ConfigPath = DefaultWindowsRunRegKey + `\` + entry.name
		st.Installed = true
		st.State = "Ready"
		st.Detail = "CurrentUser · Zero-Admin · AtLogOn (headless)"
		bin, args, _ := extractWindowsRunExecutable(entry.cmdLine)
		st.BinaryPath = bin
		st.Port, _ = extractServicePortAndHTTPModeFromArgs(windowsServiceArgs(args))
		if spec.LogPath != "" {
			st.LogPath = spec.LogPath
		}

		if pids := m.ops.FindRunningPIDs(ctx); len(pids) > 0 {
			st.Running = true
			st.PID = pids[0]
			st.State = "Running"
		}
		return st, nil
	}

	return st, nil
}

func (m *windowsServiceController) startDetachedUserService(ctx context.Context) error {
	if len(m.ops.FindRunningPIDs(ctx)) > 0 {
		return nil
	}

	spec, err := LoadWindowsUserServiceSpec(m.dataDir)
	if err != nil || strings.TrimSpace(spec.BinaryPath) == "" {
		binPath, bErr := m.ops.ResolveBinaryPath("")
		if bErr != nil {
			return fmt.Errorf("resolve binary for HKCU Run service: %w", bErr)
		}
		norm, nErr := NormalizeInstallConfig(InstallConfig{
			BinaryPath: binPath,
			DataDir:    m.dataDir,
			LogPath:    m.logPath,
		})
		if nErr != nil {
			return nErr
		}
		svcArgs, aErr := BuildServiceArgs(norm, true)
		if aErr != nil {
			return aErr
		}
		spec = WindowsUserServiceSpec{
			BinaryPath: norm.BinaryPath,
			Args:       svcArgs,
			DataDir:    norm.DataDir,
			LogPath:    norm.LogPath,
		}
	}

	if spec.DataDir != "" {
		_ = os.MkdirAll(spec.DataDir, 0700)
	}
	if spec.LogPath != "" {
		_ = os.MkdirAll(filepath.Dir(spec.LogPath), 0700)
	}

	if err := m.ops.StartDetachedProcess(spec.BinaryPath, spec.Args, spec.DataDir); err != nil {
		return fmt.Errorf("start detached background gateway: %w", err)
	}
	return nil
}

func (m *windowsServiceController) stopDetachedUserService(ctx context.Context) error {
	pids := m.ops.FindRunningPIDs(ctx)
	if len(pids) == 0 {
		return nil
	}
	if m.ops.RunCmd == nil {
		return fmt.Errorf("cannot stop running Windows service PIDs %v: command runner not configured", pids)
	}
	var lastKillErr error
	var lastKillOut string
	for _, pid := range pids {
		if out, err := m.ops.RunCmd(ctx, 8*time.Second, "taskkill.exe", "/pid", strconv.Itoa(pid), "/f"); err != nil {
			lastKillErr = err
			lastKillOut = strings.TrimSpace(out)
		}
	}
	if lastKillErr != nil {
		if remaining := m.ops.FindRunningPIDs(ctx); len(remaining) > 0 {
			return fmt.Errorf("failed to stop Windows background service PIDs %v: %w (%s)", remaining, lastKillErr, lastKillOut)
		}
		return nil
	}
	deadline := time.Now().Add(4 * time.Second)
	for polls := 0; polls < 16 && time.Now().Before(deadline); polls++ {
		if len(m.ops.FindRunningPIDs(ctx)) == 0 {
			return nil
		}
		m.ops.Sleep(250 * time.Millisecond)
	}
	if remaining := m.ops.FindRunningPIDs(ctx); len(remaining) > 0 {
		return fmt.Errorf("timed out waiting for Windows background service PIDs %v to exit", remaining)
	}
	return nil
}

// WindowsProcessInfo captures process identity metadata used to distinguish owned gateway
// service instances from unrelated same-named processes on Windows.
type WindowsProcessInfo struct {
	PID            int
	Name           string
	ExecutablePath string
	CommandLine    string
}

func normalizeWindowsComparablePath(p string) string {
	trimmed := strings.Trim(strings.TrimSpace(p), "\"")
	if trimmed == "" {
		return ""
	}
	return strings.ToLower(strings.ReplaceAll(filepath.Clean(trimmed), "/", `\`))
}

// ParseWindowsCIMProcessOutput parses tab-separated `PID<TAB>Name<TAB>ExecutablePath<TAB>CommandLine` rows
// emitted by PowerShell Get-CimInstance Win32_Process.
func ParseWindowsCIMProcessOutput(out string) []WindowsProcessInfo {
	var list []WindowsProcessInfo
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 4)
		if len(parts) < 2 {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || pid <= 0 {
			continue
		}
		info := WindowsProcessInfo{
			PID:  pid,
			Name: strings.TrimSpace(parts[1]),
		}
		if len(parts) >= 3 {
			info.ExecutablePath = strings.TrimSpace(parts[2])
		}
		if len(parts) == 4 {
			info.CommandLine = strings.TrimSpace(parts[3])
		}
		list = append(list, info)
	}
	return list
}

// FilterOwnedWindowsServiceProcesses requires agreement between the current
// executable path, the registered binary and the gateway startup arguments.
func FilterOwnedWindowsServiceProcesses(selfPID int, expectedBinaryPath, _ string, procs []WindowsProcessInfo) []int {
	want := normalizeWindowsComparablePath(expectedBinaryPath)
	if want == "" {
		return nil
	}
	var pids []int
	for _, p := range procs {
		if p.PID <= 0 || p.PID == selfPID || normalizeWindowsComparablePath(p.ExecutablePath) != want {
			continue
		}
		bin, args, ok := splitFirstWindowsArg(p.CommandLine)
		if ok && normalizeWindowsComparablePath(bin) == want && hasGatewayServiceArgs(strings.Fields(args)) {
			pids = append(pids, p.PID)
		}
	}
	return pids
}
