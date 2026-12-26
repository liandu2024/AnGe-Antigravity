package updater

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func buildReview23SyntheticBinary(goos, goarch string, magic []byte) []byte {
	const totalSize = 64 * 1024
	buf := make([]byte, totalSize)
	copy(buf, magic)
	headerTag := fmt.Sprintf("\x00AnGe-Gravity-Review23-R01:%s/%s\x00", goos, goarch)
	copy(buf[16:], []byte(headerTag))
	seed := uint64(len(goos)*257 + len(goarch)*97)
	for i := 128; i < totalSize; i++ {
		switch {
		case i%1024 < 48:
			buf[i] = 0x00
		case i%1024 >= 512 && i%1024 < 544:
			buf[i] = 0xFF
		default:
			seed = seed*6364136223846793005 + 1442695040888963407 + uint64(i)
			buf[i] = byte(seed >> 32)
		}
	}
	return buf
}

// TestReview23_R01_SixPlatformDualExtractorByteEquality solidifies probes/archives.py into
// `go test ./internal/updater/...`: packages realistic binary payloads via direct execution of
// ./scripts/package-release-archive.sh across the 6 OS/arch matrix targets (darwin/linux x amd64/arm64
// tar.gz + windows amd64/arm64 zip = 12/12 dual-extractor checks, plus darwin-universal) and asserts
// byte-for-byte equality across both the v1.7.0 legacy extractor and current extractBinary.
func TestReview23_R01_SixPlatformDualExtractorByteEquality(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(repoRoot, "scripts", "package-release-archive.sh")
	st, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatalf("stat %s: %v", scriptPath, err)
	}
	if st.Mode()&0111 == 0 {
		t.Fatalf("expected %s to have executable mode 0755, got %04o", scriptPath, st.Mode().Perm())
	}

	matrix := []struct {
		goos   string
		goarch string
		asset  string
		magic  []byte
	}{
		{"darwin", "amd64", "multigravity-darwin-amd64.tar.gz", []byte{0xCF, 0xFA, 0xED, 0xFE, 0x07, 0x00, 0x00, 0x01}},
		{"darwin", "arm64", "multigravity-darwin-arm64.tar.gz", []byte{0xCF, 0xFA, 0xED, 0xFE, 0x0C, 0x00, 0x00, 0x01}},
		{"linux", "amd64", "multigravity-linux-amd64.tar.gz", []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}},
		{"linux", "arm64", "multigravity-linux-arm64.tar.gz", []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0xAA}},
		{"windows", "amd64", "multigravity-windows-amd64.zip", []byte{'M', 'Z', 0x90, 0x00, 0x03, 0x00, 0x00, 0x00}},
		{"windows", "arm64", "multigravity-windows-arm64.zip", []byte{'M', 'Z', 0x90, 0x00, 0xAA, 0x64, 0x00, 0x00}},
	}
	extraUniversal := struct {
		goos   string
		goarch string
		asset  string
		magic  []byte
	}{"darwin", "universal", "multigravity-darwin-universal.tar.gz", []byte{0xCA, 0xFE, 0xBA, 0xBE, 0x00, 0x00, 0x00, 0x02}}

	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "archives")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}

	verifiedPairs := 0
	allTargets := append(append([]struct {
		goos   string
		goarch string
		asset  string
		magic  []byte
	}{}, matrix...), extraUniversal)

	var builtArchives []string
	for idx, tc := range allTargets {
		stageDir := filepath.Join(tmp, fmt.Sprintf("stage-%d-%s-%s", idx, tc.goos, tc.goarch))
		if err := os.MkdirAll(stageDir, 0755); err != nil {
			t.Fatal(err)
		}
		binName := "aggy"
		if tc.goos == "windows" {
			binName = "aggy.exe"
		}
		srcBin := filepath.Join(stageDir, binName)
		wantBytes := buildReview23SyntheticBinary(tc.goos, tc.goarch, tc.magic)
		if err := os.WriteFile(srcBin, wantBytes, 0755); err != nil {
			t.Fatal(err)
		}

		archivePath := filepath.Join(outDir, tc.asset)
		pkgCmd := exec.Command(scriptPath, srcBin, archivePath)
		if out, err := pkgCmd.CombinedOutput(); err != nil {
			t.Fatalf("direct package %s (%s/%s) failed: %v\n%s", tc.asset, tc.goos, tc.goarch, err, string(out))
		}
		builtArchives = append(builtArchives, archivePath)

		extractors := []struct {
			name string
			fn   func(archivePath, destPath, goos string) error
		}{
			{"v1.7.0-legacy", legacyV170ExtractBinary},
			{"current-aggy", extractBinary},
		}
		for _, ext := range extractors {
			extractedPath := filepath.Join(tmp, fmt.Sprintf("out-%s-%s-%s", ext.name, tc.goos, tc.goarch))
			if err := ext.fn(archivePath, extractedPath, tc.goos); err != nil {
				t.Fatalf("%s extractor failed on %s (%s/%s): %v", ext.name, tc.asset, tc.goos, tc.goarch, err)
			}
			gotBytes, err := os.ReadFile(extractedPath)
			if err != nil {
				t.Fatalf("read %s extracted output for %s: %v", ext.name, tc.asset, err)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Fatalf("%s byte mismatch on %s (%s/%s): got %d bytes, want %d bytes",
					ext.name, tc.asset, tc.goos, tc.goarch, len(gotBytes), len(wantBytes))
			}
			if idx < len(matrix) {
				verifiedPairs++
			}
		}
	}

	if verifiedPairs != 12 {
		t.Fatalf("expected 12/12 dual-extractor verifications across 6 OS/arch targets, got %d/12", verifiedPairs)
	}

	verifyArgs := append([]string{"--verify"}, builtArchives...)
	if out, err := exec.Command(scriptPath, verifyArgs...).CombinedOutput(); err != nil {
		t.Fatalf("batch --verify failed: %v\n%s", err, string(out))
	}

	divergedTar := filepath.Join(tmp, "diverged-darwin-arm64.tar.gz")
	writeR01TestTarGz(t, divergedTar, map[string][]byte{
		"aggy":    []byte("binary-payload-v180-A"),
		"gateway": []byte("binary-payload-v180-B"),
	})
	if out, err := exec.Command(scriptPath, "--verify", divergedTar).CombinedOutput(); err == nil {
		t.Fatalf("expected --verify to reject diverged dual-member archive, but it succeeded:\n%s", string(out))
	}
}
