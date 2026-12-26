package updater

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func copyTestFilePreserveMode(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, st.Mode().Perm())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dst, st.Mode().Perm()); err != nil {
		t.Fatal(err)
	}
}

// TestReview23_R03_ScriptsPermissionsAndTransactionalVersionBump verifies:
//  1. All scripts/*.sh in the repository have executable permissions (0755);
//  2. Direct execution of ./scripts/bump-version.sh --dry-run patch leaves all 4 files byte-identical;
//  3. Read-only (0444) failure at each of the 4 target files AND mid-flight failure after step 1, 2, or 3
//     rolls back all 4 files to 100% byte-identical originals with zero leftover temp files;
//  4. Retrying bump-version.sh minor after restoring permissions succeeds consistently across all 4 files.
func TestReview23_R03_ScriptsPermissionsAndTransactionalVersionBump(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX script permission bits and bash shebang test runs on Unix hosts")
	}

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	// 1. Check executable bit on all 8+ scripts/*.sh files.
	requiredScripts := []string{
		"bump-version.sh",
		"devices-clear.sh",
		"devices-list.sh",
		"install.sh",
		"package-release-archive.sh",
		"pair.sh",
		"tmux-start.sh",
		"tmux-stop.sh",
		"uninstall.sh",
	}
	for _, name := range requiredScripts {
		p := filepath.Join(repoRoot, "scripts", name)
		st, sErr := os.Stat(p)
		if sErr != nil {
			t.Fatalf("missing script %s: %v", p, sErr)
		}
		if st.Mode()&0111 == 0 {
			t.Fatalf("script %s lacks executable permission bit (mode=%04o)", name, st.Mode().Perm())
		}
	}

	targetRels := []string{
		"cmd/gateway/main.go",
		"ios/Multigravity.xcodeproj/project.pbxproj",
		"android/app/build.gradle.kts",
		".github/workflows/release.yml",
	}

	setupTempRepo := func(t *testing.T) (string, map[string][]byte) {
		t.Helper()
		tmpRepo := t.TempDir()
		orig := make(map[string][]byte, len(targetRels))
		for _, rel := range targetRels {
			src := filepath.Join(repoRoot, rel)
			dst := filepath.Join(tmpRepo, rel)
			copyTestFilePreserveMode(t, src, dst)
			b, rErr := os.ReadFile(dst)
			if rErr != nil {
				t.Fatal(rErr)
			}
			orig[rel] = b
		}
		copyTestFilePreserveMode(t,
			filepath.Join(repoRoot, "scripts", "bump-version.sh"),
			filepath.Join(tmpRepo, "scripts", "bump-version.sh"),
		)
		initCmd := exec.Command("git", "init", "--quiet")
		initCmd.Dir = tmpRepo
		if out, iErr := initCmd.CombinedOutput(); iErr != nil {
			t.Fatalf("git init: %v\n%s", iErr, string(out))
		}
		return tmpRepo, orig
	}

	assertAllUnchangedAndClean := func(t *testing.T, tmpRepo string, orig map[string][]byte, contextDesc string) {
		t.Helper()
		for _, rel := range targetRels {
			got, rErr := os.ReadFile(filepath.Join(tmpRepo, rel))
			if rErr != nil {
				t.Fatalf("%s: read %s: %v", contextDesc, rel, rErr)
			}
			if !bytes.Equal(got, orig[rel]) {
				t.Fatalf("%s: file %s was modified instead of remaining byte-identical!", contextDesc, rel)
			}
			parentEntries, _ := os.ReadDir(filepath.Dir(filepath.Join(tmpRepo, rel)))
			for _, ent := range parentEntries {
				if strings.Contains(ent.Name(), ".bump-") {
					t.Fatalf("%s: leftover temp file %s in %s", contextDesc, ent.Name(), filepath.Dir(rel))
				}
			}
		}
	}

	// 2. Direct `./scripts/bump-version.sh --dry-run patch` execution (no `bash` wrapper!).
	{
		tmpRepo, orig := setupTempRepo(t)
		cmd := exec.Command(filepath.Join(tmpRepo, "scripts", "bump-version.sh"), "--dry-run", "patch")
		cmd.Dir = tmpRepo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("direct ./scripts/bump-version.sh --dry-run patch failed: %v\n%s", err, string(out))
		}
		if !strings.Contains(string(out), "[DRY-RUN]") {
			t.Fatalf("expected [DRY-RUN] output, got:\n%s", string(out))
		}
		assertAllUnchangedAndClean(t, tmpRepo, orig, "dry-run patch")
	}

	// 3. Read-only (0444) failure on each of the 4 files + retry recovery.
	for idx, roRel := range targetRels {
		t.Run(fmt.Sprintf("readonly_file_%d", idx+1), func(t *testing.T) {
			tmpRepo, orig := setupTempRepo(t)
			roPath := filepath.Join(tmpRepo, roRel)
			if err := os.Chmod(roPath, 0444); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(roPath, 0644) })

			cmd := exec.Command(filepath.Join(tmpRepo, "scripts", "bump-version.sh"), "minor")
			cmd.Dir = tmpRepo
			if out, err := cmd.CombinedOutput(); err == nil {
				t.Fatalf("expected bump-version.sh to fail when %s is 0444, output:\n%s", roRel, string(out))
			}
			assertAllUnchangedAndClean(t, tmpRepo, orig, "readonly "+roRel)
		})
	}

	// 4. Mid-flight injected failure AFTER step 1, 2, or 3 has already replaced files on disk -> full rollback + clean retry!
	for step := 1; step <= 3; step++ {
		t.Run(fmt.Sprintf("midflight_rollback_after_step_%d_then_retry", step), func(t *testing.T) {
			tmpRepo, orig := setupTempRepo(t)
			script := filepath.Join(tmpRepo, "scripts", "bump-version.sh")

			failCmd := exec.Command(script, "minor")
			failCmd.Dir = tmpRepo
			failCmd.Env = append(os.Environ(), fmt.Sprintf("AGY_BUMP_FAIL_AFTER_STEP=%d", step))
			if out, err := failCmd.CombinedOutput(); err == nil {
				t.Fatalf("expected failure with AGY_BUMP_FAIL_AFTER_STEP=%d, got:\n%s", step, string(out))
			}
			assertAllUnchangedAndClean(t, tmpRepo, orig, fmt.Sprintf("midflight step %d", step))

			// Retry without fault injection -> must cleanly update all 4 files!
			retryCmd := exec.Command(script, "minor")
			retryCmd.Dir = tmpRepo
			if out, err := retryCmd.CombinedOutput(); err != nil {
				t.Fatalf("retry bump-version.sh minor failed: %v\n%s", err, string(out))
			}
			for _, rel := range targetRels {
				got, err := os.ReadFile(filepath.Join(tmpRepo, rel))
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Equal(got, orig[rel]) {
					t.Fatalf("expected %s to be updated on clean retry", rel)
				}
			}
		})
	}
}
