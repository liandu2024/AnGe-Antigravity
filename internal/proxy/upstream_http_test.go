package proxy

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

type staticDiscoverer struct {
	info *inspector.InstanceInfo
}

func (d *staticDiscoverer) Current() *inspector.InstanceInfo {
	if d.info == nil {
		return nil
	}
	cp := *d.info
	return &cp
}
func (d *staticDiscoverer) Scan() *inspector.InstanceInfo { return d.Current() }
func (d *staticDiscoverer) Start()                      {}
func (d *staticDiscoverer) Stop()                       {}
func (d *staticDiscoverer) OnUpdate(func(inspector.InstanceInfo)) {
}

func TestProxy_PlainHTTPUpstream_RPCIndexWebSocketAndVoiceProbe(t *testing.T) {
	const wantToken = "csrf-plain-http-242"

	wsUpgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-codeium-csrf-token"); got != wantToken {
			http.Error(w, "bad csrf", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"userStatus":{"email":"v242@example.com","name":"V242 User"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetStatus":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/voice/health":
			w.WriteHeader(http.StatusOK)
		case "/connect-websocket":
			c, err := wsUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			mt, msg, err := c.ReadMessage()
			if err == nil {
				_ = c.WriteMessage(mt, msg)
			}
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><script>window.__APP_CONFIG__={"csrfToken":"old"};</script></head><body>ok</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	_, portStr, err := net.SplitHostPort(upstream.Listener.Addr().String())
	if err != nil {
		t.Fatalf("split upstream addr: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	disc := &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       9042,
			Port:      port,
			Scheme:    "http",
			CSRFToken: wantToken,
			IsHealthy: true,
			Version:   "2.42.0",
		},
	}
	p := NewProxy(disc)
	defer p.Shutdown()

	if got := p.ActiveUpstreamScheme(); got != "http" {
		t.Fatalf("ActiveUpstreamScheme() = %q, want http", got)
	}
	if got := p.UpstreamBaseURL(port); got != "http://127.0.0.1:"+portStr {
		t.Fatalf("UpstreamBaseURL() = %q, want http://127.0.0.1:%s", got, portStr)
	}

	// 1. Direct upstream RPC helper (GetActiveUserStatus)
	email, name, err := p.GetActiveUserStatus()
	if err != nil {
		t.Fatalf("GetActiveUserStatus() error: %v", err)
	}
	if email != "v242@example.com" || name != "V242 User" {
		t.Fatalf("GetActiveUserStatus() = (%q, %q), want (v242@example.com, V242 User)", email, name)
	}

	// 2. Reverse proxy forwarding (handleRpcProxy)
	rpcRec := httptest.NewRecorder()
	rpcReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetStatus", strings.NewReader(`{}`))
	p.handleRpcProxy(rpcRec, rpcReq)
	if rpcRec.Code != http.StatusOK || !strings.Contains(rpcRec.Body.String(), `"ok":true`) {
		t.Fatalf("handleRpcProxy over HTTP upstream failed: code=%d body=%q", rpcRec.Code, rpcRec.Body.String())
	}

	// 3. Desktop index fetch over HTTP upstream
	ClearDesktopStaticCache()
	idxRec := httptest.NewRecorder()
	idxReq := httptest.NewRequest(http.MethodGet, "/", nil)
	p.HandleDesktopIndex(idxRec, idxReq)
	if idxRec.Code != http.StatusOK || !strings.Contains(idxRec.Body.String(), wantToken) {
		t.Fatalf("HandleDesktopIndex over HTTP upstream failed: code=%d body=%q", idxRec.Code, idxRec.Body.String())
	}

	// 4. WebSocket relay over plain ws:// upstream
	gwSrv := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gwSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/connect-websocket"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("HandleWebSocket dial failed: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte("ping-242")); err != nil {
		t.Fatalf("ws write failed: %v", err)
	}
	_, echoed, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ws read failed: %v", err)
	}
	if string(echoed) != "ping-242" {
		t.Fatalf("ws echo = %q, want ping-242", string(echoed))
	}

	// 5. Voice relay probe fallback to plain HTTP
	if res := defaultProbeVoiceRelay(p.shortClient, port, wantToken); res != voiceRelayEnabled {
		t.Fatalf("defaultProbeVoiceRelay() = %v, want voiceRelayEnabled", res)
	}
}
