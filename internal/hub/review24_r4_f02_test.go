package hub

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
)

func TestReview24R4_F02_UnknownOwnerAndTypedRouting(t *testing.T) {
	const checkout = "/gateway/git/checkout"
	const turn = "/gateway/codex/threads/same/turns"
	const create = "/gateway/codex/threads"
	const approve = "/gateway/codex/approvals/ak"
	const pathBody = `{"repoPath":"/repo","branch":"feat"}`
	const turnBody = `{"input":[{"type":"text","text":"go"}]}`
	const createBody = `{"cwd":"/repo","input":[{"type":"text","text":"go"}]}`
	const approveBody = `{"decision":"accept"}`

	cases := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantA      int32
		wantB      int32
	}{
		{"git-401", checkout, pathBody, http.StatusServiceUnavailable, 0, 0},
		{"git-unparseable", checkout, pathBody, http.StatusServiceUnavailable, 0, 0},
		{"git-case-alias", checkout, `{"RepoPath":"/repo","branch":"feat"}`, http.StatusConflict, 0, 0},
		{"git-case-alias-unique", checkout, `{"RepoPath":"/repo","branch":"feat"}`, http.StatusOK, 1, 0},
		{"git-encoded-hint", checkout + "?node=local", `{"repoPath":"/repo","workspaceUri":"file:///repo?mgy%5Fnode=node-b","branch":"feat"}`, http.StatusBadRequest, 0, 0},
		{"git-encoded-double-and-case-hint", checkout + "?MGY_NODE=local", `{"repoPath":"/repo","WorkspaceUri":"file:///repo?nodeId=node-b","branch":"feat"}`, http.StatusBadRequest, 0, 0},
		{"git-duplicate-case-key", checkout, `{"repoPath":"/repo","RepoPath":"/other","branch":"feat"}`, http.StatusBadRequest, 0, 0},
		{"git-conflicting-repo-and-workspace", checkout, `{"repoPath":"/repo","workspaceUri":"file:///other-repo","branch":"feat"}`, http.StatusBadRequest, 0, 0},
		{"turn-429", turn, turnBody, http.StatusServiceUnavailable, 0, 0},
		{"turn-other-failure", turn, turnBody, http.StatusServiceUnavailable, 0, 0},
		{"turn-detail-200-html", turn, turnBody, http.StatusServiceUnavailable, 0, 0},
		{"create-401", create, createBody, http.StatusServiceUnavailable, 0, 0},
		{"create-malformed", create, createBody, http.StatusServiceUnavailable, 0, 0},
		{"create-case-alias-both", create, `{"Cwd":"/repo","input":[{"type":"text","text":"go"}]}`, http.StatusConflict, 0, 0},
		{"create-case-alias-unique", create, `{"Cwd":"/repo","input":[{"type":"text","text":"go"}]}`, http.StatusOK, 1, 0},
		{"create-unexhausted-pagination", create, createBody, http.StatusServiceUnavailable, 0, 0},
		{"approval-malformed", approve, approveBody, http.StatusServiceUnavailable, 0, 0},
		{"approval-429", approve, approveBody, http.StatusServiceUnavailable, 0, 0},
		{"control-git-both", checkout, pathBody, http.StatusConflict, 0, 0},
		{"control-git-unique", checkout, pathBody, http.StatusOK, 1, 0},
		{"control-turn-explicit", turn + "?node=node-b", turnBody, http.StatusOK, 0, 1},
		{"control-turn-unique", turn, turnBody, http.StatusOK, 1, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, tr, _ := buildReview23R3Hub(t, false)
			var a, b, readsB atomic.Int32
			mk := func(isB bool) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodPost {
						if isB {
							b.Add(1)
						} else {
							a.Add(1)
						}
						if strings.HasPrefix(tc.name, "git-case-alias") {
							var req struct {
								RepoPath string `json:"repoPath"`
							}
							if json.NewDecoder(r.Body).Decode(&req) != nil || req.RepoPath != "/repo" {
								t.Errorf("proxy typed decoding failed")
							}
						}
						_, _ = io.WriteString(w, `{"ok":true}`)
						return
					}
					if isB {
						readsB.Add(1)
						switch tc.name {
						case "git-401", "create-401":
							if r.URL.Path == "/gateway/projects" {
								http.Error(w, "unauthorized", http.StatusUnauthorized)
								return
							}
							_, _ = io.WriteString(w, `{"threads":[]}`)
							return
						case "git-unparseable", "approval-malformed", "create-malformed":
							_, _ = io.WriteString(w, `<html>gateway proxy error</html>`)
							return
						case "create-unexhausted-pagination":
							if r.URL.Path == "/gateway/projects" {
								_, _ = io.WriteString(w, "[]")
								return
							}
							_, _ = io.WriteString(w, `{"threads":[{"id":"other","cwd":"/elsewhere"}],"nextCursor":"loop-cursor"}`)
							return
						case "turn-detail-200-html":
							if r.URL.Path == create {
								_, _ = io.WriteString(w, `{"threads":[]}`)
								return
							}
							_, _ = io.WriteString(w, `<html>gateway proxy error</html>`)
							return
						case "turn-429", "turn-other-failure", "approval-429", "control-turn-unique":
							if r.URL.Path == create {
								if tc.name == "control-turn-unique" {
									_, _ = io.WriteString(w, `{"threads":[]}`)
									return
								}
								if tc.name == "approval-429" {
									_, _ = io.WriteString(w, `{"threads":[{"id":"same","hasPendingApproval":true}]}`)
									return
								}
								_, _ = io.WriteString(w, `{"threads":[{"id":"other"}],"nextCursor":"next"}`)
								return
							}
							if tc.name == "control-turn-unique" {
								http.NotFound(w, r)
								return
							}
							if tc.name == "turn-other-failure" {
								http.Error(w, `{"error":"codex_rpc_error","message":"helper executable not found"}`, http.StatusBadGateway)
								return
							}
							http.Error(w, "busy", http.StatusTooManyRequests)
							return
						case "control-git-unique", "git-case-alias-unique", "create-case-alias-unique":
							if r.URL.Path == "/gateway/projects" {
								_, _ = io.WriteString(w, "[]")
								return
							}
							_, _ = io.WriteString(w, `{"threads":[]}`)
							return
						}
					}
					switch r.URL.Path {
					case "/gateway/projects":
						_, _ = io.WriteString(w, `[{"id":"p","path":"/repo"}]`)
					case create:
						_, _ = io.WriteString(w, `{"threads":[{"id":"same","cwd":"/repo","hasPendingApproval":true}]}`)
					case create + "/same":
						_, _ = io.WriteString(w, `{"thread":{"id":"same","pendingApprovals":[{"approvalKey":"ak","threadId":"same"}]}}`)
					default:
						http.NotFound(w, r)
					}
				}
			}
			tr.register(review23R3HostB, mk(true))
			w := execReview23R3Req(h.WrapHandler(mk(false)), http.MethodPost, tc.path, tc.body, "application/json")
			if w.Code != tc.wantStatus || a.Load() != tc.wantA || b.Load() != tc.wantB {
				t.Fatalf("%s: HTTP %d (want %d), readsB=%d, writes A=%d (want %d), B=%d (want %d), body=%s",
					tc.name, w.Code, tc.wantStatus, readsB.Load(), a.Load(), tc.wantA, b.Load(), tc.wantB, w.Body.String())
			}
		})
	}
}

func TestReview24R4_F02_ProofAfterNodeReplacement(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
	}{
		{"git", "/gateway/git/checkout", `{"repoPath":"/repo","branch":"feat"}`},
		{"turn", "/gateway/codex/threads/same/turns", `{"input":[{"type":"text","text":"go"}]}`},
		{"create", "/gateway/codex/threads", `{"cwd":"/repo","input":[{"type":"text","text":"go"}]}`},
		{"approval", "/gateway/codex/approvals/ak", `{"decision":"accept"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, tr, b := buildReview23R3Hub(t, false)
			const cHost = "192.168.250.52:58900"
			var bReads, cReads, bWrites, cWrites, localWrites atomic.Int32

			tr.register(cHost, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					cWrites.Add(1)
					_, _ = io.WriteString(w, `{"ok":true}`)
					return
				}
				cReads.Add(1)
				if r.URL.Path == "/gateway/projects" {
					_, _ = io.WriteString(w, "[]")
					return
				}
				if r.URL.Path == "/gateway/codex/threads" {
					_, _ = io.WriteString(w, `{"threads":[]}`)
					return
				}
				http.NotFound(w, r)
			}))

			var replaced atomic.Bool
			tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					bWrites.Add(1)
					_, _ = io.WriteString(w, `{"ok":true}`)
					return
				}
				bReads.Add(1)
				if replaced.CompareAndSwap(false, true) {
					replacement := b
					replacement.BaseURL = "http://" + cHost
					replacement.Token = "fake-only-replacement"
					replacement.Name = "NodeC"
					if _, err := h.Store().UpsertNode(replacement); err != nil {
						t.Errorf("UpsertNode replacement: %v", err)
						http.Error(w, "upsert failed", http.StatusInternalServerError)
						return
					}
				}
				switch r.URL.Path {
				case "/gateway/projects":
					_, _ = io.WriteString(w, `[{"id":"p","path":"/repo"}]`)
				case "/gateway/codex/threads":
					_, _ = io.WriteString(w, `{"threads":[{"id":"same","cwd":"/repo","hasPendingApproval":true}]}`)
				case "/gateway/codex/threads/same":
					_, _ = io.WriteString(w, `{"thread":{"id":"same","cwd":"/repo","pendingApprovals":[{"approvalKey":"ak","threadId":"same"}]}}`)
				default:
					http.NotFound(w, r)
				}
			}))

			local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					localWrites.Add(1)
					t.Errorf("unexpected local write")
					return
				}
				switch r.URL.Path {
				case "/gateway/projects":
					_, _ = io.WriteString(w, "[]")
				case "/gateway/codex/threads":
					_, _ = io.WriteString(w, `{"threads":[]}`)
				default:
					http.NotFound(w, r)
				}
			})

			w := execReview23R3Req(h.WrapHandler(local), http.MethodPost, tc.path, tc.body, "application/json")
			if bReads.Load() == 0 || bWrites.Load() > 0 || cWrites.Load() > 0 || localWrites.Load() > 0 || w.Code < 400 {
				t.Fatalf("%s: HTTP %d, old B reads=%d writes=%d, replacement C reads=%d writes=%d, localWrites=%d, body=%s",
					tc.name, w.Code, bReads.Load(), bWrites.Load(), cReads.Load(), cWrites.Load(), localWrites.Load(), w.Body.String())
			}
			// Ensure stale observations from old B were not poisoned into Hub caches under node-b (now C).
			if owners := h.lookupWorkspaceNodes("/repo"); len(owners) != 0 {
				t.Fatalf("%s: expected stale workspaceIndex to stay clean after node replacement, got %v", tc.name, owners)
			}
			if owners := h.lookupCascadeNodes("cx_same"); len(owners) != 0 {
				t.Fatalf("%s: expected stale cascadeIndex to stay clean after node replacement, got %v", tc.name, owners)
			}
		})
	}
}

func TestReview24R4_F03_HubEventRelayNormalizesSourceNodeURL(t *testing.T) {
	capSender := &review23PushCaptureSender{}
	n := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, capSender)
	n.SetGatewayIdentity("gw-hub", "Hub")

	t.Setenv("HOME", t.TempDir())
	h, err := NewHub(Options{
		HubID:            "r4-hub",
		HubName:          "NodeA",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "r4-secret",
		DisableDiscovery: true,
		Notifier:         n,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	t.Cleanup(h.Stop)

	nodeB, err := h.Store().UpsertNode(NodeConfig{
		ID:             "node-b",
		Name:           "NodeB",
		BaseURL:        "http://" + review23R3HostB,
		Token:          "tok-r4-b",
		EnabledEngines: []string{"antigravity", "chatgpt"},
		Static:         true,
		Enabled:        true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	handler := h.WrapHandler(http.NotFoundHandler())
	urls := []struct {
		id     string
		rawURL string
	}{
		{"ev-1", "/chatgpt?thread=shared&gw=child"},
		{"ev-2", "/chatgpt?thread=shared&node=local&gw=child"},
		{"ev-3", "/chatgpt?thread=shared&gw=child&node=node-a"},
		{"ev-4", "/chatgpt?thread=shared&gw=child&mgy_node=node-a&mgy%5Fnode=node-z"},
	}

	spoofRaw, _ := json.Marshal(NodeEventPayload{
		Type:      "push",
		NodeID:    "node-a",
		NodeName:  nodeB.Name,
		CascadeID: "cx_shared",
		EventID:   "ev-spoof",
		Category:  "antigravity_action",
		Title:     "Approve",
		Body:      "run",
		URL:       "/chatgpt?thread=shared&node=node-a&gw=child",
	})
	spoofReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(string(spoofRaw)))
	spoofReq.Header.Set(HeaderHubToken, nodeB.Token)
	spoofRec := httptest.NewRecorder()
	handler.ServeHTTP(spoofRec, spoofReq)
	if spoofRec.Code != http.StatusForbidden {
		t.Fatalf("spoofed NodeID: expected 403, got %d", spoofRec.Code)
	}

	for _, item := range urls {
		raw, _ := json.Marshal(NodeEventPayload{
			Type:      "push",
			NodeID:    nodeB.ID,
			NodeName:  nodeB.Name,
			CascadeID: "cx_shared",
			EventID:   item.id,
			Category:  "antigravity_action",
			Title:     "Approve",
			Body:      "run",
			URL:       item.rawURL,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(string(raw)))
		req.Header.Set(HeaderHubToken, nodeB.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", item.id, rec.Code)
		}
	}

	deadline := time.Now().Add(time.Second)
	for len(capSender.Snapshot()) < len(urls) && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	got := capSender.Snapshot()
	if len(got) != len(urls) {
		t.Fatalf("captured %d pushes, want %d", len(got), len(urls))
	}
	for _, p := range got {
		if p.SourceNodeID != "node-b" || p.GatewayID != "gw-hub" {
			t.Fatalf("unexpected source/gw: %+v", p)
		}
		u, err := url.Parse(p.URL)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", p.URL, err)
		}
		q := u.Query()
		if q.Get("node") != "node-b" || q.Get("gw") != "gw-hub" || q.Get("mgy_node") != "" || q.Get("nodeId") != "" {
			t.Fatalf("event %s URL not canonicalized to node-b/gw-hub: %q", p.EventID, p.URL)
		}
	}
}

func TestReview24R4_F02_DownstreamHandleGitExtraRejectsConflicts(t *testing.T) {
	p := new(proxy.Proxy)
	for _, tc := range []struct {
		name string
		path string
		body string
	}{
		{"duplicate-case-repopath", "/gateway/git/checkout", `{"repoPath":"/tmp/a","RepoPath":"/tmp/b","branch":"feat"}`},
		{"encoded-node-hint-conflict", "/gateway/git/checkout?node=local", `{"repoPath":"/tmp/a","workspaceUri":"file:///tmp/a?mgy%5Fnode=node-b","branch":"feat"}`},
		{"conflicting-repo-and-workspace", "/gateway/git/checkout", `{"repoPath":"/tmp/a","workspaceUri":"file:///tmp/b","branch":"feat"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			p.HandleGitExtra(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: got HTTP %d (body=%s), want 400", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}
