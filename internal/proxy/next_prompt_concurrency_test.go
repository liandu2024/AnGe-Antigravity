package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func newNextPromptTestProxy(t *testing.T) *Proxy {
	t.Helper()
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	p := NewProxy(inspector.NewInspector(time.Second))
	enabled, builtin := true, AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{NextPromptEnabled: &enabled, EngineMode: &builtin}); err != nil {
		t.Fatal(err)
	}
	return p
}

func requestNextPrompt(p *Proxy, session, turn, message string) aiAssistNextPromptResp {
	body := fmt.Sprintf(`{"sessionId":%q,"turnKey":%q,"messages":[{"role":"user","text":"Check the proposed change"},{"role":"assistant","text":%q}]}`, session, turn, message)
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/next-prompt", strings.NewReader(body))
	rec := httptest.NewRecorder()
	p.HandleAIAssistNextPrompt(rec, req)
	var resp aiAssistNextPromptResp
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return resp
}

func TestNextPromptLateResultCannotReplaceNewerTurn(t *testing.T) {
	p := newNextPromptTestProxy(t)
	first, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		if calls.Add(1) == 1 {
			close(first)
			select {
			case <-release:
			case <-ctx.Done():
				return "", ctx.Err()
			}
			return "run the older checks", nil
		}
		return "run the newer checks", nil
	}
	done := make(chan aiAssistNextPromptResp, 1)
	go func() { done <- requestNextPrompt(p, "s", "old", "Old turn") }()
	select {
	case <-first:
	case <-time.After(3 * time.Second):
		t.Fatal("first model call timed out")
	}
	current := requestNextPrompt(p, "s", "new", "New turn")
	close(release)
	previous := <-done
	cached := requestNextPrompt(p, "s", "new", "New turn")
	if calls.Load() != 2 || current.Status != "ready" || cached.Status != "ready" || previous.Status != "ready" ||
		previous.Suggestions[0] != "run the older checks" || cached.Suggestions[0] != "run the newer checks" {
		t.Fatalf("calls=%d, previous=%+v, current=%+v, cached=%+v", calls.Load(), previous, current, cached)
	}
}

func TestNextPromptIndependentHistoriesAndLongSessionIDs(t *testing.T) {
	p := newNextPromptTestProxy(t)
	var calls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		return fmt.Sprintf("Run test suite number %d", calls.Add(1)), nil
	}
	prefix := strings.Repeat("x", 160)
	a := requestNextPrompt(p, prefix+"a", "", "First")
	b := requestNextPrompt(p, prefix+"b", "", "First")
	c := requestNextPrompt(p, prefix+"b", "", "Other")
	if a.Status != "ready" || b.Status != "ready" || c.Status != "ready" || calls.Load() != 3 {
		t.Fatalf("calls=%d, got %+v, %+v and %+v", calls.Load(), a, b, c)
	}
}

func TestNextPromptInheritedEngineChangeEvictsPredictions(t *testing.T) {
	p := newNextPromptTestProxy(t)
	p.nextPrompt.put("s", nextPromptCacheEntry{TurnKey: "old", Suggestion: "run checks"})
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"engineMode":"openai"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("could not update preferences: %d", rec.Code)
	}
	if _, ok := p.nextPrompt.get("s", "old"); ok {
		t.Fatal("suggestion from previous inherited engine still cached")
	}
}

func TestNextPromptClearInvalidatesOnlyOldSubscribers(t *testing.T) {
	var engine nextPromptEngine
	old, started := engine.acquire("same", "turn")
	if !started {
		t.Fatal("first prediction did not start")
	}
	other, started := engine.acquire("same", "other")
	if !started || other == old {
		t.Fatal("different turn must run separately")
	}
	if joined, started := engine.acquire("same", "turn"); started || joined != old {
		t.Fatal("overlapping requests must coalesce per turn")
	}
	engine.clearAll()
	select {
	case <-old.done:
		if !old.entry.Abstained || old.ctx.Err() == nil {
			t.Fatal("old prediction still active")
		}
	default:
		t.Fatal("pending request did not wake on clear")
	}
	fresh, started := engine.acquire("same", "turn")
	if !started {
		t.Fatal("prediction did not restart after clear")
	}
	if engine.finish(old, nextPromptCacheEntry{TurnKey: "turn", Suggestion: "stale"}) {
		t.Fatal("old result committed after clear")
	}
	select {
	case <-fresh.done:
		t.Fatal("stale request resolved new subscribers")
	default:
	}
	entry := nextPromptCacheEntry{TurnKey: "turn", Suggestion: "fresh"}
	if !engine.finish(fresh, entry) {
		t.Fatal("fresh prediction dropped")
	}
	if got, ok := engine.get("same", "turn"); !ok || got != entry {
		t.Fatalf("fresh entry not cached, got %+v", got)
	}
}
