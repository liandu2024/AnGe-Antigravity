package codex

import (
	"encoding/json"
	"strings"

	"antigravity-mobile/internal/proxy"
)

const (
	EngineName   = "chatgpt"
	ThreadPrefix = "cx_"

	TakeoverAttached        = "attached"
	TakeoverUnattachedStdio = "unattached_stdio"
	TakeoverAppClosed       = "app_closed"

	ReasonChatGPTAppNotFound = "CHATGPT_APP_NOT_FOUND"
	ReasonDaemonUnsupported  = "DAEMON_UNSUPPORTED"
	ReasonAuthLoggedOut      = "AUTH_LOGGED_OUT"
	ReasonDaemonOffline      = "DAEMON_OFFLINE"

	MaxRemoteSandboxMode = "workspace-write"
)

// FormatCascadeID encodes a Codex thread ID with the URL-safe "cx_" prefix for cross-engine deep links and push alerts.
func FormatCascadeID(threadID string) string {
	raw := RawThreadID(threadID)
	if raw == "" {
		return ""
	}
	return ThreadPrefix + raw
}

// RawThreadID strips an optional "cx_" prefix from a thread identifier.
func RawThreadID(id string) string {
	s := strings.TrimSpace(id)
	return strings.TrimPrefix(s, ThreadPrefix)
}

// IsCodexCascadeID reports whether id carries the Codex "cx_" namespace prefix.
func IsCodexCascadeID(id string) bool {
	s := strings.TrimSpace(id)
	return strings.HasPrefix(s, ThreadPrefix) && len(s) > len(ThreadPrefix)
}

// InitializeParams matches codex app-server v2 initialize wire schema.
type InitializeParams struct {
	ClientInfo   ClientInfo   `json:"clientInfo"`
	Capabilities Capabilities `json:"capabilities"`
}

type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Capabilities struct {
	ExperimentalAPI bool `json:"experimentalApi"`
}

// ModelInfo describes one model returned by `model/list`.
type ModelInfo struct {
	ID                        string          `json:"id"`
	Model                     string          `json:"model,omitempty"`
	DisplayName               string          `json:"displayName,omitempty"`
	Description               string          `json:"description,omitempty"`
	SupportedReasoningEfforts json.RawMessage `json:"supportedReasoningEfforts,omitempty"`
	DefaultReasoningEffort    string          `json:"defaultReasoningEffort,omitempty"`
	IsDefault                 bool            `json:"isDefault,omitempty"`
}

// AccountInfo represents the authenticated account inside `account/read`.
type AccountInfo struct {
	Type     string `json:"type,omitempty"`
	Email    string `json:"email,omitempty"`
	PlanType string `json:"planType,omitempty"`
}

// AccountReadResult matches `account/read` response result.
type AccountReadResult struct {
	Account            *AccountInfo `json:"account"`
	RequiresOpenaiAuth bool         `json:"requiresOpenaiAuth,omitempty"`
}

// RateLimitsSnapshot wraps `account/rateLimits/read` response result.
type RateLimitsSnapshot struct {
	RateLimits          json.RawMessage `json:"rateLimits,omitempty"`
	RateLimitsByLimitID json.RawMessage `json:"rateLimitsByLimitId,omitempty"`
	UpdatedAtMs         int64           `json:"updatedAtMs,omitempty"`
}

// ThreadDetail matches `thread/read` & `thread/list` thread payload with gateway real-time overlays.
type ThreadDetail struct {
	ID                  string             `json:"id"`
	CascadeID           string             `json:"cascadeId,omitempty"`
	NodeID              string             `json:"nodeId,omitempty"`
	NodeName            string             `json:"nodeName,omitempty"`
	Seq                 uint64             `json:"seq,omitempty"`
	Name                string             `json:"name,omitempty"`
	Preview             string             `json:"preview,omitempty"`
	Path                string             `json:"path,omitempty"`
	Cwd                 string             `json:"cwd,omitempty"`
	ProjectID           string             `json:"projectId,omitempty"`
	ProjectPath         string             `json:"projectPath,omitempty"`
	ProjectName         string             `json:"projectName,omitempty"`
	Projectless         bool               `json:"projectless,omitempty"`
	GitInfo             json.RawMessage    `json:"gitInfo,omitempty"`
	Model               string             `json:"model,omitempty"`
	ModelProvider       string             `json:"modelProvider,omitempty"`
	ReasoningEffort     string             `json:"reasoningEffort,omitempty"`
	ParentThreadID      string             `json:"parentThreadId,omitempty"`
	AttachedToThreadID  string             `json:"attachedToThreadId,omitempty"`
	Source              json.RawMessage    `json:"source,omitempty"`
	AgentNickname       string             `json:"agentNickname,omitempty"`
	AgentRole           string             `json:"agentRole,omitempty"`
	Ephemeral           bool               `json:"ephemeral,omitempty"`
	Status              json.RawMessage    `json:"status,omitempty"`
	CreatedAt           any                `json:"createdAt,omitempty"`
	UpdatedAt           any                `json:"updatedAt,omitempty"`
	Turns               []TurnSnapshot     `json:"turns,omitempty"`
	TokenUsage          json.RawMessage    `json:"tokenUsage,omitempty"`
	IsLoaded            bool               `json:"isLoaded"`
	IsRunning           bool               `json:"isRunning"`
	HasPendingApproval  bool               `json:"hasPendingApproval"`
	ActiveTurnID        string             `json:"activeTurnId,omitempty"`
	PendingApprovals    []*PendingApproval `json:"pendingApprovals,omitempty"`
	HistoryTruncated    bool               `json:"historyTruncated,omitempty"`
	NextHistoryCursor   string             `json:"nextHistoryCursor,omitempty"`
	NextApprovalsCursor string             `json:"nextApprovalsCursor,omitempty"`
}

// IsSubagentSource reports whether a Codex thread `source` JSON value identifies a delegated subagent session.
func IsSubagentSource(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return false
	}
	var strVal string
	if json.Unmarshal(raw, &strVal) == nil {
		low := strings.ToLower(strings.TrimSpace(strVal))
		return low == "subagent" || low == "sub_agent" || strings.HasPrefix(low, "subagent:") || strings.HasPrefix(low, "sub_agent:")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		for k, v := range obj {
			low := strings.ToLower(strings.TrimSpace(k))
			if low == "subagent" || low == "sub_agent" || low == "threadspawn" || low == "thread_spawn" {
				if val := strings.TrimSpace(string(v)); val != "" && val != "null" && val != "false" {
					return true
				}
			}
		}
	}
	return false
}

// IsSubagentThread reports whether a ThreadDetail represents a spawned/delegated subagent thread rather than a user-facing root thread.
func IsSubagentThread(td *ThreadDetail) bool {
	if td == nil {
		return false
	}
	if strings.TrimSpace(td.ParentThreadID) != "" || strings.TrimSpace(td.AttachedToThreadID) != "" {
		return true
	}
	if strings.TrimSpace(td.AgentNickname) != "" || strings.TrimSpace(td.AgentRole) != "" {
		return true
	}
	return IsSubagentSource(td.Source)
}

// TurnInputItem matches `turn/start` & `turn/steer` input elements.
type TurnInputItem struct {
	Type string `json:"type"` // "text" | "localImage" | "skill" | "mention"
	Text string `json:"text,omitempty"`
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
}

// CatalogSkill represents an enabled skill surfaced in the composer `/` and `@` palettes.
type CatalogSkill struct {
	Name          string `json:"name"`
	DisplayName   string `json:"displayName,omitempty"`
	Description   string `json:"description,omitempty"`
	Path          string `json:"path"`
	Scope         string `json:"scope,omitempty"`
	PluginID      string `json:"pluginId,omitempty"`
	DefaultPrompt string `json:"defaultPrompt,omitempty"`
}

// CatalogPlugin represents an installed plugin surfaced in the composer `@` palette.
type CatalogPlugin struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	Marketplace string `json:"marketplace,omitempty"`
	Enabled     bool   `json:"enabled"`
	Installed   bool   `json:"installed"`
}

// CatalogMCPServer represents an MCP server status summary surfaced in the composer `/` palette.
type CatalogMCPServer struct {
	Name       string `json:"name"`
	Status     string `json:"status,omitempty"`
	AuthStatus string `json:"authStatus,omitempty"`
	Transport  string `json:"transport,omitempty"`
	ToolCount  int    `json:"toolCount,omitempty"`
	PluginID   string `json:"pluginId,omitempty"`
	Enabled    bool   `json:"enabled"`
}

// CatalogCollaborationMode represents a collaboration mode preset from `collaborationMode/list`.
type CatalogCollaborationMode struct {
	Name            string `json:"name"`
	Mode            string `json:"mode,omitempty"`
	Model           string `json:"model,omitempty"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

// CodexCatalogResponse is returned by GET /gateway/codex/catalog.
type CodexCatalogResponse struct {
	Cwd                string                     `json:"cwd,omitempty"`
	Skills             []CatalogSkill             `json:"skills"`
	Plugins            []CatalogPlugin            `json:"plugins"`
	MCPServers         []CatalogMCPServer         `json:"mcpServers"`
	CollaborationModes []CatalogCollaborationMode `json:"collaborationModes"`
}

// FuzzyFileMatch represents one workspace file or directory match for `@` file mentions.
type FuzzyFileMatch struct {
	Root      string `json:"root,omitempty"`
	Path      string `json:"path"`
	RelPath   string `json:"relPath"`
	FileName  string `json:"fileName"`
	MatchType string `json:"matchType,omitempty"` // "file" | "directory"
	Score     int    `json:"score,omitempty"`
}

// FuzzyFileSearchAPIResponse is returned by GET /gateway/codex/files/search.
type FuzzyFileSearchAPIResponse struct {
	Cwd   string           `json:"cwd,omitempty"`
	Query string           `json:"query,omitempty"`
	Files []FuzzyFileMatch `json:"files"`
}

// HistoryChunk holds a base64-encoded segment of an oversized turn's complete JSON.
type HistoryChunk struct {
	Index int    `json:"index"`
	Total int    `json:"total"`
	Data  []byte `json:"data"`
}

// TurnSnapshot represents a historical or actively streaming Codex turn.
type TurnSnapshot struct {
	ThreadID            string             `json:"threadId,omitempty"`
	ClientUserMessageID string             `json:"clientUserMessageId,omitempty"`
	SubmissionID        string             `json:"submissionId,omitempty"`
	ID                  string             `json:"id"`
	ClientSubmissionID  string             `json:"clientSubmissionId,omitempty"`
	Status              string             `json:"status,omitempty"`
	Items               []TurnItemSnapshot `json:"items,omitempty"`
	PendingSteers       []TurnItemSnapshot `json:"pendingSteers,omitempty"`
	Diff                string             `json:"diff,omitempty"`
	Plan                json.RawMessage    `json:"plan,omitempty"`
	Error               json.RawMessage    `json:"error,omitempty"`
	TokenUsage          json.RawMessage    `json:"tokenUsage,omitempty"`
	StartedAtMs         int64              `json:"startedAtMs,omitempty"`
	CompletedAtMs       int64              `json:"completedAtMs,omitempty"`
	Truncated           bool               `json:"truncated,omitempty"`
	HasMoreItems        bool               `json:"hasMoreItems,omitempty"`
	NextItemsCursor     string             `json:"nextItemsCursor,omitempty"`
	TotalItems          int                `json:"totalItems,omitempty"`
	OmittedItems        int                `json:"omittedItems,omitempty"`
	HistoryChunk        *HistoryChunk      `json:"historyChunk,omitempty"`
}

// CommandActionSnapshot represents a parsed structured command action from codex app-server (`commandActions` / `parsed_cmd`).
type CommandActionSnapshot struct {
	Type    string `json:"type"`
	Command string `json:"command,omitempty"`
	Name    string `json:"name,omitempty"`
	Path    string `json:"path,omitempty"`
	Query   string `json:"query,omitempty"`
}

// UserMentionSnapshot represents a structured @mention (plugin/file/directory) or /skill
// reference attached to a Codex userMessage item.
type UserMentionSnapshot struct {
	Type string `json:"type"` // "mention" | "skill"
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
}

func appendUniqueUserMention(dst []UserMentionSnapshot, typ, name, path string) []UserMentionSnapshot {
	t := strings.ToLower(strings.TrimSpace(typ))
	if t != "mention" && t != "skill" {
		return dst
	}
	cleanName := strings.TrimSpace(name)
	cleanPath := strings.TrimSpace(path)
	if cleanName == "" && cleanPath == "" {
		return dst
	}
	for _, existing := range dst {
		if existing.Type == t && existing.Path == cleanPath && (cleanPath != "" || existing.Name == cleanName) {
			return dst
		}
	}
	return append(dst, UserMentionSnapshot{
		Type: t,
		Name: cleanName,
		Path: cleanPath,
	})
}

// AsyncQuestionSnapshot represents one structured question prompt attached to an async
// `request_user_input_async` agentMessage item (`delivery: "async"`).
type AsyncQuestionSnapshot struct {
	ID          string   `json:"id,omitempty"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Options     []string `json:"options,omitempty"`
}

func normalizeAsyncQuestions(raw json.RawMessage) []AsyncQuestionSnapshot {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var wire []struct {
		ID          string            `json:"id"`
		Title       string            `json:"title"`
		Question    string            `json:"question"`
		Header      string            `json:"header"`
		Description string            `json:"description"`
		Details     *struct {
			Description string `json:"description"`
		} `json:"details"`
		Options []json.RawMessage `json:"options"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil || len(wire) == 0 {
		return nil
	}
	out := make([]AsyncQuestionSnapshot, 0, len(wire))
	for _, q := range wire {
		title := strings.TrimSpace(firstNonEmptyStr(q.Title, q.Question, q.Header))
		desc := strings.TrimSpace(q.Description)
		if desc == "" && q.Details != nil {
			desc = strings.TrimSpace(q.Details.Description)
		}
		var opts []string
		for _, rawOpt := range q.Options {
			var s string
			if json.Unmarshal(rawOpt, &s) == nil {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					opts = append(opts, trimmed)
				}
				continue
			}
			var obj struct {
				Label string `json:"label"`
				Text  string `json:"text"`
				Value string `json:"value"`
			}
			if json.Unmarshal(rawOpt, &obj) == nil {
				if v := strings.TrimSpace(firstNonEmptyStr(obj.Label, obj.Text, obj.Value)); v != "" {
					opts = append(opts, v)
				}
			}
		}
		if title == "" && len(opts) == 0 {
			continue
		}
		out = append(out, AsyncQuestionSnapshot{
			ID:          strings.TrimSpace(q.ID),
			Title:       title,
			Description: desc,
			Options:     opts,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// TurnItemSnapshot represents one item inside a Turn (userMessage, agentMessage, reasoning, commandExecution, fileChange, etc.).
type TurnItemSnapshot struct {
	submissionConflict  bool
	ID                  string                  `json:"id"`
	Type                string                  `json:"type"`
	ClientSubmissionID  string                  `json:"clientSubmissionId,omitempty"`
	Phase               string                  `json:"phase,omitempty"`
	Delivery            string                  `json:"delivery,omitempty"`
	Questions           []AsyncQuestionSnapshot `json:"questions,omitempty"`
	Text                string                  `json:"text,omitempty"`
	TextBytes           int64                   `json:"textBytes,omitempty"`
	Images              []string                `json:"images,omitempty"`
	Mentions            []UserMentionSnapshot   `json:"mentions,omitempty"`
	Summary             []string                `json:"summary,omitempty"`
	SummaryBytes        []int64                 `json:"summaryBytes,omitempty"`
	Content             []string                `json:"content,omitempty"`
	ContentBytes        []int64                 `json:"contentBytes,omitempty"`
	HasEncryptedContent bool                    `json:"hasEncryptedContent,omitempty"`
	Command             string                  `json:"command,omitempty"`
	CommandActions      []CommandActionSnapshot `json:"commandActions,omitempty"`
	Cwd                 string                  `json:"cwd,omitempty"`
	Status              string                  `json:"status,omitempty"`
	CreatedAtMs         int64                   `json:"createdAtMs,omitempty"`
	ExitCode            *int                    `json:"exitCode,omitempty"`
	DurationMs          *int64                  `json:"durationMs,omitempty"`
	AggregatedOutput    string                  `json:"aggregatedOutput,omitempty"`
	OutputBytes         int64                   `json:"outputBytes,omitempty"`
	Truncated           bool                    `json:"truncated,omitempty"`
	Changes             json.RawMessage         `json:"changes,omitempty"`
	Raw                 json.RawMessage         `json:"raw,omitempty"`
}

func isKnownStructuredTurnItemType(typ string) bool {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "usermessage", "user_message",
		"agentmessage", "agent_message",
		"plan", "reasoning",
		"commandexecution", "command_execution",
		"filechange", "file_change":
		return true
	default:
		return false
	}
}

type rawCommandActionWire struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Cmd     string `json:"cmd"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Query   string `json:"query"`
}

func normalizeCommandActions(primary, fallback []rawCommandActionWire) []CommandActionSnapshot {
	src := primary
	if len(src) == 0 {
		src = fallback
	}
	if len(src) == 0 {
		return nil
	}
	out := make([]CommandActionSnapshot, 0, len(src))
	for _, item := range src {
		act := CommandActionSnapshot{
			Type:    strings.TrimSpace(item.Type),
			Command: strings.TrimSpace(firstNonEmptyStr(item.Command, item.Cmd)),
			Name:    strings.TrimSpace(item.Name),
			Path:    strings.TrimSpace(item.Path),
			Query:   strings.TrimSpace(item.Query),
		}
		if act.Type == "" && act.Command == "" && act.Name == "" && act.Path == "" && act.Query == "" {
			continue
		}
		out = append(out, act)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func extractPlanFallbackText(explanation string, stepsRaw, planRaw json.RawMessage) string {
	var lines []string
	if exp := strings.TrimSpace(explanation); exp != "" {
		lines = append(lines, exp)
	}
	rawList := stepsRaw
	if len(rawList) == 0 || string(rawList) == "null" {
		rawList = planRaw
	}
	if len(rawList) > 0 && string(rawList) != "null" {
		var stepObjs []struct {
			Step        string `json:"step"`
			Text        string `json:"text"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Status      string `json:"status"`
		}
		if json.Unmarshal(rawList, &stepObjs) == nil && len(stepObjs) > 0 {
			for _, st := range stepObjs {
				lbl := strings.TrimSpace(firstNonEmptyStr(st.Step, st.Text, st.Title, st.Description))
				if lbl == "" {
					continue
				}
				if status := strings.TrimSpace(st.Status); status != "" {
					lines = append(lines, "["+status+"] "+lbl)
				} else {
					lines = append(lines, lbl)
				}
			}
		} else {
			var strSteps []string
			if json.Unmarshal(rawList, &strSteps) == nil {
				for _, s := range strSteps {
					if trimmed := strings.TrimSpace(s); trimmed != "" {
						lines = append(lines, trimmed)
					}
				}
			}
		}
	}
	return strings.Join(lines, "\n")
}

// UnmarshalJSON accepts `summary` as `[]string` or `[{type, text}]`, `content` as `[]string` or `[]TurnInputItem`,
// `commandActions` / `parsed_cmd`, `durationMs` / `{secs, nanos}`, `phase`, `encrypted_content`, and structured `plan`.
func (t *TurnItemSnapshot) UnmarshalJSON(data []byte) error {
	const maxUnknownItemRawBytes = 64 * 1024
	type alias struct {
		ID                    string                 `json:"id"`
		Type                  string                 `json:"type"`
		ClientSubmissionID    string                 `json:"clientSubmissionId,omitempty"`
		ClientUserMessageID   string                 `json:"clientUserMessageId,omitempty"`
		SubmissionID          string                 `json:"submissionId,omitempty"`
		ClientIDSnake         string                 `json:"client_id,omitempty"`
		ClientIDCamel         string                 `json:"clientId,omitempty"`
		Phase                 string                 `json:"phase,omitempty"`
		Delivery              string                 `json:"delivery,omitempty"`
		QuestionsRaw          json.RawMessage        `json:"questions,omitempty"`
		Text                  string                 `json:"text,omitempty"`
		TextBytes             int64                  `json:"textBytes,omitempty"`
		Images                []string               `json:"images,omitempty"`
		Mentions              []UserMentionSnapshot  `json:"mentions,omitempty"`
		SummaryRaw            json.RawMessage        `json:"summary,omitempty"`
		SummaryBytes          []int64                `json:"summaryBytes,omitempty"`
		ContentRaw            json.RawMessage        `json:"content,omitempty"`
		ContentBytes          []int64                `json:"contentBytes,omitempty"`
		HasEncryptedContent   bool                   `json:"hasEncryptedContent,omitempty"`
		EncryptedContentSnake string                 `json:"encrypted_content,omitempty"`
		EncryptedContentCamel string                 `json:"encryptedContent,omitempty"`
		Command               string                 `json:"command,omitempty"`
		CommandActions        []rawCommandActionWire `json:"commandActions,omitempty"`
		ParsedCmd             []rawCommandActionWire `json:"parsed_cmd,omitempty"`
		Cwd                   string                 `json:"cwd,omitempty"`
		Status                string                 `json:"status,omitempty"`
		CreatedAtMs           int64                  `json:"createdAtMs,omitempty"`
		StartedAtMs           int64                  `json:"startedAtMs,omitempty"`
		StartedAtSnake        int64                  `json:"started_at_ms,omitempty"`
		ExitCode              *int                   `json:"exitCode,omitempty"`
		DurationMs            *int64                 `json:"durationMs,omitempty"`
		DurationRaw           json.RawMessage        `json:"duration,omitempty"`
		AggregatedOutput      string                 `json:"aggregatedOutput,omitempty"`
		OutputBytes           int64                  `json:"outputBytes,omitempty"`
		Truncated             bool                   `json:"truncated,omitempty"`
		Changes               json.RawMessage        `json:"changes,omitempty"`
		Path                  string                 `json:"path,omitempty"`
		File                  string                 `json:"file,omitempty"`
		Diff                  string                 `json:"diff,omitempty"`
		Explanation           string                 `json:"explanation,omitempty"`
		Steps                 json.RawMessage        `json:"steps,omitempty"`
		Plan                  json.RawMessage        `json:"plan,omitempty"`
		Raw                   json.RawMessage        `json:"raw,omitempty"`
	}
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	t.ID = a.ID
	t.Type = a.Type
	t.ClientSubmissionID = firstNonEmptyStr(a.ClientSubmissionID, a.ClientUserMessageID, a.SubmissionID, a.ClientIDSnake, a.ClientIDCamel)
	t.submissionConflict = !consistentSubmissionIDs(t.ClientSubmissionID, a.ClientSubmissionID, a.ClientUserMessageID, a.SubmissionID, a.ClientIDSnake, a.ClientIDCamel)
	t.Phase = strings.TrimSpace(a.Phase)
	t.Delivery = strings.TrimSpace(a.Delivery)
	t.Questions = normalizeAsyncQuestions(a.QuestionsRaw)
	t.Text = a.Text
	t.TextBytes = a.TextBytes
	t.Images = a.Images
	t.Mentions = nil
	for _, m := range a.Mentions {
		t.Mentions = appendUniqueUserMention(t.Mentions, m.Type, m.Name, m.Path)
	}
	t.Summary = nil
	if len(a.SummaryRaw) > 0 && string(a.SummaryRaw) != "null" {
		var strSummary []string
		if err := json.Unmarshal(a.SummaryRaw, &strSummary); err == nil {
			t.Summary = strSummary
		} else {
			var objSummary []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal(a.SummaryRaw, &objSummary); err == nil {
				out := make([]string, 0, len(objSummary))
				for _, part := range objSummary {
					out = append(out, part.Text)
				}
				t.Summary = out
			}
		}
	}
	t.SummaryBytes = a.SummaryBytes
	t.ContentBytes = a.ContentBytes
	t.HasEncryptedContent = a.HasEncryptedContent ||
		strings.TrimSpace(a.EncryptedContentSnake) != "" ||
		strings.TrimSpace(a.EncryptedContentCamel) != ""
	t.Command = a.Command
	t.CommandActions = normalizeCommandActions(a.CommandActions, a.ParsedCmd)
	t.Cwd = a.Cwd
	t.Status = a.Status
	t.CreatedAtMs = a.CreatedAtMs
	if t.CreatedAtMs <= 0 {
		if a.StartedAtMs > 0 {
			t.CreatedAtMs = a.StartedAtMs
		} else if a.StartedAtSnake > 0 {
			t.CreatedAtMs = a.StartedAtSnake
		} else if ts := uuidV7TimestampMs(t.ID); ts > 0 {
			t.CreatedAtMs = ts
		}
	}
	t.ExitCode = a.ExitCode
	t.DurationMs = nil
	if a.DurationMs != nil {
		ms := *a.DurationMs
		t.DurationMs = &ms
	} else if len(a.DurationRaw) > 0 && string(a.DurationRaw) != "null" {
		var directMs int64
		if err := json.Unmarshal(a.DurationRaw, &directMs); err == nil {
			t.DurationMs = &directMs
		} else {
			var durObj struct {
				Secs  int64 `json:"secs"`
				Nanos int64 `json:"nanos"`
			}
			if err := json.Unmarshal(a.DurationRaw, &durObj); err == nil && (durObj.Secs != 0 || durObj.Nanos != 0) {
				ms := durObj.Secs*1000 + durObj.Nanos/1_000_000
				t.DurationMs = &ms
			}
		}
	}
	t.AggregatedOutput = a.AggregatedOutput
	t.OutputBytes = a.OutputBytes
	t.Truncated = a.Truncated
	t.Changes = a.Changes
	if (strings.EqualFold(a.Type, "fileChange") || strings.EqualFold(a.Type, "file_change")) &&
		len(t.Changes) == 0 &&
		(strings.TrimSpace(a.Path) != "" || strings.TrimSpace(a.File) != "" || strings.TrimSpace(a.Diff) != "") {
		entry := map[string]string{}
		if p := firstNonEmptyStr(a.Path, a.File); p != "" {
			entry["path"] = p
		}
		if strings.TrimSpace(a.Diff) != "" {
			entry["diff"] = a.Diff
		}
		if b, mErr := json.Marshal([]map[string]string{entry}); mErr == nil {
			t.Changes = b
		}
	}

	isPlan := strings.EqualFold(strings.TrimSpace(a.Type), "plan")
	hasStructuredPlan := isPlan && (strings.TrimSpace(a.Explanation) != "" ||
		(len(a.Steps) > 0 && string(a.Steps) != "null") ||
		(len(a.Plan) > 0 && string(a.Plan) != "null"))
	if hasStructuredPlan && strings.TrimSpace(t.Text) == "" {
		t.Text = extractPlanFallbackText(a.Explanation, a.Steps, a.Plan)
	}

	if isPlan && (hasStructuredPlan || len(a.Raw) > 0) {
		if len(a.Raw) > 0 && len(a.Raw) <= maxUnknownItemRawBytes {
			t.Raw = append(json.RawMessage(nil), a.Raw...)
		} else if len(data) <= maxUnknownItemRawBytes {
			t.Raw = append(json.RawMessage(nil), data...)
		} else {
			t.Raw = nil
		}
	} else if isKnownStructuredTurnItemType(a.Type) {
		t.Raw = nil
	} else if len(a.Raw) > 0 {
		if len(a.Raw) <= maxUnknownItemRawBytes {
			t.Raw = append(json.RawMessage(nil), a.Raw...)
		} else {
			t.Raw = compactOversizedItemRaw(a.Type, a.Raw, maxUnknownItemRawBytes)
		}
	} else if len(data) <= maxUnknownItemRawBytes {
		t.Raw = append(json.RawMessage(nil), data...)
	} else {
		t.Raw = compactOversizedItemRaw(a.Type, data, maxUnknownItemRawBytes)
	}
	if len(a.ContentRaw) > 0 && string(a.ContentRaw) != "null" {
		var strSlice []string
		if err := json.Unmarshal(a.ContentRaw, &strSlice); err == nil {
			t.Content = strSlice
		} else {
			var inputItems []struct {
				Type string `json:"type"`
				Text string `json:"text"`
				Name string `json:"name"`
				Path string `json:"path"`
			}
			if err := json.Unmarshal(a.ContentRaw, &inputItems); err == nil {
				var textParts []string
				for _, it := range inputItems {
					switch strings.ToLower(strings.TrimSpace(it.Type)) {
					case "localimage", "local_image", "image":
						if p := strings.TrimSpace(it.Path); p != "" {
							t.Images = append(t.Images, p)
						}
					case "mention", "skill":
						t.Mentions = appendUniqueUserMention(t.Mentions, it.Type, it.Name, it.Path)
					default:
						if it.Text != "" {
							textParts = append(textParts, it.Text)
						}
					}
				}
				if t.Text == "" && len(textParts) > 0 {
					t.Text = strings.Join(textParts, "\n")
				}
			}
		}
	}
	return nil
}

// ApprovalCASState tracks Pending -> Submitting -> Resolved transitions for server approval requests.
type ApprovalCASState int

const (
	ApprovalPending ApprovalCASState = iota
	ApprovalSubmitting
	ApprovalResolved
)

// PendingApproval represents an unresolved server-initiated JSON-RPC approval or user-input request.
type PendingApproval struct {
	ApprovalKey       string                        `json:"approvalKey"`
	ApprovalRev       uint64                        `json:"approvalRev,omitempty"`
	ConnEpoch         uint64                        `json:"connEpoch,omitempty"`
	RequestID         string                        `json:"requestId,omitempty"`
	ContentHash       string                        `json:"contentHash,omitempty"`
	PreviewIncomplete bool                          `json:"previewIncomplete,omitempty"`
	PreviewToken      string                        `json:"previewToken,omitempty"`
	RPCID             json.RawMessage               `json:"rpcId"`
	Method            string                        `json:"method"`
	Kind              string                        `json:"kind"` // "command" | "file_change" | "user_input"
	Status            string                        `json:"status,omitempty"`
	NodeID            string                        `json:"nodeId,omitempty"`
	NodeName          string                        `json:"nodeName,omitempty"`
	ThreadID          string                        `json:"threadId"`
	CascadeID         string                        `json:"cascadeId"`
	TurnID            string                        `json:"turnId,omitempty"`
	ItemID            string                        `json:"itemId,omitempty"`
	Command           string                        `json:"command,omitempty"`
	Cwd               string                        `json:"cwd,omitempty"`
	GrantRoot         string                        `json:"grantRoot,omitempty"`
	Reason            string                        `json:"reason,omitempty"`
	Questions         json.RawMessage               `json:"questions,omitempty"`
	IsBlocking        bool                          `json:"isBlocking,omitempty"`
	StartedAtMs       int64                         `json:"startedAtMs,omitempty"`
	Preview           *proxy.ApprovalPreviewDetails `json:"preview,omitempty"`
}

// StatusSnapshot is returned by GET /gateway/codex/status and embedded in /gateway/status.
type StatusSnapshot struct {
	Enabled               bool                `json:"enabled"`
	Healthy               bool                `json:"healthy"`
	Connected             bool                `json:"connected"`
	Version               string              `json:"version,omitempty"`
	DaemonVersion         string              `json:"daemonVersion,omitempty"`
	TakeoverState         string              `json:"takeoverState"` // "attached" | "unattached_stdio" | "app_closed"
	State                 string              `json:"state"`         // "ready" | "needs_takeover" | "unavailable" | "disabled"
	ReasonCode            string              `json:"reasonCode,omitempty"`
	Summary               string              `json:"summary,omitempty"`
	PendingApprovalsCount int                 `json:"pendingApprovalsCount"`
	ActiveTurnsCount      int                 `json:"activeTurnsCount"`
	LoadedThreadsCount    int                 `json:"loadedThreadsCount"`
	DrainingForUpgrade    bool                `json:"drainingForUpgrade,omitempty"`
	Account               *AccountInfo        `json:"account,omitempty"`
	RateLimits            *RateLimitsSnapshot `json:"rateLimits,omitempty"`
	UserMaxSandbox        string              `json:"userMaxSandbox,omitempty"`
	CanCreateProject      *bool               `json:"canCreateProject,omitempty"`
	IsAdmin               *bool               `json:"isAdmin,omitempty"`
}

// WSEvent is the envelope broadcast to `/gateway/codex/ws` subscribers.
type WSEvent struct {
	Type                string             `json:"type"` // "hello" | "delta" | "turn_updated" | "approval_requested" | "approval_resolved" | "threads_changed" | "status_changed" | "resync_required"
	NodeID              string             `json:"nodeId,omitempty"`
	NodeName            string             `json:"nodeName,omitempty"`
	ConnEpoch           uint64             `json:"connEpoch,omitempty"`
	Seq                 uint64             `json:"seq,omitempty"`
	TS                  int64              `json:"ts"`
	ThreadID            string             `json:"threadId,omitempty"`
	TurnID              string             `json:"turnId,omitempty"`
	ItemID              string             `json:"itemId,omitempty"`
	DeltaKind           string             `json:"deltaKind,omitempty"` // "agentMessage" | "reasoningSummary" | "reasoningText" | "commandOutput" | "fileChangeOutput"
	Index               int                `json:"index,omitempty"`
	Delta               string             `json:"delta,omitempty"`
	StartOffset         int64              `json:"startOffset,omitempty"`
	EndOffset           int64              `json:"endOffset,omitempty"`
	HasOffsets          bool               `json:"hasOffsets,omitempty"`
	Truncated           bool               `json:"truncated,omitempty"`
	Turn                *TurnSnapshot      `json:"turn,omitempty"`
	Approval            *PendingApproval   `json:"approval,omitempty"`
	ApprovalKey         string             `json:"approvalKey,omitempty"`
	ApprovalRev         uint64             `json:"approvalRev,omitempty"`
	Status              *StatusSnapshot    `json:"status,omitempty"`
	PendingApprovals    []*PendingApproval `json:"pendingApprovals,omitempty"`
	NextApprovalsCursor string             `json:"nextApprovalsCursor,omitempty"`
}

// MarshalJSON preserves explicit empty `"pendingApprovals":[]` on `hello` and `resync_required`
// snapshots while omitting nil slices on delta frames.
func (e WSEvent) MarshalJSON() ([]byte, error) {
	type wsEventAlias WSEvent
	if (e.PendingApprovals != nil && len(e.PendingApprovals) == 0) ||
		((e.Type == "resync_required" || e.Type == "hello") && len(e.PendingApprovals) == 0) {
		return json.Marshal(struct {
			wsEventAlias
			PendingApprovals []*PendingApproval `json:"pendingApprovals"`
		}{
			wsEventAlias:     wsEventAlias(e),
			PendingApprovals: []*PendingApproval{},
		})
	}
	return json.Marshal(wsEventAlias(e))
}

// compactOversizedItemRaw preserves essential structured metadata for oversized (>64KiB)
// protocol items (e.g., imageGeneration with multi-MB base64 `result`, mcpToolCall with large
// payload, or webSearch with huge snippets) instead of dropping Raw to nil.
func compactOversizedItemRaw(typ string, data []byte, maxBytes int) json.RawMessage {
	if len(data) == 0 || maxBytes <= 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil || len(m) == 0 {
		return nil
	}
	low := strings.ToLower(strings.TrimSpace(typ))
	out := map[string]any{}
	copyKeys := func(keys ...string) {
		for _, k := range keys {
			if raw, ok := m[k]; ok && len(raw) > 0 && string(raw) != "null" && len(raw) <= 8*1024 {
				out[k] = raw
			}
		}
	}
	switch low {
	case "imagegeneration", "image_generation", "extension":
		copyKeys("type", "kind", "id", "status", "savedPath", "saved_path", "fileId", "file_id",
			"generationId", "generation_id", "transparentBackground", "failure", "inputImages",
			"startedAtMs", "completedAtMs")
		if rawPrompt, ok := m["revisedPrompt"]; ok && len(rawPrompt) > 0 {
			var s string
			if json.Unmarshal(rawPrompt, &s) == nil && s != "" {
				if len(s) > 600 {
					s = s[:600] + "…"
				}
				out["revisedPrompt"] = s
			}
		}
	case "mcptoolcall", "mcp_tool_call", "dynamictoolcall", "dynamic_tool_call":
		copyKeys("type", "id", "server", "tool", "name", "status", "error", "startedAtMs", "completedAtMs")
		if rawArgs, ok := m["arguments"]; ok && len(rawArgs) > 0 && len(rawArgs) <= 8*1024 {
			out["arguments"] = rawArgs
		}
	case "websearch", "web_search":
		copyKeys("type", "id", "query", "action", "startedAtMs", "completedAtMs")
		if rawRes, ok := m["results"]; ok && len(rawRes) > 0 {
			var list []struct {
				Title  string `json:"title"`
				URL    string `json:"url"`
				Domain string `json:"domain"`
			}
			if json.Unmarshal(rawRes, &list) == nil && len(list) > 0 {
				if len(list) > 12 {
					list = list[:12]
				}
				out["results"] = list
			}
		}
	default:
		copyKeys("type", "kind", "id", "status", "path", "name", "title", "agentPath", "agentThreadId",
			"model", "reasoningEffort", "startedAtMs", "completedAtMs")
	}
	if len(out) == 0 {
		return nil
	}
	b, err := json.Marshal(out)
	if err != nil || len(b) > maxBytes {
		return nil
	}
	return json.RawMessage(b)
}

func turnItemChronoTimeMs(it TurnItemSnapshot) (int64, bool) {
	if it.CreatedAtMs > 0 {
		return it.CreatedAtMs, true
	}
	if ts := uuidV7TimestampMs(it.ID); ts > 0 {
		return ts, true
	}
	return 0, false
}
