package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	nextPromptTimeout       = 12 * time.Second
	nextPromptMaxCacheSize  = 48
	nextPromptStaleCutoff   = 30 * time.Minute
	nextPromptMaxUserRunes  = 600
	nextPromptMaxAsstRunes  = 1200
	nextPromptAsstTailRunes = 420
	nextPromptMaxSugRunes   = 110
)

const (
	SuggestionSourceNative    = "native"
	SuggestionSourcePredicted = "predicted"
)

type nextPromptCacheEntry struct {
	TurnKey    string
	Suggestion string
	Abstained  bool
	UpdatedAt  time.Time
}

type nextPromptFlightKey struct {
	session, turn string
}

type nextPromptFlight struct {
	key    nextPromptFlightKey
	done   chan struct{}
	entry  nextPromptCacheEntry // published by closing done
	ctx    context.Context
	cancel context.CancelFunc
}

type nextPromptEngine struct {
	mu          sync.RWMutex
	cache       map[string]nextPromptCacheEntry
	inFlight    map[nextPromptFlightKey]*nextPromptFlight
	latest      map[string]*nextPromptFlight
	lastSkipLog map[string]string // sessionKey -> "turnKey:reason" for once-per-turn skip logging
}

var (
	reNextPromptAbstain = regexp.MustCompile(`(?i)^(?:no_suggestion|none|n/a|null|empty|skip|\(none\)|无建议|留空|なし|없음|제안 없음|aucune suggestion|keine vorschläge|sin sugerencias|öneri yok|yok)$`)
	reNextPromptFiller  = regexp.MustCompile(`(?i)^(?:继续|继续吧|请继续|好的|好|行|收到|谢谢|感谢|明白|没问题|ok|okay|continue|go ahead|proceed|thanks|thank you|looks good|sounds good|yes|no|done|got it|はい|了解|ありがとう|続けて|続行|네|알겠어요|감사합니다|계속|계속해|진행해|merci|d'accord|continuer|continuez|oui|non|danke|weiter|verstanden|ja|nein|gracias|vale|continuar|sí|entendido|devam|devam et|tamam|olur|anladım|teşekkürler|teşekkür ederim|sağ ol|evet|hayır)\s*[。.!！?？]*$`)
	reNextPromptBullet  = regexp.MustCompile(`^[-*•\d.)]+\s+`)
	reTaskMdLine        = regexp.MustCompile(`^\s*[-*]\s*\[( |x|X|/)\]\s+(.+?)\s*$`)
	reBGNotifPrefix     = regexp.MustCompile(`(?i)^(?:\[(?:后台任务|cron|scheduled|background|system|notification|timer)\]|<system_message>|<task-notification>)`)
	rePunctNorm         = regexp.MustCompile(`[\s，。,.!！?？、:;：；"'` + "`" + `()（）\[\]]+`)
)

func (e *nextPromptEngine) clearAll() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	ids := make([]string, 0, len(e.cache))
	for id := range e.cache {
		ids = append(ids, id)
	}
	e.cache = make(map[string]nextPromptCacheEntry)
	for key, f := range e.inFlight {
		f.cancel()
		f.entry = nextPromptCacheEntry{TurnKey: key.turn, Abstained: true}
		close(f.done)
	}
	clear(e.inFlight)
	clear(e.latest)
	e.lastSkipLog = make(map[string]string)
	return ids
}

func (e *nextPromptEngine) shouldLogSkip(cascadeID, turnKey, reason string) bool {
	if reason == "" || reason == "running" || reason == "nil_details" || reason == "native_suggestions_present" || reason == "too_few_messages" {
		return false
	}
	sig := turnKey + ":" + reason
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lastSkipLog == nil {
		e.lastSkipLog = make(map[string]string)
	}
	if e.lastSkipLog[cascadeID] == sig {
		return false
	}
	if len(e.lastSkipLog) >= nextPromptMaxCacheSize {
		e.lastSkipLog = make(map[string]string)
	}
	e.lastSkipLog[cascadeID] = sig
	return true
}

func (e *nextPromptEngine) get(cascadeID, turnKey string) (nextPromptCacheEntry, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.cache == nil {
		return nextPromptCacheEntry{}, false
	}
	entry, ok := e.cache[cascadeID]
	if !ok || entry.TurnKey != turnKey {
		return nextPromptCacheEntry{}, false
	}
	return entry, true
}

func (e *nextPromptEngine) signature(cascadeID string) string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.cache == nil {
		return ""
	}
	entry, ok := e.cache[cascadeID]
	if !ok || entry.Suggestion == "" {
		return ""
	}
	return entry.TurnKey + ":" + entry.Suggestion
}

func (e *nextPromptEngine) put(cascadeID string, entry nextPromptCacheEntry) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.putLocked(cascadeID, entry)
}

func (e *nextPromptEngine) putLocked(cascadeID string, entry nextPromptCacheEntry) {
	if e.cache == nil {
		e.cache = make(map[string]nextPromptCacheEntry)
	}
	if _, replacing := e.cache[cascadeID]; !replacing && len(e.cache) >= nextPromptMaxCacheSize {
		var oldestID string
		var oldestAt time.Time
		for k, v := range e.cache {
			if oldestID == "" || v.UpdatedAt.Before(oldestAt) {
				oldestID = k
				oldestAt = v.UpdatedAt
			}
		}
		if oldestID != "" {
			delete(e.cache, oldestID)
		}
	}
	e.cache[cascadeID] = entry
}

func (p *Proxy) clearAllNextPromptCache() {
	ids := p.nextPrompt.clearAll()
	for _, id := range ids {
		p.notifyStreamTouch(id)
	}
}

func (p *Proxy) nextPromptSignature(cascadeID string) string {
	if p == nil || !p.AIAssistPrefs().NextPromptEnabled {
		return ""
	}
	return p.nextPrompt.signature(cascadeID)
}

func computeNextPromptTurnKey(details *TrajectoryDetails) string {
	if details == nil {
		return ""
	}
	lastID := ""
	lastText, userText := "", ""
	if n := len(details.AllMessages); n > 0 {
		last := details.AllMessages[n-1]
		lastID, lastText = last.ID, last.Text
		for i := n - 2; i >= 0; i-- {
			if details.AllMessages[i].Role == "user" {
				userText = details.AllMessages[i].Text
				break
			}
		}
	}
	// External histories use positional IDs. Equal-length edits are distinct turns.
	return fmt.Sprintf("%d:%d:%s:%x:%x", details.TotalSteps, len(details.AllMessages), lastID, sha256.Sum256([]byte(userText)), sha256.Sum256([]byte(lastText)))
}

type nextPromptChecklist struct {
	Completed  []string
	InProgress []string
	Pending    []string
}

func collectNextPromptChecklist(cascadeID string, details *TrajectoryDetails) nextPromptChecklist {
	var out nextPromptChecklist
	seen := make(map[string]bool)
	add := func(dst *[]string, text string) {
		t := redactSensitiveForAI(text)
		if t == "" {
			return
		}
		t = truncateRunesTail(t, 120)
		key := strings.ToLower(t)
		if seen[key] {
			return
		}
		seen[key] = true
		*dst = append(*dst, t)
	}

	// 1. Primary source: structured ActivePlan parsed from update_steps.
	if details != nil && details.ActivePlan != nil {
		for _, item := range details.ActivePlan.Items {
			switch item.Status {
			case "done", "skipped":
				add(&out.Completed, item.Title)
			case "in_progress":
				add(&out.InProgress, item.Title)
			case "pending", "failed":
				add(&out.Pending, item.Title)
			}
		}
	}

	// 2. Secondary source: read-only brain/<cascadeId>/task.md checkboxes.
	if cascadeID != "" && cascadeIDRe.MatchString(cascadeID) {
		if taskPath := resolveAntigravitySubPath("brain", cascadeID, "task.md"); taskPath != "" {
			if raw, err := os.ReadFile(taskPath); err == nil && len(raw) > 0 && len(raw) <= 256*1024 {
				for _, line := range strings.Split(string(raw), "\n") {
					m := reTaskMdLine.FindStringSubmatch(line)
					if len(m) != 3 {
						continue
					}
					switch strings.ToLower(m[1]) {
					case "x":
						add(&out.Completed, m[2])
					case "/":
						add(&out.InProgress, m[2])
					default:
						add(&out.Pending, m[2])
					}
				}
			}
		}
	}
	return out
}

func truncateRunesHeadAndTail(s string, maxRunes, tailRunes int) string {
	clean := redactSensitiveForAI(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	if tailRunes > maxRunes/2 {
		tailRunes = maxRunes / 2
	}
	if tailRunes < 60 {
		tailRunes = 60
	}
	headRunes := maxRunes - tailRunes - 8
	if headRunes < 40 {
		headRunes = 40
	}
	return strings.TrimSpace(string(runes[:headRunes])) + "\n…[omitted]…\n" + strings.TrimSpace(string(runes[len(runes)-tailRunes:]))
}

func truncateRunesTail(s string, maxRunes int) string {
	clean := redactSensitiveForAI(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return "…" + strings.TrimSpace(string(runes[len(runes)-maxRunes:]))
}

const (
	tradChineseMarkers = "為這說個會裡點體開關題機無時還後與實當應經嗎麼產設對圖區統發處動畫顯示連線請確認測試"
	simpChineseMarkers = "为这说个会里点体开关题机无时还后与实当应经吗么产设对图区统发处动画显示连线请确认测试"
)

// detectPromptLanguageLabel identifies non-Latin conversation languages from text.
// Returns "" for Latin-script languages (English, French, German, Spanish, Portuguese, ...)
// so the model mirrors the exact language of the user's messages instead of forcing English.
func detectPromptLanguageLabel(text string) string {
	c := countScripts(text)
	if c.kana >= 2 {
		return "Japanese"
	}
	if c.hangul >= 2 {
		return "Korean"
	}
	if c.han >= 3 || (c.han > 0 && c.han*2 >= c.latin) {
		var trad, simp int
		for _, r := range text {
			if strings.ContainsRune(tradChineseMarkers, r) {
				trad++
			} else if strings.ContainsRune(simpChineseMarkers, r) {
				simp++
			}
		}
		if trad > simp {
			return "Traditional Chinese"
		}
		return "Simplified Chinese"
	}
	if c.cyrillic >= 3 {
		return "Cyrillic (matching the user's exact language)"
	}
	if c.arabic >= 3 {
		return "Arabic"
	}
	if c.thai >= 3 {
		return "Thai"
	}
	if c.hebrew >= 3 {
		return "Hebrew"
	}
	return ""
}

// detectPromptLanguageFromTexts weights the latest user turn first, but falls back to earlier
// recent user turns when the latest turn is a short code/CLI command (e.g. "git status", "/compact").
func detectPromptLanguageFromTexts(lastUser string, userTexts []string, lastAssistant string) string {
	if label := detectPromptLanguageLabel(lastUser); label != "" {
		return label
	}
	trimmedLast := strings.TrimSpace(lastUser)
	// When the last user turn is empty, a slash command, or very short ASCII/CLI text,
	// inspect recent prior user messages before assuming Latin script.
	if trimmedLast == "" || strings.HasPrefix(trimmedLast, "/") || utf8.RuneCountInString(trimmedLast) <= 28 {
		for i := len(userTexts) - 1; i >= 0; i-- {
			if label := detectPromptLanguageLabel(userTexts[i]); label != "" {
				return label
			}
		}
	}
	if trimmedLast == "" {
		return detectPromptLanguageLabel(lastAssistant)
	}
	return ""
}

func isBackgroundNotificationMessage(text string) bool {
	t := strings.TrimSpace(text)
	return t == "" || reBGNotifPrefix.MatchString(t)
}

func isNextPromptSessionStale(rawResp *upstreamTrajectoryResp) bool {
	if rawResp == nil {
		return false
	}
	lastAct := extractLastActivityAt(rawResp.Trajectory.Steps)
	if lastAct == "" {
		return false
	}
	if parsed, err := time.Parse(time.RFC3339Nano, lastAct); err == nil {
		return time.Since(parsed) > nextPromptStaleCutoff
	}
	if parsed, err := time.Parse(time.RFC3339, lastAct); err == nil {
		return time.Since(parsed) > nextPromptStaleCutoff
	}
	return false
}

// shouldSkipNextPromptState checks turn/session state gates that must suppress
// both cached and newly scheduled predictions (e.g. running, error, proceed, interaction).
func shouldSkipNextPromptState(details *TrajectoryDetails) (bool, string) {
	if details == nil {
		return true, "nil_details"
	}
	if len(details.SuggestedResponses) > 0 {
		return true, "native_suggestions_present"
	}
	if details.Status == "CASCADE_RUN_STATUS_RUNNING" || details.HasRunningSubagents {
		return true, "running"
	}
	if details.HasError {
		return true, "has_error"
	}
	if details.CanProceed {
		return true, "can_proceed"
	}
	if details.PendingInteraction != nil {
		return true, "pending_interaction"
	}
	if len(details.QueuedMessages) > 0 {
		return true, "queued_messages"
	}
	if details.ParentConversation != "" {
		return true, "subagent"
	}
	if details.BranchOrigin != nil && details.BranchOrigin.IsSideQuestion {
		return true, "side_question"
	}
	if len(details.AllMessages) < 2 {
		return true, "too_few_messages"
	}

	// Verify last message is a completed assistant reply, and there is a real non-background user message.
	lastMsg := details.AllMessages[len(details.AllMessages)-1]
	if lastMsg.Role != "agent" && lastMsg.Role != "assistant" {
		return true, "last_not_assistant"
	}
	if strings.TrimSpace(lastMsg.Text) == "" {
		return true, "empty_assistant_reply"
	}

	// Check last user message is real (not a cron/background notification).
	var lastUserText string
	for i := len(details.AllMessages) - 2; i >= 0; i-- {
		m := details.AllMessages[i]
		if m.Role == "user" {
			lastUserText = strings.TrimSpace(m.Text)
			break
		}
	}
	if isBackgroundNotificationMessage(lastUserText) {
		return true, "background_or_missing_user"
	}
	return false, ""
}

func shouldSkipNextPromptPrediction(details *TrajectoryDetails, rawResp *upstreamTrajectoryResp) (bool, string) {
	if skip, reason := shouldSkipNextPromptState(details); skip {
		return true, reason
	}
	// Check staleness: avoid spending calls when browsing old historical sessions.
	if isNextPromptSessionStale(rawResp) {
		return true, "stale_session"
	}
	return false, ""
}

func buildNextPromptInput(cascadeID string, details *TrajectoryDetails) (string, nextPromptChecklist) {
	checklist := collectNextPromptChecklist(cascadeID, details)
	return buildNextPromptInputWithChecklist(details, checklist), checklist
}

func buildNextPromptInputWithChecklist(details *TrajectoryDetails, checklist nextPromptChecklist) string {

	var userTexts []string
	var lastUser string
	var lastAssistant CascadeMessageItem
	msgs := details.AllMessages
	startIdx := len(msgs) - 8
	if startIdx < 0 {
		startIdx = 0
	}
	window := msgs[startIdx:]
	for _, m := range window {
		if m.Role == "user" && !isBackgroundNotificationMessage(m.Text) {
			userTexts = append(userTexts, m.Text)
			lastUser = m.Text
		} else if m.Role == "agent" || m.Role == "assistant" {
			lastAssistant = m
		}
	}

	langLabel := detectPromptLanguageFromTexts(lastUser, userTexts, lastAssistant.Text)

	maxHint := "max 65 characters"
	switch langLabel {
	case "Simplified Chinese", "Traditional Chinese", "Japanese":
		maxHint = "max 26 characters"
	case "Korean":
		maxHint = "max 36 characters"
	}

	var sb strings.Builder
	sb.WriteString("You predict the single most likely next short message the USER will type into a mobile chat box after a completed assistant turn.\n")
	if langLabel != "" {
		sb.WriteString(fmt.Sprintf("Output language MUST match the user's language (%s) in a concise, natural, direct tone.\n", langLabel))
	} else {
		sb.WriteString("Output language MUST match the exact language of the user's messages above (e.g. English, Turkish, French, German, Spanish, Portuguese — do NOT switch languages) in a concise, natural, direct tone.\n")
	}
	sb.WriteString("Strict selection priority:\n")
	sb.WriteString("1. First priority: the smallest concrete next step the user explicitly asked for in recent goals or remaining pending task items that has NOT been done yet.\n")
	sb.WriteString("2. Second priority: a concrete verification, test run, or follow-up check strictly grounded in current task evidence and not yet completed.\n")
	sb.WriteString("3. Third priority: a natural user answer to a question in the assistant reply ONLY when earlier user goals already provide clear clues.\n")
	sb.WriteString("Strict abstention rules (output ONLY the exact token NO_SUGGESTION in all these cases):\n")
	sb.WriteString("- The task and user goals are already verified/complete with no remaining pending items.\n")
	sb.WriteString("- The assistant asks an open-ended question or offers choices (e.g. A vs B) where the user gave no prior preference.\n")
	sb.WriteString("- Predicting would guess unstated requirements, expand scope, or produce generic filler like \"continue\", \"ok\", \"thanks\", \"继续\", or \"好的\".\n")
	sb.WriteString("Hard constraints:\n")
	sb.WriteString(fmt.Sprintf("- Output ONLY ONE short, directly sendable user-voiced sentence (%s, no quotes, no bullets, no markdown), OR the exact token NO_SUGGESTION.\n", maxHint))
	sb.WriteString("- Never repeat items already marked completed [x].\n\n")

	if len(userTexts) > 0 {
		goalStart := len(userTexts) - 3
		if goalStart < 0 {
			goalStart = 0
		}
		sb.WriteString("Confirmed recent user goals:\n")
		for _, g := range userTexts[goalStart:] {
			sb.WriteString("- ")
			sb.WriteString(truncateRunesHeadAndTail(g, 240, 100))
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	if len(checklist.Completed) > 0 || len(checklist.InProgress) > 0 || len(checklist.Pending) > 0 {
		sb.WriteString("Task checklist state:\n")
		if len(checklist.Completed) > 0 {
			sb.WriteString("Already completed [x] (DO NOT suggest again): ")
			sb.WriteString(strings.Join(checklist.Completed, "; "))
			sb.WriteByte('\n')
		}
		if len(checklist.InProgress) > 0 {
			sb.WriteString("In progress [/]: ")
			sb.WriteString(strings.Join(checklist.InProgress, "; "))
			sb.WriteByte('\n')
		}
		if len(checklist.Pending) > 0 {
			sb.WriteString("Remaining pending [ ]: ")
			sb.WriteString(strings.Join(checklist.Pending, "; "))
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	if len(window) > 2 {
		sb.WriteString("Earlier trimmed turns:\n")
		for _, m := range window[:len(window)-2] {
			tag := "[ASSISTANT]"
			if m.Role == "user" {
				if isBackgroundNotificationMessage(m.Text) {
					tag = "[BACKGROUND_NOTIFICATION]"
				} else {
					tag = "[REAL_USER]"
				}
			}
			sb.WriteString(tag)
			sb.WriteByte(' ')
			sb.WriteString(truncateRunesHeadAndTail(m.Text, 200, 80))
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	sb.WriteString("[REAL_USER] Last user request:\n")
	sb.WriteString(truncateRunesTail(lastUser, nextPromptMaxUserRunes))
	sb.WriteString("\n\n")

	if len(lastAssistant.ToolDetails) > 0 {
		var toolLines []string
		startTool := len(lastAssistant.ToolDetails) - 6
		if startTool < 0 {
			startTool = 0
		}
		for _, td := range lastAssistant.ToolDetails[startTool:] {
			line := strings.TrimSpace(td.Name)
			if td.Summary != "" {
				line += ": " + truncateRunesTail(td.Summary, 100)
			}
			if td.Status != "" && strings.Contains(strings.ToLower(td.Status), "error") {
				line += " [ERROR]"
			}
			if line != "" {
				toolLines = append(toolLines, line)
			}
		}
		if len(toolLines) > 0 {
			sb.WriteString("[TOOL_SUMMARY]\n")
			sb.WriteString(strings.Join(toolLines, "\n"))
			sb.WriteString("\n\n")
		}
	}

	if evidence := collectNextPromptVerificationEvidence(window); evidence != "" {
		sb.WriteString("[VERIFICATION_EVIDENCE]\n")
		sb.WriteString(evidence)
		sb.WriteString("\n\n")
	}

	sb.WriteString("[ASSISTANT] Last assistant reply tail:\n")
	sb.WriteString(truncateRunesHeadAndTail(lastAssistant.Text, nextPromptMaxAsstRunes, nextPromptAsstTailRunes))

	return sb.String()
}

// collectNextPromptVerificationEvidence extracts bounded, redacted terminal/test verification
// evidence (command, exit code, output tail) from the latest turn so next-prompt prediction knows
// whether builds/tests passed or failed without repeating completed checks.
func collectNextPromptVerificationEvidence(window []CascadeMessageItem) string {
	var parts []string
	// Walk backwards through recent messages since the last user prompt.
	for i := len(window) - 1; i >= 0; i-- {
		m := window[i]
		if m.Role == "user" && !isBackgroundNotificationMessage(m.Text) {
			break
		}
		for j := len(m.ToolDetails) - 1; j >= 0 && len(parts) < 3; j-- {
			td := m.ToolDetails[j]
			if td.Command == "" && td.ExitCode == nil && td.ErrorText == "" {
				continue
			}
			var seg strings.Builder
			cmd := strings.TrimSpace(redactSensitiveForAI(td.Command))
			if cmd == "" {
				cmd = strings.TrimSpace(td.Name)
			}
			seg.WriteString(truncateRunesTail(cmd, 90))
			if td.ExitCode != nil {
				seg.WriteString(fmt.Sprintf(" (exit=%d)", *td.ExitCode))
			} else if td.Status != "" {
				seg.WriteString(" (" + td.Status + ")")
			}
			outTail := strings.TrimSpace(td.ErrorText)
			if outTail == "" {
				outTail = strings.TrimSpace(td.Output)
			}
			if outTail != "" {
				seg.WriteString(": ")
				seg.WriteString(truncateRunesTail(strings.ReplaceAll(outTail, "\n", " "), 120))
			}
			parts = append(parts, seg.String())
		}
	}
	if len(parts) == 0 {
		return ""
	}
	// Reverse back to chronological order.
	for l, r := 0, len(parts)-1; l < r; l, r = l+1, r-1 {
		parts[l], parts[r] = parts[r], parts[l]
	}
	return truncateRunesTail(strings.Join(parts, "\n"), 360)
}

func sanitizeNextPromptSuggestion(raw string, checklist nextPromptChecklist) string {
	s, _ := sanitizeNextPromptSuggestionWithReason(raw, checklist)
	return s
}

func sanitizeNextPromptSuggestionWithReason(raw string, checklist nextPromptChecklist) (string, string) {
	s := strings.TrimSpace(redactSensitiveForAI(raw))
	if s == "" {
		return "", "empty"
	}
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = reNextPromptBullet.ReplaceAllString(s, "")
	s = strings.Trim(s, "\"'`「」『』«»“”")
	s = strings.TrimSpace(s)

	if s == "" {
		return "", "empty"
	}
	if reNextPromptAbstain.MatchString(s) {
		return "", "abstained"
	}
	if reNextPromptFiller.MatchString(s) {
		return "", "filler"
	}
	if utf8.RuneCountInString(s) > nextPromptMaxSugRunes {
		return "", "too_long"
	}

	// Reject suggestions that duplicate an already-completed checklist item.
	normSug := strings.ToLower(rePunctNorm.ReplaceAllString(s, ""))
	if normSug == "" {
		return "", "empty"
	}
	for _, done := range checklist.Completed {
		normDone := strings.ToLower(rePunctNorm.ReplaceAllString(done, ""))
		if utf8.RuneCountInString(normDone) >= 6 && (normSug == normDone || strings.Contains(normSug, normDone) || strings.Contains(normDone, normSug)) {
			return "", "duplicate_completed"
		}
	}
	return s, ""
}

// ResolveOrScheduleNextPrompt returns effective (suggestedResponses, source) for an active stream frame.
// When native suggestions exist, they are returned untouched ("native").
// Otherwise, if NextPromptEnabled is on, cached predictions are returned immediately ("predicted") or
// an asynchronous prediction is scheduled once per turnKey and pushes back via notifyStreamTouch.
func (p *Proxy) ResolveOrScheduleNextPrompt(cascadeID string, details *TrajectoryDetails, rawResp *upstreamTrajectoryResp, allowSchedule bool) ([]string, string) {
	if details == nil {
		return nil, ""
	}
	if len(details.SuggestedResponses) > 0 {
		return details.SuggestedResponses, SuggestionSourceNative
	}
	if p == nil || !p.AIAssistPrefs().NextPromptEnabled || !p.IsNextPromptAvailable() {
		return nil, ""
	}

	turnKey := computeNextPromptTurnKey(details)
	if skip, reason := shouldSkipNextPromptState(details); skip {
		if allowSchedule && p.nextPrompt.shouldLogSkip(cascadeID, turnKey, reason) {
			slog.Info("[NextPrompt] skipped",
				"cascade_id", shortCascadeID(cascadeID),
				"reason", reason,
			)
		}
		return nil, ""
	}

	// Serve already-computed predictions for the exact same turn regardless of session age:
	// staleness only guards spending a new LLM call when opening old historical sessions,
	// never discarding an already-cached suggestion that is still valid for the current turn.
	if entry, ok := p.nextPrompt.get(cascadeID, turnKey); ok {
		if entry.Abstained || entry.Suggestion == "" {
			return nil, ""
		}
		return []string{entry.Suggestion}, SuggestionSourcePredicted
	}

	if !allowSchedule {
		return nil, ""
	}

	if isNextPromptSessionStale(rawResp) {
		if p.nextPrompt.shouldLogSkip(cascadeID, turnKey, "stale_session") {
			slog.Info("[NextPrompt] skipped",
				"cascade_id", shortCascadeID(cascadeID),
				"reason", "stale_session",
			)
		}
		return nil, ""
	}

	// Single-flight guard per (cascadeID, turnKey).
	flight, start := p.nextPrompt.acquire(cascadeID, turnKey)
	if !start {
		return nil, ""
	}
	prompt, checklist := buildNextPromptInput(cascadeID, details)
	go func() {
		startedAt := time.Now()
		rawText, usedModel, err := p.CallNextPromptModelResponse(flight.ctx, prompt)
		tookMs := time.Since(startedAt).Milliseconds()
		if err != nil {
			slog.Warn("[NextPrompt] prediction failed",
				"cascade_id", shortCascadeID(cascadeID),
				"model", usedModel.ID,
				"took_ms", tookMs,
				"err", err,
			)
			p.nextPrompt.finish(flight, nextPromptCacheEntry{
				TurnKey:   turnKey,
				Abstained: true,
				UpdatedAt: time.Now(),
			})
			return
		}

		cleaned, reason := sanitizeNextPromptSuggestionWithReason(rawText, checklist)
		if !p.nextPrompt.finish(flight, nextPromptCacheEntry{
			TurnKey:    turnKey,
			Suggestion: cleaned,
			Abstained:  cleaned == "",
			UpdatedAt:  time.Now(),
		}) {
			return
		}
		if cleaned != "" {
			slog.Info("[NextPrompt] ✨ generated",
				"cascade_id", shortCascadeID(cascadeID),
				"model", usedModel.ID,
				"took_ms", tookMs,
				"suggestion", cleaned,
			)
			p.notifyStreamTouch(cascadeID)
		} else {
			rawPreview := truncateRunesTail(strings.ReplaceAll(strings.TrimSpace(redactSensitiveForAI(rawText)), "\n", " "), 60)
			slog.Info("[NextPrompt] abstained",
				"cascade_id", shortCascadeID(cascadeID),
				"model", usedModel.ID,
				"reason", reason,
				"raw", rawPreview,
				"took_ms", tookMs,
			)
		}
	}()

	return nil, ""
}

// acquire joins only the same session and turn. Recheck the cache under the
// same lock so a result arriving after the first lookup cannot trigger a duplicate.
func (e *nextPromptEngine) acquire(session, turn string) (*nextPromptFlight, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := nextPromptFlightKey{session, turn}
	if f := e.inFlight[key]; f != nil {
		return f, false
	}
	f := &nextPromptFlight{key: key, done: make(chan struct{})}
	if cached, ok := e.cache[session]; ok && cached.TurnKey == turn {
		f.entry = cached
		close(f.done)
		return f, false
	}
	if e.inFlight == nil {
		e.inFlight = make(map[nextPromptFlightKey]*nextPromptFlight)
		e.latest = make(map[string]*nextPromptFlight)
	}
	f.ctx, f.cancel = context.WithTimeout(context.Background(), nextPromptTimeout)
	e.inFlight[key], e.latest[session] = f, f
	return f, true
}

// A prior turn may satisfy its own subscribers but cannot evict the current
// prediction. A cleared flight cannot publish into a restarted identical turn.
func (e *nextPromptEngine) finish(f *nextPromptFlight, entry nextPromptCacheEntry) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.inFlight[f.key] != f {
		return false
	}
	f.cancel()
	delete(e.inFlight, f.key)
	f.entry = entry
	close(f.done)
	if e.latest[f.key.session] != f {
		return false
	}
	delete(e.latest, f.key.session)
	e.putLocked(f.key.session, entry)
	return true
}

type aiAssistNextPromptReq struct {
	SessionID      string                   `json:"sessionId"`
	TurnKey        string                   `json:"turnKey"`
	Status         string                   `json:"status,omitempty"`
	Messages       []aiAssistNextPromptMsg  `json:"messages"`
	Checklist      *aiAssistNextPromptCheck `json:"checklist,omitempty"`
	LastActivityAt string                   `json:"lastActivityAt,omitempty"`
	Wait           *bool                    `json:"wait,omitempty"`
}

type aiAssistNextPromptMsg struct {
	Role        string                 `json:"role"`
	Text        string                 `json:"text"`
	ToolDetails []aiAssistNextToolItem `json:"toolDetails,omitempty"`
}

type aiAssistNextToolItem struct {
	Name      string `json:"name,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Status    string `json:"status,omitempty"`
	Command   string `json:"command,omitempty"`
	ExitCode  *int   `json:"exitCode,omitempty"`
	Output    string `json:"output,omitempty"`
	ErrorText string `json:"errorText,omitempty"`
}

type aiAssistNextPromptCheck struct {
	Completed  []string `json:"completed,omitempty"`
	InProgress []string `json:"inProgress,omitempty"`
	Pending    []string `json:"pending,omitempty"`
}

type aiAssistNextPromptResp struct {
	Enabled     bool     `json:"enabled"`
	Available   bool     `json:"available"`
	Status      string   `json:"status"`
	Reason      string   `json:"reason,omitempty"`
	TurnKey     string   `json:"turnKey,omitempty"`
	Suggestions []string `json:"suggestions"`
	Source      string   `json:"source,omitempty"`
}

func parseActivityTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if parsed, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return parsed, true
	}
	if parsed, err := time.Parse(time.RFC3339, s); err == nil {
		return parsed, true
	}
	return time.Time{}, false
}

// HandleAIAssistNextPrompt serves POST /gateway/ai-assist/next-prompt so non-Cascade workbenches
// (such as the ChatGPT / Codex workbench) reuse the exact same nextPromptEngine, preferences,
// staleness guard, prompt builder, sanitizer, and single-flight cache as AntiGravity.
func (p *Proxy) HandleAIAssistNextPrompt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "method not allowed"})
		return
	}

	var req aiAssistNextPromptReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid json"})
		return
	}

	enabled := p != nil && p.AIAssistPrefs().NextPromptEnabled
	available := p != nil && p.IsNextPromptAvailable()
	if !enabled || !available {
		_ = json.NewEncoder(w).Encode(aiAssistNextPromptResp{
			Enabled:     enabled,
			Available:   available,
			Status:      "disabled",
			Suggestions: []string{},
		})
		return
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing sessionId"})
		return
	}
	cacheKey := "ext:" + sessionID
	if len(sessionID) > 160 {
		cacheKey = fmt.Sprintf("ext-long:%x", sha256.Sum256([]byte(sessionID)))
	}

	// Build TrajectoryDetails from generic conversation messages so the exact same gate & prompt logic applies.
	details := TrajectoryDetails{
		CascadeID: sessionID,
		Status:    "CASCADE_RUN_STATUS_IDLE",
	}
	if strings.EqualFold(strings.TrimSpace(req.Status), "running") || strings.Contains(strings.ToUpper(req.Status), "RUNNING") {
		details.Status = "CASCADE_RUN_STATUS_RUNNING"
	}

	startIdx := 0
	if len(req.Messages) > 12 {
		startIdx = len(req.Messages) - 12
	}
	for i, m := range req.Messages[startIdx:] {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		switch role {
		case "user":
			role = "user"
		case "assistant", "agent":
			role = "assistant"
		default:
			continue
		}
		item := CascadeMessageItem{
			ID:   fmt.Sprintf("m%d", i),
			Role: role,
			Text: m.Text,
		}
		for _, td := range m.ToolDetails {
			item.ToolDetails = append(item.ToolDetails, ToolDetailItem{
				Name:      td.Name,
				Summary:   td.Summary,
				Status:    td.Status,
				Command:   td.Command,
				ExitCode:  td.ExitCode,
				Output:    td.Output,
				ErrorText: td.ErrorText,
			})
		}
		details.AllMessages = append(details.AllMessages, item)
	}
	details.TotalSteps = len(details.AllMessages)

	turnKey := strings.TrimSpace(req.TurnKey)
	if turnKey == "" {
		turnKey = computeNextPromptTurnKey(&details)
	}

	if skip, reason := shouldSkipNextPromptState(&details); skip {
		_ = json.NewEncoder(w).Encode(aiAssistNextPromptResp{
			Enabled:     true,
			Available:   true,
			Status:      "skipped",
			Reason:      reason,
			TurnKey:     turnKey,
			Suggestions: []string{},
		})
		return
	}

	writeResult := func(entry nextPromptCacheEntry) {
		resp := aiAssistNextPromptResp{
			Enabled: true, Available: true, TurnKey: turnKey,
			Status: "abstained", Suggestions: []string{},
		}
		if !entry.Abstained && entry.Suggestion != "" {
			resp.Status, resp.Source = "ready", SuggestionSourcePredicted
			resp.Suggestions = []string{entry.Suggestion}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}
	if entry, ok := p.nextPrompt.get(cacheKey, turnKey); ok {
		writeResult(entry)
		return
	}

	if ts, ok := parseActivityTimestamp(req.LastActivityAt); ok && time.Since(ts) > nextPromptStaleCutoff {
		_ = json.NewEncoder(w).Encode(aiAssistNextPromptResp{
			Enabled:     true,
			Available:   true,
			Status:      "skipped",
			Reason:      "stale_session",
			TurnKey:     turnKey,
			Suggestions: []string{},
		})
		return
	}

	var checklist nextPromptChecklist
	if req.Checklist != nil {
		addUnique := func(dst *[]string, items []string) {
			seen := make(map[string]bool)
			for _, raw := range items {
				t := truncateRunesTail(redactSensitiveForAI(raw), 120)
				if t == "" {
					continue
				}
				k := strings.ToLower(t)
				if seen[k] {
					continue
				}
				seen[k] = true
				*dst = append(*dst, t)
			}
		}
		addUnique(&checklist.Completed, req.Checklist.Completed)
		addUnique(&checklist.InProgress, req.Checklist.InProgress)
		addUnique(&checklist.Pending, req.Checklist.Pending)
	}

	wait := true
	if req.Wait != nil {
		wait = *req.Wait
	}
	flight, start := p.nextPrompt.acquire(cacheKey, turnKey)
	if start {
		prompt := buildNextPromptInputWithChecklist(&details, checklist)
		go func() {
			startedAt := time.Now()
			rawText, usedModel, err := p.CallNextPromptModelResponse(flight.ctx, prompt)
			tookMs := time.Since(startedAt).Milliseconds()
			if err != nil {
				slog.Warn("[NextPrompt] external prediction failed",
					"session_id", shortCascadeID(sessionID),
					"model", usedModel.ID,
					"took_ms", tookMs,
					"err", err,
				)
				finalEntry := nextPromptCacheEntry{
					TurnKey:   turnKey,
					Abstained: true,
					UpdatedAt: time.Now(),
				}
				p.nextPrompt.finish(flight, finalEntry)
				return
			}

			cleaned, reason := sanitizeNextPromptSuggestionWithReason(rawText, checklist)
			finalEntry := nextPromptCacheEntry{
				TurnKey:    turnKey,
				Suggestion: cleaned,
				Abstained:  cleaned == "",
				UpdatedAt:  time.Now(),
			}
			if !p.nextPrompt.finish(flight, finalEntry) {
				return
			}
			if cleaned != "" {
				slog.Info("[NextPrompt] ✨ generated (external)",
					"session_id", shortCascadeID(sessionID),
					"model", usedModel.ID,
					"took_ms", tookMs,
					"suggestion", cleaned,
				)
			} else {
				rawPreview := truncateRunesTail(strings.ReplaceAll(strings.TrimSpace(redactSensitiveForAI(rawText)), "\n", " "), 60)
				slog.Info("[NextPrompt] abstained (external)",
					"session_id", shortCascadeID(sessionID),
					"model", usedModel.ID,
					"reason", reason,
					"raw", rawPreview,
					"took_ms", tookMs,
				)
			}
		}()
	}

	if !wait {
		_ = json.NewEncoder(w).Encode(aiAssistNextPromptResp{
			Enabled:     true,
			Available:   true,
			Status:      "pending",
			TurnKey:     turnKey,
			Suggestions: []string{},
		})
		return
	}

	select {
	case <-flight.done:
		writeResult(flight.entry)
	case <-r.Context().Done():
		return
	}
}
