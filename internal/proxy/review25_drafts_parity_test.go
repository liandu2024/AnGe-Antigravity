package proxy

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func TestReview25_WebSocketLargeImageFrameOver64KBAndNativeMediaInlineData(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	p.insp = &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       2501,
			Port:      44999,
			Scheme:    "http",
			CSRFToken: "tok-r25",
			IsHealthy: true,
		},
	}

	const cid = "be905e83-2222-4333-8444-555555555555"
	const scope = "conv:" + cid
	const promptText = "请修复这张 200KB 截图中的跨端草稿箱提交不删问题"

	imgBytes := make([]byte, 160*1024)
	for i := range imgBytes {
		imgBytes[i] = byte((i*31 + 7) & 0xff)
	}
	sum := sha256.Sum256(imgBytes)
	imgSha := hex.EncodeToString(sum[:])
	attID := imgSha[:16]
	inlineB64 := base64.StdEncoding.EncodeToString(imgBytes) // ~218 KB > 64 KB scan cap

	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamLn := newN05PipeListener("127.0.0.1:44999")
	upstreamSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := wsUp.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				mt, data, err := conn.ReadMessage()
				if err != nil {
					return
				}
				var frame struct {
					StreamID string `json:"streamId"`
				}
				_ = json.Unmarshal(data, &frame)
				resp, _ := json.Marshal(map[string]any{
					"streamId": frame.StreamID,
					"type":     "end",
				})
				_ = conn.WriteMessage(mt, resp)
			}
		}),
	}
	go func() { _ = upstreamSrv.Serve(upstreamLn) }()
	t.Cleanup(func() {
		_ = upstreamSrv.Close()
		_ = upstreamLn.Close()
	})

	gatewayLn := newN05PipeListener("127.0.0.1:58900")
	gatewaySrv := &http.Server{Handler: http.HandlerFunc(p.HandleWebSocket)}
	go func() { _ = gatewaySrv.Serve(gatewayLn) }()
	t.Cleanup(func() {
		_ = gatewaySrv.Close()
		_ = gatewayLn.Close()
	})

	prevDial := wsUpstreamNetDialContext
	wsUpstreamNetDialContext = upstreamLn.DialContext
	t.Cleanup(func() { wsUpstreamNetDialContext = prevDial })

	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey": scope,
		"baseRev":  0,
		"deviceId": "desk-r25",
		"writerId": "writer-r25",
		"text":     promptText,
		"attachments": []map[string]any{
			{
				"attachmentId": attID,
				"sha256":       imgSha,
				"filename":     "screenshot.png",
				"kind":         "image",
				"mimeType":     "image/png",
			},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed draft failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home",
		"baseRev":  0,
		"deviceId": "desk-r25",
		"writerId": "writer-r25",
		"text":     "unrelated home draft must survive",
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed home draft failed: %d %s", rec.Code, rec.Body.String())
	}

	clientDialer := websocket.Dialer{
		NetDialContext:    gatewayLn.DialContext,
		EnableCompression: false,
	}
	wsScheme := "w" + "s://"
	client, _, err := clientDialer.Dial(wsScheme+"127.0.0.1:58900/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// Construct >218KB JSON start frame where media[].inlineData precedes items[].text so items[].text is past 64KB!
	largeStartFrame := `{"streamId":"stream-r25-large","type":"start","method":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"X-Mgy-Draft-Base-Rev":"1","X-Mgy-Draft-Origin-Writer":"writer-r25"},"payload":{"cascadeId":"` + cid + `","media":[{"mimeType":"image/png","inlineData":"` + inlineB64 + `"}],"items":[{"text":` + strconv.Quote(promptText) + `}]}}`
	if len(largeStartFrame) <= 200*1024 {
		t.Fatalf("expected frame > 200KB, got %d", len(largeStartFrame))
	}
	if err := client.WriteMessage(websocket.TextMessage, []byte(largeStartFrame)); err != nil {
		t.Fatalf("write large ws frame: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := client.ReadMessage(); err != nil {
		t.Fatalf("read ws end frame: %v", err)
	}

	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		d := cloneDraft(draftsStore[scope])
		home := cloneDraft(draftsStore["new:home"])
		draftsMu.Unlock()
		if d != nil && d.Deleted && d.DeletedReason == "sent" {
			if home == nil || home.Deleted {
				t.Fatalf("F04 violation: unrelated new:home was deleted: %+v", home)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	draftsMu.Lock()
	got := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	t.Fatalf("expected >64KB native media[].inlineData WS send to tombstone draft, got %+v", got)
}

func TestReview25_SentPayloadMatchesDraftNativeMediaRejectsMismatchAndMissingProof(t *testing.T) {
	p := r4TestEnv(t)
	const cid = "r25-media-proof"
	const scope = "conv:" + cid
	const text = "image attachment verification"

	imgA := []byte("exact-png-bytes-A")
	sumA := sha256.Sum256(imgA)
	shaA := hex.EncodeToString(sumA[:])
	attIDA := shaA[:16]
	b64A := base64.StdEncoding.EncodeToString(imgA)

	imgB := []byte("different-png-bytes-B")
	b64B := base64.StdEncoding.EncodeToString(imgB)

	if rec := r4PutDraft(t, p, scope, "W-r25", 0, 1, text, map[string]any{
		"attachments": []map[string]any{
			{
				"attachmentId": attIDA,
				"sha256":       shaA,
				"filename":     "a.png",
				"kind":         "image",
				"mimeType":     "image/png",
			},
		},
	}); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}

	matchingMediaWire := `{"cascadeId":"` + cid + `","items":[{"text":"` + text + `"}],"media":[{"mimeType":"image/png","inlineData":"` + b64A + `"}]}`
	wrongMediaWire := `{"cascadeId":"` + cid + `","items":[{"text":"` + text + `"}],"media":[{"mimeType":"image/png","inlineData":"` + b64B + `"}]}`
	extraMediaWire := `{"cascadeId":"` + cid + `","items":[{"text":"` + text + `"}],"media":[{"mimeType":"image/png","inlineData":"` + b64A + `"},{"mimeType":"image/png","inlineData":"` + b64B + `"}]}`
	noMediaWire := `{"cascadeId":"` + cid + `","items":[{"text":"` + text + `"}]}`

	for _, tc := range []struct {
		name    string
		node    string
		writer  string
		rev     uint64
		payload string
	}{
		{"wrong-node", "node-X", "W-r25", 1, matchingMediaWire},
		{"missing-writer", "", "", 1, matchingMediaWire},
		{"missing-rev", "", "W-r25", 0, matchingMediaWire},
		{"different-image-bytes", "", "W-r25", 1, wrongMediaWire},
		{"extra-image-in-media", "", "W-r25", 1, extraMediaWire},
		{"missing-media-when-draft-has-image", "", "W-r25", 1, noMediaWire},
	} {
		snap := p.CapturePreSendDraftSnapshotForNode(tc.node, cid, "", false, tc.rev, tc.rev > 0, tc.writer)
		p.MarkDraftSentFromWS(snap, []byte(tc.payload))
		if d := reloadDraftOnNode(t, p, scope, ""); d.Deleted || d.Rev != 1 || len(d.Attachments) != 1 {
			t.Fatalf("case %s should NOT clear draft, got %+v", tc.name, d)
		}
	}

	// Exact proof + exact media[].inlineData SHA-256 set match MUST clear draft
	snap := p.CapturePreSendDraftSnapshot(cid, "", false, 1, true, "W-r25")
	p.MarkDraftSentFromWS(snap, []byte(matchingMediaWire))
	if d := reloadDraftOnNode(t, p, scope, ""); !d.Deleted || d.Rev != 2 || d.DeletedReason != "sent" {
		t.Fatalf("exact media[].inlineData proof did not clear draft: %+v", d)
	}
}

func TestReview25_WSReal242ArrayHeadersAndResizedCanvasImageWithThumbnail(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	p.insp = &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       2502,
			Port:      44998,
			Scheme:    "http",
			CSRFToken: "tok-r25-242",
			IsHealthy: true,
		},
	}

	const cid = "24200003-2222-4333-8444-555555555555"
	const scope = "conv:" + cid
	const promptText = "实盘 2.42 map[string][]string 头 + canvas 重编码大图 + thumbnail 端到端墓碑校验"

	origImg1 := []byte("original-iphone-1206x2622-png-bytes-1")
	origImg2 := []byte("original-iphone-1206x2622-png-bytes-2")
	sum1 := sha256.Sum256(origImg1)
	sum2 := sha256.Sum256(origImg2)
	sha1 := hex.EncodeToString(sum1[:])
	sha2 := hex.EncodeToString(sum2[:])
	attID1 := sha1[:16]
	attID2 := sha2[:16]

	// Canvas resized >200KB combined inlineData + 30KB thumbnail each (completely different SHA-256 from origImg1/origImg2!)
	resizedBytes1 := make([]byte, 88*1024)
	thumbBytes1 := make([]byte, 24*1024)
	resizedBytes2 := make([]byte, 88*1024)
	thumbBytes2 := make([]byte, 24*1024)
	for i := range resizedBytes1 {
		resizedBytes1[i] = byte((i*17 + 3) & 0xff)
		resizedBytes2[i] = byte((i*29 + 11) & 0xff)
	}
	for i := range thumbBytes1 {
		thumbBytes1[i] = byte((i*13 + 5) & 0xff)
		thumbBytes2[i] = byte((i*19 + 9) & 0xff)
	}
	resizedB64A := base64.StdEncoding.EncodeToString(resizedBytes1)
	thumbB64A := base64.StdEncoding.EncodeToString(thumbBytes1)
	resizedB64B := base64.StdEncoding.EncodeToString(resizedBytes2)
	thumbB64B := base64.StdEncoding.EncodeToString(thumbBytes2)

	// Mock upstream language_server strictly enforcing real Antigravity 2.42 WSFrame{Headers map[string][]string}
	// and verifying zero X-Mgy-Draft-* private headers leak upstream.
	type upstreamWSFrame242 struct {
		StreamID  string              `json:"streamId"`
		Type      string              `json:"type"`
		Procedure string              `json:"procedure"`
		Headers   map[string][]string `json:"headers"`
		Payload   json.RawMessage     `json:"payload"`
	}
	var (
		upstreamMu   sync.Mutex
		upstreamErrs []string
	)
	recordUpstreamErr := func(msg string) {
		upstreamMu.Lock()
		upstreamErrs = append(upstreamErrs, msg)
		upstreamMu.Unlock()
	}

	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamLn := newN05PipeListener("127.0.0.1:44998")
	upstreamSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := wsUp.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				mt, data, err := conn.ReadMessage()
				if err != nil {
					return
				}
				var frame upstreamWSFrame242
				if uErr := json.Unmarshal(data, &frame); uErr != nil {
					recordUpstreamErr("upstream WSFrame unmarshal failed: " + uErr.Error())
					return
				}
				for k := range frame.Headers {
					if strings.HasPrefix(strings.ToLower(k), "x-mgy-draft-") {
						recordUpstreamErr("private header leaked to upstream language_server: " + k)
					}
				}
				if len(frame.Headers["Content-Type"]) == 0 || frame.Headers["Content-Type"][0] != "application/json" {
					recordUpstreamErr("Content-Type header missing or corrupted upstream")
				}
				resp, _ := json.Marshal(map[string]any{
					"streamId": frame.StreamID,
					"type":     "end",
				})
				_ = conn.WriteMessage(mt, resp)
			}
		}),
	}
	go func() { _ = upstreamSrv.Serve(upstreamLn) }()
	t.Cleanup(func() {
		_ = upstreamSrv.Close()
		_ = upstreamLn.Close()
	})

	gatewayLn := newN05PipeListener("127.0.0.1:58901")
	gatewaySrv := &http.Server{Handler: http.HandlerFunc(p.HandleWebSocket)}
	go func() { _ = gatewaySrv.Serve(gatewayLn) }()
	t.Cleanup(func() {
		_ = gatewaySrv.Close()
		_ = gatewayLn.Close()
	})

	prevDial := wsUpstreamNetDialContext
	wsUpstreamNetDialContext = upstreamLn.DialContext
	t.Cleanup(func() { wsUpstreamNetDialContext = prevDial })

	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey": scope,
		"baseRev":  0,
		"deviceId": "iphone-r25",
		"writerId": "writer-242",
		"text":     promptText,
		"attachments": []map[string]any{
			{"attachmentId": attID1, "sha256": sha1, "filename": "IMG_4297.png", "kind": "image", "mimeType": "image/png"},
			{"attachmentId": attID2, "sha256": sha2, "filename": "IMG_4298.png", "kind": "image", "mimeType": "image/png"},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed draft failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home",
		"baseRev":  0,
		"deviceId": "iphone-r25",
		"writerId": "writer-242",
		"text":     "unrelated home draft must survive",
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed home draft failed: %d %s", rec.Code, rec.Body.String())
	}

	clientDialer := websocket.Dialer{
		NetDialContext:    gatewayLn.DialContext,
		EnableCompression: false,
	}
	wsScheme := "w" + "s://"
	client, _, err := clientDialer.Dial(wsScheme+"127.0.0.1:58901/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	sendAndWaitEnd := func(frameJSON string) {
		t.Helper()
		if err := client.WriteMessage(websocket.TextMessage, []byte(frameJSON)); err != nil {
			t.Fatalf("write ws frame: %v", err)
		}
		_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, _, err := client.ReadMessage(); err != nil {
			t.Fatalf("read ws end frame: %v", err)
		}
		time.Sleep(40 * time.Millisecond)
	}

	// Negative Case 1: Sent-Attachments header missing attID2 (partial attachment ID mismatch) MUST NOT delete draft!
	mismatchIDsFrame := `{"streamId":"s-242-bad-ids","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["writer-242"],"X-Mgy-Draft-Sent-Attachments":["` + attID1 + `"]},"payload":{"cascadeId":"` + cid + `","clientMessageId":"11111111-2222-4333-8444-555555555555","media":[{"mimeType":"image/png","inlineData":"` + resizedB64A + `","thumbnail":"` + thumbB64A + `"},{"mimeType":"image/png","inlineData":"` + resizedB64B + `","thumbnail":"` + thumbB64B + `"}],"items":[{"text":` + strconv.Quote(promptText) + `}]}}`
	sendAndWaitEnd(mismatchIDsFrame)
	draftsMu.Lock()
	dAfterBadIDs := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if dAfterBadIDs == nil || dAfterBadIDs.Deleted || dAfterBadIDs.Rev != 1 {
		t.Fatalf("partial attachment ID set must NOT delete 2-image draft, got %+v", dAfterBadIDs)
	}

	// Negative Case 2: Sent-Attachments claims both IDs, but payload carries 0 media/attachments (empty-media spoof) MUST NOT delete draft!
	noMediaFrame := `{"streamId":"s-242-no-media","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["writer-242"],"X-Mgy-Draft-Sent-Attachments":["` + attID1 + `,` + attID2 + `"]},"payload":{"cascadeId":"` + cid + `","clientMessageId":"22222222-2222-4333-8444-555555555555","items":[{"text":` + strconv.Quote(promptText) + `}]}}`
	sendAndWaitEnd(noMediaFrame)
	draftsMu.Lock()
	dAfterNoMedia := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	if dAfterNoMedia == nil || dAfterNoMedia.Deleted || dAfterNoMedia.Rev != 1 {
		t.Fatalf("text-only payload without media must NOT delete 2-image draft, got %+v", dAfterNoMedia)
	}

	// Positive Case: Real Antigravity 2.42 >290KB frame with map[string][]string headers, 2 canvas-resized images + 2 thumbnails (>64KB before items[].text), and matching X-Mgy-Draft-Sent-Attachments
	real242Frame := `{"streamId":"s-242-ok","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"Connect-Protocol-Version":["1"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["writer-242"],"X-Mgy-Draft-Sent-Attachments":["` + attID2 + `,` + attID1 + `"]},"payload":{"cascadeId":"` + cid + `","clientMessageId":"33333333-2222-4333-8444-555555555555","media":[{"mimeType":"image/png","inlineData":"` + resizedB64A + `","thumbnail":"` + thumbB64A + `"},{"mimeType":"image/png","inlineData":"` + resizedB64B + `","thumbnail":"` + thumbB64B + `"}],"items":[{"text":` + strconv.Quote(promptText) + `}]}}`
	if len(real242Frame) <= 280*1024 {
		t.Fatalf("expected real 2.42 frame > 280KB, got %d", len(real242Frame))
	}
	sendAndWaitEnd(real242Frame)

	upstreamMu.Lock()
	uErrs := append([]string(nil), upstreamErrs...)
	upstreamMu.Unlock()
	if len(uErrs) > 0 {
		t.Fatalf("upstream language_server protocol violations: %v", uErrs)
	}

	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		d := cloneDraft(draftsStore[scope])
		home := cloneDraft(draftsStore["new:home"])
		draftsMu.Unlock()
		if d != nil && d.Deleted && d.DeletedReason == "sent" && d.Rev == 2 {
			if home == nil || home.Deleted {
				t.Fatalf("F04 violation: unrelated new:home was deleted: %+v", home)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	draftsMu.Lock()
	got := cloneDraft(draftsStore[scope])
	draftsMu.Unlock()
	t.Fatalf("expected real 2.42 WS send with array headers + canvas-resized media + thumbnail to tombstone draft, got %+v", got)
}
