package e2ee

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelayGuardMiddleware_AllowsChatGPTWorkbenchAndBlocksPlaintextCodexAPI(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	guarded := RelayGuardMiddleware(inner)

	for _, allowedPath := range []string{
		"/chatgpt",
		"/chatgpt/",
		"/_chatgpt/assets/app.js?v=1",
		"/_chatgpt/assets/app.css?v=1",
		"/admin",
		"/admin/",
		"/admin?embed=1",
		"/admin.css?v=9",
		"/admin.js?v=9",
	} {
		req := httptest.NewRequest(http.MethodGet, allowedPath, nil)
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on relay static path %s, got %d: %s", allowedPath, rec.Code, rec.Body.String())
		}
	}

	// Plaintext /gateway/codex/*, /internal/codex-daemon-rpc/*, and /api/v1/admin/* APIs over relay MUST require E2EE / reject with 426
	for _, blockedPath := range []string{
		"/gateway/codex/status",
		"/gateway/codex/threads",
		"/gateway/codex/task-reads",
		"/gateway/codex/ws",
		"/internal/codex-daemon-rpc/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		"/api/v1/admin/status",
		"/api/v1/admin/config",
	} {
		req := httptest.NewRequest(http.MethodGet, blockedPath, nil)
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusUpgradeRequired {
			t.Fatalf("expected 426 on plaintext relay API %s, got %d", blockedPath, rec.Code)
		}
	}
}
