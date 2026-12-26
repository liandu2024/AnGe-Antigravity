package hub

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"

	"github.com/gorilla/websocket"
)

type pipeHijackResponseWriter struct {
	conn   net.Conn
	brw    *bufio.ReadWriter
	header http.Header
	wrote  bool
}

func newPipeHijackResponseWriter(c net.Conn, br *bufio.Reader) *pipeHijackResponseWriter {
	bw := bufio.NewWriter(c)
	return &pipeHijackResponseWriter{
		conn:   c,
		brw:    bufio.NewReadWriter(br, bw),
		header: make(http.Header),
	}
}

func (w *pipeHijackResponseWriter) Header() http.Header { return w.header }

func (w *pipeHijackResponseWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	_, _ = fmt.Fprintf(w.brw, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code))
	_ = w.header.Write(w.brw)
	_, _ = w.brw.WriteString("\r\n")
	_ = w.brw.Flush()
}

func (w *pipeHijackResponseWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.brw.Write(b)
	_ = w.brw.Flush()
	return n, err
}

func (w *pipeHijackResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.conn, w.brw, nil
}

type noopPushSender struct{}

func (noopPushSender) Send(_ context.Context, _ notifier.PushPayload) error { return nil }

// attachPipeWSServer wires an in-memory net.Pipe() WebSocket server to h.wsDialContext (zero TCP bind).
func attachPipeWSServer(t *testing.T, h *Hub, onConn func(stopCh <-chan struct{}, ws *websocket.Conn)) string {
	t.Helper()
	var wg sync.WaitGroup
	stopCh := make(chan struct{})
	t.Cleanup(func() {
		close(stopCh)
		h.Stop()
		wg.Wait()
	})

	h.wsDialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		select {
		case <-stopCh:
			return nil, context.Canceled
		default:
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		clientConn, serverConn := net.Pipe()
		wg.Add(1)
		go func() {
			defer wg.Done()
			br := bufio.NewReader(serverConn)
			req, err := http.ReadRequest(br)
			if err != nil {
				_ = serverConn.Close()
				return
			}
			rw := newPipeHijackResponseWriter(serverConn, br)
			ws, err := hubWSUpgrader.Upgrade(rw, req, nil)
			if err != nil {
				_ = serverConn.Close()
				return
			}
			onConn(stopCh, ws)
		}()
		return clientConn, nil
	}

	return (&url.URL{Scheme: "http", Host: "192.168.250.10:58900"}).String()
}

func TestH02_HeadlessHubForwardsAlertsSkipsSilentAndDedupsDualChannel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	notif := notifier.NewNotifierWithSender(config.NotificationConfig{
		Enabled:       true,
		SoundAction:   "default",
		SoundComplete: "complete",
	}, noopPushSender{})

	h, err := NewHub(Options{
		HubID:            "hub-h02",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "h02-secret",
		DisableDiscovery: true,
		Notifier:         notif,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.watcherBackoff = 10 * time.Millisecond

	wsReady := make(chan *websocket.Conn, 1)

	nodeBaseURL := attachPipeWSServer(t, h, func(stopCh <-chan struct{}, ws *websocket.Conn) {
		defer ws.Close()
		_ = ws.WriteJSON(hubEventsFrame{Type: "hello", Rev: 1, Desktop: "ok"})
		select {
		case wsReady <- ws:
		default:
		}
		<-stopCh
	})

	nodeCfg := NodeConfig{
		ID:      "node-studio",
		Name:    "StudioMac",
		BaseURL: nodeBaseURL,
		Token:   "tok-studio",
		Static:  true,
		Enabled: true,
	}
	if _, err := h.Store().UpsertNode(nodeCfg); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	sub, unsub := h.events.subscribe()
	defer unsub()

	h.ensureRemoteEventWatcher(nodeCfg)
	var remoteWS *websocket.Conn
	select {
	case remoteWS = <-wsReady:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for remote node WS watcher connection")
	}

	handler := h.WrapHandler(http.NotFoundHandler())
	postNodePush := func(ev NodeEventPayload) {
		t.Helper()
		raw, _ := json.Marshal(ev)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderHubToken, nodeCfg.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /api/v1/hub/internal/event status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	// 1. Approval event delivered via BOTH reverse "push" AND /gateway/events "alert" -> must deduplicate to 1 alert
	postNodePush(NodeEventPayload{
		Type:      "push",
		NodeID:    nodeCfg.ID,
		NodeName:  nodeCfg.Name,
		CascadeID: "cas-approve-1",
		Category:  "antigravity_action",
		Title:     "需要您的确认",
		Body:      "允许执行部署脚本",
		Silent:    false,
	})
	if err := remoteWS.WriteJSON(hubEventsFrame{
		Type: "alert",
		Rev:  2,
		Alert: &hubAlertPayload{
			Kind:      "action",
			CascadeID: "cas-approve-1",
			Title:     "需要您的确认",
			Body:      "允许执行部署脚本",
		},
	}); err != nil {
		t.Fatalf("WriteJSON alert: %v", err)
	}

	// 2. Silent update via reverse "push" -> must bump rev ONLY and emit ZERO alert frames
	revBeforeSilent := h.events.currentRev()
	postNodePush(NodeEventPayload{
		Type:      "push",
		NodeID:    nodeCfg.ID,
		NodeName:  nodeCfg.Name,
		CascadeID: "cas-silent-1",
		Category:  "antigravity_complete",
		Title:     "Silent Background Sync",
		Body:      "Silent state refresh",
		Silent:    true,
	})
	if h.events.currentRev() <= revBeforeSilent {
		t.Fatalf("expected silent push to advance Hub events rev (before=%d after=%d)", revBeforeSilent, h.events.currentRev())
	}

	// 3. Completion event via reverse "push" -> 1 alert (kind="done")
	postNodePush(NodeEventPayload{
		Type:      "push",
		NodeID:    nodeCfg.ID,
		NodeName:  nodeCfg.Name,
		CascadeID: "cas-done-1",
		Category:  "antigravity_complete",
		Title:     "任务已完成",
		Body:      "重构与测试全部通过",
		Silent:    false,
	})

	// Collect all alerts within 150ms window
	var got []hubAlertPayload
	collectDeadline := time.After(150 * time.Millisecond)
collectLoop:
	for {
		select {
		case al := <-sub.alerts:
			got = append(got, al)
		case <-collectDeadline:
			break collectLoop
		}
	}

	if len(got) != 2 {
		t.Fatalf("H02: expected exactly 2 alerts (1 action + 1 done, 0 silent, 0 duplicate), got %d: %+v", len(got), got)
	}
	if got[0].Kind != "action" || got[0].CascadeID != "cas-approve-1" {
		t.Fatalf("H02: unexpected first alert: %+v", got[0])
	}
	if !strings.Contains(got[0].Title+" "+got[0].Body, "[StudioMac]") {
		t.Fatalf("H02: expected node origin tag [StudioMac] on forwarded alert, got %+v", got[0])
	}
	if got[1].Kind != "done" || got[1].CascadeID != "cas-done-1" {
		t.Fatalf("H02: unexpected second alert: %+v", got[1])
	}
	for _, al := range got {
		if al.CascadeID == "cas-silent-1" {
			t.Fatalf("H02: silent event must never emit alert frame: %+v", al)
		}
	}
}

func TestH03_RemoteWatcherReconnectDetectsMissedRevAdvanceAndRollback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	h, err := NewHub(Options{
		HubID:            "hub-h03",
		HubName:          "H03Hub",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "h03-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.watcherBackoff = 8 * time.Millisecond

	type wsSession struct {
		ws   *websocket.Conn
		done chan struct{}
	}
	sessions := make(chan wsSession, 8)

	nodeBaseURL := attachPipeWSServer(t, h, func(stopCh <-chan struct{}, ws *websocket.Conn) {
		s := wsSession{ws: ws, done: make(chan struct{})}
		select {
		case sessions <- s:
		case <-stopCh:
			_ = ws.Close()
			return
		}
		select {
		case <-s.done:
		case <-stopCh:
		}
		_ = ws.Close()
	})

	nodeCfg := NodeConfig{
		ID:      "node-h03",
		Name:    "RemoteNodeH03",
		BaseURL: nodeBaseURL,
		Token:   "tok-h03",
		Static:  true,
		Enabled: true,
	}
	if _, err := h.Store().UpsertNode(nodeCfg); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	nextSession := func(label string) wsSession {
		t.Helper()
		select {
		case s := <-sessions:
			return s
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for WS session %s", label)
			return wsSession{}
		}
	}

	waitRevAdvance := func(prev uint64, label string) uint64 {
		t.Helper()
		deadline := time.Now().Add(400 * time.Millisecond)
		for time.Now().Before(deadline) {
			if cur := h.events.currentRev(); cur > prev {
				return cur
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("H03 (%s): expected Hub rev > %d after reconnect hello, stuck at %d", label, prev, h.events.currentRev())
		return prev
	}

	h.ensureRemoteEventWatcher(nodeCfg)

	// 1. Initial connection establishes baseline rev=5
	s1 := nextSession("initial")
	if err := s1.ws.WriteJSON(hubEventsFrame{Type: "hello", Rev: 5, Desktop: "ok"}); err != nil {
		t.Fatalf("s1 write hello: %v", err)
	}
	time.Sleep(25 * time.Millisecond)
	revAfterS1 := h.events.currentRev()
	close(s1.done)

	// 2. Reconnect after offline rename/archive advanced node rev 5 -> 8: MUST bump Hub rev
	s2 := nextSession("reconnect-advance")
	if err := s2.ws.WriteJSON(hubEventsFrame{Type: "hello", Rev: 8, Desktop: "ok"}); err != nil {
		t.Fatalf("s2 write hello: %v", err)
	}
	revAfterS2 := waitRevAdvance(revAfterS1, "rev advance 5->8")
	close(s2.done)

	// 3. Reconnect after remote node restart rolled rev 8 -> 1: MUST bump Hub rev
	s3 := nextSession("reconnect-rollback")
	if err := s3.ws.WriteJSON(hubEventsFrame{Type: "hello", Rev: 1, Desktop: "ok"}); err != nil {
		t.Fatalf("s3 write hello: %v", err)
	}
	revAfterS3 := waitRevAdvance(revAfterS2, "rev rollback 8->1")
	close(s3.done)

	// 4. Reconnect with unchanged rev=1: MUST NOT emit spurious BumpEvents
	s4 := nextSession("reconnect-unchanged")
	if err := s4.ws.WriteJSON(hubEventsFrame{Type: "hello", Rev: 1, Desktop: "ok"}); err != nil {
		t.Fatalf("s4 write hello: %v", err)
	}
	time.Sleep(45 * time.Millisecond)
	if got := h.events.currentRev(); got != revAfterS3 {
		t.Fatalf("H03 (unchanged rev=1): expected Hub rev to stay %d, got %d", revAfterS3, got)
	}
	close(s4.done)
}
