package proxy

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/localtls"

	"github.com/gorilla/websocket"
)

var wsUpstreamNetDialContext = localtls.DialContext

// allowedOrigins holds trusted origins loaded from MULTIGRAVITY_ALLOWED_ORIGINS (or ALLOWED_ORIGINS).
// Format: comma-separated list of origins, e.g. "https://my-ddns.example.com,https://[2001:db8::1]:58900"
var allowedOrigins []string

func init() {
	origins := os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS")
	if origins == "" {
		origins = os.Getenv("ALLOWED_ORIGINS")
	}
	if origins != "" {
		for _, o := range strings.Split(origins, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				allowedOrigins = append(allowedOrigins, strings.ToLower(o))
			}
		}
	}
}

func isLoopbackHostname(h string) bool {
	if strings.EqualFold(h, "localhost") || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func loopbackOriginMatchesRequestPort(u *url.URL, requestHost string) bool {
	if requestHost == "" {
		return false
	}
	reqHostname, reqPort, err := net.SplitHostPort(requestHost)
	if err != nil {
		reqHostname = requestHost
		reqPort = ""
	}
	reqHostname = strings.Trim(reqHostname, "[]")
	if !isLoopbackHostname(reqHostname) {
		return false
	}
	originPort := u.Port()
	if reqPort != "" {
		if originPort == "" {
			if strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "wss") {
				originPort = "443"
			} else if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "ws") {
				originPort = "80"
			}
		}
		return originPort == reqPort
	}
	return originPort == "" ||
		(originPort == "80" && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "ws"))) ||
		(originPort == "443" && (strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "wss")))
}

// IsAllowedOrigin validates that an Origin header represents a trusted caller.
// It blocks Cross-Site WebSocket Hijacking (CSWSH) from malicious third-party websites.
func IsAllowedOrigin(origin string, requestHost string) bool {
	// Allow requests with no Origin header (native mobile apps, CLI, curl)
	if origin == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil {
		return false
	}

	originHost := strings.Trim(u.Hostname(), "[]")
	lowerOrigin := strings.ToLower(origin)

	// 1. Loopback addresses (must match requestHost's loopback port unless explicitly listed in ALLOWED_ORIGINS)
	if isLoopbackHostname(originHost) && loopbackOriginMatchesRequestPort(u, requestHost) {
		return true
	}

	// 2. Configured host / DDNS / Public URL domains from environment
	var trustedHosts []string
	if dh := strings.TrimSpace(os.Getenv("DDNS_HOST")); dh != "" {
		trustedHosts = append(trustedHosts, strings.ToLower(dh))
	}
	if gh := strings.TrimSpace(os.Getenv("MULTIGRAVITY_HOST")); gh != "" {
		trustedHosts = append(trustedHosts, strings.ToLower(gh))
	} else if gh := strings.TrimSpace(os.Getenv("GATEWAY_HOST")); gh != "" {
		trustedHosts = append(trustedHosts, strings.ToLower(gh))
	}
	for _, pubEnv := range []string{"MULTIGRAVITY_PUBLIC_URL", "MGY_PUBLIC_URL", "PUBLIC_URL"} {
		if raw := strings.TrimSpace(os.Getenv(pubEnv)); raw != "" {
			if !strings.Contains(raw, "://") {
				raw = "https://" + raw
			}
			if pu, pErr := url.Parse(raw); pErr == nil && pu.Hostname() != "" {
				pubOrigin := strings.ToLower(pu.Scheme + "://" + pu.Host)
				if lowerOrigin == pubOrigin {
					return true
				}
				trustedHosts = append(trustedHosts, strings.ToLower(strings.Trim(pu.Hostname(), "[]")))
			}
		}
	}

	for _, th := range trustedHosts {
		if originHost == th || strings.HasSuffix(originHost, "."+th) {
			return true
		}
	}

	// 4. Check explicitly configured allowed origins (MULTIGRAVITY_ALLOWED_ORIGINS / ALLOWED_ORIGINS env var, checked dynamically for hot-reload)
	for _, allowed := range allowedOrigins {
		if lowerOrigin == allowed || strings.HasPrefix(lowerOrigin, allowed+":") {
			return true
		}
	}
	for _, envName := range []string{"MULTIGRAVITY_ALLOWED_ORIGINS", "ALLOWED_ORIGINS"} {
		for _, item := range strings.Split(os.Getenv(envName), ",") {
			allowed := strings.ToLower(strings.TrimRight(strings.TrimSpace(item), "/"))
			if allowed != "" && (lowerOrigin == allowed || strings.HasPrefix(lowerOrigin, allowed+":")) {
				return true
			}
		}
	}

	// 5. Match requestHost ONLY IF requestHost itself is a verified private/loopback/Tailscale/mDNS host or configured domain
	if requestHost != "" {
		reqHostname, reqPort, err := net.SplitHostPort(requestHost)
		if err != nil {
			reqHostname = requestHost
			reqPort = ""
		}
		reqHostname = strings.Trim(reqHostname, "[]")
		lowerReqHostname := strings.ToLower(reqHostname)

		isSafeReqHost := false
		if lowerReqHostname == "localhost" || lowerReqHostname == "127.0.0.1" || lowerReqHostname == "::1" ||
			strings.HasSuffix(lowerReqHostname, ".local") || strings.HasSuffix(lowerReqHostname, ".ts.net") {
			isSafeReqHost = true
		} else if ip := net.ParseIP(reqHostname); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || auth.IsTailscaleCGNATIP(ip)) {
			isSafeReqHost = true
		} else {
			for _, th := range trustedHosts {
				if lowerReqHostname == th || strings.HasSuffix(lowerReqHostname, "."+th) {
					isSafeReqHost = true
					break
				}
			}
		}

		if isSafeReqHost {
			if strings.EqualFold(originHost, reqHostname) {
				originPort := u.Port()
				if originPort == "" {
					if strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "wss") {
						originPort = "443"
					} else {
						originPort = "80"
					}
				}
				if reqPort == "" {
					if originPort == "80" || originPort == "443" {
						return true
					}
				} else if originPort == reqPort {
					return true
				}
			}
		}
	}

	return false
}

// HasBrowserFingerprint detects whether an incoming HTTP request originates from a standard web browser.
// Standard web browsers compliant with RFC 6455 MUST include an Origin header during WebSocket handshakes.
func HasBrowserFingerprint(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Sec-Fetch-Mode") != "" || r.Header.Get("Sec-Fetch-Dest") != "" {
		return true
	}
	ua := r.Header.Get("User-Agent")
	if strings.Contains(ua, "Mozilla/") && !strings.Contains(ua, "Antigravity") && !strings.Contains(ua, "CFNetwork") && !strings.Contains(ua, "Darwin") {
		return true
	}
	return false
}

// CheckWebSocketOrigin validates the Origin of an incoming WebSocket upgrade request.
func CheckWebSocketOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		if HasBrowserFingerprint(r) {
			slog.Warn(fmt.Sprintf("[WS] Rejected WebSocket connection: missing Origin header from browser client (host: %s, UA: %s)", r.Host, r.Header.Get("User-Agent")))
			return false
		}
		return true
	}
	effHost := auth.EffectiveRequestHost(r)
	if IsAllowedOrigin(origin, r.Host) || (effHost != "" && effHost != r.Host && IsAllowedOrigin(origin, effHost)) {
		return true
	}
	// Support custom reverse-proxy domains (Nginx / Caddy / Traefik) with strict same-origin verification
	// so users behind their own reverse proxy do not get 403 CSWSH false-positives while cross-site attacks remain blocked.
	if auth.IsProxiedRequest(r) && auth.CookieWSOriginOK(r) {
		return true
	}
	slog.Warn(fmt.Sprintf("[WS] Rejected WebSocket connection from untrusted origin: %s (host: %s, effective_host: %s)", origin, r.Host, effHost))
	return false
}

var proxyWriteBufferPool = &sync.Pool{}

var upgrader = websocket.Upgrader{
	ReadBufferSize:    131072, // 128KB (was 32KB)
	WriteBufferSize:   131072, // 128KB (was 32KB)
	WriteBufferPool:   proxyWriteBufferPool,
	CheckOrigin:       CheckWebSocketOrigin,
	EnableCompression: true, // PERF: permessage-deflate — reduces text/JSON WS bandwidth by 60-80%
}

// streamWriteBufferPool backs streamUpgrader's write buffers. gorilla borrows a buffer only while a
// message is being written, so an idle (or between-pushes) stream connection holds no write buffer.
// Pools must not be shared between upgraders with different WriteBufferSize.
var streamWriteBufferPool = &sync.Pool{}

// streamUpgrader serves the per-cascade stream (HandleCascadeStream). Unlike the proxy/mux upgrader
// it neither carries bulk data nor receives anything but control frames from clients, so it uses
// small buffers: payloads larger than the write buffer are simply split across frames, which every
// client (browsers, OkHttp, NWConnection) reassembles transparently.
var streamUpgrader = websocket.Upgrader{
	ReadBufferSize:    4096,
	WriteBufferSize:   32 * 1024,
	WriteBufferPool:   streamWriteBufferPool,
	CheckOrigin:       CheckWebSocketOrigin,
	EnableCompression: true,
}

// sanitizeWebSocketHeaders normalizes HTTP headers required for WebSocket upgrade.
// Reverse proxies (e.g. Cloudflare Tunnel, Nginx, ALB) or HTTP/2 gateways often:
// 1. Join duplicate Sec-WebSocket-Key headers into a comma-separated list (e.g. "key1, key2")
// 2. Omit or strip Sec-WebSocket-Key when converting from HTTP/2 Extended CONNECT (RFC 8441)
// 3. Add surrounding quotes or spaces
// This function ensures RFC 6455 compliance before passing the request to Gorilla WebSocket.
func sanitizeWebSocketHeaders(r *http.Request) {
	// 1. Normalize 'Connection' header to ensure it contains 'upgrade'
	conn := r.Header.Get("Connection")
	if !strings.Contains(strings.ToLower(conn), "upgrade") {
		r.Header.Set("Connection", "Upgrade")
	}

	// 2. Normalize 'Upgrade' header to ensure it contains 'websocket'
	up := r.Header.Get("Upgrade")
	if !strings.Contains(strings.ToLower(up), "websocket") {
		r.Header.Set("Upgrade", "websocket")
	}

	// 3. Normalize 'Sec-WebSocket-Version'
	if r.Header.Get("Sec-Websocket-Version") == "" {
		r.Header.Set("Sec-Websocket-Version", "13")
	}

	// 4. Normalize 'Sec-WebSocket-Key'
	// Extract candidate keys from all header entries and comma-separated tokens
	var validKey string
	for k, vv := range r.Header {
		if strings.EqualFold(k, "Sec-WebSocket-Key") {
			for _, rawHeader := range vv {
				for _, part := range strings.Split(rawHeader, ",") {
					candidate := strings.TrimSpace(part)
					candidate = strings.Trim(candidate, "\"")
					if decoded, err := base64.StdEncoding.DecodeString(candidate); err == nil && len(decoded) == 16 {
						validKey = candidate
						break
					}
				}
				if validKey != "" {
					break
				}
			}
		}
		if validKey != "" {
			break
		}
	}

	// If no valid 16-byte base64 key was found (e.g. stripped by an HTTP/2 proxy),
	// generate a compliant RFC 6455 16-byte nonce so the handshake completes cleanly.
	if validKey == "" {
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err == nil {
			validKey = base64.StdEncoding.EncodeToString(nonce)
		} else {
			validKey = "dGhlIHNhbXBsZSBub25jZQ==" // fallback RFC 6455 example nonce
		}
	}

	// Remove any duplicate or unconventional cased keys and set standard canonical key
	var toDelete []string
	for k := range r.Header {
		if strings.EqualFold(k, "Sec-WebSocket-Key") {
			toDelete = append(toDelete, k)
		}
	}
	for _, k := range toDelete {
		delete(r.Header, k)
	}
	r.Header.Set("Sec-Websocket-Key", validKey)
}

// isWSUpgradeRequest reports whether r carries WebSocket upgrade indicators rather than being
// a plain HTTP GET/HEAD health-priming fetch (e.g. Antigravity desktop main.js priming probe).
func isWSUpgradeRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.Method == http.MethodConnect {
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") {
		return true
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key")) != "" ||
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")), "websocket") {
		return true
	}
	return false
}

// HandleWebSocket handles client WebSocket connections and proxies to upstream language_server.
func (p *Proxy) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	cur := p.insp.Current()
	if cur == nil || !cur.IsHealthy {
		http.Error(w, "Antigravity language_server unavailable", http.StatusServiceUnavailable)
		return
	}

	// Desktop workbench main.js sends a plain HTTP GET priming fetch to https://<host>/connect-websocket
	// before redialing wss:// after a disconnect and aborts redial unless priming returns 2xx.
	// Respond 200 OK without fabricating WebSocket upgrade headers or attempting hijack.
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !isWSUpgradeRequest(r) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		return
	}

	sanitizeWebSocketHeaders(r)

	// Upgrade client connection
	clientConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[WS] Upgrade failed", "err", err)
		return
	}
	_ = clientConn.SetCompressionLevel(flate.BestSpeed)
	defer clientConn.Close()
	defer p.trackWSConn(clientConn)()
	defer p.registerActiveWS(r, func() { _ = clientConn.Close() })()

	// Dial upstream language_server
	upstreamURL := fmt.Sprintf("%s://127.0.0.1:%d/connect-websocket", cur.UpstreamWSScheme(), cur.Port)
	dialer := websocket.Dialer{
		NetDialContext:    wsUpstreamNetDialContext,
		TLSClientConfig:   localtls.ClientConfig(),
		NetDialTLSContext: localtls.DialTLSContext,
		HandshakeTimeout:  5 * time.Second,
		ReadBufferSize:    131072, // 128KB
		WriteBufferSize:   131072, // 128KB
		EnableCompression: false,  // PERF: disabled on loopback to eliminate redundant deflate/inflate CPU overhead
	}

	reqHeader := make(http.Header)
	reqHeader.Set("x-codeium-csrf-token", cur.CSRFToken)

	upstreamConn, resp, err := dialer.Dial(upstreamURL, reqHeader)
	if err != nil {
		slog.Warn(fmt.Sprintf("[WS] Upstream dial failed (%s)", upstreamURL), "err", err)
		if resp != nil {
			if resp.Body != nil {
				_ = resp.Body.Close()
			}
			slog.Info(fmt.Sprintf("[WS] Upstream response status: %d", resp.StatusCode))
		}
		clientConn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "Upstream connection failed"))
		return
	}
	defer upstreamConn.Close()
	defer p.trackWSConn(upstreamConn)()

	if pr, okPr := p.resolveLivePrincipal(r); !okPr {
		_ = clientConn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Unauthorized"))
		return
	} else if pr != nil && !pr.IsAdmin() {
		p.handleScopedNonAdminWebSocket(clientConn, upstreamConn, r, pr)
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)

	const wsTimeout = 60 * time.Second
	const maxWSMessageSize = 32 * 1024 * 1024 // 32MB safety ceiling against memory exhaustion (M-3)

	// Set up read limits, deadlines and pong handlers for both sides
	clientConn.SetReadLimit(maxWSMessageSize)
	clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
	clientConn.SetPongHandler(func(string) error {
		clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
		return nil
	})
	upstreamConn.SetReadLimit(maxWSMessageSize)
	upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))
	upstreamConn.SetPongHandler(func(string) error {
		upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))
		return nil
	})

	// Active server-side heartbeat ping to keep connections alive through reverse proxies
	stopHeartbeat := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopHeartbeat)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				_ = clientConn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
				_ = upstreamConn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
			}
		}
	}()

	const wsWriteChunkTimeout = 10 * time.Second

	type wsPendingSend struct {
		seq           uint64
		streamID      string
		cascadeID     string
		payloadHead   []byte
		preSnap       PreSendDraftSnapshot
		preserveDraft bool
		stagedPayload map[string]interface{}
	}
	var (
		clientWriteMu  sync.Mutex
		pendingSendMu  sync.Mutex
		pendingSendSeq uint64
		pendingSends   []wsPendingSend
	)
	enqueuePendingSend := func(streamID, cid string, head []byte, staged map[string]interface{}) uint64 {
		if cid == "" {
			return 0
		}
		headCopy := append([]byte(nil), head...)
		extraScope := extractJSONStringField(headCopy, "draftScopeKey")
		sentText := extractSentTextFromJSONPayload(headCopy)
		preserve := isPreservedToolCommandText(sentText)
		// Trust only a complete start envelope. A stream ID, the current
		// server revision or a matching message alone never proves ownership.
		var env struct {
			Headers map[string]json.RawMessage `json:"headers"`
			Payload json.RawMessage            `json:"payload"`
		}
		envOK := json.Unmarshal(headCopy, &env) == nil
		if envOK {
			if extractWSHeaderValue(env.Headers, HeaderMgyDraftPreserveDraft) == "1" ||
				extractWSHeaderValue(env.Headers, "X-Mgy-Preserve-Draft") == "1" {
				preserve = true
			}
			extraScope = firstNonEmpty(extractWSHeaderValue(env.Headers, HeaderMgyDraftScope), extraScope)
		}
		var preSnap PreSendDraftSnapshot
		if preserve {
			p.ProtectDraftForPreservedToolOp(cid, extraScope, time.Now().UnixMilli())
		} else if envOK && len(env.Payload) > 0 {
			baseRevRaw := extractWSHeaderValue(env.Headers, HeaderMgyDraftBaseRev)
			rev, err := strconv.ParseUint(baseRevRaw, 10, 64)
			excl := extractWSHeaderValue(env.Headers, HeaderMgyDraftExclusiveScope) == "1"
			originWriter := extractWSHeaderValue(env.Headers, HeaderMgyDraftOriginWriter)
			preSnap = p.CapturePreSendDraftSnapshotForNode(p.sendTargetNodeScope(r), cid, extraScope,
				excl, rev, baseRevRaw != "" && err == nil, originWriter)
			if hasWSHeaderCI(env.Headers, HeaderMgyDraftSentAttachments) {
				rawSentAtts := extractWSHeaderValue(env.Headers, HeaderMgyDraftSentAttachments)
				preSnap.SentAttachmentIDs = ParseSentAttachmentIDsHeader(rawSentAtts)
				preSnap.HasSentAttachmentIDs = true
			}
			if syncedHash := strings.ToLower(strings.TrimSpace(extractWSHeaderValue(env.Headers, HeaderMgyDraftSyncedTextHash))); syncedHash != "" {
				preSnap.SyncedTextHash = syncedHash
			}
			if preSeqRaw := extractWSHeaderValue(env.Headers, HeaderMgyDraftPreSubmitSeq); preSeqRaw != "" {
				if parsedSeq, seqErr := strconv.ParseUint(preSeqRaw, 10, 64); seqErr == nil && parsedSeq > 0 {
					preSnap.PreSubmitMaxClientSeq = parsedSeq
				}
			}
			headCopy = env.Payload
		}
		pendingSendMu.Lock()
		pendingSendSeq++
		seq := pendingSendSeq
		if len(pendingSends) >= 32 {
			pendingSends = pendingSends[1:]
		}
		pendingSends = append(pendingSends, wsPendingSend{
			seq:           seq,
			streamID:      streamID,
			cascadeID:     cid,
			payloadHead:   headCopy,
			preSnap:       preSnap,
			preserveDraft: preserve,
			stagedPayload: staged,
		})
		pendingSendMu.Unlock()
		return seq
	}
	discardPendingSend := func(seq uint64) {
		if seq == 0 {
			return
		}
		var droppedStaged map[string]interface{}
		pendingSendMu.Lock()
		for i, ps := range pendingSends {
			if ps.seq == seq {
				droppedStaged = ps.stagedPayload
				pendingSends = append(pendingSends[:i], pendingSends[i+1:]...)
				break
			}
		}
		pendingSendMu.Unlock()
		if droppedStaged != nil {
			cleanupStagedMediaPaths(droppedStaged)
		}
	}
	confirmOrAbortPendingSend := func(msgType int, respHead []byte) {
		info := inspectUpstreamWSFrame(msgType, respHead)

		pendingSendMu.Lock()
		if len(pendingSends) == 0 {
			pendingSendMu.Unlock()
			return
		}
		idx := -1
		if info.streamID != "" {
			// JSON /connect-websocket multiplexed frame: strictly match by streamId and
			// ONLY complete on an explicit terminal frame (end/done/flags==2) or error frame
			// (never on headers, data, heartbeat, or clean close before end).
			for i, ps := range pendingSends {
				if ps.streamID == info.streamID {
					idx = i
					break
				}
			}
			if idx < 0 || !info.isTerminal {
				pendingSendMu.Unlock()
				return
			}
		} else {
			if info.isControlFrame || (info.frameType == "data" && !info.isErr) {
				pendingSendMu.Unlock()
				return
			}
			// Legacy / binary non-multiplexed frame fallback:
			// 1) Prefer an explicit cascadeId match in respHead.
			if len(respHead) > 0 {
				for i, ps := range pendingSends {
					if ps.streamID == "" && ps.cascadeID != "" && bytes.Contains(respHead, []byte(ps.cascadeID)) {
						idx = i
						break
					}
				}
			}
			// 2) If respHead did not echo cascadeId, NEVER match heartbeats or generic {"ok":true} frames;
			//    only match a sole streamId-less pending send on a binary ConnectRPC response or explicit
			//    RPC terminal/result/error frame that carries no conflicting cascadeId.
			if idx < 0 && len(respHead) > 0 {
				respCascadeID := extractCascadeIDFromBinaryBody(respHead)
				if respCascadeID == "" {
					respCascadeID = extractJSONStringField(respHead, "cascadeId")
				}
				if respCascadeID == "" {
					respCascadeID = extractJSONStringField(respHead, "cascade_id")
				}
				soleLegacyIdx := -1
				legacyCount := 0
				if respCascadeID == "" {
					for i, ps := range pendingSends {
						if ps.streamID == "" {
							legacyCount++
							soleLegacyIdx = i
						}
					}
				}
				if legacyCount == 1 && (msgType == websocket.BinaryMessage || info.isTerminal || info.hasExplicitResult || info.isErr) {
					idx = soleLegacyIdx
				}
			}
			if idx < 0 {
				pendingSendMu.Unlock()
				return
			}
		}
		ps := pendingSends[idx]
		pendingSends = append(pendingSends[:idx], pendingSends[idx+1:]...)
		pendingSendMu.Unlock()

		if info.isErr {
			if ps.stagedPayload != nil {
				cleanupStagedMediaPaths(ps.stagedPayload)
			}
			slog.Warn("[WS] SendUserCascadeMessage received upstream error frame; preserving draft", "cascadeId", shortCascadeID(ps.cascadeID))
			return
		}
		if ps.preserveDraft {
			p.ProtectDraftForPreservedToolOp(ps.cascadeID, "", time.Now().UnixMilli())
			return
		}
		p.MarkDraftSentFromWS(ps.preSnap, ps.payloadHead)
	}

	// Pump: Client -> Upstream (streaming — avoids loading full messages into memory)
	go func() {
		defer wg.Done()
		defer closeBoth()
		const initialMethodScanBytes = 4096
		const maxHeaderStripPrefixBytes = 65536
		const maxWSAttachmentRewriteBytes = 32 << 20
		for {
			msgType, r, err := clientConn.NextReader()
			if err != nil {
				break
			}
			clientConn.SetReadDeadline(time.Now().Add(wsTimeout))

			var w io.WriteCloser
			ensureUpstreamWriter := func() error {
				if w != nil {
					return nil
				}
				_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				var wErr error
				w, wErr = upstreamConn.NextWriter(msgType)
				return wErr
			}
			if msgType != websocket.TextMessage {
				if err := ensureUpstreamWriter(); err != nil {
					break
				}
			}

			buf := GetLargeBuffer()
			rawBuf := buf.Bytes()[:cap(buf.Bytes())]
			var scanBuf []byte
			var outPrefixBuf []byte
			prefixFlushed := msgType != websocket.TextMessage
			var jsonScrubber *wsInlineMediaStreamScrubber
			isSendMsg := false
			var sentCascadeID string
			var copyErr error
			rewriteAttachmentsMode := false
			rewriteTooLarge := false
			var fullRewriteBuf []byte

			for {
				n, readErr := r.Read(rawBuf)
				if n > 0 {
					chunk := rawBuf[:n]
					if rewriteAttachmentsMode {
						if len(fullRewriteBuf)+len(chunk) <= maxWSAttachmentRewriteBytes {
							fullRewriteBuf = append(fullRewriteBuf, chunk...)
						} else {
							// Compression can expand past the wire limit. Never strip an explicit
							// upload request and then deliver only its text to the language server.
							if containsFoldASCII(fullRewriteBuf, HeaderMgyDraftAttachIDs) {
								rewriteTooLarge = true
								break
							}
							// Legacy envelopes without a gateway upload keep streaming passthrough.
							rewriteAttachmentsMode = false
							cleaned := stripPrivateMgyWSHeaders(fullRewriteBuf)
							fullRewriteBuf = nil
							if wErr := ensureUpstreamWriter(); wErr != nil {
								copyErr = wErr
								break
							}
							_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
							if _, wErr := w.Write(cleaned); wErr != nil {
								copyErr = wErr
								break
							}
							_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
							if _, wErr := w.Write(chunk); wErr != nil {
								copyErr = wErr
								break
							}
							prefixFlushed = true
						}
						if readErr != nil {
							if readErr != io.EOF {
								copyErr = readErr
							}
							break
						}
						continue
					}
					if !isSendMsg && len(scanBuf) < initialMethodScanBytes {
						room := initialMethodScanBytes - len(scanBuf)
						take := n
						if take > room {
							take = room
						}
						scanBuf = append(scanBuf, chunk[:take]...)
						if bytes.Contains(scanBuf, []byte("SendUserCascadeMessage")) {
							isSendMsg = true
							trimmed := bytes.TrimLeft(scanBuf, " \t\r\n")
							if len(trimmed) > 0 && trimmed[0] == '{' {
								jsonScrubber = newWSInlineMediaStreamScrubber(maxBinaryCascadeIDScanBytes)
								jsonScrubber.Write(scanBuf)
								if n > take {
									jsonScrubber.Write(chunk[take:])
								}
							}
							// Capture any remaining bytes from this chunk up to 64 KB.
							if n > take && len(scanBuf) < maxBinaryCascadeIDScanBytes {
								extraRoom := maxBinaryCascadeIDScanBytes - len(scanBuf)
								extra := chunk[take:]
								if len(extra) > extraRoom {
									extra = extra[:extraRoom]
								}
								scanBuf = append(scanBuf, extra...)
							}
						}
					} else if isSendMsg {
						if jsonScrubber != nil {
							jsonScrubber.Write(chunk)
						}
						if len(scanBuf) < maxBinaryCascadeIDScanBytes {
							room := maxBinaryCascadeIDScanBytes - len(scanBuf)
							take := n
							if take > room {
								take = room
							}
							scanBuf = append(scanBuf, chunk[:take]...)
						}
					}
					if isSendMsg && sentCascadeID == "" {
						sentCascadeID = extractCascadeIDFromBinaryBody(scanBuf)
						if sentCascadeID == "" && jsonScrubber != nil {
							sentCascadeID = extractCascadeIDFromBinaryBody(jsonScrubber.Bytes())
						}
					}
					if !prefixFlushed {
						room := maxHeaderStripPrefixBytes - len(outPrefixBuf)
						if len(chunk) <= room {
							outPrefixBuf = append(outPrefixBuf, chunk...)
							if len(outPrefixBuf) == maxHeaderStripPrefixBytes {
								if isSendMsg && wsPrefixNeedsAttachmentRewrite(outPrefixBuf) {
									rewriteAttachmentsMode = true
									fullRewriteBuf = outPrefixBuf
									outPrefixBuf = nil
								} else {
									cleaned := stripPrivateMgyWSHeaders(outPrefixBuf)
									if wErr := ensureUpstreamWriter(); wErr != nil {
										copyErr = wErr
										break
									}
									_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
									if _, wErr := w.Write(cleaned); wErr != nil {
										copyErr = wErr
										break
									}
									prefixFlushed = true
									outPrefixBuf = nil
								}
							}
						} else {
							outPrefixBuf = append(outPrefixBuf, chunk[:room]...)
							if isSendMsg && wsPrefixNeedsAttachmentRewrite(outPrefixBuf) && len(outPrefixBuf)+len(chunk[room:]) <= maxWSAttachmentRewriteBytes {
								rewriteAttachmentsMode = true
								fullRewriteBuf = append(outPrefixBuf, chunk[room:]...)
								outPrefixBuf = nil
							} else {
								cleaned := stripPrivateMgyWSHeaders(outPrefixBuf)
								if wErr := ensureUpstreamWriter(); wErr != nil {
									copyErr = wErr
									break
								}
								_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
								if _, wErr := w.Write(cleaned); wErr != nil {
									copyErr = wErr
									break
								}
								prefixFlushed = true
								outPrefixBuf = nil
								_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
								if _, wErr := w.Write(chunk[room:]); wErr != nil {
									copyErr = wErr
									break
								}
							}
						}
					} else {
						if wErr := ensureUpstreamWriter(); wErr != nil {
							copyErr = wErr
							break
						}
						_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
						if _, wErr := w.Write(chunk); wErr != nil {
							copyErr = wErr
							break
						}
					}
				}
				if readErr != nil {
					if readErr != io.EOF {
						copyErr = readErr
					}
					break
				}
			}
			PutLargeBuffer(buf)

			if copyErr == nil && !rewriteAttachmentsMode && !prefixFlushed && len(outPrefixBuf) > 0 && isSendMsg && wsPrefixNeedsAttachmentRewrite(outPrefixBuf) {
				rewriteAttachmentsMode = true
				fullRewriteBuf = outPrefixBuf
				outPrefixBuf = nil
			}

			var stagedPayloadForCleanup map[string]interface{}
			var rewrittenScanPayload []byte
			if copyErr == nil && rewriteAttachmentsMode && len(fullRewriteBuf) > 0 {
				var rewritten, scanPayload []byte
				var stagedMap map[string]any
				var rwStreamID, rwCascadeID string
				var attCount int
				var rwErr error
				if rewriteTooLarge {
					rwStreamID = extractJSONStringField(fullRewriteBuf, "streamId")
					rwErr = fmt.Errorf("含附件的消息超过 32 MiB，请拆分后重试")
				} else {
					rewritten, scanPayload, stagedMap, rwStreamID, rwCascadeID, attCount, rwErr = rewriteWSFrameAttachments(fullRewriteBuf)
				}
				if rwErr != nil {
					slog.Warn("[WS] SendUserCascadeMessage attachment expansion failed",
						"cascadeId", shortCascadeID(firstNonEmpty(rwCascadeID, sentCascadeID)),
						"err", rwErr)
					if rwStreamID != "" {
						errFrame, _ := json.Marshal(map[string]interface{}{
							"streamId": rwStreamID,
							"type":     "end",
							"status":   http.StatusBadRequest,
							"error": map[string]interface{}{
								"code":    "invalid_argument",
								"message": rwErr.Error(),
							},
						})
						clientWriteMu.Lock()
						_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
						writeErr := clientConn.WriteMessage(websocket.TextMessage, errFrame)
						clientWriteMu.Unlock()
						if writeErr != nil {
							break
						}
					} else {
						// No stream to notify. A silent drop leaves the caller waiting forever.
						break
					}
					continue
				}
				if attCount > 0 {
					slog.Info("[WS] Expanded gateway attachments for SendUserCascadeMessage",
						"cascadeId", shortCascadeID(firstNonEmpty(rwCascadeID, sentCascadeID)),
						"attachments", attCount)
				}
				if rwCascadeID != "" {
					sentCascadeID = rwCascadeID
				}
				stagedPayloadForCleanup = stagedMap
				rewrittenScanPayload = scanPayload
				if wErr := ensureUpstreamWriter(); wErr != nil {
					if stagedPayloadForCleanup != nil {
						cleanupStagedMediaPaths(stagedPayloadForCleanup)
					}
					break
				}
				_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				if _, wErr := w.Write(rewritten); wErr != nil {
					copyErr = wErr
				}
				prefixFlushed = true
			} else if copyErr == nil && !prefixFlushed && len(outPrefixBuf) > 0 {
				cleaned := stripPrivateMgyWSHeaders(outPrefixBuf)
				if wErr := ensureUpstreamWriter(); wErr != nil {
					break
				}
				_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				if _, wErr := w.Write(cleaned); wErr != nil {
					copyErr = wErr
				}
				prefixFlushed = true
				outPrefixBuf = nil
			}
			var queuedSeq uint64
			if copyErr == nil && isSendMsg {
				effectiveScan := scanBuf
				if len(rewrittenScanPayload) > 0 {
					effectiveScan = rewrittenScanPayload
				} else if jsonScrubber != nil && !jsonScrubber.truncated && len(jsonScrubber.Bytes()) > 0 {
					effectiveScan = jsonScrubber.Bytes()
				}
				if sentCascadeID == "" {
					sentCascadeID = extractCascadeIDFromBinaryBody(effectiveScan)
				}
				sentStreamID := extractJSONStringField(effectiveScan, "streamId")
				if sentCascadeID != "" {
					// Enqueue BEFORE w.Close() flushes the final WebSocket frame upstream so a fast
					// loopback response frame can never arrive before pendingSends records the streamId.
					queuedSeq = enqueuePendingSend(sentStreamID, sentCascadeID, effectiveScan, stagedPayloadForCleanup)
				}
			}
			if w != nil {
				_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				if closeErr := w.Close(); closeErr != nil || copyErr != nil {
					discardPendingSend(queuedSeq)
					if queuedSeq == 0 && stagedPayloadForCleanup != nil {
						cleanupStagedMediaPaths(stagedPayloadForCleanup)
					}
					break
				}
			} else if copyErr != nil {
				if stagedPayloadForCleanup != nil {
					cleanupStagedMediaPaths(stagedPayloadForCleanup)
				}
				break
			}
		}
	}()

	// Pump: Upstream -> Client (streaming with smart small-message normalization)
	go func() {
		defer wg.Done()
		defer closeBoth()

		const maxNormalizeSize = 128 * 128 * 8 // 128KB: only file tree/stat responses ever need FILE_TYPE_ enum normalization

		for {
			msgType, r, err := upstreamConn.NextReader()
			if err != nil {
				// Connection closed (normal or abnormal): NEVER mark unconfirmed pendingSends as sent!
				break
			}
			upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))

			// Fast path for non-text/binary control messages (if any)
			if msgType != websocket.TextMessage && msgType != websocket.BinaryMessage {
				clientWriteMu.Lock()
				_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				w, err := clientConn.NextWriter(msgType)
				if err != nil {
					clientWriteMu.Unlock()
					break
				}
				buf := GetLargeBuffer()
				dw := &deadlineRefreshingWriter{conn: clientConn, w: w, timeout: wsWriteChunkTimeout}
				_, copyErr := io.CopyBuffer(dw, r, buf.Bytes()[:cap(buf.Bytes())])
				PutLargeBuffer(buf)
				_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				closeErr := w.Close()
				clientWriteMu.Unlock()
				if closeErr != nil || copyErr != nil {
					break
				}
				continue
			}

			// Read up to maxNormalizeSize to determine if message needs normalization
			peekBuf := GetLargeBuffer()
			lr := io.LimitReader(r, maxNormalizeSize+1)
			_, readErr := peekBuf.ReadFrom(lr)
			if readErr != nil && readErr != io.EOF {
				PutLargeBuffer(peekBuf)
				break
			}

			if peekBuf.Len() <= maxNormalizeSize {
				confirmOrAbortPendingSend(msgType, peekBuf.Bytes())
				// Entire message fit within 128KB — check for FILE_TYPE_ enum strings
				raw := peekBuf.Bytes()
				clientWriteMu.Lock()
				_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
				if bytes.Contains(raw, []byte("FILE_TYPE_")) {
					norm := normalizeFileTypes(raw)
					PutLargeBuffer(peekBuf)
					writeErr := clientConn.WriteMessage(msgType, norm)
					clientWriteMu.Unlock()
					if writeErr != nil {
						break
					}
					continue
				}
				// Small message without FILE_TYPE_ — send directly
				writeErr := clientConn.WriteMessage(msgType, raw)
				clientWriteMu.Unlock()
				PutLargeBuffer(peekBuf)
				if writeErr != nil {
					break
				}
				continue
			}

			// Message is larger than 128KB: capture up to maxWSJSONInspectBytes when pendingSends exist
			// so oversized JSON terminal frames (>128KB) with trailing error fields are parsed completely.
			streamStart := time.Now()
			clientWriteMu.Lock()
			_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
			w, err := clientConn.NextWriter(msgType)
			if err != nil {
				clientWriteMu.Unlock()
				PutLargeBuffer(peekBuf)
				break
			}
			dw := &deadlineRefreshingWriter{conn: clientConn, w: w, timeout: wsWriteChunkTimeout}

			pendingSendMu.Lock()
			needFullInspect := len(pendingSends) > 0
			pendingSendMu.Unlock()
			var inspectCap bytes.Buffer
			if needFullInspect {
				_, _ = inspectCap.Write(peekBuf.Bytes())
			}

			// 1. Write the already-read prefix
			prefixLen := peekBuf.Len()
			if _, writeErr := dw.Write(peekBuf.Bytes()); writeErr != nil {
				PutLargeBuffer(peekBuf)
				w.Close()
				clientWriteMu.Unlock()
				break
			}
			PutLargeBuffer(peekBuf)

			// 2. Stream the rest directly from upstream reader to client writer with per-chunk deadline refresh
			var copyTarget io.Writer = dw
			if needFullInspect {
				copyTarget = io.MultiWriter(dw, &cappedBufferWriter{buf: &inspectCap, max: maxWSJSONInspectBytes + 1})
			}
			streamBuf := GetLargeBuffer()
			streamedBytes, copyErr := io.CopyBuffer(copyTarget, r, streamBuf.Bytes()[:cap(streamBuf.Bytes())])
			PutLargeBuffer(streamBuf)

			totalBytes := int64(prefixLen) + streamedBytes
			_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
			closeErr := w.Close()
			clientWriteMu.Unlock()
			if needFullInspect && closeErr == nil && copyErr == nil {
				confirmOrAbortPendingSend(msgType, inspectCap.Bytes())
			}
			slog.Info(fmt.Sprintf("[WS] Streamed large message: %d bytes (%.2f MB) in %v", totalBytes, float64(totalBytes)/(1024*1024), time.Since(streamStart)))
			if closeErr != nil || copyErr != nil {
				break
			}
		}
	}()

	wg.Wait()
}

func hasWSHeaderCI(headers map[string]json.RawMessage, name string) bool {
	if len(headers) == 0 || name == "" {
		return false
	}
	for k := range headers {
		if strings.EqualFold(strings.TrimSpace(k), name) {
			return true
		}
	}
	return false
}

func extractWSHeaderValue(headers map[string]json.RawMessage, name string) string {
	if len(headers) == 0 || name == "" {
		return ""
	}
	for k, raw := range headers {
		if !strings.EqualFold(strings.TrimSpace(k), name) || len(raw) == 0 {
			continue
		}
		var scalar string
		if json.Unmarshal(raw, &scalar) == nil {
			return strings.TrimSpace(scalar)
		}
		var arr []string
		if json.Unmarshal(raw, &arr) == nil {
			for _, item := range arr {
				if trimmed := strings.TrimSpace(item); trimmed != "" {
					return trimmed
				}
			}
			return ""
		}
	}
	return ""
}

func containsFoldASCII(haystack []byte, lowerNeedle string) bool {
	nLen := len(lowerNeedle)
	if nLen == 0 || len(haystack) < nLen {
		return false
	}
	limit := len(haystack) - nLen
	for i := 0; i <= limit; i++ {
		matched := true
		for j := 0; j < nLen; j++ {
			c := haystack[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != lowerNeedle[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func wsPrefixNeedsAttachmentRewrite(prefix []byte) bool {
	if len(prefix) == 0 {
		return false
	}
	trimmed := bytes.TrimLeft(prefix, " \t\r\n")
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	return containsFoldASCII(prefix, HeaderMgyDraftAttachIDs) || bytes.Contains(prefix, []byte(`"attachments"`))
}

// rewriteWSFrameAttachments parses a Connect-WebSocket SendUserCascadeMessage JSON frame,
// strips gateway-private X-Mgy-Draft-* headers, expands payload.attachments / X-Mgy-Draft-Attach-Ids
// via applyAttachmentsToMessage into staged native media[] URIs + host absolute-path blocks,
// and returns both the clean upstream frame and a scrubbed scan copy preserving original proof headers.
func rewriteWSFrameAttachments(raw []byte) (
	rewritten []byte,
	scanPayload []byte,
	stagedPayload map[string]interface{},
	streamID string,
	cascadeID string,
	attachedCount int,
	err error,
) {
	var frame map[string]json.RawMessage
	if uErr := json.Unmarshal(raw, &frame); uErr != nil {
		return stripPrivateMgyWSHeaders(raw), raw, nil, extractJSONStringField(raw, "streamId"), extractCascadeIDFromBinaryBody(raw), 0, nil
	}
	if rawSID, ok := frame["streamId"]; ok {
		_ = json.Unmarshal(rawSID, &streamID)
		streamID = strings.TrimSpace(streamID)
	}

	var origHeadersRaw json.RawMessage
	var headerAttachIDs []string
	strictHeaderAttach := false
	if rawHdrs, ok := frame["headers"]; ok {
		origHeadersRaw = append(json.RawMessage(nil), rawHdrs...)
		var hdrMap map[string]json.RawMessage
		if json.Unmarshal(rawHdrs, &hdrMap) == nil {
			if rawIDs := extractWSHeaderValue(hdrMap, HeaderMgyDraftAttachIDs); rawIDs != "" {
				strictHeaderAttach = true
				seen := map[string]bool{}
				for _, part := range strings.Split(rawIDs, ",") {
					id := strings.ToLower(strings.TrimSpace(part))
					if id != "" && !seen[id] {
						seen[id] = true
						headerAttachIDs = append(headerAttachIDs, id)
					}
				}
			}
			removed := false
			for hk := range hdrMap {
				low := strings.ToLower(strings.TrimSpace(hk))
				if strings.HasPrefix(low, "x-mgy-draft-") || low == "x-mgy-preserve-draft" {
					delete(hdrMap, hk)
					removed = true
				}
			}
			if removed {
				if cleanHdrs, mErr := json.Marshal(hdrMap); mErr == nil {
					frame["headers"] = cleanHdrs
				}
			}
		}
	}

	var payloadMap map[string]interface{}
	var origPayloadRaw json.RawMessage
	if rawPayload, ok := frame["payload"]; ok && len(rawPayload) > 0 {
		origPayloadRaw = append(json.RawMessage(nil), rawPayload...)
		dec := json.NewDecoder(bytes.NewReader(rawPayload))
		dec.UseNumber()
		if dec.Decode(&payloadMap) != nil {
			payloadMap = nil
		}
	}
	if payloadMap != nil {
		if cid, ok := payloadMap["cascadeId"].(string); ok {
			cascadeID = strings.TrimSpace(cid)
		}
		if cascadeID == "" {
			if cid, ok := payloadMap["cascade_id"].(string); ok {
				cascadeID = strings.TrimSpace(cid)
			}
		}
	}

	hasPayloadAttachments := false
	if payloadMap != nil {
		if list, ok := payloadMap["attachments"].([]interface{}); ok && len(list) > 0 {
			hasPayloadAttachments = true
		}
	}
	if strictHeaderAttach && (payloadMap == nil || len(headerAttachIDs) == 0) {
		return nil, nil, nil, streamID, cascadeID, 0, fmt.Errorf("附件消息缺少有效内容")
	}
	if strictHeaderAttach && hasPayloadAttachments {
		// Native attachments may precede the injected ones. All explicitly
		// requested IDs must still be represented after client-side merging.
		present := make(map[string]bool)
		for _, item := range payloadMap["attachments"].([]any) {
			id, _ := item.(string)
			if obj, ok := item.(map[string]any); ok {
				id, _ = obj["id"].(string)
			}
			present[strings.ToLower(strings.TrimSpace(id))] = true
		}
		for _, id := range headerAttachIDs {
			if !present[id] {
				return nil, nil, nil, streamID, cascadeID, 0, fmt.Errorf("消息附件列表不完整，请重试")
			}
		}
	}
	if payloadMap != nil && !hasPayloadAttachments && len(headerAttachIDs) > 0 {
		attObjs := make([]interface{}, 0, len(headerAttachIDs))
		for _, id := range headerAttachIDs {
			attObjs = append(attObjs, map[string]interface{}{"id": id})
		}
		payloadMap["attachments"] = attObjs
		hasPayloadAttachments = true
		if withAttsRaw, mErr := json.Marshal(payloadMap); mErr == nil {
			origPayloadRaw = withAttsRaw
		}
	}

	if payloadMap != nil && hasPayloadAttachments {
		if list, ok := payloadMap["attachments"].([]interface{}); ok {
			attachedCount = len(list)
		}
		_, attErr := applyAttachmentsToMessage(payloadMap)
		if attErr != nil {
			cleanupStagedMediaPaths(payloadMap)
			if strictHeaderAttach {
				return nil, nil, nil, streamID, cascadeID, 0, attErr
			}
			// Legacy/test frame without X-Mgy-Draft-Attach-Ids: fall back to header-stripped passthrough.
			slog.Warn("[WS] Skipping unresolved legacy payload.attachments", "cascadeId", shortCascadeID(cascadeID), "err", attErr)
			attachedCount = 0
		} else {
			stagedPayload = payloadMap
			if newPayloadRaw, mErr := json.Marshal(payloadMap); mErr == nil {
				frame["payload"] = newPayloadRaw
			}
		}
	}

	rewritten, mErr := json.Marshal(frame)
	if mErr != nil {
		if stagedPayload != nil {
			cleanupStagedMediaPaths(stagedPayload)
		}
		return stripPrivateMgyWSHeaders(raw), raw, nil, streamID, cascadeID, 0, nil
	}

	// Build a compact scan envelope preserving original X-Mgy-Draft-* proof headers
	// alongside the pre-expansion payload (original text + attachments[] IDs, large inlineData scrubbed)
	// so sentPayloadMatchesDraftWithSnapshot verifies exact textHash + attachment ID set.
	scanFrame := map[string]json.RawMessage{}
	if rawSID, ok := frame["streamId"]; ok {
		scanFrame["streamId"] = rawSID
	}
	if len(origHeadersRaw) > 0 {
		scanFrame["headers"] = origHeadersRaw
	}
	if len(origPayloadRaw) > 0 {
		scanFrame["payload"] = origPayloadRaw
	} else if rawPayload, ok := frame["payload"]; ok {
		scanFrame["payload"] = rawPayload
	}
	if scanRaw, sErr := json.Marshal(scanFrame); sErr == nil {
		scrubber := newWSInlineMediaStreamScrubber(maxBinaryCascadeIDScanBytes)
		scrubber.Write(scanRaw)
		scanPayload = scrubber.Bytes()
	} else {
		scanPayload = raw
	}
	return rewritten, scanPayload, stagedPayload, streamID, cascadeID, attachedCount, nil
}

// stripPrivateMgyWSHeaders removes gateway-private X-Mgy-Draft-* and X-Mgy-Preserve-Draft
// entries from the top-level "headers" JSON object of an outgoing /connect-websocket frame
// prefix without requiring the trailing payload (e.g. >200KB media[].inlineData) to be buffered.
func stripPrivateMgyWSHeaders(prefix []byte) []byte {
	if !containsFoldASCII(prefix, "x-mgy-") {
		return prefix
	}
	idx := 0
	for idx < len(prefix) && (prefix[idx] == ' ' || prefix[idx] == '\t' || prefix[idx] == '\r' || prefix[idx] == '\n') {
		idx++
	}
	if idx >= len(prefix) || prefix[idx] != '{' {
		return prefix
	}

	depth := 1
	inStr := false
	esc := false
	expectKey := true
	strStart := -1

	for i := idx + 1; i < len(prefix); i++ {
		c := prefix[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
				if depth == 1 && expectKey {
					rawKey := prefix[strStart : i+1]
					isHeadersKey := bytes.Equal(rawKey, []byte(`"headers"`))
					if !isHeadersKey && bytes.ContainsRune(rawKey, '\\') {
						var decodedKey string
						isHeadersKey = json.Unmarshal(rawKey, &decodedKey) == nil && decodedKey == "headers"
					}
					if isHeadersKey {
						j := i + 1
						for j < len(prefix) && (prefix[j] == ' ' || prefix[j] == '\t' || prefix[j] == '\r' || prefix[j] == '\n') {
							j++
						}
						if j >= len(prefix) || prefix[j] != ':' {
							return prefix
						}
						j++
						for j < len(prefix) && (prefix[j] == ' ' || prefix[j] == '\t' || prefix[j] == '\r' || prefix[j] == '\n') {
							j++
						}
						if j >= len(prefix) || prefix[j] != '{' {
							return prefix
						}
						hdrStart := j
						subDepth := 0
						subStr := false
						subEsc := false
						hdrEnd := -1
						for k := hdrStart; k < len(prefix); k++ {
							sc := prefix[k]
							if subStr {
								if subEsc {
									subEsc = false
									continue
								}
								if sc == '\\' {
									subEsc = true
									continue
								}
								if sc == '"' {
									subStr = false
								}
								continue
							}
							if sc == '"' {
								subStr = true
								continue
							}
							if sc == '{' {
								subDepth++
							} else if sc == '}' {
								subDepth--
								if subDepth == 0 {
									hdrEnd = k + 1
									break
								}
							}
						}
						if hdrEnd <= hdrStart {
							return prefix
						}
						var hdrMap map[string]json.RawMessage
						if json.Unmarshal(prefix[hdrStart:hdrEnd], &hdrMap) != nil {
							return prefix
						}
						removed := false
						for hk := range hdrMap {
							low := strings.ToLower(strings.TrimSpace(hk))
							if strings.HasPrefix(low, "x-mgy-draft-") || low == "x-mgy-preserve-draft" {
								delete(hdrMap, hk)
								removed = true
							}
						}
						if !removed {
							return prefix
						}
						rebuilt, err := json.Marshal(hdrMap)
						if err != nil {
							return prefix
						}
						out := make([]byte, 0, len(prefix)-(hdrEnd-hdrStart)+len(rebuilt))
						out = append(out, prefix[:hdrStart]...)
						out = append(out, rebuilt...)
						out = append(out, prefix[hdrEnd:]...)
						return out
					}
				}
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
			esc = false
			strStart = i
		case ':':
			if depth == 1 {
				expectKey = false
			}
		case ',':
			if depth == 1 {
				expectKey = true
			}
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth <= 0 {
				return prefix
			}
		}
	}
	return prefix
}

type deadlineRefreshingWriter struct {
	conn    *websocket.Conn
	w       io.Writer
	timeout time.Duration
}

func (d *deadlineRefreshingWriter) Write(p []byte) (int, error) {
	_ = d.conn.SetWriteDeadline(time.Now().Add(d.timeout))
	return d.w.Write(p)
}

var upstreamWSErrorTokens = [][]byte{
	[]byte(`"code":"invalid_argument"`),
	[]byte(`"code":"internal"`),
	[]byte(`"code":"unavailable"`),
	[]byte(`"code":"permission_denied"`),
	[]byte(`"code":"unauthenticated"`),
	[]byte(`"code":"resource_exhausted"`),
	[]byte(`"code":"failed_precondition"`),
	[]byte(`"code":"not_found"`),
	[]byte(`"code":"deadline_exceeded"`),
	[]byte(`"code":"aborted"`),
	[]byte(`"code":"canceled"`),
	[]byte(`"code":"unknown"`),
	[]byte(`"error":{`),
	[]byte(`"error": {`),
	[]byte(`"error":"`),
	[]byte(`"error": "`),
	[]byte(`"status":4`),
	[]byte(`"status":5`),
	[]byte(`"statusCode":4`),
	[]byte(`"statusCode":5`),
}

type wsUpstreamFrameInfo struct {
	streamID          string
	frameType         string
	isTerminal        bool
	isErr             bool
	isControlFrame    bool
	hasExplicitResult bool
}

func wsJSONNumberValue(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case json.Number:
		if parsed, err := n.Int64(); err == nil {
			return parsed, true
		}
	case string:
		if trimmed := strings.TrimSpace(n); trimmed != "" {
			if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

const maxWSJSONInspectBytes = 4 * 1024 * 1024

type cappedBufferWriter struct {
	buf *bytes.Buffer
	max int
}

func (c *cappedBufferWriter) Write(p []byte) (int, error) {
	if c.buf.Len() < c.max {
		room := c.max - c.buf.Len()
		take := len(p)
		if take > room {
			take = room
		}
		_, _ = c.buf.Write(p[:take])
	}
	return len(p), nil
}

func wsJSONMapHasError(m map[string]any) bool {
	if len(m) == 0 {
		return false
	}
	if m["ok"] == false || m["accepted"] == false || m["success"] == false {
		return true
	}
	if errVal, exists := m["error"]; exists && errVal != nil {
		switch ev := errVal.(type) {
		case bool:
			if ev {
				return true
			}
		case string:
			if strings.TrimSpace(ev) != "" {
				return true
			}
		default:
			return true
		}
	}
	for _, statusKey := range []string{"statusCode", "status", "httpStatus"} {
		if raw, ok := m[statusKey]; ok && raw != nil {
			if codeNum, numOK := wsJSONNumberValue(raw); numOK && codeNum >= 300 {
				return true
			}
			if s, strOK := raw.(string); strOK {
				low := strings.ToLower(strings.TrimSpace(s))
				if low != "" && low != "ok" && low != "success" && low != "200" {
					return true
				}
			}
		}
	}
	if rawCode, ok := m["code"]; ok && rawCode != nil {
		switch cv := rawCode.(type) {
		case float64:
			if int64(cv) != 0 {
				return true
			}
		case json.Number:
			if n, err := cv.Int64(); err == nil && n != 0 {
				return true
			}
		case string:
			low := strings.ToLower(strings.TrimSpace(cv))
			if low != "" && low != "0" && low != "ok" {
				return true
			}
		}
	}
	return false
}

func inspectUpstreamWSFrame(msgType int, head []byte) wsUpstreamFrameInfo {
	var out wsUpstreamFrameInfo
	if len(head) == 0 {
		return out
	}
	trimmed := bytes.TrimSpace(head)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		if len(trimmed) <= maxWSJSONInspectBytes {
			var obj map[string]any
			dec := json.NewDecoder(bytes.NewReader(trimmed))
			dec.UseNumber()
			if err := dec.Decode(&obj); err == nil && obj != nil && dec.Decode(new(any)) == io.EOF {
				if sid, ok := obj["streamId"].(string); ok {
					out.streamID = strings.TrimSpace(sid)
				}
				if ft, ok := obj["type"].(string); ok {
					out.frameType = strings.ToLower(strings.TrimSpace(ft))
				}
				switch out.frameType {
				case "heartbeat", "ping", "pong", "keepalive", "headers", "ack":
					out.isControlFrame = true
				}
				out.isErr = out.frameType == "error" || wsJSONMapHasError(obj)
				if endSub, ok := obj["end"].(map[string]any); ok {
					if wsJSONMapHasError(endSub) {
						out.isErr = true
					}
				}
				if resSub, ok := obj["result"].(map[string]any); ok {
					out.hasExplicitResult = true
					if wsJSONMapHasError(resSub) {
						out.isErr = true
					}
				} else if _, hasRes := obj["result"]; hasRes {
					out.hasExplicitResult = true
				}
				endBool, _ := obj["end"].(bool)
				_, endIsObj := obj["end"].(map[string]any)
				doneBool, _ := obj["done"].(bool)
				flagsNum, hasFlags := wsJSONNumberValue(obj["flags"])
				out.isTerminal = out.isErr ||
					out.frameType == "end" ||
					endBool ||
					endIsObj ||
					doneBool ||
					(hasFlags && flagsNum == 2)
				if out.frameType == "headers" && !out.isErr {
					out.isTerminal = false
				}
				return out
			}
		}
		// Incomplete, truncated, or >maxWSJSONInspectBytes JSON frame: NEVER allow an unparsed
		// JSON terminal frame to falsely confirm a sent draft!
		out.streamID = strings.TrimSpace(extractJSONStringField(head, "streamId"))
		out.frameType = strings.ToLower(strings.TrimSpace(extractJSONStringField(head, "type")))
		switch out.frameType {
		case "heartbeat", "ping", "pong", "keepalive", "headers", "ack":
			out.isControlFrame = true
		}
		out.isErr = true
		out.isTerminal = out.frameType == "end" || isUpstreamWSErrorFrame(head)
		return out
	}

	// Fallback for binary frames
	out.streamID = strings.TrimSpace(extractJSONStringField(head, "streamId"))
	out.frameType = strings.ToLower(strings.TrimSpace(extractJSONStringField(head, "type")))
	switch out.frameType {
	case "heartbeat", "ping", "pong", "keepalive", "headers", "ack":
		out.isControlFrame = true
	}
	out.isErr = isUpstreamWSErrorFrame(head)
	out.isTerminal = out.isErr || out.frameType == "end"
	if msgType == websocket.BinaryMessage && out.streamID == "" {
		out.hasExplicitResult = true
	}
	return out
}

// isUpstreamWSErrorFrame inspects the leading bytes of a connect-websocket upstream response
// frame to detect ConnectRPC / HTTP error envelopes before confirming a sent-draft tombstone.
func isUpstreamWSErrorFrame(head []byte) bool {
	if len(head) == 0 {
		return false
	}
	trimmed := bytes.TrimSpace(head)
	if len(trimmed) > 0 && trimmed[0] == '{' && len(trimmed) <= 65536 {
		var obj map[string]any
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&obj); err == nil && obj != nil && dec.Decode(new(any)) == io.EOF {
			if ft, _ := obj["type"].(string); strings.EqualFold(strings.TrimSpace(ft), "error") {
				return true
			}
			if wsJSONMapHasError(obj) {
				return true
			}
			if endSub, ok := obj["end"].(map[string]any); ok && wsJSONMapHasError(endSub) {
				return true
			}
			if resSub, ok := obj["result"].(map[string]any); ok && wsJSONMapHasError(resSub) {
				return true
			}
			return false
		}
	}
	scan := head
	if len(scan) > 4096 {
		scan = scan[:4096]
	}
	for _, tok := range upstreamWSErrorTokens {
		if bytes.Contains(scan, tok) {
			return true
		}
	}
	for _, key := range []string{`"statusCode"`, `"status"`} {
		if idx := bytes.Index(scan, []byte(key)); idx >= 0 {
			rest := bytes.TrimLeft(scan[idx+len(key):], " \t\r\n")
			if len(rest) > 0 && rest[0] == ':' {
				rest = bytes.TrimLeft(rest[1:], " \t\r\n")
				if len(rest) >= 3 && rest[0] >= '3' && rest[0] <= '9' && rest[1] >= '0' && rest[1] <= '9' && rest[2] >= '0' && rest[2] <= '9' {
					return true
				}
			}
		}
	}
	if idx := bytes.Index(scan, []byte(`"code"`)); idx >= 0 {
		rest := bytes.TrimLeft(scan[idx+len(`"code"`):], " \t\r\n")
		if len(rest) > 0 && rest[0] == ':' {
			rest = bytes.TrimLeft(rest[1:], " \t\r\n")
			if len(rest) > 0 && rest[0] >= '1' && rest[0] <= '9' {
				return true
			}
		}
	}
	return false
}

var voiceWriteBufferPool = &sync.Pool{}

// voiceUpgrader handles /voice/ws full-duplex audio WebSocket upgrades.
// Compression is disabled because 40ms PCM16LE binary frames (1280B) are latency-sensitive
// and incompressible. Subprotocols negotiates "jetski-voice-proto" required by Antigravity 2.29+.
var voiceUpgrader = websocket.Upgrader{
	ReadBufferSize:    32 * 1024,
	WriteBufferSize:   32 * 1024,
	WriteBufferPool:   voiceWriteBufferPool,
	CheckOrigin:       CheckWebSocketOrigin,
	EnableCompression: false,
	Subprotocols:      []string{"jetski-voice-proto"},
}

// stripGatewayAuthQuery removes gateway-specific query authentication parameters
// and normalizes string plan_model IDs/enums (e.g., "gemini-3.8-flash-high" or "MODEL_PLACEHOLDER_M318")
// into the integer exa.codeium_common_pb.Model enum (1000 + N) expected by /voice/ws.
func stripGatewayAuthQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	q.Del("ticket")
	q.Del("token")
	q.Del("auth_token")
	if pm := strings.TrimSpace(q.Get("plan_model")); pm != "" {
		if _, err := strconv.Atoi(pm); err != nil {
			enumStr := resolveModelEnum(pm)
			if suffix, ok := strings.CutPrefix(enumStr, "MODEL_PLACEHOLDER_M"); ok {
				if n, err := strconv.Atoi(suffix); err == nil && n > 0 {
					q.Set("plan_model", strconv.Itoa(1000+n))
				}
			}
		}
	}
	return q.Encode()
}

const (
	// voiceFailureReasonRelayDisabled is a gateway-originated SessionStatus.failure_reason
	// sent when the upstream Antigravity backend returns HTTP 404 for /voice/ws
	// (e.g. agy CLI `remote-control serve`, where SubclientType=="cli" disables /voice/*).
	// Uses a high enum value (100) to avoid colliding with upstream failure reasons.
	voiceFailureReasonRelayDisabled = 100

	// voiceCloseCodeRelayDisabled is a private-use WebSocket close code (RFC 6455 4000-4999)
	// sent after the SessionStatus failure frame when upstream /voice/ws returns HTTP 404.
	voiceCloseCodeRelayDisabled = 4404

	voiceRelayDisabledDefaultMessage = "Real-time voice is disabled by this Antigravity backend (HTTP 404 on /voice/ws, e.g. agy CLI remote-control serve). Use streaming voice dictation instead."
)

func appendProtoVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v&0x7F)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

// encodeVoiceSessionFailedFrame encodes a standard jetski-voice-proto VoiceServerMessage
// carrying SessionStatus{state=FAILED(5), failure_reason, message}. Sending this frame before
// closing lets all clients (including E2EE-tunneled and older mobile clients) display an exact
// reason instead of a generic disconnect or desktop troubleshooting prompt.
func encodeVoiceSessionFailedFrame(failureReason int, message string) []byte {
	var status []byte
	status = append(status, 0x08) // field 1 (state), wire type 0 (varint)
	status = appendProtoVarint(status, 5)
	if failureReason > 0 {
		status = append(status, 0x10) // field 2 (failure_reason), wire type 0 (varint)
		status = appendProtoVarint(status, uint64(failureReason))
	}
	if message != "" {
		status = append(status, 0x1A) // field 3 (message), wire type 2 (length-delimited)
		status = appendProtoVarint(status, uint64(len(message)))
		status = append(status, message...)
	}

	outer := make([]byte, 0, len(status)+4)
	outer = append(outer, 0x12) // VoiceServerMessage.status (field 2, wire type 2)
	outer = appendProtoVarint(outer, uint64(len(status)))
	outer = append(outer, status...)
	return outer
}

// handleVoiceHealth proxies GET /voice/health to the active Antigravity language_server.
func (p *Proxy) handleVoiceHealth(w http.ResponseWriter, r *http.Request) {
	p.mu.RLock()
	rp := p.activeProxy
	p.mu.RUnlock()

	if rp == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ready":false,"state":"unavailable"}`))
		return
	}
	rp.ServeHTTP(w, r)
}

var (
	voiceUpstreamCloseGrace     = 150 * time.Millisecond
	voicePostCloseRefreshDelays = []time.Duration{600 * time.Millisecond, 1800 * time.Millisecond}
)

// HandleVoiceWebSocket proxies full-duplex binary Protobuf voice streams (/voice/ws)
// between mobile/web clients and the upstream Antigravity language_server.
func (p *Proxy) HandleVoiceWebSocket(w http.ResponseWriter, r *http.Request) {
	cascadeID := strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	if cascadeID != "" {
		if _, allowed := p.requireCascadeAccess(w, r, cascadeID); !allowed {
			return
		}
	}
	port, token := p.ActiveUpstream()
	if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
		port = cur.Port
		token = cur.CSRFToken
	}
	if port <= 0 {
		http.Error(w, "Antigravity language_server unavailable", http.StatusServiceUnavailable)
		return
	}

	sanitizeWebSocketHeaders(r)

	clientConn, err := voiceUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[VoiceWS] Upgrade failed", "err", err)
		return
	}
	defer clientConn.Close()
	defer p.trackWSConn(clientConn)()
	defer p.registerActiveWS(r, func() { _ = clientConn.Close() })()

	upstreamURL := p.upstreamWSURL(port, "/voice/ws")
	if cleanQuery := stripGatewayAuthQuery(r.URL.RawQuery); cleanQuery != "" {
		upstreamURL += "?" + cleanQuery
	}

	dialer := websocket.Dialer{
		NetDialContext:    localtls.DialContext,
		TLSClientConfig:   localtls.ClientConfig(),
		NetDialTLSContext: localtls.DialTLSContext,
		HandshakeTimeout:  8 * time.Second,
		ReadBufferSize:    32 * 1024,
		WriteBufferSize:   32 * 1024,
		EnableCompression: false,
		Subprotocols:      []string{"jetski-voice-proto"},
	}

	reqHeader := make(http.Header)
	if token != "" {
		reqHeader.Set("x-codeium-csrf-token", token)
	}

	upstreamConn, resp, err := dialer.Dial(upstreamURL, reqHeader)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			p.markVoiceRelayDisabled()
			slog.Warn(fmt.Sprintf("[VoiceWS] Upstream /voice/ws returned 404 (%s): real-time voice relay is disabled on this backend (e.g. agy CLI remote-control serve); use streaming voice dictation instead", upstreamURL))
			frame := encodeVoiceSessionFailedFrame(voiceFailureReasonRelayDisabled, voiceRelayDisabledDefaultMessage)
			_ = clientConn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			_ = clientConn.WriteMessage(websocket.BinaryMessage, frame)
			_ = clientConn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(voiceCloseCodeRelayDisabled, "voice_relay_disabled"),
				time.Now().Add(2*time.Second),
			)
			return
		}
		slog.Warn(fmt.Sprintf("[VoiceWS] Upstream dial failed (%s)", upstreamURL), "err", err)
		if resp != nil {
			slog.Info(fmt.Sprintf("[VoiceWS] Upstream response status: %d", resp.StatusCode))
		}
		_ = clientConn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "Upstream voice connection failed"),
			time.Now().Add(2*time.Second),
		)
		return
	}
	p.markVoiceRelayEnabled()
	defer upstreamConn.Close()
	defer p.trackWSConn(upstreamConn)()

	var wg sync.WaitGroup
	wg.Add(2)

	const voiceWSTimeout = 60 * time.Second
	const maxVoiceMessageSize = 4 * 1024 * 1024 // 4MB ceiling for voice protobuf frames

	clientConn.SetReadLimit(maxVoiceMessageSize)
	clientConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
	clientConn.SetPongHandler(func(string) error {
		clientConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
		return nil
	})
	upstreamConn.SetReadLimit(maxVoiceMessageSize)
	upstreamConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
	upstreamConn.SetPongHandler(func(string) error {
		upstreamConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
		return nil
	})

	stopHeartbeat := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopHeartbeat)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				_ = clientConn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
				_ = upstreamConn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
			}
		}
	}()

	upstreamDone := make(chan struct{})

	// Pump: Client -> Upstream (16kHz PCM16LE mic_audio & settings_update binary frames)
	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			msgType, data, err := clientConn.ReadMessage()
			if err != nil {
				closeCode := websocket.CloseNormalClosure
				closeText := "User hang up"
				if ce, ok := err.(*websocket.CloseError); ok && ce.Code >= 1000 && ce.Code < 5000 && ce.Code != websocket.CloseNoStatusReceived && ce.Code != websocket.CloseAbnormalClosure {
					closeCode = ce.Code
					closeText = ce.Text
				}
				// Always forward a clean Close frame upstream and allow a brief grace window so
				// Antigravity 2.36.0+ can persist spoken voice context into the local conversation.
				_ = upstreamConn.WriteControl(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(closeCode, closeText),
					time.Now().Add(time.Second),
				)
				if voiceUpstreamCloseGrace > 0 {
					select {
					case <-upstreamDone:
					case <-time.After(voiceUpstreamCloseGrace):
					}
				}
				break
			}
			clientConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
			upstreamConn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := upstreamConn.WriteMessage(msgType, data); err != nil {
				break
			}
		}
	}()

	// Pump: Upstream -> Client (24kHz PCM16LE voice_audio, status, transcripts, clear_audio)
	go func() {
		defer close(upstreamDone)
		defer wg.Done()
		defer closeBoth()
		for {
			msgType, data, err := upstreamConn.ReadMessage()
			if err != nil {
				if ce, ok := err.(*websocket.CloseError); ok {
					_ = clientConn.WriteControl(
						websocket.CloseMessage,
						websocket.FormatCloseMessage(ce.Code, ce.Text),
						time.Now().Add(time.Second),
					)
				}
				break
			}
			upstreamConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
			clientConn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := clientConn.WriteMessage(msgType, data); err != nil {
				break
			}
		}
	}()

	wg.Wait()

	// Antigravity 2.36.0 carries spoken context from ended voice calls into the local conversation.
	// Invalidate trajectory cache and wake connected streams immediately + shortly after hangup so
	// mobile/web clients observe the persisted voice context without manual refresh.
	if cascadeID != "" {
		ClearTrajectoryCache(cascadeID)
		MarkCascadeMutated(cascadeID, 6*time.Second)
		p.notifyStreamTouch(cascadeID)
		delays := append([]time.Duration(nil), voicePostCloseRefreshDelays...)
		if len(delays) > 0 {
			go func(cid string, waitList []time.Duration) {
				var prev time.Duration
				for _, d := range waitList {
					step := d - prev
					if step > 0 {
						time.Sleep(step)
					}
					prev = d
					ClearTrajectoryCache(cid)
					p.notifyStreamTouch(cid)
				}
			}(cascadeID, delays)
		}
	}
}
