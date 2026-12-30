package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

func activateLinuxUnit(ctx context.Context, noStart bool, run func(context.Context, ...string) (string, error)) error {
	actions := [][]string{{"daemon-reload"}, {"enable", DefaultLinuxUnit}}
	if !noStart {
		// Ensure updated flags/binary take effect even if unit was already active.
		// Restart starts an inactive unit too. Using enable --now first would
		// start the new gateway twice on a fresh installation.
		actions = append(actions, []string{"restart", DefaultLinuxUnit})
	}
	for _, args := range actions {
		if out, err := run(ctx, args...); err != nil {
			return fmt.Errorf("systemctl --user %s failed: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(out))
		}
	}
	return nil
}

// LinuxUnitPath returns ~/.config/systemd/user/agy.service.
func LinuxUnitPath(homeDir string) string {
	return filepath.Join(homeDir, ".config", "systemd", "user", DefaultLinuxUnit)
}

func quoteSystemdArg(s string) string {
	// Escape backslashes, double quotes, and systemd specifiers (%) safely.
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`)
	escaped := r.Replace(s)
	if escaped == "" || strings.ContainsAny(escaped, " \t'\"\\$") {
		return `"` + escaped + `"`
	}
	return escaped
}

func escapeSystemdValue(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

// RenderLinuxUnit generates a systemd --user service unit for aggy.
func RenderLinuxUnit(cfg InstallConfig, homeDir string) (string, error) {
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return "", err
	}
	// Pass -log-file so in-process RotatingFileWriter enforces bounded rotation (40 MiB cap),
	// while keeping systemd StandardOutput=null and StandardError=append:service.boot.err
	// to eliminate unbounded append and duplicate writes.
	args, err := BuildServiceArgs(norm, true)
	if err != nil {
		return "", err
	}

	tokens := make([]string, 0, 1+len(args))
	tokens = append(tokens, quoteSystemdArg(norm.BinaryPath))
	for _, a := range args {
		tokens = append(tokens, quoteSystemdArg(a))
	}

	pathParts := []string{"/usr/local/bin", "/usr/bin", "/bin"}
	if strings.TrimSpace(homeDir) != "" {
		pathParts = append([]string{filepath.Join(homeDir, ".local", "bin")}, pathParts...)
	}

	unit := fmt.Sprintf(`[Unit]
Description=AnGe-Gravity (aggy) Gateway Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=%s
ExecStart=%s
Restart=always
RestartSec=5
Environment=%s
Environment="AGY_SERVICE_MANAGED=1"
StandardOutput=null
StandardError=append:%s

[Install]
WantedBy=default.target
`,
		escapeSystemdValue(norm.DataDir),
		strings.Join(tokens, " "),
		quoteSystemdArg("PATH="+strings.Join(pathParts, ":")),
		escapeSystemdValue(BootErrLogPath(norm.LogPath)),
	)

	return unit, nil
}

func extractSystemdExecBinary(unit string) string {
	for _, rawLine := range strings.Split(unit, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "ExecStart=") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(line, "ExecStart="))
		if strings.HasPrefix(val, `"`) {
			var sb strings.Builder
			escaped := false
			for i := 1; i < len(val); i++ {
				c := val[i]
				if escaped {
					sb.WriteByte(c)
					escaped = false
					continue
				}
				if c == '\\' {
					escaped = true
					continue
				}
				if c == '"' {
					return sb.String()
				}
				sb.WriteByte(c)
			}
		}
		if fields := strings.Fields(val); len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}
