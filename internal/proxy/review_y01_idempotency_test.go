package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func newY01InMemoryProxy(t *testing.T, rt func(r *http.Request) (*http.Response, error)) *Proxy {
	t.Helper()
	tr := &mockComparableTransport{fn: rt}
	p := &Proxy{
		disableSlashWarm: true,
		msgDedup:         make(map[string]time.Time),
		cascadeDedup:     make(map[string]cascadeDedupEntry),
		shortClient:      &http.Client{Timeout: 2 * time.Second, Transport: tr},
		mediumClient:     &http.Client{Timeout: 10 * time.Second, Transport: tr},
		longClient:       &http.Client{Timeout: 60 * time.Second, Transport: tr},
	}
	// Wire ReverseProxy backed by in-memory RoundTripper so tests run offline without socket bind.
	p.transport = nil
	p.updateUpstream(inspector.InstanceInfo{
		Port:      49501,
		CSRFToken: "test-csrf",
		IsHealthy: true,
	})
	p.mu.Lock()
	if p.activeProxy != nil {
		p.activeProxy.Transport = tr
	}
	p.mu.Unlock()
	return p
}

func TestY01_SendUserCascadeMessageCooperativeIdempotencyInFlightAndCompleted(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstreamStarted := make(chan struct{})
	releaseUpstream := make(chan struct{})

	p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
		hdr := make(http.Header)
		hdr.Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		}
		n := upstreamCalls.Add(1)
		if n == 1 {
			close(upstreamStarted)
			<-releaseUpstream
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    r,
		}, nil
	})

	const sendPath = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	const payloadA = `{"cascadeId":"cascade-y01-a","items":[{"text":"hello once"}]}`

	// 1. Client #1 sends request with X-Client-Message-Id and times out / disconnects while upstream is still running.
	ctx1, cancel1 := context.WithCancel(context.Background())
	req1 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payloadA)).WithContext(ctx1)
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", "yc-msg-001")
	rec1 := httptest.NewRecorder()

	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		p.ServeHTTP(rec1, req1)
	}()

	select {
	case <-upstreamStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request 1 did not start")
	}

	// Simulate client #1 hitting its 6s read timeout while gateway continues upstream via context.WithoutCancel.
	cancel1()

	// 2. Client #2 sends an idempotent confirmation retry with the SAME (cascadeId, X-Client-Message-Id)
	// while upstream #1 is STILL in-flight. It MUST wait for upstream #1 rather than returning before completion
	// or dispatching a second upstream call.
	retry2Done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req2 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payloadA))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-Client-Message-Id", "yc-msg-001")
		rec2 := httptest.NewRecorder()
		p.ServeHTTP(rec2, req2)
		retry2Done <- rec2
	}()

	// Give retry #2 60ms: because upstream #1 has not been released yet, retry #2 must STILL be waiting on in-flight!
	select {
	case earlyRec := <-retry2Done:
		close(releaseUpstream)
		<-done1
		t.Fatalf("idempotent retry returned prematurely (HTTP %d, body=%q) while initial upstream call was still in-flight",
			earlyRec.Code, earlyRec.Body.String())
	case <-time.After(60 * time.Millisecond):
	}

	// Now upstream #1 finishes (simulating completion at 7s).
	close(releaseUpstream)
	<-done1

	var rec2 *httptest.ResponseRecorder
	select {
	case rec2 = <-retry2Done:
	case <-time.After(2 * time.Second):
		t.Fatal("retry #2 did not complete after upstream finished")
	}
	if rec2.Code != http.StatusOK {
		t.Fatalf("retry #2 HTTP = %d, want 200 (body=%s)", rec2.Code, rec2.Body.String())
	}
	if got := upstreamCalls.Load(); got != 1 {
		t.Fatalf("upstream SendUserCascadeMessage calls = %d, want 1", got)
	}

	// 3. A subsequent completed-state retry with the same (cascadeId, clientMsgId) returns 200 immediately without calling upstream.
	req3 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payloadA))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Client-Message-Id", "yc-msg-001")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("completed retry #3 HTTP = %d, want 200", rec3.Code)
	}
	if got := upstreamCalls.Load(); got != 1 {
		t.Fatalf("upstream calls after completed retry = %d, want 1", got)
	}

	// 4. Scoped by (cascadeId, clientMsgId): the same clientMsgId on a DIFFERENT cascadeId must be forwarded cleanly.
	const payloadB = `{"cascadeId":"cascade-y01-b","items":[{"text":"different cascade"}]}`
	reqB := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payloadB))
	reqB.Header.Set("Content-Type", "application/json")
	reqB.Header.Set("X-Client-Message-Id", "yc-msg-001")
	recB := httptest.NewRecorder()
	p.ServeHTTP(recB, reqB)
	if recB.Code != http.StatusOK {
		t.Fatalf("cascade B HTTP = %d, want 200", recB.Code)
	}
	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("expected different cascadeId to dispatch upstream (calls=%d, want 2)", got)
	}
}

func TestY01_SendUserCascadeMessageInFlightFailureDoesNotFakeSuccessAndAllowsRetry(t *testing.T) {
	var upstreamCalls atomic.Int32
	started1 := make(chan struct{})
	release1 := make(chan struct{})

	p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
		hdr := make(http.Header)
		hdr.Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		}
		n := upstreamCalls.Add(1)
		if n == 1 {
			close(started1)
			<-release1
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     hdr,
				Body:       io.NopCloser(strings.NewReader(`{"error":"temporary upstream failure"}`)),
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(`{"recovered":true}`)),
			Request:    r,
		}, nil
	})

	const sendPath = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	const payload = `{"cascadeId":"cascade-y01-fail","items":[{"text":"retry after real failure"}]}`

	var wg sync.WaitGroup
	wg.Add(2)
	rec1 := httptest.NewRecorder()
	rec2 := httptest.NewRecorder()

	go func() {
		defer wg.Done()
		req1 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
		req1.Header.Set("Content-Type", "application/json")
		req1.Header.Set("X-Client-Message-Id", "yc-msg-fail-1")
		p.ServeHTTP(rec1, req1)
	}()

	<-started1

	go func() {
		defer wg.Done()
		req2 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-Client-Message-Id", "yc-msg-fail-1")
		p.ServeHTTP(rec2, req2)
	}()

	time.Sleep(40 * time.Millisecond)
	close(release1)
	wg.Wait()

	if rec1.Code != http.StatusServiceUnavailable || rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected both coalesced in-flight callers to observe HTTP 503 failure, got rec1=%d rec2=%d",
			rec1.Code, rec2.Code)
	}
	if got := upstreamCalls.Load(); got != 1 {
		t.Fatalf("expected single coalesced upstream call during failure, got %d", got)
	}

	// Next retry after failed in-flight call must NOT be stuck; it must reach upstream and succeed.
	req3 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Client-Message-Id", "yc-msg-fail-1")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected post-failure retry to succeed with 200, got %d (%s)", rec3.Code, rec3.Body.String())
	}
	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("expected post-failure retry to hit upstream (calls=%d, want 2)", got)
	}
}
