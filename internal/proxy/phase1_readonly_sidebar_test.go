package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHandleListLocalDirs_IncludeFilesAndSecurityFiltering(t *testing.T) {
	home := setupCloneTestEnv(t)
	outsideDir := t.TempDir()
	outsideSecret := filepath.Join(outsideDir, "outside.txt")
	if err := os.WriteFile(outsideSecret, []byte("outside-secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	wsDir := filepath.Join(home, "Projects", "demo-repo")
	subDir := filepath.Join(wsDir, "pkg")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Regular safe files (out of alphabetical order to verify sorting)
	mustWrite := func(rel string, data []byte) {
		t.Helper()
		full := filepath.Join(wsDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("zeta.go", []byte("package main\n"))
	mustWrite("Alpha.PNG", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	mustWrite("README.md", []byte("# Demo\n"))
	mustWrite(".gitignore", []byte("dist/\n"))
	mustWrite("pkg/nested.go", []byte("package pkg\n")) // nested file must NOT appear in direct child list

	// Sensitive files that MUST be filtered out even when showHidden=true
	mustWrite(".env", []byte("API_KEY=secret\n"))
	mustWrite(".env.production", []byte("DB_PASS=secret\n"))
	mustWrite("id_rsa", []byte("ssh-private-key\n"))
	mustWrite("deck.key", []byte("-----BEGIN PRIVATE KEY-----\nMIIB...\n"))

	// Symlink escaping workspace root -> MUST be skipped
	escapeLink := filepath.Join(wsDir, "escape-link.txt")
	_ = os.Symlink(outsideSecret, escapeLink)

	p := &Proxy{}

	// 1) Default (no includeFiles) & includeFiles=0 -> "files" key completely omitted
	for _, suffix := range []string{"", "&includeFiles=0"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?path="+wsDir+suffix, nil)
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET dirs (%s) status=%d body=%s", suffix, rec.Code, rec.Body.String())
		}
		var rawMap map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &rawMap); err != nil {
			t.Fatal(err)
		}
		if _, exists := rawMap["files"]; exists {
			t.Fatalf("default / includeFiles=0 must NOT emit 'files' field, got: %s", rec.Body.String())
		}
	}

	// 2) includeFiles=1 (showHidden=false by default) -> sorted safe visible files only
	recVis := httptest.NewRecorder()
	p.ServeHTTP(recVis, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?path="+wsDir+"&includeFiles=1", nil))
	if recVis.Code != http.StatusOK {
		t.Fatalf("includeFiles=1 status=%d body=%s", recVis.Code, recVis.Body.String())
	}
	var visResp LocalDirsResponse
	if err := json.Unmarshal(recVis.Body.Bytes(), &visResp); err != nil {
		t.Fatal(err)
	}
	if visResp.Files == nil {
		t.Fatal("expected non-nil files slice when includeFiles=1")
	}
	gotNames := make([]string, 0, len(*visResp.Files))
	for _, f := range *visResp.Files {
		gotNames = append(gotNames, f.Name)
	}
	wantNames := []string{"Alpha.PNG", "README.md", "zeta.go"}
	if strings.Join(gotNames, ",") != strings.Join(wantNames, ",") {
		t.Fatalf("visible files mismatch: got %v, want %v", gotNames, wantNames)
	}
	alpha := (*visResp.Files)[0]
	if !alpha.IsImage || alpha.Ext != ".png" || alpha.Size != 8 {
		t.Fatalf("Alpha.PNG metadata mismatch: %+v", alpha)
	}
	if (*visResp.Files)[1].IsImage || (*visResp.Files)[2].IsImage {
		t.Fatalf("non-image files marked IsImage=true: %+v", *visResp.Files)
	}

	// 3) includeFiles=true & showHidden=true -> reveals .gitignore, still blocks .env*, id_rsa, PEM .key, and symlink escape
	recHid := httptest.NewRecorder()
	p.ServeHTTP(recHid, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?path="+wsDir+"&includeFiles=true&showHidden=true", nil))
	if recHid.Code != http.StatusOK {
		t.Fatalf("includeFiles=true&showHidden=true status=%d", recHid.Code)
	}
	var hidResp LocalDirsResponse
	if err := json.Unmarshal(recHid.Body.Bytes(), &hidResp); err != nil {
		t.Fatal(err)
	}
	hidNames := make([]string, 0, len(*hidResp.Files))
	for _, f := range *hidResp.Files {
		hidNames = append(hidNames, f.Name)
	}
	wantHid := []string{".gitignore", "Alpha.PNG", "README.md", "zeta.go"}
	if strings.Join(hidNames, ",") != strings.Join(wantHid, ",") {
		t.Fatalf("showHidden=true files mismatch (must exclude .env, id_rsa, PEM .key, symlink escape): got %v, want %v", hidNames, wantHid)
	}

	// 4) Over 500 files -> capped at 500 with filesTruncated=true
	bulkDir := filepath.Join(home, "Projects", "bulk-files")
	if err := os.MkdirAll(bulkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 510; i++ {
		name := fmt.Sprintf("f_%03d.txt", i)
		if err := os.WriteFile(filepath.Join(bulkDir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	recBulk := httptest.NewRecorder()
	p.ServeHTTP(recBulk, httptest.NewRequest(http.MethodGet, "/gateway/fs/dirs?path="+bulkDir+"&includeFiles=1", nil))
	var bulkResp LocalDirsResponse
	if err := json.Unmarshal(recBulk.Body.Bytes(), &bulkResp); err != nil {
		t.Fatal(err)
	}
	if bulkResp.Files == nil || len(*bulkResp.Files) != maxListedLocalFileEntry || !bulkResp.FilesTruncated {
		t.Fatalf("expected %d files with filesTruncated=true, got len=%d truncated=%v",
			maxListedLocalFileEntry, len(*bulkResp.Files), bulkResp.FilesTruncated)
	}
}

func TestHandleGitDiff_CodexZeroUpstreamAndSecurityGuards(t *testing.T) {
	requireGit(t)
	home := setupCloneTestEnv(t)
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	_ = os.WriteFile(outsideFile, []byte("top-secret\n"), 0o644)

	repoDir := filepath.Join(home, "Projects", "codex-git-diff")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}

	runGitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	if err := exec.Command("git", "init", "-b", "main", repoDir).Run(); err != nil {
		runGitCmd("init")
		runGitCmd("checkout", "-b", "main")
	}
	writeTestFile(t, repoDir, "hello.go", "package main\n\nfunc hello() string {\n\treturn \"v1\"\n}\n")
	writeTestFile(t, repoDir, "staged.go", "package main\n\nvar x = 1\n")
	writeTestFile(t, repoDir, "logo.png", string([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x01}))
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "initial")

	// Modify hello.go (unstaged: 1 deletion, 2 additions)
	writeTestFile(t, repoDir, "hello.go", "package main\n\nfunc hello() string {\n\tmsg := \"v2\"\n\treturn msg\n}\n")
	// Modify and stage staged.go (1 deletion, 1 addition)
	writeTestFile(t, repoDir, "staged.go", "package main\n\nvar x = 2\n")
	runGitCmd("add", "staged.go")
	// Modify binary tracked logo.png
	writeTestFile(t, repoDir, "logo.png", string([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x02, 0x03}))
	// Add untracked UTF-8 text file
	writeTestFile(t, repoDir, "notes/todo.md", "# Phase 1\n- item A\n- item B\n")
	// Add untracked >256KiB CJK text file to verify 256KiB truncation + UTF-8 boundary safety
	hugeContent := strings.Repeat("中文行内容测试1234567890\n", 16000) // ~560 KiB
	writeTestFile(t, repoDir, "huge.txt", hugeContent)
	// Add sensitive files & symlinks inside repo
	writeTestFile(t, repoDir, ".env", "SECRET=1\n")
	writeTestFile(t, repoDir, "id_rsa", "PRIVATE\n")
	writeTestFile(t, repoDir, " leaked.key", "-----BEGIN RSA PRIVATE KEY-----\nabc\n")
	writeTestFile(t, repoDir, "tls-custom.key", "-----BEGIN PRIVATE KEY-----\nabc\n")
	_ = os.Symlink(outsideFile, filepath.Join(repoDir, "ext-link.txt"))
	_ = os.Symlink(filepath.Join(repoDir, "hello.go"), filepath.Join(repoDir, "in-link.go"))

	// Pure Codex mode: zero Antigravity upstream configured on Proxy!
	p := &Proxy{}
	if port, _ := p.ActiveUpstream(); port != 0 {
		t.Fatalf("expected zero upstream port, got %d", port)
	}

	callDiff := func(payload map[string]interface{}) (*httptest.ResponseRecorder, GitDiffResponse) {
		t.Helper()
		b, _ := json.Marshal(payload)
		rec := postJSON(t, p.HandleGitDiff, "/gateway/git/diff", string(b))
		var parsed GitDiffResponse
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
				t.Fatalf("unmarshal GitDiffResponse: %v (body=%s)", err, rec.Body.String())
			}
		}
		return rec, parsed
	}

	// 1) Unstaged modified diff via cwd
	rec1, d1 := callDiff(map[string]interface{}{
		"cwd":    repoDir,
		"path":   "hello.go",
		"staged": false,
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("unstaged diff failed: %d %s", rec1.Code, rec1.Body.String())
	}
	if d1.Path != "hello.go" || d1.Branch != "main" || d1.Staged || d1.Binary || d1.Untracked || d1.Truncated {
		t.Fatalf("unexpected unstaged diff flags: %+v", d1)
	}
	if d1.Additions != 2 || d1.Deletions != 1 || !strings.Contains(d1.Diff, "+	msg := \"v2\"") {
		t.Fatalf("unexpected unstaged diff counts/content: additions=%d deletions=%d diff=%s", d1.Additions, d1.Deletions, d1.Diff)
	}

	// 2) Staged diff via workspaceUri
	rec2, d2 := callDiff(map[string]interface{}{
		"workspaceUri": localPathToFileURI(repoDir),
		"path":         "staged.go",
		"staged":       true,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("staged diff failed: %d %s", rec2.Code, rec2.Body.String())
	}
	if !d2.Staged || d2.Additions != 1 || d2.Deletions != 1 || !strings.Contains(d2.Diff, "+var x = 2") {
		t.Fatalf("unexpected staged diff: %+v", d2)
	}

	// 3) Untracked safe text file
	rec3, d3 := callDiff(map[string]interface{}{
		"cwd":  repoDir,
		"path": "notes/todo.md",
	})
	if rec3.Code != http.StatusOK {
		t.Fatalf("untracked diff failed: %d %s", rec3.Code, rec3.Body.String())
	}
	if !d3.Untracked || d3.Binary || d3.Additions != 3 || d3.Deletions != 0 || !strings.Contains(d3.Diff, "+# Phase 1") {
		t.Fatalf("unexpected untracked diff: %+v", d3)
	}

	// 4) Binary modified file -> binary: true
	rec4, d4 := callDiff(map[string]interface{}{
		"cwd":  repoDir,
		"path": "logo.png",
	})
	if rec4.Code != http.StatusOK || !d4.Binary {
		t.Fatalf("expected binary=true for logo.png, code=%d resp=%+v", rec4.Code, d4)
	}

	// 5) >256KiB diff truncation + valid UTF-8 guarantee
	rec5, d5 := callDiff(map[string]interface{}{
		"cwd":  repoDir,
		"path": "huge.txt",
	})
	if rec5.Code != http.StatusOK || !d5.Truncated || len(d5.Diff) > gitDiffMaxBytes || !utf8.ValidString(d5.Diff) {
		t.Fatalf("expected truncated<=256KiB valid UTF-8 diff, code=%d truncated=%v len=%d validUTF8=%v",
			rec5.Code, d5.Truncated, len(d5.Diff), utf8.ValidString(d5.Diff))
	}

	// 6) Reject path traversal, absolute paths, .git/, flag injection, and conflicting cwd/workspaceUri with 400
	otherDir := filepath.Join(home, "Projects", "other")
	_ = os.MkdirAll(otherDir, 0o755)
	for _, bad := range []map[string]interface{}{
		{"cwd": repoDir, "path": "../outside.txt"},
		{"cwd": repoDir, "path": "notes/../../outside.txt"},
		{"cwd": repoDir, "path": "/etc/passwd"},
		{"cwd": repoDir, "path": ".git/config"},
		{"cwd": repoDir, "path": "sub/.git/HEAD"},
		{"cwd": repoDir, "path": "--cached"},
		{"cwd": repoDir, "path": "-p"},
		{"cwd": repoDir, "path": ""},
		{"cwd": repoDir, "workspaceUri": localPathToFileURI(otherDir), "path": "hello.go"},
	} {
		recBad, _ := callDiff(bad)
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for bad request %+v, got %d: %s", bad, recBad.Code, recBad.Body.String())
		}
	}

	// 7) Reject sensitive files (.env, id_rsa, private .key) and symlinks with 403
	for _, restricted := range []string{".env", "id_rsa", "tls-custom.key", "ext-link.txt", "in-link.go"} {
		recRes, _ := callDiff(map[string]interface{}{
			"cwd":  repoDir,
			"path": restricted,
		})
		if recRes.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for restricted path %q, got %d: %s", restricted, recRes.Code, recRes.Body.String())
		}
	}
}
