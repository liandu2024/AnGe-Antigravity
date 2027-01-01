package codex

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/auth"
)

// SetAuthStores attaches the unified v2.0.0 UsersStore and SessionStore to Service
// so Codex HTTP/WS Policy Gate, project filtering, sandbox ceilings, and active WS revocation work live.
func (s *Service) SetAuthStores(users *auth.UsersStore, sessions *auth.SessionStore) {
	if s == nil {
		return
	}
	s.authMu.Lock()
	s.usersStore = users
	s.sessionStore = sessions
	s.authMu.Unlock()
}

func (s *Service) getAuthStores() (*auth.UsersStore, *auth.SessionStore) {
	if s == nil {
		return nil, nil
	}
	s.authMu.RLock()
	u, sess := s.usersStore, s.sessionStore
	s.authMu.RUnlock()
	return u, sess
}

// SetAuthStores forwards auth store registration to the underlying Service.
func (h *Handler) SetAuthStores(users *auth.UsersStore, sessions *auth.SessionStore) {
	if h == nil || h.svc == nil {
		return
	}
	h.svc.SetAuthStores(users, sessions)
}

// resolveLivePrincipal resolves the request's Principal against live UsersStore.
// Returns (nil, true) only in standalone unit tests without auth stores or principal in context.
// When auth stores are attached, missing/disabled users fail closed (nil, false).
func (h *Handler) resolveLivePrincipal(r *http.Request) (*auth.Principal, bool) {
	if r == nil {
		return nil, true
	}
	var users *auth.UsersStore
	if h != nil && h.svc != nil {
		users, _ = h.svc.getAuthStores()
	}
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

func isAdminOnlyCodexRoute(method, path string) bool {
	if path == "/gateway/codex/takeover" {
		return true
	}
	if path == "/gateway/codex/settings" && method != http.MethodGet && method != http.MethodHead {
		return true
	}
	if path == "/gateway/codex/projects/update" || path == "/gateway/codex/projects/delete" {
		return true
	}
	if path == "/gateway/codex/plugins" || strings.HasPrefix(path, "/gateway/codex/plugins/") {
		return true
	}
	if path == "/gateway/codex/automations" || strings.HasPrefix(path, "/gateway/codex/automations/") {
		return true
	}
	return false
}

func (h *Handler) canPrincipalAccessNativeProject(pr *auth.Principal, np NativeProject) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	return pr.CanAccessProject(auth.LocalNodeID, np.ID, np.Path, np.RootPaths)
}

func (h *Handler) filterProjectsSnapshot(pr *auth.Principal, snap *NativeProjectsSnapshot) *NativeProjectsSnapshot {
	if snap == nil || pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return snap
	}
	out := &NativeProjectsSnapshot{
		HasNativeProjects: snap.HasNativeProjects,
		Projects:          []NativeProject{},
		ThreadProjectMap:  map[string]string{},
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return out
	}
	allowedPaths := make(map[string]bool)
	for _, np := range snap.Projects {
		if h.canPrincipalAccessNativeProject(pr, np) {
			out.Projects = append(out.Projects, np)
			if np.Path != "" {
				allowedPaths[np.Path] = true
			}
		}
	}
	for tid, path := range snap.ThreadProjectMap {
		if allowedPaths[path] {
			out.ThreadProjectMap[tid] = path
		}
	}
	// Selected mode hides unassigned/projectless threads completely.
	out.ProjectlessThreadIDs = nil
	return out
}

func (h *Handler) canPrincipalAccessThreadDetail(pr *auth.Principal, td ThreadDetail) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	if td.Projectless {
		return pr.CanAccessUnassigned()
	}
	var paths []string
	if strings.TrimSpace(td.ProjectPath) != "" {
		paths = append(paths, strings.TrimSpace(td.ProjectPath))
	}
	if strings.TrimSpace(td.Cwd) != "" && !IsNoProjectCwd(td.Cwd) {
		paths = append(paths, strings.TrimSpace(td.Cwd))
	}
	if strings.TrimSpace(td.ProjectID) == "" && len(paths) == 0 {
		return pr.CanAccessUnassigned()
	}
	return pr.CanAccessProject(auth.LocalNodeID, strings.TrimSpace(td.ProjectID), "", paths)
}

func (h *Handler) filterThreadList(pr *auth.Principal, items []ThreadDetail) []ThreadDetail {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return items
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return []ThreadDetail{}
	}
	out := make([]ThreadDetail, 0, len(items))
	for _, td := range items {
		if h.canPrincipalAccessThreadDetail(pr, td) {
			out = append(out, td)
		}
	}
	return out
}

// matchNativeProjectByPath matches rawPath against snap's native project roots using exact normalized
// lookup first, then canonical symlink/case-folded equality and deepest-root containment.
func matchNativeProjectByPath(snap *NativeProjectsSnapshot, rawPath string) (NativeProject, bool) {
	if snap == nil || len(snap.Projects) == 0 {
		return NativeProject{}, false
	}
	norm := normalizeCodexProjectPath(rawPath)
	if norm == "" {
		return NativeProject{}, false
	}
	if np, found := snap.rootToProject[norm]; found {
		return np, true
	}
	targetKey := auth.CanonicalLocalProjectKey(auth.LocalNodeID, norm)
	if targetKey == "" {
		return NativeProject{}, false
	}
	const rootPrefix = "node:" + auth.LocalNodeID + "|root:"
	targetFolded := strings.TrimPrefix(targetKey, rootPrefix)
	sep := string(filepath.Separator)

	var bestSub NativeProject
	bestSubLen := -1
	for _, np := range snap.Projects {
		for _, rp := range np.RootPaths {
			rk := auth.CanonicalLocalProjectKey(auth.LocalNodeID, rp)
			if rk == "" {
				continue
			}
			if rk == targetKey {
				return np, true
			}
			rootFolded := strings.TrimPrefix(rk, rootPrefix)
			if rootFolded == "" || rootFolded == sep {
				continue
			}
			prefix := rootFolded
			if !strings.HasSuffix(prefix, sep) {
				prefix += sep
			}
			if strings.HasPrefix(targetFolded, prefix) && len(rootFolded) > bestSubLen {
				bestSub = np
				bestSubLen = len(rootFolded)
			}
		}
	}
	if bestSubLen >= 0 {
		return bestSub, true
	}
	return NativeProject{}, false
}

// Bound the work even when a member's projects are very far down the global list.
// Ask for only the number of slots left so the cursor never skips a visible row.
func (h *Handler) listVisibleThreads(ctx context.Context, pr *auth.Principal, limit int, cursor string, refresh bool) ([]ThreadDetail, string, error) {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return h.svc.ListThreadsWithOptions(ctx, limit, cursor, refresh)
	}
	if pr.Permissions.ProjectMode != auth.ProjectModeSelected {
		return []ThreadDetail{}, "", nil
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	visible := make([]ThreadDetail, 0, limit)
	seen := make(map[string]bool)
	for page := 0; page < 8 && len(visible) < limit; page++ {
		seen[cursor] = true
		rows, next, err := h.svc.ListThreadsWithOptions(ctx, limit-len(visible), cursor, refresh)
		if err != nil {
			return nil, "", err
		}
		for _, td := range h.filterThreadList(pr, rows) {
			visible = append(visible, td)
			// Remember cwd/projectPath for ALL visible rows (including page 0) so subsequent
			// thread-detail / WS / approval ACL checks succeed even if threadsCacheData rotates.
			if metaCwd := firstNonEmptyStr(td.Cwd, td.ProjectPath); metaCwd != "" && h.svc.state != nil {
				h.svc.state.RememberThreadMeta(RawThreadID(td.ID), firstNonEmptyStr(td.Name, td.Preview), metaCwd)
			}
		}
		cursor = strings.TrimSpace(next)
		if cursor == "" || seen[cursor] {
			return visible, "", nil
		}
	}
	return visible, cursor, nil
}

// canPrincipalAccessThread verifies whether pr has project ACL access to threadID.
func (h *Handler) canPrincipalAccessThread(ctx context.Context, pr *auth.Principal, threadID string) bool {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return true
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return false
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return false
	}
	if h == nil || h.svc == nil {
		return false
	}

	// 1. Check authoritative native project assignments.
	snap := h.svc.ListNativeProjects(ctx)
	if snap.projectlessSet[rawID] {
		return pr.CanAccessUnassigned()
	}
	if np, ok := snap.threadToProject[rawID]; ok {
		return h.canPrincipalAccessNativeProject(pr, np)
	}
	if path, ok := snap.ThreadProjectMap[rawID]; ok && path != "" {
		for _, np := range snap.Projects {
			if np.Path == path {
				return h.canPrincipalAccessNativeProject(pr, np)
			}
		}
	}

	// 2. Check StateStore cached thread metadata (cwd) or cached thread list.
	if h.svc.state != nil {
		_, cwd := h.svc.state.CachedThreadMeta(rawID)
		if strings.TrimSpace(cwd) != "" {
			if IsNoProjectCwd(cwd) {
				return pr.CanAccessUnassigned()
			}
			if snap.HasNativeProjects {
				np, found := matchNativeProjectByPath(snap, cwd)
				return found && h.canPrincipalAccessNativeProject(pr, np)
			}
			return pr.CanAccessPath(auth.LocalNodeID, cwd)
		}
	}
	h.svc.listMu.Lock()
	cached := append([]ThreadDetail(nil), h.svc.threadsCacheData...)
	h.svc.listMu.Unlock()
	for _, td := range cached {
		if RawThreadID(td.ID) == rawID {
			if metaCwd := firstNonEmptyStr(td.Cwd, td.ProjectPath); metaCwd != "" && h.svc.state != nil {
				h.svc.state.RememberThreadMeta(rawID, firstNonEmptyStr(td.Name, td.Preview), metaCwd)
			}
			return h.canPrincipalAccessThreadDetail(pr, td)
		}
	}

	// 3. Cold-start / deep-page fallback: resolve authoritative thread ownership via lightweight
	// thread/read(includeTurns: false) so authorized threads outside hot cache never fail with 403.
	if pid, projPath, roots, ok := h.svc.ResolveThreadProjectInfo(ctx, rawID); ok {
		if pid == "" && projPath == "" && len(roots) == 0 {
			return pr.CanAccessUnassigned()
		}
		if projPath != "" && h.svc.state != nil {
			h.svc.state.RememberThreadMeta(rawID, "", projPath)
		}
		return pr.CanAccessProject(auth.LocalNodeID, pid, projPath, roots)
	}

	// Fail closed if thread project ownership cannot be proven for a restricted user.
	return false
}

func (h *Handler) filterPendingApprovals(ctx context.Context, pr *auth.Principal, items []*PendingApproval) []*PendingApproval {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		return items
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		return []*PendingApproval{}
	}
	out := make([]*PendingApproval, 0, len(items))
	for _, ap := range items {
		if ap == nil {
			continue
		}
		if h.canPrincipalAccessThread(ctx, pr, ap.ThreadID) {
			out = append(out, ap)
		}
	}
	return out
}

// clampAndValidateSandbox enforces the user's Codex execution permission ceiling.
// Rejects explicit requests above ceiling (403 sandbox_ceiling_exceeded) and clamps empty defaults to ceiling.
func clampAndValidateSandbox(pr *auth.Principal, reqSandbox, reqApprovalPolicy string) (sandbox, approvalPolicy string, status int, errCode, errMsg string) {
	if pr == nil || pr.IsAdmin() {
		return reqSandbox, reqApprovalPolicy, 0, "", ""
	}
	ceiling := auth.NormalizeCodexSandbox(pr.Permissions.CodexMaxSandbox)
	rawSB := strings.ToLower(strings.TrimSpace(reqSandbox))
	rawAP := strings.ToLower(strings.TrimSpace(reqApprovalPolicy))

	if rawSB != "" {
		if pr.CodexSandboxExceedsCeiling(rawSB) {
			return "", "", http.StatusForbidden, "sandbox_ceiling_exceeded", "请求的 Codex 执行权限超过管理员为当前账号设置的上限（" + ceiling + "）"
		}
		sandbox = rawSB
	} else {
		// Default omitted sandbox strictly clamped to user's ceiling (e.g. read-only user never defaults to workspace-write).
		sandbox, _ = pr.ClampCodexSandbox(MaxRemoteSandboxMode)
	}

	if rawAP == "never" && ceiling != auth.CodexSandboxFullAccess {
		return "", "", http.StatusForbidden, "sandbox_ceiling_exceeded", "当前账号的 Codex 执行权限上限不允许关闭审批（approvalPolicy=never）"
	}
	if rawAP == "" {
		if sandbox == auth.CodexSandboxFullAccess {
			approvalPolicy = "never"
		} else {
			approvalPolicy = "on-request"
		}
	} else {
		approvalPolicy = rawAP
	}
	return sandbox, approvalPolicy, 0, "", ""
}

// checkApprovalAgainstPrincipal verifies project ACL and sandbox ceiling before reading/submitting an approval.
func (h *Handler) checkApprovalAgainstPrincipal(ctx context.Context, pr *auth.Principal, approvalKey, decision string, isSubmit bool) (int, string, string) {
	if pr == nil || pr.IsAdmin() {
		return 0, "", ""
	}
	var target *PendingApproval
	if h != nil && h.svc != nil && h.svc.state != nil {
		for _, ap := range h.svc.state.PendingApprovals("") {
			if ap != nil && ap.ApprovalKey == approvalKey {
				target = ap
				break
			}
		}
	}
	if target == nil {
		// Let downstream SubmitApproval return 404/409 only after verifying user has project access mode != none.
		if pr.Permissions.ProjectMode == auth.ProjectModeNone {
			return http.StatusForbidden, "project_forbidden", "当前账号无权操作该审批"
		}
		return 0, "", ""
	}
	if !h.canPrincipalAccessThread(ctx, pr, target.ThreadID) {
		return http.StatusForbidden, "project_forbidden", "当前账号无权访问该审批所属项目"
	}
	if !isSubmit {
		return 0, "", ""
	}
	dec := strings.ToLower(strings.TrimSpace(decision))
	if dec == "decline" || dec == "cancel" || dec == "deny" {
		return 0, "", ""
	}
	ceiling := auth.NormalizeCodexSandbox(pr.Permissions.CodexMaxSandbox)
	if ceiling == auth.CodexSandboxReadOnly {
		return http.StatusForbidden, "sandbox_ceiling_exceeded", "当前账号 Codex 执行权限上限为只读分析，禁止放行写入或命令执行审批"
	}
	if ceiling != auth.CodexSandboxFullAccess {
		if dec == "acceptforsession" || dec == "accept_for_session" || dec == "acceptwithpolicy" {
			return http.StatusForbidden, "sandbox_ceiling_exceeded", "当前账号 Codex 权限上限禁止会话级自动放行，仅支持单次批准或拒绝"
		}
	}
	return 0, "", ""
}

func isDirEmptyOrNew(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return os.IsNotExist(err)
	}
	return len(entries) == 0
}

func sanitizeUserDirName(userID string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, userID)
}

func codexUserTaskReadsPath(dataDir, userID string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		return ""
	}
	uid := strings.TrimSpace(userID)
	if uid == "" || uid == auth.BuiltInAdminUserID {
		return filepath.Join(filepath.Clean(dir), taskReadsFilename)
	}
	return filepath.Join(filepath.Clean(dir), "users", sanitizeUserDirName(uid), taskReadsFilename)
}

// ResolveThreadProjectInfo resolves a Codex thread (raw ID or cx_<id>) to its owning project metadata
// for fail-closed notification/push ACL checks.
func (s *Service) ResolveThreadProjectInfo(ctx context.Context, threadID string) (projectID, projectPath string, rootPaths []string, ok bool) {
	if s == nil {
		return "", "", nil, false
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return "", "", nil, false
	}
	snap := s.ListNativeProjects(ctx)
	if snap != nil {
		if snap.projectlessSet[rawID] {
			return "", "", nil, true
		}
		if np, found := snap.threadToProject[rawID]; found {
			return np.ID, np.Path, np.RootPaths, true
		}
		if path, found := snap.ThreadProjectMap[rawID]; found && path != "" {
			for _, np := range snap.Projects {
				if np.Path == path {
					return np.ID, np.Path, np.RootPaths, true
				}
			}
			return "", "", nil, false
		}
	}
	// Alert routing needs only the thread header. Avoid loading history or
	// resuming a running thread as a side effect of an ownership check.
	conn, err := s.activeConn()
	if err != nil {
		return "", "", nil, false
	}
	var header struct {
		Thread ThreadDetail `json:"thread"`
	}
	if err := conn.Call(ctx, "thread/read", map[string]any{
		"threadId": rawID, "includeTurns": false, "excludeTurns": true,
	}, &header); err != nil || RawThreadID(header.Thread.ID) != rawID {
		return "", "", nil, false
	}
	td := header.Thread
	if td.Projectless || IsNoProjectCwd(td.Cwd) {
		return "", "", nil, true
	}
	if strings.TrimSpace(td.Cwd) != "" && s.state != nil {
		s.state.RememberThreadMeta(rawID, firstNonEmptyStr(td.Name, td.Preview), td.Cwd)
	}
	if snap != nil && snap.HasNativeProjects {
		np, found := matchNativeProjectByPath(snap, td.Cwd)
		return np.ID, np.Path, np.RootPaths, found
	}
	path := strings.TrimSpace(td.Cwd)
	return "", path, nil, path != ""
}
