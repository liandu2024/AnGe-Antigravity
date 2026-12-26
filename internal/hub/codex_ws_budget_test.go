package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/codex"

	"github.com/gorilla/websocket"
)

func TestAggregatedHelloAndReconnectCarryRealNodeEpochs(t *testing.T) {
	h, tr, _ := buildReview23R3Hub(t, true)
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"healthy":true,"enabled":true}`)
	}))
	var dials atomic.Int32
	dropFirst := make(chan struct{})
	attachPipeWSServer(t, h, func(stop <-chan struct{}, ws *websocket.Conn) {
		defer ws.Close()
		first := dials.Add(1) == 1
		epoch := uint64(1)
		if first {
			epoch = 8
		}
		hello := codex.WSEvent{Type: "hello", ConnEpoch: epoch, NextApprovalsCursor: "after:first", PendingApprovals: []*codex.PendingApproval{
			{ApprovalKey: fmt.Sprintf("approval-%d", epoch), ThreadID: "same", ConnEpoch: epoch},
		}}
		if err := ws.WriteJSON(hello); err != nil {
			return
		}
		if first {
			select {
			case <-stop:
			case <-dropFirst:
			}
			return
		}
		<-stop
	})
	ws, status, closeWS := dialInMemoryHubHTTPWS(t, h.WrapHandler(http.NotFoundHandler()), "/gateway/codex/ws")
	if status != http.StatusSwitchingProtocols {
		t.Fatalf("WS upgrade %d", status)
	}
	defer closeWS()
	read := func() map[string]any {
		t.Helper()
		var frame map[string]any
		_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		if err := ws.ReadJSON(&frame); err != nil {
			t.Fatal(err)
		}
		return frame
	}
	frame := read()
	epochs, _ := frame["nodeEpochs"].(map[string]any)
	if frame["type"] != "hello" || epochs["node-b"] != float64(8) || frame["nextApprovalsCursor"] != "start" {
		t.Fatalf("lost initial node epoch or pagination: %+v", frame)
	}
	close(dropFirst)
	frame = read()
	if frame["type"] != "resync_required" || frame["reconnect"] != true || frame["connEpoch"] != float64(1) || frame["nodeId"] != "node-b" || frame["nextApprovalsCursor"] != "start" {
		t.Fatalf("new node handshake did not reset its clock: %+v", frame)
	}
	list, _ := frame["pendingApprovals"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["approvalKey"] != "approval-1" {
		t.Fatalf("stale approvals on reconnect: %+v", list)
	}
}

func TestAggregatedApprovalsRespectSerializedFrameBudget(t *testing.T) {
	const count = 350
	list := make([]any, 0, count)
	for i := 0; i < count; i++ {
		list = append(list, map[string]any{"nodeId": "node-b", "threadId": "same", "approvalKey": fmt.Sprint(i), "command": strings.Repeat("<", 2000), "previewToken": "old"})
	}
	body, err := marshalHubCodexFrame(map[string]any{"type": "hello", "pendingApprovals": list, "status": map[string]any{"healthy": true, "rateLimits": strings.Repeat("x", 2<<20)}})
	if err != nil || len(body) > maxHubCodexFrameBytes {
		t.Fatalf("encoded %d bytes, %v", len(body), err)
	}
	var frame codex.WSEvent
	if err := json.Unmarshal(body, &frame); err != nil || len(frame.PendingApprovals) != count {
		t.Fatalf("lost approval identities: %v, %d", err, len(frame.PendingApprovals))
	}
	for i, pa := range frame.PendingApprovals {
		if pa.ApprovalKey != fmt.Sprint(i) || pa.NodeID != "node-b" || !pa.PreviewIncomplete || pa.Command != "" || pa.PreviewToken != "" {
			t.Fatalf("incomplete index was not marked at %d", i)
		}
	}
}
