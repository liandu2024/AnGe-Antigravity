package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type rolloutTurnTiming struct {
	startedAtMs   int64
	completedAtMs int64
}

type rolloutTimingCacheEntry struct {
	size        int64
	modTimeNano int64
	byTurnID    map[string]rolloutTurnTiming
	ordered     []rolloutTurnTiming
}

var (
	rolloutTimingMu     sync.RWMutex
	rolloutTimingCache  = make(map[string]rolloutTimingCacheEntry)
	rolloutPathByThread = make(map[string]string)
)

const maxRolloutTimingCacheEntries = 256

func defaultCodexSessionsDir() string {
	if envHome := strings.TrimSpace(os.Getenv("CODEX_HOME")); envHome != "" {
		return filepath.Join(envHome, "sessions")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".codex", "sessions")
}

func resolveRolloutPathForThread(threadID, hintPath string) string {
	if p := strings.TrimSpace(hintPath); p != "" {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	rawID := RawThreadID(threadID)
	if rawID == "" {
		return ""
	}
	rolloutTimingMu.RLock()
	cachedPath := rolloutPathByThread[rawID]
	rolloutTimingMu.RUnlock()
	if cachedPath != "" {
		if fi, err := os.Stat(cachedPath); err == nil && !fi.IsDir() {
			return cachedPath
		}
	}
	sessionsDir := defaultCodexSessionsDir()
	if sessionsDir == "" {
		return ""
	}
	pattern := filepath.Join(sessionsDir, "*", "*", "*", "*-"+rawID+".jsonl")
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		// Fallback to shallow search if directory nesting differs
		alt, _ := filepath.Glob(filepath.Join(sessionsDir, "*-"+rawID+".jsonl"))
		if len(alt) > 0 {
			matches = alt
		}
	}
	if len(matches) == 0 {
		return ""
	}
	found := matches[len(matches)-1]
	rolloutTimingMu.Lock()
	if len(rolloutPathByThread) >= maxRolloutTimingCacheEntries*2 {
		rolloutPathByThread = make(map[string]string)
	}
	rolloutPathByThread[rawID] = found
	rolloutTimingMu.Unlock()
	return found
}

// rolloutFileSizeBytes returns the on-disk rollout file size in bytes for threadID using os.Stat only.
// Returns 0 when no rollout file is found or cannot be stated.
func rolloutFileSizeBytes(threadID string) int64 {
	p := resolveRolloutPathForThread(threadID, "")
	if p == "" {
		return 0
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return 0
	}
	return fi.Size()
}

func parseRolloutISOToMs(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if ts, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return ts.UnixMilli()
	}
	if ts, err := time.Parse(time.RFC3339, s); err == nil {
		return ts.UnixMilli()
	}
	return 0
}

func loadRolloutTurnTimings(rolloutPath string) (map[string]rolloutTurnTiming, []rolloutTurnTiming) {
	if strings.TrimSpace(rolloutPath) == "" {
		return nil, nil
	}
	fi, err := os.Stat(rolloutPath)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return nil, nil
	}
	size := fi.Size()
	modNano := fi.ModTime().UnixNano()

	rolloutTimingMu.RLock()
	if entry, ok := rolloutTimingCache[rolloutPath]; ok && entry.size == size && entry.modTimeNano == modNano {
		rolloutTimingMu.RUnlock()
		return entry.byTurnID, entry.ordered
	}
	rolloutTimingMu.RUnlock()

	f, err := os.Open(rolloutPath)
	if err != nil {
		return nil, nil
	}
	defer f.Close()

	byID := make(map[string]rolloutTurnTiming)
	orderIDs := make([]string, 0, 16)
	seenOrder := make(map[string]bool)
	var activeTurnID string

	reader := bufio.NewReaderSize(f, 64*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			// Fast prefilter before JSON decoding (skips 98%+ tool/diff/image payload lines)
			isInteresting := bytes.Contains(line, []byte(`"task_started"`)) ||
				bytes.Contains(line, []byte(`"task_complete"`)) ||
				bytes.Contains(line, []byte(`"turn_aborted"`)) ||
				bytes.Contains(line, []byte(`"turn_context"`)) ||
				bytes.Contains(line, []byte(`"agent_message"`)) ||
				bytes.Contains(line, []byte(`"user_message"`))
			if isInteresting {
				var env struct {
					Timestamp string `json:"timestamp"`
					Type      string `json:"type"`
					Payload   struct {
						Type   string `json:"type"`
						TurnID string `json:"turn_id"`
					} `json:"payload"`
				}
				if json.Unmarshal(line, &env) == nil {
					tsMs := parseRolloutISOToMs(env.Timestamp)
					if tsMs > 0 {
						tid := strings.TrimSpace(env.Payload.TurnID)
						pt := env.Payload.Type
						if tid != "" {
							activeTurnID = tid
							if !seenOrder[tid] {
								seenOrder[tid] = true
								orderIDs = append(orderIDs, tid)
							}
						}
						targetID := tid
						if targetID == "" {
							targetID = activeTurnID
						}
						if targetID != "" {
							cur := byID[targetID]
							switch {
							case pt == "task_started" || pt == "user_message" || env.Type == "turn_context":
								if cur.startedAtMs <= 0 || tsMs < cur.startedAtMs {
									cur.startedAtMs = tsMs
								}
							case pt == "task_complete" || pt == "turn_aborted":
								if tsMs > cur.completedAtMs {
									cur.completedAtMs = tsMs
								}
								if cur.startedAtMs <= 0 {
									cur.startedAtMs = tsMs
								}
							case pt == "agent_message":
								if tsMs > cur.completedAtMs {
									cur.completedAtMs = tsMs
								}
								if cur.startedAtMs <= 0 {
									cur.startedAtMs = tsMs
								}
							}
							byID[targetID] = cur
						}
					}
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			break
		}
	}

	ordered := make([]rolloutTurnTiming, 0, len(orderIDs))
	for _, id := range orderIDs {
		ordered = append(ordered, byID[id])
	}

	rolloutTimingMu.Lock()
	if len(rolloutTimingCache) >= maxRolloutTimingCacheEntries {
		rolloutTimingCache = make(map[string]rolloutTimingCacheEntry)
	}
	rolloutTimingCache[rolloutPath] = rolloutTimingCacheEntry{
		size:        size,
		modTimeNano: modNano,
		byTurnID:    byID,
		ordered:     ordered,
	}
	rolloutTimingMu.Unlock()
	return byID, ordered
}

func enrichTurnSnapshotsFromRollout(threadID, rolloutHint string, turns []TurnSnapshot) {
	if len(turns) == 0 {
		return
	}
	needsEnrich := false
	for i := range turns {
		if turns[i].ID == "" || turns[i].ID == "history_truncated_notice" || turns[i].ID == "history_paginated_notice" {
			continue
		}
		if turns[i].StartedAtMs <= 0 || (isTurnStatusTerminal(turns[i].Status) && turns[i].CompletedAtMs <= 0) {
			needsEnrich = true
			break
		}
	}
	if !needsEnrich {
		return
	}
	rolloutPath := resolveRolloutPathForThread(threadID, rolloutHint)
	if rolloutPath == "" {
		return
	}
	byID, ordered := loadRolloutTurnTimings(rolloutPath)
	if len(byID) == 0 && len(ordered) == 0 {
		return
	}
	for i := range turns {
		tr := &turns[i]
		if tr.ID == "" || tr.ID == "history_truncated_notice" || tr.ID == "history_paginated_notice" {
			continue
		}
		timing, ok := byID[tr.ID]
		if !ok && len(ordered) == len(turns) {
			timing = ordered[i]
			ok = true
		}
		if !ok {
			continue
		}
		if tr.StartedAtMs <= 0 && timing.startedAtMs > 0 {
			tr.StartedAtMs = timing.startedAtMs
		}
		if isTurnStatusTerminal(tr.Status) && tr.CompletedAtMs <= 0 {
			if timing.completedAtMs > 0 {
				tr.CompletedAtMs = timing.completedAtMs
			} else if timing.startedAtMs > 0 {
				tr.CompletedAtMs = timing.startedAtMs
			}
		}
	}
}

func enrichTurnsTimestampsFromRollout(td *ThreadDetail) {
	if td == nil || len(td.Turns) == 0 {
		return
	}
	enrichTurnSnapshotsFromRollout(td.ID, td.Path, td.Turns)
}
