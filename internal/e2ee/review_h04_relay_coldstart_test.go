package e2ee

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestH04_RelayGuardAllowsWorkbenchQueryColdStartAndBlocksPlainCascadePath(t *testing.T) {
	guarded := RelayGuardMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("STATIC_SHELL_OK"))
	}))

	cases := []struct {
		target     string
		wantStatus int
	}{
		{target: "/desktop?cascade=sample", wantStatus: http.StatusOK},
		{target: "/chatgpt?thread=demo", wantStatus: http.StatusOK},
		{target: "/c/sample", wantStatus: http.StatusUpgradeRequired},
		{target: "/c/cx_demo", wantStatus: http.StatusUpgradeRequired},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != tc.wantStatus {
			t.Fatalf("RelayGuardMiddleware GET %s: status=%d, want %d (body=%s)", tc.target, rec.Code, tc.wantStatus, rec.Body.String())
		}
	}
}
