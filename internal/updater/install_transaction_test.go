package updater

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/macosapp"
)

func runInstallFixture(t *testing.T, goos, target string, skipSign bool) (*Result, error) {
	t.Helper()
	asset, arch := "multigravity-windows-amd64.zip", "amd64"
	var archive []byte
	if goos == "windows" {
		archive = makeZip(t, "aggy.exe", []byte("new executable"))
	} else {
		asset, arch = "multigravity-darwin-arm64.tar.gz", "arm64"
		archive = makeTarGz(t, "aggy", []byte("new executable"))
	}
	srv := newInMemoryTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/download/v1.8.0/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", sha256Hex(archive), asset)
		case "/org/repo/releases/download/v1.8.0/" + asset:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	return Run(context.Background(), Options{
		CurrentVersion: "1.7.0", TargetVersion: "1.8.0", Repo: "org/repo", GOOS: goos, GOARCH: arch,
		TargetPath: target, Out: io.Discard, GitHubBaseURL: srv.URL, APIBaseURL: srv.URL, MirrorPrefixes: []string{},
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipDarwinSign:    skipSign, SkipVerifyExec: true,
	})
}

func TestWindowsUpdateKeepsGatewayCopiesTogether(t *testing.T) {
	for _, mode := range []string{"WindowsApps", "local", "legacy", "portable", "rollback"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
			canonical := filepath.Join(home, ".local", "bin", "aggy.exe")
			legacy := filepath.Join(home, ".local", "bin", "mgy.exe")
			alias := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "aggy.exe")
			portable := filepath.Join(home, "tools", "aggy.exe")
			for _, f := range []string{canonical, legacy, alias, portable} {
				if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(f, []byte("old executable"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			target := alias
			switch mode {
			case "local":
				target = canonical
			case "legacy":
				target = legacy
			case "portable":
				target = portable
			case "rollback":
				// Fail the last backup after both local files have been swapped.
				if err := os.MkdirAll(filepath.Join(alias+".old", "blocked"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			res, err := runInstallFixture(t, "windows", target, true)
			if mode == "rollback" {
				if err == nil || (res != nil && res.Updated) {
					t.Fatalf("expected failed update, got %+v err=%v", res, err)
				}
			} else {
				if err != nil || !res.Updated {
					t.Fatalf("result=%+v err=%v", res, err)
				}
				if mode != "portable" && res.TargetPath != canonical {
					t.Fatalf("service target=%q, want %q", res.TargetPath, canonical)
				}
			}
			for _, f := range []string{canonical, legacy, alias, portable} {
				want := "old executable"
				if mode != "rollback" && ((mode == "portable") == (f == portable)) {
					want = "new executable"
				}
				if data, err := os.ReadFile(f); err != nil || string(data) != want {
					t.Fatalf("%s = %q, want %q, err=%v", f, data, want, err)
				}
			}
		})
	}
}

func TestDarwinBundleUpdateRejectsForeignOrInvalidPackage(t *testing.T) {
	t.Setenv("AGY_CODESIGN_IDENTIFIER", "")
	for _, mode := range []string{"foreign", "wrong identifier", "wrong executable", "malformed", "metadata failure", "signing unavailable"} {
		t.Run(mode, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), macosapp.BundleDirName)
			target := macosapp.ExecutablePathInBundle(root)
			metadata := macosapp.RenderInfoPlist("1.7.0", macosapp.BundleIdentifier)
			switch mode {
			case "foreign":
				root = filepath.Join(filepath.Dir(root), "Host.app")
				target = filepath.Join(root, "Contents", "MacOS", "aggy")
			case "wrong identifier":
				metadata = macosapp.RenderInfoPlist("1.7.0", "org.example.other")
			case "wrong executable":
				metadata = strings.Replace(metadata, "<key>CFBundleExecutable</key>\n\t<string>AnGe-Gravity</string>", "<key>CFBundleExecutable</key>\n\t<string>Other</string>", 1)
			case "malformed":
				metadata = "<plist><dict>"
			case "metadata failure", "signing unavailable":
				if runtime.GOOS != "darwin" {
					t.Skip("bundle population requires macOS")
				}
				if mode == "signing unavailable" {
					// Empty command search path ensures the real signing tools cannot run.
					t.Setenv("PATH", t.TempDir())
					t.Setenv("AGY_CODESIGN_ID", "-")
				}
			}
			plist := macosapp.InfoPlistPathInBundle(root)
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("old executable"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(plist, []byte(metadata), 0644); err != nil {
				t.Fatal(err)
			}
			if mode == "metadata failure" {
				if err := os.Mkdir(plist+".tmp", 0755); err != nil {
					t.Fatal(err)
				}
			}
			res, err := runInstallFixture(t, "darwin", target, mode != "signing unavailable")
			if err == nil || (res != nil && res.Updated) {
				t.Fatalf("unexpected update: %+v err=%v", res, err)
			}
			if mode == "metadata failure" && !strings.Contains(err.Error(), "write Info.plist") {
				t.Fatalf("did not reach staged write: %v", err)
			}
			if mode == "signing unavailable" && !strings.Contains(err.Error(), "sign gateway bundle") {
				t.Fatalf("did not reach staged signing: %v", err)
			}
			for path, want := range map[string]string{target: "old executable", plist: metadata} {
				if got, err := os.ReadFile(path); err != nil || string(got) != want {
					t.Fatalf("%s unexpectedly changed, err=%v", path, err)
				}
			}
		})
	}
}

func TestProbeRunningGatewayVersionIPv6Only(t *testing.T) {
	if ver, ok := ProbeRunningGatewayVersion(0); ok || ver != "" {
		t.Fatalf("bad port reported success: version=%q ok=%t", ver, ok)
	}
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok","version":"1.8.0"}`)
	}))
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()
	if ver, ok := ProbeRunningGatewayVersion(ln.Addr().(*net.TCPAddr).Port); !ok || ver != "1.8.0" {
		t.Fatalf("version=%q ok=%t", ver, ok)
	}
}

func TestUpdateChecksExecutableVersionAndCancellationBeforeSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test executable uses a POSIX shell")
	}
	for _, tc := range []struct {
		name, output        string
		cancel, wantUpdated bool
	}{
		{"wrong release", "AnGe-Gravity (aggy) 1.8.10", false, false},
		{"brand only", "AnGe-Gravity", false, false},
		{"cancel at replacement", "AnGe-Gravity (aggy) 1.8.1", true, false},
		{"matching tag", "AnGe-Gravity (aggy) v1.8.1", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "aggy")
			if err := os.WriteFile(target, []byte("previous"), 0755); err != nil {
				t.Fatal(err)
			}
			asset := "multigravity-linux-amd64.tar.gz"
			payload := "#!/bin/sh\necho '" + tc.output + "'\n"
			archive := makeTarGz(t, "aggy", []byte(payload))
			srv := newInMemoryTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/org/repo/releases/download/v1.8.1/checksums.txt":
					fmt.Fprintf(w, "%s  %s\n", sha256Hex(archive), asset)
				case "/org/repo/releases/download/v1.8.1/" + asset:
					_, _ = w.Write(archive)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			res, err := Run(ctx, Options{
				CurrentVersion: "1.8.0", TargetVersion: "v1.8.1", Repo: "org/repo", GOOS: "linux", GOARCH: "amd64",
				TargetPath: target, Out: io.Discard, GitHubBaseURL: srv.URL, APIBaseURL: srv.URL, MirrorPrefixes: []string{},
				HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
				OnProgress: func(stage, _ string) {
					if tc.cancel && stage == "replacing" {
						cancel()
					}
				},
			})
			if (err == nil) != tc.wantUpdated || (res != nil && res.Updated) != tc.wantUpdated {
				t.Errorf("result=%+v err=%v", res, err)
			}
			if tc.cancel && err != context.Canceled {
				t.Errorf("canceled update err=%v", err)
			}
			want := "previous"
			if tc.wantUpdated {
				want = payload
			}
			if got, err := os.ReadFile(target); err != nil || string(got) != want {
				t.Errorf("target=%q want %q err=%v", got, want, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Fatalf("staging files left behind: %v (%v)", entries, err)
			}
		})
	}
}
