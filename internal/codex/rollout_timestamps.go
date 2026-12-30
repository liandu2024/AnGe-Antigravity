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
	sawStart      bool
	startedAtMs   int64
	completedAtMs int64
}

type rolloutTimingCacheEntry struct {
	complete    bool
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
	return resolveRolloutInSessions(defaultCodexSessionsDir(), threadID, hintPath)
}

func (s *Service) rolloutPath(threadID, hintPath string) string {
	home := s.codexHome()
	if home == "" {
		return ""
	}
	// The list response usually contains the exact rollout path. Opening a
	// conversation should not have to enumerate years of session directories.
	if hintPath == "" {
		s.listMu.Lock()
		for i := range s.threadsCacheData {
			if RawThreadID(s.threadsCacheData[i].ID) == threadID {
				hintPath = s.threadsCacheData[i].Path
				break
			}
		}
		s.listMu.Unlock()
	}
	return resolveRolloutInSessions(filepath.Join(home, "sessions"), threadID, hintPath)
}

func resolveRolloutInSessions(sessionsDir, threadID, hintPath string) string {
	if p := strings.TrimSpace(hintPath); p != "" {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	rawID := RawThreadID(threadID)
	if rawID == "" || sessionsDir == "" || strings.ContainsAny(rawID, `/\*?[]`) {
		return ""
	}
	cacheKey := sessionsDir + "\x00" + rawID
	rolloutTimingMu.RLock()
	cachedPath := rolloutPathByThread[cacheKey]
	rolloutTimingMu.RUnlock()
	if cachedPath != "" {
		if fi, err := os.Stat(cachedPath); err == nil && fi.Mode().IsRegular() {
			return cachedPath
		}
	}
	// Native UUIDv7 IDs encode the creation time. Prefer the local day and
	// neighbours before using the legacy search for imported or older sessions.
	suffix := "*-" + rawID + ".jsonl"
	var matches []string
	if ts := uuidV7TimestampMs(rawID); ts > 0 {
		at := time.UnixMilli(ts)
		for _, delta := range []int{0, -1, 1} {
			day := at.AddDate(0, 0, delta).Format("2006/01/02")
			matches, _ = filepath.Glob(filepath.Join(sessionsDir, day, suffix))
			if len(matches) > 0 {
				break
			}
		}
	}
	if len(matches) == 0 {
		matches, _ = filepath.Glob(filepath.Join(sessionsDir, "*", "*", "*", suffix))
	}
	if len(matches) == 0 {
		matches, _ = filepath.Glob(filepath.Join(sessionsDir, suffix))
	}
	if len(matches) == 0 {
		return ""
	}
	found := matches[len(matches)-1]
	rolloutTimingMu.Lock()
	if len(rolloutPathByThread) >= maxRolloutTimingCacheEntries*2 {
		rolloutPathByThread = make(map[string]string)
	}
	rolloutPathByThread[cacheKey] = found
	rolloutTimingMu.Unlock()
	return found
}

// rolloutFileSizeBytes returns the on-disk rollout file size in bytes for threadID using os.Stat only.
// Returns 0 when no rollout file is found or cannot be stated.
func (s *Service) rolloutFileSizeBytes(threadID string) int64 {
	p := s.rolloutPath(threadID, "")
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

// A tail scan is complete for a requested turn only when its real start is
// present. A later user steer or commentary cannot stand in for that start.
func timingCoversTargets(byID map[string]rolloutTurnTiming, targets map[string]bool) bool {
	for id := range targets {
		if !byID[id].sawStart {
			return false
		}
	}
	return true
}

func loadRolloutTurnTimings(rolloutPath string, targets map[string]bool) (map[string]rolloutTurnTiming, []rolloutTurnTiming) {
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
	if entry, ok := rolloutTimingCache[rolloutPath]; ok && entry.size == size && entry.modTimeNano == modNano && (entry.complete || timingCoversTargets(entry.byTurnID, targets)) {
		rolloutTimingMu.RUnlock()
		return entry.byTurnID, entry.ordered
	}
	rolloutTimingMu.RUnlock()

	f, err := os.Open(rolloutPath)
	if err != nil {
		return nil, nil
	}
	defer f.Close()

	// A single appended delta used to force a full scan even for a short page
	// at EOF. Grow the window only when a requested start is outside the tail.
	window := int64(1 << 20)
	var byID map[string]rolloutTurnTiming
	var ordered []rolloutTurnTiming
	var complete bool
	for {
		start := max(size-window, 0)
		byID, ordered = scanRolloutTimings(io.NewSectionReader(f, start, size-start), start > 0)
		complete = start == 0
		if complete || timingCoversTargets(byID, targets) {
			break
		}
		window *= 8
	}
	if !complete {
		// Positional matching is valid only for a complete history.
		ordered = nil
	}

	rolloutTimingMu.Lock()
	if len(rolloutTimingCache) >= maxRolloutTimingCacheEntries {
		rolloutTimingCache = make(map[string]rolloutTimingCacheEntry)
	}
	rolloutTimingCache[rolloutPath] = rolloutTimingCacheEntry{
		complete:    complete,
		size:        size,
		modTimeNano: modNano,
		byTurnID:    byID,
		ordered:     ordered,
	}
	rolloutTimingMu.Unlock()
	return byID, ordered
}

func scanRolloutTimings(f io.Reader, skipPartial bool) (map[string]rolloutTurnTiming, []rolloutTurnTiming) {
	byID := make(map[string]rolloutTurnTiming)
	orderIDs := make([]string, 0, 16)
	seenOrder := make(map[string]bool)
	var activeTurnID string

	reader := bufio.NewReaderSize(f, 128*1024)
	if skipPartial {
		_, _, _, _ = readRolloutLineFiltered(reader, 0, func([]byte) bool { return false })
	}
	isTimingChunk := func(chunk []byte) bool {
		return bytes.Contains(chunk, []byte(`"task_started"`)) ||
			bytes.Contains(chunk, []byte(`"task_complete"`)) ||
			bytes.Contains(chunk, []byte(`"turn_aborted"`)) ||
			bytes.Contains(chunk, []byte(`"turn_context"`)) ||
			bytes.Contains(chunk, []byte(`"agent_message"`)) ||
			bytes.Contains(chunk, []byte(`"user_message"`))
	}
	for {
		line, _, keep, readErr := readRolloutLineFiltered(reader, maxRolloutCandidateLineBytes, isTimingChunk)
		if keep && len(line) > 0 {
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
						if pt == "task_started" {
							cur.sawStart = true
						}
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

	return byID, ordered
}

func enrichTurnSnapshotsFromRollout(threadID, rolloutHint string, turns []TurnSnapshot) {
	if len(turns) == 0 {
		return
	}
	targets := make(map[string]bool)
	for i := range turns {
		if turns[i].ID == "" || turns[i].ID == "history_truncated_notice" || turns[i].ID == "history_paginated_notice" {
			continue
		}
		if turns[i].StartedAtMs <= 0 || (isTurnStatusTerminal(turns[i].Status) && turns[i].CompletedAtMs <= 0) {
			targets[turns[i].ID] = true
		}
	}
	if len(targets) == 0 {
		return
	}
	rolloutPath := resolveRolloutPathForThread(threadID, rolloutHint)
	if rolloutPath == "" {
		return
	}
	byID, ordered := loadRolloutTurnTimings(rolloutPath, targets)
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

func (s *Service) enrichRolloutTiming(threadID, hint string, turns []TurnSnapshot) {
	if len(turns) > 0 {
		if path := s.rolloutPath(threadID, hint); path != "" {
			enrichTurnSnapshotsFromRollout(threadID, path, turns)
		}
	}
}

func enrichTurnsTimestampsFromRollout(td *ThreadDetail) {
	if td == nil || len(td.Turns) == 0 {
		return
	}
	enrichTurnSnapshotsFromRollout(td.ID, td.Path, td.Turns)
}
