package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
)

func (p *Proxy) checkAndRecordMessageDedup(key string, ttl time.Duration) bool {
	dup, _ := p.checkAndRecordMessageDedupAt(key, ttl)
	return dup
}

func (p *Proxy) checkAndRecordMessageDedupAt(key string, ttl time.Duration) (bool, time.Time) {
	p.msgDedupMu.Lock()
	defer p.msgDedupMu.Unlock()
	if p.msgDedup == nil {
		p.msgDedup = make(map[string]time.Time)
	}
	now := time.Now()
	if lastTime, exists := p.msgDedup[key]; exists {
		if now.Sub(lastTime) < ttl {
			return true, lastTime // is duplicate within TTL
		}
		// Lazy expiry: remove stale key immediately
		delete(p.msgDedup, key)
	}
	// Periodic cleanup of stale entries if map expands (with hard cap to prevent O(N^2) scans)
	if len(p.msgDedup) > 128 {
		staleAge := clientMsgDedupTTL
		if ttl > staleAge {
			staleAge = ttl
		}
		for k, t := range p.msgDedup {
			if now.Sub(t) > staleAge {
				delete(p.msgDedup, k)
			}
		}
		if len(p.msgDedup) > 256 {
			evicted := 0
			for k := range p.msgDedup {
				delete(p.msgDedup, k)
				evicted++
				if evicted >= 128 {
					break
				}
			}
		}
	}
	p.msgDedup[key] = now
	return false, now
}

func (p *Proxy) releaseMessageDedup(key string, recordedAt time.Time) {
	if key == "" || recordedAt.IsZero() {
		return
	}
	p.msgDedupMu.Lock()
	defer p.msgDedupMu.Unlock()
	if cur, exists := p.msgDedup[key]; exists && cur.Equal(recordedAt) {
		delete(p.msgDedup, key)
	}
}

func (p *Proxy) getCascadeDedup(key string, ttl time.Duration) string {
	p.cascadeDedupMu.Lock()
	defer p.cascadeDedupMu.Unlock()
	if p.cascadeDedup == nil {
		p.cascadeDedup = make(map[string]cascadeDedupEntry)
		return ""
	}
	now := time.Now()
	if entry, exists := p.cascadeDedup[key]; exists {
		if now.Sub(entry.createdAt) < ttl {
			return entry.cascadeID
		}
		// Lazy expiry
		delete(p.cascadeDedup, key)
	}
	if len(p.cascadeDedup) > 64 {
		for k, v := range p.cascadeDedup {
			if now.Sub(v.createdAt) > 120*time.Second {
				delete(p.cascadeDedup, k)
			}
		}
		if len(p.cascadeDedup) > 128 {
			evicted := 0
			for k := range p.cascadeDedup {
				delete(p.cascadeDedup, k)
				evicted++
				if evicted >= 64 {
					break
				}
			}
		}
	}
	return ""
}

func (p *Proxy) setCascadeDedup(key string, cascadeID string) {
	p.cascadeDedupMu.Lock()
	defer p.cascadeDedupMu.Unlock()
	if p.cascadeDedup == nil {
		p.cascadeDedup = make(map[string]cascadeDedupEntry)
	}
	p.cascadeDedup[key] = cascadeDedupEntry{
		cascadeID: cascadeID,
		createdAt: time.Now(),
	}
}

const (
	// HeaderMgySendStatus explicitly reports how SendUserCascadeMessage was handled so clients
	// and Hub forwarders never mistake a superseded or hash-deduped 200 {} for a newly confirmed send.
	HeaderMgySendStatus = "X-Mgy-Send-Status"

	SendStatusAccepted         = "accepted"
	SendStatusReplayedAccepted = "replayed_accepted"
	SendStatusSuperseded       = "superseded"
	SendStatusDedupSkipped     = "dedup_skipped"
	SendStatusNotForwarded     = "not_forwarded"
	SendStatusUnknown          = "unknown"

	SendLedgerStateInFlight     = "in_flight"
	SendLedgerStateDelivered    = "delivered"
	SendLedgerStateNotForwarded = "not_forwarded"
	SendLedgerStateUnknown      = "unknown"

	ErrCodeDeliveryOutcomeUnknown = "delivery_outcome_unknown"

	headerSupersedesClientMsgID  = "X-Supersedes-Client-Message-Id"
	headerSupersedesMsgID        = "X-Supersedes-Message-Id"
	headerMgyTargetNode          = "X-Mgy-Target-Node"
	supersededClientMsgTTL       = 2 * time.Minute
	clientMsgDedupTTL            = 180 * time.Second
	sendMsgIdempotencyTTL        = 10 * time.Minute
	sendMsgIdempotencyMaxEntries = 1024
)

type sendMsgIdempotencyEntry struct {
	createdAt   time.Time
	updatedAt   time.Time
	state       string
	inFlight    bool
	receiptOnly bool
	done        chan struct{}
	succeeded   bool
	statusCode  int
	respHeader  http.Header
	respBody    []byte
}

func (e *sendMsgIdempotencyEntry) isFresh(now time.Time) bool {
	if e == nil {
		return false
	}
	if e.inFlight {
		return true
	}
	ts := e.updatedAt
	if ts.IsZero() {
		ts = e.createdAt
	}
	return now.Sub(ts) < sendMsgIdempotencyTTL
}

// blocksRedelivery reports whether an idempotency ledger entry must intercept subsequent
// send attempts without forwarding a second request to upstream.
// F07: Only provably unexecuted ("not_forwarded") or expired entries allow same-ID re-dispatch;
// post-dispatch unknown outcomes ALWAYS block redelivery regardless of response Content-Type.
func (e *sendMsgIdempotencyEntry) blocksRedelivery(now time.Time) bool {
	if !e.isFresh(now) {
		return false
	}
	return e.inFlight || e.state == SendLedgerStateDelivered || e.state == SendLedgerStateUnknown
}

// extractUnifiedClientMessageID resolves X-Client-Message-Id, X-Mgy-Client-Msg-Id, Idempotency-Key,
// and optional JSON body clientMessageId into a single canonical ID, returning conflict=true when
// two or more sources carry distinct non-empty values.
func extractUnifiedClientMessageID(r *http.Request, bodyClientMsgID string) (string, bool) {
	candidates := []string{
		strings.TrimSpace(r.Header.Get("X-Client-Message-Id")),
		strings.TrimSpace(r.Header.Get("X-Mgy-Client-Msg-Id")),
		strings.TrimSpace(r.Header.Get("Idempotency-Key")),
		strings.TrimSpace(bodyClientMsgID),
	}
	var resolved string
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if resolved == "" {
			resolved = c
		} else if c != resolved {
			return "", true
		}
	}
	return resolved, false
}

func isSendProtoResponse(header http.Header) bool {
	ct, _, _ := strings.Cut(header.Get("Content-Type"), ";")
	return strings.EqualFold(strings.TrimSpace(ct), "application/proto")
}

// ClassifySendUpstream2xxBody inspects an HTTP 2xx SendUserCascadeMessage upstream response.
// Explicit business errors (ok:false, non-empty error, non-zero code, status>=300) ALWAYS take priority
// over confirmation fields. Unverified bare `{}` JSON without Connect-RPC protocol framing when draft
// provenance headers are present is treated as ambiguous. A business error alone
// does not prove that a dispatched message can be safely sent again.
func ClassifySendUpstream2xxBody(respBody []byte, respHeader http.Header, hadConnectProtocolHeader bool, hasDraftProvenance bool) (accepted bool, definiteBusinessErr bool) {
	ct, _, _ := strings.Cut(strings.ToLower(respHeader.Get("Content-Type")), ";")
	ct = strings.TrimSpace(ct)
	if status := strings.TrimSpace(respHeader.Get("Grpc-Status")); status != "" && status != "0" {
		return false, true
	}
	if ct == "application/proto" {
		return protoFields(respBody, func(uint64, []byte) bool { return true }), false
	}
	if ct != "" && ct != "application/json" && !strings.HasSuffix(ct, "+json") && !strings.HasPrefix(ct, "text/plain") {
		return false, false
	}
	trimmed := bytes.TrimSpace(respBody)
	if len(trimmed) == 0 {
		return hadConnectProtocolHeader || !hasDraftProvenance, false
	}
	if trimmed[0] != '{' {
		return false, false
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return false, false
	}
	legacyEmpty := len(obj) == 0 && (hadConnectProtocolHeader || !hasDraftProvenance)
	accepted = legacyEmpty
	for _, part := range []any{obj, obj["result"], obj["end"]} {
		m, ok := part.(map[string]any)
		if !ok {
			continue
		}
		if wsJSONMapHasError(m) {
			return false, true
		}
		if m["ok"] == true || m["accepted"] == true || m["success"] == true {
			accepted = true
		}
		for _, k := range []string{"messageId", "stepId", "trajectoryId", "queuedMessageId", "turnId"} {
			if id, ok := m[k].(string); ok && strings.TrimSpace(id) != "" {
				accepted = true
			}
		}
	}
	return accepted, false
}

type sendTransportOutcomeCtxKey struct{}

type sendUpstreamTransportOutcome struct {
	gotConn              atomic.Bool
	dispatchedToUpstream atomic.Bool
	wroteToWire          atomic.Bool
	bodyRead             atomic.Bool
	upstreamReadBytes    atomic.Int64
	gotHTTPResponse      atomic.Bool
	abortedMidStream     atomic.Bool
	httpStatus           atomic.Int32

	mu           sync.Mutex
	connectErr   error
	transportErr error
}

func sendTransportOutcomeFromReq(req *http.Request) *sendUpstreamTransportOutcome {
	if req == nil {
		return nil
	}
	out, _ := req.Context().Value(sendTransportOutcomeCtxKey{}).(*sendUpstreamTransportOutcome)
	return out
}

func (o *sendUpstreamTransportOutcome) setConnectErr(err error) {
	if o == nil || err == nil {
		return
	}
	o.mu.Lock()
	if o.connectErr == nil {
		o.connectErr = err
	}
	o.mu.Unlock()
}

func (o *sendUpstreamTransportOutcome) setTransportErr(err error) {
	if o == nil || err == nil {
		return
	}
	o.mu.Lock()
	o.transportErr = err
	o.mu.Unlock()
}

func (o *sendUpstreamTransportOutcome) getTransportErr() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.transportErr
}

func isProvablePreConnectError(err error) bool {
	if err == nil {
		return false
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && strings.EqualFold(strings.TrimSpace(opErr.Op), "dial") {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	return errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.EADDRNOTAVAIL)
}

func (o *sendUpstreamTransportOutcome) isProvablePreConnectFailure() bool {
	if o == nil {
		return false
	}
	if o.wroteToWire.Load() || o.bodyRead.Load() || o.upstreamReadBytes.Load() > 0 || o.gotHTTPResponse.Load() || o.abortedMidStream.Load() {
		return false
	}
	o.mu.Lock()
	tErr := o.transportErr
	cErr := o.connectErr
	o.mu.Unlock()
	if !o.gotConn.Load() && cErr != nil {
		return true
	}
	return isProvablePreConnectError(tErr)
}

// isProvableUnacceptedUpstreamHTTPStatus reports whether an upstream HTTP error status
// proves that upstream rejected the request at protocol/auth/validation pre-check without
// executing side effects. 408 Request Timeout and all 5xx codes are excluded because
// upstream may have already accepted and executed the request before returning them.
func isProvableUnacceptedUpstreamHTTPStatus(code int) bool {
	switch code {
	case http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusMethodNotAllowed,
		http.StatusNotAcceptable,
		http.StatusGone,
		http.StatusLengthRequired,
		http.StatusPreconditionFailed,
		http.StatusRequestEntityTooLarge,
		http.StatusRequestURITooLong,
		http.StatusUnsupportedMediaType,
		http.StatusUnprocessableEntity,
		http.StatusUpgradeRequired,
		http.StatusPreconditionRequired,
		http.StatusTooManyRequests,
		http.StatusRequestHeaderFieldsTooLarge:
		return true
	default:
		return false
	}
}

type sendBodyReadTracker struct {
	r       *bytes.Reader
	hasBody bool
	outcome *sendUpstreamTransportOutcome
}

func (t *sendBodyReadTracker) Read(p []byte) (int, error) {
	if t.hasBody && t.outcome != nil {
		t.outcome.bodyRead.Store(true)
	}
	n, err := t.r.Read(p)
	if n > 0 && t.outcome != nil {
		t.outcome.upstreamReadBytes.Add(int64(n))
	}
	return n, err
}

func (t *sendBodyReadTracker) Close() error {
	return nil
}

type sendRespBodyErrorTracker struct {
	rc      io.ReadCloser
	outcome *sendUpstreamTransportOutcome
}

func (t *sendRespBodyErrorTracker) Read(p []byte) (int, error) {
	n, err := t.rc.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && t.outcome != nil {
		t.outcome.abortedMidStream.Store(true)
		t.outcome.setTransportErr(err)
	}
	return n, err
}

func (t *sendRespBodyErrorTracker) Close() error {
	return t.rc.Close()
}

func (p *Proxy) sendTargetNodeScope(r *http.Request) string {
	if r == nil {
		return ""
	}
	if hdr := strings.TrimSpace(r.Header.Get(headerMgyTargetNode)); hdr != "" {
		return hdr
	}
	if r.URL != nil {
		return strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get("targetNode"), r.URL.Query().Get("mgy_node")))
	}
	return ""
}

func (p *Proxy) sendUpstreamTargetFor(scheme string, port int, token string) string {
	if port <= 0 {
		return "disconnected"
	}
	normScheme := "https"
	if strings.EqualFold(strings.TrimSpace(scheme), "http") {
		normScheme = "http"
	}
	return fmt.Sprintf("%s:%d:%s", normScheme, port, tokenIdentityDigest(token))
}

func (p *Proxy) activeAndLastSendUpstreamTargets() (activeTarget string, lastTarget string) {
	if p == nil {
		return "disconnected", ""
	}
	p.mu.RLock()
	aPort, aScheme, aTok := p.activePort, p.activeScheme, p.activeToken
	lPort, lScheme, lTok := p.lastConnectedPort, p.lastConnectedScheme, p.lastConnectedToken
	p.mu.RUnlock()
	if aPort > 0 {
		activeTarget = p.sendUpstreamTargetFor(aScheme, aPort, aTok)
	} else {
		activeTarget = "disconnected"
	}
	if lPort > 0 {
		lastTarget = p.sendUpstreamTargetFor(lScheme, lPort, lTok)
	}
	return activeTarget, lastTarget
}

func sendMsgIdempotencyScopedKey(nodeScope, upstreamTarget, cascadeID, clientMsgID string) string {
	nodeScope = strings.TrimSpace(nodeScope)
	upstreamTarget = strings.TrimSpace(upstreamTarget)
	if upstreamTarget == "" {
		upstreamTarget = "disconnected"
	}
	cascadeID = strings.TrimSpace(cascadeID)
	clientMsgID = strings.TrimSpace(clientMsgID)
	if cascadeID == "" || clientMsgID == "" || len(clientMsgID) > 256 || len(nodeScope) > 256 {
		return ""
	}
	return nodeScope + "\x00" + upstreamTarget + "\x00" + cascadeID + "\x00" + clientMsgID
}

func (p *Proxy) pruneAndBoundSendIdempotencyLocked(now time.Time) {
	if len(p.sendIdempotency) >= 128 {
		for k, v := range p.sendIdempotency {
			if v == nil || !v.isFresh(now) {
				delete(p.sendIdempotency, k)
			}
		}
	}
	for len(p.sendIdempotency) >= sendMsgIdempotencyMaxEntries {
		var oldestNotFwdKey string
		var oldestNotFwdTime time.Time
		var oldestNonFlightKey string
		var oldestNonFlightTime time.Time
		var oldestAnyKey string
		var oldestAnyTime time.Time
		for k, v := range p.sendIdempotency {
			if v == nil {
				oldestNotFwdKey = k
				break
			}
			ts := v.updatedAt
			if ts.IsZero() {
				ts = v.createdAt
			}
			if oldestAnyKey == "" || ts.Before(oldestAnyTime) {
				oldestAnyKey = k
				oldestAnyTime = ts
			}
			if v.inFlight {
				continue
			}
			if v.state == SendLedgerStateNotForwarded && (oldestNotFwdKey == "" || ts.Before(oldestNotFwdTime)) {
				oldestNotFwdKey = k
				oldestNotFwdTime = ts
			}
			if oldestNonFlightKey == "" || ts.Before(oldestNonFlightTime) {
				oldestNonFlightKey = k
				oldestNonFlightTime = ts
			}
		}
		evictKey := firstNonEmpty(oldestNotFwdKey, oldestNonFlightKey, oldestAnyKey)
		if evictKey == "" {
			break
		}
		delete(p.sendIdempotency, evictKey)
	}
}

func (p *Proxy) peekSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID string) *sendMsgIdempotencyEntry {
	key := sendMsgIdempotencyScopedKey(nodeScope, upstreamTarget, cascadeID, clientMsgID)
	if key == "" {
		return nil
	}
	now := time.Now()
	p.sendIdempotencyMu.Lock()
	defer p.sendIdempotencyMu.Unlock()
	if p.sendIdempotency == nil {
		return nil
	}
	e, ok := p.sendIdempotency[key]
	if !ok || e == nil {
		return nil
	}
	if !e.isFresh(now) {
		delete(p.sendIdempotency, key)
		return nil
	}
	if e.blocksRedelivery(now) {
		return e
	}
	return nil
}

func (p *Proxy) acquireOrJoinSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID string) (*sendMsgIdempotencyEntry, bool) {
	key := sendMsgIdempotencyScopedKey(nodeScope, upstreamTarget, cascadeID, clientMsgID)
	if key == "" {
		return nil, false
	}
	discKey := sendMsgIdempotencyScopedKey(nodeScope, "disconnected", cascadeID, clientMsgID)
	now := time.Now()
	p.sendIdempotencyMu.Lock()
	defer p.sendIdempotencyMu.Unlock()
	if p.sendIdempotency == nil {
		p.sendIdempotency = make(map[string]*sendMsgIdempotencyEntry)
	}
	if e, ok := p.sendIdempotency[key]; ok && e != nil {
		if !e.isFresh(now) {
			delete(p.sendIdempotency, key)
		} else if e.blocksRedelivery(now) {
			return e, false
		} else {
			// Provably not_forwarded entry: replace with a fresh in_flight attempt on retry.
			delete(p.sendIdempotency, key)
		}
	}
	if discKey != "" && discKey != key {
		if de, ok := p.sendIdempotency[discKey]; ok && de != nil && de.state == SendLedgerStateNotForwarded {
			delete(p.sendIdempotency, discKey)
		}
	}
	p.pruneAndBoundSendIdempotencyLocked(now)
	e := &sendMsgIdempotencyEntry{
		createdAt: now,
		updatedAt: now,
		state:     SendLedgerStateInFlight,
		inFlight:  true,
		done:      make(chan struct{}),
	}
	p.sendIdempotency[key] = e
	return e, true
}

func (p *Proxy) recordSendNotForwarded(nodeScope, upstreamTarget, cascadeID, clientMsgID string, statusCode int, hdr http.Header, body []byte) {
	key := sendMsgIdempotencyScopedKey(nodeScope, upstreamTarget, cascadeID, clientMsgID)
	if key == "" {
		return
	}
	now := time.Now()
	p.sendIdempotencyMu.Lock()
	defer p.sendIdempotencyMu.Unlock()
	if p.sendIdempotency == nil {
		p.sendIdempotency = make(map[string]*sendMsgIdempotencyEntry)
	}
	if existing, ok := p.sendIdempotency[key]; ok && existing != nil && existing.blocksRedelivery(now) {
		return
	}
	p.pruneAndBoundSendIdempotencyLocked(now)
	done := make(chan struct{})
	close(done)
	var clonedHdr http.Header
	if hdr != nil {
		clonedHdr = hdr.Clone()
	} else {
		clonedHdr = make(http.Header)
	}
	clonedHdr.Set(HeaderMgySendStatus, SendStatusNotForwarded)
	p.sendIdempotency[key] = &sendMsgIdempotencyEntry{
		createdAt:  now,
		updatedAt:  now,
		state:      SendLedgerStateNotForwarded,
		inFlight:   false,
		done:       done,
		succeeded:  false,
		statusCode: statusCode,
		respHeader: clonedHdr,
		respBody:   append([]byte(nil), body...),
	}
}

func (p *Proxy) releaseSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID string, entry *sendMsgIdempotencyEntry, statusCode int, hdr http.Header, body []byte) {
	p.finalizeSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID, entry, SendLedgerStateUnknown, true, statusCode, hdr, body)
}

func (p *Proxy) completeSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID string, entry *sendMsgIdempotencyEntry, finalState string, statusCode int, hdr http.Header, body []byte) {
	p.finalizeSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID, entry, finalState, false, statusCode, hdr, body)
}

func (p *Proxy) finalizeSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID string, entry *sendMsgIdempotencyEntry, finalState string, receiptOnly bool, statusCode int, hdr http.Header, body []byte) {
	if entry == nil {
		return
	}
	if finalState == "" {
		finalState = SendLedgerStateUnknown
	}
	now := time.Now()
	_ = sendMsgIdempotencyScopedKey(nodeScope, upstreamTarget, cascadeID, clientMsgID)
	p.sendIdempotencyMu.Lock()
	defer p.sendIdempotencyMu.Unlock()
	if !entry.inFlight {
		return
	}
	entry.inFlight = false
	entry.receiptOnly = receiptOnly
	entry.updatedAt = now
	entry.state = finalState
	entry.succeeded = finalState == SendLedgerStateDelivered
	entry.statusCode = statusCode
	if hdr != nil {
		entry.respHeader = hdr.Clone()
	} else {
		entry.respHeader = make(http.Header)
	}
	switch finalState {
	case SendLedgerStateDelivered:
		entry.respHeader.Set(HeaderMgySendStatus, SendStatusAccepted)
	case SendLedgerStateNotForwarded:
		entry.respHeader.Set(HeaderMgySendStatus, SendStatusNotForwarded)
	default:
		entry.state = SendLedgerStateUnknown
		entry.respHeader.Set(HeaderMgySendStatus, SendStatusUnknown)
		if entry.respHeader.Get(HeaderMgyError) == "" {
			entry.respHeader.Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		}
		if entry.statusCode <= 0 || (entry.statusCode >= 200 && entry.statusCode < 300) {
			entry.statusCode = http.StatusBadGateway
		}
		if len(body) == 0 {
			body = []byte(`{"code":"delivery_outcome_unknown","error":"upstream connection lost after dispatch; check /gateway/delivery-receipt","state":"unknown"}`)
			if entry.respHeader.Get("Content-Type") == "" {
				entry.respHeader.Set("Content-Type", "application/json; charset=utf-8")
			}
		}
	}
	entry.respBody = append([]byte(nil), body...)
	close(entry.done)
}

func (p *Proxy) writeJoinedSendIdempotencyResponse(w http.ResponseWriter, r *http.Request, cascadeID, clientMsgID string, entry *sendMsgIdempotencyEntry) bool {
	select {
	case <-entry.done:
	case <-r.Context().Done():
		return false
	}
	p.sendIdempotencyMu.Lock()
	state := entry.state
	succeeded := entry.succeeded || state == SendLedgerStateDelivered
	statusCode := entry.statusCode
	var hdr http.Header
	if entry.respHeader != nil {
		hdr = entry.respHeader.Clone()
	}
	body := append([]byte(nil), entry.respBody...)
	p.sendIdempotencyMu.Unlock()

	for k, vv := range hdr {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	if succeeded {
		if !isSendProtoResponse(hdr) {
			w.Header().Set("Content-Type", "application/json")
			if isSpaceOnly(body) {
				body = []byte("{}")
			}
		}
		w.Header().Set(HeaderMgySendStatus, SendStatusReplayedAccepted)
		if clientMsgID != "" {
			w.Header().Set("X-Client-Message-Id", clientMsgID)
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if statusCode < 200 || statusCode >= 300 {
			statusCode = http.StatusOK
		}
		w.WriteHeader(statusCode)
		_, _ = w.Write(body)
		slog.Info("[Proxy] Replayed idempotent SendUserCascadeMessage response",
			"cascadeId", shortCascadeID(cascadeID), "clientMsgID", clientMsgID)
		return true
	}
	if state == SendLedgerStateUnknown {
		if len(body) == 0 {
			body = []byte(`{"code":"delivery_outcome_unknown","error":"upstream connection lost after dispatch; check /gateway/delivery-receipt","state":"unknown"}`)
		}
		if statusCode <= 0 || (statusCode >= 200 && statusCode < 300) {
			statusCode = http.StatusBadGateway
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		}
		w.Header().Set(HeaderMgySendStatus, SendStatusUnknown)
		if w.Header().Get(HeaderMgyError) == "" {
			w.Header().Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		}
		if clientMsgID != "" {
			w.Header().Set("X-Client-Message-Id", clientMsgID)
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(statusCode)
		_, _ = w.Write(body)
		return false
	}
	w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
	if clientMsgID != "" {
		w.Header().Set("X-Client-Message-Id", clientMsgID)
	}
	if statusCode <= 0 {
		w.Header().Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		w.WriteHeader(http.StatusBadGateway)
		return false
	}
	annotateUpstreamErrorHeader(w.Header(), statusCode, body)
	if len(body) > 0 {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	}
	w.WriteHeader(statusCode)
	if len(body) > 0 {
		_, _ = w.Write(body)
	}
	return false
}

func (p *Proxy) lookupSendDeliveryReceipt(nodeScope, cascadeID, clientMsgID string) (known bool, state string) {
	cascadeID = strings.TrimSpace(cascadeID)
	clientMsgID = strings.TrimSpace(clientMsgID)
	if cascadeID == "" || clientMsgID == "" {
		return false, SendLedgerStateUnknown
	}
	activeTarget, lastTarget := p.activeAndLastSendUpstreamTargets()
	var candidateTargets []string
	if activeTarget != "disconnected" {
		candidateTargets = []string{activeTarget, "disconnected"}
	} else if lastTarget != "" && lastTarget != "disconnected" {
		candidateTargets = []string{lastTarget, "disconnected"}
	} else {
		candidateTargets = []string{"disconnected"}
	}

	now := time.Now()
	p.sendIdempotencyMu.Lock()
	defer p.sendIdempotencyMu.Unlock()
	if p.sendIdempotency == nil {
		return false, SendLedgerStateUnknown
	}
	var best *sendMsgIdempotencyEntry
	for _, tgt := range candidateTargets {
		key := sendMsgIdempotencyScopedKey(nodeScope, tgt, cascadeID, clientMsgID)
		if key == "" {
			continue
		}
		e, ok := p.sendIdempotency[key]
		if !ok || e == nil {
			continue
		}
		if !e.isFresh(now) {
			delete(p.sendIdempotency, key)
			continue
		}
		if e.blocksRedelivery(now) {
			return true, e.state
		}
		if best == nil || e.updatedAt.After(best.updatedAt) {
			best = e
		}
	}
	if best != nil {
		return true, best.state
	}
	return false, SendLedgerStateUnknown
}

// HandleDeliveryReceipt serves GET /gateway/delivery-receipt?cascadeId=...&clientMsgId=...
// It is strictly read-only against the in-memory bounded idempotency ledger and never issues upstream calls.
func (p *Proxy) HandleDeliveryReceipt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	cascadeID := strings.TrimSpace(firstNonEmpty(q.Get("cascadeId"), q.Get("cascade_id")))
	clientMsgID := strings.TrimSpace(firstNonEmpty(q.Get("clientMsgId"), q.Get("client_msg_id"), q.Get("clientMessageId")))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if cascadeID == "" || clientMsgID == "" {
		payload, _ := json.Marshal(map[string]any{
			"known": false,
			"state": SendLedgerStateUnknown,
			"error": "cascadeId and clientMsgId are required",
		})
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(payload)
		return
	}
	nodeScope := p.sendTargetNodeScope(r)
	known, state := p.lookupSendDeliveryReceipt(nodeScope, cascadeID, clientMsgID)
	payload, _ := json.Marshal(map[string]any{
		"known": known,
		"state": state,
	})
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

const maxSendBodySize = 50 * 1024 * 1024

// Use the same bound for initial attempts and offline retries. In particular,
// never interpret a truncated JSON document as proof that nothing was sent.
func readSendBody(r *http.Request) ([]byte, func(), error) {
	if r.ContentLength > maxSendBodySize {
		return nil, nil, &http.MaxBytesError{Limit: maxSendBodySize}
	}
	if r.Body == nil {
		return nil, func() {}, nil
	}
	limited := http.MaxBytesReader(nil, r.Body, maxSendBodySize)
	if r.ContentLength > 256*1024 {
		// Large uploads must not grow a pooled buffer.
		body, err := io.ReadAll(limited)
		return body, func() {}, err
	}
	return readBodyToPool(limited, 0)
}

// A nil dst skips decoding media and other large fields when only looking up
// a receipt. Native protobuf SendUserCascadeMessage carries cascade_id in field 1.
func decodeSendIdentity(body []byte, dst *map[string]any) (cascadeID, clientMsgID string, isJSON bool) {
	if dst != nil {
		if json.Unmarshal(body, dst) == nil {
			cascadeID, _ = (*dst)["cascadeId"].(string)
			clientMsgID, _ = (*dst)["clientMessageId"].(string)
			return cascadeID, clientMsgID, true
		}
	} else {
		var fields struct {
			CascadeID       string `json:"cascadeId"`
			ClientMessageID string `json:"clientMessageId"`
		}
		if json.Unmarshal(body, &fields) == nil {
			return fields.CascadeID, fields.ClientMessageID, true
		}
	}
	if !protoFields(body, func(field uint64, value []byte) bool {
		if field == 1 {
			cascadeID = string(value)
		}
		return true
	}) {
		return "", "", false
	}
	return cascadeID, "", false
}

func (p *Proxy) handleSendUserCascadeMessageUnavailable(w http.ResponseWriter, r *http.Request) {
	nodeScope := p.sendTargetNodeScope(r)
	body, cleanup, err := readSendBody(r)
	if err != nil {
		w.Header().Set(HeaderMgySendStatus, SendStatusUnknown)
		p.writeUpstreamUnavailable(w)
		return
	}
	defer cleanup()
	cascadeID, bodyClientID, _ := decodeSendIdentity(body, nil)
	cascadeID = strings.TrimSpace(cascadeID)
	clientMsgID, idConflict := extractUnifiedClientMessageID(r, bodyClientID)
	if idConflict {
		w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
		http.Error(w, `{"error":"invalid_argument: conflicting client message IDs across headers/body"}`, http.StatusBadRequest)
		return
	}
	if sendMsgIdempotencyScopedKey(nodeScope, "disconnected", cascadeID, clientMsgID) != "" {
		_, lastTarget := p.activeAndLastSendUpstreamTargets()
		if lastTarget != "" && lastTarget != "disconnected" {
			if existing := p.peekSendIdempotency(nodeScope, lastTarget, cascadeID, clientMsgID); existing != nil {
				_ = p.writeJoinedSendIdempotencyResponse(w, r, cascadeID, clientMsgID, existing)
				return
			}
		}
		if existing := p.peekSendIdempotency(nodeScope, "disconnected", cascadeID, clientMsgID); existing != nil {
			_ = p.writeJoinedSendIdempotencyResponse(w, r, cascadeID, clientMsgID, existing)
			return
		}
		p.recordSendNotForwarded(nodeScope, "disconnected", cascadeID, clientMsgID, http.StatusServiceUnavailable, nil, nil)
		w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
	} else {
		w.Header().Set(HeaderMgySendStatus, SendStatusUnknown)
	}
	if clientMsgID != "" {
		w.Header().Set("X-Client-Message-Id", clientMsgID)
	}
	p.writeUpstreamUnavailable(w)
}

// sendUserCascadeUpstreamTimeout bounds upstream SendUserCascadeMessage forwarding after
// detaching from transient client disconnects (e.g. large video/audio ingestion in language_server).
// Overridable in tests.
var sendUserCascadeUpstreamTimeout = 180 * time.Second

// supersedeProbeDelays controls the bounded background re-probe intervals when a promoted/deleted
// queued message was still mid-flight to upstream during the immediate probe. Overridable in tests.
var supersedeProbeDelays = []time.Duration{
	250 * time.Millisecond,
	900 * time.Millisecond,
	2200 * time.Millisecond,
}

func (p *Proxy) markClientMessageSuperseded(clientMsgID string) {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if !clientMessageIDRe.MatchString(clientMsgID) {
		return
	}
	p.supersededClientMsgMu.Lock()
	defer p.supersededClientMsgMu.Unlock()
	if p.supersededClientMsgs == nil {
		p.supersededClientMsgs = make(map[string]time.Time)
	}
	now := time.Now()
	if len(p.supersededClientMsgs) > 128 {
		for k, t := range p.supersededClientMsgs {
			if now.Sub(t) > supersededClientMsgTTL {
				delete(p.supersededClientMsgs, k)
			}
		}
		if len(p.supersededClientMsgs) > 256 {
			evicted := 0
			for k := range p.supersededClientMsgs {
				delete(p.supersededClientMsgs, k)
				evicted++
				if evicted >= 128 {
					break
				}
			}
		}
	}
	p.supersededClientMsgs[clientMsgID] = now
}

func (p *Proxy) unmarkClientMessageSuperseded(clientMsgID string) {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if clientMsgID == "" {
		return
	}
	p.supersededClientMsgMu.Lock()
	defer p.supersededClientMsgMu.Unlock()
	delete(p.supersededClientMsgs, clientMsgID)
}

func (p *Proxy) isClientMessageSuperseded(clientMsgID string) bool {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if clientMsgID == "" {
		return false
	}
	p.supersededClientMsgMu.Lock()
	defer p.supersededClientMsgMu.Unlock()
	if p.supersededClientMsgs == nil {
		return false
	}
	ts, exists := p.supersededClientMsgs[clientMsgID]
	if !exists {
		return false
	}
	if time.Since(ts) < supersededClientMsgTTL {
		return true
	}
	delete(p.supersededClientMsgs, clientMsgID)
	return false
}

// deleteUpstreamAgentMessage sends a direct DeleteAgentMessage RPC to upstream language_server.
// Returns (done, err) where done=true means the message is confirmed deleted or already gone.
func (p *Proxy) deleteUpstreamAgentMessage(ctx context.Context, cascadeID, messageID string, port int, token string) (bool, error) {
	if cascadeID == "" || messageID == "" || strings.HasPrefix(messageID, "queue-") || port <= 0 || p.shortClient == nil {
		return true, nil
	}
	payload, err := json.Marshal(map[string]string{
		"messageId": messageID,
		"recipient": cascadeID,
	})
	if err != nil {
		return false, err
	}
	delURL := p.upstreamLSURL(port, "DeleteAgentMessage")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, delURL, bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.shortClient.Do(req)
	if err != nil {
		return false, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, nil
	}
	lower := strings.ToLower(string(body))
	if resp.StatusCode == http.StatusNotFound ||
		strings.Contains(lower, "already been delivered") ||
		strings.Contains(lower, "not found") ||
		strings.Contains(lower, "cannot be deleted") {
		return true, nil
	}
	return false, fmt.Errorf("DeleteAgentMessage HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

// cleanupSupersededQueuedMessage removes the superseded WHEN_IDLE queued message from upstream
// language_server directly (bypassing FilterQueuedMessagesAgainstTrajectory) so promoting/deleting
// an optimistic or slow-uploading image message never leaves an orphaned copy in desktop IDE.
func (p *Proxy) cleanupSupersededQueuedMessage(cascadeID, supersedesMsgID, supersedesClientID string, port int, token string) {
	if cascadeID == "" || port <= 0 || p.shortClient == nil {
		return
	}
	supersedesMsgID = strings.TrimSpace(supersedesMsgID)
	if strings.HasPrefix(supersedesMsgID, "queue-") {
		supersedesMsgID = ""
	}
	supersedesClientID = strings.TrimSpace(supersedesClientID)
	if !clientMessageIDRe.MatchString(supersedesClientID) {
		supersedesClientID = ""
	}
	if supersedesMsgID == "" && supersedesClientID == "" {
		return
	}

	deleteByID := func(msgID string) bool {
		RecordDeletedMessage(cascadeID, msgID)
		RemovePendingMessageFromCache(cascadeID, msgID)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done, err := p.deleteUpstreamAgentMessage(ctx, cascadeID, msgID, port, token)
		cancel()
		if err != nil {
			slog.Warn("[Proxy] Failed to delete superseded queued message upstream",
				"cascadeId", shortCascadeID(cascadeID), "messageId", msgID, "err", err)
			return false
		}
		if done {
			ClearPendingMessagesCache(cascadeID)
			p.notifyStreamTouch(cascadeID)
			slog.Info("[Proxy] Deleted superseded queued message upstream",
				"cascadeId", shortCascadeID(cascadeID), "messageId", msgID, "clientMsgId", supersedesClientID)
		}
		return done
	}

	// Fast path: client already knew the server message ID.
	if supersedesMsgID != "" {
		if deleteByID(supersedesMsgID) {
			return
		}
		// Retry direct delete in background on transient error.
		go func(msgID string) {
			for _, wait := range supersedeProbeDelays {
				time.Sleep(wait)
				curPort, curToken := p.ActiveUpstream()
				if curPort <= 0 {
					curPort, curToken = port, token
				}
				RecordDeletedMessage(cascadeID, msgID)
				RemovePendingMessageFromCache(cascadeID, msgID)
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				done, err := p.deleteUpstreamAgentMessage(ctx, cascadeID, msgID, curPort, curToken)
				cancel()
				if err == nil && done {
					ClearPendingMessagesCache(cascadeID)
					p.notifyStreamTouch(cascadeID)
					return
				}
			}
		}(supersedesMsgID)
		return
	}

	// Client only had an optimistic local id ("queue-..."): probe raw upstream pending messages
	// (intentionally bypassing FilterQueuedMessagesAgainstTrajectory and pendingCache) to find
	// and delete any entry tagged with supersedesClientID.
	probeAndDelete := func(usePort int, useToken string) bool {
		rawItems, err := p.fetchUpstreamPendingMessages(cascadeID, usePort, useToken)
		if err != nil || len(rawItems) == 0 {
			return false
		}
		deletedAny := false
		for _, item := range rawItems {
			if item.ClientMessageID == supersedesClientID && item.ID != "" && !strings.HasPrefix(item.ID, "queue-") {
				if deleteByID(item.ID) {
					deletedAny = true
				}
			}
		}
		return deletedAny
	}

	if probeAndDelete(port, token) {
		return
	}

	// Not in upstream yet (e.g. concurrent WHEN_IDLE upload was already mid-flight to upstream):
	// run bounded background follow-up probes to catch and remove it as soon as it lands.
	delays := append([]time.Duration(nil), supersedeProbeDelays...)
	go func(probeDelays []time.Duration) {
		for _, wait := range probeDelays {
			time.Sleep(wait)
			curPort, curToken := p.ActiveUpstream()
			if curPort <= 0 {
				curPort, curToken = port, token
			}
			if probeAndDelete(curPort, curToken) {
				return
			}
		}
	}(delays)
}

func (p *Proxy) handleSendUserCascadeMessage(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string, port int, token string) {
	sendStartedAt := time.Now()
	hadConnectProtocolHeader := strings.TrimSpace(r.Header.Get("Connect-Protocol-Version")) != ""
	clientMsgID, headerIDConflict := extractUnifiedClientMessageID(r, "")
	if headerIDConflict {
		w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
		http.Error(w, `{"error":"invalid_argument: conflicting client message IDs in request headers"}`, http.StatusBadRequest)
		return
	}
	nodeScope := p.sendTargetNodeScope(r)
	upstreamTarget := p.sendUpstreamTargetFor(p.ActiveUpstreamScheme(), port, token)
	supersedesClientID := strings.TrimSpace(r.Header.Get(headerSupersedesClientMsgID))
	supersedesMsgID := strings.TrimSpace(r.Header.Get(headerSupersedesMsgID))
	preserveDraft := strings.TrimSpace(r.Header.Get("X-Mgy-Preserve-Draft")) == "1"
	// Strip internal gateway-only headers before forwarding upstream.
	r.Header.Del(headerSupersedesClientMsgID)
	r.Header.Del(headerSupersedesMsgID)
	r.Header.Del("X-Mgy-Preserve-Draft")
	r.Header.Del("X-Mgy-Client-Msg-Id")
	if clientMsgID != "" {
		r.Header.Set("X-Client-Message-Id", clientMsgID)
	}

	if clientMsgID != "" && p.isClientMessageSuperseded(clientMsgID) {
		slog.Info(fmt.Sprintf("[Proxy] Dropped superseded SendUserCascadeMessage via clientMsgID: %s", clientMsgID))
		w.Header().Set(HeaderMgySendStatus, SendStatusSuperseded)
		w.Header().Set("X-Client-Message-Id", clientMsgID)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
		return
	}

	upstreamSucceeded := false
	if supersedesClientID != "" {
		// Immediately suppress any late-arriving/retried WHEN_IDLE upload carrying this client ID.
		p.markClientMessageSuperseded(supersedesClientID)
		defer func() {
			if !upstreamSucceeded {
				p.unmarkClientMessageSuperseded(supersedesClientID)
			}
		}()
	}

	bodyBytes, cleanup, err := readSendBody(r)
	if err != nil {
		w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "Failed to read request body", http.StatusBadRequest)
		}
		return
	}
	defer cleanup()

	var origDraftMatchPayload []byte
	if len(bodyBytes) > 0 {
		capLen := len(bodyBytes)
		if capLen > maxBinaryCascadeIDScanBytes {
			capLen = maxBinaryCascadeIDScanBytes
		}
		origDraftMatchPayload = append([]byte(nil), bodyBytes[:capLen]...)
	}

	var rawMap map[string]interface{}
	cascadeID, bodyCID, isJSON := decodeSendIdentity(bodyBytes, &rawMap)
	draftScopeKey := strings.TrimSpace(r.Header.Get(HeaderMgyDraftScope))
	draftExclusiveScope := strings.TrimSpace(r.Header.Get(HeaderMgyDraftExclusiveScope)) == "1"
	draftOriginWriter := strings.TrimSpace(r.Header.Get(HeaderMgyDraftOriginWriter))
	draftSyncedTextHash := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderMgyDraftSyncedTextHash)))
	_, hasDraftSentAttachments := r.Header[http.CanonicalHeaderKey(HeaderMgyDraftSentAttachments)]
	draftSentAttachmentIDs := ParseSentAttachmentIDsHeader(r.Header.Get(HeaderMgyDraftSentAttachments))
	var draftPreSubmitSeq uint64
	if rawPreSeq := strings.TrimSpace(r.Header.Get(HeaderMgyDraftPreSubmitSeq)); rawPreSeq != "" {
		if parsedSeq, seqErr := strconv.ParseUint(rawPreSeq, 10, 64); seqErr == nil && parsedSeq > 0 {
			draftPreSubmitSeq = parsedSeq
		}
	}
	var draftBaseRev uint64
	hasDraftBaseRev := false
	if rawBaseRev := strings.TrimSpace(r.Header.Get(HeaderMgyDraftBaseRev)); rawBaseRev != "" {
		if parsedRev, pErr := strconv.ParseUint(rawBaseRev, 10, 64); pErr == nil {
			draftBaseRev = parsedRev
			hasDraftBaseRev = true
		}
	}
	r.Header.Del(HeaderMgyDraftScope)
	r.Header.Del(HeaderMgyDraftExclusiveScope)
	r.Header.Del(HeaderMgyDraftBaseRev)
	r.Header.Del(HeaderMgyDraftOriginWriter)
	r.Header.Del(HeaderMgyDraftSentAttachments)
	r.Header.Del(HeaderMgyDraftSyncedTextHash)
	r.Header.Del(HeaderMgyDraftPreSubmitSeq)
	r.Header.Del(HeaderMgyDraftAttachIDs)
	if isJSON {
		if pr, okPr := p.resolveLivePrincipal(r); !okPr {
			writePolicyUnauthorized(w, "登录态已失效或账号已停用")
			return
		} else if pr != nil && !pr.IsAdmin() {
			if strings.TrimSpace(cascadeID) != "" {
				if !p.canPrincipalAccessCascadeID(pr, cascadeID) {
					w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
					writePolicyForbidden(w, "project_forbidden", "当前账号无权向该会话发送消息")
					return
				}
				if code, msg := p.ensureCascadeCeilingForPrincipal(r.Context(), pr, cascadeID); code != 0 {
					w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
					writePolicyForbidden(w, "permission_ceiling_exceeded", msg)
					return
				}
			}
		}
		if trimmedBodyCID := strings.TrimSpace(bodyCID); trimmedBodyCID != "" {
			if clientMsgID != "" && clientMsgID != trimmedBodyCID {
				w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
				http.Error(w, `{"error":"invalid_argument: clientMessageId in body conflicts with request header"}`, http.StatusBadRequest)
				return
			}
			if clientMsgID == "" {
				clientMsgID = trimmedBodyCID
				r.Header.Set("X-Client-Message-Id", clientMsgID)
				if p.isClientMessageSuperseded(clientMsgID) {
					slog.Info(fmt.Sprintf("[Proxy] Dropped superseded SendUserCascadeMessage via body clientMessageId: %s", clientMsgID))
					w.Header().Set(HeaderMgySendStatus, SendStatusSuperseded)
					w.Header().Set("X-Client-Message-Id", clientMsgID)
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Content-Length", "2")
					w.WriteHeader(http.StatusOK)
					w.Write([]byte("{}"))
					return
				}
			}
		}
		if dsk, ok := rawMap["draftScopeKey"].(string); ok {
			if trimmedDSK := strings.TrimSpace(dsk); trimmedDSK != "" {
				draftScopeKey = trimmedDSK
			}
			delete(rawMap, "draftScopeKey")
		}
		if strings.TrimSpace(cascadeID) == "" {
			w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
			w.Header().Set(HeaderMgyError, ErrCodeInvalidCascadeID)
			http.Error(w, `{"error":"invalid_argument: cascadeId is required"}`, http.StatusBadRequest)
			return
		}
		if clientMsgID != "" {
			if existing := p.peekSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID); existing != nil {
				upstreamSucceeded = p.writeJoinedSendIdempotencyResponse(w, r, cascadeID, clientMsgID, existing)
				return
			}
		}

		// Uploaded file attachments: replace the "attachments" id list with a path block in the text.
		attachmentsApplied, attErr := applyAttachmentsToMessage(rawMap)
		if attErr != nil {
			slog.Warn("[Proxy] SendUserCascadeMessage attachment resolution failed", "err", attErr)
			if clientMsgID != "" {
				p.recordSendNotForwarded(nodeScope, upstreamTarget, cascadeID, clientMsgID, http.StatusBadRequest, nil, nil)
			}
			w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
			writeAttachmentError(w, http.StatusBadRequest, ErrCodeInvalidAttachments, attErr.Error())
			return
		}

		// Antigravity 2.36.0 parity: reject corrupt or truncated inline images before forwarding
		// upstream so a bad image cannot poison subsequent turns in the conversation.
		if imgErr := validateInlineMediaImages(rawMap); imgErr != nil {
			cleanupStagedMediaPaths(rawMap)
			slog.Warn("[Proxy] SendUserCascadeMessage rejected invalid inline image", "cascadeId", shortCascadeID(cascadeID), "err", imgErr)
			if clientMsgID != "" {
				p.recordSendNotForwarded(nodeScope, upstreamTarget, cascadeID, clientMsgID, http.StatusBadRequest, nil, nil)
			}
			w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
			w.Header().Set(HeaderMgyError, ErrCodeInvalidImage)
			writeJSONError(w, imgErr.Error(), http.StatusBadRequest)
			return
		}

		// If items is missing or empty, synthesize from "text" before slash-command expansion
		// so legacy text-only payloads like {"text":"/compact"} also get upgraded cleanly.
		if items, ok := rawMap["items"].([]interface{}); !ok || len(items) == 0 {
			if txt, ok := rawMap["text"].(string); ok && strings.TrimSpace(txt) != "" {
				rawMap["items"] = []interface{}{map[string]interface{}{"text": txt}}
			}
		}

		// Slash commands: swap the client's {name} for the authoritative info (modelFacingText etc.),
		// and upgrade leading plain-text system commands (e.g. "/compact", "/plan ...").
		slashApplied, slashErr := p.expandSlashCommands(r.Context(), rawMap)
		if slashErr != nil {
			cleanupStagedMediaPaths(rawMap)
			slog.Warn("[Proxy] SendUserCascadeMessage slash command rejected", "err", slashErr)
			if clientMsgID != "" {
				p.recordSendNotForwarded(nodeScope, upstreamTarget, cascadeID, clientMsgID, http.StatusBadRequest, nil, nil)
			}
			w.Header().Set(HeaderMgySendStatus, SendStatusNotForwarded)
			w.Header().Set(HeaderMgyError, ErrCodeInvalidSlashCommand)
			writeJSONError(w, slashErr.Error(), http.StatusBadRequest)
			return
		}
		// Inject native clientMessageId (Antigravity 2.30+) for all valid client message IDs,
		// and also tag queued messages (carrying a deliveryStrategy) for backward compatibility.
		clientIDApplied := applyClientMessageID(rawMap, clientMsgID)
		tagApplied := false
		if _, queued := rawMap["deliveryStrategy"]; queued {
			tagApplied = applyClientMessageTag(rawMap, clientMsgID)
		}

		// Normalize `@` contextItems into native TextOrScopeItem items[]
		contextItemsApplied := appendNormalizedContextItems(rawMap)
		// Normalize artifactComments (e.g. Proceed approval) into canonical ProtoJSON wire format
		artifactCommentsNormalized := normalizeArtifactComments(rawMap)

		// Short-window idempotency check: prevent duplicate triggers within 15 seconds
		// PERF: use streaming hasher to avoid full string copy for sha256
		contentHasher := sha256.New()
		var contentLen int
		if items, ok := rawMap["items"].([]interface{}); ok {
			for _, it := range items {
				if itemMap, ok := it.(map[string]interface{}); ok {
					if t, ok := itemMap["text"].(string); ok {
						contentHasher.Write([]byte(t))
						contentLen += len(t)
					}
					if name, _, isSlash := slashCommandName(itemMap); isSlash && name != "" {
						contentHasher.Write([]byte("/" + name))
						contentLen += len(name) + 1
					} else if scopeObj, ok := itemMap["item"].(map[string]interface{}); ok && len(scopeObj) > 0 {
						if sb, err := json.Marshal(scopeObj); err == nil {
							contentHasher.Write(sb)
							contentLen += len(sb)
						}
					}
				}
			}
		}
		if comments, ok := rawMap["artifactComments"].([]interface{}); ok {
			for _, ac := range comments {
				if acMap, ok := ac.(map[string]interface{}); ok {
					if uri, ok := acMap["artifactUri"].(string); ok {
						contentHasher.Write([]byte(uri))
						contentLen += len(uri)
					}
				}
			}
		}
		// Images arrive as media[].inlineData (current clients) and/or the legacy images[].base64Data.
		hashedImages := 0
		for _, field := range [...]struct{ list, data string }{{"media", "inlineData"}, {"images", "base64Data"}} {
			if field.list == "images" && hashedImages > 0 {
				break // the same images repeated in the legacy field add nothing
			}
			list, _ := rawMap[field.list].([]interface{})
			for _, img := range list {
				if imgMap, ok := img.(map[string]interface{}); ok {
					if b64, ok := imgMap[field.data].(string); ok && len(b64) > 0 {
						prefix := b64
						if len(prefix) > 1024 {
							prefix = prefix[:1024]
						}
						h := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", len(b64), prefix)))
						imgTag := fmt.Sprintf(":img:%x", h[:8])
						contentHasher.Write([]byte(imgTag))
						contentLen += len(imgTag)
						hashedImages++
					} else if uri, ok := imgMap["uri"].(string); ok && len(uri) > 0 {
						dedupURI := canonicalMediaURIForDedup(uri)
						contentHasher.Write([]byte(":uri:" + dedupURI))
						contentLen += len(dedupURI)
						hashedImages++
					}
				}
			}
		}

		// language_server only keeps media[]; the legacy images[] copy (older apps send both) just
		// doubles what is forwarded upstream, so drop it whenever media is present.
		imagesDropped := false
		if media, ok := rawMap["media"].([]interface{}); ok && len(media) > 0 {
			if _, hasImages := rawMap["images"]; hasImages {
				delete(rawMap, "images")
				imagesDropped = true
			}
		}

		if clientMsgID == "" && cascadeID != "" && contentLen > 0 {
			strategyKey := fmt.Sprintf("%v", rawMap["deliveryStrategy"])
			dedupKey := fmt.Sprintf("%s:%s:%x", cascadeID, strategyKey, contentHasher.Sum(nil))
			dup, recordedAt := p.checkAndRecordMessageDedupAt(dedupKey, 15*time.Second)
			if dup {
				cleanupStagedMediaPaths(rawMap)
				slog.Info(fmt.Sprintf("[Proxy] Deduplicated repeat SendUserCascadeMessage for cascade %s (textLen=%d, hashDedup)", shortCascadeID(cascadeID), contentLen))
				w.Header().Set(HeaderMgySendStatus, SendStatusDedupSkipped)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", "2")
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("{}"))
				return
			}
			defer func() {
				if !upstreamSucceeded {
					p.releaseMessageDedup(dedupKey, recordedAt)
				}
			}()
		}

		targetModel := strings.TrimSpace(r.Header.Get("X-Antigravity-Model"))
		if targetModel == "" {
			targetModel = strings.TrimSpace(r.Header.Get("X-Model"))
		}
		if targetModel == "" {
			if m, ok := rawMap["model"].(string); ok {
				targetModel = strings.TrimSpace(m)
			}
		}

		// PERF-1: detect upfront whether the body actually needs modification.
		// If no model override and no cascadeConfigRaw cleanup needed, skip
		// unmarshal→modify→remarshal which is expensive for large payloads.
		_, hasModel := rawMap["model"]
		_, hasCfgRaw := rawMap["cascadeConfigRaw"]
		_, hasCascadeCfg := rawMap["cascadeConfig"]
		_, hasText := rawMap["text"]
		needsModification := targetModel != "" || hasModel || hasCfgRaw || hasCascadeCfg || hasText || attachmentsApplied || slashApplied || clientIDApplied || tagApplied || imagesDropped || contextItemsApplied || artifactCommentsNormalized

		if !needsModification {
			// No changes required — forward original bytes as-is.
			if cascadeID != "" {
				ClearTrajectoryCache(cascadeID)
				ClearPendingMessagesCache(cascadeID)
			}
		} else {
			delete(rawMap, "model")

			var configToUse json.RawMessage
			// 1. Check if cascadeConfig already exists in payload
			if cfg, exists := rawMap["cascadeConfig"]; exists && cfg != nil {
				if cfgBytes, err := json.Marshal(cfg); err == nil && len(cfgBytes) > 2 && string(cfgBytes) != "{}" && string(cfgBytes) != "null" {
					configToUse = cfgBytes
				}
			}

			// 2. Check if cascadeConfigRaw was provided
			if len(configToUse) == 0 {
				if rawStr, ok := rawMap["cascadeConfigRaw"].(string); ok && len(rawStr) > 0 {
					configToUse = json.RawMessage(rawStr)
				}
			}

			// 3. Fallback to trajectory metadata or last known cascade config
			if len(configToUse) == 0 {
				configToUse = p.GetCascadeConfig(cascadeID, port, token)
			}

			p.ensureLiveModels(r.Context())
			prevRecordedModel, _ := GetCascadeModel(cascadeID)
			wasPlanExecute := IsCascadePlanExecute(cascadeID) || isSyntheticOrchestratorID(prevRecordedModel) || isBareOrchestratorAnchor(prevRecordedModel)
			var preExistingCfgObj interface{}
			if len(configToUse) > 0 {
				if err := json.Unmarshal(configToUse, &preExistingCfgObj); err == nil {
					if cascadeConfigHasPlanExecute(preExistingCfgObj) || cascadeConfigHasPlanExecuteMixin(preExistingCfgObj) {
						wasPlanExecute = true
					}
				}
			}

			if targetModel == "" {
				if prevRecordedModel != "" {
					targetModel = prevRecordedModel
				} else if len(configToUse) == 0 {
					targetModel = "gemini-3.8-flash-high"
				}
			} else if isBareOrchestratorAnchor(targetModel) {
				// Preserve exact synthetic Orchestrator+effort when an older client falls back
				// to sending a bare anchor (e.g. MODEL_PLACEHOLDER_M537) on an Orchestrator cascade.
				if isSyntheticOrchestratorID(prevRecordedModel) {
					targetModel = prevRecordedModel
				} else if inferred := extractOrchestratorIDFromConfig(preExistingCfgObj); inferred != "" {
					targetModel = inferred
				}
			}

			modelEnum := resolveModelEnum(targetModel)
			canonicalName := canonicalModelName(targetModel)
			if canonicalName == "" {
				canonicalName = targetModel
			}

			if len(configToUse) > 0 {
				var cfgObj interface{}
				if err := json.Unmarshal(configToUse, &cfgObj); err == nil {
					if modelEnum != "" {
						cfgObj = applyModelToCascadeConfig(cfgObj, modelEnum, canonicalName)
						canonicalName = effectiveCascadeModelName(cfgObj, canonicalName)
						if verboseRPC {
							slog.Info(fmt.Sprintf("[Proxy] SendUserCascadeMessage: applied model %s (%s) to cascade %s", targetModel, modelEnum, shortCascadeID(cascadeID)))
						}
					}
					// Strip stale toolConfig permission/runCommand snapshots so Antigravity language_server
					// always resolves authoritative permissions from ConversationAnnotations -> global preset.
					cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
					if updatedBytes, err := json.Marshal(cfgObj); err == nil {
						configToUse = updatedBytes
					}
					rawMap["cascadeConfig"] = cfgObj
					applyOrchestratorAgentSpec(rawMap, cfgObj)
				}
				SetLastKnownCascadeConfig(configToUse)
				if canonicalName != "" {
					SetCascadeModel(cascadeID, canonicalName, configToUse)
				}
			} else if modelEnum != "" {
				cfgObj := applyModelToCascadeConfig(nil, modelEnum, canonicalName)
				canonicalName = effectiveCascadeModelName(cfgObj, canonicalName)
				rawMap["cascadeConfig"] = cfgObj
				applyOrchestratorAgentSpec(rawMap, cfgObj)
				if updatedBytes, err := json.Marshal(cfgObj); err == nil {
					SetLastKnownCascadeConfig(updatedBytes)
					SetCascadeModel(cascadeID, canonicalName, updatedBytes)
				}
				if verboseRPC {
					slog.Info(fmt.Sprintf("[Proxy] SendUserCascadeMessage: synthesized cascadeConfig with model %s (%s) for cascade %s", targetModel, modelEnum, shortCascadeID(cascadeID)))
				}
			}

			nowPlanExecute := cascadeConfigHasPlanExecute(rawMap["cascadeConfig"])
			syncedVal, hasSynced := GetCascadePlanExecuteSynced(cascadeID)
			if nowPlanExecute {
				SetCascadePlanExecute(cascadeID, true)
				needsEnableSync := !wasPlanExecute || !hasSynced || !syncedVal
				if needsEnableSync && cascadeID != "" && port > 0 {
					if p.setCascadePlanExecuteAnnotation(cascadeID, port, token, true) {
						SetCascadePlanExecuteSynced(cascadeID, true)
					}
				}
			} else {
				// Always explicitly disable Plan & Execute on non-Orchestrator turns so cascades
				// created in Plan & Execute mode do not inherit StartCascade's planExecute=true
				// on subsequent turns or after gateway restarts (matching official Web/Desktop).
				clearOrchestratorAgentSpec(rawMap)
				needsClearSync := wasPlanExecute || (hasSynced && syncedVal)
				if needsClearSync {
					if cascadeID != "" && port > 0 {
						if p.setCascadePlanExecuteAnnotation(cascadeID, port, token, false) {
							SetCascadePlanExecute(cascadeID, false)
							SetCascadePlanExecuteSynced(cascadeID, false)
						}
					} else {
						SetCascadePlanExecute(cascadeID, false)
					}
				}
			}

			delete(rawMap, "cascadeConfigRaw")

			if modifiedBytes, err := json.Marshal(rawMap); err == nil {
				bodyBytes = modifiedBytes
			}

			if cascadeID != "" {
				ClearTrajectoryCache(cascadeID)
				ClearPendingMessagesCache(cascadeID)
			}
		}
	}

	if cascadeID == "" && len(bodyBytes) > 0 {
		cascadeID = extractCascadeIDFromBinaryBody(bodyBytes)
	}

	if r.Context().Err() != nil {
		cleanupStagedMediaPaths(rawMap)
		if clientMsgID != "" && cascadeID != "" {
			p.recordSendNotForwarded(nodeScope, upstreamTarget, cascadeID, clientMsgID, 499, nil, nil)
		}
		slog.Warn("[Proxy] SendUserCascadeMessage canceled before upstream dispatch",
			"cascadeId", shortCascadeID(cascadeID), "err", r.Context().Err())
		return
	}

	var idempEntry *sendMsgIdempotencyEntry
	if clientMsgID != "" && cascadeID != "" {
		entry, isOwner := p.acquireOrJoinSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID)
		if entry != nil && !isOwner {
			cleanupStagedMediaPaths(rawMap)
			upstreamSucceeded = p.writeJoinedSendIdempotencyResponse(w, r, cascadeID, clientMsgID, entry)
			return
		}
		idempEntry = entry
		if idempEntry != nil {
			defer func() {
				p.completeSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID, idempEntry, SendLedgerStateUnknown, http.StatusBadGateway, nil, nil)
			}()
		}
	}

	if verboseRPC {
		slog.Info("[Proxy] SendUserCascadeMessage", "cascadeId", shortCascadeID(cascadeID), "payloadLen", len(bodyBytes))
	} else {
		slog.Info(fmt.Sprintf("[Proxy] 💬 发送消息 -> 会话 %s", shortCascadeID(cascadeID)))
	}

	// Once validated and ready to dispatch, detach upstream forwarding from transient client
	// disconnects (e.g. older 15s client timeouts, screen lock, Wi-Fi/5G switch) while bounding
	// execution with sendUserCascadeUpstreamTimeout so large video/media ingestion completes cleanly.
	outcome := &sendUpstreamTransportOutcome{}
	upstreamCtx, upstreamCancel := context.WithTimeout(context.WithoutCancel(r.Context()), sendUserCascadeUpstreamTimeout)
	defer upstreamCancel()
	upstreamCtx = context.WithValue(upstreamCtx, sendTransportOutcomeCtxKey{}, outcome)
	upstreamCtx = httptrace.WithClientTrace(upstreamCtx, &httptrace.ClientTrace{
		GotConn:          func(httptrace.GotConnInfo) { outcome.gotConn.Store(true) },
		ConnectDone:      func(_, _ string, err error) { outcome.setConnectErr(err) },
		WroteHeaderField: func(string, []string) { outcome.wroteToWire.Store(true) },
		WroteHeaders:     func() { outcome.wroteToWire.Store(true) },
		WroteRequest:     func(httptrace.WroteRequestInfo) { outcome.wroteToWire.Store(true) },
	})
	upstreamReq := r.Clone(upstreamCtx)
	upstreamReq.Header.Del("X-Mgy-Preserve-Draft")
	upstreamReq.Header.Del("X-Mgy-Client-Msg-Id")
	upstreamReq.Header.Del(HeaderMgyDraftScope)
	upstreamReq.Header.Del(HeaderMgyDraftExclusiveScope)
	upstreamReq.Header.Del(HeaderMgyDraftBaseRev)
	upstreamReq.Header.Del(HeaderMgyDraftOriginWriter)
	upstreamReq.Header.Del(HeaderMgyDraftSentAttachments)
	upstreamReq.Header.Del(HeaderMgyDraftSyncedTextHash)
	upstreamReq.Header.Del(HeaderMgyDraftPreSubmitSeq)
	upstreamReq.Header.Del(HeaderMgyDraftAttachIDs)
	newTrackedBody := func() io.ReadCloser {
		return &sendBodyReadTracker{
			r:       bytes.NewReader(bodyBytes),
			hasBody: len(bodyBytes) > 0,
			outcome: outcome,
		}
	}
	upstreamReq.Body = newTrackedBody()
	upstreamReq.GetBody = func() (io.ReadCloser, error) {
		return newTrackedBody(), nil
	}
	upstreamReq.ContentLength = int64(len(bodyBytes))
	upstreamReq.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
	upstreamReq.URL.Path = reqPath

	var preSendDraftSnap PreSendDraftSnapshot
	if preserveDraft && (cascadeID != "" || draftScopeKey != "") {
		p.ProtectDraftForPreservedToolOp(cascadeID, draftScopeKey, time.Now().UnixMilli())
	} else if !preserveDraft && (cascadeID != "" || draftScopeKey != "") {
		preSendDraftSnap = p.CapturePreSendDraftSnapshotForNode(nodeScope, cascadeID, draftScopeKey, draftExclusiveScope, draftBaseRev, hasDraftBaseRev, draftOriginWriter)
		if hasDraftSentAttachments {
			preSendDraftSnap.SentAttachmentIDs = draftSentAttachmentIDs
			preSendDraftSnap.HasSentAttachmentIDs = true
		}
		if draftSyncedTextHash != "" {
			preSendDraftSnap.SyncedTextHash = draftSyncedTextHash
		}
		if draftPreSubmitSeq > 0 {
			preSendDraftSnap.PreSubmitMaxClientSeq = draftPreSubmitSeq
		}
	}

	rw := newBufferedResponseWriter()
	defer rw.release()
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					outcome.abortedMidStream.Store(true)
					return
				}
				panic(rec)
			}
		}()
		outcome.dispatchedToUpstream.Store(true)
		rp.ServeHTTP(rw, upstreamReq)
	}()

	respBody := rw.body.Bytes()
	abortedMidStream := outcome.abortedMidStream.Load()
	transportErr := outcome.getTransportErr()
	preConnectFail := outcome.isProvablePreConnectFailure()

	finalLedgerState := SendLedgerStateUnknown
	recordedStatus := rw.statusCode
	if !rw.wroteHeader {
		recordedStatus = http.StatusBadGateway
	}

	hasDraftProvenance := hasDraftBaseRev || draftOriginWriter != "" || draftScopeKey != ""
	if !abortedMidStream && transportErr == nil && rw.wroteHeader && rw.statusCode >= 200 && rw.statusCode < 300 {
		accepted2xx, definiteBizErr := ClassifySendUpstream2xxBody(respBody, rw.header, hadConnectProtocolHeader, hasDraftProvenance)
		if clientMsgID != "" {
			rw.header.Set("X-Client-Message-Id", clientMsgID)
		}
		if accepted2xx {
			upstreamSucceeded = true
			finalLedgerState = SendLedgerStateDelivered
			if !isSendProtoResponse(rw.header) && isSpaceOnly(respBody) {
				respBody = []byte("{}")
			}
			rw.header.Set(HeaderMgySendStatus, SendStatusAccepted)
		} else if definiteBizErr {
			upstreamSucceeded = false
			// A business error after dispatch proves neither non-delivery nor a safe retry.
			finalLedgerState = SendLedgerStateUnknown
			annotateUpstreamErrorHeader(rw.header, recordedStatus, respBody)
			rw.header.Set(HeaderMgySendStatus, SendStatusUnknown)
		} else {
			upstreamSucceeded = false
			finalLedgerState = SendLedgerStateUnknown
			rw.header.Set(HeaderMgySendStatus, SendStatusUnknown)
		}
	} else if preConnectFail {
		finalLedgerState = SendLedgerStateNotForwarded
		if recordedStatus < 400 {
			recordedStatus = http.StatusBadGateway
		}
		if len(respBody) == 0 {
			respBody = []byte(`{"code":"upstream_connect_failed","error":"upstream connection refused before request dispatch","state":"not_forwarded"}`)
		}
		rw.header.Set("Content-Type", "application/json; charset=utf-8")
		rw.header.Set(HeaderMgySendStatus, SendStatusNotForwarded)
		rw.header.Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		if clientMsgID != "" {
			rw.header.Set("X-Client-Message-Id", clientMsgID)
		}
	} else if !abortedMidStream && transportErr == nil && rw.wroteHeader && rw.statusCode >= 300 {
		payloadReachedUpstream := outcome.wroteToWire.Load() ||
			outcome.bodyRead.Load() ||
			outcome.upstreamReadBytes.Load() > 0 ||
			len(bodyBytes) == 0
		if clientMsgID != "" {
			rw.header.Set("X-Client-Message-Id", clientMsgID)
		}
		annotateUpstreamErrorHeader(rw.header, recordedStatus, respBody)
		if isProvableUnacceptedUpstreamHTTPStatus(recordedStatus) || !payloadReachedUpstream {
			finalLedgerState = SendLedgerStateNotForwarded
			rw.header.Set(HeaderMgySendStatus, SendStatusNotForwarded)
		} else {
			finalLedgerState = SendLedgerStateUnknown
			rw.header.Set(HeaderMgySendStatus, SendStatusUnknown)
			if rw.header.Get(HeaderMgyError) == "" {
				rw.header.Set(HeaderMgyError, ErrCodeUpstreamProxyError)
			}
		}
	} else {
		finalLedgerState = SendLedgerStateUnknown
		recordedStatus = http.StatusBadGateway
		respBody = []byte(`{"code":"delivery_outcome_unknown","error":"upstream connection lost after dispatch; check /gateway/delivery-receipt","state":"unknown"}`)
		rw.header = make(http.Header)
		rw.header.Set("Content-Type", "application/json; charset=utf-8")
		rw.header.Set(HeaderMgySendStatus, SendStatusUnknown)
		rw.header.Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		if clientMsgID != "" {
			rw.header.Set("X-Client-Message-Id", clientMsgID)
		}
	}

	if upstreamSucceeded && (cascadeID != "" || draftScopeKey != "") {
		if preserveDraft {
			p.ProtectDraftForPreservedToolOp(cascadeID, draftScopeKey, time.Now().UnixMilli())
		} else {
			p.MarkDraftSentConditional(preSendDraftSnap, origDraftMatchPayload)
		}
		if cascadeID != "" {
			ClearProceedDismissed(cascadeID)
			ClearTrajectoryCache(cascadeID)
			if preserveDraft {
				recordCascadeActivityWithoutUserInput(cascadeID, time.Now())
			} else {
				recordUserSubmitTime(cascadeID, sendStartedAt)
			}
			MarkCascadeMutated(cascadeID, 4*time.Second)
			ClearPendingMessagesCache(cascadeID)
			if supersedesMsgID != "" || supersedesClientID != "" {
				p.cleanupSupersededQueuedMessage(cascadeID, supersedesMsgID, supersedesClientID, port, token)
			}
		}
		if cascadeID != "" {
			p.notifyStreamTouch(cascadeID)
		}
	}
	if idempEntry != nil {
		p.completeSendIdempotency(nodeScope, upstreamTarget, cascadeID, clientMsgID, idempEntry, finalLedgerState, recordedStatus, rw.header, respBody)
	}
	if r.Context().Err() != nil {
		if upstreamSucceeded {
			slog.Info("[Proxy] SendUserCascadeMessage completed upstream after client disconnected",
				"cascadeId", shortCascadeID(cascadeID), "status", recordedStatus)
		} else {
			slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream failed after client disconnected",
				"cascadeId", shortCascadeID(cascadeID), "state", finalLedgerState, "status", recordedStatus)
		}
		return
	}

	// Copy headers from upstream
	for k, vv := range rw.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	if upstreamSucceeded {
		if !isSendProtoResponse(rw.header) {
			w.Header().Set("Content-Type", "application/json")
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(respBody)))
		w.WriteHeader(recordedStatus)
		w.Write(respBody)
		if verboseRPC {
			slog.Info("[Proxy] SendUserCascadeMessage upstream success", "status", recordedStatus, "bodyLen", len(respBody))
		}
	} else {
		if len(respBody) > 0 {
			w.Header().Set("Content-Length", strconv.Itoa(len(respBody)))
		}
		w.WriteHeader(recordedStatus)
		if len(respBody) > 0 {
			w.Write(respBody)
		}
		slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream non-success",
			"cascadeId", shortCascadeID(cascadeID), "state", finalLedgerState, "status", recordedStatus)
	}
}

func (p *Proxy) setCascadePlanExecuteAnnotation(cascadeID string, port int, token string, enabled bool) bool {
	if cascadeID == "" || port == 0 || p.shortClient == nil {
		return false
	}
	payload, err := json.Marshal(map[string]interface{}{
		"cascadeId":        cascadeID,
		"mergeAnnotations": true,
		"annotations": map[string]interface{}{
			"planExecute": enabled,
		},
	})
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	annURL := p.upstreamLSURL(port, "UpdateConversationAnnotations")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, annURL, bytes.NewReader(payload))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.shortClient.Do(req)
	if err != nil {
		slog.Warn("[Proxy] UpdateConversationAnnotations(planExecute) failed (will retry on next turn)",
			"cascadeId", shortCascadeID(cascadeID), "enabled", enabled, "err", err)
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.Warn("[Proxy] UpdateConversationAnnotations(planExecute) returned non-2xx (will retry on next turn)",
			"cascadeId", shortCascadeID(cascadeID), "enabled", enabled, "status", resp.StatusCode)
		return false
	}
	return true
}

func (p *Proxy) handleJetboxWriteState(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	// Protect against OOM for excessively large state requests by limiting to 5MB
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, `{"error":"failed to read request body"}`, http.StatusBadRequest)
		return
	}
	defer cleanup()
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	forwardBody := bodyBytes
	var stateReq struct {
		AppState struct {
			LastSelectedAgentModel string `json:"lastSelectedAgentModel"`
		} `json:"appState"`
	}
	if err := json.Unmarshal(bodyBytes, &stateReq); err == nil {
		model := strings.TrimSpace(stateReq.AppState.LastSelectedAgentModel)
		if model != "" {
			p.ensureLiveModels(r.Context())
			cascadeID := r.Header.Get("X-Cascade-Id")
			if cascadeID == "" {
				cascadeID = r.URL.Query().Get("cascade_id")
			}
			// Guard against async client switchModel(activeModelEnum) races: synthetic
			// Orchestrator+effort options omit Enum so older clients fall back to the bare
			// anchor enum (e.g. MODEL_PLACEHOLDER_M537) in JetboxWriteState. Do not let
			// that overwrite an already-recorded specific Orchestrator+effort model.
			preserveOrchEffort := false
			if cascadeID != "" && isBareOrchestratorAnchor(model) {
				if existingModel, _ := GetCascadeModel(cascadeID); isSyntheticOrchestratorID(existingModel) {
					preserveOrchEffort = true
				}
			}
			resolvedEnum := resolveModelEnum(model)
			if !preserveOrchEffort {
				canonicalName := canonicalModelName(model)
				if canonicalName == "" {
					canonicalName = model
				}
				var lastCfgObj interface{}
				if lastCfg := p.GetCascadeConfig(cascadeID, 0, ""); len(lastCfg) > 0 {
					_ = json.Unmarshal(lastCfg, &lastCfgObj)
				}
				patched := applyModelToCascadeConfig(lastCfgObj, resolvedEnum, canonicalName)
				recordedName := effectiveCascadeModelName(patched, canonicalName)
				if patchedBytes, err := json.Marshal(patched); err == nil {
					SetLastKnownCascadeConfig(patchedBytes)
					if cascadeID != "" {
						SetCascadeModel(cascadeID, recordedName, patchedBytes)
						ClearTrajectoryCache(cascadeID)
					}
				}
				if verboseRPC {
					slog.Info(fmt.Sprintf("[Proxy] JetboxWriteState: cached active model %s (%s)", recordedName, resolvedEnum), "cascadeId", shortCascadeID(cascadeID))
				}
			}
			// Normalize non-enum model IDs (e.g. synthetic Orchestrator IDs sent by iOS/Android/Web)
			// to a valid upstream MODEL_* protobuf enum before forwarding JetboxWriteState upstream.
			if !strings.HasPrefix(model, "MODEL_") && resolvedEnum != "" {
				var rawState map[string]interface{}
				if err := json.Unmarshal(bodyBytes, &rawState); err == nil {
					if appState, ok := rawState["appState"].(map[string]interface{}); ok && appState != nil {
						appState["lastSelectedAgentModel"] = resolvedEnum
						if rewritten, err := json.Marshal(rawState); err == nil {
							forwardBody = rewritten
						}
					}
				}
			}
		}
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(forwardBody))
	fwdReq.ContentLength = int64(len(forwardBody))
	fwdReq.Header.Set("Content-Length", strconv.Itoa(len(forwardBody)))
	rp.ServeHTTP(w, fwdReq)
}

func (p *Proxy) handleArtifactProxy(w http.ResponseWriter, r *http.Request) {
	if pr, okPr := p.resolveLivePrincipal(r); !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	} else if pr != nil && !pr.IsAdmin() {
		resolved, err := ResolveLocalFilePath(r.URL.Path, "")
		if err != nil || resolved == "" || !p.canPrincipalAccessFilePath(pr, resolved) {
			writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该资源文件")
			return
		}
	}
	// Transparently unwrap Stitch/MCP JSON-enveloped image files ({"imageMetadata":...,"dataString":"iVBOR..."})
	// saved under .png/.jpg/.webp/.gif in brain/artifacts so desktop & mobile viewers never fail with "加载图片失败".
	if resolved, err := ResolveLocalFilePath(r.URL.Path, ""); err == nil && resolved != "" {
		if decoded, mimeType, modTime, ok := tryReadUnwrappedJSONImagePath(resolved); ok {
			w.Header().Set("Content-Type", mimeType)
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
			http.ServeContent(w, r, filepath.Base(resolved), modTime, bytes.NewReader(decoded))
			return
		}
	}

	p.mu.RLock()
	rp := p.activeProxy
	token := p.activeToken
	p.mu.RUnlock()

	if rp == nil {
		if resolved, err := ResolveLocalFilePath(r.URL.Path, ""); err == nil && resolved != "" {
			if fi, statErr := os.Stat(resolved); statErr == nil && fi.Mode().IsRegular() {
				if isImageArtifactExt(filepath.Ext(resolved)) {
					if data, readErr := os.ReadFile(resolved); readErr == nil {
						if mimeType, ok := sniffValidRasterImageMime(data); ok {
							w.Header().Set("Content-Type", mimeType)
							http.ServeContent(w, r, filepath.Base(resolved), fi.ModTime(), bytes.NewReader(data))
							return
						}
					}
				}
			}
		}
		if fileRes, err := GetFileContent(r.URL.Path, ""); err == nil {
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(fileRes.Content))
			return
		}
		http.Error(w, "Antigravity instance unavailable", http.StatusServiceUnavailable)
		return
	}

	// Upstream LanguageServer /static/artifacts/* authenticates strictly via ?csrf=<token> query param
	// (ignoring x-codeium-csrf-token header). Inject/refresh the active upstream token for authenticated
	// gateway requests so stale tabs or gateway restarts never trigger 401 "Failed to load image".
	fwdReq := r
	if token != "" {
		fwdReq = r.Clone(r.Context())
		q := fwdReq.URL.Query()
		if q.Get("csrf") != token {
			q.Set("csrf", token)
			fwdReq.URL.RawQuery = q.Encode()
		}
	}
	rp.ServeHTTP(w, fwdReq)
}

func (p *Proxy) handleStartCascadeProxy(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}

	var rawMap map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawMap); err == nil {
		if pr != nil && !pr.IsAdmin() {
			var targetPID string
			var targetURIs []string
			if cfg, ok := rawMap["projectEnvConfig"].(map[string]interface{}); ok && cfg != nil {
				if pid, ok := cfg["projectId"].(string); ok {
					targetPID = strings.TrimSpace(pid)
				}
			}
			if wsRaw, ok := rawMap["workspaceUris"].([]interface{}); ok {
				for _, u := range wsRaw {
					if s, ok := u.(string); ok && strings.TrimSpace(s) != "" {
						targetURIs = append(targetURIs, strings.TrimSpace(s))
					}
				}
			}
			if targetPID == "" && len(targetURIs) == 0 {
				targetPID = "outside-of-project"
			}
			if !canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, targetPID, targetURIs) {
				writePolicyForbidden(w, "project_forbidden", "当前账号无权在该项目下新建会话")
				return
			}
		}
		if src, ok := rawMap["source"].(string); !ok || src == "" || src == "CORTEX_TRAJECTORY_SOURCE_UNSPECIFIED" {
			rawMap["source"] = "CORTEX_TRAJECTORY_SOURCE_INTERACTIVE_CASCADE"
		}
		if modifiedBytes, err := json.Marshal(rawMap); err == nil {
			bodyBytes = modifiedBytes
		}
	}

	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(bodyBytes)), nil
	}
	r.ContentLength = int64(len(bodyBytes))
	r.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
	r.URL.Path = reqPath

	if pr != nil && !pr.IsAdmin() {
		rec := newBufferedResponseWriter()
		defer rec.release()
		rp.ServeHTTP(rec, r)
		if rec.statusCode >= 200 && rec.statusCode < 300 {
			var res struct {
				CascadeID string `json:"cascadeId"`
			}
			if json.Unmarshal(rec.body.Bytes(), &res) == nil && strings.TrimSpace(res.CascadeID) != "" {
				_, _ = p.ensureCascadeCeilingForPrincipal(r.Context(), pr, strings.TrimSpace(res.CascadeID))
			}
		}
		for k, vals := range rec.header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(rec.statusCode)
		_, _ = w.Write(rec.body.Bytes())
		return
	}

	rp.ServeHTTP(w, r)
}

func isBrainDirNotEmptyDeleteError(respBody []byte, cascadeID string) bool {
	if cascadeID == "" || len(respBody) == 0 {
		return false
	}
	lower := strings.ToLower(string(respBody))
	return strings.Contains(lower, "directory not empty") &&
		strings.Contains(lower, "brain") &&
		strings.Contains(lower, strings.ToLower(cascadeID))
}

func (p *Proxy) handleDeleteCascadeTrajectory(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var reqData struct {
		CascadeID string `json:"cascadeId"`
	}
	_ = json.Unmarshal(bodyBytes, &reqData)
	if _, allowed := p.requireCascadeAccess(w, r, reqData.CascadeID); !allowed {
		return
	}

	// SEC-7: Strict allowlist — cascade IDs are UUID-like alphanumeric strings.
	// Rejects any ID containing path separators, null bytes, or shell metacharacters.
	isSafeCascadeID := cascadeIDRe.MatchString(reqData.CascadeID)

	// S3 fix: only set the in-memory tombstone pre-emptively (so stream/list filters
	// hide the cascade immediately). File deletion is deferred to the success branch
	// below — doing it here would permanently destroy local files if upstream rejects.
	if isSafeCascadeID {
		RecordDeletedCascade(reqData.CascadeID)
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	rec := newBufferedResponseWriter()
	defer func() {
		if rec != nil {
			rec.release()
		}
	}()
	rp.ServeHTTP(rec, fwdReq)

	// Upstream language_server can fail midway through DeleteCascadeTrajectory with
	// "unlinkat ~/.gemini/antigravity/brain/<id>: directory not empty" (e.g. lingering
	// .user_uploaded subdir), leaving a half-deleted zombie in memory after already
	// deleting the .db / summary / annotations. Clean the brain dir and retry once.
	if isSafeCascadeID && rec.statusCode >= 500 && isBrainDirNotEmptyDeleteError(rec.body.Bytes(), reqData.CascadeID) {
		if brainDir := resolveAntigravitySubPath("brain", reqData.CascadeID); brainDir != "" {
			if rmErr := os.RemoveAll(brainDir); rmErr == nil {
				slog.Warn("[Proxy] DeleteCascadeTrajectory hit brain directory-not-empty; cleaned brain dir and retrying",
					"cascadeId", shortCascadeID(reqData.CascadeID))
				rec.release()
				rec = newBufferedResponseWriter()
				retryReq := r.Clone(r.Context())
				retryReq.URL.Path = reqPath
				retryReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				retryReq.ContentLength = int64(len(bodyBytes))
				rp.ServeHTTP(rec, retryReq)
			}
		}
	}

	if rec.statusCode >= 200 && rec.statusCode < 300 {
		if isSafeCascadeID {
			RecordDeletedCascade(reqData.CascadeID)
			ClearTrajectoryCache(reqData.CascadeID)
			ClearCascadeMuted(reqData.CascadeID)
			p.cancelProjectOverrideHeal(reqData.CascadeID)
			_ = deleteConversationProjectOverride(reqData.CascadeID)
			p.summariesHub.DeleteEntry(reqData.CascadeID)
			p.notifySideQuestionDeleted(reqData.CascadeID)
			// Clean up local files only after upstream confirms deletion.
			cockpit.ArchiveConversationTokens(reqData.CascadeID)
			for _, agDir := range antigravityHomeCandidates() {
				annPath := filepath.Join(agDir, "annotations", reqData.CascadeID+".pbtxt")
				_ = os.Remove(annPath)

				convDir := filepath.Join(agDir, "conversations")
				_ = os.Remove(filepath.Join(convDir, reqData.CascadeID+".db"))
				_ = os.Remove(filepath.Join(convDir, reqData.CascadeID+".db-wal"))
				_ = os.Remove(filepath.Join(convDir, reqData.CascadeID+".db-shm"))

				brainDir := filepath.Join(agDir, "brain", reqData.CascadeID)
				_ = os.RemoveAll(brainDir)
			}
			slog.Info(fmt.Sprintf("[Proxy] 🗑️ 删除会话: %s", shortCascadeID(reqData.CascadeID)))
		}
	} else if rec.statusCode >= 400 {
		// Upstream explicitly rejected deletion; release the tombstone so the cascade reappears.
		if isSafeCascadeID {
			RemoveDeletedCascadeTombstone(reqData.CascadeID)
		}
	}

	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.statusCode)
	w.Write(rec.body.Bytes())
}

func (p *Proxy) handleDeleteAgentMessage(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string, port int, token string) {
	supersedesClientID := strings.TrimSpace(r.Header.Get(headerSupersedesClientMsgID))
	r.Header.Del(headerSupersedesClientMsgID)
	if supersedesClientID != "" {
		p.markClientMessageSuperseded(supersedesClientID)
	}

	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var reqData struct {
		MessageID string `json:"messageId"`
		Recipient string `json:"recipient"`
	}
	_ = json.Unmarshal(bodyBytes, &reqData)

	cascadeID := strings.TrimSpace(reqData.Recipient)
	messageID := strings.TrimSpace(reqData.MessageID)
	if cascadeID != "" {
		if _, allowed := p.requireCascadeAccess(w, r, cascadeID); !allowed {
			return
		}
	}

	// When a client cancels/edits an optimistic queued item ("queue-...") before the server ID is
	// known, resolve and delete it directly via its clientMessageId without sending a bogus id upstream.
	if (messageID == "" || strings.HasPrefix(messageID, "queue-")) && supersedesClientID != "" && cascadeID != "" {
		ClearPendingMessagesCache(cascadeID)
		p.cleanupSupersededQueuedMessage(cascadeID, "", supersedesClientID, port, token)
		p.notifyStreamTouch(cascadeID)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
		return
	}

	if messageID != "" {
		RecordDeletedMessage(cascadeID, messageID)
		RemovePendingMessageFromCache(cascadeID, messageID)
	}
	ClearPendingMessagesCache(cascadeID)

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	rec := newBufferedResponseWriter()
	defer rec.release()
	rp.ServeHTTP(rec, fwdReq)

	if rec.statusCode >= 200 && rec.statusCode < 300 {
		if messageID != "" {
			RemovePendingMessageFromCache(cascadeID, messageID)
		}
		ClearPendingMessagesCache(cascadeID)
		if cascadeID != "" {
			p.notifyStreamTouch(cascadeID)
		}
	} else if rec.statusCode >= 400 {
		if messageID != "" {
			RemoveDeletedMessageTombstone(cascadeID, messageID)
		}
	}

	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.statusCode)
	w.Write(rec.body.Bytes())
}

func (p *Proxy) handleUpdateConversationAnnotations(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var payload struct {
		CascadeIDs  []string `json:"cascadeIds"`
		CascadeID   string   `json:"cascadeId"`
		Annotations struct {
			Title            string  `json:"title"`
			MarkedAsUnread   *bool   `json:"markedAsUnread,omitempty"`
			LastUserViewTime string  `json:"lastUserViewTime,omitempty"`
			Pinned           *bool   `json:"pinned,omitempty"`
			Archived         *bool   `json:"archived,omitempty"`
			Starred          *bool   `json:"starred,omitempty"`
			PermissionPreset *string `json:"permissionPreset,omitempty"`
			ProjectID        *string `json:"projectId,omitempty"`
		} `json:"annotations"`
		MergeAnnotations *bool `json:"mergeAnnotations,omitempty"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err == nil {
		allIDs := payload.CascadeIDs
		if len(allIDs) == 0 && payload.CascadeID != "" {
			allIDs = []string{payload.CascadeID}
		}
		for _, cid := range allIDs {
			if cid != "" && !cascadeIDRe.MatchString(cid) {
				writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
				return
			}
		}

		pr, okPr := p.resolveLivePrincipal(r)
		if !okPr {
			writePolicyUnauthorized(w, "登录态已失效或账号已停用")
			return
		}
		if pr != nil && !pr.IsAdmin() {
			for _, cid := range allIDs {
				if cid != "" && !p.canPrincipalAccessCascadeID(pr, cid) {
					writePolicyForbidden(w, "project_forbidden", "当前账号无权修改该会话属性")
					return
				}
			}
			if payload.Annotations.PermissionPreset != nil {
				reqPreset := strings.TrimSpace(*payload.Annotations.PermissionPreset)
				if reqPreset == "" {
					globalState := p.resolveGlobalPermissionState(r.Context())
					if pr.AntigravityPresetExceedsCeiling(globalState.Mode) {
						writePolicyForbidden(w, "permission_ceiling_exceeded", "宿主默认权限高于你的账号上限，无法恢复继承默认权限")
						return
					}
				} else if pr.AntigravityPresetExceedsCeiling(reqPreset) {
					writePolicyForbidden(w, "permission_ceiling_exceeded", "请求的权限档位超过管理员为当前账号设置的 Antigravity 权限上限")
					return
				}
				for _, cid := range allIDs {
					if cid == "" {
						continue
					}
					if curOverride := p.resolveCascadeOverrideMode(r.Context(), cid); curOverride != "" && pr.AntigravityPresetExceedsCeiling(curOverride) {
						writePolicyForbidden(w, "permission_ceiling_exceeded", "该会话由更高权限用户配置，当前账号无法降级或修改其权限")
						return
					}
				}
			}
			if payload.Annotations.ProjectID != nil {
				targetPID := strings.TrimSpace(*payload.Annotations.ProjectID)
				if ov, err := p.resolveMoveTargetProject(targetPID, ""); err == nil {
					var targetURIs []string
					if ov.WorkspaceURI != "" {
						targetURIs = []string{ov.WorkspaceURI}
					}
					if !canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, ov.ProjectID, targetURIs) {
						writePolicyForbidden(w, "project_forbidden", "当前账号无权将会话移入目标项目")
						return
					}
				}
			}
		}

		var activeIDs []string
		for _, cid := range allIDs {
			if !IsDeletedCascade(cid) {
				activeIDs = append(activeIDs, cid)
			}
		}
		if len(activeIDs) == 0 && len(allIDs) > 0 {
			// All requested cascades are deleted tombstones; absorb without reviving upstream
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("{}"))
			return
		}

		title := strings.TrimSpace(payload.Annotations.Title)
		if title != "" && title != "未命名会话" {
			for _, cid := range activeIDs {
				if cid != "" {
					setCachedCascadeTitle(cid, title)
					writeAnnotationTitle(cid, title)
					p.MarkConversationTitleUserEdited(cid, title)
				}
			}
		}

		if payload.Annotations.Pinned != nil {
			for _, cid := range activeIDs {
				if cid != "" {
					writeAnnotationPinned(cid, *payload.Annotations.Pinned)
				}
			}
			p.SyncPinnedConversationFromAnnotation(activeIDs, *payload.Annotations.Pinned)
			p.invalidateAllTrajectories()
		}

		if payload.Annotations.Archived != nil {
			for _, cid := range activeIDs {
				if cid != "" {
					writeAnnotationArchived(cid, *payload.Annotations.Archived)
					if *payload.Annotations.Archived {
						p.notifyCascadeAlertCleared(cid, "archived", "COMPLETED")
					}
				}
			}
			p.invalidateAllTrajectories()
		}

		if payload.Annotations.Starred != nil {
			for _, cid := range activeIDs {
				if cid != "" {
					writeAnnotationStarred(cid, *payload.Annotations.Starred)
				}
			}
			p.invalidateAllTrajectories()
		}

		var pendingPermPreset *string
		if payload.Annotations.PermissionPreset != nil {
			v := strings.TrimSpace(*payload.Annotations.PermissionPreset)
			pendingPermPreset = &v
		}

		var pendingProjectID *string
		if payload.Annotations.ProjectID != nil {
			v := strings.TrimSpace(*payload.Annotations.ProjectID)
			pendingProjectID = &v
		}

		hasOtherAnnotations := title != "" ||
			payload.Annotations.MarkedAsUnread != nil ||
			strings.TrimSpace(payload.Annotations.LastUserViewTime) != "" ||
			payload.Annotations.Pinned != nil ||
			payload.Annotations.Archived != nil ||
			payload.Annotations.Starred != nil ||
			pendingPermPreset != nil

		// If the caller only updates annotations.projectId, route directly through the unified
		// MoveConversationProject pipeline (L1 persistence + JetboxWriteSummary + Cloud sync)
		// because upstream UpdateConversationAnnotations strips projectId on local conversations.
		if pendingProjectID != nil && !hasOtherAnnotations && len(activeIDs) > 0 {
			for _, cid := range activeIDs {
				if cid == "" {
					continue
				}
				if _, status, moveErr := p.MoveConversationProject(r.Context(), cid, *pendingProjectID, ""); moveErr != nil {
					writeJSONError(w, moveErr.Error(), status)
					return
				}
			}
			p.SuppressDesktopFocus(AntiReflectionDuration)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}

		// Backward compatibility: normalize legacy SetCascadeTrajectoryMetadata for upstream
		if strings.HasSuffix(reqPath, "/SetCascadeTrajectoryMetadata") {
			reqPath = strings.Replace(reqPath, "SetCascadeTrajectoryMetadata", "UpdateConversationAnnotations", 1)
			normalizedBody, _ := json.Marshal(map[string]interface{}{
				"cascadeIds":       allIDs,
				"annotations":      payload.Annotations,
				"mergeAnnotations": true,
			})
			bodyBytes = normalizedBody
		}

		p.SuppressDesktopFocus(AntiReflectionDuration)

		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		fwdReq.ContentLength = int64(len(bodyBytes))
		if pendingPermPreset != nil || pendingProjectID != nil {
			rw := newBufferedResponseWriter()
			defer rw.release()
			rp.ServeHTTP(rw, fwdReq)
			if rw.statusCode >= 200 && rw.statusCode < 400 {
				if pendingPermPreset != nil {
					upPreset := upstreamPresetForCanonicalMode(*pendingPermPreset)
					for _, cid := range activeIDs {
						if cid != "" {
							writeAnnotationPermissionPreset(cid, upPreset)
							ObserveUpstreamCascadePermissionPreset(cid, upPreset)
							stripCachedCascadePermissionConfig(cid)
							ClearTrajectoryCache(cid)
						}
					}
					p.invalidateAllTrajectories()
				}
				if pendingProjectID != nil {
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						if _, _, moveErr := p.MoveConversationProject(r.Context(), cid, *pendingProjectID, ""); moveErr != nil {
							slog.Warn(fmt.Sprintf("[Proxy] UpdateConversationAnnotations projectId sync failed for %s", shortCascadeID(cid)), "err", moveErr)
						}
					}
				}
			}
			for k, vals := range rw.header {
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(rw.statusCode)
			_, _ = w.Write(rw.body.Bytes())
			return
		}
		rp.ServeHTTP(w, fwdReq)
		return
	}

	p.SuppressDesktopFocus(AntiReflectionDuration)

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	rp.ServeHTTP(w, fwdReq)
}

// HandleArchiveCascade serves POST /gateway/cascade/archive (Antigravity 2.35+ archive / unarchive,
// including directly archiving running conversations).
func (p *Proxy) HandleArchiveCascade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID string `json:"cascadeId"`
		Archived  *bool  `json:"archived"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}
	if _, allowed := p.requireCascadeAccess(w, r, cascadeID); !allowed {
		return
	}
	archived := true
	if req.Archived != nil {
		archived = *req.Archived
	}

	writeAnnotationArchived(cascadeID, archived)

	if port, _ := p.ActiveUpstream(); port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, status, err := p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
			"cascadeIds":       []string{cascadeID},
			"annotations":      map[string]interface{}{"archived": archived},
			"mergeAnnotations": true,
		})
		if err != nil {
			writeJSONError(w, "upstream archive failed: "+err.Error(), http.StatusBadGateway)
			return
		}
		if status >= 400 {
			writeJSONError(w, fmt.Sprintf("upstream archive failed (%d)", status), status)
			return
		}
	}

	p.SuppressDesktopFocus(AntiReflectionDuration)
	p.invalidateAllTrajectories()
	if archived {
		p.notifyCascadeAlertCleared(cascadeID, "archived", "COMPLETED")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":        true,
		"cascadeId": cascadeID,
		"archived":  archived,
	})
}

// QuestionResponse represents an answer to a single question in a multi-question ask_question interaction.
type QuestionResponse struct {
	QuestionIndex     int      `json:"questionIndex"`
	SelectedOptionIDs []string `json:"selectedOptionIds"`
	WriteInResponse   string   `json:"writeInResponse,omitempty"`
	Skipped           bool     `json:"skipped,omitempty"`
}

// InteractionSubmitRequest represents user decision submitted from mobile client.
type InteractionSubmitRequest struct {
	CascadeID         string             `json:"cascadeId"`
	TrajectoryID      string             `json:"trajectoryId"`
	StepIndex         int                `json:"stepIndex"`
	Type              string             `json:"type"` // "permission", "ask_question", "file_permission", "run_command"
	OptionID          string             `json:"optionId,omitempty"`
	Scope             int                `json:"scope,omitempty"`
	Allow             bool               `json:"allow"`
	WriteInResponse   string             `json:"writeInResponse,omitempty"`
	Skipped           bool               `json:"skipped"`
	Target            string             `json:"target,omitempty"`
	QuestionResponses []QuestionResponse `json:"questionResponses,omitempty"`
}

// HandleCascadeInteraction submits user choice to upstream HandleCascadeUserInteraction.
func (p *Proxy) HandleCascadeInteraction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// SEC-3: Limit request body to prevent OOM from oversized payloads.
	body, cleanup, err := readBodyToPool(r.Body, 1*1024*1024)
	if err != nil {
		writeJSONError(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()
	var req InteractionSubmitRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	pr, allowed := p.requireCascadeAccess(w, r, req.CascadeID)
	if !allowed {
		return
	}
	if pr != nil && !pr.IsAdmin() {
		if code, msg := p.ensureCascadeCeilingForPrincipal(r.Context(), pr, req.CascadeID); code != 0 {
			writePolicyForbidden(w, "permission_ceiling_exceeded", msg)
			return
		}
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	type userInteractionPayload struct {
		TrajectoryID        string                 `json:"trajectoryId"`
		StepIndex           int                    `json:"stepIndex"`
		Permission          map[string]interface{} `json:"permission,omitempty"`
		FilePermission      map[string]interface{} `json:"filePermission,omitempty"`
		AskQuestion         map[string]interface{} `json:"askQuestion,omitempty"`
		RunCommand          map[string]interface{} `json:"runCommand,omitempty"`
		ApprovalInteraction map[string]interface{} `json:"approvalInteraction,omitempty"`
		Mcp                 map[string]interface{} `json:"mcp,omitempty"`
		Elicitation         map[string]interface{} `json:"elicitation,omitempty"`
	}

	type rpcRequest struct {
		CascadeID   string                 `json:"cascadeId"`
		Interaction userInteractionPayload `json:"interaction"`
	}

	interaction := userInteractionPayload{
		TrajectoryID: req.TrajectoryID,
		StepIndex:    req.StepIndex,
	}

	switch req.Type {
	case "permission":
		allow := req.Allow
		scope := req.Scope
		denyReason := ""
		if req.Skipped {
			allow = false
		} else if req.OptionID == "5" || !req.Allow {
			allow = false
			denyReason = req.WriteInResponse
		} else {
			allow = true
			if scope <= 0 {
				scope = 1
			}
		}
		interaction.Permission = map[string]interface{}{
			"allow":               allow,
			"scope":               scope,
			"userDenyInstruction": denyReason,
			"editedTarget":        req.Target,
		}

	case "file_permission":
		allow := req.Allow
		scope := req.Scope
		if req.Skipped || req.OptionID == "5" || !req.Allow {
			allow = false
			scope = 0
		} else {
			allow = true
			if scope <= 0 {
				scope = 1
			}
		}
		interaction.FilePermission = map[string]interface{}{
			"allow":           allow,
			"scope":           scope,
			"absolutePathUri": req.Target,
		}

	case "ask_question":
		if req.Skipped {
			numQuestions := len(req.QuestionResponses)
			if numQuestions == 0 {
				numQuestions = 1
			}
			responses := make([]map[string]interface{}, numQuestions)
			for i := 0; i < numQuestions; i++ {
				responses[i] = map[string]interface{}{
					"selectedOptionIds": []string{},
					"writeInResponse":   "",
					"skipped":           true,
				}
			}
			interaction.AskQuestion = map[string]interface{}{
				"responses": responses,
				"cancelled": true,
			}
		} else if len(req.QuestionResponses) > 0 {
			responses := make([]map[string]interface{}, len(req.QuestionResponses))
			for i, qr := range req.QuestionResponses {
				opts := []string{}
				seen := make(map[string]struct{}, len(qr.SelectedOptionIDs))
				for _, oid := range qr.SelectedOptionIDs {
					if oid == "" || oid == "__write_in__" {
						continue
					}
					if _, dup := seen[oid]; dup {
						continue
					}
					seen[oid] = struct{}{}
					opts = append(opts, oid)
				}
				responses[i] = map[string]interface{}{
					"selectedOptionIds": opts,
					"writeInResponse":   strings.TrimSpace(qr.WriteInResponse),
					"skipped":           qr.Skipped,
				}
			}
			interaction.AskQuestion = map[string]interface{}{
				"responses": responses,
				"cancelled": false,
			}
		} else {
			opts := []string{}
			if req.OptionID != "" && req.OptionID != "__write_in__" {
				opts = append(opts, req.OptionID)
			}
			interaction.AskQuestion = map[string]interface{}{
				"responses": []map[string]interface{}{
					{
						"selectedOptionIds": opts,
						"writeInResponse":   strings.TrimSpace(req.WriteInResponse),
						"skipped":           false,
					},
				},
				"cancelled": false,
			}
		}

	case "run_command":
		interaction.RunCommand = map[string]interface{}{
			"confirm":              req.Allow && !req.Skipped,
			"submittedCommandLine": req.Target,
		}

	case "approval", "browser_download":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.ApprovalInteraction = map[string]interface{}{
			"confirm": confirm,
		}

	case "mcp":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.Mcp = map[string]interface{}{
			"confirm": confirm,
		}

	case "elicitation":
		action, contentJSON := p.buildElicitationResponse(req, port, token)
		elicit := map[string]interface{}{
			"action": action,
		}
		if contentJSON != "" {
			elicit["contentJson"] = contentJSON
		}
		interaction.Elicitation = elicit

	default:
		interaction.Permission = map[string]interface{}{
			"allow":               req.Allow && !req.Skipped,
			"scope":               req.Scope,
			"userDenyInstruction": req.WriteInResponse,
		}
	}

	rpcReq := rpcRequest{
		CascadeID:   req.CascadeID,
		Interaction: interaction,
	}

	bodyBytes, err := json.Marshal(rpcReq)
	if err != nil {
		writeJSONError(w, "failed to encode: "+err.Error(), http.StatusInternalServerError)
		return
	}

	url := p.upstreamLSURL(port, "HandleCascadeUserInteraction")
	upstreamReq, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		writeJSONError(w, "failed to create upstream request: "+err.Error(), http.StatusInternalServerError)
		return
	}

	upstreamReq.Header.Set("Content-Type", "application/json")
	upstreamReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		upstreamReq.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(upstreamReq)
	if err != nil {
		writeJSONError(w, "upstream call failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		slog.Warn(fmt.Sprintf("[Proxy] HandleCascadeUserInteraction error (%d): %s", resp.StatusCode, string(respBody)))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		w.Write(respBody)
		return
	}

	// Invalidate cache immediately so next poll and stream capture the new active state
	ClearTrajectoryCache(req.CascadeID)
	MarkCascadeMutated(req.CascadeID, 4*time.Second)
	p.notifyStreamTouch(req.CascadeID)

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"success":true}`))
}

// handleCascadeTaskStop terminates a specific running background step via CancelCascadeSteps.
func (p *Proxy) handleCascadeTaskStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		CascadeID  string `json:"cascadeId"`
		CascadeID2 string `json:"cascade_id"`
		StepIndex  *int   `json:"stepIndex"`
		StepIndex2 *int   `json:"step_index"`
		TaskID     string `json:"taskId"`
		TaskID2    string `json:"task_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" {
		cascadeID = strings.TrimSpace(req.CascadeID2)
	}
	if cascadeID == "" {
		http.Error(w, `{"error":"missing cascadeId"}`, http.StatusBadRequest)
		return
	}
	if _, allowed := p.requireCascadeAccess(w, r, cascadeID); !allowed {
		return
	}

	taskID := strings.TrimSpace(req.TaskID)
	if taskID == "" {
		taskID = strings.TrimSpace(req.TaskID2)
	}

	stepIndex := -1
	hasExplicitStep := false
	if req.StepIndex != nil && *req.StepIndex >= 0 {
		stepIndex = *req.StepIndex
		hasExplicitStep = true
	} else if req.StepIndex2 != nil && *req.StepIndex2 >= 0 {
		stepIndex = *req.StepIndex2
		hasExplicitStep = true
	}

	if !hasExplicitStep && taskID != "" {
		if idx := strings.LastIndex(taskID, "task-"); idx != -1 {
			if num, err := strconv.Atoi(taskID[idx+5:]); err == nil && num >= 0 {
				stepIndex = num
				hasExplicitStep = true
			}
		}
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	if !hasExplicitStep {
		rawResp, err := p.fetchUpstreamTrajectory(cascadeID, port, token)
		if err == nil && rawResp != nil {
			details := p.ParseTrajectoryDetailsCached(rawResp)
			for _, t := range details.RunningTasks {
				if taskID == "" || t.ID == taskID || strings.HasSuffix(t.ID, "/"+taskID) || strings.HasSuffix(taskID, "/"+t.ID) {
					stepIndex = t.StepIndex
					break
				}
			}
			if stepIndex < 0 && taskID == "" && len(details.RunningTasks) == 1 {
				stepIndex = details.RunningTasks[0].StepIndex
			}
		}
	}

	if stepIndex < 0 {
		writeJSONError(w, "no matching running task found", http.StatusNotFound)
		return
	}

	if err := p.CancelCascadeStep(cascadeID, stepIndex, port, token); err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] CancelCascadeStep failed (cascade: %s, step: %d)", cascadeID, stepIndex), "err", err)
		writeJSONError(w, "cancel step failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Immediately invalidate trajectory cache so next stream tick picks up the changed status
	ClearTrajectoryCache(cascadeID)
	MarkCascadeMutated(cascadeID, 4*time.Second)
	ClearPendingMessagesCache(cascadeID)
	p.notifyStreamTouch(cascadeID)

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"success":true}`))
}

// HandleCascadeRevertPreview handles POST /gateway/cascade/revert/preview.
func (p *Proxy) HandleCascadeRevertPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req RevertPreviewRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&req); err != nil {
		writeJSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.CascadeID = strings.TrimSpace(req.CascadeID)
	if req.CascadeID == "" {
		writeJSONError(w, "cascadeId is required", http.StatusBadRequest)
		return
	}
	if _, allowed := p.requireCascadeAccess(w, r, req.CascadeID); !allowed {
		return
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	res, err := p.GetRevertPreview(req.CascadeID, req.StepIndex, req.TargetStepIndex, port, token)
	if err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] Revert preview failed for cascade %s (step %d)", shortCascadeID(req.CascadeID), req.StepIndex), "err", err)
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data, err := json.Marshal(res)
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// HandleCascadeRevertExecute handles POST /gateway/cascade/revert/execute.
func (p *Proxy) HandleCascadeRevertExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req RevertExecuteRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&req); err != nil {
		writeJSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.CascadeID = strings.TrimSpace(req.CascadeID)
	if req.CascadeID == "" {
		writeJSONError(w, "cascadeId is required", http.StatusBadRequest)
		return
	}
	if _, allowed := p.requireCascadeAccess(w, r, req.CascadeID); !allowed {
		return
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	targetIndex, err := p.ExecuteRevert(req.CascadeID, req.StepIndex, req.TargetStepIndex, req.ConversationOnly, port, token)
	if err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] Revert execute failed for cascade %s (step %d)", shortCascadeID(req.CascadeID), req.StepIndex), "err", err)
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ClearTrajectoryCache(req.CascadeID)

	data, err := json.Marshal(map[string]interface{}{
		"status":          "ok",
		"cascadeId":       req.CascadeID,
		"targetStepIndex": targetIndex,
	})
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func coerceElicitationValue(rawVal string, propType string) interface{} {
	switch strings.ToLower(strings.TrimSpace(propType)) {
	case "boolean":
		return strings.EqualFold(strings.TrimSpace(rawVal), "true") || rawVal == "1"
	case "integer":
		if n, err := strconv.ParseInt(strings.TrimSpace(rawVal), 10, 64); err == nil {
			return n
		}
	case "number":
		if f, err := strconv.ParseFloat(strings.TrimSpace(rawVal), 64); err == nil {
			return f
		}
	}
	return rawVal
}

func (p *Proxy) buildElicitationResponse(req InteractionSubmitRequest, port int, token string) (string, string) {
	if req.Skipped {
		return "cancel", ""
	}
	trimmedWriteIn := strings.TrimSpace(req.WriteInResponse)
	if req.OptionID == "2" || req.OptionID == "decline" || req.OptionID == "deny" ||
		(!req.Allow && req.OptionID != "__write_in__" && len(req.QuestionResponses) == 0 && trimmedWriteIn == "") {
		return "decline", ""
	}

	// If caller supplied a direct JSON object payload, forward it verbatim.
	if strings.HasPrefix(trimmedWriteIn, "{") && strings.HasSuffix(trimmedWriteIn, "}") {
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(trimmedWriteIn), &obj); err == nil {
			return "accept", trimmedWriteIn
		}
	}

	type schemaProp struct {
		Type string `json:"type"`
	}
	var orderedKeys []string
	propTypes := make(map[string]string)

	if rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(req.CascadeID, port, token, 10*time.Second); err == nil && rawResp != nil {
		if req.StepIndex >= 0 && req.StepIndex < len(rawResp.Trajectory.Steps) {
			ri := rawResp.Trajectory.Steps[req.StepIndex].RequestedInteraction
			if ri != nil && ri.Elicitation != nil && strings.TrimSpace(ri.Elicitation.RequestedSchemaJSON) != "" {
				var schema struct {
					Properties map[string]schemaProp `json:"properties"`
					Required   []string              `json:"required"`
				}
				if json.Unmarshal([]byte(ri.Elicitation.RequestedSchemaJSON), &schema) == nil && len(schema.Properties) > 0 {
					seen := make(map[string]bool, len(schema.Properties))
					for _, rk := range schema.Required {
						if p, ok := schema.Properties[rk]; ok && !seen[rk] {
							orderedKeys = append(orderedKeys, rk)
							propTypes[rk] = p.Type
							seen[rk] = true
						}
					}
					var rest []string
					for k, p := range schema.Properties {
						propTypes[k] = p.Type
						if !seen[k] {
							rest = append(rest, k)
						}
					}
					sort.Strings(rest)
					orderedKeys = append(orderedKeys, rest...)
				}
			}
		}
	}

	content := make(map[string]interface{})
	if len(req.QuestionResponses) > 0 && len(orderedKeys) > 0 {
		for i, qr := range req.QuestionResponses {
			idx := qr.QuestionIndex
			if idx < 0 || idx >= len(orderedKeys) {
				idx = i
			}
			if idx >= len(orderedKeys) || qr.Skipped {
				continue
			}
			key := orderedKeys[idx]
			val := strings.TrimSpace(qr.WriteInResponse)
			if val == "" && len(qr.SelectedOptionIDs) > 0 {
				opt := qr.SelectedOptionIDs[0]
				if opt != "__write_in__" && opt != "5" {
					val = opt
				}
			}
			content[key] = coerceElicitationValue(val, propTypes[key])
		}
	} else if len(orderedKeys) > 0 {
		key := orderedKeys[0]
		val := trimmedWriteIn
		if val == "" && req.OptionID != "" && req.OptionID != "__write_in__" && req.OptionID != "1" && req.OptionID != "5" {
			val = req.OptionID
		}
		content[key] = coerceElicitationValue(val, propTypes[key])
	} else if trimmedWriteIn != "" {
		content["value"] = trimmedWriteIn
	}

	encoded, err := json.Marshal(content)
	if err != nil {
		return "accept", "{}"
	}
	return "accept", string(encoded)
}
