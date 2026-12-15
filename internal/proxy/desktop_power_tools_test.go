package proxy

import (
	"os/exec"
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
		".mgy-acct-qrow {",
		"grid-template-columns: 4.4em minmax(80px, 1fr) 3.2em 12.5em 5.2em;",
		".mgy-acct-qtok {",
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
		"#mgy-main-fullscreen-btn,",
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
	// 12b. Portrait phone composer declutter: show compact "^ 34/50 v" turn counter (hide TOC icon & verbose label, keep #mgy-tb-outline clickable) and collapse context token pill to tap-for-details ring icon
	for _, needle := range []string{
		`class="mgy-ctx-ring-svg"`,
		`<span class="mgy-ctx-label">${esc(shortLabel)}</span>`,
		`btn.className = "no-focus-agent-input";`,
		`@media (max-width: 560px)`,
		`#mgy-tb-outline .mgy-tb-label-compact`,
		`<span class="mgy-tb-label-full">${esc(T.turnFmt(cur, total))}</span><span class="mgy-tb-label-compact">${esc(` + "`${cur}/${total}`" + `)}</span>`,
		`.surface-composer #mgy-titlebar-turn-group #mgy-tb-outline svg`,
		`.surface-composer #mgy-titlebar-turn-group #mgy-tb-outline .mgy-tb-label-full`,
		`.surface-composer #mgy-titlebar-turn-group #mgy-tb-outline .mgy-tb-label-compact`,
		`.surface-composer #mgy-titlebar-turn-group .mgy-tb-btn.icon-only`,
		`.surface-composer #mgy-composer-ctx-btn .mgy-ctx-label`,
		`.surface-composer #mgy-composer-ctx-btn .mgy-ctx-ring-svg`,
		`outlineBtn.style.display = hasTurns ? "" : "none";`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing portrait phone compact turn-counter / icon-only context guard: %q", needle)
		}
	}
	if strings.Contains(pt, "[data-testid=\"mobile-layout\"] #mgy-titlebar-turn-group,\n        .surface-composer #mgy-titlebar-turn-group {\n          display: none !important;") {
		t.Fatalf("desktop_power_tools.js must not hide #mgy-titlebar-turn-group on portrait phone")
	}
	if strings.Contains(pt, "[data-testid=\"mobile-layout\"] #mgy-titlebar-turn-group #mgy-tb-outline,\n        .surface-composer #mgy-titlebar-turn-group #mgy-tb-outline {\n          display: none !important;") {
		t.Fatalf("desktop_power_tools.js must not hide #mgy-tb-outline on portrait phone (must show compact cur/total counter)")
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
		`trEl.title =`,
	} {
		if strings.Contains(ai, forbidden) {
			t.Fatalf("desktop_ai_assist.js must not set native .title: %q", forbidden)
		}
	}

	// 14b. Slash command / skill visual-only description translation option & overlay contract
	for _, needle := range []string{
		`slashCommandTranslateEnabled`,
		`["slashCommandTranslateEnabled", L.tSlash, L.tSlashSub]`,
		`installPassiveSlashFetchTap()`,
		`function scanSlashCommandMenus(nearView)`,
		`function restoreSlashDescOverlays()`,
		`data-mgy-slash-tr`,
		`desktop.slash_menu`,
		`slash_desc`,
		`SLASH_DESC_MAX_BATCH_CHARS`,
		`isSelfOnlyChildListMutation`,
		`slashInFlightRescan`,
		`c.translatedLang`,
	} {
		if !strings.Contains(ai, needle) {
			t.Fatalf("desktop_ai_assist.js missing slash description translation contract: %q", needle)
		}
	}
	if strings.Contains(ai, "mutatingSlashOverlay") {
		t.Fatalf("desktop_ai_assist.js must not rely on dead synchronous mutatingSlashOverlay flag")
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

	// 16. Turn navigator maps user-message wrappers to turnOutline, uses load-older-messages-button, cancels concurrent jumps, re-anchors on scrollHeight shifts,
	//     and styles jump highlight with translucent accent wash, dashed outline, and global corner radius (--agy-radius-card)
	for _, required := range []string{
		`function collectDomTurns(host, outline, totalHint)`,
		`function cancelActiveJumpReanchor()`,
		`function highlightTurnElement(targetEl)`,
		`.mgy-turn-jump-highlight {`,
		`border-radius: var(--agy-radius-card, 19px) !important;`,
		`background-color: var(--mgy-accent-soft, rgba(15, 118, 110, 0.09)) !important;`,
		`1.5px dashed`,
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
	if strings.Contains(pt, `targetEl.style.boxShadow = "0 0 0 1.5px var(--mgy-accent, #0f766e)"`) {
		t.Fatalf("desktop_power_tools.js must not use legacy solid sharp-corner boxShadow for turn-jump highlight")
	}
	for _, forbidden := range []string{
		`function maybeFetchChapters()`,
		`data-ch-toggle`,
		`.mgy-ol-ch-btn`,
		`ICONS.arrowDown : ICONS.down`,
		`data-sug-edit`,
		`.mgy-sug-edit`,
		`fillComposerText(s, true)`,
	} {
		if strings.Contains(pt, forbidden) {
			t.Fatalf("desktop_power_tools.js must not reintroduce forbidden UI/behavior: %q", forbidden)
		}
	}

	// Suggested reply chips: single click inserts into composer without submitting, return icon sits on the right
	sugStart := strings.Index(pt, "function renderNextPromptBar()")
	sugEnd := strings.Index(pt, "function syncConversationWidgets()")
	if sugStart < 0 || sugEnd <= sugStart {
		t.Fatalf("desktop_power_tools.js missing renderNextPromptBar()")
	}
	sugBlock := pt[sugStart:sugEnd]
	textIdx := strings.Index(sugBlock, "${esc(s)}</span>")
	replyIdx := strings.Index(sugBlock, "${ICONS.reply}")
	if textIdx < 0 || replyIdx < 0 || replyIdx < textIdx {
		t.Fatalf("desktop_power_tools.js must render return icon to the right of suggested reply text")
	}
	if !strings.Contains(sugBlock, "fillComposerText(s, false)") {
		t.Fatalf("desktop_power_tools.js must insert suggested reply into composer without auto-sending")
	}

	// AnGe-Gravity settings (task retention + global corner radius) live inside Unified Control Center
	for _, required := range []string{
		`id: "appearance"`,
		`label: pick("外观与任务"`,
		`id="mgy-sc-ange-mount"`,
		`window.__mgyMountAngeSettingsTab`,
		`window.__mgyUnmountAngeSettingsTab`,
	} {
		if !strings.Contains(pt, required) {
			t.Fatalf("desktop_power_tools.js missing Unified Control Center AnGe-Gravity settings tab requirement: %q", required)
		}
	}

	// 17. Main conversation pane fullscreen toggle (#mgy-main-fullscreen-btn) mounts before overflow menu in pane-titlebar-toolbar,
	//     mirrors native data-side-panel-maximized full-viewport inset card behavior, and collapses composer to floating pill (click to expand)
	for _, required := range []string{
		`fullscreen: ` + "`<svg width=\"18\" height=\"18\"",
		`fullscreenExit: ` + "`<svg width=\"18\" height=\"18\"",
		`maximizePane: "最大化面板"`,
		`restorePane: "恢复面板"`,
		`askAnything: "输入任意内容"`,
		`workingStatus: "工作中..."`,
		`#mgy-main-fullscreen-btn {`,
		`padding: 8px !important;`,
		`class="mgy-fc-status is-live"`,
		`class="mgy-fc-sep"`,
		`html[data-mgy-main-maximized="1"] .agy-inset-shell > .absolute.left-0.top-0,`,
		`html[data-mgy-main-maximized="1"] .agy-inset-shell > [data-testid="sidebar-split"] > :first-child,`,
		`html[data-mgy-main-maximized="1"] .agy-inset-shell [data-testid="aux-pane-split"] > :last-child,`,
		`html[data-mgy-main-maximized="1"] .agy-inset-shell > .absolute.right-0 [data-testid="toggle-maximize-pane"],`,
		`html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body] {`,
		`html[data-mgy-main-maximized="1"][data-mgy-main-composer="collapsed"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] [data-testid="autoscroll-viewport"] > div`,
		`html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] [data-testid="autoscroll-viewport"] > div`,
		`function syncMainComposerSafeBottom(keepAtBottom)`,
		`html[data-mgy-main-maximized="1"][data-mgy-main-composer="collapsed"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] > div:has([data-testid="agent-input-box"])`,
		`html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] > div:has([data-testid="agent-input-box"])`,
		`#mgy-main-floating-composer-host {`,
		`#mgy-main-floating-pill {`,
		`function findMainTitlebarActionRow()`,
		`function setMainPaneMaximized(nextActive)`,
		`function setMainComposerExpanded(nextExpanded, opts)`,
		`function renderMainFloatingComposerPill()`,
		`[data-testid="input-cancel-button"]`,
		`[data-testid="live-status-row"], [data-testid="idle-status-text"]`,
		`sidebarStatusState.trajectories.get(cid)`,
		`sessionState.hasRunningTasks`,
		`sessionState.hasRunningSubagents`,
		`function renderMainFullscreenButton()`,
		`document.documentElement.setAttribute("data-mgy-main-maximized", "1");`,
		`document.documentElement.setAttribute("data-mgy-main-composer", "collapsed");`,
		`document.documentElement.removeAttribute("data-mgy-main-maximized");`,
		`document.documentElement.removeAttribute("data-mgy-main-composer");`,
		`btn.setAttribute("data-testid", "mgy-toggle-maximize-main-pane");`,
	} {
		if !strings.Contains(pt, required) {
			t.Fatalf("desktop_power_tools.js missing main pane fullscreen / floating composer requirement: %q", required)
		}
	}
	if strings.Contains(pt, "0 0 0 4px var(--onyx-frame") || strings.Contains(pt, "0 0 0 5px rgb(") {
		t.Fatalf("desktop_power_tools.js must not render double-bezel outer frame rings on floating composer")
	}
}

func TestDesktopAIAssistSlashOverlayBehavior(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	const marker = `  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }`
	if !strings.Contains(desktopAIAssistScriptRaw, marker) {
		t.Fatalf("desktop_ai_assist.js boot marker not found")
	}
	instrumented := strings.Replace(desktopAIAssistScriptRaw, marker, `
  globalThis.__SLASH_TEST__ = {
    state,
    ingestSlashPayload,
    ensureSlashCatalog,
    scanSlashCommandMenus,
    reconcileSlashOverlays,
    restoreSlashDescOverlays,
    flushSlashDescQueue,
    queueSlashDescOverlay,
    applySlashDescOverlay,
    getCacheKey,
    effectiveTargetLang,
    start
  };
`, 1)

	harness := `
const assert = require("assert");

class FakeNode {
  constructor(nodeType, tagName = "") {
    this.nodeType = nodeType;
    this.tagName = tagName.toUpperCase();
    this.parentNode = null;
    this.childNodes = [];
    this.attrs = new Map();
    this.style = { display: "", cssText: "" };
    this.className = "";
    this.id = "";
    this.nodeValue = "";
  }
  get parentElement() { return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null; }
  get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
  get nextSibling() {
    if (!this.parentNode) return null;
    const idx = this.parentNode.childNodes.indexOf(this);
    return idx >= 0 && idx + 1 < this.parentNode.childNodes.length ? this.parentNode.childNodes[idx + 1] : null;
  }
  get isConnected() {
    let cur = this;
    while (cur) {
      if (cur === docRoot) return true;
      cur = cur.parentNode;
    }
    return false;
  }
  get textContent() {
    if (this.nodeType === 3) return this.nodeValue;
    return this.childNodes.map((c) => c.textContent).join("");
  }
  set textContent(v) {
    if (this.nodeType === 3) { this.nodeValue = String(v); return; }
    this.childNodes = [];
    if (v !== "" && v !== null && v !== undefined) {
      const t = new FakeNode(3);
      t.nodeValue = String(v);
      t.parentNode = this;
      this.childNodes.push(t);
    }
  }
  setAttribute(k, v) {
    this.attrs.set(k, String(v));
    if (k === "id") this.id = String(v);
  }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  removeAttribute(k) { this.attrs.delete(k); }
  appendChild(ch) {
    if (ch.parentNode) ch.remove();
    ch.parentNode = this;
    this.childNodes.push(ch);
    notifyObservers({ type: "childList", target: this, addedNodes: [ch], removedNodes: [] });
    return ch;
  }
  insertBefore(ch, ref) {
    if (ch.parentNode) ch.remove();
    ch.parentNode = this;
    const idx = ref ? this.childNodes.indexOf(ref) : -1;
    if (idx >= 0) this.childNodes.splice(idx, 0, ch);
    else this.childNodes.push(ch);
    notifyObservers({ type: "childList", target: this, addedNodes: [ch], removedNodes: [] });
    return ch;
  }
  remove() {
    if (!this.parentNode) return;
    const p = this.parentNode;
    const idx = p.childNodes.indexOf(this);
    if (idx >= 0) p.childNodes.splice(idx, 1);
    this.parentNode = null;
    notifyObservers({ type: "childList", target: p, addedNodes: [], removedNodes: [this] });
  }
  matches(sel) {
    return sel.split(",").map((s) => s.trim()).some((part) => {
      if (!part) return false;
      const attrRe = /^\[([a-zA-Z0-9_-]+)(?:="([^"]*)")?\]$/;
      const m = part.match(attrRe);
      if (m) {
        const val = this.getAttribute(m[1]);
        return m[2] === undefined ? val !== null : val === m[2];
      }
      return this.tagName === part.toUpperCase();
    });
  }
  closest(sel) {
    let cur = this;
    while (cur && cur.nodeType === 1) {
      if (cur.matches(sel)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (n) => {
      for (const ch of n.children) {
        if (ch.matches(sel)) out.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  getBoundingClientRect() { return { width: 420, height: 120, top: 100, left: 100, bottom: 220, right: 520 }; }
  addEventListener() {}
  contains(other) {
    let cur = other;
    while (cur) { if (cur === this) return true; cur = cur.parentNode; }
    return false;
  }
}

const observers = [];
const queuedMutations = [];
function notifyObservers(rec) { queuedMutations.push(rec); }
function flushObservers() {
  const batch = queuedMutations.splice(0, queuedMutations.length);
  if (!batch.length) return;
  for (const obs of observers) {
    if (obs.active) obs.cb(batch);
  }
}

const docRoot = new FakeNode(1, "html");
const body = new FakeNode(1, "body");
const head = new FakeNode(1, "head");
docRoot.appendChild(head);
docRoot.appendChild(body);
queuedMutations.length = 0;

const fetchCalls = [];
let pendingResolve = null;
global.fetch = (url, init) => {
  fetchCalls.push({ url: String(url), init });
  if (String(url).startsWith("/gateway/slash-commands")) {
    return Promise.resolve({
      ok: true,
      headers: { get: () => "application/json" },
      json: () => Promise.resolve({
        commands: [
          { name: "modern-web-guidance", description: "Covers modern animations, parallax/reveals, forms, validation, and accessibility.", translatedDescription: "涵盖现代动画、视差展示、表单校验与无障碍能力。", translatedLang: "zh-Hans" },
          { name: "wrong-lang-cmd", description: "Should ignore Japanese translation when zh-Hans is active.", translatedDescription: "日本語訳を無視する", translatedLang: "ja" }
        ]
      })
    });
  }
  if (String(url).startsWith("/gateway/ai-assist/translate")) {
    const bodyObj = JSON.parse(init.body);
    if (bodyObj.items.some((i) => i.text.includes("HOLD_IN_FLIGHT"))) {
      return new Promise((resolve) => {
        pendingResolve = () => resolve({
          ok: true,
          json: () => Promise.resolve({
            translations: Object.fromEntries(bodyObj.items.map((it) => [it.id, "在途译文结果"]))
          })
        });
      });
    }
    return Promise.resolve({
      ok: true,
      json: () => Promise.resolve({
        translations: Object.fromEntries(bodyObj.items.map((it) => [it.id, "译:" + it.id]))
      })
    });
  }
  return Promise.resolve({ ok: true, json: () => Promise.resolve({ available: true, prefs: { slashCommandTranslateEnabled: true, titleTranslateLang: "zh-Hans" } }) });
};

global.window = global;
global.__MGY_DESKTOP_LANG__ = "zh";
global.location = { pathname: "/c/test-1", href: "http://127.0.0.1/" };
global.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
global.navigator = { language: "zh-CN" };
global.getComputedStyle = () => ({ display: "flex" });
global.requestAnimationFrame = (fn) => setTimeout(fn, 0);
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; this.active = false; observers.push(this); }
  observe() { this.active = true; }
  disconnect() { this.active = false; }
};
global.document = {
  readyState: "complete",
  visibilityState: "visible",
  documentElement: docRoot,
  head,
  body,
  createElement: (tag) => new FakeNode(1, tag),
  getElementById: (id) => docRoot.querySelectorAll("*").find((n) => n.id === id) || null,
  querySelector: (sel) => docRoot.querySelector(sel),
  querySelectorAll: (sel) => docRoot.querySelectorAll(sel),
  addEventListener: () => {}
};
global.addEventListener = () => {};

` + instrumented + `

(async () => {
  const T = globalThis.__SLASH_TEST__;
  T.state.loaded = true;
  T.state.available = true;
  T.state.prefs.slashCommandTranslateEnabled = true;
  T.state.prefs.titleTranslateLang = "zh-Hans";

  // 1. Catalog hydration uses ?targetLang=zh-Hans, stores plain string in slashCatalog, and rejects mismatched translatedLang.
  T.ensureSlashCatalog();
  await new Promise((r) => setTimeout(r, 10));
  assert.ok(
    fetchCalls.some((c) => c.url === "/gateway/slash-commands?targetLang=zh-Hans"),
    "expected /gateway/slash-commands?targetLang=zh-Hans fetch, got: " + JSON.stringify(fetchCalls.map((c) => c.url))
  );
  assert.strictEqual(typeof T.state.slashCatalog.get("modern-web-guidance"), "string");
  assert.strictEqual(
    T.state.cache.get(T.getCacheKey("slash_desc", "zh-Hans", "Covers modern animations, parallax/reveals, forms, validation, and accessibility.")),
    "涵盖现代动画、视差展示、表单校验与无障碍能力。"
  );
  assert.strictEqual(
    T.state.cache.has(T.getCacheKey("slash_desc", "zh-Hans", "Should ignore Japanese translation when zh-Hans is active.")),
    false,
    "mismatched translatedLang must not poison state.cache"
  );

  // 2. Truncated snippet ("...en animations...") resolves full description from slashCatalog & renders sibling overlay without native .title.
  const listbox = new FakeNode(1, "div");
  listbox.setAttribute("role", "listbox");
  const row1 = new FakeNode(1, "div");
  row1.setAttribute("role", "option");
  const name1 = new FakeNode(1, "span");
  name1.textContent = "modern-web-guidance";
  const desc1 = new FakeNode(1, "span");
  desc1.className = "truncate text-muted";
  desc1.textContent = "...en animations, parallax/reveals...";
  row1.appendChild(name1);
  row1.appendChild(desc1);
  listbox.appendChild(row1);
  body.appendChild(listbox);
  queuedMutations.length = 0;

  T.scanSlashCommandMenus(() => true);
  assert.strictEqual(desc1.style.display, "none");
  assert.strictEqual(desc1.getAttribute("data-mgy-slash-orig"), "1");
  const tr1 = desc1.nextSibling;
  assert.ok(tr1 && tr1.getAttribute("data-mgy-slash-tr") === "1");
  assert.strictEqual(tr1.textContent, "涵盖现代动画、视差展示、表单校验与无障碍能力。");
  assert.strictEqual(tr1.title, undefined, "overlay must not set native .title");
  assert.ok(tr1.getAttribute("data-mgy-tip").includes("Covers modern animations"));

  // 2b. Verify MutationObserver childList record produced by inserting tr1 is exclusively a self AI-UI overlay node
  // so translationObs ignores it without self-triggering a re-scan loop.
  assert.ok(queuedMutations.length > 0, "expected childList mutation on overlay insert");
  for (const m of queuedMutations) {
    assert.strictEqual(m.type, "childList");
    for (const n of m.addedNodes) {
      assert.strictEqual(n.getAttribute("data-mgy-ai-ui"), "1");
      assert.strictEqual(n.getAttribute("data-mgy-slash-tr"), "1");
    }
  }
  // Start observers and verify flushing self-only childList mutations does NOT invoke scheduleDomScan/fetch.
  const fetchCountBeforeObs = fetchCalls.length;
  const origSetTimeout = global.setTimeout;
  let scheduledTimersDuringSelfMut = 0;
  T.start();
  await new Promise((r) => origSetTimeout(r, 15));
  queuedMutations.length = 0;
  // Re-apply / restore emits only data-mgy-ai-ui="1" childList records.
  T.restoreSlashDescOverlays();
  global.setTimeout = (fn, ms) => { scheduledTimersDuringSelfMut++; return origSetTimeout(fn, ms); };
  flushObservers();
  global.setTimeout = origSetTimeout;
  assert.strictEqual(scheduledTimersDuringSelfMut, 0, "self-only slash overlay childList mutations must not trigger MutationObserver re-scans");
  assert.strictEqual(fetchCalls.length >= fetchCountBeforeObs, true);

  // Re-apply overlay on row1 for recycling check.
  T.scanSlashCommandMenus(() => true);
  assert.strictEqual(desc1.style.display, "none");

  // 3. React DOM recycling into an unmatched/short row restores original descEl and removes stale overlay cleanly.
  desc1.textContent = "short";
  T.reconcileSlashOverlays();
  assert.strictEqual(desc1.style.display, "");
  assert.strictEqual(desc1.getAttribute("data-mgy-slash-orig"), null);
  assert.strictEqual(desc1.nextSibling, null);

  // 4. Stale async overwrite protection & in-flight reopen recovery.
  const row2 = new FakeNode(1, "div");
  row2.setAttribute("role", "option");
  const name2 = new FakeNode(1, "span");
  name2.textContent = "plan";
  const desc2 = new FakeNode(1, "span");
  desc2.textContent = "HOLD_IN_FLIGHT original command description text.";
  row2.appendChild(name2);
  row2.appendChild(desc2);
  listbox.appendChild(row2);

  T.queueSlashDescOverlay(desc2, "plan", "HOLD_IN_FLIGHT original command description text.");
  T.flushSlashDescQueue();

  // Simulate React recycling desc2 while request is in flight + a reopened row hitting inFlight dedup.
  desc2.textContent = "Recycled into a completely different row text.";
  const reopenedDesc = new FakeNode(1, "span");
  reopenedDesc.textContent = "HOLD_IN_FLIGHT original command description text.";
  listbox.appendChild(reopenedDesc);
  T.queueSlashDescOverlay(reopenedDesc, "plan", "HOLD_IN_FLIGHT original command description text.");
  assert.strictEqual(T.state.slashInFlightRescan.size, 1, "reopened row hitting inFlight must register rescan");

  pendingResolve();
  await new Promise((r) => setTimeout(r, 15));
  assert.strictEqual(desc2.style.display, "", "stale recycled desc2 must NOT be hidden by old async response");
  assert.strictEqual(desc2.nextSibling, null, "stale recycled desc2 must NOT get old overlay");
  assert.strictEqual(T.state.slashInFlightRescan.size, 0, "inFlight rescan set must clear after resolution");

  // 5. Character budget (6500 chars) chunks 20 x 500-char descriptions instead of one oversized request.
  const translateCallsBefore = fetchCalls.filter((c) => c.url.startsWith("/gateway/ai-assist/translate")).length;
  for (let i = 0; i < 20; i++) {
    const d = new FakeNode(1, "span");
    const txt = "Skill description " + i + " " + "x".repeat(480);
    d.textContent = txt;
    listbox.appendChild(d);
    T.queueSlashDescOverlay(d, "skill-" + i, txt);
  }
  T.flushSlashDescQueue();
  await new Promise((r) => setTimeout(r, 200));
  const translateCallsAfter = fetchCalls.filter((c) => c.url.startsWith("/gateway/ai-assist/translate")).slice(translateCallsBefore);
  assert.ok(translateCallsAfter.length >= 2, "expected 20x500-char items to split into >= 2 budgeted batches, got " + translateCallsAfter.length);
  for (const c of translateCallsAfter) {
    const parsed = JSON.parse(c.init.body);
    const totalChars = parsed.items.reduce((acc, it) => acc + it.text.length, 0);
    assert.ok(totalChars <= 6500, "each Desktop batch must stay <= 6500 chars, got " + totalChars);
    assert.ok(parsed.items.length <= 16, "each Desktop batch must stay <= 16 items, got " + parsed.items.length);
  }

  // 6. Toggling OFF / restoreSlashDescOverlays cleans up all overlays immediately.
  T.restoreSlashDescOverlays();
  assert.strictEqual(docRoot.querySelectorAll('[data-mgy-slash-tr="1"]').length, 0);
  assert.strictEqual(docRoot.querySelectorAll('[data-mgy-slash-orig="1"]').length, 0);

  console.log("SLASH_OVERLAY_BEHAVIOR_OK");
  process.exit(0);
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("desktop_ai_assist.js slash overlay behavioral test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "SLASH_OVERLAY_BEHAVIOR_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

func TestV240_DesktopUIWarmPrecisionAndGlobalRadius(t *testing.T) {
	pt := desktopPowerToolsScriptRaw
	tasks := desktopTasksTabJS(i18n.LangZh)

	for _, needle := range []string{
		`id: "memories"`,
		`id: "projects_archive"`,
		`id: "remote_agents"`,
		`id: "remote_plugins"`,
		`function renderModelAvailabilitiesRow(acc)`,
		`function triggerPromptCachePing(isAuto)`,
		`function renderV240MemoriesTabHtml(pick)`,
		`function renderV240ProjectsArchiveTabHtml(pick)`,
		`function renderV240RemoteAgentsTabHtml(pick)`,
		`function renderV240RemotePluginsTabHtml(pick)`,
		`/gateway/prompt-cache/ping`,
		`/gateway/projects/archive`,
		`/gateway/remote-agents`,
		`/gateway/remote-plugins`,
		`expectedEtag`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing 2.40.0 UI feature: %q", needle)
		}
	}

	for _, sel := range []string{
		"#mgy-ctx-popover .mgy-ctx-cache-card,",
		"#mgy-ctx-popover .mgy-ctx-cache-btn,",
		"#mgy-pt-modal .mgy-v240-split,",
		"#mgy-pt-modal .mgy-v240-seg-group,",
		"#mgy-pt-modal .mgy-v240-input,",
		"#mgy-pt-modal .mgy-v240-textarea,",
	} {
		if !strings.Contains(tasks, sel) {
			t.Fatalf("desktop_tasks_tab_script.go missing 2.40.0 global corner radius selector: %q", sel)
		}
	}
}

func TestAboutTab_EcosystemOrderAndAutoUpdateControls(t *testing.T) {
	pt := desktopPowerToolsScriptRaw

	for _, needle := range []string{
		`id: "about"`,
		`function renderAboutTabHtml()`,
		`function bindAboutTabEvents(bodyEl, modal)`,
		`function triggerGatewaySelfUpdate()`,
		`function triggerAndroidNativeUpdate()`,
		`window.__AGY_ANDROID_UPDATE_EVENT__`,
		`window.__AGY_NATIVE_START_APP_UPDATE__`,
		`https://github.com/liandu2024/AnGe-Antigravity`,
		`https://www.youtube.com/@Ange-Digital-Life`,
		`https://t.me/angeworld2024`,
		`https://blog.angeworld.cc/market`,
		`https://panel.angeworld.cc`,
		`https://ai.opendoor.sbs`,
		`https://downman.sbs`,
		`https://topip.sbs`,
		`/icons/eco/market.svg?v=1`,
		`/icons/eco/panel.svg?v=1`,
		`/icons/eco/opendoor.svg?v=1`,
		`/icons/eco/downman.svg?v=1`,
		`/icons/eco/topip.svg?v=1`,
		`/gateway/self/update?refresh=1`,
		`/gateway/self/update/apply`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing About tab / auto-update item: %q", needle)
		}
	}

	// Verify 安格超市 (market) appears BEFORE AnGe-Panel in renderAboutTabHtml (spotlight first).
	fnStart := strings.Index(pt, "function renderAboutTabHtml()")
	if fnStart < 0 {
		t.Fatalf("renderAboutTabHtml not found")
	}
	aboutBody := pt[fnStart:]
	marketIdx := strings.Index(aboutBody, `class="mgy-ab-spotlight" href="https://blog.angeworld.cc/market"`)
	panelCardIdx := strings.Index(aboutBody, `class="mgy-ab-eco-grid"`)
	if marketIdx < 0 || panelCardIdx < 0 || marketIdx >= panelCardIdx {
		t.Fatalf("expected AnGe Market spotlight card to appear before the 2x2 eco grid (marketIdx=%d, gridIdx=%d)", marketIdx, panelCardIdx)
	}
}
