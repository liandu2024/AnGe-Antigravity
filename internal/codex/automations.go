package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrAutomationSchedulerUnavailable = errors.New("automation_scheduler_unavailable")
	ErrAutomationNotFound             = errors.New("automation_not_found")
	ErrInvalidAutomation              = errors.New("invalid_automation")
)

// CodexAutomationRun maps a row in `~/.codex/sqlite/codex.db` `automation_runs`.
type CodexAutomationRun struct {
	ThreadID     string `json:"threadId"`
	AutomationID string `json:"automationId"`
	Status       string `json:"status"`
	ThreadTitle  string `json:"threadTitle,omitempty"`
	SourceCwd    string `json:"sourceCwd,omitempty"`
	InboxTitle   string `json:"inboxTitle,omitempty"`
	InboxSummary string `json:"inboxSummary,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// CodexAutomation maps a row in `~/.codex/sqlite/codex.db` `automations`.
type CodexAutomation struct {
	Source          string               `json:"source"` // sqlite or json (manual-only draft)
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	Prompt          string               `json:"prompt"`
	Status          string               `json:"status"` // "ACTIVE" | "PAUSED"
	RRule           string               `json:"rrule"`
	Cwds            []string             `json:"cwds"`
	Model           string               `json:"model,omitempty"`
	ReasoningEffort string               `json:"reasoningEffort,omitempty"`
	NextRunAt       int64                `json:"nextRunAt,omitempty"`
	LastRunAt       int64                `json:"lastRunAt,omitempty"`
	CreatedAt       int64                `json:"createdAt"`
	UpdatedAt       int64                `json:"updatedAt"`
	Kind            string               `json:"kind,omitempty"`
	Runs            []CodexAutomationRun `json:"runs"`
}

// CodexAutomationsResponse is returned by GET /gateway/codex/automations.
type CodexAutomationsResponse struct {
	SchedulerAvailable bool              `json:"schedulerAvailable"`
	Automations        []CodexAutomation `json:"automations"`
	Source             string            `json:"source"` // "codex_sqlite" | "local_json"
	UpdatedAtMs        int64             `json:"updatedAtMs"`
}

// AutomationUpsertRequest is used for creating or patching a scheduled task.
type AutomationUpsertRequest struct {
	Name            *string  `json:"name,omitempty"`
	Prompt          *string  `json:"prompt,omitempty"`
	Status          *string  `json:"status,omitempty"`
	RRule           *string  `json:"rrule,omitempty"`
	Cwds            []string `json:"cwds,omitempty"`
	HasCwds         bool     `json:"-"`
	Model           *string  `json:"model,omitempty"`
	ReasoningEffort *string  `json:"reasoningEffort,omitempty"`
}

var automationsStoreMu sync.Mutex

func (s *Service) codexSQLitePath() string {
	home := strings.TrimSpace(s.codexHome())
	if home == "" {
		return ""
	}
	return filepath.Join(home, "sqlite", "codex.db")
}

func (s *Service) fallbackAutomationsJSONPath() string {
	home := strings.TrimSpace(s.codexHome())
	if home == "" {
		return ""
	}
	return filepath.Join(home, "ange-automations.json")
}

func (s *Service) readInstallationID() string {
	home := strings.TrimSpace(s.codexHome())
	if home == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(home, "installation_id"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func canUseCodexSQLite(dbPath string) bool {
	if dbPath == "" {
		return false
	}
	if _, err := os.Stat(dbPath); err != nil {
		return false
	}
	_, err := exec.LookPath("sqlite3")
	return err == nil
}

func sqlQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

func sqlNullableText(v string) string {
	if strings.TrimSpace(v) == "" {
		return "NULL"
	}
	return sqlQuote(strings.TrimSpace(v))
}

func sqlNullableInt64(v int64) string {
	if v <= 0 {
		return "NULL"
	}
	return strconv.FormatInt(v, 10)
}

func runSQLiteQuery(ctx context.Context, dbPath string, sqlStmt string, jsonMode bool) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	args := []string{"-bail", "-cmd", ".timeout 3000"}
	if jsonMode {
		args = append(args, "-json")
	}
	args = append(args, dbPath)
	cmd := exec.CommandContext(runCtx, "sqlite3", args...)
	cmd.Stdin = strings.NewReader(sqlStmt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("sqlite3 error: %s", msg)
	}
	return stdout.Bytes(), nil
}

func newAutomationID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "auto_" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("auto_%d", time.Now().UnixNano())
}

func normalizeAutomationStatus(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return "ACTIVE", nil
	}
	if s == "ACTIVE" || s == "PAUSED" {
		return s, nil
	}
	return "", fmt.Errorf("%w: status must be ACTIVE or PAUSED", ErrInvalidAutomation)
}

func normalizeAutomationRRule(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return "FREQ=DAILY;BYHOUR=9;BYMINUTE=0", nil
	}
	if len(s) > 200 {
		return "", fmt.Errorf("%w: rrule too long", ErrInvalidAutomation)
	}
	for _, r := range s {
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '=' || r == ';' || r == ',') {
			return "", fmt.Errorf("%w: invalid rrule syntax", ErrInvalidAutomation)
		}
	}
	if !strings.Contains(s, "FREQ=") {
		return "", fmt.Errorf("%w: rrule missing FREQ", ErrInvalidAutomation)
	}
	return s, nil
}

func normalizeAutomationCwds(cwds []string) []string {
	out := make([]string, 0, len(cwds))
	seen := make(map[string]bool)
	for _, raw := range cwds {
		c := strings.TrimSpace(raw)
		if c == "" || IsNoProjectCwd(c) {
			continue
		}
		if seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func parseRRuleParts(rrule string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(strings.ToUpper(strings.TrimSpace(rrule)), ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && kv[0] != "" {
			out[kv[0]] = kv[1]
		}
	}
	return out
}

var rruleWeekdayMap = map[string]time.Weekday{
	"SU": time.Sunday,
	"MO": time.Monday,
	"TU": time.Tuesday,
	"WE": time.Wednesday,
	"TH": time.Thursday,
	"FR": time.Friday,
	"SA": time.Saturday,
}

// computeNextRunAtMs computes the next trigger timestamp (Unix ms) in local time for standard
// Codex iCal RRULE patterns (HOURLY, DAILY, WEEKLY).
func computeNextRunAtMs(rrule string, now time.Time) int64 {
	parts := parseRRuleParts(rrule)
	freq := parts["FREQ"]
	interval := 1
	if iv, err := strconv.Atoi(parts["INTERVAL"]); err == nil && iv > 0 && iv <= 720 {
		interval = iv
	}
	byHour := 9
	if h, err := strconv.Atoi(parts["BYHOUR"]); err == nil && h >= 0 && h <= 23 {
		byHour = h
	}
	byMin := 0
	if m, err := strconv.Atoi(parts["BYMINUTE"]); err == nil && m >= 0 && m <= 59 {
		byMin = m
	}

	loc := now.Location()
	switch freq {
	case "HOURLY":
		cand := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), byMin, 0, 0, loc)
		for !cand.After(now) {
			cand = cand.Add(time.Duration(interval) * time.Hour)
		}
		return cand.UnixMilli()

	case "WEEKLY":
		wantedDays := make(map[time.Weekday]bool)
		for _, tok := range strings.Split(parts["BYDAY"], ",") {
			if wd, ok := rruleWeekdayMap[strings.TrimSpace(tok)]; ok {
				wantedDays[wd] = true
			}
		}
		if len(wantedDays) == 0 {
			wantedDays[now.Weekday()] = true
		}
		base := time.Date(now.Year(), now.Month(), now.Day(), byHour, byMin, 0, 0, loc)
		for d := 0; d <= 14; d++ {
			cand := base.AddDate(0, 0, d)
			if wantedDays[cand.Weekday()] && cand.After(now) {
				return cand.UnixMilli()
			}
		}
		return base.AddDate(0, 0, 7).UnixMilli()

	default: // DAILY or fallback
		cand := time.Date(now.Year(), now.Month(), now.Day(), byHour, byMin, 0, 0, loc)
		for !cand.After(now) {
			cand = cand.AddDate(0, 0, interval)
		}
		return cand.UnixMilli()
	}
}

type fallbackAutomationsFile struct {
	Automations []CodexAutomation `json:"automations"`
}

func (s *Service) readFallbackAutomationsUnlocked() ([]CodexAutomation, error) {
	p := s.fallbackAutomationsJSONPath()
	if p == "" {
		return []CodexAutomation{}, nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []CodexAutomation{}, nil
		}
		return nil, err
	}
	var f fallbackAutomationsFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("读取本地定时任务草稿失败: %w", err)
	}
	if f.Automations == nil {
		return []CodexAutomation{}, nil
	}
	for i := range f.Automations {
		// Legacy JSON records could claim ACTIVE, but no scheduler ever reads this file.
		f.Automations[i].Source = "json"
		f.Automations[i].Status = "PAUSED"
		f.Automations[i].NextRunAt = 0
		if f.Automations[i].Cwds == nil {
			f.Automations[i].Cwds = []string{}
		}
		if f.Automations[i].Runs == nil {
			f.Automations[i].Runs = []CodexAutomationRun{}
		}
	}
	return f.Automations, nil
}

func (s *Service) writeFallbackAutomationsUnlocked(list []CodexAutomation) error {
	p := s.fallbackAutomationsJSONPath()
	if p == "" {
		return errors.New("无法解析 CODEX_HOME 目录")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(fallbackAutomationsFile{Automations: list}, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteRegularFile(p, raw, 0o600)
}

func normalizeSQLiteTimestampMs(raw int64) int64 {
	if raw <= 0 {
		return 0
	}
	if raw < 1_000_000_000_000 {
		return raw * 1000
	}
	return raw
}

func (s *Service) listAutomationsSQLiteUnlocked(ctx context.Context, dbPath string) ([]CodexAutomation, error) {
	qAuto := `SELECT id, name, prompt, status, COALESCE(next_run_at, 0) AS next_run_at, COALESCE(last_run_at, 0) AS last_run_at, COALESCE(cwds, '[]') AS cwds, COALESCE(rrule, '') AS rrule, COALESCE(model, '') AS model, COALESCE(reasoning_effort, '') AS reasoning_effort, COALESCE(created_at, 0) AS created_at, COALESCE(updated_at, 0) AS updated_at, COALESCE(kind, 'cron') AS kind FROM automations ORDER BY updated_at DESC, created_at DESC;`
	rawAuto, err := runSQLiteQuery(ctx, dbPath, qAuto, true)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		Prompt          string `json:"prompt"`
		Status          string `json:"status"`
		NextRunAt       int64  `json:"next_run_at"`
		LastRunAt       int64  `json:"last_run_at"`
		Cwds            string `json:"cwds"`
		RRule           string `json:"rrule"`
		Model           string `json:"model"`
		ReasoningEffort string `json:"reasoning_effort"`
		CreatedAt       int64  `json:"created_at"`
		UpdatedAt       int64  `json:"updated_at"`
		Kind            string `json:"kind"`
	}
	if trimmed := bytes.TrimSpace(rawAuto); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return nil, err
		}
	}

	runsByAuto := make(map[string][]CodexAutomationRun)
	qRuns := `SELECT thread_id, automation_id, status, COALESCE(thread_title, '') AS thread_title, COALESCE(source_cwd, '') AS source_cwd, COALESCE(inbox_title, '') AS inbox_title, COALESCE(inbox_summary, '') AS inbox_summary, COALESCE(created_at, 0) AS created_at, COALESCE(updated_at, 0) AS updated_at FROM automation_runs ORDER BY created_at DESC LIMIT 200;`
	if rawRuns, rErr := runSQLiteQuery(ctx, dbPath, qRuns, true); rErr == nil {
		var runRows []struct {
			ThreadID     string `json:"thread_id"`
			AutomationID string `json:"automation_id"`
			Status       string `json:"status"`
			ThreadTitle  string `json:"thread_title"`
			SourceCwd    string `json:"source_cwd"`
			InboxTitle   string `json:"inbox_title"`
			InboxSummary string `json:"inbox_summary"`
			CreatedAt    int64  `json:"created_at"`
			UpdatedAt    int64  `json:"updated_at"`
		}
		if trimmed := bytes.TrimSpace(rawRuns); len(trimmed) > 0 && json.Unmarshal(trimmed, &runRows) == nil {
			for _, rr := range runRows {
				aid := strings.TrimSpace(rr.AutomationID)
				if aid == "" || len(runsByAuto[aid]) >= 10 {
					continue
				}
				runsByAuto[aid] = append(runsByAuto[aid], CodexAutomationRun{
					ThreadID:     strings.TrimSpace(rr.ThreadID),
					AutomationID: aid,
					Status:       strings.TrimSpace(rr.Status),
					ThreadTitle:  strings.TrimSpace(rr.ThreadTitle),
					SourceCwd:    strings.TrimSpace(rr.SourceCwd),
					InboxTitle:   strings.TrimSpace(rr.InboxTitle),
					InboxSummary: strings.TrimSpace(rr.InboxSummary),
					CreatedAt:    normalizeSQLiteTimestampMs(rr.CreatedAt),
					UpdatedAt:    normalizeSQLiteTimestampMs(rr.UpdatedAt),
				})
			}
		}
	}

	out := make([]CodexAutomation, 0, len(rows))
	for _, r := range rows {
		var cwds []string
		if err := json.Unmarshal([]byte(r.Cwds), &cwds); err != nil || cwds == nil {
			cwds = []string{}
		}
		runs := runsByAuto[r.ID]
		if runs == nil {
			runs = []CodexAutomationRun{}
		}
		out = append(out, CodexAutomation{
			Source:          "sqlite",
			ID:              r.ID,
			Name:            r.Name,
			Prompt:          r.Prompt,
			Status:          firstNonEmptyStr(strings.ToUpper(strings.TrimSpace(r.Status)), "ACTIVE"),
			RRule:           r.RRule,
			Cwds:            cwds,
			Model:           strings.TrimSpace(r.Model),
			ReasoningEffort: strings.TrimSpace(r.ReasoningEffort),
			NextRunAt:       normalizeSQLiteTimestampMs(r.NextRunAt),
			LastRunAt:       normalizeSQLiteTimestampMs(r.LastRunAt),
			CreatedAt:       normalizeSQLiteTimestampMs(r.CreatedAt),
			UpdatedAt:       normalizeSQLiteTimestampMs(r.UpdatedAt),
			Kind:            firstNonEmptyStr(strings.TrimSpace(r.Kind), "cron"),
			Runs:            runs,
		})
	}
	return out, nil
}

// ListAutomations keeps manual drafts visible when Codex storage becomes available.
// Only an explicit activation promotes a draft to the native scheduler.
func (s *Service) ListAutomations(ctx context.Context) (*CodexAutomationsResponse, error) {
	automationsStoreMu.Lock()
	defer automationsStoreMu.Unlock()
	drafts, err := s.readFallbackAutomationsUnlocked()
	if err != nil {
		return nil, err
	}
	dbPath := s.codexSQLitePath()
	res := &CodexAutomationsResponse{
		Automations: drafts, Source: "local_json", UpdatedAtMs: time.Now().UnixMilli(),
	}
	if canUseCodexSQLite(dbPath) {
		rows, err := s.listAutomationsSQLiteUnlocked(ctx, dbPath)
		if err != nil {
			return nil, err
		}
		res.Source, res.SchedulerAvailable = "codex_sqlite", true
		seen := make(map[string]bool, len(rows))
		for _, row := range rows {
			seen[row.ID] = true
		}
		// The database is authoritative if a process exited after promotion
		// committed but before its draft could be removed.
		for _, d := range drafts {
			if !seen[d.ID] {
				rows = append(rows, d)
			}
		}
		res.Automations = rows
	}
	sort.SliceStable(res.Automations, func(i, j int) bool {
		return res.Automations[i].UpdatedAt > res.Automations[j].UpdatedAt
	})
	return res, nil
}

func (s *Service) insertAutomationSQLite(ctx context.Context, dbPath string, item *CodexAutomation) error {
	cwdsJSON, _ := json.Marshal(item.Cwds)
	stmt := fmt.Sprintf(
		`BEGIN IMMEDIATE;
INSERT INTO automations (id, name, prompt, status, next_run_at, last_run_at, cwds, rrule, model, reasoning_effort, created_at, updated_at, kind, installation_id, auto_archive, next_run_nominal_at) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %d, %d, 'cron', %s, 0, %s);`,
		sqlQuote(item.ID), sqlQuote(item.Name), sqlQuote(item.Prompt), sqlQuote(item.Status),
		sqlNullableInt64(item.NextRunAt), sqlNullableInt64(item.LastRunAt), sqlQuote(string(cwdsJSON)),
		sqlQuote(item.RRule), sqlNullableText(item.Model), sqlNullableText(item.ReasoningEffort),
		item.CreatedAt, item.UpdatedAt, sqlNullableText(s.readInstallationID()), sqlNullableInt64(item.NextRunAt))
	for _, run := range item.Runs {
		stmt += fmt.Sprintf(`
INSERT INTO automation_runs (thread_id, automation_id, status, thread_title, source_cwd, inbox_title, inbox_summary, created_at, updated_at) VALUES (%s,%s,%s,%s,%s,%s,%s,%d,%d);`,
			sqlQuote(run.ThreadID), sqlQuote(item.ID), sqlQuote(run.Status), sqlNullableText(run.ThreadTitle),
			sqlNullableText(run.SourceCwd), sqlNullableText(run.InboxTitle), sqlNullableText(run.InboxSummary), run.CreatedAt, run.UpdatedAt)
	}
	if _, err := runSQLiteQuery(ctx, dbPath, stmt+"\nCOMMIT;", false); err != nil {
		return err
	}
	item.Source = "sqlite"
	return nil
}

// CreateAutomation creates a new Codex scheduled task in `~/.codex/sqlite/codex.db` (or JSON fallback).
func (s *Service) CreateAutomation(ctx context.Context, req AutomationUpsertRequest) (*CodexAutomation, error) {
	name := ""
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	prompt := ""
	if req.Prompt != nil {
		prompt = strings.TrimSpace(*req.Prompt)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: 任务名称不能为空", ErrInvalidAutomation)
	}
	if prompt == "" {
		return nil, fmt.Errorf("%w: 任务提示词不能为空", ErrInvalidAutomation)
	}
	status := "ACTIVE"
	if req.Status != nil {
		var err error
		status, err = normalizeAutomationStatus(*req.Status)
		if err != nil {
			return nil, err
		}
	}
	rruleRaw := ""
	if req.RRule != nil {
		rruleRaw = *req.RRule
	}
	rrule, err := normalizeAutomationRRule(rruleRaw)
	if err != nil {
		return nil, err
	}
	cwds := normalizeAutomationCwds(req.Cwds)
	model := ""
	if req.Model != nil {
		model = strings.TrimSpace(*req.Model)
	}
	effort := ""
	if req.ReasoningEffort != nil {
		effort = strings.TrimSpace(*req.ReasoningEffort)
	}

	now := time.Now()
	nowMs := now.UnixMilli()
	nextRun := int64(0)
	if status == "ACTIVE" {
		nextRun = computeNextRunAtMs(rrule, now)
	}
	item := CodexAutomation{
		ID:              newAutomationID(),
		Name:            name,
		Prompt:          prompt,
		Status:          status,
		RRule:           rrule,
		Cwds:            cwds,
		Model:           model,
		ReasoningEffort: effort,
		NextRunAt:       nextRun,
		LastRunAt:       0,
		CreatedAt:       nowMs,
		UpdatedAt:       nowMs,
		Kind:            "cron",
		Runs:            []CodexAutomationRun{},
	}

	automationsStoreMu.Lock()
	defer automationsStoreMu.Unlock()

	dbPath := s.codexSQLitePath()
	if canUseCodexSQLite(dbPath) {
		if err := s.insertAutomationSQLite(ctx, dbPath, &item); err != nil {
			return nil, err
		}
		return &item, nil
	}
	if item.Status == "ACTIVE" {
		return nil, ErrAutomationSchedulerUnavailable
	}
	item.Source = "json"
	list, err := s.readFallbackAutomationsUnlocked()
	if err != nil {
		return nil, err
	}
	list = append([]CodexAutomation{item}, list...)
	if err := s.writeFallbackAutomationsUnlocked(list); err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateAutomation updates fields or ACTIVE/PAUSED status of an existing scheduled task.
func (s *Service) UpdateAutomation(ctx context.Context, id string, req AutomationUpsertRequest) (*CodexAutomation, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return nil, ErrAutomationNotFound
	}

	automationsStoreMu.Lock()
	defer automationsStoreMu.Unlock()

	dbPath := s.codexSQLitePath()
	scheduler := canUseCodexSQLite(dbPath)
	var list []CodexAutomation
	var err error
	idx := -1
	if scheduler {
		list, err = s.listAutomationsSQLiteUnlocked(ctx, dbPath)
		if err != nil {
			return nil, err
		}
		idx = automationIndex(list, cleanID)
	}
	if idx < 0 {
		list, err = s.readFallbackAutomationsUnlocked()
		if err != nil {
			return nil, err
		}
		idx = automationIndex(list, cleanID)
	}
	if idx < 0 {
		return nil, ErrAutomationNotFound
	}

	cur := list[idx]
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" {
			return nil, fmt.Errorf("%w: 任务名称不能为空", ErrInvalidAutomation)
		}
		cur.Name = n
	}
	if req.Prompt != nil {
		p := strings.TrimSpace(*req.Prompt)
		if p == "" {
			return nil, fmt.Errorf("%w: 任务提示词不能为空", ErrInvalidAutomation)
		}
		cur.Prompt = p
	}
	if req.Status != nil {
		st, sErr := normalizeAutomationStatus(*req.Status)
		if sErr != nil {
			return nil, sErr
		}
		cur.Status = st
	}
	if req.RRule != nil {
		rr, rErr := normalizeAutomationRRule(*req.RRule)
		if rErr != nil {
			return nil, rErr
		}
		cur.RRule = rr
	}
	if req.HasCwds {
		cur.Cwds = normalizeAutomationCwds(req.Cwds)
	}
	if req.Model != nil {
		cur.Model = strings.TrimSpace(*req.Model)
	}
	if req.ReasoningEffort != nil {
		cur.ReasoningEffort = strings.TrimSpace(*req.ReasoningEffort)
	}

	now := time.Now()
	cur.UpdatedAt = now.UnixMilli()
	scheduleChanged := cur.Status != list[idx].Status || cur.RRule != list[idx].RRule
	if scheduleChanged {
		cur.NextRunAt = 0
		if cur.Status == "ACTIVE" {
			if !scheduler {
				return nil, ErrAutomationSchedulerUnavailable
			}
			cur.NextRunAt = computeNextRunAtMs(cur.RRule, now)
		}
	}

	if cur.Source == "sqlite" {
		// PATCH only the fields the caller actually supplied. In particular a
		// rename must not overwrite an advanced schedule or native-only data.
		fields := []string{fmt.Sprintf("updated_at=%d", cur.UpdatedAt)}
		if req.Name != nil {
			fields = append(fields, "name="+sqlQuote(cur.Name))
		}
		if req.Prompt != nil {
			fields = append(fields, "prompt="+sqlQuote(cur.Prompt))
		}
		if req.Status != nil {
			fields = append(fields, "status="+sqlQuote(cur.Status))
		}
		if req.RRule != nil {
			fields = append(fields, "rrule="+sqlQuote(cur.RRule))
		}
		if req.HasCwds {
			cwdsJSON, _ := json.Marshal(cur.Cwds)
			fields = append(fields, "cwds="+sqlQuote(string(cwdsJSON)))
		}
		if req.Model != nil {
			fields = append(fields, "model="+sqlNullableText(cur.Model))
		}
		if req.ReasoningEffort != nil {
			fields = append(fields, "reasoning_effort="+sqlNullableText(cur.ReasoningEffort))
		}
		if scheduleChanged {
			next := sqlNullableInt64(cur.NextRunAt)
			fields = append(fields, "next_run_at="+next, "next_run_nominal_at="+next)
		}
		stmt := "UPDATE automations SET " + strings.Join(fields, ", ") + " WHERE id=" + sqlQuote(cur.ID) + ";"
		if _, err := runSQLiteQuery(ctx, dbPath, stmt, false); err != nil {
			return nil, err
		}
		return &cur, nil
	}
	if cur.Status == "ACTIVE" {
		if err := s.insertAutomationSQLite(ctx, dbPath, &cur); err != nil {
			return nil, err
		}
		// A committed schedule must never be reported as a failed activation.
		// List and Delete also reconcile a left-over draft by ID.
		if err := s.writeFallbackAutomationsUnlocked(append(list[:idx], list[idx+1:]...)); err != nil {
			slog.Warn("定时任务已启用，本地草稿清理失败", "err", err)
		}
		return &cur, nil
	}

	list[idx] = cur
	if err := s.writeFallbackAutomationsUnlocked(list); err != nil {
		return nil, err
	}
	return &cur, nil
}

func automationIndex(list []CodexAutomation, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

// DeleteAutomation deletes an existing scheduled task and its run log entries.
func (s *Service) DeleteAutomation(ctx context.Context, id string) error {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return ErrAutomationNotFound
	}

	automationsStoreMu.Lock()
	defer automationsStoreMu.Unlock()

	dbPath := s.codexSQLitePath()
	native := false
	if canUseCodexSQLite(dbPath) {
		rows, err := s.listAutomationsSQLiteUnlocked(ctx, dbPath)
		if err != nil {
			return err
		}
		native = automationIndex(rows, cleanID) >= 0
	}
	drafts, err := s.readFallbackAutomationsUnlocked()
	if err != nil {
		return err
	}
	idx := automationIndex(drafts, cleanID)
	if idx >= 0 {
		if err := s.writeFallbackAutomationsUnlocked(append(drafts[:idx], drafts[idx+1:]...)); err != nil {
			return err
		}
	}
	if native {
		stmt := fmt.Sprintf(
			`BEGIN IMMEDIATE; DELETE FROM automation_runs WHERE automation_id=%s; DELETE FROM automations WHERE id=%s; COMMIT;`,
			sqlQuote(cleanID), sqlQuote(cleanID))
		_, err = runSQLiteQuery(ctx, dbPath, stmt, false)
		return err
	}
	if idx < 0 {
		return ErrAutomationNotFound
	}
	return nil
}

// RunAutomationNow starts a real Codex thread immediately for the scheduled task and logs the run.
func (s *Service) RunAutomationNow(ctx context.Context, id string, isGuestLAN bool) (*CodexAutomation, *CodexAutomationRun, *ThreadDetail, *TurnSnapshot, error) {
	if isGuestLAN {
		return nil, nil, nil, nil, ErrGuestSessionForbidden
	}
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return nil, nil, nil, nil, ErrAutomationNotFound
	}

	res, err := s.ListAutomations(ctx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var target *CodexAutomation
	for i := range res.Automations {
		if res.Automations[i].ID == cleanID {
			cp := res.Automations[i]
			target = &cp
			break
		}
	}
	if target == nil {
		return nil, nil, nil, nil, ErrAutomationNotFound
	}

	cwd := ""
	if len(target.Cwds) > 0 {
		cwd = strings.TrimSpace(target.Cwds[0])
	}
	td, firstTurn, err := s.StartThread(ctx, CreateThreadParams{
		Cwd:    cwd,
		Model:  target.Model,
		Effort: target.ReasoningEffort,
		Prompt: target.Prompt,
	}, isGuestLAN)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	now := time.Now()
	nowMs := now.UnixMilli()
	run := CodexAutomationRun{
		ThreadID:     td.ID,
		AutomationID: target.ID,
		Status:       "RUNNING",
		ThreadTitle:  firstNonEmptyStr(td.Name, target.Name),
		SourceCwd:    cwd,
		InboxTitle:   target.Name,
		CreatedAt:    nowMs,
		UpdatedAt:    nowMs,
	}

	automationsStoreMu.Lock()
	defer automationsStoreMu.Unlock()

	target.LastRunAt = nowMs
	target.UpdatedAt = nowMs
	target.Runs = append([]CodexAutomationRun{run}, target.Runs...)

	dbPath := s.codexSQLitePath()
	if target.Source == "sqlite" {
		stmt := fmt.Sprintf(
			`BEGIN IMMEDIATE;
UPDATE automations SET last_run_at=%d, updated_at=%d WHERE id=%s;
INSERT OR REPLACE INTO automation_runs (thread_id, automation_id, status, thread_title, source_cwd, inbox_title, created_at, updated_at) VALUES (%s, %s, %s, %s, %s, %s, %d, %d);
COMMIT;`,
			nowMs,
			nowMs,
			sqlQuote(target.ID),
			sqlQuote(run.ThreadID),
			sqlQuote(run.AutomationID),
			sqlQuote(run.Status),
			sqlNullableText(run.ThreadTitle),
			sqlNullableText(run.SourceCwd),
			sqlNullableText(run.InboxTitle),
			nowMs,
			nowMs,
		)
		_, _ = runSQLiteQuery(ctx, dbPath, stmt, false)
	} else if list, lErr := s.readFallbackAutomationsUnlocked(); lErr == nil {
		for i := range list {
			if list[i].ID == target.ID {
				list[i].LastRunAt, list[i].UpdatedAt = nowMs, nowMs
				list[i].Runs = append([]CodexAutomationRun{run}, list[i].Runs...)
				*target = list[i]
				break
			}
		}
		_ = s.writeFallbackAutomationsUnlocked(list)
	}

	return target, &run, td, firstTurn, nil
}

func decodeAutomationUpsertRequest(r *http.Request) (AutomationUpsertRequest, error) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 128*1024))
	if err != nil {
		return AutomationUpsertRequest{}, err
	}
	var req AutomationUpsertRequest
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return AutomationUpsertRequest{}, err
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &rawMap); err == nil {
		if _, ok := rawMap["cwds"]; ok {
			req.HasCwds = true
		}
	}
	return req, nil
}

func (h *Handler) handleAutomations(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/gateway/codex/automations" {
		switch r.Method {
		case http.MethodGet:
			res, err := h.svc.ListAutomations(r.Context())
			if err != nil {
				writeCodexError(w, http.StatusInternalServerError, "automations_read_failed", err.Error())
				return
			}
			writeCodexJSON(w, http.StatusOK, res)

		case http.MethodPost:
			if isGuestLANRequest(r) {
				writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权创建定时任务")
				return
			}
			req, err := decodeAutomationUpsertRequest(r)
			if err != nil {
				writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
				return
			}
			item, err := h.svc.CreateAutomation(r.Context(), req)
			if err != nil {
				if errors.Is(err, ErrAutomationSchedulerUnavailable) {
					writeCodexError(w, http.StatusServiceUnavailable, ErrAutomationSchedulerUnavailable.Error(), "Codex 定时调度不可用，请检查 sqlite3 和 codex.db，或保存为暂停任务")
					return
				}
				if errors.Is(err, ErrInvalidAutomation) {
					writeCodexError(w, http.StatusBadRequest, ErrInvalidAutomation.Error(), err.Error())
					return
				}
				writeCodexError(w, http.StatusInternalServerError, "automation_create_failed", err.Error())
				return
			}
			writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "automation": item})

		default:
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		}
		return
	}

	rest := strings.Trim(strings.TrimPrefix(path, "/gateway/codex/automations/"), "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.SplitN(rest, "/", 2)
	autoID := strings.TrimSpace(parts[0])
	action := ""
	if len(parts) == 2 {
		action = strings.TrimSpace(parts[1])
	}

	if action == "run" {
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权立即运行定时任务")
			return
		}
		auto, run, td, turn, err := h.svc.RunAutomationNow(r.Context(), autoID, false)
		if err != nil {
			if errors.Is(err, ErrAutomationNotFound) {
				writeCodexError(w, http.StatusNotFound, ErrAutomationNotFound.Error(), "未找到该定时任务")
				return
			}
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"automation": auto,
			"run":        run,
			"thread":     td,
			"turn":       turn,
		})
		return
	}

	if action != "" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodPatch:
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权修改定时任务")
			return
		}
		req, err := decodeAutomationUpsertRequest(r)
		if err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		item, err := h.svc.UpdateAutomation(r.Context(), autoID, req)
		if err != nil {
			switch {
			case errors.Is(err, ErrAutomationNotFound):
				writeCodexError(w, http.StatusNotFound, ErrAutomationNotFound.Error(), "未找到该定时任务")
			case errors.Is(err, ErrAutomationSchedulerUnavailable):
				writeCodexError(w, http.StatusServiceUnavailable, ErrAutomationSchedulerUnavailable.Error(), "Codex 定时调度不可用，请检查 sqlite3 和 codex.db，或保存为暂停任务")
			case errors.Is(err, ErrInvalidAutomation):
				writeCodexError(w, http.StatusBadRequest, ErrInvalidAutomation.Error(), err.Error())
			default:
				writeCodexError(w, http.StatusInternalServerError, "automation_update_failed", err.Error())
			}
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "automation": item})

	case http.MethodDelete:
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权删除定时任务")
			return
		}
		if err := h.svc.DeleteAutomation(r.Context(), autoID); err != nil {
			if errors.Is(err, ErrAutomationNotFound) {
				writeCodexError(w, http.StatusNotFound, ErrAutomationNotFound.Error(), "未找到该定时任务")
				return
			}
			writeCodexError(w, http.StatusInternalServerError, "automation_delete_failed", err.Error())
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "id": autoID})

	default:
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
	}
}
