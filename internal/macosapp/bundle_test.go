package macosapp

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBundlePathHelpers(t *testing.T) {
	home := "/Users/dev"
	bundle := DefaultBundlePath(home)
	if bundle != filepath.Join(home, "Applications", "AnGe-Gravity.app") {
		t.Fatalf("DefaultBundlePath = %q", bundle)
	}
	exe := ExecutablePathInBundle(bundle)
	if exe != filepath.Join(bundle, "Contents", "MacOS", "AnGe-Gravity") {
		t.Fatalf("ExecutablePathInBundle = %q", exe)
	}

	gotRoot, ok := BundleRootForExecutable(exe)
	if !ok || gotRoot != bundle {
		t.Fatalf("BundleRootForExecutable(%q) = (%q, %v), want (%q, true)", exe, gotRoot, ok, bundle)
	}
	if !IsAppBundleExecutable(exe) {
		t.Fatalf("expected IsAppBundleExecutable(%q) == true", exe)
	}

	for _, bare := range []string{
		"/Users/dev/.local/bin/aggy",
		"/usr/local/bin/aggy",
		"/Users/dev/Applications/Other.app/Contents/MacOS/Other",
		"",
	} {
		if IsAppBundleExecutable(bare) {
			t.Fatalf("expected IsAppBundleExecutable(%q) == false", bare)
		}
	}
	if _, ok := BundleRootForExecutable("/Users/dev/.local/bin/aggy"); ok {
		t.Fatal("bare binary must not match BundleRootForExecutable")
	}
}

func TestRenderInfoPlistValidXML(t *testing.T) {
	raw := RenderInfoPlist("v1.7.0", "")
	var parsed any
	if err := xml.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("invalid Info.plist XML: %v\n%s", err, raw)
	}
	for _, want := range []string{
		"<key>CFBundleDisplayName</key>",
		"<string>AnGe-Gravity</string>",
		"<key>CFBundleExecutable</key>",
		"<key>CFBundleIconFile</key>",
		"<string>AppIcon</string>",
		"<key>CFBundleIdentifier</key>",
		"<string>com.ange.gravity.agy</string>",
		"<key>CFBundleShortVersionString</key>",
		"<string>1.7.0</string>",
		"<key>LSUIElement</key>",
		"<true/>",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("Info.plist missing %q:\n%s", want, raw)
		}
	}
}

func TestDarwinEmbeddedIconAndBundlePopulation(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS embedded icon check")
	}
	icon := IconICNS()
	if len(icon) < 1024 || string(icon[:4]) != "icns" {
		t.Fatalf("invalid embedded AppIcon.icns (len=%d)", len(icon))
	}

	tmp := t.TempDir()
	srcBin := filepath.Join(tmp, "aggy")
	if err := os.WriteFile(srcBin, []byte("#!/bin/sh\necho ok\n"), 0755); err != nil {
		t.Fatal(err)
	}
	bundle := DefaultBundlePath(tmp)
	dstExe, err := PopulateBundleFromBinary(srcBin, bundle, "1.7.1", "")
	if err != nil {
		t.Fatalf("PopulateBundleFromBinary: %v", err)
	}
	if dstExe != ExecutablePathInBundle(bundle) {
		t.Fatalf("dstExe = %q", dstExe)
	}
	if fi, err := os.Stat(dstExe); err != nil || fi.Mode().Perm()&0111 == 0 {
		t.Fatalf("executable missing or not executable: err=%v", err)
	}
	plistBytes, err := os.ReadFile(InfoPlistPathInBundle(bundle))
	if err != nil {
		t.Fatalf("read Info.plist: %v", err)
	}
	if !strings.Contains(string(plistBytes), "<string>1.7.1</string>") {
		t.Fatalf("unexpected Info.plist version:\n%s", string(plistBytes))
	}
	iconBytes, err := os.ReadFile(IconPathInBundle(bundle))
	if err != nil {
		t.Fatalf("read AppIcon.icns: %v", err)
	}
	if len(iconBytes) != len(icon) || string(iconBytes[:4]) != "icns" {
		t.Fatalf("written AppIcon.icns mismatch")
	}
}
