package inspector

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type stubDiscoverer struct {
	cur *InstanceInfo
}

func (s *stubDiscoverer) Current() *InstanceInfo {
	if s.cur == nil {
		return nil
	}
	cp := *s.cur
	return &cp
}

func (s *stubDiscoverer) Scan() *InstanceInfo         { return s.Current() }
func (s *stubDiscoverer) Start()                      {}
func (s *stubDiscoverer) Stop()                       {}
func (s *stubDiscoverer) OnUpdate(func(InstanceInfo)) {}

func TestProbeAntigravityPreflightOnlineAndInstalledIdle(t *testing.T) {
	// 1. Online language_server -> ready + version
	online := &stubDiscoverer{
		cur: &InstanceInfo{
			PID:       1234,
			Port:      59001,
			IsHealthy: true,
			Version:   "2.43.0",
		},
	}
	res := ProbeAntigravityPreflight(online, "")
	if !res.CanEnable || res.State != "ready" || !strings.Contains(res.Summary, "2.43.0") {
		t.Fatalf("expected ready with version, got %+v", res)
	}

	// 2. Offline language_server with explicit executable agy CLI -> installed_idle
	tmpDir := t.TempDir()
	fakeAgy := filepath.Join(tmpDir, "agy")
	if err := os.WriteFile(fakeAgy, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake agy: %v", err)
	}
	idleRes := ProbeAntigravityPreflight(&stubDiscoverer{}, fakeAgy)
	if !idleRes.CanEnable || idleRes.State != "installed_idle" {
		t.Fatalf("expected installed_idle when agy CLI exists, got %+v", idleRes)
	}
}

func TestInspectorStartStopRestartable(t *testing.T) {
	daemonDirOverride = t.TempDir()
	defer func() { daemonDirOverride = "" }()

	insp := NewInspector(50 * time.Millisecond)
	insp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }
	insp.findPortsFn = func(context.Context, int) ([]int, error) {
		return []int{59999}, nil
	}
	insp.verifyPortSchemeFn = func(scheme string, port int, token string) bool {
		return port == 59999 && token == "tok-1"
	}
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.SetManagedCandidateProvider(func() *ManagedCandidate {
		return &ManagedCandidate{PID: 4321, CSRFToken: "tok-1", IsCLI: true}
	})

	insp.Start()
	if cur := insp.Current(); cur == nil || !cur.IsHealthy || cur.Port != 59999 {
		t.Fatalf("expected healthy instance after first Start(), got %+v", cur)
	}

	insp.Stop()
	if cur := insp.Current(); cur != nil {
		t.Fatalf("expected Stop() to clear cached current instance, got %+v", cur)
	}

	// Restarting after dynamic /admin re-enable must succeed without panicking on closed stopCh.
	insp.Start()
	if cur := insp.Current(); cur == nil || !cur.IsHealthy || cur.Port != 59999 {
		t.Fatalf("expected healthy instance after second Start(), got %+v", cur)
	}
	insp.Stop()
}
