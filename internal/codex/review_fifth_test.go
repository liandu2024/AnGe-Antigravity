package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func approvalDecision(p *PendingApproval) string {
	return string(mustJSON(map[string]any{"decision": "accept", "approvalRev": p.ApprovalRev,
		"connEpoch": p.ConnEpoch, "requestId": p.RequestID, "contentHash": p.ContentHash, "previewToken": p.PreviewToken}))
}

func observedDecision(t *testing.T, s *Service, key string) string {
	t.Helper()
	for _, p := range s.State().PendingApprovals("") {
		if p.ApprovalKey == key {
			return approvalDecision(p)
		}
	}
	t.Fatalf("no such pending approval %s", key)
	return ""
}

func TestFullApprovalRequiresCurrentPreview(t *testing.T) {
	wire := make(chan string, 4)
	s := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method == "" {
			wire <- string(e.ID)
			return ""
		}
		return `"result":{"thread":{"id":"a","turns":[]}}`
	})
	command := "echo " + strings.Repeat("x", 650<<10) + " TAIL"
	request := func(cmd string) {
		s.state.HandleServerRequest(mustJSON(11), "item/commandExecution/requestApproval", mustJSON(map[string]any{"threadId": "a", "turnId": "t", "itemId": "i", "command": cmd}))
	}
	request(command)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest(method, "/gateway/codex/"+path, strings.NewReader(body)))
		return w
	}
	var res struct {
		Thread ThreadDetail `json:"thread"`
	}
	if err := json.Unmarshal(do("GET", "threads/a", "").Body.Bytes(), &res); err != nil || len(res.Thread.PendingApprovals) != 1 {
		t.Fatalf("missing approval: %v", err)
	}
	p := res.Thread.PendingApprovals[0]
	if !p.PreviewIncomplete || p.PreviewToken != "" || strings.Contains(p.Command, "TAIL") {
		t.Fatal("truncated preview must not carry consent token")
	}
	path := "approvals/" + url.PathEscape(p.ApprovalKey)
	if got := do("POST", path, approvalDecision(p)); got.Code != 409 {
		t.Fatalf("accepted abbreviated approval: %d", got.Code)
	}
	q := fmt.Sprintf("?approvalRev=%d&connEpoch=%d&requestId=%s&contentHash=%s", p.ApprovalRev, p.ConnEpoch, p.RequestID, p.ContentHash)
	var full struct {
		Approval *PendingApproval `json:"approval"`
	}
	if err := json.Unmarshal(do("GET", path+q, "").Body.Bytes(), &full); err != nil || full.Approval == nil || full.Approval.Command != command || full.Approval.PreviewToken == "" || full.Approval.PreviewIncomplete {
		t.Fatalf("cannot recover complete preview: %v", err)
	}
	body := approvalDecision(full.Approval)
	for i := 0; i < 2; i++ {
		if w := do("POST", path, body); w.Code != 200 {
			t.Fatalf("valid submission=%d %s", w.Code, w.Body.String())
		}
	}
	select {
	case id := <-wire:
		if id != "11" {
			t.Fatalf("wrong approval %q", id)
		}
	case <-time.After(time.Second):
		t.Fatal("no response")
	}
	request("echo changed")
	if w := do("GET", path+q, ""); w.Code != 409 {
		t.Fatalf("recovered stale approval: %d", w.Code)
	}
	if w := do("POST", path, body); w.Code != 409 {
		t.Fatalf("accepted stale approval: %d", w.Code)
	}
	select {
	case <-wire:
		t.Fatal("extra response")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestRevokedApprovalCannotCommitAfterWriterWait(t *testing.T) {
	wire := make(chan string, 2)
	s := review23PipeService(t, func(e rpcEnvelope) string { wire <- string(e.ID); return "" })
	request := func(command string) {
		s.state.HandleServerRequest(mustJSON(11), "item/commandExecution/requestApproval", mustJSON(map[string]any{"threadId": "a", "turnId": "t", "itemId": "i", "command": command}))
	}
	request("echo one")
	p := s.state.PendingApprovals("a")[0]
	sem := s.conn.getWriteSem()
	<-sem
	done := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest("POST", "/gateway/codex/approvals/"+p.ApprovalKey, strings.NewReader(approvalDecision(p))))
		done <- w.Code
	}()
	deadline := time.Now().Add(time.Second)
	for s.state.PendingApprovals("a")[0].Status != "submitting" {
		if time.Now().After(deadline) {
			sem <- struct{}{}
			t.Fatal("decision never queued")
		}
		time.Sleep(time.Millisecond)
	}
	s.state.HandleNotification("serverRequest/resolved", json.RawMessage(`{"threadId":"a","requestId":11}`))
	request("echo two")
	sem <- struct{}{}
	if code := <-done; code != 409 {
		t.Fatalf("stale decision returned %d", code)
	}
	select {
	case id := <-wire:
		t.Fatalf("revoked decision written to %s", id)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestHistoryChunkRoundTripAndContinuity(t *testing.T) {
	parts := make([]string, 30)
	for i := range parts {
		parts[i] = fmt.Sprintf("%d🔨", i) + strings.Repeat("<", 40<<10)
	}
	target := TurnSnapshot{ID: "large", Status: "completed", Items: []TurnItemSnapshot{{ID: "i", Type: "reasoning", Summary: parts}}}
	prior := TurnSnapshot{ID: "prior", Status: "completed"}
	encoded, err := json.Marshal(target)
	if err != nil {
		t.Fatal(err)
	}
	reply := strings.ReplaceAll(`"result":{"thread":{"id":"a","turns":[`+string(mustJSON(prior))+","+string(encoded)+`]}}`, `\u003c`, "<")
	s := review23PipeService(t, func(e rpcEnvelope) string {
		if e.Method == "thread/read" {
			return reply
		}
		return `"result":{}`
	})
	get := func(suffix string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest("GET", "/gateway/codex/threads/a"+suffix, nil))
		if w.Code != 200 || w.Body.Len() > maxDeliveredThreadTotalBytes {
			t.Fatalf("HTTP %d size %d", w.Code, w.Body.Len())
		}
		return w.Body.Bytes()
	}
	var initial struct {
		Thread ThreadDetail `json:"thread"`
	}
	if err := json.Unmarshal(get(""), &initial); err != nil || !initial.Thread.HistoryTruncated || initial.Thread.NextHistoryCursor == "" {
		t.Fatalf("no cursor %v", err)
	}
	cursor := initial.Thread.NextHistoryCursor
	var assembled bytes.Buffer
	count, total := 0, 0
	older := false
	for n := 0; cursor != "" && n < 16; n++ {
		var page struct {
			Turns []TurnSnapshot `json:"turns"`
			Next  string         `json:"nextCursor"`
			More  bool           `json:"hasMore"`
		}
		if err := json.Unmarshal(get("/turns?cursor="+url.QueryEscape(cursor)), &page); err != nil {
			t.Fatal(err)
		}
		if page.More != (page.Next != "") || cursor == page.Next {
			t.Fatal("cursor stalled")
		}
		for _, turn := range page.Turns {
			if turn.ID == "prior" {
				older = true
				continue
			}
			c := turn.HistoryChunk
			if turn.ID != "large" || c == nil || c.Index != count || c.Total < 2 {
				t.Fatalf("bad segment for turn %s", turn.ID)
			}
			total = c.Total
			count++
			assembled.Write(c.Data)
		}
		cursor = page.Next
	}
	if !older || total != count || cursor != "" || !bytes.Equal(assembled.Bytes(), encoded) {
		t.Fatalf("lost bytes, got %d of %d chunks (%d/%d), prior=%v", count, total, assembled.Len(), len(encoded), older)
	}
}

func TestInvalidReadCannotEraseApprovalOrConfirmRotation(t *testing.T) {
	for _, data := range []string{`{"id":"b","status":"idle","turns":[{"id":"t","status":"completed"}]}`, `{"id":"a"}`} {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/loaded/list" {
				return `"result":{"data":["a"]}`
			}
			if e.Method == "thread/read" || e.Method == "thread/resume" {
				return `"result":{"thread":` + data + `}`
			}
			return `"result":{}`
		})
		s.bootstrapConnectedState(context.Background(), s.conn)
		if s.canSafelyRotateConn(s.conn) {
			t.Fatalf("accepted ambiguous state %s", data)
		}
	}
}

func TestTurnStartConflictingProofAndOldTurn(t *testing.T) {
	for _, result := range []string{
		`{"turn":{"id":"t","status":"completed"}}`,
		`{"threadId":"b","turn":{"id":"n","status":"completed"}}`,
		`{"turn":{"id":"n","status":"completed","clientSubmissionId":"one","submissionId":"other"}}`,
	} {
		s := review23PipeService(t, func(e rpcEnvelope) string {
			if e.Method == "thread/resume" {
				return `"result":{"thread":{"id":"a","turns":[{"id":"t","status":"completed"}]}}`
			}
			return `"result":` + result
		})
		if _, err := s.StartTurn(context.Background(), StartTurnParams{ThreadID: "a", Prompt: "hi", ClientSubmissionID: "one"}, false); err == nil {
			t.Fatalf("accepted %s", result)
		}
	}
	for _, ids := range [][2]string{{"one", "other"}, {"other", "one"}, {"one", "one"}} {
		tr := TurnSnapshot{ClientSubmissionID: ids[0], Items: []TurnItemSnapshot{{Type: "userMessage", ClientSubmissionID: ids[1], Text: "hi"}}}
		if ok := turnMatchesSubmissionProof(tr, "one", []TurnInputItem{{Type: "text", Text: "hi"}}); ok != (ids[0] == ids[1]) {
			t.Fatalf("conflicting receipt %v accepted=%v", ids, ok)
		}
	}
}

func TestAdmissionAndRotationAreMutuallyExclusive(t *testing.T) {
	s := NewStateStore(StateCallbacks{})
	s.SetActivityCalibrated(true)
	epoch := s.CurrentConnEpoch()
	if s.reserveRotation(epoch - 1) {
		t.Fatal("old connection reserved restart")
	}
	permit := s.BeginInFlightTurnWrite("a", "one")
	if permit == 0 || s.reserveRotation(epoch) {
		t.Fatal("new write lost restart protection")
	}
	s.EndInFlightTurnWrite(permit, false)
	if !s.reserveRotation(epoch) {
		t.Fatal("idle daemon could not rotate")
	}
	if s.BeginInFlightTurnWrite("a", "two") != 0 {
		t.Fatal("write admitted after rotation committed")
	}
	s.HandleTransportDisconnect()
	s.AdvanceConnEpoch()
	if s.BeginInFlightTurnWrite("a", "three") == 0 {
		t.Fatal("new connection blocked by old reservation")
	}
}

func TestApprovalResolutionChecksFullIdentity(t *testing.T) {
	s := NewStateStore(StateCallbacks{})
	old := s.CaptureThreadReadWatermark("a")
	s.AdvanceConnEpoch()
	request := func() {
		s.HandleServerRequest(mustJSON(11), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"x","command":"echo test"}`))
	}
	request()
	s.ApplyTurnStartReply("a", TurnSnapshot{ID: "t", Status: "completed"}, old, "old")
	for _, params := range []string{
		`{"threadId":"b","requestId":11}`,
		`{"threadId":"a","requestId":"11"}`,
		`{"threadId":"a","requestId":11,"turnId":"other"}`,
		`{"threadId":"a","requestId":11,"itemId":"other"}`,
	} {
		s.HandleNotification("serverRequest/resolved", json.RawMessage(params))
		if len(s.PendingApprovals("a")) != 1 {
			t.Fatalf("wrong approval removed by %s", params)
		}
	}
	s.HandleNotification("turn/completed", json.RawMessage(`{"threadId":"a","turn":{"id":"t","status":"completed"}}`))
	request()
	if len(s.PendingApprovals("a")) != 0 {
		t.Fatal("late approval revived completed turn")
	}
}

func TestApprovalIndexPagesReachEveryRequest(t *testing.T) {
	s := review23PipeService(t, func(e rpcEnvelope) string { return `"result":{"thread":{"id":"a","turns":[]}}` })
	const count = 2200
	s.state.mu.Lock()
	for i := 0; i < count; i++ {
		key := fmt.Sprintf("a_%04d", i)
		p := PendingApproval{ApprovalKey: key, ThreadID: "a", StartedAtMs: int64(count - i), Command: strings.Repeat("x", 1024), PreviewToken: "full"}
		s.state.approvalsByKey[key] = &approvalRecord{pub: p}
	}
	s.state.mu.Unlock()
	h := NewHandler(s)
	cursor := ""
	seen := make(map[string]bool)
	for page := 0; page < 8; page++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/gateway/codex/threads/a?approvalsCursor="+url.QueryEscape(cursor), nil))
		var res struct {
			Thread ThreadDetail `json:"thread"`
		}
		if w.Code != 200 || w.Body.Len() > maxDeliveredThreadTotalBytes || json.Unmarshal(w.Body.Bytes(), &res) != nil {
			t.Fatalf("page %d status %d size %d", page, w.Code, w.Body.Len())
		}
		for _, p := range res.Thread.PendingApprovals {
			if seen[p.ApprovalKey] || p.PreviewIncomplete != (p.PreviewToken == "") || p.PreviewIncomplete != (p.Command == "") {
				t.Fatalf("invalid or duplicate entry %s", p.ApprovalKey)
			}
			seen[p.ApprovalKey] = true
		}
		next := res.Thread.NextApprovalsCursor
		if next == "" {
			if page == 0 {
				t.Fatal("missing continuation")
			}
			break
		}
		if next == cursor {
			t.Fatal("stalled cursor")
		}
		cursor = next
	}
	if len(seen) != count {
		t.Fatalf("lost requests, got %d/%d", len(seen), count)
	}
}

func TestUnverifiedPreviewCannotReserveApproval(t *testing.T) {
	s := review23PipeService(t, func(e rpcEnvelope) string { return "" })
	s.state.HandleServerRequest(mustJSON(11), "item/commandExecution/requestApproval", json.RawMessage(`{"threadId":"a","turnId":"t","itemId":"i","command":"echo ok"}`))
	p := s.state.PendingApprovals("a")[0]
	p.PreviewToken = ""
	sem := s.conn.getWriteSem()
	<-sem
	defer func() { sem <- struct{}{} }()
	done := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		NewHandler(s).ServeHTTP(w, httptest.NewRequest("POST", "/gateway/codex/approvals/"+p.ApprovalKey, strings.NewReader(approvalDecision(p))))
		done <- w.Code
	}()
	select {
	case code := <-done:
		if code != 409 || s.state.PendingApprovals("a")[0].Status == "submitting" {
			t.Fatalf("invalid preview returned %d or reserved approval", code)
		}
	case <-time.After(time.Second):
		t.Fatal("invalid preview waited for RPC writer")
	}
}
