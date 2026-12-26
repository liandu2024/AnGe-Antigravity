package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func startMockDaemonUnixWSServer(t *testing.T) (realSock string, dialer func(context.Context, string) (net.Conn, error), cleanup func()) {
	t.Helper()
	sockDir, err := os.MkdirTemp("/tmp", "cxtp-")
	if err != nil {
		t.Fatalf("MkdirTemp /tmp: %v", err)
	}
	realSock = filepath.Join(sockDir, "d.sock")

	var ln net.Listener
	ln, err = net.Listen("unix", realSock)
	if err != nil {
		if !errors.Is(err, syscall.EPERM) {
			os.RemoveAll(sockDir)
			t.Fatalf("net.Listen unix %s: %v", realSock, err)
		}
		if wErr := os.WriteFile(realSock, []byte("sandbox-unix-sock"), 0600); wErr != nil {
			os.RemoveAll(sockDir)
			t.Fatalf("write sandbox realSock: %v", wErr)
		}
		memLn := newMemUnixListener(realSock)
		ln = memLn
		dialer = func(dCtx context.Context, _ string) (net.Conn, error) {
			return memLn.Dial(dCtx)
		}
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		ws, uErr := upgrader.Upgrade(w, r, nil)
		if uErr != nil {
			return
		}
		defer ws.Close()

		var wMu sync.Mutex
		sendFrame := func(v any) {
			b, _ := json.Marshal(v)
			wMu.Lock()
			_ = ws.WriteMessage(websocket.TextMessage, b)
			wMu.Unlock()
		}

		for {
			_, raw, rErr := ws.ReadMessage()
			if rErr != nil {
				return
			}
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if json.Unmarshal(raw, &msg) != nil {
				continue
			}
			switch msg.Method {
			case "initialize":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"userAgent": "codex-cli/0.179.0"},
				})
			case "initialized":
			case "account/read":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"account":            map[string]any{"type": "chatgpt", "email": "dev@example.com", "planType": "pro"},
						"requiresOpenaiAuth": false,
					},
				})
			case "account/rateLimits/read":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"rateLimits": map[string]any{
							"primary": map[string]any{"usedPercent": 10, "windowDurationMins": 300},
						},
					},
				})
			case "thread/loaded/list":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"data": []string{}},
				})
			case "thread/list":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"data": []any{}, "nextCursor": ""},
				})
			}
		}
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()

	cleanup = func() {
		_ = srv.Close()
		_ = ln.Close()
		_ = os.RemoveAll(sockDir)
	}
	return realSock, dialer, cleanup
}

func TestTakeoverParity_ManagedVsCLIVersionNoRestartLoop(t *testing.T) {
	t.Run("managedCodexVersion_matches_appServerVersion_zero_restarts", func(t *testing.T) {
		realSock, dialer, cleanup := startMockDaemonUnixWSServer(t)
		defer cleanup()

		tmp := t.TempDir()
		codexHome := filepath.Join(tmp, ".codex")
		ctrlDir := ControlDirPath(codexHome)
		if err := os.MkdirAll(ctrlDir, 0700); err != nil {
			t.Fatalf("mkdir ctrlDir: %v", err)
		}
		_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
		ctrlSock := ControlSocketPath(codexHome)
		if err := os.Symlink(realSock, ctrlSock); err != nil {
			t.Fatalf("symlink sock: %v", err)
		}

		restartLog := filepath.Join(tmp, "restarts.log")
		binPath := filepath.Join(tmp, "mock-codex")
		script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "codex-cli 0.180.0-alpha.5.1"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "--help" ]; then
  printf "Commands:\n  daemon\n  proxy\n"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "version" ]; then
  printf '{"status":"running","backend":"pid","managedCodexVersion":"0.179.0","socketPath":%q,"cliVersion":"0.180.0-alpha.5.1","appServerVersion":"0.179.0"}\n'
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "restart" ]; then
  echo "restart" >> %q
  exit 0
fi
exit 1
`, ctrlSock, restartLog)
		if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
			t.Fatalf("write mock codex: %v", err)
		}

		svc := NewService(ServiceConfig{
			CodexBinPath:     binPath,
			CodexHome:        codexHome,
			HomeDir:          tmp,
			GOOS:             "darwin",
			LaunchctlRunner:  func(context.Context, bool) error { return nil },
			ProcessLister:    func(context.Context) ([]ProcessEntry, error) { return nil, nil },
			UnixSocketDialer: dialer,
		})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := svc.Start(ctx); err != nil {
			t.Fatalf("svc.Start: %v", err)
		}
		defer svc.Stop()

		deadline := time.Now().Add(4 * time.Second)
		for (!svc.IsHealthy() || !svc.State().IsActivityCalibrated()) && time.Now().Before(deadline) {
			time.Sleep(15 * time.Millisecond)
		}
		if !svc.IsHealthy() {
			t.Fatalf("expected healthy service, got %+v", svc.Status(ctx))
		}
		// Give connectAndServeOnce & ensureDaemonReady ample time to prove zero background restarts occur.
		time.Sleep(250 * time.Millisecond)

		if raw, err := os.ReadFile(restartLog); err == nil && strings.TrimSpace(string(raw)) != "" {
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			t.Fatalf("expected 0 daemon restarts when managedCodexVersion == appServerVersion (0.179.0) despite outer cliVersion 0.180.0-alpha.5.1, got %d restarts", len(lines))
		}
	})

	t.Run("managedCodexVersion_mismatch_restarts_once_and_breaks_loop_if_unchanged", func(t *testing.T) {
		realSock, dialer, cleanup := startMockDaemonUnixWSServer(t)
		defer cleanup()

		tmp := t.TempDir()
		codexHome := filepath.Join(tmp, ".codex")
		ctrlDir := ControlDirPath(codexHome)
		if err := os.MkdirAll(ctrlDir, 0700); err != nil {
			t.Fatalf("mkdir ctrlDir: %v", err)
		}
		_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
		ctrlSock := ControlSocketPath(codexHome)
		if err := os.Symlink(realSock, ctrlSock); err != nil {
			t.Fatalf("symlink sock: %v", err)
		}

		restartLog := filepath.Join(tmp, "restarts_mismatch.log")
		binPath := filepath.Join(tmp, "mock-codex-mismatch")
		// Simulate managedCodexVersion=0.180.0 while resident appServerVersion stays 0.179.0 even after restart.
		script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "codex-cli 0.180.0"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "--help" ]; then
  printf "Commands:\n  daemon\n  proxy\n"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "version" ]; then
  printf '{"status":"running","backend":"pid","managedCodexVersion":"0.180.0","socketPath":%q,"cliVersion":"0.180.0","appServerVersion":"0.179.0"}\n'
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "restart" ]; then
  echo "restart" >> %q
  exit 0
fi
exit 1
`, ctrlSock, restartLog)
		if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
			t.Fatalf("write mock codex: %v", err)
		}

		svc := NewService(ServiceConfig{
			CodexBinPath:     binPath,
			CodexHome:        codexHome,
			HomeDir:          tmp,
			GOOS:             "darwin",
			LaunchctlRunner:  func(context.Context, bool) error { return nil },
			ProcessLister:    func(context.Context) ([]ProcessEntry, error) { return nil, nil },
			UnixSocketDialer: dialer,
		})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := svc.Start(ctx); err != nil {
			t.Fatalf("svc.Start: %v", err)
		}
		defer svc.Stop()

		deadline := time.Now().Add(4 * time.Second)
		for {
			raw, _ := os.ReadFile(restartLog)
			if strings.TrimSpace(string(raw)) != "" && svc.IsHealthy() {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for single alignment restart and healthy state")
			}
			time.Sleep(20 * time.Millisecond)
		}
		// Trigger a reconnect to assert neither ensureDaemonReady nor connectAndServeOnce restarts a 2nd time.
		svc.triggerReconnect(false)
		time.Sleep(400 * time.Millisecond)

		raw, err := os.ReadFile(restartLog)
		if err != nil {
			t.Fatalf("read restartLog: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) != 1 {
			t.Fatalf("expected exactly 1 alignment restart (anti-loop guard must stop further restarts when appServerVersion stays unchanged), got %d", len(lines))
		}
		if !svc.IsHealthy() {
			t.Fatalf("expected service to stay healthy after single alignment attempt")
		}
	})
}

func TestTakeoverParity_SpotAppStdioChildIgnored(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	ctrlDir := ControlDirPath(codexHome)
	if err := os.MkdirAll(ctrlDir, 0700); err != nil {
		t.Fatalf("mkdir ctrlDir: %v", err)
	}
	if err := os.WriteFile(ControlSocketPath(codexHome), []byte("sock"), 0600); err != nil {
		t.Fatalf("write sock: %v", err)
	}

	now := time.Now()
	// 1. Spot.app helper inside ChatGPT.app spawning private `codex app-server --listen stdio://` MUST be ignored -> TakeoverAttached
	stateWithSpot := detectDesktopTakeoverState(ctx, PreflightOptions{
		ChatGPTAppPath: "/Applications/ChatGPT.app",
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 500, PPID: 1, ElapsedSec: 2, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 505, PPID: 500, ElapsedSec: 1, Command: "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex app-server proxy --sock " + ControlSocketPath(codexHome)},
				{PID: 510, PPID: 500, ElapsedSec: 2, Command: "/Applications/ChatGPT.app/Contents/Resources/Spot.app/Contents/MacOS/Spot"},
				{PID: 520, PPID: 510, ElapsedSec: 2, Command: "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex app-server --listen stdio://"},
			}, nil
		},
	}, codexHome, now)
	if stateWithSpot != TakeoverAttached {
		t.Fatalf("Spot.app stdio child must NOT pollute takeover state: got %q, want %q", stateWithSpot, TakeoverAttached)
	}

	// 2. Main ChatGPT.app -> Aperitif NodeService -> `codex app-server --listen stdio://` MUST still be detected as TakeoverUnattachedStdio
	stateWithAperitif := detectDesktopTakeoverState(ctx, PreflightOptions{
		ChatGPTAppPath: "/Applications/ChatGPT.app",
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 500, PPID: 1, ElapsedSec: 100, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 530, PPID: 500, ElapsedSec: 99, Command: "/Applications/ChatGPT.app/Contents/Frameworks/Aperitif.framework/Versions/A/Resources/NodeService"},
				{PID: 540, PPID: 530, ElapsedSec: 98, Command: "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex app-server --listen stdio://"},
			}, nil
		},
	}, codexHome, now)
	if stateWithAperitif != TakeoverUnattachedStdio {
		t.Fatalf("Aperitif stdio child must still report unattached_stdio: got %q, want %q", stateWithAperitif, TakeoverUnattachedStdio)
	}
}

func TestTakeoverParity_TakeoverWakesReconnectBackoffAndWaitsHealthy(t *testing.T) {
	realSock, baseDialer, cleanup := startMockDaemonUnixWSServer(t)
	defer cleanup()

	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	ctrlDir := ControlDirPath(codexHome)
	if err := os.MkdirAll(ctrlDir, 0700); err != nil {
		t.Fatalf("mkdir ctrlDir: %v", err)
	}
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	ctrlSock := ControlSocketPath(codexHome)
	if err := os.Symlink(realSock, ctrlSock); err != nil {
		t.Fatalf("symlink sock: %v", err)
	}

	binPath := filepath.Join(tmp, "mock-codex-wake")
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "codex-cli 0.179.0"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "--help" ]; then
  printf "Commands:\n  daemon\n  proxy\n"
  exit 0
fi
if [ "$1" = "app-server" ] && [ "$2" = "daemon" ] && [ "$3" = "version" ]; then
  printf '{"status":"running","backend":"pid","managedCodexVersion":"0.179.0","socketPath":%q,"cliVersion":"0.179.0","appServerVersion":"0.179.0"}\n'
  exit 0
fi
exit 0
`, ctrlSock)
	if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
		t.Fatalf("write mock codex: %v", err)
	}

	var allowDial atomic.Bool
	var dialAttempts atomic.Int32
	gatedDialer := func(dCtx context.Context, sockPath string) (net.Conn, error) {
		dialAttempts.Add(1)
		if !allowDial.Load() {
			return nil, errors.New("simulated transient socket offline")
		}
		if baseDialer != nil {
			return baseDialer(dCtx, sockPath)
		}
		var d net.Dialer
		return d.DialContext(dCtx, "unix", realSock)
	}

	var attachedAfterRelaunch atomic.Bool
	svc := NewService(ServiceConfig{
		CodexBinPath:     binPath,
		CodexHome:        codexHome,
		HomeDir:          tmp,
		GOOS:             "darwin",
		LaunchctlRunner:  func(context.Context, bool) error { return nil },
		UnixSocketDialer: gatedDialer,
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			if attachedAfterRelaunch.Load() {
				return []ProcessEntry{
					{PID: 700, PPID: 1, ElapsedSec: 1, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
					{PID: 701, PPID: 700, ElapsedSec: 1, Command: binPath + " app-server proxy --sock " + ctrlSock},
				}, nil
			}
			return []ProcessEntry{
				{PID: 600, PPID: 1, ElapsedSec: 120, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 601, PPID: 600, ElapsedSec: 118, Command: binPath + " app-server --listen stdio://"},
			}, nil
		},
		DesktopQuitter: func(context.Context, string, []int) error {
			return nil
		},
		DesktopOpener: func(context.Context, string) error {
			attachedAfterRelaunch.Store(true)
			allowDial.Store(true)
			return nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	// Wait until supervisor has failed >= 3 dial attempts so it is parked inside a >=600ms-1200ms backoff timer.
	deadline := time.Now().Add(3 * time.Second)
	for dialAttempts.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if svc.IsHealthy() {
		t.Fatal("expected service unhealthy while dialer is gated off")
	}

	res, err := svc.TakeoverDesktop(ctx)
	if err != nil {
		t.Fatalf("TakeoverDesktop error: %v", err)
	}
	if !svc.IsHealthy() {
		t.Fatalf("TakeoverDesktop returned before shared RPC connection became healthy! status=%+v", svc.Status(ctx))
	}
	if res.TakeoverState != TakeoverAttached {
		t.Fatalf("TakeoverDesktop result TakeoverState = %q, want %q", res.TakeoverState, TakeoverAttached)
	}
}

func TestTakeoverParity_QuitChatGPTAppFastFallbackOnAppleScriptError(t *testing.T) {
	var sigTermSent atomic.Bool
	svc := NewService(ServiceConfig{
		GOOS:             "darwin",
		QuitGraceTimeout: 4 * time.Second,
		QuitPollInterval: 25 * time.Millisecond,
		QuitPostTermWait: 300 * time.Millisecond,
		ProcessVerifier:  func(context.Context, ProcessEntry, string) error { return nil },
		AppleScriptQuitter: func(context.Context, string) error {
			return errors.New("Not authorized to send Apple events to ChatGPT (-1743)")
		},
		ProcessSignaler: func(pid int, sig syscall.Signal) error {
			if pid == 880 && sig == syscall.SIGTERM {
				sigTermSent.Store(true)
			}
			return nil
		},
	})

	lister := func(context.Context) ([]ProcessEntry, error) {
		if sigTermSent.Load() {
			return nil, nil
		}
		return []ProcessEntry{
			{PID: 880, PPID: 1, ElapsedSec: 50, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
		}, nil
	}
	procs, _ := lister(context.Background())
	targets, order := findChatGPTMainTargets(procs, "/Applications/ChatGPT.app")

	start := time.Now()
	if err := svc.defaultQuitChatGPTApp(context.Background(), lister, "/Applications/ChatGPT.app", targets, order); err != nil {
		t.Fatalf("defaultQuitChatGPTApp failed: %v", err)
	}
	elapsed := time.Since(start)
	if !sigTermSent.Load() {
		t.Fatal("expected SIGTERM fallback when AppleScript quit errors")
	}
	if elapsed > 1200*time.Millisecond {
		t.Fatalf("expected shortened grace wait (<=300ms) when osascript errors, took %v", elapsed)
	}
}
