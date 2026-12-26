package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestReview24_R4_F09_WindowsUninstallVerifiesLiveTargetAgainstStaleSpec verifies that
// even when a stale managed WindowsUserServiceSpec exists on disk (`Managed: true`, `Name: "AgyGateway"`),
// Uninstall inspects the actual current HKCU Run / Scheduled Task command before deleting anything:
//   - Foreign HKCU Run commands (e.g. `C:\Other\calendar.exe --reminders` or wrapper passing `aggy` as an argument)
//     are rejected with ErrForeignService, 0 DeleteHKCURun calls, removed=false, and spec/entry preserved;
//   - Empty or malformed/unparseable HKCU Run values are rejected without deletion;
//   - Owned live commands (matching spec BinaryPath/CommandLine, conhost-wrapped aggy.exe, or legacy mgy.exe)
//     uninstall cleanly.
func TestReview24_R4_F09_WindowsUninstallVerifiesLiveTargetAgainstStaleSpec(t *testing.T) {
	writeStaleManagedSpec := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		if err := SaveWindowsUserServiceSpec(dir, WindowsUserServiceSpec{
			Backend:     WindowsBackendHKCURun,
			Name:        DefaultWindowsTaskName,
			Managed:     true,
			BinaryPath:  `C:\Apps\aggy.exe`,
			CommandLine: `"C:\Apps\aggy.exe" run -qr=false`,
		}); err != nil {
			t.Fatalf("SaveWindowsUserServiceSpec: %v", err)
		}
		return dir
	}

	t.Run("stale_managed_spec_rejects_foreign_hkcu_run_command", func(t *testing.T) {
		dir := writeStaleManagedSpec(t)
		reg := map[string]string{
			DefaultWindowsTaskName: `C:\Other\calendar.exe --reminders`,
		}
		deleted := 0
		ctrl := newWindowsServiceController(dir, DefaultWindowsTaskName, "", WindowsPlatformOps{
			QueryHKCURun: func(name string) (string, bool) {
				v, ok := reg[name]
				return v, ok
			},
			DeleteHKCURun: func(name string) (bool, error) {
				deleted++
				delete(reg, name)
				return true, nil
			},
			Sleep: func(time.Duration) {},
		})

		removed, err := ctrl.Uninstall(context.Background())
		if removed || err == nil || !errors.Is(err, ErrForeignService) || deleted != 0 {
			t.Fatalf("F09: foreign HKCU Run command must NOT be deleted via stale spec: removed=%v err=%v deleted=%d",
				removed, err, deleted)
		}
		if got := reg[DefaultWindowsTaskName]; got != `C:\Other\calendar.exe --reminders` {
			t.Fatalf("F09: foreign HKCU Run value was altered: %q", got)
		}
	})

	t.Run("stale_managed_spec_rejects_argument_only_aggy_or_malformed_command", func(t *testing.T) {
		for _, foreignCmd := range []string{
			`C:\Tools\monitor.exe C:\Apps\aggy.exe`,
			`"C:\Windows\System32\conhost.exe" --headless "C:\Other\runner.exe" --watch aggy`,
			`   `,
			`"C:\Unclosed\quote.exe run -qr=false`,
		} {
			dir := writeStaleManagedSpec(t)
			reg := map[string]string{DefaultWindowsTaskName: foreignCmd}
			deleted := 0
			ctrl := newWindowsServiceController(dir, DefaultWindowsTaskName, "", WindowsPlatformOps{
				QueryHKCURun: func(name string) (string, bool) {
					v, ok := reg[name]
					return v, ok
				},
				DeleteHKCURun: func(name string) (bool, error) {
					deleted++
					delete(reg, name)
					return true, nil
				},
				Sleep: func(time.Duration) {},
			})
			removed, err := ctrl.Uninstall(context.Background())
			if removed || err == nil || !errors.Is(err, ErrForeignService) || deleted != 0 {
				t.Fatalf("F09: command %q must be rejected untouched: removed=%v err=%v deleted=%d",
					foreignCmd, removed, err, deleted)
			}
		}
	})

	t.Run("owned_conhost_wrapped_custom_binary_matching_spec_uninstalls_cleanly", func(t *testing.T) {
		dir := t.TempDir()
		customBin := `C:\CustomRelease\my-gateway-runner.exe`
		conhostCmd := `"C:\Windows\System32\conhost.exe" --headless "` + customBin + `" run -qr=false`
		if err := SaveWindowsUserServiceSpec(dir, WindowsUserServiceSpec{
			Backend:     WindowsBackendHKCURun,
			Name:        DefaultWindowsTaskName,
			Managed:     true,
			BinaryPath:  customBin,
			ConhostPath: `C:\Windows\System32\conhost.exe`,
			CommandLine: conhostCmd,
		}); err != nil {
			t.Fatal(err)
		}
		reg := map[string]string{DefaultWindowsTaskName: conhostCmd}
		deleted := 0
		ctrl := newWindowsServiceController(dir, DefaultWindowsTaskName, "", WindowsPlatformOps{
			QueryHKCURun: func(name string) (string, bool) {
				v, ok := reg[name]
				return v, ok
			},
			DeleteHKCURun: func(name string) (bool, error) {
				deleted++
				delete(reg, name)
				return true, nil
			},
			Sleep: func(time.Duration) {},
		})
		removed, err := ctrl.Uninstall(context.Background())
		if !removed || err != nil || deleted != 1 || len(reg) != 0 {
			t.Fatalf("F09: owned custom binary matching spec must uninstall cleanly: removed=%v err=%v deleted=%d left=%d",
				removed, err, deleted, len(reg))
		}
	})
}

// TestReview24_R4_F09_UninstallScriptsRejectDescriptionAndArgFalsePositives verifies:
//  1. scripts/uninstall.sh (# 0. 先卸载 .. # 1. 停止运行) in an empty-PATH bash environment:
//     - Sample 1: Description mentions AnGe-Gravity while ExecStart runs /usr/bin/backup-data -> 0 ops;
//     - Sample 2: ExecStart runs /usr/bin/monitor with /opt/tools/aggy as an argument -> 0 ops;
//     - Sample 2b: ExecStart with systemd modifiers (-@/usr/bin/python3 /opt/aggy/script.py) -> 0 ops;
//     - Sample 3: ExecStart=/opt/release/aggy-1.8.0 run -qr=false + Environment="AGY_SERVICE_MANAGED=1" -> uninstalled!
//  2. scripts/uninstall.ps1 does not unconditionally trust task/run name MultigravityGateway or Description text
//     without verifying the target executable, and filters Stop-Process by executable path.
func TestReview24_R4_F09_UninstallScriptsRejectDescriptionAndArgFalsePositives(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" {
		rawBytes, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "uninstall.sh"))
		if err != nil {
			t.Fatal(err)
		}
		raw := string(rawBytes)
		startIdx := strings.Index(raw, "# 0. 先卸载")
		endIdx := strings.Index(raw, "# 1. 停止运行")
		if startIdx < 0 || endIdx <= startIdx {
			t.Fatal("missing `# 0. 先卸载` .. `# 1. 停止运行` anchors in scripts/uninstall.sh")
		}
		section := raw[startIdx:endIdx]

		mock := `exec 3>&1
uname() { echo Linux; }
id() { echo 1000; }
msg() { :; }
systemctl() { printf "systemctl %s\n" "$*" >&3; }
rm() {
  printf "rm %s\n" "$*" >&3
  for arg in "$@"; do
    case "$arg" in -*) ;; *) /bin/rm -f "$arg" ;; esac
  done
}
`
		runLinuxUnitSample := func(t *testing.T, unitFileName, unitBody string) (string, bool) {
			t.Helper()
			tmpHome := t.TempDir()
			emptyBin := filepath.Join(tmpHome, "empty")
			if err := os.MkdirAll(emptyBin, 0700); err != nil {
				t.Fatal(err)
			}
			unitPath := filepath.Join(tmpHome, ".config", "systemd", "user", unitFileName)
			if err := os.MkdirAll(filepath.Dir(unitPath), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(unitPath, []byte(unitBody), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/bash", "-c", mock+section)
			cmd.Dir = tmpHome
			cmd.Env = []string{"PATH=" + emptyBin, "HOME=" + tmpHome}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("uninstall.sh failed on %s: %v\n%s", unitFileName, err, string(out))
			}
			_, statErr := os.Stat(unitPath)
			return strings.TrimSpace(string(out)), statErr == nil
		}

		for _, tc := range []struct {
			name string
			file string
			body string
		}{
			{
				name: "description_mentions_ange_gravity_on_backup_service",
				file: "backup-ange.service",
				body: "[Unit]\nDescription=Backup of AnGe-Gravity logs\n[Service]\nExecStart=/usr/bin/backup-data --daily\n",
			},
			{
				name: "foreign_monitor_with_aggy_as_argument",
				file: "watch-aggy.service",
				body: "[Service]\nExecStart=/usr/bin/monitor /opt/tools/aggy\n",
			},
			{
				name: "systemd_prefix_modifiers_with_aggy_argument",
				file: "prefixed-watch.service",
				body: "[Service]\nExecStart=-@/usr/bin/python3 /opt/tools/aggy-watch.py\n",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out, stillExists := runLinuxUnitSample(t, tc.file, tc.body)
				if out != "" || !stillExists {
					t.Fatalf("F09: foreign unit %s must have 0 ops and remain on disk, got out=%q exists=%v",
						tc.file, out, stillExists)
				}
			})
		}

		t.Run("owned_versioned_aggy_with_managed_env_uninstalls", func(t *testing.T) {
			out, stillExists := runLinuxUnitSample(
				t,
				"aggy-custom.service",
				"[Service]\nExecStart=/opt/release/aggy-1.8.0 run -qr=false\nEnvironment=\"AGY_SERVICE_MANAGED=1\"\n",
			)
			if !strings.Contains(out, "systemctl --user disable --now aggy-custom.service") || stillExists {
				t.Fatalf("F09: owned aggy-1.8.0 unit must be disabled and removed, got out=%q exists=%v", out, stillExists)
			}
		})
	}

	psBytes, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "uninstall.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	psSrc := string(psBytes)
	if strings.Contains(psSrc, `if ($Name -ieq "MultigravityGateway") { return $true }`) {
		t.Fatal("F09: scripts/uninstall.ps1 must NOT unconditionally trust task/run name MultigravityGateway without checking target executable")
	}
	if strings.Contains(psSrc, `Get-Process -Name aggy, mgy -ErrorAction SilentlyContinue | Stop-Process -Force`) {
		t.Fatal("F09: scripts/uninstall.ps1 must filter processes by owned executable path before Stop-Process")
	}
}
