package proxy

import (
	"strings"
	"testing"
)

func TestPatchDesktopConversationScrollbarScopesToAutoScrollHost(t *testing.T) {
	sample := strings.Join([]string{
		`H.createElement(pke,{ref:c,key:a,elementBelowRef:h,scrollbarPortalContainer:g,showScrollToTopButton:!0,showScrollToBottomButton:!0})`,
		`H.createElement(pke,{ref:A,key:f,fadeTopEdge:!0,showScrollToBottomButton:!0,scrollbarPortalContainer:C,getDistanceFromBottom:i$b})`,
		`H.createElement(pke,{ref:x,key:d,fadeTopEdge:!0,showScrollToBottomButton:!0,` + "\n" + `scrollbarPortalContainer:y,getDistanceFromBottom:i$b})`,
	}, "\n")

	patched := string(patchDesktopConversationScrollbar([]byte(sample)))
	if strings.Contains(patched, "scrollbarPortalContainer:g") ||
		strings.Contains(patched, "scrollbarPortalContainer:C") ||
		strings.Contains(patched, "scrollbarPortalContainer:y") {
		t.Fatalf("expected all conversation AutoScroll scrollbarPortalContainer props rewritten to void 0, got:\n%s", patched)
	}
	if got := strings.Count(patched, "scrollbarPortalContainer:void 0"); got != 3 {
		t.Fatalf("expected 3 rewritten scrollbarPortalContainer:void 0 entries, got %d in:\n%s", got, patched)
	}
}
