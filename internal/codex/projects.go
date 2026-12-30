package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// NativeProject mirrors a user-configured project in native ChatGPT / Codex Desktop
// (`~/.codex/.codex-global-state.sqlite` global `local-projects` / `project-order`).
type NativeProject struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	RootPaths   []string `json:"rootPaths,omitempty"`
	Exists      bool     `json:"exists"`
	Position    int      `json:"position"`
	CreatedAtMs int64    `json:"createdAtMs,omitempty"`
	UpdatedAtMs int64    `json:"updatedAtMs,omitempty"`
}

// NativeProjectsSnapshot is the gateway projection of native Codex projects and thread assignments.
type NativeProjectsSnapshot struct {
	HasNativeProjects    bool              `json:"hasNativeProjects"`
	Projects             []NativeProject   `json:"projects"`
	ThreadProjectMap     map[string]string `json:"threadProjectMap,omitempty"`
	ProjectlessThreadIDs []string          `json:"projectlessThreadIds,omitempty"`

	// Internal lookup maps for fast thread list enrichment (not serialized).
	threadToProject map[string]NativeProject
	rootToProject   map[string]NativeProject
	projectlessSet  map[string]bool
}

type nativeProjectsCacheEntry struct {
	codexHome  string
	sqliteMtim int64
	sqliteSize int64
	walMtim    int64
	walSize    int64
	jsonMtim   int64
	jsonSize   int64
	state5Mtim int64
	state5Size int64
	loadedAt   time.Time
	snap       *NativeProjectsSnapshot
}

var (
	nativeProjectsCacheMu    sync.Mutex
	nativeProjectsCache      = map[string]*nativeProjectsCacheEntry{}
	nativeProjectsWriteMu    sync.Mutex
	nativeProjectsGeneration uint64
)

func invalidateNativeProjectsCache(codexHome string) {
	home := strings.TrimSpace(codexHome)
	nativeProjectsCacheMu.Lock()
	nativeProjectsGeneration++
	if home == "" {
		nativeProjectsCache = map[string]*nativeProjectsCacheEntry{}
	} else {
		delete(nativeProjectsCache, home)
	}
	nativeProjectsCacheMu.Unlock()
}

const nativeProjectsCacheTTL = 3 * time.Second

func normalizeCodexProjectPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	cleaned := filepath.Clean(s)
	if cleaned == "." {
		return ""
	}
	return cleaned
}

func statFileSig(path string) (int64, int64) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, 0
	}
	return info.ModTime().UnixNano(), info.Size()
}

// ReadNativeProjectsSnapshot reads native ChatGPT / Codex Desktop projects from `codexHome`.
// It returns HasNativeProjects=false when no native project store is present (e.g. pure CLI/test).
func ReadNativeProjectsSnapshot(ctx context.Context, codexHome string) *NativeProjectsSnapshot {
	home := strings.TrimSpace(codexHome)
	if home == "" {
		return &NativeProjectsSnapshot{Projects: []NativeProject{}}
	}
	globalSQLite := filepath.Join(home, ".codex-global-state.sqlite")
	globalJSON := filepath.Join(home, ".codex-global-state.json")
	state5SQLite := filepath.Join(home, "state_5.sqlite")

	sqM, sqS := statFileSig(globalSQLite)
	walM, walS := statFileSig(globalSQLite + "-wal")
	jsM, jsS := statFileSig(globalJSON)
	s5M, s5S := statFileSig(state5SQLite)
	if sqM == 0 && jsM == 0 && s5M == 0 {
		return &NativeProjectsSnapshot{Projects: []NativeProject{}}
	}

	nativeProjectsCacheMu.Lock()
	generation := nativeProjectsGeneration
	if ent, ok := nativeProjectsCache[home]; ok &&
		ent.sqliteMtim == sqM && ent.sqliteSize == sqS &&
		ent.walMtim == walM && ent.walSize == walS &&
		ent.jsonMtim == jsM && ent.jsonSize == jsS &&
		ent.state5Mtim == s5M && ent.state5Size == s5S &&
		time.Since(ent.loadedAt) < nativeProjectsCacheTTL &&
		ent.snap != nil {
		snap := ent.snap
		nativeProjectsCacheMu.Unlock()
		return snap
	}
	nativeProjectsCacheMu.Unlock()

	snap := loadNativeProjectsSnapshotUncached(ctx, globalSQLite, globalJSON, state5SQLite)

	nativeProjectsCacheMu.Lock()
	// A cancelled query may have selected the legacy fallback. A concurrent
	// write may also have invalidated the snapshot while sqlite3 was running.
	if generation != nativeProjectsGeneration || (ctx != nil && ctx.Err() != nil) {
		nativeProjectsCacheMu.Unlock()
		return snap
	}
	nativeProjectsCache[home] = &nativeProjectsCacheEntry{
		codexHome:  home,
		sqliteMtim: sqM,
		sqliteSize: sqS,
		walMtim:    walM,
		walSize:    walS,
		jsonMtim:   jsM,
		jsonSize:   jsS,
		state5Mtim: s5M,
		state5Size: s5S,
		loadedAt:   time.Now(),
		snap:       snap,
	}
	nativeProjectsCacheMu.Unlock()
	return snap
}

type rawGlobalLocalProject struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	RootPaths   []string `json:"rootPaths"`
	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt"`
	CreatedAtMs int64    `json:"createdAtMs"`
	UpdatedAtMs int64    `json:"updatedAtMs"`
}

type rawThreadProjectAssignment struct {
	ProjectKind string `json:"projectKind"`
	ProjectID   string `json:"projectId"`
}

func loadNativeProjectsSnapshotUncached(ctx context.Context, globalSQLite, globalJSON, state5SQLite string) *NativeProjectsSnapshot {
	// 1. Primary source: ~/.codex/.codex-global-state.sqlite (ChatGPT / Codex Desktop current store)
	if canUseCodexSQLite(globalSQLite) {
		if snap := loadFromGlobalStateSQLite(ctx, globalSQLite); snap != nil && snap.HasNativeProjects {
			return snap
		}
	}
	// 2. Legacy fallback: ~/.codex/.codex-global-state.json
	if raw, err := os.ReadFile(globalJSON); err == nil && len(raw) > 0 {
		if snap := loadFromGlobalStateJSON(raw); snap != nil && snap.HasNativeProjects {
			return snap
		}
	}
	// 3. Secondary fallback: ~/.codex/state_5.sqlite (projects + project_roots)
	if canUseCodexSQLite(state5SQLite) {
		if snap := loadFromState5SQLite(ctx, state5SQLite); snap != nil && snap.HasNativeProjects {
			return snap
		}
	}
	return &NativeProjectsSnapshot{Projects: []NativeProject{}}
}

func loadFromGlobalStateSQLite(ctx context.Context, dbPath string) *NativeProjectsSnapshot {
	stmt := `SELECT key, value FROM settings WHERE scope = 'global' AND key IN ('local-projects', 'project-order', 'thread-project-assignments', 'projectless-thread-ids');`
	out, err := runSQLiteQuery(ctx, dbPath, stmt, true)
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil
	}
	var rows []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil
	}
	kv := make(map[string]json.RawMessage, len(rows))
	for _, r := range rows {
		val := strings.TrimSpace(r.Value)
		if val == "" {
			continue
		}
		kv[r.Key] = json.RawMessage(val)
	}
	return parseGlobalStateKV(kv)
}

func loadFromGlobalStateJSON(raw []byte) *NativeProjectsSnapshot {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil
	}
	return parseGlobalStateKV(top)
}

func parseGlobalStateKV(kv map[string]json.RawMessage) *NativeProjectsSnapshot {
	rawLP, ok := kv["local-projects"]
	if !ok || len(rawLP) == 0 {
		return nil
	}
	var lpMap map[string]rawGlobalLocalProject
	if err := json.Unmarshal(rawLP, &lpMap); err != nil || lpMap == nil {
		return nil
	}

	var order []string
	if rawOrder, ok := kv["project-order"]; ok && len(rawOrder) > 0 {
		_ = json.Unmarshal(rawOrder, &order)
	}
	orderIdx := make(map[string]int, len(order))
	for i, pid := range order {
		if pid != "" {
			orderIdx[pid] = i
		}
	}

	projects := make([]NativeProject, 0, len(lpMap))
	projByID := make(map[string]NativeProject, len(lpMap))
	rootToProj := make(map[string]NativeProject, len(lpMap))

	for mapKey, rp := range lpMap {
		pid := strings.TrimSpace(rp.ID)
		if pid == "" {
			pid = strings.TrimSpace(mapKey)
		}
		roots := make([]string, 0, len(rp.RootPaths))
		for _, r := range rp.RootPaths {
			if norm := normalizeCodexProjectPath(r); norm != "" {
				roots = append(roots, norm)
			}
		}
		if len(roots) == 0 {
			continue
		}
		primaryPath := roots[0]
		name := strings.TrimSpace(rp.Name)
		if name == "" {
			name = filepath.Base(primaryPath)
		}
		pos := len(order) + 1000
		if idx, found := orderIdx[pid]; found {
			pos = idx
		}
		_, statErr := os.Stat(primaryPath)
		createdMs := rp.CreatedAtMs
		if createdMs == 0 {
			createdMs = rp.CreatedAt
		}
		updatedMs := rp.UpdatedAtMs
		if updatedMs == 0 {
			updatedMs = rp.UpdatedAt
		}
		np := NativeProject{
			ID:          pid,
			Name:        name,
			Path:        primaryPath,
			RootPaths:   roots,
			Exists:      statErr == nil,
			Position:    pos,
			CreatedAtMs: createdMs,
			UpdatedAtMs: updatedMs,
		}
		projects = append(projects, np)
	}

	// An explicitly empty store is authoritative, even if an older JSON backup or
	// state_5 database still lists projects that Desktop has already removed.
	if len(projects) == 0 && len(lpMap) != 0 {
		return nil
	}

	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].Position != projects[j].Position {
			return projects[i].Position < projects[j].Position
		}
		a, b := strings.ToLower(projects[i].Name), strings.ToLower(projects[j].Name)
		if a != b {
			return a < b
		}
		return projects[i].ID < projects[j].ID
	})
	for i := range projects {
		projects[i].Position = i
		np := projects[i]
		projByID[np.ID] = np
		for _, r := range np.RootPaths {
			if _, exists := rootToProj[r]; !exists {
				rootToProj[r] = np
			}
		}
	}

	threadProjectMap := map[string]string{}
	threadToProject := map[string]NativeProject{}
	if rawAssign, ok := kv["thread-project-assignments"]; ok && len(rawAssign) > 0 {
		var assignMap map[string]rawThreadProjectAssignment
		if json.Unmarshal(rawAssign, &assignMap) == nil {
			for rawTid, a := range assignMap {
				tid := RawThreadID(rawTid)
				pid := strings.TrimSpace(a.ProjectID)
				if tid == "" || pid == "" {
					continue
				}
				if proj, exists := projByID[pid]; exists {
					threadProjectMap[tid] = proj.Path
					threadToProject[tid] = proj
				}
			}
		}
	}

	projectlessSet := map[string]bool{}
	var projectlessIDs []string
	if rawPL, ok := kv["projectless-thread-ids"]; ok && len(rawPL) > 0 {
		var ids []string
		if json.Unmarshal(rawPL, &ids) == nil {
			for _, rawTid := range ids {
				tid := RawThreadID(rawTid)
				if tid != "" && !projectlessSet[tid] {
					projectlessSet[tid] = true
					projectlessIDs = append(projectlessIDs, tid)
				}
			}
		}
	}

	return &NativeProjectsSnapshot{
		HasNativeProjects:    true,
		Projects:             projects,
		ThreadProjectMap:     threadProjectMap,
		ProjectlessThreadIDs: projectlessIDs,
		threadToProject:      threadToProject,
		rootToProject:        rootToProj,
		projectlessSet:       projectlessSet,
	}
}

func loadFromState5SQLite(ctx context.Context, dbPath string) *NativeProjectsSnapshot {
	stmt := `SELECT p.id, p.name, p.position, p.created_at_ms, p.updated_at_ms, r.path FROM projects p INNER JOIN project_roots r ON r.project_id = p.id ORDER BY p.position ASC, r.position ASC;`
	out, err := runSQLiteQuery(ctx, dbPath, stmt, true)
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil
	}
	var rows []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Position    int    `json:"position"`
		CreatedAtMs int64  `json:"created_at_ms"`
		UpdatedAtMs int64  `json:"updated_at_ms"`
		Path        string `json:"path"`
	}
	if err := json.Unmarshal(out, &rows); err != nil || len(rows) == 0 {
		return nil
	}

	byID := map[string]*NativeProject{}
	orderedIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		pid := strings.TrimSpace(r.ID)
		norm := normalizeCodexProjectPath(r.Path)
		if pid == "" || norm == "" {
			continue
		}
		np, exists := byID[pid]
		if !exists {
			name := strings.TrimSpace(r.Name)
			if name == "" {
				name = filepath.Base(norm)
			}
			_, statErr := os.Stat(norm)
			np = &NativeProject{
				ID:          pid,
				Name:        name,
				Path:        norm,
				RootPaths:   []string{norm},
				Exists:      statErr == nil,
				Position:    r.Position,
				CreatedAtMs: r.CreatedAtMs,
				UpdatedAtMs: r.UpdatedAtMs,
			}
			byID[pid] = np
			orderedIDs = append(orderedIDs, pid)
		} else {
			np.RootPaths = append(np.RootPaths, norm)
		}
	}
	if len(orderedIDs) == 0 {
		return nil
	}

	projects := make([]NativeProject, 0, len(orderedIDs))
	rootToProj := make(map[string]NativeProject, len(orderedIDs))
	for idx, pid := range orderedIDs {
		np := *byID[pid]
		np.Position = idx
		projects = append(projects, np)
		for _, rp := range np.RootPaths {
			if _, ok := rootToProj[rp]; !ok {
				rootToProj[rp] = np
			}
		}
	}

	return &NativeProjectsSnapshot{
		HasNativeProjects: true,
		Projects:          projects,
		rootToProject:     rootToProj,
	}
}

// ApplyNativeProjectOverlay stamps native Codex project ownership onto thread list entries.
func ApplyNativeProjectOverlay(threads []ThreadDetail, snap *NativeProjectsSnapshot) {
	if snap == nil || !snap.HasNativeProjects || len(threads) == 0 {
		return
	}
	for i := range threads {
		td := &threads[i]
		tid := RawThreadID(td.ID)
		if tid != "" && snap.projectlessSet[tid] {
			td.ProjectID = ""
			td.ProjectPath = ""
			td.ProjectName = ""
			td.Projectless = true
			continue
		}
		if tid != "" {
			if proj, ok := snap.threadToProject[tid]; ok {
				td.ProjectID = proj.ID
				td.ProjectPath = proj.Path
				td.ProjectName = proj.Name
				td.Projectless = false
				continue
			}
		}
		normCwd := normalizeCodexProjectPath(td.Cwd)
		if normCwd != "" {
			if proj, ok := snap.rootToProject[normCwd]; ok {
				td.ProjectID = proj.ID
				td.ProjectPath = proj.Path
				td.ProjectName = proj.Name
				td.Projectless = false
				continue
			}
		}
		td.ProjectID = ""
		td.ProjectPath = ""
		td.ProjectName = ""
		td.Projectless = true
	}
}

// ListNativeProjects returns the native Codex project list and thread assignment mappings.
func (s *Service) ListNativeProjects(ctx context.Context) *NativeProjectsSnapshot {
	if s == nil {
		return &NativeProjectsSnapshot{Projects: []NativeProject{}}
	}
	return ReadNativeProjectsSnapshot(ctx, s.codexHome())
}

// NativeProjectMutationResult represents the result of creating, updating, or deleting a native Codex project.
type NativeProjectMutationResult struct {
	OK            bool                    `json:"ok"`
	AlreadyExists bool                    `json:"alreadyExists,omitempty"`
	Project       *NativeProject          `json:"project,omitempty"`
	Snapshot      *NativeProjectsSnapshot `json:"snapshot,omitempty"`
}

func expandAndCleanCodexProjectPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, `"'`)
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("项目路径不能为空")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", errors.New("无法解析主目录 ~")
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("无效的项目路径: %w", err)
	}
	cleaned := filepath.Clean(abs)
	if filepath.Dir(cleaned) == cleaned || cleaned == "" {
		return "", errors.New("不能将根目录添加为项目")
	}
	return cleaned, nil
}

func normalizeCodexRootPaths(rawPaths []string, allowMissingSet map[string]bool) ([]string, error) {
	seen := make(map[string]bool, len(rawPaths))
	out := make([]string, 0, len(rawPaths))
	for _, raw := range rawPaths {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		cleaned, err := expandAndCleanCodexProjectPath(raw)
		if err != nil {
			return nil, err
		}
		if seen[cleaned] {
			continue
		}
		if !allowMissingSet[cleaned] {
			fi, statErr := os.Stat(cleaned)
			if statErr != nil {
				return nil, fmt.Errorf("目录不存在: %s", cleaned)
			}
			if !fi.IsDir() {
				return nil, fmt.Errorf("路径不是目录: %s", cleaned)
			}
		}
		seen[cleaned] = true
		out = append(out, cleaned)
	}
	if len(out) == 0 {
		return nil, errors.New("至少需要保留一个有效的源文件夹")
	}
	return out, nil
}

func newCodexUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type globalStateStore struct {
	isSQLite       bool
	sqlitePath     string
	jsonPath       string
	topJSON        map[string]json.RawMessage
	localProjs     map[string]rawGlobalLocalProject
	order          []string
	assigns        map[string]rawThreadProjectAssignment
	originalJSON   []byte
	projectRows    map[string]json.RawMessage
	assignmentRows map[string]json.RawMessage
}

func loadGlobalStateStoreForWrite(ctx context.Context, codexHome string) (*globalStateStore, error) {
	home := strings.TrimSpace(codexHome)
	if home == "" {
		return nil, errors.New("Codex 配置目录未初始化")
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, fmt.Errorf("无法创建 Codex 配置目录: %w", err)
	}
	globalSQLite := filepath.Join(home, ".codex-global-state.sqlite")
	globalJSON := filepath.Join(home, ".codex-global-state.json")

	st := &globalStateStore{
		sqlitePath: globalSQLite,
		jsonPath:   globalJSON,
		topJSON:    map[string]json.RawMessage{},
		localProjs: map[string]rawGlobalLocalProject{},
		order:      []string{},
		assigns:    map[string]rawThreadProjectAssignment{},
	}

	if _, err := os.Stat(globalSQLite); err == nil {
		// Never split writes between an existing Desktop database and a fallback
		// JSON file when the SQLite CLI is temporarily unavailable.
		if !canUseCodexSQLite(globalSQLite) {
			return nil, errors.New("无法打开原生项目库，请检查 sqlite3")
		}
		st.isSQLite = true
		stmt := `SELECT key, value FROM settings WHERE scope = 'global' AND key IN ('local-projects', 'project-order', 'thread-project-assignments');`
		out, err := runSQLiteQuery(ctx, globalSQLite, stmt, true)
		if err != nil {
			return nil, fmt.Errorf("读取原生项目库失败: %w", err)
		}
		if len(bytes.TrimSpace(out)) > 0 {
			var rows []struct{ Key, Value string }
			if err := json.Unmarshal(out, &rows); err != nil {
				return nil, fmt.Errorf("解析原生项目库失败: %w", err)
			}
			for _, row := range rows {
				st.topJSON[row.Key] = json.RawMessage(row.Value)
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	} else if raw, err := os.ReadFile(globalJSON); err == nil {
		if json.Unmarshal(raw, &st.topJSON) != nil || st.topJSON == nil {
			return nil, errors.New("无法解析 Codex 全局配置，已取消写入")
		}
		st.originalJSON = raw
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	// Keep each original record alongside the typed projection. Newer Desktop
	// versions can add fields beyond the ones this gateway knows how to edit.
	st.projectRows = map[string]json.RawMessage{}
	if raw, ok := st.topJSON["local-projects"]; ok {
		if json.Unmarshal(raw, &st.localProjs) != nil || st.localProjs == nil || json.Unmarshal(raw, &st.projectRows) != nil {
			return nil, errors.New("无法解析原生项目列表，已取消写入")
		}
	}
	if raw, ok := st.topJSON["project-order"]; ok {
		if json.Unmarshal(raw, &st.order) != nil || st.order == nil {
			return nil, errors.New("无法解析原生项目顺序，已取消写入")
		}
	}
	if raw, ok := st.topJSON["thread-project-assignments"]; ok {
		if json.Unmarshal(raw, &st.assigns) != nil || st.assigns == nil || json.Unmarshal(raw, &st.assignmentRows) != nil {
			return nil, errors.New("无法解析原生项目会话归属，已取消写入")
		}
	}
	return st, nil
}

var errProjectStoreChanged = errors.New("原生项目已在其他窗口修改，请刷新后重试")

func saveGlobalStateStore(ctx context.Context, st *globalStateStore, writeAssigns bool) error {
	updates := make(map[string]json.RawMessage)
	var err error
	if updates["local-projects"], err = json.Marshal(st.projectRows); err != nil {
		return err
	}
	if updates["project-order"], err = json.Marshal(st.order); err != nil {
		return err
	}
	if writeAssigns {
		if updates["thread-project-assignments"], err = json.Marshal(st.assignmentRows); err != nil {
			return err
		}
	}

	if st.isSQLite {
		// Desktop also writes these rows. Check the original values after taking
		// SQLite's write lock. A failed CHECK makes sqlite3 -bail abort the transaction.
		var sb strings.Builder
		sb.WriteString("PRAGMA busy_timeout=5000;\nBEGIN IMMEDIATE;\n")
		sb.WriteString("CREATE TEMP TABLE guard (ok INTEGER CONSTRAINT project_state_changed CHECK (ok = 1));\n")
		for _, key := range []string{"local-projects", "project-order", "thread-project-assignments"} {
			where := "scope='global' AND key=" + sqlQuote(key)
			if orig, exists := st.topJSON[key]; exists {
				fmt.Fprintf(&sb, "INSERT INTO guard SELECT EXISTS(SELECT 1 FROM settings WHERE %s AND value=%s);\n", where, sqlQuote(string(orig)))
			} else {
				fmt.Fprintf(&sb, "INSERT INTO guard SELECT NOT EXISTS(SELECT 1 FROM settings WHERE %s);\n", where)
			}
		}
		for key, val := range updates {
			if _, exists := st.topJSON[key]; exists {
				fmt.Fprintf(&sb, "UPDATE settings SET value=%s WHERE scope='global' AND key=%s;\n", sqlQuote(string(val)), sqlQuote(key))
			} else {
				fmt.Fprintf(&sb, "INSERT INTO settings(scope,key,value) VALUES('global',%s,%s);\n", sqlQuote(key), sqlQuote(string(val)))
			}
		}
		sb.WriteString("COMMIT;\n")
		if _, err := runSQLiteQuery(ctx, st.sqlitePath, sb.String(), false); err != nil {
			if strings.Contains(err.Error(), "project_state_changed") {
				return errProjectStoreChanged
			}
			return fmt.Errorf("写入原生项目库失败: %w", err)
		}
		return nil
	}

	for key, val := range updates {
		st.topJSON[key] = val
	}
	raw, err := json.MarshalIndent(st.topJSON, "", "  ")
	if err != nil {
		return err
	}
	now, err := os.ReadFile(st.jsonPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !bytes.Equal(now, st.originalJSON) || (err == nil && st.originalJSON == nil) {
		return errProjectStoreChanged
	}
	return atomicWriteRegularFile(st.jsonPath, append(raw, '\n'), 0600)
}

// setProject updates just the edited fields. In particular keep native timestamps
// in their original units/keys and do not re-encode any other project's metadata.
func (st *globalStateStore) setProject(key string, project rawGlobalLocalProject) error {
	raw, err := json.Marshal(project)
	if err != nil {
		return err
	}
	if existing, ok := st.projectRows[key]; ok {
		var fields, changes map[string]json.RawMessage
		if json.Unmarshal(existing, &fields) != nil || fields == nil || json.Unmarshal(raw, &changes) != nil {
			return errors.New("无法解析原生项目，已取消写入")
		}
		fields["name"], fields["rootPaths"] = changes["name"], changes["rootPaths"]
		_, ms := fields["updatedAtMs"]
		if ms {
			fields["updatedAtMs"] = changes["updatedAt"]
		}
		if _, original := fields["updatedAt"]; original || !ms {
			fields["updatedAt"] = changes["updatedAt"]
		}
		raw, err = json.Marshal(fields)
		if err != nil {
			return err
		}
	}
	st.projectRows[key] = raw
	st.localProjs[key] = project
	return nil
}

func findNativeProjectKey(localProjs map[string]rawGlobalLocalProject, id, path string) string {
	wantID := strings.TrimSpace(id)
	if wantID != "" {
		if _, ok := localProjs[wantID]; ok {
			return wantID
		}
		for k, v := range localProjs {
			if strings.TrimSpace(v.ID) == wantID {
				return k
			}
		}
		// Paths can be reused by a replacement project after the editor opened.
		return ""
	}
	normPath := normalizeCodexProjectPath(path)
	if normPath != "" {
		for k, v := range localProjs {
			for _, rp := range v.RootPaths {
				if normalizeCodexProjectPath(rp) == normPath {
					return k
				}
			}
		}
	}
	return ""
}

// CreateNativeProject persists a new project into native Codex Desktop global state.
func CreateNativeProject(ctx context.Context, codexHome, name string, rootPaths []string) (*NativeProjectMutationResult, error) {
	nativeProjectsWriteMu.Lock()
	defer nativeProjectsWriteMu.Unlock()

	roots, err := normalizeCodexRootPaths(rootPaths, nil)
	if err != nil {
		return nil, err
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = filepath.Base(roots[0])
	}
	if cleanName == "" || cleanName == "/" || cleanName == "." {
		return nil, errors.New("项目名称无效")
	}

	st, err := loadGlobalStateStoreForWrite(ctx, codexHome)
	if err != nil {
		return nil, err
	}

	if existingKey := findNativeProjectKey(st.localProjs, "", roots[0]); existingKey != "" {
		existing := st.localProjs[existingKey]
		pid := strings.TrimSpace(existing.ID)
		if pid == "" {
			pid = existingKey
		}
		snap := ReadNativeProjectsSnapshot(ctx, codexHome)
		var found *NativeProject
		for i := range snap.Projects {
			if snap.Projects[i].ID == pid {
				p := snap.Projects[i]
				found = &p
				break
			}
		}
		return &NativeProjectMutationResult{
			OK:            true,
			AlreadyExists: true,
			Project:       found,
			Snapshot:      snap,
		}, nil
	}

	nowMs := time.Now().UnixMilli()
	pid := newCodexUUIDv4()
	if err := st.setProject(pid, rawGlobalLocalProject{
		ID:        pid,
		Name:      cleanName,
		RootPaths: roots,
		CreatedAt: nowMs,
		UpdatedAt: nowMs,
	}); err != nil {
		return nil, err
	}
	// Prepend newly created project to top of project-order so it is immediately visible.
	nextOrder := make([]string, 0, len(st.order)+1)
	nextOrder = append(nextOrder, pid)
	for _, oid := range st.order {
		if oid != "" && oid != pid {
			nextOrder = append(nextOrder, oid)
		}
	}
	st.order = nextOrder

	if err := saveGlobalStateStore(ctx, st, false); err != nil {
		return nil, err
	}
	invalidateNativeProjectsCache(codexHome)
	snap := ReadNativeProjectsSnapshot(ctx, codexHome)
	var created *NativeProject
	for i := range snap.Projects {
		if snap.Projects[i].ID == pid {
			p := snap.Projects[i]
			created = &p
			break
		}
	}
	return &NativeProjectMutationResult{
		OK:       true,
		Project:  created,
		Snapshot: snap,
	}, nil
}

// UpdateNativeProject updates name and/or rootPaths of an existing native Codex project.
func UpdateNativeProject(ctx context.Context, codexHome, id, fallbackPath, name string, rootPaths []string) (*NativeProjectMutationResult, error) {
	nativeProjectsWriteMu.Lock()
	defer nativeProjectsWriteMu.Unlock()

	st, err := loadGlobalStateStoreForWrite(ctx, codexHome)
	if err != nil {
		return nil, err
	}

	key := findNativeProjectKey(st.localProjs, id, fallbackPath)
	if key == "" && strings.TrimSpace(id) != "" {
		return nil, errProjectStoreChanged
	}
	allowMissing := map[string]bool{}
	var prev rawGlobalLocalProject
	if key != "" {
		prev = st.localProjs[key]
		for _, rp := range prev.RootPaths {
			if n := normalizeCodexProjectPath(rp); n != "" {
				allowMissing[n] = true
			}
		}
	}

	if len(rootPaths) == 0 && len(prev.RootPaths) > 0 {
		rootPaths = prev.RootPaths
	}
	roots, err := normalizeCodexRootPaths(rootPaths, allowMissing)
	if err != nil {
		return nil, err
	}

	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = strings.TrimSpace(prev.Name)
	}
	if cleanName == "" {
		cleanName = filepath.Base(roots[0])
	}
	if cleanName == "" || cleanName == "/" || cleanName == "." {
		return nil, errors.New("项目名称无效")
	}

	nowMs := time.Now().UnixMilli()
	if key == "" {
		key = newCodexUUIDv4()
		if err := st.setProject(key, rawGlobalLocalProject{
			ID:        key,
			Name:      cleanName,
			RootPaths: roots,
			CreatedAt: nowMs,
			UpdatedAt: nowMs,
		}); err != nil {
			return nil, err
		}
		st.order = append([]string{key}, st.order...)
	} else {
		pid := strings.TrimSpace(prev.ID)
		if pid == "" {
			pid = key
		}
		createdAt := prev.CreatedAt
		if createdAt == 0 {
			createdAt = prev.CreatedAtMs
		}
		if createdAt == 0 {
			createdAt = nowMs
		}
		if err := st.setProject(key, rawGlobalLocalProject{
			ID:        pid,
			Name:      cleanName,
			RootPaths: roots,
			CreatedAt: createdAt,
			UpdatedAt: nowMs,
		}); err != nil {
			return nil, err
		}
	}

	if err := saveGlobalStateStore(ctx, st, false); err != nil {
		return nil, err
	}
	invalidateNativeProjectsCache(codexHome)
	snap := ReadNativeProjectsSnapshot(ctx, codexHome)
	targetID := st.localProjs[key].ID
	var updated *NativeProject
	for i := range snap.Projects {
		if snap.Projects[i].ID == targetID {
			p := snap.Projects[i]
			updated = &p
			break
		}
	}
	return &NativeProjectMutationResult{
		OK:       true,
		Project:  updated,
		Snapshot: snap,
	}, nil
}

// DeleteNativeProject removes a project entry from native Codex Desktop global state without deleting disk files.
func DeleteNativeProject(ctx context.Context, codexHome, id, fallbackPath string) (*NativeProjectMutationResult, error) {
	nativeProjectsWriteMu.Lock()
	defer nativeProjectsWriteMu.Unlock()

	st, err := loadGlobalStateStoreForWrite(ctx, codexHome)
	if err != nil {
		return nil, err
	}

	key := findNativeProjectKey(st.localProjs, id, fallbackPath)
	if key == "" {
		return nil, errors.New("未找到要移除的本地项目")
	}
	targetID := strings.TrimSpace(st.localProjs[key].ID)
	if targetID == "" {
		targetID = key
	}
	delete(st.projectRows, key)

	nextOrder := make([]string, 0, len(st.order))
	for _, oid := range st.order {
		if oid != "" && oid != key && oid != targetID {
			nextOrder = append(nextOrder, oid)
		}
	}
	st.order = nextOrder

	writeAssigns := false
	if len(st.assigns) > 0 {
		for tid, assign := range st.assigns {
			if strings.TrimSpace(assign.ProjectID) == targetID || strings.TrimSpace(assign.ProjectID) == key {
				delete(st.assignmentRows, tid)
				writeAssigns = true
			}
		}
	}

	if err := saveGlobalStateStore(ctx, st, writeAssigns); err != nil {
		return nil, err
	}
	invalidateNativeProjectsCache(codexHome)
	snap := ReadNativeProjectsSnapshot(ctx, codexHome)
	return &NativeProjectMutationResult{
		OK:       true,
		Snapshot: snap,
	}, nil
}

func (s *Service) CreateNativeProject(ctx context.Context, name string, rootPaths []string) (*NativeProjectMutationResult, error) {
	if s == nil {
		return nil, errors.New("codex service unavailable")
	}
	return CreateNativeProject(ctx, s.codexHome(), name, rootPaths)
}

func (s *Service) UpdateNativeProject(ctx context.Context, id, fallbackPath, name string, rootPaths []string) (*NativeProjectMutationResult, error) {
	if s == nil {
		return nil, errors.New("codex service unavailable")
	}
	return UpdateNativeProject(ctx, s.codexHome(), id, fallbackPath, name, rootPaths)
}

func (s *Service) DeleteNativeProject(ctx context.Context, id, fallbackPath string) (*NativeProjectMutationResult, error) {
	if s == nil {
		return nil, errors.New("codex service unavailable")
	}
	return DeleteNativeProject(ctx, s.codexHome(), id, fallbackPath)
}
