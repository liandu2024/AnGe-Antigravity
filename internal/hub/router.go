package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

type nodeWatcherEntry struct {
	baseURL string
	token   string
	cancel  context.CancelFunc
}

type localAttachmentEntry struct {
	local      proxy.Attachment
	replicated map[string]proxy.Attachment // nodeID -> remote attachment metadata
}

type remoteNodeRevState struct {
	lastSeenRev         uint64
	lastNotifiedListRev uint64
	everConnected       bool
}

// Hub aggregates a local optional Antigravity gateway and any number of LAN mgy nodes
// behind one unified gateway endpoint (single QR pairing, auth, E2EE, tunnel, and push).
type Hub struct {
	opts    Options
	store   *Store
	hubID   string
	hubName string

	rootCtx    context.Context
	rootCancel context.CancelFunc

	transport    *http.Transport
	probeClient  *http.Client
	listClient   *http.Client
	rpcClient    *http.Client
	streamClient *http.Client
	probeTimeout time.Duration
	listTimeout  time.Duration

	stateMu    sync.RWMutex
	nodeStates map[string]NodeStatus

	discMu       sync.RWMutex
	discovered   map[string]DiscoveredNode
	probeTrigger chan struct{}

	verifyMu       sync.Mutex
	verifyCooldown map[string]time.Time
	registerRL     *auth.RateLimiter

	indexMu              sync.RWMutex
	createdCascades      map[string]createdCascadeOwner
	cascadeIndex         map[string]map[string]bool // cascadeID -> set of nodeIDs ("local" or remote node ID)
	purgedCascades       map[string]bool            // cascadeIDs removed via purgeNodeIndices (blocks repoPath fallback)
	approvalIndex        map[string]map[string]bool // codex approvalKey -> set of nodeIDs
	workspaceIndex       map[string]map[string]bool // normalized workspace path/URI -> set of nodeIDs
	archivedCodexThreads map[string]map[string]bool // rawThreadID -> set of nodeIDs archived in this Hub lifecycle
	projectIDIndex       map[string]map[string]bool // raw projectID -> set of nodeIDs
	taskIndex            map[string]string          // taskID/logURI -> nodeID
	attachments          map[string]*localAttachmentEntry

	events hubEventsBroadcaster

	alertDedupMu        sync.Mutex
	alertDedup          map[string]time.Time
	fwdLocalEchoCredits map[string]hubEchoCreditEntry
	wsEchoCredits       map[string]hubEchoCreditEntry
	pushEchoCredits     map[string]hubEchoCreditEntry

	remoteRevMu sync.Mutex
	remoteRevs  map[string]remoteNodeRevState

	watchMu        sync.Mutex
	nodeWatchers   map[string]nodeWatcherEntry
	wsDialContext  func(ctx context.Context, network, addr string) (net.Conn, error)
	watcherBackoff time.Duration

	wsMu    sync.Mutex
	wsConns map[*websocket.Conn]struct{}

	authMu          sync.RWMutex
	usersStore      *auth.UsersStore
	sessionStore    *auth.SessionStore
	projectResolver notifier.CascadeProjectResolver
}

// NewHub creates a configured Hub instance. Call Start() to begin discovery, health probing, and event fan-in.
func NewHub(opts Options) (*Hub, error) {
	store, err := NewStore(opts.DataDir, opts.Secret)
	if err != nil {
		return nil, err
	}

	probeTimeout := opts.ProbeTimeout
	if probeTimeout <= 0 {
		probeTimeout = DefaultProbeTimeout
	}
	listTimeout := opts.ListTimeout
	if listTimeout <= 0 {
		listTimeout = DefaultListTimeout
	}
	if opts.ProbeInterval <= 0 {
		opts.ProbeInterval = DefaultProbeInterval
	}

	hubID := strings.TrimSpace(opts.HubID)
	if hubID == "" {
		hubID = "hub-" + randomHex(6)
	}
	hubName := strings.TrimSpace(opts.HubName)
	if hubName == "" {
		hubName = "Multigravity Hub"
	}

	tr := newNodeTransport()
	rootCtx, rootCancel := context.WithCancel(context.Background())

	h := &Hub{
		opts:                 opts,
		store:                store,
		hubID:                hubID,
		hubName:              hubName,
		rootCtx:              rootCtx,
		rootCancel:           rootCancel,
		transport:            tr,
		probeClient:          &http.Client{Transport: tr, Timeout: probeTimeout + 200*time.Millisecond, CheckRedirect: rejectAllRedirects},
		listClient:           &http.Client{Transport: tr, Timeout: listTimeout + 300*time.Millisecond, CheckRedirect: rejectAllRedirects},
		rpcClient:            &http.Client{Transport: tr, Timeout: 30 * time.Second, CheckRedirect: rejectAllRedirects},
		streamClient:         &http.Client{Transport: tr, Timeout: 0, CheckRedirect: rejectAllRedirects},
		probeTimeout:         probeTimeout,
		listTimeout:          listTimeout,
		nodeStates:           make(map[string]NodeStatus),
		discovered:           make(map[string]DiscoveredNode),
		probeTrigger:         make(chan struct{}, 1),
		verifyCooldown:       make(map[string]time.Time),
		registerRL:           auth.NewRateLimiter(),
		createdCascades:      make(map[string]createdCascadeOwner),
		cascadeIndex:         make(map[string]map[string]bool),
		purgedCascades:       make(map[string]bool),
		approvalIndex:        make(map[string]map[string]bool),
		workspaceIndex:       make(map[string]map[string]bool),
		archivedCodexThreads: make(map[string]map[string]bool),
		projectIDIndex:       make(map[string]map[string]bool),
		taskIndex:            make(map[string]string),
		attachments:          make(map[string]*localAttachmentEntry),
		alertDedup:           make(map[string]time.Time),
		fwdLocalEchoCredits:  make(map[string]hubEchoCreditEntry),
		wsEchoCredits:        make(map[string]hubEchoCreditEntry),
		pushEchoCredits:      make(map[string]hubEchoCreditEntry),
		remoteRevs:           make(map[string]remoteNodeRevState),
		nodeWatchers:         make(map[string]nodeWatcherEntry),
		wsConns:              make(map[*websocket.Conn]struct{}),
	}
	store.SetOnNodeChanged(func(nodeID string) {
		h.stateMu.Lock()
		if current, ok := store.GetNodeByID(nodeID); !ok || current.ConfigRevision != h.nodeStates[nodeID].configRevision {
			delete(h.nodeStates, nodeID)
		}
		h.stateMu.Unlock()
		h.purgeNodeIndices(nodeID)
	})

	// Register CLI-supplied static nodes (idempotent upsert).
	for _, rawSpec := range opts.StaticNodes {
		for _, part := range strings.Split(rawSpec, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			nc, parseErr := ParseStaticNodeSpec(part)
			if parseErr != nil {
				slog.Warn("[Hub] Ignoring invalid static node spec", "spec", part, "err", parseErr)
				continue
			}
			if _, err := store.UpsertNode(nc); err != nil {
				slog.Warn("[Hub] Failed to store static node", "spec", part, "err", err)
			}
		}
	}

	return h, nil
}

// Store returns the underlying persistent node store.
func (h *Hub) Store() *Store { return h.store }

// Secret returns the Hub cluster shared secret.
func (h *Hub) Secret() string { return h.store.Secret() }

// JoinCode returns the current interactive LAN join code.
func (h *Hub) JoinCode() string { return h.store.JoinCode() }

// HubName returns the Hub's display name.
func (h *Hub) HubName() string { return h.hubName }

// Headless reports whether local Antigravity LS is disabled.
func (h *Hub) Headless() bool { return h.opts.Headless }

// Start launches LAN UDP discovery, periodic node health probes, and event fan-in watchers.
func (h *Hub) Start(ctx context.Context) {
	if ctx != nil {
		go func() {
			<-ctx.Done()
			h.Stop()
		}()
	}

	h.startHubDiscovery(h.rootCtx)

	// Bridge local proxy summary updates into unified Hub events (if not headless).
	if !h.opts.Headless && h.opts.Proxy != nil {
		go func() {
			wake, unsub := h.opts.Proxy.SubscribeSummaryUpdates()
			defer unsub()
			for {
				select {
				case <-h.rootCtx.Done():
					return
				case <-wake:
					h.BumpEvents()
				}
			}
		}()
	}

	// Initial probe + background health probe loop.
	go func() {
		h.ProbeAllNodes(h.rootCtx)
		ticker := time.NewTicker(h.opts.ProbeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-h.rootCtx.Done():
				return
			case <-ticker.C:
				h.ProbeAllNodes(h.rootCtx)
			}
		}
	}()
}

// Stop shuts down background discovery, health probes, event watchers, and open bridged WebSockets.
func (h *Hub) Stop() {
	h.rootCancel()
	if h.registerRL != nil {
		h.registerRL.Close()
	}

	h.watchMu.Lock()
	for id, entry := range h.nodeWatchers {
		if entry.cancel != nil {
			entry.cancel()
		}
		delete(h.nodeWatchers, id)
	}
	h.watchMu.Unlock()

	h.wsMu.Lock()
	conns := make([]*websocket.Conn, 0, len(h.wsConns))
	for c := range h.wsConns {
		conns = append(conns, c)
	}
	h.wsConns = make(map[*websocket.Conn]struct{})
	h.wsMu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}

	if h.transport != nil {
		h.transport.CloseIdleConnections()
	}
}

func (h *Hub) trackWS(c *websocket.Conn) func() {
	h.wsMu.Lock()
	h.wsConns[c] = struct{}{}
	h.wsMu.Unlock()
	return func() {
		h.wsMu.Lock()
		delete(h.wsConns, c)
		h.wsMu.Unlock()
	}
}

func (h *Hub) localLSHealthy() bool {
	if h.opts.Headless || h.opts.Inspector == nil {
		return false
	}
	cur := h.opts.Inspector.Current()
	return cur != nil && cur.IsHealthy && cur.Port > 0
}

// HasAnyHealthyNode reports whether local LS (non-headless) or any enabled remote node has a healthy LS.
func (h *Hub) HasAnyHealthyNode() bool {
	if h.localLSHealthy() {
		return true
	}
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, st := range h.nodeStates {
		if st.Enabled && st.Online && st.LSHealthy {
			return true
		}
	}
	return false
}

// ProbeAllNodes concurrently probes all registered remote nodes and ensures event watchers for online nodes.
func (h *Hub) ProbeAllNodes(ctx context.Context) {
	nodes := h.store.ListNodes()
	if len(nodes) == 0 {
		return
	}
	var wg sync.WaitGroup
	changed := false
	var changedMu sync.Mutex

	for _, n := range nodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			st := h.probeNode(ctx, node)

			current, statusChanged, applied := h.publishNodeStatus(st)
			if !applied {
				return
			}
			if st.Online {
				h.ensureRemoteEventWatcher(current)
			}
			if statusChanged {
				changedMu.Lock()
				changed = true
				changedMu.Unlock()
			}
		}(n)
	}
	wg.Wait()

	if changed {
		h.BumpEvents()
	}
}

func (h *Hub) probeNodeAndRefresh(node NodeConfig) {
	st := h.probeNode(h.rootCtx, node)
	current, _, applied := h.publishNodeStatus(st)
	if !applied {
		return
	}
	if st.Online {
		h.ensureRemoteEventWatcher(current)
	}
	h.BumpEvents()
}

func (h *Hub) markNodeError(nodeID string, err error) {
	h.stateMu.Lock()
	st := h.nodeStates[nodeID]
	wasOnline := st.Online
	st.ID = nodeID
	st.Online = false
	st.LSHealthy = false
	if err != nil {
		st.LastError = err.Error()
	}
	h.nodeStates[nodeID] = st
	h.stateMu.Unlock()
	if wasOnline {
		h.BumpEvents()
	}
}

func (h *Hub) updateNodeDesktopState(nodeID string, lsHealthy bool) {
	h.stateMu.Lock()
	st, ok := h.nodeStates[nodeID]
	if ok && st.LSHealthy != lsHealthy {
		st.LSHealthy = lsHealthy
		st.statusAt = time.Time{}
		st.Online = true
		st.LastSeen = time.Now()
		h.nodeStates[nodeID] = st
		h.stateMu.Unlock()
		h.BumpEvents()
		return
	}
	h.stateMu.Unlock()
}

// ValidateHubAuthToken checks whether an incoming token belongs to a registered node (used by AuthPolicy).
func (h *Hub) ValidateHubAuthToken(token string) (string, bool) {
	if node, ok := h.store.ValidateNodeToken(token); ok {
		return "hub-node:" + node.ID, true
	}
	return "", false
}

// isOwnerNodeRegistered reports whether ownerID refers to local or a currently registered remote node ID.
func (h *Hub) isOwnerNodeRegistered(ownerID string) bool {
	if ownerID == "" {
		return false
	}
	if ownerID == LocalNodeID {
		return true
	}
	_, ok := h.store.GetNodeByID(ownerID)
	return ok
}

// isOwnerNodeActive reports whether ownerID refers to an active local or enabled remote node.
func (h *Hub) isOwnerNodeActive(ownerID string) bool {
	if ownerID == "" {
		return false
	}
	if ownerID == LocalNodeID {
		return !h.opts.Headless
	}
	n, ok := h.store.GetNodeByID(ownerID)
	return ok && n.Enabled
}

// indexCascade records cascadeId -> nodeID. For Antigravity cascades (non-"cx_"), ownership
// remains single-owner against active nodes (preventing cross-node hijack); for Codex threads
// ("cx_*"), multiple hosts may legitimately hold colliding thread IDs, so all owners are tracked
// in a multi-owner set and disambiguated at request time.
func (h *Hub) indexCascade(cascadeID, nodeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	nid := strings.TrimSpace(nodeID)
	if cid == "" || nid == "" {
		return false
	}
	isCodex := strings.HasPrefix(cid, "cx_")
	h.indexMu.Lock()
	set := h.cascadeIndex[cid]
	if owner, ok := h.createdCascades[cid]; ok && owner.proof.NodeID != nid {
		delete(h.createdCascades, cid)
	}
	if !isCodex && len(set) > 0 {
		for existing := range set {
			if existing != nid && h.isOwnerNodeActive(existing) {
				h.indexMu.Unlock()
				slog.Warn("[Hub] Blocked cascade routing overwrite by non-owner node",
					"cascade_id", cid, "existing_owner", existing, "claimed_by", nid)
				return false
			}
		}
		set = map[string]bool{nid: true}
		h.cascadeIndex[cid] = set
	} else {
		if set == nil {
			set = make(map[string]bool)
			h.cascadeIndex[cid] = set
		}
		set[nid] = true
	}
	delete(h.purgedCascades, cid)
	h.indexMu.Unlock()
	return true
}

// reassignCascade updates cascade ownership after the Hub has verified the prior owner no longer holds it.
func (h *Hub) reassignCascade(cascadeID, nodeID string) {
	cid := strings.TrimSpace(cascadeID)
	nid := strings.TrimSpace(nodeID)
	if cid == "" || nid == "" {
		return
	}
	h.indexMu.Lock()
	delete(h.createdCascades, cid)
	h.cascadeIndex[cid] = map[string]bool{nid: true}
	delete(h.purgedCascades, cid)
	h.indexMu.Unlock()
}

// verifyCascadeStillOwnedBy actively queries ownerNodeID to check whether it still owns cascadeID.
// Fails closed (returns true) on transient transport/5xx errors so an unreachable node's cascades
// cannot be hijacked by another node.
func (h *Hub) verifyCascadeStillOwnedBy(ctx context.Context, cascadeID, ownerNodeID string, local http.Handler) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || ownerNodeID == "" || !h.isOwnerNodeActive(ownerNodeID) {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, h.listTimeout)
	defer cancel()

	// Codex threads carry the cx_ prefix: never probe Antigravity LanguageServerService/GetCascadeTrajectory.
	if strings.HasPrefix(cid, "cx_") {
		rawThreadID := strings.TrimPrefix(cid, "cx_")
		if rawThreadID == "" {
			return false
		}
		codexPath := "/gateway/codex/threads/" + url.PathEscape(rawThreadID)
		var code int
		var body []byte
		if ownerNodeID == LocalNodeID {
			if local == nil {
				return true
			}
			req, rErr := http.NewRequestWithContext(probeCtx, http.MethodGet, codexPath, nil)
			if rErr != nil {
				return true
			}
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			code = rec.Code
			body = rec.Body.Bytes()
		} else {
			ownerNode, ok := h.store.GetNodeByID(ownerNodeID)
			if !ok || !ownerNode.Enabled {
				return false
			}
			var reqErr error
			code, _, body, reqErr = h.doNodeRequest(probeCtx, h.listClient, ownerNode, http.MethodGet, codexPath, "", nil, "")
			if reqErr != nil {
				return true
			}
		}
		if code == http.StatusOK {
			return true
		}
		if code == http.StatusNotFound {
			return false
		}
		lower := strings.ToLower(string(body))
		if strings.Contains(lower, "not found") || strings.Contains(lower, "not_found") {
			return false
		}
		return true
	}

	probeBody, err := json.Marshal(map[string]string{"cascadeId": cid})
	if err != nil {
		return true
	}

	var (
		code int
		body []byte
	)
	if ownerNodeID == LocalNodeID {
		if local == nil {
			return true
		}
		req, rErr := http.NewRequestWithContext(probeCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", bytes.NewReader(probeBody))
		if rErr != nil {
			return true
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set(HeaderHubForwarded, "1")
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, req)
		code = rec.Code
		body = rec.Body.Bytes()
	} else {
		ownerNode, ok := h.store.GetNodeByID(ownerNodeID)
		if !ok || !ownerNode.Enabled {
			return false
		}
		var reqErr error
		code, _, body, reqErr = h.doNodeRequest(
			probeCtx, h.listClient, ownerNode, http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory",
			"", probeBody, "application/json",
		)
		if reqErr != nil {
			return true
		}
	}

	if code == http.StatusOK && looksLikeOwnedTrajectoryResponse(body) {
		return true
	}
	if code == http.StatusNotFound {
		return false
	}
	lower := strings.ToLower(string(body))
	if strings.Contains(lower, "not found") || strings.Contains(lower, "not_found") || strings.Contains(lower, "does not exist") {
		return false
	}
	// Fail closed on 5xx or ambiguous upstream errors.
	return true
}

func (h *Hub) collectOwnersFromSetLocked(set map[string]bool) (owners []string, staleNodeIDs []string) {
	if len(set) == 0 {
		return nil, nil
	}
	active := make([]string, 0, len(set))
	registered := make([]string, 0, len(set))
	for nid := range set {
		if nid == "" {
			continue
		}
		if !h.isOwnerNodeRegistered(nid) {
			staleNodeIDs = append(staleNodeIDs, nid)
			continue
		}
		registered = append(registered, nid)
		if h.isOwnerNodeActive(nid) {
			active = append(active, nid)
		}
	}
	if len(active) > 0 {
		sort.Strings(active)
		return active, staleNodeIDs
	}
	if len(registered) == 0 {
		return nil, staleNodeIDs
	}
	sort.Strings(registered)
	return registered, staleNodeIDs
}

func (h *Hub) purgeStaleNodeIDs(stale []string) {
	for _, nid := range stale {
		h.purgeNodeIndices(nid)
	}
}

func (h *Hub) purgeNodeIndices(nodeID string) {
	nid := strings.TrimSpace(nodeID)
	if nid == "" {
		return
	}
	h.indexMu.Lock()
	for cid, set := range h.cascadeIndex {
		if set[nid] {
			delete(h.createdCascades, cid)
			delete(set, nid)
			if len(set) == 0 {
				delete(h.cascadeIndex, cid)
				h.purgedCascades[cid] = true
			}
		}
	}
	for ak, set := range h.approvalIndex {
		if set[nid] {
			delete(set, nid)
			if len(set) == 0 {
				delete(h.approvalIndex, ak)
			}
		}
	}
	for tid, owner := range h.taskIndex {
		if owner == nid {
			delete(h.taskIndex, tid)
		}
	}
	for pid, set := range h.projectIDIndex {
		if set[nid] {
			delete(set, nid)
			if len(set) == 0 {
				delete(h.projectIDIndex, pid)
			}
		}
	}
	for ws, set := range h.workspaceIndex {
		delete(set, nid)
		if len(set) == 0 {
			delete(h.workspaceIndex, ws)
		}
	}
	for tid, set := range h.archivedCodexThreads {
		delete(set, nid)
		if len(set) == 0 {
			delete(h.archivedCodexThreads, tid)
		}
	}
	h.indexMu.Unlock()

	h.remoteRevMu.Lock()
	delete(h.remoteRevs, nid)
	h.remoteRevMu.Unlock()

	h.verifyMu.Lock()
	delete(h.verifyCooldown, nid)
	h.verifyMu.Unlock()
}

func (h *Hub) removeCascade(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	h.indexMu.Lock()
	delete(h.createdCascades, cid)
	delete(h.cascadeIndex, cid)
	h.indexMu.Unlock()
}

func (h *Hub) removeCascadeForNode(cascadeID, nodeID string) {
	cid := strings.TrimSpace(cascadeID)
	nid := strings.TrimSpace(nodeID)
	if cid == "" || nid == "" {
		return
	}
	h.indexMu.Lock()
	if set, ok := h.cascadeIndex[cid]; ok {
		delete(h.createdCascades, cid)
		delete(set, nid)
		if len(set) == 0 {
			delete(h.cascadeIndex, cid)
		}
	}
	h.indexMu.Unlock()
}

func (h *Hub) isCascadePurged(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	h.indexMu.RLock()
	purged := h.purgedCascades[cid]
	h.indexMu.RUnlock()
	return purged
}

func (h *Hub) lookupCascadeNodes(cascadeID string) []string {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil
	}
	h.indexMu.RLock()
	owners, stale := h.collectOwnersFromSetLocked(h.cascadeIndex[cid])
	h.indexMu.RUnlock()
	if len(stale) > 0 {
		h.purgeStaleNodeIDs(stale)
	}
	return owners
}

func (h *Hub) lookupCascadeNode(cascadeID string) (string, bool) {
	owners := h.lookupCascadeNodes(cascadeID)
	if len(owners) == 1 {
		return owners[0], true
	}
	return "", false
}

func (h *Hub) indexWorkspace(rawURI, nodeID string) {
	h.indexWorkspaceObserved(rawURI, nodeID)
}

func (h *Hub) indexWorkspaceObserved(rawURI, nodeID string) {
	norm := normalizeWorkspaceKey(rawURI)
	nid := strings.TrimSpace(nodeID)
	if norm == "" || nid == "" {
		return
	}
	h.indexMu.Lock()
	set := h.workspaceIndex[norm]
	if set == nil {
		set = make(map[string]bool)
		h.workspaceIndex[norm] = set
	}
	set[nid] = true
	h.indexMu.Unlock()
}

func (h *Hub) lookupWorkspaceNodes(rawURI string) []string {
	norm := normalizeWorkspaceKey(rawURI)
	if norm == "" {
		return nil
	}
	h.indexMu.RLock()
	if set, ok := h.workspaceIndex[norm]; ok && len(set) > 0 {
		owners, stale := h.collectOwnersFromSetLocked(set)
		h.indexMu.RUnlock()
		if len(stale) > 0 {
			h.purgeStaleNodeIDs(stale)
		}
		return owners
	}
	var bestSet map[string]bool
	bestLen := 0
	for root, set := range h.workspaceIndex {
		if len(root) < 4 || len(set) == 0 {
			continue
		}
		if norm == root || strings.HasPrefix(norm, root+"/") {
			if len(root) > bestLen {
				bestLen = len(root)
				bestSet = set
			}
		}
	}
	owners, stale := h.collectOwnersFromSetLocked(bestSet)
	h.indexMu.RUnlock()
	if len(stale) > 0 {
		h.purgeStaleNodeIDs(stale)
	}
	return owners
}

func (h *Hub) lookupUniqueWorkspaceNode(rawURI string) (string, bool) {
	owners := h.lookupWorkspaceNodes(rawURI)
	if len(owners) == 1 {
		return owners[0], true
	}
	return "", false
}

func (h *Hub) indexProjectID(projectID, nodeID string) bool {
	pid := strings.TrimSpace(projectID)
	nid := strings.TrimSpace(nodeID)
	if pid == "" || nid == "" {
		return false
	}
	h.indexMu.Lock()
	set := h.projectIDIndex[pid]
	if set == nil {
		set = make(map[string]bool)
		h.projectIDIndex[pid] = set
	}
	set[nid] = true
	h.indexMu.Unlock()
	return true
}

func (h *Hub) lookupProjectIDNodes(projectID string) []string {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil
	}
	h.indexMu.RLock()
	owners, stale := h.collectOwnersFromSetLocked(h.projectIDIndex[pid])
	h.indexMu.RUnlock()
	if len(stale) > 0 {
		h.purgeStaleNodeIDs(stale)
	}
	return owners
}

func (h *Hub) lookupProjectIDNode(projectID string) (string, bool) {
	owners := h.lookupProjectIDNodes(projectID)
	if len(owners) == 1 {
		return owners[0], true
	}
	return "", false
}

func (h *Hub) indexTask(key, nodeID string) bool {
	key = strings.TrimSpace(key)
	nid := strings.TrimSpace(nodeID)
	if key == "" || nid == "" {
		return false
	}
	h.indexMu.Lock()
	if existing, ok := h.taskIndex[key]; ok && existing != nid && h.isOwnerNodeActive(existing) {
		h.indexMu.Unlock()
		slog.Warn("[Hub] Blocked task routing overwrite by non-owner node",
			"task_key", key, "existing_owner", existing, "claimed_by", nid)
		return false
	}
	h.taskIndex[key] = nid
	h.indexMu.Unlock()
	return true
}

func (h *Hub) lookupTaskNode(key string) (string, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", false
	}
	h.indexMu.RLock()
	nid, ok := h.taskIndex[key]
	h.indexMu.RUnlock()
	if !ok || nid == "" {
		return "", false
	}
	if !h.isOwnerNodeRegistered(nid) {
		h.purgeNodeIndices(nid)
		return "", false
	}
	return nid, true
}

func (h *Hub) isMultiNode() bool {
	if h.opts.Headless {
		return true
	}
	for _, n := range h.store.ListNodes() {
		if n.Enabled {
			return true
		}
	}
	return false
}

func (h *Hub) localNodeDisplayName() string {
	name := strings.TrimSpace(h.hubName)
	if name == "" {
		return "Local"
	}
	return name
}

func activeFilterMatches(f, nodeID, nodeName string) bool {
	if f == "" {
		return true
	}
	return strings.EqualFold(f, nodeID) || strings.EqualFold(f, nodeName)
}

func (h *Hub) enabledRemoteNodes() []NodeConfig {
	all := h.store.ListNodes()
	var out []NodeConfig
	for _, n := range all {
		if !n.Enabled {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (h *Hub) filteredRemoteNodes(r *http.Request) []NodeConfig {
	filter := h.activeFilterForRequest(r)
	all := h.store.ListNodes()
	var out []NodeConfig
	for _, n := range all {
		if !n.Enabled {
			continue
		}
		if !activeFilterMatches(filter, n.ID, n.Name) {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (h *Hub) includeLocalInAggregation(r *http.Request) bool {
	if h.opts.Headless {
		return false
	}
	return activeFilterMatches(h.activeFilterForRequest(r), LocalNodeID, h.localNodeDisplayName())
}

// pickDefaultRemoteOrLocal chooses the target node when no explicit cascade/workspace matches.
// Returns (node, true) for a remote node, or (zero, false) to handle locally.
func (h *Hub) pickDefaultTarget(r *http.Request) (NodeConfig, bool) {
	// If single-node filter points to a specific remote node, prefer it.
	if f := h.activeFilterForRequest(r); f != "" && !strings.EqualFold(f, LocalNodeID) && !strings.EqualFold(f, h.localNodeDisplayName()) {
		if n, ok := h.store.GetNodeByID(f); ok && n.Enabled {
			return n, true
		}
	}
	// Non-headless with healthy local LS -> handle locally.
	if !h.opts.Headless && h.localLSHealthy() {
		return NodeConfig{}, false
	}
	// Headless or local LS down -> pick first online healthy remote node (or first online node).
	nodes := h.filteredRemoteNodes(r)
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, n := range nodes {
		if st, ok := h.nodeStates[n.ID]; ok && st.Online && st.LSHealthy {
			return n, true
		}
	}
	for _, n := range nodes {
		if st, ok := h.nodeStates[n.ID]; ok && st.Online {
			return n, true
		}
	}
	if h.opts.Headless && len(nodes) > 0 {
		return nodes[0], true
	}
	return NodeConfig{}, false
}

// WrapHandler wraps the gateway's inner HTTP handler (mounted after AuthMiddleware and inside E2EE).
// Requests with X-Mgy-Hub-Forwarded: 1 bypass Hub logic to prevent forwarding loops.
func (h *Hub) WrapHandler(local http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// Defense in depth: subordinate node identities ("hub-node:*") are strictly restricted
		// to POST /api/v1/hub/internal/event even if a caller sets X-Mgy-Hub-Forwarded.
		if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil && strings.HasPrefix(dev.DeviceID, "hub-node:") {
			if r.Method != http.MethodPost || path != "/api/v1/hub/internal/event" {
				writeJSONError(w, http.StatusForbidden, "forbidden: hub node token is restricted to /api/v1/hub/internal/event")
				return
			}
			h.handleInternalNodeEvent(w, r, local)
			return
		}

		// Strict loop prevention: requests forwarded from a Hub are served strictly locally.
		if r.Header.Get(HeaderHubForwarded) == "1" {
			local.ServeHTTP(w, r)
			return
		}

		// 1. Hub cluster management & internal node-to-hub endpoints
		switch {
		case path == "/api/v1/hub/register":
			h.handleNodeRegister(w, r)
			return
		case path == "/api/v1/hub/internal/event":
			h.handleInternalNodeEvent(w, r, local)
			return
		case path == "/gateway/hub/status":
			h.handleHubStatus(w, r)
			return
		case path == "/gateway/hub/nodes" || strings.HasPrefix(path, "/gateway/hub/nodes/"):
			h.handleHubNodes(w, r)
			return
		case path == "/gateway/hub/filter":
			h.handleHubFilter(w, r)
			return
		case path == "/gateway/hub/pair/start":
			h.handleHubPairStart(w, r)
			return
		case path == "/gateway/hub/pair/confirm":
			h.handleHubPairConfirm(w, r)
			return
		case strings.HasPrefix(path, "/gateway/self/"):
			local.ServeHTTP(w, r)
			return
		case path == "/gateway/drafts":
			local.ServeHTTP(w, r)
			return
		case path == "/gateway/desktop-bundle.js":
			local.ServeHTTP(w, r)
			return
		case strings.HasPrefix(path, "/api/v1/attachments/") && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			h.handleHubAttachmentRead(w, r, local)
			return
		case path == "/gateway/diagnostics/logs":
			h.handleHubDiagnosticsLogs(w, r, local)
			return
		}

		// 2. Readiness probe: ready if local LS is healthy OR any remote node is healthy.
		if path == "/readyz" && r.Method == http.MethodGet {
			if h.HasAnyHealthyNode() {
				writeJSON(w, http.StatusOK, map[string]any{
					"status":   "ready",
					"mode":     "hub",
					"headless": h.opts.Headless,
					"os":       runtime.GOOS,
					"platform": runtime.GOOS,
				})
				return
			}
			local.ServeHTTP(w, r)
			return
		}

		// 3. Unified Hub WebSocket event stream (/gateway/events)
		if path == "/gateway/events" {
			h.HandleEvents(w, r)
			return
		}

		// 4. Aggregated /gateway/status
		if path == "/gateway/status" && r.Method == http.MethodGet {
			h.handleAggregatedStatus(w, r, local)
			return
		}

		// 5. Aggregated GetAllCascadeTrajectories
		if isRPCMethod(path, "GetAllCascadeTrajectories") && r.Method == http.MethodPost {
			h.handleAggregatedTrajectories(w, r, local)
			return
		}

		// 6. Phase 2: Projects aggregation (GET /gateway/projects & ReadProjects)
		if path == "/gateway/projects" && r.Method == http.MethodGet {
			h.handleAggregatedProjects(w, r, local)
			return
		}
		if isRPCMethod(path, "ReadProjects") && r.Method == http.MethodPost {
			h.handleAggregatedReadProjects(w, r, local)
			return
		}

		// 7. Phase 2: SearchConversations fan-out & merge
		if isRPCMethod(path, "SearchConversations") && r.Method == http.MethodPost {
			h.handleAggregatedSearch(w, r, local)
			return
		}

		// 8. Phase 2: Global background tasks aggregation & task log/stop routing
		if path == "/gateway/tasks/background" {
			h.handleAggregatedBackgroundTasks(w, r, local)
			return
		}
		if path == "/gateway/tasks/background/log" && r.Method == http.MethodPost {
			h.handleBackgroundTaskLogRoute(w, r, local)
			return
		}

		// 9. Phase 2: Permission preset & AI Assist prefs broadcast
		if path == "/gateway/permissions" {
			h.handleHubPermissions(w, r, local)
			return
		}
		if path == "/gateway/ai-assist/prefs" {
			h.handleHubAIAssistPrefs(w, r, local)
			return
		}
		if path == "/gateway/ai-assist/models" {
			h.handleHubAIAssistModels(w, r, local)
			return
		}
		if path == "/gateway/ai-assist/logs" || path == "/gateway/ai-assist/activity-summary" {
			if local != nil {
				local.ServeHTTP(w, r)
			} else {
				writeJSONError(w, http.StatusServiceUnavailable, "local proxy unavailable")
			}
			return
		}
		if path == "/gateway/slash-commands" {
			h.handleHubSlashCommands(w, r, local)
			return
		}

		// 10. Phase 2: Attachments upload (Hub inbox staging + direct routing if cascadeId/node known)
		if path == "/api/v1/attachments" && r.Method == http.MethodPost {
			h.handleHubAttachmentUpload(w, r, local)
			return
		}

		// 11. Phase 2: Cross-node file & artifact reading
		if path == "/api/v1/files/content" ||
			path == "/api/v1/files/raw" ||
			path == "/api/v1/files/wechat-chat" ||
			path == "/api/v1/files/zip-entry" ||
			strings.HasPrefix(path, "/static/artifacts/") {
			h.handleCrossNodeFile(w, r, local)
			return
		}

		// 11b. Directory browsing & mkdir strictly routed to target node (never leak local dirs for remote node)
		if strings.HasPrefix(path, "/gateway/fs/") {
			h.handleHubFSRoute(w, r, local)
			return
		}

		// 12. Phase 2: New conversation & workspace-targeted creation / mutation routes
		if path == "/gateway/cascade/new" ||
			isRPCMethod(path, "StartCascade") ||
			strings.HasPrefix(path, "/gateway/worktree/") ||
			strings.HasPrefix(path, "/gateway/projects/") ||
			path == "/gateway/conversations/move-project" ||
			strings.HasPrefix(path, "/gateway/git/") ||
			path == "/gateway/search/code" ||
			path == "/gateway/search/files" {
			h.handleWorkspaceOrCreationRoute(w, r, local)
			return
		}

		// 12b. Codex (ChatGPT) multi-node aggregation, WS bridge, and node-ownership routing
		if path == "/gateway/codex" || strings.HasPrefix(path, "/gateway/codex/") {
			h.handleCodexHubRoute(w, r, local)
			return
		}

		// 13. Cascade-scoped WebSockets & HTTP/ConnectRPC routes
		if isHubRoutablePath(path) {
			h.handleCascadeRoutedRequest(w, r, local)
			return
		}

		// All other routes (auth, E2EE, push-token registration, static web UI, healthz, version) stay on Hub!
		local.ServeHTTP(w, r)
	})
}

func isRPCMethod(path, method string) bool {
	return strings.HasSuffix(path, "/"+method)
}

func isHubRoutablePath(path string) bool {
	if strings.HasPrefix(path, "/gateway/") ||
		strings.HasPrefix(path, "/exa.language_server_pb.") ||
		strings.HasPrefix(path, "/exa.browser_viewer_pb.") ||
		strings.HasPrefix(path, "/exa.remoting.") ||
		strings.HasPrefix(path, "/product.v1.") ||
		path == "/connect-websocket" ||
		strings.HasPrefix(path, "/voice/") {
		return true
	}
	if strings.HasPrefix(path, "/api/exa.") || strings.HasPrefix(path, "/api/product.") {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/cockpit/") {
		return true
	}
	return false
}

// handleHubDiagnosticsLogs keeps /gateway/diagnostics/logs pinned to the local Hub gateway by
// default (including in headless mode or when the local LS is unhealthy) so field-log export
// captures Hub/relay/E2EE diagnostics rather than an arbitrary remote node. Callers may still
// explicitly target a remote node via ?node=<id> (or ?mgy_node=<id>).
func (h *Hub) handleHubDiagnosticsLogs(w http.ResponseWriter, r *http.Request, local http.Handler) {
	targetNodeID := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam))
	if targetNodeID != "" && !strings.EqualFold(targetNodeID, LocalNodeID) {
		node, ok := h.store.GetNodeByID(targetNodeID)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
			return
		}
		h.forwardHTTPToNode(w, r, node, "", nil, nil, nil)
		return
	}
	local.ServeHTTP(w, r)
}

// handleHubAttachmentRead routes GET/HEAD /api/v1/attachments/<id> to an explicitly specified
// remote node (?node=<id> / ?mgy_node=<id>), a known cascade/replicated owner node, or probes
// local + active remote nodes when unscoped.
func (h *Hub) handleHubAttachmentRead(w http.ResponseWriter, r *http.Request, local http.Handler) {
	q := r.URL.Query()
	explicitTargets, queryModified, _, explicitErr := h.collectAndStripExplicitTargets(r, q, nil)
	if explicitErr != "" {
		writeJSONError(w, http.StatusBadRequest, explicitErr)
		return
	}
	if len(explicitTargets) > 1 {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("conflicting explicit target nodes: %s", strings.Join(explicitTargets, ", ")))
		return
	}

	var overrideQuery *string
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}

	attID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/attachments/"), "/")
	if idx := strings.IndexByte(attID, '/'); idx >= 0 {
		attID = attID[:idx]
	}

	targetNodeID := ""
	if len(explicitTargets) == 1 {
		targetNodeID = explicitTargets[0]
	} else {
		if cid := extractCascadeIDFromQuery(q); cid != "" {
			if nid, ok := h.lookupCascadeNode(cid); ok {
				targetNodeID = nid
			}
		}
		if targetNodeID == "" && attID != "" {
			h.indexMu.RLock()
			if entry := h.attachments[attID]; entry != nil && entry.local.Path == "" && len(entry.replicated) == 1 {
				for nid := range entry.replicated {
					targetNodeID = nid
				}
			}
			h.indexMu.RUnlock()
		}
	}

	if targetNodeID != "" {
		node, useRemote, errStatus, errMsg := h.resolveExplicitTargetNode(targetNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		if useRemote {
			overridePath := ""
			if attID != "" {
				if _, rep, ok := h.lookupAttachmentState(attID, node.ID); ok && rep.ID != "" && rep.ID != attID {
					overridePath = "/api/v1/attachments/" + url.PathEscape(rep.ID)
				}
			}
			h.forwardHTTPToNode(w, r, node, overridePath, overrideQuery, nil, nil)
			return
		}
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	if !h.opts.Headless && local != nil && attID != "" {
		if _, ok := proxy.FindAttachmentByID(attID); ok {
			local.ServeHTTP(w, r)
			return
		}
	}

	remoteNodes := h.filteredRemoteNodes(r)
	if len(remoteNodes) == 0 {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	probeCtx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
	defer cancel()

	hitCh := make(chan NodeConfig, len(remoteNodes))
	var wg sync.WaitGroup
	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			code, _, _, err := h.doNodeRequest(probeCtx, h.listClient, node, http.MethodHead, r.URL.Path, r.URL.RawQuery, nil, "")
			if err == nil && (code == http.StatusOK || code == http.StatusPartialContent) {
				select {
				case hitCh <- node:
					cancel()
				default:
				}
			}
		}(n)
	}
	go func() {
		wg.Wait()
		close(hitCh)
	}()

	if hitNode, ok := <-hitCh; ok {
		h.forwardHTTPToNode(w, r, hitNode, "", overrideQuery, nil, nil)
		return
	}

	if !h.opts.Headless && local != nil {
		local.ServeHTTP(w, r)
		return
	}
	writeJSONError(w, http.StatusNotFound, "attachment not found on any online node")
}

// =========================================================================
// Hub Cluster Status & Management Endpoints
// =========================================================================

// BuildStatusResponse builds the full HubStatusResponse snapshot.
func (h *Hub) BuildStatusResponse(includeSecrets bool) HubStatusResponse {
	return h.buildStatusResponse(includeSecrets, h.store.ActiveFilter())
}

func (h *Hub) buildStatusResponse(includeSecrets bool, filter string) HubStatusResponse {
	localHealthy := h.localLSHealthy()
	nodes := h.store.ListNodes()
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })

	h.stateMu.RLock()
	states := make([]NodeStatus, 0, len(nodes)+1)
	onlineCount := 0
	if !h.opts.Headless {
		localStatus := NodeStatus{
			ID:        LocalNodeID,
			Name:      h.localNodeDisplayName(),
			OS:        runtime.GOOS,
			Local:     true,
			Enabled:   true,
			Online:    true,
			LSHealthy: localHealthy,
			LastSeen:  time.Now(),
		}
		states = append(states, localStatus)
		onlineCount++
	}
	for _, n := range nodes {
		st, ok := h.nodeStates[n.ID]
		if !ok {
			st = NodeStatus{
				ID:      n.ID,
				Name:    n.Name,
				BaseURL: n.BaseURL,
				OS:      n.OS,
				Version: n.Version,
				Static:  n.Static,
				Enabled: n.Enabled,
			}
		} else {
			st.Name = n.Name
			st.BaseURL = n.BaseURL
			st.Static = n.Static
			st.Enabled = n.Enabled
		}
		if st.Online {
			onlineCount++
		}
		states = append(states, st)
	}
	h.stateMu.RUnlock()

	disc := h.DiscoverableNodes()

	if filter == "" {
		filter = "all"
	}

	resp := HubStatusResponse{
		Mode:            "hub",
		Headless:        h.opts.Headless,
		HubID:           h.hubID,
		HubName:         h.hubName,
		ActiveFilter:    filter,
		SecretSet:       h.store.Secret() != "",
		LocalOnline:     !h.opts.Headless,
		LocalLSHealthy:  localHealthy,
		OnlineNodeCount: onlineCount,
		TotalNodeCount:  len(states),
		Nodes:           states,
		Discovered:      disc,
		Timestamp:       time.Now(),
	}
	if includeSecrets {
		resp.JoinCode = h.store.JoinCode()
	}
	return resp
}

func (h *Hub) handleHubStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if r.URL.Query().Get("scan") == "1" {
		h.ScanLAN(r.Context(), 1200*time.Millisecond)
	}
	if r.URL.Query().Get("probe") == "1" {
		h.ProbeAllNodes(r.Context())
	}
	writeJSON(w, http.StatusOK, h.buildStatusResponse(isLocalAdminCaller(r), h.activeFilterForRequest(r)))
}

func (h *Hub) handleHubNodes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("scan") == "1" {
			h.ScanLAN(r.Context(), 1200*time.Millisecond)
		}
		if r.URL.Query().Get("probe") == "1" {
			h.ProbeAllNodes(r.Context())
		}
		writeJSON(w, http.StatusOK, h.buildStatusResponse(isLocalAdminCaller(r), h.activeFilterForRequest(r)))
		return

	case http.MethodPost:
		if !isLocalAdminCaller(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: local admin required")
			return
		}
		var req struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			BaseURL string `json:"base_url"`
			URL     string `json:"url"`
			Token   string `json:"token"`
			Enabled *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		baseURL := strings.TrimSpace(req.BaseURL)
		if baseURL == "" {
			baseURL = strings.TrimSpace(req.URL)
		}
		// Allow approving a LAN-discovered node by ID without retyping URL.
		if baseURL == "" && req.ID != "" {
			h.discMu.RLock()
			if d, ok := h.discovered[req.ID]; ok {
				baseURL = d.BaseURL
				if req.Name == "" {
					req.Name = d.Name
				}
			}
			h.discMu.RUnlock()
		}
		if err := validateLANTargetURL(NormalizeBaseURL(baseURL)); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		cfg, err := h.store.UpsertNode(NodeConfig{
			ID:      req.ID,
			Name:    req.Name,
			BaseURL: baseURL,
			Token:   strings.TrimSpace(req.Token),
			Static:  true,
			Enabled: enabled,
		})
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		h.probeNodeAndRefresh(cfg)
		respNode := cfg
		respNode.Token = ""
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"node":   respNode,
		})
		return

	case http.MethodDelete:
		if !isLocalAdminCaller(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: local admin required")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/gateway/hub/nodes/")
		id = strings.TrimSpace(id)
		if id == "" {
			id = strings.TrimSpace(r.URL.Query().Get("id"))
		}
		if id == "" {
			writeJSONError(w, http.StatusBadRequest, "node id is required")
			return
		}
		node, ok := h.store.GetNode(id)
		if !ok {
			writeJSONError(w, http.StatusNotFound, "node not found")
			return
		}
		canonicalID := node.ID
		if !h.store.RemoveNode(canonicalID) {
			writeJSONError(w, http.StatusNotFound, "node not found")
			return
		}
		h.stopRemoteEventWatcher(canonicalID)
		h.stateMu.Lock()
		delete(h.nodeStates, canonicalID)
		h.stateMu.Unlock()
		h.purgeNodeIndices(canonicalID)
		h.BumpEvents()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "removed": canonicalID})
		return

	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Hub) handleHubFilter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		f := h.activeFilterForRequest(r)
		if f == "" {
			f = "all"
		}
		writeJSON(w, http.StatusOK, map[string]string{"active_filter": f})
	case http.MethodPost:
		var req struct {
			NodeID string `json:"node_id"`
			Filter string `json:"filter"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		target := strings.TrimSpace(req.NodeID)
		if target == "" {
			target = strings.TrimSpace(req.Filter)
		}
		// Resolve by node name or ID (if not all/local)
		if target != "" && !strings.EqualFold(target, "all") && !strings.EqualFold(target, LocalNodeID) && !strings.EqualFold(target, h.localNodeDisplayName()) {
			if n, ok := h.store.GetNode(target); ok {
				target = n.ID
			} else {
				writeJSONError(w, http.StatusNotFound, fmt.Sprintf("unknown node: %s", target))
				return
			}
		} else if strings.EqualFold(target, h.localNodeDisplayName()) {
			target = LocalNodeID
		}
		saved, err := h.setActiveFilterForRequest(r, target)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "could not save node selection")
			return
		}
		if saved == "" {
			saved = "all"
		}
		h.BumpEvents()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "active_filter": saved})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleNodeRegister handles POST /api/v1/hub/register from LAN mgy nodes.
// Protected by constant-time cluster secret or interactive join code verification.
func (h *Hub) handleNodeRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isDirectLANOrLoopback(r) {
		writeJSONError(w, http.StatusForbidden, "forbidden: hub node registration is restricted to direct LAN callers")
		return
	}
	if h.registerRL != nil && !h.registerRL.Allow("hub_reg:"+auth.ExtractClientIP(r), 20, time.Minute) {
		writeJSONError(w, http.StatusTooManyRequests, "too many registration attempts")
		return
	}
	var req RegisterNodeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json")
		return
	}

	baseURL := NormalizeBaseURL(req.BaseURL)
	if baseURL == "" {
		if req.Port <= 0 || req.Port > 65535 {
			writeJSONError(w, http.StatusBadRequest, "base_url or valid port is required")
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host == "" {
			host = r.RemoteAddr
		}
		if host == "::1" {
			host = "127.0.0.1"
		}
		baseURL = fmt.Sprintf("http://%s:%d", host, req.Port)
	}
	if err := validateLANTargetURL(baseURL); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	nodeID := SanitizeNodeID(req.NodeID)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = nodeID
	}
	if nodeID == "" || strings.EqualFold(nodeID, LocalNodeID) {
		nodeID = SanitizeNodeID(name)
	}
	if nodeID == "" || strings.EqualFold(nodeID, LocalNodeID) {
		nodeID = "node-" + randomHex(4)
	}

	cfg, statusCode, err := h.store.RegisterNode(req.Secret, req.JoinCode, req.NodeToken, NodeConfig{
		ID:             nodeID,
		Name:           name,
		BaseURL:        baseURL,
		OS:             strings.TrimSpace(req.OS),
		Version:        strings.TrimSpace(req.Version),
		EnabledEngines: req.EnabledEngines,
		Static:         false,
		Enabled:        true,
	})
	if err != nil {
		if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
			slog.Warn("[Hub] Rejected node registration attempt", "remote", r.RemoteAddr, "node_id", nodeID, "name", req.Name, "status", statusCode, "err", err)
		}
		writeJSONError(w, statusCode, err.Error())
		return
	}

	slog.Info("[Hub] Registered LAN node", "node_id", cfg.ID, "name", cfg.Name, "url", cfg.BaseURL)
	go h.probeNodeAndRefresh(cfg)

	writeJSON(w, http.StatusOK, RegisterNodeResponse{
		Status:    "ok",
		HubID:     h.hubID,
		HubName:   h.hubName,
		NodeID:    cfg.ID,
		NodeName:  cfg.Name,
		NodeToken: cfg.Token,
	})
}

// handleInternalNodeEvent handles POST /api/v1/hub/internal/event pushed by registered remote nodes.
func (h *Hub) handleInternalNodeEvent(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := strings.TrimSpace(r.Header.Get(HeaderHubToken))
	if token == "" {
		if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
			token = strings.TrimSpace(authHdr[7:])
		}
	}
	node, ok := h.store.ValidateNodeToken(token)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized node token")
		return
	}

	var ev NodeEventPayload
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&ev); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event json")
		return
	}

	if evNodeID := strings.TrimSpace(ev.NodeID); evNodeID != "" && !strings.EqualFold(evNodeID, node.ID) {
		slog.Warn("[Hub] Rejected internal node event with mismatched node_id",
			"token_node_id", node.ID, "payload_node_id", evNodeID)
		writeJSONError(w, http.StatusForbidden, "forbidden: event node_id does not match authenticated node token")
		return
	}

	// Guard cascade routing ownership before indexing or dispatching notifications.
	// If another active node owns any cascade referenced by this event, verify ownership
	// with the current owner and reject unauthorized takeover with 409 Conflict.
	claimEventCascade := func(rawCID string) bool {
		cid := strings.TrimSpace(rawCID)
		if cid == "" {
			return true
		}
		if strings.HasPrefix(cid, "cx_") {
			return h.indexCascade(cid, node.ID)
		}
		if existingOwner, hasOwner := h.lookupCascadeNode(cid); hasOwner && existingOwner != node.ID && h.isOwnerNodeActive(existingOwner) {
			if h.verifyCascadeStillOwnedBy(r.Context(), cid, existingOwner, local) {
				slog.Warn("[Hub] Rejected conflicting internal node event for cascade owned by another node",
					"cascade_id", cid, "existing_owner", existingOwner, "claimed_by", node.ID, "event_type", ev.Type)
				return false
			}
			h.reassignCascade(cid, node.ID)
			return true
		}
		return h.indexCascade(cid, node.ID)
	}
	if !claimEventCascade(ev.CascadeID) {
		writeJSONError(w, http.StatusConflict, "conflict: cascade is owned by another node")
		return
	}
	if ev.Details != nil && strings.TrimSpace(ev.Details.CascadeID) != "" && strings.TrimSpace(ev.Details.CascadeID) != strings.TrimSpace(ev.CascadeID) {
		if !claimEventCascade(ev.Details.CascadeID) {
			writeJSONError(w, http.StatusConflict, "conflict: cascade is owned by another node")
			return
		}
	}

	nodeName := node.Name
	if strings.TrimSpace(ev.NodeName) != "" && nodeName == "" {
		nodeName = strings.TrimSpace(ev.NodeName)
	}

	switch ev.Type {
	case "list_changed":
		h.BumpEvents()

	case "push":
		h.BumpEvents()
		prefix := "[" + nodeName + "] "
		title := ev.Title
		body := ev.Body
		if !ev.Silent && nodeName != "" && !strings.HasPrefix(body, prefix) && !strings.HasPrefix(title, prefix) {
			if body != "" {
				body = prefix + body
			} else if title != "" {
				title = prefix + title
			}
		}
		alertKind := hubAlertKindFromCategory(ev.Category)
		if !ev.Silent && alertKind != "" {
			h.emitAlertFromOrigin(alertOriginPush, node.ID, alertKind, ev.CascadeID, ev.EventID, title, body, "", "", "", 0)
		}
		if h.opts.Notifier != nil {
			var localizeFn func(lang string) (string, string)
			if len(ev.Localized) > 0 {
				locCopy := make(map[string][2]string, len(ev.Localized))
				for k, v := range ev.Localized {
					lt, lb := v[0], v[1]
					if !ev.Silent && nodeName != "" && !strings.HasPrefix(lb, prefix) && !strings.HasPrefix(lt, prefix) {
						lb = prefix + lb
					}
					locCopy[k] = [2]string{lt, lb}
				}
				localizeFn = func(lang string) (string, string) {
					resolved := i18n.ResolveLang(lang)
					if pair, ok := locCopy[resolved]; ok {
						return pair[0], pair[1]
					}
					if pair, ok := locCopy[i18n.LangEn]; ok {
						return pair[0], pair[1]
					}
					return title, body
				}
			}
			payload := notifier.PushPayload{
				Title:        title,
				Body:         body,
				URL:          ev.URL,
				Level:        ev.Level,
				Sound:        ev.Sound,
				Category:     ev.Category,
				CascadeID:    ev.CascadeID,
				EventID:      ev.EventID,
				SourceNodeID: node.ID,
				GatewayID:    h.alertGatewayID(),
				Silent:       ev.Silent,
				Action:       ev.Action,
				Localize:     localizeFn,
			}
			if !ev.Silent && alertKind != "" && h.opts.Notifier.IsEnabled() && !h.opts.Notifier.HasWebAlertEventSink() {
				creditTitle, creditBody := title, body
				if h.opts.Notifier.Redacted() {
					creditTitle, creditBody = notifier.RedactedForwardedText(ev.Category, "")
				}
				h.registerForwardedLocalEchoCredit(alertKind, ev.CascadeID, creditTitle, creditBody)
			}
			// Acknowledge only after delivery. The node may replay the same
			// business event and only incomplete targets will be retried.
			if err := h.opts.Notifier.DispatchForwardedPush(r.Context(), payload); err != nil {
				slog.Warn("[Hub] Failed to dispatch forwarded push from node", "node", node.ID, "err", err)
				writeJSONError(w, http.StatusBadGateway, "notification delivery failed")
				return
			}
		}

	case "live_activity":
		if ev.Details != nil {
			if ev.Details.CascadeID != "" {
				h.indexCascade(ev.Details.CascadeID, node.ID)
			}
			if h.opts.Notifier != nil && h.opts.Notifier.LiveActivity() != nil {
				d := *ev.Details
				prefix := "[" + nodeName + "] "
				if nodeName != "" && d.Title != "" && !strings.HasPrefix(d.Title, prefix) {
					d.Title = prefix + d.Title
				}
				h.opts.Notifier.LiveActivity().EnqueueLatest(&d)
			}
		}

	case "live_activity_end":
		if h.opts.Notifier != nil && h.opts.Notifier.LiveActivity() != nil && ev.CascadeID != "" {
			title := ev.Title
			prefix := "[" + nodeName + "] "
			if nodeName != "" && title != "" && !strings.HasPrefix(title, prefix) {
				title = prefix + title
			}
			go h.opts.Notifier.LiveActivity().EndSession(context.Background(), ev.CascadeID, title, ev.EndState, ev.TotalSteps)
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// =========================================================================
// Phase 1 Core Aggregation: /gateway/status & GetAllCascadeTrajectories
// =========================================================================

func (h *Hub) handleAggregatedStatus(w http.ResponseWriter, r *http.Request, local http.Handler) {
	wantSummary := r.URL.Query().Get("summary") == "1" || strings.EqualFold(r.URL.Query().Get("summary"), "true")

	var localStatus proxy.GatewayStatus
	hasLocal := false
	if h.includeLocalInAggregation(r) {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, nil))
		if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &localStatus) == nil {
			hasLocal = true
		}
	}

	remoteNodes := h.filteredRemoteNodes(r)
	type remoteRes struct {
		node   NodeConfig
		status *proxy.GatewayStatus
		ok     bool
	}
	results := make([]remoteRes, len(remoteNodes))
	if len(remoteNodes) > 0 {
		var wg sync.WaitGroup
		for i, n := range remoteNodes {
			wg.Add(1)
			go func(idx int, node NodeConfig) {
				defer wg.Done()
				// Fast path: reuse recent probe if !wantSummary and seen within 3s.
				if !wantSummary {
					h.stateMu.RLock()
					st, ok := h.nodeStates[node.ID]
					h.stateMu.RUnlock()
					if ok && st.Online && st.configRevision == node.ConfigRevision && time.Since(st.statusAt) < 3*time.Second {
						statusStr := "disconnected"
						if st.LSHealthy {
							statusStr = "connected"
						}
						results[idx] = remoteRes{
							node: node,
							ok:   true,
							status: &proxy.GatewayStatus{
								Status:  statusStr,
								Summary: st.Summary,
								Engines: st.engines,
							},
						}
						return
					}
				}
				ctx, cancel := context.WithTimeout(r.Context(), h.probeTimeout)
				defer cancel()
				q := ""
				if wantSummary {
					q = "summary=1"
				}
				code, _, body, err := h.doNodeRequest(ctx, h.probeClient, node, http.MethodGet, "/gateway/status", q, nil, "")
				if err != nil || code != http.StatusOK {
					return
				}
				var gs proxy.GatewayStatus
				st := NodeStatus{OS: node.OS, Version: node.Version, Static: node.Static}
				if json.Unmarshal(body, &gs) == nil && h.applyStatusSnapshot(node, &st, &gs) {
					if current, _, applied := h.publishNodeStatus(st); applied {
						results[idx] = remoteRes{node: current, status: &gs, ok: true}
					}
				}
			}(i, n)
		}
		wg.Wait()
	}

	out := localStatus
	if !hasLocal {
		out = proxy.GatewayStatus{
			Status:      "disconnected",
			OS:          runtime.GOOS,
			Platform:    runtime.GOOS,
			GatewayID:   h.hubID,
			GatewayName: h.hubName,
			Timestamp:   time.Now(),
		}
		if h.opts.Proxy != nil {
			if gwID, gwName := h.opts.Proxy.GatewayIdentity(); gwID != "" {
				out.GatewayID = gwID
				if gwName != "" {
					out.GatewayName = gwName
				}
			}
		}
	}

	anyConnected := hasLocal && strings.EqualFold(out.Status, "connected")
	aggSummary := &proxy.GatewaySummary{}
	hasSummary := false
	if hasLocal && out.Summary != nil {
		aggSummary.RunningCount += out.Summary.RunningCount
		aggSummary.ActionCount += out.Summary.ActionCount
		aggSummary.UnreadCount += out.Summary.UnreadCount
		aggSummary.TotalActive += out.Summary.TotalActive
		hasSummary = true
	}

	var aggEngines *proxy.GatewayEnginesStatus
	if out.Engines != nil {
		cp := *out.Engines
		cp.EnabledEngines = append([]string(nil), out.Engines.EnabledEngines...)
		aggEngines = &cp
	}
	ensureAggEngines := func() *proxy.GatewayEnginesStatus {
		if aggEngines == nil {
			aggEngines = &proxy.GatewayEnginesStatus{DefaultEngine: auth.EngineAntigravity}
		}
		return aggEngines
	}
	for i, n := range remoteNodes {
		if results[i].ok {
			n = results[i].node
		}
		if nodeExplicitlyDeclaresEngine(n, auth.EngineChatGPT) {
			es := ensureAggEngines()
			es.ChatGPT.Enabled = true
		}
		if len(n.EnabledEngines) == 0 || nodeExplicitlyDeclaresEngine(n, auth.EngineAntigravity) {
			es := ensureAggEngines()
			es.Antigravity.Enabled = true
		}
	}

	for _, res := range results {
		if !res.ok || res.status == nil {
			continue
		}
		if strings.EqualFold(res.status.Status, "connected") {
			anyConnected = true
		}
		if res.status.Summary != nil {
			aggSummary.RunningCount += res.status.Summary.RunningCount
			aggSummary.ActionCount += res.status.Summary.ActionCount
			aggSummary.UnreadCount += res.status.Summary.UnreadCount
			aggSummary.TotalActive += res.status.Summary.TotalActive
			hasSummary = true
		}
		if res.status.Engines != nil {
			es := ensureAggEngines()
			if res.status.Engines.Antigravity.Enabled {
				es.Antigravity.Enabled = true
			}
			if res.status.Engines.Antigravity.Healthy {
				es.Antigravity.Healthy = true
			}
			es.Antigravity.PendingApprovals += res.status.Engines.Antigravity.PendingApprovals
			es.Antigravity.RunningCount += res.status.Engines.Antigravity.RunningCount
			if res.status.Engines.ChatGPT.Enabled {
				es.ChatGPT.Enabled = true
			}
			if res.status.Engines.ChatGPT.Healthy {
				es.ChatGPT.Healthy = true
				anyConnected = true
			}
			es.ChatGPT.PendingApprovals += res.status.Engines.ChatGPT.PendingApprovals
			es.ChatGPT.RunningCount += res.status.Engines.ChatGPT.RunningCount
			if es.ChatGPT.Version == "" && res.status.Engines.ChatGPT.Version != "" {
				es.ChatGPT.Version = res.status.Engines.ChatGPT.Version
			}
			if es.ChatGPT.TakeoverState == "" && res.status.Engines.ChatGPT.TakeoverState != "" {
				es.ChatGPT.TakeoverState = res.status.Engines.ChatGPT.TakeoverState
			}
		}
		if out.Compat == nil && res.status.Compat != nil {
			out.Compat = res.status.Compat
		}
		if out.Upstream == nil && res.status.Upstream != nil {
			out.Upstream = res.status.Upstream
		}
	}

	if aggEngines != nil {
		enabledList := make([]string, 0, 2)
		if aggEngines.Antigravity.Enabled {
			enabledList = append(enabledList, auth.EngineAntigravity)
		}
		if aggEngines.ChatGPT.Enabled {
			enabledList = append(enabledList, auth.EngineChatGPT)
		}
		aggEngines.EnabledEngines = enabledList
		if !aggEngines.Antigravity.Enabled && aggEngines.ChatGPT.Enabled {
			aggEngines.DefaultEngine = auth.EngineChatGPT
		} else if aggEngines.DefaultEngine == "" {
			aggEngines.DefaultEngine = auth.EngineAntigravity
		}
		out.Engines = aggEngines
	}

	if anyConnected {
		out.Status = "connected"
		out.CanLaunchUpstream = false
		out.LaunchTarget = ""
		out.LaunchState = ""
	} else {
		out.Status = "disconnected"
		if h.opts.Headless {
			out.CanLaunchUpstream = false
			out.LaunchTarget = ""
			out.LaunchState = ""
		}
	}
	if hasSummary || wantSummary {
		out.Summary = aggSummary
	}
	out.Timestamp = time.Now()

	writeJSON(w, http.StatusOK, out)
}

func nodeExplicitlyDeclaresEngine(node NodeConfig, engine string) bool {
	for _, e := range node.EnabledEngines {
		if strings.EqualFold(strings.TrimSpace(e), engine) {
			return true
		}
	}
	return false
}

// HasRemoteChatGPTSupport reports whether the Hub should allow serving the /chatgpt shell
// when local ChatGPTEnabled is false: true whenever any enabled remote node declares chatgpt,
// or when an explicit non-local ?node=<id> parameter is present so /chatgpt surfaces node-unavailable
// errors directly instead of silently redirecting to /desktop.
func (h *Hub) HasRemoteChatGPTSupport(explicitNode string) bool {
	if h == nil {
		return false
	}
	if explicit := strings.TrimSpace(explicitNode); explicit != "" && !strings.EqualFold(explicit, LocalNodeID) {
		return true
	}
	for _, n := range h.store.ListNodes() {
		if n.Enabled && nodeExplicitlyDeclaresEngine(n, auth.EngineChatGPT) {
			return true
		}
	}
	return false
}

// HasRemoteAntigravitySupport reports whether any enabled remote node supports Antigravity.
func (h *Hub) HasRemoteAntigravitySupport() bool {
	if h == nil {
		return false
	}
	for _, n := range h.store.ListNodes() {
		if n.Enabled && (len(n.EnabledEngines) == 0 || nodeExplicitlyDeclaresEngine(n, auth.EngineAntigravity)) {
			return true
		}
	}
	return false
}

func (h *Hub) handleAggregatedTrajectories(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	if len(bytes.TrimSpace(bodyBytes)) == 0 {
		bodyBytes = []byte("{}")
	}

	multiNode := h.isMultiNode()
	remoteNodes := h.filteredRemoteNodes(r)
	includeLocal := h.includeLocalInAggregation(r)

	type trajSourceResult struct {
		nodeID    string
		nodeName  string
		summaries map[string]map[string]any
		ok        bool
	}

	totalSources := len(remoteNodes)
	if includeLocal {
		totalSources++
	}
	results := make([]trajSourceResult, 0, totalSources)
	var failedNodes []string
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Local source
	if includeLocal {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			localReq := cloneLocalRequest(r, bodyBytes)
			// Strip conditional validators so local never returns 304 Not Modified and drops
			// local conversations from the multi-node aggregated response.
			localReq.Header.Del("If-None-Match")
			localReq.Header.Del("If-Modified-Since")
			local.ServeHTTP(rec, localReq)
			if rec.Code != http.StatusOK {
				return
			}
			var env struct {
				TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
			}
			if json.Unmarshal(rec.Body.Bytes(), &env) == nil && env.TrajectorySummaries != nil {
				mu.Lock()
				results = append(results, trajSourceResult{
					nodeID:    LocalNodeID,
					nodeName:  h.localNodeDisplayName(),
					summaries: env.TrajectorySummaries,
					ok:        true,
				})
				mu.Unlock()
			}
		}()
	}

	// Remote nodes (concurrent, bounded LAN timeout so offline/sleeping nodes NEVER block!)
	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
				"", bodyBytes, "application/json",
			)
			if reqErr != nil {
				h.markNodeError(node.ID, reqErr)
				mu.Lock()
				failedNodes = append(failedNodes, node.ID)
				mu.Unlock()
				return
			}
			if code != http.StatusOK {
				mu.Lock()
				failedNodes = append(failedNodes, node.ID)
				mu.Unlock()
				return
			}
			var env struct {
				TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
			}
			if json.Unmarshal(respBody, &env) != nil || env.TrajectorySummaries == nil {
				mu.Lock()
				failedNodes = append(failedNodes, node.ID)
				mu.Unlock()
				return
			}
			h.stateMu.Lock()
			st := h.nodeStates[node.ID]
			st.ID = node.ID
			st.Name = node.Name
			st.BaseURL = node.BaseURL
			st.Enabled = node.Enabled
			st.Online = true
			st.LSHealthy = true
			st.LastSeen = time.Now()
			st.CascadeCount = len(env.TrajectorySummaries)
			h.nodeStates[node.ID] = st
			h.stateMu.Unlock()

			mu.Lock()
			results = append(results, trajSourceResult{
				nodeID:    node.ID,
				nodeName:  node.Name,
				summaries: env.TrajectorySummaries,
				ok:        true,
			})
			mu.Unlock()
		}(n)
	}

	wg.Wait()

	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if pr != nil && !pr.IsAdmin() && !pr.CanAccessPlatform(auth.EngineAntigravity) {
		writeJSONError(w, http.StatusForbidden, "platform forbidden")
		return
	}

	merged := make(map[string]map[string]any)
	for _, res := range results {
		if !res.ok {
			continue
		}
		for cid, summary := range res.summaries {
			if summary == nil {
				continue
			}
			h.indexCascade(cid, res.nodeID)
			if bp, _ := summary["branchParentId"].(string); bp != "" {
				h.indexCascade(bp, res.nodeID)
			}
			if ann, ok := summary["annotations"].(map[string]any); ok {
				if rawIDs, ok := ann["sideQuestionCascadeIds"].([]any); ok {
					for _, rawID := range rawIDs {
						if sid, _ := rawID.(string); sid != "" {
							h.indexCascade(sid, res.nodeID)
						}
					}
				}
			}
			// Also index parent/root cascade IDs and workspaces for Phase 2 routing
			if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok {
				if p, _ := meta["parentConversationId"].(string); p != "" {
					h.indexCascade(p, res.nodeID)
				}
				if root, _ := meta["rootConversationId"].(string); root != "" {
					h.indexCascade(root, res.nodeID)
				}
				if pid, _ := meta["projectId"].(string); pid != "" {
					h.indexProjectID(pid, res.nodeID)
				}
				if uris, ok := meta["workspaceUris"].([]any); ok {
					for _, u := range uris {
						if us, _ := u.(string); us != "" {
							h.indexWorkspaceObserved(us, res.nodeID)
						}
					}
				}
			}
			if workspaces, ok := summary["workspaces"].([]any); ok {
				for _, ws := range workspaces {
					if wm, ok := ws.(map[string]any); ok {
						if u, _ := wm["workspaceFolderAbsoluteUri"].(string); u != "" {
							h.indexWorkspaceObserved(u, res.nodeID)
						}
					}
				}
			}

			if !canPrincipalAccessHubSummary(pr, res.nodeID, summary) {
				continue
			}
			if multiNode {
				curWS, _ := summary["workspaceName"].(string)
				summary["workspaceName"] = prefixWorkspaceWithNode(res.nodeName, curWS)
			}
			merged[cid] = summary
		}
	}

	respBytes, err := json.Marshal(map[string]any{
		"trajectorySummaries": merged,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(failedNodes) > 0 {
		sort.Strings(failedNodes)
		w.Header().Set(HeaderHubPartialNodes, strings.Join(failedNodes, ","))
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

func prefixWorkspaceWithNode(nodeName, wsName string) string {
	nodeName = strings.TrimSpace(nodeName)
	wsName = strings.TrimSpace(wsName)
	if nodeName == "" {
		return wsName
	}
	prefix := "[" + nodeName + "] "
	if strings.HasPrefix(wsName, prefix) {
		return wsName
	}
	if wsName == "" || strings.EqualFold(wsName, "Chat") {
		return prefix + "Chat"
	}
	return prefix + wsName
}

// =========================================================================
// Phase 1 Core Cascade-Scoped HTTP / ConnectRPC / WebSocket Routing
// =========================================================================

func (h *Hub) handleCascadeRoutedRequest(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// 1. For JSON POST/PUT/PATCH/DELETE (non-WS), read body up front so Phase 1 collects ALL explicit targets
	var bodyBytes []byte
	var rawMap map[string]any
	if !isWebSocketUpgrade(r) && r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete) {
		const maxCascadeRoutedBody = 50 << 20
		var err error
		bodyBytes, err = io.ReadAll(io.LimitReader(r.Body, maxCascadeRoutedBody+1))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "failed to read request body")
			return
		}
		if len(bodyBytes) > maxCascadeRoutedBody {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body exceeds maximum allowed size")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		r.ContentLength = int64(len(bodyBytes))
		if trimmed := bytes.TrimSpace(bodyBytes); len(trimmed) > 0 {
			isBinaryCT := isBinaryRPCContentType(r.Header.Get("Content-Type"))
			if !(isBinaryCT && isLanguageServerBinaryRPCPath(r.URL.Path)) {
				if json.Valid(trimmed) {
					if dupErr := validateNoDuplicateJSONKeys(trimmed); dupErr != nil {
						writeJSONError(w, http.StatusBadRequest, dupErr.Error())
						return
					}
					_ = json.Unmarshal(trimmed, &rawMap)
				} else if strings.HasPrefix(r.URL.Path, "/gateway/") {
					if isBinaryCT {
						writeJSONError(w, http.StatusUnsupportedMediaType, "unsupported binary media type on JSON gateway endpoint")
					} else {
						writeJSONError(w, http.StatusBadRequest, "invalid JSON request body")
					}
					return
				}
			}
		}
	}

	q := r.URL.Query()
	explicitTargets, queryModified, bodyModified, explicitErr := h.collectAndStripExplicitTargets(r, q, rawMap)
	if explicitErr != "" {
		writeJSONError(w, http.StatusBadRequest, explicitErr)
		return
	}
	if len(explicitTargets) > 1 {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("conflicting explicit target nodes: %s", strings.Join(explicitTargets, ", ")))
		return
	}

	var overrideQuery *string
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}
	if bodyModified && rawMap != nil {
		if patched, mErr := json.Marshal(rawMap); mErr == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}

	// 2. Extract cascadeId from query parameters, path, or JSON body
	cascadeID := extractCascadeIDFromQuery(q)
	if cascadeID == "" && strings.HasPrefix(r.URL.Path, "/gateway/codex/threads/") {
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/gateway/codex/threads/"), "/")
		if seg := strings.SplitN(rest, "/", 2)[0]; seg != "" {
			if strings.HasPrefix(seg, "cx_") {
				cascadeID = seg
			} else {
				cascadeID = "cx_" + seg
			}
		}
	}
	if cascadeID == "" && rawMap != nil {
		cascadeID = extractCascadeIDFromMap(rawMap)
	}

	revision := h.store.routingRevision()
	inferredWrite := len(explicitTargets) == 0 && cascadeID != "" && r.Method != http.MethodGet && r.Method != http.MethodHead && !isReadOnlyHubRPC(r.URL.Path)
	var remoteNode NodeConfig
	useRemote := false
	if len(explicitTargets) == 1 {
		var errStatus int
		var errMsg string
		remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(explicitTargets[0], local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
	} else if inferredWrite && (len(h.enabledRemoteNodes()) > 0 || h.opts.Headless) {
		var status int
		var msg string
		remoteNode, useRemote, status, msg = h.resolveCascadeWrite(r.Context(), cascadeID, local, revision)
		if status != 0 {
			writeJSONError(w, status, msg)
			return
		}
	} else {
		// 3. Resolve target node from cascadeIndex (or taskIndex for task stop)
		var targetNodeID string
		var targetProof *nodeOwnershipProof
		var found bool
		if cascadeID != "" {
			owners := h.lookupCascadeNodes(cascadeID)
			if len(owners) > 1 {
				writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous cascade %s exists on multiple nodes; specify target node explicitly", cascadeID))
				return
			}
			if len(owners) == 1 {
				targetNodeID, found = owners[0], true
			}
		}
		if !found && rawMap != nil {
			if _, rawTID, hasTID := mapLookupFold(rawMap, "taskId"); hasTID {
				if tid, _ := rawTID.(string); tid != "" {
					targetNodeID, found = h.lookupTaskNode(tid)
				}
			}
		}

		// If cascadeId is still unknown and we have remote nodes, refresh trajectory indices and
		// fall back to a bounded concurrent read-only owner probe.
		enabledRemotes := h.enabledRemoteNodes()
		var hadProbeFailure bool
		if !found && cascadeID != "" && len(enabledRemotes) > 0 {
			h.refreshCascadeIndexQuick(r.Context(), local)
			owners := h.lookupCascadeNodes(cascadeID)
			if len(owners) > 1 {
				writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous cascade %s exists on multiple nodes; specify target node explicitly", cascadeID))
				return
			}
			if len(owners) == 1 {
				targetNodeID, found = owners[0], true
			} else {
				var pf nodeOwnershipProof
				pf, found, hadProbeFailure = h.probeCascadeOwnerWithProof(r.Context(), cascadeID, local)
				if found {
					targetProof = &pf
					targetNodeID = pf.NodeID
				} else {
					if multi := h.lookupCascadeNodes(cascadeID); len(multi) > 1 {
						writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous cascade %s exists on multiple nodes; specify target node explicitly", cascadeID))
						return
					}
				}
			}
		}

		if found {
			var errStatus int
			var errMsg string
			if targetProof != nil {
				remoteNode, useRemote, errStatus, errMsg = h.resolveProvenTargetNode(*targetProof, local)
			} else {
				remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(targetNodeID, local)
			}
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		} else if cascadeID != "" && (len(enabledRemotes) > 0 || h.opts.Headless || h.isCascadePurged(cascadeID)) {
			if hadProbeFailure {
				writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("cascade %s could not be located (one or more Hub nodes are unreachable)", cascadeID))
			} else {
				writeJSONError(w, http.StatusNotFound, fmt.Sprintf("cascade %s not found on any Hub node", cascadeID))
			}
			return
		} else {
			remoteNode, useRemote = h.pickDefaultTarget(r)
		}
	}

	if inferredWrite && !h.checkRoutingRevision(w, revision) {
		return
	}
	ownerNodeID := LocalNodeID
	if useRemote {
		ownerNodeID = remoteNode.ID
	}

	preserveRemoteDraft := strings.TrimSpace(r.Header.Get("X-Mgy-Preserve-Draft")) == "1"
	remoteDraftScopeKey := strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftScope))
	remoteExclusiveScope := strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftExclusiveScope)) == "1"
	remoteOriginWriter := strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftOriginWriter))
	remoteSyncedTextHash := strings.ToLower(strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftSyncedTextHash)))
	_, hasRemoteSentAttachments := r.Header[http.CanonicalHeaderKey(proxy.HeaderMgyDraftSentAttachments)]
	remoteSentAttachmentIDs := proxy.ParseSentAttachmentIDsHeader(r.Header.Get(proxy.HeaderMgyDraftSentAttachments))
	var remotePreSubmitSeq uint64
	if rawPreSeq := strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftPreSubmitSeq)); rawPreSeq != "" {
		if parsedSeq, seqErr := strconv.ParseUint(rawPreSeq, 10, 64); seqErr == nil && parsedSeq > 0 {
			remotePreSubmitSeq = parsedSeq
		}
	}
	var remoteDraftBaseRev uint64
	hasRemoteDraftBaseRev := false
	if rawRev := strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftBaseRev)); rawRev != "" {
		if parsedRev, pErr := strconv.ParseUint(rawRev, 10, 64); pErr == nil {
			remoteDraftBaseRev = parsedRev
			hasRemoteDraftBaseRev = true
		}
	}
	var remoteDraftPayload []byte
	if !preserveRemoteDraft && useRemote && isRPCMethod(r.URL.Path, "SendUserCascadeMessage") && len(bodyBytes) > 0 {
		// Retain the original complete JSON for conditional draft cleanup.
		remoteDraftPayload = bodyBytes
	}
	if useRemote && rawMap != nil && (isRPCMethod(r.URL.Path, "SendUserCascadeMessage") ||
		r.URL.Path == "/gateway/btw/start" ||
		r.URL.Path == "/gateway/btw/reply") {
		if dsk, ok := rawMap["draftScopeKey"].(string); ok {
			if trimmedDSK := strings.TrimSpace(dsk); trimmedDSK != "" {
				remoteDraftScopeKey = trimmedDSK
				if strings.TrimSpace(r.Header.Get(proxy.HeaderMgyDraftScope)) == "" {
					r.Header.Set(proxy.HeaderMgyDraftScope, trimmedDSK)
				}
			}
			delete(rawMap, "draftScopeKey")
			if stripped, err := json.Marshal(rawMap); err == nil {
				bodyBytes = stripped
			}
		}
	}
	var remotePreSendSnap proxy.PreSendDraftSnapshot
	if preserveRemoteDraft && useRemote && isRPCMethod(r.URL.Path, "SendUserCascadeMessage") && (cascadeID != "" || remoteDraftScopeKey != "") {
		proxy.ProtectDraftForPreservedToolOp(cascadeID, remoteDraftScopeKey, time.Now().UnixMilli())
	} else if !preserveRemoteDraft && useRemote && isRPCMethod(r.URL.Path, "SendUserCascadeMessage") && (cascadeID != "" || remoteDraftScopeKey != "") {
		remotePreSendSnap = proxy.CapturePreSendDraftSnapshotForNode(
			ownerNodeID,
			cascadeID,
			remoteDraftScopeKey,
			remoteExclusiveScope,
			remoteDraftBaseRev,
			hasRemoteDraftBaseRev,
			remoteOriginWriter,
		)
		if hasRemoteSentAttachments {
			remotePreSendSnap.SentAttachmentIDs = remoteSentAttachmentIDs
			remotePreSendSnap.HasSentAttachmentIDs = true
		}
		if remoteSyncedTextHash != "" {
			remotePreSendSnap.SyncedTextHash = remoteSyncedTextHash
		}
		if remotePreSubmitSeq > 0 {
			remotePreSendSnap.PreSubmitMaxClientSeq = remotePreSubmitSeq
		}
	}

	// Build response hooks for creation/fork/btw/subagent/swarm/delete so cascadeIndex & events
	// stay immediately up to date for BOTH local and remote nodes.
	// Status-only hooks (onStatus / onResponse) never buffer response bodies so streaming ConnectRPC POSTs
	// (e.g. StreamTerminalOutput, StreamAgentStateUpdates) stream immediately with per-chunk Flush().
	var hooks *forwardHooks
	if !isWebSocketUpgrade(r) {
		switch {
		case useRemote && isRPCMethod(r.URL.Path, "SendUserCascadeMessage"):
			var inspectedBody []byte
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						inspectedBody = respBody
					}
				},
				onResponse: func(statusCode int, respHeader http.Header) {
					if statusCode >= 200 && statusCode < 300 {
						sendStatus := ""
						if respHeader != nil {
							sendStatus = strings.TrimSpace(respHeader.Get(proxy.HeaderMgySendStatus))
						}
						// Strictly clear ONLY on newly confirmed "accepted" sends, or when an older child
						// omits X-Mgy-Send-Status AND returns an explicit business confirmation field in JSON
						// (NEVER on idempotent "replayed_accepted", "dedup_skipped", "superseded", or headerless empty 200 {}!).
						confirmedSend := false
						if inspectedBody != nil && (sendStatus == proxy.SendStatusAccepted || sendStatus == "") {
							confirmedSend, _ = proxy.ClassifySendUpstream2xxBody(inspectedBody, respHeader, sendStatus == proxy.SendStatusAccepted, true)
						}
						if !confirmedSend && sendStatus == proxy.SendStatusAccepted {
							// A contradictory body or an uninspected stream is not an acknowledgement.
							respHeader.Set(proxy.HeaderMgySendStatus, proxy.SendStatusUnknown)
						}
						if preserveRemoteDraft {
							if cascadeID != "" || remoteDraftScopeKey != "" {
								proxy.ProtectDraftForPreservedToolOp(cascadeID, remoteDraftScopeKey, time.Now().UnixMilli())
							}
						} else if confirmedSend && (cascadeID != "" || remoteDraftScopeKey != "" || len(remoteDraftPayload) > 0) {
							proxy.MarkDraftSentConditional(remotePreSendSnap, remoteDraftPayload)
						}
						if confirmedSend || sendStatus == proxy.SendStatusReplayedAccepted || preserveRemoteDraft {
							h.BumpEvents()
						}
					}
				},
			}
		case isRPCMethod(r.URL.Path, "DeleteCascadeTrajectory"):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 && cascadeID != "" {
						h.removeCascade(cascadeID)
						h.BumpEvents()
					}
				},
			}
		case r.URL.Path == "/gateway/cascade/fork" || r.URL.Path == "/gateway/btw/start":
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						h.indexRelatedCascadesFromResponse(r.URL.Path, respBody, ownerNodeID)
						h.BumpEvents()
					}
				},
			}
		case r.URL.Path == "/gateway/btw/list" ||
			r.URL.Path == "/gateway/btw/status" ||
			r.URL.Path == "/gateway/cascade/messages" ||
			r.URL.Path == "/gateway/swarm":
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						h.indexRelatedCascadesFromResponse(r.URL.Path, respBody, ownerNodeID)
					}
				},
			}
		case useRemote && r.Method == http.MethodPost && !isReadOnlyHubRPC(r.URL.Path):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 {
						h.BumpEvents()
					}
				},
			}
		}
	}

	if !useRemote {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		if hooks != nil && hooks.inspectBody != nil {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			respBytes := rec.Body.Bytes()
			hooks.inspectBody(rec.Code, respBytes)
			if hooks.onResponse != nil {
				hooks.onResponse(rec.Code, rec.Header())
			}
			if hooks.onStatus != nil {
				hooks.onStatus(rec.Code)
			}
			copyResponseHeaders(w.Header(), rec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(respBytes)
			return
		}
		if hooks != nil && (hooks.onStatus != nil || hooks.onResponse != nil) {
			cw := &statusCaptureResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			local.ServeHTTP(cw, r)
			if hooks.onResponse != nil {
				hooks.onResponse(cw.statusCode, w.Header())
			}
			if hooks.onStatus != nil {
				hooks.onStatus(cw.statusCode)
			}
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	// WebSocket bridge
	if isWebSocketUpgrade(r) {
		h.bridgeWSToNode(w, r, remoteNode, "")
		return
	}

	// Phase 2: Before forwarding SendUserCascadeMessage or /gateway/btw/{start,reply} to a remote node,
	// lazily replicate any Hub-staged file attachments onto that remote node!
	if rawMap != nil && (isRPCMethod(r.URL.Path, "SendUserCascadeMessage") ||
		r.URL.Path == "/gateway/btw/start" ||
		r.URL.Path == "/gateway/btw/reply") {
		if rewritten, changed, repErr := h.replicateAttachmentsForRemoteNode(r.Context(), remoteNode, rawMap); repErr != nil {
			slog.Warn("[Hub] Failed to replicate attachments to remote node", "node", remoteNode.ID, "err", repErr)
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed to transfer attachment to node %s: %v", remoteNode.Name, repErr))
			return
		} else if changed {
			bodyBytes = rewritten
		}
	}

	if inferredWrite && !h.checkRoutingRevision(w, revision) {
		return
	}
	h.forwardHTTPToNode(w, r, remoteNode, "", overrideQuery, bodyBytes, hooks)
}

type statusCaptureResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func (w *statusCaptureResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.statusCode = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCaptureResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.statusCode = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusCaptureResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusCaptureResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (h *Hub) indexTrajectorySummariesJSON(body []byte, nodeID string) {
	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if json.Unmarshal(body, &env) != nil {
		return
	}
	for cid, summary := range env.TrajectorySummaries {
		h.indexCascade(cid, nodeID)
		if summary == nil {
			continue
		}
		if bp, _ := summary["branchParentId"].(string); bp != "" {
			h.indexCascade(bp, nodeID)
		}
		if ann, ok := summary["annotations"].(map[string]any); ok {
			if rawIDs, ok := ann["sideQuestionCascadeIds"].([]any); ok {
				for _, rawID := range rawIDs {
					if sid, _ := rawID.(string); sid != "" {
						h.indexCascade(sid, nodeID)
					}
				}
			}
		}
	}
}

func (h *Hub) indexRelatedCascadesFromResponse(path string, respBody []byte, ownerNodeID string) {
	if len(respBody) == 0 || ownerNodeID == "" {
		return
	}
	switch path {
	case "/gateway/cascade/fork", "/gateway/btw/start":
		if newCID := extractNewCascadeIDFromResponse(respBody); newCID != "" {
			h.indexCascade(newCID, ownerNodeID)
		}
	case "/gateway/btw/list":
		var env struct {
			ParentCascadeID string `json:"parentCascadeId"`
			Items           []struct {
				CascadeID string `json:"cascadeId"`
			} `json:"items"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.ParentCascadeID != "" {
				h.indexCascade(env.ParentCascadeID, ownerNodeID)
			}
			for _, it := range env.Items {
				if it.CascadeID != "" {
					h.indexCascade(it.CascadeID, ownerNodeID)
				}
			}
		}
	case "/gateway/btw/status":
		var env struct {
			CascadeID       string `json:"cascadeId"`
			ParentCascadeID string `json:"parentCascadeId"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				h.indexCascade(env.CascadeID, ownerNodeID)
			}
			if env.ParentCascadeID != "" {
				h.indexCascade(env.ParentCascadeID, ownerNodeID)
			}
		}
	case "/gateway/cascade/messages":
		var env struct {
			CascadeID          string `json:"cascadeId"`
			ParentConversation string `json:"parentConversationId"`
			BranchOrigin       *struct {
				ParentCascadeID string `json:"parentCascadeId"`
			} `json:"branchOrigin"`
			Swarm *struct {
				CoordinatorID string `json:"coordinatorId"`
			} `json:"swarm"`
			Subagents []struct {
				ConversationID string `json:"conversationId"`
			} `json:"subagents"`
			SideQuestions []struct {
				CascadeID string `json:"cascadeId"`
			} `json:"sideQuestions"`
			Messages []struct {
				Subagent *struct {
					ConversationID string `json:"conversationId"`
				} `json:"subagent"`
				Workflow *struct {
					Phases []struct {
						Subagents []struct {
							ConversationID string `json:"conversationId"`
						} `json:"subagents"`
					} `json:"phases"`
				} `json:"workflow"`
			} `json:"messages"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				h.indexCascade(env.CascadeID, ownerNodeID)
			}
			if env.ParentConversation != "" {
				h.indexCascade(env.ParentConversation, ownerNodeID)
			}
			if env.BranchOrigin != nil && env.BranchOrigin.ParentCascadeID != "" {
				h.indexCascade(env.BranchOrigin.ParentCascadeID, ownerNodeID)
			}
			if env.Swarm != nil && env.Swarm.CoordinatorID != "" {
				h.indexCascade(env.Swarm.CoordinatorID, ownerNodeID)
			}
			for _, sa := range env.Subagents {
				if sa.ConversationID != "" {
					h.indexCascade(sa.ConversationID, ownerNodeID)
				}
			}
			for _, sq := range env.SideQuestions {
				if sq.CascadeID != "" {
					h.indexCascade(sq.CascadeID, ownerNodeID)
				}
			}
			for _, m := range env.Messages {
				if m.Subagent != nil && m.Subagent.ConversationID != "" {
					h.indexCascade(m.Subagent.ConversationID, ownerNodeID)
				}
				if m.Workflow != nil {
					for _, ph := range m.Workflow.Phases {
						for _, sa := range ph.Subagents {
							if sa.ConversationID != "" {
								h.indexCascade(sa.ConversationID, ownerNodeID)
							}
						}
					}
				}
			}
		}
	case "/gateway/swarm":
		var env struct {
			CascadeID     string `json:"cascadeId"`
			CoordinatorID string `json:"coordinatorId"`
			Members       []struct {
				ConversationID string `json:"conversationId"`
			} `json:"members"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				h.indexCascade(env.CascadeID, ownerNodeID)
			}
			if env.CoordinatorID != "" {
				h.indexCascade(env.CoordinatorID, ownerNodeID)
			}
			for _, m := range env.Members {
				if m.ConversationID != "" {
					h.indexCascade(m.ConversationID, ownerNodeID)
				}
			}
		}
	}
}

func (h *Hub) refreshCascadeIndexQuick(ctx context.Context, local http.Handler) {
	nodes := h.enabledRemoteNodes()
	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lctx, cancel := context.WithTimeout(ctx, h.listTimeout)
			defer cancel()
			req, err := http.NewRequestWithContext(lctx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", bytes.NewReader([]byte("{}")))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				h.indexTrajectorySummariesJSON(rec.Body.Bytes(), LocalNodeID)
			}
		}()
	}
	for _, n := range nodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, h.listTimeout)
			defer cancel()
			code, _, body, err := h.doNodeRequest(
				pctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
				"", []byte("{}"), "application/json",
			)
			if err != nil || code != http.StatusOK {
				return
			}
			h.indexTrajectorySummariesJSON(body, node.ID)
		}(n)
	}
	wg.Wait()
}

func looksLikeOwnedTrajectoryResponse(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) < 2 {
		return false
	}
	var m map[string]any
	if json.Unmarshal(trimmed, &m) != nil || len(m) == 0 {
		return false
	}
	if _, hasErr := m["error"]; hasErr {
		return false
	}
	if codeStr, ok := m["code"].(string); ok && strings.TrimSpace(codeStr) != "" {
		return false
	}
	return true
}

// probeCascadeOwner performs a bounded, read-only concurrent GetCascadeTrajectory probe across
// local and enabled remote nodes to locate cascades absent from GetAllCascadeTrajectories
// (e.g. hidden subagents, Swarm workers, or cascades on nodes whose list refresh timed out).
func nodeSupportsEngine(node NodeConfig, engine string) bool {
	if len(node.EnabledEngines) == 0 {
		// Legacy nodes without explicit EnabledEngines only speak Antigravity unless probing chatgpt on unknown static nodes.
		return true
	}
	for _, e := range node.EnabledEngines {
		if strings.EqualFold(strings.TrimSpace(e), engine) {
			return true
		}
	}
	return false
}

func (h *Hub) probeCascadeOwner(ctx context.Context, cascadeID string, local http.Handler) (nodeID string, found bool, hadNodeFailure bool) {
	pf, ok, failed := h.probeCascadeOwnerWithProof(ctx, cascadeID, local)
	return pf.NodeID, ok, failed
}

func (h *Hub) probeCascadeOwnerWithProof(ctx context.Context, cascadeID string, local http.Handler) (ownerProof nodeOwnershipProof, found bool, hadNodeFailure bool) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return nodeOwnershipProof{}, false, false
	}
	if strings.HasPrefix(cascadeID, "cx_") {
		owners, failed := h.probeCodexThreadOwners(ctx, strings.TrimPrefix(cascadeID, "cx_"), local)
		if len(owners) == 1 && !failed {
			return owners[0], true, false
		}
		return nodeOwnershipProof{}, false, failed
	}
	probeBody, err := json.Marshal(map[string]string{"cascadeId": cascadeID})
	if err != nil {
		return nodeOwnershipProof{}, false, false
	}

	probeCtx, cancel := context.WithTimeout(ctx, h.listTimeout)
	defer cancel()

	var mu sync.Mutex
	foundMap := make(map[string]nodeOwnershipProof)

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, rErr := http.NewRequestWithContext(probeCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", bytes.NewReader(probeBody))
			if rErr != nil {
				mu.Lock()
				hadNodeFailure = true
				mu.Unlock()
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK && looksLikeOwnedTrajectoryResponse(rec.Body.Bytes()) {
				mu.Lock()
				foundMap[LocalNodeID] = proofFromLocalNode()
				mu.Unlock()
				return
			}
			if rec.Code != http.StatusNotFound {
				lower := strings.ToLower(rec.Body.String())
				if looksLikeHTMLBody(rec.Body.Bytes()) || (!strings.Contains(lower, "not found") && !strings.Contains(lower, "not_found") && !strings.Contains(lower, "does not exist")) {
					mu.Lock()
					hadNodeFailure = true
					mu.Unlock()
				}
			}
		}()
	}

	for _, n := range h.enabledRemoteNodes() {
		if !nodeSupportsEngine(n, "antigravity") {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			proof := proofFromNodeConfig(node)
			code, _, body, reqErr := h.doNodeRequest(
				probeCtx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory",
				"", probeBody, "application/json",
			)
			if reqErr != nil {
				h.markNodeError(node.ID, reqErr)
				mu.Lock()
				hadNodeFailure = true
				mu.Unlock()
				return
			}
			stillCurrent := h.proofMatchesCurrentNode(proof)
			if code == http.StatusOK && looksLikeOwnedTrajectoryResponse(body) {
				if stillCurrent {
					h.indexCascade(cascadeID, node.ID)
				}
				mu.Lock()
				foundMap[node.ID] = proof
				mu.Unlock()
				return
			}
			if !stillCurrent {
				mu.Lock()
				hadNodeFailure = true
				mu.Unlock()
				return
			}
			if code != http.StatusNotFound {
				lower := strings.ToLower(string(body))
				if looksLikeHTMLBody(body) || (!strings.Contains(lower, "not found") && !strings.Contains(lower, "not_found") && !strings.Contains(lower, "does not exist")) {
					mu.Lock()
					hadNodeFailure = true
					mu.Unlock()
				}
			}
		}(n)
	}
	wg.Wait()

	if foundMap[LocalNodeID].NodeID == LocalNodeID {
		h.indexCascade(cascadeID, LocalNodeID)
	}
	if len(foundMap) == 1 && !hadNodeFailure {
		for _, pf := range foundMap {
			return pf, true, false
		}
	}
	return nodeOwnershipProof{}, false, hadNodeFailure
}

func isReadOnlyHubRPC(path string) bool {
	for _, suffix := range []string{
		"/GetAllCascadeTrajectories", "/GetCascadeTrajectory", "/GetCascadeTrajectorySteps", "/GetCascadeNuxes",
		"/GetAuthStatus", "/ReadProjects", "/SearchConversations",
		"/ListBackgroundTasks",
		"/StreamTerminalOutput", "/StreamAgentStateUpdates",
		"/gateway/status", "/gateway/projects", "/gateway/models",
		"/gateway/cascade/messages", "/gateway/cascade/changes", "/gateway/cascade/chapters",
		"/gateway/swarm", "/gateway/btw/list", "/gateway/btw/status",
	} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	// Treat read-only streaming ConnectRPC subscriptions (e.g. *ReactiveUpdates / StreamSearch*)
	// as read-only without hardcoding non-capability method names.
	if idx := strings.LastIndex(path, "/"); idx >= 0 {
		method := path[idx+1:]
		if strings.HasPrefix(method, "Stream") && (strings.HasSuffix(method, "Updates") || strings.HasSuffix(method, "Output") || strings.HasPrefix(method, "StreamSearch")) {
			return true
		}
	}
	return false
}

func extractCascadeIDFromQuery(q url.Values) string {
	for _, key := range []string{"cascadeId", "cascade_id", "conversationId", "conversation_id", "parentCascadeId", "parentConversationId", "id"} {
		_, vals := queryValuesFold(q, key)
		for _, raw := range vals {
			if v := strings.TrimSpace(raw); v != "" {
				return v
			}
		}
	}
	return ""
}

func extractCascadeIDFromMap(m map[string]any) string {
	for _, key := range []string{
		"cascadeId", "cascade_id", "conversationId", "conversation_id",
		"parentCascadeId", "parentConversationId", "rootCascadeId", "rootConversationId",
		"sideQuestionId", "sourceCascadeId",
	} {
		if _, rawV, ok := mapLookupFold(m, key); ok {
			if v, sOK := rawV.(string); sOK && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	// Peek into /gateway/rpc-mux batched calls if present
	if _, rawCalls, ok := mapLookupFold(m, "calls"); ok {
		if calls, cOK := rawCalls.([]any); cOK {
			for _, c := range calls {
				if cm, cmOK := c.(map[string]any); cmOK {
					if _, rawBody, bOK := mapLookupFold(cm, "body"); bOK {
						if body, sbOK := rawBody.(map[string]any); sbOK {
							if cid := extractCascadeIDFromMap(body); cid != "" {
								return cid
							}
						}
					}
				}
			}
		}
	}
	return ""
}

func extractNewCascadeIDFromResponse(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil || !validProbeRecord(m) {
		return ""
	}
	for _, key := range []string{"cascadeId", "cascade_id", "sideQuestionId", "conversationId", "newCascadeId"} {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func cloneLocalRequest(r *http.Request, body []byte) *http.Request {
	req := r.Clone(r.Context())
	req.Header = r.Header.Clone()
	req.Header.Del("Accept-Encoding")
	req.Header.Set(HeaderHubForwarded, "1")
	if body != nil {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	return req
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
