package codex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
)

func TestComputeNextRunAtMs_HourlyDailyWeekly(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 26, 10, 30, 0, 0, loc) // Saturday

	hourly := time.UnixMilli(computeNextRunAtMs("FREQ=HOURLY;INTERVAL=2;BYMINUTE=15", now)).In(loc)
	if hourly.Hour() != 12 || hourly.Minute() != 15 {
		t.Fatalf("hourly next run expected 12:15, got %v", hourly)
	}

	dailyFuture := time.UnixMilli(computeNextRunAtMs("FREQ=DAILY;BYHOUR=14;BYMINUTE=0", now)).In(loc)
	if dailyFuture.Day() != 26 || dailyFuture.Hour() != 14 || dailyFuture.Minute() != 0 {
		t.Fatalf("daily same-day next run expected Dec 26 14:00, got %v", dailyFuture)
	}

	dailyNextDay := time.UnixMilli(computeNextRunAtMs("FREQ=DAILY;BYHOUR=9;BYMINUTE=0", now)).In(loc)
	if dailyNextDay.Day() != 27 || dailyNextDay.Hour() != 9 || dailyNextDay.Minute() != 0 {
		t.Fatalf("daily next-day run expected Dec 27 09:00, got %v", dailyNextDay)
	}

	weeklyMon := time.UnixMilli(computeNextRunAtMs("FREQ=WEEKLY;BYDAY=MO;BYHOUR=9;BYMINUTE=30", now)).In(loc)
	if weeklyMon.Weekday() != time.Monday || weeklyMon.Hour() != 9 || weeklyMon.Minute() != 30 {
		t.Fatalf("weekly Monday next run expected Monday 09:30, got %v (%v)", weeklyMon, weeklyMon.Weekday())
	}
}

func TestCodexAutomations_SQLiteAndFallbackCRUD(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	svc := NewService(ServiceConfig{CodexHome: codexHome, HomeDir: codexHome})
	svc.enabled = true
	h := NewHandler(svc)

	// 1) A JSON draft supports manual use only, never a fake schedule.
	rejected := httptest.NewRecorder()
	h.ServeHTTP(rejected, httptest.NewRequest(http.MethodPost, "/gateway/codex/automations", strings.NewReader(`{"name":"test","prompt":"test"}`)))
	if rejected.Code != http.StatusServiceUnavailable || !strings.Contains(rejected.Body.String(), "automation_scheduler_unavailable") {
		t.Fatalf("unexpected schedule creation result: %d %s", rejected.Code, rejected.Body.String())
	}
	if _, err := os.Stat(svc.fallbackAutomationsJSONPath()); !os.IsNotExist(err) {
		t.Fatal("failed create wrote a draft")
	}
	createReq := httptest.NewRequest(http.MethodPost, "/gateway/codex/automations", strings.NewReader(`{
		"name": "每日巡检",
        "status": "PAUSED",
		"prompt": "检查仓库测试与依赖更新",
		"rrule": "FREQ=DAILY;BYHOUR=9;BYMINUTE=0",
		"cwds": ["/workspace/demo"]
	}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, createReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("fallback create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		OK         bool            `json:"ok"`
		Automation CodexAutomation `json:"automation"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || !created.OK || created.Automation.ID == "" {
		t.Fatalf("invalid create response: %s", rec.Body.String())
	}
	if created.Automation.NextRunAt != 0 || created.Automation.Status != "PAUSED" || created.Automation.Source != "json" {
		t.Fatalf("expected paused draft without nextRunAt, got %+v", created.Automation)
	}

	// Guest LAN write must be rejected with 403
	guestReq := httptest.NewRequest(http.MethodDelete, "/gateway/codex/automations/"+created.Automation.ID, nil)
	guestReq = guestReq.WithContext(context.WithValue(guestReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-guest-1"}))
	guestRec := httptest.NewRecorder()
	h.ServeHTTP(guestRec, guestReq)
	if guestRec.Code != http.StatusForbidden {
		t.Fatalf("guest delete must return 403, got %d", guestRec.Code)
	}

	rejected = httptest.NewRecorder()
	h.ServeHTTP(rejected, httptest.NewRequest(http.MethodPatch, "/gateway/codex/automations/"+created.Automation.ID, strings.NewReader(`{"status":"ACTIVE"}`)))
	if rejected.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected activation: %d", rejected.Code)
	}
	// Pause via PATCH
	patchRec := httptest.NewRecorder()
	h.ServeHTTP(patchRec, httptest.NewRequest(http.MethodPatch, "/gateway/codex/automations/"+created.Automation.ID, strings.NewReader(`{"status":"PAUSED"}`)))
	if patchRec.Code != http.StatusOK || !strings.Contains(patchRec.Body.String(), `"status":"PAUSED"`) {
		t.Fatalf("patch pause failed: code=%d body=%s", patchRec.Code, patchRec.Body.String())
	}

	// Delete via DELETE
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/gateway/codex/automations/"+created.Automation.ID, nil))
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete failed: code=%d body=%s", delRec.Code, delRec.Body.String())
	}

	// Legacy JSON marked active must be demoted without losing the draft or its manual history.
	draft := created.Automation
	draft.Status, draft.NextRunAt = "ACTIVE", 1900000000000
	draft.Runs = []CodexAutomationRun{{ThreadID: "draft-run", AutomationID: draft.ID, Status: "RUNNING"}}
	if err := svc.writeFallbackAutomationsUnlocked([]CodexAutomation{draft}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	legacy, err := svc.ListAutomations(ctx)
	if err != nil || legacy.SchedulerAvailable || len(legacy.Automations) != 1 || legacy.Automations[0].Status != "PAUSED" || legacy.Automations[0].NextRunAt != 0 {
		t.Fatalf("legacy draft: %+v err=%v", legacy, err)
	}
	// 2) Native codex.db SQLite schema compatibility check (if sqlite3 CLI is present)
	if _, err := exec.LookPath("sqlite3"); err == nil {
		sqliteDir := filepath.Join(codexHome, "sqlite")
		if err := os.MkdirAll(sqliteDir, 0o700); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(sqliteDir, "codex.db")
		schema := `
CREATE TABLE automations (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  prompt TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'ACTIVE',
  next_run_at INTEGER,
  last_run_at INTEGER,
  cwds TEXT NOT NULL DEFAULT '[]',
  rrule TEXT NOT NULL DEFAULT 'FREQ=HOURLY;INTERVAL=24;BYMINUTE=0',
  model TEXT,
  reasoning_effort TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  kind TEXT NOT NULL DEFAULT 'cron',
  installation_id TEXT,
  auto_archive INTEGER NOT NULL DEFAULT 0,
  next_run_nominal_at INTEGER
);
CREATE TABLE automation_runs (
  thread_id TEXT PRIMARY KEY,
  automation_id TEXT NOT NULL,
  status TEXT NOT NULL,
  read_at INTEGER,
  thread_title TEXT,
  source_cwd TEXT,
  inbox_title TEXT,
  inbox_summary TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);`
		if _, err := runSQLiteQuery(context.Background(), dbPath, schema, false); err != nil {
			t.Fatalf("init sqlite schema: %v", err)
		}

		sqlRec := httptest.NewRecorder()
		h.ServeHTTP(sqlRec, httptest.NewRequest(http.MethodPost, "/gateway/codex/automations", strings.NewReader(`{
			"name": "SQLite 定时任务",
			"prompt": "汇总项目变更'含单引号'",
			"rrule": "FREQ=WEEKLY;BYDAY=MO,FR;BYHOUR=10;BYMINUTE=0",
			"cwds": ["/workspace/repo"]
		}`)))
		if sqlRec.Code != http.StatusOK {
			t.Fatalf("sqlite create status=%d body=%s", sqlRec.Code, sqlRec.Body.String())
		}

		listRec := httptest.NewRecorder()
		h.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/gateway/codex/automations", nil))
		if listRec.Code != http.StatusOK {
			t.Fatalf("sqlite list status=%d body=%s", listRec.Code, listRec.Body.String())
		}
		var listResp CodexAutomationsResponse
		if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
			t.Fatalf("decode list: %v", err)
		}
		if listResp.Source != "codex_sqlite" || !listResp.SchedulerAvailable || len(listResp.Automations) != 2 {
			t.Fatalf("expected SQLite task plus draft, got source=%s len=%d", listResp.Source, len(listResp.Automations))
		}
		native := listResp.Automations[0]
		if native.Source != "sqlite" {
			native = listResp.Automations[1]
		}
		if native.Status != "ACTIVE" || native.NextRunAt == 0 || !strings.Contains(native.Prompt, "含单引号") {
			t.Fatalf("prompt single-quote escaping broken: %q", listResp.Automations[0].Prompt)
		}
		// A rename cannot synthesize new nominal, actual or project fields.
		stmt := `UPDATE automations SET next_run_at=1888888888888, next_run_nominal_at=1777777777777, cwds='["/a","/b"]', rrule='FREQ=WEEKLY;BYDAY=MO,FR;BYHOUR=10;BYMINUTE=7';`
		if _, err := runSQLiteQuery(ctx, dbPath, stmt, false); err != nil {
			t.Fatal(err)
		}
		renamed := "changed"
		updated, err := svc.UpdateAutomation(ctx, native.ID, AutomationUpsertRequest{Name: &renamed})
		if err != nil || updated.NextRunAt != 1888888888888 || len(updated.Cwds) != 2 {
			t.Fatalf("renamed: %+v err=%v", updated, err)
		}
		raw, err := runSQLiteQuery(ctx, dbPath, "SELECT name,next_run_at,next_run_nominal_at,cwds,rrule FROM automations;", false)
		if err != nil || strings.TrimSpace(string(raw)) != `changed|1888888888888|1777777777777|["/a","/b"]|FREQ=WEEKLY;BYDAY=MO,FR;BYHOUR=10;BYMINUTE=7` {
			t.Fatalf("unexpected rename: %s err=%v", raw, err)
		}
		updated, err = svc.UpdateAutomation(ctx, draft.ID, AutomationUpsertRequest{Name: &renamed})
		if err != nil || updated.Source != "json" || updated.Status != "PAUSED" {
			t.Fatalf("renamed draft: %+v err=%v", updated, err)
		}
		active := "ACTIVE"
		promoted, err := svc.UpdateAutomation(ctx, draft.ID, AutomationUpsertRequest{Status: &active})
		if err != nil || promoted.Source != "sqlite" || promoted.NextRunAt <= 0 {
			t.Fatalf("activation: %+v err=%v", promoted, err)
		}
		all, err := svc.ListAutomations(ctx)
		if err != nil || len(all.Automations) != 2 {
			t.Fatalf("post activation: %+v err=%v", all, err)
		}
		i := automationIndex(all.Automations, draft.ID)
		if i < 0 || len(all.Automations[i].Runs) != 1 || all.Automations[i].Runs[0].ThreadID != "draft-run" {
			t.Fatal("draft history lost")
		}
		if err := svc.DeleteAutomation(ctx, draft.ID); err != nil {
			t.Fatal(err)
		}
		all, err = svc.ListAutomations(ctx)
		if err != nil || len(all.Automations) != 1 || all.Automations[0].ID != native.ID {
			t.Fatalf("post delete: %+v err=%v", all, err)
		}
		if _, err := runSQLiteQuery(ctx, dbPath, "DROP TABLE automations;", false); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ListAutomations(ctx); err == nil {
			t.Fatal("silently hid unreadable native database")
		}
	}
}

func TestCodexPluginsHub_OfflineFallbackAndGuestGuard(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	cfg := `
[plugins."github@openai-bundled"]
enabled = true

[mcp_servers.docs]
url = "https://mcp.example.com/sse"
enabled = true
`
	if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	skDir := filepath.Join(codexHome, "skills", "code-audit")
	if err := os.MkdirAll(skDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skDir, "SKILL.md"), []byte("---\nname: code-audit\ndescription: Audit repository\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := NewService(ServiceConfig{CodexHome: codexHome, HomeDir: codexHome})
	svc.enabled = true
	h := NewHandler(svc)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/codex/plugins", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/plugins status=%d body=%s", rec.Code, rec.Body.String())
	}
	var hubResp CodexPluginsHubResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &hubResp); err != nil {
		t.Fatalf("decode plugins hub: %v", err)
	}
	if len(hubResp.Plugins) != 1 || hubResp.Plugins[0].ID != "github@openai-bundled" || !hubResp.Plugins[0].Enabled {
		t.Fatalf("unexpected plugins fallback: %+v", hubResp.Plugins)
	}
	if len(hubResp.Skills) != 1 || hubResp.Skills[0].Name != "code-audit" {
		t.Fatalf("unexpected skills fallback: %+v", hubResp.Skills)
	}
	if len(hubResp.MCPServers) != 1 || hubResp.MCPServers[0].Name != "docs" {
		t.Fatalf("unexpected mcp fallback: %+v", hubResp.MCPServers)
	}

	// Owner can toggle installed plugin offline via config.toml
	togRec := httptest.NewRecorder()
	h.ServeHTTP(togRec, httptest.NewRequest(http.MethodPost, "/gateway/codex/plugins/toggle", strings.NewReader(`{"kind":"plugin","id":"github@openai-bundled","enabled":false}`)))
	if togRec.Code != http.StatusOK {
		t.Fatalf("toggle plugin failed: code=%d body=%s", togRec.Code, togRec.Body.String())
	}

	// Guest LAN cannot install/uninstall/toggle
	for _, ep := range []string{"/gateway/codex/plugins/install", "/gateway/codex/plugins/uninstall", "/gateway/codex/plugins/toggle", "/gateway/codex/plugins/mcp-reload"} {
		gReq := httptest.NewRequest(http.MethodPost, ep, strings.NewReader(`{}`))
		gReq = gReq.WithContext(context.WithValue(gReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-guest-2"}))
		gRec := httptest.NewRecorder()
		h.ServeHTTP(gRec, gReq)
		if gRec.Code != http.StatusForbidden {
			t.Fatalf("guest POST %s must return 403, got %d", ep, gRec.Code)
		}
	}
}
