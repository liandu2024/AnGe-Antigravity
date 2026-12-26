package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func r3CfgURL(sub string) string {
	return "https" + ":" + "//" + sub + ".example.org"
}

func isolateConfigTestEnv(t *testing.T) (dataDir string, workDir string) {
	t.Helper()
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	dataDir = filepath.Join(root, "data")
	workDir = filepath.Join(root, "work")
	for _, d := range []string{homeDir, dataDir, workDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("AGY_DATA_DIR", dataDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg-config"))
	t.Setenv("XDG_DATA_DIR", filepath.Join(root, "xdg-data-dir"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg-data-home"))
	for _, k := range []string{"AGY_ENV", "MULTIGRAVITY_ENV"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	t.Chdir(workDir)
	return dataDir, workDir
}

func TestReview23R3_EnvLongLine70KPreservesTrailingKeysAndLoadDotEnv(t *testing.T) {
	dataDir, _ := isolateConfigTestEnv(t)
	envPath := filepath.Join(dataDir, ".env")

	longComment := "#" + strings.Repeat("a", 70000)
	initial := "FLAG=1\n" + longComment + "\nKEEP_THIS=1\n"
	if err := os.WriteFile(envPath, []byte(initial), 0600); err != nil {
		t.Fatalf("write initial .env: %v", err)
	}

	pubURL := r3CfgURL("new")
	gotPath, err := UpdateEnvVariables(map[string]string{
		"MULTIGRAVITY_PUBLIC_URL": pubURL,
	})
	if err != nil {
		t.Fatalf("UpdateEnvVariables failed on 70K comment line: %v", err)
	}
	if gotPath != envPath {
		t.Fatalf("gotPath = %q, want %q", gotPath, envPath)
	}

	afterBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read updated .env: %v", err)
	}
	afterStr := string(afterBytes)
	if !strings.Contains(afterStr, "KEEP_THIS=1") {
		t.Fatalf("70K comment truncated trailing KEEP_THIS=1 (len=%d)", len(afterBytes))
	}
	if !strings.Contains(afterStr, longComment) {
		t.Fatalf("70K comment itself was lost or truncated (len=%d)", len(afterBytes))
	}
	if !strings.Contains(afterStr, "MULTIGRAVITY_PUBLIC_URL="+pubURL) {
		t.Fatalf("updated key MULTIGRAVITY_PUBLIC_URL missing")
	}

	// Verify LoadDotEnv also parses keys appearing after >64 KiB lines.
	t.Setenv("KEEP_THIS", "")
	_ = os.Unsetenv("KEEP_THIS")
	LoadDotEnv(envPath)
	if got := os.Getenv("KEEP_THIS"); got != "1" {
		t.Fatalf("LoadDotEnv failed to load KEEP_THIS after 70K line: got %q, want %q", got, "1")
	}
}

func TestReview23R3_EnvSymlinkPreservedAndPermissionsRetained(t *testing.T) {
	dataDir, _ := isolateConfigTestEnv(t)
	realTarget := filepath.Join(t.TempDir(), "real-target.env")
	origContent := []byte("# symlinked config\nKEEP_ORIGINAL=yes\n")
	if err := os.WriteFile(realTarget, origContent, 0640); err != nil {
		t.Fatalf("write realTarget: %v", err)
	}
	if err := os.Chmod(realTarget, 0640); err != nil {
		t.Fatalf("chmod realTarget: %v", err)
	}

	linkPath := filepath.Join(dataDir, ".env")
	if err := os.Symlink(realTarget, linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	receipt, err := UpdateEnvVariablesTx(map[string]string{"NEW_KEY": "val1"})
	if err != nil {
		t.Fatalf("UpdateEnvVariablesTx on symlink failed: %v", err)
	}
	if receipt == nil || !receipt.Touched {
		t.Fatalf("expected Touched=true receipt, got %+v", receipt)
	}

	lfi, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("lstat linkPath after update: %v", err)
	}
	if lfi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("UpdateEnvVariablesTx replaced symlink %s with regular file (mode=%v)", linkPath, lfi.Mode())
	}
	tfi, err := os.Stat(realTarget)
	if err != nil {
		t.Fatalf("stat realTarget after update: %v", err)
	}
	if tfi.Mode().Perm() != 0640 {
		t.Fatalf("realTarget permissions changed on update: got %04o, want 0640", tfi.Mode().Perm())
	}
	updatedBytes, err := os.ReadFile(realTarget)
	if err != nil {
		t.Fatalf("read realTarget: %v", err)
	}
	if !strings.Contains(string(updatedBytes), "KEEP_ORIGINAL=yes") || !strings.Contains(string(updatedBytes), "NEW_KEY=val1") {
		t.Fatalf("unexpected realTarget content after update:\n%s", string(updatedBytes))
	}

	// RollbackEnvWrite must restore original bytes while keeping linkPath a symlink and mode 0640.
	if err := RollbackEnvWrite(receipt); err != nil {
		t.Fatalf("RollbackEnvWrite on symlink failed: %v", err)
	}
	lfiAfterRB, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("lstat linkPath after rollback: %v", err)
	}
	if lfiAfterRB.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("RollbackEnvWrite replaced symlink %s with regular file", linkPath)
	}
	tfiAfterRB, err := os.Stat(realTarget)
	if err != nil {
		t.Fatalf("stat realTarget after rollback: %v", err)
	}
	if tfiAfterRB.Mode().Perm() != 0640 {
		t.Fatalf("realTarget permissions changed on rollback: got %04o, want 0640", tfiAfterRB.Mode().Perm())
	}
	rbBytes, err := os.ReadFile(realTarget)
	if err != nil {
		t.Fatalf("read realTarget after rollback: %v", err)
	}
	if !bytes.Equal(rbBytes, origContent) {
		t.Fatalf("realTarget content mismatch after rollback: got %q, want %q", string(rbBytes), string(origContent))
	}

	// Dangling symlink must return ErrEnvDanglingSymlink and must remain a symlink.
	danglingDir, _ := isolateConfigTestEnv(t)
	danglingLink := filepath.Join(danglingDir, ".env")
	missingTarget := filepath.Join(t.TempDir(), "does-not-exist.env")
	if err := os.Symlink(missingTarget, danglingLink); err != nil {
		t.Fatalf("symlink dangling: %v", err)
	}
	if _, err := UpdateEnvVariablesTx(map[string]string{"SHOULD_FAIL": "1"}); !errors.Is(err, ErrEnvDanglingSymlink) {
		t.Fatalf("expected ErrEnvDanglingSymlink on dangling symlink %s, got %v", danglingLink, err)
	}
	dlfi, err := os.Lstat(danglingLink)
	if err != nil {
		t.Fatalf("lstat danglingLink: %v", err)
	}
	if dlfi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("dangling symlink was replaced with regular file")
	}
}

func TestReview23R3_EnvDistinguishesPermissionParseAndConcurrentConflict(t *testing.T) {
	// 1. Unreadable file (mode 0000, when not running as root) must fail with os.ErrPermission and preserve bytes.
	if os.Geteuid() != 0 {
		dataDir, _ := isolateConfigTestEnv(t)
		permPath := filepath.Join(dataDir, ".env")
		origPermBytes := []byte("SECRET_KEEP=intact\n")
		if err := os.WriteFile(permPath, origPermBytes, 0600); err != nil {
			t.Fatalf("write permPath: %v", err)
		}
		if err := os.Chmod(permPath, 0000); err != nil {
			t.Fatalf("chmod 0000: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(permPath, 0600) })

		if _, err := UpdateEnvVariablesTx(map[string]string{"OVERWRITE": "bad"}); !errors.Is(err, os.ErrPermission) {
			t.Fatalf("expected os.ErrPermission when reading 0000 .env, got %v", err)
		}
		_ = os.Chmod(permPath, 0600)
		gotPermBytes, err := os.ReadFile(permPath)
		if err != nil {
			t.Fatalf("read permPath after restore chmod: %v", err)
		}
		if !bytes.Equal(gotPermBytes, origPermBytes) {
			t.Fatalf("unreadable .env was overwritten: got %q, want %q", string(gotPermBytes), string(origPermBytes))
		}
	}

	// 2. Binary / NUL-containing file must fail with ErrEnvParseFailed and remain byte-for-byte intact.
	dataDir2, _ := isolateConfigTestEnv(t)
	binPath := filepath.Join(dataDir2, ".env")
	origBin := []byte("BINARY_HEADER\x00KEEP_RAW_BYTES\n")
	if err := os.WriteFile(binPath, origBin, 0640); err != nil {
		t.Fatalf("write binPath: %v", err)
	}
	if _, err := UpdateEnvVariablesTx(map[string]string{"PUBLIC_URL": r3CfgURL("bad")}); !errors.Is(err, ErrEnvParseFailed) {
		t.Fatalf("expected ErrEnvParseFailed on NUL-byte .env file, got %v", err)
	}
	gotBin, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatalf("read binPath: %v", err)
	}
	if !bytes.Equal(gotBin, origBin) {
		t.Fatalf("NUL-byte .env was modified: got %q, want %q", gotBin, origBin)
	}

	// 3. Concurrent edit between write and RollbackEnvWrite must return ErrEnvConcurrentConflict and preserve new bytes.
	dataDir3, _ := isolateConfigTestEnv(t)
	concPath := filepath.Join(dataDir3, ".env")
	if err := os.WriteFile(concPath, []byte("INITIAL=1\n"), 0640); err != nil {
		t.Fatalf("write concPath: %v", err)
	}
	if err := os.Chmod(concPath, 0640); err != nil {
		t.Fatalf("chmod concPath: %v", err)
	}
	receipt, err := UpdateEnvVariablesTargetTx(concPath, map[string]string{"TX_KEY": "tx_val"}, false)
	if err != nil {
		t.Fatalf("UpdateEnvVariablesTargetTx failed: %v", err)
	}
	concurrentBytes := []byte("EDITED_CONCURRENTLY=1\n")
	if err := os.WriteFile(concPath, concurrentBytes, 0640); err != nil {
		t.Fatalf("external concurrent write: %v", err)
	}
	if rbErr := RollbackEnvWrite(receipt); !errors.Is(rbErr, ErrEnvConcurrentConflict) {
		t.Fatalf("expected ErrEnvConcurrentConflict from RollbackEnvWrite after external edit, got %v", rbErr)
	}
	gotConc, err := os.ReadFile(concPath)
	if err != nil {
		t.Fatalf("read concPath: %v", err)
	}
	if !bytes.Equal(gotConc, concurrentBytes) {
		t.Fatalf("RollbackEnvWrite clobbered concurrent edit: got %q, want %q", string(gotConc), string(concurrentBytes))
	}
}
