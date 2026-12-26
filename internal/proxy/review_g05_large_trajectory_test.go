package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newG05ProxyWithMockUpstream(port int, token string, handler func(*http.Request) (*http.Response, error)) *Proxy {
	rt := &mockComparableTransport{fn: handler}
	targetURL, _ := url.Parse("https://127.0.0.1")
	rp := httputil.NewSingleHostReverseProxy(targetURL)
	rp.Transport = rt
	p := &Proxy{
		activePort:  port,
		activeToken: token,
		activeProxy: rp,
	}
	installMockProxyTransport(p, rt)
	return p
}

func TestG05_LargeTrajectoryColdReadSingleUpstreamCallPreservesUnknownFieldsAndBypassesRawCache(t *testing.T) {
	t.Run("small_under_8MiB_cold_and_warm_cache_hit", func(t *testing.T) {
		const (
			port  = 49501
			token = "tok-g05-small"
			cid   = "cid-g05-small"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		rawSmall := []byte(`{"status":"CASCADE_RUN_STATUS_IDLE","unknownTopField":{"beta":42},"trajectory":{"cascadeId":"` + cid + `","extraProtoField":"keep-me","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"hi"}}]}}`)
		var upstreamCalls atomic.Int32

		p := newG05ProxyWithMockUpstream(port, token, func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				upstreamCalls.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(bytes.NewReader(rawSmall)),
					Request:    r,
				}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: hdr, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
		})

		// Cold read: 1 upstream call, exact raw bytes preserved, rawJSON cached.
		req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		w1 := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(w1, req1, port, token)
		if w1.Code != http.StatusOK || upstreamCalls.Load() != 1 || !bytes.Equal(w1.Body.Bytes(), rawSmall) {
			t.Fatalf("small cold read: status=%d calls=%d equal=%v", w1.Code, upstreamCalls.Load(), bytes.Equal(w1.Body.Bytes(), rawSmall))
		}

		// Warm read: 0 additional upstream calls, exact raw bytes still preserved.
		req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		w2 := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(w2, req2, port, token)
		if w2.Code != http.StatusOK || upstreamCalls.Load() != 1 || !bytes.Equal(w2.Body.Bytes(), rawSmall) {
			t.Fatalf("small warm read: status=%d calls=%d equal=%v", w2.Code, upstreamCalls.Load(), bytes.Equal(w2.Body.Bytes(), rawSmall))
		}
	})

	t.Run("large_9_4MiB_cold_read_with_and_without_activeProxy", func(t *testing.T) {
		const (
			port  = 49502
			token = "tok-g05-large"
			cid   = "cid-g05-large-94mb"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		// 9 MiB (~9.44 MB) unknown top-level field + unknown trajectory field (> 8 MiB maxRawTrajectoryCacheBytes).
		rawLarge := []byte(`{"status":"CASCADE_RUN_STATUS_IDLE","future":"` + strings.Repeat("a", 9<<20) + `","trajectory":{"cascadeId":"` + cid + `","futureTrajField":"preserve-100pct","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"large"}}]}}`)
		if int64(len(rawLarge)) <= maxRawTrajectoryCacheBytes {
			t.Fatalf("test setup error: len(rawLarge)=%d must exceed maxRawTrajectoryCacheBytes=%d", len(rawLarge), maxRawTrajectoryCacheBytes)
		}

		var upstreamCalls atomic.Int32
		p := newG05ProxyWithMockUpstream(port, token, func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				upstreamCalls.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(bytes.NewReader(rawLarge)),
					Request:    r,
				}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: hdr, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
		})

		// 1. Cold read with activeProxy present: MUST hit upstream strictly ONCE and return byte-identical 9.4 MiB JSON.
		req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		w1 := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(w1, req1, port, token)
		if w1.Code != http.StatusOK {
			t.Fatalf("G05: expected HTTP 200, got %d", w1.Code)
		}
		if gotCalls := upstreamCalls.Load(); gotCalls != 1 {
			t.Fatalf("G05: expected 9.4 MiB cold read to make upstreamCalls == 1, got %d", gotCalls)
		}
		if !bytes.Equal(w1.Body.Bytes(), rawLarge) {
			t.Fatalf("G05: cold read output did not match upstream raw bytes (gotLen=%d wantLen=%d)", w1.Body.Len(), len(rawLarge))
		}

		// 2. Verify global trajCache parsed entry is warm BUT rawJSON was NOT retained in memory (> 8 MiB bypass invariant).
		defaultTrajCache.trajCacheMu.RLock()
		cached := defaultTrajCache.trajCache[cid]
		var cachedRawLen int
		var hasCachedData bool
		if cached != nil {
			cachedRawLen = len(cached.rawJSON)
			hasCachedData = cached.data != nil
		}
		defaultTrajCache.trajCacheMu.RUnlock()
		if !hasCachedData {
			t.Fatal("G05: expected parsed trajectory data to be cached in trajCache")
		}
		if cachedRawLen != 0 {
			t.Fatalf("G05: expected rawJSON > 8 MiB to bypass permanent trajCache, but cached len(rawJSON)=%d", cachedRawLen)
		}

		// 3. Warm read via parsed trajectory reader (FetchTrajectoryDetails) hits parsed cache with 0 extra upstream calls;
		//    Warm read via raw RPC (handleGetCascadeTrajectoryRPC) forwards cleanly in 1 upstream call preserving unknown fields.
		if details, err := p.FetchTrajectoryDetails(cid, 10*time.Second); err != nil || details == nil || details.TotalSteps != 1 {
			t.Fatalf("G05: warm FetchTrajectoryDetails failed: details=%+v err=%v", details, err)
		}
		if gotCalls := upstreamCalls.Load(); gotCalls != 1 {
			t.Fatalf("G05: warm parsed read should make 0 upstream calls, totalCalls=%d", gotCalls)
		}

		reqWarm := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		wWarm := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(wWarm, reqWarm, port, token)
		if wWarm.Code != http.StatusOK || !bytes.Equal(wWarm.Body.Bytes(), rawLarge) || upstreamCalls.Load() != 2 {
			t.Fatalf("G05: warm raw RPC bypass failed: code=%d equal=%v calls=%d", wWarm.Code, bytes.Equal(wWarm.Body.Bytes(), rawLarge), upstreamCalls.Load())
		}

		// 4. Also verify reproduce.py setup (Proxy WITHOUT activeProxy set): cold read still makes 1 call and preserves unknown fields!
		ClearTrajectoryCache(cid)
		upstreamCalls.Store(0)
		p.activeProxy = nil
		reqNoRP := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		wNoRP := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(wNoRP, reqNoRP, port, token)
		if wNoRP.Code != http.StatusOK || upstreamCalls.Load() != 1 || !bytes.Equal(wNoRP.Body.Bytes(), rawLarge) {
			t.Fatalf("G05 (nil activeProxy): code=%d calls=%d gotLen=%d wantLen=%d",
				wNoRP.Code, upstreamCalls.Load(), wNoRP.Body.Len(), len(rawLarge))
		}
	})

	t.Run("large_9_4MiB_concurrent_cold_reads_and_client_cancellation", func(t *testing.T) {
		const (
			port  = 49503
			token = "tok-g05-concurrent"
			cid   = "cid-g05-concurrent-94mb"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		rawLarge := []byte(`{"status":"CASCADE_RUN_STATUS_IDLE","future":"` + strings.Repeat("b", 9<<20) + `","trajectory":{"cascadeId":"` + cid + `","steps":[]}}`)
		var upstreamCalls atomic.Int32
		upstreamEntered := make(chan struct{})
		releaseUpstream := make(chan struct{})

		p := newG05ProxyWithMockUpstream(port, token, func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				if upstreamCalls.Add(1) == 1 {
					close(upstreamEntered)
				}
				<-releaseUpstream
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(bytes.NewReader(rawLarge)),
					Request:    r,
				}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: hdr, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
		})

		// Launch 1 cancellable cold reader + 2 live concurrent cold readers on the same 9.4 MiB cascade.
		cancelCtx, cancelFn := context.WithCancel(context.Background())
		cancelDone := make(chan struct{})
		wCancel := httptest.NewRecorder()
		go func() {
			defer close(cancelDone)
			reqC := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`)).WithContext(cancelCtx)
			p.handleGetCascadeTrajectoryRPC(wCancel, reqC, port, token)
		}()

		<-upstreamEntered

		var wg sync.WaitGroup
		recorders := make([]*httptest.ResponseRecorder, 2)
		for i := 0; i < 2; i++ {
			recorders[i] = httptest.NewRecorder()
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
				p.handleGetCascadeTrajectoryRPC(recorders[idx], req, port, token)
			}(i)
		}
		time.Sleep(25 * time.Millisecond)

		// Cancel the first caller while upstream is still blocked: it must return promptly without firing a 2nd upstream call!
		cancelFn()
		select {
		case <-cancelDone:
		case <-time.After(500 * time.Millisecond):
			t.Fatal("G05: cancelled caller did not respect r.Context() cancellation while waiting on cold fetch")
		}

		// Release upstream for the remaining 2 concurrent cold readers.
		close(releaseUpstream)
		wg.Wait()

		if got := upstreamCalls.Load(); got != 1 {
			t.Fatalf("G05: expected 1 coalesced upstream call across concurrent cold readers + cancelled reader, got %d", got)
		}
		for i, rec := range recorders {
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), rawLarge) {
				t.Fatalf("G05: concurrent cold reader %d failed: code=%d gotLen=%d wantLen=%d", i, rec.Code, rec.Body.Len(), len(rawLarge))
			}
		}
	})
}
