package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestHubCodexPrefixProbingSkipsLanguageServerAndUsesCodexRoute(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-wave1",
		HubName:          "Wave1Hub",
		Headless:         false,
		Secret:           "sec-123",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var lsProbes atomic.Int32
	var codexProbes atomic.Int32

	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", func(w http.ResponseWriter, _ *http.Request) {
		lsProbes.Add(1)
		w.WriteHeader(http.StatusNotFound)
	})
	localMux.HandleFunc("/gateway/codex/threads/thr_local_99", func(w http.ResponseWriter, _ *http.Request) {
		codexProbes.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"thread":{"id":"thr_local_99"}}`))
	})

	owner, found, hadFail := h.probeCascadeOwner(context.Background(), "cx_thr_local_99", localMux)
	if !found || hadFail || owner != LocalNodeID {
		t.Fatalf("expected LocalNodeID owner for cx_thr_local_99, got owner=%q found=%v hadFail=%v", owner, found, hadFail)
	}
	if lsProbes.Load() != 0 {
		t.Fatalf("cx_ prefix probe MUST NOT call LanguageServerService/GetCascadeTrajectory, got %d calls", lsProbes.Load())
	}
	if codexProbes.Load() != 1 {
		t.Fatalf("expected 1 probe to /gateway/codex/threads/thr_local_99, got %d", codexProbes.Load())
	}

	if !isHubRoutablePath("/gateway/codex/threads/thr_local_99/turns") || !isHubRoutablePath("/gateway/codex/ws") {
		t.Fatal("expected /gateway/codex/* to be Hub-routable")
	}

	// RegisterNodeRequest preserves enabledEngines into NodeConfig (using port + LAN RemoteAddr)
	wrapped := h.WrapHandler(localMux)
	regBody := `{"node_id":"node-cx","name":"MacMini-Codex","port":58900,"os":"darwin","version":"1.8.0","enabled_engines":["chatgpt"],"secret":"sec-123"}`
	reqReg := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(regBody))
	reqReg.RemoteAddr = "192.168.50.88:55123"
	recReg := httptest.NewRecorder()
	wrapped.ServeHTTP(recReg, reqReg)
	if recReg.Code != http.StatusOK {
		t.Fatalf("register expected 200, got %d: %s", recReg.Code, recReg.Body.String())
	}
	nodeCfg, ok := h.store.GetNode("node-cx")
	if !ok || len(nodeCfg.EnabledEngines) != 1 || nodeCfg.EnabledEngines[0] != "chatgpt" {
		t.Fatalf("expected persisted EnabledEngines=[chatgpt], got %+v", nodeCfg)
	}
}

func TestHubCodexSettingsGuestWriteBlockedAndMultiNodeTargetGuard(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-settings-guard",
		HubName:          "SettingsGuardHub",
		Headless:         false,
		Secret:           "sec-456",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var localSettingsCalls atomic.Int32
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/codex/settings", func(w http.ResponseWriter, r *http.Request) {
		localSettingsCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"method":"` + r.Method + `"}`))
	})
	wrapped := h.WrapHandler(localMux)

	// 1) LAN guest GET /gateway/codex/settings -> allowed (200)
	guestCtx := context.WithValue(context.Background(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "lan-guest-iphone",
	})
	getReq := httptest.NewRequest(http.MethodGet, "/gateway/codex/settings", nil).WithContext(guestCtx)
	getRec := httptest.NewRecorder()
	wrapped.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected guest GET /gateway/codex/settings 200, got %d: %s", getRec.Code, getRec.Body.String())
	}

	// 2) LAN guest PATCH /gateway/codex/settings -> rejected with 403 before reaching backend
	callsBefore := localSettingsCalls.Load()
	patchReq := httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"general":{"model":"gpt-5.4"}}`)).WithContext(guestCtx)
	patchRec := httptest.NewRecorder()
	wrapped.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusForbidden {
		t.Fatalf("expected guest PATCH /gateway/codex/settings 403, got %d: %s", patchRec.Code, patchRec.Body.String())
	}
	if localSettingsCalls.Load() != callsBefore {
		t.Fatalf("guest PATCH must be blocked at Hub without invoking backend handler")
	}

	// 3) Multi-node without explicit ?node= target -> PATCH rejected with 400
	regBody := `{"node_id":"node-remote","name":"Remote-Mac","port":58901,"os":"darwin","version":"1.8.0","enabled_engines":["chatgpt"],"secret":"sec-456"}`
	reqReg := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(regBody))
	reqReg.RemoteAddr = "192.168.50.89:55124"
	recReg := httptest.NewRecorder()
	wrapped.ServeHTTP(recReg, reqReg)
	if recReg.Code != http.StatusOK {
		t.Fatalf("register remote node: %d %s", recReg.Code, recReg.Body.String())
	}

	ambigReq := httptest.NewRequest(http.MethodPatch, "/gateway/codex/settings", strings.NewReader(`{"general":{"model":"gpt-5.4"}}`))
	ambigRec := httptest.NewRecorder()
	wrapped.ServeHTTP(ambigRec, ambigReq)
	if ambigRec.Code != http.StatusConflict {
		t.Fatalf("expected multi-node unscoped PATCH /gateway/codex/settings 409, got %d: %s", ambigRec.Code, ambigRec.Body.String())
	}
}
