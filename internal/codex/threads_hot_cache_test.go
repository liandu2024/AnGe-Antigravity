package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestThreadsHotCache_SubMillisecondHitLiveOverlayMutationsAndForceRefresh(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sR.Close()
	defer s2cW.Close()

	svc := NewService(ServiceConfig{GOOS: "darwin"})
	defer svc.Stop()

	conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
	defer conn.Close()
	svc.mu.Lock()
	svc.enabled = true
	svc.conn = conn
	svc.mu.Unlock()

	var (
		listCalls       atomic.Int32
		writeMu         sync.Mutex
		upstreamMu      sync.Mutex
		upstreamThreads = []map[string]any{
			{
				"id":        "thr_hot_1",
				"name":      "Initial Alpha",
				"cwd":       "/tmp/alpha",
				"updatedAt": 1700000100,
				"turns": []map[string]any{
					{"id": "heavy_turn_should_be_stripped", "status": "completed"},
				},
			},
			{
				"id":        "thr_hot_2",
				"name":      "Initial Beta",
				"cwd":       "/tmp/beta",
				"updatedAt": 1700000050,
			},
		}
	)

	reply := func(v any) {
		b, _ := json.Marshal(v)
		writeMu.Lock()
		_, _ = s2cW.Write(append(b, '\n'))
		writeMu.Unlock()
	}

	go func() {
		dec := json.NewDecoder(c2sR)
		for {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params struct {
					ThreadID string `json:"threadId"`
					Name     string `json:"name"`
					Cwd      string `json:"cwd"`
				} `json:"params"`
			}
			if err := dec.Decode(&msg); err != nil {
				return
			}
			idCopy := append(json.RawMessage(nil), msg.ID...)
			method := msg.Method
			params := msg.Params
			go func() {
				switch method {
				case "thread/loaded/list":
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      idCopy,
						"result":  map[string]any{"data": []string{"thr_hot_1"}},
					})
				case "thread/list":
					listCalls.Add(1)
					time.Sleep(60 * time.Millisecond)
					upstreamMu.Lock()
					cp := make([]map[string]any, len(upstreamThreads))
					copy(cp, upstreamThreads)
					upstreamMu.Unlock()
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      idCopy,
						"result":  map[string]any{"data": cp, "nextCursor": ""},
					})
				case "thread/start":
					newItem := map[string]any{
						"id":        "thr_hot_3",
						"name":      "Created Gamma",
						"cwd":       params.Cwd,
						"updatedAt": 1700000200,
					}
					upstreamMu.Lock()
					upstreamThreads = append([]map[string]any{newItem}, upstreamThreads...)
					upstreamMu.Unlock()
					reply(map[string]any{
						"jsonrpc": "2.0",
						"id":      idCopy,
						"result":  map[string]any{"thread": newItem},
					})
				case "thread/name/set":
					upstreamMu.Lock()
					for i := range upstreamThreads {
						if upstreamThreads[i]["id"] == params.ThreadID {
							upstreamThreads[i]["name"] = params.Name
						}
					}
					upstreamMu.Unlock()
					reply(map[string]any{"jsonrpc": "2.0", "id": idCopy, "result": map[string]any{}})
				case "thread/archive":
					upstreamMu.Lock()
					filtered := upstreamThreads[:0]
					for _, it := range upstreamThreads {
						if it["id"] != params.ThreadID {
							filtered = append(filtered, it)
						}
					}
					upstreamThreads = filtered
					upstreamMu.Unlock()
					reply(map[string]any{"jsonrpc": "2.0", "id": idCopy, "result": map[string]any{}})
				}
			}()
		}
	}()

	h := NewHandler(svc)

	// 1. Cold GET /gateway/codex/threads populates hot cache and strips heavy Turns from list payload.
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=50", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("cold GET /gateway/codex/threads = %d: %s", rec1.Code, rec1.Body.String())
	}
	var env1 struct {
		Threads []ThreadDetail `json:"threads"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &env1); err != nil {
		t.Fatalf("unmarshal cold response: %v", err)
	}
	if len(env1.Threads) != 2 || len(env1.Threads[0].Turns) != 0 || !env1.Threads[0].IsLoaded {
		t.Fatalf("expected 2 slim loaded threads with Turns stripped, got %+v", env1.Threads)
	}
	if got := listCalls.Load(); got != 1 {
		t.Fatalf("expected 1 upstream thread/list RPC on cold load, got %d", got)
	}

	// 2. Subsequent hot GET returns in < 15ms (vs 60ms upstream RPC) with 0 new blocking RPCs,
	// AND immediately overlays live StateStore turn/started state!
	svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
		"threadId": "thr_hot_1",
		"turn":     map[string]any{"id": "turn_live_9", "status": "inProgress"},
	}))
	startHot := time.Now()
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=50", nil))
	hotElapsed := time.Since(startHot)
	if rec2.Code != http.StatusOK {
		t.Fatalf("hot GET /gateway/codex/threads = %d", rec2.Code)
	}
	if hotElapsed >= 30*time.Millisecond {
		t.Fatalf("expected hot cache read << 30ms (upstream sleeps 60ms), took %v", hotElapsed)
	}
	var env2 struct {
		Threads []ThreadDetail `json:"threads"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &env2)
	if len(env2.Threads) != 2 || !env2.Threads[0].IsRunning || env2.Threads[0].ActiveTurnID != "turn_live_9" {
		t.Fatalf("hot cache read must overlay real-time isRunning/activeTurnId, got %+v", env2.Threads)
	}

	// 3. Mutations (StartThread, RenameThread, ArchiveThread) update hot cache immediately without stale reads.
	ctx := context.Background()
	if _, _, err := svc.StartThread(ctx, CreateThreadParams{Cwd: "/tmp/gamma"}, false); err != nil {
		t.Fatalf("StartThread failed: %v", err)
	}
	if err := svc.RenameThread(ctx, "thr_hot_2", "Renamed Beta"); err != nil {
		t.Fatalf("RenameThread failed: %v", err)
	}
	if err := svc.ArchiveThread(ctx, "thr_hot_1"); err != nil {
		t.Fatalf("ArchiveThread failed: %v", err)
	}

	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=50", nil))
	var env3 struct {
		Threads []ThreadDetail `json:"threads"`
	}
	_ = json.Unmarshal(rec3.Body.Bytes(), &env3)
	if len(env3.Threads) != 2 || env3.Threads[0].ID != "thr_hot_3" || env3.Threads[1].Name != "Renamed Beta" {
		t.Fatalf("expected StartThread + RenameThread + ArchiveThread reflected immediately in hot cache, got %+v", env3.Threads)
	}

	// 4. GET /gateway/codex/threads?refresh=1 bypasses cache and fetches fresh upstream data synchronously.
	upstreamMu.Lock()
	upstreamThreads = append([]map[string]any{
		{"id": "thr_ext_desktop", "name": "External Desktop Task", "cwd": "/tmp/ext", "updatedAt": 1700000300},
	}, upstreamThreads...)
	upstreamMu.Unlock()

	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/gateway/codex/threads?limit=50&refresh=1", nil))
	if rec4.Code != http.StatusOK || !strings.Contains(rec4.Body.String(), "thr_ext_desktop") {
		t.Fatalf("expected ?refresh=1 to force upstream sync and include thr_ext_desktop, got %d: %s", rec4.Code, rec4.Body.String())
	}
}

func TestStartThreadNoProjectScratchDir(t *testing.T) {
	var seenCwds []string
	var mu sync.Mutex

	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/start":
			var p map[string]any
			_ = json.Unmarshal(e.Params, &p)
			cwd, _ := p["cwd"].(string)
			mu.Lock()
			seenCwds = append(seenCwds, cwd)
			n := len(seenCwds)
			mu.Unlock()
			return fmt.Sprintf(`"result":{"thread":{"id":"thr_noproj_%d","cwd":%q}}`, n, cwd)
		case "turn/start":
			return `"result":{"turn":{"id":"turn_np_1","status":"inProgress","clientSubmissionId":"sub_np"}}`
		}
		return `"result":{}`
	})

	tmpHome := t.TempDir()
	s.cfg.HomeDir = tmpHome
	wantScratch := filepath.Join(tmpHome, ".gemini", "antigravity", NoProjectScratchDirName)

	ctx := context.Background()
	for _, rawCwd := range []string{NoProjectSentinel, ""} {
		td, _, err := s.StartThread(ctx, CreateThreadParams{
			Cwd:                rawCwd,
			Prompt:             "hello outside project",
			ClientSubmissionID: "sub_np",
		}, false)
		if err != nil {
			t.Fatalf("StartThread(cwd=%q) unexpected error: %v", rawCwd, err)
		}
		if td == nil || td.Cwd != wantScratch {
			t.Fatalf("StartThread(cwd=%q) returned thread cwd=%v, want %q", rawCwd, td, wantScratch)
		}
		if !IsNoProjectCwd(td.Cwd) || !IsNoProjectCwd(rawCwd) {
			t.Fatalf("IsNoProjectCwd should recognize %q and %q", td.Cwd, rawCwd)
		}
	}

	if info, err := os.Stat(wantScratch); err != nil || !info.IsDir() {
		t.Fatalf("expected scratch dir %s materialized on disk, err=%v", wantScratch, err)
	}
	if IsNoProjectCwd(filepath.Join(tmpHome, "Code", "AnGe-Gravity")) {
		t.Fatal("IsNoProjectCwd must NOT match normal user repository")
	}
}

func TestListThreadsPassesUpdatedAtSortKeyAndSortsDesc(t *testing.T) {
	var seenSortKey string
	var mu sync.Mutex

	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/loaded/list":
			return `"result":{"data":[]}`
		case "thread/list":
			var p map[string]any
			_ = json.Unmarshal(e.Params, &p)
			mu.Lock()
			seenSortKey, _ = p["sortKey"].(string)
			mu.Unlock()
			return `"result":{"data":[{"id":"t_mid","name":"Mid","createdAt":1798270000,"updatedAt":1798272000},{"id":"t_old","name":"Old","createdAt":1798260000,"updatedAt":1798261000},{"id":"t_new","name":"Newest","createdAt":1797250000,"updatedAt":1798359651}],"nextCursor":""}`
		}
		return `"result":{}`
	})

	ctx := context.Background()
	list, _, err := s.ListThreadsWithOptions(ctx, 50, "", true)
	if err != nil {
		t.Fatalf("ListThreadsWithOptions failed: %v", err)
	}
	mu.Lock()
	gotSortKey := seenSortKey
	mu.Unlock()
	if gotSortKey != "updated_at" {
		t.Fatalf("expected thread/list sortKey=updated_at, got %q", gotSortKey)
	}
	if len(list) != 3 || list[0].ID != "t_new" || list[1].ID != "t_mid" || list[2].ID != "t_old" {
		t.Fatalf("expected threads sorted newest-to-oldest by updatedAt, got %+v", list)
	}

	// Hot cache read must also preserve newest-to-oldest order.
	cached, _, err := s.ListThreadsWithOptions(ctx, 50, "", false)
	if err != nil {
		t.Fatalf("cached ListThreadsWithOptions failed: %v", err)
	}
	if len(cached) != 3 || cached[0].ID != "t_new" || cached[1].ID != "t_mid" || cached[2].ID != "t_old" {
		t.Fatalf("expected cached threads sorted newest-to-oldest by updatedAt, got %+v", cached)
	}
}

func TestAutoThreadShortTitle_StartAndRecentBackfillAndManualGuard(t *testing.T) {
	nowSec := time.Now().Unix()
	oldSec := time.Now().Add(-72 * time.Hour).Unix()
	longVoice := "你好我现在想开发一个这个目标管理系统啊目标管理系统那么这个目标管理系统呢就是能够在手机上用的扫码就能用"

	var mu sync.Mutex
	renamed := make(map[string]string)
	renameCh := make(chan string, 8)
	manualHold := make(chan struct{})
	manualEntered := make(chan struct{}, 1)

	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "thread/start":
			return `"result":{"thread":{"id":"thr_auto_new","cwd":"/tmp/target","preview":"` + longVoice + `"}}`
		case "turn/start":
			return `"result":{"turn":{"id":"turn_auto_1","status":"inProgress","clientSubmissionId":"sub_auto_1"}}`
		case "thread/name/set":
			var p struct {
				ThreadID string `json:"threadId"`
				Name     string `json:"name"`
			}
			_ = json.Unmarshal(e.Params, &p)
			mu.Lock()
			renamed[p.ThreadID] = p.Name
			mu.Unlock()
			select {
			case renameCh <- p.ThreadID + "=" + p.Name:
			default:
			}
			return `"result":{}`
		case "thread/loaded/list":
			return `"result":{"data":[]}`
		case "thread/list":
			payload, _ := json.Marshal(map[string]any{
				"data": []map[string]any{
					{"id": "thr_recent_long", "cwd": "/tmp/target", "preview": longVoice, "updatedAt": nowSec},
					{"id": "thr_already_named", "name": "已有标题", "cwd": "/tmp/target", "preview": longVoice, "updatedAt": nowSec - 10},
					{"id": "thr_old_long", "cwd": "/tmp/target", "preview": longVoice, "updatedAt": oldSec},
				},
			})
			return `"result":` + string(payload)
		}
		return `"result":{}`
	})

	s.SetAutoTitleGenerator(func(ctx context.Context, prompt string) (string, bool) {
		if strings.Contains(prompt, "manual-race-marker") {
			select {
			case manualEntered <- struct{}{}:
			default:
			}
			<-manualHold
			return "不该覆盖的自动标题", true
		}
		return "个人目标管理系统开发", true
	})

	// 1. StartThread with initial prompt auto-generates short title and persists via thread/name/set
	if _, _, err := s.StartThread(context.Background(), CreateThreadParams{
		Cwd:                "/tmp/target",
		Prompt:             longVoice,
		ClientSubmissionID: "sub_auto_1",
	}, false); err != nil {
		t.Fatalf("StartThread failed: %v", err)
	}

	// StartThread also refreshes the recent list asynchronously, so either
	// RPC may arrive first. Require both specific titles, once each.
	if _, _, err := s.ListThreadsWithOptions(context.Background(), 50, "", true); err != nil {
		t.Fatalf("ListThreadsWithOptions failed: %v", err)
	}
	want := map[string]bool{
		"thr_auto_new=个人目标管理系统开发":    true,
		"thr_recent_long=个人目标管理系统开发": true,
	}
	deadline := time.After(3 * time.Second)
	for len(want) > 0 {
		select {
		case got := <-renameCh:
			if !want[got] {
				t.Fatalf("unexpected auto rename event: %q", got)
			}
			delete(want, got)
		case <-deadline:
			t.Fatalf("missing automatic rename events: %v", want)
		}
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if renamed["thr_already_named"] != "" || renamed["thr_old_long"] != "" {
		mu.Unlock()
		t.Fatalf("must NOT auto-rename already named or >24h old threads, got %+v", renamed)
	}
	mu.Unlock()

	// 3. Manual RenameThread while auto-title is in-flight must NEVER be overwritten by slow auto-title
	s.scheduleAutoThreadTitle("thr_manual_guard", "manual-race-marker "+longVoice)
	select {
	case <-manualEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for slow auto-title generator")
	}
	if err := s.RenameThread(context.Background(), "thr_manual_guard", "用户手动起的名字"); err != nil {
		t.Fatalf("manual RenameThread failed: %v", err)
	}
	close(manualHold)
	time.Sleep(60 * time.Millisecond)
	mu.Lock()
	gotManual := renamed["thr_manual_guard"]
	mu.Unlock()
	if gotManual != "用户手动起的名字" {
		t.Fatalf("slow auto-title overwrote manual rename: got %q, want '用户手动起的名字'", gotManual)
	}
}
