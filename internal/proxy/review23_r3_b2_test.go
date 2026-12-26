package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func r3b2SetupProxyEnv(t *testing.T) *Proxy {
	t.Helper()
	p, tmp := setupIsolatedDraftEnv(t)
	t.Setenv("AGY_DATA_DIR", tmp)
	return p
}

func r3b2PutDraft(t *testing.T, p *Proxy, sk, writer string, baseRev uint64, seq uint64, text string, extra map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{
		"scopeKey":          sk,
		"deviceId":          writer,
		"writerId":          "writer-" + writer,
		"clientSeq":         seq,
		"baseRev":           baseRev,
		"text":              text,
		"clientUpdatedAtMs": time.Now().UnixMilli(),
	}
	for k, v := range extra {
		body[k] = v
	}
	return doDraftPut(t, p, body)
}

func r3b2SendHTTP(t *testing.T, p *Proxy, cid, msg string, extraHeaders map[string]string, inflight func()) *httptest.ResponseRecorder {
	t.Helper()
	const path = "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
	raw, _ := json.Marshal(map[string]any{
		"cascadeId": cid,
		"items":     []map[string]any{{"text": msg}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("X-Client-Message-Id", "r3b2-msg-"+cid)
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		if inflight != nil {
			inflight()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "{}")
	}), path, 44999, "mock")
	return rec
}

func r3b2ExpectActiveDraftAfterReload(t *testing.T, p *Proxy, sk string, wantRev uint64, wantText string) {
	t.Helper()
	draftsMu.Lock()
	draftsLoaded = false
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	_, resp := doDraftGetSingle(t, p, sk, true)
	got := resp.Draft
	if got == nil || got.Deleted || got.Rev != wantRev || got.Text != wantText {
		t.Fatalf("expected active draft %s rev=%d text=%q after reload, got %+v", sk, wantRev, wantText, got)
	}
}

func TestReview23R3_HTTPInFlightPreservesNewerRev(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const cid = "r3-inflight"
	const sk = "conv:" + cid

	if rec := r3b2PutDraft(t, p, sk, "A", 0, 1, "first message", nil); rec.Code != http.StatusOK {
		t.Fatalf("seed A rev=1 failed: %d %s", rec.Code, rec.Body.String())
	}
	rec := r3b2SendHTTP(t, p, cid, "first message", nil, func() {
		if putB := r3b2PutDraft(t, p, sk, "B", 1, 1, "B's unsent second message", nil); putB.Code != http.StatusOK {
			t.Fatalf("in-flight save B rev=2 failed: %d %s", putB.Code, putB.Body.String())
		}
	})
	if rec.Code != http.StatusOK || rec.Header().Get(HeaderMgySendStatus) != SendStatusAccepted {
		t.Fatalf("unexpected send status: code=%d hdr=%v", rec.Code, rec.Header())
	}
	r3b2ExpectActiveDraftAfterReload(t, p, sk, 2, "B's unsent second message")
}

func TestReview23R3_HTTPWrongScopeNoCrossScopeGuessOrLedgerBlock(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const msg = "Please review these files"

	if rec := r3b2PutDraft(t, p, "conv:r3-wrong", "A", 0, 1, msg, nil); rec.Code != http.StatusOK {
		t.Fatalf("seed conv:r3-wrong failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, "new:project:unrelated", "B", 0, 1, msg, nil); rec.Code != http.StatusOK {
		t.Fatalf("seed new:project:unrelated failed: %d", rec.Code)
	}
	rec := r3b2SendHTTP(t, p, "r3-wrong", msg, nil, nil)
	if rec.Code != http.StatusOK || rec.Header().Get(HeaderMgySendStatus) != SendStatusAccepted {
		t.Fatalf("send failed: %d", rec.Code)
	}
	r3b2ExpectActiveDraftAfterReload(t, p, "new:project:unrelated", 1, msg)

	if rec := r3b2PutDraft(t, p, "new:project:fresh", "C", 0, 1, msg, nil); rec.Code != http.StatusOK {
		t.Fatalf("put new:project:fresh failed: %d %s", rec.Code, rec.Body.String())
	}
	r3b2ExpectActiveDraftAfterReload(t, p, "new:project:fresh", 1, msg)
}

func TestReview23R3_ExclusiveDraftScopePreservesConvDraft(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const cid = "r3-exclusive"
	const convScope = "conv:" + cid
	const resumedScope = "new:home"

	if rec := r3b2PutDraft(t, p, convScope, "A", 0, 1, "original conv draft", nil); rec.Code != http.StatusOK {
		t.Fatalf("seed conv draft failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, resumedScope, "C", 0, 1, "resumed home message", nil); rec.Code != http.StatusOK {
		t.Fatalf("seed resumed draft failed: %d", rec.Code)
	}

	rec := r3b2SendHTTP(t, p, cid, "resumed home message", map[string]string{
		"X-Mgy-Draft-Scope":           resumedScope,
		HeaderMgyDraftOriginWriter:    "writer-C",
		"X-Mgy-Draft-Exclusive-Scope": "1",
		"X-Mgy-Draft-Base-Rev":        "1",
	}, nil)
	if rec.Code != http.StatusOK || rec.Header().Get(HeaderMgySendStatus) != SendStatusAccepted {
		t.Fatalf("send failed: %d", rec.Code)
	}
	r3b2ExpectActiveDraftAfterReload(t, p, convScope, 1, "original conv draft")
	_, homeResp := doDraftGetSingle(t, p, resumedScope, true)
	if homeResp.Draft == nil || !homeResp.Draft.Deleted || homeResp.Draft.DeletedReason != "sent" {
		t.Fatalf("expected resumed new:home to be tombstoned as sent, got %+v", homeResp.Draft)
	}
}

func TestReview23R3_CompactAfterOlderMatchingStepPreservesDraft(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const cid = "r3-compact"
	const sk = "conv:" + cid
	const msg = "Please continue reviewing"

	if rec := r3b2PutDraft(t, p, sk, "A", 0, 1, msg, nil); rec.Code != http.StatusOK {
		t.Fatalf("seed draft failed: %d", rec.Code)
	}
	// Backdate UpdatedAtMs slightly so we don't have to sleep 2.1s in routine test runs while testing exact grace boundary.
	draftsMu.Lock()
	if d := draftsStore[sk]; d != nil {
		d.UpdatedAtMs -= 3000
	}
	draftsMu.Unlock()

	rec := r3b2SendHTTP(t, p, cid, "/compact", map[string]string{
		"X-Mgy-Preserve-Draft": "1",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("compact send failed: %d", rec.Code)
	}

	var traj upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(`{"trajectory":{"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Please continue reviewing"}]}},{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"/compact"}]}}]}}`), &traj); err != nil {
		t.Fatal(err)
	}
	defaultTrajCache.trajCacheMu.Lock()
	defaultTrajCache.trajCache[cid] = &trajectoryCacheEntry{fetchedAt: time.Now(), data: &traj}
	defaultTrajCache.trajCacheMu.Unlock()
	defer ClearTrajectoryCache(cid)

	if n := p.ReconcileDraftsWithSummaries(map[string]map[string]any{
		cid: {"lastUserInputTime": time.Now().UTC().Format(time.RFC3339Nano)},
	}); n != 0 {
		t.Fatalf("summary reconciliation after /compact deleted %d drafts, want 0", n)
	}
	r3b2ExpectActiveDraftAfterReload(t, p, sk, 1, msg)
}

func TestReview23R3_ForceOldSeqRejected(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const sk = "conv:r3-force-seq"

	if rec := r3b2PutDraft(t, p, sk, "A", 0, 6, "current", nil); rec.Code != http.StatusOK {
		t.Fatalf("put seq=6 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, sk, "A", 0, 5, "obsolete", map[string]any{"force": true}); rec.Code != http.StatusOK {
		t.Fatalf("put seq=5 force=true unexpected HTTP %d: %s", rec.Code, rec.Body.String())
	}
	r3b2ExpectActiveDraftAfterReload(t, p, sk, 1, "current")
}

func TestReview23R3_LostSeqAcrossWriterRejected(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const sk = "conv:r3-across-writer"

	if rec := r3b2PutDraft(t, p, sk, "A", 0, 6, "current", nil); rec.Code != http.StatusOK {
		t.Fatalf("put A seq=6 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, sk, "B", 1, 1, "current B", nil); rec.Code != http.StatusOK {
		t.Fatalf("put B seq=1 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, sk, "A", 0, 5, "current B and an outdated suffix", nil); rec.Code != http.StatusOK {
		t.Fatalf("late put A seq=5 unexpected HTTP %d: %s", rec.Code, rec.Body.String())
	}
	r3b2ExpectActiveDraftAfterReload(t, p, sk, 2, "current B")
}

func TestReview23R3_LostSeqAfterSameTextNoOpPutAndDelete(t *testing.T) {
	p := r3b2SetupProxyEnv(t)

	// Subcase 1: stale intermediate PUT after same-text no-op PUT
	const skPut = "conv:r3-noop-put"
	if rec := r3b2PutDraft(t, p, skPut, "A", 0, 1, "original", nil); rec.Code != http.StatusOK {
		t.Fatalf("put seq=1 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, skPut, "A", 1, 3, "original", nil); rec.Code != http.StatusOK {
		t.Fatalf("noop put seq=3 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, skPut, "A", 1, 2, "stale intermediate", nil); rec.Code != http.StatusOK {
		t.Fatalf("stale put seq=2 unexpected HTTP %d", rec.Code)
	}
	r3b2ExpectActiveDraftAfterReload(t, p, skPut, 1, "original")

	// Subcase 2: stale DELETE after same-text no-op PUT
	const skDel = "conv:r3-noop-del"
	if rec := r3b2PutDraft(t, p, skDel, "A", 0, 1, "original", nil); rec.Code != http.StatusOK {
		t.Fatalf("put seq=1 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, skDel, "A", 1, 3, "original", nil); rec.Code != http.StatusOK {
		t.Fatalf("noop put seq=3 failed: %d", rec.Code)
	}
	_ = doDraftDelete(t, p, "scopeKey="+skDel+"&deviceId=A&writerId=writer-A&clientSeq=2&baseRev=1&reason=sent")
	r3b2ExpectActiveDraftAfterReload(t, p, skDel, 1, "original")
}

func TestReview23R3_ForcedSentPutRejectsStaleBaseRev(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	const sk = "conv:r3-forced-sent-put"

	if rec := r3b2PutDraft(t, p, sk, "A", 0, 1, "original", nil); rec.Code != http.StatusOK {
		t.Fatalf("put A rev=1 failed: %d", rec.Code)
	}
	if rec := r3b2PutDraft(t, p, sk, "B", 1, 1, "B new unsent draft", nil); rec.Code != http.StatusOK {
		t.Fatalf("put B rev=2 failed: %d", rec.Code)
	}
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":  sk,
		"deviceId":  "A",
		"writerId":  "writer-A",
		"clientSeq": 2,
		"baseRev":   1,
		"clear":     true,
		"force":     true,
		"reason":    "sent",
	})
	r3b2ExpectActiveDraftAfterReload(t, p, sk, 2, "B new unsent draft")
}

func TestReview23R3_WSExplicitTerminalAndErrorHandling(t *testing.T) {
	p := r3b2SetupProxyEnv(t)
	p.insp = &staticDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       1001,
			Port:      44999,
			Scheme:    "http",
			CSRFToken: "ws-test-csrf",
			IsHealthy: true,
		},
	}

	type upstreamScript func(conn *websocket.Conn)
	scriptCh := make(chan upstreamScript, 8)

	wsUp := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamLn := newN05PipeListener("127.0.0.1:44999")
	upstreamSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := wsUp.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			fn := <-scriptCh
			fn(c)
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

	clientDialer := websocket.Dialer{
		NetDialContext:    gatewayLn.DialContext,
		EnableCompression: false,
	}

	runStreamCase := func(t *testing.T, cid string, upstreamFrames []string, closeCode int, wantDeleted bool) {
		t.Helper()
		scope := "conv:" + cid
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": scope,
			"deviceId": "desk-ws",
			"writerId": "writer-ws",
			"text":     "ws test draft " + cid,
		})
		scriptCh <- func(up *websocket.Conn) {
			if _, _, err := up.ReadMessage(); err != nil {
				return
			}
			for _, f := range upstreamFrames {
				_ = up.WriteMessage(websocket.TextMessage, []byte(f))
			}
			_ = up.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(closeCode, "done"),
				time.Now().Add(time.Second),
			)
		}
		cli, _, err := clientDialer.Dial("ws://127.0.0.1:58900/connect-websocket", nil)
		if err != nil {
			t.Fatalf("client dial: %v", err)
		}
		sendFrame, _ := json.Marshal(map[string]any{
			"headers":   map[string]string{HeaderMgyDraftBaseRev: "1", HeaderMgyDraftOriginWriter: "writer-ws"},
			"streamId":  "s-test",
			"type":      "start",
			"procedure": "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			"payload": map[string]any{
				"cascadeId": cid,
				"items":     []map[string]any{{"text": "ws test draft " + cid}},
			},
		})
		if err := cli.WriteMessage(websocket.TextMessage, sendFrame); err != nil {
			t.Fatalf("write sendFrame: %v", err)
		}
		for {
			if _, _, rErr := cli.ReadMessage(); rErr != nil {
				break
			}
		}
		_ = cli.Close()
		time.Sleep(35 * time.Millisecond)

		snap, ok := readServerDraftSnapshot(scope)
		if !ok || snap.Deleted != wantDeleted {
			t.Fatalf("cid=%s wantDeleted=%v, got snap=%+v", cid, wantDeleted, snap)
		}
	}

	t.Run("headers_without_end_preserves_draft", func(t *testing.T) {
		runStreamCase(t, "11111111-aaaa-4bbb-8ccc-000000000101", []string{
			`{"streamId":"unrelated","type":"end","data":"{}"}`,
			`{"streamId":"s-test","type":"headers","statusCode":200}`,
		}, websocket.CloseNormalClosure, false)
	})

	t.Run("spaced_statusCode_503_preserves_draft", func(t *testing.T) {
		runStreamCase(t, "11111111-aaaa-4bbb-8ccc-000000000102", []string{
			`{"streamId":"s-test","type":"end","statusCode": 503}`,
		}, websocket.CloseNormalClosure, false)
	})

	t.Run("nonzero_numeric_code_13_preserves_draft", func(t *testing.T) {
		runStreamCase(t, "11111111-aaaa-4bbb-8ccc-000000000103", []string{
			`{"streamId":"s-test","type":"end","code":13}`,
		}, websocket.CloseNormalClosure, false)
	})

	t.Run("clean_end_confirms_sent_draft", func(t *testing.T) {
		runStreamCase(t, "11111111-aaaa-4bbb-8ccc-000000000104", []string{
			`{"streamId":"s-test","type":"headers","statusCode":200}`,
			`{"streamId":"s-test","type":"data","data":"{}"}`,
			`{"streamId":"s-test","type":"end"}`,
		}, websocket.CloseNormalClosure, true)
	})

	t.Run("legacy_no_streamId_heartbeat_and_going_away_preserve_draft", func(t *testing.T) {
		const cid = "22222222-aaaa-4bbb-8ccc-000000000202"
		const scope = "conv:" + cid
		_ = doDraftPut(t, p, map[string]any{
			"scopeKey": scope,
			"deviceId": "desk-ws",
			"text":     "legacy ws prompt without streamId",
		})
		scriptCh <- func(up *websocket.Conn) {
			if _, _, err := up.ReadMessage(); err != nil {
				return
			}
			_ = up.WriteMessage(websocket.TextMessage, []byte(`{"type":"heartbeat","ok":true}`))
			_ = up.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, "going away"),
				time.Now().Add(time.Second),
			)
		}
		cli, _, err := clientDialer.Dial("ws://127.0.0.1:58900/connect-websocket", nil)
		if err != nil {
			t.Fatalf("client dial: %v", err)
		}
		legacySend := []byte(`{"procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","payload":{"cascadeId":"` + cid + `","items":[{"text":"legacy ws prompt without streamId"}]}}`)
		if err := cli.WriteMessage(websocket.TextMessage, legacySend); err != nil {
			t.Fatalf("write legacySend: %v", err)
		}
		for {
			if _, _, rErr := cli.ReadMessage(); rErr != nil {
				break
			}
		}
		_ = cli.Close()
		time.Sleep(35 * time.Millisecond)

		snap, ok := readServerDraftSnapshot(scope)
		if !ok || snap.Deleted || snap.Rev != 1 {
			t.Fatalf("heartbeat / CloseGoingAway cleared legacy draft! snap=%+v", snap)
		}
	})
}
