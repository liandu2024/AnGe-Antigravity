package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func TestDraftsRootCause_WSSentWithNativeMediaClearsTextOnlyDraft(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	p.insp = &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       2601,
			Port:      44991,
			Scheme:    "http",
			CSRFToken: "tok-rc1",
			IsHealthy: true,
		},
	}

	const projectScope = "new:project:e38839d6-e914-4bea-bb25-1257a5dc644a"
	const cid = "27925854-9443-439b-a7cd-1c044a9400b9"
	const promptText = "图1 增加 图2 这个 运行时长 显示"
	const writerID = "w-my6lp3wb-1-11153kin-ed54390c"

	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamLn := newN05PipeListener("127.0.0.1:44991")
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

	gatewayLn := newN05PipeListener("127.0.0.1:58911")
	gatewaySrv := &http.Server{Handler: http.HandlerFunc(p.HandleWebSocket)}
	go func() { _ = gatewaySrv.Serve(gatewayLn) }()
	t.Cleanup(func() {
		_ = gatewaySrv.Close()
		_ = gatewayLn.Close()
	})

	prevDial := wsUpstreamNetDialContext
	wsUpstreamNetDialContext = upstreamLn.DialContext
	t.Cleanup(func() { wsUpstreamNetDialContext = prevDial })

	// Seed a text-only new:project draft (atts=0), matching the real 10:37:28 failure state
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey":  projectScope,
		"baseRev":   0,
		"clientSeq": 147,
		"deviceId":  "desk-rc1",
		"writerId":  writerID,
		"text":      promptText,
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed draft failed: %d %s", rec.Code, rec.Body.String())
	}

	// Unrelated project draft must remain completely untouched
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey": "new:home",
		"baseRev":  0,
		"deviceId": "desk-rc1",
		"writerId": writerID,
		"text":     "unrelated home draft",
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed home draft failed: %d %s", rec.Code, rec.Body.String())
	}

	jpeg1 := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xff, 0xd8, 0xff, 0xe0}, 8192))
	jpeg2 := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xff, 0xd8, 0xff, 0xe1}, 8192))

	clientDialer := websocket.Dialer{NetDialContext: gatewayLn.DialContext, EnableCompression: false}
	wsScheme := "w" + "s://"
	client, _, err := clientDialer.Dial(wsScheme+"127.0.0.1:58911/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// Real 2.42 frame: 2 native JPEG media items + exact matching text + exact proof headers,
	// while the server draft had atts=0 (no unconsumed draft attachments at risk).
	frameJSON := `{"streamId":"s-rc1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Scope":["` + projectScope + `"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["` + writerID + `"]},"payload":{"cascadeId":"` + cid + `","clientMessageId":"bedec608-4f0a-4f9b-adf9-05b1317691d5","media":[{"mimeType":"image/jpeg","inlineData":"` + jpeg1 + `"},{"mimeType":"image/jpeg","inlineData":"` + jpeg2 + `"}],"items":[{"text":` + strconv.Quote(promptText) + `}]}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(frameJSON)); err != nil {
		t.Fatalf("write ws frame: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := client.ReadMessage(); err != nil {
		t.Fatalf("read ws end frame: %v", err)
	}

	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		d := cloneDraft(draftsStore[projectScope])
		home := cloneDraft(draftsStore["new:home"])
		draftsMu.Unlock()
		if d != nil && d.Deleted && d.DeletedReason == "sent" && d.Rev == 2 {
			if home == nil || home.Deleted {
				t.Fatalf("unrelated new:home was deleted: %+v", home)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	draftsMu.Lock()
	got := cloneDraft(draftsStore[projectScope])
	draftsMu.Unlock()
	t.Fatalf("expected text-only draft with extra native media[] to be tombstoned on WS send, got %+v", got)
}

func TestDraftsRootCause_WSSentSub800msTailEditAndInFlightOwnPut(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	p.insp = &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       2602,
			Port:      44992,
			Scheme:    "http",
			CSRFToken: "tok-rc2",
			IsHealthy: true,
		},
	}

	var (
		upstreamMu   sync.Mutex
		leakedHeader string
	)
	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamLn := newN05PipeListener("127.0.0.1:44992")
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
					StreamID string              `json:"streamId"`
					Headers  map[string][]string `json:"headers"`
				}
				_ = json.Unmarshal(data, &frame)
				for k := range frame.Headers {
					if strings.HasPrefix(strings.ToLower(k), "x-mgy-draft-") {
						upstreamMu.Lock()
						leakedHeader = k
						upstreamMu.Unlock()
					}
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

	gatewayLn := newN05PipeListener("127.0.0.1:58912")
	gatewaySrv := &http.Server{Handler: http.HandlerFunc(p.HandleWebSocket)}
	go func() { _ = gatewaySrv.Serve(gatewayLn) }()
	t.Cleanup(func() {
		_ = gatewaySrv.Close()
		_ = gatewayLn.Close()
	})

	prevDial := wsUpstreamNetDialContext
	wsUpstreamNetDialContext = upstreamLn.DialContext
	t.Cleanup(func() { wsUpstreamNetDialContext = prevDial })

	clientDialer := websocket.Dialer{NetDialContext: gatewayLn.DialContext, EnableCompression: false}
	wsScheme := "w" + "s://"
	client, _, err := clientDialer.Dial(wsScheme+"127.0.0.1:58912/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	sendAndWait := func(frameJSON string) {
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

	// Case A: <800ms tail edit where server has "图1 增加 图2" (rev=1), user typed extra tail chars and hit Enter
	// with X-Mgy-Draft-Synced-Text-Hash proving the sender's synced baseline hash.
	const cidA = "27925854-1111-439b-a7cd-1c044a9400a1"
	const scopeA = "conv:" + cidA
	const writerA = "w-tail-edit-a"
	const syncedTextA = "图1 增加 图2"
	const finalSentTextA = "图1 增加 图2 这个 运行时长 显示"
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey":  scopeA,
		"baseRev":   0,
		"clientSeq": 10,
		"deviceId":  "desk-rc2",
		"writerId":  writerA,
		"text":      syncedTextA,
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed A: %d %s", rec.Code, rec.Body.String())
	}

	// Negative guard: wrong Synced-Text-Hash MUST NOT clear draft A
	badHashFrame := `{"streamId":"s-rc2-bad-hash","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["` + writerA + `"],"X-Mgy-Draft-Synced-Text-Hash":["00000000000000000000000000000000"]},"payload":{"cascadeId":"` + cidA + `","items":[{"text":` + strconv.Quote(finalSentTextA) + `}]}}`
	sendAndWait(badHashFrame)
	if d := reloadDraftOnNode(t, p, scopeA, ""); d.Deleted || d.Rev != 1 {
		t.Fatalf("wrong Synced-Text-Hash must not clear draft A, got %+v", d)
	}

	// Positive: exact Synced-Text-Hash clears draft A even with unsynced <800ms tail edit
	goodHashFrame := `{"streamId":"s-rc2-good-hash","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["` + writerA + `"],"X-Mgy-Draft-Synced-Text-Hash":["` + hashDraftText(syncedTextA) + `"]},"payload":{"cascadeId":"` + cidA + `","items":[{"text":` + strconv.Quote(finalSentTextA) + `}]}}`
	sendAndWait(goodHashFrame)
	if d := reloadDraftOnNode(t, p, scopeA, ""); !d.Deleted || d.DeletedReason != "sent" || d.Rev != 2 {
		t.Fatalf("sub-800ms tail edit with exact Synced-Text-Hash must clear draft A, got %+v", d)
	}

	// Case B: Slow-relay in-flight own PUT (clientSeq=147 -> rev=2) landed right before Enter,
	// while client froze baseRev=1 and preSubmitMaxClientSeq=147.
	const cidB = "27925854-2222-439b-a7cd-1c044a9400b2"
	const scopeB = "conv:" + cidB
	const writerB = "w-inflight-put-b"
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey":  scopeB,
		"baseRev":   0,
		"clientSeq": 146,
		"deviceId":  "desk-rc2",
		"writerId":  writerB,
		"text":      "图1 增加 图2 这个 运行",
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed B rev1: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey":  scopeB,
		"baseRev":   1,
		"clientSeq": 147,
		"deviceId":  "desk-rc2",
		"writerId":  writerB,
		"text":      finalSentTextA,
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed B rev2: %d %s", rec.Code, rec.Body.String())
	}

	// Negative guard: if preSubmitSeq=146 (< server clientSeq=147), rev=2 is a post-Enter edit and MUST NOT be cleared!
	postEnterGuardFrame := `{"streamId":"s-rc2-post-edit","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["` + writerB + `"],"X-Mgy-Draft-Pre-Submit-Seq":["146"]},"payload":{"cascadeId":"` + cidB + `","items":[{"text":` + strconv.Quote(finalSentTextA) + `}]}}`
	sendAndWait(postEnterGuardFrame)
	if d := reloadDraftOnNode(t, p, scopeB, ""); d.Deleted || d.Rev != 2 {
		t.Fatalf("post-Enter own edit (clientSeq > preSubmitSeq) must NOT be cleared, got %+v", d)
	}

	// Positive: preSubmitSeq=147 (>= server clientSeq=147) with same writer and matching sent text MUST clear rev=2!
	inFlightPutFrame := `{"streamId":"s-rc2-inflight","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","headers":{"Content-Type":["application/json"],"X-Mgy-Draft-Base-Rev":["1"],"X-Mgy-Draft-Origin-Writer":["` + writerB + `"],"X-Mgy-Draft-Pre-Submit-Seq":["147"]},"payload":{"cascadeId":"` + cidB + `","items":[{"text":` + strconv.Quote(finalSentTextA) + `}]}}`
	sendAndWait(inFlightPutFrame)
	if d := reloadDraftOnNode(t, p, scopeB, ""); !d.Deleted || d.DeletedReason != "sent" || d.Rev != 3 {
		t.Fatalf("pre-Enter in-flight own PUT (clientSeq <= preSubmitSeq) must be cleared, got %+v", d)
	}

	upstreamMu.Lock()
	leaked := leakedHeader
	upstreamMu.Unlock()
	if leaked != "" {
		t.Fatalf("private draft header leaked upstream: %s", leaked)
	}
}

func TestDraftsRootCause_HTTPSentSupportsSentAttachmentsAndSyncedHashAndStripsHeaders(t *testing.T) {
	p := r4TestEnv(t)
	const cid = "27925854-3333-439b-a7cd-1c044a9400c3"
	const scope = "conv:" + cid
	const writer = "w-http-rc"
	const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"

	origBytes := []byte("original-png-file-bytes")
	sum := sha256.Sum256(origBytes)
	origSha := hex.EncodeToString(sum[:])
	attID := origSha[:16]
	var jpgBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode test jpeg: %v", err)
	}
	resizedB64 := base64.StdEncoding.EncodeToString(jpgBuf.Bytes())

	if rec := r4PutDraft(t, p, scope, writer, 0, 1, "图1 修改", map[string]any{
		"attachments": []map[string]any{
			{"attachmentId": attID, "sha256": origSha, "filename": "shot.png", "kind": "image", "mimeType": "image/png"},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed HTTP draft failed: %d %s", rec.Code, rec.Body.String())
	}

	body := `{"cascadeId":"` + cid + `","items":[{"text":"图1 修改 补充尾字"}],"media":[{"mimeType":"image/jpeg","inlineData":"` + resizedB64 + `"}]}`
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderMgyDraftBaseRev, "1")
	req.Header.Set(HeaderMgyDraftOriginWriter, writer)
	req.Header.Set(HeaderMgyDraftSentAttachments, attID)
	req.Header.Set(HeaderMgyDraftSyncedTextHash, hashDraftText("图1 修改"))
	req.Header.Set(HeaderMgyDraftPreSubmitSeq, "1")

	var leaked []string
	rec := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k := range r.Header {
			if strings.HasPrefix(strings.ToLower(k), "x-mgy-draft-") {
				leaked = append(leaked, k)
			}
		}
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"messageId":"m-http-1"}`))
	}), path, 44993, "tok-http")

	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP send failed: %d %s", rec.Code, rec.Body.String())
	}
	if len(leaked) > 0 {
		t.Fatalf("HTTP send leaked private draft headers upstream: %v", leaked)
	}
	if d := reloadDraftOnNode(t, p, scope, ""); !d.Deleted || d.DeletedReason != "sent" || d.Rev != 2 {
		t.Fatalf("expected HTTP send with resized media + X-Mgy-Draft-Sent-Attachments + Synced-Text-Hash to clear draft, got %+v", d)
	}
}

func TestDraftsRootCause_ChatGPTLocalMnodeDeleteWithOriginProof(t *testing.T) {
	p := r4TestEnv(t)
	const scope = "conv:cx_01a2747a-91e1-7602-9920-b9be2b1fb35e"
	const writer = "cxw-local-1"
	const text = "深度 review 本项目，然后逐项全部修复"

	if rec := r4PutDraft(t, p, scope, writer, 0, 1, text, map[string]any{
		"nodeId":       "local",
		"originNodeId": "local",
		"deviceLabel":  "ChatGPT Workbench",
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed ChatGPT local draft failed: %d %s", rec.Code, rec.Body.String())
	}

	// Missing nodeId leaves mnode:local:* intact (reproducing the historical bug when client omits nodeId)
	qMissing := url.Values{
		"scopeKey":       {scope},
		"reason":         {"sent"},
		"baseRev":        {"1"},
		"originWriterId": {writer},
	}
	_ = doDraftDelete(t, p, qMissing.Encode())
	if d := reloadDraftOnNode(t, p, scope, "local"); d.Deleted || d.Rev != 1 {
		t.Fatalf("delete without nodeId must not touch mnode:local draft: %+v", d)
	}

	// Complete proof with nodeId=local, originNodeId=local, sentTextHash clears mnode:local draft cleanly
	qValid := url.Values{
		"scopeKey":       {scope},
		"nodeId":         {"local"},
		"originNodeId":   {"local"},
		"reason":         {"sent"},
		"baseRev":        {"1"},
		"originWriterId": {writer},
		"sentTextHash":   {hashDraftText(text)},
	}
	if rec := doDraftDelete(t, p, qValid.Encode()); rec.Code != http.StatusOK {
		t.Fatalf("valid ChatGPT local mnode delete failed: %d %s", rec.Code, rec.Body.String())
	}
	if d := reloadDraftOnNode(t, p, scope, "local"); !d.Deleted || d.DeletedReason != "sent" || d.Rev != 2 {
		t.Fatalf("expected ChatGPT local mnode draft to be deleted, got %+v", d)
	}
}
