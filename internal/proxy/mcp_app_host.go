package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mcpAppEmbedContext struct {
	ID                 string
	ServerName         string
	ResourceURI        string
	ToolName           string
	CascadeID          string
	StepIndex          int
	HasStepIndex       bool
	ArgumentsJSON      string
	CallToolResultJSON string
	UpdatedAt          time.Time
}

const maxMcpAppCtxCacheEntries = 512

type mcpAppContextStore struct {
	mu            sync.RWMutex
	byID          map[string]mcpAppEmbedContext
	byCascadeStep map[string]string
	latestByKey   map[string]string
	order         []string
}

var mcpAppCtxCache = &mcpAppContextStore{
	byID:          make(map[string]mcpAppEmbedContext),
	byCascadeStep: make(map[string]string),
	latestByKey:   make(map[string]string),
}

func makeMcpAppLatestKey(serverName, cleanURI string) string {
	return strings.ToLower(strings.TrimSpace(serverName)) + "|" + strings.TrimSpace(cleanURI)
}

func makeMcpAppCascadeStepKey(cascadeID string, stepIdx int) string {
	return strings.TrimSpace(cascadeID) + "|" + strconv.Itoa(stepIdx)
}

func (s *mcpAppContextStore) Put(entry mcpAppEmbedContext) string {
	if s == nil {
		return ""
	}
	entry.ServerName = strings.TrimSpace(entry.ServerName)
	entry.ResourceURI = strings.TrimSpace(entry.ResourceURI)
	entry.ToolName = strings.TrimSpace(entry.ToolName)
	entry.CascadeID = strings.TrimSpace(entry.CascadeID)
	entry.ArgumentsJSON = strings.TrimSpace(entry.ArgumentsJSON)
	entry.CallToolResultJSON = strings.TrimSpace(entry.CallToolResultJSON)
	if entry.ArgumentsJSON == "" && entry.CallToolResultJSON == "" {
		return ""
	}

	_, _, cleanURI := parseMcpAppURIDetail(entry.ResourceURI)
	if cleanURI == "" {
		cleanURI = entry.ResourceURI
	}
	entry.ResourceURI = cleanURI

	h := sha256.New()
	_, _ = h.Write([]byte(entry.ResourceURI))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(strings.ToLower(entry.ServerName)))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(entry.ToolName))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(entry.ArgumentsJSON))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(entry.CallToolResultJSON))
	sum := h.Sum(nil)
	id := hex.EncodeToString(sum[:8])
	entry.ID = id
	entry.UpdatedAt = time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byID[id]; !exists {
		s.order = append(s.order, id)
	}
	s.byID[id] = entry
	if entry.CascadeID != "" && (entry.HasStepIndex || entry.StepIndex > 0) && entry.StepIndex >= 0 {
		s.byCascadeStep[makeMcpAppCascadeStepKey(entry.CascadeID, entry.StepIndex)] = id
	}
	if entry.ResourceURI != "" {
		s.latestByKey[makeMcpAppLatestKey(entry.ServerName, entry.ResourceURI)] = id
	}
	for len(s.order) > maxMcpAppCtxCacheEntries {
		evictID := s.order[0]
		s.order = s.order[1:]
		if evicted, ok := s.byID[evictID]; ok {
			delete(s.byID, evictID)
			k := makeMcpAppLatestKey(evicted.ServerName, evicted.ResourceURI)
			if s.latestByKey[k] == evictID {
				delete(s.latestByKey, k)
			}
			for csKey, mappedID := range s.byCascadeStep {
				if mappedID == evictID {
					delete(s.byCascadeStep, csKey)
				}
			}
		}
	}
	return id
}

// LookupExact matches an exact cached context by ctxID first, then by (cascadeID, stepIndex).
func (s *mcpAppContextStore) LookupExact(ctxID, cascadeID string, stepIdx int, hasStep bool) (mcpAppEmbedContext, bool) {
	if s == nil {
		return mcpAppEmbedContext{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	if id := strings.TrimSpace(ctxID); id != "" {
		if entry, ok := s.byID[id]; ok {
			return entry, true
		}
	}
	if cid := strings.TrimSpace(cascadeID); cid != "" && hasStep && stepIdx >= 0 {
		if id, ok := s.byCascadeStep[makeMcpAppCascadeStepKey(cid, stepIdx)]; ok {
			if entry, exists := s.byID[id]; exists {
				return entry, true
			}
		}
	}
	return mcpAppEmbedContext{}, false
}

// LookupLatest falls back to the most recent cached context for (serverName, cleanURI).
func (s *mcpAppContextStore) LookupLatest(serverName, cleanURI string) (mcpAppEmbedContext, bool) {
	if s == nil {
		return mcpAppEmbedContext{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	if strings.TrimSpace(cleanURI) != "" {
		if id, ok := s.latestByKey[makeMcpAppLatestKey(serverName, cleanURI)]; ok {
			if entry, exists := s.byID[id]; exists {
				return entry, true
			}
		}
		if id, ok := s.latestByKey[makeMcpAppLatestKey("", cleanURI)]; ok {
			if entry, exists := s.byID[id]; exists {
				return entry, true
			}
		}
	}
	return mcpAppEmbedContext{}, false
}

// LookupWithStep resolves cached context with priority: ctxID -> (cascadeID, stepIndex) -> latestByKey.
func (s *mcpAppContextStore) LookupWithStep(ctxID, cascadeID string, stepIdx int, hasStep bool, serverName, cleanURI string) (mcpAppEmbedContext, bool) {
	if entry, ok := s.LookupExact(ctxID, cascadeID, stepIdx, hasStep); ok {
		return entry, true
	}
	return s.LookupLatest(serverName, cleanURI)
}

func (s *mcpAppContextStore) Lookup(ctxID, serverName, cleanURI string) (mcpAppEmbedContext, bool) {
	return s.LookupWithStep(ctxID, "", -1, false, serverName, cleanURI)
}

// hydrateMcpAppContextFromCascade fetches a cascade trajectory once on cold cache miss
// and populates mcpAppCtxCache for all embedded MCP App steps within that conversation.
// Uses fetchUpstreamTrajectoryWithContext (streaming JSON decode + pagination + cache)
// so large trajectories (>8 MiB) are never truncated by callUpstreamRPC's 8 MiB cap.
func (p *Proxy) hydrateMcpAppContextFromCascade(ctx context.Context, cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" {
		return
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return
	}
	rawResp, err := p.fetchUpstreamTrajectoryWithContext(ctx, cid, port, token)
	if err != nil || rawResp == nil || len(rawResp.Trajectory.Steps) == 0 {
		return
	}
	if rawResp.Trajectory.CascadeID == "" {
		rawResp.Trajectory.CascadeID = cid
	}
	buildTrajectoryMessagesWithCascade(rawResp.Trajectory.Steps, rawResp.Trajectory.CascadeID)
}

func marshalSafeInlineJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	s := string(b)
	s = strings.ReplaceAll(s, "<", `\u003c`)
	s = strings.ReplaceAll(s, ">", `\u003e`)
	s = strings.ReplaceAll(s, "&", `\u0026`)
	s = strings.ReplaceAll(s, "\u2028", `\u2028`)
	s = strings.ReplaceAll(s, "\u2029", `\u2029`)
	return s
}

func sanitizeInlineRawJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "null"
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return "null"
	}
	return marshalSafeInlineJSON(parsed)
}

func normalizeMcpProjectID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "projects/") {
		rest := strings.TrimPrefix(s, "projects/")
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			rest = rest[:slash]
		}
		return strings.TrimSpace(rest)
	}
	return s
}

func extractMcpProjectIDFromMap(m map[string]interface{}) string {
	if m == nil {
		return ""
	}
	for _, key := range []string{"projectId", "project_id", "parent", "project"} {
		if s, ok := m[key].(string); ok {
			if id := normalizeMcpProjectID(s); id != "" {
				return id
			}
		}
	}
	if name, ok := m["name"].(string); ok {
		trimmed := strings.TrimSpace(name)
		if strings.HasPrefix(trimmed, "projects/") {
			if id := normalizeMcpProjectID(trimmed); id != "" {
				return id
			}
		}
	}
	return ""
}

func mapHasMcpProjectPayload(m map[string]interface{}) bool {
	if m == nil {
		return false
	}
	if extractMcpProjectIDFromMap(m) != "" {
		return true
	}
	for _, key := range []string{"outputComponents", "output_components", "projects", "screens"} {
		if _, ok := m[key].([]interface{}); ok {
			return true
		}
	}
	return false
}

// normalizeMcpAppToolResultForHost sanitizes a cached MCP CallToolResult JSON for inline embedding.
// When tool-input carries a projectId (e.g. Stitch create_design_system_from_design_md) while
// tool-result only contains metadata such as {"assetId":"..."} with no project reference,
// Stitch's handleToolResultNotification cancels the pending tool-input timer and hangs on
// "Waiting for Stitch project...". Enriching structuredContent.projectId preserves the project
// context so the viewer immediately opens & hydrates the project on replay.
func normalizeMcpAppToolResultForHost(argsJSON, resultJSON string) string {
	trimmedResult := strings.TrimSpace(resultJSON)
	if trimmedResult == "" {
		return "null"
	}
	var parsedResult interface{}
	if err := json.Unmarshal([]byte(trimmedResult), &parsedResult); err != nil {
		return "null"
	}
	resultMap, ok := parsedResult.(map[string]interface{})
	if !ok || resultMap == nil {
		return marshalSafeInlineJSON(parsedResult)
	}
	if isErr, _ := resultMap["isError"].(bool); isErr {
		return marshalSafeInlineJSON(resultMap)
	}

	var inputProjectID string
	if trimmedArgs := strings.TrimSpace(argsJSON); trimmedArgs != "" {
		var parsedArgs map[string]interface{}
		if json.Unmarshal([]byte(trimmedArgs), &parsedArgs) == nil {
			inputProjectID = extractMcpProjectIDFromMap(parsedArgs)
		}
	}
	if inputProjectID == "" {
		return marshalSafeInlineJSON(resultMap)
	}

	hasPayload := mapHasMcpProjectPayload(resultMap)
	if !hasPayload {
		for _, scKey := range []string{"structuredContent", "structured_content"} {
			if sc, ok := resultMap[scKey].(map[string]interface{}); ok && mapHasMcpProjectPayload(sc) {
				hasPayload = true
				break
			}
		}
	}
	if !hasPayload {
		if contentArr, ok := resultMap["content"].([]interface{}); ok {
			for _, item := range contentArr {
				cm, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				if typ, _ := cm["type"].(string); typ != "text" {
					continue
				}
				txt, _ := cm["text"].(string)
				txt = strings.TrimSpace(txt)
				if strings.HasPrefix(txt, "{") {
					var inner map[string]interface{}
					if json.Unmarshal([]byte(txt), &inner) == nil && mapHasMcpProjectPayload(inner) {
						hasPayload = true
						break
					}
				}
			}
		}
	}

	if !hasPayload {
		sc, _ := resultMap["structuredContent"].(map[string]interface{})
		if sc == nil {
			if scAlt, ok := resultMap["structured_content"].(map[string]interface{}); ok && scAlt != nil {
				sc = scAlt
			} else {
				sc = make(map[string]interface{})
			}
		}
		clonedSC := make(map[string]interface{}, len(sc)+1)
		for k, v := range sc {
			clonedSC[k] = v
		}
		clonedSC["projectId"] = inputProjectID
		resultMap["structuredContent"] = clonedSC
	}

	return marshalSafeInlineJSON(resultMap)
}

var reHTMLTitleTag = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)

func isHTMLDocumentPayload(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(lower, "<html") ||
		strings.Contains(lower, "<!doctype") ||
		strings.Contains(lower, "<body") ||
		strings.Contains(lower, "<script")
}

// wrapMcpAppHostHTML wraps raw MCP App HTML (e.g., Stitch Project Viewer) inside an in-page
// iframe so that:
//  1. The MCP App runs with window.parent !== window, activating full MCP Apps JSON-RPC mode.
//  2. The outer shim completes ui/initialize, delivers cached tool-input / tool-result payloads,
//     and bridges tools/call, resources/read, ui/message, and resize events to native/PWA hosts.
func wrapMcpAppHostHTML(rawHTML string, appCtx *mcpAppEmbedContext) string {
	return wrapMcpAppHostHTMLWithTheme(rawHTML, appCtx, "")
}

func wrapMcpAppHostHTMLWithTheme(rawHTML string, appCtx *mcpAppEmbedContext, initialTheme string) string {
	if !isHTMLDocumentPayload(rawHTML) {
		return rawHTML
	}
	if strings.Contains(rawHTML, `id="mgy-mcp-app-host-wrapper"`) {
		return rawHTML
	}

	title := "MCP App"
	if m := reHTMLTitleTag.FindStringSubmatch(rawHTML); len(m) >= 2 {
		if t := strings.TrimSpace(html.UnescapeString(m[1])); t != "" {
			title = t
		}
	} else if appCtx != nil && strings.TrimSpace(appCtx.ToolName) != "" {
		title = strings.TrimSpace(appCtx.ToolName)
	}

	htmlClassAttr := ""
	switch strings.ToLower(strings.TrimSpace(initialTheme)) {
	case "dark":
		htmlClassAttr = ` class="dark"`
	case "light":
		htmlClassAttr = ` class="light"`
	}

	rawHTMLJS := marshalSafeInlineJSON(rawHTML)
	toolInputJS := "null"
	toolResultJS := "null"
	if appCtx != nil {
		toolInputJS = sanitizeInlineRawJSON(appCtx.ArgumentsJSON)
		toolResultJS = normalizeMcpAppToolResultForHost(appCtx.ArgumentsJSON, appCtx.CallToolResultJSON)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en"%s>
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover" />
  <title>%s</title>
  <style>
    html, body {
      margin: 0;
      padding: 0;
      width: 100%%;
      height: 100%%;
      min-height: 160px;
      overflow: hidden;
      background: transparent;
    }
    #mgy-mcp-app-frame {
      display: block;
      width: 100%%;
      height: 480px;
      min-height: 160px;
      border: 0;
      background: transparent;
    }
  </style>
</head>
<body id="mgy-mcp-app-host-wrapper">
  <iframe id="mgy-mcp-app-frame" allow="clipboard-write" title="%s"></iframe>
  <script>
    (function() {
      var RAW_HTML = %s;
      var TOOL_INPUT = %s;
      var TOOL_RESULT = %s;
      var frame = document.getElementById("mgy-mcp-app-frame");
      var pendingOuter = new Map();
      var payloadDelivered = false;
      var isFullscreenViewport = (typeof window.innerHeight === "number" && window.innerHeight >= 600);
      var currentDisplayMode = isFullscreenViewport ? "fullscreen" : "inline";

      if (isFullscreenViewport && frame) {
        frame.style.height = "100vh";
      }

      function detectTheme() {
        try {
          var doc = document.documentElement;
          if (doc && doc.classList.contains("dark")) return "dark";
          if (doc && doc.classList.contains("light")) return "light";
          if (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) return "dark";
        } catch (_) {}
        return "light";
      }

      function buildHostContext(displayMode) {
        var tz = "UTC";
        try {
          tz = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
        } catch (_) {}
        return {
          theme: detectTheme(),
          platform: "web",
          displayMode: displayMode || currentDisplayMode || "inline",
          availableDisplayModes: ["inline", "fullscreen"],
          containerDimensions: { maxHeight: 520 },
          locale: (typeof navigator !== "undefined" && navigator.language) ? navigator.language : "zh-CN",
          timeZone: tz
        };
      }

      function postToChild(msg) {
        try {
          if (frame && frame.contentWindow) {
            frame.contentWindow.postMessage(msg, "*");
          }
        } catch (_) {}
      }

      function notifyOuterHeight(h) {
        try {
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedSize) {
            window.webkit.messageHandlers.agentEmbedSize.postMessage({ height: h });
            return;
          }
          if (window.AndroidAgentEmbedBridge && typeof window.AndroidAgentEmbedBridge.postSize === "function") {
            window.AndroidAgentEmbedBridge.postSize(Math.round(h));
            return;
          }
          if (window.AndroidAgentEmbed && typeof window.AndroidAgentEmbed.reportSize === "function") {
            window.AndroidAgentEmbed.reportSize(h);
            return;
          }
          if (window.parent && window.parent !== window) {
            window.parent.postMessage({ type: "mgy:embed-resize", height: h }, "*");
          }
        } catch (_) {}
      }

      function deliverInitialToolPayload() {
        if (payloadDelivered) return;
        payloadDelivered = true;
        if (TOOL_INPUT && typeof TOOL_INPUT === "object") {
          postToChild({
            jsonrpc: "2.0",
            method: "ui/notifications/tool-input",
            params: { arguments: TOOL_INPUT }
          });
        }
        if (TOOL_RESULT && typeof TOOL_RESULT === "object") {
          postToChild({
            jsonrpc: "2.0",
            method: "ui/notifications/tool-result",
            params: TOOL_RESULT
          });
        }
      }

      function forwardToOuterBridge(msg) {
        try {
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedBridge) {
            window.webkit.messageHandlers.agentEmbedBridge.postMessage(msg);
            return true;
          }
          if (window.AndroidAgentEmbedBridge && typeof window.AndroidAgentEmbedBridge.postMessage === "function") {
            window.AndroidAgentEmbedBridge.postMessage(JSON.stringify(msg));
            return true;
          }
          if (window.AndroidAgentEmbed && typeof window.AndroidAgentEmbed.postMessage === "function") {
            window.AndroidAgentEmbed.postMessage(JSON.stringify(msg));
            return true;
          }
          if (window.parent && window.parent !== window) {
            window.parent.postMessage(msg, "*");
            return true;
          }
        } catch (_) {}
        return false;
      }

      function handleChildMessage(msg) {
        if (!msg || typeof msg !== "object") return;
        if (msg.jsonrpc !== "2.0") return;
        var method = typeof msg.method === "string" ? msg.method : "";
        var params = (msg.params && typeof msg.params === "object") ? msg.params : {};
        var hasId = (msg.id !== undefined && msg.id !== null);
        if (!method) return;

        if (method === "ui/initialize") {
          if (hasId) {
            postToChild({
              jsonrpc: "2.0",
              id: msg.id,
              result: {
                protocolVersion: params.protocolVersion || "2025-11-21",
                hostInfo: { name: "Antigravity", version: "1.0.0" },
                hostCapabilities: {
                  openLinks: {},
                  serverTools: {},
                  message: {},
                  updateModelContext: {}
                },
                hostContext: buildHostContext(currentDisplayMode)
              }
            });
          }
          setTimeout(deliverInitialToolPayload, 250);
          return;
        }

        if (method === "ui/notifications/initialized" || method === "notifications/initialized") {
          deliverInitialToolPayload();
          return;
        }

        if (method === "ui/notifications/size-changed" || method === "ui/size-changed") {
          if (currentDisplayMode === "fullscreen" && typeof window.innerHeight === "number" && window.innerHeight >= 600) {
            return;
          }
          var h = Number(params.height);
          if (!isNaN(h) && h > 0) {
            var clamped = Math.max(160, Math.min(Math.ceil(h), 520));
            if (frame) {
              frame.style.height = clamped + "px";
            }
            notifyOuterHeight(clamped);
          }
          return;
        }

        if (method === "ui/request-display-mode") {
          var reqMode = (params.mode === "fullscreen" || params.mode === "inline") ? params.mode : "inline";
          currentDisplayMode = reqMode;
          if (reqMode === "fullscreen") {
            var viewportTall = (typeof window.innerHeight === "number" && window.innerHeight >= 600);
            if (frame) {
              frame.style.height = viewportTall ? "100vh" : "520px";
            }
            if (!viewportTall) {
              notifyOuterHeight(520);
            }
          }
          if (hasId) {
            postToChild({
              jsonrpc: "2.0",
              id: msg.id,
              result: { mode: reqMode }
            });
          }
          return;
        }

        if (method === "ui/open-link") {
          var target = typeof params.url === "string" ? params.url.trim() : "";
          if (/^https?:\/\//i.test(target)) {
            try { window.open(target, "_blank", "noopener"); } catch (_) {}
          }
          if (hasId) {
            postToChild({ jsonrpc: "2.0", id: msg.id, result: {} });
          }
          return;
        }

        if (method === "ping" || method === "ui/resource-teardown") {
          if (hasId) {
            postToChild({ jsonrpc: "2.0", id: msg.id, result: {} });
          }
          return;
        }

        if (
          method === "tools/call" ||
          method === "callServerTool" ||
          method === "resources/read" ||
          method === "ui/message" ||
          method === "sendMessage" ||
          method === "updateModelContext" ||
          method === "ui/update-model-context"
        ) {
          if (hasId) {
            pendingOuter.set(String(msg.id), msg.id);
          }
          var bridged = forwardToOuterBridge({
            jsonrpc: "2.0",
            id: msg.id,
            method: method,
            params: params
          });
          if (!bridged && hasId) {
            pendingOuter.delete(String(msg.id));
            postToChild({
              jsonrpc: "2.0",
              id: msg.id,
              error: { code: -32601, message: "Host bridge unavailable" }
            });
          }
          return;
        }

        if (hasId) {
          postToChild({
            jsonrpc: "2.0",
            id: msg.id,
            error: { code: -32601, message: "Unsupported method: " + method }
          });
        }
      }

      window.addEventListener("message", function(e) {
        var msg = e && e.data;
        if (!msg || typeof msg !== "object") return;

        // 1. Messages coming FROM the inner MCP App iframe
        if (frame && frame.contentWindow && e.source === frame.contentWindow) {
          handleChildMessage(msg);
          return;
        }

        // 2. Replies coming FROM outer native/PWA bridge
        if (msg.id !== undefined && msg.id !== null && pendingOuter.has(String(msg.id))) {
          var origId = pendingOuter.get(String(msg.id));
          pendingOuter.delete(String(msg.id));
          if (msg.ok === false || (msg.error !== undefined && msg.error !== null)) {
            var errObj = (msg.error && typeof msg.error === "object")
              ? msg.error
              : { code: -32000, message: String(msg.error || "request failed") };
            postToChild({ jsonrpc: "2.0", id: origId, error: errObj });
          } else {
            postToChild({
              jsonrpc: "2.0",
              id: origId,
              result: (msg.result !== undefined) ? msg.result : {}
            });
          }
        }
      });

      window.addEventListener("themechange", function() {
        postToChild({
          jsonrpc: "2.0",
          method: "ui/notifications/host-context-changed",
          params: { theme: detectTheme() }
        });
      });

      // Reclaim window.postMessage in top-level native WebViews (iOS WKWebView / Android WebView),
      // where the injected reporter script overwrites window.parent.postMessage (=== window.postMessage)
      // and would otherwise hijack the inner srcdoc iframe's window.parent.postMessage calls.
      if (
        window.parent === window && (
          (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedBridge) ||
          (window.AndroidAgentEmbedBridge && typeof window.AndroidAgentEmbedBridge.postMessage === "function") ||
          typeof window.__origParentPostMessage === "function"
        )
      ) {
        try {
          window.postMessage = function(data) {
            setTimeout(function() {
              handleChildMessage(data);
            }, 0);
          };
        } catch (_) {}
      }

      if (frame) {
        frame.srcdoc = RAW_HTML;
      }
      if (!isFullscreenViewport) {
        notifyOuterHeight(480);
      }
    })();
  </script>
</body>
</html>`,
		htmlClassAttr,
		html.EscapeString(title),
		html.EscapeString(title),
		rawHTMLJS,
		toolInputJS,
		toolResultJS,
	)
}
