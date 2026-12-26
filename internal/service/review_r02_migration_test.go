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
)

func TestR02_DarwinMigrationLifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("fresh_no_service", func(t *testing.T) {
		tmpHome := t.TempDir()
		newBin := filepath.Join(tmpHome, ".local", "bin", "aggy")
		var cmds []string
		env := MigrationEnv{
			HomeDir:       tmpHome,
			DataDir:       filepath.Join(tmpHome, ".agy"),
			NewBinaryPath: newBin,
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				cmds = append(cmds, name+" "+strings.Join(args, " "))
				return "", nil
			},
		}
		rep, err := MigrateDarwinLaunchAgent(ctx, env)
		if err != nil || rep.Migrated {
			t.Fatalf("expected no-op on fresh system, got rep=%+v err=%v", rep, err)
		}
		if _, err := RestartDarwinWithMigration(ctx, env); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("expected ErrNotInstalled on fresh restart, got %v", err)
		}
		if len(cmds) != 0 {
			t.Fatalf("expected zero launchctl calls when not installed, got %v", cmds)
		}
	})

	for _, legacyName := range []string{"agy", "mgy", "gateway"} {
		t.Run("legacy_"+legacyName+"_preserves_custom_args_and_env", func(t *testing.T) {
			tmpHome := t.TempDir()
			binDir := filepath.Join(tmpHome, ".local", "bin")
			if err := os.MkdirAll(binDir, 0755); err != nil {
				t.Fatal(err)
			}
			oldBin := filepath.Join(binDir, legacyName)
			newBin := filepath.Join(binDir, "aggy")
			if err := os.WriteFile(newBin, []byte("aggy-bin"), 0755); err != nil {
				t.Fatal(err)
			}

			plistPath := DarwinPlistPath(tmpHome)
			if err := os.MkdirAll(filepath.Dir(plistPath), 0755); err != nil {
				t.Fatal(err)
			}
			origPlist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.agy.gateway</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>run</string>
		<string>-qr=false</string>
		<string>-port</string>
		<string>59100</string>
		<string>-host</string>
		<string>127.0.0.1</string>
		<string>-public-url</string>
		<string>https://agy.example.com:8443</string>
	</array>
	<key>WorkingDirectory</key>
	<string>%s</string>
	<key>EnvironmentVariables</key>
	<dict>
		<key>HOME</key>
		<string>%s</string>
		<key>HTTPS_PROXY</key>
		<string>http://127.0.0.1:7890</string>
		<key>CUSTOM_USER_TOKEN</key>
		<string>secret-123</string>
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, oldBin, filepath.Join(tmpHome, ".agy"), tmpHome,
				filepath.Join(tmpHome, ".agy", "logs", "service.log"),
				filepath.Join(tmpHome, ".agy", "logs", "service.log"))
			if err := os.WriteFile(plistPath, []byte(origPlist), 0600); err != nil {
				t.Fatal(err)
			}

			var cmds []string
			env := MigrationEnv{
				HomeDir:       tmpHome,
				DataDir:       filepath.Join(tmpHome, ".agy"),
				NewBinaryPath: newBin,
				RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
					cmds = append(cmds, name+" "+strings.Join(args, " "))
					return "", nil
				},
			}

			rep, err := RestartDarwinWithMigration(ctx, env)
			if err != nil {
				t.Fatalf("RestartDarwinWithMigration(%s): %v", legacyName, err)
			}
			if !rep.Migrated || rep.OldBinaryPath != oldBin || rep.NewBinaryPath != newBin {
				t.Fatalf("unexpected migration report: %+v", rep)
			}

			// Verify .bak preserves original plist verbatim.
			bakBytes, err := os.ReadFile(plistPath + ".bak")
			if err != nil {
				t.Fatalf("missing backup %s.bak: %v", plistPath, err)
			}
			if string(bakBytes) != origPlist {
				t.Fatalf("backup content mismatch")
			}

			// Verify updated plist points to new aggy binary while preserving custom flags & env vars.
			updatedBytes, err := os.ReadFile(plistPath)
			if err != nil {
				t.Fatal(err)
			}
			updated := string(updatedBytes)
			if gotBin := extractPlistFirstProgramArg(updated); gotBin != newBin {
				t.Fatalf("updated ProgramArguments[0] = %q, want %q", gotBin, newBin)
			}
			if strings.Contains(updated, "<string>"+oldBin+"</string>") {
				t.Fatalf("old binary path still present in plist:\n%s", updated)
			}
			for _, keep := range []string{
				"<string>59100</string>",
				"<string>127.0.0.1</string>",
				"<string>-public-url</string>",
				"<string>https://agy.example.com:8443</string>",
				"<key>HTTPS_PROXY</key>",
				"<string>http://127.0.0.1:7890</string>",
				"<key>CUSTOM_USER_TOKEN</key>",
				"<string>secret-123</string>",
			} {
				if !strings.Contains(updated, keep) {
					t.Fatalf("migrated plist lost custom setting %q:\n%s", keep, updated)
				}
			}

			// Verify launchctl bootout + bootstrap sequence was invoked instead of bare kickstart on stale definition.
			joinedCmds := strings.Join(cmds, "\n")
			if !strings.Contains(joinedCmds, "launchctl bootout") || !strings.Contains(joinedCmds, "launchctl bootstrap") {
				t.Fatalf("expected launchctl bootout + bootstrap after plist migration, got:\n%s", joinedCmds)
			}
		})
	}

	t.Run("rejects_foreign_third_party_agy_plist", func(t *testing.T) {
		tmpHome := t.TempDir()
		newBin := filepath.Join(tmpHome, ".local", "bin", "aggy")
		_ = os.MkdirAll(filepath.Dir(newBin), 0755)
		_ = os.WriteFile(newBin, []byte("aggy-bin"), 0755)

		plistPath := DarwinPlistPath(tmpHome)
		_ = os.MkdirAll(filepath.Dir(plistPath), 0755)
		foreignPlist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.thirdparty.agy</string>
	<key>ProgramArguments</key>
	<array>
		<string>/usr/local/bin/agy</string>
		<string>--daemon</string>
		<string>--config</string>
		<string>/etc/thirdparty-agy.conf</string>
	</array>
</dict>
</plist>
`
		if err := os.WriteFile(plistPath, []byte(foreignPlist), 0600); err != nil {
			t.Fatal(err)
		}

		var cmds []string
		env := MigrationEnv{
			HomeDir:       tmpHome,
			DataDir:       filepath.Join(tmpHome, ".agy"),
			NewBinaryPath: newBin,
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				cmds = append(cmds, name+" "+strings.Join(args, " "))
				return "", nil
			},
		}

		rep, err := MigrateDarwinLaunchAgent(ctx, env)
		if !errors.Is(err, ErrForeignService) {
			t.Fatalf("expected ErrForeignService for third-party plist, got rep=%+v err=%v", rep, err)
		}
		gotBytes, _ := os.ReadFile(plistPath)
		if string(gotBytes) != foreignPlist {
			t.Fatalf("foreign plist was modified!")
		}
		if _, statErr := os.Stat(plistPath + ".bak"); statErr == nil {
			t.Fatalf("should not leave .bak for untouched foreign plist")
		}
		if len(cmds) != 0 {
			t.Fatalf("should not invoke launchctl on foreign plist: %v", cmds)
		}
	})

	t.Run("write_failure_rolls_back_from_backup", func(t *testing.T) {
		tmpHome := t.TempDir()
		oldBin := filepath.Join(tmpHome, ".local", "bin", "agy")
		newBin := filepath.Join(tmpHome, ".local", "bin", "aggy")
		_ = os.MkdirAll(filepath.Dir(newBin), 0755)
		_ = os.WriteFile(newBin, []byte("aggy-bin"), 0755)

		plistPath := DarwinPlistPath(tmpHome)
		_ = os.MkdirAll(filepath.Dir(plistPath), 0755)
		origPlist, err := RenderDarwinPlist(InstallConfig{
			BinaryPath: oldBin,
			DataDir:    filepath.Join(tmpHome, ".agy"),
			Port:       59100,
		}, tmpHome)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(plistPath, []byte(origPlist), 0600); err != nil {
			t.Fatal(err)
		}

		env := MigrationEnv{
			HomeDir:       tmpHome,
			DataDir:       filepath.Join(tmpHome, ".agy"),
			NewBinaryPath: newBin,
			RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
				return "", nil
			},
			WriteManifest: func(targetPath string, _ []byte, perm os.FileMode) error {
				// Simulate partial/corrupted write followed by I/O error.
				_ = os.WriteFile(targetPath, []byte("corrupted-partial-write"), perm)
				return errors.New("simulated disk full during plist write")
			},
		}

		if _, err := MigrateDarwinLaunchAgent(ctx, env); err == nil {
			t.Fatal("expected write failure to return error")
		}
		restored, err := os.ReadFile(plistPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(restored) != origPlist {
			t.Fatalf("plist was not rolled back to original after write failure:\ngot:\n%s\nwant:\n%s", string(restored), origPlist)
		}
	})
}

func TestR02_LinuxSystemdMigrationLifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("fresh_no_service", func(t *testing.T) {
		tmpHome := t.TempDir()
		env := MigrationEnv{
			HomeDir:       tmpHome,
			DataDir:       filepath.Join(tmpHome, ".agy"),
			NewBinaryPath: filepath.Join(tmpHome, ".local", "bin", "aggy"),
			RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
				return "", nil
			},
		}
		rep, err := MigrateLinuxSystemdUnit(ctx, env)
		if err != nil || rep.Migrated {
			t.Fatalf("expected no-op on fresh linux home, got rep=%+v err=%v", rep, err)
		}
		if _, err := RestartLinuxWithMigration(ctx, env); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("expected ErrNotInstalled, got %v", err)
		}
	})

	for _, legacyName := range []string{"agy", "mgy", "gateway"} {
		t.Run("legacy_"+legacyName+"_preserves_args_and_env", func(t *testing.T) {
			tmpHome := t.TempDir()
			binDir := filepath.Join(tmpHome, "My Bin") // includes space to test systemd quoting!
			_ = os.MkdirAll(binDir, 0755)
			oldBin := filepath.Join(binDir, legacyName)
			newBin := filepath.Join(binDir, "aggy")
			_ = os.WriteFile(newBin, []byte("aggy-linux"), 0755)

			unitPath := LinuxUnitPath(tmpHome)
			_ = os.MkdirAll(filepath.Dir(unitPath), 0755)
			origUnit := fmt.Sprintf(`[Unit]
Description=Multigravity Gateway Service
After=network-online.target

[Service]
Type=simple
WorkingDirectory=%s/.agy
ExecStart=%s run -qr=false -port 59100 -host 127.0.0.1 -public-url "https://agy.example.com"
Restart=always
Environment="PATH=/usr/local/bin:/usr/bin"
Environment="HTTPS_PROXY=http://127.0.0.1:7890"
Environment="CUSTOM_TOKEN=linux-keep"
StandardOutput=append:%s/.agy/logs/service.log
StandardError=append:%s/.agy/logs/service.log

[Install]
WantedBy=default.target
`, tmpHome, quoteSystemdArg(oldBin), tmpHome, tmpHome)
			if err := os.WriteFile(unitPath, []byte(origUnit), 0600); err != nil {
				t.Fatal(err)
			}

			var cmds []string
			env := MigrationEnv{
				HomeDir:       tmpHome,
				DataDir:       filepath.Join(tmpHome, ".agy"),
				NewBinaryPath: newBin,
				RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
					cmds = append(cmds, name+" "+strings.Join(args, " "))
					return "", nil
				},
			}

			rep, err := RestartLinuxWithMigration(ctx, env)
			if err != nil {
				t.Fatalf("RestartLinuxWithMigration(%s): %v", legacyName, err)
			}
			if !rep.Migrated || rep.OldBinaryPath != oldBin || rep.NewBinaryPath != newBin {
				t.Fatalf("unexpected report: %+v", rep)
			}

			bakBytes, err := os.ReadFile(unitPath + ".bak")
			if err != nil || string(bakBytes) != origUnit {
				t.Fatalf("backup missing or mismatched: err=%v", err)
			}

			updatedBytes, err := os.ReadFile(unitPath)
			if err != nil {
				t.Fatal(err)
			}
			updated := string(updatedBytes)
			if gotBin := extractSystemdExecBinary(updated); gotBin != newBin {
				t.Fatalf("updated ExecStart binary = %q, want %q\nunit:\n%s", gotBin, newBin, updated)
			}
			for _, keep := range []string{
				`run -qr=false -port 59100 -host 127.0.0.1 -public-url "https://agy.example.com"`,
				`Environment="HTTPS_PROXY=http://127.0.0.1:7890"`,
				`Environment="CUSTOM_TOKEN=linux-keep"`,
			} {
				if !strings.Contains(updated, keep) {
					t.Fatalf("migrated unit lost %q:\n%s", keep, updated)
				}
			}

			joinedCmds := strings.Join(cmds, "\n")
			if !strings.Contains(joinedCmds, "systemctl --user daemon-reload") ||
				!strings.Contains(joinedCmds, "systemctl --user restart agy.service") {
				t.Fatalf("expected daemon-reload + restart, got:\n%s", joinedCmds)
			}
		})
	}

	t.Run("rejects_foreign_third_party_agy_unit", func(t *testing.T) {
		tmpHome := t.TempDir()
		newBin := filepath.Join(tmpHome, ".local", "bin", "aggy")
		_ = os.MkdirAll(filepath.Dir(newBin), 0755)
		_ = os.WriteFile(newBin, []byte("aggy-linux"), 0755)

		unitPath := LinuxUnitPath(tmpHome)
		_ = os.MkdirAll(filepath.Dir(unitPath), 0755)
		foreignUnit := `[Unit]
Description=Unrelated Third-Party Agy Watcher

[Service]
ExecStart=/usr/local/bin/agy --watch /var/data
Restart=on-failure
`
		if err := os.WriteFile(unitPath, []byte(foreignUnit), 0600); err != nil {
			t.Fatal(err)
		}

		env := MigrationEnv{
			HomeDir:       tmpHome,
			DataDir:       filepath.Join(tmpHome, ".agy"),
			NewBinaryPath: newBin,
			RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
				return "", nil
			},
		}
		if _, err := MigrateLinuxSystemdUnit(ctx, env); !errors.Is(err, ErrForeignService) {
			t.Fatalf("expected ErrForeignService, got %v", err)
		}
		got, _ := os.ReadFile(unitPath)
		if string(got) != foreignUnit {
			t.Fatalf("foreign unit modified!")
		}
	})

	t.Run("write_failure_rolls_back_from_backup", func(t *testing.T) {
		tmpHome := t.TempDir()
		oldBin := filepath.Join(tmpHome, ".local", "bin", "agy")
		newBin := filepath.Join(tmpHome, ".local", "bin", "aggy")
		_ = os.MkdirAll(filepath.Dir(newBin), 0755)
		_ = os.WriteFile(newBin, []byte("aggy-linux"), 0755)

		unitPath := LinuxUnitPath(tmpHome)
		_ = os.MkdirAll(filepath.Dir(unitPath), 0755)
		origUnit, err := RenderLinuxUnit(InstallConfig{
			BinaryPath: oldBin,
			DataDir:    filepath.Join(tmpHome, ".agy"),
			Port:       59100,
		}, tmpHome)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(unitPath, []byte(origUnit), 0600)

		env := MigrationEnv{
			HomeDir:       tmpHome,
			DataDir:       filepath.Join(tmpHome, ".agy"),
			NewBinaryPath: newBin,
			RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
				return "", nil
			},
			WriteManifest: func(targetPath string, _ []byte, perm os.FileMode) error {
				_ = os.WriteFile(targetPath, []byte("broken-unit"), perm)
				return errors.New("simulated unit write error")
			},
		}
		if _, err := MigrateLinuxSystemdUnit(ctx, env); err == nil {
			t.Fatal("expected error on unit write failure")
		}
		restored, _ := os.ReadFile(unitPath)
		if string(restored) != origUnit {
			t.Fatalf("linux unit was not rolled back after write error")
		}
	})
}

func TestR02_WindowsTaskXMLMigrationLifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("fresh_no_task", func(t *testing.T) {
		tmpDir := t.TempDir()
		env := MigrationEnv{
			HomeDir:       tmpDir,
			DataDir:       filepath.Join(tmpDir, ".agy"),
			NewBinaryPath: `C:\Users\Alice\.local\bin\aggy.exe`,
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) > 0 && strings.EqualFold(args[0], "/query") {
					return "", errors.New("ERROR: The system cannot find the file specified")
				}
				return "", nil
			},
		}
		rep, err := MigrateWindowsScheduledTask(ctx, env)
		if err != nil || rep.Migrated {
			t.Fatalf("expected fresh windows no-op, got rep=%+v err=%v", rep, err)
		}
		if _, err := RestartWindowsWithMigration(ctx, env); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("expected ErrNotInstalled, got %v", err)
		}
	})

	for _, tc := range []struct {
		name       string
		legacyExe  string
		useConhost bool
	}{
		{"s4u_direct_agy_exe", `C:\Users\Alice Smith\.local\bin\agy.exe`, false},
		{"s4u_direct_gateway_exe", `C:\Users\Alice Smith\.local\bin\gateway.exe`, false},
		{"interactive_conhost_mgy_exe", `C:\Users\Alice Smith\.local\bin\mgy.exe`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			dataDir := filepath.Join(tmpDir, ".agy")
			newBin := `C:\Users\Alice Smith\.local\bin\aggy.exe`

			conhost := ""
			if tc.useConhost {
				conhost = `C:\Windows\System32\conhost.exe`
			}
			baseXML, err := RenderWindowsTaskXML(InstallConfig{
				BinaryPath: tc.legacyExe,
				DataDir:    `C:\Users\Alice Smith\.agy`,
				LogPath:    `C:\Users\Alice Smith\.agy\logs\service.log`,
				Port:       59100,
				Host:       "127.0.0.1",
			}, WindowsTaskSpec{
				UserID:      `DESKTOP-1\Alice Smith`,
				LogonOnly:   tc.useConhost,
				ConhostPath: conhost,
			})
			if err != nil {
				t.Fatal(err)
			}
			// Inject an extra legacy custom flag (-public-url) into Arguments to ensure custom flags survive untouched!
			origXML := strings.Replace(baseXML, "-host 127.0.0.1", "-host 127.0.0.1 -public-url https://agy.example.com", 1)
			activeTaskXML := EncodeUTF16LEWithBOM(origXML)

			var registeredXML []byte
			var cmds []string
			env := MigrationEnv{
				HomeDir:       tmpDir,
				DataDir:       dataDir,
				NewBinaryPath: newBin,
				FileExists: func(p string) bool {
					return strings.EqualFold(p, newBin)
				},
				RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
					cmds = append(cmds, name+" "+strings.Join(args, " "))
					if strings.EqualFold(name, "schtasks.exe") && len(args) >= 3 {
						switch strings.ToLower(args[0]) {
						case "/query":
							if strings.EqualFold(args[2], DefaultWindowsTaskName) {
								return string(activeTaskXML), nil
							}
							return "", errors.New("not found")
						case "/create":
							// Find /xml <path>
							for i := 0; i+1 < len(args); i++ {
								if strings.EqualFold(args[i], "/xml") {
									b, rErr := os.ReadFile(args[i+1])
									if rErr != nil {
										return "", rErr
									}
									registeredXML = b
									activeTaskXML = b
								}
							}
							return "SUCCESS", nil
						case "/end", "/run":
							return "SUCCESS", nil
						}
					}
					return "", nil
				},
			}

			rep, err := RestartWindowsWithMigration(ctx, env)
			if err != nil {
				t.Fatalf("RestartWindowsWithMigration(%s): %v", tc.name, err)
			}
			if !rep.Migrated || rep.OldBinaryPath != tc.legacyExe || rep.NewBinaryPath != newBin {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if len(registeredXML) == 0 {
				t.Fatal("expected schtasks /create to receive migrated XML")
			}

			// Backup must exist and equal original XML bytes.
			bakBytes, err := os.ReadFile(rep.BackupPath)
			if err != nil || !bytes.Equal(bakBytes, EncodeUTF16LEWithBOM(origXML)) {
				t.Fatalf("windows task backup missing or mismatched at %s: err=%v", rep.BackupPath, err)
			}

			meta, err := ParseWindowsTaskXMLMetadata(registeredXML)
			if err != nil {
				t.Fatalf("ParseWindowsTaskXMLMetadata(migrated): %v", err)
			}
			if tc.useConhost {
				if meta.Command != conhost {
					t.Fatalf("expected conhost Command preserved, got %q", meta.Command)
				}
				if !strings.Contains(meta.Arguments, `"C:\Users\Alice Smith\.local\bin\aggy.exe"`) {
					t.Fatalf("expected conhost Arguments to reference aggy.exe, got %q", meta.Arguments)
				}
			} else {
				if meta.Command != newBin {
					t.Fatalf("expected Command = %q, got %q", newBin, meta.Command)
				}
			}
			if !strings.Contains(meta.Arguments, "-port 59100 -host 127.0.0.1 -public-url https://agy.example.com") {
				t.Fatalf("custom CLI flags not preserved in migrated Windows task XML: %q", meta.Arguments)
			}
		})
	}

	t.Run("rejects_foreign_windows_task", func(t *testing.T) {
		tmpDir := t.TempDir()
		foreignXML := `<?xml version="1.0" encoding="UTF-8"?>
<Task version="1.2">
  <RegistrationInfo>
    <Description>Third-Party Agy Tray Utility</Description>
  </RegistrationInfo>
  <Actions Context="Author">
    <Exec>
      <Command>C:\Program Files\OtherAgy\agy.exe</Command>
      <Arguments>--tray</Arguments>
      <WorkingDirectory>C:\Program Files\OtherAgy</WorkingDirectory>
    </Exec>
  </Actions>
</Task>`
		createCalled := false
		env := MigrationEnv{
			HomeDir:       tmpDir,
			DataDir:       filepath.Join(tmpDir, ".agy"),
			NewBinaryPath: `C:\Users\Alice\.local\bin\aggy.exe`,
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) > 0 {
					if strings.EqualFold(args[0], "/query") {
						return foreignXML, nil
					}
					if strings.EqualFold(args[0], "/create") {
						createCalled = true
					}
				}
				return "", nil
			},
		}
		if _, err := MigrateWindowsScheduledTask(ctx, env); !errors.Is(err, ErrForeignService) {
			t.Fatalf("expected ErrForeignService for third-party Windows task, got %v", err)
		}
		if createCalled {
			t.Fatal("must not call schtasks /create on foreign task")
		}
	})

	t.Run("registration_failure_restores_backup_task_xml", func(t *testing.T) {
		tmpDir := t.TempDir()
		origXML, err := RenderWindowsTaskXML(InstallConfig{
			BinaryPath: `C:\Users\Alice\.local\bin\agy.exe`,
			DataDir:    `C:\Users\Alice\.agy`,
			Port:       59100,
		}, WindowsTaskSpec{UserID: `DESKTOP\Alice`})
		if err != nil {
			t.Fatal(err)
		}
		origEncoded := EncodeUTF16LEWithBOM(origXML)
		activeXML := origEncoded
		createCalls := 0

		env := MigrationEnv{
			HomeDir:       tmpDir,
			DataDir:       filepath.Join(tmpDir, ".agy"),
			NewBinaryPath: `C:\Users\Alice\.local\bin\aggy.exe`,
			FileExists:    func(p string) bool { return strings.HasSuffix(strings.ToLower(p), "aggy.exe") },
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) >= 3 {
					switch strings.ToLower(args[0]) {
					case "/query":
						if strings.EqualFold(args[2], DefaultWindowsTaskName) {
							return string(activeXML), nil
						}
						return "", errors.New("not found")
					case "/create":
						createCalls++
						if createCalls == 1 {
							// Simulate corrupted/failed new registration that partially altered state, requiring rollback from .bak.
							activeXML = []byte("corrupted")
							return "ERROR: access or schema error", errors.New("schtasks create failed")
						}
						for i := 0; i+1 < len(args); i++ {
							if strings.EqualFold(args[i], "/xml") {
								b, _ := os.ReadFile(args[i+1])
								activeXML = b
							}
						}
						return "RESTORED", nil
					}
				}
				return "", nil
			},
		}

		if _, err := MigrateWindowsScheduledTask(ctx, env); err == nil {
			t.Fatal("expected error when schtasks /create fails")
		}
		if !bytes.Equal(activeXML, origEncoded) {
			t.Fatalf("expected rollback re-registration from .bak to restore original task XML")
		}
	})
}
