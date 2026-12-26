package service

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/macosapp"
)

func TestDarwinPlistMigratesBareAggyToAppBundle(t *testing.T) {
	home := t.TempDir()
	oldBin := filepath.Join(home, ".local", "bin", "aggy")
	bundle := macosapp.DefaultBundlePath(home)
	newBin := macosapp.ExecutablePathInBundle(bundle)

	if err := os.MkdirAll(filepath.Dir(oldBin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(newBin), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newBin, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(newBin, oldBin); err != nil {
		t.Fatal(err)
	}

	plistPath := DarwinPlistPath(home)
	if err := os.MkdirAll(filepath.Dir(plistPath), 0755); err != nil {
		t.Fatal(err)
	}
	legacyPlist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.agy.gateway</string>
	<key>MultigravityManaged</key>
	<true/>
	<key>ProgramArguments</key>
	<array>
		<string>` + oldBin + `</string>
		<string>run</string>
		<string>-qr=false</string>
		<string>-log-file</string>
		<string>` + filepath.Join(home, ".agy", "logs", "service.log") + `</string>
	</array>
	<key>WorkingDirectory</key>
	<string>` + filepath.Join(home, ".agy") + `</string>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>/dev/null</string>
	<key>StandardErrorPath</key>
	<string>` + filepath.Join(home, ".agy", "logs", "service.boot.err") + `</string>
</dict>
</plist>
`
	if err := os.WriteFile(plistPath, []byte(legacyPlist), 0600); err != nil {
		t.Fatal(err)
	}

	rep, err := MigrateDarwinLaunchAgent(context.Background(), MigrationEnv{
		HomeDir:       home,
		DataDir:       filepath.Join(home, ".agy"),
		NewBinaryPath: newBin,
		UID:           501,
		RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
			return "", nil
		},
	})
	if err != nil {
		t.Fatalf("MigrateDarwinLaunchAgent: %v", err)
	}
	if !rep.Migrated || rep.OldBinaryPath != oldBin || rep.NewBinaryPath != newBin {
		t.Fatalf("unexpected migration report: %+v", rep)
	}

	gotBytes, err := os.ReadFile(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	var check any
	if err := xml.Unmarshal(gotBytes, &check); err != nil {
		t.Fatalf("migrated plist invalid XML: %v\n%s", err, got)
	}
	for _, want := range []string{
		"<string>" + newBin + "</string>",
		"<key>AssociatedBundleIdentifiers</key>",
		"<string>" + macosapp.BundleIdentifier + "</string>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("migrated plist missing %q:\n%s", want, got)
		}
	}

	// Re-running migration when already pointing to AnGe-Gravity.app must be a no-op.
	rep2, err := MigrateDarwinLaunchAgent(context.Background(), MigrationEnv{
		HomeDir:       home,
		DataDir:       filepath.Join(home, ".agy"),
		NewBinaryPath: newBin,
		UID:           501,
		RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
			return "", nil
		},
	})
	if err != nil {
		t.Fatalf("second MigrateDarwinLaunchAgent: %v", err)
	}
	if rep2.Migrated {
		t.Fatalf("expected second migration to be no-op, got %+v", rep2)
	}
}
