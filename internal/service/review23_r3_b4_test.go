package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func copyRepoFileForTest(t *testing.T, repoRoot, relPath, dstRoot string) string {
	t.Helper()
	src := filepath.Join(repoRoot, relPath)
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	fi, err := os.Stat(src)
	if err != nil {
		t.Fatalf("stat %s: %v", src, err)
	}
	dst := filepath.Join(dstRoot, relPath)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, raw, fi.Mode().Perm()); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
	return dst
}

func TestReview23R3_B4C_S01_ForeignUnitCorruptedWindowsTaskAndUninstallScript(t *testing.T) {
	t.Run("linux_foreign_unit_and_custom_filename_ownership", func(t *testing.T) {
		h := t.TempDir()
		if _, owned := isOwnedLinuxUnit(LinuxUnitPath(h), h, "[Service]\nExecStart=/opt/other/agy run -qr=false\n"); owned {
			t.Fatal("S01: foreign Linux unit `/opt/other/agy run -qr=false` MUST NOT be claimed as owned")
		}
		if _, owned := isOwnedLinuxUnit(LinuxUnitPath(h), h, "[Service]\nExecStart=/opt/other/agy unrelated\n# Environment=\"AGY_SERVICE_MANAGED=1\"\n"); owned {
			t.Fatal("S01: commented AGY_SERVICE_MANAGED=1 MUST NOT make foreign unit owned")
		}
		if _, owned := isOwnedLinuxUnit(LinuxUnitPath(h), h, "[Service]\nExecStart=/opt/other/agy run\nEnvironment=\"AGY_SERVICE_MANAGED=0\"\n"); owned {
			t.Fatal("S01: AGY_SERVICE_MANAGED=0 MUST NOT make foreign unit owned")
		}

		// Valid custom unit filename inside ~/.config/systemd/user/ with explicit managed marker must be recognized.
		customUnitPath := filepath.Join(h, ".config", "systemd", "user", "custom-aggy-node.service")
		ownedCustomText, err := RenderLinuxUnit(InstallConfig{
			BinaryPath: "/opt/custom/my-runner",
			DataDir:    filepath.Join(h, ".agy"),
			LogPath:    filepath.Join(h, ".agy", "logs", "service.log"),
		}, h)
		if err != nil {
			t.Fatal(err)
		}
		if _, owned := isOwnedLinuxUnit(customUnitPath, h, ownedCustomText); !owned {
			t.Fatal("S01: owned custom-named systemd unit with AGY_SERVICE_MANAGED=1 must be recognized")
		}
	})

	t.Run("windows_unparseable_task_xml_never_stops_or_deletes", func(t *testing.T) {
		h := t.TempDir()
		var calls []string
		m := newWindowsServiceController(h, "", "", WindowsPlatformOps{
			RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
				calls = append(calls, strings.Join(args, " "))
				return "", nil
			},
			RunStdout: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
				return "<Task><Actions>", nil
			},
			Sleep: func(time.Duration) {},
		})
		removed, err := m.Uninstall(context.Background())
		if removed || err == nil || len(calls) != 0 {
			t.Fatalf("S01: corrupted/unparseable Windows task XML must leave task untouched with error: removed=%t err=%v calls=%v",
				removed, err, calls)
		}
	})

	t.Run("uninstall_sh_empty_path_skips_qr_false_and_commented_managed_flag", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX bash uninstall section test runs on Unix hosts")
		}
		repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		rawBytes, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "uninstall.sh"))
		if err != nil {
			t.Fatal(err)
		}
		raw := string(rawBytes)
		startIdx := strings.Index(raw, "# 0. 先卸载")
		endIdx := strings.Index(raw, "# 1. 停止运行")
		if startIdx < 0 || endIdx <= startIdx {
			t.Fatal("missing uninstall section anchors in scripts/uninstall.sh")
		}
		section := raw[startIdx:endIdx]

		mock := `exec 3>&1
uname() { echo Linux; }
id() { echo 999; }
msg() { :; }
systemctl() { printf "mock systemctl %s\n" "$*" >&3; }
rm() {
  printf "mock rm %s\n" "$*" >&3
  for arg in "$@"; do
    case "$arg" in -*) ;; *) /bin/rm -f "$arg" ;; esac
  done
}
`
		for _, unitText := range []string{
			"[Service]\nExecStart=/opt/other/agy run -qr=false\n",
			"[Service]\nExecStart=/opt/other/agy unrelated-operation\n# AGY_SERVICE_MANAGED=0\n",
			"[Service]\nExecStart=/opt/other/agy unrelated-operation\n; AGY_SERVICE_MANAGED=1\nEnvironment=\"AGY_SERVICE_MANAGED=0\"\n",
		} {
			tmpHome := t.TempDir()
			emptyBin := filepath.Join(tmpHome, "empty")
			_ = os.MkdirAll(emptyBin, 0700)
			unitFile := filepath.Join(tmpHome, ".config", "systemd", "user", "agy.service")
			_ = os.MkdirAll(filepath.Dir(unitFile), 0700)
			if err := os.WriteFile(unitFile, []byte(unitText), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/bash", "-c", mock+section)
			cmd.Dir = tmpHome
			cmd.Env = []string{"PATH=" + emptyBin, "HOME=" + tmpHome}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("bash execution failed in empty PATH: %v\n%s", err, string(out))
			}
			if strings.TrimSpace(string(out)) != "" {
				t.Fatalf("S01: foreign unit %q triggered mock calls in uninstall.sh: %s", unitText, strings.TrimSpace(string(out)))
			}
			if _, sErr := os.Stat(unitFile); sErr != nil {
				t.Fatalf("S01: foreign unit was deleted: %v", sErr)
			}
		}

		// Positive check: owned custom-named unit in ~/.config/systemd/user/ is uninstalled cleanly in empty PATH.
		tmpOwned := t.TempDir()
		emptyBin := filepath.Join(tmpOwned, "empty")
		_ = os.MkdirAll(emptyBin, 0700)
		customUnit := filepath.Join(tmpOwned, ".config", "systemd", "user", "my-custom-aggy.service")
		_ = os.MkdirAll(filepath.Dir(customUnit), 0700)
		ownedUnitBody, err := RenderLinuxUnit(InstallConfig{
			BinaryPath: filepath.Join(tmpOwned, "bin", "custom-bin"),
			DataDir:    filepath.Join(tmpOwned, ".agy"),
			LogPath:    filepath.Join(tmpOwned, ".agy", "logs", "service.log"),
		}, tmpOwned)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(customUnit, []byte(ownedUnitBody), 0600)
		cmdOwned := exec.Command("/bin/bash", "-c", mock+section)
		cmdOwned.Dir = tmpOwned
		cmdOwned.Env = []string{"PATH=" + emptyBin, "HOME=" + tmpOwned}
		outOwned, err := cmdOwned.CombinedOutput()
		if err != nil {
			t.Fatalf("owned custom unit uninstall failed: %v\n%s", err, string(outOwned))
		}
		if !strings.Contains(string(outOwned), "mock systemctl --user disable --now my-custom-aggy.service") ||
			!strings.Contains(string(outOwned), "mock rm -f "+customUnit) {
			t.Fatalf("expected owned custom unit to be disabled and removed, got:\n%s", string(outOwned))
		}
	})
}

func TestReview23R3_B4C_S01_WindowsLegacyHKCURunCompleteUninstall(t *testing.T) {
	// 1. Legacy MultigravityGateway entry alone -> removed cleanly, entries_left == 0.
	h := t.TempDir()
	left := map[string]string{LegacyWindowsTaskName: `C:\Programs\mgy.exe run -qr=false`}
	m := newWindowsServiceController(h, "", "", WindowsPlatformOps{
		QueryHKCURun:  func(name string) (string, bool) { s, ok := left[name]; return s, ok },
		DeleteHKCURun: func(name string) (bool, error) { _, ok := left[name]; delete(left, name); return ok, nil },
		Sleep:         func(time.Duration) {},
	})
	ok, err := m.Uninstall(context.Background())
	if !ok || err != nil || len(left) != 0 {
		t.Fatalf("S01: expected legacy HKCU Run entry removed cleanly, got removed=%t err=%v entries_left=%d",
			ok, err, len(left))
	}

	// 2. Foreign legacy MultigravityGateway entry -> rejected untouched with 0 deletions.
	foreignMap := map[string]string{LegacyWindowsTaskName: `C:\OtherApp\agy.exe --daemon`}
	mForeign := newWindowsServiceController(t.TempDir(), "", "", WindowsPlatformOps{
		QueryHKCURun:  func(name string) (string, bool) { s, ok := foreignMap[name]; return s, ok },
		DeleteHKCURun: func(name string) (bool, error) { delete(foreignMap, name); return true, nil },
		Sleep:         func(time.Duration) {},
	})
	okF, errF := mForeign.Uninstall(context.Background())
	if okF || !errors.Is(errF, ErrForeignService) || len(foreignMap) != 1 {
		t.Fatalf("S01: expected foreign legacy HKCU entry untouched, got removed=%t err=%v left=%d",
			okF, errF, len(foreignMap))
	}
}

func TestReview23R3_B4C_R02_LinuxMigrationDisableEnableErrorsAndWindowsStopFailure(t *testing.T) {
	for _, failOp := range []string{"disable", "enable"} {
		t.Run("linux_legacy_unit_fail_"+failOp+"_rolls_back_and_preserves_old_unit", func(t *testing.T) {
			h := t.TempDir()
			cfg := InstallConfig{
				DataDir:    filepath.Join(h, ".agy"),
				Mode:       "run",
				BinaryPath: "/opt/custom/agy",
				LogPath:    "/mnt/archive/logs/service.log",
			}
			oldUnitPath := filepath.Join(filepath.Dir(LinuxUnitPath(h)), LegacyLinuxUnitMgy)
			if err := os.MkdirAll(filepath.Dir(oldUnitPath), 0700); err != nil {
				t.Fatal(err)
			}
			origText := renderLegacyV170LinuxUnit(cfg)
			if err := os.WriteFile(oldUnitPath, []byte(origText), 0600); err != nil {
				t.Fatal(err)
			}

			var calls []string
			env := MigrationEnv{
				HomeDir:       h,
				DataDir:       cfg.DataDir,
				NewBinaryPath: filepath.Join(h, "aggy"),
				RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
					calls = append(calls, strings.Join(args, " "))
					if len(args) > 1 && args[1] == "is-active" {
						return "active", nil
					}
					if len(args) > 1 && args[1] == failOp {
						return "", errors.New("simulated failed " + args[1])
					}
					return "", nil
				},
			}
			r, err := RestartLinuxWithMigration(context.Background(), env)
			if err == nil || r.Migrated {
				t.Fatalf("R02: expected RestartLinuxWithMigration failure when %s fails, got migrated=%v err=%v calls=%v",
					failOp, r.Migrated, err, calls)
			}
			restoredBytes, oldErr := os.ReadFile(oldUnitPath)
			if oldErr != nil || string(restoredBytes) != origText {
				t.Fatalf("R02: legacy unit %s must remain intact on %s failure: statErr=%v", oldUnitPath, failOp, oldErr)
			}
			if _, newErr := os.Stat(LinuxUnitPath(h)); !os.IsNotExist(newErr) {
				t.Fatalf("R02: uncommitted new unit %s must be removed on %s rollback, statErr=%v", LinuxUnitPath(h), failOp, newErr)
			}
		})
	}

	t.Run("windows_failed_stop_aborts_restart_with_error_and_zero_starts", func(t *testing.T) {
		h := t.TempDir()
		stopped, started := 0, 0
		m := newWindowsServiceController(h, "", "", WindowsPlatformOps{
			QueryHKCURun: func(name string) (string, bool) {
				return `C:\Programs\aggy.exe run -qr=false`, name == DefaultWindowsTaskName
			},
			FindRunningPIDs: func(context.Context) []int { return []int{1729} },
			RunStdout: func(context.Context, time.Duration, string, ...string) (string, error) {
				return "", errors.New("no task")
			},
			RunCmd: func(_ context.Context, _ time.Duration, name string, _ ...string) (string, error) {
				if strings.EqualFold(name, "taskkill.exe") {
					stopped++
				}
				return "", errors.New("simulated no permission")
			},
			StartDetachedProcess: func(string, []string, string) error {
				started++
				return nil
			},
			Sleep: func(time.Duration) {},
		})
		err := m.Restart(context.Background())
		if err == nil || stopped == 0 || started != 0 {
			t.Fatalf("R02: Windows failed stop must return error with starts=0: stops=%d starts=%d err=%v",
				stopped, started, err)
		}
	})
}

func TestReview23R3_B4C_R02_MakefileInstallLocalBackupSignRestartHealthAndRollback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX Makefile install-local test runs on Unix hosts")
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	makefilePath := filepath.Join(repoRoot, "Makefile")

	// 1. `make -n -o build install-local` must exhibit service restart & health verification steps (not bare cp/mv only).
	dryCmd := exec.Command("make", "-n", "-f", makefilePath, "-o", "build", "install-local")
	dryCmd.Dir = repoRoot
	dryCmd.Env = append(os.Environ(), "HOME="+t.TempDir())
	dryOut, err := dryCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n install-local failed: %v\n%s", err, string(dryOut))
	}
	dryText := string(dryOut)
	if !strings.Contains(dryText, "codesign-macos.sh") ||
		!strings.Contains(dryText, "service") ||
		!strings.Contains(dryText, "restart") {
		t.Fatalf("R02: make -n install-local missing codesign + service restart + health verification pipeline:\n%s", dryText)
	}

	// 2. Execute real Makefile install-local recipe against isolated temp HOME & mock binaries (0 host side effects).
	runSimulatedInstall := func(t *testing.T, failHealth bool) (events []string, finalInstalled string, runErr error) {
		t.Helper()
		tmp := t.TempDir()
		homeDir := filepath.Join(tmp, "home")
		installDir := filepath.Join(homeDir, ".local", "bin")
		stageBinDir := filepath.Join(tmp, "work", "bin")
		scriptsDir := filepath.Join(tmp, "work", "scripts")
		for _, d := range []string{installDir, stageBinDir, scriptsDir} {
			if err := os.MkdirAll(d, 0755); err != nil {
				t.Fatal(err)
			}
		}
		logFile := filepath.Join(tmp, "events.log")

		// Mock old v1.7.0 binary already installed in ~/.local/bin/aggy
		oldBinScript := `#!/usr/bin/env bash
echo "old:$*" >> "` + logFile + `"
if [ "${1:-}" = "version" ]; then echo "AnGe-Gravity (aggy) 1.7.0"; exit 0; fi
if [ "${1:-}" = "service" ] && [ "${2:-}" = "status" ]; then echo "State: running (PID 111)"; exit 0; fi
if [ "${1:-}" = "service" ] && [ "${2:-}" = "restart" ]; then exit 0; fi
exit 0
`
		if err := os.WriteFile(filepath.Join(installDir, "aggy"), []byte(oldBinScript), 0755); err != nil {
			t.Fatal(err)
		}

		// Mock newly built v1.8.0 binary in work/bin/aggy
		restartExit := "0"
		if failHealth {
			restartExit = "1"
		}
		newBinScript := `#!/usr/bin/env bash
echo "new:$*" >> "` + logFile + `"
if [ "${1:-}" = "version" ]; then echo "AnGe-Gravity (aggy) 1.8.0"; exit 0; fi
if [ "${1:-}" = "service" ] && [ "${2:-}" = "status" ]; then
    pid=222
    if [ -f "$HOME/restarted" ]; then pid=223; fi
    printf '{"installed":true,"running":true,"pid":%s,"healthy":true,"version":"1.8.0","expected_version":"1.8.0","version_match":true,"exit_code":0}\n' "$pid"
    exit 0
fi
if [ "${1:-}" = "service" ] && [ "${2:-}" = "restart" ]; then : > "$HOME/restarted"; exit ` + restartExit + `; fi
exit 0
`
		if err := os.WriteFile(filepath.Join(stageBinDir, "aggy"), []byte(newBinScript), 0755); err != nil {
			t.Fatal(err)
		}

		// Mock codesign-macos.sh recording exact target signed
		codesignScript := `#!/usr/bin/env bash
echo "codesign:$(basename "$1")" >> "` + logFile + `"
exit 0
`
		if err := os.WriteFile(filepath.Join(scriptsDir, "codesign-macos.sh"), []byte(codesignScript), 0755); err != nil {
			t.Fatal(err)
		}

		// Mock health verifier command
		healthExit := "0"
		if failHealth {
			healthExit = "1"
		}
		healthScript := filepath.Join(tmp, "mock-health.sh")
		if err := os.WriteFile(healthScript, []byte("#!/usr/bin/env bash\necho \"healthcheck\" >> \""+logFile+"\"\nexit "+healthExit+"\n"), 0755); err != nil {
			t.Fatal(err)
		}

		cmd := exec.Command("make", "-f", makefilePath, "-o", "build", "install-local",
			"HOME="+homeDir,
			"AGY_INSTALL_HEALTH_CMD="+healthScript,
		)
		cmd.Dir = filepath.Join(tmp, "work")
		cmd.Env = []string{
			"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
			"HOME=" + homeDir,
		}
		out, rErr := cmd.CombinedOutput()
		_ = out
		rawLog, _ := os.ReadFile(logFile)
		for _, ln := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
			if strings.TrimSpace(ln) != "" {
				events = append(events, strings.TrimSpace(ln))
			}
		}
		installedBytes, _ := os.ReadFile(filepath.Join(installDir, "aggy"))
		return events, string(installedBytes), rErr
	}

	// Happy path: backup -> codesign -> replace -> restart -> healthcheck succeeds, new binary remains installed.
	evOK, binOK, errOK := runSimulatedInstall(t, false)
	if errOK != nil {
		t.Fatalf("simulated install-local happy path failed: %v (events=%v)", errOK, evOK)
	}
	if !strings.Contains(binOK, "1.8.0") {
		t.Fatalf("expected 1.8.0 binary installed after healthy upgrade")
	}
	joinedOK := strings.Join(evOK, " -> ")
	wantSignEvent := "codesign:aggy.new"
	if runtime.GOOS == "darwin" {
		wantSignEvent = "codesign:.AnGe-Gravity.app.new"
	}
	if !strings.Contains(joinedOK, wantSignEvent) || !strings.Contains(joinedOK, "new:service restart") || !strings.Contains(joinedOK, "healthcheck") {
		t.Fatalf("expected %s -> new:service restart -> healthcheck sequence, got: %s", wantSignEvent, joinedOK)
	}

	// Failure path: restart / health verification fails -> must roll back to old 1.7.0 binary, restart old service, and exit non-zero!
	evFail, binFail, errFail := runSimulatedInstall(t, true)
	if errFail == nil {
		t.Fatalf("expected install-local to fail when service restart / health check fails, events=%v", evFail)
	}
	if !strings.Contains(binFail, "1.7.0") {
		t.Fatalf("R02: install-local did NOT roll back binary to 1.7.0 after restart/health failure!")
	}
	joinedFail := strings.Join(evFail, " -> ")
	if !strings.Contains(joinedFail, "old:service restart") {
		t.Fatalf("R02: install-local rollback did NOT restart restored 1.7.0 binary: %s", joinedFail)
	}
}

func TestReview23R3_B4C_R03_BumpVersionDetectsPlatformDriftAndPreservesRollback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX bump-version.sh test runs on Unix hosts")
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	setupTempRepo := func(t *testing.T) string {
		t.Helper()
		tmp := t.TempDir()
		for _, rel := range []string{
			"cmd/gateway/main.go",
			"ios/Multigravity.xcodeproj/project.pbxproj",
			"android/app/build.gradle.kts",
			".github/workflows/release.yml",
			"scripts/bump-version.sh",
		} {
			copyRepoFileForTest(t, repoRoot, rel, tmp)
		}
		return tmp
	}

	runBump := func(dir string, extraEnv []string, args ...string) (string, error) {
		cmd := exec.Command("./scripts/bump-version.sh", args...)
		cmd.Dir = dir
		cmd.Env = append([]string{
			"PATH=/opt/homebrew/bin:/usr/bin:/bin:/usr/local/bin",
			"HOME=" + dir,
		}, extraEnv...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// Read current version dynamically from cmd/gateway/main.go so future version bumps remain valid.
	mainRaw, err := os.ReadFile(filepath.Join(repoRoot, "cmd/gateway/main.go"))
	if err != nil {
		t.Fatalf("read cmd/gateway/main.go: %v", err)
	}
	verMatch := regexp.MustCompile(`(?m)^var\s+Version\s*=\s*"(\d+\.\d+\.\d+)"`).FindSubmatch(mainRaw)
	if len(verMatch) != 2 {
		t.Fatal("failed to parse var Version from cmd/gateway/main.go")
	}
	curVer := string(verMatch[1])

	// 1. Clean repo copy passes --dry-run patch.
	cleanDir := setupTempRepo(t)
	if out, err := runBump(cleanDir, nil, "--dry-run", "patch"); err != nil {
		t.Fatalf("clean --dry-run patch failed: %v\n%s", err, out)
	}

	// 2. Android versionName drift ("9.9.9") MUST fail even in --dry-run!
	driftAndroid := setupTempRepo(t)
	gradlePath := filepath.Join(driftAndroid, "android/app/build.gradle.kts")
	gradleRaw, _ := os.ReadFile(gradlePath)
	mutGradle := strings.Replace(string(gradleRaw), `versionName = "`+curVer+`"`, `versionName = "9.9.9"`, 1)
	if mutGradle == string(gradleRaw) {
		t.Fatalf("failed to mutate Android versionName %q", curVer)
	}
	_ = os.WriteFile(gradlePath, []byte(mutGradle), 0644)
	if out, err := runBump(driftAndroid, nil, "--dry-run", "patch"); err == nil {
		t.Fatalf("R03: expected --dry-run to fail when Android declares 9.9.9 while main.go is %s, got exit 0:\n%s", curVer, out)
	}

	// 3. iOS MARKETING_VERSION drift ("9.9.9") MUST fail even in --dry-run!
	driftIOS := setupTempRepo(t)
	pbxPath := filepath.Join(driftIOS, "ios/Multigravity.xcodeproj/project.pbxproj")
	pbxRaw, _ := os.ReadFile(pbxPath)
	mutPbx := strings.Replace(string(pbxRaw), "MARKETING_VERSION = "+curVer+";", "MARKETING_VERSION = 9.9.9;", 1)
	if mutPbx == string(pbxRaw) {
		t.Fatalf("failed to mutate iOS MARKETING_VERSION %q", curVer)
	}
	_ = os.WriteFile(pbxPath, []byte(mutPbx), 0644)
	if out, err := runBump(driftIOS, nil, "--dry-run", "patch"); err == nil {
		t.Fatalf("R03: expected --dry-run to fail when iOS MARKETING_VERSION drifts, got exit 0:\n%s", out)
	}

	// 4. Workflow tag default drift ("v9.9.9") MUST fail even in --dry-run!
	driftWF := setupTempRepo(t)
	wfPath := filepath.Join(driftWF, ".github/workflows/release.yml")
	wfRaw, _ := os.ReadFile(wfPath)
	mutWF := strings.Replace(string(wfRaw), "default: 'v"+curVer+"'", "default: 'v9.9.9'", 1)
	if mutWF == string(wfRaw) {
		t.Fatalf("failed to mutate workflow default tag v%s", curVer)
	}
	_ = os.WriteFile(wfPath, []byte(mutWF), 0644)
	if out, err := runBump(driftWF, nil, "--dry-run", "patch"); err == nil {
		t.Fatalf("R03: expected --dry-run to fail when release.yml default tag drifts, got exit 0:\n%s", out)
	}

	// 5. Mid-flight write interruption rolls back all 4 files byte-for-byte.
	rbDir := setupTempRepo(t)
	targets := []string{
		"cmd/gateway/main.go",
		"ios/Multigravity.xcodeproj/project.pbxproj",
		"android/app/build.gradle.kts",
		".github/workflows/release.yml",
	}
	origSnaps := make(map[string][]byte, len(targets))
	for _, rel := range targets {
		b, _ := os.ReadFile(filepath.Join(rbDir, rel))
		origSnaps[rel] = b
	}
	if _, err := runBump(rbDir, []string{"AGY_BUMP_FAIL_AFTER_STEP=2"}, "patch"); err == nil {
		t.Fatal("expected injected mid-flight bump failure")
	}
	for _, rel := range targets {
		got, _ := os.ReadFile(filepath.Join(rbDir, rel))
		if !bytes.Equal(got, origSnaps[rel]) {
			t.Fatalf("R03: rollback failed to restore %s byte-for-byte", rel)
		}
	}
}

type r3B4LogSink struct {
	bytes.Buffer
	ch chan struct{}
}

func (s *r3B4LogSink) Write(p []byte) (int, error) {
	n, err := s.Buffer.Write(p)
	select {
	case s.ch <- struct{}{}:
	default:
	}
	return n, err
}

func TestReview23R3_B4C_R04_FollowLogsSameInodeEqualSizeRewriteAndCustomLogPreservation(t *testing.T) {
	t.Run("same_inode_truncate_and_equal_length_rewrite_streams_new_content", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "service.log")
		if err := os.WriteFile(p, []byte("old\n"), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		out := &r3B4LogSink{ch: make(chan struct{}, 4)}
		done := make(chan error, 1)
		go func() { done <- FollowLogs(ctx, p, 1, out) }()

		select {
		case <-out.ch:
		case <-time.After(time.Second):
			t.Fatal("timeout waiting for initial FollowLogs output")
		}

		// Truncate & equal-size 4-byte rewrite on the exact same inode.
		if err := os.WriteFile(p, []byte("new\n"), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(210 * time.Millisecond)
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("FollowLogs error: %v", err)
		}
		if got := out.String(); got != "old\nnew\n" {
			t.Fatalf("R04: FollowLogs missed same-inode equal-size rewrite: got %q, want %q", got, "old\nnew\n")
		}
	})

	t.Run("normal_append_never_rereads_prior_lines", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "append.log")
		if err := os.WriteFile(p, []byte("line1\n"), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		out := &r3B4LogSink{ch: make(chan struct{}, 4)}
		done := make(chan error, 1)
		go func() { done <- FollowLogs(ctx, p, 5, out) }()

		select {
		case <-out.ch:
		case <-time.After(time.Second):
			t.Fatal("timeout waiting for initial line1")
		}

		f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, "line2\n"); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()

		time.Sleep(210 * time.Millisecond)
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("FollowLogs error: %v", err)
		}
		if got := out.String(); got != "line1\nline2\n" {
			t.Fatalf("R04: normal append duplicated or missed output: got %q, want %q", got, "line1\nline2\n")
		}
	})

	t.Run("custom_archive_service_log_not_marked_as_legacy_default", func(t *testing.T) {
		h := t.TempDir()
		customCfg := InstallConfig{
			DataDir:    filepath.Join(h, ".agy"),
			Mode:       "run",
			BinaryPath: "/opt/custom/agy",
			LogPath:    "/mnt/archive/logs/service.log",
		}
		_, linuxCustom := isLegacyDefaultLinuxAppendLog(renderLegacyV170LinuxUnit(customCfg))
		infoCustom, err := parseDarwinPlistInspection([]byte(renderLegacyV170DarwinPlist(customCfg, h)))
		if err != nil {
			t.Fatal(err)
		}
		_, darwinCustom := isLegacyDefaultDarwinAppendLog(infoCustom)
		if linuxCustom || darwinCustom {
			t.Fatalf("R04: custom `/mnt/archive/logs/service.log` must NOT be marked as legacy default: linux=%t darwin=%t",
				linuxCustom, darwinCustom)
		}

		// Known default ~/.agy/logs/service.log MUST still be recognized for legacy log migration.
		defaultCfg := customCfg
		defaultCfg.LogPath = filepath.Join(h, ".agy", "logs", "service.log")
		if _, okL := isLegacyDefaultLinuxAppendLog(renderLegacyV170LinuxUnit(defaultCfg)); !okL {
			t.Fatal("expected ~/.agy/logs/service.log to be recognized as legacy default on Linux")
		}
		infoDefault, err := parseDarwinPlistInspection([]byte(renderLegacyV170DarwinPlist(defaultCfg, h)))
		if err != nil {
			t.Fatal(err)
		}
		if _, okD := isLegacyDefaultDarwinAppendLog(infoDefault); !okD {
			t.Fatal("expected ~/.agy/logs/service.log to be recognized as legacy default on Darwin")
		}
	})
}

func TestReview23R3_B4C_R02_WindowsProcessIdentityFilterAndProductionVerifier(t *testing.T) {
	t.Run("windows_process_filter_excludes_foreign_or_unreadable_same_named_binaries", func(t *testing.T) {
		cimOut := strings.Join([]string{
			"100\taggy.exe\tC:\\Users\\Alice\\.local\\bin\\aggy.exe\t\"C:\\Users\\Alice\\.local\\bin\\aggy.exe\" run -qr=false",
			"200\taggy.exe\tC:\\Program Files\\OtherVendor\\aggy.exe\t\"C:\\Program Files\\OtherVendor\\aggy.exe\" --agent",
			"300\tmgy.exe\t\t",
			"400\taggy.exe\tC:\\Users\\Alice\\.local\\bin\\aggy.exe\t\"C:\\Users\\Alice\\.local\\bin\\aggy.exe\" service restart",
		}, "\r\n")
		procs := ParseWindowsCIMProcessOutput(cimOut)
		got := FilterOwnedWindowsServiceProcesses(400, `C:\Users\Alice\.local\bin\aggy.exe`, `C:\Users\Alice\.agy`, procs)
		if len(got) != 1 || got[0] != 100 {
			t.Fatalf("R02: expected only owned service PID [100], got %v", got)
		}
	})

	t.Run("production_verifier_wires_backup_and_rolls_back_on_version_mismatch", func(t *testing.T) {
		tmp := t.TempDir()
		dataDir := filepath.Join(tmp, ".agy")
		oldBin := `C:\Users\Alice\.local\bin\agy.exe`
		newBin := filepath.Join(tmp, "aggy.exe")
		bakBin := filepath.Join(tmp, "aggy.exe.bak")
		if err := os.WriteFile(bakBin, []byte("old-binary-v1.7.0"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(newBin, []byte("new-binary-v1.8.0"), 0755); err != nil {
			t.Fatal(err)
		}

		t.Setenv("AGY_UPGRADE_BACKUP_BIN", bakBin)
		t.Setenv("AGY_UPGRADE_TARGET_BIN", newBin)
		t.Setenv("AGY_EXPECTED_VERSION", "1.8.0")

		oldCmd, oldArgs, err := BuildWindowsRunCommandLine(InstallConfig{
			BinaryPath: oldBin,
			DataDir:    dataDir,
			LogPath:    DefaultLogPath(dataDir),
			Port:       59123,
		}, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := SaveWindowsUserServiceSpec(dataDir, WindowsUserServiceSpec{
			Backend:     WindowsBackendHKCURun,
			Name:        DefaultWindowsTaskName,
			BinaryPath:  oldBin,
			Args:        oldArgs,
			DataDir:     dataDir,
			LogPath:     DefaultLogPath(dataDir),
			CommandLine: oldCmd,
		}); err != nil {
			t.Fatal(err)
		}

		regStore := map[string]string{DefaultWindowsTaskName: oldCmd}
		runningPIDs := []int{801}
		healthVer := "1.7.0" // simulate stale/mismatched version after restart

		ctrl := newWindowsServiceController(dataDir, DefaultWindowsTaskName, DefaultLogPath(dataDir), WindowsPlatformOps{
			ResolveBinaryPath: func(_ string) (string, error) { return newBin, nil },
			FileExists:        func(_ string) bool { return true },
			Sleep:             func(time.Duration) {},
			QueryHKCURun:      func(name string) (string, bool) { v, ok := regStore[name]; return v, ok },
			SetHKCURun:        func(name, cmdLine string) error { regStore[name] = cmdLine; return nil },
			DeleteHKCURun:     func(name string) (bool, error) { _, ok := regStore[name]; delete(regStore, name); return ok, nil },
			FindRunningPIDs:   func(context.Context) []int { return append([]int(nil), runningPIDs...) },
			RunCmd: func(_ context.Context, _ time.Duration, name string, _ ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") {
					return "", errors.New("no task")
				}
				if strings.EqualFold(name, "taskkill.exe") {
					runningPIDs = nil
					return "ok", nil
				}
				return "", nil
			},
			StartDetachedProcess: func(_ string, _ []string, _ string) error {
				runningPIDs = []int{902}
				return nil
			},
			ProbeHealth: func(port int) (bool, string) {
				if port != 59123 {
					t.Errorf("expected custom manifest port 59123, got %d", port)
				}
				return true, healthVer
			},
		})

		// 1. Version mismatch (got 1.7.0, want 1.8.0) -> Restart fails AND restores binary backup + old spec!
		if err := ctrl.Restart(context.Background()); err == nil {
			t.Fatal("expected Restart to fail when /healthz reports mismatched version 1.7.0 != 1.8.0")
		}
		restoredBin, _ := os.ReadFile(newBin)
		if string(restoredBin) != "old-binary-v1.7.0" {
			t.Fatalf("expected binary backup restored on health version mismatch, got %q", string(restoredBin))
		}
		restoredSpec, _ := LoadWindowsUserServiceSpec(dataDir)
		if restoredSpec.BinaryPath != oldBin {
			t.Fatalf("expected spec BinaryPath rolled back to %q, got %q", oldBin, restoredSpec.BinaryPath)
		}

		// 2. When /healthz reports matching version 1.8.0 -> Restart succeeds and migrates cleanly!
		_ = os.WriteFile(newBin, []byte("new-binary-v1.8.0"), 0755)
		healthVer = "1.8.0"
		if err := ctrl.Restart(context.Background()); err != nil {
			t.Fatalf("expected Restart to succeed when /healthz reports 1.8.0, got %v", err)
		}
	})
}
