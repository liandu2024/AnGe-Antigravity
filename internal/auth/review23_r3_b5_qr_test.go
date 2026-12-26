package auth

import (
	"net/url"
	"testing"
)

func TestReview23_R3_B5_M01_M02_PairingURIAmbiguityAndFCFDHostClassification(t *testing.T) {
	// 1. Public domains starting with "fc" or "fd" must NEVER be misclassified as IPv6 ULA private hosts.
	for _, pubHost := range []string{"fdocs.example.com", "fcloud.example.com", "fc.example.org", "fd-api.example.net"} {
		if isHostLoopbackOrPrivate(pubHost) {
			t.Fatalf("isHostLoopbackOrPrivate(%q) = true, want false", pubHost)
		}
		if IsPrivateLANAddr(pubHost) {
			t.Fatalf("IsPrivateLANAddr(%q) = true, want false", pubHost)
		}
		if isAmbiguousLocalPairingHost(pubHost) {
			t.Fatalf("isAmbiguousLocalPairingHost(%q) = true, want false", pubHost)
		}
	}

	// Real IPv6 ULA (fc00::/7) and link-local (fe80::/10) literals MUST still be private/local.
	for _, privV6 := range []string{"fd7a:115c:a1e0::1", "[fd7a:115c:a1e0::1]", "fc00::1", "fe80::1"} {
		if !isAmbiguousLocalPairingHost(privV6) {
			t.Fatalf("isAmbiguousLocalPairingHost(%q) = false, want true", privV6)
		}
	}
	if isAmbiguousLocalPairingHost("2001:db8::10") {
		t.Fatalf("isAmbiguousLocalPairingHost(2001:db8::10) = true, want false")
	}

	// 2. Both CLI (GenerateMultiHostPairingURI) and Admin (BuildAdminPairingURI) must emit lossless
	// port/ssl combinations across public fc/fd domains, .local HTTPS, and plain-HTTP port 443.
	cases := []struct {
		host      string
		port      int
		ssl       bool
		wantPortQ string
		wantSSLQ  string
	}{
		{host: "fdocs.example.com", port: 443, ssl: true, wantPortQ: "", wantSSLQ: ""},
		{host: "fcloud.example.com", port: 443, ssl: true, wantPortQ: "", wantSSLQ: ""},
		{host: "box.local", port: 443, ssl: true, wantPortQ: "443", wantSSLQ: "1"},
		{host: "gw.example.com", port: 443, ssl: false, wantPortQ: "443", wantSSLQ: "0"},
		{host: "box.local", port: 443, ssl: false, wantPortQ: "443", wantSSLQ: "0"},
		{host: "gw.example.com", port: 58943, ssl: true, wantPortQ: "58943", wantSSLQ: "1"},
	}

	wantLAN := "http://192.168.50.9:59000"
	for _, tc := range cases {
		wantPrimary := formatPairingEndpointURL(tc.host, tc.port, tc.ssl)
		adminURI, gotPub, gotLAN := BuildAdminPairingURI(AdminPairingURIOptions{
			Code:        "test",
			PublicURL:   wantPrimary,
			LANHost:     "192.168.50.9",
			GatewayPort: 59000,
		})
		if gotPub != wantPrimary {
			t.Fatalf("BuildAdminPairingURI(%s:%d ssl=%v) pub = %q, want %q", tc.host, tc.port, tc.ssl, gotPub, wantPrimary)
		}
		if gotLAN != wantLAN {
			t.Fatalf("BuildAdminPairingURI(%s:%d ssl=%v) lan = %q, want %q", tc.host, tc.port, tc.ssl, gotLAN, wantLAN)
		}

		cliURI := GenerateMultiHostPairingURI(MultiHostPairingParams{
			PrimaryHost: tc.host,
			Port:        tc.port,
			SSL:         tc.ssl,
			Code:        "test",
			LANHost:     wantLAN,
		})

		for label, rawURI := range map[string]string{"admin": adminURI, "cli": cliURI} {
			u, err := url.Parse(rawURI)
			if err != nil {
				t.Fatalf("%s url.Parse(%q): %v", label, rawURI, err)
			}
			q := u.Query()
			if got := q.Get("port"); got != tc.wantPortQ {
				t.Fatalf("%s (%s:%d ssl=%v) port query = %q, want %q (uri=%s)", label, tc.host, tc.port, tc.ssl, got, tc.wantPortQ, rawURI)
			}
			if got := q.Get("ssl"); got != tc.wantSSLQ {
				t.Fatalf("%s (%s:%d ssl=%v) ssl query = %q, want %q (uri=%s)", label, tc.host, tc.port, tc.ssl, got, tc.wantSSLQ, rawURI)
			}
			if got := q.Get("lan"); got != wantLAN {
				t.Fatalf("%s (%s:%d ssl=%v) lan query = %q, want %q (uri=%s)", label, tc.host, tc.port, tc.ssl, got, wantLAN, rawURI)
			}
			gotPrimary, gotFallback := simulateMobileParsePairingURI(t, rawURI)
			if gotPrimary != wantPrimary || gotFallback != wantLAN {
				t.Fatalf("%s (%s:%d ssl=%v) parsed (%q, %q), want (%q, %q) (uri=%s)",
					label, tc.host, tc.port, tc.ssl, gotPrimary, gotFallback, wantPrimary, wantLAN, rawURI)
			}
		}
	}
}
