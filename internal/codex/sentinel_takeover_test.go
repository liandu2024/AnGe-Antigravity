package codex

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSentinelUpgradeDrainingAndDesktopTakeover(t *testing.T) {
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	_ = os.MkdirAll(codexHome, 0700)
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	binPath := writeMockCodexBinary(t, filepath.Join(tmp, "bin"), true, true)

	var procMu sync.Mutex
	desktopAttached := false
	quitCalls := 0
	openCalls := 0

	svc := NewService(ServiceConfig{
		CodexBinPath:     binPath,
		CodexHome:        codexHome,
		HomeDir:          tmp,
		GOOS:             "darwin",
		SentinelInterval: 35 * time.Millisecond,
		LaunchctlRunner:  func(context.Context, bool) error { return nil },
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			procMu.Lock()
			attached := desktopAttached
			procMu.Unlock()
			if !attached {
				return []ProcessEntry{
					{PID: 700, PPID: 1, ElapsedSec: 120, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
					{PID: 705, PPID: 700, ElapsedSec: 119, Command: "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex app-server"},
				}, nil
			}
			return []ProcessEntry{
				{PID: 800, PPID: 1, ElapsedSec: 1, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 802, PPID: 800, ElapsedSec: 1, Command: binPath + " app-server proxy --sock " + ControlSocketPath(codexHome)},
			}, nil
		},
		DesktopQuitter: func(_ context.Context, _ string, mainPIDs []int) error {
			procMu.Lock()
			quitCalls += len(mainPIDs)
			procMu.Unlock()
			return nil
		},
		DesktopOpener: func(_ context.Context, _ string) error {
			procMu.Lock()
			openCalls++
			desktopAttached = true
			procMu.Unlock()
			return nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer svc.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for !svc.IsHealthy() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !svc.IsHealthy() {
		t.Fatal("service failed to become healthy")
	}

	// 1. Initially desktop is in standalone stdio mode -> TakeoverDesktop quits & relaunches into attached mode!
	pfBefore := svc.Preflight(ctx, "")
	if pfBefore.TakeoverState != TakeoverUnattachedStdio {
		t.Fatalf("expected initial unattached_stdio, got %+v", pfBefore)
	}
	pfAfter, err := svc.TakeoverDesktop(ctx)
	if err != nil {
		t.Fatalf("TakeoverDesktop: %v", err)
	}
	if quitCalls != 1 || openCalls != 1 || pfAfter.TakeoverState != TakeoverAttached {
		t.Fatalf("expected graceful quit+relaunch -> attached, quit=%d open=%d pf=%+v", quitCalls, openCalls, pfAfter)
	}

	// 2. Simulate an active turn, then touch binary ModTime (Sparkle auto-update) -> must mark drainingForUpgrade=true!
	svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
		"threadId": "thr_drain",
		"turn":     map[string]any{"id": "turn_drain_1", "status": "inProgress"},
	}))
	future := time.Now().Add(10 * time.Minute)
	_ = os.Chtimes(binPath, future, future)

	deadline = time.Now().Add(1 * time.Second)
	for !svc.Status(nil).DrainingForUpgrade && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !svc.Status(nil).DrainingForUpgrade {
		t.Fatal("expected DrainingForUpgrade=true when binary ModTime changes during an active turn")
	}

	// Complete the active turn -> DrainingForUpgrade clears and rolling reconnect restores healthy connection!
	svc.State().HandleNotification("turn/completed", mustJSON(map[string]any{
		"threadId": "thr_drain",
		"turn":     map[string]any{"id": "turn_drain_1", "status": "completed"},
	}))
	deadline = time.Now().Add(3 * time.Second)
	for (svc.Status(nil).DrainingForUpgrade || !svc.IsHealthy()) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if svc.Status(nil).DrainingForUpgrade || !svc.IsHealthy() {
		t.Fatalf("expected rolling reconnect completed and healthy, status=%+v", svc.Status(nil))
	}
}
