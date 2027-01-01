package codex

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type loopbackPipeConn struct {
	net.Conn
	local  net.Addr
	remote net.Addr
}

func (c *loopbackPipeConn) LocalAddr() net.Addr  { return c.local }
func (c *loopbackPipeConn) RemoteAddr() net.Addr { return c.remote }

type memLoopbackListener struct {
	addr   *net.TCPAddr
	connCh chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newMemLoopbackListener(port int) *memLoopbackListener {
	return &memLoopbackListener{
		addr:   &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port},
		connCh: make(chan net.Conn, 8),
		closed: make(chan struct{}),
	}
}

func (l *memLoopbackListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connCh:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memLoopbackListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memLoopbackListener) Addr() net.Addr { return l.addr }

func (l *memLoopbackListener) Dial(ctx context.Context) (net.Conn, error) {
	cClient, cServer := net.Pipe()
	clientAddr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 54321}
	wrappedClient := &loopbackPipeConn{Conn: cClient, local: clientAddr, remote: l.addr}
	wrappedServer := &loopbackPipeConn{Conn: cServer, local: l.addr, remote: clientAddr}
	select {
	case l.connCh <- wrappedServer:
		return wrappedClient, nil
	case <-l.closed:
		_ = cClient.Close()
		_ = cServer.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		_ = cClient.Close()
		_ = cServer.Close()
		return nil, ctx.Err()
	}
}

func TestLocalWSBridge_KeyPersistenceAndSecurityGuards(t *testing.T) {
	realSock, dialer, cleanup := startMockDaemonUnixWSServer(t)
	defer cleanup()

	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	codexHome := filepath.Join(tmp, ".codex")
	ctrlDir := ControlDirPath(codexHome)
	if err := os.MkdirAll(ctrlDir, 0700); err != nil {
		t.Fatalf("mkdir ctrlDir: %v", err)
	}
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	if err := os.Symlink(realSock, ControlSocketPath(codexHome)); err != nil {
		t.Fatalf("symlink sock: %v", err)
	}

	// LocalBridgePort <= 0 must NOT generate a bridge URL
	svcZeroPort := NewService(ServiceConfig{
		DataDir:         dataDir,
		LocalBridgePort: 0,
		GOOS:            "darwin",
	})
	if got := svcZeroPort.LocalBridgeURL(); got != "" {
		t.Fatalf("expected empty LocalBridgeURL when LocalBridgePort<=0, got %q", got)
	}

	// LocalBridgePort > 0 generates 0600 key and reuses exact same token across restarts
	svc1 := NewService(ServiceConfig{
		CodexHome:        codexHome,
		HomeDir:          tmp,
		DataDir:          dataDir,
		LocalBridgePort:  58900,
		GOOS:             "darwin",
		UnixSocketDialer: dialer,
	})
	url1 := svc1.LocalBridgeURL()
	parsed1, pErr := url.Parse(url1)
	if pErr != nil || parsed1.Scheme != "ws" || parsed1.Host != "127.0.0.1:58900" || !strings.HasPrefix(parsed1.Path, "/internal/codex-daemon-rpc/") {
		t.Fatalf("unexpected LocalBridgeURL: %q (err=%v)", url1, pErr)
	}
	token := strings.TrimPrefix(parsed1.Path, "/internal/codex-daemon-rpc/")
	if len(token) != 64 {
		t.Fatalf("expected 64-char hex token, got len=%d", len(token))
	}

	keyPath := filepath.Join(dataDir, "codex_local_bridge.key")
	fi, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("stat keyPath: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0600 {
		t.Fatalf("codex_local_bridge.key perm=%04o, want 0600", perm)
	}

	svc2 := NewService(ServiceConfig{
		CodexHome:       codexHome,
		HomeDir:         tmp,
		DataDir:         dataDir,
		LocalBridgePort: 58900,
		GOOS:            "darwin",
	})
	if url2 := svc2.LocalBridgeURL(); url2 != url1 {
		t.Fatalf("bridge URL must stay identical across restarts: url1=%q url2=%q", url1, url2)
	}

	validPath := "/internal/codex-daemon-rpc/" + token
	newLoopbackUpgradeReq := func(targetPath string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, targetPath, nil)
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		req.Header.Set("Sec-WebSocket-Version", "13")
		req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
		return req
	}

	// Guard 1: Reject non-GET or missing Upgrade: websocket
	{
		req := httptest.NewRequest(http.MethodGet, validPath, nil)
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
		rec := httptest.NewRecorder()
		svc1.HandleLocalDaemonWSBridge(rec, req)
		if rec.Code == http.StatusSwitchingProtocols || rec.Code == http.StatusOK {
			t.Fatalf("expected rejection without Upgrade: websocket, got %d", rec.Code)
		}
	}

	// Guard 2a: Reject non-loopback RemoteAddr
	for _, badRemote := range []string{"192.168.1.25:54321", "10.0.0.8:54321", "100.64.0.9:54321", "invalid-addr"} {
		req := newLoopbackUpgradeReq(validPath)
		req.RemoteAddr = badRemote
		rec := httptest.NewRecorder()
		svc1.HandleLocalDaemonWSBridge(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("RemoteAddr=%q must return 403, got %d", badRemote, rec.Code)
		}
	}

	// Guard 2b: Reject any reverse-proxy / tunnel forwarding headers even when RemoteAddr is 127.0.0.1
	for _, proxyHdr := range []string{
		"X-Forwarded-For",
		"X-Real-IP",
		"Forwarded",
		"CF-Connecting-IP",
		"True-Client-IP",
	} {
		req := newLoopbackUpgradeReq(validPath)
		req.Header.Set(proxyHdr, "203.0.113.9")
		rec := httptest.NewRecorder()
		svc1.HandleLocalDaemonWSBridge(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("presence of %s header must return 403, got %d", proxyHdr, rec.Code)
		}
	}

	// Guard 2c: Reject non-loopback Host header
	for _, badHost := range []string{"relay-host.invalid", "192.168.1.10:58900", "macbook-lan:58900"} {
		req := newLoopbackUpgradeReq(validPath)
		req.Host = badHost
		rec := httptest.NewRecorder()
		svc1.HandleLocalDaemonWSBridge(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("Host=%q must return 403, got %d", badHost, rec.Code)
		}
	}

	// Guard 3: Reject invalid / wrong / missing token without leaking real token
	for _, badTok := range []string{"", "short", strings.Repeat("f", 64)} {
		req := newLoopbackUpgradeReq("/internal/codex-daemon-rpc/" + badTok)
		rec := httptest.NewRecorder()
		svc1.HandleLocalDaemonWSBridge(rec, req)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Fatalf("bad token %q must return 403/404, got %d", badTok, rec.Code)
		}
		if strings.Contains(rec.Body.String(), token) {
			t.Fatal("error response must NEVER leak real bridge token")
		}
	}

	// Happy path: real HTTP server over loopback-addressed transport -> WS upgrade -> hijacked full-duplex Unix Socket /rpc bridge!
	const port = 58900
	memLoopLn := newMemLoopbackListener(port)
	defer memLoopLn.Close()
	svcLive := NewService(ServiceConfig{
		CodexHome:        codexHome,
		HomeDir:          tmp,
		DataDir:          dataDir,
		LocalBridgePort:  port,
		GOOS:             "darwin",
		UnixSocketDialer: dialer,
	})
	httpSrv := &http.Server{Handler: http.HandlerFunc(svcLive.HandleLocalDaemonWSBridge)}
	go func() { _ = httpSrv.Serve(memLoopLn) }()
	defer httpSrv.Close()

	liveBridgeURL := svcLive.LocalBridgeURL()
	parsedU, err := url.Parse(liveBridgeURL)
	if err != nil {
		t.Fatalf("parse liveBridgeURL: %v", err)
	}
	if parsedU.Hostname() != "127.0.0.1" {
		t.Fatalf("expected 127.0.0.1 host, got %s", parsedU.Hostname())
	}

	loopDialer := websocket.Dialer{
		NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return memLoopLn.Dial(ctx)
		},
	}
	wsClient, _, err := loopDialer.Dial(liveBridgeURL, nil)
	if err != nil {
		t.Fatalf("dial local ws bridge (%s): %v", liveBridgeURL, err)
	}

	// Active bridge connection count MUST immediately increment to 1
	deadline := time.Now().Add(2 * time.Second)
	for svcLive.ActiveBridgeConns() != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := svcLive.ActiveBridgeConns(); got != 1 {
		t.Fatalf("ActiveBridgeConns while connected = %d, want 1", got)
	}

	// Verify bidirectional JSON-RPC framing across the hijacked Unix Socket /rpc bridge
	initReq, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{},
	})
	if err := wsClient.WriteMessage(websocket.TextMessage, initReq); err != nil {
		t.Fatalf("write initialize over bridge: %v", err)
	}
	_ = wsClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, respBytes, err := wsClient.ReadMessage()
	if err != nil {
		t.Fatalf("read initialize reply over bridge: %v", err)
	}
	if !strings.Contains(string(respBytes), "codex-cli/0.179.0") {
		t.Fatalf("unexpected RPC reply over bridge: %s", string(respBytes))
	}

	// Closing client WS must decrement ActiveBridgeConns back to 0
	_ = wsClient.Close()
	deadline = time.Now().Add(2 * time.Second)
	for svcLive.ActiveBridgeConns() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := svcLive.ActiveBridgeConns(); got != 0 {
		t.Fatalf("ActiveBridgeConns after disconnect = %d, want 0", got)
	}
}

func TestLocalWSBridge_DetectTakeoverAndEliminateFakeGreenLight(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	codexHome := filepath.Join(tmp, ".codex")
	_ = os.MkdirAll(ControlDirPath(codexHome), 0700)
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)

	// 1. detectDesktopTakeoverState with ActiveBridgeConns > 0 returns TakeoverAttached (when no private stdio app-server)
	now := time.Now()
	stAttachedViaBridge := detectDesktopTakeoverState(ctx, PreflightOptions{
		ChatGPTAppPath:    "/Applications/ChatGPT.app",
		ActiveBridgeConns: 1,
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 900, PPID: 1, ElapsedSec: 25, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
			}, nil
		},
	}, codexHome, now)
	if stAttachedViaBridge != TakeoverAttached {
		t.Fatalf("ActiveBridgeConns>0 without private stdio must be TakeoverAttached, got %q", stAttachedViaBridge)
	}

	// Private stdio app-server MUST still override to TakeoverUnattachedStdio
	stStdio := detectDesktopTakeoverState(ctx, PreflightOptions{
		ChatGPTAppPath:    "/Applications/ChatGPT.app",
		ActiveBridgeConns: 0,
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			return []ProcessEntry{
				{PID: 900, PPID: 1, ElapsedSec: 25, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
				{PID: 905, PPID: 900, ElapsedSec: 23, Command: "/Applications/ChatGPT.app/Contents/Resources/codex app-server --listen stdio://"},
			}, nil
		},
	}, codexHome, now)
	if stStdio != TakeoverUnattachedStdio {
		t.Fatalf("private stdio app-server must report TakeoverUnattachedStdio, got %q", stStdio)
	}

	// 2. TakeoverDesktop sets CODEX_APP_SERVER_USE_LOCAL_DAEMON + CODEX_APP_SERVER_WS_URL,
	//    waits past the initial 1-2s window to detect delayed private stdio relapse (NO fake green light!),
	//    and DisableAndStop symmetrically unsets both variables.
	realSock, dialer, cleanup := startMockDaemonUnixWSServer(t)
	defer cleanup()
	ctrlSock := ControlSocketPath(codexHome)
	if err := os.Symlink(realSock, ctrlSock); err != nil {
		t.Fatalf("symlink sock: %v", err)
	}
	binPath := writeMockCodexBinary(t, filepath.Join(tmp, "bin"), true, true)

	var envMu sync.Mutex
	var envCalls []struct {
		set bool
		env map[string]string
	}
	var relaunchPolls atomic.Int32
	var simulateDelayedStdioRelapse atomic.Bool
	simulateDelayedStdioRelapse.Store(true)

	var svc *Service
	svc = NewService(ServiceConfig{
		CodexBinPath:           binPath,
		CodexHome:              codexHome,
		HomeDir:                tmp,
		DataDir:                dataDir,
		LocalBridgePort:        58900,
		GOOS:                   "darwin",
		UnixSocketDialer:       dialer,
		TakeoverVerifyTimeout:  500 * time.Millisecond,
		TakeoverVerifyInterval: 20 * time.Millisecond,
		TakeoverStableWindow:   120 * time.Millisecond,
		LaunchctlEnvRunner: func(_ context.Context, set bool, env map[string]string) error {
			cp := make(map[string]string, len(env))
			for k, v := range env {
				cp[k] = v
			}
			envMu.Lock()
			envCalls = append(envCalls, struct {
				set bool
				env map[string]string
			}{set: set, env: cp})
			envMu.Unlock()
			return nil
		},
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			n := relaunchPolls.Load()
			if n == 0 {
				// Before takeover: running unattached stdio
				return []ProcessEntry{
					{PID: 1000, PPID: 1, ElapsedSec: 90, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
					{PID: 1001, PPID: 1000, ElapsedSec: 89, Command: "/Applications/ChatGPT.app/Contents/Resources/codex app-server --listen stdio://"},
				}, nil
			}
			cur := relaunchPolls.Add(1)
			if simulateDelayedStdioRelapse.Load() {
				// Polls 1..2 after relaunch: ChatGPT.app has NO child yet (the classic 1-second fake-green trap!)
				if cur <= 3 {
					return []ProcessEntry{
						{PID: 2000, PPID: 1, ElapsedSec: 0, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
					}, nil
				}
				// Poll 3+: ChatGPT.app finishes booting and spawns private stdio app-server!
				return []ProcessEntry{
					{PID: 2000, PPID: 1, ElapsedSec: 2, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
					{PID: 2005, PPID: 2000, ElapsedSec: 1, Command: "/Applications/ChatGPT.app/Contents/Resources/codex app-server --listen stdio://"},
				}, nil
			}
			// Second takeover run: on poll 2 ChatGPT.app connects via local WS bridge!
			if cur >= 3 {
				svc.bridgeActiveConns.Store(1)
			}
			return []ProcessEntry{
				{PID: 3000, PPID: 1, ElapsedSec: 1, Command: "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"},
			}, nil
		},
		DesktopQuitter: func(context.Context, string, []int) error { return nil },
		DesktopOpener: func(context.Context, string) error {
			relaunchPolls.Store(1)
			return nil
		},
	})

	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()
	if err := svc.Start(runCtx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for !svc.IsHealthy() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}

	// Case A: Delayed private stdio relapse MUST NOT return fake TakeoverAttached!
	pfRelapse, err := svc.TakeoverDesktop(runCtx)
	if err != nil {
		t.Fatalf("TakeoverDesktop (relapse case): %v", err)
	}
	if pfRelapse.TakeoverState != TakeoverUnattachedStdio {
		t.Fatalf("expected honest TakeoverUnattachedStdio when delayed stdio child spawns, got %+v", pfRelapse)
	}

	// Case B: Desktop connects via WS bridge -> returns TakeoverAttached immediately!
	simulateDelayedStdioRelapse.Store(false)
	relaunchPolls.Store(0)
	pfOK, err := svc.TakeoverDesktop(runCtx)
	if err != nil {
		t.Fatalf("TakeoverDesktop (ws bridge attached case): %v", err)
	}
	if pfOK.TakeoverState != TakeoverAttached {
		t.Fatalf("expected TakeoverAttached once WS bridge connects, got %+v", pfOK)
	}

	// Verify LaunchctlEnvRunner received both CODEX_APP_SERVER_USE_LOCAL_DAEMON and CODEX_APP_SERVER_WS_URL
	wantWSURL := svc.DesktopLaunchWSURL()
	envMu.Lock()
	var lastSet map[string]string
	for _, c := range envCalls {
		if c.set {
			lastSet = c.env
		}
	}
	envMu.Unlock()
	if lastSet["CODEX_APP_SERVER_USE_LOCAL_DAEMON"] != "1" || lastSet["CODEX_APP_SERVER_WS_URL"] != wantWSURL {
		t.Fatalf("expected both launchctl env vars set, got %+v (want ws=%q)", lastSet, wantWSURL)
	}

	// DisableAndStop must call LaunchctlEnvRunner with set=false including both keys to unset
	svc.DisableAndStop()
	envMu.Lock()
	lastCall := envCalls[len(envCalls)-1]
	envMu.Unlock()
	if lastCall.set {
		t.Fatalf("expected DisableAndStop to unset launchctl env, got set=true")
	}
	if _, hasDaemon := lastCall.env["CODEX_APP_SERVER_USE_LOCAL_DAEMON"]; !hasDaemon {
		t.Fatalf("unset map missing CODEX_APP_SERVER_USE_LOCAL_DAEMON: %+v", lastCall.env)
	}
	if _, hasWS := lastCall.env["CODEX_APP_SERVER_WS_URL"]; !hasWS {
		t.Fatalf("unset map missing CODEX_APP_SERVER_WS_URL: %+v", lastCall.env)
	}
}

func TestLocalBridgeURLMatchesLoopbackFamily(t *testing.T) {
	for input, want := range map[string]string{
		"::1": "[::1]:58900", "[::1]": "[::1]:58900", "::": "127.0.0.1:58900",
		"192.0.2.3": "127.0.0.1:58900", "2001:db8::3": "127.0.0.1:58900",
	} {
		s := NewService(ServiceConfig{LocalBridgeHost: input, LocalBridgePort: 58900, DataDir: t.TempDir()})
		u, err := url.Parse(s.LocalBridgeURL())
		if err != nil || u.Host != want || !strings.HasPrefix(u.Path, LocalBridgePathPrefix) {
			t.Fatalf("listener %q should yield loopback host %q", input, want)
		}
		r := httptest.NewRequest("GET", u.String(), nil)
		r.RemoteAddr = want
		if !isStrictDirectLoopback(r) {
			t.Fatalf("loopback rejected for %q", want)
		}
	}
}

func TestDesktopLaunchWSURL_UsesNativeLocalDaemonOnDarwinWithoutWSURL(t *testing.T) {
	dataDir := t.TempDir()
	shortCodexHome := "/Users/demo/.codex"

	// Zero LocalBridgePort keeps unit tests isolated.
	zeroSvc := NewService(ServiceConfig{
		CodexHome:       shortCodexHome,
		DataDir:         dataDir,
		LocalBridgePort: 0,
		GOOS:            "darwin",
	})
	if got := zeroSvc.DesktopLaunchWSURL(); got != "" {
		t.Fatalf("expected empty DesktopLaunchWSURL when LocalBridgePort<=0, got %q", got)
	}
	if got := zeroSvc.DirectDaemonWSURL(); got != "" {
		t.Fatalf("DirectDaemonWSURL() must be empty (ws+unix:// triggers ChatGPT.app socks5h://127.0.0.1:1080), got %q", got)
	}

	// On darwin, DesktopLaunchWSURL returns "" (so ChatGPT.app uses built-in CODEX_APP_SERVER_USE_LOCAL_DAEMON=1
	// direct Unix-socket transport) while still provisioning 0600 codex_local_bridge.key for legacy clients.
	darwinSvc := NewService(ServiceConfig{
		CodexHome:       shortCodexHome,
		DataDir:         dataDir,
		LocalBridgePort: 58900,
		GOOS:            "darwin",
	})
	if got := darwinSvc.DesktopLaunchWSURL(); got != "" {
		t.Fatalf("DesktopLaunchWSURL(darwin) = %q, want empty", got)
	}
	keyPath := filepath.Join(dataDir, "codex_local_bridge.key")
	if fi, err := os.Stat(keyPath); err != nil || fi.Mode().Perm() != 0600 {
		t.Fatalf("DesktopLaunchWSURL must provision 0600 codex_local_bridge.key, err=%v", err)
	}

	// Verify setLaunchctlEnv sets CODEX_APP_SERVER_USE_LOCAL_DAEMON=1 and clears CODEX_APP_SERVER_WS_URL.
	var captured map[string]string
	darwinSvc.cfg.LaunchctlEnvRunner = func(_ context.Context, set bool, env map[string]string) error {
		if set {
			captured = env
		}
		return nil
	}
	if err := darwinSvc.setLaunchctlEnv(context.Background(), true); err != nil {
		t.Fatalf("setLaunchctlEnv: %v", err)
	}
	if captured["CODEX_APP_SERVER_USE_LOCAL_DAEMON"] != "1" || captured["CODEX_APP_SERVER_WS_URL"] != "" {
		t.Fatalf("setLaunchctlEnv got %+v, want USE_LOCAL_DAEMON=1 and empty WS_URL", captured)
	}

	// On non-darwin (e.g. windows), DesktopLaunchWSURL falls back to LocalBridgeURL().
	winSvc := NewService(ServiceConfig{
		CodexHome:       shortCodexHome,
		DataDir:         t.TempDir(),
		LocalBridgePort: 58900,
		GOOS:            "windows",
	})
	wantFallback := winSvc.LocalBridgeURL()
	if got := winSvc.DesktopLaunchWSURL(); got != wantFallback || !strings.HasPrefix(got, "ws://127.0.0.1:58900/internal/codex-daemon-rpc/") {
		t.Fatalf("DesktopLaunchWSURL(windows) = %q, want fallback %q", got, wantFallback)
	}
}
