package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestReview23R3_Upstream5xxAfterBodyReadMarksOutcomeUnknownAndPreservesDraft(t *testing.T) {
	const sendPath = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"

	// 1. Upstream reads request body (may have already committed side effects) and returns 5xx or 408:
	// MUST record SendLedgerStateUnknown / X-Mgy-Send-Status: unknown, block same-ID re-dispatch, and preserve draft.
	for _, code := range []int{
		http.StatusInternalServerError, // 500
		http.StatusBadGateway,          // 502
		http.StatusServiceUnavailable,  // 503
		http.StatusGatewayTimeout,      // 504
		http.StatusRequestTimeout,      // 408
	} {
		t.Run(fmt.Sprintf("UpstreamHTTP_%d_AfterBodyRead", code), func(t *testing.T) {
			_, _ = setupIsolatedDraftEnv(t)

			var upstreamSideEffects atomic.Int32
			p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
					body, _ := io.ReadAll(r.Body)
					if strings.Contains(string(body), "deploy critical patch") {
						upstreamSideEffects.Add(1)
					}
					return &http.Response{
						StatusCode: code,
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":"upstream fault after commit"}`)),
						Request:    r,
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{}`)),
					Request:    r,
				}, nil
			})

			cid := fmt.Sprintf("cid-r3-y01-%d", code)
			scopeKey := "conv:" + cid
			msgID := fmt.Sprintf("r3-msg-%d", code)

			putRec := doDraftPut(t, p, map[string]any{
				"scopeKey":    scopeKey,
				"baseRev":     0,
				"deviceId":    "dev-r3-y01",
				"writerId":    "writer-r3-y01",
				"sessionId":   "sess-r3-y01",
				"clientSeq":   1,
				"deviceLabel": "Desktop Web",
				"text":        "deploy critical patch",
			})
			if putRec.Code != http.StatusOK {
				t.Fatalf("seed draft failed: %d %s", putRec.Code, putRec.Body.String())
			}

			payload := fmt.Sprintf(`{"cascadeId":%q,"items":[{"text":"deploy critical patch"}]}`, cid)
			req := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Client-Message-Id", msgID)
			req.Header.Set(HeaderMgyDraftScope, scopeKey)
			req.Header.Set(HeaderMgyDraftBaseRev, "1")
			req.Header.Set(HeaderMgyDraftOriginWriter, "writer-r3-y01")
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)

			if rec.Code != code {
				t.Fatalf("HTTP status = %d, want %d (body=%s)", rec.Code, code, rec.Body.String())
			}
			if gotStatus := rec.Header().Get(HeaderMgySendStatus); gotStatus != SendStatusUnknown {
				t.Fatalf("X-Mgy-Send-Status = %q, want %q", gotStatus, SendStatusUnknown)
			}
			if gotErr := rec.Header().Get(HeaderMgyError); gotErr == "" {
				t.Fatalf("expected X-Mgy-Error header to be preserved on HTTP %d", code)
			}
			if got := upstreamSideEffects.Load(); got != 1 {
				t.Fatalf("upstreamSideEffects = %d, want 1", got)
			}

			known, state := p.lookupSendDeliveryReceipt("", cid, msgID)
			if !known || state != SendLedgerStateUnknown {
				t.Fatalf("lookupSendDeliveryReceipt = (known=%v, state=%q), want (true, %q)", known, state, SendLedgerStateUnknown)
			}

			receiptReq := httptest.NewRequest(
				http.MethodGet,
				fmt.Sprintf("/gateway/delivery-receipt?cascadeId=%s&clientMsgId=%s", cid, msgID),
				nil,
			)
			receiptRec := httptest.NewRecorder()
			p.HandleDeliveryReceipt(receiptRec, receiptReq)
			if receiptRec.Code != http.StatusOK {
				t.Fatalf("HandleDeliveryReceipt HTTP = %d, want 200", receiptRec.Code)
			}
			var receiptDoc struct {
				Known bool   `json:"known"`
				State string `json:"state"`
			}
			if err := json.Unmarshal(receiptRec.Body.Bytes(), &receiptDoc); err != nil {
				t.Fatalf("decode delivery receipt: %v", err)
			}
			if !receiptDoc.Known || receiptDoc.State != SendLedgerStateUnknown {
				t.Fatalf("GET /gateway/delivery-receipt = %+v, want known=true state=%q", receiptDoc, SendLedgerStateUnknown)
			}

			// Roaming draft MUST remain intact (never deleted on unconfirmed send!).
			draftSnap, ok := readServerDraftSnapshot(scopeKey)
			if !ok || draftSnap.Deleted || draftSnap.Rev != 1 || draftSnap.Text != "deploy critical patch" {
				t.Fatalf("draft must be preserved on HTTP %d unknown outcome, got ok=%v draft=%+v", code, ok, draftSnap)
			}

			// Subsequent retry with the SAME X-Client-Message-Id must be intercepted by unknown ledger (0 extra upstream executions).
			retryReq := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
			retryReq.Header.Set("Content-Type", "application/json")
			retryReq.Header.Set("X-Client-Message-Id", msgID)
			retryRec := httptest.NewRecorder()
			p.ServeHTTP(retryRec, retryReq)
			if got := upstreamSideEffects.Load(); got != 1 {
				t.Fatalf("retry on unknown outcome re-dispatched to upstream! upstreamSideEffects = %d, want 1", got)
			}
			if gotStatus := retryRec.Header().Get(HeaderMgySendStatus); gotStatus != SendStatusUnknown {
				t.Fatalf("replayed unknown X-Mgy-Send-Status = %q, want %q", gotStatus, SendStatusUnknown)
			}
		})
	}

	// 2. Control A: Provable pre-connect dial refusal (ECONNREFUSED, 0 body bytes read) MUST remain not_forwarded and allow retry.
	t.Run("PreConnectECONNREFUSED_StaysNotForwarded", func(t *testing.T) {
		_, _ = setupIsolatedDraftEnv(t)

		var attempts atomic.Int32
		p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
				if attempts.Add(1) == 1 {
					return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
				}
				_, _ = io.ReadAll(r.Body)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		})

		const payload = `{"cascadeId":"cid-r3-dial","items":[{"text":"hello after dial fail"}]}`
		req1 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
		req1.Header.Set("Content-Type", "application/json")
		req1.Header.Set("X-Client-Message-Id", "r3-dial-m1")
		rec1 := httptest.NewRecorder()
		p.ServeHTTP(rec1, req1)

		if got := rec1.Header().Get(HeaderMgySendStatus); got != SendStatusNotForwarded {
			t.Fatalf("pre-connect failure X-Mgy-Send-Status = %q, want %q", got, SendStatusNotForwarded)
		}
		if known, state := p.lookupSendDeliveryReceipt("", "cid-r3-dial", "r3-dial-m1"); !known || state != SendLedgerStateNotForwarded {
			t.Fatalf("pre-connect receipt = (known=%v, state=%q), want (true, %q)", known, state, SendLedgerStateNotForwarded)
		}

		// Same clientMsgID safely succeeds once upstream accepts connection.
		req2 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-Client-Message-Id", "r3-dial-m1")
		rec2 := httptest.NewRecorder()
		p.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK || rec2.Header().Get(HeaderMgySendStatus) != SendStatusAccepted {
			t.Fatalf("retry after pre-connect failure got HTTP %d status=%q, want 200 accepted",
				rec2.Code, rec2.Header().Get(HeaderMgySendStatus))
		}
	})

	// 3. Control B: Definite protocol rejection 4xx (excluding 408) MUST remain not_forwarded.
	for _, code := range []int{
		http.StatusBadRequest,          // 400
		http.StatusUnauthorized,        // 401
		http.StatusForbidden,           // 403
		http.StatusNotFound,            // 404
		http.StatusUnprocessableEntity, // 422
		http.StatusTooManyRequests,     // 429
	} {
		t.Run(fmt.Sprintf("Definite4xx_%d_StaysNotForwarded", code), func(t *testing.T) {
			_, _ = setupIsolatedDraftEnv(t)

			p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
					_, _ = io.ReadAll(r.Body)
					return &http.Response{
						StatusCode: code,
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":"protocol rejected"}`)),
						Request:    r,
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{}`)),
					Request:    r,
				}, nil
			})

			cid := fmt.Sprintf("cid-r3-4xx-%d", code)
			msgID := fmt.Sprintf("r3-4xx-m-%d", code)
			payload := fmt.Sprintf(`{"cascadeId":%q,"items":[{"text":"bad req"}]}`, cid)
			req := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Client-Message-Id", msgID)
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)

			if rec.Code != code {
				t.Fatalf("HTTP status = %d, want %d", rec.Code, code)
			}
			if got := rec.Header().Get(HeaderMgySendStatus); got != SendStatusNotForwarded {
				t.Fatalf("HTTP %d X-Mgy-Send-Status = %q, want %q", code, got, SendStatusNotForwarded)
			}
			if known, state := p.lookupSendDeliveryReceipt("", cid, msgID); !known || state != SendLedgerStateNotForwarded {
				t.Fatalf("HTTP %d receipt = (known=%v, state=%q), want (true, %q)", code, known, state, SendLedgerStateNotForwarded)
			}
		})
	}
}
