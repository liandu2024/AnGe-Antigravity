package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

var fakeLSPipePortSeq atomic.Int32

type memFakeTCPListener struct {
	addr   *net.TCPAddr
	connCh chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newMemFakeTCPListener(port int) *memFakeTCPListener {
	return &memFakeTCPListener{
		addr:   &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: port},
		connCh: make(chan net.Conn, 32),
		closed: make(chan struct{}),
	}
}

func (l *memFakeTCPListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connCh:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memFakeTCPListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memFakeTCPListener) Addr() net.Addr { return l.addr }

func (l *memFakeTCPListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.connCh <- c2:
		return c1, nil
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		_ = c1.Close()
		_ = c2.Close()
		return nil, ctx.Err()
	}
}

func startFakeTLSUpstream(t *testing.T, handler http.HandlerFunc) (int, *http.Client, *http.Transport) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	var memLn *memFakeTCPListener
	if err != nil {
		if !errors.Is(err, syscall.EPERM) {
			t.Fatalf("listen fake LS: %v", err)
		}
		port := 45000 + int(fakeLSPipePortSeq.Add(1)%10000)
		memLn = newMemFakeTCPListener(port)
		ln = memLn
	}
	srv := &httptest.Server{
		Listener: ln,
		Config:   &http.Server{Handler: handler},
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	baseClient := srv.Client()
	tr, _ := baseClient.Transport.(*http.Transport)
	if tr != nil {
		tr = tr.Clone()
	} else {
		tr = &http.Transport{}
	}
	if memLn != nil {
		tr.DialContext = memLn.DialContext
	}
	client := &http.Client{Transport: tr}
	return ln.Addr().(*net.TCPAddr).Port, client, tr
}

// 以下辅助函数被本文件和后续的 handler 测试共用。
func newFakeLSProxy(t *testing.T, handler http.HandlerFunc) *Proxy {
	t.Helper()
	return newFakeLSProxyWithMediumTimeout(t, 0, handler)
}

// newFakeLSProxyWithMediumTimeout finishes configuring distinct short/medium/long/stream HTTP clients
// BEFORE SetTestUpstream launches background warm-up goroutines (warmSlashCommands, refreshLiveModels).
func newFakeLSProxyWithMediumTimeout(t *testing.T, mediumTimeout time.Duration, handler http.HandlerFunc) *Proxy {
	t.Helper()
	port, client, tr := startFakeTLSUpstream(t, handler)
	medium := client
	if mediumTimeout > 0 {
		medium = &http.Client{
			Transport: tr,
			Timeout:   mediumTimeout,
		}
	}
	p := &Proxy{
		transport:    tr,
		shortClient:  &http.Client{Transport: tr},
		mediumClient: medium,
		longClient:   &http.Client{Transport: tr},
		streamClient: &http.Client{Transport: tr},
	}
	p.SetTestUpstream(port, "test-token")
	return p
}

func postJSON(t *testing.T, h http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

// fakeLSWithWorkspace answers GetAllCascadeTrajectories with one cascade bound to dir.

func fakeLSWithWorkspace(t *testing.T, cascadeID, dirURI string) *Proxy {
	return newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"trajectorySummaries": map[string]interface{}{
				cascadeID: map[string]interface{}{
					"workspaces": []map[string]interface{}{{"workspaceFolderAbsoluteUri": dirURI}},
				},
			},
		})
	})
}

func TestHandleGitStatusAndCommit_EndToEnd(t *testing.T) {
	root := newTestRepo(t)
	writeTestFile(t, root, "a.txt", "changed\n")
	writeTestFile(t, root, "new.txt", "n\n")
	p := fakeLSWithWorkspace(t, "casc-1", "file://"+root)

	w := postJSON(t, p.HandleGitStatus, "/gateway/git/status", `{"cascadeId":"casc-1"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	var st GitStatusResponse
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Branch != "main" || len(st.Files) != 2 || st.Clean {
		t.Fatalf("unexpected status: %+v", st)
	}

	// 非法路径被拒
	w = postJSON(t, p.HandleGitCommit, "/gateway/git/commit", `{"cascadeId":"casc-1","message":"m","paths":["--all"]}`)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad path => %d %s", w.Code, w.Body.String())
	}

	w = postJSON(t, p.HandleGitCommit, "/gateway/git/commit", `{"cascadeId":"casc-1","message":"feat: add","paths":["new.txt"]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", w.Code, w.Body.String())
	}
	var cr GitCommitResponse
	_ = json.Unmarshal(w.Body.Bytes(), &cr)
	if !cr.Committed || cr.CommitID == "" || cr.Pushed {
		t.Fatalf("unexpected commit result: %+v", cr)
	}

	// 带 push 但没有 remote：提交成功，pushError 非空，HTTP 仍是 200 以便客户端提供重试
	w = postJSON(t, p.HandleGitCommit, "/gateway/git/commit", `{"cascadeId":"casc-1","message":"fix: a","push":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("commit+push: %d %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &cr)
	if !cr.Committed || cr.Pushed || cr.PushError == "" {
		t.Fatalf("push failure must be reported separately: %+v", cr)
	}
	if st2, _ := gitStatus(context.Background(), root); !st2.Clean {
		t.Fatalf("tree should be clean after commits: %+v", st2.Files)
	}
}

func TestHandleGit_NotARepoAndPureChat(t *testing.T) {
	requireGit(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", "/")
	plain := t.TempDir()
	p := fakeLSWithWorkspace(t, "casc-2", "file://"+plain)
	if w := postJSON(t, p.HandleGitStatus, "/x", `{"cascadeId":"casc-2"}`); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("non-repo => %d %s", w.Code, w.Body.String())
	}
	// 会话不存在 / 没有工作区（纯对话）
	if w := postJSON(t, p.HandleGitStatus, "/x", `{"cascadeId":"unknown"}`); w.Code == http.StatusOK {
		t.Errorf("unknown cascade must not succeed")
	}
}

func TestHandleGitStatus_WithGitHubPullRequests(t *testing.T) {
	root := newTestRepo(t)
	prCalls := 0
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"casc-pr": map[string]interface{}{
						"workspaces": []map[string]interface{}{{"workspaceFolderAbsoluteUri": localPathToFileURI(root)}},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetGitHubPullRequests"):
			prCalls++
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"workspaces": []map[string]interface{}{
					{
						"workspaceUri": localPathToFileURI(root),
						"target": map[string]interface{}{
							"host":   "github.com",
							"owner":  "example-org",
							"repo":   "antigravity-mobile",
							"branch": "main",
						},
						"pullRequests": []map[string]interface{}{
							{
								"ref": map[string]interface{}{
									"host":   "github.com",
									"owner":  "example-org",
									"repo":   "antigravity-mobile",
									"number": 42,
								},
								"url":         "https://github.com/example-org/antigravity-mobile/pull/42",
								"title":       "feat: support Antigravity 2.30.0 RPCs",
								"state":       "GITHUB_PULL_REQUEST_STATE_OPEN",
								"authorLogin": "hal9000",
								"headRefName": "feat/2.30",
								"baseRefName": "main",
							},
							{
								"ref": map[string]interface{}{
									"number": 41,
								},
								"url":   "https://github.com/example-org/antigravity-mobile/pull/41",
								"title": "wip: draft pr",
								"state": 2,
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	w := postJSON(t, p.HandleGitStatus, "/gateway/git/status", `{"cascadeId":"casc-pr"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	var st GitStatusResponse
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.GitHubTarget == nil || st.GitHubTarget.Owner != "example-org" || st.GitHubTarget.Repo != "antigravity-mobile" {
		t.Fatalf("unexpected githubTarget: %+v", st.GitHubTarget)
	}
	if len(st.PullRequests) != 2 {
		t.Fatalf("expected 2 PRs, got %+v", st.PullRequests)
	}
	if st.PullRequests[0].Number != 42 || st.PullRequests[0].State != "OPEN" || st.PullRequests[0].HeadRefName != "feat/2.30" {
		t.Fatalf("unexpected first PR: %+v", st.PullRequests[0])
	}
	if st.PullRequests[1].Number != 41 || st.PullRequests[1].State != "DRAFT" {
		t.Fatalf("unexpected second PR: %+v", st.PullRequests[1])
	}

	// Second call within TTL should hit cache
	_ = postJSON(t, p.HandleGitStatus, "/gateway/git/status", `{"cascadeId":"casc-pr"}`)
	if prCalls != 1 {
		t.Fatalf("expected 1 upstream GetGitHubPullRequests call due to cache, got %d", prCalls)
	}
}
