package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// A successful creation explicitly binds the new ID to the responding node.
// List rows, notifications and partial probes are read hints only.
type createdCascadeOwner struct {
	proof    nodeOwnershipProof
	revision uint64
	expires  time.Time
}

func (h *Hub) recordCreatedCascade(id string, proof nodeOwnershipProof, revision uint64) {
	if id == "" || !h.proofMatchesCurrentNode(proof) || revision != h.store.routingRevision() || !h.indexCascade(id, proof.NodeID) {
		return
	}
	h.indexMu.Lock()
	defer h.indexMu.Unlock()
	now := time.Now()
	for key, owner := range h.createdCascades {
		if owner.revision != revision || !now.Before(owner.expires) {
			delete(h.createdCascades, key)
		}
	}
	h.createdCascades[id] = createdCascadeOwner{proof, revision, now.Add(30 * time.Second)}
}

func (h *Hub) checkRoutingRevision(w http.ResponseWriter, revision uint64) bool {
	if h.store.routingRevision() == revision {
		return true
	}
	writeJSONError(w, http.StatusConflict, "Hub membership or node configuration changed during ownership verification; retry request")
	return false
}

// resolveCascadeWrite checks all potential owners, even when a previous
// incomplete discovery populated the read index. Never use a default node.
func (h *Hub) resolveCascadeWrite(ctx context.Context, cid string, local http.Handler, revision uint64) (NodeConfig, bool, int, string) {
	if h.isCascadePurged(cid) {
		return NodeConfig{}, false, http.StatusNotFound, "cascade has been removed"
	}
	h.indexMu.RLock()
	created, ok := h.createdCascades[cid]
	h.indexMu.RUnlock()
	if ok && created.revision == revision && time.Now().Before(created.expires) {
		return h.resolveProvenTargetNode(created.proof, local)
	}
	var owners []nodeOwnershipProof
	var unknown bool
	if strings.HasPrefix(cid, "cx_") {
		owners, unknown = h.verifyCodexThreadOwnersClusterWide(ctx, rawCodexThreadID(cid), true, local)
	} else {
		owners, unknown = h.verifyCascadeWriteOwners(ctx, cid, local)
	}
	if revision != h.store.routingRevision() || len(owners) > 1 {
		return NodeConfig{}, false, http.StatusConflict, "ambiguous or changed cascade ownership; specify target node explicitly"
	}
	if unknown {
		return NodeConfig{}, false, http.StatusServiceUnavailable, "unable to verify cascade ownership on all nodes"
	}
	if len(owners) == 0 {
		return NodeConfig{}, false, http.StatusNotFound, "cascade not found on any Hub node"
	}
	owner := owners[0]
	h.indexCascade(cid, owner.NodeID)
	return h.resolveProvenTargetNode(owner, local)
}

// ownershipProbe accepts only complete responses. A 200 with a partial-node
// header cannot establish that an omitted target does not exist.
func (h *Hub) ownershipProbe(ctx context.Context, local http.Handler, remote *NodeConfig, path, query string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, h.listTimeout)
	defer cancel()
	method, contentType := http.MethodGet, ""
	if body != nil {
		method, contentType = http.MethodPost, "application/json"
	}
	var code int
	var hdr http.Header
	var data []byte
	if remote != nil {
		var err error
		code, hdr, data, err = h.doNodeRequest(ctx, h.listClient, *remote, method, path, query, body, contentType)
		if err != nil {
			return 0, nil, err
		}
	} else {
		req, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		req.URL.RawQuery = query
		req.Header.Set(HeaderHubForwarded, "1")
		if body != nil {
			req.Header.Set("Content-Type", contentType)
			req.Header.Set("Connect-Protocol-Version", "1")
		}
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, req)
		code, hdr, data = rec.Code, rec.Header(), rec.Body.Bytes()
	}
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	if strings.TrimSpace(hdr.Get(HeaderHubPartialNodes)) != "" || len(data) >= 32<<20 {
		return 0, nil, errors.New("incomplete node ownership response")
	}
	return code, data, nil
}

func (h *Hub) verifyCascadeWriteOwners(ctx context.Context, cid string, local http.Handler) ([]nodeOwnershipProof, bool) {
	const base = "/api/exa.language_server_pb.LanguageServerService/"
	detail, _ := json.Marshal(map[string]string{"cascadeId": cid})
	ctx, cancel := context.WithTimeout(ctx, h.listTimeout)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var owners []nodeOwnershipProof
	unknown := false
	onlyNotFound := true
	check := func(node NodeConfig) {
		defer wg.Done()
		proof := proofFromNodeConfig(node)
		if node.ID == LocalNodeID {
			proof = proofFromLocalNode()
		}
		var remote *NodeConfig
		if node.ID != LocalNodeID {
			remote = &node
		}
		code, body, err := h.ownershipProbe(ctx, local, remote, base+"GetAllCascadeTrajectories", "", []byte("{}"))
		var result map[string]any
		found, verified := false, false
		if err == nil && code == http.StatusOK && json.Unmarshal(body, &result) == nil && validProbeRecord(result) {
			if rows, ok := result["trajectorySummaries"].(map[string]any); ok {
				verified = true
				for id, row := range rows {
					summary, _ := row.(map[string]any)
					if strings.TrimSpace(id) == "" || !validProbeRecord(summary) || (summary["cascadeId"] != nil && summary["cascadeId"] != id) {
						verified = false
						break
					}
				}
				_, found = rows[cid]
				if verified && !found {
					// Hidden subagents need a detail lookup even after a complete list.
					code, body, err = h.ownershipProbe(ctx, local, remote, base+"GetCascadeTrajectory", "", detail)
					found, verified = verifyCascadeDetail(code, body, cid)
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil || !verified || ctx.Err() != nil || !h.proofMatchesCurrentNode(proof) {
			// A generic detail 404 alone can never authorize a write on
			// another node. Preserve 404 when every node reported a miss.
			if err != nil || code != http.StatusNotFound || ctx.Err() != nil {
				onlyNotFound = false
			}
			unknown = true
			return
		}
		if found {
			owners = append(owners, proof)
		}
	}
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go check(NodeConfig{ID: LocalNodeID})
	}
	for _, node := range h.enabledRemoteNodes() {
		if nodeSupportsEngine(node, "antigravity") {
			wg.Add(1)
			go check(node)
		}
	}
	wg.Wait()
	if len(owners) == 0 && onlyNotFound {
		return nil, false
	}
	return owners, unknown
}

func verifyCascadeDetail(code int, body []byte, cid string) (found, verified bool) {
	var obj map[string]any
	if json.Unmarshal(body, &obj) != nil || obj == nil {
		return false, false
	}
	if code == http.StatusNotFound {
		return false, obj["code"] == "not_found" || obj["error"] == "cascade_not_found"
	}
	if code != http.StatusOK || !validProbeRecord(obj) {
		return false, false
	}
	trajectory, _ := obj["trajectory"].(map[string]any)
	if !validProbeRecord(trajectory) || trajectory["cascadeId"] != cid {
		return false, false
	}
	return true, true
}
