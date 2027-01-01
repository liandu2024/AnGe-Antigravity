package codex

import (
	"compress/flate"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"github.com/gorilla/websocket"
)

const (
	codexWSPingInterval = 20 * time.Second
	codexWSReadTimeout  = 45 * time.Second
	codexWSWriteTimeout = 5 * time.Second
)

var codexWSUpgrader = websocket.Upgrader{
	ReadBufferSize:    16 * 1024,
	WriteBufferSize:   32 * 1024,
	EnableCompression: true,
	CheckOrigin: func(r *http.Request) bool {
		// Origin & CSWSH checks are enforced upstream by AuthMiddleware (CookieWSOriginOK / ws-ticket).
		return true
	},
}

// Handler serves all HTTP REST and WebSocket endpoints under `/gateway/codex/`.
type Handler struct {
	svc    *Service
	readMu sync.Mutex
	reads  map[detailReadKey]*detailReadFlight
}

type detailReadKey struct {
	threadID  string
	conn      *rpcConn
	watermark ThreadReadWatermark
}

type detailReadFlight struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	detail  *ThreadDetail
	err     error
}

// readThreadForHTTP coalesces only overlapping reads of the same live state.
// A new notification, connection or completed request forces a fresh read.
// Callers only serialize the shared detail. One client leaving must not abort
// another tab's request, but the last client leaving cancels the RPC.
func (h *Handler) readThreadForHTTP(ctx context.Context, threadID string) (*ThreadDetail, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := h.svc.activeConn()
	if err != nil {
		return nil, err
	}
	key := detailReadKey{threadID, conn, h.svc.state.CaptureThreadReadWatermark(threadID)}
	h.readMu.Lock()
	flight := h.reads[key]
	if flight == nil {
		if h.reads == nil {
			h.reads = make(map[detailReadKey]*detailReadFlight)
		}
		readCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		flight = &detailReadFlight{done: make(chan struct{}), cancel: cancel}
		h.reads[key] = flight
		go func() {
			defer cancel()
			flight.detail, flight.err = h.svc.ReadThread(readCtx, threadID)
			h.readMu.Lock()
			if h.reads[key] == flight {
				delete(h.reads, key)
			}
			close(flight.done)
			h.readMu.Unlock()
		}()
	}
	flight.waiters++
	h.readMu.Unlock()
	select {
	case <-flight.done:
		return flight.detail, flight.err
	case <-ctx.Done():
		h.readMu.Lock()
		flight.waiters--
		if flight.waiters == 0 && h.reads[key] == flight {
			delete(h.reads, key)
			flight.cancel()
		}
		h.readMu.Unlock()
		return nil, ctx.Err()
	}
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func isGuestLANRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		return strings.HasPrefix(strings.TrimSpace(dev.DeviceID), "lan-")
	}
	return false
}

func extractClientSubmissionID(r *http.Request, bodyVal string) string {
	if v := strings.TrimSpace(bodyVal); v != "" {
		return v
	}
	if r == nil {
		return ""
	}
	if v := strings.TrimSpace(r.Header.Get("X-Client-Message-Id")); v != "" {
		return v
	}
	return strings.TrimSpace(r.Header.Get("X-Mgy-Client-Submission-Id"))
}

func writeCodexJSON(w http.ResponseWriter, status int, v any) {
	writeCodexJSONLimited(w, status, v, 0)
}

func writeHistoryJSON(w http.ResponseWriter, v any) {
	writeCodexJSONLimited(w, http.StatusOK, v, maxDeliveredThreadTotalBytes)
}

func writeCodexJSONLimited(w http.ResponseWriter, status int, v any, maxBytes int) {
	raw, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal_marshal_error"}`, http.StatusInternalServerError)
		return
	}
	if maxBytes > 0 && len(raw) > maxBytes {
		writeCodexError(w, http.StatusRequestEntityTooLarge, "history_metadata_too_large", "历史元数据超出限制")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func writeCodexError(w http.ResponseWriter, status int, code, msg string) {
	if msg == "" {
		msg = code
	}
	writeCodexJSON(w, status, map[string]any{
		"error":   code,
		"message": msg,
	})
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.svc == nil {
		writeCodexError(w, http.StatusServiceUnavailable, "codex_disabled", "ChatGPT · Codex 引擎未初始化")
		return
	}

	path := r.URL.Path
	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	}
	if pr != nil && !pr.IsAdmin() {
		if !pr.CanAccessPlatform(auth.EngineChatGPT) {
			writeCodexError(w, http.StatusForbidden, "platform_forbidden", "当前账号未开通 ChatGPT · Codex 平台权限")
			return
		}
		if isAdminOnlyCodexRoute(r.Method, path) {
			writeCodexError(w, http.StatusForbidden, "admin_required", "该功能仅限管理员访问")
			return
		}
	}

	if path == "/gateway/codex/ws" {
		h.HandleWS(w, r)
		return
	}
	if path == "/gateway/codex/status" {
		if r.Method != http.MethodGet {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		q := r.URL.Query()
		if q.Get("refresh_quota") == "1" || q.Get("refresh") == "1" {
			_, _ = h.svc.RefreshRateLimits(r.Context())
		} else {
			h.svc.EnsureRateLimitsFresh()
		}
		st := h.svc.Status(r.Context())
		if pr != nil {
			isAdm := pr.IsAdmin()
			canCreate := pr.CanCreateProject()
			st.IsAdmin = &isAdm
			st.CanCreateProject = &canCreate
			if isAdm {
				st.UserMaxSandbox = auth.CodexSandboxFullAccess
			} else {
				st.UserMaxSandbox = auth.NormalizeCodexSandbox(pr.Permissions.CodexMaxSandbox)
			}
		}
		writeCodexJSON(w, http.StatusOK, st)
		return
	}
	if path == "/gateway/codex/takeover" {
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权触发桌面重启接管")
			return
		}
		if !h.svc.IsEnabled() {
			writeCodexError(w, http.StatusServiceUnavailable, "codex_engine_disabled", "ChatGPT · Codex 平台当前未在 /admin 中启用")
			return
		}
		pf, err := h.svc.TakeoverDesktop(r.Context())
		if err != nil {
			writeCodexJSON(w, http.StatusInternalServerError, map[string]any{
				"ok":        false,
				"error":     err.Error(),
				"preflight": pf,
				"status":    h.svc.Status(r.Context()),
			})
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"preflight": pf,
			"status":    h.svc.Status(r.Context()),
		})
		return
	}

	// Read markers are needed during cold boot. All writes and settings
	// access, including requests from already open tabs, require the engine.
	if !h.svc.IsEnabled() && !(path == "/gateway/codex/task-reads" && r.Method == http.MethodGet) {
		writeCodexError(w, http.StatusServiceUnavailable, "codex_engine_disabled", "ChatGPT · Codex 平台当前未在 /admin 中启用")
		return
	}

	if path == "/gateway/codex/task-reads" {
		userID := ""
		if pr != nil {
			userID = pr.UserID
		}
		switch r.Method {
		case http.MethodGet:
			writeCodexJSON(w, http.StatusOK, h.svc.GetTaskReadsForUser(userID))
		case http.MethodPut:
			var req TaskReadsUpdateRequest
			if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
				writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
				return
			}
			snap, err := h.svc.UpdateTaskReadsForUser(userID, req)
			if err != nil {
				writeCodexError(w, http.StatusInternalServerError, "task_reads_persist_failed", err.Error())
				return
			}
			writeCodexJSON(w, http.StatusOK, snap)
		default:
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		}
		return
	}

	if path == "/gateway/codex/settings" {
		h.handleSettings(w, r)
		return
	}

	switch {
	case path == "/gateway/codex/models":
		h.handleModels(w, r)
	case path == "/gateway/codex/projects" || strings.HasPrefix(path, "/gateway/codex/projects/"):
		h.handleProjects(w, r)
	case path == "/gateway/codex/catalog":
		h.handleCatalog(w, r)
	case path == "/gateway/codex/plugins" || strings.HasPrefix(path, "/gateway/codex/plugins/"):
		h.handlePlugins(w, r)
	case path == "/gateway/codex/automations" || strings.HasPrefix(path, "/gateway/codex/automations/"):
		h.handleAutomations(w, r)
	case path == "/gateway/codex/files/search":
		h.handleFilesSearch(w, r)
	case path == "/gateway/codex/threads":
		h.handleThreadsRoot(w, r)
	case strings.HasPrefix(path, "/gateway/codex/threads/"):
		h.handleThreadSubroute(w, r)
	case strings.HasPrefix(path, "/gateway/codex/approvals/"):
		h.handleApprovalSubmit(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) handleProjects(w http.ResponseWriter, r *http.Request) {
	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	}
	path := r.URL.Path
	if path == "/gateway/codex/projects" {
		if r.Method != http.MethodGet {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		snap := h.filterProjectsSnapshot(pr, h.svc.ListNativeProjects(r.Context()))
		writeCodexJSON(w, http.StatusOK, snap)
		return
	}

	if r.Method != http.MethodPost {
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		return
	}
	if isGuestLANRequest(r) {
		writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权修改本地项目")
		return
	}

	switch path {
	case "/gateway/codex/projects/create":
		if pr != nil && !pr.IsAdmin() && !pr.CanCreateProject() {
			writeCodexError(w, http.StatusForbidden, "project_create_forbidden", "当前账号未开通新建项目权限")
			return
		}
		var req struct {
			Name      string   `json:"name"`
			Path      string   `json:"path"`
			RootPaths []string `json:"rootPaths"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		roots := req.RootPaths
		if len(roots) == 0 && strings.TrimSpace(req.Path) != "" {
			roots = []string{req.Path}
		}
		if pr != nil && !pr.IsAdmin() {
			if len(roots) != 1 {
				writeCodexError(w, http.StatusForbidden, "project_root_forbidden", "普通用户创建项目仅允许指定单个目录路径")
				return
			}
			users, _ := h.svc.getAuthStores()
			var allowedRoots []string
			if users != nil {
				allowedRoots = users.AllowedProjectRoots()
			}
			canonPath, jErr := pr.CanCreateProjectAt(allowedRoots, roots[0], false)
			if jErr != nil {
				writeCodexError(w, http.StatusForbidden, "project_root_forbidden", jErr.Error())
				return
			}
			if pr.Permissions.ProjectMode == auth.ProjectModeSelected && !pr.CanAccessPath(auth.LocalNodeID, canonPath) && !isDirEmptyOrNew(canonPath) {
				writeCodexError(w, http.StatusForbidden, "project_attach_forbidden", "指定项目模式下仅允许将允许根目录内新建的空目录创建为项目")
				return
			}
			roots = []string{canonPath}
		}
		res, err := h.svc.CreateNativeProject(r.Context(), req.Name, roots)
		if err != nil {
			writeCodexError(w, http.StatusBadRequest, "project_create_failed", err.Error())
			return
		}
		if pr != nil && !pr.IsAdmin() && pr.Permissions.ProjectMode == auth.ProjectModeSelected {
			users, _ := h.svc.getAuthStores()
			if users == nil || res == nil || res.Project == nil || res.Project.Path == "" {
				writeCodexError(w, http.StatusInternalServerError, "project_grant_failed", "项目已创建，无法确认账号授权，请刷新后重试")
				return
			}
			key := auth.CanonicalLocalProjectKey(auth.LocalNodeID, res.Project.Path)
			u, err := users.AppendUserProjectKey(pr.UserID, key)
			if err != nil || u == nil {
				writeCodexError(w, http.StatusInternalServerError, "project_grant_failed", "项目已创建，保存账号授权失败，请刷新后重试")
				return
			}
			res.Snapshot = h.filterProjectsSnapshot(auth.NewPrincipalFromUser(*u, pr.SessionID), res.Snapshot)
		}
		writeCodexJSON(w, http.StatusOK, res)
	case "/gateway/codex/projects/update":
		var req struct {
			ID        string   `json:"id"`
			Path      string   `json:"path"`
			Name      string   `json:"name"`
			RootPaths []string `json:"rootPaths"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		res, err := h.svc.UpdateNativeProject(r.Context(), req.ID, req.Path, req.Name, req.RootPaths)
		if err != nil {
			writeCodexError(w, http.StatusBadRequest, "project_update_failed", err.Error())
			return
		}
		writeCodexJSON(w, http.StatusOK, res)
	case "/gateway/codex/projects/delete":
		var req struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		res, err := h.svc.DeleteNativeProject(r.Context(), req.ID, req.Path)
		if err != nil {
			writeCodexError(w, http.StatusBadRequest, "project_delete_failed", err.Error())
			return
		}
		writeCodexJSON(w, http.StatusOK, res)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		return
	}
	models, err := h.svc.ListModels(r.Context())
	if err != nil {
		h.writeRPCFailure(w, err)
		return
	}
	writeCodexJSON(w, http.StatusOK, map[string]any{
		"models": models,
	})
}

func (h *Handler) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		return
	}
	cwd := strings.TrimSpace(r.URL.Query().Get("cwd"))
	if pr, okPr := h.resolveLivePrincipal(r); !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	} else if pr != nil && !pr.IsAdmin() && cwd != "" && !pr.CanAccessPath(auth.LocalNodeID, cwd) {
		writeCodexError(w, http.StatusForbidden, "project_forbidden", "当前账号无权访问该目录")
		return
	}
	cat, err := h.svc.GetCatalog(r.Context(), cwd)
	if err != nil {
		h.writeRPCFailure(w, err)
		return
	}
	writeCodexJSON(w, http.StatusOK, cat)
}

func (h *Handler) handleFilesSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		return
	}
	cwd := strings.TrimSpace(r.URL.Query().Get("cwd"))
	if pr, okPr := h.resolveLivePrincipal(r); !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	} else if pr != nil && !pr.IsAdmin() {
		if cwd == "" || !pr.CanAccessPath(auth.LocalNodeID, cwd) {
			writeCodexError(w, http.StatusForbidden, "project_forbidden", "当前账号无权搜索该目录文件")
			return
		}
	}
	query := r.URL.Query().Get("q")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := h.svc.SearchWorkspaceFiles(r.Context(), cwd, query, limit)
	if err != nil {
		h.writeRPCFailure(w, err)
		return
	}
	writeCodexJSON(w, http.StatusOK, res)
}

func (h *Handler) handleThreadsRoot(w http.ResponseWriter, r *http.Request) {
	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	}
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		cursor := r.URL.Query().Get("cursor")
		rawRefresh := strings.TrimSpace(r.URL.Query().Get("refresh"))
		forceRefresh := rawRefresh == "1" || strings.EqualFold(rawRefresh, "true")
		threads, nextCursor, err := h.listVisibleThreads(r.Context(), pr, limit, cursor, forceRefresh)
		if err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{
			"threads":    threads,
			"nextCursor": nextCursor,
		})

	case http.MethodPost:
		var req CreateThreadParams
		if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		if pr != nil && !pr.IsAdmin() {
			rawCwd := strings.TrimSpace(req.Cwd)
			if IsNoProjectCwd(rawCwd) {
				if !pr.CanAccessUnassigned() {
					writeCodexError(w, http.StatusForbidden, "project_forbidden", "当前账号无权发起无归属项目的 Codex 会话")
					return
				}
			} else if !pr.CanAccessPath(auth.LocalNodeID, rawCwd) {
				writeCodexError(w, http.StatusForbidden, "project_forbidden", "当前账号无权在该项目目录下新建 Codex 会话")
				return
			}
			sb, ap, stCode, errCode, errMsg := clampAndValidateSandbox(pr, req.Sandbox, req.ApprovalPolicy)
			if stCode != 0 {
				writeCodexError(w, stCode, errCode, errMsg)
				return
			}
			req.Sandbox = sb
			req.ApprovalPolicy = ap
		}
		req.ClientSubmissionID = extractClientSubmissionID(r, req.ClientSubmissionID)
		startAt := time.Now()
		td, firstTurn, err := h.svc.StartThread(r.Context(), req, isGuestLANRequest(r))
		if err != nil {
			slog.Warn("[CodexHTTP] POST /gateway/codex/threads failed",
				"engine", EngineName,
				"duration_ms", time.Since(startAt).Milliseconds(),
				"err", err,
			)
			if errors.Is(err, ErrGuestSessionForbidden) {
				writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), err.Error())
				return
			}
			if strings.Contains(err.Error(), "danger-full-access") || strings.Contains(err.Error(), "approvalPolicy") {
				writeCodexError(w, http.StatusBadRequest, "sandbox_policy_rejected", err.Error())
				return
			}
			var partialErr *PartialThreadCreatedError
			if errors.As(err, &partialErr) && partialErr != nil && partialErr.Thread != nil {
				status := http.StatusBadGateway
				code := "codex_rpc_error"
				body := map[string]any{
					"ok":       false,
					"message":  err.Error(),
					"threadId": partialErr.Thread.ID,
					"thread":   partialErr.Thread,
				}
				if errors.Is(err, ErrTurnStartOutcomeUnknown) {
					status = http.StatusGatewayTimeout
					code = ErrTurnStartOutcomeUnknown.Error()
					body["outcome"] = "unknown"
				} else if errors.Is(err, ErrServiceUnavailable) || errors.Is(err, ErrConnClosed) {
					status = http.StatusServiceUnavailable
					code = "codex_daemon_unavailable"
				}
				body["error"] = code
				writeCodexJSON(w, status, body)
				return
			}
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"thread": td,
			"turn":   firstTurn,
		})

	default:
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
	}
}

func (h *Handler) handleThreadSubroute(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/gateway/codex/threads/")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.SplitN(rest, "/", 2)
	threadID := RawThreadID(parts[0])
	action := ""
	if len(parts) == 2 {
		action = parts[1]
	}

	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	}
	if pr != nil && !pr.IsAdmin() && !h.canPrincipalAccessThread(r.Context(), pr, threadID) {
		writeCodexError(w, http.StatusForbidden, "project_forbidden", "当前账号无权访问该 Codex 会话")
		return
	}

	switch action {
	case "":
		if r.Method != http.MethodGet {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if cursor := strings.TrimSpace(r.URL.Query().Get("approvalsCursor")); cursor != "" {
			h.handleApprovalsPage(w, threadID, cursor)
			return
		}
		if pageCursor := strings.TrimSpace(r.URL.Query().Get("cursor")); pageCursor != "" {
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			turns, nextCur, hasMore, err := h.svc.ReadThreadHistoryPage(r.Context(), threadID, pageCursor, limit)
			if err != nil {
				if strings.Contains(err.Error(), "invalid history cursor") {
					writeCodexError(w, http.StatusBadRequest, "invalid_cursor", err.Error())
					return
				}
				h.writeRPCFailure(w, err)
				return
			}
			td := ThreadDetail{
				ID:                threadID,
				CascadeID:         FormatCascadeID(threadID),
				Turns:             turns,
				HistoryTruncated:  hasMore,
				NextHistoryCursor: nextCur,
			}
			h.svc.State().EnrichThreadListItem(&td)
			writeHistoryJSON(w, map[string]any{
				"thread":     &td,
				"nextCursor": nextCur,
				"hasMore":    hasMore,
			})
			return
		}
		td, err := h.readThreadForHTTP(r.Context(), threadID)
		if isAuthoritativeThreadNotFoundError(err) {
			writeCodexError(w, http.StatusNotFound, "thread_not_found", "会话不存在")
			return
		}
		if err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeHistoryJSON(w, map[string]any{
			"thread": td,
		})

	case "archive":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if err := h.svc.ArchiveThread(r.Context(), threadID); err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true})

	case "rename":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeCodexError(w, http.StatusBadRequest, "invalid_name", "名称不能为空")
			return
		}
		if err := h.svc.RenameThread(r.Context(), threadID, req.Name); err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "name": strings.TrimSpace(req.Name)})

	case "turns":
		if r.Method == http.MethodGet {
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			cursor := strings.TrimSpace(r.URL.Query().Get("cursor"))
			turns, nextCur, hasMore, err := h.svc.ReadThreadHistoryPage(r.Context(), threadID, cursor, limit)
			if err != nil {
				if strings.Contains(err.Error(), "invalid history cursor") {
					writeCodexError(w, http.StatusBadRequest, "invalid_cursor", err.Error())
					return
				}
				h.writeRPCFailure(w, err)
				return
			}
			writeHistoryJSON(w, map[string]any{
				"threadId":   threadID,
				"turns":      turns,
				"nextCursor": nextCur,
				"hasMore":    hasMore,
			})
			return
		}
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		var req StartTurnParams
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		if pr != nil && !pr.IsAdmin() {
			sb, ap, stCode, errCode, errMsg := clampAndValidateSandbox(pr, req.Sandbox, req.ApprovalPolicy)
			if stCode != 0 {
				writeCodexError(w, stCode, errCode, errMsg)
				return
			}
			req.Sandbox = sb
			req.ApprovalPolicy = ap
		}
		req.ClientSubmissionID = extractClientSubmissionID(r, req.ClientSubmissionID)
		req.ThreadID = threadID
		startAt := time.Now()
		turn, err := h.svc.StartTurn(r.Context(), req, isGuestLANRequest(r))
		if err != nil {
			slog.Warn("[CodexHTTP] POST /gateway/codex/threads/{id}/turns failed",
				"engine", EngineName,
				"thread_id", threadID,
				"duration_ms", time.Since(startAt).Milliseconds(),
				"err", err,
			)
			if errors.Is(err, ErrGuestSessionForbidden) {
				writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), err.Error())
				return
			}
			if strings.Contains(err.Error(), "danger-full-access") {
				writeCodexError(w, http.StatusBadRequest, "sandbox_policy_rejected", err.Error())
				return
			}
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"turn": turn,
		})

	case "steer":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		var req struct {
			ExpectedTurnID      string          `json:"expectedTurnId"`
			Prompt              string          `json:"prompt"`
			Input               []TurnInputItem `json:"input"`
			ClientUserMessageID string          `json:"clientUserMessageId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&req); err != nil {
			writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
			return
		}
		startAt := time.Now()
		if err := h.svc.SteerTurn(r.Context(), threadID, req.ExpectedTurnID, req.Prompt, req.Input, req.ClientUserMessageID); err != nil {
			slog.Warn("[CodexHTTP] POST /gateway/codex/threads/{id}/steer failed",
				"engine", EngineName,
				"thread_id", threadID,
				"expected_turn_id", strings.TrimSpace(req.ExpectedTurnID),
				"duration_ms", time.Since(startAt).Milliseconds(),
				"err", err,
			)
			if errors.Is(err, ErrTurnAlreadyCompleted) {
				writeCodexJSON(w, http.StatusConflict, map[string]any{
					"error": ErrTurnAlreadyCompleted.Error(),
				})
				return
			}
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "threadId": threadID, "turnId": strings.TrimSpace(req.ExpectedTurnID)})

	case "interrupt":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		var req struct {
			TurnID string `json:"turnId"`
		}
		if r.Body != nil {
			rawBody, readErr := io.ReadAll(io.LimitReader(r.Body, 16*1024+1))
			if readErr != nil || len(rawBody) > 16*1024 {
				writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体过大或无法读取")
				return
			}
			if len(strings.TrimSpace(string(rawBody))) > 0 {
				if err := json.Unmarshal(rawBody, &req); err != nil {
					writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
					return
				}
			}
		}
		if err := h.svc.InterruptTurn(r.Context(), threadID, req.TurnID); err != nil {
			switch {
			case errors.Is(err, ErrTurnIDRequired):
				writeCodexError(w, http.StatusBadRequest, ErrTurnIDRequired.Error(), "必须指定要中断的明确 turnId")
			case errors.Is(err, ErrTurnIDMismatch), errors.Is(err, ErrTurnAlreadyCompleted):
				writeCodexError(w, http.StatusConflict, ErrTurnIDMismatch.Error(), "目标轮次已结束或已切换，未中断新轮次")
			default:
				h.writeRPCFailure(w, err)
			}
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true, "turnId": strings.TrimSpace(req.TurnID)})

	case "compact":
		if r.Method != http.MethodPost {
			writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
			return
		}
		if isGuestLANRequest(r) {
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客无权压缩会话上下文")
			return
		}
		if err := h.svc.CompactThread(r.Context(), threadID); err != nil {
			h.writeRPCFailure(w, err)
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

func approvalCursor(key string) string {
	return "after:" + base64.RawURLEncoding.EncodeToString([]byte(key))
}

func (h *Handler) handleApprovalsPage(w http.ResponseWriter, threadID, cursor string) {
	var after string
	if cursor != "start" {
		b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, "after:"))
		if err != nil || len(b) == 0 || !strings.HasPrefix(cursor, "after:") {
			writeCodexError(w, http.StatusBadRequest, "invalid_cursor", "无效审批游标")
			return
		}
		after = string(b)
	}
	pending, _, seq := h.svc.State().approvalSnapshot(threadID)
	sort.Slice(pending, func(i, j int) bool { return pending[i].ApprovalKey < pending[j].ApprovalKey })
	start := sort.Search(len(pending), func(i int) bool { return pending[i].ApprovalKey > after })
	page, next := boundedApprovals(pending[start:], 512<<10)
	if len(page) == 0 && next != "" {
		writeCodexError(w, http.StatusRequestEntityTooLarge, "approval_metadata_too_large", "审批索引超出限制")
		return
	}
	writeCodexJSON(w, http.StatusOK, map[string]any{"thread": ThreadDetail{ID: threadID, Seq: seq, PendingApprovals: page, NextApprovalsCursor: next, HasPendingApproval: len(page) > 0}})
}

func (h *Handler) handleApprovalSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		writeCodexError(w, http.StatusMethodNotAllowed, "method_not_allowed", "")
		return
	}
	approvalKey := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/gateway/codex/approvals/"))
	if approvalKey == "" {
		writeCodexError(w, http.StatusBadRequest, "missing_approval_key", "approvalKey is required")
		return
	}
	pr, okPr := h.resolveLivePrincipal(r)
	if !okPr {
		writeCodexError(w, http.StatusUnauthorized, "unauthorized", "登录态已失效或账号已停用")
		return
	}
	if r.Method == http.MethodGet {
		if stCode, errCode, errMsg := h.checkApprovalAgainstPrincipal(r.Context(), pr, approvalKey, "", false); stCode != 0 {
			writeCodexError(w, stCode, errCode, errMsg)
			return
		}
		q := r.URL.Query()
		rev, _ := strconv.ParseUint(q.Get("approvalRev"), 10, 64)
		epoch, _ := strconv.ParseUint(q.Get("connEpoch"), 10, 64)
		p, err := h.svc.State().ApprovalPreview(approvalKey, ApprovalSubmitExpectation{
			ApprovalRev: rev, ConnEpoch: epoch, RequestID: q.Get("requestId"), ContentHash: q.Get("contentHash"),
		})
		if err != nil {
			writeCodexError(w, http.StatusConflict, ErrApprovalStale.Error(), "该审批已变更或已过期，请刷新后重新确认")
			return
		}
		writeCodexJSON(w, http.StatusOK, map[string]any{"approval": p})
		return
	}
	var req struct {
		ContentHash  string          `json:"contentHash"`
		PreviewToken string          `json:"previewToken"`
		Decision     string          `json:"decision"`
		Answers      json.RawMessage `json:"answers"`
		ApprovalRev  uint64          `json:"approvalRev"`
		ConnEpoch    uint64          `json:"connEpoch"`
		RequestID    string          `json:"requestId"`
	}
	body, readErr := io.ReadAll(io.LimitReader(r.Body, (256<<10)+1))
	if readErr != nil || len(body) > 256<<10 || json.Unmarshal(body, &req) != nil {
		writeCodexError(w, http.StatusBadRequest, "invalid_json", "请求体 JSON 无效")
		return
	}
	if stCode, errCode, errMsg := h.checkApprovalAgainstPrincipal(r.Context(), pr, approvalKey, req.Decision, true); stCode != 0 {
		writeCodexError(w, stCode, errCode, errMsg)
		return
	}

	res, err := h.svc.SubmitApprovalWithExpectation(
		approvalKey,
		req.Decision,
		req.Answers,
		isGuestLANRequest(r),
		ApprovalSubmitExpectation{
			ApprovalRev: req.ApprovalRev,
			ConnEpoch:   req.ConnEpoch,
			RequestID:   strings.TrimSpace(req.RequestID),
			ContentHash: req.ContentHash, PreviewToken: req.PreviewToken, RequirePreview: true,
		},
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrGuestSessionForbidden):
			writeCodexError(w, http.StatusForbidden, ErrGuestSessionForbidden.Error(), "局域网免配对访客禁止提交会话级放行或高危提权审批")
		case errors.Is(err, ErrInvalidApprovalDecision):
			writeCodexError(w, http.StatusBadRequest, ErrInvalidApprovalDecision.Error(), "无效的审批决定")
		case errors.Is(err, ErrApprovalNotFound):
			writeCodexError(w, http.StatusNotFound, ErrApprovalNotFound.Error(), "该审批不存在或已过期")
		case errors.Is(err, ErrApprovalStale):
			writeCodexError(w, http.StatusConflict, ErrApprovalStale.Error(), "该审批已变更或已过期，请刷新后重新确认")
		case errors.Is(err, ErrApprovalConflict):
			writeCodexError(w, http.StatusConflict, ErrApprovalConflict.Error(), "审批正在提交中")
		default:
			h.writeRPCFailure(w, err)
		}
		return
	}

	writeCodexJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"approvalKey":      approvalKey,
		"status":           res.Status,
		"alreadySubmitted": res.AlreadySubmitted,
		"alreadyResolved":  res.AlreadyResolved,
	})
}

func (h *Handler) writeRPCFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrTurnStartOutcomeUnknown) || errors.Is(err, ErrSteerOutcomeUnknown) {
		code := ErrTurnStartOutcomeUnknown.Error()
		if errors.Is(err, ErrSteerOutcomeUnknown) {
			code = ErrSteerOutcomeUnknown.Error()
		}
		writeCodexJSON(w, http.StatusGatewayTimeout, map[string]any{
			"ok":      false,
			"error":   code,
			"outcome": "unknown",
			"message": err.Error(),
		})
		return
	}
	if errors.Is(err, ErrServiceUnavailable) || errors.Is(err, ErrConnClosed) {
		writeCodexError(w, http.StatusServiceUnavailable, "codex_daemon_unavailable", "尚未连接至共享 Codex App-Server 守护进程")
		return
	}
	writeCodexError(w, http.StatusBadGateway, "codex_rpc_error", err.Error())
}

// HandleWS upgrades GET `/gateway/codex/ws` (must NOT be wrapped in Gzip) and streams
// micro-batched 40ms `delta` frames alongside zero-delay lifecycle & approval events.
func (h *Handler) HandleWS(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.svc == nil {
		http.Error(w, "codex service unavailable", http.StatusServiceUnavailable)
		return
	}

	// Sanitize duplicate compression extensions that can trip gorilla/websocket over proxies.
	if exts := r.Header.Values("Sec-WebSocket-Extensions"); len(exts) > 1 {
		r.Header.Set("Sec-WebSocket-Extensions", strings.Join(exts, ", "))
	}

	conn, err := codexWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[CodexWS] upgrade failed", "engine", EngineName, "err", err)
		return
	}
	_ = conn.SetCompressionLevel(flate.BestSpeed)
	defer conn.Close()

	// Register live Codex WS with ActiveConnRegistry for instant disconnect on revocation/ACL edit.
	if _, sessions := h.svc.getAuthStores(); sessions != nil {
		if pr, ok := auth.PrincipalFromContext(r.Context()); ok && pr != nil && pr.SessionID != "" {
			unreg := sessions.ActiveConns().Register(pr.UserID, pr.SessionID, func() { _ = conn.Close() })
			defer unreg()
		}
	}

	sub, unsub := h.svc.State().Subscribe()
	defer unsub()

	filterEventForLivePrincipal := func(ev WSEvent) (WSEvent, bool, bool) {
		livePr, okPr := h.resolveLivePrincipal(r)
		if !okPr {
			return ev, false, true
		}
		if livePr == nil || livePr.IsAdmin() {
			return ev, true, false
		}
		if !livePr.CanAccessPlatform(auth.EngineChatGPT) {
			return ev, false, true
		}
		if ev.PendingApprovals != nil {
			ev.PendingApprovals = h.filterPendingApprovals(r.Context(), livePr, ev.PendingApprovals)
		}
		if ev.Approval != nil && !h.canPrincipalAccessThread(r.Context(), livePr, ev.Approval.ThreadID) {
			return ev, false, false
		}
		if strings.TrimSpace(ev.ThreadID) != "" && !h.canPrincipalAccessThread(r.Context(), livePr, ev.ThreadID) {
			return ev, false, false
		}
		return ev, true, false
	}

	var writeMu sync.Mutex
	writeEvent := func(ev WSEvent) error {
		filteredEv, keep, terminate := filterEventForLivePrincipal(ev)
		if terminate {
			return ErrConnClosed
		}
		if !keep {
			return nil
		}
		ev = filteredEv
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(codexWSWriteTimeout))
		if ev.Status != nil || ev.PendingApprovals != nil {
			ev = SanitizeWSEventForBudget(ev)
		}
		raw, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		if len(raw) > maxSubscriberQueueBytes {
			livePr, _ := h.resolveLivePrincipal(r)
			pendingAll := h.filterPendingApprovals(r.Context(), livePr, h.svc.State().PendingApprovals(""))
			ev = buildBoundedResyncEvent(ev.Seq, ev, nil, pendingAll)
			raw, err = json.Marshal(ev)
			if err != nil {
				return err
			}
			if len(raw) > maxSubscriberQueueBytes {
				return ErrOversizedRPCMessage
			}
		}
		return conn.WriteMessage(websocket.TextMessage, raw)
	}

	flushQueue := func() error {
		batch := sub.Drain()
		for _, ev := range batch {
			if ev.Type == "resync_required" && ev.Status == nil {
				snap := h.svc.Status(nil)
				ev.Status = &snap
			}
			if err := writeEvent(ev); err != nil {
				return err
			}
		}
		return nil
	}

	closed := make(chan struct{})
	conn.SetReadLimit(64 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(codexWSReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(codexWSReadTimeout))
	})
	go func() {
		defer close(closed)
		for {
			if _, _, rErr := conn.ReadMessage(); rErr != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(codexWSReadTimeout))
		}
	}()

	// Initial hello frame with current engine status & pending approvals snapshot.
	st := h.svc.Status(nil)
	pending, epoch, seq := h.svc.State().approvalSnapshot("")
	if err := writeEvent(WSEvent{
		Type:             "hello",
		ConnEpoch:        epoch,
		Seq:              seq,
		TS:               time.Now().UnixMilli(),
		Status:           &st,
		PendingApprovals: pending,
	}); err != nil {
		return
	}

	// A process listing can take seconds. Keep it off the first-frame and
	// delivery paths, and announce a change through the ordered event queue.
	if st.Enabled && h.svc.takeoverRefreshing.CompareAndSwap(false, true) {
		go func() {
			defer h.svc.takeoverRefreshing.Store(false)
			if fresh := h.svc.Status(r.Context()); fresh.TakeoverState != st.TakeoverState && r.Context().Err() == nil {
				h.svc.broadcastStatusChanged()
			}
		}()
	}

	deltaTimer := time.NewTimer(wsDeltaFlushInterval)
	if !deltaTimer.Stop() {
		select {
		case <-deltaTimer.C:
		default:
		}
	}
	deltaTimerActive := false

	pingTicker := time.NewTicker(codexWSPingInterval)
	defer pingTicker.Stop()

	for {
		select {
		case <-closed:
			return

		case <-sub.wakeDeltaCh:
			if !deltaTimerActive {
				deltaTimer.Reset(wsDeltaFlushInterval)
				deltaTimerActive = true
			}

		case <-deltaTimer.C:
			deltaTimerActive = false
			if err := flushQueue(); err != nil {
				return
			}

		case <-sub.wakeImmediateCh:
			if deltaTimerActive {
				if !deltaTimer.Stop() {
					select {
					case <-deltaTimer.C:
					default:
					}
				}
				deltaTimerActive = false
			}
			if err := flushQueue(); err != nil {
				return
			}

		case <-pingTicker.C:
			writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(codexWSWriteTimeout))
			pErr := conn.WriteMessage(websocket.PingMessage, nil)
			writeMu.Unlock()
			if pErr != nil {
				return
			}
		}
	}
}
