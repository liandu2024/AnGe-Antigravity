package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func r4TestEnv(t *testing.T) *Proxy {
	t.Helper()
	p, dir := setupIsolatedDraftEnv(t)
	t.Setenv("AGY_DATA_DIR", dir)
	draftsMu.Lock()
	recentSentDrafts = nil
	draftsMu.Unlock()
	return p
}

func r4PutDraft(t *testing.T, p *Proxy, scope, writer string, base, seq int, txt string, extra map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{
		"scopeKey":  scope,
		"deviceId":  writer,
		"writerId":  writer,
		"baseRev":   base,
		"clientSeq": seq,
		"text":      txt,
	}
	for k, v := range extra {
		body[k] = v
	}
	return doDraftPut(t, p, body)
}

func r4SendMessage(t *testing.T, p *Proxy, cid, msg, resp string, hdr map[string]string, inflight func()) *httptest.ResponseRecorder {
	t.Helper()
	const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	raw, _ := json.Marshal(map[string]any{
		"cascadeId": cid,
		"items":     []map[string]any{{"text": msg}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Message-Id", "r4formal-"+cid)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		if inflight != nil {
			inflight()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, resp)
	}), path, 44999, "test")
	return rec
}

func r4AssertLiveDraftAcrossReads(t *testing.T, p *Proxy, scope string, wantRev uint64, wantText string) {
	t.Helper()
	checkSingle := func(label string) {
		t.Helper()
		rec := httptest.NewRecorder()
		p.HandleDrafts(rec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scope+"&includeDeleted=1", nil))
		var out struct {
			Draft *RoamingDraft `json:"draft"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s decode failed: %v", label, err)
		}
		if d := out.Draft; d == nil || d.Deleted || d.Rev != wantRev || d.Text != wantText {
			t.Fatalf("%s expected live rev=%d %q, got %s", label, wantRev, wantText, rec.Body.String())
		}
	}
	checkList := func(label string) {
		t.Helper()
		rec := httptest.NewRecorder()
		p.HandleDrafts(rec, httptest.NewRequest(http.MethodGet, "/gateway/drafts", nil))
		var out struct {
			Drafts map[string]*RoamingDraft `json:"drafts"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s list decode failed: %v", label, err)
		}
		d := out.Drafts[scope]
		if d == nil || d.Deleted || d.Rev != wantRev || d.Text != wantText {
			t.Fatalf("%s list expected live rev=%d %q, got %+v", label, wantRev, wantText, d)
		}
	}

	// 1) First GET (list & single)
	checkList("first-list-GET")
	checkSingle("first-single-GET")

	// 2) Reset memory cache and reload from disk
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()
	checkList("post-reload-list-GET")
	checkSingle("post-reload-single-GET")

	// 3) Repeat GET
	checkList("repeat-list-GET")
	checkSingle("repeat-single-GET")
}

func TestReview24R4_F04_SlowSuccessThenReadPreservesMidFlightDraft(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delay time.Duration
	}{
		{"immediate", 0},
		{"delayed_2100ms", 2100 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := r4TestEnv(t)
			cid := "r4-slow-" + tc.name
			sk := "conv:" + cid
			if rec := r4PutDraft(t, p, sk, "A", 0, 1, "send A", nil); rec.Code != http.StatusOK {
				t.Fatalf("seed A failed: %d", rec.Code)
			}
			sendRec := r4SendMessage(t, p, cid, "send A", `{"messageId":"msg-A"}`, map[string]string{
				HeaderMgyDraftBaseRev:      "1",
				HeaderMgyDraftOriginWriter: "A",
			}, func() {
				if rec := r4PutDraft(t, p, sk, "B", 1, 1, "unsent B", nil); rec.Code != http.StatusOK {
					t.Fatalf("mid-flight B failed: %d", rec.Code)
				}
				if tc.delay > 0 {
					time.Sleep(tc.delay)
				}
			})
			if sendRec.Code != http.StatusOK || sendRec.Header().Get(HeaderMgySendStatus) != SendStatusAccepted {
				t.Fatalf("expected accepted send, got %d %s", sendRec.Code, sendRec.Header().Get(HeaderMgySendStatus))
			}

			draftsMu.RLock()
			mem := cloneDraft(draftsStore[sk])
			draftsMu.RUnlock()
			if mem == nil || mem.Deleted || mem.Rev != 2 || mem.Text != "unsent B" {
				t.Fatalf("in-memory draft before GET must stay rev=2 unsent B, got %+v", mem)
			}

			r4AssertLiveDraftAcrossReads(t, p, sk, 2, "unsent B")
		})
	}
}

func TestReview24R4_F04_MissingBaselineAndCrossScopeHomeNeverGuessed(t *testing.T) {
	t.Run("before_gateway_no_baseline_preserves_B_draft", func(t *testing.T) {
		p := r4TestEnv(t)
		const cid = "r4-f04-before-gw"
		const sk = "conv:" + cid
		if rec := r4PutDraft(t, p, sk, "B", 0, 1, "unsent B", nil); rec.Code != http.StatusOK {
			t.Fatalf("seed B failed: %d", rec.Code)
		}
		r4SendMessage(t, p, cid, "message from A before first debounce", `{"messageId":"ok"}`, nil, nil)
		r4AssertLiveDraftAcrossReads(t, p, sk, 1, "unsent B")
	})

	t.Run("unrelated_new_home_same_text_with_attachment_preserved", func(t *testing.T) {
		p := r4TestEnv(t)
		const msg = "Please continue reviewing the project"
		r4SendMessage(t, p, "r4-f04-other-conv", msg, `{"messageId":"ok"}`, nil, func() {
			rec := r4PutDraft(t, p, "new:home", "B", 0, 1, msg, map[string]any{
				"attachments": []map[string]any{{
					"attachmentId": "1111111111111111",
					"filename":     "unrelated.png",
					"kind":         "image",
					"mimeType":     "image/png",
				}},
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("put new:home failed: %d", rec.Code)
			}
		})
		r4AssertLiveDraftAcrossReads(t, p, "new:home", 1, msg)
	})
}

func TestReview24R4_F06_ForcePutAndForceDeleteRequireSeenBaseRev(t *testing.T) {
	for _, op := range []string{"keep", "delete_no_base", "delete_stale_base"} {
		t.Run(op, func(t *testing.T) {
			p := r4TestEnv(t)
			sk := "conv:r4-f06-" + op
			r4PutDraft(t, p, sk, "A", 0, 1, "original A", nil)
			r4PutDraft(t, p, sk, "B", 1, 1, "B version presented to A", nil)
			if r := r4PutDraft(t, p, sk, "A", 1, 2, "local unsaved", nil); r.Code != http.StatusConflict {
				t.Fatalf("expected initial 409 conflict, got %d", r.Code)
			}
			// B writes unseen v3 before A acts on v2
			r4PutDraft(t, p, sk, "B", 2, 2, "B newer unseen", nil)

			switch op {
			case "keep":
				res := r4PutDraft(t, p, sk, "A", 2, 3, "local unsaved", map[string]any{"force": true})
				if res.Code != http.StatusConflict {
					t.Fatalf("force PUT with stale baseRev=2 must fail 409 against rev=3, got %d %s", res.Code, res.Body.String())
				}
			case "delete_no_base":
				rec := httptest.NewRecorder()
				p.HandleDrafts(rec, httptest.NewRequest(
					http.MethodDelete,
					"/gateway/drafts?scopeKey="+sk+"&writerId=A&deviceId=A&reason=deleted&clientSeq=3&force=1",
					nil,
				))
				if rec.Code != http.StatusConflict {
					t.Fatalf("force DELETE without baseRev must fail 409 against rev=3, got %d %s", rec.Code, rec.Body.String())
				}
			case "delete_stale_base":
				rec := httptest.NewRecorder()
				p.HandleDrafts(rec, httptest.NewRequest(
					http.MethodDelete,
					"/gateway/drafts?scopeKey="+sk+"&writerId=A&deviceId=A&reason=deleted&clientSeq=3&baseRev=2&force=1",
					nil,
				))
				if rec.Code != http.StatusConflict {
					t.Fatalf("force DELETE with stale baseRev=2 must fail 409 against rev=3, got %d %s", rec.Code, rec.Body.String())
				}
			}

			r4AssertLiveDraftAcrossReads(t, p, sk, 3, "B newer unseen")

			// Positive case: once user sees rev=3 and submits baseRev=3, force override / delete is allowed.
			if op == "keep" {
				okRec := r4PutDraft(t, p, sk, "A", 3, 4, "A explicitly chose local after seeing v3", map[string]any{"force": true})
				if okRec.Code != http.StatusOK {
					t.Fatalf("force PUT with seen baseRev=3 must succeed 200, got %d %s", okRec.Code, okRec.Body.String())
				}
				r4AssertLiveDraftAcrossReads(t, p, sk, 4, "A explicitly chose local after seeing v3")
			} else {
				okDel := httptest.NewRecorder()
				p.HandleDrafts(okDel, httptest.NewRequest(
					http.MethodDelete,
					"/gateway/drafts?scopeKey="+sk+"&writerId=A&deviceId=A&reason=deleted&clientSeq=4&baseRev=3&force=1",
					nil,
				))
				if okDel.Code != http.StatusOK {
					t.Fatalf("force DELETE with seen baseRev=3 must succeed 200, got %d %s", okDel.Code, okDel.Body.String())
				}
			}
		})
	}
}

func TestReview24R4_F07_UnifiedClientMessageIDAndUnknownLockRetention(t *testing.T) {
	t.Run("legacy_X_Mgy_Client_Msg_Id_enters_idempotency_and_echoes", func(t *testing.T) {
		p := r4TestEnv(t)
		const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
		const cid = "11111111-2222-3333-4444-555555555555"
		const msgID = "cmsg-r4-f07-alias"
		calls := 0
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodPost, "/api"+path, strings.NewReader(`{"cascadeId":"`+cid+`","items":[{"text":"first message"}]}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Mgy-Client-Msg-Id", msgID)
			rec := httptest.NewRecorder()
			p.handleSendUserCascadeMessage(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.ReadAll(r.Body)
				calls++
				w.Header().Set("Content-Type", "application/json")
				if i == 0 {
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = io.WriteString(w, `{"error":"upstream outcome not known"}`)
				} else {
					w.WriteHeader(http.StatusOK)
					_, _ = io.WriteString(w, `{"messageId":"duplicate"}`)
				}
			}), path, 44999, "test")
			if rec.Header().Get("X-Client-Message-Id") != msgID {
				t.Fatalf("attempt %d missing X-Client-Message-Id echo: %q", i+1, rec.Header().Get("X-Client-Message-Id"))
			}
			if rec.Header().Get(HeaderMgySendStatus) != SendStatusUnknown {
				t.Fatalf("attempt %d status=%q, want %q", i+1, rec.Header().Get(HeaderMgySendStatus), SendStatusUnknown)
			}
		}
		if calls != 1 {
			t.Fatalf("expected strictly 1 upstream write via X-Mgy-Client-Msg-Id, got %d", calls)
		}
	})

	t.Run("conflicting_client_message_id_headers_rejected_400", func(t *testing.T) {
		p := r4TestEnv(t)
		const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
		calls := 0
		req := httptest.NewRequest(http.MethodPost, "/api"+path, strings.NewReader(`{"cascadeId":"cid-conflict","clientMessageId":"id-body","items":[{"text":"hi"}]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Message-Id", "id-hdr-a")
		req.Header.Set("X-Mgy-Client-Msg-Id", "id-hdr-b")
		rec := httptest.NewRecorder()
		p.handleSendUserCascadeMessage(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusOK)
		}), path, 44999, "test")
		if rec.Code != http.StatusBadRequest || calls != 0 || rec.Header().Get(HeaderMgySendStatus) != SendStatusNotForwarded {
			t.Fatalf("conflicting IDs must fail 400 not_forwarded with 0 upstream calls, got code=%d calls=%d status=%q",
				rec.Code, calls, rec.Header().Get(HeaderMgySendStatus))
		}
	})

	for _, kind := range []string{"text/plain", "text/html", "", "application/json"} {
		t.Run("503_blocks_replay_"+strings.ReplaceAll(kind, "/", "_"), func(t *testing.T) {
			_, _ = setupIsolatedDraftEnv(t)
			var calls atomic.Int32
			p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
				c := http.StatusOK
				hdr := http.Header{"Content-Type": {"application/json"}}
				reply := "{}"
				if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
					b, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(b), "one message") {
						return nil, fmt.Errorf("unexpected body")
					}
					if calls.Add(1) == 1 {
						c = http.StatusServiceUnavailable
						reply = "temporary error"
						if kind == "application/json" {
							reply = `{"error":"temporary error"}`
						}
						hdr = make(http.Header)
						if kind != "" {
							hdr.Set("Content-Type", kind)
						}
					} else {
						reply = `{"messageId":"copy-2"}`
					}
				}
				return &http.Response{StatusCode: c, Header: hdr, Body: io.NopCloser(strings.NewReader(reply)), Request: r}, nil
			})
			t.Cleanup(p.Shutdown)

			for i := 1; i <= 2; i++ {
				r := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"cascadeId":"r4-f07-msg","items":[{"text":"one message"}]}`))
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-Client-Message-Id", "id-17")
				w := httptest.NewRecorder()
				p.ServeHTTP(w, r)
				if w.Code != http.StatusServiceUnavailable || w.Header().Get(HeaderMgySendStatus) != SendStatusUnknown {
					t.Fatalf("kind=%q attempt=%d expected 503 unknown, got %d %q", kind, i, w.Code, w.Header().Get(HeaderMgySendStatus))
				}
			}
			if calls.Load() != 1 {
				t.Fatalf("kind=%q expected 1 upstream write, got %d", kind, calls.Load())
			}
		})
	}
}

func TestReview24R4_F07_Invalid200AndWSNegativeTerminalPreserveDraft(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"business_error", `{"ok":false,"code":13,"error":"rejected","messageId":"req-1"}`},
		{"unverified_empty_json", `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := r4TestEnv(t)
			cid := "r4-f07-inv-" + tc.name
			sk := "conv:" + cid
			r4PutDraft(t, p, sk, "A", 0, 1, "unsent A", nil)
			rec := r4SendMessage(t, p, cid, "unsent A", tc.body, map[string]string{
				HeaderMgyDraftBaseRev:      "1",
				HeaderMgyDraftOriginWriter: "A",
			}, nil)
			if rec.Header().Get(HeaderMgySendStatus) == SendStatusAccepted {
				t.Fatalf("must NOT mark %s body %q as accepted", tc.name, tc.body)
			}
			r4AssertLiveDraftAcrossReads(t, p, sk, 1, "unsent A")
		})
	}

	t.Run("ws_negative_terminals_including_large_frame", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			frame string
		}{
			{"httpStatus_503", `{"streamId":"s","type":"end","httpStatus":503}`},
			{"result_ok_false", `{"streamId":"s","type":"end","result":{"ok":false}}`},
			{"top_ok_false", `{"streamId":"s","type":"end","ok":false}`},
			{"oversized_140kb_error", `{"streamId":"s","type":"end","note":"` + strings.Repeat("a", 140000) + `","code":13}`},
			{"truncated_incomplete_json", `{"streamId":"s","type":"end","note":"unterminated`},
		} {
			info := inspectUpstreamWSFrame(websocket.TextMessage, []byte(tc.frame))
			if info.isTerminal && !info.isErr {
				t.Fatalf("WS frame %s must NOT confirm send (isTerminal=%v isErr=%v)", tc.name, info.isTerminal, info.isErr)
			}
		}
	})
}
