package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReview23R3B4_G05_ContextMeterBindsUpstreamIdentityAndSingleflight(t *testing.T) {
	resetContextMeterCacheForTest := func() {
		contextMeterCacheMu.Lock()
		contextMeterCache = make(map[string]contextMeterCacheEntry)
		contextMeterCacheMu.Unlock()
	}
	resetContextMeterCacheForTest()
	t.Cleanup(resetContextMeterCacheForTest)

	var callsA, callsB, callsToken2 atomic.Int32
	slowGateB := make(chan struct{})
	var blockB atomic.Bool

	p := newY01InMemoryProxy(t, func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    req,
			}, nil
		}
		token := req.Header.Get("X-Codeium-Csrf-Token")
		hostPort := req.URL.Port()
		tokens := 100
		switch {
		case hostPort == "49501" && token == "csrf-a1":
			callsA.Add(1)
			tokens = 100
		case hostPort == "49501" && token == "csrf-a2":
			callsToken2.Add(1)
			tokens = 350
		case hostPort == "49502" && token == "csrf-b":
			callsB.Add(1)
			if blockB.Load() {
				<-slowGateB
			}
			tokens = 700
		}
		payload := fmt.Sprintf(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M37","usage":{"inputTokens":%d,"outputTokens":20},"chatStartMetadata":{"contextWindowMetadata":{"estimatedTokensUsed":%d}}}}]}`, tokens, tokens+20)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(payload)),
			Request:    req,
		}, nil
	})
	t.Cleanup(p.Shutdown)

	const cid = "r3-b4-g05-meter"

	// 1) Upstream A (port 49501, token csrf-a1) -> 100 inputTokens; immediate second read hits cache (callsA == 1).
	p.SetTestUpstream(49501, "csrf-a1")
	itemA1 := p.fetchUpstreamGeneratorMetadata(cid, 49501, "csrf-a1")
	if itemA1 == nil || itemA1.InputTokens != 100 {
		t.Fatalf("G05: upstream A first read got %+v, want InputTokens=100", itemA1)
	}
	itemA1Cached := p.fetchUpstreamGeneratorMetadata(cid, 49501, "csrf-a1")
	if itemA1Cached == nil || itemA1Cached.InputTokens != 100 || callsA.Load() != 1 {
		t.Fatalf("G05: same-upstream repeat read should hit cache (callsA=%d, item=%+v)", callsA.Load(), itemA1Cached)
	}

	// 2) Same port 49501, rotated CSRF token csrf-a2 (e.g. CLI respawn on same port) -> MUST miss A1 cache and read 350!
	p.SetTestUpstream(49501, "csrf-a2")
	itemA2 := p.fetchUpstreamGeneratorMetadata(cid, 49501, "csrf-a2")
	if itemA2 == nil || itemA2.InputTokens != 350 || callsToken2.Load() != 1 {
		t.Fatalf("G05: token rotation on same port returned InputTokens=%v callsToken2=%d, want 350 and 1", itemA2, callsToken2.Load())
	}

	// 3) Switch to Upstream B (port 49502, token csrf-b) with concurrent callers -> singleflight coalesces to 1 call returning 700!
	blockB.Store(true)
	p.SetTestUpstream(49502, "csrf-b")
	const workers = 6
	results := make([]*ContextMeterItem, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = p.fetchUpstreamGeneratorMetadata(cid, 49502, "csrf-b")
		}(i)
	}
	deadline := time.Now().Add(time.Second)
	for callsB.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(slowGateB)
	wg.Wait()

	if got := callsB.Load(); got != 1 {
		t.Fatalf("G05: concurrent callers after switch should coalesce via singleflight to 1 upstream call, got %d", got)
	}
	for i, it := range results {
		if it == nil || it.InputTokens != 700 {
			t.Fatalf("G05: worker %d got %+v, want InputTokens=700", i, it)
		}
	}

	// 4) ClearUpstream + re-bind back to (49501, csrf-a1) advances upstreamEpoch -> MUST fetch fresh instead of stale entry!
	p.ClearUpstream()
	p.SetTestUpstream(49501, "csrf-a1")
	itemAAgain := p.fetchUpstreamGeneratorMetadata(cid, 49501, "csrf-a1")
	if itemAAgain == nil || itemAAgain.InputTokens != 100 || callsA.Load() != 2 {
		t.Fatalf("G05: after ClearUpstream+SetTestUpstream epoch bump, expected fresh call (callsA=%d, want 2)", callsA.Load())
	}
}

func TestReview23R3B4_N02_HandleFileRawSupportsPathAndUriAndRejectsConflict(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "thumb.png")
	imgBytes := []byte("\x89PNG\r\n\x1a\nfake-png-payload")
	if err := os.WriteFile(imgPath, imgBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	missingPath := filepath.Join(dir, "missing.png")
	otherPath := filepath.Join(dir, "other.png")

	p := &Proxy{}

	// 1) ?path=<existing file> -> 200 OK with exact bytes
	reqPathOnly := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?path="+url.QueryEscape(imgPath), nil)
	recPathOnly := httptest.NewRecorder()
	p.HandleFileRaw(recPathOnly, reqPathOnly)
	if recPathOnly.Code != http.StatusOK || !bytes.Equal(recPathOnly.Body.Bytes(), imgBytes) {
		t.Fatalf("N02 ?path= existing file: status=%d body=%q, want 200", recPathOnly.Code, recPathOnly.Body.String())
	}

	// 2) ?path=<non-existent file> -> 404 Not Found (NEVER 400 missing uri)
	reqMissing := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?path="+url.QueryEscape(missingPath), nil)
	recMissing := httptest.NewRecorder()
	p.HandleFileRaw(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("N02 ?path= missing file: status=%d body=%q, want 404", recMissing.Code, recMissing.Body.String())
	}

	// 3) Both ?uri=file://<imgPath> and ?path=<imgPath> pointing to SAME target -> 200 OK
	fileURI := (&url.URL{Scheme: "file", Path: imgPath}).String()
	reqSame := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/files/raw?uri="+url.QueryEscape(fileURI)+"&path="+url.QueryEscape(imgPath),
		nil,
	)
	recSame := httptest.NewRecorder()
	p.HandleFileRaw(recSame, reqSame)
	if recSame.Code != http.StatusOK || !bytes.Equal(recSame.Body.Bytes(), imgBytes) {
		t.Fatalf("N02 matching uri & path: status=%d body=%q, want 200", recSame.Code, recSame.Body.String())
	}

	// 4) Conflicting ?uri= and ?path= pointing to DIFFERENT files -> 400 Bad Request
	reqConflict := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/files/raw?uri="+url.QueryEscape(fileURI)+"&path="+url.QueryEscape(otherPath),
		nil,
	)
	recConflict := httptest.NewRecorder()
	p.HandleFileRaw(recConflict, reqConflict)
	if recConflict.Code != http.StatusBadRequest {
		t.Fatalf("N02 conflicting uri & path: status=%d body=%q, want 400", recConflict.Code, recConflict.Body.String())
	}
}

func TestReview23R3B4_CompletedNonJSON503MarksReceiptUnknownAndAllowsExplicitClientRetry(t *testing.T) {
	// Aligned with R4 F07: any post-dispatch 503 (including text/plain) has ambiguous side effects and
	// MUST keep the SendLedgerStateUnknown lock against identical clientMsgID replays (writes == 1),
	// whereas a provable pre-execution 400 releases/marks not_forwarded for same-ID retry and a new
	// distinct clientMsgID is permitted when the user explicitly submits anew.
	var calls atomic.Int32
	var forceNext400 atomic.Bool
	p := newY01InMemoryProxy(t, func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/SendUserCascadeMessage") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    req,
			}, nil
		}
		if req.Body != nil {
			_, _ = io.Copy(io.Discard, req.Body)
		}
		if forceNext400.Swap(false) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": []string{"text/plain; charset=utf-8"}},
				Body:       io.NopCloser(strings.NewReader("definite pre-exec validation 400\n")),
				Request:    req,
			}, nil
		}
		n := calls.Add(1)
		if n == 1 {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     http.Header{"Content-Type": []string{"text/plain; charset=utf-8"}},
				Body:       io.NopCloser(strings.NewReader("temporary upstream 503\n")),
				Request:    req,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	})
	t.Cleanup(p.Shutdown)

	doSend := func(cmid string) *httptest.ResponseRecorder {
		rawBody, _ := json.Marshal(map[string]any{
			"cascadeId":       "cas-r3-b4-503",
			"clientMessageId": cmid,
			"items":           []map[string]any{{"text": "message under plain 503"}},
		})
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			bytes.NewReader(rawBody),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Message-Id", cmid)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		return rec
	}

	// 1. Plain-text 503 marks unknown and blocks same-ID replay (upstream writes == 1).
	rec1 := doSend("cmsg-r3-b4-503")
	if rec1.Code != http.StatusServiceUnavailable || rec1.Header().Get(HeaderMgySendStatus) != SendStatusUnknown {
		t.Fatalf("attempt 1 got HTTP %d status=%q, want 503 %q", rec1.Code, rec1.Header().Get(HeaderMgySendStatus), SendStatusUnknown)
	}
	rec2 := doSend("cmsg-r3-b4-503")
	if rec2.Code != http.StatusServiceUnavailable || rec2.Header().Get(HeaderMgySendStatus) != SendStatusUnknown || calls.Load() != 1 {
		t.Fatalf("same-ID replay after plain 503 must be blocked: HTTP %d status=%q calls=%d, want 503 unknown and 1",
			rec2.Code, rec2.Header().Get(HeaderMgySendStatus), calls.Load())
	}

	// 2. Definite protocol 400 marks not_forwarded and safely allows same-ID retry.
	forceNext400.Store(true)
	rec400 := doSend("cmsg-r3-b4-400")
	if rec400.Code != http.StatusBadRequest || rec400.Header().Get(HeaderMgySendStatus) != SendStatusNotForwarded {
		t.Fatalf("definite 400 got HTTP %d status=%q, want 400 %q", rec400.Code, rec400.Header().Get(HeaderMgySendStatus), SendStatusNotForwarded)
	}
	rec400Retry := doSend("cmsg-r3-b4-400")
	if rec400Retry.Code != http.StatusOK || calls.Load() != 2 {
		t.Fatalf("same-ID retry after definite 400 got HTTP %d calls=%d, want 200 and 2", rec400Retry.Code, calls.Load())
	}

	// 3. Explicit new clientMsgID allows a distinct new user submission, and subsequent repeat deduplicates.
	recNew := doSend("cmsg-r3-b4-explicit-new")
	if recNew.Code != http.StatusOK || calls.Load() != 3 {
		t.Fatalf("distinct clientMsgID got HTTP %d calls=%d, want 200 and 3", recNew.Code, calls.Load())
	}
	recNewDup := doSend("cmsg-r3-b4-explicit-new")
	if recNewDup.Code != http.StatusOK || calls.Load() != 3 {
		t.Fatalf("post-success repeat must deduplicate: HTTP %d calls=%d, want 200 and 3", recNewDup.Code, calls.Load())
	}
}
