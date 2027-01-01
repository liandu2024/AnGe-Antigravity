package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	LocalBridgePathPrefix  = "/internal/codex-daemon-rpc/"
	localBridgeKeyFilename = "codex_local_bridge.key"
)

var forbiddenBridgeProxyHeaders = []string{
	"X-Forwarded-For",
	"X-Real-IP",
	"Forwarded",
	"CF-Connecting-IP",
	"True-Client-IP",
}

// ActiveBridgeConns returns the number of currently active loopback ChatGPT.app WebSocket RPC bridges.
func (s *Service) ActiveBridgeConns() int64 {
	if s == nil {
		return 0
	}
	return s.bridgeActiveConns.Load()
}

// LastBridgeConnectedUnixMs returns the Unix millisecond timestamp of the most recent loopback WS bridge handshake.
func (s *Service) LastBridgeConnectedUnixMs() int64 {
	if s == nil {
		return 0
	}
	return s.bridgeLastConnectedUnixMs.Load()
}

func (s *Service) ensureLocalBridgeKey() (string, error) {
	if s == nil || s.cfg.LocalBridgePort <= 0 {
		return "", nil
	}
	s.bridgeKeyMu.Lock()
	defer s.bridgeKeyMu.Unlock()

	if len(s.bridgeKeyHex) == 64 {
		return s.bridgeKeyHex, nil
	}

	dataDir := strings.TrimSpace(s.cfg.DataDir)
	var keyPath string
	if dataDir != "" {
		keyPath = filepath.Join(filepath.Clean(dataDir), localBridgeKeyFilename)
		if raw, err := os.ReadFile(keyPath); err == nil {
			cand := strings.ToLower(strings.TrimSpace(string(raw)))
			if len(cand) == 64 {
				if decoded, dErr := hex.DecodeString(cand); dErr == nil && len(decoded) == 32 {
					_ = os.Chmod(keyPath, 0600)
					s.bridgeKeyHex = cand
					return cand, nil
				}
			}
		}
	}

	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate local bridge key: %w", err)
	}
	tok := hex.EncodeToString(buf[:])

	if keyPath != "" {
		dir := filepath.Dir(keyPath)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		tmp, err := os.CreateTemp(dir, ".codex_local_bridge-*.tmp")
		if err != nil {
			return "", err
		}
		tmpPath := tmp.Name()
		cleanupTmp := func() {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
		if err := tmp.Chmod(0600); err != nil {
			cleanupTmp()
			return "", err
		}
		if _, err := tmp.WriteString(tok); err != nil {
			cleanupTmp()
			return "", err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpPath)
			return "", err
		}
		if err := os.Rename(tmpPath, keyPath); err != nil {
			_ = os.Remove(tmpPath)
			return "", err
		}
		_ = os.Chmod(keyPath, 0600)
	}

	s.bridgeKeyHex = tok
	return tok, nil
}

// DirectDaemonWSURL previously returned `ws+unix://<control-socket>:/rpc`, which broke
// ChatGPT.app startup because ChatGPT.app checks `new URL(CODEX_APP_SERVER_WS_URL).hostname`
// against localhost/127.0.0.1/[::1] and routes any empty/non-loopback hostname through a
// hardcoded `socks5h://127.0.0.1:1080` proxy (`connect ECONNREFUSED 127.0.0.1:1080`).
// On macOS, ChatGPT.app natively connects straight to `app-server-control.sock` via
// `net.createConnection(sock)` whenever CODEX_APP_SERVER_USE_LOCAL_DAEMON=1 and
// CODEX_APP_SERVER_WS_URL is unset.
func (s *Service) DirectDaemonWSURL() string {
	return ""
}

// DesktopLaunchWSURL returns the CODEX_APP_SERVER_WS_URL value configured for ChatGPT.app
// via launchctl when LocalBridgePort > 0.
// On macOS (`darwin`), it provisions `codex_local_bridge.key` (for backward compatibility with
// already-running legacy bridge clients) and returns "" so ChatGPT.app uses its native direct
// Unix-socket daemon connection (CODEX_APP_SERVER_USE_LOCAL_DAEMON=1 with WS_URL unset) —
// avoiding both gateway-restart disconnects and the socks5h://127.0.0.1:1080 crash.
func (s *Service) DesktopLaunchWSURL() string {
	if s == nil || s.cfg.LocalBridgePort <= 0 {
		return ""
	}
	if _, err := s.ensureLocalBridgeKey(); err != nil {
		return ""
	}
	goos := s.cfg.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	if goos == "darwin" {
		return ""
	}
	return s.LocalBridgeURL()
}

// LocalBridgeURL returns the loopback-only WebSocket RPC URL used as a fallback for
// CODEX_APP_SERVER_WS_URL (and for backward compatibility with already-running ChatGPT.app)
// when LocalBridgePort > 0; returns "" when LocalBridgePort <= 0 (keeping unit tests 100% isolated).
func (s *Service) LocalBridgeURL() string {
	if s == nil || s.cfg.LocalBridgePort <= 0 {
		return ""
	}
	tok, err := s.ensureLocalBridgeKey()
	if err != nil || len(tok) != 64 {
		return ""
	}
	// Wildcard listeners keep the IPv4 default. Never publish a bridge
	// credential on a non-loopback address, even for a LAN-only bind.
	host := "127.0.0.1"
	if ip := net.ParseIP(strings.Trim(s.cfg.LocalBridgeHost, "[]")); ip.Equal(net.IPv6loopback) {
		host = "::1"
	}
	return "ws" + "://" + net.JoinHostPort(host, strconv.Itoa(s.cfg.LocalBridgePort)) + LocalBridgePathPrefix + tok
}

func isStrictDirectLoopback(r *http.Request) bool {
	if r == nil {
		return false
	}
	remoteHost, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return false
	}
	ip := net.ParseIP(strings.Trim(remoteHost, "[]"))
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	for _, hdr := range forbiddenBridgeProxyHeaders {
		if len(r.Header.Values(hdr)) > 0 {
			return false
		}
	}
	rawHost := strings.TrimSpace(r.Host)
	if rawHost == "" {
		return false
	}
	hostOnly := rawHost
	if h, _, splitErr := net.SplitHostPort(rawHost); splitErr == nil {
		hostOnly = h
	}
	hostOnly = strings.ToLower(strings.Trim(hostOnly, "[]"))
	switch hostOnly {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

func headerHasTokenFold(h http.Header, key, want string) bool {
	for _, raw := range h.Values(key) {
		for _, part := range strings.Split(raw, ",") {
			if strings.EqualFold(strings.TrimSpace(part), want) {
				return true
			}
		}
	}
	return false
}

// HandleLocalDaemonWSBridge securely bridges loopback ChatGPT.app CODEX_APP_SERVER_WS_URL
// WebSocket connections directly to the shared Unix Domain Socket `/rpc` endpoint.
func (s *Service) HandleLocalDaemonWSBridge(w http.ResponseWriter, r *http.Request) {
	if s == nil {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}
	// Guard 1: Strictly GET + Upgrade: websocket
	if r.Method != http.MethodGet || !headerHasTokenFold(r.Header, "Upgrade", "websocket") {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	// Guard 2: Strictly direct loopback socket with zero proxy/tunnel forwarding headers and loopback Host
	if !isStrictDirectLoopback(r) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	// Guard 3: Constant-time verification of persisted 64-char hex secret token (never logged)
	if !strings.HasPrefix(r.URL.Path, LocalBridgePathPrefix) {
		http.NotFound(w, r)
		return
	}
	gotToken := strings.TrimPrefix(r.URL.Path, LocalBridgePathPrefix)
	if strings.ContainsRune(gotToken, '/') {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	wantToken, err := s.ensureLocalBridgeKey()
	if err != nil || len(wantToken) != 64 || len(gotToken) != 64 ||
		subtle.ConstantTimeCompare([]byte(strings.ToLower(gotToken)), []byte(wantToken)) != 1 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// Guard 4: Dial shared Unix Domain Socket (auto-ensuring daemon ready if needed) & hijack full-duplex TCP <-> Unix stream
	sockPath := ControlSocketPath(s.codexHome())
	if sockPath == "" {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}
	s.mu.RLock()
	customDialer := s.cfg.UnixSocketDialer
	s.mu.RUnlock()

	dialDaemonUnix := func(ctx context.Context) (net.Conn, error) {
		if customDialer != nil {
			dCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return customDialer(dCtx, sockPath)
		}
		targetSock := sockPath
		if resolved, rErr := filepath.EvalSymlinks(sockPath); rErr == nil && strings.TrimSpace(resolved) != "" {
			targetSock = resolved
		}
		return net.DialTimeout("unix", targetSock, 5*time.Second)
	}

	upConn, dialErr := dialDaemonUnix(r.Context())
	if dialErr != nil && customDialer == nil {
		if _, _, _, readyErr := s.ensureDaemonReady(r.Context(), false); readyErr == nil {
			upConn, dialErr = dialDaemonUnix(r.Context())
		}
	}
	if dialErr != nil || upConn == nil {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upConn.Close()
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	clientConn, clientBuf, hErr := hj.Hijack()
	if hErr != nil {
		_ = upConn.Close()
		return
	}

	_ = clientConn.SetDeadline(time.Time{})
	_ = upConn.SetDeadline(time.Time{})

	var reqBuf bytes.Buffer
	reqBuf.WriteString("GET /rpc HTTP/1.1\r\nHost: localhost\r\n")
	for _, hk := range []string{
		"Upgrade",
		"Connection",
		"Sec-WebSocket-Key",
		"Sec-WebSocket-Version",
		"Sec-WebSocket-Extensions",
		"Sec-WebSocket-Protocol",
	} {
		for _, hv := range r.Header.Values(hk) {
			cleanV := strings.ReplaceAll(strings.ReplaceAll(hv, "\r", ""), "\n", "")
			if cleanV != "" {
				reqBuf.WriteString(hk + ": " + cleanV + "\r\n")
			}
		}
	}
	reqBuf.WriteString("\r\n")
	if clientBuf != nil && clientBuf.Reader != nil && clientBuf.Reader.Buffered() > 0 {
		buffered := make([]byte, clientBuf.Reader.Buffered())
		if n, _ := clientBuf.Reader.Read(buffered); n > 0 {
			reqBuf.Write(buffered[:n])
		}
	}

	_ = upConn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, wErr := upConn.Write(reqBuf.Bytes()); wErr != nil {
		_ = upConn.Close()
		_ = clientConn.Close()
		return
	}
	_ = upConn.SetWriteDeadline(time.Time{})

	s.bridgeActiveConns.Add(1)
	s.bridgeLastConnectedUnixMs.Store(time.Now().UnixMilli())
	s.broadcastStatusChanged()
	defer func() {
		s.bridgeActiveConns.Add(-1)
		s.broadcastStatusChanged()
	}()

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = upConn.Close()
			_ = clientConn.Close()
		})
	}
	defer closeBoth()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer closeBoth()
		_, _ = io.Copy(upConn, clientConn)
	}()
	go func() {
		defer wg.Done()
		defer closeBoth()
		_, _ = io.Copy(clientConn, upConn)
	}()
	wg.Wait()
}
