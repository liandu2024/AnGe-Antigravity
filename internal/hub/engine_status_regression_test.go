package hub

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
)

const statusBothEngines = `{"status":"connected","engines":{"enabledEngines":["antigravity","chatgpt"],"antigravity":{"enabled":true,"healthy":true,"pendingApprovals":1,"runningCount":4},"chatgpt":{"enabled":true,"healthy":true,"pendingApprovals":3,"runningCount":2,"version":"example","takeoverState":"attached"}}}`

func TestHubProbeRefreshesEngineRouting(t *testing.T) {
	h, tr, node := buildReview23R3Hub(t, true)
	h.wsDialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("test: no external WebSocket")
	}
	node.EnabledEngines = []string{"antigravity"}
	node, err := h.Store().UpsertNode(node)
	if err != nil {
		t.Fatal(err)
	}
	get := func() int {
		return execReview23R3Req(h.WrapHandler(http.NotFoundHandler()), http.MethodGet, "/gateway/codex/threads?node="+node.ID, "", "").Code
	}
	if get() != http.StatusServiceUnavailable || h.HasRemoteChatGPTSupport("") {
		t.Fatal("Codex enabled before probe")
	}

	var snapshot string
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/status" {
			_, _ = io.WriteString(w, snapshot)
			return
		}
		_, _ = io.WriteString(w, `{"threads":[]}`)
	}))
	for _, tc := range []struct {
		body             string
		enabled, changed bool
	}{
		{statusBothEngines, true, true},
		{statusBothEngines, true, false},
		{`{"status":"connected"}`, true, false}, // Older gateway
		{`{"status":"connected","engines":{"enabledEngines":["antigravity"]}}`, false, true},
	} {
		snapshot = tc.body
		h.indexCascade("cx_before", node.ID)
		before := h.Store().routingRevision()
		h.ProbeAllNodes(context.Background())
		changed := h.Store().routingRevision() != before
		_, indexed := h.lookupCascadeNode("cx_before")
		if changed != tc.changed || indexed == tc.changed {
			t.Fatalf("revision changed=%v indexed=%v for %s", changed, indexed, tc.body)
		}
		if code := get(); (code == 200) != tc.enabled || h.HasRemoteChatGPTSupport("") != tc.enabled {
			t.Fatalf("Codex route status=%d after %s", code, tc.body)
		}
	}
}

func TestHubProbeDropsStaleCapabilities(t *testing.T) {
	h, tr, node := buildReview23R3Hub(t, true)
	node.EnabledEngines = []string{"antigravity"}
	node, err := h.Store().UpsertNode(node)
	if err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan struct{}), make(chan struct{})
	tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-resume
		_, _ = io.WriteString(w, statusBothEngines)
	}))
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ProbeAllNodes(context.Background())
	}()
	<-entered
	// Remove then re-add the same ID, address and token to exercise the revision guard.
	h.Store().RemoveNode(node.ID)
	current, err := h.Store().UpsertNode(node)
	close(resume)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	got, ok := h.Store().GetNodeByID(node.ID)
	if !ok || got.ConfigRevision != current.ConfigRevision || nodeSupportsEngine(got, "chatgpt") {
		t.Fatal("old probe overwrote new capability set")
	}
	if _, ok := h.nodeStates[node.ID]; ok {
		t.Fatal("old probe published its status on a new registration")
	}
}

func TestHubCachedStatusPreservesEngineCounts(t *testing.T) {
	for _, prewarm := range []bool{false, true} {
		h, tr, node := buildReview23R3Hub(t, true)
		var reads atomic.Int32
		tr.register(review23R3HostB, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reads.Add(1)
			_, _ = io.WriteString(w, statusBothEngines)
		}))
		if prewarm {
			if _, _, ok := h.publishNodeStatus(h.probeNode(context.Background(), node)); !ok {
				t.Fatal("probe dropped")
			}
		}
		for i := 0; i < 2; i++ {
			rec := execReview23R3Req(h.WrapHandler(http.NotFoundHandler()), http.MethodGet, "/gateway/status", "", "")
			var st proxy.GatewayStatus
			if json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Engines == nil {
				t.Fatal(rec.Body.String())
			}
			cx, ag := st.Engines.ChatGPT, st.Engines.Antigravity
			if !cx.Healthy || cx.PendingApprovals != 3 || cx.RunningCount != 2 || cx.Version != "example" || cx.TakeoverState != "attached" || !ag.Healthy || ag.PendingApprovals != 1 || ag.RunningCount != 4 {
				t.Fatalf("prewarm=%v attempt=%d incorrect status: %s", prewarm, i, rec.Body.String())
			}
		}
		if reads.Load() != 1 {
			t.Fatalf("cached read missed (%d fetches)", reads.Load())
		}
	}
}

func TestHubCodexListHandlesPartialResults(t *testing.T) {
	for _, tc := range []struct {
		name          string
		local, remote string
		status        int
		partial       []string
	}{
		{"all unavailable", "", "", 503, nil},
		{"local unavailable", "", `{"threads":[]}`, 200, []string{"local"}},
		{"remote unavailable", `{"threads":[]}`, "", 200, []string{"node-b"}},
		{"invalid persistent response", `{"error":"failed"}`, `{"threads":[]}`, 200, []string{"local"}},
		{"both empty", `{"threads":[]}`, `{"threads":[]}`, 200, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, tr, _ := buildReview23R3Hub(t, false)
			response := func(body string) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					if body == "" {
						http.Error(w, "offline", 503)
						return
					}
					_, _ = io.WriteString(w, body)
				}
			}
			tr.register(review23R3HostB, response(tc.remote))
			rec := execReview23R3Req(h.WrapHandler(response(tc.local)), http.MethodGet, "/gateway/codex/threads?limit=50", "", "")
			if rec.Code != tc.status {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if rec.Code != http.StatusOK {
				return
			}
			var got struct {
				Threads      []any
				PartialNodes []string
			}
			if json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Threads == nil || !slices.Equal(got.PartialNodes, tc.partial) || rec.Header().Get(HeaderHubPartialNodes) != strings.Join(tc.partial, ",") {
				t.Fatalf("partial nodes %v: %s", rec.Header(), rec.Body.String())
			}
		})
	}
}

func TestHubCodexListFilterNeverNarrowsOwnership(t *testing.T) {
	h, tr, node := buildReview23R3Hub(t, false)
	h.Store().SetActiveFilter(node.ID)
	handler := func(updated string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Error("ambiguous write was executed")
			}
			_, _ = io.WriteString(w, `{"threads":[{"id":"common","updatedAt":`+updated+`}]}`)
		}
	}
	tr.register(review23R3HostB, handler("1"))
	wrapped := h.WrapHandler(handler("2"))
	rec := execReview23R3Req(wrapped, http.MethodGet, "/gateway/codex/threads?limit=1", "", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"nodeId":"node-b"`) {
		t.Fatalf("filtered list %d: %s", rec.Code, rec.Body.String())
	}
	rec = execReview23R3Req(wrapped, http.MethodPost, "/gateway/codex/threads/common/turns", `{}`, "application/json")
	if rec.Code != 409 {
		t.Fatalf("expected ambiguous owner, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestHubRedactsRemoteWebAlerts(t *testing.T) {
	h, _, node := buildReview23R3Hub(t, true)
	h.opts.Notifier = notifier.NewNotifier(config.NotificationConfig{PushRedact: true})
	sub, unsub := h.events.subscribe()
	defer unsub()
	for _, origin := range []hubAlertOrigin{alertOriginPush, alertOriginWS} {
		const private = "private test title"
		if !h.emitAlertFromOrigin(origin, node.ID, "action", "cx_thread", string(rune('a'+origin)), private, private, private, private, private, 1) {
			t.Fatal("missing alert")
		}
		out := <-sub.alerts
		data, _ := json.Marshal(out)
		if strings.Contains(string(data), private) || out.CascadeID != "cx_thread" || out.SourceNodeID != node.ID {
			t.Fatalf("bad event %s", data)
		}
	}
}
