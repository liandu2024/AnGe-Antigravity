package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"antigravity-mobile/internal/service"
)

func TestR4F15_ServiceStatusJSONAndMakefileInstallLocal(t *testing.T) {
	t.Run("machine_readable_status_json_and_exit_codes", func(t *testing.T) {
		var buf bytes.Buffer
		payload := buildServiceStatusJSON(
			service.Status{
				Backend:   "launchd",
				Name:      "com.agy.gateway",
				Installed: true,
				Running:   true,
				PID:       4321,
				State:     "running",
			},
			58900,
			true,
			"v1.7.0",
			"1.7.0",
			true,
		)
		if err := json.NewEncoder(&buf).Encode(payload); err != nil {
			t.Fatal(err)
		}
		if !payload.Installed || !payload.Running || !payload.Healthy || !payload.VersionMatch || payload.ExitCode != 0 {
			t.Fatalf("unexpected healthy status payload: %+v", payload)
		}

		stopped := buildServiceStatusJSON(
			service.Status{Installed: true, Running: false, State: "inactive"},
			58900,
			false,
			"",
			"1.7.0",
			false,
		)
		if stopped.ExitCode != 3 {
			t.Fatalf("expected installed+stopped exit_code=3, got %d", stopped.ExitCode)
		}

		uninstalled := buildServiceStatusJSON(
			service.Status{Installed: false, Running: false, State: "not installed"},
			58900,
			false,
			"",
			"1.7.0",
			false,
		)
		if uninstalled.ExitCode != 4 {
			t.Fatalf("expected uninstalled exit_code=4, got %d", uninstalled.ExitCode)
		}
	})

	t.Run("makefile_install_local_scenarios", func(t *testing.T) {
		repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		mkRaw, err := os.ReadFile(filepath.Join(repoRoot, "Makefile"))
		if err != nil {
			t.Fatal(err)
		}
		mkStr := string(mkRaw)
		idxTarget := strings.Index(mkStr, "install-local: build")
		if idxTarget < 0 {
			t.Fatal("install-local: build not found in Makefile")
		}
		idxStartRel := strings.Index(mkStr[idxTarget:], "\t@set -eu;")
		if idxStartRel < 0 {
			t.Fatal("recipe anchor \\t@set -eu; not found in Makefile")
		}
		idxStart := idxTarget + idxStartRel
		idxEndRel := strings.Index(mkStr[idxStart:], "\nendif")
		if idxEndRel < 0 {
			t.Fatal("\\nendif anchor not found in Makefile")
		}
		recipe := "install-local:\n" + mkStr[idxStart:idxStart+idxEndRel] + "\n"

		cases := []struct {
			name      string
			status    string
			after     string
			wantOK    bool
			wantKept  bool
			wantCalls []string
		}{
			{
				name:      "zh_uninstalled",
				status:    `{"installed":false,"running":false,"pid":0,"state":"未安装","exit_code":4}`,
				wantOK:    true,
				wantKept:  true,
				wantCalls: []string{"service status"},
			},
			{
				name:      "zh_running_healthy",
				status:    `{"installed":true,"running":true,"pid":12,"state":"运行中","expected_version":"1.7.1","exit_code":0}`,
				after:     `{"installed":true,"running":true,"pid":13,"state":"运行中","healthy":true,"version":"1.7.1","expected_version":"1.7.1","version_match":true,"exit_code":0}`,
				wantOK:    true,
				wantKept:  true,
				wantCalls: []string{"service status", "service restart", "service status"},
			},
			{
				name:      "en_uninstalled",
				status:    `{"installed":false,"running":false,"pid":0,"state":"not installed","exit_code":4}`,
				wantOK:    true,
				wantKept:  true,
				wantCalls: []string{"service status"},
			},
			{
				name:      "en_installed_stopped_inactive_must_rollback",
				status:    `{"installed":true,"running":true,"pid":12,"expected_version":"1.7.1","exit_code":0}`,
				after:     `{"installed":true,"running":false,"pid":0,"state":"Stopped (inactive)","exit_code":3}`,
				wantOK:    false,
				wantKept:  false,
				wantCalls: []string{"service status", "service restart", "service status"},
			},
			{
				name:      "status_error_exit_3_must_rollback",
				status:    "<err>",
				wantOK:    false,
				wantKept:  false,
				wantCalls: []string{"service status"},
			},
			{
				name:      "json_running_healthy",
				status:    `{"installed":true,"running":true,"pid":98,"expected_version":"1.7.0","exit_code":0}`,
				after:     `{"installed":true,"running":true,"pid":99,"healthy":true,"version":"1.7.0","expected_version":"1.7.0","version_match":true,"exit_code":0}`,
				wantOK:    true,
				wantKept:  true,
				wantCalls: []string{"service status", "service restart", "service status"},
			},
			{
				name:      "json_installed_stopped_must_rollback",
				status:    `{"installed":true,"running":false,"pid":0,"healthy":false,"expected_version":"1.7.0","exit_code":3}`,
				wantOK:    false,
				wantKept:  false,
				wantCalls: []string{"service status", "service restart", "service status", "service stop"},
			},
			{
				name:      "reject_display_text",
				status:    "State: running",
				wantCalls: []string{"service status"},
			},
			{
				name:      "reject_zero_pid",
				status:    `{"installed":true,"running":true,"pid":0,"healthy":true,"version_match":true,"exit_code":0}`,
				wantCalls: []string{"service status"},
			},
			{
				name:      "reject_identical_pid",
				status:    `{"installed":true,"running":true,"pid":134,"healthy":true,"version":"1.7.0","expected_version":"1.7.0","version_match":true,"exit_code":0}`,
				wantCalls: []string{"service status", "service restart", "service status"},
			},
			{
				name:      "reject_missing_version_proof",
				status:    `{"installed":true,"running":true,"pid":9,"expected_version":"1.7.0","exit_code":0}`,
				after:     `{"installed":true,"running":true,"pid":10,"healthy":true,"version":"1.7.0","expected_version":"1.7.0","exit_code":0}`,
				wantCalls: []string{"service status", "service restart", "service status"},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				home := t.TempDir()
				for _, d := range []string{"bin", "scripts", ".local/bin"} {
					if err := os.MkdirAll(filepath.Join(home, d), 0755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(home, ".local/bin/aggy"), []byte("#!/bin/sh\n# old\nexit 0\n"), 0755); err != nil {
					t.Fatal(err)
				}
				mockBin := `#!/bin/sh
printf "%s\n" "$*" >> "$HOME/commands"
if [ "$2" = "status" ]; then
    if [ "$STATUS" = "<err>" ]; then exit 3; fi
    if [ -f "$HOME/restarted" ] && [ -n "$AFTER" ]; then STATUS="$AFTER"; fi
    printf "%s\n" "$STATUS"
    exit 0
fi
if [ "$2" = "restart" ]; then
    case "$STATUS" in *未安装*) exit 1 ;; esac
    : > "$HOME/restarted"
    exit 0
fi
exit 1
`
				if err := os.WriteFile(filepath.Join(home, "bin/aggy"), []byte(mockBin), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, "scripts/codesign-macos.sh"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, "Makefile"), []byte(recipe), 0644); err != nil {
					t.Fatal(err)
				}

				cmd := exec.Command("make", "install-local")
				cmd.Dir = home
				cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "STATUS=" + tc.status, "AFTER=" + tc.after}
				out, err := cmd.CombinedOutput()
				gotOK := err == nil
				if gotOK != tc.wantOK {
					t.Fatalf("make install-local ok=%t, want %t (err=%v)\nout:\n%s", gotOK, tc.wantOK, err, string(out))
				}
				installedBytes, rErr := os.ReadFile(filepath.Join(home, ".local/bin/aggy"))
				if rErr != nil {
					t.Fatal(rErr)
				}
				keptNew := !strings.Contains(string(installedBytes), "# old")
				if keptNew != tc.wantKept {
					t.Fatalf("keptNew=%t, want %t", keptNew, tc.wantKept)
				}
				cmdBytes, _ := os.ReadFile(filepath.Join(home, "commands"))
				gotCalls := strings.Split(strings.TrimSpace(string(cmdBytes)), "\n")
				if strings.Join(gotCalls, "|") != strings.Join(tc.wantCalls, "|") {
					t.Fatalf("calls=%v, want %v", gotCalls, tc.wantCalls)
				}
			})
		}
	})
}

func TestR4F16_BumpVersionAtomicConsistentRules(t *testing.T) {
	reMarketing := regexp.MustCompile(`MARKETING_VERSION\s*=\s*([^;]+);`)
	reBuild := regexp.MustCompile(`CURRENT_PROJECT_VERSION\s*=\s*([^;]+);`)
	reVName := regexp.MustCompile(`versionName\s*=\s*"([^"]+)"`)

	t.Run("quoted_marketing_and_trailing_space_build_and_android_flavor", func(t *testing.T) {
		fx := setupIsolatedBumpRepo(t, "1.7.0")
		pbxPath := filepath.Join(fx.dir, "ios/Multigravity.xcodeproj/project.pbxproj")
		gradlePath := filepath.Join(fx.dir, "android/app/build.gradle.kts")

		if err := os.WriteFile(pbxPath, []byte("MARKETING_VERSION = \"1.7.0\";\nMARKETING_VERSION = 1.7.0;\nCURRENT_PROJECT_VERSION = 81 ;\nCURRENT_PROJECT_VERSION = 81;\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gradlePath, []byte("versionCode = 81\nversionName = \"1.7.0\"\nandroid.productFlavors.named(\"direct\") { versionName = \"1.7.0\" }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		fx.snapshotBaseline(t)

		if out, err := fx.runBump("patch"); err != nil {
			t.Fatalf("bump patch failed: %v\n%s", err, out)
		}
		pbxGot, _ := os.ReadFile(pbxPath)
		for _, m := range reMarketing.FindAllStringSubmatch(string(pbxGot), -1) {
			clean := strings.Trim(strings.TrimSpace(m[1]), `"`)
			if clean != "1.7.1" {
				t.Fatalf("expected all MARKETING_VERSION updated to 1.7.1, got %q in:\n%s", m[1], string(pbxGot))
			}
		}
		for _, m := range reBuild.FindAllStringSubmatch(string(pbxGot), -1) {
			clean := strings.TrimSpace(m[1])
			if clean != "82" {
				t.Fatalf("expected all CURRENT_PROJECT_VERSION updated to 82, got %q in:\n%s", m[1], string(pbxGot))
			}
		}
		gradleGot, _ := os.ReadFile(gradlePath)
		vnames := reVName.FindAllStringSubmatch(string(gradleGot), -1)
		if len(vnames) != 2 {
			t.Fatalf("expected 2 versionName occurrences, got %d", len(vnames))
		}
		for _, m := range vnames {
			if m[1] != "1.7.1" {
				t.Fatalf("expected every flavor versionName updated to 1.7.1, got %q", m[1])
			}
		}
	})

	t.Run("android_flavor_drift_rejected_without_partial_write", func(t *testing.T) {
		fx := setupIsolatedBumpRepo(t, "1.7.0")
		gradlePath := filepath.Join(fx.dir, "android/app/build.gradle.kts")
		if err := os.WriteFile(gradlePath, []byte("versionCode = 81\nversionName = \"1.7.0\"\nandroid.productFlavors.named(\"direct\") { versionName = \"9.9.9\" }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		fx.snapshotBaseline(t)
		if out, err := fx.runBump("patch"); err == nil {
			t.Fatalf("expected flavor drift to fail, succeeded:\n%s", out)
		}
		fx.assertUnchanged(t)
	})
}

func TestR4F16_UnifiedAuthUsesTopCenterFloatingToastWithoutInlineErr(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	authHTML, err := os.ReadFile(filepath.Join(repoRoot, "web", "auth.html"))
	if err != nil {
		t.Fatalf("read web/auth.html: %v", err)
	}
	authJS, err := os.ReadFile(filepath.Join(repoRoot, "web", "auth.js"))
	if err != nil {
		t.Fatalf("read web/auth.js: %v", err)
	}
	for _, want := range []string{`/js/toast.js`, `/auth.js`} {
		if !strings.Contains(string(authHTML), want) {
			t.Fatalf("web/auth.html missing %q", want)
		}
	}
	if !strings.Contains(string(authJS), `showToast(`) {
		t.Fatalf("web/auth.js must use showToast() top-center floating toast")
	}
}
