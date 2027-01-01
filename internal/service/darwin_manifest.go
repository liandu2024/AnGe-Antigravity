package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/macosapp"
)

// DarwinPlistPath returns ~/Library/LaunchAgents/com.agy.gateway.plist.
func DarwinPlistPath(homeDir string) string {
	return filepath.Join(homeDir, "Library", "LaunchAgents", DefaultDarwinLabel+".plist")
}

func xmlEscape(s string) (string, error) {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderDarwinPlist generates a macOS LaunchAgent plist for aggy.
func RenderDarwinPlist(cfg InstallConfig, homeDir string) (string, error) {
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return "", err
	}
	// Pass -log-file so in-process RotatingFileWriter enforces bounded rotation (40 MiB cap),
	// while keeping launchd StandardOutPath=/dev/null and StandardErrorPath=service.boot.err
	// to eliminate unbounded append and duplicate writes.
	args, err := BuildServiceArgs(norm, true)
	if err != nil {
		return "", err
	}

	progArgs := make([]string, 0, 1+len(args))
	progArgs = append(progArgs, norm.BinaryPath)
	progArgs = append(progArgs, args...)

	var progXML strings.Builder
	for _, a := range progArgs {
		esc, err := xmlEscape(a)
		if err != nil {
			return "", err
		}
		progXML.WriteString("\t\t<string>")
		progXML.WriteString(esc)
		progXML.WriteString("</string>\n")
	}

	escLabel, _ := xmlEscape(DefaultDarwinLabel)
	escBundleID, _ := xmlEscape(macosapp.BundleIdentifier)
	escWorkDir, _ := xmlEscape(norm.DataDir)
	escBootErrPath, _ := xmlEscape(BootErrLogPath(norm.LogPath))
	escHome, _ := xmlEscape(homeDir)

	pathParts := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	if strings.TrimSpace(homeDir) != "" {
		pathParts = append([]string{filepath.Join(homeDir, ".local", "bin")}, pathParts...)
	}
	escPath, _ := xmlEscape(strings.Join(pathParts, ":"))

	envSection := ""
	if strings.TrimSpace(homeDir) != "" {
		envSection = fmt.Sprintf(`	<key>EnvironmentVariables</key>
	<dict>
		<key>HOME</key>
		<string>%s</string>
		<key>PATH</key>
		<string>%s</string>
		<key>AGY_SERVICE_MANAGED</key>
		<string>1</string>
	</dict>
`, escHome, escPath)
	} else {
		envSection = fmt.Sprintf(`	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>%s</string>
		<key>AGY_SERVICE_MANAGED</key>
		<string>1</string>
	</dict>
`, escPath)
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>MultigravityManaged</key>
	<true/>
	<key>AssociatedBundleIdentifiers</key>
	<array>
		<string>%s</string>
	</array>
	<key>ProgramArguments</key>
	<array>
%s	</array>
	<key>WorkingDirectory</key>
	<string>%s</string>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>5</integer>
	<key>ProcessType</key>
	<string>Interactive</string>
%s	<key>StandardOutPath</key>
	<string>/dev/null</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, escLabel, escBundleID, progXML.String(), escWorkDir, envSection, escBootErrPath)

	return plist, nil
}

func extractPlistFirstProgramArg(plist string) string {
	idx := strings.Index(plist, "<key>ProgramArguments</key>")
	if idx < 0 {
		return ""
	}
	rest := plist[idx:]
	start := strings.Index(rest, "<string>")
	if start < 0 {
		return ""
	}
	rest = rest[start+len("<string>"):]
	end := strings.Index(rest, "</string>")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:end])
}
