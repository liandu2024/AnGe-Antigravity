package codex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestReview23R3_LocalTakeoverRejectedWhenCodexDisabledOrGuest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var (
		launchctlCalls atomic.Int32
		listerCalls    atomic.Int32
		quitterCalls   atomic.Int32
		openerCalls    atomic.Int32
	)

	svc := NewService(ServiceConfig{
		HomeDir:   t.TempDir(),
		CodexHome: t.TempDir(),
		GOOS:      "darwin",
		LaunchctlRunner: func(context.Context, bool) error {
			launchctlCalls.Add(1)
			return nil
		},
		ProcessLister: func(context.Context) ([]ProcessEntry, error) {
			listerCalls.Add(1)
			return nil, nil
		},
		DesktopQuitter: func(context.Context, string, []int) error {
			quitterCalls.Add(1)
			return nil
		},
		DesktopOpener: func(context.Context, string) error {
			openerCalls.Add(1)
			return nil
		},
	})
	defer svc.Stop()

	totalTakeoverSideEffects := func() int32 {
		return launchctlCalls.Load() + listerCalls.Load() + quitterCalls.Load() + openerCalls.Load()
	}

	handler := NewHandler(svc)

	t.Run("disabled_engine_returns_503_with_zero_takeover_side_effects", func(t *testing.T) {
		if svc.IsEnabled() {
			t.Fatalf("expected newly constructed Service to start disabled")
		}
		req := httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("POST /gateway/codex/takeover when disabled = %d, want 503 (body=%s)", rec.Code, rec.Body.String())
		}
		if got := totalTakeoverSideEffects(); got != 0 {
			t.Fatalf("disabled takeover must trigger 0 side effects, got %d (launchctl=%d lister=%d quitter=%d opener=%d)",
				got, launchctlCalls.Load(), listerCalls.Load(), quitterCalls.Load(), openerCalls.Load())
		}
		var errBody map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("expected JSON error body, got %q: %v", rec.Body.String(), err)
		}
		if errBody["error"] != "codex_engine_disabled" {
			t.Fatalf("expected error=codex_engine_disabled, got %+v", errBody)
		}
	})

	t.Run("guest_lan_caller_returns_403_with_zero_takeover_side_effects", func(t *testing.T) {
		before := totalTakeoverSideEffects()
		svc.mu.Lock()
		svc.enabled = true
		svc.mu.Unlock()
		defer func() {
			svc.mu.Lock()
			svc.enabled = false
			svc.mu.Unlock()
		}()

		req := httptest.NewRequest(http.MethodPost, "/gateway/codex/takeover", nil)
		guestCtx := context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
			DeviceID:   "lan-192.168.1.88",
			DeviceName: "LAN Guest",
			Platform:   "lan",
		})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req.WithContext(guestCtx))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("POST /gateway/codex/takeover by LAN guest = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
		}
		if got := totalTakeoverSideEffects() - before; got != 0 {
			t.Fatalf("guest takeover must trigger 0 side effects, got %d", got)
		}
	})
}
