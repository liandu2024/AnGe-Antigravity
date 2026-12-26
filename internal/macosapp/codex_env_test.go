package macosapp

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCodexLaunchEnvironmentOwnership(t *testing.T) {
	key := strings.Repeat("a", 64)
	owned := "ws://127.0.0.1:8080/internal/codex-daemon-rpc/" + key
	next := "ws://[::1]:8989/internal/codex-daemon-rpc/" + key
	foreign := "ws://127.0.0.1:8080/internal/codex-daemon-rpc/" + strings.Repeat("b", 64)
	for _, tc := range []struct {
		name, initialURL, initialFlag, replacedURL, replacedFlag, wantURL, wantFlag string
		legacy                                                                      bool
	}{
		{name: "both unset"},
		{name: "restore existing", initialURL: foreign, initialFlag: "0", wantURL: foreign, wantFlag: "0"},
		{name: "keep existing daemon", initialFlag: "1", wantFlag: "1"},
		{name: "foreign endpoint later", replacedURL: foreign, wantURL: foreign, wantFlag: "1"},
		{name: "foreign flag later", replacedFlag: "0", wantFlag: "0"},
		{name: "old gateway", initialURL: owned, initialFlag: "1", legacy: true},
		{name: "foreign gateway", initialURL: foreign, initialFlag: "1", wantURL: foreign, wantFlag: "1", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "codex_local_bridge.key"), []byte(key), 0600); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{bridgeURL: tc.initialURL, daemonFlag: tc.initialFlag}
			run := func(args ...string) (string, error) {
				switch args[0] {
				case "getenv":
					return env[args[1]], nil
				case "setenv":
					env[args[1]] = args[2]
				case "unsetenv":
					delete(env, args[1])
				default:
					t.Fatal("unexpected launchctl operation")
				}
				return "", nil
			}
			if !tc.legacy {
				for _, url := range []string{owned, owned, next} {
					if err := configureCodexBridge(dir, url, run); err != nil {
						t.Fatal(err)
					}
					if env[bridgeURL] != url || env[daemonFlag] != "1" {
						t.Fatal("bridge variables not set")
					}
				}
				fi, err := os.Stat(filepath.Join(dir, bridgeBackup))
				if err != nil || fi.Mode().Perm() != 0600 {
					t.Fatalf("invalid private backup: %v", err)
				}
			}
			if tc.replacedURL != "" {
				env[bridgeURL] = tc.replacedURL
			}
			if tc.replacedFlag != "" {
				env[daemonFlag] = tc.replacedFlag
			}
			for i := 0; i < 2; i++ {
				if err := configureCodexBridge(dir, "", run); err != nil {
					t.Fatal(err)
				}
				if env[bridgeURL] != tc.wantURL || env[daemonFlag] != tc.wantFlag {
					t.Fatal("failed to restore only owned values")
				}
			}
		})
	}
}

func TestCodexLaunchEnvironmentRestoresPartialSetFailure(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("a", 64)
	if err := os.WriteFile(filepath.Join(dir, "codex_local_bridge.key"), []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	url := "ws://[::1]:8080/internal/codex-daemon-rpc/" + key
	env := map[string]string{bridgeURL: "previous", daemonFlag: "0"}
	wantErr := errors.New("launchctl unavailable")
	err := configureCodexBridge(dir, url, func(args ...string) (string, error) {
		if args[0] == "getenv" {
			return env[args[1]], nil
		}
		if args[1] == daemonFlag {
			return "", wantErr
		}
		env[args[1]] = args[2]
		return "", nil
	})
	if !errors.Is(err, wantErr) || env[bridgeURL] != "previous" || env[daemonFlag] != "0" {
		t.Fatal("failed partial takeover must restore prior URL")
	}
}

func TestCodexLaunchEnvironmentShellCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Bash")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "scripts", "uninstall.sh"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	from := strings.Index(src, "restore_codex_bridge_environment() {")
	to := strings.Index(src, "# 2. 移除 aggy")
	if from < 0 || to <= from {
		t.Fatal("missing Codex environment cleanup")
	}
	for _, variant := range []string{"legacy", "restore", "foreign", "changed_flag", "no_key"} {
		t.Run(variant, func(t *testing.T) {
			dir := t.TempDir()
			key := strings.Repeat("b", 64)
			if variant != "no_key" {
				if err := os.WriteFile(filepath.Join(dir, "codex_local_bridge.key"), []byte(key), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if variant == "restore" {
				if err := os.WriteFile(filepath.Join(dir, bridgeBackup), []byte("0\nprevious URL (literal)\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			const pre = `set -eu
uname(){ printf 'Darwin'; }
msg(){ :; }
fake_flag=1
fake_url="ws://[::1]:8080/internal/codex-daemon-rpc/$KEY"
if [ "$VARIANT" = foreign ]; then fake_url="ws://localhost:8080/internal/codex-daemon-rpc/$KEY"; fi
if [ "$VARIANT" = changed_flag ]; then fake_flag=0; fi
initial_url="$fake_url"
launchctl(){
    case "$1:$2" in
      getenv:CODEX_APP_SERVER_WS_URL) printf '%s' "$fake_url" ;;
      getenv:CODEX_APP_SERVER_USE_LOCAL_DAEMON) printf '%s' "$fake_flag" ;;
      setenv:CODEX_APP_SERVER_WS_URL) fake_url="$3" ;;
      setenv:CODEX_APP_SERVER_USE_LOCAL_DAEMON) fake_flag="$3" ;;
      unsetenv:CODEX_APP_SERVER_WS_URL) fake_url="" ;;
      unsetenv:CODEX_APP_SERVER_USE_LOCAL_DAEMON) fake_flag="" ;;
      *) exit 99 ;;
    esac
}
`
			const post = `
case "$VARIANT" in
  legacy) [ -z "$fake_url" ] && [ -z "$fake_flag" ] ;;
  restore) [ "$fake_url" = 'previous URL (literal)' ] && [ "$fake_flag" = 0 ] ;;
  foreign|no_key) [ "$fake_url" = "$initial_url" ] && [ "$fake_flag" = 1 ] ;;
  changed_flag) [ -z "$fake_url" ] && [ "$fake_flag" = 0 ] ;;
esac
`
			cmd := exec.Command("/bin/bash", "-c", pre+src[from:to]+post)
			cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "CONF_DIR=" + dir, "KEY=" + key, "VARIANT=" + variant}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("isolated cleanup: %v %s", err, out)
			}
		})
	}
}
