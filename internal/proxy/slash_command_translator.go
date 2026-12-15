package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
)

const (
	slashDescMaxBatchItems      = 24
	slashDescMaxItemRunes       = 800
	slashDescMaxTotalBatchRunes = 8000
	slashDescChunkItems         = 8
	slashDescTranslateTimeout   = 20 * time.Second
	slashDescFallbackTimeout    = 18 * time.Second
	slashDescCacheMaxEntries    = 2000
	slashDescCacheMaxBytes      = 2 * 1024 * 1024 // 2 MiB hard budget for slash_command_translations.json
	slashDescDiskFlushDebounce  = 3 * time.Second
	slashDescFailBackoffTTL     = 90 * time.Second
)

// slashDescTranslatorState holds an isolated disk-backed cache for slash-command, skill,
// and MCP prompt descriptions so 150+ installed skills never evict thinking/step caches.
type slashDescTranslatorState struct {
	mu          sync.Mutex
	loaded      bool
	cachePath   string
	cache       map[string]liveTextCacheEntry
	totalBytes  int
	inFlight    map[string]chan struct{}
	failBackoff map[string]time.Time
	dirty       bool
	flushTimer  *time.Timer
}

func slashDescCacheFilePath() string {
	return filepath.Join(config.GetDataDir(), "slash_command_translations.json")
}

func normalizeSlashDescText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	collapsed := strings.Join(strings.Fields(trimmed), " ")
	return truncateToMaxRunes(collapsed, slashDescMaxItemRunes)
}

func makeSlashDescCacheKey(targetLang, normalizedText string) string {
	sum := sha256.Sum256([]byte(normalizedText))
	shortHash := hex.EncodeToString(sum[:16])
	return "slash_desc|" + strings.ToLower(strings.TrimSpace(targetLang)) + "|" + shortHash
}

func (st *slashDescTranslatorState) ensureLoadedLocked() {
	want := slashDescCacheFilePath()
	if st.loaded && st.cachePath == want {
		return
	}
	st.cachePath = want
	st.cache = make(map[string]liveTextCacheEntry)
	st.totalBytes = 0
	if st.inFlight == nil {
		st.inFlight = make(map[string]chan struct{})
	}
	if st.failBackoff == nil {
		st.failBackoff = make(map[string]time.Time)
	}
	st.loaded = true

	data, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var parsed map[string]liveTextCacheEntry
	if err := json.Unmarshal(data, &parsed); err != nil {
		slog.Warn("[SlashDescTranslate] Failed to parse slash_command_translations.json, starting fresh", "err", err)
		return
	}
	if parsed != nil {
		st.cache = parsed
		for k, v := range parsed {
			st.totalBytes += len(k) + len(v.Translated) + 48
		}
		st.evictIfNeededLocked()
	}
}

func (st *slashDescTranslatorState) scheduleDiskFlushLocked() {
	st.dirty = true
	if st.flushTimer != nil {
		return
	}
	st.flushTimer = time.AfterFunc(slashDescDiskFlushDebounce, func() {
		st.flushToDisk()
	})
}

func (st *slashDescTranslatorState) flushToDisk() {
	st.mu.Lock()
	st.flushTimer = nil
	if !st.dirty || st.cachePath == "" {
		st.mu.Unlock()
		return
	}
	st.dirty = false
	path := st.cachePath
	snap := make(map[string]liveTextCacheEntry, len(st.cache))
	for k, v := range st.cache {
		snap[k] = v
	}
	st.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func (st *slashDescTranslatorState) evictIfNeededLocked() {
	if len(st.cache) <= slashDescCacheMaxEntries && st.totalBytes <= slashDescCacheMaxBytes {
		return
	}
	type kv struct {
		k    string
		ts   string
		size int
	}
	all := make([]kv, 0, len(st.cache))
	for k, v := range st.cache {
		all = append(all, kv{k: k, ts: v.UpdatedAt, size: len(k) + len(v.Translated) + 48})
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].ts < all[j].ts
	})
	targetEntries := (slashDescCacheMaxEntries * 9) / 10
	targetBytes := (slashDescCacheMaxBytes * 9) / 10
	for _, entry := range all {
		if len(st.cache) <= targetEntries && st.totalBytes <= targetBytes {
			break
		}
		delete(st.cache, entry.k)
		st.totalBytes -= entry.size
		if st.totalBytes < 0 {
			st.totalBytes = 0
		}
	}
}

func (st *slashDescTranslatorState) putLocked(cacheKey, translated string) {
	st.ensureLoadedLocked()
	if old, existed := st.cache[cacheKey]; existed {
		st.totalBytes -= len(cacheKey) + len(old.Translated) + 48
		if st.totalBytes < 0 {
			st.totalBytes = 0
		}
	}
	st.cache[cacheKey] = liveTextCacheEntry{
		Translated: translated,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	st.totalBytes += len(cacheKey) + len(translated) + 48
	delete(st.failBackoff, cacheKey)
	st.evictIfNeededLocked()
	st.scheduleDiskFlushLocked()
}

func (p *Proxy) clearSlashDescTranslateBackoff() {
	if p == nil {
		return
	}
	st := &p.slashDescTranslator
	st.mu.Lock()
	st.failBackoff = make(map[string]time.Time)
	st.mu.Unlock()
}

// lookupSlashDescTranslation performs a synchronous 0ms lookup in the persistent slash-command
// description cache without ever issuing model calls.
func (p *Proxy) lookupSlashDescTranslation(targetLang, raw string) (string, bool) {
	if p == nil || strings.TrimSpace(targetLang) == "" {
		return "", false
	}
	norm := normalizeSlashDescText(raw)
	if norm == "" || !stepDetailNeedsTranslation(norm, targetLang) {
		return "", false
	}
	key := makeSlashDescCacheKey(targetLang, norm)
	st := &p.slashDescTranslator
	st.mu.Lock()
	st.ensureLoadedLocked()
	entry, ok := st.cache[key]
	st.mu.Unlock()
	if !ok || strings.TrimSpace(entry.Translated) == "" {
		return "", false
	}
	return entry.Translated, true
}

func buildSlashDescBatchPrompt(texts []string, targetLang, targetLangName string) string {
	type promptItem struct {
		I int    `json:"i"`
		T string `json:"t"`
	}
	arr := make([]promptItem, 0, len(texts))
	for i, txt := range texts {
		arr = append(arr, promptItem{I: i, T: redactSensitiveForAI(txt)})
	}
	encoded, _ := json.Marshal(arr)

	langSpec := targetLangName
	if langSpec == "" {
		langSpec = targetLang
	} else if targetLang != "" {
		langSpec = fmt.Sprintf("%s (%s)", targetLangName, targetLang)
	}

	var sb strings.Builder
	sb.WriteString("Translate each slash-command, skill, or MCP prompt description in the JSON array into concise, natural ")
	sb.WriteString(langSpec)
	sb.WriteString(" for an IDE command palette menu.\n")
	sb.WriteString("Rules:\n")
	sb.WriteString("1. Keep slash commands (e.g. /plan, /compact), code identifiers, file names, CLI flags, API/MCP names, product/framework names (e.g. React, Swift, Docker, Cloudflare, EGM, REA, WCAG, CWV), and acronyms verbatim.\n")
	sb.WriteString("2. Make each description clear and scannable without adding filler, numbering, or quotes.\n")
	sb.WriteString("3. Output ONLY a valid JSON array of objects [{\"i\":0,\"t\":\"...\"}, ...] matching the exact input indices `i`. No markdown fences.\n\n")
	sb.WriteString("Input:\n")
	sb.Write(encoded)
	return sb.String()
}

func buildSlashDescSinglePrompt(text, targetLang, targetLangName string) string {
	langSpec := targetLangName
	if langSpec == "" {
		langSpec = targetLang
	} else if targetLang != "" {
		langSpec = fmt.Sprintf("%s (%s)", targetLangName, targetLang)
	}
	var sb strings.Builder
	sb.WriteString("Translate the following IDE slash-command or skill description into concise, natural ")
	sb.WriteString(langSpec)
	sb.WriteString(". Keep slash commands, code identifiers, file names, CLI flags, product/framework names, and acronyms verbatim. Output ONLY the translated description with no explanation or quotes:\n\n")
	sb.WriteString(redactSensitiveForAI(text))
	return sb.String()
}

func (p *Proxy) handleSlashDescTranslate(
	w http.ResponseWriter,
	r *http.Request,
	req AIAssistTranslateRequest,
	startedAt time.Time,
	clientTag, sourceModule, kindSummary string,
) {
	result, canceled := p.translateSlashDescBatch(r.Context(), req, extractRequestLangHint(r), startedAt, clientTag, sourceModule, kindSummary)
	if canceled {
		return
	}
	writeJSONOK(w, result)
}

func (p *Proxy) translateSlashDescBatch(
	ctx context.Context,
	req AIAssistTranslateRequest,
	langHint string,
	startedAt time.Time,
	clientTag, sourceModule, kindSummary string,
) (AIAssistTranslateResponse, bool) {
	result := AIAssistTranslateResponse{
		Translations: make(map[string]string),
	}
	prefs := p.AIAssistPrefs()
	// Strict server-side gate: zero model calls when slashCommandTranslateEnabled is OFF (even if force=true).
	if !prefs.SlashCommandTranslateEnabled {
		p.recordTranslationLog(TranslationLogEntry{
			Client:     clientTag,
			Module:     sourceModule,
			Category:   "slash_command",
			Kind:       kindSummary,
			CascadeID:  req.CascadeID,
			TargetLang: strings.TrimSpace(req.TargetLang),
			Status:     "skipped",
			Requested:  len(req.Items),
			DurationMs: time.Since(startedAt).Milliseconds(),
			Error:      "slashCommandTranslateEnabled=false",
		})
		return result, false
	}

	targetLang, targetLangName, ok := resolveStepDetailTargetLang(prefs, req.TargetLang, langHint)
	if !ok {
		return result, false
	}
	result.TargetLang = targetLang

	type pendingSlot struct {
		cacheKey string
		text     string
		itemIDs  []string
	}
	type waitItem struct {
		id       string
		cacheKey string
		source   string
	}

	st := &p.slashDescTranslator
	var pending []pendingSlot
	pendingByKey := make(map[string]int)
	var waitChans []chan struct{}
	var waitItems []waitItem
	cacheHits := 0
	var cacheSamples []TranslationLogSample

	totalUncachedRunes := 0
	budgetFull := false
	limit := len(req.Items)
	if limit > slashDescMaxBatchItems {
		limit = slashDescMaxBatchItems
	}

	st.mu.Lock()
	st.ensureLoadedLocked()
	now := time.Now()
	for idx := 0; idx < limit; idx++ {
		item := req.Items[idx]
		itemID := strings.TrimSpace(item.ID)
		if itemID == "" {
			continue
		}
		trimmed := normalizeSlashDescText(item.Text)
		if trimmed == "" || !stepDetailNeedsTranslation(trimmed, targetLang) {
			continue
		}
		cacheKey := makeSlashDescCacheKey(targetLang, trimmed)
		if cached, hit := st.cache[cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
			result.Translations[itemID] = cached.Translated
			cacheHits++
			if len(cacheSamples) < translationLogMaxSamples {
				cacheSamples = append(cacheSamples, TranslationLogSample{Source: trimmed, Translated: cached.Translated})
			}
			continue
		}
		if until, backedOff := st.failBackoff[cacheKey]; backedOff && now.Before(until) && !req.Force {
			continue
		}
		if existingIdx, exists := pendingByKey[cacheKey]; exists {
			pending[existingIdx].itemIDs = append(pending[existingIdx].itemIDs, itemID)
			continue
		}
		if ch, inflight := st.inFlight[cacheKey]; inflight {
			waitChans = append(waitChans, ch)
			waitItems = append(waitItems, waitItem{id: itemID, cacheKey: cacheKey, source: trimmed})
			continue
		}

		// Stop queuing additional uncached items once the batch rune budget is full,
		// but keep scanning so trailing cached/in-flight items are still returned.
		if budgetFull {
			continue
		}
		runeLen := utf8.RuneCountInString(trimmed)
		if totalUncachedRunes+runeLen > slashDescMaxTotalBatchRunes && len(pending) > 0 {
			budgetFull = true
			continue
		}
		totalUncachedRunes += runeLen

		ch := make(chan struct{})
		st.inFlight[cacheKey] = ch
		pendingByKey[cacheKey] = len(pending)
		pending = append(pending, pendingSlot{
			cacheKey: cacheKey,
			text:     trimmed,
			itemIDs:  []string{itemID},
		})
	}
	st.mu.Unlock()

	for _, ch := range waitChans {
		select {
		case <-ch:
		case <-ctx.Done():
		}
	}
	if len(waitItems) > 0 {
		st.mu.Lock()
		for _, wi := range waitItems {
			if cached, hit := st.cache[wi.cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
				result.Translations[wi.id] = cached.Translated
				cacheHits++
				if len(cacheSamples) < translationLogMaxSamples {
					cacheSamples = append(cacheSamples, TranslationLogSample{Source: wi.source, Translated: cached.Translated})
				}
			}
		}
		st.mu.Unlock()
	}

	if len(pending) == 0 {
		if cacheHits > 0 {
			p.recordTranslationLog(TranslationLogEntry{
				Client:     clientTag,
				Module:     sourceModule,
				Category:   "slash_command",
				Kind:       kindSummary,
				CascadeID:  req.CascadeID,
				TargetLang: targetLang,
				Status:     "cache_hit",
				Requested:  limit,
				CacheHits:  cacheHits,
				Translated: cacheHits,
				DurationMs: time.Since(startedAt).Milliseconds(),
				Force:      req.Force,
				Samples:    cacheSamples,
			})
		}
		return result, false
	}

	texts := make([]string, len(pending))
	for i, slot := range pending {
		texts[i] = slot.text
	}

	type batchOutcome struct {
		translations map[string]string
	}
	doneCh := make(chan batchOutcome, 1)

	// Detach LLM calls from HTTP request context so rapid keystrokes cancelling client fetches
	// still populate the persistent disk cache cleanly instead of poisoning failBackoff.
	go func() {
		defer func() {
			st.mu.Lock()
			for _, slot := range pending {
				if ch, ok := st.inFlight[slot.cacheKey]; ok {
					delete(st.inFlight, slot.cacheKey)
					close(ch)
				}
			}
			st.mu.Unlock()
		}()

		var usedModel AIAssistModelInfo
		var lastErr error
		usedFallback := false
		accepted := make(map[int]string, len(pending))

		for start := 0; start < len(texts); start += slashDescChunkItems {
			end := start + slashDescChunkItems
			if end > len(texts) {
				end = len(texts)
			}
			chunkTexts := texts[start:end]
			chunkPrompt := buildSlashDescBatchPrompt(chunkTexts, targetLang, targetLangName)

			primaryCtx, primaryCancel := context.WithTimeout(context.Background(), slashDescTranslateTimeout)
			rawResp, chunkModel, primaryErr := p.CallLSModelResponse(primaryCtx, chunkPrompt, nil)
			primaryCancel()
			if chunkModel.ID != "" {
				usedModel = chunkModel
			}

			if primaryErr == nil {
				chunkAccepted := 0
				for relIdx, tr := range parseStepDetailBatchResponse(rawResp, len(chunkTexts)) {
					absIdx := start + relIdx
					if absIdx >= start && absIdx < end && isStepDetailTranslationAcceptable(pending[absIdx].text, tr, targetLang) {
						accepted[absIdx] = strings.TrimSpace(tr)
						chunkAccepted++
					}
				}
				// Only run bounded single-item retries when primary succeeded on most of the chunk
				// and dropped at most 2 items; total chunk parse failures defer to the fallback model.
				missingInChunk := len(chunkTexts) - chunkAccepted
				if chunkAccepted > 0 && missingInChunk > 0 && missingInChunk <= 2 {
					for relIdx, singleText := range chunkTexts {
						absIdx := start + relIdx
						if _, already := accepted[absIdx]; already {
							continue
						}
						singleCtx, singleCancel := context.WithTimeout(context.Background(), slashDescTranslateTimeout)
						sResp, sModel, sErr := p.CallLSModelResponse(singleCtx, buildSlashDescSinglePrompt(singleText, targetLang, targetLangName), nil)
						singleCancel()
						if sErr != nil {
							lastErr = sErr
							break
						}
						if sModel.ID != "" {
							usedModel = sModel
						}
						for _, tr := range parseStepDetailBatchResponse(sResp, 1) {
							if isStepDetailTranslationAcceptable(singleText, tr, targetLang) {
								accepted[absIdx] = strings.TrimSpace(tr)
								chunkAccepted++
							}
						}
					}
				}
				if chunkAccepted == 0 {
					lastErr = fmt.Errorf("empty/unparseable slash description translation output")
				}
			} else {
				lastErr = primaryErr
			}
		}

		if len(accepted) < len(pending) {
			missingIdx := make([]int, 0, len(pending)-len(accepted))
			missingTexts := make([]string, 0, len(pending)-len(accepted))
			for i, slot := range pending {
				if _, ok := accepted[i]; !ok {
					missingIdx = append(missingIdx, i)
					missingTexts = append(missingTexts, slot.text)
				}
			}
			if fb := p.ResolveAIAssistFallbackModel(context.Background(), usedModel.Enum); fb != nil {
				gotFallback := false
				for fStart := 0; fStart < len(missingTexts); fStart += slashDescChunkItems {
					fEnd := fStart + slashDescChunkItems
					if fEnd > len(missingTexts) {
						fEnd = len(missingTexts)
					}
					fbCtx, fbCancel := context.WithTimeout(context.Background(), slashDescFallbackTimeout)
					fbPrompt := buildSlashDescBatchPrompt(missingTexts[fStart:fEnd], targetLang, targetLangName)
					fbResp, fbUsed, fbErr := p.CallLSModelResponse(fbCtx, fbPrompt, fb)
					fbCancel()
					if fbErr == nil {
						for relIdx, tr := range parseStepDetailBatchResponse(fbResp, fEnd-fStart) {
							subIdx := fStart + relIdx
							if subIdx >= fStart && subIdx < fEnd {
								origIdx := missingIdx[subIdx]
								if isStepDetailTranslationAcceptable(pending[origIdx].text, tr, targetLang) {
									accepted[origIdx] = strings.TrimSpace(tr)
									gotFallback = true
								}
							}
						}
						if fbUsed.ID != "" {
							usedModel = fbUsed
						}
					} else {
						if len(accepted) == 0 {
							lastErr = fbErr
						}
						break
					}
				}
				if gotFallback {
					usedFallback = true
					lastErr = nil
				}
			}
		}

		batchTranslations := make(map[string]string, len(pending))
		translatedNow := 0
		var samples []TranslationLogSample
		st.mu.Lock()
		failUntil := time.Now().Add(slashDescFailBackoffTTL)
		for i, slot := range pending {
			if tr, ok := accepted[i]; ok && tr != "" {
				st.putLocked(slot.cacheKey, tr)
				translatedNow++
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: slot.text, Translated: tr})
				}
				for _, id := range slot.itemIDs {
					batchTranslations[id] = tr
				}
			} else {
				st.failBackoff[slot.cacheKey] = failUntil
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: slot.text})
				}
			}
		}
		st.mu.Unlock()

		engMode, prov, mdl := p.activeAIAssistEngineLogMeta(usedModel)
		status := "ok"
		errStr := ""
		if translatedNow == 0 {
			status = "error"
			if lastErr != nil {
				errStr = lastErr.Error()
			} else {
				errStr = "model returned 0 accepted slash command translations"
			}
		} else if usedFallback {
			status = "fallback_ok"
		}
		if len(samples) == 0 && len(cacheSamples) > 0 {
			samples = cacheSamples
		}
		p.recordTranslationLog(TranslationLogEntry{
			Client:     clientTag,
			Module:     sourceModule,
			Category:   "slash_command",
			Kind:       kindSummary,
			CascadeID:  req.CascadeID,
			TargetLang: targetLang,
			EngineMode: engMode,
			Provider:   prov,
			Model:      mdl,
			Status:     status,
			Requested:  limit,
			CacheHits:  cacheHits,
			Translated: translatedNow + cacheHits,
			DurationMs: time.Since(startedAt).Milliseconds(),
			Force:      req.Force,
			Error:      errStr,
			Samples:    samples,
		})

		doneCh <- batchOutcome{translations: batchTranslations}
	}()

	select {
	case out := <-doneCh:
		for id, tr := range out.translations {
			result.Translations[id] = tr
		}
		return result, false
	case <-ctx.Done():
		return result, true
	}
}
