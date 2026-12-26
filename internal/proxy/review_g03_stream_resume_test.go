package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type memPipeListener struct {
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newMemPipeListener() *memPipeListener {
	return &memPipeListener{
		ch:     make(chan net.Conn, 16),
		closed: make(chan struct{}),
	}
}

func (l *memPipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memPipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memPipeListener) Addr() net.Addr { return memPipeAddr("pipe.local:80") }

type memPipeAddr string

func (a memPipeAddr) Network() string { return "pipe" }
func (a memPipeAddr) String() string  { return string(a) }

func startInMemoryWSServer(t *testing.T, h http.Handler) func(pathAndQuery string) *websocket.Conn {
	t.Helper()
	ln := newMemPipeListener()
	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = ln.Close()
		_ = srv.Close()
	})

	dialer := websocket.Dialer{
		NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c1, c2 := net.Pipe()
			select {
			case ln.ch <- c2:
				return c1, nil
			case <-ln.closed:
				_ = c1.Close()
				_ = c2.Close()
				return nil, net.ErrClosed
			case <-ctx.Done():
				_ = c1.Close()
				_ = c2.Close()
				return nil, ctx.Err()
			}
		},
	}

	return func(pathAndQuery string) *websocket.Conn {
		t.Helper()
		conn, _, err := dialer.Dial("ws://localhost"+pathAndQuery, nil)
		if err != nil {
			t.Fatalf("in-memory WS dial %s failed: %v", pathAndQuery, err)
		}
		return conn
	}
}

type g03ClientState struct {
	steps      []TrajectoryStep
	messages   []CascadeMessageItem
	totalSteps int
	rev        uint64
}

func (c *g03ClientState) applyFrame(t *testing.T, f StreamUpdatePayload) {
	t.Helper()
	switch f.Type {
	case "init":
		c.steps = append([]TrajectoryStep(nil), f.Steps...)
		c.messages = append([]CascadeMessageItem(nil), f.Messages...)
		c.totalSteps = f.TotalSteps
		if f.Rev > 0 {
			c.rev = f.Rev
		}
	case "noop":
		if f.Rev > 0 {
			c.rev = f.Rev
		}
	case "update":
		if f.Rev > 0 {
			c.rev = f.Rev
		}
		c.totalSteps = f.TotalSteps
		if f.Delta {
			if f.StepsFrom != nil {
				from := *f.StepsFrom
				if from > len(c.steps) {
					// Simulates client out-of-bounds delta merge after view was wiped by empty init!
					from = len(c.steps)
				}
				mergedSteps := make([]TrajectoryStep, 0, from+len(f.Steps))
				mergedSteps = append(mergedSteps, c.steps[:from]...)
				mergedSteps = append(mergedSteps, f.Steps...)
				if f.TotalSteps >= 0 && len(mergedSteps) > f.TotalSteps {
					mergedSteps = mergedSteps[:f.TotalSteps]
				}
				c.steps = mergedSteps
			}
			if f.MessageIDs != nil {
				byID := make(map[string]CascadeMessageItem, len(c.messages)+len(f.Messages))
				for _, m := range c.messages {
					byID[m.ID] = m
				}
				for _, m := range f.Messages {
					byID[m.ID] = m
				}
				rebuilt := make([]CascadeMessageItem, 0, len(f.MessageIDs))
				for _, id := range f.MessageIDs {
					if m, ok := byID[id]; ok {
						rebuilt = append(rebuilt, m)
					}
				}
				c.messages = rebuilt
			}
		} else {
			c.steps = append([]TrajectoryStep(nil), f.Steps...)
			c.messages = append([]CascadeMessageItem(nil), f.Messages...)
		}
	}
}

func buildG03TrajectoryJSON(cid string, turns int) []byte {
	steps := make([]string, 0, turns*2)
	for i := 0; i < turns; i++ {
		steps = append(steps,
			fmt.Sprintf(`{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"question-%d"}}`, i+1),
			fmt.Sprintf(`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"answer-%d"}}`, i+1),
		)
	}
	raw := fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":%q,"summary":"G03 Resume Test","steps":[%s]}}`,
		cid, strings.Join(steps, ","))
	return []byte(raw)
}

func TestG03_StreamSinceRevTransientFailurePreservesAndReconcilesClientView(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("resumed_sinceRev_503_then_unchanged", func(t *testing.T) {
		const (
			port  = 49301
			token = "tok-g03-a"
			cid   = "cid-g03-unchanged"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		var failNext atomic.Bool
		var failedOnce chan struct{}
		mu := sync.Mutex{}
		failedOnce = make(chan struct{})
		currentTurns := 1 // 2 steps

		p := &Proxy{activePort: port, activeToken: token}
		t.Cleanup(func() {
			p.agentStateHub.StopAll()
			p.summariesHub.StopAll()
		})
		installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				if failNext.CompareAndSwap(true, false) {
					mu.Lock()
					ch := failedOnce
					mu.Unlock()
					select {
					case <-ch:
					default:
						close(ch)
					}
					return &http.Response{
						StatusCode: http.StatusServiceUnavailable,
						Header:     hdr,
						Body:       io.NopCloser(strings.NewReader(`{"error":"transient 503"}`)),
						Request:    r,
					}, nil
				}
				mu.Lock()
				turns := currentTurns
				mu.Unlock()
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(bytes.NewReader(buildG03TrajectoryJSON(cid, turns))),
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		}))

		dialWS := startInMemoryWSServer(t, http.HandlerFunc(p.HandleCascadeStream))

		// 1. Initial connection establishes baseline rev.
		c1 := dialWS(fmt.Sprintf("/gateway/cascade/stream?cascadeId=%s&delta=1", cid))
		_ = c1.SetReadDeadline(time.Now().Add(2 * time.Second))
		var initFrame StreamUpdatePayload
		if err := c1.ReadJSON(&initFrame); err != nil {
			t.Fatalf("read initial init: %v", err)
		}
		_ = c1.Close()
		if initFrame.Type != "init" || len(initFrame.Steps) != 2 || initFrame.Rev == 0 {
			t.Fatalf("unexpected initial frame: type=%q steps=%d rev=%d", initFrame.Type, len(initFrame.Steps), initFrame.Rev)
		}

		var client g03ClientState
		client.applyFrame(t, initFrame)

		// Capture full-snapshot reference for unchanged state.
		expectedSteps := append([]TrajectoryStep(nil), client.steps...)
		expectedMessages := append([]CascadeMessageItem(nil), client.messages...)

		// 2. Drop cache & inject transient 503 on first reconnect fetch, then recover with unchanged 2-step content.
		ClearTrajectoryCache(cid)
		failNext.Store(true)

		c2 := dialWS(fmt.Sprintf("/gateway/cascade/stream?cascadeId=%s&delta=1&sinceRev=%d", cid, client.rev))
		defer c2.Close()

		select {
		case <-failedOnce:
		case <-time.After(2 * time.Second):
			t.Fatal("reconnect did not hit injected 503")
		}
		// Nudge stream touch listener so retry runs promptly instead of waiting a full second.
		time.Sleep(25 * time.Millisecond)
		p.notifyStreamTouch(cid)

		// Read frames received across 503 + recovery.
		_ = c2.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		for {
			var f StreamUpdatePayload
			err := c2.ReadJSON(&f)
			if err != nil {
				break
			}
			client.applyFrame(t, f)
			if f.Type == "noop" || (f.Type == "init" && len(f.Steps) == 2) || (f.Type == "update" && client.totalSteps == 2) {
				break
			}
		}

		if len(client.steps) != len(expectedSteps) || !reflect.DeepEqual(client.steps, expectedSteps) {
			t.Fatalf("G03 (unchanged after 503): client steps wiped/mismatched! got len=%d (%+v), want len=%d",
				len(client.steps), client.steps, len(expectedSteps))
		}
		if len(client.messages) != len(expectedMessages) || !reflect.DeepEqual(client.messages, expectedMessages) {
			t.Fatalf("G03 (unchanged after 503): client messages wiped/mismatched! got len=%d, want len=%d",
				len(client.messages), len(expectedMessages))
		}
	})

	t.Run("resumed_sinceRev_503_then_added_step", func(t *testing.T) {
		const (
			port  = 49302
			token = "tok-g03-b"
			cid   = "cid-g03-added-step"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		var failNext atomic.Bool
		failedOnce := make(chan struct{})
		var mu sync.Mutex
		currentTurns := 1 // starts at 2 steps, advances to 2 turns (4 steps) after 503

		p := &Proxy{activePort: port, activeToken: token}
		t.Cleanup(func() {
			p.agentStateHub.StopAll()
			p.summariesHub.StopAll()
		})
		installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				if failNext.CompareAndSwap(true, false) {
					mu.Lock()
					currentTurns = 2 // upstream adds a new turn (steps 3 & 4) before next retry
					mu.Unlock()
					close(failedOnce)
					return &http.Response{
						StatusCode: http.StatusServiceUnavailable,
						Header:     hdr,
						Body:       io.NopCloser(strings.NewReader(`{"error":"transient 503"}`)),
						Request:    r,
					}, nil
				}
				mu.Lock()
				turns := currentTurns
				mu.Unlock()
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(bytes.NewReader(buildG03TrajectoryJSON(cid, turns))),
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		}))

		dialWS := startInMemoryWSServer(t, http.HandlerFunc(p.HandleCascadeStream))

		// 1. Initial connection (2 steps).
		c1 := dialWS(fmt.Sprintf("/gateway/cascade/stream?cascadeId=%s&delta=1", cid))
		_ = c1.SetReadDeadline(time.Now().Add(2 * time.Second))
		var initFrame StreamUpdatePayload
		if err := c1.ReadJSON(&initFrame); err != nil {
			t.Fatalf("read initial init: %v", err)
		}
		_ = c1.Close()

		var client g03ClientState
		client.applyFrame(t, initFrame)

		// 2. Reconnect with sinceRev, hit 503 first, then upstream returns 4 steps.
		ClearTrajectoryCache(cid)
		failNext.Store(true)

		c2 := dialWS(fmt.Sprintf("/gateway/cascade/stream?cascadeId=%s&delta=1&sinceRev=%d", cid, client.rev))
		defer c2.Close()

		select {
		case <-failedOnce:
		case <-time.After(2 * time.Second):
			t.Fatal("reconnect did not hit injected 503")
		}
		time.Sleep(25 * time.Millisecond)
		ClearTrajectoryCache(cid)
		p.notifyStreamTouch(cid)

		_ = c2.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		for {
			var f StreamUpdatePayload
			if err := c2.ReadJSON(&f); err != nil {
				break
			}
			client.applyFrame(t, f)
			if client.totalSteps == 4 && len(client.steps) == 4 {
				break
			}
		}

		// 3. Connect a brand-new full-snapshot client cRef without sinceRev and compare 100%.
		cRef := dialWS(fmt.Sprintf("/gateway/cascade/stream?cascadeId=%s&delta=1", cid))
		defer cRef.Close()
		_ = cRef.SetReadDeadline(time.Now().Add(2 * time.Second))
		var refInit StreamUpdatePayload
		if err := cRef.ReadJSON(&refInit); err != nil {
			t.Fatalf("read reference full init: %v", err)
		}
		var refClient g03ClientState
		refClient.applyFrame(t, refInit)

		if !reflect.DeepEqual(client.steps, refClient.steps) {
			t.Fatalf("G03 (added step after 503): client steps diverged from full snapshot! got len=%d (%+v), want len=%d (%+v)",
				len(client.steps), client.steps, len(refClient.steps), refClient.steps)
		}
		if !reflect.DeepEqual(client.messages, refClient.messages) {
			t.Fatalf("G03 (added step after 503): client messages diverged from full snapshot! got len=%d (%+v), want len=%d (%+v)",
				len(client.messages), client.messages, len(refClient.messages), refClient.messages)
		}
	})

	t.Run("empty_init_resets_baseline_and_forces_full_init_on_recovery", func(t *testing.T) {
		const (
			port  = 49303
			token = "tok-g03-c"
			cid   = "cid-g03-cold-empty-init"
		)
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		var failNext atomic.Bool
		failNext.Store(true)
		failedOnce := make(chan struct{})

		p := &Proxy{activePort: port, activeToken: token}
		t.Cleanup(func() {
			p.agentStateHub.StopAll()
			p.summariesHub.StopAll()
		})
		installMockProxyTransport(p, g01RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			hdr.Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				if failNext.CompareAndSwap(true, false) {
					close(failedOnce)
					return &http.Response{
						StatusCode: http.StatusServiceUnavailable,
						Header:     hdr,
						Body:       io.NopCloser(strings.NewReader(`{"error":"cold 503"}`)),
						Request:    r,
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(bytes.NewReader(buildG03TrajectoryJSON(cid, 2))),
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     hdr,
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		}))

		dialWS := startInMemoryWSServer(t, http.HandlerFunc(p.HandleCascadeStream))

		// Fresh connect without valid sinceRev gets fallback empty init on 503, then MUST get full Type=="init" (Delta==false) on recovery.
		c := dialWS(fmt.Sprintf("/gateway/cascade/stream?cascadeId=%s&delta=1", cid))
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))

		var f1 StreamUpdatePayload
		if err := c.ReadJSON(&f1); err != nil {
			t.Fatalf("read fallback empty init: %v", err)
		}
		if f1.Type != "init" || len(f1.Steps) != 0 {
			t.Fatalf("expected initial fallback empty init, got type=%q steps=%d", f1.Type, len(f1.Steps))
		}

		<-failedOnce
		time.Sleep(25 * time.Millisecond)
		p.notifyStreamTouch(cid)

		var f2 StreamUpdatePayload
		if err := c.ReadJSON(&f2); err != nil {
			t.Fatalf("read post-503 recovery frame: %v", err)
		}
		if f2.Type != "init" || f2.Delta || len(f2.Steps) != 4 || len(f2.Messages) != 4 {
			t.Fatalf("G03: expected full init snapshot after fallback empty init, got type=%q delta=%v steps=%d msgs=%d",
				f2.Type, f2.Delta, len(f2.Steps), len(f2.Messages))
		}
	})
}
