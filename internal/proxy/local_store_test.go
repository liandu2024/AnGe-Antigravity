package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalStoreFTS5Search(t *testing.T) {
	ctx := context.Background()
	results, err := SearchConversationsFTS5(ctx, "antigravity", 5)
	if err != nil {
		t.Logf("SearchConversationsFTS5 skipped/failed (possibly db not present in test env): %v", err)
		return
	}
	t.Logf("Found %d search results from FTS5", len(results))
	for i, r := range results {
		if r.CascadeID == "" {
			t.Errorf("result %d has empty CascadeID", i)
		}
	}

	// Verify query with special FTS5 syntax does not crash
	specialResults, err := SearchConversationsFTS5(ctx, `foo"bar* OR AND`, 5)
	if err != nil {
		t.Errorf("SearchConversationsFTS5 failed on special characters: %v", err)
	}
	t.Logf("Special characters query returned %d results safely", len(specialResults))
}

func TestSearchMatchRangeJSONWireFormat(t *testing.T) {
	r := ConversationSearchResult{
		CascadeID: "casc-1",
		Title:     "测试",
		Snippet:   "所有步骤与验证已完成。",
		SnippetMatchRanges: []SearchMatchRange{
			{Start: 0, End: 2},
		},
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	s := string(b)
	if !strings.Contains(s, `"startOffset":0`) || !strings.Contains(s, `"endOffsetExclusive":2`) {
		t.Fatalf("expected protobuf-aligned startOffset/endOffsetExclusive keys, got: %s", s)
	}
}

func TestBuildSubstringSnippetCJK(t *testing.T) {
	snip, ranges := buildSubstringSnippet("图1 图2 所有控件高度都要统一，所有按钮圆角也要一致。", "所有")
	if len(ranges) != 2 {
		t.Fatalf("expected 2 match ranges, got %+v (snip=%q)", ranges, snip)
	}
	runes := []rune(snip)
	for _, rg := range ranges {
		if got := string(runes[rg.Start:rg.End]); got != "所有" {
			t.Fatalf("range %+v extracted %q, want %q (snip=%q)", rg, got, "所有", snip)
		}
	}
}

func TestHandleSearchConversationsPrefersUpstreamForCJKAndPreservesFields(t *testing.T) {
	sideID := "casc-cjk-side-test"
	parentID := "casc-cjk-parent-test"
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       sideID,
		ParentCascadeID: parentID,
		Title:           "旁路说明",
		Question:        "旁路说明",
	})
	t.Cleanup(func() {
		defaultBtwTracker.mu.Lock()
		delete(defaultBtwTracker.bySide, sideID)
		delete(defaultBtwTracker.byParent, parentID)
		defaultBtwTracker.mu.Unlock()
	})

	upstreamCalled := false
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SearchConversations") {
			upstreamCalled = true
			if r.Header.Get("Content-Type") == "application/proto" {
				w.Header().Set("Content-Type", "application/proto")
				_, _ = w.Write([]byte{0x0a, 0x02, 0x6f, 0x6b})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"cascadeId":"` + sideID + `","title":"","snippet":"所有步骤已完成","snippetMatchRanges":[{"startOffset":0,"endOffsetExclusive":2}],"titleMatchRanges":[{"startOffset":0,"endOffsetExclusive":1}],"archived":false,"sideQuestionCascadeId":"sq-1"}],"indexStale":false,"diskFull":false}`))
			return
		}
		http.NotFound(w, r)
	})
	if p.activeProxy != nil && p.shortClient != nil {
		p.activeProxy.Transport = p.shortClient.Transport
	}

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"所有","limit":10}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if !upstreamCalled {
		t.Fatal("expected CJK query to prefer upstream language_server when available")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"startOffset":0`,
		`"endOffsetExclusive":2`,
		`"titleMatchRanges":[{"endOffsetExclusive":1,"startOffset":0}]`,
		`"sideQuestionCascadeId":"sq-1"`,
		`"indexStale":false`,
		`"diskFull":false`,
		`"isSideQuestion":true`,
		`"parentConversationId":"` + parentID + `"`,
		`"title":"旁路说明"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("upstream field or side-question enrichment lost; missing %q in:\n%s", want, body)
		}
	}

	// Binary protobuf requests from desktop workbench must pass through untouched.
	protoReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader("\x0a\x06\xe6\x89\x80\xe6\x9c\x89"))
	protoReq.Header.Set("Content-Type", "application/proto")
	protoRec := httptest.NewRecorder()
	p.ServeHTTP(protoRec, protoReq)
	if protoRec.Code != http.StatusOK || protoRec.Body.String() != "\x0a\x02ok" {
		t.Fatalf("binary proto SearchConversations was altered: status=%d body=%x", protoRec.Code, protoRec.Body.Bytes())
	}
}

func TestFindPythonExecutable(t *testing.T) {
	pyBin, err := findPythonExecutable()
	if err != nil {
		t.Logf("findPythonExecutable returned: %v (no python installed on this machine)", err)
		return
	}
	if pyBin == "" {
		t.Fatal("expected non-empty pyBin")
	}
	// Verify that the found executable is valid and non-zero bytes
	if !isExecutableValid(pyBin) {
		t.Fatalf("expected executable %q to be valid (non-zero bytes)", pyBin)
	}
}
