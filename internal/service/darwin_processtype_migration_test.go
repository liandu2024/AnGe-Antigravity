package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMigrateDarwinLaunchAgentUpgradesBackgroundProcessType(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "Applications", "AnGe-Gravity.app", "Contents", "MacOS")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(binDir, "AnGe-Gravity")
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	plistPath := DarwinPlistPath(home)
	if err := os.MkdirAll(filepath.Dir(plistPath), 0755); err != nil {
		t.Fatal(err)
	}
	rendered, err := RenderDarwinPlist(InstallConfig{
		DataDir:    filepath.Join(home, ".agy"),
		BinaryPath: binPath,
		Mode:       "run",
	}, home)
	if err != nil {
		t.Fatalf("RenderDarwinPlist: %v", err)
	}
	if !strings.Contains(rendered, "<key>ProcessType</key>\n\t<string>Interactive</string>") {
		t.Fatalf("RenderDarwinPlist must default to Interactive ProcessType, got:\n%s", rendered)
	}

	legacyPlist := strings.Replace(rendered, "<string>Interactive</string>", "<string>Background</string>", 1)
	if err := os.WriteFile(plistPath, []byte(legacyPlist), 0600); err != nil {
		t.Fatal(err)
	}

	env := MigrationEnv{
		HomeDir:       home,
		DataDir:       filepath.Join(home, ".agy"),
		NewBinaryPath: binPath,
		UID:           501,
		RunCmd: func(_ context.Context, _ time.Duration, _ string, _ ...string) (string, error) {
			return "", nil
		},
	}

	rep, err := MigrateDarwinLaunchAgent(context.Background(), env)
	if err != nil {
		t.Fatalf("MigrateDarwinLaunchAgent: %v", err)
	}
	if !rep.Migrated {
		t.Fatalf("expected legacy ProcessType=Background plist to migrate")
	}

	updatedBytes, err := os.ReadFile(plistPath)
	if err != nil {
		t.Fatalf("read migrated plist: %v", err)
	}
	if !strings.Contains(string(updatedBytes), "<key>ProcessType</key>\n\t<string>Interactive</string>") {
		t.Fatalf("migrated plist should contain ProcessType=Interactive, got:\n%s", string(updatedBytes))
	}

	// Second call must be a no-op once ProcessType is Interactive.
	rep2, err := MigrateDarwinLaunchAgent(context.Background(), env)
	if err != nil {
		t.Fatalf("second MigrateDarwinLaunchAgent: %v", err)
	}
	if rep2.Migrated {
		t.Fatalf("expected already-Interactive plist not to re-migrate")
	}
}
