package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedAlert struct {
	kind     string
	threadID string
	title    string
	summary  string
	dedupKey string
}

func TestSubagentNotifications_SuppressedAcrossThreadStartedAndCollabItems(t *testing.T) {
	var (
		mu         sync.Mutex
		alerts     []recordedAlert
		dirtyCalls int
	)
	store := NewStateStore(StateCallbacks{
		OnAlertDedup: func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string) {
			mu.Lock()
			alerts = append(alerts, recordedAlert{
				kind:     kind,
				threadID: rawThreadID,
				title:    threadTitle,
				summary:  summary,
				dedupKey: dedupKey,
			})
			mu.Unlock()
		},
		OnThreadsDirty: func() {
			mu.Lock()
			dirtyCalls++
			mu.Unlock()
		},
	})
	defer store.Close()

	// 1) Root thread starts.
	store.HandleNotification("thread/started", json.RawMessage(`{
		"thread": {"id": "root_thr_1", "name": "审查设计文档", "source": "appServer"}
	}`))
	store.HandleNotification("turn/started", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turn": {"id": "root_turn_1", "status": "inProgress"}
	}`))

	// 2) Root spawns subagent_a via collabAgentToolCall and subagent_b via subAgentActivity.
	store.HandleNotification("item/started", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turnId": "root_turn_1",
		"item": {
			"id": "call_1",
			"type": "collabAgentToolCall",
			"tool": "spawnAgent",
			"status": "inProgress",
			"senderThreadId": "root_thr_1",
			"receiverThreadIds": ["sub_thr_a"],
			"agentsStates": {"sub_thr_a": {"status": "running"}}
		}
	}`))
	store.HandleNotification("item/started", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turnId": "root_turn_1",
		"item": {
			"id": "act_1",
			"type": "subAgentActivity",
			"kind": "started",
			"agentThreadId": "sub_thr_b",
			"agentPath": "/root/goldfish"
		}
	}`))

	// Also simulate a third subagent identified purely via thread/started metadata.
	store.HandleNotification("thread/started", json.RawMessage(`{
		"thread": {
			"id": "sub_thr_c",
			"parentThreadId": "root_thr_1",
			"agentNickname": "Meitner",
			"source": {"subAgent": {"threadSpawn": {"parentThreadId": "root_thr_1", "depth": 1}}}
		}
	}`))

	// 3) Root's intermediate turn finishes while subagents are still active -> MUST NOT push "done" yet.
	store.HandleNotification("turn/completed", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turn": {"id": "root_turn_1", "status": "completed"}
	}`))

	// 4) Subagents execute and complete (and one emits an error) -> MUST NEVER push alerts.
	for _, sid := range []string{"sub_thr_a", "sub_thr_b", "sub_thr_c"} {
		store.HandleNotification("turn/started", json.RawMessage(`{"threadId":"`+sid+`","turn":{"id":"t_`+sid+`","status":"inProgress"}}`))
		store.HandleNotification("item/completed", json.RawMessage(`{"threadId":"`+sid+`","turnId":"t_`+sid+`","item":{"id":"m_`+sid+`","type":"agentMessage","text":"已读完 Goldfish 角色并汇报主代理"}}`))
		store.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"`+sid+`","turn":{"id":"t_`+sid+`","status":"completed"}}`))
	}
	store.HandleNotification("error", json.RawMessage(`{"threadId":"sub_thr_c","turnId":"t_sub_thr_c_err","message":"subagent transient error"}`))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := store.FlushAlerts(ctx); err != nil {
		t.Fatalf("FlushAlerts failed: %v", err)
	}

	mu.Lock()
	if len(alerts) != 0 {
		t.Fatalf("expected 0 alerts while subagents ran and completed, got %+v", alerts)
	}
	mu.Unlock()

	// 5) Now all subagents have finished; root thread runs its final summary turn and completes -> EXACTLY 1 "done" alert.
	store.HandleNotification("turn/started", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turn": {"id": "root_turn_2", "status": "inProgress"}
	}`))
	store.HandleNotification("item/completed", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turnId": "root_turn_2",
		"item": {"id": "msg_final", "type": "agentMessage", "text": "全部审查已完成，结论如下。"}
	}`))
	store.HandleNotification("turn/completed", json.RawMessage(`{
		"threadId": "root_thr_1",
		"turn": {"id": "root_turn_2", "status": "completed"}
	}`))

	if err := store.FlushAlerts(ctx); err != nil {
		t.Fatalf("FlushAlerts failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(alerts) != 1 {
		t.Fatalf("expected exactly 1 final alert for root thread, got %d: %+v", len(alerts), alerts)
	}
	if alerts[0].kind != "done" || alerts[0].threadID != "root_thr_1" || !strings.Contains(alerts[0].summary, "全部审查已完成") {
		t.Fatalf("unexpected alert payload: %+v", alerts[0])
	}
	if dirtyCalls == 0 {
		t.Fatalf("expected OnThreadsDirty for root thread events")
	}
}

func TestSubagentNotifications_RolloutFallbackAfterReconnect(t *testing.T) {
	codexHome := t.TempDir()
	sessDir := filepath.Join(codexHome, "sessions", "2026", "12", "25")
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}

	subID := "019d6123-aaaa-7777-8888-111111111111"
	rootID := "019d6123-bbbb-7777-8888-222222222222"

	subHeader := `{"timestamp":"2026-12-25T11:15:00Z","type":"session_meta","payload":{"id":"` + subID + `","source":{"subagent":{"thread_spawn":{"parent_thread_id":"` + rootID + `","depth":1,"agent_nickname":"Meitner the 2nd"}}}}}` + "\n"
	rootHeader := `{"timestamp":"2026-12-25T11:10:00Z","type":"session_meta","payload":{"id":"` + rootID + `","source":"vscode"}}` + "\n"

	if err := os.WriteFile(filepath.Join(sessDir, "rollout-2026-12-25-"+subID+".jsonl"), []byte(subHeader), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "rollout-2026-12-25-"+rootID+".jsonl"), []byte(rootHeader), 0o600); err != nil {
		t.Fatal(err)
	}

	var (
		mu     sync.Mutex
		alerts []recordedAlert
	)
	svc := NewService(ServiceConfig{
		GOOS:      "darwin",
		CodexHome: codexHome,
		OnAlertDedup: func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string) {
			mu.Lock()
			alerts = append(alerts, recordedAlert{kind: kind, threadID: rawThreadID, summary: summary})
			mu.Unlock()
		},
	})
	defer svc.Stop()

	// Gateway reconnected mid-flight: never saw thread/started for either thread.
	svc.State().HandleNotification("turn/completed", json.RawMessage(`{
		"threadId": "`+subID+`",
		"turn": {"id": "sub_turn_1", "status": "completed"}
	}`))
	svc.State().HandleNotification("turn/completed", json.RawMessage(`{
		"threadId": "`+rootID+`",
		"turn": {"id": "root_turn_1", "status": "completed"}
	}`))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := svc.FlushAlerts(ctx); err != nil {
		t.Fatalf("FlushAlerts failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(alerts) != 1 || alerts[0].threadID != rootID {
		t.Fatalf("expected only root thread alert via rollout fallback, got %+v", alerts)
	}
	if !svc.State().IsSubagentThread(subID) {
		t.Fatalf("expected %s to be cached as subagent after fallback probe", subID)
	}
}

func TestSubagentReverseInteraction_NeverPoisonsRootThreadTurnCompletionBroadcast(t *testing.T) {
	var (
		mu     sync.Mutex
		alerts []recordedAlert
	)
	store := NewStateStore(StateCallbacks{
		OnAlertDedup: func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string) {
			mu.Lock()
			alerts = append(alerts, recordedAlert{kind: kind, threadID: rawThreadID, summary: summary})
			mu.Unlock()
		},
	})
	defer store.Close()

	rootID := "01a2747a-91e1-7602-9920-b9be2b1fb35e"
	childID := "01a2b666-02e7-7733-963c-cd3a650ba793"

	// 1) Root thread starts a turn (even without prior thread/started, e.g. resumed thread).
	store.HandleNotification("turn/started", json.RawMessage(`{
		"threadId": "`+rootID+`",
		"turn": {"id": "root_turn_live", "status": "inProgress"}
	}`))
	// Root spawns child subagent.
	store.HandleNotification("item/completed", json.RawMessage(`{
		"threadId": "`+rootID+`",
		"turnId": "root_turn_live",
		"item": {"id": "act_spawn", "type": "subAgentActivity", "kind": "started", "agentThreadId": "`+childID+`", "agentPath": "/root/auditor"}
	}`))

	// 2) Child subagent reports back to parent "/root" via both subAgentActivity & collabAgentToolCall!
	store.HandleNotification("turn/started", json.RawMessage(`{
		"threadId": "`+childID+`",
		"turn": {"id": "child_turn_1", "status": "inProgress"}
	}`))
	store.HandleNotification("item/completed", json.RawMessage(`{
		"threadId": "`+childID+`",
		"turnId": "child_turn_1",
		"item": {
			"id": "call_report_root",
			"type": "subAgentActivity",
			"kind": "interacted",
			"agentThreadId": "`+rootID+`",
			"agentPath": "/root"
		}
	}`))
	store.HandleNotification("item/completed", json.RawMessage(`{
		"threadId": "`+childID+`",
		"turnId": "child_turn_1",
		"item": {
			"id": "call_collab_back",
			"type": "collabAgentToolCall",
			"senderThreadId": "`+childID+`",
			"receiverThreadIds": ["`+rootID+`"],
			"agentsStates": {"`+rootID+`": {"status": "running"}}
		}
	}`))
	store.HandleNotification("turn/completed", json.RawMessage(`{
		"threadId": "`+childID+`",
		"turn": {"id": "child_turn_1", "status": "completed"}
	}`))

	if store.IsSubagentThread(rootID) {
		t.Fatalf("root thread %s MUST NEVER be poisoned into subagentThreads by child reverse interaction", rootID)
	}
	if !store.IsSubagentThread(childID) {
		t.Fatalf("child thread %s must remain marked as subagent", childID)
	}

	// 3) Root thread finishes -> MUST broadcast turn_updated(completed), threads_changed, AND fire done alert!
	sub, unsub := store.Subscribe()
	defer unsub()

	store.HandleNotification("item/completed", json.RawMessage(`{
		"threadId": "`+rootID+`",
		"turnId": "root_turn_live",
		"item": {"id": "msg_done", "type": "agentMessage", "phase": "final_answer", "text": "全部修复验证完成。"}
	}`))
	store.HandleNotification("turn/completed", json.RawMessage(`{
		"threadId": "`+rootID+`",
		"turn": {"id": "root_turn_live", "status": "completed"}
	}`))

	var gotTurnCompleted, gotThreadsChanged bool
	for _, ev := range sub.Drain() {
		if ev.Type == "turn_updated" && ev.ThreadID == rootID && ev.Turn != nil && ev.Turn.ID == "root_turn_live" && ev.Turn.Status == "completed" {
			gotTurnCompleted = true
		}
		if ev.Type == "threads_changed" && ev.ThreadID == rootID {
			gotThreadsChanged = true
		}
	}
	if !gotTurnCompleted || !gotThreadsChanged {
		t.Fatalf("root thread completion must broadcast turn_updated(completed) & threads_changed; got turn=%v threads=%v", gotTurnCompleted, gotThreadsChanged)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := store.FlushAlerts(ctx); err != nil {
		t.Fatalf("FlushAlerts failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(alerts) != 1 || alerts[0].threadID != rootID || alerts[0].kind != "done" {
		t.Fatalf("expected 1 done alert for root thread, got %+v", alerts)
	}
}

func TestCodexCatalogFilesSearchCompactAndStructuredInputs(t *testing.T) {
	// Verify normalizeTurnInputs keeps skill & mention alongside text & localImage.
	normalized := normalizeTurnInputs("请帮我分析", []TurnInputItem{
		{Type: "skill", Name: "slides", Path: "/skills/slides/SKILL.md"},
		{Type: "mention", Name: "main.go", Path: "/repo/cmd/main.go"},
		{Type: "skill", Name: "", Path: "/ignored"},
	})
	if len(normalized) != 3 {
		t.Fatalf("expected 3 normalized inputs, got %+v", normalized)
	}
	if normalized[1].Type != "skill" || normalized[1].Name != "slides" {
		t.Fatalf("unexpected skill item: %+v", normalized[1])
	}
	if normalized[2].Type != "mention" || normalized[2].Path != "/repo/cmd/main.go" {
		t.Fatalf("unexpected mention item: %+v", normalized[2])
	}

	// Setup workspace + local codex home + fake RPC server.
	codexHome := t.TempDir()
	skillDir := filepath.Join(codexHome, "skills", "local-helper")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: local-helper\ndescription: 本地兜底技能\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "web", "_chatgpt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("# demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "web", "_chatgpt", "app.js"), []byte("// app\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sR.Close()
	defer s2cW.Close()

	svc := NewService(ServiceConfig{GOOS: "darwin", CodexHome: codexHome})
	defer svc.Stop()
	conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
	defer conn.Close()
	svc.mu.Lock()
	svc.enabled = true
	svc.conn = conn
	svc.mu.Unlock()

	var (
		rpcMu             sync.Mutex
		compactCalledWith string
		turnStartParams   map[string]any
	)
	reply := func(v any) {
		b, _ := json.Marshal(v)
		_, _ = s2cW.Write(append(b, '\n'))
	}
	go func() {
		dec := json.NewDecoder(c2sR)
		for {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := dec.Decode(&msg); err != nil {
				return
			}
			switch msg.Method {
			case "thread/loaded/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"data": []string{}}})
			case "thread/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"data": []map[string]any{
						{"id": "thr_root", "name": "主会话", "source": "appServer"},
						{"id": "thr_sub", "name": "子代理", "parentThreadId": "thr_root", "source": map[string]any{"subAgent": map[string]any{"depth": 1}}},
					},
				}})
			case "skills/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"data": []map[string]any{
						{
							"cwd": workspace,
							"skills": []map[string]any{
								{
									"name":        "slides",
									"description": "创建幻灯片",
									"path":        "/builtin/slides/SKILL.md",
									"scope":       "user",
									"enabled":     true,
									"interface":   map[string]any{"displayName": "新建演示文稿", "shortDescription": "生成演示文稿"},
								},
							},
						},
					},
				}})
			case "plugin/installed":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"marketplaces": []map[string]any{
						{
							"name": "openai-curated",
							"plugins": []map[string]any{
								{
									"id":        "documents",
									"name":      "Documents",
									"installed": true,
									"enabled":   true,
									"interface": map[string]any{"displayName": "Documents", "shortDescription": "Create and edit documents"},
								},
							},
						},
					},
				}})
			case "mcpServerStatus/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"data": []map[string]any{
						{"name": "stitch", "runtimeStatus": "connected", "authStatus": "oAuth", "tools": map[string]any{"generate": map[string]any{}}},
					},
				}})
			case "collaborationMode/list":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"data": []map[string]any{
						{"name": "Plan", "mode": "plan", "model": "gpt-5.4", "reasoning_effort": "high"},
					},
				}})
			case "fuzzyFileSearch":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"files": []map[string]any{
						{"root": workspace, "path": "web/_chatgpt/app.js", "match_type": "file", "file_name": "app.js", "score": 900},
					},
				}})
			case "thread/resume":
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"thread": map[string]any{"id": "thr_root"}}})
			case "thread/compact/start":
				var p struct {
					ThreadID string `json:"threadId"`
				}
				_ = json.Unmarshal(msg.Params, &p)
				rpcMu.Lock()
				compactCalledWith = p.ThreadID
				rpcMu.Unlock()
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			case "turn/start":
				var p map[string]any
				_ = json.Unmarshal(msg.Params, &p)
				rpcMu.Lock()
				turnStartParams = p
				rpcMu.Unlock()
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
					"turn": map[string]any{"id": "turn_fast_1", "status": "inProgress"},
				}})
			default:
				reply(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}})
			}
		}
	}()

	h := NewHandler(svc)

	// 1) ListThreads filters out subagent thread.
	threads, _, err := svc.ListThreadsWithOptions(context.Background(), 20, "", true)
	if err != nil {
		t.Fatalf("ListThreadsWithOptions failed: %v", err)
	}
	if len(threads) != 1 || threads[0].ID != "thr_root" {
		t.Fatalf("expected only thr_root after filtering subagent, got %+v", threads)
	}

	// 2) GET /gateway/codex/catalog
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/codex/catalog?cwd="+workspace, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cat CodexCatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(cat.Skills) < 2 {
		t.Fatalf("expected RPC + local fallback skills (>=2), got %+v", cat.Skills)
	}
	if len(cat.Plugins) != 1 || cat.Plugins[0].DisplayName != "Documents" {
		t.Fatalf("unexpected plugins: %+v", cat.Plugins)
	}
	if len(cat.MCPServers) != 1 || cat.MCPServers[0].Name != "stitch" || cat.MCPServers[0].ToolCount != 1 {
		t.Fatalf("unexpected mcpServers: %+v", cat.MCPServers)
	}
	if len(cat.CollaborationModes) != 1 || cat.CollaborationModes[0].Mode != "plan" {
		t.Fatalf("unexpected collaborationModes: %+v", cat.CollaborationModes)
	}

	// 3) GET /gateway/codex/files/search (with query -> RPC; empty query -> local fallback)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/codex/files/search?cwd="+workspace+"&q=app", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("files search status=%d body=%s", rec.Code, rec.Body.String())
	}
	var fsRes FuzzyFileSearchAPIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fsRes); err != nil {
		t.Fatalf("decode files search: %v", err)
	}
	if len(fsRes.Files) != 1 || fsRes.Files[0].RelPath != "web/_chatgpt/app.js" {
		t.Fatalf("unexpected RPC files search result: %+v", fsRes.Files)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/codex/files/search?cwd="+workspace, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("local files search status=%d", rec.Code)
	}
	var fsLocal FuzzyFileSearchAPIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fsLocal); err != nil {
		t.Fatalf("decode local files search: %v", err)
	}
	if len(fsLocal.Files) == 0 {
		t.Fatalf("expected non-empty local workspace file list")
	}

	// 4) POST /gateway/codex/threads/thr_root/compact
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_root/compact", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("compact status=%d body=%s", rec.Code, rec.Body.String())
	}
	rpcMu.Lock()
	if compactCalledWith != "thr_root" {
		t.Fatalf("expected compact threadId thr_root, got %q", compactCalledWith)
	}
	rpcMu.Unlock()

	// 5) POST /gateway/codex/threads/thr_root/turns passes serviceTier, collaborationMode, skill & mention.
	body := `{"prompt":"请处理","serviceTier":"fast","collaborationMode":{"mode":"plan","settings":{"model":"gpt-5.4","reasoning_effort":"high","developer_instructions":null}},"input":[{"type":"skill","name":"slides","path":"/builtin/slides/SKILL.md"},{"type":"mention","name":"app.js","path":"` + filepath.ToSlash(filepath.Join(workspace, "web", "_chatgpt", "app.js")) + `"}]}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_root/turns", bytes.NewBufferString(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("turns status=%d body=%s", rec.Code, rec.Body.String())
	}
	rpcMu.Lock()
	if turnStartParams["serviceTier"] != "fast" {
		t.Fatalf("expected serviceTier=fast forwarded to turn/start, got %+v", turnStartParams)
	}
	if turnStartParams["collaborationMode"] == nil {
		t.Fatalf("expected collaborationMode forwarded to turn/start, got %+v", turnStartParams)
	}
	inList, _ := turnStartParams["input"].([]any)
	if len(inList) != 3 {
		t.Fatalf("expected 3 input items (text+skill+mention), got %+v", turnStartParams["input"])
	}
	rpcMu.Unlock()
}
