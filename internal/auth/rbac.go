package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"

	ProjectModeNone     = "none"
	ProjectModeSelected = "selected"
	ProjectModeAll      = "all"

	AGPermStrict  = "strict"
	AGPermDefault = "default"
	AGPermAuto    = "auto"
	AGPermTurbo   = "turbo"

	CodexSandboxReadOnly       = "read-only"
	CodexSandboxWorkspaceWrite = "workspace-write"
	CodexSandboxFullAccess     = "danger-full-access"

	LocalNodeID = "local"
)

var (
	ErrForbidden              = errors.New("forbidden")
	ErrProjectRootJailBlocked = errors.New("target directory must be a new path inside an allowed project root")
	ErrProjectAlreadyExists   = errors.New("target project directory already exists")
	ErrNoAllowedProjectRoots  = errors.New("no allowed project roots configured by administrator")
)

// PlatformPermissions defines per-platform access toggles for a user.
type PlatformPermissions struct {
	Antigravity bool `json:"antigravity"`
	ChatGPT     bool `json:"chatgpt"`
}

// UserPermissions defines the flat RBAC permission set for a user.
type UserPermissions struct {
	Platforms                 PlatformPermissions `json:"platforms"`
	ProjectMode               string              `json:"project_mode"`                // "none" | "selected" | "all"
	ProjectKeys               []string            `json:"project_keys,omitempty"`      // canonical project keys
	CanCreateProject          bool                `json:"can_create_project"`          // create/clone project permission
	AntigravityMaxPermission  string              `json:"antigravity_max_permission"`  // "strict" | "auto" | "turbo"
	CodexMaxSandbox           string              `json:"codex_max_sandbox"`           // "read-only" | "workspace-write" | "danger-full-access"
}

// ZeroPermissions returns the strict zero-access baseline for newly provisioned OIDC users.
func ZeroPermissions() UserPermissions {
	return UserPermissions{
		Platforms: PlatformPermissions{
			Antigravity: false,
			ChatGPT:     false,
		},
		ProjectMode:              ProjectModeNone,
		ProjectKeys:              nil,
		CanCreateProject:         false,
		AntigravityMaxPermission: AGPermStrict,
		CodexMaxSandbox:          CodexSandboxReadOnly,
	}
}

// FullAdminPermissions returns unrestricted permissions for the built-in admin role.
func FullAdminPermissions() UserPermissions {
	return UserPermissions{
		Platforms: PlatformPermissions{
			Antigravity: true,
			ChatGPT:     true,
		},
		ProjectMode:              ProjectModeAll,
		ProjectKeys:              nil,
		CanCreateProject:         true,
		AntigravityMaxPermission: AGPermTurbo,
		CodexMaxSandbox:          CodexSandboxFullAccess,
	}
}

// NormalizePermissions validates and normalizes user permission fields fail-closed.
func NormalizePermissions(p UserPermissions) UserPermissions {
	out := p
	switch strings.ToLower(strings.TrimSpace(out.ProjectMode)) {
	case ProjectModeAll:
		out.ProjectMode = ProjectModeAll
		out.ProjectKeys = nil
	case ProjectModeSelected:
		out.ProjectMode = ProjectModeSelected
		out.ProjectKeys = NormalizeProjectKeys(out.ProjectKeys)
	default:
		out.ProjectMode = ProjectModeNone
		out.ProjectKeys = nil
		out.CanCreateProject = false
	}
	out.AntigravityMaxPermission = NormalizeAGCeiling(out.AntigravityMaxPermission)
	out.CodexMaxSandbox = NormalizeCodexSandbox(out.CodexMaxSandbox)
	return out
}

// NormalizeAGCeiling normalizes a user's Antigravity local permission ceiling (fail-closed to strict).
func NormalizeAGCeiling(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case AGPermTurbo, "agent_permission_preset_turbo":
		return AGPermTurbo
	case AGPermAuto, "smart_auto", "auto_sandbox", "agent_permission_preset_auto":
		return AGPermAuto
	default:
		return AGPermStrict
	}
}

// AntigravityModeRank returns the ordinal severity of an Antigravity permission mode.
// strict(1) < default(2) < auto(3) < turbo(4); unknown returns 0.
func AntigravityModeRank(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case AGPermStrict, "request_review", "agent_permission_preset_request_review":
		return 1
	case AGPermDefault, "sandbox", "agent_permission_preset_default":
		return 2
	case AGPermAuto, "smart_auto", "auto_sandbox", "agent_permission_preset_auto":
		return 3
	case AGPermTurbo, "agent_permission_preset_turbo":
		return 4
	default:
		return 0
	}
}

// NormalizeCodexSandbox normalizes a ChatGPT · Codex sandbox tier (fail-closed to read-only).
func NormalizeCodexSandbox(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case CodexSandboxFullAccess:
		return CodexSandboxFullAccess
	case CodexSandboxWorkspaceWrite:
		return CodexSandboxWorkspaceWrite
	default:
		return CodexSandboxReadOnly
	}
}

// CodexSandboxRank returns the ordinal severity of a Codex sandbox mode.
// read-only(1) < workspace-write(2) < danger-full-access(3); unknown returns 0.
func CodexSandboxRank(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case CodexSandboxReadOnly:
		return 1
	case CodexSandboxWorkspaceWrite:
		return 2
	case CodexSandboxFullAccess:
		return 3
	default:
		return 0
	}
}

// NormalizeNodeID normalizes empty node IDs to LocalNodeID ("local").
func NormalizeNodeID(nodeID string) string {
	n := strings.TrimSpace(nodeID)
	if n == "" {
		return LocalNodeID
	}
	return n
}

func foldOSPath(p string) string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

// CanonicalizeLocalPath resolves ~, cleans separators, and applies EvalSymlinks when possible.
func CanonicalizeLocalPath(rawPath string) string {
	s := strings.TrimSpace(rawPath)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		if u, err := url.Parse(s); err == nil && u.Path != "" {
			s = u.Path
		}
	}
	s = ResolvePath(s)
	if abs, err := filepath.Abs(s); err == nil {
		s = abs
	}
	s = filepath.Clean(s)
	if real, err := filepath.EvalSymlinks(s); err == nil && real != "" {
		s = filepath.Clean(real)
	} else {
		// If the leaf doesn't exist yet, resolve the deepest existing ancestor.
		dir := filepath.Dir(s)
		base := filepath.Base(s)
		if dir != s {
			if realDir, err2 := filepath.EvalSymlinks(dir); err2 == nil && realDir != "" {
				s = filepath.Join(filepath.Clean(realDir), base)
			}
		}
	}
	return s
}

// IsRemoteProjectURI reports whether a workspace URI points to a non-local remote host.
func IsRemoteProjectURI(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(s, "vscode-remote://") ||
		strings.HasPrefix(s, "ssh://") ||
		strings.HasPrefix(s, "antigravity-remote://")
}

// CanonicalLocalProjectKey produces the cross-engine canonical key `node:<nodeId>|root:<canonicalRealPath>`.
func CanonicalLocalProjectKey(nodeID, rawPath string) string {
	cp := CanonicalizeLocalPath(rawPath)
	if cp == "" {
		return ""
	}
	return "node:" + NormalizeNodeID(nodeID) + "|root:" + foldOSPath(cp)
}

// CanonicalRemoteProjectKey produces `node:<nodeId>|remote:<normalizedURI>`.
func CanonicalRemoteProjectKey(nodeID, rawURI string) string {
	s := strings.TrimRight(strings.TrimSpace(rawURI), "/")
	if s == "" {
		return ""
	}
	return "node:" + NormalizeNodeID(nodeID) + "|remote:" + s
}

// CanonicalAGYProjectKey produces `node:<nodeId>|agy:<projectId>` for virtual projects lacking roots.
func CanonicalAGYProjectKey(nodeID, projectID string) string {
	pid := strings.TrimSpace(projectID)
	if pid == "" || pid == "outside-of-project" {
		return ""
	}
	return "node:" + NormalizeNodeID(nodeID) + "|agy:" + pid
}

// BuildCanonicalProjectKey derives the single canonical project key for a project across Antigravity and Codex:
// local path -> node:<id>|root:<realPath>, remote URI -> node:<id>|remote:<uri>, opaque ID -> node:<id>|agy:<id>.
func BuildCanonicalProjectKey(nodeID, projectID, rawPath, rawURI string) string {
	if p := strings.TrimSpace(rawPath); p != "" {
		if k := CanonicalLocalProjectKey(nodeID, p); k != "" {
			return k
		}
	}
	if u := strings.TrimSpace(rawURI); u != "" {
		if strings.HasPrefix(strings.ToLower(u), "file://") {
			if k := CanonicalLocalProjectKey(nodeID, u); k != "" {
				return k
			}
		} else if k := CanonicalRemoteProjectKey(nodeID, u); k != "" {
			return k
		}
	}
	if pid := strings.TrimSpace(projectID); pid != "" {
		return CanonicalAGYProjectKey(nodeID, pid)
	}
	return ""
}

// NormalizeProjectKey normalizes a stored or submitted project key.
func NormalizeProjectKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "node:") {
		if idx := strings.Index(s, "|root:"); idx > 0 {
			nodeID := strings.TrimPrefix(s[:idx], "node:")
			pathPart := s[idx+len("|root:"):]
			return CanonicalLocalProjectKey(nodeID, pathPart)
		}
		if idx := strings.Index(s, "|remote:"); idx > 0 {
			nodeID := strings.TrimPrefix(s[:idx], "node:")
			uriPart := s[idx+len("|remote:"):]
			return CanonicalRemoteProjectKey(nodeID, uriPart)
		}
		if idx := strings.Index(s, "|agy:"); idx > 0 {
			nodeID := strings.TrimPrefix(s[:idx], "node:")
			pidPart := s[idx+len("|agy:"):]
			return CanonicalAGYProjectKey(nodeID, pidPart)
		}
		return ""
	}
	if IsRemoteProjectURI(s) {
		return CanonicalRemoteProjectKey(LocalNodeID, s)
	}
	return CanonicalLocalProjectKey(LocalNodeID, s)
}

// NormalizeProjectKeys deduplicates and sorts canonical project keys.
func NormalizeProjectKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(keys))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		nk := NormalizeProjectKey(k)
		if nk == "" || seen[nk] {
			continue
		}
		seen[nk] = true
		out = append(out, nk)
	}
	sort.Strings(out)
	return out
}

// NormalizeAllowedProjectRoots canonicalizes and deduplicates admin-configured workspace creation roots.
func NormalizeAllowedProjectRoots(roots []string) []string {
	if len(roots) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(roots))
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		cp := CanonicalizeLocalPath(r)
		if cp == "" || cp == string(filepath.Separator) {
			continue
		}
		folded := foldOSPath(cp)
		if seen[folded] {
			continue
		}
		seen[folded] = true
		out = append(out, cp)
	}
	sort.Strings(out)
	return out
}

// Principal represents the authenticated actor attached to a request context.
type Principal struct {
	UserID      string
	Username    string
	DisplayName string
	Email       string
	Role        string
	SessionID   string
	ACLVersion  uint64
	Permissions UserPermissions

	// Machine-to-machine internal channels (Hub inter-node or local CLI admin_token).
	IsHubController bool
	IsHubNode       bool
	HubPeerID       string
	IsLocalCLI      bool

	// Precomputed lookup indexes for fast hot-path checks.
	projectKeySet   map[string]bool
	allowedRootDirs map[string][]string // nodeID -> []foldedCanonicalRoot
}

// NewPrincipalFromUser constructs a Principal from a persisted UserRecord and session ID.
func NewPrincipalFromUser(u UserRecord, sessionID string) *Principal {
	perms := u.Permissions
	if u.Role == RoleAdmin {
		perms = FullAdminPermissions()
	} else {
		perms = NormalizePermissions(perms)
	}
	p := &Principal{
		UserID:      u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Role:        u.Role,
		SessionID:   sessionID,
		ACLVersion:  u.ACLVersion,
		Permissions: perms,
	}
	p.buildIndexes()
	return p
}

func (p *Principal) buildIndexes() {
	if p == nil || len(p.Permissions.ProjectKeys) == 0 {
		return
	}
	p.projectKeySet = make(map[string]bool, len(p.Permissions.ProjectKeys))
	p.allowedRootDirs = make(map[string][]string)
	for _, raw := range p.Permissions.ProjectKeys {
		k := NormalizeProjectKey(raw)
		if k == "" {
			continue
		}
		p.projectKeySet[k] = true
		if idx := strings.Index(k, "|root:"); idx > 0 {
			nodeID := strings.TrimPrefix(k[:idx], "node:")
			rootPath := k[idx+len("|root:"):]
			if rootPath != "" {
				p.allowedRootDirs[nodeID] = append(p.allowedRootDirs[nodeID], rootPath)
			}
		}
	}
}

const PrincipalContextKey contextKey = "auth_principal"

// WithPrincipal attaches a Principal to ctx.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, PrincipalContextKey, p)
}

// PrincipalFromContext retrieves the authenticated Principal from ctx.
func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	if ctx == nil {
		return nil, false
	}
	p, ok := ctx.Value(PrincipalContextKey).(*Principal)
	return p, ok && p != nil
}

// IsAdmin reports whether the actor holds full administrative privileges.
func (p *Principal) IsAdmin() bool {
	if p == nil {
		return false
	}
	return p.Role == RoleAdmin || p.IsHubController || p.IsLocalCLI
}

// HasAnyAccess reports whether the user can enter at least one platform.
func (p *Principal) HasAnyAccess() bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	return p.Permissions.Platforms.Antigravity || p.Permissions.Platforms.ChatGPT
}

// CanAccessPlatform reports whether the actor may use the specified engine ("antigravity" | "chatgpt").
func (p *Principal) CanAccessPlatform(engine string) bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case EngineAntigravity:
		return p.Permissions.Platforms.Antigravity
	case EngineChatGPT:
		return p.Permissions.Platforms.ChatGPT
	default:
		return false
	}
}

// CanAccessUnassigned reports whether the actor may view or create projectless conversations/threads.
func (p *Principal) CanAccessUnassigned() bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	return p.Permissions.ProjectMode == ProjectModeAll
}

// CanCreateProject reports whether the actor has permission to create or clone projects.
func (p *Principal) CanCreateProject() bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	if p.Permissions.ProjectMode == ProjectModeNone {
		return false
	}
	return p.Permissions.CanCreateProject
}

// CanAccessProject checks whether the actor may access a project identified by nodeID, projectID, path/URI, or rootPaths.
func (p *Principal) CanAccessProject(nodeID, projectID, pathOrURI string, rootPaths []string) bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	switch p.Permissions.ProjectMode {
	case ProjectModeAll:
		return true
	case ProjectModeNone:
		return false
	case ProjectModeSelected:
		if len(p.projectKeySet) == 0 {
			return false
		}
		nid := NormalizeNodeID(nodeID)
		if pid := strings.TrimSpace(projectID); pid != "" && pid != "outside-of-project" {
			if p.projectKeySet[CanonicalAGYProjectKey(nid, pid)] {
				return true
			}
		}
		candidates := make([]string, 0, len(rootPaths)+1)
		if strings.TrimSpace(pathOrURI) != "" {
			candidates = append(candidates, pathOrURI)
		}
		candidates = append(candidates, rootPaths...)
		for _, cand := range candidates {
			cand = strings.TrimSpace(cand)
			if cand == "" {
				continue
			}
			if IsRemoteProjectURI(cand) {
				if p.projectKeySet[CanonicalRemoteProjectKey(nid, cand)] {
					return true
				}
				continue
			}
			if p.projectKeySet[CanonicalLocalProjectKey(nid, cand)] {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// isPathWithinRoot checks whether foldedTarget equals foldedRoot or is strictly beneath it.
func isPathWithinRoot(foldedTarget, foldedRoot string) bool {
	if foldedTarget == "" || foldedRoot == "" {
		return false
	}
	if foldedTarget == foldedRoot {
		return true
	}
	sep := string(filepath.Separator)
	prefix := foldedRoot
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	return strings.HasPrefix(foldedTarget, prefix)
}

// CanAccessPath verifies that rawPath (post-symlink resolution) lies inside the actor's authorized project roots.
func (p *Principal) CanAccessPath(nodeID, rawPath string) bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	switch p.Permissions.ProjectMode {
	case ProjectModeAll:
		return true
	case ProjectModeSelected:
		nid := NormalizeNodeID(nodeID)
		roots := p.allowedRootDirs[nid]
		if len(roots) == 0 {
			return false
		}
		if IsRemoteProjectURI(rawPath) {
			return p.projectKeySet[CanonicalRemoteProjectKey(nid, rawPath)]
		}
		cp := CanonicalizeLocalPath(rawPath)
		if cp == "" {
			return false
		}
		folded := foldOSPath(cp)
		for _, root := range roots {
			if isPathWithinRoot(folded, root) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// CanCreateProjectAt validates whether the actor may create/clone a new project at targetDir.
// Under ProjectModeSelected, targetDir MUST sit strictly beneath one of allowedRoots (never equal
// to the root itself), must not traverse symlinks outside the root, and when mustNotExist is true
// must not point to an already existing non-empty directory.
func (p *Principal) CanCreateProjectAt(allowedRoots []string, targetDir string, mustNotExist bool) (string, error) {
	if p == nil || !p.CanCreateProject() {
		return "", ErrForbidden
	}
	raw := strings.TrimSpace(targetDir)
	if raw == "" {
		return "", fmt.Errorf("%w: empty target path", ErrProjectRootJailBlocked)
	}
	cleanTarget := CanonicalizeLocalPath(raw)
	if cleanTarget == "" {
		return "", fmt.Errorf("%w: invalid target path", ErrProjectRootJailBlocked)
	}
	if p.IsAdmin() || p.Permissions.ProjectMode == ProjectModeAll {
		return cleanTarget, nil
	}

	// Selected mode: enforce strict jail inside admin-configured allowed_project_roots.
	normRoots := NormalizeAllowedProjectRoots(allowedRoots)
	if len(normRoots) == 0 {
		return "", ErrNoAllowedProjectRoots
	}

	// Resolve every existing ancestor so symlinked intermediate dirs cannot escape the jail.
	resolvedTarget, err := resolvePathStrictForCreate(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrProjectRootJailBlocked, err)
	}
	foldedTarget := foldOSPath(resolvedTarget)

	insideAllowed := false
	for _, root := range normRoots {
		foldedRoot := foldOSPath(root)
		// Must be a strict child directory (cannot register the shared root itself as a project).
		if foldedTarget != foldedRoot && isPathWithinRoot(foldedTarget, foldedRoot) {
			insideAllowed = true
			break
		}
	}
	if !insideAllowed {
		return "", ErrProjectRootJailBlocked
	}

	if mustNotExist {
		if fi, statErr := os.Lstat(resolvedTarget); statErr == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("%w: symlinks are not allowed", ErrProjectRootJailBlocked)
			}
			if !fi.IsDir() {
				return "", ErrProjectAlreadyExists
			}
			entries, readErr := os.ReadDir(resolvedTarget)
			if readErr != nil || len(entries) > 0 {
				return "", ErrProjectAlreadyExists
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return "", statErr
		}
	}
	return resolvedTarget, nil
}

// resolvePathStrictForCreate resolves the deepest existing ancestor via EvalSymlinks and
// re-joins any not-yet-created suffix segments while rejecting symlink components.
func resolvePathStrictForCreate(raw string) (string, error) {
	p := ResolvePath(strings.TrimSpace(raw))
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(abs)

	var tail []string
	cur := clean
	for {
		fi, statErr := os.Lstat(cur)
		if statErr == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				return "", errors.New("path contains symlink")
			}
			realCur, evalErr := filepath.EvalSymlinks(cur)
			if evalErr != nil {
				return "", evalErr
			}
			out := filepath.Clean(realCur)
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return out, nil
		}
		if !errors.Is(statErr, os.ErrNotExist) {
			return "", statErr
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", statErr
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// AntigravityPresetExceedsCeiling reports whether mode exceeds the user's Antigravity ceiling.
func (p *Principal) AntigravityPresetExceedsCeiling(mode string) bool {
	if p == nil {
		return true
	}
	if p.IsAdmin() {
		return false
	}
	reqRank := AntigravityModeRank(mode)
	if reqRank == 0 {
		return false
	}
	maxRank := AntigravityModeRank(p.Permissions.AntigravityMaxPermission)
	return reqRank > maxRank
}

// ClampAntigravityMode returns min(requested, user ceiling) and whether requested exceeded the ceiling.
func (p *Principal) ClampAntigravityMode(requested string) (string, bool) {
	if p == nil {
		return AGPermStrict, true
	}
	if p.IsAdmin() {
		if AntigravityModeRank(requested) == 0 {
			return AGPermTurbo, false
		}
		return strings.ToLower(strings.TrimSpace(requested)), false
	}
	ceiling := NormalizeAGCeiling(p.Permissions.AntigravityMaxPermission)
	reqRank := AntigravityModeRank(requested)
	ceilRank := AntigravityModeRank(ceiling)
	if reqRank == 0 {
		return ceiling, false
	}
	if reqRank > ceilRank {
		return ceiling, true
	}
	switch reqRank {
	case 1:
		return AGPermStrict, false
	case 2:
		return AGPermDefault, false
	case 3:
		return AGPermAuto, false
	default:
		return AGPermTurbo, false
	}
}

// CodexSandboxExceedsCeiling reports whether sandboxMode exceeds the user's Codex ceiling.
func (p *Principal) CodexSandboxExceedsCeiling(sandboxMode string) bool {
	if p == nil {
		return true
	}
	if p.IsAdmin() {
		return false
	}
	reqRank := CodexSandboxRank(sandboxMode)
	if reqRank == 0 {
		return false
	}
	maxRank := CodexSandboxRank(p.Permissions.CodexMaxSandbox)
	return reqRank > maxRank
}

// ClampCodexSandbox returns min(requested, user ceiling) and whether requested exceeded the ceiling.
func (p *Principal) ClampCodexSandbox(requested string) (string, bool) {
	if p == nil {
		return CodexSandboxReadOnly, true
	}
	if p.IsAdmin() {
		if CodexSandboxRank(requested) == 0 {
			return CodexSandboxWorkspaceWrite, false
		}
		return NormalizeCodexSandbox(requested), false
	}
	ceiling := NormalizeCodexSandbox(p.Permissions.CodexMaxSandbox)
	if strings.TrimSpace(requested) == "" {
		if CodexSandboxRank(CodexSandboxWorkspaceWrite) <= CodexSandboxRank(ceiling) {
			return CodexSandboxWorkspaceWrite, false
		}
		return ceiling, false
	}
	reqRank := CodexSandboxRank(requested)
	ceilRank := CodexSandboxRank(ceiling)
	if reqRank == 0 {
		return ceiling, true
	}
	if reqRank > ceilRank {
		return ceiling, true
	}
	return NormalizeCodexSandbox(requested), false
}
