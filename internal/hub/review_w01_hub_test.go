package hub

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/proxy"
)

func TestW01_HubRemoteSendPreservesDraftWhenHeaderSet(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	localProxy := proxy.NewProxy(&stubInspector{healthy: true, port: 44444})
	const cid = "cid-remote-w01"
	const scopeKey = "conv:" + cid

	// Seed roaming draft on Hub
	putBody, _ := json.Marshal(map[string]any{
		"scopeKey":    scopeKey,
		"nodeId":      "m1",
		"writerId":    "writer-w01",
		"baseRev":     0,
		"deviceId":    "desk-hub-w01",
		"deviceLabel": "Desktop Web",
		"text":        "hub unsent draft",
	})
	putRec := httptest.NewRecorder()
	localProxy.HandleDrafts(putRec, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(putBody)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("seed Hub draft failed: %d %s", putRec.Code, putRec.Body.String())
	}

	h, err := NewHub(Options{
		HubID:            "hub-w01",
		HubName:          "W01Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var remotePreserveHdr string
	remoteURL := attachMockRemoteNode(t, h, 9, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remotePreserveHdr = r.Header.Get("X-Mgy-Preserve-Draft")
		_, _ = io.ReadAll(r.Body)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "M1",
		BaseURL: remoteURL,
		Static:  true,
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	seedCreatedCascade(t, h, cid, "m1")

	handler := h.WrapHandler(http.NewServeMux())

	// 1. Send /compact with X-Mgy-Preserve-Draft: 1 -> Hub forwards header to child node gateway and DOES NOT mark Hub draft sent
	reqCompact := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-remote-w01","items":[{"text":"/compact"}]}`),
	)
	reqCompact.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
	reqCompact.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-w01")
	reqCompact.Header.Set("Content-Type", "application/json")
	reqCompact.Header.Set("X-Mgy-Preserve-Draft", "1")
	recCompact := httptest.NewRecorder()
	handler.ServeHTTP(recCompact, reqCompact)
	if recCompact.Code != http.StatusOK {
		t.Fatalf("remote compact status = %d body = %s", recCompact.Code, recCompact.Body.String())
	}
	if remotePreserveHdr != "1" {
		t.Errorf("expected Hub to forward X-Mgy-Preserve-Draft=1 to child node gateway, got %q", remotePreserveHdr)
	}

	getRec1 := httptest.NewRecorder()
	localProxy.HandleDrafts(getRec1, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scopeKey+"&nodeId=m1&includeDeleted=1", nil))
	var getOut1 struct {
		Draft *proxy.RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec1.Body.Bytes(), &getOut1); err != nil || getOut1.Draft == nil {
		t.Fatalf("GET draft after preserve-draft send: err=%v body=%s", err, getRec1.Body.String())
	}
	if getOut1.Draft.Deleted || getOut1.Draft.Text != "hub unsent draft" || getOut1.Draft.Rev != 1 {
		t.Fatalf("Hub draft must remain intact after X-Mgy-Preserve-Draft=1, got %+v", getOut1.Draft)
	}

	// 2. Normal remote send WITHOUT X-Mgy-Preserve-Draft -> Hub marks draft sent
	reqNormal := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-remote-w01","items":[{"text":"hub unsent draft"}]}`),
	)
	reqNormal.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
	reqNormal.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-w01")
	reqNormal.Header.Set("Content-Type", "application/json")
	recNormal := httptest.NewRecorder()
	handler.ServeHTTP(recNormal, reqNormal)
	if recNormal.Code != http.StatusOK {
		t.Fatalf("remote normal send status = %d", recNormal.Code)
	}
	getRec2 := httptest.NewRecorder()
	localProxy.HandleDrafts(getRec2, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scopeKey+"&nodeId=m1&includeDeleted=1", nil))
	var getOut2 struct {
		Draft *proxy.RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(getRec2.Body.Bytes(), &getOut2)
	if getOut2.Draft == nil || !getOut2.Draft.Deleted || getOut2.Draft.DeletedReason != "sent" {
		t.Fatalf("expected Hub draft marked sent after normal send, got %+v", getOut2.Draft)
	}
}

func TestN05_HubForwardSendUserCascadeMessageStatusAndHeaders(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	localProxy := proxy.NewProxy(&stubInspector{healthy: true, port: 44444})
	const cid = "cid-remote-n05"
	const scopeKey = "conv:" + cid
	const customScopeKey = "session:hub-n05-origin"

	seedHubDrafts := func() {
		t.Helper()
		for _, sk := range []string{scopeKey, customScopeKey} {
			putBody, _ := json.Marshal(map[string]any{
				"scopeKey": sk,
				"nodeId":   "m-n05",
				"writerId": "writer-n05",
				"baseRev":  0,
				"deviceId": "desk-hub-n05",
				"text":     "hub draft to protect on non-accepted status",
				"force":    true,
			})
			putRec := httptest.NewRecorder()
			localProxy.HandleDrafts(putRec, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(putBody)))
			if putRec.Code != http.StatusOK {
				t.Fatalf("seed Hub draft %s failed: %d %s", sk, putRec.Code, putRec.Body.String())
			}
		}
	}
	seedHubDrafts()

	h, err := NewHub(Options{
		HubID:            "hub-n05",
		HubName:          "N05Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var (
		gotRemotePreserve   string
		gotRemoteDraftScope string
		gotRemoteClientMsg  string
		nextSendStatus      string
	)
	remoteURL := attachMockRemoteNode(t, h, 10, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRemotePreserve = r.Header.Get("X-Mgy-Preserve-Draft")
		gotRemoteDraftScope = r.Header.Get("X-Mgy-Draft-Scope")
		gotRemoteClientMsg = r.Header.Get("X-Client-Message-Id")
		_, _ = io.ReadAll(r.Body)
		if nextSendStatus != "" {
			w.Header().Set("X-Mgy-Send-Status", nextSendStatus)
		}
		if gotRemoteClientMsg != "" {
			w.Header().Set("X-Client-Message-Id", gotRemoteClientMsg)
		}
		writeJSON(w, http.StatusOK, map[string]any{})
	}))
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m-n05",
		Name:    "MN05",
		BaseURL: remoteURL,
		Static:  true,
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	seedCreatedCascade(t, h, cid, "m-n05")
	handler := h.WrapHandler(http.NewServeMux())

	readDraft := func(sk string) *proxy.RoamingDraft {
		t.Helper()
		rec := httptest.NewRecorder()
		localProxy.HandleDrafts(rec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+sk+"&nodeId=m-n05&includeDeleted=1", nil))
		var out struct {
			Draft *proxy.RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode draft %s: %v", sk, err)
		}
		return out.Draft
	}

	// 1. Remote child returns 200 OK with X-Mgy-Send-Status: superseded -> Hub MUST pass through headers and NOT clear Hub drafts!
	for _, nonCommitStatus := range []string{"superseded", "dedup_skipped"} {
		nextSendStatus = nonCommitStatus
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			strings.NewReader(`{"cascadeId":"cid-remote-n05","items":[{"text":"hub draft to protect on non-accepted status"}]}`),
		)
		req.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
		req.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-n05")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Mgy-Draft-Scope", customScopeKey)
		req.Header.Set("X-Client-Message-Id", "cmsg-hub-001")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", nonCommitStatus, rec.Code, rec.Body.String())
		}
		if gotRemoteDraftScope != customScopeKey {
			t.Fatalf("Hub failed to forward X-Mgy-Draft-Scope to remote node: got %q, want %q", gotRemoteDraftScope, customScopeKey)
		}
		if gotRemoteClientMsg != "cmsg-hub-001" {
			t.Fatalf("Hub failed to forward X-Client-Message-Id to remote node: got %q", gotRemoteClientMsg)
		}
		if got := rec.Header().Get("X-Mgy-Send-Status"); got != nonCommitStatus {
			t.Fatalf("Hub failed to pass back X-Mgy-Send-Status=%s, got %q", nonCommitStatus, got)
		}
		if got := rec.Header().Get("X-Client-Message-Id"); got != "cmsg-hub-001" {
			t.Fatalf("Hub failed to pass back X-Client-Message-Id, got %q", got)
		}
		for _, sk := range []string{scopeKey, customScopeKey} {
			if d := readDraft(sk); d == nil || d.Deleted {
				t.Fatalf("Hub wrongly cleared draft %s on X-Mgy-Send-Status=%s! draft=%+v", sk, nonCommitStatus, d)
			}
		}
	}

	// 2. Remote child returns 200 OK with X-Mgy-Send-Status: accepted AND X-Mgy-Preserve-Draft: 1 -> preserves draft!
	nextSendStatus = "accepted"
	reqPres := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-remote-n05","items":[{"text":"/compact"}]}`),
	)
	reqPres.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
	reqPres.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-n05")
	reqPres.Header.Set("Content-Type", "application/json")
	reqPres.Header.Set("X-Mgy-Preserve-Draft", "1")
	reqPres.Header.Set("X-Mgy-Draft-Scope", customScopeKey)
	recPres := httptest.NewRecorder()
	handler.ServeHTTP(recPres, reqPres)
	if recPres.Code != http.StatusOK || gotRemotePreserve != "1" || recPres.Header().Get("X-Mgy-Send-Status") != "accepted" {
		t.Fatalf("preserve remote send failed: code=%d preserve=%q status=%q", recPres.Code, gotRemotePreserve, recPres.Header().Get("X-Mgy-Send-Status"))
	}
	for _, sk := range []string{scopeKey, customScopeKey} {
		if d := readDraft(sk); d == nil || d.Deleted {
			t.Fatalf("Hub wrongly cleared draft %s on X-Mgy-Preserve-Draft=1! draft=%+v", sk, d)
		}
	}

	// 3. Remote child returns 200 OK with X-Mgy-Send-Status: accepted (normal send) -> only the scope with its own matching baseline may be cleared.
	nextSendStatus = "accepted"
	reqAcc := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-remote-n05","items":[{"text":"hub draft to protect on non-accepted status"}]}`),
	)
	reqAcc.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
	reqAcc.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-n05")
	reqAcc.Header.Set("Content-Type", "application/json")
	reqAcc.Header.Set("X-Mgy-Draft-Scope", customScopeKey)
	reqAcc.Header.Set("X-Client-Message-Id", "cmsg-hub-002")
	recAcc := httptest.NewRecorder()
	handler.ServeHTTP(recAcc, reqAcc)
	if recAcc.Code != http.StatusOK || recAcc.Header().Get("X-Mgy-Send-Status") != "accepted" {
		t.Fatalf("accepted remote send failed: code=%d status=%q", recAcc.Code, recAcc.Header().Get("X-Mgy-Send-Status"))
	}
	if d := readDraft(customScopeKey); d == nil || !d.Deleted || d.DeletedReason != "sent" {
		t.Fatalf("expected submitted custom draft marked sent, got %+v", d)
	}
	if d := readDraft(scopeKey); d == nil || d.Deleted || d.Rev != 1 {
		t.Fatalf("custom scope baseline cannot authorize clearing conversation draft: %+v", d)
	}
	reqConv := httptest.NewRequest(http.MethodPost, reqAcc.URL.String(), strings.NewReader(`{"cascadeId":"cid-remote-n05","items":[{"text":"hub draft to protect on non-accepted status"}]}`))
	reqConv.Header = reqAcc.Header.Clone()
	reqConv.Header.Del(proxy.HeaderMgyDraftScope)
	reqConv.Header.Set("X-Client-Message-Id", "cmsg-hub-003")
	recConv := httptest.NewRecorder()
	handler.ServeHTTP(recConv, reqConv)
	if recConv.Code != http.StatusOK || recConv.Header().Get(proxy.HeaderMgySendStatus) != "accepted" {
		t.Fatalf("conversation send failed: code=%d status=%q", recConv.Code, recConv.Header().Get(proxy.HeaderMgySendStatus))
	}
	for _, sk := range []string{scopeKey, customScopeKey} {
		if d := readDraft(sk); d == nil || !d.Deleted || d.DeletedReason != "sent" {
			t.Fatalf("expected Hub draft %s marked sent on X-Mgy-Send-Status=accepted, got %+v", sk, d)
		}
	}
}
