package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTaskReads_PersistenceMonotonicMergeCapAndWSBroadcast(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	codexHome := filepath.Join(tmp, ".codex")
	_ = os.MkdirAll(codexHome, 0700)
	_ = os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"chatgpt"}`), 0600)
	binPath := writeMockCodexBinary(t, filepath.Join(tmp, "bin"), true, true)

	svc := NewService(ServiceConfig{
		CodexBinPath:    binPath,
		CodexHome:       codexHome,
		HomeDir:         tmp,
		DataDir:         dataDir,
		GOOS:            "darwin",
		LaunchctlRunner: func(context.Context, bool) error { return nil },
		ProcessLister:   func(context.Context) ([]ProcessEntry, error) { return nil, nil },
	})
	h := NewHandler(svc)

	// 1. Cold-start GET works even before daemon Start (enabled=false) so UI never 503s on boot
	reqGet0 := httptest.NewRequest(http.MethodGet, "/gateway/codex/task-reads", nil)
	recGet0 := httptest.NewRecorder()
	h.ServeHTTP(recGet0, reqGet0)
	if recGet0.Code != http.StatusOK {
		t.Fatalf("cold-start GET /gateway/codex/task-reads code=%d body=%s", recGet0.Code, recGet0.Body.String())
	}
	var snap0 struct {
		BaselineMs int64 `json:"baselineMs"`
		Reads      map[string]struct {
			ClickedAt   int64 `json:"clickedAt"`
			CompletedMs int64 `json:"completedMs"`
		} `json:"reads"`
		UpdatedAt int64 `json:"updatedAt"`
	}
	if err := json.Unmarshal(recGet0.Body.Bytes(), &snap0); err != nil {
		t.Fatalf("unmarshal cold-start response: %v", err)
	}
	if snap0.BaselineMs != 0 || len(snap0.Reads) != 0 {
		t.Fatalf("expected empty cold-start task-reads state, got %+v", snap0)
	}

	// Start service and attach a WebSocket client to verify task_reads_updated broadcast
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("svc.Start: %v", err)
	}
	defer svc.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for !svc.IsHealthy() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}

	wsConn, cleanupWS := dialInMemoryCodexWS(t, h)
	defer cleanupWS()

	// Drain initial hello frame
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := wsConn.ReadMessage(); err != nil {
		t.Fatalf("read initial hello: %v", err)
	}

	// 2. PUT single upsert + baseline initialization -> persists 0600 JSON and broadcasts task_reads_updated
	putBody1, _ := json.Marshal(map[string]any{
		"baselineMs":  int64(1798100000000),
		"threadKey":   "local::thr_alpha",
		"clickedAt":   int64(1798121000000),
		"completedMs": int64(1798120900000),
	})
	reqPut1 := httptest.NewRequest(http.MethodPut, "/gateway/codex/task-reads", bytes.NewReader(putBody1))
	reqPut1.Header.Set("Content-Type", "application/json")
	recPut1 := httptest.NewRecorder()
	h.ServeHTTP(recPut1, reqPut1)
	if recPut1.Code != http.StatusOK {
		t.Fatalf("PUT 1 status=%d body=%s", recPut1.Code, recPut1.Body.String())
	}

	// Expect task_reads_updated over WebSocket
	gotTaskReadsBroadcast := false
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for i := 0; i < 6; i++ {
		_, rawFrame, rErr := wsConn.ReadMessage()
		if rErr != nil {
			break
		}
		var ev struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(rawFrame, &ev) == nil && ev.Type == "task_reads_updated" {
			gotTaskReadsBroadcast = true
			break
		}
	}
	if !gotTaskReadsBroadcast {
		t.Fatal("expected task_reads_updated WS broadcast after PUT /gateway/codex/task-reads")
	}

	// Verify file exists with 0600 permissions
	storeFile := filepath.Join(dataDir, "codex_task_reads.json")
	fi, err := os.Stat(storeFile)
	if err != nil {
		t.Fatalf("stat %s: %v", storeFile, err)
	}
	if perm := fi.Mode().Perm(); perm != 0600 {
		t.Fatalf("codex_task_reads.json mode=%04o, want 0600", perm)
	}

	// 3. Monotonic merge: out-of-order older timestamps MUST NOT roll back newer timestamps,
	//    and already-initialized baselineMs MUST NOT be shifted forward by a late cold-starting client.
	staleBody, _ := json.Marshal(map[string]any{
		"baselineMs": int64(1798199999999),
		"reads": map[string]any{
			"local::thr_alpha": map[string]any{
				"clickedAt":   int64(1798110000000), // older than 1798121000000
				"completedMs": int64(1798110000000), // older than 1798120900000
			},
			"node-2::thr_beta": map[string]any{
				"clickedAt":   int64(1798125000000),
				"completedMs": int64(1798124000000),
			},
		},
	})
	recStale := httptest.NewRecorder()
	reqStale := httptest.NewRequest(http.MethodPut, "/gateway/codex/task-reads", bytes.NewReader(staleBody))
	h.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusOK {
		t.Fatalf("stale merge PUT code=%d body=%s", recStale.Code, recStale.Body.String())
	}

	var mergedSnap struct {
		BaselineMs int64 `json:"baselineMs"`
		Reads      map[string]struct {
			ClickedAt   int64 `json:"clickedAt"`
			CompletedMs int64 `json:"completedMs"`
		} `json:"reads"`
	}
	if err := json.Unmarshal(recStale.Body.Bytes(), &mergedSnap); err != nil {
		t.Fatalf("unmarshal merged response: %v", err)
	}
	if mergedSnap.BaselineMs != 1798100000000 {
		t.Fatalf("baselineMs should remain 1798100000000 once initialized, got %d", mergedSnap.BaselineMs)
	}
	alpha := mergedSnap.Reads["local::thr_alpha"]
	if alpha.ClickedAt != 1798121000000 || alpha.CompletedMs != 1798120900000 {
		t.Fatalf("monotonic merge failed on local::thr_alpha: got %+v", alpha)
	}
	beta := mergedSnap.Reads["node-2::thr_beta"]
	if beta.ClickedAt != 1798125000000 || beta.CompletedMs != 1798124000000 {
		t.Fatalf("expected node-2::thr_beta persisted, got %+v", beta)
	}

	// 4. 200-entry cap pruning: insert 215 entries -> keeps the 200 newest by clickedAt
	bulkReads := make(map[string]any, 215)
	for i := 1; i <= 215; i++ {
		key := "local::thr_cap_" + string(rune('a'+(i/100))) + "_" + jsonNumberStr(i)
		ts := int64(1798200000000) + int64(i)*1000
		bulkReads[key] = map[string]any{
			"clickedAt":   ts,
			"completedMs": ts - 500,
		}
	}
	bulkBody, _ := json.Marshal(map[string]any{"reads": bulkReads})
	recBulk := httptest.NewRecorder()
	reqBulk := httptest.NewRequest(http.MethodPut, "/gateway/codex/task-reads", bytes.NewReader(bulkBody))
	h.ServeHTTP(recBulk, reqBulk)
	if recBulk.Code != http.StatusOK {
		t.Fatalf("bulk PUT code=%d body=%s", recBulk.Code, recBulk.Body.String())
	}

	// Reload from disk in a brand-new Service instance to prove persistence & 200-entry cap
	svcReloaded := NewService(ServiceConfig{
		DataDir: dataDir,
		GOOS:    "darwin",
	})
	hReloaded := NewHandler(svcReloaded)
	recReload := httptest.NewRecorder()
	hReloaded.ServeHTTP(recReload, httptest.NewRequest(http.MethodGet, "/gateway/codex/task-reads", nil))
	if recReload.Code != http.StatusOK {
		t.Fatalf("reloaded GET code=%d", recReload.Code)
	}
	var reloadedSnap struct {
		BaselineMs int64 `json:"baselineMs"`
		Reads      map[string]struct {
			ClickedAt   int64 `json:"clickedAt"`
			CompletedMs int64 `json:"completedMs"`
		} `json:"reads"`
	}
	if err := json.Unmarshal(recReload.Body.Bytes(), &reloadedSnap); err != nil {
		t.Fatalf("unmarshal reloaded: %v", err)
	}
	if len(reloadedSnap.Reads) != 200 {
		t.Fatalf("expected reads capped at 200 entries, got %d", len(reloadedSnap.Reads))
	}
	if _, existsOldest := reloadedSnap.Reads["local::thr_alpha"]; existsOldest {
		t.Fatal("oldest entry local::thr_alpha should have been pruned beyond 200 cap")
	}
	newestKey := "local::thr_cap_" + string(rune('a'+(215/100))) + "_215"
	if gotNewest := reloadedSnap.Reads[newestKey]; gotNewest.ClickedAt != int64(1798200000000)+215*1000 {
		t.Fatalf("newest entry %s missing after cap prune: %+v", newestKey, gotNewest)
	}
}

func jsonNumberStr(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
