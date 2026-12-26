package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"github.com/gorilla/websocket"
)

// All fields in the trajectory are stable across the account switch. There is
// deliberately no reactive usage stream or pending queue to wake the client.
func accountStreamFixture(t *testing.T, id string, metadata func() int) *Proxy {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"AGY_DATA_DIR", "MULTIGRAVITY_DATA_DIR", "COCKPIT_TOOLS_DATA_DIR"} {
		t.Setenv(key, dir)
	}
	cockpit.ResetQuotaEstimateCaches()
	t.Cleanup(cockpit.ResetQuotaEstimateCaches)
	tr := &mockComparableTransport{fn: func(req *http.Request) (*http.Response, error) {
		status := 200
		var body string
		switch {
		case strings.HasSuffix(req.URL.Path, "/GetCascadeTrajectory"):
			body = fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":%q,"summary":"stable","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"same message"}}]}}`, id)
		case strings.HasSuffix(req.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			n := metadata()
			body = fmt.Sprintf(`{"generatorMetadata":[{"chatModel":{"model":"gemini-4-carbon","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"8192","estimatedTokensUsed":"%d"}},"usage":{"inputTokens":%d,"outputTokens":10}}}]}`, n, n)
		default:
			status = 404
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	}}
	client := &http.Client{Transport: tr}
	p := &Proxy{shortClient: client, mediumClient: client, longClient: client, streamClient: client, activePort: 49501, activeScheme: "https", activeToken: "test"}
	t.Cleanup(func() { p.Shutdown(); ClearTrajectoryCache(id) })
	return p
}

type accountFrameObserver func(*TrajectoryDetails)

func (o accountFrameObserver) OnTrajectoryUpdate(d *TrajectoryDetails) { o(d) }

func TestAccountStreamRefreshAfterSwitch(t *testing.T) {
	for _, duringWrite := range []bool{false, true} {
		t.Run(fmt.Sprintf("duringWrite=%t", duringWrite), func(t *testing.T) {
			id := fmt.Sprintf("switch-stream-%t", duringWrite)
			var usage atomic.Int32
			usage.Store(100)
			p := accountStreamFixture(t, id, func() int { return int(usage.Load()) })
			p.ObserveLiveAccountEmail("a@example.invalid")
			change := func() {
				usage.Store(700)
				p.ObserveLiveAccountEmail("b@example.invalid")
			}
			if duringWrite {
				p.SetNotificationSink(accountFrameObserver(func(details *TrajectoryDetails) {
					if details.ContextMeter != nil && details.ContextMeter.InputTokens == 100 {
						change()
					}
				}))
			}
			gw := httptest.NewServer(http.HandlerFunc(p.HandleCascadeStream))
			t.Cleanup(gw.Close)
			connect := func(rev uint64) *websocket.Conn {
				u := "ws" + strings.TrimPrefix(gw.URL, "http") + "?cascadeId=" + id + "&format=messages&delta=1&sinceRev=" + strconv.FormatUint(rev, 10)
				c, _, err := websocket.DefaultDialer.Dial(u, nil)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = c.Close() })
				return c
			}
			read := func(c *websocket.Conn, want int64) uint64 {
				t.Helper()
				_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
				var got StreamUpdatePayload
				if err := c.ReadJSON(&got); err != nil {
					t.Fatal(err)
				}
				if got.Type != "init" || got.Rev == 0 || got.Delta || got.ContextMeter == nil || got.ContextMeter.InputTokens != want || len(got.Messages) != 1 {
					t.Fatalf("wanted full init with %d input tokens, got %q rev=%d delta=%t meter=%+v messages=%d", want, got.Type, got.Rev, got.Delta, got.ContextMeter, len(got.Messages))
				}
				return got.Rev
			}
			conn := connect(0)
			if !duringWrite {
				read(conn, 100)
				change()
				p.notifyStreamTouch(id)
			}
			bRev := read(conn, 700)
			_ = conn.Close()
			// Identical B/C content must not authorize reusing B's delta baseline.
			p.ObserveLiveAccountEmail("c@example.invalid")
			read(connect(bRev), 700)
		})
	}
}

func TestAccountChangeRejectsMixedHTTPResponses(t *testing.T) {
	for _, fields := range []string{"meta", "all"} {
		t.Run(fields, func(t *testing.T) {
			id := "account-http-" + fields
			var calls atomic.Int32
			p := accountStreamFixture(t, id, func() int {
				if calls.Add(1) == 1 {
					cockpit.BumpAccountEpoch()
					return 100
				}
				return 700
			})
			request := func(etag string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+id+"&fields="+fields, nil)
				req.Header.Set("If-None-Match", etag)
				rec := httptest.NewRecorder()
				p.handleCascadeMessages(rec, req)
				return rec
			}
			stale := request("*")
			if stale.Code != 409 || stale.Header().Get("ETag") != "" || stale.Header().Get("Cache-Control") != "no-store" || strings.Contains(stale.Body.String(), "same message") {
				t.Fatalf("stale response: %d %s", stale.Code, stale.Body.String())
			}
			fresh := request("")
			var body CascadeMessagesMetaResponse
			if err := json.Unmarshal(fresh.Body.Bytes(), &body); err != nil || fresh.Code != 200 || body.ContextMeter == nil || body.ContextMeter.InputTokens != 700 {
				t.Fatalf("fresh response: %d %s", fresh.Code, fresh.Body.String())
			}
			if got := request(fresh.Header().Get("ETag")); got.Code != 304 {
				t.Fatalf("unchanged status=%d", got.Code)
			}
		})
	}
}
