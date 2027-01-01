package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"log/slog"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/proxy"
)

const (
	cmdOutputHeadMaxBytes   = 64 * 1024  // 首 64KB
	cmdOutputTailMaxBytes   = 256 * 1024 // 尾 256KB
	wsDeltaFlushInterval    = 40 * time.Millisecond
	maxCompletedTurns       = 1024
	maxRecentTurns          = 4
	maxRecentTurnsBytes     = 256 * 1024
	maxResolvedApprovals    = 256
	maxAlertQueueSize       = 256
	maxSubscriberQueueLen   = 256
	maxSubscriberQueueBytes = 2 << 20 // 2 MiB per-subscriber queued payload ceiling
	fastAlertConfirmWindow  = 5 * time.Millisecond
)

var (
	ErrApprovalNotFound        = errors.New("approval_not_found")
	ErrApprovalConflict        = errors.New("approval_in_progress")
	ErrApprovalStale           = errors.New("approval_superseded_or_stale")
	ErrInvalidApprovalDecision = errors.New("invalid_approval_decision")
	ErrGuestSessionForbidden   = errors.New("lan_guest_session_elevation_forbidden")
	ErrTurnAlreadyCompleted    = errors.New("turn_already_completed")
	ErrTurnIDRequired          = errors.New("turn_id_required")
	ErrTurnIDMismatch          = errors.New("turn_id_mismatch")
)

func trimIncompleteUTF8Suffix(b []byte) []byte {
	for len(b) > 0 {
		last := b[len(b)-1]
		if last < utf8.RuneSelf {
			return b
		}
		// Locate start of the trailing multi-byte UTF-8 sequence (at most utf8.UTFMax = 4 bytes back).
		start := len(b) - 1
		minIdx := max(0, len(b)-utf8.UTFMax)
		for start > minIdx && (b[start]&0xC0) == 0x80 {
			start--
		}
		if (b[start] & 0xC0) == 0x80 {
			// Orphaned continuation byte(s) at end of buffer.
			b = b[:start]
			continue
		}
		if !utf8.FullRune(b[start:]) {
			return b[:start]
		}
		r, width := utf8.DecodeRune(b[start:])
		if r == utf8.RuneError && width == 1 {
			b = b[:start]
			continue
		}
		return b
	}
	return b
}

func trimLeadingUTF8Continuation(b []byte) []byte {
	for len(b) > 0 {
		if b[0] < utf8.RuneSelf {
			return b
		}
		if (b[0] & 0xC0) == 0x80 {
			b = b[1:]
			continue
		}
		if !utf8.FullRune(b) {
			return nil
		}
		r, width := utf8.DecodeRune(b)
		if r == utf8.RuneError && width == 1 {
			b = b[1:]
			continue
		}
		return b
	}
	return b
}

// boundedOutputBuffer retains the first headMax bytes and a rolling slice of the last tailMax bytes,
// guaranteeing valid UTF-8 rune boundaries whenever middle bytes are truncated.
type boundedOutputBuffer struct {
	headMax   int
	tailMax   int
	head      []byte
	tail      []byte
	truncated bool
}

func newBoundedCommandBuffer() *boundedOutputBuffer {
	return &boundedOutputBuffer{
		headMax: cmdOutputHeadMaxBytes,
		tailMax: cmdOutputTailMaxBytes,
	}
}

func (b *boundedOutputBuffer) Append(chunk string) {
	if chunk == "" {
		return
	}
	p := []byte(chunk)
	if len(b.head) < b.headMax {
		needHead := b.headMax - len(b.head)
		if len(p) <= needHead {
			b.head = append(b.head, p...)
			return
		}
		b.head = append(b.head, p[:needHead]...)
		p = p[needHead:]
	}
	if len(p) > b.tailMax {
		b.truncated = true
		b.tail = append(b.tail[:0], p[len(p)-b.tailMax:]...)
		return
	}
	if len(b.tail)+len(p) > b.tailMax {
		b.truncated = true
		drop := len(b.tail) + len(p) - b.tailMax
		copy(b.tail, b.tail[drop:])
		b.tail = b.tail[:len(b.tail)-drop]
	}
	b.tail = append(b.tail, p...)
}

func (b *boundedOutputBuffer) String() (string, bool) {
	if b == nil {
		return "", false
	}
	if !b.truncated {
		if len(b.tail) == 0 {
			return string(trimIncompleteUTF8Suffix(b.head)), false
		}
		out := make([]byte, 0, len(b.head)+len(b.tail))
		out = append(out, b.head...)
		out = append(out, b.tail...)
		return string(trimIncompleteUTF8Suffix(out)), false
	}
	const marker = "\n... [输出超长已截断，保留首 64KB 与尾 256KB] ...\n"
	cleanHead := trimIncompleteUTF8Suffix(b.head)
	cleanTail := trimLeadingUTF8Continuation(trimIncompleteUTF8Suffix(b.tail))
	out := make([]byte, 0, len(cleanHead)+len(marker)+len(cleanTail))
	out = append(out, cleanHead...)
	out = append(out, marker...)
	out = append(out, cleanTail...)
	return string(out), true
}

type activeItemState struct {
	snap                TurnItemSnapshot
	cmdOut              *boundedOutputBuffer
	textBuf             []byte
	textDirty           bool
	textLogicalBytes    int64
	cmdLogicalBytes     int64
	summaryBufs         [][]byte
	summaryDirty        bool
	summaryLogicalBytes []int64
	contentBufs         [][]byte
	contentDirty        bool
	contentLogicalBytes []int64
}

func (it *activeItemState) appendAgentMessageDelta(delta string) (startOff, endOff int64) {
	if it == nil || delta == "" {
		return 0, 0
	}
	if len(it.textBuf) == 0 && !it.textDirty && it.snap.Text != "" {
		it.textBuf = append(it.textBuf, it.snap.Text...)
		if it.textLogicalBytes < int64(len(it.snap.Text)) {
			it.textLogicalBytes = int64(len(it.snap.Text))
		}
	}
	startOff = it.textLogicalBytes
	endOff = startOff + int64(len(delta))
	it.textLogicalBytes = endOff
	it.textBuf = append(it.textBuf, delta...)
	it.textDirty = true
	return startOff, endOff
}

func (it *activeItemState) setAgentMessageText(full string) {
	if it == nil {
		return
	}
	it.textBuf = nil
	it.textDirty = false
	it.snap.Text = full
	it.textLogicalBytes = int64(len(full))
}

func (it *activeItemState) ensureReasoningSummarySlot(idx int) {
	if it == nil || idx < 0 || idx >= 32 {
		return
	}
	for len(it.snap.Summary) <= idx {
		it.snap.Summary = append(it.snap.Summary, "")
	}
	for len(it.summaryBufs) <= idx {
		it.summaryBufs = append(it.summaryBufs, nil)
	}
	for len(it.summaryLogicalBytes) <= idx {
		it.summaryLogicalBytes = append(it.summaryLogicalBytes, 0)
	}
}

func (it *activeItemState) appendReasoningSummaryDelta(idx int, delta string) (startOff, endOff int64) {
	if it == nil || delta == "" || idx < 0 || idx >= 32 {
		return 0, 0
	}
	it.ensureReasoningSummarySlot(idx)
	if len(it.summaryBufs[idx]) == 0 && it.snap.Summary[idx] != "" {
		it.summaryBufs[idx] = append(it.summaryBufs[idx], it.snap.Summary[idx]...)
		if it.summaryLogicalBytes[idx] < int64(len(it.snap.Summary[idx])) {
			it.summaryLogicalBytes[idx] = int64(len(it.snap.Summary[idx]))
		}
	}
	startOff = it.summaryLogicalBytes[idx]
	endOff = startOff + int64(len(delta))
	it.summaryLogicalBytes[idx] = endOff
	it.summaryBufs[idx] = append(it.summaryBufs[idx], delta...)
	it.summaryDirty = true
	return startOff, endOff
}

func (it *activeItemState) setReasoningSummary(vals []string) {
	if it == nil {
		return
	}
	it.summaryBufs = nil
	it.summaryDirty = false
	it.snap.Summary = append([]string(nil), vals...)
	it.summaryLogicalBytes = make([]int64, len(vals))
	for i, v := range vals {
		it.summaryLogicalBytes[i] = int64(len(v))
	}
}

func (it *activeItemState) appendReasoningContentDelta(idx int, delta string) (startOff, endOff int64) {
	if it == nil || delta == "" || idx < 0 || idx >= 32 {
		return 0, 0
	}
	for len(it.snap.Content) <= idx {
		it.snap.Content = append(it.snap.Content, "")
	}
	for len(it.contentBufs) <= idx {
		it.contentBufs = append(it.contentBufs, nil)
	}
	for len(it.contentLogicalBytes) <= idx {
		it.contentLogicalBytes = append(it.contentLogicalBytes, 0)
	}
	if len(it.contentBufs[idx]) == 0 && it.snap.Content[idx] != "" {
		it.contentBufs[idx] = append(it.contentBufs[idx], it.snap.Content[idx]...)
		if it.contentLogicalBytes[idx] < int64(len(it.snap.Content[idx])) {
			it.contentLogicalBytes[idx] = int64(len(it.snap.Content[idx]))
		}
	}
	startOff = it.contentLogicalBytes[idx]
	endOff = startOff + int64(len(delta))
	it.contentLogicalBytes[idx] = endOff
	it.contentBufs[idx] = append(it.contentBufs[idx], delta...)
	it.contentDirty = true
	return startOff, endOff
}

func (it *activeItemState) setReasoningContent(vals []string) {
	if it == nil {
		return
	}
	it.contentBufs = nil
	it.contentDirty = false
	it.snap.Content = append([]string(nil), vals...)
	it.contentLogicalBytes = make([]int64, len(vals))
	for i, v := range vals {
		it.contentLogicalBytes[i] = int64(len(v))
	}
}

func (it *activeItemState) appendCommandOutputDelta(delta string) (startOff, endOff int64, truncated bool) {
	if it == nil || delta == "" {
		return 0, 0, false
	}
	if it.cmdOut == nil {
		it.cmdOut = newBoundedCommandBuffer()
	}
	startOff = it.cmdLogicalBytes
	endOff = startOff + int64(len(delta))
	it.cmdLogicalBytes = endOff
	it.cmdOut.Append(delta)
	return startOff, endOff, it.cmdOut.truncated
}

func (it *activeItemState) materializeLocked() {
	if it == nil {
		return
	}
	if it.textDirty {
		it.snap.Text = string(it.textBuf)
		it.textDirty = false
	}
	if it.textLogicalBytes < int64(len(it.snap.Text)) {
		it.textLogicalBytes = int64(len(it.snap.Text))
	}
	it.snap.TextBytes = it.textLogicalBytes

	if it.summaryDirty {
		for i := 0; i < len(it.summaryBufs) && i < len(it.snap.Summary); i++ {
			if len(it.summaryBufs[i]) > 0 {
				it.snap.Summary[i] = string(it.summaryBufs[i])
			}
		}
		it.summaryDirty = false
	}
	if len(it.snap.Summary) > 0 {
		for len(it.summaryLogicalBytes) < len(it.snap.Summary) {
			it.summaryLogicalBytes = append(it.summaryLogicalBytes, 0)
		}
		for i, sm := range it.snap.Summary {
			if it.summaryLogicalBytes[i] < int64(len(sm)) {
				it.summaryLogicalBytes[i] = int64(len(sm))
			}
		}
		it.snap.SummaryBytes = append([]int64(nil), it.summaryLogicalBytes[:len(it.snap.Summary)]...)
	}

	if it.contentDirty {
		for i := 0; i < len(it.contentBufs) && i < len(it.snap.Content); i++ {
			if len(it.contentBufs[i]) > 0 {
				it.snap.Content[i] = string(it.contentBufs[i])
			}
		}
		it.contentDirty = false
	}
	if len(it.snap.Content) > 0 {
		for len(it.contentLogicalBytes) < len(it.snap.Content) {
			it.contentLogicalBytes = append(it.contentLogicalBytes, 0)
		}
		for i, ct := range it.snap.Content {
			if it.contentLogicalBytes[i] < int64(len(ct)) {
				it.contentLogicalBytes[i] = int64(len(ct))
			}
		}
		it.snap.ContentBytes = append([]int64(nil), it.contentLogicalBytes[:len(it.snap.Content)]...)
	}
}

// longestSuffixPrefixOverlap returns the maximum k (0 <= k <= min(len(a), len(b))) such that
// a[len(a)-k:] == b[:k], computed in O(|a_tail| + |b|) time via KMP prefix table.
func longestSuffixPrefixOverlap(a, b string) int {
	if a == "" || b == "" {
		return 0
	}
	if len(a) > len(b) {
		a = a[len(a)-len(b):]
	}
	n := len(a)
	bPrefix := b[:n]
	pi := make([]int, n)
	j := 0
	for i := 1; i < n; i++ {
		for j > 0 && bPrefix[i] != bPrefix[j] {
			j = pi[j-1]
		}
		if bPrefix[i] == bPrefix[j] {
			j++
		}
		pi[i] = j
	}
	k := 0
	for i := 0; i < len(a); i++ {
		for k > 0 && a[i] != bPrefix[k] {
			k = pi[k-1]
		}
		if a[i] == bPrefix[k] {
			k++
		}
	}
	return k
}

// mergeAuthoritativeAndLiveText reconciles an authoritative snapshot prefix (snapTxt) starting at
// byte 0 with a potentially ahead or late-started in-memory live buffer (liveTxt) without duplicate
// concatenation or offset drift (C06 / C07).
func mergeAuthoritativeAndLiveText(snapTxt, liveTxt string) string {
	if snapTxt == "" {
		return liveTxt
	}
	if liveTxt == "" {
		return snapTxt
	}
	if strings.HasPrefix(liveTxt, snapTxt) {
		return liveTxt
	}
	if strings.Contains(snapTxt, liveTxt) {
		return snapTxt
	}
	if k := longestSuffixPrefixOverlap(snapTxt, liveTxt); k > 0 {
		return snapTxt + liveTxt[k:]
	}
	return snapTxt
}

func (it *activeItemState) reconcileFromSnapshotLocked(candIt TurnItemSnapshot, isCompleted bool) {
	if it == nil {
		return
	}
	it.materializeLocked()
	if candIt.Type != "" && it.snap.Type == "" {
		it.snap.Type = candIt.Type
	}
	if candIt.ClientSubmissionID != "" {
		it.snap.ClientSubmissionID = candIt.ClientSubmissionID
	}
	if len(candIt.Images) > 0 {
		it.snap.Images = append([]string(nil), candIt.Images...)
	}
	if len(candIt.Mentions) > 0 {
		it.snap.Mentions = append([]UserMentionSnapshot(nil), candIt.Mentions...)
	}
	if candIt.Command != "" {
		it.snap.Command = candIt.Command
	}
	if candIt.Cwd != "" {
		it.snap.Cwd = candIt.Cwd
	}
	if candIt.Phase != "" {
		it.snap.Phase = candIt.Phase
	}
	if candIt.HasEncryptedContent {
		it.snap.HasEncryptedContent = true
	}
	if len(candIt.CommandActions) > 0 {
		it.snap.CommandActions = append([]CommandActionSnapshot(nil), candIt.CommandActions...)
	}
	if candIt.Status != "" {
		it.snap.Status = candIt.Status
	}
	if candIt.CreatedAtMs > 0 && (it.snap.CreatedAtMs <= 0 || candIt.CreatedAtMs < it.snap.CreatedAtMs) {
		it.snap.CreatedAtMs = candIt.CreatedAtMs
	}
	if candIt.ExitCode != nil {
		it.snap.ExitCode = candIt.ExitCode
	}
	if candIt.DurationMs != nil {
		v := *candIt.DurationMs
		it.snap.DurationMs = &v
	}
	if len(candIt.Changes) > 0 {
		it.snap.Changes = append(json.RawMessage(nil), candIt.Changes...)
	}
	if len(candIt.Raw) > 0 {
		it.snap.Raw = append(json.RawMessage(nil), candIt.Raw...)
	}

	if candIt.Text != "" {
		if isCompleted && !candIt.Truncated {
			it.setAgentMessageText(candIt.Text)
			it.textLogicalBytes = max(int64(len(candIt.Text)), candIt.TextBytes)
			it.snap.TextBytes = it.textLogicalBytes
		} else {
			var merged string
			if isCompleted && !strings.HasPrefix(it.snap.Text, candIt.Text) {
				merged = candIt.Text
			} else {
				merged = mergeAuthoritativeAndLiveText(candIt.Text, it.snap.Text)
			}
			it.setAgentMessageText(merged)
			if candIt.TextBytes > it.textLogicalBytes {
				it.textLogicalBytes = candIt.TextBytes
			}
			it.snap.TextBytes = it.textLogicalBytes
		}
	}

	if len(candIt.Summary) > 0 {
		if isCompleted && !candIt.Truncated {
			mergedSum := append([]string(nil), candIt.Summary...)
			logical := make([]int64, len(mergedSum))
			for i, sVal := range mergedSum {
				logical[i] = int64(len(sVal))
				if i < len(candIt.SummaryBytes) && candIt.SummaryBytes[i] > logical[i] {
					logical[i] = candIt.SummaryBytes[i]
				}
			}
			it.summaryBufs = nil
			it.summaryDirty = false
			it.snap.Summary = mergedSum
			it.summaryLogicalBytes = logical
			it.snap.SummaryBytes = append([]int64(nil), logical...)
		} else {
			n := max(len(it.snap.Summary), len(candIt.Summary))
			mergedSum := make([]string, n)
			logical := make([]int64, n)
			for i := 0; i < n; i++ {
				var sVal, lVal string
				if i < len(candIt.Summary) {
					sVal = candIt.Summary[i]
				}
				if i < len(it.snap.Summary) {
					lVal = it.snap.Summary[i]
				}
				if isCompleted && sVal != "" && !strings.HasPrefix(lVal, sVal) {
					mergedSum[i] = sVal
				} else {
					mergedSum[i] = mergeAuthoritativeAndLiveText(sVal, lVal)
				}
				logical[i] = int64(len(mergedSum[i]))
				if i < len(candIt.SummaryBytes) && candIt.SummaryBytes[i] > logical[i] {
					logical[i] = candIt.SummaryBytes[i]
				}
				if i < len(it.summaryLogicalBytes) && it.summaryLogicalBytes[i] > logical[i] && strings.HasPrefix(lVal, sVal) {
					logical[i] = it.summaryLogicalBytes[i]
				}
			}
			it.summaryBufs = nil
			it.summaryDirty = false
			it.snap.Summary = mergedSum
			it.summaryLogicalBytes = logical
			it.snap.SummaryBytes = append([]int64(nil), logical...)
		}
	}

	if len(candIt.Content) > 0 {
		if isCompleted && !candIt.Truncated {
			mergedCnt := append([]string(nil), candIt.Content...)
			logical := make([]int64, len(mergedCnt))
			for i, sVal := range mergedCnt {
				logical[i] = int64(len(sVal))
				if i < len(candIt.ContentBytes) && candIt.ContentBytes[i] > logical[i] {
					logical[i] = candIt.ContentBytes[i]
				}
			}
			it.contentBufs = nil
			it.contentDirty = false
			it.snap.Content = mergedCnt
			it.contentLogicalBytes = logical
			it.snap.ContentBytes = append([]int64(nil), logical...)
		} else {
			n := max(len(it.snap.Content), len(candIt.Content))
			mergedCnt := make([]string, n)
			logical := make([]int64, n)
			for i := 0; i < n; i++ {
				var sVal, lVal string
				if i < len(candIt.Content) {
					sVal = candIt.Content[i]
				}
				if i < len(it.snap.Content) {
					lVal = it.snap.Content[i]
				}
				if isCompleted && sVal != "" && !strings.HasPrefix(lVal, sVal) {
					mergedCnt[i] = sVal
				} else {
					mergedCnt[i] = mergeAuthoritativeAndLiveText(sVal, lVal)
				}
				logical[i] = int64(len(mergedCnt[i]))
				if i < len(candIt.ContentBytes) && candIt.ContentBytes[i] > logical[i] {
					logical[i] = candIt.ContentBytes[i]
				}
				if i < len(it.contentLogicalBytes) && it.contentLogicalBytes[i] > logical[i] && strings.HasPrefix(lVal, sVal) {
					logical[i] = it.contentLogicalBytes[i]
				}
			}
			it.contentBufs = nil
			it.contentDirty = false
			it.snap.Content = mergedCnt
			it.contentLogicalBytes = logical
			it.snap.ContentBytes = append([]int64(nil), logical...)
		}
	}

	if candIt.AggregatedOutput != "" {
		if it.cmdOut == nil {
			it.cmdOut = newBoundedCommandBuffer()
		}
		curOut, curTrunc := it.cmdOut.String()
		candLogical := max(int64(len(candIt.AggregatedOutput)), candIt.OutputBytes)
		if isCompleted && !candIt.Truncated {
			it.cmdOut = newBoundedCommandBuffer()
			it.cmdOut.Append(candIt.AggregatedOutput)
			it.cmdLogicalBytes = candLogical
		} else if curOut == "" {
			it.cmdOut = newBoundedCommandBuffer()
			it.cmdOut.Append(candIt.AggregatedOutput)
			if candIt.Truncated {
				it.cmdOut.truncated = true
			}
			it.cmdLogicalBytes = candLogical
		} else if !candIt.Truncated && !curTrunc {
			mergedOut := mergeAuthoritativeAndLiveText(candIt.AggregatedOutput, curOut)
			it.cmdOut = newBoundedCommandBuffer()
			it.cmdOut.Append(mergedOut)
			it.cmdLogicalBytes = max(int64(len(mergedOut)), candLogical)
		} else if candLogical > it.cmdLogicalBytes {
			it.cmdOut = newBoundedCommandBuffer()
			it.cmdOut.Append(candIt.AggregatedOutput)
			if candIt.Truncated {
				it.cmdOut.truncated = true
			}
			it.cmdLogicalBytes = candLogical
		}
		txt, trunc := it.cmdOut.String()
		it.snap.AggregatedOutput = txt
		it.snap.Truncated = trunc
		it.snap.OutputBytes = it.cmdLogicalBytes
	}
}

func mergeSnapshotIntoActiveTurnLocked(at *activeTurnState, cand TurnSnapshot) {
	if at == nil {
		return
	}
	if at.clientSubmissionID == "" && cand.ClientSubmissionID != "" {
		at.clientSubmissionID = cand.ClientSubmissionID
	}
	terminal := isTurnStatusTerminal(cand.Status) && !cand.Truncated
	if (at.diff == "" || terminal) && cand.Diff != "" {
		at.diff = cand.Diff
	}
	if len(at.plan) == 0 && len(cand.Plan) > 0 {
		at.plan = append(json.RawMessage(nil), cand.Plan...)
	}
	if len(at.tokenUsage) == 0 && len(cand.TokenUsage) > 0 {
		at.tokenUsage = append(json.RawMessage(nil), cand.TokenUsage...)
	}
	if cand.StartedAtMs > 0 && (at.startedAtMs <= 0 || cand.StartedAtMs < at.startedAtMs) {
		at.startedAtMs = cand.StartedAtMs
	}
	prevOrder := append([]string(nil), at.itemOrder...)
	candOrder := make([]string, 0, len(cand.Items))
	candSeen := make(map[string]bool, len(cand.Items))
	candHasUser := false
	for _, candIt := range cand.Items {
		if candIt.ID == "" {
			continue
		}
		if strings.EqualFold(candIt.Type, "userMessage") || strings.EqualFold(candIt.Type, "user_message") {
			candHasUser = true
		}
		if !candSeen[candIt.ID] {
			candSeen[candIt.ID] = true
			candOrder = append(candOrder, candIt.ID)
		}
		it := at.ensureItem(candIt.ID, candIt.Type)
		it.reconcileFromSnapshotLocked(candIt, terminal || isTurnStatusTerminal(candIt.Status))
	}
	if len(candOrder) > 0 {
		// Preserve authoritative chronological order from snapshot/rollout prefix, while keeping
		// any newer live-only items that have not appeared in the snapshot yet at the tail
		// (and keeping an existing leading userMessage in front if snapshot omitted it).
		rebuilt := make([]string, 0, len(candOrder)+len(prevOrder))
		used := make(map[string]bool, len(candOrder)+len(prevOrder))
		if !candHasUser {
			for _, id := range prevOrder {
				if candSeen[id] {
					continue
				}
				if it := at.itemsByID[id]; it != nil && (strings.EqualFold(it.snap.Type, "userMessage") || strings.EqualFold(it.snap.Type, "user_message")) {
					rebuilt = append(rebuilt, id)
					used[id] = true
					break
				}
			}
		}
		for _, id := range candOrder {
			if !used[id] {
				rebuilt = append(rebuilt, id)
				used[id] = true
			}
		}
		for _, id := range prevOrder {
			if !used[id] {
				if it := at.itemsByID[id]; it != nil && isUserMessageItemType(it.snap.Type) {
					rebuilt = insertItemIDChronologically(rebuilt, id, it.snap, at.itemsByID)
				} else {
					rebuilt = append(rebuilt, id)
				}
				used[id] = true
			}
		}
		for _, id := range at.itemOrder {
			if !used[id] {
				if it := at.itemsByID[id]; it != nil && isUserMessageItemType(it.snap.Type) {
					rebuilt = insertItemIDChronologically(rebuilt, id, it.snap, at.itemsByID)
				} else {
					rebuilt = append(rebuilt, id)
				}
				used[id] = true
			}
		}
		at.itemOrder = rebuilt
	}
	if terminal {
		at.pendingSteers = nil
	} else {
		for _, ps := range cand.PendingSteers {
			at.addPendingSteerLocked(ps)
		}
		at.reconcilePendingSteersLocked()
	}
}

func (it *activeItemState) releaseStreamingBuffersLocked() {
	if it == nil {
		return
	}
	it.materializeLocked()
	if it.cmdOut != nil {
		txt, trunc := it.cmdOut.String()
		if txt != "" || it.snap.AggregatedOutput == "" {
			it.snap.AggregatedOutput = txt
		}
		if trunc {
			it.snap.Truncated = true
		}
		it.cmdOut = nil
	}
	if it.cmdLogicalBytes < int64(len(it.snap.AggregatedOutput)) && !it.snap.Truncated {
		it.cmdLogicalBytes = int64(len(it.snap.AggregatedOutput))
	}
	it.snap.OutputBytes = it.cmdLogicalBytes
	it.textBuf = nil
	it.summaryBufs = nil
	it.contentBufs = nil
}

func (it *activeItemState) approxRetainedBytesLocked() int {
	if it == nil {
		return 0
	}
	n := len(it.snap.Text) + len(it.snap.AggregatedOutput) + len(it.snap.Command) + len(it.snap.Changes) + len(it.snap.Raw) + len(it.textBuf)
	for _, sm := range it.snap.Summary {
		n += len(sm)
	}
	for _, sb := range it.summaryBufs {
		n += len(sb)
	}
	for _, ct := range it.snap.Content {
		n += len(ct)
	}
	for _, cb := range it.contentBufs {
		n += len(cb)
	}
	if it.cmdOut != nil {
		n += len(it.cmdOut.head) + len(it.cmdOut.tail)
	}
	return n
}

type activeTurnState struct {
	threadID           string
	turnID             string
	clientSubmissionID string
	status             string
	itemOrder          []string
	itemsByID          map[string]*activeItemState
	pendingSteers      []TurnItemSnapshot
	diff               string
	plan               json.RawMessage
	errRaw             json.RawMessage
	tokenUsage         json.RawMessage
	startedAtMs        int64
	lastActivityAtMs   int64
	completedAtMs      int64
}

type terminalTurnMeta struct {
	turnID        string
	status        string
	completedAtMs int64
	alerted       bool
}

func (at *activeTurnState) ensureItem(itemID, itemType string) *activeItemState {
	if itemID == "" {
		itemID = "item_default"
	}
	it, ok := at.itemsByID[itemID]
	if !ok {
		it = &activeItemState{
			snap: TurnItemSnapshot{
				ID:   itemID,
				Type: itemType,
			},
		}
		if itemType == "commandExecution" || itemType == "fileChange" {
			it.cmdOut = newBoundedCommandBuffer()
		}
		at.itemsByID[itemID] = it
		at.itemOrder = append(at.itemOrder, itemID)
	} else if it.snap.Type == "" && itemType != "" {
		it.snap.Type = itemType
	}
	if (it.snap.Type == "commandExecution" || it.snap.Type == "fileChange") && it.cmdOut == nil {
		it.cmdOut = newBoundedCommandBuffer()
	}
	return it
}

func (at *activeTurnState) snapshot() TurnSnapshot {
	items := make([]TurnItemSnapshot, 0, len(at.itemOrder))
	for _, id := range at.itemOrder {
		it := at.itemsByID[id]
		if it == nil {
			continue
		}
		it.materializeLocked()
		cp := cloneTurnItemSnapshot(it.snap)
		if it.cmdOut != nil {
			txt, trunc := it.cmdOut.String()
			if txt != "" || cp.AggregatedOutput == "" {
				cp.AggregatedOutput = txt
			}
			if trunc {
				cp.Truncated = true
			}
		}
		if it.cmdLogicalBytes > 0 {
			cp.OutputBytes = it.cmdLogicalBytes
		} else if len(cp.AggregatedOutput) > 0 && !cp.Truncated {
			cp.OutputBytes = int64(len(cp.AggregatedOutput))
		}
		items = append(items, cp)
	}
	var pendingSteers []TurnItemSnapshot
	if !isTurnStatusTerminal(at.status) && len(at.pendingSteers) > 0 {
		pendingSteers = make([]TurnItemSnapshot, 0, len(at.pendingSteers))
		for _, ps := range at.pendingSteers {
			cp := cloneTurnItemSnapshot(ps)
			pendingSteers = append(pendingSteers, cp)
		}
	}
	return TurnSnapshot{
		ID:                 at.turnID,
		ClientSubmissionID: at.clientSubmissionID,
		Status:             at.status,
		Items:              items,
		PendingSteers:      pendingSteers,
		Diff:               at.diff,
		Plan:               append(json.RawMessage(nil), at.plan...),
		Error:              append(json.RawMessage(nil), at.errRaw...),
		TokenUsage:         append(json.RawMessage(nil), at.tokenUsage...),
		StartedAtMs:        at.startedAtMs,
		CompletedAtMs:      at.completedAtMs,
	}
}

func isUserMessageItemType(typ string) bool {
	return strings.EqualFold(typ, "userMessage") || strings.EqualFold(typ, "user_message")
}

func cloneTurnItemSnapshot(src TurnItemSnapshot) TurnItemSnapshot {
	cp := src
	if len(src.Images) > 0 {
		cp.Images = append([]string(nil), src.Images...)
	}
	if len(src.Mentions) > 0 {
		cp.Mentions = append([]UserMentionSnapshot(nil), src.Mentions...)
	}
	if len(src.CommandActions) > 0 {
		cp.CommandActions = append([]CommandActionSnapshot(nil), src.CommandActions...)
	}
	if len(src.Summary) > 0 {
		cp.Summary = append([]string(nil), src.Summary...)
	}
	if len(src.SummaryBytes) > 0 {
		cp.SummaryBytes = append([]int64(nil), src.SummaryBytes...)
	}
	if len(src.Content) > 0 {
		cp.Content = append([]string(nil), src.Content...)
	}
	if len(src.ContentBytes) > 0 {
		cp.ContentBytes = append([]int64(nil), src.ContentBytes...)
	}
	if len(src.Changes) > 0 {
		cp.Changes = append(json.RawMessage(nil), src.Changes...)
	}
	if len(src.Raw) > 0 {
		cp.Raw = append(json.RawMessage(nil), src.Raw...)
	}
	if src.DurationMs != nil {
		v := *src.DurationMs
		cp.DurationMs = &v
	}
	if src.ExitCode != nil {
		v := *src.ExitCode
		cp.ExitCode = &v
	}
	return cp
}

func sameStringSliceTrimmed(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if strings.TrimSpace(a[i]) != strings.TrimSpace(b[i]) {
			return false
		}
	}
	return true
}

func pendingSteerMatchesRealUserItem(ps, real TurnItemSnapshot) bool {
	if !isUserMessageItemType(real.Type) {
		return false
	}
	psCID := strings.TrimSpace(ps.ClientSubmissionID)
	realCID := strings.TrimSpace(real.ClientSubmissionID)
	if psCID != "" && realCID != "" {
		return psCID == realCID
	}
	if strings.TrimSpace(ps.Text) != strings.TrimSpace(real.Text) {
		return false
	}
	if !sameStringSliceTrimmed(ps.Images, real.Images) || !slices.Equal(ps.Mentions, real.Mentions) {
		return false
	}
	if ps.CreatedAtMs > 0 {
		if realTs, ok := turnItemChronoTimeMs(real); ok && realTs+5000 < ps.CreatedAtMs {
			return false
		}
	}
	return true
}

func (at *activeTurnState) addPendingSteerLocked(ps TurnItemSnapshot) bool {
	if at == nil || isTurnStatusTerminal(at.status) {
		return false
	}
	if strings.TrimSpace(ps.ID) == "" {
		if cid := strings.TrimSpace(ps.ClientSubmissionID); cid != "" {
			ps.ID = "pending_steer_" + cid
		} else {
			ps.ID = fmt.Sprintf("pending_steer_%d", time.Now().UnixNano())
		}
	}
	ps.Type = "userMessage"
	if strings.TrimSpace(ps.Status) == "" {
		ps.Status = "pending_steer"
	}
	for _, it := range at.itemsByID {
		if it != nil && pendingSteerMatchesRealUserItem(ps, it.snap) {
			return false
		}
	}
	for i, existing := range at.pendingSteers {
		if existing.ID == ps.ID || (ps.ClientSubmissionID != "" && existing.ClientSubmissionID == ps.ClientSubmissionID) {
			at.pendingSteers[i] = cloneTurnItemSnapshot(ps)
			return false
		}
	}
	at.pendingSteers = append(at.pendingSteers, cloneTurnItemSnapshot(ps))
	return true
}

func (at *activeTurnState) reconcilePendingSteersLocked() bool {
	if at == nil || len(at.pendingSteers) == 0 {
		return false
	}
	if isTurnStatusTerminal(at.status) {
		at.pendingSteers = nil
		return true
	}
	kept := at.pendingSteers[:0]
	changed := false
	for _, ps := range at.pendingSteers {
		matched := false
		for _, it := range at.itemsByID {
			if it != nil && pendingSteerMatchesRealUserItem(ps, it.snap) {
				matched = true
				break
			}
		}
		if matched {
			changed = true
			continue
		}
		kept = append(kept, ps)
	}
	if len(kept) == 0 {
		at.pendingSteers = nil
	} else {
		at.pendingSteers = kept
	}
	return changed
}

func insertItemIDChronologically(order []string, id string, item TurnItemSnapshot, byID map[string]*activeItemState) []string {
	itemTs, hasTs := turnItemChronoTimeMs(item)
	if !hasTs {
		return append(order, id)
	}
	insertAt := -1
	for i, existingID := range order {
		ex := byID[existingID]
		if ex == nil {
			continue
		}
		exTs, ok := turnItemChronoTimeMs(ex.snap)
		if ok && itemTs < exTs {
			insertAt = i
			break
		}
	}
	if insertAt < 0 {
		return append(order, id)
	}
	out := make([]string, 0, len(order)+1)
	out = append(out, order[:insertAt]...)
	out = append(out, id)
	out = append(out, order[insertAt:]...)
	return out
}

func insertTurnItemChronologically(items []TurnItemSnapshot, item TurnItemSnapshot) ([]TurnItemSnapshot, bool) {
	itemTs, hasTs := turnItemChronoTimeMs(item)
	if !hasTs {
		return append(items, item), false
	}
	insertAt := -1
	for i, ex := range items {
		exTs, ok := turnItemChronoTimeMs(ex)
		if ok && itemTs < exTs {
			insertAt = i
			break
		}
	}
	if insertAt < 0 {
		return append(items, item), false
	}
	out := make([]TurnItemSnapshot, 0, len(items)+1)
	out = append(out, items[:insertAt]...)
	out = append(out, item)
	out = append(out, items[insertAt:]...)
	return out, true
}

func mergePendingSteersForTurn(terminal bool, items, baseSteers, liveSteers []TurnItemSnapshot) []TurnItemSnapshot {
	if terminal || (len(baseSteers) == 0 && len(liveSteers) == 0) {
		return nil
	}
	merged := make([]TurnItemSnapshot, 0, len(baseSteers)+len(liveSteers))
	seen := make(map[string]bool, len(baseSteers)+len(liveSteers))
	add := func(ps TurnItemSnapshot) {
		for _, real := range items {
			if pendingSteerMatchesRealUserItem(ps, real) {
				return
			}
		}
		key := strings.TrimSpace(ps.ClientSubmissionID)
		if key == "" {
			key = strings.TrimSpace(ps.ID)
		}
		if key != "" {
			if seen[key] {
				return
			}
			seen[key] = true
		}
		merged = append(merged, cloneTurnItemSnapshot(ps))
	}
	for _, ps := range baseSteers {
		add(ps)
	}
	for _, ps := range liveSteers {
		add(ps)
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

// RecordAcceptedSteer records an upstream-accepted `turn/steer` input on the active turn
// and immediately broadcasts `turn_updated` so clients can display the steering bubble
// without waiting for a long in-flight step (e.g. context compaction) to finish.
func (s *StateStore) RecordAcceptedSteer(threadID, turnID, clientUserMsgID string, inputs []TurnInputItem) {
	if s == nil {
		return
	}
	tid := RawThreadID(threadID)
	tID := strings.TrimSpace(turnID)
	if tid == "" || tID == "" || len(inputs) == 0 {
		return
	}
	var textParts []string
	var imgs []string
	var mentions []UserMentionSnapshot
	for _, inp := range inputs {
		switch strings.ToLower(strings.TrimSpace(inp.Type)) {
		case "localimage", "local_image", "image":
			if p := strings.TrimSpace(inp.Path); p != "" {
				imgs = append(imgs, p)
			}
		case "mention", "skill":
			mentions = appendUniqueUserMention(mentions, inp.Type, inp.Name, inp.Path)
		default:
			if inp.Text != "" {
				textParts = append(textParts, inp.Text)
			}
		}
	}
	text := strings.Join(textParts, "\n")
	if strings.TrimSpace(text) == "" && len(imgs) == 0 && len(mentions) == 0 {
		return
	}
	nowMs := time.Now().UnixMilli()
	cid := strings.TrimSpace(clientUserMsgID)
	psID := "pending_steer_" + cid
	if cid == "" {
		psID = fmt.Sprintf("pending_steer_%d", time.Now().UnixNano())
	}
	ps := TurnItemSnapshot{
		ID:                 psID,
		Type:               "userMessage",
		ClientSubmissionID: cid,
		Status:             "pending_steer",
		CreatedAtMs:        nowMs,
		Text:               text,
		TextBytes:          int64(len(text)),
		Images:             imgs,
		Mentions:           mentions,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.findTurnStateLocked(tid, tID)
	if at == nil || isTurnStatusTerminal(at.status) {
		return
	}
	added := at.addPendingSteerLocked(ps)
	reconciled := at.reconcilePendingSteersLocked()
	if !added && !reconciled {
		return
	}
	at.lastActivityAtMs = nowMs
	snap := at.snapshot()
	s.broadcastImmediateLocked(WSEvent{
		Type:     "turn_updated",
		TS:       nowMs,
		ThreadID: tid,
		TurnID:   tID,
		ItemID:   ps.ID,
		Turn:     &snap,
	})
}

func (at *activeTurnState) compactForRecentCacheLocked() int {
	if at == nil {
		return 0
	}
	total := len(at.diff) + len(at.plan) + len(at.errRaw) + len(at.tokenUsage)
	for _, it := range at.itemsByID {
		if it == nil {
			continue
		}
		it.releaseStreamingBuffersLocked()
		total += it.approxRetainedBytesLocked()
	}
	return total
}

type approvalRecord struct {
	pub               PendingApproval
	baseSlot          string
	approvalRev       uint64
	connEpoch         uint64
	fingerprint       string
	rpcIDKey          string
	casState          ApprovalCASState
	superseded        bool
	wireSent          bool
	disconnected      bool
	reconnectObserved bool
	submittedConn     *rpcConn
	resolvedAt        time.Time
}

// ApprovalSubmitExpectation carries optional client-observed revision bindings checked atomically before responding.
type ApprovalSubmitExpectation struct {
	ApprovalRev    uint64
	ConnEpoch      uint64
	RequestID      string
	ContentHash    string
	PreviewToken   string
	RequirePreview bool
}

func (e ApprovalSubmitExpectation) matchesIdentity(p *PendingApproval) bool {
	return e.ApprovalRev != 0 && e.ApprovalRev == p.ApprovalRev && e.ConnEpoch == p.ConnEpoch &&
		e.RequestID != "" && e.RequestID == p.RequestID && e.ContentHash != "" && e.ContentHash == p.ContentHash
}

func (e ApprovalSubmitExpectation) canReply(p *PendingApproval) bool {
	return !e.RequirePreview || (e.matchesIdentity(p) && e.PreviewToken != "" && e.PreviewToken == p.PreviewToken)
}

func (s *StateStore) ApprovalPreview(key string, e ApprovalSubmitExpectation) (*PendingApproval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.approvalsByKey[key]
	if rec == nil {
		return nil, ErrApprovalNotFound
	}
	if rec.superseded || rec.disconnected || rec.casState != ApprovalPending || rec.connEpoch != s.connEpoch ||
		!e.matchesIdentity(&rec.pub) || s.isTurnTerminalLocked(rec.pub.ThreadID, rec.pub.TurnID) ||
		s.approvalsByRPCID[rec.rpcIDKey] != key {
		return nil, ErrApprovalStale
	}
	cp := rec.pub
	return &cp, nil
}

type inFlightTurnWrite struct {
	id           uint64
	connEpoch    uint64
	threadID     string
	submissionID string
	knownBefore  uint64
}

// ApprovalSubmitResult reports the two-phase approval submission state.
type ApprovalSubmitResult struct {
	Status           string
	AlreadySubmitted bool
	AlreadyResolved  bool
}

type deltaBatchKey struct {
	threadID  string
	turnID    string
	itemID    string
	deltaKind string
	index     int
}

type pendingDeltaBatch struct {
	key          deltaBatchKey
	ev           WSEvent
	buf          []byte
	encodedBytes int
	cmdBuf       *boundedOutputBuffer
}

func isCommandLikeDeltaKind(kind string) bool {
	return kind == "commandOutput" || kind == "fileChangeOutput"
}

func newPendingDeltaBatch(k deltaBatchKey, ev WSEvent) pendingDeltaBatch {
	baseEv := ev
	baseEv.Delta = ""
	if isCommandLikeDeltaKind(ev.DeltaKind) {
		cb := newBoundedCommandBuffer()
		cb.Append(ev.Delta)
		if cb.truncated {
			baseEv.Truncated = true
		}
		return pendingDeltaBatch{
			key:    k,
			ev:     baseEv,
			cmdBuf: cb,
		}
	}
	buf := make([]byte, 0, max(len(ev.Delta)*2, 64))
	buf = append(buf, ev.Delta...)
	return pendingDeltaBatch{
		key:          k,
		ev:           baseEv,
		buf:          buf,
		encodedBytes: exactJSONStringEncodedLen(ev.Delta),
	}
}

func (b *pendingDeltaBatch) appendEvent(ev WSEvent) {
	if b.cmdBuf != nil {
		b.cmdBuf.Append(ev.Delta)
		if b.cmdBuf.truncated {
			b.ev.Truncated = true
		}
	} else {
		b.buf = append(b.buf, ev.Delta...)
		b.encodedBytes += exactJSONStringEncodedLen(ev.Delta)
	}
	b.ev.TS = ev.TS
	b.ev.Seq = ev.Seq
	if ev.HasOffsets {
		b.ev.EndOffset = ev.EndOffset
		b.ev.HasOffsets = true
	}
	if ev.Truncated {
		b.ev.Truncated = true
	}
}

func (b *pendingDeltaBatch) approxBytes() int {
	hdr := 128 + len(b.ev.ThreadID) + len(b.ev.TurnID) + len(b.ev.ItemID)
	if b.cmdBuf != nil {
		return exactJSONStringEncodedLen(string(b.cmdBuf.head)) + exactJSONStringEncodedLen(string(b.cmdBuf.tail)) + hdr
	}
	return max(b.encodedBytes, len(b.buf)) + hdr
}

func (b *pendingDeltaBatch) materialize() WSEvent {
	ev := b.ev
	if b.cmdBuf != nil {
		txt, trunc := b.cmdBuf.String()
		ev.Delta = txt
		if trunc {
			ev.Truncated = true
		}
		return ev
	}
	ev.Delta = string(b.buf)
	return ev
}

// exactJSONStringEncodedLen computes the exact byte count produced by encoding/json for s (excluding surrounding quotes),
// accounting for HTML escaping (<, >, & -> \u003c etc.), control escapes, quotes, backslashes, and U+2028/U+2029.
func exactJSONStringEncodedLen(s string) int {
	if s == "" {
		return 0
	}
	n := len(s)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\' || c == '\b' || c == '\f' || c == '\n' || c == '\r' || c == '\t':
			n++
		case c < 0x20 || c == '<' || c == '>' || c == '&':
			n += 5 // 1 byte -> \u00XX (6 bytes)
		case c == 0xe2 && i+2 < len(s) && s[i+1] == 0x80 && (s[i+2] == 0xa8 || s[i+2] == 0xa9):
			n += 3 // 3 bytes -> \u2028 or \u2029 (6 bytes)
		}
	}
	return n
}

func exactJSONRawEncodedLen(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	n := len(raw)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '<' || c == '>' || c == '&' {
			n += 5
		} else if c == 0xe2 && i+2 < len(raw) && raw[i+1] == 0x80 && (raw[i+2] == 0xa8 || raw[i+2] == 0xa9) {
			n += 3
		}
	}
	return n
}

func runeJSONEncodedLen(r rune, width int) int {
	if r == utf8.RuneError && width == 1 {
		return 6 // invalid UTF-8 byte -> \ufffd
	}
	switch r {
	case '"', '\\', '\b', '\f', '\n', '\r', '\t':
		return 2
	case '<', '>', '&', '\u2028', '\u2029':
		return 6
	}
	if r < 0x20 {
		return 6
	}
	return width
}

func truncateUTF8PrefixByJSONBytes(s string, maxJSONBytes int) string {
	if maxJSONBytes <= 0 || s == "" {
		return ""
	}
	if exactJSONStringEncodedLen(s) <= maxJSONBytes {
		return s
	}
	used := 0
	i := 0
	for i < len(s) {
		r, w := utf8.DecodeRuneInString(s[i:])
		cost := runeJSONEncodedLen(r, w)
		if used+cost > maxJSONBytes {
			break
		}
		used += cost
		i += w
	}
	return s[:i]
}

func truncateUTF8SuffixByJSONBytes(s string, maxJSONBytes int) string {
	if maxJSONBytes <= 0 || s == "" {
		return ""
	}
	if exactJSONStringEncodedLen(s) <= maxJSONBytes {
		return s
	}
	used := 0
	i := len(s)
	for i > 0 {
		r, w := utf8.DecodeLastRuneInString(s[:i])
		cost := runeJSONEncodedLen(r, w)
		if used+cost > maxJSONBytes {
			break
		}
		used += cost
		i -= w
	}
	return s[i:]
}

func boundUTF8HeadTailByJSONBytes(src string, headJSONMax, tailJSONMax int, marker string) (string, bool) {
	if exactJSONStringEncodedLen(src) <= headJSONMax+tailJSONMax {
		return src, false
	}
	head := truncateUTF8PrefixByJSONBytes(src, headJSONMax)
	tail := truncateUTF8SuffixByJSONBytes(src[len(head):], tailJSONMax)
	out := make([]byte, 0, len(head)+len(marker)+len(tail))
	out = append(out, head...)
	out = append(out, marker...)
	out = append(out, tail...)
	return string(out), true
}

func turnItemApproxJSONBytes(it *TurnItemSnapshot) int {
	if it == nil {
		return 0
	}
	n := 160 + len(it.ID) + len(it.Type) + len(it.ClientSubmissionID) + len(it.Phase) +
		exactJSONStringEncodedLen(it.Text) +
		exactJSONStringEncodedLen(it.AggregatedOutput) +
		exactJSONStringEncodedLen(it.Command) +
		exactJSONStringEncodedLen(it.Cwd) +
		exactJSONRawEncodedLen(it.Changes) + exactJSONRawEncodedLen(it.Raw)
	for _, act := range it.CommandActions {
		n += 64 + exactJSONStringEncodedLen(act.Type) + exactJSONStringEncodedLen(act.Command) +
			exactJSONStringEncodedLen(act.Name) + exactJSONStringEncodedLen(act.Path) + exactJSONStringEncodedLen(act.Query)
	}
	for _, img := range it.Images {
		n += 8 + exactJSONStringEncodedLen(img)
	}
	for _, m := range it.Mentions {
		n += 36 + exactJSONStringEncodedLen(m.Type) + exactJSONStringEncodedLen(m.Name) + exactJSONStringEncodedLen(m.Path)
	}
	for _, sm := range it.Summary {
		n += 8 + exactJSONStringEncodedLen(sm)
	}
	for _, ct := range it.Content {
		n += 8 + exactJSONStringEncodedLen(ct)
	}
	return n
}

func pendingApprovalApproxBytes(pa *PendingApproval) int {
	if pa == nil {
		return 0
	}
	n := 448 + exactJSONStringEncodedLen(pa.ApprovalKey) + exactJSONStringEncodedLen(pa.ThreadID) + exactJSONStringEncodedLen(pa.TurnID) + exactJSONStringEncodedLen(pa.ItemID) +
		exactJSONStringEncodedLen(pa.CascadeID) + exactJSONStringEncodedLen(pa.RequestID) + len(pa.ContentHash) + len(pa.PreviewToken) +
		len(pa.Method) + len(pa.Kind) + exactJSONRawEncodedLen(pa.RPCID) +
		exactJSONStringEncodedLen(pa.Command) +
		exactJSONStringEncodedLen(pa.Cwd) +
		exactJSONStringEncodedLen(pa.GrantRoot) +
		exactJSONStringEncodedLen(pa.Reason) +
		exactJSONRawEncodedLen(pa.Questions)
	if pa.Preview != nil {
		n += exactJSONStringEncodedLen(pa.Preview.DiffPreview) +
			exactJSONStringEncodedLen(pa.Preview.DisplayPath) +
			exactJSONStringEncodedLen(pa.Preview.Cwd) + 160
	}
	return n
}

func wsEventApproxBytes(ev WSEvent) int {
	n := 192 + exactJSONStringEncodedLen(ev.Delta) + len(ev.ThreadID) + len(ev.TurnID) + len(ev.ItemID) + len(ev.ApprovalKey)
	if ev.Turn != nil {
		n += 128 + exactJSONStringEncodedLen(ev.Turn.Diff) + exactJSONRawEncodedLen(ev.Turn.Plan) + exactJSONRawEncodedLen(ev.Turn.Error) + exactJSONRawEncodedLen(ev.Turn.TokenUsage)
		for i := range ev.Turn.Items {
			n += turnItemApproxJSONBytes(&ev.Turn.Items[i])
		}
		for i := range ev.Turn.PendingSteers {
			n += turnItemApproxJSONBytes(&ev.Turn.PendingSteers[i])
		}
	}
	if ev.Approval != nil {
		n += pendingApprovalApproxBytes(ev.Approval)
	}
	for _, pa := range ev.PendingApprovals {
		n += pendingApprovalApproxBytes(pa)
	}
	if ev.Status != nil {
		n += 512 + exactJSONStringEncodedLen(ev.Status.Summary)
		if ev.Status.RateLimits != nil {
			n += exactJSONRawEncodedLen(ev.Status.RateLimits.RateLimits) + exactJSONRawEncodedLen(ev.Status.RateLimits.RateLimitsByLimitID)
		}
		if ev.Status.Account != nil {
			raw, _ := json.Marshal(ev.Status.Account)
			n += len(raw)
		}
	}
	return n
}

type wsSubscriber struct {
	mu              sync.Mutex
	immediateCh     chan WSEvent
	immediateBytes  int
	trailingDeltas  []pendingDeltaBatch
	scratch         []WSEvent
	wakeImmediateCh chan struct{}
	wakeDeltaCh     chan struct{}
}

type alertTaskKind uint8

const (
	alertTaskNotify alertTaskKind = iota + 1
	alertTaskDismiss
)

type alertTask struct {
	kind        alertTaskKind
	alertKind   string
	rawThreadID string
	threadTitle string
	summary     string
	stepCount   int
	isHighRisk  bool
	dedupKey    string
	approvalKey string
	approvalRev uint64
	rpcIDKey    string
}

// alertLifecycle isolates each StartAlerts() worker generation so a blocked callback from an older
// lifecycle can never consume tasks or dismiss approvals belonging to a restarted lifecycle (C05).
type alertLifecycle struct {
	mu           sync.Mutex
	ctx          context.Context
	cancel       context.CancelFunc
	wakeCh       chan struct{}
	doneCh       chan struct{}
	progressCh   chan struct{}
	queue        []alertTask
	enqueuedSeq  uint64
	completedSeq uint64
	closed       bool
}

func newAlertLifecycle() *alertLifecycle {
	ctx, cancel := context.WithCancel(context.Background())
	return &alertLifecycle{
		ctx:        ctx,
		cancel:     cancel,
		wakeCh:     make(chan struct{}, 1),
		doneCh:     make(chan struct{}),
		progressCh: make(chan struct{}),
	}
}

// StateCallbacks wires in-memory Codex state transitions to PowerGuard, Notifier, and Upgrade draining.
type StateCallbacks struct {
	OnActivityChange    func(active bool)
	OnAlert             func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool)
	OnAlertDedup        func(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string)
	OnDismissApproval   func(rawThreadID, approvalKey string)
	OnStatusChanged     func()
	OnAllTurnsIdle      func()
	OnNewThread         func(threadID string)
	OnThreadsDirty      func()
	CheckSubagentThread func(threadID string) bool
}

const maxKnownTurnThreadBuckets = 4096

var emptyKnownTurnsSnapshot = map[string]bool{}

type threadKnownTurnsBucket struct {
	firstSeenSeq   map[string]uint64 // turnID -> global monotonic first-seen sequence
	immutableSnap  map[string]bool   // COW read-only snapshot; nil when dirty
	lastTouchedSeq uint64
	order          []string
	oldest         int
	// A compact, conservative membership filter protects old IDs after exact
	// eviction. A collision only causes an unknown receipt, never false success.
	evicted []uint64
	seed    maphash.Seed
}

func (b *threadKnownTurnsBucket) evictedID(id string, record bool) bool {
	if len(b.evicted) == 0 {
		if !record {
			return false
		}
		b.evicted = make([]uint64, maxKnownTurnsPerThread/4)
		b.seed = maphash.MakeSeed()
	}
	h := maphash.String(b.seed, id)
	hit := true
	for i := 0; i < 3; i++ {
		idx := h % uint64(len(b.evicted))
		mask := uint64(1) << (h >> 16 & 63)
		if b.evicted[idx]&mask == 0 {
			hit = false
		}
		if record {
			b.evicted[idx] |= mask
		}
		h = (h << 21) | (h >> 43)
	}
	return hit
}

// StateStore maintains the concurrent in-memory mirror of active turns, loaded threads,
// CAS approval requests, and non-blocking WebSocket subscribers.
type StateStore struct {
	mu                      sync.Mutex
	connEpoch               uint64
	eventSeq                uint64
	lastSnapshotSeq         uint64
	lastStatus              *StatusSnapshot
	activityCalibrated      bool
	rotationReserved        bool
	loadedThreads           map[string]bool
	threadsWaitingApproval  map[string]bool
	subagentThreads         map[string]bool            // childThreadID -> true (delegated subagent; never push done/error alerts)
	subagentParent          map[string]string          // childThreadID -> parentThreadID when known
	activeSubagentsByParent map[string]map[string]bool // parentThreadID -> set of currently active childThreadIDs
	topLevelThreads         map[string]bool            // confirmed user-facing top-level threadID -> true
	threadTitles            map[string]string
	threadCwds              map[string]string
	threadModels            map[string]string
	threadEfforts           map[string]string
	threadTurnGen           map[string]uint64                  // threadID -> monotonic primary active-turn generation (C03)
	turnStartSeq            map[string]uint64                  // threadID+":"+turnID -> monotonic turn start sequence (C03)
	nextTurnStartSeq        uint64                             // global monotonic counter for turnStartSeq
	knownTurnsByThread      map[string]*threadKnownTurnsBucket // threadID -> per-thread known turn bucket with COW snapshot (F11)
	nextKnownTurnSeq        uint64                             // monotonic sequence for per-thread turn firstSeenSeq watermarks (F11)
	activeTurns             map[string]*activeTurnState        // threadID -> primary active turn
	openTurns               map[string]*activeTurnState        // threadID+":"+turnID -> all non-terminal open turns (including older overlapped turns)
	recentTurns             map[string]*activeTurnState        // threadID+":"+turnID -> short-lived bounded completed turn cache
	recentTurnOrder         []string
	completedTurns          map[string]terminalTurnMeta // threadID+":"+turnID -> lightweight irreversible terminal metadata (max 1024)
	completedOrder          []string
	threadLastTerminalAtMs  map[string]int64 // threadID -> last real turn/completed timestamp (guards stale active list cache)
	alertedTurns            map[string]bool  // threadID+":"+turnID -> whether a terminal alert has already been emitted
	alertedOrder            []string
	approvalsByKey          map[string]*approvalRecord // approvalKey -> record
	approvalsByRPCID        map[string]string          // normalized rpcID -> approvalKey
	approvalSlotRev         map[string]uint64          // baseSlot -> monotonic revision (F01)
	activeApprovalBySlot    map[string]string          // baseSlot -> current active approvalKey (F01)
	resolvedApprovalOrder   []string
	nextWritePermitID       uint64
	inFlightTurnWrites      map[uint64]inFlightTurnWrite // permitID -> in-flight turn/start write (F08)
	uncertainTurnWrites     map[uint64]inFlightTurnWrite
	subs                    map[*wsSubscriber]struct{}
	lastActiveSignal        bool
	cb                      StateCallbacks

	alertGenMu        sync.Mutex
	alertGen          *alertLifecycle
	inFlightApprovals map[string]*inFlightApprovalState // rawThreadID+"\x00"+approvalKey -> cross-gen in-flight notify state (C05)
	alertDropped      atomic.Uint64
}

type inFlightApprovalState struct {
	inFlightCount  int
	pendingDismiss bool
}

func NewStateStore(cb StateCallbacks) *StateStore {
	// Stay within Number.MAX_SAFE_INTEGER in web clients while preventing a
	// restarted gateway from reusing the previous process's connection epoch.
	var seed [8]byte
	rand.Read(seed[:])
	s := &StateStore{
		connEpoch:               1 + (binary.LittleEndian.Uint64(seed[:]) & ((1 << 48) - 1)),
		loadedThreads:           make(map[string]bool),
		threadsWaitingApproval:  make(map[string]bool),
		subagentThreads:         make(map[string]bool),
		subagentParent:          make(map[string]string),
		activeSubagentsByParent: make(map[string]map[string]bool),
		topLevelThreads:         make(map[string]bool),
		threadTitles:            make(map[string]string),
		threadCwds:              make(map[string]string),
		threadModels:            make(map[string]string),
		threadEfforts:           make(map[string]string),
		threadTurnGen:           make(map[string]uint64),
		turnStartSeq:            make(map[string]uint64),
		knownTurnsByThread:      make(map[string]*threadKnownTurnsBucket),
		activeTurns:             make(map[string]*activeTurnState),
		openTurns:               make(map[string]*activeTurnState),
		recentTurns:             make(map[string]*activeTurnState),
		completedTurns:          make(map[string]terminalTurnMeta),
		threadLastTerminalAtMs:  make(map[string]int64),
		alertedTurns:            make(map[string]bool),
		approvalsByKey:          make(map[string]*approvalRecord),
		approvalsByRPCID:        make(map[string]string),
		approvalSlotRev:         make(map[string]uint64),
		activeApprovalBySlot:    make(map[string]string),
		inFlightTurnWrites:      make(map[uint64]inFlightTurnWrite),
		subs:                    make(map[*wsSubscriber]struct{}),
		cb:                      cb,
		inFlightApprovals:       make(map[string]*inFlightApprovalState),
	}
	if s.hasAlertCallback() || cb.OnDismissApproval != nil {
		s.StartAlerts()
	}
	return s
}

func (s *StateStore) hasAlertCallback() bool {
	return s != nil && (s.cb.OnAlert != nil || s.cb.OnAlertDedup != nil)
}

// CurrentConnEpoch returns the active transport connection generation epoch.
func (s *StateStore) CurrentConnEpoch() uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	ep := s.connEpoch
	s.mu.Unlock()
	return ep
}

// AdvanceConnEpoch increments and returns a new transport connection generation epoch.
func (s *StateStore) AdvanceConnEpoch() uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	s.connEpoch++
	s.rotationReserved = false
	ep := s.connEpoch
	s.mu.Unlock()
	return ep
}

// StartAlerts launches a fresh isolated alert worker lifecycle if none is active.
func (s *StateStore) StartAlerts() {
	if s == nil || (!s.hasAlertCallback() && s.cb.OnDismissApproval == nil) {
		return
	}
	s.alertGenMu.Lock()
	if s.alertGen != nil {
		s.alertGen.mu.Lock()
		alive := !s.alertGen.closed
		s.alertGen.mu.Unlock()
		if alive {
			s.alertGenMu.Unlock()
			return
		}
	}
	gen := newAlertLifecycle()
	readyCh := make(chan struct{})
	s.alertGen = gen
	go s.runAlertWorker(gen, readyCh)
	s.alertGenMu.Unlock()
	<-readyCh
}

// Close stops the current alert worker lifecycle and detaches its queue so any slow in-flight
// callback on the old worker exits cleanly upon return without touching a subsequent StartAlerts() queue.
func (s *StateStore) Close() {
	if s == nil {
		return
	}
	s.alertGenMu.Lock()
	gen := s.alertGen
	s.alertGen = nil
	if gen == nil {
		s.alertGenMu.Unlock()
		return
	}
	gen.mu.Lock()
	gen.closed = true
	gen.queue = nil
	gen.completedSeq = gen.enqueuedSeq
	if gen.progressCh != nil {
		close(gen.progressCh)
		gen.progressCh = make(chan struct{})
	}
	gen.cancel()
	doneCh := gen.doneCh
	gen.mu.Unlock()
	s.alertGenMu.Unlock()

	timer := time.NewTimer(150 * time.Millisecond)
	select {
	case <-doneCh:
	case <-timer.C:
	}
	timer.Stop()
}

// DroppedAlertCount returns the number of alert tasks evicted due to bounded queue saturation.
func (s *StateStore) DroppedAlertCount() uint64 {
	if s == nil {
		return 0
	}
	return s.alertDropped.Load()
}

// FlushAlerts waits until all alert tasks enqueued in the active lifecycle up to this call have completed.
func (s *StateStore) FlushAlerts(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.alertGenMu.Lock()
	gen := s.alertGen
	s.alertGenMu.Unlock()
	if gen == nil {
		return nil
	}

	gen.mu.Lock()
	target := gen.enqueuedSeq
	gen.mu.Unlock()

	for {
		gen.mu.Lock()
		done := gen.closed || gen.completedSeq >= target
		prog := gen.progressCh
		gen.mu.Unlock()
		if done {
			return nil
		}
		select {
		case <-prog:
		case <-gen.doneCh:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *StateStore) enqueueAlert(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool) {
	s.enqueueAlertWithDedup(kind, rawThreadID, threadTitle, summary, stepCount, isHighRisk, "")
}

func (s *StateStore) enqueueAlertWithDedup(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey string) {
	s.enqueueApprovalAlertWithDedup(kind, rawThreadID, threadTitle, summary, stepCount, isHighRisk, dedupKey, "")
}

func (s *StateStore) enqueueApprovalAlertWithDedup(kind, rawThreadID, threadTitle, summary string, stepCount int, isHighRisk bool, dedupKey, approvalKey string) {
	s.enqueueApprovalAlertWithDedupRev(kind, rawThreadID, threadTitle, summary, stepCount, isHighRisk, dedupKey, approvalKey, 0, "")
}

func (s *StateStore) enqueueApprovalAlertWithDedupRev(
	kind, rawThreadID, threadTitle, summary string,
	stepCount int,
	isHighRisk bool,
	dedupKey, approvalKey string,
	approvalRev uint64,
	rpcIDKey string,
) {
	if !s.hasAlertCallback() || rawThreadID == "" {
		return
	}
	s.enqueueAlertTask(alertTask{
		kind:        alertTaskNotify,
		alertKind:   kind,
		rawThreadID: rawThreadID,
		threadTitle: threadTitle,
		summary:     summary,
		stepCount:   stepCount,
		isHighRisk:  isHighRisk,
		dedupKey:    dedupKey,
		approvalKey: approvalKey,
		approvalRev: approvalRev,
		rpcIDKey:    rpcIDKey,
	})
}

func (s *StateStore) clearPendingApprovalDismiss(rawThreadID, approvalKey string) {
	if s == nil || rawThreadID == "" || approvalKey == "" {
		return
	}
	inflightKey := rawThreadID + "\x00" + approvalKey
	s.alertGenMu.Lock()
	if st := s.inFlightApprovals[inflightKey]; st != nil {
		st.pendingDismiss = false
	}
	s.alertGenMu.Unlock()
}

func (s *StateStore) isApprovalCurrentlyActive(approvalKey string) bool {
	if s == nil || approvalKey == "" {
		return false
	}
	s.mu.Lock()
	rec := s.approvalsByKey[approvalKey]
	active := rec != nil && rec.casState != ApprovalResolved
	s.mu.Unlock()
	return active
}

func (s *StateStore) isApprovalAlertStillPending(approvalKey string, approvalRev uint64, rpcIDKey string) bool {
	if s == nil || approvalKey == "" {
		return false
	}
	s.mu.Lock()
	rec := s.approvalsByKey[approvalKey]
	stillPending := rec != nil &&
		!rec.superseded &&
		rec.casState != ApprovalResolved &&
		(approvalRev == 0 || rec.approvalRev == approvalRev) &&
		(rpcIDKey == "" || rec.rpcIDKey == "" || rec.rpcIDKey == rpcIDKey)
	s.mu.Unlock()
	return stillPending
}

func (s *StateStore) enqueueDismissApproval(rawThreadID, approvalKey string) {
	if s == nil || s.cb.OnDismissApproval == nil || rawThreadID == "" {
		return
	}
	s.enqueueAlertTask(alertTask{
		kind:        alertTaskDismiss,
		rawThreadID: rawThreadID,
		approvalKey: approvalKey,
	})
}

func (s *StateStore) enqueueAlertTask(task alertTask) {
	s.alertGenMu.Lock()
	gen := s.alertGen
	s.alertGenMu.Unlock()
	if gen == nil {
		return
	}

	gen.mu.Lock()
	if gen.closed {
		gen.mu.Unlock()
		return
	}
	wasIdle := len(gen.queue) == 0 && gen.completedSeq == gen.enqueuedSeq
	if len(gen.queue) >= maxAlertQueueSize {
		gen.queue[0] = alertTask{}
		gen.queue = gen.queue[1:]
		if cap(gen.queue) > maxAlertQueueSize*2 {
			cp := make([]alertTask, len(gen.queue), maxAlertQueueSize)
			copy(cp, gen.queue)
			gen.queue = cp
		}
		s.alertDropped.Add(1)
		gen.completedSeq++
	}
	gen.queue = append(gen.queue, task)
	gen.enqueuedSeq++
	prog := gen.progressCh
	select {
	case gen.wakeCh <- struct{}{}:
	default:
	}
	gen.mu.Unlock()

	if wasIdle && prog != nil {
		timer := time.NewTimer(fastAlertConfirmWindow)
		select {
		case <-prog:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (s *StateStore) runAlertWorker(gen *alertLifecycle, readyCh chan struct{}) {
	defer close(gen.doneCh)
	close(readyCh)

	for {
		gen.mu.Lock()
		if gen.closed || gen.ctx.Err() != nil {
			gen.mu.Unlock()
			return
		}
		if len(gen.queue) > 0 {
			task := gen.queue[0]
			gen.queue[0] = alertTask{}
			gen.queue = gen.queue[1:]
			if len(gen.queue) == 0 {
				gen.queue = nil
			}
			gen.mu.Unlock()

			switch task.kind {
			case alertTaskNotify:
				if task.approvalKey != "" {
					if !s.isApprovalAlertStillPending(task.approvalKey, task.approvalRev, task.rpcIDKey) {
						break
					}
					inflightKey := task.rawThreadID + "\x00" + task.approvalKey
					s.alertGenMu.Lock()
					if s.alertGen != gen || gen.ctx.Err() != nil {
						s.alertGenMu.Unlock()
						return
					}
					if s.inFlightApprovals == nil {
						s.inFlightApprovals = make(map[string]*inFlightApprovalState)
					}
					st := s.inFlightApprovals[inflightKey]
					if st == nil {
						st = &inFlightApprovalState{}
						s.inFlightApprovals[inflightKey] = st
					}
					st.inFlightCount++
					s.alertGenMu.Unlock()

					func() {
						notified := false
						defer func() {
							stillActive := s.isApprovalCurrentlyActive(task.approvalKey)
							s.alertGenMu.Lock()
							fireDismiss := false
							if cur := s.inFlightApprovals[inflightKey]; cur != nil {
								cur.inFlightCount--
								if cur.inFlightCount <= 0 {
									fireDismiss = notified && cur.pendingDismiss && !stillActive
									delete(s.inFlightApprovals, inflightKey)
								}
							}
							s.alertGenMu.Unlock()
							if fireDismiss && s.cb.OnDismissApproval != nil {
								s.cb.OnDismissApproval(task.rawThreadID, task.approvalKey)
							}
						}()
						if !s.isApprovalAlertStillPending(task.approvalKey, task.approvalRev, task.rpcIDKey) {
							return
						}
						notified = true
						if s.cb.OnAlertDedup != nil {
							s.cb.OnAlertDedup(task.alertKind, task.rawThreadID, task.threadTitle, task.summary, task.stepCount, task.isHighRisk, task.dedupKey)
						}
						if s.cb.OnAlert != nil {
							s.cb.OnAlert(task.alertKind, task.rawThreadID, task.threadTitle, task.summary, task.stepCount, task.isHighRisk)
						}
					}()
				} else {
					s.alertGenMu.Lock()
					alive := s.alertGen == gen && gen.ctx.Err() == nil
					s.alertGenMu.Unlock()
					if !alive {
						return
					}
					if s.IsSubagentThread(task.rawThreadID) {
						break
					}
					if !s.IsKnownTopLevelThread(task.rawThreadID) && s.cb.CheckSubagentThread != nil {
						if s.cb.CheckSubagentThread(task.rawThreadID) {
							s.MarkSubagentThread(task.rawThreadID, "")
							break
						}
						s.MarkTopLevelThread(task.rawThreadID)
					}
					if s.cb.OnAlertDedup != nil {
						s.cb.OnAlertDedup(task.alertKind, task.rawThreadID, task.threadTitle, task.summary, task.stepCount, task.isHighRisk, task.dedupKey)
					}
					if s.cb.OnAlert != nil {
						s.cb.OnAlert(task.alertKind, task.rawThreadID, task.threadTitle, task.summary, task.stepCount, task.isHighRisk)
					}
				}
			case alertTaskDismiss:
				deferred := false
				if task.approvalKey != "" {
					inflightKey := task.rawThreadID + "\x00" + task.approvalKey
					s.alertGenMu.Lock()
					if st := s.inFlightApprovals[inflightKey]; st != nil && st.inFlightCount > 0 {
						st.pendingDismiss = true
						deferred = true
					}
					s.alertGenMu.Unlock()
				}
				if !deferred && s.cb.OnDismissApproval != nil {
					s.cb.OnDismissApproval(task.rawThreadID, task.approvalKey)
				}
			}

			gen.mu.Lock()
			if gen.closed {
				gen.mu.Unlock()
				return
			}
			if gen.completedSeq < gen.enqueuedSeq {
				gen.completedSeq++
			}
			if gen.progressCh != nil {
				close(gen.progressCh)
			}
			gen.progressCh = make(chan struct{})
			gen.mu.Unlock()
			continue
		}
		gen.mu.Unlock()

		select {
		case <-gen.ctx.Done():
			return
		case <-gen.wakeCh:
		}
	}
}

func (s *StateStore) openTurnCountLocked() int {
	n := len(s.openTurns)
	for _, at := range s.activeTurns {
		if at == nil {
			continue
		}
		if at.turnID == "" {
			n++
		} else if _, inOpen := s.openTurns[at.threadID+":"+at.turnID]; !inOpen {
			n++
		}
	}
	return n
}

func (s *StateStore) hasOpenTurnForThreadLocked(tid string) bool {
	if s.activeTurns[tid] != nil {
		return true
	}
	prefix := tid + ":"
	for k := range s.openTurns {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// Counts returns (activeTurns, pendingApprovals, loadedThreads).
func (s *StateStore) Counts() (int, int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.openTurnCountLocked(), s.pendingCountLocked(), len(s.loadedThreads)
}

// IsActivityCalibrated reports whether in-flight daemon turns have been calibrated for the current connection.
func (s *StateStore) IsActivityCalibrated() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activityCalibrated
}

// MarkActivityCalibrated marks the current daemon session's active turn state as calibrated.
func (s *StateStore) MarkActivityCalibrated() {
	s.SetActivityCalibrated(true)
}

// SetActivityCalibrated sets whether the current daemon connection has completed authoritative turn calibration.
func (s *StateStore) SetActivityCalibrated(calibrated bool) {
	s.mu.Lock()
	s.activityCalibrated = calibrated
	s.mu.Unlock()
}

type calibrationBoundary struct {
	epoch, writeSeq uint64
	uncertain       []inFlightTurnWrite
}

func (s *StateStore) calibrationBoundary() calibrationBoundary {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := calibrationBoundary{epoch: s.connEpoch, writeSeq: s.nextWritePermitID}
	for _, w := range s.uncertainTurnWrites {
		b.uncertain = append(b.uncertain, w)
	}
	return b
}

// Commit only evidence obtained after the last potentially dispatched start.
// A newer unknown result (even one already out of flight) invalidates the scan.
func (s *StateStore) commitCalibration(b calibrationBoundary, waiting map[string]bool, confirmed map[uint64]bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.connEpoch != b.epoch || s.nextWritePermitID != b.writeSeq || len(s.inFlightTurnWrites) != 0 {
		return false
	}
	for id := range confirmed {
		delete(s.uncertainTurnWrites, id)
	}
	s.threadsWaitingApproval = waiting
	s.activityCalibrated = len(s.uncertainTurnWrites) == 0
	return s.activityCalibrated
}

// BeginInFlightTurnWrite registers an admitted turn/start write on the current connection epoch before wire transmission (F08).
func (s *StateStore) BeginInFlightTurnWrite(threadID, submissionID string) uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	if s.rotationReserved {
		s.mu.Unlock()
		return 0
	}
	s.nextWritePermitID++
	id := s.nextWritePermitID
	if s.inFlightTurnWrites == nil {
		s.inFlightTurnWrites = make(map[uint64]inFlightTurnWrite)
	}
	s.inFlightTurnWrites[id] = inFlightTurnWrite{
		id:           id,
		connEpoch:    s.connEpoch,
		threadID:     RawThreadID(threadID),
		submissionID: strings.TrimSpace(submissionID),
		knownBefore:  s.nextKnownTurnSeq,
	}
	actChanged, actVal, _ := s.syncActivitySignalLocked()
	s.mu.Unlock()
	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	return id
}

// EndInFlightTurnWrite releases an in-flight turn/start write permit once a definite outcome is reached;
// when outcomeUnknown is true, rotation remains blocked until authoritative recalibration confirms idle state (F08).
func (s *StateStore) EndInFlightTurnWrite(permitID uint64, outcomeUnknown bool) {
	if s == nil || permitID == 0 {
		return
	}
	s.mu.Lock()
	w, ok := s.inFlightTurnWrites[permitID]
	delete(s.inFlightTurnWrites, permitID)
	if outcomeUnknown && ok && w.connEpoch == s.connEpoch {
		if s.uncertainTurnWrites == nil {
			s.uncertainTurnWrites = make(map[uint64]inFlightTurnWrite)
		}
		s.uncertainTurnWrites[permitID] = w
		s.activityCalibrated = false
	}
	actChanged, actVal, nowIdle := s.syncActivitySignalLocked()
	canRotateNow := nowIdle && s.canSafelyRotateDaemonLocked()
	s.mu.Unlock()
	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if canRotateNow && s.cb.OnAllTurnsIdle != nil {
		s.cb.OnAllTurnsIdle()
	}
}

// UniqueLiveTurnForSubmission returns a non-nil TurnSnapshot ONLY if exactly one non-pre-existing live/recent turn
// on threadID matches proofFn, preventing ambiguous duplicate submission IDs from falsely confirming (F08).
func (s *StateStore) UniqueLiveTurnForSubmission(
	threadID string,
	prevActiveTurnID string,
	knownBefore map[string]bool,
	proofFn func(TurnSnapshot) bool,
) *TurnSnapshot {
	return s.uniqueLiveTurnForSubmissionInternal(threadID, prevActiveTurnID, knownBefore, 0, proofFn)
}

// UniqueLiveTurnForSubmissionWithWatermark uses the monotonic per-thread KnownTurnSeq watermark
// so StartTurn recovery requires zero O(Turns) map allocations on the hot path (F11).
func (s *StateStore) UniqueLiveTurnForSubmissionWithWatermark(
	threadID string,
	prevActiveTurnID string,
	watermarkKnownTurnSeq uint64,
	proofFn func(TurnSnapshot) bool,
) *TurnSnapshot {
	return s.uniqueLiveTurnForSubmissionInternal(threadID, prevActiveTurnID, nil, watermarkKnownTurnSeq, proofFn)
}

func (s *StateStore) uniqueLiveTurnForSubmissionInternal(
	threadID string,
	prevActiveTurnID string,
	knownBefore map[string]bool,
	watermarkKnownTurnSeq uint64,
	proofFn func(TurnSnapshot) bool,
) *TurnSnapshot {
	tid := RawThreadID(threadID)
	if s == nil || tid == "" || proofFn == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]TurnSnapshot)
	prefix := tid + ":"
	if at := s.activeTurns[tid]; at != nil && at.turnID != "" {
		seen[at.turnID] = at.snapshot()
	}
	for k, ot := range s.openTurns {
		if strings.HasPrefix(k, prefix) && ot != nil && ot.turnID != "" {
			if _, exists := seen[ot.turnID]; !exists {
				seen[ot.turnID] = ot.snapshot()
			}
		}
	}
	for k, rt := range s.recentTurns {
		if strings.HasPrefix(k, prefix) && rt != nil && rt.turnID != "" {
			if _, exists := seen[rt.turnID]; !exists {
				seen[rt.turnID] = rt.snapshot()
			}
		}
	}
	var matched *TurnSnapshot
	for id, snap := range seen {
		if !proofFn(snap) {
			continue
		}
		if id == prevActiveTurnID || (knownBefore != nil && knownBefore[id]) || s.wasTurnKnownBeforeSeqLocked(tid, id, watermarkKnownTurnSeq) {
			return nil
		}
		if matched != nil {
			return nil
		}
		cp := snap
		matched = &cp
	}
	return matched
}

// SetThreadsWaitingOnApproval updates the set of loaded threads whose daemon status indicates waitingOnApproval.
func (s *StateStore) SetThreadsWaitingOnApproval(waiting map[string]bool) {
	s.mu.Lock()
	next := make(map[string]bool, len(waiting))
	for k, v := range waiting {
		if v {
			if clean := RawThreadID(k); clean != "" {
				next[clean] = true
			}
		}
	}
	s.threadsWaitingApproval = next
	s.mu.Unlock()
}

func (s *StateStore) canSafelyRotateDaemonLocked() bool {
	return !s.rotationReserved && s.activityCalibrated &&
		len(s.uncertainTurnWrites) == 0 &&
		len(s.inFlightTurnWrites) == 0 &&
		s.openTurnCountLocked() == 0 &&
		s.pendingCountLocked() == 0 &&
		len(s.threadsWaitingApproval) == 0
}

// Reserve only at the final restart decision. A concurrent turn/start either
// wins admission and prevents rotation, or retries on the next connection.
func (s *StateStore) reserveRotation(epoch uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if epoch != s.connEpoch || !s.canSafelyRotateDaemonLocked() {
		return false
	}
	s.rotationReserved = true
	return true
}

// CanSafelyRotateDaemon returns true only after reconnect calibration confirms zero active turns, in-flight writes, and approvals.
func (s *StateStore) CanSafelyRotateDaemon() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.canSafelyRotateDaemonLocked()
}

// HasActiveOrPendingWorkForThread reports whether threadID currently has any open/active turn or unresolved approval.
func (s *StateStore) HasActiveOrPendingWorkForThread(threadID string) bool {
	tid := RawThreadID(threadID)
	if tid == "" || s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hasOpenTurnForThreadLocked(tid) || s.threadsWaitingApproval[tid] {
		return true
	}
	for _, rec := range s.approvalsByKey {
		if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid {
			return true
		}
	}
	return false
}

const maxKnownTurnsPerThread = 262144

func (s *StateStore) hasProtectedThreadBucketLocked(tid string) bool {
	if s.activeTurns[tid] != nil || s.loadedThreads[tid] || s.threadsWaitingApproval[tid] {
		return true
	}
	for _, w := range s.uncertainTurnWrites {
		if w.threadID == tid {
			return true
		}
	}
	for _, w := range s.inFlightTurnWrites {
		if w.threadID == tid {
			return true
		}
	}
	prefix := tid + ":"
	for k := range s.openTurns {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	for _, rec := range s.approvalsByKey {
		if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid {
			return true
		}
	}
	return false
}

func (s *StateStore) evictOldKnownTurnBucketsLocked(keepTID string) {
	for len(s.knownTurnsByThread) > maxKnownTurnThreadBuckets {
		var victimTID string
		var victimSeq uint64
		for candTID, b := range s.knownTurnsByThread {
			if candTID == keepTID || s.hasProtectedThreadBucketLocked(candTID) {
				continue
			}
			seq := uint64(0)
			if b != nil {
				seq = b.lastTouchedSeq
			}
			if victimTID == "" || seq < victimSeq {
				victimTID = candTID
				victimSeq = seq
			}
		}
		if victimTID == "" {
			break
		}
		delete(s.knownTurnsByThread, victimTID)
	}
}

func (s *StateStore) ensureKnownTurnBucketLocked(tid string, sizeHint int) *threadKnownTurnsBucket {
	if s.knownTurnsByThread == nil {
		s.knownTurnsByThread = make(map[string]*threadKnownTurnsBucket)
	}
	b := s.knownTurnsByThread[tid]
	if b == nil {
		hint := min(max(sizeHint, 4), maxKnownTurnsPerThread)
		b = &threadKnownTurnsBucket{
			firstSeenSeq: make(map[string]uint64, hint),
		}
		s.knownTurnsByThread[tid] = b
		if len(s.knownTurnsByThread) > maxKnownTurnThreadBuckets {
			s.evictOldKnownTurnBucketsLocked(tid)
		}
	}
	return b
}

func (s *StateStore) recordKnownTurnLocked(tid, turnID string) uint64 {
	if tid == "" || turnID == "" || turnID == "history_truncated_notice" || turnID == "history_paginated_notice" {
		return 0
	}
	b := s.ensureKnownTurnBucketLocked(tid, 4)
	if seq, ok := b.firstSeenSeq[turnID]; ok {
		return seq
	}
	if len(b.order) >= maxKnownTurnsPerThread {
		victim := b.order[b.oldest]
		b.evictedID(victim, true)
		delete(b.firstSeenSeq, victim)
		b.order[b.oldest] = turnID
		b.oldest = (b.oldest + 1) % len(b.order)
	} else {
		b.order = append(b.order, turnID)
	}
	s.nextKnownTurnSeq++
	seq := s.nextKnownTurnSeq
	b.firstSeenSeq[turnID] = seq
	b.lastTouchedSeq = seq
	b.immutableSnap = nil
	return seq
}

func (s *StateStore) wasTurnKnownBeforeSeqLocked(tid, turnID string, watermarkSeq uint64) bool {
	if watermarkSeq == 0 || tid == "" || turnID == "" {
		return false
	}
	b := s.knownTurnsByThread[tid]
	if b == nil {
		return false
	}
	seq, ok := b.firstSeenSeq[turnID]
	return (ok && seq <= watermarkSeq) || b.evictedID(turnID, false)
}

// WasTurnKnownBeforeSeq reports in O(1) with zero allocations whether turnID on threadID was already known
// at or before watermarkSeq.
func (s *StateStore) WasTurnKnownBeforeSeq(threadID, turnID string, watermarkSeq uint64) bool {
	tid := RawThreadID(threadID)
	tID := strings.TrimSpace(turnID)
	if s == nil || tid == "" || tID == "" || watermarkSeq == 0 {
		return false
	}
	s.mu.Lock()
	wasKnown := s.wasTurnKnownBeforeSeqLocked(tid, tID, watermarkSeq)
	s.mu.Unlock()
	return wasKnown
}

// ThreadReadWatermark captures monotonic connection and turn-generation watermarks prior to issuing a thread/read RPC (C03).
type ThreadReadWatermark struct {
	ConnEpoch    uint64
	TurnGen      uint64
	EventSeq     uint64
	KnownTurnSeq uint64
	ActiveTurnID string
	activeTurn   *activeTurnState // identity only, distinguishes reuse of the same ID
}

// CaptureThreadReadWatermark records the current connection epoch and per-thread turn generation before reading upstream state.
func (s *StateStore) CaptureThreadReadWatermark(threadID string) ThreadReadWatermark {
	tid := RawThreadID(threadID)
	if s == nil {
		return ThreadReadWatermark{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var activeID string
	if cur := s.activeTurns[tid]; cur != nil {
		activeID = cur.turnID
	}
	return ThreadReadWatermark{
		ConnEpoch:    s.connEpoch,
		TurnGen:      s.threadTurnGen[tid],
		EventSeq:     s.eventSeq,
		KnownTurnSeq: s.nextKnownTurnSeq,
		ActiveTurnID: activeID,
		activeTurn:   s.activeTurns[tid],
	}
}

func (s *StateStore) reconcileTerminalTurnCleanupLocked(
	tid, tID, status string,
	completedAtMs int64,
	snap *TurnSnapshot,
	collectStaleApprovals bool,
) (closedOpen bool, staleApprovalKeys []string) {
	effStatus := strings.TrimSpace(status)
	if termMeta, done := s.completedTurns[tid+":"+tID]; done {
		if effStatus == "" || isTurnStatusInProgress(effStatus) {
			effStatus = termMeta.status
		}
		if completedAtMs <= 0 {
			completedAtMs = termMeta.completedAtMs
		}
	}
	if effStatus == "" {
		effStatus = "completed"
	}
	s.markTurnTerminalLocked(tid, tID, effStatus, completedAtMs)

	var closingTurn *activeTurnState
	if ot := s.openTurns[tid+":"+tID]; ot != nil {
		closingTurn = ot
		closedOpen = true
		delete(s.openTurns, tid+":"+tID)
	}
	if cur := s.activeTurns[tid]; cur != nil && cur.turnID == tID {
		if closingTurn == nil {
			closingTurn = cur
		}
		closedOpen = true
		delete(s.activeTurns, tid)
		var fallback *activeTurnState
		var fallbackSeq uint64
		prefix := tid + ":"
		for k, rem := range s.openTurns {
			if strings.HasPrefix(k, prefix) && rem != nil {
				remSeq := s.turnStartSeq[tid+":"+rem.turnID]
				if fallback == nil || remSeq > fallbackSeq || (remSeq == fallbackSeq && rem.startedAtMs >= fallback.startedAtMs) {
					fallback = rem
					fallbackSeq = remSeq
				}
			}
		}
		if fallback != nil {
			s.activeTurns[tid] = fallback
		}
	}
	if !s.hasOpenTurnForThreadLocked(tid) {
		delete(s.threadsWaitingApproval, tid)
	}
	if closingTurn != nil {
		if snap != nil {
			mergeSnapshotIntoActiveTurnLocked(closingTurn, *snap)
		}
		closingTurn.status = effStatus
		closingTurn.pendingSteers = nil
		if completedAtMs > 0 {
			closingTurn.completedAtMs = completedAtMs
		}
		if snap != nil {
			*snap = mergeTurnSnapshots(*snap, closingTurn.snapshot())
		}
		s.storeRecentTurnLocked(tid+":"+tID, closingTurn)
	} else if snap != nil {
		if doneTurn := s.recentTurns[tid+":"+tID]; doneTurn != nil {
			*snap = mergeTurnSnapshots(*snap, doneTurn.snapshot())
		} else if isTurnStatusInProgress(snap.Status) || strings.TrimSpace(snap.Status) == "" {
			snap.Status = effStatus
			if snap.CompletedAtMs <= 0 && completedAtMs > 0 {
				snap.CompletedAtMs = completedAtMs
			}
		}
	}
	if collectStaleApprovals {
		for k, rec := range s.approvalsByKey {
			if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid && rec.pub.TurnID == tID {
				staleApprovalKeys = append(staleApprovalKeys, k)
			}
		}
	}
	return closedOpen, staleApprovalKeys
}

// RecordKnownTurns registers historical/resumed turn IDs (such as from thread/resume) so subsequent StartTurn
// outcome reconciliation never misidentifies pre-existing turns as newly created turns (C04), while idempotently
// converging any live openTurns/activeTurns/approvals whose upstream status is already terminal (F10).
func (s *StateStore) RecordKnownTurns(threadID string, turns []TurnSnapshot) {
	s.recordKnownTurnsForEpoch(0, threadID, turns)
}

func (s *StateStore) recordKnownTurnsForEpoch(epoch uint64, threadID string, turns []TurnSnapshot) {
	tid := RawThreadID(threadID)
	if s == nil || tid == "" || len(turns) == 0 {
		return
	}
	var (
		staleApprovalKeys []string
		closedAny         bool
		actChanged        bool
		actVal            bool
		nowIdle           bool
	)
	s.mu.Lock()
	if epoch != 0 && s.connEpoch != epoch {
		s.mu.Unlock()
		return
	}
	_ = s.ensureKnownTurnBucketLocked(tid, len(turns))
	var pendingByTurn map[string][]string
	for k, rec := range s.approvalsByKey {
		if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid && rec.pub.TurnID != "" {
			if pendingByTurn == nil {
				pendingByTurn = make(map[string][]string)
			}
			pendingByTurn[rec.pub.TurnID] = append(pendingByTurn[rec.pub.TurnID], k)
		}
	}
	for i := range turns {
		tr := turns[i]
		tID := strings.TrimSpace(tr.ID)
		if tID == "" || tID == "history_truncated_notice" || tID == "history_paginated_notice" {
			continue
		}
		s.recordKnownTurnLocked(tid, tID)
		if isTurnStatusTerminal(tr.Status) {
			closed, _ := s.reconcileTerminalTurnCleanupLocked(tid, tID, tr.Status, tr.CompletedAtMs, &tr, false)
			if closed {
				closedAny = true
			}
			if len(pendingByTurn[tID]) > 0 {
				staleApprovalKeys = append(staleApprovalKeys, pendingByTurn[tID]...)
				delete(pendingByTurn, tID)
			}
		}
	}
	if closedAny {
		actChanged, actVal, nowIdle = s.syncActivitySignalLocked()
	}
	s.mu.Unlock()

	for _, k := range staleApprovalKeys {
		s.resolveApproval(k, tid, "", "", epoch, nil)
	}
	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if (closedAny || len(staleApprovalKeys) > 0) && s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}
	if closedAny && nowIdle && s.cb.OnAllTurnsIdle != nil {
		s.cb.OnAllTurnsIdle()
	}
}

// KnownTurnIDsForThread returns a read-only COW snapshot set of all turn IDs currently known
// (active, open, recent, completed, or resumed) for threadID in O(1) steady-state time with 0 allocs (F11).
func (s *StateStore) KnownTurnIDsForThread(threadID string) map[string]bool {
	tid := RawThreadID(threadID)
	if s == nil || tid == "" {
		return emptyKnownTurnsSnapshot
	}
	s.mu.Lock()
	b := s.knownTurnsByThread[tid]
	if b == nil || len(b.firstSeenSeq) == 0 {
		s.mu.Unlock()
		return emptyKnownTurnsSnapshot
	}
	snap := b.immutableSnap
	if snap == nil {
		snap = make(map[string]bool, len(b.firstSeenSeq))
		for id := range b.firstSeenSeq {
			snap[id] = true
		}
		b.immutableSnap = snap
	}
	s.mu.Unlock()
	return snap
}

// IsTurnCompleted reports whether (threadID, turnID) has reached a terminal state in this connection generation.
func (s *StateStore) IsTurnCompleted(threadID, turnID string) bool {
	tid := RawThreadID(threadID)
	tID := strings.TrimSpace(turnID)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isTurnTerminalLocked(tid, tID)
}

// ActiveTurnSnapshot returns a snapshot of the currently active turn on threadID, or nil if idle.
func (s *StateStore) ActiveTurnSnapshot(threadID string) *TurnSnapshot {
	tid := RawThreadID(threadID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if at := s.activeTurns[tid]; at != nil {
		snap := at.snapshot()
		return &snap
	}
	return nil
}

func isTurnStatusInProgress(status string) bool {
	st := strings.ToLower(strings.TrimSpace(status))
	return st == "inprogress" || st == "in_progress" || st == "running" || st == "active"
}

func isTurnStatusInterruptedLike(status string) bool {
	st := strings.ToLower(strings.TrimSpace(status))
	return st == "" || st == "interrupted" || st == "cancelled" || st == "canceled"
}

func isTurnStatusTerminal(status string) bool {
	st := strings.ToLower(strings.TrimSpace(status))
	switch st {
	case "completed", "failed", "error", "interrupted", "cancelled", "canceled":
		return true
	default:
		return false
	}
}

func (s *StateStore) isTurnTerminalLocked(tid, turnID string) bool {
	if turnID == "" || s.completedTurns == nil {
		return false
	}
	_, ok := s.completedTurns[tid+":"+turnID]
	return ok
}

func (s *StateStore) markTurnTerminalLocked(tid, turnID, status string, completedAtMs int64) bool {
	if turnID == "" {
		return true
	}
	s.recordKnownTurnLocked(tid, turnID)
	if s.completedTurns == nil {
		s.completedTurns = make(map[string]terminalTurnMeta)
	}
	key := tid + ":" + turnID
	if _, exists := s.completedTurns[key]; exists {
		return false
	}
	for len(s.completedTurns) >= maxCompletedTurns && len(s.completedOrder) > 0 {
		oldest := s.completedOrder[0]
		s.completedOrder = s.completedOrder[1:]
		delete(s.completedTurns, oldest)
	}
	if len(s.completedOrder) > maxCompletedTurns*2 {
		s.completedOrder = append([]string(nil), s.completedOrder...)
	}
	if strings.TrimSpace(status) == "" {
		status = "completed"
	}
	s.completedTurns[key] = terminalTurnMeta{
		turnID:        turnID,
		status:        status,
		completedAtMs: completedAtMs,
		alerted:       s.alertedTurns != nil && s.alertedTurns[key],
	}
	s.completedOrder = append(s.completedOrder, key)
	return true
}

func (s *StateStore) markTurnAlertedLocked(tid, turnID string) bool {
	turnID = strings.TrimSpace(turnID)
	if turnID == "" {
		return true
	}
	if s.alertedTurns == nil {
		s.alertedTurns = make(map[string]bool)
	}
	key := tid + ":" + turnID
	if meta, ok := s.completedTurns[key]; ok {
		if meta.alerted || s.alertedTurns[key] {
			meta.alerted = true
			s.completedTurns[key] = meta
			return false
		}
		meta.alerted = true
		s.completedTurns[key] = meta
	} else if s.alertedTurns[key] {
		return false
	}
	for len(s.alertedTurns) >= maxCompletedTurns && len(s.alertedOrder) > 0 {
		oldest := s.alertedOrder[0]
		s.alertedOrder = s.alertedOrder[1:]
		delete(s.alertedTurns, oldest)
	}
	if len(s.alertedOrder) > maxCompletedTurns*2 {
		s.alertedOrder = append([]string(nil), s.alertedOrder...)
	}
	s.alertedTurns[key] = true
	s.alertedOrder = append(s.alertedOrder, key)
	return true
}

func (s *StateStore) recentTurnsBytesLocked() int {
	total := 0
	for _, rt := range s.recentTurns {
		if rt == nil {
			continue
		}
		total += len(rt.diff) + len(rt.plan) + len(rt.errRaw) + len(rt.tokenUsage)
		for _, it := range rt.itemsByID {
			total += it.approxRetainedBytesLocked()
		}
	}
	return total
}

func (s *StateStore) storeRecentTurnLocked(key string, at *activeTurnState) {
	if key == "" || at == nil {
		return
	}
	if at.threadID != "" && at.turnID != "" {
		s.recordKnownTurnLocked(at.threadID, at.turnID)
	}
	turnBytes := at.compactForRecentCacheLocked()
	if turnBytes > maxRecentTurnsBytes {
		for _, it := range at.itemsByID {
			if it != nil && it.snap.AggregatedOutput != "" {
				it.snap.AggregatedOutput = ""
				it.snap.Truncated = true
			}
		}
		turnBytes = at.compactForRecentCacheLocked()
	}
	if turnBytes > maxRecentTurnsBytes {
		delete(s.recentTurns, key)
		return
	}
	if s.recentTurns == nil {
		s.recentTurns = make(map[string]*activeTurnState)
	}
	if _, exists := s.recentTurns[key]; !exists {
		s.recentTurnOrder = append(s.recentTurnOrder, key)
	}
	s.recentTurns[key] = at

	for len(s.recentTurnOrder) > 0 &&
		(len(s.recentTurns) > maxRecentTurns || s.recentTurnsBytesLocked() > maxRecentTurnsBytes) {
		oldest := s.recentTurnOrder[0]
		s.recentTurnOrder = s.recentTurnOrder[1:]
		if oldest == key && len(s.recentTurns) == 1 && turnBytes <= maxRecentTurnsBytes {
			s.recentTurnOrder = append(s.recentTurnOrder, key)
			break
		}
		delete(s.recentTurns, oldest)
	}
	if len(s.recentTurnOrder) > maxRecentTurns*4 {
		nextOrder := make([]string, 0, len(s.recentTurns))
		for _, k := range s.recentTurnOrder {
			if _, ok := s.recentTurns[k]; ok {
				nextOrder = append(nextOrder, k)
			}
		}
		s.recentTurnOrder = nextOrder
	}
}

func (s *StateStore) evictResolvedApprovalsLocked() {
	resolvedCount := 0
	for _, rec := range s.approvalsByKey {
		if rec != nil && rec.casState == ApprovalResolved {
			resolvedCount++
		}
	}
	for resolvedCount > maxResolvedApprovals && len(s.resolvedApprovalOrder) > 0 {
		oldestKey := s.resolvedApprovalOrder[0]
		s.resolvedApprovalOrder = s.resolvedApprovalOrder[1:]
		rec := s.approvalsByKey[oldestKey]
		if rec == nil || rec.casState != ApprovalResolved {
			continue
		}
		delete(s.approvalsByKey, oldestKey)
		if rec.rpcIDKey != "" && s.approvalsByRPCID[rec.rpcIDKey] == oldestKey {
			delete(s.approvalsByRPCID, rec.rpcIDKey)
		}
		resolvedCount--
	}
	if resolvedCount > maxResolvedApprovals {
		type candidate struct {
			key        string
			resolvedAt time.Time
		}
		cands := make([]candidate, 0, resolvedCount)
		for k, rec := range s.approvalsByKey {
			if rec != nil && rec.casState == ApprovalResolved {
				cands = append(cands, candidate{key: k, resolvedAt: rec.resolvedAt})
			}
		}
		sort.Slice(cands, func(i, j int) bool {
			if !cands[i].resolvedAt.Equal(cands[j].resolvedAt) {
				return cands[i].resolvedAt.Before(cands[j].resolvedAt)
			}
			return cands[i].key < cands[j].key
		})
		for i := 0; i < len(cands) && resolvedCount > maxResolvedApprovals; i++ {
			k := cands[i].key
			rec := s.approvalsByKey[k]
			if rec == nil || rec.casState != ApprovalResolved {
				continue
			}
			delete(s.approvalsByKey, k)
			if rec.rpcIDKey != "" && s.approvalsByRPCID[rec.rpcIDKey] == k {
				delete(s.approvalsByRPCID, rec.rpcIDKey)
			}
			resolvedCount--
		}
	}
	if len(s.resolvedApprovalOrder) > maxResolvedApprovals*2 {
		compacted := make([]string, 0, maxResolvedApprovals)
		for _, k := range s.resolvedApprovalOrder {
			if rec := s.approvalsByKey[k]; rec != nil && rec.casState == ApprovalResolved {
				compacted = append(compacted, k)
			}
		}
		s.resolvedApprovalOrder = compacted
	}
}

func hydrateActiveTurnFromSnapshotLocked(tid string, snap TurnSnapshot) *activeTurnState {
	started := snap.StartedAtMs
	if started <= 0 {
		started = time.Now().UnixMilli()
	}
	at := &activeTurnState{
		threadID:           tid,
		turnID:             snap.ID,
		clientSubmissionID: snap.ClientSubmissionID,
		status:             firstNonEmptyStr(snap.Status, "inProgress"),
		itemsByID:          make(map[string]*activeItemState, len(snap.Items)),
		diff:               snap.Diff,
		plan:               append(json.RawMessage(nil), snap.Plan...),
		errRaw:             append(json.RawMessage(nil), snap.Error...),
		tokenUsage:         append(json.RawMessage(nil), snap.TokenUsage...),
		startedAtMs:        started,
		lastActivityAtMs:   time.Now().UnixMilli(),
	}
	for _, itSnap := range snap.Items {
		it := at.ensureItem(itSnap.ID, itSnap.Type)
		cp := itSnap
		if len(itSnap.Images) > 0 {
			cp.Images = append([]string(nil), itSnap.Images...)
		}
		if len(itSnap.Mentions) > 0 {
			cp.Mentions = append([]UserMentionSnapshot(nil), itSnap.Mentions...)
		}
		if len(itSnap.Summary) > 0 {
			cp.Summary = append([]string(nil), itSnap.Summary...)
			it.summaryLogicalBytes = make([]int64, len(itSnap.Summary))
			for i, sm := range itSnap.Summary {
				if i < len(itSnap.SummaryBytes) && itSnap.SummaryBytes[i] > int64(len(sm)) {
					it.summaryLogicalBytes[i] = itSnap.SummaryBytes[i]
				} else {
					it.summaryLogicalBytes[i] = int64(len(sm))
				}
			}
		}
		if len(itSnap.Content) > 0 {
			cp.Content = append([]string(nil), itSnap.Content...)
			it.contentLogicalBytes = make([]int64, len(itSnap.Content))
			for i, ct := range itSnap.Content {
				if i < len(itSnap.ContentBytes) && itSnap.ContentBytes[i] > int64(len(ct)) {
					it.contentLogicalBytes[i] = itSnap.ContentBytes[i]
				} else {
					it.contentLogicalBytes[i] = int64(len(ct))
				}
			}
		}
		if len(itSnap.Changes) > 0 {
			cp.Changes = append(json.RawMessage(nil), itSnap.Changes...)
		}
		if len(itSnap.Raw) > 0 {
			cp.Raw = append(json.RawMessage(nil), itSnap.Raw...)
		}
		if itSnap.TextBytes > int64(len(itSnap.Text)) {
			it.textLogicalBytes = itSnap.TextBytes
		} else {
			it.textLogicalBytes = int64(len(itSnap.Text))
		}
		it.snap = cp
		if it.cmdOut != nil && itSnap.AggregatedOutput != "" {
			it.cmdOut.Append(itSnap.AggregatedOutput)
			if itSnap.Truncated {
				it.cmdOut.truncated = true
			}
		}
		if itSnap.OutputBytes > 0 {
			it.cmdLogicalBytes = itSnap.OutputBytes
		} else if len(itSnap.AggregatedOutput) > 0 {
			it.cmdLogicalBytes = int64(len(itSnap.AggregatedOutput))
		}
	}
	if len(snap.PendingSteers) > 0 && !isTurnStatusTerminal(at.status) {
		for _, ps := range snap.PendingSteers {
			at.addPendingSteerLocked(ps)
		}
		at.reconcilePendingSteersLocked()
	}
	return at
}

func (s *StateStore) pendingCountLocked() int {
	n := 0
	for _, rec := range s.approvalsByKey {
		if rec != nil && rec.casState != ApprovalResolved {
			n++
		}
	}
	return n
}

func (s *StateStore) syncActivitySignalLocked() (changed bool, active bool, nowIdle bool) {
	openCount := s.openTurnCountLocked()
	pending := s.pendingCountLocked()
	inFlightWrites := len(s.inFlightTurnWrites)
	active = openCount > 0 || pending > 0 || inFlightWrites > 0
	if active != s.lastActiveSignal {
		s.lastActiveSignal = active
		changed = true
	}
	nowIdle = openCount == 0 && inFlightWrites == 0
	return changed, active, nowIdle
}

// ResetSessionState clears transient active turns, completed turn buffers, and unresolved server requests upon service shutdown/logout.
func (s *StateStore) ResetSessionState() {
	s.mu.Lock()
	s.connEpoch++
	s.rotationReserved = false
	s.activityCalibrated = false
	s.uncertainTurnWrites = nil
	s.inFlightTurnWrites = make(map[uint64]inFlightTurnWrite)
	s.threadTurnGen = make(map[string]uint64)
	s.turnStartSeq = make(map[string]uint64)
	s.nextTurnStartSeq = 0
	s.knownTurnsByThread = make(map[string]*threadKnownTurnsBucket)
	s.nextKnownTurnSeq = 0
	s.activeTurns = make(map[string]*activeTurnState)
	s.openTurns = make(map[string]*activeTurnState)
	s.recentTurns = make(map[string]*activeTurnState)
	s.recentTurnOrder = nil
	s.completedTurns = make(map[string]terminalTurnMeta)
	s.completedOrder = nil
	s.threadLastTerminalAtMs = make(map[string]int64)
	s.alertedTurns = make(map[string]bool)
	s.alertedOrder = nil
	s.loadedThreads = make(map[string]bool)
	s.threadsWaitingApproval = make(map[string]bool)
	s.activeSubagentsByParent = make(map[string]map[string]bool)
	for _, rec := range s.approvalsByKey {
		if rec != nil {
			rec.casState = ApprovalResolved
		}
	}
	s.approvalsByKey = make(map[string]*approvalRecord)
	s.approvalsByRPCID = make(map[string]string)
	s.approvalSlotRev = make(map[string]uint64)
	s.activeApprovalBySlot = make(map[string]string)
	s.resolvedApprovalOrder = nil
	actChanged, actVal, _ := s.syncActivitySignalLocked()
	s.mu.Unlock()

	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}
}

// HandleTransportDisconnect clears transient turn state when an RPC transport drops while preserving
// ALL unconfirmed pending/submitting approvals and their approvalKey identities (invalidating only dead
// connection RPC IDs) until reconnect verification or server replay (C08 / C17).
func (s *StateStore) HandleTransportDisconnect() {
	s.mu.Lock()
	s.connEpoch++
	s.rotationReserved = false
	s.activityCalibrated = false
	// A transport failure does not prove that the daemon rejected a dispatched write.
	if s.uncertainTurnWrites == nil {
		s.uncertainTurnWrites = make(map[uint64]inFlightTurnWrite)
	}
	for id, w := range s.inFlightTurnWrites {
		if w.threadID != "" {
			s.uncertainTurnWrites[id] = w
		}
	}
	s.inFlightTurnWrites = make(map[uint64]inFlightTurnWrite)
	s.threadTurnGen = make(map[string]uint64)
	s.turnStartSeq = make(map[string]uint64)
	s.nextTurnStartSeq = 0
	if len(s.uncertainTurnWrites) == 0 {
		s.knownTurnsByThread = make(map[string]*threadKnownTurnsBucket)
		s.nextKnownTurnSeq = 0
	}
	s.activeTurns = make(map[string]*activeTurnState)
	s.openTurns = make(map[string]*activeTurnState)
	s.recentTurns = make(map[string]*activeTurnState)
	s.recentTurnOrder = nil
	s.completedTurns = make(map[string]terminalTurnMeta)
	s.completedOrder = nil
	s.threadLastTerminalAtMs = make(map[string]int64)
	s.alertedTurns = make(map[string]bool)
	s.alertedOrder = nil
	s.loadedThreads = make(map[string]bool)
	s.threadsWaitingApproval = make(map[string]bool)
	s.activeSubagentsByParent = make(map[string]map[string]bool)

	nextByKey := make(map[string]*approvalRecord)
	nextActiveBySlot := make(map[string]string)
	for k, rec := range s.approvalsByKey {
		if rec == nil || rec.casState == ApprovalResolved {
			continue
		}
		rec.disconnected = true
		rec.reconnectObserved = false
		rec.rpcIDKey = ""
		rec.pub.RPCID = nil
		rec.pub.RequestID = ""
		rec.submittedConn = nil
		nextByKey[k] = rec
		if rec.baseSlot != "" {
			nextActiveBySlot[rec.baseSlot] = k
		}
	}
	s.approvalsByKey = nextByKey
	s.activeApprovalBySlot = nextActiveBySlot
	s.approvalsByRPCID = make(map[string]string)
	s.resolvedApprovalOrder = nil
	actChanged, actVal, _ := s.syncActivitySignalLocked()
	s.mu.Unlock()

	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}
}

// ReconcileApprovalsOnReconnect reconciles disconnected approvals after reconnect:
//   - When stillPendingKeys != nil (explicit authoritative pending set): entries in stillPendingKeys (or
//     already replayed on the new connection) stay/roll back to ApprovalPending; absent entries resolve.
//
// DisconnectedApprovalThreadIDs returns deduplicated raw thread IDs that currently hold unresolved
// disconnected approvals awaiting authoritative post-reconnect verification (C08).
func (s *StateStore) DisconnectedApprovalThreadIDs() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	seen := make(map[string]bool)
	var out []string
	for _, rec := range s.approvalsByKey {
		if rec == nil || rec.casState == ApprovalResolved {
			continue
		}
		isDisc := rec.disconnected || (rec.submittedConn != nil && rec.submittedConn.isClosed())
		if !isDisc || rec.reconnectObserved {
			continue
		}
		if tid := RawThreadID(rec.pub.ThreadID); tid != "" && !seen[tid] {
			seen[tid] = true
			out = append(out, tid)
		}
	}
	s.mu.Unlock()
	return out
}

func (s *StateStore) ReconcileApprovalsOnReconnect(stillPendingKeys map[string]bool) {
	s.ReconcileApprovalsOnReconnectWithEvidence(stillPendingKeys, nil)
}

// ReconcileApprovalsOnReconnectWithEvidence reconciles disconnected approvals after reconnect:
//   - When stillPendingKeys != nil (explicit authoritative pending set): entries in stillPendingKeys (or
//     already replayed on the new connection) stay/roll back to ApprovalPending; absent entries resolve.
//   - When stillPendingKeys == nil (no full approval-list RPC available): an empty `thread/loaded/list`
//     carries NO authority over pending server requests; disconnected approvals resolve ONLY when
//     authoritative per-thread/per-turn inspection proves the turn is terminal or the thread is verified idle.
func (s *StateStore) ReconcileApprovalsOnReconnectWithEvidence(stillPendingKeys map[string]bool, verifiedIdleThreads map[string]bool) {
	var toResolve []string
	var rolledBack []*PendingApproval

	s.mu.Lock()
	for k, rec := range s.approvalsByKey {
		if rec == nil || rec.casState == ApprovalResolved {
			continue
		}
		isDisc := rec.disconnected || (rec.submittedConn != nil && rec.submittedConn.isClosed())
		if !isDisc && !rec.reconnectObserved {
			continue
		}

		if stillPendingKeys != nil {
			stillPending := rec.reconnectObserved || stillPendingKeys[k]
			if stillPending {
				if rec.casState == ApprovalSubmitting {
					rec.casState = ApprovalPending
					rec.wireSent = false
					rec.submittedConn = nil
					rec.pub.Status = ""
					if len(rec.pub.RPCID) > 0 {
						rec.disconnected = false
					}
					cp := rec.pub
					rolledBack = append(rolledBack, &cp)
				}
			} else {
				toResolve = append(toResolve, k)
			}
			continue
		}

		if rec.reconnectObserved {
			continue
		}
		if s.activityCalibrated {
			tid := rec.pub.ThreadID
			turnID := strings.TrimSpace(rec.pub.TurnID)
			turnTerminal := turnID != "" && s.isTurnTerminalLocked(tid, turnID)
			threadActiveOrWaiting := s.hasOpenTurnForThreadLocked(tid) || s.threadsWaitingApproval[tid]
			threadVerifiedIdle := verifiedIdleThreads != nil && verifiedIdleThreads[tid] && !threadActiveOrWaiting
			threadDeleted := verifiedIdleThreads != nil && verifiedIdleThreads["deleted:"+tid]
			// F08: Never resolve a turn-bound approval merely because an unrelated older turn completed;
			// require the target turn itself to be terminal (or authoritative thread deletion, or explicit idle when turnID is empty).
			if threadDeleted || (turnTerminal && !threadActiveOrWaiting) || (turnID == "" && threadVerifiedIdle) {
				toResolve = append(toResolve, k)
			}
		}
	}
	s.mu.Unlock()

	for _, k := range toResolve {
		s.markApprovalResolved(k, "", "", "")
	}
	nowMs := time.Now().UnixMilli()
	for _, pa := range rolledBack {
		paCopy := *pa
		s.broadcastImmediate(WSEvent{
			Type:        "approval_requested",
			TS:          nowMs,
			ThreadID:    pa.ThreadID,
			TurnID:      pa.TurnID,
			ItemID:      pa.ItemID,
			ApprovalKey: pa.ApprovalKey,
			Approval:    &paCopy,
		})
	}
}

// SetLoadedThreads records the active loaded thread IDs returned by `thread/loaded/list`.
func (s *StateStore) SetLoadedThreads(ids []string) {
	s.mu.Lock()
	s.loadedThreads = make(map[string]bool, len(ids))
	for _, id := range ids {
		clean := RawThreadID(id)
		if clean != "" {
			s.loadedThreads[clean] = true
		}
	}
	s.mu.Unlock()
}

// CachedThreadMeta returns cached (title, cwd) for rawThreadID if known.
func (s *StateStore) CachedThreadMeta(threadID string) (title, cwd string) {
	tid := RawThreadID(threadID)
	if tid == "" {
		return "", ""
	}
	s.mu.Lock()
	title = s.threadTitles[tid]
	cwd = s.threadCwds[tid]
	s.mu.Unlock()
	return title, cwd
}

// RememberThreadMeta caches title and cwd for rich push alerts and workspace-relative diff previews.
func (s *StateStore) RememberThreadMeta(threadID, title, cwd string) {
	tid := RawThreadID(threadID)
	if tid == "" {
		return
	}
	s.mu.Lock()
	if t := strings.TrimSpace(title); t != "" {
		s.threadTitles[tid] = t
	}
	if c := strings.TrimSpace(cwd); c != "" {
		s.threadCwds[tid] = c
	}
	s.mu.Unlock()
}

// RememberThreadModelEffort caches the latest active model and reasoning effort chosen for threadID
// so subsequent thread/read snapshots preserve reasoningEffort even when upstream omits it.
func (s *StateStore) RememberThreadModelEffort(threadID, model, effort string) {
	tid := RawThreadID(threadID)
	if s == nil || tid == "" {
		return
	}
	s.mu.Lock()
	if m := strings.TrimSpace(model); m != "" {
		if s.threadModels == nil {
			s.threadModels = make(map[string]string)
		}
		s.threadModels[tid] = m
	}
	if e := strings.TrimSpace(effort); e != "" {
		if s.threadEfforts == nil {
			s.threadEfforts = make(map[string]string)
		}
		s.threadEfforts[tid] = e
	}
	s.mu.Unlock()
}

func (s *StateStore) pendingApprovalsLocked(filterTID string) []*PendingApproval {
	out := make([]*PendingApproval, 0, len(s.approvalsByKey))
	for _, rec := range s.approvalsByKey {
		if rec == nil || rec.casState == ApprovalResolved {
			continue
		}
		if filterTID != "" && rec.pub.ThreadID != filterTID {
			continue
		}
		cp := rec.pub
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAtMs != out[j].StartedAtMs {
			return out[i].StartedAtMs < out[j].StartedAtMs
		}
		return out[i].ApprovalKey < out[j].ApprovalKey
	})
	return out
}

// PendingApprovals returns a sorted copy of all currently pending approval requests (optionally filtered by threadID).
func (s *StateStore) PendingApprovals(threadID string) []*PendingApproval {
	out, _, _ := s.approvalSnapshot(threadID)
	return out
}

func (s *StateStore) approvalSnapshot(threadID string) ([]*PendingApproval, uint64, uint64) {
	filterTID := RawThreadID(threadID)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pendingApprovalsLocked(filterTID), s.connEpoch, s.eventSeq
}

// ActiveTurnID returns the currently running primary turnId for threadID, or "" if idle.
func (s *StateStore) ActiveTurnID(threadID string) string {
	tid := RawThreadID(threadID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if at := s.activeTurns[tid]; at != nil {
		return at.turnID
	}
	return ""
}

// ShouldReconcileIdleActiveTurn reports whether threadID still holds an in-memory active turn
// with no recent live events for at least minIdleMs, indicating upstream may have completed
// the turn (e.g. thread.status flipped to "idle") without broadcasting a turn/completed event.
func (s *StateStore) ShouldReconcileIdleActiveTurn(threadID string, nowMs, minIdleMs int64) bool {
	tid := RawThreadID(threadID)
	if tid == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.activeTurns[tid]
	if at == nil {
		return false
	}
	lastAct := at.lastActivityAtMs
	if lastAct <= 0 {
		lastAct = at.startedAtMs
	}
	return lastAct <= 0 || nowMs-lastAct >= minIdleMs
}

// EnrichThreadListItem overlays real-time `isLoaded`, `isRunning`, `activeTurnId`, and `hasPendingApproval` onto a thread summary.
func (s *StateStore) EnrichThreadListItem(td *ThreadDetail) {
	s.EnrichThreadListItemWithCacheTime(td, 0)
}

// EnrichThreadListItemWithCacheTime overlays real-time thread state while honoring upstream
// `thread.status == active` unless a newer terminal `turn/completed` event invalidated a cached entry.
func (s *StateStore) EnrichThreadListItemWithCacheTime(td *ThreadDetail, cacheFetchedAtMs int64) {
	if td == nil {
		return
	}
	tid := RawThreadID(td.ID)
	td.ID = tid
	td.CascadeID = FormatCascadeID(tid)

	statusInfo := classifyThreadStatus(td.Status)

	s.mu.Lock()
	if IsSubagentThread(td) {
		s.markSubagentThreadLocked(tid, firstNonEmptyStr(td.ParentThreadID, td.AttachedToThreadID))
	} else {
		source := bytes.TrimSpace(td.Source)
		hasAuthoritativeRootSource := len(source) > 0 && !bytes.Equal(source, []byte("null"))
		if hasAuthoritativeRootSource && s.subagentThreads[tid] {
			s.clearActiveSubagentEverywhereLocked(tid)
			delete(s.subagentThreads, tid)
			delete(s.subagentParent, tid)
		}
		if !s.subagentThreads[tid] &&
			(hasAuthoritativeRootSource || strings.TrimSpace(td.Name) != "" || strings.TrimSpace(td.Preview) != "" || strings.TrimSpace(td.Cwd) != "" || td.CreatedAt != nil) {
			if s.topLevelThreads == nil {
				s.topLevelThreads = make(map[string]bool)
			}
			s.topLevelThreads[tid] = true
		}
	}
	if name := strings.TrimSpace(td.Name); name != "" {
		s.threadTitles[tid] = name
	} else if prev := strings.TrimSpace(td.Preview); prev != "" && s.threadTitles[tid] == "" {
		s.threadTitles[tid] = prev
	}
	if cwd := strings.TrimSpace(td.Cwd); cwd != "" {
		s.threadCwds[tid] = cwd
	}
	if m := strings.TrimSpace(td.Model); m != "" {
		if s.threadModels == nil {
			s.threadModels = make(map[string]string)
		}
		s.threadModels[tid] = m
	} else if cachedM := s.threadModels[tid]; cachedM != "" {
		td.Model = cachedM
	}
	if eff := strings.TrimSpace(td.ReasoningEffort); eff != "" {
		if s.threadEfforts == nil {
			s.threadEfforts = make(map[string]string)
		}
		s.threadEfforts[tid] = eff
	} else if cachedEff := s.threadEfforts[tid]; cachedEff != "" {
		td.ReasoningEffort = cachedEff
	}
	td.IsLoaded = s.loadedThreads[tid]
	if at := s.activeTurns[tid]; at != nil {
		td.IsRunning = true
		td.ActiveTurnID = at.turnID
	} else if statusInfo.knownActive {
		staleActiveCache := cacheFetchedAtMs > 0 && s.threadLastTerminalAtMs != nil && s.threadLastTerminalAtMs[tid] >= cacheFetchedAtMs
		if !staleActiveCache {
			td.IsRunning = true
		}
	}
	for _, rec := range s.approvalsByKey {
		if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid {
			td.HasPendingApproval = true
			break
		}
	}
	s.mu.Unlock()
}

// MergeThreadDetail merges historical `thread/read` turns with the gateway's live in-memory active turn
// aggregator and pending approvals so opening a running task mid-flight drops zero tokens or approvals.
func (s *StateStore) MergeThreadDetail(td *ThreadDetail) {
	s.MergeThreadDetailWithWatermark(td, nil)
}

// MergeThreadDetailWithWatermark merges an upstream `thread/read` payload while preventing stale in-flight
// reads (captured before a newer live turn started or across connection epochs) from regressing activeTurns (C03).
func (s *StateStore) MergeThreadDetailWithWatermark(td *ThreadDetail, wm *ThreadReadWatermark) {
	if td == nil {
		return
	}
	s.EnrichThreadListItem(td)
	tid := td.ID

	type reconciledTurnAlert struct {
		turnID       string
		status       string
		title        string
		finalSummary string
		errRaw       json.RawMessage
		itemCount    int
		alertKind    string
		shouldAlert  bool
	}
	var (
		liveSnap          *TurnSnapshot
		extraOpenSnap     []TurnSnapshot
		closedTurns       []TurnSnapshot
		reconciledAlerts  []reconciledTurnAlert
		staleApprovalKeys []string
		actChanged        bool
		actVal            bool
		closedOpenTurn    bool
		nowIdle           bool
		hydrated          bool
	)

	s.mu.Lock()
	staleEpoch := wm != nil && wm.ConnEpoch != 0 && wm.ConnEpoch != s.connEpoch
	supersededByLiveTurn := staleEpoch || (wm != nil && s.threadTurnGen[tid] > wm.TurnGen)
	if s.threadTurnGen == nil {
		s.threadTurnGen = make(map[string]uint64)
	}
	threadStatusInfo := classifyThreadStatus(td.Status)
	// Codex App Server 0.180 quirk: when a user steers/continues a turn whose subagent or prior step
	// was interrupted (same turn_id), upstream reports `thread.status = {"type":"active"}` while
	// leaving `turns[last].status = "interrupted"` even as new items stream continuously.
	// Re-activate that latest interrupted turn so it stays live instead of being locked into completedTurns.
	if !staleEpoch && !supersededByLiveTurn && threadStatusInfo.knownActive && len(td.Turns) > 0 {
		hasExplicitInProgress := false
		lastRealIdx := -1
		for i := range td.Turns {
			tID := strings.TrimSpace(td.Turns[i].ID)
			if tID == "" || tID == "history_truncated_notice" || tID == "history_paginated_notice" {
				continue
			}
			lastRealIdx = i
			if isTurnStatusInProgress(td.Turns[i].Status) {
				hasExplicitInProgress = true
			}
		}
		if !hasExplicitInProgress && lastRealIdx >= 0 {
			last := &td.Turns[lastRealIdx]
			if isTurnStatusInterruptedLike(last.Status) {
				termMeta, wasMarked := s.completedTurns[tid+":"+last.ID]
				if !wasMarked || isTurnStatusInterruptedLike(termMeta.status) {
					delete(s.completedTurns, tid+":"+last.ID)
					delete(s.recentTurns, tid+":"+last.ID)
					if s.threadLastTerminalAtMs != nil {
						delete(s.threadLastTerminalAtMs, tid)
					}
					last.Status = "inProgress"
					last.CompletedAtMs = 0
				}
			}
		}
	}
	inProgInRead := make(map[string]bool)
	for i := range td.Turns {
		tID := strings.TrimSpace(td.Turns[i].ID)
		if tID == "" {
			continue
		}
		isSyntheticNotice := tID == "history_truncated_notice" || tID == "history_paginated_notice"
		if !staleEpoch && !isSyntheticNotice {
			s.recordKnownTurnLocked(tid, tID)
		}
		termMeta, done := s.completedTurns[tid+":"+tID]
		// A stopped turn may resume with the same ID. A read started before
		// that activation cannot close the new turn or dismiss its approvals.
		if supersededByLiveTurn && !done && isTurnStatusTerminal(td.Turns[i].Status) {
			if open := s.openTurns[tid+":"+tID]; open != nil && (staleEpoch || open != wm.activeTurn) {
				td.Turns[i] = open.snapshot()
				inProgInRead[tID] = true
				continue
			}
		}
		if staleEpoch && done {
			if doneTurn := s.recentTurns[tid+":"+tID]; doneTurn != nil {
				td.Turns[i] = mergeTurnSnapshots(td.Turns[i], doneTurn.snapshot())
			} else if isTurnStatusInProgress(td.Turns[i].Status) {
				td.Turns[i].Status = termMeta.status
				if td.Turns[i].CompletedAtMs <= 0 && termMeta.completedAtMs > 0 {
					td.Turns[i].CompletedAtMs = termMeta.completedAtMs
				}
			}
		} else if !staleEpoch && !isSyntheticNotice && (done || isTurnStatusTerminal(td.Turns[i].Status)) {
			effStatus := td.Turns[i].Status
			effCompleted := td.Turns[i].CompletedAtMs
			if done {
				if !isTurnStatusTerminal(effStatus) {
					effStatus = termMeta.status
				}
				if effCompleted <= 0 {
					effCompleted = termMeta.completedAtMs
				}
			}
			closed, staleKeys := s.reconcileTerminalTurnCleanupLocked(tid, tID, effStatus, effCompleted, &td.Turns[i], true)
			if closed {
				closedOpenTurn = true
				closedTurns = append(closedTurns, td.Turns[i])
			}
			if len(staleKeys) > 0 {
				staleApprovalKeys = append(staleApprovalKeys, staleKeys...)
			}
		} else if isTurnStatusInProgress(td.Turns[i].Status) {
			inProgInRead[tID] = true
		}
	}
	if !staleEpoch {
		// First reconcile snapshot items/offsets into any already-tracked open/active inProgress turns (C06/C07).
		for i := range td.Turns {
			cand := td.Turns[i]
			candID := strings.TrimSpace(cand.ID)
			if candID == "" || !isTurnStatusInProgress(cand.Status) || s.isTurnTerminalLocked(tid, candID) {
				continue
			}
			if ot := s.openTurns[tid+":"+candID]; ot != nil {
				mergeSnapshotIntoActiveTurnLocked(ot, cand)
			} else if cur := s.activeTurns[tid]; cur != nil && cur.turnID == candID {
				mergeSnapshotIntoActiveTurnLocked(cur, cand)
			}
		}
		for i := len(td.Turns) - 1; i >= 0; i-- {
			cand := td.Turns[i]
			candID := strings.TrimSpace(cand.ID)
			if candID == "" || !isTurnStatusInProgress(cand.Status) || s.isTurnTerminalLocked(tid, candID) {
				continue
			}
			cur := s.activeTurns[tid]
			if supersededByLiveTurn && cur != nil && cur.turnID != "" {
				// A newer turn (e.g. t2) started while this thread/read was in flight:
				// never regress activeTurns[tid] back to t1 and never delete t2 from openTurns!
				if cur.turnID != candID && s.openTurns[tid+":"+candID] == nil {
					cand.ID = candID
					bgTurn := hydrateActiveTurnFromSnapshotLocked(tid, cand)
					s.openTurns[tid+":"+candID] = bgTurn
					s.recordSupersededTurnSeqLocked(tid, candID, cur.turnID)
				}
				break
			}
			if cur == nil || (cur.turnID != candID && s.openTurns[tid+":"+candID] == nil) {
				if cur != nil && cur.turnID != "" && !inProgInRead[cur.turnID] {
					delete(s.openTurns, tid+":"+cur.turnID)
				}
				cand.ID = candID
				hydratedTurn := hydrateActiveTurnFromSnapshotLocked(tid, cand)
				s.activeTurns[tid] = hydratedTurn
				s.openTurns[tid+":"+candID] = hydratedTurn
				s.ensureTurnSeqLocked(tid, candID)
				s.threadTurnGen[tid]++
				s.loadedThreads[tid] = true
				td.IsLoaded = true
				hydrated = true
			}
			break
		}
	}
	if closedOpenTurn || hydrated {
		actChanged, actVal, nowIdle = s.syncActivitySignalLocked()
		if !s.subagentThreads[tid] {
			nowMs := time.Now().UnixMilli()
			if closedOpenTurn && len(closedTurns) > 0 {
				title := s.threadTitles[tid]
				for idx := range closedTurns {
					ct := boundTurnForWSBroadcast(closedTurns[idx])
					s.broadcastImmediateLocked(WSEvent{
						Type:     "turn_updated",
						TS:       nowMs,
						ThreadID: tid,
						TurnID:   ct.ID,
						Turn:     &ct,
					})
					stLower := strings.ToLower(strings.TrimSpace(ct.Status))
					hasSnapErr := len(ct.Error) > 0 && strings.TrimSpace(string(ct.Error)) != "null"
					alertKind := ""
					if stLower == "failed" || stLower == "error" || hasSnapErr {
						alertKind = "error"
					} else if stLower != "interrupted" && stLower != "cancelled" && stLower != "canceled" {
						alertKind = "done"
					}
					shouldAlert := false
					if alertKind != "" {
						deferDone := alertKind == "done" && (s.hasOpenTurnForThreadLocked(tid) ||
							s.hasPendingApprovalForThreadLocked(tid) ||
							s.hasActiveSubagentsLocked(tid))
						if !deferDone {
							shouldAlert = s.markTurnAlertedLocked(tid, ct.ID)
						}
					}
					finalSummary := ""
					for k := len(ct.Items) - 1; k >= 0; k-- {
						if ct.Items[k].Type == "agentMessage" && strings.TrimSpace(ct.Items[k].Text) != "" {
							finalSummary = strings.TrimSpace(ct.Items[k].Text)
							break
						}
					}
					reconciledAlerts = append(reconciledAlerts, reconciledTurnAlert{
						turnID:       ct.ID,
						status:       ct.Status,
						title:        title,
						finalSummary: finalSummary,
						errRaw:       append(json.RawMessage(nil), ct.Error...),
						itemCount:    len(ct.Items),
						alertKind:    alertKind,
						shouldAlert:  shouldAlert,
					})
				}
			}
			s.broadcastImmediateLocked(WSEvent{Type: "threads_changed", TS: nowMs, ThreadID: tid})
		}
	}
	primaryID := ""
	if at := s.activeTurns[tid]; at != nil {
		snap := at.snapshot()
		liveSnap = &snap
		primaryID = at.turnID
	}
	prefix := tid + ":"
	for k, ot := range s.openTurns {
		if strings.HasPrefix(k, prefix) && ot != nil && ot.turnID != "" && ot.turnID != primaryID {
			extraOpenSnap = append(extraOpenSnap, ot.snapshot())
		}
	}
	td.Seq = s.eventSeq
	s.lastSnapshotSeq = s.eventSeq
	approvals := make([]*PendingApproval, 0)
	staleSet := make(map[string]bool, len(staleApprovalKeys))
	for _, k := range staleApprovalKeys {
		staleSet[k] = true
	}
	for k, rec := range s.approvalsByKey {
		if staleSet[k] {
			continue
		}
		if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid {
			cp := rec.pub
			approvals = append(approvals, &cp)
		}
	}
	s.mu.Unlock()

	for _, k := range staleApprovalKeys {
		s.markApprovalResolved(k, tid, "", "")
	}
	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if (hydrated || closedOpenTurn) && s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}
	if (hydrated || closedOpenTurn) && s.cb.OnThreadsDirty != nil {
		s.cb.OnThreadsDirty()
	}
	if closedOpenTurn && nowIdle && s.cb.OnAllTurnsIdle != nil {
		s.cb.OnAllTurnsIdle()
	}
	for _, ra := range reconciledAlerts {
		slog.Info("[CodexRPC] turn reconciled completed",
			"engine", EngineName,
			"thread_id", tid,
			"turn_id", ra.turnID,
			"status", ra.status,
		)
		if ra.shouldAlert && s.hasAlertCallback() && tid != "" {
			dedupKey := ""
			if ra.turnID != "" {
				dedupKey = ra.turnID + ":" + ra.alertKind
			}
			if ra.alertKind == "error" {
				errSummary := extractErrorSummary(ra.errRaw, ra.finalSummary)
				s.enqueueAlertWithDedup("error", tid, ra.title, errSummary, ra.itemCount, false, dedupKey)
			} else if ra.alertKind == "done" {
				s.enqueueAlertWithDedup("done", tid, ra.title, ra.finalSummary, ra.itemCount, false, dedupKey)
			}
		}
	}

	sort.Slice(approvals, func(i, j int) bool {
		return approvals[i].ApprovalKey < approvals[j].ApprovalKey
	})
	td.PendingApprovals = approvals
	td.HasPendingApproval = len(approvals) > 0

	for _, openSnap := range extraOpenSnap {
		replaced := false
		for i := range td.Turns {
			if td.Turns[i].ID == openSnap.ID {
				td.Turns[i] = mergeTurnSnapshots(td.Turns[i], openSnap)
				replaced = true
				break
			}
		}
		if !replaced {
			td.Turns = append(td.Turns, openSnap)
		}
	}

	if liveSnap != nil {
		td.IsRunning = true
		td.ActiveTurnID = liveSnap.ID
		if len(liveSnap.TokenUsage) > 0 {
			td.TokenUsage = liveSnap.TokenUsage
		}
		replaced := false
		for i := range td.Turns {
			if td.Turns[i].ID == liveSnap.ID {
				td.Turns[i] = mergeTurnSnapshots(td.Turns[i], *liveSnap)
				replaced = true
				break
			}
		}
		if !replaced {
			td.Turns = append(td.Turns, *liveSnap)
		}
	} else if !staleEpoch && !supersededByLiveTurn && threadStatusInfo.knownActive {
		td.IsRunning = true
		td.ActiveTurnID = ""
	} else {
		td.IsRunning = false
		td.ActiveTurnID = ""
	}
	for i := range td.Turns {
		for j := range td.Turns[i].Items {
			it := &td.Turns[i].Items[j]
			if it.Text != "" && it.TextBytes == 0 {
				it.TextBytes = int64(len(it.Text))
			}
			if it.AggregatedOutput != "" && it.OutputBytes == 0 && !it.Truncated {
				it.OutputBytes = int64(len(it.AggregatedOutput))
			}
		}
	}
}

func mergeTurnSnapshots(base, live TurnSnapshot) TurnSnapshot {
	out := base
	terminal := isTurnStatusTerminal(base.Status) && !base.Truncated
	if live.ClientSubmissionID != "" {
		out.ClientSubmissionID = live.ClientSubmissionID
	}
	if live.Status != "" {
		out.Status = live.Status
	}
	if live.Diff != "" && (!terminal || base.Diff == "") {
		out.Diff = live.Diff
	}
	if len(live.Plan) > 0 {
		out.Plan = live.Plan
	}
	if len(live.Error) > 0 {
		out.Error = live.Error
	}
	if len(live.TokenUsage) > 0 {
		out.TokenUsage = live.TokenUsage
	}
	if live.StartedAtMs > 0 && (out.StartedAtMs <= 0 || live.StartedAtMs < out.StartedAtMs) {
		out.StartedAtMs = live.StartedAtMs
	}
	if live.CompletedAtMs > 0 {
		out.CompletedAtMs = live.CompletedAtMs
	}
	if len(live.Items) == 0 {
		return out
	}
	byID := make(map[string]int, len(out.Items))
	for i, it := range out.Items {
		byID[it.ID] = i
	}
	baseHasUser := false
	for _, it := range out.Items {
		if strings.EqualFold(it.Type, "userMessage") || strings.EqualFold(it.Type, "user_message") {
			baseHasUser = true
			break
		}
	}
	var leadingUsers []TurnItemSnapshot
	for _, liveIt := range live.Items {
		if idx, exists := byID[liveIt.ID]; exists {
			merged := out.Items[idx]
			complete := (terminal || isTurnStatusTerminal(merged.Status)) && !merged.Truncated
			if complete {
				if merged.Text != "" {
					liveIt.Text = merged.Text
					liveIt.TextBytes = int64(len(merged.Text))
					merged.TextBytes = liveIt.TextBytes
				}
				if merged.AggregatedOutput != "" {
					liveIt.AggregatedOutput = merged.AggregatedOutput
					liveIt.OutputBytes = int64(len(merged.AggregatedOutput))
					liveIt.Truncated = false
				}
				if len(merged.Summary) > 0 {
					liveIt.Summary = nil
				}
				if len(merged.Content) > 0 {
					liveIt.Content = nil
				}
			}
			if liveIt.Type != "" {
				merged.Type = liveIt.Type
			}
			if liveIt.ClientSubmissionID != "" {
				merged.ClientSubmissionID = liveIt.ClientSubmissionID
			}
			if liveIt.Text != "" || merged.Text != "" {
				merged.Text = mergeAuthoritativeAndLiveText(merged.Text, liveIt.Text)
				merged.TextBytes = max(max(merged.TextBytes, liveIt.TextBytes), int64(len(merged.Text)))
			}
			if len(liveIt.Summary) > 0 {
				merged.Summary = liveIt.Summary
				merged.SummaryBytes = liveIt.SummaryBytes
			}
			if len(liveIt.Content) > 0 {
				merged.Content = liveIt.Content
				merged.ContentBytes = liveIt.ContentBytes
			}
			if liveIt.AggregatedOutput != "" {
				merged.AggregatedOutput = liveIt.AggregatedOutput
				merged.Truncated = liveIt.Truncated
				merged.OutputBytes = max(liveIt.OutputBytes, int64(len(liveIt.AggregatedOutput)))
			} else if merged.AggregatedOutput != "" && merged.OutputBytes == 0 && !merged.Truncated {
				merged.OutputBytes = int64(len(merged.AggregatedOutput))
			}
			if liveIt.Command != "" {
				merged.Command = liveIt.Command
			}
			if liveIt.Cwd != "" {
				merged.Cwd = liveIt.Cwd
			}
			if liveIt.Status != "" {
				merged.Status = liveIt.Status
			}
			if liveIt.CreatedAtMs > 0 && (merged.CreatedAtMs <= 0 || liveIt.CreatedAtMs < merged.CreatedAtMs) {
				merged.CreatedAtMs = liveIt.CreatedAtMs
			}
			if liveIt.ExitCode != nil {
				merged.ExitCode = liveIt.ExitCode
			}
			if liveIt.Phase != "" && merged.Phase == "" {
				merged.Phase = liveIt.Phase
			}
			if liveIt.Delivery != "" && merged.Delivery == "" {
				merged.Delivery = liveIt.Delivery
			}
			if len(liveIt.Questions) > 0 && len(merged.Questions) == 0 {
				merged.Questions = append([]AsyncQuestionSnapshot(nil), liveIt.Questions...)
			}
			if len(liveIt.CommandActions) > 0 && len(merged.CommandActions) == 0 {
				merged.CommandActions = append([]CommandActionSnapshot(nil), liveIt.CommandActions...)
			}
			if liveIt.DurationMs != nil && merged.DurationMs == nil {
				v := *liveIt.DurationMs
				merged.DurationMs = &v
			}
			if len(liveIt.Changes) > 0 && len(merged.Changes) == 0 {
				merged.Changes = append(json.RawMessage(nil), liveIt.Changes...)
			}
			if len(liveIt.Raw) > 0 && len(merged.Raw) == 0 {
				merged.Raw = append(json.RawMessage(nil), liveIt.Raw...)
			}
			if len(liveIt.Images) > 0 && len(merged.Images) == 0 {
				merged.Images = append([]string(nil), liveIt.Images...)
			}
			if len(liveIt.Mentions) > 0 && len(merged.Mentions) == 0 {
				merged.Mentions = append([]UserMentionSnapshot(nil), liveIt.Mentions...)
			}
			out.Items[idx] = merged
		} else if !baseHasUser && isUserMessageItemType(liveIt.Type) {
			baseHasUser = true
			leadingUsers = append(leadingUsers, liveIt)
		} else if isUserMessageItemType(liveIt.Type) {
			// Guard against mid-turn/partial-tail inversion: never append an earlier userMessage
			// (by CreatedAtMs / UUIDv7) behind newer items or a later mid-turn steer userMessage.
			var insertedEarlier bool
			out.Items, insertedEarlier = insertTurnItemChronologically(out.Items, liveIt)
			if insertedEarlier {
				byID = make(map[string]int, len(out.Items))
				for i, it := range out.Items {
					byID[it.ID] = i
				}
			} else {
				byID[liveIt.ID] = len(out.Items) - 1
			}
		} else {
			byID[liveIt.ID] = len(out.Items)
			out.Items = append(out.Items, liveIt)
		}
	}
	if len(leadingUsers) > 0 {
		out.Items = append(leadingUsers, out.Items...)
	}
	out.PendingSteers = mergePendingSteersForTurn(isTurnStatusTerminal(out.Status), out.Items, base.PendingSteers, live.PendingSteers)
	return out
}

// Subscribe registers a non-blocking WebSocket event subscriber backed by a unified FIFO immediateCh.
func (s *StateStore) Subscribe() (*wsSubscriber, func()) {
	sub := &wsSubscriber{
		immediateCh:     make(chan WSEvent, maxSubscriberQueueLen),
		wakeImmediateCh: make(chan struct{}, 1),
		wakeDeltaCh:     make(chan struct{}, 1),
	}
	s.mu.Lock()
	s.subs[sub] = struct{}{}
	s.mu.Unlock()

	unsub := func() {
		s.mu.Lock()
		delete(s.subs, sub)
		s.mu.Unlock()
	}
	return sub, unsub
}

func deltaKeyOf(ev WSEvent) deltaBatchKey {
	return deltaBatchKey{
		threadID:  ev.ThreadID,
		turnID:    ev.TurnID,
		itemID:    ev.ItemID,
		deltaKind: ev.DeltaKind,
		index:     ev.Index,
	}
}

// If any full approval would overflow, return an index. Index entries
// deliberately carry no submit token. Fetch the full revision before acting.
func boundedApprovals(in []*PendingApproval, budget int) ([]*PendingApproval, string) {
	out := make([]*PendingApproval, 0, len(in))
	total := 2
	for _, p := range in {
		if p == nil {
			continue
		}
		cp := *p
		out = append(out, &cp)
		if total <= budget {
			total += pendingApprovalApproxBytes(&cp)
		}
	}
	if total <= budget {
		return out, ""
	}
	// The continuation uses key order even when the original WS snapshot
	// was sorted by time.
	sort.Slice(out, func(i, j int) bool { return out[i].ApprovalKey < out[j].ApprovalKey })
	total = 2
	for i, p := range out {
		p.Command, p.Reason, p.Cwd, p.GrantRoot = "", "", "", ""
		p.Questions, p.Preview = nil, nil
		p.PreviewIncomplete, p.PreviewToken = true, ""
		total += pendingApprovalApproxBytes(p)
		if total > budget {
			if i == 0 {
				return nil, "start"
			}
			return out[:i], approvalCursor(out[i-1].ApprovalKey)
		}
	}
	return out, ""
}

func buildBoundedResyncEvent(latestSeq uint64, incoming WSEvent, cachedStatus *StatusSnapshot, pending []*PendingApproval) WSEvent {
	return SanitizeWSEventForBudget(WSEvent{
		Type: "resync_required", ConnEpoch: incoming.ConnEpoch, Seq: latestSeq, TS: incoming.TS,
		ThreadID: incoming.ThreadID, Status: cachedStatus, PendingApprovals: pending,
	})
}

// SanitizeWSEventForBudget also applies after loading fresh status during
// flush. Status details can be fetched separately from the status endpoint.
func SanitizeWSEventForBudget(ev WSEvent) WSEvent {
	if ev.PendingApprovals != nil {
		var next string
		ev.PendingApprovals, next = boundedApprovals(ev.PendingApprovals, maxSubscriberQueueBytes/2)
		if next != "" {
			ev.NextApprovalsCursor = next
		}
	}
	if ev.Status != nil && wsEventApproxBytes(ev) > maxSubscriberQueueBytes-1024 {
		st := *ev.Status
		st.RateLimits = nil
		st.Account = nil
		st.Summary = truncateUTF8PrefixByJSONBytes(st.Summary, 1024)
		ev.Status = &st
		ev.Truncated = true
	}
	return ev
}

func (sub *wsSubscriber) trailingBytesLocked() int {
	total := 0
	for i := range sub.trailingDeltas {
		total += sub.trailingDeltas[i].approxBytes()
	}
	return total
}

func scratchApproxBytes(items []WSEvent) int {
	total := 0
	for i := range items {
		total += wsEventApproxBytes(items[i])
	}
	return total
}

func (sub *wsSubscriber) drainToScratchLocked() {
	sub.scratch = sub.scratch[:0]
	sub.immediateBytes = 0
	for {
		select {
		case item := <-sub.immediateCh:
			sub.scratch = append(sub.scratch, item)
		default:
			return
		}
	}
}

func (sub *wsSubscriber) refillFromScratchLocked() {
	sub.immediateBytes = 0
	for _, item := range sub.scratch {
		select {
		case sub.immediateCh <- item:
			sub.immediateBytes += wsEventApproxBytes(item)
		default:
		}
	}
	clear(sub.scratch)
	sub.scratch = sub.scratch[:0]
}

func (sub *wsSubscriber) clearTrailingDeltasLocked() {
	clear(sub.trailingDeltas)
	sub.trailingDeltas = sub.trailingDeltas[:0]
}

func (sub *wsSubscriber) flushTrailingDeltasToScratchLocked() {
	for i := range sub.trailingDeltas {
		sub.scratch = append(sub.scratch, sub.trailingDeltas[i].materialize())
	}
	sub.clearTrailingDeltasLocked()
}

// Drain atomically pops all queued ordered events (both micro-batched deltas and immediate snapshots/approvals).
func (sub *wsSubscriber) Drain() []WSEvent {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	n := len(sub.immediateCh) + len(sub.trailingDeltas)
	if n == 0 {
		sub.immediateBytes = 0
		return nil
	}
	out := make([]WSEvent, 0, n)
	for {
		select {
		case item := <-sub.immediateCh:
			out = append(out, item)
		default:
			sub.immediateBytes = 0
			for i := range sub.trailingDeltas {
				out = append(out, sub.trailingDeltas[i].materialize())
			}
			sub.clearTrailingDeltasLocked()
			if len(out) == 0 {
				return nil
			}
			return out
		}
	}
}

// compactScratchForSpaceLocked deduplicates superseded buffered frames in sub.scratch and reports
// whether an incoming frame of size incomingBytes can be safely appended within maxSubscriberQueueBytes.
// When incomingBytes alone exceeds maxSubscriberQueueBytes or compaction cannot free enough budget,
// sub.scratch is collapsed into a single bounded `resync_required` frame carrying the highest Seq
// across both sub.scratch and incoming.Seq, and false is returned so callers NEVER append the oversized frame.
func (sub *wsSubscriber) compactScratchForSpaceLocked(
	incoming WSEvent,
	incomingBytes int,
	cachedStatus *StatusSnapshot,
	getPending func() []*PendingApproval,
) bool {
	latestSeq := incoming.Seq
	for i := range sub.scratch {
		if sub.scratch[i].Seq > latestSeq {
			latestSeq = sub.scratch[i].Seq
		}
	}

	collapseToResync := func() bool {
		resyncEv := buildBoundedResyncEvent(latestSeq, incoming, cachedStatus, getPending())
		clear(sub.scratch)
		sub.scratch = append(sub.scratch[:0], resyncEv)
		return false
	}

	if incomingBytes > maxSubscriberQueueBytes {
		return collapseToResync()
	}

	if len(sub.scratch) > 0 {
		seenThreadsChanged := incoming.Type == "threads_changed"
		seenStatusChanged := incoming.Type == "status_changed"
		seenTurnSnapshot := make(map[string]bool)
		if incoming.Type == "turn_updated" && incoming.TurnID != "" {
			seenTurnSnapshot[incoming.ThreadID+"\x00"+incoming.TurnID] = true
		}

		dropIdx := make([]bool, len(sub.scratch))
		droppedAny := false
		for i := len(sub.scratch) - 1; i >= 0; i-- {
			q := sub.scratch[i]
			switch q.Type {
			case "threads_changed":
				if seenThreadsChanged {
					dropIdx[i] = true
					droppedAny = true
				} else {
					seenThreadsChanged = true
				}
			case "status_changed":
				if seenStatusChanged {
					dropIdx[i] = true
					droppedAny = true
				} else {
					seenStatusChanged = true
				}
			case "turn_updated":
				if q.TurnID != "" {
					tk := q.ThreadID + "\x00" + q.TurnID
					if seenTurnSnapshot[tk] {
						dropIdx[i] = true
						droppedAny = true
					} else {
						seenTurnSnapshot[tk] = true
					}
				}
			case "delta":
				if q.TurnID != "" && seenTurnSnapshot[q.ThreadID+"\x00"+q.TurnID] {
					dropIdx[i] = true
					droppedAny = true
				}
			}
		}

		if droppedAny {
			next := sub.scratch[:0]
			for i, q := range sub.scratch {
				if !dropIdx[i] {
					next = append(next, q)
				}
			}
			for i := len(next); i < len(sub.scratch); i++ {
				sub.scratch[i] = WSEvent{}
			}
			sub.scratch = next
		}
	}

	if len(sub.scratch) < maxSubscriberQueueLen && scratchApproxBytes(sub.scratch)+incomingBytes <= maxSubscriberQueueBytes {
		return true
	}
	return collapseToResync()
}

func (sub *wsSubscriber) enqueueImmediate(
	ev WSEvent,
	cachedStatus *StatusSnapshot,
	getPending func() []*PendingApproval,
) {
	evBytes := wsEventApproxBytes(ev)
	sub.mu.Lock()
	sent := false
	withinBudget := evBytes <= maxSubscriberQueueBytes &&
		sub.immediateBytes+sub.trailingBytesLocked()+evBytes <= maxSubscriberQueueBytes
	if withinBudget && len(sub.trailingDeltas) == 0 && len(sub.immediateCh) < maxSubscriberQueueLen {
		select {
		case sub.immediateCh <- ev:
			sub.immediateBytes += evBytes
			sent = true
		default:
		}
	} else if withinBudget && len(sub.trailingDeltas) > 0 && len(sub.immediateCh)+len(sub.trailingDeltas)+1 <= maxSubscriberQueueLen {
		allPushed := true
		pushedCount := 0
		for i := range sub.trailingDeltas {
			mat := sub.trailingDeltas[i].materialize()
			select {
			case sub.immediateCh <- mat:
				sub.immediateBytes += wsEventApproxBytes(mat)
				pushedCount++
			default:
				allPushed = false
			}
			if !allPushed {
				break
			}
		}
		if allPushed {
			sub.clearTrailingDeltasLocked()
			select {
			case sub.immediateCh <- ev:
				sub.immediateBytes += evBytes
				sent = true
			default:
			}
		} else if pushedCount > 0 {
			copy(sub.trailingDeltas, sub.trailingDeltas[pushedCount:])
			for i := len(sub.trailingDeltas) - pushedCount; i < len(sub.trailingDeltas); i++ {
				sub.trailingDeltas[i] = pendingDeltaBatch{}
			}
			sub.trailingDeltas = sub.trailingDeltas[:len(sub.trailingDeltas)-pushedCount]
		}
	}
	if !sent {
		sub.drainToScratchLocked()
		sub.flushTrailingDeltasToScratchLocked()
		canAppend := true
		if evBytes > maxSubscriberQueueBytes || len(sub.scratch) >= maxSubscriberQueueLen || scratchApproxBytes(sub.scratch)+evBytes > maxSubscriberQueueBytes {
			canAppend = sub.compactScratchForSpaceLocked(ev, evBytes, cachedStatus, getPending)
		}
		if canAppend {
			sub.scratch = append(sub.scratch, ev)
		}
		sub.refillFromScratchLocked()
	}
	sub.mu.Unlock()

	select {
	case sub.wakeImmediateCh <- struct{}{}:
	default:
	}
}

func (sub *wsSubscriber) enqueueDelta(
	ev WSEvent,
	minCoalesceSeq uint64,
	cachedStatus *StatusSnapshot,
	getPending func() []*PendingApproval,
) {
	k := deltaKeyOf(ev)
	evBytes := wsEventApproxBytes(ev)
	collapsedImmediate := false

	sub.mu.Lock()
	mergedIdx := -1
	for i := range sub.trailingDeltas {
		if sub.trailingDeltas[i].key == k {
			// Never merge a post-snapshot delta across a snapshot watermark (C06)!
			if minCoalesceSeq > 0 && sub.trailingDeltas[i].ev.Seq <= minCoalesceSeq && ev.Seq > minCoalesceSeq {
				break
			}
			mergedIdx = i
			break
		}
	}
	if mergedIdx >= 0 {
		if !isCommandLikeDeltaKind(ev.DeltaKind) && sub.trailingDeltas[mergedIdx].approxBytes()+exactJSONStringEncodedLen(ev.Delta) > maxSubscriberQueueBytes {
			sub.drainToScratchLocked()
			sub.flushTrailingDeltasToScratchLocked()
			_ = sub.compactScratchForSpaceLocked(ev, maxSubscriberQueueBytes+1, cachedStatus, getPending)
			sub.refillFromScratchLocked()
			collapsedImmediate = true
		} else {
			batch := sub.trailingDeltas[mergedIdx]
			batch.appendEvent(ev)
			tailIdx := len(sub.trailingDeltas) - 1
			if mergedIdx == tailIdx {
				sub.trailingDeltas[mergedIdx] = batch
			} else {
				copy(sub.trailingDeltas[mergedIdx:], sub.trailingDeltas[mergedIdx+1:])
				sub.trailingDeltas[tailIdx] = batch
			}
			if sub.immediateBytes+sub.trailingBytesLocked() > maxSubscriberQueueBytes {
				sub.drainToScratchLocked()
				sub.flushTrailingDeltasToScratchLocked()
				_ = sub.compactScratchForSpaceLocked(WSEvent{
					Type:      "delta",
					ConnEpoch: ev.ConnEpoch,
					Seq:       ev.Seq,
					TS:        ev.TS,
					ThreadID:  ev.ThreadID,
				}, 0, cachedStatus, getPending)
				sub.refillFromScratchLocked()
				collapsedImmediate = true
			}
		}
	} else if !isCommandLikeDeltaKind(ev.DeltaKind) && evBytes > maxSubscriberQueueBytes {
		// Single delta frame exceeds the 2 MiB subscriber ceiling: collapse straight to resync_required
		// without allocating an oversized trailing delta buffer or breaching maxSubscriberQueueBytes.
		sub.drainToScratchLocked()
		sub.flushTrailingDeltasToScratchLocked()
		_ = sub.compactScratchForSpaceLocked(ev, evBytes, cachedStatus, getPending)
		sub.refillFromScratchLocked()
		collapsedImmediate = true
	} else {
		newBatch := newPendingDeltaBatch(k, ev)
		batchBytes := newBatch.approxBytes()
		// If any trailing delta predates minCoalesceSeq, flush trailing deltas to immediateCh/scratch first
		// so FIFO ordering between pre-snapshot and post-snapshot deltas is strictly preserved!
		hasPreSnapshotTrailing := false
		if minCoalesceSeq > 0 {
			for i := range sub.trailingDeltas {
				if sub.trailingDeltas[i].ev.Seq <= minCoalesceSeq {
					hasPreSnapshotTrailing = true
					break
				}
			}
		}
		needCompact := len(sub.immediateCh)+len(sub.trailingDeltas) >= maxSubscriberQueueLen ||
			sub.immediateBytes+sub.trailingBytesLocked()+batchBytes > maxSubscriberQueueBytes
		canAppend := true
		if hasPreSnapshotTrailing || needCompact {
			sub.drainToScratchLocked()
			sub.flushTrailingDeltasToScratchLocked()
			if batchBytes > maxSubscriberQueueBytes || len(sub.scratch) >= maxSubscriberQueueLen || scratchApproxBytes(sub.scratch)+batchBytes > maxSubscriberQueueBytes {
				canAppend = sub.compactScratchForSpaceLocked(ev, batchBytes, cachedStatus, getPending)
				if !canAppend {
					collapsedImmediate = true
				}
			}
			sub.refillFromScratchLocked()
		}
		if canAppend {
			sub.trailingDeltas = append(sub.trailingDeltas, newBatch)
		}
	}
	sub.mu.Unlock()

	if collapsedImmediate {
		select {
		case sub.wakeImmediateCh <- struct{}{}:
		default:
		}
		return
	}
	select {
	case sub.wakeDeltaCh <- struct{}{}:
	default:
	}
}

// boundTurnForWSBroadcast keeps terminal turn_updated WebSocket payloads strictly under
// maxSubscriberQueueBytes so large multi-hundred-step turns never collapse into resync_required.
func boundTurnForWSBroadcast(src TurnSnapshot) TurnSnapshot {
	cp := src
	// boundSingleTurnForDelivery takes a private copy of the item list.
	boundSingleTurnForDelivery(&cp, false)
	ev := WSEvent{Type: "turn_updated", ThreadID: "t", TurnID: cp.ID, Turn: &cp}
	const budget = maxSubscriberQueueBytes - 128*1024
	if wsEventApproxBytes(ev) <= budget {
		return cp
	}
	// Trim heavy per-item command output / raw / changes fields while keeping item identities,
	// statuses, commands, and full user/agent prose intact for immediate UI convergence.
	cp.Diff = ""
	for i := range cp.Items {
		it := &cp.Items[i]
		if it.Type == "userMessage" || it.Type == "agentMessage" || it.Type == "plan" {
			continue
		}
		if len(it.AggregatedOutput) > 1024 {
			it.AggregatedOutput = ""
			it.Truncated = true
		}
		if len(it.Raw) > 1024 {
			it.Raw = nil
		}
		if len(it.Changes) > 1024 {
			it.Changes = nil
		}
	}
	ev.Turn = &cp
	if wsEventApproxBytes(ev) <= budget {
		return cp
	}
	// Ultimate fallback: retain all user/agent messages plus the last 16 intermediate items.
	slim := make([]TurnItemSnapshot, 0, 32)
	for i := range cp.Items {
		it := cp.Items[i]
		if it.Type == "userMessage" || it.Type == "agentMessage" || it.Type == "plan" || i >= len(cp.Items)-16 {
			slim = append(slim, it)
		}
	}
	cp.Items = slim
	cp.Truncated = true
	if wsEventApproxBytes(ev) > budget {
		// Long prose can exceed the queue even with every tool result removed.
		// Keep a contiguous suffix and the terminal state, and let the client
		// recover omitted history via the regular detail endpoint.
		cp.Items = nil
		remaining := budget - wsEventApproxBytes(ev)
		from := len(slim)
		for from > 0 {
			n := turnItemApproxJSONBytes(&slim[from-1])
			if n > remaining {
				break
			}
			remaining -= n
			from--
		}
		cp.Items = slim[from:]
		cp.TotalItems = max(cp.TotalItems, len(src.Items))
		cp.HasMoreItems = true
		cp.OmittedItems = cp.TotalItems - len(cp.Items)
	}
	return cp
}

func (s *StateStore) broadcastImmediateLocked(ev WSEvent) {
	if ev.TS == 0 {
		ev.TS = time.Now().UnixMilli()
	}
	s.eventSeq++
	ev.Seq = s.eventSeq
	ev.ConnEpoch = s.connEpoch
	if ev.Status != nil {
		cp := *ev.Status
		s.lastStatus = &cp
	}
	if len(s.subs) == 0 {
		return
	}
	var cachedStatus *StatusSnapshot
	if s.lastStatus != nil {
		cp := *s.lastStatus
		cachedStatus = &cp
	}
	var lazyPending []*PendingApproval
	pendingLoaded := false
	getPending := func() []*PendingApproval {
		if !pendingLoaded {
			lazyPending = s.pendingApprovalsLocked("")
			pendingLoaded = true
		}
		return lazyPending
	}
	for sub := range s.subs {
		sub.enqueueImmediate(ev, cachedStatus, getPending)
	}
}

func (s *StateStore) broadcastImmediate(ev WSEvent) {
	s.mu.Lock()
	s.broadcastImmediateLocked(ev)
	s.mu.Unlock()
}

func (s *StateStore) broadcastDeltaLocked(ev WSEvent) {
	if ev.TS == 0 {
		ev.TS = time.Now().UnixMilli()
	}
	s.eventSeq++
	ev.Seq = s.eventSeq
	ev.ConnEpoch = s.connEpoch
	if len(s.subs) == 0 {
		return
	}
	minCoalesceSeq := s.lastSnapshotSeq
	var cachedStatus *StatusSnapshot
	if s.lastStatus != nil {
		cp := *s.lastStatus
		cachedStatus = &cp
	}
	var lazyPending []*PendingApproval
	pendingLoaded := false
	getPending := func() []*PendingApproval {
		if !pendingLoaded {
			lazyPending = s.pendingApprovalsLocked("")
			pendingLoaded = true
		}
		return lazyPending
	}
	for sub := range s.subs {
		sub.enqueueDelta(ev, minCoalesceSeq, cachedStatus, getPending)
	}
}

func (s *StateStore) broadcastDelta(ev WSEvent) {
	s.mu.Lock()
	s.broadcastDeltaLocked(ev)
	s.mu.Unlock()
}

func (s *StateStore) ensureTurnSeqLocked(tid, turnID string) uint64 {
	if turnID == "" {
		return 0
	}
	if s.turnStartSeq == nil {
		s.turnStartSeq = make(map[string]uint64)
	}
	s.recordKnownTurnLocked(tid, turnID)
	key := tid + ":" + turnID
	if seq := s.turnStartSeq[key]; seq != 0 {
		return seq
	}
	s.nextTurnStartSeq++
	s.turnStartSeq[key] = s.nextTurnStartSeq
	return s.nextTurnStartSeq
}

// recordSupersededTurnSeqLocked assigns a turnStartSeq strictly older than activeTurnID so any subsequent
// duplicate turn/started notification for supersededTurnID cannot demote activeTurnID (C03).
func (s *StateStore) recordSupersededTurnSeqLocked(tid, supersededTurnID, activeTurnID string) {
	if supersededTurnID == "" || activeTurnID == "" || supersededTurnID == activeTurnID {
		return
	}
	if s.turnStartSeq == nil {
		s.turnStartSeq = make(map[string]uint64)
	}
	s.recordKnownTurnLocked(tid, supersededTurnID)
	s.recordKnownTurnLocked(tid, activeTurnID)
	oldKey := tid + ":" + supersededTurnID
	curKey := tid + ":" + activeTurnID
	if s.turnStartSeq[oldKey] == 0 {
		s.nextTurnStartSeq++
		s.turnStartSeq[oldKey] = s.nextTurnStartSeq
	}
	if s.turnStartSeq[curKey] <= s.turnStartSeq[oldKey] {
		s.nextTurnStartSeq++
		s.turnStartSeq[curKey] = s.nextTurnStartSeq
	}
}

// startActiveTurnLocked explicitly starts/promotes turnID as the primary active turn on threadID (`turn/started`).
// Any previous non-terminal turn on threadID remains in s.openTurns so its late deltas/completion stay isolated,
// and duplicate/late `turn/started` notifications for an older turn never demote a newer active turn (C03).
func (s *StateStore) startActiveTurnLocked(threadID, turnID string) *activeTurnState {
	tid := RawThreadID(threadID)
	if tid == "" {
		tid = "unknown"
	}
	turnID = strings.TrimSpace(turnID)
	if s.isTurnTerminalLocked(tid, turnID) {
		return nil
	}
	if s.threadTurnGen == nil {
		s.threadTurnGen = make(map[string]uint64)
	}
	cur := s.activeTurns[tid]
	if turnID != "" {
		key := tid + ":" + turnID
		alreadyHadSeq := s.turnStartSeq[key] != 0
		seq := s.ensureTurnSeqLocked(tid, turnID)
		if existing := s.openTurns[key]; existing != nil {
			if cur != nil && cur.turnID != "" && cur.turnID != turnID {
				curSeq := s.turnStartSeq[tid+":"+cur.turnID]
				if alreadyHadSeq && curSeq > seq {
					s.loadedThreads[tid] = true
					return existing
				}
			}
			if cur != existing {
				s.activeTurns[tid] = existing
				s.threadTurnGen[tid]++
			}
			s.loadedThreads[tid] = true
			return existing
		}
		if alreadyHadSeq && cur != nil && cur.turnID != "" && cur.turnID != turnID {
			curSeq := s.turnStartSeq[tid+":"+cur.turnID]
			if curSeq > seq {
				bg := &activeTurnState{
					threadID:         tid,
					turnID:           turnID,
					status:           "inProgress",
					itemsByID:        make(map[string]*activeItemState),
					startedAtMs:      time.Now().UnixMilli(),
					lastActivityAtMs: time.Now().UnixMilli(),
				}
				s.openTurns[key] = bg
				s.loadedThreads[tid] = true
				return bg
			}
		}
	}
	if cur != nil && cur.turnID == "" && turnID != "" {
		cur.turnID = turnID
		s.ensureTurnSeqLocked(tid, turnID)
		s.openTurns[tid+":"+turnID] = cur
		s.threadTurnGen[tid]++
		s.loadedThreads[tid] = true
		return cur
	}
	if cur != nil && (turnID == "" || cur.turnID == turnID) {
		return cur
	}
	if cur != nil && cur.turnID != "" {
		s.openTurns[tid+":"+cur.turnID] = cur
	}
	at := &activeTurnState{
		threadID:    tid,
		turnID:      turnID,
		status:      "inProgress",
		itemsByID:   make(map[string]*activeItemState),
		startedAtMs: time.Now().UnixMilli(),
	}
	s.activeTurns[tid] = at
	if turnID != "" {
		s.ensureTurnSeqLocked(tid, turnID)
		s.openTurns[tid+":"+turnID] = at
	}
	s.threadTurnGen[tid]++
	s.loadedThreads[tid] = true
	return at
}

// ApplyTurnStartReply applies a `turn/start` RPC result using the watermark captured before sending the RPC,
// ensuring a delayed `turn/start(t1)` reply never overwrites a newer `t2` that already started on the stream (C03).
func (s *StateStore) ApplyTurnStartReply(threadID string, turn TurnSnapshot, wm ThreadReadWatermark, submissionID string) {
	if s == nil {
		return
	}
	tid := RawThreadID(threadID)
	turnID := strings.TrimSpace(turn.ID)
	if tid == "" || turnID == "" {
		return
	}
	if isTurnStatusTerminal(turn.Status) {
		s.recordKnownTurnsForEpoch(wm.ConnEpoch, tid, []TurnSnapshot{turn})
		return
	}
	nowMs := time.Now().UnixMilli()
	submID := firstNonEmptyStr(turn.ClientSubmissionID, submissionID)

	s.mu.Lock()
	if wm.ConnEpoch != 0 && wm.ConnEpoch != s.connEpoch {
		s.mu.Unlock()
		return
	}
	if s.threadTurnGen[tid] > wm.TurnGen && s.activeTurns[tid] == nil {
		// A newer primary has already finished. A delayed start receipt
		// must not install an interrupt target without fresh live evidence.
		s.recordKnownTurnLocked(tid, turnID)
		s.mu.Unlock()
		return
	}
	s.recordKnownTurnLocked(tid, turnID)
	if s.isTurnTerminalLocked(tid, turnID) {
		s.mu.Unlock()
		return
	}
	cur := s.activeTurns[tid]
	if cur != nil && cur.turnID != "" && cur.turnID != turnID && s.threadTurnGen[tid] > wm.TurnGen {
		// A newer turn (e.g. t2) became active while turn/start(t1) was in flight:
		// keep cur (t2) as primary activeTurn and register t1 strictly as a superseded open turn!
		key := tid + ":" + turnID
		bg := s.openTurns[key]
		if bg == nil {
			bg = hydrateActiveTurnFromSnapshotLocked(tid, turn)
			s.openTurns[key] = bg
		}
		if submID != "" && bg.clientSubmissionID == "" {
			bg.clientSubmissionID = submID
		}
		s.recordSupersededTurnSeqLocked(tid, turnID, cur.turnID)
		s.loadedThreads[tid] = true
		s.mu.Unlock()
		return
	}

	at := s.startActiveTurnLocked(tid, turnID)
	if at == nil {
		s.mu.Unlock()
		return
	}
	if turn.Status != "" {
		at.status = turn.Status
	}
	if submID != "" && at.clientSubmissionID == "" {
		at.clientSubmissionID = submID
	}
	isPrimary := s.activeTurns[tid] == at
	var snap TurnSnapshot
	if isPrimary {
		snap = at.snapshot()
	}
	actChanged, actVal, _ := s.syncActivitySignalLocked()
	if isPrimary {
		s.broadcastImmediateLocked(WSEvent{
			Type:     "turn_updated",
			TS:       nowMs,
			ThreadID: tid,
			TurnID:   turnID,
			Turn:     &snap,
		})
	}
	s.mu.Unlock()

	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if isPrimary && s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}
}

// lookupTurnForEventLocked locates an existing open turn for delta/item/diff updates WITHOUT overwriting
// s.activeTurns[tid] when a newer turn is already active (C03). Only when no turn is currently active on tid
// does a first-frame notification hydrate an initial activeTurnState.
func (s *StateStore) lookupTurnForEventLocked(threadID, turnID string) *activeTurnState {
	tid := RawThreadID(threadID)
	if tid == "" {
		tid = "unknown"
	}
	turnID = strings.TrimSpace(turnID)
	if s.isTurnTerminalLocked(tid, turnID) {
		return nil
	}
	cur := s.activeTurns[tid]
	if cur != nil {
		if turnID == "" || cur.turnID == turnID {
			return cur
		}
		if cur.turnID == "" {
			cur.turnID = turnID
			s.ensureTurnSeqLocked(tid, turnID)
			s.openTurns[tid+":"+turnID] = cur
			return cur
		}
		// Another turn (e.g. t2) is currently primary active; route late events for t1 strictly to t1's own state!
		if existing := s.openTurns[tid+":"+turnID]; existing != nil {
			return existing
		}
		s.recordKnownTurnLocked(tid, turnID)
		bg := &activeTurnState{
			threadID:    tid,
			turnID:      turnID,
			status:      "inProgress",
			itemsByID:   make(map[string]*activeItemState),
			startedAtMs: time.Now().UnixMilli(),
		}
		s.openTurns[tid+":"+turnID] = bg
		return bg
	}
	// Thread has no primary active turn yet (legitimate first-frame delta arriving ahead of turn/started).
	return s.startActiveTurnLocked(tid, turnID)
}

// findTurnStateLocked looks up the exact turn state matching (tid, turnID) for approval diff previews,
// strictly refusing to cross-read another turn's items when turnID is specified (C17).
func (s *StateStore) findTurnStateLocked(tid, turnID string) *activeTurnState {
	tID := strings.TrimSpace(turnID)
	if tID == "" {
		return s.activeTurns[tid]
	}
	if cur := s.activeTurns[tid]; cur != nil && cur.turnID == tID {
		return cur
	}
	if ot := s.openTurns[tid+":"+tID]; ot != nil {
		return ot
	}
	if rt := s.recentTurns[tid+":"+tID]; rt != nil {
		return rt
	}
	return nil
}

func parseFileChangesEntriesRaw(raw json.RawMessage, add func(path, diff string)) {
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	var arr []struct {
		Path        string `json:"path"`
		File        string `json:"file"`
		Diff        string `json:"diff"`
		UnifiedDiff string `json:"unified_diff"`
		Patch       string `json:"patch"`
	}
	if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
		for _, entry := range arr {
			p := firstNonEmptyStr(entry.Path, entry.File)
			d := firstNonEmptyStr(entry.Diff, entry.UnifiedDiff, entry.Patch)
			if p != "" || d != "" {
				add(p, d)
			}
		}
		return
	}
	var objMap map[string]json.RawMessage
	if json.Unmarshal(raw, &objMap) == nil && len(objMap) > 0 {
		keys := make([]string, 0, len(objMap))
		for k := range objMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := objMap[k]
			var strDiff string
			if json.Unmarshal(v, &strDiff) == nil {
				add(k, strDiff)
				continue
			}
			var sub struct {
				Diff        string `json:"diff"`
				UnifiedDiff string `json:"unified_diff"`
				Patch       string `json:"patch"`
			}
			_ = json.Unmarshal(v, &sub)
			add(k, firstNonEmptyStr(sub.Diff, sub.UnifiedDiff, sub.Patch))
		}
	}
}

func normalizeDiffRelPath(p, wsPath string) string {
	s := filepath.ToSlash(strings.TrimSpace(p))
	if !strings.HasPrefix(s, "/") {
		s = strings.TrimPrefix(s, "./")
	}
	if ws := filepath.ToSlash(strings.TrimRight(strings.TrimSpace(wsPath), "/\\")); ws != "" {
		if s == ws {
			return ""
		}
		if strings.HasPrefix(s, ws+"/") {
			s = strings.TrimPrefix(s, ws+"/")
		}
	}
	return strings.TrimLeft(s, "/")
}

func canonicalizeDiffPath(rawPath, wsPath string) (canon string, isAbs bool) {
	s := filepath.ToSlash(strings.TrimSpace(rawPath))
	if s == "" || s == "/dev/null" {
		return "", false
	}
	if strings.HasPrefix(s, "/") {
		return filepath.ToSlash(filepath.Clean(s)), true
	}
	s = strings.TrimPrefix(s, "./")
	if s == "" {
		return "", false
	}
	if ws := strings.TrimSpace(wsPath); ws != "" {
		return filepath.ToSlash(filepath.Clean(filepath.Join(ws, s))), true
	}
	return filepath.ToSlash(filepath.Clean(s)), false
}

func unquoteGitCPathToken(raw string) (decoded string, rest string, wasQuoted bool) {
	s := strings.TrimSpace(raw)
	if len(s) == 0 || s[0] != '"' {
		return "", s, false
	}
	var out []byte
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			return string(out), strings.TrimSpace(s[i+1:]), true
		}
		if c != '\\' || i+1 >= len(s) {
			out = append(out, c)
			continue
		}
		i++
		esc := s[i]
		switch esc {
		case 'a':
			out = append(out, '\a')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'v':
			out = append(out, '\v')
		case '\\', '"':
			out = append(out, esc)
		default:
			if esc >= '0' && esc <= '7' {
				val := byte(esc - '0')
				for k := 0; k < 2 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '7'; k++ {
					i++
					val = val*8 + (s[i] - '0')
				}
				out = append(out, val)
			} else {
				out = append(out, esc)
			}
		}
	}
	return string(out), "", true
}

func cleanSingleUnifiedHeaderPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		dec, _, _ := unquoteGitCPathToken(s)
		s = dec
	} else if tab := strings.IndexByte(s, '\t'); tab >= 0 {
		s = strings.TrimSpace(s[:tab])
	}
	if s == "" || s == "/dev/null" {
		return ""
	}
	slashed := filepath.ToSlash(s)
	if !strings.HasPrefix(slashed, "/") {
		if strings.HasPrefix(slashed, "a/") {
			slashed = slashed[2:]
		} else if strings.HasPrefix(slashed, "b/") {
			slashed = slashed[2:]
		}
	}
	return slashed
}

func parseDiffGitHeaderPaths(rest string) []string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil
	}
	if rest[0] == '"' {
		first, rem, _ := unquoteGitCPathToken(rest)
		var second string
		if len(rem) > 0 && rem[0] == '"' {
			second, _, _ = unquoteGitCPathToken(rem)
		} else {
			second = rem
		}
		var out []string
		for _, cand := range []string{cleanSingleUnifiedHeaderPath(`"` + strings.ReplaceAll(strings.ReplaceAll(first, `\`, `\\`), `"`, `\"`) + `"`), second} {
			if cand != "" {
				out = append(out, cand)
			}
		}
		// Direct clean on already-unquoted first/second:
		out = out[:0]
		for _, rawDecoded := range []string{first, second} {
			p := filepath.ToSlash(strings.TrimSpace(rawDecoded))
			if p == "" || p == "/dev/null" {
				continue
			}
			if !strings.HasPrefix(p, "/") {
				if strings.HasPrefix(p, "a/") {
					p = p[2:]
				} else if strings.HasPrefix(p, "b/") {
					p = p[2:]
				}
			}
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	if idxQuote := strings.Index(rest, ` "`); idxQuote > 0 {
		first := cleanSingleUnifiedHeaderPath(rest[:idxQuote])
		decSecond, _, _ := unquoteGitCPathToken(rest[idxQuote+1:])
		second := filepath.ToSlash(strings.TrimSpace(decSecond))
		if !strings.HasPrefix(second, "/") {
			second = strings.TrimPrefix(strings.TrimPrefix(second, "b/"), "a/")
		}
		var out []string
		if first != "" {
			out = append(out, first)
		}
		if second != "" && second != "/dev/null" {
			out = append(out, second)
		}
		return out
	}

	// Unquoted `diff --git a/<pathA> b/<pathB>` (supports filenames containing spaces):
	// First check exact symmetric `a/<X> b/<X>` match; otherwise split on unambiguous ` b/` separator.
	if strings.HasPrefix(rest, "a/") {
		searchFrom := 0
		var bSplits []int
		for {
			rel := strings.Index(rest[searchFrom:], " b/")
			if rel < 0 {
				break
			}
			pos := searchFrom + rel
			left := rest[2:pos]
			right := rest[pos+3:]
			if left != "" && left == right {
				if p := cleanSingleUnifiedHeaderPath("a/" + left); p != "" {
					return []string{p}
				}
			}
			bSplits = append(bSplits, pos)
			searchFrom = pos + 3
		}
		if len(bSplits) == 1 {
			pA := cleanSingleUnifiedHeaderPath(rest[:bSplits[0]])
			pB := cleanSingleUnifiedHeaderPath(rest[bSplits[0]+1:])
			var out []string
			if pA != "" {
				out = append(out, pA)
			}
			if pB != "" && pB != pA {
				out = append(out, pB)
			}
			return out
		}
	}
	fields := strings.Fields(rest)
	if len(fields) == 2 {
		pA := cleanSingleUnifiedHeaderPath(fields[0])
		pB := cleanSingleUnifiedHeaderPath(fields[1])
		var out []string
		if pA != "" {
			out = append(out, pA)
		}
		if pB != "" && pB != pA {
			out = append(out, pB)
		}
		return out
	}
	return nil
}

func splitUnifiedDiffSections(turnDiff string) []struct {
	paths []string
	text  string
} {
	src := strings.ReplaceAll(turnDiff, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	type sec struct {
		gitPaths      []string
		explicitPaths []string
		lines         []string
		isGitSection  bool
		inHunk        bool
	}
	var sections []sec
	cur := -1

	appendUnique := func(dst []string, p string) []string {
		if p == "" {
			return dst
		}
		for _, existing := range dst {
			if existing == p {
				return dst
			}
		}
		return append(dst, p)
	}

	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if strings.HasPrefix(ln, "diff --git ") {
			rest := strings.TrimSpace(strings.TrimPrefix(ln, "diff --git "))
			s := sec{
				lines:        []string{ln},
				isGitSection: true,
				inHunk:       false,
			}
			for _, gp := range parseDiffGitHeaderPaths(rest) {
				s.gitPaths = appendUnique(s.gitPaths, gp)
			}
			sections = append(sections, s)
			cur = len(sections) - 1
			continue
		}
		if strings.HasPrefix(ln, "--- ") && (cur < 0 || (!sections[cur].isGitSection && sections[cur].inHunk)) {
			s := sec{
				lines:        []string{ln},
				isGitSection: false,
				inHunk:       false,
			}
			if ep := cleanSingleUnifiedHeaderPath(strings.TrimPrefix(ln, "--- ")); ep != "" {
				s.explicitPaths = appendUnique(s.explicitPaths, ep)
			}
			sections = append(sections, s)
			cur = len(sections) - 1
			continue
		}
		if cur < 0 {
			continue
		}
		sections[cur].lines = append(sections[cur].lines, ln)
		if !sections[cur].inHunk {
			if strings.HasPrefix(ln, "@@ ") || ln == "@@" {
				sections[cur].inHunk = true
				continue
			}
			if strings.HasPrefix(ln, "--- ") {
				if ep := cleanSingleUnifiedHeaderPath(strings.TrimPrefix(ln, "--- ")); ep != "" {
					sections[cur].explicitPaths = appendUnique(sections[cur].explicitPaths, ep)
				}
			} else if strings.HasPrefix(ln, "+++ ") {
				if ep := cleanSingleUnifiedHeaderPath(strings.TrimPrefix(ln, "+++ ")); ep != "" {
					sections[cur].explicitPaths = appendUnique(sections[cur].explicitPaths, ep)
				}
			} else if strings.HasPrefix(ln, "rename from ") {
				if ep := cleanSingleUnifiedHeaderPath(strings.TrimPrefix(ln, "rename from ")); ep != "" {
					sections[cur].explicitPaths = appendUnique(sections[cur].explicitPaths, ep)
				}
			} else if strings.HasPrefix(ln, "rename to ") {
				if ep := cleanSingleUnifiedHeaderPath(strings.TrimPrefix(ln, "rename to ")); ep != "" {
					sections[cur].explicitPaths = appendUnique(sections[cur].explicitPaths, ep)
				}
			}
		}
	}

	out := make([]struct {
		paths []string
		text  string
	}, 0, len(sections))
	for _, s := range sections {
		txt := strings.TrimSpace(strings.Join(s.lines, "\n"))
		if txt == "" {
			continue
		}
		paths := s.explicitPaths
		if len(paths) == 0 {
			paths = s.gitPaths
		} else {
			for _, gp := range s.gitPaths {
				paths = appendUnique(paths, gp)
			}
		}
		out = append(out, struct {
			paths []string
			text  string
		}{paths: paths, text: txt})
	}
	return out
}

func filterUnifiedDiffForPaths(turnDiff string, targetPaths []string, wsPath string) string {
	if strings.TrimSpace(turnDiff) == "" || len(targetPaths) == 0 {
		return ""
	}
	sections := splitUnifiedDiffSections(turnDiff)
	if len(sections) == 0 {
		return ""
	}

	hasWS := strings.TrimSpace(wsPath) != ""
	matchedByIdx := make([]bool, len(sections))
	for _, tp := range targetPaths {
		tCanon, tAbs := canonicalizeDiffPath(tp, wsPath)
		if tCanon == "" {
			continue
		}
		if hasWS {
			for idx, sec := range sections {
				for _, sp := range sec.paths {
					sCanon, sAbs := canonicalizeDiffPath(sp, wsPath)
					if sCanon != "" && sAbs == tAbs && sCanon == tCanon {
						matchedByIdx[idx] = true
						break
					}
				}
			}
			continue
		}

		var candIdx []int
		for idx, sec := range sections {
			for _, sp := range sec.paths {
				sCanon, sAbs := canonicalizeDiffPath(sp, "")
				if sCanon == "" {
					continue
				}
				if sAbs == tAbs && sCanon == tCanon {
					candIdx = append(candIdx, idx)
					break
				}
				if tAbs && !sAbs && strings.HasSuffix(tCanon, "/"+sCanon) {
					candIdx = append(candIdx, idx)
					break
				}
				if !tAbs && strings.HasSuffix(sCanon, "/"+tCanon) {
					candIdx = append(candIdx, idx)
					break
				}
			}
		}
		if len(candIdx) == 1 {
			matchedByIdx[candIdx[0]] = true
		}
	}

	var matched []string
	for idx, sec := range sections {
		if matchedByIdx[idx] {
			matched = append(matched, sec.text)
		}
	}
	return strings.Join(matched, "\n")
}

func resolvePerItemFileChangePreviewInputs(
	reqChanges json.RawMessage,
	reqPath string,
	reqDiff string,
	it *activeItemState,
	turnDiff string,
	grantRoot string,
	wsPath string,
) (targetPath string, diffText string, previewUnavailable bool) {
	var itemPaths []string
	seenPaths := make(map[string]bool)
	var diffChunks []string

	addEntry := func(p, d string) {
		p = strings.TrimSpace(p)
		if p != "" && !seenPaths[p] {
			seenPaths[p] = true
			itemPaths = append(itemPaths, p)
		}
		if dt := strings.TrimSpace(d); dt != "" {
			diffChunks = append(diffChunks, dt)
		}
	}

	parseFileChangesEntriesRaw(reqChanges, addEntry)
	addEntry(reqPath, reqDiff)
	if it != nil {
		parseFileChangesEntriesRaw(it.snap.Changes, addEntry)
		if len(it.snap.Raw) > 0 {
			var rawItem struct {
				Path    string          `json:"path"`
				File    string          `json:"file"`
				Diff    string          `json:"diff"`
				Changes json.RawMessage `json:"changes"`
			}
			if json.Unmarshal(it.snap.Raw, &rawItem) == nil {
				parseFileChangesEntriesRaw(rawItem.Changes, addEntry)
				addEntry(firstNonEmptyStr(rawItem.Path, rawItem.File), rawItem.Diff)
			}
		}
	}

	if len(itemPaths) > 0 {
		targetPath = itemPaths[0]
	} else {
		targetPath = strings.TrimSpace(grantRoot)
	}

	if len(diffChunks) > 0 {
		diffText = strings.Join(diffChunks, "\n")
	}
	if diffText == "" && it != nil {
		if it.cmdOut != nil {
			diffText, _ = it.cmdOut.String()
			diffText = strings.TrimSpace(diffText)
		}
		if diffText == "" {
			diffText = strings.TrimSpace(it.snap.AggregatedOutput)
		}
	}
	if diffText == "" && strings.TrimSpace(turnDiff) != "" {
		if len(itemPaths) > 0 {
			diffText = filterUnifiedDiffForPaths(turnDiff, itemPaths, wsPath)
		} else if strings.TrimSpace(grantRoot) != "" {
			diffText = filterUnifiedDiffForPaths(turnDiff, []string{grantRoot}, wsPath)
		}
	}
	if strings.TrimSpace(diffText) == "" {
		previewUnavailable = true
	}
	return targetPath, diffText, previewUnavailable
}

// HandleServerRequestForEpoch processes a server-initiated request only if epoch matches the current connection generation.
func (s *StateStore) HandleServerRequestForEpoch(epoch uint64, rawID json.RawMessage, method string, params json.RawMessage) {
	if s == nil {
		return
	}
	if epoch != 0 {
		s.mu.Lock()
		stale := epoch != s.connEpoch
		s.mu.Unlock()
		if stale {
			return
		}
	}
	s.handleServerRequestInternal(epoch, rawID, method, params)
}

// HandleServerRequest intercepts server-initiated JSON-RPC approval/question requests.
func (s *StateStore) HandleServerRequest(rawID json.RawMessage, method string, params json.RawMessage) {
	s.handleServerRequestInternal(0, rawID, method, params)
}

func canonicalApprovalParamsDigest(params json.RawMessage) string {
	var obj map[string]any
	if err := json.Unmarshal(params, &obj); err != nil || obj == nil {
		return strings.TrimSpace(string(params))
	}
	delete(obj, "startedAtMs")
	b, err := json.Marshal(obj)
	if err != nil {
		return strings.TrimSpace(string(params))
	}
	return string(b)
}

func computeApprovalFingerprint(
	method, kind, tid, turnID, itemID, commandStr string,
	commandRaw json.RawMessage,
	wsPath, targetPath, grantRoot, reason string,
	questions, amendment json.RawMessage,
	isBlocking bool,
	preview *proxy.ApprovalPreviewDetails,
	params json.RawMessage,
) string {
	h := sha256.New()
	writeField := func(tag, val string) {
		_, _ = fmt.Fprintf(h, "%s=%d:%s\n", tag, len(val), val)
	}
	writeField("method", method)
	writeField("kind", kind)
	writeField("tid", tid)
	writeField("turn", turnID)
	writeField("item", itemID)
	writeField("cmd", commandStr)
	writeField("cmd_raw", strings.TrimSpace(string(commandRaw)))
	writeField("cwd", wsPath)
	writeField("target", targetPath)
	writeField("grant", grantRoot)
	writeField("reason", reason)
	writeField("questions", strings.TrimSpace(string(questions)))
	writeField("amendment", strings.TrimSpace(string(amendment)))
	writeField("blocking", fmt.Sprintf("%t", isBlocking))
	if preview != nil {
		writeField("diff_preview", preview.DiffPreview)
		writeField("display_path", preview.DisplayPath)
		writeField("preview_unavail", fmt.Sprintf("%t", preview.PreviewUnavailable))
	}
	writeField("params", canonicalApprovalParamsDigest(params))
	return hex.EncodeToString(h.Sum(nil))
}

func decodeApprovalCommandField(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str
	}
	var arr []string
	if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
		return strings.Join(arr, " ")
	}
	return strings.TrimSpace(string(raw))
}

func (s *StateStore) supersedeApprovalLocked(prevKey string, prev *approvalRecord, nowMs int64) (dismissThreadID string) {
	if prev == nil || prev.casState == ApprovalResolved {
		if prev != nil {
			prev.superseded = true
		}
		return ""
	}
	prev.superseded = true
	prev.casState = ApprovalResolved
	prev.disconnected = false
	prev.resolvedAt = time.Now()
	if prev.rpcIDKey != "" && s.approvalsByRPCID[prev.rpcIDKey] == prevKey {
		delete(s.approvalsByRPCID, prev.rpcIDKey)
	}
	if prev.baseSlot != "" && s.activeApprovalBySlot[prev.baseSlot] == prevKey {
		delete(s.activeApprovalBySlot, prev.baseSlot)
	}
	s.resolvedApprovalOrder = append(s.resolvedApprovalOrder, prevKey)
	s.broadcastImmediateLocked(WSEvent{
		Type:        "approval_resolved",
		TS:          nowMs,
		ThreadID:    prev.pub.ThreadID,
		TurnID:      prev.pub.TurnID,
		ItemID:      prev.pub.ItemID,
		ApprovalKey: prevKey,
		ApprovalRev: prev.approvalRev,
	})
	return prev.pub.ThreadID
}

func (s *StateStore) handleServerRequestInternal(epoch uint64, rawID json.RawMessage, method string, params json.RawMessage) {
	nowMs := time.Now().UnixMilli()
	rpcIDKey := normalizeRPCIDKey(rawID)

	var base struct {
		ThreadID                    string          `json:"threadId"`
		TurnID                      string          `json:"turnId"`
		ItemID                      string          `json:"itemId"`
		CommandRaw                  json.RawMessage `json:"command"`
		Cwd                         string          `json:"cwd"`
		GrantRoot                   string          `json:"grantRoot"`
		Path                        string          `json:"path"`
		File                        string          `json:"file"`
		Diff                        string          `json:"diff"`
		Changes                     json.RawMessage `json:"changes"`
		Reason                      string          `json:"reason"`
		Questions                   json.RawMessage `json:"questions"`
		ProposedExecpolicyAmendment json.RawMessage `json:"proposedExecpolicyAmendment"`
		ProposedExecpolicySnake     json.RawMessage `json:"proposed_execpolicy_amendment"`
		IsBlocking                  bool            `json:"isBlocking"`
		StartedAtMs                 int64           `json:"startedAtMs"`
	}
	if json.Unmarshal(params, &base) != nil {
		return
	}
	commandStr := decodeApprovalCommandField(base.CommandRaw)
	amendmentRaw := base.ProposedExecpolicyAmendment
	if len(amendmentRaw) == 0 {
		amendmentRaw = base.ProposedExecpolicySnake
	}
	tid := RawThreadID(base.ThreadID)
	if base.StartedAtMs <= 0 {
		base.StartedAtMs = nowMs
	}

	kind := "command"
	switch method {
	case "item/commandExecution/requestApproval":
		kind = "command"
	case "item/fileChange/requestApproval":
		kind = "file_change"
	case "item/tool/requestUserInput":
		kind = "user_input"
	default:
		kind = "permission"
	}

	baseSlot := fmt.Sprintf("%s_%s_%s", tid, base.TurnID, base.ItemID)
	if tid == "" || base.ItemID == "" {
		baseSlot = "req_" + rpcIDKey
	}

	var dismissedOld []struct{ tid, key string }

	s.mu.Lock()
	if epoch != 0 && epoch != s.connEpoch {
		s.mu.Unlock()
		return
	}
	if rpcIDKey == "" || string(bytes.TrimSpace(rawID)) == "null" || s.isTurnTerminalLocked(tid, base.TurnID) {
		s.mu.Unlock()
		return
	}
	curEpoch := s.connEpoch
	if s.approvalSlotRev == nil {
		s.approvalSlotRev = make(map[string]uint64)
	}
	if s.activeApprovalBySlot == nil {
		s.activeApprovalBySlot = make(map[string]string)
	}
	wsPath := firstNonEmptyStr(strings.TrimSpace(base.Cwd), s.threadCwds[tid])
	title := s.threadTitles[tid]
	var wsPaths []string
	if wsPath != "" {
		wsPaths = []string{wsPath}
	}

	targetPath := base.GrantRoot
	var diffText string
	var previewUnavailable bool
	matchedTurn := s.findTurnStateLocked(tid, base.TurnID)
	if kind == "file_change" {
		var it *activeItemState
		var turnDiff string
		if matchedTurn != nil {
			turnDiff = matchedTurn.diff
			if base.ItemID != "" {
				it = matchedTurn.itemsByID[base.ItemID]
			}
		}
		targetPath, diffText, previewUnavailable = resolvePerItemFileChangePreviewInputs(
			base.Changes,
			firstNonEmptyStr(base.Path, base.File),
			base.Diff,
			it,
			turnDiff,
			base.GrantRoot,
			wsPath,
		)
	} else if matchedTurn != nil && base.ItemID != "" {
		if it := matchedTurn.itemsByID[base.ItemID]; it != nil && it.cmdOut != nil {
			diffText, _ = it.cmdOut.String()
		}
	}

	preview := proxy.BuildGenericApprovalPreview(kind, commandStr, wsPath, targetPath, diffText, wsPaths)
	if kind == "file_change" && previewUnavailable {
		if preview == nil {
			preview = &proxy.ApprovalPreviewDetails{RiskLevel: "low"}
		}
		preview.PreviewUnavailable = true
		preview.DiffPreview = ""
		if preview.DisplayPath == "" && targetPath != "" {
			preview.DisplayPath = normalizeDiffRelPath(targetPath, wsPath)
		}
	}

	effectiveGrantRoot := firstNonEmptyStr(base.GrantRoot, targetPath)
	fp := computeApprovalFingerprint(
		method, kind, tid, base.TurnID, base.ItemID, commandStr,
		base.CommandRaw,
		wsPath, targetPath, effectiveGrantRoot, base.Reason,
		base.Questions, amendmentRaw,
		base.IsBlocking, preview, params,
	)

	prevKey := s.activeApprovalBySlot[baseSlot]
	if prevKey == "" {
		if _, exists := s.approvalsByKey[baseSlot]; exists {
			prevKey = baseSlot
		}
	}
	prev := s.approvalsByKey[prevKey]

	isRebindFromDisconnect := false
	var approvalKey string
	var approvalRev uint64

	if prev != nil && !prev.superseded && prev.casState != ApprovalResolved {
		isDisc := prev.disconnected || (prev.submittedConn != nil && prev.submittedConn.isClosed())
		if !isDisc && prev.connEpoch == curEpoch && prev.rpcIDKey == rpcIDKey && rpcIDKey != "" && prev.fingerprint == fp && bytes.Equal(bytes.TrimSpace(rawID), bytes.TrimSpace(prev.pub.RPCID)) {
			// Exact idempotent duplicate delivery of the same live request.
			s.mu.Unlock()
			return
		}
		if isDisc && prev.fingerprint == fp {
			// Exact post-disconnect replay of the identical unresolved approval request (C08 / C17).
			isRebindFromDisconnect = true
			approvalKey = prevKey
			approvalRev = prev.approvalRev
			if approvalRev == 0 {
				approvalRev = 1
			}
			if prev.rpcIDKey != "" && prev.rpcIDKey != rpcIDKey && s.approvalsByRPCID[prev.rpcIDKey] == prevKey {
				delete(s.approvalsByRPCID, prev.rpcIDKey)
			}
			if prev.pub.StartedAtMs > 0 {
				base.StartedAtMs = prev.pub.StartedAtMs
			}
		} else {
			// F01: Different RPC ID, connection generation, or approval payload on the same slot ->
			// immediately supersede & revoke the old approval key and mint a distinct new key.
			if dTid := s.supersedeApprovalLocked(prevKey, prev, nowMs); dTid != "" {
				dismissedOld = append(dismissedOld, struct{ tid, key string }{tid: dTid, key: prevKey})
			}
		}
	} else if prev != nil {
		prev.superseded = true
	}

	// Also supersede any other active approval that previously held this same RPC ID on the current connection.
	if rpcIDKey != "" {
		if existingForRPC := s.approvalsByRPCID[rpcIDKey]; existingForRPC != "" && existingForRPC != approvalKey {
			if otherRec := s.approvalsByKey[existingForRPC]; otherRec != nil && otherRec.casState != ApprovalResolved {
				if dTid := s.supersedeApprovalLocked(existingForRPC, otherRec, nowMs); dTid != "" {
					dismissedOld = append(dismissedOld, struct{ tid, key string }{tid: dTid, key: existingForRPC})
				}
			}
		}
	}

	if !isRebindFromDisconnect {
		approvalRev = s.approvalSlotRev[baseSlot] + 1
		s.approvalSlotRev[baseSlot] = approvalRev
		if approvalRev == 1 && s.approvalsByKey[baseSlot] == nil {
			approvalKey = baseSlot
		} else {
			approvalKey = fmt.Sprintf("%s__r%d_%s", baseSlot, approvalRev, fp[:8])
		}
	}

	pa := PendingApproval{
		ApprovalKey:  approvalKey,
		ApprovalRev:  approvalRev,
		ConnEpoch:    curEpoch,
		RequestID:    rpcIDKey,
		ContentHash:  fp,
		PreviewToken: rand.Text(),
		RPCID:        append(json.RawMessage(nil), rawID...),
		Method:       method,
		Kind:         kind,
		ThreadID:     tid,
		CascadeID:    FormatCascadeID(tid),
		TurnID:       base.TurnID,
		ItemID:       base.ItemID,
		Command:      commandStr,
		Cwd:          wsPath,
		GrantRoot:    effectiveGrantRoot,
		Reason:       base.Reason,
		Questions:    append(json.RawMessage(nil), base.Questions...),
		IsBlocking:   base.IsBlocking,
		StartedAtMs:  base.StartedAtMs,
		Preview:      preview,
	}

	s.approvalsByKey[approvalKey] = &approvalRecord{
		pub:               pa,
		baseSlot:          baseSlot,
		approvalRev:       approvalRev,
		connEpoch:         curEpoch,
		fingerprint:       fp,
		rpcIDKey:          rpcIDKey,
		casState:          ApprovalPending,
		superseded:        false,
		disconnected:      false,
		wireSent:          false,
		submittedConn:     nil,
		reconnectObserved: true,
	}
	s.activeApprovalBySlot[baseSlot] = approvalKey
	if rpcIDKey != "" {
		s.approvalsByRPCID[rpcIDKey] = approvalKey
	}
	s.evictResolvedApprovalsLocked()
	actChanged, actVal, _ := s.syncActivitySignalLocked()
	paCopy := pa
	s.broadcastImmediateLocked(WSEvent{
		Type:        "approval_requested",
		TS:          nowMs,
		ThreadID:    tid,
		TurnID:      base.TurnID,
		ItemID:      base.ItemID,
		ApprovalKey: approvalKey,
		ApprovalRev: approvalRev,
		Approval:    &paCopy,
	})
	s.mu.Unlock()

	slog.Info("[CodexRPC] approval requested",
		"engine", EngineName,
		"method", method,
		"thread_id", tid,
		"turn_id", base.TurnID,
		"approval_key", approvalKey,
		"approval_rev", approvalRev,
		"rebound", isRebindFromDisconnect,
	)

	if s.cb.OnDismissApproval != nil {
		for _, d := range dismissedOld {
			s.enqueueDismissApproval(d.tid, d.key)
		}
	}
	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}

	if !isRebindFromDisconnect {
		s.clearPendingApprovalDismiss(tid, approvalKey)
	}
	if !isRebindFromDisconnect && s.hasAlertCallback() && tid != "" {
		summary := firstNonEmptyStr(commandStr, targetPath, base.GrantRoot, base.Reason, "等待审批确认")
		highRisk := preview != nil && preview.RiskLevel == "high"
		dedupKey := approvalKey
		if rpcIDKey != "" && approvalKey != "req_"+rpcIDKey {
			dedupKey = approvalKey + ":" + rpcIDKey
		}
		s.enqueueApprovalAlertWithDedupRev("action", tid, title, summary, 0, highRisk, dedupKey, approvalKey, approvalRev, rpcIDKey)
	}
}

// SubmitApproval executes the two-phase CAS transition Pending -> Submitting -> Resolved.
func (s *StateStore) SubmitApproval(
	conn *rpcConn,
	approvalKey string,
	decision string,
	answers json.RawMessage,
	isGuestLAN bool,
) (res ApprovalSubmitResult, err error) {
	return s.SubmitApprovalWithExpectation(conn, approvalKey, decision, answers, isGuestLAN, ApprovalSubmitExpectation{})
}

// SubmitApprovalWithExpectation atomically verifies approvalKey, connection epoch, request ID, and revision
// before replying to the exact server-initiated JSON-RPC request ID at most once (F01).
func (s *StateStore) SubmitApprovalWithExpectation(
	conn *rpcConn,
	approvalKey string,
	decision string,
	answers json.RawMessage,
	isGuestLAN bool,
	exp ApprovalSubmitExpectation,
) (res ApprovalSubmitResult, err error) {
	decision = strings.TrimSpace(decision)
	if isGuestLAN && (decision == "acceptForSession" || strings.Contains(strings.ToLower(decision), "danger")) {
		return ApprovalSubmitResult{}, ErrGuestSessionForbidden
	}

	s.mu.Lock()
	key := strings.TrimSpace(approvalKey)
	rec, ok := s.approvalsByKey[key]
	if !ok && !exp.RequirePreview {
		if mapped, exists := s.approvalsByRPCID[key]; exists {
			if cand := s.approvalsByKey[mapped]; cand != nil && !cand.superseded {
				key = mapped
				rec = cand
				ok = true
			}
		}
	}
	if !ok || rec == nil {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalNotFound
	}
	if exp.RequirePreview && rec.pub.Kind != "user_input" {
		switch decision {
		case "accept", "acceptForSession", "decline", "cancel":
		default:
			s.mu.Unlock()
			return ApprovalSubmitResult{}, ErrInvalidApprovalDecision
		}
	}
	// A rejected preview must not reserve the record or the RPC writer.
	// Recheck it once more after waiting for the writer below.
	if rec.superseded || !exp.canReply(&rec.pub) ||
		(exp.ContentHash != "" && exp.ContentHash != rec.pub.ContentHash) ||
		(rec.casState != ApprovalResolved && s.isTurnTerminalLocked(rec.pub.ThreadID, rec.pub.TurnID)) {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalStale
	}
	if exp.ApprovalRev > 0 && rec.approvalRev != exp.ApprovalRev {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalStale
	}
	if exp.ConnEpoch > 0 && rec.connEpoch != exp.ConnEpoch {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalStale
	}
	if reqExp := strings.TrimSpace(exp.RequestID); reqExp != "" && rec.rpcIDKey != reqExp {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalStale
	}
	if rec.baseSlot != "" {
		if activeKey := s.activeApprovalBySlot[rec.baseSlot]; activeKey != "" && activeKey != key {
			s.mu.Unlock()
			return ApprovalSubmitResult{}, ErrApprovalStale
		}
	}
	if rec.casState == ApprovalResolved {
		wireWasSent := rec.wireSent
		s.mu.Unlock()
		if !wireWasSent {
			return ApprovalSubmitResult{}, ErrApprovalStale
		}
		return ApprovalSubmitResult{
			Status:           "resolved",
			AlreadySubmitted: true,
			AlreadyResolved:  true,
		}, nil
	}
	if rec.disconnected || len(bytes.TrimSpace(rec.pub.RPCID)) == 0 {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrConnClosed
	}
	if rec.connEpoch != 0 && rec.connEpoch != s.connEpoch {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalStale
	}
	if rec.rpcIDKey != "" && s.approvalsByRPCID[rec.rpcIDKey] != key {
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrApprovalStale
	}
	if rec.casState == ApprovalSubmitting {
		alreadySent := rec.wireSent
		s.mu.Unlock()
		if alreadySent {
			return ApprovalSubmitResult{
				Status:           "submitting",
				AlreadySubmitted: true,
				AlreadyResolved:  true,
			}, nil
		}
		return ApprovalSubmitResult{}, ErrApprovalConflict
	}
	rec.casState = ApprovalSubmitting
	rec.wireSent = false
	rec.disconnected = false
	rec.reconnectObserved = false
	rec.submittedConn = conn
	rec.pub.Status = "submitting"
	rawID := append(json.RawMessage(nil), rec.pub.RPCID...)
	kind := rec.pub.Kind
	lockedRev := rec.approvalRev
	s.mu.Unlock()

	if conn == nil {
		s.mu.Lock()
		if r2 := s.approvalsByKey[key]; r2 == rec && !r2.superseded && r2.approvalRev == lockedRev && r2.casState == ApprovalSubmitting && !r2.wireSent {
			r2.casState = ApprovalPending
			r2.submittedConn = nil
			r2.pub.Status = ""
		}
		s.mu.Unlock()
		return ApprovalSubmitResult{}, ErrConnClosed
	}

	var respPayload any
	if kind == "user_input" {
		if len(answers) == 0 {
			answers = json.RawMessage(`{}`)
		}
		respPayload = map[string]any{"answers": answers}
	} else {
		if decision == "" {
			decision = "accept"
		}
		respPayload = map[string]any{"decision": decision}
	}

	commit := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		current := s.approvalsByKey[key]
		if current != rec || rec.superseded || rec.disconnected || rec.submittedConn != conn ||
			rec.casState != ApprovalSubmitting || rec.connEpoch != s.connEpoch ||
			s.approvalsByRPCID[rec.rpcIDKey] != key || s.activeApprovalBySlot[rec.baseSlot] != key ||
			s.isTurnTerminalLocked(rec.pub.ThreadID, rec.pub.TurnID) || !exp.canReply(&rec.pub) {
			return ErrApprovalStale
		}
		return nil
	}
	if wErr := conn.respondChecked(rawID, respPayload, nil, commit); wErr != nil {
		s.mu.Lock()
		if r2 := s.approvalsByKey[key]; r2 == rec && !r2.superseded && r2.approvalRev == lockedRev && r2.casState == ApprovalSubmitting && !r2.wireSent {
			r2.casState = ApprovalPending
			r2.submittedConn = nil
			r2.pub.Status = ""
		}
		s.mu.Unlock()
		return ApprovalSubmitResult{}, wErr
	}

	s.mu.Lock()
	var alreadyConfirmed bool
	if r2 := s.approvalsByKey[key]; r2 == rec && r2.approvalRev == lockedRev {
		r2.wireSent = true
		if r2.casState == ApprovalResolved {
			alreadyConfirmed = true
		}
	}
	s.mu.Unlock()

	if alreadyConfirmed {
		return ApprovalSubmitResult{
			Status:          "resolved",
			AlreadyResolved: false,
		}, nil
	}
	return ApprovalSubmitResult{
		Status:          "submitting",
		AlreadyResolved: false,
	}, nil
}

func (s *StateStore) markApprovalResolved(key, tid, turnID, itemID string) {
	s.resolveApproval(key, tid, turnID, itemID, 0, nil)
}
func (s *StateStore) resolveApproval(key, tid, turnID, itemID string, epoch uint64, rawID json.RawMessage) {
	rpcKey := normalizeRPCIDKey(rawID)
	nowMs := time.Now().UnixMilli()
	s.mu.Lock()
	if rpcKey != "" {
		key = s.approvalsByRPCID[rpcKey]
	}
	rec := s.approvalsByKey[key]
	if rec == nil || rec.casState == ApprovalResolved ||
		(tid != "" && rec.pub.ThreadID != tid) || (turnID != "" && rec.pub.TurnID != turnID) || (itemID != "" && rec.pub.ItemID != itemID) ||
		(epoch != 0 && s.connEpoch != epoch) ||
		(rpcKey != "" && (rec.disconnected || rec.connEpoch != s.connEpoch || rec.rpcIDKey != rpcKey || !bytes.Equal(bytes.TrimSpace(rawID), bytes.TrimSpace(rec.pub.RPCID)))) {
		s.mu.Unlock()
		return
	}
	rec.casState = ApprovalResolved
	rec.disconnected = false
	rec.resolvedAt = time.Now()
	resolvedRev := rec.approvalRev
	if rec.baseSlot != "" && s.activeApprovalBySlot[rec.baseSlot] == key {
		delete(s.activeApprovalBySlot, rec.baseSlot)
	}
	s.resolvedApprovalOrder = append(s.resolvedApprovalOrder, key)
	s.evictResolvedApprovalsLocked()
	if tid == "" {
		tid = rec.pub.ThreadID
	}
	if turnID == "" {
		turnID = rec.pub.TurnID
	}
	if itemID == "" {
		itemID = rec.pub.ItemID
	}
	hasOtherPendingForThread := false
	for _, other := range s.approvalsByKey {
		if other != nil && other.casState != ApprovalResolved && other.pub.ThreadID == tid {
			hasOtherPendingForThread = true
			break
		}
	}
	if !hasOtherPendingForThread {
		delete(s.threadsWaitingApproval, tid)
	}
	actChanged, actVal, _ := s.syncActivitySignalLocked()
	s.broadcastImmediateLocked(WSEvent{
		Type:        "approval_resolved",
		TS:          nowMs,
		ThreadID:    tid,
		TurnID:      turnID,
		ItemID:      itemID,
		ApprovalKey: key,
		ApprovalRev: resolvedRev,
	})
	s.mu.Unlock()

	if actChanged && s.cb.OnActivityChange != nil {
		s.cb.OnActivityChange(actVal)
	}
	if s.cb.OnStatusChanged != nil {
		s.cb.OnStatusChanged()
	}
	if s.cb.OnDismissApproval != nil && tid != "" {
		s.enqueueDismissApproval(tid, key)
	}
}

// HandleNotificationForEpoch processes a notification only if epoch matches the current connection generation (C03).
func (s *StateStore) HandleNotificationForEpoch(epoch uint64, method string, params json.RawMessage) {
	if s == nil {
		return
	}
	if epoch != 0 {
		s.mu.Lock()
		stale := epoch != s.connEpoch
		s.mu.Unlock()
		if stale {
			return
		}
	}
	s.handleNotificationInternal(epoch, method, params)
}

// HandleNotification processes server notifications and updates active turn state non-blockingly.
func (s *StateStore) HandleNotification(method string, params json.RawMessage) {
	s.handleNotificationInternal(0, method, params)
}

func (s *StateStore) handleNotificationInternal(epoch uint64, method string, params json.RawMessage) {
	nowMs := time.Now().UnixMilli()

	checkEpochLocked := func() bool {
		return epoch == 0 || epoch == s.connEpoch
	}

	switch method {
	case "thread/started":
		var p struct {
			Thread ThreadDetail `json:"thread"`
		}
		if json.Unmarshal(params, &p) == nil && p.Thread.ID != "" {
			tid := RawThreadID(p.Thread.ID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			s.loadedThreads[tid] = true
			if IsSubagentThread(&p.Thread) {
				parentID := RawThreadID(firstNonEmptyStr(p.Thread.ParentThreadID, p.Thread.AttachedToThreadID))
				s.markSubagentThreadLocked(tid, parentID)
				if parentID != "" {
					s.setSubagentActiveLocked(parentID, tid, true)
				}
				s.mu.Unlock()
				return
			}
			if !s.subagentThreads[tid] {
				if s.topLevelThreads == nil {
					s.topLevelThreads = make(map[string]bool)
				}
				s.topLevelThreads[tid] = true
			}
			if p.Thread.Name != "" {
				s.threadTitles[tid] = p.Thread.Name
			} else if p.Thread.Preview != "" && s.threadTitles[tid] == "" {
				s.threadTitles[tid] = p.Thread.Preview
			}
			if p.Thread.Cwd != "" {
				s.threadCwds[tid] = p.Thread.Cwd
			}
			s.broadcastImmediateLocked(WSEvent{Type: "threads_changed", TS: nowMs, ThreadID: tid})
			s.mu.Unlock()
			if s.cb.OnNewThread != nil {
				s.cb.OnNewThread(tid)
			}
			if s.cb.OnThreadsDirty != nil {
				s.cb.OnThreadsDirty()
			}
		}

	case "thread/archived", "thread/unarchived", "thread/name/updated":
		var p struct {
			ThreadID string `json:"threadId"`
			Name     string `json:"name"`
			Thread   struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"thread"`
		}
		if json.Unmarshal(params, &p) == nil {
			tid := RawThreadID(firstNonEmptyStr(p.ThreadID, p.Thread.ID))
			cleanName := strings.TrimSpace(firstNonEmptyStr(p.Name, p.Thread.Name))
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			if method == "thread/archived" && tid != "" {
				delete(s.loadedThreads, tid)
			}
			if method == "thread/name/updated" && tid != "" && cleanName != "" {
				s.threadTitles[tid] = cleanName
			}
			s.broadcastImmediateLocked(WSEvent{Type: "threads_changed", TS: nowMs, ThreadID: tid})
			s.mu.Unlock()
			if s.cb.OnThreadsDirty != nil {
				s.cb.OnThreadsDirty()
			}
		}

	case "serverRequest/resolved":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
			ThreadID  string          `json:"threadId"`
			TurnID    string          `json:"turnId"`
			ItemID    string          `json:"itemId"`
		}
		if json.Unmarshal(params, &p) == nil {
			rpcKey := normalizeRPCIDKey(p.RequestID)
			if rpcKey != "" {
				s.resolveApproval("", RawThreadID(p.ThreadID), p.TurnID, p.ItemID, epoch, p.RequestID)
			}
		}

	case "turn/started":
		var p struct {
			ThreadID string `json:"threadId"`
			Turn     struct {
				ID                 string `json:"id"`
				ClientSubmissionID string `json:"clientSubmissionId"`
				Status             string `json:"status"`
			} `json:"turn"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
			if p.Turn.Status != "" && isTurnStatusTerminal(p.Turn.Status) {
				return
			}
			tid := RawThreadID(p.ThreadID)
			turnID := strings.TrimSpace(p.Turn.ID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			if turnID != "" && s.completedTurns != nil {
				if meta, exists := s.completedTurns[tid+":"+turnID]; exists && isTurnStatusInterruptedLike(meta.status) {
					delete(s.completedTurns, tid+":"+turnID)
					delete(s.recentTurns, tid+":"+turnID)
				}
			}
			if s.threadLastTerminalAtMs != nil {
				delete(s.threadLastTerminalAtMs, tid)
			}
			at := s.startActiveTurnLocked(tid, turnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			if p.Turn.Status != "" {
				at.status = p.Turn.Status
			}
			if p.Turn.ClientSubmissionID != "" && at.clientSubmissionID == "" {
				at.clientSubmissionID = p.Turn.ClientSubmissionID
			}
			isSubagent := s.subagentThreads[tid]
			if isSubagent {
				if parentID := s.subagentParent[tid]; parentID != "" {
					s.setSubagentActiveLocked(parentID, tid, true)
				}
			}
			isPrimary := s.activeTurns[tid] == at
			var snap TurnSnapshot
			if isPrimary {
				snap = at.snapshot()
			}
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			if isPrimary && !isSubagent {
				s.broadcastImmediateLocked(WSEvent{
					Type:     "turn_updated",
					TS:       nowMs,
					ThreadID: tid,
					TurnID:   turnID,
					Turn:     &snap,
				})
			}
			s.mu.Unlock()

			if isPrimary && !isSubagent {
				slog.Info("[CodexRPC] turn started",
					"engine", EngineName,
					"method", method,
					"thread_id", tid,
					"turn_id", turnID,
				)
			}
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
			if isPrimary && !isSubagent && s.cb.OnStatusChanged != nil {
				s.cb.OnStatusChanged()
			}
			if isPrimary && !isSubagent && s.cb.OnThreadsDirty != nil {
				s.cb.OnThreadsDirty()
			}
		}

	case "turn/completed":
		var p struct {
			ThreadID string `json:"threadId"`
			Turn     struct {
				ID     string          `json:"id"`
				Status string          `json:"status"`
				Error  json.RawMessage `json:"error"`
			} `json:"turn"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
			tid := RawThreadID(p.ThreadID)
			turnID := strings.TrimSpace(p.Turn.ID)
			termStatus := firstNonEmptyStr(p.Turn.Status, "completed")
			var snap TurnSnapshot
			var staleKeys []string
			var title, finalSummary string
			var itemCount int

			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			cur := s.activeTurns[tid]
			if turnID == "" {
				hasIdentifiedOpen := cur != nil && cur.turnID != ""
				if !hasIdentifiedOpen {
					prefix := tid + ":"
					for k, rem := range s.openTurns {
						if strings.HasPrefix(k, prefix) && rem != nil && rem.turnID != "" {
							hasIdentifiedOpen = true
							break
						}
					}
				}
				hasIdentifiedApproval := false
				for _, rec := range s.approvalsByKey {
					if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid && rec.pub.TurnID != "" {
						hasIdentifiedApproval = true
						break
					}
				}
				if cur == nil || hasIdentifiedOpen || hasIdentifiedApproval {
					// F10: Unattributed completion (missing turn.id) must NEVER guess or wipe identified turns/approvals.
					s.broadcastImmediateLocked(WSEvent{Type: "threads_changed", TS: nowMs, ThreadID: tid})
					s.mu.Unlock()
					return
				}
			}
			firstTerminal := s.markTurnTerminalLocked(tid, turnID, termStatus, nowMs)
			title = s.threadTitles[tid]
			closedOpen := false
			var at *activeTurnState
			if turnID != "" {
				if ot := s.openTurns[tid+":"+turnID]; ot != nil {
					at = ot
					closedOpen = true
					delete(s.openTurns, tid+":"+turnID)
				}
			}
			matchesPrimary := cur != nil && ((turnID == "" && cur.turnID == "") || (turnID != "" && (cur.turnID == "" || cur.turnID == turnID)))
			if matchesPrimary {
				if at == nil {
					at = cur
				}
				closedOpen = true
				if at.turnID == "" && turnID != "" {
					at.turnID = turnID
				}
				if at.turnID != "" {
					delete(s.openTurns, tid+":"+at.turnID)
				}
				delete(s.activeTurns, tid)
				// If another open turn still exists on this thread, promote the latest remaining open turn.
				var fallback *activeTurnState
				var fallbackSeq uint64
				prefix := tid + ":"
				for k, rem := range s.openTurns {
					if strings.HasPrefix(k, prefix) && rem != nil {
						remSeq := s.turnStartSeq[tid+":"+rem.turnID]
						if fallback == nil || remSeq > fallbackSeq || (remSeq == fallbackSeq && rem.startedAtMs >= fallback.startedAtMs) {
							fallback = rem
							fallbackSeq = remSeq
						}
					}
				}
				if fallback != nil {
					s.activeTurns[tid] = fallback
				}
			} else if at == nil {
				if turnID != "" {
					at = s.recentTurns[tid+":"+turnID]
				}
				if at == nil {
					at = &activeTurnState{
						threadID:  tid,
						turnID:    turnID,
						itemsByID: make(map[string]*activeItemState),
					}
				}
			}
			if !s.hasOpenTurnForThreadLocked(tid) {
				delete(s.threadsWaitingApproval, tid)
				if s.threadLastTerminalAtMs == nil {
					s.threadLastTerminalAtMs = make(map[string]int64)
				}
				s.threadLastTerminalAtMs[tid] = nowMs
			}
			at.status = termStatus
			at.pendingSteers = nil
			rawErrTrim := strings.TrimSpace(string(p.Turn.Error))
			if len(p.Turn.Error) > 0 && rawErrTrim != "null" {
				at.errRaw = append(json.RawMessage(nil), p.Turn.Error...)
			} else if strings.EqualFold(strings.TrimSpace(termStatus), "completed") {
				at.errRaw = nil
			}
			if firstTerminal || at.completedAtMs <= 0 {
				at.completedAtMs = nowMs
			}
			snap = at.snapshot()
			resolvedTurnID := firstNonEmptyStr(strings.TrimSpace(at.turnID), turnID)
			itemCount = len(snap.Items)
			for i := len(snap.Items) - 1; i >= 0; i-- {
				if snap.Items[i].Type == "agentMessage" && strings.TrimSpace(snap.Items[i].Text) != "" {
					finalSummary = strings.TrimSpace(snap.Items[i].Text)
					break
				}
			}
			if firstTerminal {
				if at.turnID != "" {
					s.storeRecentTurnLocked(tid+":"+at.turnID, at)
				} else {
					at.compactForRecentCacheLocked()
				}
			}
			for k, rec := range s.approvalsByKey {
				if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == tid &&
					((turnID != "" && rec.pub.TurnID == turnID) || (turnID == "" && rec.pub.TurnID == "")) {
					staleKeys = append(staleKeys, k)
				}
			}
			isSubagent := s.subagentThreads[tid]
			if isSubagent {
				s.clearActiveSubagentEverywhereLocked(tid)
			}
			stLower := strings.ToLower(strings.TrimSpace(snap.Status))
			hasSnapErr := len(snap.Error) > 0 && strings.TrimSpace(string(snap.Error)) != "null"
			alertKind := ""
			if stLower == "failed" || stLower == "error" || hasSnapErr {
				alertKind = "error"
			} else if stLower != "interrupted" && stLower != "cancelled" && stLower != "canceled" {
				alertKind = "done"
			}
			shouldAlert := false
			if !isSubagent && alertKind != "" {
				deferDone := alertKind == "done" && (s.hasOpenTurnForThreadLocked(tid) ||
					s.hasPendingApprovalForThreadLocked(tid) ||
					s.hasActiveSubagentsLocked(tid))
				if !deferDone {
					shouldAlert = s.markTurnAlertedLocked(tid, resolvedTurnID)
				}
			}
			actChanged, actVal, nowIdle := s.syncActivitySignalLocked()
			if !firstTerminal && !closedOpen && len(staleKeys) == 0 && !shouldAlert && !actChanged {
				s.mu.Unlock()
				return
			}
			if !isSubagent && (firstTerminal || closedOpen) {
				boundedSnap := boundTurnForWSBroadcast(snap)
				s.broadcastImmediateLocked(WSEvent{
					Type:     "turn_updated",
					TS:       nowMs,
					ThreadID: tid,
					TurnID:   turnID,
					Turn:     &boundedSnap,
				})
				s.broadcastImmediateLocked(WSEvent{Type: "threads_changed", TS: nowMs, ThreadID: tid})
			}
			if !firstTerminal && !closedOpen {
				nowIdle = false
			}
			s.mu.Unlock()

			for _, k := range staleKeys {
				s.markApprovalResolved(k, tid, turnID, "")
			}

			if firstTerminal && !isSubagent {
				slog.Info("[CodexRPC] turn completed",
					"engine", EngineName,
					"method", method,
					"thread_id", tid,
					"turn_id", turnID,
					"status", snap.Status,
				)
			}

			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
			if !isSubagent && (firstTerminal || closedOpen || len(staleKeys) > 0) && s.cb.OnStatusChanged != nil {
				s.cb.OnStatusChanged()
			}
			if !isSubagent && (firstTerminal || closedOpen) && s.cb.OnThreadsDirty != nil {
				s.cb.OnThreadsDirty()
			}

			if shouldAlert && s.hasAlertCallback() && tid != "" {
				dedupKey := ""
				if resolvedTurnID != "" {
					dedupKey = resolvedTurnID + ":" + alertKind
				}
				if alertKind == "error" {
					errSummary := extractErrorSummary(snap.Error, finalSummary)
					s.enqueueAlertWithDedup("error", tid, title, errSummary, itemCount, false, dedupKey)
				} else {
					s.enqueueAlertWithDedup("done", tid, title, finalSummary, itemCount, false, dedupKey)
				}
			}
			if nowIdle && s.cb.OnAllTurnsIdle != nil {
				s.cb.OnAllTurnsIdle()
			}
		}

	case "turn/diff/updated":
		var p struct {
			ThreadID string `json:"threadId"`
			TurnID   string `json:"turnId"`
			Diff     string `json:"diff"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
			tid := RawThreadID(p.ThreadID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			at.diff = p.Diff
			snap := at.snapshot()
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastImmediateLocked(WSEvent{Type: "turn_updated", TS: nowMs, ThreadID: tid, TurnID: p.TurnID, Turn: &snap})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "turn/plan/updated":
		var p struct {
			ThreadID string          `json:"threadId"`
			TurnID   string          `json:"turnId"`
			Plan     json.RawMessage `json:"plan"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
			tid := RawThreadID(p.ThreadID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			at.plan = append(json.RawMessage(nil), p.Plan...)
			snap := at.snapshot()
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastImmediateLocked(WSEvent{Type: "turn_updated", TS: nowMs, ThreadID: tid, TurnID: p.TurnID, Turn: &snap})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "thread/tokenUsage/updated":
		var p struct {
			ThreadID   string          `json:"threadId"`
			TurnID     string          `json:"turnId"`
			TokenUsage json.RawMessage `json:"tokenUsage"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
			tid := RawThreadID(p.ThreadID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			if at := s.findTurnStateLocked(tid, p.TurnID); at != nil {
				at.tokenUsage = append(json.RawMessage(nil), p.TokenUsage...)
			}
			s.mu.Unlock()
		}

	case "item/started", "item/completed":
		var p struct {
			ThreadID string          `json:"threadId"`
			TurnID   string          `json:"turnId"`
			Item     json.RawMessage `json:"item"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && len(p.Item) > 0 {
			var parsed TurnItemSnapshot
			if json.Unmarshal(p.Item, &parsed) == nil && parsed.ID != "" {
				tid := RawThreadID(p.ThreadID)
				var staleApprovalKey string
				s.mu.Lock()
				if !checkEpochLocked() {
					s.mu.Unlock()
					return
				}
				s.observeSubagentItemLocked(tid, p.Item, method == "item/completed")
				if method == "item/completed" {
					baseSlot := fmt.Sprintf("%s_%s_%s", tid, p.TurnID, parsed.ID)
					candKey := s.activeApprovalBySlot[baseSlot]
					if candKey == "" {
						candKey = baseSlot
					}
					if rec := s.approvalsByKey[candKey]; rec != nil && rec.casState != ApprovalResolved {
						staleApprovalKey = candKey
					}
				}
				at := s.lookupTurnForEventLocked(tid, p.TurnID)
				if at == nil {
					s.mu.Unlock()
					if staleApprovalKey != "" {
						s.markApprovalResolved(staleApprovalKey, tid, p.TurnID, parsed.ID)
					}
					return
				}
				if parsed.CreatedAtMs <= 0 {
					parsed.CreatedAtMs = nowMs
				}
				it := at.ensureItem(parsed.ID, parsed.Type)
				it.reconcileFromSnapshotLocked(parsed, method == "item/completed")
				at.reconcilePendingSteersLocked()
				at.lastActivityAtMs = nowMs
				snap := at.snapshot()
				actChanged, actVal, _ := s.syncActivitySignalLocked()
				s.broadcastImmediateLocked(WSEvent{
					Type:     "turn_updated",
					TS:       nowMs,
					ThreadID: tid,
					TurnID:   p.TurnID,
					ItemID:   parsed.ID,
					Turn:     &snap,
				})
				s.mu.Unlock()

				if actChanged && s.cb.OnActivityChange != nil {
					s.cb.OnActivityChange(actVal)
				}
				if staleApprovalKey != "" {
					s.markApprovalResolved(staleApprovalKey, tid, p.TurnID, parsed.ID)
				}
			}
		}

	case "item/agentMessage/delta":
		var p struct {
			ThreadID string `json:"threadId"`
			TurnID   string `json:"turnId"`
			ItemID   string `json:"itemId"`
			Delta    string `json:"delta"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && p.Delta != "" {
			tid := RawThreadID(p.ThreadID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			it := at.ensureItem(p.ItemID, "agentMessage")
			startOff, endOff := it.appendAgentMessageDelta(p.Delta)
			at.lastActivityAtMs = nowMs
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastDeltaLocked(WSEvent{
				Type:        "delta",
				TS:          nowMs,
				ThreadID:    tid,
				TurnID:      p.TurnID,
				ItemID:      p.ItemID,
				DeltaKind:   "agentMessage",
				Delta:       p.Delta,
				StartOffset: startOff,
				EndOffset:   endOff,
				HasOffsets:  true,
			})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "item/plan/delta":
		var p struct {
			ThreadID string `json:"threadId"`
			TurnID   string `json:"turnId"`
			ItemID   string `json:"itemId"`
			Delta    string `json:"delta"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && p.Delta != "" {
			tid := RawThreadID(p.ThreadID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			it := at.ensureItem(p.ItemID, "plan")
			startOff, endOff := it.appendAgentMessageDelta(p.Delta)
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastDeltaLocked(WSEvent{
				Type:        "delta",
				TS:          nowMs,
				ThreadID:    tid,
				TurnID:      p.TurnID,
				ItemID:      p.ItemID,
				DeltaKind:   "plan",
				Delta:       p.Delta,
				StartOffset: startOff,
				EndOffset:   endOff,
				HasOffsets:  true,
			})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "item/reasoning/summaryPartAdded":
		var p struct {
			ThreadID     string `json:"threadId"`
			TurnID       string `json:"turnId"`
			ItemID       string `json:"itemId"`
			SummaryIndex int    `json:"summaryIndex"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && p.ItemID != "" {
			tid := RawThreadID(p.ThreadID)
			idx := p.SummaryIndex
			if idx < 0 {
				idx = 0
			}
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at != nil {
				it := at.ensureItem(p.ItemID, "reasoning")
				it.ensureReasoningSummarySlot(idx)
			}
			s.mu.Unlock()
		}

	case "item/reasoning/summaryTextDelta":
		var p struct {
			ThreadID     string `json:"threadId"`
			TurnID       string `json:"turnId"`
			ItemID       string `json:"itemId"`
			SummaryIndex int    `json:"summaryIndex"`
			Delta        string `json:"delta"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && p.Delta != "" {
			tid := RawThreadID(p.ThreadID)
			idx := p.SummaryIndex
			if idx < 0 {
				idx = 0
			}
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			it := at.ensureItem(p.ItemID, "reasoning")
			startOff, endOff := it.appendReasoningSummaryDelta(idx, p.Delta)
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastDeltaLocked(WSEvent{
				Type:        "delta",
				TS:          nowMs,
				ThreadID:    tid,
				TurnID:      p.TurnID,
				ItemID:      p.ItemID,
				DeltaKind:   "reasoningSummary",
				Index:       idx,
				Delta:       p.Delta,
				StartOffset: startOff,
				EndOffset:   endOff,
				HasOffsets:  true,
			})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "item/reasoning/textDelta":
		var p struct {
			ThreadID     string `json:"threadId"`
			TurnID       string `json:"turnId"`
			ItemID       string `json:"itemId"`
			ContentIndex int    `json:"contentIndex"`
			Delta        string `json:"delta"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && p.Delta != "" {
			tid := RawThreadID(p.ThreadID)
			idx := p.ContentIndex
			if idx < 0 {
				idx = 0
			}
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			it := at.ensureItem(p.ItemID, "reasoning")
			startOff, endOff := it.appendReasoningContentDelta(idx, p.Delta)
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastDeltaLocked(WSEvent{
				Type:        "delta",
				TS:          nowMs,
				ThreadID:    tid,
				TurnID:      p.TurnID,
				ItemID:      p.ItemID,
				DeltaKind:   "reasoningText",
				Index:       idx,
				Delta:       p.Delta,
				StartOffset: startOff,
				EndOffset:   endOff,
				HasOffsets:  true,
			})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "item/commandExecution/outputDelta", "item/fileChange/outputDelta":
		var p struct {
			ThreadID string `json:"threadId"`
			TurnID   string `json:"turnId"`
			ItemID   string `json:"itemId"`
			Delta    string `json:"delta"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" && p.Delta != "" {
			tid := RawThreadID(p.ThreadID)
			itemType := "commandExecution"
			dKind := "commandOutput"
			if method == "item/fileChange/outputDelta" {
				itemType = "fileChange"
				dKind = "fileChangeOutput"
			}
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			at := s.lookupTurnForEventLocked(tid, p.TurnID)
			if at == nil {
				s.mu.Unlock()
				return
			}
			it := at.ensureItem(p.ItemID, itemType)
			startOff, endOff, trunc := it.appendCommandOutputDelta(p.Delta)
			actChanged, actVal, _ := s.syncActivitySignalLocked()
			s.broadcastDeltaLocked(WSEvent{
				Type:        "delta",
				TS:          nowMs,
				ThreadID:    tid,
				TurnID:      p.TurnID,
				ItemID:      p.ItemID,
				DeltaKind:   dKind,
				Delta:       p.Delta,
				StartOffset: startOff,
				EndOffset:   endOff,
				HasOffsets:  true,
				Truncated:   trunc,
			})
			s.mu.Unlock()
			if actChanged && s.cb.OnActivityChange != nil {
				s.cb.OnActivityChange(actVal)
			}
		}

	case "error":
		var p struct {
			ThreadID  string          `json:"threadId"`
			TurnID    string          `json:"turnId"`
			WillRetry bool            `json:"willRetry"`
			Error     json.RawMessage `json:"error"`
			Message   string          `json:"message"`
		}
		if json.Unmarshal(params, &p) == nil && p.ThreadID != "" {
			if p.WillRetry {
				return
			}
			tid := RawThreadID(p.ThreadID)
			resolvedTurnID := strings.TrimSpace(p.TurnID)
			s.mu.Lock()
			if !checkEpochLocked() {
				s.mu.Unlock()
				return
			}
			isSubagent := s.subagentThreads[tid]
			title := s.threadTitles[tid]
			if at := s.findTurnStateLocked(tid, resolvedTurnID); at != nil {
				if resolvedTurnID == "" {
					resolvedTurnID = strings.TrimSpace(at.turnID)
				}
				if len(p.Error) > 0 && strings.TrimSpace(string(p.Error)) != "null" {
					at.errRaw = append(json.RawMessage(nil), p.Error...)
				}
			}
			shouldAlert := false
			if !isSubagent {
				shouldAlert = s.markTurnAlertedLocked(tid, resolvedTurnID)
			}
			s.mu.Unlock()
			if shouldAlert && s.hasAlertCallback() {
				msg := firstNonEmptyStr(p.Message, extractErrorSummary(p.Error, "Codex 执行异常"))
				dedupKey := ""
				if resolvedTurnID != "" {
					dedupKey = resolvedTurnID + ":error"
				}
				s.enqueueAlertWithDedup("error", tid, title, msg, 0, false, dedupKey)
			}
		}
	}
}

func extractErrorSummary(errRaw json.RawMessage, fallback string) string {
	if len(errRaw) > 0 && string(errRaw) != "null" {
		var s string
		if json.Unmarshal(errRaw, &s) == nil && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
		var obj struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(errRaw, &obj) == nil && strings.TrimSpace(obj.Message) != "" {
			return strings.TrimSpace(obj.Message)
		}
	}
	if strings.TrimSpace(fallback) != "" {
		return strings.TrimSpace(fallback)
	}
	return "任务执行失败"
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func bytesTrimSpace(raw json.RawMessage) []byte {
	return []byte(strings.TrimSpace(string(raw)))
}

// MarkSubagentThread marks childID as a delegated subagent thread so it never produces top-level done/error push alerts.
func (s *StateStore) MarkSubagentThread(childID, parentID string) {
	if s == nil {
		return
	}
	cid := RawThreadID(childID)
	pid := RawThreadID(parentID)
	if cid == "" {
		return
	}
	s.mu.Lock()
	s.markSubagentThreadLocked(cid, pid)
	s.mu.Unlock()
}

func (s *StateStore) markSubagentThreadLocked(cid, pid string) {
	if cid == "" {
		return
	}
	if s.subagentThreads == nil {
		s.subagentThreads = make(map[string]bool)
	}
	s.subagentThreads[cid] = true
	delete(s.topLevelThreads, cid)
	if pid != "" && pid != cid {
		if s.subagentParent == nil {
			s.subagentParent = make(map[string]string)
		}
		s.subagentParent[cid] = pid
	}
}

// MarkTopLevelThread marks tid as a confirmed user-facing top-level thread (unless already identified as a subagent).
func (s *StateStore) MarkTopLevelThread(tid string) {
	if s == nil {
		return
	}
	clean := RawThreadID(tid)
	if clean == "" {
		return
	}
	s.mu.Lock()
	if !s.subagentThreads[clean] {
		if s.topLevelThreads == nil {
			s.topLevelThreads = make(map[string]bool)
		}
		s.topLevelThreads[clean] = true
	}
	s.mu.Unlock()
}

// IsSubagentThread reports whether tid is known to be a delegated subagent thread.
func (s *StateStore) IsSubagentThread(tid string) bool {
	if s == nil {
		return false
	}
	clean := RawThreadID(tid)
	if clean == "" {
		return false
	}
	s.mu.Lock()
	res := s.subagentThreads[clean]
	s.mu.Unlock()
	return res
}

// IsKnownTopLevelThread reports whether tid has been positively confirmed as a top-level user thread.
func (s *StateStore) IsKnownTopLevelThread(tid string) bool {
	if s == nil {
		return false
	}
	clean := RawThreadID(tid)
	if clean == "" {
		return false
	}
	s.mu.Lock()
	res := s.topLevelThreads[clean] && !s.subagentThreads[clean]
	s.mu.Unlock()
	return res
}

func (s *StateStore) setSubagentActiveLocked(parentID, childID string, active bool) {
	pid := RawThreadID(parentID)
	cid := RawThreadID(childID)
	if pid == "" || cid == "" || pid == cid {
		return
	}
	if active {
		if s.activeSubagentsByParent == nil {
			s.activeSubagentsByParent = make(map[string]map[string]bool)
		}
		set := s.activeSubagentsByParent[pid]
		if set == nil {
			set = make(map[string]bool)
			s.activeSubagentsByParent[pid] = set
		}
		set[cid] = true
		return
	}
	if set := s.activeSubagentsByParent[pid]; set != nil {
		delete(set, cid)
		if len(set) == 0 {
			delete(s.activeSubagentsByParent, pid)
		}
	}
}

func (s *StateStore) clearActiveSubagentEverywhereLocked(childID string) {
	cid := RawThreadID(childID)
	if cid == "" {
		return
	}
	if pid := s.subagentParent[cid]; pid != "" {
		s.setSubagentActiveLocked(pid, cid, false)
	}
	for pid, set := range s.activeSubagentsByParent {
		if set[cid] {
			delete(set, cid)
			if len(set) == 0 {
				delete(s.activeSubagentsByParent, pid)
			}
		}
	}
}

func (s *StateStore) hasActiveSubagentsLocked(parentID string) bool {
	return len(s.activeSubagentsByParent[RawThreadID(parentID)]) > 0
}

func (s *StateStore) hasPendingApprovalForThreadLocked(tid string) bool {
	clean := RawThreadID(tid)
	if clean == "" {
		return false
	}
	if s.threadsWaitingApproval[clean] {
		return true
	}
	for _, rec := range s.approvalsByKey {
		if rec != nil && rec.casState != ApprovalResolved && rec.pub.ThreadID == clean {
			return true
		}
	}
	return false
}

func isSubagentStatusActive(status string) (active bool, terminal bool) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pendinginit", "pending_init", "running", "inprogress", "in_progress":
		return true, false
	case "completed", "errored", "error", "failed", "interrupted", "shutdown", "notfound", "not_found":
		return false, true
	default:
		return false, false
	}
}

func isRootAgentPath(raw string) bool {
	p := strings.ToLower(strings.TrimSpace(raw))
	return p == "/root" || p == "root"
}

func (s *StateStore) isSubagentAncestorLocked(candAncestor, nodeID string) bool {
	anc := RawThreadID(candAncestor)
	cur := RawThreadID(nodeID)
	if anc == "" || cur == "" {
		return false
	}
	for depth := 0; depth < 16 && cur != ""; depth++ {
		parent := s.subagentParent[cur]
		if parent == "" {
			return false
		}
		if parent == anc {
			return true
		}
		cur = parent
	}
	return false
}

// markInferredSubagentLocked records a child subagent observed from collab/subAgentActivity items
// without ever poisoning confirmed top-level root threads (e.g. when a subagent reports back to "/root").
func (s *StateStore) markInferredSubagentLocked(cid, pid, agentPath string) bool {
	cleanChild := RawThreadID(cid)
	cleanParent := RawThreadID(pid)
	if cleanChild == "" || cleanParent == "" || cleanChild == cleanParent {
		return false
	}
	if isRootAgentPath(agentPath) {
		return false
	}
	if s.topLevelThreads[cleanChild] {
		return false
	}
	if s.isSubagentAncestorLocked(cleanChild, cleanParent) {
		return false
	}
	s.markSubagentThreadLocked(cleanChild, cleanParent)
	return true
}

// observeSubagentItemLocked inspects collabAgentToolCall and subAgentActivity items emitted on a parent thread
// to immediately register child subagent thread IDs and track whether any subagents remain active.
func (s *StateStore) observeSubagentItemLocked(threadID string, rawItem json.RawMessage, isCompletedEvent bool) {
	if len(rawItem) == 0 {
		return
	}
	var env struct {
		Type              string   `json:"type"`
		Status            string   `json:"status"`
		SenderThreadID    string   `json:"senderThreadId"`
		SenderThreadIDSnk string   `json:"sender_thread_id"`
		ReceiverThreadIDs []string `json:"receiverThreadIds"`
		ReceiverIDsSnk    []string `json:"receiver_thread_ids"`
		AgentsStates      map[string]struct {
			Status string `json:"status"`
		} `json:"agentsStates"`
		AgentsStatesSnk map[string]struct {
			Status string `json:"status"`
		} `json:"agents_states"`
		AgentThreadID    string `json:"agentThreadId"`
		AgentThreadIDSnk string `json:"agent_thread_id"`
		AgentPath        string `json:"agentPath"`
		AgentPathSnk     string `json:"agent_path"`
		Kind             string `json:"kind"`
	}
	if json.Unmarshal(rawItem, &env) != nil {
		return
	}
	typ := strings.ToLower(strings.TrimSpace(env.Type))
	switch typ {
	case "collabagenttoolcall", "collab_agent_tool_call":
		parentID := RawThreadID(firstNonEmptyStr(env.SenderThreadID, env.SenderThreadIDSnk, threadID))
		if parentID == "" {
			return
		}
		receivers := env.ReceiverThreadIDs
		if len(receivers) == 0 {
			receivers = env.ReceiverIDsSnk
		}
		states := env.AgentsStates
		if len(states) == 0 {
			states = env.AgentsStatesSnk
		}
		for _, rawCID := range receivers {
			cid := RawThreadID(rawCID)
			if !s.markInferredSubagentLocked(cid, parentID, "") {
				continue
			}
			if st, ok := states[rawCID]; ok {
				active, term := isSubagentStatusActive(st.Status)
				if active {
					s.setSubagentActiveLocked(parentID, cid, true)
				} else if term {
					s.setSubagentActiveLocked(parentID, cid, false)
				}
			} else if !isCompletedEvent {
				s.setSubagentActiveLocked(parentID, cid, true)
			}
		}
		for rawCID, st := range states {
			cid := RawThreadID(rawCID)
			if !s.markInferredSubagentLocked(cid, parentID, "") {
				continue
			}
			active, term := isSubagentStatusActive(st.Status)
			if active {
				s.setSubagentActiveLocked(parentID, cid, true)
			} else if term {
				s.setSubagentActiveLocked(parentID, cid, false)
			}
		}

	case "subagentactivity", "sub_agent_activity":
		cid := RawThreadID(firstNonEmptyStr(env.AgentThreadID, env.AgentThreadIDSnk))
		parentID := RawThreadID(threadID)
		agentPath := firstNonEmptyStr(env.AgentPath, env.AgentPathSnk)
		if !s.markInferredSubagentLocked(cid, parentID, agentPath) {
			return
		}
		switch strings.ToLower(strings.TrimSpace(env.Kind)) {
		case "started", "interacted":
			s.setSubagentActiveLocked(parentID, cid, true)
		case "completed", "interrupted":
			s.setSubagentActiveLocked(parentID, cid, false)
		}
	}
}
