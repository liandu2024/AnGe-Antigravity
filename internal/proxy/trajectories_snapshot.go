package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// allTrajectoriesTTL bounds how stale a shared GetAllCascadeTrajectories snapshot may be.
// The Watcher (1.5-3.5s), every client list poll (4-10s per device) and several one-off
// lookups all need the same list; sharing one upstream call per TTL window keeps the
// language_server (and our JSON decoding) from being hit once per consumer.
const allTrajectoriesTTL = time.Second

// allTrajectoriesGATReconcileInterval bounds how long continuous JetboxSubscribeToSummaries deltas
// may extend the shared snapshot TTL before forcing a GetAllCascadeTrajectories reconciliation.
var allTrajectoriesGATReconcileInterval = 3 * time.Second

// maxAllTrajectoriesBody caps the upstream list response we are willing to buffer.
var maxAllTrajectoriesBody int64 = 128 * 1024 * 1024

// allTrajectoriesParsed holds pre-decoded lightweight indices over a GetAllCascadeTrajectories
// response so stream change detection, subagent live lookups, and events list hashing never
// repeatedly json.Unmarshal megabytes of raw list JSON on hot paths.
type allTrajectoriesParsed struct {
	sortedIDs []string
	sigByID   map[string]uint64
	liveByID  map[string]subagentLive
}

func parseSingleSummaryEntry(entry json.RawMessage) (uint64, subagentLive, bool) {
	h := fnv.New64a()
	_, _ = h.Write(entry)
	sig := h.Sum64()

	var s struct {
		Status             string            `json:"status"`
		StepCount          int               `json:"stepCount"`
		WaitingSteps       []json.RawMessage `json:"waitingSteps"`
		Summary            string            `json:"summary"`
		TrajectoryMetadata struct {
			ParentConversationID string `json:"parentConversationId"`
		} `json:"trajectoryMetadata"`
	}
	if json.Unmarshal(entry, &s) == nil {
		return sig, subagentLive{
			Status:       s.Status,
			StepCount:    s.StepCount,
			WaitingSteps: len(s.WaitingSteps),
			Title:        s.Summary,
			Parent:       strings.TrimSpace(s.TrajectoryMetadata.ParentConversationID),
		}, true
	}
	return sig, subagentLive{}, false
}

func parseAllTrajectoriesWithEntries(raw []byte) (map[string]json.RawMessage, *allTrajectoriesParsed) {
	var env struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil
	}
	entries := env.TrajectorySummaries
	if entries == nil {
		entries = make(map[string]json.RawMessage)
	}
	return entries, buildTrajectoriesIndexFromMap(entries)
}

func parseAllTrajectoriesIndex(raw []byte) *allTrajectoriesParsed {
	_, parsed := parseAllTrajectoriesWithEntries(raw)
	return parsed
}

// cloneWithDelta produces a new immutable *allTrajectoriesParsed by applying O(|delta|) pre-parsed
// updates and removals without re-hashing or re-unmarshaling unchanged entries.
func (idx *allTrajectoriesParsed) cloneWithDelta(
	deltaSigs map[string]uint64,
	deltaLive map[string]subagentLive,
	hasLive map[string]bool,
	removed []string,
) *allTrajectoriesParsed {
	if idx == nil {
		return &allTrajectoriesParsed{
			sortedIDs: []string{},
			sigByID:   make(map[string]uint64),
			liveByID:  make(map[string]subagentLive),
		}
	}
	newCap := len(idx.sigByID) + len(deltaSigs)
	sigByID := make(map[string]uint64, newCap)
	for k, v := range idx.sigByID {
		sigByID[k] = v
	}
	liveByID := make(map[string]subagentLive, len(idx.liveByID)+len(deltaLive))
	for k, v := range idx.liveByID {
		liveByID[k] = v
	}

	idsChanged := false
	for _, id := range removed {
		if _, existed := sigByID[id]; existed {
			delete(sigByID, id)
			delete(liveByID, id)
			idsChanged = true
		}
	}
	for id, sig := range deltaSigs {
		if _, existed := sigByID[id]; !existed {
			idsChanged = true
		}
		sigByID[id] = sig
		if hasLive[id] {
			liveByID[id] = deltaLive[id]
		} else {
			delete(liveByID, id)
		}
	}

	var sortedIDs []string
	if !idsChanged {
		sortedIDs = idx.sortedIDs
	} else {
		sortedIDs = make([]string, 0, len(sigByID))
		for id := range sigByID {
			sortedIDs = append(sortedIDs, id)
		}
		sort.Strings(sortedIDs)
	}
	return &allTrajectoriesParsed{
		sortedIDs: sortedIDs,
		sigByID:   sigByID,
		liveByID:  liveByID,
	}
}

func marshalTrajectorySummariesMap(entries map[string]json.RawMessage, sortedIDs []string) []byte {
	total := 32
	for id, raw := range entries {
		total += len(id) + len(raw) + 6
	}
	var buf bytes.Buffer
	buf.Grow(total)
	buf.WriteString(`{"trajectorySummaries":{`)
	first := true
	if len(sortedIDs) > 0 {
		for _, id := range sortedIDs {
			raw, ok := entries[id]
			if !ok || len(raw) == 0 {
				continue
			}
			if !first {
				buf.WriteByte(',')
			}
			first = false
			buf.WriteString(strconv.Quote(id))
			buf.WriteByte(':')
			buf.Write(raw)
		}
	} else {
		for id, raw := range entries {
			if len(raw) == 0 {
				continue
			}
			if !first {
				buf.WriteByte(',')
			}
			first = false
			buf.WriteString(strconv.Quote(id))
			buf.WriteByte(':')
			buf.Write(raw)
		}
	}
	buf.WriteString(`}}`)
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out
}

func (idx *allTrajectoriesParsed) computeListSignature() (uint64, bool) {
	if idx == nil {
		return 0, false
	}
	var buf [8]byte
	h := fnv.New64a()
	for _, id := range idx.sortedIDs {
		if IsDeletedCascade(id) {
			continue
		}
		_, _ = h.Write([]byte(id))
		_, _ = h.Write([]byte{0})
		sig := idx.sigByID[id]
		buf[0] = byte(sig >> 56)
		buf[1] = byte(sig >> 48)
		buf[2] = byte(sig >> 40)
		buf[3] = byte(sig >> 32)
		buf[4] = byte(sig >> 24)
		buf[5] = byte(sig >> 16)
		buf[6] = byte(sig >> 8)
		buf[7] = byte(sig)
		_, _ = h.Write(buf[:])
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64(), true
}

type allTrajectoriesFlight struct {
	done   chan struct{}
	port   int
	scheme string
	token  string
	gen    uint64
	body   []byte
	parsed *allTrajectoriesParsed
	err    error
}

// allTrajectoriesSnapshot caches the raw (already gunzipped) GetAllCascadeTrajectories
// response body for the active upstream, with single-flight de-duplication.
// The zero value is ready to use. Cached bytes are shared and must be treated as read-only.
type allTrajectoriesSnapshot struct {
	mu                     sync.Mutex
	port                   int
	scheme                 string
	token                  string
	fetchedAt              time.Time
	gatSyncedAt            time.Time
	hasReactiveOnlyUpdates bool
	entries                map[string]json.RawMessage
	body                   []byte // lazily encoded when nil and entries != nil
	parsed                 *allTrajectoriesParsed
	flight                 *allTrajectoriesFlight
	gen                    uint64 // bumped by invalidate so an in-flight result fetched before a mutation is not cached
}

// fetchAllTrajectoriesRaw returns the raw `{}`-request GetAllCascadeTrajectories body,
// served from a shared snapshot no older than allTrajectoriesTTL.
func (p *Proxy) fetchAllTrajectoriesRaw(ctx context.Context, port int, token string) ([]byte, error) {
	return p.fetchAllTrajectoriesRawMaxAge(ctx, port, token, allTrajectoriesTTL)
}

func (p *Proxy) fetchAllTrajectoriesIndex(ctx context.Context, port int, token string) (*allTrajectoriesParsed, error) {
	_, idx, err := p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, allTrajectoriesTTL, false)
	return idx, err
}

// fetchAllTrajectoriesRawMaxAge is fetchAllTrajectoriesRaw with a caller-chosen freshness bound.
// maxAge <= 0 forces a refresh (joining one already in flight) and re-populates the shared snapshot,
// so a periodic poller such as the Watcher keeps it warm for everyone else.
func (p *Proxy) fetchAllTrajectoriesRawMaxAge(ctx context.Context, port int, token string, maxAge time.Duration) ([]byte, error) {
	body, _, err := p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, maxAge, true)
	return body, err
}

func (p *Proxy) fetchAllTrajectoriesMaxAge(ctx context.Context, port int, token string, maxAge time.Duration) ([]byte, *allTrajectoriesParsed, error) {
	return p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, maxAge, true)
}

func (p *Proxy) fetchAllTrajectoriesMaxAgeOpts(ctx context.Context, port int, token string, maxAge time.Duration, needBody bool) ([]byte, *allTrajectoriesParsed, error) {
	if port == 0 {
		return nil, nil, fmt.Errorf("antigravity upstream not connected")
	}
	scheme := p.ActiveUpstreamScheme()
	s := &p.allTrajectories

	s.mu.Lock()
	freshByTTL := time.Since(s.fetchedAt) < maxAge
	freshByGAT := !s.hasReactiveOnlyUpdates ||
		p.mediumClient == nil ||
		allTrajectoriesGATReconcileInterval <= 0 ||
		(!s.gatSyncedAt.IsZero() && time.Since(s.gatSyncedAt) < allTrajectoriesGATReconcileInterval)
	if (s.body != nil || s.entries != nil) && s.port == port && s.token == token && (s.scheme == "" || s.scheme == scheme) && freshByTTL && freshByGAT {
		if needBody && s.body == nil && s.entries != nil {
			// Copy map header under lock and marshal outside s.mu so large 500+ session
			// serialization never stalls concurrent readers or reactive summary updates.
			entriesCopy := make(map[string]json.RawMessage, len(s.entries))
			for k, v := range s.entries {
				entriesCopy[k] = v
			}
			var sorted []string
			if s.parsed != nil {
				sorted = s.parsed.sortedIDs
			}
			genAtRead := s.gen
			idx := s.parsed
			s.mu.Unlock()
			marshaled := marshalTrajectorySummariesMap(entriesCopy, sorted)
			s.mu.Lock()
			if s.gen == genAtRead && s.body == nil && s.entries != nil {
				s.body = marshaled
			}
			s.mu.Unlock()
			return marshaled, idx, nil
		}
		b, idx := s.body, s.parsed
		s.mu.Unlock()
		return b, idx, nil
	}
	f := s.flight
	if f == nil || f.port != port || f.scheme != scheme || f.token != token || f.gen != s.gen {
		gen := s.gen
		f = &allTrajectoriesFlight{
			done:   make(chan struct{}),
			port:   port,
			scheme: scheme,
			token:  token,
			gen:    gen,
		}
		s.flight = f
		go func() {
			// Detached from any single caller's context so one cancelled waiter cannot fail the others;
			// mediumClient still enforces its own timeout.
			entries, body, disconnectedFresh, reconciledLiveFresh, err := p.fetchAllTrajectoriesComplete(context.Background(), port, scheme, token)
			var parsed *allTrajectoriesParsed
			if err == nil {
				if entries != nil {
					parsed = buildTrajectoriesIndexFromMap(entries)
					if body == nil {
						body = marshalTrajectorySummariesMap(entries, parsed.sortedIDs)
					}
				} else {
					entries, parsed = parseAllTrajectoriesWithEntries(body)
				}
			}
			s.mu.Lock()
			if err == nil {
				canCommit := s.gen == gen && (s.port == 0 || (s.port == port && s.token == token && (s.scheme == "" || s.scheme == scheme)))
				if canCommit {
					now := time.Now()
					s.port, s.scheme, s.token, s.entries, s.body, s.parsed, s.fetchedAt, s.gatSyncedAt, s.hasReactiveOnlyUpdates = port, scheme, token, entries, body, parsed, now, now, false
					// Commit summary-hub reconciliations strictly under the same snapshot generation lock
					// (lock order: allTrajectories.mu -> summariesHub.mu) so invalidated flights never pollute summariesHub.
					if len(disconnectedFresh) > 0 {
						p.summariesHub.SyncEntriesWhileDisconnectedForUpstream(port, scheme, token, disconnectedFresh)
					}
					if len(reconciledLiveFresh) > 0 {
						p.summariesHub.ReconcileFreshEntriesForUpstream(port, scheme, token, reconciledLiveFresh)
					}
				} else if (s.body != nil || s.entries != nil) && s.port == port && s.token == token && (s.scheme == "" || s.scheme == scheme) {
					if s.body == nil && s.entries != nil {
						entriesCopy := make(map[string]json.RawMessage, len(s.entries))
						for k, v := range s.entries {
							entriesCopy[k] = v
						}
						var sorted []string
						if s.parsed != nil {
							sorted = s.parsed.sortedIDs
						}
						curGen := s.gen
						parsed = s.parsed
						s.mu.Unlock()
						marshaled := marshalTrajectorySummariesMap(entriesCopy, sorted)
						s.mu.Lock()
						if s.gen == curGen && s.body == nil && s.entries != nil {
							s.body = marshaled
						}
						body = marshaled
					} else {
						body, parsed = s.body, s.parsed
					}
				}
			}
			f.body, f.parsed, f.err = body, parsed, err
			if s.flight == f {
				s.flight = nil
			}
			s.mu.Unlock()
			close(f.done)
		}()
	}
	s.mu.Unlock()

	select {
	case <-f.done:
		return f.body, f.parsed, f.err
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
}

// invalidateAllTrajectories drops the cached snapshot and detaches any pre-mutation in-flight fetch.
func (p *Proxy) invalidateAllTrajectories() {
	s := &p.allTrajectories
	s.mu.Lock()
	s.entries = nil
	s.body = nil
	s.parsed = nil
	s.flight = nil
	s.gatSyncedAt = time.Time{}
	s.hasReactiveOnlyUpdates = false
	s.gen++
	s.mu.Unlock()
	p.invalidateEnrichedListCache()
	p.events.requestCheck()
}

type summaryFreshnessMeta struct {
	status    string
	stepCount int
	modTime   time.Time
}

func parseSummaryFreshnessMeta(raw json.RawMessage) (summaryFreshnessMeta, bool) {
	if len(raw) == 0 {
		return summaryFreshnessMeta{}, false
	}
	var s struct {
		Status           string `json:"status"`
		StepCount        int    `json:"stepCount"`
		LastModifiedTime string `json:"lastModifiedTime"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return summaryFreshnessMeta{}, false
	}
	var mod time.Time
	if trimmed := strings.TrimSpace(s.LastModifiedTime); trimmed != "" {
		if parsed, err := parseTime(trimmed); err == nil {
			mod = parsed.UTC()
		}
	}
	return summaryFreshnessMeta{
		status:    strings.TrimSpace(s.Status),
		stepCount: s.StepCount,
		modTime:   mod,
	}, true
}

// shouldGATOverrideLiveHubSummary reports whether a live GetAllCascadeTrajectories entry is
// demonstrably fresher than the cached JetboxSubscribeToSummaries entry (e.g., Jetbox lagged
// behind in stepCount/lastModifiedTime or dropped the final RUNNING -> IDLE transition).
// Equal-progress IDLE entries keep Jetbox's richer notFullyIdle/backgroundTaskCount fields, and
// equal-progress RUNNING GAT entries never regress a freshly IDLE Jetbox entry.
func shouldGATOverrideLiveHubSummary(hubRaw, gatRaw json.RawMessage) bool {
	hub, okHub := parseSummaryFreshnessMeta(hubRaw)
	gat, okGat := parseSummaryFreshnessMeta(gatRaw)
	if !okGat {
		return false
	}
	if !okHub {
		return true
	}
	// Never regress to a strictly older GAT snapshot.
	if gat.stepCount > 0 && hub.stepCount > 0 && gat.stepCount < hub.stepCount {
		return false
	}
	if !gat.modTime.IsZero() && !hub.modTime.IsZero() && gat.modTime.Before(hub.modTime) {
		return false
	}
	// Strictly newer progress in GAT wins immediately.
	if gat.stepCount > hub.stepCount {
		return true
	}
	if !gat.modTime.IsZero() && (hub.modTime.IsZero() || gat.modTime.After(hub.modTime)) {
		return true
	}
	// Equal progress: reconcile a stale active Jetbox entry whose GAT copy already reached IDLE/terminal.
	hubActive := isRunningCascadeStatus(hub.status) || isWaitingCascadeStatus(hub.status)
	gatTerminal := gat.status != "" && !isRunningCascadeStatus(gat.status) && !isWaitingCascadeStatus(gat.status)
	return hubActive && gatTerminal
}

// fetchAllTrajectoriesComplete assembles the complete conversation summary map by combining:
//  1. JetboxSubscribeToSummaries (the authoritative full index streamed by Antigravity 2.32+,
//     including all unloaded historical sessions and rich live fields such as backgroundTaskCount / notFullyIdle),
//  2. GetAllCascadeTrajectories (RAM-loaded trajectories, supplying /btw side-question branches,
//     immediate read-after-write state for recently mutated cascades, and fresher state whenever
//     JetboxSubscribeToSummaries lags or drops a RUNNING -> IDLE transition).
//
// For older Antigravity builds where JetboxSubscribeToSummaries is explicitly unsupported, missing
// unloaded sessions are backfilled from local conversation_summaries.db.
func (p *Proxy) fetchAllTrajectoriesComplete(ctx context.Context, port int, scheme, token string) (map[string]json.RawMessage, []byte, map[string]json.RawMessage, map[string]json.RawMessage, error) {
	if activePort, activeTok := p.ActiveUpstream(); activePort == port && activeTok == token && port > 0 && p.streamingHTTPClient() != nil {
		p.summariesHub.EnsureStarted(p, port)
		p.summariesHub.WaitReady(ctx, port, 450*time.Millisecond)
	}

	hubEntries, isHubLive := p.summariesHub.SnapshotEntriesForUpstream(port, scheme, token)
	gatBody, gatErr := p.fetchAllTrajectoriesUpstream(ctx, port, token)

	if len(hubEntries) > 0 {
		if !isHubLive && gatErr != nil {
			return nil, nil, nil, nil, gatErr
		}
		var disconnectedFresh map[string]json.RawMessage
		var reconciledLiveFresh map[string]json.RawMessage
		if gatErr == nil && len(gatBody) > 0 {
			var env struct {
				TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
			}
			if json.Unmarshal(gatBody, &env) == nil && len(env.TrajectorySummaries) > 0 {
				if !isHubLive {
					// Summary stream is disconnected (in reconnect backoff): merge locally first;
					// caller commits disconnectedFresh to summariesHub ONLY if flight generation is still valid.
					for id, raw := range env.TrajectorySummaries {
						if IsDeletedCascade(id) {
							delete(hubEntries, id)
							continue
						}
						hubEntries[id] = raw
					}
					disconnectedFresh = env.TrajectorySummaries
					p.backfillLocalSummariesIfOverlapping(ctx, env.TrajectorySummaries, hubEntries)
				} else {
					for id, raw := range env.TrajectorySummaries {
						if IsDeletedCascade(id) {
							delete(hubEntries, id)
							continue
						}
						hubRaw, exists := hubEntries[id]
						if !exists || isCascadeRecentlyMutated(id) {
							hubEntries[id] = raw
							continue
						}
						if shouldGATOverrideLiveHubSummary(hubRaw, raw) {
							hubEntries[id] = raw
							if reconciledLiveFresh == nil {
								reconciledLiveFresh = make(map[string]json.RawMessage)
							}
							reconciledLiveFresh[id] = raw
						}
					}
				}
			}
		}
		return hubEntries, nil, disconnectedFresh, reconciledLiveFresh, nil
	}

	if gatErr != nil {
		return nil, nil, nil, nil, gatErr
	}

	// Fallback when JetboxSubscribeToSummaries is unsupported or currently disconnected without warm hub entries:
	// merge unloaded historical summaries from local conversation_summaries.db underneath RAM entries,
	// ONLY when localSummaries shares at least one conversation ID with upstream (confirming upstream
	// is backed by the same local data dir rather than an isolated mock/remote instance).
	if p.summariesHub.IsUnsupportedForPort(port) || !isHubLive {
		var env struct {
			TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		}
		if json.Unmarshal(gatBody, &env) == nil && len(env.TrajectorySummaries) > 0 {
			merged := make(map[string]json.RawMessage, len(env.TrajectorySummaries))
			for id, raw := range env.TrajectorySummaries {
				merged[id] = raw
			}
			if p.backfillLocalSummariesIfOverlapping(ctx, env.TrajectorySummaries, merged) {
				return merged, nil, nil, nil, nil
			}
		}
	}

	return nil, gatBody, nil, nil, nil
}

func (p *Proxy) backfillLocalSummariesIfOverlapping(ctx context.Context, upstreamEntries, dst map[string]json.RawMessage) bool {
	if len(upstreamEntries) == 0 || dst == nil {
		return false
	}
	localSummaries, err := FetchLocalConversationSummaries(ctx)
	if err != nil || len(localSummaries) == 0 {
		return false
	}
	hasOverlap := false
	for id := range upstreamEntries {
		if _, ok := localSummaries[id]; ok {
			hasOverlap = true
			break
		}
	}
	if !hasOverlap {
		return false
	}
	added := false
	for id, item := range localSummaries {
		if _, exists := dst[id]; exists || IsDeletedCascade(id) {
			continue
		}
		if b, merr := json.Marshal(item); merr == nil {
			dst[id] = b
			added = true
		}
	}
	return added
}

func (p *Proxy) fetchAllTrajectoriesUpstream(ctx context.Context, port int, token string) ([]byte, error) {
	if p == nil || p.mediumClient == nil {
		return nil, fmt.Errorf("upstream http client not initialized")
	}
	url := p.upstreamLSURL(port, "GetAllCascadeTrajectories")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gz)
		reader = gz
	}

	buf := GetHugeBuffer()
	defer PutHugeBuffer(buf)
	limit := maxAllTrajectoriesBody
	if limit <= 0 {
		limit = 128 * 1024 * 1024
	}
	if _, err := buf.ReadFrom(io.LimitReader(reader, limit+1)); err != nil {
		return nil, err
	}
	if int64(buf.Len()) > limit {
		return nil, fmt.Errorf("upstream GetAllCascadeTrajectories response exceeds %s safety limit", formatByteLimit(limit))
	}
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}

// computeGatewaySummary aggregates lightweight (running, action, unread, total_active) counters
// from the shared GetAllCascadeTrajectories snapshot and in-memory trajectory cache.
// When allowFetch is false, it only inspects an already-warm snapshot (0ms cost, no upstream call).
func (p *Proxy) computeGatewaySummary(ctx context.Context, allowFetch bool) *GatewaySummary {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil
	}

	var raw []byte
	if allowFetch {
		subCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		b, err := p.fetchAllTrajectoriesRawMaxAge(subCtx, port, token, 5*time.Second)
		if err != nil || len(b) == 0 {
			return nil
		}
		raw = b
	} else {
		s := &p.allTrajectories
		s.mu.Lock()
		if (s.body != nil || s.entries != nil) && s.port == port && s.token == token && time.Since(s.fetchedAt) < 10*time.Second {
			if s.body == nil && s.entries != nil {
				var sorted []string
				if s.parsed != nil {
					sorted = s.parsed.sortedIDs
				}
				s.body = marshalTrajectorySummariesMap(s.entries, sorted)
			}
			raw = s.body
		}
		s.mu.Unlock()
		if len(raw) == 0 {
			return nil
		}
	}

	var env struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.TrajectorySummaries == nil {
		return nil
	}

	// Build parent map for running subagent propagation.
	parentMap := make(map[string]string, len(env.TrajectorySummaries))
	rawStatuses := make(map[string]string, len(env.TrajectorySummaries))
	rawActiveSubagentIDs := make(map[string]bool)
	for id, s := range env.TrajectorySummaries {
		if s == nil {
			continue
		}
		st, _ := s["status"].(string)
		if st != "" {
			rawStatuses[id] = st
		}
		if !isSummaryErrorState(s) && (isRunningCascadeStatus(st) || isWaitingCascadeStatus(st) || hasSummaryNonIdleHint(s) || hasSummaryWaitingSteps(s)) {
			rawActiveSubagentIDs[id] = true
		}
		if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
			if pid, ok := meta["parentConversationId"].(string); ok && strings.TrimSpace(pid) != "" {
				parentMap[id] = strings.TrimSpace(pid)
			}
		}
	}
	resolveAncestor := func(id string) string {
		cur := id
		for depth := 0; depth < 8; depth++ {
			pid := parentMap[cur]
			if pid == "" {
				return ""
			}
			ps := env.TrajectorySummaries[pid]
			if ps == nil {
				return ""
			}
			if !isSubagentTrajectoryMap(ps, pid) {
				return pid
			}
			cur = pid
		}
		return ""
	}

	runningSubagentParents := make(map[string]bool)
	for id, s := range env.TrajectorySummaries {
		if s == nil || IsDeletedCascade(id) {
			continue
		}
		if isSubagentTrajectoryMap(s, id) {
			if rawActiveSubagentIDs[id] {
				if anc := resolveAncestor(id); anc != "" {
					runningSubagentParents[anc] = true
				}
			}
		}
	}

	// Snapshot in-memory parsed trajectory cache for accurate pending interaction / active task signals.
	curUpstreamKey := p.trajectoryUpstreamKey(port, token)
	defaultTrajCache.trajCacheMu.RLock()
	type cachedSnap struct {
		fetchedAt time.Time
		data      *upstreamTrajectoryResp
	}
	cachedByID := make(map[string]cachedSnap, len(defaultTrajCache.trajCache))
	for cid, entry := range defaultTrajCache.trajCache {
		if entry != nil && entry.data != nil && entry.matchesUpstream(port, curUpstreamKey) {
			cachedByID[cid] = cachedSnap{fetchedAt: entry.fetchedAt, data: entry.data}
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	parseISO := func(v interface{}) (time.Time, bool) {
		str, ok := v.(string)
		if !ok || strings.TrimSpace(str) == "" {
			return time.Time{}, false
		}
		if t, err := time.Parse(time.RFC3339Nano, str); err == nil {
			return t, true
		}
		if t, err := time.Parse(time.RFC3339, str); err == nil {
			return t, true
		}
		return time.Time{}, false
	}

	out := &GatewaySummary{}
	for id, s := range env.TrajectorySummaries {
		if s == nil || IsDeletedCascade(id) || isSubagentTrajectoryMap(s, id) {
			continue
		}
		ann, _ := s["annotations"].(map[string]interface{})
		archived := false
		if ann != nil {
			if a, ok := ann["archived"].(bool); ok {
				archived = a
			}
		}
		if !archived {
			if diskArchived, found := readAnnotationArchived(id); found && diskArchived {
				archived = true
			}
		}
		if archived {
			continue
		}

		status := rawStatuses[id]
		stepCount := 0
		if sc, ok := s["stepCount"].(float64); ok {
			stepCount = int(sc)
		}
		hasTitle := false
		if ann != nil {
			if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" {
				hasTitle = true
			}
		}
		if !hasTitle {
			if sm, ok := s["summary"].(string); ok && strings.TrimSpace(sm) != "" {
				hasTitle = true
			}
		}
		if stepCount == 0 && status != "CASCADE_RUN_STATUS_RUNNING" && !hasTitle {
			continue
		}

		out.TotalActive++

		explicitNeedsInput, _ := s["needsInput"].(bool)
		needsInput := explicitNeedsInput || isWaitingCascadeStatus(status) || hasSummaryWaitingSteps(s)
		hasRunningSub := runningSubagentParents[id]
		isRunning := !isSummaryErrorState(s) && (isRunningCascadeStatus(status) || hasRunningSub || hasSummaryNonIdleHint(s))
		modStr, _ := s["lastModifiedTime"].(string)
		if sn, ok := cachedByID[id]; ok && isTrajectorySnapshotFreshForSummary(s, status, sn.fetchedAt, sn.data) {
			details := p.ParseTrajectoryDetailsCached(sn.data)
			hasWaitingStep := hasActiveWaitingStep(details.Steps)
			hasAction := details.PendingInteraction != nil ||
				(details.CanProceed && !details.ProceedDismissed) ||
				(hasWaitingStep && (hasSummaryWaitingSteps(s) || isRunningCascadeStatus(details.Status) || isWaitingCascadeStatus(details.Status)))
			if hasAction {
				needsInput = true
			} else if !explicitNeedsInput && !isWaitingCascadeStatus(status) && hasSummaryWaitingSteps(s) {
				// Authoritative snapshot confirms waitingSteps cleared.
				needsInput = false
			}
			if details.HasError {
				isRunning = false
			} else {
				hasNonDaemonTasks := HasActiveNonDaemonTasks(details.RunningTasks)
				hasActiveStep := hasActiveInProgressStep(details.Steps)
				if hasRunningSubagentFromStatuses(details, rawActiveSubagentIDs) {
					hasRunningSub = true
				}
				detailsRunning := isRunningCascadeStatus(details.Status)
				if detailsRunning || hasNonDaemonTasks || hasActiveStep || hasRunningSub {
					isRunning = true
				} else if len(details.RunningTasks) > 0 && !isRunningCascadeStatus(status) {
					// Pure standing-daemon session: do not let notFullyIdle/backgroundTaskCount inflate RunningCount.
					isRunning = false
				} else if isRunningCascadeStatus(status) && !hasAction &&
					details.Status != "" && !isWaitingCascadeStatus(details.Status) &&
					summaryStepCount(s["backgroundTaskCount"]) <= len(details.RunningTasks) {
					// Authoritative snapshot confirms stale RUNNING summary already reached IDLE.
					isRunning = false
				} else if isSummaryErrorState(s) && hasSummaryNonIdleHint(s) {
					// Recovered from stale ERROR summary while still non-idle.
					isRunning = true
				}
			}
		} else if entry, ok := defaultSummaryEnrichment.GetFresh(id, stepCount, modStr, status); ok {
			proceedDismissed := entry.CanProceed && IsProceedDismissed(entry.CascadeID, entry.StepCount)
			if entry.HasPendingInteract || (entry.CanProceed && !proceedDismissed) {
				needsInput = true
			}
			if entry.HasError {
				isRunning = false
			} else if !isSummaryErrorState(s) {
				derivedRunning := isRunningCascadeStatus(entry.DerivedStatus)
				if derivedRunning || entry.HasRunningTasks || entry.HasActiveStep || entry.HasRunningSubagents {
					isRunning = true
				} else if entry.RunningTaskCount > 0 && !isRunningCascadeStatus(status) && !hasRunningSub {
					// Pure standing-daemon session served from SummaryEnrichmentStore.
					isRunning = false
				} else if isRunningCascadeStatus(status) && !hasRunningSub && !needsInput &&
					entry.DerivedStatus != "" && !isWaitingCascadeStatus(entry.DerivedStatus) &&
					summaryStepCount(s["backgroundTaskCount"]) <= entry.RunningTaskCount {
					// Authoritative enrichment confirms stale RUNNING summary already reached IDLE.
					isRunning = false
				}
			}
		}

		if needsInput {
			out.ActionCount++
			continue
		}
		if isRunning {
			out.RunningCount++
			continue
		}

		unread := false
		if ann != nil {
			if mu, ok := ann["markedAsUnread"].(bool); ok && mu {
				unread = true
			} else if modT, hasMod := parseISO(s["lastModifiedTime"]); hasMod {
				if viewT, hasView := parseISO(ann["lastUserViewTime"]); hasView && modT.After(viewT) {
					unread = true
				}
			}
		}
		if unread {
			out.UnreadCount++
		}
	}

	return out
}
