package codex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDisableAutoRestartDaemonSkipsVersionAlignmentAndForceRestart(t *testing.T) {
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	if err := os.MkdirAll(filepath.Join(codexHome, "app-server-control"), 0700); err != nil {
		t.Fatalf("mkdir control dir: %v", err)
	}
	restartLog := filepath.Join(tmp, "daemon_restarts.log")
	binPath := filepath.Join(tmp, "mock-codex")
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "codex-cli 0.180.0-alpha.5.1"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "version" ]; then
  printf '{"status":"running","backend":"pid","managedCodexVersion":"0.179.0","cliVersion":"0.179.0","appServerVersion":"0.179.0"}\n'
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "restart" ]; then
  echo "restart" >> %q
  exit 0
fi
exit 1
`, restartLog)
	if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
		t.Fatalf("write mock script: %v", err)
	}

	svc := NewService(ServiceConfig{
		CodexBinPath:             binPath,
		HomeDir:                  tmp,
		CodexHome:                codexHome,
		GOOS:                     "darwin",
		DisableAutoRestartDaemon: true,
	})
	defer svc.Stop()

	info := daemonVersionInfo{
		Running:             true,
		ManagedCodexVersion: "0.179.0",
		CLIVersion:          "0.179.0",
		AppServerVersion:    "0.179.0",
	}
	if svc.shouldAutoAlignDaemon("codex-cli 0.180.0-alpha.5.1", info) {
		t.Fatal("shouldAutoAlignDaemon returned true when DisableAutoRestartDaemon is enabled")
	}

	if _, _, _, _, err := svc.ensureDaemonReadyWithInfo(context.Background(), true); err != nil {
		t.Fatalf("ensureDaemonReadyWithInfo failed: %v", err)
	}
	if raw, err := os.ReadFile(restartLog); err == nil && len(raw) > 0 {
		t.Fatalf("expected 0 daemon restarts when DisableAutoRestartDaemon is enabled, got: %q", string(raw))
	}
}
