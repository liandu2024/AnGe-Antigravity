//go:build windows

package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/procutil"
)

const (
	winCreateNoWindow                 = 0x08000000
	winCreateNewProcessGroup          = 0x00000200
	winDetachedProcess                = 0x00000008
	winErrorFileNotFound              = 2
	winProcessQueryLimitedInformation = 0x1000
)

var (
	modShell32Service   = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdminFn = modShell32Service.NewProc("IsUserAnAdmin")

	modAdvapi32Service  = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW = modAdvapi32Service.NewProc("RegCreateKeyExW")
	procRegSetValueExW  = modAdvapi32Service.NewProc("RegSetValueExW")
	procRegDeleteValueW = modAdvapi32Service.NewProc("RegDeleteValueW")

	modKernel32Service             = syscall.NewLazyDLL("kernel32.dll")
	procQueryFullProcessImageNameW = modKernel32Service.NewProc("QueryFullProcessImageNameW")
)

// NewManager returns the Windows background service manager (Task Scheduler + zero-admin HKCU Run fallback),
// backed by the shared windowsServiceController used in cross-platform R02 lifecycle tests.
func NewManager() (Manager, error) {
	dataDir := config.GetDataDir()
	return newWindowsServiceController(
		dataDir,
		DefaultWindowsTaskName,
		DefaultLogPath(dataDir),
		WindowsPlatformOps{
			RunCmd:               runHiddenCmd,
			RunStdout:            runHiddenStdout,
			WriteManifest:        atomicWriteManifestDefault,
			ResolveBinaryPath:    ResolveBinaryPath,
			IsElevated:           isWindowsElevated,
			ResolveUserID:        resolveWindowsUserID,
			FindConhostPath:      findConhostPath,
			QueryHKCURun:         queryHKCURunValue,
			SetHKCURun:           setHKCURunValue,
			DeleteHKCURun:        deleteHKCURunValue,
			FindRunningPIDs:      func(ctx context.Context) []int { return findOwnedMgyPIDs(ctx, dataDir) },
			StartDetachedProcess: startDetachedWindowsProcess,
			Sleep:                time.Sleep,
			ProbeHealth:          ProbeHealth,
		},
	), nil
}

func startDetachedWindowsProcess(binPath string, args []string, workDir string) error {
	cmd := exec.Command(binPath, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow | winCreateNewProcessGroup | winDetachedProcess,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func isWindowsElevated() bool {
	if procIsUserAnAdminFn.Find() != nil {
		return false
	}
	r, _, _ := procIsUserAnAdminFn.Call()
	return r != 0
}

func resolveWindowsUserID(ctx context.Context) (string, error) {
	if u, err := user.Current(); err == nil && strings.TrimSpace(u.Username) != "" {
		return strings.TrimSpace(u.Username), nil
	}
	out, err := runHiddenCmd(ctx, 5*time.Second, "whoami.exe")
	if err == nil {
		if trimmed := strings.TrimSpace(out); trimmed != "" {
			return trimmed, nil
		}
	}
	if domain, name := strings.TrimSpace(os.Getenv("USERDOMAIN")), strings.TrimSpace(os.Getenv("USERNAME")); name != "" {
		if domain != "" {
			return domain + `\` + name, nil
		}
		return name, nil
	}
	return "", fmt.Errorf("unable to determine current Windows user identity")
}

func findConhostPath() string {
	sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	candidate := filepath.Join(sysRoot, "System32", "conhost.exe")
	if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
		return candidate
	}
	return ""
}

func setHKCURunValue(valueName, cmdLine string) error {
	subKeyPtr, err := syscall.UTF16PtrFromString(DefaultWindowsRunRegSubKey)
	if err != nil {
		return err
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return err
	}
	dataUTF16, err := syscall.UTF16FromString(cmdLine)
	if err != nil {
		return err
	}

	var hKey syscall.Handle
	var disp uint32
	ret, _, _ := procRegCreateKeyExW.Call(
		uintptr(syscall.HKEY_CURRENT_USER),
		uintptr(unsafe.Pointer(subKeyPtr)),
		0,
		0,
		0,
		uintptr(syscall.KEY_SET_VALUE),
		0,
		uintptr(unsafe.Pointer(&hKey)),
		uintptr(unsafe.Pointer(&disp)),
	)
	if ret != 0 {
		return fmt.Errorf("RegCreateKeyExW(%s): %w", DefaultWindowsRunRegKey, syscall.Errno(ret))
	}
	defer syscall.RegCloseKey(hKey)

	cbData := uint32(len(dataUTF16) * 2)
	ret, _, _ = procRegSetValueExW.Call(
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(syscall.REG_SZ),
		uintptr(unsafe.Pointer(&dataUTF16[0])),
		uintptr(cbData),
	)
	if ret != 0 {
		return fmt.Errorf("RegSetValueExW(%s\\%s): %w", DefaultWindowsRunRegKey, valueName, syscall.Errno(ret))
	}
	return nil
}

func queryHKCURunValue(valueName string) (string, bool) {
	subKeyPtr, err := syscall.UTF16PtrFromString(DefaultWindowsRunRegSubKey)
	if err != nil {
		return "", false
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return "", false
	}

	var hKey syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subKeyPtr, 0, syscall.KEY_QUERY_VALUE, &hKey); err != nil {
		return "", false
	}
	defer syscall.RegCloseKey(hKey)

	var valType, bufLen uint32
	if err := syscall.RegQueryValueEx(hKey, namePtr, nil, &valType, nil, &bufLen); err != nil || bufLen == 0 {
		return "", false
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return "", false
	}

	buf := make([]uint16, (bufLen+1)/2)
	if err := syscall.RegQueryValueEx(hKey, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &bufLen); err != nil {
		return "", false
	}
	val := strings.TrimSpace(syscall.UTF16ToString(buf))
	return val, val != ""
}

func deleteHKCURunValue(valueName string) (bool, error) {
	subKeyPtr, err := syscall.UTF16PtrFromString(DefaultWindowsRunRegSubKey)
	if err != nil {
		return false, err
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return false, err
	}

	var hKey syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subKeyPtr, 0, syscall.KEY_SET_VALUE, &hKey); err != nil {
		return false, nil
	}
	defer syscall.RegCloseKey(hKey)

	ret, _, _ := procRegDeleteValueW.Call(
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
	)
	if ret == winErrorFileNotFound {
		return false, nil
	}
	if ret != 0 {
		return false, fmt.Errorf("RegDeleteValueW(%s\\%s): %w", DefaultWindowsRunRegKey, valueName, syscall.Errno(ret))
	}
	return true, nil
}

// IsWindowsScheduledTaskRunning reports whether the named Windows Task Scheduler task
// exists and is currently in the Running (TASK_STATE_RUNNING = 4) state.
func IsWindowsScheduledTaskRunning(ctx context.Context, taskName string) bool {
	name := strings.TrimSpace(taskName)
	if name == "" {
		name = DefaultWindowsTaskName
	}
	return strings.EqualFold(queryWindowsTaskStateWithRunner(ctx, runHiddenStdout, name), "Running")
}

func resolveExpectedManagedWindowsBinary(ctx context.Context, dataDir string) string {
	if spec, err := LoadWindowsUserServiceSpec(dataDir); err == nil && isOwnedWindowsUserSpec(spec) && strings.TrimSpace(spec.BinaryPath) != "" {
		return strings.TrimSpace(spec.BinaryPath)
	}
	if taskName, rawXML, _, found := queryInstalledWindowsTaskXML(ctx, runHiddenStdout); found {
		if info, _, err := inspectWindowsTaskXML(rawXML); err == nil && isOwnedWindowsTask(taskName, info) && strings.TrimSpace(info.gatewayBin) != "" {
			return strings.TrimSpace(info.gatewayBin)
		}
	}
	for _, regName := range []string{DefaultWindowsTaskName, LegacyWindowsTaskName} {
		if line, ok := queryHKCURunValue(regName); ok && isVerifiedOwnedWindowsRunCommand(line, false, WindowsUserServiceSpec{}) {
			bin, _, _ := extractWindowsRunExecutable(line)
			return bin
		}
	}
	if curBin, err := ResolveBinaryPath(""); err == nil {
		return curBin
	}
	return ""
}

func queryWindowsProcessExecutablePath(pid int) (string, error) {
	if pid <= 0 {
		return "", fmt.Errorf("invalid pid %d", pid)
	}
	hProc, err := syscall.OpenProcess(winProcessQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(hProc)

	if err := procQueryFullProcessImageNameW.Find(); err != nil {
		return "", err
	}
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r1, _, callErr := procQueryFullProcessImageNameW.Call(
		uintptr(hProc),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r1 == 0 || size == 0 {
		return "", fmt.Errorf("QueryFullProcessImageNameW(%d): %v", pid, callErr)
	}
	return syscall.UTF16ToString(buf[:size]), nil
}

func findOwnedMgyPIDs(ctx context.Context, dataDir string) []int {
	selfPID := os.Getpid()
	expectedBin := resolveExpectedManagedWindowsBinary(ctx, dataDir)
	if expectedBin == "" {
		return nil
	}

	// Native snapshots only expose the image. Confirm service arguments as well:
	// the CLI uses the same image for interactive commands and maintenance.
	clauses := []string{}
	if candidates, err := findCandidateMgyProcsNative(selfPID, crossBaseName(expectedBin)); err == nil {
		for _, candidate := range candidates {
			if normalizeWindowsComparablePath(candidate.ExecutablePath) == normalizeWindowsComparablePath(expectedBin) {
				clauses = append(clauses, fmt.Sprintf("ProcessId=%d", candidate.PID))
			}
		}
		if len(clauses) == 0 {
			return nil
		}
	}
	filter := ""
	if len(clauses) > 0 {
		filter = " -Filter '" + strings.Join(clauses, " OR ") + "'"
	}
	script := "$ProgressPreference = 'SilentlyContinue'; Get-CimInstance Win32_Process" + filter + " | ForEach-Object { \"{0}`t{1}`t{2}`t{3}\" -f $_.ProcessId, $_.Name, $_.ExecutablePath, $_.CommandLine }"
	out, err := runHiddenStdout(ctx, 5*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	if err != nil {
		return nil
	}
	return FilterOwnedWindowsServiceProcesses(selfPID, expectedBin, dataDir, ParseWindowsCIMProcessOutput(out))
}

func findOtherMgyPIDs(ctx context.Context) []int {
	return findOwnedMgyPIDs(ctx, config.GetDataDir())
}

func findCandidateMgyProcsNative(selfPID int, expectedName string) ([]WindowsProcessInfo, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snap, &entry); err != nil {
		return nil, err
	}

	var procs []WindowsProcessInfo
	for {
		exe := syscall.UTF16ToString(entry.ExeFile[:])
		pid := int(entry.ProcessID)
		if pid > 0 && pid != selfPID && strings.EqualFold(exe, expectedName) {
			fullPath, pErr := queryWindowsProcessExecutablePath(pid)
			if pErr == nil && strings.TrimSpace(fullPath) != "" {
				procs = append(procs, WindowsProcessInfo{
					PID:            pid,
					Name:           exe,
					ExecutablePath: fullPath,
				})
			}
		}
		if err := syscall.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return procs, nil
}

func runHiddenCmd(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(cctx, name, args...))
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runHiddenStdout(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(cctx, name, args...))
	out, err := cmd.Output()
	return string(out), err
}
