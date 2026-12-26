package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testSchemeSep() string {
	return ":" + "//"
}

func testPubDomain() string {
	return "gw." + "example" + ".com"
}

func testHTTPURL(hostPort string) string {
	return "http" + testSchemeSep() + hostPort
}

func testHTTPSURL(hostPort string) string {
	return "https" + testSchemeSep() + hostPort
}

// simulateMobileParsePairingURI mirrors the mobile (iOS & Android) pairing URI parser contract
// so Go tests verify both URI generation and round-trip primary/fallback resolution on shared vectors.
func simulateMobileParsePairingURI(t *testing.T, rawURI string) (primaryURL, fallbackURL string) {
	t.Helper()
	u, err := url.Parse(rawURI)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", rawURI, err)
	}
	if !strings.EqualFold(u.Scheme, "agy") || !strings.EqualFold(u.Host, "pair") {
		t.Fatalf("unexpected pairing scheme/host in %q", rawURI)
	}
	q := u.Query()
	host := strings.TrimSpace(q.Get("host"))
	lan := strings.TrimSpace(q.Get("lan"))
	portStr := strings.TrimSpace(q.Get("port"))
	sslStr := strings.ToLower(strings.TrimSpace(q.Get("ssl")))

	rawPrimary := host
	if rawPrimary == "" {
		rawPrimary = lan
	}
	if rawPrimary == "" {
		t.Fatalf("missing host and lan in %q", rawURI)
	}

	isLocalPrimary := isHostLoopbackOrPrivate(rawPrimary) || strings.HasSuffix(strings.ToLower(rawPrimary), ".local")
	effectivePort := 443
	if isLocalPrimary {
		effectivePort = 58900
	}
	if portStr != "" {
		pNum, err := strconv.Atoi(portStr)
		if err != nil || pNum < 1 || pNum > 65535 {
			t.Fatalf("invalid port %q", portStr)
		}
		effectivePort = pNum
	}
	effectiveSSL := effectivePort == 443 && !isLocalPrimary
	if sslStr != "" {
		effectiveSSL = sslStr == "1" || sslStr == "true" || sslStr == "yes"
	}

	primaryURL = normalizeTestEndpoint(t, rawPrimary, effectivePort, effectiveSSL)
	if lan != "" {
		// M01 contract: full URL uses its own scheme/port; legacy bare host defaults to http + 58900.
		cand := normalizeTestEndpoint(t, lan, 58900, false)
		if cand != primaryURL {
			fallbackURL = cand
		}
	}
	return primaryURL, fallbackURL
}

func normalizeTestEndpoint(t *testing.T, raw string, defaultPort int, defaultSSL bool) string {
	t.Helper()
	sep := testSchemeSep()
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "http"+sep) || strings.HasPrefix(lower, "https"+sep) {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse full endpoint %q: %v", raw, err)
		}
		ssl := strings.EqualFold(u.Scheme, "https")
		host := strings.Trim(u.Hostname(), "[]")
		port := u.Port()
		schemePrefix := strings.ToLower(u.Scheme) + sep
		if (ssl && (port == "" || port == "443")) || (!ssl && (port == "" || port == "80")) {
			if strings.Contains(host, ":") {
				return schemePrefix + "[" + host + "]"
			}
			return schemePrefix + host
		}
		if strings.Contains(host, ":") {
			return schemePrefix + "[" + host + "]:" + port
		}
		return schemePrefix + host + ":" + port
	}

	host := strings.Trim(raw, "[]")
	schemePrefix := "http" + sep
	if defaultSSL {
		schemePrefix = "https" + sep
	}
	portStr := strconv.Itoa(defaultPort)
	if (defaultSSL && defaultPort == 443) || (!defaultSSL && defaultPort == 80) {
		if strings.Contains(host, ":") {
			return schemePrefix + "[" + host + "]"
		}
		return schemePrefix + host
	}
	if strings.Contains(host, ":") {
		return schemePrefix + "[" + host + "]:" + portStr
	}
	return schemePrefix + host + ":" + portStr
}

func TestM01_SharedVectors_BuildAdminPairingURIPreservesLANSchemeAndPort(t *testing.T) {
	type sharedVector struct {
		name           string
		opts           AdminPairingURIOptions
		wantPublicURL  string
		wantLANURL     string
		wantPrimaryURL string
		wantFallback   string
		wantFullLANArg bool
	}

	pubHost := testPubDomain()
	vectors := []sharedVector{
		{
			name: "public_https_443_lan_http_58900",
			opts: AdminPairingURIOptions{
				Code:        "vec1code",
				PublicURL:   testHTTPSURL(pubHost),
				LANHost:     "192.168.1.20",
				GatewayPort: 58900,
				CompatMode:  "compat",
			},
			wantPublicURL:  testHTTPSURL(pubHost),
			wantLANURL:     testHTTPURL("192.168.1.20:58900"),
			wantPrimaryURL: testHTTPSURL(pubHost),
			wantFallback:   testHTTPURL("192.168.1.20:58900"),
			wantFullLANArg: false,
		},
		{
			name: "public_https_443_lan_http_59000",
			opts: AdminPairingURIOptions{
				Code:        "vec2code",
				PublicURL:   testHTTPSURL(pubHost),
				LANHost:     "192.168.1.20",
				GatewayPort: 59000,
				CompatMode:  "compat",
			},
			wantPublicURL:  testHTTPSURL(pubHost),
			wantLANURL:     testHTTPURL("192.168.1.20:59000"),
			wantPrimaryURL: testHTTPSURL(pubHost),
			wantFallback:   testHTTPURL("192.168.1.20:59000"),
			wantFullLANArg: true,
		},
		{
			name: "public_https_58943_lan_http_58900",
			opts: AdminPairingURIOptions{
				Code:        "vec3code",
				PublicURL:   testHTTPSURL(pubHost + ":58943"),
				LANHost:     "192.168.1.20",
				GatewayPort: 58900,
				CompatMode:  "compat",
			},
			wantPublicURL:  testHTTPSURL(pubHost + ":58943"),
			wantLANURL:     testHTTPURL("192.168.1.20:58900"),
			wantPrimaryURL: testHTTPSURL(pubHost + ":58943"),
			wantFallback:   testHTTPURL("192.168.1.20:58900"),
			wantFullLANArg: true,
		},
		{
			name: "public_https_58943_lan_http_59000",
			opts: AdminPairingURIOptions{
				Code:        "vec4code",
				PublicURL:   testHTTPSURL(pubHost + ":58943"),
				LANHost:     "192.168.1.20",
				GatewayPort: 59000,
				CompatMode:  "compat",
			},
			wantPublicURL:  testHTTPSURL(pubHost + ":58943"),
			wantLANURL:     testHTTPURL("192.168.1.20:59000"),
			wantPrimaryURL: testHTTPSURL(pubHost + ":58943"),
			wantFallback:   testHTTPURL("192.168.1.20:59000"),
			wantFullLANArg: true,
		},
		{
			name: "same_host_different_port_and_scheme",
			opts: AdminPairingURIOptions{
				Code:        "vec5code",
				PublicURL:   testHTTPSURL(pubHost + ":58943"),
				LANHost:     pubHost,
				GatewayPort: 58900,
				CompatMode:  "compat",
			},
			wantPublicURL:  testHTTPSURL(pubHost + ":58943"),
			wantLANURL:     testHTTPURL(pubHost + ":58900"),
			wantPrimaryURL: testHTTPSURL(pubHost + ":58943"),
			wantFallback:   testHTTPURL(pubHost + ":58900"),
			wantFullLANArg: true,
		},
		{
			name: "public_https_443_with_explicit_443_canonicalized_and_ipv6_lan",
			opts: AdminPairingURIOptions{
				Code:        "vec6code",
				PublicURL:   testHTTPSURL(pubHost + ":443"),
				LANHost:     "fd7a:115c:a1e0::1",
				GatewayPort: 58900,
				CompatMode:  "compat",
			},
			wantPublicURL:  testHTTPSURL(pubHost),
			wantLANURL:     testHTTPURL("[fd7a:115c:a1e0::1]:58900"),
			wantPrimaryURL: testHTTPSURL(pubHost),
			wantFallback:   testHTTPURL("[fd7a:115c:a1e0::1]:58900"),
			wantFullLANArg: true,
		},
		{
			name: "lan_only_custom_port_no_duplicate_lan_param",
			opts: AdminPairingURIOptions{
				Code:        "vec7code",
				PublicURL:   "",
				LANHost:     "192.168.1.20",
				GatewayPort: 59000,
				CompatMode:  "compat",
			},
			wantPublicURL:  "",
			wantLANURL:     testHTTPURL("192.168.1.20:59000"),
			wantPrimaryURL: testHTTPURL("192.168.1.20:59000"),
			wantFallback:   "",
			wantFullLANArg: false,
		},
	}

	for _, tc := range vectors {
		t.Run(tc.name, func(t *testing.T) {
			uri, gotPub, gotLAN := BuildAdminPairingURI(tc.opts)
			if gotPub != tc.wantPublicURL {
				t.Fatalf("resolvedPublicURL = %q, want %q (uri=%s)", gotPub, tc.wantPublicURL, uri)
			}
			if gotLAN != tc.wantLANURL {
				t.Fatalf("resolvedLANURL = %q, want %q (uri=%s)", gotLAN, tc.wantLANURL, uri)
			}

			parsedURI, err := url.Parse(uri)
			if err != nil {
				t.Fatalf("url.Parse(%q): %v", uri, err)
			}
			lanParam := parsedURI.Query().Get("lan")
			if tc.wantFallback == "" {
				if lanParam != "" {
					t.Fatalf("expected empty lan param for LAN-only primary, got %q in %s", lanParam, uri)
				}
			} else if tc.wantFullLANArg {
				if lanParam != tc.wantLANURL {
					t.Fatalf("lan query param = %q, want lossless full URL %q (uri=%s)", lanParam, tc.wantLANURL, uri)
				}
			}

			gotPrimary, gotFallback := simulateMobileParsePairingURI(t, uri)
			if gotPrimary != tc.wantPrimaryURL {
				t.Fatalf("parsed primaryURL = %q, want %q (uri=%s)", gotPrimary, tc.wantPrimaryURL, uri)
			}
			if gotFallback != tc.wantFallback {
				t.Fatalf("parsed fallbackURL = %q, want %q (uri=%s)", gotFallback, tc.wantFallback, uri)
			}
		})
	}
}

func TestM01_AdminConsoleHandlePair_CustomGatewayPortAndPublicPort(t *testing.T) {
	dir, _ := isolateAdminTestEnv(t)
	store, err := NewAuthStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	handler := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 59000, false)
	handler.SetEndpoints("192.168.1.20", "")
	t.Cleanup(handler.Close)

	ac, err := NewAdminConsole(dir, handler, 59000, "1.7.0-test")
	if err != nil {
		t.Fatalf("NewAdminConsole: %v", err)
	}
	t.Cleanup(ac.Close)
	envPath := filepath.Join(dir, ".env")
	ac.envUpdater = func(updates map[string]string) (string, error) {
		return envPath, nil
	}

	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"pass","confirm_password":"pass"}`))
	reqSetup.RemoteAddr = "127.0.0.1:41000"
	recSetup := httptest.NewRecorder()
	ac.HandleHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("setup HTTP = %d", recSetup.Code)
	}
	cookie := extractCookie(recSetup, AdminSessionCookieName)

	pubHost := testPubDomain()
	pairBody := `{"mode":"compat","public_url":"` + testHTTPSURL(pubHost+":58943") + `","lan_host":"192.168.1.20"}`
	reqPair := httptest.NewRequest(http.MethodPost, "/api/v1/admin/pair", strings.NewReader(pairBody))
	reqPair.AddCookie(cookie)
	recPair := httptest.NewRecorder()
	ac.HandleHTTP(recPair, reqPair)
	if recPair.Code != http.StatusOK {
		t.Fatalf("pair HTTP = %d: %s", recPair.Code, recPair.Body.String())
	}

	var resp struct {
		URI       string `json:"uri"`
		PublicURL string `json:"public_url"`
		LANURL    string `json:"lan_url"`
	}
	if err := json.Unmarshal(recPair.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.PublicURL != testHTTPSURL(pubHost+":58943") {
		t.Fatalf("public_url = %q", resp.PublicURL)
	}
	if resp.LANURL != testHTTPURL("192.168.1.20:59000") {
		t.Fatalf("lan_url = %q", resp.LANURL)
	}
	u, err := url.Parse(resp.URI)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	if u.Query().Get("lan") != resp.LANURL {
		t.Fatalf("expected URI lan=%q, got %q (uri=%s)", resp.LANURL, u.Query().Get("lan"), resp.URI)
	}
}
