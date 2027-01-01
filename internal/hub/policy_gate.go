package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

// SetAuthStores attaches the unified v2.0.0 UsersStore and SessionStore to Hub.
func (h *Hub) SetAuthStores(users *auth.UsersStore, sessions *auth.SessionStore) {
	if h == nil {
		return
	}
	h.authMu.Lock()
	h.usersStore = users
	h.sessionStore = sessions
	h.authMu.Unlock()
}

func (h *Hub) getAuthStores() (*auth.UsersStore, *auth.SessionStore) {
	if h == nil {
		return nil, nil
	}
	h.authMu.RLock()
	u, s := h.usersStore, h.sessionStore
	h.authMu.RUnlock()
	return u, s
}

// resolveLivePrincipal resolves the request Principal against live UsersStore.
// Returns (nil, true) only in standalone unit tests without auth stores or principal.
func (h *Hub) resolveLivePrincipal(r *http.Request) (*auth.Principal, bool) {
	if r == nil {
		return nil, true
	}
	users, _ := h.getAuthStores()
	if pr, ok := auth.PrincipalFromContext(r.Context()); ok && pr != nil {
		if users != nil && !pr.IsHubController && !pr.IsHubNode && !pr.IsLocalCLI && pr.UserID != "" {
			u, exists := users.GetUserByID(pr.UserID)
			if !exists || !u.Enabled {
				return nil, false
			}
			return auth.NewPrincipalFromUser(*u, pr.SessionID), true
		}
		return pr, true
	}
	if users == nil {
		return nil, true
	}
	return nil, false
}

// Preserve the shared operator filter for the built-in administrator and CLI.
// Members always use their own saved selection, defaulting to all nodes.
func filterOwner(ctx context.Context) string {
	pr, _ := auth.PrincipalFromContext(ctx)
	if pr == nil || pr.UserID == auth.BuiltInAdminUserID || pr.IsLocalCLI || pr.IsHubController {
		return ""
	}
	return pr.UserID
}

func (h *Hub) activeFilterForRequest(r *http.Request) string {
	return h.store.userFilter(filterOwner(r.Context()))
}

func (h *Hub) setActiveFilterForRequest(r *http.Request, target string) (string, error) {
	return h.store.saveFilter(filterOwner(r.Context()), target)
}

func (h *Hub) registerActiveWS(r *http.Request, onClose func()) func() {
	if h == nil || r == nil || onClose == nil {
		return func() {}
	}
	_, sessions := h.getAuthStores()
	if sessions == nil {
		return func() {}
	}
	pr, ok := auth.PrincipalFromContext(r.Context())
	if !ok || pr == nil || pr.SessionID == "" {
		return func() {}
	}
	return sessions.ActiveConns().Register(pr.UserID, pr.SessionID, onClose)
}

func canPrincipalAccessHubProjectItem(pr *auth.Principal, nodeID string, item proxy.ProjectItem) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	rawID := item.ID
	if _, decID, ok := DecodeNodeProjectID(rawID); ok {
		rawID = decID
	}
	pathOrURI := item.Path
	if pathOrURI == "" {
		cleanURI, _, _ := StripNodeHintFromURI(item.URI)
		pathOrURI = cleanURI
	}
	return pr.CanAccessProject(auth.NormalizeNodeID(nodeID), rawID, pathOrURI, item.RootPaths)
}

func canPrincipalAccessHubReadProjectMap(pr *auth.Principal, nodeID string, prj map[string]any) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone || prj == nil {
		return false
	}
	if prj["sidecar"] != nil {
		return false
	}
	rawID, _ := prj["id"].(string)
	if strings.TrimSpace(rawID) == "" {
		rawID, _ = prj["projectId"].(string)
	}
	if _, decID, ok := DecodeNodeProjectID(rawID); ok {
		rawID = decID
	}
	rawID = strings.TrimSpace(rawID)
	if rawID == "outside-of-project" {
		return pr.CanAccessUnassigned()
	}
	var paths []string
	addURI := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		cleanURI, _, _ := StripNodeHintFromURI(u)
		if cleanURI != "" {
			paths = append(paths, cleanURI)
		}
	}
	if uris, ok := prj["workspaceUris"].([]any); ok {
		for _, u := range uris {
			if us, ok := u.(string); ok {
				addURI(us)
			}
		}
	}
	if resWrap, ok := prj["projectResources"].(map[string]any); ok && resWrap != nil {
		if resList, ok := resWrap["resources"].([]any); ok {
			for _, item := range resList {
				rm, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if u, ok := rm["folderUri"].(string); ok {
					addURI(u)
				}
				if gf, ok := rm["gitFolder"].(map[string]any); ok && gf != nil {
					if u, ok := gf["folderUri"].(string); ok {
						addURI(u)
					}
				}
			}
		}
	}
	return pr.CanAccessProject(auth.NormalizeNodeID(nodeID), rawID, "", paths)
}

func canPrincipalAccessHubSummary(pr *auth.Principal, nodeID string, summary map[string]any) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone || summary == nil {
		return false
	}
	pid, paths := summaryProjectInfo(summary)
	if pid == "outside-of-project" || (pid == "" && len(paths) == 0) {
		return pr.CanAccessUnassigned()
	}
	return pr.CanAccessProject(auth.NormalizeNodeID(nodeID), pid, "", paths)
}

func summaryProjectInfo(summary map[string]any) (string, []string) {
	var pid string
	var paths []string
	if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok && meta != nil {
		if s, ok := meta["projectId"].(string); ok {
			pid = strings.TrimSpace(s)
		}
		if rawURIs, ok := meta["workspaceUris"].([]any); ok {
			for _, u := range rawURIs {
				if us, ok := u.(string); ok && strings.TrimSpace(us) != "" {
					cleanURI, _, _ := StripNodeHintFromURI(strings.TrimSpace(us))
					paths = append(paths, cleanURI)
				}
			}
		}
	}
	if rawWS, ok := summary["workspaces"].([]any); ok {
		for _, ws := range rawWS {
			if wm, ok := ws.(map[string]any); ok {
				if u, ok := wm["workspaceFolderAbsoluteUri"].(string); ok && strings.TrimSpace(u) != "" {
					cleanURI, _, _ := StripNodeHintFromURI(strings.TrimSpace(u))
					paths = append(paths, cleanURI)
				}
			}
		}
	}
	return pid, paths
}

func canPrincipalAccessHubCodexProjectMap(pr *auth.Principal, nodeID string, proj map[string]any) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone || proj == nil {
		return false
	}
	pid, pPath, roots := hubCodexProjectInfo(proj)
	return pr.CanAccessProject(auth.NormalizeNodeID(nodeID), pid, pPath, roots)
}

func hubCodexProjectInfo(proj map[string]any) (string, string, []string) {
	pid, _ := proj["id"].(string)
	pPath, _ := proj["path"].(string)
	var roots []string
	if rr, ok := proj["rootPaths"].([]any); ok {
		for _, item := range rr {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				roots = append(roots, strings.TrimSpace(s))
			}
		}
	}
	return strings.TrimSpace(pid), strings.TrimSpace(pPath), roots
}

func canPrincipalAccessHubCodexThreadMap(pr *auth.Principal, nodeID string, td map[string]any) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone || td == nil {
		return false
	}
	if pl, _ := td["projectless"].(bool); pl {
		return pr.CanAccessUnassigned()
	}
	pid, _ := td["projectId"].(string)
	pPath, _ := td["projectPath"].(string)
	cwd, _ := td["cwd"].(string)
	var paths []string
	if strings.TrimSpace(pPath) != "" {
		paths = append(paths, strings.TrimSpace(pPath))
	}
	if strings.TrimSpace(cwd) != "" {
		paths = append(paths, strings.TrimSpace(cwd))
	}
	if strings.TrimSpace(pid) == "" && len(paths) == 0 {
		return pr.CanAccessUnassigned()
	}
	return pr.CanAccessProject(auth.NormalizeNodeID(nodeID), strings.TrimSpace(pid), "", paths)
}

// CollectRemoteAssignableProjects fans out to online Hub remote nodes to discover Antigravity and
// Codex projects for the admin console's RBAC project checklist.
func (h *Hub) CollectRemoteAssignableProjects(ctx context.Context) []auth.AssignableProjectItem {
	if h == nil {
		return nil
	}
	remoteNodes := h.enabledRemoteNodes()
	if len(remoteNodes) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		byKey = make(map[string]*auth.AssignableProjectItem)
	)
	merge := func(nodeID, nodeName, name, rawPath, uri, projID string, rootPaths []string, engine string) {
		key := auth.BuildCanonicalProjectKey(nodeID, projID, rawPath, uri)
		if key == "" && len(rootPaths) > 0 {
			key = auth.BuildCanonicalProjectKey(nodeID, projID, rootPaths[0], "")
		}
		if key == "" {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if existing, ok := byKey[key]; ok {
			hasEng := false
			for _, e := range existing.Engines {
				if e == engine {
					hasEng = true
					break
				}
			}
			if !hasEng {
				existing.Engines = append(existing.Engines, engine)
			}
			if existing.Name == "" && name != "" {
				existing.Name = name
			}
			if existing.Path == "" && rawPath != "" {
				existing.Path = rawPath
			}
			if existing.URI == "" && uri != "" {
				existing.URI = uri
			}
			return
		}
		byKey[key] = &auth.AssignableProjectItem{
			ProjectKey: key,
			NodeID:     auth.NormalizeNodeID(nodeID),
			NodeName:   strings.TrimSpace(nodeName),
			Name:       strings.TrimSpace(name),
			Path:       strings.TrimSpace(rawPath),
			URI:        strings.TrimSpace(uri),
			RootPaths:  append([]string(nil), rootPaths...),
			Engines:    []string{engine},
		}
	}

	for _, n := range remoteNodes {
		wg.Add(2)
		go func(node NodeConfig) {
			defer wg.Done()
			qctx, cancel := context.WithTimeout(ctx, h.listTimeout)
			defer cancel()
			code, _, body, err := h.doNodeRequest(qctx, h.listClient, node, http.MethodGet, "/gateway/projects", "", nil, "")
			if err != nil || code != http.StatusOK {
				return
			}
			items, valid := parseValidProjectsProbeResponse(code, body)
			if !valid {
				return
			}
			for _, it := range items {
				cleanURI, _, _ := StripNodeHintFromURI(it.URI)
				merge(node.ID, node.Name, it.Name, it.Path, cleanURI, it.ID, it.RootPaths, auth.EngineAntigravity)
			}
		}(n)
		go func(node NodeConfig) {
			defer wg.Done()
			qctx, cancel := context.WithTimeout(ctx, h.listTimeout)
			defer cancel()
			code, _, body, err := h.doNodeRequest(qctx, h.listClient, node, http.MethodGet, "/gateway/codex/projects", "", nil, "")
			if err != nil || code != http.StatusOK {
				return
			}
			var parsed struct {
				Projects []struct {
					ID        string   `json:"id"`
					Name      string   `json:"name"`
					Path      string   `json:"path"`
					RootPaths []string `json:"rootPaths"`
				} `json:"projects"`
			}
			if json.Unmarshal(body, &parsed) != nil {
				return
			}
			for _, p := range parsed.Projects {
				merge(node.ID, node.Name, p.Name, p.Path, "", p.ID, p.RootPaths, auth.EngineChatGPT)
			}
		}(n)
	}
	wg.Wait()

	out := make([]auth.AssignableProjectItem, 0, len(byKey))
	for _, item := range byKey {
		out = append(out, *item)
	}
	return out
}
