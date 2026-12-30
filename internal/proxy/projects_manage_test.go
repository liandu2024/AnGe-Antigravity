package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandleUpdateAndDeleteProject_OfflineAndUpstreamRPC(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini"))
	invalidateGeminiConfigCaches()
	invalidateWorkspaceRootsCache()

	dirA := filepath.Join(tmpHome, "Code", "AppA")
	dirB := filepath.Join(tmpHome, "Code", "AppB")
	if err := os.MkdirAll(dirA, 0o755); err != nil {
		t.Fatalf("mkdir dirA: %v", err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatalf("mkdir dirB: %v", err)
	}

	// 1. Offline mode: create via HandleCreateProject, then update name + rootPaths, then delete
	pOffline := &Proxy{}
	createBody, _ := json.Marshal(map[string]any{"path": dirA, "name": "AppA"})
	createRec := httptest.NewRecorder()
	pOffline.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", bytes.NewReader(createBody)))
	if createRec.Code != http.StatusOK {
		t.Fatalf("offline create expected 200, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		OK      bool        `json:"ok"`
		Project ProjectItem `json:"project"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil || !createResp.OK || createResp.Project.ID == "" {
		t.Fatalf("decode offline create: %v %+v", err, createResp)
	}
	pid := createResp.Project.ID

	updateBody, _ := json.Marshal(map[string]any{
		"id":        pid,
		"name":      "AppA-Edited",
		"rootPaths": []string{dirA, dirB},
	})
	updateRec := httptest.NewRecorder()
	pOffline.ServeHTTP(updateRec, httptest.NewRequest(http.MethodPost, "/gateway/projects/update", bytes.NewReader(updateBody)))
	if updateRec.Code != http.StatusOK {
		t.Fatalf("offline update expected 200, got %d: %s", updateRec.Code, updateRec.Body.String())
	}
	var updateResp struct {
		OK      bool        `json:"ok"`
		Project ProjectItem `json:"project"`
	}
	if err := json.Unmarshal(updateRec.Body.Bytes(), &updateResp); err != nil || !updateResp.OK {
		t.Fatalf("decode offline update: %v %+v", err, updateResp)
	}
	if updateResp.Project.Name != "AppA-Edited" || len(updateResp.Project.RootPaths) != 2 {
		t.Fatalf("unexpected updated project: %+v", updateResp.Project)
	}

	// Verify GET /gateway/projects exposes updated name and both rootPaths
	listRec := httptest.NewRecorder()
	pOffline.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects expected 200, got %d", listRec.Code)
	}
	var listed []ProjectItem
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode projects list: %v", err)
	}
	var found *ProjectItem
	for i := range listed {
		if listed[i].ID == pid {
			found = &listed[i]
			break
		}
	}
	if found == nil || found.Name != "AppA-Edited" || len(found.RootPaths) != 2 {
		t.Fatalf("expected updated project with 2 rootPaths in GET /gateway/projects, got %+v", found)
	}

	// Delete removes config JSON without touching disk folders
	delBody, _ := json.Marshal(map[string]any{"id": pid})
	delRec := httptest.NewRecorder()
	pOffline.ServeHTTP(delRec, httptest.NewRequest(http.MethodPost, "/gateway/projects/delete", bytes.NewReader(delBody)))
	if delRec.Code != http.StatusOK {
		t.Fatalf("offline delete expected 200, got %d: %s", delRec.Code, delRec.Body.String())
	}
	if _, err := os.Stat(dirA); err != nil {
		t.Fatalf("delete project must NOT remove disk dirA: %v", err)
	}

	// 2. Upstream online mode: verifies UpdateProject & DeleteProject RPC payloads
	var rpcMethods []string
	var lastUpdatePayload map[string]any
	var lastDeletePayload map[string]any
	pOnline := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			_, _ = w.Write([]byte(`{"projects":[{"id":"proj-online-1","settings":{"keep":true},"archived":true}]}`))
		case strings.HasSuffix(r.URL.Path, "/ResolveFolder"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"resourceType":"FOLDER_TYPE_NORMAL_FOLDER"}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateProject"):
			rpcMethods = append(rpcMethods, "UpdateProject")
			_ = json.NewDecoder(r.Body).Decode(&lastUpdatePayload)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/DeleteProject"):
			rpcMethods = append(rpcMethods, "DeleteProject")
			_ = json.NewDecoder(r.Body).Decode(&lastDeletePayload)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	})

	upReqBody, _ := json.Marshal(map[string]any{
		"id":        "proj-online-1",
		"name":      "OnlineProj",
		"rootPaths": []string{dirA, dirB},
	})
	upRec := httptest.NewRecorder()
	pOnline.ServeHTTP(upRec, httptest.NewRequest(http.MethodPost, "/gateway/projects/update", bytes.NewReader(upReqBody)))
	if upRec.Code != http.StatusOK {
		t.Fatalf("online update expected 200, got %d: %s", upRec.Code, upRec.Body.String())
	}
	if len(rpcMethods) != 1 || rpcMethods[0] != "UpdateProject" {
		t.Fatalf("expected UpdateProject RPC, got %v", rpcMethods)
	}
	projObj, _ := lastUpdatePayload["project"].(map[string]any)
	if projObj["id"] != "proj-online-1" || projObj["name"] != "OnlineProj" || projObj["archived"] != true || projObj["settings"] == nil {
		t.Fatalf("unexpected UpdateProject payload: %+v", lastUpdatePayload)
	}

	rmRec := httptest.NewRecorder()
	pOnline.ServeHTTP(rmRec, httptest.NewRequest(http.MethodPost, "/gateway/projects/delete", strings.NewReader(`{"id":"proj-online-1"}`)))
	if rmRec.Code != http.StatusOK {
		t.Fatalf("online delete expected 200, got %d: %s", rmRec.Code, rmRec.Body.String())
	}
	if len(rpcMethods) != 2 || rpcMethods[1] != "DeleteProject" || lastDeletePayload["id"] != "proj-online-1" {
		t.Fatalf("unexpected DeleteProject RPC: methods=%v payload=%+v", rpcMethods, lastDeletePayload)
	}
}

func TestOfflineProjectMutationPreservesOriginalConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(home, ".gemini", "antigravity"))
	t.Cleanup(invalidateGeminiConfigCaches)
	t.Cleanup(invalidateWorkspaceRootsCache)
	root := filepath.Join(home, "Code", "keep")
	dir := getGeminiConfigProjectsDirs()[0]
	for _, path := range []string{root, dir} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(dir, "project.json")
	req, _ := json.Marshal(map[string]any{"id": "project", "name": "renamed", "rootPaths": []string{root}})
	post := func(action string) int {
		r := httptest.NewRecorder()
		(&Proxy{}).ServeHTTP(r, httptest.NewRequest(http.MethodPost, "/gateway/projects/"+action, bytes.NewReader(req)))
		return r.Code
	}
	if code := post("update"); code != 404 {
		t.Errorf("stale ID returned %d, want 404", code)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("stale update recreated missing project")
	}
	for _, bad := range []string{"", "null", "{", `{"id":"different"}`, `{"id":"project"}{}`} {
		for _, action := range []string{"update", "delete"} {
			if err := os.WriteFile(target, []byte(bad), 0600); err != nil {
				t.Fatal(err)
			}
			if code := post(action); code < 400 {
				t.Errorf("%s accepted invalid config %q", action, bad)
			}
			if got, err := os.ReadFile(target); err != nil || string(got) != bad {
				t.Errorf("%s changed invalid config %q", action, bad)
			}
		}
	}
	folder, _ := json.Marshal(filePathToURI(root))
	valid := `{"id":"project","name":"old","revision":9007199254740993,"projectResources":{"extended":true,"resources":[{"folderUri":` + string(folder) + `,"folderOption":"retain"},{"externalId":"cloud"}]}}`
	if err := os.WriteFile(target, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0600); err != nil {
		t.Fatal(err)
	}
	if code := post("update"); code != 200 {
		t.Fatalf("rename returned %d", code)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Revision         int64
		ProjectResources struct {
			Extended  bool
			Resources []struct{ FolderOption, ExternalID string }
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	res := doc.ProjectResources
	if doc.Revision != 9007199254740993 || !res.Extended || len(res.Resources) != 2 || res.Resources[0].FolderOption != "retain" || res.Resources[1].ExternalID != "cloud" {
		t.Errorf("rename lost native metadata: %s", raw)
	}
}
