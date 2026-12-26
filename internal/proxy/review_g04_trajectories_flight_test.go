package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestG04_InvalidateAllTrajectoriesDetachesStaleInFlightAndCoalescesNewGeneration(t *testing.T) {
	const (
		port  = 49404
		token = "tok-g04"
	)

	var upstreamCalls atomic.Int32
	callAEntered := make(chan struct{})
	releaseCallA := make(chan struct{})
	callBEntered := make(chan struct{})
	releaseCallB := make(chan struct{})

	p := &Proxy{
		activePort:  port,
		activeToken: token,
	}
	// Install mediumClient only (streamClient left nil so fetchAllTrajectoriesComplete tests GetAllCascadeTrajectories flight directly).
	p.mediumClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: &mockComparableTransport{
			fn: func(r *http.Request) (*http.Response, error) {
				hdr := make(http.Header)
				hdr.Set("Content-Type", "application/json")
				if !strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     hdr,
						Body:       io.NopCloser(strings.NewReader(`{}`)),
						Request:    r,
					}, nil
				}
				n := upstreamCalls.Add(1)
				switch n {
				case 1:
					close(callAEntered)
					<-releaseCallA
					body := `{"trajectorySummaries":{"cid-old":{"summary":"stale-before-invalidate","stepCount":1,"status":"CASCADE_RUN_STATUS_RUNNING"}}}`
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     hdr,
						Body:       io.NopCloser(bytes.NewReader([]byte(body))),
						Request:    r,
					}, nil
				case 2:
					close(callBEntered)
					<-releaseCallB
					body := `{"trajectorySummaries":{"cid-new":{"summary":"fresh-after-invalidate","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE"}}}`
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     hdr,
						Body:       io.NopCloser(bytes.NewReader([]byte(body))),
						Request:    r,
					}, nil
				default:
					body := `{"trajectorySummaries":{"cid-unexpected":{"summary":"unexpected-extra-call","stepCount":9,"status":"CASCADE_RUN_STATUS_IDLE"}}}`
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     hdr,
						Body:       io.NopCloser(bytes.NewReader([]byte(body))),
						Request:    r,
					}, nil
				}
			},
		},
	}

	type fetchRes struct {
		raw []byte
		err error
	}
	resA := make(chan fetchRes, 1)
	go func() {
		raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
		resA <- fetchRes{raw: raw, err: err}
	}()

	// 1. Wait until old request A is blocked in flight.
	select {
	case <-callAEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("request A did not enter upstream")
	}

	// 2. Mutating RPC invalidates allTrajectories while A is still in flight.
	p.invalidateAllTrajectories()

	// 3. Launch concurrent B1 and B2 after invalidation: they MUST start a new flight B (not wait on stale A)
	//    and coalesce into a single upstream request (#2).
	var wgB sync.WaitGroup
	resB := make([]fetchRes, 3)
	for i := 0; i < 2; i++ {
		wgB.Add(1)
		go func(idx int) {
			defer wgB.Done()
			raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
			resB[idx] = fetchRes{raw: raw, err: err}
		}(i)
	}

	select {
	case <-callBEntered:
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("G04: post-invalidate callers B1/B2 did not start a fresh upstream request (still blocked on stale flight A); upstreamCalls=%d", upstreamCalls.Load())
	}

	// 4. Release stale request A WHILE new flight B is still running!
	//    A completing MUST NOT clear s.flight (which now belongs to B) nor overwrite cache.
	close(releaseCallA)
	select {
	case <-resA:
	case <-time.After(2 * time.Second):
		t.Fatal("stale request A did not finish after release")
	}

	// Launch B3 after A finished while B is still blocked: B3 must STILL coalesce onto B's flight (upstreamCalls stays 2, not 3!).
	b3Started := make(chan struct{})
	wgB.Add(1)
	go func() {
		defer wgB.Done()
		close(b3Started)
		raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
		resB[2] = fetchRes{raw: raw, err: err}
	}()
	<-b3Started
	time.Sleep(30 * time.Millisecond)

	// 5. Release new flight B and verify B1, B2, B3 all get fresh data with total upstreamCalls == 2.
	close(releaseCallB)
	wgB.Wait()

	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("G04: expected exactly 2 upstream calls (1 for A + 1 coalesced for B1/B2/B3), got %d", got)
	}

	for i, r := range resB {
		if r.err != nil {
			t.Fatalf("G04: B%d returned error: %v", i+1, r.err)
		}
		var env struct {
			TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(r.raw, &env); err != nil {
			t.Fatalf("G04: B%d invalid JSON: %v", i+1, err)
		}
		if _, hasNew := env.TrajectorySummaries["cid-new"]; !hasNew {
			t.Fatalf("G04: B%d received stale pre-invalidation snapshot instead of cid-new: %s", i+1, string(r.raw))
		}
		if _, hasOld := env.TrajectorySummaries["cid-old"]; hasOld {
			t.Fatalf("G04: B%d leaked stale cid-old: %s", i+1, string(r.raw))
		}
	}

	// 6. Follow-up warm cache read must also return fresh cid-new without hitting upstream a 3rd time.
	warmRaw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
	if err != nil {
		t.Fatalf("warm fetch failed: %v", err)
	}
	if !bytes.Contains(warmRaw, []byte(`"cid-new"`)) || upstreamCalls.Load() != 2 {
		t.Fatalf("G04: warm cache corrupted or missed: calls=%d body=%s", upstreamCalls.Load(), string(warmRaw))
	}
}

func TestG04_AllTrajectoriesFlightDoesNotCoalesceAcrossDifferentPortOrToken(t *testing.T) {
	flight1Entered := make(chan struct{})
	releaseFlight1 := make(chan struct{})
	defer func() {
		select {
		case <-releaseFlight1:
		default:
			close(releaseFlight1)
		}
	}()

	p := &Proxy{}
	p.mediumClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: &mockComparableTransport{
			fn: func(r *http.Request) (*http.Response, error) {
				hdr := make(http.Header)
				hdr.Set("Content-Type", "application/json")
				tok := r.Header.Get("x-codeium-csrf-token")
				if tok == "tok-1" {
					close(flight1Entered)
					<-releaseFlight1
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     hdr,
						Body:       io.NopCloser(strings.NewReader(`{"trajectorySummaries":{"cid-1":{"summary":"inst-1"}}}`)),
						Request:    r,
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader(`{"trajectorySummaries":{"cid-2":{"summary":"inst-2"}}}`)),
					Request:    r,
				}, nil
			},
		},
	}

	go func() {
		_, _ = p.fetchAllTrajectoriesRaw(context.Background(), 49411, "tok-1")
	}()
	<-flight1Entered

	// While (49411, tok-1) is blocked, a request for (49412, tok-2) must NOT block on tok-1's flight or receive cid-1.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel2()
	raw2, err := p.fetchAllTrajectoriesRaw(ctx2, 49412, "tok-2")
	if err != nil {
		t.Fatalf("G04: request for different upstream port/token blocked on unrelated in-flight request: %v", err)
	}
	if !bytes.Contains(raw2, []byte(`"cid-2"`)) {
		t.Fatalf("G04: expected cid-2 for (49412, tok-2), got %s", string(raw2))
	}
}
