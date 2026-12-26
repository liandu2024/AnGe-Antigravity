package e2ee

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReview23_H04_RelayGuardShellAllowlistVsDeepCascadeBlock(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("shell:" + r.URL.RequestURI()))
	})
	guarded := RelayGuardMiddleware(inner)

	allowedShells := []string{
		"/desktop?cascade=cas-demo&node=node-a&gw=g1",
		"/chatgpt?thread=b&node=node-b&gw=g1",
	}
	for _, target := range allowedShells {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("H04 RelayGuard: %s returned %d (%s), want 200 shell pass-through", target, rec.Code, rec.Body.String())
		}
	}

	blockedDeepPaths := []string{
		"/desktop/c/cas-demo",
		"/c/cx_b",
	}
	for _, target := range blockedDeepPaths {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusUpgradeRequired {
			t.Fatalf("H04 RelayGuard: deep path %s returned %d, want 426 Upgrade Required", target, rec.Code)
		}
		var errBody map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "e2ee_required" {
			t.Fatalf("H04 RelayGuard: deep path %s expected error=e2ee_required, got %s", target, rec.Body.String())
		}
	}
}
