package codex

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// History cursors retain the upstream page while a single oversized turn is
// being read. Bind each continuation to the same turn and serialized content.
type historyPosition struct {
	Upstream   bool   `json:"u,omitempty"`
	Source     string `json:"s,omitempty"`
	End        int    `json:"e,omitempty"`
	TurnID     string `json:"t,omitempty"`
	BeforeItem int    `json:"i,omitempty"`
	Chunk      int    `json:"c,omitempty"`
	Digest     string `json:"d,omitempty"`
}

func (p historyPosition) encode() string {
	raw, _ := json.Marshal(p)
	return "page:" + base64.RawURLEncoding.EncodeToString(raw)
}

var errHistoryCursor = errors.New("invalid history cursor")

func parseHistoryPosition(cursor string) (historyPosition, error) {
	var p historyPosition
	var err error
	switch {
	case strings.HasPrefix(cursor, "page:"):
		data, decErr := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, "page:"))
		if decErr != nil || json.Unmarshal(data, &p) != nil || (!p.Upstream && p.End == 0 && p.TurnID == "") ||
			(p.Chunk > 0 && (p.TurnID == "" || p.Digest == "")) {
			return p, errHistoryCursor
		}
	case strings.HasPrefix(cursor, "before_turn:"):
		p.End, err = strconv.Atoi(strings.TrimPrefix(cursor, "before_turn:"))
		if p.End == 0 {
			return p, errHistoryCursor
		}
	case strings.HasPrefix(cursor, "turn:"):
		body := strings.TrimPrefix(cursor, "turn:")
		sep := strings.LastIndex(body, ":before_item:")
		if sep <= 0 {
			return p, errHistoryCursor
		}
		p.TurnID = body[:sep]
		p.BeforeItem, err = strconv.Atoi(body[sep+len(":before_item:"):])
		if p.BeforeItem == 0 {
			return p, errHistoryCursor
		}
	default:
		p.Upstream = true
		p.Source = cursor
	}
	if err != nil || p.Chunk < 0 || p.BeforeItem < 0 || p.End < 0 {
		return p, errHistoryCursor
	}
	return p, nil
}

func (s *Service) readHistorySource(ctx context.Context, conn *rpcConn, tid string, pos *historyPosition) ([]TurnSnapshot, string, error) {
	if !pos.Upstream && !s.isThreadOversized(tid) {
		var res struct {
			Thread ThreadDetail `json:"thread"`
		}
		err := conn.Call(ctx, "thread/read", map[string]any{"threadId": tid, "includeTurns": true}, &res)
		if err != nil {
			return nil, "", err
		}
		if RawThreadID(res.Thread.ID) != tid {
			return nil, "", errHistoryCursor
		}
		s.enrichRolloutTiming(tid, res.Thread.Path, res.Thread.Turns)
		return res.Thread.Turns, "", nil
	}
	pos.Upstream = true
	params := map[string]any{"threadId": tid, "limit": 20}
	if pos.Source != "" {
		params["cursor"] = pos.Source
	}
	var res struct {
		Data       []TurnSnapshot `json:"data"`
		Turns      []TurnSnapshot `json:"turns"`
		NextCursor string         `json:"nextCursor"`
	}
	if err := conn.Call(ctx, "thread/turns/list", params, &res); err != nil {
		return nil, "", err
	}
	if len(res.Data) == 0 {
		res.Data = res.Turns
	}
	if res.NextCursor != "" && res.NextCursor == pos.Source {
		return nil, "", errHistoryCursor
	}
	s.enrichRolloutTiming(tid, "", res.Data)
	normalizeTurnsChronologicalOrder(res.Data)
	return res.Data, res.NextCursor, nil
}

// uuidV7TimestampMs extracts the 48-bit millisecond Unix timestamp from a standard UUIDv7 string.
// Returns 0 for non-UUIDv7 identifiers (such as synthetic test turn IDs like "turn_1").
func uuidV7TimestampMs(id string) int64 {
	s := strings.TrimSpace(id)
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return 0
	}
	if s[14] != '7' {
		return 0
	}
	hexTs := s[0:8] + s[9:13]
	v, err := strconv.ParseUint(hexTs, 16, 64)
	if err != nil || v == 0 {
		return 0
	}
	return int64(v)
}

func turnChronoTimestampMs(tr TurnSnapshot) int64 {
	if tr.StartedAtMs > 0 {
		return tr.StartedAtMs
	}
	if tr.CompletedAtMs > 0 {
		return tr.CompletedAtMs
	}
	return uuidV7TimestampMs(tr.ID)
}

// normalizeTurnsChronologicalOrder ensures turns returned by upstream `thread/turns/list`
// (which Codex App Server emits newest-first) are arranged oldest-first for UI rendering
// and tail-preserving delivery budgeting, while leaving already chronological slices untouched.
func normalizeTurnsChronologicalOrder(turns []TurnSnapshot) {
	if len(turns) < 2 {
		return
	}
	firstTs := int64(0)
	lastTs := int64(0)
	for i := 0; i < len(turns); i++ {
		if ts := turnChronoTimestampMs(turns[i]); ts > 0 {
			firstTs = ts
			break
		}
	}
	for i := len(turns) - 1; i >= 0; i-- {
		if ts := turnChronoTimestampMs(turns[i]); ts > 0 {
			lastTs = ts
			break
		}
	}
	if firstTs <= 0 || lastTs <= 0 || firstTs <= lastTs {
		return
	}
	// Verify descending pairs outnumber ascending pairs before reversing.
	descPairs, ascPairs := 0, 0
	prevTs := int64(0)
	for i := range turns {
		ts := turnChronoTimestampMs(turns[i])
		if ts <= 0 {
			continue
		}
		if prevTs > 0 {
			if prevTs > ts {
				descPairs++
			} else if prevTs < ts {
				ascPairs++
			}
		}
		prevTs = ts
	}
	if descPairs == 0 || ascPairs > descPairs {
		return
	}
	for i, j := 0, len(turns)-1; i < j; i, j = i+1, j-1 {
		turns[i], turns[j] = turns[j], turns[i]
	}
}

// ReadThreadHistoryPage returns full turns in chronological order. A single
// item can exceed the response budget even after splitting a turn into items.
// In that case page the serialized turn itself, without losing any fields.
func (s *Service) ReadThreadHistoryPage(ctx context.Context, threadID, cursor string, limit int) ([]TurnSnapshot, string, bool, error) {
	conn, err := s.activeConn()
	if err != nil {
		return nil, "", false, err
	}
	tid := RawThreadID(threadID)
	if tid == "" {
		return nil, "", false, errHistoryCursor
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	pos, err := parseHistoryPosition(strings.TrimSpace(cursor))
	if err != nil {
		return nil, "", false, err
	}
	source, nextSource, err := s.readHistorySource(ctx, conn, tid, &pos)
	if err != nil {
		return nil, "", false, err
	}
	end := pos.End
	if pos.TurnID != "" {
		end = 0
		for i := range source {
			if source[i].ID == pos.TurnID || (pos.TurnID == "latest" && i == len(source)-1) {
				end = i + 1
				break
			}
		}
		if end == 0 {
			return nil, "", false, errHistoryCursor
		}
	} else if end == 0 {
		end = len(source)
	}
	if end > len(source) {
		return nil, "", false, errHistoryCursor
	}
	continuation := func(until int) string {
		if until > 0 {
			return historyPosition{End: until, TurnID: source[until-1].ID, Source: pos.Source, Upstream: pos.Upstream}.encode()
		}
		if nextSource != "" {
			return historyPosition{Source: nextSource, Upstream: true}.encode()
		}
		return ""
	}
	if end == 0 {
		next := continuation(0)
		return []TurnSnapshot{}, next, next != "", nil
	}
	last := source[end-1]
	if pos.BeforeItem > len(last.Items) {
		return nil, "", false, errHistoryCursor
	}
	if pos.BeforeItem > 0 && pos.BeforeItem < len(last.Items) {
		last.TotalItems = len(last.Items)
		last.Items = last.Items[:pos.BeforeItem]
	}
	raw, err := json.Marshal(last)
	if err != nil {
		return nil, "", false, err
	}
	if len(raw) > safeDeliveredTurnsBudget || pos.Chunk > 0 {
		const chunkSize = 3 << 20
		count := (len(raw) + chunkSize - 1) / chunkSize
		digest := fmt.Sprintf("%x", sha256.Sum256(raw))
		if pos.Chunk >= count || (pos.Digest != "" && pos.Digest != digest) {
			return nil, "", false, errHistoryCursor
		}
		start := pos.Chunk * chunkSize
		chunk := &HistoryChunk{Index: pos.Chunk, Total: count, Data: raw[start:min(start+chunkSize, len(raw))]}
		next := continuation(end - 1)
		if pos.Chunk+1 < count {
			pos.End = end
			pos.TurnID = last.ID
			pos.Digest = digest
			pos.Chunk++
			next = pos.encode()
		}
		return []TurnSnapshot{{ID: last.ID, Status: last.Status, HistoryChunk: chunk}}, next, next != "", nil
	}
	used := len(raw) + 2
	start := end - 1
	for start > 0 && end-start < limit {
		prev, err := json.Marshal(source[start-1])
		if err != nil {
			return nil, "", false, err
		}
		if used+len(prev)+1 > safeDeliveredTurnsBudget {
			break
		}
		used += len(prev) + 1
		start--
	}
	next := continuation(start)
	page := append([]TurnSnapshot(nil), source[start:end]...)
	page[len(page)-1] = last
	return page, next, next != "", nil
}
