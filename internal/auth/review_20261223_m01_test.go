package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"testing"

	"antigravity-mobile/internal/e2ee"
)

func TestReview23_M01_SessionAndAdminShareEndpointNormalization(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "review23-admin-token")

	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	gwID, err := e2ee.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}

	h := NewAuthHandler(store, NewPairingManager(), "192.168.50.9", 59000, false)
	defer h.Close()
	h.SetE2EEIdentity(gwID)
	h.SetEndpoints("192.168.50.9", "")
	pubHost := testPubDomain()
	pubURL := testHTTPSURL(pubHost + ":58943")
	h.SetPublicAccess(pubURL, true)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	req.Header.Set("Authorization", "Bearer review23-admin-token")
	rr := httptest.NewRecorder()
	h.HandleNewPairingSession(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("HandleNewPairingSession HTTP = %d: %s", rr.Code, rr.Body.String())
	}

	var sessionResp struct {
		Code string `json:"code"`
		URI  string `json:"uri"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &sessionResp); err != nil {
		t.Fatalf("unmarshal session response: %v", err)
	}

	sessParsed, err := url.Parse(sessionResp.URI)
	if err != nil {
		t.Fatalf("url.Parse(session.URI): %v", err)
	}
	sessQuery := sessParsed.Query()

	// CLI metadata (platform & E2EE pk) must remain intact.
	if gotPlat := sessQuery.Get("platform"); gotPlat != runtime.GOOS {
		t.Fatalf("session URI platform = %q, want %q (uri=%s)", gotPlat, runtime.GOOS, sessionResp.URI)
	}
	if gotPK := sessQuery.Get("pk"); gotPK != gwID.PublicKeyB64() {
		t.Fatalf("session URI pk = %q, want %q", gotPK, gwID.PublicKeyB64())
	}

	wantLANURL := testHTTPURL("192.168.50.9:59000")
	if gotLAN := sessQuery.Get("lan"); gotLAN != wantLANURL {
		t.Fatalf("session URI lan = %q, want full URL %q (uri=%s)", gotLAN, wantLANURL, sessionResp.URI)
	}

	adminURI, gotAdminPub, gotAdminLAN := BuildAdminPairingURI(AdminPairingURIOptions{
		Code:        sessionResp.Code,
		PublicURL:   pubURL,
		LANHost:     "192.168.50.9",
		GatewayPort: 59000,
	})
	if gotAdminPub != pubURL || gotAdminLAN != wantLANURL {
		t.Fatalf("BuildAdminPairingURI resolved (%q, %q), want (%q, %q)", gotAdminPub, gotAdminLAN, pubURL, wantLANURL)
	}

	sessPrimary, sessFallback := simulateMobileParsePairingURI(t, sessionResp.URI)
	adminPrimary, adminFallback := simulateMobileParsePairingURI(t, adminURI)

	if sessPrimary != pubURL || adminPrimary != pubURL {
		t.Fatalf("primary mismatch: session=%q admin=%q want=%q", sessPrimary, adminPrimary, pubURL)
	}
	if sessFallback != wantLANURL || adminFallback != wantLANURL {
		t.Fatalf("fallback mismatch: session=%q admin=%q want=%q", sessFallback, adminFallback, wantLANURL)
	}
}

func TestReview23_M01_LocalHTTPSExplicitlyEncodesSSLAndPort443(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "review23-admin-token")

	cases := []struct {
		name           string
		publicURL      string
		wantPrimaryURL string
	}{
		{
			name:           "mdns_dot_local_https_default_443",
			publicURL:      testHTTPSURL("box.local"),
			wantPrimaryURL: testHTTPSURL("box.local"),
		},
		{
			name:           "dot_lan_https_default_443",
			publicURL:      testHTTPSURL("nas.lan"),
			wantPrimaryURL: testHTTPSURL("nas.lan"),
		},
		{
			name:           "home_arpa_https_default_443",
			publicURL:      testHTTPSURL("gw.home.arpa"),
			wantPrimaryURL: testHTTPSURL("gw.home.arpa"),
		},
		{
			name:           "single_label_internal_https_default_443",
			publicURL:      testHTTPSURL("macbook"),
			wantPrimaryURL: testHTTPSURL("macbook"),
		},
		{
			name:           "private_ipv4_https_default_443",
			publicURL:      testHTTPSURL("192.168.50.20"),
			wantPrimaryURL: testHTTPSURL("192.168.50.20"),
		},
		{
			name:           "private_ipv6_https_default_443",
			publicURL:      testHTTPSURL("[fd7a:115c:a1e0::1]"),
			wantPrimaryURL: testHTTPSURL("[fd7a:115c:a1e0::1]"),
		},
	}

	wantLAN := testHTTPURL("192.168.50.9:59000")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adminURI, gotPub, gotLAN := BuildAdminPairingURI(AdminPairingURIOptions{
				Code:        "demo",
				PublicURL:   tc.publicURL,
				LANHost:     "192.168.50.9",
				GatewayPort: 59000,
			})
			if gotPub != tc.wantPrimaryURL {
				t.Fatalf("BuildAdminPairingURI public = %q, want %q", gotPub, tc.wantPrimaryURL)
			}
			if gotLAN != wantLAN {
				t.Fatalf("BuildAdminPairingURI lan = %q, want %q", gotLAN, wantLAN)
			}

			uAdmin, err := url.Parse(adminURI)
			if err != nil {
				t.Fatalf("url.Parse(adminURI): %v", err)
			}
			if uAdmin.Query().Get("ssl") != "1" || uAdmin.Query().Get("port") != "443" {
				t.Fatalf("expected explicit ssl=1 and port=443 in adminURI %s", adminURI)
			}
			gotAdminPrimary, gotAdminFallback := simulateMobileParsePairingURI(t, adminURI)
			if gotAdminPrimary != tc.wantPrimaryURL || gotAdminFallback != wantLAN {
				t.Fatalf("admin parsed (%q, %q), want (%q, %q) from %s",
					gotAdminPrimary, gotAdminFallback, tc.wantPrimaryURL, wantLAN, adminURI)
			}

			// Verify CLI HandleNewPairingSession produces the exact same primary & fallback resolution.
			store, err := NewAuthStore(t.TempDir() + "/auth.json")
			if err != nil {
				t.Fatalf("NewAuthStore: %v", err)
			}
			defer store.Close()

			h := NewAuthHandler(store, NewPairingManager(), "192.168.50.9", 59000, false)
			defer h.Close()
			h.SetEndpoints("192.168.50.9", "")
			h.SetPublicAccess(tc.publicURL, true)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
			req.Header.Set("Authorization", "Bearer review23-admin-token")
			rr := httptest.NewRecorder()
			h.HandleNewPairingSession(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("HandleNewPairingSession HTTP = %d", rr.Code)
			}
			var resp struct {
				URI string `json:"uri"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			uSess, err := url.Parse(resp.URI)
			if err != nil {
				t.Fatalf("url.Parse(sessionURI): %v", err)
			}
			if uSess.Query().Get("ssl") != "1" || uSess.Query().Get("port") != "443" {
				t.Fatalf("expected explicit ssl=1 and port=443 in sessionURI %s", resp.URI)
			}
			gotSessPrimary, gotSessFallback := simulateMobileParsePairingURI(t, resp.URI)
			if gotSessPrimary != tc.wantPrimaryURL || gotSessFallback != wantLAN {
				t.Fatalf("session parsed (%q, %q), want (%q, %q) from %s",
					gotSessPrimary, gotSessFallback, tc.wantPrimaryURL, wantLAN, resp.URI)
			}
		})
	}
}
