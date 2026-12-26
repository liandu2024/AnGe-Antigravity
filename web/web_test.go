package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func findNodeBinary(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("node"); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		pattern := filepath.Join(home, ".local", "share", "node", "node-*", "bin", "node")
		if matches, _ := filepath.Glob(pattern); len(matches) > 0 {
			if p, err := exec.LookPath(matches[len(matches)-1]); err == nil {
				return p
			}
		}
	}
	t.Skip("node binary not found in PATH")
	return ""
}

func TestWebFrontendNodeSuites(t *testing.T) {
	nodeBin := findNodeBinary(t)
	suites := []string{
		"desktop_drafts_p0_test.mjs",
		"chatgpt_workbench_test.mjs",
		"media_render_test.mjs",
	}
	cmd := exec.Command(nodeBin, append([]string{"--test"}, suites...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node --test failed: %v\n%s", err, string(out))
	}
}
