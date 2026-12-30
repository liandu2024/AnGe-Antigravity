package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise both real swap sequences in a temporary home. No network,
// system links, LaunchServices registration, signing identity or daemon.
func TestMacInstallSwapKeepsPreviousAppAndCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX recipe")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts/install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(script), `    chmod 755 "${STAGED_BIN}"`)
	end := strings.Index(string(script), "    LSREG=")
	if start < 0 || end <= start {
		t.Fatal("cannot find macOS installer section")
	}
	for _, installer := range []string{"make", "script"} {
		for _, step := range []string{"app", "cli", "success"} {
			t.Run(installer+"_"+step, func(t *testing.T) {
				home := t.TempDir()
				oldApp := filepath.Join(home, "Applications/AnGe-Gravity.app/Contents/MacOS/AnGe-Gravity")
				target := filepath.Join(home, ".local/bin/aggy")
				if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(oldApp, target); err != nil {
					t.Fatal(err)
				}
				for rel, body := range map[string]string{
					"Applications/AnGe-Gravity.app/Contents/MacOS/AnGe-Gravity": "old",
					"mock/uname":                "#!/bin/sh\necho Darwin\n",
					"mock/xattr":                "#!/bin/sh\nexit 0\n",
					"mock/codesign":             "#!/bin/sh\nexit 0\n",
					"scripts/codesign-macos.sh": "#!/bin/sh\nexit 0\n",
					"mock/mv": `#!/bin/sh
for arg in "$@"; do dest="$arg"; done
if [ ! -f "$HOME/injected" ] && { [ "$FAIL:$dest" = "app:$HOME/Applications/AnGe-Gravity.app" ] ||
   [ "$FAIL:$dest" = "cli:$HOME/.local/bin/aggy" ]; }; then
	: > "$HOME/injected"
	exit 77
fi
exec /bin/mv "$@"
`,
					"bin/aggy": `#!/bin/sh
# new
if [ "$1" = version ]; then echo "AnGe-Gravity (aggy) 1.8.0"; exit 0; fi
if [ "$1" = bundle-macos-app ]; then
	mkdir -p "$3/Contents/MacOS"
	cp "$0" "$3/Contents/MacOS/AnGe-Gravity"
	exit 0
fi
echo '{"installed":false,"running":false,"pid":0,"exit_code":4}'
`,
				} {
					path := filepath.Join(home, rel)
					if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(body), 0755); err != nil {
						t.Fatal(err)
					}
				}
				cmd := exec.Command("make", "-f", filepath.Join(root, "Makefile"), "-o", "build", "install-local")
				if installer == "script" {
					cmd = exec.Command("bash", "-c", `set -euo pipefail
OS_TYPE=darwin
INSTALL_DIR="$HOME/.local/bin"
BIN_NAME=aggy
STAGED_BIN="$HOME/bin/aggy"
if true; then
`+string(script[start:end])+"fi\n")
				}
				cmd.Dir = home
				cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Join(home, "mock") + ":/usr/bin:/bin", "AGY_CODESIGN_ID=TEST_ONLY", "FAIL=" + step}
				out, err := cmd.CombinedOutput()
				if (err == nil) != (step == "success") {
					t.Fatalf("err=%v output=%s", err, out)
				}
				if step != "success" {
					if _, err := os.Stat(filepath.Join(home, "injected")); err != nil {
						t.Fatalf("did not reach injected failure: %s", out)
					}
				}
				if link, err := os.Readlink(target); err != nil || link != oldApp {
					t.Errorf("CLI link = %q, err=%v", link, err)
				}
				b, err := os.ReadFile(oldApp)
				if err != nil || step != "success" && string(b) != "old" || step == "success" && !strings.Contains(string(b), "# new") {
					t.Fatalf("app content = %q err=%v", b, err)
				}
			})
		}
	}
}
