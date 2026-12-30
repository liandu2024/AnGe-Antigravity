package codex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/auth"
	"github.com/pelletier/go-toml/v2"
)

func TestCodexSettingsRoundTripSanitizationAndGuestGuard(t *testing.T) {
	codexHome := t.TempDir()

	// Seed auth.json with a sensitive token that MUST NEVER be read or leaked.
	authJSONSecret := "sk-live-SUPER-SECRET-AUTH-JSON-99999"
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"OPENAI_API_KEY":"`+authJSONSecret+`","tokens":{"access_token":"`+authJSONSecret+`"}}`), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	mcpURLSecret := "tok_query_secret_777"
	envSecret := "ghp_TOP_SECRET_MCP_ENV_888"
	headerSecret := "Bearer_TOP_SECRET_HDR_666"
	remoteEndpoint := "https:" + "//mcp.internal.example/v1/sse?api_key=" + mcpURLSecret + "#frag_secret"

	initialTOML := strings.Join([]string{
		`# User header comment — must survive PATCH untouched`,
		`model = "gpt-5.3-codex" # inline model comment`,
		`model_reasoning_effort = "high"`,
		`model_verbosity = "medium"`,
		`model_reasoning_summary = "concise"`,
		`web_search = "cached"`,
		`approval_policy = "on-request"`,
		`sandbox_mode = "workspace-write"`,
		`custom_unmanaged_root_key = "keep_me_intact"`,
		``,
		`[desktop]`,
		`follow_up_queue_mode = "queue"`,
		`prevent_sleep_while_running = true`,
		`show_context_window_usage = true`,
		``,
		`[features]`,
		`memories = true`,
		`multi_agent = false`,
		`experimental_unmanaged_flag = true`,
		``,
		`[memories]`,
		`generate_memories = true`,
		`use_memories = false`,
		``,
		`[agents]`,
		`max_threads = 6`,
		`max_depth = 3`,
		``,
		`[projects."/workspace/AnGe-Gravity"]`,
		`trust_level = "trusted"`,
		``,
		`[mcp_servers.github]`,
		`command = "/usr/local/bin/npx"`,
		`args = ["-y", "@modelcontextprotocol/server-github", "--token=` + envSecret + `"]`,
		`bearer_token_env_var = "GITHUB_PERSONAL_ACCESS_TOKEN"`,
		``,
		`[mcp_servers.github.env]`,
		`GITHUB_PERSONAL_ACCESS_TOKEN = "` + envSecret + `"`,
		``,
		`[mcp_servers.remote_docs]`,
		`disabled = true`,
		`url = "` + remoteEndpoint + `"`,
		`http_headers = { Authorization = "` + headerSecret + `" }`,
		``,
		`[plugins."linear@openai-bundled"]`,
		`enabled = true`,
		``,
		`[marketplaces.openai-bundled]`,
		`source = "bundled"`,
		``,
	}, "\n")
	cfgPath := filepath.Join(codexHome, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(initialTOML), 0o600); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}

	if err := os.WriteFile(filepath.Join(codexHome, "AGENTS.md"), []byte("# Global Rules\nAlways run offline tests first.\n"), 0o600); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}

	// Seed ~/.codex/skills read-only skill directory.
	skillDir := filepath.Join(codexHome, "skills", "go-reviewer")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	skillMD := "---\nname: go-reviewer\ndescription: Audits Go concurrency and TOML safety.\n---\n# Go Reviewer\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
		t.Fatalf("write SKILL.md: %v", err)
	}

	svc := NewService(ServiceConfig{
		CodexHome: codexHome,
		HomeDir:   codexHome,
	})
	svc.enabled = true
	h := NewHandler(svc)

	// 1. GET /gateway/codex/settings (paired owner & LAN guest can read sanitized summary, zero secrets).
	guestCtx := context.WithValue(context.Background(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID:   "lan-guest-iphone",
		DeviceName: "LAN Guest",
		Platform:   "lan",
	})
	getReq := httptest.NewRequest(http.MethodGet, "/gateway/codex/settings", nil).WithContext(guestCtx)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/settings status = %d, body = %s", getRec.Code, getRec.Body.String())
	}
	rawGetBody := getRec.Body.String()
	for _, secret := range []string{authJSONSecret, mcpURLSecret, envSecret, headerSecret, "GITHUB_PERSONAL_ACCESS_TOKEN", "frag_secret"} {
		if strings.Contains(rawGetBody, secret) {
			t.Fatalf("SECURITY VIOLATION: GET /gateway/codex/settings leaked secret %q in body: %s", secret, rawGetBody)
		}
	}

	var snap CodexSettingsSnapshot
	if err := json.Unmarshal(getRec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if snap.General.Model != "gpt-5.3-codex" || snap.General.ModelReasoningEffort != "high" || snap.General.ModelReasoningSummary != "concise" {
		t.Fatalf("unexpected general settings: %+v", snap.General)
	}
	if !snap.General.Desktop.PreventSleepWhileRunning || snap.General.Desktop.FollowUpQueueMode != "queue" {
		t.Fatalf("unexpected desktop settings: %+v", snap.General.Desktop)
	}
	if snap.Permissions.ApprovalPolicy != "on-request" || snap.Permissions.SandboxMode != "workspace-write" || len(snap.Permissions.TrustedProjects) != 1 {
		t.Fatalf("unexpected permissions settings: %+v", snap.Permissions)
	}
	if !snap.Memory.FeaturesMemories || !snap.Memory.GenerateMemories || snap.Memory.UseMemories || snap.Memory.MaxConcurrentThreads != 6 || snap.Memory.MaxDepth != 3 {
		t.Fatalf("unexpected memory settings: %+v", snap.Memory)
	}
	if !strings.Contains(snap.Memory.AgentsMD, "Always run offline tests first.") {
		t.Fatalf("unexpected AGENTS.md: %q", snap.Memory.AgentsMD)
	}
	if len(snap.Extensions.MCPServers) != 2 {
		t.Fatalf("expected 2 MCP servers, got %+v", snap.Extensions.MCPServers)
	}
	if snap.Extensions.MCPServers[0].Name != "github" || !snap.Extensions.MCPServers[0].Enabled || snap.Extensions.MCPServers[0].Summary != "npx" {
		t.Fatalf("unexpected sanitized stdio MCP summary: %+v", snap.Extensions.MCPServers[0])
	}
	wantRemoteSummary := "https:" + "//mcp.internal.example/v1/sse"
	if snap.Extensions.MCPServers[1].Name != "remote_docs" || snap.Extensions.MCPServers[1].Enabled || snap.Extensions.MCPServers[1].Summary != wantRemoteSummary {
		t.Fatalf("unexpected sanitized http MCP summary: %+v", snap.Extensions.MCPServers[1])
	}
	if len(snap.Extensions.Plugins) != 1 || snap.Extensions.Plugins[0].Name != "linear" || snap.Extensions.Plugins[0].Marketplace != "openai-bundled" || !snap.Extensions.Plugins[0].Enabled {
		t.Fatalf("unexpected plugins list: %+v", snap.Extensions.Plugins)
	}
	if len(snap.Extensions.Skills) != 1 || snap.Extensions.Skills[0].Name != "go-reviewer" {
		t.Fatalf("unexpected skills list: %+v", snap.Extensions.Skills)
	}

	// 2. LAN Guest PATCH MUST be rejected with 403 Forbidden (`guest_session_forbidden`).
	guestPatchReq := httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"general":{"model":"gpt-5.4"}}`)).WithContext(guestCtx)
	guestPatchRec := httptest.NewRecorder()
	h.ServeHTTP(guestPatchRec, guestPatchReq)
	if guestPatchRec.Code != http.StatusForbidden {
		t.Fatalf("LAN guest PATCH status = %d, want 403 (body=%s)", guestPatchRec.Code, guestPatchRec.Body.String())
	}

	// 3. Unknown/invalid sandbox values or unknown fields MUST be rejected with 400, while owner danger-full-access & never approvalPolicy MUST succeed.
	badPatchRec := httptest.NewRecorder()
	h.ServeHTTP(badPatchRec, httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"permissions":{"sandboxMode":"invalid-sandbox"}}`)))
	if badPatchRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid sandboxMode PATCH status = %d, want 400", badPatchRec.Code)
	}

	fullAccessRec := httptest.NewRecorder()
	h.ServeHTTP(fullAccessRec, httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"permissions":{"sandboxMode":"danger-full-access","approvalPolicy":"never"}}`)))
	if fullAccessRec.Code != http.StatusOK {
		t.Fatalf("owner danger-full-access PATCH status = %d, want 200 (body=%s)", fullAccessRec.Code, fullAccessRec.Body.String())
	}
	var fullSnap CodexSettingsSnapshot
	if err := json.Unmarshal(fullAccessRec.Body.Bytes(), &fullSnap); err != nil {
		t.Fatalf("unmarshal full-access settings response: %v", err)
	}
	if fullSnap.Permissions.SandboxMode != "danger-full-access" || fullSnap.Permissions.ApprovalPolicy != "never" {
		t.Fatalf("unexpected full-access permissions: %+v", fullSnap.Permissions)
	}

	unknownFieldRec := httptest.NewRecorder()
	h.ServeHTTP(unknownFieldRec, httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"authJson":"steal"}`)))
	if unknownFieldRec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field PATCH status = %d, want 400", unknownFieldRec.Code)
	}

	// 4. Owner PATCH updates whitelisted fields + AGENTS.md + plugin/MCP toggles while preserving comments & unmanaged sections.
	ownerPatchBody := `{
		"general": {
			"model": "gpt-5.4-codex",
			"modelReasoningEffort": "xhigh",
			"modelVerbosity": "high",
			"modelReasoningSummary": "detailed",
			"webSearch": "live",
			"desktop": {
				"followUpQueueMode": "steer",
				"conversationDetailMode": "detailed",
				"preventSleepWhileRunning": false,
				"showContextWindowUsage": false
			}
		},
		"permissions": {
			"approvalPolicy": "untrusted",
			"sandboxMode": "read-only",
			"projectTrust": [
				{"path": "/workspace/NewRepo", "trustLevel": "trusted"}
			]
		},
		"memory": {
			"featuresMemories": false,
			"useMemories": true,
			"featuresMultiAgent": true,
			"maxConcurrentThreads": 8,
			"maxDepth": 4,
			"agentsMd": "# Updated Global Rules\n1. Zero native select.\n"
		},
		"extensions": {
			"pluginEnabled": {"linear@openai-bundled": false},
			"mcpServerEnabled": {"remote_docs": true}
		}
	}`
	ownerReq := httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(ownerPatchBody))
	ownerRec := httptest.NewRecorder()
	h.ServeHTTP(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner PATCH status = %d, body = %s", ownerRec.Code, ownerRec.Body.String())
	}

	var updated CodexSettingsSnapshot
	if err := json.Unmarshal(ownerRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode PATCH response: %v", err)
	}
	if !updated.OK || updated.General.Model != "gpt-5.4-codex" || updated.General.ModelReasoningEffort != "xhigh" || updated.General.WebSearch != "live" {
		t.Fatalf("updated general mismatch: %+v", updated.General)
	}
	if updated.General.Desktop.FollowUpQueueMode != "steer" || updated.General.Desktop.ConversationDetailMode != "detailed" || updated.General.Desktop.PreventSleepWhileRunning {
		t.Fatalf("updated desktop mismatch: %+v", updated.General.Desktop)
	}
	if updated.Permissions.ApprovalPolicy != "untrusted" || updated.Permissions.SandboxMode != "read-only" || len(updated.Permissions.TrustedProjects) != 2 {
		t.Fatalf("updated permissions mismatch: %+v", updated.Permissions)
	}
	if updated.Memory.FeaturesMemories || !updated.Memory.UseMemories || !updated.Memory.FeaturesMultiAgent || updated.Memory.MaxConcurrentThreads != 8 || updated.Memory.MaxDepth != 4 {
		t.Fatalf("updated memory mismatch: %+v", updated.Memory)
	}
	if updated.Extensions.Plugins[0].Enabled != false {
		t.Fatalf("expected plugin linear@openai-bundled to toggle disabled, got %+v", updated.Extensions.Plugins[0])
	}
	if updated.Extensions.MCPServers[1].Enabled != true {
		t.Fatalf("expected MCP remote_docs to toggle enabled, got %+v", updated.Extensions.MCPServers[1])
	}

	// Verify on-disk config.toml preserved comments, unmanaged keys, MCP env/secrets, and marketplaces verbatim!
	afterTOMLBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read patched config.toml: %v", err)
	}
	afterTOML := string(afterTOMLBytes)
	for _, mustKeep := range []string{
		`# User header comment — must survive PATCH untouched`,
		`# inline model comment`,
		`custom_unmanaged_root_key = "keep_me_intact"`,
		`experimental_unmanaged_flag = true`,
		`[mcp_servers.github.env]`,
		`GITHUB_PERSONAL_ACCESS_TOKEN = "` + envSecret + `"`,
		`[marketplaces.openai-bundled]`,
		`source = "bundled"`,
		`[projects."/workspace/AnGe-Gravity"]`,
		`[projects."/workspace/NewRepo"]`,
	} {
		if !strings.Contains(afterTOML, mustKeep) {
			t.Fatalf("patched config.toml lost expected content %q:\n%s", mustKeep, afterTOML)
		}
	}

	afterAgentsBytes, err := os.ReadFile(filepath.Join(codexHome, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read patched AGENTS.md: %v", err)
	}
	if string(afterAgentsBytes) != "# Updated Global Rules\n1. Zero native select.\n" {
		t.Fatalf("unexpected AGENTS.md content on disk: %q", string(afterAgentsBytes))
	}
}

func TestCodexSettingsTableForms(t *testing.T) {
	for _, input := range []string{
		"[features]\nmemories = false # keep\nother = ['#', ',']\n",
		"features.memories = false # keep\nfeatures.other = ['#', ',']\n",
		"features = { memories = false, other = ['#', ','] } # keep\n",
		"features.other = ['#', ','] # keep\n",
		"features = { other = ['#', ','] } # keep\n",
	} {
		home := t.TempDir()
		cfg := filepath.Join(home, "config.toml")
		original := "plugins = { 'p.x' = { enabled = true, private = 'hidden,#' } }\n" + input
		if err := os.WriteFile(cfg, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		s := NewService(ServiceConfig{CodexHome: home})
		on := true
		result, err := s.UpdateCodexSettings(CodexSettingsPatch{
			Memory:     &CodexMemorySettingsPatch{FeaturesMemories: &on, FeaturesMultiAgent: &on},
			Extensions: &CodexExtensionsSettingsPatch{PluginEnabled: map[string]bool{"p.x": false}},
		})
		data, _ := os.ReadFile(cfg)
		var parsed map[string]any
		if err != nil || toml.Unmarshal(data, &parsed) != nil || !result.Memory.FeaturesMemories || !result.Memory.FeaturesMultiAgent || len(result.Extensions.Plugins) != 1 || result.Extensions.Plugins[0].Enabled {
			t.Fatalf("patch %q failed, file=%q err=%v", input, data, err)
		}
		for _, keep := range []string{"# keep", "['#', ',']", "private = 'hidden,#'"} {
			if !strings.Contains(string(data), keep) {
				t.Fatalf("missing %s in %s", keep, data)
			}
		}
	}
}

func TestCodexSettingsUnsafePatchKeepsBothFiles(t *testing.T) {
	for _, input := range []string{"features = 'other'\n", "features = {secret = 'private'\n", "features = 4\nfeatures = 5\n"} {
		home := t.TempDir()
		for file, original := range map[string]string{"config.toml": input, "AGENTS.md": "original"} {
			if err := os.WriteFile(filepath.Join(home, file), []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
		}
		s := NewService(ServiceConfig{CodexHome: home})
		s.enabled = true
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"memory":{"agentsMd":"changed","featuresMemories":true}}`)))
		if w.Code != 400 || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("response=%d %s", w.Code, w.Body.String())
		}
		for file, original := range map[string]string{"config.toml": input, "AGENTS.md": "original"} {
			if raw, err := os.ReadFile(filepath.Join(home, file)); err != nil || string(raw) != original {
				t.Fatalf("unsafe modification of %s", file)
			}
		}
	}
}

func TestCodexSettingsOfficialDesktopCamelAndKebabKeysRoundTrip(t *testing.T) {
	home := t.TempDir()
	cfgPath := filepath.Join(home, "config.toml")
	initial := strings.Join([]string{
		`[desktop]`,
		`followUpQueueMode = "steer"`,
		`conversationDetailMode = "STEPS_COMMANDS"`,
		`preventSleepWhileRunning = true`,
		`show-context-window-usage = false`,
		`ambient-suggestions-enabled = false`,
		``,
	}, "\n")
	if err := os.WriteFile(cfgPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewService(ServiceConfig{CodexHome: home})
	snap, err := s.GetCodexSettings()
	if err != nil {
		t.Fatalf("GetCodexSettings failed: %v", err)
	}
	if snap.General.Desktop.FollowUpQueueMode != "steer" {
		t.Fatalf("expected followUpQueueMode=steer, got %q", snap.General.Desktop.FollowUpQueueMode)
	}
	if snap.General.Desktop.ConversationDetailMode != "default" {
		t.Fatalf("expected STEPS_COMMANDS -> default, got %q", snap.General.Desktop.ConversationDetailMode)
	}
	if !snap.General.Desktop.PreventSleepWhileRunning || snap.General.Desktop.ShowContextWindowUsage || snap.General.Desktop.AmbientSuggestionsEnabled {
		t.Fatalf("unexpected desktop bools from official keys: %+v", snap.General.Desktop)
	}

	nextQueue := "queue"
	nextDetail := "detailed"
	showCtx := true
	updated, err := s.UpdateCodexSettings(CodexSettingsPatch{
		General: &CodexGeneralSettingsPatch{
			Desktop: &CodexDesktopSettingsPatch{
				FollowUpQueueMode:      &nextQueue,
				ConversationDetailMode: &nextDetail,
				ShowContextWindowUsage: &showCtx,
			},
		},
	})
	if err != nil {
		t.Fatalf("UpdateCodexSettings failed: %v", err)
	}
	if updated.General.Desktop.FollowUpQueueMode != "queue" || updated.General.Desktop.ConversationDetailMode != "detailed" || !updated.General.Desktop.ShowContextWindowUsage {
		t.Fatalf("unexpected updated desktop settings: %+v", updated.General.Desktop)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	after := string(raw)
	for _, want := range []string{
		`followUpQueueMode = "queue"`,
		`conversationDetailMode = "STEPS_EXECUTION"`,
		`show-context-window-usage = true`,
	} {
		if !strings.Contains(after, want) {
			t.Fatalf("expected %q in patched config.toml:\n%s", want, after)
		}
	}
	if strings.Contains(after, "follow_up_queue_mode") {
		t.Fatalf("should update existing official followUpQueueMode in place without duplicating key:\n%s", after)
	}
}
