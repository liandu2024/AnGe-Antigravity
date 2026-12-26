package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxSubagentProbeCacheEntries = 2048
	maxSessionScanEntries        = 4096
	maxRolloutHeaderLineBytes    = 256 * 1024
	maxLocalFileSearchEntries    = 3500
	maxLocalFileSearchDepth      = 6
)

var localFileSearchSkipDirs = map[string]bool{
	".git":        true,
	"node_modules": true,
	"dist":        true,
	"build":       true,
	"target":      true,
	".next":       true,
	".nuxt":       true,
	"vendor":      true,
	"__pycache__": true,
	".venv":       true,
	".idea":       true,
	".cache":      true,
	".gradle":     true,
	"DerivedData": true,
	"Pods":        true,
}

func (s *Service) lookupSubagentProbeCache(tid string) (bool, bool) {
	s.subagentProbeMu.Lock()
	defer s.subagentProbeMu.Unlock()
	if s.subagentProbeCache == nil {
		return false, false
	}
	v, ok := s.subagentProbeCache[tid]
	return v, ok
}

func (s *Service) storeSubagentProbeCache(tid string, isSub bool) {
	s.subagentProbeMu.Lock()
	defer s.subagentProbeMu.Unlock()
	if s.subagentProbeCache == nil {
		s.subagentProbeCache = make(map[string]bool)
	}
	if len(s.subagentProbeCache) >= maxSubagentProbeCacheEntries {
		// Evict entire bounded cache to prevent unbounded growth across long sessions.
		s.subagentProbeCache = make(map[string]bool)
	}
	s.subagentProbeCache[tid] = isSub
}

// isThreadSubagentFallback provides an authoritative fallback check when a thread emits a terminal
// notification without an earlier `thread/started` event (e.g., after gateway restart or reconnect).
func (s *Service) isThreadSubagentFallback(threadID string) bool {
	if s == nil {
		return false
	}
	tid := RawThreadID(threadID)
	if tid == "" {
		return false
	}
	if cached, ok := s.lookupSubagentProbeCache(tid); ok {
		return cached
	}

	// 1) Inspect local `~/.codex/sessions/**/*.jsonl` first-line `session_meta` header (fast, offline-capable).
	if isSub, found := probeRolloutSessionMetaSubagent(filepath.Join(s.codexHome(), "sessions"), tid); found {
		s.storeSubagentProbeCache(tid, isSub)
		return isSub
	}

	// 2) Fallback to lightweight `thread/read` (includeTurns: false) if the daemon RPC is online.
	conn, err := s.activeConn()
	if err == nil && conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		var res struct {
			Thread ThreadDetail `json:"thread"`
		}
		if callErr := conn.Call(ctx, "thread/read", map[string]any{
			"threadId":     tid,
			"includeTurns": false,
		}, &res); callErr == nil && RawThreadID(res.Thread.ID) == tid {
			isSub := IsSubagentThread(&res.Thread)
			s.storeSubagentProbeCache(tid, isSub)
			return isSub
		}
	}
	return false
}

// probeRolloutSessionMetaSubagent scans Codex session JSONL files matching threadID and reads only
// the first line (`session_meta`) to determine whether the session was spawned as a subagent.
func probeRolloutSessionMetaSubagent(sessionsDir, threadID string) (isSubagent bool, found bool) {
	cleanDir := strings.TrimSpace(sessionsDir)
	tid := RawThreadID(threadID)
	if cleanDir == "" || tid == "" {
		return false, false
	}
	info, err := os.Stat(cleanDir)
	if err != nil || !info.IsDir() {
		return false, false
	}

	suffix := tid + ".jsonl"
	var matchedPath string
	scanned := 0
	errFound := errors.New("found")

	_ = filepath.WalkDir(cleanDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		scanned++
		if scanned > maxSessionScanEntries {
			return fs.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, suffix) || (strings.HasSuffix(name, ".jsonl") && strings.Contains(name, tid)) {
			matchedPath = path
			return errFound
		}
		return nil
	})
	if matchedPath == "" {
		return false, false
	}

	f, err := os.Open(matchedPath)
	if err != nil {
		return false, false
	}
	defer f.Close()

	reader := bufio.NewReaderSize(io.LimitReader(f, maxRolloutHeaderLineBytes), 32*1024)
	line, err := reader.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, false
	}
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" {
		return false, false
	}
	var hdr struct {
		Type    string `json:"type"`
		Payload struct {
			ID                 string          `json:"id"`
			ParentThreadID     string          `json:"parent_thread_id"`
			ParentThreadIDAlt  string          `json:"parentThreadId"`
			AttachedToThreadID string          `json:"attached_to_thread_id"`
			Source             json.RawMessage `json:"source"`
			AgentNickname      string          `json:"agent_nickname"`
			AgentNicknameAlt   string          `json:"agentNickname"`
			AgentRole          string          `json:"agent_role"`
			AgentRoleAlt       string          `json:"agentRole"`
		} `json:"payload"`
	}
	if json.Unmarshal([]byte(trimmed), &hdr) != nil {
		return false, false
	}
	if strings.TrimSpace(hdr.Payload.ParentThreadID) != "" ||
		strings.TrimSpace(hdr.Payload.ParentThreadIDAlt) != "" ||
		strings.TrimSpace(hdr.Payload.AttachedToThreadID) != "" ||
		strings.TrimSpace(hdr.Payload.AgentNickname) != "" ||
		strings.TrimSpace(hdr.Payload.AgentNicknameAlt) != "" ||
		strings.TrimSpace(hdr.Payload.AgentRole) != "" ||
		strings.TrimSpace(hdr.Payload.AgentRoleAlt) != "" ||
		IsSubagentSource(hdr.Payload.Source) {
		return true, true
	}
	if strings.EqualFold(strings.TrimSpace(hdr.Type), "session_meta") {
		return false, true
	}
	return false, false
}

// GetCatalog aggregates enabled skills, installed plugins, MCP server status, and collaboration modes
// for the `/chatgpt` composer `/` and `@` palettes, with local `~/.codex` fallback when offline.
func (s *Service) GetCatalog(ctx context.Context, cwd string) (*CodexCatalogResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cleanCwd := strings.TrimSpace(cwd)
	if IsNoProjectCwd(cleanCwd) {
		cleanCwd = ""
	}
	out := &CodexCatalogResponse{
		Cwd:                cleanCwd,
		Skills:             []CatalogSkill{},
		Plugins:            []CatalogPlugin{},
		MCPServers:         []CatalogMCPServer{},
		CollaborationModes: []CatalogCollaborationMode{},
	}

	seenSkill := make(map[string]bool)
	seenPlugin := make(map[string]bool)
	seenMCP := make(map[string]bool)
	seenMode := make(map[string]bool)

	if conn, err := s.activeConn(); err == nil && conn != nil {
		rpcCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()

		// 1) skills/list
		skillParams := map[string]any{}
		if cleanCwd != "" {
			skillParams["cwds"] = []string{cleanCwd}
		}
		var skillsRes struct {
			Data []struct {
				Cwd    string `json:"cwd"`
				Skills []struct {
					Name             string `json:"name"`
					Description      string `json:"description"`
					ShortDescription string `json:"shortDescription"`
					Path             string `json:"path"`
					Scope            string `json:"scope"`
					Enabled          bool   `json:"enabled"`
					PluginID         string `json:"pluginId"`
					Interface        *struct {
						DisplayName      string `json:"displayName"`
						ShortDescription string `json:"shortDescription"`
						DefaultPrompt    string `json:"defaultPrompt"`
					} `json:"interface"`
				} `json:"skills"`
			} `json:"data"`
		}
		if conn.Call(rpcCtx, "skills/list", skillParams, &skillsRes) == nil {
			for _, entry := range skillsRes.Data {
				for _, sk := range entry.Skills {
					if !sk.Enabled || strings.TrimSpace(sk.Name) == "" || strings.TrimSpace(sk.Path) == "" {
						continue
					}
					key := strings.ToLower(strings.TrimSpace(sk.Name)) + "|" + strings.TrimSpace(sk.Path)
					if seenSkill[key] {
						continue
					}
					seenSkill[key] = true
					disp := strings.TrimSpace(sk.Name)
					desc := strings.TrimSpace(firstNonEmptyStr(sk.ShortDescription, sk.Description))
					defPrompt := ""
					if sk.Interface != nil {
						if d := strings.TrimSpace(sk.Interface.DisplayName); d != "" {
							disp = d
						}
						if sd := strings.TrimSpace(sk.Interface.ShortDescription); sd != "" {
							desc = sd
						}
						defPrompt = strings.TrimSpace(sk.Interface.DefaultPrompt)
					}
					out.Skills = append(out.Skills, CatalogSkill{
						Name:          strings.TrimSpace(sk.Name),
						DisplayName:   disp,
						Description:   desc,
						Path:          strings.TrimSpace(sk.Path),
						Scope:         strings.TrimSpace(sk.Scope),
						PluginID:      strings.TrimSpace(sk.PluginID),
						DefaultPrompt: defPrompt,
					})
				}
			}
		}

		// 2) plugin/installed
		var pluginsRes struct {
			Marketplaces []struct {
				Name    string `json:"name"`
				Plugins []struct {
					ID        string `json:"id"`
					Name      string `json:"name"`
					Installed bool   `json:"installed"`
					Enabled   bool   `json:"enabled"`
					Interface *struct {
						DisplayName      string `json:"displayName"`
						ShortDescription string `json:"shortDescription"`
					} `json:"interface"`
				} `json:"plugins"`
			} `json:"marketplaces"`
		}
		if conn.Call(rpcCtx, "plugin/installed", map[string]any{}, &pluginsRes) == nil {
			for _, mp := range pluginsRes.Marketplaces {
				for _, pl := range mp.Plugins {
					id := strings.TrimSpace(firstNonEmptyStr(pl.ID, pl.Name))
					if id == "" || !pl.Installed {
						continue
					}
					key := strings.ToLower(id)
					if seenPlugin[key] {
						continue
					}
					seenPlugin[key] = true
					disp := strings.TrimSpace(firstNonEmptyStr(pl.Name, id))
					desc := ""
					if pl.Interface != nil {
						if d := strings.TrimSpace(pl.Interface.DisplayName); d != "" {
							disp = d
						}
						desc = strings.TrimSpace(pl.Interface.ShortDescription)
					}
					out.Plugins = append(out.Plugins, CatalogPlugin{
						ID:          id,
						Name:        strings.TrimSpace(firstNonEmptyStr(pl.Name, id)),
						DisplayName: disp,
						Description: desc,
						Marketplace: strings.TrimSpace(mp.Name),
						Enabled:     pl.Enabled,
						Installed:   pl.Installed,
					})
				}
			}
		}

		// 3) mcpServerStatus/list
		var mcpRes struct {
			Data []struct {
				Name          string                     `json:"name"`
				RuntimeStatus string                     `json:"runtimeStatus"`
				AuthStatus    string                     `json:"authStatus"`
				PluginID      string                     `json:"pluginId"`
				HTTPOrigin    string                     `json:"httpOrigin"`
				HTTPURL       string                     `json:"httpUrl"`
				Tools         map[string]json.RawMessage `json:"tools"`
			} `json:"data"`
		}
		if conn.Call(rpcCtx, "mcpServerStatus/list", map[string]any{"limit": 100}, &mcpRes) == nil {
			for _, srv := range mcpRes.Data {
				name := strings.TrimSpace(srv.Name)
				if name == "" {
					continue
				}
				key := strings.ToLower(name)
				if seenMCP[key] {
					continue
				}
				seenMCP[key] = true
				transport := "stdio"
				if strings.TrimSpace(srv.HTTPOrigin) != "" || strings.TrimSpace(srv.HTTPURL) != "" {
					transport = "http"
				}
				status := strings.TrimSpace(srv.RuntimeStatus)
				out.MCPServers = append(out.MCPServers, CatalogMCPServer{
					Name:       name,
					Status:     status,
					AuthStatus: strings.TrimSpace(srv.AuthStatus),
					Transport:  transport,
					ToolCount:  len(srv.Tools),
					PluginID:   strings.TrimSpace(srv.PluginID),
					Enabled:    !strings.EqualFold(status, "disabled"),
				})
			}
		}

		// 4) collaborationMode/list
		var modeRes struct {
			Data []struct {
				Name            string `json:"name"`
				Mode            string `json:"mode"`
				Model           string `json:"model"`
				ReasoningEffort string `json:"reasoning_effort"`
			} `json:"data"`
		}
		if conn.Call(rpcCtx, "collaborationMode/list", map[string]any{}, &modeRes) == nil {
			for _, m := range modeRes.Data {
				name := strings.TrimSpace(firstNonEmptyStr(m.Name, m.Mode))
				if name == "" {
					continue
				}
				key := strings.ToLower(firstNonEmptyStr(m.Mode, name))
				if seenMode[key] {
					continue
				}
				seenMode[key] = true
				out.CollaborationModes = append(out.CollaborationModes, CatalogCollaborationMode{
					Name:            name,
					Mode:            strings.TrimSpace(m.Mode),
					Model:           strings.TrimSpace(m.Model),
					ReasoningEffort: strings.TrimSpace(m.ReasoningEffort),
				})
			}
		}
	}

	// Merge local ~/.codex settings fallback so skills/plugins/MCP still appear even if RPC returned partial/empty data.
	if snap, err := s.GetCodexSettings(); err == nil {
		for _, sk := range snap.Extensions.Skills {
			name := strings.TrimSpace(sk.Name)
			dir := strings.TrimSpace(sk.Dir)
			if name == "" || dir == "" {
				continue
			}
			skillPath := dir
			if !filepath.IsAbs(skillPath) {
				if home := s.codexHome(); home != "" {
					skillPath = filepath.Join(home, "skills", skillPath)
				}
			}
			if !strings.HasSuffix(strings.ToLower(skillPath), "skill.md") {
				cand := filepath.Join(skillPath, "SKILL.md")
				if _, statErr := os.Stat(cand); statErr == nil {
					skillPath = cand
				}
			}
			key := strings.ToLower(name) + "|" + skillPath
			if seenSkill[key] {
				continue
			}
			// Also deduplicate by name when already returned by RPC.
			dupName := false
			for _, existing := range out.Skills {
				if strings.EqualFold(existing.Name, name) {
					dupName = true
					break
				}
			}
			if dupName {
				continue
			}
			seenSkill[key] = true
			out.Skills = append(out.Skills, CatalogSkill{
				Name:        name,
				DisplayName: name,
				Description: strings.TrimSpace(sk.Description),
				Path:        skillPath,
				Scope:       strings.TrimSpace(firstNonEmptyStr(sk.Scope, "user")),
			})
		}
		for _, pl := range snap.Extensions.Plugins {
			id := strings.TrimSpace(firstNonEmptyStr(pl.ID, pl.Name))
			if id == "" || seenPlugin[strings.ToLower(id)] {
				continue
			}
			seenPlugin[strings.ToLower(id)] = true
			out.Plugins = append(out.Plugins, CatalogPlugin{
				ID:          id,
				Name:        strings.TrimSpace(firstNonEmptyStr(pl.Name, id)),
				DisplayName: strings.TrimSpace(firstNonEmptyStr(pl.Name, id)),
				Marketplace: strings.TrimSpace(pl.Marketplace),
				Enabled:     pl.Enabled,
				Installed:   true,
			})
		}
		for _, srv := range snap.Extensions.MCPServers {
			name := strings.TrimSpace(srv.Name)
			if name == "" || seenMCP[strings.ToLower(name)] {
				continue
			}
			seenMCP[strings.ToLower(name)] = true
			status := "configured"
			if !srv.Enabled {
				status = "disabled"
			}
			out.MCPServers = append(out.MCPServers, CatalogMCPServer{
				Name:      name,
				Status:    status,
				Transport: strings.TrimSpace(srv.Transport),
				Enabled:   srv.Enabled,
			})
		}
	}

	sort.Slice(out.Skills, func(i, j int) bool {
		return strings.ToLower(out.Skills[i].DisplayName) < strings.ToLower(out.Skills[j].DisplayName)
	})
	sort.Slice(out.Plugins, func(i, j int) bool {
		return strings.ToLower(out.Plugins[i].DisplayName) < strings.ToLower(out.Plugins[j].DisplayName)
	})
	sort.Slice(out.MCPServers, func(i, j int) bool {
		return strings.ToLower(out.MCPServers[i].Name) < strings.ToLower(out.MCPServers[j].Name)
	})
	return out, nil
}

// SearchWorkspaceFiles searches files and folders under cwd for the `@` mention palette.
// Uses native `fuzzyFileSearch` RPC first and falls back to bounded local directory scanning.
func (s *Service) SearchWorkspaceFiles(ctx context.Context, cwd, query string, limit int) (*FuzzyFileSearchAPIResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	cleanCwd := strings.TrimSpace(cwd)
	q := strings.TrimSpace(query)
	resp := &FuzzyFileSearchAPIResponse{
		Cwd:   cleanCwd,
		Query: q,
		Files: []FuzzyFileMatch{},
	}
	if cleanCwd == "" || IsNoProjectCwd(cleanCwd) {
		return resp, nil
	}
	absCwd, err := filepath.Abs(cleanCwd)
	if err != nil {
		return resp, nil
	}
	st, err := os.Stat(absCwd)
	if err != nil || !st.IsDir() {
		return resp, nil
	}
	resp.Cwd = absCwd

	// Try native daemon `fuzzyFileSearch` RPC when online and query is non-empty.
	if q != "" {
		if conn, connErr := s.activeConn(); connErr == nil && conn != nil {
			rpcCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			defer cancel()
			var rpcRes struct {
				Files []struct {
					Root      string `json:"root"`
					Path      string `json:"path"`
					MatchType string `json:"match_type"`
					FileName  string `json:"file_name"`
					Score     int    `json:"score"`
				} `json:"files"`
			}
			if callErr := conn.Call(rpcCtx, "fuzzyFileSearch", map[string]any{
				"query": q,
				"roots": []string{absCwd},
			}, &rpcRes); callErr == nil && len(rpcRes.Files) > 0 {
				for _, f := range rpcRes.Files {
					if len(resp.Files) >= limit {
						break
					}
					rawPath := strings.TrimSpace(f.Path)
					if rawPath == "" {
						continue
					}
					root := strings.TrimSpace(firstNonEmptyStr(f.Root, absCwd))
					fullPath := rawPath
					if !filepath.IsAbs(fullPath) {
						fullPath = filepath.Join(root, rawPath)
					}
					relPath := rawPath
					if filepath.IsAbs(relPath) {
						if rel, rErr := filepath.Rel(root, relPath); rErr == nil && !strings.HasPrefix(rel, "..") {
							relPath = rel
						}
					}
					relPath = filepath.ToSlash(relPath)
					fileName := strings.TrimSpace(firstNonEmptyStr(f.FileName, filepath.Base(fullPath)))
					mType := strings.TrimSpace(f.MatchType)
					if mType == "" {
						mType = "file"
					}
					resp.Files = append(resp.Files, FuzzyFileMatch{
						Root:      root,
						Path:      fullPath,
						RelPath:   relPath,
						FileName:  fileName,
						MatchType: mType,
						Score:     f.Score,
					})
				}
				if len(resp.Files) > 0 {
					return resp, nil
				}
			}
		}
	}

	resp.Files = searchWorkspaceFilesLocal(absCwd, q, limit)
	return resp, nil
}

func searchWorkspaceFilesLocal(root, query string, limit int) []FuzzyFileMatch {
	qLow := strings.ToLower(strings.TrimSpace(query))
	type scoredMatch struct {
		item  FuzzyFileMatch
		depth int
	}
	matches := make([]scoredMatch, 0, limit*2)
	scanned := 0

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == root {
			return nil
		}
		scanned++
		if scanned > maxLocalFileSearchEntries {
			return fs.SkipAll
		}
		name := d.Name()
		if d.IsDir() {
			if localFileSearchSkipDirs[name] {
				return fs.SkipDir
			}
			if strings.HasPrefix(name, ".") && name != ".github" && name != ".stitch" {
				return fs.SkipDir
			}
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		depth := strings.Count(relSlash, "/")
		if d.IsDir() && depth >= maxLocalFileSearchDepth {
			return fs.SkipDir
		}
		if depth > maxLocalFileSearchDepth {
			return nil
		}
		if !d.IsDir() && strings.HasPrefix(name, ".") && name != ".env.example" && name != ".gitignore" {
			return nil
		}

		score := 0
		if qLow == "" {
			// Prefer shallow files and top-level folders when query is empty.
			score = 100 - depth*15
			if d.IsDir() {
				score -= 5
			}
		} else {
			score = fuzzyMatchScore(strings.ToLower(relSlash), strings.ToLower(name), qLow)
			if score <= 0 {
				return nil
			}
		}
		mType := "file"
		if d.IsDir() {
			mType = "directory"
		}
		matches = append(matches, scoredMatch{
			item: FuzzyFileMatch{
				Root:      root,
				Path:      path,
				RelPath:   relSlash,
				FileName:  name,
				MatchType: mType,
				Score:     score,
			},
			depth: depth,
		})
		return nil
	})

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].item.Score != matches[j].item.Score {
			return matches[i].item.Score > matches[j].item.Score
		}
		if matches[i].depth != matches[j].depth {
			return matches[i].depth < matches[j].depth
		}
		return matches[i].item.RelPath < matches[j].item.RelPath
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]FuzzyFileMatch, len(matches))
	for i := range matches {
		out[i] = matches[i].item
	}
	return out
}

func fuzzyMatchScore(relLow, nameLow, qLow string) int {
	if qLow == "" {
		return 1
	}
	if nameLow == qLow {
		return 1000
	}
	if strings.HasPrefix(nameLow, qLow) {
		return 850 - len(nameLow)
	}
	if idx := strings.Index(nameLow, qLow); idx >= 0 {
		return 700 - idx*3 - len(nameLow)
	}
	if idx := strings.Index(relLow, qLow); idx >= 0 {
		return 550 - idx*2 - len(relLow)/4
	}
	// Subsequence match on relative path
	qi := 0
	consecutive := 0
	bonus := 0
	for i := 0; i < len(relLow) && qi < len(qLow); i++ {
		if relLow[i] == qLow[qi] {
			qi++
			consecutive++
			bonus += consecutive * 4
		} else {
			consecutive = 0
		}
	}
	if qi == len(qLow) {
		score := 250 + bonus - len(relLow)/2
		if score < 10 {
			score = 10
		}
		return score
	}
	return 0
}

// CompactThread invokes native `thread/compact/start` to compact conversation context for threadID.
func (s *Service) CompactThread(ctx context.Context, threadID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return errors.New("threadId is required")
	}
	conn, err := s.activeConn()
	if err != nil {
		return err
	}
	if rErr := s.ensureThreadResumedOnConn(ctx, conn, rawID); rErr != nil && !isIgnorableResumeError(rErr) {
		return rErr
	}
	return conn.Call(ctx, "thread/compact/start", map[string]any{
		"threadId": rawID,
	}, nil)
}
