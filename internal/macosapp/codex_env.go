package macosapp

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	daemonFlag   = "CODEX_APP_SERVER_USE_LOCAL_DAEMON"
	bridgeURL    = "CODEX_APP_SERVER_WS_URL"
	bridgeBackup = "codex_launchctl.previous"
)

var (
	bridgeURLPattern = regexp.MustCompile(`^ws://(127\.0\.0\.1|\[::1\]):[0-9]{1,5}/internal/codex-daemon-rpc/([0-9a-f]{64})$`)
	bridgeEnvMu      sync.Mutex
)

// ConfigureCodexBridge takes over the two launchd variables, or restores the
// previous values for an empty URL. Never emit launchctl values in errors.
func ConfigureCodexBridge(ctx context.Context, dataDir, url string) error {
	bridgeEnvMu.Lock()
	defer bridgeEnvMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return configureCodexBridge(dataDir, url, func(args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "/bin/launchctl", args...).Output()
		var exit *exec.ExitError
		if args[0] == "getenv" && errors.As(err, &exit) && exit.ExitCode() == 1 && len(out) == 0 && len(exit.Stderr) == 0 {
			return "", nil // unset
		}
		return strings.TrimSuffix(string(out), "\n"), err
	})
}

func configureCodexBridge(dir, target string, run func(...string) (string, error)) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("missing data directory for Codex launch environment")
	}
	keyPath := filepath.Join(dir, "codex_local_bridge.key")
	fi, err := os.Lstat(keyPath)
	if os.IsNotExist(err) && target == "" {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 128 {
		return errors.New("invalid Codex bridge key file")
	}
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	key := strings.ToLower(strings.TrimSpace(string(raw)))
	if _, err := hex.DecodeString(key); len(key) != 64 || err != nil {
		return errors.New("invalid Codex bridge key")
	}
	owned := func(url string) bool {
		m := bridgeURLPattern.FindStringSubmatch(url)
		return len(m) == 3 && m[2] == key
	}
	if target != "" && !owned(target) {
		return errors.New("Codex bridge URL does not match this installation")
	}
	current, err := run("getenv", bridgeURL)
	if err != nil {
		return err
	}
	if target == "" && !owned(current) {
		return nil
	}
	flag, err := run("getenv", daemonFlag)
	if err != nil {
		return err
	}
	write := func(name, value string) error {
		var err error
		if value == "" {
			_, err = run("unsetenv", name)
		} else {
			_, err = run("setenv", name, value)
		}
		return err
	}
	backup := filepath.Join(dir, bridgeBackup)
	if target != "" {
		// Keep the original values across gateway restarts and port changes.
		// Two literal lines, shared with scripts/uninstall.sh. Never source it.
		if !owned(current) {
			if strings.ContainsAny(flag+current, "\r\n") {
				return errors.New("unexpected multiline Codex launch environment")
			}
			f, err := os.CreateTemp(dir, ".codex-env-*")
			if err != nil {
				return err
			}
			defer os.Remove(f.Name())
			_, err = fmt.Fprintf(f, "%s\n%s\n", flag, current)
			if err = errors.Join(err, f.Close()); err != nil {
				return err
			}
			if err = os.Rename(f.Name(), backup); err != nil {
				return err
			}
		}
		if current != target {
			if err = write(bridgeURL, target); err != nil {
				return err
			}
		}
		if flag != "1" {
			if err = write(daemonFlag, "1"); err != nil {
				if now, getErr := run("getenv", bridgeURL); getErr == nil && now == target && current != target {
					return errors.Join(err, write(bridgeURL, current))
				}
				return err
			}
		}
		return nil
	}

	// Previous releases set both variables but left no backup. The matching
	// secret in the local URL proves ownership even for those installations.
	var oldFlag, oldURL string
	if fi, err := os.Lstat(backup); err == nil {
		if !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
			return errors.New("invalid Codex environment backup")
		}
		data, err := os.ReadFile(backup)
		if err != nil {
			return err
		}
		lines := strings.Split(string(data), "\n")
		if len(lines) != 3 || lines[2] != "" {
			return errors.New("invalid Codex environment backup")
		}
		oldFlag, oldURL = lines[0], lines[1]
	} else if !os.IsNotExist(err) {
		return err
	}
	if flag == "1" && oldFlag != flag {
		if err = write(daemonFlag, oldFlag); err != nil {
			return err
		}
	}
	// Keep the URL until the flag is restored so a failed cleanup is retryable.
	if now, err := run("getenv", bridgeURL); err != nil || now != current {
		return err
	}
	if err = write(bridgeURL, oldURL); err != nil {
		return err
	}
	if err = os.Remove(backup); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
