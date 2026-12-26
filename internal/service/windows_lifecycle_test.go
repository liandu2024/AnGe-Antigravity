package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestWindowsTaskLifecycleUsesRegisteredNameAndPort(t *testing.T) {
	const gateway = "C:/Users/Test User/.local/bin/aggy.exe"
	for _, task := range []string{DefaultWindowsTaskName, LegacyWindowsTaskName} {
		t.Run(task, func(t *testing.T) {
			command, arguments := gateway, "run -qr=false -port 59999"
			if task == LegacyWindowsTaskName {
				command, arguments = "C:/Windows/System32/conhost.exe", "--headless \""+gateway+"\" "+arguments
			}
			xml := "<Task><Actions><Exec><Command>" + command + "</Command><Arguments>" + arguments + "</Arguments></Exec></Actions></Task>"
			running, installed := true, true
			run := func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if name == "powershell.exe" {
					if args[len(args)-1] != EncodePowerShellCommand(BuildWindowsTaskStateCOMScript(task)) {
						t.Fatal("querying state of wrong task")
					}
					if running {
						return "Running", nil
					}
					return "Ready", nil
				}
				if name != "schtasks.exe" || len(args) < 3 || args[2] != task || !installed {
					return "", errors.New("not found")
				}
				switch args[0] {
				case "/query":
					return xml, nil
				case "/end":
					running = false
				case "/delete":
					installed = false
				default:
					t.Fatalf("unexpected task operation %q", args)
				}
				return "", nil
			}
			ctx := context.Background()
			m := newWindowsServiceController(t.TempDir(), DefaultWindowsTaskName, "", WindowsPlatformOps{
				RunCmd: run, Sleep: func(time.Duration) {},
			})
			st, err := m.Status(ctx)
			if err != nil || !st.Installed || !st.Running || st.Name != task || st.Port != 59999 || st.BinaryPath != gateway {
				t.Fatalf("status = %+v, err = %v", st, err)
			}
			if err := m.Stop(ctx); err != nil || running {
				t.Fatalf("stop: running=%t, err=%v", running, err)
			}
			if removed, err := m.Uninstall(ctx); err != nil || !removed || installed {
				t.Fatalf("uninstall: removed=%t installed=%t err=%v", removed, installed, err)
			}
		})
	}
}

func TestWindowsHKCUMigrationUsesLiveProcessIdentity(t *testing.T) {
	for _, action := range []string{"start", "restart", "reinstall"} {
		for _, failure := range []string{"none", "registry", "launch", "verify"} {
			t.Run(action+"/"+failure, func(t *testing.T) {
				const oldBin, newBin = "C:/Users/Test/.local/bin/agy.exe", "C:/Users/Test/.local/bin/aggy.exe"
				dir := t.TempDir()
				oldCmd, oldArgs, err := BuildWindowsRunCommandLine(InstallConfig{BinaryPath: oldBin, DataDir: dir, Port: 59999}, "")
				if err != nil {
					t.Fatal(err)
				}
				if err := SaveWindowsUserServiceSpec(dir, WindowsUserServiceSpec{
					Backend: WindowsBackendHKCURun, Name: LegacyWindowsTaskName, BinaryPath: oldBin,
					Args: oldArgs, DataDir: dir, CommandLine: oldCmd,
				}); err != nil {
					t.Fatal(err)
				}
				reg := map[string]string{LegacyWindowsTaskName: oldCmd}
				procs := []WindowsProcessInfo{{PID: 121, ExecutablePath: oldBin, CommandLine: oldCmd}}
				spec := func() WindowsUserServiceSpec {
					s, err := LoadWindowsUserServiceSpec(dir)
					if err != nil {
						t.Fatal(err)
					}
					return s
				}
				// Match production: every call re-reads the expected image from disk.
				pids := func(context.Context) []int {
					return FilterOwnedWindowsServiceProcesses(111, spec().BinaryPath, dir, procs)
				}
				ctx := context.Background()
				m := newWindowsServiceController(dir, DefaultWindowsTaskName, "", WindowsPlatformOps{
					QueryHKCURun: func(name string) (string, bool) { cmd, ok := reg[name]; return cmd, ok },
					SetHKCURun: func(name, cmd string) error {
						if len(procs) > 0 {
							t.Fatal("changed registry while old process still running")
						}
						if failure == "registry" {
							return errors.New("registry refused")
						}
						reg[name] = cmd
						return nil
					},
					DeleteHKCURun:     func(name string) (bool, error) { delete(reg, name); return true, nil },
					ResolveBinaryPath: func(string) (string, error) { return newBin, nil },
					FindRunningPIDs:   pids, Sleep: func(time.Duration) {},
					RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
						if name == "taskkill.exe" {
							procs = nil
							return "", nil
						}
						return "", errors.New("not found")
					},
					StartDetachedProcess: func(bin string, args []string, _ string) error {
						if len(procs) > 0 {
							return fmt.Errorf("port 59999 occupied by %s", procs[0].ExecutablePath)
						}
						if failure == "launch" && bin == newBin {
							return errors.New("start refused")
						}
						procs = []WindowsProcessInfo{{PID: 122, ExecutablePath: bin, CommandLine: spec().CommandLine}}
						return nil
					},
					VerifyRunning: func(context.Context) error {
						if failure == "verify" {
							return errors.New("health check failed")
						}
						return nil
					},
				})
				if st, err := m.Status(ctx); err != nil || !st.Running || st.Port != 59999 || st.Name != LegacyWindowsTaskName {
					t.Fatalf("initial status = %+v, err = %v", st, err)
				}
				switch action {
				case "start":
					err = m.Start(ctx)
				case "restart":
					err = m.Restart(ctx)
				case "reinstall":
					_, err = m.Install(ctx, InstallConfig{BinaryPath: newBin, DataDir: dir, Port: 59999})
				}
				wantBin, wantName := newBin, DefaultWindowsTaskName
				if failure != "none" {
					wantBin, wantName = oldBin, LegacyWindowsTaskName
				}
				if (err != nil) != (failure != "none") {
					t.Fatalf("%s error = %v", action, err)
				}
				s := spec()
				if s.BinaryPath != wantBin || s.Name != wantName || len(reg) != 1 || reg[wantName] != s.CommandLine || len(pids(ctx)) != 1 || procs[0].PID != 122 {
					t.Fatalf("spec = %+v, registry = %v, processes = %+v", s, reg, procs)
				}
			})
		}
	}
}

func TestWindowsLegacyTaskUninstallKeepsRegistrationUntilProcessExits(t *testing.T) {
	const xml = "<Task><Actions><Exec><Command>C:/Users/Test/.local/bin/mgy.exe</Command><Arguments>run -qr=false</Arguments></Exec></Actions></Task>"
	m := newWindowsServiceController(t.TempDir(), DefaultWindowsTaskName, "", WindowsPlatformOps{
		RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
			if name != "schtasks.exe" || len(args) < 3 || args[2] != LegacyWindowsTaskName {
				return "", errors.New("not found")
			}
			switch args[0] {
			case "/query":
				return xml, nil
			case "/end":
				return "", nil
			default:
				t.Fatalf("unexpected task operation %q", args)
			}
			return "", nil
		},
		FindRunningPIDs: func(context.Context) []int { return []int{121} },
		Sleep:           func(time.Duration) {},
	})
	if removed, err := m.Uninstall(context.Background()); removed || err == nil {
		t.Fatalf("removed=%t err=%v", removed, err)
	}
}
