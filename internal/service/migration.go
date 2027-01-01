package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/macosapp"
)

const (
	// LegacyDarwinLabel is the pre-rebrand macOS LaunchAgent label.
	LegacyDarwinLabel = "com.multigravity.gateway"
	// LegacyLinuxUnitMultigravity is a pre-rebrand Linux systemd user unit name.
	LegacyLinuxUnitMultigravity = "multigravity.service"
	// LegacyLinuxUnitMgy is a pre-rebrand Linux systemd user unit name.
	LegacyLinuxUnitMgy = "mgy.service"
	// LegacyWindowsTaskName is the pre-rebrand Windows Scheduled Task name.
	LegacyWindowsTaskName = "MultigravityGateway"
)

// ErrForeignService indicates a manifest at a candidate path does not belong to AnGe-Gravity / Multigravity.
var ErrForeignService = errors.New("refusing to modify non-AnGe-Gravity service configuration")

// CommandRunner abstracts external service-control CLI invocations for isolated testing.
type CommandRunner func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error)

// ManifestWriteFunc writes bytes to targetPath with perm (injectable in tests to simulate disk/permission failures).
type ManifestWriteFunc func(targetPath string, data []byte, perm os.FileMode) error

// MigrationEnv configures isolated filesystem roots and mocked executors for 3-platform service migration.
type MigrationEnv struct {
	HomeDir       string
	DataDir       string
	NewBinaryPath string
	UID           int
	RunCmd        CommandRunner
	WriteManifest ManifestWriteFunc
	FileExists    func(path string) bool

	// Optional binary rollback & post-launch verification hooks.
	OldBinaryBackupPath string
	TargetBinaryPath    string
	VerifyRunning       func(ctx context.Context) error
	VerifyRestoredLinux func(ctx context.Context, unit, binary string, active, enabled bool) error
	FindRunningPIDs     func(ctx context.Context) []int
	SleepFn             func(d time.Duration)
}

// MigrationReport describes the result of inspecting and optionally migrating a service manifest.
type MigrationReport struct {
	Migrated       bool
	OldBinaryPath  string
	NewBinaryPath  string
	ManifestPath   string
	BackupPath     string
	ForeignSkipped bool
}

func (e MigrationEnv) withDefaults() MigrationEnv {
	cp := e
	if cp.WriteManifest == nil {
		cp.WriteManifest = atomicWriteManifestDefault
	}
	if cp.FileExists == nil {
		cp.FileExists = func(p string) bool {
			fi, err := os.Stat(p)
			return err == nil && !fi.IsDir()
		}
	}
	if cp.UID == 0 {
		cp.UID = os.Getuid()
	}
	if cp.SleepFn == nil {
		cp.SleepFn = time.Sleep
	}
	return cp
}

func atomicWriteManifestDefault(targetPath string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return err
	}
	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func restoreManifestBytes(targetPath string, origBytes []byte, perm os.FileMode) {
	if len(origBytes) == 0 && targetPath == "" {
		return
	}
	if err := atomicWriteManifestDefault(targetPath, origBytes, perm); err != nil {
		_ = os.WriteFile(targetPath, origBytes, perm)
	}
}

func restoreBinaryBackupIfConfigured(e MigrationEnv) {
	bak := strings.TrimSpace(e.OldBinaryBackupPath)
	dst := strings.TrimSpace(e.TargetBinaryPath)
	if bak == "" || dst == "" {
		return
	}
	data, err := os.ReadFile(bak)
	if err != nil {
		return
	}
	restoreManifestBytes(dst, data, 0755)
}

func resolveUpgradeBackupEnv(defaultTargetBin string) (backupPath, targetPath string) {
	bak := strings.TrimSpace(os.Getenv("AGY_UPGRADE_BACKUP_BIN"))
	dst := strings.TrimSpace(os.Getenv("AGY_UPGRADE_TARGET_BIN"))
	if bak != "" && dst == "" {
		dst = strings.TrimSpace(defaultTargetBin)
	}
	return bak, dst
}

// ProductionVerifyOptions configures post-start / post-restart service liveness and version verification.
type ProductionVerifyOptions struct {
	BinaryPath      string
	ExpectedVersion string
	RequireHTTP     bool
	StatusFn        func(ctx context.Context) (Status, error)
	RunCmd          CommandRunner
	ProbeHealthFn   func(port int) (bool, string)
	ResolvePortFn   func() (port int, checkHTTP bool)
	SleepFn         func(d time.Duration)
}

func parseSemanticVersionToken(raw string) string {
	for _, tok := range strings.Fields(raw) {
		clean := strings.TrimPrefix(strings.Trim(tok, "()[]{},;\"'"), "v")
		parts := strings.Split(clean, ".")
		if len(parts) == 3 {
			allDigits := true
			for _, p := range parts {
				if p == "" {
					allDigits = false
					break
				}
				if _, err := strconv.Atoi(p); err != nil {
					allDigits = false
					break
				}
			}
			if allDigits {
				return clean
			}
		}
	}
	return ""
}

func extractServicePortAndHTTPModeFromArgs(args []string) (port int, checkHTTP bool) {
	port = 58900
	if envP := strings.TrimSpace(os.Getenv("MULTIGRAVITY_PORT")); envP != "" {
		if p, err := strconv.Atoi(envP); err == nil && p > 0 && p <= 65535 {
			port = p
		}
	}
	checkHTTP = true
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if i == 0 && strings.EqualFold(a, "node") {
			// Node mode connects outbound to Hub as well as local HTTP.
			checkHTTP = true
		}
		if (a == "-port" || a == "--port") && i+1 < len(args) {
			if p, err := strconv.Atoi(strings.TrimSpace(args[i+1])); err == nil && p > 0 && p <= 65535 {
				port = p
			}
			i++
		} else if strings.HasPrefix(a, "-port=") || strings.HasPrefix(a, "--port=") {
			_, val, _ := strings.Cut(a, "=")
			if p, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && p > 0 && p <= 65535 {
				port = p
			}
		}
	}
	return port, checkHTTP
}

// BuildProductionServiceVerifier constructs the production post-restart liveness & version verifier
// wired into darwinManager, linuxManager, and windowsServiceController.
func BuildProductionServiceVerifier(opts ProductionVerifyOptions) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		sleepFn := opts.SleepFn
		if sleepFn == nil {
			sleepFn = time.Sleep
		}
		probeFn := opts.ProbeHealthFn
		if probeFn == nil {
			probeFn = ProbeHealth
		}
		expectedVer := strings.TrimSpace(opts.ExpectedVersion)
		if expectedVer == "" {
			expectedVer = strings.TrimPrefix(strings.TrimSpace(os.Getenv("AGY_EXPECTED_VERSION")), "v")
		}
		if expectedVer == "" && strings.TrimSpace(opts.BinaryPath) != "" && opts.RunCmd != nil {
			if fi, err := os.Stat(opts.BinaryPath); err == nil && !fi.IsDir() {
				if out, vErr := opts.RunCmd(ctx, 3*time.Second, opts.BinaryPath, "version"); vErr == nil {
					expectedVer = parseSemanticVersionToken(out)
				}
			}
		}
		requireHTTP := opts.RequireHTTP ||
			opts.ProbeHealthFn != nil ||
			strings.TrimSpace(os.Getenv("AGY_VERIFY_SERVICE_HEALTH")) == "1" ||
			strings.TrimSpace(os.Getenv("AGY_EXPECTED_VERSION")) != ""

		port := 58900
		checkHTTP := true
		if opts.ResolvePortFn != nil {
			port, checkHTTP = opts.ResolvePortFn()
		}

		const maxPolls = 20
		var lastErr error
		seenRunning := false
		for attempt := 0; attempt < maxPolls; attempt++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			runningNow := opts.StatusFn == nil
			if opts.StatusFn != nil {
				st, sErr := opts.StatusFn(ctx)
				if sErr != nil {
					lastErr = fmt.Errorf("query service status: %w", sErr)
				} else if !st.Installed || !st.Running || st.PID <= 0 {
					lastErr = fmt.Errorf("service not running (state=%s, pid=%d)", st.State, st.PID)
				} else {
					runningNow = true
					seenRunning = true
				}
			}
			if runningNow {
				if !checkHTTP {
					return nil
				}
				healthy, gotVer := probeFn(port)
				gotClean := strings.TrimPrefix(strings.TrimSpace(gotVer), "v")
				if healthy {
					if expectedVer != "" && gotClean != expectedVer {
						lastErr = fmt.Errorf("service health version mismatch on port %d: got %q, want %q", port, gotClean, expectedVer)
					} else {
						return nil
					}
				} else if requireHTTP {
					lastErr = fmt.Errorf("service /healthz probe did not succeed on port %d", port)
				} else if attempt >= 3 && seenRunning {
					return nil
				}
			}
			if attempt+1 < maxPolls {
				sleepFn(250 * time.Millisecond)
			}
		}
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("service verification timed out")
	}
}

func writeManifestWithBackupAndRollback(destPath string, origBytes, newBytes []byte, perm os.FileMode, writeFn ManifestWriteFunc) (string, error) {
	bakPath := destPath + ".bak"
	if err := os.MkdirAll(filepath.Dir(bakPath), 0755); err != nil {
		return "", fmt.Errorf("prepare backup directory: %w", err)
	}
	if err := atomicWriteManifestDefault(bakPath, origBytes, perm); err != nil {
		return "", fmt.Errorf("write service manifest backup %s: %w", bakPath, err)
	}
	if err := writeFn(destPath, newBytes, perm); err != nil {
		if bakData, rErr := os.ReadFile(bakPath); rErr == nil {
			restoreManifestBytes(destPath, bakData, perm)
		} else {
			restoreManifestBytes(destPath, origBytes, perm)
		}
		return bakPath, err
	}
	return bakPath, nil
}

func crossBaseName(p string) string {
	norm := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
	if idx := strings.LastIndexByte(norm, '/'); idx >= 0 {
		return norm[idx+1:]
	}
	return norm
}

func isWindowsStylePath(p string) bool {
	return strings.Contains(p, `\`) || (len(p) >= 2 && p[1] == ':') || strings.HasSuffix(strings.ToLower(p), ".exe")
}

func isAggyBinaryName(p string) bool {
	if macosapp.IsAppBundleExecutable(p) {
		return true
	}
	base := strings.ToLower(crossBaseName(p))
	return base == "aggy" || base == "aggy.exe"
}

func isExclusiveProjectBinaryName(p string) bool {
	if macosapp.IsAppBundleExecutable(p) {
		return true
	}
	base := strings.ToLower(crossBaseName(p))
	return base == "aggy" || base == "aggy.exe" || base == "mgy" || base == "mgy.exe"
}

func isLegacyProjectBinaryName(p string) bool {
	base := strings.ToLower(crossBaseName(p))
	return base == "agy" || base == "mgy" || base == "gateway" ||
		base == "agy.exe" || base == "mgy.exe" || base == "gateway.exe"
}

func isKnownProjectBinaryName(p string) bool {
	return isAggyBinaryName(p) || isLegacyProjectBinaryName(p)
}

func isEligibleTargetBinary(newBin string, fileExists func(string) bool) bool {
	newTrim := strings.TrimSpace(newBin)
	if newTrim == "" {
		return false
	}
	if isAggyBinaryName(newTrim) {
		return true
	}
	if isLegacyProjectBinaryName(newTrim) {
		return false
	}
	return fileExists != nil && fileExists(newTrim)
}

func shouldMigrateBinaryPath(oldBin, newBin string, fileExists func(string) bool) bool {
	oldTrim := strings.TrimSpace(oldBin)
	newTrim := strings.TrimSpace(newBin)
	if oldTrim == "" || newTrim == "" || !isEligibleTargetBinary(newTrim, fileExists) {
		return false
	}
	if oldTrim == newTrim {
		return false
	}
	if isWindowsStylePath(newTrim) && strings.EqualFold(oldTrim, newTrim) {
		return false
	}
	if isLegacyProjectBinaryName(oldTrim) {
		return true
	}
	// On macOS, upgrade bare CLI LaunchAgent paths (e.g. ~/.local/bin/aggy) to the signed
	// AnGe-Gravity.app bundle executable so Privacy & Security and Login Items show the app name & icon.
	if !macosapp.IsAppBundleExecutable(oldTrim) && macosapp.IsAppBundleExecutable(newTrim) && isKnownProjectBinaryName(oldTrim) {
		if fileExists == nil || fileExists(newTrim) {
			return true
		}
	}
	// If the currently configured binary path no longer exists on disk (e.g. deleted custom binary
	// or moved aggy path) and newBin exists, migrate cleanly to newBin.
	if fileExists != nil && !fileExists(oldTrim) && fileExists(newTrim) {
		return true
	}
	return false
}

func hasProjectPathFingerprint(s string) bool {
	lower := strings.ToLower(strings.ReplaceAll(s, "\\", "/"))
	return strings.Contains(lower, "/.agy") ||
		strings.Contains(lower, "/.multigravity") ||
		strings.Contains(lower, "ange-gravity") ||
		strings.Contains(lower, "multigravity")
}

func isGatewayModeArg(arg string) bool {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "run", "hub", "node":
		return true
	default:
		return false
	}
}

func argsHaveLogFileFlag(args []string) bool {
	for _, raw := range args {
		a := strings.TrimSpace(raw)
		if a == "-log-file" || a == "--log-file" ||
			strings.HasPrefix(a, "-log-file=") || strings.HasPrefix(a, "--log-file=") {
			return true
		}
	}
	return false
}

// =============================================================================
// 1. macOS LaunchAgent (plist) Migration
// =============================================================================

type darwinPlistInspection struct {
	label       string
	managed     bool
	progArgs    []string
	workDir     string
	homeEnv     string
	stdOutPath  string
	stdErrPath  string
	processType string
}

func parseDarwinPlistInspection(raw []byte) (darwinPlistInspection, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var info darwinPlistInspection
	depth := 0
	currentKey := ""
	inProgArgs := false
	progArgsDepth := 0
	inEnvDict := false
	envDictDepth := 0
	currentEnvKey := ""

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return info, err
		}
		switch se := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 3 && se.Name.Local == "key" {
				var k string
				if err := dec.DecodeElement(&k, &se); err != nil {
					return info, err
				}
				depth--
				currentKey = strings.TrimSpace(k)
				continue
			}
			if depth == 3 && currentKey != "" {
				key := currentKey
				currentKey = ""
				switch key {
				case "Label":
					if se.Name.Local == "string" {
						var v string
						if err := dec.DecodeElement(&v, &se); err != nil {
							return info, err
						}
						depth--
						info.label = strings.TrimSpace(v)
					}
				case "MultigravityManaged":
					if se.Name.Local == "true" {
						var dummy struct{}
						if err := dec.DecodeElement(&dummy, &se); err != nil {
							return info, err
						}
						depth--
						info.managed = true
					}
				case "WorkingDirectory":
					if se.Name.Local == "string" {
						var v string
						if err := dec.DecodeElement(&v, &se); err != nil {
							return info, err
						}
						depth--
						info.workDir = strings.TrimSpace(v)
					}
				case "StandardOutPath":
					if se.Name.Local == "string" {
						var v string
						if err := dec.DecodeElement(&v, &se); err != nil {
							return info, err
						}
						depth--
						info.stdOutPath = strings.TrimSpace(v)
					}
				case "StandardErrorPath":
					if se.Name.Local == "string" {
						var v string
						if err := dec.DecodeElement(&v, &se); err != nil {
							return info, err
						}
						depth--
						info.stdErrPath = strings.TrimSpace(v)
					}
				case "ProcessType":
					if se.Name.Local == "string" {
						var v string
						if err := dec.DecodeElement(&v, &se); err != nil {
							return info, err
						}
						depth--
						info.processType = strings.TrimSpace(v)
					}
				case "ProgramArguments":
					if se.Name.Local == "array" {
						inProgArgs = true
						progArgsDepth = depth
					}
				case "EnvironmentVariables":
					if se.Name.Local == "dict" {
						inEnvDict = true
						envDictDepth = depth
						currentEnvKey = ""
					}
				}
				continue
			}
			if inProgArgs && depth == progArgsDepth+1 && se.Name.Local == "string" {
				var arg string
				if err := dec.DecodeElement(&arg, &se); err != nil {
					return info, err
				}
				depth--
				info.progArgs = append(info.progArgs, arg)
				continue
			}
			if inEnvDict && depth == envDictDepth+1 {
				if se.Name.Local == "key" {
					var ek string
					if err := dec.DecodeElement(&ek, &se); err != nil {
						return info, err
					}
					depth--
					currentEnvKey = strings.TrimSpace(ek)
					continue
				}
				if currentEnvKey != "" && se.Name.Local == "string" {
					var ev string
					if err := dec.DecodeElement(&ev, &se); err != nil {
						return info, err
					}
					depth--
					if currentEnvKey == "AGY_SERVICE_MANAGED" {
						trimmed := strings.TrimSpace(ev)
						if trimmed == "1" || strings.EqualFold(trimmed, "true") {
							info.managed = true
						}
					} else if currentEnvKey == "HOME" {
						info.homeEnv = strings.TrimSpace(ev)
					}
					currentEnvKey = ""
					continue
				}
				currentEnvKey = ""
			}
		case xml.EndElement:
			if inProgArgs && depth == progArgsDepth && se.Name.Local == "array" {
				inProgArgs = false
			}
			if inEnvDict && depth == envDictDepth && se.Name.Local == "dict" {
				inEnvDict = false
				currentEnvKey = ""
			}
			depth--
		}
	}
	return info, nil
}

func isOwnedDarwinPlist(plistPath, homeDir string, info darwinPlistInspection) bool {
	if strings.TrimSpace(homeDir) != "" {
		cleanPath := filepath.Clean(plistPath)
		managedCurrent := filepath.Clean(DarwinPlistPath(homeDir))
		managedLegacy := filepath.Clean(filepath.Join(homeDir, "Library", "LaunchAgents", LegacyDarwinLabel+".plist"))
		if cleanPath != managedCurrent && cleanPath != managedLegacy {
			return false
		}
	}
	if info.label != DefaultDarwinLabel && info.label != LegacyDarwinLabel {
		return false
	}
	if len(info.progArgs) == 0 || strings.TrimSpace(info.progArgs[0]) == "" {
		return false
	}
	if !hasGatewayServiceArgs(info.progArgs[1:]) {
		return false
	}
	return info.managed || (isKnownProjectBinaryName(info.progArgs[0]) &&
		(info.label == LegacyDarwinLabel || hasProjectPathFingerprint(info.workDir) ||
			hasProjectPathFingerprint(info.stdOutPath) || hasProjectPathFingerprint(info.stdErrPath)))
}

func isKnownLegacyDefaultServiceLog(logPath, workDir, homeDir string) bool {
	cleanOut := strings.TrimSpace(logPath)
	if cleanOut == "" || cleanOut == "/dev/null" {
		return false
	}
	slashOut := filepath.ToSlash(cleanOut)
	if strings.EqualFold(slashOut, "%h/.agy/logs/service.log") ||
		strings.EqualFold(slashOut, "%h/.multigravity/logs/service.log") {
		return true
	}
	cleanNorm := filepath.Clean(cleanOut)
	if strings.TrimSpace(homeDir) != "" {
		if cleanNorm == filepath.Clean(filepath.Join(homeDir, ".agy", "logs", "service.log")) ||
			cleanNorm == filepath.Clean(filepath.Join(homeDir, ".multigravity", "logs", "service.log")) {
			return true
		}
	}
	if strings.TrimSpace(workDir) != "" {
		return cleanNorm == filepath.Clean(DefaultLogPath(workDir))
	}
	lowerSlash := strings.ToLower(filepath.ToSlash(cleanNorm))
	return strings.HasSuffix(lowerSlash, "/.agy/logs/service.log") ||
		strings.HasSuffix(lowerSlash, "/.multigravity/logs/service.log")
}

// isLegacyDefaultDarwinAppendLog detects pre-rotation v1.7.0 plists that wrote both stdout and stderr
// directly to a known default service.log without -log-file, while preserving user-customized log paths.
func isLegacyDefaultDarwinAppendLog(info darwinPlistInspection) (string, bool) {
	if len(info.progArgs) > 1 && argsHaveLogFileFlag(info.progArgs[1:]) {
		return "", false
	}
	outPath := strings.TrimSpace(info.stdOutPath)
	errPath := strings.TrimSpace(info.stdErrPath)
	if outPath == "" || outPath == "/dev/null" || outPath != errPath {
		return "", false
	}
	if !isKnownLegacyDefaultServiceLog(outPath, info.workDir, info.homeEnv) {
		return "", false
	}
	return outPath, true
}

func replacePlistDictStringKey(doc, keyName, newEscapedValue string) (string, error) {
	keyTag := "<key>" + keyName + "</key>"
	kIdx := strings.Index(doc, keyTag)
	if kIdx < 0 {
		return "", fmt.Errorf("plist missing %s", keyTag)
	}
	afterKey := kIdx + len(keyTag)
	sOpen := strings.Index(doc[afterKey:], "<string>")
	if sOpen < 0 {
		return "", fmt.Errorf("plist key %s has no <string> value", keyName)
	}
	valStart := afterKey + sOpen + len("<string>")
	sClose := strings.Index(doc[valStart:], "</string>")
	if sClose < 0 {
		return "", fmt.Errorf("plist key %s <string> unclosed", keyName)
	}
	valEnd := valStart + sClose
	return doc[:valStart] + newEscapedValue + doc[valEnd:], nil
}

func rewriteDarwinPlistForMigration(rawPlist, newBin string, updateBin, normalizeLabel bool, addLogFile string, upgradeProcessType bool) (string, error) {
	updated := rawPlist

	if updateBin {
		keyIdx := strings.Index(updated, "<key>ProgramArguments</key>")
		if keyIdx < 0 {
			return "", fmt.Errorf("plist missing ProgramArguments key")
		}
		afterKey := updated[keyIdx:]
		arrIdx := strings.Index(afterKey, "<array>")
		if arrIdx < 0 {
			return "", fmt.Errorf("plist missing ProgramArguments <array>")
		}
		afterArrOffset := keyIdx + arrIdx + len("<array>")
		rest := updated[afterArrOffset:]
		strOpen := strings.Index(rest, "<string>")
		if strOpen < 0 {
			return "", fmt.Errorf("plist ProgramArguments <array> has no <string>")
		}
		valStart := afterArrOffset + strOpen + len("<string>")
		strCloseRel := strings.Index(updated[valStart:], "</string>")
		if strCloseRel < 0 {
			return "", fmt.Errorf("plist ProgramArguments first <string> unclosed")
		}
		valEnd := valStart + strCloseRel

		escBin, err := xmlEscape(newBin)
		if err != nil {
			return "", err
		}
		updated = updated[:valStart] + escBin + updated[valEnd:]
	}

	if strings.TrimSpace(addLogFile) != "" {
		keyIdx := strings.Index(updated, "<key>ProgramArguments</key>")
		if keyIdx < 0 {
			return "", fmt.Errorf("plist missing ProgramArguments key")
		}
		arrCloseRel := strings.Index(updated[keyIdx:], "</array>")
		if arrCloseRel < 0 {
			return "", fmt.Errorf("plist ProgramArguments <array> unclosed")
		}
		arrCloseIdx := keyIdx + arrCloseRel
		// Trim horizontal tabs/spaces right before </array> so indentation stays tidy.
		lineStart := arrCloseIdx
		for lineStart > 0 && (updated[lineStart-1] == '\t' || updated[lineStart-1] == ' ') {
			lineStart--
		}
		indent := updated[lineStart:arrCloseIdx]
		escLog, err := xmlEscape(addLogFile)
		if err != nil {
			return "", err
		}
		injected := "\t\t<string>-log-file</string>\n\t\t<string>" + escLog + "</string>\n" + indent
		updated = updated[:lineStart] + injected + updated[arrCloseIdx:]

		var rErr error
		updated, rErr = replacePlistDictStringKey(updated, "StandardOutPath", "/dev/null")
		if rErr != nil {
			return "", rErr
		}
		escBootErr, err := xmlEscape(BootErrLogPath(addLogFile))
		if err != nil {
			return "", err
		}
		updated, rErr = replacePlistDictStringKey(updated, "StandardErrorPath", escBootErr)
		if rErr != nil {
			return "", rErr
		}
	}

	if normalizeLabel {
		updated = strings.Replace(updated, "<string>"+LegacyDarwinLabel+"</string>", "<string>"+DefaultDarwinLabel+"</string>", 1)
	}

	if upgradeProcessType {
		var rErr error
		updated, rErr = replacePlistDictStringKey(updated, "ProcessType", "Interactive")
		if rErr != nil {
			return "", rErr
		}
	}

	if !strings.Contains(updated, "<key>MultigravityManaged</key>") {
		labelTag := "<key>Label</key>"
		if lIdx := strings.Index(updated, labelTag); lIdx >= 0 {
			if closeStr := strings.Index(updated[lIdx:], "</string>"); closeStr >= 0 {
				insertAt := lIdx + closeStr + len("</string>")
				if insertAt < len(updated) && updated[insertAt] == '\n' {
					insertAt++
				}
				updated = updated[:insertAt] + "\t<key>MultigravityManaged</key>\n\t<true/>\n" + updated[insertAt:]
			}
		}
	}

	if macosapp.IsAppBundleExecutable(newBin) && !strings.Contains(updated, "<key>AssociatedBundleIdentifiers</key>") {
		anchorTag := "<key>MultigravityManaged</key>"
		if aIdx := strings.Index(updated, anchorTag); aIdx >= 0 {
			if closeTrue := strings.Index(updated[aIdx:], "<true/>"); closeTrue >= 0 {
				insertAt := aIdx + closeTrue + len("<true/>")
				if insertAt < len(updated) && updated[insertAt] == '\n' {
					insertAt++
				}
				escBundleID, err := xmlEscape(macosapp.BundleIdentifier)
				if err != nil {
					return "", err
				}
				updated = updated[:insertAt] + "\t<key>AssociatedBundleIdentifiers</key>\n\t<array>\n\t\t<string>" + escBundleID + "</string>\n\t</array>\n" + updated[insertAt:]
			}
		}
	}

	var check any
	if err := xml.Unmarshal([]byte(updated), &check); err != nil {
		return "", fmt.Errorf("rewritten plist failed XML validation: %w", err)
	}
	return updated, nil
}

func findInstalledDarwinPlist(homeDir string) (path string, isLegacyPath bool, exists bool) {
	primary := DarwinPlistPath(homeDir)
	if fi, err := os.Stat(primary); err == nil && !fi.IsDir() {
		return primary, false, true
	}
	legacy := filepath.Join(homeDir, "Library", "LaunchAgents", LegacyDarwinLabel+".plist")
	if fi, err := os.Stat(legacy); err == nil && !fi.IsDir() {
		return legacy, true, true
	}
	return primary, false, false
}

type darwinRollbackState struct {
	origPath     string
	destPath     string
	origLabel    string
	isLegacyPath bool
	origBytes    []byte
	wasLoaded    bool
}

func isDarwinServiceLoaded(ctx context.Context, e MigrationEnv, label string) bool {
	if e.RunCmd == nil {
		return false
	}
	targetLabel := strings.TrimSpace(label)
	if targetLabel == "" {
		targetLabel = DefaultDarwinLabel
	}
	out, err := e.RunCmd(ctx, 5*time.Second, "launchctl", "print", fmt.Sprintf("gui/%d/%s", e.UID, targetLabel))
	if err != nil {
		return false
	}
	lower := strings.ToLower(out)
	if strings.Contains(lower, "could not find service") ||
		strings.Contains(lower, "not found") ||
		strings.Contains(lower, "state = unloaded") ||
		strings.Contains(lower, "state = stopped") {
		return false
	}
	return true
}

func bootoutDarwinService(ctx context.Context, e MigrationEnv, plistPath, label string) error {
	if e.RunCmd == nil {
		return nil
	}
	targetLabel := strings.TrimSpace(label)
	if targetLabel == "" {
		targetLabel = DefaultDarwinLabel
	}
	domain := fmt.Sprintf("gui/%d", e.UID)
	target := domain + "/" + targetLabel
	var stopErr error
	for _, args := range [][]string{
		{"bootout", domain, plistPath},
		{"bootout", target},
		{"bootout", fmt.Sprintf("user/%d", e.UID), plistPath},
		{"unload", plistPath},
	} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := e.RunCmd(ctx, 8*time.Second, "launchctl", args...); err == nil {
			return nil
		} else {
			stopErr = err
		}
	}
	// A stopped service is already absent. Permission failures and timeouts
	// must not be mistaken for a successful stop before deleting its plist.
	out, err := e.RunCmd(ctx, 5*time.Second, "launchctl", "print", target)
	if err != nil && strings.Contains(strings.ToLower(out), "could not find service") {
		return nil
	}
	return fmt.Errorf("launchctl could not stop %s: %w", target, stopErr)
}

func bootstrapDarwinPlistForLabel(ctx context.Context, e MigrationEnv, plistPath, label string) error {
	if e.RunCmd == nil {
		return nil
	}
	targetLabel := strings.TrimSpace(label)
	if targetLabel == "" {
		targetLabel = DefaultDarwinLabel
	}
	domainTarget := fmt.Sprintf("gui/%d", e.UID)
	serviceTarget := fmt.Sprintf("gui/%d/%s", e.UID, targetLabel)
	if out, err := e.RunCmd(ctx, 10*time.Second, "launchctl", "bootstrap", domainTarget, plistPath); err != nil {
		if _, kickErr := e.RunCmd(ctx, 10*time.Second, "launchctl", "kickstart", "-k", serviceTarget); kickErr == nil {
			return nil
		}
		if outLegacy, legacyErr := e.RunCmd(ctx, 10*time.Second, "launchctl", "load", "-w", plistPath); legacyErr != nil {
			return fmt.Errorf("launchctl bootstrap failed: %w (%s); fallback load failed: %v (%s)",
				err, strings.TrimSpace(out), legacyErr, strings.TrimSpace(outLegacy))
		}
		return nil
	}
	_, _ = e.RunCmd(ctx, 10*time.Second, "launchctl", "kickstart", serviceTarget)
	return nil
}

func bootstrapDarwinPlist(ctx context.Context, e MigrationEnv, plistPath string) error {
	return bootstrapDarwinPlistForLabel(ctx, e, plistPath, DefaultDarwinLabel)
}

func rollbackDarwinAfterFailure(ctx context.Context, e MigrationEnv, st *darwinRollbackState, unloadDest bool) {
	if st == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	if unloadDest {
		_ = bootoutDarwinService(ctx, e, st.destPath, DefaultDarwinLabel)
	}
	if st.isLegacyPath && st.destPath != st.origPath {
		_ = os.Remove(st.destPath)
	}
	restoreManifestBytes(st.origPath, st.origBytes, 0600)
	restoreBinaryBackupIfConfigured(e)
	if st.wasLoaded {
		_ = bootstrapDarwinPlistForLabel(ctx, e, st.origPath, st.origLabel)
	}
}

func migrateDarwinInternal(ctx context.Context, env MigrationEnv) (MigrationReport, *darwinRollbackState, error) {
	e := env.withDefaults()
	srcPath, isLegacyPath, exists := findInstalledDarwinPlist(e.HomeDir)
	if !exists {
		return MigrationReport{}, nil, nil
	}

	origBytes, err := os.ReadFile(srcPath)
	if err != nil {
		return MigrationReport{}, nil, err
	}
	info, err := parseDarwinPlistInspection(origBytes)
	if err != nil {
		return MigrationReport{}, nil, fmt.Errorf("parse LaunchAgent plist: %w", err)
	}
	if !isOwnedDarwinPlist(srcPath, e.HomeDir, info) {
		return MigrationReport{ManifestPath: srcPath, ForeignSkipped: true}, nil, ErrForeignService
	}

	oldBin := info.progArgs[0]
	needBinUpdate := shouldMigrateBinaryPath(oldBin, e.NewBinaryPath, e.FileExists)
	legacyLogPath, needLogMigration := isLegacyDefaultDarwinAppendLog(info)
	needProcessTypeUpgrade := strings.EqualFold(strings.TrimSpace(info.processType), "Background")

	if !isLegacyPath && !needBinUpdate && !needLogMigration && !needProcessTypeUpgrade {
		return MigrationReport{
			Migrated:      false,
			OldBinaryPath: oldBin,
			NewBinaryPath: oldBin,
			ManifestPath:  srcPath,
		}, nil, nil
	}

	targetBin := oldBin
	if needBinUpdate {
		targetBin = e.NewBinaryPath
	} else if isLegacyPath && isEligibleTargetBinary(e.NewBinaryPath, e.FileExists) {
		targetBin = e.NewBinaryPath
		needBinUpdate = targetBin != oldBin
	}

	// Render and XML-validate the complete replacement manifest in memory BEFORE stopping the running service.
	rewritten, err := rewriteDarwinPlistForMigration(string(origBytes), targetBin, needBinUpdate, isLegacyPath, legacyLogPath, needProcessTypeUpgrade)
	if err != nil {
		return MigrationReport{}, nil, err
	}

	destPath := DarwinPlistPath(e.HomeDir)
	bakPath := destPath + ".bak"
	if isLegacyPath {
		bakPath = srcPath + ".bak"
	}
	if err := atomicWriteManifestDefault(bakPath, origBytes, 0600); err != nil {
		return MigrationReport{}, nil, fmt.Errorf("backup LaunchAgent plist: %w", err)
	}

	wasLoaded := isDarwinServiceLoaded(ctx, e, info.label)
	rbState := &darwinRollbackState{
		origPath:     srcPath,
		destPath:     destPath,
		origLabel:    info.label,
		isLegacyPath: isLegacyPath,
		origBytes:    origBytes,
		wasLoaded:    wasLoaded,
	}

	// Preparation succeeded; now stop the running launchd definition and atomically replace the manifest.
	if err := bootoutDarwinService(ctx, e, srcPath, info.label); err != nil {
		return MigrationReport{ManifestPath: srcPath, BackupPath: bakPath}, nil, err
	}

	if err := e.WriteManifest(destPath, []byte(rewritten), 0600); err != nil {
		rollbackDarwinAfterFailure(ctx, e, rbState, false)
		return MigrationReport{ManifestPath: srcPath, BackupPath: bakPath}, nil, err
	}
	if isLegacyPath && destPath != srcPath {
		_ = os.Remove(srcPath)
	}

	return MigrationReport{
		Migrated:      true,
		OldBinaryPath: oldBin,
		NewBinaryPath: targetBin,
		ManifestPath:  destPath,
		BackupPath:    bakPath,
	}, rbState, nil
}

// MigrateDarwinLaunchAgent safely migrates an owned macOS LaunchAgent plist to env.NewBinaryPath.
func MigrateDarwinLaunchAgent(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	rep, _, err := migrateDarwinInternal(ctx, env)
	return rep, err
}

// StartDarwinWithMigration migrates any legacy binary/log config in an owned LaunchAgent plist and starts it via launchctl.
func StartDarwinWithMigration(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	e := env.withDefaults()
	_, _, exists := findInstalledDarwinPlist(e.HomeDir)
	if !exists {
		return MigrationReport{}, ErrNotInstalled
	}
	rep, rbState, err := migrateDarwinInternal(ctx, e)
	if err != nil {
		return rep, err
	}
	plistPath := DarwinPlistPath(e.HomeDir)
	if rep.ManifestPath != "" {
		plistPath = rep.ManifestPath
	}
	if err := bootstrapDarwinPlist(ctx, e, plistPath); err != nil {
		if rep.Migrated {
			rollbackDarwinAfterFailure(ctx, e, rbState, true)
			rep.Migrated = false
		}
		return rep, err
	}
	if e.VerifyRunning != nil {
		if vErr := e.VerifyRunning(ctx); vErr != nil {
			if rep.Migrated {
				rollbackDarwinAfterFailure(ctx, e, rbState, true)
				rep.Migrated = false
			}
			return rep, vErr
		}
	}
	return rep, nil
}

// RestartDarwinWithMigration runs automatic legacy binary/log migration and restarts launchd agent,
// restoring the original plist and previous running state if either write or launch fails.
func RestartDarwinWithMigration(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	e := env.withDefaults()
	_, _, exists := findInstalledDarwinPlist(e.HomeDir)
	if !exists {
		return MigrationReport{}, ErrNotInstalled
	}
	rep, rbState, err := migrateDarwinInternal(ctx, e)
	if err != nil {
		return rep, err
	}
	plistPath := DarwinPlistPath(e.HomeDir)
	if rep.ManifestPath != "" {
		plistPath = rep.ManifestPath
	}
	if rep.Migrated {
		if err := bootstrapDarwinPlist(ctx, e, plistPath); err != nil {
			rollbackDarwinAfterFailure(ctx, e, rbState, true)
			rep.Migrated = false
			return rep, err
		}
		if e.VerifyRunning != nil {
			if vErr := e.VerifyRunning(ctx); vErr != nil {
				rollbackDarwinAfterFailure(ctx, e, rbState, true)
				rep.Migrated = false
				return rep, vErr
			}
		}
		return rep, nil
	}
	if e.RunCmd == nil {
		return rep, nil
	}
	serviceTarget := fmt.Sprintf("gui/%d/%s", e.UID, DefaultDarwinLabel)
	if _, err := e.RunCmd(ctx, 10*time.Second, "launchctl", "kickstart", "-k", serviceTarget); err == nil {
		if e.VerifyRunning != nil {
			if vErr := e.VerifyRunning(ctx); vErr != nil {
				return rep, vErr
			}
		}
		return rep, nil
	}
	if err := bootoutDarwinService(ctx, e, plistPath, DefaultDarwinLabel); err != nil {
		return rep, err
	}
	if err := bootstrapDarwinPlist(ctx, e, plistPath); err != nil {
		return rep, err
	}
	if e.VerifyRunning != nil {
		if vErr := e.VerifyRunning(ctx); vErr != nil {
			return rep, vErr
		}
	}
	return rep, nil
}

// =============================================================================
// 2. Linux systemd (--user) Unit Migration
// =============================================================================

func findInstalledLinuxUnit(homeDir string) (unitPath, unitName string, isLegacyUnit bool, exists bool) {
	userDir := filepath.Join(homeDir, ".config", "systemd", "user")
	for i, name := range []string{DefaultLinuxUnit, LegacyLinuxUnitMultigravity, LegacyLinuxUnitMgy} {
		cand := filepath.Join(userDir, name)
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand, name, i > 0, true
		}
	}
	return LinuxUnitPath(homeDir), DefaultLinuxUnit, false, false
}

func splitSystemdExecStartValue(val string) (exe string, rest string, ok bool) {
	trimmed := strings.TrimLeft(val, " \t")
	if trimmed == "" {
		return "", "", false
	}
	if trimmed[0] == '"' {
		var sb strings.Builder
		escaped := false
		for i := 1; i < len(trimmed); i++ {
			c := trimmed[i]
			if escaped {
				sb.WriteByte(c)
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				return sb.String(), trimmed[i+1:], true
			}
			sb.WriteByte(c)
		}
		return "", "", false
	}
	end := strings.IndexAny(trimmed, " \t")
	if end < 0 {
		return trimmed, "", true
	}
	return trimmed[:end], trimmed[end:], true
}

// A service created by BuildServiceArgs always has a mode and disables the interactive QR code.
func hasGatewayServiceArgs(args []string) bool {
	if len(args) < 2 || !isGatewayModeArg(strings.Trim(args[0], "\"'")) {
		return false
	}
	for _, token := range args[1:] {
		switch strings.Trim(token, "\"'") {
		case "-qr=false", "-qr=0":
			return true
		}
	}
	return false
}

func systemdEnvHasPositiveManagedFlag(value string) bool {
	// RenderLinuxUnit always emits this in a dedicated Environment directive.
	switch strings.TrimSpace(value) {
	case "AGY_SERVICE_MANAGED=1", `"AGY_SERVICE_MANAGED=1"`, "'AGY_SERVICE_MANAGED=1'",
		"AGY_SERVICE_MANAGED=true", `"AGY_SERVICE_MANAGED=true"`, "'AGY_SERVICE_MANAGED=true'":
		return true
	}
	return false
}

func isOwnedLinuxUnit(unitPath, homeDir, unitText string) (oldBin string, owned bool) {
	if strings.TrimSpace(homeDir) != "" && strings.TrimSpace(unitPath) != "" {
		userDir := filepath.Clean(filepath.Join(homeDir, ".config", "systemd", "user"))
		cleanPath := filepath.Clean(unitPath)
		baseName := filepath.Base(cleanPath)
		if filepath.Dir(cleanPath) != userDir || !strings.HasSuffix(strings.ToLower(baseName), ".service") || baseName == ".service" {
			return "", false
		}
	}

	var inService, managed, hasProjectPath, serviceArgs bool
	for _, rawLine := range strings.Split(unitText, "\n") {
		line := strings.TrimSpace(rawLine)
		switch {
		case strings.HasPrefix(line, "["):
			inService = line == "[Service]"
		case !inService:
			continue
		case strings.HasPrefix(line, "Environment="):
			if systemdEnvHasPositiveManagedFlag(strings.TrimPrefix(line, "Environment=")) {
				managed = true
			}
		case strings.HasPrefix(line, "ExecStart="):
			exe, rest, ok := splitSystemdExecStartValue(strings.TrimPrefix(line, "ExecStart="))
			if !ok || oldBin != "" || exe == "" {
				return "", false
			}
			oldBin = exe
			serviceArgs = hasGatewayServiceArgs(strings.Fields(rest))
			if exe == "%h/.local/bin/agy" || (homeDir != "" && filepath.Clean(exe) == filepath.Join(homeDir, ".local", "bin", "agy")) {
				hasProjectPath = true
			}
		case strings.HasPrefix(line, "WorkingDirectory="), strings.HasPrefix(line, "StandardOutput="), strings.HasPrefix(line, "StandardError="):
			hasProjectPath = hasProjectPath || hasProjectPathFingerprint(line)
		}
	}
	return oldBin, serviceArgs && (managed || (hasProjectPath && isKnownProjectBinaryName(oldBin)))
}

// isLegacyDefaultLinuxAppendLog detects pre-rotation v1.7.0 systemd units that appended both
// StandardOutput and StandardError directly to a known default service.log without -log-file.
func isLegacyDefaultLinuxAppendLog(unitText string) (string, bool) {
	var execRest, workDir, homeEnv, stdOutAppend, stdErrAppend string
	for _, rawLine := range strings.Split(unitText, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "ExecStart="):
			if _, rest, ok := splitSystemdExecStartValue(strings.TrimPrefix(line, "ExecStart=")); ok {
				execRest = rest
			}
		case strings.HasPrefix(line, "Environment="):
			for _, tok := range strings.Fields(strings.TrimPrefix(line, "Environment=")) {
				clean := strings.Trim(tok, "\"'")
				if k, v, ok := strings.Cut(clean, "="); ok && k == "HOME" {
					homeEnv = strings.ReplaceAll(strings.Trim(v, "\"'"), "%%", "%")
				}
			}
		case strings.HasPrefix(line, "WorkingDirectory="):
			workDir = strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(line, "WorkingDirectory=")), "%%", "%")
		case strings.HasPrefix(line, "StandardOutput=append:"):
			stdOutAppend = strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(line, "StandardOutput=append:")), "%%", "%")
		case strings.HasPrefix(line, "StandardError=append:"):
			stdErrAppend = strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(line, "StandardError=append:")), "%%", "%")
		}
	}
	if strings.Contains(execRest, "-log-file") || strings.Contains(execRest, "--log-file") {
		return "", false
	}
	if stdOutAppend == "" || stdOutAppend != stdErrAppend {
		return "", false
	}
	if !isKnownLegacyDefaultServiceLog(stdOutAppend, workDir, homeEnv) {
		return "", false
	}
	return stdOutAppend, true
}

func rewriteLinuxUnitForMigration(unitText, newBin string, updateBin bool, addLogFile string) (string, error) {
	lines := strings.Split(unitText, "\n")
	replacedExec := false
	for i, rawLine := range lines {
		hasCR := strings.HasSuffix(rawLine, "\r")
		line := strings.TrimSuffix(rawLine, "\r")
		trimmedLeft := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmedLeft)]

		switch {
		case !replacedExec && strings.HasPrefix(trimmedLeft, "ExecStart="):
			val := strings.TrimPrefix(trimmedLeft, "ExecStart=")
			curExe, rest, ok := splitSystemdExecStartValue(val)
			if !ok {
				return "", fmt.Errorf("malformed ExecStart directive in systemd unit")
			}
			targetExe := curExe
			if updateBin {
				targetExe = newBin
			}
			newLine := indent + "ExecStart=" + quoteSystemdArg(targetExe) + rest
			if strings.TrimSpace(addLogFile) != "" {
				newLine += " -log-file " + quoteSystemdArg(addLogFile)
			}
			if hasCR {
				newLine += "\r"
			}
			lines[i] = newLine
			replacedExec = true

		case strings.TrimSpace(addLogFile) != "" && strings.HasPrefix(trimmedLeft, "StandardOutput=append:"):
			newLine := indent + "StandardOutput=null"
			if hasCR {
				newLine += "\r"
			}
			lines[i] = newLine

		case strings.TrimSpace(addLogFile) != "" && strings.HasPrefix(trimmedLeft, "StandardError=append:"):
			newLine := indent + "StandardError=append:" + escapeSystemdValue(BootErrLogPath(addLogFile))
			if hasCR {
				newLine += "\r"
			}
			lines[i] = newLine
		}
	}
	if !replacedExec {
		return "", fmt.Errorf("ExecStart directive not found in systemd unit")
	}
	return strings.Join(lines, "\n"), nil
}

type linuxRollbackState struct {
	origPath          string
	destPath          string
	origUnitName      string
	isLegacyUnit      bool
	origBytes         []byte
	destExistedBefore bool
	destOrigBytes     []byte
	wasActive         bool
	wasEnabled        bool
}

func isLinuxUnitActive(ctx context.Context, e MigrationEnv, unitName string) bool {
	if e.RunCmd == nil {
		return false
	}
	target := strings.TrimSpace(unitName)
	if target == "" {
		target = DefaultLinuxUnit
	}
	out, err := e.RunCmd(ctx, 5*time.Second, "systemctl", "--user", "is-active", target)
	if err != nil {
		return false
	}
	st := strings.ToLower(strings.TrimSpace(out))
	switch st {
	case "inactive", "failed", "deactivating", "dead", "not-found":
		return false
	default:
		return true
	}
}

func isLinuxUnitEnabled(ctx context.Context, e MigrationEnv, unitName string) bool {
	if e.RunCmd == nil {
		return false
	}
	target := strings.TrimSpace(unitName)
	if target == "" {
		target = DefaultLinuxUnit
	}
	out, err := e.RunCmd(ctx, 5*time.Second, "systemctl", "--user", "is-enabled", target)
	if err != nil {
		return false
	}
	st := strings.ToLower(strings.TrimSpace(out))
	switch st {
	case "disabled", "masked", "masked-runtime", "static", "indirect", "not-found", "bad":
		return false
	default:
		return true
	}
}

func rollbackLinuxAfterStartFailure(ctx context.Context, e MigrationEnv, st *linuxRollbackState) error {
	if st == nil {
		return nil
	}
	// A timed-out health check must not cancel restoration of the previous service.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	run := func(args ...string) error {
		if e.RunCmd == nil {
			return nil
		}
		out, err := e.RunCmd(ctx, 8*time.Second, "systemctl", append([]string{"--user"}, args...)...)
		if err != nil {
			return fmt.Errorf("rollback systemctl %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(out))
		}
		return nil
	}
	// daemon-reload only updates the unit definition. An already active process
	// would keep running the failed binary even after systemctl start.
	var errs []error
	if st.isLegacyUnit && st.destPath != st.origPath {
		errs = append(errs, run("disable", "--now", DefaultLinuxUnit))
		if st.destExistedBefore {
			errs = append(errs, atomicWriteManifestDefault(st.destPath, st.destOrigBytes, 0600))
		} else if err := os.Remove(st.destPath); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	} else {
		errs = append(errs, run("stop", st.origUnitName))
	}
	if err := atomicWriteManifestDefault(st.origPath, st.origBytes, 0600); err != nil {
		return errors.Join(append(errs, err)...)
	}
	restoreBinaryBackupIfConfigured(e)
	if err := run("daemon-reload"); err != nil {
		return errors.Join(append(errs, err)...)
	}
	if st.isLegacyUnit && st.wasEnabled {
		errs = append(errs, run("enable", st.origUnitName))
	}
	if st.wasActive {
		errs = append(errs, run("start", st.origUnitName))
	}
	if e.VerifyRestoredLinux != nil {
		errs = append(errs, e.VerifyRestoredLinux(ctx, st.origUnitName, extractSystemdExecBinary(string(st.origBytes)), st.wasActive, st.wasEnabled))
	}
	return errors.Join(errs...)
}

func migrateLinuxInternal(ctx context.Context, env MigrationEnv) (MigrationReport, *linuxRollbackState, error) {
	e := env.withDefaults()
	srcPath, srcUnitName, isLegacyUnit, exists := findInstalledLinuxUnit(e.HomeDir)
	if !exists {
		return MigrationReport{}, nil, nil
	}

	origBytes, err := os.ReadFile(srcPath)
	if err != nil {
		return MigrationReport{}, nil, err
	}
	oldBin, owned := isOwnedLinuxUnit(srcPath, e.HomeDir, string(origBytes))
	if !owned {
		return MigrationReport{ManifestPath: srcPath, OldBinaryPath: oldBin, ForeignSkipped: true}, nil, ErrForeignService
	}

	needBinUpdate := shouldMigrateBinaryPath(oldBin, e.NewBinaryPath, e.FileExists)
	legacyLogPath, needLogMigration := isLegacyDefaultLinuxAppendLog(string(origBytes))

	if !isLegacyUnit && !needBinUpdate && !needLogMigration {
		return MigrationReport{
			Migrated:      false,
			OldBinaryPath: oldBin,
			NewBinaryPath: oldBin,
			ManifestPath:  srcPath,
		}, nil, nil
	}

	targetBin := oldBin
	if needBinUpdate {
		targetBin = e.NewBinaryPath
	} else if isLegacyUnit && isEligibleTargetBinary(e.NewBinaryPath, e.FileExists) {
		targetBin = e.NewBinaryPath
		needBinUpdate = targetBin != oldBin
	}

	rewritten, err := rewriteLinuxUnitForMigration(string(origBytes), targetBin, needBinUpdate, legacyLogPath)
	if err != nil {
		return MigrationReport{}, nil, err
	}

	wasActive := isLinuxUnitActive(ctx, e, srcUnitName)
	wasEnabled := isLinuxUnitEnabled(ctx, e, srcUnitName)
	destPath := LinuxUnitPath(e.HomeDir)
	var destOrigBytes []byte
	destExistedBefore := false
	if destPath != srcPath {
		if db, dErr := os.ReadFile(destPath); dErr == nil {
			destExistedBefore = true
			destOrigBytes = db
		}
	}
	rbState := &linuxRollbackState{
		origPath:          srcPath,
		destPath:          destPath,
		origUnitName:      srcUnitName,
		isLegacyUnit:      isLegacyUnit,
		origBytes:         origBytes,
		destExistedBefore: destExistedBefore,
		destOrigBytes:     destOrigBytes,
		wasActive:         wasActive,
		wasEnabled:        wasEnabled,
	}

	var bakPath string
	if isLegacyUnit {
		bakPath = srcPath + ".bak"
		if err := atomicWriteManifestDefault(bakPath, origBytes, 0600); err != nil {
			return MigrationReport{}, nil, fmt.Errorf("backup legacy systemd unit: %w", err)
		}
		// Write new unit file BEFORE disabling the running legacy unit so write failures never disrupt running state.
		if err := e.WriteManifest(destPath, []byte(rewritten), 0600); err != nil {
			if destExistedBefore {
				restoreManifestBytes(destPath, destOrigBytes, 0600)
			} else {
				_ = os.Remove(destPath)
			}
			restoreBinaryBackupIfConfigured(e)
			return MigrationReport{Migrated: false, ManifestPath: srcPath, BackupPath: bakPath}, nil, err
		}
		if e.RunCmd != nil {
			if out, dErr := e.RunCmd(ctx, 10*time.Second, "systemctl", "--user", "disable", "--now", srcUnitName); dErr != nil {
				if destPath != srcPath {
					if destExistedBefore {
						restoreManifestBytes(destPath, destOrigBytes, 0600)
					} else {
						_ = os.Remove(destPath)
					}
				}
				restoreManifestBytes(srcPath, origBytes, 0600)
				restoreBinaryBackupIfConfigured(e)
				ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
				defer cancel()
				if wasEnabled {
					_, _ = e.RunCmd(ctx, 8*time.Second, "systemctl", "--user", "enable", srcUnitName)
				}
				if wasActive {
					_, _ = e.RunCmd(ctx, 10*time.Second, "systemctl", "--user", "start", srcUnitName)
				}
				return MigrationReport{Migrated: false, ManifestPath: srcPath, BackupPath: bakPath}, nil,
					fmt.Errorf("systemctl --user disable --now %s failed: %w (%s)", srcUnitName, dErr, strings.TrimSpace(out))
			}
		}
		if destPath != srcPath {
			_ = os.Remove(srcPath)
		}
	} else {
		bakPath, err = writeManifestWithBackupAndRollback(destPath, origBytes, []byte(rewritten), 0600, e.WriteManifest)
		if err != nil {
			restoreBinaryBackupIfConfigured(e)
			if e.RunCmd != nil {
				_, _ = e.RunCmd(ctx, 10*time.Second, "systemctl", "--user", "daemon-reload")
			}
			return MigrationReport{Migrated: false, ManifestPath: destPath, BackupPath: bakPath}, nil, err
		}
	}

	if e.RunCmd != nil {
		if out, err := e.RunCmd(ctx, 10*time.Second, "systemctl", "--user", "daemon-reload"); err != nil {
			err = errors.Join(err, rollbackLinuxAfterStartFailure(ctx, e, rbState))
			return MigrationReport{Migrated: false, ManifestPath: srcPath, BackupPath: bakPath}, nil,
				fmt.Errorf("systemctl --user daemon-reload failed: %w (%s)", err, strings.TrimSpace(out))
		}
		if isLegacyUnit && wasEnabled {
			if out, eErr := e.RunCmd(ctx, 10*time.Second, "systemctl", "--user", "enable", DefaultLinuxUnit); eErr != nil {
				eErr = errors.Join(eErr, rollbackLinuxAfterStartFailure(ctx, e, rbState))
				return MigrationReport{Migrated: false, ManifestPath: srcPath, BackupPath: bakPath}, nil,
					fmt.Errorf("systemctl --user enable %s failed: %w (%s)", DefaultLinuxUnit, eErr, strings.TrimSpace(out))
			}
		}
	}

	return MigrationReport{
		Migrated:      true,
		OldBinaryPath: oldBin,
		NewBinaryPath: targetBin,
		ManifestPath:  destPath,
		BackupPath:    bakPath,
	}, rbState, nil
}

// MigrateLinuxSystemdUnit safely migrates an owned Linux systemd user unit to env.NewBinaryPath.
func MigrateLinuxSystemdUnit(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	rep, _, err := migrateLinuxInternal(ctx, env)
	return rep, err
}

// StartLinuxWithMigration starts a service after migrating its owned unit.
func StartLinuxWithMigration(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	return runLinuxWithMigration(ctx, env, "start")
}

// RestartLinuxWithMigration restarts a service after migrating its owned unit.
func RestartLinuxWithMigration(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	return runLinuxWithMigration(ctx, env, "restart")
}

func runLinuxWithMigration(ctx context.Context, env MigrationEnv, action string) (MigrationReport, error) {
	e := env.withDefaults()
	if _, _, _, exists := findInstalledLinuxUnit(e.HomeDir); !exists {
		return MigrationReport{}, ErrNotInstalled
	}
	rep, rbState, err := migrateLinuxInternal(ctx, e)
	if err != nil {
		return rep, err
	}
	if e.RunCmd != nil {
		if out, cmdErr := e.RunCmd(ctx, 10*time.Second, "systemctl", "--user", action, DefaultLinuxUnit); cmdErr != nil {
			err = fmt.Errorf("systemctl --user %s failed: %w (%s)", action, cmdErr, strings.TrimSpace(out))
		}
	}
	if err == nil && e.VerifyRunning != nil {
		err = e.VerifyRunning(ctx)
	}
	if err != nil && rep.Migrated {
		err = errors.Join(err, rollbackLinuxAfterStartFailure(ctx, e, rbState))
		rep.Migrated = false
	}
	return rep, err
}

// =============================================================================
// 3. Windows Scheduled Task XML (& HKCU Run Sidecar) Migration
// =============================================================================

type windowsTaskInspection struct {
	description string
	command     string
	arguments   string
	workDir     string
	viaConhost  bool
	gatewayBin  string
	argsSuffix  string
}

func splitFirstWindowsArg(s string) (token string, suffix string, ok bool) {
	trimmed := strings.TrimLeft(s, " \t")
	if trimmed == "" {
		return "", "", false
	}
	if trimmed[0] == '"' {
		var sb strings.Builder
		i := 1
		for i < len(trimmed) {
			if trimmed[i] == '\\' {
				bs := 0
				for i < len(trimmed) && trimmed[i] == '\\' {
					bs++
					i++
				}
				if i < len(trimmed) && trimmed[i] == '"' {
					for j := 0; j < bs/2; j++ {
						sb.WriteByte('\\')
					}
					if bs%2 == 1 {
						sb.WriteByte('"')
						i++
						continue
					}
					return sb.String(), trimmed[i+1:], true
				}
				for j := 0; j < bs; j++ {
					sb.WriteByte('\\')
				}
				continue
			}
			if trimmed[i] == '"' {
				return sb.String(), trimmed[i+1:], true
			}
			sb.WriteByte(trimmed[i])
			i++
		}
		return "", "", false
	}
	end := strings.IndexAny(trimmed, " \t")
	if end < 0 {
		return trimmed, "", true
	}
	return trimmed[:end], trimmed[end:], true
}

func inspectWindowsTaskXML(raw []byte) (windowsTaskInspection, string, error) {
	text := DecodeUTF16OrUTF8(raw)
	xmlForParse := strings.Replace(text, `encoding="UTF-16"`, `encoding="UTF-8"`, 1)
	xmlForParse = strings.Replace(xmlForParse, `encoding="utf-16"`, `encoding="UTF-8"`, 1)

	var doc struct {
		RegistrationInfo struct {
			Description string `xml:"Description"`
		} `xml:"RegistrationInfo"`
		Actions struct {
			Exec []struct {
				Command          string `xml:"Command"`
				Arguments        string `xml:"Arguments"`
				WorkingDirectory string `xml:"WorkingDirectory"`
			} `xml:"Exec"`
		} `xml:"Actions"`
	}
	if err := xml.Unmarshal([]byte(xmlForParse), &doc); err != nil {
		return windowsTaskInspection{}, "", err
	}
	var info windowsTaskInspection
	info.description = strings.TrimSpace(doc.RegistrationInfo.Description)
	if len(doc.Actions.Exec) == 1 {
		info.command = strings.TrimSpace(doc.Actions.Exec[0].Command)
		info.arguments = strings.TrimSpace(doc.Actions.Exec[0].Arguments)
		info.workDir = strings.TrimSpace(doc.Actions.Exec[0].WorkingDirectory)
	}
	if strings.EqualFold(crossBaseName(info.command), "conhost.exe") {
		firstTok, afterHeadless, ok := splitFirstWindowsArg(info.arguments)
		if ok && strings.EqualFold(firstTok, "--headless") {
			binTok, afterBin, ok2 := splitFirstWindowsArg(afterHeadless)
			if ok2 {
				info.viaConhost = true
				info.gatewayBin = binTok
				info.argsSuffix = afterBin
			}
		}
	}
	if !info.viaConhost {
		info.gatewayBin = info.command
	}
	return info, text, nil
}

func isOwnedWindowsTask(taskName string, info windowsTaskInspection) bool {
	cleanName := strings.TrimPrefix(strings.TrimSpace(taskName), `\`)
	if !strings.EqualFold(cleanName, DefaultWindowsTaskName) &&
		!strings.EqualFold(cleanName, LegacyWindowsTaskName) {
		return false
	}
	if strings.TrimSpace(info.gatewayBin) == "" {
		return false
	}
	args := info.arguments
	if info.viaConhost {
		args = info.argsSuffix
	}
	return hasGatewayServiceArgs(strings.Fields(args)) &&
		(isKnownProjectBinaryName(info.gatewayBin) || hasProjectPathFingerprint(info.workDir))
}

func isOwnedWindowsUserSpec(spec WindowsUserServiceSpec) bool {
	if !strings.EqualFold(spec.Name, DefaultWindowsTaskName) && !strings.EqualFold(spec.Name, LegacyWindowsTaskName) {
		return false
	}
	if strings.TrimSpace(spec.BinaryPath) == "" {
		return false
	}
	if spec.Managed {
		return true
	}
	if isKnownProjectBinaryName(spec.BinaryPath) {
		return true
	}
	hasQR := false
	for _, a := range spec.Args {
		if strings.TrimSpace(a) == "-qr=false" || strings.TrimSpace(a) == "-qr=0" {
			hasQR = true
			break
		}
	}
	return hasQR && (hasProjectPathFingerprint(spec.DataDir) || hasProjectPathFingerprint(spec.LogPath))
}

func replaceXMLTagInnerFirst(docText, parentTag, childTag, escapedInner string) (string, error) {
	pStart := strings.Index(docText, "<"+parentTag)
	if pStart < 0 {
		return "", fmt.Errorf("missing <%s> in Windows task XML", parentTag)
	}
	openTag := "<" + childTag + ">"
	closeTag := "</" + childTag + ">"
	cStartRel := strings.Index(docText[pStart:], openTag)
	if cStartRel < 0 {
		return "", fmt.Errorf("missing %s inside <%s>", openTag, parentTag)
	}
	valStart := pStart + cStartRel + len(openTag)
	cEndRel := strings.Index(docText[valStart:], closeTag)
	if cEndRel < 0 {
		return "", fmt.Errorf("unclosed %s inside <%s>", openTag, parentTag)
	}
	valEnd := valStart + cEndRel
	return docText[:valStart] + escapedInner + docText[valEnd:], nil
}

func rewriteWindowsTaskXMLBinary(raw []byte, text string, info windowsTaskInspection, newBin string) ([]byte, error) {
	var updated string
	var err error
	if info.viaConhost {
		newArgs := "--headless " + QuoteWindowsArg(newBin) + info.argsSuffix
		escArgs, escErr := xmlEscape(newArgs)
		if escErr != nil {
			return nil, escErr
		}
		updated, err = replaceXMLTagInnerFirst(text, "Exec", "Arguments", escArgs)
	} else {
		escCmd, escErr := xmlEscape(newBin)
		if escErr != nil {
			return nil, escErr
		}
		updated, err = replaceXMLTagInnerFirst(text, "Exec", "Command", escCmd)
	}
	if err != nil {
		return nil, err
	}

	encoded := EncodeUTF16LEWithBOM(updated)
	if _, vErr := ParseWindowsTaskXMLMetadata(encoded); vErr != nil {
		return nil, fmt.Errorf("rewritten Windows task XML failed validation: %w", vErr)
	}
	return encoded, nil
}

func queryInstalledWindowsTaskXML(ctx context.Context, runCmd CommandRunner) (taskName string, rawXML []byte, isLegacyName bool, found bool) {
	if runCmd == nil {
		return "", nil, false, false
	}
	for i, name := range []string{DefaultWindowsTaskName, LegacyWindowsTaskName} {
		out, err := runCmd(ctx, 8*time.Second, "schtasks.exe", "/query", "/tn", name, "/xml")
		if err == nil && strings.TrimSpace(out) != "" {
			return name, []byte(out), i > 0, true
		}
	}
	return "", nil, false, false
}

func queryWindowsTaskRunningViaRunner(ctx context.Context, runCmd CommandRunner, taskName string) bool {
	if runCmd == nil {
		return false
	}
	name := strings.TrimSpace(taskName)
	if name == "" {
		name = DefaultWindowsTaskName
	}
	encoded := EncodePowerShellCommand(BuildWindowsTaskStateCOMScript(name))
	if out, err := runCmd(ctx, 5*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded); err == nil {
		if _, running, ok := ParseWindowsTaskStateOutput(out); ok {
			return running
		}
		if strings.TrimSpace(out) == "" {
			return true
		}
	}
	return false
}

func registerWindowsTaskBytes(ctx context.Context, runCmd CommandRunner, taskName string, xmlPayload []byte) error {
	tmpFile, err := os.CreateTemp("", "aggy-task-migrate-*.xml")
	if err != nil {
		return fmt.Errorf("create temp task XML: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(xmlPayload); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp task XML: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp task XML: %w", err)
	}

	out, err := runCmd(ctx, 15*time.Second, "schtasks.exe", "/create", "/tn", taskName, "/xml", tmpPath, "/f")
	if err != nil {
		return fmt.Errorf("schtasks /create failed: %w (%s)", err, strings.TrimSpace(out))
	}
	return nil
}

type windowsTaskRollbackState struct {
	origTaskName string
	isLegacyName bool
	origXML      []byte
	wasRunning   bool
}

func rollbackWindowsTaskAfterFailure(ctx context.Context, e MigrationEnv, st *windowsTaskRollbackState) {
	if st == nil || e.RunCmd == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	_, _ = e.RunCmd(ctx, 8*time.Second, "schtasks.exe", "/end", "/tn", DefaultWindowsTaskName)
	if st.isLegacyName && !strings.EqualFold(st.origTaskName, DefaultWindowsTaskName) {
		_, _ = e.RunCmd(ctx, 8*time.Second, "schtasks.exe", "/delete", "/tn", DefaultWindowsTaskName, "/f")
	}
	_ = registerWindowsTaskBytes(ctx, e.RunCmd, st.origTaskName, st.origXML)
	restoreBinaryBackupIfConfigured(e)
	if st.wasRunning {
		_, _ = e.RunCmd(ctx, 10*time.Second, "schtasks.exe", "/run", "/tn", st.origTaskName)
	}
}

func queryWindowsTaskExplicitStateViaRunner(ctx context.Context, runCmd CommandRunner, taskName string) (state string, running bool, known bool) {
	if runCmd == nil {
		return "", false, false
	}
	name := strings.TrimSpace(taskName)
	if name == "" {
		name = DefaultWindowsTaskName
	}
	encoded := EncodePowerShellCommand(BuildWindowsTaskStateCOMScript(name))
	if out, err := runCmd(ctx, 5*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded); err == nil {
		if st, run, ok := ParseWindowsTaskStateOutput(out); ok {
			return st, run, true
		}
	}
	return "", false, false
}

func stopWindowsScheduledTaskAndVerifyExited(ctx context.Context, runCmd CommandRunner, findPIDs func(context.Context) []int, taskName string, sleepFn func(time.Duration)) error {
	if runCmd == nil {
		return nil
	}
	if sleepFn == nil {
		sleepFn = time.Sleep
	}
	out, err := runCmd(ctx, 10*time.Second, "schtasks.exe", "/end", "/tn", taskName)
	if err != nil {
		if _, running, known := queryWindowsTaskExplicitStateViaRunner(ctx, runCmd, taskName); known && !running {
			if findPIDs == nil || len(findPIDs(ctx)) == 0 {
				return nil
			}
		}
		return fmt.Errorf("schtasks /end failed for %s: %w (%s)", taskName, err, strings.TrimSpace(out))
	}
	if findPIDs == nil {
		return nil
	}
	for poll := 0; poll < 16; poll++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		pids := findPIDs(ctx)
		if len(pids) == 0 {
			return nil
		}
		if poll+1 == 16 {
			return fmt.Errorf("timed out waiting for scheduled task %s processes %v to exit", taskName, pids)
		}
		sleepFn(250 * time.Millisecond)
	}
	return nil
}

func migrateWindowsTaskInternal(ctx context.Context, env MigrationEnv) (MigrationReport, *windowsTaskRollbackState, error) {
	e := env.withDefaults()
	taskName, rawXML, isLegacyName, found := queryInstalledWindowsTaskXML(ctx, e.RunCmd)
	if !found {
		return MigrationReport{}, nil, nil
	}

	info, decodedText, err := inspectWindowsTaskXML(rawXML)
	if err != nil {
		return MigrationReport{}, nil, fmt.Errorf("parse Windows task XML: %w", err)
	}
	if !isOwnedWindowsTask(taskName, info) {
		return MigrationReport{
			ManifestPath:   `\` + taskName,
			OldBinaryPath:  info.gatewayBin,
			ForeignSkipped: true,
		}, nil, ErrForeignService
	}

	oldBin := info.gatewayBin
	needBinUpdate := shouldMigrateBinaryPath(oldBin, e.NewBinaryPath, e.FileExists)
	if !isLegacyName && !needBinUpdate {
		return MigrationReport{
			Migrated:      false,
			OldBinaryPath: oldBin,
			NewBinaryPath: oldBin,
			ManifestPath:  `\` + taskName,
		}, nil, nil
	}

	targetBin := oldBin
	if needBinUpdate {
		targetBin = e.NewBinaryPath
	} else if isLegacyName && isEligibleTargetBinary(e.NewBinaryPath, e.FileExists) {
		targetBin = e.NewBinaryPath
	}

	newXMLBytes, err := rewriteWindowsTaskXMLBinary(rawXML, decodedText, info, targetBin)
	if err != nil {
		return MigrationReport{}, nil, err
	}

	backupBaseDir := e.DataDir
	if strings.TrimSpace(backupBaseDir) == "" && strings.TrimSpace(e.HomeDir) != "" {
		backupBaseDir = filepath.Join(e.HomeDir, ".agy")
	}
	if strings.TrimSpace(backupBaseDir) == "" {
		backupBaseDir = os.TempDir()
	}
	bakPath := filepath.Join(backupBaseDir, "backups", taskName+".xml.bak")
	if err := e.WriteManifest(bakPath, rawXML, 0600); err != nil {
		return MigrationReport{}, nil, fmt.Errorf("write Windows task XML backup: %w", err)
	}

	wasRunning := queryWindowsTaskRunningViaRunner(ctx, e.RunCmd, taskName)
	rbState := &windowsTaskRollbackState{
		origTaskName: taskName,
		isLegacyName: isLegacyName,
		origXML:      rawXML,
		wasRunning:   wasRunning,
	}

	if err := stopWindowsScheduledTaskAndVerifyExited(ctx, e.RunCmd, e.FindRunningPIDs, taskName, e.SleepFn); err != nil {
		restoreBinaryBackupIfConfigured(e)
		return MigrationReport{
			Migrated:     false,
			ManifestPath: `\` + taskName,
			BackupPath:   bakPath,
		}, nil, err
	}

	if err := registerWindowsTaskBytes(ctx, e.RunCmd, DefaultWindowsTaskName, newXMLBytes); err != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		restoreBinaryBackupIfConfigured(e)
		if bakData, rErr := os.ReadFile(bakPath); rErr == nil {
			_ = registerWindowsTaskBytes(ctx, e.RunCmd, taskName, bakData)
		} else {
			_ = registerWindowsTaskBytes(ctx, e.RunCmd, taskName, rawXML)
		}
		if wasRunning {
			_, _ = e.RunCmd(ctx, 10*time.Second, "schtasks.exe", "/run", "/tn", taskName)
		}
		return MigrationReport{
			ManifestPath: `\` + DefaultWindowsTaskName,
			BackupPath:   bakPath,
		}, nil, err
	}

	if isLegacyName {
		_, _ = e.RunCmd(ctx, 10*time.Second, "schtasks.exe", "/delete", "/tn", taskName, "/f")
	}

	return MigrationReport{
		Migrated:      true,
		OldBinaryPath: oldBin,
		NewBinaryPath: targetBin,
		ManifestPath:  `\` + DefaultWindowsTaskName,
		BackupPath:    bakPath,
	}, rbState, nil
}

// MigrateWindowsScheduledTask safely migrates an owned Windows Scheduled Task XML to env.NewBinaryPath.
func MigrateWindowsScheduledTask(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	rep, _, err := migrateWindowsTaskInternal(ctx, env)
	return rep, err
}

// MigrateWindowsUserServiceSpecIfNeeded migrates the zero-admin HKCU Run JSON spec if it points to a legacy binary.
func MigrateWindowsUserServiceSpecIfNeeded(dataDir, newBinaryPath string, fileExists func(string) bool, setRunReg func(name, cmdLine string) error) (MigrationReport, error) {
	specPath := WindowsUserServiceSpecPath(dataDir)
	origBytes, err := os.ReadFile(specPath)
	if err != nil {
		if os.IsNotExist(err) {
			return MigrationReport{}, nil
		}
		return MigrationReport{}, err
	}
	spec, err := LoadWindowsUserServiceSpec(dataDir)
	if err != nil {
		return MigrationReport{}, err
	}
	if !isOwnedWindowsUserSpec(spec) {
		return MigrationReport{ManifestPath: specPath, ForeignSkipped: true}, ErrForeignService
	}
	if !shouldMigrateBinaryPath(spec.BinaryPath, newBinaryPath, fileExists) {
		return MigrationReport{
			Migrated:      false,
			OldBinaryPath: spec.BinaryPath,
			NewBinaryPath: spec.BinaryPath,
			ManifestPath:  specPath,
		}, nil
	}

	oldBin := spec.BinaryPath
	bakPath := specPath + ".bak"
	if err := atomicWriteManifestDefault(bakPath, origBytes, 0600); err != nil {
		return MigrationReport{}, err
	}

	spec.Name = DefaultWindowsTaskName
	spec.Managed = true
	spec.BinaryPath = newBinaryPath
	var cmdTokens []string
	if strings.TrimSpace(spec.ConhostPath) != "" {
		cmdTokens = append(cmdTokens, strings.TrimSpace(spec.ConhostPath), "--headless", newBinaryPath)
	} else {
		cmdTokens = append(cmdTokens, newBinaryPath)
	}
	cmdTokens = append(cmdTokens, spec.Args...)
	spec.CommandLine = FormatWindowsArgs(cmdTokens)

	if err := SaveWindowsUserServiceSpec(dataDir, spec); err != nil {
		restoreManifestBytes(specPath, origBytes, 0600)
		return MigrationReport{ManifestPath: specPath, BackupPath: bakPath}, err
	}
	if setRunReg != nil {
		if err := setRunReg(DefaultWindowsTaskName, spec.CommandLine); err != nil {
			restoreManifestBytes(specPath, origBytes, 0600)
			return MigrationReport{ManifestPath: specPath, BackupPath: bakPath}, err
		}
	}
	return MigrationReport{
		Migrated:      true,
		OldBinaryPath: oldBin,
		NewBinaryPath: newBinaryPath,
		ManifestPath:  specPath,
		BackupPath:    bakPath,
	}, nil
}

// StartWindowsWithMigration runs automatic legacy binary migration and starts the Windows scheduled task,
// rolling back task XML and previous running state if start fails.
func StartWindowsWithMigration(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	e := env.withDefaults()
	_, _, _, found := queryInstalledWindowsTaskXML(ctx, e.RunCmd)
	if !found {
		return MigrationReport{}, ErrNotInstalled
	}
	rep, rbState, err := migrateWindowsTaskInternal(ctx, e)
	if err != nil {
		return rep, err
	}
	if e.RunCmd != nil {
		if out, err := e.RunCmd(ctx, 12*time.Second, "schtasks.exe", "/run", "/tn", DefaultWindowsTaskName); err != nil {
			if rep.Migrated {
				rollbackWindowsTaskAfterFailure(ctx, e, rbState)
				rep.Migrated = false
			}
			return rep, fmt.Errorf("schtasks /run failed: %w (%s)", err, strings.TrimSpace(out))
		}
	}
	if e.VerifyRunning != nil {
		if vErr := e.VerifyRunning(ctx); vErr != nil {
			if rep.Migrated {
				rollbackWindowsTaskAfterFailure(ctx, e, rbState)
				rep.Migrated = false
			}
			return rep, vErr
		}
	}
	return rep, nil
}

// RestartWindowsWithMigration runs automatic legacy binary migration (re-register task XML) and restarts the scheduled task,
// rolling back task XML and previous running state if start fails.
func RestartWindowsWithMigration(ctx context.Context, env MigrationEnv) (MigrationReport, error) {
	e := env.withDefaults()
	_, _, _, found := queryInstalledWindowsTaskXML(ctx, e.RunCmd)
	if !found {
		return MigrationReport{}, ErrNotInstalled
	}
	rep, rbState, err := migrateWindowsTaskInternal(ctx, e)
	if err != nil {
		return rep, err
	}
	if !rep.Migrated && e.RunCmd != nil {
		if stopErr := stopWindowsScheduledTaskAndVerifyExited(ctx, e.RunCmd, e.FindRunningPIDs, DefaultWindowsTaskName, e.SleepFn); stopErr != nil {
			return rep, stopErr
		}
	}
	if e.RunCmd != nil {
		if out, err := e.RunCmd(ctx, 12*time.Second, "schtasks.exe", "/run", "/tn", DefaultWindowsTaskName); err != nil {
			if rep.Migrated {
				rollbackWindowsTaskAfterFailure(ctx, e, rbState)
				rep.Migrated = false
			}
			return rep, fmt.Errorf("schtasks /run failed: %w (%s)", err, strings.TrimSpace(out))
		}
	}
	if e.VerifyRunning != nil {
		if vErr := e.VerifyRunning(ctx); vErr != nil {
			if rep.Migrated {
				rollbackWindowsTaskAfterFailure(ctx, e, rbState)
				rep.Migrated = false
			}
			return rep, vErr
		}
	}
	return rep, nil
}
