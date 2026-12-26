package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
)

const (
	// rolloutItemsTailWindowBytes caps the tail scan window when hydrating missing turn items
	// for oversized threads (e.g. 250+ MiB rollouts) so reads finish in a few milliseconds.
	rolloutItemsTailWindowBytes = 24 << 20
	// maxRolloutCommandOutputBytes bounds individual command outputs recovered from rollout tail
	// so hydrating rich turns never blows the HTTP/WS delivery budget.
	maxRolloutCommandOutputBytes = 16 << 10
	// maxRolloutItemsCacheEntries bounds the in-memory parsed tail cache.
	maxRolloutItemsCacheEntries = 64
	// maxRecentTurnsForRolloutItemHydration limits rich-item recovery to the newest turns in
	// the bounded fallback window where users actually inspect live/recent process timelines.
	maxRecentTurnsForRolloutItemHydration = 6
)

type rolloutTurnItemsRecord struct {
	startedAtMs int64
	items       []TurnItemSnapshot
}

type rolloutItemsCacheEntry struct {
	size        int64
	modTimeNano int64
	byTurnID    map[string]rolloutTurnItemsRecord
}

var (
	rolloutItemsMu    sync.RWMutex
	rolloutItemsCache = make(map[string]rolloutItemsCacheEntry)
)

func loadRolloutTailTurnItems(rolloutPath string) map[string]rolloutTurnItemsRecord {
	if strings.TrimSpace(rolloutPath) == "" {
		return nil
	}
	fi, err := os.Stat(rolloutPath)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return nil
	}
	size := fi.Size()
	modNano := fi.ModTime().UnixNano()

	rolloutItemsMu.RLock()
	if entry, ok := rolloutItemsCache[rolloutPath]; ok && entry.size == size && entry.modTimeNano == modNano {
		rolloutItemsMu.RUnlock()
		return entry.byTurnID
	}
	rolloutItemsMu.RUnlock()

	f, err := os.Open(rolloutPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	skipPartialFirstLine := false
	if size > rolloutItemsTailWindowBytes {
		if _, err := f.Seek(size-rolloutItemsTailWindowBytes, io.SeekStart); err != nil {
			return nil
		}
		skipPartialFirstLine = true
	}

	byTurn := make(map[string]*rolloutTurnItemsRecord)
	seenItemIdx := make(map[string]map[string]int)

	reader := bufio.NewReaderSize(f, 128*1024)
	firstLine := true
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if firstLine && skipPartialFirstLine {
				firstLine = false
				if readErr != nil {
					break
				}
				continue
			}
			firstLine = false

			if bytes.Contains(line, []byte(`"item_completed"`)) {
				var env struct {
					Timestamp string `json:"timestamp"`
					Type      string `json:"type"`
					Payload   struct {
						Type   string          `json:"type"`
						TurnID string          `json:"turn_id"`
						Item   json.RawMessage `json:"item"`
					} `json:"payload"`
				}
				if json.Unmarshal(line, &env) == nil &&
					env.Type == "event_msg" &&
					env.Payload.Type == "item_completed" &&
					len(env.Payload.Item) > 0 {
					tid := strings.TrimSpace(env.Payload.TurnID)
					if tid != "" {
						if snap, ok := parseRolloutCompletedItem(env.Payload.Item); ok {
							rec := byTurn[tid]
							if rec == nil {
								rec = &rolloutTurnItemsRecord{}
								byTurn[tid] = rec
							}
							if tsMs := parseRolloutISOToMs(env.Timestamp); tsMs > 0 {
								if rec.startedAtMs <= 0 || tsMs < rec.startedAtMs {
									rec.startedAtMs = tsMs
								}
							}
							idxMap := seenItemIdx[tid]
							if idxMap == nil {
								idxMap = make(map[string]int)
								seenItemIdx[tid] = idxMap
							}
							if existingIdx, dup := idxMap[snap.ID]; dup {
								rec.items[existingIdx] = snap
							} else {
								idxMap[snap.ID] = len(rec.items)
								rec.items = append(rec.items, snap)
							}
						}
					}
				}
			}
		}
		if readErr != nil {
			break
		}
	}

	frozen := make(map[string]rolloutTurnItemsRecord, len(byTurn))
	for tid, rec := range byTurn {
		if rec != nil && len(rec.items) > 0 {
			frozen[tid] = *rec
		}
	}

	rolloutItemsMu.Lock()
	if len(rolloutItemsCache) >= maxRolloutItemsCacheEntries {
		rolloutItemsCache = make(map[string]rolloutItemsCacheEntry)
	}
	rolloutItemsCache[rolloutPath] = rolloutItemsCacheEntry{
		size:        size,
		modTimeNano: modNano,
		byTurnID:    frozen,
	}
	rolloutItemsMu.Unlock()
	return frozen
}

func normalizeRolloutItemType(rawType string) string {
	s := strings.TrimSpace(rawType)
	if s == "" {
		return ""
	}
	switch strings.ToLower(strings.ReplaceAll(s, "_", "")) {
	case "usermessage":
		return "userMessage"
	case "agentmessage":
		return "agentMessage"
	case "commandexecution":
		return "commandExecution"
	case "reasoning":
		return "reasoning"
	case "filechange":
		return "fileChange"
	case "subagentactivity":
		return "subAgentActivity"
	case "collabagenttoolcall":
		return "collabAgentToolCall"
	case "contextcompaction":
		return "contextCompaction"
	case "websearch":
		return "webSearch"
	case "imagegeneration":
		return "imageGeneration"
	case "mcptoolcall":
		return "mcpToolCall"
	case "plan":
		return "plan"
	default:
		if s[0] >= 'A' && s[0] <= 'Z' {
			return strings.ToLower(s[:1]) + s[1:]
		}
		return s
	}
}

func stripFileURIScheme(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		return s[len("file://"):]
	}
	return s
}

func parseRolloutCompletedItem(raw json.RawMessage) (TurnItemSnapshot, bool) {
	var head struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return TurnItemSnapshot{}, false
	}
	id := strings.TrimSpace(head.ID)
	typ := normalizeRolloutItemType(head.Type)
	if id == "" || typ == "" {
		return TurnItemSnapshot{}, false
	}

	switch typ {
	case "userMessage":
		var u struct {
			ID       string `json:"id"`
			ClientID string `json:"client_id"`
			Content  []struct {
				Type string `json:"type"`
				Text string `json:"text"`
				Path string `json:"path"`
			} `json:"content"`
		}
		if json.Unmarshal(raw, &u) != nil {
			return TurnItemSnapshot{}, false
		}
		var parts []string
		var imgs []string
		for _, c := range u.Content {
			switch strings.ToLower(strings.TrimSpace(c.Type)) {
			case "localimage", "local_image", "image":
				if p := stripFileURIScheme(c.Path); p != "" {
					imgs = append(imgs, p)
				}
			default:
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
		}
		text := strings.Join(parts, "\n")
		return TurnItemSnapshot{
			ID:                 id,
			Type:               "userMessage",
			ClientSubmissionID: strings.TrimSpace(u.ClientID),
			Text:               text,
			TextBytes:          int64(len(text)),
			Images:             imgs,
		}, true

	case "agentMessage":
		var a struct {
			ID      string `json:"id"`
			Phase   string `json:"phase"`
			Text    string `json:"text"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return TurnItemSnapshot{}, false
		}
		text := a.Text
		if text == "" && len(a.Content) > 0 {
			var parts []string
			for _, c := range a.Content {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
			text = strings.Join(parts, "\n")
		}
		return TurnItemSnapshot{
			ID:        id,
			Type:      "agentMessage",
			Phase:     strings.TrimSpace(a.Phase),
			Text:      text,
			TextBytes: int64(len(text)),
		}, true

	case "reasoning":
		var r struct {
			ID               string   `json:"id"`
			Summary          []string `json:"summary"`
			SummaryText      []string `json:"summary_text"`
			Content          []string `json:"content"`
			RawContent       []string `json:"raw_content"`
			EncryptedContent string   `json:"encrypted_content"`
		}
		if json.Unmarshal(raw, &r) != nil {
			return TurnItemSnapshot{}, false
		}
		summary := r.Summary
		if len(summary) == 0 {
			summary = r.SummaryText
		}
		content := r.Content
		if len(content) == 0 {
			content = r.RawContent
		}
		return TurnItemSnapshot{
			ID:                  id,
			Type:                "reasoning",
			Summary:             summary,
			Content:             content,
			HasEncryptedContent: strings.TrimSpace(r.EncryptedContent) != "",
		}, true

	case "commandExecution":
		var c struct {
			ID               string                 `json:"id"`
			CommandRaw       json.RawMessage        `json:"command"`
			Cwd              string                 `json:"cwd"`
			ParsedCmd        []rawCommandActionWire `json:"parsed_cmd"`
			CommandActions   []rawCommandActionWire `json:"commandActions"`
			Status           string                 `json:"status"`
			AggregatedOutput string                 `json:"aggregated_output"`
			AggregatedCamel  string                 `json:"aggregatedOutput"`
			ExitCode         *int                   `json:"exit_code"`
			ExitCodeCamel    *int                   `json:"exitCode"`
			DurationMs       *int64                 `json:"durationMs"`
			DurationRaw      json.RawMessage        `json:"duration"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return TurnItemSnapshot{}, false
		}
		var cmdStr string
		if len(c.CommandRaw) > 0 && string(c.CommandRaw) != "null" {
			var s string
			if json.Unmarshal(c.CommandRaw, &s) == nil {
				cmdStr = s
			} else {
				var argv []string
				if json.Unmarshal(c.CommandRaw, &argv) == nil && len(argv) > 0 {
					cmdStr = strings.Join(argv, " ")
				}
			}
		}
		outStr := c.AggregatedOutput
		if outStr == "" {
			outStr = c.AggregatedCamel
		}
		outBytes := int64(len(outStr))
		truncated := false
		if len(outStr) > maxRolloutCommandOutputBytes {
			outStr = outStr[:maxRolloutCommandOutputBytes]
			truncated = true
		}
		exitCode := c.ExitCode
		if exitCode == nil {
			exitCode = c.ExitCodeCamel
		}
		var durMs *int64
		if c.DurationMs != nil {
			v := *c.DurationMs
			durMs = &v
		} else if len(c.DurationRaw) > 0 && string(c.DurationRaw) != "null" {
			var directMs int64
			if json.Unmarshal(c.DurationRaw, &directMs) == nil {
				durMs = &directMs
			} else {
				var durObj struct {
					Secs  int64 `json:"secs"`
					Nanos int64 `json:"nanos"`
				}
				if json.Unmarshal(c.DurationRaw, &durObj) == nil && (durObj.Secs != 0 || durObj.Nanos != 0) {
					ms := durObj.Secs*1000 + durObj.Nanos/1_000_000
					durMs = &ms
				}
			}
		}
		status := strings.TrimSpace(c.Status)
		if status == "" {
			status = "completed"
		}
		return TurnItemSnapshot{
			ID:               id,
			Type:             "commandExecution",
			Command:          cmdStr,
			CommandActions:   normalizeCommandActions(c.CommandActions, c.ParsedCmd),
			Cwd:              stripFileURIScheme(c.Cwd),
			Status:           status,
			ExitCode:         exitCode,
			DurationMs:       durMs,
			AggregatedOutput: outStr,
			OutputBytes:      outBytes,
			Truncated:        truncated,
		}, true

	case "subAgentActivity":
		var sa struct {
			ID                   string `json:"id"`
			Kind                 string `json:"kind"`
			Model                string `json:"model"`
			ReasoningEffortSnake string `json:"reasoning_effort"`
			ReasoningEffortCamel string `json:"reasoningEffort"`
			AgentThreadIDSnake   string `json:"agent_thread_id"`
			AgentThreadIDCamel   string `json:"agentThreadId"`
			AgentPathSnake       string `json:"agent_path"`
			AgentPathCamel       string `json:"agentPath"`
		}
		if json.Unmarshal(raw, &sa) != nil {
			return TurnItemSnapshot{}, false
		}
		norm := map[string]any{
			"id":            id,
			"type":          "subAgentActivity",
			"kind":          strings.TrimSpace(sa.Kind),
			"agentThreadId": firstNonEmptyStr(sa.AgentThreadIDCamel, sa.AgentThreadIDSnake),
			"agentPath":     firstNonEmptyStr(sa.AgentPathCamel, sa.AgentPathSnake),
		}
		if m := strings.TrimSpace(sa.Model); m != "" {
			norm["model"] = m
		}
		if eff := firstNonEmptyStr(sa.ReasoningEffortCamel, sa.ReasoningEffortSnake); eff != "" {
			norm["reasoningEffort"] = eff
		}
		rawBytes, _ := json.Marshal(norm)
		return TurnItemSnapshot{
			ID:     id,
			Type:   "subAgentActivity",
			Status: strings.TrimSpace(sa.Kind),
			Raw:    rawBytes,
		}, true

	default:
		var snap TurnItemSnapshot
		if err := json.Unmarshal(raw, &snap); err != nil {
			return TurnItemSnapshot{}, false
		}
		snap.ID = id
		snap.Type = typ
		return snap, true
	}
}

// enrichTurnItemsFromRolloutTail hydrates rich chronological process items (commentary, commands,
// sub-agent activities, file changes, etc.) from the tail of the local rollout JSONL file for
// recent / in-progress turns whose upstream `thread/turns/list` snapshot only returned sparse
// summary items (typically 1-2 items: userMessage + optional final_answer).
func enrichTurnItemsFromRolloutTail(threadID, rolloutHint string, turns []TurnSnapshot) {
	if len(turns) == 0 {
		return
	}
	startIdx := 0
	if len(turns) > maxRecentTurnsForRolloutItemHydration {
		startIdx = len(turns) - maxRecentTurnsForRolloutItemHydration
	}
	needsAny := false
	for i := startIdx; i < len(turns); i++ {
		tr := &turns[i]
		if tr.ID == "" || tr.ID == "history_truncated_notice" || tr.ID == "history_paginated_notice" {
			continue
		}
		if isTurnStatusInProgress(tr.Status) || len(tr.Items) <= 2 {
			needsAny = true
			break
		}
	}
	if !needsAny {
		return
	}
	rolloutPath := resolveRolloutPathForThread(threadID, rolloutHint)
	if rolloutPath == "" {
		return
	}
	byTurn := loadRolloutTailTurnItems(rolloutPath)
	if len(byTurn) == 0 {
		return
	}
	for i := startIdx; i < len(turns); i++ {
		tr := &turns[i]
		if tr.ID == "" || tr.ID == "history_truncated_notice" || tr.ID == "history_paginated_notice" {
			continue
		}
		if !isTurnStatusInProgress(tr.Status) && len(tr.Items) > 2 {
			continue
		}
		rec, ok := byTurn[tr.ID]
		if !ok || len(rec.items) == 0 {
			continue
		}
		// Only hydrate if rollout tail actually adds missing items compared to the sparse snapshot.
		if len(rec.items) <= len(tr.Items) {
			hasMissing := false
			existing := make(map[string]bool, len(tr.Items))
			for _, it := range tr.Items {
				existing[it.ID] = true
			}
			for _, rit := range rec.items {
				if !existing[rit.ID] {
					hasMissing = true
					break
				}
			}
			if !hasMissing {
				continue
			}
		}
		if rec.startedAtMs > 0 && (tr.StartedAtMs <= 0 || rec.startedAtMs < tr.StartedAtMs) {
			tr.StartedAtMs = rec.startedAtMs
		}
		rolloutBase := *tr
		rolloutBase.Items = append([]TurnItemSnapshot(nil), rec.items...)
		*tr = mergeTurnSnapshots(rolloutBase, *tr)
	}
}
