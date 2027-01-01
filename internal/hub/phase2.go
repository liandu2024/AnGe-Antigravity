package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

const (
	nodeProjectIDPrefix = "mgy-node:"
	nodeURIQueryParam   = "mgy_node"
)

var brainCascadeRe = regexp.MustCompile(`(?i)(?:/brain/|/static/artifacts/)([0-9a-fA-F-]{8,64})(?:/|$)`)

// EncodeNodeProjectID wraps a remote node's project ID so colliding IDs across nodes stay unique
// and carry lossless routing metadata.
func EncodeNodeProjectID(nodeID, origID string) string {
	nodeID = strings.TrimSpace(nodeID)
	origID = strings.TrimSpace(origID)
	if nodeID == "" || nodeID == LocalNodeID {
		return origID
	}
	return nodeProjectIDPrefix + nodeID + ":" + origID
}

// DecodeNodeProjectID extracts (nodeID, origID, ok) from an encoded Hub project ID.
func DecodeNodeProjectID(raw string) (string, string, bool) {
	if !strings.HasPrefix(raw, nodeProjectIDPrefix) {
		return "", raw, false
	}
	rest := strings.TrimPrefix(raw, nodeProjectIDPrefix)
	idx := strings.Index(rest, ":")
	if idx <= 0 {
		return "", raw, false
	}
	return rest[:idx], rest[idx+1:], true
}

// AppendNodeHintToURI attaches ?mgy_node=<nodeID> onto a workspace/file URI without mutating its path.
func AppendNodeHintToURI(rawURI, nodeID string) string {
	rawURI = strings.TrimSpace(rawURI)
	nodeID = strings.TrimSpace(nodeID)
	if rawURI == "" || nodeID == "" || nodeID == LocalNodeID {
		return rawURI
	}
	u, err := url.Parse(rawURI)
	if err != nil {
		return rawURI
	}
	q := u.Query()
	q.Set(nodeURIQueryParam, nodeID)
	u.RawQuery = q.Encode()
	return u.String()
}

func unescapeQueryTokenMulti(raw string, maxPasses int) string {
	cur := raw
	for i := 0; i < maxPasses && strings.Contains(cur, "%"); i++ {
		next, err := url.QueryUnescape(cur)
		if err != nil || next == cur {
			break
		}
		cur = next
	}
	return cur
}

func isNodeRoutingParamKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "node", "mgy_node", "nodeid", "node_id":
		return true
	default:
		return false
	}
}

// ExtractAndStripNodeHintsFromURI extracts ALL node routing query values (including mgy_node,
// node, nodeId, node_id, percent-encoded keys like mgy%5Fnode, repeated parameters, and
// comma-separated values) from rawURI and strips those routing parameters from the returned URI.
func ExtractAndStripNodeHintsFromURI(rawURI string) (cleanURI string, nodeIDs []string, found bool) {
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" || !strings.Contains(rawURI, "?") {
		return rawURI, nil, false
	}
	u, err := url.Parse(rawURI)
	if err != nil || u.RawQuery == "" {
		return rawURI, nil, false
	}
	segs := strings.Split(u.RawQuery, "&")
	keptSegs := make([]string, 0, len(segs))
	matchedParam := false
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		rawK, rawV, _ := strings.Cut(seg, "=")
		k := unescapeQueryTokenMulti(rawK, 2)
		if isNodeRoutingParamKey(k) {
			matchedParam = true
			v := unescapeQueryTokenMulti(rawV, 2)
			for _, part := range strings.Split(v, ",") {
				if nid := strings.TrimSpace(part); nid != "" {
					nodeIDs = append(nodeIDs, nid)
				}
			}
			continue
		}
		keptSegs = append(keptSegs, seg)
	}
	if !matchedParam {
		return rawURI, nil, false
	}
	u.RawQuery = strings.Join(keptSegs, "&")
	if len(nodeIDs) == 0 {
		return u.String(), nil, false
	}
	return u.String(), nodeIDs, true
}

// StripNodeHintFromURI extracts the first node routing hint from a URI and strips all node hints.
func StripNodeHintFromURI(rawURI string) (cleanURI string, nodeID string, found bool) {
	clean, ids, ok := ExtractAndStripNodeHintsFromURI(rawURI)
	if !ok || len(ids) == 0 {
		return rawURI, "", false
	}
	return clean, ids[0], true
}

func mapLookupFold(m map[string]any, targetKey string) (string, any, bool) {
	if m == nil {
		return "", nil, false
	}
	if v, ok := m[targetKey]; ok {
		return targetKey, v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, targetKey) {
			return k, v, true
		}
	}
	return "", nil, false
}

func queryValuesFold(q url.Values, targetKey string) ([]string, []string) {
	if len(q) == 0 {
		return nil, nil
	}
	var keys []string
	var vals []string
	for rawK, vv := range q {
		k := unescapeQueryTokenMulti(rawK, 2)
		if strings.EqualFold(strings.TrimSpace(k), targetKey) {
			keys = append(keys, rawK)
			vals = append(vals, vv...)
		}
	}
	return keys, vals
}

var repoRootAliasKeys = []string{
	"repoPath", "repoUri", "workspaceUri", "workspacePath", "cwd",
}

func validateConsistentRepoWorkspaceSelectors(q url.Values, rawMap map[string]any) error {
	checkSingleScope := func(qv url.Values, m map[string]any) error {
		firstNorm := ""
		firstKey := ""
		record := func(keyName, rawVal string) error {
			norm := normalizeWorkspaceKey(rawVal)
			if norm == "" {
				return nil
			}
			if firstNorm == "" {
				firstNorm = norm
				firstKey = keyName
				return nil
			}
			if norm != firstNorm {
				return fmt.Errorf("conflicting workspace/repository selectors (%s=%q vs %s=%q)", firstKey, firstNorm, keyName, norm)
			}
			return nil
		}
		for _, rk := range repoRootAliasKeys {
			if qv != nil {
				_, qVals := queryValuesFold(qv, rk)
				for _, v := range qVals {
					if err := record(rk, v); err != nil {
						return err
					}
				}
			}
			if m != nil {
				if actualK, rawV, ok := mapLookupFold(m, rk); ok {
					if s, sOK := rawV.(string); sOK {
						if err := record(actualK, s); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil
	}

	if err := checkSingleScope(q, rawMap); err != nil {
		return err
	}
	if rawMap != nil {
		if _, rawCalls, ok := mapLookupFold(rawMap, "calls"); ok {
			if calls, ok := rawCalls.([]any); ok {
				for _, c := range calls {
					if cm, ok := c.(map[string]any); ok {
						if _, rawSub, ok := mapLookupFold(cm, "body"); ok {
							if subBody, ok := rawSub.(map[string]any); ok {
								if err := checkSingleScope(nil, subBody); err != nil {
									return err
								}
							}
						}
					}
				}
			}
		}
	}
	return nil
}

type nodeOwnershipProof struct {
	NodeID         string
	BaseURL        string
	Token          string
	ConfigRevision uint64
}

func proofFromLocalNode() nodeOwnershipProof {
	return nodeOwnershipProof{NodeID: LocalNodeID}
}

func proofFromNodeConfig(n NodeConfig) nodeOwnershipProof {
	return nodeOwnershipProof{
		NodeID:         n.ID,
		BaseURL:        NormalizeBaseURL(n.BaseURL),
		Token:          n.Token,
		ConfigRevision: n.ConfigRevision,
	}
}

func (h *Hub) proofMatchesCurrentNode(proof nodeOwnershipProof) bool {
	id := strings.TrimSpace(proof.NodeID)
	if id == "" {
		return false
	}
	if strings.EqualFold(id, LocalNodeID) {
		return !h.opts.Headless
	}
	cur, ok := h.store.GetNodeByID(id)
	if !ok || !cur.Enabled {
		return false
	}
	if NormalizeBaseURL(cur.BaseURL) != NormalizeBaseURL(proof.BaseURL) {
		return false
	}
	if cur.Token != proof.Token {
		return false
	}
	if proof.ConfigRevision != 0 && cur.ConfigRevision != proof.ConfigRevision {
		return false
	}
	return true
}

func (h *Hub) resolveProvenTargetNode(proof nodeOwnershipProof, local http.Handler) (remote NodeConfig, useRemote bool, errStatus int, errMsg string) {
	if strings.EqualFold(strings.TrimSpace(proof.NodeID), LocalNodeID) {
		return h.resolveExplicitTargetNode(LocalNodeID, local)
	}
	cur, ok := h.store.GetNodeByID(proof.NodeID)
	if !ok || !cur.Enabled || !h.proofMatchesCurrentNode(proof) {
		return NodeConfig{}, false, http.StatusConflict, fmt.Sprintf("target node %s configuration changed during ownership verification; retry request", proof.NodeID)
	}
	return cur, true, 0, ""
}

func (h *Hub) resolveProvenCodexTargetNode(proof nodeOwnershipProof, local http.Handler) (remote NodeConfig, useRemote bool, errStatus int, errMsg string) {
	remote, useRemote, errStatus, errMsg = h.resolveProvenTargetNode(proof, local)
	if errStatus != 0 {
		return NodeConfig{}, false, errStatus, errMsg
	}
	if useRemote && !nodeSupportsEngine(remote, "chatgpt") {
		return NodeConfig{}, false, http.StatusServiceUnavailable, fmt.Sprintf("codex engine is disabled on target node %s", remote.ID)
	}
	return remote, useRemote, 0, ""
}

func looksLikeHTMLBody(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] == '<' {
		return true
	}
	lower := strings.ToLower(string(trimmed))
	return strings.Contains(lower, "<html") || strings.Contains(lower, "<!doctype")
}

func parseValidProjectsProbeResponse(code int, body []byte) ([]proxy.ProjectItem, bool) {
	if code != http.StatusOK {
		return nil, false
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) < 2 || trimmed[0] != '[' {
		return nil, false
	}
	var rows []struct {
		proxy.ProjectItem
		Error json.RawMessage `json:"error"`
		OK    *bool           `json:"ok"`
	}
	if json.Unmarshal(trimmed, &rows) != nil {
		return nil, false
	}
	items := make([]proxy.ProjectItem, 0, len(rows))
	for _, row := range rows {
		if len(row.Error) != 0 || (row.OK != nil && !*row.OK) || (strings.TrimSpace(row.ID) == "" && strings.TrimSpace(row.Path) == "" && strings.TrimSpace(row.URI) == "") {
			return nil, false
		}
		items = append(items, row.ProjectItem)
	}
	return items, true
}

func normalizeWorkspaceKey(raw string) string {
	s, _, _ := StripNodeHintFromURI(raw)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		if u, err := url.Parse(s); err == nil && u.Path != "" {
			s = u.Path
		}
	}
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimRight(s, "/")
	return s
}

// =========================================================================
// Phase 2A: Cross-Node Projects & New Conversation Creation
// =========================================================================

func (h *Hub) handleAggregatedProjects(w http.ResponseWriter, r *http.Request, local http.Handler) {
	multiNode := h.isMultiNode()
	remoteNodes := h.filteredRemoteNodes(r)
	includeLocal := h.includeLocalInAggregation(r)

	type projResult struct {
		nodeID   string
		nodeName string
		items    []proxy.ProjectItem
	}
	var results []projResult
	var mu sync.Mutex
	var wg sync.WaitGroup

	if includeLocal {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, nil))
			if rec.Code != http.StatusOK {
				return
			}
			var items []proxy.ProjectItem
			if json.Unmarshal(rec.Body.Bytes(), &items) == nil {
				mu.Lock()
				results = append(results, projResult{
					nodeID:   LocalNodeID,
					nodeName: h.localNodeDisplayName(),
					items:    items,
				})
				mu.Unlock()
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			proof := proofFromNodeConfig(node)
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, body, err := h.doNodeRequest(ctx, h.listClient, node, http.MethodGet, "/gateway/projects", "", nil, "")
			if err != nil || code != http.StatusOK {
				return
			}
			items, valid := parseValidProjectsProbeResponse(code, body)
			if valid && h.proofMatchesCurrentNode(proof) {
				mu.Lock()
				results = append(results, projResult{
					nodeID:   node.ID,
					nodeName: node.Name,
					items:    items,
				})
				mu.Unlock()
			}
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

	merged := make([]proxy.ProjectItem, 0, 32)
	for _, res := range results {
		for _, item := range res.items {
			if item.URI != "" {
				h.indexWorkspaceObserved(item.URI, res.nodeID)
			} else if item.Path != "" {
				h.indexWorkspaceObserved(item.Path, res.nodeID)
			}
			if item.ID != "" {
				h.indexProjectID(item.ID, res.nodeID)
			}
			if !canPrincipalAccessHubProjectItem(pr, res.nodeID, item) {
				continue
			}
			item.NodeID = res.nodeID
			item.NodeName = res.nodeName

			if multiNode {
				prefix := "[" + res.nodeName + "] "
				if !strings.HasPrefix(item.Name, prefix) {
					item.Name = prefix + item.Name
				}
				if item.Alias != "" && !strings.HasPrefix(item.Alias, prefix) {
					item.Alias = prefix + item.Alias
				}
			}
			if res.nodeID != LocalNodeID {
				item.URI = AppendNodeHintToURI(item.URI, res.nodeID)
				item.ID = EncodeNodeProjectID(res.nodeID, item.ID)
			}
			merged = append(merged, item)
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		ti, tj := merged[i].LastActive, merged[j].LastActive
		if ti != nil && tj != nil && !ti.Equal(*tj) {
			return ti.After(*tj)
		}
		if ti != nil && tj == nil {
			return true
		}
		if ti == nil && tj != nil {
			return false
		}
		if merged[i].SessionCount != merged[j].SessionCount {
			return merged[i].SessionCount > merged[j].SessionCount
		}
		return merged[i].Name < merged[j].Name
	})

	writeJSON(w, http.StatusOK, merged)
}

func (h *Hub) handleAggregatedReadProjects(w http.ResponseWriter, r *http.Request, local http.Handler) {
	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeJSONError(w, http.StatusUnauthorized, "登录态已失效或账号已停用")
		return
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 256*1024))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	if len(bytes.TrimSpace(bodyBytes)) == 0 {
		bodyBytes = []byte("{}")
	}

	var reqIDs struct {
		IDs []string `json:"ids"`
	}
	_ = json.Unmarshal(bodyBytes, &reqIDs)

	remoteNodes := h.filteredRemoteNodes(r)
	includeLocal := h.includeLocalInAggregation(r)
	multiNode := h.isMultiNode()

	var allProjects []map[string]any
	keptIDs := make(map[string]bool)
	notFoundSet := make(map[string]bool)
	var notFoundIDs []string
	var mu sync.Mutex
	var wg sync.WaitGroup

	addNotFoundLocked := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || notFoundSet[id] {
			return
		}
		notFoundSet[id] = true
		notFoundIDs = append(notFoundIDs, id)
	}

	appendRaw := func(nodeID, nodeName string, raw []byte) {
		var env struct {
			Projects    []map[string]any `json:"projects"`
			NotFoundIDs []string         `json:"notFoundIds"`
		}
		if json.Unmarshal(raw, &env) != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for _, nf := range env.NotFoundIDs {
			addNotFoundLocked(nf)
		}
		for _, prj := range env.Projects {
			if prj == nil {
				continue
			}
			rawID, _ := prj["id"].(string)
			if strings.TrimSpace(rawID) == "" {
				rawID, _ = prj["projectId"].(string)
			}
			if !canPrincipalAccessHubReadProjectMap(pr, nodeID, prj) {
				addNotFoundLocked(rawID)
				continue
			}
			prj["nodeId"] = nodeID
			if nodeName != "" {
				prj["nodeName"] = nodeName
			}
			if pid, _ := prj["projectId"].(string); pid != "" {
				h.indexProjectID(pid, nodeID)
				if nodeID != LocalNodeID {
					prj["projectId"] = EncodeNodeProjectID(nodeID, pid)
				}
			}
			if pid, _ := prj["id"].(string); pid != "" {
				h.indexProjectID(pid, nodeID)
				keptIDs[strings.TrimSpace(pid)] = true
			}
			if rawID != "" {
				keptIDs[strings.TrimSpace(rawID)] = true
			}
			if uris, ok := prj["workspaceUris"].([]any); ok {
				for idx, u := range uris {
					if us, _ := u.(string); us != "" {
						h.indexWorkspaceObserved(us, nodeID)
						if nodeID != LocalNodeID {
							uris[idx] = AppendNodeHintToURI(us, nodeID)
						}
					}
				}
			}
			if multiNode {
				if name, _ := prj["name"].(string); name != "" {
					prefix := "[" + nodeName + "] "
					if !strings.HasPrefix(name, prefix) {
						prj["name"] = prefix + name
					}
				}
			}
			allProjects = append(allProjects, prj)
		}
	}

	if includeLocal {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code == http.StatusOK {
				appendRaw(LocalNodeID, h.localNodeDisplayName(), rec.Body.Bytes())
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			proof := proofFromNodeConfig(node)
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/ReadProjects",
				"", bodyBytes, "application/json",
			)
			if reqErr == nil && code == http.StatusOK && !looksLikeHTMLBody(respBody) && h.proofMatchesCurrentNode(proof) {
				appendRaw(node.ID, node.Name, respBody)
			}
		}(n)
	}
	wg.Wait()

	if allProjects == nil {
		allProjects = []map[string]any{}
	}
	if pr != nil && !pr.IsAdmin() && pr.Permissions.ProjectMode != auth.ProjectModeAll {
		for _, id := range reqIDs.IDs {
			id = strings.TrimSpace(id)
			if id != "" && !keptIDs[id] {
				addNotFoundLocked(id)
			}
		}
	}
	payload := map[string]any{"projects": allProjects}
	if len(notFoundIDs) > 0 {
		payload["notFoundIds"] = notFoundIDs
	}
	respBytes, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

const (
	maxHubJSONBodyBytes = 5 << 20
	headerMgyNode       = "X-Mgy-Node"
)

var (
	hubExplicitQueryPathKeys = []string{
		"workspaceUri", "workspace", "uri", "repoUri", "path",
		"cwd", "repoPath", "parentDir", "parentDirUri", "parentPath",
		"targetWorkspaceUri", "worktreeDirUri", "workspacePath", "logUri",
	}
	hubExplicitJSONPathKeys = []string{
		"workspaceUri", "repoUri", "worktreeDirUri", "targetWorkspaceUri",
		"workspacePath", "path", "cwd", "repoPath", "uri",
		"parentDir", "parentDirUri", "parentPath", "logUri",
	}
	hubExplicitJSONSlicePathKeys = []string{
		"workspaceUris", "uris", "paths", "files",
	}
)

func isBinaryRPCContentType(contentType string) bool {
	base := strings.TrimSpace(strings.ToLower(contentType))
	if idx := strings.IndexByte(base, ';'); idx >= 0 {
		base = strings.TrimSpace(base[:idx])
	}
	if base == "" {
		return false
	}
	if strings.HasPrefix(base, "application/grpc") {
		return true
	}
	switch base {
	case "application/connect+proto",
		"application/proto",
		"application/x-protobuf",
		"application/protobuf",
		"application/octet-stream":
		return true
	default:
		return false
	}
}

// isLanguageServerBinaryRPCPath reports whether path is a binary Connect/gRPC LanguageServer
// endpoint rather than a /gateway/* JSON endpoint.
func isLanguageServerBinaryRPCPath(path string) bool {
	return strings.HasPrefix(path, "/exa.language_server_pb.") ||
		strings.HasPrefix(path, "/exa.browser_viewer_pb.") ||
		strings.HasPrefix(path, "/exa.remoting.") ||
		strings.HasPrefix(path, "/product.v1.") ||
		strings.HasPrefix(path, "/api/exa.") ||
		strings.HasPrefix(path, "/api/product.")
}

func isCaseSensitiveProtectedJSONKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "node", "mgy_node", "nodeid", "node_id",
		"repopath", "repouri", "workspaceuri", "workspacepath", "workspace", "uri", "path", "cwd",
		"parentdir", "parentdiruri", "parentpath", "targetworkspaceuri", "worktreediruri", "loguri",
		"workspaceuris", "uris", "paths", "files", "projectid", "id",
		"cascadeid", "cascade_id", "threadid", "thread_id", "conversationid", "conversation_id",
		"trajectoryid", "trajectory_id", "approvalkey", "approval_key", "calls", "body":
		return true
	default:
		return false
	}
}

// validateNoDuplicateJSONKeys scans a valid JSON token stream and rejects any JSON object
// containing duplicate field names (or case-colliding top-level / routing / selector field names).
func validateNoDuplicateJSONKeys(trimmed []byte) error {
	type jsonScope struct {
		isObj      bool
		expectKey  bool
		exactKeys  map[string]struct{}
		foldedKeys map[string]string
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var stack []jsonScope
	finishValue := func() {
		if len(stack) > 0 && stack[len(stack)-1].isObj {
			stack[len(stack)-1].expectKey = true
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if delim, ok := tok.(json.Delim); ok {
			switch delim {
			case '{':
				stack = append(stack, jsonScope{
					isObj:      true,
					expectKey:  true,
					exactKeys:  make(map[string]struct{}),
					foldedKeys: make(map[string]string),
				})
			case '[':
				stack = append(stack, jsonScope{isObj: false})
			case '}', ']':
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				finishValue()
			}
			continue
		}
		if len(stack) > 0 && stack[len(stack)-1].isObj && stack[len(stack)-1].expectKey {
			key, _ := tok.(string)
			top := &stack[len(stack)-1]
			if _, dup := top.exactKeys[key]; dup {
				return fmt.Errorf("duplicate JSON key %q in request body", key)
			}
			top.exactKeys[key] = struct{}{}
			folded := strings.ToLower(key)
			if prev, collision := top.foldedKeys[folded]; collision && (len(stack) == 1 || isCaseSensitiveProtectedJSONKey(key)) {
				return fmt.Errorf("duplicate case-insensitive JSON key %q (conflicts with %q) in request body", key, prev)
			}
			top.foldedKeys[folded] = key
			top.expectKey = false
			continue
		}
		finishValue()
	}
}

func (h *Hub) readAndValidateHubBody(w http.ResponseWriter, r *http.Request, maxBytes int64, requireValidJSON bool) ([]byte, map[string]any, bool) {
	if r.Body == nil || (r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch && r.Method != http.MethodDelete) {
		return nil, nil, true
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read request body")
		return nil, nil, false
	}
	if int64(len(bodyBytes)) > maxBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "request body exceeds 5 MiB limit")
		return nil, nil, false
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	trimmed := bytes.TrimSpace(bodyBytes)
	if len(trimmed) == 0 {
		return bodyBytes, nil, true
	}
	isBinaryCT := isBinaryRPCContentType(r.Header.Get("Content-Type"))
	if isBinaryCT && isLanguageServerBinaryRPCPath(r.URL.Path) {
		return bodyBytes, nil, true
	}
	if !json.Valid(trimmed) {
		if requireValidJSON || strings.HasPrefix(r.URL.Path, "/gateway/") {
			if isBinaryCT {
				writeJSONError(w, http.StatusUnsupportedMediaType, "unsupported binary media type on JSON endpoint")
			} else {
				writeJSONError(w, http.StatusBadRequest, "invalid JSON request body")
			}
			return nil, nil, false
		}
		return bodyBytes, nil, true
	}
	if dupErr := validateNoDuplicateJSONKeys(trimmed); dupErr != nil {
		writeJSONError(w, http.StatusBadRequest, dupErr.Error())
		return nil, nil, false
	}
	var rawMap map[string]any
	if uErr := json.Unmarshal(trimmed, &rawMap); uErr != nil {
		if requireValidJSON {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON request body")
			return nil, nil, false
		}
		return bodyBytes, nil, true
	}
	return bodyBytes, rawMap, true
}

func (h *Hub) normalizeExplicitNodeID(raw string) string {
	id := strings.TrimSpace(raw)
	if id == "" {
		return ""
	}
	if strings.EqualFold(id, LocalNodeID) {
		return LocalNodeID
	}
	if (h.hubID != "" && strings.EqualFold(id, h.hubID)) ||
		(strings.TrimSpace(h.opts.HubID) != "" && strings.EqualFold(id, strings.TrimSpace(h.opts.HubID))) {
		return LocalNodeID
	}
	if node, ok := h.store.GetNodeByID(id); ok {
		return node.ID
	}
	return strings.ToLower(id)
}

// collectAndStripExplicitTargets executes Phase 1 of N01 routing: collects ALL explicit node
// selectors across headers, query parameters, encoded project IDs, URI hints, and JSON body
// fields while stripping Hub-internal routing markers and NEVER consulting cached indices.
func (h *Hub) collectAndStripExplicitTargets(r *http.Request, q url.Values, rawMap map[string]any) (targets []string, queryModified bool, bodyModified bool, errMsg string) {
	seen := make(map[string]bool)
	addTarget := func(raw string) {
		norm := h.normalizeExplicitNodeID(raw)
		if norm == "" || seen[norm] {
			return
		}
		seen[norm] = true
		targets = append(targets, norm)
	}
	addTargets := func(ids []string) {
		for _, id := range ids {
			addTarget(id)
		}
	}
	isProjectsSubroute := r != nil && strings.HasPrefix(r.URL.Path, "/gateway/projects/")

	if r != nil {
		if hdrVals := r.Header.Values(headerMgyNode); len(hdrVals) > 0 {
			for _, hv := range hdrVals {
				for _, part := range strings.Split(hv, ",") {
					addTarget(part)
				}
			}
			r.Header.Del(headerMgyNode)
		}
	}

	if q != nil {
		var delKeys []string
		for rawK, vals := range q {
			k := unescapeQueryTokenMulti(rawK, 2)
			if isNodeRoutingParamKey(k) {
				for _, v := range vals {
					uv := unescapeQueryTokenMulti(v, 2)
					for _, part := range strings.Split(uv, ",") {
						addTarget(part)
					}
				}
				delKeys = append(delKeys, rawK)
			}
		}
		for _, dk := range delKeys {
			q.Del(dk)
			queryModified = true
		}
		projQueryKeys := []string{"projectId"}
		if isProjectsSubroute {
			projQueryKeys = append(projQueryKeys, "id")
		}
		for _, pk := range projQueryKeys {
			matchedKeys, _ := queryValuesFold(q, pk)
			for _, actualK := range matchedKeys {
				vals := q[actualK]
				for i, pid := range vals {
					if nid, orig, ok := DecodeNodeProjectID(strings.TrimSpace(pid)); ok {
						addTarget(nid)
						q[actualK][i] = orig
						queryModified = true
					}
				}
			}
		}
		for _, key := range hubExplicitQueryPathKeys {
			matchedKeys, _ := queryValuesFold(q, key)
			for _, actualK := range matchedKeys {
				vals := q[actualK]
				for i, rawVal := range vals {
					if clean, nids, ok := ExtractAndStripNodeHintsFromURI(rawVal); ok {
						addTargets(nids)
						q[actualK][i] = clean
						queryModified = true
					}
				}
			}
		}
	}

	var collectFromMap func(m map[string]any) (bool, string)
	collectFromMap = func(m map[string]any) (bool, string) {
		if m == nil {
			return false, ""
		}
		modified := false
		var nodeKeysToDelete []string
		for k, rawNode := range m {
			if isNodeRoutingParamKey(k) {
				if rawNode != nil {
					s, ok := rawNode.(string)
					if !ok {
						return false, fmt.Sprintf("invalid %s field: must be a string", k)
					}
					us := unescapeQueryTokenMulti(s, 2)
					for _, part := range strings.Split(us, ",") {
						addTarget(part)
					}
				}
				nodeKeysToDelete = append(nodeKeysToDelete, k)
			}
		}
		for _, k := range nodeKeysToDelete {
			delete(m, k)
			modified = true
		}
		projKeys := []string{"projectId"}
		if isProjectsSubroute {
			projKeys = append(projKeys, "id")
		}
		for _, pk := range projKeys {
			if actualK, rawV, ok := mapLookupFold(m, pk); ok {
				if pid, sOK := rawV.(string); sOK && strings.TrimSpace(pid) != "" {
					if nid, orig, decOK := DecodeNodeProjectID(strings.TrimSpace(pid)); decOK {
						addTarget(nid)
						m[actualK] = orig
						modified = true
					}
				}
			}
		}
		for _, field := range hubExplicitJSONPathKeys {
			if actualK, rawV, ok := mapLookupFold(m, field); ok {
				if rawVal, sOK := rawV.(string); sOK && strings.TrimSpace(rawVal) != "" {
					if clean, nids, stripOK := ExtractAndStripNodeHintsFromURI(rawVal); stripOK {
						addTargets(nids)
						m[actualK] = clean
						modified = true
					}
				}
			}
		}
		for _, sliceKey := range hubExplicitJSONSlicePathKeys {
			if _, rawSlice, ok := mapLookupFold(m, sliceKey); ok {
				if uris, sOK := rawSlice.([]any); sOK {
					for i, u := range uris {
						if us, uOK := u.(string); uOK && strings.TrimSpace(us) != "" {
							if clean, nids, stripOK := ExtractAndStripNodeHintsFromURI(us); stripOK {
								addTargets(nids)
								uris[i] = clean
								modified = true
							}
						}
					}
				}
			}
		}
		if _, rawCalls, ok := mapLookupFold(m, "calls"); ok {
			if calls, cOK := rawCalls.([]any); cOK {
				for _, c := range calls {
					if cm, cmOK := c.(map[string]any); cmOK {
						if _, rawSub, bOK := mapLookupFold(cm, "body"); bOK {
							if subBody, sbOK := rawSub.(map[string]any); sbOK {
								subMod, subErr := collectFromMap(subBody)
								if subErr != "" {
									return false, subErr
								}
								if subMod {
									modified = true
								}
							}
						}
					}
				}
			}
		}
		return modified, ""
	}

	if rawMap != nil {
		mod, mErr := collectFromMap(rawMap)
		if mErr != "" {
			return nil, false, false, mErr
		}
		if mod {
			bodyModified = true
		}
	}

	return targets, queryModified, bodyModified, ""
}

func extractWorkspaceAndProjectSelectors(reqPath string, q url.Values, rawMap map[string]any) (projIDs []string, wsKeys []string) {
	isProjectsSubroute := strings.HasPrefix(reqPath, "/gateway/projects/")
	seenProj := make(map[string]bool)
	seenWS := make(map[string]bool)
	addProj := func(raw string) {
		s := strings.TrimSpace(raw)
		if s != "" && !seenProj[s] {
			seenProj[s] = true
			projIDs = append(projIDs, s)
		}
	}
	addWS := func(raw string) {
		norm := normalizeWorkspaceKey(raw)
		if norm != "" && !seenWS[norm] {
			seenWS[norm] = true
			wsKeys = append(wsKeys, norm)
		}
	}

	if q != nil {
		_, pids := queryValuesFold(q, "projectId")
		for _, pid := range pids {
			addProj(pid)
		}
		if isProjectsSubroute {
			_, ids := queryValuesFold(q, "id")
			for _, pid := range ids {
				addProj(pid)
			}
		}
		for _, key := range hubExplicitQueryPathKeys {
			_, vals := queryValuesFold(q, key)
			for _, rawVal := range vals {
				addWS(rawVal)
			}
		}
	}

	var extractFromMap func(m map[string]any)
	extractFromMap = func(m map[string]any) {
		if m == nil {
			return
		}
		if _, rawPID, ok := mapLookupFold(m, "projectId"); ok {
			if pid, _ := rawPID.(string); pid != "" {
				addProj(pid)
			}
		}
		if isProjectsSubroute {
			if _, rawID, ok := mapLookupFold(m, "id"); ok {
				if pid, _ := rawID.(string); pid != "" {
					addProj(pid)
				}
			}
		}
		for _, field := range hubExplicitJSONPathKeys {
			if _, rawV, ok := mapLookupFold(m, field); ok {
				if rawVal, _ := rawV.(string); rawVal != "" {
					addWS(rawVal)
				}
			}
		}
		for _, sliceKey := range hubExplicitJSONSlicePathKeys {
			if _, rawSlice, ok := mapLookupFold(m, sliceKey); ok {
				if uris, sOK := rawSlice.([]any); sOK {
					for _, u := range uris {
						if us, _ := u.(string); us != "" {
							addWS(us)
						}
					}
				}
			}
		}
		if _, rawCalls, ok := mapLookupFold(m, "calls"); ok {
			if calls, cOK := rawCalls.([]any); cOK {
				for _, c := range calls {
					if cm, cmOK := c.(map[string]any); cmOK {
						if _, rawSub, bOK := mapLookupFold(cm, "body"); bOK {
							if subBody, sbOK := rawSub.(map[string]any); sbOK {
								extractFromMap(subBody)
							}
						}
					}
				}
			}
		}
	}

	extractFromMap(rawMap)
	return projIDs, wsKeys
}

func workspaceTargetMatchesRoot(targetNorm, rootNorm string) bool {
	if targetNorm == "" || rootNorm == "" {
		return false
	}
	if targetNorm == rootNorm {
		return true
	}
	return len(rootNorm) >= 4 && strings.HasPrefix(targetNorm, rootNorm+"/")
}

func (h *Hub) verifyWorkspaceOrProjectOwnersClusterWide(ctx context.Context, reqPath string, q url.Values, rawMap map[string]any, local http.Handler) (owners []nodeOwnershipProof, hadUnreachable bool) {
	reqProjIDs, reqWSKeys := extractWorkspaceAndProjectSelectors(reqPath, q, rawMap)
	if len(reqProjIDs) == 0 && len(reqWSKeys) == 0 {
		return nil, false
	}

	indexItems := func(nodeID string, items []proxy.ProjectItem) {
		for _, item := range items {
			if item.URI != "" {
				h.indexWorkspaceObserved(item.URI, nodeID)
			} else if item.Path != "" {
				h.indexWorkspaceObserved(item.Path, nodeID)
			}
			if item.ID != "" {
				h.indexProjectID(item.ID, nodeID)
			}
		}
	}

	matchItems := func(items []proxy.ProjectItem) bool {
		for _, item := range items {
			for _, pid := range reqProjIDs {
				if strings.TrimSpace(item.ID) != "" && strings.TrimSpace(item.ID) == pid {
					return true
				}
			}
			for _, root := range []string{normalizeWorkspaceKey(item.URI), normalizeWorkspaceKey(item.Path)} {
				if root == "" {
					continue
				}
				for _, target := range reqWSKeys {
					if workspaceTargetMatchesRoot(target, root) {
						return true
					}
				}
			}
		}
		return false
	}

	var mu sync.Mutex
	foundMap := make(map[string]nodeOwnershipProof)
	var wg sync.WaitGroup

	check := func(remote *NodeConfig) {
		defer wg.Done()
		proof := proofFromLocalNode()
		if remote != nil {
			proof = proofFromNodeConfig(*remote)
		}
		code, body, err := h.ownershipProbe(ctx, local, remote, "/gateway/projects", "", nil)
		if err != nil && remote != nil {
			h.markNodeError(remote.ID, err)
		}
		items, valid := parseValidProjectsProbeResponse(code, body)
		current := h.proofMatchesCurrentNode(proof)
		if valid && current {
			indexItems(proof.NodeID, items)
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil || !valid || !current {
			hadUnreachable = true
		} else if matchItems(items) {
			foundMap[proof.NodeID] = proof
		}
	}
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go check(nil)
	}
	for _, node := range h.enabledRemoteNodes() {
		wg.Add(1)
		go check(&node)
	}
	wg.Wait()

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

func (h *Hub) collectWorkspaceAndProjectCandidateNodes(q url.Values, rawMap map[string]any) []string {
	cand := make(map[string]bool)
	addAll := func(nodes []string) {
		for _, nid := range nodes {
			if nid != "" {
				cand[nid] = true
			}
		}
	}

	if q != nil {
		_, pids := queryValuesFold(q, "projectId")
		for _, pid := range pids {
			if strings.TrimSpace(pid) != "" {
				addAll(h.lookupProjectIDNodes(pid))
			}
		}
		for _, key := range hubExplicitQueryPathKeys {
			_, vals := queryValuesFold(q, key)
			for _, rawVal := range vals {
				if strings.TrimSpace(rawVal) != "" {
					addAll(h.lookupWorkspaceNodes(rawVal))
				}
			}
		}
	}

	var collectMap func(m map[string]any)
	collectMap = func(m map[string]any) {
		if m == nil {
			return
		}
		if _, rawPID, ok := mapLookupFold(m, "projectId"); ok {
			if pid, _ := rawPID.(string); strings.TrimSpace(pid) != "" {
				addAll(h.lookupProjectIDNodes(pid))
			}
		}
		for _, field := range hubExplicitJSONPathKeys {
			if _, rawV, ok := mapLookupFold(m, field); ok {
				if rawVal, _ := rawV.(string); strings.TrimSpace(rawVal) != "" {
					addAll(h.lookupWorkspaceNodes(rawVal))
				}
			}
		}
		for _, sliceKey := range hubExplicitJSONSlicePathKeys {
			if _, rawSlice, ok := mapLookupFold(m, sliceKey); ok {
				if uris, sOK := rawSlice.([]any); sOK {
					for _, u := range uris {
						if us, _ := u.(string); strings.TrimSpace(us) != "" {
							addAll(h.lookupWorkspaceNodes(us))
						}
					}
				}
			}
		}
		if _, rawCalls, ok := mapLookupFold(m, "calls"); ok {
			if calls, cOK := rawCalls.([]any); cOK {
				for _, c := range calls {
					if cm, cmOK := c.(map[string]any); cmOK {
						if _, rawSub, bOK := mapLookupFold(cm, "body"); bOK {
							if subBody, sbOK := rawSub.(map[string]any); sbOK {
								collectMap(subBody)
							}
						}
					}
				}
			}
		}
	}
	collectMap(rawMap)

	if len(cand) == 0 {
		return nil
	}
	out := make([]string, 0, len(cand))
	for nid := range cand {
		out = append(out, nid)
	}
	sort.Strings(out)
	return out
}

// handleWorkspaceOrCreationRoute handles StartCascade, /gateway/cascade/new, /gateway/worktree/*,
// /gateway/git/*, /gateway/projects/*, /gateway/conversations/move-project, and /gateway/search/code|files.
// It strictly runs two-phase target resolution: Phase 1 collects & validates all explicit targets
// without consulting caches; Phase 2 infers unique ownership only when zero explicit targets exist,
// rejecting purged/unknown cascades with 404 and multi-node workspace/project ambiguity with 409.
func (h *Hub) handleWorkspaceOrCreationRoute(w http.ResponseWriter, r *http.Request, local http.Handler) {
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
	if selErr := validateConsistentRepoWorkspaceSelectors(q, rawMap); selErr != nil {
		writeJSONError(w, http.StatusBadRequest, selErr.Error())
		return
	}

	if bodyModified && rawMap != nil {
		if patched, err := json.Marshal(rawMap); err == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}

	var overrideQuery *string
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}

	revision := h.store.routingRevision()
	inferredWrite := len(explicitTargets) == 0 && r.Method != http.MethodGet && r.Method != http.MethodHead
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
	} else {
		// Phase 2: Index inference ONLY when zero explicit targets were provided.
		if h.opts.Headless && len(h.enabledRemoteNodes()) == 0 {
			h.ensureLocalTargetAvailable(w, local)
			return
		}
		cid := extractCascadeIDFromQuery(q)
		if cid == "" && rawMap != nil {
			cid = extractCascadeIDFromMap(rawMap)
		}
		if cid != "" && inferredWrite && h.isMultiNode() {
			var status int
			var msg string
			remoteNode, useRemote, status, msg = h.resolveCascadeWrite(r.Context(), cid, local, revision)
			if status != 0 {
				writeJSONError(w, status, msg)
				return
			}
		} else if cid != "" {
			owners := h.lookupCascadeNodes(cid)
			if len(owners) > 1 {
				writeJSONError(w, http.StatusConflict, fmt.Sprintf("ambiguous cascade %s exists on multiple nodes; specify target node explicitly", cid))
				return
			}
			if len(owners) == 1 {
				var errStatus int
				var errMsg string
				remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(owners[0], local)
				if errStatus != 0 {
					writeJSONError(w, errStatus, errMsg)
					return
				}
			} else if h.isMultiNode() || h.isCascadePurged(cid) {
				// Never fall back to repoPath/workspace when a referenced cascadeId is unknown or purged!
				writeJSONError(w, http.StatusNotFound, fmt.Sprintf("cascade %s not found on any Hub node", cid))
				return
			} else {
				remoteNode, useRemote = h.pickDefaultTarget(r)
			}
		} else {
			isWriteOrGitOp := r.Method != http.MethodGet ||
				strings.HasPrefix(r.URL.Path, "/gateway/git/") ||
				strings.HasPrefix(r.URL.Path, "/gateway/worktree/")
			reqProjIDs, reqWSKeys := extractWorkspaceAndProjectSelectors(r.URL.Path, q, rawMap)
			hasSelector := len(reqProjIDs) > 0 || len(reqWSKeys) > 0
			candNodes := h.collectWorkspaceAndProjectCandidateNodes(q, rawMap)
			if len(candNodes) > 1 {
				if isWriteOrGitOp {
					writeJSONError(w, http.StatusConflict, "ambiguous workspace or project exists on multiple nodes; specify target node explicitly")
					return
				}
				remoteNode, useRemote = h.pickDefaultTarget(r)
			} else if hasSelector && h.isMultiNode() {
				liveOwners, hadUnreachable := h.verifyWorkspaceOrProjectOwnersClusterWide(r.Context(), r.URL.Path, q, rawMap, local)
				if len(liveOwners) > 1 {
					if isWriteOrGitOp {
						writeJSONError(w, http.StatusConflict, "ambiguous workspace or project exists on multiple nodes; specify target node explicitly")
						return
					}
					remoteNode, useRemote = h.pickDefaultTarget(r)
				} else if hadUnreachable && isWriteOrGitOp {
					writeJSONError(w, http.StatusServiceUnavailable, "unable to verify unique workspace ownership across Hub nodes (one or more nodes unreachable)")
					return
				} else if len(liveOwners) == 1 {
					var errStatus int
					var errMsg string
					remoteNode, useRemote, errStatus, errMsg = h.resolveProvenTargetNode(liveOwners[0], local)
					if errStatus != 0 {
						writeJSONError(w, errStatus, errMsg)
						return
					}
				} else if isWriteOrGitOp {
					writeJSONError(w, http.StatusConflict, "target node must be specified explicitly for workspace or git operations in multi-node Hub mode")
					return
				} else {
					remoteNode, useRemote = h.pickDefaultTarget(r)
				}
			} else if len(candNodes) == 1 {
				var errStatus int
				var errMsg string
				remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(candNodes[0], local)
				if errStatus != 0 {
					writeJSONError(w, errStatus, errMsg)
					return
				}
			} else {
				// Pure chat creation or unscoped standalone call
				remoteNode, useRemote = h.pickDefaultTarget(r)
			}
		}
	}

	if inferredWrite && !h.checkRoutingRevision(w, revision) {
		return
	}
	isCreation := r.URL.Path == "/gateway/cascade/new" ||
		isRPCMethod(r.URL.Path, "StartCascade") ||
		r.URL.Path == "/gateway/worktree/create"

	if !useRemote {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		if isCreation {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code >= 200 && rec.Code < 300 {
				if cid := extractNewCascadeIDFromResponse(rec.Body.Bytes()); cid != "" {
					h.recordCreatedCascade(cid, proofFromLocalNode(), revision)
				}
				h.BumpEvents()
			}
			copyResponseHeaders(w.Header(), rec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	var hooks *forwardHooks
	if isCreation {
		hooks = &forwardHooks{
			inspectBody: func(statusCode int, respBody []byte) {
				if statusCode >= 200 && statusCode < 300 {
					if cid := extractNewCascadeIDFromResponse(respBody); cid != "" {
						h.recordCreatedCascade(cid, proofFromNodeConfig(remoteNode), revision)
					}
					h.BumpEvents()
				}
			},
		}
	}
	h.forwardHTTPToNode(w, r, remoteNode, "", overrideQuery, bodyBytes, hooks)
}

// handleHubFSRoute routes /gateway/fs/* (dirs, mkdir) strictly to the target node without ever
// falling back to local Node A directories when a remote node is unknown, offline, or lacks /gateway/fs/*.
func (h *Hub) handleHubFSRoute(w http.ResponseWriter, r *http.Request, local http.Handler) {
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
		if patched, err := json.Marshal(rawMap); err == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}
	cleanQuery := q.Encode()
	if queryModified {
		r.URL.RawQuery = cleanQuery
	}

	revision := h.store.routingRevision()
	inferredWrite := len(explicitTargets) == 0 && r.Method != http.MethodGet && r.Method != http.MethodHead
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
	} else {
		candNodes := h.collectWorkspaceAndProjectCandidateNodes(q, rawMap)
		if len(candNodes) > 1 {
			writeJSONError(w, http.StatusConflict, "ambiguous directory path exists on multiple nodes; specify target node explicitly")
			return
		} else if inferredWrite && h.isMultiNode() {
			owners, unknown := h.verifyWorkspaceOrProjectOwnersClusterWide(r.Context(), r.URL.Path, q, rawMap, local)
			if unknown {
				writeJSONError(w, http.StatusServiceUnavailable, "unable to verify directory ownership on all nodes")
				return
			}
			if len(owners) != 1 {
				writeJSONError(w, http.StatusConflict, "specify a unique directory target node")
				return
			}
			var status int
			var msg string
			remoteNode, useRemote, status, msg = h.resolveProvenTargetNode(owners[0], local)
			if status != 0 {
				writeJSONError(w, status, msg)
				return
			}
		} else if len(candNodes) == 1 {
			var errStatus int
			var errMsg string
			remoteNode, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(candNodes[0], local)
			if errStatus != 0 {
				writeJSONError(w, errStatus, errMsg)
				return
			}
		} else {
			remoteNode, useRemote = h.pickDefaultTarget(r)
		}
	}

	if inferredWrite && !h.checkRoutingRevision(w, revision) {
		return
	}
	if !useRemote {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	timeout := h.listTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	contentType := r.Header.Get("Content-Type")
	if contentType == "" && len(bodyBytes) > 0 {
		contentType = "application/json"
	}
	code, respHdr, respBody, reqErr := h.doNodeRequest(ctx, h.listClient, remoteNode, r.Method, r.URL.Path, cleanQuery, bodyBytes, contentType)
	if reqErr != nil {
		h.markNodeError(remoteNode.ID, reqErr)
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unreachable: %v", remoteNode.ID, reqErr))
		return
	}
	if code == http.StatusNotFound || code == http.StatusNotImplemented {
		writeJSON(w, http.StatusNotImplemented, map[string]any{
			"ok":     false,
			"code":   "remote_fs_unsupported",
			"nodeId": remoteNode.ID,
			"error":  fmt.Sprintf("remote node %s does not support remote directory browsing (%s)", remoteNode.ID, r.URL.Path),
		})
		return
	}
	if respHdr != nil {
		copyResponseHeaders(w.Header(), respHdr, true)
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(respBody)))
	w.WriteHeader(code)
	_, _ = w.Write(respBody)
}

// =========================================================================
// Phase 2B: Cross-Node Attachment Upload & Lazy Replication
// =========================================================================

// resolveExplicitTargetNode validates an explicitly requested or hint-resolved targetNodeID.
// Returns errStatus=404 for unknown/deleted remote nodes and errStatus=503 for disabled nodes
// or "local" when running in Headless mode without a local engine.
func (h *Hub) resolveExplicitTargetNode(targetNodeID string, local http.Handler) (remote NodeConfig, useRemote bool, errStatus int, errMsg string) {
	id := strings.TrimSpace(targetNodeID)
	if id == "" {
		return NodeConfig{}, false, 0, ""
	}
	if strings.EqualFold(id, LocalNodeID) {
		if h.opts.Headless || local == nil {
			return NodeConfig{}, false, http.StatusServiceUnavailable, "local node is unavailable in headless hub mode"
		}
		return NodeConfig{}, false, 0, ""
	}
	node, ok := h.store.GetNodeByID(id)
	if !ok {
		return NodeConfig{}, false, http.StatusNotFound, fmt.Sprintf("node %s not found", id)
	}
	if !node.Enabled {
		return NodeConfig{}, false, http.StatusServiceUnavailable, fmt.Sprintf("node %s is disabled", id)
	}
	return node, true, 0, ""
}

func (h *Hub) ensureLocalTargetAvailable(w http.ResponseWriter, local http.Handler) bool {
	if h.opts.Headless || local == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no available active node in headless hub mode")
		return false
	}
	return true
}

type readCloserOverlay struct {
	io.Reader
	io.Closer
}

func (h *Hub) handleHubAttachmentUpload(w http.ResponseWriter, r *http.Request, local http.Handler) {
	q := r.URL.Query()
	var overrideQuery *string
	var peekedMap map[string]any
	// When no X-File-Name header is present (e.g. JSON envelope callers), peek up to 64 KiB
	// without losing stream bytes to extract explicit nodeId / encoded projectId / URI hints.
	if strings.TrimSpace(r.Header.Get("X-File-Name")) == "" && r.Body != nil {
		head, _ := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		origBody := r.Body
		r.Body = readCloserOverlay{Reader: io.MultiReader(bytes.NewReader(head), origBody), Closer: origBody}
		if len(head) < 64*1024 {
			if trimmed := bytes.TrimSpace(head); len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
				if dupErr := validateNoDuplicateJSONKeys(trimmed); dupErr != nil {
					writeJSONError(w, http.StatusBadRequest, dupErr.Error())
					return
				}
				_ = json.Unmarshal(trimmed, &peekedMap)
			}
		}
	}

	explicitTargets, queryModified, _, explicitErr := h.collectAndStripExplicitTargets(r, q, peekedMap)
	if explicitErr != "" {
		writeJSONError(w, http.StatusBadRequest, explicitErr)
		return
	}
	if len(explicitTargets) > 1 {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("conflicting explicit target nodes: %s", strings.Join(explicitTargets, ", ")))
		return
	}
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}

	revision := h.store.routingRevision()
	var node NodeConfig
	var useRemote bool
	var status int
	var msg string
	if len(explicitTargets) == 1 {
		node, useRemote, status, msg = h.resolveExplicitTargetNode(explicitTargets[0], local)
	} else {
		cid := extractCascadeIDFromQuery(q)
		if cid == "" && peekedMap != nil {
			cid = extractCascadeIDFromMap(peekedMap)
		}
		if cid != "" && (h.isMultiNode() || h.isCascadePurged(cid)) {
			node, useRemote, status, msg = h.resolveCascadeWrite(r.Context(), cid, local, revision)
		}
		if !h.checkRoutingRevision(w, revision) {
			return
		}
	}
	if status != 0 {
		writeJSONError(w, status, msg)
		return
	}
	if useRemote {
		h.forwardHTTPToNode(w, r, node, "", overrideQuery, nil, &forwardHooks{
			inspectBody: func(statusCode int, respBody []byte) {
				if statusCode >= 200 && statusCode < 300 {
					var att proxy.Attachment
					if json.Unmarshal(respBody, &att) == nil && att.ID != "" {
						h.indexMu.Lock()
						entry := h.attachments[att.ID]
						if entry == nil {
							entry = &localAttachmentEntry{replicated: make(map[string]proxy.Attachment)}
							h.attachments[att.ID] = entry
						}
						entry.replicated[node.ID] = att
						h.indexMu.Unlock()
					}
				}
			},
		})
		return
	} else if h.opts.Headless && len(h.filteredRemoteNodes(r)) == 0 {
		writeJSONError(w, http.StatusServiceUnavailable, "no available active node in headless hub mode")
		return
	}
	if local == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "local attachment inbox unavailable")
		return
	}

	// Default path: stage attachment in Hub's local inbox (works even in headless mode when active remote nodes exist!)
	// and index its local path so SendUserCascadeMessage can lazily replicate it to whichever remote node
	// ultimately owns the target conversation.
	rec := httptest.NewRecorder()
	local.ServeHTTP(rec, cloneLocalRequest(r, nil))
	respBytes := rec.Body.Bytes()
	if rec.Code >= 200 && rec.Code < 300 {
		var att proxy.Attachment
		if json.Unmarshal(respBytes, &att) == nil && att.ID != "" {
			h.indexMu.Lock()
			entry := h.attachments[att.ID]
			if entry == nil {
				entry = &localAttachmentEntry{replicated: make(map[string]proxy.Attachment)}
				h.attachments[att.ID] = entry
			}
			entry.local = att
			h.indexMu.Unlock()
		}
	}
	copyResponseHeaders(w.Header(), rec.Header(), true)
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(rec.Code)
	_, _ = w.Write(respBytes)
}

// replicateAttachmentsForRemoteNode ensures any attachment IDs referenced by a SendUserCascadeMessage
// (or /gateway/btw/start) payload exist on the target remote node, uploading missing files from Hub's
// local inbox and rewriting any embedded Hub disk paths to the remote node's disk paths.
func (h *Hub) replicateAttachmentsForRemoteNode(ctx context.Context, node NodeConfig, rawMap map[string]any) ([]byte, bool, error) {
	ids := collectAttachmentIDsFromMessageMap(rawMap)
	if len(ids) == 0 {
		return nil, false, nil
	}

	pathReplacements := make(map[string]string)
	for _, id := range ids {
		localAtt, remoteAtt, alreadyOnNode := h.lookupAttachmentState(id, node.ID)
		if alreadyOnNode {
			if localAtt.Path != "" && remoteAtt.Path != "" && localAtt.Path != remoteAtt.Path {
				pathReplacements[localAtt.Path] = remoteAtt.Path
			}
			continue
		}

		// Locate attachment file on Hub disk (from memory index or inbox scan).
		if localAtt.Path == "" {
			if found, ok := proxy.FindAttachmentByID(id); ok {
				localAtt = found
			} else {
				// Attachment may have been uploaded directly to the remote node previously; let remote resolve it.
				continue
			}
		}

		uploaded, err := h.uploadFileToRemoteNode(ctx, node, localAtt)
		if err != nil {
			return nil, false, err
		}
		h.recordReplicatedAttachment(id, localAtt, node.ID, uploaded)
		if localAtt.Path != "" && uploaded.Path != "" && localAtt.Path != uploaded.Path {
			pathReplacements[localAtt.Path] = uploaded.Path
		}
	}

	if len(pathReplacements) == 0 {
		return nil, false, nil
	}

	rewriteStrings := func(s string) (string, bool) {
		orig := s
		for oldPath, newPath := range pathReplacements {
			if strings.Contains(s, oldPath) {
				s = strings.ReplaceAll(s, oldPath, newPath)
			}
		}
		return s, s != orig
	}

	changed := false
	for _, field := range []string{"text", "question", "message", "quote"} {
		if t, ok := rawMap[field].(string); ok {
			if nt, mod := rewriteStrings(t); mod {
				rawMap[field] = nt
				changed = true
			}
		}
	}
	if items, ok := rawMap["items"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					if nt, mod := rewriteStrings(t); mod {
						m["text"] = nt
						changed = true
					}
				}
			}
		}
	}
	if !changed {
		return nil, false, nil
	}
	out, err := json.Marshal(rawMap)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

func collectAttachmentIDsFromMessageMap(rawMap map[string]any) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}

	if raw, ok := rawMap["attachments"].([]any); ok {
		for _, item := range raw {
			switch v := item.(type) {
			case string:
				add(v)
			case map[string]any:
				if id, ok := v["id"].(string); ok {
					add(id)
				}
			}
		}
	}
	for _, field := range []string{"text", "question", "message", "quote"} {
		if t, ok := rawMap[field].(string); ok {
			for _, id := range proxy.ExtractAttachmentIDsFromText(t) {
				add(id)
			}
		}
	}
	if items, ok := rawMap["items"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					for _, id := range proxy.ExtractAttachmentIDsFromText(t) {
						add(id)
					}
				}
			}
		}
	}
	return out
}

func (h *Hub) lookupAttachmentState(id, nodeID string) (localAtt proxy.Attachment, remoteAtt proxy.Attachment, alreadyOnNode bool) {
	h.indexMu.RLock()
	defer h.indexMu.RUnlock()
	entry := h.attachments[id]
	if entry == nil {
		return proxy.Attachment{}, proxy.Attachment{}, false
	}
	localAtt = entry.local
	if r, ok := entry.replicated[nodeID]; ok {
		return localAtt, r, true
	}
	return localAtt, proxy.Attachment{}, false
}

func (h *Hub) recordReplicatedAttachment(id string, localAtt proxy.Attachment, nodeID string, remoteAtt proxy.Attachment) {
	h.indexMu.Lock()
	defer h.indexMu.Unlock()
	entry := h.attachments[id]
	if entry == nil {
		entry = &localAttachmentEntry{replicated: make(map[string]proxy.Attachment)}
		h.attachments[id] = entry
	}
	if localAtt.Path != "" {
		entry.local = localAtt
	}
	entry.replicated[nodeID] = remoteAtt
}

func (h *Hub) uploadFileToRemoteNode(ctx context.Context, node NodeConfig, localAtt proxy.Attachment) (proxy.Attachment, error) {
	f, err := os.Open(localAtt.Path)
	if err != nil {
		return proxy.Attachment{}, fmt.Errorf("open hub attachment %s: %w", localAtt.ID, err)
	}
	defer f.Close()

	name := localAtt.Name
	if name == "" {
		name = filepath.Base(localAtt.Path)
	}
	targetURL, err := buildNodeURL(node.BaseURL, "/api/v1/attachments", "")
	if err != nil {
		return proxy.Attachment{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, f)
	if err != nil {
		return proxy.Attachment{}, err
	}
	h.applyNodeHeaders(req.Header, nil, node)
	req.Header.Set("X-File-Name", url.PathEscape(name))
	if localAtt.Mime != "" {
		req.Header.Set("Content-Type", localAtt.Mime)
	} else {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	if st, err := f.Stat(); err == nil {
		req.ContentLength = st.Size()
	}

	resp, err := h.streamClient.Do(req)
	if err != nil {
		return proxy.Attachment{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return proxy.Attachment{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return proxy.Attachment{}, fmt.Errorf("remote attachment upload HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	var uploaded proxy.Attachment
	if err := json.Unmarshal(respBody, &uploaded); err != nil {
		return proxy.Attachment{}, fmt.Errorf("decode remote attachment response: %w", err)
	}
	return uploaded, nil
}

// =========================================================================
// Phase 2C: Cross-Node File & Artifact Reading
// =========================================================================

func (h *Hub) handleCrossNodeFile(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, rawMap, ok := h.readAndValidateHubBody(w, r, maxHubJSONBodyBytes, false)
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
		if patched, err := json.Marshal(rawMap); err == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}

	rawURI := strings.TrimSpace(q.Get("uri"))
	if rawURI == "" && rawMap != nil {
		for _, field := range []string{"uri", "workspaceUri", "path"} {
			if v, _ := rawMap[field].(string); strings.TrimSpace(v) != "" {
				rawURI = strings.TrimSpace(v)
				break
			}
		}
	}

	targetNodeID := ""
	if len(explicitTargets) == 1 {
		targetNodeID = explicitTargets[0]
	} else {
		if pid := firstNonEmpty(q.Get("projectId")); pid != "" {
			if nid, ok := h.lookupProjectIDNode(pid); ok {
				targetNodeID = nid
			}
		}
		if targetNodeID == "" && rawMap != nil {
			if pid, _ := rawMap["projectId"].(string); strings.TrimSpace(pid) != "" {
				if nid, ok := h.lookupProjectIDNode(strings.TrimSpace(pid)); ok {
					targetNodeID = nid
				}
			}
		}
		if targetNodeID == "" && rawMap != nil {
			if cid := extractCascadeIDFromMap(rawMap); cid != "" {
				if nid, ok := h.lookupCascadeNode(cid); ok {
					targetNodeID = nid
				}
			}
		}
		if targetNodeID == "" {
			if cid := extractCascadeIDFromQuery(q); cid != "" {
				if nid, ok := h.lookupCascadeNode(cid); ok {
					targetNodeID = nid
				}
			}
		}
		if targetNodeID == "" {
			for _, candidate := range []string{rawURI, r.URL.Path} {
				if m := brainCascadeRe.FindStringSubmatch(candidate); len(m) >= 2 {
					if nid, ok := h.lookupCascadeNode(m[1]); ok {
						targetNodeID = nid
						break
					}
				}
			}
		}
		if targetNodeID == "" && rawURI != "" {
			if nid, ok := h.lookupUniqueWorkspaceNode(rawURI); ok {
				targetNodeID = nid
			}
		}
	}

	var overrideQuery *string
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}

	// Explicit or resolved target node: strictly validate without falling through on 404/503!
	if targetNodeID != "" {
		node, useRemote, errStatus, errMsg := h.resolveExplicitTargetNode(targetNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		if useRemote {
			h.forwardHTTPToNode(w, r, node, "", overrideQuery, bodyBytes, nil)
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	// Ambiguous file path: if non-headless, check local first; if missing locally (or headless),
	// probe online remote nodes concurrently and serve the first 200/206 response!
	var localProbeRec *httptest.ResponseRecorder
	if !h.opts.Headless && local != nil {
		if r.URL.Path == "/api/v1/files/raw" {
			// Avoid buffering large raw files when present locally: check path existence directly.
			if localPath, err := proxy.ResolveLocalFilePath(rawURI, q.Get("cascade_id")); err == nil {
				if st, sErr := os.Stat(localPath); sErr == nil && st.Mode().IsRegular() {
					local.ServeHTTP(w, r)
					return
				}
			}
		} else {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code == http.StatusOK || rec.Code == http.StatusPartialContent {
				copyResponseHeaders(w.Header(), rec.Header(), true)
				w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
				w.WriteHeader(rec.Code)
				_, _ = w.Write(rec.Body.Bytes())
				return
			}
			localProbeRec = rec
		}
	}

	// Fallback parallel probe across online remote nodes
	remoteNodes := h.filteredRemoteNodes(r)
	if len(remoteNodes) == 0 {
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		if localProbeRec != nil {
			copyResponseHeaders(w.Header(), localProbeRec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(localProbeRec.Body.Len()))
			w.WriteHeader(localProbeRec.Code)
			_, _ = w.Write(localProbeRec.Body.Bytes())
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
			probeMethod := http.MethodGet
			if r.URL.Path == "/api/v1/files/raw" {
				probeMethod = http.MethodHead
			}
			code, _, _, err := h.doNodeRequest(probeCtx, h.listClient, node, probeMethod, r.URL.Path, r.URL.RawQuery, nil, "")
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
		h.forwardHTTPToNode(w, r, hitNode, "", overrideQuery, bodyBytes, nil)
		return
	}

	if !h.opts.Headless && local != nil {
		if localProbeRec != nil {
			copyResponseHeaders(w.Header(), localProbeRec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(localProbeRec.Body.Len()))
			w.WriteHeader(localProbeRec.Code)
			_, _ = w.Write(localProbeRec.Body.Bytes())
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	writeJSONError(w, http.StatusNotFound, "file not found on any online node")
}

// =========================================================================
// Phase 2D: Cross-Node Search, Background Tasks, & Permission Broadcast
// =========================================================================

func (h *Hub) handleAggregatedSearch(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read search body")
		return
	}
	var req struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	multiNode := h.isMultiNode()
	remoteNodes := h.filteredRemoteNodes(r)
	includeLocal := h.includeLocalInAggregation(r)

	var merged []proxy.ConversationSearchResult
	seen := make(map[string]bool)
	var mu sync.Mutex
	var wg sync.WaitGroup

	appendResults := func(nodeID, nodeName string, raw []byte) {
		var parsed proxy.ConversationSearchResponse
		if json.Unmarshal(raw, &parsed) != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for _, item := range parsed.Results {
			if item.CascadeID == "" || seen[item.CascadeID] {
				continue
			}
			if !h.indexCascade(item.CascadeID, nodeID) {
				// Another active node already owns this cascadeId; do not let a conflicting
				// node hijack routing or shadow the real owner's search result.
				continue
			}
			seen[item.CascadeID] = true
			if item.ParentConversationID != "" {
				h.indexCascade(item.ParentConversationID, nodeID)
			}
			if multiNode {
				item.WorkspaceName = prefixWorkspaceWithNode(nodeName, item.WorkspaceName)
			}
			merged = append(merged, item)
		}
	}

	if includeLocal {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code == http.StatusOK {
				appendResults(LocalNodeID, h.localNodeDisplayName(), rec.Body.Bytes())
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/SearchConversations",
				"", bodyBytes, "application/json",
			)
			if reqErr == nil && code == http.StatusOK {
				appendResults(node.ID, node.Name, respBody)
			}
		}(n)
	}
	wg.Wait()

	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].LastModifiedTime > merged[j].LastModifiedTime
	})
	if req.Limit > 0 && len(merged) > req.Limit {
		merged = merged[:req.Limit]
	}
	if merged == nil {
		merged = []proxy.ConversationSearchResult{}
	}

	respBytes, _ := json.Marshal(proxy.ConversationSearchResponse{Results: merged})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

func (h *Hub) handleAggregatedBackgroundTasks(w http.ResponseWriter, r *http.Request, local http.Handler) {
	multiNode := h.isMultiNode()
	remoteNodes := h.filteredRemoteNodes(r)
	includeLocal := h.includeLocalInAggregation(r)

	var merged []proxy.GlobalBackgroundTaskItem
	var mu sync.Mutex
	var wg sync.WaitGroup

	appendTasks := func(nodeID, nodeName string, raw []byte) {
		var env struct {
			Tasks []proxy.GlobalBackgroundTaskItem `json:"tasks"`
		}
		if json.Unmarshal(raw, &env) != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for _, t := range env.Tasks {
			if t.ConversationID != "" {
				h.indexCascade(t.ConversationID, nodeID)
			}
			if t.TaskID != "" {
				h.indexTask(t.TaskID, nodeID)
			}
			if t.LogURI != "" {
				h.indexTask(t.LogURI, nodeID)
			}
			if multiNode {
				t.WorkspaceName = prefixWorkspaceWithNode(nodeName, t.WorkspaceName)
			}
			merged = append(merged, t)
		}
	}

	if includeLocal {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, nil))
			if rec.Code == http.StatusOK {
				appendTasks(LocalNodeID, h.localNodeDisplayName(), rec.Body.Bytes())
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(ctx, h.listClient, node, http.MethodGet, "/gateway/tasks/background", "", nil, "")
			if reqErr == nil && code == http.StatusOK {
				appendTasks(node.ID, node.Name, respBody)
			}
		}(n)
	}
	wg.Wait()

	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].StartTime != merged[j].StartTime {
			return merged[i].StartTime > merged[j].StartTime
		}
		return merged[i].ConversationID < merged[j].ConversationID
	})
	if merged == nil {
		merged = []proxy.GlobalBackgroundTaskItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": merged})
}

func (h *Hub) handleBackgroundTaskLogRoute(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, rawMap, ok := h.readAndValidateHubBody(w, r, 16*1024, true)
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
		if patched, err := json.Marshal(rawMap); err == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}
	var overrideQuery *string
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}

	var req struct {
		ConversationID string `json:"conversationId"`
		TaskID         string `json:"taskId"`
		LogURI         string `json:"logUri"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	targetNodeID := ""
	if len(explicitTargets) == 1 {
		targetNodeID = explicitTargets[0]
	}
	if targetNodeID == "" && req.ConversationID != "" {
		if nid, ok := h.lookupCascadeNode(req.ConversationID); ok {
			targetNodeID = nid
		}
	}
	if targetNodeID == "" && req.TaskID != "" {
		if nid, ok := h.lookupTaskNode(req.TaskID); ok {
			targetNodeID = nid
		}
	}
	if targetNodeID == "" && req.LogURI != "" {
		if nid, ok := h.lookupTaskNode(req.LogURI); ok {
			targetNodeID = nid
		}
	}

	if targetNodeID != "" {
		node, useRemote, errStatus, errMsg := h.resolveExplicitTargetNode(targetNodeID, local)
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		if useRemote {
			h.forwardHTTPToNode(w, r, node, "", overrideQuery, bodyBytes, nil)
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	if remote, useRemote := h.pickDefaultTarget(r); useRemote {
		h.forwardHTTPToNode(w, r, remote, "", overrideQuery, bodyBytes, nil)
		return
	}
	if !h.ensureLocalTargetAvailable(w, local) {
		return
	}
	local.ServeHTTP(w, r)
}

func (h *Hub) handleHubPermissions(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method == http.MethodGet {
		if remote, useRemote := h.pickDefaultTarget(r); useRemote {
			h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
			return
		}
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPost {
		local.ServeHTTP(w, r)
		return
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read permissions body")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	// Broadcast permission update to all enabled remote nodes concurrently.
	remoteNodes := h.store.ListNodes()
	var firstRemoteBody []byte
	var firstRemoteStatus int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, n := range remoteNodes {
		if !n.Enabled {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(ctx, h.listClient, node, http.MethodPost, "/gateway/permissions", "", bodyBytes, "application/json")
			if reqErr != nil {
				slog.Warn("[Hub] Failed to sync permissions to node", "node", node.ID, "err", reqErr)
				return
			}
			mu.Lock()
			if firstRemoteStatus == 0 && code >= 200 && code < 300 {
				firstRemoteStatus = code
				firstRemoteBody = respBody
			}
			mu.Unlock()
		}(n)
	}

	if !h.opts.Headless {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
		wg.Wait()
		copyResponseHeaders(w.Header(), rec.Header(), true)
		w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}

	wg.Wait()
	if firstRemoteStatus > 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(firstRemoteBody)))
		w.WriteHeader(firstRemoteStatus)
		_, _ = w.Write(firstRemoteBody)
		return
	}
	writeJSONError(w, http.StatusBadGateway, "no online nodes accepted permission update")
}

func (h *Hub) handleHubAIAssistModels(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if remote, useRemote := h.pickDefaultTarget(r); useRemote {
		h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
		return
	}
	if !h.ensureLocalTargetAvailable(w, local) {
		return
	}
	local.ServeHTTP(w, r)
}

func (h *Hub) handleHubAIAssistPrefs(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method == http.MethodGet {
		if remote, useRemote := h.pickDefaultTarget(r); useRemote {
			h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
			return
		}
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPatch && r.Method != http.MethodPut {
		local.ServeHTTP(w, r)
		return
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 32*1024))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read ai-assist prefs body")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	// Never broadcast custom API keys or live connection tests across LAN nodes (avoids replicating
	// plaintext secrets to peer disks and hitting the 1.5s listTimeout during upstream LLM pings).
	var sensitiveCheck struct {
		EngineMode              *string `json:"engineMode"`
		CustomBaseURL           *string `json:"customBaseUrl"`
		CustomModel             *string `json:"customModel"`
		CustomAPIKey            *string `json:"customApiKey"`
		NextPromptEngineMode    *string `json:"nextPromptEngineMode"`
		NextPromptCustomBaseURL *string `json:"nextPromptCustomBaseUrl"`
		NextPromptCustomModel   *string `json:"nextPromptCustomModel"`
		NextPromptCustomAPIKey  *string `json:"nextPromptCustomApiKey"`
		TestConnection          *bool   `json:"testConnection"`
	}
	if json.Unmarshal(bodyBytes, &sensitiveCheck) == nil &&
		(sensitiveCheck.EngineMode != nil ||
			sensitiveCheck.CustomBaseURL != nil ||
			sensitiveCheck.CustomModel != nil ||
			sensitiveCheck.CustomAPIKey != nil ||
			sensitiveCheck.NextPromptEngineMode != nil ||
			sensitiveCheck.NextPromptCustomBaseURL != nil ||
			sensitiveCheck.NextPromptCustomModel != nil ||
			sensitiveCheck.NextPromptCustomAPIKey != nil ||
			(sensitiveCheck.TestConnection != nil && *sensitiveCheck.TestConnection)) {
		if remote, useRemote := h.pickDefaultTarget(r); useRemote {
			h.forwardHTTPToNode(w, cloneLocalRequest(r, bodyBytes), remote, "", nil, nil, nil)
			return
		}
		if !h.ensureLocalTargetAvailable(w, local) {
			return
		}
		local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
		return
	}

	// Broadcast AI Assist preference changes to all enabled remote nodes concurrently,
	// preserving Accept-Language so each node resolves auto-locale cleanly.
	remoteNodes := h.store.ListNodes()
	var firstRemoteBody []byte
	var firstRemoteStatus int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, n := range remoteNodes {
		if !n.Enabled {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			targetURL, uErr := buildNodeURL(node.BaseURL, "/gateway/ai-assist/prefs", r.URL.RawQuery)
			if uErr != nil {
				return
			}
			req, reqErr := http.NewRequestWithContext(ctx, r.Method, targetURL, bytes.NewReader(bodyBytes))
			if reqErr != nil {
				return
			}
			h.applyNodeHeaders(req.Header, r.Header, node)
			req.Header.Set("Content-Type", "application/json")
			resp, doErr := h.listClient.Do(req)
			if doErr != nil {
				slog.Warn("[Hub] Failed to sync AI Assist prefs to node", "node", node.ID, "err", doErr)
				return
			}
			defer resp.Body.Close()
			respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
			mu.Lock()
			if firstRemoteStatus == 0 && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				firstRemoteStatus = resp.StatusCode
				firstRemoteBody = respBody
			}
			mu.Unlock()
		}(n)
	}

	if !h.opts.Headless {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
		wg.Wait()
		copyResponseHeaders(w.Header(), rec.Header(), true)
		w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}

	wg.Wait()
	if firstRemoteStatus > 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(firstRemoteBody)))
		w.WriteHeader(firstRemoteStatus)
		_, _ = w.Write(firstRemoteBody)
		return
	}
	writeJSONError(w, http.StatusBadGateway, "no online nodes accepted AI Assist preference update")
}

// =========================================================================
// Slash Commands: Scoped Single-Node Routing + Multi-Node Aggregation
// =========================================================================

// handleHubSlashCommands serves GET/POST /gateway/slash-commands in Hub mode.
// When the caller supplies a node, cascadeId, projectId, or workspaceUri hint (via query or JSON body),
// the request is routed strictly to that conversation/workspace's owning node so the returned menu
// contains only skills that node can actually execute (preventing cross-node 400 unknown slash command).
// When unscoped (legacy clients or global launchpad), commands from all active nodes are merged.
func (h *Hub) handleHubSlashCommands(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, rawMap, ok := h.readAndValidateHubBody(w, r, maxHubJSONBodyBytes, false)
	if !ok {
		return
	}

	q := r.URL.Query()
	explicitTargets, _, _, explicitErr := h.collectAndStripExplicitTargets(r, q, rawMap)
	if explicitErr != "" {
		writeJSONError(w, http.StatusBadRequest, explicitErr)
		return
	}
	if len(explicitTargets) > 1 {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("conflicting explicit target nodes: %s", strings.Join(explicitTargets, ", ")))
		return
	}

	targetNodeID := ""
	var targetProof *nodeOwnershipProof
	if len(explicitTargets) == 1 {
		targetNodeID = explicitTargets[0]
	} else {
		cascadeID := extractCascadeIDFromQuery(q)
		if cascadeID == "" && rawMap != nil {
			cascadeID = extractCascadeIDFromMap(rawMap)
		}
		if cascadeID != "" {
			if nid, found := h.lookupCascadeNode(cascadeID); found {
				targetNodeID = nid
			} else if len(h.enabledRemoteNodes()) > 0 {
				h.refreshCascadeIndexQuick(r.Context(), local)
				if nid, found := h.lookupCascadeNode(cascadeID); found {
					targetNodeID = nid
				} else if proof, found, _ := h.probeCascadeOwnerWithProof(r.Context(), cascadeID, local); found {
					targetProof = &proof
					targetNodeID = proof.NodeID
				}
			}
		}
		if targetNodeID == "" {
			candNodes := h.collectWorkspaceAndProjectCandidateNodes(q, rawMap)
			if len(candNodes) == 1 {
				targetNodeID = candNodes[0]
			}
		}
	}

	// Clean query forwarded downstream: preserve refresh=1 and targetLang (strip Hub routing hints)
	requestedTargetLang := strings.TrimSpace(q.Get("targetLang"))
	if requestedTargetLang == "" && rawMap != nil {
		if explicit, _ := rawMap["targetLang"].(string); strings.TrimSpace(explicit) != "" {
			requestedTargetLang = strings.TrimSpace(explicit)
		}
	}
	fwdValues := url.Values{}
	if q.Get("refresh") == "1" {
		fwdValues.Set("refresh", "1")
	}
	if requestedTargetLang != "" {
		fwdValues.Set("targetLang", requestedTargetLang)
	}
	forwardQ := fwdValues.Encode()
	var fwdBody []byte
	if r.Method == http.MethodPost {
		fwdBody = []byte("{}")
	}

	// 1. Scoped single-node routing
	if targetNodeID != "" {
		var (
			node      NodeConfig
			useRemote bool
			errStatus int
			errMsg    string
		)
		if targetProof != nil {
			node, useRemote, errStatus, errMsg = h.resolveProvenTargetNode(*targetProof, local)
		} else {
			node, useRemote, errStatus, errMsg = h.resolveExplicitTargetNode(targetNodeID, local)
		}
		if errStatus != 0 {
			writeJSONError(w, errStatus, errMsg)
			return
		}
		if useRemote {
			h.forwardHTTPToNode(w, r, node, "/gateway/slash-commands", &forwardQ, fwdBody, nil)
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	// 2. Unscoped path: aggregate across all active nodes (respecting activeFilter)
	includeLocal := h.includeLocalInAggregation(r) && local != nil
	remoteNodes := h.filteredRemoteNodes(r)

	if !includeLocal && len(remoteNodes) == 0 {
		writeJSONError(w, http.StatusServiceUnavailable, "no available active node in headless hub mode")
		return
	}
	if includeLocal && len(remoteNodes) == 0 {
		local.ServeHTTP(w, r)
		return
	}
	if !includeLocal && len(remoteNodes) == 1 {
		h.forwardHTTPToNode(w, r, remoteNodes[0], "/gateway/slash-commands", &forwardQ, fwdBody, nil)
		return
	}

	fetchTimeout := h.listTimeout
	if fetchTimeout < 2500*time.Millisecond {
		fetchTimeout = 2500 * time.Millisecond
	}

	type slashResult struct {
		commands []proxy.SlashCommandOption
		ok       bool
		status   int
		errBody  []byte
	}
	totalSources := len(remoteNodes)
	if includeLocal {
		totalSources++
	}
	results := make([]slashResult, totalSources)
	var wg sync.WaitGroup
	idx := 0

	if includeLocal {
		localIdx := idx
		idx++
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := cloneLocalRequest(r, fwdBody)
			req.URL.RawQuery = forwardQ
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				results[localIdx] = slashResult{status: rec.Code, errBody: rec.Body.Bytes()}
				return
			}
			var parsed proxy.SlashCommandsResponse
			if json.Unmarshal(rec.Body.Bytes(), &parsed) == nil {
				results[localIdx] = slashResult{commands: parsed.Commands, ok: true, status: http.StatusOK}
			}
		}()
	}

	for _, n := range remoteNodes {
		nodeIdx := idx
		idx++
		wg.Add(1)
		go func(slot int, node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), fetchTimeout)
			defer cancel()
			targetURL, uErr := buildNodeURL(node.BaseURL, "/gateway/slash-commands", forwardQ)
			if uErr != nil {
				return
			}
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
			if reqErr != nil {
				return
			}
			h.applyNodeHeaders(req.Header, r.Header, node)
			resp, doErr := h.rpcClient.Do(req)
			if doErr != nil {
				return
			}
			defer resp.Body.Close()
			respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			if readErr != nil {
				return
			}
			if resp.StatusCode != http.StatusOK {
				results[slot] = slashResult{status: resp.StatusCode, errBody: respBody}
				return
			}
			var parsed proxy.SlashCommandsResponse
			if json.Unmarshal(respBody, &parsed) == nil {
				results[slot] = slashResult{commands: parsed.Commands, ok: true, status: http.StatusOK}
			}
		}(nodeIdx, n)
	}
	wg.Wait()

	mergedByName := make(map[string]proxy.SlashCommandOption)
	anyOK := false
	for _, res := range results {
		if !res.ok {
			continue
		}
		anyOK = true
		for _, opt := range res.commands {
			if strings.TrimSpace(opt.Name) == "" {
				continue
			}
			existing, exists := mergedByName[opt.Name]
			if !exists {
				mergedByName[opt.Name] = opt
				continue
			}
			if existing.Kind != "system" && opt.Kind == "system" {
				existing.Kind = "system"
			}
			if existing.Title == "" && opt.Title != "" {
				existing.Title = opt.Title
			}
			if existing.Description == "" && opt.Description != "" {
				existing.Description = opt.Description
			}
			if opt.TranslatedDescription != "" {
				if existing.TranslatedDescription == "" ||
					(requestedTargetLang != "" && !strings.EqualFold(existing.TranslatedLang, requestedTargetLang) && strings.EqualFold(opt.TranslatedLang, requestedTargetLang)) {
					existing.TranslatedDescription = opt.TranslatedDescription
					existing.TranslatedLang = opt.TranslatedLang
				}
			}
			if existing.Icon == "" && opt.Icon != "" {
				existing.Icon = opt.Icon
			}
			if existing.DefinitionPath == "" && opt.DefinitionPath != "" {
				existing.DefinitionPath = opt.DefinitionPath
			}
			existing.UsageCount += opt.UsageCount
			mergedByName[opt.Name] = existing
		}
	}

	if !anyOK {
		for _, res := range results {
			if res.status == http.StatusServiceUnavailable {
				writeJSONError(w, http.StatusServiceUnavailable, "no active Antigravity upstream on Hub nodes")
				return
			}
		}
		writeJSONError(w, http.StatusBadGateway, "slash commands unavailable from Hub nodes")
		return
	}

	merged := make([]proxy.SlashCommandOption, 0, len(mergedByName))
	for _, opt := range mergedByName {
		merged = append(merged, opt)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Kind != merged[j].Kind {
			return merged[i].Kind == "system"
		}
		return merged[i].Name < merged[j].Name
	})

	writeJSON(w, http.StatusOK, proxy.SlashCommandsResponse{Commands: merged})
}
