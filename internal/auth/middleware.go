package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	saltOnce   sync.Once
	cachedSalt string
)

func getTokenSalt() string {
	saltOnce.Do(func() {
		if s := strings.TrimSpace(os.Getenv("AUTH_SALT")); s != "" {
			cachedSalt = s
			return
		}
		cachedSalt = loadOrCreateAuthSalt("")
	})
	return cachedSalt
}

func loadOrCreateAuthSalt(storePath string) string {
	dir := ""
	if storePath != "" {
		dir = filepath.Dir(storePath)
	} else {
		dir = DefaultDataDir()
	}
	saltPath := filepath.Join(dir, "auth_salt")
	if b, err := os.ReadFile(saltPath); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		slog.Error("❌ [Auth] crypto/rand.Read failed to generate salt", "err", err)
		return ""
	}
	s := hex.EncodeToString(raw)
	_ = os.MkdirAll(dir, 0700)
	_ = os.WriteFile(saltPath, []byte(s+"\n"), 0600)
	return s
}

// HashToken computes a salted SHA-256 hash of a raw session/credential token.
func HashToken(rawToken string) string {
	salt := getTokenSalt()
	h := sha256.New()
	h.Write([]byte(salt))
	h.Write([]byte(":"))
	h.Write([]byte(rawToken))
	return "s256:" + hex.EncodeToString(h.Sum(nil))
}

type contextKey string

const (
	DeviceContextKey contextKey = "auth_device"
	DeviceCookieName            = "agy_dt"
	SidecarSessionCookieName    = "agy_sidecar_st"
)

// PairedDevice is retained purely as a lightweight compatibility carrier attached alongside
// Principal in request context so existing stream/push helpers can identify the caller session.
type PairedDevice struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	LastSeenIP string    `json:"last_seen_ip"`
}

// DefaultDataDir returns the active configuration and data directory (~/.agy, AGY_DATA_DIR, or MULTIGRAVITY_DATA_DIR).
func DefaultDataDir() string {
	if custom := strings.TrimSpace(os.Getenv("AGY_DATA_DIR")); custom != "" {
		return ResolvePath(custom)
	}
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")); custom != "" {
		return ResolvePath(custom)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".agy"
	}
	return filepath.Join(home, ".agy")
}

// ResolvePath resolves leading ~ to the current user's home directory.
func ResolvePath(path string) string {
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, err := os.UserHomeDir()
		if err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// CleanIP extracts the IP address from a remote address (which may contain a port).
func CleanIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return remoteAddr
}

// isDesktopI18nCatalogPath matches strict read-only Antigravity 2.41+ catalog paths (`/i18n/<locale>.json`).
func isDesktopI18nCatalogPath(path string) bool {
	if !strings.HasPrefix(path, "/i18n/") || !strings.HasSuffix(path, ".json") {
		return false
	}
	locale := path[len("/i18n/") : len(path)-len(".json")]
	if len(locale) == 0 || len(locale) > 32 {
		return false
	}
	for i := 0; i < len(locale); i++ {
		c := locale[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return false
		}
	}
	return true
}

// DeviceFromContext retrieves the compatibility device/session carrier from request context.
func DeviceFromContext(ctx context.Context) (*PairedDevice, bool) {
	dev, ok := ctx.Value(DeviceContextKey).(*PairedDevice)
	return dev, ok
}

// BearerToken extracts the raw token from Authorization: Bearer only (never query).
func BearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

// ConstantTimeTokenEquals compares two tokens in constant time without leaking token length.
func ConstantTimeTokenEquals(got, want string) bool {
	if want == "" || got == "" {
		return false
	}
	gotSum := sha256.Sum256([]byte(got))
	wantSum := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(gotSum[:], wantSum[:]) == 1
}

func requestIsHTTPS(r *http.Request) bool {
	return IsHTTPSRequest(r)
}

func setJSONReadDeadline(w http.ResponseWriter) {
	if w == nil {
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))
}

type staticHeaderItem struct {
	key string
	val string
}

var defaultSecurityHeaders = []staticHeaderItem{
	{"X-Content-Type-Options", "nosniff"},
	{"X-Frame-Options", "DENY"},
	{"Referrer-Policy", "strict-origin-when-cross-origin"},
	{"Permissions-Policy", "camera=(self), microphone=(self), geolocation=()"},
	{"Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://www.gstatic.com https://fonts.googleapis.com; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: blob: https:; media-src 'self' data: blob: https:; connect-src 'self' https: ws: wss: blob: data:; frame-src 'self' https://*.scf.usercontent.goog blob: data:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"},
}

const defaultHSTSValue = "max-age=31536000; includeSubDomains"

const sidecarSameOriginCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://www.gstatic.com https://fonts.googleapis.com; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: blob: https:; media-src 'self' data: blob: https:; connect-src 'self' https: ws: wss: blob: data:; frame-src 'self' https://*.scf.usercontent.goog blob: data:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

const mcpAppFrameCSP = "default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval' https:; style-src 'unsafe-inline' https:; font-src data: https:; img-src data: blob: https:; media-src data: blob: https:; connect-src https:; frame-src 'self' about: blob: data: https:; base-uri https:; object-src 'none'; form-action 'none'; frame-ancestors 'self'"

// SecurityHeadersMiddleware injects defensive HTTP security response headers.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		isSidecarUI := strings.HasPrefix(r.URL.Path, "/gateway/sidecar-ui/")
		isAdminPage := r.URL.Path == "/admin" || r.URL.Path == "/admin/"
		embedMode := r.URL.Query().Get("mgy_settings_embed")
		isSettingsEmbedPage := (r.URL.Path == "/chatgpt" && embedMode == "chatgpt") ||
			(r.URL.Path == "/desktop" && embedMode == "antigravity")
		isMcpAppFrame := r.URL.Path == "/gateway/mcp/app/frame"
		for i := 0; i < len(defaultSecurityHeaders); i++ {
			item := defaultSecurityHeaders[i]
			if isSidecarUI || isAdminPage || isSettingsEmbedPage {
				if item.key == "X-Frame-Options" {
					h.Set(item.key, "SAMEORIGIN")
					continue
				}
				if item.key == "Content-Security-Policy" {
					h.Set(item.key, sidecarSameOriginCSP)
					continue
				}
			} else if isMcpAppFrame {
				if item.key == "X-Frame-Options" {
					h.Set(item.key, "SAMEORIGIN")
					continue
				}
				if item.key == "Content-Security-Policy" {
					h.Set(item.key, mcpAppFrameCSP)
					continue
				}
			}
			h.Set(item.key, item.val)
		}
		if IsHTTPSRequest(r) {
			h.Set("Strict-Transport-Security", defaultHSTSValue)
		}
		next.ServeHTTP(w, r)
	})
}

// MaxBytesMiddleware wraps incoming request bodies with http.MaxBytesReader to mitigate OOM / body flooding attacks.
func MaxBytesMiddleware(maxBytes int64, next http.Handler) http.Handler {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024
	}
	return MaxBytesMiddlewareFunc(func(*http.Request) int64 { return maxBytes }, next)
}

// MaxBytesMiddlewareFunc wraps incoming request bodies with a per-request http.MaxBytesReader ceiling.
// Returning a value <= 0 falls back to the 64 MiB default safety limit.
func MaxBytesMiddlewareFunc(limitForRequest func(*http.Request) int64, next http.Handler) http.Handler {
	const defaultLimit int64 = 64 * 1024 * 1024
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			limit := defaultLimit
			if limitForRequest != nil {
				v := limitForRequest(r)
				if v < 0 {
					next.ServeHTTP(w, r)
					return
				}
				if v > 0 {
					limit = v
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// isWebSocketPath reports whether path is a gateway WebSocket endpoint that may authenticate with a
// one-time ticket (browsers cannot set headers on WebSocket connections).
func isWebSocketPath(path string) bool {
	return path == "/connect-websocket" ||
		path == "/voice/ws" ||
		path == "/gateway/events" ||
		path == "/gateway/codex/ws" ||
		path == "/gateway/rpc-mux" ||
		path == "/gateway/terminal/stream" ||
		path == "/gateway/audio/dictate" ||
		strings.HasPrefix(path, "/gateway/cascade/stream")
}

// isWSUpgradeRequest reports whether r carries WebSocket upgrade indicators rather than being
// a plain HTTP GET/HEAD health-priming probe.
func isWSUpgradeRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.Method == http.MethodConnect {
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") {
		return true
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key")) != "" ||
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")), "websocket") {
		return true
	}
	return false
}

// cookieConnectWSPrimeOriginOK validates same-origin headers on a non-upgrade GET/HEAD priming
// fetch to /connect-websocket.
func cookieConnectWSPrimeOriginOK(r *http.Request) bool {
	if r == nil {
		return false
	}
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
		if sfs != "same-origin" && sfs != "none" {
			return false
		}
	}
	if strings.TrimSpace(r.Header.Get("Origin")) != "" {
		return CookieWSOriginOK(r)
	}
	return true
}
