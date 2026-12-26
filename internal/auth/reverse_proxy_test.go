package auth

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestTrustedProxies_ExtractClientIPAndEffectiveHost(t *testing.T) {
	t.Setenv("MULTIGRAVITY_TRUSTED_PROXIES", "192.168.1.1, 172.17.0.0/16")

	// Trusted LAN router reverse proxy
	req1 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req1.RemoteAddr = "192.168.1.1:43210"
	req1.Header.Set("X-Forwarded-For", "203.0.113.42, 172.17.0.2")
	if got := ExtractClientIP(req1); got != "203.0.113.42" {
		t.Fatalf("expected rightmost untrusted XFF 203.0.113.42, got %q", got)
	}

	// Trusted Docker bridge proxy using RFC 7239 Forwarded header
	req2 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req2.RemoteAddr = "172.17.0.5:51234"
	req2.Header.Set("Forwarded", `for=198.51.100.9;proto=https;host="agy.example.com:8443"`)
	if got := ExtractClientIP(req2); got != "198.51.100.9" {
		t.Fatalf("expected Forwarded for= 198.51.100.9, got %q", got)
	}
	if !IsHTTPSRequest(req2) {
		t.Fatalf("expected Forwarded proto=https to be recognized as HTTPS")
	}
	if got := EffectiveRequestHost(req2); got != "agy.example.com:8443" {
		t.Fatalf("expected EffectiveRequestHost agy.example.com:8443, got %q", got)
	}

	// Untrusted peer cannot spoof forwarding headers
	req3 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req3.RemoteAddr = "192.168.1.99:43210"
	req3.Host = "192.168.1.10:58900"
	req3.Header.Set("X-Forwarded-For", "8.8.8.8")
	req3.Header.Set("X-Forwarded-Host", "evil.example.com")
	if got := ExtractClientIP(req3); got != "192.168.1.99" {
		t.Fatalf("untrusted peer must not spoof IP, got %q", got)
	}
	if got := EffectiveRequestHost(req3); got != "192.168.1.10:58900" {
		t.Fatalf("untrusted peer must not override EffectiveRequestHost, got %q", got)
	}
}

func TestReverseProxy_HighPortCSRFAndWSOrigin(t *testing.T) {
	t.Setenv("MULTIGRAVITY_TRUSTED_PROXIES", "127.0.0.1/32,192.168.1.1")

	// Case 1: Nginx on high port with `proxy_set_header Host $host;` (port stripped from Host)
	reqNginx := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", nil)
	reqNginx.RemoteAddr = "192.168.1.1:50000"
	reqNginx.Host = "agy.example.com"
	reqNginx.Header.Set("X-Forwarded-Proto", "https")
	reqNginx.Header.Set("Origin", "https://agy.example.com:58943")
	reqNginx.Header.Set("Sec-Fetch-Site", "same-origin")
	if !CookieWriteCSRFOK(reqNginx) {
		t.Fatalf("expected proxied high-port same-hostname POST to pass CSRF check")
	}
	if !CookieWSOriginOK(reqNginx) {
		t.Fatalf("expected proxied high-port same-hostname WS to pass Origin check")
	}

	// Case 2: Cross-site attacker on sibling subdomain MUST still be rejected
	reqEvil := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", nil)
	reqEvil.RemoteAddr = "192.168.1.1:50000"
	reqEvil.Host = "agy.example.com"
	reqEvil.Header.Set("X-Forwarded-Proto", "https")
	reqEvil.Header.Set("Origin", "https://evil.example.com:58943")
	reqEvil.Header.Set("Sec-Fetch-Site", "same-site")
	if CookieWriteCSRFOK(reqEvil) {
		t.Fatalf("expected sibling subdomain cross-origin POST to be rejected")
	}
	if CookieWSOriginOK(reqEvil) {
		t.Fatalf("expected sibling subdomain WS to be rejected")
	}

	// Case 3: MULTIGRAVITY_PUBLIC_URL auto-whitelists Origin
	t.Setenv("MULTIGRAVITY_PUBLIC_URL", "https://custom-proxy.example.org:9443")
	reqPub := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqPub.Host = "127.0.0.1:58900"
	reqPub.Header.Set("Origin", "https://custom-proxy.example.org:9443")
	if !CookieWriteCSRFOK(reqPub) {
		t.Fatalf("expected MULTIGRAVITY_PUBLIC_URL origin to pass CSRF check")
	}
}

func TestTailscaleCGNATPrivateClassification(t *testing.T) {
	if !IsPrivateLANAddr("100.64.0.1:58900") || !IsPrivateLANAddr("100.127.255.254:1234") {
		t.Fatalf("expected Tailscale CGNAT 100.64.0.0/10 to be classified as private LAN")
	}
	if IsPrivateLANAddr("100.63.255.254:58900") || IsPrivateLANAddr("100.128.0.1:58900") {
		t.Fatalf("addresses outside 100.64.0.0/10 must not be classified as private LAN")
	}
}

func TestAdminConsole_SetupBoundaryGuard(t *testing.T) {
	dir, _ := isolateAdminTestEnv(t)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "admin-init-secret-token")
	store, err := NewAuthStore(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	defer h.Close()
	ac, err := NewAdminConsole(dir, h, 58900, "1.3.2")
	if err != nil {
		t.Fatal(err)
	}
	defer ac.Close()

	body := []byte(`{"password":"secret123","confirm_password":"secret123"}`)

	// 1. Proxied request without admin token must be blocked from taking over initial setup
	reqProxied := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", bytes.NewReader(body))
	reqProxied.RemoteAddr = "127.0.0.1:41000"
	reqProxied.Host = "agy.example.com"
	reqProxied.Header.Set("X-Forwarded-For", "203.0.113.77")
	reqProxied.Header.Set("X-Forwarded-Proto", "https")
	reqProxied.Header.Set("Origin", "https://agy.example.com")
	rrProxied := httptest.NewRecorder()
	ac.HandleHTTP(rrProxied, reqProxied)
	if rrProxied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthenticated proxied admin setup, got %d: %s", rrProxied.Code, rrProxied.Body.String())
	}

	// 2. Direct private LAN request succeeds
	reqLAN := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", bytes.NewReader(body))
	reqLAN.RemoteAddr = "192.168.1.25:41000"
	reqLAN.Host = "192.168.1.10:58900"
	reqLAN.Header.Set("Origin", "http://192.168.1.10:58900")
	rrLAN := httptest.NewRecorder()
	ac.HandleHTTP(rrLAN, reqLAN)
	if rrLAN.Code != http.StatusOK {
		t.Fatalf("expected 200 for direct private LAN admin setup, got %d: %s", rrLAN.Code, rrLAN.Body.String())
	}
}
