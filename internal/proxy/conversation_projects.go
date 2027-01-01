package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
)

const (
	// outsideOfProjectID is Antigravity's canonical sentinel for standalone / unassigned conversations.
	outsideOfProjectID = "outside-of-project"

	// maxConversationProjectOverrides bounds conversation_projects.json growth.
	maxConversationProjectOverrides = 4096

	// projectHealDebounce merges bursty JetboxSubscribeToSummaries deltas (e.g. during streaming)
	// into a single JetboxWriteSummary self-heal call.
	projectHealDebounceDefault = 350 * time.Millisecond
	projectHealCooldownDefault = 2 * time.Second
	projectHealMaxBackoff      = 30 * time.Second
)

// ConversationProjectOverride stores an explicit gateway-authoritative project assignment
// for a conversation. ProjectID == "outside-of-project" marks an explicit removal out of any project.
type ConversationProjectOverride struct {
	ProjectID     string `json:"projectId"`
	WorkspaceURI  string `json:"workspaceUri,omitempty"`
	WorkspaceName string `json:"workspaceName,omitempty"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
}

// ConversationProjectsStore is the on-disk schema for <dataDir>/conversation_projects.json.
type ConversationProjectsStore struct {
	Version   int                                    `json:"version"`
	UpdatedAt string                                 `json:"updated_at,omitempty"`
	Overrides map[string]ConversationProjectOverride `json:"overrides"`
}

// MoveConversationProjectRequest is the JSON payload accepted by POST /gateway/conversations/move-project.
type MoveConversationProjectRequest struct {
	CascadeID    string `json:"cascadeId"`
	ProjectID    string `json:"projectId"`
	WorkspaceURI string `json:"workspaceUri,omitempty"`
}

// MoveConversationProjectResponse is the JSON payload returned by POST /gateway/conversations/move-project.
type MoveConversationProjectResponse struct {
	OK             bool   `json:"ok"`
	CascadeID      string `json:"cascadeId"`
	ProjectID      string `json:"projectId"`
	WorkspaceURI   string `json:"workspaceUri"`
	WorkspaceName  string `json:"workspaceName"`
	UpstreamSynced bool   `json:"upstreamSynced"`
}

var (
	convProjectsMu          sync.RWMutex
	cachedConvProjectsPath  string
	cachedConvProjectsMTime time.Time
	cachedConvProjectsSize  int64
	cachedConvProjectsMap   map[string]ConversationProjectOverride

	// Overridable durations for fast unit tests.
	projectHealDebounce = projectHealDebounceDefault
	projectHealCooldown = projectHealCooldownDefault

	errMoveTargetNotFound  = errors.New("target project not found")
	errMoveTargetIsSidecar = errors.New("cannot move conversation into a sidecar or automation project")
)

type projectHealEntry struct {
	timer          *time.Timer
	pendingRaw     json.RawMessage
	pendingIsCloud bool
	lastSuccessAt  time.Time
	lastAttemptAt  time.Time
	failures       int
	inFlight       bool
}

type projectHealController struct {
	mu      sync.Mutex
	entries map[string]*projectHealEntry
}

func getConversationProjectsFilePath() string {
	return filepath.Join(config.GetDataDir(), "conversation_projects.json")
}

func cloneConversationProjectOverrides(src map[string]ConversationProjectOverride) map[string]ConversationProjectOverride {
	if len(src) == 0 {
		return make(map[string]ConversationProjectOverride)
	}
	out := make(map[string]ConversationProjectOverride, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func resetConversationProjectOverridesCache() {
	convProjectsMu.Lock()
	cachedConvProjectsPath = ""
	cachedConvProjectsMTime = time.Time{}
	cachedConvProjectsSize = 0
	cachedConvProjectsMap = nil
	convProjectsMu.Unlock()
}

func loadConversationProjectOverrides() map[string]ConversationProjectOverride {
	filePath := getConversationProjectsFilePath()
	fi, err := os.Stat(filePath)
	if err != nil {
		convProjectsMu.RLock()
		emptyCached := cachedConvProjectsPath == filePath && cachedConvProjectsMap == nil
		convProjectsMu.RUnlock()
		if !emptyCached {
			convProjectsMu.Lock()
			if cachedConvProjectsPath == filePath {
				cachedConvProjectsMap = nil
				cachedConvProjectsMTime = time.Time{}
				cachedConvProjectsSize = 0
			}
			convProjectsMu.Unlock()
		}
		return make(map[string]ConversationProjectOverride)
	}

	convProjectsMu.RLock()
	if cachedConvProjectsMap != nil &&
		cachedConvProjectsPath == filePath &&
		cachedConvProjectsMTime.Equal(fi.ModTime()) &&
		cachedConvProjectsSize == fi.Size() {
		cp := cloneConversationProjectOverrides(cachedConvProjectsMap)
		convProjectsMu.RUnlock()
		return cp
	}
	convProjectsMu.RUnlock()

	convProjectsMu.Lock()
	defer convProjectsMu.Unlock()

	data, err := os.ReadFile(filePath)
	if err != nil {
		return make(map[string]ConversationProjectOverride)
	}

	var store ConversationProjectsStore
	if err := json.Unmarshal(data, &store); err != nil {
		slog.Warn(fmt.Sprintf("[Projects] Warning: failed to parse conversation project overrides from %s", filePath), "err", err)
		return make(map[string]ConversationProjectOverride)
	}
	if store.Overrides == nil {
		store.Overrides = make(map[string]ConversationProjectOverride)
	}

	cachedConvProjectsPath = filePath
	cachedConvProjectsMTime = fi.ModTime()
	cachedConvProjectsSize = fi.Size()
	cachedConvProjectsMap = cloneConversationProjectOverrides(store.Overrides)
	return cloneConversationProjectOverrides(store.Overrides)
}

func getConversationProjectOverride(cascadeID string) (ConversationProjectOverride, bool) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return ConversationProjectOverride{}, false
	}
	all := loadConversationProjectOverrides()
	ov, ok := all[cid]
	return ov, ok
}

func saveConversationProjectOverride(cascadeID string, entry ConversationProjectOverride) error {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		return fmt.Errorf("invalid cascadeId")
	}

	convProjectsMu.Lock()
	defer convProjectsMu.Unlock()

	filePath := getConversationProjectsFilePath()
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create data directory: %w", err)
	}

	store := ConversationProjectsStore{
		Version:   1,
		Overrides: make(map[string]ConversationProjectOverride),
	}
	if data, err := os.ReadFile(filePath); err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &store)
		if store.Overrides == nil {
			store.Overrides = make(map[string]ConversationProjectOverride)
		}
	}

	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	entry.ProjectID = strings.TrimSpace(entry.ProjectID)
	entry.WorkspaceURI = strings.TrimSpace(entry.WorkspaceURI)
	entry.WorkspaceName = strings.TrimSpace(entry.WorkspaceName)
	if entry.UpdatedAt == "" {
		entry.UpdatedAt = nowStr
	}

	if _, exists := store.Overrides[cid]; !exists && len(store.Overrides) >= maxConversationProjectOverrides {
		// Evict the oldest entries to stay within the configured safety cap.
		type pair struct {
			id string
			ts string
		}
		all := make([]pair, 0, len(store.Overrides))
		for k, v := range store.Overrides {
			all = append(all, pair{id: k, ts: v.UpdatedAt})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].ts < all[j].ts })
		toDrop := len(store.Overrides) - maxConversationProjectOverrides + 1
		for i := 0; i < toDrop && i < len(all); i++ {
			delete(store.Overrides, all[i].id)
		}
	}

	store.Version = 1
	store.UpdatedAt = nowStr
	store.Overrides[cid] = entry

	if err := writeConversationProjectsStoreLocked(filePath, &store); err != nil {
		return err
	}
	return nil
}

func deleteConversationProjectOverride(cascadeID string) error {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil
	}

	convProjectsMu.Lock()
	defer convProjectsMu.Unlock()

	filePath := getConversationProjectsFilePath()
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var store ConversationProjectsStore
	if err := json.Unmarshal(data, &store); err != nil || store.Overrides == nil {
		return nil
	}
	if _, exists := store.Overrides[cid]; !exists {
		return nil
	}
	delete(store.Overrides, cid)
	store.Version = 1
	store.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return writeConversationProjectsStoreLocked(filePath, &store)
}

func writeConversationProjectsStoreLocked(filePath string, store *ConversationProjectsStore) error {
	buf, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode conversation projects: %w", err)
	}

	dir := filepath.Dir(filePath)
	tmp, err := os.CreateTemp(dir, "conversation_projects.*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp conversation projects file: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(buf); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write temp conversation projects file: %w", err)
	}
	if err := tmp.Chmod(0644); err != nil {
		// Best-effort permission normalization on Unix.
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to close temp conversation projects file: %w", err)
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to replace conversation projects file: %w", err)
	}

	if fi, statErr := os.Stat(filePath); statErr == nil {
		cachedConvProjectsPath = filePath
		cachedConvProjectsMTime = fi.ModTime()
		cachedConvProjectsSize = fi.Size()
		cachedConvProjectsMap = cloneConversationProjectOverrides(store.Overrides)
	} else {
		cachedConvProjectsMap = nil
	}
	return nil
}

// allSidecarProjectIDs returns all known sidecar/automation shadow project IDs from disk and ReadProjects cache.
func (p *Proxy) allSidecarProjectIDs() map[string]bool {
	ids := fetchSidecarProjectIDs()
	if ids == nil {
		ids = make(map[string]bool)
	}
	p.projectsCacheMu.RLock()
	cachedReadResp := p.lastReadProjectsResp
	p.projectsCacheMu.RUnlock()
	if len(cachedReadResp) > 0 {
		var readResp struct {
			Projects []geminiProjectConfigFile `json:"projects"`
		}
		if json.Unmarshal(cachedReadResp, &readResp) == nil {
			for _, prj := range readResp.Projects {
				if prj.Sidecar != nil && strings.TrimSpace(prj.Sidecar.SidecarID) != "" {
					if pid := strings.TrimSpace(prj.ID); pid != "" && pid != outsideOfProjectID {
						ids[pid] = true
					}
				}
			}
		}
	}
	return ids
}

func displayNameForProjectItem(prj ProjectItem, aliases map[string]string) string {
	if a := strings.TrimSpace(prj.Alias); a != "" {
		return a
	}
	if len(aliases) > 0 {
		if prj.Path != "" {
			if a, ok := aliases[normalizeWorkspaceKey(prj.Path)]; ok && a != "" {
				return a
			}
		}
		if prj.URI != "" {
			if a, ok := aliases[normalizeWorkspaceKey(prj.URI)]; ok && a != "" {
				return a
			}
		}
	}
	if n := strings.TrimSpace(prj.Name); n != "" {
		return n
	}
	if prj.URI != "" {
		if path := uriToPath(prj.URI); path != "" {
			base := filepath.Base(path)
			if base != "" && base != "/" && base != "." {
				return base
			}
		}
	}
	return ""
}

// resolveMoveTargetProject validates and resolves a requested move target into a canonical
// ConversationProjectOverride, excluding sidecar shadow projects.
func (p *Proxy) resolveMoveTargetProject(projectID, workspaceURI string) (ConversationProjectOverride, error) {
	rawPID := strings.TrimSpace(projectID)
	rawURI := strings.TrimSpace(workspaceURI)
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)

	// Explicit removal out of any project ("outside-of-project" or both empty).
	if rawPID == outsideOfProjectID || (rawPID == "" && rawURI == "") {
		return ConversationProjectOverride{
			ProjectID:     outsideOfProjectID,
			WorkspaceURI:  "",
			WorkspaceName: "",
			UpdatedAt:     nowStr,
		}, nil
	}

	sidecarIDs := p.allSidecarProjectIDs()
	if rawPID != "" && sidecarIDs[rawPID] {
		return ConversationProjectOverride{}, errMoveTargetIsSidecar
	}

	aliases := loadWorkspaceAliases()
	candidates := make([]ProjectItem, 0, 16)
	if prjs, err := p.GetProjects(); err == nil {
		candidates = append(candidates, prjs...)
	}
	candidates = append(candidates, fetchProjectsFromGeminiConfig()...)

	// Include cached ReadProjects entries as an additional fallback (e.g. projects without folders yet).
	p.projectsCacheMu.RLock()
	cachedReadResp := p.lastReadProjectsResp
	p.projectsCacheMu.RUnlock()
	if len(cachedReadResp) > 0 {
		var readResp struct {
			Projects []geminiProjectConfigFile `json:"projects"`
		}
		if json.Unmarshal(cachedReadResp, &readResp) == nil {
			for _, prj := range readResp.Projects {
				pid := strings.TrimSpace(prj.ID)
				if pid == "" || pid == outsideOfProjectID || sidecarIDs[pid] {
					continue
				}
				var uri string
				if prj.ProjectResources != nil {
					for _, r := range prj.ProjectResources.Resources {
						if r.FolderURI != "" {
							uri = normalizeURI(r.FolderURI)
							break
						}
						if r.GitFolder != nil && r.GitFolder.FolderURI != "" {
							uri = normalizeURI(r.GitFolder.FolderURI)
							break
						}
					}
				}
				candidates = append(candidates, ProjectItem{
					ID:   pid,
					Name: strings.TrimSpace(prj.Name),
					URI:  uri,
					Path: uriToPath(uri),
				})
			}
		}
	}

	// 1. Match by explicit projectId first.
	if rawPID != "" {
		for _, prj := range candidates {
			if strings.TrimSpace(prj.ID) == rawPID {
				if sidecarIDs[prj.ID] {
					return ConversationProjectOverride{}, errMoveTargetIsSidecar
				}
				normURI := normalizeURI(prj.URI)
				if normURI == "" && rawURI != "" {
					normURI = normalizeURI(rawURI)
				}
				return ConversationProjectOverride{
					ProjectID:     rawPID,
					WorkspaceURI:  normURI,
					WorkspaceName: displayNameForProjectItem(prj, aliases),
					UpdatedAt:     nowStr,
				}, nil
			}
		}
	}

	// 2. Match by workspaceUri (for folder-only projects without a projectId or reverse lookup).
	if rawURI != "" {
		targetNorm := normalizeURI(rawURI)
		targetPath := uriToPath(targetNorm)
		cleanTarget := ""
		if targetPath != "" {
			cleanTarget = filepath.Clean(targetPath)
		}
		for _, prj := range candidates {
			if prj.ID != "" && sidecarIDs[prj.ID] {
				continue
			}
			prjNorm := normalizeURI(prj.URI)
			prjClean := ""
			if prj.Path != "" {
				prjClean = filepath.Clean(prj.Path)
			} else if prjNorm != "" {
				if pth := uriToPath(prjNorm); pth != "" {
					prjClean = filepath.Clean(pth)
				}
			}
			matched := (targetNorm != "" && prjNorm == targetNorm) ||
				(cleanTarget != "" && prjClean != "" && cleanTarget == prjClean)
			if matched {
				resolvedPID := strings.TrimSpace(prj.ID)
				if resolvedPID == outsideOfProjectID {
					resolvedPID = ""
				}
				if rawPID != "" && resolvedPID == "" {
					resolvedPID = rawPID
				}
				finalURI := prjNorm
				if finalURI == "" {
					finalURI = targetNorm
				}
				return ConversationProjectOverride{
					ProjectID:     resolvedPID,
					WorkspaceURI:  finalURI,
					WorkspaceName: displayNameForProjectItem(prj, aliases),
					UpdatedAt:     nowStr,
				}, nil
			}
		}
	}

	return ConversationProjectOverride{}, errMoveTargetNotFound
}

// gatewayOnlySummaryFields are synthetic gateway fields injected for API clients that are NOT
// part of exa.jetski_cortex_pb.CascadeTrajectorySummary and must be stripped before JetboxWriteSummary.
var gatewayOnlySummaryFields = [...]string{
	"workspaceName",
	"currentBranch",
	"pullRequest",
	"needsInput",
	"hasError",
	"errorMessage",
	"hasRunningTasks",
	"runningTaskCount",
	"hasSwarm",
	"swarmTotalMembers",
	"swarmWorkingCount",
	"isScheduledTask",
	"isSideQuestion",
	"branchParentId",
	"branchParentTitle",
	"forkStepIndex",
}

func patchWorkspacesJSONArray(existing json.RawMessage, targetURI string) (json.RawMessage, bool) {
	normTarget := normalizeURI(targetURI)
	if len(existing) > 0 {
		var list []map[string]json.RawMessage
		if json.Unmarshal(existing, &list) == nil && len(list) > 0 {
			var firstURI string
			if rawURI, ok := list[0]["workspaceFolderAbsoluteUri"]; ok {
				_ = json.Unmarshal(rawURI, &firstURI)
			}
			if normalizeURI(firstURI) == normTarget && len(list) == 1 {
				return existing, false
			}
		}
	}
	encoded, err := json.Marshal([]map[string]string{
		{"workspaceFolderAbsoluteUri": targetURI},
	})
	if err != nil {
		return existing, false
	}
	return json.RawMessage(encoded), true
}

// patchRawSummaryForProject patches a raw CascadeTrajectorySummary JSON object in-place while
// preserving all unknown fields (avoiding upstream detectDroppedMetadataFields alerts).
// It returns the patched raw JSON, whether summary.cloud is true, and whether any project field changed.
func patchRawSummaryForProject(raw json.RawMessage, ov ConversationProjectOverride) ([]byte, bool, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false, false, fmt.Errorf("empty summary json")
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &root); err != nil {
		return nil, false, false, err
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}

	var isCloud bool
	if rawCloud, ok := root["cloud"]; ok {
		_ = json.Unmarshal(rawCloud, &isCloud)
	}

	var meta map[string]json.RawMessage
	if rawMeta, ok := root["trajectoryMetadata"]; ok && len(bytes.TrimSpace(rawMeta)) > 0 && !bytes.Equal(bytes.TrimSpace(rawMeta), []byte("null")) {
		if err := json.Unmarshal(rawMeta, &meta); err != nil {
			meta = make(map[string]json.RawMessage)
		}
	}
	if meta == nil {
		meta = make(map[string]json.RawMessage)
	}

	var curPID string
	if rawPID, ok := meta["projectId"]; ok {
		_ = json.Unmarshal(rawPID, &curPID)
	}
	var curURIs []string
	if rawURIs, ok := meta["workspaceUris"]; ok {
		_ = json.Unmarshal(rawURIs, &curURIs)
	}

	changed := false
	isOutside := ov.ProjectID == outsideOfProjectID

	if isOutside {
		if curPID != outsideOfProjectID {
			pidJSON, _ := json.Marshal(outsideOfProjectID)
			meta["projectId"] = json.RawMessage(pidJSON)
			changed = true
		}
		if _, had := meta["workspaceUris"]; had {
			delete(meta, "workspaceUris")
			changed = true
		}
		if _, had := meta["workspaces"]; had {
			delete(meta, "workspaces")
			changed = true
		}
		if _, had := root["workspaces"]; had {
			delete(root, "workspaces")
			changed = true
		}
	} else {
		if ov.ProjectID != "" && curPID != ov.ProjectID {
			pidJSON, _ := json.Marshal(ov.ProjectID)
			meta["projectId"] = json.RawMessage(pidJSON)
			changed = true
		}
		if ov.WorkspaceURI != "" {
			normTarget := normalizeURI(ov.WorkspaceURI)
			if len(curURIs) != 1 || normalizeURI(curURIs[0]) != normTarget {
				urisJSON, _ := json.Marshal([]string{ov.WorkspaceURI})
				meta["workspaceUris"] = json.RawMessage(urisJSON)
				changed = true
			}
			if newWS, wsChanged := patchWorkspacesJSONArray(root["workspaces"], ov.WorkspaceURI); wsChanged {
				root["workspaces"] = newWS
				changed = true
			}
			if _, hadMetaWS := meta["workspaces"]; hadMetaWS {
				if newMetaWS, mwsChanged := patchWorkspacesJSONArray(meta["workspaces"], ov.WorkspaceURI); mwsChanged {
					meta["workspaces"] = newMetaWS
					changed = true
				}
			}
		}
	}

	for _, synthetic := range gatewayOnlySummaryFields {
		delete(root, synthetic)
	}

	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return nil, isCloud, changed, err
	}
	root["trajectoryMetadata"] = json.RawMessage(metaBytes)

	out, err := json.Marshal(root)
	if err != nil {
		return nil, isCloud, changed, err
	}
	return out, isCloud, changed, nil
}

// applyProjectOverrideToSummaryMap applies a ConversationProjectOverride onto a decoded
// GetAllCascadeTrajectories summary map (used by /api/ and desktop list responses).
// Returns the effective workspace URIs after override so downstream PR/branch lookup uses the moved workspace.
func applyProjectOverrideToSummaryMap(
	s map[string]interface{},
	ov ConversationProjectOverride,
	resolveWorkspace func(projectID string, workspaceURIs []string, sourceMetadata map[string]interface{}) resolvedWorkspaceInfo,
) []string {
	if s == nil {
		return nil
	}
	meta, _ := s["trajectoryMetadata"].(map[string]interface{})
	if meta == nil {
		meta = make(map[string]interface{})
	}

	if ov.ProjectID == outsideOfProjectID {
		meta["projectId"] = outsideOfProjectID
		delete(meta, "workspaceUris")
		delete(meta, "workspaces")
		s["trajectoryMetadata"] = meta
		delete(s, "workspaces")
		delete(s, "workspaceName")
		delete(s, "workspaceUris")
		return nil
	}

	if ov.ProjectID != "" {
		meta["projectId"] = ov.ProjectID
	}
	var wsURIs []string
	if ov.WorkspaceURI != "" {
		wsURIs = []string{ov.WorkspaceURI}
		meta["workspaceUris"] = []interface{}{ov.WorkspaceURI}

		// Preserve existing workspace object metadata if it already points to the target URI.
		normTarget := normalizeURI(ov.WorkspaceURI)
		keepExisting := false
		if wss, ok := s["workspaces"].([]interface{}); ok && len(wss) == 1 {
			if wm, ok := wss[0].(map[string]interface{}); ok {
				if uri, _ := wm["workspaceFolderAbsoluteUri"].(string); normalizeURI(uri) == normTarget {
					keepExisting = true
				}
			}
		}
		if !keepExisting {
			s["workspaces"] = []interface{}{
				map[string]interface{}{
					"workspaceFolderAbsoluteUri": ov.WorkspaceURI,
				},
			}
		}
		if _, hasMetaWS := meta["workspaces"]; hasMetaWS {
			meta["workspaces"] = []interface{}{
				map[string]interface{}{
					"workspaceFolderAbsoluteUri": ov.WorkspaceURI,
				},
			}
		}
	}
	s["trajectoryMetadata"] = meta

	wsName := ""
	if resolveWorkspace != nil {
		wsName = resolveWorkspace(ov.ProjectID, wsURIs, nil).WorkspaceName
	}
	if wsName == "" {
		wsName = ov.WorkspaceName
	}
	if wsName != "" {
		s["workspaceName"] = wsName
	} else {
		delete(s, "workspaceName")
	}
	return wsURIs
}

// applyProjectOverridesToLocalSummaries returns a view of local SQLite fallback summaries
// with conversation_projects.json overrides applied without mutating the shared cache map.
func applyProjectOverridesToLocalSummaries(src map[string]map[string]interface{}) map[string]map[string]interface{} {
	if len(src) == 0 {
		return src
	}
	overrides := loadConversationProjectOverrides()
	if len(overrides) == 0 {
		return src
	}

	// Fast check: if none of the overridden IDs exist in src, avoid copying.
	hit := false
	for cid := range overrides {
		if _, ok := src[cid]; ok {
			hit = true
			break
		}
	}
	if !hit {
		return src
	}

	aliases := loadWorkspaceAliases()
	out := make(map[string]map[string]interface{}, len(src))
	for cid, entry := range src {
		ov, hasOv := overrides[cid]
		if !hasOv || entry == nil {
			out[cid] = entry
			continue
		}
		cp := make(map[string]interface{}, len(entry)+2)
		for k, v := range entry {
			cp[k] = v
		}
		var metaCopy map[string]interface{}
		if rawMeta, ok := entry["trajectoryMetadata"].(map[string]interface{}); ok && rawMeta != nil {
			metaCopy = make(map[string]interface{}, len(rawMeta)+2)
			for k, v := range rawMeta {
				metaCopy[k] = v
			}
		} else {
			metaCopy = make(map[string]interface{}, 2)
		}

		if ov.ProjectID == outsideOfProjectID {
			metaCopy["projectId"] = outsideOfProjectID
			delete(metaCopy, "workspaceUris")
			delete(metaCopy, "workspaces")
			cp["trajectoryMetadata"] = metaCopy
			cp["workspaceUris"] = []string{}
			delete(cp, "workspaces")
			delete(cp, "workspaceName")
		} else {
			if ov.ProjectID != "" {
				metaCopy["projectId"] = ov.ProjectID
			}
			if ov.WorkspaceURI != "" {
				metaCopy["workspaceUris"] = []interface{}{ov.WorkspaceURI}
				cp["workspaceUris"] = []string{ov.WorkspaceURI}
				cp["workspaces"] = []interface{}{
					map[string]interface{}{
						"workspaceFolderAbsoluteUri": ov.WorkspaceURI,
					},
				}
			}
			cp["trajectoryMetadata"] = metaCopy
			wsName := ov.WorkspaceName
			if len(aliases) > 0 && ov.WorkspaceURI != "" {
				if a, ok := aliases[normalizeWorkspaceKey(ov.WorkspaceURI)]; ok && a != "" {
					wsName = a
				} else if pth := uriToPath(ov.WorkspaceURI); pth != "" {
					if a, ok := aliases[normalizeWorkspaceKey(pth)]; ok && a != "" {
						wsName = a
					}
				}
			}
			if wsName != "" {
				cp["workspaceName"] = wsName
			}
		}
		out[cid] = cp
	}
	return out
}

func (p *Proxy) getRawSummaryForMove(ctx context.Context, cascadeID string) (json.RawMessage, error) {
	// 1. Try live summariesHub entries first (most up-to-date raw protojson from JetboxSubscribeToSummaries).
	p.summariesHub.mu.Lock()
	if p.summariesHub.entries != nil {
		if raw, ok := p.summariesHub.entries[cascadeID]; ok && len(raw) > 0 {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			p.summariesHub.mu.Unlock()
			return cp, nil
		}
	}
	p.summariesHub.mu.Unlock()

	// 2. Try shared allTrajectories snapshot cache.
	port, token := p.ActiveUpstream()
	p.allTrajectories.mu.Lock()
	if p.allTrajectories.port == port && p.allTrajectories.token == token {
		if p.allTrajectories.entries != nil {
			if raw, ok := p.allTrajectories.entries[cascadeID]; ok && len(raw) > 0 {
				cp := make(json.RawMessage, len(raw))
				copy(cp, raw)
				p.allTrajectories.mu.Unlock()
				return cp, nil
			}
		} else if len(p.allTrajectories.body) > 0 {
			bodyCopy := p.allTrajectories.body
			p.allTrajectories.mu.Unlock()
			entries, _ := parseAllTrajectoriesWithEntries(bodyCopy)
			if raw, ok := entries[cascadeID]; ok && len(raw) > 0 {
				cp := make(json.RawMessage, len(raw))
				copy(cp, raw)
				return cp, nil
			}
			goto fetchFresh
		}
	}
	p.allTrajectories.mu.Unlock()

fetchFresh:
	// 3. Fallback: fetch fresh GetAllCascadeTrajectories from upstream.
	if port <= 0 {
		return nil, fmt.Errorf("no active upstream")
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	body, err := p.fetchAllTrajectoriesRawMaxAge(fetchCtx, port, token, 0)
	if err != nil {
		return nil, err
	}
	entries, _ := parseAllTrajectoriesWithEntries(body)
	raw, ok := entries[cascadeID]
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("conversation %s not found in upstream summaries", shortCascadeID(cascadeID))
	}
	cp := make(json.RawMessage, len(raw))
	copy(cp, raw)
	return cp, nil
}

func (p *Proxy) syncSummaryProjectToUpstream(ctx context.Context, cascadeID string, patchedSummary []byte, isCloud bool, ov ConversationProjectOverride) error {
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return fmt.Errorf("no active upstream")
	}
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	payload := map[string]interface{}{
		"cascadeId": cascadeID,
		"summary":   json.RawMessage(patchedSummary),
	}
	respBody, status, err := p.callUpstreamRPC(callCtx, "JetboxWriteSummary", payload)
	if err != nil {
		return fmt.Errorf("JetboxWriteSummary transport error: %w", err)
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("JetboxWriteSummary returned status %d: %s", status, strings.TrimSpace(string(respBody)))
	}

	if isCloud {
		annPID := ov.ProjectID
		_, annStatus, annErr := p.callUpstreamRPC(callCtx, "UpdateConversationAnnotations", map[string]interface{}{
			"cascadeIds": []string{cascadeID},
			"annotations": map[string]interface{}{
				"projectId": annPID,
			},
			"mergeAnnotations": true,
		})
		if annErr != nil || annStatus >= 400 {
			slog.Warn(fmt.Sprintf("[Projects] Cloud UpdateConversationAnnotations sync failed for %s", shortCascadeID(cascadeID)),
				"status", annStatus, "err", annErr)
		}
	}
	return nil
}

// MoveConversationProject persists a conversation's project assignment in L1 (conversation_projects.json),
// syncs the patched raw summary upstream via JetboxWriteSummary (L2), invalidates gateway caches, and
// notifies /gateway/events subscribers.
func (p *Proxy) MoveConversationProject(
	ctx context.Context,
	cascadeID string,
	projectID string,
	workspaceURI string,
) (*MoveConversationProjectResponse, int, error) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		return nil, http.StatusBadRequest, fmt.Errorf("invalid cascadeId")
	}

	ov, err := p.resolveMoveTargetProject(projectID, workspaceURI)
	if err != nil {
		if errors.Is(err, errMoveTargetIsSidecar) {
			return nil, http.StatusBadRequest, err
		}
		if errors.Is(err, errMoveTargetNotFound) {
			return nil, http.StatusNotFound, err
		}
		return nil, http.StatusBadRequest, err
	}

	// L1: persist gateway-authoritative override atomically.
	if err := saveConversationProjectOverride(cid, ov); err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("failed to persist conversation project override: %w", err)
	}

	// Cancel any stale scheduled self-heal for this cascadeId since we have a new target.
	p.cancelProjectOverrideHeal(cid)

	// L2: patch raw summary (preserving unknown proto fields) and push via JetboxWriteSummary.
	upstreamSynced := false
	if port, _ := p.ActiveUpstream(); port > 0 {
		rawSummary, rawErr := p.getRawSummaryForMove(ctx, cid)
		if rawErr != nil {
			slog.Warn(fmt.Sprintf("[Projects] MoveConversationProject: unable to read raw summary for %s", shortCascadeID(cid)), "err", rawErr)
		} else {
			patched, isCloud, _, patchErr := patchRawSummaryForProject(rawSummary, ov)
			if patchErr != nil {
				slog.Warn(fmt.Sprintf("[Projects] MoveConversationProject: failed to patch summary for %s", shortCascadeID(cid)), "err", patchErr)
			} else if syncErr := p.syncSummaryProjectToUpstream(ctx, cid, patched, isCloud, ov); syncErr != nil {
				slog.Warn(fmt.Sprintf("[Projects] MoveConversationProject: upstream JetboxWriteSummary failed for %s", shortCascadeID(cid)), "err", syncErr)
			} else {
				upstreamSynced = true
				p.recordProjectHealSuccess(cid)
				// Immediately reflect patched summary in summariesHub so follow-up reads see it before echo arrives.
				p.summariesHub.mu.Lock()
				if p.summariesHub.entries != nil {
					cp := make(json.RawMessage, len(patched))
					copy(cp, patched)
					p.summariesHub.entries[cid] = cp
				}
				p.summariesHub.mu.Unlock()
			}
		}
	}

	p.invalidateAllTrajectories()
	p.invalidateProjectsCache()
	p.events.notifyChanged()

	return &MoveConversationProjectResponse{
		OK:             true,
		CascadeID:      cid,
		ProjectID:      ov.ProjectID,
		WorkspaceURI:   ov.WorkspaceURI,
		WorkspaceName:  ov.WorkspaceName,
		UpstreamSynced: upstreamSynced,
	}, http.StatusOK, nil
}

// HandleMoveConversationProject handles POST /gateway/conversations/move-project.
func (p *Proxy) HandleMoveConversationProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// CSRF / Origin validation (same contract as HandleCreateCascade).
	origin := r.Header.Get("Origin")
	if origin == "" {
		if ref := r.Header.Get("Referer"); ref != "" {
			if u, err := url.Parse(ref); err == nil && u.Scheme != "" && u.Host != "" {
				origin = fmt.Sprintf("%s://%s", u.Scheme, u.Host)
			}
		}
	}
	if origin != "" && !IsAllowedOrigin(origin, r.Host) {
		slog.Warn(fmt.Sprintf("[Proxy] Rejected MoveConversationProject from untrusted origin: %s (host: %s)", origin, r.Host))
		http.Error(w, "Forbidden: untrusted origin", http.StatusForbidden)
		return
	}

	var req MoveConversationProjectRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	pr, allowed := p.requireCascadeAccess(w, r, req.CascadeID)
	if !allowed {
		return
	}
	if pr != nil && !pr.IsAdmin() {
		ov, err := p.resolveMoveTargetProject(req.ProjectID, req.WorkspaceURI)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, errMoveTargetNotFound) {
				status = http.StatusNotFound
			}
			writeJSONError(w, err.Error(), status)
			return
		}
		var targetURIs []string
		if ov.WorkspaceURI != "" {
			targetURIs = []string{ov.WorkspaceURI}
		}
		if !canPrincipalAccessCascadeMeta(pr, auth.LocalNodeID, ov.ProjectID, targetURIs) {
			writePolicyForbidden(w, "project_forbidden", "当前账号无权将会话移入目标项目")
			return
		}
	}

	res, status, err := p.MoveConversationProject(r.Context(), req.CascadeID, req.ProjectID, req.WorkspaceURI)
	if err != nil {
		writeJSONError(w, err.Error(), status)
		return
	}

	writeJSONStatus(w, http.StatusOK, res)
}

// ---------------------------------------------------------------------------
// L3 Drift Detection & Debounced/Backed-Off Self-Heal for JetboxSubscribeToSummaries
// ---------------------------------------------------------------------------

func (p *Proxy) cancelProjectOverrideHeal(cascadeID string) {
	h := &p.projectHeal
	h.mu.Lock()
	if h.entries != nil {
		if e, ok := h.entries[cascadeID]; ok && e != nil {
			if e.timer != nil {
				e.timer.Stop()
				e.timer = nil
			}
			delete(h.entries, cascadeID)
		}
	}
	h.mu.Unlock()
}

func (p *Proxy) recordProjectHealSuccess(cascadeID string) {
	h := &p.projectHeal
	h.mu.Lock()
	if h.entries == nil {
		h.entries = make(map[string]*projectHealEntry)
	}
	e, ok := h.entries[cascadeID]
	if !ok {
		e = &projectHealEntry{}
		h.entries[cascadeID] = e
	}
	e.lastSuccessAt = time.Now()
	e.failures = 0
	h.mu.Unlock()
}

// scheduleProjectOverrideHeal debounces and rate-limits asynchronous JetboxWriteSummary
// self-heal writes when upstream reconcileSummaries / message sends revert a moved conversation's projectId.
func (p *Proxy) scheduleProjectOverrideHeal(cascadeID string, patchedRaw json.RawMessage, isCloud bool) {
	if cascadeID == "" || len(patchedRaw) == 0 {
		return
	}
	cp := make(json.RawMessage, len(patchedRaw))
	copy(cp, patchedRaw)

	h := &p.projectHeal
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entries == nil {
		h.entries = make(map[string]*projectHealEntry)
	}
	e, ok := h.entries[cascadeID]
	if !ok {
		e = &projectHealEntry{}
		h.entries[cascadeID] = e
	}
	e.pendingRaw = cp
	e.pendingIsCloud = isCloud

	delay := projectHealDebounce
	now := time.Now()
	if !e.lastSuccessAt.IsZero() {
		if rem := projectHealCooldown - now.Sub(e.lastSuccessAt); rem > delay {
			delay = rem
		}
	}
	if e.failures > 0 {
		backoff := projectHealCooldown
		for i := 1; i < e.failures && backoff < projectHealMaxBackoff; i++ {
			backoff *= 2
		}
		if backoff > projectHealMaxBackoff {
			backoff = projectHealMaxBackoff
		}
		if !e.lastAttemptAt.IsZero() {
			if rem := backoff - now.Sub(e.lastAttemptAt); rem > delay {
				delay = rem
			}
		} else if backoff > delay {
			delay = backoff
		}
	}

	if e.timer != nil {
		e.timer.Stop()
	}
	e.timer = time.AfterFunc(delay, func() {
		p.runProjectOverrideHeal(cascadeID)
	})
}

func (p *Proxy) runProjectOverrideHeal(cascadeID string) {
	ov, hasOv := getConversationProjectOverride(cascadeID)
	if !hasOv {
		p.cancelProjectOverrideHeal(cascadeID)
		return
	}

	h := &p.projectHeal
	h.mu.Lock()
	e := h.entries[cascadeID]
	if e == nil || e.inFlight || len(e.pendingRaw) == 0 {
		h.mu.Unlock()
		return
	}
	e.inFlight = true
	e.timer = nil
	e.lastAttemptAt = time.Now()
	raw := e.pendingRaw
	e.pendingRaw = nil
	h.mu.Unlock()

	// Re-patch against the latest override right before sending to guarantee consistency.
	patched, isCloud, _, err := patchRawSummaryForProject(raw, ov)
	if err == nil {
		err = p.syncSummaryProjectToUpstream(context.Background(), cascadeID, patched, isCloud, ov)
	}

	h.mu.Lock()
	cur := h.entries[cascadeID]
	if cur != nil {
		cur.inFlight = false
		if err != nil {
			cur.failures++
			slog.Warn(fmt.Sprintf("[Projects] Self-heal JetboxWriteSummary failed for %s (attempt=%d)", shortCascadeID(cascadeID), cur.failures), "err", err)
		} else {
			cur.failures = 0
			cur.lastSuccessAt = time.Now()
		}
		// If newer deltas arrived while we were in-flight, schedule a follow-up heal.
		if len(cur.pendingRaw) > 0 && cur.timer == nil {
			nextRaw := cur.pendingRaw
			nextCloud := cur.pendingIsCloud
			h.mu.Unlock()
			p.scheduleProjectOverrideHeal(cascadeID, nextRaw, nextCloud)
			return
		}
	}
	h.mu.Unlock()
}
