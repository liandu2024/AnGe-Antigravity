package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestReview23_S01_UninstallScriptOwnershipInEmptyPath verifies that the service-uninstall
// section of scripts/uninstall.sh (between `# 0. 先卸载` and `# 1. 停止运行`) works in an
// empty-PATH `/bin/bash` sandbox (matching probes/uninstall.py):
//  1. Foreign /opt/other/agy manifests on Darwin & Linux trigger 0 launchctl/systemctl/rm calls and remain on disk;
//  2. Owned manifests (both legacy v1.7.0 agy and new custom-binary aggy-1.8.0) are cleanly stopped and removed.
func TestReview23_S01_UninstallScriptOwnershipInEmptyPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX bash uninstall section test runs on Unix hosts")
	}

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	scriptBytes, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "uninstall.sh"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(scriptBytes)
	startIdx := strings.Index(src, "# 0. 先卸载")
	endIdx := strings.Index(src, "# 1. 停止运行")
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatalf("missing required comment anchors `# 0. 先卸载` .. `# 1. 停止运行` in scripts/uninstall.sh")
	}
	section := src[startIdx:endIdx]

	mockPreamble := `
msg() { printf "msg %s\n" "$2" >&4; }
id() { echo 999; }
uname() { echo "$PLAT"; }
launchctl() { printf "launchctl %s\n" "$*" >&3; }
systemctl() { printf "systemctl %s\n" "$*" >&3; [[ "$*" != *list-unit-files* ]]; }
rm() {
  printf "rm %s\n" "$*" >&3
  for arg in "$@"; do
    case "$arg" in -*) ;; *) /bin/rm -f "$arg" ;; esac
  done
}
exec 3>&1
exec 4>/dev/null
`

	runSection := func(t *testing.T, homeDir, plat string) string {
		t.Helper()
		emptyPath := filepath.Join(homeDir, "empty-bin")
		if err := os.MkdirAll(emptyPath, 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/bin/bash", "-c", mockPreamble+section)
		cmd.Env = []string{
			"HOME=" + homeDir,
			"PLAT=" + plat,
			"PATH=" + emptyPath,
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("uninstall section failed on %s: %v\n%s", plat, err, string(out))
		}
		return string(out)
	}

	// 1. Foreign /opt/other/agy on Darwin & Linux -> 0 launchctl/systemctl/rm calls, file untouched.
	{
		tmpHome := t.TempDir()
		foreignPlist := filepath.Join(tmpHome, "Library", "LaunchAgents", "com.agy.gateway.plist")
		_ = os.MkdirAll(filepath.Dir(foreignPlist), 0700)
		_ = os.WriteFile(foreignPlist, []byte(`<plist><dict><key>Label</key><string>com.agy.gateway</string><key>ProgramArguments</key><array><string>/opt/other/agy</string></array></dict></plist>`), 0600)

		outDarwin := runSection(t, tmpHome, "Darwin")
		if strings.TrimSpace(outDarwin) != "" {
			t.Fatalf("expected 0 launchctl/rm calls for foreign Darwin plist, got:\n%s", outDarwin)
		}
		if _, err := os.Stat(foreignPlist); err != nil {
			t.Fatalf("foreign Darwin plist was deleted: %v", err)
		}

		foreignUnit := filepath.Join(tmpHome, ".config", "systemd", "user", "agy.service")
		_ = os.MkdirAll(filepath.Dir(foreignUnit), 0700)
		_ = os.WriteFile(foreignUnit, []byte("[Service]\nExecStart=/opt/other/agy unrelated-operation\n"), 0600)

		outLinux := runSection(t, tmpHome, "Linux")
		if strings.TrimSpace(outLinux) != "" {
			t.Fatalf("expected 0 systemctl/rm calls for foreign Linux unit, got:\n%s", outLinux)
		}
		if _, err := os.Stat(foreignUnit); err != nil {
			t.Fatalf("foreign Linux unit was deleted: %v", err)
		}
	}

	// 2. Owned custom-binary `aggy-1.8.0` and legacy `v1.7.0` manifests -> stopped and removed cleanly!
	{
		tmpHome := t.TempDir()
		customCfg := InstallConfig{
			BinaryPath: filepath.Join(tmpHome, "custom-gateway-1.8.0"),
			Mode:       "run",
			DataDir:    filepath.Join(tmpHome, ".agy"),
			LogPath:    filepath.Join(tmpHome, ".agy", "logs", "service.log"),
		}
		ownedPlistText, err := RenderDarwinPlist(customCfg, tmpHome)
		if err != nil {
			t.Fatal(err)
		}
		plistPath := DarwinPlistPath(tmpHome)
		_ = os.MkdirAll(filepath.Dir(plistPath), 0700)
		_ = os.WriteFile(plistPath, []byte(ownedPlistText), 0600)

		outDarwin := runSection(t, tmpHome, "Darwin")
		if !strings.Contains(outDarwin, "launchctl bootout") || !strings.Contains(outDarwin, "rm -f "+plistPath) {
			t.Fatalf("expected owned Darwin plist to be stopped and removed, got:\n%s", outDarwin)
		}
		if _, err := os.Stat(plistPath); !os.IsNotExist(err) {
			t.Fatalf("expected owned Darwin plist removed, stat err=%v", err)
		}

		legacyUnitText := renderLegacyV170LinuxUnit(InstallConfig{
			BinaryPath: filepath.Join(tmpHome, ".local", "bin", "agy"),
			Mode:       "run",
			DataDir:    filepath.Join(tmpHome, ".agy"),
			LogPath:    filepath.Join(tmpHome, ".agy", "logs", "service.log"),
		})
		unitPath := LinuxUnitPath(tmpHome)
		_ = os.MkdirAll(filepath.Dir(unitPath), 0700)
		_ = os.WriteFile(unitPath, []byte(legacyUnitText), 0600)

		outLinux := runSection(t, tmpHome, "Linux")
		if !strings.Contains(outLinux, "systemctl --user disable --now agy.service") ||
			!strings.Contains(outLinux, "rm -f "+unitPath) {
			t.Fatalf("expected owned Linux unit to be disabled and removed, got:\n%s", outLinux)
		}
		if _, err := os.Stat(unitPath); !os.IsNotExist(err) {
			t.Fatalf("expected owned Linux unit removed, stat err=%v", err)
		}
	}
}
