package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var safeProjectIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func isSafeProjectConfigID(id string) bool {
	s := strings.TrimSpace(id)
	if s == "" || s == "outside-of-project" || strings.Contains(s, "..") {
		return false
	}
	return safeProjectIDRe.MatchString(s)
}

// Serialize offline replacements with deletes. Each file is a native project
// document, so never synthesize a replacement from the editable fields alone.
var offlineProjectMutationMu sync.Mutex

func decodeProjectDocument(raw []byte, projectID string) (map[string]any, error) {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !json.Valid(raw) || dec.Decode(&doc) != nil || doc == nil || doc["id"] != projectID {
		return nil, fmt.Errorf("项目配置损坏或项目 ID 不匹配")
	}
	return doc, nil
}

func findGeminiProjectConfigFile(projectID string) (string, map[string]any, error) {
	if !isSafeProjectConfigID(projectID) {
		return "", nil, fmt.Errorf("无效的项目 ID")
	}
	for _, dir := range getGeminiConfigProjectsDirs() {
		candidate := filepath.Join(dir, projectID+".json")
		raw, err := os.ReadFile(candidate)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		doc, err := decodeProjectDocument(raw, projectID)
		return candidate, doc, err
	}
	return "", nil, os.ErrNotExist
}

func writeGeminiProjectConfigMap(target string, doc map[string]any) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".project-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(raw, '\n')); err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}

func projectConfigError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		writeRPCError(w, http.StatusNotFound, "未找到该项目配置文件")
		return
	}
	writeRPCError(w, http.StatusConflict, fmt.Sprintf("无法读取原项目配置: %v", err))
}

func (p *Proxy) readProjectForUpdate(ctx context.Context, projectID string) (map[string]any, int, error) {
	body, status, err := p.callUpstreamRPC(ctx, "ReadProjects", map[string]any{"ids": []string{projectID}})
	if err != nil {
		return nil, status, err
	}
	if status != http.StatusOK {
		return nil, status, fmt.Errorf("读取项目失败 (%d)", status)
	}
	var response struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, http.StatusBadGateway, err
	}
	if len(response.Projects) == 0 {
		return nil, http.StatusNotFound, fmt.Errorf("未找到该项目")
	}
	for _, raw := range response.Projects {
		if doc, err := decodeProjectDocument(raw, projectID); err == nil {
			return doc, http.StatusOK, nil
		}
	}
	return nil, http.StatusBadGateway, fmt.Errorf("上游未返回匹配的项目配置")
}

// HandleUpdateProject handles POST /gateway/projects/update to rename an Antigravity project
// and update its bound source folders via UpdateProject RPC (falling back to local JSON config when offline).
func (p *Proxy) HandleUpdateProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		RootPaths []string `json:"rootPaths"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	projectID := strings.TrimSpace(req.ID)
	if !isSafeProjectConfigID(projectID) {
		writeRPCError(w, http.StatusBadRequest, "无效的项目 ID")
		return
	}

	cleanName := strings.TrimSpace(req.Name)
	if cleanName == "" {
		writeRPCError(w, http.StatusBadRequest, "项目名称不能为空")
		return
	}

	seen := make(map[string]bool, len(req.RootPaths))
	cleanPaths := make([]string, 0, len(req.RootPaths))
	for _, raw := range req.RootPaths {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		cp, err := normalizeLocalWorkspacePath(raw)
		if err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		if _, wsErr := validateWorkspaceDir(cp, true); wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		cp = filepath.Clean(cp)
		if seen[cp] {
			continue
		}
		seen[cp] = true
		cleanPaths = append(cleanPaths, cp)
	}
	if len(cleanPaths) == 0 {
		writeRPCError(w, http.StatusBadRequest, "至少需要保留一个有效的源文件夹")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	// Preserve existing project fields (permissionGrants, settings, archived, etc.) if present.
	port, _ := p.ActiveUpstream()
	var cfgFilePath string
	var doc map[string]any
	if port > 0 {
		loaded, status, err := p.readProjectForUpdate(ctx, projectID)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		doc = loaded
	} else {
		offlineProjectMutationMu.Lock()
		defer offlineProjectMutationMu.Unlock()
		var err error
		cfgFilePath, doc, err = findGeminiProjectConfigFile(projectID)
		if err != nil {
			projectConfigError(w, err)
			return
		}
	}
	// Keep native resource metadata, Git branch selection and uneditable resource kinds.
	container, _ := doc["projectResources"].(map[string]any)
	if container == nil {
		if doc["projectResources"] != nil {
			writeRPCError(w, http.StatusConflict, "无法识别项目资源配置")
			return
		}
		container = map[string]any{}
	}
	original, ok := container["resources"].([]any)
	if !ok && container["resources"] != nil {
		writeRPCError(w, http.StatusConflict, "无法识别项目资源列表")
		return
	}
	retained := map[string]any{}
	var other []any
	for _, old := range original {
		obj, _ := old.(map[string]any)
		uri, _ := obj["folderUri"].(string)
		if git, _ := obj["gitFolder"].(map[string]any); git != nil && uri == "" {
			uri, _ = git["folderUri"].(string)
		}
		if uri == "" || isRemoteURI(uri) {
			other = append(other, old)
			continue
		}
		retained[normalizeURI(uri)] = old
	}
	resources := make([]any, 0, len(cleanPaths)+len(other))
	for _, cp := range cleanPaths {
		folderURI := normalizeURI(filePathToURI(cp))
		if folderURI == "" {
			writeRPCError(w, http.StatusBadRequest, "无法解析该路径的 URI")
			return
		}
		if old, exists := retained[folderURI]; exists {
			resources = append(resources, old)
			continue
		}
		isGit, defaultBranch := p.detectProjectFolderType(ctx, port, cp, folderURI)
		if isGit && defaultBranch == "" {
			defaultBranch = detectLocalGitBranch(ctx, cp)
		}
		if isGit {
			gitObj := map[string]interface{}{
				"folderUri": folderURI,
			}
			if defaultBranch != "" {
				gitObj["defaultBranch"] = defaultBranch
			}
			resources = append(resources, map[string]interface{}{
				"gitFolder": gitObj,
			})
		} else {
			resources = append(resources, map[string]interface{}{
				"folderUri": folderURI,
			})
		}
	}

	doc["id"] = projectID
	doc["name"] = cleanName
	container["resources"] = append(resources, other...)
	doc["projectResources"] = container
	if ctx.Err() != nil {
		writeRPCError(w, http.StatusRequestTimeout, "更新项目超时")
		return
	}

	if port > 0 {
		body, status, rpcErr := p.callUpstreamRPC(ctx, "UpdateProject", map[string]interface{}{
			"project": doc,
		})
		if rpcErr != nil {
			writeRPCError(w, status, rpcErr.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, firstNonEmpty(strings.TrimSpace(string(body)), fmt.Sprintf("UpdateProject failed (%d)", status)))
			return
		}
	} else {
		if wErr := writeGeminiProjectConfigMap(cfgFilePath, doc); wErr != nil {
			writeRPCError(w, http.StatusInternalServerError, fmt.Sprintf("保存项目配置失败: %v", wErr))
			return
		}
	}

	p.invalidateProjectsCache()

	primaryPath := cleanPaths[0]
	primaryURI := normalizeURI(filePathToURI(primaryPath))
	now := time.Now()
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok": true,
		"project": ProjectItem{
			ID:         projectID,
			Name:       cleanName,
			URI:        primaryURI,
			Path:       primaryPath,
			RootPaths:  cleanPaths,
			LastActive: &now,
		},
	})
}

// HandleDeleteProject handles POST /gateway/projects/delete to remove an Antigravity project
// registration via DeleteProject RPC (falling back to removing only its config JSON when offline).
// Disk source folders are never deleted.
func (p *Proxy) HandleDeleteProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	projectID := strings.TrimSpace(req.ID)
	if !isSafeProjectConfigID(projectID) {
		writeRPCError(w, http.StatusBadRequest, "无效的项目 ID")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	port, _ := p.ActiveUpstream()
	if port > 0 {
		body, status, rpcErr := p.callUpstreamRPC(ctx, "DeleteProject", map[string]interface{}{
			"id": projectID,
		})
		if rpcErr != nil {
			writeRPCError(w, status, rpcErr.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, firstNonEmpty(strings.TrimSpace(string(body)), fmt.Sprintf("DeleteProject failed (%d)", status)))
			return
		}
	} else {
		offlineProjectMutationMu.Lock()
		defer offlineProjectMutationMu.Unlock()
		cfgFilePath, _, err := findGeminiProjectConfigFile(projectID)
		if err != nil {
			projectConfigError(w, err)
			return
		}
		if rmErr := os.Remove(cfgFilePath); rmErr != nil && !os.IsNotExist(rmErr) {
			writeRPCError(w, http.StatusInternalServerError, fmt.Sprintf("移除项目配置失败: %v", rmErr))
			return
		}
	}

	p.invalidateProjectsCache()
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok": true,
		"id": projectID,
	})
}
