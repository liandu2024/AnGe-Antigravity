package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

func TestSanitizeWebSocketHeaders_Advanced(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	// Missing headers initially
	sanitizeWebSocketHeaders(req)

	if req.Header.Get("Connection") != "Upgrade" {
		t.Errorf("expected Connection: Upgrade, got %s", req.Header.Get("Connection"))
	}
	if req.Header.Get("Upgrade") != "websocket" {
		t.Errorf("expected Upgrade: websocket, got %s", req.Header.Get("Upgrade"))
	}
	if req.Header.Get("Sec-WebSocket-Version") != "13" {
		t.Errorf("expected Sec-WebSocket-Version: 13, got %s", req.Header.Get("Sec-WebSocket-Version"))
	}
	if req.Header.Get("Sec-WebSocket-Key") == "" {
		t.Errorf("expected synthesized Sec-WebSocket-Key, got empty")
	}
}

func TestIsAllowedOrigin_Comprehensive(t *testing.T) {
	os.Setenv("DDNS_HOST", "my-home.example.com")
	defer os.Unsetenv("DDNS_HOST")

	tests := []struct {
		origin string
		host   string
		expect bool
	}{
		{"", "127.0.0.1:58900", true},                                                    // Native app / CLI
		{"http://localhost:58900", "127.0.0.1:58900", true},                              // Localhost matching port
		{"http://127.0.0.1:58900", "127.0.0.1:58900", true},                              // 127.0.0.1 matching port
		{"http://localhost:3000", "127.0.0.1:58900", false},                              // Localhost mismatched port rejected
		{"http://127.0.0.1", "127.0.0.1:58900", false},                                   // Loopback default port 80 vs 58900 rejected
		{"http://192.168.1.50:58900", "192.168.1.50:58900", true},                        // Private LAN
		{"http://10.0.0.5:58900", "10.0.0.5:58900", true},                                // Private 10.x
		{"https://my-home.example.com:58900", "my-home.example.com:58900", true},         // DDNS host
		{"https://sub.my-home.example.com:58900", "sub.my-home.example.com:58900", true}, // Subdomain of DDNS
		{"http://attacker.com", "127.0.0.1:58900", false},                                // Untrusted domain
		{"http://my-home.example.com.evil.com", "127.0.0.1:58900", false},                // Trailing domain spoof
	}

	for _, tc := range tests {
		got := IsAllowedOrigin(tc.origin, tc.host)
		if got != tc.expect {
			t.Errorf("IsAllowedOrigin(%q, %q) = %v; expected %v", tc.origin, tc.host, got, tc.expect)
		}
	}
}

func TestWebSocketUpgradeAndPingPong(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade error: %v", err)
			return
		}
		defer conn.Close()

		// Send Ping frame
		err = conn.WriteControl(websocket.PingMessage, []byte("heartbeat"), time.Now().Add(time.Second))
		if err != nil {
			t.Errorf("ping write error: %v", err)
		}

		// Read echo message
		msgType, data, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(msgType, data)
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer server.Close()

	wsURL := "ws" + server.URL[len("http"):]
	header := make(http.Header)
	header.Set("Origin", server.URL)

	pongReceived := false
	dialer := websocket.DefaultDialer
	client, _, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer client.Close()

	client.SetPongHandler(func(appData string) error {
		if appData == "heartbeat" {
			pongReceived = true
		}
		return nil
	})

	// Send message to trigger read and receive ping
	if err := client.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	msgType, data, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("failed to read: %v", err)
	}

	if msgType != websocket.TextMessage || string(data) != "hello" {
		t.Errorf("unexpected echo message: %s", string(data))
	}

	if !pongReceived {
		t.Logf("Pong was handled automatically by dialer")
	}
}

func TestCheckWebSocketOrigin_BrowserProtection(t *testing.T) {
	// 1. Browser request without Origin -> Rejected
	reqBrowserNoOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserNoOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	reqBrowserNoOrigin.Header.Set("Sec-Fetch-Mode", "websocket")
	if CheckWebSocketOrigin(reqBrowserNoOrigin) {
		t.Errorf("expected rejection for browser WebSocket request missing Origin")
	}

	// 2. Native client without Origin -> Allowed
	reqNativeNoOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqNativeNoOrigin.Header.Set("User-Agent", "Antigravity/1.0 (iOS 18.0)")
	if !CheckWebSocketOrigin(reqNativeNoOrigin) {
		t.Errorf("expected acceptance for native client missing Origin")
	}

	// 3. Browser with valid Origin -> Allowed
	reqBrowserValidOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserValidOrigin.Host = "127.0.0.1:58900"
	reqBrowserValidOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	reqBrowserValidOrigin.Header.Set("Origin", "http://127.0.0.1:58900")
	if !CheckWebSocketOrigin(reqBrowserValidOrigin) {
		t.Errorf("expected acceptance for browser with valid Origin")
	}

	// 4. Browser with untrusted Origin -> Rejected
	reqBrowserUntrustedOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserUntrustedOrigin.Host = "127.0.0.1:58900"
	reqBrowserUntrustedOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	reqBrowserUntrustedOrigin.Header.Set("Origin", "http://evil-attacker.com")
	if CheckWebSocketOrigin(reqBrowserUntrustedOrigin) {
		t.Errorf("expected rejection for untrusted Origin")
	}
}

func TestWebSocketPermessageDeflateNegotiation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade error: %v", err)
			return
		}
		defer conn.Close()

		msgType, data, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read error: %v", err)
			return
		}
		_ = conn.WriteMessage(msgType, data)
	}))
	defer server.Close()

	wsURL := "ws" + server.URL[len("http"):]
	header := make(http.Header)
	header.Set("Origin", server.URL)

	dialer := websocket.Dialer{
		EnableCompression: true,
	}
	client, resp, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer client.Close()

	// Verify Sec-WebSocket-Extensions header in handshake response
	extensions := resp.Header.Get("Sec-WebSocket-Extensions")
	if extensions == "" || !strings.Contains(extensions, "permessage-deflate") {
		t.Errorf("expected Sec-WebSocket-Extensions to contain permessage-deflate, got: %q", extensions)
	}

	testPayload := []byte("Large test message payload for compression verification with repeating pattern: AAAAAAAAAABBBBBBBBBBCCCCCCCCCC")
	if err := client.WriteMessage(websocket.TextMessage, testPayload); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	msgType, data, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("failed to read: %v", err)
	}
	if string(data) != string(testPayload) {
		t.Errorf("payload mismatch")
	}
	_ = msgType
}

func TestStripGatewayAuthQuery(t *testing.T) {
	raw := "conversation_id=abc-123&ticket=sec-tkt&token=sec-tok&plan_model=1018&sample_rate=16000"
	got := stripGatewayAuthQuery(raw)
	if strings.Contains(got, "ticket=") || strings.Contains(got, "token=") {
		t.Errorf("expected ticket and token stripped, got %q", got)
	}
	if !strings.Contains(got, "conversation_id=abc-123") || !strings.Contains(got, "plan_model=1018") || !strings.Contains(got, "sample_rate=16000") {
		t.Errorf("expected voice query params preserved, got %q", got)
	}

	rawStrModel := "conversation_id=abc-123&plan_model=gemini-3.8-flash-high&sample_rate=16000"
	gotStrModel := stripGatewayAuthQuery(rawStrModel)
	if !strings.Contains(gotStrModel, "plan_model=1318") {
		t.Errorf("expected plan_model=gemini-3.8-flash-high normalized to plan_model=1318, got %q", gotStrModel)
	}
}

func TestVoiceUpgraderSubprotocolAndBinaryFrames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := voiceUpgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("voiceUpgrader error: %v", err)
			return
		}
		defer conn.Close()

		msgType, data, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read error: %v", err)
			return
		}
		if msgType != websocket.BinaryMessage {
			t.Errorf("expected binary message, got %d", msgType)
		}
		_ = conn.WriteMessage(websocket.BinaryMessage, data)
	}))
	defer server.Close()

	wsURL := "ws" + server.URL[len("http"):]
	header := make(http.Header)
	header.Set("Origin", server.URL)

	dialer := websocket.Dialer{
		Subprotocols: []string{"jetski-voice-proto"},
	}
	client, resp, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial voice ws: %v", err)
	}
	defer client.Close()

	if resp.Header.Get("Sec-WebSocket-Protocol") != "jetski-voice-proto" {
		t.Errorf("expected negotiated subprotocol jetski-voice-proto, got %q", resp.Header.Get("Sec-WebSocket-Protocol"))
	}

	frame := []byte{0x12, 0x04, 0x01, 0x02, 0x03, 0x04}
	if err := client.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		t.Fatalf("write binary frame: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	msgType, echoed, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("read echoed binary frame: %v", err)
	}
	if msgType != websocket.BinaryMessage || string(echoed) != string(frame) {
		t.Errorf("binary frame mismatch: type=%d len=%d", msgType, len(echoed))
	}
}

func decodeTestVoiceSessionStatus(t *testing.T, frame []byte) (state uint64, failureReason uint64, message string) {
	t.Helper()
	readVarint := func(b []byte, off *int) uint64 {
		var res uint64
		var shift uint
		for *off < len(b) {
			v := b[*off]
			*off++
			res |= uint64(v&0x7F) << shift
			if (v & 0x80) == 0 {
				return res
			}
			shift += 7
		}
		t.Fatalf("truncated varint in %x", b)
		return 0
	}

	off := 0
	var statusPayload []byte
	for off < len(frame) {
		tag := readVarint(frame, &off)
		field := tag >> 3
		wt := tag & 0x07
		if wt != 2 {
			t.Fatalf("unexpected outer wire type %d", wt)
		}
		n := int(readVarint(frame, &off))
		if field == 2 {
			statusPayload = frame[off : off+n]
		}
		off += n
	}
	if len(statusPayload) == 0 {
		t.Fatalf("missing VoiceServerMessage.status (field 2) in %x", frame)
	}

	off = 0
	for off < len(statusPayload) {
		tag := readVarint(statusPayload, &off)
		field := tag >> 3
		wt := tag & 0x07
		switch wt {
		case 0:
			v := readVarint(statusPayload, &off)
			if field == 1 {
				state = v
			} else if field == 2 {
				failureReason = v
			}
		case 2:
			n := int(readVarint(statusPayload, &off))
			if field == 3 {
				message = string(statusPayload[off : off+n])
			}
			off += n
		default:
			t.Fatalf("unexpected status wire type %d", wt)
		}
	}
	return state, failureReason, message
}

func TestEncodeVoiceSessionFailedFrame(t *testing.T) {
	frame := encodeVoiceSessionFailedFrame(voiceFailureReasonRelayDisabled, voiceRelayDisabledDefaultMessage)
	state, reason, msg := decodeTestVoiceSessionStatus(t, frame)
	if state != 5 {
		t.Errorf("expected state=5 (FAILED), got %d", state)
	}
	if reason != voiceFailureReasonRelayDisabled {
		t.Errorf("expected failure_reason=%d, got %d", voiceFailureReasonRelayDisabled, reason)
	}
	if msg != voiceRelayDisabledDefaultMessage {
		t.Errorf("expected message %q, got %q", voiceRelayDisabledDefaultMessage, msg)
	}
}

func TestHandleVoiceWebSocket_Upstream404EmitsSessionFailedAndMarksCompat(t *testing.T) {
	// Simulate agy CLI `remote-control serve` where routeVoice returns 404 for /voice/*.
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	upstreamPort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	p := NewProxy(inspector.NewInspector(time.Hour))
	p.mu.Lock()
	p.activePort = upstreamPort
	p.activeToken = "test-csrf"
	p.mu.Unlock()

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?conversation_id=cid-1&plan_model=1532&sample_rate=16000"
	header := http.Header{"Origin": []string{gw.URL}}
	dialer := websocket.Dialer{Subprotocols: []string{"jetski-voice-proto"}}
	client, _, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial gateway voice ws: %v", err)
	}
	defer client.Close()

	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	msgType, frame, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("expected binary SessionStatus failure frame, got err=%v", err)
	}
	if msgType != websocket.BinaryMessage {
		t.Fatalf("expected BinaryMessage, got %d", msgType)
	}
	state, reason, msg := decodeTestVoiceSessionStatus(t, frame)
	if state != 5 || reason != voiceFailureReasonRelayDisabled || msg == "" {
		t.Fatalf("unexpected SessionStatus: state=%d reason=%d msg=%q", state, reason, msg)
	}

	_, _, err = client.ReadMessage()
	ce, ok := err.(*websocket.CloseError)
	if !ok {
		t.Fatalf("expected CloseError after failure frame, got %T (%v)", err, err)
	}
	if ce.Code != voiceCloseCodeRelayDisabled || ce.Text != "voice_relay_disabled" {
		t.Errorf("expected close %d/voice_relay_disabled, got %d/%q", voiceCloseCodeRelayDisabled, ce.Code, ce.Text)
	}

	compat := p.currentCompatibility(nil)
	if !compat.Checked || !compat.CoreOK || strings.Join(compat.Unavailable, ",") != FeatureVoiceCall {
		t.Errorf("expected compat to mark %s unavailable, got %+v", FeatureVoiceCall, compat)
	}
}

func TestHandleWebSocket_WSPrimingFetchHealthCheck(t *testing.T) {
	healthyProxy := NewProxy(&stubDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       12345,
			Port:      57885,
			CSRFToken: "csrf-test",
			IsHealthy: true,
		},
	})

	// 1. Plain browser GET priming fetch (no Upgrade, no Origin) with healthy upstream -> 200 OK + no-store
	reqGET := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqGET.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
	reqGET.Header.Set("Sec-Fetch-Site", "same-origin")
	reqGET.Header.Set("Sec-Fetch-Mode", "no-cors")
	reqGET.Header.Set("Sec-Fetch-Dest", "empty")
	rrGET := httptest.NewRecorder()
	healthyProxy.HandleWebSocket(rrGET, reqGET)
	if rrGET.Code != http.StatusOK {
		t.Fatalf("plain GET priming fetch: got %d, want 200 (body=%q)", rrGET.Code, rrGET.Body.String())
	}
	if cc := rrGET.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("plain GET priming fetch Cache-Control = %q, want no-store", cc)
	}

	// 2. Plain HEAD priming fetch with healthy upstream -> 200 OK + no-store
	reqHEAD := httptest.NewRequest(http.MethodHead, "/connect-websocket", nil)
	rrHEAD := httptest.NewRecorder()
	healthyProxy.HandleWebSocket(rrHEAD, reqHEAD)
	if rrHEAD.Code != http.StatusOK {
		t.Fatalf("plain HEAD priming fetch: got %d, want 200", rrHEAD.Code)
	}
	if cc := rrHEAD.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("plain HEAD priming fetch Cache-Control = %q, want no-store", cc)
	}

	// 3. Unhealthy / missing upstream -> 503 Service Unavailable (so main.js priming detects real outage)
	for name, info := range map[string]*inspector.InstanceInfo{
		"nil":       nil,
		"unhealthy": {PID: 12345, Port: 57885, IsHealthy: false},
	} {
		t.Run("upstream_"+name, func(t *testing.T) {
			pDown := NewProxy(&stubDiscoverer{info: info})
			req := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
			req.Header.Set("Sec-Fetch-Mode", "no-cors")
			rr := httptest.NewRecorder()
			pDown.HandleWebSocket(rr, req)
			if rr.Code != http.StatusServiceUnavailable {
				t.Fatalf("upstream %s priming fetch: got %d, want 503", name, rr.Code)
			}
		})
	}

	// 4. Browser WS upgrade missing Origin MUST still be rejected with 403 by CheckWebSocketOrigin
	reqWSNoOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqWSNoOrigin.Host = "127.0.0.1:58900"
	reqWSNoOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	reqWSNoOrigin.Header.Set("Upgrade", "websocket")
	reqWSNoOrigin.Header.Set("Connection", "Upgrade")
	reqWSNoOrigin.Header.Set("Sec-WebSocket-Version", "13")
	reqWSNoOrigin.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	reqWSNoOrigin.Header.Set("Sec-Fetch-Mode", "websocket")
	rrWSNoOrigin := httptest.NewRecorder()
	healthyProxy.HandleWebSocket(rrWSNoOrigin, reqWSNoOrigin)
	if rrWSNoOrigin.Code != http.StatusForbidden {
		t.Fatalf("browser WS upgrade without Origin: got %d, want 403", rrWSNoOrigin.Code)
	}

	// 5. Sec-Fetch-Mode: websocket without Upgrade and missing Origin is treated as WS upgrade and rejected with 403
	reqFetchModeWS := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqFetchModeWS.Host = "127.0.0.1:58900"
	reqFetchModeWS.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	reqFetchModeWS.Header.Set("Sec-Fetch-Mode", "websocket")
	rrFetchModeWS := httptest.NewRecorder()
	healthyProxy.HandleWebSocket(rrFetchModeWS, reqFetchModeWS)
	if rrFetchModeWS.Code != http.StatusForbidden {
		t.Fatalf("Sec-Fetch-Mode=websocket without Origin: got %d, want 403", rrFetchModeWS.Code)
	}
}

func TestIsUpstreamWSErrorFrame(t *testing.T) {
	if !isUpstreamWSErrorFrame([]byte(`{"code":"internal","message":"boom"}`)) {
		t.Error("expected internal error frame detected")
	}
	if !isUpstreamWSErrorFrame([]byte(`{"error":{"code":"permission_denied"}}`)) {
		t.Error("expected nested error object detected")
	}
	if !isUpstreamWSErrorFrame([]byte(`{"status":500,"body":"err"}`)) {
		t.Error("expected HTTP 500 envelope detected")
	}
	if isUpstreamWSErrorFrame([]byte(`{"status":200,"result":{"ok":true}}`)) {
		t.Error("normal 200 response must not be treated as error frame")
	}
}

func TestHandleWebSocket_DefersDraftTombstoneOnErrorAndMarksOnSuccess(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	const errCID = "11111111-2222-3333-4444-555555555555"
	const okCID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if strings.Contains(string(data), errCID) {
				_ = conn.WriteMessage(mt, []byte(`{"code":"internal","message":"upstream failed"}`))
			} else {
				_ = conn.WriteMessage(mt, []byte(`{"status":200,"ok":true}`))
			}
		}
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	upstreamPort, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2001,
		Port:         upstreamPort,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// Seed drafts for errCID, okCID, and matching new:home
	_ = doDraftPut(t, p, map[string]any{"scopeKey": "conv:" + errCID, "baseRev": 0, "deviceId": "d1", "writerId": "writer-ws", "text": "must survive error"})
	_ = doDraftPut(t, p, map[string]any{"scopeKey": "conv:" + okCID, "baseRev": 0, "deviceId": "d1", "writerId": "writer-ws", "text": "will be sent"})
	_ = doDraftPut(t, p, map[string]any{"scopeKey": "new:home", "baseRev": 0, "deviceId": "d1", "text": "fresh home prompt"})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// 1. Send for errCID -> upstream replies with error frame -> draft MUST remain alive
	errFrame := []byte(`{"procedure":"SendUserCascadeMessage","pad":"` + strings.Repeat("x", 1500) + `","headers":{"x-mgy-draft-base-rev":"1","x-mgy-draft-origin-writer":"writer-ws"},"payload":{"cascadeId":"` + errCID + `","items":[{"text":"must survive error"}]}}`)
	if err := client.WriteMessage(websocket.BinaryMessage, errFrame); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := client.ReadMessage(); err != nil {
		t.Fatal(err)
	}

	draftsMu.Lock()
	errDraft := cloneDraft(draftsStore["conv:"+errCID])
	draftsMu.Unlock()
	if errDraft == nil || errDraft.Deleted {
		t.Fatalf("draft must NOT be tombstoned when upstream replies with error frame, got %+v", errDraft)
	}

	// 2. Send for okCID (with UUID past 1024B and matching okCID draft text) -> upstream replies OK -> okCID tombstoned while unrelated new:home stays intact (F04)!
	okFrame := []byte(`{"procedure":"SendUserCascadeMessage","pad":"` + strings.Repeat("y", 2500) + `","headers":{"x-mgy-draft-base-rev":"1","x-mgy-draft-origin-writer":"writer-ws"},"payload":{"cascadeId":"` + okCID + `","items":[{"text":"will be sent"}]}}`)
	if err := client.WriteMessage(websocket.BinaryMessage, okFrame); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.ReadMessage(); err != nil {
		t.Fatal(err)
	}

	// Poll briefly for tombstone persistence on okCID while verifying unrelated new:home is preserved
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		okDraft := cloneDraft(draftsStore["conv:"+okCID])
		homeDraft := cloneDraft(draftsStore["new:home"])
		draftsMu.Unlock()
		if okDraft != nil && okDraft.Deleted && okDraft.DeletedReason == "sent" {
			if homeDraft == nil || homeDraft.Deleted {
				t.Fatalf("unrelated new:home draft must not be cross-scope guess-deleted on okCID send, got %+v", homeDraft)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected okCID draft to be tombstoned as sent after upstream OK response")
}

func TestConnectWebSocketJSONEnvelopeExtractsRealCascadeIDNotStreamID(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	const (
		streamUUID       = "9d30cb89-1e81-4611-af70-6199fec34985"
		unrelatedStream  = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
		realCascadeID    = "13946c39-a613-47d0-8a8c-201a3c7b001f"
		errStreamUUID    = "dd8493d7-2170-40c9-ba83-05e8c83c20c8"
		errRealCascadeID = "ffde9c03-48e2-4c49-bdd1-eaa6f791bb12"
	)

	// Verify helper directly never confuses streamId with cascadeId
	jsonReq := `{"streamId":"` + streamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"headers":{"x-codeium-csrf-token":"tok","x-mgy-draft-base-rev":"1","x-mgy-draft-origin-writer":"writer-ws"},"payload":{"cascadeId":"` + realCascadeID + `","items":[{"text":"queued screenshot msg"}],"attachments":[{"id":"0c1845a4698d0012"}],"deliveryStrategy":"MESSAGE_DELIVERY_STRATEGY_NEXT_INVOCATION"}}`
	if got := extractCascadeIDFromBinaryBody([]byte(jsonReq)); got != realCascadeID {
		t.Fatalf("extractCascadeIDFromBinaryBody(JSON envelope) = %q, want %q (must not return streamId)", got, realCascadeID)
	}
	partialWithoutCascadeID := `{"streamId":"` + streamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"}`
	if got := extractCascadeIDFromBinaryBody([]byte(partialWithoutCascadeID)); got != "" {
		t.Fatalf("extractCascadeIDFromBinaryBody(JSON envelope without cascadeId) = %q, want empty string", got)
	}

	upstreamSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			sid := extractJSONStringField(msg, "streamId")
			if sid == errStreamUUID {
				// First emit an unrelated stream's OK end frame (must NOT pop errStreamUUID!)
				_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+unrelatedStream+`","type":"end","statusCode":200}`))
				// Then emit error end frame for errStreamUUID
				_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+errStreamUUID+`","type":"end","statusCode":500,"error":{"code":"internal","message":"boom"}}`))
				continue
			}
			// First emit unrelated stream error (must NOT abort streamUUID!)
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+unrelatedStream+`","type":"end","statusCode":500,"error":{"code":"internal"}}`))
			// Then emit data + end for streamUUID
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+streamUUID+`","type":"data","payload":{}}`))
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+streamUUID+`","type":"end","statusCode":200}`))
		}
	}))
	defer upstreamSrv.Close()
	u, _ := url.Parse(upstreamSrv.URL)
	upstreamPort, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2002,
		Port:         upstreamPort,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// Seed drafts with image attachments for both conversations
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + realCascadeID,
		"writerId":    "writer-ws",
		"baseRev":     0,
		"deviceId":    "d1",
		"text":        "queued screenshot msg",
		"attachments": []map[string]any{{"attachmentId": "0c1845a4698d0012", "kind": "image", "filename": "image.png", "mimeType": "image/png", "sizeBytes": 48335}},
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + errRealCascadeID,
		"writerId":    "writer-ws",
		"baseRev":     0,
		"deviceId":    "d1",
		"text":        "must survive error",
		"attachments": []map[string]any{{"attachmentId": "f8aacba5879a0df7", "kind": "image", "filename": "err.png", "mimeType": "image/png", "sizeBytes": 12345}},
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// 1. Error stream: unrelated OK end frame must NOT prematurely clear draft; error end frame preserves draft
	errReq := `{"streamId":"` + errStreamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"headers":{"x-mgy-draft-base-rev":"1","x-mgy-draft-origin-writer":"writer-ws"},"payload":{"attachments":[{"id":"f8aacba5879a0df7"}],"cascadeId":"` + errRealCascadeID + `","items":[{"text":"must survive error"}]}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(errReq)); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()
	draftsMu.Lock()
	errDraft := cloneDraft(draftsStore["conv:"+errRealCascadeID])
	bogusErr := cloneDraft(draftsStore["conv:"+errStreamUUID])
	draftsMu.Unlock()
	if errDraft == nil || errDraft.Deleted || len(errDraft.Attachments) != 1 {
		t.Fatalf("errRealCascadeID draft must survive error with attachment intact, got %+v", errDraft)
	}
	if bogusErr != nil {
		t.Fatalf("ephemeral errStreamUUID must never get a tombstone, got %+v", bogusErr)
	}

	// 2. Success stream (queued message): unrelated error must NOT abort; data+end clears realCascadeID (and NOT streamUUID!)
	if err := client.WriteMessage(websocket.TextMessage, []byte(jsonReq)); err != nil {
		t.Fatal(err)
	}
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		realDraft := cloneDraft(draftsStore["conv:"+realCascadeID])
		bogusStream := cloneDraft(draftsStore["conv:"+streamUUID])
		draftsMu.Unlock()
		if bogusStream != nil {
			t.Fatalf("ephemeral streamId %s must NEVER receive a sent tombstone", streamUUID)
		}
		if realDraft != nil && realDraft.Deleted && realDraft.DeletedReason == "sent" && len(realDraft.Attachments) == 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("expected realCascadeID %s draft + image attachment to be tombstoned as sent", realCascadeID)
}

func TestConnectWebSocketExpandsGatewayAttachments(t *testing.T) {
	inbox := setupInbox(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	// Upload a real MP4 attachment to the local gateway inbox
	mp4Bytes := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, bytes.Repeat([]byte("V"), 2048)...)
	att := decodeAttachment(t, upload(t, "grok-video.mp4", mp4Bytes))
	if att.Kind != "video" || !strings.HasPrefix(att.Path, inbox) {
		t.Fatalf("unexpected uploaded video attachment: %+v", att)
	}

	const (
		cid        = "e3edfee6-49d6-496e-bf82-0e907f7bbbf1"
		streamOK   = "ws-att-ok-001"
		streamFail = "ws-att-bad-002"
	)

	var upstreamMu sync.Mutex
	var upstreamFrames []string
	upstreamSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			upstreamMu.Lock()
			upstreamFrames = append(upstreamFrames, string(msg))
			upstreamMu.Unlock()
			sid := extractJSONStringField(msg, "streamId")
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+sid+`","type":"data","payload":{}}`))
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+sid+`","type":"end","statusCode":200}`))
		}
	}))
	defer upstreamSrv.Close()
	u, _ := url.Parse(upstreamSrv.URL)
	upstreamPort, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2099,
		Port:         upstreamPort,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + cid,
		"writerId":    "writer-242",
		"baseRev":     0,
		"deviceId":    "desktop-1",
		"text":        "我上传视频了",
		"attachments": []map[string]any{{"attachmentId": att.ID, "sha256": att.SHA256, "kind": "video", "filename": att.Name, "mimeType": att.Mime, "sizeBytes": att.Size}},
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// 1. Missing attachment ID with explicit X-Mgy-Draft-Attach-Ids must fail cleanly without reaching upstream or clearing draft
	badFrame := `{"streamId":"` + streamFail + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["writer-242"],"X-Mgy-Draft-Attach-Ids":["deadbeef00001111"],"X-Mgy-Draft-Sent-Attachments":["deadbeef00001111"]},"payload":{"cascadeId":"` + cid + `","items":[{"text":"我上传视频了"}],"attachments":[{"id":"deadbeef00001111"}]}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(badFrame)); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, errReply, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("expected error frame for missing attachment, got err=%v", err)
	}
	if !strings.Contains(string(errReply), `"streamId":"`+streamFail+`"`) || !strings.Contains(string(errReply), `"invalid_argument"`) {
		t.Fatalf("unexpected error reply frame: %s", string(errReply))
	}
	upstreamMu.Lock()
	if len(upstreamFrames) != 0 {
		t.Fatalf("missing attachment frame must NOT be forwarded upstream, got %d frames", len(upstreamFrames))
	}
	upstreamMu.Unlock()

	// 2. Valid gateway attachment over Connect-WS must expand into media[].uri + host absolute path block + strip private headers
	okFrame := `{"streamId":"` + streamOK + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"headers":{"Content-Type":["application/json"],"Connect-Protocol-Version":["1"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["writer-242"],"X-Mgy-Draft-Attach-Ids":["` + att.ID + `"],"X-Mgy-Draft-Sent-Attachments":["` + att.ID + `"]},"payload":{"cascadeId":"` + cid + `","items":[{"text":"我上传视频了"}],"attachments":[{"id":"` + att.ID + `"}]}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(okFrame)); err != nil {
		t.Fatal(err)
	}
	_, _, err = client.ReadMessage() // data
	if err != nil {
		t.Fatalf("read data frame: %v", err)
	}
	_, _, err = client.ReadMessage() // end
	if err != nil {
		t.Fatalf("read end frame: %v", err)
	}

	upstreamMu.Lock()
	if len(upstreamFrames) != 1 {
		upstreamMu.Unlock()
		t.Fatalf("expected 1 upstream frame, got %d", len(upstreamFrames))
	}
	fwdRaw := upstreamFrames[0]
	upstreamMu.Unlock()

	var fwd struct {
		Headers map[string]interface{} `json:"headers"`
		Payload map[string]interface{} `json:"payload"`
	}
	if err := json.Unmarshal([]byte(fwdRaw), &fwd); err != nil {
		t.Fatalf("unmarshal forwarded ws frame: %v\nraw=%s", err, fwdRaw)
	}
	for k := range fwd.Headers {
		if strings.HasPrefix(strings.ToLower(k), "x-mgy-draft-") {
			t.Fatalf("private header %q leaked upstream: %+v", k, fwd.Headers)
		}
	}
	if _, stillHasAtt := fwd.Payload["attachments"]; stillHasAtt {
		t.Fatalf("payload.attachments must be consumed before reaching upstream: %+v", fwd.Payload)
	}
	mediaList, ok := fwd.Payload["media"].([]interface{})
	if !ok || len(mediaList) != 1 {
		t.Fatalf("expected 1 staged native media entry in upstream WS frame, got %+v", fwd.Payload["media"])
	}
	mediaObj, _ := mediaList[0].(map[string]interface{})
	mediaURI, _ := mediaObj["uri"].(string)
	if !strings.HasPrefix(mediaURI, "file://") || !strings.HasSuffix(mediaURI, "-grok-video.mp4") {
		t.Fatalf("unexpected staged media uri: %q", mediaURI)
	}
	if _, statErr := os.Stat(strings.TrimPrefix(mediaURI, "file://")); statErr != nil {
		t.Fatalf("staged media file does not exist on disk: %v", statErr)
	}
	items, _ := fwd.Payload["items"].([]interface{})
	if len(items) == 0 {
		t.Fatalf("expected items in upstream payload")
	}
	firstItem, _ := items[0].(map[string]interface{})
	txt, _ := firstItem["text"].(string)
	if !strings.Contains(txt, "我上传视频了") || !strings.Contains(txt, attachmentHeader) || !strings.Contains(txt, att.Path) {
		t.Fatalf("expected expanded attachment path block in items[0].text, got %q", txt)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		d := cloneDraft(draftsStore["conv:"+cid])
		draftsMu.Unlock()
		if d != nil && d.Deleted && d.DeletedReason == "sent" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("expected conv:%s draft to be tombstoned as sent after WS attachment delivery", cid)
}

func TestWSExplicitUploadCannotDisappearDuringRewrite(t *testing.T) {
	setupInbox(t)
	for _, payload := range []string{`null`, `"invalid"`, `{"attachments":[{"id":"bbbbaaaa00000000"}]}`} {
		raw := []byte(`{"streamId":"s","headers":{"X-Mgy-Draft-Attach-Ids":["aaaa0000aaaa0000"]},"payload":` + payload + `}`)
		if out, _, _, sid, _, _, err := rewriteWSFrameAttachments(raw); err == nil || len(out) != 0 || sid != "s" {
			t.Fatalf("expected scoped rejection for %s: %s %s %v", payload, sid, out, err)
		}
	}
}
