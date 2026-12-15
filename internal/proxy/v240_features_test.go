package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func newTestProxyForV240(t *testing.T, handler http.HandlerFunc, includeV240Methods bool) (*Proxy, *httptest.Server) {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	p := &Proxy{
		activePort:   port,
		activeToken:  "test-csrf",
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		longClient:   srv.Client(),
	}
	methods := loadRPCBaseline(t)
	if !includeV240Methods {
		for _, m := range []string{
			"ListNativeMemories", "GetNativeMemory", "PutNativeMemory", "DeleteNativeMemory", "ClearNativeMemories",
			"SetProjectArchived", "PingPromptCache", "GetUserQuotaSummary",
			"CancelAgentRemoteSessionMessage", "GetAgentRemoteSessionPresence", "ReportAgentRemoteSessionPresence",
			"GetAgentRemoteSessionUnreadStates", "ListAgentInvitations", "ManageAgentMembership",
			"GenerateAgentAvatars", "RequestAgentQuota",
			"GetRemotePluginAccessToken", "SetDefaultRemotePlugin", "ValidateRemotePluginSession",
			"ListRemoteAgents", "ListRemotePlugins",
		} {
			delete(methods, m)
		}
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)
	} else {
		p.compat.setWithMethods("pid|2.40.0", evaluateCompatibility(methods, "2.40.0"), methods)
	}
	return p, srv
}

func TestV240_DesktopConvOrderMultilineRegexMatches(t *testing.T) {
	// Representative minified 2.40.0 snippets with esbuild line breaks that previously drifted.
	cases := map[string]string{
		"unindexed_folder_sort_lock":     "h===\"last_updated\"||h===\"last_user_prompt\"?g.sort((n,p)=>n.lastUpdated!==p.lastUpdated?n.lastUpdated- p.lastUpdated:fn(n, p)):g.sort(fn)",
		"pinned_workspaces_sidebar_flag": "[b,c]=useFlag(),\nd=a===\"sidebar\"&&b,\ne=(0,r.useMemo)(()=>",
		"pinned_workspace_context_flag":  "m=flag()&&a&&b&&c!==\n\"outside-of-project\"?c:void 0",
		"sortable_projects_hook_enable":  "new Map(g.map((n,\np)=>[n.id,\np])),\n[g]),\nk=useSort(a,\nb,\nf,\nc)",
		"pinned_row_indicator_indented":  "b===\"sidebar\"&&n&&p&&r.createElement(Icon,{name:\"keep\",\nsize:14,\nclassName:\"text-muted-foreground shrink-0\",\n\"data-testid\":\"conversation-pinned-indicator\"})",
	}

	byName := make(map[string]desktopOrderPatch, len(desktopConversationOrderPatches))
	for _, p := range desktopConversationOrderPatches {
		byName[p.name] = p
	}
	for name, sample := range cases {
		patch, ok := byName[name]
		if !ok {
			t.Fatalf("missing patch %q", name)
		}
		if matches := patch.re.FindAllStringIndex(sample, 2); len(matches) != 1 {
			t.Fatalf("patch %q expected 1 match on 2.40.0 multiline snippet, got %d", name, len(matches))
		}
	}

	out := patchDesktopConversationOrder([]byte("console.log('noop')"), "zh-CN")
	if len(out) == 0 {
		t.Fatal("patchDesktopConversationOrder returned empty output")
	}
}

func TestV240_NativeMemoriesCRUDAndFallback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("crud_with_etag", func(t *testing.T) {
		var sawPutETag, sawDelETag, sawClearScope string
		p, _ := newTestProxyForV240(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/ListNativeMemories"):
				_, _ = w.Write([]byte(`{"enabled":true,"memoryRoot":"/home/.gemini/memories","scopes":["user","workspace"],"files":[{"scope":"user","path":"prefs.md","content":"Use concise commits","etag":"etag-1","description":"Coding prefs","type":"instruction","updatedAt":"2026-12-15T01:00:00Z"}]}`))
			case strings.HasSuffix(r.URL.Path, "/GetNativeMemory"):
				_, _ = w.Write([]byte(`{"file":{"scope":"user","path":"prefs.md","content":"Use concise commits v2","etag":"etag-2","description":"Coding prefs","updatedAt":"2026-12-15T01:05:00Z"}}`))
			case strings.HasSuffix(r.URL.Path, "/PutNativeMemory"):
				var req map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&req)
				sawPutETag, _ = req["expectedEtag"].(string)
				_, _ = w.Write([]byte(`{"file":{"scope":"user","path":"prefs.md","content":"Updated","etag":"etag-3"}}`))
			case strings.HasSuffix(r.URL.Path, "/DeleteNativeMemory"):
				var req map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&req)
				sawDelETag, _ = req["expectedEtag"].(string)
				_, _ = w.Write([]byte(`{}`))
			case strings.HasSuffix(r.URL.Path, "/ClearNativeMemories"):
				var req map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&req)
				sawClearScope, _ = req["scope"].(string)
				_, _ = w.Write([]byte(`{"deletedCount":3}`))
			case strings.HasSuffix(r.URL.Path, "/GetAllRules"):
				_, _ = w.Write([]byte(`{"rules":[]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}, true)

		// 1. List
		rec := httptest.NewRecorder()
		p.HandleMemories(rec, httptest.NewRequest(http.MethodGet, "/gateway/memories", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("list failed: %d %s", rec.Code, rec.Body.String())
		}
		var listResp struct {
			OK            bool          `json:"ok"`
			NativeEnabled bool          `json:"nativeEnabled"`
			NativeScopes  []string      `json:"nativeScopes"`
			MemoryRoot    string        `json:"memoryRoot"`
			Items         []MemoryEntry `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
			t.Fatalf("unmarshal list: %v", err)
		}
		if !listResp.NativeEnabled || len(listResp.Items) == 0 || listResp.Items[0].ETag != "etag-1" || listResp.Items[0].Source != "native" {
			t.Fatalf("unexpected native memory list: %+v", listResp)
		}

		// 2. Get single
		rec = httptest.NewRecorder()
		p.HandleMemories(rec, httptest.NewRequest(http.MethodGet, "/gateway/memories?action=get&scope=user&path=prefs.md", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"etag":"etag-2"`) {
			t.Fatalf("get native memory failed: %d %s", rec.Code, rec.Body.String())
		}

		// 3. Put with ETag
		rec = httptest.NewRecorder()
		p.HandleMemories(rec, httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(`{"action":"upsert","source":"native","scope":"user","path":"prefs.md","content":"Updated","expectedEtag":"etag-2"}`)))
		if rec.Code != http.StatusOK || sawPutETag != "etag-2" || !strings.Contains(rec.Body.String(), `"etag":"etag-3"`) {
			t.Fatalf("put native memory failed: code=%d sawETag=%q body=%s", rec.Code, sawPutETag, rec.Body.String())
		}

		// 4. Delete with ETag
		rec = httptest.NewRecorder()
		p.HandleMemories(rec, httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(`{"action":"delete","source":"native","scope":"user","path":"prefs.md","expectedEtag":"etag-3"}`)))
		if rec.Code != http.StatusOK || sawDelETag != "etag-3" {
			t.Fatalf("delete native memory failed: code=%d sawETag=%q body=%s", rec.Code, sawDelETag, rec.Body.String())
		}

		// 5. Clear scope
		rec = httptest.NewRecorder()
		p.HandleMemories(rec, httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(`{"action":"clear_scope","source":"native","scope":"user"}`)))
		if rec.Code != http.StatusOK || sawClearScope != "user" || !strings.Contains(rec.Body.String(), `"deletedCount":3`) {
			t.Fatalf("clear scope failed: code=%d scope=%q body=%s", rec.Code, sawClearScope, rec.Body.String())
		}
	})

	t.Run("pre_240_unsupported", func(t *testing.T) {
		p, _ := newTestProxyForV240(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}, false)

		rec := httptest.NewRecorder()
		p.HandleMemories(rec, httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(`{"action":"clear_scope","source":"native","scope":"user"}`)))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unsupported":true`) {
			t.Fatalf("expected unsupported response on pre-2.40, got %d %s", rec.Code, rec.Body.String())
		}
	})
}

func TestV240_ProjectArchiveAndPromptCachePing(t *testing.T) {
	var archivedID string
	var archivedFlag bool
	var pingCount int

	p, _ := newTestProxyForV240(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SetProjectArchived"):
			var req struct {
				ID       string `json:"id"`
				Archived bool   `json:"archived"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			archivedID = req.ID
			archivedFlag = req.Archived
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/PingPromptCache"):
			pingCount++
			_, _ = w.Write([]byte(`{"inputTokens":12400,"cacheReadTokens":11800,"cacheWriteTokens":600,"model":"gemini-3-pro"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}, true)

	// Archive project
	p.lastReadProjectsResp = []byte(`{"projects":[]}`)
	rec := httptest.NewRecorder()
	p.HandleProjectArchive(rec, httptest.NewRequest(http.MethodPost, "/gateway/projects/archive", strings.NewReader(`{"id":"proj-1","archived":true}`)))
	if rec.Code != http.StatusOK || archivedID != "proj-1" || !archivedFlag {
		t.Fatalf("archive failed: code=%d id=%q archived=%v body=%s", rec.Code, archivedID, archivedFlag, rec.Body.String())
	}
	if p.lastReadProjectsResp != nil {
		t.Fatal("expected lastReadProjectsResp invalidated after archive")
	}

	// Prompt cache ping (first succeeds, immediate second is rate-limited)
	rec = httptest.NewRecorder()
	p.HandlePromptCachePing(rec, httptest.NewRequest(http.MethodPost, "/gateway/prompt-cache/ping", strings.NewReader(`{"cascadeId":"c-100"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cacheReadTokens":11800`) || pingCount != 1 {
		t.Fatalf("first ping failed: code=%d pingCount=%d body=%s", rec.Code, pingCount, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	p.HandlePromptCachePing(rec2, httptest.NewRequest(http.MethodPost, "/gateway/prompt-cache/ping", strings.NewReader(`{"cascadeId":"c-100"}`)))
	if rec2.Code != http.StatusTooManyRequests || !strings.Contains(rec2.Body.String(), `"rateLimited":true`) || pingCount != 1 {
		t.Fatalf("expected cooldown rate limit on second immediate ping, got code=%d pingCount=%d body=%s", rec2.Code, pingCount, rec2.Body.String())
	}
}

func TestV240_RemoteAgentsAndRemotePluginsRedactSecrets(t *testing.T) {
	p, _ := newTestProxyForV240(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListRemoteAgents"):
			_, _ = w.Write([]byte(`{"agents":[{"agentId":"ag-1","displayName":"Release Bot"}]}`))
		case strings.HasSuffix(r.URL.Path, "/GetAgentRemoteSessionUnreadStates"):
			_, _ = w.Write([]byte(`{"states":[{"agentId":"ag-1","hasUnread":true,"unreadMentionCount":2,"pendingCardCount":1}]}`))
		case strings.HasSuffix(r.URL.Path, "/ListAgentInvitations"):
			_, _ = w.Write([]byte(`{"invitations":[{"agentId":"ag-2","displayName":"QA Bot","invitedByUsername":"alice"}],"explicitMembershipEnabled":true}`))
		case strings.HasSuffix(r.URL.Path, "/GetAgentRemoteSessionPresence"):
			_, _ = w.Write([]byte(`{"presence":{"viewers":[{"username":"alice"}]}}`))
		case strings.HasSuffix(r.URL.Path, "/ManageAgentMembership"):
			_, _ = w.Write([]byte(`{"member":{"username":"me","role":"MEMBER"}}`))
		case strings.HasSuffix(r.URL.Path, "/ListRemotePlugins"):
			_, _ = w.Write([]byte(`{"plugins":[{"pluginId":"pl-1","name":"Cloud Build"}]}`))
		case strings.HasSuffix(r.URL.Path, "/ValidateRemotePluginSession"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/SetDefaultRemotePlugin"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetRemotePluginAccessToken"):
			_, _ = w.Write([]byte(`{"accessToken":"SUPER_SECRET_RAW_TOKEN_DO_NOT_LEAK","tokenType":"Bearer","expiry":"2030-01-01T00:00:00Z"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}, true)

	// Remote agents overview
	rec := httptest.NewRecorder()
	p.HandleRemoteAgents(rec, httptest.NewRequest(http.MethodGet, "/gateway/remote-agents", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Release Bot"`) || !strings.Contains(rec.Body.String(), `"QA Bot"`) || !strings.Contains(rec.Body.String(), `"unreadMentionCount":2`) {
		t.Fatalf("remote agents overview failed: %d %s", rec.Code, rec.Body.String())
	}

	// Presence get
	rec = httptest.NewRecorder()
	p.HandleRemoteAgents(rec, httptest.NewRequest(http.MethodGet, "/gateway/remote-agents?action=presence&agentId=ag-1&sessionId=s-1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"alice"`) {
		t.Fatalf("presence get failed: %d %s", rec.Code, rec.Body.String())
	}

	// Manage membership
	rec = httptest.NewRecorder()
	p.HandleRemoteAgents(rec, httptest.NewRequest(http.MethodPost, "/gateway/remote-agents", strings.NewReader(`{"action":"manage_membership","agentId":"ag-2","membershipAction":"ACCEPT"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("manage membership failed: %d %s", rec.Code, rec.Body.String())
	}

	// Remote plugins overview
	rec = httptest.NewRecorder()
	p.HandleRemotePlugins(rec, httptest.NewRequest(http.MethodGet, "/gateway/remote-plugins", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Cloud Build"`) || !strings.Contains(rec.Body.String(), `"sessionValid":true`) {
		t.Fatalf("remote plugins overview failed: %d %s", rec.Code, rec.Body.String())
	}

	// Remote plugin access token MUST NOT expose raw accessToken secret
	rec = httptest.NewRecorder()
	p.HandleRemotePlugins(rec, httptest.NewRequest(http.MethodPost, "/gateway/remote-plugins", strings.NewReader(`{"action":"access_token","pluginId":"pl-1"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("remote plugin token check failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SUPER_SECRET_RAW_TOKEN") {
		t.Fatalf("SECURITY VIOLATION: raw accessToken leaked in gateway response: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"hasToken":true`) || !strings.Contains(rec.Body.String(), `"tokenType":"Bearer"`) {
		t.Fatalf("expected redacted token metadata, got: %s", rec.Body.String())
	}
}
