package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/logx"
)

func renderLegacyV170DarwinPlist(cfg InstallConfig, homeDir string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.agy.gateway</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>%s</string>
		<string>-qr=false</string>
	</array>
	<key>WorkingDirectory</key>
	<string>%s</string>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>EnvironmentVariables</key>
	<dict>
		<key>HOME</key>
		<string>%s</string>
	</dict>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, cfg.BinaryPath, cfg.Mode, cfg.DataDir, homeDir, cfg.LogPath, cfg.LogPath)
}

func renderLegacyV170LinuxUnit(cfg InstallConfig) string {
	return fmt.Sprintf(`[Unit]
Description=AnGe-Gravity (agy) Gateway Service
After=network-online.target

[Service]
Type=simple
WorkingDirectory=%s
ExecStart=%s %s -qr=false
Restart=always
StandardOutput=append:%s
StandardError=append:%s

[Install]
WantedBy=default.target
`, cfg.DataDir, quoteSystemdArg(cfg.BinaryPath), cfg.Mode, cfg.LogPath, cfg.LogPath)
}

func TestReview23_R02_CustomBinaryOwnershipAndForeignRejection(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()

	customBin := filepath.Join(home, "aggy-1.8.0")
	if err := os.WriteFile(customBin, []byte("custom-aggy-1.8.0"), 0755); err != nil {
		t.Fatal(err)
	}
	resolvedCustom, err := ResolveBinaryPath(customBin)
	if err != nil {
		t.Fatal(err)
	}

	cfg := InstallConfig{
		BinaryPath: resolvedCustom,
		Mode:       "run",
		DataDir:    filepath.Join(home, ".agy"),
		LogPath:    filepath.Join(home, ".agy", "logs", "service.log"),
	}
	env := MigrationEnv{
		HomeDir:       home,
		DataDir:       cfg.DataDir,
		NewBinaryPath: filepath.Join(home, ".local", "bin", "aggy"),
		RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
			return "", nil
		},
	}

	// 1. Owned custom binary `aggy-1.8.0` on Darwin & Linux must be accepted (ForeignSkipped=false, err=nil).
	plistPath := DarwinPlistPath(home)
	plistText, err := RenderDarwinPlist(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plistPath, []byte(plistText), 0600); err != nil {
		t.Fatal(err)
	}
	rep, err := RestartDarwinWithMigration(ctx, env)
	if err != nil || rep.ForeignSkipped {
		t.Fatalf("Darwin custom binary aggy-1.8.0 rejected: rep=%+v err=%v", rep, err)
	}

	unitPath := LinuxUnitPath(home)
	unitText, err := RenderLinuxUnit(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unitPath, []byte(unitText), 0600); err != nil {
		t.Fatal(err)
	}
	rep, err = RestartLinuxWithMigration(ctx, env)
	if err != nil || rep.ForeignSkipped {
		t.Fatalf("Linux custom binary aggy-1.8.0 rejected: rep=%+v err=%v", rep, err)
	}

	// 2. Migrating from legacy `agy` to an existing custom-named target binary `aggy-1.8.0` must also succeed.
	legacyCfg := InstallConfig{
		BinaryPath: filepath.Join(home, ".local", "bin", "agy"),
		Mode:       "run",
		DataDir:    cfg.DataDir,
		LogPath:    cfg.LogPath,
	}
	if err := os.WriteFile(plistPath, []byte(renderLegacyV170DarwinPlist(legacyCfg, home)), 0600); err != nil {
		t.Fatal(err)
	}
	envToCustom := env
	envToCustom.NewBinaryPath = resolvedCustom
	rep, err = RestartDarwinWithMigration(ctx, envToCustom)
	if err != nil || !rep.Migrated || rep.NewBinaryPath != resolvedCustom {
		t.Fatalf("expected migration from legacy agy to custom aggy-1.8.0, got rep=%+v err=%v", rep, err)
	}

	// 3. Foreign same-label `/opt/other/agy` service without managed markers or project structure MUST be rejected.
	foreignDarwinSameLabel := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.agy.gateway</string>
	<key>ProgramArguments</key>
	<array>
		<string>/opt/other/agy</string>
		<string>unrelated-operation</string>
	</array>
</dict>
</plist>
`
	if err := os.WriteFile(plistPath, []byte(foreignDarwinSameLabel), 0600); err != nil {
		t.Fatal(err)
	}
	var foreignCalls []string
	foreignEnv := MigrationEnv{
		HomeDir:       home,
		DataDir:       cfg.DataDir,
		NewBinaryPath: resolvedCustom,
		RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
			foreignCalls = append(foreignCalls, name+" "+strings.Join(args, " "))
			return "", nil
		},
	}
	rep, err = RestartDarwinWithMigration(ctx, foreignEnv)
	if !errors.Is(err, ErrForeignService) || !rep.ForeignSkipped || len(foreignCalls) != 0 {
		t.Fatalf("expected Darwin foreign /opt/other/agy to be skipped untouched, got rep=%+v err=%v calls=%v", rep, err, foreignCalls)
	}

	foreignLinuxSameName := "[Service]\nExecStart=/opt/other/agy unrelated-operation\n"
	if err := os.WriteFile(unitPath, []byte(foreignLinuxSameName), 0600); err != nil {
		t.Fatal(err)
	}
	rep, err = RestartLinuxWithMigration(ctx, foreignEnv)
	if !errors.Is(err, ErrForeignService) || !rep.ForeignSkipped || len(foreignCalls) != 0 {
		t.Fatalf("expected Linux foreign /opt/other/agy to be skipped untouched, got rep=%+v err=%v calls=%v", rep, err, foreignCalls)
	}
}

func TestReview23_R02_MigrationRollbackAndLegacyLogFileUpgrade(t *testing.T) {
	ctx := context.Background()

	for _, plat := range []string{"darwin", "linux"} {
		for _, wasActive := range []bool{true, false} {
			for _, phase := range []string{"run", "fail-write", "fail-start", "fail-verify"} {
				if !wasActive && phase == "run" {
					continue
				}
				stateTag := "was-running"
				if !wasActive {
					stateTag = "was-stopped"
				}
				t.Run(fmt.Sprintf("%s-%s-%s", plat, stateTag, phase), func(t *testing.T) {
					home := t.TempDir()
					oldBin := filepath.Join(home, ".local", "bin", "agy")
					newBin := filepath.Join(home, ".local", "bin", "aggy")
					bakBin := filepath.Join(home, "agy.bin.bak")
					targetBinOnDisk := filepath.Join(home, "installed-target-bin")
					_ = os.WriteFile(bakBin, []byte("original-v170-binary"), 0755)
					_ = os.WriteFile(targetBinOnDisk, []byte("replaced-v180-binary"), 0755)

					cfg := InstallConfig{
						BinaryPath: oldBin,
						Mode:       "run",
						DataDir:    filepath.Join(home, ".agy"),
						LogPath:    filepath.Join(home, ".agy", "logs", "service.log"),
					}

					var manifestPath, origText string
					if plat == "darwin" {
						manifestPath = DarwinPlistPath(home)
						origText = renderLegacyV170DarwinPlist(cfg, home)
					} else {
						manifestPath = LinuxUnitPath(home)
						origText = renderLegacyV170LinuxUnit(cfg)
					}
					if err := os.MkdirAll(filepath.Dir(manifestPath), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(manifestPath, []byte(origText), 0600); err != nil {
						t.Fatal(err)
					}

					var calls []string
					env := MigrationEnv{
						HomeDir:             home,
						DataDir:             cfg.DataDir,
						NewBinaryPath:       newBin,
						OldBinaryBackupPath: bakBin,
						TargetBinaryPath:    targetBinOnDisk,
						RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
							sub := args[0]
							if name == "systemctl" && len(args) > 1 {
								sub = args[1]
							}
							calls = append(calls, sub)
							if !wasActive && (sub == "print" || sub == "is-active") {
								return "inactive", errors.New("not active")
							}
							if phase == "fail-start" && (sub == "bootstrap" || sub == "kickstart" || sub == "load" || sub == "restart") {
								return "", errors.New("simulated launch failure")
							}
							return "", nil
						},
					}
					if phase == "fail-write" {
						env.WriteManifest = func(target string, _ []byte, perm os.FileMode) error {
							_ = os.WriteFile(target, []byte("corrupted-half-written"), perm)
							return errors.New("simulated write failure")
						}
					}
					if phase == "fail-verify" {
						env.VerifyRunning = func(_ context.Context) error {
							return errors.New("version health probe mismatch")
						}
					}

					var err error
					if plat == "darwin" {
						_, err = RestartDarwinWithMigration(ctx, env)
					} else {
						_, err = RestartLinuxWithMigration(ctx, env)
					}

					afterBytes, rErr := os.ReadFile(manifestPath)
					if rErr != nil {
						t.Fatal(rErr)
					}
					afterText := string(afterBytes)

					if phase == "run" {
						if err != nil {
							t.Fatalf("expected clean migration run, got %v", err)
						}
						if !strings.Contains(afterText, newBin) || !strings.Contains(afterText, "-log-file") {
							t.Fatalf("expected newBin and -log-file in migrated manifest:\n%s", afterText)
						}
						if strings.Count(afterText, cfg.LogPath) != 1 {
							t.Fatalf("expected LogPath count == 1 (via -log-file only, no double-write), got %d:\n%s",
								strings.Count(afterText, cfg.LogPath), afterText)
						}
						return
					}

					if err == nil {
						t.Fatalf("expected error in failure phase %s", phase)
					}
					if afterText != origText {
						t.Fatalf("%s %s (%s): original manifest was NOT restored!\ngot:\n%s\nwant:\n%s",
							plat, phase, stateTag, afterText, origText)
					}
					// Binary backup must also be restored on rollback.
					gotTargetBin, _ := os.ReadFile(targetBinOnDisk)
					if string(gotTargetBin) != "original-v170-binary" {
						t.Fatalf("expected target binary backup restored on rollback, got %q", string(gotTargetBin))
					}

					if plat == "darwin" {
						// Check whether bootstrap was invoked to reload the previously running service, or skipped if previously stopped.
						bootstraps := 0
						for _, c := range calls {
							if c == "bootstrap" {
								bootstraps++
							}
						}
						if phase == "fail-write" {
							if wasActive && bootstraps == 0 {
								t.Fatalf("darwin fail-write when running must reload old service via bootstrap, calls=%v", calls)
							}
							if !wasActive && bootstraps != 0 {
								t.Fatalf("darwin fail-write when stopped must remain stopped, calls=%v", calls)
							}
						}
						if (phase == "fail-start" || phase == "fail-verify") && !wasActive && bootstraps > 1 {
							t.Fatalf("darwin %s when stopped must not reload old service after rollback, calls=%v", phase, calls)
						}
					} else {
						// Linux: must run daemon-reload on rollback; start old unit iff wasActive.
						hasStart := false
						reloads := 0
						for _, c := range calls {
							if c == "start" {
								hasStart = true
							}
							if c == "daemon-reload" {
								reloads++
							}
						}
						if reloads == 0 {
							t.Fatalf("linux %s must run daemon-reload after restoring original unit, calls=%v", phase, calls)
						}
						if (phase == "fail-start" || phase == "fail-verify") && wasActive && !hasStart {
							t.Fatalf("linux %s when running must start restored unit, calls=%v", phase, calls)
						}
						if !wasActive && hasStart {
							t.Fatalf("linux %s when stopped must keep service stopped, calls=%v", phase, calls)
						}
					}
				})
			}
		}
	}

	// Verify user-customized log redirections (non-default paths) are preserved untouched during binary migration.
	t.Run("preserves_custom_non_default_log_paths", func(t *testing.T) {
		home := t.TempDir()
		customOut := "/var/log/my-custom-stdout.log"
		customErr := "/var/log/my-custom-stderr.log"
		plistPath := DarwinPlistPath(home)
		_ = os.MkdirAll(filepath.Dir(plistPath), 0700)
		customPlist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.agy.gateway</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s/.local/bin/agy</string>
		<string>run</string>
		<string>-qr=false</string>
	</array>
	<key>WorkingDirectory</key>
	<string>%s/.agy</string>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, home, home, customOut, customErr)
		_ = os.WriteFile(plistPath, []byte(customPlist), 0600)
		_, err := RestartDarwinWithMigration(ctx, MigrationEnv{
			HomeDir:       home,
			NewBinaryPath: filepath.Join(home, ".local", "bin", "aggy"),
			RunCmd:        func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) { return "", nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		gotBytes, _ := os.ReadFile(plistPath)
		got := string(gotBytes)
		if strings.Contains(got, "-log-file") || !strings.Contains(got, customOut) || !strings.Contains(got, customErr) {
			t.Fatalf("custom log redirection must be preserved untouched:\n%s", got)
		}
	})
}

func TestReview23_R02_WindowsProductionControllerMigrationAndRollback(t *testing.T) {
	ctx := context.Background()

	t.Run("task_scheduler_custom_binary_and_fail_start_rollback", func(t *testing.T) {
		tmp := t.TempDir()
		dataDir := filepath.Join(tmp, ".agy")
		newBin := `C:\Users\Alice\.local\bin\aggy.exe`

		// 1. Custom binary `aggy-1.8.0.exe` installed via RenderWindowsTaskXML is accepted.
		customXML, err := RenderWindowsTaskXML(InstallConfig{
			BinaryPath: `C:\Tools\aggy-1.8.0.exe`,
			DataDir:    `C:\Users\Alice\.agy`,
			LogPath:    `C:\Users\Alice\.agy\logs\service.log`,
		}, WindowsTaskSpec{UserID: `DESKTOP\Alice`})
		if err != nil {
			t.Fatal(err)
		}
		activeXML := EncodeUTF16LEWithBOM(customXML)
		taskState := "4\r\n" // Running

		ctrl := newWindowsServiceController(dataDir, DefaultWindowsTaskName, DefaultLogPath(dataDir), WindowsPlatformOps{
			IsElevated:        func() bool { return true },
			ResolveBinaryPath: func(_ string) (string, error) { return newBin, nil },
			FileExists: func(p string) bool {
				return strings.EqualFold(p, `C:\Tools\aggy-1.8.0.exe`) || strings.EqualFold(p, newBin)
			},
			Sleep: func(_ time.Duration) {},
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) >= 3 {
					switch strings.ToLower(args[0]) {
					case "/query":
						if strings.EqualFold(args[2], DefaultWindowsTaskName) {
							return string(activeXML), nil
						}
						return "", errors.New("not found")
					case "/create":
						for i := 0; i+1 < len(args); i++ {
							if strings.EqualFold(args[i], "/xml") {
								b, _ := os.ReadFile(args[i+1])
								activeXML = b
							}
						}
						return "SUCCESS", nil
					}
				}
				if strings.EqualFold(name, "powershell.exe") {
					return taskState, nil
				}
				return "", nil
			},
		})
		if err := ctrl.Restart(ctx); err != nil {
			t.Fatalf("expected Windows production controller to accept custom aggy-1.8.0.exe, got %v", err)
		}

		// 2. Legacy `agy.exe` -> `aggy.exe` migration where `/run` fails must restore original Task XML and restart old task!
		legacyXMLText, err := RenderWindowsTaskXML(InstallConfig{
			BinaryPath: `C:\Users\Alice\.local\bin\agy.exe`,
			DataDir:    `C:\Users\Alice\.agy`,
			LogPath:    `C:\Users\Alice\.agy\logs\service.log`,
		}, WindowsTaskSpec{UserID: `DESKTOP\Alice`})
		if err != nil {
			t.Fatal(err)
		}
		origLegacyEncoded := EncodeUTF16LEWithBOM(legacyXMLText)
		activeXML = origLegacyEncoded
		runCalls := 0

		ctrlFailStart := newWindowsServiceController(dataDir, DefaultWindowsTaskName, DefaultLogPath(dataDir), WindowsPlatformOps{
			IsElevated:        func() bool { return true },
			ResolveBinaryPath: func(_ string) (string, error) { return newBin, nil },
			FileExists:        func(p string) bool { return strings.EqualFold(p, newBin) },
			Sleep:             func(_ time.Duration) {},
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) >= 3 {
					switch strings.ToLower(args[0]) {
					case "/query":
						if strings.EqualFold(args[2], DefaultWindowsTaskName) {
							return string(activeXML), nil
						}
						return "", errors.New("not found")
					case "/create":
						for i := 0; i+1 < len(args); i++ {
							if strings.EqualFold(args[i], "/xml") {
								b, _ := os.ReadFile(args[i+1])
								activeXML = b
							}
						}
						return "SUCCESS", nil
					case "/run":
						runCalls++
						if runCalls == 1 {
							return "ERROR: failed to launch", errors.New("launch failed")
						}
						return "RESTORED_RUNNING", nil
					}
				}
				if strings.EqualFold(name, "powershell.exe") {
					return "4\r\n", nil // originally Running
				}
				return "", nil
			},
		})
		if err := ctrlFailStart.Restart(ctx); err == nil {
			t.Fatal("expected Restart error when schtasks /run fails")
		}
		if !bytes.Equal(activeXML, origLegacyEncoded) {
			t.Fatal("Windows Task XML was not rolled back after schtasks /run failure")
		}
		if runCalls != 2 {
			t.Fatalf("expected second schtasks /run call to restore previously running old task, got runCalls=%d", runCalls)
		}
	})

	t.Run("hkcu_run_registry_and_launch_failure_rollback_plus_foreign_protection", func(t *testing.T) {
		tmp := t.TempDir()
		dataDir := filepath.Join(tmp, ".agy")
		oldBin := `C:\Users\Alice\.local\bin\agy.exe`
		newBin := `C:\Users\Alice\.local\bin\aggy.exe`

		oldCmd, oldArgs, err := BuildWindowsRunCommandLine(InstallConfig{
			BinaryPath: oldBin,
			DataDir:    dataDir,
			LogPath:    DefaultLogPath(dataDir),
		}, "")
		if err != nil {
			t.Fatal(err)
		}
		origSpec := WindowsUserServiceSpec{
			Backend:     WindowsBackendHKCURun,
			Name:        DefaultWindowsTaskName,
			BinaryPath:  oldBin,
			Args:        oldArgs,
			DataDir:     dataDir,
			LogPath:     DefaultLogPath(dataDir),
			CommandLine: oldCmd,
		}
		if err := SaveWindowsUserServiceSpec(dataDir, origSpec); err != nil {
			t.Fatal(err)
		}
		origSpecBytes, err := os.ReadFile(WindowsUserServiceSpecPath(dataDir))
		if err != nil {
			t.Fatal(err)
		}

		regStore := map[string]string{DefaultWindowsTaskName: oldCmd}
		runningPIDs := []int{4242}
		failRegWrite := true
		failLaunchNew := false
		var launchedBins []string

		ctrl := newWindowsServiceController(dataDir, DefaultWindowsTaskName, DefaultLogPath(dataDir), WindowsPlatformOps{
			ResolveBinaryPath: func(_ string) (string, error) { return newBin, nil },
			FileExists:        func(p string) bool { return strings.EqualFold(p, newBin) || strings.EqualFold(p, oldBin) },
			Sleep:             func(_ time.Duration) {},
			QueryHKCURun: func(name string) (string, bool) {
				v, ok := regStore[name]
				return v, ok && v != ""
			},
			SetHKCURun: func(name, cmdLine string) error {
				if failRegWrite {
					return errors.New("simulated registry access denied")
				}
				regStore[name] = cmdLine
				return nil
			},
			DeleteHKCURun: func(name string) (bool, error) {
				_, existed := regStore[name]
				delete(regStore, name)
				return existed, nil
			},
			FindRunningPIDs: func(_ context.Context) []int {
				return append([]int(nil), runningPIDs...)
			},
			RunCmd: func(_ context.Context, _ time.Duration, name string, _ ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") {
					return "", errors.New("no scheduled task")
				}
				if strings.EqualFold(name, "taskkill.exe") {
					runningPIDs = nil
					return "terminated", nil
				}
				return "", nil
			},
			StartDetachedProcess: func(binPath string, _ []string, _ string) error {
				launchedBins = append(launchedBins, binPath)
				if failLaunchNew && strings.EqualFold(binPath, newBin) {
					return errors.New("simulated new binary Win32 CreateProcess failure")
				}
				runningPIDs = []int{5151}
				return nil
			},
		})

		// Case A: HKCU Registry write fails -> must return real error, preserve spec bytes verbatim, and NOT kill running process!
		if err := ctrl.Restart(ctx); err == nil {
			t.Fatal("expected error when HKCU Run registry write fails")
		}
		gotSpecA, _ := os.ReadFile(WindowsUserServiceSpecPath(dataDir))
		if !bytes.Equal(gotSpecA, origSpecBytes) || regStore[DefaultWindowsTaskName] != oldCmd || len(runningPIDs) != 1 {
			t.Fatalf("HKCU registry failure must leave spec, registry, and running process untouched")
		}

		// Case B: Registry write succeeds, but launching new binary fails -> must restore spec + registry AND restart old binary!
		failRegWrite = false
		failLaunchNew = true
		if err := ctrl.Restart(ctx); err == nil {
			t.Fatal("expected error when new detached binary fails to launch")
		}
		gotSpecB, _ := os.ReadFile(WindowsUserServiceSpecPath(dataDir))
		if !bytes.Equal(gotSpecB, origSpecBytes) {
			t.Fatalf("spec JSON was not restored after detached launch failure:\n%s", string(gotSpecB))
		}
		if regStore[DefaultWindowsTaskName] != oldCmd {
			t.Fatalf("HKCU Run registry was not rolled back: got %q, want %q", regStore[DefaultWindowsTaskName], oldCmd)
		}
		if len(runningPIDs) == 0 || len(launchedBins) < 2 || !strings.EqualFold(launchedBins[len(launchedBins)-1], oldBin) {
			t.Fatalf("expected previously running old binary to be restarted on rollback, launched=%v running=%v", launchedBins, runningPIDs)
		}

		// Case C: Retry with working new binary -> migrates and runs cleanly.
		failLaunchNew = false
		if err := ctrl.Restart(ctx); err != nil {
			t.Fatalf("expected clean HKCU Run migration on retry, got %v", err)
		}
		migratedSpec, err := LoadWindowsUserServiceSpec(dataDir)
		if err != nil || migratedSpec.BinaryPath != newBin || !migratedSpec.Managed {
			t.Fatalf("expected migrated spec pointing to %s with Managed=true, got %+v err=%v", newBin, migratedSpec, err)
		}

		// Case D: Foreign HKCU Run entry without our spec or command structure must be rejected by Uninstall.
		foreignDataDir := filepath.Join(tmp, "foreign-data")
		regStore[DefaultWindowsTaskName] = `"C:\Program Files\OtherAgy\agy.exe" --background`
		foreignCtrl := newWindowsServiceController(foreignDataDir, DefaultWindowsTaskName, DefaultLogPath(foreignDataDir), ctrl.ops)
		if removed, uErr := foreignCtrl.Uninstall(ctx); !errors.Is(uErr, ErrForeignService) || removed {
			t.Fatalf("expected foreign HKCU Run entry to be protected with ErrForeignService, got removed=%v err=%v", removed, uErr)
		}
		if regStore[DefaultWindowsTaskName] != `"C:\Program Files\OtherAgy\agy.exe" --background` {
			t.Fatal("foreign HKCU Run entry was deleted!")
		}
	})
}

func TestReview23_R04_BootCrashVisibilityAndEqualSizeFollowRotation(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "service.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0700); err != nil {
		t.Fatal(err)
	}

	// 1. TailLogs must surface service.boot.err crash output even when service.log already has older lines.
	if err := os.WriteFile(logPath, []byte("yesterday OK\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(BootErrLogPath(logPath), []byte("today CRASH: panic before flag.Parse\n"), 0600); err != nil {
		t.Fatal(err)
	}
	lines, err := TailLogs(logPath, 20)
	if err != nil {
		t.Fatalf("TailLogs: %v", err)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "yesterday OK") || !strings.Contains(joined, "today CRASH") {
		t.Fatalf("expected TailLogs to contain both main log and boot crash line, got:\n%s", joined)
	}

	// 2. FollowLogs must detect equal-size rotation (10 bytes "initial-8\n" -> 10 bytes "ERROR-999\n") via os.SameFile.
	followFile := filepath.Join(dir, "follow-service.log")
	rot, err := logx.NewRotatingFileWriter(followFile, 16)
	if err != nil {
		t.Fatal(err)
	}
	defer rot.Close()
	if _, err := rot.Write([]byte("initial-8\n")); err != nil { // exact 10 bytes
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	var buf bytes.Buffer
	go func() {
		time.Sleep(120 * time.Millisecond)
		// 10 + 10 = 20 > 16 => triggers rotation; new active file is ALSO exact 10 bytes!
		_, _ = rot.Write([]byte("ERROR-999\n"))
	}()

	if err := FollowLogs(ctx, followFile, 2, &buf); err != nil {
		t.Fatalf("FollowLogs: %v", err)
	}
	got := buf.String()
	if !strings.Contains(got, "initial-8") || strings.Count(got, "ERROR-999") != 1 {
		t.Fatalf("expected initial-8 and exactly 1 occurrence of ERROR-999 across equal-size rotation, got %q", got)
	}
}
