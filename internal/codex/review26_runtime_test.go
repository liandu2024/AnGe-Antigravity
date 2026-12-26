package codex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReview26ReadResumeKeepsContinuedTurn(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	var resumes atomic.Int32
	s := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method == "thread/resume" {
			resumes.Add(1)
		}
		switch e.Method {
		case "thread/resume", "thread/read":
			return `"result":{"thread":{"id":"q","status":{"type":"active"},"turns":[{"id":"n","status":"interrupted","items":[{"id":"msg","type":"userMessage","text":"continue"}]}]}}`
		case "thread/list", "thread/loaded/list":
			return `"result":{"data":[]}`
		default:
			return `"result":{}`
		}
	})
	s.State().MarkActivityCalibrated()
	td, err := s.ReadThread(context.Background(), "q")
	if err != nil || resumes.Load() != 1 || !td.IsRunning || td.ActiveTurnID != "n" ||
		s.State().ActiveTurnID("q") != "n" || s.State().CanSafelyRotateDaemon() {
		t.Fatalf("resume lost active turn: detail=%+v resumes=%d active=%q err=%v", td, resumes.Load(), s.State().ActiveTurnID("q"), err)
	}
	s.State().HandleServerRequest(json.RawMessage("11"), "item/tool/requestUserInput", json.RawMessage(`{"threadId":"q","turnId":"n","itemId":"m","questions":[{"id":"foo"}]}`))
	if len(s.State().PendingApprovals("q")) != 1 {
		t.Fatal("continued turn must still accept an approval request")
	}
	if err := s.InterruptTurn(context.Background(), "q", "n"); err != nil {
		t.Fatalf("continued turn must remain interruptible: %v", err)
	}
}

func TestReview26LateTerminalCannotCloseReusedTurn(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	defer st.Close()
	st.MarkActivityCalibrated()
	start := json.RawMessage(`{"threadId":"q","turn":{"id":"n","status":"inProgress"}}`)
	st.HandleNotification("turn/started", start)
	st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"q","turn":{"id":"n","status":"interrupted"}}`))
	wm := st.CaptureThreadReadWatermark("q")
	st.HandleNotification("turn/started", start)
	st.HandleServerRequest(json.RawMessage("11"), "item/tool/requestUserInput", json.RawMessage(`{"threadId":"q","turnId":"n","itemId":"m","questions":[{"id":"foo"}]}`))
	detail := func() ThreadDetail {
		return ThreadDetail{ID: "q", Status: json.RawMessage(`"idle"`), Turns: []TurnSnapshot{{ID: "n", Status: "interrupted"}}}
	}
	td := detail()
	st.MergeThreadDetailWithWatermark(&td, &wm)
	if st.ActiveTurnID("q") != "n" || len(st.PendingApprovals("q")) != 1 || st.CanSafelyRotateDaemon() ||
		!td.IsRunning || td.ActiveTurnID != "n" || td.Turns[0].Status != "inProgress" || !td.HasPendingApproval {
		t.Fatalf("old reply no longer owns the resumed turn: %+v", td)
	}
	wm = st.CaptureThreadReadWatermark("q")
	td = detail()
	st.MergeThreadDetailWithWatermark(&td, &wm)
	if st.ActiveTurnID("q") != "" || len(st.PendingApprovals("q")) != 0 || !st.CanSafelyRotateDaemon() {
		t.Fatal("fresh terminal snapshot did not clean up previous activity")
	}
}

func TestReview26LateTerminalStillClosesOriginalTurn(t *testing.T) {
	st := NewStateStore(StateCallbacks{})
	defer st.Close()
	st.MarkActivityCalibrated()
	st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"q","turn":{"id":"first","status":"inProgress"}}`))
	wm := st.CaptureThreadReadWatermark("q")
	st.HandleNotification("turn/started", json.RawMessage(`{"threadId":"q","turn":{"id":"next","status":"inProgress"}}`))
	td := ThreadDetail{ID: "q", Turns: []TurnSnapshot{{ID: "first", Status: "completed"}}}
	st.MergeThreadDetailWithWatermark(&td, &wm)
	if st.ActiveTurnID("q") != "next" || td.Turns[0].Status != "completed" {
		t.Fatalf("original turn did not close independently: %+v", td)
	}
	st.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"q","turn":{"id":"next","status":"completed"}}`))
	if !st.CanSafelyRotateDaemon() {
		t.Fatal("original turn still open after both turns completed")
	}
}

func TestReview26DisabledEngineBlocksSettingsAndWrites(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	const original = "model = \"unchanged\"\n"
	if err := os.WriteFile(cfg, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	s := NewService(ServiceConfig{CodexHome: dir, DataDir: dir})
	defer s.Stop()
	h := NewHandler(s)
	for _, op := range []struct {
		method, endpoint string
		want             int
	}{
		{"GET", "settings", 503}, {"PATCH", "settings", 503}, {"PUT", "task-reads", 503}, {"GET", "status", 200}, {"GET", "task-reads", 200},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(op.method, "/gateway/codex/"+op.endpoint, strings.NewReader(`{"general":{"model":"demo-model"}}`)))
		if w.Code != op.want || op.want == 503 && !strings.Contains(w.Body.String(), "codex_engine_disabled") {
			t.Fatalf("%s %s returned %d %s", op.method, op.endpoint, w.Code, w.Body.String())
		}
	}
	if raw, err := os.ReadFile(cfg); err != nil || string(raw) != original {
		t.Fatalf("disabled engine changed settings: %q, %v", raw, err)
	}
}

func TestReview26QuotaRefreshRechecksIdentityAndLogout(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	var reads, phase atomic.Int32
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "account/read":
			reads.Add(1)
			switch phase.Load() {
			case 0:
				return `"result":{"account":{"email":"A@example.test","planType":"pro"}}`
			case 1, 2:
				return `"result":{"account":{"email":"B@example.test","planType":"other"}}`
			default:
				return `"result":{"account":null,"requiresOpenaiAuth":true}`
			}
		case "account/rateLimits/read":
			switch phase.Load() {
			case 0:
				return `"result":{"rateLimits":{"primary":{"usedPercent":20}}}`
			case 1:
				return `"error":{"code":-32603,"message":"failed quota lookup"}`
			default:
				return `"result":{"rateLimits":{"primary":{"usedPercent":80}}}`
			}
		}
		return `"result":{}`
	})
	s.cfg.ProcessLister = func(context.Context) ([]ProcessEntry, error) { return nil, nil }
	h := NewHandler(s)
	for i, want := range []struct{ email, quota string }{
		{"A@example.test", "20"}, {"B@example.test", ""}, {"B@example.test", "80"}, {"", ""},
	} {
		phase.Store(int32(i))
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", "/gateway/codex/status?refresh_quota=1", nil))
		var snap StatusSnapshot
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &snap) != nil {
			t.Fatalf("status: %d %s", r.Code, r.Body.String())
		}
		if want.email == "" && snap.Account != nil || want.email != "" && (snap.Account == nil || snap.Account.Email != want.email) ||
			want.quota == "" && snap.RateLimits != nil || want.quota != "" && (snap.RateLimits == nil || !strings.Contains(string(snap.RateLimits.RateLimits), want.quota)) {
			t.Fatalf("phase %d mixed account and quota: %s", i, r.Body.String())
		}
	}
	if reads.Load() < 4 {
		t.Fatalf("identity checks: %d", reads.Load())
	}
}

func TestReview26QuotaSwitchDuringBackgroundRefresh(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	var reads atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	s := review23PipeService(t, func(e rpcEnvelope) string {
		switch e.Method {
		case "account/read":
			if reads.Add(1) == 1 {
				return `"result":{"account":{"email":"A@example.test"}}`
			}
			return `"result":{"account":{"email":"B@example.test"}}`
		case "account/rateLimits/read":
			if reads.Load() == 1 {
				close(started)
				<-release
				return `"result":{"rateLimits":{"primary":{"usedPercent":20}}}`
			}
			return `"result":{"rateLimits":{"primary":{"usedPercent":80}}}`
		}
		return `"result":{}`
	})
	first := s.refreshRateLimitsAsync(s.conn, true)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("first quota request did not start")
	}
	s.mu.Lock()
	s.clearAccountLocked()
	s.mu.Unlock()
	second := s.refreshRateLimitsAsync(s.conn, false)
	close(release)
	if second == nil {
		t.Fatal("old account blocked the new account's refresh")
	}
	for _, done := range []<-chan struct{}{first, second} {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("quota refresh did not finish")
		}
	}
	snap := s.Status(nil)
	if snap.Account == nil || snap.Account.Email != "B@example.test" ||
		snap.RateLimits == nil || !strings.Contains(string(snap.RateLimits.RateLimits), "80") {
		t.Fatalf("new account lost after a late quota response: %+v", snap)
	}
}

func TestReview26SteerRequiresConsistentReceipt(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	for _, tc := range []struct {
		result string
		want   int
	}{
		{`{"turnId":"other"}`, 504}, {`{"turnId":"n","threadId":"other"}`, 504},
		{`{"ok":false}`, 504}, {`null`, 504}, {`{"turnId":"n"}`, 200}, {`{}`, 200},
	} {
		t.Run(tc.result, func(t *testing.T) {
			s := review23PipeService(t, func(e rpcEnvelope) string {
				if e.Method == "turn/steer" {
					return `"result":` + tc.result
				}
				return `"result":{"data":[]}`
			})
			s.State().HandleNotification("turn/started", json.RawMessage(`{"threadId":"q","turn":{"id":"n","status":"inProgress"}}`))
			w := httptest.NewRecorder()
			NewHandler(s).ServeHTTP(w, httptest.NewRequest("POST", "/gateway/codex/threads/q/steer", strings.NewReader(`{"expectedTurnId":"n","prompt":"continue"}`)))
			var got struct {
				OK                        bool
				Outcome, ThreadID, TurnID string
			}
			if w.Code != tc.want || json.Unmarshal(w.Body.Bytes(), &got) != nil ||
				tc.want == http.StatusOK && (!got.OK || got.TurnID != "n" || got.ThreadID != "q") ||
				tc.want != http.StatusOK && (got.OK || got.Outcome != "unknown") {
				t.Fatalf("steer result=%s returned %d %s", tc.result, w.Code, w.Body.String())
			}
		})
	}
}

func TestReview26HelloBeforeProcessListing(t *testing.T) {
	release := make(chan struct{})
	s := NewService(ServiceConfig{CodexHome: t.TempDir(), ProcessLister: func(ctx context.Context) ([]ProcessEntry, error) {
		select {
		case <-release:
			return []ProcessEntry{{PID: 15, Command: expectedChatGPTMainExecutable("/Applications/ChatGPT.app")}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}})
	defer s.Stop()
	s.enabled = true
	ws, cleanup := dialInMemoryCodexWS(t, NewHandler(s))
	defer cleanup()
	_ = ws.SetReadDeadline(time.Now().Add(time.Second))
	var ev WSEvent
	if err := ws.ReadJSON(&ev); err != nil || ev.Type != "hello" || ev.Status == nil || ev.Status.TakeoverState != TakeoverAppClosed {
		t.Fatalf("hello blocked by process listing: %+v %v", ev, err)
	}
	close(release)
	if err := ws.ReadJSON(&ev); err != nil || ev.Type != "status_changed" || ev.Status == nil || ev.Status.TakeoverState != TakeoverUnattachedStdio {
		t.Fatalf("missing refreshed desktop state: %+v %v", ev, err)
	}
}
