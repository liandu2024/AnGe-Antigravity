package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"github.com/gorilla/websocket"
)

type wsTrackedStream struct {
	method            string
	reqProjectIDs     []string
	createdPaths      []string
	allowedSummaryIDs map[string]bool
	seenFirstFrame    bool
}

type wsClientEnvelope struct {
	StreamID  string                     `json:"streamId"`
	Type      string                     `json:"type"`
	Procedure string                     `json:"procedure"`
	Stream    bool                       `json:"stream"`
	Headers   map[string]json.RawMessage `json:"headers"`
	Payload   json.RawMessage            `json:"payload"`
}

type wsServerEnvelope struct {
	StreamID   string          `json:"streamId"`
	Type       string          `json:"type"`
	Payload    json.RawMessage `json:"payload,omitempty"`
	StatusCode int             `json:"statusCode,omitempty"`
	Error      json.RawMessage `json:"error,omitempty"`
}

// isNonLocalBackendRequested reports whether a JetboxSubscribeToSummaries or ProjectUpdatesStream
// request payload targets a non-local backend (Cloud=2, Enterprise=3, Remote Control=4).
func isNonLocalBackendRequested(payload []byte) bool {
	if len(bytes.TrimSpace(payload)) == 0 {
		return false
	}
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil || m == nil {
		return false
	}
	raw, ok := m["backend"]
	if !ok || raw == nil {
		return false
	}
	switch v := raw.(type) {
	case float64:
		return v != 0 && v != 1
	case string:
		s := strings.ToUpper(strings.TrimSpace(v))
		if s == "" || s == "0" || s == "1" || strings.HasSuffix(s, "UNSPECIFIED") || strings.HasSuffix(s, "LOCAL") {
			return false
		}
		return true
	default:
		return true
	}
}

// extractRequestedProjectIDs extracts the "ids" string slice from a ReadProjects request payload.
func extractRequestedProjectIDs(payload []byte) []string {
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if json.Unmarshal(payload, &req) != nil {
		return nil
	}
	return req.IDs
}

// extractWSRequestCascadeIDs extracts cascade/conversation IDs from a ConnectRPC JSON request payload.
func extractWSRequestCascadeIDs(method string, payload []byte) []string {
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil || m == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, k := range []string{"cascadeId", "conversationId", "rootCascadeId", "sourceCascadeId", "parentCascadeId"} {
		if v, ok := m[k].(string); ok {
			add(v)
		}
	}
	if method == "DeleteAgentMessage" {
		if v, ok := m["recipient"].(string); ok {
			add(v)
		}
	}
	for _, k := range []string{"cascadeIds", "conversationIds"} {
		if arr, ok := m[k].([]any); ok {
			for _, it := range arr {
				if v, ok := it.(string); ok {
					add(v)
				}
			}
		}
	}
	return out
}

// extractWSRequestPaths recursively collects path/URI strings from known workspace/file keys.
func extractWSRequestPaths(payload []byte) (paths []string, projectID string) {
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil, ""
	}
	var root any
	if json.Unmarshal(payload, &root) != nil {
		return nil, ""
	}
	seen := make(map[string]bool)
	addPath := func(raw string) {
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
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		if depth > 8 || v == nil {
			return
		}
		switch node := v.(type) {
		case map[string]any:
			for k, val := range node {
				lk := strings.ToLower(strings.TrimSpace(k))
				if lk == "projectid" {
					if s, ok := val.(string); ok && strings.TrimSpace(s) != "" && projectID == "" {
						projectID = strings.TrimSpace(s)
					}
					continue
				}
				switch lk {
				case "uri", "path", "folderuri", "fileuri", "directoryuri", "diruri",
					"workspaceuri", "repouri", "repopath", "rooturi", "rootpath",
					"cwd", "targeturi", "targetpath", "parentdir", "parentdiruri",
					"parentpath", "destinationpath", "destinationuri", "absoluteuri",
					"workspacefolderabsoluteuri":
					if s, ok := val.(string); ok {
						addPath(s)
					}
				case "uris", "paths", "workspaceuris", "folderuris", "rootpaths", "rooturis":
					if arr, ok := val.([]any); ok {
						for _, item := range arr {
							if s, ok := item.(string); ok {
								addPath(s)
							}
						}
					}
				default:
					walk(val, depth+1)
				}
			}
		case []any:
			for _, item := range node {
				walk(item, depth+1)
			}
		}
	}
	walk(root, 0)
	return paths, projectID
}

// isCascadeScopedRPC returns (isCascadeScoped, requireID) for an upstream ConnectRPC method.
func isCascadeScopedRPC(method string) (bool, bool) {
	switch method {
	case "GetCascadeTrajectory",
		"GetCascadeTrajectorySteps",
		"GetCascadeTrajectoryGeneratorMetadata",
		"GetCascadeTrajectoryExecutorMetadatas",
		"LoadTrajectory",
		"StreamCascadeReactiveUpdates",
		"GetTrajectoryTurns",
		"GetTrajectoryFileDiffs",
		"GetTurnDiff",
		"GetChapterTitles",
		"GetConversationMetadata",
		"GetArtifactSnapshots",
		"GetRevertPreview",
		"RevertToCascadeStep",
		"SendUserCascadeMessage",
		"CancelCascadeInvocation",
		"CancelCascadeSteps",
		"ForceStopCascadeTree",
		"DeleteCascadeTrajectory",
		"DeleteAgentMessage",
		"DeleteQueuedUserInputStep",
		"AcknowledgeCascadeCodeEdit",
		"AcknowledgeCodeActionStep",
		"ForkConversation",
		"UpdateConversationAnnotations",
		"SetCascadeTrajectoryMetadata",
		"HandleCascadeUserInteraction",
		"ResolveCascadeUserInteraction",
		"RegisterInteraction",
		"WaitForConversationFullyIdle",
		"SmartFocusConversation",
		"JetboxWriteSummary",
		"JetboxDeleteSummary":
		return true, true
	case "StreamAgentStateUpdates",
		"RequestAgentStatePageUpdate",
		"InitializeCascadePanelState":
		return true, false
	default:
		return false, false
	}
}

func isCeilingEnforcedRPC(method string) bool {
	switch method {
	case "SendUserCascadeMessage",
		"HandleCascadeUserInteraction",
		"ResolveCascadeUserInteraction",
		"RevertToCascadeStep":
		return true
	default:
		return false
	}
}

// isPathScopedRPC returns (isPathScoped, allowEmptyPaths) for an upstream ConnectRPC method.
func isPathScopedRPC(method string) (bool, bool) {
	switch method {
	case "ReadDir",
		"ReadFile",
		"StatUri",
		"WatchDirectory",
		"WatchVersionControlState",
		"GetChangelistStatus",
		"GetWorkspaceChangelists",
		"GetVersionControlFileContent",
		"SearchFiles",
		"SearchCode",
		"StreamSearchCode",
		"GetMatchingContextScopeItems",
		"ResolveContextUri",
		"ResolveFolder",
		"GetProjectTrustStatus",
		"ValidateProject":
		return true, false
	case "GetRepoInfos",
		"GetWorkspaceInfos",
		"GetAllRules",
		"GetAllWorkflows",
		"GetAllSkills",
		"GetAgentScripts":
		return true, true
	default:
		return false, false
	}
}

// filterSearchConversationsJSONPayload filters SearchConversations results by principal cascade ACL.
func (p *Proxy) filterSearchConversationsJSONPayload(pr *auth.Principal, body []byte) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(body) == 0 {
		return body
	}
	var raw map[string]any
	if json.Unmarshal(body, &raw) != nil {
		return []byte(`{"results":[]}`)
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		raw["results"] = []any{}
		if b, err := json.Marshal(raw); err == nil {
			return b
		}
		return []byte(`{"results":[]}`)
	}
	rawResults, ok := raw["results"].([]any)
	if !ok {
		return body
	}
	kept := make([]any, 0, len(rawResults))
	for _, item := range rawResults {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		cid, _ := m["cascadeId"].(string)
		if p.canPrincipalAccessCascadeID(pr, cid) {
			kept = append(kept, item)
		}
	}
	raw["results"] = kept
	if b, err := json.Marshal(raw); err == nil {
		return b
	}
	return body
}

// filterWorkspaceEntriesPayload filters GetWorkspaceInfos / GetRepoInfos responses to authorized paths.
func (p *Proxy) filterWorkspaceEntriesPayload(pr *auth.Principal, body []byte) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(body) == 0 {
		return body
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(body, &root) != nil {
		return []byte(`{}`)
	}
	for _, key := range []string{"workspaceInfos", "repoInfos", "repos", "workspaces"} {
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
			paths, pid := extractWSRequestPaths(itemRaw)
			allowed := false
			if pid != "" && p.canPrincipalAccessProjectID(pr, pid) {
				allowed = true
			}
			for _, fp := range paths {
				if p.canPrincipalAccessFilePath(pr, fp) || (isRemoteURI(fp) && pr.CanAccessProject(auth.LocalNodeID, "", fp, nil)) {
					allowed = true
					break
				}
			}
			if allowed {
				kept = append(kept, itemRaw)
			}
		}
		if enc, err := json.Marshal(kept); err == nil {
			root[key] = json.RawMessage(enc)
		}
	}
	out, err := json.Marshal(root)
	if err != nil {
		return []byte(`{}`)
	}
	return out
}

// filterAllCascadeTrajectoriesJSONPayload filters GetAllCascadeTrajectories JSON payload by principal ACL.
func (p *Proxy) filterAllCascadeTrajectoriesJSONPayload(pr *auth.Principal, body []byte) []byte {
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll || len(body) == 0 {
		return body
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(body, &root) != nil {
		return []byte(`{"trajectorySummaries":{}}`)
	}
	sumRaw, ok := root["trajectorySummaries"]
	if !ok {
		return body
	}
	if pr.Permissions.ProjectMode == auth.ProjectModeNone {
		root["trajectorySummaries"] = json.RawMessage(`{}`)
		if out, err := json.Marshal(root); err == nil {
			return out
		}
		return []byte(`{"trajectorySummaries":{}}`)
	}
	var sumMap map[string]map[string]interface{}
	if json.Unmarshal(sumRaw, &sumMap) != nil {
		root["trajectorySummaries"] = json.RawMessage(`{}`)
		if out, err := json.Marshal(root); err == nil {
			return out
		}
		return []byte(`{"trajectorySummaries":{}}`)
	}
	filterRawSummariesForPrincipalWithProxy(p, pr, sumMap)
	if enc, err := json.Marshal(sumMap); err == nil {
		root["trajectorySummaries"] = json.RawMessage(enc)
	}
	if out, err := json.Marshal(root); err == nil {
		return out
	}
	return []byte(`{"trajectorySummaries":{}}`)
}

// warmUnknownProjectIDsForACL queries upstream ReadProjects once for any project IDs not yet
// present in local Gemini config or cached ReadProjects, so ListProjects / ProjectUpdatesStream
// filtering works accurately even on fresh startups or mock upstreams.
func (p *Proxy) warmUnknownProjectIDsForACL(ctx context.Context, ids []string) {
	if p == nil || len(ids) == 0 {
		return
	}
	var missing []string
	seen := make(map[string]bool)
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || id == "outside-of-project" || seen[id] {
			continue
		}
		seen[id] = true
		paths, isSidecar := resolveLocalProjectACLInfo(p, id)
		if !isSidecar && len(paths) == 0 {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	respBody, status, err := p.callUpstreamRPC(rpcCtx, "ReadProjects", map[string]any{"ids": missing})
	if err != nil || status != http.StatusOK || len(respBody) == 0 {
		return
	}
	p.mergeReadProjectsRespCache(respBody)
}

// mergeReadProjectsRespCache merges newly observed projects from an upstream ReadProjects response
// into p.lastReadProjectsResp without losing previously observed entries.
func (p *Proxy) mergeReadProjectsRespCache(respBytes []byte) {
	if p == nil || len(respBytes) == 0 {
		return
	}
	var incoming struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if json.Unmarshal(respBytes, &incoming) != nil || len(incoming.Projects) == 0 {
		return
	}
	p.projectsCacheMu.Lock()
	defer p.projectsCacheMu.Unlock()
	if len(p.lastReadProjectsResp) == 0 {
		cp := make([]byte, len(respBytes))
		copy(cp, respBytes)
		p.lastReadProjectsResp = cp
		return
	}
	var existing struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if json.Unmarshal(p.lastReadProjectsResp, &existing) != nil {
		cp := make([]byte, len(respBytes))
		copy(cp, respBytes)
		p.lastReadProjectsResp = cp
		return
	}
	byID := make(map[string]json.RawMessage, len(existing.Projects)+len(incoming.Projects))
	order := make([]string, 0, len(existing.Projects)+len(incoming.Projects))
	addRaw := func(raw json.RawMessage) {
		var hdr struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &hdr) != nil || strings.TrimSpace(hdr.ID) == "" {
			return
		}
		id := strings.TrimSpace(hdr.ID)
		if _, exists := byID[id]; !exists {
			order = append(order, id)
		}
		byID[id] = raw
	}
	for _, item := range existing.Projects {
		addRaw(item)
	}
	for _, item := range incoming.Projects {
		addRaw(item)
	}
	merged := make([]json.RawMessage, 0, len(order))
	for _, id := range order {
		merged = append(merged, byID[id])
	}
	if enc, err := json.Marshal(map[string]any{"projects": merged}); err == nil {
		p.lastReadProjectsResp = enc
	}
}

// validateUpdateAnnotationsForPrincipal enforces cascade access, permission preset ceiling, and target
// project move ACL on UpdateConversationAnnotations / SetCascadeTrajectoryMetadata payloads.
func (p *Proxy) validateUpdateAnnotationsForPrincipal(ctx context.Context, pr *auth.Principal, payload []byte) (string, bool) {
	var req struct {
		CascadeIDs  []string `json:"cascadeIds"`
		CascadeID   string   `json:"cascadeId"`
		Annotations struct {
			PermissionPreset *string `json:"permissionPreset,omitempty"`
			ProjectID        *string `json:"projectId,omitempty"`
		} `json:"annotations"`
	}
	if json.Unmarshal(payload, &req) != nil {
		return "无效的会话属性修改请求", false
	}
	allIDs := req.CascadeIDs
	if len(allIDs) == 0 && strings.TrimSpace(req.CascadeID) != "" {
		allIDs = []string{strings.TrimSpace(req.CascadeID)}
	}
	if len(allIDs) == 0 {
		return "缺少会话 ID", false
	}
	for _, cid := range allIDs {
		if cid != "" && !p.canPrincipalAccessCascadeID(pr, cid) {
			return "当前账号无权修改该会话属性", false
		}
	}
	if req.Annotations.PermissionPreset != nil {
		reqPreset := strings.TrimSpace(*req.Annotations.PermissionPreset)
		if reqPreset == "" {
			globalState := p.resolveGlobalPermissionState(ctx)
			if pr.AntigravityPresetExceedsCeiling(globalState.Mode) {
				return "宿主默认权限高于你的账号上限，无法恢复继承默认权限", false
			}
		} else if pr.AntigravityPresetExceedsCeiling(reqPreset) {
			return "请求的权限档位超过管理员为当前账号设置的 Antigravity 权限上限", false
		}
		for _, cid := range allIDs {
			if cid == "" {
				continue
			}
			if curOverride := p.resolveCascadeOverrideMode(ctx, cid); curOverride != "" && pr.AntigravityPresetExceedsCeiling(curOverride) {
				return "该会话由更高权限用户配置，当前账号无法降级或修改其权限", false
			}
		}
	}
	if req.Annotations.ProjectID != nil {
		targetPID := strings.TrimSpace(*req.Annotations.ProjectID)
		if ov, err := p.resolveMoveTargetProject(targetPID, ""); err == nil {
			var targetURIs []string
			if ov.WorkspaceURI != "" {
				targetURIs = []string{ov.WorkspaceURI}
			}
			if !canPrincipalAccessCascadeMetaWithProxy(p, pr, auth.LocalNodeID, ov.ProjectID, targetURIs) {
				return "当前账号无权将会话移入目标项目", false
			}
		} else if !p.canPrincipalAccessProjectID(pr, targetPID) {
			return "当前账号无权将会话移入目标项目", false
		}
	}
	return "", true
}

// handleScopedNonAdminWebSocket enforces the full v2.0.0 RBAC Policy Gate and response filtering on
// /connect-websocket for non-admin sessions while preserving attachment expansion, roaming drafts,
// FILE_TYPE_ normalization, and heartbeat behavior.
func (p *Proxy) handleScopedNonAdminWebSocket(clientConn, upstreamConn *websocket.Conn, r *http.Request, initialPr *auth.Principal) {
	const wsTimeout = 60 * time.Second
	const maxWSMessageSize = 32 * 1024 * 1024
	const wsWriteChunkTimeout = 10 * time.Second

	clientConn.SetReadLimit(maxWSMessageSize)
	clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
	clientConn.SetPongHandler(func(string) error {
		clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
		return nil
	})
	upstreamConn.SetReadLimit(maxWSMessageSize)
	upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))
	upstreamConn.SetPongHandler(func(string) error {
		upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))
		return nil
	})

	stopHeartbeat := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopHeartbeat)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				_ = clientConn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
				_ = upstreamConn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
			}
		}
	}()

	var (
		clientWriteMu   sync.Mutex
		upstreamWriteMu sync.Mutex
		streamsMu       sync.Mutex
		activeStreams   = make(map[string]*wsTrackedStream)
		pendingMu       sync.Mutex
		pendingSends    = make(map[string]struct {
			cascadeID     string
			payloadHead   []byte
			preSnap       PreSendDraftSnapshot
			preserveDraft bool
			stagedPayload map[string]interface{}
		})
	)

	writeClientJSON := func(v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		clientWriteMu.Lock()
		defer clientWriteMu.Unlock()
		_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
		return clientConn.WriteMessage(websocket.TextMessage, raw)
	}
	writeClientRaw := func(msgType int, data []byte) error {
		clientWriteMu.Lock()
		defer clientWriteMu.Unlock()
		_ = clientConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
		return clientConn.WriteMessage(msgType, data)
	}
	writeUpstreamRaw := func(msgType int, data []byte) error {
		upstreamWriteMu.Lock()
		defer upstreamWriteMu.Unlock()
		_ = upstreamConn.SetWriteDeadline(time.Now().Add(wsWriteChunkTimeout))
		return upstreamConn.WriteMessage(msgType, data)
	}
	sendDenied := func(streamID, method, msg string) error {
		slog.Warn("[WS-Policy] Denied non-admin RPC over /connect-websocket", "method", method, "reason", msg)
		if streamID == "" {
			return nil
		}
		return writeClientJSON(map[string]any{
			"streamId":   streamID,
			"type":       "end",
			"statusCode": http.StatusForbidden,
			"error": map[string]any{
				"code":    "permission_denied",
				"message": msg,
			},
		})
	}
	sendSyntheticDataOnly := func(streamID string, payload any) error {
		return writeClientJSON(map[string]any{
			"streamId": streamID,
			"type":     "data",
			"payload":  payload,
		})
	}
	sendSyntheticOK := func(streamID string, payload any) error {
		if err := writeClientJSON(map[string]any{
			"streamId": streamID,
			"type":     "data",
			"payload":  payload,
		}); err != nil {
			return err
		}
		return writeClientJSON(map[string]any{
			"streamId":   streamID,
			"type":       "end",
			"statusCode": http.StatusOK,
		})
	}

	resolveLive := func() (*auth.Principal, bool) {
		livePr, ok := p.resolveLivePrincipal(r)
		if !ok {
			return nil, false
		}
		if livePr == nil {
			livePr = initialPr
		}
		if livePr != nil && !livePr.IsAdmin() && !livePr.CanAccessPlatform(auth.EngineAntigravity) {
			return nil, false
		}
		return livePr, true
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// Pump 1: Client -> Upstream (JSON policy-gated)
	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			msgType, rawMsg, err := clientConn.ReadMessage()
			if err != nil {
				break
			}
			clientConn.SetReadDeadline(time.Now().Add(wsTimeout))

			// Non-admin /connect-websocket only permits JSON text frames; reject opaque binary frames fail-closed.
			if msgType != websocket.TextMessage {
				slog.Warn("[WS-Policy] Rejected non-text frame from non-admin client")
				break
			}

			livePr, okPr := resolveLive()
			if !okPr {
				break
			}

			var env wsClientEnvelope
			if json.Unmarshal(rawMsg, &env) != nil {
				slog.Warn("[WS-Policy] Rejected malformed JSON frame from non-admin client")
				break
			}

			switch env.Type {
			case "ping", "pong":
				if err := writeUpstreamRaw(websocket.TextMessage, rawMsg); err != nil {
					return
				}
				continue
			case "cancel":
				streamsMu.Lock()
				delete(activeStreams, env.StreamID)
				streamsMu.Unlock()
				if err := writeUpstreamRaw(websocket.TextMessage, rawMsg); err != nil {
					return
				}
				continue
			case "start":
				// Fall through to policy checks below.
			default:
				if env.StreamID != "" {
					_ = sendDenied(env.StreamID, env.Type, "不支持的 WebSocket 帧类型")
				}
				continue
			}

			method := extractRPCMethodName(env.Procedure)
			if method == "" {
				if err := sendDenied(env.StreamID, method, "无效的上游接口"); err != nil {
					return
				}
				continue
			}

			// Host-global admin streams & queries: return empty safe payloads for non-admins BEFORE
			// allowlist/upstream forwarding so the desktop frontend initializes cleanly without retry
			// storms, 403 console noise, or leaking host plugins/MCP/sidecars/terminals/triggers.
			if livePr != nil && !livePr.IsAdmin() {
				switch method {
				case "SubscribeToSidecars":
					if err := sendSyntheticDataOnly(env.StreamID, map[string]any{"sidecars": []any{}}); err != nil {
						return
					}
					continue
				case "SubscribeToPlugins":
					if err := sendSyntheticDataOnly(env.StreamID, map[string]any{"plugins": []any{}}); err != nil {
						return
					}
					continue
				case "SubscribeToMcpServerStates":
					if err := sendSyntheticDataOnly(env.StreamID, map[string]any{"states": []any{}}); err != nil {
						return
					}
					continue
				case "SubscribeToRemoteControlLocations":
					if err := sendSyntheticDataOnly(env.StreamID, map[string]any{"locations": []any{}}); err != nil {
						return
					}
					continue
				case "SubscribeToAgentBrowserRequests":
					if err := sendSyntheticDataOnly(env.StreamID, map[string]any{}); err != nil {
						return
					}
					continue
				case "GetSidecars":
					if err := sendSyntheticOK(env.StreamID, map[string]any{"sidecars": []any{}}); err != nil {
						return
					}
					continue
				case "GetAllPlugins":
					if err := sendSyntheticOK(env.StreamID, map[string]any{"plugins": []any{}}); err != nil {
						return
					}
					continue
				case "GetMcpServerStates":
					if err := sendSyntheticOK(env.StreamID, map[string]any{"states": []any{}}); err != nil {
						return
					}
					continue
				case "GetRemoteUserCredentialsConfig", "ListAgentRemoteSessions", "GetAgentRemoteSessionUnreadStates", "ListLocalMachines",
					"ListRemotePlugins", "ListMcpPrompts", "GetCustomizationStates", "ListTerminals", "ListTriggerOptions", "ListTriggers":
					if err := sendSyntheticOK(env.StreamID, map[string]any{}); err != nil {
						return
					}
					continue
				}
			}

			if !allowedNonAdminConnectRPCMethods[method] {
				if err := sendDenied(env.StreamID, method, "该上游接口未对普通用户开放: "+method); err != nil {
					return
				}
				continue
			}

			// Suppress host-owner Cloud / Enterprise / Remote Control backends for scoped non-admins.
			if livePr != nil && !livePr.IsAdmin() && livePr.Permissions.ProjectMode != auth.ProjectModeAll {
				if method == "JetboxSubscribeToSummaries" && isNonLocalBackendRequested(env.Payload) {
					if err := sendSyntheticOK(env.StreamID, map[string]any{"updates": map[string]any{}}); err != nil {
						return
					}
					continue
				}
				if method == "ProjectUpdatesStream" && isNonLocalBackendRequested(env.Payload) {
					if err := sendSyntheticOK(env.StreamID, map[string]any{"projectList": map[string]any{"projectIds": []string{}}}); err != nil {
						return
					}
					continue
				}
			}

			tracked := &wsTrackedStream{method: method}

			if livePr != nil && !livePr.IsAdmin() {
				// 1. ReadProject (singular)
				if method == "ReadProject" {
					var req struct {
						ID string `json:"id"`
					}
					_ = json.Unmarshal(env.Payload, &req)
					if !p.canPrincipalAccessProjectID(livePr, req.ID) {
						if err := sendSyntheticOK(env.StreamID, map[string]any{"notFoundOnDisk": true}); err != nil {
							return
						}
						continue
					}
				}

				// 2. ReadProjects (batch)
				if method == "ReadProjects" {
					tracked.reqProjectIDs = extractRequestedProjectIDs(env.Payload)
				}

				// 3. StartCascade
				if method == "StartCascade" {
					var startReq map[string]any
					var targetPID string
					var targetURIs []string
					if json.Unmarshal(env.Payload, &startReq) == nil && startReq != nil {
						if pid, ok := startReq["projectId"].(string); ok {
							targetPID = strings.TrimSpace(pid)
						}
						if cfg, ok := startReq["projectEnvConfig"].(map[string]any); ok && cfg != nil {
							if pid, ok := cfg["projectId"].(string); ok && strings.TrimSpace(pid) != "" {
								targetPID = strings.TrimSpace(pid)
							}
						}
						if wsRaw, ok := startReq["workspaceUris"].([]any); ok {
							for _, u := range wsRaw {
								if s, ok := u.(string); ok && strings.TrimSpace(s) != "" {
									targetURIs = append(targetURIs, strings.TrimSpace(s))
								}
							}
						}
					}
					if targetPID == "" && len(targetURIs) == 0 {
						targetPID = "outside-of-project"
					}
					if !canPrincipalAccessCascadeMetaWithProxy(p, livePr, auth.LocalNodeID, targetPID, targetURIs) {
						if err := sendDenied(env.StreamID, method, "当前账号无权在该项目下新建会话"); err != nil {
							return
						}
						continue
					}
				}

				// 4. CreateProject / CreateDirectory / CloneGitHubRepo
				if method == "CreateProject" || method == "CreateDirectory" || method == "CloneGitHubRepo" {
					if !livePr.CanCreateProject() {
						if err := sendDenied(env.StreamID, method, "当前账号未开通新建项目权限"); err != nil {
							return
						}
						continue
					}
					reqPaths, _ := extractWSRequestPaths(env.Payload)
					if len(reqPaths) == 0 {
						if err := sendDenied(env.StreamID, method, "缺少合法的目标项目路径"); err != nil {
							return
						}
						continue
					}
					validated := make([]string, 0, len(reqPaths))
					deniedMsg := ""
					for _, rp := range reqPaths {
						if isRemoteURI(rp) {
							deniedMsg = "普通用户不允许创建远程目录或项目"
							break
						}
						cleanPath, vErr := p.validateCreatePathForPrincipal(livePr, rp, false)
						if vErr != nil {
							deniedMsg = "目标路径不在管理员允许的新建项目根目录下"
							break
						}
						validated = append(validated, cleanPath)
					}
					if deniedMsg != "" {
						if err := sendDenied(env.StreamID, method, deniedMsg); err != nil {
							return
						}
						continue
					}
					tracked.createdPaths = validated
				}

				// 5. Cascade-scoped RPCs
				if isCascade, reqID := isCascadeScopedRPC(method); isCascade {
					if method == "UpdateConversationAnnotations" || method == "SetCascadeTrajectoryMetadata" {
						if denyMsg, ok := p.validateUpdateAnnotationsForPrincipal(r.Context(), livePr, env.Payload); !ok {
							if err := sendDenied(env.StreamID, method, denyMsg); err != nil {
								return
							}
							continue
						}
					} else {
						cids := extractWSRequestCascadeIDs(method, env.Payload)
						if reqID && len(cids) == 0 {
							if err := sendDenied(env.StreamID, method, "缺少会话 ID，无法校验项目权限"); err != nil {
								return
							}
							continue
						}
						deniedMsg := ""
						for _, cid := range cids {
							if !p.canPrincipalAccessCascadeID(livePr, cid) {
								deniedMsg = "当前账号无权访问该会话所属项目"
								break
							}
							if isCeilingEnforcedRPC(method) {
								if st, msg := p.ensureCascadeCeilingForPrincipal(r.Context(), livePr, cid); st != 0 {
									deniedMsg = msg
									break
								}
							}
						}
						if deniedMsg != "" {
							if err := sendDenied(env.StreamID, method, deniedMsg); err != nil {
								return
							}
							continue
						}
					}
				}

				// 6. Path / URI / Workspace-scoped RPCs
				if isPathScoped, allowEmpty := isPathScopedRPC(method); isPathScoped && livePr.Permissions.ProjectMode != auth.ProjectModeAll {
					reqPaths, reqPID := extractWSRequestPaths(env.Payload)
					if livePr.Permissions.ProjectMode == auth.ProjectModeNone {
						if allowEmpty {
							if err := sendSyntheticOK(env.StreamID, map[string]any{}); err != nil {
								return
							}
							continue
						}
						if err := sendDenied(env.StreamID, method, "当前账号尚未分配任何项目访问权限"); err != nil {
							return
						}
						continue
					}
					if len(reqPaths) == 0 && reqPID == "" {
						if !allowEmpty {
							if err := sendDenied(env.StreamID, method, "缺少目标项目路径，已拒绝访问"); err != nil {
								return
							}
							continue
						}
					} else {
						denied := false
						if reqPID != "" && !p.canPrincipalAccessProjectID(livePr, reqPID) {
							denied = true
						}
						for _, fp := range reqPaths {
							if isRemoteURI(fp) {
								if !livePr.CanAccessProject(auth.LocalNodeID, "", fp, nil) {
									denied = true
									break
								}
							} else if !p.canPrincipalAccessFilePath(livePr, fp) {
								denied = true
								break
							}
						}
						if denied {
							if err := sendDenied(env.StreamID, method, "当前账号无权访问该目录或项目"); err != nil {
								return
							}
							continue
						}
					}
				}
			}

			// Strip private gateway headers and expand attachments on SendUserCascadeMessage.
			outMsg := stripPrivateMgyWSHeaders(rawMsg)
			var stagedCleanup map[string]interface{}
			var scanPayload []byte
			var sentCascadeID string
			if method == "SendUserCascadeMessage" {
				if cids := extractWSRequestCascadeIDs(method, env.Payload); len(cids) > 0 {
					sentCascadeID = cids[0]
				}
				if wsPrefixNeedsAttachmentRewrite(rawMsg) {
					rwOut, rwScan, rwStaged, _, rwCID, attCount, rwErr := rewriteWSFrameAttachments(rawMsg)
					if rwErr != nil {
						if err := writeClientJSON(map[string]any{
							"streamId":   env.StreamID,
							"type":       "end",
							"statusCode": http.StatusBadRequest,
							"error": map[string]any{
								"code":    "invalid_argument",
								"message": rwErr.Error(),
							},
						}); err != nil {
							return
						}
						continue
					}
					if attCount > 0 {
						slog.Info("[WS-Policy] Expanded gateway attachments for SendUserCascadeMessage",
							"cascadeId", shortCascadeID(firstNonEmpty(rwCID, sentCascadeID)),
							"attachments", attCount)
					}
					outMsg = rwOut
					scanPayload = rwScan
					stagedCleanup = rwStaged
					if rwCID != "" {
						sentCascadeID = rwCID
					}
				} else {
					scanPayload = rawMsg
				}
			}

			// Register stream BEFORE forwarding upstream so fast loopback responses always find it.
			if env.StreamID != "" {
				streamsMu.Lock()
				activeStreams[env.StreamID] = tracked
				streamsMu.Unlock()
			}
			if method == "SendUserCascadeMessage" && env.StreamID != "" && sentCascadeID != "" {
				extraScope := firstNonEmpty(extractWSHeaderValue(env.Headers, HeaderMgyDraftScope), extractJSONStringField(scanPayload, "draftScopeKey"))
				sentText := extractSentTextFromJSONPayload(scanPayload)
				preserve := isPreservedToolCommandText(sentText) ||
					extractWSHeaderValue(env.Headers, HeaderMgyDraftPreserveDraft) == "1" ||
					extractWSHeaderValue(env.Headers, "X-Mgy-Preserve-Draft") == "1"
				var preSnap PreSendDraftSnapshot
				if preserve {
					p.ProtectDraftForPreservedToolOp(sentCascadeID, extraScope, time.Now().UnixMilli())
				} else if len(env.Payload) > 0 {
					baseRevRaw := extractWSHeaderValue(env.Headers, HeaderMgyDraftBaseRev)
					rev, revErr := strconv.ParseUint(baseRevRaw, 10, 64)
					excl := extractWSHeaderValue(env.Headers, HeaderMgyDraftExclusiveScope) == "1"
					originWriter := extractWSHeaderValue(env.Headers, HeaderMgyDraftOriginWriter)
					preSnap = p.CapturePreSendDraftSnapshotForNode(p.sendTargetNodeScope(r), sentCascadeID, extraScope,
						excl, rev, baseRevRaw != "" && revErr == nil, originWriter)
					if hasWSHeaderCI(env.Headers, HeaderMgyDraftSentAttachments) {
						preSnap.SentAttachmentIDs = ParseSentAttachmentIDsHeader(extractWSHeaderValue(env.Headers, HeaderMgyDraftSentAttachments))
						preSnap.HasSentAttachmentIDs = true
					}
					if syncedHash := strings.ToLower(strings.TrimSpace(extractWSHeaderValue(env.Headers, HeaderMgyDraftSyncedTextHash))); syncedHash != "" {
						preSnap.SyncedTextHash = syncedHash
					}
					if preSeqRaw := extractWSHeaderValue(env.Headers, HeaderMgyDraftPreSubmitSeq); preSeqRaw != "" {
						if parsedSeq, seqErr := strconv.ParseUint(preSeqRaw, 10, 64); seqErr == nil && parsedSeq > 0 {
							preSnap.PreSubmitMaxClientSeq = parsedSeq
						}
					}
				}
				pendingMu.Lock()
				pendingSends[env.StreamID] = struct {
					cascadeID     string
					payloadHead   []byte
					preSnap       PreSendDraftSnapshot
					preserveDraft bool
					stagedPayload map[string]interface{}
				}{
					cascadeID:     sentCascadeID,
					payloadHead:   append([]byte(nil), env.Payload...),
					preSnap:       preSnap,
					preserveDraft: preserve,
					stagedPayload: stagedCleanup,
				}
				pendingMu.Unlock()
			}

			if err := writeUpstreamRaw(websocket.TextMessage, outMsg); err != nil {
				if stagedCleanup != nil {
					cleanupStagedMediaPaths(stagedCleanup)
				}
				if env.StreamID != "" {
					streamsMu.Lock()
					delete(activeStreams, env.StreamID)
					streamsMu.Unlock()
					pendingMu.Lock()
					delete(pendingSends, env.StreamID)
					pendingMu.Unlock()
				}
				return
			}
		}
	}()

	// Pump 2: Upstream -> Client (response filtering by tracked stream method)
	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			msgType, rawMsg, err := upstreamConn.ReadMessage()
			if err != nil {
				break
			}
			upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))

			if msgType != websocket.TextMessage {
				if err := writeClientRaw(msgType, rawMsg); err != nil {
					return
				}
				continue
			}

			livePr, okPr := resolveLive()
			if !okPr {
				break
			}

			var env wsServerEnvelope
			if json.Unmarshal(rawMsg, &env) != nil || env.StreamID == "" {
				out := rawMsg
				if bytes.Contains(out, []byte("FILE_TYPE_")) {
					out = normalizeFileTypes(out)
				}
				if err := writeClientRaw(websocket.TextMessage, out); err != nil {
					return
				}
				continue
			}

			if env.Type == "end" {
				streamsMu.Lock()
				delete(activeStreams, env.StreamID)
				streamsMu.Unlock()

				pendingMu.Lock()
				ps, hasPending := pendingSends[env.StreamID]
				if hasPending {
					delete(pendingSends, env.StreamID)
				}
				pendingMu.Unlock()
				if hasPending {
					info := inspectUpstreamWSFrame(msgType, rawMsg)
					if info.isErr {
						if ps.stagedPayload != nil {
							cleanupStagedMediaPaths(ps.stagedPayload)
						}
					} else if ps.preserveDraft {
						p.ProtectDraftForPreservedToolOp(ps.cascadeID, "", time.Now().UnixMilli())
					} else {
						p.MarkDraftSentFromWS(ps.preSnap, ps.payloadHead)
					}
				}

				if err := writeClientRaw(websocket.TextMessage, rawMsg); err != nil {
					return
				}
				continue
			}

			if env.Type != "data" {
				if err := writeClientRaw(websocket.TextMessage, rawMsg); err != nil {
					return
				}
				continue
			}

			streamsMu.Lock()
			st := activeStreams[env.StreamID]
			streamsMu.Unlock()

			if st == nil || livePr == nil || livePr.IsAdmin() {
				out := rawMsg
				if bytes.Contains(out, []byte("FILE_TYPE_")) {
					out = normalizeFileTypes(out)
				}
				if err := writeClientRaw(websocket.TextMessage, out); err != nil {
					return
				}
				continue
			}

			payload := []byte(env.Payload)
			forward := true
			rewrote := false

			switch st.method {
			case "ListProjects":
				if livePr.Permissions.ProjectMode == auth.ProjectModeSelected {
					var lp struct {
						ProjectIDs []string `json:"projectIds"`
					}
					if json.Unmarshal(payload, &lp) == nil && len(lp.ProjectIDs) > 0 {
						p.warmUnknownProjectIDsForACL(r.Context(), lp.ProjectIDs)
					}
				}
				payload = p.filterListProjectsJSON(livePr, payload)
				rewrote = true

			case "ReadProjects":
				p.mergeReadProjectsRespCache(payload)
				syncDiscoveredWorkspaceRootsFromReadProjectsJSON(payload)
				payload = filterReadProjectsJSONWithRequested(livePr, payload, st.reqProjectIDs)
				rewrote = true

			case "ReadProject":
				payload = filterReadProjectJSON(livePr, payload)
				rewrote = true

			case "ProjectUpdatesStream":
				if livePr.Permissions.ProjectMode == auth.ProjectModeSelected {
					var pu struct {
						ProjectList *struct {
							ProjectIDs []string `json:"projectIds"`
						} `json:"projectList"`
						ProjectUpdatedID string `json:"projectUpdatedId"`
					}
					if json.Unmarshal(payload, &pu) == nil {
						if pu.ProjectList != nil && len(pu.ProjectList.ProjectIDs) > 0 {
							p.warmUnknownProjectIDsForACL(r.Context(), pu.ProjectList.ProjectIDs)
						} else if pu.ProjectUpdatedID != "" {
							p.warmUnknownProjectIDsForACL(r.Context(), []string{pu.ProjectUpdatedID})
						}
					}
				}
				payload, forward = p.filterProjectUpdatesPayload(livePr, payload)
				rewrote = true

			case "JetboxSubscribeToSummaries":
				if st.allowedSummaryIDs == nil {
					st.allowedSummaryIDs = make(map[string]bool)
				}
				isFirst := !st.seenFirstFrame
				st.seenFirstFrame = true
				payload, forward = p.filterJetboxSummariesPayload(livePr, payload, st.allowedSummaryIDs, isFirst)
				rewrote = true

			case "GetAllCascadeTrajectories":
				payload = p.filterAllCascadeTrajectoriesJSONPayload(livePr, payload)
				rewrote = true

			case "SearchConversations":
				payload = p.filterSearchConversationsJSONPayload(livePr, payload)
				rewrote = true

			case "JetboxSubscribeToState", "JetboxReadAppState", "JetboxReadUserConfig", "JetboxReadState":
				filtered := filterJetboxStatePayload(livePr, payload)
				if !bytes.Equal(filtered, payload) {
					payload = filtered
					rewrote = true
				}

			case "FetchAdminControls":
				payload = filterFetchAdminControlsPayload(livePr, payload)
				rewrote = true

			case "GetPermissionSettings":
				payload = filterPermissionSettingsPayload(livePr, payload)
				rewrote = true

			case "ListBackgroundTasks":
				payload = p.filterListBackgroundTasksPayload(livePr, payload)
				rewrote = true

			case "GetWorkspaceInfos", "GetRepoInfos":
				payload = p.filterWorkspaceEntriesPayload(livePr, payload)
				rewrote = true

			case "StartCascade":
				var res struct {
					CascadeID string `json:"cascadeId"`
				}
				if json.Unmarshal(payload, &res) == nil && strings.TrimSpace(res.CascadeID) != "" {
					_, _ = p.ensureCascadeCeilingForPrincipal(r.Context(), livePr, strings.TrimSpace(res.CascadeID))
				}

			case "CreateProject", "CloneGitHubRepo":
				for _, cp := range st.createdPaths {
					p.autoGrantCreatedProject(livePr, auth.LocalNodeID, cp)
				}
			}

			if !forward {
				continue
			}

			out := rawMsg
			if rewrote {
				var err error
				out, err = json.Marshal(wsServerEnvelope{
					StreamID: env.StreamID,
					Type:     "data",
					Payload:  json.RawMessage(payload),
				})
				if err != nil {
					continue
				}
			}
			if bytes.Contains(out, []byte("FILE_TYPE_")) {
				out = normalizeFileTypes(out)
			}
			if err := writeClientRaw(websocket.TextMessage, out); err != nil {
				return
			}
		}
	}()

	wg.Wait()
}

// streamFilteredConnectRPC proxies a Connect server-streaming JSON RPC over HTTP or /gateway/rpc-mux,
// filtering each Connect envelope (`[flags u8][len u32 BE][json]`) through filterFn before flushing.
func (p *Proxy) streamFilteredConnectRPC(
	w http.ResponseWriter,
	r *http.Request,
	reqPath string,
	reqBody []byte,
	filterFn func(payload []byte, frameIndex int) ([]byte, bool),
) {
	port, token := p.ActiveUpstream()
	if port <= 0 {
		p.writeUpstreamUnavailable(w)
		return
	}
	method := extractRPCMethodName(reqPath)
	url := p.upstreamLSURL(port, method)
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		upReq.Header.Set("Content-Type", ct)
	} else {
		upReq.Header.Set("Content-Type", "application/connect+json")
	}
	upReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		upReq.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		p.writeUpstreamUnavailable(w)
		return
	}
	resp, err := client.Do(upReq)
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	flusher, _ := w.(http.Flusher)

	if resp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "application/connect") {
		_, _ = io.Copy(w, resp.Body)
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	frameIdx := 0
	for {
		flag, body, rErr := readConnectEnvelope(resp.Body)
		if rErr != nil {
			return
		}
		if flag != 0 {
			// Pass Connect end-of-stream frame through intact.
			outEnv := make([]byte, 5+len(body))
			outEnv[0] = flag
			outEnv[1] = byte(len(body) >> 24)
			outEnv[2] = byte(len(body) >> 16)
			outEnv[3] = byte(len(body) >> 8)
			outEnv[4] = byte(len(body))
			copy(outEnv[5:], body)
			if _, wErr := w.Write(outEnv); wErr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			return
		}
		filtered, forward := filterFn(body, frameIdx)
		frameIdx++
		if !forward {
			continue
		}
		if _, wErr := w.Write(encodeConnectEnvelope(filtered)); wErr != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

// writeSingleConnectStreamFrame writes a synthetic single-message Connect server-stream response
// (data envelope + empty end-stream envelope) for suppressed non-local backends.
func writeSingleConnectStreamFrame(w http.ResponseWriter, payload []byte) {
	w.Header().Set("Content-Type", "application/connect+json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encodeConnectEnvelope(payload))
	// End-of-stream frame (flags = 2, payload = "{}")
	endPayload := []byte("{}")
	endEnv := []byte{2, 0, 0, 0, byte(len(endPayload)), '{', '}'}
	_, _ = w.Write(endEnv)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

// parseConnectSingleEnvelopeBody extracts the JSON payload from a Connect request body that may be
// either raw JSON (unary) or Connect-framed `[0][len u32 BE][json]` (streaming).
func parseConnectSingleEnvelopeBody(raw []byte) []byte {
	if len(raw) >= 5 && raw[0] == 0 {
		n := int(raw[1])<<24 | int(raw[2])<<16 | int(raw[3])<<8 | int(raw[4])
		if n >= 0 && 5+n <= len(raw) {
			return raw[5 : 5+n]
		}
	}
	return raw
}

// handleListProjects intercepts HTTP/RPC-Mux ListProjects for non-admin ACL filtering.
func (p *Proxy) handleListProjects(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}
	rec := newBufferedResponseWriter()
	defer rec.release()
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	rp.ServeHTTP(rec, fwdReq)
	body := rec.body.Bytes()
	if rec.statusCode == http.StatusOK && len(body) > 0 {
		if pr.Permissions.ProjectMode == auth.ProjectModeSelected {
			var lp struct {
				ProjectIDs []string `json:"projectIds"`
			}
			if json.Unmarshal(body, &lp) == nil && len(lp.ProjectIDs) > 0 {
				p.warmUnknownProjectIDsForACL(r.Context(), lp.ProjectIDs)
			}
		}
		body = p.filterListProjectsJSON(pr, body)
	}
	for k, v := range rec.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		w.Header()[k] = v
	}
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.WriteHeader(rec.statusCode)
	_, _ = w.Write(body)
}

// handleReadProject intercepts HTTP/RPC-Mux singular ReadProject for non-admin ACL filtering.
func (p *Proxy) handleReadProject(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()
	var req struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(bodyBytes, &req) == nil && strings.TrimSpace(req.ID) != "" {
		if !p.canPrincipalAccessProjectID(pr, req.ID) {
			out := []byte(`{"notFoundOnDisk":true}`)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Connect-Protocol-Version", "1")
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(out)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(out)
			return
		}
	}
	rec := newBufferedResponseWriter()
	defer rec.release()
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	rp.ServeHTTP(rec, fwdReq)
	out := rec.body.Bytes()
	if rec.statusCode == http.StatusOK && len(out) > 0 {
		out = filterReadProjectJSON(pr, out)
	}
	for k, v := range rec.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		w.Header()[k] = v
	}
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(out)))
	w.WriteHeader(rec.statusCode)
	_, _ = w.Write(out)
}

// handleProjectUpdatesStream intercepts HTTP/RPC-Mux ProjectUpdatesStream for non-admin ACL filtering.
func (p *Proxy) handleProjectUpdatesStream(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()
	if isNonLocalBackendRequested(parseConnectSingleEnvelopeBody(bodyBytes)) {
		writeSingleConnectStreamFrame(w, []byte(`{"projectList":{"projectIds":[]}}`))
		return
	}
	p.streamFilteredConnectRPC(w, r, reqPath, bodyBytes, func(payload []byte, _ int) ([]byte, bool) {
		livePr, ok := p.resolveLivePrincipal(r)
		if !ok || livePr == nil {
			return nil, false
		}
		if livePr.Permissions.ProjectMode == auth.ProjectModeSelected {
			var pu struct {
				ProjectList *struct {
					ProjectIDs []string `json:"projectIds"`
				} `json:"projectList"`
				ProjectUpdatedID string `json:"projectUpdatedId"`
			}
			if json.Unmarshal(payload, &pu) == nil {
				if pu.ProjectList != nil && len(pu.ProjectList.ProjectIDs) > 0 {
					p.warmUnknownProjectIDsForACL(r.Context(), pu.ProjectList.ProjectIDs)
				} else if pu.ProjectUpdatedID != "" {
					p.warmUnknownProjectIDsForACL(r.Context(), []string{pu.ProjectUpdatedID})
				}
			}
		}
		return p.filterProjectUpdatesPayload(livePr, payload)
	})
}

// handleJetboxSubscribeToSummaries intercepts HTTP/RPC-Mux JetboxSubscribeToSummaries for non-admin ACL filtering.
func (p *Proxy) handleJetboxSubscribeToSummaries(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()
	if isNonLocalBackendRequested(parseConnectSingleEnvelopeBody(bodyBytes)) {
		writeSingleConnectStreamFrame(w, []byte(`{"updates":{}}`))
		return
	}
	allowedSeen := make(map[string]bool)
	p.streamFilteredConnectRPC(w, r, reqPath, bodyBytes, func(payload []byte, frameIdx int) ([]byte, bool) {
		livePr, ok := p.resolveLivePrincipal(r)
		if !ok || livePr == nil {
			return nil, false
		}
		return p.filterJetboxSummariesPayload(livePr, payload, allowedSeen, frameIdx == 0)
	})
}

// handleJetboxSubscribeToState intercepts HTTP/RPC-Mux JetboxSubscribeToState for non-admin ceiling clamping.
func (p *Proxy) handleJetboxSubscribeToState(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()
	p.streamFilteredConnectRPC(w, r, reqPath, bodyBytes, func(payload []byte, _ int) ([]byte, bool) {
		livePr, ok := p.resolveLivePrincipal(r)
		if !ok || livePr == nil {
			return nil, false
		}
		return filterJetboxStatePayload(livePr, payload), true
	})
}

// handleListBackgroundTasksRPC intercepts HTTP/RPC-Mux ListBackgroundTasks for non-admin ACL filtering.
func (p *Proxy) handleListBackgroundTasksRPC(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() || pr.Permissions.ProjectMode == auth.ProjectModeAll {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}
	rec := newBufferedResponseWriter()
	defer rec.release()
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	rp.ServeHTTP(rec, fwdReq)
	out := rec.body.Bytes()
	if rec.statusCode == http.StatusOK && len(out) > 0 {
		out = p.filterListBackgroundTasksPayload(pr, out)
	}
	for k, v := range rec.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		w.Header()[k] = v
	}
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(out)))
	w.WriteHeader(rec.statusCode)
	_, _ = w.Write(out)
}

func isSyntheticNonAdminRPC(method string) bool {
	switch method {
	case "SubscribeToSidecars", "SubscribeToPlugins", "SubscribeToMcpServerStates",
		"SubscribeToRemoteControlLocations", "SubscribeToAgentBrowserRequests",
		"GetSidecars", "GetAllPlugins", "GetMcpServerStates",
		"GetRemoteUserCredentialsConfig", "ListAgentRemoteSessions",
		"GetAgentRemoteSessionUnreadStates", "ListLocalMachines",
		"ListRemotePlugins", "ListMcpPrompts", "GetCustomizationStates",
		"ListTerminals", "ListTriggerOptions", "ListTriggers":
		return true
	default:
		return false
	}
}

// handleNonAdminGenericHTTPConnectRPC enforces cascade ACL, ceiling, path ACL, create-project jail,
// and response filtering for allowlisted ConnectRPC methods invoked over HTTP or /gateway/rpc-mux
// that do not have a bespoke handler in handleRpcProxy.
func (p *Proxy) handleNonAdminGenericHTTPConnectRPC(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	if pr == nil || pr.IsAdmin() {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		rp.ServeHTTP(w, fwdReq)
		return
	}

	method := extractRPCMethodName(reqPath)

	// Host-global admin queries/streams return empty safe payloads for non-admins over HTTP too.
	switch method {
	case "SubscribeToSidecars":
		writeSingleConnectStreamFrame(w, []byte(`{"sidecars":[]}`))
		return
	case "SubscribeToPlugins":
		writeSingleConnectStreamFrame(w, []byte(`{"plugins":[]}`))
		return
	case "SubscribeToMcpServerStates":
		writeSingleConnectStreamFrame(w, []byte(`{"states":[]}`))
		return
	case "SubscribeToRemoteControlLocations":
		writeSingleConnectStreamFrame(w, []byte(`{"locations":[]}`))
		return
	case "SubscribeToAgentBrowserRequests":
		writeSingleConnectStreamFrame(w, []byte(`{}`))
		return
	case "GetSidecars", "GetAllPlugins", "GetMcpServerStates", "GetRemoteUserCredentialsConfig", "ListAgentRemoteSessions", "GetAgentRemoteSessionUnreadStates", "ListLocalMachines",
		"ListRemotePlugins", "ListMcpPrompts", "GetCustomizationStates", "ListTerminals", "ListTriggerOptions", "ListTriggers":
		out := []byte(`{}`)
		switch method {
		case "GetSidecars":
			out = []byte(`{"sidecars":[]}`)
		case "GetAllPlugins":
			out = []byte(`{"plugins":[]}`)
		case "GetMcpServerStates":
			out = []byte(`{"states":[]}`)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connect-Protocol-Version", "1")
		w.Header().Set("Content-Length", strconv.Itoa(len(out)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(out)
		return
	}

	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	payload := parseConnectSingleEnvelopeBody(bodyBytes)

	// 1. CreateProject / CreateDirectory / CloneGitHubRepo jail
	var createdPaths []string
	if method == "CreateProject" || method == "CreateDirectory" || method == "CloneGitHubRepo" {
		if !pr.CanCreateProject() {
			writePolicyForbidden(w, "project_create_forbidden", "当前账号未开通新建项目权限")
			return
		}
		reqPaths, _ := extractWSRequestPaths(payload)
		if len(reqPaths) == 0 {
			writePolicyForbidden(w, "project_create_forbidden", "缺少合法的目标项目路径")
			return
		}
		for _, rpPath := range reqPaths {
			if isRemoteURI(rpPath) {
				writePolicyForbidden(w, "project_create_forbidden", "普通用户不允许创建远程目录或项目")
				return
			}
			cleanPath, vErr := p.validateCreatePathForPrincipal(pr, rpPath, false)
			if vErr != nil {
				writePolicyForbidden(w, "project_root_forbidden", "目标路径不在管理员允许的新建项目根目录下")
				return
			}
			createdPaths = append(createdPaths, cleanPath)
		}
	}

	// 2. Cascade-scoped RPCs
	if isCascade, reqID := isCascadeScopedRPC(method); isCascade {
		cids := extractWSRequestCascadeIDs(method, payload)
		if reqID && len(cids) == 0 {
			writePolicyForbidden(w, "project_forbidden", "缺少会话 ID，无法校验项目权限")
			return
		}
		for _, cid := range cids {
			if !p.canPrincipalAccessCascadeID(pr, cid) {
				writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该会话所属项目")
				return
			}
			if isCeilingEnforcedRPC(method) {
				if st, msg := p.ensureCascadeCeilingForPrincipal(r.Context(), pr, cid); st != 0 {
					writePolicyForbidden(w, "permission_ceiling_exceeded", msg)
					return
				}
			}
		}
	}

	// 3. Path / URI / Workspace-scoped RPCs
	if isPathScoped, allowEmpty := isPathScopedRPC(method); isPathScoped && pr.Permissions.ProjectMode != auth.ProjectModeAll {
		reqPaths, reqPID := extractWSRequestPaths(payload)
		if pr.Permissions.ProjectMode == auth.ProjectModeNone {
			if allowEmpty {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Connect-Protocol-Version", "1")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{}`))
				return
			}
			writePolicyForbidden(w, "project_forbidden", "当前账号尚未分配任何项目访问权限")
			return
		}
		if len(reqPaths) == 0 && reqPID == "" {
			if !allowEmpty {
				writePolicyForbidden(w, "project_forbidden", "缺少目标项目路径，已拒绝访问")
				return
			}
		} else {
			if reqPID != "" && !p.canPrincipalAccessProjectID(pr, reqPID) {
				writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该项目")
				return
			}
			for _, fp := range reqPaths {
				if isRemoteURI(fp) {
					if !pr.CanAccessProject(auth.LocalNodeID, "", fp, nil) {
						writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该目录或项目")
						return
					}
				} else if !p.canPrincipalAccessFilePath(pr, fp) {
					writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该目录或项目")
					return
				}
			}
		}
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	fwdReq.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))

	// 4. Filter unary responses that need ceiling clamping, workspace filtering, or auto-grant.
	needFilter := method == "JetboxReadAppState" ||
		method == "JetboxReadUserConfig" ||
		method == "JetboxReadState" ||
		method == "GetWorkspaceInfos" ||
		method == "GetRepoInfos" ||
		((method == "CreateProject" || method == "CloneGitHubRepo") && len(createdPaths) > 0)
	if !needFilter {
		rp.ServeHTTP(w, fwdReq)
		return
	}

	rec := newBufferedResponseWriter()
	defer rec.release()
	rp.ServeHTTP(rec, fwdReq)
	out := rec.body.Bytes()
	if rec.statusCode == http.StatusOK {
		switch method {
		case "JetboxReadAppState", "JetboxReadUserConfig", "JetboxReadState":
			out = filterJetboxStatePayload(pr, out)
		case "GetWorkspaceInfos", "GetRepoInfos":
			out = p.filterWorkspaceEntriesPayload(pr, out)
		case "CreateProject", "CloneGitHubRepo":
			for _, cp := range createdPaths {
				p.autoGrantCreatedProject(pr, auth.LocalNodeID, cp)
			}
		}
	}
	for k, v := range rec.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		w.Header()[k] = v
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(rec.statusCode)
	_, _ = w.Write(out)
}
