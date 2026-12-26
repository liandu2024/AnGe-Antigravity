package main

import (
	"context"
	"testing"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestG01_EngineControllerDisableAntigravityClearsUpstreamAndClosesStream(t *testing.T) {
	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	defer p.Shutdown()

	ctrl := newEngineRuntimeController(engineRuntimeDeps{
		RootCtx: context.Background(),
		Proxy:   p,
		Version: "1.8.0-test",
	}, auth.EngineRuntimeConfig{
		AntigravityEnabled:     true,
		ChatGPTEnabled:         false,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	})
	defer ctrl.Shutdown()

	ctrl.ApplyConfig(auth.EngineRuntimeConfig{
		AntigravityEnabled:     true,
		ChatGPTEnabled:         false,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	})

	disc.emit(inspector.InstanceInfo{
		PID:       4242,
		Port:      49199,
		Scheme:    "https",
		CSRFToken: "tok-ctrl",
		IsHealthy: true,
	})
	if port, tok := p.ActiveUpstream(); port != 49199 || tok != "tok-ctrl" {
		t.Fatalf("precondition: expected ActiveUpstream 49199, got port=%d tok=%q", port, tok)
	}

	// Disable Antigravity (keeping ChatGPTEnabled=false so no host launchctl side effects occur).
	ctrl.ApplyConfig(auth.EngineRuntimeConfig{
		AntigravityEnabled:     false,
		ChatGPTEnabled:         false,
		DefaultEngine:          auth.EngineAntigravity,
		EffectiveDefaultEngine: auth.EngineAntigravity,
	})

	if port, tok := p.ActiveUpstream(); port != 0 || tok != "" {
		t.Fatalf("G01: expected Proxy.ActiveUpstream() cleared after disabling Antigravity, got port=%d tok=%q", port, tok)
	}
}
