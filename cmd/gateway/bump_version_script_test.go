package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type bumpFixture struct {
	dir      string
	script   string
	files    []string
	baseline map[string][]byte
}

func setupIsolatedBumpRepo(t *testing.T, curVer string, tags ...string) *bumpFixture {
	t.Helper()
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	srcScript, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "bump-version.sh"))
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	for _, sub := range []string{
		"scripts",
		"cmd/gateway",
		"ios/Multigravity.xcodeproj",
		"android/app",
		".github/workflows",
	} {
		if err := os.MkdirAll(filepath.Join(tmp, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}

	dstScript := filepath.Join(tmp, "scripts", "bump-version.sh")
	if err := os.WriteFile(dstScript, srcScript, 0755); err != nil {
		t.Fatal(err)
	}

	seedFiles := map[string]string{
		"cmd/gateway/main.go":                        "package main\n\nvar Version = \"" + curVer + "\"\n",
		"ios/Multigravity.xcodeproj/project.pbxproj": "MARKETING_VERSION = " + curVer + ";\nCURRENT_PROJECT_VERSION = 42;\n",
		"android/app/build.gradle.kts":               "versionCode = 42\nversionName = \"" + curVer + "\"\n",
		".github/workflows/release.yml":              "default: 'v" + curVer + "'\nTAG_NAME=\"${INPUT_TAG:-v" + curVer + "}\"\n",
	}

	fx := &bumpFixture{
		dir:      tmp,
		script:   dstScript,
		baseline: make(map[string][]byte, len(seedFiles)),
	}
	for rel, content := range seedFiles {
		abs := filepath.Join(tmp, rel)
		b := []byte(content)
		if err := os.WriteFile(abs, b, 0644); err != nil {
			t.Fatal(err)
		}
		fx.files = append(fx.files, rel)
		fx.baseline[rel] = b
	}

	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = tmp
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test",
			"GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=test",
			"GIT_COMMITTER_EMAIL=test@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit("init")
	runGit("add", ".")
	runGit("commit", "-m", "seed")
	for _, tg := range tags {
		runGit("tag", tg)
	}
	return fx
}

func (fx *bumpFixture) snapshotBaseline(t *testing.T) {
	t.Helper()
	for _, rel := range fx.files {
		b, err := os.ReadFile(filepath.Join(fx.dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		fx.baseline[rel] = b
	}
}

func (fx *bumpFixture) assertUnchanged(t *testing.T) {
	t.Helper()
	for _, rel := range fx.files {
		got, err := os.ReadFile(filepath.Join(fx.dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, fx.baseline[rel]) {
			t.Fatalf("expected %s to remain byte-identical on rejected bump:\ngot:\n%s\nwant:\n%s",
				rel, string(got), string(fx.baseline[rel]))
		}
	}
}

func (fx *bumpFixture) runBump(args ...string) (string, error) {
	cmd := exec.Command("bash", append([]string{fx.script}, args...)...)
	cmd.Dir = fx.dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestR03_BumpVersionRejectsDowngradeSameAndExistingOrHigherTags(t *testing.T) {
	fx := setupIsolatedBumpRepo(t, "1.7.0", "v1.6.0", "v1.7.0", "v1.8.0-test")

	// 1. Downgrade 1.6.0 must fail in both --dry-run and real mode without touching files
	if out, err := fx.runBump("--dry-run", "1.6.0"); err == nil {
		t.Fatalf("expected --dry-run 1.6.0 downgrade to fail, succeeded:\n%s", out)
	}
	fx.assertUnchanged(t)
	if out, err := fx.runBump("1.6.0"); err == nil {
		t.Fatalf("expected 1.6.0 downgrade to fail, succeeded:\n%s", out)
	}
	fx.assertUnchanged(t)

	// 2. Same version 1.7.0 must fail
	if out, err := fx.runBump("1.7.0"); err == nil {
		t.Fatalf("expected 1.7.0 same-version bump to fail, succeeded:\n%s", out)
	}
	fx.assertUnchanged(t)

	// 3. Valid patch bump 1.7.1 succeeds even when prerelease tag v1.8.0-test exists
	if out, err := fx.runBump("1.7.1"); err != nil {
		t.Fatalf("expected 1.7.1 bump to succeed, got err=%v:\n%s", err, out)
	}
	mainAfter171, _ := os.ReadFile(filepath.Join(fx.dir, "cmd/gateway/main.go"))
	if !strings.Contains(string(mainAfter171), `"1.7.1"`) {
		t.Fatalf("expected main.go updated to 1.7.1, got:\n%s", string(mainAfter171))
	}
	fx.snapshotBaseline(t)

	// 4. Multi-digit minor 1.10.0 (> 1.7.1 numerically, even though "10" < "7" lexicographically!) must succeed
	if out, err := fx.runBump("1.10.0"); err != nil {
		t.Fatalf("expected 1.10.0 integer-tuple bump to succeed, got err=%v:\n%s", err, out)
	}
	fx.snapshotBaseline(t)

	// 5. Downgrade from 1.10.0 to 1.9.0 must fail (catches lexicographic bug in reverse too!)
	if out, err := fx.runBump("1.9.0"); err == nil {
		t.Fatalf("expected 1.9.0 (< 1.10.0) to fail, succeeded:\n%s", out)
	}
	fx.assertUnchanged(t)

	// 6. Major bump 2.0.0 must succeed
	if out, err := fx.runBump("2.0.0"); err != nil {
		t.Fatalf("expected 2.0.0 major bump to succeed, got err=%v:\n%s", err, out)
	}
	fx.snapshotBaseline(t)

	// 7. Conflict with higher existing stable git tag: tag repo with v2.2.0 while main.go is 2.0.0
	tagCmd := exec.Command("git", "tag", "v2.2.0")
	tagCmd.Dir = fx.dir
	if out, err := tagCmd.CombinedOutput(); err != nil {
		t.Fatalf("git tag v2.2.0: %v\n%s", err, string(out))
	}
	// Both 2.1.0 (below highest stable tag v2.2.0) and 2.2.0 (already existing tag v2.2.0) must be rejected!
	for _, badVer := range []string{"2.1.0", "2.2.0"} {
		if out, err := fx.runBump(badVer); err == nil {
			t.Fatalf("expected %s to be rejected due to existing stable tag v2.2.0, succeeded:\n%s", badVer, out)
		}
		fx.assertUnchanged(t)
	}
	// 2.2.1 (> v2.2.0) must succeed!
	if out, err := fx.runBump("2.2.1"); err != nil {
		t.Fatalf("expected 2.2.1 (> v2.2.0) to succeed, got err=%v:\n%s", err, out)
	}
}

func TestBumpRejectsPartialVersionCodeExpressions(t *testing.T) {
	for _, code := range []string{"6_8", "68 * 10", "68L"} {
		t.Run(code, func(t *testing.T) {
			fx := setupIsolatedBumpRepo(t, "1.7.0")
			gradle := filepath.Join(fx.dir, "android/app/build.gradle.kts")
			if err := os.WriteFile(gradle, []byte("versionCode = "+code+"\nversionName = \"1.7.0\"\n"), 0644); err != nil {
				t.Fatal(err)
			}
			fx.snapshotBaseline(t)
			if out, err := fx.runBump("patch"); err == nil {
				t.Fatalf("accepted partial versionCode %s: %s", code, out)
			}
			fx.assertUnchanged(t)
		})
	}
}

func TestReleaseTagMatchesCheckedOutVersions(t *testing.T) {
	fx := setupIsolatedBumpRepo(t, "1.8.0", "v1.7.0")
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "check-release.sh"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(fx.dir, "scripts", "check-release.sh")
	if err := os.WriteFile(path, script, 0755); err != nil {
		t.Fatal(err)
	}
	check := func(tag string, wantOK bool) {
		t.Helper()
		cmd := exec.Command("bash", path, tag)
		cmd.Dir = fx.dir
		if out, err := cmd.CombinedOutput(); (err == nil) != wantOK {
			t.Fatalf("tag %s expected success=%t, err=%v, output=%s", tag, wantOK, err, out)
		}
	}
	check("v1.8.0", true)
	check("v1.8.0-rc.2", true)
	check("v1.8.1", false)
	check("v1.8.0-rc..2", false)
	cmd := exec.Command("git", "tag", "v1.8.0")
	cmd.Dir = fx.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture tag failed: %v, %s", err, out)
	}
	check("v1.8.0-rc.3", false)
	check("v1.8.0", true)
	fx.assertUnchanged(t)
	if err := os.WriteFile(filepath.Join(fx.dir, "android/app/build.gradle.kts"), []byte("versionCode = 42\nversionName = \"1.7.0\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	check("v1.8.0", false)
}
