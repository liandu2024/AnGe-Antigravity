package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/procutil"
)

var validBranchNameRe = regexp.MustCompile(`^[A-Za-z0-9._/\-]+$`)

type cachedSidecarTarget struct {
	id  string
	url *url.URL
}

var (
	sidecarUICacheMu   sync.RWMutex
	sidecarUICachePort int
	sidecarUICacheAt   time.Time
	sidecarUICacheList []cachedSidecarTarget
)

func invalidateSidecarUICache() {
	sidecarUICacheMu.Lock()
	sidecarUICacheAt = time.Time{}
	sidecarUICacheList = nil
	sidecarUICacheMu.Unlock()
}

// HandleMcpManage handles querying, toggling and refreshing MCP servers via
// GetMcpServerStates, ToggleMcpServer & RefreshMcpServers.
func (p *Proxy) HandleMcpManage(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if r.URL.Path == "/gateway/mcp/states" {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			writeRPCError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "GetMcpServerStates", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		var raw map[string]interface{}
		if len(bytes.TrimSpace(body)) > 0 {
			if err := json.Unmarshal(body, &raw); err != nil {
				writeRPCError(w, http.StatusBadGateway, i18n.T5For(uiLang, "上游 MCP 状态响应格式无效", "上游 MCP 狀態回應格式無效", "Invalid upstream MCP states response", "アップストリームの MCP 状態レスポンスが無効です", "Geçersiz üst akış MCP durum yanıtı"))
				return
			}
		}
		rawStates, _ := raw["states"].([]interface{})
		if rawStates == nil {
			rawStates, _ = raw["servers"].([]interface{})
		}
		if rawStates == nil {
			rawStates = []interface{}{}
		}
		servers := make([]map[string]interface{}, 0, len(rawStates))
		for _, item := range rawStates {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			entry := make(map[string]interface{}, len(m)+4)
			for k, v := range m {
				entry[k] = v
			}
			spec, _ := m["spec"].(map[string]interface{})
			serverInfo, _ := m["serverInfo"].(map[string]interface{})
			name := ""
			var candidates []interface{}
			candidates = append(candidates, m["serverName"])
			if spec != nil {
				candidates = append(candidates, spec["serverName"])
			}
			candidates = append(candidates, m["name"])
			if serverInfo != nil {
				candidates = append(candidates, serverInfo["name"])
			}
			for _, candidate := range candidates {
				if s, ok := candidate.(string); ok && strings.TrimSpace(s) != "" {
					name = strings.TrimSpace(s)
					break
				}
			}
			statusStr, _ := m["status"].(string)
			disabled := false
			if spec != nil {
				if d, ok := spec["disabled"].(bool); ok && d {
					disabled = true
				}
			}
			if d, ok := m["disabled"].(bool); ok && d {
				disabled = true
			}
			enabled := !disabled && !strings.Contains(strings.ToUpper(statusStr), "DISABLED")
			if e, ok := m["enabled"].(bool); ok && !e {
				enabled = false
			}
			toolCount := 0
			if tools, ok := m["tools"].([]interface{}); ok {
				toolCount = len(tools)
			} else if tc, ok := m["toolCount"].(float64); ok {
				toolCount = int(tc)
			}
			entry["serverName"] = name
			entry["enabled"] = enabled
			entry["toolCount"] = toolCount
			servers = append(servers, entry)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"servers": servers,
			"states":  rawStates,
		})
		return
	}

	if r.Method != http.MethodPost {
		writeRPCError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	switch r.URL.Path {
	case "/gateway/mcp/toggle":
		var req struct {
			ServerName string `json:"serverName"`
			Enabled    bool   `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi"))
			return
		}
		if strings.TrimSpace(req.ServerName) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "缺少 serverName", "缺少 serverName", "Missing serverName", "serverName が指定されていません", "serverName eksik"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "ToggleMcpServer", map[string]interface{}{
			"serverName": req.ServerName,
			"enabled":    req.Enabled,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "serverName": req.ServerName, "enabled": req.Enabled})
	case "/gateway/mcp/refresh":
		body, status, err := p.callUpstreamRPC(ctx, "RefreshMcpServers", map[string]interface{}{})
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

func normalizeMcpAppRawURI(rawURI string) string {
	s := strings.TrimSpace(rawURI)
	for i := 0; i < 2 && strings.Contains(s, "&"); i++ {
		next := strings.TrimSpace(html.UnescapeString(s))
		if next == s {
			break
		}
		s = next
	}
	return s
}

// extractMcpAppCtxID returns the gateway-attached context token `mgyAppCtx` from an embed URI, if present.
func extractMcpAppCtxID(rawURI string) string {
	trimmed := normalizeMcpAppRawURI(rawURI)
	if !strings.HasPrefix(strings.ToLower(trimmed), "ui://") {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.Query().Get("mgyAppCtx"))
}

// extractMcpAppCascadeAndStep extracts optional gateway routing hints `mgyCascade` and `mgyStep`
// from a ui:// embed URI (tolerating HTML-entity-escaped query strings such as `&amp;`).
func extractMcpAppCascadeAndStep(rawURI string) (cascadeID string, stepIdx int, hasStep bool) {
	trimmed := normalizeMcpAppRawURI(rawURI)
	if !strings.HasPrefix(strings.ToLower(trimmed), "ui://") {
		return "", -1, false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", -1, false
	}
	q := u.Query()
	cascadeID = strings.TrimSpace(q.Get("mgyCascade"))
	stepIdx = -1
	if rawStep := strings.TrimSpace(q.Get("mgyStep")); rawStep != "" {
		if n, parseErr := strconv.Atoi(rawStep); parseErr == nil && n >= 0 {
			stepIdx = n
			hasStep = true
		}
	}
	return cascadeID, stepIdx, hasStep
}

// parseMcpAppURIDetail extracts an optional explicit serverName/server query param,
// host fallback, and cleaned ui:// URI with routing-only query parameters stripped.
func parseMcpAppURIDetail(rawURI string) (explicitServer, hostFallback, cleanURI string) {
	trimmed := normalizeMcpAppRawURI(rawURI)
	if !strings.HasPrefix(strings.ToLower(trimmed), "ui://") {
		return "", "", trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", trimmed
	}
	q := u.Query()
	if sn := strings.TrimSpace(q.Get("serverName")); sn != "" {
		explicitServer = sn
	} else if sn := strings.TrimSpace(q.Get("server")); sn != "" {
		explicitServer = sn
	}
	q.Del("serverName")
	q.Del("server")
	q.Del("mgyAppCtx")
	q.Del("mgyStep")
	q.Del("mgyCascade")
	u.RawQuery = q.Encode()
	cleanURI = u.String()
	hostFallback = strings.TrimSpace(u.Host)
	return explicitServer, hostFallback, cleanURI
}

// parseMcpAppURI extracts an optional serverName and cleaned ui:// URI.
func parseMcpAppURI(rawURI string) (serverName, cleanURI string) {
	explicitServer, hostFallback, clean := parseMcpAppURIDetail(rawURI)
	if explicitServer != "" {
		return explicitServer, clean
	}
	return hostFallback, clean
}

// extractMcpAppResourceHTML normalizes HTML/text payloads returned by GetMcpAppResource.
func extractMcpAppResourceHTML(body []byte) (content, mimeType string) {
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", ""
	}
	pick := func(m map[string]interface{}) (string, string) {
		if m == nil {
			return "", ""
		}
		mt, _ := m["mimeType"].(string)
		for _, k := range []string{"html", "content", "text"} {
			if s, ok := m[k].(string); ok && s != "" {
				return s, mt
			}
		}
		return "", mt
	}
	if c, mt := pick(raw); c != "" {
		return c, mt
	}
	if res, ok := raw["resource"].(map[string]interface{}); ok {
		if c, mt := pick(res); c != "" {
			return c, mt
		}
	}
	if contents, ok := raw["contents"].([]interface{}); ok {
		for _, item := range contents {
			if m, ok := item.(map[string]interface{}); ok {
				if c, mt := pick(m); c != "" {
					return c, mt
				}
			}
		}
	}
	return "", ""
}

// fetchMcpAppResourceHTML fetches an MCP App ui:// resource via GetMcpAppResource,
// launching the MCP App automatically once if the server instance is not yet active.
func (p *Proxy) fetchMcpAppResourceHTML(ctx context.Context, rawURI, serverName string) (content, mimeType string, rawBody []byte, status int, err error) {
	explicitServer, hostFallback, cleanURI := parseMcpAppURIDetail(rawURI)
	serverName = strings.TrimSpace(serverName)
	if serverName != "" && explicitServer != "" && !strings.EqualFold(serverName, explicitServer) {
		return "", "", nil, http.StatusForbidden, fmt.Errorf("MCP serverName namespace mismatch")
	}
	if serverName == "" {
		if explicitServer != "" {
			serverName = explicitServer
		} else {
			serverName = hostFallback
		}
	}
	reqPayload := map[string]interface{}{
		"uri": cleanURI,
	}
	if serverName != "" {
		reqPayload["serverName"] = serverName
	}

	rawBody, status, err = p.callUpstreamRPCLong(ctx, "GetMcpAppResource", reqPayload)
	if err != nil {
		return "", "", rawBody, status, err
	}
	if status != http.StatusOK && serverName != "" {
		// Auto-launch MCP App once on first load when server instance isn't active yet.
		launchPayload := map[string]interface{}{
			"serverName": serverName,
			"uri":        cleanURI,
		}
		if _, lStatus, lErr := p.callUpstreamRPCLong(ctx, "LaunchMcpApp", launchPayload); lErr == nil && lStatus == http.StatusOK {
			rawBody, status, err = p.callUpstreamRPCLong(ctx, "GetMcpAppResource", reqPayload)
			if err != nil {
				return "", "", rawBody, status, err
			}
		}
	}
	trimmedRaw := strings.TrimSpace(rawURI)
	if status != http.StatusOK && trimmedRaw != "" && trimmedRaw != cleanURI {
		// Fallback for upstream MCP servers that expect original query parameters untouched.
		fallbackPayload := map[string]interface{}{
			"uri": trimmedRaw,
		}
		if serverName != "" {
			fallbackPayload["serverName"] = serverName
		}
		if fbBody, fbStatus, fbErr := p.callUpstreamRPCLong(ctx, "GetMcpAppResource", fallbackPayload); fbErr == nil && fbStatus == http.StatusOK {
			rawBody, status = fbBody, fbStatus
		}
	}
	if status != http.StatusOK {
		return "", "", rawBody, status, fmt.Errorf("GetMcpAppResource returned HTTP %d: %s", status, strings.TrimSpace(string(rawBody)))
	}
	content, mimeType = extractMcpAppResourceHTML(rawBody)
	return content, mimeType, rawBody, status, nil
}

// loadWrappedMcpAppHTML fetches an MCP App ui:// resource, resolves or hydrates its cached
// tool-input / tool-result context (priority: mgyAppCtx -> (cascadeID, mgyStep) -> latestByKey),
// and wraps full HTML documents in the Antigravity MCP Apps Host Wrapper.
func (p *Proxy) loadWrappedMcpAppHTML(
	ctx context.Context,
	rawURI, queryServerName, queryCascadeID, initialTheme string,
) (wrappedHTML, filename string, status int, err error) {
	normalizedURI := normalizeMcpAppRawURI(rawURI)
	appCtxID := extractMcpAppCtxID(normalizedURI)
	uriCascadeID, stepIdx, hasStep := extractMcpAppCascadeAndStep(normalizedURI)
	effectiveCascadeID := strings.TrimSpace(queryCascadeID)
	if effectiveCascadeID == "" {
		effectiveCascadeID = uriCascadeID
	}

	explicitServer, hostFallback, cleanURI := parseMcpAppURIDetail(normalizedURI)
	resolvedServer := strings.TrimSpace(queryServerName)
	if resolvedServer == "" {
		if explicitServer != "" {
			resolvedServer = explicitServer
		} else {
			resolvedServer = hostFallback
		}
	}

	content, _, _, status, err := p.fetchMcpAppResourceHTML(ctx, normalizedURI, strings.TrimSpace(queryServerName))
	if err != nil {
		return "", "", status, err
	}

	var appCtx mcpAppEmbedContext
	var okCtx bool
	wantsExact := appCtxID != "" || (effectiveCascadeID != "" && hasStep)
	if wantsExact {
		appCtx, okCtx = mcpAppCtxCache.LookupExact(appCtxID, effectiveCascadeID, stepIdx, hasStep)
		if !okCtx && effectiveCascadeID != "" {
			p.hydrateMcpAppContextFromCascade(ctx, effectiveCascadeID)
			appCtx, okCtx = mcpAppCtxCache.LookupExact(appCtxID, effectiveCascadeID, stepIdx, hasStep)
		}
	}
	if !okCtx {
		appCtx, okCtx = mcpAppCtxCache.LookupLatest(resolvedServer, cleanURI)
		if !okCtx && effectiveCascadeID != "" && !wantsExact {
			p.hydrateMcpAppContextFromCascade(ctx, effectiveCascadeID)
			appCtx, okCtx = mcpAppCtxCache.LookupLatest(resolvedServer, cleanURI)
		}
	}

	var ctxPtr *mcpAppEmbedContext
	if okCtx {
		ctxPtr = &appCtx
	}
	wrappedHTML = wrapMcpAppHostHTMLWithTheme(content, ctxPtr, initialTheme)

	filename = "mcp_app.html"
	if u, uErr := url.Parse(cleanURI); uErr == nil {
		if base := strings.TrimSpace(filepath.Base(u.Path)); base != "" && base != "." && base != "/" {
			filename = base
		} else if strings.TrimSpace(u.Host) != "" {
			filename = strings.TrimSpace(u.Host)
		}
	}
	return wrappedHTML, filename, http.StatusOK, nil
}

// HandleMcpApp bridges interactive <agent-embed> / MCP App lifecycle calls.
func (p *Proxy) HandleMcpApp(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/gateway/mcp/app/frame" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		rawURI := normalizeMcpAppRawURI(q.Get("uri"))
		if !strings.HasPrefix(strings.ToLower(rawURI), "ui://") {
			http.Error(w, "ui:// uri is required", http.StatusBadRequest)
			return
		}
		cascadeID := strings.TrimSpace(q.Get("cascade_id"))
		if cascadeID == "" {
			cascadeID = strings.TrimSpace(q.Get("cascadeId"))
		}
		serverName := strings.TrimSpace(q.Get("serverName"))
		theme := strings.TrimSpace(q.Get("theme"))

		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		wrappedHTML, _, status, err := p.loadWrappedMcpAppHTML(ctx, rawURI, serverName, cascadeID, theme)
		if err != nil {
			if status < 400 {
				status = http.StatusBadGateway
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(wrappedHTML)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(wrappedHTML))
		}
		return
	}

	switch r.URL.Path {
	case "/gateway/mcp/app/launch", "/gateway/mcp/app/call":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
	case "/gateway/mcp/app/resource":
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}

	var payload map[string]interface{}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&payload)
	}
	if payload == nil {
		payload = map[string]interface{}{}
		if r.Method == http.MethodGet {
			for k, vv := range r.URL.Query() {
				if len(vv) > 0 {
					payload[k] = vv[0]
				}
			}
		}
	}

	if r.URL.Path != "/gateway/mcp/app/call" {
		if uriStr, _ := payload["uri"].(string); uriStr != "" {
			explicitServer, hostFallback, cleanURI := parseMcpAppURIDetail(uriStr)
			payload["uri"] = cleanURI
			sn := ""
			if payload["serverName"] != nil {
				sn = strings.TrimSpace(fmt.Sprint(payload["serverName"]))
			}
			if sn == "" {
				if explicitServer != "" {
					payload["serverName"] = explicitServer
				} else if hostFallback != "" {
					payload["serverName"] = hostFallback
				}
			} else if explicitServer != "" && !strings.EqualFold(sn, explicitServer) {
				writeRPCError(w, http.StatusForbidden, "MCP serverName namespace mismatch")
				return
			}
		}
	}

	timeout := 15 * time.Second
	if r.URL.Path == "/gateway/mcp/app/call" {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	var rpcName string
	switch r.URL.Path {
	case "/gateway/mcp/app/launch":
		rpcName = "LaunchMcpApp"
	case "/gateway/mcp/app/resource":
		uriStr, _ := payload["uri"].(string)
		serverName, _ := payload["serverName"].(string)
		content, mimeType, body, status, err := p.fetchMcpAppResourceHTML(ctx, uriStr, serverName)
		if err != nil && len(body) == 0 {
			writeRPCError(w, status, err.Error())
			return
		}
		if status == http.StatusOK && content != "" {
			var merged map[string]interface{}
			if json.Unmarshal(body, &merged) == nil && merged != nil {
				if _, has := merged["content"]; !has {
					merged["content"] = content
				}
				if mimeType != "" {
					if _, has := merged["mimeType"]; !has {
						merged["mimeType"] = mimeType
					}
				}
				if out, mErr := json.Marshal(merged); mErr == nil {
					body = out
				}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	case "/gateway/mcp/app/call":
		firstString := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := payload[k]; ok && v != nil {
					if s := strings.TrimSpace(fmt.Sprint(v)); s != "" && s != "<nil>" {
						return s
					}
				}
			}
			return ""
		}

		rawAppURI := firstString("appResourceUri", "appUri", "uri")
		appCtxID := extractMcpAppCtxID(rawAppURI)
		uriCascadeID, stepIdx, hasStep := extractMcpAppCascadeAndStep(rawAppURI)
		explicitServer, hostFallback, cleanAppURI := parseMcpAppURIDetail(rawAppURI)

		sn := firstString("serverName")
		if sn == "" {
			if explicitServer != "" {
				sn = explicitServer
			} else if hostFallback != "" {
				sn = hostFallback
			}
		} else if explicitServer != "" && !strings.EqualFold(sn, explicitServer) {
			writeRPCError(w, http.StatusForbidden, "MCP serverName namespace mismatch")
			return
		}

		toolName := firstString("toolName", "name")
		argumentsJSON := firstString("argumentsJson")
		if argumentsJSON == "" {
			if rawArgs, ok := payload["arguments"]; ok && rawArgs != nil {
				if b, mErr := json.Marshal(rawArgs); mErr == nil {
					argumentsJSON = string(b)
				}
			}
		}
		if argumentsJSON == "" {
			argumentsJSON = "{}"
		}

		cascadeID := firstString("cascadeId", "cascade_id")
		if cascadeID == "" {
			cascadeID = uriCascadeID
		}
		if cascadeID == "" {
			if cachedCtx, ok := mcpAppCtxCache.LookupWithStep(appCtxID, uriCascadeID, stepIdx, hasStep, sn, cleanAppURI); ok && cachedCtx.CascadeID != "" {
				cascadeID = cachedCtx.CascadeID
			}
		}

		callPayload := map[string]interface{}{
			"serverName":    sn,
			"toolName":      toolName,
			"argumentsJson": argumentsJSON,
		}
		if cleanAppURI != "" {
			callPayload["appResourceUri"] = cleanAppURI
		}
		if cascadeID != "" {
			callPayload["cascadeId"] = cascadeID
		}

		body, status, err := p.callUpstreamRPCLong(ctx, "CallMcpAppTool", callPayload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		// Unwrap Antigravity's {"callToolResultJson": "..."} envelope so standard MCP App clients
		// (e.g. Stitch Project Viewer) receive the raw MCP CallToolResult directly.
		if status == http.StatusOK {
			var env map[string]interface{}
			if json.Unmarshal(body, &env) == nil {
				if resStr, ok := env["callToolResultJson"].(string); ok && strings.TrimSpace(resStr) != "" {
					trimmedRes := strings.TrimSpace(resStr)
					if json.Valid([]byte(trimmedRes)) {
						body = []byte(trimmedRes)
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	default:
		http.NotFound(w, r)
		return
	}

	body, status, err := p.callUpstreamRPCLong(ctx, rpcName, payload)
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

const maxSidecarRewriteBytes = 10 << 20 // 10MB cap for HTML/CSS rewriting

var (
	reSidecarHTMLAttr      = regexp.MustCompile(`(?i)(\s(?:src|href|action|poster|data)\s*=\s*)(["'])(/[^/"'][^"']*|/)(["'])`)
	reSidecarHTMLSrcset    = regexp.MustCompile(`(?i)(\ssrcset\s*=\s*)(["'])([^"']*)(["'])`)
	reSidecarHeadTag       = regexp.MustCompile(`(?i)<head\b[^>]*>`)
	reSidecarCSSURL        = regexp.MustCompile(`(?i)(url\(\s*)(["']?)(/[^/"')][^"')]*|/)(["']?\s*\))`)
	reSidecarSetCookiePath = regexp.MustCompile(`(?i)(;\s*Path=)/(\s*(?:;|$))`)
)

func shouldStripSidecarCookie(name string) bool {
	lowerName := strings.ToLower(strings.TrimSpace(name))
	if lowerName == "csrftoken" || lowerName == "csrf_token" ||
		lowerName == "agy_sess" || lowerName == "agy_dt" || lowerName == "agy_sidecar_st" ||
		strings.HasPrefix(lowerName, "mgy_") {
		return true
	}
	return false
}

func rewriteSidecarSetCookiePath(cookieHeader string, prefix string) string {
	scoped := strings.TrimRight(prefix, "/") + "/"
	return reSidecarSetCookiePath.ReplaceAllString(cookieHeader, "${1}"+scoped+"${2}")
}

func rewriteSidecarRootPath(pathVal string, prefix string) string {
	if !strings.HasPrefix(pathVal, "/") || strings.HasPrefix(pathVal, "//") {
		return pathVal
	}
	if strings.HasPrefix(pathVal, "/gateway/sidecar-ui/") || pathVal == prefix || strings.HasPrefix(pathVal, prefix+"/") {
		return pathVal
	}
	return prefix + pathVal
}

func rewriteSidecarSrcset(raw string, prefix string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	var out []string
	i, n := 0, len(raw)
	isWS := func(b byte) bool {
		return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
	}
	for i < n {
		for i < n && (raw[i] == ',' || isWS(raw[i])) {
			i++
		}
		if i >= n {
			break
		}
		uStart := i
		for i < n && !isWS(raw[i]) {
			i++
		}
		urlPart := raw[uStart:i]
		hasTrailComma := false
		for len(urlPart) > 0 && urlPart[len(urlPart)-1] == ',' {
			urlPart = urlPart[:len(urlPart)-1]
			hasTrailComma = true
		}
		desc := ""
		if !hasTrailComma {
			dStart := i
			for i < n && raw[i] != ',' {
				i++
			}
			desc = strings.TrimSpace(raw[dStart:i])
			if i < n && raw[i] == ',' {
				i++
			}
		}
		nu := rewriteSidecarRootPath(urlPart, prefix)
		if desc != "" {
			out = append(out, nu+" "+desc)
		} else if nu != "" {
			out = append(out, nu)
		}
	}
	if len(out) == 0 {
		return raw
	}
	return strings.Join(out, ", ")
}

func sidecarRuntimeShimScript(prefix string) string {
	quotedPrefix, _ := json.Marshal(prefix)
	safePrefix := strings.ReplaceAll(string(quotedPrefix), "<", `\u003c`)
	return `<script>(function(){if(window.__MGY_SIDECAR_PREFIX__)return;var P=` + safePrefix + `;window.__MGY_SIDECAR_PREFIX__=P;` +
		`function rw(u){if(typeof u!=="string"||!u)return u;if(u.charAt(0)==="/"&&u.charAt(1)!=="/"){if(u===P||u.indexOf(P+"/")===0||u.indexOf("/gateway/")===0)return u;return P+u;}if(/^(https?|wss?):\/\//i.test(u)){try{var parsed=new URL(u,location.href);if(parsed.host===location.host){var p=parsed.pathname||"/";if(p.charAt(0)==="/"&&p!==P&&p.indexOf(P+"/")!==0&&p.indexOf("/gateway/")!==0){parsed.pathname=P+p;return parsed.toString();}}}catch(_){}}return u;}` +
		`function rwSrcset(s){if(typeof s!=="string"||!s)return s;var out=[],i=0,n=s.length;while(i<n){while(i<n&&(s.charAt(i)===","||/\s/.test(s.charAt(i))))i++;if(i>=n)break;var uStart=i;while(i<n&&!/\s/.test(s.charAt(i)))i++;var url=s.slice(uStart,i);var hasTrailComma=false;while(url.length>0&&url.charAt(url.length-1)===","){url=url.slice(0,-1);hasTrailComma=true;}var desc="";if(!hasTrailComma){var dStart=i;while(i<n&&s.charAt(i)!==",")i++;desc=s.slice(dStart,i).trim();if(i<n&&s.charAt(i)===",")i++;}var nu=rw(url);if(desc)out.push(nu+" "+desc);else if(nu)out.push(nu);}return out.length?out.join(", "):s;}` +
		`var origFetch=window.fetch;if(typeof origFetch==="function"){window.fetch=function(input,init){try{if(typeof input==="string"){input=rw(input);}else if(typeof URL!=="undefined"&&input instanceof URL){input=rw(input.toString());}else if(typeof Request!=="undefined"&&input instanceof Request){var nu=rw(input.url);if(nu!==input.url){input=new Request(nu,input);}}}catch(_){}return origFetch.call(this,input,init);};}` +
		`if(typeof XMLHttpRequest!=="undefined"&&XMLHttpRequest.prototype&&XMLHttpRequest.prototype.open){var origOpen=XMLHttpRequest.prototype.open;XMLHttpRequest.prototype.open=function(method,url){try{if(typeof url==="string"){arguments[1]=rw(url);}else if(typeof URL!=="undefined"&&url instanceof URL){arguments[1]=rw(url.toString());}}catch(_){}return origOpen.apply(this,arguments);};}` +
		`if(typeof window.EventSource==="function"){var OrigES=window.EventSource;window.EventSource=function(url,cfg){var u=typeof url==="string"?rw(url):(typeof URL!=="undefined"&&url instanceof URL?rw(url.toString()):url);return arguments.length>1?new OrigES(u,cfg):new OrigES(u);};window.EventSource.prototype=OrigES.prototype;}` +
		`if(typeof window.WebSocket==="function"){var OrigWS=window.WebSocket;window.WebSocket=function(url,protos){var u=typeof url==="string"?rw(url):(typeof URL!=="undefined"&&url instanceof URL?rw(url.toString()):url);return arguments.length>1?new OrigWS(u,protos):new OrigWS(u);};window.WebSocket.prototype=OrigWS.prototype;}` +
		`if(navigator&&typeof navigator.sendBeacon==="function"){var origBeacon=navigator.sendBeacon.bind(navigator);navigator.sendBeacon=function(url,data){return origBeacon(rw(url),data);};}` +
		`var TAG_ATTRS={IMG:{src:1,srcset:2},SOURCE:{src:1,srcset:2},SCRIPT:{src:1},LINK:{href:1},AUDIO:{src:1},VIDEO:{src:1,poster:1},IFRAME:{src:1},EMBED:{src:1},OBJECT:{data:1},FORM:{action:1},IMAGE:{href:1,"xlink:href":1}};` +
		`function rwVal(kind,v){return kind===2?rwSrcset(v):rw(v);}` +
		`var origSetAttr=(typeof Element!=="undefined"&&Element.prototype&&typeof Element.prototype.setAttribute==="function")?Element.prototype.setAttribute:null;` +
		`if(origSetAttr){Element.prototype.setAttribute=function(name,val){try{var tn=this&&this.tagName?String(this.tagName).toUpperCase():"";var map=TAG_ATTRS[tn];if(map&&typeof val==="string"){var kind=map[String(name||"").toLowerCase()];if(kind)val=rwVal(kind,val);}}catch(_){}return origSetAttr.call(this,name,val);};}` +
		`var origSetAttrNS=(typeof Element!=="undefined"&&Element.prototype&&typeof Element.prototype.setAttributeNS==="function")?Element.prototype.setAttributeNS:null;` +
		`if(origSetAttrNS){Element.prototype.setAttributeNS=function(ns,name,val){try{var tn=this&&this.tagName?String(this.tagName).toUpperCase():"";var map=TAG_ATTRS[tn];if(map&&typeof val==="string"){var ln=String(name||"").toLowerCase();var kind=map[ln]||(ln==="href"?map["xlink:href"]:0);if(kind)val=rwVal(kind,val);}}catch(_){}return origSetAttrNS.call(this,ns,name,val);};}` +
		`function patchProp(ctor,prop,kind){try{if(typeof ctor==="undefined"||!ctor||!ctor.prototype)return;var d=Object.getOwnPropertyDescriptor(ctor.prototype,prop);if(!d||typeof d.set!=="function")return;Object.defineProperty(ctor.prototype,prop,{configurable:true,enumerable:d.enumerable,get:d.get,set:function(v){if(typeof v==="string")v=rwVal(kind,v);return d.set.call(this,v);}});}catch(_){}}` +
		`if(typeof HTMLImageElement!=="undefined"){patchProp(HTMLImageElement,"src",1);patchProp(HTMLImageElement,"srcset",2);}` +
		`if(typeof HTMLScriptElement!=="undefined"){patchProp(HTMLScriptElement,"src",1);}` +
		`if(typeof HTMLLinkElement!=="undefined"){patchProp(HTMLLinkElement,"href",1);}` +
		`if(typeof HTMLSourceElement!=="undefined"){patchProp(HTMLSourceElement,"src",1);patchProp(HTMLSourceElement,"srcset",2);}` +
		`if(typeof HTMLMediaElement!=="undefined"){patchProp(HTMLMediaElement,"src",1);}` +
		`if(typeof HTMLVideoElement!=="undefined"){patchProp(HTMLVideoElement,"poster",1);}` +
		`if(typeof HTMLIFrameElement!=="undefined"){patchProp(HTMLIFrameElement,"src",1);}` +
		`if(typeof HTMLEmbedElement!=="undefined"){patchProp(HTMLEmbedElement,"src",1);}` +
		`if(typeof HTMLObjectElement!=="undefined"){patchProp(HTMLObjectElement,"data",1);}` +
		`if(typeof HTMLFormElement!=="undefined"){patchProp(HTMLFormElement,"action",1);}` +
		`var HTML_TAG_QUICK=/<(?:img|source|script|link|audio|video|iframe|embed|object|form|image)\b/i;` +
		`var HTML_TAG_RE=/<(img|source|script|link|audio|video|iframe|embed|object|form|image)\b((?:[^>"']|"[^"]*"|'[^']*')*)>/gi;` +
		`var HTML_ATTR_RE=/(\s)((?:xlink:)?href|srcset|src|poster|data|action)(\s*=\s*)(?:"([^"]*)"|'([^']*)'|([^\s"'=<>\x60]+))/gi;` +
		`function rwHTML(html){if(typeof html!=="string"||!html||!HTML_TAG_QUICK.test(html))return html;return html.replace(HTML_TAG_RE,function(full,tag,attrs){var map=TAG_ATTRS[String(tag||"").toUpperCase()];if(!map||!attrs)return full;var nextAttrs=attrs.replace(HTML_ATTR_RE,function(am,ws,an,eq,dq,sq,uq){var kind=map[String(an||"").toLowerCase()];if(!kind)return am;if(dq!==undefined){var nq=rwVal(kind,dq);return nq===dq?am:ws+an+eq+'"'+nq+'"';}if(sq!==undefined){var ns=rwVal(kind,sq);return ns===sq?am:ws+an+eq+"'"+ns+"'";}if(uq!==undefined){var nu=rwVal(kind,uq);return nu===uq?am:ws+an+eq+nu;}return am;});return nextAttrs===attrs?full:"<"+tag+nextAttrs+">";});}` +
		`function patchHTMLProp(ctor,prop){try{if(typeof ctor==="undefined"||!ctor||!ctor.prototype)return false;var d=Object.getOwnPropertyDescriptor(ctor.prototype,prop);if(!d||typeof d.set!=="function")return false;Object.defineProperty(ctor.prototype,prop,{configurable:true,enumerable:d.enumerable,get:d.get,set:function(v){if(typeof v==="string")v=rwHTML(v);return d.set.call(this,v);}});return true;}catch(_){return false;}}` +
		`if(typeof Element!=="undefined"){if(!patchHTMLProp(Element,"innerHTML")&&typeof HTMLElement!=="undefined")patchHTMLProp(HTMLElement,"innerHTML");if(!patchHTMLProp(Element,"outerHTML")&&typeof HTMLElement!=="undefined")patchHTMLProp(HTMLElement,"outerHTML");if(Element.prototype&&typeof Element.prototype.insertAdjacentHTML==="function"){var origIAH=Element.prototype.insertAdjacentHTML;Element.prototype.insertAdjacentHTML=function(pos,text){if(typeof text==="string")text=rwHTML(text);return origIAH.call(this,pos,text);};}}` +
		`if(typeof ShadowRoot!=="undefined"){patchHTMLProp(ShadowRoot,"innerHTML");}` +
		`var XLINK_NS="http://www.w3.org/1999/xlink";` +
		`var FIX_SELECTOR="img[src],img[srcset],source[src],source[srcset],script[src],link[href],audio[src],video[src],video[poster],iframe[src],embed[src],object[data],form[action],image";` +
		`function fixEl(el){if(!el||el.nodeType!==1)return;var tn=el.tagName?String(el.tagName).toUpperCase():"";var map=TAG_ATTRS[tn];if(!map)return;for(var attr in map){if(!Object.prototype.hasOwnProperty.call(map,attr))continue;if(attr==="xlink:href"){var xcur=(typeof el.getAttributeNS==="function"?el.getAttributeNS(XLINK_NS,"href"):null)||el.getAttribute("xlink:href");if(xcur){var xnext=rwVal(map[attr],xcur);if(xnext!==xcur){if(origSetAttrNS)origSetAttrNS.call(el,XLINK_NS,"xlink:href",xnext);else if(origSetAttr)origSetAttr.call(el,"xlink:href",xnext);}}continue;}var cur=el.getAttribute(attr);if(!cur)continue;var next=rwVal(map[attr],cur);if(next!==cur&&origSetAttr){origSetAttr.call(el,attr,next);}}}` +
		`function scanNode(root){if(!root||root.nodeType!==1)return;fixEl(root);if(typeof root.querySelectorAll==="function"){var list=root.querySelectorAll(FIX_SELECTOR);for(var i=0;i<list.length;i++)fixEl(list[i]);}}` +
		`if(typeof MutationObserver==="function"){var obs=new MutationObserver(function(muts){for(var i=0;i<muts.length;i++){var m=muts[i];if(m.type==="attributes"){fixEl(m.target);}else if(m.addedNodes&&m.addedNodes.length){for(var j=0;j<m.addedNodes.length;j++){var n=m.addedNodes[j];if(n&&n.nodeType===1)scanNode(n);}}}});function startObs(){if(!document.documentElement)return;try{obs.observe(document.documentElement,{childList:true,subtree:true,attributes:true,attributeFilter:["src","srcset","href","xlink:href","poster","data","action"]});scanNode(document.documentElement);}catch(_){}}if(document.documentElement){startObs();}else{document.addEventListener("DOMContentLoaded",startObs,{once:true});}}` +
		`})();</script>`
}

func rewriteSidecarHTML(body []byte, prefix string) []byte {
	return rewriteSidecarHTMLWithLang(body, prefix, i18n.LangEn)
}

func rewriteSidecarHTMLWithLang(body []byte, prefix, lang string) []byte {
	s := string(body)

	s = reSidecarHTMLAttr.ReplaceAllStringFunc(s, func(match string) string {
		parts := reSidecarHTMLAttr.FindStringSubmatch(match)
		if len(parts) != 5 {
			return match
		}
		pathVal := parts[3]
		rewrittenPath := rewriteSidecarRootPath(pathVal, prefix)
		if rewrittenPath == pathVal {
			return match
		}
		return parts[1] + parts[2] + rewrittenPath + parts[4]
	})
	s = reSidecarHTMLSrcset.ReplaceAllStringFunc(s, func(match string) string {
		parts := reSidecarHTMLSrcset.FindStringSubmatch(match)
		if len(parts) != 5 {
			return match
		}
		rewritten := rewriteSidecarSrcset(parts[3], prefix)
		if rewritten == parts[3] {
			return match
		}
		return parts[1] + parts[2] + rewritten + parts[4]
	})

	shim := sidecarRuntimeShimScript(prefix)
	if !strings.Contains(s, "window.__MGY_SIDECAR_PREFIX__") {
		if loc := reSidecarHeadTag.FindStringIndex(s); loc != nil {
			s = s[:loc[1]] + "\n  " + shim + s[loc[1]:]
		} else {
			s = shim + s
		}
	}

	if !strings.Contains(s, "window.__MGY_SIDECAR_RADIUS__") {
		radShim := sidecarGlobalRadiusScript()
		if loc := reSidecarHeadTag.FindStringIndex(s); loc != nil {
			s = s[:loc[1]] + "\n  " + radShim + s[loc[1]:]
		} else {
			s = radShim + s
		}
	}

	// Sync localization with Desktop Workbench language for Swarm Board and other non-self-localized sidecars.
	normLang := i18n.NormalizeLang(lang)
	isUsageMonitor := strings.Contains(strings.ToLower(prefix), "usage-monitor") || reUsageMonitorSignature.MatchString(s)
	isSwarm := strings.Contains(strings.ToLower(prefix), "swarm") || reSwarmBoardSignature.MatchString(s)
	if normLang != i18n.LangEn && !isUsageMonitor {
		if !strings.Contains(s, "/gateway/host-native-i18n.js") {
			if ptTag := powertoolsNativeI18nScriptTag(normLang); ptTag != "" {
				if loc := reSidecarHeadTag.FindStringIndex(s); loc != nil {
					s = s[:loc[1]] + "\n  " + ptTag + s[loc[1]:]
				} else {
					s = ptTag + s
				}
			}
		}
		if !strings.Contains(s, "window.__MGY_SIDECAR_L10N__") {
			if l10nShim := sidecarHostI18nScript(normLang, isSwarm); l10nShim != "" {
				if loc := reSidecarHeadTag.FindStringIndex(s); loc != nil {
					s = s[:loc[1]] + "\n  " + l10nShim + s[loc[1]:]
				} else {
					s = l10nShim + s
				}
			}
		}
	}
	// Inject Swarm Sidecar AI translation bridge independently of workbench UI lang so
	// swarmTranslateEnabled works whenever the user configures a non-English target language.
	if isSwarm && !strings.Contains(s, "/gateway/swarm-ai-translate.js") {
		aiTag := swarmSidecarAITranslateScriptTag()
		if loc := reSidecarHeadTag.FindStringIndex(s); loc != nil {
			s = s[:loc[1]] + "\n  " + aiTag + s[loc[1]:]
		} else {
			s = aiTag + s
		}
	}
	return []byte(s)
}

func rewriteSidecarCSS(body []byte, prefix string) []byte {
	s := string(body)
	s = reSidecarCSSURL.ReplaceAllStringFunc(s, func(match string) string {
		parts := reSidecarCSSURL.FindStringSubmatch(match)
		if len(parts) != 5 {
			return match
		}
		pathVal := parts[3]
		if strings.HasPrefix(pathVal, "/gateway/sidecar-ui/") || pathVal == prefix || strings.HasPrefix(pathVal, prefix+"/") {
			return match
		}
		return parts[1] + parts[2] + prefix + pathVal + parts[4]
	})
	return []byte(s)
}

func isValidPortNumber(portStr string) bool {
	if portStr == "" {
		return false
	}
	p, err := strconv.Atoi(portStr)
	return err == nil && p >= 1 && p <= 65535
}

func (p *Proxy) fetchSidecarTargets(ctx context.Context, forceRefresh bool) []cachedSidecarTarget {
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return nil
	}

	const sidecarCacheTTL = 3 * time.Second
	now := time.Now()

	if !forceRefresh {
		sidecarUICacheMu.RLock()
		if sidecarUICachePort == port && len(sidecarUICacheList) > 0 && now.Sub(sidecarUICacheAt) < sidecarCacheTTL {
			targets := sidecarUICacheList
			sidecarUICacheMu.RUnlock()
			return targets
		}
		sidecarUICacheMu.RUnlock()
	}

	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	body, status, err := p.callUpstreamRPC(c, "GetSidecars", map[string]interface{}{})
	cancel()
	if err != nil || status != http.StatusOK {
		return nil
	}

	var up struct {
		Sidecars []struct {
			SidecarID string `json:"sidecarId"`
			ID        string `json:"id"`
			WebPort   int    `json:"webPort"`
			WebUIPort int    `json:"webUiPort"`
			BaseURL   string `json:"baseUrl"`
			WebUIURL  string `json:"webUiUrl"`
		} `json:"sidecars"`
	}
	if json.Unmarshal(body, &up) != nil {
		return nil
	}

	fetched := make([]cachedSidecarTarget, 0, len(up.Sidecars))
	for _, sc := range up.Sidecars {
		id := strings.TrimSpace(firstNonEmpty(sc.SidecarID, sc.ID))
		if id == "" {
			continue
		}
		var candidateURL *url.URL
		if rawURL := strings.TrimSpace(firstNonEmpty(sc.BaseURL, sc.WebUIURL)); rawURL != "" {
			if u, pErr := url.Parse(rawURL); pErr == nil && isLoopbackHost(u.Hostname()) {
				candidateURL = u
			}
		}
		if candidateURL == nil {
			webPort := sc.WebPort
			if webPort <= 0 {
				webPort = sc.WebUIPort
			}
			if webPort > 0 {
				if u, pErr := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", webPort)); pErr == nil {
					candidateURL = u
				}
			}
		}
		if candidateURL != nil {
			fetched = append(fetched, cachedSidecarTarget{id: id, url: candidateURL})
		}
	}

	sidecarUICacheMu.Lock()
	sidecarUICachePort = port
	sidecarUICacheAt = time.Now()
	sidecarUICacheList = fetched
	sidecarUICacheMu.Unlock()
	return fetched
}

func (p *Proxy) resolveSidecarTargetByPort(ctx context.Context, portStr string) (target *url.URL, matchedID string) {
	if !isValidPortNumber(portStr) {
		return nil, ""
	}
	targets := p.fetchSidecarTargets(ctx, false)
	for pass := 0; pass < 2; pass++ {
		for _, sc := range targets {
			if sc.url != nil && sc.url.Port() == portStr {
				cloned := *sc.url
				return &cloned, sc.id
			}
		}
		if pass == 0 {
			invalidateSidecarUICache()
			targets = p.fetchSidecarTargets(ctx, true)
		}
	}
	return nil, ""
}

// HandleSidecarUI reverse-proxies /gateway/sidecar-ui/<sidecarID>/* to the local sidecar web UI port.
// Supports both standalone sidecars ("my-sidecar"), namespaced plugin sidecars ("<plugin>/<folder>"),
// and validated loopback port mapping ("_port/<port>/*").
func (p *Proxy) HandleSidecarUI(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/gateway/sidecar-ui/")
	if strings.TrimSpace(trimmed) == "" {
		http.Error(w, "Missing sidecar ID", http.StatusBadRequest)
		return
	}

	var targetBase *url.URL
	var matchedID, rest string
	var hasTrailingSlash bool

	cleanTrimmed := strings.TrimLeft(trimmed, "/")
	if strings.HasPrefix(cleanTrimmed, "_port/") {
		after := strings.TrimPrefix(cleanTrimmed, "_port/")
		var portStr string
		if slashIdx := strings.IndexByte(after, '/'); slashIdx >= 0 {
			portStr = after[:slashIdx]
			rest = after[slashIdx+1:]
			hasTrailingSlash = true
		} else {
			portStr = after
			rest = ""
			hasTrailingSlash = false
		}

		targetBase, matchedID = p.resolveSidecarTargetByPort(r.Context(), portStr)
		if targetBase == nil || matchedID == "" {
			http.Error(w, "Sidecar web UI not running or not found", http.StatusBadGateway)
			return
		}

		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			q := r.URL.Query()
			q.Del("ticket")
			redir := "/gateway/sidecar-ui/" + matchedID + "/" + rest
			if encoded := q.Encode(); encoded != "" {
				redir += "?" + encoded
			}
			http.Redirect(w, r, redir, http.StatusTemporaryRedirect)
			return
		}
	} else {
		targetBase, matchedID, rest, hasTrailingSlash = p.resolveSidecarUITarget(r.Context(), trimmed)
		if targetBase == nil || matchedID == "" {
			http.Error(w, "Sidecar web UI not running or not found", http.StatusBadGateway)
			return
		}

		// Ensure bare "/gateway/sidecar-ui/<matchedID>" (no trailing slash) redirects to "<matchedID>/"
		// on GET/HEAD so relative assets like <script src="app.js"> resolve inside the sidecar root.
		if rest == "" && !hasTrailingSlash && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			q := r.URL.Query()
			q.Del("ticket")
			redir := r.URL.Path + "/"
			if encoded := q.Encode(); encoded != "" {
				redir += "?" + encoded
			}
			http.Redirect(w, r, redir, http.StatusTemporaryRedirect)
			return
		}
	}

	subPath := "/"
	if rest != "" {
		subPath = "/" + rest
	}
	rawSubPath := ""
	if r.URL.RawPath != "" {
		rawTrimmed := strings.TrimLeft(strings.TrimPrefix(r.URL.RawPath, "/gateway/sidecar-ui/"), "/")
		if strings.HasPrefix(rawTrimmed, matchedID+"/") {
			candidateRaw := "/" + strings.TrimPrefix(rawTrimmed, matchedID+"/")
			if unescaped, uErr := url.PathUnescape(candidateRaw); uErr == nil && unescaped == subPath {
				rawSubPath = candidateRaw
			}
		} else if rawTrimmed == matchedID {
			rawSubPath = "/"
		}
	}
	prefix := "/gateway/sidecar-ui/" + matchedID
	upstreamToken := targetBase.Query().Get("token")
	upstreamBase := &url.URL{
		Scheme: targetBase.Scheme,
		Host:   targetBase.Host,
	}

	sidecarLang := ResolveDesktopLang(r)
	rp := httputil.NewSingleHostReverseProxy(upstreamBase)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.URL.Path = subPath
		req.URL.RawPath = rawSubPath

		q := req.URL.Query()
		q.Del("ticket")
		if upstreamToken != "" && !q.Has("token") {
			q.Set("token", upstreamToken)
		}
		req.URL.RawQuery = q.Encode()

		// Strip gateway auth & upstream CSRF cookies before forwarding to local sidecar process,
		// while preserving sidecar's own session cookies (e.g. agy_sidecar_swarm_swarm_board).
		if cookies := req.Cookies(); len(cookies) > 0 {
			req.Header.Del("Cookie")
			for _, c := range cookies {
				if shouldStripSidecarCookie(c.Name) {
					continue
				}
				req.AddCookie(c)
			}
		}

		req.Host = upstreamBase.Host
		originBase := upstreamBase.Scheme + "://" + upstreamBase.Host
		if req.Header.Get("Origin") != "" {
			req.Header.Set("Origin", originBase)
		}
		if req.Header.Get("Referer") != "" {
			req.Header.Set("Referer", originBase+subPath)
		}
		if !strings.EqualFold(req.Header.Get("Upgrade"), "websocket") {
			req.Header.Del("Accept-Encoding")
		}
	}
	rp.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("X-Frame-Options")
		resp.Header.Del("Content-Security-Policy")

		if loc := resp.Header.Get("Location"); loc != "" {
			if strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") && !strings.HasPrefix(loc, "/gateway/sidecar-ui/") {
				resp.Header.Set("Location", prefix+loc)
			}
		}

		if setCookies := resp.Header.Values("Set-Cookie"); len(setCookies) > 0 {
			resp.Header.Del("Set-Cookie")
			for _, sc := range setCookies {
				resp.Header.Add("Set-Cookie", rewriteSidecarSetCookiePath(sc, prefix))
			}
		}

		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		isHTML := strings.Contains(ct, "text/html")
		isCSS := strings.Contains(ct, "text/css")
		if !isHTML && !isCSS {
			return nil
		}

		// Do not buffer oversized responses.
		if resp.ContentLength > maxSidecarRewriteBytes {
			return nil
		}

		var reader io.ReadCloser = resp.Body
		isGzip := strings.EqualFold(strings.TrimSpace(resp.Header.Get("Content-Encoding")), "gzip")
		if isGzip {
			gzr, err := gzip.NewReader(resp.Body)
			if err != nil {
				return nil
			}
			reader = gzr
		}

		limited := io.LimitReader(reader, maxSidecarRewriteBytes+1)
		rawBody, err := io.ReadAll(limited)
		_ = reader.Close()
		if isGzip {
			_ = resp.Body.Close()
		}
		if err != nil {
			return err
		}
		if int64(len(rawBody)) > maxSidecarRewriteBytes {
			resp.Body = io.NopCloser(bytes.NewReader(rawBody))
			resp.ContentLength = int64(len(rawBody))
			resp.Header.Set("Content-Length", strconv.Itoa(len(rawBody)))
			resp.Header.Del("Content-Encoding")
			resp.Header.Del("ETag")
			return nil
		}

		var rewritten []byte
		if isHTML {
			rewritten = rewriteSidecarHTMLWithLang(rawBody, prefix, sidecarLang)
			resp.Header.Add("Vary", "Cookie, Accept-Language")
		} else {
			rewritten = rewriteSidecarCSS(rawBody, prefix)
		}

		resp.Body = io.NopCloser(bytes.NewReader(rewritten))
		resp.ContentLength = int64(len(rewritten))
		resp.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
		resp.Header.Del("Content-Encoding")
		resp.Header.Del("ETag")
		return nil
	}
	rp.ErrorHandler = func(rw http.ResponseWriter, _ *http.Request, _ error) {
		invalidateSidecarUICache()
		http.Error(rw, "Sidecar web UI unreachable", http.StatusBadGateway)
	}
	rp.ServeHTTP(w, r)
}

func (p *Proxy) resolveSidecarUITarget(ctx context.Context, trimmedPath string) (target *url.URL, matchedID string, rest string, hasTrailingSlash bool) {
	targets := p.fetchSidecarTargets(ctx, false)
	if len(targets) == 0 {
		return nil, "", "", false
	}

	cleanTrimmed := strings.TrimLeft(trimmedPath, "/")
	for _, sc := range targets {
		id := sc.id
		var candidateRest string
		var candidateTrailing bool
		if cleanTrimmed == id {
			candidateRest = ""
			candidateTrailing = false
		} else if strings.HasPrefix(cleanTrimmed, id+"/") {
			candidateRest = strings.TrimPrefix(cleanTrimmed, id+"/")
			candidateTrailing = true
		} else {
			continue
		}

		// Prefer the longest matching sidecar ID (e.g. "plugin/panel" over "plugin").
		if len(id) <= len(matchedID) {
			continue
		}
		cloned := *sc.url
		target = &cloned
		matchedID = id
		rest = candidateRest
		hasTrailingSlash = candidateTrailing
	}
	return target, matchedID, rest, hasTrailingSlash
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

// HandleAutomationCreateDelete creates or removes scheduled sidecar definitions on disk + upstream ManageSidecar.
func (p *Proxy) HandleAutomationCreateDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		writeRPCError(w, http.StatusInternalServerError, "cannot determine user home")
		return
	}
	configDir := filepath.Join(home, ".gemini", "config")
	sidecarsDir := filepath.Join(configDir, "sidecars")

	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/automations/create":
		var req struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Description string `json:"description"`
			Cron        string `json:"cron"`
			Schedule    string `json:"schedule"`
			Model       string `json:"model"`
			ProjectID   string `json:"projectId"`
			Prompt            string `json:"prompt"`
			Enabled           *bool  `json:"enabled"`
			ReuseConversation *bool  `json:"reuseConversation"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi"))
			return
		}
		cronExpr := firstNonEmpty(req.Cron, req.Schedule)
		if strings.TrimSpace(cronExpr) == "" || strings.TrimSpace(req.Prompt) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang,
				"请填写 Cron 表达式和执行提示词",
				"請填寫 Cron 運算式與執行提示詞",
				"Cron expression and prompt are required",
				"Cron 式と実行プロンプトを入力してください",
				"Cron ifadesi ve istem gereklidir",
			))
			return
		}
		sid := sanitizeFileSlug(firstNonEmpty(req.ID, req.Name))
		if sid == "" {
			sid = fmt.Sprintf("schedule-%d", time.Now().Unix()%100000)
		}
		if !strings.Contains(sid, "schedule") {
			sid = "schedule-" + sid
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		var modelPtr *string
		if strings.TrimSpace(req.Model) != "" {
			m := strings.TrimSpace(req.Model)
			modelPtr = &m
		}
		projectID := strings.TrimSpace(req.ProjectID)
		args := buildScheduleArgsWithReuse(nil, cronExpr, modelPtr, req.Prompt, req.ReuseConversation)
		displayName := firstNonEmpty(req.Name, sid)

		createdUpstream := false
		if port, _ := p.ActiveUpstream(); port > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			upCfg := map[string]interface{}{
				"builtin":       "schedule",
				"restartPolicy": "always",
				"args":          args,
				"displayName":   displayName,
				"description":   strings.TrimSpace(req.Description),
			}
			createReq := map[string]interface{}{
				"sidecarId": sid,
				"action":    "SIDECAR_ACTION_CREATE",
				"config":    upCfg,
			}
			if projectID != "" {
				createReq["projectId"] = projectID
			}
			_, status, err := p.callUpstreamRPC(ctx, "ManageSidecar", createReq)
			if err == nil && status == http.StatusOK {
				createdUpstream = true
				if enabled {
					_, _, _ = p.callUpstreamRPC(ctx, "ManageSidecar", map[string]interface{}{
						"sidecarId": sid,
						"action":    "SIDECAR_ACTION_ENABLE",
					})
				}
			}
			cancel()
		}

		if !createdUpstream {
			targetDir := filepath.Join(sidecarsDir, sid)
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				writeRPCError(w, http.StatusInternalServerError, err.Error())
				return
			}
			sidecarCfg := map[string]interface{}{
				"builtin":        "schedule",
				"restart_policy": "always",
				"args":           args,
				"display_name":   displayName,
				"description":    strings.TrimSpace(req.Description),
			}
			raw, _ := json.MarshalIndent(sidecarCfg, "", "  ")
			if err := os.WriteFile(filepath.Join(targetDir, "sidecar.json"), append(raw, '\n'), 0o644); err != nil {
				writeRPCError(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = updateLocalSidecarEnabled(sid, enabled)
			if projectID != "" {
				_ = updateLocalSidecarProject(sid, projectID)
			}
		}

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":        true,
			"sidecarId": sid,
		})
	case "/gateway/automations/delete":
		var req struct {
			SidecarID string `json:"sidecarId"`
			Name      string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi"))
			return
		}
		reqID := strings.TrimSpace(firstNonEmpty(req.SidecarID, req.Name))
		if reqID == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "缺少 sidecarId", "缺少 sidecarId", "Missing sidecarId", "sidecarId が指定されていません", "sidecarId eksik"))
			return
		}
		if !isSafeSidecarID(reqID) {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "非法的 sidecarId", "無效的 sidecarId", "Invalid sidecarId", "不正な sidecarId です", "Geçersiz sidecarId"))
			return
		}

		deletedUpstream := false
		if port, _ := p.ActiveUpstream(); port > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			_, status, err := p.callUpstreamRPC(ctx, "ManageSidecar", map[string]interface{}{
				"sidecarId": reqID,
				"action":    "SIDECAR_ACTION_DELETE",
			})
			cancel()
			if err == nil && status == http.StatusOK {
				deletedUpstream = true
			}
		}
		if !deletedUpstream {
			_ = os.RemoveAll(filepath.Join(sidecarsDir, reqID))
			_ = removeLocalSidecarFromConfig(reqID)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "sidecarId": reqID})
	default:
		http.NotFound(w, r)
	}
}

func removeLocalSidecarFromConfig(sidecarID string) error {
	cfgPath := resolveLocalGeminiConfigPath()
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil
	}
	var doc map[string]interface{}
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	if scMap, ok := doc["sidecars"].(map[string]interface{}); ok {
		delete(scMap, sidecarID)
		doc["sidecars"] = scMap
		if out, err := json.MarshalIndent(doc, "", "  "); err == nil {
			_ = os.WriteFile(cfgPath, append(out, '\n'), 0o600)
		}
	}
	return nil
}

func unescapeGitRoutingToken(raw string, maxPasses int) string {
	cur := raw
	for i := 0; i < maxPasses && strings.Contains(cur, "%"); i++ {
		next, err := url.QueryUnescape(cur)
		if err != nil || next == cur {
			break
		}
		cur = next
	}
	return cur
}

func isGitNodeRoutingKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "node", "mgy_node", "nodeid", "node_id":
		return true
	default:
		return false
	}
}

func extractAndStripGitURINodeHints(rawURI string) (cleanURI string, nodeIDs []string) {
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" || !strings.Contains(rawURI, "?") {
		return rawURI, nil
	}
	u, err := url.Parse(rawURI)
	if err != nil || u.RawQuery == "" {
		return rawURI, nil
	}
	segs := strings.Split(u.RawQuery, "&")
	kept := make([]string, 0, len(segs))
	matched := false
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		rawK, rawV, _ := strings.Cut(seg, "=")
		k := unescapeGitRoutingToken(rawK, 2)
		if isGitNodeRoutingKey(k) {
			matched = true
			v := unescapeGitRoutingToken(rawV, 2)
			for _, part := range strings.Split(v, ",") {
				if nid := strings.TrimSpace(part); nid != "" {
					nodeIDs = append(nodeIDs, nid)
				}
			}
			continue
		}
		kept = append(kept, seg)
	}
	if !matched {
		return rawURI, nil
	}
	u.RawQuery = strings.Join(kept, "&")
	return u.String(), nodeIDs
}

func normalizeGitRootCandidate(raw string) (string, []string) {
	clean, hints := extractAndStripGitURINodeHints(raw)
	clean = strings.TrimSpace(clean)
	if clean == "" {
		return "", hints
	}
	if strings.HasPrefix(strings.ToLower(clean), "file://") {
		if u, err := url.Parse(clean); err == nil && u.Path != "" {
			clean = u.Path
		}
	}
	return strings.TrimSpace(clean), hints
}

func validateGitExtraNoDuplicateKeys(trimmed []byte) error {
	type scope struct {
		isObj      bool
		expectKey  bool
		exactKeys  map[string]struct{}
		foldedKeys map[string]string
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var stack []scope
	finishVal := func() {
		if len(stack) > 0 && stack[len(stack)-1].isObj {
			stack[len(stack)-1].expectKey = true
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{':
				stack = append(stack, scope{
					isObj:      true,
					expectKey:  true,
					exactKeys:  make(map[string]struct{}),
					foldedKeys: make(map[string]string),
				})
			case '[':
				stack = append(stack, scope{isObj: false})
			case '}', ']':
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				finishVal()
			}
			continue
		}
		if len(stack) > 0 && stack[len(stack)-1].isObj && stack[len(stack)-1].expectKey {
			key, _ := tok.(string)
			top := &stack[len(stack)-1]
			if _, dup := top.exactKeys[key]; dup {
				return fmt.Errorf("duplicate JSON key %q", key)
			}
			top.exactKeys[key] = struct{}{}
			folded := strings.ToLower(key)
			if prev, dupFold := top.foldedKeys[folded]; dupFold {
				return fmt.Errorf("duplicate case-insensitive JSON key %q (conflicts with %q)", key, prev)
			}
			top.foldedKeys[folded] = key
			top.expectKey = false
			continue
		}
		finishVal()
	}
}

// HandleGitExtra handles branch listing, checkout/create branch, and discarding file changes.
func (p *Proxy) HandleGitExtra(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	invalidBodyMsg := i18n.T5For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi")
	if r.Body == nil {
		writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
		return
	}
	rawBody, readErr := io.ReadAll(io.LimitReader(r.Body, 256*1024+1))
	if readErr != nil || len(rawBody) > 256*1024 {
		writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
		return
	}
	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 || !json.Valid(trimmed) || validateGitExtraNoDuplicateKeys(trimmed) != nil {
		writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
		return
	}
	var rawMap map[string]any
	if err := json.Unmarshal(trimmed, &rawMap); err != nil || rawMap == nil {
		writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
		return
	}
	var req struct {
		CascadeID     string   `json:"cascadeId"`
		RepoPath      string   `json:"repoPath"`
		RepoURI       string   `json:"repoUri"`
		WorkspaceURI  string   `json:"workspaceUri"`
		WorkspacePath string   `json:"workspacePath"`
		Cwd           string   `json:"cwd"`
		Branch        string   `json:"branch"`
		Create        bool     `json:"create"`
		Paths         []string `json:"paths"`
		Path          string   `json:"path"`
	}
	if err := json.Unmarshal(trimmed, &req); err != nil {
		writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
		return
	}

	seenNodes := make(map[string]bool)
	recordNode := func(raw string) {
		n := strings.ToLower(strings.TrimSpace(raw))
		if n != "" {
			seenNodes[n] = true
		}
	}
	if r.URL != nil && r.URL.RawQuery != "" {
		for _, seg := range strings.Split(r.URL.RawQuery, "&") {
			if seg == "" {
				continue
			}
			rk, rv, _ := strings.Cut(seg, "=")
			if isGitNodeRoutingKey(unescapeGitRoutingToken(rk, 2)) {
				uv := unescapeGitRoutingToken(rv, 2)
				for _, part := range strings.Split(uv, ",") {
					recordNode(part)
				}
			}
		}
	}
	for k, v := range rawMap {
		if isGitNodeRoutingKey(k) && v != nil {
			s, ok := v.(string)
			if !ok {
				writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
				return
			}
			for _, part := range strings.Split(unescapeGitRoutingToken(s, 2), ",") {
				recordNode(part)
			}
		}
	}

	repoRoot := ""
	canonicalCleanRoot := ""
	for _, rawRoot := range []string{req.RepoPath, req.RepoURI, req.WorkspaceURI, req.WorkspacePath, req.Cwd} {
		cand, uriHints := normalizeGitRootCandidate(rawRoot)
		for _, h := range uriHints {
			recordNode(h)
		}
		if cand == "" {
			continue
		}
		cleaned := strings.TrimRight(strings.ReplaceAll(filepath.Clean(cand), "\\", "/"), "/")
		if repoRoot == "" {
			repoRoot = cand
			canonicalCleanRoot = cleaned
		} else if cleaned != canonicalCleanRoot {
			writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
			return
		}
	}
	if len(seenNodes) > 1 {
		writeRPCError(w, http.StatusBadRequest, invalidBodyMsg)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if repoRoot == "" && req.CascadeID != "" {
		port, token := p.ActiveUpstream()
		if resolved, err := p.resolveCascadeRepo(ctx, req.CascadeID, port, token); err == nil {
			repoRoot = resolved
		}
	}
	if repoRoot == "" {
		writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "无法解析当前会话的 Git 仓库路径", "無法解析目前對話的 Git 存放庫路徑", "Unable to resolve Git repository path for this conversation", "この会話の Git リポジトリパスを解決できません", "Bu sohbet için Git deposu yolu çözümlenemedi"))
		return
	}
	validRepoRoot, wsErr := validateWorkspaceDir(repoRoot, true)
	if wsErr != nil {
		writeRPCError(w, http.StatusForbidden, wsErr.Error())
		return
	}
	repoRoot = validRepoRoot

	switch r.URL.Path {
	case "/gateway/git/branches":
		branches, current, err := gitListBranches(ctx, repoRoot)
		if err != nil {
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"current":  current,
			"branches": branches,
		})
	case "/gateway/git/checkout":
		branch := strings.TrimSpace(req.Branch)
		if branch == "" || !validBranchNameRe.MatchString(branch) || strings.HasPrefix(branch, "-") {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "分支名不合法", "分支名稱無效", "Invalid branch name", "ブランチ名が無効です", "Geçersiz branch adı"))
			return
		}
		args := []string{"-C", repoRoot, "checkout"}
		if req.Create {
			args = append(args, "-b", branch)
		} else {
			args = append(args, branch)
		}
		cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", args...))
		out, err := cmd.CombinedOutput()
		if err != nil {
			writeRPCError(w, http.StatusBadRequest, firstNonEmpty(strings.TrimSpace(string(out)), err.Error()))
			return
		}
		invalidateGitStatusCache(repoRoot)
		branches, current, _ := gitListBranches(ctx, repoRoot)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"current":  current,
			"branches": branches,
		})
	case "/gateway/git/discard":
		targets := req.Paths
		if req.Path != "" {
			targets = append(targets, req.Path)
		}
		if len(targets) == 0 {
			writeRPCError(w, http.StatusBadRequest, i18n.T5For(uiLang, "请指定要丢弃改动的文件路径", "請指定要捨棄變更的檔案路徑", "Please specify file path(s) to discard", "変更を破棄するファイルパスを指定してください", "Lütfen geri alınacak dosya yollarını belirtin"))
			return
		}
		// Best-effort upstream DiscardFileChanges alongside safe local git restore/clean.
		uris := make([]string, 0, len(targets))
		for _, pth := range targets {
			if abs := resolveRepoSubpath(repoRoot, pth); abs != "" {
				uris = append(uris, filePathToURI(abs))
			}
		}
		if len(uris) > 0 {
			_, _, _ = p.callUpstreamRPC(ctx, "DiscardFileChanges", map[string]interface{}{
				"workspaceUri": filePathToURI(repoRoot),
				"uris":         uris,
			})
		}
		if err := gitDiscardPaths(ctx, repoRoot, targets); err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		invalidateGitStatusCache(repoRoot)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func gitListBranches(ctx context.Context, repoRoot string) ([]string, string, error) {
	cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", "-C", repoRoot, "branch", "--format=%(HEAD)|%(refname:short)"))
	out, err := cmd.Output()
	if err != nil {
		return nil, "", err
	}
	var branches []string
	var current string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[1])
		if name == "" {
			continue
		}
		if strings.TrimSpace(parts[0]) == "*" {
			current = name
		}
		branches = append(branches, name)
	}
	return branches, current, nil
}

func resolveRepoSubpath(repoRoot, rel string) string {
	if strings.TrimSpace(rel) == "" || strings.ContainsRune(rel, 0) {
		return ""
	}
	cleanRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return ""
	}
	realRoot := evalSymlinksExistingPrefix(cleanRoot)
	cand := rel
	if !filepath.IsAbs(cand) {
		cand = filepath.Join(realRoot, filepath.FromSlash(cand))
	}
	abs, err := filepath.Abs(filepath.Clean(cand))
	if err != nil {
		return ""
	}
	r, err := filepath.Rel(realRoot, abs)
	if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return ""
	}
	// Ensure no parent component escapes realRoot via symbolic links.
	parentReal := evalSymlinksExistingPrefix(filepath.Dir(abs))
	if parentReal != realRoot && !strings.HasPrefix(parentReal, realRoot+string(filepath.Separator)) {
		return ""
	}
	if fi, lerr := os.Lstat(abs); lerr == nil && fi.Mode()&os.ModeSymlink == 0 {
		targetReal := evalSymlinksExistingPrefix(abs)
		if targetReal != realRoot && !strings.HasPrefix(targetReal, realRoot+string(filepath.Separator)) {
			return ""
		}
	}
	return abs
}

func removeUntrackedWithinRepo(realRoot, abs string) error {
	fi, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	// If the untracked entry itself is a symlink, unlink only the symlink without traversing it.
	if fi.Mode()&os.ModeSymlink != 0 {
		return os.Remove(abs)
	}
	if !fi.IsDir() {
		return os.Remove(abs)
	}
	realDir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	if realDir == realRoot || !strings.HasPrefix(realDir, realRoot+string(filepath.Separator)) {
		return fmt.Errorf("拒绝删除越界目录: %s", abs)
	}
	return os.RemoveAll(realDir)
}

func gitDiscardPaths(ctx context.Context, repoRoot string, paths []string) error {
	cleanRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return err
	}
	realRoot := evalSymlinksExistingPrefix(cleanRoot)
	// Check untracked status first so we only delete verified untracked files.
	untracked := make(map[string]bool)
	stCmd := procutil.HideWindow(exec.CommandContext(ctx, "git", "-C", realRoot, "status", "--porcelain", "-uall", "-z"))
	if stOut, stErr := stCmd.Output(); stErr == nil {
		for _, rec := range strings.Split(string(stOut), "\x00") {
			if len(rec) > 3 && strings.HasPrefix(rec, "?? ") {
				untracked[filepath.ToSlash(strings.TrimSpace(rec[3:]))] = true
			}
		}
	}

	var tracked []string
	for _, raw := range paths {
		abs := resolveRepoSubpath(realRoot, raw)
		if abs == "" {
			return fmt.Errorf("非法路径: %s", raw)
		}
		rel, err := filepath.Rel(realRoot, abs)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if untracked[relSlash] {
			if rmErr := removeUntrackedWithinRepo(realRoot, abs); rmErr != nil {
				return rmErr
			}
			continue
		}
		tracked = append(tracked, relSlash)
	}
	if len(tracked) > 0 {
		args := append([]string{"-C", realRoot, "checkout", "--"}, tracked...)
		cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", args...))
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w", strings.TrimSpace(string(out)), err)
		}
	}
	return nil
}
