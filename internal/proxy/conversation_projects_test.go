package proxy

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
)

func setupMoveProjectTestEnv(t *testing.T) (string, string, string) {
	t.Helper()
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	t.Setenv("MGY_INCLUDE_WORKSPACE_CACHE", "")
	resetConversationProjectOverridesCache()
	invalidateGeminiConfigCaches()
	t.Cleanup(func() {
		resetConversationProjectOverridesCache()
		invalidateGeminiConfigCaches()
	})

	projADir := filepath.Join(tmpHome, "Code", "ProjAlpha")
	projBDir := filepath.Join(tmpHome, "Code", "ProjBeta")
	if err := os.MkdirAll(projADir, 0755); err != nil {
		t.Fatalf("mkdir ProjAlpha: %v", err)
	}
	if err := os.MkdirAll(projBDir, 0755); err != nil {
		t.Fatalf("mkdir ProjBeta: %v", err)
	}

	cfgDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir config/projects: %v", err)
	}

	writeCfg := func(name, content string) {
		if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(content), 0644); err != nil {
			t.Fatalf("write project cfg %s: %v", name, err)
		}
	}
	writeCfg("proj-alpha.json", `{
		"id": "proj-alpha",
		"name": "ProjAlpha",
		"projectResources": {"resources": [{"folderUri": "file://`+projADir+`"}]}
	}`)
	writeCfg("proj-beta.json", `{
		"id": "proj-beta",
		"name": "ProjBeta",
		"projectResources": {"resources": [{"folderUri": "file://`+projBDir+`"}]}
	}`)
	writeCfg("proj-sidecar.json", `{
		"id": "proj-sidecar-auto",
		"name": "Daily Digest",
		"sidecar": {"sidecarId": "daily-digest"},
		"projectResources": {"resources": [{"folderUri": "file://`+projADir+`"}]}
	}`)

	return tmpHome, "file://" + projADir, "file://" + projBDir
}

func newMoveProjectMockProxy(t *testing.T, handler http.HandlerFunc) (*Proxy, *httptest.Server) {
	t.Helper()
	ts := httptest.NewTLSServer(handler)
	t.Cleanup(ts.Close)

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse TLS server url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	p := &Proxy{
		transport:    transport,
		shortClient:  client,
		mediumClient: client,
		longClient:   client,
		streamClient: client,
		activePort:   port,
		activeToken:  "test-csrf-token",
	}
	return p, ts
}

func TestConversationProjectsStorePersistenceAndAtomicity(t *testing.T) {
	setupMoveProjectTestEnv(t)

	if all := loadConversationProjectOverrides(); len(all) != 0 {
		t.Fatalf("expected empty overrides initially, got %d", len(all))
	}

	if err := saveConversationProjectOverride("conv-111", ConversationProjectOverride{
		ProjectID:     "proj-beta",
		WorkspaceURI:  "file:///tmp/beta",
		WorkspaceName: "ProjBeta",
	}); err != nil {
		t.Fatalf("save override failed: %v", err)
	}

	ov, ok := getConversationProjectOverride("conv-111")
	if !ok || ov.ProjectID != "proj-beta" || ov.WorkspaceURI != "file:///tmp/beta" || ov.WorkspaceName != "ProjBeta" || ov.UpdatedAt == "" {
		t.Fatalf("unexpected cached override: ok=%v ov=%+v", ok, ov)
	}

	// Verify fresh load from disk (bypassing memory cache).
	resetConversationProjectOverridesCache()
	ovDisk, ok := getConversationProjectOverride("conv-111")
	if !ok || ovDisk.ProjectID != "proj-beta" || ovDisk.WorkspaceName != "ProjBeta" {
		t.Fatalf("unexpected on-disk override: ok=%v ov=%+v", ok, ovDisk)
	}

	// Overwrite with explicit outside-of-project sentinel.
	if err := saveConversationProjectOverride("conv-111", ConversationProjectOverride{
		ProjectID: outsideOfProjectID,
	}); err != nil {
		t.Fatalf("overwrite outside-of-project failed: %v", err)
	}
	ovOut, ok := getConversationProjectOverride("conv-111")
	if !ok || ovOut.ProjectID != outsideOfProjectID || ovOut.WorkspaceURI != "" || ovOut.WorkspaceName != "" {
		t.Fatalf("expected outside-of-project override, got ok=%v ov=%+v", ok, ovOut)
	}

	// Verify atomic file exists and no stray temp files remain.
	dir := filepath.Dir(getConversationProjectsFilePath())
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir %s: %v", dir, err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("found leftover temp file: %s", e.Name())
		}
	}

	// Delete cleanup.
	if err := deleteConversationProjectOverride("conv-111"); err != nil {
		t.Fatalf("delete override failed: %v", err)
	}
	if _, exists := getConversationProjectOverride("conv-111"); exists {
		t.Fatalf("expected override removed after delete")
	}
}

func TestHandleMoveConversationProject_ValidationAndUpstreamSync(t *testing.T) {
	_, projAURI, projBURI := setupMoveProjectTestEnv(t)

	var (
		mu              sync.Mutex
		writeSummaryReq []map[string]json.RawMessage
		annReq          []map[string]interface{}
	)

	rawTrajResp := `{
		"trajectorySummaries": {
			"conv-local-1": {
				"summary": "Local Session",
				"stepCount": 3,
				"status": "CASCADE_RUN_STATUS_IDLE",
				"lastModifiedTime": "2026-12-03T05:00:00Z",
				"unknownTopField": {"keepMe": 42},
				"workspaces": [{"workspaceFolderAbsoluteUri": "` + projAURI + `", "branchName": "main"}],
				"trajectoryMetadata": {
					"projectId": "proj-alpha",
					"workspaceUris": ["` + projAURI + `"],
					"initializationStateId": "init-xyz",
					"unknownMetaField": "preserve-me"
				}
			},
			"conv-cloud-1": {
				"summary": "Cloud Session",
				"stepCount": 2,
				"cloud": true,
				"status": "CASCADE_RUN_STATUS_IDLE",
				"lastModifiedTime": "2026-12-03T05:01:00Z",
				"trajectoryMetadata": {
					"projectId": "proj-alpha",
					"workspaceUris": ["` + projAURI + `"]
				}
			}
		}
	}`

	p, _ := newMoveProjectMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(rawTrajResp))
		case strings.HasSuffix(r.URL.Path, "/JetboxWriteSummary"):
			var body map[string]json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			writeSummaryReq = append(writeSummaryReq, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			annReq = append(annReq, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// 1. Method check (GET -> 405).
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/conversations/move-project", nil)
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET, got %d", rr.Code)
	}

	// 2. Untrusted Origin check (-> 403).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"conv-local-1","projectId":"proj-beta"}`))
	req.Host = "127.0.0.1:58900"
	req.Header.Set("Origin", "https://evil.example.com")
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted origin, got %d", rr.Code)
	}

	// 3. Invalid cascadeId (-> 400).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"../escape","projectId":"proj-beta"}`))
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid cascadeId, got %d", rr.Code)
	}

	// 4. Sidecar shadow project rejected (-> 400).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"conv-local-1","projectId":"proj-sidecar-auto"}`))
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for sidecar project, got %d: %s", rr.Code, rr.Body.String())
	}

	// 5. Non-existent project rejected (-> 404).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"conv-local-1","projectId":"proj-nonexistent"}`))
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown project, got %d: %s", rr.Code, rr.Body.String())
	}

	// 6. Move local conversation to ProjBeta -> 200 + JetboxWriteSummary preserving unknown fields.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"conv-local-1","projectId":"proj-beta"}`))
	req.Host = "127.0.0.1:58900"
	req.Header.Set("Origin", "http://127.0.0.1:58900")
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 moving conv-local-1, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp MoveConversationProjectResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if !resp.OK || resp.CascadeID != "conv-local-1" || resp.ProjectID != "proj-beta" || resp.WorkspaceName != "ProjBeta" || !resp.UpstreamSynced {
		t.Fatalf("unexpected move response: %+v", resp)
	}

	mu.Lock()
	if len(writeSummaryReq) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 JetboxWriteSummary call, got %d", len(writeSummaryReq))
	}
	wsCall := writeSummaryReq[0]
	mu.Unlock()

	var sentSummary map[string]interface{}
	if err := json.Unmarshal(wsCall["summary"], &sentSummary); err != nil {
		t.Fatalf("unmarshal sent summary: %v", err)
	}
	// Must preserve unknown fields to avoid detectDroppedMetadataFields.
	if _, ok := sentSummary["unknownTopField"]; !ok {
		t.Fatalf("JetboxWriteSummary dropped unknownTopField: %v", sentSummary)
	}
	// Must NOT leak synthetic gateway-only field workspaceName into upstream protojson.
	if _, leaked := sentSummary["workspaceName"]; leaked {
		t.Fatalf("JetboxWriteSummary leaked non-proto field workspaceName")
	}
	meta, _ := sentSummary["trajectoryMetadata"].(map[string]interface{})
	if meta["projectId"] != "proj-beta" || meta["unknownMetaField"] != "preserve-me" || meta["initializationStateId"] != "init-xyz" {
		t.Fatalf("unexpected patched trajectoryMetadata: %v", meta)
	}
	uris, _ := meta["workspaceUris"].([]interface{})
	if len(uris) != 1 || uris[0] != projBURI {
		t.Fatalf("unexpected patched workspaceUris: %v (want %s)", uris, projBURI)
	}

	// Local session should NOT trigger UpdateConversationAnnotations.
	mu.Lock()
	if len(annReq) != 0 {
		mu.Unlock()
		t.Fatalf("local conversation move should not call UpdateConversationAnnotations, got %d", len(annReq))
	}
	mu.Unlock()

	// 7. Move cloud conversation -> must call BOTH JetboxWriteSummary AND UpdateConversationAnnotations.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"conv-cloud-1","workspaceUri":"`+projBURI+`"}`))
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 moving conv-cloud-1 by workspaceUri, got %d: %s", rr.Code, rr.Body.String())
	}
	mu.Lock()
	if len(writeSummaryReq) != 2 || len(annReq) != 1 {
		mu.Unlock()
		t.Fatalf("expected 2 JetboxWriteSummary + 1 UpdateConversationAnnotations for cloud move, got %d and %d", len(writeSummaryReq), len(annReq))
	}
	mu.Unlock()

	// 8. Move out to outside-of-project.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/conversations/move-project",
		strings.NewReader(`{"cascadeId":"conv-local-1","projectId":"outside-of-project"}`))
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 moving outside-of-project, got %d: %s", rr.Code, rr.Body.String())
	}
	mu.Lock()
	lastCall := writeSummaryReq[len(writeSummaryReq)-1]
	mu.Unlock()
	var outSummary map[string]interface{}
	_ = json.Unmarshal(lastCall["summary"], &outSummary)
	outMeta, _ := outSummary["trajectoryMetadata"].(map[string]interface{})
	if outMeta["projectId"] != outsideOfProjectID {
		t.Fatalf("expected outside-of-project in JetboxWriteSummary, got %v", outMeta["projectId"])
	}
	if _, hasWS := outSummary["workspaces"]; hasWS {
		t.Fatalf("expected workspaces cleared on outside-of-project, got %v", outSummary["workspaces"])
	}
	if _, hasURIs := outMeta["workspaceUris"]; hasURIs {
		t.Fatalf("expected workspaceUris cleared on outside-of-project, got %v", outMeta["workspaceUris"])
	}
}

func TestMoveConversationProject_ReadOverridesAndPreventLazyBackfill(t *testing.T) {
	_, projAURI, projBURI := setupMoveProjectTestEnv(t)

	// Upstream stubbornly reports BOTH conversations still inside ProjAlpha.
	upstreamRaw := `{
		"trajectorySummaries": {
			"conv-moved-b": {
				"summary": "Moved to Beta",
				"stepCount": 4,
				"status": "CASCADE_RUN_STATUS_IDLE",
				"lastModifiedTime": "2026-12-03T05:10:00Z",
				"workspaces": [{"workspaceFolderAbsoluteUri": "` + projAURI + `"}],
				"trajectoryMetadata": {
					"projectId": "proj-alpha",
					"workspaceUris": ["` + projAURI + `"]
				}
			},
			"conv-moved-out": {
				"summary": "Moved Outside",
				"stepCount": 4,
				"status": "CASCADE_RUN_STATUS_IDLE",
				"lastModifiedTime": "2026-12-03T05:11:00Z",
				"workspaces": [{"workspaceFolderAbsoluteUri": "` + projAURI + `"}],
				"trajectoryMetadata": {
					"projectId": "proj-alpha",
					"workspaceUris": ["` + projAURI + `"]
				}
			}
		}
	}`

	p, _ := newMoveProjectMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(upstreamRaw))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	// Persist L1 overrides directly.
	if err := saveConversationProjectOverride("conv-moved-b", ConversationProjectOverride{
		ProjectID:     "proj-beta",
		WorkspaceURI:  projBURI,
		WorkspaceName: "ProjBeta",
	}); err != nil {
		t.Fatalf("save override b: %v", err)
	}
	if err := saveConversationProjectOverride("conv-moved-out", ConversationProjectOverride{
		ProjectID: outsideOfProjectID,
	}); err != nil {
		t.Fatalf("save override out: %v", err)
	}

	// 1. Verify handleGetAllCascadeTrajectories applies overrides and blocks lazyMatchProjectID on outside-of-project.
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", bytes.NewReader([]byte(`{}`)))
	p.handleGetAllCascadeTrajectories(rr, req, p.activePort, p.activeToken)
	if rr.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", rr.Code, rr.Body.String())
	}
	var listResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}

	sb := listResp.TrajectorySummaries["conv-moved-b"]
	metaB, _ := sb["trajectoryMetadata"].(map[string]interface{})
	if metaB["projectId"] != "proj-beta" {
		t.Fatalf("conv-moved-b projectId = %v, want proj-beta", metaB["projectId"])
	}
	if sb["workspaceName"] != "ProjBeta" {
		t.Fatalf("conv-moved-b workspaceName = %v, want ProjBeta", sb["workspaceName"])
	}

	so := listResp.TrajectorySummaries["conv-moved-out"]
	metaO, _ := so["trajectoryMetadata"].(map[string]interface{})
	if metaO["projectId"] != outsideOfProjectID {
		t.Fatalf("conv-moved-out projectId = %v, want %s (must not be lazy-backfilled)", metaO["projectId"], outsideOfProjectID)
	}
	if _, hasName := so["workspaceName"]; hasName {
		t.Fatalf("conv-moved-out should not have workspaceName, got %v", so["workspaceName"])
	}
	if _, hasWS := so["workspaces"]; hasWS {
		t.Fatalf("conv-moved-out should not have workspaces, got %v", so["workspaces"])
	}

	// 2. Verify projects.go:GetProjects reflects overridden sessionCount accurately.
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	counts := make(map[string]int)
	for _, prj := range projects {
		counts[prj.ID] = prj.SessionCount
	}
	if counts["proj-alpha"] != 0 {
		t.Fatalf("proj-alpha sessionCount = %d, want 0 (both conversations moved out)", counts["proj-alpha"])
	}
	if counts["proj-beta"] != 1 {
		t.Fatalf("proj-beta sessionCount = %d, want 1", counts["proj-beta"])
	}

	// 3. Verify local_store.go override helper preserves immutability of input map and applies overrides.
	origLocal := map[string]map[string]interface{}{
		"conv-moved-b": {
			"cascadeId":     "conv-moved-b",
			"workspaceUris": []string{projAURI},
		},
		"conv-moved-out": {
			"cascadeId":     "conv-moved-out",
			"workspaceUris": []string{projAURI},
		},
	}
	overriddenLocal := applyProjectOverridesToLocalSummaries(origLocal)
	if origLocal["conv-moved-b"]["workspaceName"] != nil {
		t.Fatalf("applyProjectOverridesToLocalSummaries mutated original cache map")
	}
	lmB, _ := overriddenLocal["conv-moved-b"]["trajectoryMetadata"].(map[string]interface{})
	if lmB["projectId"] != "proj-beta" || overriddenLocal["conv-moved-b"]["workspaceName"] != "ProjBeta" {
		t.Fatalf("unexpected local override for conv-moved-b: %+v", overriddenLocal["conv-moved-b"])
	}
	lmO, _ := overriddenLocal["conv-moved-out"]["trajectoryMetadata"].(map[string]interface{})
	if lmO["projectId"] != outsideOfProjectID {
		t.Fatalf("unexpected local override for conv-moved-out: %+v", overriddenLocal["conv-moved-out"])
	}
}

func TestReactiveSummaryDriftSelfHealAndAnnotationsForwarding(t *testing.T) {
	_, projAURI, projBURI := setupMoveProjectTestEnv(t)

	prevDebounce := projectHealDebounce
	prevCooldown := projectHealCooldown
	projectHealDebounce = 25 * time.Millisecond
	projectHealCooldown = 50 * time.Millisecond
	t.Cleanup(func() {
		projectHealDebounce = prevDebounce
		projectHealCooldown = prevCooldown
	})

	healedCh := make(chan map[string]json.RawMessage, 4)
	p, _ := newMoveProjectMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/JetboxWriteSummary") {
			var body map[string]json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&body)
			healedCh <- body
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"conv-ann-1":{"summary":"Ann Move","trajectoryMetadata":{"projectId":"proj-alpha","workspaceUris":["` + projAURI + `"]}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	// 1. Drift self-heal via applyReactiveSummaryUpdates:
	if err := saveConversationProjectOverride("conv-drift-1", ConversationProjectOverride{
		ProjectID:     "proj-beta",
		WorkspaceURI:  projBURI,
		WorkspaceName: "ProjBeta",
	}); err != nil {
		t.Fatalf("save override: %v", err)
	}

	driftedDelta := json.RawMessage(`{
		"summary": "After New Message",
		"stepCount": 9,
		"keepExtra": true,
		"workspaces": [{"workspaceFolderAbsoluteUri": "` + projAURI + `"}],
		"trajectoryMetadata": {
			"projectId": "proj-alpha",
			"workspaceUris": ["` + projAURI + `"],
			"customTag": "still-here"
		}
	}`)
	p.applyReactiveSummaryUpdates(p.activePort, p.activeToken, map[string]json.RawMessage{
		"conv-drift-1": driftedDelta,
	}, true)

	// Immediately healed in summariesHub memory snapshot:
	p.summariesHub.mu.Lock()
	hubRaw := p.summariesHub.entries["conv-drift-1"]
	p.summariesHub.mu.Unlock()
	var hubDecoded map[string]interface{}
	_ = json.Unmarshal(hubRaw, &hubDecoded)
	hubMeta, _ := hubDecoded["trajectoryMetadata"].(map[string]interface{})
	if hubMeta["projectId"] != "proj-beta" || hubMeta["customTag"] != "still-here" {
		t.Fatalf("summariesHub entry not patched on drift: %v", hubDecoded)
	}

	// Async debounced JetboxWriteSummary self-heal fired:
	select {
	case req := <-healedCh:
		var cid string
		_ = json.Unmarshal(req["cascadeId"], &cid)
		var sum map[string]interface{}
		_ = json.Unmarshal(req["summary"], &sum)
		meta, _ := sum["trajectoryMetadata"].(map[string]interface{})
		if cid != "conv-drift-1" || meta["projectId"] != "proj-beta" || sum["keepExtra"] != true {
			t.Fatalf("unexpected self-heal JetboxWriteSummary payload: cid=%s sum=%v", cid, sum)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for debounced JetboxWriteSummary self-heal")
	}

	// 2. handleUpdateConversationAnnotations with annotations.projectId routes through MoveConversationProject:
	rr := httptest.NewRecorder()
	annBody := `{"cascadeIds":["conv-ann-1"],"annotations":{"projectId":"proj-beta"},"mergeAnnotations":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(annBody))
	noopRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("pure projectId UpdateConversationAnnotations should not forward to upstream local handler directly")
	})
	p.handleUpdateConversationAnnotations(rr, req, noopRP, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	if rr.Code != http.StatusOK {
		t.Fatalf("UpdateConversationAnnotations(projectId) status=%d body=%s", rr.Code, rr.Body.String())
	}
	ovAnn, ok := getConversationProjectOverride("conv-ann-1")
	if !ok || ovAnn.ProjectID != "proj-beta" {
		t.Fatalf("expected conv-ann-1 persisted to proj-beta, got ok=%v ov=%+v", ok, ovAnn)
	}
	select {
	case req := <-healedCh:
		var cid string
		_ = json.Unmarshal(req["cascadeId"], &cid)
		if cid != "conv-ann-1" {
			t.Fatalf("expected JetboxWriteSummary for conv-ann-1, got %s", cid)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for JetboxWriteSummary from UpdateConversationAnnotations")
	}
}

func TestDesktopMoveProjectMenuInjectionInNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed, skipping desktop move menu DOM simulation")
	}

	// Verify 4-language Move to labels are present in generated script.
	for _, tc := range []struct {
		lang    string
		moveTo  string
		moveOut string
	}{
		{i18n.LangZh, "移动到", "移出项目（所有会话）"},
		{i18n.LangZhHant, "移動到", "移出專案（所有對話）"},
		{i18n.LangEn, "Move to", "Remove from project (All Conversations)"},
		{i18n.LangJa, "移動先", "プロジェクトから移動（すべての会話）"},
	} {
		jsLang := desktopTasksTabJS(tc.lang)
		if !strings.Contains(jsLang, tc.moveTo) || !strings.Contains(jsLang, tc.moveOut) {
			t.Fatalf("lang=%s missing move menu i18n strings (%q / %q)", tc.lang, tc.moveTo, tc.moveOut)
		}
	}

	js := desktopTasksTabJS(i18n.LangZh)

	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName) {
    this.nodeType = nodeType;
    this.tagName = tagName ? tagName.toUpperCase() : "";
    this.parentElement = null;
    this.childNodes = [];
    this.attributes = {};
    this.listeners = {};
    this.disabled = false;
    this.style = {};
    this._nodeValue = "";
    this._rect = { left: 200, right: 380, top: 120, bottom: 148, width: 180, height: 28 };
    this.classList = {
      _set: new Set(),
      add: (...cs) => cs.forEach(c => this.classList._set.add(c)),
      remove: (...cs) => cs.forEach(c => this.classList._set.delete(c)),
      contains: (c) => this.classList._set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (this.classList._set.has(c)) { this.classList._set.delete(c); return false; }
          this.classList._set.add(c); return true;
        }
        if (force) this.classList._set.add(c); else this.classList._set.delete(c);
        return Boolean(force);
      }
    };
  }
  get parentNode() { return this.parentElement; }
  get isConnected() {
    let cur = this;
    while (cur) {
      if (cur === document.documentElement) return true;
      cur = cur.parentElement;
    }
    return false;
  }
  get className() { return Array.from(this.classList._set).join(" "); }
  set className(v) {
    this.classList._set = new Set(String(v || "").split(/\s+/).filter(Boolean));
  }
  get id() { return this.attributes.id || ""; }
  set id(v) { this.attributes.id = String(v); }
  get nodeValue() { return this._nodeValue; }
  set nodeValue(v) { this._nodeValue = String(v); }
  get children() { return this.childNodes.filter(c => c.nodeType === 1); }
  get nextSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.childNodes;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx >= 0 && idx + 1 < ch.length ? ch[idx + 1] : null;
  }
  get previousElementSibling() {
    if (!this.parentElement) return null;
    const ch = this.parentElement.children;
    const idx = ch.indexOf(this);
    return idx > 0 ? ch[idx - 1] : null;
  }
  get textContent() {
    if (this.nodeType === 3) return this._nodeValue;
    return this.childNodes.map(c => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this._nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const tn = new FakeNode(3);
      tn.nodeValue = String(v);
      this.appendChild(tn);
    }
  }
  getBoundingClientRect() { return this._rect; }
  appendChild(child) {
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    child.parentElement = this;
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) {
      this.childNodes.splice(idx, 1);
      child.parentElement = null;
    }
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    if (child.parentElement) {
      const idx = child.parentElement.childNodes.indexOf(child);
      if (idx >= 0) child.parentElement.childNodes.splice(idx, 1);
    }
    const rIdx = this.childNodes.indexOf(ref);
    child.parentElement = this;
    if (rIdx < 0) this.childNodes.push(child);
    else this.childNodes.splice(rIdx, 0, child);
    return child;
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); }
  dispatchEvent(ev) {
    ev.target = ev.target || this;
    ev.preventDefault = ev.preventDefault || (() => {});
    ev.stopPropagation = ev.stopPropagation || (() => { ev._stopped = true; });
    (this.listeners[ev.type] || []).forEach(fn => fn(ev));
    return true;
  }
  click() {
    this.dispatchEvent({ type: "click", target: this });
  }
  contains(target) {
    let cur = target;
    while (cur) { if (cur === this) return true; cur = cur.parentElement; }
    return false;
  }
  matches(sel) {
    return sel.split(",").some(s => {
      s = s.trim();
      if (!s) return false;
      if (s.startsWith("#")) return this.id === s.slice(1);
      if (s.startsWith(".")) return this.classList.contains(s.slice(1));
      const attrPrefix = /^([a-z0-9]*)\[([^=\]]+)\^=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrPrefix) {
        if (attrPrefix[1] && this.tagName !== attrPrefix[1].toUpperCase()) return false;
        const val = this.getAttribute(attrPrefix[2]) || "";
        return val.startsWith(attrPrefix[3] ?? attrPrefix[4]);
      }
      const attrEq = /^([a-z0-9]*)\[([^=\]]+)=(?:'([^']*)'|"([^"]*)")\]$/i.exec(s);
      if (attrEq) {
        if (attrEq[1] && this.tagName !== attrEq[1].toUpperCase()) return false;
        return this.getAttribute(attrEq[2]) === (attrEq[3] ?? attrEq[4]);
      }
      const attrOnly = /^\[([^\]]+)\]$/.exec(s);
      if (attrOnly) return this.getAttribute(attrOnly[1]) !== null;
      const tagAttr = /^([a-z0-9]+)\[([^\]]+)\]$/i.exec(s);
      if (tagAttr) return this.tagName === tagAttr[1].toUpperCase() && this.getAttribute(tagAttr[2]) !== null;
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur) {
      if (cur.nodeType === 1 && cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === 1) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  compareDocumentPosition() { return 4; }
}

const docEl = new FakeNode(1, "html");
const head = new FakeNode(1, "head");
const body = new FakeNode(1, "body");
docEl.appendChild(head);
docEl.appendChild(body);

const sidebar = new FakeNode(1, "div");
sidebar.className = "bg-sidebar";
const convRow = new FakeNode(1, "div");
convRow.setAttribute("data-testid", "conversation-row-sidebar");
convRow.setAttribute("data-cascade-id", "conv-1");
const kebabBtn = new FakeNode(1, "button");
kebabBtn.setAttribute("data-testid", "conversation-kebab");
convRow.appendChild(kebabBtn);
sidebar.appendChild(convRow);
body.appendChild(sidebar);

const docListeners = {};
const winListeners = {};
const observers = [];
const escapeDispatched = [];

global.Node = { DOCUMENT_POSITION_FOLLOWING: 4, DOCUMENT_POSITION_CONTAINS: 8, DOCUMENT_POSITION_CONTAINED_BY: 16 };
global.NodeFilter = { SHOW_TEXT: 4 };
global.KeyboardEvent = function(type, init) { return Object.assign({ type }, init || {}); };
global.MouseEvent = function(type, init) { return Object.assign({ type }, init || {}); };
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; observers.push(this); }
  observe() {}
  trigger(muts) { this.cb(muts); }
};

global.document = {
  readyState: "complete",
  visibilityState: "visible",
  title: "AnGe-Gravity",
  cookie: "",
  documentElement: docEl,
  head,
  body,
  activeElement: body,
  createElement: (tag) => new FakeNode(1, tag),
  createElementNS: (_ns, tag) => new FakeNode(1, tag),
  createTextNode: (t) => { const n = new FakeNode(3); n.nodeValue = t; return n; },
  createTreeWalker: () => ({ nextNode: () => null }),
  getElementById: (id) => docEl.querySelector("#" + id),
  querySelector: (sel) => docEl.querySelector(sel),
  querySelectorAll: (sel) => docEl.querySelectorAll(sel),
  addEventListener: (ev, fn) => { (docListeners[ev] = docListeners[ev] || []).push(fn); },
  dispatchEvent: (ev) => {
    if (ev && ev.type === "keydown" && ev.key === "Escape") escapeDispatched.push(ev);
    (docListeners[ev.type] || []).forEach(fn => fn(ev));
  }
};

global.location = { pathname: "/", protocol: "http:", host: "127.0.0.1:58900", assign: () => {} };
global.history = { pushState: () => {}, replaceState: () => {} };
global.localStorage = { _m: {}, getItem(k) { return this._m[k] ?? null; }, setItem(k, v) { this._m[k] = String(v); } };
global.window = {
  __APP_CONFIG__: { csrfToken: "tok-123" },
  innerWidth: 1280,
  innerHeight: 800,
  location: global.location,
  history: global.history,
  getComputedStyle: () => ({ backgroundColor: "rgb(255, 255, 255)" }),
  addEventListener: (ev, fn) => { (winListeners[ev] = winListeners[ev] || []).push(fn); },
  dispatchEvent: () => {}
};

const moveCalls = [];
let trajFetches = 0;

global.fetch = (url, init) => {
  if (String(url).includes("GetAllCascadeTrajectories")) {
    trajFetches++;
    return Promise.resolve({
      ok: true,
      status: 200,
      json: () => Promise.resolve({
        trajectorySummaries: {
          "conv-1": {
            summary: "Demo Session",
            status: "CASCADE_RUN_STATUS_IDLE",
            workspaceName: "ProjAlpha",
            trajectoryMetadata: { projectId: "proj-alpha", workspaceUris: ["file:///Code/ProjAlpha"] }
          }
        }
      })
    });
  }
  if (String(url).includes("/gateway/projects")) {
    return Promise.resolve({
      ok: true,
      status: 200,
      json: () => Promise.resolve([
        { id: "proj-alpha", name: "ProjAlpha", uri: "file:///Code/ProjAlpha" },
        { id: "proj-beta", name: "ProjBeta", alias: "Beta Custom", uri: "file:///Code/ProjBeta" }
      ])
    });
  }
  if (String(url).includes("/gateway/conversations/move-project")) {
    moveCalls.push({ url, body: JSON.parse(init.body), headers: init.headers });
    return Promise.resolve({
      ok: true,
      status: 200,
      json: () => Promise.resolve({
        ok: true,
        cascadeId: "conv-1",
        projectId: "proj-beta",
        workspaceUri: "file:///Code/ProjBeta",
        workspaceName: "Beta Custom",
        upstreamSynced: true
      })
    });
  }
  return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve({}) });
};
global.window.fetch = global.fetch;

` + js + `

(async () => {
  // Wait for initial trajectories load
  await new Promise(r => setTimeout(r, 30));

  // 1. Simulate clicking kebab on conv-1
  (docListeners.pointerdown || []).forEach(fn => fn({ target: kebabBtn }));

  // 2. Mount native conversation menu overlay
  const menu = document.createElement("div");
  menu.className = "agy-overlay";
  menu.setAttribute("role", "menu");
  const renameItem = document.createElement("div");
  renameItem.setAttribute("data-testid", "conversation-rename-menu-item");
  const splitItem = document.createElement("div");
  splitItem.setAttribute("data-testid", "conversation-split-submenu");
  splitItem.setAttribute("role", "menuitem");
  const sep = document.createElement("div");
  sep.setAttribute("role", "separator");
  const archiveItem = document.createElement("div");
  archiveItem.setAttribute("data-testid", "conversation-archive-menu-item");
  menu.appendChild(renameItem);
  menu.appendChild(splitItem);
  menu.appendChild(sep);
  menu.appendChild(archiveItem);
  body.appendChild(menu);

  // Trigger MutationObserver
  observers.forEach(o => o.trigger([{ type: "childList", target: body }]));
  await new Promise(r => setTimeout(r, 20));

  // Verify trigger inserted right after split-submenu and before separator
  const moveTrig = menu.querySelector('[data-testid="conversation-move-submenu"]');
  assert.ok(moveTrig, "expected conversation-move-submenu injected");
  assert.strictEqual(splitItem.nextElementSibling, moveTrig, "move trigger must immediately follow split-submenu");
  assert.strictEqual(moveTrig.nextElementSibling, sep, "move trigger must sit before archive separator");
  assert.ok(moveTrig.textContent.includes("移动到"), "expected Chinese label 移动到");
  assert.strictEqual(moveTrig.querySelectorAll("svg").length, 2, "expected folder-move SVG + chevron-right SVG");

  // Re-trigger MutationObserver -> must deduplicate (still exactly 1 trigger)
  observers.forEach(o => o.trigger([{ type: "childList", target: body }]));
  await new Promise(r => setTimeout(r, 10));
  assert.strictEqual(menu.querySelectorAll('[data-testid="conversation-move-submenu"]').length, 1, "must not duplicate trigger");

  // Archived restore menu must NOT be injected
  const restoreMenu = document.createElement("div");
  restoreMenu.className = "agy-overlay";
  const r1 = document.createElement("div");
  r1.setAttribute("data-testid", "conversation-rename-menu-item");
  const r2 = document.createElement("div");
  r2.setAttribute("data-testid", "conversation-restore-menu-item");
  restoreMenu.appendChild(r1);
  restoreMenu.appendChild(r2);
  body.appendChild(restoreMenu);
  observers.forEach(o => o.trigger([{ type: "childList", target: body }]));
  await new Promise(r => setTimeout(r, 10));
  assert.strictEqual(restoreMenu.querySelector('[data-testid="conversation-move-submenu"]'), null, "restore menu must not be injected");

  // 3. Hover "移动到 >" to open submenu
  moveTrig.dispatchEvent({ type: "pointerenter", target: moveTrig });
  await new Promise(r => setTimeout(r, 30));

  const sub = document.getElementById("mgy-move-project-submenu");
  assert.ok(sub, "expected submenu mounted on document.body");
  const projOpts = sub.querySelectorAll('[data-testid="conversation-move-project-option"]');
  assert.strictEqual(projOpts.length, 2, "expected 2 project options");
  assert.strictEqual(projOpts[0].disabled, true, "current project ProjAlpha must be disabled");
  assert.strictEqual(projOpts[0].querySelectorAll("svg").length, 2, "current project must have folder icon + check SVG");
  assert.strictEqual(projOpts[1].disabled, false, "target project ProjBeta must be enabled");
  assert.ok(projOpts[1].textContent.includes("Beta Custom"), "should prefer project alias");
  const outOpt = sub.querySelector('[data-testid="conversation-move-outside-option"]');
  assert.ok(outOpt, "in-project conversation must show move-out option");
  assert.ok(outOpt.textContent.includes("移出项目（所有会话）"), "expected Chinese move-out label");

  // Hovering sibling native item closes our submenu immediately
  menu.dispatchEvent({ type: "pointerover", target: splitItem });
  assert.strictEqual(document.getElementById("mgy-move-project-submenu"), null, "hovering sibling must close custom submenu");

  // Re-open by click and select Beta Custom
  moveTrig.click();
  await new Promise(r => setTimeout(r, 20));
  const sub2 = document.getElementById("mgy-move-project-submenu");
  assert.ok(sub2, "click must open submenu");
  const betaBtn = sub2.querySelectorAll('[data-testid="conversation-move-project-option"]')[1];
  const prevTrajFetches = trajFetches;
  betaBtn.click();
  await new Promise(r => setTimeout(r, 40));

  assert.strictEqual(moveCalls.length, 1, "expected 1 POST /gateway/conversations/move-project call");
  assert.strictEqual(moveCalls[0].body.cascadeId, "conv-1");
  assert.strictEqual(moveCalls[0].body.projectId, "proj-beta");
  assert.strictEqual(moveCalls[0].body.workspaceUri, "file:///Code/ProjBeta");
  assert.strictEqual(document.getElementById("mgy-move-project-submenu"), null, "submenu must close immediately on select");
  assert.ok(escapeDispatched.length > 0, "expected Escape dispatched to dismiss native Base UI menu");
  assert.ok(trajFetches > prevTrajFetches, "expected tasks tab trajectories refreshed after move");

  console.log("NODE_MOVE_MENU_OK");
  process.exit(0);
})().catch(err => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Node move menu simulation failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "NODE_MOVE_MENU_OK") {
		t.Fatalf("Node simulation did not print success marker:\n%s", string(out))
	}
}
