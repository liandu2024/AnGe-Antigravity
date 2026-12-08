package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckWebSocketOrigin_PrivateAndReverseProxy(t *testing.T) {
	t.Setenv("MULTIGRAVITY_TRUSTED_PROXIES", "127.0.0.1/32,192.168.1.1")

	cases := []struct {
		name         string
		remoteAddr   string
		host         string
		origin       string
		secFetchSite string
		headers      map[string]string
		want         bool
	}{
		{
			name:       "Tailscale CGNAT IPv4 same-origin allowed",
			remoteAddr: "100.88.1.20:54321",
			host:       "100.88.1.10:58900",
			origin:     "http://100.88.1.10:58900",
			want:       true,
		},
		{
			name:       "Tailscale MagicDNS .ts.net same-origin allowed",
			remoteAddr: "100.88.1.20:54321",
			host:       "macbook.tail1234.ts.net:58900",
			origin:     "https://macbook.tail1234.ts.net:58900",
			want:       true,
		},
		{
			name:         "Reverse proxy custom domain same-origin allowed without preconfigured ALLOWED_ORIGINS",
			remoteAddr:   "127.0.0.1:54321",
			host:         "agy.example.com",
			origin:       "https://agy.example.com",
			secFetchSite: "same-origin",
			headers: map[string]string{
				"X-Forwarded-For":   "203.0.113.5",
				"X-Forwarded-Proto": "https",
				"X-Forwarded-Host":  "agy.example.com",
			},
			want: true,
		},
		{
			name:         "Reverse proxy custom domain on high port allowed",
			remoteAddr:   "192.168.1.1:54321",
			host:         "agy.example.com",
			origin:       "https://agy.example.com:8443",
			secFetchSite: "same-origin",
			headers: map[string]string{
				"X-Forwarded-For":   "203.0.113.5",
				"X-Forwarded-Proto": "https",
				"X-Forwarded-Host":  "agy.example.com:8443",
			},
			want: true,
		},
		{
			name:         "Reverse proxy cross-site CSWSH rejected",
			remoteAddr:   "127.0.0.1:54321",
			host:         "agy.example.com",
			origin:       "https://attacker.example.net",
			secFetchSite: "cross-site",
			headers: map[string]string{
				"X-Forwarded-For":   "203.0.113.5",
				"X-Forwarded-Proto": "https",
				"X-Forwarded-Host":  "agy.example.com",
			},
			want: false,
		},
		{
			name:       "Direct public IP cross-origin rejected",
			remoteAddr: "203.0.113.9:54321",
			host:       "203.0.113.1:58900",
			origin:     "http://203.0.113.1:58900",
			want:       false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/gateway/events", nil)
			req.RemoteAddr = tc.remoteAddr
			req.Host = tc.host
			req.Header.Set("Upgrade", "websocket")
			req.Header.Set("Origin", tc.origin)
			if tc.secFetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.secFetchSite)
			}
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if got := CheckWebSocketOrigin(req); got != tc.want {
				t.Fatalf("CheckWebSocketOrigin() = %v, want %v", got, tc.want)
			}
		})
	}
}
