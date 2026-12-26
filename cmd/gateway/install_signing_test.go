package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallRequiresVerifiedStableSignature(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX recipe")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := os.ReadFile(filepath.Join(root, "scripts/codesign-macos.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		failAt string
		wantOK bool
	}{
		{"--force", false}, {"--verify", false}, {"", true},
	} {
		t.Run("fail_"+tc.failAt, func(t *testing.T) {
			home := t.TempDir()
			for _, d := range []string{"bin", "scripts", ".local/bin", "mock"} {
				if err := os.MkdirAll(filepath.Join(home, d), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for f, body := range map[string]string{
				"scripts/codesign-macos.sh": string(signer),
				"mock/uname":                "#!/bin/sh\necho Darwin\n",
				"mock/security":             "#!/bin/sh\nexit 1\n",
				"mock/codesign": `#!/bin/sh
echo "$*" >> "$HOME/signatures"
[ "$1" != "$FAIL_AT" ]
`,
				"bin/aggy": `#!/bin/sh
echo "$*" >> "$HOME/service-calls"
echo '{"installed":false,"running":false,"pid":0,"exit_code":4}'
`,
				".local/bin/aggy": "#!/bin/sh\n# old binary\nexit 1\n",
			} {
				if err := os.WriteFile(filepath.Join(home, f), []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("make", "-f", filepath.Join(root, "Makefile"), "-o", "build", "install-local")
			cmd.Dir = home
			cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Join(home, "mock") + ":/usr/bin:/bin", "AGY_CODESIGN_ID=TEST_ONLY", "FAIL_AT=" + tc.failAt}
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.wantOK {
				t.Fatalf("exit %v: %s", err, out)
			}
			signatures, err := os.ReadFile(filepath.Join(home, "signatures"))
			if err != nil {
				t.Fatal(err)
			}
			log := string(signatures)
			if !strings.Contains(log, "--sign TEST_ONLY --identifier com.ange.gravity.agy") || strings.Contains(log, "--sign - ") {
				t.Fatal(log)
			}
			if tc.failAt != "--force" && !strings.Contains(log, `--verify --strict -R=identifier "com.ange.gravity.agy" and anchor apple generic`) {
				t.Fatal(log)
			}
			target, err := os.ReadFile(filepath.Join(home, ".local/bin/aggy"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(target), "# old binary") == tc.wantOK {
				t.Fatalf("wrong target kept: %s", target)
			}
			if !tc.wantOK {
				if _, err := os.Stat(filepath.Join(home, "service-calls")); !os.IsNotExist(err) {
					t.Fatal("unverified binary was executed")
				}
			}
		})
	}
}
