package service

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestR4F15_ScheduledTaskStopDeniedAbortsRestart(t *testing.T) {
	t.Run("no_migration_stop_denied", func(t *testing.T) {
		var calls []string
		env := MigrationEnv{
			HomeDir: t.TempDir(),
			RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
				if len(args) > 0 {
					calls = append(calls, args[0])
				}
				switch args[0] {
				case "/query":
					return `<Task><RegistrationInfo><Description>AnGe-Gravity</Description></RegistrationInfo><Actions><Exec><Command>C:\Apps\aggy.exe</Command><Arguments>run -qr=false</Arguments></Exec></Actions></Task>`, nil
				case "/end":
					return "", errors.New("stop denied")
				}
				return "", nil
			},
			VerifyRunning: func(context.Context) error { return nil },
		}
		rep, err := RestartWindowsWithMigration(context.Background(), env)
		if err == nil {
			t.Fatalf("expected error when schtasks /end fails, got nil (migrated=%v, calls=%v)", rep.Migrated, calls)
		}
		for _, c := range calls {
			if strings.EqualFold(c, "/run") {
				t.Fatalf("must not invoke schtasks /run after /end failure; calls=%v", calls)
			}
		}
	})

	t.Run("migration_stop_denied", func(t *testing.T) {
		var calls []string
		env := MigrationEnv{
			HomeDir:       t.TempDir(),
			NewBinaryPath: `C:\Apps\aggy.exe`,
			FileExists:    func(string) bool { return true },
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) > 0 {
					calls = append(calls, args[0])
					switch args[0] {
					case "/query":
						if len(args) >= 3 && args[2] == LegacyWindowsTaskName {
							return `<Task><RegistrationInfo><Description>AnGe-Gravity</Description></RegistrationInfo><Actions><Exec><Command>C:\Apps\mgy.exe</Command><Arguments>run -qr=false</Arguments></Exec></Actions></Task>`, nil
						}
						return "", errors.New("not found")
					case "/end":
						return "ERROR: Access is denied.", errors.New("stop denied")
					}
				}
				return "", nil
			},
		}
		rep, err := RestartWindowsWithMigration(context.Background(), env)
		if err == nil {
			t.Fatalf("expected migration restart to abort when /end fails, got nil (migrated=%v, calls=%v)", rep.Migrated, calls)
		}
		for _, c := range calls {
			if strings.EqualFold(c, "/run") || strings.EqualFold(c, "/create") {
				t.Fatalf("must not overwrite or /run task after /end failure; calls=%v", calls)
			}
		}
	})

	t.Run("stuck_running_after_end_aborts_before_run", func(t *testing.T) {
		var calls []string
		env := MigrationEnv{
			HomeDir: t.TempDir(),
			RunCmd: func(_ context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if strings.EqualFold(name, "schtasks.exe") && len(args) > 0 {
					calls = append(calls, args[0])
					if args[0] == "/query" {
						return `<Task><RegistrationInfo><Description>AnGe-Gravity</Description></RegistrationInfo><Actions><Exec><Command>C:\Apps\aggy.exe</Command><Arguments>run -qr=false</Arguments></Exec></Actions></Task>`, nil
					}
					return "", nil
				}
				return "", nil
			},
			FindRunningPIDs: func(context.Context) []int { return []int{4455} },
			SleepFn:         func(time.Duration) {},
		}
		_, err := RestartWindowsWithMigration(context.Background(), env)
		if err == nil {
			t.Fatalf("expected error when old task instance remains Running after /end, got nil")
		}
		for _, c := range calls {
			if strings.EqualFold(c, "/run") {
				t.Fatalf("must not call /run while old instance is still Running; calls=%v", calls)
			}
		}
	})
}

func TestR4F15_VerifierRejectsEmptyVersionWhenExpectedSet(t *testing.T) {
	verifyEmpty := BuildProductionServiceVerifier(ProductionVerifyOptions{
		RequireHTTP:     true,
		ExpectedVersion: "1.7.1",
		StatusFn: func(context.Context) (Status, error) {
			return Status{Installed: true, Running: true, PID: 321}, nil
		},
		ProbeHealthFn: func(int) (bool, string) { return true, "" },
		SleepFn:       func(time.Duration) {},
	})
	if err := verifyEmpty(context.Background()); err == nil {
		t.Fatal("expected verifier to reject empty /healthz version when ExpectedVersion=1.7.1")
	}

	verifyMatch := BuildProductionServiceVerifier(ProductionVerifyOptions{
		RequireHTTP:     true,
		ExpectedVersion: "1.7.1",
		StatusFn: func(context.Context) (Status, error) {
			return Status{Installed: true, Running: true, PID: 321}, nil
		},
		ProbeHealthFn: func(int) (bool, string) { return true, "v1.7.1" },
		SleepFn:       func(time.Duration) {},
	})
	if err := verifyMatch(context.Background()); err != nil {
		t.Fatalf("expected matching version v1.7.1 to pass, got %v", err)
	}
}

func TestR4F15_LinuxRollbackPreservesDisabledAndActiveCombinations(t *testing.T) {
	cases := []struct {
		name        string
		wasEnabled  bool
		wasActive   bool
		wantEnabled bool
		wantStarted bool
	}{
		{name: "disabled_inactive", wasEnabled: false, wasActive: false, wantEnabled: false, wantStarted: false},
		{name: "disabled_active", wasEnabled: false, wasActive: true, wantEnabled: false, wantStarted: true},
		{name: "enabled_inactive", wasEnabled: true, wasActive: false, wantEnabled: true, wantStarted: false},
		{name: "enabled_active", wasEnabled: true, wasActive: true, wantEnabled: true, wantStarted: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := t.TempDir()
			cfg := InstallConfig{
				DataDir:    filepath.Join(h, ".agy"),
				Mode:       "run",
				BinaryPath: filepath.Join(h, ".local", "bin", "aggy"),
			}
			text, err := RenderLinuxUnit(cfg, h)
			if err != nil {
				t.Fatal(err)
			}
			unit := filepath.Join(filepath.Dir(LinuxUnitPath(h)), LegacyLinuxUnitMgy)
			if err := atomicWriteManifestDefault(unit, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}

			gotEnabledOld := false
			gotStartedOld := false
			env := MigrationEnv{
				HomeDir:       h,
				DataDir:       cfg.DataDir,
				NewBinaryPath: cfg.BinaryPath,
				RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
					if len(args) < 2 {
						return "", nil
					}
					switch args[1] {
					case "is-active":
						if tc.wasActive {
							return "active", nil
						}
						return "inactive", errors.New("inactive")
					case "is-enabled":
						if tc.wasEnabled {
							return "enabled", nil
						}
						return "disabled", errors.New("disabled")
					case "enable":
						if len(args) >= 3 && args[2] == LegacyLinuxUnitMgy {
							gotEnabledOld = true
						}
					case "start":
						if len(args) >= 3 && args[2] == LegacyLinuxUnitMgy {
							gotStartedOld = true
						}
					case "restart":
						return "", errors.New("simulated restart failure")
					}
					return "", nil
				},
			}

			if _, err := RestartLinuxWithMigration(context.Background(), env); err == nil {
				t.Fatal("expected simulated restart failure")
			}
			if gotEnabledOld != tc.wantEnabled {
				t.Fatalf("rollback enable(%s) = %t, want %t", LegacyLinuxUnitMgy, gotEnabledOld, tc.wantEnabled)
			}
			if gotStartedOld != tc.wantStarted {
				t.Fatalf("rollback start(%s) = %t, want %t", LegacyLinuxUnitMgy, gotStartedOld, tc.wantStarted)
			}
		})
	}
}

type r4LogSink struct {
	bytes.Buffer
	writes atomic.Int32
	ch     chan struct{}
}

func (s *r4LogSink) Write(p []byte) (int, error) {
	n, err := s.Buffer.Write(p)
	s.writes.Add(1)
	select {
	case s.ch <- struct{}{}:
	default:
	}
	return n, err
}

func TestR4F15_FollowLogsDetectsSameLengthIdenticalSuffixRewriteAndAppendAndRotation(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "service.log")
	suffix := strings.Repeat("x", 64) + "\n"
	if err := os.WriteFile(logPath, []byte("old "+suffix), 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sink := &r4LogSink{ch: make(chan struct{}, 8)}
	done := make(chan error, 1)
	go func() { done <- FollowLogs(ctx, logPath, 1, sink) }()

	waitWrite := func(step string) {
		t.Helper()
		select {
		case <-sink.ch:
		case <-time.After(1500 * time.Millisecond):
			t.Fatalf("timed out waiting for FollowLogs output at %s (got so far: %q)", step, sink.String())
		}
	}

	// 1. Initial tail
	waitWrite("initial")

	// 2. Same-inode, identical length, identical last 64 bytes rewrite ("old " -> "new ")
	if err := os.WriteFile(logPath, []byte("new "+suffix), 0600); err != nil {
		t.Fatal(err)
	}
	waitWrite("identical-suffix-rewrite")

	// 3. Normal append (must stream only appended line without re-emitting "new ...")
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("appended-line\n"); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	waitWrite("normal-append")

	// 4. Inode rotation via rename + create
	rotatedTmp := filepath.Join(dir, "service.log.next")
	if err := os.WriteFile(rotatedTmp, []byte("rotated-fresh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(rotatedTmp, logPath); err != nil {
		t.Fatal(err)
	}
	waitWrite("inode-rotation")

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("FollowLogs returned error: %v", err)
	}

	got := sink.String()
	for _, want := range []string{"old " + suffix, "new " + suffix, "appended-line\n", "rotated-fresh\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("FollowLogs missing %q in output:\n%s", want, got)
		}
	}
	if cnt := strings.Count(got, "new "+suffix); cnt != 1 {
		t.Fatalf("expected 'new + suffix' emitted once (not duplicated on append), got %d in:\n%s", cnt, got)
	}
}
