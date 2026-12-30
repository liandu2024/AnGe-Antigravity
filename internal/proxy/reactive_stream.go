package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
)

var (
	agentStateStreamLinger = 2 * time.Second
	reactiveRetryBaseDelay = 1500 * time.Millisecond
	reactiveRetryMaxDelay  = 20 * time.Second
)

type liveContextUsageSnapshot struct {
	usedTokens    int64
	maxTokens     int64
	updatedAt     time.Time
	port          int
	upstreamEpoch uint64
	accountEpoch  uint64
	connGen       uint64
}

type agentStateStreamSlot struct {
	cascadeID     string
	refs          int
	live          bool
	cancel        context.CancelFunc
	lingerTimer   *time.Timer
	usage         *liveContextUsageSnapshot
	port          int
	upstreamEpoch uint64
	accountEpoch  uint64
	connGen       uint64
	proxy         *Proxy
}

// reactiveAgentStateHub maintains at most one long-lived upstream StreamAgentStateUpdates
// HTTP/2 Connect stream per active cascadeId, shared across all attached WebSocket clients.
// Zero value is ready to use.
type reactiveAgentStateHub struct {
	mu    sync.Mutex
	slots map[string]*agentStateStreamSlot
}

// Acquire increments the subscriber count for cascadeID and ensures a shared upstream
// StreamAgentStateUpdates stream is running. Call the returned release func on disconnect.
func (h *reactiveAgentStateHub) Acquire(p *Proxy, cascadeID string) func() {
	if cascadeID == "" || p == nil {
		return func() {}
	}
	h.mu.Lock()
	if h.slots == nil {
		h.slots = make(map[string]*agentStateStreamSlot)
	}
	slot, ok := h.slots[cascadeID]
	if !ok {
		slot = &agentStateStreamSlot{cascadeID: cascadeID}
		h.slots[cascadeID] = slot
	}
	slot.refs++
	if slot.lingerTimer != nil {
		slot.lingerTimer.Stop()
		slot.lingerTimer = nil
	}
	slot.proxy = p
	port, _ := p.ActiveUpstream()
	curEpoch := p.upstreamEpoch.Load()
	if slot.cancel != nil && (slot.port != port || slot.upstreamEpoch != curEpoch || slot.accountEpoch != cockpit.CurrentAccountEpoch()) {
		slot.cancel()
		slot.cancel = nil
		slot.usage = nil
		slot.live = false
		slot.connGen++
	}
	if slot.cancel == nil && port > 0 {
		h.startSlotLocked(p, slot, port, curEpoch)
	}
	h.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.release(cascadeID)
		})
	}
}

func (h *reactiveAgentStateHub) startSlotLocked(p *Proxy, slot *agentStateStreamSlot, port int, upstreamEpoch uint64) {
	ctx, cancel := context.WithCancel(context.Background())
	slot.connGen++
	myGen := slot.connGen
	slot.cancel = cancel
	slot.port = port
	slot.upstreamEpoch = upstreamEpoch
	slot.accountEpoch = cockpit.CurrentAccountEpoch()
	slot.proxy = p
	slot.live = false
	cid := slot.cascadeID
	go h.runSlot(ctx, p, slot, cid, myGen)
}

func (h *reactiveAgentStateHub) release(cascadeID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.slots[cascadeID]
	if !ok {
		return
	}
	if slot.refs > 0 {
		slot.refs--
	}
	if slot.refs > 0 {
		return
	}
	if slot.lingerTimer != nil {
		slot.lingerTimer.Stop()
		slot.lingerTimer = nil
	}
	if !slot.live || agentStateStreamLinger <= 0 {
		if slot.cancel != nil {
			slot.cancel()
			slot.cancel = nil
		}
		slot.live = false
		delete(h.slots, cascadeID)
		return
	}
	slot.lingerTimer = time.AfterFunc(agentStateStreamLinger, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		cur, exists := h.slots[cascadeID]
		if !exists || cur != slot || cur.refs > 0 {
			return
		}
		if cur.cancel != nil {
			cur.cancel()
			cur.cancel = nil
		}
		cur.live = false
		delete(h.slots, cascadeID)
	})
}

// StopAll immediately cancels all active upstream StreamAgentStateUpdates streams.
func (h *reactiveAgentStateHub) StopAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, slot := range h.slots {
		if slot.lingerTimer != nil {
			slot.lingerTimer.Stop()
			slot.lingerTimer = nil
		}
		if slot.cancel != nil {
			slot.cancel()
			slot.cancel = nil
		}
		slot.usage = nil
		slot.live = false
		slot.connGen++
		if slot.refs == 0 {
			delete(h.slots, id)
		}
	}
}

// OnUpstreamChanged purges stale live usage and restarts active streams when language_server port or epoch changes.
func (h *reactiveAgentStateHub) OnUpstreamChanged(p *Proxy, newPort int) {
	var newEpoch uint64
	if p != nil {
		newEpoch = p.upstreamEpoch.Load()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, slot := range h.slots {
		if p != nil {
			slot.proxy = p
		}
		if slot.port == newPort && slot.upstreamEpoch == newEpoch && slot.accountEpoch == cockpit.CurrentAccountEpoch() && slot.cancel != nil {
			continue
		}
		if slot.cancel != nil {
			slot.cancel()
			slot.cancel = nil
		}
		slot.usage = nil
		slot.live = false
		slot.connGen++
		if slot.refs > 0 && newPort > 0 {
			h.startSlotLocked(p, slot, newPort, newEpoch)
		} else if slot.refs == 0 {
			if slot.lingerTimer != nil {
				slot.lingerTimer.Stop()
				slot.lingerTimer = nil
			}
			delete(h.slots, id)
		}
	}
}

// ActiveCascadeIDs returns all cascade IDs currently watched by at least one stream subscriber.
func (h *reactiveAgentStateHub) ActiveCascadeIDs() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.slots) == 0 {
		return nil
	}
	ids := make([]string, 0, len(h.slots))
	for id, slot := range h.slots {
		if slot != nil && (slot.refs > 0 || slot.live) {
			ids = append(ids, id)
		}
	}
	return ids
}

// IsLive reports whether an active Connect stream is currently established for cascadeID.
func (h *reactiveAgentStateHub) IsLive(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if slot, ok := h.slots[cascadeID]; ok {
		return slot.live
	}
	return false
}

// LiveContextUsage returns the latest contextWindowUsage pushed by StreamAgentStateUpdates
// for the currently active upstream port and epoch, if fresh.
func (h *reactiveAgentStateHub) LiveContextUsage(cascadeID string, maxAge time.Duration) (usedTokens int64, maxTokens int64, ok bool) {
	if cascadeID == "" {
		return 0, 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, exists := h.slots[cascadeID]
	if !exists || slot.usage == nil {
		return 0, 0, false
	}
	if slot.usage.accountEpoch != cockpit.CurrentAccountEpoch() || slot.usage.connGen != slot.connGen || slot.usage.port != slot.port || slot.usage.upstreamEpoch != slot.upstreamEpoch {
		slot.usage = nil
		return 0, 0, false
	}
	if slot.proxy != nil {
		curPort, _ := slot.proxy.ActiveUpstream()
		curEpoch := slot.proxy.upstreamEpoch.Load()
		if slot.usage.port != curPort || slot.usage.upstreamEpoch != curEpoch {
			slot.usage = nil
			return 0, 0, false
		}
	}
	if maxAge > 0 && time.Since(slot.usage.updatedAt) > maxAge {
		return 0, 0, false
	}
	return slot.usage.usedTokens, slot.usage.maxTokens, slot.usage.usedTokens > 0 || slot.usage.maxTokens > 0
}

func (h *reactiveAgentStateHub) setSlotLive(slot *agentStateStreamSlot, expectedGen uint64, live bool) {
	h.mu.Lock()
	if cur, ok := h.slots[slot.cascadeID]; ok && cur == slot && slot.connGen == expectedGen {
		slot.live = live
	}
	h.mu.Unlock()
}

func (h *reactiveAgentStateHub) setSlotUsage(p *Proxy, slot *agentStateStreamSlot, expectedGen uint64, port int, reqEpoch, accountEpoch uint64, used, max int64) {
	if used <= 0 && max <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	cur, ok := h.slots[slot.cascadeID]
	if !ok || cur != slot || slot.connGen != expectedGen || slot.port != port || slot.upstreamEpoch != reqEpoch || accountEpoch != cockpit.CurrentAccountEpoch() {
		return
	}
	if p != nil {
		curPort, _ := p.ActiveUpstream()
		if curPort != port || p.upstreamEpoch.Load() != reqEpoch || cockpit.CurrentAccountEpoch() != accountEpoch {
			return
		}
	}
	slot.usage = &liveContextUsageSnapshot{
		usedTokens:    used,
		maxTokens:     max,
		updatedAt:     time.Now(),
		port:          port,
		upstreamEpoch: reqEpoch,
		accountEpoch:  accountEpoch,
		connGen:       expectedGen,
	}
}

func (h *reactiveAgentStateHub) runSlot(ctx context.Context, p *Proxy, slot *agentStateStreamSlot, cascadeID string, myGen uint64) {
	defer h.setSlotLive(slot, myGen, false)

	backoff := reactiveRetryBaseDelay
	for {
		if ctx.Err() != nil {
			return
		}
		port, token := p.ActiveUpstream()
		reqEpoch := p.upstreamEpoch.Load()
		if port <= 0 {
			if !sleepContext(ctx, backoff) {
				return
			}
			continue
		}

		framesRead, supported := h.streamOnce(ctx, p, slot, cascadeID, myGen, port, token, reqEpoch)
		if ctx.Err() != nil {
			return
		}
		if !supported {
			// Non-Connect mock server or unsupported endpoint: back off quietly without spamming.
			if !sleepContext(ctx, reactiveRetryMaxDelay) {
				return
			}
			continue
		}
		if framesRead > 0 {
			backoff = reactiveRetryBaseDelay
		} else {
			backoff *= 2
			if backoff > reactiveRetryMaxDelay {
				backoff = reactiveRetryMaxDelay
			}
		}
		if !sleepContext(ctx, backoff) {
			return
		}
	}
}

func (h *reactiveAgentStateHub) streamOnce(
	ctx context.Context,
	p *Proxy,
	slot *agentStateStreamSlot,
	cascadeID string,
	myGen uint64,
	port int,
	token string,
	reqEpoch uint64,
) (frames int, supported bool) {
	accountEpoch := cockpit.CurrentAccountEpoch()
	reqPayload := map[string]interface{}{
		"conversationId":                      cascadeID,
		"subscriberId":                        fmt.Sprintf("mgy-live-%s-%d", shortCascadeID(cascadeID), time.Now().UnixNano()),
		"initialStepsPageBounds":              map[string]int{"startIndex": 0, "endIndexExclusive": 0},
		"initialGeneratorMetadatasPageBounds": map[string]int{"startIndex": 0, "endIndexExclusive": 0},
		"initialExecutorMetadatasPageBounds":  map[string]int{"startIndex": 0, "endIndexExclusive": 0},
	}

	buf := GetSmallBuffer()
	var header [5]byte
	buf.Write(header[:])
	if err := json.NewEncoder(buf).Encode(reqPayload); err != nil {
		PutSmallBuffer(buf)
		return 0, true
	}
	binary.BigEndian.PutUint32(buf.Bytes()[1:5], uint32(buf.Len()-5))
	reqBytes := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	url := p.upstreamLSURL(port, "StreamAgentStateUpdates")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return 0, true
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		return 0, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, true
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || !strings.Contains(ct, "application/connect") {
		return 0, false
	}

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			return frames, frames > 0
		}
		if flag != 0 {
			// End-of-stream trailer frame (flag == 2); check if upstream returned an error JSON.
			if bytes.Contains(body, []byte(`"unimplemented"`)) || bytes.Contains(body, []byte(`"deprecated"`)) {
				return frames, false
			}
			return frames, frames > 0
		}

		var state upstreamAgentStateUpdate
		if err := json.Unmarshal(body, &state); err != nil {
			continue
		}
		if p != nil {
			curPort, _ := p.ActiveUpstream()
			if curPort != port || p.upstreamEpoch.Load() != reqEpoch || cockpit.CurrentAccountEpoch() != accountEpoch {
				return frames, frames > 0
			}
		}
		frames++
		if frames == 1 {
			h.setSlotLive(slot, myGen, true)
		}

		// 1. Update live pending/queued messages cache directly from stream frame.
		if state.Update.PendingAgentMessagesUpdate != nil || len(state.Update.PendingAgentMessages) > 0 || frames == 1 {
			items := parseAgentStateQueuedMessages(&state)
			setLivePendingMessagesCache(cascadeID, items)
		}

		// 2. Capture live contextWindowUsage tokens if pushed by Antigravity 2.32+.
		if cwu := state.Update.ContextWindowUsage; cwu != nil {
			h.setSlotUsage(p, slot, myGen, port, reqEpoch, accountEpoch, int64(cwu.EstimatedTokensUsed), int64(cwu.MaxContextTokens))
		}

		// 3. On live delta frames (frames > 1), expire trajectory cache freshness and wake all WS stream listeners immediately.
		if frames > 1 {
			expireTrajectoryCacheFreshness(cascadeID)
			p.notifyStreamTouch(cascadeID)
		}
	}
}

// expireTrajectoryCacheFreshness marks a cached trajectory entry stale so the next
// fetchUpstreamTrajectoryWithMaxAge call refetches without breaking in-flight singleflight coalescing
// or invalidating unrelated cascades' in-flight fetches.
func expireTrajectoryCacheFreshness(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.trajCacheMu.Lock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok {
		cached.fetchedAt = time.Time{}
	}
	defaultTrajCache.trajCacheMu.Unlock()
}

// liveStreamAuxSignature summarizes live context-window usage and queued messages pushed via
// StreamAgentStateUpdates so HandleCascadeStream can preserve lastRawSig across touchCh wakeups
// while still pushing immediately when only queued messages or token usage change.
func (p *Proxy) liveStreamAuxSignature(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	used, maxTok, _ := p.agentStateHub.LiveContextUsage(cascadeID, 0)
	pendingCacheMu.RLock()
	pe, hasPending := pendingCache[cascadeID]
	var qCount int
	var firstID, lastID string
	if hasPending && pe != nil {
		qCount = len(pe.messages)
		if qCount > 0 {
			firstID = pe.messages[0].ID
			lastID = pe.messages[qCount-1].ID
		}
	}
	pendingCacheMu.RUnlock()
	if used == 0 && maxTok == 0 && qCount == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d:%d:%s:%s", used, maxTok, qCount, firstID, lastID)
}

func setLivePendingMessagesCache(cascadeID string, items []QueuedMessageItem) {
	if cascadeID == "" {
		return
	}
	now := time.Now()
	pendingCacheMu.Lock()
	if len(pendingCache) >= maxPendingCacheEntries {
		for k, v := range pendingCache {
			if now.Sub(v.fetchedAt) >= pendingTTL {
				delete(pendingCache, k)
			}
		}
		if len(pendingCache) >= maxPendingCacheEntries {
			evicted := 0
			for k := range pendingCache {
				delete(pendingCache, k)
				evicted++
				if evicted >= maxPendingCacheEntries/2 {
					break
				}
			}
		}
	}
	pendingCache[cascadeID] = &pendingMessagesCacheEntry{
		fetchedAt: now,
		messages:  items,
	}
	pendingCacheMu.Unlock()
}

// ---------------------------------------------------------------------------
// Global Shared JetboxSubscribeToSummaries Reactive Hub
// ---------------------------------------------------------------------------

type summarySub struct {
	wake chan struct{}
}

const (
	summariesInitialChunkSize = 100
)

var summariesBurstIdleDelay = 120 * time.Millisecond

// reactiveSummariesHub maintains a single upstream JetboxSubscribeToSummaries Connect stream.
// Once started via EnsureStarted (on upstream connect) or Acquire (events/watcher subscriber),
// it accumulates the full chunked initial summary burst atomically and streams incremental deltas
// so the gateway always has the complete conversation list (even beyond upstream's 200-item RAM window).
type reactiveSummariesHub struct {
	mu            sync.Mutex
	subs          map[*summarySub]struct{}
	keepAlive     bool
	liveConnected bool
	ready         bool
	unsupported   bool
	readyCh       chan struct{}
	streamGen     uint64
	port          int
	scheme        string
	token         string
	cancel        context.CancelFunc
	entries       map[string]json.RawMessage
}

func normalizeHubScheme(scheme string) string {
	if strings.EqualFold(strings.TrimSpace(scheme), "http") {
		return "http"
	}
	return "https"
}

func (p *Proxy) resolveHubUpstreamIdentity(port int) (scheme, token string) {
	if p == nil {
		return "https", ""
	}
	p.mu.RLock()
	actPort, actScheme, actTok := p.activePort, p.activeScheme, p.activeToken
	p.mu.RUnlock()
	scheme = normalizeHubScheme(actScheme)
	if actPort == port {
		token = actTok
	}
	return scheme, token
}

// SubscribeSummaryUpdates registers a listener for real-time summary updates via JetboxSubscribeToSummaries.
func (p *Proxy) SubscribeSummaryUpdates() (<-chan struct{}, func()) {
	return p.summariesHub.Acquire(p)
}

// IsReactiveSummariesLive reports whether JetboxSubscribeToSummaries is actively connected.
func (p *Proxy) IsReactiveSummariesLive() bool {
	return p.summariesHub.IsLive()
}

func (h *reactiveSummariesHub) IsLive() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.liveConnected
}

func (h *reactiveSummariesHub) isCurrentStreamLocked(gen uint64, port int, scheme, token string) bool {
	if gen == 0 || h.streamGen != gen || h.port != port {
		return false
	}
	if h.scheme != "" && scheme != "" && normalizeHubScheme(h.scheme) != normalizeHubScheme(scheme) {
		return false
	}
	if h.token != token {
		return false
	}
	return true
}

func (h *reactiveSummariesHub) matchesUpstreamLocked(port int, scheme, token string) bool {
	if h.port != port {
		return false
	}
	if h.scheme != "" && scheme != "" && normalizeHubScheme(h.scheme) != normalizeHubScheme(scheme) {
		return false
	}
	if h.token != "" && token != "" && h.token != token {
		return false
	}
	return true
}

func (h *reactiveSummariesHub) resetStateLocked() {
	h.streamGen++
	h.liveConnected = false
	h.ready = false
	h.unsupported = false
	h.entries = nil
	if h.readyCh != nil {
		select {
		case <-h.readyCh:
		default:
			close(h.readyCh)
		}
	}
	h.readyCh = make(chan struct{})
}

func (h *reactiveSummariesHub) signalReadyLocked(ready, unsupported bool) {
	if ready {
		h.ready = true
	}
	if unsupported {
		h.unsupported = true
	}
	if h.readyCh != nil {
		select {
		case <-h.readyCh:
		default:
			close(h.readyCh)
		}
	}
}

// EnsureStarted keeps the JetboxSubscribeToSummaries stream running permanently for the active upstream port.
func (h *reactiveSummariesHub) EnsureStarted(p *Proxy, port int) {
	if p == nil || port <= 0 {
		return
	}
	scheme, token := p.resolveHubUpstreamIdentity(port)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keepAlive = true
	if h.cancel != nil && h.port == port {
		if h.streamGen == 0 && h.scheme == "" && h.token == "" {
			h.scheme = scheme
			h.token = token
			return
		}
		if normalizeHubScheme(h.scheme) == scheme && h.token == token {
			return
		}
	}
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.resetStateLocked()
	h.startLocked(p, port, scheme, token)
}

// SnapshotEntries returns a shallow copy of the cached JetboxSubscribeToSummaries map for port
// along with isLive indicating whether the upstream subscription stream is currently connected.
// When disconnected (reconnect backoff), historical entries are still returned with isLive=false
// so callers overwrite loaded trajectories from GetAllCascadeTrajectories while preserving unloaded history.
func (h *reactiveSummariesHub) SnapshotEntries(port int) (map[string]json.RawMessage, bool) {
	return h.SnapshotEntriesForUpstream(port, "", "")
}

func (h *reactiveSummariesHub) SnapshotEntriesForUpstream(port int, scheme, token string) (map[string]json.RawMessage, bool) {
	if port <= 0 {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.matchesUpstreamLocked(port, scheme, token) || !h.ready || len(h.entries) == 0 {
		return nil, false
	}
	cp := make(map[string]json.RawMessage, len(h.entries))
	for k, v := range h.entries {
		cp[k] = v
	}
	return cp, h.liveConnected
}

// SyncEntriesWhileDisconnected refreshes loaded entries in h.entries while the summary stream is
// disconnected so stale RUNNING statuses cannot resurface before a new stream commits its burst.
func (h *reactiveSummariesHub) SyncEntriesWhileDisconnected(port int, fresh map[string]json.RawMessage) {
	h.SyncEntriesWhileDisconnectedForUpstream(port, "", "", fresh)
}

func (h *reactiveSummariesHub) SyncEntriesWhileDisconnectedForUpstream(port int, scheme, token string, fresh map[string]json.RawMessage) {
	if port <= 0 || len(fresh) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.matchesUpstreamLocked(port, scheme, token) || h.liveConnected || h.entries == nil {
		return
	}
	for id, raw := range fresh {
		if IsDeletedCascade(id) {
			delete(h.entries, id)
			continue
		}
		cp := make(json.RawMessage, len(raw))
		copy(cp, raw)
		h.entries[id] = cp
	}
}

// ReconcileFreshEntriesForUpstream heals stale live summariesHub entries (e.g., when
// JetboxSubscribeToSummaries lags or drops a final RUNNING -> IDLE flip) using fresher
// GetAllCascadeTrajectories entries without overwriting any newer reactive delta that arrived in between.
func (h *reactiveSummariesHub) ReconcileFreshEntriesForUpstream(port int, scheme, token string, fresh map[string]json.RawMessage) {
	if port <= 0 || len(fresh) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.matchesUpstreamLocked(port, scheme, token) || h.entries == nil {
		return
	}
	for id, raw := range fresh {
		if IsDeletedCascade(id) {
			delete(h.entries, id)
			continue
		}
		cur, exists := h.entries[id]
		if !exists || !shouldGATOverrideLiveHubSummary(cur, raw) {
			continue
		}
		cp := make(json.RawMessage, len(raw))
		copy(cp, raw)
		h.entries[id] = cp
	}
}

// WaitReady blocks until the initial chunked summary burst finishes for port, unsupported is detected,
// or timeout/ctx expires. Returns immediately if already ready.
func (h *reactiveSummariesHub) WaitReady(ctx context.Context, port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}
	h.mu.Lock()
	if h.port != port {
		h.mu.Unlock()
		return false
	}
	if h.ready {
		h.mu.Unlock()
		return true
	}
	if h.unsupported || h.cancel == nil {
		h.mu.Unlock()
		return false
	}
	ch := h.readyCh
	h.mu.Unlock()
	if ch == nil || timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
		h.mu.Lock()
		ok := h.port == port && h.ready
		h.mu.Unlock()
		return ok
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

// IsUnsupportedForPort reports whether upstream explicitly rejected JetboxSubscribeToSummaries.
func (h *reactiveSummariesHub) IsUnsupportedForPort(port int) bool {
	if port <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.port == port && h.unsupported
}

// DeleteEntry proactively removes a deleted cascade from the cached summaries map so an immediate
// list refresh cannot resurrect it before the reactive null-tombstone frame arrives.
func (h *reactiveSummariesHub) DeleteEntry(id string) {
	if id == "" {
		return
	}
	h.mu.Lock()
	if h.entries != nil {
		delete(h.entries, id)
	}
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) Acquire(p *Proxy) (<-chan struct{}, func()) {
	sub := &summarySub{wake: make(chan struct{}, 1)}
	var port int
	var token string
	scheme := "https"
	if p != nil {
		port, token = p.ActiveUpstream()
		scheme = p.ActiveUpstreamScheme()
	}
	h.mu.Lock()
	if h.subs == nil {
		h.subs = make(map[*summarySub]struct{})
	}
	h.subs[sub] = struct{}{}
	if h.cancel == nil && len(h.subs) > 0 && port > 0 {
		h.resetStateLocked()
		h.startLocked(p, port, scheme, token)
	}
	h.mu.Unlock()

	var once sync.Once
	return sub.wake, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs, sub)
			if len(h.subs) == 0 && !h.keepAlive {
				if h.cancel != nil {
					h.cancel()
					h.cancel = nil
				}
				h.resetStateLocked()
			}
			h.mu.Unlock()
		})
	}
}

func (h *reactiveSummariesHub) startLocked(p *Proxy, port int, scheme, token string) {
	ctx, cancel := context.WithCancel(context.Background())
	h.streamGen++
	gen := h.streamGen
	h.cancel = cancel
	h.port = port
	h.scheme = normalizeHubScheme(scheme)
	h.token = token
	h.liveConnected = false
	if h.readyCh == nil {
		h.readyCh = make(chan struct{})
	}
	go h.run(ctx, p, port, h.scheme, token, gen)
}

func (h *reactiveSummariesHub) StopAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keepAlive = false
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.port = 0
	h.scheme = ""
	h.token = ""
	h.resetStateLocked()
}

func (h *reactiveSummariesHub) OnUpstreamChanged(p *Proxy, newPort int) {
	scheme, token := p.resolveHubUpstreamIdentity(newPort)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port == newPort && normalizeHubScheme(h.scheme) == scheme && h.token == token && h.cancel != nil {
		return
	}
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.port = newPort
	h.scheme = scheme
	h.token = token
	h.resetStateLocked()
	if newPort > 0 && (h.keepAlive || len(h.subs) > 0) {
		h.startLocked(p, newPort, scheme, token)
	}
}

func (h *reactiveSummariesHub) setLive(live bool) {
	h.mu.Lock()
	h.liveConnected = live
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) setLiveForGen(gen uint64, port int, scheme, token string, live bool) {
	h.mu.Lock()
	if h.isCurrentStreamLocked(gen, port, scheme, token) {
		h.liveConnected = live
	}
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) markDisconnected() bool {
	h.mu.Lock()
	wasLive := h.liveConnected
	h.liveConnected = false
	h.mu.Unlock()
	return wasLive
}

func (h *reactiveSummariesHub) markDisconnectedForGen(gen uint64, port int, scheme, token string) (wasLive bool, current bool) {
	h.mu.Lock()
	if !h.isCurrentStreamLocked(gen, port, scheme, token) {
		h.mu.Unlock()
		return false, false
	}
	wasLive = h.liveConnected
	h.liveConnected = false
	h.mu.Unlock()
	return wasLive, true
}

func (h *reactiveSummariesHub) broadcast() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

func (h *reactiveSummariesHub) run(ctx context.Context, p *Proxy, expectedPort int, expectedScheme, expectedToken string, streamGen uint64) {
	defer h.setLiveForGen(streamGen, expectedPort, expectedScheme, expectedToken, false)

	backoff := reactiveRetryBaseDelay
	for {
		if ctx.Err() != nil {
			return
		}
		h.mu.Lock()
		stillCurrentGen := h.isCurrentStreamLocked(streamGen, expectedPort, expectedScheme, expectedToken)
		h.mu.Unlock()
		if !stillCurrentGen {
			return
		}

		port, token := p.ActiveUpstream()
		scheme := p.ActiveUpstreamScheme()
		if port <= 0 || (expectedPort > 0 && port != expectedPort) || scheme != expectedScheme || token != expectedToken {
			if !sleepContext(ctx, backoff) {
				return
			}
			continue
		}

		framesRead, supported := h.streamSummariesOnceForGen(ctx, p, port, scheme, token, streamGen)
		if ctx.Err() != nil {
			return
		}
		if !supported {
			h.mu.Lock()
			if h.isCurrentStreamLocked(streamGen, port, scheme, token) {
				h.signalReadyLocked(false, true)
			}
			h.mu.Unlock()
			if !sleepContext(ctx, reactiveRetryMaxDelay) {
				return
			}
			continue
		}
		if framesRead > 0 {
			backoff = reactiveRetryBaseDelay
		} else {
			backoff *= 2
			if backoff > reactiveRetryMaxDelay {
				backoff = reactiveRetryMaxDelay
			}
		}
		if !sleepContext(ctx, backoff) {
			return
		}
	}
}

func (h *reactiveSummariesHub) streamSummariesOnce(ctx context.Context, p *Proxy, port int, token string) (frames int, supported bool) {
	scheme := "https"
	if p != nil {
		scheme = p.ActiveUpstreamScheme()
	}
	return h.streamSummariesOnceForGen(ctx, p, port, scheme, token, 0)
}

func (h *reactiveSummariesHub) streamSummariesOnceForGen(ctx context.Context, p *Proxy, port int, scheme, token string, streamGen uint64) (frames int, supported bool) {
	scheme = normalizeHubScheme(scheme)
	if streamGen == 0 {
		h.mu.Lock()
		if h.port != 0 && h.port != port {
			h.mu.Unlock()
			return 0, false
		}
		h.streamGen++
		streamGen = h.streamGen
		h.port = port
		h.scheme = scheme
		h.token = token
		h.mu.Unlock()
	}

	// Outer defer runs LAST on stream exit/error: ONLY if this stream generation is still current,
	// immediately clear liveConnected and invalidate p.allTrajectories so subsequent list polls fetch fresh state.
	defer func() {
		wasLive, isCurrent := h.markDisconnectedForGen(streamGen, port, scheme, token)
		if isCurrent && (wasLive || frames > 0) && p != nil {
			p.invalidateAllTrajectories()
			h.broadcast()
		}
	}()

	reqBytes := encodeConnectEnvelope([]byte("{}"))
	url := p.upstreamLSURL(port, "JetboxSubscribeToSummaries")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return 0, true
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		return 0, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, true
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || !strings.Contains(ct, "application/connect") {
		return 0, false
	}

	var (
		burstMu        sync.Mutex
		burstCommitted bool
		streamClosing  bool
		burstTimer     *time.Timer
		staging        = make(map[string]json.RawMessage)
	)
	commitBurstLocked := func(stillConnected bool) {
		if burstCommitted {
			return
		}
		burstCommitted = true
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		var (
			snapCopy    map[string]json.RawMessage
			committedOK bool
		)
		h.mu.Lock()
		if h.isCurrentStreamLocked(streamGen, port, scheme, token) {
			if stillConnected && ctx.Err() == nil {
				h.entries = staging
				h.liveConnected = true
				h.signalReadyLocked(true, false)
				snapCopy = make(map[string]json.RawMessage, len(staging))
				for k, v := range staging {
					snapCopy[k] = v
				}
				committedOK = true
			} else if h.entries == nil && len(staging) > 0 {
				// Cold-start partial burst before premature EOF: seed historical entries without marking liveConnected.
				h.entries = staging
				h.liveConnected = false
				h.signalReadyLocked(true, false)
				committedOK = true
			}
		}
		h.mu.Unlock()
		if !committedOK {
			return
		}
		if len(snapCopy) > 0 {
			p.applyReactiveSummarySnapshot(port, token, snapCopy)
		}
		h.broadcast()
	}
	defer func() {
		burstMu.Lock()
		streamClosing = true
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		if !burstCommitted && len(staging) > 0 && ctx.Err() == nil {
			commitBurstLocked(false)
		}
		burstMu.Unlock()
	}()

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			return frames, frames > 0
		}
		if flag != 0 {
			if bytes.Contains(body, []byte(`"unimplemented"`)) || bytes.Contains(body, []byte(`"deprecated"`)) {
				return frames, false
			}
			return frames, frames > 0
		}

		var env struct {
			Updates map[string]json.RawMessage `json:"updates"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			continue
		}
		frames++

		burstMu.Lock()
		if !burstCommitted {
			for id, raw := range env.Updates {
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
					delete(staging, id)
					continue
				}
				cp := make(json.RawMessage, len(trimmed))
				copy(cp, trimmed)
				staging[id] = cp
			}
			if len(env.Updates) < summariesInitialChunkSize {
				commitBurstLocked(!streamClosing)
			} else {
				delay := summariesBurstIdleDelay
				if delay <= 0 {
					delay = 120 * time.Millisecond
				}
				if burstTimer == nil {
					burstTimer = time.AfterFunc(delay, func() {
						burstMu.Lock()
						defer burstMu.Unlock()
						if !burstCommitted && !streamClosing && ctx.Err() == nil {
							commitBurstLocked(true)
						}
					})
				} else {
					burstTimer.Reset(delay)
				}
			}
			burstMu.Unlock()
			continue
		}
		burstMu.Unlock()

		if len(env.Updates) == 0 {
			continue
		}
		if !p.applyReactiveSummaryUpdatesForGen(streamGen, scheme, port, token, env.Updates, false) {
			return frames, frames > 0
		}
		h.broadcast()
	}
}

// applyReactiveSummarySnapshot atomically refreshes an already-warm p.allTrajectories snapshot
// after a completed initial JetboxSubscribeToSummaries burst without intermediate partial storms.
// On cold start (when s.entries is nil or a flight is already merging Jetbox + GetAllCascadeTrajectories),
// it leaves s untouched so the merged snapshot preserves /btw side-question entries too.
func (p *Proxy) applyReactiveSummarySnapshot(port int, token string, snapshot map[string]json.RawMessage) {
	if len(snapshot) == 0 {
		return
	}
	s := &p.allTrajectories
	s.mu.Lock()
	var (
		observedSig uint64
		hasSig      bool
	)
	if s.flight == nil && s.entries != nil && s.port == port && s.token == token {
		merged := snapshot
		added := false
		for id, raw := range s.entries {
			if _, exists := merged[id]; !exists && !IsDeletedCascade(id) {
				if !added {
					merged = make(map[string]json.RawMessage, len(snapshot)+4)
					for k, v := range snapshot {
						merged[k] = v
					}
					added = true
				}
				merged[id] = raw
			}
		}
		parsed := buildTrajectoriesIndexFromMap(merged)
		now := time.Now()
		s.entries = merged
		s.body = nil // lazily serialized on next fetchAllTrajectoriesRaw
		s.parsed = parsed
		s.fetchedAt = now
		if s.gatSyncedAt.IsZero() {
			s.gatSyncedAt = now
		}
		s.hasReactiveOnlyUpdates = true
		s.gen++
		observedSig, hasSig = parsed.computeListSignature()
	}
	s.mu.Unlock()

	p.invalidateEnrichedListCache()
	if hasSig {
		p.observeListSignature(context.Background(), observedSig)
	} else {
		p.events.requestCheck()
	}
}

// applyReactiveSummaryUpdates merges live JetboxSubscribeToSummaries deltas into p.allTrajectories
// in O(|delta|) JSON work (without unmarshaling/re-marshaling the entire conversation map on every frame)
// and marks s.body dirty for lazy serialization only when raw JSON bytes are requested.
func (p *Proxy) applyReactiveSummaryUpdates(port int, token string, updates map[string]json.RawMessage, isInitial bool) {
	_ = p.applyReactiveSummaryUpdatesForGen(0, "", port, token, updates, isInitial)
}

func (p *Proxy) applyReactiveSummaryUpdatesForGen(streamGen uint64, scheme string, port int, token string, updates map[string]json.RawMessage, isInitial bool) bool {
	// Pre-parse ONLY the |delta| entries outside any snapshot lock.
	deltaRaw := make(map[string]json.RawMessage, len(updates))
	deltaSigs := make(map[string]uint64, len(updates))
	deltaLive := make(map[string]subagentLive, len(updates))
	hasLive := make(map[string]bool, len(updates))
	var removed []string
	projectOverrides := loadConversationProjectOverrides()
	type driftHealItem struct {
		id      string
		patched json.RawMessage
		isCloud bool
	}
	var driftHeals []driftHealItem

	for id, raw := range updates {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			removed = append(removed, id)
			continue
		}
		cp := make(json.RawMessage, len(trimmed))
		copy(cp, trimmed)
		if ov, hasOv := projectOverrides[id]; hasOv {
			if patched, isCloud, changed, err := patchRawSummaryForProject(cp, ov); err == nil && changed {
				cp = json.RawMessage(patched)
				driftHeals = append(driftHeals, driftHealItem{
					id:      id,
					patched: cp,
					isCloud: isCloud,
				})
			}
		}
		deltaRaw[id] = cp
		sig, live, ok := parseSingleSummaryEntry(cp)
		deltaSigs[id] = sig
		if ok {
			deltaLive[id] = live
			hasLive[id] = true
		}
	}

	h := &p.summariesHub
	var initialSnapshot map[string]json.RawMessage
	h.mu.Lock()
	if streamGen > 0 && !h.isCurrentStreamLocked(streamGen, port, scheme, token) {
		h.mu.Unlock()
		return false
	}
	if h.entries == nil || isInitial {
		h.entries = make(map[string]json.RawMessage, len(deltaRaw))
	}
	for _, id := range removed {
		delete(h.entries, id)
	}
	for id, cp := range deltaRaw {
		h.entries[id] = cp
	}
	if isInitial && len(h.entries) > 0 {
		initialSnapshot = make(map[string]json.RawMessage, len(h.entries))
		for k, v := range h.entries {
			initialSnapshot[k] = v
		}
	}
	h.mu.Unlock()

	s := &p.allTrajectories
	s.mu.Lock()
	var observedSig uint64
	hasSig := false

	if (s.entries != nil || s.body != nil) && s.port == port && s.token == token && !isInitial {
		if s.entries == nil && s.body != nil {
			s.entries, s.parsed = parseAllTrajectoriesWithEntries(s.body)
		}
		if s.entries != nil {
			for _, id := range removed {
				delete(s.entries, id)
			}
			for id, cp := range deltaRaw {
				s.entries[id] = cp
			}
			s.parsed = s.parsed.cloneWithDelta(deltaSigs, deltaLive, hasLive, removed)
			s.body = nil // lazily serialized on next fetchAllTrajectoriesRaw
			s.fetchedAt = time.Now()
			s.hasReactiveOnlyUpdates = true
			s.gen++
			if sig, ok := s.parsed.computeListSignature(); ok {
				observedSig = sig
				hasSig = true
			}
		} else {
			s.fetchedAt = time.Time{}
			s.gen++
		}
	} else if isInitial && len(initialSnapshot) > 0 {
		now := time.Now()
		parsed := buildTrajectoriesIndexFromMap(initialSnapshot)
		s.port = port
		s.token = token
		s.entries = initialSnapshot
		s.body = nil // lazily serialized on next fetchAllTrajectoriesRaw
		s.parsed = parsed
		s.fetchedAt = now
		s.gatSyncedAt = now
		s.hasReactiveOnlyUpdates = true
		s.gen++
		if sig, ok := parsed.computeListSignature(); ok {
			observedSig = sig
			hasSig = true
		}
	} else {
		// Force next snapshot read to incorporate fresh upstream state immediately.
		s.fetchedAt = time.Time{}
		s.gen++
	}
	s.mu.Unlock()

	if hasSig {
		p.observeListSignature(context.Background(), observedSig)
	} else {
		p.events.requestCheck()
	}

	// Self-heal drifted upstream summaries (e.g. after language_server restart, reconcileSummaries,
	// or new user message) via debounced/backed-off JetboxWriteSummary.
	for _, dh := range driftHeals {
		p.scheduleProjectOverrideHeal(dh.id, dh.patched, dh.isCloud)
	}
	return true
}

func buildTrajectoriesIndexFromMap(summaries map[string]json.RawMessage) *allTrajectoriesParsed {
	n := len(summaries)
	idx := &allTrajectoriesParsed{
		sortedIDs: make([]string, 0, n),
		sigByID:   make(map[string]uint64, n),
		liveByID:  make(map[string]subagentLive, n),
	}
	for id, entry := range summaries {
		idx.sortedIDs = append(idx.sortedIDs, id)
		sig, live, ok := parseSingleSummaryEntry(entry)
		idx.sigByID[id] = sig
		if ok {
			idx.liveByID[id] = live
		}
	}
	sort.Strings(idx.sortedIDs)
	return idx
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
