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
)

func TestReadNativeProjectsSnapshot_GlobalStateJSONAndOverlay(t *testing.T) {
	tmp := t.TempDir()
	projA := filepath.Join(tmp, "proj-a")
	projB := filepath.Join(tmp, "proj-skills")
	if err := os.MkdirAll(projA, 0o755); err != nil {
		t.Fatalf("mkdir projA: %v", err)
	}
	if err := os.MkdirAll(projB, 0o755); err != nil {
		t.Fatalf("mkdir projB: %v", err)
	}
	missingProj := filepath.Join(tmp, "demo-missing")

	payload := map[string]interface{}{
		"local-projects": map[string]interface{}{
			"p-b": map[string]interface{}{
				"id":        "p-b",
				"name":      "安装插件",
				"rootPaths": []string{projB},
				"createdAt": 1700000001000,
				"updatedAt": 1700000002000,
			},
			"p-a": map[string]interface{}{
				"id":        "p-a",
				"name":      "AnGe-Gravity",
				"rootPaths": []string{projA},
				"createdAt": 1700000003000,
				"updatedAt": 1700000004000,
			},
			"p-missing": map[string]interface{}{
				"id":        "p-missing",
				"name":      "demo_missing",
				"rootPaths": []string{missingProj},
			},
		},
		"project-order": []string{"p-a", "p-missing", "p-b"},
		"thread-project-assignments": map[string]interface{}{
			"thr-assigned": map[string]interface{}{
				"projectKind": "local",
				"projectId":   "p-b",
			},
		},
		"projectless-thread-ids": []string{"thr-projectless"},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".codex-global-state.json"), raw, 0o644); err != nil {
		t.Fatalf("write global state json: %v", err)
	}

	snap := ReadNativeProjectsSnapshot(context.Background(), tmp)
	if snap == nil || !snap.HasNativeProjects {
		t.Fatalf("expected HasNativeProjects=true, got %+v", snap)
	}
	if len(snap.Projects) != 3 {
		t.Fatalf("expected 3 native projects, got %d", len(snap.Projects))
	}
	if snap.Projects[0].Name != "AnGe-Gravity" || !snap.Projects[0].Exists {
		t.Fatalf("unexpected project[0]: %+v", snap.Projects[0])
	}
	if snap.Projects[1].Name != "demo_missing" || snap.Projects[1].Exists {
		t.Fatalf("unexpected missing project[1]: %+v", snap.Projects[1])
	}
	if snap.Projects[2].Name != "安装插件" || snap.Projects[2].Path != projB {
		t.Fatalf("unexpected project[2]: %+v", snap.Projects[2])
	}

	threads := []ThreadDetail{
		{ID: "thr-root", Cwd: projA},
		{ID: "cx_thr-assigned", Cwd: filepath.Join(tmp, "docs", "random-sub")},
		{ID: "cx_thr-projectless", Cwd: projA},
		{ID: "thr-stray", Cwd: filepath.Join(tmp, "open-box-ea37")},
	}
	ApplyNativeProjectOverlay(threads, snap)

	if threads[0].ProjectID != "p-a" || threads[0].ProjectName != "AnGe-Gravity" || threads[0].Projectless {
		t.Fatalf("expected thr-root mapped to AnGe-Gravity, got %+v", threads[0])
	}
	if threads[1].ProjectID != "p-b" || threads[1].ProjectName != "安装插件" || threads[1].ProjectPath != projB || threads[1].Projectless {
		t.Fatalf("expected thr-assigned mapped to 安装插件, got %+v", threads[1])
	}
	if !threads[2].Projectless || threads[2].ProjectID != "" || threads[2].ProjectPath != "" {
		t.Fatalf("expected thr-projectless marked projectless even with projA cwd, got %+v", threads[2])
	}
	if !threads[3].Projectless || threads[3].ProjectID != "" || threads[3].ProjectPath != "" {
		t.Fatalf("expected stray temp cwd marked projectless, got %+v", threads[3])
	}
}

func TestReadNativeProjectsSnapshot_GlobalStateSQLiteAndHandler(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 cli not installed")
	}
	tmp := t.TempDir()
	projDir := filepath.Join(tmp, "work-app")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir projDir: %v", err)
	}
	dbPath := filepath.Join(tmp, ".codex-global-state.sqlite")
	lpJSON, _ := json.Marshal(map[string]interface{}{
		"p-1": map[string]interface{}{
			"id":        "p-1",
			"name":      "WorkApp",
			"rootPaths": []string{projDir},
			"createdAt": 1700000010000,
			"updatedAt": 1700000020000,
		},
	})
	orderJSON, _ := json.Marshal([]string{"p-1"})
	sqlScript := `
CREATE TABLE settings (scope TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL, PRIMARY KEY (scope, key));
INSERT INTO settings (scope, key, value) VALUES ('global', 'local-projects', '` + string(lpJSON) + `');
INSERT INTO settings (scope, key, value) VALUES ('global', 'project-order', '` + string(orderJSON) + `');
`
	cmd := exec.Command("sqlite3", dbPath)
	cmd.Stdin = strings.NewReader(sqlScript)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 init failed: %v (%s)", err, string(out))
	}

	svc := NewService(ServiceConfig{CodexHome: tmp})
	svc.enabled = true
	h := NewHandler(svc)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/codex/projects", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/codex/projects expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got NativeProjectsSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !got.HasNativeProjects || len(got.Projects) != 1 || got.Projects[0].Name != "WorkApp" || got.Projects[0].Path != projDir {
		t.Fatalf("unexpected handler response: %+v", got)
	}
}

func TestNativeProjectsCRUD_CreateUpdateDelete(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 cli not installed")
	}
	tmp := t.TempDir()
	dirA := filepath.Join(tmp, "alpha")
	dirB := filepath.Join(tmp, "beta")
	if err := os.MkdirAll(dirA, 0o755); err != nil {
		t.Fatalf("mkdir dirA: %v", err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatalf("mkdir dirB: %v", err)
	}
	dbPath := filepath.Join(tmp, ".codex-global-state.sqlite")
	initSQL := `CREATE TABLE settings (scope TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL, PRIMARY KEY (scope, key));`
	cmd := exec.Command("sqlite3", dbPath)
	cmd.Stdin = strings.NewReader(initSQL)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("init sqlite: %v (%s)", err, string(out))
	}

	svc := NewService(ServiceConfig{CodexHome: tmp})
	svc.enabled = true
	h := NewHandler(svc)

	// 1. Create
	createPayload, _ := json.Marshal(map[string]any{"name": "AlphaProj", "path": dirA})
	createRec := httptest.NewRecorder()
	createReq := httptest.NewRequest(http.MethodPost, "/gateway/codex/projects/create", strings.NewReader(string(createPayload)))
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create expected 200, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createRes NativeProjectMutationResult
	if err := json.Unmarshal(createRec.Body.Bytes(), &createRes); err != nil || !createRes.OK || createRes.Project == nil {
		t.Fatalf("decode create res: %v %+v", err, createRes)
	}
	pid := createRes.Project.ID
	if createRes.Project.Name != "AlphaProj" || len(createRes.Project.RootPaths) != 1 || createRes.Project.RootPaths[0] != dirA {
		t.Fatalf("unexpected created project: %+v", createRes.Project)
	}

	// 2. Update: rename + add second source folder dirB
	updateBody, _ := json.Marshal(map[string]any{
		"id":        pid,
		"name":      "AlphaRenamed",
		"rootPaths": []string{dirA, dirB},
	})
	updateRec := httptest.NewRecorder()
	updateReq := httptest.NewRequest(http.MethodPost, "/gateway/codex/projects/update", strings.NewReader(string(updateBody)))
	h.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update expected 200, got %d: %s", updateRec.Code, updateRec.Body.String())
	}
	var updateRes NativeProjectMutationResult
	if err := json.Unmarshal(updateRec.Body.Bytes(), &updateRes); err != nil || !updateRes.OK || updateRes.Project == nil {
		t.Fatalf("decode update res: %v %+v", err, updateRes)
	}
	if updateRes.Project.Name != "AlphaRenamed" || len(updateRes.Project.RootPaths) != 2 || updateRes.Project.RootPaths[1] != dirB {
		t.Fatalf("unexpected updated project: %+v", updateRes.Project)
	}

	// 3. Delete (removes config only, never deletes disk folders)
	delBody, _ := json.Marshal(map[string]any{"id": pid})
	delRec := httptest.NewRecorder()
	delReq := httptest.NewRequest(http.MethodPost, "/gateway/codex/projects/delete", strings.NewReader(string(delBody)))
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete expected 200, got %d: %s", delRec.Code, delRec.Body.String())
	}
	if _, err := os.Stat(dirA); err != nil {
		t.Fatalf("delete project must NOT remove disk dirA: %v", err)
	}
	snap := ReadNativeProjectsSnapshot(context.Background(), tmp)
	if len(snap.Projects) != 0 {
		t.Fatalf("expected 0 native projects after delete, got %+v", snap.Projects)
	}
}

func TestNativeProjectRejectsUnreadableState(t *testing.T) {
	for _, invalid := range []string{"", "{", "null", `{"local-projects":null}`, `{"local-projects":[]}`, `{"project-order":"bad"}`, `{"thread-project-assignments":[]}`} {
		t.Run(invalid, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".codex-global-state.json")
			if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateNativeProject(t.Context(), dir, "new", []string{dir}); err == nil {
				t.Errorf("accepted invalid state %q", invalid)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != invalid {
				t.Fatalf("existing state overwritten, err=%v", err)
			}
		})
	}
}

func forProjectStores(t *testing.T, fn func(*testing.T, string, func(string, string), func(string) string)) {
	t.Helper()
	for _, kind := range []string{"JSON", "SQLite"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			if kind == "SQLite" {
				if _, err := exec.LookPath("sqlite3"); err != nil {
					t.Skip("sqlite3 cli not installed")
				}
				path := filepath.Join(dir, ".codex-global-state.sqlite")
				query := func(sql string) string {
					t.Helper()
					raw, err := runSQLiteQuery(t.Context(), path, sql, false)
					if err != nil {
						t.Fatal(err)
					}
					return strings.TrimSpace(string(raw))
				}
				query("CREATE TABLE settings(scope TEXT, key TEXT, value TEXT, native INTEGER DEFAULT 0, PRIMARY KEY(scope,key));")
				fn(t, dir, func(key, val string) {
					query("INSERT OR REPLACE INTO settings VALUES('global'," + sqlQuote(key) + "," + sqlQuote(val) + ", 42);")
				}, func(key string) string {
					return query("SELECT value FROM settings WHERE scope='global' AND key=" + sqlQuote(key))
				})
				return
			}
			path := filepath.Join(dir, ".codex-global-state.json")
			load := func() map[string]json.RawMessage {
				t.Helper()
				b, err := os.ReadFile(path)
				obj := map[string]json.RawMessage{}
				if err == nil && json.Unmarshal(b, &obj) != nil || err != nil && !os.IsNotExist(err) {
					t.Fatalf("read global state: %s, %v", b, err)
				}
				return obj
			}
			fn(t, dir, func(key, val string) {
				obj := load()
				obj[key] = json.RawMessage(val)
				raw, err := json.Marshal(obj)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}, func(key string) string { return string(load()[key]) })
		})
	}
}

func TestNativeProjectsPreserveDesktopMetadata(t *testing.T) {
	forProjectStores(t, func(t *testing.T, dir string, put func(string, string), get func(string) string) {
		root, _ := json.Marshal(dir)
		put("local-projects", `{"p":{"id":"p","name":"old","rootPaths":[`+string(root)+`],"custom":{"field":123},"createdAtMs":42,"updatedAtMs":123},"other":{"id":"other","color":"red","rootPaths":["abc"]}}`)
		put("thread-project-assignments", `{"keep":{"projectId":"p","extra":"data"},"drop":{"projectId":"other"}}`)
		put("another-setting", "true")
		got, err := UpdateNativeProject(t.Context(), dir, "p", "", "renamed", nil)
		if err != nil || got.Project == nil || got.Project.Name != "renamed" || got.Project.UpdatedAtMs <= 123 {
			t.Fatalf("bad update %v, %v", got, err)
		}
		if raw := get("local-projects"); !strings.Contains(raw, `"custom"`) || !strings.Contains(raw, `"color"`) || !strings.Contains(raw, `"createdAtMs"`) {
			t.Fatalf("lost native project fields: %s", raw)
		}
		if _, err := DeleteNativeProject(t.Context(), dir, "other", ""); err != nil {
			t.Fatal(err)
		}
		if raw := get("thread-project-assignments"); strings.Contains(raw, `"drop"`) || !strings.Contains(raw, `"extra"`) || get("another-setting") != "true" {
			t.Fatalf("lost unrelated assignment or setting: %s", raw)
		}
		if path := filepath.Join(dir, ".codex-global-state.sqlite"); canUseCodexSQLite(path) {
			raw, err := runSQLiteQuery(t.Context(), path, "SELECT native FROM settings WHERE key='local-projects'", false)
			if err != nil || strings.TrimSpace(string(raw)) != "42" {
				t.Fatalf("lost SQLite columns %s, %v", raw, err)
			}
		}
	})
}

func TestNativeProjectsRejectStaleWrite(t *testing.T) {
	forProjectStores(t, func(t *testing.T, dir string, put func(string, string), get func(string) string) {
		put("local-projects", `{}`)
		st, err := loadGlobalStateStoreForWrite(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		put("project-order", `["desktop"]`)
		st.order = []string{"stale"}
		if err := saveGlobalStateStore(t.Context(), st, false); err == nil || !strings.Contains(get("project-order"), "desktop") {
			t.Fatalf("concurrent edit lost, err=%v", err)
		}
		put("local-projects", `null`)
		if _, err := loadGlobalStateStoreForWrite(t.Context(), dir); err == nil {
			t.Error("null project map accepted")
		}
	})
}

func TestNativeProjectStaleIDAndEmptyStore(t *testing.T) {
	forProjectStores(t, func(t *testing.T, dir string, put func(string, string), get func(string) string) {
		root, _ := json.Marshal(dir)
		put("local-projects", `{"p":{"id":"p","name":"old","rootPaths":[`+string(root)+`]}}`)
		if _, err := UpdateNativeProject(t.Context(), dir, "stale", dir, "unexpected", []string{dir}); err == nil {
			t.Error("stale ID should not replace a newer project at the same path")
		}
		if _, err := DeleteNativeProject(t.Context(), dir, "stale", dir); err == nil {
			t.Fatal("deleted unrelated replacement project")
		}
		if canUseCodexSQLite(filepath.Join(dir, ".codex-global-state.sqlite")) {
			if err := os.WriteFile(filepath.Join(dir, ".codex-global-state.json"), []byte(`{"local-projects":{"deleted":{"rootPaths":["abc"]}}}`), 0600); err != nil {
				t.Fatal(err)
			}
		}
		res, err := DeleteNativeProject(t.Context(), dir, "p", dir)
		if err != nil || !res.Snapshot.HasNativeProjects || len(res.Snapshot.Projects) != 0 {
			t.Fatalf("empty native library should not revive old projects: %+v, %v", res, err)
		}
	})
}

func TestNativeProjectsCancelledLookupDoesNotPoisonCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".codex-global-state.json")
	if err := os.WriteFile(path, []byte(`{"local-projects":{"p":{"id":"p","rootPaths":["/one"]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	ReadNativeProjectsSnapshot(ctx, dir)
	nativeProjectsCacheMu.Lock()
	entry := nativeProjectsCache[dir]
	nativeProjectsCacheMu.Unlock()
	if entry != nil {
		t.Fatal("aborted read cached partial data")
	}
}
