package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxTaskReadsEntries = 200
	taskReadsFilename   = "codex_task_reads.json"
)

// TaskReadEntry stores the locked first-click timestamp for a specific completion turn timestamp.
type TaskReadEntry struct {
	ClickedAt   int64 `json:"clickedAt"`
	CompletedMs int64 `json:"completedMs"`
}

// TaskReadsSnapshot is the persisted cross-device read/dismiss ledger for the ChatGPT Tasks tab.
type TaskReadsSnapshot struct {
	BaselineMs int64                    `json:"baselineMs"`
	Reads      map[string]TaskReadEntry `json:"reads"`
	UpdatedAt  int64                    `json:"updatedAt"`
}

// TaskReadsUpdateRequest accepts single-item upserts, batch map merges, and/or one-time baseline initialization.
type TaskReadsUpdateRequest struct {
	BaselineMs  int64                    `json:"baselineMs,omitempty"`
	ThreadKey   string                   `json:"threadKey,omitempty"`
	ClickedAt   int64                    `json:"clickedAt,omitempty"`
	CompletedMs int64                    `json:"completedMs,omitempty"`
	Reads       map[string]TaskReadEntry `json:"reads,omitempty"`
}

func (s *Service) taskReadsFilePath() string {
	if s == nil {
		return ""
	}
	dir := strings.TrimSpace(s.cfg.DataDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Clean(dir), taskReadsFilename)
}

func (s *Service) ensureTaskReadsLoadedLocked() {
	if s.taskReadsLoaded {
		if s.taskReads.Reads == nil {
			s.taskReads.Reads = make(map[string]TaskReadEntry)
		}
		return
	}
	s.taskReadsLoaded = true
	s.taskReads = TaskReadsSnapshot{
		Reads: make(map[string]TaskReadEntry),
	}
	fp := s.taskReadsFilePath()
	if fp == "" {
		return
	}
	raw, err := os.ReadFile(fp)
	if err != nil || len(raw) == 0 {
		return
	}
	var disk TaskReadsSnapshot
	if json.Unmarshal(raw, &disk) != nil {
		return
	}
	if disk.BaselineMs > 0 {
		s.taskReads.BaselineMs = disk.BaselineMs
	}
	if disk.UpdatedAt > 0 {
		s.taskReads.UpdatedAt = disk.UpdatedAt
	}
	for rawK, entry := range disk.Reads {
		k := strings.TrimSpace(rawK)
		if k == "" || len(k) > 256 || (entry.ClickedAt <= 0 && entry.CompletedMs <= 0) {
			continue
		}
		s.taskReads.Reads[k] = TaskReadEntry{
			ClickedAt:   max(int64(0), entry.ClickedAt),
			CompletedMs: max(int64(0), entry.CompletedMs),
		}
	}
	pruneTaskReadsMapLocked(s.taskReads.Reads)
}

func pruneTaskReadsMapLocked(m map[string]TaskReadEntry) bool {
	if len(m) <= maxTaskReadsEntries {
		return false
	}
	type kv struct {
		key   string
		entry TaskReadEntry
	}
	items := make([]kv, 0, len(m))
	for k, v := range m {
		items = append(items, kv{key: k, entry: v})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].entry.ClickedAt != items[j].entry.ClickedAt {
			return items[i].entry.ClickedAt > items[j].entry.ClickedAt
		}
		if items[i].entry.CompletedMs != items[j].entry.CompletedMs {
			return items[i].entry.CompletedMs > items[j].entry.CompletedMs
		}
		return items[i].key < items[j].key
	})
	for idx := maxTaskReadsEntries; idx < len(items); idx++ {
		delete(m, items[idx].key)
	}
	return true
}

func cloneTaskReadsSnapshotLocked(src TaskReadsSnapshot) TaskReadsSnapshot {
	cp := make(map[string]TaskReadEntry, len(src.Reads))
	for k, v := range src.Reads {
		cp[k] = v
	}
	return TaskReadsSnapshot{
		BaselineMs: src.BaselineMs,
		Reads:      cp,
		UpdatedAt:  src.UpdatedAt,
	}
}

func persistTaskReadsFileAtomic(fp string, snap TaskReadsSnapshot) error {
	if fp == "" {
		return nil
	}
	dir := filepath.Dir(fp)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".codex_task_reads-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0600); err != nil {
		cleanupTmp()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		cleanupTmp()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, fp); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	_ = os.Chmod(fp, 0600)
	return nil
}

// GetTaskReads returns the current cross-device task-reads snapshot for the default/admin scope.
func (s *Service) GetTaskReads() TaskReadsSnapshot {
	return s.GetTaskReadsForUser("")
}

// GetTaskReadsForUser returns the persisted task-reads snapshot scoped to userID
// (defaulting to root codex_task_reads.json for usr_admin / empty userID).
func (s *Service) GetTaskReadsForUser(userID string) TaskReadsSnapshot {
	if s == nil {
		return TaskReadsSnapshot{Reads: map[string]TaskReadEntry{}}
	}
	s.taskReadsMu.Lock()
	defer s.taskReadsMu.Unlock()
	fp := codexUserTaskReadsPath(s.cfg.DataDir, userID)
	if fp == s.taskReadsFilePath() {
		s.ensureTaskReadsLoadedLocked()
		return cloneTaskReadsSnapshotLocked(s.taskReads)
	}
	snap := s.ensureUserTaskReadsLoadedLocked(fp)
	return cloneTaskReadsSnapshotLocked(*snap)
}

func (s *Service) ensureUserTaskReadsLoadedLocked(fp string) *TaskReadsSnapshot {
	if s.userTaskReads == nil {
		s.userTaskReads = make(map[string]*TaskReadsSnapshot)
	}
	if cur, ok := s.userTaskReads[fp]; ok && cur != nil {
		if cur.Reads == nil {
			cur.Reads = make(map[string]TaskReadEntry)
		}
		return cur
	}
	snap := &TaskReadsSnapshot{Reads: make(map[string]TaskReadEntry)}
	if raw, err := os.ReadFile(fp); err == nil && len(raw) > 0 {
		var disk TaskReadsSnapshot
		if json.Unmarshal(raw, &disk) == nil {
			if disk.BaselineMs > 0 {
				snap.BaselineMs = disk.BaselineMs
			}
			if disk.UpdatedAt > 0 {
				snap.UpdatedAt = disk.UpdatedAt
			}
			for rawK, entry := range disk.Reads {
				k := strings.TrimSpace(rawK)
				if k == "" || len(k) > 256 || (entry.ClickedAt <= 0 && entry.CompletedMs <= 0) {
					continue
				}
				snap.Reads[k] = TaskReadEntry{
					ClickedAt:   max(int64(0), entry.ClickedAt),
					CompletedMs: max(int64(0), entry.CompletedMs),
				}
			}
			pruneTaskReadsMapLocked(snap.Reads)
		}
	}
	s.userTaskReads[fp] = snap
	return snap
}

// UpdateTaskReads monotonically merges baselineMs and thread read entries, caps at 200 entries,
// persists atomically to <dataDir>/codex_task_reads.json, and broadcasts task_reads_updated over Codex WS.
func (s *Service) UpdateTaskReads(req TaskReadsUpdateRequest) (TaskReadsSnapshot, error) {
	return s.UpdateTaskReadsForUser("", req)
}

// UpdateTaskReadsForUser persists monotonic task-reads scoped to userID.
func (s *Service) UpdateTaskReadsForUser(userID string, req TaskReadsUpdateRequest) (TaskReadsSnapshot, error) {
	if s == nil {
		return TaskReadsSnapshot{Reads: map[string]TaskReadEntry{}}, nil
	}

	s.taskReadsMu.Lock()
	fp := codexUserTaskReadsPath(s.cfg.DataDir, userID)
	var target *TaskReadsSnapshot
	if fp == s.taskReadsFilePath() {
		s.ensureTaskReadsLoadedLocked()
		target = &s.taskReads
	} else {
		target = s.ensureUserTaskReadsLoadedLocked(fp)
	}

	changed := false
	if target.BaselineMs <= 0 && req.BaselineMs > 0 {
		target.BaselineMs = req.BaselineMs
		changed = true
	}

	mergeOne := func(rawKey string, incoming TaskReadEntry) {
		key := strings.TrimSpace(rawKey)
		if key == "" || len(key) > 256 {
			return
		}
		inClick := max(int64(0), incoming.ClickedAt)
		inComp := max(int64(0), incoming.CompletedMs)
		if inClick <= 0 && inComp <= 0 {
			return
		}
		cur, exists := target.Reads[key]
		next := cur
		if inClick > next.ClickedAt {
			next.ClickedAt = inClick
		}
		if inComp > next.CompletedMs {
			next.CompletedMs = inComp
		}
		if !exists || next != cur {
			target.Reads[key] = next
			changed = true
		}
	}

	if strings.TrimSpace(req.ThreadKey) != "" {
		mergeOne(req.ThreadKey, TaskReadEntry{
			ClickedAt:   req.ClickedAt,
			CompletedMs: req.CompletedMs,
		})
	}
	for k, v := range req.Reads {
		mergeOne(k, v)
	}
	if pruneTaskReadsMapLocked(target.Reads) {
		changed = true
	}

	var persistErr error
	if changed {
		nowMs := time.Now().UnixMilli()
		if nowMs <= target.UpdatedAt {
			nowMs = target.UpdatedAt + 1
		}
		target.UpdatedAt = nowMs
		persistErr = persistTaskReadsFileAtomic(fp, *target)
	}
	snap := cloneTaskReadsSnapshotLocked(*target)
	s.taskReadsMu.Unlock()

	if changed && persistErr == nil && s.state != nil {
		s.state.broadcastImmediate(WSEvent{
			Type: "task_reads_updated",
			TS:   snap.UpdatedAt,
		})
	}
	return snap, persistErr
}
