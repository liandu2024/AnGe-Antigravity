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
	// rolloutItemsTailWindowBytes is the initial tail scan window when hydrating missing turn items
	// for oversized threads. If a target turn starts earlier than this window (e.g. a 33 MiB
	// compacted event or embedded screenshots pushed the turn start beyond 24 MiB), the scanner
	// incrementally expands backward without re-reading already scanned tail bytes.
	rolloutItemsTailWindowBytes = 24 << 20
	// maxRolloutCandidateLineBytes caps a single matched event_msg line materialized into memory.
	maxRolloutCandidateLineBytes = 16 << 20
	// maxRolloutCommandOutputBytes bounds individual command outputs recovered from rollout tail
	// so hydrating rich turns never blows the HTTP/WS delivery budget.
	maxRolloutCommandOutputBytes = 16 << 10
	// maxRolloutItemsCacheEntries bounds the in-memory parsed tail cache.
	maxRolloutItemsCacheEntries = 64
	// maxRecentTurnsForRolloutItemHydration limits rich-item recovery to the newest turns in
	// the bounded fallback window where users actually inspect live/recent process timelines.
	maxRecentTurnsForRolloutItemHydration = 6
)

type rolloutTurnTarget struct {
	requiredFirstItemID string
}

type rolloutTurnItemsRecord struct {
	startedAtMs int64
	sawStart    bool
	items       []TurnItemSnapshot
}

type rolloutItemsCacheEntry struct {
	size        int64
	modTimeNano int64
	coveredFrom int64
	byTurnID    map[string]rolloutTurnItemsRecord
}

var (
	rolloutItemsMu    sync.RWMutex
	rolloutItemsCache = make(map[string]rolloutItemsCacheEntry)
)

// readRolloutLineFiltered reads one newline-terminated line from br without allocating huge buffers
// for multi-megabyte skipped lines (e.g. 33 MiB `compacted` or 5 MiB base64 `response_item` rows).
// When the first buffered slice does not satisfy keepFirstChunk, the remainder of that line is
// discarded in streaming fashion with zero extra heap allocation.
func readRolloutLineFiltered(br *bufio.Reader, maxLineBytes int, keepFirstChunk func(chunk []byte) bool) (line []byte, bytesRead int64, keep bool, err error) {
	chunk, readErr := br.ReadSlice('\n')
	bytesRead = int64(len(chunk))
	if readErr == nil {
		if len(chunk) == 0 || !keepFirstChunk(chunk) {
			return nil, bytesRead, false, nil
		}
		cp := make([]byte, len(chunk))
		copy(cp, chunk)
		return cp, bytesRead, true, nil
	}
	if readErr != bufio.ErrBufferFull {
		if len(chunk) > 0 && keepFirstChunk(chunk) {
			cp := make([]byte, len(chunk))
			copy(cp, chunk)
			return cp, bytesRead, true, readErr
		}
		return nil, bytesRead, false, readErr
	}
	// Oversized line (> bufio buffer): decide solely from the leading chunk whether to materialize or discard.
	if !keepFirstChunk(chunk) {
		for {
			more, mErr := br.ReadSlice('\n')
			bytesRead += int64(len(more))
			if mErr != bufio.ErrBufferFull {
				if mErr == io.EOF {
					return nil, bytesRead, false, io.EOF
				}
				return nil, bytesRead, false, mErr
			}
		}
	}
	var buf bytes.Buffer
	buf.Grow(len(chunk) * 2)
	buf.Write(chunk)
	exceeded := maxLineBytes > 0 && buf.Len() > maxLineBytes
	for {
		more, mErr := br.ReadSlice('\n')
		bytesRead += int64(len(more))
		if !exceeded {
			if maxLineBytes > 0 && buf.Len()+len(more) > maxLineBytes {
				exceeded = true
			} else {
				buf.Write(more)
			}
		}
		if mErr != bufio.ErrBufferFull {
			if exceeded {
				return nil, bytesRead, false, mErr
			}
			return buf.Bytes(), bytesRead, true, mErr
		}
	}
}

func scanRolloutSegmentForItems(
	f *os.File,
	startOff int64,
	endOff int64,
	skipFirstPartial bool,
) (byTurn map[string]*rolloutTurnItemsRecord, parsedStartOff int64, err error) {
	if endOff <= startOff {
		return nil, startOff, nil
	}
	if _, err := f.Seek(startOff, io.SeekStart); err != nil {
		return nil, startOff, err
	}
	parsedStartOff = startOff
	lr := io.LimitReader(f, endOff-startOff)
	br := bufio.NewReaderSize(lr, 128*1024)

	byTurn = make(map[string]*rolloutTurnItemsRecord)
	seenItemIdx := make(map[string]map[string]int)

	if skipFirstPartial {
		_, skipped, _, skipErr := readRolloutLineFiltered(br, 0, func([]byte) bool { return false })
		parsedStartOff += skipped
		if skipErr != nil {
			return byTurn, parsedStartOff, nil
		}
	}

	isInterestingChunk := func(chunk []byte) bool {
		return bytes.Contains(chunk, []byte(`"item_completed"`)) ||
			bytes.Contains(chunk, []byte(`"task_started"`))
	}

	for {
		line, _, keep, readErr := readRolloutLineFiltered(br, maxRolloutCandidateLineBytes, isInterestingChunk)
		if keep && len(line) > 0 {
			if bytes.Contains(line, []byte(`"task_started"`)) && !bytes.Contains(line, []byte(`"item_completed"`)) {
				var startEnv struct {
					Timestamp string `json:"timestamp"`
					Type      string `json:"type"`
					Payload   struct {
						Type   string `json:"type"`
						TurnID string `json:"turn_id"`
					} `json:"payload"`
				}
				if json.Unmarshal(line, &startEnv) == nil &&
					startEnv.Type == "event_msg" &&
					startEnv.Payload.Type == "task_started" {
					if tid := strings.TrimSpace(startEnv.Payload.TurnID); tid != "" {
						rec := byTurn[tid]
						if rec == nil {
							rec = &rolloutTurnItemsRecord{}
							byTurn[tid] = rec
						}
						rec.sawStart = true
						if tsMs := parseRolloutISOToMs(startEnv.Timestamp); tsMs > 0 {
							if rec.startedAtMs <= 0 || tsMs < rec.startedAtMs {
								rec.startedAtMs = tsMs
							}
						}
					}
				}
			} else if bytes.Contains(line, []byte(`"item_completed"`)) {
				var env struct {
					Timestamp string `json:"timestamp"`
					Type      string `json:"type"`
					Payload   struct {
						Type          string          `json:"type"`
						TurnID        string          `json:"turn_id"`
						StartedAtMs   int64           `json:"started_at_ms"`
						CompletedAtMs int64           `json:"completed_at_ms"`
						Item          json.RawMessage `json:"item"`
					} `json:"payload"`
				}
				if json.Unmarshal(line, &env) == nil &&
					env.Type == "event_msg" &&
					env.Payload.Type == "item_completed" &&
					len(env.Payload.Item) > 0 {
					tid := strings.TrimSpace(env.Payload.TurnID)
					if tid != "" {
						if snap, ok := parseRolloutCompletedItem(env.Payload.Item); ok {
							if snap.CreatedAtMs <= 0 {
								if env.Payload.StartedAtMs > 0 {
									snap.CreatedAtMs = env.Payload.StartedAtMs
								} else if env.Payload.CompletedAtMs > 0 {
									snap.CreatedAtMs = env.Payload.CompletedAtMs
								} else if tsMs := parseRolloutISOToMs(env.Timestamp); tsMs > 0 {
									snap.CreatedAtMs = tsMs
								}
							}
							rec := byTurn[tid]
							if rec == nil {
								rec = &rolloutTurnItemsRecord{}
								byTurn[tid] = rec
							}
							tsForTurn := snap.CreatedAtMs
							if tsForTurn <= 0 {
								tsForTurn = parseRolloutISOToMs(env.Timestamp)
							}
							if tsForTurn > 0 {
								if rec.startedAtMs <= 0 || tsForTurn < rec.startedAtMs {
									rec.startedAtMs = tsForTurn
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
	return byTurn, parsedStartOff, nil
}

func mergeRolloutPrefixIntoSuffix(prefix map[string]*rolloutTurnItemsRecord, suffix map[string]rolloutTurnItemsRecord) map[string]rolloutTurnItemsRecord {
	if len(prefix) == 0 {
		return suffix
	}
	out := make(map[string]rolloutTurnItemsRecord, len(suffix)+len(prefix))
	for tid, rec := range suffix {
		out[tid] = rec
	}
	for tid, pre := range prefix {
		if pre == nil {
			continue
		}
		cur, exists := out[tid]
		if !exists {
			cp := rolloutTurnItemsRecord{
				startedAtMs: pre.startedAtMs,
				sawStart:    pre.sawStart,
				items:       append([]TurnItemSnapshot(nil), pre.items...),
			}
			out[tid] = cp
			continue
		}
		if pre.sawStart {
			cur.sawStart = true
		}
		if pre.startedAtMs > 0 && (cur.startedAtMs <= 0 || pre.startedAtMs < cur.startedAtMs) {
			cur.startedAtMs = pre.startedAtMs
		}
		if len(pre.items) > 0 {
			// Keep chronological prefix-then-suffix order, preferring the later suffix snapshot on duplicate IDs.
			suffixByID := make(map[string]TurnItemSnapshot, len(cur.items))
			for _, it := range cur.items {
				suffixByID[it.ID] = it
			}
			merged := make([]TurnItemSnapshot, 0, len(pre.items)+len(cur.items))
			emitted := make(map[string]bool, len(pre.items)+len(cur.items))
			for _, pit := range pre.items {
				if emitted[pit.ID] {
					continue
				}
				emitted[pit.ID] = true
				if latest, ok := suffixByID[pit.ID]; ok {
					merged = append(merged, latest)
				} else {
					merged = append(merged, pit)
				}
			}
			for _, sit := range cur.items {
				if emitted[sit.ID] {
					continue
				}
				emitted[sit.ID] = true
				merged = append(merged, sit)
			}
			cur.items = merged
		}
		out[tid] = cur
	}
	return out
}

func rolloutTargetsSatisfied(byTurn map[string]rolloutTurnItemsRecord, coveredFrom int64, targets map[string]rolloutTurnTarget) bool {
	if coveredFrom <= 0 || len(targets) == 0 {
		return true
	}
	for tid, target := range targets {
		rec, ok := byTurn[tid]
		if !ok {
			return false
		}
		if !rec.sawStart {
			return false
		}
		if target.requiredFirstItemID != "" {
			found := false
			for _, it := range rec.items {
				if it.ID == target.requiredFirstItemID {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

func loadRolloutTailTurnItems(rolloutPath string) map[string]rolloutTurnItemsRecord {
	return loadRolloutTurnItemsForTargets(rolloutPath, nil)
}

func loadRolloutTurnItemsForTargets(rolloutPath string, targets map[string]rolloutTurnTarget) map[string]rolloutTurnItemsRecord {
	if strings.TrimSpace(rolloutPath) == "" {
		return nil
	}
	fi, err := os.Stat(rolloutPath)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return nil
	}
	size := fi.Size()
	modNano := fi.ModTime().UnixNano()

	var (
		byTurn      map[string]rolloutTurnItemsRecord
		coveredFrom int64 = size
		haveCache         = false
	)
	rolloutItemsMu.RLock()
	if entry, ok := rolloutItemsCache[rolloutPath]; ok && entry.size == size && entry.modTimeNano == modNano {
		if rolloutTargetsSatisfied(entry.byTurnID, entry.coveredFrom, targets) {
			rolloutItemsMu.RUnlock()
			return entry.byTurnID
		}
		byTurn = entry.byTurnID
		coveredFrom = entry.coveredFrom
		haveCache = true
	}
	rolloutItemsMu.RUnlock()

	f, err := os.Open(rolloutPath)
	if err != nil {
		return byTurn
	}
	defer f.Close()

	if !haveCache {
		byTurn = make(map[string]rolloutTurnItemsRecord)
		window := int64(rolloutItemsTailWindowBytes)
		if len(targets) > 0 {
			// Small recent turns often occupy only a few KiB. Start there and
			// keep expanding until the original user messages are accounted for.
			window = 1 << 20
		}
		initStart := size - window
		if initStart < 0 {
			initStart = 0
		}
		seg, parsedStart, scanErr := scanRolloutSegmentForItems(f, initStart, size, initStart > 0)
		if scanErr != nil {
			return nil
		}
		byTurn = mergeRolloutPrefixIntoSuffix(seg, byTurn)
		coveredFrom = parsedStart
	}

	// Incrementally expand backward without re-reading already covered tail bytes until every target
	// turn's true start (task_started + requiredFirstItemID) is covered or offset 0 is reached.
	expandStep := int64(4 << 20)
	for coveredFrom > 0 && !rolloutTargetsSatisfied(byTurn, coveredFrom, targets) {
		nextStart := coveredFrom - expandStep
		if nextStart < 0 {
			nextStart = 0
		}
		seg, parsedStart, scanErr := scanRolloutSegmentForItems(f, nextStart, coveredFrom, nextStart > 0)
		if scanErr != nil {
			break
		}
		byTurn = mergeRolloutPrefixIntoSuffix(seg, byTurn)
		if parsedStart >= coveredFrom {
			// Guard against an ultra-long single line exceeding expandStep: double step and retry.
			if nextStart == 0 {
				coveredFrom = 0
				break
			}
			expandStep *= 2
			continue
		}
		coveredFrom = parsedStart
		if expandStep < 256<<20 {
			expandStep *= 2
		}
	}

	frozen := make(map[string]rolloutTurnItemsRecord, len(byTurn))
	for tid, rec := range byTurn {
		if len(rec.items) > 0 || rec.sawStart {
			frozen[tid] = rec
		}
	}

	rolloutItemsMu.Lock()
	if len(rolloutItemsCache) >= maxRolloutItemsCacheEntries {
		rolloutItemsCache = make(map[string]rolloutItemsCacheEntry)
	}
	rolloutItemsCache[rolloutPath] = rolloutItemsCacheEntry{
		size:        size,
		modTimeNano: modNano,
		coveredFrom: coveredFrom,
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
				Name string `json:"name"`
				Path string `json:"path"`
			} `json:"content"`
		}
		if json.Unmarshal(raw, &u) != nil {
			return TurnItemSnapshot{}, false
		}
		var parts []string
		var imgs []string
		var mentions []UserMentionSnapshot
		for _, c := range u.Content {
			switch strings.ToLower(strings.TrimSpace(c.Type)) {
			case "localimage", "local_image", "image":
				if p := stripFileURIScheme(c.Path); p != "" {
					imgs = append(imgs, p)
				}
			case "mention", "skill":
				mentions = appendUniqueUserMention(mentions, c.Type, c.Name, c.Path)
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
			Mentions:           mentions,
		}, true

	case "agentMessage":
		var a struct {
			ID        string          `json:"id"`
			Phase     string          `json:"phase"`
			Delivery  string          `json:"delivery"`
			Questions json.RawMessage `json:"questions"`
			Text      string          `json:"text"`
			Content   []struct {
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
			Delivery:  strings.TrimSpace(a.Delivery),
			Questions: normalizeAsyncQuestions(a.Questions),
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

func turnHasRichProcessItems(items []TurnItemSnapshot) bool {
	for _, it := range items {
		switch strings.ToLower(strings.TrimSpace(it.Type)) {
		case "commandexecution", "command_execution",
			"filechange", "file_change",
			"mcptoolcall", "mcp_tool_call",
			"dynamictoolcall", "dynamic_tool_call",
			"reasoning", "contextcompaction", "context_compaction",
			"subagentactivity", "sub_agent_activity",
			"collabagenttoolcall", "collab_agent_tool_call",
			"websearch", "web_search",
			"imageview", "image_view",
			"imagegeneration", "image_generation":
			return true
		}
	}
	return false
}

func firstUserMessageIDInTurn(items []TurnItemSnapshot) string {
	for _, it := range items {
		if strings.EqualFold(it.Type, "userMessage") || strings.EqualFold(it.Type, "user_message") {
			if strings.TrimSpace(it.ID) != "" {
				return strings.TrimSpace(it.ID)
			}
		}
	}
	return ""
}

// enrichTurnItemsFromRolloutTail hydrates rich chronological process items (commentary, commands,
// sub-agent activities, file changes, MCP calls, context compaction, etc.) from the local rollout
// JSONL file for recent / in-progress turns whose upstream `thread/turns/list` snapshot only
// returned sparse summary items (e.g. userMessage(s) + optional final_answer).
func enrichTurnItemsFromRolloutTail(threadID, rolloutHint string, turns []TurnSnapshot) {
	if len(turns) == 0 {
		return
	}
	startIdx := 0
	if len(turns) > maxRecentTurnsForRolloutItemHydration {
		startIdx = len(turns) - maxRecentTurnsForRolloutItemHydration
	}
	targets := make(map[string]rolloutTurnTarget)
	for i := startIdx; i < len(turns); i++ {
		tr := &turns[i]
		if tr.ID == "" || tr.ID == "history_truncated_notice" || tr.ID == "history_paginated_notice" {
			continue
		}
		if isTurnStatusInProgress(tr.Status) || !turnHasRichProcessItems(tr.Items) {
			targets[tr.ID] = rolloutTurnTarget{
				requiredFirstItemID: firstUserMessageIDInTurn(tr.Items),
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	rolloutPath := resolveRolloutPathForThread(threadID, rolloutHint)
	if rolloutPath == "" {
		return
	}
	byTurn := loadRolloutTurnItemsForTargets(rolloutPath, targets)
	if len(byTurn) == 0 {
		return
	}
	for i := startIdx; i < len(turns); i++ {
		tr := &turns[i]
		if tr.ID == "" || tr.ID == "history_truncated_notice" || tr.ID == "history_paginated_notice" {
			continue
		}
		if _, wanted := targets[tr.ID]; !wanted {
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
