package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

func doDraftDelete(t *testing.T, p *Proxy, rawQuery string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, "/gateway/drafts?"+rawQuery, nil)
	rec := httptest.NewRecorder()
	p.HandleDrafts(rec, req)
	return rec
}

func doDraftGetSingle(t *testing.T, p *Proxy, scopeKey string, includeDeleted bool) (*httptest.ResponseRecorder, g07DraftPutResp) {
	t.Helper()
	q := "scopeKey=" + url.QueryEscape(scopeKey)
	if includeDeleted {
		q += "&includeDeleted=1"
	}
	req := httptest.NewRequest(http.MethodGet, "/gateway/drafts?"+q, nil)
	rec := httptest.NewRecorder()
	p.HandleDrafts(rec, req)
	return rec, decodeG07DraftResp(t, rec)
}

// TestReview23_G07AfterFresh reproduces probes/proxy.go.txt TestSecondG07AfterFresh:
// seq=1 save -> seq=3 sent DELETE (rev=2) -> seq=4 fresh draft (rev=3) -> late seq=2 PUT arrives.
// The late pre-send PUT must have ZERO side effects (rev remains 3, text remains "second draft after send",
// globalRev does not advance, and no delete/change event is broadcast).
func TestReview23_G07AfterFresh(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	nowMs := time.Now().UnixMilli()

	var events []DraftChangeEvent
	SetHubDraftChangeSink(func(ev DraftChangeEvent) {
		events = append(events, ev)
	})
	t.Cleanup(func() { SetHubDraftChangeSink(nil) })

	r1 := doDraftPut(t, p, map[string]any{
		"scopeKey":          "conv:g07-second",
		"deviceId":          "desk-1",
		"writerId":          "w-1",
		"text":              "first prompt that was submitted",
		"clientSeq":         1,
		"baseRev":           0,
		"clientUpdatedAtMs": nowMs - 1000,
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("r1: %d %s", r1.Code, r1.Body.String())
	}

	delURL := "/gateway/drafts?scopeKey=" + url.QueryEscape("conv:g07-second") +
		"&reason=sent&deviceId=desk-1&writerId=w-1&baseRev=1&clientSeq=3&clientTsMs=" +
		url.QueryEscape(jsonNumberString(nowMs-500))
	delRec := httptest.NewRecorder()
	p.HandleDrafts(delRec, httptest.NewRequest(http.MethodDelete, delURL, nil))
	if delRec.Code != http.StatusOK {
		t.Fatalf("del: %d %s", delRec.Code, delRec.Body.String())
	}

	rNew := doDraftPut(t, p, map[string]any{
		"scopeKey":          "conv:g07-second",
		"deviceId":          "desk-1",
		"writerId":          "w-1",
		"text":              "second draft after send",
		"clientSeq":         4,
		"baseRev":           2,
		"clientUpdatedAtMs": nowMs - 100,
	})
	if rNew.Code != http.StatusOK {
		t.Fatalf("rNew: %d %s", rNew.Code, rNew.Body.String())
	}
	newResp := decodeG07DraftResp(t, rNew)
	if newResp.Draft == nil || newResp.Draft.Rev != 3 || newResp.Draft.Deleted {
		t.Fatalf("expected rev=3 active draft after rNew, got %+v", newResp)
	}
	eventsBeforeLate := len(events)
	globalRevBeforeLate := newResp.GlobalRev

	// Late pre-send PUT (seq=2, baseRev=1) carrying the already-sent text arrives out of order.
	rLate := doDraftPut(t, p, map[string]any{
		"scopeKey":          "conv:g07-second",
		"deviceId":          "desk-1",
		"writerId":          "w-1",
		"text":              "first prompt that was submitted",
		"clientSeq":         2,
		"baseRev":           1,
		"clientUpdatedAtMs": nowMs - 900,
	})
	if rLate.Code != http.StatusOK {
		t.Fatalf("rLate status=%d body=%s", rLate.Code, rLate.Body.String())
	}
	lateResp := decodeG07DraftResp(t, rLate)
	if lateResp.Draft == nil || lateResp.Draft.Deleted || lateResp.Draft.Rev != 3 || lateResp.Draft.Text != "second draft after send" {
		t.Fatalf("late seq=2 corrupted rev=3 draft response: %+v", lateResp)
	}
	if lateResp.GlobalRev != globalRevBeforeLate {
		t.Fatalf("late seq=2 bumped globalRev from %d to %d", globalRevBeforeLate, lateResp.GlobalRev)
	}
	if len(events) != eventsBeforeLate {
		t.Fatalf("late seq=2 must NOT broadcast draft change event: before=%d after=%d events=%+v", eventsBeforeLate, len(events), events)
	}

	got, ok := readServerDraftSnapshot("conv:g07-second")
	if !ok || got.Deleted || got.Rev != 3 || got.Text != "second draft after send" {
		t.Fatalf("stored draft corrupted after late seq=2: ok=%v rev=%d deleted=%v reason=%q text=%q",
			ok, got.Rev, got.Deleted, got.DeletedReason, got.Text)
	}
}

// TestReview23_G07StaleDelete reproduces probes/proxy.go.txt TestSecondG07StaleDelete:
// tabA saves rev=1, tabB saves rev=2 ("tab B unsent draft"), then tabA issues
// DELETE ?reason=sent&writerId=tabA&baseRev=1&clientSeq=2 (even with force=1).
// Server must reject the stale DELETE with 409 Conflict and preserve tabB's rev=2 draft and attachments.
func TestReview23_G07StaleDelete(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	nowMs := time.Now().UnixMilli()

	pngBytes := makeTinyValidPNG(t)
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(pngBytes))
	upReq.Header.Set("X-File-Name", "tab-b.png")
	upReq.Header.Set("Content-Type", "image/png")
	upRec := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var att Attachment
	if err := json.Unmarshal(upRec.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}

	r1 := doDraftPut(t, p, map[string]any{
		"scopeKey":          "conv:g07-del",
		"deviceId":          "desk-1",
		"writerId":          "tabA",
		"text":              "tab A old draft",
		"clientSeq":         1,
		"baseRev":           0,
		"clientUpdatedAtMs": nowMs - 1000,
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("r1: %d %s", r1.Code, r1.Body.String())
	}

	r2 := doDraftPut(t, p, map[string]any{
		"scopeKey":          "conv:g07-del",
		"deviceId":          "desk-1",
		"writerId":          "tabB",
		"text":              "tab B unsent draft",
		"clientSeq":         1,
		"baseRev":           1,
		"clientUpdatedAtMs": nowMs - 200,
		"attachments": []map[string]any{
			{"attachmentId": att.ID, "kind": "image", "filename": "tab-b.png", "mimeType": "image/png", "sha256": att.SHA256},
		},
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("r2: %d %s", r2.Code, r2.Body.String())
	}

	var events []DraftChangeEvent
	SetHubDraftChangeSink(func(ev DraftChangeEvent) {
		events = append(events, ev)
	})
	t.Cleanup(func() { SetHubDraftChangeSink(nil) })

	for _, extra := range []string{"", "&force=1"} {
		delURL := "/gateway/drafts?scopeKey=" + url.QueryEscape("conv:g07-del") +
			"&reason=sent&deviceId=desk-1&writerId=tabA&baseRev=1&clientSeq=2&clientTsMs=" +
			url.QueryEscape(jsonNumberString(nowMs-500)) + extra
		delRec := httptest.NewRecorder()
		p.HandleDrafts(delRec, httptest.NewRequest(http.MethodDelete, delURL, nil))
		if delRec.Code != http.StatusConflict {
			t.Fatalf("stale DELETE (extra=%q) expected 409 Conflict, got %d body=%s", extra, delRec.Code, delRec.Body.String())
		}
		delResp := decodeG07DraftResp(t, delRec)
		if delResp.Status != "conflict" || delResp.Error != "draft_conflict" || delResp.ServerDraft == nil || delResp.ServerDraft.Rev != 2 || delResp.ServerDraft.Text != "tab B unsent draft" {
			t.Fatalf("unexpected 409 response (extra=%q): %+v", extra, delResp)
		}
	}

	if len(events) != 0 {
		t.Fatalf("rejected stale DELETE must NOT emit draft change events, got %+v", events)
	}
	activeAtts := ActiveDraftAttachmentIDs()
	if _, ok := activeAtts[att.ID]; !ok {
		t.Fatalf("tabB attachment %s must remain active and protected after rejected stale DELETE", att.ID)
	}

	got, ok := readServerDraftSnapshot("conv:g07-del")
	if !ok || got.Deleted || got.Rev != 2 || got.Text != "tab B unsent draft" || len(got.Attachments) != 1 {
		t.Fatalf("tabB draft corrupted after stale DELETE: ok=%v draft=%+v", ok, got)
	}
}

func TestN06_ServerSixSequencesCrossDeviceDeleteAndPersistRollback(t *testing.T) {
	t.Run("seq1_cross_writer_late_pre_send_put_after_new_draft_zero_side_effects", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		nowMs := time.Now().UnixMilli()

		// Device A saves rev=1
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:n06-s1-cross",
			"deviceId":          "phone-a",
			"writerId":          "wa-1",
			"text":              "submitted prompt from desktop",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 1200,
		})
		// Desktop sends message (MarkDraftSentFromPayload -> rev=2 tombstone + recentSentDrafts entry)
		payload, _ := json.Marshal(map[string]any{
			"cascadeId": "n06-s1-cross",
			"items":     []map[string]any{{"text": "submitted prompt from desktop"}},
		})
		p.MarkDraftSentFromPayload("n06-s1-cross", payload)

		// Desktop immediately types new draft rev=3
		r3 := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:n06-s1-cross",
			"deviceId":          "desk-b",
			"writerId":          "wb-1",
			"text":              "brand new follow-up draft rev3",
			"clientSeq":         1,
			"baseRev":           2,
			"clientUpdatedAtMs": nowMs + 100,
		})
		if r3.Code != http.StatusOK {
			t.Fatalf("r3 failed: %d %s", r3.Code, r3.Body.String())
		}
		gRevBefore := decodeG07DraftResp(t, r3).GlobalRev

		var events []DraftChangeEvent
		SetHubDraftChangeSink(func(ev DraftChangeEvent) { events = append(events, ev) })
		t.Cleanup(func() { SetHubDraftChangeSink(nil) })

		// Phone A's delayed pre-send PUT (matching recentSentDrafts, stale baseRev=1 < 3) arrives!
		// Rule 2b MUST NOT tombstone rev=3 into rev=4!
		rLateCross := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:n06-s1-cross",
			"deviceId":          "phone-a",
			"writerId":          "wa-1",
			"text":              "submitted prompt from desktop",
			"clientSeq":         2,
			"baseRev":           1,
			"clientUpdatedAtMs": nowMs - 800,
		})
		if rLateCross.Code != http.StatusOK {
			t.Fatalf("rLateCross status=%d body=%s", rLateCross.Code, rLateCross.Body.String())
		}
		lateResp := decodeG07DraftResp(t, rLateCross)
		if lateResp.Status != "superseded_by_sent" {
			t.Fatalf("expected status=superseded_by_sent, got %q", lateResp.Status)
		}
		if lateResp.Draft == nil || lateResp.Draft.Deleted || lateResp.Draft.Rev != 3 || lateResp.Draft.Text != "brand new follow-up draft rev3" {
			t.Fatalf("Rule 2b overwrote rev=3 draft! got %+v", lateResp.Draft)
		}
		if lateResp.GlobalRev != gRevBefore || len(events) != 0 {
			t.Fatalf("expected zero globalRev change (%d vs %d) and 0 events (%d)", lateResp.GlobalRev, gRevBefore, len(events))
		}
	})

	t.Run("seq3_and_seq4_same_tab_edit_during_inflight_send_and_delete_replay_safety", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		nowMs := time.Now().UnixMilli()

		// Tab A saves rev=1 (pre-send snapshot captured baseRev=1)
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:n06-s3",
			"deviceId":          "desk-1",
			"writerId":          "tabA",
			"text":              "first turn prompt",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 1000,
		})

		// While send is in flight, user continues typing a new draft in the SAME tabA -> saves rev=2 (seq=2)
		rEditDuringSend := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:n06-s3",
			"deviceId":          "desk-1",
			"writerId":          "tabA",
			"text":              "new thought typed while first turn was sending",
			"clientSeq":         2,
			"baseRev":           1,
			"clientUpdatedAtMs": nowMs - 300,
		})
		if rEditDuringSend.Code != http.StatusOK {
			t.Fatalf("edit during send PUT failed: %d", rEditDuringSend.Code)
		}

		// Now first turn send callback arrives and issues conditional DELETE with pre-send baseRev=1 (even from same deviceId & writerId & higher seq=3):
		// MUST return 409 Conflict and preserve rev=2!
		delStaleSameTab := doDraftDelete(t, p, "scopeKey="+url.QueryEscape("conv:n06-s3")+
			"&reason=sent&deviceId=desk-1&writerId=tabA&baseRev=1&clientSeq=3&force=1")
		if delStaleSameTab.Code != http.StatusConflict {
			t.Fatalf("same-tab DELETE with pre-send baseRev=1 < rev=2 must return 409, got %d body=%s",
				delStaleSameTab.Code, delStaleSameTab.Body.String())
		}

		// Missing baseRev (or baseRev=0) on DELETE ?reason=sent against active rev=2 must ALSO reject with 409!
		delNoBaseRev := doDraftDelete(t, p, "scopeKey="+url.QueryEscape("conv:n06-s3")+"&reason=sent&deviceId=desk-1&writerId=tabA&force=1")
		if delNoBaseRev.Code != http.StatusConflict {
			t.Fatalf("DELETE reason=sent without baseRev against active draft must return 409, got %d body=%s",
				delNoBaseRev.Code, delNoBaseRev.Body.String())
		}

		// Another device (phone-2) synced to rev=2 sends the message and issues DELETE ?reason=sent&baseRev=2 -> MUST succeed (rev=3 tombstone)!
		delSyncedOtherDevice := doDraftDelete(t, p, "scopeKey="+url.QueryEscape("conv:n06-s3")+
			"&reason=sent&deviceId=phone-2&writerId=phoneW&baseRev=2&clientSeq=1")
		if delSyncedOtherDevice.Code != http.StatusOK {
			t.Fatalf("other device synced to baseRev=2 must be allowed to delete as sent, got %d body=%s",
				delSyncedOtherDevice.Code, delSyncedOtherDevice.Body.String())
		}
		delSyncedResp := decodeG07DraftResp(t, delSyncedOtherDevice)
		if delSyncedResp.Draft == nil || !delSyncedResp.Draft.Deleted || delSyncedResp.Draft.Rev != 3 {
			t.Fatalf("expected rev=3 sent tombstone, got %+v", delSyncedResp.Draft)
		}

		// Sequence 4: Replaying DELETE ?reason=sent&baseRev=2 on rev=3 sent tombstone is idempotent (stays rev=3, no rev=4!)
		delReplay := doDraftDelete(t, p, "scopeKey="+url.QueryEscape("conv:n06-s3")+
			"&reason=sent&deviceId=phone-2&writerId=phoneW&baseRev=2&clientSeq=1")
		if delReplay.Code != http.StatusOK {
			t.Fatalf("idempotent replay DELETE status=%d", delReplay.Code)
		}
		if got := decodeG07DraftResp(t, delReplay); got.Draft == nil || got.Draft.Rev != 3 {
			t.Fatalf("replay DELETE bumped rev: %+v", got.Draft)
		}

		// Immediately starting a fresh draft on baseRev=3 -> saves rev=4 and survives round-trip reload
		rFresh4 := doDraftPut(t, p, map[string]any{
			"scopeKey":          "conv:n06-s3",
			"deviceId":          "desk-1",
			"writerId":          "tabA",
			"text":              "post-send fresh draft rev4",
			"clientSeq":         4,
			"baseRev":           3,
			"clientUpdatedAtMs": nowMs + 500,
		})
		if rFresh4.Code != http.StatusOK {
			t.Fatalf("fresh PUT on baseRev=3 failed: %d %s", rFresh4.Code, rFresh4.Body.String())
		}
		_, getAfter := doDraftGetSingle(t, p, "conv:n06-s3", false)
		if getAfter.Draft == nil || getAfter.Draft.Deleted || getAfter.Draft.Rev != 4 || getAfter.Draft.Text != "post-send fresh draft rev4" {
			t.Fatalf("expected rev=4 fresh draft on GET, got %+v", getAfter.Draft)
		}
	})

	t.Run("seq5_and_seq6_send_before_first_put_then_reload_new_writer_seq1_saves_cleanly", func(t *testing.T) {
		p, _ := setupIsolatedDraftEnv(t)
		nowMs := time.Now().UnixMilli()
		const cid = "c0ffee00-1111-4222-8333-444455556666"

		// Sequence 6a: Send completes BEFORE initial PUT for new:home arrives
		sendPayload, _ := json.Marshal(map[string]any{
			"cascadeId": cid,
			"items":     []map[string]any{{"text": "fast enter before debounce save"}},
		})
		p.MarkDraftSentFromPayload(cid, sendPayload, "new:home")

		// Sequence 6b: Late initial PUT from pre-reload writer arrives -> tombstoned at rev=1 (does NOT resurrect!)
		rLateFirst := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"deviceId":          "desk-1",
			"writerId":          "w-before-reload",
			"text":              "fast enter before debounce save",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 150,
		})
		if rLateFirst.Code != http.StatusOK {
			t.Fatalf("rLateFirst status=%d", rLateFirst.Code)
		}
		dLate := decodeG07DraftResp(t, rLateFirst)
		if dLate.Status != "superseded_by_sent" || dLate.Draft == nil || !dLate.Draft.Deleted || dLate.Draft.Rev != 1 {
			t.Fatalf("expected superseded_by_sent tombstone rev=1, got %+v", dLate)
		}

		// Duplicate late PUT against existing tombstone MUST NOT bump rev from 1 to 2
		rLateDup := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"deviceId":          "desk-1",
			"writerId":          "w-before-reload",
			"text":              "fast enter before debounce save",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": nowMs - 150,
		})
		if got := decodeG07DraftResp(t, rLateDup); got.Draft == nil || got.Draft.Rev != 1 {
			t.Fatalf("duplicate late PUT bumped tombstone rev: %+v", got.Draft)
		}

		// Sequence 6c: User reloads page -> new writerId, seq resets to 1, and even if list GET hid deleted tombstones (baseRev=0)
		// or single GET saw baseRev=1, real new edit saves cleanly as rev=2!
		rReloadNew := doDraftPut(t, p, map[string]any{
			"scopeKey":          "new:home",
			"deviceId":          "desk-1",
			"writerId":          "w-after-reload",
			"text":              "genuine new home prompt after page reload",
			"clientSeq":         1,
			"baseRev":           0,
			"clientUpdatedAtMs": time.Now().UnixMilli() + 2000,
		})
		if rReloadNew.Code != http.StatusOK {
			t.Fatalf("post-reload seq=1 PUT status=%d body=%s", rReloadNew.Code, rReloadNew.Body.String())
		}
		dReload := decodeG07DraftResp(t, rReloadNew)
		if dReload.Status != "ok" || dReload.Draft == nil || dReload.Draft.Deleted || dReload.Draft.Rev != 2 || dReload.Draft.Text != "genuine new home prompt after page reload" {
			t.Fatalf("expected post-reload seq=1 edit to save rev=2, got %+v", dReload)
		}
	})

	t.Run("persist_failure_rolls_back_memory_global_rev_and_suppresses_broadcast", func(t *testing.T) {
		p, tmp := setupIsolatedDraftEnv(t)

		r1 := doDraftPut(t, p, map[string]any{
			"scopeKey": "conv:n06-persist",
			"deviceId": "desk-1",
			"writerId": "w-1",
			"text":     "committed rev1 on disk",
			"baseRev":  0,
		})
		if r1.Code != http.StatusOK {
			t.Fatalf("r1 status=%d", r1.Code)
		}
		snapBefore, _ := readServerDraftSnapshot("conv:n06-persist")

		var events []DraftChangeEvent
		SetHubDraftChangeSink(func(ev DraftChangeEvent) { events = append(events, ev) })
		t.Cleanup(func() { SetHubDraftChangeSink(nil) })

		// Block drafts.json.tmp with a non-empty directory so persistDraftsLocked() deterministically fails with EISDIR.
		blockerDir := filepath.Join(tmp, "drafts.json.tmp")
		if err := os.MkdirAll(filepath.Join(blockerDir, "keep"), 0o700); err != nil {
			t.Fatal(err)
		}

		rFailPut := doDraftPut(t, p, map[string]any{
			"scopeKey":  "conv:n06-persist",
			"deviceId":  "desk-1",
			"writerId":  "w-1",
			"text":      "unpersisted rev2 must roll back",
			"baseRev":   1,
			"clientSeq": 2,
		})
		if rFailPut.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500 on persist failure for PUT, got %d body=%s", rFailPut.Code, rFailPut.Body.String())
		}

		rFailDel := doDraftDelete(t, p, "scopeKey="+url.QueryEscape("conv:n06-persist")+"&reason=sent&deviceId=desk-1&writerId=w-1&baseRev=1&clientSeq=3")
		if rFailDel.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500 on persist failure for DELETE, got %d body=%s", rFailDel.Code, rFailDel.Body.String())
		}

		if len(events) != 0 {
			t.Fatalf("failed persistence must NOT broadcast draft events, got %+v", events)
		}
		snapAfterFail, ok := readServerDraftSnapshot("conv:n06-persist")
		if !ok || snapAfterFail.Rev != 1 || snapAfterFail.Deleted || snapAfterFail.Text != "committed rev1 on disk" || snapAfterFail.GlobalRev != snapBefore.GlobalRev {
			t.Fatalf("in-memory state leaked after failed persistence: before=%+v after=%+v", snapBefore, snapAfterFail)
		}

		// Remove blocker -> subsequent write succeeds cleanly at rev=2, globalRev = snapBefore.GlobalRev + 1
		if err := os.RemoveAll(blockerDir); err != nil {
			t.Fatal(err)
		}
		rRecover := doDraftPut(t, p, map[string]any{
			"scopeKey":  "conv:n06-persist",
			"deviceId":  "desk-1",
			"writerId":  "w-1",
			"text":      "persisted rev2 after recovery",
			"baseRev":   1,
			"clientSeq": strconv.Itoa(4),
		})
		// Note: clientSeq in JSON must be uint64, re-send with integer 4:
		_ = rRecover
		rRecover2 := doDraftPut(t, p, map[string]any{
			"scopeKey":  "conv:n06-persist",
			"deviceId":  "desk-1",
			"writerId":  "w-1",
			"text":      "persisted rev2 after recovery",
			"baseRev":   1,
			"clientSeq": 4,
		})
		if rRecover2.Code != http.StatusOK {
			t.Fatalf("recovery PUT status=%d body=%s", rRecover2.Code, rRecover2.Body.String())
		}
		dRec := decodeG07DraftResp(t, rRecover2)
		if dRec.Draft == nil || dRec.Draft.Rev != 2 || dRec.GlobalRev != snapBefore.GlobalRev+1 {
			t.Fatalf("unexpected recovery rev/globalRev: %+v (before globalRev=%d)", dRec, snapBefore.GlobalRev)
		}
	})
}

func TestN02_PartitionedCodexDraftScopeKeysAndIsolation(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)

	// 1. Validate normalizeDraftScopeKey acceptance of both full frontend baseDraftScopeKey forms
	// (cx1:<nodeId>:new:home, cx1:<nodeId>:new:project:<hashOrId>, cx1:<nodeId>:conv:<threadId>)
	// and shorthand forms (cx1:<nodeId>:home, cx1:<nodeId>:proj:<digest>), plus rejection of unsafe inputs.
	validKeys := []struct {
		key    string
		nodeID string
	}{
		{"cx1:node-a:home", "node-a"},
		{"cx1:node-b:new:home", "node-b"},
		{"cx1:node_b.prod-01:conv:mirrored-thread-1", "node_b.prod-01"},
		{"cx1:node-b:conv:cx_thr-b", "node-b"},
		{"cx1:local:proj:811c9dc5", "local"},
		{"cx1:node-b:new:project:cx_81f9fa62", "node-b"},
		{"conv:legacy-cid", ""},
		{"new:home", ""},
		{"new:project:open-box", ""},
		{"session:s1", ""},
	}
	for _, tc := range validKeys {
		norm, ok := normalizeDraftScopeKey(tc.key)
		if !ok || norm != tc.key {
			t.Fatalf("expected valid scopeKey %q, got ok=%v norm=%q", tc.key, ok, norm)
		}
	}

	invalidKeys := []string{
		"cx1::home",
		"cx1::new:home",
		"cx1:[Mac Studio]:home",
		"cx1:[Mac Studio]:new:home",
		"cx1:node a:home",
		"cx1:node/a:home",
		"cx1:node-a:conv:",
		"cx1:node-a:proj:",
		"cx1:node-a:new:project:",
		"cx1:node-a:proj:/opt/raw/repo",
		"cx1:node-a:new:project:/opt/raw/repo",
		"cx1:node-a:proj:C:\\raw\\repo",
		"cx1:node-a:new:project:C:\\raw\\repo",
		"cx1:node-a:unknown:123",
		"cx1:node-a:new:unknown:123",
		"cx1:Bearer_tok?secret=1:home",
		"cx1:node-a:conv:" + string(bytes.Repeat([]byte("x"), 250)),
		"cx1:node-a:conv:bad\x00char",
	}
	for _, bad := range invalidKeys {
		if norm, ok := normalizeDraftScopeKey(bad); ok {
			t.Fatalf("expected invalid scopeKey %q to be rejected, got norm=%q", bad, norm)
		}
	}

	// 2. Node A and Node B with colliding threadId ("mirrored") and real frontend keys
	// (cx1:node-b:new:home, cx1:node-b:new:project:cx_81f9fa62, cx1:node-b:conv:cx_thr-b)
	// stay 100% isolated and persist NodeID metadata across disk reload.
	const sharedText = "deploy release v1.7.0 verification suite"
	scopesToSeed := []struct {
		scope  string
		nodeID string
		text   string
	}{
		{"cx1:node-a:conv:mirrored", "node-a", "node A mirrored thread draft"},
		{"cx1:node-b:conv:mirrored", "node-b", "node B mirrored thread draft"},
		{"cx1:node-a:home", "node-a", sharedText},
		{"cx1:node-b:home", "node-b", sharedText},
		{"cx1:node-a:proj:projdigest1", "node-a", sharedText},
		{"cx1:node-b:new:home", "node-b", sharedText},
		{"cx1:node-b:new:project:cx_81f9fa62", "node-b", sharedText},
		{"cx1:node-b:conv:cx_thr-b", "node-b", "node B real frontend thread draft"},
		{"new:home", "", sharedText},
		{"new:project:cx_81f9fa62", "", sharedText},
		{"conv:mirrored", "", "antigravity conv mirrored draft"},
	}
	for _, item := range scopesToSeed {
		rec := doDraftPut(t, p, map[string]any{
			"scopeKey": item.scope,
			"deviceId": "desk-1",
			"writerId": "w-1",
			"text":     item.text,
			"baseRev":  0,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT %s failed: %d %s", item.scope, rec.Code, rec.Body.String())
		}
		resp := decodeG07DraftResp(t, rec)
		if resp.Draft == nil || resp.Draft.NodeID != item.nodeID {
			t.Fatalf("PUT %s expected draft.NodeID=%q, got %+v", item.scope, item.nodeID, resp.Draft)
		}
	}

	// Conflicting explicit nodeId in PUT body must be rejected with 400 Bad Request
	recMismatch := doDraftPut(t, p, map[string]any{
		"scopeKey": "cx1:node-b:new:home",
		"nodeId":   "node-a",
		"deviceId": "desk-1",
		"text":     "spoofed nodeId",
		"baseRev":  1,
	})
	if recMismatch.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on mismatched nodeId for cx1 key, got %d body=%s", recMismatch.Code, recMismatch.Body.String())
	}

	// 3. Antigravity MarkDraftSentFromPayload & ReconcileDraftsWithSummaries MUST NEVER touch cx1:* keys
	// or cross-scope guess-delete writer-owned new:home / new:project:* drafts!
	agSendOwnPayload, _ := json.Marshal(map[string]any{
		"cascadeId": "mirrored",
		"items":     []map[string]any{{"text": "antigravity conv mirrored draft"}},
	})
	p.MarkDraftSentFromPayload("mirrored", agSendOwnPayload)
	agSendSharedPayload, _ := json.Marshal(map[string]any{
		"cascadeId": "other-ag-cid",
		"items":     []map[string]any{{"text": sharedText}},
	})
	p.MarkDraftSentFromPayload("other-ag-cid", agSendSharedPayload)

	futureTs := time.Now().Add(30 * time.Second).Format(time.RFC3339Nano)
	RecordDeletedCascade("cx_mirrored")
	RecordDeletedCascade("cx_thr-b")
	t.Cleanup(func() {
		RemoveDeletedCascadeTombstone("cx_mirrored")
		RemoveDeletedCascadeTombstone("cx_thr-b")
	})
	p.ReconcileDraftsWithSummaries(map[string]map[string]any{
		"mirrored":                 {"lastUserInputTime": futureTs},
		"cx_mirrored":              {"lastUserInputTime": futureTs},
		"cx_thr-b":                 {"lastUserInputTime": futureTs},
		"cx1:node-a:conv:mirrored": {"lastUserInputTime": futureTs},
		"cx1:node-b:conv:cx_thr-b": {"lastUserInputTime": futureTs},
		"node-a:conv:mirrored":     {"lastUserInputTime": futureTs},
	})
	recordUserSubmitTime("mirrored", time.Now().Add(30*time.Second))
	p.reconcileDraftsFromTaskTimings()

	// Target conv:mirrored was marked sent, while writer-owned composer scopes (new:home, new:project:*)
	// are protected from cross-scope text-guess deletion (F04), and ALL 8 cx1:* drafts MUST remain rev=1 active!
	if snap, ok := readServerDraftSnapshot("conv:mirrored"); !ok || !snap.Deleted || snap.DeletedReason != "sent" {
		t.Fatalf("expected legacy conv:mirrored marked sent, got %+v", snap)
	}
	for _, protectedScope := range []string{"new:home", "new:project:cx_81f9fa62"} {
		if snap, ok := readServerDraftSnapshot(protectedScope); !ok || snap.Deleted || snap.Rev != 1 {
			t.Fatalf("expected writer-owned %s preserved against cross-scope guess deletion, got %+v", protectedScope, snap)
		}
	}

	// Simulate Hub restart by clearing in-memory cache and reloading drafts.json
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	for _, item := range scopesToSeed[:8] {
		getRec, resp := doDraftGetSingle(t, p, item.scope, false)
		if getRec.Code != http.StatusOK || resp.Draft == nil || resp.Draft.Deleted || resp.Draft.Rev != 1 || resp.Draft.Text != item.text || resp.Draft.NodeID != item.nodeID {
			t.Fatalf("after Hub reload, GET cx1 draft %s failed (code=%d): %+v", item.scope, getRec.Code, resp.Draft)
		}
	}

	// Explicitly exercise PUT / GET / DELETE round-trip on all 3 real frontend keys for node-b
	for _, realFrontendKey := range []string{
		"cx1:node-b:new:home",
		"cx1:node-b:new:project:cx_81f9fa62",
		"cx1:node-b:conv:cx_thr-b",
	} {
		delRec := doDraftDelete(t, p, "scopeKey="+url.QueryEscape(realFrontendKey)+"&reason=sent&deviceId=desk-1&writerId=w-1&baseRev=1&clientSeq=2")
		if delRec.Code != http.StatusOK {
			t.Fatalf("DELETE %s failed: %d %s", realFrontendKey, delRec.Code, delRec.Body.String())
		}
		delResp := decodeG07DraftResp(t, delRec)
		if delResp.Draft == nil || !delResp.Draft.Deleted || delResp.Draft.DeletedReason != "sent" || delResp.Draft.NodeID != "node-b" {
			t.Fatalf("DELETE %s unexpected tombstone: %+v", realFrontendKey, delResp.Draft)
		}
	}

	// Conditional sent DELETE on Node B ("cx1:node-b:conv:mirrored", baseRev=1) MUST NOT touch Node A!
	delB := doDraftDelete(t, p, "scopeKey="+url.QueryEscape("cx1:node-b:conv:mirrored")+"&reason=sent&deviceId=desk-1&writerId=w-1&baseRev=1&clientSeq=2")
	if delB.Code != http.StatusOK {
		t.Fatalf("DELETE node-b failed: %d %s", delB.Code, delB.Body.String())
	}
	if delBResp := decodeG07DraftResp(t, delB); delBResp.Draft == nil || delBResp.Draft.NodeID != "node-b" {
		t.Fatalf("expected deleted tombstone NodeID=node-b, got %+v", delBResp.Draft)
	}
	if snapA, ok := readServerDraftSnapshot("cx1:node-a:conv:mirrored"); !ok || snapA.Deleted || snapA.Rev != 1 || snapA.Text != "node A mirrored thread draft" || snapA.NodeID != "node-a" {
		t.Fatalf("Node A draft affected by Node B delete: %+v", snapA)
	}
}

// TestReview23_W01GetAfterPreservedCompact reproduces probes/w01.go.txt TestSecondW01GetAfterPreservedCompact
// and verifies the full post-/compact lifecycle:
// 1. Save text + valid PNG attachment (rev=1), wait 2.1s (> draftUserInputReconcileGraceMs=2000ms);
// 2. Send /compact with X-Mgy-Preserve-Draft: 1 (assert no attachment leak, X-Mgy-Send-Status: accepted);
// 3. Call GET /gateway/drafts twice in a row -> rev=1, text, and PNG attachment stay intact;
// 4. Simulate upstream GetAllCascadeTrajectories advancing lastUserInputTime + enrichTaskTimings + ReconcileDraftsWithSummaries;
// 5. Simulate gateway restart (reloading drafts.json from disk) + repeat ReconcileDraftsWithSummaries + GET -> still rev=1 intact;
// 6. Normal user send of that draft WITHOUT X-Mgy-Preserve-Draft clears draft ONCE (rev=2, deleted=true, deletedReason="sent");
// 7. Explicit cascade deletion (RecordDeletedCascade) still clears a protected draft as "cleared".
func TestReview23_W01GetAfterPreservedCompact(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	const cid = "second-w01"
	const scope = "conv:" + cid

	rec := httptest.NewRecorder()
	upload := httptest.NewRequest("POST", "/api/v1/attachments", bytes.NewReader(makeTinyValidPNG(t)))
	upload.Header.Set("X-File-Name", "tiny.png")
	p.HandleAttachmentUpload(rec, upload)
	var a Attachment
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &a) != nil || a.ID == "" {
		t.Fatal("fixture upload failed", rec.Code, rec.Body.String())
	}

	req := doDraftPut(t, p, map[string]any{
		"scopeKey": scope,
		"deviceId": "desk",
		"text":     "unsent draft",
		"writerId": "writer-w01",
		"attachments": []map[string]any{
			{"attachmentId": a.ID, "kind": "image", "filename": "tiny.png", "mimeType": "image/png", "sha256": a.SHA256},
		},
	})
	if req.Code != 200 {
		t.Fatalf("save failed %d", req.Code)
	}
	draft, _ := readServerDraftSnapshot(scope)
	if draft.Text == "" || len(draft.Attachments) != 1 || draft.Rev != 1 {
		t.Fatalf("missing fixture draft: %+v", draft)
	}

	// Simulate a draft saved at least 2.1 seconds before pressing the compact tool.
	time.Sleep(time.Duration(draftUserInputReconcileGraceMs+100) * time.Millisecond)

	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(a.ID)) {
			t.Error("compact leaked attachment")
		}
		if r.Header.Get("X-Mgy-Preserve-Draft") != "" {
			t.Error("compact leaked X-Mgy-Preserve-Draft upstream")
		}
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "{}")
	})
	const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	send := httptest.NewRequest("POST", "/api"+path, strings.NewReader(`{"cascadeId":"second-w01","items":[{"text":"/compact"}]}`))
	send.Header.Set("Content-Type", "application/json")
	send.Header.Set("X-Mgy-Preserve-Draft", "1")
	result := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(result, send, upstream, path, 44999, "mock")
	if result.Code != 200 {
		t.Fatal(result.Code, result.Body.String())
	}
	if gotStatus := result.Header().Get("X-Mgy-Send-Status"); gotStatus != "accepted" {
		t.Errorf("expected X-Mgy-Send-Status=accepted on /compact 200, got %q", gotStatus)
	}

	// Two consecutive GET /gateway/drafts calls MUST preserve rev=1, text, and PNG attachment.
	for i := 1; i <= 2; i++ {
		getRec, getResp := doDraftGetSingle(t, p, scope, false)
		if getRec.Code != http.StatusOK || getResp.Draft == nil || getResp.Draft.Deleted ||
			getResp.Draft.Rev != 1 || getResp.Draft.Text != "unsent draft" || len(getResp.Draft.Attachments) != 1 {
			t.Fatalf("draft lost on GET #%d after /compact: code=%d resp=%+v", i, getRec.Code, getResp)
		}
	}

	// Simulate upstream GetAllCascadeTrajectories summary reporting new lastUserInputTime caused by /compact.
	compactUpstreamInputTs := time.Now().UTC().Add(3 * time.Second).Format(time.RFC3339Nano)
	summaries := map[string]map[string]any{
		cid: {
			"lastUserInputTime": compactUpstreamInputTs,
			"lastModifiedTime":  compactUpstreamInputTs,
			"status":            "CASCADE_RUN_STATUS_RUNNING",
		},
	}
	enrichTaskTimings(summaries, time.Now().UTC().Add(3*time.Second))
	if n := p.ReconcileDraftsWithSummaries(summaries); n != 0 {
		t.Fatalf("ReconcileDraftsWithSummaries wrongly cleared /compact-protected draft (n=%d)", n)
	}

	// Simulate gateway restart: clear in-memory draftsStore & taskTimingRecords, reload from drafts.json,
	// and re-run ReconcileDraftsWithSummaries + GET /gateway/drafts!
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()
	resetTaskTimingStore()

	enrichTaskTimings(summaries, time.Now().UTC().Add(4*time.Second))
	if n := p.ReconcileDraftsWithSummaries(summaries); n != 0 {
		t.Fatalf("after gateway restart, ReconcileDraftsWithSummaries wrongly cleared /compact-protected draft (n=%d)", n)
	}
	_, afterReload := doDraftGetSingle(t, p, scope, false)
	if afterReload.Draft == nil || afterReload.Draft.Deleted || afterReload.Draft.Rev != 1 ||
		afterReload.Draft.Text != "unsent draft" || len(afterReload.Draft.Attachments) != 1 {
		t.Fatalf("after gateway restart + GET, protected draft corrupted: %+v", afterReload.Draft)
	}

	// Normal send WITHOUT X-Mgy-Preserve-Draft MUST clear the draft accurately ONCE (rev=1 -> rev=2).
	normalUpstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "{}")
	})
	normalPayload, _ := json.Marshal(map[string]any{
		"cascadeId":   cid,
		"items":       []map[string]any{{"text": "unsent draft"}},
		"attachments": []map[string]any{{"id": a.ID}},
	})
	normalReq := httptest.NewRequest("POST", "/api"+path, bytes.NewReader(normalPayload))
	normalReq.Header.Set("Content-Type", "application/json")
	normalReq.Header.Set(HeaderMgyDraftBaseRev, "1")
	normalReq.Header.Set(HeaderMgyDraftOriginWriter, "writer-w01")
	normalReq.Header.Set("Connect-Protocol-Version", "1")
	normalRec := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(normalRec, normalReq, normalUpstream, path, 44999, "mock")
	if normalRec.Code != http.StatusOK {
		t.Fatalf("normal send failed: %d %s", normalRec.Code, normalRec.Body.String())
	}
	afterSend, ok := readServerDraftSnapshot(scope)
	if !ok || !afterSend.Deleted || afterSend.DeletedReason != "sent" || afterSend.Rev != 2 {
		t.Fatalf("expected normal send after /compact to tombstone draft ONCE at rev=2, got ok=%v draft=%+v", ok, afterSend)
	}

	// Sub-check: explicit cascade deletion (RecordDeletedCascade) still clears a protected draft as "cleared".
	const delCID = "second-w01-deleted-cascade"
	const delScope = "conv:" + delCID
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": delScope,
		"deviceId": "desk",
		"text":     "draft in cascade that gets deleted after compact",
	})
	delCompactReq := httptest.NewRequest("POST", "/api"+path, strings.NewReader(`{"cascadeId":"second-w01-deleted-cascade","items":[{"text":"/compact"}]}`))
	delCompactReq.Header.Set("Content-Type", "application/json")
	delCompactReq.Header.Set("X-Mgy-Preserve-Draft", "1")
	p.handleSendUserCascadeMessage(httptest.NewRecorder(), delCompactReq, normalUpstream, path, 44999, "mock")

	RecordDeletedCascade(delCID)
	t.Cleanup(func() { RemoveDeletedCascadeTombstone(delCID) })
	if n := p.ReconcileDraftsWithSummaries(nil); n != 1 {
		t.Fatalf("expected deleted cascade to reconcile protected draft, got n=%d", n)
	}
	if delSnap, ok := readServerDraftSnapshot(delScope); !ok || !delSnap.Deleted || delSnap.DeletedReason != "cleared" {
		t.Fatalf("expected deleted cascade draft cleared, got %+v", delSnap)
	}
}

func TestN05_SendUserCascadeMessageStatusHeadersAndDedupNoBlindClear(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	const rpcPath = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"

	upstreamCalls := 0
	mockUpstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"accepted":true}`))
	})

	// 1. Real upstream 2xx -> X-Mgy-Send-Status: accepted + echoes X-Client-Message-Id
	const cid1 = "n05-status-cid-1"
	const msgID1 = "cmsg-11111111-2222-4333-8444-555555555555"
	req1 := httptest.NewRequest(http.MethodPost, "/api"+rpcPath, strings.NewReader(`{"cascadeId":"n05-status-cid-1","items":[{"text":"hello status header"}]}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", msgID1)
	rec1 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec1, req1, mockUpstream, rpcPath, 44999, "csrf")
	if rec1.Code != http.StatusOK || upstreamCalls != 1 {
		t.Fatalf("req1 status=%d upstreamCalls=%d body=%s", rec1.Code, upstreamCalls, rec1.Body.String())
	}
	if got := rec1.Header().Get("X-Mgy-Send-Status"); got != "accepted" {
		t.Fatalf("req1 X-Mgy-Send-Status = %q, want accepted", got)
	}
	if got := rec1.Header().Get("X-Client-Message-Id"); got != msgID1 {
		t.Fatalf("req1 X-Client-Message-Id = %q, want %q", got, msgID1)
	}

	// 2. Replay of confirmed X-Client-Message-Id -> X-Mgy-Send-Status: replayed_accepted (0 new upstream calls)
	req2 := httptest.NewRequest(http.MethodPost, "/api"+rpcPath, strings.NewReader(`{"cascadeId":"n05-status-cid-1","items":[{"text":"hello status header"}]}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Client-Message-Id", msgID1)
	rec2 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec2, req2, mockUpstream, rpcPath, 44999, "csrf")
	if rec2.Code != http.StatusOK || upstreamCalls != 1 {
		t.Fatalf("replay status=%d upstreamCalls=%d", rec2.Code, upstreamCalls)
	}
	if got := rec2.Header().Get("X-Mgy-Send-Status"); got != "replayed_accepted" {
		t.Fatalf("replay X-Mgy-Send-Status = %q, want replayed_accepted", got)
	}
	if got := rec2.Header().Get("X-Client-Message-Id"); got != msgID1 {
		t.Fatalf("replay X-Client-Message-Id = %q, want %q", got, msgID1)
	}

	// 3. Superseded X-Client-Message-Id -> X-Mgy-Send-Status: superseded, MUST NOT clear active draft!
	const cidSup = "n05-superseded-cid"
	const supMsgID = "cmsg-aaaa1111-2222-4333-8444-555555555555"
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:" + cidSup,
		"deviceId": "desk-1",
		"text":     "active draft that must survive superseded 200",
	})
	p.markClientMessageSuperseded(supMsgID)
	reqSup := httptest.NewRequest(http.MethodPost, "/api"+rpcPath, strings.NewReader(`{"cascadeId":"n05-superseded-cid","items":[{"text":"active draft that must survive superseded 200"}]}`))
	reqSup.Header.Set("Content-Type", "application/json")
	reqSup.Header.Set("X-Client-Message-Id", supMsgID)
	recSup := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(recSup, reqSup, mockUpstream, rpcPath, 44999, "csrf")
	if recSup.Code != http.StatusOK || upstreamCalls != 1 {
		t.Fatalf("superseded status=%d upstreamCalls=%d", recSup.Code, upstreamCalls)
	}
	if got := recSup.Header().Get("X-Mgy-Send-Status"); got != "superseded" {
		t.Fatalf("superseded X-Mgy-Send-Status = %q, want superseded", got)
	}
	if snap, ok := readServerDraftSnapshot("conv:" + cidSup); !ok || snap.Deleted || snap.Rev != 1 {
		t.Fatalf("superseded send wiped active draft: %+v", snap)
	}

	// 4. 15-second content-hash dedup without clientMsgID -> X-Mgy-Send-Status: dedup_skipped,
	// MUST NOT treat as newly confirmed send or blind-clear a subsequent active draft (or mark supersedesClientID)!
	const cidDedup = "n05-dedup-cid"
	const innocentQueuedID = "cmsg-99991111-2222-4333-8444-555555555555"
	reqFirstNoID := httptest.NewRequest(http.MethodPost, "/api"+rpcPath, strings.NewReader(`{"cascadeId":"n05-dedup-cid","items":[{"text":"repeat prompt without client id"}]}`))
	reqFirstNoID.Header.Set("Content-Type", "application/json")
	recFirstNoID := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(recFirstNoID, reqFirstNoID, mockUpstream, rpcPath, 44999, "csrf")
	if recFirstNoID.Code != http.StatusOK || recFirstNoID.Header().Get("X-Mgy-Send-Status") != "accepted" || upstreamCalls != 2 {
		t.Fatalf("first no-id send failed: code=%d hdr=%q calls=%d", recFirstNoID.Code, recFirstNoID.Header().Get("X-Mgy-Send-Status"), upstreamCalls)
	}

	// User creates a fresh unsent draft on conv:n05-dedup-cid before a duplicate no-ID retry arrives within 15s.
	rFreshAfter := doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:" + cidDedup,
		"deviceId": "desk-1",
		"writerId": "w-new",
		"text":     "repeat prompt without client id",
		"baseRev":  1,
	})
	if rFreshAfter.Code != http.StatusOK {
		t.Fatalf("fresh draft PUT failed: %d %s", rFreshAfter.Code, rFreshAfter.Body.String())
	}

	reqDupNoID := httptest.NewRequest(http.MethodPost, "/api"+rpcPath, strings.NewReader(`{"cascadeId":"n05-dedup-cid","items":[{"text":"repeat prompt without client id"}]}`))
	reqDupNoID.Header.Set("Content-Type", "application/json")
	reqDupNoID.Header.Set(headerSupersedesClientMsgID, innocentQueuedID)
	recDupNoID := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(recDupNoID, reqDupNoID, mockUpstream, rpcPath, 44999, "csrf")
	if recDupNoID.Code != http.StatusOK || upstreamCalls != 2 {
		t.Fatalf("dedup send code=%d upstreamCalls=%d", recDupNoID.Code, upstreamCalls)
	}
	if got := recDupNoID.Header().Get("X-Mgy-Send-Status"); got != "dedup_skipped" {
		t.Fatalf("dedup X-Mgy-Send-Status = %q, want dedup_skipped", got)
	}
	if p.isClientMessageSuperseded(innocentQueuedID) {
		t.Fatalf("dedup_skipped request must NOT commit upstreamSucceeded=true and leave %s marked superseded", innocentQueuedID)
	}
	if snap, ok := readServerDraftSnapshot("conv:" + cidDedup); !ok || snap.Deleted || snap.Text != "repeat prompt without client id" {
		t.Fatalf("dedup_skipped send blind-cleared active draft: %+v", snap)
	}

	// 5. E2EE relay tunnel passthrough: X-Mgy-Preserve-Draft & X-Mgy-Draft-Scope survive inner request filtering,
	// and X-Mgy-Send-Status + X-Client-Message-Id return inside encrypted response headers!
	const cidE2EE = "n05-e2ee-cid"
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "conv:" + cidE2EE,
		"deviceId": "ios-e2ee",
		"text":     "draft over e2ee relay",
	})
	aesKey := make([]byte, e2ee.KeySize)
	if _, err := rand.Read(aesKey); err != nil {
		t.Fatal(err)
	}
	e2eeHandler := &e2ee.Handler{
		LookupKey: func(devID string) ([]byte, bool) {
			if devID == "dev-e2ee-1" {
				return aesKey, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p.handleSendUserCascadeMessage(w, r, mockUpstream, rpcPath, 44999, "csrf")
		}),
	}
	innerBody := []byte(`{"cascadeId":"n05-e2ee-cid","items":[{"text":"/compact"}]}`)
	innerReqPlain, _ := json.Marshal(e2ee.InnerHTTPRequest{
		Method: http.MethodPost,
		Path:   "/api" + rpcPath,
		Headers: map[string]string{
			"Content-Type":         "application/json",
			"X-Mgy-Preserve-Draft": "1",
			"X-Mgy-Draft-Scope":    "conv:" + cidE2EE,
			"X-Client-Message-Id":  "cmsg-e2ee-1111-2222-4333-844455555555",
			"X-Mgy-Hub-Forwarded":  "1", // Spoofed internal header MUST still be stripped!
		},
		BodyB64: base64.StdEncoding.EncodeToString(innerBody),
	})
	encReq, err := e2ee.Encrypt(aesKey, innerReqPlain, e2ee.FrameAAD("dev-e2ee-1", "c2s"))
	if err != nil {
		t.Fatal(err)
	}
	outerReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(encReq))
	outerReq.Header.Set(e2ee.HeaderDeviceID, "dev-e2ee-1")
	outerRec := httptest.NewRecorder()
	e2eeHandler.HandleRPC(outerRec, outerReq)
	if outerRec.Code != http.StatusOK {
		t.Fatalf("e2ee HandleRPC status=%d body=%s", outerRec.Code, outerRec.Body.String())
	}
	decRespBytes, err := e2ee.Decrypt(aesKey, outerRec.Body.Bytes(), e2ee.FrameAAD("dev-e2ee-1", "s2c"))
	if err != nil {
		t.Fatalf("decrypt e2ee response: %v", err)
	}
	var innerResp e2ee.InnerHTTPResponse
	if err := json.Unmarshal(decRespBytes, &innerResp); err != nil {
		t.Fatal(err)
	}
	gotE2EESendStatus := ""
	for k, v := range innerResp.Headers {
		if strings.EqualFold(k, "X-Mgy-Send-Status") {
			gotE2EESendStatus = v
		}
	}
	if gotE2EESendStatus != "accepted" {
		t.Fatalf("expected E2EE inner response X-Mgy-Send-Status=accepted, got headers=%+v", innerResp.Headers)
	}
	if snap, ok := readServerDraftSnapshot("conv:" + cidE2EE); !ok || snap.Deleted || snap.Rev != 1 {
		t.Fatalf("E2EE stripped X-Mgy-Preserve-Draft and wiped draft! snap=%+v", snap)
	}
}

type n05PipeAddr string

func (a n05PipeAddr) Network() string { return "mempipe" }
func (a n05PipeAddr) String() string  { return string(a) }

type n05PipeListener struct {
	addr   n05PipeAddr
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newN05PipeListener(name string) *n05PipeListener {
	return &n05PipeListener{
		addr:   n05PipeAddr(name),
		conns:  make(chan net.Conn, 16),
		closed: make(chan struct{}),
	}
}

func (l *n05PipeListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, errors.New("listener closed")
	case c := <-l.conns:
		return c, nil
	}
}

func (l *n05PipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *n05PipeListener) Addr() net.Addr { return l.addr }

func (l *n05PipeListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, errors.New("listener closed")
	case <-ctx.Done():
		_ = c1.Close()
		_ = c2.Close()
		return nil, ctx.Err()
	case l.conns <- c2:
		return c1, nil
	}
}

// TestN05_WebSocketCloseAndUnmatchedFramesNeverBlindClearDrafts drives HandleWebSocket over pure
// in-memory net.Pipe() transports (zero TCP sockets bound) to verify:
//  1. Clean WebSocket close (1000 CloseNormalClosure / 1001 CloseGoingAway) without a matching non-error
//     `end` frame NEVER calls MarkDraftSentFromPayload (flushCleanPendingSends blind-clear removed);
//  2. Legacy streamId-less upstream frames that do NOT contain the pending send's cascadeId NEVER pop FIFO;
//  3. Error `end` frames preserve the draft;
//  4. Matching non-error `end` frames (and legacy frames explicitly containing cascadeId) mark draft sent ONCE.
func TestN05_WebSocketCloseAndUnmatchedFramesNeverBlindClearDrafts(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	p.insp = &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       1001,
			Port:      44999,
			Scheme:    "http",
			CSRFToken: "ws-test-csrf",
			IsHealthy: true,
		},
	}

	type upstreamScript func(conn *websocket.Conn)
	scriptCh := make(chan upstreamScript, 8)

	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamLn := newN05PipeListener("127.0.0.1:44999")
	upstreamSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := wsUp.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			fn := <-scriptCh
			fn(c)
		}),
	}
	go func() { _ = upstreamSrv.Serve(upstreamLn) }()
	t.Cleanup(func() {
		_ = upstreamSrv.Close()
		_ = upstreamLn.Close()
	})

	gatewayLn := newN05PipeListener("127.0.0.1:58900")
	gatewaySrv := &http.Server{Handler: http.HandlerFunc(p.HandleWebSocket)}
	go func() { _ = gatewaySrv.Serve(gatewayLn) }()
	t.Cleanup(func() {
		_ = gatewaySrv.Close()
		_ = gatewayLn.Close()
	})

	prevDial := wsUpstreamNetDialContext
	wsUpstreamNetDialContext = upstreamLn.DialContext
	t.Cleanup(func() { wsUpstreamNetDialContext = prevDial })

	clientDialer := websocket.Dialer{
		NetDialContext:    gatewayLn.DialContext,
		EnableCompression: false,
	}

	t.Run("clean_close_without_end_frame_preserves_draft", func(t *testing.T) {
		const cid = "11111111-aaaa-4bbb-8ccc-000000000001"
		const scope = "conv:" + cid
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": scope,
			"deviceId": "desk-ws",
			"text":     "ws in-flight prompt before clean close without end",
		})

		scriptCh <- func(up *websocket.Conn) {
			_, _, err := up.ReadMessage()
			if err != nil {
				return
			}
			// Send an unrelated RPC's end frame + a partial data frame for s-1, then close cleanly (1000) WITHOUT s-1 end!
			_ = up.WriteMessage(websocket.TextMessage, []byte(`{"streamId":"unrelated-stream","type":"end","data":"{}"}`))
			_ = up.WriteMessage(websocket.TextMessage, []byte(`{"streamId":"s-clean-close","type":"data","data":"{}"}`))
			_ = up.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, "normal close without end"),
				time.Now().Add(time.Second),
			)
		}

		cli, _, err := clientDialer.Dial("ws://127.0.0.1:58900/connect-websocket", nil)
		if err != nil {
			t.Fatalf("client dial: %v", err)
		}
		sendFrame, _ := json.Marshal(map[string]any{
			"streamId":  "s-clean-close",
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			"payload": map[string]any{
				"cascadeId": cid,
				"items":     []map[string]any{{"text": "ws in-flight prompt before clean close without end"}},
			},
		})
		if err := cli.WriteMessage(websocket.TextMessage, sendFrame); err != nil {
			t.Fatalf("write sendFrame: %v", err)
		}
		for {
			if _, _, rErr := cli.ReadMessage(); rErr != nil {
				break
			}
		}
		_ = cli.Close()
		time.Sleep(40 * time.Millisecond)

		snap, ok := readServerDraftSnapshot(scope)
		if !ok || snap.Deleted || snap.Rev != 1 {
			t.Fatalf("WS clean close without end frame blindly cleared draft! snap=%+v", snap)
		}
	})

	t.Run("legacy_no_streamId_unmatched_frame_and_going_away_close_preserve_draft", func(t *testing.T) {
		const cid = "22222222-aaaa-4bbb-8ccc-000000000002"
		const scope = "conv:" + cid
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": scope,
			"deviceId": "desk-ws",
			"text":     "legacy ws prompt without streamId",
		})

		scriptCh <- func(up *websocket.Conn) {
			_, _, err := up.ReadMessage()
			if err != nil {
				return
			}
			// Send a streamId-less frame that does NOT mention cid (e.g. heartbeat/another cascade), then CloseGoingAway.
			_ = up.WriteMessage(websocket.TextMessage, []byte(`{"cascadeId":"99999999-9999-4999-8999-999999999999","ok":true}`))
			_ = up.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, "going away"),
				time.Now().Add(time.Second),
			)
		}

		cli, _, err := clientDialer.Dial("ws://127.0.0.1:58900/connect-websocket", nil)
		if err != nil {
			t.Fatalf("client dial: %v", err)
		}
		legacySend := []byte(`{"procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","payload":{"cascadeId":"` + cid + `","items":[{"text":"legacy ws prompt without streamId"}]}}`)
		if err := cli.WriteMessage(websocket.TextMessage, legacySend); err != nil {
			t.Fatalf("write legacySend: %v", err)
		}
		for {
			if _, _, rErr := cli.ReadMessage(); rErr != nil {
				break
			}
		}
		_ = cli.Close()
		time.Sleep(40 * time.Millisecond)

		snap, ok := readServerDraftSnapshot(scope)
		if !ok || snap.Deleted || snap.Rev != 1 {
			t.Fatalf("unmatched legacy frame / CloseGoingAway blindly FIFO-cleared draft! snap=%+v", snap)
		}
	})

	t.Run("matching_non_error_end_frame_confirms_once_while_error_end_preserves", func(t *testing.T) {
		const cidErr = "33333333-aaaa-4bbb-8ccc-000000000003"
		const cidOK = "44444444-aaaa-4bbb-8ccc-000000000004"
		_ = doDraftPut(t, p, map[string]any{"scopeKey": "conv:" + cidErr, "deviceId": "desk-ws", "writerId": "writer-ws", "text": "err prompt"})
		_ = doDraftPut(t, p, map[string]any{"scopeKey": "conv:" + cidOK, "deviceId": "desk-ws", "writerId": "writer-ws", "text": "ok prompt"})

		scriptCh <- func(up *websocket.Conn) {
			// Read first (error) and second (success) send frames
			_, _, _ = up.ReadMessage()
			_ = up.WriteMessage(websocket.TextMessage, []byte(`{"streamId":"s-err","type":"end","error":{"code":"unavailable","message":"ls busy"}}`))
			_, _, _ = up.ReadMessage()
			_ = up.WriteMessage(websocket.TextMessage, []byte(`{"streamId":"s-ok","type":"end","data":"{}"}`))
			_ = up.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "done"), time.Now().Add(time.Second))
		}

		cli, _, err := clientDialer.Dial("ws://127.0.0.1:58900/connect-websocket", nil)
		if err != nil {
			t.Fatalf("client dial: %v", err)
		}
		fErr, _ := json.Marshal(map[string]any{
			"headers":   map[string]string{HeaderMgyDraftBaseRev: "1", HeaderMgyDraftOriginWriter: "writer-ws"},
			"streamId":  "s-err",
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			"payload":   map[string]any{"cascadeId": cidErr, "items": []map[string]any{{"text": "err prompt"}}},
		})
		fOK, _ := json.Marshal(map[string]any{
			"headers":   map[string]string{HeaderMgyDraftBaseRev: "1", HeaderMgyDraftOriginWriter: "writer-ws"},
			"streamId":  "s-ok",
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			"payload":   map[string]any{"cascadeId": cidOK, "items": []map[string]any{{"text": "ok prompt"}}},
		})
		_ = cli.WriteMessage(websocket.TextMessage, fErr)
		_, _, _ = cli.ReadMessage()
		_ = cli.WriteMessage(websocket.TextMessage, fOK)
		for {
			if _, _, rErr := cli.ReadMessage(); rErr != nil {
				break
			}
		}
		_ = cli.Close()
		time.Sleep(40 * time.Millisecond)

		if errSnap, ok := readServerDraftSnapshot("conv:" + cidErr); !ok || errSnap.Deleted || errSnap.Rev != 1 {
			t.Fatalf("error end frame must preserve draft, got %+v", errSnap)
		}
		if okSnap, ok := readServerDraftSnapshot("conv:" + cidOK); !ok || !okSnap.Deleted || okSnap.DeletedReason != "sent" || okSnap.Rev != 2 {
			t.Fatalf("matching non-error end frame must mark draft sent once (rev=2), got %+v", okSnap)
		}
	})
}
