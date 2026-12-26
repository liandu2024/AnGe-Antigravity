package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/proxy"
)

func TestReview24R4_F04_F07_HubDraftNodeOwnershipAndLegacyBusinessError(t *testing.T) {
	tmp := t.TempDir()
	for _, key := range []string{"HOME", "AGY_DATA_DIR", "MULTIGRAVITY_DATA_DIR"} {
		t.Setenv(key, tmp)
	}
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	p := &proxy.Proxy{}
	h, err := NewHub(Options{
		HubID:            "hub-r4-f04",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	rt := &inMemoryNodeTransport{}
	h.rpcClient.Transport = rt
	h.probeClient.Transport = rt
	h.streamClient.Transport = rt
	h.listClient.Transport = rt

	var replyMode string
	counts := map[string]int{}
	for _, node := range []string{"A", "B"} {
		nodeID := node
		base := "http://node-" + nodeID + ".invalid:58900"
		rt.register(base, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			counts[nodeID]++
			switch replyMode {
			case "accepted":
				w.Header().Set(proxy.HeaderMgySendStatus, proxy.SendStatusAccepted)
				writeJSON(w, http.StatusOK, map[string]any{"messageId": "real-response"})
			case "trailing_error", "accepted_error", "accepted_html":
				w.Header().Set(proxy.HeaderMgySendStatus, proxy.SendStatusAccepted)
				switch replyMode {
				case "trailing_error":
					w.Write([]byte(`{"messageId":"ok"}{"error":"rejected"}`))
				case "accepted_error":
					writeJSON(w, http.StatusOK, map[string]any{"ok": false, "messageId": "bad"})
				case "accepted_html":
					w.Write([]byte("<html>upstream error</html>"))
				}
			case "legacy_ok":
				writeJSON(w, http.StatusOK, map[string]any{"messageId": "legacy-accepted-id"})
			default:
				// Explicit business error on legacy node (no X-Mgy-Send-Status, carries messageId + error/ok:false/code!=0).
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":        false,
					"code":      13,
					"error":     "rejected",
					"messageId": "request-id",
				})
			}
		}))
		if _, err := h.Store().UpsertNode(NodeConfig{
			ID:      nodeID,
			Name:    "mock-" + nodeID,
			BaseURL: base,
			Static:  true,
			Enabled: true,
		}); err != nil {
			t.Fatalf("UpsertNode(%s): %v", nodeID, err)
		}
	}

	handler := h.WrapHandler(http.NewServeMux())

	t.Run("cross_node_send_preserves_other_node_draft", func(t *testing.T) {
		replyMode = "accepted"
		counts["A"] = 0
		counts["B"] = 0
		const cid = "r4-f04-cross-node"
		const sk = "conv:" + cid
		h.indexCascade(cid, "A")
		h.indexCascade(cid, "B")

		putRec := httptest.NewRecorder()
		p.HandleDrafts(putRec, httptest.NewRequest(
			http.MethodPut,
			"/gateway/drafts",
			strings.NewReader(`{"scopeKey":"`+sk+`","nodeId":"A","text":"draft on node A","writerId":"writer-A","deviceId":"desk-A"}`),
		))
		if putRec.Code != http.StatusOK {
			t.Fatalf("seed node A draft failed: %d %s", putRec.Code, putRec.Body.String())
		}

		sendReq := httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?mgy_node=B",
			strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"draft on node A"}]}`),
		)
		sendReq.Header.Set("Content-Type", "application/json")
		sendReq.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
		sendReq.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-A")
		sendReq.Header.Set("X-Client-Message-Id", "cmsg-cross-node-b")
		sendRec := httptest.NewRecorder()
		handler.ServeHTTP(sendRec, sendReq)
		if counts["A"] != 0 || counts["B"] != 1 {
			t.Fatalf("unexpected node counts A=%d B=%d", counts["A"], counts["B"])
		}

		getRec := httptest.NewRecorder()
		p.HandleDrafts(getRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+sk+"&includeDeleted=1", nil))
		var out struct {
			Draft *proxy.RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode GET draft: %v", err)
		}
		if out.Draft == nil || out.Draft.Deleted || out.Draft.Rev != 1 || out.Draft.Text != "draft on node A" || out.Draft.NodeID != "A" {
			t.Fatalf("node A draft must remain untouched when B sends, got %+v", out.Draft)
		}
	})

	t.Run("legacy_node_explicit_business_error_preserves_draft", func(t *testing.T) {
		replyMode = "legacy_error"
		counts["A"] = 0
		counts["B"] = 0
		const cid = "r4-f07-legacy-err"
		const sk = "conv:" + cid
		h.indexCascade(cid, "B")

		putRec := httptest.NewRecorder()
		p.HandleDrafts(putRec, httptest.NewRequest(
			http.MethodPut,
			"/gateway/drafts",
			strings.NewReader(`{"scopeKey":"`+sk+`","nodeId":"B","text":"draft on node B","writerId":"writer-B","deviceId":"desk-B"}`),
		))
		if putRec.Code != http.StatusOK {
			t.Fatalf("seed node B draft failed: %d %s", putRec.Code, putRec.Body.String())
		}

		for _, mode := range []string{"legacy_error", "accepted_html", "trailing_error", "accepted_error"} {
			replyMode = mode
			sendReq := httptest.NewRequest(
				http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?mgy_node=B",
				strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"draft on node B"}]}`),
			)
			sendReq.Header.Set("Content-Type", "application/json")
			sendReq.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
			sendReq.Header.Set(proxy.HeaderMgyDraftOriginWriter, "writer-B")
			sendReq.Header.Set("X-Client-Message-Id", "cmsg-legacy-err-b")
			sendRec := httptest.NewRecorder()
			handler.ServeHTTP(sendRec, sendReq)
			if replyMode != "legacy_error" && sendRec.Header().Get(proxy.HeaderMgySendStatus) != proxy.SendStatusUnknown {
				t.Fatalf("bad upstream response %q returned status %q", replyMode, sendRec.Header().Get(proxy.HeaderMgySendStatus))
			}

			getRec := httptest.NewRecorder()
			p.HandleDrafts(getRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+sk+"&nodeId=B&includeDeleted=1", nil))
			var out struct {
				Draft *proxy.RoamingDraft `json:"draft"`
			}
			if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
				t.Fatalf("decode GET draft: %v", err)
			}
			if out.Draft == nil || out.Draft.Deleted || out.Draft.Rev != 1 || out.Draft.Text != "draft on node B" {
				t.Fatalf("explicit business error with messageId must NOT clear node B draft, got %+v", out.Draft)
			}
		}
	})

	t.Run("same_node_confirmed_send_clears_matching_node_draft_only", func(t *testing.T) {
		replyMode = "accepted"
		const cid = "r4-f04-dual-node"
		const sk = "conv:" + cid
		h.indexCascade(cid, "A")
		h.indexCascade(cid, "B")

		for _, n := range []string{"A", "B"} {
			rec := httptest.NewRecorder()
			p.HandleDrafts(rec, httptest.NewRequest(
				http.MethodPut,
				"/gateway/drafts",
				strings.NewReader(`{"scopeKey":"`+sk+`","nodeId":"`+n+`","text":"draft `+n+`","writerId":"w-`+n+`","deviceId":"d-`+n+`"}`),
			))
			if rec.Code != http.StatusOK {
				t.Fatalf("seed %s failed: %d %s", n, rec.Code, rec.Body.String())
			}
		}

		sendReq := httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?mgy_node=B",
			strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"draft B"}]}`),
		)
		sendReq.Header.Set("Content-Type", "application/json")
		sendReq.Header.Set(proxy.HeaderMgyDraftBaseRev, "1")
		sendReq.Header.Set(proxy.HeaderMgyDraftOriginWriter, "w-B")
		sendReq.Header.Set("X-Client-Message-Id", "cmsg-same-node-b")
		handler.ServeHTTP(httptest.NewRecorder(), sendReq)

		recA := httptest.NewRecorder()
		p.HandleDrafts(recA, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+sk+"&nodeId=A&includeDeleted=1", nil))
		var outA struct {
			Draft *proxy.RoamingDraft `json:"draft"`
		}
		_ = json.Unmarshal(recA.Body.Bytes(), &outA)
		if outA.Draft == nil || outA.Draft.Deleted || outA.Draft.Text != "draft A" {
			t.Fatalf("node A draft must stay alive, got %+v", outA.Draft)
		}

		recB := httptest.NewRecorder()
		p.HandleDrafts(recB, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+sk+"&nodeId=B&includeDeleted=1", nil))
		var outB struct {
			Draft *proxy.RoamingDraft `json:"draft"`
		}
		_ = json.Unmarshal(recB.Body.Bytes(), &outB)
		if outB.Draft == nil || !outB.Draft.Deleted || outB.Draft.DeletedReason != "sent" {
			t.Fatalf("node B confirmed draft must be marked sent, got %+v", outB.Draft)
		}
	})
}
