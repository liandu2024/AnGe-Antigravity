package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func setupPolicyTestEnv(t *testing.T) (*Proxy, *auth.UsersStore, *auth.SessionStore, *auth.UserRecord, *auth.UserRecord) {
	t.Helper()
	tmpDir := t.TempDir()
	t.Setenv("MGY_DATA_DIR", tmpDir)
	resetUIPrefsCache()
	ResetUIPreferencesCache()

	users, err := auth.NewUsersStore(tmpDir)
	if err != nil {
		t.Fatalf("NewUsersStore: %v", err)
	}
	adminUser, err := users.InitAdmin("AdminPass123!", "AdminPass123!")
	if err != nil {
		t.Fatalf("InitAdmin: %v", err)
	}

	projA := filepath.Join(tmpDir, "workspace", "projA")
	projB := filepath.Join(tmpDir, "workspace", "projB")
	if err := os.MkdirAll(projA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projB, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := users.SetAllowedProjectRoots([]string{filepath.Join(tmpDir, "workspace")}); err != nil {
		t.Fatalf("SetAllowedProjectRoots: %v", err)
	}

	alice, err := users.CreateUser(auth.CreateUserInput{
		Username:    "alice",
		DisplayName: "Alice",
		Password:    "AlicePass123!",
		Permissions: auth.UserPermissions{
			Platforms: auth.PlatformPermissions{
				Antigravity: true,
				ChatGPT:     false,
			},
			ProjectMode:              auth.ProjectModeSelected,
			ProjectKeys:              []string{auth.CanonicalLocalProjectKey(auth.LocalNodeID, projA)},
			CanCreateProject:         true,
			AntigravityMaxPermission: auth.AGPermAuto,
			CodexMaxSandbox:          auth.CodexSandboxWorkspaceWrite,
		},
	})
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}

	sessions, err := auth.NewSessionStore(tmpDir)
	if err != nil {
		t.Fatalf("NewSessionStore: %v", err)
	}

	p := &Proxy{}
	p.SetAuthStores(users, sessions)
	return p, users, sessions, adminUser, alice
}

func withUserContext(r *http.Request, u *auth.UserRecord) *http.Request {
	pr := auth.NewPrincipalFromUser(*u, "sess_"+u.ID)
	return r.WithContext(auth.WithPrincipal(r.Context(), pr))
}

func TestPolicyGateProjectTreeAndCreatePicker(t *testing.T) {
	home := setupCloneTestEnv(t)
	p, users, _, _, member := setupPolicyTestEnv(t)
	project := filepath.Join(home, "project")
	other := filepath.Join(home, "project-extra")
	parent := filepath.Join(home, "new-projects")
	sub := filepath.Join(project, "src")
	child := filepath.Join(parent, "child")
	for _, dir := range []string{sub, other, child} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{project, other} {
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		filepath.Join(project, "other"):    other,
		filepath.Join(project, "other.md"): filepath.Join(other, "README.md"),
		filepath.Join(parent, "external"):  other,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Logf("symlink unavailable on this host: %v", err)
		}
	}
	if _, err := users.SetAllowedProjectRoots(nil); err != nil {
		t.Fatal(err)
	}
	perms := auth.UserPermissions{
		Platforms:   auth.PlatformPermissions{ChatGPT: true},
		ProjectMode: auth.ProjectModeSelected,
		ProjectKeys: []string{auth.CanonicalLocalProjectKey(auth.LocalNodeID, project)},
	}
	update := func() {
		t.Helper()
		if _, _, _, err := users.UpdateUser(member.ID, auth.UpdateUserInput{Permissions: &perms}); err != nil {
			t.Fatal(err)
		}
	}
	update()
	list := func(dir, files string, want int) LocalDirsResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?path="+url.QueryEscape(dir)+"&includeFiles="+files, nil)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, withUserContext(req, member))
		if rec.Code != want {
			t.Fatalf("list %q includeFiles=%s: got %d want %d: %s", dir, files, rec.Code, want, rec.Body.String())
		}
		var res LocalDirsResponse
		if want == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
		}
		return res
	}
	tree := list(project, "1", http.StatusOK)
	if tree.HomePath != "" || tree.DefaultDir != "" || tree.CanGoUp || tree.ParentPath != "" || len(tree.RecommendedDirs) != 0 ||
		len(tree.Entries) != 1 || tree.Entries[0].Path != sub || tree.Files == nil || len(*tree.Files) != 1 || (*tree.Files)[0].Name != "README.md" {
		t.Fatalf("unexpected project tree: %+v", tree)
	}
	if nested := list(sub, "true", http.StatusOK); !nested.CanGoUp || nested.ParentPath != project {
		t.Fatalf("unexpected parent: %+v", nested)
	}
	list("", "1", http.StatusForbidden)
	list(other, "1", http.StatusForbidden)
	list(project, "0", http.StatusForbidden)
	list("", "", http.StatusForbidden)

	perms.CanCreateProject = true
	update()
	list("", "", http.StatusForbidden)
	if _, err := users.SetAllowedProjectRoots([]string{parent}); err != nil {
		t.Fatal(err)
	}
	list(parent, "1", http.StatusForbidden)
	list(project, "1", http.StatusOK)
	list(project, "", http.StatusForbidden)
	picker := list(parent, "", http.StatusOK)
	if picker.CanGoUp || picker.Files != nil || picker.DefaultDir != parent || len(picker.Entries) != 1 || picker.Entries[0].Path != child {
		t.Fatalf("unexpected picker: %+v", picker)
	}
	if nested := list(child, "", http.StatusOK); !nested.CanGoUp || nested.ParentPath != parent {
		t.Fatalf("picker can't return to its root: %+v", nested)
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/gateway/projects"},
		{http.MethodPost, "/gateway/projects/create"},
	} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, withUserContext(httptest.NewRequest(route.method, route.path, nil), member))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("ChatGPT-only account reached Antigravity %s: %d", route.path, rec.Code)
		}
	}
	perms.ProjectMode = auth.ProjectModeNone
	update()
	list(project, "1", http.StatusForbidden)
}

func TestPolicyGateAdminOnlyAndConnectRPC(t *testing.T) {
	p, _, _, _, alice := setupPolicyTestEnv(t)

	// 1. Admin-only routes must return 403 admin_required for regular users.
	adminPaths := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/gateway/permissions"},
		{http.MethodPost, "/gateway/terminal/create"},
		{http.MethodGet, "/gateway/plugins"},
		{http.MethodPost, "/gateway/projects/delete"},
		{http.MethodGet, "/api/v1/cockpit/status"},
	}
	for _, tc := range adminPaths {
		req := withUserContext(httptest.NewRequest(tc.method, tc.path, nil), alice)
		rec := httptest.NewRecorder()
		_, ok := p.enforcePolicyGate(rec, req)
		if ok || rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403 for non-admin, got ok=%v code=%d body=%s", tc.method, tc.path, ok, rec.Code, rec.Body.String())
		}
	}

	// 2. Non-allowlisted ConnectRPC method must return 403 rpc_forbidden.
	reqRPC := withUserContext(httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", bytes.NewBufferString(`{}`)), alice)
	reqRPC.Header.Set("Content-Type", "application/json")
	recRPC := httptest.NewRecorder()
	if _, ok := p.enforcePolicyGate(recRPC, reqRPC); ok || recRPC.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-allowlisted RPC, got ok=%v code=%d", ok, recRPC.Code)
	}

	// 3. Binary protobuf ConnectRPC request must be rejected for non-admins.
	reqBin := withUserContext(httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewBufferString("binary")), alice)
	reqBin.Header.Set("Content-Type", "application/connect+proto")
	recBin := httptest.NewRecorder()
	if _, ok := p.enforcePolicyGate(recBin, reqBin); ok || recBin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for binary proto RPC, got ok=%v code=%d", ok, recBin.Code)
	}

	// 4. Allowlisted JSON ConnectRPC method passes PolicyGate.
	reqOK := withUserContext(httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/ReadProjects", bytes.NewBufferString(`{}`)), alice)
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	if _, ok := p.enforcePolicyGate(recOK, reqOK); !ok {
		t.Fatalf("expected allowlisted JSON RPC to pass, got code=%d body=%s", recOK.Code, recOK.Body.String())
	}
}

func TestPolicyGatePlatformAndProjectFiltering(t *testing.T) {
	p, users, _, _, alice := setupPolicyTestEnv(t)
	tmpDir := os.Getenv("MGY_DATA_DIR")
	projA := filepath.Join(tmpDir, "workspace", "projA")
	projB := filepath.Join(tmpDir, "workspace", "projB")

	// ChatGPT-only user: denied Antigravity routes, allowed shared /gateway/drafts and /gateway/ui-prefs.
	bob, err := users.CreateUser(auth.CreateUserInput{
		Username: "bob",
		Password: "BobPassword123!",
		Permissions: auth.UserPermissions{
			Platforms: auth.PlatformPermissions{
				Antigravity: false,
				ChatGPT:     true,
			},
			ProjectMode: auth.ProjectModeAll,
		},
	})
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	reqAG := withUserContext(httptest.NewRequest(http.MethodGet, "/gateway/projects", nil), bob)
	recAG := httptest.NewRecorder()
	if _, ok := p.enforcePolicyGate(recAG, reqAG); ok || recAG.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for ChatGPT-only user on /gateway/projects, got ok=%v code=%d", ok, recAG.Code)
	}
	reqDraft := withUserContext(httptest.NewRequest(http.MethodGet, "/gateway/drafts", nil), bob)
	recDraft := httptest.NewRecorder()
	if _, ok := p.enforcePolicyGate(recDraft, reqDraft); !ok {
		t.Fatalf("expected ChatGPT-only user allowed on /gateway/drafts, got code=%d", recDraft.Code)
	}

	// Project list and summary filtering for Alice (only projA allowed, no outside-of-project).
	prAlice := auth.NewPrincipalFromUser(*alice, "sess_alice")
	filtered := filterProjectsForPrincipal(prAlice, []ProjectItem{
		{ID: "p1", Name: "A", Path: projA},
		{ID: "p2", Name: "B", Path: projB},
	})
	if len(filtered) != 1 || filtered[0].ID != "p1" {
		t.Fatalf("expected only projA, got %+v", filtered)
	}

	summaries := map[string]map[string]interface{}{
		"cid_a": {
			"trajectoryMetadata": map[string]interface{}{
				"projectId":     "p1",
				"workspaceUris": []interface{}{filePathToURI(projA)},
			},
		},
		"cid_b": {
			"trajectoryMetadata": map[string]interface{}{
				"projectId":     "p2",
				"workspaceUris": []interface{}{filePathToURI(projB)},
			},
		},
		"cid_unassigned": {
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "outside-of-project",
			},
		},
	}
	filterRawSummariesForPrincipal(prAlice, summaries)
	if len(summaries) != 1 || summaries["cid_a"] == nil {
		t.Fatalf("expected only cid_a visible to Alice, got keys=%v", summaries)
	}
}

func TestPolicyGateAntigravityCeilingAndNoDowngrade(t *testing.T) {
	p, _, _, _, alice := setupPolicyTestEnv(t)
	prAlice := auth.NewPrincipalFromUser(*alice, "sess_alice")

	// Simulate an admin's live turbo cascade.
	cidTurbo := "11111111-1111-1111-1111-111111111111"
	ObserveUpstreamCascadePermissionPreset(cidTurbo, "AGENT_PERMISSION_PRESET_TURBO")
	defer ObserveUpstreamCascadePermissionPreset(cidTurbo, "")

	// Non-admin with auto ceiling must be blocked from sending to admin's turbo cascade (no silent downgrade).
	code, msg := p.ensureCascadeCeilingForPrincipal(context.Background(), prAlice, cidTurbo)
	if code != http.StatusForbidden || msg == "" {
		t.Fatalf("expected 403 blocking non-admin on turbo cascade, got code=%d msg=%q", code, msg)
	}
	// Verify admin's turbo preset was NOT mutated/downgraded.
	if cur := p.resolveCascadeOverrideMode(context.Background(), cidTurbo); cur != "turbo" {
		t.Fatalf("expected admin turbo cascade untouched, got %q", cur)
	}
}

func TestPolicyGatePerUserUIPrefsIsolation(t *testing.T) {
	p, _, _, adminUser, alice := setupPolicyTestEnv(t)

	// Admin updates corner radius to 12.
	reqAdmin := withUserContext(httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"globalCornerRadius":12}`)), adminUser)
	recAdmin := httptest.NewRecorder()
	p.HandleUIPrefs(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("admin PUT ui-prefs failed: %d %s", recAdmin.Code, recAdmin.Body.String())
	}

	// Alice updates her own corner radius to 24.
	reqAlice := withUserContext(httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"globalCornerRadius":24}`)), alice)
	recAlice := httptest.NewRecorder()
	p.HandleUIPrefs(recAlice, reqAlice)
	if recAlice.Code != http.StatusOK {
		t.Fatalf("alice PUT ui-prefs failed: %d %s", recAlice.Code, recAlice.Body.String())
	}

	// Admin still reads 12; Alice reads 24.
	getAdminRec := httptest.NewRecorder()
	p.HandleUIPrefs(getAdminRec, withUserContext(httptest.NewRequest(http.MethodGet, "/gateway/ui-prefs", nil), adminUser))
	var adminPrefs UIPrefs
	if err := json.Unmarshal(getAdminRec.Body.Bytes(), &adminPrefs); err != nil || adminPrefs.GlobalCornerRadius != 12 {
		t.Fatalf("expected admin radius 12, got %+v err=%v", adminPrefs, err)
	}

	getAliceRec := httptest.NewRecorder()
	p.HandleUIPrefs(getAliceRec, withUserContext(httptest.NewRequest(http.MethodGet, "/gateway/ui-prefs", nil), alice))
	var alicePrefs UIPrefs
	if err := json.Unmarshal(getAliceRec.Body.Bytes(), &alicePrefs); err != nil || alicePrefs.GlobalCornerRadius != 24 {
		t.Fatalf("expected alice radius 24, got %+v err=%v", alicePrefs, err)
	}
}

func TestPolicyGateConnectWebSocketProjectAndSummaryRBAC(t *testing.T) {
	p, _, _, _, alice := setupPolicyTestEnv(t)
	tmpDir := os.Getenv("MGY_DATA_DIR")
	projA := filepath.Join(tmpDir, "workspace", "projA")
	projB := filepath.Join(tmpDir, "workspace", "projB")

	idA := "11111111-aaaa-4aaa-8aaa-111111111111"
	idB := "22222222-bbbb-4bbb-8bbb-222222222222"
	idSidecar := "33333333-cccc-4ccc-8ccc-333333333333"

	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mockLS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/exa.language_server_pb.LanguageServerService/ReadProjects":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"projects": []map[string]any{
					{
						"id":   idA,
						"name": "ProjA",
						"projectResources": map[string]any{
							"resources": []map[string]any{{"folderUri": filePathToURI(projA)}},
						},
					},
					{
						"id":   idB,
						"name": "ProjB",
						"projectResources": map[string]any{
							"resources": []map[string]any{{"gitFolder": map[string]any{"folderUri": filePathToURI(projB)}}},
						},
					},
					{
						"id":      idSidecar,
						"name":    "AutomationShadow",
						"sidecar": map[string]any{"sidecarId": "daily-job"},
						"projectResources": map[string]any{
							"resources": []map[string]any{{"folderUri": filePathToURI(projA)}},
						},
					},
				},
			})
			return

		case r.URL.Path == "/connect-websocket":
			conn, err := wsUp.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				_, msg, err := conn.ReadMessage()
				if err != nil {
					return
				}
				var env wsClientEnvelope
				if json.Unmarshal(msg, &env) != nil || env.Type != "start" {
					continue
				}
				method := extractRPCMethodName(env.Procedure)
				sendData := func(payload any) {
					raw, _ := json.Marshal(map[string]any{
						"streamId": env.StreamID,
						"type":     "data",
						"payload":  payload,
					})
					_ = conn.WriteMessage(websocket.TextMessage, raw)
				}
				sendEnd := func() {
					raw, _ := json.Marshal(map[string]any{
						"streamId":   env.StreamID,
						"type":       "end",
						"statusCode": 200,
					})
					_ = conn.WriteMessage(websocket.TextMessage, raw)
				}
				switch method {
				case "ListProjects":
					sendData(map[string]any{"projectIds": []string{idA, idB, idSidecar}})
					sendEnd()
				case "ReadProjects":
					sendData(map[string]any{
						"projects": []map[string]any{
							{
								"id":   idA,
								"name": "ProjA",
								"projectResources": map[string]any{
									"resources": []map[string]any{{"folderUri": filePathToURI(projA)}},
								},
							},
							{
								"id":   idB,
								"name": "ProjB",
								"projectResources": map[string]any{
									"resources": []map[string]any{{"gitFolder": map[string]any{"folderUri": filePathToURI(projB)}}},
								},
							},
							{
								"id":      idSidecar,
								"name":    "AutomationShadow",
								"sidecar": map[string]any{"sidecarId": "daily-job"},
								"projectResources": map[string]any{
									"resources": []map[string]any{{"folderUri": filePathToURI(projA)}},
								},
							},
						},
					})
					sendEnd()
				case "ProjectUpdatesStream":
					sendData(map[string]any{"projectList": map[string]any{"projectIds": []string{idA, idB, idSidecar}}})
					sendData(map[string]any{"projectUpdatedId": idB})
					sendData(map[string]any{"projectUpdatedId": idA})
					sendEnd()
				case "JetboxSubscribeToSummaries":
					sendData(map[string]any{
						"updates": map[string]any{
							"cid-a-uri": map[string]any{
								"trajectoryMetadata": map[string]any{
									"projectId":     idA,
									"workspaceUris": []string{filePathToURI(projA)},
								},
							},
							"cid-a-pid-only": map[string]any{
								"trajectoryMetadata": map[string]any{
									"projectId": idA,
								},
							},
							"cid-b": map[string]any{
								"trajectoryMetadata": map[string]any{
									"projectId":     idB,
									"workspaceUris": []string{filePathToURI(projB)},
								},
							},
							"cid-outside": map[string]any{
								"trajectoryMetadata": map[string]any{
									"projectId": "outside-of-project",
								},
							},
							"cid-sidecar": map[string]any{
								"trajectoryMetadata": map[string]any{
									"projectId": idSidecar,
								},
							},
						},
					})
					sendEnd()
				case "FetchAdminControls":
					sendData(map[string]any{
						"agentControls": map[string]any{
							"maxPermissionPreset": "AGENT_PERMISSION_PRESET_TURBO",
						},
					})
					sendEnd()
				case "ReadDir":
					sendData(map[string]any{"entries": []string{"README.md"}})
					sendEnd()
				default:
					sendData(map[string]any{"ok": true})
					sendEnd()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLS.Close()

	u, _ := url.Parse(mockLS.URL)
	lsPort, _ := strconv.Atoi(u.Port())

	fullProxy := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:       1,
		Port:      lsPort,
		Scheme:    "http",
		CSRFToken: "test-csrf",
		IsHealthy: true,
	}})
	fullProxy.SetAuthStores(p.usersStore, p.sessionStore)

	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fullProxy.ServeHTTP(w, withUserContext(r, alice))
	}))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/connect-websocket"
	cli, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial /connect-websocket: %v", err)
	}
	defer cli.Close()

	callWS := func(streamID, method string, payload any, isStream bool) (dataFrames []json.RawMessage, endFrame wsServerEnvelope) {
		t.Helper()
		rawPay, _ := json.Marshal(payload)
		startMsg, _ := json.Marshal(map[string]any{
			"streamId":  streamID,
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/" + method,
			"stream":    isStream,
			"payload":   json.RawMessage(rawPay),
		})
		if err := cli.WriteMessage(websocket.TextMessage, startMsg); err != nil {
			t.Fatalf("write %s: %v", method, err)
		}
		for {
			_, raw, err := cli.ReadMessage()
			if err != nil {
				t.Fatalf("read %s: %v", method, err)
			}
			var env wsServerEnvelope
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Fatalf("unmarshal %s frame: %v", method, err)
			}
			if env.StreamID != streamID {
				continue
			}
			if env.Type == "data" {
				dataFrames = append(dataFrames, env.Payload)
			} else if env.Type == "end" {
				endFrame = env
				return
			}
		}
	}

	// 1. ListProjects must return ONLY projA (warming unknown IDs via ReadProjects).
	frames, end := callWS("s1", "ListProjects", map[string]any{}, false)
	if end.StatusCode != 200 || len(frames) != 1 {
		t.Fatalf("ListProjects unexpected end=%+v frames=%d", end, len(frames))
	}
	var lpResp struct {
		ProjectIDs []string `json:"projectIds"`
	}
	_ = json.Unmarshal(frames[0], &lpResp)
	if len(lpResp.ProjectIDs) != 1 || lpResp.ProjectIDs[0] != idA {
		t.Fatalf("ListProjects leaked projects: got %v want [%s]", lpResp.ProjectIDs, idA)
	}

	// 2. ReadProjects must keep ONLY projA and place projB + sidecar into notFoundIds.
	frames, end = callWS("s2", "ReadProjects", map[string]any{"ids": []string{idA, idB, idSidecar}}, false)
	if end.StatusCode != 200 || len(frames) != 1 {
		t.Fatalf("ReadProjects unexpected end=%+v frames=%d", end, len(frames))
	}
	var rpResp struct {
		Projects    []struct{ ID string } `json:"projects"`
		NotFoundIDs []string              `json:"notFoundIds"`
	}
	_ = json.Unmarshal(frames[0], &rpResp)
	if len(rpResp.Projects) != 1 || rpResp.Projects[0].ID != idA {
		t.Fatalf("ReadProjects leaked projects: %+v", rpResp.Projects)
	}
	nfJoined := strings.Join(rpResp.NotFoundIDs, ",")
	if !strings.Contains(nfJoined, idB) || !strings.Contains(nfJoined, idSidecar) {
		t.Fatalf("ReadProjects missing unauthorized IDs in notFoundIds: %v", rpResp.NotFoundIDs)
	}

	// 3. ReadProject singular for projB must synthetically return notFoundOnDisk=true.
	frames, end = callWS("s3", "ReadProject", map[string]any{"id": idB}, false)
	if end.StatusCode != 200 || len(frames) != 1 || !strings.Contains(string(frames[0]), `"notFoundOnDisk":true`) {
		t.Fatalf("ReadProject(projB) expected notFoundOnDisk=true, got end=%+v frames=%s", end, string(frames[0]))
	}

	// 4. ProjectUpdatesStream must filter projectList and drop unauthorized projectUpdatedId.
	frames, end = callWS("s4", "ProjectUpdatesStream", map[string]any{}, true)
	if end.StatusCode != 200 || len(frames) != 2 {
		t.Fatalf("ProjectUpdatesStream expected 2 frames (list + idA update), got %d end=%+v", len(frames), end)
	}
	if strings.Contains(string(frames[0]), idB) || strings.Contains(string(frames[0]), idSidecar) || !strings.Contains(string(frames[0]), idA) {
		t.Fatalf("ProjectUpdatesStream list leaked unauthorized IDs: %s", string(frames[0]))
	}
	if !strings.Contains(string(frames[1]), idA) {
		t.Fatalf("ProjectUpdatesStream expected idA update, got %s", string(frames[1]))
	}

	// 5. JetboxSubscribeToSummaries must keep BOTH projA summaries (with URI and projectId-only) and drop projB/outside/sidecar.
	frames, end = callWS("s5", "JetboxSubscribeToSummaries", map[string]any{}, true)
	if end.StatusCode != 200 || len(frames) != 1 {
		t.Fatalf("JetboxSubscribeToSummaries unexpected end=%+v frames=%d", end, len(frames))
	}
	var sumResp struct {
		Updates map[string]json.RawMessage `json:"updates"`
	}
	_ = json.Unmarshal(frames[0], &sumResp)
	if len(sumResp.Updates) != 2 || sumResp.Updates["cid-a-uri"] == nil || sumResp.Updates["cid-a-pid-only"] == nil {
		t.Fatalf("JetboxSubscribeToSummaries ACL mismatch: got keys=%v", sumResp.Updates)
	}

	// 6. Cloud backend (backend=2) JetboxSubscribeToSummaries must be suppressed for selected-mode member.
	frames, end = callWS("s6", "JetboxSubscribeToSummaries", map[string]any{"backend": 2}, true)
	if end.StatusCode != 200 || len(frames) != 1 || string(frames[0]) != `{"updates":{}}` {
		t.Fatalf("Cloud backend summaries should be empty, got end=%+v frames=%q", end, string(frames[0]))
	}

	// 7. Admin/dangerous RPCs (RunCommand, DeleteProject, UpdatePermissionSettings) must be denied with 403 permission_denied.
	for i, blocked := range []string{"RunCommand", "DeleteProject", "UpdatePermissionSettings"} {
		_, end = callWS("s7-"+strconv.Itoa(i), blocked, map[string]any{}, false)
		if end.StatusCode != http.StatusForbidden || !strings.Contains(string(end.Error), "permission_denied") {
			t.Fatalf("%s over /connect-websocket expected 403 permission_denied, got %+v", blocked, end)
		}
	}

	// 8. ReadDir outside projA must be denied; ReadDir inside projA must succeed.
	_, end = callWS("s8-deny", "ReadDir", map[string]any{"uri": filePathToURI(projB)}, false)
	if end.StatusCode != http.StatusForbidden {
		t.Fatalf("ReadDir(projB) expected 403, got %+v", end)
	}
	frames, end = callWS("s8-ok", "ReadDir", map[string]any{"uri": filePathToURI(projA)}, false)
	if end.StatusCode != 200 || len(frames) != 1 {
		t.Fatalf("ReadDir(projA) expected 200, got end=%+v frames=%d", end, len(frames))
	}

	// 9. FetchAdminControls must clamp maxPermissionPreset to Alice's ceiling (auto) and disable plugins.
	frames, end = callWS("s9", "FetchAdminControls", map[string]any{}, false)
	if end.StatusCode != 200 || len(frames) != 1 {
		t.Fatalf("FetchAdminControls unexpected end=%+v", end)
	}
	if !strings.Contains(string(frames[0]), "AGENT_PERMISSION_PRESET_AUTO") || !strings.Contains(string(frames[0]), `"pluginsDisabled":true`) {
		t.Fatalf("FetchAdminControls not clamped: %s", string(frames[0]))
	}

	// 10. Read-only boot RPCs required by LsAuthService must be allowed (prevents non-admin white screen).
	for i, bootMethod := range []string{"HasAuthToken", "ListLicenses", "GetLocalUserInfo", "GetLoadCodeAssist"} {
		frames, end = callWS("s10-"+strconv.Itoa(i), bootMethod, map[string]any{}, false)
		if end.StatusCode != 200 || len(frames) != 1 {
			t.Fatalf("boot RPC %s expected 200 for non-admin, got end=%+v frames=%d", bootMethod, end, len(frames))
		}
	}

	// 11. Host-admin unary queries return safe empty payloads instead of 403 so boot stays healthy.
	for i, stubMethod := range []string{"GetSidecars", "GetAllPlugins", "GetMcpServerStates", "GetCustomizationStates", "ListTerminals", "ListTriggers"} {
		frames, end = callWS("s11-"+strconv.Itoa(i), stubMethod, map[string]any{}, false)
		if end.StatusCode != 200 || len(frames) != 1 {
			t.Fatalf("synthetic stub RPC %s expected 200 empty payload, got end=%+v frames=%d", stubMethod, end, len(frames))
		}
	}
}
