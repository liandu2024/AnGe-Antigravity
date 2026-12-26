package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReview23R3_DraftOriginAndAttachmentNodeIDPersistedAcrossReload(t *testing.T) {
	p, tmp := setupIsolatedDraftEnv(t)
	t.Setenv("HOME", tmp)
	t.Setenv("AGY_DATA_DIR", filepath.Join(tmp, ".agy"))

	const scopeKey = "cx1:node-b:conv:cx_thr-origin-1"
	recPut := doDraftPut(t, p, map[string]any{
		"scopeKey":       scopeKey,
		"baseRev":        0,
		"deviceId":       "mac-r3",
		"writerId":       "cxw-r3-1",
		"deviceLabel":    "ChatGPT Workbench",
		"nodeId":         "node-b",
		"originNodeId":   "node-b",
		"originThreadId": "thr-origin-1",
		"text":           "verified node-b draft",
		"attachments": []map[string]any{
			{
				"attachmentId": "0123456789abcdef",
				"kind":         "image",
				"filename":     "b-shot.png",
				"mimeType":     "image/png",
				"sizeBytes":    512,
				"sha256":       "abcd1234",
				"gatewayPath":  "/inbox-b/b-shot.png",
				"nodeId":       "node-b",
			},
		},
	})
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", recPut.Code, recPut.Body.String())
	}

	rawJSON, err := os.ReadFile(draftsFilePath())
	if err != nil {
		t.Fatalf("read persisted drafts.json failed: %v", err)
	}
	diskStr := string(rawJSON)
	for _, mustHave := range []string{
		`"originNodeId": "node-b"`,
		`"originThreadId": "thr-origin-1"`,
		`"nodeId": "node-b"`,
	} {
		if !strings.Contains(diskStr, mustHave) {
			t.Fatalf("persisted drafts.json missing %s:\n%s", mustHave, diskStr)
		}
	}

	// Clear in-memory store completely to force disk reload
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	getReq := httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+url.QueryEscape(scopeKey), nil)
	getRec := httptest.NewRecorder()
	p.HandleDrafts(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", getRec.Code, getRec.Body.String())
	}

	var getResp struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("unmarshal GET response failed: %v", err)
	}
	if getResp.Draft == nil {
		t.Fatalf("expected reloaded draft, got nil")
	}
	if getResp.Draft.NodeID != "node-b" {
		t.Fatalf("reloaded Draft.NodeID = %q, want %q", getResp.Draft.NodeID, "node-b")
	}
	if getResp.Draft.OriginNodeID != "node-b" {
		t.Fatalf("reloaded Draft.OriginNodeID = %q, want %q", getResp.Draft.OriginNodeID, "node-b")
	}
	if getResp.Draft.OriginThreadID != "thr-origin-1" {
		t.Fatalf("reloaded Draft.OriginThreadID = %q, want %q", getResp.Draft.OriginThreadID, "thr-origin-1")
	}
	if len(getResp.Draft.Attachments) != 1 {
		t.Fatalf("reloaded attachments len = %d, want 1", len(getResp.Draft.Attachments))
	}
	if getResp.Draft.Attachments[0].NodeID != "node-b" {
		t.Fatalf("reloaded Attachments[0].NodeID = %q, want %q", getResp.Draft.Attachments[0].NodeID, "node-b")
	}
}
