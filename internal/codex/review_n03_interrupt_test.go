package codex

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestN03_InterruptTurnRequiresExplicitMatchingTurnID(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sR.Close()
	defer s2cW.Close()

	svc := NewService(ServiceConfig{GOOS: "darwin"})
	defer svc.Stop()

	conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
	defer conn.Close()
	svc.mu.Lock()
	svc.enabled = true
	svc.conn = conn
	svc.mu.Unlock()

	var (
		interruptRPCCalls atomic.Int32
		paramsMu          sync.Mutex
		lastInterruptArgs map[string]any
	)

	go func() {
		dec := json.NewDecoder(c2sR)
		for {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := dec.Decode(&msg); err != nil {
				return
			}
			if len(msg.ID) == 0 || msg.Method == "" {
				continue
			}
			if msg.Method == "turn/interrupt" {
				interruptRPCCalls.Add(1)
				var p map[string]any
				_ = json.Unmarshal(msg.Params, &p)
				paramsMu.Lock()
				lastInterruptArgs = p
				paramsMu.Unlock()
			}
			b, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"result":  map[string]any{},
			})
			_, _ = s2cW.Write(append(b, '\n'))
		}
	}()

	h := NewHandler(svc)

	// 1. Thread has NO active turn (idle): non-empty turnId -> 409 Conflict & 0 upstream RPCs; empty turnId -> 400 & 0 RPCs
	recIdleEmpty := httptest.NewRecorder()
	h.ServeHTTP(recIdleEmpty, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_1/interrupt", strings.NewReader(`{"turnId":""}`)))
	if recIdleEmpty.Code != http.StatusBadRequest || interruptRPCCalls.Load() != 0 {
		t.Fatalf("idle empty turnId expected 400 & 0 RPCs, got code=%d rpcs=%d body=%s",
			recIdleEmpty.Code, interruptRPCCalls.Load(), recIdleEmpty.Body.String())
	}

	recIdleStale := httptest.NewRecorder()
	h.ServeHTTP(recIdleStale, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_1/interrupt", strings.NewReader(`{"turnId":"t1"}`)))
	if recIdleStale.Code != http.StatusConflict || interruptRPCCalls.Load() != 0 {
		t.Fatalf("idle thread with turnId=t1 expected 409 & 0 RPCs, got code=%d rpcs=%d body=%s",
			recIdleStale.Code, interruptRPCCalls.Load(), recIdleStale.Body.String())
	}

	// 2. Start active turn "t1": empty/missing/malformed turnId MUST NOT auto-fill "t1" -> 400 & 0 upstream RPCs!
	svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
		"threadId": "thr_1",
		"turn":     map[string]any{"id": "t1", "status": "inProgress"},
	}))
	if got := svc.State().ActiveTurnID("thr_1"); got != "t1" {
		t.Fatalf("expected active turn t1, got %q", got)
	}

	for _, badBody := range []string{"", `{}`, `{"turnId":""}`, `{"turnId":"   "}`, `{"turnId":`} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/thr_1/interrupt", strings.NewReader(badBody)))
		if rec.Code != http.StatusBadRequest || interruptRPCCalls.Load() != 0 {
			t.Fatalf("active t1 with body=%q expected 400 & 0 RPCs, got code=%d rpcs=%d body=%s",
				badBody, rec.Code, interruptRPCCalls.Load(), rec.Body.String())
		}
	}

	if err := svc.InterruptTurn(context.Background(), "thr_1", "   "); !errors.Is(err, ErrTurnIDRequired) || interruptRPCCalls.Load() != 0 {
		t.Fatalf("Service.InterruptTurn empty turnId expected ErrTurnIDRequired & 0 RPCs, got err=%v rpcs=%d", err, interruptRPCCalls.Load())
	}

	// 3. Turn rotates t1 -> t2 (t1 completed, t2 started): stale interrupt for "t1" MUST return 409 & 0 upstream RPCs!
	svc.State().HandleNotification("turn/completed", mustJSON(map[string]any{
		"threadId": "thr_1",
		"turn":     map[string]any{"id": "t1", "status": "completed"},
	}))
	svc.State().HandleNotification("turn/started", mustJSON(map[string]any{
		"threadId": "thr_1",
		"turn":     map[string]any{"id": "t2", "status": "inProgress"},
	}))
	if got := svc.State().ActiveTurnID("thr_1"); got != "t2" {
		t.Fatalf("expected active turn t2, got %q", got)
	}

	recDrifted := httptest.NewRecorder()
	h.ServeHTTP(recDrifted, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/cx_thr_1/interrupt", strings.NewReader(`{"turnId":"t1"}`)))
	if recDrifted.Code != http.StatusConflict || interruptRPCCalls.Load() != 0 {
		t.Fatalf("drifted turnId=t1 while t2 active expected 409 & 0 RPCs, got code=%d rpcs=%d body=%s",
			recDrifted.Code, interruptRPCCalls.Load(), recDrifted.Body.String())
	}
	if err := svc.InterruptTurn(context.Background(), "cx_thr_1", "t1"); !errors.Is(err, ErrTurnIDMismatch) || interruptRPCCalls.Load() != 0 {
		t.Fatalf("Service.InterruptTurn mismatched turnId expected ErrTurnIDMismatch & 0 RPCs, got err=%v rpcs=%d", err, interruptRPCCalls.Load())
	}

	// 4. Matching turnId="t2" -> 200 OK & exactly 1 upstream turn/interrupt RPC carrying threadId="thr_1", turnId="t2"
	recMatch := httptest.NewRecorder()
	h.ServeHTTP(recMatch, httptest.NewRequest(http.MethodPost, "/gateway/codex/threads/cx_thr_1/interrupt", strings.NewReader(`{"turnId":"t2"}`)))
	if recMatch.Code != http.StatusOK || interruptRPCCalls.Load() != 1 {
		t.Fatalf("matching turnId=t2 expected 200 & 1 RPC, got code=%d rpcs=%d body=%s",
			recMatch.Code, interruptRPCCalls.Load(), recMatch.Body.String())
	}
	paramsMu.Lock()
	gotThreadID, _ := lastInterruptArgs["threadId"].(string)
	gotTurnID, _ := lastInterruptArgs["turnId"].(string)
	paramsMu.Unlock()
	if gotThreadID != "thr_1" || gotTurnID != "t2" {
		t.Fatalf("expected upstream turn/interrupt params {threadId:thr_1, turnId:t2}, got %+v", lastInterruptArgs)
	}
}
