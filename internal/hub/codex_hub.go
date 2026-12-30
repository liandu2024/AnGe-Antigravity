package hub

import (
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"

	"github.com/gorilla/websocket"
)

const (
	maxHubCodexBodyBytes        = 16 << 20 // 16 MiB strict upper bound for JSON rewrite buffers
	aggCodexWSInitialHelloWait  = 550 * time.Millisecond
	aggCodexWSReconnectInitWait = 120 * time.Millisecond
	aggCodexWSReconnectMaxWait  = 3 * time.Second
)

func codexResponseTooLargeJSON() []byte {
	return []byte(`{"error":"upstream_response_too_large","message":"upstream codex response exceeds 16 MiB limit"}`)
}

var hubCodexWSUpgrader = websocket.Upgrader{
	ReadBufferSize:    65536,
	WriteBufferSize:   65536,
	EnableCompression: true,
	CheckOrigin: func(_ *http.Request) bool {
		// Origin & CSWSH checks are enforced upstream by AuthMiddleware (CookieWSOriginOK / ws-ticket),
		// matching internal/codex.codexWSUpgrader.
		return true
	},
}

func rawCodexThreadID(id string) string {
	s := strings.TrimSpace(id)
	return strings.TrimPrefix(s, "cx_")
}

func prefixedCodexCascadeID(id string) string {
	raw := rawCodexThreadID(id)
	if raw == "" {
		return ""
	}
	return "cx_" + raw
}

func (h *Hub) nodeDisplayNameForID(nodeID string) string {
	if strings.EqualFold(nodeID, LocalNodeID) || nodeID == "" {
		return h.localNodeDisplayName()
	}
	if n, ok := h.store.GetNodeByID(nodeID); ok && strings.TrimSpace(n.Name) != "" {
		return n.Name
	}
	return nodeID
}

func isHubGuestLANRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		return strings.HasPrefix(strings.TrimSpace(dev.DeviceID), "lan-")
	}
	return false
}

// Probe results authorize mutations. A transport status or words in the
// diagnostic message alone cannot establish that a node lacks the target.
func codexProbeError(body []byte) string {
	var env struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &env) != nil {
		return ""
	}
	return env.Error
}

func isCodexEngineDisabledResponse(code int, body []byte) bool {
	if code != http.StatusServiceUnavailable {
		return false
	}
	switch codexProbeError(body) {
	case "codex_disabled", "codex_engine_disabled":
		return true
	}
	return false
}

func validProbeRecord(obj map[string]any) bool {
	if obj == nil || obj["error"] != nil || obj["errors"] != nil || obj["partialNodes"] != nil {
		return false
	}
	if ok, present := obj["ok"]; present && ok != true {
		return false
	}
	if code, present := obj["code"]; present && code != float64(0) && code != "OK" {
		return false
	}
	return true
}

func probeApprovals(raw any, threadID string) ([]map[string]any, bool) {
	if raw == nil {
		return nil, true
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	approvals := make([]map[string]any, 0, len(list))
	for _, item := range list {
		pa, ok := item.(map[string]any)
		if !ok || !validProbeRecord(pa) {
			return nil, false
		}
		key, ok := pa["approvalKey"].(string)
		if !ok || strings.TrimSpace(key) == "" {
			return nil, false
		}
		for _, idField := range []string{"threadId", "cascadeId"} {
			if tid, present := pa[idField]; present {
				id, ok := tid.(string)
				if !ok || rawCodexThreadID(id) != threadID {
					return nil, false
				}
			}
		}
		approvals = append(approvals, pa)
	}
	return approvals, true
}

func validProbeThread(td map[string]any, expected string) (string, []map[string]any, bool) {
	if !validProbeRecord(td) {
		return "", nil, false
	}
	id := ""
	for _, key := range []string{"id", "cascadeId"} {
		if v, present := td[key]; present {
			str, ok := v.(string)
			if !ok || rawCodexThreadID(str) == "" || (id != "" && id != rawCodexThreadID(str)) {
				return "", nil, false
			}
			id = rawCodexThreadID(str)
		}
	}
	if id == "" || (expected != "" && id != rawCodexThreadID(expected)) {
		return "", nil, false
	}
	if v, present := td["hasPendingApproval"]; present {
		if _, ok := v.(bool); !ok {
			return "", nil, false
		}
	}
	if v, present := td["cwd"]; present && v != nil {
		if _, ok := v.(string); !ok {
			return "", nil, false
		}
	}
	if v, present := td["nextApprovalsCursor"]; present {
		if _, ok := v.(string); !ok {
			return "", nil, false
		}
	}
	approvals, ok := probeApprovals(td["pendingApprovals"], id)
	return id, approvals, ok
}

func parseValidCodexThreadsListProbeResponse(code int, body []byte) (threads []map[string]any, nextCursor string, engineAbsent bool, ok bool) {
	if isCodexEngineDisabledResponse(code, body) {
		return nil, "", true, true
	}
	var obj map[string]any
	if code != http.StatusOK || json.Unmarshal(body, &obj) != nil || !validProbeRecord(obj) {
		return nil, "", false, false
	}
	list, ok := obj["threads"].([]any)
	if !ok {
		return nil, "", false, false
	}
	for _, entry := range list {
		td, _ := entry.(map[string]any)
		if _, _, valid := validProbeThread(td, ""); !valid {
			return nil, "", false, false
		}
		threads = append(threads, td)
	}
	if raw := obj["nextCursor"]; raw != nil {
		nextCursor, ok = raw.(string)
		if !ok {
			return nil, "", false, false
		}
	}
	if more, present := obj["hasMore"]; present && more != (strings.TrimSpace(nextCursor) != "") {
		return nil, "", false, false
	}
	return threads, strings.TrimSpace(nextCursor), false, true
}

func parseValidCodexThreadDetailProbeResponse(code int, body []byte, expectedRawTID string) (threadMap map[string]any, allApprovals []map[string]any, absent bool, ok bool) {
	if isCodexEngineDisabledResponse(code, body) || (code == http.StatusNotFound && codexProbeError(body) == "thread_not_found") {
		return nil, nil, true, true
	}
	var obj map[string]any
	if code != http.StatusOK || json.Unmarshal(body, &obj) != nil || !validProbeRecord(obj) {
		return nil, nil, false, false
	}
	td, _ := obj["thread"].(map[string]any)
	tid, approvals, valid := validProbeThread(td, expectedRawTID)
	if !valid {
		return nil, nil, false, false
	}
	top, valid := probeApprovals(obj["pendingApprovals"], tid)
	if !valid {
		return nil, nil, false, false
	}
	return td, append(approvals, top...), false, true
}

func (h *Hub) resolveExplicitCodexTargetNode(targetNodeID string, local http.Handler) (remote NodeConfig, useRemote bool, errStatus int, errMsg string) {
	remote, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(targetNodeID, local)
	if errStatus != 0 {
		return NodeConfig{}, false, errStatus, errMsg
	}
	if useRemote && !nodeSupportsEngine(remote, "chatgpt") {
		return NodeConfig{}, false, http.StatusServiceUnavailable, fmt.Sprintf("codex engine is disabled on target node %s", remote.ID)
	}
	return remote, useRemote, 0, ""
}

func (h *Hub) isCodexThreadArchivedOnNode(threadID, nodeID string) bool {
	rawTID := rawCodexThreadID(threadID)
	nid := strings.TrimSpace(nodeID)
	if rawTID == "" || nid == "" {
		return false
	}
	h.indexMu.RLock()
	archived := h.archivedCodexThreads[rawTID][nid]
	h.indexMu.RUnlock()
	return archived
}

func (h *Hub) clearCodexThreadArchivedOnNode(threadID, nodeID string) {
	rawTID := rawCodexThreadID(threadID)
	nid := strings.TrimSpace(nodeID)
	if rawTID == "" || nid == "" {
		return
	}
	h.indexMu.Lock()
	if set, ok := h.archivedCodexThreads[rawTID]; ok {
		delete(set, nid)
		if len(set) == 0 {
			delete(h.archivedCodexThreads, rawTID)
		}
	}
	h.indexMu.Unlock()
}

func (h *Hub) indexCodexThread(threadID, nodeID string) {
	rawTID := rawCodexThreadID(threadID)
	cid := prefixedCodexCascadeID(rawTID)
	nid := strings.TrimSpace(nodeID)
	if cid == "" || nid == "" {
		return
	}
	if h.isCodexThreadArchivedOnNode(rawTID, nid) {
		return
	}
	h.indexCascade(cid, nid)
}

func (h *Hub) removeCodexThreadOwner(threadID, nodeID string) {
	rawTID := rawCodexThreadID(threadID)
	nid := strings.TrimSpace(nodeID)
	if rawTID == "" || nid == "" {
		return
	}
	cid := "cx_" + rawTID
	h.removeCascadeForNode(cid, nid)
	h.indexMu.Lock()
	if h.archivedCodexThreads[rawTID] == nil {
		h.archivedCodexThreads[rawTID] = make(map[string]bool)
	}
	h.archivedCodexThreads[rawTID][nid] = true
	prefix := rawTID + "_"
	for ak, set := range h.approvalIndex {
		if strings.HasPrefix(ak, prefix) && set[nid] {
			delete(set, nid)
			if len(set) == 0 {
				delete(h.approvalIndex, ak)
			}
		}
	}
	h.indexMu.Unlock()
}

func (h *Hub) indexCodexApproval(approvalKey, threadID, nodeID string) {
	ak := strings.TrimSpace(approvalKey)
	nid := strings.TrimSpace(nodeID)
	if ak == "" || nid == "" {
		return
	}
	if strings.TrimSpace(threadID) != "" && h.isCodexThreadArchivedOnNode(threadID, nid) {
		return
	}
	h.indexMu.Lock()
	set := h.approvalIndex[ak]
	if set == nil {
		set = make(map[string]bool)
		h.approvalIndex[ak] = set
	}
	set[nid] = true
	h.indexMu.Unlock()
	if strings.TrimSpace(threadID) != "" {
		h.indexCodexThread(threadID, nid)
	}
}

func (h *Hub) lookupCodexApprovalNodes(approvalKey string) []string {
	ak := strings.TrimSpace(approvalKey)
	if ak == "" {
		return nil
	}
	h.indexMu.RLock()
	var staleAll []string
	if set, ok := h.approvalIndex[ak]; ok && len(set) > 0 {
		owners, stale := h.collectOwnersFromSetLocked(set)
		h.indexMu.RUnlock()
		if len(stale) > 0 {
			h.purgeStaleNodeIDs(stale)
		}
		if len(owners) > 0 {
			return owners
		}
		h.indexMu.RLock()
	}
	// Fallback: Codex approval keys start with "<threadID>_" (e.g. "thr_b_1_turn_1_item_1").
	var bestSet map[string]bool
	bestThreadLen := 0
	for cid, set := range h.cascadeIndex {
		if !strings.HasPrefix(cid, "cx_") || len(set) == 0 {
			continue
		}
		rawTID := strings.TrimPrefix(cid, "cx_")
		if rawTID != "" && strings.HasPrefix(ak, rawTID+"_") && len(rawTID) > bestThreadLen {
			owners, stale := h.collectOwnersFromSetLocked(set)
			staleAll = append(staleAll, stale...)
			if len(owners) > 0 {
				bestThreadLen = len(rawTID)
				bestSet = set
			}
		}
	}
	owners, stale := h.collectOwnersFromSetLocked(bestSet)
	staleAll = append(staleAll, stale...)
	h.indexMu.RUnlock()
	if len(staleAll) > 0 {
		h.purgeStaleNodeIDs(staleAll)
	}
	return owners
}

func (h *Hub) lookupCodexApprovalNode(approvalKey string) (string, bool) {
	owners := h.lookupCodexApprovalNodes(approvalKey)
	if len(owners) == 1 {
		return owners[0], true
	}
	return "", false
}

// probeCodexThreadOwners concurrently probes ALL active Codex nodes (local + enabled remote Codex
// nodes) without cancelling on first hit so colliding thread IDs across hosts are all indexed and
// rejected with 409 Conflict on unscoped requests.
func (h *Hub) probeCodexThreadOwners(ctx context.Context, rawThreadID string, local http.Handler) (owners []nodeOwnershipProof, hadFailure bool) {
	rawTID := rawCodexThreadID(rawThreadID)
	if rawTID == "" {
		return nil, false
	}
	codexPath := "/gateway/codex/threads/" + url.PathEscape(rawTID)
	probeCtx, cancel := context.WithTimeout(ctx, h.listTimeout)
	defer cancel()

	var mu sync.Mutex
	foundMap := make(map[string]nodeOwnershipProof)
	recordHit := func(proof nodeOwnershipProof, nodeName string, body []byte, allowIndex bool) {
		if allowIndex {
			h.indexCodexThread(rawTID, proof.NodeID)
			if len(body) > 0 {
				_ = h.stampCodexThreadEnvelopeBytes(body, proof.NodeID, nodeName)
			}
		}
		mu.Lock()
		foundMap[proof.NodeID] = proof
		mu.Unlock()
	}

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, rErr := http.NewRequestWithContext(probeCtx, http.MethodGet, codexPath, nil)
			if rErr != nil {
				mu.Lock()
				hadFailure = true
				mu.Unlock()
				return
			}
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			_, _, absent, valid := parseValidCodexThreadDetailProbeResponse(rec.Code, rec.Body.Bytes(), rawTID)
			if !valid {
				mu.Lock()
				hadFailure = true
				mu.Unlock()
				return
			}
			if !absent {
				recordHit(proofFromLocalNode(), h.localNodeDisplayName(), rec.Body.Bytes(), true)
			}
		}()
	}

	for _, n := range h.enabledCodexRemoteNodes() {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			proof := proofFromNodeConfig(node)
			code, _, body, reqErr := h.doNodeRequest(probeCtx, h.listClient, node, http.MethodGet, codexPath, "", nil, "")
			if reqErr != nil {
				h.markNodeError(node.ID, reqErr)
				mu.Lock()
				hadFailure = true
				mu.Unlock()
				return
			}
			_, _, absent, valid := parseValidCodexThreadDetailProbeResponse(code, body, rawTID)
			if !valid {
				mu.Lock()
				hadFailure = true
				mu.Unlock()
				return
			}
			stillCurrent := h.proofMatchesCurrentNode(proof)
			if !absent {
				recordHit(proof, node.Name, body, stillCurrent)
				return
			}
			if !stillCurrent {
				mu.Lock()
				hadFailure = true
				mu.Unlock()
			}
		}(n)
	}
	wg.Wait()

	if len(foundMap) == 0 {
		return nil, hadFailure
	}
	keys := make([]string, 0, len(foundMap))
	for nid := range foundMap {
		keys = append(keys, nid)
	}
	sort.Strings(keys)
	out := make([]nodeOwnershipProof, 0, len(keys))
	for _, nid := range keys {
		out = append(out, foundMap[nid])
	}
	return out, hadFailure
}

func (h *Hub) enabledCodexRemoteNodes() []NodeConfig {
	all := h.enabledRemoteNodes()
	out := make([]NodeConfig, 0, len(all))
	for _, n := range all {
		if nodeSupportsEngine(n, "chatgpt") {
			out = append(out, n)
		}
	}
	return out
}

func (h *Hub) pickDefaultCodexTarget() (NodeConfig, bool) {
	if f := h.store.ActiveFilter(); f != "" && !strings.EqualFold(f, LocalNodeID) && !strings.EqualFold(f, h.localNodeDisplayName()) {
		if n, ok := h.store.GetNodeByID(f); ok && n.Enabled && nodeSupportsEngine(n, "chatgpt") {
			return n, true
		}
	}
	if !h.opts.Headless {
		return NodeConfig{}, false
	}
	nodes := h.enabledCodexRemoteNodes()
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, n := range nodes {
		if st, ok := h.nodeStates[n.ID]; ok && st.Online {
			return n, true
		}
	}
	if len(nodes) > 0 {
		return nodes[0], true
	}
	return NodeConfig{}, false
}

func stampAndIndexCodexApprovalMap(h *Hub, pa map[string]any, fallbackThreadID, nodeID, nodeName string) {
	if pa == nil || nodeID == "" {
		return
	}
	pa["nodeId"] = nodeID
	if nodeName != "" {
		pa["nodeName"] = nodeName
	}
	ak, _ := pa["approvalKey"].(string)
	tid, _ := pa["threadId"].(string)
	if tid == "" {
		tid, _ = pa["cascadeId"].(string)
	}
	if tid == "" {
		tid = fallbackThreadID
	}
	if ak != "" {
		h.indexCodexApproval(ak, tid, nodeID)
	}
}

func stampAndIndexCodexThreadMap(h *Hub, td map[string]any, nodeID, nodeName string) {
	if td == nil || nodeID == "" {
		return
	}
	td["nodeId"] = nodeID
	if nodeName != "" {
		td["nodeName"] = nodeName
	}
	tid, _ := td["id"].(string)
	if tid == "" {
		tid, _ = td["cascadeId"].(string)
	}
	rawTID := rawCodexThreadID(tid)
	if rawTID != "" {
		h.indexCodexThread(rawTID, nodeID)
	}
	if cwd, _ := td["cwd"].(string); strings.TrimSpace(cwd) != "" {
		h.indexWorkspaceObserved(cwd, nodeID)
	}
	if rawApprovals, ok := td["pendingApprovals"].([]any); ok {
		for _, item := range rawApprovals {
			if pa, ok := item.(map[string]any); ok {
				stampAndIndexCodexApprovalMap(h, pa, rawTID, nodeID, nodeName)
			}
		}
	}
}

func codexThreadSortTimestampMs(td map[string]any) int64 {
	for _, key := range []string{"updatedAt", "createdAt"} {
		v, exists := td[key]
		if !exists || v == nil {
			continue
		}
		switch tv := v.(type) {
		case float64:
			n := int64(tv)
			if n > 0 && n < 1_000_000_000_000 {
				return n * 1000
			}
			return n
		case int64:
			if tv > 0 && tv < 1_000_000_000_000 {
				return tv * 1000
			}
			return tv
		case json.Number:
			if n, err := tv.Int64(); err == nil && n > 0 {
				if n < 1_000_000_000_000 {
					return n * 1000
				}
				return n
			}
		case string:
			s := strings.TrimSpace(tv)
			if s == "" {
				continue
			}
			if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
				if n < 1_000_000_000_000 {
					return n * 1000
				}
				return n
			}
			if parsed, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return parsed.UnixMilli()
			}
		}
	}
	return 0
}

func intFromAny(v any) int {
	switch tv := v.(type) {
	case float64:
		return int(tv)
	case int:
		return tv
	case int64:
		return int(tv)
	case json.Number:
		n, _ := tv.Int64()
		return int(n)
	default:
		return 0
	}
}

func boolFromAny(v any) bool {
	b, _ := v.(bool)
	return b
}

// handleCodexHubRoute handles all /gateway/codex/* endpoints in Hub mode:
//   - Multi-node aggregation with nodeId/nodeName tagging on GET /gateway/codex/threads and GET /gateway/codex/status
//   - Explicit ?node= (404 unknown, 503 disabled/offline, zero fallback to default node) + approvalIndex/cascadeIndex routing
//   - Scoped /gateway/codex/ws?node=<id> bridge & unscoped multi-node WS fan-in with stamped nodeId/nodeName
func (h *Hub) handleCodexHubRoute(w http.ResponseWriter, r *http.Request, local http.Handler) {
	path := r.URL.Path
	if path == "/gateway/codex/ws" {
		h.handleCodexWS(w, r, local)
		return
	}

	bodyBytes, rawMap, ok := h.readAndValidateHubBody(w, r, maxHubJSONBodyBytes, true)
	if !ok {
		return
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
	if bodyModified && rawMap != nil {
		if patched, mErr := json.Marshal(rawMap); mErr == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}
	cleanQuery := q.Encode()
	if queryModified {
		r.URL.RawQuery = cleanQuery
	}
	explicitNodeID := ""
	if len(explicitTargets) == 1 {
		explicitNodeID = explicitTargets[0]
	}

	switch {
	case path == "/gateway/codex/task-reads" && (r.Method == http.MethodGet || r.Method == http.MethodPut):
		if explicitNodeID == "" && !h.opts.Headless && local != nil {
			code, hdr, respBody, _, _, _ := h.executeCodexNodeHTTP(r.Context(), r, local, false, NodeConfig{}, r.URL.Path, cleanQuery, bodyBytes, h.listTimeout)
			if r.Method == http.MethodPut && code >= 200 && code < 300 {
				h.BumpEvents()
			}
			writeStampedCodexResponse(w, code, hdr, respBody)
			return
		}
		h.handleCodexDefaultRoute(w, r, local, explicitNodeID, cleanQuery, bodyBytes)
		return

	case path == "/gateway/codex/status" && r.Method == http.MethodGet:
		h.handleCodexStatusRoute(w, r, local, explicitNodeID, cleanQuery)
		return

	case path == "/gateway/codex/projects" && r.Method == http.MethodGet && explicitNodeID == "" && h.isMultiNode():
		h.handleCodexProjectsList(w, r, local, cleanQuery)
		return

	case path == "/gateway/codex/threads" && r.Method == http.MethodGet:
		h.handleCodexThreadsListRoute(w, r, local, explicitNodeID, cleanQuery)
		return

	case path == "/gateway/codex/threads" && r.Method == http.MethodPost:
		h.handleCodexThreadStartRoute(w, r, local, explicitNodeID, cleanQuery, bodyBytes, rawMap)
		return

	case strings.HasPrefix(path, "/gateway/codex/threads/"):
		h.handleCodexThreadScopedRoute(w, r, local, explicitNodeID, cleanQuery, bodyBytes)
		return

	case strings.HasPrefix(path, "/gateway/codex/approvals/"):
		h.handleCodexApprovalRoute(w, r, local, explicitNodeID, cleanQuery, bodyBytes)
		return

	default:
		// /gateway/codex/models, /gateway/codex/takeover, etc.
		h.handleCodexDefaultRoute(w, r, local, explicitNodeID, cleanQuery, bodyBytes)
		return
	}
}

func (h *Hub) executeCodexNodeHTTP(
	ctx context.Context,
	r *http.Request,
	local http.Handler,
	useRemote bool,
	remoteNode NodeConfig,
	reqPath string,
	rawQuery string,
	bodyBytes []byte,
	timeout time.Duration,
) (statusCode int, respHeader http.Header, respBody []byte, ownerNodeID string, ownerNodeName string, transportErr error) {
	if !useRemote {
		if h.opts.Headless || local == nil {
			return http.StatusServiceUnavailable, nil, nil, LocalNodeID, h.localNodeDisplayName(), errors.New("local node unavailable")
		}
		localReq := cloneLocalRequest(r, bodyBytes)
		localReq.URL.Path = reqPath
		localReq.URL.RawQuery = rawQuery
		if timeout > 0 {
			cctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			localReq = localReq.WithContext(cctx)
		}
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, localReq)
		if rec.Body.Len() > maxHubCodexBodyBytes {
			return http.StatusBadGateway, nil, codexResponseTooLargeJSON(), LocalNodeID, h.localNodeDisplayName(), nil
		}
		return rec.Code, rec.Header(), rec.Body.Bytes(), LocalNodeID, h.localNodeDisplayName(), nil
	}

	if remoteNode.ConfigRevision > 0 && !h.proofMatchesCurrentNode(proofFromNodeConfig(remoteNode)) {
		errPayload, _ := json.Marshal(map[string]string{
			"error": fmt.Sprintf("target node %s configuration changed before request dispatch; retry request", remoteNode.ID),
		})
		hdr := make(http.Header)
		hdr.Set("Content-Type", "application/json; charset=utf-8")
		return http.StatusConflict, hdr, errPayload, remoteNode.ID, remoteNode.Name, nil
	}

	client := h.rpcClient
	cctx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		cctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	targetURL, err := buildNodeURL(remoteNode.BaseURL, reqPath, rawQuery)
	if err != nil {
		return http.StatusServiceUnavailable, nil, nil, remoteNode.ID, remoteNode.Name, err
	}
	var reader io.Reader
	if bodyBytes != nil {
		reader = bytes.NewReader(bodyBytes)
	}
	outReq, err := http.NewRequestWithContext(cctx, r.Method, targetURL, reader)
	if err != nil {
		return http.StatusServiceUnavailable, nil, nil, remoteNode.ID, remoteNode.Name, err
	}
	h.applyNodeHeaders(outReq.Header, r.Header, remoteNode)
	if bodyBytes != nil {
		outReq.ContentLength = int64(len(bodyBytes))
		outReq.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
		if outReq.Header.Get("Content-Type") == "" {
			outReq.Header.Set("Content-Type", "application/json")
		}
	}
	resp, err := client.Do(outReq)
	if err != nil {
		h.markNodeError(remoteNode.ID, err)
		return http.StatusServiceUnavailable, nil, nil, remoteNode.ID, remoteNode.Name, err
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxHubCodexBodyBytes+1))
	if readErr != nil {
		h.markNodeError(remoteNode.ID, readErr)
		return http.StatusServiceUnavailable, nil, nil, remoteNode.ID, remoteNode.Name, readErr
	}
	if len(data) > maxHubCodexBodyBytes {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return http.StatusBadGateway, nil, codexResponseTooLargeJSON(), remoteNode.ID, remoteNode.Name, nil
	}
	return resp.StatusCode, resp.Header, data, remoteNode.ID, remoteNode.Name, nil
}

func writeStampedCodexResponse(w http.ResponseWriter, code int, hdr http.Header, body []byte) {
	if hdr != nil {
		copyResponseHeaders(w.Header(), hdr, true)
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func (h *Hub) stampCodexThreadEnvelopeBytes(body []byte, nodeID, nodeName string) []byte {
	var env map[string]any
	if json.Unmarshal(body, &env) != nil || env == nil {
		return body
	}
	changed := false
	if td, ok := env["thread"].(map[string]any); ok && td != nil {
		stampAndIndexCodexThreadMap(h, td, nodeID, nodeName)
		changed = true
	}
	if rawThreads, ok := env["threads"].([]any); ok {
		for _, item := range rawThreads {
			if td, ok := item.(map[string]any); ok && td != nil {
				stampAndIndexCodexThreadMap(h, td, nodeID, nodeName)
				changed = true
			}
		}
	}
	if pa, ok := env["approval"].(map[string]any); ok && pa != nil {
		stampAndIndexCodexApprovalMap(h, pa, "", nodeID, nodeName)
		changed = true
	}
	if rawApprovals, ok := env["pendingApprovals"].([]any); ok {
		for _, item := range rawApprovals {
			if pa, ok := item.(map[string]any); ok && pa != nil {
				stampAndIndexCodexApprovalMap(h, pa, "", nodeID, nodeName)
				changed = true
			}
		}
	}
	if !changed {
		return body
	}
	out, err := json.Marshal(env)
	if err != nil {
		return body
	}
	return out
}

func (h *Hub) handleCodexStatusRoute(w http.ResponseWriter, r *http.Request, local http.Handler, explicitNodeID, cleanQuery string) {
	if explicitNodeID != "" {
		remoteNode, useRemote, errStatus, errMsg := h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		code, hdr, body, _, _, tErr := h.executeCodexNodeHTTP(r.Context(), r, local, useRemote, remoteNode, r.URL.Path, cleanQuery, nil, h.probeTimeout)
		if tErr != nil {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", explicitNodeID, tErr))
			return
		}
		writeStampedCodexResponse(w, code, hdr, body)
		return
	}

	if !h.isMultiNode() {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	statusMap, ok := h.collectAggregatedCodexStatus(r.Context(), local)
	if !ok {
		writeJSONError(w, http.StatusServiceUnavailable, "no available Codex node on Hub")
		return
	}
	writeJSON(w, http.StatusOK, statusMap)
}

func (h *Hub) collectAggregatedCodexStatus(ctx context.Context, local http.Handler) (map[string]any, bool) {
	remoteNodes := h.enabledCodexRemoteNodes()
	includeLocal := !h.opts.Headless && local != nil

	type statusItem struct {
		nodeID   string
		nodeName string
		data     map[string]any
		ok       bool
	}

	total := len(remoteNodes)
	if includeLocal {
		total++
	}
	if total == 0 {
		return nil, false
	}
	results := make([]statusItem, total)
	var wg sync.WaitGroup
	slot := 0

	if includeLocal {
		localSlot := slot
		slot++
		wg.Add(1)
		go func() {
			defer wg.Done()
			lctx, cancel := context.WithTimeout(ctx, h.probeTimeout)
			defer cancel()
			req, err := http.NewRequestWithContext(lctx, http.MethodGet, "/gateway/codex/status", nil)
			if err != nil {
				return
			}
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				return
			}
			var m map[string]any
			if json.Unmarshal(rec.Body.Bytes(), &m) == nil && m != nil {
				results[localSlot] = statusItem{nodeID: LocalNodeID, nodeName: h.localNodeDisplayName(), data: m, ok: true}
			}
		}()
	}

	for _, n := range remoteNodes {
		remoteSlot := slot
		slot++
		wg.Add(1)
		go func(idx int, node NodeConfig) {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, h.probeTimeout)
			defer cancel()
			code, _, body, err := h.doNodeRequest(pctx, h.probeClient, node, http.MethodGet, "/gateway/codex/status", "", nil, "")
			if err != nil || code != http.StatusOK {
				return
			}
			var m map[string]any
			if json.Unmarshal(body, &m) == nil && m != nil {
				results[idx] = statusItem{nodeID: node.ID, nodeName: node.Name, data: m, ok: true}
			}
		}(remoteSlot, n)
	}
	wg.Wait()

	var base map[string]any
	anyOK := false
	anyEnabled := false
	anyHealthy := false
	anyConnected := false
	totalApprovals := 0
	totalActiveTurns := 0
	totalLoadedThreads := 0

	for _, res := range results {
		if !res.ok || res.data == nil {
			continue
		}
		anyOK = true
		if base == nil || (!boolFromAny(base["healthy"]) && boolFromAny(res.data["healthy"])) {
			cp := make(map[string]any, len(res.data))
			for k, v := range res.data {
				cp[k] = v
			}
			base = cp
		}
		if boolFromAny(res.data["enabled"]) {
			anyEnabled = true
		}
		if boolFromAny(res.data["healthy"]) {
			anyHealthy = true
		}
		if boolFromAny(res.data["connected"]) {
			anyConnected = true
		}
		totalApprovals += intFromAny(res.data["pendingApprovalsCount"])
		totalActiveTurns += intFromAny(res.data["activeTurnsCount"])
		totalLoadedThreads += intFromAny(res.data["loadedThreadsCount"])
		if rawApprovals, ok := res.data["pendingApprovals"].([]any); ok {
			for _, item := range rawApprovals {
				if pa, ok := item.(map[string]any); ok {
					stampAndIndexCodexApprovalMap(h, pa, "", res.nodeID, res.nodeName)
				}
			}
		}
	}

	if !anyOK {
		return map[string]any{
			"enabled":               false,
			"healthy":               false,
			"connected":             false,
			"state":                 "disconnected",
			"pendingApprovalsCount": 0,
			"activeTurnsCount":      0,
		}, true
	}

	base["enabled"] = anyEnabled
	base["healthy"] = anyHealthy
	base["connected"] = anyConnected
	base["pendingApprovalsCount"] = totalApprovals
	base["activeTurnsCount"] = totalActiveTurns
	if totalLoadedThreads > 0 || base["loadedThreadsCount"] != nil {
		base["loadedThreadsCount"] = totalLoadedThreads
	}
	if anyHealthy {
		base["state"] = "ready"
	}
	return base, true
}

func (h *Hub) handleCodexThreadsListRoute(w http.ResponseWriter, r *http.Request, local http.Handler, explicitNodeID, cleanQuery string) {
	if explicitNodeID != "" {
		remoteNode, useRemote, errStatus, errMsg := h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		code, hdr, body, ownerID, ownerName, tErr := h.executeCodexNodeHTTP(r.Context(), r, local, useRemote, remoteNode, r.URL.Path, cleanQuery, nil, h.listTimeout)
		if tErr != nil {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", explicitNodeID, tErr))
			return
		}
		if code == http.StatusOK {
			body = h.stampCodexThreadEnvelopeBytes(body, ownerID, ownerName)
		}
		writeStampedCodexResponse(w, code, hdr, body)
		return
	}

	if !h.isMultiNode() {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		code, hdr, body, ownerID, ownerName, _ := h.executeCodexNodeHTTP(r.Context(), r, local, false, NodeConfig{}, r.URL.Path, cleanQuery, nil, h.listTimeout)
		if code == http.StatusOK {
			body = h.stampCodexThreadEnvelopeBytes(body, ownerID, ownerName)
		}
		writeStampedCodexResponse(w, code, hdr, body)
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	// A display filter must not reduce the node set for write ownership probes.
	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation() && local != nil

	type threadsRes struct {
		nodeID   string
		nodeName string
		threads  []map[string]any
	}

	var results []threadsRes
	var failedNodes []string
	var mu sync.Mutex
	var wg sync.WaitGroup

	record := func(nodeID, name string, code int, headers http.Header, body []byte, err error) {
		threads, _, disabled, valid := parseValidCodexThreadsListProbeResponse(code, body)
		if disabled {
			// An explicitly disabled engine has no rows to keep from the previous snapshot.
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil || !valid || len(body) > maxHubCodexBodyBytes || headers.Get(HeaderHubPartialNodes) != "" {
			failedNodes = append(failedNodes, nodeID)
			return
		}
		results = append(results, threadsRes{nodeID: nodeID, nodeName: name, threads: threads})
	}
	if includeLocal {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, headers, body, _, _, err := h.executeCodexNodeHTTP(r.Context(), r, local, false, NodeConfig{}, "/gateway/codex/threads", cleanQuery, nil, h.listTimeout)
			record(LocalNodeID, h.localNodeDisplayName(), code, headers, body, err)
		}()
	}

	remoteListTimeout := h.listTimeout
	rawRefresh := strings.TrimSpace(r.URL.Query().Get("refresh"))
	forceRefresh := rawRefresh == "1" || strings.EqualFold(rawRefresh, "true")
	if !forceRefresh && remoteListTimeout > 1500*time.Millisecond {
		fastBudget := min(max(h.probeTimeout, 1000*time.Millisecond), 1200*time.Millisecond)
		if fastBudget < remoteListTimeout {
			remoteListTimeout = fastBudget
		}
	}

	for _, n := range remoteNodes {
		if !nodeSupportsEngine(n, "chatgpt") {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			lctx, cancel := context.WithTimeout(r.Context(), remoteListTimeout)
			defer cancel()
			code, headers, body, err := h.doNodeRequest(lctx, h.listClient, node, http.MethodGet, "/gateway/codex/threads", cleanQuery, nil, "")
			if !h.proofMatchesCurrentNode(proofFromNodeConfig(node)) {
				record(node.ID, node.Name, 0, nil, nil, nil)
				return
			}
			if err != nil {
				h.markNodeError(node.ID, err)
			}
			record(node.ID, node.Name, code, headers, body, err)
		}(n)
	}
	wg.Wait()

	if len(results) == 0 {
		writeJSONError(w, http.StatusServiceUnavailable, "no available Codex nodes reachable")
		return
	}

	merged := make([]map[string]any, 0, 32)
	for _, res := range results {
		for _, td := range res.threads {
			if td == nil {
				continue
			}
			stampAndIndexCodexThreadMap(h, td, res.nodeID, res.nodeName)
			merged = append(merged, td)
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		ti := codexThreadSortTimestampMs(merged[i])
		tj := codexThreadSortTimestampMs(merged[j])
		if ti != tj {
			return ti > tj
		}
		idi, _ := merged[i]["id"].(string)
		idj, _ := merged[j]["id"].(string)
		return idi < idj
	})
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}

	response := map[string]any{"threads": merged}
	if len(failedNodes) > 0 {
		sort.Strings(failedNodes)
		w.Header().Set(HeaderHubPartialNodes, strings.Join(failedNodes, ","))
		// Relay clients may only see the JSON envelope, not the response headers.
		response["partialNodes"] = failedNodes
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Hub) verifyCodexWorkspaceOwnersClusterWide(ctx context.Context, rawCwd string, local http.Handler) (owners []nodeOwnershipProof, hadUnreachable bool, hadUnexhaustedPagination bool) {
	normTarget := normalizeWorkspaceKey(rawCwd)
	if normTarget == "" {
		return nil, false, false
	}
	const maxPages = 10

	var mu sync.Mutex
	foundMap := make(map[string]nodeOwnershipProof)

	checkNode := func(nodeID, nodeName string, remote *NodeConfig) {
		proof := proofFromLocalNode()
		if remote != nil {
			proof = proofFromNodeConfig(*remote)
		}
		matched := false
		// 1. Check /gateway/projects on this node
		{
			code, body, err := h.ownershipProbe(ctx, local, remote, "/gateway/projects", "", nil)
			if err != nil {
				if remote != nil {
					h.markNodeError(remote.ID, err)
				}
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			items, validProjects := parseValidProjectsProbeResponse(code, body)
			if !validProjects {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			stillCurrent := remote == nil || h.proofMatchesCurrentNode(proof)
			for _, item := range items {
				if stillCurrent {
					if item.URI != "" {
						h.indexWorkspaceObserved(item.URI, nodeID)
					} else if item.Path != "" {
						h.indexWorkspaceObserved(item.Path, nodeID)
					}
					if item.ID != "" {
						h.indexProjectID(item.ID, nodeID)
					}
				}
				for _, root := range []string{normalizeWorkspaceKey(item.URI), normalizeWorkspaceKey(item.Path)} {
					if workspaceTargetMatchesRoot(normTarget, root) {
						matched = true
					}
				}
			}
			if !matched && !stillCurrent {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
		}

		if matched {
			mu.Lock()
			foundMap[nodeID] = proof
			mu.Unlock()
			return
		}

		// 2. Also paginate /gateway/codex/threads?limit=100 to inspect thread cwds on this node
		cursor := ""
		seenCursors := make(map[string]bool)
		for page := 0; page < maxPages; page++ {
			qStr := "limit=100"
			if cursor != "" {
				qStr += "&cursor=" + url.QueryEscape(cursor)
			}
			code, body, err := h.ownershipProbe(ctx, local, remote, "/gateway/codex/threads", qStr, nil)
			if err != nil {
				if remote != nil {
					h.markNodeError(remote.ID, err)
				}
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			threads, next, engineAbsent, validList := parseValidCodexThreadsListProbeResponse(code, body)
			if !validList {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			stillCurrent := remote == nil || h.proofMatchesCurrentNode(proof)
			if engineAbsent {
				if !stillCurrent {
					mu.Lock()
					hadUnreachable = true
					mu.Unlock()
				}
				return
			}
			for _, td := range threads {
				if td == nil {
					continue
				}
				if stillCurrent {
					stampAndIndexCodexThreadMap(h, td, nodeID, nodeName)
				}
				if _, rawTdCwd, hasCwd := mapLookupFold(td, "cwd"); hasCwd {
					if tdCwd, _ := rawTdCwd.(string); strings.TrimSpace(tdCwd) != "" {
						if workspaceTargetMatchesRoot(normTarget, normalizeWorkspaceKey(tdCwd)) {
							matched = true
						}
					}
				}
			}
			if matched {
				mu.Lock()
				foundMap[nodeID] = proof
				mu.Unlock()
				return
			}
			if !stillCurrent {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			if next == "" {
				return
			}
			if seenCursors[next] || page == maxPages-1 {
				mu.Lock()
				hadUnexhaustedPagination = true
				mu.Unlock()
				return
			}
			seenCursors[next] = true
			cursor = next
		}
	}

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkNode(LocalNodeID, h.localNodeDisplayName(), nil)
		}()
	}
	for _, n := range h.enabledCodexRemoteNodes() {
		nodeCopy := n
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkNode(nodeCopy.ID, nodeCopy.Name, &nodeCopy)
		}()
	}
	wg.Wait()

	if len(foundMap) == 0 {
		return nil, hadUnreachable, hadUnexhaustedPagination
	}
	keys := make([]string, 0, len(foundMap))
	for nid := range foundMap {
		keys = append(keys, nid)
	}
	sort.Strings(keys)
	out := make([]nodeOwnershipProof, 0, len(keys))
	for _, nid := range keys {
		out = append(out, foundMap[nid])
	}
	return out, hadUnreachable, hadUnexhaustedPagination
}

func (h *Hub) handleCodexThreadStartRoute(
	w http.ResponseWriter,
	r *http.Request,
	local http.Handler,
	explicitNodeID, cleanQuery string,
	bodyBytes []byte,
	rawMap map[string]any,
) {
	revision := h.store.routingRevision()
	if selErr := validateConsistentRepoWorkspaceSelectors(r.URL.Query(), rawMap); selErr != nil {
		writeJSONError(w, http.StatusBadRequest, selErr.Error())
		return
	}

	var remoteNode NodeConfig
	useRemote := false

	if explicitNodeID != "" {
		var errStatus int
		var errMsg string
		remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
	} else {
		remoteNodes := h.enabledCodexRemoteNodes()
		hasLocal := !h.opts.Headless && local != nil
		totalCodexNodes := len(remoteNodes)
		if hasLocal {
			totalCodexNodes++
		}
		if totalCodexNodes == 0 {
			writeJSONError(w, http.StatusServiceUnavailable, "no available active node in headless hub mode")
			return
		}
		if totalCodexNodes == 1 {
			if !hasLocal {
				remoteNode = remoteNodes[0]
				useRemote = true
			}
		} else {
			cwd := ""
			if rawMap != nil {
				for _, k := range []string{"cwd", "workspaceUri", "workspacePath", "repoPath", "repoUri", "path"} {
					if _, rawV, has := mapLookupFold(rawMap, k); has {
						if v, _ := rawV.(string); strings.TrimSpace(v) != "" {
							cwd = strings.TrimSpace(v)
							break
						}
					}
				}
			}
			if cwd == "" {
				q := r.URL.Query()
				for _, k := range []string{"cwd", "workspaceUri", "workspacePath", "repoPath", "repoUri", "path"} {
					_, vals := queryValuesFold(q, k)
					for _, v := range vals {
						if strings.TrimSpace(v) != "" {
							cwd = strings.TrimSpace(v)
							break
						}
					}
					if cwd != "" {
						break
					}
				}
			}
			if cwd == "" {
				writeJSONError(w, http.StatusConflict, "target node must be specified explicitly when creating a Codex thread in multi-node Hub mode")
				return
			}
			if cached := h.lookupWorkspaceNodes(cwd); len(cached) > 1 {
				writeJSONError(w, http.StatusConflict, "ambiguous cwd exists on multiple nodes; specify target node explicitly")
				return
			}
			liveOwners, hadUnreachable, hadUnexhausted := h.verifyCodexWorkspaceOwnersClusterWide(r.Context(), cwd, local)
			if len(liveOwners) > 1 {
				writeJSONError(w, http.StatusConflict, "ambiguous cwd exists on multiple nodes; specify target node explicitly")
				return
			}
			if hadUnreachable || hadUnexhausted {
				writeJSONError(w, http.StatusServiceUnavailable, "unable to verify unique cwd ownership across Codex nodes (one or more nodes unreachable or pagination incomplete)")
				return
			}
			if len(liveOwners) != 1 {
				writeJSONError(w, http.StatusConflict, "target node must be specified explicitly when creating a Codex thread in multi-node Hub mode")
				return
			}
			var errStatus int
			var errMsg string
			remoteNode, useRemote, errStatus, errMsg = h.resolveProvenCodexTargetNode(liveOwners[0], local)
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		}
	}

	if explicitNodeID == "" && r.Method != http.MethodGet && !h.checkRoutingRevision(w, revision) {
		return
	}
	code, hdr, respBody, ownerID, ownerName, tErr := h.executeCodexNodeHTTP(r.Context(), r, local, useRemote, remoteNode, r.URL.Path, cleanQuery, bodyBytes, 0)
	if tErr != nil {
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", ownerID, tErr))
		return
	}
	if code >= 200 && code < 300 {
		var env struct {
			Thread struct {
				ID string `json:"id"`
			} `json:"thread"`
		}
		if json.Unmarshal(respBody, &env) == nil && env.Thread.ID != "" {
			h.clearCodexThreadArchivedOnNode(env.Thread.ID, ownerID)
		}
		respBody = h.stampCodexThreadEnvelopeBytes(respBody, ownerID, ownerName)
		h.BumpEvents()
	}
	writeStampedCodexResponse(w, code, hdr, respBody)
}

func (h *Hub) verifyCodexThreadOwnersClusterWide(ctx context.Context, rawTID string, isWrite bool, local http.Handler) (owners []nodeOwnershipProof, hadUnreachable bool) {
	rawTID = rawCodexThreadID(rawTID)
	if rawTID == "" {
		return nil, false
	}
	detailPath := "/gateway/codex/threads/" + url.PathEscape(rawTID)

	var mu sync.Mutex
	foundMap := make(map[string]nodeOwnershipProof)

	checkNode := func(nodeID, nodeName string, remote *NodeConfig) {
		if h.isCodexThreadArchivedOnNode(rawTID, nodeID) {
			return
		}
		proof := proofFromLocalNode()
		if remote != nil {
			proof = proofFromNodeConfig(*remote)
		}
		code, body, err := h.ownershipProbe(ctx, local, remote, "/gateway/codex/threads", "limit=100", nil)
		if err != nil {
			if remote != nil {
				h.markNodeError(remote.ID, err)
			}
			mu.Lock()
			hadUnreachable = true
			mu.Unlock()
			return
		}
		threads, nextCursor, engineAbsent, validList := parseValidCodexThreadsListProbeResponse(code, body)
		if !validList {
			mu.Lock()
			hadUnreachable = true
			mu.Unlock()
			return
		}
		stillCurrent := remote == nil || h.proofMatchesCurrentNode(proof)
		if engineAbsent {
			if !stillCurrent {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
			}
			return
		}

		matchedInList := false
		for _, td := range threads {
			if td == nil {
				continue
			}
			if stillCurrent {
				stampAndIndexCodexThreadMap(h, td, nodeID, nodeName)
			}
			tid, _ := td["id"].(string)
			if tid == "" {
				tid, _ = td["cascadeId"].(string)
			}
			if rawCodexThreadID(tid) == rawTID && !h.isCodexThreadArchivedOnNode(rawTID, nodeID) {
				matchedInList = true
			}
		}
		if matchedInList {
			mu.Lock()
			foundMap[nodeID] = proof
			mu.Unlock()
			return
		}
		if !stillCurrent {
			mu.Lock()
			hadUnreachable = true
			mu.Unlock()
			return
		}
		if !isWrite && nextCursor == "" {
			return
		}

		// Probe single-thread detail endpoint when list was truncated (nextCursor != "") or on any write
		// so paginated/unlisted threads on other online nodes can never be missed.
		dCode, dBody, dErr := h.ownershipProbe(ctx, local, remote, detailPath, "", nil)
		if dErr != nil {
			if remote != nil {
				h.markNodeError(remote.ID, dErr)
			}
			mu.Lock()
			hadUnreachable = true
			mu.Unlock()
			return
		}
		_, _, absent, validDetail := parseValidCodexThreadDetailProbeResponse(dCode, dBody, rawTID)
		// Older gateways have no detail route. Only a complete, validated
		// listing can establish absence in that case. Never use this fallback
		// on a truncated page or for a structured routing error.
		if !validDetail && nextCursor == "" && dCode == http.StatusNotFound && bytes.Equal(bytes.TrimSpace(dBody), []byte("404 page not found")) {
			absent, validDetail = true, true
		}
		if !validDetail {
			mu.Lock()
			hadUnreachable = true
			mu.Unlock()
			return
		}
		stillCurrent = remote == nil || h.proofMatchesCurrentNode(proof)
		if !absent {
			if stillCurrent {
				h.indexCodexThread(rawTID, nodeID)
				_ = h.stampCodexThreadEnvelopeBytes(dBody, nodeID, nodeName)
			}
			mu.Lock()
			foundMap[nodeID] = proof
			mu.Unlock()
			return
		}
		if !stillCurrent {
			mu.Lock()
			hadUnreachable = true
			mu.Unlock()
		}
	}

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkNode(LocalNodeID, h.localNodeDisplayName(), nil)
		}()
	}
	for _, n := range h.enabledCodexRemoteNodes() {
		nodeCopy := n
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkNode(nodeCopy.ID, nodeCopy.Name, &nodeCopy)
		}()
	}
	wg.Wait()

	if !isWrite && len(foundMap) == 0 && !hadUnreachable {
		probed, probeFail := h.probeCodexThreadOwners(ctx, rawTID, local)
		for _, pf := range probed {
			if !h.isCodexThreadArchivedOnNode(rawTID, pf.NodeID) {
				foundMap[pf.NodeID] = pf
			}
		}
		if probeFail {
			hadUnreachable = true
		}
	}

	if len(foundMap) == 0 {
		return nil, hadUnreachable
	}
	keys := make([]string, 0, len(foundMap))
	for nid := range foundMap {
		keys = append(keys, nid)
	}
	sort.Strings(keys)
	out := make([]nodeOwnershipProof, 0, len(keys))
	for _, nid := range keys {
		out = append(out, foundMap[nid])
	}
	return out, hadUnreachable
}

func (h *Hub) verifyCodexApprovalOwnersClusterWide(ctx context.Context, approvalKey string, local http.Handler) (owners []nodeOwnershipProof, hadUnreachable bool, hadUnexhaustedPagination bool) {
	approvalKey = strings.TrimSpace(approvalKey)
	if approvalKey == "" {
		return nil, false, false
	}
	const maxPages = 10

	var mu sync.Mutex
	foundMap := make(map[string]nodeOwnershipProof)

	checkNode := func(nodeID, nodeName string, remote *NodeConfig) {
		proof := proofFromLocalNode()
		if remote != nil {
			proof = proofFromNodeConfig(*remote)
		}
		var pendingThreadIDs []string
		seenThreads := make(map[string]bool)
		matched := false
		nodeUnexhausted := false

		cursor := ""
		seenCursors := make(map[string]bool)
		for page := 0; page < maxPages; page++ {
			qStr := "limit=100"
			if cursor != "" {
				qStr += "&cursor=" + url.QueryEscape(cursor)
			}
			code, body, err := h.ownershipProbe(ctx, local, remote, "/gateway/codex/threads", qStr, nil)
			if err != nil {
				if remote != nil {
					h.markNodeError(remote.ID, err)
				}
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			threads, next, engineAbsent, validList := parseValidCodexThreadsListProbeResponse(code, body)
			if !validList {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			stillCurrent := remote == nil || h.proofMatchesCurrentNode(proof)
			if engineAbsent {
				if !stillCurrent {
					mu.Lock()
					hadUnreachable = true
					mu.Unlock()
				}
				return
			}
			for _, td := range threads {
				if td == nil {
					continue
				}
				if stillCurrent {
					stampAndIndexCodexThreadMap(h, td, nodeID, nodeName)
				}
				tid, _ := td["id"].(string)
				if tid == "" {
					tid, _ = td["cascadeId"].(string)
				}
				rawTID := rawCodexThreadID(tid)
				if rawTID == "" || h.isCodexThreadArchivedOnNode(rawTID, nodeID) {
					continue
				}
				if rawApprovals, ok := td["pendingApprovals"].([]any); ok {
					for _, item := range rawApprovals {
						if pa, ok := item.(map[string]any); ok {
							if _, rawAK, hasAK := mapLookupFold(pa, "approvalKey"); hasAK {
								if ak, _ := rawAK.(string); strings.TrimSpace(ak) == approvalKey {
									matched = true
								}
							}
						}
					}
				}
				if boolFromAny(td["hasPendingApproval"]) && !seenThreads[rawTID] {
					seenThreads[rawTID] = true
					pendingThreadIDs = append(pendingThreadIDs, rawTID)
				}
			}
			if !matched && !stillCurrent {
				mu.Lock()
				hadUnreachable = true
				mu.Unlock()
				return
			}
			if next == "" {
				break
			}
			if seenCursors[next] || page == maxPages-1 {
				nodeUnexhausted = true
				break
			}
			seenCursors[next] = true
			cursor = next
		}

		if matched {
			mu.Lock()
			foundMap[nodeID] = proof
			mu.Unlock()
			return
		}

		for _, rawTID := range pendingThreadIDs {
			detailPath := "/gateway/codex/threads/" + url.PathEscape(rawTID)
			cursor := ""
			visited := make(map[string]bool)
			for {
				if visited[cursor] || len(visited) >= maxPages {
					nodeUnexhausted = true
					break
				}
				visited[cursor] = true
				q := ""
				if cursor != "" {
					q = "approvalsCursor=" + url.QueryEscape(cursor)
				}
				code, body, err := h.ownershipProbe(ctx, local, remote, detailPath, q, nil)
				td, approvals, absent, valid := parseValidCodexThreadDetailProbeResponse(code, body, rawTID)
				if err != nil || !valid || !h.proofMatchesCurrentNode(proof) || (absent && cursor != "") || (!absent && td["hasPendingApproval"] == true && len(approvals) == 0) {
					mu.Lock()
					hadUnreachable = true
					mu.Unlock()
					return
				}
				if absent {
					break
				}
				for _, pa := range approvals {
					stampAndIndexCodexApprovalMap(h, pa, rawTID, nodeID, nodeName)
					if pa["approvalKey"] == approvalKey {
						mu.Lock()
						foundMap[nodeID] = proof
						mu.Unlock()
						return
					}
				}
				cursor, _ = td["nextApprovalsCursor"].(string)
				if cursor == "" {
					break
				}
			}
		}

		if nodeUnexhausted {
			mu.Lock()
			hadUnexhaustedPagination = true
			mu.Unlock()
		}
	}

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkNode(LocalNodeID, h.localNodeDisplayName(), nil)
		}()
	}
	for _, n := range h.enabledCodexRemoteNodes() {
		nodeCopy := n
		wg.Add(1)
		go func() {
			defer wg.Done()
			checkNode(nodeCopy.ID, nodeCopy.Name, &nodeCopy)
		}()
	}
	wg.Wait()

	if len(foundMap) == 0 {
		return nil, hadUnreachable, hadUnexhaustedPagination
	}
	keys := make([]string, 0, len(foundMap))
	for nid := range foundMap {
		keys = append(keys, nid)
	}
	sort.Strings(keys)
	out := make([]nodeOwnershipProof, 0, len(keys))
	for _, nid := range keys {
		out = append(out, foundMap[nid])
	}
	return out, hadUnreachable, hadUnexhaustedPagination
}

func (h *Hub) handleCodexThreadScopedRoute(
	w http.ResponseWriter,
	r *http.Request,
	local http.Handler,
	explicitNodeID, cleanQuery string,
	bodyBytes []byte,
) {
	revision := h.store.routingRevision()
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/gateway/codex/threads/"), "/")
	if rest == "" {
		writeJSONError(w, http.StatusNotFound, "thread_not_found")
		return
	}
	seg := strings.SplitN(rest, "/", 2)[0]
	rawTID := rawCodexThreadID(seg)
	cascadeID := prefixedCodexCascadeID(rawTID)

	var remoteNode NodeConfig
	useRemote := false

	if explicitNodeID != "" {
		var errStatus int
		var errMsg string
		remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
	} else {
		cachedOwners := h.lookupCascadeNodes(cascadeID)
		if len(cachedOwners) > 1 {
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous codex thread %s exists on multiple nodes; specify target node explicitly", rawTID))
			return
		}
		enabledRemotes := h.enabledCodexRemoteNodes()
		hasLocal := !h.opts.Headless && local != nil
		totalCodexNodes := len(enabledRemotes)
		if hasLocal {
			totalCodexNodes++
		}

		if totalCodexNodes > 1 || (len(cachedOwners) == 0 && (len(enabledRemotes) > 0 || h.opts.Headless)) {
			owners, hadUnreachable := h.verifyCodexThreadOwnersClusterWide(r.Context(), rawTID, r.Method != http.MethodGet, local)
			if len(owners) > 1 {
				writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous codex thread %s exists on multiple nodes; specify target node explicitly", rawTID))
				return
			}
			if hadUnreachable {
				writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("thread %s owner node unreachable", rawTID))
				return
			}
			if len(owners) == 0 {
				writeJSONError(w, http.StatusNotFound, "thread_not_found")
				return
			}
			var errStatus int
			var errMsg string
			remoteNode, useRemote, errStatus, errMsg = h.resolveProvenCodexTargetNode(owners[0], local)
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		} else if len(cachedOwners) == 1 {
			var errStatus int
			var errMsg string
			remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitCodexTargetNode(cachedOwners[0], local)
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		} else if h.isCascadePurged(cascadeID) {
			writeJSONError(w, http.StatusNotFound, "thread_not_found")
			return
		} else {
			if !h.ensureLocalTargetAvailable(w, local) {
				return
			}
		}
	}

	if explicitNodeID == "" && r.Method != http.MethodGet && !h.checkRoutingRevision(w, revision) {
		return
	}
	code, hdr, respBody, ownerID, ownerName, tErr := h.executeCodexNodeHTTP(r.Context(), r, local, useRemote, remoteNode, r.URL.Path, cleanQuery, bodyBytes, 0)
	if tErr != nil {
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", ownerID, tErr))
		return
	}
	if code >= 200 && code < 300 {
		respBody = h.stampCodexThreadEnvelopeBytes(respBody, ownerID, ownerName)
		if r.Method == http.MethodPost {
			if strings.HasSuffix(r.URL.Path, "/archive") {
				h.removeCodexThreadOwner(rawTID, ownerID)
			}
			h.BumpEvents()
		}
	}
	writeStampedCodexResponse(w, code, hdr, respBody)
}

func (h *Hub) handleCodexApprovalRoute(
	w http.ResponseWriter,
	r *http.Request,
	local http.Handler,
	explicitNodeID, cleanQuery string,
	bodyBytes []byte,
) {
	revision := h.store.routingRevision()
	approvalKey := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/gateway/codex/approvals/"))
	if approvalKey == "" {
		writeJSONError(w, http.StatusBadRequest, "missing_approval_key")
		return
	}

	var remoteNode NodeConfig
	useRemote := false

	if explicitNodeID != "" {
		var errStatus int
		var errMsg string
		remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
	} else {
		cachedOwners := h.lookupCodexApprovalNodes(approvalKey)
		if len(cachedOwners) > 1 {
			writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous codex approval %s matches multiple nodes; specify target node explicitly", approvalKey))
			return
		}
		enabledRemotes := h.enabledCodexRemoteNodes()
		hasLocal := !h.opts.Headless && local != nil
		totalCodexNodes := len(enabledRemotes)
		if hasLocal {
			totalCodexNodes++
		}

		if totalCodexNodes > 1 || (len(cachedOwners) == 0 && (len(enabledRemotes) > 0 || h.opts.Headless)) {
			owners, hadUnreachable, hadUnexhausted := h.verifyCodexApprovalOwnersClusterWide(r.Context(), approvalKey, local)
			if len(owners) > 1 {
				writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous codex approval %s matches multiple nodes; specify target node explicitly", approvalKey))
				return
			}
			if hadUnreachable || hadUnexhausted {
				writeJSONError(w, http.StatusServiceUnavailable, "approval owner node unreachable or pagination incomplete")
				return
			}
			if len(owners) == 0 {
				writeJSONError(w, http.StatusNotFound, "approval_not_found")
				return
			}
			var errStatus int
			var errMsg string
			remoteNode, useRemote, errStatus, errMsg = h.resolveProvenCodexTargetNode(owners[0], local)
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		} else if len(cachedOwners) == 1 {
			var errStatus int
			var errMsg string
			remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitCodexTargetNode(cachedOwners[0], local)
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		} else {
			if !h.ensureLocalTargetAvailable(w, local) {
				return
			}
		}
	}

	if explicitNodeID == "" && r.Method != http.MethodGet && !h.checkRoutingRevision(w, revision) {
		return
	}
	code, hdr, respBody, ownerID, ownerName, tErr := h.executeCodexNodeHTTP(r.Context(), r, local, useRemote, remoteNode, r.URL.Path, cleanQuery, bodyBytes, 0)
	if tErr != nil {
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", ownerID, tErr))
		return
	}
	if code >= 200 && code < 300 {
		if r.Method == http.MethodGet {
			respBody = h.stampCodexThreadEnvelopeBytes(respBody, ownerID, ownerName)
		} else {
			h.BumpEvents()
		}
	}
	writeStampedCodexResponse(w, code, hdr, respBody)
}

func (h *Hub) handleCodexDefaultRoute(
	w http.ResponseWriter,
	r *http.Request,
	local http.Handler,
	explicitNodeID, cleanQuery string,
	bodyBytes []byte,
) {
	if r.URL.Path == "/gateway/codex/takeover" && isHubGuestLANRequest(r) {
		writeJSONError(w, http.StatusForbidden, "guest_session_forbidden")
		return
	}
	if r.URL.Path == "/gateway/codex/settings" && r.Method != http.MethodGet && isHubGuestLANRequest(r) {
		writeJSONError(w, http.StatusForbidden, "guest_session_forbidden")
		return
	}
	nodeScopedWrite := r.Method != http.MethodGet && (strings.HasPrefix(r.URL.Path, "/gateway/codex/plugins") ||
		strings.HasPrefix(r.URL.Path, "/gateway/codex/automations") || strings.HasPrefix(r.URL.Path, "/gateway/codex/projects/"))
	if nodeScopedWrite && isHubGuestLANRequest(r) {
		writeJSONError(w, http.StatusForbidden, "guest_session_forbidden")
		return
	}

	var remoteNode NodeConfig
	useRemote := false

	if explicitNodeID != "" {
		var errStatus int
		var errMsg string
		remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
	} else {
		if r.URL.Path == "/gateway/codex/takeover" && h.isMultiNode() {
			writeJSONError(w, http.StatusConflict, "target node must be specified explicitly for /gateway/codex/takeover in multi-node Hub mode")
			return
		}
		if r.URL.Path == "/gateway/codex/settings" && r.Method != http.MethodGet && h.isMultiNode() {
			writeJSONError(w, http.StatusConflict, "target node must be specified explicitly for /gateway/codex/settings write in multi-node Hub mode")
			return
		}
		if nodeScopedWrite && h.isMultiNode() {
			writeJSONError(w, http.StatusConflict, "target node must be specified explicitly for write in multi-node Hub mode")
			return
		}
		remoteNode, useRemote = h.pickDefaultCodexTarget()
		if !useRemote && (h.opts.Headless || local == nil) {
			writeJSONError(w, http.StatusServiceUnavailable, "no available active node in headless hub mode")
			return
		}
	}

	code, hdr, respBody, ownerID, _, tErr := h.executeCodexNodeHTTP(r.Context(), r, local, useRemote, remoteNode, r.URL.Path, cleanQuery, bodyBytes, 0)
	if tErr != nil {
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", ownerID, tErr))
		return
	}
	// If unscoped GET /gateway/codex/models hit local node where Codex is disabled, fall back to first healthy remote Codex node.
	if explicitNodeID == "" && !useRemote && r.URL.Path == "/gateway/codex/models" && r.Method == http.MethodGet && code == http.StatusServiceUnavailable {
		for _, n := range h.enabledCodexRemoteNodes() {
			rCode, rHdr, rBody, _, _, rErr := h.executeCodexNodeHTTP(r.Context(), r, local, true, n, r.URL.Path, cleanQuery, nil, h.listTimeout)
			if rErr == nil && rCode == http.StatusOK {
				writeStampedCodexResponse(w, rCode, rHdr, rBody)
				return
			}
		}
	}
	writeStampedCodexResponse(w, code, hdr, respBody)
}

// =========================================================================
// Codex Real-Time WebSocket Routing & Multi-Node Fan-In (/gateway/codex/ws)
// =========================================================================

func (h *Hub) stampAndIndexCodexWSFrame(raw []byte, nodeID, nodeName string) ([]byte, string, map[string]any) {
	var frame map[string]any
	if json.Unmarshal(raw, &frame) != nil || frame == nil {
		return raw, "", nil
	}
	frame["nodeId"] = nodeID
	if nodeName != "" {
		frame["nodeName"] = nodeName
	}
	evType, _ := frame["type"].(string)
	tid, _ := frame["threadId"].(string)
	if tid == "" {
		tid, _ = frame["cascadeId"].(string)
	}
	rawTID := rawCodexThreadID(tid)
	if rawTID != "" {
		h.indexCodexThread(rawTID, nodeID)
	}
	if pa, ok := frame["approval"].(map[string]any); ok && pa != nil {
		stampAndIndexCodexApprovalMap(h, pa, rawTID, nodeID, nodeName)
	}
	if rawList, ok := frame["pendingApprovals"].([]any); ok {
		for _, item := range rawList {
			if pa, ok := item.(map[string]any); ok && pa != nil {
				stampAndIndexCodexApprovalMap(h, pa, rawTID, nodeID, nodeName)
			}
		}
	}
	out, err := marshalHubCodexFrame(frame)
	if err != nil {
		return raw, evType, frame
	}
	return out, evType, frame
}

func (h *Hub) dialRemoteCodexWS(ctx context.Context, r *http.Request, node NodeConfig) (*websocket.Conn, error) {
	rawQ := ""
	if r != nil {
		rawQ = r.URL.RawQuery
	}
	upstreamURL, err := buildNodeWSURL(node.BaseURL, "/gateway/codex/ws", rawQ)
	if err != nil {
		return nil, err
	}
	dialHeader := make(http.Header)
	dialHeader.Set(HeaderHubForwarded, "1")
	if node.Token != "" {
		dialHeader.Set(HeaderHubToken, node.Token)
		dialHeader.Set("Authorization", "Bearer "+node.Token)
	}
	if r != nil {
		if proto := r.Header.Get("Sec-WebSocket-Protocol"); proto != "" {
			dialHeader.Set("Sec-WebSocket-Protocol", proto)
		}
		if al := strings.TrimSpace(r.Header.Get("Accept-Language")); al != "" {
			dialHeader.Set("Accept-Language", al)
		}
	}
	dialer := websocket.Dialer{
		Proxy:             nil,
		NetDialContext:    h.wsDialContext,
		HandshakeTimeout:  5 * time.Second,
		ReadBufferSize:    65536,
		WriteBufferSize:   65536,
		EnableCompression: false,
	}
	conn, resp, err := dialer.DialContext(ctx, upstreamURL, dialHeader)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		h.markNodeError(node.ID, err)
		return nil, err
	}
	return conn, nil
}

type codexLocalHijackResponseWriter struct {
	conn        net.Conn
	brw         *bufio.ReadWriter
	header      http.Header
	wroteHeader bool
	hijacked    bool
}

func newCodexLocalHijackResponseWriter(c net.Conn, br *bufio.Reader) *codexLocalHijackResponseWriter {
	return &codexLocalHijackResponseWriter{
		conn:   c,
		brw:    bufio.NewReadWriter(br, bufio.NewWriter(c)),
		header: make(http.Header),
	}
}

func (w *codexLocalHijackResponseWriter) Header() http.Header { return w.header }

func (w *codexLocalHijackResponseWriter) WriteHeader(code int) {
	if w.wroteHeader || w.hijacked {
		return
	}
	w.wroteHeader = true
	_, _ = fmt.Fprintf(w.brw, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code))
	_ = w.header.Write(w.brw)
	_, _ = w.brw.WriteString("\r\n")
	_ = w.brw.Flush()
}

func (w *codexLocalHijackResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.brw.Write(b)
	_ = w.brw.Flush()
	return n, err
}

func (w *codexLocalHijackResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return w.conn, w.brw, nil
}

func (h *Hub) dialLocalCodexWSInProcess(ctx context.Context, local http.Handler) (*websocket.Conn, error) {
	if h.opts.Headless || local == nil {
		return nil, errors.New("local codex unavailable")
	}
	cConn, sConn := net.Pipe()
	go func() {
		br := bufio.NewReader(sConn)
		req, err := http.ReadRequest(br)
		if err != nil {
			_ = sConn.Close()
			return
		}
		rw := newCodexLocalHijackResponseWriter(sConn, br)
		local.ServeHTTP(rw, req.WithContext(ctx))
		_ = sConn.Close()
	}()

	dialer := websocket.Dialer{
		NetDialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return cConn, nil
		},
		HandshakeTimeout: 3 * time.Second,
	}
	hdr := make(http.Header)
	hdr.Set(HeaderHubForwarded, "1")
	u := (&url.URL{Scheme: "ws", Host: "local-hub", Path: "/gateway/codex/ws"}).String()
	ws, resp, err := dialer.DialContext(ctx, u, hdr)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		_ = cConn.Close()
		_ = sConn.Close()
		return nil, err
	}
	return ws, nil
}

func (h *Hub) handleCodexWS(w http.ResponseWriter, r *http.Request, local http.Handler) {
	q := r.URL.Query()
	explicitTargets, _, _, explicitErr := h.collectAndStripExplicitTargets(r, q, nil)
	if explicitErr != "" {
		writeJSONError(w, http.StatusBadRequest, explicitErr)
		return
	}
	if len(explicitTargets) > 1 {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("conflicting explicit target nodes: %s", strings.Join(explicitTargets, ", ")))
		return
	}
	explicitNodeID := ""
	if len(explicitTargets) == 1 {
		explicitNodeID = explicitTargets[0]
	}

	if explicitNodeID != "" {
		remoteNode, useRemote, errStatus, errMsg := h.resolveExplicitCodexTargetNode(explicitNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		if !useRemote {
			if !h.isMultiNode() {
				local.ServeHTTP(w, r)
				return
			}
			upstreamConn, err := h.dialLocalCodexWSInProcess(r.Context(), local)
			if err != nil {
				writeJSONError(w, http.StatusServiceUnavailable, "local codex websocket unavailable")
				return
			}
			h.serveStampedCodexWSBridge(w, r, upstreamConn, LocalNodeID, h.localNodeDisplayName())
			return
		}
		upstreamConn, err := h.dialRemoteCodexWS(r.Context(), r, remoteNode)
		if err != nil {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s codex websocket unavailable: %v", remoteNode.Name, err))
			return
		}
		h.serveStampedCodexWSBridge(w, r, upstreamConn, remoteNode.ID, remoteNode.Name)
		return
	}

	// Unscoped /gateway/codex/ws
	if !h.isMultiNode() {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	h.serveAggregatedCodexWS(w, r, local)
}

func (h *Hub) serveStampedCodexWSBridge(w http.ResponseWriter, r *http.Request, upstreamConn *websocket.Conn, nodeID, nodeName string) {
	clientConn, err := hubCodexWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		_ = upstreamConn.Close()
		slog.Warn("[HubCodexWS] client upgrade failed", "node", nodeID, "err", err)
		return
	}
	_ = clientConn.SetCompressionLevel(flate.BestSpeed)

	untrackClient := h.trackWS(clientConn)
	untrackUpstream := h.trackWS(upstreamConn)
	defer untrackClient()
	defer untrackUpstream()

	clientConn.SetReadLimit(hubWSMaxMessageBytes)
	upstreamConn.SetReadLimit(hubWSMaxMessageBytes)
	_ = clientConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	_ = upstreamConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	clientConn.SetPongHandler(func(string) error {
		return clientConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	})
	upstreamConn.SetPongHandler(func(string) error {
		return upstreamConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	})

	var clientWriteMu, upstreamWriteMu sync.Mutex
	stopPing := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopPing)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	go func() {
		ticker := time.NewTicker(hubWSPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopPing:
				return
			case <-ticker.C:
				clientWriteMu.Lock()
				_ = clientConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
				err1 := clientConn.WriteMessage(websocket.PingMessage, nil)
				clientWriteMu.Unlock()

				upstreamWriteMu.Lock()
				_ = upstreamConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
				err2 := upstreamConn.WriteMessage(websocket.PingMessage, nil)
				upstreamWriteMu.Unlock()

				if err1 != nil || err2 != nil {
					closeBoth()
					return
				}
			}
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			mt, msg, rErr := clientConn.ReadMessage()
			if rErr != nil {
				return
			}
			_ = clientConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
			upstreamWriteMu.Lock()
			_ = upstreamConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
			wErr := upstreamConn.WriteMessage(mt, msg)
			upstreamWriteMu.Unlock()
			if wErr != nil {
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			mt, msg, rErr := upstreamConn.ReadMessage()
			if rErr != nil {
				return
			}
			_ = upstreamConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
			if mt == websocket.TextMessage {
				msg, _, _ = h.stampAndIndexCodexWSFrame(msg, nodeID, nodeName)
			}
			clientWriteMu.Lock()
			_ = clientConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
			wErr := clientConn.WriteMessage(mt, msg)
			clientWriteMu.Unlock()
			if wErr != nil {
				return
			}
		}
	}()

	wg.Wait()
}

func (h *Hub) serveAggregatedCodexWS(w http.ResponseWriter, r *http.Request, local http.Handler) {
	type codexWSTarget struct {
		slot     int
		isLocal  bool
		nodeID   string
		nodeName string
		remote   NodeConfig
	}
	type nodeWSIncoming struct {
		slot     int
		nodeID   string
		nodeName string
		evType   string
		stamped  []byte
		parsed   map[string]any
	}

	var targets []codexWSTarget
	if !h.opts.Headless && local != nil {
		targets = append(targets, codexWSTarget{
			slot:     len(targets),
			isLocal:  true,
			nodeID:   LocalNodeID,
			nodeName: h.localNodeDisplayName(),
		})
	}
	for _, n := range h.enabledCodexRemoteNodes() {
		targets = append(targets, codexWSTarget{
			slot:     len(targets),
			isLocal:  false,
			nodeID:   n.ID,
			nodeName: n.Name,
			remote:   n,
		})
	}
	if len(targets) == 0 {
		writeJSONError(w, http.StatusServiceUnavailable, "no online Codex nodes available for websocket")
		return
	}

	supCtx, cancelSup := context.WithCancel(h.rootCtx)
	stopCh := make(chan struct{})
	inCh := make(chan nodeWSIncoming, 256)
	firstOutcomeCh := make(chan struct{}, len(targets)*2)

	var (
		activeMu      sync.Mutex
		activeConns   = make(map[int]*websocket.Conn, len(targets))
		initConnected int
		initFailed    int
		shuttingDown  bool
		clientConn    *websocket.Conn
		closeOnce     sync.Once
		supWG         sync.WaitGroup
	)

	closeAll := func() {
		closeOnce.Do(func() {
			close(stopCh)
			cancelSup()
			activeMu.Lock()
			shuttingDown = true
			cc := clientConn
			conns := make([]*websocket.Conn, 0, len(activeConns))
			for k, c := range activeConns {
				conns = append(conns, c)
				delete(activeConns, k)
			}
			activeMu.Unlock()
			if cc != nil {
				_ = cc.Close()
			}
			for _, c := range conns {
				_ = c.Close()
			}
		})
	}

	if r != nil {
		go func() {
			select {
			case <-r.Context().Done():
				closeAll()
			case <-stopCh:
			}
		}()
	}

	dialTarget := func(tgt codexWSTarget) (*websocket.Conn, error) {
		if tgt.isLocal {
			return h.dialLocalCodexWSInProcess(supCtx, local)
		}
		dctx, cancel := context.WithTimeout(supCtx, h.listTimeout+500*time.Millisecond)
		defer cancel()
		return h.dialRemoteCodexWS(dctx, r, tgt.remote)
	}

	// Start the unified initial hello budget BEFORE launching concurrent status + WS handshakes
	// so status probes and WS handshakes execute in parallel instead of serially stacking.
	helloTimer := time.NewTimer(aggCodexWSInitialHelloWait)
	statusCh := make(chan map[string]any, 1)
	go func() {
		sctx, cancelStatus := context.WithTimeout(supCtx, aggCodexWSInitialHelloWait)
		defer cancelStatus()
		st, _ := h.collectAggregatedCodexStatus(sctx, local)
		statusCh <- st
	}()

	notifyFirstOutcome := func() {
		select {
		case firstOutcomeCh <- struct{}{}:
		default:
		}
	}

	// Launch one independent long-lived reader & backoff-reconnect supervisor per target node.
	// CRITICAL: Never set a short initial ReadDeadline on *websocket.Conn (gorilla/websocket
	// latches readErr permanently on deadline expiry and causes slow writers on net.Pipe to hit i/o timeout).
	for _, tItem := range targets {
		supWG.Add(1)
		go func(tgt codexWSTarget) {
			defer supWG.Done()
			firstAttempt := true
			backoff := aggCodexWSReconnectInitWait

			for {
				if supCtx.Err() != nil {
					if firstAttempt {
						activeMu.Lock()
						initFailed++
						activeMu.Unlock()
						notifyFirstOutcome()
					}
					return
				}
				c, dErr := dialTarget(tgt)
				if dErr != nil || c == nil {
					if firstAttempt {
						firstAttempt = false
						activeMu.Lock()
						initFailed++
						activeMu.Unlock()
						notifyFirstOutcome()
					}
					select {
					case <-stopCh:
						return
					case <-supCtx.Done():
						return
					case <-time.After(backoff):
					}
					backoff *= 2
					if backoff > aggCodexWSReconnectMaxWait {
						backoff = aggCodexWSReconnectMaxWait
					}
					continue
				}

				untrack := h.trackWS(c)
				activeMu.Lock()
				if shuttingDown {
					if firstAttempt {
						initFailed++
					}
					activeMu.Unlock()
					untrack()
					_ = c.Close()
					if firstAttempt {
						notifyFirstOutcome()
					}
					return
				}
				activeConns[tgt.slot] = c
				if firstAttempt {
					initConnected++
				}
				activeMu.Unlock()

				if firstAttempt {
					firstAttempt = false
					notifyFirstOutcome()
				}
				backoff = aggCodexWSReconnectInitWait

				c.SetReadLimit(hubWSMaxMessageBytes)
				_ = c.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
				c.SetPongHandler(func(string) error {
					return c.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
				})

				for {
					mt, msg, rErr := c.ReadMessage()
					if rErr != nil {
						break
					}
					_ = c.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
					if mt != websocket.TextMessage {
						continue
					}
					stamped, evType, parsed := h.stampAndIndexCodexWSFrame(msg, tgt.nodeID, tgt.nodeName)
					ev := nodeWSIncoming{
						slot:     tgt.slot,
						nodeID:   tgt.nodeID,
						nodeName: tgt.nodeName,
						evType:   evType,
						stamped:  stamped,
						parsed:   parsed,
					}
					select {
					case inCh <- ev:
					case <-stopCh:
						break
					case <-supCtx.Done():
						break
					}
				}

				activeMu.Lock()
				if activeConns[tgt.slot] == c {
					delete(activeConns, tgt.slot)
				}
				activeMu.Unlock()
				untrack()
				_ = c.Close()

				select {
				case <-stopCh:
					return
				case <-supCtx.Done():
					return
				case <-time.After(backoff):
				}
				backoff *= 2
				if backoff > aggCodexWSReconnectMaxWait {
					backoff = aggCodexWSReconnectMaxWait
				}
			}
		}(tItem)
	}

	// Per-node pendingApprovals ledger so initial hello and subsequent late-hello / reconnect resync_required
	// frames always carry the complete multi-node union of pending approvals.
	nodeApprovals := make([]map[string]map[string]any, len(targets))
	partialApprovals := make([]bool, len(targets))
	applySlotApprovalSnapshot := func(slot int, parsed map[string]any) {
		m := make(map[string]map[string]any)
		cursor, _ := parsed["nextApprovalsCursor"].(string)
		partialApprovals[slot] = cursor != ""
		if parsed != nil {
			if rawList, ok := parsed["pendingApprovals"].([]any); ok {
				for _, item := range rawList {
					if pa, ok := item.(map[string]any); ok && pa != nil {
						ak, _ := pa["approvalKey"].(string)
						if ak != "" {
							m[ak] = pa
						}
					}
				}
			}
		}
		nodeApprovals[slot] = m
	}
	trackSlotApprovalDelta := func(slot int, evType string, parsed map[string]any) {
		if parsed == nil {
			return
		}
		switch evType {
		case "approval_requested":
			if pa, ok := parsed["approval"].(map[string]any); ok && pa != nil {
				if ak, _ := pa["approvalKey"].(string); ak != "" {
					if nodeApprovals[slot] == nil {
						nodeApprovals[slot] = make(map[string]map[string]any)
					}
					nodeApprovals[slot][ak] = pa
				}
			}
		case "approval_resolved":
			if ak, _ := parsed["approvalKey"].(string); ak != "" && nodeApprovals[slot] != nil {
				delete(nodeApprovals[slot], ak)
			}
		}
	}
	marshalMergedSnapshot := func(frame map[string]any) ([]byte, error) {
		out := make([]any, 0, 8)
		for slotIdx := range targets {
			if partialApprovals[slotIdx] {
				// A cursor belongs to one node and cannot index the merged list.
				frame["nextApprovalsCursor"] = "start"
			}
			m := nodeApprovals[slotIdx]
			if len(m) == 0 {
				continue
			}
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				out = append(out, m[k])
			}
		}
		frame["pendingApprovals"] = out
		return marshalHubCodexFrame(frame)
	}

	// Collect initial hellos + aggregated status concurrently within aggCodexWSInitialHelloWait.
	// Fast/ready nodes deliver hello immediately without waiting on nodes slower than the budget,
	// while slower nodes continue connecting in their single supervisor goroutine.
	helloSeen := make([]bool, len(targets))
	nodeEpochs := make(map[string]any, len(targets))
	hellosCount := 0
	var preUpgradeEvents []nodeWSIncoming
	var aggStatus map[string]any
	statusDone := false
	budgetExpired := false

collectInitialHellos:
	for {
		activeMu.Lock()
		connCnt := initConnected
		failCnt := initFailed
		activeMu.Unlock()

		if connCnt == 0 && failCnt >= len(targets) {
			helloTimer.Stop()
			closeAll()
			supWG.Wait()
			writeJSONError(w, http.StatusServiceUnavailable, "no online Codex nodes available for websocket")
			return
		}
		if connCnt > 0 && hellosCount+failCnt >= len(targets) && statusDone {
			break collectInitialHellos
		}
		if budgetExpired && connCnt > 0 && (hellosCount > 0 || failCnt+connCnt >= len(targets)) {
			break collectInitialHellos
		}

		var statusRecvCh <-chan map[string]any
		if !statusDone {
			statusRecvCh = statusCh
		}
		select {
		case ev := <-inCh:
			if ev.evType == "hello" {
				applySlotApprovalSnapshot(ev.slot, ev.parsed)
				if epoch, ok := ev.parsed["connEpoch"].(float64); ok && epoch > 0 {
					nodeEpochs[ev.nodeID] = epoch
				} else {
					delete(nodeEpochs, ev.nodeID)
				}
				if !helloSeen[ev.slot] {
					helloSeen[ev.slot] = true
					hellosCount++
				}
			} else {
				if ev.evType == "resync_required" && ev.parsed != nil {
					applySlotApprovalSnapshot(ev.slot, ev.parsed)
				} else {
					trackSlotApprovalDelta(ev.slot, ev.evType, ev.parsed)
				}
				preUpgradeEvents = append(preUpgradeEvents, ev)
			}
		case st := <-statusRecvCh:
			aggStatus = st
			statusDone = true
		case <-firstOutcomeCh:
		case <-helloTimer.C:
			budgetExpired = true
		case <-stopCh:
			helloTimer.Stop()
			closeAll()
			supWG.Wait()
			return
		}
	}
	helloTimer.Stop()
	if !statusDone {
		select {
		case st := <-statusCh:
			aggStatus = st
		case <-time.After(15 * time.Millisecond):
		case <-stopCh:
			closeAll()
			supWG.Wait()
			return
		}
	}

	upgradedConn, err := hubCodexWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		closeAll()
		supWG.Wait()
		return
	}
	_ = upgradedConn.SetCompressionLevel(flate.BestSpeed)
	activeMu.Lock()
	clientConn = upgradedConn
	activeMu.Unlock()

	untrackClient := h.trackWS(upgradedConn)
	defer func() {
		closeAll()
		supWG.Wait()
		untrackClient()
	}()

	var clientWriteMu sync.Mutex
	writeClientText := func(payload []byte) error {
		clientWriteMu.Lock()
		defer clientWriteMu.Unlock()
		_ = upgradedConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
		return upgradedConn.WriteMessage(websocket.TextMessage, payload)
	}

	helloPayload := map[string]any{
		"type":       "hello",
		"ts":         time.Now().UnixMilli(),
		"status":     aggStatus,
		"nodeEpochs": nodeEpochs,
	}
	if hellosCount < len(targets) {
		helloPayload["partialNodes"] = true
	}
	helloBytes, _ := marshalMergedSnapshot(helloPayload)
	if err := writeClientText(helloBytes); err != nil {
		return
	}
	for _, preEv := range preUpgradeEvents {
		rawFrame := preEv.stamped
		if preEv.evType == "resync_required" && preEv.parsed != nil {
			preEv.parsed["mergedApprovals"] = true

			if patched, mErr := marshalMergedSnapshot(preEv.parsed); mErr == nil {
				rawFrame = patched
			}
		}
		if err := writeClientText(rawFrame); err != nil {
			return
		}
	}

	upgradedConn.SetReadLimit(hubWSMaxMessageBytes)
	_ = upgradedConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	upgradedConn.SetPongHandler(func(string) error {
		return upgradedConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	})

	go func() {
		defer closeAll()
		for {
			if _, _, rErr := upgradedConn.ReadMessage(); rErr != nil {
				return
			}
			_ = upgradedConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
		}
	}()

	go func() {
		ticker := time.NewTicker(hubWSPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				clientWriteMu.Lock()
				_ = upgradedConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
				pErr := upgradedConn.WriteMessage(websocket.PingMessage, nil)
				clientWriteMu.Unlock()
				if pErr != nil {
					closeAll()
					return
				}
			}
		}
	}()

	for {
		select {
		case <-stopCh:
			return
		case ev := <-inCh:
			if ev.evType == "hello" {
				// Late slow-node hello or single-node reconnect hello: update that node's approval ledger,
				// surface its status & merged pendingApprovals via resync_required, and emit threads_changed.
				applySlotApprovalSnapshot(ev.slot, ev.parsed)
				helloSeen[ev.slot] = true
				nowMs := time.Now().UnixMilli()
				// Reset the node epoch and replace its approval ledger atomically.
				// Replaying individual approval_requested messages before this
				// snapshot would expose new requests on the previous connection.
				resyncPayload := map[string]any{
					"type":            "resync_required",
					"ts":              nowMs,
					"nodeId":          ev.nodeID,
					"nodeName":        ev.nodeName,
					"mergedApprovals": true,
				}
				resyncPayload["reconnect"] = true
				if epoch, ok := ev.parsed["connEpoch"].(float64); ok && epoch > 0 {
					resyncPayload["connEpoch"] = epoch
				}
				if ev.parsed != nil {
					if st, ok := ev.parsed["status"]; ok && st != nil {
						resyncPayload["status"] = st
					}
				}
				resyncBytes, _ := marshalMergedSnapshot(resyncPayload)
				if writeClientText(resyncBytes) != nil {
					return
				}
				tcBytes, _ := json.Marshal(map[string]any{
					"type":     "threads_changed",
					"ts":       nowMs,
					"nodeId":   ev.nodeID,
					"nodeName": ev.nodeName,
				})
				if writeClientText(tcBytes) != nil {
					return
				}
				continue
			}

			if ev.evType == "resync_required" && ev.parsed != nil {
				applySlotApprovalSnapshot(ev.slot, ev.parsed)
				ev.parsed["mergedApprovals"] = true

				if patched, mErr := marshalMergedSnapshot(ev.parsed); mErr == nil {
					ev.stamped = patched
				}
			} else {
				trackSlotApprovalDelta(ev.slot, ev.evType, ev.parsed)
			}

			if writeClientText(ev.stamped) != nil {
				return
			}
		}
	}
}
