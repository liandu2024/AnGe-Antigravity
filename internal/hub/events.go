package hub

import (
	"compress/flate"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

const (
	hubEventsBeatInterval   = 5 * time.Second
	hubEventsStateInterval  = 1 * time.Second
	hubEventsPingInterval   = 20 * time.Second
	hubEventsReadTimeout    = 45 * time.Second
	hubEventsWriteTimeout   = 5 * time.Second
	hubAlertDedupTTL        = 30 * time.Second
	hubAlertEventIDDedupTTL = 2 * time.Hour
	hubFwdLocalEchoTTL      = 10 * time.Second
	hubCrossChannelEchoTTL  = 15 * time.Second
)

type hubAlertOrigin uint8

const (
	alertOriginDirect hubAlertOrigin = iota
	alertOriginPush
	alertOriginWS
)

type hubEchoCreditEntry struct {
	count     int
	expiresAt time.Time
}

type hubAlertPayload struct {
	project           func() alertProject
	GatewayID         string `json:"gatewayId,omitempty"`
	SourceNodeID      string `json:"sourceNodeId,omitempty"`
	Kind              string `json:"kind"`
	CascadeID         string `json:"cascadeId,omitempty"`
	EventID           string `json:"eventId,omitempty"`
	Title             string `json:"title,omitempty"`
	Body              string `json:"body,omitempty"`
	ConversationTitle string `json:"conversationTitle,omitempty"`
	WorkspaceName     string `json:"workspaceName,omitempty"`
	Summary           string `json:"summary,omitempty"`
	StepCount         int    `json:"stepCount,omitempty"`
}

type hubEventsFrame struct {
	Type      string                  `json:"type"`
	Rev       uint64                  `json:"rev"`
	TS        int64                   `json:"ts,omitempty"`
	Desktop   string                  `json:"desktop,omitempty"`
	Unchanged bool                    `json:"unchanged,omitempty"`
	Alert     *hubAlertPayload        `json:"alert,omitempty"`
	Draft     *proxy.DraftChangeEvent `json:"draft,omitempty"`
}

type hubEventSub struct {
	wake   chan struct{}
	alerts chan hubAlertPayload
	drafts chan proxy.DraftChangeEvent
}

// hubEventsBroadcaster fans out unified cluster revision updates to Hub /gateway/events clients.
type hubEventsBroadcaster struct {
	mu   sync.Mutex
	rev  uint64
	subs map[*hubEventSub]struct{}
}

func (b *hubEventsBroadcaster) currentRev() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rev
}

func (b *hubEventsBroadcaster) bump() uint64 {
	b.mu.Lock()
	b.rev++
	rev := b.rev
	for s := range b.subs {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	b.mu.Unlock()
	return rev
}

func (b *hubEventsBroadcaster) subscribe() (*hubEventSub, func()) {
	s := &hubEventSub{
		wake:   make(chan struct{}, 1),
		alerts: make(chan hubAlertPayload, 16),
		drafts: make(chan proxy.DraftChangeEvent, 32),
	}
	b.mu.Lock()
	if b.subs == nil {
		b.subs = make(map[*hubEventSub]struct{})
	}
	b.subs[s] = struct{}{}
	b.mu.Unlock()
	return s, func() {
		b.mu.Lock()
		delete(b.subs, s)
		b.mu.Unlock()
	}
}

func hubAlertKindFromCategory(category string) string {
	switch strings.TrimSpace(category) {
	case "antigravity_complete":
		return "done"
	case "antigravity_action", "antigravity_action_high", "antigravity_proceed":
		return "action"
	case "antigravity_error", "antigravity_stall", "quota_alert":
		return "error"
	default:
		return ""
	}
}

func stripLeadingBracketNodePrefix(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		if idx := strings.Index(s, "] "); idx > 1 && idx <= 80 {
			return strings.TrimSpace(s[idx+2:])
		}
	}
	return s
}

func forwardedLocalEchoKey(kind, cascadeID, title, body string) string {
	return fmt.Sprintf("%s|%s|%s|%s",
		strings.TrimSpace(kind),
		strings.TrimSpace(cascadeID),
		stripLeadingBracketNodePrefix(notifier.SanitizePushText(title)),
		stripLeadingBracketNodePrefix(notifier.SanitizePushText(body)),
	)
}

func pruneCreditsLocked(m map[string]hubEchoCreditEntry, now time.Time) {
	for k, entry := range m {
		if entry.count <= 0 || !now.Before(entry.expiresAt) {
			delete(m, k)
		}
	}
}

func addCreditLocked(m map[string]hubEchoCreditEntry, key string, expiresAt time.Time) {
	cur := m[key]
	cur.count++
	cur.expiresAt = expiresAt
	m[key] = cur
}

func consumeCreditLocked(m map[string]hubEchoCreditEntry, key string, now time.Time) bool {
	cur, ok := m[key]
	if !ok || cur.count <= 0 || !now.Before(cur.expiresAt) {
		if ok {
			delete(m, key)
		}
		return false
	}
	cur.count--
	if cur.count <= 0 {
		delete(m, key)
	} else {
		m[key] = cur
	}
	return true
}

func (h *Hub) registerForwardedLocalEchoCredit(kind, cascadeID, title, body string) {
	if h == nil {
		return
	}
	now := time.Now()
	h.alertDedupMu.Lock()
	if h.fwdLocalEchoCredits == nil {
		h.fwdLocalEchoCredits = make(map[string]hubEchoCreditEntry)
	}
	pruneCreditsLocked(h.fwdLocalEchoCredits, now)
	addCreditLocked(h.fwdLocalEchoCredits, forwardedLocalEchoKey(kind, cascadeID, title, body), now.Add(hubFwdLocalEchoTTL))
	h.alertDedupMu.Unlock()
}

// EmitAlert deduplicates within a short 30s text window (fallback when no business eventID is supplied)
// and fans a verified non-silent alert out to Hub /gateway/events clients.
func (h *Hub) EmitAlert(nodeID, kind, cascadeID, title, body, convTitle, workspaceName, summary string, stepCount int) bool {
	return h.emitAlertFromOrigin(alertOriginDirect, nodeID, kind, cascadeID, "", title, body, convTitle, workspaceName, summary, stepCount)
}

// EmitAlertWithID deduplicates strictly by (sourceNodeId, eventKind, cascadeId, eventId) whenever eventID is non-empty
// (so distinct events with identical copy are never swallowed, while replays are suppressed), falling back to a
// short 30s text hash window only when eventID is empty.
func (h *Hub) EmitAlertWithID(nodeID, kind, cascadeID, eventID, title, body, convTitle, workspaceName, summary string, stepCount int) bool {
	return h.emitAlertFromOrigin(alertOriginDirect, nodeID, kind, cascadeID, eventID, title, body, convTitle, workspaceName, summary, stepCount)
}

func (h *Hub) emitAlertFromOrigin(origin hubAlertOrigin, nodeID, kind, cascadeID, eventID, title, body, convTitle, workspaceName, summary string, stepCount int) bool {
	if h == nil {
		return false
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return false
	}
	cascadeID = strings.TrimSpace(cascadeID)
	nodeID = strings.TrimSpace(nodeID)
	eventID = strings.TrimSpace(eventID)
	if nodeID == "" && origin == alertOriginDirect && !h.opts.Headless {
		nodeID = LocalNodeID
	}
	if nodeID == "" && cascadeID != "" {
		if owner, ok := h.lookupCascadeNode(cascadeID); ok {
			nodeID = owner
		}
	}

	now := time.Now()
	h.alertDedupMu.Lock()
	if h.alertDedup == nil {
		h.alertDedup = make(map[string]time.Time)
	}
	if h.fwdLocalEchoCredits == nil {
		h.fwdLocalEchoCredits = make(map[string]hubEchoCreditEntry)
	}
	if h.wsEchoCredits == nil {
		h.wsEchoCredits = make(map[string]hubEchoCreditEntry)
	}
	if h.pushEchoCredits == nil {
		h.pushEchoCredits = make(map[string]hubEchoCreditEntry)
	}
	for k, exp := range h.alertDedup {
		if !now.Before(exp) {
			delete(h.alertDedup, k)
		}
	}
	pruneCreditsLocked(h.fwdLocalEchoCredits, now)
	pruneCreditsLocked(h.wsEchoCredits, now)
	pruneCreditsLocked(h.pushEchoCredits, now)

	// 1. Suppress local legacy 4-arg SetWebAlertSink feedback when Hub's local Notifier forwards a remote node push.
	if origin == alertOriginDirect && strings.EqualFold(nodeID, LocalNodeID) && eventID == "" {
		if consumeCreditLocked(h.fwdLocalEchoCredits, forwardedLocalEchoKey(kind, cascadeID, title, body), now) {
			h.alertDedupMu.Unlock()
			return false
		}
	}

	txtKey := fmt.Sprintf("%s|%s|%s|%s|%s",
		nodeID,
		kind,
		cascadeID,
		stripLeadingBracketNodePrefix(title),
		stripLeadingBracketNodePrefix(body),
	)
	txtFP := "txt|" + txtKey

	if eventID != "" {
		idFP := fmt.Sprintf("id|%s|%s|%s|%s", nodeID, kind, cascadeID, eventID)
		if exp, dup := h.alertDedup[idFP]; dup && now.Before(exp) {
			switch origin {
			case alertOriginWS:
				_ = consumeCreditLocked(h.wsEchoCredits, txtKey, now)
			case alertOriginPush:
				_ = consumeCreditLocked(h.pushEchoCredits, txtKey, now)
			}
			h.alertDedupMu.Unlock()
			return false
		}
		h.alertDedup[idFP] = now.Add(hubAlertEventIDDedupTTL)
		if origin == alertOriginPush {
			if consumeCreditLocked(h.pushEchoCredits, txtKey, now) {
				h.alertDedupMu.Unlock()
				return false
			}
			addCreditLocked(h.wsEchoCredits, txtKey, now.Add(hubCrossChannelEchoTTL))
		}
	} else {
		switch origin {
		case alertOriginWS:
			// Remote node Notifier has already deduplicated local events before writing /gateway/events;
			// only cancel cross-channel echo when an unpaired reverse push already emitted this alert.
			if consumeCreditLocked(h.wsEchoCredits, txtKey, now) {
				h.alertDedupMu.Unlock()
				return false
			}
			addCreditLocked(h.pushEchoCredits, txtKey, now.Add(hubCrossChannelEchoTTL))
		case alertOriginPush:
			if consumeCreditLocked(h.pushEchoCredits, txtKey, now) {
				h.alertDedup[txtFP] = now.Add(hubAlertDedupTTL)
				h.alertDedupMu.Unlock()
				return false
			}
			if exp, dup := h.alertDedup[txtFP]; dup && now.Before(exp) {
				h.alertDedupMu.Unlock()
				return false
			}
			h.alertDedup[txtFP] = now.Add(hubAlertDedupTTL)
			addCreditLocked(h.wsEchoCredits, txtKey, now.Add(hubCrossChannelEchoTTL))
		default:
			if exp, dup := h.alertDedup[txtFP]; dup && now.Before(exp) {
				h.alertDedupMu.Unlock()
				return false
			}
			h.alertDedup[txtFP] = now.Add(hubAlertDedupTTL)
		}
	}
	h.alertDedupMu.Unlock()

	// Apply the Hub's policy after matching cross-channel echoes, so a
	// redacted alert cannot accidentally collapse distinct original events.
	if (origin == alertOriginPush || origin == alertOriginWS) && h.opts.Notifier.Redacted() {
		title, body = notifier.RedactedForwardedText(kind, "")
		convTitle, workspaceName, summary = "", "", ""
	}
	h.broadcastAlertPayload(hubAlertPayload{
		SourceNodeID:      nodeID,
		Kind:              kind,
		CascadeID:         cascadeID,
		EventID:           eventID,
		Title:             title,
		Body:              body,
		ConversationTitle: convTitle,
		WorkspaceName:     workspaceName,
		Summary:           summary,
		StepCount:         stepCount,
	})
	return true
}

// BroadcastAlertEvent fans a verified task alert out to all connected Hub /gateway/events WebSocket clients.
func (h *Hub) BroadcastAlertEvent(kind, cascadeID, title, body string) {
	h.BroadcastAlertEventWithMeta(kind, cascadeID, title, body, "", "", "", 0)
}

// BroadcastAlertEventWithMeta fans an enriched task alert (with title/workspace/summary) out to Hub Web clients.
func (h *Hub) BroadcastAlertEventWithMeta(kind, cascadeID, title, body, convTitle, workspaceName, summary string, stepCount int) {
	if h == nil || kind == "" {
		return
	}
	h.broadcastAlertPayload(hubAlertPayload{
		Kind:              kind,
		CascadeID:         cascadeID,
		Title:             title,
		Body:              body,
		ConversationTitle: convTitle,
		WorkspaceName:     workspaceName,
		Summary:           summary,
		StepCount:         stepCount,
	})
}

func (h *Hub) alertGatewayID() string {
	gw, _ := h.opts.Notifier.GatewayIdentity()
	if gw == "" && h.opts.Proxy != nil {
		gw, _ = h.opts.Proxy.GatewayIdentity()
	}
	if gw == "" {
		gw = h.hubID
	}
	return gw
}

func (h *Hub) broadcastAlertPayload(al hubAlertPayload) {
	if h == nil || al.Kind == "" {
		return
	}
	al.GatewayID = h.alertGatewayID()
	if al.SourceNodeID == "" && !h.opts.Headless {
		al.SourceNodeID = LocalNodeID
	}
	// One lookup per alert, shared by all selected-project subscribers. Avoid
	// network I/O under the broadcaster lock or when nobody needs it.
	nodeID, cid := al.SourceNodeID, al.CascadeID
	al.project = sync.OnceValue(func() alertProject { return h.resolveAlertProject(nodeID, cid) })
	h.events.mu.Lock()
	for s := range h.events.subs {
		select {
		case s.alerts <- al:
		default:
		}
	}
	h.events.mu.Unlock()
}

// BroadcastDraftEvent fans a roaming draft change out to all connected Hub /gateway/events WebSocket clients.
func (h *Hub) BroadcastDraftEvent(ev proxy.DraftChangeEvent) {
	if h == nil || ev.ScopeKey == "" {
		return
	}
	h.events.mu.Lock()
	for s := range h.events.subs {
		select {
		case s.drafts <- ev:
		default:
		}
	}
	h.events.mu.Unlock()
}

// BumpEvents increments the Hub's unified conversation-list revision and notifies all connected clients.
func (h *Hub) BumpEvents() {
	h.events.bump()
}

// desktopState returns "ok" whenever either the local LS (if non-headless) or at least one remote node LS is healthy.
func (h *Hub) desktopState() string {
	if h.localLSHealthy() {
		return "ok"
	}
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, st := range h.nodeStates {
		if st.Enabled && st.Online && st.LSHealthy {
			return "ok"
		}
	}
	return "down"
}

// HandleEvents serves the unified Hub GET /gateway/events WebSocket stream.
// Wire format is 100% identical to single-host proxy.HandleEvents so mobile/web clients work unchanged.
func (h *Hub) HandleEvents(w http.ResponseWriter, r *http.Request) {
	hasSinceRev := r.URL.Query().Has("sinceRev")
	sinceRev, sinceRevErr := strconv.ParseUint(r.URL.Query().Get("sinceRev"), 10, 64)

	conn, err := hubWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[HubEvents] WS upgrade failed", "err", err)
		return
	}
	_ = conn.SetCompressionLevel(flate.BestSpeed)
	defer conn.Close()
	defer h.trackWS(conn)()
	defer h.registerActiveWS(r, func() { _ = conn.Close() })()

	sub, unsub := h.events.subscribe()
	defer unsub()

	var writeMu sync.Mutex
	writeFrame := func(f hubEventsFrame) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(hubEventsWriteTimeout))
		return conn.WriteJSON(f)
	}

	closed := make(chan struct{})
	conn.SetReadLimit(64 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(hubEventsReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(hubEventsReadTimeout))
	})
	go func() {
		defer close(closed)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(hubEventsReadTimeout))
		}
	}()

	curRev := h.events.currentRev()
	helloUnchanged := hasSinceRev && sinceRevErr == nil && curRev == sinceRev
	desktop := h.desktopState()
	sendBeat := func(typ string, unchanged bool) error {
		return writeFrame(hubEventsFrame{
			Type:      typ,
			Rev:       h.events.currentRev(),
			TS:        time.Now().UnixMilli(),
			Desktop:   desktop,
			Unchanged: unchanged,
		})
	}
	if err := sendBeat("hello", helloUnchanged); err != nil {
		return
	}

	beatTick := time.NewTicker(hubEventsBeatInterval)
	defer beatTick.Stop()
	stateTick := time.NewTicker(hubEventsStateInterval)
	defer stateTick.Stop()
	pingTick := time.NewTicker(hubEventsPingInterval)
	defer pingTick.Stop()

	for {
		select {
		case <-closed:
			return
		case <-sub.wake:
			if err := writeFrame(hubEventsFrame{Type: "changed", Rev: h.events.currentRev()}); err != nil {
				return
			}
		case al := <-sub.alerts:
			livePr, okPr := h.resolveLivePrincipal(r)
			if !okPr {
				return
			}
			if !canReceiveHubAlert(livePr, al) {
				continue
			}
			alCopy := al
			if err := writeFrame(hubEventsFrame{Type: "alert", Rev: h.events.currentRev(), TS: time.Now().UnixMilli(), Alert: &alCopy}); err != nil {
				return
			}
		case ev := <-sub.drafts:
			evCopy := ev
			if err := writeFrame(hubEventsFrame{Type: "drafts_changed", Rev: h.events.currentRev(), TS: time.Now().UnixMilli(), Draft: &evCopy}); err != nil {
				return
			}
		case <-beatTick.C:
			desktop = h.desktopState()
			if err := sendBeat("beat", false); err != nil {
				return
			}
		case <-stateTick.C:
			if now := h.desktopState(); now != desktop {
				desktop = now
				if err := sendBeat("beat", false); err != nil {
					return
				}
			}
		case <-pingTick.C:
			writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(hubEventsWriteTimeout))
			err := conn.WriteMessage(websocket.PingMessage, nil)
			writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// ensureRemoteEventWatcher ensures a background WS subscriber is listening to a remote node's /gateway/events.
func (h *Hub) ensureRemoteEventWatcher(node NodeConfig) {
	if !node.Enabled || node.BaseURL == "" {
		return
	}
	h.watchMu.Lock()
	if h.nodeWatchers == nil {
		h.nodeWatchers = make(map[string]nodeWatcherEntry)
	}
	if existing, ok := h.nodeWatchers[node.ID]; ok && existing.baseURL == node.BaseURL && existing.token == node.Token {
		h.watchMu.Unlock()
		return
	} else if ok && existing.cancel != nil {
		existing.cancel()
	}

	ctx, cancel := context.WithCancel(h.rootCtx)
	h.nodeWatchers[node.ID] = nodeWatcherEntry{
		baseURL: node.BaseURL,
		token:   node.Token,
		cancel:  cancel,
	}
	h.watchMu.Unlock()

	go h.runRemoteEventWatcher(ctx, node)
}

func (h *Hub) stopRemoteEventWatcher(nodeID string) {
	h.watchMu.Lock()
	if existing, ok := h.nodeWatchers[nodeID]; ok {
		if existing.cancel != nil {
			existing.cancel()
		}
		delete(h.nodeWatchers, nodeID)
	}
	h.watchMu.Unlock()
}

func (h *Hub) runRemoteEventWatcher(ctx context.Context, node NodeConfig) {
	initBackoff := 1 * time.Second
	if h.watcherBackoff > 0 {
		initBackoff = h.watcherBackoff
	}
	backoff := initBackoff
	const maxBackoff = 15 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}
		wsURL, err := buildNodeWSURL(node.BaseURL, "/gateway/events", "")
		if err != nil {
			return
		}
		header := make(http.Header)
		header.Set(HeaderHubForwarded, "1")
		if node.Token != "" {
			header.Set(HeaderHubToken, node.Token)
			header.Set("Authorization", "Bearer "+node.Token)
		}

		dialer := websocket.Dialer{
			Proxy:            nil,
			HandshakeTimeout: 3 * time.Second,
			NetDialContext:   h.wsDialContext,
		}
		conn, resp, err := dialer.DialContext(ctx, wsURL, header)
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		backoff = initBackoff
		doneCh := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = conn.Close()
			case <-doneCh:
			}
		}()

		for {
			_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
			_, msg, rErr := conn.ReadMessage()
			if rErr != nil {
				break
			}
			var frame hubEventsFrame
			if json.Unmarshal(msg, &frame) != nil {
				continue
			}
			h.reconcileRemoteWatcherFrame(node, frame)
		}
		close(doneCh)
		_ = conn.Close()

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
	}
}

func (h *Hub) recordRemoteWatcherSeenOnly(nodeID string, seenRev uint64) {
	if seenRev == 0 {
		return
	}
	h.remoteRevMu.Lock()
	if h.remoteRevs == nil {
		h.remoteRevs = make(map[string]remoteNodeRevState)
	}
	st := h.remoteRevs[nodeID]
	st.lastSeenRev = seenRev
	h.remoteRevs[nodeID] = st
	h.remoteRevMu.Unlock()
}

func (h *Hub) advanceRemoteWatcherHelloRev(nodeID string, helloRev uint64) bool {
	h.remoteRevMu.Lock()
	if h.remoteRevs == nil {
		h.remoteRevs = make(map[string]remoteNodeRevState)
	}
	st := h.remoteRevs[nodeID]
	shouldBump := st.everConnected && helloRev != st.lastNotifiedListRev
	st.lastSeenRev = helloRev
	st.lastNotifiedListRev = helloRev
	st.everConnected = true
	h.remoteRevs[nodeID] = st
	h.remoteRevMu.Unlock()
	return shouldBump
}

func (h *Hub) advanceRemoteWatcherListRev(nodeID string, listRev uint64) bool {
	h.remoteRevMu.Lock()
	if h.remoteRevs == nil {
		h.remoteRevs = make(map[string]remoteNodeRevState)
	}
	st := h.remoteRevs[nodeID]
	shouldBump := listRev == 0 || !st.everConnected || listRev != st.lastNotifiedListRev
	if listRev > 0 {
		st.lastSeenRev = listRev
	}
	if listRev > 0 || !st.everConnected {
		st.lastNotifiedListRev = listRev
		st.everConnected = true
	}
	h.remoteRevs[nodeID] = st
	h.remoteRevMu.Unlock()
	return shouldBump
}

func (h *Hub) invalidateRemoteNodeCache(nodeID string) {
	if nodeID == "" {
		return
	}
	h.verifyMu.Lock()
	delete(h.verifyCooldown, nodeID)
	h.verifyMu.Unlock()

	h.stateMu.Lock()
	if st, ok := h.nodeStates[nodeID]; ok {
		st.LastSeen = time.Time{}
		st.statusAt = time.Time{}
		h.nodeStates[nodeID] = st
	}
	h.stateMu.Unlock()
}

func (h *Hub) reconcileRemoteWatcherFrame(node NodeConfig, frame hubEventsFrame) {
	if frame.Desktop != "" {
		h.updateNodeDesktopState(node.ID, frame.Desktop == "ok")
	}

	switch frame.Type {
	case "hello":
		if h.advanceRemoteWatcherHelloRev(node.ID, frame.Rev) {
			h.invalidateRemoteNodeCache(node.ID)
			h.BumpEvents()
		}

	case "beat", "heartbeat":
		// Heartbeat frames only report connection health and latest observed frame sequence;
		// they must NEVER advance lastNotifiedListRev or swallow subsequent list changes.
		h.recordRemoteWatcherSeenOnly(node.ID, frame.Rev)

	case "changed", "list_changed":
		if h.advanceRemoteWatcherListRev(node.ID, frame.Rev) {
			h.invalidateRemoteNodeCache(node.ID)
			h.BumpEvents()
		}

	case "alert":
		h.recordRemoteWatcherSeenOnly(node.ID, frame.Rev)
		if frame.Alert == nil || strings.TrimSpace(frame.Alert.Kind) == "" {
			return
		}
		al := *frame.Alert
		if cid := strings.TrimSpace(al.CascadeID); cid != "" {
			h.indexCascade(cid, node.ID)
		}
		nodeName := strings.TrimSpace(node.Name)
		if nodeName != "" {
			prefix := "[" + nodeName + "] "
			if !strings.HasPrefix(al.Body, prefix) && !strings.HasPrefix(al.Title, prefix) {
				if al.Body != "" {
					al.Body = prefix + al.Body
				} else if al.Title != "" {
					al.Title = prefix + al.Title
				}
			}
			if al.WorkspaceName != "" {
				al.WorkspaceName = prefixWorkspaceWithNode(nodeName, al.WorkspaceName)
			}
		}
		h.emitAlertFromOrigin(alertOriginWS, node.ID, al.Kind, al.CascadeID, al.EventID, al.Title, al.Body, al.ConversationTitle, al.WorkspaceName, al.Summary, al.StepCount)

	case "drafts_changed":
		h.recordRemoteWatcherSeenOnly(node.ID, frame.Rev)
		if frame.Draft != nil && frame.Draft.ScopeKey != "" {
			h.BroadcastDraftEvent(*frame.Draft)
		}
	}
}
