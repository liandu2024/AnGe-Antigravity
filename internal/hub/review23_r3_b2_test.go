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

func TestReview23R3_HubReplayAndHeaderless200PreserveDrafts(t *testing.T) {
	t.Run("replayed_accepted_preserves_newer_rev3_draft", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("AGY_DATA_DIR", tmp)
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
		t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

		localProxy := &proxy.Proxy{}
		const cid = "cid-r3-hub-replay"
		const scopeKey = "conv:" + cid

		putBody, _ := json.Marshal(map[string]any{
			"scopeKey": scopeKey,
			"nodeId":   "m-r3",
			"writerId": "writer-r3",
			"baseRev":  0,
			"deviceId": "desk-hub-r3",
			"text":     "initial hub draft",
		})
		putRec := httptest.NewRecorder()
		localProxy.HandleDrafts(putRec, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(putBody)))
		if putRec.Code != http.StatusOK {
			t.Fatalf("seed Hub draft failed: %d %s", putRec.Code, putRec.Body.String())
		}

		h, err := NewHub(Options{
			HubID:            "hub-r3-1",
			HubName:          "R3Hub1",
			DataDir:          t.TempDir(),
			DisableDiscovery: true,
			Inspector:        &stubInspector{healthy: true, port: 44444},
		})
		if err != nil {
			t.Fatalf("NewHub: %v", err)
		}
		defer h.Stop()

		var nextSendStatus string
		remoteURL := attachMockRemoteNode(t, h, 10, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.ReadAll(r.Body)
			if nextSendStatus != "" {
				w.Header().Set(proxy.HeaderMgySendStatus, nextSendStatus)
			}
			if cidHdr := r.Header.Get("X-Client-Message-Id"); cidHdr != "" {
				w.Header().Set("X-Client-Message-Id", cidHdr)
			}
			writeJSON(w, http.StatusOK, map[string]any{})
		}))
		if _, err := h.Store().UpsertNode(NodeConfig{
			ID:      "m-r3",
			Name:    "MR3",
			BaseURL: remoteURL,
			Static:  true,
			Enabled: true,
		}); err != nil {
			t.Fatalf("UpsertNode: %v", err)
		}
		seedCreatedCascade(t, h, cid, "m-r3")
		handler := h.WrapHandler(http.NewServeMux())

		readDraft := func() *proxy.RoamingDraft {
			t.Helper()
			rec := httptest.NewRecorder()
			localProxy.HandleDrafts(rec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scopeKey+"&nodeId=m-r3&includeDeleted=1", nil))
			var out struct {
				Draft *proxy.RoamingDraft `json:"draft"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("decode draft: %v", err)
			}
			return out.Draft
		}

		send := func(status string) {
			t.Helper()
			nextSendStatus = status
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"initial hub draft"}]}`))
			req.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
			req.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-r3")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Client-Message-Id", "hub-r3-msg-001")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get(proxy.HeaderMgySendStatus) != status {
				t.Fatalf("unexpected send response code=%d hdr=%v", rec.Code, rec.Header())
			}
		}

		// 1) Initial genuine "accepted" clears rev=1 -> tombstone rev=2
		send(proxy.SendStatusAccepted)
		if d := readDraft(); d == nil || d.Rev != 2 || !d.Deleted {
			t.Fatalf("expected rev=2 deleted tombstone after accepted, got %+v", d)
		}

		// 2) Device B saves a newer unsent draft rev=3
		nextRec := httptest.NewRecorder()
		localProxy.HandleDrafts(nextRec, httptest.NewRequest(http.MethodPut, "/gateway/drafts", strings.NewReader(`{"scopeKey":"`+scopeKey+`","nodeId":"m-r3","deviceId":"other","writerId":"B","baseRev":2,"clientSeq":1,"text":"B newer unsent draft"}`)))
		if nextRec.Code != http.StatusOK {
			t.Fatalf("save B rev=3 failed: %s", nextRec.Body.String())
		}

		// 3) Idempotent replay ("replayed_accepted") MUST NOT wipe B's rev=3 draft!
		send(proxy.SendStatusReplayedAccepted)
		if d := readDraft(); d == nil || d.Rev != 3 || d.Deleted || d.Text != "B newer unsent draft" {
			t.Fatalf("replayed_accepted wiped B's newer rev=3 draft: %+v", d)
		}
	})

	t.Run("headerless_empty_200_preserves_active_hub_draft", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("AGY_DATA_DIR", tmp)
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
		t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

		localProxy := &proxy.Proxy{}
		const cid = "cid-r3-hub-headerless"
		const scopeKey = "conv:" + cid

		putBody, _ := json.Marshal(map[string]any{
			"scopeKey": scopeKey,
			"nodeId":   "m-r3-2",
			"writerId": "writer-r3",
			"baseRev":  0,
			"deviceId": "desk-hub-r3",
			"text":     "hub draft protected from headerless 200",
		})
		putRec := httptest.NewRecorder()
		localProxy.HandleDrafts(putRec, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(putBody)))
		if putRec.Code != http.StatusOK {
			t.Fatalf("seed Hub draft failed: %d", putRec.Code)
		}

		h, err := NewHub(Options{
			HubID:            "hub-r3-2",
			HubName:          "R3Hub2",
			DataDir:          t.TempDir(),
			DisableDiscovery: true,
			Inspector:        &stubInspector{healthy: true, port: 44444},
		})
		if err != nil {
			t.Fatalf("NewHub: %v", err)
		}
		defer h.Stop()

		remoteURL := attachMockRemoteNode(t, h, 10, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.ReadAll(r.Body)
			// Return 200 {} with NO X-Mgy-Send-Status header
			writeJSON(w, http.StatusOK, map[string]any{})
		}))
		if _, err := h.Store().UpsertNode(NodeConfig{
			ID:      "m-r3-2",
			Name:    "MR32",
			BaseURL: remoteURL,
			Static:  true,
			Enabled: true,
		}); err != nil {
			t.Fatalf("UpsertNode: %v", err)
		}
		seedCreatedCascade(t, h, cid, "m-r3-2")
		handler := h.WrapHandler(http.NewServeMux())

		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"hub draft protected from headerless 200"}]}`))
		req.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
		req.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-r3")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected code=%d", rec.Code)
		}

		getRec := httptest.NewRecorder()
		localProxy.HandleDrafts(getRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scopeKey+"&nodeId=m-r3-2&includeDeleted=1", nil))
		var out struct {
			Draft *proxy.RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode draft: %v", err)
		}
		if out.Draft == nil || out.Draft.Rev != 1 || out.Draft.Deleted {
			t.Fatalf("headerless empty 200 erased active Hub draft: %+v", out.Draft)
		}
	})
}
