package service

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReview5ForeignLinuxUnit(t *testing.T) {
	h := t.TempDir()
	for _, desc := range []string{"Backup of AnGe-Gravity logs", "Daily backup"} {
		bin, owned := isOwnedLinuxUnit(LinuxUnitPath(h), h, "[Unit]\nDescription="+desc+"\n[Service]\nExecStart=/usr/bin/backup-data --daily\n")
		t.Logf("unit=%s desc=%q command=%q owned=%v", DefaultLinuxUnit, desc, bin, owned)
		if owned {
			t.Error("foreign unit classified as owned")
		}
	}
}
func TestReview5LinuxSameUnitRollback(t *testing.T) {
	for _, before := range []bool{false, true} {
		h := t.TempDir()
		oldExe := filepath.Join(h, ".local/bin/mgy")
		newExe := filepath.Join(h, ".local/bin/aggy")
		raw, err := RenderLinuxUnit(InstallConfig{DataDir: filepath.Join(h, ".agy"), Mode: "run", BinaryPath: oldExe}, h)
		if err != nil {
			t.Fatal(err)
		}
		unit := LinuxUnitPath(h)
		if err = atomicWriteManifestDefault(unit, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		active := before
		runningExe := ""
		if active {
			runningExe = oldExe
		}
		var calls []string
		env := MigrationEnv{HomeDir: h, DataDir: filepath.Join(h, ".agy"), NewBinaryPath: newExe, FileExists: func(string) bool { return true },
			RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
				calls = append(calls, strings.Join(args[1:], " "))
				switch args[1] {
				case "is-active":
					if active {
						return "active", nil
					}
					return "inactive", errors.New("inactive")
				case "is-enabled":
					return "disabled", errors.New("disabled")
				case "stop", "disable":
					active = false
					runningExe = ""
				case "start", "restart":
					if args[1] == "restart" || !active {
						b, _ := os.ReadFile(unit)
						runningExe = extractSystemdExecBinary(string(b))
						active = true
					}
				}
				return "", nil
			},
			VerifyRunning: func(context.Context) error { return errors.New("simulated post-restart health failure") },
		}
		_, err = RestartLinuxWithMigration(context.Background(), env)
		restored, _ := os.ReadFile(unit)
		t.Logf("err=%v wasActive=%t active=%t process=%q manifest=%q calls=%v", err, before, active, filepath.Base(runningExe), filepath.Base(extractSystemdExecBinary(string(restored))), calls)
		if active != before || active && runningExe != oldExe {
			t.Error("rollback left wrong running service")
		}
	}
}

type review5Sink struct {
	bytes.Buffer
	ready chan struct{}
}

func (o *review5Sink) Write(p []byte) (int, error) {
	n, e := o.Buffer.Write(p)
	select {
	case o.ready <- struct{}{}:
	default:
	}
	return n, e
}
func TestReview5LogMiddle(t *testing.T) {
	for _, n := range []int{4096, 256 * 1024} {
		p := filepath.Join(t.TempDir(), "service.log")
		content := bytes.Repeat([]byte("x"), n)
		copy(content[n/2:], "OLD")
		content[n-1] = '\n'
		if e := os.WriteFile(p, content, 0600); e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithCancel(context.Background())
		out := &review5Sink{ready: make(chan struct{}, 1)}
		done := make(chan error, 1)
		go func() { done <- FollowLogs(ctx, p, 1, out) }()
		select {
		case <-out.ready:
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatal("initial tail timed out")
		}
		f, e := os.OpenFile(p, os.O_WRONLY, 0600)
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		if _, e = f.WriteAt([]byte("NEW"), int64(n/2)); e != nil {
			cancel()
			t.Fatal(e)
		}
		f.Close()
		future := time.Now().Add(time.Second)
		if e = os.Chtimes(p, future, future); e != nil {
			cancel()
			t.Fatal(e)
		}
		time.Sleep(400 * time.Millisecond)
		cancel()
		if e = <-done; e != nil {
			t.Fatal(e)
		}
		t.Logf("size=%d OLD=%v NEW=%v", n, strings.Contains(out.String(), "OLD"), strings.Contains(out.String(), "NEW"))
		if !strings.Contains(out.String(), "NEW") {
			t.Error("same length middle edit lost")
		}
	}
}
func TestReview5VerifierPID(t *testing.T) {
	verify := BuildProductionServiceVerifier(ProductionVerifyOptions{RequireHTTP: true, ExpectedVersion: "1.7.0", StatusFn: func(context.Context) (Status, error) { return Status{Installed: true, Running: true, PID: 0}, nil }, ProbeHealthFn: func(int) (bool, string) { return true, "1.7.0" }, SleepFn: func(time.Duration) {}})
	if err := verify(context.Background()); err == nil {
		t.Error("verified running with PID 0")
	}
}
func TestReview5WindowsTaskDescription(t *testing.T) {
	for _, desc := range []string{"Backup of AnGe-Gravity logs", "Daily backup"} {
		var calls []string
		m := newWindowsServiceController(t.TempDir(), DefaultWindowsTaskName, "", WindowsPlatformOps{
			RunStdout: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
				return "<Task><RegistrationInfo><Description>" + desc + "</Description></RegistrationInfo><Actions><Exec><Command>C:\\Tools\\calendar.exe</Command><Arguments>--daily</Arguments></Exec></Actions></Task>", nil
			},
			RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
				calls = append(calls, args[0])
				return "", nil
			},
			Sleep: func(time.Duration) {},
		})
		removed, err := m.Uninstall(context.Background())
		t.Logf("task desc=%q removed=%v err=%v calls=%v", desc, removed, err, calls)
		if removed || len(calls) > 0 {
			t.Error("foreign scheduled task touched")
		}
	}
}
func TestReview5WindowsStaleSpecPrefix(t *testing.T) {
	h := t.TempDir()
	if err := SaveWindowsUserServiceSpec(h, WindowsUserServiceSpec{Managed: true, Name: DefaultWindowsTaskName, BinaryPath: "C:\\Apps\\aggy.exe", CommandLine: "C:\\Apps\\aggy.exe run -qr=false"}); err != nil {
		t.Fatal(err)
	}
	deleted := 0
	m := newWindowsServiceController(h, DefaultWindowsTaskName, "", WindowsPlatformOps{
		QueryHKCURun: func(name string) (string, bool) {
			return "C:\\Reports\\aggy-backup.exe --daily", name == DefaultWindowsTaskName
		},
		DeleteHKCURun: func(name string) (bool, error) { deleted++; return true, nil },
		Sleep:         func(time.Duration) {},
	})
	removed, err := m.Uninstall(context.Background())
	t.Logf("changed HKCU executable removed=%v err=%v deletes=%d", removed, err, deleted)
	if removed || deleted != 0 {
		t.Error("HKCU command replaced by aggy-backup.exe silently accepted")
	}
}
func TestReview5LegacyInstallationStatus(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("AGY_DATA_DIR", filepath.Join(h, ".agy"))
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(h, ".agy"))
	cfg := InstallConfig{DataDir: filepath.Join(h, ".agy"), Mode: "run", BinaryPath: filepath.Join(h, ".local/bin/mgy")}
	m, err := NewManager()
	if err != nil {
		t.Fatal(err)
	}
	var manifest, oldPath string
	switch m.ServiceName() {
	case DefaultDarwinLabel:
		manifest, err = RenderDarwinPlist(cfg, h)
		manifest = strings.ReplaceAll(manifest, DefaultDarwinLabel, LegacyDarwinLabel)
		oldPath = filepath.Join(h, "Library/LaunchAgents", LegacyDarwinLabel+".plist")
	case DefaultLinuxUnit:
		manifest, err = RenderLinuxUnit(cfg, h)
		oldPath = filepath.Join(filepath.Dir(LinuxUnitPath(h)), LegacyLinuxUnitMgy)
	default:
		t.Skip("POSIX-only test")
	}
	if err != nil {
		t.Fatal(err)
	}
	if e := atomicWriteManifestDefault(oldPath, []byte(manifest), 0600); e != nil {
		t.Fatal(e)
	}
	var legacy, exists, owned bool
	if m.ServiceName() == DefaultDarwinLabel {
		_, legacy, exists = findInstalledDarwinPlist(h)
		info, e := parseDarwinPlistInspection([]byte(manifest))
		if e != nil {
			t.Fatal(e)
		}
		owned = isOwnedDarwinPlist(oldPath, h, info)
	} else {
		_, _, legacy, exists = findInstalledLinuxUnit(h)
		_, owned = isOwnedLinuxUnit(oldPath, h, manifest)
	}
	st, err := m.Status(context.Background())
	t.Logf("legacy=%v exists=%v owned=%v status.Installed=%v statusErr=%v", legacy, exists, owned, st.Installed, err)
	if legacy && exists && owned && !st.Installed {
		t.Error("make preflight will skip restart for a managed legacy service")
	}
}

func TestReview5UninstallRequiresGatewayArguments(t *testing.T) {
	home := t.TempDir()
	for _, unit := range []string{
		"ExecStart=/usr/bin/calendar\nEnvironment=AGY_SERVICE_MANAGED=1",
		"ExecStart=/opt/reports/aggy-backup run -qr=false\nEnvironment=MY_AGY_SERVICE_MANAGED=1",
		"ExecStart=/opt/reports/aggy-backup --daily",
		"ExecStart=/usr/bin/backup --daily\nExecStart=/opt/release/aggy run -qr=false",
	} {
		if _, owned := isOwnedLinuxUnit(LinuxUnitPath(home), home, "[Service]\n"+unit+"\n"); owned {
			t.Errorf("claimed unrelated unit %q", unit)
		}
	}
}

func TestReview5WindowsMatchingImageNeedsServiceMode(t *testing.T) {
	const bin = `C:\Apps\aggy.exe`
	procs := []WindowsProcessInfo{
		{PID: 5, ExecutablePath: bin, CommandLine: bin + " service restart"},
		{PID: 6, ExecutablePath: bin, CommandLine: bin + " pair"},
		{PID: 7, ExecutablePath: bin, CommandLine: `C:\Other\aggy.exe run -qr=false`},
		{PID: 8, ExecutablePath: bin, CommandLine: bin + " node -qr=false"},
		{PID: 9, ExecutablePath: bin},
	}
	if got := FilterOwnedWindowsServiceProcesses(0, bin, "", procs); len(got) != 1 || got[0] != 8 {
		t.Fatalf("unexpected targets %v", got)
	}
}
