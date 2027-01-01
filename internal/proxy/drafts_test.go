package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"

	"github.com/gorilla/websocket"
)

func setupIsolatedDraftEnv(t *testing.T) (*Proxy, string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	resetTaskTimingStore()

	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	return p, tmp
}

func doDraftPut(t *testing.T, p *Proxy, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	p.HandleDrafts(rec, req)
	return rec
}

func TestRoamingDrafts_LifecycleAndPersistence(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Save conv draft
	rec := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-1",
		"baseRev":     0,
		"deviceId":    "mac-1",
		"deviceLabel": "Mac Chrome",
		"text":        "hello world",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "kind": "image", "filename": "a.png", "mimeType": "image/png", "sha256": "aaaa"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var putResp struct {
		Status    string        `json:"status"`
		GlobalRev uint64        `json:"globalRev"`
		Draft     *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &putResp); err != nil {
		t.Fatal(err)
	}
	if putResp.Status != "ok" || putResp.Draft == nil || putResp.Draft.Rev != 1 {
		t.Fatalf("unexpected putResp: %+v", putResp)
	}

	// Idempotent repeat write must not bump rev
	rec2 := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-1",
		"baseRev":  1,
		"deviceId": "mac-1",
		"text":     "hello world",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "kind": "image", "filename": "a.png", "mimeType": "image/png", "sha256": "aaaa"},
		},
	})
	var putResp2 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &putResp2)
	if putResp2.Draft.Rev != 1 {
		t.Fatalf("expected idempotent rev=1, got %d", putResp2.Draft.Rev)
	}

	// Reload from disk snapshot
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	getReq := httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey=conv:cid-1", nil)
	getRec := httptest.NewRecorder()
	p.HandleDrafts(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d", getRec.Code)
	}
	var getResp struct {
		GlobalRev uint64        `json:"globalRev"`
		Draft     *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	if getResp.Draft == nil || getResp.Draft.Text != "hello world" || len(getResp.Draft.Attachments) != 1 {
		t.Fatalf("reloaded draft mismatch: %+v", getResp.Draft)
	}
}

func TestRoamingDrafts_ORSetAttachmentsAndSmartMergeAnd409Conflict(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Device A saves rev=1 with text "hello" + image A
	recA1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     0,
		"deviceId":    "ios-a",
		"deviceLabel": "XiaoBai iPhone",
		"text":        "hello",
		"attachments": []map[string]any{
			{"attachmentId": "1111111111111111", "kind": "image", "filename": "phone.png", "sha256": "sha-phone"},
		},
	})
	if recA1.Code != http.StatusOK {
		t.Fatalf("A1 failed: %d", recA1.Code)
	}

	// Device B (stale baseRev=0) extends prefix "hello world" and adds image B -> auto-merge with OR-Set union!
	recB1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     0,
		"deviceId":    "mac-b",
		"deviceLabel": "Mac Chrome",
		"text":        "hello world",
		"attachments": []map[string]any{
			{"attachmentId": "2222222222222222", "kind": "image", "filename": "mac.png", "sha256": "sha-mac"},
		},
	})
	if recB1.Code != http.StatusOK {
		t.Fatalf("B1 prefix auto-merge status=%d body=%s", recB1.Code, recB1.Body.String())
	}
	var b1Resp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recB1.Body.Bytes(), &b1Resp)
	if b1Resp.Status != "merged" || b1Resp.Draft.Text != "hello world" || len(b1Resp.Draft.Attachments) != 2 {
		t.Fatalf("expected merged text + 2 unioned attachments, got %+v", b1Resp)
	}

	// Device A (stale baseRev=1) edits divergently ("goodbye") and adds image C -> must return 409 Conflict!
	recConflict := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     1,
		"deviceId":    "ios-a",
		"deviceLabel": "XiaoBai iPhone",
		"text":        "goodbye",
		"attachments": []map[string]any{
			{"attachmentId": "3333333333333333", "kind": "image", "filename": "c.png", "sha256": "sha-c"},
		},
	})
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d body=%s", recConflict.Code, recConflict.Body.String())
	}
	var conflictResp struct {
		Status            string            `json:"status"`
		ServerDraft       *RoamingDraft     `json:"serverDraft"`
		MergedAttachments []DraftAttachment `json:"mergedAttachments"`
	}
	_ = json.Unmarshal(recConflict.Body.Bytes(), &conflictResp)
	if conflictResp.Status != "conflict" || conflictResp.ServerDraft == nil || conflictResp.ServerDraft.Text != "hello world" {
		t.Fatalf("unexpected conflict response: %+v", conflictResp)
	}
	if len(conflictResp.MergedAttachments) != 3 {
		t.Fatalf("expected 3 mergedAttachments (union of both devices), got %d", len(conflictResp.MergedAttachments))
	}

	// Device A resolves via force: true (e.g. user clicked "合并两版")
	recForce := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-merge",
		"baseRev":     conflictResp.ServerDraft.Rev,
		"deviceId":    "ios-a",
		"deviceLabel": "XiaoBai iPhone",
		"text":        "hello world\n---\ngoodbye",
		"attachments": conflictResp.MergedAttachments,
		"force":       true,
	})
	if recForce.Code != http.StatusOK {
		t.Fatalf("force resolve failed: %d", recForce.Code)
	}
}

func TestRoamingDrafts_SentTombstonePreventsGhostResurrection(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Device A writes rev=1
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-sent",
		"baseRev":  0,
		"deviceId": "ios-a",
		"text":     "please fix bug",
	})

	// Gateway marks sent (e.g. Device B sent the message) -> rev=2, deleted=true, deletedReason="sent"
	p.MarkDraftSent("cid-sent", "session:sess-1")

	// Offline Device A reconnects and tries to flush pre-send draft with stale baseRev=1
	recStale := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-sent",
		"baseRev":  1,
		"deviceId": "ios-a",
		"text":     "please fix bug (offline typo fix)",
	})
	if recStale.Code != http.StatusOK {
		t.Fatalf("stale sent flush code=%d", recStale.Code)
	}
	var staleResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recStale.Body.Bytes(), &staleResp)
	if staleResp.Status != "superseded_by_sent" || staleResp.Draft == nil || !staleResp.Draft.Deleted || staleResp.Draft.DeletedReason != "sent" {
		t.Fatalf("expected superseded_by_sent tombstone, got %+v", staleResp)
	}

	// After adopting rev=2, typing a brand new draft with baseRev=2 succeeds cleanly
	recFresh := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-sent",
		"baseRev":  staleResp.Draft.Rev,
		"deviceId": "ios-a",
		"text":     "next follow-up question",
	})
	if recFresh.Code != http.StatusOK {
		t.Fatalf("fresh post-send draft code=%d", recFresh.Code)
	}
	var freshResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(recFresh.Body.Bytes(), &freshResp)
	if freshResp.Status != "ok" || freshResp.Draft.Deleted || freshResp.Draft.Text != "next follow-up question" {
		t.Fatalf("unexpected fresh draft: %+v", freshResp)
	}
}

func TestRoamingDrafts_JanitorProtectionAndAttachmentReadAndWSEvent(t *testing.T) {
	p, tmp := setupIsolatedDraftEnv(t)

	// Upload a test text attachment via POST /api/v1/attachments
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("draft attachment body"))
	upReq.Header.Set("X-File-Name", "notes.txt")
	upRec := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var att Attachment
	if err := json.Unmarshal(upRec.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}

	// Also upload an unreferenced attachment
	upReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("orphan attachment body"))
	upReq2.Header.Set("X-File-Name", "orphan.txt")
	upRec2 := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec2, upReq2)
	var attOrphan Attachment
	_ = json.Unmarshal(upRec2.Body.Bytes(), &attOrphan)

	// Reference att in an active draft
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "session:draft-1",
		"baseRev":  0,
		"deviceId": "mac-1",
		"text":     "see file",
		"attachments": []map[string]any{
			{"attachmentId": att.ID, "kind": att.Kind, "filename": att.Name},
		},
	})

	// GET /api/v1/attachments/{id} returns bytes
	rdReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+att.ID, nil)
	rdRec := httptest.NewRecorder()
	p.HandleAttachmentRead(rdRec, rdReq)
	if rdRec.Code != http.StatusOK || rdRec.Body.String() != "draft attachment body" {
		t.Fatalf("attachment read failed: %d %q", rdRec.Code, rdRec.Body.String())
	}

	// Age both files past TTL and run CleanupInbox: referenced draft file MUST survive, orphan MUST be deleted!
	oldTime := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(att.Path, oldTime, oldTime)
	_ = os.Chtimes(attOrphan.Path, oldTime, oldTime)

	inbox := filepath.Join(tmp, "Inbox")
	removed := CleanupInbox(inbox, 24*time.Hour)
	if removed != 1 {
		t.Fatalf("expected 1 orphan removed, got %d", removed)
	}
	if _, err := os.Stat(att.Path); err != nil {
		t.Fatalf("protected draft attachment was wrongly removed: %v", err)
	}
	if _, err := os.Stat(attOrphan.Path); !os.IsNotExist(err) {
		t.Fatalf("orphan attachment should have been removed")
	}

	// Verify /gateway/events WebSocket receives drafts_changed frame in real time
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	frames := make(chan eventsFrame, 8)
	go func() {
		defer close(frames)
		for {
			var f eventsFrame
			if err := conn.ReadJSON(&f); err != nil {
				return
			}
			frames <- f
		}
	}()

	// Drain hello
	select {
	case f := <-frames:
		if f.Type != "hello" {
			t.Fatalf("first frame = %q, want hello", f.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hello")
	}

	// Mutate draft -> expect drafts_changed frame
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "new:home",
		"baseRev":     0,
		"deviceId":    "mac-ws",
		"deviceLabel": "Mac Safari",
		"text":        "live push test",
	})

	deadline := time.After(2 * time.Second)
	for {
		select {
		case f := <-frames:
			if f.Type == "drafts_changed" {
				if f.Draft == nil || f.Draft.ScopeKey != "new:home" || f.Draft.Rev != 1 {
					t.Fatalf("unexpected draft event: %+v", f.Draft)
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for drafts_changed WS frame")
		}
	}
}

func TestHandleAttachmentRead_XSSDefensesAndDownloadLimits(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	uploadBytes := func(name string, data []byte) Attachment {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(data))
		req.Header.Set("X-File-Name", name)
		rec := httptest.NewRecorder()
		p.HandleAttachmentUpload(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("upload %s failed: %d %s", name, rec.Code, rec.Body.String())
		}
		var att Attachment
		if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil {
			t.Fatal(err)
		}
		return att
	}

	svgAtt := uploadBytes("xss.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	htmlAtt := uploadBytes("evil.html", []byte(`<!doctype html><script>alert(document.cookie)</script>`))

	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	pngAtt := uploadBytes("safe.png", pngBuf.Bytes())

	// 1. SVG & HTML must force Content-Disposition: attachment + sandbox CSP + nosniff
	for _, tc := range []struct {
		name string
		att  Attachment
	}{
		{"svg", svgAtt},
		{"html", htmlAtt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+tc.att.ID, nil)
			rec := httptest.NewRecorder()
			p.HandleAttachmentRead(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200", rec.Code)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options=%q, want nosniff", got)
			}
			if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") {
				t.Errorf("Content-Disposition=%q, want attachment;", cd)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") {
				t.Errorf("CSP=%q, want default-src 'none' + sandbox", csp)
			}
		})
	}

	// 2. Safe raster PNG is served inline with strict no-script sandbox CSP + nosniff
	pngReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+pngAtt.ID, nil)
	pngRec := httptest.NewRecorder()
	p.HandleAttachmentRead(pngRec, pngReq)
	if pngRec.Code != http.StatusOK {
		t.Fatalf("png status=%d", pngRec.Code)
	}
	if pngRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("png missing nosniff")
	}
	if !strings.HasPrefix(pngRec.Header().Get("Content-Disposition"), "inline;") {
		t.Errorf("png Content-Disposition=%q, want inline;", pngRec.Header().Get("Content-Disposition"))
	}
	if csp := pngRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'none'") || !strings.Contains(csp, "sandbox") {
		t.Errorf("png CSP=%q, want script-src 'none' + sandbox", csp)
	}

	// 2b. Inline PDF attachment overrides global X-Frame-Options: DENY for same-origin iframe preview
	pdfAtt := uploadBytes("proposals.pdf", []byte("%PDF-1.4\n1 0 obj<<>>endobj\n%%EOF\n"))
	pdfHandler := auth.SecurityHeadersMiddleware(http.HandlerFunc(p.HandleAttachmentRead))
	pdfReq := httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+pdfAtt.ID, nil)
	pdfRec := httptest.NewRecorder()
	pdfHandler.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusOK {
		t.Fatalf("pdf status=%d", pdfRec.Code)
	}
	if !strings.HasPrefix(pdfRec.Header().Get("Content-Disposition"), "inline;") {
		t.Errorf("pdf Content-Disposition=%q, want inline;", pdfRec.Header().Get("Content-Disposition"))
	}
	if got := pdfRec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("pdf X-Frame-Options=%q, want SAMEORIGIN", got)
	}
	if csp := pdfRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self'") || !strings.Contains(csp, "object-src 'self'") || strings.Contains(csp, "sandbox") {
		t.Errorf("pdf CSP=%q, want same-origin inline PDF CSP without sandbox", csp)
	}
}

func TestRoamingDrafts_PreservesDesktopRichTextWhenNilFromPlainClient(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	const richPayload = `{"root":{"children":[{"type":"paragraph","children":[{"type":"text","text":"hello @main.go"}]}]}}`
	// 1. Desktop saves canonical text + Lexical richText sidecar
	rec1 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-rich",
		"baseRev":     0,
		"deviceId":    "desktop-1",
		"deviceLabel": "Mac Desktop",
		"text":        "hello @main.go",
		"richText": map[string]any{
			"format":      "lexical-v1",
			"payloadJson": richPayload,
		},
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("desktop put status=%d: %s", rec1.Code, rec1.Body.String())
	}

	// 2. Mobile plain-text client adds an attachment with identical text and richText=nil
	rec2 := doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:cid-rich",
		"baseRev":     1,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        "hello @main.go",
		"attachments": []map[string]any{
			{"attachmentId": "0123456789abcdef", "kind": "image", "filename": "shot.png", "sha256": "abc"},
		},
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("mobile put status=%d: %s", rec2.Code, rec2.Body.String())
	}
	var resp2 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatal(err)
	}
	if resp2.Draft == nil || resp2.Draft.RichText == nil || resp2.Draft.RichText.PayloadJSON != richPayload {
		t.Fatalf("expected Desktop richText to be preserved, got %+v", resp2.Draft)
	}

	// 3. When mobile actually edits the canonical text, stale richText is cleared
	rec3 := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:cid-rich",
		"baseRev":  resp2.Draft.Rev,
		"deviceId": "ios-1",
		"text":     "hello edited text",
	})
	var resp3 struct {
		Draft *RoamingDraft `json:"draft"`
	}
	_ = json.Unmarshal(rec3.Body.Bytes(), &resp3)
	if resp3.Draft == nil || resp3.Draft.RichText != nil {
		t.Fatalf("expected richText cleared after text change, got %+v", resp3.Draft)
	}
}

func TestExtractCascadeIDFromBinaryBody_64KBWindowAndNewHomeCleanup(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// UUID placed past byte 1024 (at byte 5000) must still be extracted within the 64 KB window
	const cid = "12345678-9abc-def0-1234-56789abcdef0"
	buf := bytes.Repeat([]byte("A"), 5000)
	buf = append(buf, []byte(cid)...)
	buf = append(buf, []byte(" please deploy the release now")...)
	if got := extractCascadeIDFromBinaryBody(buf); got != cid {
		t.Fatalf("extractCascadeIDFromBinaryBody(offset 5000) = %q, want %q", got, cid)
	}

	// Create matching new:home draft and an unrelated new:project draft
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home",
		"baseRev":  0,
		"deviceId": "mac-1",
		"text":     "please deploy the release now",
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:other-proj",
		"baseRev":  0,
		"deviceId": "mac-1",
		"text":     "completely unrelated draft",
	})

	p.MarkDraftSentFromPayload(cid, buf, "new:home")

	draftsMu.Lock()
	home := cloneDraft(draftsStore["new:home"])
	other := cloneDraft(draftsStore["new:project:other-proj"])
	conv := cloneDraft(draftsStore["conv:"+cid])
	draftsMu.Unlock()

	if conv == nil || !conv.Deleted || conv.DeletedReason != "sent" {
		t.Fatalf("expected conv draft sent tombstone, got %+v", conv)
	}
	if home == nil || !home.Deleted || home.DeletedReason != "sent" {
		t.Fatalf("expected matching new:home draft tombstoned as sent, got %+v", home)
	}
	if other == nil || other.Deleted {
		t.Fatalf("unrelated new:project draft must NOT be cleared, got %+v", other)
	}
}

func TestRoamingDrafts_SameDeviceStaleClearRejectedAndHistoryPreserved(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	scope := "conv:stale-clear-guard-1"
	att := DraftAttachment{AttachmentID: "abcdef0123456789", Kind: "image", Filename: "pic.png", MimeType: "image/png", SizeBytes: 1234}

	// 1. Save rev=1 then rev=2 with 200+ chars and 1 image
	r1 := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 0, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "initial text",
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("r1 status=%d", r1.Code)
	}
	longText := strings.Repeat("important prompt text ", 10)
	r2 := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": longText, "attachments": []DraftAttachment{att},
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("r2 status=%d", r2.Code)
	}

	// 2. Stale empty clear from SAME deviceId (baseRev=1 < rev=2) MUST return 409 Conflict, NOT wipe!
	rStaleClear := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "", "clear": true,
	})
	if rStaleClear.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale same-device clear, got %d: %s", rStaleClear.Code, rStaleClear.Body.String())
	}

	// 3. Stale simultaneous text+attachment drop from SAME deviceId (baseRev=1 < rev=2) MUST NOT silently wipe!
	rStaleDrop := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 1, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "stale short", "attachments": []DraftAttachment{},
	})
	if rStaleDrop.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale same-device text+attachment drop, got %d: %s", rStaleDrop.Code, rStaleDrop.Body.String())
	}

	// 4. Legitimate clear (baseRev=2) succeeds AND preserves prior draft in drafts_history.jsonl
	rClear := doDraftPut(t, p, map[string]any{
		"scopeKey": scope, "baseRev": 2, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
		"text": "", "clear": true, "reason": "cleared",
	})
	if rClear.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid clear, got %d: %s", rClear.Code, rClear.Body.String())
	}
	histRaw, err := os.ReadFile(draftsHistoryFilePath())
	if err != nil {
		t.Fatalf("expected drafts_history.jsonl to be written, err=%v", err)
	}
	if !strings.Contains(string(histRaw), "important prompt text") || !strings.Contains(string(histRaw), "abcdef0123456789") {
		t.Fatalf("expected drafts_history.jsonl to contain cleared text & attachment, got: %s", string(histRaw))
	}
}

func TestMarkDraftSentFromPayload_MultilineJSONConnectWebSocketEnvelope(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// Exact reproduction: multiline new:project draft where raw '\n' appears before byte 128,
	// sent over /connect-websocket as a JSON envelope (where '\n' is JSON-escaped as `\n`).
	const (
		projScope      = "new:project:7fd89c8c-ce4d-426d-8ab3-9d63da79b07a"
		unrelatedScope = "new:project:aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
		cid            = "63af1892-3ba6-44be-a8a9-6cdb85eb52bf"
		multilineText  = "/opt/codex-fixture/.codex/visualizations/2026/12/14/01a2747a-91e1-7602-9920-b9be2b1fb35e/Open-Box-review-3307e650.md\n" +
			"/opt/codex-fixture/.codex/visualizations/2026/12/14/01a2747a-91e1-7602-9920-b9be2b1fb35e/Open-Box-evidence-3307e650.zip\n" +
			"验证并修复"
	)

	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": projScope,
		"baseRev":  0,
		"deviceId": "desk-1",
		"text":     multilineText,
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": unrelatedScope,
		"baseRev":  0,
		"deviceId": "desk-1",
		"text":     "another draft in another project\nsecond line",
	})

	// Build a JS-style JSON /connect-websocket frame (unescaped HTML chars, escaped \n, ", \)
	var envBuf bytes.Buffer
	enc := json.NewEncoder(&envBuf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{
		"streamId":  "9d30cb89-1e81-4611-af70-6199fec34985",
		"type":      "start",
		"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		"payload": map[string]any{
			"cascadeId": cid,
			"items": []map[string]any{
				{"text": multilineText},
			},
		},
	})

	p.MarkDraftSentFromPayload(cid, envBuf.Bytes(), projScope)

	draftsMu.Lock()
	projDraft := cloneDraft(draftsStore[projScope])
	unrelatedDraft := cloneDraft(draftsStore[unrelatedScope])
	convDraft := cloneDraft(draftsStore["conv:"+cid])
	draftsMu.Unlock()

	if convDraft == nil || !convDraft.Deleted || convDraft.DeletedReason != "sent" {
		t.Fatalf("expected conv draft tombstoned as sent, got %+v", convDraft)
	}
	if projDraft == nil || !projDraft.Deleted || projDraft.DeletedReason != "sent" {
		t.Fatalf("expected multiline new:project draft tombstoned as sent, got %+v", projDraft)
	}
	if unrelatedDraft == nil || unrelatedDraft.Deleted {
		t.Fatalf("unrelated new:project draft must remain intact, got %+v", unrelatedDraft)
	}

	// Verify special JSON chars (quotes, backslashes, < > &) and truncated 64KB JSON frames also match.
	const (
		quoteScope = "new:home"
		cid2       = "74bf2903-4cb7-45cf-b9ba-7dec96fc63c0"
		quoteText  = `check "quoted" path C:\work\<tag>&ok` + "\nsecond line"
	)
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": quoteScope,
		"baseRev":  0,
		"deviceId": "desk-1",
		"text":     quoteText,
	})
	var env2 bytes.Buffer
	enc2 := json.NewEncoder(&env2)
	enc2.SetEscapeHTML(false)
	_ = enc2.Encode(map[string]any{
		"streamId":  "11111111-2222-4333-8444-555555555555",
		"type":      "start",
		"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		"payload": map[string]any{
			"cascadeId": cid2,
			"items":     []map[string]any{{"text": quoteText}},
			"trailing":  strings.Repeat("Z", 1024),
		},
	})
	// Simulate 64KB prefix truncation by cutting off closing braces.
	truncated := env2.Bytes()[:len(env2.Bytes())-200]
	p.MarkDraftSentFromPayload(cid2, truncated, quoteScope)

	draftsMu.Lock()
	homeDraft := cloneDraft(draftsStore[quoteScope])
	draftsMu.Unlock()
	if homeDraft == nil || !homeDraft.Deleted || homeDraft.DeletedReason != "sent" {
		t.Fatalf("expected quoted/escaped truncated JSON new:home draft tombstoned as sent, got %+v", homeDraft)
	}

	// Verify multi-item split payload (e.g. Lexical file mention + text split into separate items) also matches.
	const (
		splitScope = "new:project:split-items-proj"
		cid3       = "85cf3a14-5dc8-46da-bacb-8efd07ad74d1"
		splitText  = "review docs/api.md\nplease fix edge cases"
	)
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": splitScope,
		"baseRev":  0,
		"deviceId": "desk-1",
		"text":     splitText,
	})
	splitPayload := []byte(`{"streamId":"22222222-3333-4444-8555-666666666666","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","payload":{"cascadeId":"` + cid3 + `","items":[{"text":"review docs/api.md"},{"text":"\nplease fix edge cases"}]}}`)
	p.MarkDraftSentFromPayload(cid3, splitPayload, splitScope)

	draftsMu.Lock()
	splitDraft := cloneDraft(draftsStore[splitScope])
	draftsMu.Unlock()
	if splitDraft == nil || !splitDraft.Deleted || splitDraft.DeletedReason != "sent" {
		t.Fatalf("expected multi-item split new:project draft tombstoned as sent, got %+v", splitDraft)
	}

	// Idempotent DELETE ?reason=sent on an already-sent tombstone must NOT bump rev again.
	revBefore := projDraft.Rev
	delReq := httptest.NewRequest(http.MethodDelete, "/gateway/drafts?scopeKey="+url.QueryEscape(projScope)+"&reason=sent&force=1", nil)
	delRec := httptest.NewRecorder()
	p.HandleDrafts(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("idempotent DELETE sent status=%d body=%s", delRec.Code, delRec.Body.String())
	}
	draftsMu.Lock()
	revAfter := draftsStore[projScope].Rev
	draftsMu.Unlock()
	if revAfter != revBefore {
		t.Fatalf("idempotent DELETE reason=sent bumped rev from %d to %d", revBefore, revAfter)
	}
}

func TestMarkDraftSentFromPayload_ContextScopeItemMentionAnd64KBTruncatedImage(t *testing.T) {
	const (
		reproProjScope = "new:project:08a09701-0830-4d4b-b006-8e213f0c9d77"
		reproCid       = "6ae06dda-84ec-44da-8856-826ea5c02a8f"
		pureBodyText   = "这里单独做一个 预览 的图标，点击可以预览这张图片（调用统一的预览模块）"
		corruptedText  = "@contextScopeItemMention " + pureBodyText
		slashSkillText = "/gemini-app " + pureBodyText
		otherProjScope = "new:project:11111111-2222-4333-8444-999999999999"
		tinySubScope   = "new:project:tiny-substring-proj"
		tinyNoMatch    = "new:project:tiny-nomatch-proj"
	)

	const lexicalPayloadJSON = `{"root":{"type":"root","version":1,"children":[{"type":"paragraph","version":1,"children":[{"trigger":"@","value":"contextScopeItemMention","data":{"mentionText":"gemini-app","data":"{\"slashCommand\":{\"info\":{\"name\":\"gemini-app\",\"type\":\"SLASH_COMMAND_TYPE_SKILL\"}}}"},"type":"contextScopeItemMention","version":1},{"type":"text","text":" 这里单独做一个 预览 的图标，点击可以预览这张图片（调用统一的预览模块）","version":1}]}]}}`

	// Build a realistic /connect-websocket SendUserCascadeMessage JSON frame where:
	// - /gemini-app is sent as a structured item without "@contextScopeItemMention" or "/gemini-app" in text;
	// - user prompt body is in items[1].text;
	// - a 355KB base64 screenshot follows, and ws.go truncates the frame at 64KB (maxBinaryCascadeIDScanBytes).
	buildTruncated64KBFrame := func(t *testing.T, cid string, bodyText string) []byte {
		t.Helper()
		fake355KBBase64 := strings.Repeat("iVBORw0KGgoAAAANSUhEUgAA", (355*1024)/24+1)
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(map[string]any{
			"streamId":  "9d30cb89-1e81-4611-af70-6199fec34985",
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			"payload": map[string]any{
				"cascadeId": cid,
				"items": []map[string]any{
					{
						"slashCommand": map[string]any{
							"info": map[string]any{
								"name": "gemini-app",
								"type": "SLASH_COMMAND_TYPE_SKILL",
							},
						},
					},
					{
						"text": " " + bodyText,
					},
				},
				"media": []map[string]any{
					{
						"mimeType":   "image/png",
						"inlineData": fake355KBBase64,
					},
				},
			},
		}); err != nil {
			t.Fatal(err)
		}
		raw := buf.Bytes()
		if len(raw) <= maxBinaryCascadeIDScanBytes {
			t.Fatalf("expected raw frame > 64KB, got %d", len(raw))
		}
		truncated := raw[:maxBinaryCascadeIDScanBytes]
		var probe map[string]any
		if err := json.Unmarshal(truncated, &probe); err == nil {
			t.Fatalf("expected 64KB-truncated JSON to fail standard json.Unmarshal")
		}
		return truncated
	}

	for _, tc := range []struct {
		name        string
		draftText   string
		withLexical bool
	}{
		{name: "corrupted_contextScopeItemMention_without_richtext", draftText: corruptedText, withLexical: false},
		{name: "corrupted_contextScopeItemMention_with_lexical_v1", draftText: corruptedText, withLexical: true},
		{name: "slash_skill_prefix_text", draftText: slashSkillText, withLexical: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := setupIsolatedDraftEnv(t)

			putBody := map[string]any{
				"scopeKey": reproProjScope,
				"baseRev":  0,
				"deviceId": "desk-repro",
				"text":     tc.draftText,
			}
			if tc.withLexical {
				putBody["richText"] = map[string]any{
					"format":      "lexical-v1",
					"payloadJson": lexicalPayloadJSON,
				}
			}
			if rec := doDraftPut(t, p, putBody); rec.Code != http.StatusOK {
				t.Fatalf("PUT repro draft failed: %d %s", rec.Code, rec.Body.String())
			}

			// Seed negative-control drafts that MUST NEVER be collateral-cleared:
			_ = doDraftPut(t, p, map[string]any{
				"scopeKey": otherProjScope,
				"baseRev":  0,
				"deviceId": "desk-repro",
				"text":     "@contextScopeItemMention 另一个项目里完全无关的待发草稿",
			})
			// Tiny 2-char draft ("预览") that even appears as a substring inside pureBodyText!
			_ = doDraftPut(t, p, map[string]any{
				"scopeKey": tinySubScope,
				"baseRev":  0,
				"deviceId": "desk-repro",
				"text":     "预览",
			})
			_ = doDraftPut(t, p, map[string]any{
				"scopeKey": tinyNoMatch,
				"baseRev":  0,
				"deviceId": "desk-repro",
				"text":     "无关",
			})

			truncatedPayload := buildTruncated64KBFrame(t, reproCid, pureBodyText)
			p.MarkDraftSentFromPayload(reproCid, truncatedPayload, reproProjScope)

			draftsMu.Lock()
			reproDraft := cloneDraft(draftsStore[reproProjScope])
			convDraft := cloneDraft(draftsStore["conv:"+reproCid])
			otherDraft := cloneDraft(draftsStore[otherProjScope])
			tinySubDraft := cloneDraft(draftsStore[tinySubScope])
			tinyNoMatchDraft := cloneDraft(draftsStore[tinyNoMatch])
			draftsMu.Unlock()

			if convDraft == nil || !convDraft.Deleted || convDraft.DeletedReason != "sent" {
				t.Fatalf("expected conv:%s tombstoned as sent, got %+v", reproCid, convDraft)
			}
			if reproDraft == nil || !reproDraft.Deleted || reproDraft.DeletedReason != "sent" {
				t.Fatalf("expected %s tombstoned as sent, got %+v", reproProjScope, reproDraft)
			}
			if otherDraft == nil || otherDraft.Deleted {
				t.Fatalf("unrelated project draft must NOT be cleared, got %+v", otherDraft)
			}
			if tinySubDraft == nil || tinySubDraft.Deleted {
				t.Fatalf("short 2-char draft ('预览') must NOT be falsely matched by substring, got %+v", tinySubDraft)
			}
			if tinyNoMatchDraft == nil || tinyNoMatchDraft.Deleted {
				t.Fatalf("short 2-char non-matching draft must NOT be cleared, got %+v", tinyNoMatchDraft)
			}
		})
	}

	t.Run("cachedUserText_fallback_matches_leading_mention_and_slash_drafts", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const (
			cachedCid       = "91ab23cd-45ef-4678-9abc-def012345678"
			cachedProjScope = "new:project:cached-fallback-proj"
			otherScope      = "new:project:cached-unrelated-proj"
			tinyScope       = "new:project:cached-tiny-proj"
		)

		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": cachedProjScope,
			"baseRev":  0,
			"deviceId": "desk-cached",
			"text":     "@contextScopeItemMention /gemini-app " + pureBodyText,
		})
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": otherScope,
			"baseRev":  0,
			"deviceId": "desk-cached",
			"text":     "/gemini-app 完全不相关的另一段需求描述",
		})
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": tinyScope,
			"baseRev":  0,
			"deviceId": "desk-cached",
			"text":     "图标",
		})

		// Seed defaultTrajCache via JSON roundtrip so exact struct fields match upstreamTrajectoryResp.
		rawTraj, err := json.Marshal(map[string]any{
			"status": "CASCADE_RUN_STATUS_RUNNING",
			"trajectory": map[string]any{
				"steps": []map[string]any{
					{
						"type": "CORTEX_STEP_TYPE_USER_INPUT",
						"userInput": map[string]any{
							"items": []map[string]any{
								{"text": pureBodyText},
							},
						},
					},
				},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		var parsedTraj upstreamTrajectoryResp
		if err := json.Unmarshal(rawTraj, &parsedTraj); err != nil {
			t.Fatal(err)
		}
		defaultTrajCache.trajCacheMu.Lock()
		defaultTrajCache.trajCache[cachedCid] = &trajectoryCacheEntry{
			fetchedAt: time.Now(),
			data:      &parsedTraj,
		}
		defaultTrajCache.trajCacheMu.Unlock()
		t.Cleanup(func() { ClearTrajectoryCache(cachedCid) })

		// Call MarkDraftSent WITHOUT payload so cachedUserText fallback is exercised.
		p.MarkDraftSent(cachedCid, cachedProjScope)

		draftsMu.Lock()
		matchedDraft := cloneDraft(draftsStore[cachedProjScope])
		unrelatedDraft := cloneDraft(draftsStore[otherScope])
		tinyDraft := cloneDraft(draftsStore[tinyScope])
		draftsMu.Unlock()

		if matchedDraft == nil || !matchedDraft.Deleted || matchedDraft.DeletedReason != "sent" {
			t.Fatalf("expected cachedUserText fallback to tombstone %s as sent, got %+v", cachedProjScope, matchedDraft)
		}
		if unrelatedDraft == nil || unrelatedDraft.Deleted {
			t.Fatalf("unrelated draft must NOT be cleared via cachedUserText, got %+v", unrelatedDraft)
		}
		if tinyDraft == nil || tinyDraft.Deleted {
			t.Fatalf("tiny 2-char draft must NOT be cleared via cachedUserText, got %+v", tinyDraft)
		}
	})
}

func seedTestDraftAt(t *testing.T, scopeKey, text string, rev uint64, updatedAt time.Time) {
	t.Helper()
	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	if rev > draftsGlobalRev {
		draftsGlobalRev = rev
	} else {
		draftsGlobalRev++
	}
	draftsStore[scopeKey] = &RoamingDraft{
		ScopeKey:             scopeKey,
		Rev:                  rev,
		GlobalRev:            draftsGlobalRev,
		Text:                 text,
		TextHash:             hashDraftText(text),
		UpdatedAtMs:          updatedAt.UnixMilli(),
		UpdatedByDeviceID:    "desk-web",
		UpdatedByDeviceLabel: "Desktop Web",
		Deleted:              false,
	}
	if err := persistDraftsLocked(); err != nil {
		draftsMu.Unlock()
		t.Fatalf("persistDraftsLocked: %v", err)
	}
	draftsMu.Unlock()
}

func TestReconcileDrafts_WithSummariesAndTaskTimings(t *testing.T) {
	t.Run("real_world_repro_1381ddd0_native_desktop_send_and_idempotency", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "1381ddd0-368d-4c98-97a0-9453a8e238b7"
		scope := "conv:" + cid

		draftAt, err := time.Parse(time.RFC3339Nano, "2026-12-19T13:09:40.911Z")
		if err != nil {
			t.Fatal(err)
		}
		seedTestDraftAt(t, scope, "继续发版", 118, draftAt)

		var events []DraftChangeEvent
		SetHubDraftChangeSink(func(ev DraftChangeEvent) {
			events = append(events, ev)
		})
		t.Cleanup(func() { SetHubDraftChangeSink(nil) })

		summaries := map[string]map[string]interface{}{
			cid: {
				"lastUserInputTime": "2026-12-19T13:10:25Z",
				"lastModifiedTime":  "2026-12-19T13:32:19Z",
				"completedTime":     "2026-12-19T13:32:19Z",
				"status":            "CASCADE_RUN_STATUS_IDLE",
			},
		}

		n := p.ReconcileDraftsWithSummaries(summaries)
		if n != 1 {
			t.Fatalf("ReconcileDraftsWithSummaries count = %d, want 1", n)
		}

		draftsMu.RLock()
		d := cloneDraft(draftsStore[scope])
		gRev1 := draftsGlobalRev
		draftsMu.RUnlock()

		if d == nil || !d.Deleted || d.DeletedReason != "sent" || d.Rev != 119 || d.Text != "" || d.UpdatedByDeviceID != "gateway" {
			t.Fatalf("unexpected reconciled tombstone: %+v", d)
		}
		if len(events) != 1 || events[0].ScopeKey != scope || !events[0].Deleted || events[0].DeletedReason != "sent" || events[0].Rev != 119 {
			t.Fatalf("expected 1 drafts_changed sent event, got %+v", events)
		}

		// Second call with identical summaries must be strictly idempotent (no rev bump, no extra broadcast).
		if n2 := p.ReconcileDraftsWithSummaries(summaries); n2 != 0 {
			t.Fatalf("second ReconcileDraftsWithSummaries count = %d, want 0", n2)
		}
		draftsMu.RLock()
		d2 := cloneDraft(draftsStore[scope])
		gRev2 := draftsGlobalRev
		draftsMu.RUnlock()
		if d2.Rev != 119 || gRev2 != gRev1 || len(events) != 1 {
			t.Fatalf("expected idempotent state (rev=119, globalRev=%d, events=1), got rev=%d globalRev=%d events=%d", gRev1, d2.Rev, gRev2, len(events))
		}
	})

	t.Run("guard_1_next_turn_draft_preserved_despite_newer_lastModifiedTime_and_completedTime", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "guard-next-turn-cid"
		scope := "conv:" + cid

		draftAt, _ := time.Parse(time.RFC3339, "2026-12-19T13:15:00Z")
		seedTestDraftAt(t, scope, "AI 运行期间提前写好的下一轮草稿", 3, draftAt)

		summaries := map[string]map[string]interface{}{
			cid: {
				"lastUserInputTime": "2026-12-19T13:10:25Z",
				"lastModifiedTime":  "2026-12-19T13:20:00Z",
				"completedTime":     "2026-12-19T13:20:00Z",
				"status":            "CASCADE_RUN_STATUS_IDLE",
			},
		}
		if n := p.ReconcileDraftsWithSummaries(summaries); n != 0 {
			t.Fatalf("expected 0 drafts reconciled, got %d", n)
		}
		draftsMu.RLock()
		d := cloneDraft(draftsStore[scope])
		draftsMu.RUnlock()
		if d == nil || d.Deleted || d.Rev != 3 || d.Text != "AI 运行期间提前写好的下一轮草稿" {
			t.Fatalf("next-turn draft was wrongly mutated: %+v", d)
		}
	})

	t.Run("guard_2_clock_jitter_2000ms_grace_window", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "guard-grace-window-cid"
		scope := "conv:" + cid

		t0 := time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC)
		seedTestDraftAt(t, scope, "边界抖动测试草稿", 5, t0)

		// +1500ms within 2000ms grace -> must NOT reconcile
		if n := p.ReconcileDraftsWithSummaries(map[string]map[string]interface{}{
			cid: {"lastUserInputTime": t0.Add(1500 * time.Millisecond).Format(time.RFC3339Nano)},
		}); n != 0 {
			t.Fatalf("+1500ms should NOT reconcile, got %d", n)
		}
		// Exact +2000ms boundary -> strict '>' requires > UpdatedAtMs + 2000ms, so must NOT reconcile
		if n := p.ReconcileDraftsWithSummaries(map[string]map[string]interface{}{
			cid: {"lastUserInputTime": t0.Add(2000 * time.Millisecond).Format(time.RFC3339Nano)},
		}); n != 0 {
			t.Fatalf("+2000ms exact boundary should NOT reconcile, got %d", n)
		}
		draftsMu.RLock()
		if draftsStore[scope].Deleted {
			draftsMu.RUnlock()
			t.Fatalf("draft should still be active at +2000ms")
		}
		draftsMu.RUnlock()

		// +2500ms (> 2000ms grace) -> MUST reconcile as sent
		if n := p.ReconcileDraftsWithSummaries(map[string]map[string]interface{}{
			cid: {"lastUserInputTime": t0.Add(2500 * time.Millisecond).Format(time.RFC3339Nano)},
		}); n != 1 {
			t.Fatalf("+2500ms MUST reconcile 1 draft, got %d", n)
		}
		draftsMu.RLock()
		d := cloneDraft(draftsStore[scope])
		draftsMu.RUnlock()
		if d == nil || !d.Deleted || d.DeletedReason != "sent" || d.Rev != 6 {
			t.Fatalf("expected sent tombstone at rev=6, got %+v", d)
		}
	})

	t.Run("guard_3_reopened_completed_session_new_draft_preserved", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "guard-reopen-cid"
		scope := "conv:" + cid

		draftAt, _ := time.Parse(time.RFC3339, "2026-12-19T14:00:00Z")
		seedTestDraftAt(t, scope, "完成后重新打开会话输入的新草稿", 2, draftAt)

		if n := p.ReconcileDraftsWithSummaries(map[string]map[string]interface{}{
			cid: {
				"lastUserInputTime": "2026-12-19T13:10:25Z",
				"lastModifiedTime":  "2026-12-19T13:32:19Z",
				"status":            "CASCADE_RUN_STATUS_IDLE",
			},
		}); n != 0 {
			t.Fatalf("expected 0 reconciled for post-completion draft, got %d", n)
		}
		draftsMu.RLock()
		d := cloneDraft(draftsStore[scope])
		draftsMu.RUnlock()
		if d == nil || d.Deleted || d.Text != "完成后重新打开会话输入的新草稿" {
			t.Fatalf("post-completion draft must remain intact: %+v", d)
		}
	})

	t.Run("guard_4_new_home_and_new_project_drafts_untouched", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		t0 := time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC)
		seedTestDraftAt(t, "new:home", "首页新对话草稿", 1, t0)
		seedTestDraftAt(t, "new:project:open-box", "项目新对话草稿", 1, t0)
		seedTestDraftAt(t, "session:temp-1", "临时会话草稿", 1, t0)
		seedTestDraftAt(t, "conv:stale-conv-1", "已通过原生端发出的会话草稿", 1, t0)

		n := p.ReconcileDraftsWithSummaries(map[string]map[string]interface{}{
			"stale-conv-1": {"lastUserInputTime": t0.Add(30 * time.Second).Format(time.RFC3339Nano)},
		})
		if n != 1 {
			t.Fatalf("expected only 1 conv:* draft reconciled, got %d", n)
		}
		draftsMu.RLock()
		home := cloneDraft(draftsStore["new:home"])
		proj := cloneDraft(draftsStore["new:project:open-box"])
		sess := cloneDraft(draftsStore["session:temp-1"])
		conv := cloneDraft(draftsStore["conv:stale-conv-1"])
		draftsMu.RUnlock()

		if home == nil || home.Deleted || proj == nil || proj.Deleted || sess == nil || sess.Deleted {
			t.Fatalf("non-conv drafts must never be touched: home=%+v proj=%+v sess=%+v", home, proj, sess)
		}
		if conv == nil || !conv.Deleted || conv.DeletedReason != "sent" {
			t.Fatalf("expected conv:stale-conv-1 tombstoned as sent, got %+v", conv)
		}
	})

	t.Run("orphan_deleted_cascade_marked_cleared", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "deleted-orphan-cascade-1"
		scope := "conv:" + cid

		seedTestDraftAt(t, scope, "孤儿会话残留草稿", 4, time.Now().Add(-1*time.Minute))
		RecordDeletedCascade(cid)
		t.Cleanup(func() { RemoveDeletedCascadeTombstone(cid) })

		// Even with empty summaries, deleted cascade tombstone must clean up conv:<cid> as "cleared".
		if n := p.ReconcileDraftsWithSummaries(nil); n != 1 {
			t.Fatalf("expected 1 orphan draft reconciled, got %d", n)
		}
		draftsMu.RLock()
		d := cloneDraft(draftsStore[scope])
		draftsMu.RUnlock()
		if d == nil || !d.Deleted || d.DeletedReason != "cleared" || d.Rev != 5 {
			t.Fatalf("expected cleared tombstone at rev=5, got %+v", d)
		}
	})

	t.Run("GET_api_v1_drafts_live_reconcile_from_taskTimingRecords", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const (
			staleCID = "live-get-stale-cid"
			freshCID = "live-get-fresh-cid"
		)
		t0 := time.Date(2026, 12, 19, 13, 9, 40, 0, time.UTC)
		seedTestDraftAt(t, "conv:"+staleCID, "已被桌面端发送的旧草稿", 7, t0)
		seedTestDraftAt(t, "conv:"+freshCID, "发送后新编辑的有效草稿", 2, t0.Add(2*time.Minute))

		// Populate taskTimingRecords directly (simulating prior summary/user submit observation before opening drafts box).
		recordUserSubmitTime(staleCID, t0.Add(45*time.Second))
		recordUserSubmitTime(freshCID, t0.Add(45*time.Second))

		// 1. Standard GET /api/v1/drafts triggers reconcileDraftsFromTaskTimings() immediately.
		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/drafts", nil)
		getRec := httptest.NewRecorder()
		p.HandleDrafts(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/drafts status = %d: %s", getRec.Code, getRec.Body.String())
		}
		var listResp struct {
			GlobalRev uint64                   `json:"globalRev"`
			Drafts    map[string]*RoamingDraft `json:"drafts"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &listResp); err != nil {
			t.Fatal(err)
		}
		if _, exists := listResp.Drafts["conv:"+staleCID]; exists {
			t.Fatalf("expected stale draft excluded from active GET /api/v1/drafts, got %+v", listResp.Drafts["conv:"+staleCID])
		}
		if fresh := listResp.Drafts["conv:"+freshCID]; fresh == nil || fresh.Deleted || fresh.Text != "发送后新编辑的有效草稿" {
			t.Fatalf("expected fresh draft preserved in GET /api/v1/drafts, got %+v", fresh)
		}

		// 2. GET /api/v1/drafts?includeDeleted=1 exposes the sent tombstone.
		delReq := httptest.NewRequest(http.MethodGet, "/api/v1/drafts?includeDeleted=1", nil)
		delRec := httptest.NewRecorder()
		p.HandleDrafts(delRec, delReq)
		if delRec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/drafts?includeDeleted=1 status = %d", delRec.Code)
		}
		var delResp struct {
			Drafts map[string]*RoamingDraft `json:"drafts"`
		}
		if err := json.Unmarshal(delRec.Body.Bytes(), &delResp); err != nil {
			t.Fatal(err)
		}
		tomb := delResp.Drafts["conv:"+staleCID]
		if tomb == nil || !tomb.Deleted || tomb.DeletedReason != "sent" || tomb.Rev != 8 {
			t.Fatalf("expected sent tombstone at rev=8 in includeDeleted=1 response, got %+v", tomb)
		}
	})
}

func TestRoamingDrafts_TombstoneAndOutOfOrderPutNeverResurrects(t *testing.T) {
	t.Run("explicit_delete_tombstone_rejects_late_inflight_put", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		nowMs := time.Now().UnixMilli()

		// 1. Initial PUT creates new:home rev=1
		rec1 := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 600,
			"clientSeq":         4,
			"deviceId":          "desk-win-1",
			"deviceLabel":       "Desktop Web",
			"text":              "已经准备提交的首页任务提示词",
		})
		if rec1.Code != http.StatusOK {
			t.Fatalf("initial PUT status=%d body=%s", rec1.Code, rec1.Body.String())
		}

		// 2. Submit/delete arrives first -> creates rev=2 tombstone (reason=deleted)
		delURL := "/gateway/drafts?scopeKey=new%3Ahome&reason=deleted&baseRev=1&force=1&deviceId=desk-win-1&deviceLabel=Desktop+Web&clientTsMs=" +
			strings.TrimSpace(jsonNumberString(nowMs)) + "&clientSeq=6"
		delReq := httptest.NewRequest(http.MethodDelete, delURL, nil)
		delRec := httptest.NewRecorder()
		p.HandleDrafts(delRec, delReq)
		if delRec.Code != http.StatusOK {
			t.Fatalf("DELETE status=%d body=%s", delRec.Code, delRec.Body.String())
		}

		// 3. In-flight PUT issued 200ms BEFORE DELETE arrives late on server (stale baseRev=1, older clientSeq=5, older clientUpdatedAtMs)
		recLate := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"baseRev":           1,
			"clientUpdatedAtMs": nowMs - 200,
			"clientSeq":         5,
			"deviceId":          "desk-win-1",
			"deviceLabel":       "Desktop Web",
			"text":              "已经准备提交的首页任务提示词（防抖保存晚到包）",
		})
		if recLate.Code != http.StatusOK {
			t.Fatalf("late PUT status=%d body=%s", recLate.Code, recLate.Body.String())
		}
		var lateResp struct {
			Status string        `json:"status"`
			Draft  *RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(recLate.Body.Bytes(), &lateResp); err != nil {
			t.Fatal(err)
		}
		if lateResp.Status != "superseded_by_delete" || lateResp.Draft == nil || !lateResp.Draft.Deleted || lateResp.Draft.DeletedReason != "deleted" {
			t.Fatalf("expected superseded_by_delete tombstone, got %+v", lateResp)
		}

		// Active GET /gateway/drafts MUST NOT list resurrected new:home!
		getReq := httptest.NewRequest(http.MethodGet, "/gateway/drafts", nil)
		getRec := httptest.NewRecorder()
		p.HandleDrafts(getRec, getReq)
		var listResp struct {
			Drafts map[string]*RoamingDraft `json:"drafts"`
		}
		_ = json.Unmarshal(getRec.Body.Bytes(), &listResp)
		if d, exists := listResp.Drafts["new:home"]; exists {
			t.Fatalf("deleted new:home draft was resurrected: %+v", d)
		}

		// 4. Typing a genuinely new draft AFTER deletion (adopting rev=2 and newer clientUpdatedAtMs/clientSeq) succeeds cleanly
		recFresh := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"baseRev":           lateResp.Draft.Rev,
			"clientUpdatedAtMs": nowMs + 1500,
			"clientSeq":         7,
			"deviceId":          "desk-win-1",
			"deviceLabel":       "Desktop Web",
			"text":              "36分钟后全新输入的新任务草稿",
		})
		if recFresh.Code != http.StatusOK {
			t.Fatalf("fresh post-delete PUT status=%d body=%s", recFresh.Code, recFresh.Body.String())
		}
		var freshResp struct {
			Status string        `json:"status"`
			Draft  *RoamingDraft `json:"draft"`
		}
		_ = json.Unmarshal(recFresh.Body.Bytes(), &freshResp)
		if freshResp.Status != "ok" || freshResp.Draft == nil || freshResp.Draft.Deleted || freshResp.Draft.Text != "36分钟后全新输入的新任务草稿" {
			t.Fatalf("expected fresh active draft after delete tombstone, got %+v", freshResp)
		}
	})

	t.Run("reverse_order_race_send_before_initial_put_tombstones_late_new_home_put", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const (
			cid        = "a1b2c3d4-e5f6-4789-8abc-def012345678"
			promptText = "快速输入未满800ms防抖就直接按回车发送的新建对话任务"
		)

		// User submits within <800ms debounce so SendUserCascadeMessage completes on server
		// BEFORE any PUT /gateway/drafts for new:home ever existed!
		sendPayload, _ := json.Marshal(map[string]any{
			"cascadeId": cid,
			"items":     []map[string]any{{"text": promptText}},
		})
		sentBeforeMs := time.Now().UnixMilli()
		p.MarkDraftSentFromPayload(cid, sendPayload, "new:home")

		// Milliseconds later, a keepalive/focusout/route-leave PUT (baseRev=0) for new:home arrives late!
		recLate := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"baseRev":           0,
			"clientUpdatedAtMs": sentBeforeMs - 120,
			"clientSeq":         1,
			"deviceId":          "desk-win-pwa",
			"deviceLabel":       "Desktop Web",
			"text":              promptText,
		})
		if recLate.Code != http.StatusOK {
			t.Fatalf("reverse-race PUT status=%d body=%s", recLate.Code, recLate.Body.String())
		}
		var lateResp struct {
			Status string        `json:"status"`
			Draft  *RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(recLate.Body.Bytes(), &lateResp); err != nil {
			t.Fatal(err)
		}
		if lateResp.Status != "superseded_by_sent" || lateResp.Draft == nil || !lateResp.Draft.Deleted || lateResp.Draft.DeletedReason != "sent" {
			t.Fatalf("expected reverse-race PUT to be tombstoned as superseded_by_sent, got %+v", lateResp)
		}

		// Unrelated draft with DIFFERENT text arriving right after MUST NOT be collateral-tombstoned!
		recDifferent := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:project:another-proj",
			"baseRev":           0,
			"clientUpdatedAtMs": sentBeforeMs - 50,
			"clientSeq":         2,
			"deviceId":          "desk-win-pwa",
			"deviceLabel":       "Desktop Web",
			"text":              "完全不相关的另一个新建项目草稿内容",
		})
		var diffResp struct {
			Status string        `json:"status"`
			Draft  *RoamingDraft `json:"draft"`
		}
		_ = json.Unmarshal(recDifferent.Body.Bytes(), &diffResp)
		if diffResp.Status != "ok" || diffResp.Draft == nil || diffResp.Draft.Deleted {
			t.Fatalf("unrelated draft must NOT match recentSentDrafts ledger, got %+v", diffResp)
		}
	})

	t.Run("same_device_monotonic_client_seq_ignores_out_of_order_put", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		nowMs := time.Now().UnixMilli()

		// Newer seq=10 arrives first
		recNewer := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs,
			"clientSeq":         10,
			"deviceId":          "desk-seq-1",
			"deviceLabel":       "Desktop Web",
			"text":              "最新版本草稿全文 ABCDEF",
		})
		if recNewer.Code != http.StatusOK {
			t.Fatalf("newer PUT failed: %d", recNewer.Code)
		}

		// Older seq=9 arrives later over the network -> must NOT overwrite seq=10!
		recOlder := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 180,
			"clientSeq":         9,
			"deviceId":          "desk-seq-1",
			"deviceLabel":       "Desktop Web",
			"text":              "旧版本草稿 ABC",
		})
		if recOlder.Code != http.StatusOK {
			t.Fatalf("older PUT status=%d", recOlder.Code)
		}
		draftsMu.RLock()
		cur := cloneDraft(draftsStore["new:home"])
		draftsMu.RUnlock()
		if cur == nil || cur.Text != "最新版本草稿全文 ABCDEF" || cur.ClientSeq != 10 {
			t.Fatalf("expected seq=10 draft preserved against out-of-order seq=9, got %+v", cur)
		}
	})
}

func jsonNumberString(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestHandleSendUserCascadeMessage_RequiresDraftProvenance(t *testing.T) {
	mockUpstreamOK := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	t.Run("http_json_without_provenance_preserves_even_matching_home_and_conv", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const (
			newCid     = "f1e2d3c4-b5a6-4987-8765-43210fedcba9"
			otherConvA = "11111111-aaaa-4bbb-8ccc-222222222222"
			draftText  = "彻底排查跨端草稿箱新建对话残留问题\n补充前后端纵深防御与回归单测"
			// Upstream Lexical serializer often emits "\n\n" between paragraphs while plain text has "\n"
			sentWireText = "  彻底排查跨端草稿箱新建对话残留问题\n\n补充前后端纵深防御与回归单测  "
		)

		// Seed matching new:home, conv:<newCid>, unrelated conv:A, and unrelated new:project:*
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "new:home", "baseRev": 0, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
			"text": draftText,
		})
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "conv:" + newCid, "baseRev": 0, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
			"text": draftText,
		})
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "conv:" + otherConvA, "baseRev": 0, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
			"text": "对话 A 里写了一半没发的草稿",
		})
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "new:project:unrelated-proj", "baseRev": 0, "deviceId": "desk-1", "deviceLabel": "Desktop Web",
			"text": "另一个项目下未提交的新建草稿",
		})

		// SendUserCascadeMessage WITHOUT draftScopeKey (simulating native/E2EE/early-fetch send)
		reqBody, _ := json.Marshal(map[string]any{
			"cascadeId": newCid,
			"items":     []map[string]any{{"text": sentWireText}},
		})
		req := httptest.NewRequest(
			http.MethodPost,
			"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			bytes.NewReader(reqBody),
		)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		p.handleSendUserCascadeMessage(rec, req, mockUpstreamOK, req.URL.Path, 0, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("handleSendUserCascadeMessage status=%d body=%s", rec.Code, rec.Body.String())
		}

		draftsMu.RLock()
		home := cloneDraft(draftsStore["new:home"])
		convNew := cloneDraft(draftsStore["conv:"+newCid])
		convA := cloneDraft(draftsStore["conv:"+otherConvA])
		projOther := cloneDraft(draftsStore["new:project:unrelated-proj"])
		draftsMu.RUnlock()

		if home == nil || home.Deleted || home.Rev != 1 || home.Text != draftText {
			t.Fatalf("legacy request changed home draft, got %+v", home)
		}
		if convNew == nil || convNew.Deleted || convNew.Rev != 1 || convNew.Text != draftText {
			t.Fatalf("legacy request changed conv:%s, got %+v", newCid, convNew)
		}
		if convA == nil || convA.Deleted || convA.Text != "对话 A 里写了一半没发的草稿" {
			t.Fatalf("unrelated conv:A draft must NOT be touched, got %+v", convA)
		}
		if projOther == nil || projOther.Deleted || projOther.Text != "另一个项目下未提交的新建草稿" {
			t.Fatalf("unrelated new:project draft must NOT be touched, got %+v", projOther)
		}
	})

	t.Run("sending_in_conv_B_never_clears_modified_different_new_home_draft", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const convB = "bbbbbbbb-2222-4333-8444-cccccccccccc"

		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "new:home", "baseRev": 0, "deviceId": "desk-1",
			"text": "用户在首页重新改写的一份完全不同的新任务草稿",
		})
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "conv:" + convB, "baseRev": 0, "deviceId": "desk-1", "writerId": "writer-desk",
			"text": "在对话 B 中准备回复的消息",
		})

		reqBody, _ := json.Marshal(map[string]any{
			"cascadeId": convB,
			"items":     []map[string]any{{"text": "在对话 B 中准备回复的消息"}},
		})
		req := httptest.NewRequest(
			http.MethodPost,
			"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			bytes.NewReader(reqBody),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderMgyDraftBaseRev, "1")
		req.Header.Set(HeaderMgyDraftOriginWriter, "writer-desk")
		req.Header.Set("Connect-Protocol-Version", "1")
		rec := httptest.NewRecorder()
		p.handleSendUserCascadeMessage(rec, req, mockUpstreamOK, req.URL.Path, 0, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d", rec.Code)
		}

		draftsMu.RLock()
		home := cloneDraft(draftsStore["new:home"])
		bDraft := cloneDraft(draftsStore["conv:"+convB])
		draftsMu.RUnlock()

		if bDraft == nil || !bDraft.Deleted || bDraft.DeletedReason != "sent" {
			t.Fatalf("expected conv:B draft cleared as sent, got %+v", bDraft)
		}
		if home == nil || home.Deleted || home.Text != "用户在首页重新改写的一份完全不同的新任务草稿" {
			t.Fatalf("different new:home draft must NEVER be cleared when sending in conv:B, got %+v", home)
		}
	})

	t.Run("binary_send_without_proof_preserves_home_and_explicit_local_mark_clears_it", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const (
			binCid  = "99998888-7777-4666-8555-444433332222"
			binText = "通过二进制 Connect-RPC Protobuf 发送的首页新建任务"
		)
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "new:home", "baseRev": 0, "deviceId": "desk-bin",
			"text": binText,
		})

		// Binary Protobuf wire frame: [field 1 string cascadeId][field 2 nested string binText]
		var protoFrame []byte
		protoFrame = append(protoFrame, 0x0a, byte(len(binCid)))
		protoFrame = append(protoFrame, []byte(binCid)...)
		protoFrame = append(protoFrame, 0x12, byte(len(binText)+2), 0x0a, byte(len(binText)))
		protoFrame = append(protoFrame, []byte(binText)...)

		req := httptest.NewRequest(
			http.MethodPost,
			"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			bytes.NewReader(protoFrame),
		)
		req.Header.Set("Content-Type", "application/proto")
		rec := httptest.NewRecorder()
		p.handleSendUserCascadeMessage(rec, req, mockUpstreamOK, req.URL.Path, 0, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("binary handleSendUserCascadeMessage status=%d", rec.Code)
		}

		draftsMu.RLock()
		homeAfterBin := cloneDraft(draftsStore["new:home"])
		convAfterBin := cloneDraft(draftsStore["conv:"+binCid])
		draftsMu.RUnlock()
		if homeAfterBin == nil || homeAfterBin.Deleted || homeAfterBin.Rev != 1 || homeAfterBin.Text != binText {
			t.Fatalf("legacy binary request changed new:home, got %+v", homeAfterBin)
		}
		if convAfterBin != nil {
			t.Fatalf("legacy binary request invented a tombstone for conv:%s, got %+v", binCid, convAfterBin)
		}

		// Connect-WebSocket JSON envelope carrying base64 "data" field (must extract inner cascadeId, NOT streamId!)
		const (
			streamUUID = "11111111-2222-4333-8444-555555555555"
			b64Cid     = "deadbeef-cafe-4bab-8bad-f00d12345678"
			b64Prompt  = "通过 Connect-WebSocket base64 data 信封发送的新建对话任务"
		)
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": "new:home", "baseRev": homeAfterBin.Rev, "deviceId": "desk-ws-b64",
			"text": b64Prompt,
		})
		innerJSON, _ := json.Marshal(map[string]any{
			"cascadeId": b64Cid,
			"items":     []map[string]any{{"text": b64Prompt}},
		})
		wsEnv, _ := json.Marshal(map[string]any{
			"streamId":  streamUUID,
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			"data":      base64.StdEncoding.EncodeToString(innerJSON),
		})
		gotCID := extractCascadeIDFromBinaryBody(wsEnv)
		if gotCID != b64Cid {
			t.Fatalf("extractCascadeIDFromBinaryBody(base64 data env) = %q, want %q (must NOT return streamId %q)", gotCID, b64Cid, streamUUID)
		}
		p.MarkDraftSentFromPayload(gotCID, wsEnv, "new:home")

		draftsMu.RLock()
		homeAfterB64 := cloneDraft(draftsStore["new:home"])
		convAfterB64 := cloneDraft(draftsStore["conv:"+b64Cid])
		draftsMu.RUnlock()
		if homeAfterB64 == nil || !homeAfterB64.Deleted || homeAfterB64.DeletedReason != "sent" {
			t.Fatalf("expected base64 Connect-WS SendUserCascadeMessage to tombstone new:home, got %+v", homeAfterB64)
		}
		if convAfterB64 == nil || !convAfterB64.Deleted || convAfterB64.DeletedReason != "sent" {
			t.Fatalf("expected base64 Connect-WS SendUserCascadeMessage to tombstone conv:%s, got %+v", b64Cid, convAfterB64)
		}
	})
}

func TestRoamingDrafts_ZombieResurrectionGuards(t *testing.T) {
	if draftTombstoneTTL < 90*24*time.Hour {
		t.Fatalf("draftTombstoneTTL = %v, want >= 90d so stale browsers cannot resurrect after 7 days", draftTombstoneTTL)
	}

	t.Run("rejects_stale_attachment_only_rev1_put_predating_last_user_input", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "5dda4730-3adb-4a44-83a3-fce78e84e69c"
		scope := "conv:" + cid
		attAdded := time.Date(2026, 12, 25, 4, 1, 49, 0, time.UTC)
		lastInput := time.Date(2026, 12, 25, 4, 2, 25, 0, time.UTC)
		recordUserSubmitTime(cid, lastInput)

		rec := doDraftPut(t, p, map[string]any{
			"scopeKey":    scope,
			"baseRev":     0,
			"deviceId":    "desk-zombie-att",
			"writerId":    "w-zombie-att",
			"deviceLabel": "Desktop Web",
			"text":        "",
			"attachments": []map[string]any{{
				"attachmentId": "78fc12b4dffb06be",
				"kind":         "image",
				"filename":     "PixPin_2026-12-25_12-01-29.png",
				"mimeType":     "image/png",
				"sizeBytes":    413254,
				"addedAtMs":    attAdded.UnixMilli(),
			}},
		})
		var resp struct {
			Status string        `json:"status"`
			Draft  *RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Status != "superseded_by_sent" || resp.Draft == nil || !resp.Draft.Deleted || resp.Draft.DeletedReason != "sent" {
			t.Fatalf("expected superseded_by_sent tombstone for stale pre-send attachment PUT, got %+v", resp)
		}
	})

	t.Run("reconciles_existing_rev1_zombie_attachment_draft_with_writer_id", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "d4611292-7285-40d5-8f6d-52ddc5e9a343"
		scope := "conv:" + cid
		attAdded := time.Date(2026, 12, 24, 14, 44, 27, 0, time.UTC)
		lastInput := time.Date(2026, 12, 24, 14, 44, 36, 0, time.UTC)
		resurrectedAt := time.Date(2026, 12, 31, 15, 17, 41, 0, time.UTC)

		draftsMu.Lock()
		ensureDraftsLoadedLocked()
		draftsGlobalRev++
		draftsStore[scope] = &RoamingDraft{
			ScopeKey:          scope,
			Rev:               1,
			GlobalRev:         draftsGlobalRev,
			Text:              "",
			TextHash:          hashDraftText(""),
			UpdatedAtMs:       resurrectedAt.UnixMilli(),
			UpdatedByDeviceID: "desk-zombie",
			UpdatedByWriterID: "w-zombie",
			Attachments: []DraftAttachment{{
				AttachmentID: "a919365a5a7627a1",
				Kind:         "image",
				Filename:     "PixPin_2026-12-24_22-44-24.png",
				MimeType:     "image/png",
				AddedAtMs:    attAdded.UnixMilli(),
			}},
		}
		_ = persistDraftsLocked()
		draftsMu.Unlock()

		recordUserSubmitTime(cid, lastInput)

		getReq := httptest.NewRequest(http.MethodGet, "/gateway/drafts", nil)
		getRec := httptest.NewRecorder()
		p.HandleDrafts(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET /gateway/drafts status = %d: %s", getRec.Code, getRec.Body.String())
		}
		var listResp struct {
			Drafts map[string]*RoamingDraft `json:"drafts"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &listResp); err != nil {
			t.Fatal(err)
		}
		if _, exists := listResp.Drafts[scope]; exists {
			t.Fatalf("expected resurrected rev=1 pre-send attachment draft to be reconciled on GET /gateway/drafts, got %+v", listResp.Drafts[scope])
		}
	})

	t.Run("rejects_rev1_put_for_deleted_cascade", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		const cid = "deleted-zombie-cascade-cid"
		RecordDeletedCascade(cid)
		t.Cleanup(func() { RemoveDeletedCascadeTombstone(cid) })

		rec := doDraftPut(t, p, map[string]any{
			"scopeKey": "conv:" + cid,
			"baseRev":  0,
			"deviceId": "desk-old-tab",
			"text":     "已删除会话里的幽灵草稿",
		})
		var resp struct {
			Status string        `json:"status"`
			Draft  *RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Status != "superseded_by_delete" || resp.Draft == nil || !resp.Draft.Deleted || resp.Draft.DeletedReason != "cleared" {
			t.Fatalf("expected superseded_by_delete for deleted cascade PUT, got %+v", resp)
		}
	})
}
