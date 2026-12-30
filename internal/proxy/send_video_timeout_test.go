package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestSendUserCascadeMessage_SurvivesClientDisconnectDuringSlowVideoProcessing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	inbox := setupInbox(t)
	videoAtt := decodeAttachment(t, upload(t, "ScreenRecording_9mb.mp4", bytes.Repeat([]byte("M"), 4096)))

	upstreamStarted := make(chan struct{}, 1)
	upstreamFinished := make(chan struct{}, 1)
	var upstreamCalls atomic.Int32
	var upstreamCtxErr atomic.Value
	var seenMediaURI atomic.Value
	var seenMediaMime atomic.Value

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			upstreamCalls.Add(1)
			raw, _ := io.ReadAll(r.Body)
			var payload map[string]any
			if json.Unmarshal(raw, &payload) == nil {
				if media, ok := payload["media"].([]any); ok && len(media) > 0 {
					if first, ok := media[0].(map[string]any); ok {
						if u, ok := first["uri"].(string); ok {
							seenMediaURI.Store(u)
						}
						if m, ok := first["mimeType"].(string); ok {
							seenMediaMime.Store(m)
						}
					}
				}
			}
			select {
			case upstreamStarted <- struct{}{}:
			default:
			}
			// Simulate language_server synchronously processing/uploading a 9MB MP4 video.
			select {
			case <-time.After(140 * time.Millisecond):
			case <-r.Context().Done():
				upstreamCtxErr.Store(r.Context().Err().Error())
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			select {
			case upstreamFinished <- struct{}{}:
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	const cid = "cascade-video-disconnect"
	touch, cleanup := p.registerStreamTouchListener(cid)
	defer cleanup()

	reqBody, _ := json.Marshal(map[string]any{
		"cascadeId":   cid,
		"items":       []any{map[string]any{"text": "帮我看看这段录屏"}},
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
	})
	reqCtx, cancelClient := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(reqBody)).WithContext(reqCtx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Message-Id", "video-cid-disconnect-1")

	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
	}()

	select {
	case <-upstreamStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream never received SendUserCascadeMessage")
	}

	// Simulate an older client hitting a 15s timeout and canceling the HTTP request while
	// language_server is still processing the video.
	cancelClient()

	// A concurrent retry carrying the same X-Client-Message-Id while Request 1 is still in flight
	// must be deduplicated cleanly instead of duplicating the message to language_server.
	retryReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(reqBody))
	retryReq.Header.Set("Content-Type", "application/json")
	retryReq.Header.Set("X-Client-Message-Id", "video-cid-disconnect-1")
	retryRec := httptest.NewRecorder()
	p.ServeHTTP(retryRec, retryReq)
	if retryRec.Code != http.StatusOK || retryRec.Body.String() != "{}" {
		t.Fatalf("in-flight retry expected 200 {}, got %d %q", retryRec.Code, retryRec.Body.String())
	}

	select {
	case <-upstreamFinished:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream SendUserCascadeMessage was aborted prematurely on client disconnect")
	}
	<-doneCh

	if errVal := upstreamCtxErr.Load(); errVal != nil {
		t.Fatalf("upstream context should remain alive after client disconnect, got %v", errVal)
	}
	if calls := upstreamCalls.Load(); calls != 1 {
		t.Fatalf("expected exactly 1 upstream SendUserCascadeMessage call, got %d", calls)
	}
	if gotMime, _ := seenMediaMime.Load().(string); gotMime != "video/mp4" {
		t.Fatalf("expected staged media mimeType video/mp4, got %q", gotMime)
	}
	if gotURI, _ := seenMediaURI.Load().(string); !strings.HasPrefix(gotURI, "file://"+filepath.Join(inbox, ".tmp", "media-")) {
		t.Fatalf("expected staged media uri under .tmp/media-, got %q", gotURI)
	}

	select {
	case <-touch:
	default:
		t.Fatal("expected stream touch notification even when upstream finished after client disconnected")
	}
}

func TestSendUserCascadeMessage_UpstreamErrorReleasesClientMessageDedup(t *testing.T) {
	// Aligned with R4 F07: definite pre-execution 400 releases dedup (not_forwarded) allowing same-ID
	// retry, whereas ambiguous 503 preserves SendLedgerStateUnknown to prevent duplicate upstream writes.
	t.Setenv("HOME", t.TempDir())
	var calls atomic.Int32
	var nextStatus atomic.Int32
	nextStatus.Store(http.StatusBadRequest)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			calls.Add(1)
			if st := int(nextStatus.Swap(http.StatusOK)); st != http.StatusOK {
				http.Error(w, "upstream error", st)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	payload := `{"cascadeId":"cas-dedup-release","items":[{"text":"retry after definite 400"}]}`
	const cmid400 = "retry-after-400-cid"

	// 1. Definite 400 marks not_forwarded -> same X-Client-Message-Id safely retries and succeeds.
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", cmid400)
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusBadRequest || rec1.Header().Get(HeaderMgySendStatus) != SendStatusNotForwarded {
		t.Fatalf("first attempt expected 400 not_forwarded, got %d %q", rec1.Code, rec1.Header().Get(HeaderMgySendStatus))
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Client-Message-Id", cmid400)
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || calls.Load() != 2 {
		t.Fatalf("retry after definite 400 expected 200 and calls=2, got %d calls=%d", rec2.Code, calls.Load())
	}

	// 2. Subsequent repeat after success is deduplicated cleanly.
	req3 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Client-Message-Id", cmid400)
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || calls.Load() != 2 {
		t.Fatalf("post-success repeat expected 200 and calls=2, got %d calls=%d", rec3.Code, calls.Load())
	}

	// 3. Ambiguous 503 preserves SendLedgerStateUnknown and blocks same-ID replay.
	const cmid503 = "ambiguous-503-cid"
	nextStatus.Store(http.StatusServiceUnavailable)
	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Message-Id", cmid503)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get(HeaderMgySendStatus) != SendStatusUnknown {
			t.Fatalf("503 attempt %d expected 503 unknown, got %d %q", i, rec.Code, rec.Header().Get(HeaderMgySendStatus))
		}
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("expected ambiguous 503 to execute upstream once (total calls=3), got %d", got)
	}
}

func TestSendUserCascadeMessage_PreUpstreamErrorReleasesDedupAndCleansStagedDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	inbox := setupInbox(t)
	videoAtt := decodeAttachment(t, upload(t, "clip.mp4", []byte("fake-mp4-bytes")))

	var calls atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			calls.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	// 1. Attachment resolves and stages, then corrupt inline image fails validation before upstream.
	badBody, _ := json.Marshal(map[string]any{
		"cascadeId":   "cas-pre-err",
		"items":       []any{map[string]any{"text": "check clip"}},
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
		"media":       []any{map[string]any{"mimeType": "image/png", "inlineData": "not-valid-base64!!!"}},
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(badBody))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", "pre-err-cid")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid image, got %d (%s)", rec1.Code, rec1.Body.String())
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid request must not reach upstream, got %d calls", calls.Load())
	}
	// Staged .tmp/media-* dir must be cleaned up immediately while canonical file remains intact.
	if entries, err := os.ReadDir(filepath.Join(inbox, ".tmp")); err == nil && len(entries) != 0 {
		t.Fatalf("expected staged .tmp entries cleaned up on pre-upstream rejection, found %d", len(entries))
	}
	if _, err := os.Stat(videoAtt.Path); err != nil {
		t.Fatalf("canonical inbox attachment must remain intact: %v", err)
	}

	// 2. Corrected retry with the same X-Client-Message-Id must succeed (dedup was released).
	goodBody, _ := json.Marshal(map[string]any{
		"cascadeId":   "cas-pre-err",
		"items":       []any{map[string]any{"text": "check clip"}},
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(goodBody))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Client-Message-Id", "pre-err-cid")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("corrected retry expected 200, got %d (%s)", rec2.Code, rec2.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatalf("expected corrected retry to reach upstream once, got %d", calls.Load())
	}
}

func TestSendUserCascadeMessage_HashDedupNormalizesStagedMediaURI(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	inbox := setupInbox(t)
	videoAtt := decodeAttachment(t, upload(t, "demo.mp4", []byte("mp4-payload-bytes")))

	var calls atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			calls.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	body, _ := json.Marshal(map[string]any{
		"cascadeId":   "cas-hash-video",
		"items":       []any{map[string]any{"text": "看这个视频"}},
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
	})

	// Request 1 without X-Client-Message-Id -> forwarded upstream.
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(body))
	req1.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first send expected 200, got %d", rec1.Code)
	}
	entriesAfter1, _ := os.ReadDir(filepath.Join(inbox, ".tmp"))
	if len(entriesAfter1) != 1 {
		t.Fatalf("expected 1 staged dir after first send, got %d", len(entriesAfter1))
	}

	// Immediate duplicate without X-Client-Message-Id -> must match hash dedup despite new random media-<rand> dir,
	// and must clean up the unused second staging dir.
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Body.String() != "{}" {
		t.Fatalf("duplicate send expected 200 {}, got %d %q", rec2.Code, rec2.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatalf("expected duplicate attachment message deduplicated (calls=1), got %d", calls.Load())
	}
	entriesAfter2, _ := os.ReadDir(filepath.Join(inbox, ".tmp"))
	if len(entriesAfter2) != 1 {
		t.Fatalf("expected duplicate request's unused staging dir cleaned up (count=1), got %d", len(entriesAfter2))
	}
}

func TestSendUserCascadeMessage_RespectsUpstreamTimeoutCeiling(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origTimeout := sendUserCascadeUpstreamTimeout
	sendUserCascadeUpstreamTimeout = 80 * time.Millisecond
	defer func() { sendUserCascadeUpstreamTimeout = origTimeout }()

	var calls atomic.Int32
	releaseBlocked := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			if calls.Add(1) == 1 {
				select {
				case <-r.Context().Done():
				case <-releaseBlocked:
				}
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()
	defer close(releaseBlocked)

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	const cid = "cas-upstream-timeout"
	touch, cleanup := p.registerStreamTouchListener(cid)
	defer cleanup()

	payload := `{"cascadeId":"` + cid + `","items":[{"text":"slow upstream"}]}`
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", "timeout-cid-1")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusBadGateway {
		t.Fatalf("upstream timeout expected 502, got %d (%s)", rec1.Code, rec1.Body.String())
	}
	if gotErr := rec1.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamProxyError {
		t.Fatalf("expected X-Mgy-Error=%q, got %q", ErrCodeUpstreamProxyError, gotErr)
	}
	if gotStatus := rec1.Header().Get(HeaderMgySendStatus); gotStatus != SendStatusUnknown {
		t.Fatalf("expected X-Mgy-Send-Status=%q, got %q", SendStatusUnknown, gotStatus)
	}
	select {
	case <-touch:
		t.Fatal("timed out upstream send must not wake stream")
	default:
	}

	// Per Y01 (FIX_PLAN.md:70-72), request 1 already reached upstream before timing out, so its
	// delivery outcome is unknown: retrying with the SAME clientMsgID must be intercepted by the
	// bounded unknown ledger rather than re-dispatching a duplicate execution.
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Client-Message-Id", "timeout-cid-1")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadGateway {
		t.Fatalf("retry of unknown timed-out message expected 502, got %d (%s)", rec2.Code, rec2.Body.String())
	}
	if gotErr := rec2.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamProxyError {
		t.Fatalf("retry expected X-Mgy-Error=%q, got %q", ErrCodeUpstreamProxyError, gotErr)
	}
	if gotStatus := rec2.Header().Get(HeaderMgySendStatus); gotStatus != SendStatusUnknown {
		t.Fatalf("retry expected X-Mgy-Send-Status=%q, got %q", SendStatusUnknown, gotStatus)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected unknown ledger to block duplicate upstream dispatch (calls=1), got %d", calls.Load())
	}

	// A fresh message carrying a new clientMsgID must still proceed normally once upstream recovers.
	req3 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-Client-Message-Id", "timeout-cid-2")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("fresh message after upstream recovery expected 200, got %d (%s)", rec3.Code, rec3.Body.String())
	}
	if calls.Load() != 2 {
		t.Fatalf("expected fresh clientMsgID to reach upstream (calls=2), got %d", calls.Load())
	}
}

func TestBtwStartAndReply_SlowVideoAttachmentUsesLongClient(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setupInbox(t)
	videoAtt := decodeAttachment(t, upload(t, "btw_clip.mp4", []byte("fake-mp4")))

	var mu sync.Mutex
	var sendCalls int
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_, _ = w.Write([]byte(`{"cascadeId":"side-slow-video-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			mu.Lock()
			sendCalls++
			mu.Unlock()
			// Simulate a video send that needs a longer processing window.
			time.Sleep(80 * time.Millisecond)
			_, _ = w.Write([]byte("{}"))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	// Check the selected client directly. A global 35ms limit also timed out
	// the unrelated StartCascade TLS handshake on busy race-test builders.
	var longSends atomic.Int32
	streamTransport := p.streamClient.Transport
	p.streamClient.Transport = &mockComparableTransport{fn: func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			longSends.Add(1)
		}
		return streamTransport.RoundTrip(r)
	}}
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	startBody, _ := json.Marshal(map[string]any{
		"parentCascadeId": "main-btw-video",
		"question":        "分析这段视频",
		"attachments":     []any{map[string]any{"id": videoAtt.ID}},
	})
	startRec := httptest.NewRecorder()
	p.ServeHTTP(startRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", bytes.NewReader(startBody)))
	if startRec.Code != http.StatusOK {
		t.Fatalf("/gateway/btw/start with slow video failed: %d %s", startRec.Code, startRec.Body.String())
	}

	replyBody, _ := json.Marshal(map[string]any{
		"cascadeId":   "side-slow-video-1",
		"message":     "再看这段视频",
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
	})
	replyRec := httptest.NewRecorder()
	p.ServeHTTP(replyRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", bytes.NewReader(replyBody)))
	if replyRec.Code != http.StatusOK {
		t.Fatalf("/gateway/btw/reply with slow video failed: %d %s", replyRec.Code, replyRec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if sendCalls != 2 || longSends.Load() != 2 {
		t.Fatalf("expected both video sends (start + reply) on the long client, got %d of %d", longSends.Load(), sendCalls)
	}
}
