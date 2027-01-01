package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/procutil"
)

var validWorktreeNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// upstreamClient returns an HTTP client suitable for unary RPC calls even in minimal test fixtures.
func (p *Proxy) upstreamClient() *http.Client {
	if p.mediumClient != nil {
		return p.mediumClient
	}
	if p.shortClient != nil {
		return p.shortClient
	}
	return p.streamingHTTPClient()
}

func isTransientPooledConnErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset by peer") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "client connection lost")
}

// callUpstreamRPC performs a unary LanguageServerService POST request using the standard mediumClient timeout.
func (p *Proxy) callUpstreamRPC(ctx context.Context, method string, payload interface{}) ([]byte, int, error) {
	return p.callUpstreamRPCWithClient(ctx, p.upstreamClient(), method, payload)
}

// callUpstreamRPCLong performs a unary LanguageServerService POST request without the 10s mediumClient cap,
// letting ctx control the deadline (e.g. for long-running CloneGitHubRepo calls).
func (p *Proxy) callUpstreamRPCLong(ctx context.Context, method string, payload interface{}) ([]byte, int, error) {
	client := p.streamingHTTPClient()
	if client == nil {
		client = p.upstreamClient()
	}
	return p.callUpstreamRPCWithClient(ctx, client, method, payload)
}

func (p *Proxy) callUpstreamRPCWithClient(ctx context.Context, client *http.Client, method string, payload interface{}) ([]byte, int, error) {
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return nil, http.StatusServiceUnavailable, fmt.Errorf("no active Antigravity upstream")
	}

	var bodyBytes []byte
	switch v := payload.(type) {
	case nil:
		bodyBytes = []byte("{}")
	case []byte:
		bodyBytes = v
	case json.RawMessage:
		bodyBytes = v
	default:
		var err error
		bodyBytes, err = json.Marshal(v)
		if err != nil {
			return nil, http.StatusBadRequest, err
		}
	}

	endpoint := p.upstreamLSURL(port, method)
	doOnce := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}
		return client.Do(req)
	}

	resp, err := doOnce()
	if err != nil && isTransientPooledConnErr(err) && ctx.Err() == nil {
		if p.transport != nil {
			p.transport.CloseIdleConnections()
		}
		resp, err = doOnce()
	}
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	return respBody, resp.StatusCode, nil
}

func writeJSONStatus(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRPCError(w http.ResponseWriter, status int, msg string) {
	if status < 400 {
		status = http.StatusBadGateway
	}
	writeJSONStatus(w, status, map[string]interface{}{
		"ok":    false,
		"error": msg,
	})
}

func filePathToURI(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "file://") {
		return p
	}
	slashed := filepath.ToSlash(p)
	// Handle UNC paths such as \\wsl.localhost\Ubuntu\home\user\proj -> file://wsl.localhost/Ubuntu/home/user/proj
	if strings.HasPrefix(slashed, "//") {
		rest := strings.TrimPrefix(slashed, "//")
		if idx := strings.IndexByte(rest, '/'); idx > 0 {
			u := url.URL{Scheme: "file", Host: rest[:idx], Path: rest[idx:]}
			return u.String()
		}
	}
	// Handle Windows drive paths such as D:\Projects\app -> file:///D:/Projects/app
	if len(slashed) >= 2 && isWindowsDriveLetter(slashed[0]) && slashed[1] == ':' {
		slashed = "/" + slashed
	}
	u := url.URL{Scheme: "file", Path: slashed}
	return u.String()
}

func uriToFilePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "file://") {
		return raw
	}
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		return filepath.FromSlash(u.Path)
	}
	return strings.TrimPrefix(raw, "file://")
}

// ContextMentionItem is returned by POST /gateway/context/mentions for `@` search across all clients.
type ContextMentionItem struct {
	ID         string                 `json:"id"`
	Type       string                 `json:"type"`            // "browse", "plugin", "rule", "file", "directory", "conversation"
	Group      string                 `json:"group,omitempty"` // "browse", "plugins", "rules", "files", "conversations"
	Label      string                 `json:"label"`
	Detail     string                 `json:"detail,omitempty"`
	InsertText string                 `json:"insertText,omitempty"`
	Path       string                 `json:"path,omitempty"`
	URI        string                 `json:"uri,omitempty"`
	CascadeID  string                 `json:"cascadeId,omitempty"`
	ScopeItem  map[string]interface{} `json:"scopeItem,omitempty"`
}

// appendNormalizedContextItems injects client-provided `contextItems` into `rawMap["items"]` using
// LanguageServer's TextOrScopeItem contract so `@file` / `@dir` / `@conversation` attach natively.
func appendNormalizedContextItems(rawMap map[string]interface{}) bool {
	rawContext, ok := rawMap["contextItems"].([]interface{})
	if !ok || len(rawContext) == 0 {
		return false
	}
	items, _ := rawMap["items"].([]interface{})
	for _, rc := range rawContext {
		cm, ok := rc.(map[string]interface{})
		if !ok {
			continue
		}
		if scopeItem, ok := cm["scopeItem"].(map[string]interface{}); ok && len(scopeItem) > 0 {
			items = append(items, map[string]interface{}{"item": scopeItem})
			continue
		}
		typ, _ := cm["type"].(string)
		uri, _ := cm["uri"].(string)
		path, _ := cm["path"].(string)
		if uri == "" && path != "" {
			uri = filePathToURI(path)
		}
		switch strings.ToLower(typ) {
		case "plugin":
			if uri != "" {
				cleanURI := strings.TrimPrefix(uri, "plugin:")
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{
						"directory": map[string]interface{}{"absoluteUri": cleanURI},
					},
				})
			}
		case "rule":
			if uri != "" {
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{
						"file": map[string]interface{}{"absoluteUri": uri},
					},
				})
			}
		case "directory", "dir", "folder":
			if uri != "" {
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{
						"directory": map[string]interface{}{"absoluteUri": uri},
					},
				})
			}
		case "conversation", "cascade", "chat":
			cid, _ := cm["cascadeId"].(string)
			title, _ := cm["label"].(string)
			if cid != "" {
				conv := map[string]interface{}{"id": cid}
				if title != "" {
					conv["title"] = title
				}
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{"conversation": conv},
				})
			}
		case "link", "url":
			linkURL, _ := cm["url"].(string)
			if linkURL == "" {
				linkURL = uri
			}
			title, _ := cm["title"].(string)
			if title == "" {
				title, _ = cm["label"].(string)
			}
			if strings.TrimSpace(linkURL) != "" {
				linkObj := map[string]interface{}{"url": strings.TrimSpace(linkURL)}
				if strings.TrimSpace(title) != "" {
					linkObj["title"] = strings.TrimSpace(title)
				}
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{"link": linkObj},
				})
			}
		default:
			if uri != "" {
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{
						"file": map[string]interface{}{"absoluteUri": uri},
					},
				})
			}
		}
	}
	rawMap["items"] = items
	delete(rawMap, "contextItems")
	return true
}

// normalizeArtifactComments converts legacy protobuf-es JS oneof wrappers
// (`scope: { case: "fullFile", value: {} }`) and numeric approvalStatus values
// into canonical ProtoJSON wire format (`fullFile: {}`, `approvalStatus: "ARTIFACT_APPROVAL_STATUS_APPROVED"`)
// expected by LanguageServer's SendUserCascadeMessage handler.
func normalizeArtifactComments(rawMap map[string]interface{}) bool {
	comments, ok := rawMap["artifactComments"].([]interface{})
	if !ok || len(comments) == 0 {
		return false
	}
	changed := false
	for _, entry := range comments {
		ac, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		if uri, ok := ac["artifactUri"].(string); ok {
			trimmed := strings.TrimSpace(uri)
			if strings.HasPrefix(trimmed, "/") {
				ac["artifactUri"] = filePathToURI(trimmed)
				changed = true
			}
		}
		if scopeObj, hasScope := ac["scope"].(map[string]interface{}); hasScope {
			caseName, _ := scopeObj["case"].(string)
			val := scopeObj["value"]
			delete(ac, "scope")
			switch caseName {
			case "fullFile", "full_file":
				if valMap, ok := val.(map[string]interface{}); ok && valMap != nil {
					ac["fullFile"] = valMap
				} else {
					ac["fullFile"] = map[string]interface{}{}
				}
			case "selections":
				if val != nil {
					ac["selections"] = val
				}
			default:
				if _, hasFF := ac["fullFile"]; !hasFF {
					if _, hasSel := ac["selections"]; !hasSel {
						ac["fullFile"] = map[string]interface{}{}
					}
				}
			}
			changed = true
		}
		switch st := ac["approvalStatus"].(type) {
		case float64:
			switch int(st) {
			case 1:
				ac["approvalStatus"] = "ARTIFACT_APPROVAL_STATUS_APPROVED"
				changed = true
			case 2:
				ac["approvalStatus"] = "ARTIFACT_APPROVAL_STATUS_REQUESTED_CHANGES"
				changed = true
			}
		case int:
			switch st {
			case 1:
				ac["approvalStatus"] = "ARTIFACT_APPROVAL_STATUS_APPROVED"
				changed = true
			case 2:
				ac["approvalStatus"] = "ARTIFACT_APPROVAL_STATUS_REQUESTED_CHANGES"
				changed = true
			}
		}
		// Ensure full-file approval comments always carry the fullFile oneof target.
		if stStr, ok := ac["approvalStatus"].(string); ok && stStr == "ARTIFACT_APPROVAL_STATUS_APPROVED" {
			_, hasFF := ac["fullFile"]
			_, hasSel := ac["selections"]
			if !hasFF && !hasSel {
				ac["fullFile"] = map[string]interface{}{}
				changed = true
			}
		}
	}
	return changed
}

// compactMentionSnippet flattens markdown/multiline rule or plugin text into a crisp single-line preview.
func compactMentionSnippet(raw string, maxRunes int) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if maxRunes > 0 && len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return s
}

// collectPluginMentions fetches enabled plugins from upstream GetAllPlugins (+ GetSidecars runtime state)
// matching Antigravity PC's `@` Plugins section.
func (p *Proxy) collectPluginMentions(ctx context.Context, queryLower string, limit int) []ContextMentionItem {
	if limit <= 0 {
		return nil
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return nil
	}

	type sidecarState struct {
		sidecarID  string
		pluginPath string
		status     string
		enabled    bool
		hasEnabled bool
	}

	var (
		allPluginsBody, scBody []byte
		okAll, okSc            bool
		wg                     sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
		defer cancel()
		b, st, err := p.callUpstreamRPC(c, "GetAllPlugins", map[string]interface{}{})
		if err == nil && st == http.StatusOK {
			allPluginsBody = b
			okAll = true
		}
	}()
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
		defer cancel()
		b, st, err := p.callUpstreamRPC(c, "GetSidecars", map[string]interface{}{})
		if err == nil && st == http.StatusOK {
			scBody = b
			okSc = true
		}
	}()
	wg.Wait()
	if !okAll || len(allPluginsBody) == 0 {
		return nil
	}

	var sidecars []sidecarState
	if okSc {
		var rawSc struct {
			Sidecars []struct {
				SidecarID  string `json:"sidecarId"`
				Status     string `json:"status"`
				PluginPath string `json:"pluginPath"`
				UserConfig *struct {
					Enabled *bool `json:"enabled"`
				} `json:"userConfig"`
			} `json:"sidecars"`
		}
		if json.Unmarshal(scBody, &rawSc) == nil {
			for _, sc := range rawSc.Sidecars {
				st := sidecarState{
					sidecarID:  strings.TrimSpace(sc.SidecarID),
					pluginPath: strings.TrimSpace(sc.PluginPath),
					status:     strings.TrimSpace(sc.Status),
				}
				if sc.UserConfig != nil && sc.UserConfig.Enabled != nil {
					st.hasEnabled = true
					st.enabled = *sc.UserConfig.Enabled
				}
				sidecars = append(sidecars, st)
			}
		}
	}

	var raw struct {
		Plugins []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
			Path        string `json:"path"`
			Description string `json:"description"`
			Enabled     *bool  `json:"enabled"`
			Disabled    bool   `json:"disabled"`
			Sidecars    []struct {
				SidecarID string `json:"sidecarId"`
			} `json:"sidecars"`
		} `json:"plugins"`
	}
	if json.Unmarshal(allPluginsBody, &raw) != nil {
		return nil
	}

	out := make([]ContextMentionItem, 0, min(limit, len(raw.Plugins)))
	seen := make(map[string]bool)
	for idx, pl := range raw.Plugins {
		enabled := !pl.Disabled
		if !pl.Disabled && pl.Enabled != nil {
			enabled = *pl.Enabled
		} else if !pl.Disabled && len(sidecars) > 0 {
			psMap := make(map[string]bool, len(pl.Sidecars))
			for _, ps := range pl.Sidecars {
				if ps.SidecarID != "" {
					psMap[ps.SidecarID] = true
				}
			}
			matchedAny := false
			anyActive := false
			for _, sc := range sidecars {
				matches := psMap[sc.sidecarID] ||
					(pl.Path != "" && sc.pluginPath == pl.Path) ||
					(pl.Name != "" && strings.HasPrefix(sc.sidecarID, pl.Name+"/"))
				if !matches {
					continue
				}
				matchedAny = true
				if (sc.hasEnabled && sc.enabled) ||
					sc.status == "SIDECAR_STATUS_RUNNING" ||
					sc.status == "RUNNING" ||
					sc.status == "READY" {
					anyActive = true
					break
				}
			}
			if matchedAny {
				enabled = anyActive
			}
		}
		if !enabled {
			continue
		}

		pid := firstNonEmpty(strings.TrimSpace(pl.ID), strings.TrimSpace(pl.Name), fmt.Sprintf("plugin-%d", idx))
		if seen[pid] {
			continue
		}
		seen[pid] = true

		label := firstNonEmpty(strings.TrimSpace(pl.DisplayName), strings.TrimSpace(pl.Name), pid)
		desc := compactMentionSnippet(pl.Description, 140)
		if queryLower != "" {
			hay := strings.ToLower(label + " " + pl.Name + " " + pid + " " + desc)
			if !strings.Contains(hay, queryLower) {
				continue
			}
		}

		plPath := strings.TrimSpace(pl.Path)
		plURI := ""
		var scopeItem map[string]interface{}
		if plPath != "" {
			fileURI := filePathToURI(plPath)
			plURI = "plugin:" + fileURI
			scopeItem = map[string]interface{}{
				"directory": map[string]interface{}{"absoluteUri": fileURI},
			}
		}
		out = append(out, ContextMentionItem{
			ID:        "plugin:" + pid,
			Type:      "plugin",
			Group:     "plugins",
			Label:     label,
			Detail:    desc,
			Path:      plPath,
			URI:       plURI,
			ScopeItem: scopeItem,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

// collectRuleMentions fetches active rules from upstream GetAllRules (memories[] / rules[]) and local rule files,
// matching Antigravity PC's `@rules:` browser.
func (p *Proxy) collectRuleMentions(ctx context.Context, wsPath, queryLower string, limit int) []ContextMentionItem {
	if limit <= 0 {
		return nil
	}
	out := make([]ContextMentionItem, 0, limit)
	seen := make(map[string]bool)

	addRule := func(id, title, fp, uri, content, discoveredIn string) {
		if len(out) >= limit {
			return
		}
		if uri == "" && fp != "" {
			uri = filePathToURI(fp)
		}
		if fp == "" && uri != "" {
			fp = uriToFilePath(uri)
		}
		key := firstNonEmpty(fp, uri, id, title)
		if key == "" || seen[key] {
			return
		}
		label := firstNonEmpty(strings.TrimSpace(title), filepath.Base(fp), "Rule")
		detail := compactMentionSnippet(content, 160)
		if detail == "" {
			detail = firstNonEmpty(discoveredIn, fp)
		}
		if queryLower != "" {
			hay := strings.ToLower(label + " " + fp + " " + discoveredIn + " " + content)
			if !strings.Contains(hay, queryLower) {
				return
			}
		}
		seen[key] = true
		var scopeItem map[string]interface{}
		if uri != "" {
			scopeItem = map[string]interface{}{"file": map[string]interface{}{"absoluteUri": uri}}
		}
		out = append(out, ContextMentionItem{
			ID:        "rule:" + key,
			Type:      "rule",
			Group:     "rules",
			Label:     label,
			Detail:    detail,
			Path:      fp,
			URI:       uri,
			ScopeItem: scopeItem,
		})
	}

	if port, _ := p.ActiveUpstream(); port > 0 {
		c, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
		body, status, err := p.callUpstreamRPC(c, "GetAllRules", map[string]interface{}{})
		cancel()
		if err == nil && status == http.StatusOK {
			var up struct {
				Memories []struct {
					MemoryID     string `json:"memoryId"`
					Title        string `json:"title"`
					AbsolutePath string `json:"absolutePath"`
					DiscoveredIn string `json:"discoveredIn"`
					Scope        *struct {
						ProjectScope *struct {
							FilePath         string `json:"filePath"`
							AbsoluteFilePath string `json:"absoluteFilePath"`
						} `json:"projectScope"`
					} `json:"scope"`
					TextMemory *struct {
						Content string `json:"content"`
					} `json:"textMemory"`
				} `json:"memories"`
				Rules []struct {
					Name        string `json:"name"`
					Path        string `json:"path"`
					Content     string `json:"content"`
					Description string `json:"description"`
				} `json:"rules"`
			}
			if json.Unmarshal(body, &up) == nil {
				for _, m := range up.Memories {
					fp := strings.TrimSpace(m.AbsolutePath)
					uri := ""
					title := strings.TrimSpace(m.Title)
					if m.Scope != nil && m.Scope.ProjectScope != nil {
						if uri == "" {
							uri = strings.TrimSpace(m.Scope.ProjectScope.AbsoluteFilePath)
						}
						if title == "" {
							title = strings.TrimSpace(m.Scope.ProjectScope.FilePath)
						}
					}
					if fp == "" && strings.HasPrefix(m.MemoryID, "/") {
						fp = m.MemoryID
					}
					content := ""
					if m.TextMemory != nil {
						content = m.TextMemory.Content
					}
					addRule(m.MemoryID, title, fp, uri, content, m.DiscoveredIn)
				}
				for _, rl := range up.Rules {
					addRule(rl.Path, rl.Name, rl.Path, "", firstNonEmpty(rl.Content, rl.Description), "")
				}
			}
		}
	}

	home, _ := os.UserHomeDir()
	for _, m := range collectLocalMemories(home, wsPath) {
		addRule(m.ID, m.Title, m.Path, "", m.Content, m.Scope)
	}
	return out
}

// HandleContextMentions resolves `@` mentions aligned with Antigravity PC:
//   - empty query: Browse (Rules / Conversations) + Plugins
//   - `rules:<q>`: filtered rule browser
//   - `conversation:<q>`: filtered conversation browser
//   - `<q>`: grouped Plugins -> Rules -> Files/Directories -> Conversations search
func (p *Proxy) HandleContextMentions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query        string `json:"query"`
		CascadeID    string `json:"cascadeId"`
		WorkspaceURI string `json:"workspaceUri"`
		Limit        int    `json:"limit"`
	}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req)
	} else {
		q := r.URL.Query()
		req.Query = q.Get("query")
		req.CascadeID = q.Get("cascadeId")
		req.WorkspaceURI = q.Get("workspaceUri")
	}
	if req.Limit <= 0 || req.Limit > 80 {
		req.Limit = 40
	}

	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if strings.TrimSpace(req.CascadeID) != "" {
		if _, allowed := p.requireCascadeAccess(w, r, req.CascadeID); !allowed {
			return
		}
	}

	// Reject explicit workspaceUri values outside AllowedWorkspaceRoots() up front.
	if strings.TrimSpace(req.WorkspaceURI) != "" {
		validWS, wsErr := validateWorkspaceDir(req.WorkspaceURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		if pr != nil && !pr.IsAdmin() && !pr.CanAccessPath(auth.LocalNodeID, validWS) {
			writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该工作区")
			return
		}
	}

	query := strings.TrimSpace(req.Query)
	queryLower := strings.ToLower(query)

	results := make([]ContextMentionItem, 0, req.Limit)
	seen := make(map[string]bool)
	addResult := func(it ContextMentionItem) {
		if len(results) >= req.Limit {
			return
		}
		key := it.Type + ":" + it.ID + ":" + it.URI + ":" + it.CascadeID
		if seen[key] {
			return
		}
		seen[key] = true
		results = append(results, it)
	}

	// Mode 1: `@rules:<filter>` dedicated Rules browser (matches PC @rules:)
	if strings.HasPrefix(queryLower, "rules:") || strings.HasPrefix(queryLower, "rule:") {
		idx := strings.IndexByte(queryLower, ':')
		subQ := strings.TrimSpace(queryLower[idx+1:])
		wsPath := p.resolveMentionWorkspacePath(r.Context(), req.CascadeID, req.WorkspaceURI)
		for _, it := range p.collectRuleMentions(r.Context(), wsPath, subQ, req.Limit) {
			addResult(it)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"mode":  "rules",
			"items": results,
		})
		return
	}

	// Mode 2: `@conversation:<filter>` dedicated Conversations browser (matches PC @conversation:)
	if strings.HasPrefix(queryLower, "conversation:") || strings.HasPrefix(queryLower, "conversations:") || strings.HasPrefix(queryLower, "conv:") {
		idx := strings.IndexByte(queryLower, ':')
		subQ := strings.TrimSpace(queryLower[idx+1:])
		if port, token := p.ActiveUpstream(); port > 0 {
			if recents, err := p.fetchRecentConversationSummaries(port, token); err == nil {
				for _, conv := range recents {
					if conv.ID == "" || conv.ID == req.CascadeID {
						continue
					}
					if subQ != "" && !strings.Contains(strings.ToLower(conv.Title), subQ) && !strings.Contains(strings.ToLower(conv.ID), subQ) {
						continue
					}
					addResult(ContextMentionItem{
						ID:        conv.ID,
						Type:      "conversation",
						Group:     "conversations",
						Label:     firstNonEmpty(conv.Title, conv.ID),
						Detail:    "历史会话",
						CascadeID: conv.ID,
						ScopeItem: map[string]interface{}{"conversation": map[string]interface{}{"id": conv.ID, "title": conv.Title}},
					})
				}
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"mode":  "conversations",
			"items": results,
		})
		return
	}

	// Mode 3: Empty `@` query — strictly mirrors Antigravity PC (Browse: Rules + Conversations, followed by Plugins)
	if queryLower == "" {
		addResult(ContextMentionItem{
			ID:         "browse:rules",
			Type:       "browse",
			Group:      "browse",
			Label:      "规则库",
			Detail:     "浏览规则",
			InsertText: "@rules:",
		})
		addResult(ContextMentionItem{
			ID:         "browse:conversations",
			Type:       "browse",
			Group:      "browse",
			Label:      "会话",
			Detail:     "搜索对话",
			InsertText: "@conversation:",
		})

		plugins := p.collectPluginMentions(r.Context(), "", req.Limit-len(results))
		for _, pl := range plugins {
			addResult(pl)
		}

		// Offline fallback (no plugins available, e.g. pure unit test or disconnected workspace)
		if len(plugins) == 0 {
			wsPath := p.resolveMentionWorkspacePath(r.Context(), req.CascadeID, req.WorkspaceURI)
			if wsPath != "" {
				for _, item := range scanWorkspaceMentions(r.Context(), wsPath, "", min(10, req.Limit-len(results))) {
					addResult(item)
				}
			}
		}

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"mode":  "root",
			"items": results,
		})
		return
	}

	// Mode 4: General `@<query>` search — concurrent grouped search (Plugins -> Rules -> Files/Dirs -> Conversations)
	wsPath := p.resolveMentionWorkspacePath(r.Context(), req.CascadeID, req.WorkspaceURI)

	var (
		pluginItems []ContextMentionItem
		ruleItems   []ContextMentionItem
		upItems     []ContextMentionItem
		wsItems     []ContextMentionItem
		convItems   []ContextMentionItem
		wg          sync.WaitGroup
	)
	wg.Add(5)
	go func() {
		defer wg.Done()
		pluginItems = p.collectPluginMentions(r.Context(), queryLower, 8)
	}()
	go func() {
		defer wg.Done()
		ruleItems = p.collectRuleMentions(r.Context(), wsPath, queryLower, 8)
	}()
	go func() {
		defer wg.Done()
		if port, _ := p.ActiveUpstream(); port > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 1800*time.Millisecond)
			body, status, err := p.callUpstreamRPC(ctx, "GetMatchingContextScopeItems", map[string]interface{}{
				"currentTrajectoryId": req.CascadeID,
				"query":               query,
			})
			cancel()
			if err == nil && status == http.StatusOK {
				var up struct {
					Items []struct {
						File *struct {
							AbsoluteURI string `json:"absoluteUri"`
						} `json:"file"`
						Directory *struct {
							AbsoluteURI string `json:"absoluteUri"`
						} `json:"directory"`
						Conversation *struct {
							ID    string `json:"id"`
							Title string `json:"title"`
						} `json:"conversation"`
					} `json:"items"`
				}
				if json.Unmarshal(body, &up) == nil {
					for _, item := range up.Items {
						if item.File != nil && item.File.AbsoluteURI != "" {
							fp := uriToFilePath(item.File.AbsoluteURI)
							upItems = append(upItems, ContextMentionItem{
								ID:        item.File.AbsoluteURI,
								Type:      "file",
								Group:     "files",
								Label:     filepath.Base(fp),
								Detail:    fp,
								Path:      fp,
								URI:       item.File.AbsoluteURI,
								ScopeItem: map[string]interface{}{"file": map[string]interface{}{"absoluteUri": item.File.AbsoluteURI}},
							})
						} else if item.Directory != nil && item.Directory.AbsoluteURI != "" {
							fp := uriToFilePath(item.Directory.AbsoluteURI)
							upItems = append(upItems, ContextMentionItem{
								ID:        item.Directory.AbsoluteURI,
								Type:      "directory",
								Group:     "files",
								Label:     filepath.Base(fp) + "/",
								Detail:    fp,
								Path:      fp,
								URI:       item.Directory.AbsoluteURI,
								ScopeItem: map[string]interface{}{"directory": map[string]interface{}{"absoluteUri": item.Directory.AbsoluteURI}},
							})
						} else if item.Conversation != nil && item.Conversation.ID != "" {
							upItems = append(upItems, ContextMentionItem{
								ID:        item.Conversation.ID,
								Type:      "conversation",
								Group:     "conversations",
								Label:     firstNonEmpty(item.Conversation.Title, item.Conversation.ID),
								Detail:    "历史会话",
								CascadeID: item.Conversation.ID,
								ScopeItem: map[string]interface{}{"conversation": map[string]interface{}{"id": item.Conversation.ID, "title": item.Conversation.Title}},
							})
						}
					}
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		if wsPath != "" {
			wsItems = scanWorkspaceMentions(r.Context(), wsPath, queryLower, 20)
		}
	}()
	go func() {
		defer wg.Done()
		if port, token := p.ActiveUpstream(); port > 0 {
			if recents, err := p.fetchRecentConversationSummaries(port, token); err == nil {
				for _, conv := range recents {
					if conv.ID == "" || conv.ID == req.CascadeID {
						continue
					}
					if !strings.Contains(strings.ToLower(conv.Title), queryLower) && !strings.Contains(strings.ToLower(conv.ID), queryLower) {
						continue
					}
					convItems = append(convItems, ContextMentionItem{
						ID:        conv.ID,
						Type:      "conversation",
						Group:     "conversations",
						Label:     firstNonEmpty(conv.Title, conv.ID),
						Detail:    "历史会话",
						CascadeID: conv.ID,
						ScopeItem: map[string]interface{}{"conversation": map[string]interface{}{"id": conv.ID, "title": conv.Title}},
					})
					if len(convItems) >= 8 {
						break
					}
				}
			}
		}
	}()
	wg.Wait()

	for _, it := range pluginItems {
		addResult(it)
	}
	for _, it := range ruleItems {
		addResult(it)
	}
	for _, it := range upItems {
		if it.Group == "files" {
			addResult(it)
		}
	}
	for _, it := range wsItems {
		addResult(it)
	}
	for _, it := range upItems {
		if it.Group == "conversations" {
			addResult(it)
		}
	}
	for _, it := range convItems {
		addResult(it)
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"mode":  "search",
		"items": results,
	})
}

func (p *Proxy) resolveMentionWorkspacePath(ctx context.Context, cascadeID, workspaceURI string) string {
	if workspaceURI != "" {
		if valid, err := validateWorkspaceDir(workspaceURI, true); err == nil {
			return valid
		}
		return ""
	}
	port, token := p.ActiveUpstream()
	if cascadeID != "" && port > 0 {
		if root, err := p.resolveCascadeRepo(ctx, cascadeID, port, token); err == nil && root != "" {
			if valid, vErr := validateWorkspaceDir(root, true); vErr == nil {
				return valid
			}
		}
		if raw, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cascadeID, port, token, 5*time.Second); err == nil && raw != nil {
			if len(raw.Trajectory.WorkspaceUris) > 0 {
				if valid, vErr := validateWorkspaceDir(raw.Trajectory.WorkspaceUris[0], true); vErr == nil {
					return valid
				}
			}
		}
	}
	return ""
}

func scanWorkspaceMentions(ctx context.Context, root, queryLower string, limit int) []ContextMentionItem {
	if root == "" || limit <= 0 {
		return nil
	}
	out := make([]ContextMentionItem, 0, limit)
	seen := make(map[string]bool)

	addPath := func(rel string, isDir bool) {
		if len(out) >= limit {
			return
		}
		rel = filepath.ToSlash(rel)
		if rel == "." || rel == "" {
			return
		}
		if queryLower != "" && !strings.Contains(strings.ToLower(rel), queryLower) {
			return
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		uri := filePathToURI(abs)
		if seen[uri] {
			return
		}
		seen[uri] = true
		if isDir {
			out = append(out, ContextMentionItem{
				ID:        uri,
				Type:      "directory",
				Group:     "files",
				Label:     filepath.Base(abs) + "/",
				Detail:    rel,
				Path:      abs,
				URI:       uri,
				ScopeItem: map[string]interface{}{"directory": map[string]interface{}{"absoluteUri": uri}},
			})
			return
		}
		out = append(out, ContextMentionItem{
			ID:        uri,
			Type:      "file",
			Group:     "files",
			Label:     filepath.Base(abs),
			Detail:    rel,
			Path:      abs,
			URI:       uri,
			ScopeItem: map[string]interface{}{"file": map[string]interface{}{"absoluteUri": uri}},
		})
	}

	// Fast path via `git ls-files` inside git repositories.
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		cmdCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
		cmd := procutil.HideWindow(exec.CommandContext(cmdCtx, "git", "-C", root, "ls-files", "-z"))
		outBytes, err := cmd.Output()
		cancel()
		if err == nil && len(outBytes) > 0 {
			dirSeen := make(map[string]bool)
			parts := bytes.Split(outBytes, []byte{0})
			var files []string
			for _, raw := range parts {
				if len(raw) == 0 {
					continue
				}
				rel := string(raw)
				rl := strings.ToLower(rel)
				if strings.Contains(rl, ".xcassets/") || strings.Contains(rl, ".imageset/") || strings.Contains(rl, ".appiconset/") {
					continue
				}
				files = append(files, rel)
				dir := filepath.ToSlash(filepath.Dir(rel))
				if dir != "." && !dirSeen[dir] {
					dirSeen[dir] = true
				}
			}
			// Deterministic sort for files: filename prefix match > filename contains > shallower depth > shorter path.
			sort.SliceStable(files, func(i, j int) bool {
				bi := strings.ToLower(filepath.Base(files[i]))
				bj := strings.ToLower(filepath.Base(files[j]))
				if queryLower != "" {
					pi := strings.HasPrefix(bi, queryLower)
					pj := strings.HasPrefix(bj, queryLower)
					if pi != pj {
						return pi
					}
					ci := strings.Contains(bi, queryLower)
					cj := strings.Contains(bj, queryLower)
					if ci != cj {
						return ci
					}
				}
				di := strings.Count(files[i], "/")
				dj := strings.Count(files[j], "/")
				if di != dj {
					return di < dj
				}
				if len(files[i]) != len(files[j]) {
					return len(files[i]) < len(files[j])
				}
				return files[i] < files[j]
			})
			// Deterministic sort for directories, filtering asset-bundle noise (.imageset/.xcassets/.appiconset).
			dirs := make([]string, 0, len(dirSeen))
			for d := range dirSeen {
				dl := strings.ToLower(d)
				if strings.Contains(dl, ".imageset") || strings.Contains(dl, ".xcassets") || strings.Contains(dl, ".appiconset") {
					continue
				}
				dirs = append(dirs, d)
			}
			sort.Slice(dirs, func(i, j int) bool {
				di := strings.Count(dirs[i], "/")
				dj := strings.Count(dirs[j], "/")
				if di != dj {
					return di < dj
				}
				if len(dirs[i]) != len(dirs[j]) {
					return len(dirs[i]) < len(dirs[j])
				}
				return dirs[i] < dirs[j]
			})
			// Prioritize files first (matching PC @search), then directories.
			for _, f := range files {
				if len(out) >= limit {
					break
				}
				addPath(f, false)
			}
			for _, d := range dirs {
				if len(out) >= limit {
					break
				}
				addPath(d, true)
			}
			return out
		}
	}

	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "build": true, ".gradle": true,
		"DerivedData": true, "dist": true, ".next": true, "__pycache__": true,
	}
	visited := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if len(out) >= limit || visited > 1500 {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || !IsSafeFilePath(path) {
				return filepath.SkipDir
			}
			if strings.Count(filepath.ToSlash(rel), "/") > 4 {
				return filepath.SkipDir
			}
		} else if !IsSafeFilePath(path) {
			return nil
		}
		visited++
		addPath(rel, d.IsDir())
		return nil
	})
	return out
}

// HandleCascadeFork forks an existing conversation from a step index, optionally in a new git worktree.
func (p *Proxy) HandleCascadeFork(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID      string `json:"cascadeId"`
		StepIndex      int    `json:"stepIndex"`
		CreateWorktree bool   `json:"createWorktree"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	if strings.TrimSpace(req.CascadeID) == "" {
		writeRPCError(w, http.StatusBadRequest, "缺少 cascadeId")
		return
	}
	if _, allowed := p.requireCascadeAccess(w, r, req.CascadeID); !allowed {
		return
	}

	target := "FORK_TARGET_CURRENT_WORKSPACE"
	if req.CreateWorktree {
		target = "FORK_TARGET_NEW_WORKTREE"
	}

	payload := map[string]interface{}{
		"sourceCascadeId":     req.CascadeID,
		"forkAtStepIndex":     req.StepIndex,
		"targetForkWorkspace": target,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(ctx, "ForkConversation", payload)
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, strings.TrimSpace(string(body)))
		return
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		writeRPCError(w, http.StatusBadGateway, "上游分叉响应解析失败")
		return
	}
	cid, _ := resp["newCascadeId"].(string)
	if cid == "" {
		cid, _ = resp["cascadeId"].(string)
	}
	if cid == "" {
		cid, _ = resp["cascade_id"].(string)
	}
	p.notifyStreamTouch(cid)
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"cascadeId": cid,
		"raw":       resp,
	})
}

// HandleWorktree manages Git worktrees via CreateWorktree / CheckoutWorktree / GetWorktreeDiff / DeleteWorktree.
func (p *Proxy) HandleWorktree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/gateway/worktree/")
	var req struct {
		RepoURI                   string `json:"repoUri"`
		WorkspacePath             string `json:"workspacePath"`
		BaseBranchName            string `json:"baseBranchName"`
		WorktreeName              string `json:"worktreeName"`
		WorktreeDirURI            string `json:"worktreeDirUri"`
		TargetWorkspaceURI        string `json:"targetWorkspaceUri"`
		DeleteWorktreeAfterCheck  bool   `json:"deleteWorktreeAfterCheckout"`
		StartSession              bool   `json:"startSession"`
		Prompt                    string `json:"prompt"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	if req.RepoURI == "" && req.WorkspacePath != "" {
		req.RepoURI = filePathToURI(req.WorkspacePath)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	switch action {
	case "create":
		if req.RepoURI == "" {
			writeRPCError(w, http.StatusBadRequest, "缺少 repoUri")
			return
		}
		validRepo, wsErr := validateWorkspaceDir(req.RepoURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		if _, allowed := p.requirePathAccess(w, r, validRepo); !allowed {
			return
		}
		req.RepoURI = filePathToURI(validRepo)
		if req.WorktreeName == "" {
			req.WorktreeName = fmt.Sprintf("mgy-%d", time.Now().Unix()%100000)
		} else if !validWorktreeNameRe.MatchString(req.WorktreeName) || req.WorktreeName == "." || req.WorktreeName == ".." {
			writeRPCError(w, http.StatusBadRequest, "无效的 worktree 名称")
			return
		}
		if req.BaseBranchName != "" && (!validBranchNameRe.MatchString(req.BaseBranchName) || strings.HasPrefix(req.BaseBranchName, "-")) {
			writeRPCError(w, http.StatusBadRequest, "无效的基准分支名称")
			return
		}
		payload := map[string]interface{}{
			"repoUri":        req.RepoURI,
			"baseBranchName": req.BaseBranchName,
			"worktreeName":   req.WorktreeName,
		}
		body, status, err := p.callUpstreamRPC(ctx, "CreateWorktree", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		var wt struct {
			WorktreeDirURI string `json:"worktreeDirUri"`
			WorktreeName   string `json:"worktreeName"`
		}
		_ = json.Unmarshal(body, &wt)
		cascadeID := ""
		if req.StartSession && wt.WorktreeDirURI != "" {
			cBody, cStatus, cErr := p.callUpstreamRPC(ctx, "StartCascade", map[string]interface{}{
				"workspaceUris": []string{wt.WorktreeDirURI},
			})
			if cErr == nil && cStatus == http.StatusOK {
				var started struct {
					CascadeID string `json:"cascadeId"`
				}
				if json.Unmarshal(cBody, &started) == nil {
					cascadeID = started.CascadeID
				}
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":             true,
			"worktreeDirUri": wt.WorktreeDirURI,
			"worktreeName":   firstNonEmpty(wt.WorktreeName, req.WorktreeName),
			"cascadeId":      cascadeID,
		})
	case "checkout":
		validWT, wsErr := validateWorkspaceDir(req.WorktreeDirURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		if _, allowed := p.requirePathAccess(w, r, validWT); !allowed {
			return
		}
		req.WorktreeDirURI = filePathToURI(validWT)
		if req.TargetWorkspaceURI != "" {
			validTarget, tErr := validateWorkspaceDir(req.TargetWorkspaceURI, true)
			if tErr != nil {
				writeRPCError(w, http.StatusForbidden, tErr.Error())
				return
			}
			if _, allowed := p.requirePathAccess(w, r, validTarget); !allowed {
				return
			}
			req.TargetWorkspaceURI = filePathToURI(validTarget)
		}
		body, status, err := p.callUpstreamRPC(ctx, "CheckoutWorktree", map[string]interface{}{
			"worktreeDirUri":              req.WorktreeDirURI,
			"targetWorkspaceUri":          req.TargetWorkspaceURI,
			"deleteWorktreeAfterCheckout": req.DeleteWorktreeAfterCheck,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "raw": json.RawMessage(body)})
	case "diff":
		validWT, wsErr := validateWorkspaceDir(req.WorktreeDirURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		if _, allowed := p.requirePathAccess(w, r, validWT); !allowed {
			return
		}
		req.WorktreeDirURI = filePathToURI(validWT)
		body, status, err := p.callUpstreamRPC(ctx, "GetWorktreeDiff", map[string]interface{}{
			"worktreeDirUri": req.WorktreeDirURI,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	case "delete":
		validWT, wsErr := validateWorkspaceDir(req.WorktreeDirURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		if _, allowed := p.requirePathAccess(w, r, validWT); !allowed {
			return
		}
		req.WorktreeDirURI = filePathToURI(validWT)
		body, status, err := p.callUpstreamRPC(ctx, "DeleteWorktree", map[string]interface{}{
			"worktreeDirUri": req.WorktreeDirURI,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

// HandleCreateProject registers a local folder path as an Antigravity workspace project
// using ResolveFolder + CreateProject RPC (falling back to local ~/.gemini/config/projects JSON if offline).
func (p *Proxy) HandleCreateProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path         string `json:"path"`
		Name         string `json:"name"`
		StartSession bool   `json:"startSession"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	cleanPath, err := normalizeLocalWorkspacePath(req.Path)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, wsErr := validateWorkspaceDir(cleanPath, true); wsErr != nil {
		writeRPCError(w, http.StatusForbidden, wsErr.Error())
		return
	}
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr != nil && !pr.IsAdmin() {
		if _, jErr := p.validateCreatePathForPrincipal(pr, cleanPath, false); jErr != nil {
			writePolicyForbidden(w, "project_root_forbidden", jErr.Error())
			return
		}
		// Under selected project mode, forbid attaching pre-existing non-empty folders outside user's allowlist.
		if pr.Permissions.ProjectMode == auth.ProjectModeSelected && !pr.CanAccessPath(auth.LocalNodeID, cleanPath) && !isDirEmpty(cleanPath) {
			writePolicyForbidden(w, "project_attach_forbidden", "指定项目模式下仅允许将允许根目录内新建的空目录或新克隆仓库创建为项目")
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	created, alreadyExists, statusCode, regErr := p.registerProjectFolder(ctx, cleanPath, req.Name)
	if regErr != nil {
		writeRPCError(w, statusCode, regErr.Error())
		return
	}
	p.autoGrantCreatedProject(pr, auth.LocalNodeID, created.Path)

	cascadeID := ""
	port, _ := p.ActiveUpstream()
	if req.StartSession && port > 0 {
		cascadeID = p.startCascadeForProject(ctx, created.ID, created.URI)
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":            true,
		"alreadyExists": alreadyExists,
		"project":       created,
		"cascadeId":     cascadeID,
	})
}

// registerProjectFolder ensures an existing local folder is registered in Antigravity's official project list
// (via CreateProject RPC when upstream is connected, or ~/.gemini/config/projects JSON when offline).
func (p *Proxy) registerProjectFolder(ctx context.Context, cleanPath, preferredName string) (ProjectItem, bool, int, error) {
	cleanPath = filepath.Clean(cleanPath)
	folderURI := normalizeURI(filePathToURI(cleanPath))
	if folderURI == "" {
		return ProjectItem{}, false, http.StatusBadRequest, fmt.Errorf("无法解析该路径的 URI")
	}

	name := strings.TrimSpace(preferredName)
	if name == "" {
		name = filepath.Base(cleanPath)
	}
	if name == "" || name == "/" || name == "\\" || name == "." {
		return ProjectItem{}, false, http.StatusBadRequest, fmt.Errorf("无效的文件夹名称")
	}

	// Avoid creating duplicate entries if this folder is already registered.
	if existing, err := p.GetProjects(); err == nil {
		for _, prj := range existing {
			if normalizeURI(prj.URI) == folderURI || (prj.Path != "" && filepath.Clean(prj.Path) == cleanPath) {
				return prj, true, http.StatusOK, nil
			}
		}
	}

	port, _ := p.ActiveUpstream()
	isGit, defaultBranch := p.detectProjectFolderType(ctx, port, cleanPath, folderURI)
	if isGit && defaultBranch == "" {
		defaultBranch = detectLocalGitBranch(ctx, cleanPath)
	}

	projectID := newUUIDv4()
	var resourceObj map[string]interface{}
	if isGit {
		resourceObj = map[string]interface{}{
			"gitFolder": map[string]interface{}{
				"folderUri":     folderURI,
				"defaultBranch": defaultBranch,
			},
		}
	} else {
		resourceObj = map[string]interface{}{
			"folderUri": folderURI,
		}
	}

	if port > 0 {
		payload := map[string]interface{}{
			"project": map[string]interface{}{
				"id":   projectID,
				"name": name,
				"projectResources": map[string]interface{}{
					"resources": []interface{}{resourceObj},
				},
				"isWorkspaceOnly": false,
				"settings":        map[string]interface{}{},
			},
		}
		body, status, err := p.callUpstreamRPC(ctx, "CreateProject", payload)
		if err != nil {
			return ProjectItem{}, false, status, err
		}
		if status != http.StatusOK {
			return ProjectItem{}, false, status, fmt.Errorf("%s", firstNonEmpty(strings.TrimSpace(string(body)), fmt.Sprintf("CreateProject failed (%d)", status)))
		}
	} else {
		if err := writeFallbackGeminiProjectFile(projectID, name, resourceObj); err != nil {
			return ProjectItem{}, false, http.StatusInternalServerError, fmt.Errorf("保存工作区配置失败: %w", err)
		}
	}

	p.invalidateProjectsCache()

	now := time.Now()
	created := ProjectItem{
		ID:          projectID,
		Name:        name,
		URI:         folderURI,
		Path:        cleanPath,
		IsWorkspace: false,
		LastActive:  &now,
	}
	return created, false, http.StatusOK, nil
}

func detectLocalGitBranch(ctx context.Context, repoDir string) string {
	bCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(bCtx, "git", "-C", repoDir, "rev-parse", "--abbrev-ref", "HEAD"))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return ""
	}
	return branch
}

func normalizeLocalWorkspacePath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, `"'`)
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("请输入电脑本地路径")
	}
	if strings.HasPrefix(p, "file://") {
		p = uriToPath(p)
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", fmt.Errorf("无法解析用户主目录 ~")
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("请输入绝对路径，例如 /Users/... 或 ~/...")
	}
	cleanPath := filepath.Clean(p)
	if isDriveRoot(cleanPath) {
		return "", fmt.Errorf("不能将系统根目录作为工作区")
	}
	fi, err := os.Stat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("本地路径不存在: %s", cleanPath)
		}
		return "", fmt.Errorf("无法访问该路径: %v", err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("该路径不是文件夹: %s", cleanPath)
	}
	return cleanPath, nil
}

func (p *Proxy) detectProjectFolderType(ctx context.Context, port int, cleanPath, folderURI string) (bool, string) {
	isGit := false
	defaultBranch := ""
	if port > 0 {
		rCtx, rCancel := context.WithTimeout(ctx, 3*time.Second)
		body, status, err := p.callUpstreamRPC(rCtx, "ResolveFolder", map[string]interface{}{
			"folderUri": folderURI,
		})
		rCancel()
		if err == nil && status == http.StatusOK {
			var resolved struct {
				ResourceType string `json:"resourceType"`
			}
			if json.Unmarshal(body, &resolved) == nil && resolved.ResourceType == "FOLDER_TYPE_GIT_FOLDER" {
				isGit = true
			}
		} else if _, statErr := os.Stat(filepath.Join(cleanPath, ".git")); statErr == nil {
			isGit = true
		}

		if isGit {
			gCtx, gCancel := context.WithTimeout(ctx, 2*time.Second)
			gBody, gStatus, gErr := p.callUpstreamRPC(gCtx, "GetRepoInfos", map[string]interface{}{
				"repoUris": []string{folderURI},
			})
			gCancel()
			if gErr == nil && gStatus == http.StatusOK {
				var repoResp struct {
					Repos []struct {
						Branches []struct {
							Name            string `json:"name"`
							IsCurrentBranch bool   `json:"isCurrentBranch"`
						} `json:"branches"`
					} `json:"repos"`
				}
				if json.Unmarshal(gBody, &repoResp) == nil && len(repoResp.Repos) > 0 {
					for _, b := range repoResp.Repos[0].Branches {
						if b.IsCurrentBranch && b.Name != "" {
							defaultBranch = b.Name
							break
						}
					}
				}
			}
		}
		return isGit, defaultBranch
	}

	if _, statErr := os.Stat(filepath.Join(cleanPath, ".git")); statErr == nil {
		isGit = true
	}
	return isGit, defaultBranch
}

func (p *Proxy) startCascadeForProject(ctx context.Context, projectID, folderURI string) string {
	payload := map[string]interface{}{}
	if projectID != "" {
		payload["source"] = "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT"
		payload["workspaceUris"] = []string{}
		payload["projectEnvConfig"] = map[string]interface{}{
			"projectId":                 projectID,
			"defaultProjectEnvironment": map[string]interface{}{},
		}
	} else {
		payload["source"] = "CORTEX_TRAJECTORY_SOURCE_INTERACTIVE_CASCADE"
		payload["workspaceUris"] = []string{folderURI}
	}
	cBody, cStatus, cErr := p.callUpstreamRPC(ctx, "StartCascade", payload)
	if cErr == nil && cStatus == http.StatusOK {
		var started struct {
			CascadeID string `json:"cascadeId"`
		}
		if json.Unmarshal(cBody, &started) == nil {
			return started.CascadeID
		}
	}
	return ""
}

func ensureProjectsDirReady(dir string) error {
	clean := filepath.Clean(dir)
	if err := os.MkdirAll(clean, 0o755); err == nil {
		return nil
	} else {
		// Handle symlinked dotfile directories (e.g. ~/.gemini/config -> dotfiles target not yet created)
		for cur := clean; cur != "/" && cur != "." && cur != filepath.Dir(cur); cur = filepath.Dir(cur) {
			lfi, lErr := os.Lstat(cur)
			if lErr == nil && (lfi.Mode()&os.ModeSymlink) != 0 {
				target, rErr := os.Readlink(cur)
				if rErr == nil && strings.TrimSpace(target) != "" {
					if !filepath.IsAbs(target) {
						target = filepath.Join(filepath.Dir(cur), target)
					}
					if mkErr := os.MkdirAll(target, 0o755); mkErr == nil {
						return os.MkdirAll(clean, 0o755)
					}
				}
			}
		}
		return err
	}
}

func writeFallbackGeminiProjectFile(projectID, name string, resourceObj map[string]interface{}) error {
	dirs := getGeminiConfigProjectsDirs()
	if len(dirs) == 0 {
		return fmt.Errorf("cannot resolve projects config directory")
	}
	var projDir string
	var lastErr error
	for _, cand := range dirs {
		c := filepath.Clean(cand)
		if err := ensureProjectsDirReady(c); err == nil {
			projDir = c
			lastErr = nil
			break
		} else {
			lastErr = err
		}
	}
	if projDir == "" {
		return lastErr
	}
	doc := map[string]interface{}{
		"id":   projectID,
		"name": name,
		"projectResources": map[string]interface{}{
			"resources": []interface{}{resourceObj},
		},
		"permissionGrants": map[string]interface{}{
			"v2Migrated": true,
		},
		"settings":        map[string]interface{}{},
		"isWorkspaceOnly": false,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(projDir, projectID+".json"), append(raw, '\n'), 0o644)
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
