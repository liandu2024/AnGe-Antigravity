package hub

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

const review23R3HostB = "192.168.250.51:58900"

func buildReview23R3Hub(t *testing.T, headless bool) (*Hub, *c16InMemTransport, NodeConfig) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	h, err := NewHub(Options{
		HubID:            "r3-b1-hub",
		HubName:          "NodeA",
		Headless:         headless,
		DataDir:          t.TempDir(),
		Secret:           "r3-b1-secret",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	t.Cleanup(h.Stop)

	tr := newC16InMemTransport()
	h.probeClient.Transport = tr
	h.listClient.Transport = tr
	h.rpcClient.Transport = tr
	h.streamClient.Transport = tr

	nodeB, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-b",
		Name:           "NodeB",
		BaseURL:        "http://" + review23R3HostB,
		Token:          "tok-r3-b",
		EnabledEngines: []string{"antigravity", "chatgpt"},
		Static:         true,
		Enabled:        true,
	})
	if err != nil {
		t.Fatalf("UpsertNode node-b: %v", err)
	}
	return h, tr, nodeB
}

func execReview23R3Req(handler http.Handler, method, path, body, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestReview23R3_HubWriteRoutingProofAndInputConflicts(t *testing.T) {
	cases := []struct {
		label       string
		preflight   string
		path        string
		body        string
		contentType string
		wantStatus  int
		wantWritesA int32
		wantWritesB int32
	}{
		{
			label:      "warmA-turns",
			preflight:  "/gateway/codex/threads/same?node=local",
			path:       "/gateway/codex/threads/same/turns",
			body:       `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:      "warmA-approval",
			preflight:  "/gateway/codex/threads/same?node=local",
			path:       "/gateway/codex/approvals/same_turn_item",
			body:       `{"decision":"accept"}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:      "warmA-new",
			preflight:  "/gateway/codex/threads/same?node=local",
			path:       "/gateway/codex/threads",
			body:       `{"cwd":"/repo","input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:      "cold-new",
			path:       "/gateway/codex/threads",
			body:       `{"cwd":"/repo","input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:      "cold-checkout",
			path:       "/gateway/git/checkout",
			body:       `{"repoPath":"/repo","branch":"feat"}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:      "partial-list",
			preflight:  "short-b",
			path:       "/gateway/codex/threads/same/turns",
			body:       `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:      "offline-b",
			preflight:  "offline-b",
			path:       "/gateway/codex/threads/same/turns",
			body:       `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			label:      "offline-b-approval",
			preflight:  "warmA-then-offline-b",
			path:       "/gateway/codex/approvals/same_turn_item",
			body:       `{"decision":"accept"}`,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			label:      "offline-b-new",
			preflight:  "offline-b",
			path:       "/gateway/codex/threads",
			body:       `{"cwd":"/repo","input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			label:      "offline-b-checkout",
			preflight:  "offline-b",
			path:       "/gateway/git/checkout",
			body:       `{"repoPath":"/repo","branch":"feat"}`,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			label:       "uri-conflict",
			preflight:   "/gateway/projects",
			path:        "/gateway/git/checkout",
			body:        `{"repoPath":"/repo","branch":"feat","workspaceUri":"file:///repo?mgy_node=local&mgy_node=node-b"}`,
			contentType: "application/json",
			wantStatus:  http.StatusBadRequest,
		},
		{
			label:       "duplicate-key",
			preflight:   "/gateway/projects",
			path:        "/gateway/git/checkout",
			body:        `{"repoPath":"/repo","branch":"feat","nodeId":"node-b","nodeId":"local"}`,
			contentType: "application/json",
			wantStatus:  http.StatusBadRequest,
		},
		{
			label:       "octet-stream-json-extracts-node",
			preflight:   "/gateway/codex/threads/same?node=local",
			path:        "/gateway/git/checkout",
			body:        `{"repoPath":"/repo","branch":"feat","nodeId":"gone"}`,
			contentType: "application/octet-stream",
			wantStatus:  http.StatusNotFound,
		},
		{
			label:       "octet-stream-non-json-415",
			path:        "/gateway/git/checkout",
			body:        "\x00\x01\x02\x03not-json",
			contentType: "application/octet-stream",
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			label:      "normal-aggregate",
			preflight:  "/gateway/codex/threads",
			path:       "/gateway/codex/threads/same/turns",
			body:       `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus: http.StatusConflict,
		},
		{
			label:       "normal-explicit",
			preflight:   "/gateway/codex/threads/same?node=local",
			path:        "/gateway/codex/threads/same/turns?node=node-b",
			body:        `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 0,
			wantWritesB: 1,
		},
		{
			label:       "unique-owner-verified-turn",
			path:        "/gateway/codex/threads/only-a/turns",
			body:        `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 1,
			wantWritesB: 0,
		},
		{
			label:       "unique-owner-verified-approval",
			path:        "/gateway/codex/approvals/only_a_turn_item",
			body:        `{"decision":"accept"}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 1,
			wantWritesB: 0,
		},
		{
			label:       "unique-owner-verified-new-thread",
			path:        "/gateway/codex/threads",
			body:        `{"cwd":"/repo-only-a","input":[{"type":"text","text":"go"}]}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 1,
			wantWritesB: 0,
		},
		{
			label:       "unique-owner-verified-git-checkout",
			path:        "/gateway/git/checkout",
			body:        `{"repoPath":"/repo-only-a","branch":"feat"}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 1,
			wantWritesB: 0,
		},
		{
			label:       "unique-remote-owner-verified-turn",
			path:        "/gateway/codex/threads/only-b/turns",
			body:        `{"input":[{"type":"text","text":"go"}]}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 0,
			wantWritesB: 1,
		},
		{
			label:       "unique-remote-owner-verified-approval",
			path:        "/gateway/codex/approvals/only_b_turn_item",
			body:        `{"decision":"accept"}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 0,
			wantWritesB: 1,
		},
		{
			label:       "unique-remote-owner-verified-new-thread",
			path:        "/gateway/codex/threads",
			body:        `{"cwd":"/repo-only-b","input":[{"type":"text","text":"go"}]}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 0,
			wantWritesB: 1,
		},
		{
			label:       "unique-remote-owner-verified-git-checkout",
			path:        "/gateway/git/checkout",
			body:        `{"repoPath":"/repo-only-b","branch":"feat"}`,
			wantStatus:  http.StatusOK,
			wantWritesA: 0,
			wantWritesB: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			h, tr, _ := buildReview23R3Hub(t, false)
			var writesA, writesB, bDetails atomic.Int32

			mkNode := func(isB bool) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodPost {
						if isB {
							writesB.Add(1)
						} else {
							writesA.Add(1)
						}
						_, _ = io.WriteString(w, `{"ok":true}`)
						return
					}
					switch r.URL.Path {
					case "/gateway/codex/threads/same":
						if isB {
							bDetails.Add(1)
						}
						_, _ = io.WriteString(w, `{"thread":{"id":"same","cwd":"/repo","pendingApprovals":[{"approvalKey":"same_turn_item","threadId":"same"}]}}`)
					case "/gateway/codex/threads/only-a":
						if isB {
							bDetails.Add(1)
							http.NotFound(w, r)
							return
						}
						_, _ = io.WriteString(w, `{"thread":{"id":"only-a","cwd":"/repo-only-a","pendingApprovals":[{"approvalKey":"only_a_turn_item","threadId":"only-a"}]}}`)
					case "/gateway/codex/threads/only-b":
						if !isB {
							http.NotFound(w, r)
							return
						}
						bDetails.Add(1)
						_, _ = io.WriteString(w, `{"thread":{"id":"only-b","cwd":"/repo-only-b","pendingApprovals":[{"approvalKey":"only_b_turn_item","threadId":"only-b"}]}}`)
					case "/gateway/codex/threads":
						if isB && tc.preflight == "short-b" {
							_, _ = io.WriteString(w, `{"threads":[{"id":"other"}],"nextCursor":"page2"}`)
						} else if isB {
							_, _ = io.WriteString(w, `{"threads":[{"id":"same","cwd":"/repo","hasPendingApproval":true},{"id":"only-b","cwd":"/repo-only-b","hasPendingApproval":true}]}`)
						} else {
							_, _ = io.WriteString(w, `{"threads":[{"id":"same","cwd":"/repo","hasPendingApproval":true},{"id":"only-a","cwd":"/repo-only-a","hasPendingApproval":true}]}`)
						}
					case "/gateway/projects":
						if isB {
							_, _ = io.WriteString(w, `[{"id":"p","name":"repo","uri":"file:///repo","path":"/repo"},{"id":"pb","name":"repo-only-b","uri":"file:///repo-only-b","path":"/repo-only-b"}]`)
						} else {
							_, _ = io.WriteString(w, `[{"id":"p","name":"repo","uri":"file:///repo","path":"/repo"},{"id":"pa","name":"repo-only-a","uri":"file:///repo-only-a","path":"/repo-only-a"}]`)
						}
					default:
						http.NotFound(w, r)
					}
				}
			}

			tr.register(review23R3HostB, mkNode(true))
			wrapped := h.WrapHandler(mkNode(false))

			switch {
			case strings.HasPrefix(tc.preflight, "/"):
				pre := execReview23R3Req(wrapped, http.MethodGet, tc.preflight, "", "")
				if pre.Code != http.StatusOK {
					t.Fatalf("preflight %s returned %d: %s", tc.preflight, pre.Code, pre.Body.String())
				}
			case tc.preflight == "offline-b":
				tr.setOffline(review23R3HostB, true)
			case tc.preflight == "warmA-then-offline-b":
				pre := execReview23R3Req(wrapped, http.MethodGet, "/gateway/codex/threads/same?node=local", "", "")
				if pre.Code != http.StatusOK {
					t.Fatalf("preflight warmA returned %d", pre.Code)
				}
				tr.setOffline(review23R3HostB, true)
			}

			rec := execReview23R3Req(wrapped, http.MethodPost, tc.path, tc.body, tc.contentType)
			if rec.Code != tc.wantStatus || writesA.Load() != tc.wantWritesA || writesB.Load() != tc.wantWritesB {
				t.Fatalf("%s: HTTP %d (want %d), writesA=%d (want %d), writesB=%d (want %d), bDetails=%d, body=%s",
					tc.label, rec.Code, tc.wantStatus, writesA.Load(), tc.wantWritesA, writesB.Load(), tc.wantWritesB, bDetails.Load(), rec.Body.String())
			}
		})
	}
}

func TestReview23R3_RetiredNodeIDNeverMatchesDisplayNameOfNewNode(t *testing.T) {
	h, tr, b := buildReview23R3Hub(t, false)

	// Seed indices under node-b before retiring it to verify stale index cleanup as well.
	h.indexCascade("cx_same", b.ID)
	h.indexCodexApproval("b_only_appr", "same", b.ID)
	h.indexWorkspace("/repo-b", b.ID)
	h.indexProjectID("proj-b", b.ID)

	const hostC = "192.168.250.52:58900"
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-c",
		Name:           b.ID, // Display Name intentionally collides with retired ID "node-b"
		BaseURL:        "http://" + hostC,
		Token:          "tok-r3-c",
		EnabledEngines: []string{"chatgpt", "antigravity"},
		Static:         true,
		Enabled:        true,
	}); err != nil {
		t.Fatalf("UpsertNode node-c: %v", err)
	}

	var writesC, writesA atomic.Int32
	tr.register(hostC, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writesC.Add(1)
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writesA.Add(1)
		}
		http.NotFound(w, r)
	})

	if !h.Store().RemoveNode(b.ID) {
		t.Fatalf("RemoveNode(%q) returned false", b.ID)
	}
	if _, ok := h.Store().GetNodeByID(b.ID); ok {
		t.Fatalf("GetNodeByID(%q) matched a node after RemoveNode; must never match display Name", b.ID)
	}
	if gotC, ok := h.Store().GetNodeByID("node-c"); !ok || gotC.ID != "node-c" {
		t.Fatalf("GetNodeByID(\"node-c\") = (%+v, %t), want node-c", gotC, ok)
	}
	if owners := h.lookupCascadeNodes("cx_same"); len(owners) != 0 {
		t.Errorf("expected stale cascadeIndex for retired node-b to be cleared on RemoveNode, got %v", owners)
	}
	if owners := h.lookupCodexApprovalNodes("b_only_appr"); len(owners) != 0 {
		t.Errorf("expected stale approvalIndex for retired node-b to be cleared on RemoveNode, got %v", owners)
	}

	wrapped := h.WrapHandler(localHandler)
	targets := []struct {
		path string
		body string
	}{
		{"/gateway/git/checkout", `{"nodeId":"node-b","repoPath":"/repo","branch":"feat"}`},
		{"/gateway/codex/threads/same/turns?node=node-b", `{"input":[{"type":"text","text":"go"}]}`},
		{"/gateway/codex/approvals/b_only_appr?node=node-b", `{"decision":"accept"}`},
	}
	for _, tgt := range targets {
		rec := execReview23R3Req(wrapped, http.MethodPost, tgt.path, tgt.body, "application/json")
		if rec.Code != http.StatusNotFound || writesC.Load() != 0 || writesA.Load() != 0 {
			t.Fatalf("retired node-b target %s: HTTP %d (want 404), writesC=%d, writesA=%d, body=%s",
				tgt.path, rec.Code, writesC.Load(), writesA.Load(), rec.Body.String())
		}
	}
}

func TestReview23R3_DisabledCodexEngineBlocksTakeoverAtHub(t *testing.T) {
	h, tr, b := buildReview23R3Hub(t, false)
	b.EnabledEngines = []string{"antigravity"}
	if _, err := h.Store().UpsertNode(b); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	var callsB, callsA atomic.Int32
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callsB.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	localHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callsA.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	wrapped := h.WrapHandler(localHandler)

	rec := execReview23R3Req(wrapped, http.MethodPost, "/gateway/codex/takeover?node=node-b", "", "")
	if rec.Code != http.StatusServiceUnavailable || callsB.Load() != 0 || callsA.Load() != 0 {
		t.Fatalf("takeover on Antigravity-only node-b: HTTP %d (want 503), callsB=%d, callsA=%d, body=%s",
			rec.Code, callsB.Load(), callsA.Load(), rec.Body.String())
	}

	// Also verify guest LAN request is blocked at Hub with 403 before touching local or remote node.
	guestReq := httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover?node=local", nil)
	guestCtx := context.WithValue(guestReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID:   "lan-192.168.1.90",
		DeviceName: "Guest",
		Platform:   "lan",
	})
	recGuest := httptest.NewRecorder()
	wrapped.ServeHTTP(recGuest, guestReq.WithContext(guestCtx))
	if recGuest.Code != http.StatusForbidden || callsA.Load() != 0 || callsB.Load() != 0 {
		t.Fatalf("guest takeover at Hub: HTTP %d (want 403), callsA=%d, callsB=%d",
			recGuest.Code, callsA.Load(), callsB.Load())
	}
}
