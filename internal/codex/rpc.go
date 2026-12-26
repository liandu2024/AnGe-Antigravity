package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// RPCError represents a JSON-RPC 2.0 error object returned by codex app-server.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("codex rpc error (%d): %s", e.Code, e.Message)
}

var (
	ErrConnClosed              = errors.New("codex rpc connection closed")
	ErrTurnStartOutcomeUnknown = errors.New("codex_turn_start_outcome_unknown")
	ErrOversizedRPCMessage     = errors.New("codex rpc message exceeded safety read limit")
)

const (
	defaultRPCWriteTimeout   = 10 * time.Second
	defaultWSRPCReadLimit    = 64 << 20 // 64 MiB single-frame safety ceiling
	defaultStdioMaxLineBytes = 16 << 20 // 16 MiB single-line NDJSON safety ceiling
)

var (
	wsRPCReadLimitBytes atomic.Int64
)

func init() {
	wsRPCReadLimitBytes.Store(defaultWSRPCReadLimit)
}

func effectiveWSReadLimit() int64 {
	if v := wsRPCReadLimitBytes.Load(); v > 0 {
		return v
	}
	return defaultWSRPCReadLimit
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type pendingCall struct {
	method   string
	threadID string
	turnID   string
	started  time.Time
	ch       chan rpcCallResult
}

type rpcCallResult struct {
	result json.RawMessage
	err    error
}

// rpcConn manages a full-duplex JSON-RPC 2.0 stream over either a Unix Domain Socket
// WebSocket (matching ChatGPT.app's shared `codex app-server daemon` `/rpc` endpoint)
// or stdin/stdout NDJSON pipes.
// Its read loop is strictly non-blocking so downstream slow WebSocket clients can never
// backpressure the shared codex app-server daemon or freeze desktop ChatGPT.app.
type rpcConn struct {
	stdin  io.WriteCloser
	stdout io.Reader
	ws     *websocket.Conn

	writeSemOnce sync.Once
	writeSem     chan struct{}
	writeTimeout time.Duration
	nextID       atomic.Int64

	mu             sync.Mutex
	closed         bool
	closeReason    error
	resumedThreads map[string]bool
	pending        map[string]*pendingCall
	doneCh         chan struct{}

	onNotification  func(method string, params json.RawMessage)
	onServerRequest func(rawID json.RawMessage, method string, params json.RawMessage)
	onDisconnect    func(err error)
}

func newRPCConn(
	stdin io.WriteCloser,
	stdout io.Reader,
	onNotification func(method string, params json.RawMessage),
	onServerRequest func(rawID json.RawMessage, method string, params json.RawMessage),
	onDisconnect func(err error),
) *rpcConn {
	c := &rpcConn{
		stdin:           stdin,
		stdout:          stdout,
		pending:         make(map[string]*pendingCall),
		doneCh:          make(chan struct{}),
		onNotification:  onNotification,
		onServerRequest: onServerRequest,
		onDisconnect:    onDisconnect,
	}
	c.getWriteSem()
	go c.readLoop()
	return c
}

func dialUnixWebSocketRPCConn(
	ctx context.Context,
	sockPath string,
	onNotification func(method string, params json.RawMessage),
	onServerRequest func(rawID json.RawMessage, method string, params json.RawMessage),
	onDisconnect func(err error),
) (*rpcConn, error) {
	return dialUnixWebSocketRPCConnWithDialer(ctx, sockPath, nil, onNotification, onServerRequest, onDisconnect)
}

func dialUnixWebSocketRPCConnWithDialer(
	ctx context.Context,
	sockPath string,
	customUnixDial func(ctx context.Context, sockPath string) (net.Conn, error),
	onNotification func(method string, params json.RawMessage),
	onServerRequest func(rawID json.RawMessage, method string, params json.RawMessage),
	onDisconnect func(err error),
) (*rpcConn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		NetDialContext: func(dCtx context.Context, _, _ string) (net.Conn, error) {
			if customUnixDial != nil {
				return customUnixDial(dCtx, sockPath)
			}
			targetSock := sockPath
			if resolved, err := filepath.EvalSymlinks(sockPath); err == nil && strings.TrimSpace(resolved) != "" {
				targetSock = resolved
			}
			var d net.Dialer
			return d.DialContext(dCtx, "unix", targetSock)
		},
	}
	rpcEndpoint := "ws" + ":" + "//localhost/rpc"
	ws, _, err := dialer.DialContext(ctx, rpcEndpoint, nil)
	if err != nil {
		return nil, err
	}
	hardCeiling := max(effectiveWSReadLimit()*16, int64(256<<20))
	ws.SetReadLimit(hardCeiling)

	c := &rpcConn{
		ws:              ws,
		pending:         make(map[string]*pendingCall),
		doneCh:          make(chan struct{}),
		onNotification:  onNotification,
		onServerRequest: onServerRequest,
		onDisconnect:    onDisconnect,
	}
	c.getWriteSem()
	go c.readWebSocketLoop()
	return c, nil
}

func normalizeRPCIDKey(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	return strings.Trim(s, `"`)
}

func (c *rpcConn) getWriteSem() chan struct{} {
	c.writeSemOnce.Do(func() {
		c.writeSem = make(chan struct{}, 1)
		c.writeSem <- struct{}{}
	})
	return c.writeSem
}

func (c *rpcConn) effectiveWriteDeadline(ctx context.Context) (time.Time, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return time.Time{}, err
		}
	}
	timeout := c.writeTimeout
	if timeout <= 0 {
		timeout = defaultRPCWriteTimeout
	}
	deadline := time.Now().Add(timeout)
	if ctx != nil {
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
	}
	if !deadline.After(time.Now()) {
		if ctx != nil && ctx.Err() != nil {
			return time.Time{}, ctx.Err()
		}
		return time.Time{}, context.DeadlineExceeded
	}
	return deadline, nil
}

func (c *rpcConn) Close() error {
	return c.closeWithReason(ErrConnClosed)
}

func (c *rpcConn) closeWithReason(reason error) error {
	if reason == nil {
		reason = ErrConnClosed
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.closeReason = reason
	ws := c.ws
	stdin := c.stdin
	pending := c.pending
	c.pending = make(map[string]*pendingCall)
	c.mu.Unlock()

	for _, pc := range pending {
		select {
		case pc.ch <- rpcCallResult{err: reason}:
		default:
		}
	}
	var firstErr error
	if ws != nil {
		if err := ws.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if stdin != nil {
		if err := stdin.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (c *rpcConn) disconnectReason() error {
	if c == nil {
		return ErrConnClosed
	}
	c.mu.Lock()
	r := c.closeReason
	c.mu.Unlock()
	if r != nil {
		return r
	}
	return ErrConnClosed
}

func (c *rpcConn) isThreadResumed(rawThreadID string) bool {
	if c == nil || rawThreadID == "" {
		return false
	}
	c.mu.Lock()
	ok := c.resumedThreads[rawThreadID]
	c.mu.Unlock()
	return ok
}

func (c *rpcConn) markThreadResumed(rawThreadID string) {
	if c == nil || rawThreadID == "" {
		return
	}
	c.mu.Lock()
	if !c.closed {
		if c.resumedThreads == nil {
			c.resumedThreads = make(map[string]bool)
		}
		c.resumedThreads[rawThreadID] = true
	}
	c.mu.Unlock()
}

func (c *rpcConn) isClosed() bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	return closed
}

func (c *rpcConn) Done() <-chan struct{} {
	return c.doneCh
}

func (c *rpcConn) writeRawWithContext(ctx context.Context, raw []byte) (bool, error) {
	return c.writeRawChecked(ctx, raw, nil)
}

// A queued response may be revoked while a different RPC owns the writer.
// Commit it only after acquiring the writer and checking the transport.
func (c *rpcConn) writeRawChecked(ctx context.Context, raw []byte, commit func() error) (bytesMayHaveBeenSent bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	deadline, dErr := c.effectiveWriteDeadline(ctx)
	if dErr != nil {
		return false, dErr
	}

	sem := c.getWriteSem()
	waitDur := time.Until(deadline)
	if waitDur <= 0 {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return false, ctxErr
		}
		return false, context.DeadlineExceeded
	}
	waitTimer := time.NewTimer(waitDur)
	select {
	case <-ctx.Done():
		waitTimer.Stop()
		return false, ctx.Err()
	case <-waitTimer.C:
		return false, context.DeadlineExceeded
	case <-sem:
		waitTimer.Stop()
	}
	defer func() { sem <- struct{}{} }()

	// Re-check cancellation, deadline, and closed state right before writing any bytes.
	if err := ctx.Err(); err != nil {
		return false, err
	}
	rem := time.Until(deadline)
	if rem <= 0 {
		return false, context.DeadlineExceeded
	}

	c.mu.Lock()
	isClosed := c.closed
	ws := c.ws
	stdin := c.stdin
	c.mu.Unlock()
	if isClosed {
		return false, ErrConnClosed
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err
		}
	}

	if ws != nil {
		_ = ws.SetWriteDeadline(deadline)
		wErr := ws.WriteMessage(websocket.TextMessage, raw)
		_ = ws.SetWriteDeadline(time.Time{})
		return true, wErr
	}

	if stdin == nil {
		return false, ErrConnClosed
	}

	line := make([]byte, len(raw)+1)
	copy(line, raw)
	line[len(raw)] = '\n'

	if dw, ok := stdin.(interface{ SetWriteDeadline(time.Time) error }); ok {
		_ = dw.SetWriteDeadline(deadline)
		defer func() { _ = dw.SetWriteDeadline(time.Time{}) }()
	}

	var timedOut atomic.Bool
	wd := time.AfterFunc(rem, func() {
		timedOut.Store(true)
		_ = c.Close()
	})
	n, wErr := stdin.Write(line)
	wd.Stop()

	if timedOut.Load() {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return n > 0, ctxErr
		}
		return n > 0, context.DeadlineExceeded
	}
	return n > 0, wErr
}

func (c *rpcConn) writeJSON(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = c.writeRawWithContext(context.Background(), raw)
	return err
}

// Notify sends a JSON-RPC 2.0 notification (no id).
func (c *rpcConn) Notify(method string, params any) error {
	if params == nil {
		params = map[string]any{}
	}
	return c.writeJSON(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

// Respond sends a JSON-RPC 2.0 response to a server-initiated request (e.g. approval decision).
func (c *rpcConn) Respond(rawID json.RawMessage, result any, rpcErr *RPCError) error {
	return c.respondChecked(rawID, result, rpcErr, nil)
}
func (c *rpcConn) respondChecked(rawID json.RawMessage, result any, rpcErr *RPCError, commit func() error) error {
	msg := map[string]any{
		"jsonrpc": "2.0",
		"id":      rawID,
	}
	if rpcErr != nil {
		msg["error"] = rpcErr
	} else {
		if result == nil {
			result = map[string]any{}
		}
		msg["result"] = result
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = c.writeRawChecked(context.Background(), raw, commit)
	return err
}

// Call executes a JSON-RPC 2.0 request and awaits the matching response or context cancellation.
func (c *rpcConn) Call(ctx context.Context, method string, params any, out any) error {
	_, err := c.callWithSent(ctx, method, params, out)
	return err
}

func (c *rpcConn) callWithSent(ctx context.Context, method string, params any, out any) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if params == nil {
		params = map[string]any{}
	}

	idNum := c.nextID.Add(1)
	idKey := fmt.Sprintf("%d", idNum)
	threadID, turnID := extractLogIDs(params)

	reqPayload := map[string]any{
		"jsonrpc": "2.0",
		"id":      idNum,
		"method":  method,
		"params":  params,
	}
	rawReq, mErr := json.Marshal(reqPayload)
	if mErr != nil {
		return false, mErr
	}

	pc := &pendingCall{
		method:   method,
		threadID: threadID,
		turnID:   turnID,
		started:  time.Now(),
		ch:       make(chan rpcCallResult, 1),
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false, ErrConnClosed
	}
	if err := ctx.Err(); err != nil {
		c.mu.Unlock()
		return false, err
	}
	if c.pending == nil {
		c.pending = make(map[string]*pendingCall)
	}
	c.pending[idKey] = pc
	c.mu.Unlock()

	sent, wErr := c.writeRawWithContext(ctx, rawReq)
	if wErr != nil {
		c.mu.Lock()
		delete(c.pending, idKey)
		c.mu.Unlock()
		slog.Warn("[CodexRPC] write failed",
			"engine", EngineName,
			"rpc_id", idNum,
			"method", method,
			"thread_id", threadID,
			"turn_id", turnID,
			"sent", sent,
			"err", wErr,
		)
		return sent, wErr
	}

	select {
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, idKey)
		c.mu.Unlock()
		durMs := time.Since(pc.started).Milliseconds()
		slog.Warn("[CodexRPC] call timeout/canceled",
			"engine", EngineName,
			"rpc_id", idNum,
			"method", method,
			"thread_id", threadID,
			"turn_id", turnID,
			"duration_ms", durMs,
			"err", ctx.Err(),
		)
		return true, ctx.Err()

	case res := <-pc.ch:
		durMs := time.Since(pc.started).Milliseconds()
		if res.err != nil {
			slog.Warn("[CodexRPC] call failed",
				"engine", EngineName,
				"rpc_id", idNum,
				"method", method,
				"thread_id", threadID,
				"turn_id", turnID,
				"duration_ms", durMs,
				"err", res.err,
			)
			return true, res.err
		}
		slog.Debug("[CodexRPC] call ok",
			"engine", EngineName,
			"rpc_id", idNum,
			"method", method,
			"thread_id", threadID,
			"turn_id", turnID,
			"duration_ms", durMs,
		)
		if out != nil && len(res.result) > 0 {
			return true, json.Unmarshal(res.result, out)
		}
		return true, nil
	}
}

func isWSReadLimitErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, websocket.ErrReadLimit) || errors.Is(err, ErrOversizedRPCMessage) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "read limit exceeded") || strings.Contains(msg, "message too big")
}

func readBoundedWSMessage(r io.Reader, maxBytes int64) ([]byte, bool, error) {
	if maxBytes <= 0 {
		maxBytes = defaultWSRPCReadLimit
	}
	const prefixKeepBytes = 4096
	var buf bytes.Buffer
	var scratch [32 * 1024]byte
	oversized := false
	var prefix []byte

	for {
		n, err := r.Read(scratch[:])
		if n > 0 {
			chunk := scratch[:n]
			if !oversized {
				if int64(buf.Len()+n) <= maxBytes {
					_, _ = buf.Write(chunk)
				} else {
					oversized = true
					prefix = make([]byte, 0, prefixKeepBytes)
					if buf.Len() > 0 {
						take := min(buf.Len(), prefixKeepBytes)
						prefix = append(prefix, buf.Bytes()[:take]...)
					}
					if len(prefix) < prefixKeepBytes {
						need := min(prefixKeepBytes-len(prefix), len(chunk))
						prefix = append(prefix, chunk[:need]...)
					}
					buf = bytes.Buffer{}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				if oversized {
					return prefix, true, nil
				}
				return buf.Bytes(), false, nil
			}
			if oversized {
				return prefix, true, err
			}
			return buf.Bytes(), false, err
		}
	}
}

func (c *rpcConn) readWebSocketLoop() {
	defer close(c.doneCh)

	var readErr error
	for {
		msgType, r, err := c.ws.NextReader()
		if err != nil {
			if isWSReadLimitErr(err) {
				readErr = fmt.Errorf("%w: %v", ErrOversizedRPCMessage, err)
			} else {
				readErr = err
			}
			break
		}
		if msgType != websocket.TextMessage && msgType != websocket.BinaryMessage {
			continue
		}
		msg, oversized, rErr := readBoundedWSMessage(r, effectiveWSReadLimit())
		if oversized {
			if kind := c.failOversizedNDJSONLine(msg); kind == oversizedFrameUnknown && rErr == nil {
				readErr = ErrOversizedRPCMessage
				break
			}
		} else if len(msg) > 0 {
			trimmed := bytes.TrimSpace(msg)
			if len(trimmed) > 0 {
				c.dispatchLine(trimmed)
			}
		}
		if rErr != nil {
			if isWSReadLimitErr(rErr) {
				readErr = fmt.Errorf("%w: %v", ErrOversizedRPCMessage, rErr)
			} else {
				readErr = rErr
			}
			break
		}
	}

	closeErr := ErrConnClosed
	if errors.Is(readErr, ErrOversizedRPCMessage) {
		closeErr = fmt.Errorf("%w: %v", ErrOversizedRPCMessage, ErrConnClosed)
	}
	_ = c.closeWithReason(closeErr)
	if c.onDisconnect != nil {
		c.onDisconnect(readErr)
	}
}

type oversizedRPCFrameKind uint8

const (
	oversizedFrameUnknown oversizedRPCFrameKind = iota
	oversizedFrameInboundMethod
	oversizedFrameConfirmedResponse
)

type oversizedRPCFrameInfo struct {
	kind   oversizedRPCFrameKind
	rawID  json.RawMessage
	idKey  string
	method string
}

func skipJSONWS(b []byte, i int) int {
	for i < len(b) {
		switch b[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

func isJSONDelimiter(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', ',', '}', ']':
		return true
	default:
		return false
	}
}

func isJSONNumberChar(c byte) bool {
	return (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E'
}

func scanJSONStringRaw(b []byte, start int) (rawToken []byte, next int, complete bool, valid bool) {
	if start >= len(b) || b[start] != '"' {
		return nil, start, false, false
	}
	j := start + 1
	for j < len(b) {
		c := b[j]
		if c == '\\' {
			j++
			if j >= len(b) {
				return nil, len(b), false, true
			}
			j++
			continue
		}
		if c == '"' {
			return b[start : j+1], j + 1, true, true
		}
		if c < 0x20 {
			return nil, j, false, false
		}
		j++
	}
	return nil, len(b), false, true
}

func skipJSONValuePrefix(b []byte, start int) (rawToken []byte, next int, complete bool, valid bool) {
	i := skipJSONWS(b, start)
	if i >= len(b) {
		return nil, i, false, true
	}
	switch b[i] {
	case '"':
		return scanJSONStringRaw(b, i)
	case '{', '[':
		depth := 1
		j := i + 1
		for j < len(b) {
			switch b[j] {
			case '"':
				_, nx, comp, ok := scanJSONStringRaw(b, j)
				if !ok {
					return nil, nx, false, false
				}
				if !comp {
					return nil, len(b), false, true
				}
				j = nx
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return b[i : j+1], j + 1, true, true
				}
			}
			j++
		}
		return nil, len(b), false, true
	case 't', 'f', 'n':
		word := "null"
		if b[i] == 't' {
			word = "true"
		} else if b[i] == 'f' {
			word = "false"
		}
		if len(b)-i < len(word) {
			if bytes.HasPrefix([]byte(word), b[i:]) {
				return nil, len(b), false, true
			}
			return nil, i, false, false
		}
		if !bytes.HasPrefix(b[i:], []byte(word)) {
			return nil, i, false, false
		}
		end := i + len(word)
		if end >= len(b) {
			return nil, len(b), false, true
		}
		if !isJSONDelimiter(b[end]) {
			return nil, end, false, false
		}
		return b[i:end], end, true, true
	default:
		if b[i] == '-' || (b[i] >= '0' && b[i] <= '9') {
			j := i
			for j < len(b) && isJSONNumberChar(b[j]) {
				j++
			}
			if j >= len(b) {
				return nil, len(b), false, true
			}
			if !isJSONDelimiter(b[j]) {
				return nil, j, false, false
			}
			var num json.Number
			if json.Unmarshal(b[i:j], &num) != nil {
				return nil, j, false, false
			}
			return b[i:j], j, true, true
		}
		return nil, i, false, false
	}
}

// classifyOversizedJSONRPCPrefix inspects top-level (depth == 1) JSON-RPC 2.0 fields in an oversized
// message prefix so server-initiated requests/notifications (`"method"`) can never fail a client-initiated
// pending call that happens to share the same numeric ID in the opposite direction (C12).
func classifyOversizedJSONRPCPrefix(prefix []byte) oversizedRPCFrameInfo {
	i := skipJSONWS(prefix, 0)
	if i >= len(prefix) || prefix[i] != '{' {
		return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
	}
	i++

	var (
		hasMethod bool
		hasParams bool
		hasResult bool
		hasError  bool
		hasID     bool
		rawID     json.RawMessage
		idKey     string
		methodVal string
	)

	for {
		i = skipJSONWS(prefix, i)
		if i >= len(prefix) || prefix[i] == '}' {
			break
		}
		if prefix[i] != '"' {
			return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
		}
		keyTok, nx, keyComp, keyOK := scanJSONStringRaw(prefix, i)
		if !keyOK {
			return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
		}
		if !keyComp {
			break
		}
		var key string
		if json.Unmarshal(keyTok, &key) != nil {
			return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
		}
		i = skipJSONWS(prefix, nx)
		if i >= len(prefix) {
			break
		}
		if prefix[i] != ':' {
			return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
		}
		i = skipJSONWS(prefix, i+1)
		if i >= len(prefix) {
			break
		}

		switch key {
		case "method":
			if prefix[i] == '"' {
				valTok, _, comp, ok := scanJSONStringRaw(prefix, i)
				if !ok {
					return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
				}
				if comp {
					_ = json.Unmarshal(valTok, &methodVal)
					if strings.TrimSpace(methodVal) != "" {
						hasMethod = true
					}
				} else {
					hasMethod = true
				}
			} else if prefix[i] != 'n' {
				return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
			}
		case "params":
			hasParams = true
		case "result":
			hasResult = true
		case "error":
			if prefix[i] != 'n' {
				hasError = true
			}
		}

		valTok, valNext, valComp, valOK := skipJSONValuePrefix(prefix, i)
		if !valOK {
			return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
		}
		if key == "id" && valComp && len(valTok) > 0 {
			if valTok[0] == '"' || valTok[0] == '-' || (valTok[0] >= '0' && valTok[0] <= '9') {
				rawID = append(json.RawMessage(nil), valTok...)
				idKey = normalizeRPCIDKey(rawID)
				hasID = idKey != "" && idKey != "null"
			} else if string(valTok) != "null" {
				return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
			}
		}
		if !valComp {
			break
		}
		i = skipJSONWS(prefix, valNext)
		if i >= len(prefix) || prefix[i] == '}' {
			break
		}
		if prefix[i] != ',' {
			return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
		}
		i++
	}

	if hasMethod {
		return oversizedRPCFrameInfo{
			kind:   oversizedFrameInboundMethod,
			rawID:  rawID,
			idKey:  idKey,
			method: methodVal,
		}
	}
	if hasParams {
		return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
	}
	if hasID && idKey != "" && idKey != "null" && (hasResult || hasError) {
		return oversizedRPCFrameInfo{
			kind:  oversizedFrameConfirmedResponse,
			rawID: rawID,
			idKey: idKey,
		}
	}
	return oversizedRPCFrameInfo{kind: oversizedFrameUnknown}
}

func (c *rpcConn) failOversizedNDJSONLine(prefix []byte) oversizedRPCFrameKind {
	info := classifyOversizedJSONRPCPrefix(prefix)
	switch info.kind {
	case oversizedFrameInboundMethod:
		// Oversized server-initiated request or notification: NEVER fail client-initiated c.pending[id]!
		if len(info.rawID) > 0 && info.idKey != "" && info.idKey != "null" {
			c.mu.Lock()
			canReply := !c.closed && (c.ws != nil || c.stdin != nil)
			c.mu.Unlock()
			if canReply {
				idCopy := append(json.RawMessage(nil), info.rawID...)
				go func() {
					_ = c.Respond(idCopy, nil, &RPCError{
						Code:    -32600,
						Message: "oversized server request exceeded safety read limit",
					})
				}()
			}
		}
		return oversizedFrameInboundMethod

	case oversizedFrameConfirmedResponse:
		c.mu.Lock()
		pc, ok := c.pending[info.idKey]
		if ok {
			delete(c.pending, info.idKey)
		}
		c.mu.Unlock()
		if ok && pc != nil {
			select {
			case pc.ch <- rpcCallResult{err: fmt.Errorf("%w (rpc_id=%s, method=%s)", ErrOversizedRPCMessage, info.idKey, pc.method)}:
			default:
			}
		}
		return oversizedFrameConfirmedResponse

	default:
		return oversizedFrameUnknown
	}
}

func (c *rpcConn) readLoop() {
	defer close(c.doneCh)
	reader := bufio.NewReaderSize(c.stdout, 128*1024)

	var readErr error
	for {
		line, oversized, err := readBoundedNDJSONLine(reader, defaultStdioMaxLineBytes)
		if oversized {
			if kind := c.failOversizedNDJSONLine(line); kind == oversizedFrameUnknown && err == nil {
				readErr = ErrOversizedRPCMessage
				break
			}
		} else if len(line) > 0 {
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				c.dispatchLine(trimmed)
			}
		}
		if err != nil {
			readErr = err
			break
		}
	}

	closeErr := ErrConnClosed
	if errors.Is(readErr, ErrOversizedRPCMessage) {
		closeErr = fmt.Errorf("%w: %v", ErrOversizedRPCMessage, ErrConnClosed)
	}
	_ = c.closeWithReason(closeErr)
	if c.onDisconnect != nil {
		c.onDisconnect(readErr)
	}
}

func readBoundedNDJSONLine(r *bufio.Reader, maxBytes int) ([]byte, bool, error) {
	var buf []byte
	oversized := false
	const prefixKeepBytes = 4096
	for {
		frag, isPrefix, err := r.ReadLine()
		if len(frag) > 0 && !oversized {
			if len(buf)+len(frag) <= maxBytes {
				buf = append(buf, frag...)
			} else {
				oversized = true
				if len(buf) < prefixKeepBytes {
					need := prefixKeepBytes - len(buf)
					if need > len(frag) {
						need = len(frag)
					}
					prefix := make([]byte, len(buf)+need)
					copy(prefix, buf)
					copy(prefix[len(buf):], frag[:need])
					buf = prefix
				} else {
					buf = append([]byte(nil), buf[:prefixKeepBytes]...)
				}
			}
		}
		if err != nil {
			return buf, oversized, err
		}
		if !isPrefix {
			return buf, oversized, nil
		}
	}
}

func (c *rpcConn) dispatchLine(raw []byte) {
	var env rpcEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}
	hasID := len(bytes.TrimSpace(env.ID)) > 0 && string(bytes.TrimSpace(env.ID)) != "null"

	// 1. Response to a gateway-initiated request
	if hasID && env.Method == "" {
		idKey := normalizeRPCIDKey(env.ID)
		c.mu.Lock()
		pc, ok := c.pending[idKey]
		if ok {
			delete(c.pending, idKey)
		}
		c.mu.Unlock()
		if ok && pc != nil {
			var callRes rpcCallResult
			if env.Error != nil {
				callRes.err = env.Error
			} else {
				callRes.result = env.Result
			}
			select {
			case pc.ch <- callRes:
			default:
			}
		}
		return
	}

	// 2. Server-initiated request (approval / requestUserInput)
	if hasID && env.Method != "" {
		if c.onServerRequest != nil {
			idCopy := append(json.RawMessage(nil), env.ID...)
			paramsCopy := append(json.RawMessage(nil), env.Params...)
			c.onServerRequest(idCopy, env.Method, paramsCopy)
		}
		return
	}

	// 3. Server notification
	if env.Method != "" && c.onNotification != nil {
		paramsCopy := append(json.RawMessage(nil), env.Params...)
		c.onNotification(env.Method, paramsCopy)
	}
}

func extractLogIDs(params any) (threadID, turnID string) {
	if params == nil {
		return "", ""
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return "", ""
	}
	var m struct {
		ThreadID       string `json:"threadId"`
		TurnID         string `json:"turnId"`
		ExpectedTurnID string `json:"expectedTurnId"`
	}
	if json.Unmarshal(raw, &m) == nil {
		turn := m.TurnID
		if turn == "" {
			turn = m.ExpectedTurnID
		}
		return m.ThreadID, turn
	}
	return "", ""
}

// Handshake executes `initialize` followed by the `initialized` notification.
func (c *rpcConn) Handshake(ctx context.Context, clientVersion string) (json.RawMessage, error) {
	ver := strings.TrimSpace(clientVersion)
	if ver == "" {
		ver = "1.8.0"
	}
	var initRes json.RawMessage
	err := c.Call(ctx, "initialize", InitializeParams{
		ClientInfo:   ClientInfo{Name: "ange-gravity", Version: ver},
		Capabilities: Capabilities{ExperimentalAPI: true},
	}, &initRes)
	if err != nil {
		return nil, err
	}
	if err := c.Notify("initialized", map[string]any{}); err != nil {
		return nil, err
	}
	return initRes, nil
}
