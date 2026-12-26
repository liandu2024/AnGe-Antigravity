package codex

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestC17_PerItemFileChangePreviewIsolation(t *testing.T) {
	store := NewStateStore(StateCallbacks{})
	defer store.Close()
	store.RememberThreadMeta("thr_c17", "Multi-File Refactor", "/repo")

	store.HandleNotification("turn/started", mustJSON(map[string]any{
		"threadId": "thr_c17",
		"turn":     map[string]any{"id": "turn_1", "status": "inProgress"},
	}))

	// Combined turn diff spans both alpha.go and beta.go
	combinedDiff := strings.Join([]string{
		"diff --git a/alpha.go b/alpha.go",
		"--- a/alpha.go",
		"+++ b/alpha.go",
		"@@ -1 +1 @@",
		"-old_alpha_line",
		"+new_alpha_only_secret_marker",
		"diff --git a/beta.go b/beta.go",
		"--- a/beta.go",
		"+++ b/beta.go",
		"@@ -1 +1 @@",
		"-old_beta_line",
		"+new_beta_only_marker",
	}, "\n")
	store.HandleNotification("turn/diff/updated", mustJSON(map[string]any{
		"threadId": "thr_c17",
		"turnId":   "turn_1",
		"diff":     combinedDiff,
	}))

	// item_a started with its own Changes for alpha.go
	store.HandleNotification("item/started", mustJSON(map[string]any{
		"threadId": "thr_c17",
		"turnId":   "turn_1",
		"item": map[string]any{
			"id":   "item_a",
			"type": "fileChange",
			"changes": []map[string]any{
				{
					"path": "/repo/alpha.go",
					"diff": "@@ -1 +1 @@\n-old_alpha_line\n+new_alpha_only_secret_marker",
				},
			},
		},
	}))

	// item_b started with path=/repo/beta.go (no inline diff on item/started, must slice ONLY beta.go from turn diff!)
	store.HandleNotification("item/started", mustJSON(map[string]any{
		"threadId": "thr_c17",
		"turnId":   "turn_1",
		"item": map[string]any{
			"id":   "item_b",
			"type": "fileChange",
			"changes": []map[string]any{
				{
					"path": "/repo/beta.go",
				},
			},
		},
	}))

	// item_c started for gamma.go which is NOT in turn diff and has no inline diff -> must NOT leak alpha.go or beta.go!
	store.HandleNotification("item/started", mustJSON(map[string]any{
		"threadId": "thr_c17",
		"turnId":   "turn_1",
		"item": map[string]any{
			"id":   "item_c",
			"type": "fileChange",
			"changes": []map[string]any{
				{
					"path": "/repo/gamma.go",
				},
			},
		},
	}))

	store.HandleServerRequest(json.RawMessage(`501`), "item/fileChange/requestApproval", mustJSON(map[string]any{
		"threadId":    "thr_c17",
		"turnId":      "turn_1",
		"itemId":      "item_a",
		"startedAtMs": 1001,
	}))
	store.HandleServerRequest(json.RawMessage(`502`), "item/fileChange/requestApproval", mustJSON(map[string]any{
		"threadId":    "thr_c17",
		"turnId":      "turn_1",
		"itemId":      "item_b",
		"startedAtMs": 1002,
	}))
	store.HandleServerRequest(json.RawMessage(`503`), "item/fileChange/requestApproval", mustJSON(map[string]any{
		"threadId":    "thr_c17",
		"turnId":      "turn_1",
		"itemId":      "item_c",
		"startedAtMs": 1003,
	}))

	approvals := store.PendingApprovals("thr_c17")
	if len(approvals) != 3 {
		t.Fatalf("expected 3 pending approvals, got %d", len(approvals))
	}

	byItem := make(map[string]*PendingApproval)
	for _, pa := range approvals {
		byItem[pa.ItemID] = pa
	}

	// 1. item_a must ONLY contain alpha.go diff, never beta.go
	paA := byItem["item_a"]
	if paA == nil || paA.Preview == nil {
		t.Fatalf("C17: item_a missing preview: %+v", paA)
	}
	if paA.Preview.DisplayPath != "alpha.go" {
		t.Fatalf("C17: item_a DisplayPath = %q, want \"alpha.go\"", paA.Preview.DisplayPath)
	}
	if !strings.Contains(paA.Preview.DiffPreview, "new_alpha_only_secret_marker") ||
		strings.Contains(paA.Preview.DiffPreview, "new_beta_only_marker") {
		t.Fatalf("C17: item_a preview leaked unrelated file diff:\n%s", paA.Preview.DiffPreview)
	}

	// 2. item_b must ONLY contain beta.go diff, never alpha.go!
	paB := byItem["item_b"]
	if paB == nil || paB.Preview == nil {
		t.Fatalf("C17: item_b missing preview: %+v", paB)
	}
	if paB.Preview.DisplayPath != "beta.go" {
		t.Fatalf("C17: item_b DisplayPath = %q, want \"beta.go\"", paB.Preview.DisplayPath)
	}
	if !strings.Contains(paB.Preview.DiffPreview, "new_beta_only_marker") ||
		strings.Contains(paB.Preview.DiffPreview, "new_alpha_only_secret_marker") {
		t.Fatalf("C17: item_b preview showed wrong file diff:\n%s", paB.Preview.DiffPreview)
	}

	// 3. item_c (gamma.go, no diff available yet) must NOT leak alpha.go or beta.go, and must mark preview unavailable!
	paC := byItem["item_c"]
	if paC == nil || paC.Preview == nil {
		t.Fatalf("C17: item_c missing preview metadata: %+v", paC)
	}
	if paC.Preview.DisplayPath != "gamma.go" {
		t.Fatalf("C17: item_c DisplayPath = %q, want \"gamma.go\"", paC.Preview.DisplayPath)
	}
	if paC.Preview.DiffPreview != "" {
		t.Fatalf("C17: item_c without per-item diff leaked unrelated turn diff:\n%s", paC.Preview.DiffPreview)
	}
	rawPreviewC, _ := json.Marshal(paC.Preview)
	if !strings.Contains(string(rawPreviewC), `"previewUnavailable":true`) {
		t.Fatalf("C17: item_c expected previewUnavailable:true when per-item diff is missing, got %s", string(rawPreviewC))
	}
}

func TestC17_TwoPhaseApprovalSubmittingConcurrentDedupDisconnectAndServerResolved(t *testing.T) {
	t.Run("concurrent_submit_sends_once_waits_for_server_resolved", func(t *testing.T) {
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		defer c2sR.Close()
		defer s2cW.Close()

		svc := NewService(ServiceConfig{GOOS: "darwin"})
		defer svc.Stop()
		conn := newRPCConn(c2sW, s2cR, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
		defer conn.Close()
		svc.mu.Lock()
		svc.enabled = true
		svc.conn = conn
		svc.mu.Unlock()

		var wireResponses atomic.Int32
		go func() {
			dec := json.NewDecoder(c2sR)
			for {
				var msg struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
				}
				if err := dec.Decode(&msg); err != nil {
					return
				}
				if len(msg.ID) > 0 && msg.Method == "" {
					wireResponses.Add(1)
				}
			}
		}()

		h := NewHandler(svc)
		ws, cleanupWS := dialInMemoryCodexWS(t, h)
		defer cleanupWS()
		var hello wireWSEvent
		_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
		if err := ws.ReadJSON(&hello); err != nil || hello.Type != "hello" {
			t.Fatalf("hello failed: %v", err)
		}

		// Server sends approval request id=8801
		const apprKey = "thr_2p_t1_cmd1"
		svc.State().HandleServerRequest(json.RawMessage(`8801`), "item/commandExecution/requestApproval", mustJSON(map[string]any{
			"threadId": "thr_2p",
			"turnId":   "t1",
			"itemId":   "cmd1",
			"command":  "make build",
		}))

		var reqEv wireWSEvent
		_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
		for {
			if err := ws.ReadJSON(&reqEv); err != nil {
				t.Fatalf("expected approval_requested, got %+v err=%v", reqEv, err)
			}
			if reqEv.Type == "approval_requested" {
				break
			}
		}

		// Dual concurrent approval POSTs from mobile + desktop web
		observed := observedDecision(t, svc, apprKey)
		var wg sync.WaitGroup
		codes := make([]int, 2)
		bodies := make([]string, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				req := httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+apprKey, strings.NewReader(observed))
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				codes[idx] = rec.Code
				bodies[idx] = rec.Body.String()
			}(i)
		}
		wg.Wait()

		for deadline := time.Now().Add(100 * time.Millisecond); wireResponses.Load() == 0 && time.Now().Before(deadline); {
			time.Sleep(2 * time.Millisecond)
		}
		if wireResponses.Load() != 1 {
			t.Fatalf("C17: concurrent approval clicks sent %d wire JSON-RPC responses, want 1", wireResponses.Load())
		}
		sawSubmitting := strings.Contains(bodies[0], `"status":"submitting"`) || strings.Contains(bodies[1], `"status":"submitting"`)
		if !sawSubmitting {
			t.Fatalf("C17: expected status=\"submitting\" before server confirmation, got bodies=%v", bodies)
		}

		// Before serverRequest/resolved arrives: approval MUST still be pending (in submitting state) and NO approval_resolved frame sent!
		stillPending := svc.State().PendingApprovals("thr_2p")
		if len(stillPending) != 1 {
			t.Fatalf("C17: approval was prematurely removed before serverRequest/resolved! pending=%+v", stillPending)
		}
		// Emit a sentinel status_changed frame before serverRequest/resolved: if any premature approval_resolved had been queued, it would arrive BEFORE status_changed!
		svc.broadcastStatusChanged()
		_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
		for {
			var ev wireWSEvent
			if err := ws.ReadJSON(&ev); err != nil {
				t.Fatalf("C17: reading sentinel frame before serverRequest/resolved failed: %v", err)
			}
			if ev.Type == "approval_resolved" {
				t.Fatalf("C17: premature approval_resolved broadcast before server confirmation: %+v", ev)
			}
			if ev.Type == "status_changed" {
				break
			}
		}

		// Now server confirms via serverRequest/resolved -> transitions to Resolved and broadcasts approval_resolved!
		svc.State().HandleNotification("serverRequest/resolved", mustJSON(map[string]any{
			"requestId": 8801,
			"threadId":  "thr_2p",
		}))

		_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
		var resolvedEv wireWSEvent
		for {
			if err := ws.ReadJSON(&resolvedEv); err != nil {
				t.Fatalf("C17: expected approval_resolved after serverRequest/resolved, read err=%v", err)
			}
			if resolvedEv.Type == "approval_resolved" && resolvedEv.ApprovalKey == apprKey {
				break
			}
		}
		if left := svc.State().PendingApprovals("thr_2p"); len(left) != 0 {
			t.Fatalf("C17: expected 0 pending approvals after serverRequest/resolved, got %+v", left)
		}
	})

	t.Run("disconnect_right_after_write_does_not_falsely_resolve_and_reconciles_on_reconnect", func(t *testing.T) {
		c2sR1, c2sW1 := io.Pipe()
		s2cR1, s2cW1 := io.Pipe()
		go func() { _, _ = io.Copy(io.Discard, c2sR1) }()

		svc := NewService(ServiceConfig{GOOS: "darwin"})
		defer svc.Stop()

		var closedCount atomic.Int32
		conn1 := newRPCConn(c2sW1, s2cR1, svc.State().HandleNotification, svc.State().HandleServerRequest, func(_ error) {
			closedCount.Add(1)
		})
		svc.mu.Lock()
		svc.enabled = true
		svc.conn = conn1
		svc.mu.Unlock()

		h := NewHandler(svc)
		ws, cleanupWS := dialInMemoryCodexWS(t, h)
		defer cleanupWS()
		var hello wireWSEvent
		_ = ws.SetReadDeadline(time.Now().Add(1 * time.Second))
		_ = ws.ReadJSON(&hello)

		const keyKeep = "thr_dc_t1_keep"
		const keyGone = "thr_dc_t1_gone"
		svc.State().HandleServerRequest(json.RawMessage(`8901`), "item/commandExecution/requestApproval", mustJSON(map[string]any{
			"threadId": "thr_dc",
			"turnId":   "t1",
			"itemId":   "keep",
			"command":  "echo keep",
		}))
		svc.State().HandleServerRequest(json.RawMessage(`8902`), "item/commandExecution/requestApproval", mustJSON(map[string]any{
			"threadId": "thr_dc",
			"turnId":   "t1",
			"itemId":   "gone",
			"command":  "echo gone",
		}))
		// Drain the 2 approval_requested WS frames
		for i := 0; i < 2; i++ {
			var ev wireWSEvent
			_ = ws.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			_ = ws.ReadJSON(&ev)
		}

		// Submit both approvals (both enter Submitting), then immediately drop the transport before any confirmation!
		for _, k := range []string{keyKeep, keyGone} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+k, strings.NewReader(observedDecision(t, svc, k))))
			if rec.Code != http.StatusOK {
				t.Fatalf("submit %s failed: %d %s", k, rec.Code, rec.Body.String())
			}
		}

		_ = s2cW1.Close()
		_ = c2sR1.Close()
		_ = conn1.Close()

		// Disconnect alone MUST NOT emit a fake approval_resolved frame!
		_ = ws.SetReadDeadline(time.Now().Add(60 * time.Millisecond))
		for {
			var ev wireWSEvent
			if err := ws.ReadJSON(&ev); err != nil {
				break
			}
			if ev.Type == "approval_resolved" {
				t.Fatalf("C17: transport disconnect after write emitted fake approval_resolved: %+v", ev)
			}
		}

		// Reconnect with conn2: daemon re-delivers 8901 (still pending because write was lost), while 8902 is gone on server!
		c2sR2, c2sW2 := io.Pipe()
		s2cR2, s2cW2 := io.Pipe()
		defer c2sR2.Close()
		defer s2cW2.Close()
		var conn2Responses atomic.Int32
		go func() {
			dec := json.NewDecoder(c2sR2)
			for {
				var msg struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
				}
				if err := dec.Decode(&msg); err != nil {
					return
				}
				if len(msg.ID) > 0 && msg.Method == "" {
					conn2Responses.Add(1)
				}
			}
		}()

		conn2 := newRPCConn(c2sW2, s2cR2, svc.State().HandleNotification, svc.State().HandleServerRequest, nil)
		defer conn2.Close()
		svc.mu.Lock()
		svc.conn = conn2
		svc.mu.Unlock()

		// Simulate reconnect calibration: 8901 re-arrives from server (still pending), 8902 does not!
		svc.State().HandleServerRequest(json.RawMessage(`8901`), "item/commandExecution/requestApproval", mustJSON(map[string]any{
			"threadId": "thr_dc",
			"turnId":   "t1",
			"itemId":   "keep",
			"command":  "echo keep",
		}))
		if calibrator, ok := any(svc.State()).(interface {
			ReconcileApprovalsOnReconnect(stillPendingKeys map[string]bool)
		}); ok {
			calibrator.ReconcileApprovalsOnReconnect(map[string]bool{keyKeep: true})
		}

		// keyKeep must roll back to Pending so user can re-submit on conn2!
		recRetry := httptest.NewRecorder()
		h.ServeHTTP(recRetry, httptest.NewRequest(http.MethodPost, "/gateway/codex/approvals/"+keyKeep, strings.NewReader(observedDecision(t, svc, keyKeep))))
		for deadline := time.Now().Add(100 * time.Millisecond); conn2Responses.Load() == 0 && time.Now().Before(deadline); {
			time.Sleep(2 * time.Millisecond)
		}
		if recRetry.Code != http.StatusOK || conn2Responses.Load() != 1 {
			t.Fatalf("C17: expected still-pending approval %s to roll back to Pending and allow re-submit on conn2, code=%d conn2Resp=%d body=%s",
				keyKeep, recRetry.Code, conn2Responses.Load(), recRetry.Body.String())
		}
		// keyGone (absent on server after reconnect) must have converged to Resolved!
		for _, pa := range svc.State().PendingApprovals("thr_dc") {
			if pa.ApprovalKey == keyGone {
				t.Fatalf("C17: expected server-absent approval %s to converge to Resolved on reconnect calibration", keyGone)
			}
		}
	})
}

func TestC18_ExactExecutableIdentityAndSnapshotVerificationNeverSignalsOtherOrReusedProcesses(t *testing.T) {
	const appBundle = "/Applications/ChatGPT.app"
	const mainExe = "/Applications/ChatGPT.app/Contents/MacOS/ChatGPT"

	// 1. Direct executable parser test: arguments, helpers, Spot.app, CodexCLI.app must NEVER match!
	sampleProcs := []ProcessEntry{
		{PID: 51001, PPID: 1, ElapsedSec: 400, Command: "/usr/bin/python3 inspect.py " + mainExe},
		{PID: 51002, PPID: 1, ElapsedSec: 300, Command: "vim " + mainExe},
		{PID: 51003, PPID: 1, ElapsedSec: 200, Command: "grep -F " + mainExe + " /tmp/out.log"},
		{PID: 51004, PPID: 52000, ElapsedSec: 500, Command: "/Applications/ChatGPT.app/Contents/Frameworks/ChatGPT Helper.app/Contents/MacOS/ChatGPT Helper --type=renderer"},
		{PID: 51005, PPID: 52000, ElapsedSec: 500, Command: "/Applications/ChatGPT.app/Contents/Frameworks/Spot.app/Contents/MacOS/Spot " + mainExe},
		{PID: 51006, PPID: 52000, ElapsedSec: 500, Command: "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex app-server"},
		{PID: 52000, PPID: 1, ElapsedSec: 500, Command: mainExe + " -NSApplicationCrashOnExceptions YES"},
	}
	gotPIDs := findChatGPTMainPIDs(sampleProcs, appBundle)
	if !reflect.DeepEqual(gotPIDs, []int{52000}) {
		t.Fatalf("C18: findChatGPTMainPIDs matched non-main or argument-matching processes: got %v, want [52000]", gotPIDs)
	}

	// 2. Full TakeoverDesktop + defaultQuitChatGPTApp test using ONLY mock ProcessLister + ProcessSignaler (ZERO real OS signals!)
	tmp := t.TempDir()
	codexHome := filepath.Join(tmp, ".codex")
	_ = os.MkdirAll(codexHome, 0700)
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	binPath := writeMockCodexBinary(t, filepath.Join(tmp, "bin"), true, true)

	type recordedSignal struct {
		pid int
		sig syscall.Signal
	}
	var (
		mu       sync.Mutex
		phase    = "initial"
		signals  []recordedSignal
		openRuns int
	)

	makeSvc := func() *Service {
		return NewService(ServiceConfig{
			CodexBinPath:       binPath,
			CodexHome:          codexHome,
			HomeDir:            tmp,
			GOOS:               "darwin",
			ChatGPTAppPath:     appBundle,
			LaunchctlRunner:    func(context.Context, bool) error { return nil },
			AppleScriptQuitter: func(context.Context, string) error { return nil },
			DesktopOpener: func(context.Context, string) error {
				mu.Lock()
				openRuns++
				mu.Unlock()
				return nil
			},
			QuitGraceTimeout: 35 * time.Millisecond,
			QuitPollInterval: 5 * time.Millisecond,
			QuitPostTermWait: 15 * time.Millisecond,
			ProcessLister: func(context.Context) ([]ProcessEntry, error) {
				mu.Lock()
				p := phase
				mu.Unlock()
				switch p {
				case "only_unrelated":
					return []ProcessEntry{
						{PID: 61001, PPID: 1, ElapsedSec: 90, Command: "/usr/bin/python3 check.py " + mainExe},
						{PID: 61002, PPID: 1, ElapsedSec: 80, Command: "vim " + mainExe},
					}, nil
				case "initial":
					// Initial snapshot: PID 71001 (hung main, elapsed=300s) + PID 71002 (main that will restart/reuse, elapsed=300s)
					// + unrelated python process 61001
					return []ProcessEntry{
						{PID: 61001, PPID: 1, ElapsedSec: 90, Command: "/usr/bin/python3 check.py " + mainExe},
						{PID: 71001, PPID: 1, ElapsedSec: 300, Command: mainExe},
						{PID: 71002, PPID: 1, ElapsedSec: 300, Command: mainExe},
						{PID: 71003, PPID: 71001, ElapsedSec: 299, Command: "/Applications/ChatGPT.app/Contents/Frameworks/ChatGPT Helper.app/Contents/MacOS/ChatGPT Helper"},
					}, nil
				case "during_timeout":
					// During wait:
					// - 61001: unrelated python with path in arg
					// - 71001: original hung ChatGPT (elapsed increased 300 -> 304) -> ONLY legitimate SIGTERM target!
					// - 71002: PID reused! Case A: another binary OR freshly restarted ChatGPT with ElapsedSec=2 (< 300)!
					// - 72009: brand-new ChatGPT instance launched mid-quit (not in initial snapshot)!
					return []ProcessEntry{
						{PID: 61001, PPID: 1, ElapsedSec: 94, Command: "/usr/bin/python3 check.py " + mainExe},
						{PID: 71001, PPID: 1, ElapsedSec: 304, Command: mainExe},
						{PID: 71002, PPID: 1, ElapsedSec: 2, Command: mainExe},
						{PID: 72009, PPID: 1, ElapsedSec: 1, Command: mainExe},
					}, nil
				default:
					return nil, nil
				}
			},
			ProcessSignaler: func(pid int, sig syscall.Signal) error {
				mu.Lock()
				signals = append(signals, recordedSignal{pid: pid, sig: sig})
				if pid == 71001 {
					phase = "exited"
				}
				mu.Unlock()
				return nil
			},
		})
	}

	// Case A: Only unrelated processes mentioning ChatGPT path in args -> 0 signals, 0 open calls!
	svcUnrelated := makeSvc()
	defer svcUnrelated.Stop()
	mu.Lock()
	phase = "only_unrelated"
	mu.Unlock()
	if _, err := svcUnrelated.TakeoverDesktop(context.Background()); err != nil {
		t.Fatalf("TakeoverDesktop(only_unrelated): %v", err)
	}
	mu.Lock()
	if len(signals) != 0 || openRuns != 0 {
		mu.Unlock()
		t.Fatalf("C18: unrelated processes triggered quit/relaunch! signals=%+v openRuns=%d", signals, openRuns)
	}
	mu.Unlock()

	// Case B: Initial snapshot has 71001 (elapsed=300) & 71002 (elapsed=300); before timeout,
	// 71002 is reused with elapsed=2 (<300) and a new ChatGPT 72009 appears -> ONLY 71001 may receive SIGTERM!
	var listCalls atomic.Int32
	svcTimeout := makeSvc()
	defer svcTimeout.Stop()
	origLister := svcTimeout.cfg.ProcessLister
	svcTimeout.cfg.ProcessLister = func(ctx context.Context) ([]ProcessEntry, error) {
		n := listCalls.Add(1)
		mu.Lock()
		if n == 1 {
			phase = "initial"
		} else if phase == "initial" {
			phase = "during_timeout"
		}
		mu.Unlock()
		return origLister(ctx)
	}

	if _, err := svcTimeout.TakeoverDesktop(context.Background()); err != nil {
		t.Fatalf("TakeoverDesktop(timeout): %v", err)
	}

	mu.Lock()
	gotSigs := append([]recordedSignal(nil), signals...)
	mu.Unlock()

	if len(gotSigs) != 1 || gotSigs[0].pid != 71001 || gotSigs[0].sig != syscall.SIGTERM {
		t.Fatalf("C18: expected exact 1 SIGTERM to original hung PID 71001 (0 to 61001/71002/72009), got %+v", gotSigs)
	}
}
