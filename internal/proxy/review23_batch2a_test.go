package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestReview23_G01StopWhilePublishing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	in := inspector.NewInspector(time.Hour)
	in.ConfigureHermeticScanForTest(0, 0, "https", "")
	before, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var blockedOnce sync.Once
	in.OnUpdate(func(info inspector.InstanceInfo) {
		if info.IsHealthy && info.Port == 45001 {
			blockedOnce.Do(func() {
				close(before)
				<-release
			})
		}
	})
	p := NewProxy(in)
	installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("{}")),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	}))
	p.shortClient = nil
	p.mediumClient = nil

	in.Start()
	in.ConfigureHermeticScanForTest(41000, 45001, "https", "mock")
	go func() {
		in.ForceScan()
		close(done)
	}()

	select {
	case <-before:
	case <-time.After(2 * time.Second):
		t.Fatal("publish timeout waiting for healthy callback")
	}

	in.Stop()
	p.ClearUpstream()
	close(release)
	<-done

	port, _ := p.ActiveUpstream()
	if cur := in.Current(); cur != nil {
		t.Fatalf("G01: expected Inspector.Current() == nil after Stop, got %+v", cur)
	}
	if port != 0 {
		t.Fatalf("G01: late publication after Stop restored active proxy port=%d (want 0)", port)
	}
	if p.IsReactiveSummariesLive() {
		t.Fatalf("G01: expected no active summaries subscription after Stop")
	}

	// Re-enabling Start() must advance epoch and apply the new healthy callback cleanly once.
	var reEnableUpdates atomic.Int32
	in.OnUpdate(func(info inspector.InstanceInfo) {
		if info.IsHealthy && info.Port == 45009 {
			reEnableUpdates.Add(1)
		}
	})
	in.ResetBackoff()
	in.ConfigureHermeticScanForTest(41009, 45009, "https", "mock-reenabled")
	in.Start()
	defer func() {
		in.Stop()
		p.ClearUpstream()
	}()

	newPort, newTok := p.ActiveUpstream()
	if newPort != 45009 || newTok != "mock-reenabled" {
		t.Fatalf("G01: expected re-enabled Inspector to connect port 45009 once, got port=%d tok=%q", newPort, newTok)
	}
	if got := reEnableUpdates.Load(); got != 1 {
		t.Fatalf("G01: expected re-enable callback to fire strictly once, got %d", got)
	}
}

func TestReview23_G01ColdDisabledRescan(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	in := inspector.NewInspector(time.Hour)
	in.ConfigureHermeticScanForTest(41001, 45002, "https", "mock")
	p := NewProxy(in)
	p.SetEnginesStatusProvider(func() *GatewayEnginesStatus {
		return &GatewayEnginesStatus{
			ChatGPT:     GatewayChatGPTEngine{Enabled: true},
			Antigravity: GatewayAntigravityEngine{Enabled: false},
		}
	})
	installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("{}")),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	}))
	p.shortClient = nil
	p.mediumClient = nil

	// Cold GPT-only runtime has never started or stopped the inspector.
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/rescan", nil))
	port, _ := p.ActiveUpstream()
	defer func() {
		in.Stop()
		p.ClearUpstream()
	}()
	if port != 0 {
		t.Fatalf("G01: disabled cold-start engine accepted /gateway/rescan and set activePort=%d", port)
	}
	if cur := in.Current(); cur != nil {
		t.Fatalf("G01: disabled cold-start engine ran Inspector scan and populated Current=%+v", cur)
	}

	// On-demand recovery paths must also refuse scanning while Antigravity engine is disabled.
	if epPort, _, rp := p.ensureActiveUpstream(context.Background()); epPort != 0 || rp != nil {
		t.Fatalf("G01: ensureActiveUpstream scanned despite disabled Antigravity engine (port=%d)", epPort)
	}
}

func TestReview23_G02OldClose(t *testing.T) {
	t.Run("cross_port_old_stream_close_keeps_new_stream_live", func(t *testing.T) {
		p := &Proxy{activePort: 49001, activeToken: "tok"}
		releaseOld, releaseNew := make(chan struct{}), make(chan struct{})
		defer close(releaseNew)
		installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			pr, pw := io.Pipe()
			go func() {
				defer pw.Close()
				_, _ = pw.Write(encodeConnectEnvelope([]byte(`{"updates":{"one":{"summary":"test","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
				if r.URL.Port() == "49001" {
					<-releaseOld
				} else {
					<-releaseNew
				}
			}()
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       pr,
				Header:     http.Header{"Content-Type": []string{"application/connect+json"}},
				Request:    r,
			}, nil
		}))

		h := &p.summariesHub
		h.port = 49001
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.streamSummariesOnce(ctx, p, 49001, "tok")
		}()

		checkLive := func(port int) {
			for i := 0; i < 1000; i++ {
				if _, live := h.SnapshotEntries(port); live {
					return
				}
				time.Sleep(time.Millisecond)
			}
			t.Fatalf("no first frame from %d", port)
		}

		checkLive(49001)
		cancel()
		p.mu.Lock()
		p.activePort = 49002
		p.mu.Unlock()
		h.EnsureStarted(p, 49002)
		defer h.StopAll()
		checkLive(49002)

		close(releaseOld)
		<-done
		if !h.IsLive() {
			t.Fatal("G02: closing old stream marked newer stream disconnected")
		}
	})

	t.Run("same_port_new_token_invalidates_old_stream_generation", func(t *testing.T) {
		p := &Proxy{activePort: 49011, activeToken: "tok-old"}
		releaseOld, releaseNew := make(chan struct{}), make(chan struct{})
		defer close(releaseNew)
		installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			tok := r.Header.Get("x-codeium-csrf-token")
			pr, pw := io.Pipe()
			go func() {
				defer pw.Close()
				if tok == "tok-old" {
					_, _ = pw.Write(encodeConnectEnvelope([]byte(`{"updates":{"old-inst":{"summary":"old","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
					<-releaseOld
				} else {
					_, _ = pw.Write(encodeConnectEnvelope([]byte(`{"updates":{"new-inst":{"summary":"new","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
					<-releaseNew
				}
			}()
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       pr,
				Header:     http.Header{"Content-Type": []string{"application/connect+json"}},
				Request:    r,
			}, nil
		}))

		h := &p.summariesHub
		h.EnsureStarted(p, 49011)
		defer h.StopAll()

		for i := 0; i < 1000; i++ {
			if entries, live := h.SnapshotEntries(49011); live && len(entries["old-inst"]) > 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}

		// Same port 49011, new upstream instance with new CSRF token.
		p.mu.Lock()
		p.activeToken = "tok-new"
		p.mu.Unlock()
		h.OnUpstreamChanged(p, 49011)
		h.EnsureStarted(p, 49011)

		var gotNew bool
		for i := 0; i < 1000; i++ {
			if entries, live := h.SnapshotEntries(49011); live && len(entries["new-inst"]) > 0 {
				if _, leakedOld := entries["old-inst"]; !leakedOld {
					gotNew = true
					break
				}
			}
			time.Sleep(time.Millisecond)
		}
		if !gotNew {
			t.Fatal("G02: same-port token rotation did not establish isolated new stream generation")
		}

		close(releaseOld)
		time.Sleep(30 * time.Millisecond)
		if !h.IsLive() {
			t.Fatal("G02: old same-port stream exit cleared live flag of new token stream")
		}
	})
}

func TestReview23_G04DetachedFlightPollutesDisconnectedHub(t *testing.T) {
	const port = 49103
	var n atomic.Int32
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	p := &Proxy{activePort: port, activeToken: "tok"}
	installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch n.Add(1) {
		case 1:
			close(started)
			<-release
			body = `{"trajectorySummaries":{"old":{"status":"CASCADE_RUN_STATUS_RUNNING"}}}`
		case 2:
			body = `{"trajectorySummaries":{"old":{"status":"CASCADE_RUN_STATUS_IDLE"}}}`
		default:
			body = `{"trajectorySummaries":{"different":{"status":"CASCADE_RUN_STATUS_IDLE"}}}`
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Request:    r,
		}, nil
	}))

	// A warm summary stream is in its reconnect backoff. Its full historical index
	// contains a session which later moves out of the GetAll RAM window.
	h := &p.summariesHub
	h.port = port
	h.ready = true
	h.cancel = func() {}
	h.entries = map[string]json.RawMessage{"old": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING"}`)}

	fetch := func() string {
		body, err := p.fetchAllTrajectoriesRawMaxAge(context.Background(), port, "tok", 0)
		if err != nil {
			t.Errorf("fetchAllTrajectoriesRawMaxAge: %v", err)
		}
		return string(body)
	}

	go func() {
		defer close(done)
		_ = fetch()
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first fetch not started")
	}

	p.invalidateAllTrajectories()
	b := fetch()
	close(release)
	<-done
	c := fetch()

	if !strings.Contains(b, "IDLE") || strings.Contains(c, "RUNNING") || !strings.Contains(c, `"old"`) {
		t.Fatalf("G04: old detached request restored RUNNING or lost historical IDLE entry: B=%s C=%s", b, c)
	}
}

func TestReview23_G05MixedReaders(t *testing.T) {
	const port = 49401
	const cid = "review23-g05-mixed"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	body := `{"future":"` + strings.Repeat("z", 9<<20) + `","trajectory":{"cascadeId":"` + cid + `","steps":[]}}`
	var n atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	p := newG05ProxyWithMockUpstream(port, "tok", func(r *http.Request) (*http.Response, error) {
		if n.Add(1) == 1 {
			close(started)
			<-release
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Request:    r,
		}, nil
	})

	done := make(chan error, 1)
	go func() {
		_, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(context.Background(), cid, port, "tok", time.Second)
		done <- err
	}()
	<-started

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
	rec := httptest.NewRecorder()
	time.AfterFunc(50*time.Millisecond, func() { close(release) })
	p.handleGetCascadeTrajectoryRPC(rec, req, port, "tok")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n.Load() != 1 {
		t.Fatalf("G05: parsed reader followed by concurrent desktop reader made %d upstream calls, want 1", n.Load())
	}
	if rec.Body.String() != body {
		t.Fatalf("G05: desktop raw response mismatch (gotLen=%d wantLen=%d)", rec.Body.Len(), len(body))
	}

	// Oversized > 8 MiB rawJSON must still NOT remain pinned in permanent trajCache.
	defaultTrajCache.trajCacheMu.RLock()
	cached := defaultTrajCache.trajCache[cid]
	var cachedRawLen int
	if cached != nil {
		cachedRawLen = len(cached.rawJSON)
	}
	defaultTrajCache.trajCacheMu.RUnlock()
	if cachedRawLen != 0 {
		t.Fatalf("G05: expected >8 MiB rawJSON not retained in permanent trajCache, got %d bytes", cachedRawLen)
	}
}

func TestReview23_G05CrossPort(t *testing.T) {
	t.Run("cross_port_inflight_and_late_writeback_isolated", func(t *testing.T) {
		const cid = "review23-g05-interleave"
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		var n atomic.Int32
		started, release := make(chan struct{}), make(chan struct{})
		p := newG05ProxyWithMockUpstream(49500, "tokenA", func(r *http.Request) (*http.Response, error) {
			name := "B"
			if n.Add(1) == 1 {
				name = "A"
				close(started)
				<-release
			}
			body := `{"future":"` + name + `","trajectory":{"cascadeId":"` + cid + `","steps":[]}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Request:    r,
			}, nil
		})

		done := make(chan error, 1)
		go func() {
			_, _, err := p.fetchUpstreamTrajectoryWithTransientRaw(context.Background(), cid, 49500, "tokenA", time.Second)
			done <- err
		}()
		<-started

		p.mu.Lock()
		p.activePort, p.activeToken = 49501, "tokenB"
		p.mu.Unlock()
		p.invalidateAllTrajectories()

		var releaseOnce sync.Once
		closeRelease := func() { releaseOnce.Do(func() { close(release) }) }
		defer closeRelease()

		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		rec := httptest.NewRecorder()
		time.AfterFunc(50*time.Millisecond, closeRelease)
		p.handleGetCascadeTrajectoryRPC(rec, req, 49501, "tokenB")
		if !strings.Contains(rec.Body.String(), `"future":"B"`) {
			t.Fatalf("G05: desktop received previous upstream response: %s", rec.Body.String())
		}

		// Ensure late response A from 49500 finishes and verify warm read on 49501 still gets B (never clobbered by late A).
		closeRelease()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		reqWarm := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
		recWarm := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(recWarm, reqWarm, 49501, "tokenB")
		if !strings.Contains(recWarm.Body.String(), `"future":"B"`) {
			t.Fatalf("G05: late response from old upstream overwrote warm cache of new upstream: %s", recWarm.Body.String())
		}
		if n.Load() != 2 {
			t.Fatalf("G05: expected 2 upstream calls (1 for A + 1 for B, warm hit on B), got %d", n.Load())
		}
	})

	t.Run("same_port_token_change_never_reuses_previous_token_cache", func(t *testing.T) {
		const (
			port = 49510
			cid  = "review23-g05-sametok"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		var calls atomic.Int32
		p := newG05ProxyWithMockUpstream(port, "secret-token-1", func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			tok := r.Header.Get("x-codeium-csrf-token")
			tag := "tok1"
			if tok == "secret-token-2" {
				tag = "tok2"
			}
			body := `{"future":"` + tag + `","trajectory":{"cascadeId":"` + cid + `","steps":[]}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Request:    r,
			}, nil
		})

		rec1 := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(rec1, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`)), port, "secret-token-1")
		if !strings.Contains(rec1.Body.String(), `"future":"tok1"`) {
			t.Fatalf("unexpected response for token 1: %s", rec1.Body.String())
		}

		// Rotate token on same port.
		p.mu.Lock()
		p.activeToken = "secret-token-2"
		p.mu.Unlock()

		rec2 := httptest.NewRecorder()
		p.handleGetCascadeTrajectoryRPC(rec2, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`)), port, "secret-token-2")
		if !strings.Contains(rec2.Body.String(), `"future":"tok2"`) || calls.Load() != 2 {
			t.Fatalf("G05: same-port token change reused old cache! calls=%d body=%s", calls.Load(), rec2.Body.String())
		}
	})
}

func TestReview23_Y01GatewayUnknownOutcomeAndReceipt(t *testing.T) {
	const sendPath = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"

	type receiptResp struct {
		Known bool   `json:"known"`
		State string `json:"state"`
	}

	var (
		upstreamRPCRequests atomic.Int32
		actualExecutions    atomic.Int32
		modeMu              sync.Mutex
		mode                string
		inFlightEntered     chan struct{}
		inFlightRelease     chan struct{}
	)

	rtFn := func(r *http.Request) (*http.Response, error) {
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
		upstreamRPCRequests.Add(1)
		modeMu.Lock()
		curMode := mode
		enteredCh := inFlightEntered
		releaseCh := inFlightRelease
		modeMu.Unlock()

		switch curMode {
		case "dial_refused":
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
		case "exec_then_eof":
			// Upstream actually executes the user turn (+1) and then the connection drops before HTTP response returns.
			_, _ = io.Copy(io.Discard, r.Body)
			actualExecutions.Add(1)
			return nil, io.ErrUnexpectedEOF
		case "exec_then_midstream_eof":
			_, _ = io.Copy(io.Discard, r.Body)
			actualExecutions.Add(1)
			pr, pw := io.Pipe()
			go func() {
				_, _ = pw.Write([]byte(`{"par`))
				_ = pw.CloseWithError(io.ErrUnexpectedEOF)
			}()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       pr,
				Request:    r,
			}, nil
		case "hold_inflight":
			if enteredCh != nil {
				close(enteredCh)
			}
			if releaseCh != nil {
				<-releaseCh
			}
			actualExecutions.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"ok":true}`))),
				Request:    r,
			}, nil
		default:
			actualExecutions.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"ok":true}`))),
				Request:    r,
			}, nil
		}
	}

	p := newY01InMemoryProxy(t, rtFn)

	queryReceiptWithNode := func(cid, msgID, node string) receiptResp {
		t.Helper()
		callsBefore := upstreamRPCRequests.Load()
		u := "/gateway/delivery-receipt?cascadeId=" + cid + "&clientMsgId=" + msgID
		if node != "" {
			u += "&node=" + node
		}
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /gateway/delivery-receipt HTTP = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		if upstreamRPCRequests.Load() != callsBefore {
			t.Fatalf("/gateway/delivery-receipt triggered upstream request!")
		}
		var out receiptResp
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode delivery-receipt: %v (%s)", err, rec.Body.String())
		}
		return out
	}
	queryReceipt := func(cid, msgID string) receiptResp {
		return queryReceiptWithNode(cid, msgID, "")
	}

	// 1. Unknown/never-seen receipt lookup (or post-restart fresh gateway): known=false, state="unknown".
	miss := queryReceipt("cid-y01-1", "msg-never-sent")
	if miss.Known || miss.State != "unknown" {
		t.Fatalf("expected miss receipt {known:false, state:unknown}, got %+v", miss)
	}

	// 2. Provably not_forwarded (pre-connect dial refusal) -> header X-Mgy-Send-Status: not_forwarded,
	//    receipt reports not_forwarded, and retry IS allowed to execute once upstream recovers!
	modeMu.Lock()
	mode = "dial_refused"
	modeMu.Unlock()

	reqDial := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-dial","items":[{"text":"hello"}]}`))
	reqDial.Header.Set("Content-Type", "application/json")
	reqDial.Header.Set("X-Client-Message-Id", "msg-dial-1")
	recDial := httptest.NewRecorder()
	p.ServeHTTP(recDial, reqDial)
	if gotHdr := recDial.Header().Get(HeaderMgySendStatus); gotHdr != "not_forwarded" {
		t.Fatalf("dial_refused X-Mgy-Send-Status = %q, want not_forwarded", gotHdr)
	}
	if rc := queryReceipt("cid-y01-dial", "msg-dial-1"); !rc.Known || rc.State != "not_forwarded" {
		t.Fatalf("dial_refused receipt = %+v, want {known:true, state:not_forwarded}", rc)
	}
	if actualExecutions.Load() != 0 {
		t.Fatalf("expected 0 executions on dial_refused, got %d", actualExecutions.Load())
	}

	// Retry after dial_refused succeeds and transitions receipt to delivered.
	modeMu.Lock()
	mode = "ok"
	modeMu.Unlock()
	reqDialRetry := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-dial","items":[{"text":"hello"}]}`))
	reqDialRetry.Header.Set("Content-Type", "application/json")
	reqDialRetry.Header.Set("X-Client-Message-Id", "msg-dial-1")
	recDialRetry := httptest.NewRecorder()
	p.ServeHTTP(recDialRetry, reqDialRetry)
	if recDialRetry.Code != http.StatusOK || actualExecutions.Load() != 1 {
		t.Fatalf("retry after not_forwarded failed: code=%d exec=%d", recDialRetry.Code, actualExecutions.Load())
	}
	if rc := queryReceipt("cid-y01-dial", "msg-dial-1"); !rc.Known || rc.State != "delivered" {
		t.Fatalf("delivered receipt = %+v, want {known:true, state:delivered}", rc)
	}

	// 3. In-flight receipt inspection while upstream is processing.
	actualExecutions.Store(0)
	modeMu.Lock()
	mode = "hold_inflight"
	inFlightEntered = make(chan struct{})
	inFlightRelease = make(chan struct{})
	enteredCh := inFlightEntered
	releaseCh := inFlightRelease
	modeMu.Unlock()

	inflightDone := make(chan struct{})
	go func() {
		defer close(inflightDone)
		reqIF := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-if","items":[{"text":"hold"}]}`))
		reqIF.Header.Set("Content-Type", "application/json")
		reqIF.Header.Set("X-Client-Message-Id", "msg-if-1")
		p.ServeHTTP(httptest.NewRecorder(), reqIF)
	}()
	<-enteredCh
	if rc := queryReceipt("cid-y01-if", "msg-if-1"); !rc.Known || rc.State != "in_flight" {
		close(releaseCh)
		<-inflightDone
		t.Fatalf("in_flight receipt = %+v, want {known:true, state:in_flight}", rc)
	}
	close(releaseCh)
	<-inflightDone
	if rc := queryReceipt("cid-y01-if", "msg-if-1"); !rc.Known || rc.State != "delivered" {
		t.Fatalf("post-inflight receipt = %+v, want {known:true, state:delivered}", rc)
	}

	// 4. Critical Y01 invariant: upstream increments actualExecutions (+1) then drops connection (EOF).
	//    Gateway MUST classify as "unknown", retain bounded ledger entry, and REFUSE automatic re-delivery
	//    so actualExecutions stays strictly 1 across retries!
	actualExecutions.Store(0)
	modeMu.Lock()
	mode = "exec_then_eof"
	modeMu.Unlock()

	reqUnk1 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-unk","items":[{"text":"charge once"}]}`))
	reqUnk1.Header.Set("Content-Type", "application/json")
	reqUnk1.Header.Set("X-Client-Message-Id", "msg-unk-1")
	recUnk1 := httptest.NewRecorder()
	p.ServeHTTP(recUnk1, reqUnk1)

	if gotHdr := recUnk1.Header().Get(HeaderMgySendStatus); gotHdr != "unknown" {
		t.Fatalf("exec_then_eof X-Mgy-Send-Status = %q, want unknown (code=%d)", gotHdr, recUnk1.Code)
	}
	if gotErr := recUnk1.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamProxyError {
		t.Fatalf("exec_then_eof X-Mgy-Error = %q, want %q", gotErr, ErrCodeUpstreamProxyError)
	}
	if actualExecutions.Load() != 1 {
		t.Fatalf("expected 1 actual execution before EOF, got %d", actualExecutions.Load())
	}
	if rc := queryReceipt("cid-y01-unk", "msg-unk-1"); !rc.Known || rc.State != "unknown" {
		t.Fatalf("unknown receipt = %+v, want {known:true, state:unknown}", rc)
	}

	// Even after upstream recovers ("ok"), retrying the SAME (cascadeId, clientMsgId) MUST NOT re-execute upstream!
	modeMu.Lock()
	mode = "ok"
	modeMu.Unlock()

	reqUnkRetry := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-unk","items":[{"text":"charge once"}]}`))
	reqUnkRetry.Header.Set("Content-Type", "application/json")
	reqUnkRetry.Header.Set("X-Client-Message-Id", "msg-unk-1")
	recUnkRetry := httptest.NewRecorder()
	p.ServeHTTP(recUnkRetry, reqUnkRetry)

	if gotHdr := recUnkRetry.Header().Get(HeaderMgySendStatus); gotHdr != "unknown" {
		t.Fatalf("retry on unknown entry X-Mgy-Send-Status = %q, want unknown", gotHdr)
	}
	if gotErr := recUnkRetry.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamProxyError {
		t.Fatalf("retry on unknown entry X-Mgy-Error = %q, want %q", gotErr, ErrCodeUpstreamProxyError)
	}
	if recUnkRetry.Code >= 200 && recUnkRetry.Code < 300 {
		t.Fatalf("retry on unknown entry must NOT fake 2xx success, got %d", recUnkRetry.Code)
	}
	if actualExecutions.Load() != 1 {
		t.Fatalf("Y01 VIOLATION: retry on unknown outcome re-executed upstream! actualExecutions=%d, want strictly 1", actualExecutions.Load())
	}

	// 5. Mid-stream EOF after 200 response headers must also classify as unknown (502) and prevent second execution.
	actualExecutions.Store(0)
	modeMu.Lock()
	mode = "exec_then_midstream_eof"
	modeMu.Unlock()

	reqMid := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-mid","items":[{"text":"midstream drop"}]}`))
	reqMid.Header.Set("Content-Type", "application/json")
	reqMid.Header.Set("X-Client-Message-Id", "msg-mid-1")
	recMid := httptest.NewRecorder()
	p.ServeHTTP(recMid, reqMid)
	if recMid.Code != http.StatusBadGateway || recMid.Header().Get(HeaderMgySendStatus) != "unknown" {
		t.Fatalf("mid-stream EOF: code=%d statusHdr=%q, want 502 + unknown", recMid.Code, recMid.Header().Get(HeaderMgySendStatus))
	}
	modeMu.Lock()
	mode = "ok"
	modeMu.Unlock()
	reqMidRetry := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-mid","items":[{"text":"midstream drop"}]}`))
	reqMidRetry.Header.Set("Content-Type", "application/json")
	reqMidRetry.Header.Set("X-Client-Message-Id", "msg-mid-1")
	recMidRetry := httptest.NewRecorder()
	p.ServeHTTP(recMidRetry, reqMidRetry)
	if actualExecutions.Load() != 1 || recMidRetry.Header().Get(HeaderMgySendStatus) != "unknown" {
		t.Fatalf("mid-stream EOF retry re-executed or lost unknown status! exec=%d hdr=%q", actualExecutions.Load(), recMidRetry.Header().Get(HeaderMgySendStatus))
	}

	// 6. Disconnected upstream (activePort == 0):
	//    - Previously unknown message (msg-unk-1) MUST stay unknown (never downgraded to not_forwarded!).
	//    - Brand-new message (msg-disc-1) while activePort == 0 reports not_forwarded and succeeds on reconnect retry.
	p.ClearUpstream()
	if rc := queryReceipt("cid-y01-unk", "msg-unk-1"); !rc.Known || rc.State != "unknown" {
		t.Fatalf("expected unknown receipt preserved across upstream disconnect, got %+v", rc)
	}
	reqUnkWhileDisc := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-unk","items":[{"text":"charge once"}]}`))
	reqUnkWhileDisc.Header.Set("Content-Type", "application/json")
	reqUnkWhileDisc.Header.Set("X-Client-Message-Id", "msg-unk-1")
	recUnkWhileDisc := httptest.NewRecorder()
	p.ServeHTTP(recUnkWhileDisc, reqUnkWhileDisc)
	if recUnkWhileDisc.Header().Get(HeaderMgySendStatus) != "unknown" {
		t.Fatalf("disconnected retry of unknown msg downgraded status to %q", recUnkWhileDisc.Header().Get(HeaderMgySendStatus))
	}

	actualExecutions.Store(0)
	reqDisc := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-disc","items":[{"text":"while down"}]}`))
	reqDisc.Header.Set("Content-Type", "application/json")
	reqDisc.Header.Set("X-Client-Message-Id", "msg-disc-1")
	recDisc := httptest.NewRecorder()
	p.ServeHTTP(recDisc, reqDisc)
	if recDisc.Code != http.StatusServiceUnavailable || recDisc.Header().Get(HeaderMgySendStatus) != "not_forwarded" {
		t.Fatalf("disconnected send: code=%d hdr=%q, want 503 + not_forwarded", recDisc.Code, recDisc.Header().Get(HeaderMgySendStatus))
	}
	if rc := queryReceipt("cid-y01-disc", "msg-disc-1"); !rc.Known || rc.State != "not_forwarded" {
		t.Fatalf("disconnected receipt = %+v, want {known:true, state:not_forwarded}", rc)
	}

	// Reconnect same upstream and retry msg-disc-1 -> delivered!
	tr := &mockComparableTransport{fn: rtFn}
	p.updateUpstream(inspector.InstanceInfo{Port: 49501, CSRFToken: "test-csrf", IsHealthy: true})
	p.mu.Lock()
	if p.activeProxy != nil {
		p.activeProxy.Transport = tr
	}
	p.mu.Unlock()

	reqDiscRetry := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-disc","items":[{"text":"while down"}]}`))
	reqDiscRetry.Header.Set("Content-Type", "application/json")
	reqDiscRetry.Header.Set("X-Client-Message-Id", "msg-disc-1")
	recDiscRetry := httptest.NewRecorder()
	p.ServeHTTP(recDiscRetry, reqDiscRetry)
	if recDiscRetry.Code != http.StatusOK || actualExecutions.Load() != 1 {
		t.Fatalf("reconnect retry after disconnected not_forwarded failed: code=%d exec=%d", recDiscRetry.Code, actualExecutions.Load())
	}
	if rc := queryReceipt("cid-y01-disc", "msg-disc-1"); !rc.Known || rc.State != "delivered" {
		t.Fatalf("post-reconnect receipt = %+v, want {known:true, state:delivered}", rc)
	}

	// 7. Target node scope isolation (X-Mgy-Target-Node: node-a vs node-b).
	actualExecutions.Store(0)
	reqNodeA := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-node","items":[{"text":"scoped"}]}`))
	reqNodeA.Header.Set("Content-Type", "application/json")
	reqNodeA.Header.Set("X-Client-Message-Id", "msg-node-shared")
	reqNodeA.Header.Set("X-Mgy-Target-Node", "node-a")
	recNodeA := httptest.NewRecorder()
	p.ServeHTTP(recNodeA, reqNodeA)

	if rcB := queryReceiptWithNode("cid-y01-node", "msg-node-shared", "node-b"); rcB.Known {
		t.Fatalf("node-a receipt leaked into node-b: %+v", rcB)
	}
	reqNodeB := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(`{"cascadeId":"cid-y01-node","items":[{"text":"scoped"}]}`))
	reqNodeB.Header.Set("Content-Type", "application/json")
	reqNodeB.Header.Set("X-Client-Message-Id", "msg-node-shared")
	reqNodeB.Header.Set("X-Mgy-Target-Node", "node-b")
	recNodeB := httptest.NewRecorder()
	p.ServeHTTP(recNodeB, reqNodeB)
	if recNodeA.Code != http.StatusOK || recNodeB.Code != http.StatusOK || actualExecutions.Load() != 2 {
		t.Fatalf("expected isolated node-a and node-b dispatches (exec=%d, want 2)", actualExecutions.Load())
	}
}

func TestReview23_G05LegacyStructLiteralAndInFlightKey(t *testing.T) {
	const (
		port = 49610
		cid  = "review23-legacy-lit"
	)
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	p := newG05ProxyWithMockUpstream(port, "tok-a", func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{}`)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Request:    r,
		}, nil
	})
	curKey := p.trajectoryUpstreamKey(port, "tok-a")

	// 1. Legacy struct-literal cache entry (upstreamKey == "") matches same port, never another port.
	var legacyData upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"`+cid+`","steps":[{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_WAITING"}]}}`), &legacyData); err != nil {
		t.Fatalf("unmarshal legacy fixture: %v", err)
	}
	legacy := &trajectoryCacheEntry{
		port:      port,
		fetchedAt: time.Now(),
		data:      &legacyData,
	}
	if !legacy.matchesUpstream(port, curKey) {
		t.Fatal("expected legacy trajectoryCacheEntry without upstreamKey to match same port")
	}
	if legacy.matchesUpstream(port+1, curKey) || legacy.matchesUpstream(0, curKey) {
		t.Fatal("legacy trajectoryCacheEntry must not match different or zero port")
	}

	// Production entry (non-empty upstreamKey) strictly isolates same-port token changes.
	prod := &trajectoryCacheEntry{port: port, upstreamKey: curKey, fetchedAt: time.Now(), data: legacy.data}
	if prod.matchesUpstream(port, p.trajectoryUpstreamKey(port, "tok-b")) {
		t.Fatal("production trajectoryCacheEntry with upstreamKey must reject same-port token mismatch")
	}

	// Verify enrichRawTrajectoriesMap picks up legacy struct-literal fixture in defaultTrajCache.
	defaultTrajCache.trajCacheMu.Lock()
	defaultTrajCache.trajCache[cid] = legacy
	defaultTrajCache.trajCacheMu.Unlock()

	rawMap := map[string]json.RawMessage{
		"trajectorySummaries": json.RawMessage(`{"` + cid + `":{"summary":"Legacy Fixture","stepCount":1,"status":"CASCADE_RUN_STATUS_IDLE","waitingSteps":[0]}}`),
	}
	respBytes, _, err := p.enrichRawTrajectoriesMap(context.Background(), rawMap, port, "tok-a", true, false, false)
	if err != nil {
		t.Fatalf("enrichRawTrajectoriesMap: %v", err)
	}
	if !strings.Contains(string(respBytes), `"needsInput":true`) {
		t.Fatalf("expected enrichRawTrajectoriesMap to honor legacy cached entry, got %s", string(respBytes))
	}

	// 2. Verify trajFlightGroup.hasInFlight matches composite flight keys symmetrically with forget.
	compKey := curKey + "\x00" + cid
	trajFlights.mu.Lock()
	trajFlights.calls[compKey] = &trajFlightCall{done: make(chan struct{})}
	trajFlights.mu.Unlock()
	t.Cleanup(func() { trajFlights.forget(cid) })

	if !trajFlights.hasInFlight(cid) || !trajFlights.hasInFlight(compKey) {
		t.Fatal("expected hasInFlight to detect composite singleflight key by bare cid and exact key")
	}
	trajFlights.forget(cid)
	if trajFlights.hasInFlight(cid) {
		t.Fatal("expected hasInFlight to return false after forget(cid)")
	}
}

func TestReview23_Y01TimeoutCeilingBlocksSameClientMsgIDRetry(t *testing.T) {
	origTimeout := sendUserCascadeUpstreamTimeout
	sendUserCascadeUpstreamTimeout = 60 * time.Millisecond
	defer func() { sendUserCascadeUpstreamTimeout = origTimeout }()

	var calls atomic.Int32
	releaseBlocked := make(chan struct{})
	defer close(releaseBlocked)

	p := newY01InMemoryProxy(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			_, _ = io.Copy(io.Discard, r.Body)
			if calls.Add(1) == 1 {
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-releaseBlocked:
				}
			}
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{}`)),
			Request:    r,
		}, nil
	})

	const sendPath = "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	const payload = `{"cascadeId":"cas-y01-timeout","items":[{"text":"slow upstream"}]}`

	req1 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", "timeout-cid-1")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusBadGateway || rec1.Header().Get(HeaderMgyError) != ErrCodeUpstreamProxyError || rec1.Header().Get(HeaderMgySendStatus) != SendStatusUnknown {
		t.Fatalf("req1 got code=%d err=%q status=%q", rec1.Code, rec1.Header().Get(HeaderMgyError), rec1.Header().Get(HeaderMgySendStatus))
	}

	req2 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Client-Message-Id", "timeout-cid-1")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadGateway || rec2.Header().Get(HeaderMgyError) != ErrCodeUpstreamProxyError || rec2.Header().Get(HeaderMgySendStatus) != SendStatusUnknown || calls.Load() != 1 {
		t.Fatalf("req2 retry got code=%d err=%q status=%q calls=%d", rec2.Code, rec2.Header().Get(HeaderMgyError), rec2.Header().Get(HeaderMgySendStatus), calls.Load())
	}

	req3 := httptest.NewRequest(http.MethodPost, sendPath, strings.NewReader(payload))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Client-Message-Id", "timeout-cid-2")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || calls.Load() != 2 {
		t.Fatalf("req3 fresh clientMsgID got code=%d calls=%d", rec3.Code, calls.Load())
	}
}

func TestReview23_PerfGuard_G05_G06_PeakAndQuota(t *testing.T) {
	// 1) G05: 9 MiB trajectory concurrent cold reads in both arrival orders:
	//    - Order A: parsed reader first + desktop raw reader second
	//    - Order B: desktop raw reader first + parsed reader second
	runG05Order := func(t *testing.T, label string, port int, parsedFirst bool) {
		t.Helper()
		cid := "review23-perfg05-" + label
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		body := `{"future":"` + strings.Repeat("z", 9<<20) + `","trajectory":{"cascadeId":"` + cid + `","steps":[]}}`
		payloadBytes := len(body)

		runtime.GC()
		runtime.GC()
		var baseMS runtime.MemStats
		runtime.ReadMemStats(&baseMS)

		var upstreamCalls atomic.Int32
		started := make(chan struct{})
		release := make(chan struct{})
		p := newG05ProxyWithMockUpstream(port, "tok-perf", func(r *http.Request) (*http.Response, error) {
			if upstreamCalls.Add(1) == 1 {
				close(started)
				<-release
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Request:    r,
			}, nil
		})

		const rpcPath = "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory"
		rpcPayload := `{"cascadeId":"` + cid + `"}`

		var (
			parsedErr     error
			parsedCascade string
			rawExact      bool
			rawGotLen     int
			peakMS        runtime.MemStats
		)

		runParsed := func() {
			resp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(context.Background(), cid, port, "tok-perf", time.Second)
			parsedErr = err
			if resp != nil {
				parsedCascade = resp.Trajectory.CascadeID
			}
		}
		runDesktopRaw := func() {
			req := httptest.NewRequest(http.MethodPost, rpcPath, strings.NewReader(rpcPayload))
			rec := httptest.NewRecorder()
			p.handleGetCascadeTrajectoryRPC(rec, req, port, "tok-perf")
			rawGotLen = rec.Body.Len()
			rawExact = bytes.Equal(rec.Body.Bytes(), []byte(body))
			runtime.ReadMemStats(&peakMS)
		}

		firstDone := make(chan struct{})
		secondDone := make(chan struct{})
		if parsedFirst {
			go func() {
				defer close(firstDone)
				runParsed()
			}()
			<-started
			go func() {
				defer close(secondDone)
				runDesktopRaw()
			}()
		} else {
			go func() {
				defer close(firstDone)
				runDesktopRaw()
			}()
			<-started
			go func() {
				defer close(secondDone)
				runParsed()
			}()
		}

		// Allow second reader to join the active trajFlights singleflight call before releasing upstream.
		time.Sleep(20 * time.Millisecond)
		close(release)
		<-firstDone
		<-secondDone

		if parsedErr != nil || parsedCascade != cid {
			t.Fatalf("G05 [%s]: parsed reader failed err=%v cid=%q", label, parsedErr, parsedCascade)
		}
		if gotCalls := upstreamCalls.Load(); gotCalls != 1 {
			t.Fatalf("G05 [%s]: expected strictly 1 upstream call, got %d", label, gotCalls)
		}
		if !rawExact || rawGotLen != payloadBytes {
			t.Fatalf("G05 [%s]: raw byte equality=%v gotLen=%d wantLen=%d", label, rawExact, rawGotLen, payloadBytes)
		}

		defaultTrajCache.trajCacheMu.RLock()
		cached := defaultTrajCache.trajCache[cid]
		cachedRawBytes := 0
		if cached != nil {
			cachedRawBytes = len(cached.rawJSON)
		}
		defaultTrajCache.trajCacheMu.RUnlock()
		if cachedRawBytes != 0 {
			t.Fatalf("G05 [%s]: expected 0 permanent trajCache rawJSON bytes for >8MiB trajectory, got %d", label, cachedRawBytes)
		}

		runtime.GC()
		runtime.GC()
		var postGCMS runtime.MemStats
		runtime.ReadMemStats(&postGCMS)
		runtime.KeepAlive(body)

		var peakHeapDelta int64 = int64(peakMS.HeapAlloc) - int64(baseMS.HeapAlloc)
		var postGCHeapDelta int64 = int64(postGCMS.HeapAlloc) - int64(baseMS.HeapAlloc)
		totalAllocDelta := peakMS.TotalAlloc - baseMS.TotalAlloc

		t.Logf("PERF_GUARD G05 order=%s payloadBytes=%d upstreamCalls=%d rawBytesExact=%v permanentTrajCacheRawBytes=%d flightPeakHeapAllocBytes=%d flightPeakHeapDeltaBytes=%d flightTotalAllocDeltaBytes=%d postGCHeapAllocBytes=%d postGCHeapDeltaBytes=%d",
			label, payloadBytes, upstreamCalls.Load(), rawExact, cachedRawBytes,
			peakMS.HeapAlloc, peakHeapDelta, totalAllocDelta, postGCMS.HeapAlloc, postGCHeapDelta)
	}

	t.Run("G05_9MiB_ParsedFirst_Then_DesktopRaw", func(t *testing.T) {
		runG05Order(t, "parsed_first", 49701, true)
	})
	t.Run("G05_9MiB_DesktopRawFirst_Then_Parsed", func(t *testing.T) {
		runG05Order(t, "raw_first", 49702, false)
	})

	// 2) G06: 1 MiB attachment inbox quota with two consecutive 700 KiB writes -> HTTP 200, 507, retained 716,800 bytes.
	t.Run("G06_1MiBQuota_Two700KiBWrites_200_507_Retains716800", func(t *testing.T) {
		inbox := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inbox)
		t.Setenv("MGY_INBOX_QUOTA_MB", "1")
		invalidateInboxSizeCache(inbox)

		p := &Proxy{}
		r1 := uploadG06Attachment(p, "perf-700k-1.bin", bytes.Repeat([]byte("a"), 700*1024))
		r2 := uploadG06Attachment(p, "perf-700k-2.bin", bytes.Repeat([]byte("b"), 700*1024))
		retainedBytes := inboxSizeScan(inbox)
		tmpResidue := countTmpResidueFiles(t, inbox)

		t.Logf("PERF_GUARD G06 quotaBytes=%d write1HTTP=%d write2HTTP=%d retainedBytes=%d tmpResidue=%d",
			1<<20, r1.Code, r2.Code, retainedBytes, tmpResidue)

		if r1.Code != http.StatusOK || r2.Code != http.StatusInsufficientStorage {
			t.Fatalf("G06: expected HTTP 200 then 507, got %d then %d (body2=%s)", r1.Code, r2.Code, r2.Body.String())
		}
		if retainedBytes != 716800 {
			t.Fatalf("G06: expected exact 716800 retained bytes, got %d", retainedBytes)
		}
		if tmpResidue != 0 {
			t.Fatalf("G06: expected 0 leftover temp files, got %d", tmpResidue)
		}
	})
}
