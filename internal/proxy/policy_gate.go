package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
)

// SetAuthStores attaches the unified v2.0.0 UsersStore and SessionStore to Proxy
// so PolicyGate, RPC-Mux, Events, permissions clamping, and project creation auto-grants
// operate against live user ACLs and active connection registries.
func (p *Proxy) SetAuthStores(users *auth.UsersStore, sessions *auth.SessionStore) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.usersStore = users
	p.sessionStore = sessions
	p.mu.Unlock()
}

func (p *Proxy) getAuthStores() (*auth.UsersStore, *auth.SessionStore) {
	if p == nil {
		return nil, nil
	}
	p.mu.RLock()
	u, s := p.usersStore, p.sessionStore
	p.mu.RUnlock()
	return u, s
}

// resolveLivePrincipal returns the request's Principal.
// Returns (nil, true) only in standalone unit tests where neither auth stores nor Principal are attached.
// In production (usersStore != nil), a missing principal fails closed (nil, false).
func (p *Proxy) resolveLivePrincipal(r *http.Request) (*auth.Principal, bool) {
	if pr, ok := auth.PrincipalFromContext(r.Context()); ok && pr != nil {
		// If usersStore is attached and this is a regular user session, refresh live ACL so
		// edits/disables take effect immediately even on long-lived connections.
		users, _ := p.getAuthStores()
		if users != nil && !pr.IsHubController && !pr.IsHubNode && !pr.IsLocalCLI && pr.UserID != "" {
			u, exists := users.GetUserByID(pr.UserID)
			if !exists || !u.Enabled {
				return nil, false
			}
			return auth.NewPrincipalFromUser(*u, pr.SessionID), true
		}
		return pr, true
	}
	users, _ := p.getAuthStores()
	if users == nil {
		return nil, true
	}
	return nil, false
}

func writePolicyForbidden(w http.ResponseWriter, code, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":  code,
		"error": msg,
	})
}

func writePolicyUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":  "unauthorized",
		"error": msg,
	})
}

// isAdminOnlyProxyRoute classifies host-global, privileged, or destructive routes strictly as Admin-Only.
func isAdminOnlyProxyRoute(method, path string) bool {
	// Host-global control, diagnostics, updates, cockpit, terminal PTY, secrets, extensions, MCP, automations, remotes, browser, memories.
	switch path {
	case "/gateway/diagnostics/logs",
		"/gateway/rescan",
		"/gateway/upstream/launch",
		"/gateway/file-limits",
		"/gateway/account/gemini-api-key",
		"/gateway/memories",
		"/gateway/environments",
		"/gateway/remote-agents",
		"/gateway/remote-plugins",
		"/gateway/ai-assist/prefs",
		"/gateway/ai-assist/logs",
		"/gateway/ai-assist/activity-summary",
		"/gateway/projects/update",
		"/gateway/projects/delete",
		"/gateway/projects/archive",
		"/gateway/projects/trust",
		"/gateway/projects/alias",
		"/gateway/oauth/callback-forward",
		"/gateway/terminals",
		"/gateway/terminal/create",
		"/gateway/terminal/input",
		"/gateway/terminal/close",
		"/gateway/terminal/stream":
		return true
	}

	// Host-global Antigravity permissions mutation is strictly admin-only (GET returns clamped view).
	if path == "/gateway/permissions" && method != http.MethodGet && method != http.MethodHead {
		return true
	}

	// Prefix families restricted strictly to admin.
	adminPrefixes := []string{
		"/gateway/self/",
		"/gateway/desktop/",
		"/gateway/plugins",
		"/gateway/marketplace/",
		"/gateway/mcp/",
		"/gateway/sidecar-ui/",
		"/gateway/automations",
		"/gateway/remotes",
		"/gateway/browser/",
		"/gateway/subagent/browser",
		"/gateway/terminal/",
		"/api/v1/cockpit/",
		"/api/v1/audit/",
	}
	for _, pref := range adminPrefixes {
		if strings.HasPrefix(path, pref) {
			return true
		}
	}
	return false
}

// isSharedWorkbenchProxyRoute lists Proxy routes legitimately shared by both Antigravity and
// ChatGPT · Codex workbenches (requiring at least one platform enabled, plus route-level ACLs).
func isSharedWorkbenchProxyRoute(path string) bool {
	if path == "/gateway/git/diff" || path == "/gateway/fs/dirs" || path == "/gateway/fs/mkdir" || path == "/gateway/github/pull-requests" {
		return true
	}
	return strings.HasPrefix(path, "/gateway/drafts") ||
		strings.HasPrefix(path, "/api/v1/files/")
}

// isAnyUserSafeGatewayRoute lists routes every authenticated user (including zero-permission users) may access.
func isAnyUserSafeGatewayRoute(path string) bool {
	switch path {
	case "/gateway/status",
		"/gateway/ui-prefs",
		"/gateway/ui-preferences",
		"/gateway/conversation-order",
		"/gateway/events",
		"/gateway/host-native-i18n.js",
		"/gateway/swarm-ai-translate.js",
		"/gateway/delivery-receipt":
		return true
	}
	return false
}

// allowedNonAdminConnectRPCMethods is the explicit default-deny allowlist of upstream ConnectRPC methods
// permitted for non-admin Antigravity users over HTTP, WS rpc-mux, and /connect-websocket.
// Dangerous/host-admin RPCs (RunCommand, CreateTerminal, WriteFile, DeleteProject, UpdateProject,
// AuthLogout, UpdatePermissionSettings, ManageSidecar, Triggers, Plugins, MCP, Exit, etc.) remain strictly denied.
var allowedNonAdminConnectRPCMethods = map[string]bool{
	"ListProjects":                         true,
	"ReadProject":                          true,
	"ReadProjects":                         true,
	"ProjectUpdatesStream":                 true,
	"ValidateProject":                      true,
	"GetProjectTrustStatus":                true,
	"CreateProject":                        true,
	"CreateDirectory":                      true,
	"CloneGitHubRepo":                      true,
	"GetDefaultProjectDir":                 true,
	"GetAllCascadeTrajectories":            true,
	"GetCascadeTrajectory":                 true,
	"GetCascadeTrajectorySteps":            true,
	"GetCascadeTrajectoryGeneratorMetadata": true,
	"GetCascadeTrajectoryExecutorMetadatas": true,
	"LoadTrajectory":                       true,
	"StreamCascadeReactiveUpdates":         true,
	"StreamAgentStateUpdates":              true,
	"RequestAgentStatePageUpdate":          true,
	"GetTrajectoryTurns":                   true,
	"GetTrajectoryFileDiffs":               true,
	"GetTurnDiff":                          true,
	"GetChapterTitles":                     true,
	"GetConversationMetadata":              true,
	"GetArtifactSnapshots":                 true,
	"GetRevertPreview":                     true,
	"RevertToCascadeStep":                  true,
	"StartCascade":                         true,
	"SendUserCascadeMessage":               true,
	"CancelCascadeInvocation":              true,
	"CancelCascadeSteps":                   true,
	"ForceStopCascadeTree":                 true,
	"DeleteCascadeTrajectory":              true,
	"DeleteAgentMessage":                   true,
	"DeleteQueuedUserInputStep":            true,
	"AcknowledgeCascadeCodeEdit":           true,
	"AcknowledgeCodeActionStep":            true,
	"ForkConversation":                     true,
	"SearchConversations":                  true,
	"UpdateConversationAnnotations":        true,
	"SetCascadeTrajectoryMetadata":         true,
	"HandleCascadeUserInteraction":         true,
	"ResolveCascadeUserInteraction":        true,
	"RegisterInteraction":                  true,
	"WaitForConversationFullyIdle":         true,
	"SmartFocusConversation":               true,
	"InitializeCascadePanelState":          true,
	"WarmUpAgentProcess":                   true,
	"GetAuthStatus":                        true,
	"HasAuthToken":                         true,
	"GetLocalUserInfo":                     true,
	"GetLoginSession":                      true,
	"ListLicenses":                         true,
	"GetLoadCodeAssist":                    true,
	"GetUpdateStatus":                      true,
	"GetCascadeNuxes":                      true,
	"SubscribeToNuxes":                     true,
	"DismissNuxEvent":                      true,
	"GetUserStatus":                        true,
	"GetUserQuotaSummary":                  true,
	"RetrieveUserQuotaSummary":             true,
	"GetChatskiNotificationCount":          true,
	"GetRemoteControlInfo":                 true,
	"GetLocalMachineBridgeStatus":          true,
	"ListLocalMachines":                    true,
	"GetAgentRemoteSessionUnreadStates":    true,
	"ListAgentRemoteSessions":              true,
	"SubscribeToSidecars":                  true,
	"SubscribeToPlugins":                   true,
	"SubscribeToMcpServerStates":           true,
	"SubscribeToRemoteControlLocations":    true,
	"SubscribeToAgentBrowserRequests":      true,
	"GetSidecars":                          true,
	"GetAllPlugins":                        true,
	"GetMcpServerStates":                   true,
	"GetRemoteUserCredentialsConfig":       true,
	"GetCommandModelConfigs":               true,
	"GetCascadeModelConfigs":               true,
	"GetCascadeModelConfigData":            true,
	"GetAvailableModels":                   true,
	"ListAvailableModels":                  true,
	"GetModelStatuses":                     true,
	"GetSlashCommands":                     true,
	"GetAllWorkflows":                      true,
	"GetAllRules":                          true,
	"GetAllSkills":                         true,
	"GetAgentScripts":                      true,
	"GetWorkflowTemplates":                 true,
	"GetPermissionSettings":                true,
	"FetchAdminControls":                   true,
	"GetCapabilities":                      true,
	"GetMendelFlags":                       true,
	"GetServerConfiguration":               true,
	"GetOnboardingPersonas":                true,
	"GetChangelog":                         true,
	"GetStatus":                            true,
	"Heartbeat":                            true,
	"PingPromptCache":                      true,
	"JetboxReadState":                      true,
	"JetboxReadAppState":                   true,
	"JetboxReadUserConfig":                 true,
	"JetboxWriteState":                     true,
	"JetboxSubscribeToState":               true,
	"JetboxSubscribeToSummaries":           true,
	"JetboxWriteSummary":                   true,
	"JetboxDeleteSummary":                  true,
	"ReadDir":                              true,
	"ReadFile":                             true,
	"StatUri":                              true,
	"WatchDirectory":                       true,
	"WatchVersionControlState":             true,
	"GetRepoInfos":                         true,
	"GetWorkspaceInfos":                    true,
	"GetChangelistStatus":                  true,
	"GetWorkspaceChangelists":              true,
	"GetVersionControlFileContent":         true,
	"SearchFiles":                          true,
	"SearchCode":                           true,
	"StreamSearchCode":                     true,
	"GetMatchingContextScopeItems":         true,
	"ListContextProviders":                 true,
	"ResolveContextUri":                    true,
	"ResolveFolder":                        true,
	"ListBackgroundTasks":                  true,
	"RecordAnalyticsEvent":                 true,
	"RecordObservabilityData":              true,
	"RecordError":                          true,
	"RecordChatFeedback":                   true,
	"ProvideCompletionFeedback":            true,
	"SendInputCompletionFeedback":          true,
}

// isConnectRPCPath reports whether path targets raw upstream ConnectRPC services.
func isConnectRPCPath(path string) bool {
	p := strings.TrimPrefix(path, "/api")
	return strings.HasPrefix(p, "/exa.language_server_pb.") ||
		strings.HasPrefix(p, "/exa.browser_viewer_pb.") ||
		strings.HasPrefix(p, "/exa.remoting.") ||
		strings.HasPrefix(p, "/product.v1.")
}

func extractRPCMethodName(path string) string {
	idx := strings.LastIndex(path, "/")
	if idx < 0 || idx+1 >= len(path) {
		return ""
	}
	return path[idx+1:]
}

func isBinaryConnectContentType(ct string) bool {
	low := strings.ToLower(strings.TrimSpace(ct))
	return strings.HasPrefix(low, "application/proto") ||
		strings.HasPrefix(low, "application/connect+proto") ||
		strings.HasPrefix(low, "application/grpc")
}

// enforcePolicyGate is the single authoritative choke-point guarding Proxy.ServeHTTP and RPC-Mux inner frames.
// Returns (principal, allowed). When allowed is false, it has already written the HTTP 401/403 response.
func (p *Proxy) enforcePolicyGate(w http.ResponseWriter, r *http.Request) (*auth.Principal, bool) {
	pr, ok := p.resolveLivePrincipal(r)
	if !ok {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return nil, false
	}
	if pr == nil || pr.IsAdmin() {
		return pr, true
	}

	path := r.URL.Path
	method := r.Method

	// 1. Admin-only host routes strictly denied for non-admins.
	if isAdminOnlyProxyRoute(method, path) {
		writePolicyForbidden(w, "admin_required", "该功能仅限管理员访问")
		return nil, false
	}

	// 2. Routes accessible to any authenticated user (including zero-perm pending state).
	if isAnyUserSafeGatewayRoute(path) {
		return pr, true
	}

	// 3. Platform access gate: shared workbench routes need at least one platform; all other Proxy routes need Antigravity.
	if isSharedWorkbenchProxyRoute(path) {
		if !pr.CanAccessPlatform(auth.EngineAntigravity) && !pr.CanAccessPlatform(auth.EngineChatGPT) {
			writePolicyForbidden(w, "platform_forbidden", "当前账号尚未分配任何平台权限")
			return nil, false
		}
	} else if !pr.CanAccessPlatform(auth.EngineAntigravity) {
		writePolicyForbidden(w, "platform_forbidden", "当前账号未开通 Antigravity 平台权限")
		return nil, false
	}

	// The file tree is scoped to an existing project by HandleListLocalDirs.
	// Directory-only browsing is the host picker for creating a project.
	switch path {
	case "/gateway/fs/dirs":
		if isProjectFileListing(r) {
			break
		}
		fallthrough
	case "/gateway/projects/create",
		"/gateway/projects/clone",
		"/gateway/projects/clone/status",
		"/gateway/projects/clone/cancel",
		"/gateway/fs/mkdir":
		if !pr.CanCreateProject() {
			writePolicyForbidden(w, "project_create_forbidden", "当前账号未开通新建项目权限")
			return nil, false
		}
	}

	// 5. Raw ConnectRPC default-deny allowlist + binary protobuf block on non-admin sessions.
	if isConnectRPCPath(path) {
		rpcMethod := extractRPCMethodName(path)
		if !allowedNonAdminConnectRPCMethods[rpcMethod] && !isSyntheticNonAdminRPC(rpcMethod) {
			writePolicyForbidden(w, "rpc_forbidden", "该上游接口未对普通用户开放: "+rpcMethod)
			return nil, false
		}
		// Reject opaque binary protobuf payloads for non-admins so JSON policy interceptors cannot be bypassed.
		if method == http.MethodPost && isBinaryConnectContentType(r.Header.Get("Content-Type")) {
			writePolicyForbidden(w, "binary_rpc_forbidden", "普通用户会话仅允许 Connect JSON 请求以执行权限校验")
			return nil, false
		}
	}

	return pr, true
}

// filterProjectsForPrincipal filters a slice of ProjectItem according to pr's project ACL.
func filterProjectsForPrincipal(pr *auth.Principal, items []ProjectItem) []ProjectItem {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return items
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return []ProjectItem{}
	}
	out := make([]ProjectItem, 0, len(items))
	for _, it := range items {
		nid := auth.NormalizeNodeID(it.NodeID)
		pathOrURI := it.Path
		if pathOrURI == "" {
			pathOrURI = it.URI
		}
		if pr.CanAccessProject(nid, it.ID, pathOrURI, it.RootPaths) {
			out = append(out, it)
		}
	}
	return out
}

// resolveLocalProjectACLInfo resolves a local Antigravity projectId to its folder root paths/URIs
// and reports whether the project is a host sidecar/automation shadow project.
func resolveLocalProjectACLInfo(p *Proxy, projectID string) (paths []string, isSidecar bool) {
	pid := strings.TrimSpace(projectID)
	if pid == "" || pid == "outside-of-project" {
		return nil, false
	}
	if sidecarIDs := fetchSidecarProjectIDs(); sidecarIDs[pid] {
		return nil, true
	}
	seen := make(map[string]bool)
	add := func(raw string) {
		s := strings.TrimSpace(raw)
		if s == "" || s == "file://" {
			return
		}
		if !isRemoteURI(s) {
			if lp := uriToFilePath(s); lp != "" {
				s = lp
			}
		}
		if s != "" && !seen[s] {
			seen[s] = true
			paths = append(paths, s)
		}
	}
	for _, cfg := range fetchProjectsFromGeminiConfig() {
		if strings.TrimSpace(cfg.ID) != pid {
			continue
		}
		add(cfg.Path)
		add(cfg.URI)
		for _, rp := range cfg.RootPaths {
			add(rp)
		}
	}
	if p != nil {
		p.projectsCacheMu.RLock()
		cachedRead := p.lastReadProjectsResp
		cachedList := p.cachedProjectsList
		p.projectsCacheMu.RUnlock()
		for _, it := range cachedList {
			if strings.TrimSpace(it.ID) != pid {
				continue
			}
			add(it.Path)
			add(it.URI)
			for _, rp := range it.RootPaths {
				add(rp)
			}
		}
		if len(cachedRead) > 0 {
			var parsed struct {
				Projects []geminiProjectConfigFile `json:"projects"`
			}
			if json.Unmarshal(cachedRead, &parsed) == nil {
				for _, item := range parsed.Projects {
					if strings.TrimSpace(item.ID) != pid {
						continue
					}
					if item.Sidecar != nil {
						return nil, true
					}
					if item.ProjectResources != nil {
						for _, res := range item.ProjectResources.Resources {
							add(res.FolderURI)
							if res.GitFolder != nil {
								add(res.GitFolder.FolderURI)
							}
						}
					}
				}
			}
		}
	}
	return paths, false
}

// canPrincipalAccessProjectID checks whether pr may view/use a local Antigravity project by ID.
func (p *Proxy) canPrincipalAccessProjectID(pr *auth.Principal, projectID string) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	pid := strings.TrimSpace(projectID)
	if pid == "" || pid == "outside-of-project" {
		return pr.CanAccessUnassigned()
	}
	if pr.CanAccessProject(auth.LocalNodeID, pid, "", nil) {
		return true
	}
	paths, isSidecar := resolveLocalProjectACLInfo(p, pid)
	if isSidecar || len(paths) == 0 {
		return false
	}
	return pr.CanAccessProject(auth.LocalNodeID, pid, "", paths)
}

// canPrincipalAccessCascadeMeta checks whether pr may access a trajectory given its projectId and workspace URIs.
func canPrincipalAccessCascadeMeta(pr *auth.Principal, nodeID, projectID string, workspaceURIs []string) bool {
	return canPrincipalAccessCascadeMetaWithProxy(nil, pr, nodeID, projectID, workspaceURIs)
}

func canPrincipalAccessCascadeMetaWithProxy(p *Proxy, pr *auth.Principal, nodeID, projectID string, workspaceURIs []string) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	pid := strings.TrimSpace(projectID)
	if pid == "outside-of-project" {
		return pr.CanAccessUnassigned()
	}
	nid := auth.NormalizeNodeID(nodeID)
	var paths []string
	for _, u := range workspaceURIs {
		u = strings.TrimSpace(u)
		if u == "" || u == "file://" {
			continue
		}
		if isRemoteURI(u) {
			paths = append(paths, u)
		} else if lp := uriToFilePath(u); lp != "" {
			paths = append(paths, lp)
		} else {
			paths = append(paths, u)
		}
	}
	if pid != "" && nid == auth.LocalNodeID {
		resolvedPaths, isSidecar := resolveLocalProjectACLInfo(p, pid)
		if isSidecar {
			return false
		}
		paths = append(paths, resolvedPaths...)
	}
	if pid == "" && len(paths) == 0 {
		return pr.CanAccessUnassigned()
	}
	return pr.CanAccessProject(nid, pid, "", paths)
}

// canPrincipalAccessCascadeID resolves a cascadeId via cached summaries/project overrides and checks ACL.
func (p *Proxy) canPrincipalAccessCascadeID(pr *auth.Principal, cascadeID string) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	// Resolve subagent or /btw side-question back to its parent conversation when checking ACL.
	if entry, ok := defaultBtwTracker.snapshotAll()[cid]; ok && strings.TrimSpace(entry.ParentCascadeID) != "" {
		cid = strings.TrimSpace(entry.ParentCascadeID)
	} else {
		hierarchyMu.RLock()
		hm, hasH := hierarchyCache[cid]
		hierarchyMu.RUnlock()
		if hasH && strings.TrimSpace(hm.parentID) != "" {
			cid = strings.TrimSpace(hm.parentID)
		}
	}
	overrides := loadConversationProjectOverrides()
	if ov, ok := overrides[cid]; ok {
		var uris []string
		if ov.WorkspaceURI != "" {
			uris = []string{ov.WorkspaceURI}
		}
		return canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, ov.ProjectID, uris)
	}
	port, token := p.ActiveUpstream()
	if port > 0 {
		if summaries, err := p.fetchTrajectoriesSummary(port, token); err == nil {
			if sum, exists := summaries[cid]; exists {
				var pid string
				var uris []string
				if sum.TrajectoryMetadata != nil {
					pid = sum.TrajectoryMetadata.ProjectID
					uris = append(uris, sum.TrajectoryMetadata.WorkspaceUris...)
				}
				for _, ws := range sum.Workspaces {
					if ws.WorkspaceFolderAbsoluteUri != "" {
						uris = append(uris, ws.WorkspaceFolderAbsoluteUri)
					}
				}
				return canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, pid, uris)
			}
		}
	}
	// Fail-closed when cascade ownership cannot be verified for a selected-mode user.
	return false
}

// autoGrantCreatedProject appends a newly created local project path to a selected-mode creator's allowlist.
func (p *Proxy) autoGrantCreatedProject(pr *auth.Principal, nodeID, createdPath string) {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode != auth.ProjectModeSelected {
		return
	}
	users, _ := p.getAuthStores()
	if users == nil || pr.UserID == "" || strings.TrimSpace(createdPath) == "" {
		return
	}
	key := auth.CanonicalLocalProjectKey(nodeID, createdPath)
	if key != "" {
		_, _ = users.AppendUserProjectKey(pr.UserID, key)
	}
}

// validateCreatePathForPrincipal enforces allowed_project_roots jail when a selected-mode user creates/clones a project.
func (p *Proxy) validateCreatePathForPrincipal(pr *auth.Principal, targetPath string, mustNotExist bool) (string, error) {
	if pr == nil || pr.IsAdmin() {
		return targetPath, nil
	}
	users, _ := p.getAuthStores()
	var allowedRoots []string
	if users != nil {
		allowedRoots = users.AllowedProjectRoots()
	}
	return pr.CanCreateProjectAt(allowedRoots, targetPath, mustNotExist)
}

// ensureCascadeCeilingForPrincipal checks an existing cascade's effective permission preset before
// allowing a non-admin to send a message or approve an interaction:
//   - If the cascade has an explicit override exceeding pr's ceiling -> returns (403, error) (never downgrades admin's live turbo session!).
//   - If the cascade has NO explicit override (inherits global) and host global > pr's ceiling ->
//     synchronously writes a per-cascade override clamped to pr's ceiling before returning nil.
func (p *Proxy) ensureCascadeCeilingForPrincipal(ctx context.Context, pr *auth.Principal, cascadeID string) (int, string) {
	if pr == nil || pr.IsAdmin() {
		return 0, ""
	}
	ceiling := auth.NormalizeAGCeiling(pr.Permissions.AntigravityMaxPermission)
	curOverride := p.resolveCascadeOverrideMode(ctx, cascadeID)
	if curOverride != "" {
		if pr.AntigravityPresetExceedsCeiling(curOverride) {
			return http.StatusForbidden, "该会话当前权限档位高于你的账号权限上限，无法继续操作"
		}
		return 0, ""
	}

	// No explicit cascade override yet: check whether host global preset exceeds user's ceiling.
	globalState := p.resolveGlobalPermissionState(ctx)
	if pr.AntigravityPresetExceedsCeiling(globalState.Mode) {
		upPreset := upstreamPresetForCanonicalMode(ceiling)
		if port, _ := p.ActiveUpstream(); port > 0 {
			rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			_, status, rpcErr := p.callUpstreamRPC(rpcCtx, "UpdateConversationAnnotations", map[string]interface{}{
				"cascadeIds":       []string{cascadeID},
				"mergeAnnotations": true,
				"annotations": map[string]interface{}{
					"permissionPreset": upPreset,
				},
			})
			cancel()
			if rpcErr != nil || status >= 400 {
				return http.StatusForbidden, "无法为该会话锁定权限上限，已拒绝执行以防越权"
			}
		}
		writeAnnotationPermissionPreset(cascadeID, upPreset)
		ObserveUpstreamCascadePermissionPreset(cascadeID, upPreset)
		stripCachedCascadePermissionConfig(cascadeID)
	}
	return 0, ""
}

// resolveCascadeOverrideMode inspects cached/disk/upstream annotation preset for cascadeID.
func (p *Proxy) resolveCascadeOverrideMode(ctx context.Context, cascadeID string) string {
	cascadePermMu.RLock()
	cached := upstreamCascadePermPresets[cascadeID]
	cascadePermMu.RUnlock()
	if cached != "" {
		return cached
	}
	return p.resolveDesktopCascadePermissionMode(ctx, cascadeID)
}

// requireCascadeAccess resolves the live Principal and enforces project ACL on cascadeID.
// When allowed is false, it writes a 401/403 JSON error response.
func (p *Proxy) requireCascadeAccess(w http.ResponseWriter, r *http.Request, cascadeID string) (*auth.Principal, bool) {
	pr, ok := p.resolveLivePrincipal(r)
	if !ok {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return nil, false
	}
	if pr == nil || pr.IsAdmin() {
		return pr, true
	}
	if !p.canPrincipalAccessCascadeID(pr, cascadeID) {
		writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该会话所属项目")
		return nil, false
	}
	return pr, true
}

// requirePathAccess resolves the live Principal and enforces project filesystem ACL on fsPath.
// When allowed is false, it writes a 401/403 JSON error response.
func (p *Proxy) requirePathAccess(w http.ResponseWriter, r *http.Request, fsPath string) (*auth.Principal, bool) {
	pr, ok := p.resolveLivePrincipal(r)
	if !ok {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return nil, false
	}
	if pr == nil || pr.IsAdmin() {
		return pr, true
	}
	if !pr.CanAccessPath(auth.LocalNodeID, fsPath) {
		writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该目录或项目")
		return nil, false
	}
	return pr, true
}

// canPrincipalAccessFilePath allows access when filePath falls inside either an authorized project
// workspace or an authorized cascade's brain/artifacts directory.
func (p *Proxy) canPrincipalAccessFilePath(pr *auth.Principal, filePath string) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	clean := filepath.Clean(filePath)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != "" {
		clean = resolved
	}
	if pr.CanAccessPath(auth.LocalNodeID, clean) {
		return true
	}
	// Check if path resides inside ~/.gemini/antigravity/brain/<cascadeId>/...
	for _, agDir := range antigravityHomeCandidates() {
		brainBase := filepath.Clean(filepath.Join(agDir, "brain"))
		if resolvedBase, err := filepath.EvalSymlinks(brainBase); err == nil && resolvedBase != "" {
			brainBase = resolvedBase
		}
		sep := string(filepath.Separator)
		if strings.HasPrefix(clean, brainBase+sep) {
			rest := strings.TrimPrefix(clean, brainBase+sep)
			parts := strings.SplitN(rest, sep, 2)
			if len(parts) > 0 && cascadeIDRe.MatchString(parts[0]) {
				return p.canPrincipalAccessCascadeID(pr, parts[0])
			}
		}
	}
	return false
}

// registerActiveWS registers a live WebSocket connection with ActiveConnRegistry so
// session revocation, user disablement, or ACL edits disconnect it immediately.
func (p *Proxy) registerActiveWS(r *http.Request, onClose func()) func() {
	if p == nil || r == nil || onClose == nil {
		return func() {}
	}
	_, sessions := p.getAuthStores()
	if sessions == nil {
		return func() {}
	}
	pr, ok := auth.PrincipalFromContext(r.Context())
	if !ok || pr == nil || pr.SessionID == "" {
		return func() {}
	}
	return sessions.ActiveConns().Register(pr.UserID, pr.SessionID, onClose)
}

func canAccessGeminiProjectConfig(pr *auth.Principal, item geminiProjectConfigFile) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	pid := strings.TrimSpace(item.ID)
	if pid == "outside-of-project" {
		return pr.CanAccessUnassigned()
	}
	if item.Sidecar != nil {
		return false
	}
	var paths []string
	if item.ProjectResources != nil {
		for _, res := range item.ProjectResources.Resources {
			if res.FolderURI != "" {
				if lp := uriToFilePath(res.FolderURI); lp != "" {
					paths = append(paths, lp)
				} else {
					paths = append(paths, res.FolderURI)
				}
			}
			if res.GitFolder != nil && res.GitFolder.FolderURI != "" {
				if lp := uriToFilePath(res.GitFolder.FolderURI); lp != "" {
					paths = append(paths, lp)
				} else {
					paths = append(paths, res.GitFolder.FolderURI)
				}
			}
		}
	}
	return pr.CanAccessProject(auth.LocalNodeID, pid, "", paths)
}

// filterReadProjectsJSON filters an upstream ReadProjects JSON response for non-admin principals.
func filterReadProjectsJSON(pr *auth.Principal, raw []byte) []byte {
	return filterReadProjectsJSONWithRequested(pr, raw, nil)
}

// filterReadProjectsJSONWithRequested filters an upstream ReadProjects JSON response for non-admin principals
// and adds any denied/filtered project IDs to notFoundIds so the desktop UI purges unauthorized projects.
func filterReadProjectsJSONWithRequested(pr *auth.Principal, raw []byte, requestedIDs []string) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(raw) == 0 {
		return raw
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return []byte(`{"projects":[],"notFoundIds":[]}`)
	}

	var existingNotFound []string
	if nfRaw, ok := root["notFoundIds"]; ok && len(nfRaw) > 0 {
		_ = json.Unmarshal(nfRaw, &existingNotFound)
	}
	notFoundSet := make(map[string]bool, len(existingNotFound)+len(requestedIDs))
	notFoundOut := make([]string, 0, len(existingNotFound)+len(requestedIDs))
	addNotFound := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || notFoundSet[id] {
			return
		}
		notFoundSet[id] = true
		notFoundOut = append(notFoundOut, id)
	}
	for _, id := range existingNotFound {
		addNotFound(id)
	}

	var items []json.RawMessage
	if rawProj, ok := root["projects"]; ok && len(rawProj) > 0 {
		_ = json.Unmarshal(rawProj, &items)
	}

	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		for _, itemRaw := range items {
			var item geminiProjectConfigFile
			if json.Unmarshal(itemRaw, &item) == nil && strings.TrimSpace(item.ID) != "" {
				addNotFound(item.ID)
			}
		}
		for _, id := range requestedIDs {
			addNotFound(id)
		}
		root["projects"] = json.RawMessage(`[]`)
		if len(notFoundOut) > 0 {
			if nfEnc, err := json.Marshal(notFoundOut); err == nil {
				root["notFoundIds"] = json.RawMessage(nfEnc)
			}
		}
		out, err := json.Marshal(root)
		if err != nil {
			return []byte(`{"projects":[]}`)
		}
		return out
	}

	keptIDs := make(map[string]bool, len(items))
	filtered := make([]json.RawMessage, 0, len(items))
	for _, itemRaw := range items {
		var item geminiProjectConfigFile
		if err := json.Unmarshal(itemRaw, &item); err != nil {
			continue
		}
		pid := strings.TrimSpace(item.ID)
		if canAccessGeminiProjectConfig(pr, item) {
			filtered = append(filtered, itemRaw)
			if pid != "" {
				keptIDs[pid] = true
			}
		} else if pid != "" {
			addNotFound(pid)
		}
	}
	for _, id := range requestedIDs {
		id = strings.TrimSpace(id)
		if id != "" && !keptIDs[id] {
			addNotFound(id)
		}
	}

	enc, err := json.Marshal(filtered)
	if err != nil {
		return []byte(`{"projects":[]}`)
	}
	root["projects"] = json.RawMessage(enc)
	if len(notFoundOut) > 0 {
		if nfEnc, err := json.Marshal(notFoundOut); err == nil {
			root["notFoundIds"] = json.RawMessage(nfEnc)
		}
	}
	out, err := json.Marshal(root)
	if err != nil {
		return []byte(`{"projects":[]}`)
	}
	return out
}

// filterListProjectsJSON filters an upstream ListProjects response (`{"projectIds":[...]}`).
func (p *Proxy) filterListProjectsJSON(pr *auth.Principal, raw []byte) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(raw) == 0 {
		return raw
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return []byte(`{"projectIds":[]}`)
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		root["projectIds"] = json.RawMessage(`[]`)
		out, err := json.Marshal(root)
		if err != nil {
			return []byte(`{"projectIds":[]}`)
		}
		return out
	}
	var ids []string
	if rawIDs, ok := root["projectIds"]; ok && len(rawIDs) > 0 {
		_ = json.Unmarshal(rawIDs, &ids)
	}
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		if p.canPrincipalAccessProjectID(pr, id) {
			kept = append(kept, id)
		}
	}
	enc, err := json.Marshal(kept)
	if err != nil {
		return []byte(`{"projectIds":[]}`)
	}
	root["projectIds"] = json.RawMessage(enc)
	out, err := json.Marshal(root)
	if err != nil {
		return []byte(`{"projectIds":[]}`)
	}
	return out
}

// filterReadProjectJSON filters an upstream singular ReadProject response (`{"project":{...}}`).
// Returns `{"notFoundOnDisk":true}` when the project is outside pr's ACL.
func filterReadProjectJSON(pr *auth.Principal, raw []byte) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(raw) == 0 {
		return raw
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return []byte(`{"notFoundOnDisk":true}`)
	}
	var root struct {
		Project *geminiProjectConfigFile `json:"project"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return []byte(`{"notFoundOnDisk":true}`)
	}
	if root.Project == nil {
		return raw
	}
	if !canAccessGeminiProjectConfig(pr, *root.Project) {
		return []byte(`{"notFoundOnDisk":true}`)
	}
	return raw
}

// filterProjectUpdatesPayload filters a ProjectUpdatesStream JSON message.
// Returns (filteredPayload, shouldForward). Unauthorized projectUpdatedId frames are dropped.
func (p *Proxy) filterProjectUpdatesPayload(pr *auth.Principal, raw []byte) ([]byte, bool) {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(raw) == 0 {
		return raw, true
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, false
	}
	if plRaw, ok := root["projectList"]; ok && len(plRaw) > 0 {
		var pl map[string]json.RawMessage
		if json.Unmarshal(plRaw, &pl) != nil {
			pl = map[string]json.RawMessage{}
		}
		kept := []string{}
		if pr.Permissions.ProjectMode == auth.ProjectModeSelected {
			var ids []string
			if rawIDs, ok := pl["projectIds"]; ok && len(rawIDs) > 0 {
				_ = json.Unmarshal(rawIDs, &ids)
			}
			for _, id := range ids {
				if p.canPrincipalAccessProjectID(pr, id) {
					kept = append(kept, id)
				}
			}
		}
		encIDs, _ := json.Marshal(kept)
		pl["projectIds"] = json.RawMessage(encIDs)
		if encPL, err := json.Marshal(pl); err == nil {
			root["projectList"] = json.RawMessage(encPL)
		}
		out, err := json.Marshal(root)
		if err != nil {
			return []byte(`{"projectList":{"projectIds":[]}}`), true
		}
		return out, true
	}
	if updRaw, ok := root["projectUpdatedId"]; ok && len(updRaw) > 0 {
		var pid string
		if json.Unmarshal(updRaw, &pid) != nil || !p.canPrincipalAccessProjectID(pr, pid) {
			return nil, false
		}
		return raw, true
	}
	return raw, true
}

// extractSummaryACLParentID reads branch/parent/root conversation ID from a decoded summary map.
func extractSummaryACLParentID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if pid, ok := s["branchParentId"].(string); ok && strings.TrimSpace(pid) != "" {
		return strings.TrimSpace(pid)
	}
	if pid := extractSummaryParentID(s); pid != "" {
		return pid
	}
	return extractSummaryRootID(s)
}

// filterJetboxSummariesPayload filters one JetboxSubscribeToSummaries JSON payload (`{"updates":{...}}`).
// Tracks allowedSeen across frames on the stream so deletion (`null`) updates are forwarded only for
// previously visible conversations. Emits an empty `{"updates":{}}` on the first frame if all entries
// were filtered so Antigravity Desktop completes initial hydration cleanly.
func (p *Proxy) filterJetboxSummariesPayload(pr *auth.Principal, raw []byte, allowedSeen map[string]bool, isFirstFrame bool) ([]byte, bool) {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(raw) == 0 {
		return raw, true
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		if isFirstFrame {
			return []byte(`{"updates":{}}`), true
		}
		return nil, false
	}
	updRaw, hasUpdates := root["updates"]
	if !hasUpdates {
		return raw, true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		if !isFirstFrame {
			return nil, false
		}
		root["updates"] = json.RawMessage(`{}`)
		out, err := json.Marshal(root)
		if err != nil {
			return []byte(`{"updates":{}}`), true
		}
		return out, true
	}
	var updates map[string]json.RawMessage
	if err := json.Unmarshal(updRaw, &updates); err != nil {
		if isFirstFrame {
			return []byte(`{"updates":{}}`), true
		}
		return nil, false
	}
	if allowedSeen == nil {
		allowedSeen = make(map[string]bool)
	}
	overrides := loadConversationProjectOverrides()
	kept := make(map[string]json.RawMessage)
	type pendingChild struct {
		cid      string
		parentID string
		raw      json.RawMessage
	}
	var deferredChildren []pendingChild
	var nullIDs []string

	for cid, entryRaw := range updates {
		trimmed := bytes.TrimSpace(entryRaw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			nullIDs = append(nullIDs, cid)
			continue
		}
		if ov, hasOv := overrides[cid]; hasOv {
			var ovURIs []string
			if ov.WorkspaceURI != "" {
				ovURIs = []string{ov.WorkspaceURI}
			}
			if canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, ov.ProjectID, ovURIs) {
				kept[cid] = entryRaw
				allowedSeen[cid] = true
			}
			continue
		}
		var m map[string]interface{}
		if json.Unmarshal(trimmed, &m) != nil || m == nil {
			continue
		}
		pid, uris := extractSummaryACLFields(m)
		if canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, pid, uris) {
			kept[cid] = entryRaw
			allowedSeen[cid] = true
			continue
		}
		if parentID := extractSummaryACLParentID(m); parentID != "" && parentID != cid {
			deferredChildren = append(deferredChildren, pendingChild{cid: cid, parentID: parentID, raw: entryRaw})
		}
	}

	for _, ch := range deferredChildren {
		if allowedSeen[ch.parentID] || p.canPrincipalAccessCascadeID(pr, ch.parentID) {
			kept[ch.cid] = ch.raw
			allowedSeen[ch.cid] = true
		}
	}
	for _, cid := range nullIDs {
		if allowedSeen[cid] {
			kept[cid] = json.RawMessage(`null`)
			delete(allowedSeen, cid)
		}
	}

	if len(kept) == 0 && !isFirstFrame {
		return nil, false
	}
	encUpd, err := json.Marshal(kept)
	if err != nil {
		if isFirstFrame {
			return []byte(`{"updates":{}}`), true
		}
		return nil, false
	}
	root["updates"] = json.RawMessage(encUpd)
	out, err := json.Marshal(root)
	if err != nil {
		if isFirstFrame {
			return []byte(`{"updates":{}}`), true
		}
		return nil, false
	}
	return out, true
}

// filterJetboxStatePayload clamps host permission settings inside JetboxSubscribeToState /
// JetboxReadAppState / JetboxReadUserConfig responses to pr's Antigravity ceiling.
func filterJetboxStatePayload(pr *auth.Principal, raw []byte) []byte {
	if pr == nil || pr.IsAdmin() || len(raw) == 0 {
		return raw
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil || root == nil {
		return raw
	}
	changed := false
	clampSettings := func(settings map[string]any) {
		if settings == nil {
			return
		}
		if cur, ok := settings["permissionPreset"].(string); ok && strings.TrimSpace(cur) != "" {
			if clamped, did := clampPresetEnumToUserCeiling(cur, pr); did {
				_, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(clamped)
				settings["permissionPreset"] = upPreset
				settings["autoExecutionPolicy"] = execPolicy
				settings["nonWorkspaceFileAccessPolicy"] = filePolicy
				settings["enableTerminalSandbox"] = sandbox
				changed = true
			}
		}
	}
	if uc, ok := root["userConfig"].(map[string]any); ok && uc != nil {
		if us, ok := uc["userSettings"].(map[string]any); ok {
			clampSettings(us)
		}
	}
	if us, ok := root["userSettings"].(map[string]any); ok {
		clampSettings(us)
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(root)
	if err != nil {
		return raw
	}
	return out
}

// filterFetchAdminControlsPayload injects the live user's Antigravity permission ceiling and
// disables host-global plugin/marketplace controls for non-admin users.
func filterFetchAdminControlsPayload(pr *auth.Principal, raw []byte) []byte {
	if pr == nil || pr.IsAdmin() {
		return raw
	}
	payload := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &payload)
	}
	payload["adminControlsApplicable"] = true

	agentControls, _ := payload["agentControls"].(map[string]any)
	if agentControls == nil {
		agentControls = map[string]any{}
	}
	curMax, _ := agentControls["maxPermissionPreset"].(string)
	effMax, _ := clampPresetEnumToUserCeiling(curMax, pr)
	agentControls["maxPermissionPreset"] = effMax
	payload["agentControls"] = agentControls

	pluginControls, _ := payload["pluginControls"].(map[string]any)
	if pluginControls == nil {
		pluginControls = map[string]any{}
	}
	pluginControls["pluginsDisabled"] = true
	pluginControls["marketplaceDisabled"] = true
	payload["pluginControls"] = pluginControls

	out, err := json.Marshal(payload)
	if err != nil {
		return raw
	}
	return out
}

// filterPermissionSettingsPayload clamps GetPermissionSettings responses to pr's ceiling.
func filterPermissionSettingsPayload(pr *auth.Principal, raw []byte) []byte {
	if pr == nil || pr.IsAdmin() || len(raw) == 0 {
		return raw
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return raw
	}
	if gp, ok := payload["globalPreset"].(string); ok && strings.TrimSpace(gp) != "" {
		if clamped, changed := clampPresetEnumToUserCeiling(gp, pr); changed {
			payload["globalPreset"] = clamped
		}
	}
	if settings, ok := payload["settings"].(map[string]any); ok && settings != nil {
		curPreset, _ := settings["permissionPreset"].(string)
		if clamped, changed := clampPresetEnumToUserCeiling(curPreset, pr); changed {
			_, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(clamped)
			settings["permissionPreset"] = upPreset
			settings["autoExecutionPolicy"] = execPolicy
			settings["nonWorkspaceFileAccessPolicy"] = filePolicy
			settings["enableTerminalSandbox"] = sandbox
		}
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return raw
	}
	return out
}

// filterListBackgroundTasksPayload filters ListBackgroundTasks RPC responses to cascades visible to pr.
func (p *Proxy) filterListBackgroundTasksPayload(pr *auth.Principal, raw []byte) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(raw) == 0 {
		return raw
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil {
		return []byte(`{"tasks":[]}`)
	}
	for _, key := range []string{"tasks", "backgroundTasks"} {
		arrRaw, ok := root[key]
		if !ok || len(arrRaw) == 0 {
			continue
		}
		if pr.Permissions.ProjectMode == auth.ProjectModeNone {
			root[key] = json.RawMessage(`[]`)
			continue
		}
		var items []json.RawMessage
		if json.Unmarshal(arrRaw, &items) != nil {
			root[key] = json.RawMessage(`[]`)
			continue
		}
		kept := make([]json.RawMessage, 0, len(items))
		for _, itemRaw := range items {
			var m map[string]any
			if json.Unmarshal(itemRaw, &m) != nil {
				continue
			}
			cid, _ := m["cascadeId"].(string)
			if strings.TrimSpace(cid) == "" {
				cid, _ = m["conversationId"].(string)
			}
			if strings.TrimSpace(cid) != "" && p.canPrincipalAccessCascadeID(pr, cid) {
				kept = append(kept, itemRaw)
			}
		}
		if enc, err := json.Marshal(kept); err == nil {
			root[key] = json.RawMessage(enc)
		}
	}
	out, err := json.Marshal(root)
	if err != nil {
		return []byte(`{"tasks":[]}`)
	}
	return out
}

// extractSummaryACLFields reads projectId and workspace URIs from a decoded trajectory summary map.
func extractSummaryACLFields(s map[string]interface{}) (projectID string, workspaceURIs []string) {
	if s == nil {
		return "", nil
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if pid, ok := meta["projectId"].(string); ok {
			projectID = strings.TrimSpace(pid)
		}
		if rawURIs, ok := meta["workspaceUris"].([]interface{}); ok {
			for _, u := range rawURIs {
				if str, ok := u.(string); ok && strings.TrimSpace(str) != "" {
					workspaceURIs = append(workspaceURIs, strings.TrimSpace(str))
				}
			}
		}
	}
	if rawWS, ok := s["workspaces"].([]interface{}); ok {
		for _, ws := range rawWS {
			if wm, ok := ws.(map[string]interface{}); ok {
				if u, ok := wm["workspaceFolderAbsoluteUri"].(string); ok && strings.TrimSpace(u) != "" {
					workspaceURIs = append(workspaceURIs, strings.TrimSpace(u))
				}
			}
		}
	}
	return projectID, workspaceURIs
}

// filterRawSummariesForPrincipal removes trajectories outside pr's project ACL in-place.
func filterRawSummariesForPrincipal(pr *auth.Principal, summaries map[string]map[string]interface{}) {
	filterRawSummariesForPrincipalWithProxy(nil, pr, summaries)
}

func filterRawSummariesForPrincipalWithProxy(p *Proxy, pr *auth.Principal, summaries map[string]map[string]interface{}) {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		clear(summaries)
		return
	}
	overrides := loadConversationProjectOverrides()
	// First evaluate main conversations; keep side-questions/subagents only if their parent conversation is allowed.
	allowedMain := make(map[string]bool, len(summaries))
	var children []string
	for id, s := range summaries {
		if s == nil {
			delete(summaries, id)
			continue
		}
		if isSQ, _ := s["isSideQuestion"].(bool); isSQ {
			children = append(children, id)
			continue
		}
		if ov, hasOv := overrides[id]; hasOv {
			var ovURIs []string
			if ov.WorkspaceURI != "" {
				ovURIs = []string{ov.WorkspaceURI}
			}
			if canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, ov.ProjectID, ovURIs) {
				allowedMain[id] = true
			} else {
				delete(summaries, id)
			}
			continue
		}
		pid, uris := extractSummaryACLFields(s)
		if canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, pid, uris) {
			allowedMain[id] = true
		} else if parentID := extractSummaryACLParentID(s); parentID != "" && parentID != id {
			children = append(children, id)
		} else {
			delete(summaries, id)
		}
	}
	for _, cid := range children {
		s := summaries[cid]
		if s == nil {
			continue
		}
		parentID := extractSummaryACLParentID(s)
		if parentID != "" && allowedMain[parentID] {
			continue
		}
		pid, uris := extractSummaryACLFields(s)
		if !canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, pid, uris) {
			delete(summaries, cid)
		}
	}
}

// filterSummariesDeltaForPrincipal returns a copy of delta containing only conversations visible to pr.
func (p *Proxy) filterSummariesDeltaForPrincipal(pr *auth.Principal, delta *SummariesDeltaPayload) *SummariesDeltaPayload {
	if delta == nil || pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return delta
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return nil
	}
	out := &SummariesDeltaPayload{
		BaseRev: delta.BaseRev,
	}
	if len(delta.Upserted) > 0 {
		overrides := loadConversationProjectOverrides()
		upserted := make(map[string]json.RawMessage, len(delta.Upserted))
		for cid, raw := range delta.Upserted {
			if ov, hasOv := overrides[cid]; hasOv {
				var ovURIs []string
				if ov.WorkspaceURI != "" {
					ovURIs = []string{ov.WorkspaceURI}
				}
				if canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, ov.ProjectID, ovURIs) {
					upserted[cid] = raw
				}
				continue
			}
			var m map[string]interface{}
			if json.Unmarshal(raw, &m) == nil {
				pid, uris := extractSummaryACLFields(m)
				if canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, pid, uris) {
					upserted[cid] = raw
				}
			}
		}
		if len(upserted) > 0 {
			out.Upserted = upserted
		}
	}
	if len(delta.Removed) > 0 {
		removed := make([]string, 0, len(delta.Removed))
		for _, cid := range delta.Removed {
			if p.canPrincipalAccessCascadeID(pr, cid) {
				removed = append(removed, cid)
			}
		}
		if len(removed) > 0 {
			out.Removed = removed
		}
	}
	if len(out.Upserted) == 0 && len(out.Removed) == 0 {
		return nil
	}
	return out
}

// canPrincipalAccessDraftScope enforces platform and project ACL on roaming draft scope keys.
// Scope keys follow patterns like:
//   - "conv:<cascadeId>" / "<cascadeId>" -> Antigravity conversation ACL
//   - "new:<workspaceUri|projectId>" / "new" -> Antigravity project ACL
//   - "cx1:<nodeId>:<threadOrNew>" / "codex:*" -> ChatGPT platform ACL (and project mode check)
func (p *Proxy) canPrincipalAccessDraftScope(pr *auth.Principal, scopeKey string) bool {
	if pr == nil || pr.IsAdmin() {
		return true
	}
	sk := strings.TrimSpace(scopeKey)
	if sk == "" {
		return false
	}
	if strings.HasPrefix(sk, "cx1:") || strings.HasPrefix(sk, "codex:") {
		if !pr.CanAccessPlatform(auth.EngineChatGPT) {
			return false
		}
		return pr.Permissions.ProjectMode != auth.ProjectModeNone
	}
	if !pr.CanAccessPlatform(auth.EngineAntigravity) {
		return false
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	if strings.HasPrefix(sk, "conv:") {
		cid := strings.TrimPrefix(sk, "conv:")
		return p.canPrincipalAccessCascadeID(pr, cid)
	}
	if sk == "new" || sk == "new:outside-of-project" {
		return pr.CanAccessUnassigned()
	}
	if strings.HasPrefix(sk, "new:") {
		target := strings.TrimSpace(strings.TrimPrefix(sk, "new:"))
		if target == "" {
			return pr.CanAccessUnassigned()
		}
		if strings.HasPrefix(target, "file://") || strings.HasPrefix(target, "/") || isRemoteURI(target) {
			return canPrincipalAccessCascadeMeta(pr, auth.LocalNodeID, "", []string{target})
		}
		return canPrincipalAccessCascadeMeta(pr, auth.LocalNodeID, target, nil)
	}
	if cascadeIDRe.MatchString(sk) {
		return p.canPrincipalAccessCascadeID(pr, sk)
	}
	return false
}

// isDirEmpty reports whether dir exists and contains zero directory entries.
func isDirEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return len(entries) == 0
}

// userScopedDataPath returns a per-user JSON storage path under <dataDir>/users/<user_id>/<filename>
// for non-builtin users, while preserving root <dataDir>/<filename> for usr_admin and standalone tests.
func userScopedDataPath(pr *auth.Principal, filename string) string {
	base := config.GetDataDir()
	if pr == nil || pr.UserID == "" || pr.UserID == auth.BuiltInAdminUserID || pr.IsLocalCLI || pr.IsHubController || pr.IsHubNode {
		return filepath.Join(base, filename)
	}
	safeID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, pr.UserID)
	return filepath.Join(base, "users", safeID, filename)
}

// ResolveCascadeProjectInfo resolves a cascadeID's Antigravity project ID and workspace root paths
// for fail-closed notification/push ACL checks.
func (p *Proxy) ResolveCascadeProjectInfo(ctx context.Context, cascadeID string) (projectID, projectPath string, rootPaths []string, ok bool) {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return "", "", nil, false
	}
	cid := strings.TrimSpace(cascadeID)
	if entry, found := defaultBtwTracker.snapshotAll()[cid]; found && strings.TrimSpace(entry.ParentCascadeID) != "" {
		cid = strings.TrimSpace(entry.ParentCascadeID)
	} else {
		hierarchyMu.RLock()
		hm, hasH := hierarchyCache[cid]
		hierarchyMu.RUnlock()
		if hasH && strings.TrimSpace(hm.parentID) != "" {
			cid = strings.TrimSpace(hm.parentID)
		}
	}

	var pid string
	var paths []string
	var found bool

	if ov, exists := loadConversationProjectOverrides()[cid]; exists {
		pid = strings.TrimSpace(ov.ProjectID)
		if strings.TrimSpace(ov.WorkspaceURI) != "" {
			paths = append(paths, strings.TrimSpace(ov.WorkspaceURI))
		}
		found = true
	}
	if !found {
		if port, token := p.ActiveUpstream(); port > 0 {
			if summaries, err := p.fetchTrajectoriesSummary(port, token); err == nil {
				if sum, exists := summaries[cid]; exists {
					found = true
					if sum.TrajectoryMetadata != nil {
						pid = strings.TrimSpace(sum.TrajectoryMetadata.ProjectID)
						for _, u := range sum.TrajectoryMetadata.WorkspaceUris {
							if s := strings.TrimSpace(u); s != "" {
								paths = append(paths, s)
							}
						}
					}
					for _, ws := range sum.Workspaces {
						if s := strings.TrimSpace(ws.WorkspaceFolderAbsoluteUri); s != "" {
							paths = append(paths, s)
						}
					}
				}
			}
		}
	}
	if len(paths) == 0 && ctx != nil {
		if dirs := p.resolveCascadeWorkspaceDirs(ctx, cid); len(dirs) > 0 {
			paths = append(paths, dirs...)
			found = true
		}
	}
	if !found && pid == "" && len(paths) == 0 {
		return "", "", nil, false
	}
	primary := ""
	if len(paths) > 0 {
		primary = paths[0]
	}
	return pid, primary, paths, true
}
