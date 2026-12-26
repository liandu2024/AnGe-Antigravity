package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func reloadDraftOnNode(t *testing.T, p *Proxy, scope, node string) *RoamingDraft {
	t.Helper()
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()
	rec := httptest.NewRecorder()
	q := url.Values{"scopeKey": {scope}, "nodeId": {node}, "includeDeleted": {"1"}}
	p.HandleDrafts(rec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?"+q.Encode(), nil))
	var out struct {
		Draft *RoamingDraft `json:"draft"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Draft == nil || out.Draft.NodeID != node {
		t.Fatalf("load %s on %s: %d %s", scope, node, rec.Code, rec.Body.String())
	}
	return out.Draft
}

func TestDraftSentDeleteRequiresOriginalNodeRevisionAndFiles(t *testing.T) {
	p := r4TestEnv(t)
	const scope = "conv:r5-delete"
	const att = "1111111111111111"
	for _, node := range []string{"A", "B"} {
		seed := r4PutDraft(t, p, scope, "writer", 0, 1, "same", map[string]any{
			"nodeId":      node,
			"attachments": []map[string]any{{"attachmentId": att, "filename": "image.png", "kind": "image", "mimeType": "image/png", "nodeId": node}},
		})
		if seed.Code != http.StatusOK {
			t.Fatal(seed.Body.String())
		}
	}
	q := url.Values{"scopeKey": {scope}, "originNodeId": {"A"}, "nodeId": {"B"}, "reason": {"sent"}, "baseRev": {"1"},
		"originWriterId": {"writer"}, "sentTextHash": {hashDraftText("same")}, "sentAttachmentIds": {att}}
	for _, field := range []string{"nodeId", "baseRev", "sentAttachmentIds", "originWriterId", "sentTextHash"} {
		if field != "nodeId" {
			q.Set("nodeId", "A")
		}
		original := q.Get(field)
		if field != "nodeId" {
			q.Del(field)
		}
		if rec := doDraftDelete(t, p, q.Encode()); rec.Code != http.StatusConflict {
			t.Fatalf("invalid %s should conflict: %d %s", field, rec.Code, rec.Body.String())
		}
		if d := reloadDraftOnNode(t, p, scope, q.Get("nodeId")); d.Rev != 1 || d.Deleted || d.Text != "same" || len(d.Attachments) != 1 || d.Attachments[0].AttachmentID != att {
			t.Fatalf("invalid %s changed persisted draft: %+v", field, d)
		}
		q.Set(field, original)
	}
	if rec := doDraftDelete(t, p, q.Encode()); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if d := reloadDraftOnNode(t, p, scope, "A"); !d.Deleted || d.Rev != 2 || d.DeletedReason != "sent" {
		t.Fatalf("valid proof did not clear A: %+v", d)
	}
	if d := reloadDraftOnNode(t, p, scope, "B"); d.Deleted || d.Rev != 1 || d.Text != "same" || len(d.Attachments) != 1 {
		t.Fatalf("B changed: %+v", d)
	}
}

func TestLegacyDraftDeleteNeverGuessesRevision(t *testing.T) {
	p := r4TestEnv(t)
	const scope = "conv:r5-legacy"
	for rev, text := range []string{"first", "second", "third"} {
		if rec := r4PutDraft(t, p, scope, "writer", rev, rev+1, text, nil); rec.Code != http.StatusOK {
			t.Fatal(rec.Body.String())
		}
		for _, extra := range []string{"", "&deviceId=writer&force=1"} {
			rec := doDraftDelete(t, p, "scopeKey="+scope+extra)
			if rec.Code != http.StatusConflict {
				t.Fatalf("rev %d delete %s: %d %s", rev+1, extra, rec.Code, rec.Body.String())
			}
		}
		r4AssertLiveDraftAcrossReads(t, p, scope, uint64(rev+1), text)
	}
}

func TestDraftSendDoesNotInferMissingProofFromPayload(t *testing.T) {
	p := r4TestEnv(t)
	const scope = "conv:r5-identity"
	const text = "same text"
	if rec := r4PutDraft(t, p, scope, "W", 0, 1, text, map[string]any{
		"attachments": []map[string]any{{"attachmentId": "1111111111111111", "filename": "B.png", "kind": "image", "mimeType": "image/png"}},
	}); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	const wire = `{"items":[{"text":"same text"}],"attachments":[{"id":"1111111111111111"}]}`
	for _, tc := range []struct {
		node, writer string
		rev          uint64
		payload      string
	}{
		{"A", "W", 1, wire},
		{"", "", 1, wire},
		{"", "W", 0, wire},
		{"", "W", 1, `{"items":[{"text":"same text"}],"attachments":[{"id":"2222222222222222"}]}`},
		{"", "W", 1, `{"items":[{"text":"another edit"}],"attachments":[{"id":"1111111111111111"}]}`},
	} {
		snap := p.CapturePreSendDraftSnapshotForNode(tc.node, "r5-identity", "", false, tc.rev, tc.rev > 0, tc.writer)
		p.MarkDraftSentConditional(snap, []byte(tc.payload))
		if d := reloadDraftOnNode(t, p, scope, ""); d.Deleted || d.Rev != 1 || d.Text != text || len(d.Attachments) != 1 || d.Attachments[0].AttachmentID != "1111111111111111" {
			t.Fatalf("%+v changed draft: %+v", tc, d)
		}
	}
	snap := p.CapturePreSendDraftSnapshot("r5-identity", "", false, 1, true, "W")
	p.MarkDraftSentConditional(snap, []byte(wire))
	if d := reloadDraftOnNode(t, p, scope, ""); !d.Deleted || d.Rev != 2 || d.DeletedReason != "sent" {
		t.Fatalf("exact proof not applied: %+v", d)
	}
}

func TestSendReceiptRejectsAmbiguousSuccessWithoutRedelivery(t *testing.T) {
	for _, response := range []string{"<html>failed</html>", "null", `{"messageId":"x"}{"error":"failed"}`, `{"messageId":"x","ok":false}`, `{"code":13,"messageId":"x"}`, `{"success":false,"result":{"messageId":"x"}}`} {
		t.Run(response, func(t *testing.T) {
			p := r4TestEnv(t)
			const cid = "r5-receipt"
			if seed := r4PutDraft(t, p, "conv:"+cid, "writer", 0, 1, "hello", nil); seed.Code != http.StatusOK {
				t.Fatal(seed.Body.String())
			}
			hdr := map[string]string{HeaderMgyDraftBaseRev: "1", HeaderMgyDraftOriginWriter: "writer"}
			calls := 0
			for i := 0; i < 2; i++ {
				rec := r4SendMessage(t, p, cid, "hello", response, hdr, func() { calls++ })
				if got := rec.Header().Get(HeaderMgySendStatus); got != SendStatusUnknown {
					t.Fatalf("attempt %d status %q, body %s", i+1, got, rec.Body.String())
				}
			}
			if calls != 1 {
				t.Fatalf("sent %d times", calls)
			}
			r4AssertLiveDraftAcrossReads(t, p, "conv:"+cid, 1, "hello")
		})
	}
}

func TestLegacyDraftSurvivesLaterSendTimestamp(t *testing.T) {
	p := r4TestEnv(t)
	const cid = "untagged-late"
	const scope = "conv:" + cid
	seedTestDraftAt(t, scope, "unsent legacy edit", 7, time.Now().Add(-time.Minute))
	rec := r4SendMessage(t, p, cid, "unrelated send", `{"messageId":"ok"}`, nil, nil)
	if rec.Header().Get(HeaderMgySendStatus) != SendStatusAccepted {
		t.Fatal(rec.Body.String())
	}
	r4AssertLiveDraftAcrossReads(t, p, scope, 7, "unsent legacy edit")
	if n := p.ReconcileDraftsWithSummaries(map[string]map[string]any{cid: {"lastUserInputTime": time.Now().Format(time.RFC3339Nano)}}); n != 0 {
		t.Fatal("timestamp deleted an unproven draft")
	}
}

func TestSendProtoReplyRemainsBinaryOnReplay(t *testing.T) {
	p := r4TestEnv(t)
	const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	const cid = "11111111-2222-4333-8444-555555555555"
	calls := 0
	for _, expected := range []string{SendStatusAccepted, SendStatusReplayedAccepted} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("\x0a\x24"+cid+"\x12\x07\x0a\x05hello"))
		req.Header.Set("Content-Type", "application/proto")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-Client-Message-Id", "wire-id")
		rec := httptest.NewRecorder()
		p.handleSendUserCascadeMessage(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			_, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/proto")
			w.WriteHeader(http.StatusOK)
		}), path, 44999, "test")
		if rec.Code != http.StatusOK || rec.Header().Get(HeaderMgySendStatus) != expected || rec.Header().Get("Content-Type") != "application/proto" || rec.Body.Len() != 0 {
			t.Fatalf("wanted %s and empty protobuf reply, got %d %v %q", expected, rec.Code, rec.Header(), rec.Body.String())
		}
	}
	if calls != 1 {
		t.Fatalf("native send forwarded %d times", calls)
	}
}
