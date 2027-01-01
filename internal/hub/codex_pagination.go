package hub

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
)

// A node cursor alone would drop rows when several nodes supplied a full
// page but only the newest rows across the cluster fit the merged response.
type threadPosition struct {
	Cursor string `json:"c,omitempty"`
	Skip   int    `json:"s,omitempty"`
}

type nodeThreadPage struct {
	node             NodeConfig
	rows             []map[string]any
	positions        []threadPosition
	next             string
	disabled, failed bool
}

func (h *Hub) fetchVisibleNodeThreads(ctx context.Context, r *http.Request, local http.Handler, node NodeConfig, pr *auth.Principal, start threadPosition, limit int, cleanQuery string, timeout time.Duration) nodeThreadPage {
	result := nodeThreadPage{node: node}
	remote := node.ID != LocalNodeID
	query, _ := url.ParseQuery(cleanQuery)
	query.Set("limit", strconv.Itoa(limit))
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Local requests already fill a visible page in the Codex handler.
	budget := 1
	if remote && pr != nil && !pr.IsAdmin() && pr.Permissions.ProjectMode == auth.ProjectModeSelected {
		budget = 8
	}
	seen := make(map[string]bool)
	pos := start
	for page := 0; page < budget; page++ {
		seen[pos.Cursor] = true
		query.Del("cursor")
		if pos.Cursor != "" {
			query.Set("cursor", pos.Cursor)
		}
		var code int
		var hdr http.Header
		var body []byte
		var err error
		if remote {
			code, hdr, body, err = h.doNodeRequest(ctx, h.listClient, node, http.MethodGet, "/gateway/codex/threads", query.Encode(), nil, "")
			if err != nil && h.proofMatchesCurrentNode(proofFromNodeConfig(node)) {
				h.markNodeError(node.ID, err)
			}
		} else {
			code, hdr, body, _, _, err = h.executeCodexNodeHTTP(ctx, r, local, false, NodeConfig{}, r.URL.Path, query.Encode(), nil, timeout)
		}
		threads, next, absent, valid := parseValidCodexThreadsListProbeResponse(code, body)
		if err != nil || !valid || len(body) > maxHubCodexBodyBytes || hdr.Get(HeaderHubPartialNodes) != "" ||
			(remote && !h.proofMatchesCurrentNode(proofFromNodeConfig(node))) {
			result.failed = true
			return result
		}
		if absent {
			result.disabled = true
			return result
		}
		// Break ties the same way on replay as in the merged result. A cursor
		// references only its current page, not the preceding invisible pages.
		sort.SliceStable(threads, func(i, j int) bool { return newerThread(threads[i], threads[j]) })
		visible := 0
		for _, td := range threads {
			if !canPrincipalAccessHubCodexThreadMap(pr, node.ID, td) {
				continue
			}
			if visible >= pos.Skip {
				result.positions = append(result.positions, threadPosition{Cursor: pos.Cursor, Skip: visible})
				result.rows = append(result.rows, td)
			}
			visible++
		}
		if seen[next] {
			next = ""
		}
		result.next = next
		if next == "" || len(result.rows) >= limit {
			break
		}
		pos = threadPosition{Cursor: next}
	}
	return result
}

func newerThread(a, b map[string]any) bool {
	ti, tj := codexThreadSortTimestampMs(a), codexThreadSortTimestampMs(b)
	if ti != tj {
		return ti > tj
	}
	left, _ := a["id"].(string)
	right, _ := b["id"].(string)
	return left < right
}

func (h *Hub) mergeCodexThreadPages(w http.ResponseWriter, r *http.Request, local http.Handler, pr *auth.Principal, nodes []NodeConfig, cleanQuery string, explicit bool) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	starts := make(map[string]threadPosition)
	cursor := strings.TrimSpace(r.URL.Query().Get("cursor"))
	if cursor != "" {
		if explicit && !strings.HasPrefix(cursor, "hub.") {
			starts[nodes[0].ID] = threadPosition{Cursor: cursor}
		} else {
			raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, "hub."))
			if err != nil || !strings.HasPrefix(cursor, "hub.") || json.Unmarshal(raw, &starts) != nil || len(starts) == 0 {
				writeJSONError(w, http.StatusBadRequest, "invalid Hub thread cursor")
				return
			}
		}
	}
	remoteTimeout := h.listTimeout
	refresh := strings.TrimSpace(r.URL.Query().Get("refresh"))
	if !explicit && refresh != "1" && !strings.EqualFold(refresh, "true") && remoteTimeout > 1500*time.Millisecond {
		remoteTimeout = min(max(h.probeTimeout, time.Second), 1200*time.Millisecond)
	}
	results := make([]nodeThreadPage, len(nodes))
	var wg sync.WaitGroup
	for i, node := range nodes {
		start, active := starts[node.ID]
		if cursor != "" && !active {
			continue
		}
		timeout := remoteTimeout
		if node.ID == LocalNodeID {
			timeout = h.listTimeout
		}
		wg.Go(func() {
			results[i] = h.fetchVisibleNodeThreads(r.Context(), r, local, node, pr, start, limit, cleanQuery, timeout)
		})
	}
	wg.Wait()

	live, ok := h.resolveLivePrincipal(r)
	if !ok || (pr != nil && (live == nil || live.UserID != pr.UserID || live.ACLVersion != pr.ACLVersion)) {
		writeJSONError(w, http.StatusForbidden, "user permissions changed, refresh the thread list")
		return
	}
	var failed []string
	var successes int
	merged := make([]map[string]any, 0, limit)
	for _, res := range results {
		if res.node.ID == "" || res.disabled {
			continue
		}
		if res.failed {
			failed = append(failed, res.node.ID)
			continue
		}
		successes++
		for _, td := range res.rows {
			stampAndIndexCodexThreadMap(h, td, res.node.ID, res.node.Name)
			merged = append(merged, td)
		}
	}
	if successes == 0 {
		writeJSONError(w, http.StatusServiceUnavailable, "no available Codex nodes reachable")
		return
	}
	sort.SliceStable(merged, func(i, j int) bool { return newerThread(merged[i], merged[j]) })
	if len(merged) > limit {
		merged = merged[:limit]
	}
	used := make(map[string]int)
	for _, td := range merged {
		id, _ := td["nodeId"].(string)
		used[id]++
	}
	resume := make(map[string]threadPosition)
	for _, res := range results {
		id := res.node.ID
		if id == "" || res.disabled || res.failed {
			continue
		}
		if n := used[id]; n < len(res.positions) {
			resume[id] = res.positions[n]
		} else if res.next != "" {
			resume[id] = threadPosition{Cursor: res.next}
		}
	}
	response := map[string]any{"threads": merged}
	if len(resume) > 0 {
		raw, _ := json.Marshal(resume)
		response["nextCursor"] = "hub." + base64.RawURLEncoding.EncodeToString(raw)
	}
	if len(failed) > 0 {
		sort.Strings(failed)
		w.Header().Set(HeaderHubPartialNodes, strings.Join(failed, ","))
		response["partialNodes"] = failed
	}
	writeJSON(w, http.StatusOK, response)
}
