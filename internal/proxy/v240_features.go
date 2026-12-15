package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const promptCachePingCooldown = 10 * time.Second

// supportsUpstreamLSRPC returns true if the inspected Antigravity language_server binary
// exposes method, or if binary inspection was unavailable (optimistic fallback).
func (p *Proxy) supportsUpstreamLSRPC(method string) bool {
	known, present := p.hasUpstreamLSRPC(method)
	return !known || present
}

// HandleProjectArchive archives or unarchives a project via Antigravity 2.40.0 SetProjectArchived.
// POST /gateway/projects/archive  {"id":"...","archived":true}
func (p *Proxy) HandleProjectArchive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       string `json:"id"`
		Archived bool   `json:"archived"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		writeRPCError(w, http.StatusBadRequest, "缺少项目 ID")
		return
	}
	if !p.supportsUpstreamLSRPC("SetProjectArchived") {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          false,
			"unsupported": true,
			"message":     "当前 Antigravity 版本不支持项目归档（需 2.40.0+）",
		})
		return
	}
	if port, _ := p.ActiveUpstream(); port == 0 {
		writeRPCError(w, http.StatusServiceUnavailable, "Antigravity 未连接")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	body, status, err := p.callUpstreamRPC(ctx, "SetProjectArchived", map[string]interface{}{
		"id":       req.ID,
		"archived": req.Archived,
	})
	cancel()
	if err != nil {
		writeRPCError(w, http.StatusBadGateway, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, "更新项目归档状态失败"))
		return
	}

	p.projectsCacheMu.Lock()
	p.lastReadProjectsResp = nil
	p.projectsCacheMu.Unlock()
	p.invalidateProjectsCache()

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"id":       req.ID,
		"archived": req.Archived,
	})
}

// HandlePromptCachePing warms / keeps alive the LLM prompt cache for an active cascade via PingPromptCache.
// POST /gateway/prompt-cache/ping  {"cascadeId":"..."}
func (p *Proxy) HandlePromptCachePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID string `json:"cascadeId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" {
		writeRPCError(w, http.StatusBadRequest, "缺少 cascadeId")
		return
	}
	if !p.supportsUpstreamLSRPC("PingPromptCache") {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          false,
			"unsupported": true,
			"message":     "当前 Antigravity 版本不支持 Prompt 缓存保活（需 2.40.0+）",
		})
		return
	}
	if port, _ := p.ActiveUpstream(); port == 0 {
		writeRPCError(w, http.StatusServiceUnavailable, "Antigravity 未连接")
		return
	}

	now := time.Now()
	p.promptCachePingMu.Lock()
	if p.promptCacheLastPing == nil {
		p.promptCacheLastPing = make(map[string]time.Time)
	}
	if last, ok := p.promptCacheLastPing[cascadeID]; ok {
		if wait := promptCachePingCooldown - now.Sub(last); wait > 0 {
			p.promptCachePingMu.Unlock()
			writeJSONStatus(w, http.StatusTooManyRequests, map[string]interface{}{
				"ok":           false,
				"rateLimited":  true,
				"retryAfterMs": wait.Milliseconds(),
				"message":      "保活请求过于频繁，请稍后再试",
			})
			return
		}
	}
	p.promptCacheLastPing[cascadeID] = now
	if len(p.promptCacheLastPing) > 256 {
		cutoff := now.Add(-10 * time.Minute)
		for k, ts := range p.promptCacheLastPing {
			if ts.Before(cutoff) {
				delete(p.promptCacheLastPing, k)
			}
		}
	}
	p.promptCachePingMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	body, status, err := p.callUpstreamRPC(ctx, "PingPromptCache", map[string]interface{}{
		"cascadeId": cascadeID,
	})
	cancel()
	if err != nil {
		p.clearPromptCacheCooldown(cascadeID, now)
		writeRPCError(w, http.StatusBadGateway, err.Error())
		return
	}
	if status != http.StatusOK {
		p.clearPromptCacheCooldown(cascadeID, now)
		writeRPCError(w, status, extractConnectErrorMessage(body, "Prompt 缓存保活失败"))
		return
	}

	var parsed struct {
		InputTokens      json.Number `json:"inputTokens"`
		CacheReadTokens  json.Number `json:"cacheReadTokens"`
		CacheWriteTokens json.Number `json:"cacheWriteTokens"`
		Model            string      `json:"model"`
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	_ = dec.Decode(&parsed)

	parseNum := func(n json.Number) int64 {
		if n == "" {
			return 0
		}
		if v, err := n.Int64(); err == nil {
			return v
		}
		return 0
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":               true,
		"cascadeId":        cascadeID,
		"inputTokens":      parseNum(parsed.InputTokens),
		"cacheReadTokens":  parseNum(parsed.CacheReadTokens),
		"cacheWriteTokens": parseNum(parsed.CacheWriteTokens),
		"model":            strings.TrimSpace(parsed.Model),
		"pingedAt":         now.UTC().Format(time.RFC3339),
	})
}

func (p *Proxy) clearPromptCacheCooldown(cascadeID string, stamp time.Time) {
	p.promptCachePingMu.Lock()
	if cur, ok := p.promptCacheLastPing[cascadeID]; ok && cur.Equal(stamp) {
		delete(p.promptCacheLastPing, cascadeID)
	}
	p.promptCachePingMu.Unlock()
}

// HandleRemoteAgents aggregates and operates Antigravity 2.40.0 remote agent collaboration RPCs.
//
//	GET  /gateway/remote-agents                                -> overview (agents, unreadStates, invitations)
//	GET  /gateway/remote-agents?action=presence&agentId=&sessionId= -> GetAgentRemoteSessionPresence
//	POST /gateway/remote-agents  {action: report_presence | cancel_message | manage_membership | generate_avatars | request_quota, ...}
func (p *Proxy) HandleRemoteAgents(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		action := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("action")))
		if action == "presence" {
			p.handleRemoteAgentPresenceGet(w, r)
			return
		}
		p.handleRemoteAgentsOverview(w, r)
	case http.MethodPost:
		p.handleRemoteAgentsPost(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *Proxy) handleRemoteAgentsOverview(w http.ResponseWriter, r *http.Request) {
	if port, _ := p.ActiveUpstream(); port == 0 {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                        true,
			"supported":                 false,
			"agents":                    []interface{}{},
			"unreadStates":              []interface{}{},
			"invitations":               []interface{}{},
			"explicitMembershipEnabled": false,
		})
		return
	}

	supported := p.supportsUpstreamLSRPC("ListAgentInvitations") ||
		p.supportsUpstreamLSRPC("GetAgentRemoteSessionUnreadStates") ||
		p.supportsUpstreamLSRPC("ListRemoteAgents")

	if !supported {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                        true,
			"supported":                 false,
			"agents":                    []interface{}{},
			"unreadStates":              []interface{}{},
			"invitations":               []interface{}{},
			"explicitMembershipEnabled": false,
		})
		return
	}

	agents := make([]map[string]interface{}, 0)
	agentIDs := make([]string, 0)
	if p.supportsUpstreamLSRPC("ListRemoteAgents") {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "ListRemoteAgents", map[string]interface{}{})
		cancel()
		if err == nil && status == http.StatusOK {
			var resp struct {
				Agents []map[string]interface{} `json:"agents"`
			}
			if json.Unmarshal(body, &resp) == nil && len(resp.Agents) > 0 {
				agents = resp.Agents
				for _, a := range agents {
					for _, key := range []string{"agentId", "id", "name"} {
						if s, ok := a[key].(string); ok && strings.TrimSpace(s) != "" {
							agentIDs = append(agentIDs, strings.TrimSpace(s))
							break
						}
					}
				}
			}
		}
	}

	unreadStates := make([]map[string]interface{}, 0)
	if len(agentIDs) > 0 && p.supportsUpstreamLSRPC("GetAgentRemoteSessionUnreadStates") {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "GetAgentRemoteSessionUnreadStates", map[string]interface{}{
			"agentIds": agentIDs,
		})
		cancel()
		if err == nil && status == http.StatusOK {
			var resp struct {
				States []map[string]interface{} `json:"states"`
			}
			if json.Unmarshal(body, &resp) == nil && len(resp.States) > 0 {
				unreadStates = resp.States
			}
		}
	}

	invitations := make([]map[string]interface{}, 0)
	explicitMembershipEnabled := false
	if p.supportsUpstreamLSRPC("ListAgentInvitations") {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "ListAgentInvitations", map[string]interface{}{})
		cancel()
		if err == nil && status == http.StatusOK {
			var resp struct {
				Invitations               []map[string]interface{} `json:"invitations"`
				ExplicitMembershipEnabled bool                     `json:"explicitMembershipEnabled"`
			}
			if json.Unmarshal(body, &resp) == nil {
				if len(resp.Invitations) > 0 {
					invitations = resp.Invitations
				}
				explicitMembershipEnabled = resp.ExplicitMembershipEnabled
			}
		}
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":                        true,
		"supported":                 true,
		"agents":                    agents,
		"unreadStates":              unreadStates,
		"invitations":               invitations,
		"explicitMembershipEnabled": explicitMembershipEnabled,
	})
}

func (p *Proxy) handleRemoteAgentPresenceGet(w http.ResponseWriter, r *http.Request) {
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	sessionID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	if agentID == "" || sessionID == "" {
		writeRPCError(w, http.StatusBadRequest, "agentId and sessionId are required")
		return
	}
	if !p.supportsUpstreamLSRPC("GetAgentRemoteSessionPresence") {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
		return
	}
	if port, _ := p.ActiveUpstream(); port == 0 {
		writeRPCError(w, http.StatusServiceUnavailable, "Antigravity 未连接")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	body, status, err := p.callUpstreamRPC(ctx, "GetAgentRemoteSessionPresence", map[string]interface{}{
		"agentId":   agentID,
		"sessionId": sessionID,
	})
	cancel()
	if err != nil {
		writeRPCError(w, http.StatusBadGateway, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, "获取在线状态失败"))
		return
	}
	var parsed map[string]interface{}
	_ = json.Unmarshal(body, &parsed)
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"presence": parsed["presence"],
	})
}

func (p *Proxy) handleRemoteAgentsPost(w http.ResponseWriter, r *http.Request) {
	if port, _ := p.ActiveUpstream(); port == 0 {
		writeRPCError(w, http.StatusServiceUnavailable, "Antigravity 未连接")
		return
	}
	var raw map[string]interface{}
	if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&raw); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	strField := func(k string) string {
		if v, ok := raw[k].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	action := strings.ToLower(strField("action"))

	switch action {
	case "report_presence":
		if !p.supportsUpstreamLSRPC("ReportAgentRemoteSessionPresence") {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		agentID := strField("agentId")
		sessionID := strField("sessionId")
		if agentID == "" || sessionID == "" {
			writeRPCError(w, http.StatusBadRequest, "agentId and sessionId are required")
			return
		}
		payload := map[string]interface{}{
			"agentId":   agentID,
			"sessionId": sessionID,
		}
		if tabID := strField("tabId"); tabID != "" {
			payload["tabId"] = tabID
		}
		if state, ok := raw["state"]; ok && state != nil {
			payload["state"] = state
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "ReportAgentRemoteSessionPresence", payload)
		cancel()
		if err != nil {
			writeRPCError(w, http.StatusBadGateway, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, "上报协作在线状态失败"))
			return
		}
		var parsed map[string]interface{}
		_ = json.Unmarshal(body, &parsed)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"presence": parsed["presence"],
		})

	case "cancel_message":
		if !p.supportsUpstreamLSRPC("CancelAgentRemoteSessionMessage") {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		agentID := strField("agentId")
		sessionID := strField("sessionId")
		messageID := strField("messageId")
		if agentID == "" || sessionID == "" || messageID == "" {
			writeRPCError(w, http.StatusBadRequest, "agentId, sessionId and messageId are required")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "CancelAgentRemoteSessionMessage", map[string]interface{}{
			"agentId":   agentID,
			"sessionId": sessionID,
			"messageId": messageID,
		})
		cancel()
		if err != nil {
			writeRPCError(w, http.StatusBadGateway, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, "取消远程会话消息失败"))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "manage_membership":
		if !p.supportsUpstreamLSRPC("ManageAgentMembership") {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		agentID := strField("agentId")
		if agentID == "" {
			writeRPCError(w, http.StatusBadRequest, "agentId is required")
			return
		}
		payload := map[string]interface{}{"agentId": agentID}
		if ma, ok := raw["membershipAction"]; ok && ma != nil {
			payload["action"] = ma
		}
		if u := strField("targetUsername"); u != "" {
			payload["targetUsername"] = u
		}
		if role, ok := raw["role"]; ok && role != nil {
			payload["role"] = role
		}
		if note := strField("requestNote"); note != "" {
			payload["requestNote"] = note
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "ManageAgentMembership", payload)
		cancel()
		if err != nil {
			writeRPCError(w, http.StatusBadGateway, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, "更新远程智能体成员资格失败"))
			return
		}
		var parsed map[string]interface{}
		_ = json.Unmarshal(body, &parsed)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":     true,
			"member": parsed["member"],
		})

	case "generate_avatars":
		if !p.supportsUpstreamLSRPC("GenerateAgentAvatars") {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		prompt := strField("prompt")
		if prompt == "" {
			writeRPCError(w, http.StatusBadRequest, "prompt is required")
			return
		}
		payload := map[string]interface{}{"prompt": prompt}
		if color := strField("color"); color != "" {
			payload["color"] = color
		}
		if ei := strField("executionIdentity"); ei != "" {
			payload["executionIdentity"] = ei
		}
		if ref := strField("referenceImage"); ref != "" {
			payload["referenceImage"] = ref
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "GenerateAgentAvatars", payload)
		cancel()
		if err != nil {
			writeRPCError(w, http.StatusBadGateway, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, "生成智能体头像失败"))
			return
		}
		var parsed map[string]interface{}
		_ = json.Unmarshal(body, &parsed)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"icons": parsed["icons"],
		})

	case "request_quota":
		if !p.supportsUpstreamLSRPC("RequestAgentQuota") {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		agentID := strField("agentId")
		if agentID == "" {
			writeRPCError(w, http.StatusBadRequest, "agentId is required")
			return
		}
		payload := map[string]interface{}{"agentId": agentID}
		for _, k := range []string{"buckets", "multiplier", "startTime", "endTime", "standing", "reason", "targetOverride"} {
			if v, ok := raw[k]; ok && v != nil {
				payload[k] = v
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "RequestAgentQuota", payload)
		cancel()
		if err != nil {
			writeRPCError(w, http.StatusBadGateway, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, "提交智能体配额申请失败"))
			return
		}
		var parsed map[string]interface{}
		_ = json.Unmarshal(body, &parsed)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":               true,
			"bugId":            parsed["bugId"],
			"bugUrl":           parsed["bugUrl"],
			"normalizedTarget": parsed["normalizedTarget"],
		})

	default:
		writeRPCError(w, http.StatusBadRequest, "不支持的远程智能体操作")
	}
}

// HandleRemotePlugins exposes Antigravity 2.40.0 remote plugin session validation,
// default plugin selection, and redacted token status inspection.
//
//	GET  /gateway/remote-plugins?userScope=...
//	POST /gateway/remote-plugins {action: set_default | validate_session | access_token, ...}
func (p *Proxy) HandleRemotePlugins(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if port, _ := p.ActiveUpstream(); port == 0 {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":           true,
				"supported":    false,
				"plugins":      []interface{}{},
				"sessionValid": false,
			})
			return
		}
		supported := p.supportsUpstreamLSRPC("ListRemotePlugins") ||
			p.supportsUpstreamLSRPC("ValidateRemotePluginSession") ||
			p.supportsUpstreamLSRPC("SetDefaultRemotePlugin")
		if !supported {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":           true,
				"supported":    false,
				"plugins":      []interface{}{},
				"sessionValid": false,
			})
			return
		}

		plugins := make([]map[string]interface{}, 0)
		if p.supportsUpstreamLSRPC("ListRemotePlugins") {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			body, status, err := p.callUpstreamRPC(ctx, "ListRemotePlugins", map[string]interface{}{})
			cancel()
			if err == nil && status == http.StatusOK {
				var resp struct {
					Plugins []map[string]interface{} `json:"plugins"`
				}
				if json.Unmarshal(body, &resp) == nil && len(resp.Plugins) > 0 {
					plugins = resp.Plugins
				}
			}
		}

		sessionValid := false
		sessionError := ""
		if p.supportsUpstreamLSRPC("ValidateRemotePluginSession") {
			reqPayload := map[string]interface{}{}
			if scope := strings.TrimSpace(r.URL.Query().Get("userScope")); scope != "" {
				reqPayload["userScope"] = scope
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			body, status, err := p.callUpstreamRPC(ctx, "ValidateRemotePluginSession", reqPayload)
			cancel()
			if err == nil && status == http.StatusOK {
				sessionValid = true
			} else if err != nil {
				sessionError = err.Error()
			} else {
				sessionError = extractConnectErrorMessage(body, "远程插件会话无效")
			}
		}

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":           true,
			"supported":    true,
			"plugins":      plugins,
			"sessionValid": sessionValid,
			"sessionError": sessionError,
		})

	case http.MethodPost:
		if port, _ := p.ActiveUpstream(); port == 0 {
			writeRPCError(w, http.StatusServiceUnavailable, "Antigravity 未连接")
			return
		}
		var req struct {
			Action       string `json:"action"` // "set_default" | "validate_session" | "access_token"
			Backend      string `json:"backend"`
			PluginID     string `json:"pluginId"`
			Account      string `json:"account"`
			UserScope    string `json:"userScope"`
			ForceRefresh bool   `json:"forceRefresh"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, "无效的请求体")
			return
		}

		switch strings.ToLower(strings.TrimSpace(req.Action)) {
		case "set_default":
			if !p.supportsUpstreamLSRPC("SetDefaultRemotePlugin") {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
				return
			}
			pluginID := strings.TrimSpace(req.PluginID)
			if pluginID == "" {
				writeRPCError(w, http.StatusBadRequest, "pluginId is required")
				return
			}
			payload := map[string]interface{}{
				"pluginId": pluginID,
			}
			if b := strings.TrimSpace(req.Backend); b != "" {
				payload["backend"] = b
			}
			if acc := strings.TrimSpace(req.Account); acc != "" {
				payload["account"] = acc
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			body, status, err := p.callUpstreamRPC(ctx, "SetDefaultRemotePlugin", payload)
			cancel()
			if err != nil {
				writeRPCError(w, http.StatusBadGateway, err.Error())
				return
			}
			if status != http.StatusOK {
				writeRPCError(w, status, extractConnectErrorMessage(body, "设置默认远程插件失败"))
				return
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":       true,
				"pluginId": pluginID,
			})

		case "validate_session":
			if !p.supportsUpstreamLSRPC("ValidateRemotePluginSession") {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
				return
			}
			payload := map[string]interface{}{}
			if s := strings.TrimSpace(req.UserScope); s != "" {
				payload["userScope"] = s
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			body, status, err := p.callUpstreamRPC(ctx, "ValidateRemotePluginSession", payload)
			cancel()
			if err != nil {
				writeRPCError(w, http.StatusBadGateway, err.Error())
				return
			}
			if status != http.StatusOK {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{
					"ok":           true,
					"sessionValid": false,
					"message":      extractConnectErrorMessage(body, "会话验证失败"),
				})
				return
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":           true,
				"sessionValid": true,
			})

		case "access_token":
			if !p.supportsUpstreamLSRPC("GetRemotePluginAccessToken") {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
				return
			}
			pluginID := strings.TrimSpace(req.PluginID)
			if pluginID == "" {
				writeRPCError(w, http.StatusBadRequest, "pluginId is required")
				return
			}
			payload := map[string]interface{}{
				"pluginId":     pluginID,
				"forceRefresh": req.ForceRefresh,
			}
			if acc := strings.TrimSpace(req.Account); acc != "" {
				payload["account"] = acc
			}
			if s := strings.TrimSpace(req.UserScope); s != "" {
				payload["userScope"] = s
			}
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			body, status, err := p.callUpstreamRPC(ctx, "GetRemotePluginAccessToken", payload)
			cancel()
			if err != nil {
				writeRPCError(w, http.StatusBadGateway, err.Error())
				return
			}
			if status != http.StatusOK {
				writeRPCError(w, status, extractConnectErrorMessage(body, "校验远程插件凭据失败"))
				return
			}
			var parsed struct {
				AccessToken string `json:"accessToken"`
				TokenType   string `json:"tokenType"`
				Expiry      string `json:"expiry"`
			}
			_ = json.Unmarshal(body, &parsed)
			// Security invariant: never forward raw accessToken secrets to browser/mobile UI state.
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":        true,
				"pluginId":  pluginID,
				"hasToken":  strings.TrimSpace(parsed.AccessToken) != "",
				"tokenType": strings.TrimSpace(parsed.TokenType),
				"expiry":    strings.TrimSpace(parsed.Expiry),
			})

		default:
			writeRPCError(w, http.StatusBadRequest, "不支持的远程插件操作")
		}

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
