package hub

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"

	"antigravity-mobile/internal/auth"
)

// Thread IDs and project paths are only unique within a node.
type codexProjectAssignments struct {
	HasNativeProjects    bool              `json:"hasNativeProjects"`
	ThreadProjectMap     map[string]string `json:"threadProjectMap,omitempty"`
	ProjectlessThreadIDs []string          `json:"projectlessThreadIds,omitempty"`
}

type codexProjectsSnapshot struct {
	codexProjectAssignments
	Projects     []map[string]any                   `json:"projects"`
	ByNode       map[string]codexProjectAssignments `json:"byNode,omitempty"`
	PartialNodes []string                           `json:"partialNodes,omitempty"`
}

// handleCodexProjectsList preserves each node's native order and IDs. A display
// filter narrows the results without changing the target of subsequent edits.
func (h *Hub) handleCodexProjectsList(w http.ResponseWriter, r *http.Request, local http.Handler, cleanQuery string) {
	nodes := make([]NodeConfig, 0)
	if h.includeLocalInAggregation(r) && local != nil {
		nodes = append(nodes, NodeConfig{ID: LocalNodeID, Name: h.localNodeDisplayName()})
	}
	for _, node := range h.filteredRemoteNodes(r) {
		if nodeSupportsEngine(node, "chatgpt") {
			nodes = append(nodes, node)
		}
	}
	results := make([]*codexProjectsSnapshot, len(nodes))
	var wg sync.WaitGroup
	for i, node := range nodes {
		wg.Go(func() {
			remote := node.ID != LocalNodeID
			code, hdr, body, _, _, err := h.executeCodexNodeHTTP(r.Context(), r, local, remote, node, r.URL.Path, cleanQuery, nil, h.listTimeout)
			if err != nil || (remote && !h.proofMatchesCurrentNode(proofFromNodeConfig(node))) {
				return
			}
			if isCodexEngineDisabledResponse(code, body) || code == http.StatusNotFound {
				// An older node can still provide the generic workspace picker.
				results[i] = &codexProjectsSnapshot{}
				return
			}
			var snap codexProjectsSnapshot
			if code != http.StatusOK || hdr.Get(HeaderHubPartialNodes) != "" ||
				json.Unmarshal(body, &snap) != nil || snap.Projects == nil || len(snap.PartialNodes) > 0 {
				return
			}
			for _, project := range snap.Projects {
				path, _ := project["path"].(string)
				if strings.TrimSpace(path) == "" || !snap.HasNativeProjects {
					return
				}
				project["nodeId"], project["nodeName"] = node.ID, node.Name
			}
			results[i] = &snap
		})
	}
	wg.Wait()

	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if pr != nil && !pr.IsAdmin() && !pr.CanAccessPlatform(auth.EngineChatGPT) {
		writeJSONError(w, http.StatusForbidden, "platform forbidden")
		return
	}

	merged := codexProjectsSnapshot{Projects: []map[string]any{}, ByNode: make(map[string]codexProjectAssignments)}
	for i, snap := range results {
		id := nodes[i].ID
		if snap == nil {
			merged.PartialNodes = append(merged.PartialNodes, id)
			continue
		}
		if pr != nil && !pr.IsAdmin() && pr.Permissions.ProjectMode != auth.ProjectModeAll {
			filteredProjs := make([]map[string]any, 0, len(snap.Projects))
			allowedPaths := make(map[string]bool)
			for _, proj := range snap.Projects {
				if canPrincipalAccessHubCodexProjectMap(pr, id, proj) {
					filteredProjs = append(filteredProjs, proj)
					if path, _ := proj["path"].(string); path != "" {
						allowedPaths[path] = true
					}
				}
			}
			filteredAssign := codexProjectAssignments{
				HasNativeProjects: snap.HasNativeProjects,
				ThreadProjectMap:  make(map[string]string),
			}
			for tid, path := range snap.ThreadProjectMap {
				if allowedPaths[path] {
					filteredAssign.ThreadProjectMap[tid] = path
				}
			}
			merged.Projects = append(merged.Projects, filteredProjs...)
			merged.ByNode[id] = filteredAssign
			merged.HasNativeProjects = merged.HasNativeProjects || snap.HasNativeProjects
			if id == LocalNodeID {
				merged.ThreadProjectMap, merged.ProjectlessThreadIDs = filteredAssign.ThreadProjectMap, nil
			}
			continue
		}
		merged.Projects = append(merged.Projects, snap.Projects...)
		merged.ByNode[id] = snap.codexProjectAssignments
		merged.HasNativeProjects = merged.HasNativeProjects || snap.HasNativeProjects
		if id == LocalNodeID {
			// Legacy clients only apply unqualified assignments to local threads.
			merged.ThreadProjectMap, merged.ProjectlessThreadIDs = snap.ThreadProjectMap, snap.ProjectlessThreadIDs
		}
	}
	if len(merged.ByNode) == 0 {
		writeJSONError(w, http.StatusServiceUnavailable, "no available Codex project snapshots")
		return
	}
	if len(merged.PartialNodes) != 0 {
		sort.Strings(merged.PartialNodes)
		w.Header().Set(HeaderHubPartialNodes, strings.Join(merged.PartialNodes, ","))
	}
	writeJSON(w, http.StatusOK, merged)
}
