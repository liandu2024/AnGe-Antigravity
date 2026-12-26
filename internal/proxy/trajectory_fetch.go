package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
)

// CancelCascadeStep invokes Antigravity LanguageServer's CancelCascadeSteps RPC to terminate a specific background step.
func (p *Proxy) CancelCascadeStep(cascadeID string, stepIndex int, port int, token string) error {
	if port == 0 {
		return fmt.Errorf("no active Antigravity upstream")
	}

	buf := GetSmallBuffer()
	defer PutSmallBuffer(buf)
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`,"stepIndices":[`)
	buf.WriteString(strconv.Itoa(stepIndex))
	buf.WriteString(`]}`)

	url := p.upstreamLSURL(port, "CancelCascadeSteps")
	req, err := http.NewRequest(http.MethodPost, url, buf)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("CancelCascadeSteps returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return nil
}

func (p *Proxy) fetchUpstreamTrajectory(cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	return p.fetchUpstreamTrajectoryWithContext(context.Background(), cascadeID, port, token)
}

func (p *Proxy) ensureInstanceID() uint64 {
	if p == nil {
		return 0
	}
	if id := p.instanceID.Load(); id != 0 {
		return id
	}
	newID := nextProxyInstanceID.Add(1)
	if p.instanceID.CompareAndSwap(0, newID) {
		return newID
	}
	return p.instanceID.Load()
}

func tokenIdentityDigest(token string) string {
	if token == "" {
		return "none"
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:8])
}

// trajectoryUpstreamKey computes a credential-free stable identity key binding proxy instance,
// upstream and account epochs, transport scheme, port, and truncated token digest.
func (p *Proxy) trajectoryUpstreamKey(port int, token string) string {
	instID := p.ensureInstanceID()
	scheme := p.ActiveUpstreamScheme()
	ep := uint64(0)
	if p != nil {
		ep = p.upstreamEpoch.Load()
	}
	return fmt.Sprintf("p%d:e%d:a%d:%s:%d:%s", instID, ep, cockpit.CurrentAccountEpoch(), scheme, port, tokenIdentityDigest(token))
}

func (p *Proxy) isTrajectoryUpstreamStillCurrent(upstreamKey string, scheme string, port int, token string, epochAtStart uint64) bool {
	if p == nil {
		return true
	}
	if p.upstreamEpoch.Load() != epochAtStart {
		return false
	}
	actPort, actTok := p.ActiveUpstream()
	if actPort > 0 && (actPort != port || actTok != token || p.ActiveUpstreamScheme() != scheme) {
		return false
	}
	return p.trajectoryUpstreamKey(port, token) == upstreamKey
}

func (p *Proxy) fetchUpstreamTrajectoryWithContext(ctx context.Context, cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	if IsDeletedCascade(cascadeID) {
		return nil, fmt.Errorf("cascade trajectory %s has been deleted", cascadeID)
	}

	tc := defaultTrajCache
	upstreamKey := p.trajectoryUpstreamKey(port, token)
	// Status-aware TTL: completed sessions rarely change, so cache them longer.
	// But if the cascade was just mutated (send/revert/cancel/interaction), bypass idle TTLs
	// so upstream commit lag never gets pinned in cache for 60s.
	maxAge := 800 * time.Millisecond
	if isCascadeRecentlyMutated(cascadeID) {
		maxAge = 250 * time.Millisecond
	} else {
		tc.trajCacheMu.RLock()
		if cached, ok := tc.trajCache[cascadeID]; ok && cached.matchesUpstream(port, upstreamKey) && cached.data != nil {
			if cached.data.Status != "" && cached.data.Status != "CASCADE_RUN_STATUS_RUNNING" {
				hasTitle := (cached.data.Trajectory.Annotations != nil && cached.data.Trajectory.Annotations.Title != "") ||
					cached.data.Trajectory.Summary != ""
				if hasTitle && len(cached.data.Trajectory.Steps) > 0 {
					maxAge = 60 * time.Second
				} else {
					maxAge = 5 * time.Second
				}
			}
		}
		tc.trajCacheMu.RUnlock()
	}

	resp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cascadeID, port, token, maxAge)
	// Fallback: If not found or empty steps, try loading from disk via LoadTrajectory and retry once.
	// Skip pointless LoadTrajectory retries when the trajectory was already loaded but exceeded our size cap.
	if (err != nil || (resp != nil && len(resp.Trajectory.Steps) == 0)) && !errors.Is(err, errUpstreamTrajectoryTooLarge) && port > 0 {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if loadErr := p.LoadTrajectory(cascadeID, port, token); loadErr == nil {
			tc.trajCacheMu.Lock()
			if cur, ok := tc.trajCache[cascadeID]; ok && cur.matchesUpstream(port, upstreamKey) {
				delete(tc.trajCache, cascadeID)
			}
			tc.trajCacheMu.Unlock()
			trajFlights.forget(upstreamKey + "\x00" + cascadeID)
			if retryResp, retryErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cascadeID, port, token, 0); retryErr == nil && retryResp != nil {
				return retryResp, nil
			}
		}
	}
	return resp, err
}

func (p *Proxy) lookupCascadeTitle(cascadeID string, port int, token string) string {
	if cascadeID == "" {
		return ""
	}

	defaultTrajCache.cascadeTitlesMu.RLock()
	cachedTitle, ok := defaultTrajCache.cascadeTitles[cascadeID]
	isFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()

	if ok && !isFallback && cachedTitle != "" && cachedTitle != "未命名会话" {
		return cachedTitle
	}

	if t := readAnnotationTitle(cascadeID); t != "" && t != "未命名会话" {
		setCachedCascadeTitle(cascadeID, t)
		return t
	}

	if port > 0 {
		defaultTrajCache.cascadeTitlesMu.RLock()
		lastFetch := defaultTrajCache.lastTitlesFetchTime
		defaultTrajCache.cascadeTitlesMu.RUnlock()

		// Rate limit: do not re-scan all trajectories if checked within the last 5 seconds
		if time.Since(lastFetch) >= 5*time.Second {
			summaries, err := p.fetchTrajectoriesSummaryWithTitles(port, token)
			defaultTrajCache.cascadeTitlesMu.Lock()
			defaultTrajCache.lastTitlesFetchTime = time.Now()
			if err == nil && len(summaries) > 0 {
				if defaultTrajCache.cascadeTitleFallback == nil {
					defaultTrajCache.cascadeTitleFallback = make(map[string]bool)
				}
				if len(defaultTrajCache.cascadeTitles) > maxCascadeTitlesSize {
					count := 0
					for k := range defaultTrajCache.cascadeTitles {
						delete(defaultTrajCache.cascadeTitles, k)
						delete(defaultTrajCache.cascadeTitleFallback, k)
						count++
						if count >= maxCascadeTitlesSize/4 {
							break
						}
					}
				}
				for cid, t := range summaries {
					if t != "" && t != "未命名会话" {
						defaultTrajCache.cascadeTitles[cid] = t
						delete(defaultTrajCache.cascadeTitleFallback, cid)
					}
				}
				newTitle := defaultTrajCache.cascadeTitles[cascadeID]
				newIsFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
				defaultTrajCache.cascadeTitlesMu.Unlock()
				if !newIsFallback && newTitle != "" && newTitle != "未命名会话" {
					return newTitle
				}
			} else {
				defaultTrajCache.cascadeTitlesMu.Unlock()
			}
		}
	}

	// Fallback to cached trajectory first user prompt (never overwrites an authoritative title).
	upstreamKey := p.trajectoryUpstreamKey(port, token)
	defaultTrajCache.trajCacheMu.RLock()
	entry, hasEntry := defaultTrajCache.trajCache[cascadeID]
	defaultTrajCache.trajCacheMu.RUnlock()
	if hasEntry && entry != nil && (port <= 0 || entry.matchesUpstream(port, upstreamKey)) && entry.data != nil {
		for _, s := range entry.data.Trajectory.Steps {
			if s.Type == "CORTEX_STEP_TYPE_USER_INPUT" {
				if t := extractTitleFromUserInput(s); t != "" && t != "未命名会话" {
					setCachedCascadeTitleFallback(cascadeID, t)
					return t
				}
			}
		}
	}

	if ok && cachedTitle != "" && cachedTitle != "未命名会话" {
		return cachedTitle
	}
	return ""
}

// LoadTrajectory asks upstream language_server to load a historical cascade into memory.
func (p *Proxy) LoadTrajectory(cascadeID string, port int, token string) error {
	if cascadeID == "" || port == 0 {
		return fmt.Errorf("invalid cascadeId or port")
	}

	url := p.upstreamLSURL(port, "LoadTrajectory")
	payload, _ := json.Marshal(map[string]string{"cascadeId": cascadeID})
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.shortClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("upstream LoadTrajectory returned %d: %s", resp.StatusCode, string(b))
	}

	return nil
}

// defaultMaxHistoricalSync bounds how many historical conversation DBs are eagerly
// loaded into language_server memory on startup/reconnect. Antigravity 2.35.0 keeps
// unlimited local history by default, so preloading only the newest sessions avoids
// unbounded memory bloat and startup stalls; older sessions still load lazily on demand
// via FetchTrajectory -> LoadTrajectory.
const defaultMaxHistoricalSync = 200

func maxHistoricalSyncLimit() int {
	raw := strings.TrimSpace(os.Getenv("MGY_MAX_HISTORICAL_SYNC"))
	if raw == "" {
		return defaultMaxHistoricalSync
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return defaultMaxHistoricalSync
	}
	return n
}

// SyncHistoricalTrajectories scans ~/.gemini/antigravity/conversations for historical session DBs
// and eagerly preloads the most recent sessions (capped by MGY_MAX_HISTORICAL_SYNC, default 200)
// into upstream language_server memory. Older sessions remain lazily loaded on demand via LoadTrajectory.
func (p *Proxy) SyncHistoricalTrajectories(port int, token string) error {
	if port == 0 {
		return fmt.Errorf("upstream port not set")
	}

	limit := maxHistoricalSyncLimit()
	tc := defaultTrajCache
	instance := p.ensureInstanceID()
	tokenID := tokenIdentityDigest(token)
	generation := p.historyGeneration.Load()
	if active, activeToken := p.ActiveUpstream(); limit != 0 && active > 0 && (active != port || (activeToken != "" && activeToken != token)) {
		return nil // stale startup goroutine
	}
	tc.historyMu.Lock()
	if generation != p.historyGeneration.Load() {
		tc.historyMu.Unlock()
		return nil
	}
	entry := tc.history[instance]
	if !entry.matches(port, generation, tokenID) {
		// Only retain a small number of idle proxy instances. Never evict an
		// active flight to make room for a new one.
		if entry == nil && len(tc.history) >= 16 {
			for id, old := range tc.history {
				if old.done == nil {
					delete(tc.history, id)
					break
				}
			}
		}
		entry = &historicalSync{port: port, generation: generation, tokenID: tokenID, loaded: make(map[string]bool)}
		tc.history[instance] = entry
	}
	if wait := entry.done; wait != nil {
		tc.historyMu.Unlock()
		<-wait
		return nil
	}
	entry.done = make(chan struct{})
	tc.historyMu.Unlock()
	defer func() {
		tc.historyMu.Lock()
		close(entry.done)
		entry.done = nil
		tc.historyMu.Unlock()
	}()

	if limit == 0 {
		return nil
	}

	convDir := resolveAntigravitySubPath("conversations")
	if convDir == "" {
		return fmt.Errorf("cannot resolve antigravity conversations directory")
	}
	entries, err := os.ReadDir(convDir)
	if err != nil {
		return err
	}

	type historicalCandidate struct {
		cascadeID string
		modTime   time.Time
	}
	var candidates []historicalCandidate
	// Directory and annotation I/O must not block another upstream's sync.
	var skippedIDs []string
	for _, file := range entries {
		name := file.Name()
		if !strings.HasSuffix(name, ".db") {
			continue
		}
		cascadeID := strings.TrimSuffix(name, ".db")
		tc.historyMu.RLock()
		loaded := entry.loaded[cascadeID]
		tc.historyMu.RUnlock()
		if loaded || IsDeletedCascade(cascadeID) {
			continue
		}

		// Skip archived sessions so high-volume archived workspaces never consume the eager preload
		// budget and starve active conversations in other workspaces. Archived sessions still appear
		// via JetboxSubscribeToSummaries and load on demand via LoadTrajectory when opened.
		if archived, found := readAnnotationArchived(cascadeID); found && archived {
			skippedIDs = append(skippedIDs, cascadeID)
			continue
		}

		info, err := file.Info()
		if err != nil {
			continue
		}

		if info.Size() == 0 {
			continue
		}

		// Empty session schemas are exactly 48KB (49152 bytes) with 0 steps.
		// If older than 15 minutes and <= 49152 bytes, skip loading old empty drafts.
		if info.Size() <= 49152 && time.Since(info.ModTime()) > 15*time.Minute {
			skippedIDs = append(skippedIDs, cascadeID)
			continue
		}

		candidates = append(candidates, historicalCandidate{
			cascadeID: cascadeID,
			modTime:   info.ModTime(),
		})
	}
	if len(skippedIDs) > 0 {
		tc.historyMu.Lock()
		for _, id := range skippedIDs {
			entry.loaded[id] = true
		}
		tc.historyMu.Unlock()
	}

	if len(candidates) == 0 {
		return nil
	}

	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].modTime.Equal(candidates[j].modTime) {
			return candidates[i].modTime.After(candidates[j].modTime)
		}
		return candidates[i].cascadeID < candidates[j].cascadeID
	})

	totalCandidates := len(candidates)
	if totalCandidates > limit {
		skipped := candidates[limit:]
		candidates = candidates[:limit]
		// Mark deferred older sessions as processed for this port so repeated calls do not keep
		// loading older batches; opening any of them still triggers on-demand LoadTrajectory.
		tc.historyMu.Lock()
		for _, s := range skipped {
			entry.loaded[s.cascadeID] = true
		}
		tc.historyMu.Unlock()
		slog.Info("[Proxy] Capping eager historical trajectory sync to newest sessions; older sessions load on demand",
			"syncing", limit, "total", totalCandidates)
	} else if verboseRPC {
		slog.Info(fmt.Sprintf("[Proxy] Syncing %d historical trajectories into upstream language_server...", totalCandidates))
	}

	concurrency := 2
	if concurrency > len(candidates) {
		concurrency = len(candidates)
	}

	workCh := make(chan string, len(candidates))
	for _, cand := range candidates {
		workCh <- cand.cascadeID
	}
	close(workCh)

	// Collect successful loads via a buffered channel to batch-write under a single lock.
	// Abort remaining eager preloads immediately if upstream encounters >= 4 consecutive errors/timeouts
	// so an overloaded language_server is never hammered for minutes; deferred sessions load on-demand.
	successCh := make(chan string, len(candidates))
	var consecutiveErrs atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for cid := range workCh {
				if generation != p.historyGeneration.Load() {
					return
				}
				if consecutiveErrs.Load() >= 4 {
					continue
				}
				err := p.LoadTrajectory(cid, port, token)
				if err == nil {
					consecutiveErrs.Store(0)
					successCh <- cid
				} else {
					nErr := consecutiveErrs.Add(1)
					if nErr == 4 {
						slog.Warn("[Proxy] Aborting remaining eager historical trajectory preload due to upstream pressure; sessions will load on demand", "port", port, "err", err)
					} else if verboseRPC {
						slog.Warn(fmt.Sprintf("[Proxy] Failed to load historical trajectory %s", cid), "err", err)
					}
				}
			}
		}()
	}
	wg.Wait()
	close(successCh)

	// Batch-write all successes under a single lock acquisition instead of per-item locking.
	tc.historyMu.Lock()
	for cid := range successCh {
		entry.loaded[cid] = true
	}
	tc.historyMu.Unlock()

	if verboseRPC {
		slog.Info("[Proxy] Finished syncing historical trajectories")
	}
	return nil
}

type recentConversationSummary struct {
	ID           string
	Title        string
	LastModified time.Time
}

func (p *Proxy) fetchRecentConversationSummaries(port int, token string) ([]recentConversationSummary, error) {
	raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
	if err != nil {
		return nil, err
	}

	var data struct {
		TrajectorySummaries map[string]struct {
			Summary          string `json:"summary"`
			LastModifiedTime string `json:"lastModifiedTime"`
			CreatedTime      string `json:"createdTime"`
			Annotations      *struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}

	items := make([]recentConversationSummary, 0, len(data.TrajectorySummaries))
	for id, sum := range data.TrajectorySummaries {
		t := ""
		if sum.Annotations != nil && sum.Annotations.Title != "" {
			t = sum.Annotations.Title
		} else if sum.Summary != "" {
			t = sum.Summary
		}
		if t == "" {
			continue
		}
		var lm time.Time
		if sum.LastModifiedTime != "" {
			lm, _ = parseTime(sum.LastModifiedTime)
		}
		if lm.IsZero() && sum.CreatedTime != "" {
			lm, _ = parseTime(sum.CreatedTime)
		}
		items = append(items, recentConversationSummary{
			ID:           id,
			Title:        t,
			LastModified: lm,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].LastModified.Equal(items[j].LastModified) {
			return items[i].LastModified.After(items[j].LastModified)
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func (p *Proxy) fetchTrajectoriesSummaryWithTitles(port int, token string) (map[string]string, error) {
	raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
	if err != nil {
		return nil, err
	}

	var data struct {
		TrajectorySummaries map[string]struct {
			Summary     string `json:"summary"`
			Annotations *struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}

	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}

	result := make(map[string]string)
	for id, sum := range data.TrajectorySummaries {
		t := ""
		if sum.Annotations != nil && sum.Annotations.Title != "" {
			t = sum.Annotations.Title
		} else if sum.Summary != "" {
			t = sum.Summary
		}
		if t != "" {
			result[id] = t
		}
	}
	return result, nil
}

func (p *Proxy) fetchUpstreamTrajectoryWithMaxAge(cascadeID string, port int, token string, maxAge time.Duration) (*upstreamTrajectoryResp, error) {
	return p.fetchUpstreamTrajectoryWithMaxAgeContext(context.Background(), cascadeID, port, token, maxAge)
}

func (p *Proxy) fetchUpstreamTrajectoryWithMaxAgeContext(ctx context.Context, cascadeID string, port int, token string, maxAge time.Duration) (*upstreamTrajectoryResp, error) {
	data, _, err := p.fetchUpstreamTrajectoryWithMaxAgeAndRaw(ctx, cascadeID, port, token, maxAge, false)
	return data, err
}

// fetchUpstreamTrajectoryWithTransientRaw fetches or serves a cached trajectory while returning
// the raw upstream JSON bytes directly from a cold singleflight read even when the payload exceeds
// maxRawTrajectoryCacheBytes (8 MiB), without retaining oversized rawJSON in permanent trajCache.
func (p *Proxy) fetchUpstreamTrajectoryWithTransientRaw(ctx context.Context, cascadeID string, port int, token string, maxAge time.Duration) (*upstreamTrajectoryResp, []byte, error) {
	return p.fetchUpstreamTrajectoryWithMaxAgeAndRaw(ctx, cascadeID, port, token, maxAge, true)
}

func (p *Proxy) fetchUpstreamTrajectoryWithMaxAgeAndRaw(ctx context.Context, cascadeID string, port int, token string, maxAge time.Duration, _ bool) (*upstreamTrajectoryResp, []byte, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if IsDeletedCascade(cascadeID) {
		return nil, nil, fmt.Errorf("cascade trajectory %s has been deleted", cascadeID)
	}

	upstreamKey := p.trajectoryUpstreamKey(port, token)
	defaultTrajCache.trajCacheMu.RLock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached.matchesUpstream(port, upstreamKey) {
		if time.Since(cached.fetchedAt) < maxAge {
			data, raw := cached.data, cached.rawJSON
			defaultTrajCache.trajCacheMu.RUnlock()
			return data, raw, nil
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	// Coalesce concurrent cache misses ONLY for the exact same upstream identity + cascadeID,
	// while always capturing transientRaw for the duration of the singleflight so mixed parsed +
	// desktop raw readers share 1 upstream call without pinning >8 MiB rawJSON in permanent cache.
	flightKey := upstreamKey + "\x00" + cascadeID
	return trajFlights.doCtxWithRaw(ctx, flightKey, func(upCtx context.Context) (*upstreamTrajectoryResp, []byte, error) {
		return p.fetchUpstreamTrajectoryUncachedForUpstream(upCtx, cascadeID, port, token, upstreamKey, true)
	})
}

// trajFlightGroup is a minimal singleflight keyed by (upstreamIdentityKey, cascadeID).
type trajFlightGroup struct {
	mu    sync.Mutex
	calls map[string]*trajFlightCall
}

type trajFlightCall struct {
	done         chan struct{}
	data         *upstreamTrajectoryResp
	transientRaw []byte
	err          error
}

var trajFlights = &trajFlightGroup{calls: make(map[string]*trajFlightCall)}

// forget detaches any in-flight call matching key (either an exact composite flight key
// or a bare cascadeID across all upstream identities) so later callers start a fresh request.
func (g *trajFlightGroup) forget(key string) {
	if key == "" {
		return
	}
	suffix := "\x00" + key
	g.mu.Lock()
	delete(g.calls, key)
	for k := range g.calls {
		if strings.HasSuffix(k, suffix) {
			delete(g.calls, k)
		}
	}
	g.mu.Unlock()
}

func (g *trajFlightGroup) hasInFlight(key string) bool {
	if key == "" {
		return false
	}
	suffix := "\x00" + key
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.calls[key]; ok {
		return true
	}
	for k := range g.calls {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	return false
}

func (g *trajFlightGroup) do(key string, fn func() (*upstreamTrajectoryResp, error)) (*upstreamTrajectoryResp, error) {
	return g.doCtx(context.Background(), key, func(context.Context) (*upstreamTrajectoryResp, error) {
		return fn()
	})
}

var (
	// maxRawTrajectoryCacheBytes bounds how large a raw GetCascadeTrajectory JSON payload
	// may be preserved verbatim in trajCache for zero-overhead desktop RPC replay.
	// Payloads larger than this threshold are decoded via streaming step-by-step JSON parsing
	// so multi-tens-of-MB sessions never allocate a single contiguous raw JSON buffer.
	maxRawTrajectoryCacheBytes int64 = 8 * 1024 * 1024

	// maxUpstreamTrajectoryBytes is the safety ceiling for streaming a single local
	// language_server GetCascadeTrajectory response (overrideable via MGY_MAX_UPSTREAM_TRAJECTORY_BYTES).
	maxUpstreamTrajectoryBytes int64 = 512 * 1024 * 1024

	// trajFlightTimeout caps a shared singleflight upstream GetCascadeTrajectory fetch.
	// Detached from short caller deadlines (e.g. 500ms list probes) and generous enough
	// for 65-250 MiB / 4,000+ step trajectories on slower disks or CPUs.
	trajFlightTimeout = 45 * time.Second

	// errUpstreamTrajectoryTooLarge signals that GetCascadeTrajectory exceeded maxUpstreamTrajectoryBytes.
	errUpstreamTrajectoryTooLarge = errors.New("upstream trajectory response exceeds safety limit")
)

func effectiveMaxUpstreamTrajectoryBytes() int64 {
	if raw := strings.TrimSpace(os.Getenv("MGY_MAX_UPSTREAM_TRAJECTORY_BYTES")); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	if maxUpstreamTrajectoryBytes > 0 {
		return maxUpstreamTrajectoryBytes
	}
	return 512 * 1024 * 1024
}

func formatByteLimit(limit int64) string {
	const mib = 1024 * 1024
	if limit >= mib && limit%mib == 0 {
		return fmt.Sprintf("%d MiB", limit/mib)
	}
	return fmt.Sprintf("%d bytes", limit)
}

type limitedCountingReader struct {
	r        io.Reader
	read     int64
	limit    int64
	exceeded bool
}

func (l *limitedCountingReader) Read(p []byte) (int, error) {
	if l.exceeded {
		return 0, errUpstreamTrajectoryTooLarge
	}
	if l.limit > 0 {
		rem := (l.limit + 1) - l.read
		if rem <= 0 {
			l.exceeded = true
			return 0, errUpstreamTrajectoryTooLarge
		}
		if int64(len(p)) > rem {
			p = p[:rem]
		}
	}
	n, err := l.r.Read(p)
	l.read += int64(n)
	if l.limit > 0 && l.read > l.limit {
		l.exceeded = true
		return n, errUpstreamTrajectoryTooLarge
	}
	return n, err
}

func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
	depth := 1
	for depth > 0 {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := t.(json.Delim); ok {
			switch d {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
	}
	return nil
}

// decodeUpstreamTrajectoryStreaming decodes a GetCascadeTrajectory JSON payload incrementally,
// streaming each element of trajectory.steps one TrajectoryStep at a time and compacting
// large inline images immediately. This avoids buffering 60-500 MiB of raw JSON in RAM
// while ignoring huge unknown upstream fields in O(nesting depth) memory.
func decodeUpstreamTrajectoryStreaming(r io.Reader, out *upstreamTrajectoryResp) error {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("expected top-level JSON object, got %v", tok)
	}

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("expected JSON object key, got %v", keyTok)
		}
		switch key {
		case "status":
			if err := dec.Decode(&out.Status); err != nil {
				return err
			}
		case "numTotalSteps":
			if err := dec.Decode(&out.NumTotalSteps); err != nil {
				return err
			}
		case "pendingAgentMessages":
			if err := dec.Decode(&out.PendingAgentMessages); err != nil {
				return err
			}
		case "trajectory":
			if err := decodeUpstreamTrajectoryBody(dec, out); err != nil {
				return err
			}
		default:
			switch strings.ToLower(key) {
			case "status":
				if err := dec.Decode(&out.Status); err != nil {
					return err
				}
			case "numtotalsteps":
				if err := dec.Decode(&out.NumTotalSteps); err != nil {
					return err
				}
			case "pendingagentmessages":
				if err := dec.Decode(&out.PendingAgentMessages); err != nil {
					return err
				}
			case "trajectory":
				if err := decodeUpstreamTrajectoryBody(dec, out); err != nil {
					return err
				}
			default:
				if err := skipJSONValue(dec); err != nil {
					return err
				}
			}
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return fmt.Errorf("expected closing '}', got %v", endTok)
	}
	return nil
}

func decodeUpstreamTrajectoryBody(dec *json.Decoder, out *upstreamTrajectoryResp) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("expected trajectory JSON object, got %v", tok)
	}

	decodeField := func(k string) error {
		switch k {
		case "trajectoryId", "trajectoryid":
			return dec.Decode(&out.Trajectory.TrajectoryID)
		case "cascadeId", "cascadeid":
			return dec.Decode(&out.Trajectory.CascadeID)
		case "trajectoryType", "trajectorytype":
			return dec.Decode(&out.Trajectory.TrajectoryType)
		case "workspaceUris", "workspaceuris":
			return dec.Decode(&out.Trajectory.WorkspaceUris)
		case "parentReferences", "parentreferences":
			return dec.Decode(&out.Trajectory.ParentReferences)
		case "annotations":
			return dec.Decode(&out.Trajectory.Annotations)
		case "summary":
			return dec.Decode(&out.Trajectory.Summary)
		case "metadata":
			return dec.Decode(&out.Trajectory.Metadata)
		case "executorMetadatas", "executormetadatas":
			return dec.Decode(&out.Trajectory.ExecutorMetadatas)
		case "steps":
			arrTok, err := dec.Token()
			if err != nil {
				return err
			}
			if arrTok == nil {
				return nil
			}
			if d, ok := arrTok.(json.Delim); !ok || d != '[' {
				return fmt.Errorf("expected steps JSON array, got %v", arrTok)
			}
			for dec.More() {
				var step TrajectoryStep
				if err := dec.Decode(&step); err != nil {
					return err
				}
				compactTrajectoryStepMedia(&step)
				out.Trajectory.Steps = append(out.Trajectory.Steps, step)
			}
			endArr, err := dec.Token()
			if err != nil {
				return err
			}
			if d, ok := endArr.(json.Delim); !ok || d != ']' {
				return fmt.Errorf("expected closing ']' for steps, got %v", endArr)
			}
			return nil
		default:
			return skipJSONValue(dec)
		}
	}

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("expected trajectory object key, got %v", keyTok)
		}
		switch key {
		case "trajectoryId", "cascadeId", "trajectoryType", "workspaceUris",
			"parentReferences", "annotations", "summary", "metadata",
			"executorMetadatas", "steps":
			if err := decodeField(key); err != nil {
				return err
			}
		default:
			if err := decodeField(strings.ToLower(key)); err != nil {
				return err
			}
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return fmt.Errorf("expected closing '}' for trajectory, got %v", endTok)
	}
	return nil
}

func (g *trajFlightGroup) doCtx(ctx context.Context, key string, fn func(context.Context) (*upstreamTrajectoryResp, error)) (*upstreamTrajectoryResp, error) {
	data, _, err := g.doCtxWithRaw(ctx, key, func(upCtx context.Context) (*upstreamTrajectoryResp, []byte, error) {
		d, e := fn(upCtx)
		return d, nil, e
	})
	return data, err
}

func (g *trajFlightGroup) doCtxWithRaw(ctx context.Context, key string, fn func(context.Context) (*upstreamTrajectoryResp, []byte, error)) (*upstreamTrajectoryResp, []byte, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	g.mu.Lock()
	c, ok := g.calls[key]
	if !ok {
		c = &trajFlightCall{done: make(chan struct{})}
		g.calls[key] = c
		go func() {
			upCtx, cancel := context.WithTimeout(context.Background(), trajFlightTimeout)
			defer func() {
				cancel()
				g.mu.Lock()
				if g.calls[key] == c {
					delete(g.calls, key)
				}
				g.mu.Unlock()
				close(c.done)
			}()
			c.data, c.transientRaw, c.err = fn(upCtx)
		}()
	}
	g.mu.Unlock()

	if ctx == nil {
		<-c.done
		return c.data, c.transientRaw, c.err
	}
	select {
	case <-c.done:
		return c.data, c.transientRaw, c.err
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
}

func (p *Proxy) fetchUpstreamTrajectoryUncached(ctx context.Context, cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	data, _, err := p.fetchUpstreamTrajectoryUncachedWithRaw(ctx, cascadeID, port, token, false)
	return data, err
}

func (p *Proxy) fetchUpstreamTrajectoryUncachedWithRaw(ctx context.Context, cascadeID string, port int, token string, captureTransientRaw bool) (*upstreamTrajectoryResp, []byte, error) {
	return p.fetchUpstreamTrajectoryUncachedForUpstream(ctx, cascadeID, port, token, p.trajectoryUpstreamKey(port, token), captureTransientRaw)
}

func (p *Proxy) fetchUpstreamTrajectoryUncachedForUpstream(ctx context.Context, cascadeID string, port int, token string, upstreamKey string, captureTransientRaw bool) (*upstreamTrajectoryResp, []byte, error) {
	scheme := p.ActiveUpstreamScheme()
	var epochAtStart uint64
	if p != nil {
		epochAtStart = p.upstreamEpoch.Load()
	}
	defaultTrajCache.trajCacheMu.RLock()
	gen := defaultTrajCache.cascadeGenLocked(cascadeID)
	defaultTrajCache.trajCacheMu.RUnlock()

	buf := GetSmallBuffer()
	defer PutSmallBuffer(buf)
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`}`)
	url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", scheme, port)

	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, buf)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, nil, fmt.Errorf("upstream returned %d: %s", resp.StatusCode, string(b))
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}

	maxBytes := effectiveMaxUpstreamTrajectoryBytes()
	rawCacheLimit := maxRawTrajectoryCacheBytes
	if rawCacheLimit > maxBytes {
		rawCacheLimit = maxBytes
	}

	rawBuf := GetHugeBuffer()
	defer PutHugeBuffer(rawBuf)
	if _, err := rawBuf.ReadFrom(io.LimitReader(reader, rawCacheLimit+1)); err != nil {
		return nil, nil, fmt.Errorf("failed to read upstream response: %w", err)
	}

	var data upstreamTrajectoryResp
	var preservedRaw []byte
	var transientRaw []byte

	if int64(rawBuf.Len()) > maxBytes {
		return nil, nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
	}

	if int64(rawBuf.Len()) <= rawCacheLimit {
		if err := json.Unmarshal(rawBuf.Bytes(), &data); err != nil {
			return nil, nil, fmt.Errorf("failed to decode upstream response: %w", err)
		}
		if rawBuf.Len() > 0 {
			preservedRaw = make([]byte, rawBuf.Len())
			copy(preservedRaw, rawBuf.Bytes())
			transientRaw = preservedRaw
		}
		compactTrajectoryMedia(&data)
	} else {
		// Response exceeds raw cache ceiling (8 MiB): never retain rawJSON in permanent trajCache.
		// When captureTransientRaw is true (always enabled on shared singleflight fetches), tee the
		// stream into a flight-scoped slice so mixed parsed + desktop raw waiters share 1 upstream call.
		var transientBuf bytes.Buffer
		tailReader := reader
		if captureTransientRaw {
			_, _ = transientBuf.Write(rawBuf.Bytes())
			tailReader = io.TeeReader(reader, &transientBuf)
		}
		combined := io.MultiReader(bytes.NewReader(rawBuf.Bytes()), tailReader)
		cr := &limitedCountingReader{r: combined, limit: maxBytes}
		if err := decodeUpstreamTrajectoryStreaming(cr, &data); err != nil {
			if cr.exceeded || errors.Is(err, errUpstreamTrajectoryTooLarge) {
				return nil, nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
			}
			return nil, nil, fmt.Errorf("failed to decode upstream response: %w", err)
		}
		if captureTransientRaw {
			if _, drainErr := io.Copy(io.Discard, cr); drainErr != nil {
				if cr.exceeded || errors.Is(drainErr, errUpstreamTrajectoryTooLarge) {
					return nil, nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
				}
				return nil, nil, fmt.Errorf("failed to read trailing upstream response: %w", drainErr)
			}
			transientRaw = transientBuf.Bytes()
		} else {
			// Drain trailing whitespace/newline so the keep-alive connection stays reusable.
			_, _ = io.Copy(io.Discard, io.LimitReader(reader, 4096))
		}
	}

	cacheComplete := true
	if data.NumTotalSteps > len(data.Trajectory.Steps) {
		fetchedTail, tailErr := p.fetchRemainingTrajectorySteps(ctx, cascadeID, port, token, &data, maxBytes)
		if fetchedTail {
			// Tail steps were stitched in-memory, so initial RPC bytes no longer match data.Trajectory.Steps.
			preservedRaw = nil
			transientRaw = nil
		}
		if tailErr != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			slog.Warn("[Proxy] Failed to page remaining trajectory steps; returning partial snapshot without caching",
				"cascadeId", shortCascadeID(cascadeID),
				"gotSteps", len(data.Trajectory.Steps),
				"numTotalSteps", data.NumTotalSteps,
				"err", tailErr)
			cacheComplete = false
			transientRaw = nil
		} else if data.NumTotalSteps > len(data.Trajectory.Steps) {
			// Upstream returned fewer steps than announced even after paging (e.g. concurrent revert or page cap);
			// avoid pinning a truncated snapshot in trajCache for 60s.
			preservedRaw = nil
			transientRaw = nil
			cacheComplete = false
		}
	}

	if cacheComplete && p.isTrajectoryUpstreamStillCurrent(upstreamKey, scheme, port, token, epochAtStart) {
		defaultTrajCache.trajCacheMu.Lock()
		if defaultTrajCache.cascadeGenLocked(cascadeID) == gen && p.isTrajectoryUpstreamStillCurrent(upstreamKey, scheme, port, token, epochAtStart) {
			defaultTrajCache.trajCache[cascadeID] = &trajectoryCacheEntry{
				fetchedAt:   time.Now(),
				port:        port,
				upstreamKey: upstreamKey,
				data:        &data,
				rawJSON:     preservedRaw,
			}
			defaultTrajCache.evictTrajCacheLocked()
		}
		defaultTrajCache.trajCacheMu.Unlock()
	}

	return &data, transientRaw, nil
}

func (p *Proxy) fetchRawCascadeTrajectoryBytes(ctx context.Context, bodyBytes []byte, port int, token string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	url := p.upstreamLSURL(port, "GetCascadeTrajectory")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, fmt.Errorf("upstream returned %d: %s", resp.StatusCode, string(b))
	}
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}
	maxBytes := effectiveMaxUpstreamTrajectoryBytes()
	cr := &limitedCountingReader{r: reader, limit: maxBytes}
	raw, err := io.ReadAll(cr)
	if err != nil {
		if cr.exceeded || errors.Is(err, errUpstreamTrajectoryTooLarge) {
			return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
		}
		return nil, err
	}
	return raw, nil
}

const maxTrajectoryStepPages = 64

// decodeUpstreamTrajectoryStepsStreaming decodes a GetCascadeTrajectorySteps JSON payload
// incrementally, compacting inline media per step without buffering huge responses in memory.
func decodeUpstreamTrajectoryStepsStreaming(r io.Reader) ([]TrajectoryStep, error) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok == nil {
		return nil, nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("expected top-level JSON object, got %v", tok)
	}

	var steps []TrajectoryStep
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("expected JSON object key, got %v", keyTok)
		}
		if key == "steps" || strings.EqualFold(key, "steps") {
			arrTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if arrTok == nil {
				continue
			}
			if d, ok := arrTok.(json.Delim); !ok || d != '[' {
				return nil, fmt.Errorf("expected steps JSON array, got %v", arrTok)
			}
			for dec.More() {
				var step TrajectoryStep
				if err := dec.Decode(&step); err != nil {
					return nil, err
				}
				compactTrajectoryStepMedia(&step)
				steps = append(steps, step)
			}
			endArr, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if d, ok := endArr.(json.Delim); !ok || d != ']' {
				return nil, fmt.Errorf("expected closing ']' for steps, got %v", endArr)
			}
		} else {
			if err := skipJSONValue(dec); err != nil {
				return nil, err
			}
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return nil, fmt.Errorf("expected closing '}', got %v", endTok)
	}
	return steps, nil
}

func (p *Proxy) fetchUpstreamTrajectoryStepsPage(
	ctx context.Context,
	cascadeID string,
	stepOffset int,
	port int,
	token string,
	maxBytes int64,
	trajectoryVerbosity string,
) ([]TrajectoryStep, error) {
	buf := GetSmallBuffer()
	defer PutSmallBuffer(buf)
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`,"stepOffset":`)
	buf.WriteString(strconv.Itoa(stepOffset))
	if trajectoryVerbosity != "" {
		buf.WriteString(`,"trajectoryVerbosity":`)
		buf.WriteString(strconv.Quote(trajectoryVerbosity))
	}
	buf.WriteString(`}`)

	url := p.upstreamLSURL(port, "GetCascadeTrajectorySteps")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, fmt.Errorf("GetCascadeTrajectorySteps(offset=%d) returned %d: %s", stepOffset, resp.StatusCode, string(b))
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}

	cr := &limitedCountingReader{r: reader, limit: maxBytes}
	steps, err := decodeUpstreamTrajectoryStepsStreaming(cr)
	if err != nil {
		if cr.exceeded || errors.Is(err, errUpstreamTrajectoryTooLarge) {
			return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
		}
		return nil, fmt.Errorf("failed to decode GetCascadeTrajectorySteps(offset=%d): %w", stepOffset, err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(reader, 4096))
	return steps, nil
}

// fetchRemainingTrajectorySteps pages in trailing steps omitted when upstream GetCascadeTrajectory
// truncates trajectory.steps due to its per-RPC payload budget (e.g. sessions containing large
// viewFile.mediaData videos or screenshots where len(steps) < numTotalSteps).
func (p *Proxy) fetchRemainingTrajectorySteps(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	data *upstreamTrajectoryResp,
	maxBytes int64,
) (fetched bool, err error) {
	for page := 0; page < maxTrajectoryStepPages && len(data.Trajectory.Steps) < data.NumTotalSteps; page++ {
		offset := len(data.Trajectory.Steps)
		pageSteps, pageErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, offset, port, token, maxBytes, "")
		if pageErr != nil || len(pageSteps) == 0 {
			if ctx.Err() != nil {
				return fetched, ctx.Err()
			}
			// If a single step embeds an oversized media blob causing default verbosity to fail or
			// yield 0 steps, retry this page once with PROD_UI verbosity (strips viewFile.mediaData)
			// so subsequent turns remain visible on mobile clients.
			fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, offset, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
			if fbErr == nil && len(fbSteps) > 0 {
				slog.Warn("[Proxy] GetCascadeTrajectorySteps fell back to PROD_UI verbosity for oversized page",
					"cascadeId", shortCascadeID(cascadeID),
					"offset", offset,
					"steps", len(fbSteps),
					"origErr", pageErr)
				pageSteps = fbSteps
				pageErr = nil
			} else if pageErr != nil {
				return fetched, pageErr
			} else {
				break
			}
		}
		data.Trajectory.Steps = append(data.Trajectory.Steps, pageSteps...)
		fetched = true
	}
	if len(data.Trajectory.Steps) > data.NumTotalSteps {
		data.NumTotalSteps = len(data.Trajectory.Steps)
	}
	return fetched, nil
}

// ParseTrajectoryDetailsCached returns a shallow copy of cached TrajectoryDetails if rawResp
// matches the cached trajectory entry, avoiding redundant regex/JSON scans across concurrent
// WebSocket stream subscribers, HTTP message polls, and the background Watcher.
func (p *Proxy) ParseTrajectoryDetailsCached(rawResp *upstreamTrajectoryResp) TrajectoryDetails {
	if rawResp == nil {
		return TrajectoryDetails{}
	}
	cid := rawResp.Trajectory.CascadeID
	sig := rawTrajectorySignature(rawResp)
	if cid != "" && sig != "" {
		defaultTrajCache.trajCacheMu.RLock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached.data == rawResp && cached.parsed != nil && cached.parsedSig == sig {
			cp := *cached.parsed
			defaultTrajCache.trajCacheMu.RUnlock()
			cp.ProceedDismissed = cp.CanProceed && IsProceedDismissed(cp.CascadeID, cp.TotalSteps)
			return cp
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}

	details := p.ParseTrajectoryDetails(rawResp)
	if cid != "" && sig != "" {
		stored := details
		defaultTrajCache.trajCacheMu.Lock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached.data == rawResp {
			cached.parsedSig = sig
			cached.parsed = &stored
		}
		defaultTrajCache.trajCacheMu.Unlock()
		if rawResp.NumTotalSteps > 0 || len(rawResp.Trajectory.Steps) > 0 || details.HasError || details.PendingInteraction != nil {
			stepCount := rawResp.NumTotalSteps
			if stepCount <= 0 {
				stepCount = len(rawResp.Trajectory.Steps)
			}
			defaultSummaryEnrichment.RecordFromDetails(cid, stepCount, "", rawResp.Status, details, false)
		}
	}
	return details
}

// FetchTrajectoryDetails fetches and parses full trajectory details for a cascade.
func (p *Proxy) FetchTrajectoryDetails(cascadeID string, maxAge time.Duration) (*TrajectoryDetails, error) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, fmt.Errorf("antigravity upstream not connected")
	}
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(cascadeID, port, token, maxAge)
	if err != nil {
		return nil, err
	}
	details := p.ParseTrajectoryDetailsCached(rawResp)
	if isUntitledPlaceholderTitle(details.Title) {
		if t := p.lookupCascadeTitle(cascadeID, port, token); t != "" {
			details.Title = t
		}
	}
	return &details, nil
}

// WatcherCascadeSnapshot holds root cascade summaries together with active subagent
// and live Swarm activity state used by the background Watcher.
type WatcherCascadeSnapshot struct {
	Summaries        map[string]map[string]interface{}
	RunningSubagents map[string]bool
	SwarmStates      map[string]*SwarmActivityState
}

func summaryFieldBool(s map[string]interface{}, key string) bool {
	if s == nil {
		return false
	}
	v, ok := s[key]
	if !ok || v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func summaryFieldInt(s map[string]interface{}, key string) int {
	if s == nil {
		return 0
	}
	switch n := s[key].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func summaryHasPendingAsyncWork(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	return summaryFieldBool(s, "notFullyIdle") ||
		summaryFieldInt(s, "backgroundTaskCount") > 0 ||
		summaryFieldBool(s, "hasRunningTasks") ||
		summaryFieldInt(s, "runningTaskCount") > 0 ||
		summaryFieldBool(s, "hasRunningSubagents")
}

func parseSummaryModTime(s map[string]interface{}) time.Time {
	if s == nil {
		return time.Time{}
	}
	raw, _ := s["lastModifiedTime"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

// FetchRawCascadeSummaries queries upstream GetAllCascadeTrajectories and returns non-subagent summaries
// along with a map of parent conversation IDs that currently have active running/busy subagents or Swarm workers.
func (p *Proxy) FetchRawCascadeSummaries() (map[string]map[string]interface{}, map[string]bool, error) {
	return p.FetchRawCascadeSummariesWithMaxAge(0)
}

// FetchRawCascadeSummariesWithMaxAge queries GetAllCascadeTrajectories allowing reuse of recent list snapshots.
func (p *Proxy) FetchRawCascadeSummariesWithMaxAge(maxAge time.Duration) (map[string]map[string]interface{}, map[string]bool, error) {
	snap, err := p.FetchWatcherCascadeSnapshot(maxAge, time.Now())
	if err != nil {
		return nil, nil, err
	}
	return snap.Summaries, snap.RunningSubagents, nil
}

// FetchWatcherCascadeSnapshot queries GetAllCascadeTrajectories (reusing recent snapshots up to maxAge),
// filters internal subagent/side-question entries, and computes active subagent and Swarm states for Watcher.
func (p *Proxy) FetchWatcherCascadeSnapshot(maxAge time.Duration, now time.Time) (*WatcherCascadeSnapshot, error) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, fmt.Errorf("antigravity upstream not connected")
	}
	if now.IsZero() {
		now = time.Now()
	}

	raw, err := p.fetchAllTrajectoriesRawMaxAge(context.Background(), port, token, maxAge)
	if err != nil {
		return nil, err
	}

	var envelope struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}

	summaries := envelope.TrajectorySummaries
	if summaries == nil {
		summaries = make(map[string]map[string]interface{})
	}

	filterDeletedZombieSummaries(summaries)

	rawStatuses := make(map[string]string, len(summaries))
	rawBusy := make(map[string]bool, len(summaries))
	rawModTimes := make(map[string]time.Time, len(summaries))
	subagentIDs := make(map[string]bool)
	subagentParents := make(map[string]string)
	subagentRoots := make(map[string]string)
	for id, s := range summaries {
		if s == nil || IsDeletedCascade(id) {
			continue
		}
		if st, _ := s["status"].(string); st != "" {
			rawStatuses[id] = st
		}
		if summaryHasPendingAsyncWork(s) {
			rawBusy[id] = true
		}
		if mt := parseSummaryModTime(s); !mt.IsZero() {
			rawModTimes[id] = mt
		}
		if isSubagentTrajectoryMap(s, id) {
			subagentIDs[id] = true
			if pid := extractSummaryParentID(s); pid != "" {
				subagentParents[id] = pid
				registerSubagentLink(pid, id)
			}
			if st := rawStatuses[id]; st != "" {
				noteSubagentRunStatus(id, st)
			}
			if rid := extractSummaryRootID(s); rid != "" {
				subagentRoots[id] = rid
			}
		}
	}
	resolveVisibleAncestor := func(id string) string {
		cur := id
		for depth := 0; depth < 8; depth++ {
			next := subagentParents[cur]
			if next == "" || next == cur {
				break
			}
			if !subagentIDs[next] {
				if _, exists := summaries[next]; exists && !IsDeletedCascade(next) {
					return next
				}
				break
			}
			cur = next
		}
		if root := subagentRoots[id]; root != "" && !subagentIDs[root] {
			if _, exists := summaries[root]; exists && !IsDeletedCascade(root) {
				return root
			}
		}
		return ""
	}

	runningSubagents := make(map[string]bool)
	subagentAncestors := make(map[string]string, len(subagentIDs))
	activeSubagentsByAncestor := make(map[string][]string)
	idleSubagentsByAncestor := make(map[string][]string)
	// Filter out internal subagent sessions while tracking parents of actively running
	// OR waiting-with-background-work subagents (e.g. Swarm workers holding E2E/build commands or timers).
	for id, s := range summaries {
		if IsDeletedCascade(id) {
			delete(summaries, id)
			continue
		}
		if isSubagentTrajectoryMap(s, id) {
			ancestor := resolveVisibleAncestor(id)
			if ancestor != "" {
				subagentAncestors[id] = ancestor
				if rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" || rawBusy[id] {
					activeSubagentsByAncestor[ancestor] = append(activeSubagentsByAncestor[ancestor], id)
				} else {
					idleSubagentsByAncestor[ancestor] = append(idleSubagentsByAncestor[ancestor], id)
				}
			}
			delete(summaries, id)
		} else if isSideQuestionTrajectoryMap(s, id) {
			delete(summaries, id)
		}
	}

	swarmStates := make(map[string]*SwarmActivityState)
	hasIdleLiveSwarm := false
	for id, s := range summaries {
		if s == nil || IsCascadeArchived(id, s) {
			continue
		}
		if sw := InspectSwarmActivityForWatcher(id, rawStatuses, rawBusy, rawModTimes, now); sw != nil && sw.HasSwarm {
			swarmStates[id] = sw
			if sw.IsActivelyWorking() {
				runningSubagents[id] = true
			} else if sw.LiveWorkerCount > 0 {
				hasIdleLiveSwarm = true
			}
		}
	}

	// Propagate active subagents to their root ancestor, ignoring Swarm workers explicitly marked killed.
	for ancestor, sids := range activeSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			runningSubagents[ancestor] = true
			break
		}
	}

	hasIdleNonKilledSubagent := false
	for ancestor, sids := range idleSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			hasIdleNonKilledSubagent = true
			break
		}
		if hasIdleNonKilledSubagent {
			break
		}
	}

	// Best-effort ListBackgroundTasks backfill for Swarm workers or idle non-killed subagents:
	// catches workers waiting on long-running commands/timers even when upstream summaries
	// omit notFullyIdle/backgroundTaskCount (while honoring IsDaemon=true exemptions).
	if (hasIdleLiveSwarm || hasIdleNonKilledSubagent) && p.shortClient != nil {
		bgCtx, bgCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		bgTasks, _, bgErr := p.fetchGlobalBackgroundTasksMaxAge(bgCtx, port, token, maxAge)
		bgCancel()
		if bgErr == nil && len(bgTasks) > 0 {
			bgBusyByConv := make(map[string]bool)
			for _, task := range bgTasks {
				if task.IsDaemon || strings.TrimSpace(task.ConversationID) == "" {
					continue
				}
				cid := strings.TrimSpace(task.ConversationID)
				bgBusyByConv[cid] = true
				if ancestor := subagentAncestors[cid]; ancestor != "" {
					if sw := swarmStates[ancestor]; sw != nil && sw.KilledWorkerIDs[cid] {
						continue
					}
					runningSubagents[ancestor] = true
				}
			}
			if len(bgBusyByConv) > 0 {
				for id, sw := range swarmStates {
					if sw == nil || sw.LiveWorkerCount == 0 {
						continue
					}
					addedBusy := 0
					for _, wid := range sw.LiveWorkerIDs {
						if bgBusyByConv[wid] && !rawBusy[wid] && rawStatuses[wid] != "CASCADE_RUN_STATUS_RUNNING" {
							addedBusy++
						}
					}
					if addedBusy > 0 {
						sw.BusyWorkerCount += addedBusy
						runningSubagents[id] = true
					}
				}
			}
		}
	}

	return &WatcherCascadeSnapshot{
		Summaries:        summaries,
		RunningSubagents: runningSubagents,
		SwarmStates:      swarmStates,
	}, nil
}

type sessionStepUsage struct {
	input      int64
	output     int64
	cacheRead  int64
	thinking   int64
	model      string
	responseID string
	hasUsage   bool
}

type contextMeterCacheEntry struct {
	accountEpoch uint64
	upstreamKey  string
	item         *ContextMeterItem
	at           time.Time
	nextOffset   int
	steps        []sessionStepUsage
}

var resolveSessionTokenUsage = cockpit.ResolveConversationSessionUsage

func applySessionUsageTotals(item *ContextMeterItem, steps []sessionStepUsage) {
	if item == nil || len(steps) == 0 {
		return
	}
	var count int
	var sumInp, sumOut, sumCache, sumThink int64
	var sumCost float64
	var lastModel string
	seenResp := make(map[string]bool, len(steps))
	for _, s := range steps {
		if m := strings.TrimSpace(s.model); m != "" {
			lastModel = m
		}
		if !s.hasUsage {
			continue
		}
		if s.responseID != "" {
			if seenResp[s.responseID] {
				continue
			}
			seenResp[s.responseID] = true
		}
		count++
		sumInp += s.input
		sumOut += s.output
		sumCache += s.cacheRead
		sumThink += s.thinking
		modelForCost := strings.TrimSpace(s.model)
		if modelForCost == "" {
			modelForCost = lastModel
		}
		if modelForCost == "" {
			modelForCost = strings.TrimSpace(item.ModelName)
		}
		sumCost += cockpit.CalculateCostUSD(modelForCost, s.input, s.cacheRead, s.output)
	}
	if count == 0 {
		return
	}
	item.SessionSteps = count
	item.SessionInputTokens = sumInp
	item.SessionOutputTokens = sumOut
	item.SessionCacheReadTokens = sumCache
	item.SessionThinkingTokens = sumThink
	item.SessionTotalTokens = sumInp + sumOut + sumCache
	item.SessionCostUSD = math.Round(sumCost*10000) / 10000
	if promptTotal := sumInp + sumCache; promptTotal > 0 {
		rate := float64(sumCache) / float64(promptTotal) * 100.0
		rounded := float64(int(rate*10+0.5)) / 10
		item.SessionCacheHitRate = &rounded
	} else {
		item.SessionCacheHitRate = nil
	}
}

func mergeSessionStepUsages(prev []sessionStepUsage, offset int, slice []sessionStepUsage) []sessionStepUsage {
	if offset <= 0 {
		out := make([]sessionStepUsage, len(slice))
		copy(out, slice)
		return out
	}
	totalLen := offset + len(slice)
	out := make([]sessionStepUsage, totalLen)
	if len(prev) > 0 {
		n := len(prev)
		if n > offset {
			n = offset
		}
		copy(out[:n], prev[:n])
	}
	copy(out[offset:], slice)
	return out
}

type contextMeterFlightCall struct {
	done chan struct{}
	item *ContextMeterItem
}

type contextMeterFlightGroup struct {
	mu    sync.Mutex
	calls map[string]*contextMeterFlightCall
}

func (g *contextMeterFlightGroup) do(key string, fn func() *ContextMeterItem) *ContextMeterItem {
	g.mu.Lock()
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		<-c.done
		return c.item
	}
	c := &contextMeterFlightCall{done: make(chan struct{})}
	g.calls[key] = c
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		if g.calls[key] == c {
			delete(g.calls, key)
		}
		g.mu.Unlock()
		close(c.done)
	}()

	c.item = fn()
	return c.item
}

var (
	contextMeterCacheMu sync.Mutex
	contextMeterCache   = make(map[string]contextMeterCacheEntry)
	contextMeterFlights = &contextMeterFlightGroup{calls: make(map[string]*contextMeterFlightCall)}
)

const (
	// Prompt Cache miss streak guard thresholds (suppresses cold-start and tiny-context false positives).
	cacheMissMinPromptTokens int64   = 24000
	cacheMissHitRateCeiling  float64 = 20.0
	cacheMissStreakThreshold int     = 2
)

// FetchContextMeter returns the latest ContextMeterItem for cascadeID using active upstream credentials.
// Reuses the short in-memory cache so background watchers incur minimal RPC overhead.
func (p *Proxy) FetchContextMeter(cascadeID string) *ContextMeterItem {
	port, token := p.ActiveUpstream()
	if port <= 0 || strings.TrimSpace(cascadeID) == "" {
		return nil
	}
	return p.fetchUpstreamGeneratorMetadata(cascadeID, port, token)
}

// extractLastActivityAt finds the most recent valid RFC3339 timestamp across trajectory steps.
func extractLastActivityAt(steps []TrajectoryStep) string {
	for i := len(steps) - 1; i >= 0; i-- {
		m := steps[i].Metadata
		for _, raw := range []string{m.CompletedAt, m.StartedAt, m.CreatedAt} {
			s := strings.TrimSpace(raw)
			if s == "" {
				continue
			}
			if ts, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return ts.UTC().Format(time.RFC3339)
			}
			if ts, err := time.Parse(time.RFC3339, s); err == nil {
				return ts.UTC().Format(time.RFC3339)
			}
		}
	}
	return ""
}

// withLastActivityAt returns a shallow copy of cm annotated with lastActivityAt so cached entries stay race-free.
func withLastActivityAt(cm *ContextMeterItem, lastActivityAt string) *ContextMeterItem {
	if cm == nil || lastActivityAt == "" {
		return cm
	}
	cp := *cm
	cp.LastActivityAt = lastActivityAt
	return &cp
}

// sanitizeContextMeterForClient strips miss_streak warning signals from client-facing payloads
// while the cache-miss guard is in shadow observation or disabled mode, preserving passive
// read-only metrics (token counts, cacheHitRate, stale lastActivityAt) without mutating cached entries.
func sanitizeContextMeterForClient(cm *ContextMeterItem) *ContextMeterItem {
	if cm == nil || config.IsCacheMissAlertLive() {
		return cm
	}
	if cm.CacheMissStreak == 0 && cm.CacheMissTokens == 0 && cm.CacheStatus != "miss_streak" {
		return cm
	}
	cp := *cm
	cp.CacheMissStreak = 0
	cp.CacheMissTokens = 0
	if cp.CacheStatus == "miss_streak" {
		cp.CacheStatus = "healthy"
	}
	return &cp
}

// fetchUpstreamGeneratorMetadata queries GetCascadeTrajectoryGeneratorMetadata from LanguageServer
func (p *Proxy) fetchUpstreamGeneratorMetadata(cascadeID string, port int, token string) *ContextMeterItem {
	if port <= 0 || cascadeID == "" {
		return nil
	}

	accountEpoch := cockpit.CurrentAccountEpoch()
	upstreamKey := p.trajectoryUpstreamKey(port, token)
	finish := func(base *ContextMeterItem) *ContextMeterItem {
		if accountEpoch != cockpit.CurrentAccountEpoch() {
			return nil
		}
		item := p.enrichContextMeterWithUpstream(cascadeID, port, token, base)
		if accountEpoch != cockpit.CurrentAccountEpoch() || upstreamKey != p.trajectoryUpstreamKey(port, token) {
			return nil
		}
		return item
	}
	contextMeterCacheMu.Lock()
	if entry, ok := contextMeterCache[cascadeID]; ok && entry.accountEpoch == accountEpoch && entry.upstreamKey == upstreamKey {
		if time.Since(entry.at) < 1200*time.Millisecond {
			cached := entry.item
			contextMeterCacheMu.Unlock()
			return finish(cached)
		}
	}
	contextMeterCacheMu.Unlock()

	flightKey := upstreamKey + "\x00" + cascadeID
	base := contextMeterFlights.do(flightKey, func() *ContextMeterItem {
		return p.fetchUpstreamGeneratorMetadataUncached(cascadeID, port, token, upstreamKey, accountEpoch)
	})
	return finish(base)
}

func (p *Proxy) fetchUpstreamGeneratorMetadataUncached(cascadeID string, port int, token string, upstreamKey string, accountEpoch uint64) *ContextMeterItem {
	scheme := p.ActiveUpstreamScheme()
	var epochAtStart uint64
	if p != nil {
		epochAtStart = p.upstreamEpoch.Load()
	}
	usageAttr := cockpit.CaptureUsageAttribution()
	current := func() bool {
		return accountEpoch == cockpit.CurrentAccountEpoch() && p.isTrajectoryUpstreamStillCurrent(upstreamKey, scheme, port, token, epochAtStart)
	}
	if usageAttr.AccountEpoch != accountEpoch || !current() {
		return nil
	}

	reqOffset := 0
	var prevItem *ContextMeterItem
	var prevSteps []sessionStepUsage
	contextMeterCacheMu.Lock()
	if entry, ok := contextMeterCache[cascadeID]; ok && entry.accountEpoch == accountEpoch && entry.upstreamKey == upstreamKey {
		if time.Since(entry.at) < 1200*time.Millisecond {
			cached := entry.item
			contextMeterCacheMu.Unlock()
			return cached
		}
		reqOffset = entry.nextOffset
		prevItem = entry.item
		prevSteps = entry.steps
	}
	contextMeterCacheMu.Unlock()

	doQuery := func(offset int) (*ContextMeterItem, generatorMetaSummary, bool) {
		buf := GetSmallBuffer()
		defer PutSmallBuffer(buf)
		buf.WriteString(`{"cascadeId":`)
		buf.WriteString(strconv.Quote(cascadeID))
		buf.WriteString(`,"generatorMetadataOffset":`)
		buf.WriteString(strconv.Itoa(offset))
		buf.WriteString(`,"includeMessages":false}`)

		url := p.upstreamLSURL(port, "GetCascadeTrajectoryGeneratorMetadata")
		req, err := http.NewRequest(http.MethodPost, url, buf)
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}

		client := p.shortClient
		if offset == 0 && p.mediumClient != nil {
			client = p.mediumClient
		}
		if client == nil {
			client = p.mediumClient
		}
		if client == nil {
			return nil, generatorMetaSummary{}, false
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return nil, generatorMetaSummary{}, false
		}
		item, sum := parseGeneratorMetadataDetailedWithOffset(resp.Body, offset)
		return item, sum, true
	}

	item, sum, ok := doQuery(reqOffset)
	if !ok {
		return prevItem
	}
	// If trajectory reverted or tail slice had no chat model metrics, fall back to full offset=0 once.
	if reqOffset > 0 && (item == nil || (!sum.hasMetrics && prevItem != nil)) {
		reqOffset = 0
		item, sum, ok = doQuery(0)
		if !ok {
			return prevItem
		}
	}
	if item == nil {
		return nil
	}
	if !current() {
		return nil
	}

	if !sum.explicitMax && sum.model != "" {
		if liveMax := liveModels.maxTokensFor(sum.model); liveMax > 0 {
			item.MaxTokens = liveMax
			pct := 0.0
			if item.UsedTokens > 0 {
				pct = float64(item.UsedTokens) / float64(liveMax) * 100.0
				if pct > 100.0 {
					pct = 100.0
				}
			}
			item.Percentage = float64(int(pct*10+0.5)) / 10
		}
	}

	mergedSteps := mergeSessionStepUsages(prevSteps, reqOffset, sum.stepUsages)
	applySessionUsageTotals(item, mergedSteps)

	if !current() {
		return nil
	}

	// Feed live per-step speed and pool token samples into cockpit stats only after verifying
	// both upstream identity/epoch and the request-initiation account attribution snapshot.
	if item.ModelName != "" {
		lastRespID := ""
		for i := len(mergedSteps) - 1; i >= 0; i-- {
			if mergedSteps[i].hasUsage && mergedSteps[i].responseID != "" {
				lastRespID = mergedSteps[i].responseID
				break
			}
		}
		if item.TokensPerSecond > 0 {
			cockpit.RecordModelSpeedSample(item.ModelName, item.TokensPerSecond, item.TimeToFirstToken, lastRespID, time.Now())
		}
		if item.InputTokens+item.CacheReadTokens+item.OutputTokens > 0 && lastRespID != "" {
			cockpit.RecordPoolUsageEventWithAttribution(usageAttr, time.Now(), item.ModelName, item.InputTokens, item.CacheReadTokens, item.OutputTokens, lastRespID)
		}
	}

	totalCount := reqOffset + sum.count
	nextOffset := 0
	if totalCount > 5 {
		nextOffset = totalCount - 5
	}

	contextMeterCacheMu.Lock()
	if current() {
		if len(contextMeterCache) > 200 {
			contextMeterCache = make(map[string]contextMeterCacheEntry)
		}
		contextMeterCache[cascadeID] = contextMeterCacheEntry{
			upstreamKey:  upstreamKey,
			accountEpoch: accountEpoch,
			item:         item,
			at:           time.Now(),
			nextOffset:   nextOffset,
			steps:        mergedSteps,
		}
	} else {
		contextMeterCacheMu.Unlock()
		return nil
	}
	contextMeterCacheMu.Unlock()

	return item
}

func (p *Proxy) enrichContextMeter(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	port, token := p.ActiveUpstream()
	return p.enrichContextMeterWithUpstream(cascadeID, port, token, base)
}

func (p *Proxy) enrichContextMeterWithUpstream(cascadeID string, port int, token string, base *ContextMeterItem) *ContextMeterItem {
	mainItem := overlaySessionTokenUsage(cascadeID, p.overlayLiveContextUsage(cascadeID, base))
	return p.overlaySubagentSessionUsage(cascadeID, port, token, mainItem)
}

func overlaySessionTokenUsage(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	if base == nil || base.SessionSteps > 0 || cascadeID == "" || resolveSessionTokenUsage == nil {
		return base
	}
	usage := resolveSessionTokenUsage(cascadeID)
	if usage == nil || usage.Steps <= 0 {
		return base
	}
	cp := *base
	cp.SessionSteps = usage.Steps
	cp.SessionInputTokens = usage.InputTokens
	cp.SessionOutputTokens = usage.OutputTokens
	cp.SessionCacheReadTokens = usage.CacheReadTokens
	cp.SessionThinkingTokens = usage.ThinkingTokens
	cp.SessionTotalTokens = usage.InputTokens + usage.OutputTokens + usage.CacheReadTokens
	cp.SessionCostUSD = usage.EstimatedCostUSD
	if usage.CacheHitRate != nil {
		rate := *usage.CacheHitRate
		cp.SessionCacheHitRate = &rate
	}
	return &cp
}

func (p *Proxy) overlayLiveContextUsage(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	used, maxTok, ok := p.agentStateHub.LiveContextUsage(cascadeID, 30*time.Second)
	if !ok {
		return base
	}
	var out ContextMeterItem
	if base != nil {
		out = *base
	}
	if used > 0 {
		out.UsedTokens = used
	}
	if maxTok > 0 {
		out.MaxTokens = maxTok
	}
	if out.MaxTokens > 0 && out.UsedTokens > 0 {
		pct := float64(out.UsedTokens) / float64(out.MaxTokens) * 100.0
		if pct > 100.0 {
			pct = 100.0
		}
		out.Percentage = float64(int(pct*10+0.5)) / 10
		out.IsOverflow = out.UsedTokens >= out.MaxTokens
	}
	return &out
}

// flexInt64 decodes ProtoJSON int64 fields encoded as either JSON numbers or quoted strings.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*f = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		s = strings.TrimSpace(unquoted)
		if s == "" {
			*f = 0
			return nil
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt64(v)
	return nil
}

type generatorMetaSummary struct {
	count       int
	model       string
	explicitMax bool
	hasMetrics  bool
	stepUsages  []sessionStepUsage
}

func parseGeneratorMetadata(r io.Reader) *ContextMeterItem {
	item, _ := parseGeneratorMetadataDetailedWithOffset(r, 0)
	return item
}

func parseGeneratorMetadataDetailed(r io.Reader) (*ContextMeterItem, generatorMetaSummary) {
	return parseGeneratorMetadataDetailedWithOffset(r, 0)
}

func parseGeneratorMetadataDetailedWithOffset(r io.Reader, offset int) (*ContextMeterItem, generatorMetaSummary) {
	var metaResp struct {
		GeneratorMetadata []struct {
			ChatModel struct {
				Model             string `json:"model"`
				ModelDisplayName  string `json:"modelDisplayName"`
				TimeToFirstToken  string `json:"timeToFirstToken"`
				StreamingDuration string `json:"streamingDuration"`
				ChatStartMetadata *struct {
					ContextWindowMetadata *struct {
						MaxContextTokens    flexInt64 `json:"maxContextTokens"`
						EstimatedTokensUsed flexInt64 `json:"estimatedTokensUsed"`
					} `json:"contextWindowMetadata"`
				} `json:"chatStartMetadata"`
				Usage *struct {
					InputTokens              flexInt64 `json:"inputTokens"`
					OutputTokens             flexInt64 `json:"outputTokens"`
					CacheCreationTokens      flexInt64 `json:"cacheCreationTokens"`
					CacheCreationInputTokens flexInt64 `json:"cacheCreationInputTokens"`
					CacheReadTokens          flexInt64 `json:"cacheReadTokens"`
					ThinkingOutputTokens     flexInt64 `json:"thinkingOutputTokens"`
					ResponseID               string    `json:"responseId"`
				} `json:"usage"`
				RetryInfos []struct {
					Error string `json:"error"`
				} `json:"retryInfos"`
			} `json:"chatModel"`
		} `json:"generatorMetadata"`
	}

	if err := json.NewDecoder(r).Decode(&metaResp); err != nil || len(metaResp.GeneratorMetadata) == 0 {
		return nil, generatorMetaSummary{}
	}

	type usageStepSample struct {
		uncachedInput int64
		cacheRead     int64
		promptInput   int64
		hitRate       float64
	}
	usageSamples := make([]usageStepSample, 0, len(metaResp.GeneratorMetadata))
	stepUsages := make([]sessionStepUsage, len(metaResp.GeneratorMetadata))
	for i, entry := range metaResp.GeneratorMetadata {
		u := entry.ChatModel.Usage
		if u == nil {
			continue
		}
		stepInp := int64(u.InputTokens)
		stepCacheCreate := int64(u.CacheCreationTokens)
		if stepCacheCreate == 0 {
			stepCacheCreate = int64(u.CacheCreationInputTokens)
		}
		if stepCacheCreate > 0 {
			stepInp += stepCacheCreate
		}
		stepCacheRead := int64(u.CacheReadTokens)
		stepOut := int64(u.OutputTokens)
		stepThink := int64(u.ThinkingOutputTokens)
		stepModel := strings.TrimSpace(entry.ChatModel.ModelDisplayName)
		if stepModel == "" {
			stepModel = strings.TrimSpace(entry.ChatModel.Model)
		}
		if stepInp > 0 || stepOut > 0 || stepCacheRead > 0 || stepThink > 0 {
			stepUsages[i] = sessionStepUsage{
				input:      stepInp,
				output:     stepOut,
				cacheRead:  stepCacheRead,
				thinking:   stepThink,
				model:      stepModel,
				responseID: strings.TrimSpace(u.ResponseID),
				hasUsage:   true,
			}
		}
		promptInp := stepInp + stepCacheRead
		if promptInp <= 0 {
			continue
		}
		hitRate := float64(stepCacheRead) / float64(promptInp) * 100.0
		usageSamples = append(usageSamples, usageStepSample{
			uncachedInput: stepInp,
			cacheRead:     stepCacheRead,
			promptInput:   promptInp,
			hitRate:       hitRate,
		})
	}

	selected := metaResp.GeneratorMetadata[len(metaResp.GeneratorMetadata)-1]
	hasMetrics := false
	for i := len(metaResp.GeneratorMetadata) - 1; i >= 0; i-- {
		cm := metaResp.GeneratorMetadata[i].ChatModel
		if cm.Usage != nil || cm.ChatStartMetadata != nil || cm.Model != "" {
			selected = metaResp.GeneratorMetadata[i]
			hasMetrics = cm.Usage != nil || cm.ChatStartMetadata != nil
			break
		}
	}
	cm := selected.ChatModel

	var maxTokens, usedTokens int64
	if cm.ChatStartMetadata != nil && cm.ChatStartMetadata.ContextWindowMetadata != nil {
		maxTokens = int64(cm.ChatStartMetadata.ContextWindowMetadata.MaxContextTokens)
		usedTokens = int64(cm.ChatStartMetadata.ContextWindowMetadata.EstimatedTokensUsed)
	}
	explicitMax := maxTokens > 0

	var inp, outp, capTokens, thinking int64
	if cm.Usage != nil {
		inp = int64(cm.Usage.InputTokens)
		cacheCreate := int64(cm.Usage.CacheCreationTokens)
		if cacheCreate == 0 {
			cacheCreate = int64(cm.Usage.CacheCreationInputTokens)
		}
		if cacheCreate > 0 {
			inp += cacheCreate
		}
		outp = int64(cm.Usage.OutputTokens)
		capTokens = int64(cm.Usage.CacheReadTokens)
		thinking = int64(cm.Usage.ThinkingOutputTokens)
		if usedTokens == 0 {
			usedTokens = inp + capTokens + outp
		}
	}

	var cacheHitRate *float64
	cacheMissStreak := 0
	var cacheMissTokens int64
	cacheStatus := ""

	if len(usageSamples) > 0 {
		latest := usageSamples[len(usageSamples)-1]
		rounded := float64(int(latest.hitRate*10+0.5)) / 10
		cacheHitRate = &rounded

		for i := len(usageSamples) - 1; i >= 0; i-- {
			// Skip the very first prompt in a brand-new session (normal cold cache write).
			if offset == 0 && i == 0 {
				break
			}
			s := usageSamples[i]
			if s.promptInput >= cacheMissMinPromptTokens && s.hitRate < cacheMissHitRateCeiling {
				cacheMissStreak++
				cacheMissTokens += s.uncachedInput
			} else {
				break
			}
		}

		switch {
		case cacheMissStreak >= cacheMissStreakThreshold:
			cacheStatus = "miss_streak"
		case offset == 0 && len(usageSamples) == 1 && latest.cacheRead == 0:
			cacheStatus = "cold"
		default:
			cacheStatus = "healthy"
		}
	}

	if maxTokens <= 0 {
		maxTokens = 200000
	}

	percentage := 0.0
	if maxTokens > 0 && usedTokens > 0 {
		percentage = float64(usedTokens) / float64(maxTokens) * 100.0
		if percentage > 100.0 {
			percentage = 100.0
		}
	}

	ttftSec := parseDurationToSec(cm.TimeToFirstToken)
	streamSec := parseDurationToSec(cm.StreamingDuration)
	var tps float64
	if outp > 0 && streamSec > 0.05 {
		tps = float64(outp) / streamSec
	}

	lastErr := ""
	if len(cm.RetryInfos) > 0 {
		lastErr = cm.RetryInfos[len(cm.RetryInfos)-1].Error
	}
	errKind := ClassifyErrorKind(lastErr)

	modelName := strings.TrimSpace(cm.ModelDisplayName)
	if modelName == "" {
		modelName = strings.TrimSpace(cm.Model)
	}

	item := &ContextMeterItem{
		UsedTokens:        usedTokens,
		MaxTokens:         maxTokens,
		Percentage:        float64(int(percentage*10+0.5)) / 10,
		InputTokens:       inp,
		OutputTokens:      outp,
		CacheReadTokens:   capTokens,
		ThinkingTokens:    thinking,
		TimeToFirstToken:  ttftSec,
		StreamingDuration: streamSec,
		TokensPerSecond:   float64(int(tps*10+0.5)) / 10,
		IsOverflow:        errKind == "context_overflow",
		ErrorKind:         errKind,
		CacheHitRate:      cacheHitRate,
		CacheMissStreak:   cacheMissStreak,
		CacheMissTokens:   cacheMissTokens,
		CacheStatus:       cacheStatus,
		ModelName:         modelName,
	}
	if offset == 0 {
		applySessionUsageTotals(item, stepUsages)
	}

	return item, generatorMetaSummary{
		count:       len(metaResp.GeneratorMetadata),
		model:       cm.Model,
		explicitMax: explicitMax,
		hasMetrics:  hasMetrics,
		stepUsages:  stepUsages,
	}
}

func parseDurationToSec(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	s = strings.TrimSuffix(s, "s")
	if val, err := strconv.ParseFloat(s, 64); err == nil {
		return val
	}
	return 0
}
