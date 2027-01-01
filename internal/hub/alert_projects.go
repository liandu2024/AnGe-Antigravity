package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/notifier"
)

type alertProject struct {
	engine string
	id     string
	path   string
	roots  []string
	ok     bool
}

// SetProjectResolver supplies the local engine lookup. Remote alerts must be
// resolved on their source node, even if the same thread ID also exists here.
func (h *Hub) SetProjectResolver(resolve notifier.CascadeProjectResolver) {
	h.authMu.Lock()
	h.projectResolver = resolve
	h.authMu.Unlock()
}

func (h *Hub) resolveAlertProject(nodeID, cid string) (p alertProject) {
	if cid == "" || nodeID == "" {
		return p
	}
	if nodeID != LocalNodeID {
		ctx, cancel := context.WithTimeout(h.rootCtx, 2*time.Second)
		defer cancel()
		p.engine, p.id, p.path, p.roots, p.ok = h.ResolveRemoteProjectInfo(ctx, cid, nodeID)
		return p
	}
	h.authMu.RLock()
	resolve := h.projectResolver
	h.authMu.RUnlock()
	if !h.opts.Headless && resolve != nil {
		p.engine, p.id, p.path, p.roots, p.ok = resolve(cid, nodeID)
	}
	return p
}

func canReceiveHubAlert(pr *auth.Principal, al hubAlertPayload) bool {
	if pr == nil || pr.IsAdmin() {
		return true
	}
	engine := auth.EngineAntigravity
	if strings.HasPrefix(strings.TrimSpace(al.CascadeID), "cx_") {
		engine = auth.EngineChatGPT
	}
	if !pr.CanAccessPlatform(engine) {
		return false
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode != auth.ProjectModeSelected || al.project == nil || al.SourceNodeID == "" {
		return false
	}
	p := al.project()
	return p.ok && p.engine == engine && p.id != "outside-of-project" && pr.CanAccessProject(al.SourceNodeID, p.id, p.path, p.roots)
}

// ResolveRemoteProjectInfo looks up only the node that produced the event.
// Missing, partial or stale responses do not establish project membership.
func (h *Hub) ResolveRemoteProjectInfo(ctx context.Context, cascadeID, sourceNodeID string) (engine, projectID, path string, roots []string, ok bool) {
	cid := strings.TrimSpace(cascadeID)
	node, found := h.store.GetNodeByID(sourceNodeID)
	if !found || !node.Enabled || node.ID == LocalNodeID || cid == "" {
		return
	}
	proof := proofFromNodeConfig(node)
	if strings.HasPrefix(cid, "cx_") {
		engine = auth.EngineChatGPT
		tid := rawCodexThreadID(cid)
		if tid == "" || tid == "." || tid == ".." || strings.ContainsAny(tid, "/\\?#") {
			return
		}
		// Prefer the explicit native assignment over a checkout's transient cwd.
		code, body, err := h.ownershipProbe(ctx, nil, &node, "/gateway/codex/projects", "", nil)
		var snap codexProjectsSnapshot
		if err != nil || code != http.StatusOK || json.Unmarshal(body, &snap) != nil || snap.Projects == nil || len(snap.PartialNodes) != 0 || !h.proofMatchesCurrentNode(proof) {
			return
		}
		for _, id := range snap.ProjectlessThreadIDs {
			if rawCodexThreadID(id) == tid {
				return
			}
		}
		if assigned := snap.ThreadProjectMap[tid]; assigned != "" {
			for _, proj := range snap.Projects {
				if proj["path"] == assigned {
					projectID, path, roots = hubCodexProjectInfo(proj)
					return engine, projectID, path, roots, path != ""
				}
			}
			return
		}
		code, body, err = h.ownershipProbe(ctx, nil, &node, "/gateway/codex/threads/"+url.PathEscape(tid), "", nil)
		td, _, absent, valid := parseValidCodexThreadDetailProbeResponse(code, body, tid)
		if err != nil || !valid || absent || td["projectless"] == true || !h.proofMatchesCurrentNode(proof) {
			return
		}
		path, _ = td["cwd"].(string)
		if path == "" {
			return
		}
		if snap.HasNativeProjects {
			for _, proj := range snap.Projects {
				id, primary, paths := hubCodexProjectInfo(proj)
				if primary != "" && (primary == path || slices.Contains(paths, path)) {
					return engine, id, primary, paths, true
				}
			}
			return
		}
		return engine, "", path, nil, true
	}

	engine = auth.EngineAntigravity
	code, body, err := h.ownershipProbe(ctx, nil, &node, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", "", []byte("{}"))
	var env map[string]any
	if err != nil || code != http.StatusOK || json.Unmarshal(body, &env) != nil || !validProbeRecord(env) || !h.proofMatchesCurrentNode(proof) {
		return
	}
	rows, _ := env["trajectorySummaries"].(map[string]any)
	summary, _ := rows[cid].(map[string]any)
	if !validProbeRecord(summary) || (summary["cascadeId"] != nil && summary["cascadeId"] != cid) {
		return
	}
	projectID, roots = summaryProjectInfo(summary)
	ok = projectID != "outside-of-project" && (projectID != "" || len(roots) > 0)
	return
}
