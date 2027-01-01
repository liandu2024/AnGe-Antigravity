package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	activitySummaryTimeout   = 6 * time.Second
	maxActivitySummaryCache  = 512
	activitySummaryCacheTTL  = 30 * time.Minute
	activitySummaryFailTTL   = 90 * time.Second
)

type activitySummaryCacheEntry struct {
	Title     string
	Failed    bool
	UpdatedAt time.Time
}

type activitySummaryFlight struct {
	done  chan struct{}
	title string
	err   error
}

type activitySummaryEngine struct {
	mu       sync.Mutex
	cache    map[string]activitySummaryCacheEntry
	inFlight map[string]*activitySummaryFlight
}

type aiAssistActivitySummaryReq struct {
	CacheKey    string `json:"cacheKey"`
	Phase       string `json:"phase"`       // "done" | "live"
	Lang        string `json:"lang"`        // "zh" | "en"
	ContextText string `json:"contextText"` // preceding commentary paragraph
	Actions     string `json:"actions"`     // compact list of files/commands/reasoning
	HasEdits    bool   `json:"hasEdits"`    // true only when actual fileChange items occurred in this segment
}

type aiAssistActivitySummaryResp struct {
	Available bool   `json:"available"`
	Cached    bool   `json:"cached,omitempty"`
	Title     string `json:"title"`
}

func (e *activitySummaryEngine) get(key string) (activitySummaryCacheEntry, bool) {
	if e == nil || key == "" {
		return activitySummaryCacheEntry{}, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cache == nil {
		return activitySummaryCacheEntry{}, false
	}
	ent, ok := e.cache[key]
	if !ok {
		return activitySummaryCacheEntry{}, false
	}
	ttl := activitySummaryCacheTTL
	if ent.Failed {
		ttl = activitySummaryFailTTL
	}
	if time.Since(ent.UpdatedAt) > ttl {
		delete(e.cache, key)
		return activitySummaryCacheEntry{}, false
	}
	return ent, true
}

func (e *activitySummaryEngine) put(key string, ent activitySummaryCacheEntry) {
	if e == nil || key == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cache == nil {
		e.cache = make(map[string]activitySummaryCacheEntry, 64)
	}
	if len(e.cache) >= maxActivitySummaryCache {
		now := time.Now()
		for k, v := range e.cache {
			if now.Sub(v.UpdatedAt) > activitySummaryCacheTTL/2 {
				delete(e.cache, k)
			}
		}
		if len(e.cache) >= maxActivitySummaryCache {
			// Clear oldest half cleanly when cache stays full.
			n := 0
			for k := range e.cache {
				delete(e.cache, k)
				n++
				if n >= maxActivitySummaryCache/2 {
					break
				}
			}
		}
	}
	e.cache[key] = ent
}

func buildActivitySummaryPrompt(req aiAssistActivitySummaryReq) string {
	isEn := strings.EqualFold(strings.TrimSpace(req.Lang), "en")
	isLive := strings.EqualFold(strings.TrimSpace(req.Phase), "live")
	ctxText := truncateRunesTail(redactSensitiveForAI(strings.TrimSpace(req.ContextText)), 240)
	actions := truncateRunesTail(redactSensitiveForAI(strings.TrimSpace(req.Actions)), 420)
	hasEdits := req.HasEdits || strings.Contains(actions, "Edited files:")

	var sb strings.Builder
	if isEn {
		if isLive {
			sb.WriteString("Write ONE ultra-short present-participle progress label (3 to 6 English words, e.g. \"Syncing today weather icon\", \"Checking forecast layout\") summarizing the coding step currently in progress.\n")
		} else if hasEdits {
			sb.WriteString("Write ONE ultra-short past-tense summary label (3 to 6 English words, e.g. \"Updated today forecast mapping\", \"Adjusted weather card spacing\") summarizing the completed coding step.\n")
		} else {
			sb.WriteString("Write ONE ultra-short past-tense inspection label (3 to 6 English words, e.g. \"Checked weather data and icons\", \"Verified forecast layout screenshots\") summarizing the read-only inspection/command step.\n")
		}
		if !hasEdits {
			sb.WriteString("CRITICAL: This step ran commands only and edited NO files. Do NOT claim anything was fixed, refactored, optimized, updated, or modified; base the label strictly on [Executed Actions].\n")
		}
		sb.WriteString("Rules: Output ONLY the plain phrase. No quotes, no markdown, no trailing period, no tool counts like 'Ran 3 commands'.\n")
	} else {
		if isLive {
			sb.WriteString("请把下面正在执行的编程步骤总结成一句极简中文进度短语（5 到 12 个汉字，不要以「已」开头，不加省略号、不加句号、不加引号或 Markdown，不要写「运行了N条命令」这类计数）。\n")
			sb.WriteString("示例风格：同步「今天」天气图标、排查天气数据与图标样式、检查预报卡渲染效果\n")
		} else if hasEdits {
			sb.WriteString("请把下面已完成的文件修改与验证步骤总结成一句极简中文完成短语（6 到 14 个汉字，必须以「已」开头，不加句号、不加引号或 Markdown，不要写「运行了N条命令」这类计数）。\n")
			sb.WriteString("示例风格：已同步今日天气图标、已调整预报卡字号与间距、已修复太阳轨道遮挡\n")
		} else {
			sb.WriteString("请把下面已完成的只读核查/命令执行步骤总结成一句极简中文核查短语（6 到 14 个汉字，必须以「已」开头，不加句号、不加引号或 Markdown，不要写「运行了N条命令」这类计数）。\n")
			sb.WriteString("示例风格：已排查天气数据与图标样式、已核对卡片布局与截图、已检查样式与渲染结果\n")
		}
		if !hasEdits {
			sb.WriteString("严格红线：本步骤未修改任何代码文件（仅运行了检查/构建/截图命令）。严禁使用「已优化、已重构、已修复、已修改、已调整、已同步、已更新」等虚假改动动词，绝不可把[Assistant Intent]中计划要做的事说成已经改完！\n")
		}
		sb.WriteString("只输出这一句短语本身，不要解释。\n")
	}
	if ctxText != "" {
		sb.WriteString("\n[Assistant Intent]\n")
		sb.WriteString(ctxText)
		sb.WriteString("\n")
	}
	if actions != "" {
		sb.WriteString("\n[Executed Actions]\n")
		sb.WriteString(actions)
		sb.WriteString("\n")
	}
	return sb.String()
}

func sanitizeActivitySummaryTitle(raw, phase, lang string, hasEdits bool) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.TrimLeft(s, "-*•#0123456789. \t")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.Trim(s, "\"'“”‘’ ")
	s = strings.TrimRight(s, "。.!！…:;；")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	for _, bad := range []string{"no_summary", "sorry", "cannot ", "i can't", "here is", "无法判断", "抱歉", "无法总结"} {
		if strings.Contains(low, bad) {
			return ""
		}
	}
	isEn := strings.EqualFold(strings.TrimSpace(lang), "en")
	if isEn {
		if len(s) < 4 || len(s) > 64 {
			return ""
		}
		if !hasEdits && !strings.EqualFold(strings.TrimSpace(phase), "live") {
			for _, fakeVerb := range []string{"fixed ", "refactored ", "optimized ", "updated ", "modified ", "edited ", "changed ", "implemented ", "added "} {
				if strings.HasPrefix(low, fakeVerb) {
					return ""
				}
			}
		}
		return s
	}
	runeLen := utf8.RuneCountInString(s)
	if runeLen < 3 {
		return ""
	}
	if runeLen > 22 {
		runes := []rune(s)
		s = string(runes[:21]) + "…"
	}
	isDone := !strings.EqualFold(strings.TrimSpace(phase), "live")
	if isDone && !strings.HasPrefix(s, "已") && !strings.HasPrefix(s, "完成") {
		if utf8.RuneCountInString(s) <= 18 {
			s = "已" + s
		}
	}
	if isDone && !hasEdits {
		for _, fakePrefix := range []string{"已优化", "已重构", "已修复", "已修改", "已改动", "已同步", "已调整", "已更新", "已实现", "已新增", "已替换", "已合并"} {
			if strings.HasPrefix(s, fakePrefix) {
				return ""
			}
		}
	}
	return s
}

// HandleAIAssistActivitySummary serves POST /gateway/ai-assist/activity-summary so the ChatGPT
// workbench can display ChatGPT.app-native concise semantic phase labels (e.g. "已排查天气数据与图标样式",
// "同步「今天」天气图标") by reusing the gateway's existing AI Assist lightweight model channel.
func (p *Proxy) HandleAIAssistActivitySummary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "method not allowed"})
		return
	}

	var req aiAssistActivitySummaryReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid json"})
		return
	}

	if p == nil || !p.IsAIAssistAvailable() {
		_ = json.NewEncoder(w).Encode(aiAssistActivitySummaryResp{
			Available: false,
			Title:     "",
		})
		return
	}

	cacheBase := strings.TrimSpace(req.CacheKey)
	phase := strings.ToLower(strings.TrimSpace(req.Phase))
	if phase != "live" {
		phase = "done"
	}
	lang := strings.ToLower(strings.TrimSpace(req.Lang))
	if lang != "en" {
		lang = "zh"
	}
	if cacheBase == "" || (strings.TrimSpace(req.ContextText) == "" && strings.TrimSpace(req.Actions) == "") {
		_ = json.NewEncoder(w).Encode(aiAssistActivitySummaryResp{
			Available: true,
			Title:     "",
		})
		return
	}
	if len(cacheBase) > 200 {
		cacheBase = cacheBase[:200]
	}
	hasEdits := req.HasEdits || strings.Contains(req.Actions, "Edited files:")
	editTag := "e0"
	if hasEdits {
		editTag = "e1"
	}
	fullKey := "v2\x00" + cacheBase + "\x00" + phase + "\x00" + lang + "\x00" + editTag

	if ent, ok := p.activitySummary.get(fullKey); ok {
		_ = json.NewEncoder(w).Encode(aiAssistActivitySummaryResp{
			Available: true,
			Cached:    true,
			Title:     ent.Title,
		})
		return
	}

	// Single-flight deduplication per (segment, phase, lang).
	p.activitySummary.mu.Lock()
	if p.activitySummary.inFlight == nil {
		p.activitySummary.inFlight = make(map[string]*activitySummaryFlight)
	}
	if fl, exists := p.activitySummary.inFlight[fullKey]; exists {
		p.activitySummary.mu.Unlock()
		select {
		case <-fl.done:
			_ = json.NewEncoder(w).Encode(aiAssistActivitySummaryResp{
				Available: true,
				Cached:    true,
				Title:     fl.title,
			})
		case <-r.Context().Done():
			_ = json.NewEncoder(w).Encode(aiAssistActivitySummaryResp{
				Available: true,
				Title:     "",
			})
		}
		return
	}
	fl := &activitySummaryFlight{done: make(chan struct{})}
	p.activitySummary.inFlight[fullKey] = fl
	p.activitySummary.mu.Unlock()

	prompt := buildActivitySummaryPrompt(aiAssistActivitySummaryReq{
		CacheKey:    cacheBase,
		Phase:       phase,
		Lang:        lang,
		ContextText: req.ContextText,
		Actions:     req.Actions,
		HasEdits:    hasEdits,
	})

	startedAt := time.Now()
	callCtx, cancel := context.WithTimeout(r.Context(), activitySummaryTimeout)
	defer cancel()

	rawText, usedModel, err := p.CallLSModelResponse(callCtx, prompt, nil)
	title := ""
	if err != nil {
		slog.Warn("[ActivitySummary] model call failed",
			"key", shortCascadeID(cacheBase),
			"phase", phase,
			"model", usedModel.ID,
			"took_ms", time.Since(startedAt).Milliseconds(),
			"err", err,
		)
	} else {
		title = sanitizeActivitySummaryTitle(rawText, phase, lang, hasEdits)
	}

	p.activitySummary.put(fullKey, activitySummaryCacheEntry{
		Title:     title,
		Failed:    err != nil || title == "",
		UpdatedAt: time.Now(),
	})

	p.activitySummary.mu.Lock()
	fl.title = title
	fl.err = err
	delete(p.activitySummary.inFlight, fullKey)
	close(fl.done)
	p.activitySummary.mu.Unlock()

	_ = json.NewEncoder(w).Encode(aiAssistActivitySummaryResp{
		Available: true,
		Title:     title,
	})
}

const shortConversationTitleTimeout = 8 * time.Second

func unwrapUserPromptForShortTitle(raw string) string {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "\r\n", "\n")
	if s == "" {
		return ""
	}
	// Strip native ChatGPT.app attachment/selection prompt wrapper before "## My request:"
	for _, marker := range []string{"\n## My request for Codex:\n", "\n## My request:\n", "## My request for Codex:\n", "## My request:\n"} {
		if idx := strings.LastIndex(s, marker); idx >= 0 {
			tail := strings.TrimSpace(s[idx+len(marker):])
			if tail != "" {
				s = tail
				break
			}
		}
	}
	// Strip Antigravity / Codex inline attachment footer block
	for _, marker := range []string{"\n参考附件（已上传至宿主机，可直接读取）：", "\n📎 附件（已上传到本机，可直接读取）："} {
		if idx := strings.Index(s, marker); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	// Strip simple <user_request>...</user_request> envelope if present
	low := strings.ToLower(s)
	if start := strings.Index(low, "<user_request>"); start >= 0 {
		if end := strings.Index(low[start:], "</user_request>"); end > len("<user_request>") {
			inner := strings.TrimSpace(s[start+len("<user_request>") : start+end])
			if inner != "" {
				s = inner
			}
		}
	}
	return strings.TrimSpace(s)
}

func containsHanRune(s string) bool {
	for _, r := range s {
		if (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) {
			return true
		}
	}
	return false
}

func buildShortTitlePrompt(cleanPrompt string) string {
	redacted := redactSensitiveForAI(cleanPrompt)
	// Keep beginning of prompt (first 420 runes) since intent is usually stated up front,
	// plus trailing 140 runes when the prompt is very long so final goal isn't missed.
	runes := []rune(redacted)
	snippet := redacted
	if len(runes) > 560 {
		snippet = string(runes[:420]) + "\n...\n" + string(runes[len(runes)-140:])
	}
	var sb strings.Builder
	if containsHanRune(snippet) {
		sb.WriteString("请将下面用户的对话需求总结为一个极简中文会话短标题（4 到 14 个汉字）。\n")
		sb.WriteString("风格参考：全面审查项目、个人目标管理系统、修复天气图标显示、优化首屏加载性能。\n")
		sb.WriteString("严格要求：只输出标题本身；不要带「标题：」前缀、引号、书名号、句号、问号、Markdown 或任何解释。\n\n")
	} else {
		sb.WriteString("Summarize the user's request below into ONE ultra-short conversation title (3 to 6 English words).\n")
		sb.WriteString("Examples: Full Project Code Review, Personal Goal Tracker App, Fix Weather Icon Sync.\n")
		sb.WriteString("Rules: Output ONLY the plain title. No quotes, no markdown, no trailing punctuation, no explanation.\n\n")
	}
	sb.WriteString("[User Request]\n")
	sb.WriteString(snippet)
	return sb.String()
}

func sanitizeShortConversationTitle(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.TrimLeft(s, "-*•#0123456789. \t")
	for _, prefix := range []string{"标题：", "标题:", "会话标题：", "会话标题:", "Title:", "title:"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
		}
	}
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.TrimRight(s, "。.!！?？…:;； ")
	s = strings.Trim(s, "\"'“”‘’《》「」【】 ")
	s = strings.TrimRight(s, "。.!！?？…:;； ")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	for _, bad := range []string{"no_title", "sorry", "cannot ", "i can't", "here is", "无法判断", "抱歉", "无法总结", "请提供"} {
		if strings.Contains(low, bad) {
			return ""
		}
	}
	if containsHanRune(s) {
		r := []rune(s)
		if len(r) < 2 {
			return ""
		}
		if len(r) > 22 {
			return string(r[:21]) + "…"
		}
		return s
	}
	if len(s) < 3 {
		return ""
	}
	if len(s) > 52 {
		return strings.TrimSpace(s[:51]) + "…"
	}
	return s
}

func deriveFallbackShortTitle(cleanPrompt string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(cleanPrompt)), " ")
	if s == "" {
		return ""
	}
	// Strip common spoken filler openers (especially voice-to-text transcripts)
	fillers := []string{
		"你好，", "你好,", "你好 ", "你好",
		"您好，", "您好,", "您好 ", "您好",
		"请问，", "请问,", "请问 ", "请问",
		"麻烦你", "麻烦帮我", "请帮我", "帮我", "帮忙",
		"我现在想", "我想", "我要", "我们需要", "我需要",
		"这个", "那个", "就是",
	}
	for round := 0; round < 3; round++ {
		trimmed := false
		for _, f := range fillers {
			if strings.HasPrefix(s, f) && utf8.RuneCountInString(s) > utf8.RuneCountInString(f)+4 {
				s = strings.TrimSpace(strings.TrimPrefix(s, f))
				trimmed = true
				break
			}
		}
		if !trimmed {
			break
		}
	}
	// Take first clause/sentence if it is meaningful
	for _, sep := range []string{"。", "？", "！", "?", "!", "\n"} {
		if idx := strings.Index(s, sep); idx > 0 {
			cand := strings.TrimSpace(s[:idx])
			if utf8.RuneCountInString(cand) >= 4 {
				s = cand
				break
			}
		}
	}
	s = strings.TrimRight(s, "，,、；;：:。！？?!")
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return ""
	}
	if len(r) > 20 {
		return string(r[:19]) + "…"
	}
	return string(r)
}

// GenerateShortConversationTitle produces a concise ChatGPT.app-style thread title for a Codex
// conversation by reusing the gateway's existing AI Assist lightweight model channel, with a
// deterministic fallback for very long (>24 rune) voice/text prompts when AI Assist is unavailable.
func (p *Proxy) GenerateShortConversationTitle(ctx context.Context, rawPrompt string) (string, bool) {
	cleanPrompt := unwrapUserPromptForShortTitle(rawPrompt)
	if cleanPrompt == "" {
		return "", false
	}
	if p != nil && p.IsAIAssistAvailable() {
		callCtx := ctx
		if callCtx == nil {
			callCtx = context.Background()
		}
		callCtx, cancel := context.WithTimeout(callCtx, shortConversationTitleTimeout)
		defer cancel()

		startedAt := time.Now()
		prompt := buildShortTitlePrompt(cleanPrompt)
		rawOut, usedModel, err := p.CallLSModelResponse(callCtx, prompt, nil)
		if err != nil {
			slog.Warn("[AutoTitle] Codex short title model call failed",
				"model", usedModel.ID,
				"took_ms", time.Since(startedAt).Milliseconds(),
				"err", err,
			)
		} else if title := sanitizeShortConversationTitle(rawOut); title != "" {
			return title, true
		}
	}
	if utf8.RuneCountInString(cleanPrompt) > 24 {
		if fb := deriveFallbackShortTitle(cleanPrompt); fb != "" {
			return fb, true
		}
	}
	return "", false
}
