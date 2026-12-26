package macosapp

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	// AppName is the formal macOS application display name shown in System Settings and TCC dialogs.
	AppName = "AnGe-Gravity"
	// BundleDirName is the macOS .app bundle directory name.
	BundleDirName = "AnGe-Gravity.app"
	// ExecutableName is the CFBundleExecutable binary name under Contents/MacOS/.
	ExecutableName = "AnGe-Gravity"
	// BundleIdentifier matches the stable Apple code-signing identifier used by TCC.
	BundleIdentifier = "com.ange.gravity.agy"
	// IconFileName matches Contents/Resources/AppIcon.icns (without extension for CFBundleIconFile).
	IconFileName = "AppIcon"
)

// DefaultBundlePath returns ~/Applications/AnGe-Gravity.app for the given home directory.
func DefaultBundlePath(homeDir string) string {
	return filepath.Join(strings.TrimSpace(homeDir), "Applications", BundleDirName)
}

// ExecutablePathInBundle returns <bundlePath>/Contents/MacOS/AnGe-Gravity.
func ExecutablePathInBundle(bundlePath string) string {
	return filepath.Join(strings.TrimSpace(bundlePath), "Contents", "MacOS", ExecutableName)
}

// InfoPlistPathInBundle returns <bundlePath>/Contents/Info.plist.
func InfoPlistPathInBundle(bundlePath string) string {
	return filepath.Join(strings.TrimSpace(bundlePath), "Contents", "Info.plist")
}

// IconPathInBundle returns <bundlePath>/Contents/Resources/AppIcon.icns.
func IconPathInBundle(bundlePath string) string {
	return filepath.Join(strings.TrimSpace(bundlePath), "Contents", "Resources", IconFileName+".icns")
}

// BundleRootForExecutable checks whether exePath points to an executable inside a macOS .app bundle
// (i.e. <root>/<Name>.app/Contents/MacOS/<exe>) and returns <root>/<Name>.app.
func BundleRootForExecutable(exePath string) (string, bool) {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return "", false
	}
	slash := strings.TrimRight(strings.ReplaceAll(trimmed, "\\", "/"), "/")
	parts := strings.Split(slash, "/")
	if len(parts) < 4 {
		return "", false
	}
	n := len(parts)
	if !strings.EqualFold(parts[n-2], "MacOS") || !strings.EqualFold(parts[n-3], "Contents") {
		return "", false
	}
	bundleDir := parts[n-4]
	if !strings.HasSuffix(strings.ToLower(bundleDir), ".app") || len(bundleDir) <= 4 {
		return "", false
	}
	root := strings.Join(parts[:n-3], "/")
	if root == "" {
		return "", false
	}
	return filepath.Clean(root), true
}

// IsAppBundleExecutable reports whether exePath is the AnGe-Gravity macOS .app bundle executable.
func IsAppBundleExecutable(exePath string) bool {
	bundleRoot, ok := BundleRootForExecutable(exePath)
	if !ok {
		return false
	}
	bundleBase := strings.ToLower(filepath.Base(bundleRoot))
	exeBase := strings.ToLower(filepath.Base(strings.ReplaceAll(strings.TrimSpace(exePath), "\\", "/")))
	if bundleBase != strings.ToLower(BundleDirName) {
		return false
	}
	return exeBase == strings.ToLower(ExecutableName) || exeBase == "aggy"
}

func sanitizeVersion(version string) string {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if v == "" {
		return "1.0.0"
	}
	return v
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// RenderInfoPlist generates Contents/Info.plist for AnGe-Gravity.app with LSUIElement=true
// so macOS displays the full brand name and icon in Privacy & Security / Login Items
// without showing a Dock icon for the background gateway daemon.
func RenderInfoPlist(version, identifier string) string {
	ver := sanitizeVersion(version)
	id := strings.TrimSpace(identifier)
	if id == "" {
		id = BundleIdentifier
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>%s</string>
	<key>CFBundleExecutable</key>
	<string>%s</string>
	<key>CFBundleIconFile</key>
	<string>%s</string>
	<key>CFBundleIdentifier</key>
	<string>%s</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>%s</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>%s</string>
	<key>CFBundleVersion</key>
	<string>%s</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
`, xmlEscape(AppName), xmlEscape(ExecutableName), xmlEscape(IconFileName), xmlEscape(id), xmlEscape(AppName), xmlEscape(ver), xmlEscape(ver))
}
