package inspector

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestG01_InspectorStopCancelsInFlightScanAndBlocksLateResurrection(t *testing.T) {
	old := daemonDirOverride
	daemonDirOverride = t.TempDir()
	defer func() { daemonDirOverride = old }()

	i := NewInspector(25 * time.Millisecond)
	var scanCalls atomic.Int32
	i.findCandidatesFn = func(context.Context) processScanResult {
		scanCalls.Add(1)
		return processScanResult{Candidates: []processCandidate{{PID: 123, CSRFToken: "tok-1", Priority: 1}}}
	}
	i.findPortsFn = func(context.Context, int) ([]int, error) { return []int{4567}, nil }
	i.verifyPortSchemeFn = func(string, int, string) bool { return true }

	var (
		updMu   sync.Mutex
		updates []InstanceInfo
	)
	i.OnUpdate(func(info InstanceInfo) {
		updMu.Lock()
		updates = append(updates, info)
		updMu.Unlock()
	})

	i.Start()
	defer i.Stop()
	if cur := i.Current(); cur == nil || !cur.IsHealthy || cur.Port != 4567 {
		t.Fatalf("expected initial healthy instance on port 4567, got %+v", cur)
	}

	// Block an in-flight scan, invoke Stop(), verify scan context is canceled and late result cannot resurrect Current().
	arrived := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	var scanCtxCanceled atomic.Bool

	i.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	i.verifyPortSchemeFn = func(string, int, string) bool { return false }
	i.findCandidatesFn = func(ctx context.Context) processScanResult {
		select {
		case <-arrived:
		default:
			close(arrived)
		}
		select {
		case <-ctx.Done():
			scanCtxCanceled.Store(true)
		case <-release:
		}
		// Even if the subprocess returns a valid candidate right after Stop(), it must be discarded.
		i.verifyPortSchemeFn = func(string, int, string) bool { return true }
		return processScanResult{Candidates: []processCandidate{{PID: 321, CSRFToken: "tok-late", Priority: 1}}}
	}

	go func() {
		defer close(done)
		i.Scan()
	}()

	select {
	case <-arrived:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight scan did not begin")
	}

	updMu.Lock()
	updatesBeforeStop := len(updates)
	updMu.Unlock()

	go func() {
		time.Sleep(80 * time.Millisecond)
		close(release)
	}()

	i.Stop()

	// Stop() must synchronously broadcast an offline update to subscribers.
	updMu.Lock()
	gotOffline := len(updates) > updatesBeforeStop && (!updates[len(updates)-1].IsHealthy || updates[len(updates)-1].Port == 0)
	updMu.Unlock()
	if !gotOffline {
		t.Fatalf("G01: expected Stop() to synchronously publish offline InstanceInfo to subscribers; updates=%+v", updates)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight scan did not finish after Stop()")
	}

	if !scanCtxCanceled.Load() {
		t.Fatalf("G01: expected Stop() to cancel in-flight scan context")
	}
	if cur := i.Current(); cur != nil {
		t.Fatalf("G01: late scan resurrected instance after Stop(): %+v", cur)
	}

	// Re-enabling Start() must cleanly discover once and run at most one active polling loop.
	var restartHits atomic.Int32
	i.findCandidatesFn = func(context.Context) processScanResult {
		restartHits.Add(1)
		return processScanResult{Candidates: []processCandidate{{PID: 777, CSRFToken: "tok-new", Priority: 1}}}
	}
	i.findPortsFn = func(context.Context, int) ([]int, error) { return []int{5678}, nil }
	i.verifyPortSchemeFn = func(string, int, string) bool { return true }

	i.Start()
	i.Start() // idempotent second call must not spawn a second poller
	if cur := i.Current(); cur == nil || !cur.IsHealthy || cur.Port != 5678 {
		t.Fatalf("G01: expected re-started Inspector to discover port 5678, got %+v", cur)
	}
	time.Sleep(65 * time.Millisecond)
	i.Stop()
	hitsAtStop := restartHits.Load()
	time.Sleep(60 * time.Millisecond)
	if after := restartHits.Load(); after != hitsAtStop {
		t.Fatalf("G01: background scans continued after second Stop(): before=%d after=%d", hitsAtStop, after)
	}
}
