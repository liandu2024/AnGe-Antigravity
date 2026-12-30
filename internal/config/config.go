package config

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultAntigravityIcon is the public URL for the Antigravity icon in this repository.
const DefaultAntigravityIcon = "https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/web/icons/icon-192.png"

// DefaultAPNSRelayURL is empty by default so no outbound traffic is sent to any third-party public relay.
const DefaultAPNSRelayURL = ""

// NotificationConfig holds settings for push notifications (APNs / FCM / Webhook).
type NotificationConfig struct {
	Enabled       bool
	IconURL       string
	Group         string
	SoundAction   string
	SoundComplete string

	// APNs (iOS Native Push & Live Activity) fields
	APNSEnabled             bool
	APNSRelayURL            string // Stateless APNs relay endpoint (defaults to DefaultAPNSRelayURL)
	APNSKeyPath             string // Direct APNs .p8 ECDSA P-256 auth key file path (zero third-party relay)
	APNSKeyID               string // Apple 10-char APNs Key ID
	APNSTeamID              string // Apple 10-char Developer Team ID
	APNSBundleID            string // iOS App Bundle Identifier (defaults to com.ange.gravity)
	LiveActivityPushEnabled bool   // Enable remote Dynamic Island / Live Activity updates via APNs
	PushStorePath           string // Persisted push token store path (defaults to ~/.multigravity/push_devices.json)
	PushRedact              bool   // Strip session titles, commands, paths, and text previews from outgoing push relays

	// Standard Web Push (RFC 8030 + VAPID RFC 8292) fields
	WebPushVAPIDPath string // Auto-generated ECDSA P-256 VAPID keypair path
	WebPushStorePath string // Persisted Web Push subscription store path
	WebPushSubject   string // VAPID sub claim (mailto: or https:)

	// FCM (Android Push) fields
	FCMEnabled     bool
	FCMServerKey   string // Legacy FCM Server Key
	FCMDeviceToken string // Android device registration token
	FCMEndpoint    string // Custom FCM endpoint (defaults to https://fcm.googleapis.com/fcm/send)
}

// GetDataDir returns the active configuration and data directory (~/.agy, AGY_DATA_DIR, or MULTIGRAVITY_DATA_DIR).
func GetDataDir() string {
	if custom := strings.TrimSpace(os.Getenv("AGY_DATA_DIR")); custom != "" {
		return custom
	}
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")); custom != "" {
		return custom
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".agy"
	}
	return filepath.Join(home, ".agy")
}

// LoadDotEnv searches for a .env file in standard locations
// (explicit env, CWD, ~/.agy/.env, binary directory)
// and populates environment variables that are not already set.
func LoadDotEnv(paths ...string) {
	searchPaths := make([]string, 0, len(paths)+8)
	searchPaths = append(searchPaths, paths...)

	if custom := os.Getenv("AGY_ENV"); custom != "" {
		searchPaths = append(searchPaths, custom)
	}
	if custom := os.Getenv("MULTIGRAVITY_ENV"); custom != "" {
		searchPaths = append(searchPaths, custom)
	}

	// 1. Current directory and parent (for local development)
	searchPaths = append(searchPaths, ".env", "../.env")

	// 2. Global user directory (~/.agy/.env)
	if home, err := os.UserHomeDir(); err == nil {
		searchPaths = append(searchPaths, filepath.Join(home, ".agy", ".env"))
	}

	// 3. Executable directory and parent
	if execPath, err := os.Executable(); err == nil {
		searchPaths = append(searchPaths, filepath.Join(filepath.Dir(execPath), ".env"))
		searchPaths = append(searchPaths, filepath.Join(filepath.Dir(execPath), "..", ".env"))
	}

	for _, p := range searchPaths {
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			parseEnvFile(p)
		}
	}
}

// parseEnvSetting is shared by startup and the concurrent-save rollback path.
func parseEnvSetting(raw string) (key, value string, active bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	key, value, ok := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return "", "", false
	}
	value = strings.TrimSpace(value)
	if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[0] == value[n-1] {
		value = value[1 : n-1]
	}
	return key, value, true
}

func parseEnvFile(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return
	}
	defer file.Close()

	// SEC: Enforce restrictive permissions on .env files if they contain sensitive secrets
	if fi, err := file.Stat(); err == nil {
		if fi.Mode().Perm()&0077 != 0 {
			_ = os.Chmod(filename, 0600)
		}
	}

	// Skip binary files containing NUL bytes so corrupted files do not pollute env.
	// Validate the entire input before publishing any settings, including on read errors.
	data, err := io.ReadAll(file)
	if err != nil {
		return
	}
	lines, err := splitEnvLinesLossless(data)
	if err != nil {
		return
	}
	for _, line := range lines {
		if key, val, ok := parseEnvSetting(line); ok && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

// GetNotificationConfig parses environment variables and returns a NotificationConfig.
func GetNotificationConfig() NotificationConfig {
	fcmServerKey := strings.TrimSpace(os.Getenv("FCM_SERVER_KEY"))
	fcmDeviceToken := strings.TrimSpace(os.Getenv("FCM_DEVICE_TOKEN"))
	fcmEndpoint := strings.TrimSpace(os.Getenv("FCM_ENDPOINT"))
	if fcmEndpoint == "" {
		fcmEndpoint = "https://fcm.googleapis.com/fcm/send"
	}

	fcmEnabled := fcmServerKey != "" && fcmDeviceToken != ""
	if v := os.Getenv("FCM_ENABLE"); v != "" {
		vLower := strings.ToLower(v)
		fcmEnabled = (vLower == "1" || vLower == "true" || vLower == "yes")
	}

	// Enabled if explicitly set or if FCM is configured (APNs dynamically activates when iOS devices register)
	enabled := fcmEnabled
	if v := os.Getenv("NOTIFICATION_ENABLE"); v != "" {
		vLower := strings.ToLower(v)
		enabled = (vLower == "1" || vLower == "true" || vLower == "yes")
	}

	icon := os.Getenv("NOTIFICATION_ICON")
	if icon == "" {
		icon = DefaultAntigravityIcon
	}

	group := os.Getenv("NOTIFICATION_GROUP")
	if group == "" {
		group = "Antigravity"
	}

	soundAction := "alarm"
	soundComplete := "glass"

	apnsRelayURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APNS_RELAY_URL")), "/")
	if apnsRelayURL == "" {
		apnsRelayURL = DefaultAPNSRelayURL
	}
	apnsKeyPath := strings.TrimSpace(os.Getenv("APNS_KEY_PATH"))
	apnsKeyID := strings.TrimSpace(os.Getenv("APNS_KEY_ID"))
	apnsTeamID := strings.TrimSpace(os.Getenv("APNS_TEAM_ID"))
	apnsBundleID := strings.TrimSpace(os.Getenv("APNS_BUNDLE_ID"))
	if apnsBundleID == "" {
		apnsBundleID = "com.ange.gravity"
	}
	hasDirectAPNs := apnsKeyPath != "" && apnsKeyID != "" && apnsTeamID != ""

	// Enable APNs when either direct .p8 key credentials or a custom APNS_RELAY_URL are configured.
	apnsAvailable := hasDirectAPNs || apnsRelayURL != ""
	apnsEnabled := apnsAvailable
	if v := strings.TrimSpace(os.Getenv("APNS_ENABLED")); v != "" {
		vLower := strings.ToLower(v)
		apnsEnabled = apnsAvailable && (vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on")
	} else if v := strings.TrimSpace(os.Getenv("APNS_ENABLE")); v != "" {
		vLower := strings.ToLower(v)
		apnsEnabled = apnsAvailable && (vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on")
	}

	liveActivityPushEnabled := apnsEnabled
	if v := strings.TrimSpace(os.Getenv("LIVE_ACTIVITY_PUSH_ENABLED")); v != "" {
		vLower := strings.ToLower(v)
		liveActivityPushEnabled = apnsEnabled && (vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on")
	}

	pushStorePath := strings.TrimSpace(os.Getenv("MULTIGRAVITY_PUSH_STORE_PATH"))
	if pushStorePath == "" {
		pushStorePath = filepath.Join(GetDataDir(), "push_devices.json")
	}

	webPushVAPIDPath := strings.TrimSpace(os.Getenv("MGY_WEBPUSH_VAPID_PATH"))
	if webPushVAPIDPath == "" {
		webPushVAPIDPath = filepath.Join(GetDataDir(), "vapid_keys.json")
	}
	webPushStorePath := strings.TrimSpace(os.Getenv("MGY_WEBPUSH_STORE_PATH"))
	if webPushStorePath == "" {
		webPushStorePath = filepath.Join(GetDataDir(), "web_push_subs.json")
	}
	webPushSubject := strings.TrimSpace(os.Getenv("MGY_WEBPUSH_SUBJECT"))
	if webPushSubject == "" {
		if ddns := strings.TrimSpace(os.Getenv("DDNS_HOST")); ddns != "" {
			webPushSubject = "mailto:push@" + ddns
		} else {
			webPushSubject = "mailto:push@ange-gravity.local"
		}
	}

	pushRedact := envBoolAny("MGY_PUSH_REDACT", "PUSH_REDACT", "APNS_REDACT")

	return NotificationConfig{
		Enabled:                 enabled,
		IconURL:                 icon,
		Group:                   group,
		SoundAction:             soundAction,
		SoundComplete:           soundComplete,
		APNSEnabled:             apnsEnabled,
		APNSRelayURL:            apnsRelayURL,
		APNSKeyPath:             apnsKeyPath,
		APNSKeyID:               apnsKeyID,
		APNSTeamID:              apnsTeamID,
		APNSBundleID:            apnsBundleID,
		LiveActivityPushEnabled: liveActivityPushEnabled,
		PushStorePath:           pushStorePath,
		PushRedact:              pushRedact,
		WebPushVAPIDPath:        webPushVAPIDPath,
		WebPushStorePath:        webPushStorePath,
		WebPushSubject:          webPushSubject,
		FCMEnabled:              fcmEnabled,
		FCMServerKey:            fcmServerKey,
		FCMDeviceToken:          fcmDeviceToken,
		FCMEndpoint:             fcmEndpoint,
	}
}

// RedactFCMKey masks sensitive FCM server keys or tokens for logs.
func RedactFCMKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if len(raw) <= 8 {
		return "***"
	}
	return raw[:4] + "..." + raw[len(raw)-4:]
}

// GetPublicURL returns the optional external reverse-proxy / direct HTTPS URL
// configured via MULTIGRAVITY_PUBLIC_URL, MGY_PUBLIC_URL, or PUBLIC_URL.
func GetPublicURL() string {
	for _, key := range []string{"MULTIGRAVITY_PUBLIC_URL", "MGY_PUBLIC_URL", "PUBLIC_URL"} {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			return strings.TrimRight(raw, "/")
		}
	}
	return ""
}

// GetTrustedProxies returns the list of trusted reverse-proxy IPs or CIDRs
// configured via MULTIGRAVITY_TRUSTED_PROXIES, MGY_TRUSTED_PROXIES, or TRUSTED_PROXIES.
func GetTrustedProxies() []string {
	for _, key := range []string{"MULTIGRAVITY_TRUSTED_PROXIES", "MGY_TRUSTED_PROXIES", "TRUSTED_PROXIES"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// GetTrustLAN reports whether LAN clients are trusted without requiring pairing tokens.
// Controlled via MULTIGRAVITY_TRUST_LAN, TRUST_LAN, or ALLOW_LAN. Defaults to false (secure pairing required).
func GetTrustLAN() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_TRUST_LAN")))
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(os.Getenv("TRUST_LAN")))
	}
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(os.Getenv("ALLOW_LAN")))
	}
	return v == "1" || v == "true" || v == "yes"
}

// DefaultGatewayName returns a clean human-readable display name for this host gateway.
// Respects MGY_GATEWAY_NAME / MULTIGRAVITY_GATEWAY_NAME when explicitly set; otherwise derives from os.Hostname().
func DefaultGatewayName() string {
	raw := strings.TrimSpace(os.Getenv("MGY_GATEWAY_NAME"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_GATEWAY_NAME"))
	}
	if raw == "" {
		if h, err := os.Hostname(); err == nil {
			raw = strings.TrimSpace(h)
		}
	}
	lower := strings.ToLower(raw)
	for _, suffix := range []string{".localdomain", ".local", ".lan", ".home"} {
		if strings.HasSuffix(lower, suffix) && len(raw) > len(suffix) {
			raw = raw[:len(raw)-len(suffix)]
			break
		}
	}
	raw = strings.TrimSpace(raw)
	runes := []rune(raw)
	if len(runes) > 24 {
		raw = string(runes[:24])
	}
	return raw
}

func envBoolAny(keys ...string) bool {
	for _, key := range keys {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		return raw == "1" || raw == "true" || raw == "yes" || raw == "on"
	}
	return false
}

// GetForceE2EE reports whether external/proxied requests on the main HTTP server
// must be strictly gated by E2EE (MGY_FORCE_E2EE=1).
func GetForceE2EE() bool {
	return envBoolAny("MGY_FORCE_E2EE", "MULTIGRAVITY_FORCE_E2EE")
}

// GetStrictE2EEReplay reports whether legacy E2EE requests without replay timestamps/IDs
// should be rejected (MGY_E2EE_STRICT_REPLAY=1).
func GetStrictE2EEReplay() bool {
	return envBoolAny("MGY_E2EE_STRICT_REPLAY", "MULTIGRAVITY_E2EE_STRICT_REPLAY")
}

// GetEnableIPv6 reports whether the gateway should bind a dual-stack IPv4/IPv6 TCP socket
// instead of the default IPv4-only ("tcp4") listener.
// Controlled via MULTIGRAVITY_ENABLE_IPV6 or MGY_ENABLE_IPV6. Defaults to false.
func GetEnableIPv6() bool {
	return envBoolAny("MULTIGRAVITY_ENABLE_IPV6", "MGY_ENABLE_IPV6")
}

// DefaultTLSPort is the default dedicated HTTPS listen port when native TLS cert/key are configured.
const DefaultTLSPort = 58943

// TLSConfig holds optional native HTTPS listener settings for direct DDNS / IPv6 access without a reverse proxy.
type TLSConfig struct {
	CertFile string
	KeyFile  string
	Port     int
}

// Enabled reports whether both certificate and private key paths are configured.
func (c TLSConfig) Enabled() bool {
	return strings.TrimSpace(c.CertFile) != "" && strings.TrimSpace(c.KeyFile) != ""
}

// GetTLSConfig parses optional native TLS listener settings from environment variables.
func GetTLSConfig() TLSConfig {
	certFile := strings.TrimSpace(os.Getenv("MGY_TLS_CERT"))
	if certFile == "" {
		certFile = strings.TrimSpace(os.Getenv("MULTIGRAVITY_TLS_CERT"))
	}
	keyFile := strings.TrimSpace(os.Getenv("MGY_TLS_KEY"))
	if keyFile == "" {
		keyFile = strings.TrimSpace(os.Getenv("MULTIGRAVITY_TLS_KEY"))
	}
	port := DefaultTLSPort
	for _, key := range []string{"MGY_TLS_PORT", "MULTIGRAVITY_TLS_PORT"} {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			if p, err := strconv.Atoi(raw); err == nil && p > 0 && p <= 65535 {
				port = p
				break
			}
		}
	}
	return TLSConfig{
		CertFile: certFile,
		KeyFile:  keyFile,
		Port:     port,
	}
}

// GetAutoStartCLI reports whether mgy should automatically spawn and supervise
// `agy --csrf_token=<random-uuid> remote-control serve` when no suitable upstream
// instance is available. Controlled via MGY_AUTO_START_CLI or MULTIGRAVITY_AUTO_START_CLI.
func GetAutoStartCLI() bool {
	return envBoolAny("MGY_AUTO_START_CLI", "MULTIGRAVITY_AUTO_START_CLI")
}

// GetCLIBinaryPath returns an optional explicit path to the Antigravity CLI binary
// (agy / antigravity-cli) configured via MGY_CLI_BINARY or MULTIGRAVITY_CLI_BINARY.
func GetCLIBinaryPath() string {
	if v := strings.TrimSpace(os.Getenv("MGY_CLI_BINARY")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_CLI_BINARY"))
}

// GetUpstreamCSRFToken returns an optional explicit CSRF token fallback configured via
// MGY_UPSTREAM_CSRF_TOKEN or MULTIGRAVITY_UPSTREAM_CSRF_TOKEN. Useful when a user launches
// an external agy / language_server with --csrf_token but OS privilege isolation hides its
// command line from process-table inspection.
func GetUpstreamCSRFToken() string {
	if v := strings.TrimSpace(os.Getenv("MGY_UPSTREAM_CSRF_TOKEN")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN"))
}

// GetAllowRemoteLaunch reports whether paired clients may trigger POST /gateway/upstream/launch
// to wake the local Antigravity Desktop / CLI upstream. Defaults to true; set
// MGY_ALLOW_REMOTE_LAUNCH=0 (or false/no/off) to disable remote launching completely.
func GetAllowRemoteLaunch() bool {
	for _, key := range []string{"MGY_ALLOW_REMOTE_LAUNCH", "MULTIGRAVITY_ALLOW_REMOTE_LAUNCH"} {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		switch raw {
		case "0", "false", "no", "off":
			return false
		case "1", "true", "yes", "on":
			return true
		}
	}
	return true
}

// GetAutoLaunchUpstream returns the opt-in automatic upstream launch policy when an active
// client RPC encounters antigravity_not_running. Returns "desktop", "cli", or "off" (default).
// Controlled via MGY_AUTO_LAUNCH_UPSTREAM or MULTIGRAVITY_AUTO_LAUNCH_UPSTREAM.
func GetAutoLaunchUpstream() string {
	for _, key := range []string{"MGY_AUTO_LAUNCH_UPSTREAM", "MULTIGRAVITY_AUTO_LAUNCH_UPSTREAM"} {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		switch raw {
		case "desktop", "app":
			return "desktop"
		case "cli":
			return "cli"
		case "0", "false", "no", "off":
			return "off"
		}
	}
	return "off"
}

// GetDesktopAppPath returns an optional host-configured path to the Antigravity Desktop
// bundle or executable via MGY_DESKTOP_APP_PATH or MULTIGRAVITY_DESKTOP_APP_PATH.
func GetDesktopAppPath() string {
	if v := strings.TrimSpace(os.Getenv("MGY_DESKTOP_APP_PATH")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_DESKTOP_APP_PATH"))
}
