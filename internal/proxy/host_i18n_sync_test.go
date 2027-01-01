package proxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestRewriteSidecarHTMLWithLangSwarmLocalization(t *testing.T) {
	sample := []byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <title>Swarm</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Google+Sans+Flex">
  <link rel="stylesheet" href="/styles.css">
</head>
<body>
  <div id="board" data-testid="swarm-board">
    <button data-tab="overview">Overview</button>
    <button data-tab="feed">Board</button>
    <button data-tab="members">Members</button>
    <button data-tab="graph">Graph</button>
  </div>
</body>
</html>`)

	zhHTML := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangZh))
	if !strings.Contains(zhHTML, "window.__MGY_SIDECAR_PREFIX__") {
		t.Fatalf("expected sidecar prefix shim to be injected")
	}
	if !strings.Contains(zhHTML, "window.__MGY_SIDECAR_L10N__") {
		t.Fatalf("expected sidecar l10n script to be injected for zh")
	}
	for _, want := range []string{"概览", "消息板", "成员", "关系图", "已完成任务", "刚刚发出消息", "正在等待", "匀速回放", "蜂巢"} {
		if !strings.Contains(zhHTML, want) {
			t.Fatalf("expected Swarm zh translation %q in injected sidecar script", want)
		}
	}

	enHTML := string(rewriteSidecarHTMLWithLang(sample, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangEn))
	if strings.Contains(enHTML, "window.__MGY_SIDECAR_L10N__") {
		t.Fatalf("expected en sidecar HTML not to inject l10n script")
	}

	// Self-localized usage-monitor sidecar must not be double-localized.
	umSample := []byte(`<!DOCTYPE html><html><head><title>Usage Monitor</title></head><body><div data-um-root="1"></div></body></html>`)
	umHTML := string(rewriteSidecarHTMLWithLang(umSample, "/gateway/sidecar-ui/usage-monitor/panel", i18n.LangZh))
	if strings.Contains(umHTML, "window.__MGY_SIDECAR_L10N__") {
		t.Fatalf("expected usage-monitor sidecar to be skipped from double localization")
	}
}

func TestHostI18nSyncLoadsLocalPackForSidecars(t *testing.T) {
	tmpHome := t.TempDir()
	packDir := filepath.Join(tmpHome, ".gemini", "antigravity", "sidecar_data", "usage-monitor", "panel", "data", "host-i18n", "packs")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	packJSON := `{
		"locale": "zh-CN",
		"version": "1.0.9",
		"base": {
			"exact": {
				"Overview": "总览视图",
				"Custom Host Label": "本机自定义译文",
				"unsafe_id": "不应替换"
			},
			"patterns": []
		},
		"modes": {
			"deep": {
				"exact": {
					"Even pacing": "匀速回放"
				},
				"patterns": []
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(packDir, "zh-CN.json"), []byte(packJSON), 0o644); err != nil {
		t.Fatalf("write pack: %v", err)
	}

	t.Setenv("HOME", tmpHome)
	hostI18nCacheMu.Lock()
	hostI18nCache = make(map[string]*cachedHostI18nPack)
	hostI18nCacheMu.Unlock()
	t.Cleanup(func() {
		hostI18nCacheMu.Lock()
		hostI18nCache = make(map[string]*cachedHostI18nPack)
		hostI18nCacheMu.Unlock()
	})

	// Swarm sidecar picks up synchronized wording from local host-i18n pack.
	swarmHTML := []byte(`<!DOCTYPE html><html><head><title>Swarm</title></head><body><div data-testid="swarm-board">Overview</div></body></html>`)
	zhSwarm := string(rewriteSidecarHTMLWithLang(swarmHTML, "/gateway/sidecar-ui/swarm/swarm_board", i18n.LangZh))
	if !strings.Contains(zhSwarm, "总览视图") {
		t.Fatalf("expected Swarm sidecar to pick up host-i18n synced Overview translation")
	}

	// Non-Swarm sidecar includes safe host-i18n entries and filters out snake_case identifiers.
	otherHTML := []byte(`<!DOCTYPE html><html><head><title>Tool</title></head><body><div>Custom Host Label</div></body></html>`)
	zhOther := string(rewriteSidecarHTMLWithLang(otherHTML, "/gateway/sidecar-ui/other/panel", i18n.LangZh))
	if !strings.Contains(zhOther, "本机自定义译文") {
		t.Fatalf("expected sidecar HTML to include safe host-i18n entry")
	}
	if strings.Contains(zhOther, "unsafe_id") {
		t.Fatalf("expected snake_case identifier to be filtered out from sidecar host-i18n sync")
	}
}
