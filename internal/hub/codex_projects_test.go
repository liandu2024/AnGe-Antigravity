package hub

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestCodexHubNativeProjectOwnership(t *testing.T) {
	h, tr, b := buildReview23R3Hub(t, false)
	const path = "/gateway/codex/projects"
	var localWrites, remoteWrites atomic.Int32
	var partial atomic.Bool
	serve := func(local bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				if local {
					localWrites.Add(1)
				} else {
					remoteWrites.Add(1)
				}
				_, _ = io.WriteString(w, `{"ok":true}`)
				return
			}
			if local {
				_, _ = io.WriteString(w, `{"hasNativeProjects":true,"projects":[{"id":"same","name":"A","path":"/repo"}],"threadProjectMap":{"same":"/repo"}}`)
			} else if partial.Load() {
				http.Error(w, "offline", http.StatusServiceUnavailable)
			} else {
				_, _ = io.WriteString(w, `{"hasNativeProjects":true,"projects":[{"id":"same","name":"B","path":"/repo","nodeId":"local"}],"projectlessThreadIds":["same"]}`)
			}
		}
	}
	tr.register(review23R3HostB, serve(false))
	handler := h.WrapHandler(serve(true))
	get := func() *httptest.ResponseRecorder {
		return execReview23R3Req(handler, http.MethodGet, path, "", "")
	}
	rec := get()
	var snap struct {
		Projects []struct{ ID, NodeID, NodeName, Name string }
		ByNode   map[string]struct {
			HasNativeProjects    bool
			ThreadProjectMap     map[string]string
			ProjectlessThreadIDs []string
		}
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &snap) != nil || len(snap.Projects) != 2 ||
		snap.Projects[0].NodeID != LocalNodeID || snap.Projects[1].NodeID != b.ID || snap.Projects[1].NodeName != b.Name ||
		snap.Projects[1].ID != "same" || snap.ByNode[LocalNodeID].ThreadProjectMap["same"] != "/repo" ||
		!snap.ByNode[b.ID].HasNativeProjects || len(snap.ByNode[b.ID].ProjectlessThreadIDs) != 1 {
		t.Errorf("missing node ownership in project snapshot: %d %s", rec.Code, rec.Body)
	}
	partial.Store(true)
	rec = get()
	if rec.Code != 200 || rec.Header().Get(HeaderHubPartialNodes) != b.ID || !strings.Contains(rec.Body.String(), `"partialNodes":["node-b"]`) {
		t.Errorf("missing partial snapshot marker: %d %s", rec.Code, rec.Body)
	}
	partial.Store(false)
	h.Store().SetActiveFilter(b.ID)
	rec = get()
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"name":"A"`) || !strings.Contains(rec.Body.String(), `"nodeId":"node-b"`) {
		t.Errorf("filter must preserve remote attribution: %d %s", rec.Code, rec.Body)
	}
	for _, op := range []string{"create", "update", "delete"} {
		post := func(query string, guest bool) int {
			req := httptest.NewRequest(http.MethodPost, path+"/"+op+query, strings.NewReader(`{"id":"same","path":"/repo"}`))
			if guest {
				req = req.WithContext(context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-guest"}))
			}
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			return out.Code
		}
		if code := post("", false); code != http.StatusConflict {
			t.Errorf("%s with no target returned %d", op, code)
		}
		if code := post("?node=node-b", true); code != http.StatusForbidden {
			t.Errorf("%s guest write returned %d", op, code)
		}
		if code := post("?node=node-b", false); code != 200 {
			t.Errorf("%s explicit write returned %d", op, code)
		}
	}
	if localWrites.Load() != 0 || remoteWrites.Load() != 3 {
		t.Errorf("unexpected project writes: local=%d remote=%d", localWrites.Load(), remoteWrites.Load())
	}
}
