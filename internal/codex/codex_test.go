package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/auth"
)

// TestMockCodexHelper runs the mock app-server RPC subprocess. Fast CLI
// probes are handled by the shell wrapper in writeMockCodexBinary.
func TestMockCodexHelper(t *testing.T) {
	if os.Getenv("GO_WANT_MOCK_CODEX") != "1" {
		return
	}

	var args []string
	for i, a := range os.Args {
		if a == "--" {
			args = os.Args[i+1:]
			break
		}
	}

	loggedIn := os.Getenv("MOCK_CODEX_LOGGED_IN") == "1"
	codexHome := os.Getenv("CODEX_HOME")
	rpcLog := ""
	if codexHome != "" {
		rpcLog = filepath.Join(codexHome, "rpc_log.jsonl")
	}

	appendLog := func(raw []byte) {
		if rpcLog == "" {
			return
		}
		f, err := os.OpenFile(rpcLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return
		}
		_, _ = f.Write(append(raw, '\n'))
		_ = f.Close()
	}

	send := func(v any) {
		b, _ := json.Marshal(v)
		_, _ = os.Stdout.Write(append(b, '\n'))
	}

	if len(args) >= 1 && args[0] == "app-server" {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 64*1024), 4<<20)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			appendLog([]byte(line))

			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if json.Unmarshal([]byte(line), &msg) != nil {
				continue
			}

			// Response from gateway to our server-initiated approval request
			if len(msg.ID) > 0 && msg.Method == "" {
				if strings.TrimSpace(string(msg.ID)) == "9001" {
					send(map[string]any{
						"jsonrpc": "2.0",
						"method":  "item/completed",
						"params": map[string]any{
							"threadId": "thr_1",
							"turnId":   "turn_1",
							"item": map[string]any{
								"id":       "item_cmd_1",
								"type":     "commandExecution",
								"command":  "rm -rf ./build && go test ./...",
								"status":   "completed",
								"exitCode": 0,
							},
						},
					})
				}
				continue
			}

			var params map[string]any
			_ = json.Unmarshal(msg.Params, &params)
			strParam := func(k, def string) string {
				if v, ok := params[k].(string); ok && v != "" {
					return v
				}
				return def
			}

			switch msg.Method {
			case "initialize":
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"userAgent": "codex-cli/0.179.0"},
				})
			case "initialized":
				// notification
			case "account/read":
				var acc any
				if loggedIn {
					acc = map[string]any{"type": "chatgpt", "email": "dev@example.com", "planType": "prolite"}
				}
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"account":            acc,
						"requiresOpenaiAuth": !loggedIn,
					},
				})
			case "account/rateLimits/read":
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"rateLimits": map[string]any{
							"primary": map[string]any{"usedPercent": 18, "windowDurationMins": 300},
						},
					},
				})
			case "model/list":
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"data": []map[string]any{
							{
								"id":                     "gpt-5.4",
								"model":                  "gpt-5.4",
								"displayName":            "GPT-5.4",
								"defaultReasoningEffort": "high",
								"isDefault":              true,
							},
						},
					},
				})
			case "thread/loaded/list":
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"data": []string{"thr_desktop_live"}},
				})
			case "thread/resume":
				tid := strParam("threadId", "thr_desktop_live")
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{"id": tid, "name": "Desktop Live Task", "cwd": "/tmp/proj"},
					},
				})
			case "thread/list":
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"data": []map[string]any{
							{"id": "thr_desktop_live", "name": "Desktop Live Task", "cwd": "/tmp/proj"},
						},
						"nextCursor": "",
					},
				})
			case "thread/start":
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":    "thr_1",
							"name":  "Wave 1 Task",
							"cwd":   strParam("cwd", "/tmp/proj"),
							"model": strParam("model", "gpt-5.4"),
						},
					},
				})
			case "thread/read":
				tid := strParam("threadId", "thr_1")
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":     tid,
							"name":   "Wave 1 Task",
							"status": "idle",
							"cwd":    "/tmp/proj",
							"turns": []map[string]any{
								{
									"id":     "turn_hist_0",
									"status": "completed",
									"items": []map[string]any{
										{"id": "msg_0", "type": "agentMessage", "text": "Historical reply."},
									},
								},
							},
						},
					},
				})
			case "turn/start":
				tid := strParam("threadId", "thr_1")
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"turn": map[string]any{"id": "turn_1", "status": "inProgress"}},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "turn/started",
					"params":  map[string]any{"threadId": tid, "turn": map[string]any{"id": "turn_1", "status": "inProgress"}},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "item/agentMessage/delta",
					"params":  map[string]any{"threadId": tid, "turnId": "turn_1", "itemId": "msg_live_1", "delta": "Hello from "},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "item/agentMessage/delta",
					"params":  map[string]any{"threadId": tid, "turnId": "turn_1", "itemId": "msg_live_1", "delta": "live Codex turn!"},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "item/commandExecution/outputDelta",
					"params": map[string]any{
						"threadId": tid,
						"turnId":   "turn_1",
						"itemId":   "item_cmd_1",
						"delta":    "HEAD_MARKER_" + strings.Repeat("A", 70*1024),
					},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "item/commandExecution/outputDelta",
					"params": map[string]any{
						"threadId": tid,
						"turnId":   "turn_1",
						"itemId":   "item_cmd_1",
						"delta":    strings.Repeat("B", 270*1024) + "_TAIL_MARKER",
					},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      9001,
					"method":  "item/commandExecution/requestApproval",
					"params": map[string]any{
						"threadId":    tid,
						"turnId":      "turn_1",
						"itemId":      "item_cmd_1",
						"command":     "rm -rf ./build && go test ./...",
						"cwd":         "/tmp/proj",
						"reason":      "Clean build artifacts",
						"startedAtMs": 1700000001000,
					},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"id":      9002,
					"method":  "item/fileChange/requestApproval",
					"params": map[string]any{
						"threadId":    tid,
						"turnId":      "turn_1",
						"itemId":      "item_patch_2",
						"grantRoot":   "/tmp/proj/.env.production",
						"reason":      "Write env file",
						"startedAtMs": 1700000002000,
					},
				})
			case "turn/steer":
				tid := strParam("threadId", "thr_1")
				send(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "serverRequest/resolved",
					"params":  map[string]any{"requestId": 9002, "threadId": tid},
				})
				send(map[string]any{
					"jsonrpc": "2.0",
					"method":  "turn/completed",
					"params":  map[string]any{"threadId": tid, "turn": map[string]any{"id": "turn_1", "status": "completed"}},
				})
			case "thread/archive", "thread/name/set", "turn/interrupt":
				send(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			}
		}
		os.Exit(0)
	}
	os.Exit(0)
}

func writeMockCodexBinary(t *testing.T, dir string, supportDaemon bool, loggedIn bool) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir mock dir: %v", err)
	}
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	binPath := filepath.Join(dir, "mock-codex")
	sd := "0"
	if supportDaemon {
		sd = "1"
	}
	li := "0"
	if loggedIn {
		li = "1"
	}
	// Avoid starting a race-instrumented Go process for every short CLI probe.
	// Keep the full RPC server instrumented and remove only its exit sleep.
	wrapper := fmt.Sprintf(`#!/bin/sh
set -e
if [ "$#" = 1 ] && [ "$1" = --version ]; then
    echo 'codex-cli 0.179.0'
    exit 0
fi
case "$1 $2" in
    'app-server --help')
        if [ %s = 1 ]; then
            printf 'Usage: codex app-server [OPTIONS] <COMMAND>\nCommands:\n  daemon\n  proxy\n'
        else
            echo 'Usage: codex app-server [OPTIONS]'
        fi
        exit 0 ;;
    'app-server daemon')
        ctrl="$CODEX_HOME/app-server-control"
        sock="$ctrl/app-server-control.sock"
        case "$3" in
            version)
                if [ -n "$CODEX_HOME" ] && [ -e "$sock" ]; then
                    echo 'codex-cli 0.179.0'
                    exit 0
                fi
                echo 'daemon not running'
                exit 1 ;;
            start|restart)
                if [ -n "$CODEX_HOME" ]; then
                    umask 077
                    mkdir -p "$ctrl"
                    echo "mock-sock-$$" > "$sock"
                fi
                echo 'daemon started'
                exit 0 ;;
        esac ;;
esac
export GORACE="$GORACE atexit_sleep_ms=0"
export GO_WANT_MOCK_CODEX=1
export MOCK_CODEX_LOGGED_IN=%s
exec %q -test.run=^TestMockCodexHelper$ -- "$@"
`,
		sd, li, testExe)
	if err := os.WriteFile(binPath, []byte(wrapper), 0755); err != nil {
		t.Fatalf("write mock codex wrapper: %v", err)
	}
	return binPath
}

func TestPreflight_BlockersAndThreeTakeoverStates(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	if err := os.MkdirAll(codexHome, 0700); err != nil {
		t.Fatalf("mkdir codexHome: %v", err)
	}

	// 1. Binary not found -> CanEnable=false, CHATGPT_APP_NOT_FOUND
	resMissing := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: filepath.Join(tmp, "nonexistent-codex"),
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
	})
	if resMissing.CanEnable || resMissing.ReasonCode != ReasonChatGPTAppNotFound {
		t.Fatalf("expected CHATGPT_APP_NOT_FOUND blocker, got %+v", resMissing)
	}

	// 2. Old CLI without daemon/proxy -> CanEnable=false, DAEMON_UNSUPPORTED
	oldBin := writeMockCodexBinary(t, filepath.Join(tmp, "old"), false, true)
	resOld := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: oldBin,
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
	})
	if resOld.CanEnable || resOld.ReasonCode != ReasonDaemonUnsupported {
		t.Fatalf("expected DAEMON_UNSUPPORTED blocker, got %+v", resOld)
	}

	// 3. Supported CLI, but missing auth.json / logged out -> CanEnable=false, AUTH_LOGGED_OUT
	loggedOutBin := writeMockCodexBinary(t, filepath.Join(tmp, "loggedout"), true, false)
	resNoAuth := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: loggedOutBin,
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
	})
	if resNoAuth.CanEnable || resNoAuth.ReasonCode != ReasonAuthLoggedOut {
		t.Fatalf("expected AUTH_LOGGED_OUT when auth.json absent, got %+v", resNoAuth)
	}

	authFile := filepath.Join(codexHome, "auth.json")
	_ = os.WriteFile(authFile, []byte(`{"auth_mode":"chatgpt"}`), 0600)
	resLoggedOutAccount := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: loggedOutBin,
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
	})
	if resLoggedOutAccount.CanEnable || resLoggedOutAccount.ReasonCode != ReasonAuthLoggedOut {
		t.Fatalf("expected AUTH_LOGGED_OUT when account/read returns null, got %+v", resLoggedOutAccount)
	}

	// 4. Logged-in + ChatGPT.app closed -> CanEnable=true, state="ready", takeoverState="app_closed"
	goodBin := writeMockCodexBinary(t, filepath.Join(tmp, "good"), true, true)
	resClosed := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: goodBin,
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 101, PPID: 1, ElapsedSec: 500, Command: "/sbin/launchd"},
			}, nil
		},
	})
	if !resClosed.CanEnable || resClosed.State != "ready" || resClosed.TakeoverState != TakeoverAppClosed || resClosed.PlanType != "prolite" {
		t.Fatalf("expected ready/app_closed preflight, got %+v", resClosed)
	}

	// 5. Logged-in + ChatGPT.app running with private stdio app-server child -> needs_takeover / unattached_stdio
	ctrlDir := ControlDirPath(codexHome)
	_ = os.MkdirAll(ctrlDir, 0700)
	_ = os.WriteFile(ControlSocketPath(codexHome), []byte("sock"), 0600)

	resStdio := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: goodBin,
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 500, PPID: 1, ElapsedSec: 300, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 512, PPID: 500, ElapsedSec: 298, Command: "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex app-server"},
			}, nil
		},
	})
	if !resStdio.CanEnable || resStdio.State != "needs_takeover" || resStdio.TakeoverState != TakeoverUnattachedStdio {
		t.Fatalf("expected needs_takeover/unattached_stdio, got %+v", resStdio)
	}

	// 6. Logged-in + ChatGPT.app attached via proxy --sock -> ready / attached
	resAttached := ProbePreflight(ctx, PreflightOptions{
		CodexBinPath: goodBin,
		CodexHome:    codexHome,
		HomeDir:      tmp,
		GOOS:         "darwin",
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 600, PPID: 1, ElapsedSec: 1, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 605, PPID: 600, ElapsedSec: 1, Command: goodBin + " app-server proxy --sock " + ControlSocketPath(codexHome)},
			}, nil
		},
	})
	if !resAttached.CanEnable || resAttached.State != "ready" || resAttached.TakeoverState != TakeoverAttached {
		t.Fatalf("expected ready/attached, got %+v", resAttached)
	}
}

func TestServiceAndHandler_EndToEndRPCDeltasBoundedOutputCASAndSteer409(t *testing.T) {
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	if err := os.MkdirAll(codexHome, 0700); err != nil {
		t.Fatalf("mkdir codexHome: %v", err)
	}
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	binPath := writeMockCodexBinary(t, filepath.Join(tmp, "bin"), true, true)

	var launchctlCalls []bool
	var launchctlMu sync.Mutex
	var activeSignals atomic.Int32
	var alertsMu sync.Mutex
	var alerts []string
	var dismissals []string

	svc := NewService(ServiceConfig{
		CodexBinPath:     binPath,
		CodexHome:        codexHome,
		HomeDir:          tmp,
		GOOS:             "darwin",
		GatewayVersion:   "1.8.0-test",
		SentinelInterval: 50 * time.Millisecond,
		LaunchctlRunner: func(_ context.Context, set bool) error {
			launchctlMu.Lock()
			launchctlCalls = append(launchctlCalls, set)
			launchctlMu.Unlock()
			return nil
		},
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return nil, nil
		},
		OnActivityChange: func(active bool) {
			if active {
				activeSignals.Store(1)
			} else {
				activeSignals.Store(0)
			}
		},
		OnAlert: func(kind, rawThreadID, _, _ string, _ int, isHighRisk bool) {
			alertsMu.Lock()
			alerts = append(alerts, kind+":"+rawThreadID+":"+map[bool]string{true: "high", false: "norm"}[isHighRisk])
			alertsMu.Unlock()
		},
		OnDismissApproval: func(rawThreadID, approvalKey string) {
			alertsMu.Lock()
			dismissals = append(dismissals, rawThreadID+":"+approvalKey)
			alertsMu.Unlock()
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for !svc.IsHealthy() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !svc.IsHealthy() {
		t.Fatalf("expected service healthy after Start, status=%+v", svc.Status(ctx))
	}

	h := NewHandler(svc)

	// 1. GET /gateway/codex/threads returns desktop loaded thread with isLoaded=true
	reqList := httptest.NewRequest(http.MethodGet, "/gateway/codex/threads", nil)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("GET threads = %d: %s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		Threads []ThreadDetail `json:"threads"`
	}
	_ = json.Unmarshal(recList.Body.Bytes(), &listResp)
	if len(listResp.Threads) != 1 || !listResp.Threads[0].IsLoaded || listResp.Threads[0].CascadeID != "cx_thr_desktop_live" {
		t.Fatalf("unexpected thread list enrichment: %+v", listResp.Threads)
	}

	// 2. Reject danger-full-access sandbox escalation for LAN guest sessions (403), while allowing owner full-access with dangerFullAccess + never approvalPolicy
	guestDangerCtx := context.WithValue(context.Background(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "lan-192.168.1.50",
		Platform: "lan",
	})
	reqDangerGuest := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads", strings.NewReader(`{"cwd":"/tmp/proj","sandbox":"danger-full-access"}`)).WithContext(guestDangerCtx)
	recDangerGuest := httptest.NewRecorder()
	h.ServeHTTP(recDangerGuest, reqDangerGuest)
	if recDangerGuest.Code != http.StatusForbidden {
		t.Fatalf("expected 403 rejecting LAN guest danger-full-access, got %d: %s", recDangerGuest.Code, recDangerGuest.Body.String())
	}
	reqDangerOwner := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads", strings.NewReader(`{"cwd":"/tmp/proj","sandbox":"danger-full-access"}`))
	recDangerOwner := httptest.NewRecorder()
	h.ServeHTTP(recDangerOwner, reqDangerOwner)
	if recDangerOwner.Code != http.StatusOK {
		t.Fatalf("expected 200 allowing owner danger-full-access, got %d: %s", recDangerOwner.Code, recDangerOwner.Body.String())
	}

	// 3. POST /gateway/codex/threads with prompt starts thread + turn_1
	reqStart := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads", strings.NewReader(`{"cwd":"/tmp/proj","model":"gpt-5.4","prompt":"Run clean build"}`))
	recStart := httptest.NewRecorder()
	h.ServeHTTP(recStart, reqStart)
	if recStart.Code != http.StatusOK {
		t.Fatalf("POST threads = %d: %s", recStart.Code, recStart.Body.String())
	}

	deadline = time.Now().Add(3 * time.Second)
	for len(svc.State().PendingApprovals("thr_1")) < 2 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	pending := svc.State().PendingApprovals("thr_1")
	if len(pending) != 2 {
		t.Fatalf("expected 2 pending approvals, got %d", len(pending))
	}
	if activeSignals.Load() != 1 {
		t.Fatal("expected activity signal = 1 while turn & approvals are active")
	}

	// 4. Mid-turn GET /gateway/codex/threads/cx_thr_1 merges historical turn_hist_0 + live turn_1 deltas + bounded 64KB+256KB truncated output + high-risk approval previews
	reqRead := httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/cx_thr_1", nil)
	recRead := httptest.NewRecorder()
	h.ServeHTTP(recRead, reqRead)
	if recRead.Code != http.StatusOK {
		t.Fatalf("GET thread detail = %d: %s", recRead.Code, recRead.Body.String())
	}
	var readResp struct {
		Thread ThreadDetail `json:"thread"`
	}
	if err := json.Unmarshal(recRead.Body.Bytes(), &readResp); err != nil {
		t.Fatalf("decode thread detail: %v", err)
	}
	if len(readResp.Thread.Turns) != 2 || !readResp.Thread.IsRunning || !readResp.Thread.HasPendingApproval {
		t.Fatalf("expected historical + live merged turns, got %+v", readResp.Thread)
	}
	liveTurn := readResp.Thread.Turns[1]
	var gotMsg, gotCmdOut string
	var gotTrunc bool
	for _, it := range liveTurn.Items {
		if it.ID == "msg_live_1" {
			gotMsg = it.Text
		}
		if it.ID == "item_cmd_1" {
			gotCmdOut = it.AggregatedOutput
			gotTrunc = it.Truncated
		}
	}
	if gotMsg != "Hello from live Codex turn!" {
		t.Fatalf("expected aggregated agentMessage delta, got %q", gotMsg)
	}
	if !gotTrunc || !strings.HasPrefix(gotCmdOut, "HEAD_MARKER_") || !strings.HasSuffix(gotCmdOut, "_TAIL_MARKER") {
		t.Fatalf("expected bounded 64KB+256KB truncated command output preserving head & tail, trunc=%v len=%d", gotTrunc, len(gotCmdOut))
	}
	for _, pa := range readResp.Thread.PendingApprovals {
		if pa.Preview == nil || pa.Preview.RiskLevel != "high" {
			t.Fatalf("expected high risk preview on %s, got %+v", pa.ApprovalKey, pa.Preview)
		}
	}

	// 5. LAN guest (`lan-192.168.1.50`) MUST be forbidden from submitting `acceptForSession`
	cmdKey := "thr_1_turn_1_item_cmd_1"
	guestCtx := context.WithValue(context.Background(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "lan-192.168.1.50",
		Platform: "lan",
	})
	reqGuest := httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+cmdKey, strings.NewReader(`{"decision":"acceptForSession"}`)).WithContext(guestCtx)
	recGuest := httptest.NewRecorder()
	h.ServeHTTP(recGuest, reqGuest)
	if recGuest.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for lan-* guest acceptForSession, got %d: %s", recGuest.Code, recGuest.Body.String())
	}

	// 6. Paired mobile submits approval once -> 200 OK; duplicate weak-network tap -> idempotent 200 OK with alreadyResolved=true
	approved := observedDecision(t, svc, cmdKey)
	reqApprove1 := httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+cmdKey, strings.NewReader(approved))
	recApprove1 := httptest.NewRecorder()
	h.ServeHTTP(recApprove1, reqApprove1)
	if recApprove1.Code != http.StatusOK {
		t.Fatalf("first approval submit = %d: %s", recApprove1.Code, recApprove1.Body.String())
	}

	reqApprove2 := httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+cmdKey, strings.NewReader(approved))
	recApprove2 := httptest.NewRecorder()
	h.ServeHTTP(recApprove2, reqApprove2)
	if recApprove2.Code != http.StatusOK || !strings.Contains(recApprove2.Body.String(), `"alreadyResolved":true`) {
		t.Fatalf("duplicate approval tap must be idempotent alreadyResolved=true, got %d: %s", recApprove2.Code, recApprove2.Body.String())
	}

	// 7. POST /gateway/codex/threads/thr_1/steer with matching expectedTurnId="turn_1" succeeds -> mock resolves 9002 via serverRequest/resolved and completes turn_1
	reqSteerOK := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_1/steer", strings.NewReader(`{"expectedTurnId":"turn_1","prompt":"Also check edge cases"}`))
	recSteerOK := httptest.NewRecorder()
	h.ServeHTTP(recSteerOK, reqSteerOK)
	if recSteerOK.Code != http.StatusOK {
		t.Fatalf("steer active turn expected 200, got %d: %s", recSteerOK.Code, recSteerOK.Body.String())
	}

	deadline = time.Now().Add(3 * time.Second)
	for (svc.State().ActiveTurnID("thr_1") != "" || len(svc.State().PendingApprovals("thr_1")) > 0 || activeSignals.Load() != 0) && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if len(svc.State().PendingApprovals("thr_1")) != 0 {
		t.Fatalf("expected all approvals cleared after serverRequest/resolved + turn/completed, left=%+v", svc.State().PendingApprovals("thr_1"))
	}
	if activeSignals.Load() != 0 {
		t.Fatal("expected activity signal = 0 after turn completed and approvals cleared")
	}

	// 8. Second steer against now-completed turn_1 MUST return HTTP 409 {"error":"turn_already_completed"}!
	reqSteerLate := httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_1/steer", strings.NewReader(`{"expectedTurnId":"turn_1","prompt":"Too late"}`))
	recSteerLate := httptest.NewRecorder()
	h.ServeHTTP(recSteerLate, reqSteerLate)
	if recSteerLate.Code != http.StatusConflict || !strings.Contains(recSteerLate.Body.String(), `"turn_already_completed"`) {
		t.Fatalf("expected 409 turn_already_completed on finished turn, got %d: %s", recSteerLate.Code, recSteerLate.Body.String())
	}

	rawLog, _ := os.ReadFile(filepath.Join(codexHome, "rpc_log.jsonl"))
	id9001Responses := 0
	for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil {
			if m["method"] == nil && m["id"] == float64(9001) {
				id9001Responses++
			}
			if m["method"] == "thread/resume" {
				params, _ := m["params"].(map[string]any)
				if len(params) != 1 || params["threadId"] == nil {
					t.Fatalf("thread/resume must pass ONLY threadId without config overrides, got %+v", params)
				}
			}
		}
	}
	if id9001Responses != 1 {
		t.Fatalf("expected exact 1 wire JSON-RPC response for approval 9001, got %d", id9001Responses)
	}

	// 9. DisableAndStop symmetrically calls launchctl unsetenv
	svc.DisableAndStop()
	launchctlMu.Lock()
	calls := append([]bool(nil), launchctlCalls...)
	launchctlMu.Unlock()
	if len(calls) < 2 || calls[0] != true || calls[len(calls)-1] != false {
		t.Fatalf("expected symmetric launchctl setenv(true) -> unsetenv(false), got %+v", calls)
	}
}

func TestParseDaemonVersionJSONAndVersionsMatch(t *testing.T) {
	const realCompactJSON = `{"status":"running","backend":"pid","managedCodexPath":"/opt/codex-fixture/.codex/packages/app-server-daemon/current/bin/codex","managedCodexVersion":"0.179.0","socketPath":"/opt/codex-fixture/.codex/app-server-control/app-server-control.sock","cliVersion":"0.179.0","appServerVersion":"0.179.0"}`
	running, ver := parseDaemonVersionOutput(realCompactJSON)
	if !running || ver != "0.179.0" {
		t.Fatalf("parseDaemonVersionOutput(realCompactJSON) = (%v, %q), want (true, \"0.179.0\")", running, ver)
	}
	if !versionsMatch("codex-cli 0.179.0", ver) {
		t.Fatalf("versionsMatch(\"codex-cli 0.179.0\", %q) = false, want true", ver)
	}
	if !versionsMatch("codex-cli 0.179.0", realCompactJSON) {
		t.Fatal("versionsMatch must match codex-cli 0.179.0 against compact daemon JSON")
	}

	const stoppedJSON = `{"status":"stopped","backend":"pid","managedCodexVersion":"0.179.0","cliVersion":"0.179.0","appServerVersion":"0.179.0"}`
	runStopped, verStopped := parseDaemonVersionOutput(stoppedJSON)
	if runStopped || verStopped != "0.179.0" {
		t.Fatalf("parseDaemonVersionOutput(stoppedJSON) = (%v, %q), want (false, \"0.179.0\")", runStopped, verStopped)
	}

	runText, verText := parseDaemonVersionOutput("codex-cli 0.179.0\n")
	if !runText || verText != "codex-cli 0.179.0" {
		t.Fatalf("parseDaemonVersionOutput(text) = (%v, %q)", runText, verText)
	}
	runDown, verDown := parseDaemonVersionOutput("daemon not running\n")
	if runDown || verDown != "" {
		t.Fatalf("parseDaemonVersionOutput(not running) = (%v, %q), want (false, \"\")", runDown, verDown)
	}
	if versionsMatch("codex-cli 0.179.0", "0.178.0") {
		t.Fatal("versionsMatch must return false when semver differs")
	}
	if !versionsMatch("codex-cli 0.180.0-beta.1", "0.180.0-beta.1") {
		t.Fatal("versionsMatch must support prerelease semver")
	}
}

type memUnixListener struct {
	addr   net.Addr
	connCh chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newMemUnixListener(path string) *memUnixListener {
	return &memUnixListener{
		addr:   &net.UnixAddr{Name: path, Net: "unix"},
		connCh: make(chan net.Conn, 8),
		closed: make(chan struct{}),
	}
}

func (l *memUnixListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connCh:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memUnixListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memUnixListener) Addr() net.Addr { return l.addr }

func (l *memUnixListener) Dial(ctx context.Context) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.connCh <- c2:
		return c1, nil
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		_ = c1.Close()
		_ = c2.Close()
		return nil, ctx.Err()
	}
}

func TestUnixSocketWebSocketDaemonEndToEnd(t *testing.T) {
	sockDir, err := os.MkdirTemp("/tmp", "cxws-")
	if err != nil {
		t.Fatalf("MkdirTemp /tmp: %v", err)
	}
	defer os.RemoveAll(sockDir)
	realSock := filepath.Join(sockDir, "d.sock")

	var (
		ln              net.Listener
		sandboxUnixDial func(ctx context.Context, sockPath string) (net.Conn, error)
	)
	ln, err = net.Listen("unix", realSock)
	if err != nil {
		if !errors.Is(err, syscall.EPERM) {
			t.Fatalf("net.Listen unix %s: %v", realSock, err)
		}
		// Seatbelt sandbox with network-bind blocked: materialize target file for symlink resolution
		// and run full gorilla/websocket HTTP Upgrade + ws://localhost/rpc over in-memory net.Pipe listener.
		if wErr := os.WriteFile(realSock, []byte("sandbox-unix-sock"), 0600); wErr != nil {
			t.Fatalf("write sandbox realSock target: %v", wErr)
		}
		memLn := newMemUnixListener(realSock)
		ln = memLn
		wantTarget, _ := filepath.EvalSymlinks(realSock)
		sandboxUnixDial = func(dCtx context.Context, sockPath string) (net.Conn, error) {
			gotTarget, evalErr := filepath.EvalSymlinks(sockPath)
			if evalErr != nil || gotTarget != wantTarget {
				return nil, fmt.Errorf("symlink resolution mismatch: got %q (%v), want %q", gotTarget, evalErr, wantTarget)
			}
			return memLn.Dial(dCtx)
		}
	}
	defer ln.Close()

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
				Params json.RawMessage `json:"params"`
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
							"primary": map[string]any{"usedPercent": 12, "windowDurationMins": 300},
						},
					},
				})
			case "thread/loaded/list":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"data": []string{"thr_unix_ws_1"}},
				})
			case "thread/resume":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":              "thr_unix_ws_1",
							"name":            "Unix WS Live Thread",
							"cwd":             "/tmp/ws-proj",
							"reasoningEffort": "max",
						},
					},
				})
			case "model/list":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"data": []map[string]any{
							{
								"id":                     "gpt-6.3-astra",
								"model":                  "gpt-6.3-astra",
								"displayName":            "GPT-6.3 Astra",
								"defaultReasoningEffort": "max",
								"isDefault":              true,
							},
						},
					},
				})
			case "thread/list":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"data": []map[string]any{
							{
								"id":              "thr_unix_ws_1",
								"name":            "Unix WS Live Thread",
								"cwd":             "/tmp/ws-proj",
								"reasoningEffort": "max",
							},
						},
						"nextCursor": "",
					},
				})
			}
		}
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	ctrlDir := ControlDirPath(codexHome)
	if err := os.MkdirAll(ctrlDir, 0700); err != nil {
		t.Fatalf("mkdir ctrlDir: %v", err)
	}
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	ctrlSock := ControlSocketPath(codexHome)
	if err := os.Symlink(realSock, ctrlSock); err != nil {
		t.Fatalf("symlink %s -> %s: %v", ctrlSock, realSock, err)
	}

	badCallMarker := filepath.Join(tmp, "unexpected_cli_call.txt")
	binPath := filepath.Join(tmp, "mock-codex-ws")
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
  printf '{"status":"running","backend":"pid","managedCodexPath":"/opt/codex-fixture/.codex/packages/app-server-daemon/current/bin/codex","managedCodexVersion":"0.179.0","socketPath":%q,"cliVersion":"0.179.0","appServerVersion":"0.179.0"}\n'
  exit 0
fi
echo "$@" >> %q
exit 1
`, ctrlSock, badCallMarker)
	if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
		t.Fatalf("write mock codex script: %v", err)
	}

	svc := NewService(ServiceConfig{
		CodexBinPath:     binPath,
		CodexHome:        codexHome,
		HomeDir:          tmp,
		GOOS:             "darwin",
		GatewayVersion:   "1.8.0-ws-test",
		LaunchctlRunner:  func(context.Context, bool) error { return nil },
		ProcessLister:    func(context.Context) ([]ProcessEntry, error) { return nil, nil },
		UnixSocketDialer: sandboxUnixDial,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for !svc.IsHealthy() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !svc.IsHealthy() {
		t.Fatalf("expected Service healthy over Unix Socket WebSocket, status=%+v", svc.Status(ctx))
	}

	if badBytes, err := os.ReadFile(badCallMarker); err == nil {
		t.Fatalf("unexpected daemon restart or proxy CLI call: %s", strings.TrimSpace(string(badBytes)))
	}

	st := svc.Status(ctx)
	if st.DaemonVersion != "0.179.0" {
		t.Fatalf("Status.DaemonVersion = %q, want clean \"0.179.0\"", st.DaemonVersion)
	}

	models, err := svc.ListModels(ctx)
	if err != nil || len(models) != 1 || models[0].Model != "gpt-6.3-astra" {
		t.Fatalf("ListModels over Unix WS = (%+v, %v)", models, err)
	}

	threads, _, err := svc.ListThreads(ctx, 20, "")
	if err != nil || len(threads) != 1 || threads[0].ID != "thr_unix_ws_1" || !threads[0].IsLoaded {
		t.Fatalf("ListThreads over Unix WS = (%+v, %v)", threads, err)
	}
}

func TestDynamicReasoningEffortsPassthrough(t *testing.T) {
	sockDir, err := os.MkdirTemp("/tmp", "cxeff-")
	if err != nil {
		t.Fatalf("MkdirTemp /tmp: %v", err)
	}
	defer os.RemoveAll(sockDir)
	realSock := filepath.Join(sockDir, "d.sock")
	if err := os.WriteFile(realSock, []byte("sandbox-unix-sock"), 0600); err != nil {
		t.Fatalf("write realSock: %v", err)
	}
	memLn := newMemUnixListener(realSock)
	defer memLn.Close()
	wantTarget, _ := filepath.EvalSymlinks(realSock)
	sandboxUnixDial := func(dCtx context.Context, sockPath string) (net.Conn, error) {
		gotTarget, evalErr := filepath.EvalSymlinks(sockPath)
		if evalErr != nil || gotTarget != wantTarget {
			return nil, fmt.Errorf("symlink mismatch: got %q (%v), want %q", gotTarget, evalErr, wantTarget)
		}
		return memLn.Dial(dCtx)
	}

	var (
		turnEffortsMu sync.Mutex
		turnEfforts   []string
	)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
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
				Params json.RawMessage `json:"params"`
			}
			if json.Unmarshal(raw, &msg) != nil {
				continue
			}
			var params map[string]any
			_ = json.Unmarshal(msg.Params, &params)
			strParam := func(k, def string) string {
				if v, ok := params[k].(string); ok && v != "" {
					return v
				}
				return def
			}

			switch msg.Method {
			case "initialize":
				sendFrame(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"userAgent": "codex-cli/0.179.0"}})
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
				sendFrame(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			case "thread/loaded/list":
				sendFrame(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"data": []string{}}})
			case "model/list":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"data": []map[string]any{
							{
								"id":                     "gpt-6.3-astra",
								"model":                  "gpt-6.3-astra",
								"displayName":            "GPT-6.3-Astra",
								"defaultReasoningEffort": "medium",
								"isDefault":              true,
								"supportedReasoningEfforts": []map[string]string{
									{"reasoningEffort": "low", "description": "Fast responses with lighter reasoning"},
									{"reasoningEffort": "medium", "description": "Balances speed and reasoning depth for everyday tasks"},
									{"reasoningEffort": "high", "description": "Greater reasoning depth for complex problems"},
									{"reasoningEffort": "xhigh", "description": "Extra high reasoning depth for complex problems"},
									{"reasoningEffort": "max", "description": "Maximum reasoning depth for the hardest problems"},
									{"reasoningEffort": "ultra", "description": "Maximum reasoning with automatic task delegation"},
									{"reasoningEffort": "persistent", "description": "Keep working on long-running tasks"},
								},
							},
							{
								"id":                     "gpt-6-luna",
								"model":                  "gpt-6-luna",
								"displayName":            "GPT-6-Luna",
								"defaultReasoningEffort": "medium",
								"isDefault":              false,
								"supportedReasoningEfforts": []map[string]string{
									{"reasoningEffort": "low", "description": "Fast responses"},
									{"reasoningEffort": "medium", "description": "Balanced reasoning"},
									{"reasoningEffort": "high", "description": "Greater reasoning depth"},
									{"reasoningEffort": "xhigh", "description": "Extra high reasoning depth"},
									{"reasoningEffort": "max", "description": "Maximum reasoning depth"},
								},
							},
						},
					},
				})
			case "thread/start":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":    "thr_eff_1",
							"name":  "Effort Passthrough Task",
							"cwd":   strParam("cwd", "/tmp/proj"),
							"model": strParam("model", "gpt-6.3-astra"),
						},
					},
				})
			case "thread/resume":
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result":  map[string]any{"thread": map[string]any{"id": strParam("threadId", "thr_eff_1")}},
				})
			case "turn/start":
				eff := strParam("effort", "")
				turnEffortsMu.Lock()
				turnEfforts = append(turnEfforts, eff)
				idx := len(turnEfforts)
				turnEffortsMu.Unlock()
				turnID := fmt.Sprintf("turn_eff_%d", idx)
				tid := strParam("threadId", "thr_eff_1")
				subID := strParam("clientSubmissionId", "")
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"turn": map[string]any{
							"id":                 turnID,
							"threadId":           tid,
							"clientSubmissionId": subID,
							"status":             "completed",
						},
					},
				})
			case "thread/read":
				// Upstream omits reasoningEffort to verify StateStore backfills the latest turn effort.
				sendFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"thread": map[string]any{
							"id":     strParam("threadId", "thr_eff_1"),
							"name":   "Effort Passthrough Task",
							"cwd":    "/tmp/proj",
							"status": "idle",
							"turns":  []map[string]any{},
						},
					},
				})
			}
		}
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(memLn) }()
	defer srv.Close()

	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	ctrlDir := ControlDirPath(codexHome)
	if err := os.MkdirAll(ctrlDir, 0700); err != nil {
		t.Fatalf("mkdir ctrlDir: %v", err)
	}
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	ctrlSock := ControlSocketPath(codexHome)
	if err := os.Symlink(realSock, ctrlSock); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	binPath := filepath.Join(tmp, "mock-codex-eff")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"codex-cli 0.179.0\"; exit 0; fi\nif [ \"$1\" = \"app-server\" ] && [ \"$2\" = \"--help\" ]; then printf \"Commands:\\n  daemon\\n  proxy\\n\"; exit 0; fi\nif [ \"$1\" = \"app-server\" ] && [ \"$2\" = \"daemon\" ] && [ \"$3\" = \"version\" ]; then printf '{\"status\":\"running\",\"managedCodexVersion\":\"0.179.0\",\"socketPath\":%q,\"cliVersion\":\"0.179.0\"}\\n'; exit 0; fi\nexit 1\n", ctrlSock)
	if err := os.WriteFile(binPath, []byte(script), 0755); err != nil {
		t.Fatalf("write mock script: %v", err)
	}

	svc := NewService(ServiceConfig{
		CodexBinPath:     binPath,
		CodexHome:        codexHome,
		HomeDir:          tmp,
		GOOS:             "darwin",
		GatewayVersion:   "1.8.0-eff-test",
		LaunchctlRunner:  func(context.Context, bool) error { return nil },
		ProcessLister:    func(context.Context) ([]ProcessEntry, error) { return nil, nil },
		UnixSocketDialer: sandboxUnixDial,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for !svc.IsHealthy() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !svc.IsHealthy() {
		t.Fatalf("expected healthy service, got %+v", svc.Status(ctx))
	}

	h := NewHandler(svc)

	// 1. Verify GET /gateway/codex/models preserves all 7 tiers (low..persistent) and descriptions intact.
	recModels := httptest.NewRecorder()
	h.ServeHTTP(recModels, httptest.NewRequest(http.MethodGet, "/gateway/codex/models", nil))
	if recModels.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/models = %d: %s", recModels.Code, recModels.Body.String())
	}
	var modelsResp struct {
		Models []struct {
			ID                        string `json:"id"`
			DefaultReasoningEffort    string `json:"defaultReasoningEffort"`
			SupportedReasoningEfforts []struct {
				ReasoningEffort string `json:"reasoningEffort"`
				Description     string `json:"description"`
			} `json:"supportedReasoningEfforts"`
		} `json:"models"`
	}
	if err := json.Unmarshal(recModels.Body.Bytes(), &modelsResp); err != nil {
		t.Fatalf("decode models response: %v", err)
	}
	if len(modelsResp.Models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(modelsResp.Models))
	}
	wantAstraTiers := []string{"low", "medium", "high", "xhigh", "max", "ultra", "persistent"}
	if modelsResp.Models[0].DefaultReasoningEffort != "medium" || len(modelsResp.Models[0].SupportedReasoningEfforts) != len(wantAstraTiers) {
		t.Fatalf("unexpected gpt-6.3-astra efforts: %+v", modelsResp.Models[0])
	}
	for i, want := range wantAstraTiers {
		if got := modelsResp.Models[0].SupportedReasoningEfforts[i].ReasoningEffort; got != want {
			t.Fatalf("tier[%d] = %q, want %q", i, got, want)
		}
	}

	// 2. Verify POST /gateway/codex/threads with effort="persistent" passes through without rejection and persists on thread detail.
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, httptest.NewRequest(
		http.MethodPost,
		"/gateway/codex/threads",
		strings.NewReader(`{"cwd":"/tmp/proj","model":"gpt-6.3-astra","effort":"persistent","prompt":"Long-running migration"}`),
	))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("POST /gateway/codex/threads (persistent) = %d: %s", recCreate.Code, recCreate.Body.String())
	}

	recRead1 := httptest.NewRecorder()
	h.ServeHTTP(recRead1, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads/thr_eff_1", nil))
	if recRead1.Code != http.StatusOK || !strings.Contains(recRead1.Body.String(), `"reasoningEffort":"persistent"`) {
		t.Fatalf("expected thread detail to retain reasoningEffort=persistent, got %d: %s", recRead1.Code, recRead1.Body.String())
	}

	// 3. Verify POST /gateway/codex/threads/thr_eff_1/turns passes through "ultra" and arbitrary future server tier "hyper_delegate".
	for _, tier := range []string{"ultra", "hyper_delegate"} {
		recTurn := httptest.NewRecorder()
		h.ServeHTTP(recTurn, httptest.NewRequest(
			http.MethodPost,
			"/gateway/codex/threads/thr_eff_1/turns",
			strings.NewReader(fmt.Sprintf(`{"model":"gpt-6.3-astra","effort":%q,"prompt":"Follow up"}`, tier)),
		))
		if recTurn.Code != http.StatusOK {
			t.Fatalf("POST turn (%s) = %d: %s", tier, recTurn.Code, recTurn.Body.String())
		}
	}

	turnEffortsMu.Lock()
	gotEfforts := append([]string(nil), turnEfforts...)
	turnEffortsMu.Unlock()
	wantEfforts := []string{"persistent", "ultra", "hyper_delegate"}
	if strings.Join(gotEfforts, ",") != strings.Join(wantEfforts, ",") {
		t.Fatalf("upstream turn/start efforts = %v, want %v", gotEfforts, wantEfforts)
	}
}
