package hub

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
)

// Fixture for tests that send to a cascade immediately after successful creation.
// Read-only index hints alone cannot authorize a write.
func seedCreatedCascade(t *testing.T, h *Hub, cid, nodeID string) {
	t.Helper()
	proof := proofFromLocalNode()
	if nodeID != LocalNodeID {
		node, ok := h.Store().GetNodeByID(nodeID)
		if !ok {
			t.Fatalf("missing fixture node %q", nodeID)
		}
		proof = proofFromNodeConfig(node)
	}
	h.recordCreatedCascade(cid, proof, h.store.routingRevision())
	if id, ok := h.lookupCascadeNode(cid); !ok || id != nodeID {
		t.Fatalf("creation of %q at %q failed, indexed owner %q", cid, nodeID, id)
	}
}

func TestGitMembershipChangeBlocksFirstWriteAndRetry(t *testing.T) {
	h, tr, b := buildReview23R3Hub(t, false)
	const third = "192.168.250.52:58900"
	var writes, reads [3]atomic.Int32
	mk := func(idx int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				writes[idx].Add(1)
				_, _ = io.WriteString(w, `{"ok":true}`)
				return
			}
			reads[idx].Add(1)
			if idx == 1 {
				c := b
				c.BaseURL = "http://" + third
				c.Token = "mock-C"
				c.ID = "node-c"
				c.Name = "NodeC"
				if _, err := h.Store().UpsertNode(c); err != nil {
					t.Error(err)
					return
				}
				_, _ = io.WriteString(w, "[]")
				return
			}
			_, _ = io.WriteString(w, `[{"id":"p","path":"/repo"}]`)
		}
	}
	tr.register(review23R3HostB, mk(1))
	tr.register(third, mk(2))
	handler := h.WrapHandler(mk(0))
	for i := 1; i <= 2; i++ {
		w := execReview23R3Req(handler, http.MethodPost, "/gateway/git/checkout", `{"repoPath":"/repo","branch":"feat"}`, "application/json")
		t.Logf("attempt=%d HTTP=%d reads A/B/C=%d/%d/%d writes A/B/C=%d/%d/%d", i, w.Code, reads[0].Load(), reads[1].Load(), reads[2].Load(), writes[0].Load(), writes[1].Load(), writes[2].Load())
		if w.Code != http.StatusConflict || writes[0].Load()+writes[1].Load()+writes[2].Load() != 0 {
			t.Error("membership changed before proof was complete, unsafe write")
		}
	}
}

type failFirstHubRelay struct {
	calls atomic.Int32
}

func (f *failFirstHubRelay) Send(_ context.Context, p notifier.PushPayload) error {
	if f.calls.Add(1) == 1 {
		return errors.New("mock downstream failed")
	}
	return nil
}

func TestHubAckRequiresSuccessfulRelay(t *testing.T) {
	h, tr, b := buildReview23R3Hub(t, true)
	f := &failFirstHubRelay{}
	h.opts.Notifier = notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, f)
	h.opts.Notifier.SetGatewayIdentity("gw-hub", "Hub")
	const hubHost = "192.168.250.17:58900"
	tr.register(hubHost, h.WrapHandler(http.NotFoundHandler()))
	a, err := NewNodeAgent(NodeAgentOptions{DataDir: t.TempDir(), NodeName: b.Name, HTTPPort: 58900, AdvertiseBaseURL: b.BaseURL, HubURL: "http://" + hubHost, HubSecret: "test-only", DisableDiscovery: true})
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.creds.NodeID = b.ID
	a.creds.NodeName = b.Name
	a.hubURL = "http://" + hubHost
	a.nodeToken = b.Token
	a.joined = true
	a.mu.Unlock()
	a.client = &http.Client{Transport: tr}
	n := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &nodePushRelaySender{agent: a})
	ev := notifier.EngineTaskNotification{Engine: "chatgpt", Kind: "action", RawThreadID: "same", Summary: "Approve", DedupSuffix: "relay1"}
	if err := n.NotifyEngineTaskEvent(ev); err == nil || f.calls.Load() != 1 {
		t.Fatalf("failure was acknowledged prematurely: err=%v calls=%d", err, f.calls.Load())
	}
	for i := 0; i < 2; i++ {
		if err := n.NotifyEngineTaskEvent(ev); err != nil || f.calls.Load() != 2 {
			t.Fatalf("replay %d: err=%v calls=%d", i, err, f.calls.Load())
		}
	}
}

func TestUnscopedMutationsRequireCompleteOwnership(t *testing.T) {
	const base = "/api/exa.language_server_pb.LanguageServerService/"
	for _, tc := range []struct{ name, path, body string }{
		{"send", base + "SendUserCascadeMessage", `{"cascadeId":"same","items":[{"text":"hi"}]}`},
		{"attachment", "/api/v1/attachments?cascadeId=same", "example"},
		{"mkdir", "/gateway/fs/mkdir", `{"parentPath":"/repo","name":"new"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, tr, b := buildReview23R3Hub(t, false)
			seedCreatedCascade(t, h, "same", LocalNodeID)
			h.indexWorkspace("/repo", LocalNodeID)
			h.indexWorkspace("/other", b.ID)
			b.Token = "new-fixture-token"
			if _, err := h.Store().UpsertNode(b); err != nil {
				t.Fatal(err)
			}
			h.indexCascade("same", LocalNodeID)
			var reads, writes atomic.Int32
			var reachable atomic.Bool
			tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case base + "GetAllCascadeTrajectories", "/gateway/projects":
					reads.Add(1)
					if !reachable.Load() {
						http.Error(w, "busy", http.StatusTooManyRequests)
						return
					}
					if r.URL.Path == "/gateway/projects" {
						if reads.Load() == 3 {
							w.Header().Set(HeaderHubPartialNodes, "hidden")
						}
						io.WriteString(w, "[]")
						return
					}
					io.WriteString(w, `{"trajectorySummaries":{}}`)
				case base + "GetCascadeTrajectory":
					if reads.Load() == 3 {
						http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
						return
					}
					http.Error(w, `{"code":"not_found"}`, http.StatusNotFound)
				default:
					t.Errorf("unverified write reached B %s", r.URL.Path)
				}
			}))
			handler := h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case base + "GetAllCascadeTrajectories":
					io.WriteString(w, `{"trajectorySummaries":{"same":{"summary":"A"}}}`)
				case "/gateway/projects":
					io.WriteString(w, `[{"id":"p","path":"/repo"}]`)
				default:
					writes.Add(1)
					io.WriteString(w, `{"ok":true}`)
				}
			}))
			for i := 1; i <= 4; i++ {
				if i == 3 {
					reachable.Store(true)
				}
				rec := execReview23R3Req(handler, http.MethodPost, tc.path, tc.body, "application/json")
				if reads.Load() != int32(i) || (i < 4 && (rec.Code < 400 || writes.Load() != 0)) || (i == 4 && (rec.Code != 200 || writes.Load() != 1)) {
					t.Fatalf("attempt %d: status=%d reads B=%d writes A=%d response=%s", i, rec.Code, reads.Load(), writes.Load(), rec.Body.String())
				}
			}
		})
	}
}

func TestCodexApprovalPreviewCredentialsAndTurnsForwardToExplicitNode(t *testing.T) {
	h, tr, _ := buildReview23R3Hub(t, false)
	const approval = "/gateway/codex/approvals/key"
	const turns = "/gateway/codex/threads/same/turns"
	const credentials = `{"decision":"accept","approvalRev":2,"connEpoch":3,"requestId":"r","contentHash":"hash","previewToken":"token"}`
	var reads, posts int
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("node") || q.Has("nodeId") {
			t.Errorf("routing selectors leaked to child: %q", r.URL.RawQuery)
		}
		switch {
		case r.URL.Path == approval && r.Method == http.MethodGet:
			reads++
			if q.Get("approvalRev") != "2" || q.Get("connEpoch") != "3" || q.Get("requestId") != "r" || q.Get("contentHash") != "hash" {
				t.Errorf("missing preview credential in %q", r.URL.RawQuery)
			}
			io.WriteString(w, `{"approval":{"threadId":"same","approvalKey":"key","previewToken":"token","nodeId":"local","contentHash":"hash"}}`)
		case r.URL.Path == approval && r.Method == http.MethodPost:
			posts++
			buf, _ := io.ReadAll(r.Body)
			if string(buf) != credentials {
				t.Errorf("changed approval body %s", buf)
			}
			io.WriteString(w, `{"ok":true}`)
		case r.URL.Path == turns && r.Method == http.MethodGet:
			reads++
			if q.Get("cursor") != "c+1" {
				t.Errorf("lost cursor %q", r.URL.RawQuery)
			}
			io.WriteString(w, `{"turns":[{"historyChunk":{"data":"YWJj"}}],"hasMore":true,"nextCursor":"next"}`)
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL)
		}
	}))
	handler := h.WrapHandler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("request reached local gateway: %s", r.URL) }))
	rec := execReview23R3Req(handler, http.MethodGet, approval+"?node=node-b&approvalRev=2&connEpoch=3&requestId=r&contentHash=hash", "", "")
	var env struct {
		Approval map[string]any `json:"approval"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &env) != nil || env.Approval["previewToken"] != "token" || env.Approval["nodeId"] != "node-b" {
		t.Fatalf("invalid preview response %d %s", rec.Code, rec.Body.String())
	}
	if rec = execReview23R3Req(handler, http.MethodPost, approval+"?node=node-b", credentials, "application/json"); rec.Code != 200 {
		t.Fatalf("post failed %d %s", rec.Code, rec.Body.String())
	}
	rec = execReview23R3Req(handler, http.MethodGet, turns+"?nodeId=node-b&cursor=c%2B1", "", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "YWJj") || !strings.Contains(rec.Body.String(), `"nextCursor":"next"`) || reads != 2 || posts != 1 {
		t.Fatalf("invalid page %d %s, reads=%d posts=%d", rec.Code, rec.Body.String(), reads, posts)
	}
}

func TestHubWatcherReplacesChildGatewayAndLocalNode(t *testing.T) {
	h, _, node := buildReview23R3Hub(t, false)
	h.opts.Notifier = notifier.NewNotifier(config.NotificationConfig{})
	h.opts.Notifier.SetGatewayIdentity("gw-hub", "Hub")
	sub, stop := h.events.subscribe()
	defer stop()
	h.reconcileRemoteWatcherFrame(node, hubEventsFrame{Type: "alert", Alert: &hubAlertPayload{GatewayID: "gw-child", SourceNodeID: LocalNodeID, Kind: "action", CascadeID: "cx_same", EventID: "ev"}})
	select {
	case got := <-sub.alerts:
		if got.GatewayID != "gw-hub" || got.SourceNodeID != node.ID || got.EventID != "ev" {
			t.Fatalf("bad identity %+v", got)
		}
	default:
		t.Fatal("missing remote alert")
	}
}

func TestOwnershipProbeRejectsAmbiguousEnvelopes(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
	}{
		{404, `{"error":"wrong_route"}`},
		{503, `{"error":"upstream_unavailable","message":"cannot read codex_engine_disabled setting"}`},
		{200, `{"ok":false,"threads":[]}`},
		{200, `{"error":"partial result","threads":[]}`},
		{200, `{"threads":[{"id":"a","cascadeId":"cx_b"}]}`},
		{200, `{"threads":[],"hasMore":true}`},
	} {
		if _, _, _, valid := parseValidCodexThreadsListProbeResponse(tc.code, []byte(tc.body)); valid {
			t.Errorf("unexpected valid thread list %d %s", tc.code, tc.body)
		}
	}
	for _, body := range []string{
		`{"thread":{}}`,
		`{"thread":{"id":"wrong"}}`,
		`{"thread":{"id":"a","pendingApprovals":{"approvalKey":"key"}}}`,
		`{"thread":{"id":"a","pendingApprovals":[{"approvalKey":"key","threadId":"wrong"}]}}`,
		`{"thread":{"id":"a","pendingApprovals":[{"approvalKey":"key","cascadeId":"cx_wrong"}]}}`,
		`{"thread":{"id":"a","pendingApprovals":[{}]}}`,
		`{"thread":{"id":"a","nextApprovalsCursor":42}}`,
	} {
		if _, _, _, valid := parseValidCodexThreadDetailProbeResponse(200, []byte(body), "a"); valid {
			t.Errorf("unexpected valid thread detail %s", body)
		}
	}
	for _, body := range []string{`[null]`, `[{"error":"busy"}]`, `[{"ok":false,"path":"/repo"}]`, `[{"id":"p","path":"/repo"},{}]`} {
		if _, valid := parseValidProjectsProbeResponse(200, []byte(body)); valid {
			t.Errorf("unexpected valid project list %s", body)
		}
	}
	if _, _, disabled, valid := parseValidCodexThreadsListProbeResponse(503, []byte(`{"error":"codex_engine_disabled"}`)); !valid || !disabled {
		t.Error("explicit disabled code must remain authoritative")
	}
	if _, _, absent, valid := parseValidCodexThreadDetailProbeResponse(404, []byte(`{"error":"thread_not_found"}`), "a"); !valid || !absent {
		t.Error("explicit thread_not_found code must remain authoritative")
	}
}

func TestApprovalOwnershipReadsRemainingPages(t *testing.T) {
	for _, second := range []string{"conflict", "unique", "unreachable", "partial"} {
		t.Run(second, func(t *testing.T) {
			h, tr, _ := buildReview23R3Hub(t, false)
			var writes, more atomic.Int32
			handler := h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					writes.Add(1)
					io.WriteString(w, `{"ok":true}`)
					return
				}
				io.WriteString(w, `{"threads":[{"id":"t","pendingApprovals":[{"approvalKey":"key","threadId":"t"}]}]}`)
			}))
			tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("unverified write to B: %s", r.URL)
					return
				}
				if r.URL.Path == "/gateway/codex/threads" {
					io.WriteString(w, `{"threads":[{"id":"t","hasPendingApproval":true}]}`)
					return
				}
				if r.URL.Query().Get("approvalsCursor") == "" {
					io.WriteString(w, `{"thread":{"id":"t","nextApprovalsCursor":"next+page","pendingApprovals":[{"approvalKey":"first"}]}}`)
					return
				}
				if r.URL.Query().Get("approvalsCursor") != "next+page" {
					t.Errorf("lost cursor %q", r.URL.RawQuery)
				}
				more.Add(1)
				switch second {
				case "unique", "partial":
					if second == "partial" {
						w.Header().Set(HeaderHubPartialNodes, "not-queried")
					}
					io.WriteString(w, `{"thread":{"id":"t","pendingApprovals":[{"approvalKey":"other"}]}}`)
				case "conflict":
					io.WriteString(w, `{"thread":{"id":"t","pendingApprovals":[{"approvalKey":"key"}]}}`)
				default:
					http.Error(w, "busy", 429)
				}
			}))
			rec := execReview23R3Req(handler, http.MethodPost, "/gateway/codex/approvals/key", `{"decision":"accept"}`, "application/json")
			if more.Load() != 1 || (second == "unique" && (rec.Code != 200 || writes.Load() != 1)) || (second != "unique" && (rec.Code < 400 || writes.Load() != 0)) {
				t.Errorf("status=%d second-page reads=%d writes=%d", rec.Code, more.Load(), writes.Load())
			}
		})
	}
}
