package hub

import (
	"encoding/json"
	"maps"
)

const maxHubCodexFrameBytes = 2 << 20

// Each upstream enforces its own limit. The merged snapshot may still exceed
// that limit after adding other nodes and stamping their identity. Preserve
// approval identities and require a full preview before accepting a decision.
func marshalHubCodexFrame(frame map[string]any) ([]byte, error) {
	raw, err := json.Marshal(frame)
	if err != nil || len(raw) <= maxHubCodexFrameBytes {
		return raw, err
	}

	reduced := maps.Clone(frame)
	reduced["truncated"] = true
	if status, ok := frame["status"].(map[string]any); ok {
		st := maps.Clone(status)
		delete(st, "rateLimits")
		delete(st, "account")
		delete(st, "summary")
		reduced["status"] = st
	}
	if entries, ok := frame["pendingApprovals"].([]any); ok {
		index := make([]any, 0, len(entries))
		budget := maxHubCodexFrameBytes/2 - 2
		for _, entry := range entries {
			approval, ok := entry.(map[string]any)
			if !ok {
				reduced["nextApprovalsCursor"] = "start"
				continue
			}
			summary := maps.Clone(approval)
			for _, key := range []string{"command", "cwd", "grantRoot", "reason", "questions", "preview", "previewToken"} {
				delete(summary, key)
			}
			summary["previewIncomplete"] = true
			data, err := json.Marshal(summary)
			if err != nil {
				return nil, err
			}
			budget -= len(data) + 1
			if budget < 0 {
				reduced["nextApprovalsCursor"] = "start"
				break
			}
			index = append(index, json.RawMessage(data))
		}
		reduced["pendingApprovals"] = index
	}
	raw, err = json.Marshal(reduced)
	if err != nil || len(raw) <= maxHubCodexFrameBytes {
		return raw, err
	}
	// An oversized single delta or status cannot be made authoritative by
	// slicing its JSON. Signal a fresh detail fetch on the affected node.
	fallback := map[string]any{"type": "resync_required", "truncated": true, "nextApprovalsCursor": "start"}
	if frame["type"] == "hello" {
		fallback["type"] = "hello"
	}
	for _, key := range []string{"nodeId", "connEpoch", "nodeEpochs", "seq", "ts", "reconnect"} {
		if v, ok := frame[key]; ok {
			fallback[key] = v
		}
	}
	return json.Marshal(fallback)
}
