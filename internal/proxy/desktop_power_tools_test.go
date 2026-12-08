package proxy

import (
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestDesktopControlCenterIconTooltipRadiusAndFontScale(t *testing.T) {
	pt := desktopPowerToolsScriptRaw
	ai := desktopAIAssistScriptRaw
	tasks := desktopTasksTabJS(i18n.LangZh)

	// 1. Sidebar quota header button uses gear/settings icon & custom global-radius tooltip (no native title)
	if !strings.Contains(pt, "ckBtn.innerHTML = ICONS.settings;") {
		t.Fatalf("expected #mgy-desktop-cockpit-btn to render ICONS.settings gear icon")
	}
	if strings.Contains(pt, "ckBtn.innerHTML = ICONS.chart") {
		t.Fatalf("unexpected legacy chart icon on #mgy-desktop-cockpit-btn")
	}
	if strings.Contains(pt, "ckBtn.title =") {
		t.Fatalf("expected #mgy-desktop-cockpit-btn to avoid native browser title tooltip")
	}
	if !strings.Contains(pt, `ckBtn.setAttribute("data-mgy-tip", T.cockpitTitle)`) {
		t.Fatalf("expected #mgy-desktop-cockpit-btn to use data-mgy-tip custom tooltip")
	}

	// 2. Custom global-radius tooltip style & runtime
	for _, needle := range []string{
		"#mgy-global-tooltip {",
		"border-radius: var(--agy-radius-field, 18px);",
		"font-size: var(--mgy-fs-sm);",
		"function installGlobalTooltip()",
		"installGlobalTooltip();",
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing custom tooltip requirement: %q", needle)
		}
	}

	// 3. Unified settings center (#mgy-pt-modal): global radius + system font scale + custom select popover
	for _, needle := range []string{
		"--mgy-fs-sm: var(--text-sm,",
		"--mgy-fs-base: var(--text-base,",
		"width: min(calc(920px * var(--app-font-scale, 1)), 94vw);",
		"border-radius: var(--agy-radius-panel, 21px);",
		"#mgy-sc-select-popover {",
		"function enhanceCustomSelects(root)",
		"window.__mgyEnhanceCustomSelects = enhanceCustomSelects;",
		"enhanceCustomSelects(bodyEl);",
		"function ensureCornerRadiusVars()",
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing settings center radius/font-scale requirement: %q", needle)
		}
	}
	if strings.Contains(pt, ".mgy-sc-nav-indicator::before") {
		t.Fatalf("unexpected straight left indicator bar .mgy-sc-nav-indicator::before clipping corner radius")
	}
	if strings.Contains(pt, ".mgy-sc-card-accent::before") {
		t.Fatalf("unexpected straight left border bar .mgy-sc-card-accent::before clipping corner radius")
	}

	// 4. Embedded AI Assist tab & quota card follow system font scale and custom tooltip / custom select
	for _, needle := range []string{
		"var(--app-font-scale, 1)",
		"data-mgy-tip",
		"window.__mgyEnhanceCustomSelects",
	} {
		if !strings.Contains(ai, needle) {
			t.Fatalf("desktop_ai_assist.js missing requirement: %q", needle)
		}
	}

	// 5. Global corner radius stylesheet covers tooltip, custom select popover, context/outline/drafts popovers, and settings modal
	for _, needle := range []string{
		"#mgy-global-tooltip,",
		"#mgy-sc-select-popover,",
		"#mgy-pt-modal,",
		"#mgy-pt-modal .mgy-sc-card,",
		"#mgy-pt-modal .mgy-sc-select-trigger,",
		"#mgy-composer-ctx-btn,",
		".mgy-tb-btn,",
		"#mgy-outline-popover .mgy-ol-filter-input,",
		"#mgy-ctx-popover .mgy-ctx-metrics-card,",
		"#mgy-ctx-popover .mgy-ctx-step-btn,",
		"#mgy-ctx-popover .mgy-ctx-compact-btn,",
		"#mgy-drafts-popover {",
		"#mgy-drafts-popover .mgy-dr-card,",
		"#mgy-drafts-inbox-btn,",
	} {
		if !strings.Contains(tasks, needle) {
			t.Fatalf("desktop_tasks_tab_script.go global radius stylesheet missing selector: %q", needle)
		}
	}

	// 6. All floating popovers & overlays hide scrollbars, remove fixed height caps, and scale width/font with system font scale
	for _, needle := range []string{
		"width: min(calc(412px * var(--app-font-scale, 1)), calc(100vw - 16px));",
		"width: min(calc(380px * var(--app-font-scale, 1)), calc(100vw - 16px));",
		"#mgy-ctx-popover::-webkit-scrollbar {",
		"#mgy-outline-popover [data-ol-list]::-webkit-scrollbar,",
		"scrollbar-width: none;",
		".mgy-ctx-metrics-card {",
		"const maxH = Math.max(240, Math.floor(r.top - 16));",
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing popover layout/radius/font-scale requirement: %q", needle)
		}
	}
	if strings.Contains(pt, "maxH = Math.min(560,") {
		t.Fatalf("unexpected hardcoded 560px maxHeight cap on #mgy-ctx-popover")
	}
	if strings.Contains(pt, "scrollbar-width: thin") {
		t.Fatalf("unexpected visible thin scrollbar rule remaining in desktop_power_tools.js")
	}

	// 7. Cross-device drafts popover also hides scrollbars, inherits system font scale, and uses custom tooltips
	dr := desktopDraftsSyncScriptRaw
	for _, needle := range []string{
		"width: min(calc(396px * var(--app-font-scale, 1)), calc(100vw - 16px));",
		".mgy-dr-pop-list::-webkit-scrollbar {",
		"scrollbar-width: none;",
		"data-mgy-tip=",
	} {
		if !strings.Contains(dr, needle) {
			t.Fatalf("desktop_drafts_sync.js missing requirement: %q", needle)
		}
	}

	// 8. Floating in-app toast cards remain disabled
	if !strings.Contains(pt, "#mgy-toast-stack,\n      .mgy-notif-toast {\n        display: none !important;\n      }") {
		t.Fatalf("expected #mgy-toast-stack / .mgy-notif-toast to remain hidden")
	}

	// 9. User-facing brand text & logo use AnGe-Gravity across desktop control center & AI assist
	for _, needle := range []string{
		`<div class="mgy-sc-brand-title">AnGe-Gravity</div>`,
		`<img class="mgy-sc-brand-logo" src="/icons/icon.svg?v=6" alt="AnGe-Gravity" />`,
		`cockpitTitle: "AnGe-Gravity 统一设置中心"`,
		`function renderFileLimitsCardHtml()`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing AnGe-Gravity branding/logo: %q", needle)
		}
	}
	if strings.Contains(pt, `<div class="mgy-sc-brand-title">Multigravity</div>`) {
		t.Fatalf("unexpected legacy Multigravity brand title in desktop_power_tools.js")
	}
	if strings.Contains(pt, `cx="5.2" cy="5.2" r="1.7"`) {
		t.Fatalf("unexpected legacy 4-dot brandMark in desktop_power_tools.js")
	}
	if !strings.Contains(pt, `M 256.00 275.00`) {
		t.Fatalf("desktop_power_tools.js brandMark missing AnGe-Gravity double-arch SVG path")
	}
	if !strings.Contains(ai, `"AnGe-Gravity 设置中心"`) || strings.Contains(ai, `"Multigravity 设置中心"`) {
		t.Fatalf("desktop_ai_assist.js must use AnGe-Gravity branding")
	}

	// 10. Desktop collapsed quota dock displays remaining-reset ratios (X/5h & Y/7d) with aligned columns
	for _, needle := range []string{
		`function formatCompactWindowRatio(bucket, isFiveH, isWeekly)`,
		`grid-template-columns: minmax(0, 1fr) 5.5em 5.5em;`,
		`const firstUnit = formatCompactWindowRatio(firstBucket, !!fiveH, false);`,
		`const secondUnit = formatCompactWindowRatio(secondBucket, false, !!weekly);`,
		`.mgy-ai-row > .mgy-ai-label { flex:0 0 auto;white-space:nowrap; }`,
	} {
		if !strings.Contains(ai, needle) {
			t.Fatalf("desktop_ai_assist.js missing compact quota or inline select layout guard: %q", needle)
		}
	}

	// 11. Inline selects inside .mgy-ai-row preserve explicit width and never crush left labels; modal scrollbars stay hidden with !important
	for _, needle := range []string{
		`.mgy-ai-row > .mgy-sc-select-trigger {`,
		`const inlineWidth = String(sel.style && sel.style.width || "").trim();`,
		`scrollbar-width: none !important;`,
		`#mgy-pt-modal .mgy-sc-body::-webkit-scrollbar,`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing inline select / scrollbar guard: %q", needle)
		}
	}

	// 12. Desktop turn navigation mounts right-aligned inside composer context bar, keeps both arrows visible/disabled on single-turn chats, and opens outline popover upward
	for _, needle := range []string{
		`function findComposerContextBarHost()`,
		`#mgy-convo-context-bar, [data-mgy-context-bar="1"]`,
		`margin-left: auto;`,
		`host.appendChild(group);`,
		`const singleTurn = sessionState.totalTurns <= 1;`,
		`prevBtn.disabled = singleTurn || (cur <= 1 && sessionState.atTop);`,
		`nextBtn.disabled = singleTurn || onLast;`,
		`nextBtn.innerHTML = ICONS.down;`,
		`const openUpward = spaceAbove >= 220 || spaceAbove >= spaceBelow;`,
		`pop.setAttribute("data-mgy-pop-dir", "up");`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing composer context-bar turn nav guard: %q", needle)
		}
	}
	if strings.Contains(pt, `prevBtn.style.display = sessionState.totalTurns >= 2`) {
		t.Fatalf("desktop_power_tools.js must keep #mgy-tb-prev visible (disabled) on single-turn conversations")
	}
	if strings.Contains(pt, `nextBtn.style.display = (sessionState.totalTurns >= 2`) {
		t.Fatalf("desktop_power_tools.js must keep #mgy-tb-next visible (disabled) on single-turn conversations")
	}
	if strings.Contains(pt, `function findTitlebarActionRow()`) {
		t.Fatalf("desktop_power_tools.js must not mount turn nav back into pane-titlebar-toolbar")
	}
	if !strings.Contains(tasks, `#mgy-convo-context-bar:has(#mgy-titlebar-turn-group)`) {
		t.Fatalf("desktop_tasks_tab_script.go missing single-row nowrap guard when turn nav is mounted in context bar")
	}
	if !strings.Contains(tasks, `> .surface-composer-card:not(:first-child) > [data-testid='holiday-frost-overlay']`) {
		t.Fatalf("desktop_tasks_tab_script.go missing square top-corner guard for .surface-composer-card and holiday-frost-overlay")
	}

	// 13. Sidebar quota card & rows must not show hover tooltip popups ("点击展开模型剩余额度详情" / "该分组包含的模型：...")
	for _, forbidden := range []string{
		`card.setAttribute("data-mgy-tip", QL.expandTip)`,
		`qCompact.setAttribute("data-mgy-tip", QL.expandTip)`,
		`grpWrap.setAttribute("data-mgy-tip", g.description)`,
		`row.setAttribute("data-mgy-tip",`,
	} {
		if strings.Contains(ai, forbidden) {
			t.Fatalf("desktop_ai_assist.js must not attach hover tooltip on quota card/rows: %q", forbidden)
		}
	}

	// 14. Global zero-native-tooltip, redundant-tip suppression & global native <select> interception
	for _, needle := range []string{
		`function absorbNativeTitle(el)`,
		`function isRedundantTooltip(host, tipText)`,
		`function installGlobalNativeSelectInterceptor()`,
		`installGlobalNativeSelectInterceptor();`,
		`function installOverlayScrollbarGuard()`,
		`installOverlayScrollbarGuard();`,
		`select#mgy-desktop-conversation-order`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing global tooltip/select takeover guard: %q", needle)
		}
	}
	for _, forbidden := range []string{
		`btn.title = item.title;`,
		`ctxState.branchBtn.title = entry.branch;`,
		`titleEl.title = hostTitle;`,
		`copyBtn.title = proj.path;`,
	} {
		if strings.Contains(tasks, forbidden) {
			t.Fatalf("desktop_tasks_tab_script.go must not set native/redundant .title: %q", forbidden)
		}
	}
	for _, forbidden := range []string{
		`parent.title = orig;`,
		`blk.title = origPlainText;`,
		`trBody.title = L.peekTip;`,
	} {
		if strings.Contains(ai, forbidden) {
			t.Fatalf("desktop_ai_assist.js must not set native .title: %q", forbidden)
		}
	}

	// 15. Pruned Control Center: dead/fake-sync roaming tab, custom-build update card/dot, and duplicate native mounts stay removed
	for _, forbidden := range []string{
		`function renderRoamingTabHtml()`,
		`function renderSelfUpdateCardHtml()`,
		`data-ck-upd-dot`,
		`function mountInNativeNotificationsSettings()`,
		`function mountInNativeGeneralSettings()`,
		`groupByWorkspace`,
		`showRunningTasksExpanded`,
		`newChatLaunchpadEnabled`,
		`confirmBeforeStop`,
		`shareCardSkinId`,
		`showToolDetails`,
		`modelPickerQuotaWindow`,
		`mgy 网关版本更新`,
		`富摘要通知卡片`,
	} {
		if strings.Contains(pt, forbidden) {
			t.Fatalf("desktop_power_tools.js must not reintroduce dead setting/UI: %q", forbidden)
		}
	}
	for _, required := range []string{
		`function getOtherAccountsCount()`,
		`if (!as || !as.config || as.cockpit_installed === false) return "";`,
		`if (!otherAccountCount || otherAccountCount <= 0) return "";`,
		`data-fl-sel="maxPreviewMB"`,
		`data-fl-sel="maxDownloadMB"`,
		`bodyHtml = buildNotificationControlsHtml(true) + renderFileLimitsCardHtml();`,
	} {
		if !strings.Contains(pt, required) {
			t.Fatalf("desktop_power_tools.js missing pruned Control Center requirement: %q", required)
		}
	}

	// 16. Turn navigator maps user-message wrappers to turnOutline, uses load-older-messages-button, cancels concurrent jumps, and re-anchors on scrollHeight shifts
	for _, required := range []string{
		`function collectDomTurns(host, outline, totalHint)`,
		`function cancelActiveJumpReanchor()`,
		`[data-testid="load-older-messages-button"]`,
		`const reanchorIfShifted = (forceCorrect) => {`,
		`if (sessionState.jumpSeq !== mySeq) return;`,
		`sessionState.pinnedTurn = clampedTurn;`,
		`const centerActiveRow = () => {`,
		`const qNum = q.replace(/^#/, "");`,
	} {
		if !strings.Contains(pt, required) {
			t.Fatalf("desktop_power_tools.js missing stable turn-navigation guard: %q", required)
		}
	}
	for _, forbidden := range []string{
		`function maybeFetchChapters()`,
		`data-ch-toggle`,
		`.mgy-ol-ch-btn`,
		`ICONS.arrowDown : ICONS.down`,
	} {
		if strings.Contains(pt, forbidden) {
			t.Fatalf("desktop_power_tools.js must not reintroduce outline chapter grouping: %q", forbidden)
		}
	}
}
