package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	rolloutRateLimitsTailBytes = 512 << 10
	rolloutRateLimitsMaxFiles  = 6
)

type rolloutRateLimitWindow struct {
	UsedPercent   *float64 `json:"used_percent"`
	UsedPercentCC *float64 `json:"usedPercent"`
	WindowMinutes *int     `json:"window_minutes"`
	WindowMinsCC  *int     `json:"windowDurationMins"`
	ResetsAt      any      `json:"resets_at"`
	ResetsAtCC    any      `json:"resetsAt"`
}

func normalizeRolloutRateLimitWindow(w *rolloutRateLimitWindow) map[string]any {
	if w == nil {
		return nil
	}
	out := make(map[string]any, 3)
	if w.UsedPercentCC != nil {
		out["usedPercent"] = *w.UsedPercentCC
	} else if w.UsedPercent != nil {
		out["usedPercent"] = *w.UsedPercent
	} else {
		return nil
	}
	if w.WindowMinsCC != nil && *w.WindowMinsCC > 0 {
		out["windowDurationMins"] = *w.WindowMinsCC
	} else if w.WindowMinutes != nil && *w.WindowMinutes > 0 {
		out["windowDurationMins"] = *w.WindowMinutes
	}
	if w.ResetsAtCC != nil {
		out["resetsAt"] = w.ResetsAtCC
	} else if w.ResetsAt != nil {
		out["resetsAt"] = w.ResetsAt
	}
	return out
}

// loadLatestRateLimitsFromRollouts scans the tail of the most recently modified local rollout
// JSONL files to extract the freshest `event_msg:token_count.rate_limits` snapshot when upstream
// `account/rateLimits/read` is slow or temporarily unreachable.
func loadLatestRateLimitsFromRollouts(codexHome string) *RateLimitsSnapshot {
	sessionsDir := ""
	if h := strings.TrimSpace(codexHome); h != "" {
		sessionsDir = filepath.Join(h, "sessions")
	} else {
		sessionsDir = defaultCodexSessionsDir()
	}
	if sessionsDir == "" {
		return nil
	}
	matches, _ := filepath.Glob(filepath.Join(sessionsDir, "*", "*", "*", "*.jsonl"))
	if len(matches) == 0 {
		matches, _ = filepath.Glob(filepath.Join(sessionsDir, "*.jsonl"))
	}
	if len(matches) == 0 {
		return nil
	}

	type fileCandidate struct {
		path    string
		modNano int64
		size    int64
	}
	cands := make([]fileCandidate, 0, len(matches))
	for _, p := range matches {
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() || fi.Size() <= 0 {
			continue
		}
		cands = append(cands, fileCandidate{
			path:    p,
			modNano: fi.ModTime().UnixNano(),
			size:    fi.Size(),
		})
	}
	if len(cands) == 0 {
		return nil
	}
	sort.Slice(cands, func(i, j int) bool {
		return cands[i].modNano > cands[j].modNano
	})
	if len(cands) > rolloutRateLimitsMaxFiles {
		cands = cands[:rolloutRateLimitsMaxFiles]
	}

	var best *RateLimitsSnapshot
	for _, cand := range cands {
		snap := readLatestRateLimitsFromRolloutFile(cand.path, cand.size)
		if snap == nil {
			continue
		}
		if best == nil || snap.UpdatedAtMs > best.UpdatedAtMs {
			best = snap
		}
	}
	return best
}

func readLatestRateLimitsFromRolloutFile(path string, size int64) *RateLimitsSnapshot {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	skipFirst := false
	if size > rolloutRateLimitsTailBytes {
		if _, err := f.Seek(size-rolloutRateLimitsTailBytes, io.SeekStart); err != nil {
			return nil
		}
		skipFirst = true
	}
	raw, err := io.ReadAll(f)
	if err != nil || len(raw) == 0 {
		return nil
	}
	lines := bytes.Split(raw, []byte{'\n'})
	start := 0
	if skipFirst && len(lines) > 1 {
		start = 1
	}

	for i := len(lines) - 1; i >= start; i-- {
		line := lines[i]
		if len(line) == 0 || !bytes.Contains(line, []byte(`"token_count"`)) || !bytes.Contains(line, []byte(`"rate_limits"`)) {
			continue
		}
		var env struct {
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Payload   struct {
				Type       string `json:"type"`
				RateLimits *struct {
					LimitID   string                  `json:"limit_id"`
					LimitIDCC string                  `json:"limitId"`
					LimitName string                  `json:"limit_name"`
					LimitNmCC string                  `json:"limitName"`
					PlanType  string                  `json:"plan_type"`
					PlanTypCC string                  `json:"planType"`
					Primary   *rolloutRateLimitWindow `json:"primary"`
					Secondary *rolloutRateLimitWindow `json:"secondary"`
				} `json:"rate_limits"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &env) != nil || env.Type != "event_msg" || env.Payload.Type != "token_count" || env.Payload.RateLimits == nil {
			continue
		}
		rl := env.Payload.RateLimits
		pWin := normalizeRolloutRateLimitWindow(rl.Primary)
		sWin := normalizeRolloutRateLimitWindow(rl.Secondary)
		if pWin == nil && sWin == nil {
			continue
		}
		norm := map[string]any{}
		if lid := firstNonEmptyStr(rl.LimitIDCC, rl.LimitID); lid != "" {
			norm["limitId"] = lid
		}
		if lname := firstNonEmptyStr(rl.LimitNmCC, rl.LimitName); lname != "" {
			norm["limitName"] = lname
		}
		if plan := firstNonEmptyStr(rl.PlanTypCC, rl.PlanType); plan != "" {
			norm["planType"] = plan
		}
		if pWin != nil {
			norm["primary"] = pWin
		}
		if sWin != nil {
			norm["secondary"] = sWin
		}
		encoded, err := json.Marshal(norm)
		if err != nil {
			continue
		}
		tsMs := parseRolloutISOToMs(env.Timestamp)
		return &RateLimitsSnapshot{
			RateLimits:  encoded,
			UpdatedAtMs: tsMs,
		}
	}
	return nil
}
