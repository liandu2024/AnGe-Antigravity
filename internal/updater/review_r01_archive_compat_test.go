package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// legacyV170ExtractBinary mirrors the exact v1.7.0 updater archive extractor:
//   - only accepts regular files (TypeReg / TypeRegA in tar, non-dir in zip)
//   - only recognizes agy[.exe], mgy[.exe], gateway[.exe] (NOT aggy[.exe]!)
func legacyV170ExtractBinary(archivePath, destPath, goos string) error {
	isLegacyCand := func(name string) bool {
		base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
		if goos == "windows" {
			return strings.EqualFold(base, "agy.exe") || strings.EqualFold(base, "mgy.exe") || strings.EqualFold(base, "gateway.exe")
		}
		return base == "agy" || base == "mgy" || base == "gateway"
	}

	if strings.HasSuffix(strings.ToLower(archivePath), ".zip") {
		zr, err := zip.OpenReader(archivePath)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || (f.Mode()&os.ModeSymlink) != 0 {
				continue
			}
			if !isLegacyCand(f.Name) {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			return writeStagedBinary(destPath, rc)
		}
		return fmt.Errorf("v1.7.0 zip: legacy binary not found")
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if !isLegacyCand(hdr.Name) {
			continue
		}
		return writeStagedBinary(destPath, tr)
	}
	return fmt.Errorf("v1.7.0 tar.gz: legacy binary not found")
}

func writeR01TestTarGz(t *testing.T, tarPath string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for name, body := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	_ = tw.Close()
	_ = gw.Close()
	_ = f.Close()
}

func TestR01_OldAggyOnlyArchiveFailsV170Extractor(t *testing.T) {
	tmp := t.TempDir()
	tarPath := filepath.Join(tmp, "only-aggy.tar.gz")
	writeR01TestTarGz(t, tarPath, map[string][]byte{"aggy": []byte("new-aggy-bin")})
	if err := legacyV170ExtractBinary(tarPath, filepath.Join(tmp, "out-unix"), "darwin"); err == nil {
		t.Fatal("expected v1.7.0 extractor to fail on aggy-only tar.gz")
	}

	// Symlink gateway -> aggy also fails v1.7.0 tar extractor (TypeSymlink != TypeReg).
	symTarPath := filepath.Join(tmp, "symlink-gateway.tar.gz")
	{
		f, err := os.Create(symTarPath)
		if err != nil {
			t.Fatal(err)
		}
		gw := gzip.NewWriter(f)
		tw := tar.NewWriter(gw)
		_ = tw.WriteHeader(&tar.Header{Name: "gateway", Typeflag: tar.TypeSymlink, Linkname: "aggy", Mode: 0777})
		payload := []byte("new-aggy-bin")
		_ = tw.WriteHeader(&tar.Header{Name: "aggy", Typeflag: tar.TypeReg, Mode: 0755, Size: int64(len(payload))})
		_, _ = tw.Write(payload)
		_ = tw.Close()
		_ = gw.Close()
		_ = f.Close()
	}
	if err := legacyV170ExtractBinary(symTarPath, filepath.Join(tmp, "out-sym"), "darwin"); err == nil {
		t.Fatal("expected v1.7.0 extractor to ignore symlink gateway entry")
	}
}

func TestR01_ExtractBinaryPrefersAggyEvenWhenGatewayPrecedes(t *testing.T) {
	tmp := t.TempDir()

	// 1. tar.gz where `gateway` precedes `aggy`
	tarPath := filepath.Join(tmp, "ordered.tar.gz")
	{
		f, err := os.Create(tarPath)
		if err != nil {
			t.Fatal(err)
		}
		gw := gzip.NewWriter(f)
		tw := tar.NewWriter(gw)
		for _, entry := range []struct {
			name string
			body string
		}{
			{"gateway", "compat-gateway-bytes"},
			{"aggy", "preferred-aggy-bytes"},
		} {
			b := []byte(entry.body)
			if err := tw.WriteHeader(&tar.Header{Name: entry.name, Typeflag: tar.TypeReg, Mode: 0755, Size: int64(len(b))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write(b); err != nil {
				t.Fatal(err)
			}
		}
		_ = tw.Close()
		_ = gw.Close()
		_ = f.Close()
	}
	destUnix := filepath.Join(tmp, "picked-unix")
	if err := extractBinary(tarPath, destUnix, "darwin"); err != nil {
		t.Fatalf("extractBinary tar.gz: %v", err)
	}
	gotUnix, err := os.ReadFile(destUnix)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotUnix) != "preferred-aggy-bytes" {
		t.Fatalf("expected extractBinary to prefer aggy over gateway, got %q", string(gotUnix))
	}

	// 2. zip where `gateway.exe` precedes `aggy.exe`
	zipPath := filepath.Join(tmp, "ordered.zip")
	{
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		for _, entry := range []struct {
			name string
			body string
		}{
			{"gateway.exe", "compat-gateway-exe"},
			{"aggy.exe", "preferred-aggy-exe"},
		} {
			w, err := zw.Create(entry.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(entry.body)); err != nil {
				t.Fatal(err)
			}
		}
		_ = zw.Close()
		_ = f.Close()
	}
	destWin := filepath.Join(tmp, "picked-win.exe")
	if err := extractBinary(zipPath, destWin, "windows"); err != nil {
		t.Fatalf("extractBinary zip: %v", err)
	}
	gotWin, err := os.ReadFile(destWin)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotWin) != "preferred-aggy-exe" {
		t.Fatalf("expected extractBinary to prefer aggy.exe over gateway.exe, got %q", string(gotWin))
	}

	if maxArchiveSizeBytes < 160*1024*1024 || maxBinarySizeBytes < 160*1024*1024 {
		t.Fatalf("archive/binary safety cap too small for universal dual-member archive: archive=%d binary=%d",
			maxArchiveSizeBytes, maxBinarySizeBytes)
	}
}

func TestR01_ReleasePackagerProducesSixDualCompatibleArchives(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(repoRoot, "scripts", "package-release-archive.sh")
	if _, err := os.Stat(scriptPath); err != nil {
		t.Fatalf("missing shared release packaging script %s: %v", scriptPath, err)
	}

	workflowBytes, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	wf := string(workflowBytes)
	if !strings.Contains(wf, "scripts/package-release-archive.sh") || !strings.Contains(wf, "--verify") {
		t.Fatalf("release.yml must invoke scripts/package-release-archive.sh for packaging and --verify validation")
	}

	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "out")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}

	targets := []struct {
		asset  string
		goos   string
		isWin  bool
		marker string
	}{
		{"multigravity-darwin-arm64.tar.gz", "darwin", false, "bin-darwin-arm64-payload"},
		{"multigravity-darwin-amd64.tar.gz", "darwin", false, "bin-darwin-amd64-payload"},
		{"multigravity-darwin-universal.tar.gz", "darwin", false, "bin-darwin-universal-payload"},
		{"multigravity-linux-amd64.tar.gz", "linux", false, "bin-linux-amd64-payload"},
		{"multigravity-linux-arm64.tar.gz", "linux", false, "bin-linux-arm64-payload"},
		{"multigravity-windows-amd64.zip", "windows", true, "bin-windows-amd64-payload"},
	}

	for _, tc := range targets {
		stageDir := filepath.Join(tmp, strings.TrimSuffix(strings.TrimSuffix(tc.asset, ".tar.gz"), ".zip"))
		if err := os.MkdirAll(stageDir, 0755); err != nil {
			t.Fatal(err)
		}
		binName := "aggy"
		if tc.isWin {
			binName = "aggy.exe"
		}
		srcBin := filepath.Join(stageDir, binName)
		payload := []byte(tc.marker)
		if err := os.WriteFile(srcBin, payload, 0755); err != nil {
			t.Fatal(err)
		}
		archivePath := filepath.Join(outDir, tc.asset)
		cmd := exec.Command("bash", scriptPath, srcBin, archivePath)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("package %s failed: %v\n%s", tc.asset, err, string(out))
		}

		// Verify via script --verify
		vCmd := exec.Command("bash", scriptPath, "--verify", archivePath)
		if out, err := vCmd.CombinedOutput(); err != nil {
			t.Fatalf("verify %s failed: %v\n%s", tc.asset, err, string(out))
		}

		wantSum := sha256.Sum256(payload)
		wantHex := hex.EncodeToString(wantSum[:])

		// Must extract identical bytes under v1.7.0 legacy extractor AND current extractor
		legacyOut := filepath.Join(tmp, "legacy-"+tc.asset+".bin")
		if err := legacyV170ExtractBinary(archivePath, legacyOut, tc.goos); err != nil {
			t.Fatalf("v1.7.0 extractor failed on %s: %v", tc.asset, err)
		}
		legacyBytes, err := os.ReadFile(legacyOut)
		if err != nil || !bytes.Equal(legacyBytes, payload) {
			t.Fatalf("v1.7.0 extracted mismatch for %s: got %q, want %q", tc.asset, string(legacyBytes), string(payload))
		}

		newOut := filepath.Join(tmp, "new-"+tc.asset+".bin")
		if err := extractBinary(archivePath, newOut, tc.goos); err != nil {
			t.Fatalf("current extractBinary failed on %s: %v", tc.asset, err)
		}
		newBytes, err := os.ReadFile(newOut)
		if err != nil || !bytes.Equal(newBytes, payload) {
			t.Fatalf("current extracted mismatch for %s: got %q, want %q", tc.asset, string(newBytes), string(payload))
		}
		gotSum := sha256.Sum256(newBytes)
		if hex.EncodeToString(gotSum[:]) != wantHex {
			t.Fatalf("sha256 mismatch on %s", tc.asset)
		}
	}
}
