package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
)

const (
	maxDraftsInStore                = 2000
	maxDraftTextBytes               = 512 * 1024 // 512 KB canonical text
	maxDraftRichTextBytes           = 512 * 1024 // 512 KB Lexical JSON sidecar
	maxDraftAttachmentsPerDraft     = 24
	maxDraftRemovedAttachmentIDs    = 64
	draftTombstoneTTL               = 90 * 24 * time.Hour
	draftUserInputReconcileGraceMs  = int64(2000)
	draftPreservedToolInputWindowMs = int64(60000)
	draftRecentSentGuardWindowMs    = int64(45000)
	draftRecentSentClientSkewMs     = int64(1500)
	draftRecentSentLegacyWindowMs   = int64(12000)
	maxRecentSentDraftLedger        = 64
)

// DraftAttachment is a lightweight content-addressed reference to a file/image uploaded via POST /api/v1/attachments.
type DraftAttachment struct {
	AttachmentID    string `json:"attachmentId"`
	Kind            string `json:"kind"` // "image" | "file" | "audio" | "video"
	Filename        string `json:"filename"`
	MimeType        string `json:"mimeType,omitempty"`
	SizeBytes       int64  `json:"sizeBytes,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	GatewayPath     string `json:"gatewayPath,omitempty"`
	NodeID          string `json:"nodeId,omitempty"`
	EstimatedTokens int    `json:"estimatedTokens,omitempty"`
	AddedAtMs       int64  `json:"addedAtMs,omitempty"`
	AddedByDeviceID string `json:"addedByDeviceId,omitempty"`
}

// DraftRichText stores an optional Desktop Web Lexical editor JSON sidecar bound to baseTextHash.
type DraftRichText struct {
	Format       string `json:"format"`                 // e.g. "lexical-v1"
	BaseTextHash string `json:"baseTextHash,omitempty"` // sha256 hex of canonical text
	PayloadJSON  string `json:"payloadJson"`            // serialized Lexical EditorState
}

// RoamingDraft represents one cross-device draft persisted on the Gateway/Hub.
type RoamingDraft struct {
	ScopeKey              string            `json:"scopeKey"`
	NodeID                string            `json:"nodeId,omitempty"`
	OriginNodeID          string            `json:"originNodeId,omitempty"`
	OriginThreadID        string            `json:"originThreadId,omitempty"`
	Rev                   uint64            `json:"rev"`
	GlobalRev             uint64            `json:"globalRev"`
	Text                  string            `json:"text"`
	TextHash              string            `json:"textHash"`
	RichText              *DraftRichText    `json:"richText,omitempty"`
	Attachments           []DraftAttachment `json:"attachments,omitempty"`
	RemovedAttachmentIDs  []string          `json:"removedAttachmentIds,omitempty"`
	WorkspaceURI          string            `json:"workspaceUri,omitempty"`
	WorkspaceName         string            `json:"workspaceName,omitempty"`
	Title                 string            `json:"title,omitempty"`
	UpdatedAtMs           int64             `json:"updatedAtMs"`
	ClientUpdatedAtMs     int64             `json:"clientUpdatedAtMs,omitempty"`
	ClientSeq             uint64            `json:"clientSeq,omitempty"`
	WriterSeqs            map[string]uint64 `json:"writerSeqs,omitempty"`
	UpdatedByDeviceID     string            `json:"updatedByDeviceId,omitempty"`
	UpdatedByWriterID     string            `json:"updatedByWriterId,omitempty"`
	UpdatedByDeviceLabel  string            `json:"updatedByDeviceLabel,omitempty"`
	ProtectedRev          uint64            `json:"protectedRev,omitempty"`
	ProtectedInputUntilMs int64             `json:"protectedInputUntilMs,omitempty"`
	Deleted               bool              `json:"deleted"`
	DeletedReason         string            `json:"deletedReason,omitempty"` // "" | "cleared" | "sent" | "deleted"
}

// DraftChangeEvent is broadcast over /gateway/events WebSocket whenever a draft changes.
type DraftChangeEvent struct {
	ScopeKey             string `json:"scopeKey"`
	NodeID               string `json:"nodeId,omitempty"`
	Rev                  uint64 `json:"rev"`
	GlobalRev            uint64 `json:"globalRev"`
	UpdatedAtMs          int64  `json:"updatedAtMs"`
	UpdatedByDeviceID    string `json:"updatedByDeviceId,omitempty"`
	UpdatedByWriterID    string `json:"updatedByWriterId,omitempty"`
	UpdatedByDeviceLabel string `json:"updatedByDeviceLabel,omitempty"`
	Deleted              bool   `json:"deleted"`
	DeletedReason        string `json:"deletedReason,omitempty"`
}

type draftPutRequest struct {
	ScopeKey             string            `json:"scopeKey"`
	NodeID               string            `json:"nodeId,omitempty"`
	OriginNodeID         string            `json:"originNodeId,omitempty"`
	OriginThreadID       string            `json:"originThreadId,omitempty"`
	BaseRev              uint64            `json:"baseRev"`
	ClientUpdatedAtMs    int64             `json:"clientUpdatedAtMs,omitempty"`
	ClientSeq            uint64            `json:"clientSeq,omitempty"`
	DeviceID             string            `json:"deviceId,omitempty"`
	WriterID             string            `json:"writerId,omitempty"`
	WriterSessionID      string            `json:"writerSessionId,omitempty"`
	SessionID            string            `json:"sessionId,omitempty"`
	DeviceLabel          string            `json:"deviceLabel,omitempty"`
	Text                 string            `json:"text"`
	RichText             *DraftRichText    `json:"richText,omitempty"`
	Attachments          []DraftAttachment `json:"attachments,omitempty"`
	RemovedAttachmentIDs []string          `json:"removedAttachmentIds,omitempty"`
	WorkspaceURI         string            `json:"workspaceUri,omitempty"`
	WorkspaceName        string            `json:"workspaceName,omitempty"`
	Title                string            `json:"title,omitempty"`
	Force                bool              `json:"force,omitempty"`
	Clear                bool              `json:"clear,omitempty"`
	Reason               string            `json:"reason,omitempty"`
}

const (
	HeaderMgyDraftScope           = "X-Mgy-Draft-Scope"
	HeaderMgyDraftExclusiveScope  = "X-Mgy-Draft-Exclusive-Scope"
	HeaderMgyDraftBaseRev         = "X-Mgy-Draft-Base-Rev"
	HeaderMgyDraftOriginWriter    = "X-Mgy-Draft-Origin-Writer"
	HeaderMgyDraftPreserveDraft   = "X-Mgy-Draft-Preserve-Draft"
	HeaderMgyDraftSentAttachments = "X-Mgy-Draft-Sent-Attachments"
	HeaderMgyDraftAttachIDs       = "X-Mgy-Draft-Attach-Ids"
	HeaderMgyDraftSyncedTextHash  = "X-Mgy-Draft-Synced-Text-Hash"
	HeaderMgyDraftPreSubmitSeq    = "X-Mgy-Draft-Pre-Submit-Seq"
	maxWriterSeqsPerDraft         = 64
)

type PreSendScopeBaseline struct {
	Existed         bool
	Deleted         bool
	Rev             uint64
	NodeID          string
	TextHash        string
	UpdatedByDevice string
	UpdatedByWriter string
	ExplicitBaseRev uint64
	HasExplicitBase bool
}

type PreSendDraftSnapshot struct {
	TargetNodeID          string
	CascadeID             string
	ExtraScopeKey         string
	ExclusiveScope        bool
	OriginWriterID        string
	SyncedTextHash        string
	PreSubmitMaxClientSeq uint64
	SentAttachmentIDs     []string
	HasSentAttachmentIDs  bool
	CapturedAtMs          int64
	TargetKeys            []string
	Baselines             map[string]PreSendScopeBaseline
}

// ParseSentAttachmentIDsHeader splits a comma-separated X-Mgy-Draft-Sent-Attachments header value
// into normalized lowercase attachment IDs.
func ParseSentAttachmentIDsHeader(raw string) []string {
	var ids []string
	for _, part := range strings.Split(raw, ",") {
		if id := strings.ToLower(strings.TrimSpace(part)); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

type recentSentDraftEntry struct {
	cascadeID    string
	sentAtMs     int64
	payloadHead  []byte
	sentText     string
	sentTextHash string
	nodeID       string
	scopeKeys    map[string]struct{}
}

type draftsDiskSnapshot struct {
	Version   int                      `json:"version"`
	GlobalRev uint64                   `json:"globalRev"`
	Drafts    map[string]*RoamingDraft `json:"drafts"`
}

var (
	draftsMu         sync.RWMutex
	draftsLoaded     bool
	draftsPath       string
	draftsGlobalRev  uint64
	draftsStore      = make(map[string]*RoamingDraft)
	recentSentDrafts []recentSentDraftEntry
	draftsSinkMu     sync.RWMutex
	hubDraftSink     func(DraftChangeEvent)
)

// SetHubDraftChangeSink registers the Hub-level broadcaster notified on every draft mutation.
func SetHubDraftChangeSink(fn func(DraftChangeEvent)) {
	draftsSinkMu.Lock()
	hubDraftSink = fn
	draftsSinkMu.Unlock()
}

func emitDraftChange(p *Proxy, d *RoamingDraft) {
	if d == nil {
		return
	}
	ev := DraftChangeEvent{
		ScopeKey:             d.ScopeKey,
		NodeID:               d.NodeID,
		Rev:                  d.Rev,
		GlobalRev:            d.GlobalRev,
		UpdatedAtMs:          d.UpdatedAtMs,
		UpdatedByDeviceID:    d.UpdatedByDeviceID,
		UpdatedByWriterID:    d.UpdatedByWriterID,
		UpdatedByDeviceLabel: d.UpdatedByDeviceLabel,
		Deleted:              d.Deleted,
		DeletedReason:        d.DeletedReason,
	}
	if p != nil {
		p.BroadcastDraftEvent(ev)
	}
	draftsSinkMu.RLock()
	sink := hubDraftSink
	draftsSinkMu.RUnlock()
	if sink != nil {
		sink(ev)
	}
}

func draftsFilePath() string {
	return filepath.Join(config.GetDataDir(), "drafts.json")
}

func hashDraftText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

func isSafeDraftNodeID(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func isSafeCodexPartitionTarget(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) || r == '/' || r == '\\' || r == '?' || r == '#' {
			return false
		}
	}
	return true
}

// parseCodexPartitionedScopeKey validates versioned multi-node GPT scope keys:
//   - cx1:<nodeId>:new:home (and shorthand cx1:<nodeId>:home)
//   - cx1:<nodeId>:new:project:<projectDigestOrId> (and shorthand cx1:<nodeId>:proj:<projectDigestOrId>)
//   - cx1:<nodeId>:conv:<threadId> (including cx_<threadId>)
func parseCodexPartitionedScopeKey(k string) (nodeID string, kind string, target string, ok bool) {
	if !strings.HasPrefix(k, "cx1:") {
		return "", "", "", false
	}
	rest := k[len("cx1:"):]
	colonIdx := strings.IndexByte(rest, ':')
	if colonIdx <= 0 {
		return "", "", "", false
	}
	nid := rest[:colonIdx]
	if !isSafeDraftNodeID(nid) {
		return "", "", "", false
	}
	tail := rest[colonIdx+1:]
	switch {
	case tail == "home", tail == "new:home":
		return nid, "home", "", true
	case strings.HasPrefix(tail, "conv:"):
		tid := tail[len("conv:"):]
		if !isSafeCodexPartitionTarget(tid) {
			return "", "", "", false
		}
		return nid, "conv", tid, true
	case strings.HasPrefix(tail, "proj:"):
		pid := tail[len("proj:"):]
		if !isSafeCodexPartitionTarget(pid) {
			return "", "", "", false
		}
		return nid, "proj", pid, true
	case strings.HasPrefix(tail, "new:project:"):
		pid := tail[len("new:project:"):]
		if !isSafeCodexPartitionTarget(pid) {
			return "", "", "", false
		}
		return nid, "proj", pid, true
	default:
		return "", "", "", false
	}
}

const draftMultiNodeStorePrefix = "mnode:"

func draftStoreKey(scopeKey, nodeID string) string {
	nid := strings.TrimSpace(nodeID)
	if nid == "" || strings.HasPrefix(scopeKey, "cx1:") {
		return scopeKey
	}
	return draftMultiNodeStorePrefix + nid + ":" + scopeKey
}

func splitDraftStoreKey(rawKey string) (scopeKey string, nodeID string, ok bool) {
	if strings.HasPrefix(rawKey, draftMultiNodeStorePrefix) {
		rest := rawKey[len(draftMultiNodeStorePrefix):]
		idx := strings.IndexByte(rest, ':')
		if idx <= 0 {
			return "", "", false
		}
		nid := rest[:idx]
		if !isSafeDraftNodeID(nid) {
			return "", "", false
		}
		normScope, sOK := normalizeDraftScopeKey(rest[idx+1:])
		if !sOK {
			return "", "", false
		}
		return normScope, nid, true
	}
	normScope, sOK := normalizeDraftScopeKey(rawKey)
	if !sOK {
		return "", "", false
	}
	return normScope, "", true
}

func lookupDraftForReadLocked(normScopeKey, nodeParam string) *RoamingDraft {
	np := strings.TrimSpace(nodeParam)
	if np != "" {
		return draftsStore[draftStoreKey(normScopeKey, np)]
	}
	if d := draftsStore[normScopeKey]; d != nil {
		return d
	}
	var bestActive *RoamingDraft
	var bestAny *RoamingDraft
	for _, d := range draftsStore {
		if d == nil || d.ScopeKey != normScopeKey {
			continue
		}
		if bestAny == nil || d.GlobalRev > bestAny.GlobalRev {
			bestAny = d
		}
		if !d.Deleted && (bestActive == nil || d.GlobalRev > bestActive.GlobalRev) {
			bestActive = d
		}
	}
	if bestActive != nil {
		return bestActive
	}
	return bestAny
}

func resolveDraftNodeID(scopeKey, explicitNodeID string, existing *RoamingDraft) (string, bool) {
	if keyNodeID, _, _, isCX1 := parseCodexPartitionedScopeKey(scopeKey); isCX1 {
		if explicitNodeID != "" && explicitNodeID != keyNodeID {
			return "", false
		}
		return keyNodeID, true
	}
	if explicitNodeID != "" {
		if !isSafeDraftNodeID(explicitNodeID) {
			return "", false
		}
		return explicitNodeID, true
	}
	if existing != nil && existing.NodeID != "" {
		return existing.NodeID, true
	}
	return "", true
}

func resolveDraftOriginNodeID(rawOriginNode, resolvedNodeID string, existing *RoamingDraft) string {
	cand := strings.TrimSpace(rawOriginNode)
	if cand != "" && isSafeDraftNodeID(cand) {
		return cand
	}
	if existing != nil && !existing.Deleted && existing.OriginNodeID != "" && isSafeDraftNodeID(existing.OriginNodeID) {
		return existing.OriginNodeID
	}
	if resolvedNodeID != "" && isSafeDraftNodeID(resolvedNodeID) {
		return resolvedNodeID
	}
	return ""
}

func resolveDraftOriginThreadID(rawOriginThread string, existing *RoamingDraft) string {
	cand := strings.TrimSpace(rawOriginThread)
	if cand != "" && len(cand) <= 128 && isSafeCodexPartitionTarget(cand) {
		return cand
	}
	if existing != nil && !existing.Deleted && existing.OriginThreadID != "" && len(existing.OriginThreadID) <= 128 && isSafeCodexPartitionTarget(existing.OriginThreadID) {
		return existing.OriginThreadID
	}
	return ""
}

func normalizeDraftScopeKey(raw string) (string, bool) {
	k := strings.TrimSpace(raw)
	if k == "" || len(k) > 256 {
		return "", false
	}
	for _, r := range k {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	switch {
	case strings.HasPrefix(k, "conv:") && len(k) > len("conv:"):
		return k, true
	case k == "new:home":
		return k, true
	case strings.HasPrefix(k, "new:project:") && len(k) > len("new:project:"):
		return k, true
	case strings.HasPrefix(k, "session:") && len(k) > len("session:"):
		return k, true
	case strings.HasPrefix(k, "cx1:"):
		if _, _, _, ok := parseCodexPartitionedScopeKey(k); ok {
			return k, true
		}
		return "", false
	default:
		return "", false
	}
}

func normalizeDraftReason(raw string, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sent":
		return "sent"
	case "deleted":
		return "deleted"
	case "cleared":
		return "cleared"
	default:
		return fallback
	}
}

func attachmentDedupKey(a DraftAttachment) string {
	if sha := strings.ToLower(strings.TrimSpace(a.SHA256)); sha != "" {
		return "sha:" + sha
	}
	return "id:" + strings.ToLower(strings.TrimSpace(a.AttachmentID))
}

func sanitizeDraftAttachments(list []DraftAttachment) []DraftAttachment {
	if len(list) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(list))
	out := make([]DraftAttachment, 0, len(list))
	inbox, _ := AttachmentInboxDir()
	for _, raw := range list {
		id := strings.ToLower(strings.TrimSpace(raw.AttachmentID))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		rawAttNode := strings.TrimSpace(raw.NodeID)
		if !isSafeDraftNodeID(rawAttNode) {
			rawAttNode = ""
		}
		a := DraftAttachment{
			AttachmentID:    id,
			Kind:            strings.ToLower(strings.TrimSpace(raw.Kind)),
			Filename:        strings.TrimSpace(raw.Filename),
			MimeType:        strings.TrimSpace(raw.MimeType),
			SizeBytes:       raw.SizeBytes,
			SHA256:          strings.ToLower(strings.TrimSpace(raw.SHA256)),
			GatewayPath:     strings.TrimSpace(raw.GatewayPath),
			NodeID:          rawAttNode,
			EstimatedTokens: raw.EstimatedTokens,
			AddedAtMs:       raw.AddedAtMs,
			AddedByDeviceID: strings.TrimSpace(raw.AddedByDeviceID),
		}
		if a.Filename == "" || a.MimeType == "" || a.GatewayPath == "" || a.Kind == "" || a.SizeBytes <= 0 {
			if inbox != "" {
				if resolved, ok := findAttachment(inbox, id); ok {
					if a.Filename == "" {
						a.Filename = resolved.Name
					}
					if a.MimeType == "" {
						a.MimeType = resolved.Mime
					}
					if a.Kind == "" {
						a.Kind = resolved.Kind
					}
					if a.SizeBytes <= 0 {
						a.SizeBytes = resolved.Size
					}
					if a.GatewayPath == "" {
						a.GatewayPath = resolved.Path
					}
				}
			}
		}
		if a.Kind == "" {
			if strings.HasPrefix(strings.ToLower(a.MimeType), "image/") {
				a.Kind = "image"
			} else {
				a.Kind = attachmentKind(a.Filename)
			}
		}
		if a.Filename == "" {
			a.Filename = id
		}
		if a.AddedAtMs <= 0 {
			a.AddedAtMs = time.Now().UnixMilli()
		}
		key := attachmentDedupKey(a)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, a)
		if len(out) >= maxDraftAttachmentsPerDraft {
			break
		}
	}
	return out
}

func sanitizeRemovedIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) >= maxDraftRemovedAttachmentIDs {
			break
		}
	}
	return out
}

// mergeDraftAttachmentsORSet performs a deterministic OR-Set union of attachments from server & client:
// - Keeps server attachments not explicitly removed by client
// - Adds client attachments not explicitly removed on server
// - Deduplicates by content sha256 (or attachmentId)
func mergeDraftAttachmentsORSet(
	serverAtts []DraftAttachment,
	serverRemoved []string,
	clientAtts []DraftAttachment,
	clientRemoved []string,
) ([]DraftAttachment, []string) {
	clientRemSet := make(map[string]struct{}, len(clientRemoved))
	for _, id := range clientRemoved {
		clientRemSet[strings.ToLower(id)] = struct{}{}
	}
	serverRemSet := make(map[string]struct{}, len(serverRemoved))
	for _, id := range serverRemoved {
		serverRemSet[strings.ToLower(id)] = struct{}{}
	}

	seen := make(map[string]struct{}, len(serverAtts)+len(clientAtts))
	merged := make([]DraftAttachment, 0, len(serverAtts)+len(clientAtts))
	addIfAllowed := func(a DraftAttachment, blocked map[string]struct{}) {
		id := strings.ToLower(a.AttachmentID)
		if _, isBlocked := blocked[id]; isBlocked {
			return
		}
		key := attachmentDedupKey(a)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		merged = append(merged, a)
	}

	for _, a := range serverAtts {
		addIfAllowed(a, clientRemSet)
	}
	for _, a := range clientAtts {
		addIfAllowed(a, serverRemSet)
	}
	if len(merged) > maxDraftAttachmentsPerDraft {
		merged = merged[:maxDraftAttachmentsPerDraft]
	}

	// Retain removed IDs that are not currently active in merged.
	activeIDs := make(map[string]struct{}, len(merged))
	for _, a := range merged {
		activeIDs[strings.ToLower(a.AttachmentID)] = struct{}{}
	}
	remList := make([]string, 0, len(serverRemoved)+len(clientRemoved))
	for _, id := range append(append([]string{}, serverRemoved...), clientRemoved...) {
		low := strings.ToLower(id)
		if _, active := activeIDs[low]; active {
			continue
		}
		remList = append(remList, low)
	}
	return merged, sanitizeRemovedIDs(remList)
}

func cloneWriterSeqs(src map[string]uint64) map[string]uint64 {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]uint64, len(src))
	for k, v := range src {
		if k != "" && v > 0 {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func draftWriterSeqKey(writerID, writerSessionID, _ string) string {
	w := strings.TrimSpace(writerID)
	s := strings.TrimSpace(writerSessionID)
	if w != "" && s != "" && s != w {
		return w + "@" + s
	}
	return w
}

func lookupMaxAcceptedWriterSeq(existing *RoamingDraft, writerID, writerSessionID, deviceID string) uint64 {
	if existing == nil {
		return 0
	}
	wKey := draftWriterSeqKey(writerID, writerSessionID, deviceID)
	if wKey == "" {
		return 0
	}
	var maxSeq uint64
	if len(existing.WriterSeqs) > 0 {
		maxSeq = existing.WriterSeqs[wKey]
	}
	if strings.TrimSpace(writerSessionID) == "" && strings.TrimSpace(writerID) != "" && len(existing.WriterSeqs) > 0 {
		if v := existing.WriterSeqs[strings.TrimSpace(writerID)]; v > maxSeq {
			maxSeq = v
		}
	}
	if maxSeq == 0 && existing.ClientSeq > 0 {
		w := strings.TrimSpace(writerID)
		if w != "" && existing.UpdatedByWriterID == w {
			maxSeq = existing.ClientSeq
		}
	}
	return maxSeq
}

func nextWriterSeqsMap(existing *RoamingDraft, writerID, writerSessionID, deviceID string, seq uint64) map[string]uint64 {
	var out map[string]uint64
	if existing != nil && len(existing.WriterSeqs) > 0 {
		out = cloneWriterSeqs(existing.WriterSeqs)
	}
	var prevKey string
	if existing != nil && existing.ClientSeq > 0 {
		prevKey = draftWriterSeqKey(existing.UpdatedByWriterID, "", existing.UpdatedByDeviceID)
		if prevKey != "" && prevKey != "gateway" {
			if out == nil {
				out = make(map[string]uint64, 4)
			}
			if existing.ClientSeq > out[prevKey] {
				out[prevKey] = existing.ClientSeq
			}
		}
	}
	wKey := draftWriterSeqKey(writerID, writerSessionID, deviceID)
	if wKey != "" && wKey != "gateway" && seq > 0 {
		if out == nil {
			out = make(map[string]uint64, 4)
		}
		if seq > out[wKey] {
			out[wKey] = seq
		}
	}
	if len(out) > maxWriterSeqsPerDraft {
		type kv struct {
			k string
			v uint64
		}
		cands := make([]kv, 0, len(out))
		for k, v := range out {
			if k == wKey || k == prevKey {
				continue
			}
			cands = append(cands, kv{k: k, v: v})
		}
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].v != cands[j].v {
				return cands[i].v < cands[j].v
			}
			return cands[i].k < cands[j].k
		})
		excess := len(out) - maxWriterSeqsPerDraft
		for i := 0; i < excess && i < len(cands); i++ {
			delete(out, cands[i].k)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cloneDraft(d *RoamingDraft) *RoamingDraft {
	if d == nil {
		return nil
	}
	cp := *d
	if d.RichText != nil {
		rt := *d.RichText
		cp.RichText = &rt
	}
	if len(d.Attachments) > 0 {
		cp.Attachments = append([]DraftAttachment(nil), d.Attachments...)
	}
	if len(d.RemovedAttachmentIDs) > 0 {
		cp.RemovedAttachmentIDs = append([]string(nil), d.RemovedAttachmentIDs...)
	}
	if len(d.WriterSeqs) > 0 {
		cp.WriterSeqs = cloneWriterSeqs(d.WriterSeqs)
	}
	return &cp
}

func ensureDraftsLoadedLocked() {
	wantPath := draftsFilePath()
	if draftsLoaded && draftsPath == wantPath {
		return
	}
	draftsPath = wantPath
	draftsStore = make(map[string]*RoamingDraft)
	recentSentDrafts = nil
	draftsGlobalRev = 0
	draftsLoaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var snap draftsDiskSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		slog.Warn("[Drafts] failed to decode drafts.json, starting fresh", "err", err)
		return
	}
	draftsGlobalRev = snap.GlobalRev
	for k, d := range snap.Drafts {
		if d == nil {
			continue
		}
		normKey, parsedNodeID, ok := splitDraftStoreKey(k)
		if !ok {
			continue
		}
		d.ScopeKey = normKey
		if keyNodeID, _, _, isCX1 := parseCodexPartitionedScopeKey(normKey); isCX1 {
			d.NodeID = keyNodeID
		} else if parsedNodeID != "" {
			d.NodeID = parsedNodeID
		}
		if d.TextHash == "" {
			d.TextHash = hashDraftText(d.Text)
		}
		if d.GlobalRev > draftsGlobalRev {
			draftsGlobalRev = d.GlobalRev
		}
		draftsStore[draftStoreKey(normKey, d.NodeID)] = d
	}
	pruneDraftsLocked(time.Now())
}

func pruneDraftsLocked(now time.Time) {
	cutoffMs := now.Add(-draftTombstoneTTL).UnixMilli()
	for k, d := range draftsStore {
		if d == nil {
			delete(draftsStore, k)
			continue
		}
		if d.Deleted && d.UpdatedAtMs > 0 && d.UpdatedAtMs < cutoffMs {
			delete(draftsStore, k)
		}
	}
	if len(draftsStore) <= maxDraftsInStore {
		return
	}
	type pair struct {
		key     string
		deleted bool
		ts      int64
	}
	items := make([]pair, 0, len(draftsStore))
	for k, d := range draftsStore {
		items = append(items, pair{key: k, deleted: d.Deleted, ts: d.UpdatedAtMs})
	}
	// Evict deleted tombstones first, then oldest drafts.
	sort.Slice(items, func(i, j int) bool {
		if items[i].deleted != items[j].deleted {
			return items[i].deleted
		}
		return items[i].ts < items[j].ts
	})
	excess := len(draftsStore) - maxDraftsInStore
	for i := 0; i < excess && i < len(items); i++ {
		delete(draftsStore, items[i].key)
	}
}

func persistDraftsLocked() error {
	pruneDraftsLocked(time.Now())
	path := draftsFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	snap := draftsDiskSnapshot{
		Version:   1,
		GlobalRev: draftsGlobalRev,
		Drafts:    draftsStore,
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// commitDraftMutationLocked applies an in-memory mutation to draftsStore/draftsGlobalRev
// and persists drafts.json atomically, rolling back all in-memory state if disk write fails.
func commitDraftMutationLocked(mutate func()) error {
	prevGlobalRev := draftsGlobalRev
	prevStore := make(map[string]*RoamingDraft, len(draftsStore))
	for k, v := range draftsStore {
		prevStore[k] = v
	}
	mutate()
	if err := persistDraftsLocked(); err != nil {
		draftsGlobalRev = prevGlobalRev
		draftsStore = prevStore
		return err
	}
	return nil
}

func writeDraftJSON(w http.ResponseWriter, statusCode int, payload map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}
	_ = json.NewEncoder(w).Encode(payload)
}

const maxDraftHistoryEntries = 100

type draftHistoryEntry struct {
	SavedAtMs   int64             `json:"savedAtMs"`
	Event       string            `json:"event"` // "cleared" | "deleted" | "shrunk"
	ScopeKey    string            `json:"scopeKey"`
	Rev         uint64            `json:"rev"`
	PrevDevice  string            `json:"prevDevice,omitempty"`
	ByDevice    string            `json:"byDevice,omitempty"`
	Text        string            `json:"text"`
	Attachments []DraftAttachment `json:"attachments,omitempty"`
}

func draftsHistoryFilePath() string {
	return filepath.Join(filepath.Dir(draftsFilePath()), "drafts_history.jsonl")
}

// appendDraftHistoryLocked preserves a bounded ring buffer of non-empty drafts right before
// they are cleared, deleted, or substantially shrunk so accidental client wipes remain recoverable.
func appendDraftHistoryLocked(existing *RoamingDraft, event, byDevice string) {
	if existing == nil || existing.Deleted {
		return
	}
	if strings.TrimSpace(existing.Text) == "" && len(existing.Attachments) == 0 {
		return
	}
	entry := draftHistoryEntry{
		SavedAtMs:   time.Now().UnixMilli(),
		Event:       event,
		ScopeKey:    existing.ScopeKey,
		Rev:         existing.Rev,
		PrevDevice:  existing.UpdatedByDeviceLabel,
		ByDevice:    byDevice,
		Text:        existing.Text,
		Attachments: existing.Attachments,
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	histPath := draftsHistoryFilePath()
	_ = os.MkdirAll(filepath.Dir(histPath), 0o700)
	var lines [][]byte
	if raw, rerr := os.ReadFile(histPath); rerr == nil && len(raw) > 0 {
		for _, ln := range bytes.Split(raw, []byte("\n")) {
			if len(bytes.TrimSpace(ln)) > 0 {
				lines = append(lines, ln)
			}
		}
	}
	lines = append(lines, line)
	if len(lines) > maxDraftHistoryEntries {
		lines = lines[len(lines)-maxDraftHistoryEntries:]
	}
	var out bytes.Buffer
	for _, ln := range lines {
		out.Write(ln)
		out.WriteByte('\n')
	}
	tmp := histPath + ".tmp"
	if err := os.WriteFile(tmp, out.Bytes(), 0o600); err == nil {
		_ = os.Rename(tmp, histPath)
	}
}

func sanitizeRichText(rt *DraftRichText, textHash string) *DraftRichText {
	if rt == nil {
		return nil
	}
	payload := strings.TrimSpace(rt.PayloadJSON)
	if payload == "" || len(payload) > maxDraftRichTextBytes {
		return nil
	}
	format := strings.TrimSpace(rt.Format)
	if format == "" {
		format = "lexical-v1"
	}
	baseHash := strings.TrimSpace(rt.BaseTextHash)
	if baseHash != "" && baseHash != textHash {
		return nil
	}
	return &DraftRichText{
		Format:       format,
		BaseTextHash: textHash,
		PayloadJSON:  payload,
	}
}

func activeDraftAttachmentIDsLocked() map[string]struct{} {
	out := make(map[string]struct{})
	for _, d := range draftsStore {
		if d == nil || d.Deleted {
			continue
		}
		for _, a := range d.Attachments {
			if id := strings.ToLower(strings.TrimSpace(a.AttachmentID)); id != "" {
				out[id] = struct{}{}
			}
		}
	}
	return out
}

func collectUnreferencedAttachmentIDsLocked(candidates []string) []string {
	if len(candidates) == 0 {
		return nil
	}
	active := activeDraftAttachmentIDsLocked()
	seen := make(map[string]struct{}, len(candidates))
	var orphans []string
	for _, raw := range candidates {
		id := strings.ToLower(strings.TrimSpace(raw))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		if _, stillActive := active[id]; stillActive {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		orphans = append(orphans, id)
	}
	return orphans
}

func attachmentIDsFromDraft(d *RoamingDraft) []string {
	if d == nil || d.Deleted || len(d.Attachments) == 0 {
		return nil
	}
	out := make([]string, 0, len(d.Attachments))
	for _, a := range d.Attachments {
		if id := strings.ToLower(strings.TrimSpace(a.AttachmentID)); attachmentIDPattern.MatchString(id) {
			out = append(out, id)
		}
	}
	return out
}

// ActiveDraftAttachmentIDs returns the set of attachment IDs currently referenced by non-deleted drafts
// so StartInboxJanitor never deletes media that still belongs to an unsent roaming draft.
func ActiveDraftAttachmentIDs() map[string]struct{} {
	draftsMu.Lock()
	defer draftsMu.Unlock()
	ensureDraftsLoadedLocked()
	return activeDraftAttachmentIDsLocked()
}

func (p *Proxy) CapturePreSendDraftSnapshot(cascadeID, extraScopeKey string, exclusiveScope bool, explicitBaseRev uint64, hasExplicitBaseRev bool, originWriterID string) PreSendDraftSnapshot {
	return CapturePreSendDraftSnapshotForNode("", cascadeID, extraScopeKey, exclusiveScope, explicitBaseRev, hasExplicitBaseRev, originWriterID)
}

func (p *Proxy) CapturePreSendDraftSnapshotForNode(targetNodeID, cascadeID, extraScopeKey string, exclusiveScope bool, explicitBaseRev uint64, hasExplicitBaseRev bool, originWriterID string) PreSendDraftSnapshot {
	return CapturePreSendDraftSnapshotForNode(targetNodeID, cascadeID, extraScopeKey, exclusiveScope, explicitBaseRev, hasExplicitBaseRev, originWriterID)
}

func CapturePreSendDraftSnapshot(cascadeID, extraScopeKey string, exclusiveScope bool, explicitBaseRev uint64, hasExplicitBaseRev bool, originWriterID string) PreSendDraftSnapshot {
	return CapturePreSendDraftSnapshotForNode("", cascadeID, extraScopeKey, exclusiveScope, explicitBaseRev, hasExplicitBaseRev, originWriterID)
}

func CapturePreSendDraftSnapshotForNode(targetNodeID, cascadeID, extraScopeKey string, exclusiveScope bool, explicitBaseRev uint64, hasExplicitBaseRev bool, originWriterID string) PreSendDraftSnapshot {
	normNode := strings.TrimSpace(targetNodeID)
	cid := strings.TrimSpace(cascadeID)
	normExtra, hasExtra := normalizeDraftScopeKey(extraScopeKey)
	var logicalKeys []string
	seen := make(map[string]struct{}, 2)
	addLogical := func(k string) {
		if k == "" {
			return
		}
		if _, dup := seen[k]; dup {
			return
		}
		seen[k] = struct{}{}
		logicalKeys = append(logicalKeys, k)
	}
	if exclusiveScope && hasExtra {
		addLogical(normExtra)
	} else {
		if cid != "" {
			addLogical("conv:" + cid)
		}
		if hasExtra {
			addLogical(normExtra)
		}
	}
	snap := PreSendDraftSnapshot{
		TargetNodeID:   normNode,
		CascadeID:      cid,
		ExtraScopeKey:  normExtra,
		ExclusiveScope: exclusiveScope && hasExtra,
		OriginWriterID: strings.TrimSpace(originWriterID),
		CapturedAtMs:   time.Now().UnixMilli(),
		Baselines:      make(map[string]PreSendScopeBaseline, len(logicalKeys)),
	}
	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	for _, logicalKey := range logicalKeys {
		storeKey := draftStoreKey(logicalKey, normNode)
		d := draftsStore[storeKey]
		snap.TargetKeys = append(snap.TargetKeys, storeKey)
		base := PreSendScopeBaseline{NodeID: normNode}
		if d != nil {
			base.Existed = true
			base.Deleted = d.Deleted
			base.Rev = d.Rev
			base.NodeID = d.NodeID
			base.TextHash = d.TextHash
			base.UpdatedByDevice = d.UpdatedByDeviceID
			base.UpdatedByWriter = d.UpdatedByWriterID
		}
		if hasExplicitBaseRev && (logicalKey == normExtra || !hasExtra) {
			base.ExplicitBaseRev = explicitBaseRev
			base.HasExplicitBase = true
		}
		snap.Baselines[storeKey] = base
	}
	draftsMu.Unlock()
	return snap
}

func (p *Proxy) MarkDraftSentConditional(snap PreSendDraftSnapshot, payload []byte) {
	commitSentDrafts(p, snap, payload, false)
}

func MarkDraftSentConditional(snap PreSendDraftSnapshot, payload []byte) {
	commitSentDrafts(nil, snap, payload, false)
}

func (p *Proxy) MarkDraftSentFromWS(snap PreSendDraftSnapshot, payload []byte) {
	commitSentDrafts(p, snap, payload, false)
}

// MarkDraftSent authoritatively marks a conversation (and optional source session draft) as sent,
// creating a high-revision tombstone so offline devices cannot resurrect pre-send drafts.
func (p *Proxy) MarkDraftSent(cascadeID string, extraScopeKeys ...string) {
	markDraftSentInternal(p, cascadeID, nil, extraScopeKeys...)
}

// MarkDraftSentFromPayload marks explicitly named local scopes only. Network
// acknowledgements must use MarkDraftSentConditional with client provenance.
func (p *Proxy) MarkDraftSentFromPayload(cascadeID string, payload []byte, extraScopeKeys ...string) {
	markDraftSentInternal(p, cascadeID, payload, extraScopeKeys...)
}

// MarkDraftSent marks a conversation draft as sent from package-level callers (e.g. Hub forwarding).
func MarkDraftSent(cascadeID string, extraScopeKeys ...string) {
	markDraftSentInternal(nil, cascadeID, nil, extraScopeKeys...)
}

// MarkDraftSentFromPayload marks explicitly named local scopes only.
func MarkDraftSentFromPayload(cascadeID string, payload []byte, extraScopeKeys ...string) {
	markDraftSentInternal(nil, cascadeID, payload, extraScopeKeys...)
}

func utf8Prefix(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.ValidString(s[:cut]) {
		cut--
	}
	return s[:cut]
}

func jsonEscapeStringContent(s string, escapeHTML bool) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(escapeHTML)
	if err := enc.Encode(s); err != nil {
		return nil
	}
	b := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if len(b) < 2 || b[0] != '"' || b[len(b)-1] != '"' {
		return nil
	}
	return b[1 : len(b)-1]
}

func isSubstantialDraftNeedle(s string) bool {
	s = strings.TrimSpace(s)
	return utf8.RuneCountInString(s) >= 4 || len(s) >= 8
}

func isMentionTokenBodyChar(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == ':' || b == '/' || b == '-'
}

func stripLeadingDraftMentionTokens(s string) string {
	cur := strings.TrimSpace(s)
	for len(cur) > 1 && (cur[0] == '@' || cur[0] == '/') {
		if strings.HasPrefix(cur, "@contextScopeItemMention") {
			cur = strings.TrimSpace(cur[len("@contextScopeItemMention"):])
			continue
		}
		end := 1
		for end < len(cur) && isMentionTokenBodyChar(cur[end]) {
			end++
		}
		if end == 1 || end >= len(cur) {
			break
		}
		r, _ := utf8.DecodeRuneInString(cur[end:])
		if !unicode.IsSpace(r) && r < 0x80 {
			break
		}
		cur = strings.TrimSpace(cur[end:])
	}
	return cur
}

func extractPureTextFromLexicalJSON(payloadJSON string) string {
	if strings.TrimSpace(payloadJSON) == "" {
		return ""
	}
	type lexNode struct {
		Type     string    `json:"type"`
		Text     string    `json:"text"`
		Children []lexNode `json:"children"`
	}
	var doc struct {
		Root lexNode `json:"root"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &doc); err != nil {
		return ""
	}
	var walk func(n lexNode) string
	walk = func(n lexNode) string {
		switch n.Type {
		case "linebreak":
			return "\n"
		case "tab":
			return "\t"
		case "text":
			if len(n.Children) == 0 {
				return n.Text
			}
		}
		if len(n.Children) == 0 {
			return ""
		}
		parts := make([]string, 0, len(n.Children))
		for _, ch := range n.Children {
			parts = append(parts, walk(ch))
		}
		if n.Type == "root" || n.Type == "list" {
			return strings.Join(parts, "\n")
		}
		return strings.Join(parts, "")
	}
	return strings.TrimSpace(strings.ReplaceAll(walk(doc.Root), "\r\n", "\n"))
}

// draftMatchNeedles returns deduplicated prefix needles (up to 128 bytes UTF-8 safe) for matching a sent payload:
// 1. Canonical full draft text prefix;
// 2. Remaining pure body prefix after stripping leading Mention / Slash Command tokens (e.g. @contextScopeItemMention, /skill);
// 3. Pure "type":"text" concatenation from Lexical RichText sidecar.
func draftMatchNeedles(d *RoamingDraft) []string {
	if d == nil {
		return nil
	}
	seen := make(map[string]struct{}, 3)
	out := make([]string, 0, 3)
	add := func(raw string, requireSubstantial bool) {
		clean := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
		if clean == "" {
			return
		}
		if requireSubstantial && !isSubstantialDraftNeedle(clean) {
			return
		}
		pref := utf8Prefix(clean, 128)
		if pref == "" {
			return
		}
		if _, exists := seen[pref]; exists {
			return
		}
		seen[pref] = struct{}{}
		out = append(out, pref)
	}

	full := strings.TrimSpace(strings.ReplaceAll(d.Text, "\r\n", "\n"))
	add(full, false)
	if stripped := stripLeadingDraftMentionTokens(full); stripped != "" && stripped != full {
		add(stripped, true)
	}
	if d.RichText != nil && d.RichText.Format == "lexical-v1" && d.RichText.PayloadJSON != "" {
		if pureLex := extractPureTextFromLexicalJSON(d.RichText.PayloadJSON); pureLex != "" {
			add(pureLex, true)
			if strippedLex := stripLeadingDraftMentionTokens(pureLex); strippedLex != "" && strippedLex != pureLex {
				add(strippedLex, true)
			}
		}
	}
	return out
}

func looksLikeBase64Blob(s string) bool {
	if len(s) < 256 {
		return false
	}
	b64Chars := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 || c == ' ' || c == '\n' || c == '\t' {
			return false
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' || c == '=' || c == '-' || c == '_' {
			b64Chars++
		}
	}
	return b64Chars*100 >= len(s)*98
}

func decodeTruncatedJSONStringLiteral(rawContent []byte) string {
	// Trim any incomplete trailing UTF-8 sequence or dangling JSON escape before closing quote
	b := rawContent
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	// Count trailing backslashes or incomplete \uXXXX tail
	if idx := bytes.LastIndexByte(b, '\\'); idx >= 0 && len(b)-idx <= 5 {
		// Check whether this backslash is itself escaped
		bsCount := 0
		for k := idx; k >= 0 && b[k] == '\\'; k-- {
			bsCount++
		}
		if bsCount%2 == 1 {
			tail := b[idx+1:]
			if len(tail) == 0 || (tail[0] == 'u' && len(tail) < 5) {
				b = b[:idx]
			}
		}
	}
	quoted := make([]byte, 0, len(b)+2)
	quoted = append(quoted, '"')
	quoted = append(quoted, b...)
	quoted = append(quoted, '"')
	var decoded string
	if err := json.Unmarshal(quoted, &decoded); err != nil {
		return ""
	}
	return decoded
}

func scanTruncatedJSONTextFields(trimmed []byte) string {
	keyMarker := []byte(`"text"`)
	var sb strings.Builder
	pos := 0
	for pos < len(trimmed) {
		rel := bytes.Index(trimmed[pos:], keyMarker)
		if rel < 0 {
			break
		}
		keyStart := pos + rel
		// Ensure "text" is a key, not a string value (preceded by '{', ',', or whitespace)
		if keyStart > 0 {
			prev := trimmed[keyStart-1]
			if prev != '{' && prev != ',' && prev != ' ' && prev != '\t' && prev != '\n' && prev != '\r' {
				pos = keyStart + len(keyMarker)
				continue
			}
		}
		i := keyStart + len(keyMarker)
		for i < len(trimmed) && (trimmed[i] == ' ' || trimmed[i] == '\t' || trimmed[i] == '\n' || trimmed[i] == '\r') {
			i++
		}
		if i >= len(trimmed) || trimmed[i] != ':' {
			pos = keyStart + len(keyMarker)
			continue
		}
		i++
		for i < len(trimmed) && (trimmed[i] == ' ' || trimmed[i] == '\t' || trimmed[i] == '\n' || trimmed[i] == '\r') {
			i++
		}
		if i >= len(trimmed) || trimmed[i] != '"' {
			pos = i
			continue
		}
		valStart := i
		i++
		escaped := false
		closed := false
		for i < len(trimmed) {
			c := trimmed[i]
			if escaped {
				escaped = false
				i++
				continue
			}
			if c == '\\' {
				escaped = true
				i++
				continue
			}
			if c == '"' {
				closed = true
				break
			}
			i++
		}
		var decoded string
		if closed {
			_ = json.Unmarshal(trimmed[valStart:i+1], &decoded)
			pos = i + 1
		} else {
			decoded = decodeTruncatedJSONStringLiteral(trimmed[valStart+1:])
			pos = len(trimmed)
		}
		if decoded != "" && !looksLikeBase64Blob(decoded) {
			sb.WriteString(decoded)
		}
	}
	return strings.TrimSpace(strings.ReplaceAll(sb.String(), "\r\n", "\n"))
}

func collapseDraftWhitespace(s string) string {
	if s == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(s))
	inSpace := true
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				sb.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		sb.WriteRune(r)
		inSpace = false
	}
	return strings.TrimSpace(sb.String())
}

func decodeBase64DataEnvelope(trimmed []byte) []byte {
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}
	rawData := extractJSONStringFieldMax(trimmed, "data", maxBinaryCascadeIDScanBytes)
	if len(rawData) < 8 {
		return nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if decoded, err := enc.DecodeString(rawData); err == nil && len(decoded) > 0 {
			return decoded
		}
	}
	return nil
}

func extractJSONStringFieldMax(body []byte, key string, maxValLen int) string {
	limit := len(body)
	if limit > maxBinaryCascadeIDScanBytes {
		limit = maxBinaryCascadeIDScanBytes
	}
	if limit == 0 || key == "" || maxValLen <= 0 {
		return ""
	}
	needle := []byte(`"` + key + `"`)
	scan := body[:limit]
	offset := 0
	for offset < len(scan) {
		idx := bytes.Index(scan[offset:], needle)
		if idx < 0 {
			return ""
		}
		pos := offset + idx + len(needle)
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != ':' {
			offset = offset + idx + len(needle)
			continue
		}
		pos++
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != '"' {
			offset = pos
			continue
		}
		pos++
		end := pos
		maxEnd := pos + maxValLen
		if maxEnd > len(scan) {
			maxEnd = len(scan)
		}
		for end < maxEnd && scan[end] != '"' && scan[end] != '\\' {
			end++
		}
		if end < len(scan) && scan[end] == '"' && end > pos {
			return string(scan[pos:end])
		}
		offset = pos
	}
	return ""
}

func extractSentTextFromJSONPayload(payload []byte) string {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	type sendItem struct {
		Text string `json:"text"`
	}
	type sendBody struct {
		Text        string     `json:"text"`
		Items       []sendItem `json:"items"`
		UserMessage *struct {
			Text  string     `json:"text"`
			Items []sendItem `json:"items"`
		} `json:"userMessage"`
	}
	var env struct {
		Text        string     `json:"text"`
		Items       []sendItem `json:"items"`
		Payload     *sendBody  `json:"payload"`
		Body        *sendBody  `json:"body"`
		Message     *sendBody  `json:"message"`
		Request     *sendBody  `json:"request"`
		UserMessage *sendBody  `json:"userMessage"`
		Data        string     `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		if s := scanTruncatedJSONTextFields(trimmed); s != "" {
			return s
		}
		if decoded := decodeBase64DataEnvelope(trimmed); len(decoded) > 0 {
			return extractSentTextFromJSONPayload(decoded)
		}
		return ""
	}
	collect := func(b *sendBody) string {
		if b == nil {
			return ""
		}
		if len(b.Items) > 0 {
			var sb strings.Builder
			for _, it := range b.Items {
				if it.Text != "" {
					sb.WriteString(it.Text)
				}
			}
			if s := strings.TrimSpace(strings.ReplaceAll(sb.String(), "\r\n", "\n")); s != "" {
				return s
			}
		}
		if s := strings.TrimSpace(strings.ReplaceAll(b.Text, "\r\n", "\n")); s != "" {
			return s
		}
		if b.UserMessage != nil {
			if len(b.UserMessage.Items) > 0 {
				var sb strings.Builder
				for _, it := range b.UserMessage.Items {
					if it.Text != "" {
						sb.WriteString(it.Text)
					}
				}
				if s := strings.TrimSpace(strings.ReplaceAll(sb.String(), "\r\n", "\n")); s != "" {
					return s
				}
			}
			if s := strings.TrimSpace(strings.ReplaceAll(b.UserMessage.Text, "\r\n", "\n")); s != "" {
				return s
			}
		}
		return ""
	}
	for _, cand := range []*sendBody{env.Payload, env.Body, env.Message, env.Request, env.UserMessage, {Text: env.Text, Items: env.Items}} {
		if s := collect(cand); s != "" {
			return s
		}
	}
	if env.Data != "" {
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if decoded, err := enc.DecodeString(env.Data); err == nil && len(decoded) > 0 {
				// Strip optional 5-byte Connect binary frame header [flags:1][len:4] if decoded begins with non-JSON.
				if len(decoded) > 5 && decoded[0] <= 1 && decoded[5] == '{' {
					if s := extractSentTextFromJSONPayload(decoded[5:]); s != "" {
						return s
					}
				}
				if s := extractSentTextFromJSONPayload(decoded); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func draftMatchesCollapsedText(d *RoamingDraft, sentText string) bool {
	collapsedSent := collapseDraftWhitespace(sentText)
	if d == nil || d.Deleted || collapsedSent == "" {
		return false
	}
	collapsedFull := collapseDraftWhitespace(d.Text)
	if collapsedFull != "" && collapsedFull == collapsedSent {
		return true
	}
	for _, needle := range draftMatchNeedles(d) {
		cNeedle := collapseDraftWhitespace(needle)
		if cNeedle == "" {
			continue
		}
		if cNeedle == collapsedSent {
			return true
		}
		if !isSubstantialDraftNeedle(cNeedle) {
			continue
		}
		if strings.Contains(collapsedSent, cNeedle) {
			return true
		}
		if (len(collapsedSent) >= 16 || utf8.RuneCountInString(collapsedSent) >= 6) && strings.Contains(cNeedle, utf8Prefix(collapsedSent, 128)) {
			return true
		}
	}
	return false
}

func draftMatchesBinaryPayload(d *RoamingDraft, payload []byte) bool {
	if d == nil || d.Deleted || len(payload) == 0 {
		return false
	}
	decodedEnv := decodeBase64DataEnvelope(bytes.TrimSpace(payload))
	trimmed := strings.TrimSpace(strings.ReplaceAll(d.Text, "\r\n", "\n"))
	sentText := extractSentTextFromJSONPayload(payload)
	if sentText != "" && trimmed != "" && sentText == trimmed {
		return true
	}
	if sentText != "" && draftMatchesCollapsedText(d, sentText) {
		return true
	}
	for _, needle := range draftMatchNeedles(d) {
		if sentText != "" && sentText == needle {
			return true
		}
		if !isSubstantialDraftNeedle(needle) {
			continue
		}
		if bytes.Contains(payload, []byte(needle)) || (len(decodedEnv) > 0 && bytes.Contains(decodedEnv, []byte(needle))) {
			return true
		}
		if jsEsc := jsonEscapeStringContent(needle, false); len(jsEsc) > 0 && (bytes.Contains(payload, jsEsc) || (len(decodedEnv) > 0 && bytes.Contains(decodedEnv, jsEsc))) {
			return true
		}
		if htmlEsc := jsonEscapeStringContent(needle, true); len(htmlEsc) > 0 && (bytes.Contains(payload, htmlEsc) || (len(decodedEnv) > 0 && bytes.Contains(decodedEnv, htmlEsc))) {
			return true
		}
		if sentText != "" {
			if strings.Contains(sentText, needle) {
				return true
			}
			if (len(sentText) >= 16 || utf8.RuneCountInString(sentText) >= 6) && strings.Contains(needle, utf8Prefix(sentText, 128)) {
				return true
			}
		}
	}
	if sentText != "" && trimmed != "" && (len(sentText) >= 16 || utf8.RuneCountInString(sentText) >= 6) && strings.Contains(trimmed, utf8Prefix(sentText, 128)) {
		return true
	}
	for _, a := range d.Attachments {
		if id := strings.TrimSpace(a.AttachmentID); id != "" && (bytes.Contains(payload, []byte(id)) || (len(decodedEnv) > 0 && bytes.Contains(decodedEnv, []byte(id)))) {
			return true
		}
		if fn := strings.TrimSpace(a.Filename); len(fn) >= 4 && (bytes.Contains(payload, []byte(fn)) || (len(decodedEnv) > 0 && bytes.Contains(decodedEnv, []byte(fn)))) {
			return true
		}
	}
	return false
}

func draftMatchesCachedUserText(d *RoamingDraft, cachedUserText string) bool {
	normCached := strings.TrimSpace(strings.ReplaceAll(cachedUserText, "\r\n", "\n"))
	if d == nil || d.Deleted || normCached == "" {
		return false
	}
	trimmed := strings.TrimSpace(strings.ReplaceAll(d.Text, "\r\n", "\n"))
	if trimmed != "" && trimmed == normCached {
		return true
	}
	if draftMatchesCollapsedText(d, normCached) {
		return true
	}
	for _, needle := range draftMatchNeedles(d) {
		if needle == normCached {
			return true
		}
		if !isSubstantialDraftNeedle(needle) {
			continue
		}
		if strings.Contains(normCached, needle) {
			return true
		}
		if (len(normCached) >= 16 || utf8.RuneCountInString(normCached) >= 6) && strings.Contains(needle, utf8Prefix(normCached, 128)) {
			return true
		}
	}
	return false
}

func cachedFirstUserTextForCascade(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	defaultTrajCache.trajCacheMu.RLock()
	entry := defaultTrajCache.trajCache[cascadeID]
	defaultTrajCache.trajCacheMu.RUnlock()
	if entry == nil || entry.data == nil {
		return ""
	}
	for _, st := range entry.data.Trajectory.Steps {
		if st.UserInput == nil {
			continue
		}
		if t := strings.TrimSpace(st.UserInput.UserResponse); t != "" {
			return t
		}
		for _, it := range st.UserInput.Items {
			if t := strings.TrimSpace(it.Text); t != "" {
				return t
			}
		}
	}
	return ""
}

func isPreservedToolCommandText(s string) bool {
	trimmed := strings.TrimSpace(s)
	lower := strings.ToLower(trimmed)
	return lower == "/compact" || strings.HasPrefix(lower, "/compact ")
}

// latestTrajectoryUserStepInfo inspects ONLY the final UserInput step in the cached trajectory.
// It never walks past a trailing preserved tool command (e.g. /compact) to older historical turns.
func latestTrajectoryUserStepInfo(cascadeID string) (text string, isPreservedTool bool, hasUserStep bool) {
	if cascadeID == "" {
		return "", false, false
	}
	defaultTrajCache.trajCacheMu.RLock()
	entry := defaultTrajCache.trajCache[cascadeID]
	defaultTrajCache.trajCacheMu.RUnlock()
	if entry == nil || entry.data == nil {
		return "", false, false
	}
	steps := entry.data.Trajectory.Steps
	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		if st.UserInput == nil {
			continue
		}
		if t := strings.TrimSpace(st.UserInput.UserResponse); t != "" {
			return t, isPreservedToolCommandText(t), true
		}
		var sb strings.Builder
		for _, it := range st.UserInput.Items {
			if t := strings.TrimSpace(it.Text); t != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(t)
			}
		}
		if combined := strings.TrimSpace(sb.String()); combined != "" {
			return combined, isPreservedToolCommandText(combined), true
		}
	}
	return "", false, false
}

// ProtectDraftForPreservedToolOp records a persisted protection watermark on the active draft(s)
// for cascadeID / extraScopeKey when a draft-preserving tool operation (such as /compact with
// X-Mgy-Preserve-Draft: 1) runs, ensuring upstream lastUserInputTime advances from that tool op
// cannot cause subsequent GET /gateway/drafts or ReconcileDraftsWithSummaries calls to delete the draft.
func (p *Proxy) ProtectDraftForPreservedToolOp(cascadeID string, extraScopeKey string, nowMs int64) {
	protectDraftForPreservedToolOpInternal(cascadeID, extraScopeKey, nowMs)
}

// ProtectDraftForPreservedToolOp records a persisted protection watermark from package-level callers (e.g. Hub).
func ProtectDraftForPreservedToolOp(cascadeID string, extraScopeKey string, nowMs int64) {
	protectDraftForPreservedToolOpInternal(cascadeID, extraScopeKey, nowMs)
}

func protectDraftForPreservedToolOpInternal(cascadeID string, extraScopeKey string, nowMs int64) {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	var keys []string
	if cid := strings.TrimSpace(cascadeID); cid != "" {
		keys = append(keys, "conv:"+cid)
	}
	if norm, ok := normalizeDraftScopeKey(extraScopeKey); ok {
		dup := false
		for _, k := range keys {
			if k == norm {
				dup = true
				break
			}
		}
		if !dup {
			keys = append(keys, norm)
		}
	}
	if len(keys) == 0 {
		return
	}
	protectUntil := nowMs + draftPreservedToolInputWindowMs

	draftsMu.Lock()
	defer draftsMu.Unlock()
	ensureDraftsLoadedLocked()

	needPersist := false
	for _, k := range keys {
		if d := draftsStore[k]; d != nil && !d.Deleted {
			if d.ProtectedRev != d.Rev || (d.ProtectedInputUntilMs != 0 && d.ProtectedInputUntilMs < protectUntil) {
				needPersist = true
				break
			}
		}
	}
	if !needPersist {
		return
	}
	if err := commitDraftMutationLocked(func() {
		for _, k := range keys {
			if d := draftsStore[k]; d != nil && !d.Deleted {
				if d.ProtectedRev == d.Rev && d.ProtectedInputUntilMs == 0 {
					continue
				}
				cp := cloneDraft(d)
				cp.ProtectedRev = cp.Rev
				if cp.ProtectedInputUntilMs < protectUntil {
					cp.ProtectedInputUntilMs = protectUntil
				}
				draftsStore[k] = cp
			}
		}
	}); err != nil {
		slog.Warn("[Drafts] failed to persist preserved-tool protection watermark; rolled back", "err", err)
	}
}

func pruneRecentSentDraftsLocked(nowMs int64) {
	if len(recentSentDrafts) == 0 {
		return
	}
	kept := recentSentDrafts[:0]
	for _, e := range recentSentDrafts {
		if nowMs-e.sentAtMs <= draftRecentSentGuardWindowMs {
			kept = append(kept, e)
		}
	}
	recentSentDrafts = kept
}

func recordRecentSentDraftLocked(entry recentSentDraftEntry, nowMs int64) {
	pruneRecentSentDraftsLocked(nowMs)
	if len(recentSentDrafts) >= maxRecentSentDraftLedger {
		copy(recentSentDrafts, recentSentDrafts[1:])
		recentSentDrafts = recentSentDrafts[:maxRecentSentDraftLedger-1]
	}
	recentSentDrafts = append(recentSentDrafts, entry)
}

func draftMatchesSentEntry(d *RoamingDraft, e recentSentDraftEntry) bool {
	if d == nil || d.Deleted {
		return false
	}
	trimmed := strings.TrimSpace(strings.ReplaceAll(d.Text, "\r\n", "\n"))
	// Require substantial text or an explicit attachment match to prevent 1-2 char false positives.
	if trimmed != "" && !isSubstantialDraftNeedle(trimmed) && len(d.Attachments) == 0 {
		return false
	}
	if e.sentTextHash != "" && (trimmed != "" || len(d.Attachments) > 0) && strings.EqualFold(hashDraftText(d.Text), e.sentTextHash) {
		return true
	}
	if len(e.payloadHead) > 0 && draftMatchesBinaryPayload(d, e.payloadHead) {
		return true
	}
	if e.sentText != "" && draftMatchesCachedUserText(d, e.sentText) {
		return true
	}
	return false
}

func matchesRecentSentLedgerLocked(scopeKey string, candidate *RoamingDraft, clientUpdatedAtMs int64, nowMs int64) bool {
	pruneRecentSentDraftsLocked(nowMs)
	if len(recentSentDrafts) == 0 || candidate == nil {
		return false
	}
	isConv := strings.HasPrefix(scopeKey, "conv:")
	isNew := scopeKey == "new:home" || strings.HasPrefix(scopeKey, "new:project:")
	isSess := strings.HasPrefix(scopeKey, "session:")
	isCX1 := strings.HasPrefix(scopeKey, "cx1:")
	if !isConv && !isNew && !isSess && !isCX1 {
		return false
	}
	for i := len(recentSentDrafts) - 1; i >= 0; i-- {
		e := recentSentDrafts[i]
		if e.nodeID != candidate.NodeID {
			continue
		}
		_, scopeExplicit := e.scopeKeys[scopeKey]
		if scopeExplicit {
			if clientUpdatedAtMs > 0 {
				if clientUpdatedAtMs > e.sentAtMs+draftRecentSentClientSkewMs {
					continue
				}
			} else if nowMs-e.sentAtMs > draftRecentSentLegacyWindowMs {
				continue
			}
			if draftMatchesSentEntry(candidate, e) {
				return true
			}
		}
	}
	return false
}

const wsScrubbedSHA256Prefix = "__mgy_sha256:"

type wsInlineMediaStreamScrubber struct {
	out          []byte
	maxOut       int
	truncated    bool
	inString     bool
	escaped      bool
	afterColon   bool
	readingKey   bool
	keyBuf       [64]byte
	keyLen       int
	lastKey      string
	scrubbingVal bool
	uHexLeft     int
	uHexVal      rune
	valPrefix    [128]byte
	valPrefixLen int
	prefixDone   bool
	passthrough  bool
	b64Hasher    hash.Hash
	b64Quant     [4]byte
	b64QuantLen  int
	b64PadCount  int
	b64BytesSeen int
	b64Invalid   bool
}

func newWSInlineMediaStreamScrubber(maxOut int) *wsInlineMediaStreamScrubber {
	if maxOut <= 0 {
		maxOut = maxBinaryCascadeIDScanBytes
	}
	return &wsInlineMediaStreamScrubber{
		out:    make([]byte, 0, 4096),
		maxOut: maxOut,
	}
}

func (s *wsInlineMediaStreamScrubber) appendOutByte(b byte) {
	if s.truncated {
		return
	}
	if len(s.out) >= s.maxOut {
		s.truncated = true
		return
	}
	s.out = append(s.out, b)
}

func (s *wsInlineMediaStreamScrubber) appendOutString(str string) {
	for i := 0; i < len(str); i++ {
		s.appendOutByte(str[i])
	}
}

func b64Sextet(c byte) (byte, bool) {
	switch {
	case c >= 'A' && c <= 'Z':
		return c - 'A', true
	case c >= 'a' && c <= 'z':
		return c - 'a' + 26, true
	case c >= '0' && c <= '9':
		return c - '0' + 52, true
	case c == '+' || c == '-':
		return 62, true
	case c == '/' || c == '_':
		return 63, true
	default:
		return 0, false
	}
}

func (s *wsInlineMediaStreamScrubber) feedBase64Byte(c byte) {
	if s.b64Invalid {
		return
	}
	if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
		return
	}
	if c == '=' {
		s.b64PadCount++
		if s.b64PadCount > 2 || s.b64QuantLen < 2 {
			s.b64Invalid = true
			return
		}
		s.b64Quant[s.b64QuantLen] = '='
		s.b64QuantLen++
		if s.b64QuantLen == 4 {
			s.flushBase64Quantum()
		}
		return
	}
	if s.b64PadCount > 0 {
		s.b64Invalid = true
		return
	}
	if _, ok := b64Sextet(c); !ok {
		s.b64Invalid = true
		return
	}
	s.b64Quant[s.b64QuantLen] = c
	s.b64QuantLen++
	if s.b64QuantLen == 4 {
		s.flushBase64Quantum()
	}
}

func (s *wsInlineMediaStreamScrubber) flushBase64Quantum() {
	if s.b64Invalid || s.b64QuantLen == 0 {
		return
	}
	if s.b64QuantLen == 1 {
		s.b64Invalid = true
		return
	}
	var v [4]byte
	validChars := s.b64QuantLen
	for i := 0; i < s.b64QuantLen; i++ {
		if s.b64Quant[i] == '=' {
			if i < 2 {
				s.b64Invalid = true
				return
			}
			if i < validChars {
				validChars = i
			}
			continue
		}
		sv, ok := b64Sextet(s.b64Quant[i])
		if !ok {
			s.b64Invalid = true
			return
		}
		v[i] = sv
	}
	var out [3]byte
	outLen := 0
	switch validChars {
	case 2:
		out[0] = (v[0] << 2) | (v[1] >> 4)
		outLen = 1
	case 3:
		out[0] = (v[0] << 2) | (v[1] >> 4)
		out[1] = (v[1] << 4) | (v[2] >> 2)
		outLen = 2
	case 4:
		out[0] = (v[0] << 2) | (v[1] >> 4)
		out[1] = (v[1] << 4) | (v[2] >> 2)
		out[2] = (v[2] << 6) | v[3]
		outLen = 3
	default:
		s.b64Invalid = true
		return
	}
	if outLen > 0 && s.b64Hasher != nil {
		_, _ = s.b64Hasher.Write(out[:outLen])
		s.b64BytesSeen += outLen
	}
	s.b64QuantLen = 0
}

func (s *wsInlineMediaStreamScrubber) flushValPrefix() {
	if s.prefixDone {
		return
	}
	s.prefixDone = true
	pref := string(s.valPrefix[:s.valPrefixLen])
	if strings.HasPrefix(pref, wsScrubbedSHA256Prefix) {
		s.passthrough = true
		s.appendOutString(pref)
		return
	}
	startIdx := 0
	if strings.HasPrefix(pref, "data:") {
		if comma := strings.IndexByte(pref, ','); comma >= 0 {
			startIdx = comma + 1
		}
	}
	for i := startIdx; i < s.valPrefixLen; i++ {
		s.feedBase64Byte(s.valPrefix[i])
	}
}

func (s *wsInlineMediaStreamScrubber) feedScrubbedRune(r rune) {
	if r > 0x7f {
		s.b64Invalid = true
		return
	}
	b := byte(r)
	if !s.prefixDone {
		s.valPrefix[s.valPrefixLen] = b
		s.valPrefixLen++
		if s.valPrefixLen == len(s.valPrefix) {
			s.flushValPrefix()
		}
		return
	}
	if s.passthrough {
		s.appendOutByte(b)
		return
	}
	s.feedBase64Byte(b)
}

func (s *wsInlineMediaStreamScrubber) finishScrubbedString() {
	if !s.prefixDone {
		s.flushValPrefix()
	}
	if s.passthrough {
		s.appendOutByte('"')
		return
	}
	if s.b64QuantLen > 0 {
		s.flushBase64Quantum()
	}
	if s.b64Invalid || s.b64BytesSeen == 0 || s.b64Hasher == nil {
		s.appendOutString("__mgy_invalid_b64__\"")
		return
	}
	sum := s.b64Hasher.Sum(nil)
	s.appendOutString(wsScrubbedSHA256Prefix)
	s.appendOutString(hex.EncodeToString(sum))
	s.appendOutByte('"')
}

func parseHexNibble(b byte) (rune, bool) {
	switch {
	case b >= '0' && b <= '9':
		return rune(b - '0'), true
	case b >= 'a' && b <= 'f':
		return rune(b-'a') + 10, true
	case b >= 'A' && b <= 'F':
		return rune(b-'A') + 10, true
	default:
		return 0, false
	}
}

func (s *wsInlineMediaStreamScrubber) Write(chunk []byte) {
	if s.truncated {
		return
	}
	for i := 0; i < len(chunk); i++ {
		b := chunk[i]
		if !s.inString {
			switch b {
			case ':':
				s.afterColon = true
				s.appendOutByte(b)
			case ',', '{', '[', '}', ']':
				s.afterColon = false
				s.appendOutByte(b)
			case '"':
				s.inString = true
				s.escaped = false
				s.uHexLeft = 0
				if !s.afterColon {
					s.readingKey = true
					s.keyLen = 0
					s.scrubbingVal = false
				} else {
					s.readingKey = false
					if s.lastKey == "inlineData" || s.lastKey == "base64Data" || s.lastKey == "thumbnail" {
						s.scrubbingVal = true
						s.valPrefixLen = 0
						s.prefixDone = false
						s.passthrough = false
						s.b64Hasher = sha256.New()
						s.b64QuantLen = 0
						s.b64PadCount = 0
						s.b64BytesSeen = 0
						s.b64Invalid = false
					} else {
						s.scrubbingVal = false
					}
				}
				s.appendOutByte('"')
			default:
				s.appendOutByte(b)
			}
			continue
		}

		if s.scrubbingVal {
			if s.uHexLeft > 0 {
				nib, ok := parseHexNibble(b)
				if !ok {
					s.b64Invalid = true
					s.uHexLeft = 0
				} else {
					s.uHexVal = (s.uHexVal << 4) | nib
					s.uHexLeft--
					if s.uHexLeft == 0 {
						s.feedScrubbedRune(s.uHexVal)
					}
				}
				continue
			}
			if s.escaped {
				s.escaped = false
				switch b {
				case 'u':
					s.uHexLeft = 4
					s.uHexVal = 0
				case 'n', 'r', 't':
					// whitespace inside base64
				default:
					s.feedScrubbedRune(rune(b))
				}
				continue
			}
			if b == '\\' {
				s.escaped = true
				continue
			}
			if b == '"' {
				s.finishScrubbedString()
				s.inString = false
				s.scrubbingVal = false
				s.afterColon = false
				continue
			}
			s.feedScrubbedRune(rune(b))
			continue
		}

		// Normal non-scrubbed string
		s.appendOutByte(b)
		if s.escaped {
			if s.readingKey && s.keyLen < len(s.keyBuf) {
				s.keyBuf[s.keyLen] = b
				s.keyLen++
			}
			s.escaped = false
			continue
		}
		if b == '\\' {
			s.escaped = true
			continue
		}
		if b == '"' {
			s.inString = false
			if s.readingKey {
				s.lastKey = string(s.keyBuf[:s.keyLen])
				s.readingKey = false
			}
			s.afterColon = false
			continue
		}
		if s.readingKey && s.keyLen < len(s.keyBuf) {
			s.keyBuf[s.keyLen] = b
			s.keyLen++
		}
	}
}

func (s *wsInlineMediaStreamScrubber) Bytes() []byte {
	return s.out
}

func scrubLargeInlineMediaJSON(payload []byte, maxOut int) []byte {
	trimmed := bytes.TrimLeft(payload, " \t\r\n")
	if len(trimmed) == 0 || trimmed[0] != '{' {
		if len(payload) > maxOut {
			return append([]byte(nil), payload[:maxOut]...)
		}
		return append([]byte(nil), payload...)
	}
	sc := newWSInlineMediaStreamScrubber(maxOut)
	sc.Write(payload)
	return sc.Bytes()
}

func decodeInlineMediaToSHA256(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if strings.HasPrefix(s, wsScrubbedSHA256Prefix) {
		hexPart := strings.ToLower(strings.TrimPrefix(s, wsScrubbedSHA256Prefix))
		if len(hexPart) != 64 {
			return "", false
		}
		if _, err := hex.DecodeString(hexPart); err != nil {
			return "", false
		}
		return hexPart, true
	}
	if strings.HasPrefix(s, "data:") {
		comma := strings.IndexByte(s, ',')
		if comma < 0 {
			return "", false
		}
		s = s[comma+1:]
	}
	var cleaned strings.Builder
	cleaned.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case ' ', '\n', '\r', '\t':
			continue
		case '-':
			cleaned.WriteByte('+')
		case '_':
			cleaned.WriteByte('/')
		default:
			cleaned.WriteByte(c)
		}
	}
	b64 := cleaned.String()
	if b64 == "" {
		return "", false
	}
	if rem := len(b64) % 4; rem != 0 {
		if rem == 1 {
			return "", false
		}
		b64 += strings.Repeat("=", 4-rem)
	}
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(decoded) == 0 {
		return "", false
	}
	sum := sha256.Sum256(decoded)
	return hex.EncodeToString(sum[:]), true
}

// A successful send can clear only the revision the sender actually saw. A
// server-side read at dispatch time cannot establish the origin of an edit.
func sentPayloadMatchesDraft(payload []byte, draft *RoamingDraft) bool {
	return sentPayloadMatchesDraftWithSnapshot(payload, draft, PreSendDraftSnapshot{})
}

func sentPayloadMatchesDraftWithSnapshot(payload []byte, draft *RoamingDraft, snap PreSendDraftSnapshot) bool {
	type sendMediaItem struct {
		InlineData string `json:"inlineData"`
		Base64Data string `json:"base64Data"`
		URI        string `json:"uri"`
		Payload    *struct {
			Case  string `json:"case"`
			Value string `json:"value"`
		} `json:"payload"`
	}
	var body struct {
		Attachments *[]struct {
			ID string `json:"id"`
		} `json:"attachments"`
		Media []sendMediaItem `json:"media"`
	}
	if json.Unmarshal(payload, &body) != nil {
		return false
	}
	allMediaValid := func(items []sendMediaItem) bool {
		for _, m := range items {
			raw := m.InlineData
			if raw == "" {
				raw = m.Base64Data
			}
			if raw == "" && m.Payload != nil && m.Payload.Case == "inlineData" {
				raw = m.Payload.Value
			}
			if raw != "" {
				if _, ok := decodeInlineMediaToSHA256(raw); !ok {
					return false
				}
				continue
			}
			if strings.TrimSpace(m.URI) == "" {
				return false
			}
		}
		return true
	}
	if body.Attachments != nil {
		ids := make([]string, 0, len(*body.Attachments))
		for _, att := range *body.Attachments {
			if !attachmentIDPattern.MatchString(att.ID) {
				return false
			}
			ids = append(ids, att.ID)
		}
		if snap.HasSentAttachmentIDs {
			for _, sid := range snap.SentAttachmentIDs {
				if !attachmentIDPattern.MatchString(sid) {
					return false
				}
			}
			if !sentAttachmentsMatchQuery(url.Values{"sentAttachmentIds": {strings.Join(snap.SentAttachmentIDs, ",")}}, draft.Attachments) {
				return false
			}
		}
		return sentAttachmentsMatchQuery(url.Values{"sentAttachmentIds": {strings.Join(ids, ",")}}, draft.Attachments)
	}
	if snap.HasSentAttachmentIDs {
		if draft == nil {
			return false
		}
		for _, sid := range snap.SentAttachmentIDs {
			if !attachmentIDPattern.MatchString(sid) {
				return false
			}
		}
		if !sentAttachmentsMatchQuery(url.Values{"sentAttachmentIds": {strings.Join(snap.SentAttachmentIDs, ",")}}, draft.Attachments) {
			return false
		}
		if len(draft.Attachments) == 0 {
			return len(body.Media) == 0 || allMediaValid(body.Media)
		}
		if len(body.Media) != len(draft.Attachments) {
			return false
		}
		return allMediaValid(body.Media)
	}
	if len(body.Media) > 0 {
		if draft == nil {
			return false
		}
		// If the server draft itself carries ZERO attachments (text-only draft) while the proven
		// submission additionally carries valid native inline media[] (e.g. freshly pasted images
		// not synced to draft.attachments), there are zero unconsumed draft attachments at risk.
		if len(draft.Attachments) == 0 {
			return allMediaValid(body.Media)
		}
		gotShas := make(map[string]struct{}, len(body.Media))
		for _, m := range body.Media {
			raw := m.InlineData
			if raw == "" {
				raw = m.Base64Data
			}
			if raw == "" && m.Payload != nil && m.Payload.Case == "inlineData" {
				raw = m.Payload.Value
			}
			shaHex, ok := decodeInlineMediaToSHA256(raw)
			if !ok {
				return false
			}
			gotShas[shaHex] = struct{}{}
		}
		type wantEntry struct {
			sha string
			id  string
		}
		wantList := make([]wantEntry, 0, len(draft.Attachments))
		seenWant := make(map[string]struct{}, len(draft.Attachments))
		for _, a := range draft.Attachments {
			wSha := strings.ToLower(strings.TrimSpace(a.SHA256))
			wID := strings.ToLower(strings.TrimSpace(a.AttachmentID))
			if wSha == "" && !attachmentIDPattern.MatchString(wID) {
				return false
			}
			dedupKey := wID
			if dedupKey == "" {
				dedupKey = wSha
			}
			if _, dup := seenWant[dedupKey]; dup {
				continue
			}
			seenWant[dedupKey] = struct{}{}
			wantList = append(wantList, wantEntry{sha: wSha, id: wID})
		}
		if len(gotShas) != len(wantList) {
			return false
		}
		matchedWant := make([]bool, len(wantList))
		for gotSha := range gotShas {
			found := false
			for idx, w := range wantList {
				var matches bool
				if w.sha != "" {
					matches = (w.sha == gotSha)
				} else {
					matches = (len(w.id) == 16 && strings.HasPrefix(gotSha, w.id))
				}
				if matches {
					matchedWant[idx] = true
					found = true
				}
			}
			if !found {
				return false
			}
		}
		for _, ok := range matchedWant {
			if !ok {
				return false
			}
		}
		return true
	}
	return draft != nil && len(draft.Attachments) == 0
}

func commitSentDrafts(p *Proxy, snap PreSendDraftSnapshot, payload []byte, explicitLocalMark bool) {
	cid := strings.TrimSpace(snap.CascadeID)
	keys := snap.TargetKeys
	if len(keys) == 0 && len(payload) == 0 {
		return
	}

	var changed []*RoamingDraft
	var sentAttachmentIDs []string
	nowMs := time.Now().UnixMilli()
	cachedUserText := ""
	if len(payload) == 0 && cid != "" {
		cachedUserText = cachedFirstUserTextForCascade(cid)
	}

	sentText := ""
	var payloadCap []byte
	if len(payload) > 0 {
		if len(payload) > maxBinaryCascadeIDScanBytes {
			payloadCap = scrubLargeInlineMediaJSON(payload, maxBinaryCascadeIDScanBytes)
		} else {
			payloadCap = append([]byte(nil), payload...)
		}
		sentText = extractSentTextFromJSONPayload(payloadCap)
	}
	if sentText == "" && cachedUserText != "" {
		sentText = cachedUserText
	}
	sentHash := ""
	if sentText != "" {
		sentHash = hashDraftText(sentText)
	}

	draftsMu.Lock()
	ensureDraftsLoadedLocked()

	type skippedClearLog struct {
		scope      string
		reason     string
		baseRev    uint64
		serverRev  uint64
		clientSeq  uint64
		preSeq     uint64
		draftAtts  int
		writerMatch bool
	}
	var skippedLogs []skippedClearLog

	shouldClearLocked := func(key string, existing *RoamingDraft, recordSkip bool) bool {
		if existing != nil && existing.Deleted && existing.DeletedReason == "sent" {
			return false
		}
		base, hasBase := snap.Baselines[key]
		if !explicitLocalMark {
			if !hasBase || existing == nil || existing.Deleted || !base.Existed || base.Deleted ||
				!base.HasExplicitBase || base.ExplicitBaseRev == 0 {
				return false
			}
			writerMatch := snap.OriginWriterID != "" && snap.OriginWriterID == existing.UpdatedByWriterID
			if snap.TargetNodeID != existing.NodeID || !writerMatch {
				if recordSkip {
					skippedLogs = append(skippedLogs, skippedClearLog{
						scope: existing.ScopeKey, reason: "node_or_writer_mismatch",
						baseRev: base.ExplicitBaseRev, serverRev: existing.Rev,
						clientSeq: existing.ClientSeq, preSeq: snap.PreSubmitMaxClientSeq,
						draftAtts: len(existing.Attachments), writerMatch: writerMatch,
					})
				}
				return false
			}
			exactRevMatch := existing.Rev == base.ExplicitBaseRev && base.Rev == existing.Rev
			inFlightOwnPutMatch := !exactRevMatch &&
				existing.Rev > base.ExplicitBaseRev &&
				snap.PreSubmitMaxClientSeq > 0 &&
				existing.ClientSeq > 0 &&
				existing.ClientSeq <= snap.PreSubmitMaxClientSeq
			if !exactRevMatch && !inFlightOwnPutMatch {
				if recordSkip {
					skippedLogs = append(skippedLogs, skippedClearLog{
						scope: existing.ScopeKey, reason: "rev_mismatch",
						baseRev: base.ExplicitBaseRev, serverRev: existing.Rev,
						clientSeq: existing.ClientSeq, preSeq: snap.PreSubmitMaxClientSeq,
						draftAtts: len(existing.Attachments), writerMatch: writerMatch,
					})
				}
				return false
			}
			trimmedExisting := strings.TrimSpace(existing.Text)
			textMatched := trimmedExisting == sentText
			if !textMatched && exactRevMatch && snap.SyncedTextHash != "" && sentText != "" {
				textMatched = strings.EqualFold(snap.SyncedTextHash, existing.TextHash)
			}
			if !textMatched && inFlightOwnPutMatch && sentText != "" && trimmedExisting != "" {
				textMatched = strings.HasPrefix(sentText, trimmedExisting)
			}
			if !textMatched {
				if recordSkip {
					skippedLogs = append(skippedLogs, skippedClearLog{
						scope: existing.ScopeKey, reason: "text_mismatch",
						baseRev: base.ExplicitBaseRev, serverRev: existing.Rev,
						clientSeq: existing.ClientSeq, preSeq: snap.PreSubmitMaxClientSeq,
						draftAtts: len(existing.Attachments), writerMatch: writerMatch,
					})
				}
				return false
			}
			if !sentPayloadMatchesDraftWithSnapshot(payloadCap, existing, snap) {
				if recordSkip {
					skippedLogs = append(skippedLogs, skippedClearLog{
						scope: existing.ScopeKey, reason: "payload_attachments_mismatch",
						baseRev: base.ExplicitBaseRev, serverRev: existing.Rev,
						clientSeq: existing.ClientSeq, preSeq: snap.PreSubmitMaxClientSeq,
						draftAtts: len(existing.Attachments), writerMatch: writerMatch,
					})
				}
				return false
			}
			return true
		}
		if !hasBase {
			return false
		}
		if existing == nil {
			return true
		}
		if existing.Deleted {
			if base.HasExplicitBase {
				return base.ExplicitBaseRev > 0 && existing.Rev == base.ExplicitBaseRev
			}
			return base.Existed && existing.Rev == base.Rev
		}
		if snap.OriginWriterID != "" && existing.UpdatedByWriterID != "" && existing.UpdatedByWriterID != snap.OriginWriterID {
			return false
		}
		if base.HasExplicitBase {
			if base.ExplicitBaseRev == 0 {
				return sentHash != "" && existing.TextHash == sentHash &&
					(snap.OriginWriterID == "" || existing.UpdatedByWriterID == "" || existing.UpdatedByWriterID == snap.OriginWriterID)
			}
			return existing.Rev == base.ExplicitBaseRev
		}
		if base.Existed {
			if base.Deleted || existing.Rev != base.Rev {
				return false
			}
			if existing.UpdatedByWriterID != "" {
				contentMatched := (sentHash != "" && existing.TextHash == sentHash) ||
					(cachedUserText != "" && draftMatchesCachedUserText(existing, cachedUserText)) ||
					(len(payloadCap) > 0 && draftMatchesBinaryPayload(existing, payloadCap))
				if !contentMatched {
					return false
				}
			}
			return true
		}
		return sentHash != "" && existing.TextHash == sentHash &&
			(snap.OriginWriterID == "" || existing.UpdatedByWriterID == "" || existing.UpdatedByWriterID == snap.OriginWriterID)
	}

	var keysToCommit []string
	recordedScopes := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		existing := draftsStore[key]
		logicalScope := key
		if existing != nil && existing.ScopeKey != "" {
			logicalScope = existing.ScopeKey
		} else if parsedScope, _, sOK := splitDraftStoreKey(key); sOK {
			logicalScope = parsedScope
		}
		if shouldClearLocked(key, existing, true) {
			keysToCommit = append(keysToCommit, key)
			recordedScopes[logicalScope] = struct{}{}
		} else if explicitLocalMark && (existing == nil || (existing.Deleted && existing.DeletedReason == "sent")) {
			recordedScopes[logicalScope] = struct{}{}
		}
	}

	// Legacy writers have no author identity. Persist protection for this exact
	// revision before recording the send time, otherwise a later GET could
	// infer a deletion from the new timestamp despite the failed proof above.
	legacyKey := "conv:" + cid
	legacy := draftsStore[legacyKey]
	protectLegacy := !explicitLocalMark && cid != "" && legacy != nil && !legacy.Deleted &&
		legacy.UpdatedByWriterID == "" && legacy.NodeID == "" && (legacy.ProtectedRev != legacy.Rev || legacy.ProtectedInputUntilMs != 0)
	if len(keysToCommit) > 0 || protectLegacy {
		if err := commitDraftMutationLocked(func() {
			if protectLegacy {
				preserved := cloneDraft(legacy)
				preserved.ProtectedRev = preserved.Rev
				preserved.ProtectedInputUntilMs = 0
				draftsStore[legacyKey] = preserved
			}
			for _, key := range keysToCommit {
				existing := draftsStore[key]
				if !shouldClearLocked(key, existing, false) {
					continue
				}
				if existing != nil && !existing.Deleted {
					sentAttachmentIDs = append(sentAttachmentIDs, attachmentIDsFromDraft(existing)...)
				}
				var nextRev uint64 = 1
				if existing != nil {
					nextRev = existing.Rev + 1
				}
				draftsGlobalRev++
				logicalScope := key
				var parsedNodeID string
				if ps, pn, sOK := splitDraftStoreKey(key); sOK {
					logicalScope = ps
					parsedNodeID = pn
				}
				keyNodeID, _, _, _ := parseCodexPartitionedScopeKey(logicalScope)
				if keyNodeID == "" {
					if parsedNodeID != "" {
						keyNodeID = parsedNodeID
					} else if existing != nil && existing.NodeID != "" {
						keyNodeID = existing.NodeID
					}
				}
				tomb := &RoamingDraft{
					ScopeKey:             logicalScope,
					NodeID:               keyNodeID,
					Rev:                  nextRev,
					GlobalRev:            draftsGlobalRev,
					Text:                 "",
					TextHash:             hashDraftText(""),
					UpdatedAtMs:          nowMs,
					WriterSeqs:           nextWriterSeqsMap(existing, "", "", "", 0),
					UpdatedByDeviceID:    "gateway",
					UpdatedByDeviceLabel: "Gateway",
					Deleted:              true,
					DeletedReason:        "sent",
				}
				draftsStore[key] = tomb
				changed = append(changed, cloneDraft(tomb))
			}
		}); err != nil {
			draftsMu.Unlock()
			slog.Warn("[Drafts] failed to persist sent tombstone; rolled back", "err", err)
			return
		}
	}
	if len(recordedScopes) > 0 {
		recordRecentSentDraftLocked(recentSentDraftEntry{
			cascadeID:    cid,
			nodeID:       snap.TargetNodeID,
			sentAtMs:     nowMs,
			payloadHead:  payloadCap,
			sentText:     sentText,
			sentTextHash: sentHash,
			scopeKeys:    recordedScopes,
		}, nowMs)
	}
	draftsMu.Unlock()

	for _, sk := range skippedLogs {
		slog.Warn("[Drafts] sent clear skipped",
			"scope", sk.scope,
			"reason", sk.reason,
			"baseRev", sk.baseRev,
			"serverRev", sk.serverRev,
			"clientSeq", sk.clientSeq,
			"preSubmitSeq", sk.preSeq,
			"draftAtts", sk.draftAtts,
			"writerMatch", sk.writerMatch,
		)
	}

	if len(sentAttachmentIDs) > 0 {
		MarkAttachmentsSent(sentAttachmentIDs)
	}
	for _, d := range changed {
		slog.Info("[Drafts] sent tombstone", "scope", d.ScopeKey, "rev", d.Rev, "globalRev", d.GlobalRev)
		emitDraftChange(p, d)
	}
}

func markDraftSentInternal(p *Proxy, cascadeID string, payload []byte, extraScopeKeys ...string) {
	cid := strings.TrimSpace(cascadeID)
	var firstExtra string
	for _, raw := range extraScopeKeys {
		if norm, ok := normalizeDraftScopeKey(raw); ok {
			firstExtra = norm
			break
		}
	}
	snap := CapturePreSendDraftSnapshot(cid, firstExtra, false, 0, false, "")
	for _, raw := range extraScopeKeys {
		if norm, ok := normalizeDraftScopeKey(raw); ok && norm != firstExtra {
			dup := false
			for _, k := range snap.TargetKeys {
				if k == norm {
					dup = true
					break
				}
			}
			if !dup {
				snap.TargetKeys = append(snap.TargetKeys, norm)
				draftsMu.RLock()
				if d := draftsStore[norm]; d != nil {
					snap.Baselines[norm] = PreSendScopeBaseline{
						Existed:         true,
						Deleted:         d.Deleted,
						Rev:             d.Rev,
						TextHash:        d.TextHash,
						UpdatedByDevice: d.UpdatedByDeviceID,
						UpdatedByWriter: d.UpdatedByWriterID,
					}
				} else {
					snap.Baselines[norm] = PreSendScopeBaseline{}
				}
				draftsMu.RUnlock()
			}
		}
	}
	commitSentDrafts(p, snap, payload, true)
}

func attachmentsAllPredateInput(atts []DraftAttachment, lastInputMs int64) bool {
	if lastInputMs <= 0 || len(atts) == 0 {
		return false
	}
	for _, a := range atts {
		if a.AddedAtMs <= 0 || lastInputMs <= a.AddedAtMs+draftUserInputReconcileGraceMs {
			return false
		}
	}
	return true
}

func collectActiveConvDraftsLocked() map[string]int64 {
	var out map[string]int64
	for scopeKey, d := range draftsStore {
		if d == nil || d.Deleted {
			continue
		}
		if !strings.HasPrefix(scopeKey, "conv:") || len(scopeKey) <= len("conv:") {
			continue
		}
		cid := scopeKey[len("conv:"):]
		if out == nil {
			out = make(map[string]int64, 4)
		}
		refMs := d.UpdatedAtMs
		if d.NodeID == "" && d.Rev == 1 && strings.TrimSpace(d.Text) == "" && len(d.Attachments) > 0 {
			var maxAttAddedMs int64
			allStamped := true
			for _, a := range d.Attachments {
				if a.AddedAtMs <= 0 {
					allStamped = false
					break
				}
				if a.AddedAtMs > maxAttAddedMs {
					maxAttAddedMs = a.AddedAtMs
				}
			}
			if allStamped && maxAttAddedMs > 0 && (refMs == 0 || maxAttAddedMs < refMs) {
				refMs = maxAttAddedMs
			}
		}
		out[cid] = refMs
	}
	return out
}

// snapshotActiveConvDrafts returns cid -> UpdatedAtMs for all active non-deleted conv:* drafts,
// taking only draftsMu.RLock() on the steady-state hot path (0 allocations when none exist).
func snapshotActiveConvDrafts() map[string]int64 {
	wantPath := draftsFilePath()
	draftsMu.RLock()
	if draftsLoaded && draftsPath == wantPath {
		out := collectActiveConvDraftsLocked()
		draftsMu.RUnlock()
		return out
	}
	draftsMu.RUnlock()

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	out := collectActiveConvDraftsLocked()
	draftsMu.Unlock()
	return out
}

type draftReconcileCandidate struct {
	cid            string
	lastInputMs    int64
	deletedCascade bool
}

type reconciledDraftItem struct {
	tomb            *RoamingDraft
	prevUpdatedAtMs int64
	lastUserInputMs int64
}

func reconcileDraftsCore(p *Proxy, activeConv map[string]int64, lastInputMsByCID map[string]int64) int {
	if len(activeConv) == 0 {
		return 0
	}
	var candidates []draftReconcileCandidate
	for cid, draftUpdatedAtMs := range activeConv {
		deletedCascade := IsDeletedCascade(cid)
		lastInputMs := lastInputMsByCID[cid]
		staleByInput := lastInputMs > 0 && draftUpdatedAtMs > 0 && lastInputMs > draftUpdatedAtMs+draftUserInputReconcileGraceMs
		if !deletedCascade && !staleByInput {
			continue
		}
		candidates = append(candidates, draftReconcileCandidate{
			cid:            cid,
			lastInputMs:    lastInputMs,
			deletedCascade: deletedCascade,
		})
	}
	if len(candidates) == 0 {
		return 0
	}
	if len(candidates) > 1 {
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].cid < candidates[j].cid
		})
	}

	nowMs := time.Now().UnixMilli()
	var (
		reconciled             []reconciledDraftItem
		sentAttachmentIDs      []string
		clearedCandidateAttIDs []string
		orphanAttachmentIDs    []string
	)

	draftsMu.Lock()
	ensureDraftsLoadedLocked()

	shouldReconcileLocked := func(cand draftReconcileCandidate, existing *RoamingDraft) (string, bool) {
		if existing == nil || existing.Deleted {
			return "", false
		}
		if cand.deletedCascade {
			return "cleared", true
		}
		if existing.NodeID == "" && existing.Rev == 1 && strings.TrimSpace(existing.Text) == "" &&
			attachmentsAllPredateInput(existing.Attachments, cand.lastInputMs) {
			return "sent", true
		}
		if existing.UpdatedByWriterID != "" || existing.NodeID != "" ||
			(existing.ProtectedRev == existing.Rev && existing.ProtectedInputUntilMs == 0) {
			return "", false
		}
		if cand.lastInputMs <= 0 || existing.UpdatedAtMs <= 0 || cand.lastInputMs <= existing.UpdatedAtMs+draftUserInputReconcileGraceMs {
			return "", false
		}
		latestUserText, latestIsTool, hasUserStep := latestTrajectoryUserStepInfo(cand.cid)
		// Never walk past a trailing preserved tool command (e.g. /compact) to an older historical step.
		if hasUserStep && latestIsTool {
			return "", false
		}
		// N05 / W01: A draft protected by a preserved-draft tool operation (e.g. /compact with
		// X-Mgy-Preserve-Draft: 1) MUST NOT be auto-deleted merely because lastUserInputTime advanced!
		if existing.ProtectedRev > 0 && existing.ProtectedRev == existing.Rev &&
			(existing.ProtectedInputUntilMs == 0 || cand.lastInputMs <= existing.ProtectedInputUntilMs) {
			if !hasUserStep || latestUserText == "" || !draftMatchesCachedUserText(existing, latestUserText) {
				return "", false
			}
		}
		return "sent", true
	}

	needCommit := false
	for _, cand := range candidates {
		if _, ok := shouldReconcileLocked(cand, draftsStore["conv:"+cand.cid]); ok {
			needCommit = true
			break
		}
	}
	if !needCommit {
		draftsMu.Unlock()
		return 0
	}

	var historySnapshots []*RoamingDraft
	if err := commitDraftMutationLocked(func() {
		for _, cand := range candidates {
			scopeKey := "conv:" + cand.cid
			existing := draftsStore[scopeKey]
			reason, ok := shouldReconcileLocked(cand, existing)
			if !ok {
				continue
			}

			prevAttIDs := attachmentIDsFromDraft(existing)
			if reason == "sent" {
				sentAttachmentIDs = append(sentAttachmentIDs, prevAttIDs...)
			} else {
				historySnapshots = append(historySnapshots, cloneDraft(existing))
				clearedCandidateAttIDs = append(clearedCandidateAttIDs, prevAttIDs...)
			}

			prevUpdatedAtMs := existing.UpdatedAtMs
			nextRev := existing.Rev + 1
			draftsGlobalRev++
			tomb := &RoamingDraft{
				ScopeKey:             scopeKey,
				NodeID:               existing.NodeID,
				Rev:                  nextRev,
				GlobalRev:            draftsGlobalRev,
				Text:                 "",
				TextHash:             hashDraftText(""),
				UpdatedAtMs:          nowMs,
				WriterSeqs:           nextWriterSeqsMap(existing, "", "", "", 0),
				UpdatedByDeviceID:    "gateway",
				UpdatedByDeviceLabel: "Gateway",
				Deleted:              true,
				DeletedReason:        reason,
			}
			draftsStore[scopeKey] = tomb
			reconciled = append(reconciled, reconciledDraftItem{
				tomb:            cloneDraft(tomb),
				prevUpdatedAtMs: prevUpdatedAtMs,
				lastUserInputMs: cand.lastInputMs,
			})
		}
	}); err != nil {
		draftsMu.Unlock()
		slog.Warn("[Drafts] failed to persist reconciled drafts; rolled back", "err", err)
		return 0
	}
	for _, hSnap := range historySnapshots {
		appendDraftHistoryLocked(hSnap, "cleared", "Gateway")
	}
	if len(clearedCandidateAttIDs) > 0 {
		orphanAttachmentIDs = collectUnreferencedAttachmentIDsLocked(clearedCandidateAttIDs)
	}
	draftsMu.Unlock()

	if len(sentAttachmentIDs) > 0 {
		MarkAttachmentsSent(sentAttachmentIDs)
	}
	if len(orphanAttachmentIDs) > 0 {
		MarkAttachmentsOrphaned(orphanAttachmentIDs, time.Now())
	}
	for _, item := range reconciled {
		slog.Info("[Drafts] reconciled stale draft",
			"scope", item.tomb.ScopeKey,
			"reason", item.tomb.DeletedReason,
			"draftUpdatedAtMs", item.prevUpdatedAtMs,
			"lastUserInputMs", item.lastUserInputMs,
			"rev", item.tomb.Rev,
			"globalRev", item.tomb.GlobalRev,
		)
		emitDraftChange(p, item.tomb)
	}
	return len(reconciled)
}

// ReconcileDraftsWithSummaries reconciles active conv:* drafts against authoritative upstream
// lastUserInputTime values (from GetAllCascadeTrajectories) and deleted cascade tombstones.
// It strictly ignores lastModifiedTime and completedTime so next-turn drafts written while an
// agent is running or completing are never touched.
func (p *Proxy) ReconcileDraftsWithSummaries(summaries map[string]map[string]interface{}) int {
	activeConv := snapshotActiveConvDrafts()
	if len(activeConv) == 0 {
		return 0
	}
	var lastInputMsByCID map[string]int64
	if len(summaries) > 0 {
		for cid := range activeConv {
			s := summaries[cid]
			if s == nil {
				continue
			}
			rawInput, _ := s["lastUserInputTime"].(string)
			if strings.TrimSpace(rawInput) == "" {
				continue
			}
			if parsed, err := parseTime(rawInput); err == nil && !parsed.IsZero() {
				if lastInputMsByCID == nil {
					lastInputMsByCID = make(map[string]int64, len(activeConv))
				}
				lastInputMsByCID[cid] = parsed.UnixMilli()
			}
		}
	}
	return reconcileDraftsCore(p, activeConv, lastInputMsByCID)
}

// reconcileDraftsFromTaskTimings reconciles active conv:* drafts against in-memory taskTimingRecords
// before serving GET /gateway/drafts (or /api/v1/drafts), without ever nesting draftsMu and taskTimingMu.
func (p *Proxy) reconcileDraftsFromTaskTimings() int {
	activeConv := snapshotActiveConvDrafts()
	if len(activeConv) == 0 {
		return 0
	}
	cids := make([]string, 0, len(activeConv))
	for cid := range activeConv {
		cids = append(cids, cid)
	}
	lastInputMsByCID := snapshotLastUserInputMs(cids)
	return reconcileDraftsCore(p, activeConv, lastInputMsByCID)
}

// HandleDrafts serves GET, PUT, POST, and DELETE /gateway/drafts.
func (p *Proxy) HandleDrafts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p.handleDraftsGet(w, r)
	case http.MethodPut, http.MethodPost:
		p.handleDraftsPut(w, r)
	case http.MethodDelete:
		p.handleDraftsDelete(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *Proxy) handleDraftsGet(w http.ResponseWriter, r *http.Request) {
	pr, okPr := p.resolveLivePrincipal(r)
	if !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	}
	q := r.URL.Query()
	scopeParam := strings.TrimSpace(q.Get("scopeKey"))
	nodeParam := strings.TrimSpace(q.Get("nodeId"))
	sinceRevStr := strings.TrimSpace(q.Get("sinceRev"))
	includeDeleted := q.Get("includeDeleted") == "1" || q.Get("includeDeleted") == "true"

	var sinceRev uint64
	hasSinceRev := false
	if sinceRevStr != "" {
		if parsed, err := strconv.ParseUint(sinceRevStr, 10, 64); err == nil {
			sinceRev = parsed
			hasSinceRev = true
		}
	}

	if r.URL != nil && (r.URL.Path == "/api/v1/drafts" || r.URL.Path == "/gateway/drafts") {
		p.reconcileDraftsFromTaskTimings()
	}

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	gRev := draftsGlobalRev

	if scopeParam != "" {
		normKey, ok := normalizeDraftScopeKey(scopeParam)
		if !ok {
			draftsMu.Unlock()
			http.Error(w, "invalid scopeKey", http.StatusBadRequest)
			return
		}
		if pr != nil && !pr.IsAdmin() && !p.canPrincipalAccessDraftScope(pr, normKey) {
			draftsMu.Unlock()
			writePolicyForbidden(w, "project_forbidden", "当前账号无权访问该草稿作用域")
			return
		}
		d := cloneDraft(lookupDraftForReadLocked(normKey, nodeParam))
		draftsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"globalRev":    gRev,
			"serverTimeMs": time.Now().UnixMilli(),
			"draft":        d,
		})
		return
	}

	result := make(map[string]*RoamingDraft, len(draftsStore))
	for k, d := range draftsStore {
		if d == nil {
			continue
		}
		if nodeParam != "" {
			_, _, _, isCX1 := parseCodexPartitionedScopeKey(d.ScopeKey)
			if !isCX1 && !strings.EqualFold(d.NodeID, nodeParam) {
				continue
			}
		}
		if hasSinceRev {
			if d.GlobalRev <= sinceRev {
				continue
			}
		} else if d.Deleted && !includeDeleted {
			continue
		}
		outKey := d.ScopeKey
		if outKey == "" {
			outKey = k
		}
		if pr != nil && !pr.IsAdmin() && !p.canPrincipalAccessDraftScope(pr, outKey) {
			continue
		}
		if prev, occupied := result[outKey]; occupied && nodeParam == "" {
			if (prev.Deleted && !d.Deleted) || (prev.Deleted == d.Deleted && d.GlobalRev > prev.GlobalRev) {
				result[draftStoreKey(prev.ScopeKey, prev.NodeID)] = prev
				result[outKey] = cloneDraft(d)
			} else {
				result[k] = cloneDraft(d)
			}
			continue
		}
		result[outKey] = cloneDraft(d)
	}
	draftsMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"globalRev":    gRev,
		"serverTimeMs": time.Now().UnixMilli(),
		"drafts":       result,
	})
}

func (p *Proxy) handleDraftsPut(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	var req draftPutRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	scopeKey, ok := normalizeDraftScopeKey(req.ScopeKey)
	if !ok {
		http.Error(w, "invalid scopeKey", http.StatusBadRequest)
		return
	}
	if pr, okPr := p.resolveLivePrincipal(r); !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	} else if pr != nil && !pr.IsAdmin() && !p.canPrincipalAccessDraftScope(pr, scopeKey) {
		writePolicyForbidden(w, "project_forbidden", "当前账号无权修改该草稿作用域")
		return
	}
	if len(req.Text) > maxDraftTextBytes {
		http.Error(w, "draft text exceeds 512KB limit", http.StatusRequestEntityTooLarge)
		return
	}

	deviceID := strings.TrimSpace(req.DeviceID)
	writerID := strings.TrimSpace(req.WriterID)
	if writerID == "" {
		writerID = strings.TrimSpace(req.SessionID)
	}
	deviceLabel := strings.TrimSpace(req.DeviceLabel)
	cleanAtts := sanitizeDraftAttachments(req.Attachments)
	cleanRemoved := sanitizeRemovedIDs(req.RemovedAttachmentIDs)
	isEmpty := req.Clear || (strings.TrimSpace(req.Text) == "" && len(cleanAtts) == 0)
	nowMs := time.Now().UnixMilli()

	var (
		convCID         string
		convLastInputMs int64
		convDeleted     bool
	)
	if strings.HasPrefix(scopeKey, "conv:") && len(scopeKey) > len("conv:") && strings.TrimSpace(req.NodeID) == "" && !isEmpty && !req.Force {
		convCID = scopeKey[len("conv:"):]
		convDeleted = IsDeletedCascade(convCID)
		if !convDeleted {
			if m := snapshotLastUserInputMs([]string{convCID}); m != nil {
				convLastInputMs = m[convCID]
			}
		}
	}

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	explicitNode := strings.TrimSpace(req.NodeID)
	resolvedNodeID, nodeOK := resolveDraftNodeID(scopeKey, explicitNode, draftsStore[draftStoreKey(scopeKey, explicitNode)])
	if !nodeOK {
		draftsMu.Unlock()
		http.Error(w, "invalid or mismatched nodeId", http.StatusBadRequest)
		return
	}
	storeKey := draftStoreKey(scopeKey, resolvedNodeID)
	existing := draftsStore[storeKey]
	resolvedOriginNodeID := resolveDraftOriginNodeID(req.OriginNodeID, resolvedNodeID, existing)
	resolvedOriginThreadID := resolveDraftOriginThreadID(req.OriginThreadID, existing)

	sameDeviceID := existing != nil && deviceID != "" && existing.UpdatedByDeviceID == deviceID
	hasDistinctWriter := writerID != "" && existing != nil && existing.UpdatedByWriterID != "" && writerID != existing.UpdatedByWriterID
	sameExplicitWriter := sameDeviceID && writerID != "" && existing.UpdatedByWriterID != "" && writerID == existing.UpdatedByWriterID
	sameWriterOrLegacy := sameDeviceID && !hasDistinctWriter

	candidateDraft := &RoamingDraft{
		ScopeKey:       scopeKey,
		NodeID:         resolvedNodeID,
		OriginNodeID:   resolvedOriginNodeID,
		OriginThreadID: resolvedOriginThreadID,
		Text:           req.Text,
		RichText:       req.RichText,
		Attachments:    cleanAtts,
	}

	// Rule 0 (N06 / G07): Per-(scopeKey, writerKey) monotonic clientSeq guard — zero side effects.
	// Enforced across ALL write modes (including force=true, clear=true, reason=sent, and after cross-writer
	// edits or same-text no-op deduplication) so out-of-order late arrivals never overwrite newer revisions.
	maxAcceptedSeq := lookupMaxAcceptedWriterSeq(existing, writerID, req.WriterSessionID, deviceID)
	if existing != nil && req.ClientSeq > 0 && maxAcceptedSeq > 0 && req.ClientSeq <= maxAcceptedSeq {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		status := "stale_ignored"
		if sameExplicitWriter {
			if existing.Deleted {
				if req.ClientSeq == maxAcceptedSeq && isEmpty && existing.DeletedReason == normalizeDraftReason(req.Reason, "cleared") {
					status = "ok"
				} else if !req.Force {
					if existing.DeletedReason == "sent" {
						status = "superseded_by_sent"
					} else {
						status = "superseded_by_delete"
					}
				}
			} else if !isEmpty &&
				existing.NodeID == resolvedNodeID &&
				existing.OriginNodeID == resolvedOriginNodeID &&
				existing.OriginThreadID == resolvedOriginThreadID &&
				existing.TextHash == hashDraftText(req.Text) &&
				draftAttachmentsEqual(existing.Attachments, cleanAtts) &&
				existing.WorkspaceURI == strings.TrimSpace(req.WorkspaceURI) &&
				existing.Title == strings.TrimSpace(req.Title) {
				status = "ok"
			}
		}
		draftsMu.Unlock()
		writeDraftJSON(w, http.StatusOK, map[string]any{
			"status":    status,
			"globalRev": gRev,
			"draft":     snap,
		})
		return
	}

	// Rule 2: Authoritative Sent & Delete Tombstone protection + Monotonic Timestamp/Seq guard.
	// Prevents out-of-order in-flight PUTs or offline clients from resurrecting a sent/deleted draft,
	// while allowing a freshly reloaded writer session (whose list GET omitted deleted tombstones) or
	// a client already causally aligned to baseRev >= existing.Rev to save new post-send drafts.
	if existing != nil && existing.Deleted && !req.Force {
		isStaleRev := req.BaseRev < existing.Rev
		if isStaleRev && req.BaseRev == 0 && !isEmpty &&
			writerID != "" && writerID != existing.UpdatedByWriterID &&
			req.ClientUpdatedAtMs > existing.UpdatedAtMs &&
			(existing.ClientUpdatedAtMs == 0 || req.ClientUpdatedAtMs > existing.ClientUpdatedAtMs) &&
			!matchesRecentSentLedgerLocked(scopeKey, candidateDraft, req.ClientUpdatedAtMs, nowMs) {
			isStaleRev = false
		}
		isStaleClientTs := isStaleRev && ((req.ClientUpdatedAtMs > 0 && existing.ClientUpdatedAtMs > 0 && req.ClientUpdatedAtMs <= existing.ClientUpdatedAtMs) ||
			(req.ClientUpdatedAtMs > 0 && existing.UpdatedAtMs > 0 && req.ClientUpdatedAtMs < existing.UpdatedAtMs))
		isStaleClientSeq := req.ClientSeq > 0 && existing.ClientSeq > 0 && req.ClientSeq <= existing.ClientSeq &&
			(sameExplicitWriter || (sameWriterOrLegacy && isStaleRev))
		if existing.DeletedReason == "sent" {
			matchesRecentSent := isStaleRev && !isEmpty && nowMs-existing.UpdatedAtMs <= draftRecentSentGuardWindowMs &&
				matchesRecentSentLedgerLocked(scopeKey, candidateDraft, req.ClientUpdatedAtMs, nowMs)
			if isStaleRev || isStaleClientTs || isStaleClientSeq || matchesRecentSent {
				snap := cloneDraft(existing)
				gRev := draftsGlobalRev
				draftsMu.Unlock()
				slog.Info("[Drafts] superseded_by_sent", "scope", scopeKey, "baseRev", req.BaseRev, "serverRev", snap.Rev, "clientTs", req.ClientUpdatedAtMs, "clientSeq", req.ClientSeq, "device", deviceLabel)
				writeDraftJSON(w, http.StatusOK, map[string]any{
					"status":    "superseded_by_sent",
					"globalRev": gRev,
					"draft":     snap,
				})
				return
			}
		} else if !isEmpty && (isStaleRev || isStaleClientTs || isStaleClientSeq) {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			slog.Info("[Drafts] superseded_by_delete", "scope", scopeKey, "baseRev", req.BaseRev, "serverRev", snap.Rev, "reason", snap.DeletedReason, "clientTs", req.ClientUpdatedAtMs, "clientSeq", req.ClientSeq, "device", deviceLabel)
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    "superseded_by_delete",
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
	}

	// Rule 2b (N06): Reverse-race guard — strictly scoped so matchesRecentSentLedgerLocked NEVER deletes
	// an active post-send draft! Only creates a rev=1 tombstone when existing == nil; when existing is
	// already a tombstone or an active newer draft (req.BaseRev < existing.Rev), returns existing with zero side effects.
	if !isEmpty && !req.Force && matchesRecentSentLedgerLocked(scopeKey, candidateDraft, req.ClientUpdatedAtMs, nowMs) {
		if existing == nil {
			var tomb *RoamingDraft
			if err := commitDraftMutationLocked(func() {
				draftsGlobalRev++
				tomb = &RoamingDraft{
					ScopeKey:             scopeKey,
					NodeID:               resolvedNodeID,
					Rev:                  1,
					GlobalRev:            draftsGlobalRev,
					Text:                 "",
					TextHash:             hashDraftText(""),
					UpdatedAtMs:          nowMs,
					ClientUpdatedAtMs:    req.ClientUpdatedAtMs,
					ClientSeq:            req.ClientSeq,
					WriterSeqs:           nextWriterSeqsMap(nil, writerID, req.WriterSessionID, deviceID, req.ClientSeq),
					UpdatedByDeviceID:    "gateway",
					UpdatedByWriterID:    writerID,
					UpdatedByDeviceLabel: "Gateway",
					Deleted:              true,
					DeletedReason:        "sent",
				}
				draftsStore[storeKey] = tomb
			}); err != nil {
				draftsMu.Unlock()
				slog.Warn("[Drafts] failed to persist late-put sent tombstone; rolled back", "err", err)
				writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
				return
			}
			var sentAttIDs []string
			for _, a := range cleanAtts {
				sentAttIDs = append(sentAttIDs, a.AttachmentID)
			}
			snap := cloneDraft(tomb)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			if len(sentAttIDs) > 0 {
				MarkAttachmentsSent(sentAttIDs)
			}
			slog.Info("[Drafts] late initial PUT matched recent sent message; tombstoned", "scope", scopeKey, "rev", snap.Rev, "device", deviceLabel)
			emitDraftChange(p, snap)
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    "superseded_by_sent",
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
		if req.BaseRev < existing.Rev {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			status := "superseded_by_sent"
			if existing.Deleted && existing.DeletedReason != "sent" {
				status = "superseded_by_delete"
			}
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    status,
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
	}

	// Rule 2c: Zombie resurrection guard for brand-new (existing == nil) conv:* PUTs.
	// Blocks deleted cascades, attachment-only payloads whose attachments all predate lastUserInputTime,
	// or stale clientUpdatedAtMs predating lastUserInputTime even after a tombstone expired.
	if existing == nil && !isEmpty && !req.Force && convCID != "" && resolvedNodeID == "" {
		staleDeleted := convDeleted
		staleAttOnly := !staleDeleted && strings.TrimSpace(req.Text) == "" && attachmentsAllPredateInput(cleanAtts, convLastInputMs)
		staleClientTs := !staleDeleted && req.ClientUpdatedAtMs > 0 && convLastInputMs > 0 &&
			convLastInputMs > req.ClientUpdatedAtMs+draftUserInputReconcileGraceMs
		if staleDeleted || staleAttOnly || staleClientTs {
			reason := "sent"
			status := "superseded_by_sent"
			if staleDeleted {
				reason = "cleared"
				status = "superseded_by_delete"
			}
			var tomb *RoamingDraft
			if err := commitDraftMutationLocked(func() {
				draftsGlobalRev++
				tomb = &RoamingDraft{
					ScopeKey:             scopeKey,
					NodeID:               resolvedNodeID,
					Rev:                  1,
					GlobalRev:            draftsGlobalRev,
					Text:                 "",
					TextHash:             hashDraftText(""),
					UpdatedAtMs:          nowMs,
					ClientUpdatedAtMs:    req.ClientUpdatedAtMs,
					ClientSeq:            req.ClientSeq,
					WriterSeqs:           nextWriterSeqsMap(nil, writerID, req.WriterSessionID, deviceID, req.ClientSeq),
					UpdatedByDeviceID:    "gateway",
					UpdatedByWriterID:    writerID,
					UpdatedByDeviceLabel: "Gateway",
					Deleted:              true,
					DeletedReason:        reason,
				}
				draftsStore[storeKey] = tomb
			}); err != nil {
				draftsMu.Unlock()
				slog.Warn("[Drafts] failed to persist stale-resurrection tombstone; rolled back", "err", err)
				writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
				return
			}
			snap := cloneDraft(tomb)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			slog.Info("[Drafts] blocked stale conv resurrection PUT", "scope", scopeKey, "reason", reason, "staleDeleted", staleDeleted, "staleAttOnly", staleAttOnly, "staleClientTs", staleClientTs, "device", deviceLabel)
			emitDraftChange(p, snap)
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    status,
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
	}

	// Legacy writerId-less same-device monotonic seq / clientUpdatedAtMs protection against out-of-order network arrivals.
	if existing != nil && !existing.Deleted && !req.Force && sameWriterOrLegacy {
		staleSeq := req.ClientSeq > 0 && existing.ClientSeq > 0 && req.ClientSeq <= existing.ClientSeq &&
			(sameExplicitWriter || req.BaseRev < existing.Rev)
		staleTs := req.ClientUpdatedAtMs > 0 && existing.ClientUpdatedAtMs > 0 && req.ClientUpdatedAtMs < existing.ClientUpdatedAtMs && req.BaseRev < existing.Rev
		if staleSeq || staleTs {
			isIdempotent := !isEmpty &&
				existing.NodeID == resolvedNodeID &&
				existing.OriginNodeID == resolvedOriginNodeID &&
				existing.OriginThreadID == resolvedOriginThreadID &&
				existing.TextHash == hashDraftText(req.Text) &&
				draftAttachmentsEqual(existing.Attachments, cleanAtts) &&
				existing.WorkspaceURI == strings.TrimSpace(req.WorkspaceURI) &&
				existing.Title == strings.TrimSpace(req.Title)
			status := "stale_ignored"
			if isIdempotent {
				status = "ok"
			}
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    status,
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
	}

	if existing != nil && !existing.Deleted && req.Force && (req.BaseRev == 0 || req.BaseRev != existing.Rev) {
		mergedAtts, _ := mergeDraftAttachmentsORSet(existing.Attachments, existing.RemovedAttachmentIDs, cleanAtts, cleanRemoved)
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		slog.Info("[Drafts] 409 conflict on stale force PUT", "scope", scopeKey, "baseRev", req.BaseRev, "serverRev", snap.Rev, "from", deviceLabel)
		writeDraftJSON(w, http.StatusConflict, map[string]any{
			"status":            "conflict",
			"error":             "draft_conflict",
			"globalRev":         gRev,
			"serverDraft":       snap,
			"mergedAttachments": mergedAtts,
		})
		return
	}

	// Never allow a stale empty clear or stale simultaneous text+attachment drop to bypass OCC,
	// even if it claims the same deviceId (e.g. F5 reload hydration race or out-of-order keepalive).
	dropsTextAndAtts := existing != nil && len(req.Text) < len(existing.Text) && len(cleanAtts) < len(existing.Attachments)
	sameDevice := existing != nil && sameWriterOrLegacy && !existing.Deleted && !isEmpty && !dropsTextAndAtts
	isConcurrentCrossDevice := existing != nil && !existing.Deleted && !req.Force && req.BaseRev < existing.Rev && !sameDevice

	if isConcurrentCrossDevice {
		// Rule 3: OR-Set attachment merge + smart text merge or non-destructive 409 Conflict.
		mergedAtts, mergedRem := mergeDraftAttachmentsORSet(existing.Attachments, existing.RemovedAttachmentIDs, cleanAtts, cleanRemoved)

		if isEmpty {
			// Stale empty/clear push must never wipe another device's newer non-empty draft!
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusConflict, map[string]any{
				"status":            "conflict",
				"error":             "draft_conflict",
				"globalRev":         gRev,
				"serverDraft":       snap,
				"mergedAttachments": mergedAtts,
			})
			return
		}

		serverText := existing.Text
		clientText := req.Text
		var resolvedText string
		var resolvedRich *DraftRichText
		canAutoMerge := false

		switch {
		case serverText == clientText:
			resolvedText = serverText
			resolvedRich = existing.RichText
			if resolvedRich == nil {
				resolvedRich = sanitizeRichText(req.RichText, hashDraftText(resolvedText))
			}
			canAutoMerge = true
		case strings.TrimSpace(serverText) == "":
			resolvedText = clientText
			resolvedRich = sanitizeRichText(req.RichText, hashDraftText(resolvedText))
			canAutoMerge = true
		case strings.TrimSpace(clientText) == "":
			resolvedText = serverText
			resolvedRich = existing.RichText
			canAutoMerge = true
		case strings.HasPrefix(clientText, serverText):
			resolvedText = clientText
			resolvedRich = sanitizeRichText(req.RichText, hashDraftText(resolvedText))
			canAutoMerge = true
		case strings.HasPrefix(serverText, clientText):
			resolvedText = serverText
			resolvedRich = existing.RichText
			canAutoMerge = true
		}

		if !canAutoMerge {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			slog.Info("[Drafts] 409 conflict", "scope", scopeKey, "baseRev", req.BaseRev, "serverRev", snap.Rev, "from", deviceLabel, "serverDev", snap.UpdatedByDeviceLabel)
			writeDraftJSON(w, http.StatusConflict, map[string]any{
				"status":            "conflict",
				"error":             "draft_conflict",
				"globalRev":         gRev,
				"serverDraft":       snap,
				"mergedAttachments": mergedAtts,
			})
			return
		}

		// Auto-merged cleanly (prefix extension or attachment-only delta).
		wsURI := strings.TrimSpace(req.WorkspaceURI)
		if wsURI == "" {
			wsURI = existing.WorkspaceURI
		}
		wsName := strings.TrimSpace(req.WorkspaceName)
		if wsName == "" {
			wsName = existing.WorkspaceName
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = existing.Title
		}
		nextHash := hashDraftText(resolvedText)
		prevAttIDs := attachmentIDsFromDraft(existing)
		var saved *RoamingDraft
		if err := commitDraftMutationLocked(func() {
			draftsGlobalRev++
			saved = &RoamingDraft{
				ScopeKey:             scopeKey,
				NodeID:               resolvedNodeID,
				OriginNodeID:         resolvedOriginNodeID,
				OriginThreadID:       resolvedOriginThreadID,
				Rev:                  existing.Rev + 1,
				GlobalRev:            draftsGlobalRev,
				Text:                 resolvedText,
				TextHash:             nextHash,
				RichText:             sanitizeRichText(resolvedRich, nextHash),
				Attachments:          mergedAtts,
				RemovedAttachmentIDs: mergedRem,
				WorkspaceURI:         wsURI,
				WorkspaceName:        wsName,
				Title:                title,
				UpdatedAtMs:          nowMs,
				ClientUpdatedAtMs:    req.ClientUpdatedAtMs,
				ClientSeq:            req.ClientSeq,
				WriterSeqs:           nextWriterSeqsMap(existing, writerID, req.WriterSessionID, deviceID, req.ClientSeq),
				UpdatedByDeviceID:    deviceID,
				UpdatedByWriterID:    writerID,
				UpdatedByDeviceLabel: deviceLabel,
				Deleted:              false,
				DeletedReason:        "",
			}
			draftsStore[storeKey] = saved
		}); err != nil {
			draftsMu.Unlock()
			slog.Warn("[Drafts] failed to persist auto-merged draft; rolled back", "err", err)
			writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
			return
		}
		activeIDs := attachmentIDsFromDraft(saved)
		orphanIDs := collectUnreferencedAttachmentIDsLocked(append(prevAttIDs, mergedRem...))
		snap := cloneDraft(saved)
		gRev := draftsGlobalRev
		draftsMu.Unlock()

		if len(activeIDs) > 0 {
			ClearAttachmentsOrphaned(activeIDs)
		}
		if len(orphanIDs) > 0 {
			MarkAttachmentsOrphaned(orphanIDs, time.Now())
		}
		emitDraftChange(p, snap)
		writeDraftJSON(w, http.StatusOK, map[string]any{
			"status":    "merged",
			"globalRev": gRev,
			"draft":     snap,
		})
		return
	}

	// Rule 1: Fast-path monotonic save or clear.
	if isEmpty {
		clearReason := normalizeDraftReason(req.Reason, "cleared")
		if existing == nil || (existing.Deleted && existing.DeletedReason == clearReason) {
			// Already absent or cleared with same reason; return current snapshot idempotently.
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    "ok",
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
		// A PUT clear with reason="sent" MUST strictly match existing.Rev (req.Force cannot bypass baseRev
		// to wipe another writer's newer unsent draft!).
		if !existing.Deleted && (req.BaseRev == 0 || req.BaseRev != existing.Rev) {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusConflict, map[string]any{
				"status":      "conflict",
				"error":       "draft_conflict",
				"globalRev":   gRev,
				"serverDraft": snap,
			})
			return
		}
		prevAttIDs := append(attachmentIDsFromDraft(existing), cleanRemoved...)
		prevTextLen := len(existing.Text)
		prevAttCount := len(existing.Attachments)
		historySnap := cloneDraft(existing)
		nextRev := existing.Rev + 1
		var saved *RoamingDraft
		if err := commitDraftMutationLocked(func() {
			draftsGlobalRev++
			saved = &RoamingDraft{
				ScopeKey:             scopeKey,
				NodeID:               resolvedNodeID,
				Rev:                  nextRev,
				GlobalRev:            draftsGlobalRev,
				Text:                 "",
				TextHash:             hashDraftText(""),
				UpdatedAtMs:          nowMs,
				ClientUpdatedAtMs:    req.ClientUpdatedAtMs,
				ClientSeq:            req.ClientSeq,
				WriterSeqs:           nextWriterSeqsMap(existing, writerID, req.WriterSessionID, deviceID, req.ClientSeq),
				UpdatedByDeviceID:    deviceID,
				UpdatedByWriterID:    writerID,
				UpdatedByDeviceLabel: deviceLabel,
				Deleted:              true,
				DeletedReason:        clearReason,
			}
			draftsStore[storeKey] = saved
		}); err != nil {
			draftsMu.Unlock()
			slog.Warn("[Drafts] failed to persist cleared draft; rolled back", "err", err)
			writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
			return
		}
		if clearReason != "sent" {
			appendDraftHistoryLocked(historySnap, clearReason, deviceLabel)
		}
		var orphanIDs []string
		if clearReason != "sent" {
			orphanIDs = collectUnreferencedAttachmentIDsLocked(prevAttIDs)
		}
		snap := cloneDraft(saved)
		gRev := draftsGlobalRev
		draftsMu.Unlock()

		slog.Info("[Drafts] cleared", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "reason", clearReason, "prevTextLen", prevTextLen, "prevAtts", prevAttCount, "force", req.Force)

		if clearReason == "sent" {
			if len(prevAttIDs) > 0 {
				MarkAttachmentsSent(prevAttIDs)
			}
		} else if len(orphanIDs) > 0 {
			MarkAttachmentsOrphaned(orphanIDs, time.Now())
		}
		emitDraftChange(p, snap)
		writeDraftJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"globalRev": gRev,
			"draft":     snap,
		})
		return
	}

	nextHash := hashDraftText(req.Text)
	// Preserve Desktop Web Lexical richText sidecar when a plain-text client (mobile/PWA)
	// saves the same canonical text with req.RichText == nil (T5-004 / T3-015).
	resolvedRich := sanitizeRichText(req.RichText, nextHash)
	if req.RichText == nil && existing != nil && !existing.Deleted && existing.TextHash == nextHash && existing.RichText != nil {
		resolvedRich = sanitizeRichText(existing.RichText, nextHash)
	}

	// No-op write deduplication: if text, attachments, and metadata are identical to active draft, avoid rev churn,
	// while advancing & persisting WriterSeqs so out-of-order intermediate clientSeqs remain strictly rejected.
	if existing != nil && !existing.Deleted && existing.TextHash == nextHash &&
		existing.NodeID == resolvedNodeID &&
		existing.OriginNodeID == resolvedOriginNodeID &&
		existing.OriginThreadID == resolvedOriginThreadID &&
		draftAttachmentsEqual(existing.Attachments, cleanAtts) &&
		existing.WorkspaceURI == strings.TrimSpace(req.WorkspaceURI) &&
		existing.Title == strings.TrimSpace(req.Title) &&
		draftRichTextEqual(existing.RichText, resolvedRich) {
		if req.ClientSeq > maxAcceptedSeq && draftWriterSeqKey(writerID, req.WriterSessionID, deviceID) != "" {
			_ = commitDraftMutationLocked(func() {
				cp := cloneDraft(existing)
				cp.WriterSeqs = nextWriterSeqsMap(existing, writerID, req.WriterSessionID, deviceID, req.ClientSeq)
				if sameWriterOrLegacy && req.ClientSeq > cp.ClientSeq {
					cp.ClientSeq = req.ClientSeq
				}
				draftsStore[storeKey] = cp
				existing = cp
			})
		}
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		writeDraftJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"globalRev": gRev,
			"draft":     snap,
		})
		return
	}

	var nextRev uint64 = 1
	if existing != nil {
		nextRev = existing.Rev + 1
	}
	// Preserve previously recorded removed IDs not re-added in this save (capped).
	var combinedRemoved []string
	if existing != nil && !existing.Deleted {
		activeSet := make(map[string]struct{}, len(cleanAtts))
		for _, a := range cleanAtts {
			activeSet[a.AttachmentID] = struct{}{}
		}
		for _, id := range append(append([]string{}, existing.RemovedAttachmentIDs...), cleanRemoved...) {
			if _, ok := activeSet[id]; !ok {
				combinedRemoved = append(combinedRemoved, id)
			}
		}
		combinedRemoved = sanitizeRemovedIDs(combinedRemoved)
	} else {
		combinedRemoved = cleanRemoved
	}

	prevAttIDs := attachmentIDsFromDraft(existing)
	var shrunkHistorySnap *RoamingDraft
	if existing != nil && !existing.Deleted {
		shrunkSignificantly := len(existing.Text)-len(req.Text) >= 32
		lostAttachments := len(existing.Attachments) > 0 && len(cleanAtts) < len(existing.Attachments)
		if shrunkSignificantly || lostAttachments {
			shrunkHistorySnap = cloneDraft(existing)
		}
	}
	var saved *RoamingDraft
	if err := commitDraftMutationLocked(func() {
		draftsGlobalRev++
		saved = &RoamingDraft{
			ScopeKey:             scopeKey,
			NodeID:               resolvedNodeID,
			OriginNodeID:         resolvedOriginNodeID,
			OriginThreadID:       resolvedOriginThreadID,
			Rev:                  nextRev,
			GlobalRev:            draftsGlobalRev,
			Text:                 req.Text,
			TextHash:             nextHash,
			RichText:             resolvedRich,
			Attachments:          cleanAtts,
			RemovedAttachmentIDs: combinedRemoved,
			WorkspaceURI:         strings.TrimSpace(req.WorkspaceURI),
			WorkspaceName:        strings.TrimSpace(req.WorkspaceName),
			Title:                strings.TrimSpace(req.Title),
			UpdatedAtMs:          nowMs,
			ClientUpdatedAtMs:    req.ClientUpdatedAtMs,
			ClientSeq:            req.ClientSeq,
			WriterSeqs:           nextWriterSeqsMap(existing, writerID, req.WriterSessionID, deviceID, req.ClientSeq),
			UpdatedByDeviceID:    deviceID,
			UpdatedByWriterID:    writerID,
			UpdatedByDeviceLabel: deviceLabel,
			Deleted:              false,
			DeletedReason:        "",
		}
		draftsStore[storeKey] = saved
	}); err != nil {
		draftsMu.Unlock()
		slog.Warn("[Drafts] failed to persist draft; rolled back", "err", err)
		writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
		return
	}
	if shrunkHistorySnap != nil {
		appendDraftHistoryLocked(shrunkHistorySnap, "shrunk", deviceLabel)
	}
	activeIDs := attachmentIDsFromDraft(saved)
	orphanIDs := collectUnreferencedAttachmentIDsLocked(append(prevAttIDs, combinedRemoved...))
	snap := cloneDraft(saved)
	gRev := draftsGlobalRev
	draftsMu.Unlock()

	if len(activeIDs) > 0 {
		ClearAttachmentsOrphaned(activeIDs)
	}
	if len(orphanIDs) > 0 {
		MarkAttachmentsOrphaned(orphanIDs, time.Now())
	}
	slog.Info("[Drafts] saved", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "textLen", len(snap.Text), "atts", len(snap.Attachments), "force", req.Force)
	emitDraftChange(p, snap)
	writeDraftJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"globalRev": gRev,
		"draft":     snap,
	})
}

func sentAttachmentsMatchQuery(q url.Values, active []DraftAttachment) bool {
	rawIDs := strings.TrimSpace(q.Get("sentAttachmentIds"))
	if len(active) == 0 {
		return rawIDs == ""
	}
	if rawIDs == "" {
		return false
	}
	parts := strings.Split(rawIDs, ",")
	want := make(map[string]struct{}, len(active))
	for _, a := range active {
		want[strings.ToLower(strings.TrimSpace(a.AttachmentID))] = struct{}{}
	}
	got := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		id := strings.ToLower(strings.TrimSpace(p))
		if id != "" {
			got[id] = struct{}{}
		}
	}
	if len(got) != len(want) {
		return false
	}
	for id := range want {
		if _, ok := got[id]; !ok {
			return false
		}
	}
	return true
}

func (p *Proxy) handleDraftsDelete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scopeKey, ok := normalizeDraftScopeKey(q.Get("scopeKey"))
	if !ok {
		http.Error(w, "invalid scopeKey", http.StatusBadRequest)
		return
	}
	if pr, okPr := p.resolveLivePrincipal(r); !okPr {
		writePolicyUnauthorized(w, "登录态已失效或账号已停用")
		return
	} else if pr != nil && !pr.IsAdmin() && !p.canPrincipalAccessDraftScope(pr, scopeKey) {
		writePolicyForbidden(w, "project_forbidden", "当前账号无权删除该草稿作用域")
		return
	}
	reason := normalizeDraftReason(q.Get("reason"), "cleared")
	deviceID := strings.TrimSpace(q.Get("deviceId"))
	writerID := strings.TrimSpace(q.Get("writerId"))
	if writerID == "" {
		writerID = strings.TrimSpace(q.Get("sessionId"))
	}
	originWriterID := strings.TrimSpace(q.Get("originWriterId"))
	sentTextHash := strings.ToLower(strings.TrimSpace(q.Get("sentTextHash")))
	sentText := q.Get("sentText")
	deviceLabel := strings.TrimSpace(q.Get("deviceLabel"))
	var baseRev uint64
	hasBaseRev := false
	if raw := strings.TrimSpace(q.Get("baseRev")); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			http.Error(w, "invalid baseRev", http.StatusBadRequest)
			return
		}
		baseRev = parsed
		hasBaseRev = true
	}
	var clientTsMs int64
	if rawTs := strings.TrimSpace(q.Get("clientTsMs")); rawTs != "" {
		if parsed, err := strconv.ParseInt(rawTs, 10, 64); err == nil && parsed > 0 {
			clientTsMs = parsed
		}
	}
	var clientSeq uint64
	if rawSeq := strings.TrimSpace(q.Get("clientSeq")); rawSeq != "" {
		if parsed, err := strconv.ParseUint(rawSeq, 10, 64); err == nil && parsed > 0 {
			clientSeq = parsed
		}
	}
	nowMs := time.Now().UnixMilli()

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	explicitDelNode := strings.TrimSpace(q.Get("nodeId"))
	resolvedNodeID, nodeOK := resolveDraftNodeID(scopeKey, explicitDelNode, draftsStore[draftStoreKey(scopeKey, explicitDelNode)])
	if !nodeOK {
		draftsMu.Unlock()
		http.Error(w, "invalid or mismatched nodeId", http.StatusBadRequest)
		return
	}
	storeKey := draftStoreKey(scopeKey, resolvedNodeID)
	existing := draftsStore[storeKey]
	writerSessionID := strings.TrimSpace(q.Get("writerSessionId"))
	sameExplicitWriter := existing != nil && deviceID != "" && writerID != "" &&
		existing.UpdatedByDeviceID == deviceID && existing.UpdatedByWriterID == writerID
	maxAcceptedSeq := lookupMaxAcceptedWriterSeq(existing, writerID, writerSessionID, deviceID)
	if existing != nil && clientSeq > 0 && maxAcceptedSeq > 0 && (clientSeq < maxAcceptedSeq || (clientSeq == maxAcceptedSeq && (!existing.Deleted || !sameExplicitWriter))) {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		writeDraftJSON(w, http.StatusConflict, map[string]any{
			"status":      "conflict",
			"error":       "stale_client_seq",
			"globalRev":   gRev,
			"serverDraft": snap,
		})
		return
	}
	staleSameWriterSeq := sameExplicitWriter && clientSeq > 0 && existing.ClientSeq > 0 && clientSeq <= existing.ClientSeq

	if reason == "sent" {
		if existing == nil {
			if sentText != "" || sentTextHash != "" {
				recordRecentSentDraftLocked(recentSentDraftEntry{
					sentAtMs:     nowMs,
					sentText:     sentText,
					sentTextHash: sentTextHash,
					nodeID:       resolvedNodeID,
					scopeKeys:    map[string]struct{}{scopeKey: {}},
				}, nowMs)
			}
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    "ok",
				"globalRev": gRev,
				"draft": &RoamingDraft{
					ScopeKey:      scopeKey,
					NodeID:        resolvedNodeID,
					Rev:           0,
					GlobalRev:     gRev,
					TextHash:      hashDraftText(""),
					UpdatedAtMs:   nowMs,
					Deleted:       true,
					DeletedReason: "sent",
				},
			})
			return
		}
		if existing.Deleted {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusOK, map[string]any{
				"status":    "ok",
				"globalRev": gRev,
				"draft":     snap,
			})
			return
		}
		// existing != nil && !existing.Deleted: MUST strictly match pre-send revision (neither reason=sent, force=1,
		// nor same deviceId/writerId may bypass pre-send version verification!).
		originMismatch := originWriterID != "" && existing.UpdatedByWriterID != "" && originWriterID != existing.UpdatedByWriterID
		versionMatched := hasBaseRev && baseRev > 0 && baseRev == existing.Rev && !originMismatch && !staleSameWriterSeq &&
			sentAttachmentsMatchQuery(q, existing.Attachments)
		// Two nodes can have the same CID, author and revision. Bind the
		// source of the send independently of the DELETE routing parameter.
		if resolvedNodeID != "" && !strings.HasPrefix(scopeKey, "cx1:") {
			versionMatched = versionMatched && q.Get("originNodeId") == resolvedNodeID && sentTextHash == existing.TextHash &&
				originWriterID != "" && originWriterID == existing.UpdatedByWriterID
		} else if sentTextHash != "" {
			versionMatched = versionMatched && sentTextHash == existing.TextHash
		}
		if !versionMatched {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			slog.Warn("[Drafts] sent delete 409 conflict",
				"scope", scopeKey,
				"nodeId", resolvedNodeID,
				"originNodeId", q.Get("originNodeId"),
				"baseRev", baseRev,
				"serverRev", snap.Rev,
				"originMismatch", originMismatch,
				"staleSeq", staleSameWriterSeq,
				"hasTextHash", sentTextHash != "",
				"textHashMatch", sentTextHash == snap.TextHash,
				"draftAtts", len(snap.Attachments),
				"device", deviceLabel,
			)
			writeDraftJSON(w, http.StatusConflict, map[string]any{
				"status":      "conflict",
				"error":       "draft_conflict",
				"globalRev":   gRev,
				"serverDraft": snap,
			})
			return
		}

		prevAttIDs := attachmentIDsFromDraft(existing)
		prevText := existing.Text
		prevTextHash := existing.TextHash
		nextRev := existing.Rev + 1
		var tomb *RoamingDraft
		if err := commitDraftMutationLocked(func() {
			draftsGlobalRev++
			tomb = &RoamingDraft{
				ScopeKey:             scopeKey,
				NodeID:               resolvedNodeID,
				Rev:                  nextRev,
				GlobalRev:            draftsGlobalRev,
				Text:                 "",
				TextHash:             hashDraftText(""),
				UpdatedAtMs:          nowMs,
				ClientUpdatedAtMs:    clientTsMs,
				ClientSeq:            clientSeq,
				WriterSeqs:           nextWriterSeqsMap(existing, writerID, writerSessionID, deviceID, clientSeq),
				UpdatedByDeviceID:    deviceID,
				UpdatedByWriterID:    writerID,
				UpdatedByDeviceLabel: deviceLabel,
				Deleted:              true,
				DeletedReason:        "sent",
			}
			draftsStore[storeKey] = tomb
		}); err != nil {
			draftsMu.Unlock()
			slog.Warn("[Drafts] failed to persist sent delete; rolled back", "err", err)
			writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
			return
		}
		recordRecentSentDraftLocked(recentSentDraftEntry{
			sentAtMs:     nowMs,
			sentText:     prevText,
			sentTextHash: prevTextHash,
			nodeID:       resolvedNodeID,
			scopeKeys:    map[string]struct{}{scopeKey: {}},
		}, nowMs)
		snap := cloneDraft(tomb)
		gRev := draftsGlobalRev
		draftsMu.Unlock()

		if len(prevAttIDs) > 0 {
			MarkAttachmentsSent(prevAttIDs)
		}
		slog.Info("[Drafts] deleted", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "reason", reason)
		emitDraftChange(p, snap)
		writeDraftJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"globalRev": gRev,
			"draft":     snap,
		})
		return
	}

	// Non-sent explicit clear/delete:
	if existing == nil || (existing.Deleted && existing.DeletedReason == reason) {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		writeDraftJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"globalRev": gRev,
			"draft":     snap,
		})
		return
	}
	if existing != nil && !existing.Deleted {
		mustRejectDelete := staleSameWriterSeq || !hasBaseRev || baseRev == 0 || baseRev != existing.Rev
		if mustRejectDelete {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			writeDraftJSON(w, http.StatusConflict, map[string]any{
				"status":      "conflict",
				"error":       "draft_conflict",
				"globalRev":   gRev,
				"serverDraft": snap,
			})
			return
		}
	}

	prevAttIDs := attachmentIDsFromDraft(existing)
	historySnap := cloneDraft(existing)
	var nextRev uint64 = 1
	if existing != nil {
		nextRev = existing.Rev + 1
	}
	var tomb *RoamingDraft
	if err := commitDraftMutationLocked(func() {
		draftsGlobalRev++
		tomb = &RoamingDraft{
			ScopeKey:             scopeKey,
			NodeID:               resolvedNodeID,
			Rev:                  nextRev,
			GlobalRev:            draftsGlobalRev,
			Text:                 "",
			TextHash:             hashDraftText(""),
			UpdatedAtMs:          nowMs,
			ClientUpdatedAtMs:    clientTsMs,
			ClientSeq:            clientSeq,
			WriterSeqs:           nextWriterSeqsMap(existing, writerID, writerSessionID, deviceID, clientSeq),
			UpdatedByDeviceID:    deviceID,
			UpdatedByWriterID:    writerID,
			UpdatedByDeviceLabel: deviceLabel,
			Deleted:              true,
			DeletedReason:        reason,
		}
		draftsStore[storeKey] = tomb
	}); err != nil {
		draftsMu.Unlock()
		slog.Warn("[Drafts] failed to persist deleted draft; rolled back", "err", err)
		writeDraftJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": "draft_persist_failed"})
		return
	}
	appendDraftHistoryLocked(historySnap, reason, deviceLabel)
	orphanIDs := collectUnreferencedAttachmentIDsLocked(prevAttIDs)
	snap := cloneDraft(tomb)
	gRev := draftsGlobalRev
	draftsMu.Unlock()

	if len(orphanIDs) > 0 {
		MarkAttachmentsOrphaned(orphanIDs, time.Now())
	}
	slog.Info("[Drafts] deleted", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "reason", reason)
	emitDraftChange(p, snap)
	writeDraftJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"globalRev": gRev,
		"draft":     snap,
	})
}

func draftRichTextEqual(a, b *DraftRichText) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Format == b.Format && a.BaseTextHash == b.BaseTextHash && a.PayloadJSON == b.PayloadJSON
}

func draftAttachmentsEqual(a, b []DraftAttachment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].AttachmentID != b[i].AttachmentID || a[i].SHA256 != b[i].SHA256 || a[i].Filename != b[i].Filename || a[i].NodeID != b[i].NodeID {
			return false
		}
	}
	return true
}

// isSafeInlineAttachment allows inline rendering only for safe raster images, audio, video, and PDF,
// forcing Content-Disposition: attachment + sandbox CSP for active documents (.html, .svg, .xml, .js, etc.).
func isSafeInlineAttachment(ext, mimeType string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".html", ".htm", ".svg", ".svgz", ".xml", ".xhtml", ".mhtml", ".js", ".mjs", ".cjs":
		return false
	}
	baseMime := strings.ToLower(strings.TrimSpace(mimeType))
	if idx := strings.IndexByte(baseMime, ';'); idx >= 0 {
		baseMime = strings.TrimSpace(baseMime[:idx])
	}
	switch baseMime {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/avif", "application/pdf":
		return true
	case "text/html", "image/svg+xml", "application/xhtml+xml", "text/xml", "application/xml",
		"application/javascript", "text/javascript", "application/x-javascript":
		return false
	}
	if strings.HasPrefix(baseMime, "audio/") || strings.HasPrefix(baseMime, "video/") {
		return true
	}
	return false
}

// HandleAttachmentRead serves GET /api/v1/attachments/{id} (with optional ?preview=thumb|1).
// Lets any client render draft image thumbnails or fetch full uploaded bytes without exposing host paths.
func (p *Proxy) HandleAttachmentRead(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/attachments/")))
	if !attachmentIDPattern.MatchString(id) {
		http.Error(w, "invalid attachment id", http.StatusBadRequest)
		return
	}
	inbox, err := AttachmentInboxDir()
	if err != nil {
		http.Error(w, "inbox unavailable", http.StatusInternalServerError)
		return
	}
	att, ok := findAttachment(inbox, id)
	if !ok {
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}
	f, err := openRegularNoFollow(att.Path)
	if err != nil {
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}

	q := r.URL.Query()
	ext := strings.ToLower(filepath.Ext(att.Path))
	previewMode := parseImagePreviewMode(q.Get("preview"))
	if previewMode == imagePreviewNone && q.Get("thumb") == "1" {
		previewMode = imagePreviewThumb
	}
	forceDownload := q.Get("download") == "1"

	if previewMode != imagePreviewNone && isTranscodablePreviewExt(ext) {
		previewETag := buildFileRawETag(att.Path, fi, previewMode)
		if ifNoneMatchMatches(r.Header.Get("If-None-Match"), previewETag) {
			w.Header().Set("ETag", previewETag)
			w.Header().Set("Cache-Control", "private, max-age=3600")
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if previewBytes, ok := getOrBuildImagePreview(att.Path, ext, fi, f, previewMode); ok {
			previewName := att.Name + ".jpg"
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q; filename*=UTF-8''%s", previewName, url.PathEscape(previewName)))
			w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'none'; script-src 'none'; sandbox")
			w.Header().Set("ETag", previewETag)
			w.Header().Set("Cache-Control", "private, max-age=3600")
			w.Header().Set("X-Attachment-Id", id)
			http.ServeContent(w, r, previewName, fi.ModTime(), bytes.NewReader(previewBytes))
			return
		}
		_, _ = f.Seek(0, io.SeekStart)
	}

	w.Header().Set("X-File-Size", strconv.FormatInt(fi.Size(), 10))
	// Enforce configured single-file download limits and absolute 64 MiB relay ceiling (SEC-04 / T5-001).
	if enforceRawFileTransferLimits(w, r, fi.Size(), forceDownload, false) {
		return
	}

	contentType := strings.TrimSpace(att.Mime)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	isInlinePDF := !forceDownload && (ext == ".pdf" || strings.HasPrefix(strings.ToLower(contentType), "application/pdf"))

	etag := fmt.Sprintf(`"att-%s-%d"`, id, fi.Size())
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		if isInlinePDF {
			applyInlinePDFPreviewHeaders(w)
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", contentType)

	disposition := "attachment"
	csp := "default-src 'none'; sandbox"
	if isInlinePDF {
		disposition = "inline"
		csp = inlinePDFPreviewCSP
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	} else if !forceDownload && isSafeInlineAttachment(ext, contentType) {
		disposition = "inline"
		csp = "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'none'; script-src 'none'; sandbox"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q; filename*=UTF-8''%s", disposition, att.Name, url.PathEscape(att.Name)))
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Attachment-Id", id)
	http.ServeContent(w, r, att.Name, fi.ModTime(), f)
}

func isHexByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isUUID36(b []byte) bool {
	if len(b) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if b[i] != '-' {
				return false
			}
		} else if !isHexByte(b[i]) {
			return false
		}
	}
	return true
}

const maxBinaryCascadeIDScanBytes = 65536

// extractJSONStringField reads a simple JSON string field value (e.g. "cascadeId", "streamId", "type")
// from the leading bytes of a JSON / connect-websocket payload without allocating a full map.
func extractJSONStringField(body []byte, key string) string {
	limit := len(body)
	if limit > maxBinaryCascadeIDScanBytes {
		limit = maxBinaryCascadeIDScanBytes
	}
	if limit == 0 || key == "" {
		return ""
	}
	needle := []byte(`"` + key + `"`)
	scan := body[:limit]
	offset := 0
	for offset < len(scan) {
		idx := bytes.Index(scan[offset:], needle)
		if idx < 0 {
			return ""
		}
		pos := offset + idx + len(needle)
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != ':' {
			offset = offset + idx + len(needle)
			continue
		}
		pos++
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != '"' {
			offset = pos
			continue
		}
		pos++
		end := pos
		maxEnd := pos + 128
		if maxEnd > len(scan) {
			maxEnd = len(scan)
		}
		for end < maxEnd && scan[end] != '"' && scan[end] != '\\' {
			end++
		}
		if end < len(scan) && scan[end] == '"' && end > pos {
			return string(scan[pos:end])
		}
		offset = pos
	}
	return ""
}

// extractCascadeIDFromBinaryBody locates the cascadeId inside the leading 64 KB of a
// SendUserCascadeMessage request (JSON /connect-websocket envelope or binary protobuf).
// For JSON /connect-websocket envelopes, it strictly reads "cascadeId"/"cascade_id" so
// the outer RPC "streamId" UUID is never mistaken for the conversation cascadeId.
func extractCascadeIDFromBinaryBody(body []byte) string {
	limit := len(body)
	if limit > maxBinaryCascadeIDScanBytes {
		limit = maxBinaryCascadeIDScanBytes
	}
	if limit < 12 {
		return ""
	}
	scan := body[:limit]
	if cid := extractJSONStringField(scan, "cascadeId"); cid != "" {
		return cid
	}
	if cid := extractJSONStringField(scan, "cascade_id"); cid != "" {
		return cid
	}
	if decoded := decodeBase64DataEnvelope(bytes.TrimSpace(scan)); len(decoded) > 0 {
		if len(decoded) > 5 && decoded[0] <= 1 && decoded[5] == '{' {
			if cid := extractCascadeIDFromBinaryBody(decoded[5:]); cid != "" {
				return cid
			}
		}
		if cid := extractCascadeIDFromBinaryBody(decoded); cid != "" {
			return cid
		}
	}
	// If this is a JSON connect-websocket envelope (carries "streamId") and "cascadeId"
	// has not appeared yet in the scanned bytes, NEVER fall back to raw UUID scanning
	// because the first UUID in the envelope is the ephemeral streamId!
	if extractJSONStringField(scan, "streamId") != "" {
		return ""
	}
	if limit < 36 {
		return ""
	}
	for i := 0; i+36 <= limit; i++ {
		if scan[i+8] == '-' && scan[i+13] == '-' && scan[i+18] == '-' && scan[i+23] == '-' && isUUID36(scan[i:i+36]) {
			return string(scan[i : i+36])
		}
	}
	return ""
}
