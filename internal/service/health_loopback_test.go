package service

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeHealthSingleFamily(t *testing.T) {
	for _, tc := range []struct{ network, addr, env string }{
		{"tcp6", "[::1]:0", ""}, {"tcp4", "127.0.0.1:0", "::1"},
	} {
		t.Run(tc.network, func(t *testing.T) {
			t.Setenv("MULTIGRAVITY_HOST", tc.env)
			ln, err := net.Listen(tc.network, tc.addr)
			if err != nil {
				if tc.network == "tcp6" {
					t.Skipf("IPv6 loopback unavailable: %v", err)
				}
				t.Fatal(err)
			}
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/healthz" {
					http.NotFound(w, r)
					return
				}
				_, _ = io.WriteString(w, `{"status":"ok","version":"single-family"}`)
			}))
			srv.Listener.Close()
			srv.Listener = ln
			srv.Start()
			defer srv.Close()
			if ok, v := ProbeHealth(ln.Addr().(*net.TCPAddr).Port); !ok || v != "single-family" {
				t.Fatalf("health=%t, version=%s", ok, v)
			}
		})
	}
}
