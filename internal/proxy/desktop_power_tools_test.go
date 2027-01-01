package proxy

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestDesktopControlCenterIconTooltipRadiusAndFontScale(t *testing.T) {
	pt := desktopPowerToolsScriptRaw
	ai := desktopAIAssistScriptRaw
	tasks := desktopTasksTabJS(i18n.LangZh)

	// 1. All settings entries converge to bottom-left Settings button; redundant #mgy-desktop-cockpit-btn is removed
	if strings.Contains(pt, `ckBtn.id = "mgy-desktop-cockpit-btn"`) {
		t.Fatalf("desktop_power_tools.js must not mount redundant #mgy-desktop-cockpit-btn on quota card")
	}
	if !strings.Contains(pt, `const staleBtn = document.getElementById("mgy-desktop-cockpit-btn");`) {
		t.Fatalf("mountSidebarButtons must clean up any stale #mgy-desktop-cockpit-btn")
	}
	for _, needle := range []string{
		`data-sc-top-tab="gateway"`,
		`data-sc-top-tab="antigravity"`,
		`data-sc-top-tab="chatgpt"`,
		`data-ag-sub-mode="native"`,
		`data-ag-sub-mode="projects"`,
		`data-ag-sub-mode="enhanced"`,
		`data-native-float-mode="projects"`,
		`function syncNativeSidebarModeView(mode, opts)`,
		`--mgy-seg-bg: #1b2538;`,
		`--mgy-seg-active: #334563;`,
		`data-ag-acct-footer`,
		`function isNativeSettingsButton(el)`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing unified settings requirement: %q", needle)
		}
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
		"width: min(calc(980px * var(--app-font-scale, 1)), 94vw);",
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
	// Native project dropdowns follow AgySelect and use a thin scrollbar.
	// Check the actual popover rules independently of those dropdowns.
	for _, selector := range []string{"#mgy-ctx-popover", "#mgy-outline-popover [data-ol-list]", ".mgy-sc-body", ".mgy-sc-sidebar"} {
		rule := regexp.MustCompile(regexp.QuoteMeta(selector) + `(?:\s*,[^{}]*)?\s*\{[^{}]*scrollbar-width:\s*([\w-]+)`)
		matches := rule.FindAllStringSubmatch(pt, -1)
		if len(matches) == 0 {
			t.Errorf("missing scrollbar rule for %s", selector)
		}
		for _, match := range matches {
			if match[1] != "none" {
				t.Errorf("unexpected scrollbar-width %q for %s", match[1], selector)
			}
		}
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
		`<span class="mgy-sc-brand-title">`,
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
		`select.mgy-sc-select, select.mgy-ai-select`,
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

	// Suggested reply chips: delegate rendering to shared AgyNextPromptBar, insert into composer without auto-sending,
	// and never chain execCommand("insertText") with ClipboardEvent("paste") (which caused Lexical double-insertion).
	sugStart := strings.Index(pt, "function renderNextPromptBar()")
	sugEnd := strings.Index(pt, "function syncConversationWidgets()")
	if sugStart < 0 || sugEnd <= sugStart {
		t.Fatalf("desktop_power_tools.js missing renderNextPromptBar()")
	}
	sugBlock := pt[sugStart:sugEnd]
	if !strings.Contains(sugBlock, "window.AgyNextPromptBar.render") {
		t.Fatalf("desktop_power_tools.js renderNextPromptBar() must delegate to shared window.AgyNextPromptBar.render")
	}
	if !strings.Contains(sugBlock, "fillComposerText(s, false)") {
		t.Fatalf("desktop_power_tools.js must insert suggested reply into composer without auto-sending")
	}
	fillStart := strings.Index(pt, "function fillComposerText(")
	fillEnd := strings.Index(pt, "const sessionState = {")
	if fillStart < 0 || fillEnd <= fillStart {
		t.Fatalf("desktop_power_tools.js missing fillComposerText()")
	}
	fillBlock := pt[fillStart:fillEnd]
	if !strings.Contains(fillBlock, "AgyNextPromptBar.applyToContentEditable") {
		t.Fatalf("desktop_power_tools.js fillComposerText() must reuse shared AgyNextPromptBar.applyToContentEditable")
	}
	if strings.Contains(fillBlock, `new ClipboardEvent("paste"`) {
		t.Fatalf("desktop_power_tools.js fillComposerText() must not chain ClipboardEvent paste fallback after execCommand insertText")
	}

	// Appearance & Tasks moved out of Antigravity cockpit nav into unified AI Gateway Settings (/admin#appearance),
	// while openCockpitModal("appearance") forwards backward-compatibly to window.__mgyOpenGatewaySettings({ section: "appearance" }).
	navStart := strings.Index(pt, "function getCockpitNavMeta()")
	navEnd := strings.Index(pt, "function ensureCockpitShell(")
	if navStart < 0 || navEnd <= navStart {
		t.Fatalf("desktop_power_tools.js missing getCockpitNavMeta()")
	}
	navBlock := pt[navStart:navEnd]
	for _, removed := range []string{`id: "appearance"`, `id: "system"`, `id: "about"`} {
		if strings.Contains(navBlock, removed) {
			t.Fatalf("desktop_power_tools.js getCockpitNavMeta() must remove duplicate %s entry (migrated to unified Gateway Settings tab)", removed)
		}
	}
	for _, required := range []string{
		`function parseOpenCockpitRequest(arg)`,
		`appearance: "appearance"`,
		`system: "system"`,
		`about: "about"`,
		`topTab: "gateway"`,
	} {
		if !strings.Contains(pt, required) {
			t.Fatalf("desktop_power_tools.js missing unified gateway subTab routing: %q", required)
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
		`about: "about"`,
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

func TestDesktopSmoothnessOptimizations_PowerToolsGesturesAndAI(t *testing.T) {
	pt := desktopPowerToolsScriptRaw
	ai := desktopAIAssistScriptRaw
	mg := desktopMobileGesturesScriptRaw

	// 1. Structural contracts for zero permanent non-passive touch listeners & layout-thrashing fixes
	for _, needle := range []string{
		"function bindDismissShieldTouchEnd()",
		"function unbindDismissShieldTouchEnd()",
		"function invalidateDomTurnsCache()",
		"function findFirstLandingTurn(",
		"function findLastTurnAtOrAboveProbe(",
		"function runHeavyDomSweep()",
		"function scheduleHeavyDomSweep()",
		"// Phase 1 (READ-ONLY):",
		"// Phase 2 (WRITE-ONLY):",
		"contain: layout style paint;",
		`metaFetchOpts.priority = "low";`,
		`sidebarFetchOpts.priority = "low";`,
	} {
		if !strings.Contains(pt, needle) {
			t.Fatalf("desktop_power_tools.js missing smoothness optimization marker: %q", needle)
		}
	}
	if strings.Contains(pt, "rememberScrollableFromPointer") {
		t.Fatalf("desktop_power_tools.js must not retain layout-thrashing rememberScrollableFromPointer")
	}
	sbStart := strings.Index(pt, "function installOverlayScrollbarGuard()")
	sbEnd := strings.Index(pt, "function closeCockpitModal()")
	if sbStart < 0 || sbEnd <= sbStart {
		t.Fatalf("could not locate installOverlayScrollbarGuard()")
	}
	if strings.Contains(pt[sbStart:sbEnd], `"pointerover"`) {
		t.Fatalf("installOverlayScrollbarGuard() must not register a global pointerover layout probe")
	}

	for _, needle := range []string{
		"function yieldToMain()",
		`"scheduler" in window`,
		"window.scheduler.yield",
		"let domScanGen = 0;",
		"async function runDomScan()",
		`"onscrollend" in window`,
		`document.addEventListener("scrollend"`,
	} {
		if !strings.Contains(ai, needle) {
			t.Fatalf("desktop_ai_assist.js missing Modern Web Guidance INP/scrollend marker: %q", needle)
		}
	}

	for _, needle := range []string{
		"function bindActiveTouchMove()",
		"function unbindActiveTouchMove()",
		"function scheduleOverlayHistorySync()",
		"ensureDraftsPopoverStyleObserver",
	} {
		if !strings.Contains(mg, needle) {
			t.Fatalf("desktop_mobile_gestures.js missing smoothness optimization marker: %q", needle)
		}
	}
	if strings.Contains(mg, "\"aria-expanded\",\n          \"style\",") {
		t.Fatalf("desktop_mobile_gestures.js must not observe `style` across the entire document subtree")
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	// 2. Behavioral test: desktop_mobile_gestures.js dynamic non-passive touchmove lifecycle, rAF coalescing,
	//    pendingSelfPops race fix, mixed-batch #mgy-drafts-popover observer attachment, and capture-strict unbind
	mgHarness := `
const assert = require("assert");
const winListeners = new Map();
let activeTouchMoveNonPassive = 0;
let rafQueue = [];
const observers = [];
let pushStateCalls = [];
let backCalls = 0;

function extractCapture(opts) {
  return typeof opts === "boolean" ? opts : Boolean(opts && opts.capture);
}
function addL(type, fn, opts) {
  if (!winListeners.has(type)) winListeners.set(type, []);
  const cap = extractCapture(opts);
  const passive = Boolean(opts && typeof opts === "object" && opts.passive === false) ? false : true;
  winListeners.get(type).push({ fn, cap, passive });
  if (type === "touchmove" && passive === false) activeTouchMoveNonPassive++;
}
function removeL(type, fn, opts) {
  const arr = winListeners.get(type);
  if (!arr) return;
  const cap = extractCapture(opts);
  const idx = arr.findIndex((x) => x.fn === fn && x.cap === cap);
  if (idx >= 0) {
    const [rem] = arr.splice(idx, 1);
    if (type === "touchmove" && rem.passive === false) activeTouchMoveNonPassive--;
  }
}

class FakeEl {
  constructor(attrs) {
    this.nodeType = 1;
    this.isConnected = true;
    this.style = {};
    this.attrs = new Map(Object.entries(attrs || {}));
    this.id = this.attrs.get("id") || "";
  }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  hasAttribute(k) { return this.attrs.has(k); }
  closest(sel) {
    if (sel === '[data-testid="media-modal"]' && this.attrs.get("data-testid") === "media-modal") return this;
    if (typeof sel === "string" && sel.includes("[data-closed]") && this.attrs.has("data-closed")) return this;
    if (typeof sel === "string" && sel.includes("[data-ending-style]") && this.attrs.has("data-ending-style")) return this;
    return null;
  }
  focus() { this._focused = (this._focused || 0) + 1; }
  querySelector(sel) {
    if (sel.includes("media-modal-stage") || sel.includes("media-modal-image") || sel === "img") return this._img || null;
    return null;
  }
  getBoundingClientRect() { return { left: 0, top: 0, width: 320, height: 480, right: 320, bottom: 480 }; }
}

const mediaImg = new FakeEl({ "data-testid": "media-modal-image" });
const mediaModal = new FakeEl({ "data-testid": "media-modal" });
mediaModal._img = mediaImg;
const chatEl = new FakeEl({ "data-testid": "agent-response" });
const byId = new Map();

global.Element = FakeEl;
global.HTMLElement = FakeEl;
global.window = global;
global.ontouchstart = null;
global.navigator = { maxTouchPoints: 5, userAgent: "iPhone", platform: "iPhone" };
global.matchMedia = () => ({ matches: true });
global.getComputedStyle = (el) => ({
  display: (el && el.style && el.style.display) || "block",
  visibility: "visible",
  opacity: "1",
  overflowY: "visible"
});
global.location = { href: "http://127.0.0.1/c/1", pathname: "/c/1" };
global.history = {
  state: {},
  pushState(s) { this.state = s; pushStateCalls.push(s); },
  back() { backCalls++; },
  go() { backCalls++; }
};
global.innerHeight = 800;
global.innerWidth = 390;
global.requestAnimationFrame = (fn) => { rafQueue.push(fn); return rafQueue.length; };
global.cancelAnimationFrame = (id) => { if (rafQueue[id - 1]) rafQueue[id - 1] = null; };
global.addEventListener = addL;
global.removeEventListener = removeL;
global.MutationObserver = class {
  constructor(cb) { this.cb = cb; this.calls = []; observers.push(this); }
  observe(target, opts) { this.calls.push({ target, opts }); }
  disconnect() {}
};
global.document = {
  readyState: "complete",
  documentElement: new FakeEl({}),
  body: new FakeEl({}),
  getElementById: (id) => byId.get(id) || null,
  querySelector: () => null,
  querySelectorAll: () => [],
  addEventListener: () => {},
  removeEventListener: () => {}
};
` + mg + `

function flushRafs() {
  const copy = rafQueue.slice();
  rafQueue = [];
  for (const fn of copy) {
    if (typeof fn === "function") fn();
  }
}

// Idle boot must register ZERO non-passive touchmove listeners
assert.strictEqual(activeTouchMoveNonPassive, 0, "idle boot must not attach non-passive touchmove");

// Touching regular chat text must NOT attach non-passive touchmove
const tsHandlers = winListeners.get("touchstart") || [];
tsHandlers.forEach((h) => h.fn({ touches: [{ clientX: 100, clientY: 200 }], target: chatEl }));
assert.strictEqual(activeTouchMoveNonPassive, 0, "normal chat scroll touch must keep touchmove unbound");

// Touching visible media-modal attaches 1 non-passive touchmove, and touchend detaches it (capture-strict)
tsHandlers.forEach((h) => h.fn({ touches: [{ clientX: 100, clientY: 200 }], target: mediaModal }));
assert.strictEqual(activeTouchMoveNonPassive, 1, "media-modal gesture must bind 1 non-passive touchmove");
  (winListeners.get("touchend") || []).forEach((h) => h.fn({}));
  assert.strictEqual(activeTouchMoveNonPassive, 0, "touchend must unbind non-passive touchmove");

  // Horizontal swipe pager must invoke programmatic nextBtn.click() without being swallowed by capture-phase ghost-click suppress
  let nextClicks = 0;
  let prevClicks = 0;
  const fakeNextBtn = {
    disabled: false,
    click() {
      const clickEvent = { type: "click", isTrusted: false, stopped: false, stopPropagation() { this.stopped = true; }, preventDefault() {} };
      (winListeners.get("click") || []).slice().forEach((h) => h.fn(clickEvent));
      if (!clickEvent.stopped) nextClicks++;
    }
  };
  const fakePrevBtn = {
    disabled: false,
    click() {
      const clickEvent = { type: "click", isTrusted: false, stopped: false, stopPropagation() { this.stopped = true; }, preventDefault() {} };
      (winListeners.get("click") || []).slice().forEach((h) => h.fn(clickEvent));
      if (!clickEvent.stopped) prevClicks++;
    }
  };
  const origQS = mediaModal.querySelector.bind(mediaModal);
  mediaModal.querySelector = (sel) => {
    if (sel === '[data-testid="media-modal-next"]') return fakeNextBtn;
    if (sel === '[data-testid="media-modal-previous"]') return fakePrevBtn;
    return origQS(sel);
  };
  tsHandlers.forEach((h) => h.fn({ touches: [{ clientX: 280, clientY: 300 }], target: mediaModal }));
  (winListeners.get("touchmove") || []).forEach((h) => h.fn({ touches: [{ clientX: 180, clientY: 305 }], preventDefault() {} }));
  (winListeners.get("touchend") || []).forEach((h) => h.fn({ stopPropagation() {} }));
  assert.strictEqual(nextClicks, 1, "left swipe on media-modal must trigger nextBtn.click() without being swallowed by suppress");
  tsHandlers.forEach((h) => h.fn({ touches: [{ clientX: 120, clientY: 300 }], target: mediaModal }));
  (winListeners.get("touchmove") || []).forEach((h) => h.fn({ touches: [{ clientX: 230, clientY: 304 }], preventDefault() {} }));
  (winListeners.get("touchend") || []).forEach((h) => h.fn({ stopPropagation() {} }));
  assert.strictEqual(prevClicks, 1, "right swipe on media-modal must trigger prevBtn.click() without being swallowed by suppress");
  mediaModal.querySelector = origQS;

// blur/pagehide also detaches an active gesture cleanly
tsHandlers.forEach((h) => h.fn({ touches: [{ clientX: 100, clientY: 200 }], target: mediaModal }));
assert.strictEqual(activeTouchMoveNonPassive, 1);
(winListeners.get("pagehide") || []).forEach((h) => h.fn({}));
assert.strictEqual(activeTouchMoveNonPassive, 0, "pagehide must unbind non-passive touchmove");

// MutationObserver bursts coalesce into a single rAF callback rather than running synchronously per batch
assert.ok(observers.length >= 1, "overlay observer must be created");
const rootObs = observers[0];
assert.ok(!rootObs.calls[0].opts.attributeFilter.includes("style"), "root observer must not filter style attribute");
rafQueue = [];
for (let i = 0; i < 10; i++) {
  rootObs.cb([{ type: "childList", target: chatEl }]);
}
assert.strictEqual(rafQueue.length, 1, "10 MutationObserver bursts must coalesce into 1 rAF sync");
flushRafs();

// Mixed batch: attribute mutation BEFORE childList mounting #mgy-drafts-popover must still attach style observer
const draftsPop = new FakeEl({ id: "mgy-drafts-popover" });
draftsPop.style.display = "none";
byId.set("mgy-drafts-popover", draftsPop);
const obsCountBefore = observers.length;
rootObs.cb([
  { type: "attributes", attributeName: "data-open", target: chatEl },
  { type: "childList", target: document.body }
]);
assert.strictEqual(observers.length, obsCountBefore + 1, "mixed batch with leading attribute record must still attach drafts popover style observer");
flushRafs();

// Race test: closing Overlay A triggers pendingSelfPops++; opening Overlay B before popstate arrives
// must NOT have its queued rAF sentinel push cancelled when onPopState consumes pendingSelfPops!
const overlayA = new FakeEl({ id: "mgy-ctx-popover" });
byId.set("mgy-ctx-popover", overlayA);
rootObs.cb([{ type: "childList", target: document.body }]);
flushRafs();
assert.ok(pushStateCalls.some((s) => s.__mgyOverlay === "mgy-ctx-popover"), "Overlay A sentinel pushed");

// Close Overlay A via UI -> schedules history.back() (pendingSelfPops = 1)
byId.delete("mgy-ctx-popover");
rootObs.cb([{ type: "childList", target: document.body }]);
flushRafs();
assert.strictEqual(backCalls, 1, "closing Overlay A must call history.back()");

// Before async popstate arrives, Overlay B opens and queues rAF
const overlayB = new FakeEl({ id: "mgy-outline-popover" });
byId.set("mgy-outline-popover", overlayB);
rootObs.cb([{ type: "childList", target: document.body }]);
assert.strictEqual(rafQueue.length, 1, "Overlay B sync queued in rAF");

// Async popstate for Overlay A arrives (consumes pendingSelfPops) -> MUST NOT cancel Overlay B's rAF
let selfPopStopped = false;
(winListeners.get("popstate") || []).forEach((h) => h.fn({
  stopImmediatePropagation() { selfPopStopped = true; },
  stopPropagation() {}
}));
assert.strictEqual(selfPopStopped, true, "consumed pendingSelfPops popstate must stopImmediatePropagation before SPA router");
flushRafs();
assert.ok(pushStateCalls.some((s) => s.__mgyOverlay === "mgy-outline-popover"), "Overlay B sentinel must survive pendingSelfPops popstate");

// Clean up Overlay B and test preview-close scroll guard + unchanged __TSR_index
byId.delete("mgy-outline-popover");
rootObs.cb([{ type: "childList", target: document.body }]);
flushRafs();
(winListeners.get("popstate") || []).forEach((h) => h.fn({ stopImmediatePropagation() {}, stopPropagation() {} }));

// Preview overlay sentinel must NOT increment __TSR_index, and popstate close must guard main autoscroll-viewport scrollTop
const chatViewport = new FakeEl({ "data-testid": "autoscroll-viewport" });
chatViewport.scrollHeight = 2400;
chatViewport.clientHeight = 700;
chatViewport.scrollTop = 640;
let mediaModalVisible = false;
const origDocQS = document.querySelector;
const origDocQSA = document.querySelectorAll;
document.querySelector = (sel) => {
  if (sel === '[data-testid="media-modal"]' && mediaModalVisible) return mediaModal;
  return origDocQS(sel);
};
document.querySelectorAll = (sel) => {
  if (typeof sel === "string" && sel.includes("autoscroll-viewport")) return [chatViewport];
  return origDocQSA(sel);
};
history.state = { __TSR_index: 4 };
pushStateCalls = [];
mediaModalVisible = true;
rootObs.cb([{ type: "childList", target: document.body }]);
flushRafs();
assert.strictEqual(pushStateCalls.length, 1, "opening media-modal must push 1 overlay sentinel");
assert.strictEqual(pushStateCalls[0].__TSR_index, 4, "overlay sentinel must preserve __TSR_index unchanged");

// Simulate swipe-back popstate back to pre-sentinel state while SPA/WebKit tries to reset scrollTop to 0
history.state = { __TSR_index: 4 };
let closePopStopped = false;
let mediaClosed = false;
mediaModal.querySelector = (sel) => {
  if (sel === '[data-testid="media-modal-close"]') return { click() { mediaClosed = true; mediaModalVisible = false; chatViewport.scrollTop = 0; } };
  return origQS(sel);
};
(winListeners.get("popstate") || []).forEach((h) => h.fn({
  stopImmediatePropagation() { closePopStopped = true; },
  stopPropagation() {}
}));
assert.strictEqual(closePopStopped, true, "closing media-modal via popstate must stopImmediatePropagation before SPA router");
assert.strictEqual(mediaClosed, true, "popstate must close active media-modal");
assert.strictEqual(chatViewport.scrollTop, 640, "scroll guard must immediately restore autoscroll-viewport scrollTop after close");
// Simulate late finalFocus jump on next animation frame
chatViewport.scrollTop = 0;
flushRafs();
assert.strictEqual(chatViewport.scrollTop, 640, "scroll guard rAF tick must defend against delayed scroll reset");
// Bare tap (touchstart without >10px drag) must NOT prematurely cancel post-close scroll guard
(winListeners.get("touchstart") || []).forEach((h) => h.fn({ touches: [{ clientX: 100, clientY: 200 }], target: chatEl }));
chatViewport.scrollTop = 0;
flushRafs();
assert.strictEqual(chatViewport.scrollTop, 640, "bare tap without drag must keep post-close scroll guard active");

// Programmatic focus on exiting [data-closed] sheet or background button during close window must be blocked on mobile touch
const exitingSheet = new FakeEl({ "data-bottom-sheet-popup": "1", "data-closed": "" });
exitingSheet.focus();
assert.strictEqual(exitingSheet._focused || 0, 0, "focus() on exiting [data-closed] bottom-sheet must be suppressed on mobile touch");
const bgTriggerBtn = new FakeEl({ "data-testid": "trigger-btn" });
bgTriggerBtn.focus();
assert.strictEqual(bgTriggerBtn._focused || 0, 0, "finalFocus() on background non-input button during close window must be suppressed on mobile touch");

// Real user drag (touchmove > 10px) yields scroll guard immediately so manual scrolling works freely
(winListeners.get("touchmove") || []).forEach((h) => h.fn({ touches: [{ clientX: 100, clientY: 160 }], target: chatEl }));
chatViewport.scrollTop = 320;
flushRafs();
assert.strictEqual(chatViewport.scrollTop, 320, "real user touch drag (>10px) must yield scroll guard so manual scrolling works freely");

// AntiGravity mobile image-preview bottom sheet toggles ?tab=file__... via replaceState:
// syncOverlayHistory must treat ?tab= changes as same-route overlay transitions, guard scroll, and scrub stale ?tab= on self-pop!
let replaceStateCalls = [];
history.replaceState = (s, t, u) => {
  history.state = s;
  location.href = String(u);
  replaceStateCalls.push(String(u));
};
const fakeSheet = new FakeEl({ "data-bottom-sheet-popup": "1", "data-sheet-depth": "0" });
let sheetOpen = false;
document.querySelectorAll = (sel) => {
  if (typeof sel === "string" && sel.includes("autoscroll-viewport")) return [chatViewport];
  if (typeof sel === "string" && sel.includes("data-bottom-sheet-popup")) return sheetOpen ? [fakeSheet] : [];
  return origDocQSA(sel);
};
chatViewport.scrollTop = 780;
location.href = "http://127.0.0.1/c/1?tab=file__preview.png";
sheetOpen = true;
pushStateCalls = [];
rootObs.cb([{ type: "childList", target: document.body }]);
flushRafs();
assert.strictEqual(pushStateCalls.length, 1, "opening ?tab= bottom-sheet must still push overlay sentinel");

// Closing bottom sheet via backdrop: AntiGravity strips ?tab= first, then MutationObserver fires
const backBeforeTabClose = backCalls;
location.href = "http://127.0.0.1/c/1";
sheetOpen = false;
chatViewport.scrollTop = 0; // simulate WebKit jump on sheet unmount
rootObs.cb([{ type: "childList", target: document.body }]);
flushRafs();
assert.strictEqual(backCalls, backBeforeTabClose + 1, "closing ?tab= bottom-sheet must unwind sentinel rather than treating ?tab= removal as route navigation");
assert.strictEqual(chatViewport.scrollTop, 780, "closing ?tab= bottom-sheet must restore autoscroll-viewport scrollTop");

// When history.back() returns to underlying entry that still had ?tab=file__preview.png, onPopState scrubs it back to clean URL
location.href = "http://127.0.0.1/c/1?tab=file__preview.png";
replaceStateCalls = [];
(winListeners.get("popstate") || []).forEach((h) => h.fn({ stopImmediatePropagation() {}, stopPropagation() {} }));
assert.strictEqual(replaceStateCalls[replaceStateCalls.length - 1], "http://127.0.0.1/c/1", "self-pop must scrub stale ?tab= from underlying history entry");

// History prepend safety: if scrollHeight grows (e.g. upstream loads older messages and shifts scrollTop 780 -> 4204),
// post-close guard must NOT yank scrollTop back to stale 780!
chatViewport.scrollHeight = 5824;
chatViewport.scrollTop = 4204;
flushRafs();
assert.strictEqual(chatViewport.scrollTop, 4204, "scroll guard must never fight upstream history-prepend scrollHeight growth");

document.querySelector = origDocQS;
document.querySelectorAll = origDocQSA;

process.stdout.write("OK");
process.exit(0);
`
	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(mgHarness)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("desktop_mobile_gestures behavioral test failed: err=%v out=%s", err, string(out))
	}

	// 3. Behavioral test: binary search + collectDomTurns cache hit / invalidation clearing in desktop_power_tools.js
	cacheStart := strings.Index(pt, "let domMutationVersion = 0;")
	bsEnd := strings.Index(pt, "function updateVisibleTurnFromDOM()")
	if cacheStart < 0 || bsEnd <= cacheStart {
		t.Fatalf("could not slice domTurnsCache + binary search helpers from desktop_power_tools.js")
	}
	bsHarness := `
const assert = require("assert");
let domMsgQueries = 0;
let liveMsgs = [];
function findChatOverlayHost() { return mockHost; }
function findChatScrollViewport() { return mockHost; }
function getDomUserMessages() { domMsgQueries++; return liveMsgs; }
function resolveElementStepIndex() { return -1; }
function mapStepToTurn() { return 0; }
function parseStepIndex() { return -1; }
const mockHost = { id: "chat-host" };
` + pt[cacheStart:bsEnd] + `

// Cache hit & invalidation clearing detached DOM references
const msg1 = { isConnected: true, parentElement: mockHost, querySelectorAll: () => [] };
const msg2 = { isConnected: true, parentElement: mockHost, querySelectorAll: () => [] };
liveMsgs = [msg1, msg2];
const outlineRef = [];
const first = collectDomTurns(mockHost, outlineRef, 2);
const second = collectDomTurns(mockHost, outlineRef, 2);
assert.strictEqual(first, second, "repeated collectDomTurns with unchanged version must return cached array");
assert.strictEqual(domMsgQueries, 1, "cache hit must avoid re-querying DOM messages");
invalidateDomTurnsCache();
assert.strictEqual(domTurnsCache.turns, null, "invalidateDomTurnsCache must release cached turns array");
assert.strictEqual(domTurnsCache.host, null, "invalidateDomTurnsCache must release cached host node");
assert.strictEqual(domTurnsCache.outline, null, "invalidateDomTurnsCache must release cached outline ref");
const third = collectDomTurns(mockHost, outlineRef, 2);
assert.strictEqual(domMsgQueries, 2, "invalidated cache must recompute fresh DOM turns");
assert.notStrictEqual(third, first);

let rectCalls = 0;
function makeTurns(count, hiddenIdx) {
  const arr = [];
  for (let i = 0; i < count; i++) {
    const top = (i - 12) * 200; // turn 13 (idx 12) at top=0, turn 14 (idx 13) at top=200
    const isHidden = i === hiddenIdx;
    arr.push({
      turnIndex: i + 1,
      userEl: {
        getBoundingClientRect() {
          rectCalls++;
          return isHidden ? { top: 0, width: 0, height: 0 } : { top, width: 300, height: 40 };
        }
      },
      turnEl: {
        getBoundingClientRect() {
          rectCalls++;
          return isHidden ? { top: 0, width: 0, height: 0 } : { top, width: 300, height: 180 };
        }
      }
    });
  }
  return arr;
}

const turns30 = makeTurns(30, -1);
rectCalls = 0;
const landing = findFirstLandingTurn(turns30, -24, 140, 24);
assert.strictEqual(landing.turnIndex, 13, "expected turn 13 in landing zone");
assert.ok(rectCalls < 15, "binary search landing lookup must check far fewer than N=30 elements, got " + rectCalls);

rectCalls = 0;
const probe = findLastTurnAtOrAboveProbe(turns30, 150);
assert.strictEqual(probe.turnIndex, 13, "expected turn 13 as last turn <= probeY=150");
assert.ok(rectCalls < 10, "binary search probe lookup must be O(log N), got " + rectCalls);

// Hidden midpoint falls back cleanly to linear scan and returns exact visible turn
const turnsHiddenMid = makeTurns(30, 14);
const landingFallback = findFirstLandingTurn(turnsHiddenMid, -24, 140, 24);
assert.strictEqual(landingFallback.turnIndex, 13, "hidden midpoint fallback must still find turn 13");
const probeFallback = findLastTurnAtOrAboveProbe(turnsHiddenMid, 150);
assert.strictEqual(probeFallback.turnIndex, 13, "hidden midpoint fallback must still find turn 13");

process.stdout.write("OK");
`
	cmd2 := exec.Command(nodeBin, "-")
	cmd2.Stdin = strings.NewReader(bsHarness)
	if out, err := cmd2.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("power_tools cache/binary search behavioral test failed: err=%v out=%s", err, string(out))
	}

	// 4. Behavioral test: desktopDismissShield dynamic non-passive touchend lifecycle (capture-strict)
	shieldStart := strings.Index(pt, "let activeCustomSelect = null;")
	shieldEnd := strings.Index(pt, "function closeCustomSelectPopover()")
	if shieldStart < 0 || shieldEnd <= shieldStart {
		t.Fatalf("could not slice desktopDismissShield from desktop_power_tools.js")
	}
	shieldHarness := `
const assert = require("assert");
const docListeners = new Map();
let activeNonPassiveTouchEnd = 0;

function extractCapture(opts) {
  return typeof opts === "boolean" ? opts : Boolean(opts && opts.capture);
}
global.document = {
  addEventListener(type, fn, opts) {
    if (!docListeners.has(type)) docListeners.set(type, []);
    const cap = extractCapture(opts);
    const passive = Boolean(opts && typeof opts === "object" && opts.passive === false) ? false : true;
    docListeners.get(type).push({ fn, cap, passive });
    if (type === "touchend" && passive === false) activeNonPassiveTouchEnd++;
  },
  removeEventListener(type, fn, opts) {
    const arr = docListeners.get(type);
    if (!arr) return;
    const cap = extractCapture(opts);
    const idx = arr.findIndex((x) => x.fn === fn && x.cap === cap);
    if (idx >= 0) {
      const [rem] = arr.splice(idx, 1);
      if (type === "touchend" && rem.passive === false) activeNonPassiveTouchEnd--;
    }
  }
};
` + pt[shieldStart:shieldEnd] + `

(async () => {
  // 1. Idle = 0
  assert.strictEqual(activeNonPassiveTouchEnd, 0, "idle shield must not bind non-passive touchend");

  // 2. Arm shield -> 1 non-passive touchend; swallowing touchend immediately unbinds back to 0
  armDesktopDismissShield(null, { ended: false, ms: 200 });
  assert.strictEqual(activeNonPassiveTouchEnd, 1, "armed shield must bind 1 non-passive touchend");
  let swallowed = false;
  (docListeners.get("touchend") || []).slice().forEach((h) => h.fn({
    type: "touchend",
    cancelable: true,
    preventDefault() { swallowed = true; },
    stopPropagation() {},
    stopImmediatePropagation() {}
  }));
  assert.strictEqual(swallowed, true, "touchend must be swallowed while shield is armed");
  assert.strictEqual(activeNonPassiveTouchEnd, 0, "swallowing touchend must immediately unbind non-passive touchend");
  clearDesktopDismissShield();

  // 3. pointercancel (ended stays false) followed by next pointerdown clears unconditionally before seq++
  armDesktopDismissShield(null, { ended: false, ms: 300 });
  assert.strictEqual(activeNonPassiveTouchEnd, 1);
  if (desktopDismissShield) clearDesktopDismissShield();
  desktopShieldSeq += 1;
  assert.strictEqual(activeNonPassiveTouchEnd, 0, "next pointerdown must clear lingering touchend even if previous gesture cancelled");

  // 4. Expiry timer auto-unbinds even if no touchend or click ever arrives
  armDesktopDismissShield(null, { ended: false, ms: 40 });
  assert.strictEqual(activeNonPassiveTouchEnd, 1);
  await new Promise((r) => setTimeout(r, 110));
  assert.strictEqual(activeNonPassiveTouchEnd, 0, "shield expiry timer must auto-unbind non-passive touchend");

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd3 := exec.Command(nodeBin, "-")
	cmd3.Stdin = strings.NewReader(shieldHarness)
	if out, err := cmd3.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("desktopDismissShield lifecycle test failed: err=%v out=%s", err, string(out))
	}

	// 5. Behavioral test: syncFloatingScrollbars strict Read-Before-Write order (zero layout thrashing)
	guardStart := strings.Index(pt, "let overlayScrollbarGuardInstalled = false;")
	guardEnd := strings.Index(pt, "function closeCockpitModal()")
	if guardStart < 0 || guardEnd <= guardStart {
		t.Fatalf("could not slice installOverlayScrollbarGuard from desktop_power_tools.js")
	}
	sbHarness := `
const assert = require("assert");
const ops = [];
const docListeners = new Map();
let rafFn = null;

class FakeNode {
  constructor(attrs) {
    this.attrs = new Map(Object.entries(attrs || {}));
    this.classes = new Set();
    this.isConnected = true;
    this.parentElement = null;
    this.clientTop = 0;
    this.clientLeft = 0;
    this.clientWidth = 400;
    this.clientHeight = 300;
    this.scrollHeight = 900;
    this.scrollWidth = 400;
    const rawStyle = { top: "2px", left: "386px", width: "12px", height: "296px", clipPath: "", pointerEvents: "" };
    this.style = new Proxy(rawStyle, {
      get(obj, prop) { return obj[prop]; },
      set(obj, prop, val) { ops.push("W:" + String(prop)); obj[prop] = val; return true; }
    });
  }
  get offsetWidth() { ops.push("R:offsetWidth"); return 12; }
  get offsetHeight() { ops.push("R:offsetHeight"); return 296; }
  getBoundingClientRect() { ops.push("R:rect"); return { top: 0, left: 0, width: 400, height: 300, right: 400, bottom: 300 }; }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  hasAttribute(k) { return this.attrs.has(k); }
  contains(other) { let c = other; while (c) { if (c === this) return true; c = c.parentElement; } return false; }
  get classList() { return { contains: (c) => this.classes.has(c) }; }
}

global.HTMLElement = FakeNode;
const anc = new FakeNode({ id: "outer-scroll" });
const target1 = new FakeNode({ id: "t1" });
const target2 = new FakeNode({ id: "t2" });
target1.parentElement = anc;
target2.parentElement = anc;
const sb1 = new FakeNode({ "data-testid": "overlay-scrollbar", "data-orientation": "vertical" });
sb1.classes.add("fixed");
const sb2 = new FakeNode({ "data-testid": "overlay-scrollbar", "data-orientation": "vertical" });
sb2.classes.add("fixed");
const body = new FakeNode({});
body.children = [sb1, sb2];
anc.parentElement = body;

global.window = global;
global.innerWidth = 1000;
global.innerHeight = 250; // clips bottom of 300px targets so clipPath writes occur on both scrollbars
global.getComputedStyle = () => { ops.push("R:cs"); return { overflowY: "auto", overflowX: "hidden" }; };
global.requestAnimationFrame = (fn) => { rafFn = fn; return 1; };
global.MutationObserver = class { observe() {} };
global.document = {
  documentElement: new FakeNode({}),
  body,
  addEventListener(type, fn, opts) {
    if (!docListeners.has(type)) docListeners.set(type, []);
    docListeners.get(type).push({ fn, opts });
  }
};
` + pt[guardStart:guardEnd] + `

installOverlayScrollbarGuard();
assert.ok(!docListeners.has("pointerover"), "installOverlayScrollbarGuard must not attach pointerover");

// Record targets via passive scroll, then scroll ancestor to trigger reposition + clipPath writes on both scrollbars
const scrollHandler = docListeners.get("scroll")[0].fn;
scrollHandler({ target: target1 });
scrollHandler({ target: target2 });
scrollHandler({ target: anc });
ops.length = 0;
assert.ok(typeof rafFn === "function", "rAF sync must be scheduled");
rafFn();

const firstWrite = ops.findIndex((x) => x.startsWith("W:"));
const lastRead = ops.reduce((acc, x, i) => (x.startsWith("R:") ? i : acc), -1);
assert.ok(firstWrite > 0, "expected batched style writes, ops=" + JSON.stringify(ops));
assert.ok(lastRead < firstWrite, "all layout reads must precede all style writes (lastRead=" + lastRead + ", firstWrite=" + firstWrite + ", ops=" + JSON.stringify(ops) + ")");

process.stdout.write("OK");
`
	cmd4 := exec.Command(nodeBin, "-")
	cmd4.Stdin = strings.NewReader(sbHarness)
	if out, err := cmd4.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("syncFloatingScrollbars read-before-write test failed: err=%v out=%s", err, string(out))
	}

	// 6. Behavioral test: desktop_ai_assist.js yieldToMain (scheduler.yield vs setTimeout), Phase 1+2 50ms budget,
	//    stale domScanGen cancellation, disconnected node skip, and scrollend vs fallback scroll debounce
	aiStart := strings.Index(ai, "let scanScheduled = false;")
	aiEnd := strings.Index(ai, "// ---- Slash Command / Skill / MCP Prompt Visual-Only Description Translation ----")
	if aiStart < 0 || aiEnd <= aiStart {
		t.Fatalf("could not slice runDomScan/yieldToMain from desktop_ai_assist.js")
	}
	aiHarness := `
const assert = require("assert");
let fakeNow = 1000;
let yieldCalls = 0;
let queuedNodes = [];
let resolveYield = null;
const state = {
  lastUserActivityAt: Date.now(),
  prefs: { focusTranslateEnabled: true, stepDetailTranslateEnabled: true, stepPlanTranslateEnabled: false, slashCommandTranslateEnabled: false },
  userExpandedTriggers: new Set()
};
function isDomTranslationActive() { return true; }
function effectiveTargetLang() { return "zh"; }
function collectLeafTextNodes(el) { return el._leaves || []; }
function findThinkingPanel() { return null; }
function queueProseBlock(n) { queuedNodes.push(n.id); fakeNow += 20; }
function queueInlineTextNode(n) { queuedNodes.push(n.id); fakeNow += 25; }
function ensureThoughtUI() {}
function scanSlashCommandMenus() {}

const leaf1 = { id: "leaf1", isConnected: true, parentElement: null };
const leaf2 = { id: "leaf2", isConnected: true, parentElement: null };
const leaf3 = { id: "leaf3", isConnected: true, parentElement: null };
const loadingBar = {
  isConnected: true,
  _leaves: [leaf1, leaf2, leaf3],
  getBoundingClientRect() { fakeNow += 30; return { top: 10, bottom: 50, width: 200, height: 40 }; }
};

global.window = global;
global.innerHeight = 800;
global.performance = { now: () => fakeNow };
global.scheduler = {
  yield: () => {
    yieldCalls++;
    return new Promise((r) => { resolveYield = r; });
  }
};
global.requestAnimationFrame = (fn) => fn();
global.document = {
  visibilityState: "visible",
  documentElement: { clientHeight: 800 },
  querySelectorAll(sel) {
    if (sel.includes("agent-loading")) return [loadingBar];
    return [];
  },
  querySelector: () => null
};
` + ai[aiStart:aiEnd] + `

(async () => {
  // Phase 1 takes 30ms; leaf1 takes 25ms -> total 55ms >= 50ms budget -> MUST yield after leaf1!
  const p1 = runDomScan();
  assert.deepStrictEqual(queuedNodes, ["leaf1"], "first slice must pause right after exceeding 50ms combined Phase 1 + Phase 2 budget");
  assert.strictEqual(yieldCalls, 1, "must invoke window.scheduler.yield when available");

  // Disconnect leaf2 before resuming, then resume -> leaf2 skipped, leaf3 processed
  leaf2.isConnected = false;
  const resume1 = resolveYield;
  resolveYield = null;
  resume1();
  await p1;
  assert.deepStrictEqual(queuedNodes, ["leaf1", "leaf3"], "disconnected node must be skipped after yield");

  // Stale domScanGen cancellation: start scan A (yields), start scan B (increments domScanGen), resume A -> A aborts
  queuedNodes = [];
  leaf2.isConnected = true;
  fakeNow = 2000;
  const pA = runDomScan();
  assert.strictEqual(queuedNodes.length, 1);
  const resumeA = resolveYield;
  resolveYield = null;
  // Start newer scan B
  fakeNow = 3000;
  const pB = runDomScan();
  const resumeB = resolveYield;
  // Resume stale scan A -> must abort without queueing leaf2/leaf3
  const countBeforeA = queuedNodes.length;
  resumeA();
  await pA;
  assert.strictEqual(queuedNodes.length, countBeforeA, "stale domScanGen continuation must abort immediately");
  // Finish scan B (drain any subsequent yields)
  while (resolveYield) {
    const fn = resolveYield;
    resolveYield = null;
    fn();
    await Promise.resolve();
    await Promise.resolve();
  }
  await pB;

  // Fallback when window.scheduler is absent (Safari/WKWebView)
  delete global.scheduler;
  let fallbackResolved = false;
  await yieldToMain().then(() => { fallbackResolved = true; });
  assert.strictEqual(fallbackResolved, true, "yieldToMain must fall back to setTimeout(0) when scheduler is missing");

  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd5 := exec.Command(nodeBin, "-")
	cmd5.Stdin = strings.NewReader(aiHarness)
	if out, err := cmd5.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("desktop_ai_assist yieldToMain/domScanGen behavioral test failed: err=%v out=%s", err, string(out))
	}

	// 7. Behavioral test: desktop_ai_assist.js scrollend vs Safari fallback trailing scroll debounce
	seStart := strings.Index(ai, `const supportsScrollEnd = typeof window !== "undefined" && "onscrollend" in window;`)
	seEnd := strings.Index(ai, `document.addEventListener("visibilitychange", () => {`)
	if seStart < 0 || seEnd <= seStart {
		t.Fatalf("could not slice scrollend wiring from desktop_ai_assist.js")
	}
	seSnippet := ai[seStart:seEnd]
	for _, withScrollEnd := range []bool{true, false} {
		flag := "false"
		if withScrollEnd {
			flag = "true"
		}
		seHarness := `
const assert = require("assert");
const docListeners = new Map();
let scanCalls = 0;
let activityCalls = 0;
let scrollScanTimer = null;
function markActivity() { activityCalls++; }
function isDomTranslationActive() { return true; }
function scheduleDomScan() { scanCalls++; }
global.window = global;
if (` + flag + `) global.onscrollend = null;
global.document = {
  addEventListener(type, fn, opts) {
    if (!docListeners.has(type)) docListeners.set(type, []);
    docListeners.get(type).push({ fn, opts });
  }
};
` + seSnippet + `
(async () => {
  if (` + flag + `) {
    const sc = docListeners.get("scroll") || [];
    const se = docListeners.get("scrollend") || [];
    assert.strictEqual(sc.length, 1);
    assert.strictEqual(se.length, 1);
    assert.deepStrictEqual(se[0].opts, { capture: true, passive: true });
    sc[0].fn({});
    assert.strictEqual(scanCalls, 0, "scroll event must not trigger DOM scan when scrollend is supported");
    assert.strictEqual(activityCalls, 1);
    se[0].fn({});
    assert.strictEqual(scanCalls, 1, "scrollend must trigger scheduleDomScan");
  } else {
    const sc = docListeners.get("scroll") || [];
    assert.strictEqual((docListeners.get("scrollend") || []).length, 0);
    assert.strictEqual(sc.length, 1);
    assert.deepStrictEqual(sc[0].opts, { capture: true, passive: true });
    sc[0].fn({});
    await new Promise((r) => setTimeout(r, 80));
    assert.strictEqual(scanCalls, 0, "trailing fallback must not fire mid-scroll");
    sc[0].fn({});
    await new Promise((r) => setTimeout(r, 100));
    assert.strictEqual(scanCalls, 0, "trailing fallback must reset on continued scroll");
    await new Promise((r) => setTimeout(r, 100));
    assert.strictEqual(scanCalls, 1, "trailing fallback must fire once after scrolling stops");
  }
  process.stdout.write("OK");
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
`
		cmd6 := exec.Command(nodeBin, "-")
		cmd6.Stdin = strings.NewReader(seHarness)
		if out, err := cmd6.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
			t.Fatalf("desktop_ai_assist scrollend test (withScrollEnd=%v) failed: err=%v out=%s", withScrollEnd, err, string(out))
		}
	}
}

func TestDesktopPowerToolsImageViewerPreviewButton(t *testing.T) {
	js := desktopPowerToolsScriptRaw

	// 1. Static contract assertions (CSS, SVG, 5-language i18n, testid, unified MediaModal hook).
	for _, want := range []string{
		`.mgy-img-preview-btn {`,
		`previewImage: ` + "`<svg",
		`previewImage: "Preview image"`,
		`previewImage: "Resmi önizle"`,
		`previewImage: "画像をプレビュー"`,
		`previewImage: "預覽圖片"`,
		`previewImage: "预览图片"`,
		`mgy-image-preview-btn`,
		`window.__mgyOpenMediaModal`,
		`syncImageViewerPreviewButtons()`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("desktop_power_tools.js missing expected image preview fragment %q", want)
		}
	}

	// Ensure .mgy-img-preview-btn is not hidden on mobile viewports.
	if strings.Contains(js, `.mgy-img-preview-btn {`+"\n          display: none") ||
		strings.Contains(js, `[data-testid="mobile-layout"] .mgy-img-preview-btn`) {
		t.Fatalf(".mgy-img-preview-btn must remain visible on both desktop and mobile")
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping JS syntax and DOM behavioral checks")
	}

	// 2. Full-file syntax check via Node.
	syntaxCmd := exec.Command(nodeBin, "--check", "-")
	syntaxCmd.Stdin = strings.NewReader(js)
	if out, err := syntaxCmd.CombinedOutput(); err != nil {
		t.Fatalf("desktop_power_tools.js syntax check failed: %v\n%s", err, string(out))
	}

	// 3. Slice real Image Viewer Preview implementation and run DOM behavioral scenarios in Node.
	startMarker := `// ---- Image Viewer Top-Bar Preview Button (Unified MediaModal Lightbox) ----`
	endMarker := `// ---- Boot & Lifecycle ----`
	startIdx := strings.Index(js, startMarker)
	endIdx := strings.Index(js, endMarker)
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatalf("could not slice image viewer preview button section from desktop_power_tools.js")
	}
	snippet := js[startIdx:endIdx]

	harness := `
const assert = require("assert");

class MockClassList {
  constructor(el) { this.el = el; this.set = new Set(); }
  add(...cs) { for (const c of cs) if (c) this.set.add(c); this.el.attrs.set("class", [...this.set].join(" ")); }
  contains(c) { return this.set.has(c); }
}

class MockElement {
  constructor(tag, doc) {
    this.nodeType = 1;
    this.tagName = String(tag || "div").toUpperCase();
    this.ownerDocument = doc;
    this.parentElement = null;
    this.children = [];
    this.attrs = new Map();
    this.style = {};
    this.hidden = false;
    this.listeners = new Map();
    this.classList = new MockClassList(this);
    this._text = "";
    this._innerHTML = "";
    this.naturalWidth = 0;
    this.naturalHeight = 0;
    this.currentSrc = "";
  }
  get parentNode() { return this.parentElement; }
  get isConnected() {
    let cur = this;
    while (cur) {
      if (cur === this.ownerDocument.body || cur === this.ownerDocument.documentElement) return true;
      cur = cur.parentElement;
    }
    return false;
  }
  get firstElementChild() { return this.children[0] || null; }
  get lastElementChild() { return this.children.length ? this.children[this.children.length - 1] : null; }
  get previousElementSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.children.indexOf(this);
    return idx > 0 ? this.parentElement.children[idx - 1] : null;
  }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.children.indexOf(this);
    return idx >= 0 && idx + 1 < this.parentElement.children.length ? this.parentElement.children[idx + 1] : null;
  }
  get className() { return this.attrs.get("class") || ""; }
  set className(v) {
    this.attrs.set("class", String(v || ""));
    this.classList.set = new Set(String(v || "").split(/\s+/).filter(Boolean));
  }
  get src() { return this.attrs.get("src") || ""; }
  set src(v) { this.attrs.set("src", String(v || "")); }
  get textContent() {
    if (this.children.length === 0) return this._text;
    return this._text + this.children.map((c) => c.textContent).join("");
  }
  set textContent(v) { this._text = String(v || ""); }
  get innerHTML() { return this._innerHTML; }
  set innerHTML(v) { this._innerHTML = String(v || ""); }
  setAttribute(k, v) {
    if (k === "class") { this.className = v; return; }
    this.attrs.set(k, String(v));
  }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  hasAttribute(k) { return this.attrs.has(k); }
  appendChild(child) {
    if (child.parentElement) child.remove();
    child.parentElement = this;
    this.children.push(child);
    return child;
  }
  insertBefore(node, ref) {
    if (node.parentElement) node.remove();
    node.parentElement = this;
    if (!ref) { this.children.push(node); return node; }
    const idx = this.children.indexOf(ref);
    if (idx < 0) this.children.push(node);
    else this.children.splice(idx, 0, node);
    return node;
  }
  remove() {
    if (!this.parentElement) return;
    const idx = this.parentElement.children.indexOf(this);
    if (idx >= 0) this.parentElement.children.splice(idx, 1);
    this.parentElement = null;
  }
  contains(other) {
    let cur = other;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentElement;
    }
    return false;
  }
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }
  dispatchEvent(ev) {
    const fns = this.listeners.get(ev.type) || [];
    for (const fn of fns) fn(ev);
  }
  click() {
    let prevented = false, stopped = false;
    this.dispatchEvent({
      type: "click",
      preventDefault() { prevented = true; },
      stopPropagation() { stopped = true; },
    });
    return { prevented, stopped };
  }
  matches(selector) {
    const parts = selector.split(",").map((s) => s.trim()).filter(Boolean);
    return parts.some((sel) => matchSingle(this, sel));
  }
  closest(selector) {
    let cur = this;
    while (cur && cur.nodeType === 1) {
      if (cur.matches(selector)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(selector) {
    const res = [];
    const walk = (node) => {
      for (const ch of node.children) {
        if (ch.matches(selector)) res.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return res;
  }
  querySelector(selector) {
    const all = this.querySelectorAll(selector);
    return all.length ? all[0] : null;
  }
}

function matchSingle(el, sel) {
  if (sel.startsWith(".")) return el.classList.contains(sel.slice(1));
  if (sel.startsWith("[")) {
    const mEq = sel.match(/^\[([^=\]*~]+)="([^"]*)"\]$/);
    if (mEq) return el.getAttribute(mEq[1]) === mEq[2];
    const mSub = sel.match(/^\[([^=\]*~]+)\*="([^"]*)"\]$/);
    if (mSub) return String(el.getAttribute(mSub[1]) || "").includes(mSub[2]);
    const mPres = sel.match(/^\[([^\]]+)\]$/);
    if (mPres) return el.hasAttribute(mPres[1]);
    return false;
  }
  return el.tagName.toLowerCase() === sel.toLowerCase();
}

const document = {
  documentElement: null,
  body: null,
  createElement(tag) { return new MockElement(tag, document); },
  querySelectorAll(sel) { return document.body.querySelectorAll(sel); },
  querySelector(sel) { return document.body.querySelector(sel); },
};
document.documentElement = new MockElement("html", document);
document.body = new MockElement("body", document);
document.documentElement.appendChild(document.body);

let modalCalls = [];
let hideTipCount = 0;
const window = {
  __mgyOpenMediaModal(opts) { modalCalls.push(opts); },
};
const animImgStates = new WeakMap();
const ICONS = { previewImage: '<svg width="18" height="18"></svg>' };
const T = { previewImage: "Preview image" };
function hideGlobalTooltip() { hideTipCount++; }
function resolveImgTargetSrc(img) {
  if (!img) return "";
  const attrSrc = img.getAttribute("src") || "";
  if (!img.hasAttribute("srcset") && attrSrc) return img.src || attrSrc;
  return img.currentSrc || attrSrc || "";
}

` + snippet + `

function el(tag, attrs, children) {
  const n = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "text") n.textContent = v;
      else n.setAttribute(k, v);
    }
  }
  if (children) {
    for (const c of children) n.appendChild(c);
  }
  return n;
}

// Scenario 1: Manager Side Panel image artifact with image-comment-hint + animated image origSrc
// Includes an intervening find bar between header and body, and an icon-font glyph span before the real title.
const sideOverflow = el("button", { "data-testid": "more-actions-overflow" });
const sideRefresh = el("button", { "data-testid": "artifact-refresh" });
const sideToggle = el("button", { "data-testid": "sidebar-toggle" });
const sideIconGlyph = el("span", { class: "google-symbols", "aria-hidden": "true", text: "image" });
const sideTitle = el("span", { class: "truncate", text: "arch_diagram.webp" });
const sideActions = el("div", {}, [sideOverflow, sideRefresh, sideToggle]);
const sideHeader = el("div", { class: "browser-hole-opaque" }, [sideIconGlyph, sideTitle, sideActions]);
const sideFindBar = el("div", { "data-testid": "pane-find-bar" });
const sideImg = el("img", { src: "blob:http://localhost/poster-frame", alt: "fallback-alt" });
sideImg.naturalWidth = 800;
sideImg.naturalHeight = 600;
animImgStates.set(sideImg, { origSrc: "https://example.local/files/arch_diagram.webp" });
const sideHint = el("div", { "data-testid": "image-comment-hint", text: "Drag to comment on image" });
const sideView = el("div", { "data-testid": "artifact-view" }, [sideHint, sideImg]);
const sideBody = el("div", { "data-side-panel-body": "1" }, [sideView]);
const sidePanel = el("div", {}, [sideHeader, sideFindBar, sideBody]);
document.body.appendChild(sidePanel);

syncImageViewerPreviewButtons();

const btn1 = sideActions.querySelector('[data-testid="mgy-image-preview-btn"]');
assert(btn1, "Scenario 1: preview button must be mounted in side panel header");
assert.strictEqual(btn1.nextElementSibling, sideOverflow, "Scenario 1: preview button must be immediately before more-actions-overflow");
assert.strictEqual(btn1.getAttribute("data-mgy-ai-ui"), "1");
assert.strictEqual(btn1.getAttribute("data-mgy-tip"), "Preview image");
assert.strictEqual(btn1.getAttribute("aria-label"), "Preview image");
assert.strictEqual(btn1.getAttribute("title"), null, "Scenario 1: must not set native title attribute");

btn1.click();
assert.strictEqual(hideTipCount, 1, "Scenario 1: click must hide global tooltip");
assert.strictEqual(modalCalls.length, 1);
assert.strictEqual(modalCalls[0].src, "https://example.local/files/arch_diagram.webp", "Scenario 1: must prefer animImgStates.origSrc");
assert.strictEqual(modalCalls[0].mediaType, "image");
assert.strictEqual(modalCalls[0].originalFilePath, "arch_diagram.webp");
assert.strictEqual(modalCalls[0].itemKey, "https://example.local/files/arch_diagram.webp");
assert.strictEqual(modalCalls[0].finalFocus, btn1);

// Dynamic update in same viewer (switching to another image without recreating button)
animImgStates.delete(sideImg);
sideImg.setAttribute("src", "https://example.local/files/diagram_v2.png");
sideTitle.textContent = "diagram_v2.png";
syncImageViewerPreviewButtons();
btn1.click();
assert.strictEqual(modalCalls.length, 2);
assert.strictEqual(modalCalls[1].src, "https://example.local/files/diagram_v2.png");
assert.strictEqual(modalCalls[1].originalFilePath, "diagram_v2.png");

// Scenario 2a: Standalone Editor (artifact-editor-header)
const edOverflow = el("button", { "data-testid": "more-actions-overflow" });
const edActions = el("div", {}, [edOverflow]);
const edTitle = el("span", { text: "standalone_mock.png" });
const edHeader = el("div", { "data-testid": "artifact-editor-header" }, [el("div", {}, [edTitle, edActions])]);
const edImg = el("img", { src: "https://example.local/standalone_mock.png", alt: "standalone_mock.png" });
edImg.naturalWidth = 640;
edImg.naturalHeight = 480;
const edView = el("div", { "data-testid": "artifact-view" }, [edHeader, edImg]);
document.body.appendChild(edView);

// Scenario 2b: Image File Viewer (image-file-viewer)
const fvOverflow = el("button", { "data-testid": "more-actions-overflow" });
const fvActions = el("div", {}, [fvOverflow]);
const fvHeader = el("div", { "aria-label": "file viewer header" }, [el("span", { text: "photo.jpg" }), fvActions]);
const fvImg = el("img", { src: "https://example.local/photo.jpg", alt: "photo.jpg" });
fvImg.naturalWidth = 1024;
fvImg.naturalHeight = 768;
const fvView = el("div", { "data-testid": "image-file-viewer" }, [fvImg]);
const fvWrap = el("div", {}, [fvHeader, fvView]);
document.body.appendChild(fvWrap);

syncImageViewerPreviewButtons();

const btn2a = edActions.querySelector('[data-testid="mgy-image-preview-btn"]');
assert(btn2a, "Scenario 2a: standalone editor must mount preview button");
assert.strictEqual(btn2a.nextElementSibling, edOverflow);
btn2a.click();
assert.strictEqual(modalCalls[2].src, "https://example.local/standalone_mock.png");
assert.strictEqual(modalCalls[2].originalFilePath, "standalone_mock.png");

const btn2b = fvActions.querySelector('[data-testid="mgy-image-preview-btn"]');
assert(btn2b, "Scenario 2b: image-file-viewer must mount preview button");
assert.strictEqual(btn2b.nextElementSibling, fvOverflow);
btn2b.click();
assert.strictEqual(modalCalls[3].src, "https://example.local/photo.jpg");
assert.strictEqual(modalCalls[3].originalFilePath, "photo.jpg");

// Scenario 3: Markdown Artifact with embedded <img> must NOT mount preview button
const mdOverflow = el("button", { "data-testid": "more-actions-overflow" });
const mdActions = el("div", {}, [mdOverflow]);
const mdHeader = el("div", { "data-testid": "artifact-editor-header" }, [el("div", {}, [el("span", { text: "README.md" }), mdActions])]);
const mdImg = el("img", { src: "https://example.local/inline_chart.png" });
mdImg.naturalWidth = 800;
mdImg.naturalHeight = 400;
const mdRoot = el("div", { "data-markdown-root": "1" }, [mdImg]);
const mdView = el("div", { "data-testid": "artifact-view" }, [mdHeader, mdRoot]);
document.body.appendChild(mdView);

syncImageViewerPreviewButtons();
assert.strictEqual(mdActions.querySelector('[data-testid="mgy-image-preview-btn"]'), null, "Scenario 3: Markdown artifact must not mount preview button");

// Scenario 4: Switching side panel from image tab to Markdown tab cleans up button in reused header
sideImg.remove();
sideHint.remove();
sideView.appendChild(el("div", { "data-markdown-root": "1" }, [el("p", { text: "Doc content" })]));
syncImageViewerPreviewButtons();
assert.strictEqual(sideActions.querySelector('[data-testid="mgy-image-preview-btn"]'), null, "Scenario 4: switching to non-image tab must remove preview button from reused header");

// Also verify hiding standalone image viewer cleans up its button
fvView.style.display = "none";
syncImageViewerPreviewButtons();
assert.strictEqual(fvActions.querySelector('[data-testid="mgy-image-preview-btn"]'), null, "Scenario 4b: hidden image viewer must clean up preview button");

process.stdout.write("OK");
`

	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(harness)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("image viewer preview button DOM behavioral test failed: err=%v out=%s", err, string(out))
	}
}

func TestDesktopPowerToolsImageViewerPreviewV242ZoomableViewportAndBuiltinLightbox(t *testing.T) {
	js := desktopPowerToolsScriptRaw

	// Static contract checks for built-in fullscreen lightbox & breadcrumb filename support.
	for _, want := range []string{
		`#mgy-media-lightbox-root {`,
		`openBuiltinImagePreviewModal`,
		`closeBuiltinImagePreviewModal`,
		`openUnifiedImagePreview`,
		`[data-testid="breadcrumb-segment"]`,
		`media-viewport-toolbar`,
		`previewClose:`,
		`previewDownload:`,
		`previewZoomIn:`,
		`previewZoomOut:`,
		`previewZoomReset:`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("desktop_power_tools.js missing Antigravity 2.42+ preview lightbox contract %q", want)
		}
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping Antigravity 2.42+ DOM behavioral checks")
	}

	startMarker := `// ---- Image Viewer Top-Bar Preview Button (Unified MediaModal Lightbox) ----`
	endMarker := `// ---- Boot & Lifecycle ----`
	startIdx := strings.Index(js, startMarker)
	endIdx := strings.Index(js, endMarker)
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatalf("could not slice image viewer preview button section from desktop_power_tools.js")
	}
	snippet := js[startIdx:endIdx]

	harness := `
const assert = require("assert");

class MockClassList {
  constructor(el) { this.el = el; this.set = new Set(); }
  add(...cs) { for (const c of cs) if (c) this.set.add(c); this.el.attrs.set("class", [...this.set].join(" ")); }
  remove(...cs) { for (const c of cs) this.set.delete(c); this.el.attrs.set("class", [...this.set].join(" ")); }
  toggle(c, force) {
    const next = typeof force === "boolean" ? force : !this.set.has(c);
    if (next) this.set.add(c); else this.set.delete(c);
    this.el.attrs.set("class", [...this.set].join(" "));
    return next;
  }
  contains(c) { return this.set.has(c); }
}

class MockElement {
  constructor(tag, doc) {
    this.nodeType = 1;
    this.tagName = String(tag || "div").toUpperCase();
    this.ownerDocument = doc;
    this.parentElement = null;
    this.children = [];
    this.attrs = new Map();
    this.style = {};
    this.dataset = {};
    this.hidden = false;
    this.disabled = false;
    this.listeners = new Map();
    this.classList = new MockClassList(this);
    this._text = "";
    this._innerHTML = "";
    this.naturalWidth = 0;
    this.naturalHeight = 0;
    this.currentSrc = "";
    this.focusCount = 0;
    this._rect = null;
  }
  get parentNode() { return this.parentElement; }
  get isConnected() {
    let cur = this;
    while (cur) {
      if (cur === this.ownerDocument.body || cur === this.ownerDocument.documentElement) return true;
      cur = cur.parentElement;
    }
    return false;
  }
  get firstElementChild() { return this.children[0] || null; }
  get lastElementChild() { return this.children.length ? this.children[this.children.length - 1] : null; }
  get previousElementSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.children.indexOf(this);
    return idx > 0 ? this.parentElement.children[idx - 1] : null;
  }
  get nextElementSibling() {
    if (!this.parentElement) return null;
    const idx = this.parentElement.children.indexOf(this);
    return idx >= 0 && idx + 1 < this.parentElement.children.length ? this.parentElement.children[idx + 1] : null;
  }
  get className() { return this.attrs.get("class") || ""; }
  set className(v) {
    this.attrs.set("class", String(v || ""));
    this.classList.set = new Set(String(v || "").split(/\s+/).filter(Boolean));
  }
  get src() { return this.attrs.get("src") || ""; }
  set src(v) { this.attrs.set("src", String(v || "")); }
  get textContent() {
    if (this.children.length === 0) return this._text;
    return this._text + this.children.map((c) => c.textContent).join("");
  }
  set textContent(v) {
    this.children = [];
    this._text = String(v || "");
  }
  get innerHTML() { return this._innerHTML; }
  set innerHTML(v) { this._innerHTML = String(v || ""); }
  get outerHTML() {
    const tag = this.tagName.toLowerCase();
    const attrStr = [...this.attrs.entries()].map(([k, v]) => k + '="' + v + '"').join(" ");
    const open = attrStr ? "<" + tag + " " + attrStr + ">" : "<" + tag + ">";
    const body = this._innerHTML || this.children.map((c) => c.outerHTML).join("") || this._text;
    return open + body + "</" + tag + ">";
  }
  focus() { this.focusCount++; }
  getBoundingClientRect() {
    return this._rect || { left: 0, top: 0, width: 1200, height: 800 };
  }
  setAttribute(k, v) {
    if (k === "class") { this.className = v; return; }
    this.attrs.set(k, String(v));
  }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  hasAttribute(k) { return this.attrs.has(k); }
  appendChild(child) {
    if (child.parentElement) child.remove();
    child.parentElement = this;
    this.children.push(child);
    return child;
  }
  insertBefore(node, ref) {
    if (node.parentElement) node.remove();
    node.parentElement = this;
    if (!ref) { this.children.push(node); return node; }
    const idx = this.children.indexOf(ref);
    if (idx < 0) this.children.push(node);
    else this.children.splice(idx, 0, node);
    return node;
  }
  remove() {
    if (!this.parentElement) return;
    const idx = this.parentElement.children.indexOf(this);
    if (idx >= 0) this.parentElement.children.splice(idx, 1);
    this.parentElement = null;
  }
  contains(other) {
    let cur = other;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentElement;
    }
    return false;
  }
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }
  removeEventListener(type, fn) {
    const arr = this.listeners.get(type);
    if (!arr) return;
    const idx = arr.indexOf(fn);
    if (idx >= 0) arr.splice(idx, 1);
  }
  dispatchEvent(ev) {
    if (!ev.target) ev.target = this;
    const fns = [...(this.listeners.get(ev.type) || [])];
    for (const fn of fns) fn(ev);
  }
  click() {
    let prevented = false, stopped = false;
    this.dispatchEvent({
      type: "click",
      target: this,
      preventDefault() { prevented = true; },
      stopPropagation() { stopped = true; },
    });
    return { prevented, stopped };
  }
  matches(selector) {
    const parts = selector.split(",").map((s) => s.trim()).filter(Boolean);
    return parts.some((sel) => matchSingle(this, sel));
  }
  closest(selector) {
    let cur = this;
    while (cur && cur.nodeType === 1) {
      if (cur.matches(selector)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }
  querySelectorAll(selector) {
    const res = [];
    const walk = (node) => {
      for (const ch of node.children) {
        if (ch.matches(selector)) res.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return res;
  }
  querySelector(selector) {
    const all = this.querySelectorAll(selector);
    return all.length ? all[0] : null;
  }
}

function matchSingle(el, sel) {
  if (sel.includes(":not(")) {
    const [base, rest] = sel.split(":not(");
    const neg = rest.replace(/\)$/, "");
    return (!base || matchSingle(el, base)) && !matchSingle(el, neg);
  }
  if (sel.startsWith("#")) return el.getAttribute("id") === sel.slice(1);
  if (sel.startsWith(".")) return el.classList.contains(sel.slice(1));
  if (sel.startsWith("[")) {
    const mEq = sel.match(/^\[([^=\]*~]+)="([^"]*)"\]$/);
    if (mEq) return el.getAttribute(mEq[1]) === mEq[2];
    const mSub = sel.match(/^\[([^=\]*~]+)\*="([^"]*)"\]$/);
    if (mSub) return String(el.getAttribute(mSub[1]) || "").includes(mSub[2]);
    const mPres = sel.match(/^\[([^\]]+)\]$/);
    if (mPres) return el.hasAttribute(mPres[1]);
    return false;
  }
  return el.tagName.toLowerCase() === sel.toLowerCase();
}

const docListeners = new Map();
const document = {
  documentElement: null,
  body: null,
  createElement(tag) { return new MockElement(tag, document); },
  querySelectorAll(sel) { return document.body.querySelectorAll(sel); },
  querySelector(sel) { return document.body.querySelector(sel); },
  addEventListener(type, fn) {
    if (!docListeners.has(type)) docListeners.set(type, []);
    docListeners.get(type).push(fn);
  },
  removeEventListener(type, fn) {
    const arr = docListeners.get(type);
    if (!arr) return;
    const idx = arr.indexOf(fn);
    if (idx >= 0) arr.splice(idx, 1);
  },
  dispatchEvent(ev) {
    const fns = [...(docListeners.get(ev.type) || [])];
    for (const fn of fns) fn(ev);
  },
};
document.documentElement = new MockElement("html", document);
document.body = new MockElement("body", document);
document.documentElement.appendChild(document.body);

// Simulate Antigravity 2.42+ where upstream main.js did NOT inject window.__mgyOpenMediaModal!
let pendingRaf = [];
let pendingTimers = [];
const window = {
  innerWidth: 1440,
  innerHeight: 900,
  requestAnimationFrame(fn) { pendingRaf.push(fn); return pendingRaf.length; },
};
function setTimeout(fn) { pendingTimers.push(fn); return pendingTimers.length; }
const animImgStates = new WeakMap();
const ICONS = { previewImage: '<svg width="18" height="18"></svg>' };
const T = {
  previewImage: "预览图片",
  previewClose: "关闭",
  previewDownload: "下载",
  previewZoomIn: "放大",
  previewZoomOut: "缩小",
  previewZoomReset: "重置缩放",
};
let hideTipCount = 0;
function hideGlobalTooltip() { hideTipCount++; }
function resolveImgTargetSrc(img) {
  if (!img) return "";
  const attrSrc = img.getAttribute("src") || "";
  if (!img.hasAttribute("srcset") && attrSrc) return img.src || attrSrc;
  return img.currentSrc || attrSrc || "";
}

` + snippet + `

function el(tag, attrs, children) {
  const n = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "text") n.textContent = v;
      else n.setAttribute(k, v);
    }
  }
  if (children) {
    for (const c of children) n.appendChild(c);
  }
  return n;
}

// Verify fallback bridge was auto-installed when upstream main.js did not define __mgyOpenMediaModal
assert.strictEqual(typeof window.__mgyOpenMediaModal, "function", "fallback __mgyOpenMediaModal must be auto-registered");
assert.strictEqual(window.__mgyOpenMediaModal.__isMgyBuiltinFallback, true);

// Build exact Antigravity 2.42+ File Panel DOM:
// Breadcrumb header: AnGe-Chrome > docs > screenshots > settings-dark.png + action buttons (⋮, ↻)
const crumb1 = el("button", { "data-testid": "breadcrumb-segment", text: "AnGe-Chrome" });
const crumb2 = el("button", { "data-testid": "breadcrumb-segment", text: "docs" });
const crumb3 = el("button", { "data-testid": "breadcrumb-segment", text: "screenshots" });
const crumbIcon = el("span", { class: "google-symbols", "aria-hidden": "true", text: "image" });
const crumb4Label = el("span", { class: "truncate", text: "settings-dark.png" });
const crumb4 = el("button", { "data-testid": "breadcrumb-segment" }, [crumbIcon, crumb4Label]);
const breadcrumbs = el("div", { class: "flex items-center" }, [crumb1, crumb2, crumb3, crumb4]);

const overflowBtn = el("button", { "data-testid": "more-actions-overflow" });
const refreshBtn = el("button", { "data-testid": "artifact-refresh" });
const headerActions = el("div", { class: "flex items-center" }, [overflowBtn, refreshBtn]);
const panelHeader = el("div", { class: "flex items-center justify-between" }, [breadcrumbs, headerActions]);

// zoomable-media-viewport -> media-viewport-toolbar + media-viewport-stage -> media-transform-layer -> image-file-viewer
const blobSrc = "blob:null/9f8e7d6c-settings-dark";
const targetImg = el("img", {
  src: blobSrc,
  alt: "",
  class: "max-w-full h-auto object-contain block",
});
targetImg.naturalWidth = 1920;
targetImg.naturalHeight = 1080;

const imgCrosshairWrap = el("div", { class: "relative select-none inline-block cursor-crosshair" }, [targetImg]);
const commentHint = el("p", { "data-testid": "image-comment-hint", text: "拖动即可选择要评论的区域" });
const innerCol = el("div", { class: "flex w-full flex-col items-center gap-2.5 py-3" }, [commentHint, imgCrosshairWrap]);
const imageFileViewer = el("div", { "data-testid": "image-file-viewer" }, [innerCol]);
const transformLayer = el("div", { "data-testid": "media-transform-layer" }, [imageFileViewer]);

let stageCaptureClicks = 0;
const viewportStage = el("div", { "data-testid": "media-viewport-stage" }, [transformLayer]);
viewportStage.addEventListener("click", () => { stageCaptureClicks++; });
const viewportToolbar = el("div", { "data-testid": "media-viewport-toolbar" }, [el("button", { text: "100%" })]);
const zoomableViewport = el("div", { "data-testid": "zoomable-media-viewport" }, [viewportToolbar, viewportStage]);
const sideBody = el("div", { "data-side-panel-body": "1" }, [zoomableViewport]);
const filePanel = el("div", {}, [panelHeader, sideBody]);
document.body.appendChild(filePanel);

syncImageViewerPreviewButtons();

// 1. Button must mount in panelHeader before more-actions-overflow, NOT inside media-viewport-toolbar
assert.strictEqual(viewportToolbar.querySelector('[data-testid="mgy-image-preview-btn"]'), null, "must not mount inside media-viewport-toolbar");
const previewBtn = headerActions.querySelector('[data-testid="mgy-image-preview-btn"]');
assert(previewBtn, "preview button must mount in Antigravity 2.42+ breadcrumb header");
assert.strictEqual(previewBtn.nextElementSibling, overflowBtn, "preview button must sit directly to the left of ⋮");
assert.strictEqual(previewBtn.getAttribute("data-mgy-tip"), "预览图片");

// Verify upstream image region-comment click on viewportStage remains untouched
viewportStage.click();
assert.strictEqual(stageCaptureClicks, 1, "upstream media-viewport-stage region comment handler must remain intact");

// 2. Click "预览图片" -> built-in fullscreen lightbox MUST open with target blob: src & "settings-dark.png" filename
previewBtn.click();
assert.strictEqual(hideTipCount, 1);

let lightboxRoot = document.querySelector("#mgy-media-lightbox-root");
assert(lightboxRoot, "clicking 预览图片 must mount #mgy-media-lightbox-root when upstream __mgyOpenMediaModal is missing");
let modal = lightboxRoot.querySelector('[data-testid="media-modal"]');
assert(modal, "lightbox must expose [data-testid=media-modal]");
let modalImg = modal.querySelector('[data-testid="media-modal-image"]');
assert(modalImg, "lightbox must render [data-testid=media-modal-image]");
assert.strictEqual(modalImg.getAttribute("src"), blobSrc, "lightbox image must render exact blob: src");
const filenamePill = modal.querySelector('[data-testid="media-modal-filename"]');
assert(filenamePill, "lightbox must render filename pill");
assert.strictEqual(filenamePill.textContent, "settings-dark.png", "must extract last breadcrumb segment settings-dark.png, not AnGe-Chrome");

// 3. Test zoom-in button, wheel zoom, and zoom-reset button
const stage = modal.querySelector('[data-testid="media-modal-stage"]');
const zoomInBtn = modal.querySelector('[data-testid="media-modal-zoom-in"]');
const zoomResetBtn = modal.querySelector('[data-testid="media-modal-zoom-reset"]');
assert.strictEqual(stage.getAttribute("data-mgy-zoom"), "1");
assert.strictEqual(zoomResetBtn.textContent, "100%");

zoomInBtn.click();
assert.strictEqual(stage.getAttribute("data-mgy-zoom"), "1.25");
assert.strictEqual(zoomResetBtn.textContent, "125%");
assert(modalImg.style.transform.includes("scale(1.25)"), "transform must reflect 1.25x zoom");

stage.dispatchEvent({
  type: "wheel",
  deltaMode: 0,
  deltaY: -120,
  clientX: 600,
  clientY: 400,
  preventDefault() {},
  stopPropagation() {},
});
assert(parseFloat(stage.getAttribute("data-mgy-zoom")) > 1.25, "wheel scroll up must zoom in further");

zoomResetBtn.click();
assert.strictEqual(stage.getAttribute("data-mgy-zoom"), "1");
assert.strictEqual(zoomResetBtn.textContent, "100%");
assert.strictEqual(modalImg.style.transform, "scale(1) translate(0px, 0px)");

// 4. Close via backdrop click and verify focus returns to previewBtn
const backdrop = lightboxRoot.querySelector('[data-testid="modal-backdrop"]');
const prevFocusCount = previewBtn.focusCount;
backdrop.click();
assert.strictEqual(document.querySelector("#mgy-media-lightbox-root"), null, "clicking backdrop must close lightbox");
assert.strictEqual(previewBtn.focusCount, prevFocusCount + 1, "closing lightbox must restore focus to trigger button");

// 5. Re-open and close via Escape key
previewBtn.click();
assert(document.querySelector("#mgy-media-lightbox-root"), "second click must re-open lightbox");
document.dispatchEvent({
  type: "keydown",
  key: "Escape",
  preventDefault() {},
  stopPropagation() {},
  stopImmediatePropagation() {},
});
assert.strictEqual(document.querySelector("#mgy-media-lightbox-root"), null, "pressing Escape must close lightbox");

// 6. React re-mount of image-file-viewer inside persistent header BEFORE next rAF sync, plus inline <svg> preview
zoomableViewport.remove();
crumb4Label.textContent = "brand-icon.svg";
const inlineSvg = el("svg", { viewBox: "0 0 240 120", width: "240", height: "120" }, [
  el("circle", { cx: "60", cy: "60", r: "48" }),
]);
const newViewer = el("div", { "data-testid": "image-file-viewer" }, [inlineSvg]);
const newViewport = el("div", { "data-testid": "zoomable-media-viewport" }, [
  el("div", { "data-testid": "media-viewport-stage" }, [
    el("div", { "data-testid": "media-transform-layer" }, [newViewer]),
  ]),
]);
sideBody.appendChild(newViewport);

// Click previewBtn IMMEDIATELY without calling syncImageViewerPreviewButtons() first
previewBtn.click();
lightboxRoot = document.querySelector("#mgy-media-lightbox-root");
assert(lightboxRoot, "clicking preview button after React re-mount & inline SVG must dynamically re-bind and open lightbox");
modalImg = lightboxRoot.querySelector('[data-testid="media-modal-image"]');
assert(modalImg.getAttribute("src").startsWith("data:image/svg+xml;charset=utf-8,"), "inline <svg> must serialize to data:image/svg+xml URL");
assert(decodeURIComponent(modalImg.getAttribute("src")).includes("xmlns="), "serialized SVG must include xmlns");
assert.strictEqual(lightboxRoot.querySelector('[data-testid="media-modal-filename"]').textContent, "brand-icon.svg");
lightboxRoot.querySelector('[data-testid="media-modal-close"]').click();
assert.strictEqual(document.querySelector("#mgy-media-lightbox-root"), null, "close button must close lightbox");

// 7. Fallback when upstream __MGY_MEDIA_MODAL_HOST_COMP__ exists but upstream 2.42+ MediaModal silently renders nothing
window.__MGY_MEDIA_MODAL_HOST_COMP__ = function () {};
let brokenUpstreamCalls = 0;
window.__mgyOpenMediaModal = function () { brokenUpstreamCalls++; /* renders no [data-testid="media-modal"] */ };
previewBtn.click();
assert.strictEqual(brokenUpstreamCalls, 1);
while (pendingRaf.length) pendingRaf.shift()();
while (pendingTimers.length) pendingTimers.shift()();
assert(document.querySelector("#mgy-media-lightbox-root"), "must fall back to built-in lightbox when upstream MediaModal fails to mount visible modal");
closeBuiltinImagePreviewModal();

process.stdout.write("OK");
`

	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(harness)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("Antigravity 2.42+ zoomable-media-viewport preview button regression test failed: err=%v out=%s", err, string(out))
	}
}

func TestDesktopQuotaResetTimeAtRounded100Percent(t *testing.T) {
	ai := desktopAIAssistScriptRaw
	pt := desktopPowerToolsScriptRaw

	// 1. Regression guard: renderQuotaCard must NOT gate formatShortCountdown(bk.resetTime) behind pct < 100.
	if strings.Contains(ai, "pct < 100 ? formatShortCountdown") {
		t.Fatalf("desktop_ai_assist.js must not hide valid future resetTime when Math.round(frac * 100) === 100")
	}
	if !strings.Contains(ai, "const cd = formatShortCountdown(bk.resetTime);") {
		t.Fatalf("desktop_ai_assist.js renderQuotaCard must compute cd directly from formatShortCountdown(bk.resetTime)")
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping JS syntax and quota DOM behavioral checks")
	}

	// 2. Full-file syntax checks via Node for both modified desktop scripts.
	for name, src := range map[string]string{
		"desktop_ai_assist.js":   ai,
		"desktop_power_tools.js": pt,
	} {
		syntaxCmd := exec.Command(nodeBin, "--check", "-")
		syntaxCmd.Stdin = strings.NewReader(src)
		if out, err := syntaxCmd.CombinedOutput(); err != nil {
			t.Fatalf("%s syntax check failed: %v\n%s", name, err, string(out))
		}
	}

	// 3. Slice real sidebar quota helpers + renderQuotaCard from desktop_ai_assist.js,
	//    and real fmtCountdown + renderAccountBucketRow from desktop_power_tools.js.
	aiHelperStart := strings.Index(ai, "function shortGroupName(rawName)")
	aiHelperEnd := strings.Index(ai, "function ensureDockStyles()")
	if aiHelperStart < 0 || aiHelperEnd <= aiHelperStart {
		t.Fatalf("could not slice quota helper functions from desktop_ai_assist.js")
	}
	aiRenderStart := strings.Index(ai, "function renderQuotaCard()")
	aiRenderEnd := strings.Index(ai, "async function fetchQuotaSummary(forceRefresh)")
	if aiRenderStart < 0 || aiRenderEnd <= aiRenderStart {
		t.Fatalf("could not slice renderQuotaCard from desktop_ai_assist.js")
	}

	ptUtilStart := strings.Index(pt, "function esc(s)")
	ptUtilEnd := strings.Index(pt, "function getActiveCascadeId()")
	if ptUtilStart < 0 || ptUtilEnd <= ptUtilStart {
		t.Fatalf("could not slice fmtCountdown utilities from desktop_power_tools.js")
	}
	ptRowStart := strings.Index(pt, "function renderAccountBucketRow(")
	ptRowEnd := strings.Index(pt, "function getCockpitNavMeta()")
	if ptRowStart < 0 || ptRowEnd <= ptRowStart {
		t.Fatalf("could not slice renderAccountBucketRow from desktop_power_tools.js")
	}

	harness := `
const assert = require("assert");

class MockClassList {
  constructor(el) { this.el = el; this.set = new Set(); }
  add(...cs) { for (const c of cs) if (c) this.set.add(c); this.el.attrs.set("class", [...this.set].join(" ")); }
  remove(...cs) { for (const c of cs) this.set.delete(c); this.el.attrs.set("class", [...this.set].join(" ")); }
  toggle(c, force) {
    const on = force === undefined ? !this.set.has(c) : !!force;
    if (on) this.set.add(c); else this.set.delete(c);
    this.el.attrs.set("class", [...this.set].join(" "));
    return on;
  }
  contains(c) { return this.set.has(c); }
}

class MockEl {
  constructor(tag) {
    this.nodeType = 1;
    this.tagName = String(tag || "div").toUpperCase();
    this.id = "";
    this.attrs = new Map();
    this.style = {};
    this.disabled = false;
    this.children = [];
    this.parentElement = null;
    this.classList = new MockClassList(this);
    this._text = "";
  }
  get className() { return this.attrs.get("class") || ""; }
  set className(v) {
    this.attrs.set("class", String(v || ""));
    this.classList.set = new Set(String(v || "").split(/\s+/).filter(Boolean));
  }
  get textContent() {
    if (!this.children.length) return this._text;
    return this._text + this.children.map((c) => c.textContent).join("");
  }
  set textContent(v) {
    this._text = String(v == null ? "" : v);
    this.children = [];
  }
  setAttribute(k, v) {
    if (k === "id") this.id = String(v);
    if (k === "class") { this.className = v; return; }
    this.attrs.set(k, String(v));
  }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  removeAttribute(k) { this.attrs.delete(k); }
  appendChild(ch) {
    ch.parentElement = this;
    this.children.push(ch);
    return ch;
  }
  querySelectorAll(cls) {
    const target = cls.startsWith(".") ? cls.slice(1) : "";
    const out = [];
    const walk = (n) => {
      for (const ch of n.children) {
        if (target && ch.classList.contains(target)) out.push(ch);
        walk(ch);
      }
    };
    walk(this);
    return out;
  }
  querySelector(cls) { return this.querySelectorAll(cls)[0] || null; }
}

const byId = new Map();
function makeIdEl(tag, id) {
  const e = new MockEl(tag);
  e.id = id;
  byId.set(id, e);
  return e;
}
const cardEl = makeIdEl("div", "mgy-desktop-quota-card");
const bodyEl = makeIdEl("div", "mgy-desktop-quota-body");
const summaryEl = makeIdEl("span", "mgy-desktop-quota-summary");
const compactEl = makeIdEl("button", "mgy-desktop-quota-compact");
const titleEl = makeIdEl("span", "mgy-desktop-quota-title");
const refreshEl = makeIdEl("button", "mgy-desktop-quota-refresh");

const FIXED_NOW = Date.parse("2026-12-20T01:39:00Z");
const window = { __mgyServerNow: () => FIXED_NOW };
const document = {
  createElement: (tag) => new MockEl(tag),
  getElementById: (id) => byId.get(id) || null
};

let IS_EN = false, IS_TR = false, IS_JA = false, IS_ZH_HANT = false;
const QL = {
  title: "模型剩余额度",
  w5h: "5小时",
  wWeek: "每周",
  loading: "读取中...",
  unavailable: "暂不可用"
};
const quotaState = {
  collapsed: false,
  loading: false,
  error: "",
  groups: []
};

` + ai[aiHelperStart:aiHelperEnd] + "\n" + ai[aiRenderStart:aiRenderEnd] + "\n" + pt[ptUtilStart:ptUtilEnd] + "\n" + pt[ptRowStart:ptRowEnd] + `

// Scenario A (live telemetry from user report):
// - gemini-5h: remainingFraction 0.99641347 (99.6% -> rounds to 100%) with valid future resetTime
// - gemini-weekly: remainingFraction 0.99910337 (99.9% -> rounds to 100%) with valid future resetTime
// - 3p-weekly: remainingFraction 0.08446912 (8.4% -> 8%) with valid future resetTime
// - 3p-5h: remainingFraction 1 with omitted/empty resetTime
quotaState.groups = [
  {
    displayName: "Gemini 模型群",
    buckets: [
      { bucketId: "gemini-weekly", remainingFraction: 0.99910337, resetTime: "2026-12-27T00:19:49Z" },
      { bucketId: "gemini-5h", remainingFraction: 0.99641347, resetTime: "2026-12-20T06:06:45Z" }
    ]
  },
  {
    displayName: "Claude 与 GPT 模型群",
    buckets: [
      { bucketId: "3p-weekly", remainingFraction: 0.08446912, resetTime: "2026-12-26T07:06:14Z" },
      { bucketId: "3p-5h", remainingFraction: 1 }
    ]
  }
];

renderQuotaCard();

const groups = bodyEl.querySelectorAll(".mgy-dock-qgroup");
assert.strictEqual(groups.length, 2, "must render Gemini and Claude/GPT quota groups");

const geminiRows = groups[0].querySelectorAll(".mgy-dock-qrow");
assert.strictEqual(geminiRows.length, 2);
// 5h sorted before weekly
assert.strictEqual(geminiRows[0].querySelector(".mgy-dock-qwin").textContent, "5小时");
assert.strictEqual(geminiRows[0].querySelector(".mgy-dock-qval").textContent, "100%");
assert.strictEqual(geminiRows[0].querySelector(".mgy-dock-qcd").textContent, "4时27分", "99.6% rounded to 100% MUST still display future reset countdown");

assert.strictEqual(geminiRows[1].querySelector(".mgy-dock-qwin").textContent, "每周");
assert.strictEqual(geminiRows[1].querySelector(".mgy-dock-qval").textContent, "100%");
assert.strictEqual(geminiRows[1].querySelector(".mgy-dock-qcd").textContent, "6天22时", "99.9% rounded to 100% MUST still display future reset countdown");

const claudeRows = groups[1].querySelectorAll(".mgy-dock-qrow");
assert.strictEqual(claudeRows.length, 2);
assert.strictEqual(claudeRows[0].querySelector(".mgy-dock-qwin").textContent, "5小时");
assert.strictEqual(claudeRows[0].querySelector(".mgy-dock-qval").textContent, "100%");
assert.strictEqual(claudeRows[0].querySelector(".mgy-dock-qcd").textContent, "", "100% without resetTime MUST NOT render bogus reset time");

assert.strictEqual(claudeRows[1].querySelector(".mgy-dock-qwin").textContent, "每周");
assert.strictEqual(claudeRows[1].querySelector(".mgy-dock-qval").textContent, "8%");
assert.strictEqual(claudeRows[1].querySelector(".mgy-dock-qcd").textContent, "6天5时");

// Collapsed compact summary cells for Scenario A
const compactRows = compactEl.querySelectorAll(".mgy-dock-qcompact-row");
assert.strictEqual(compactRows.length, 2);
const gemCompactUnits = compactRows[0].querySelectorAll(".mgy-dock-qcompact-unit").map((n) => n.textContent);
assert.deepStrictEqual(gemCompactUnits, ["4/5h", "6/7d"]);
const claudeCompactUnits = compactRows[1].querySelectorAll(".mgy-dock-qcompact-unit").map((n) => n.textContent);
assert.deepStrictEqual(claudeCompactUnits, ["5/5h", "6/7d"]);

// Verify 99.6% WITHOUT resetTime is NOT misclassified as full unconsumed 5/5h by formatCompactWindowRatio
assert.strictEqual(
  formatCompactWindowRatio({ bucketId: "gemini-5h", remainingFraction: 0.99641347, resetTime: "" }, true, false),
  "5h",
  "partially used 99.6% without resetTime must not be misjudged as unconsumed 5/5h via Math.round"
);

// Scenario B: remainingFraction === 1 WITH an explicit valid future resetTime, plus <60s future resetTime and empty/past resetTime
quotaState.groups = [
  {
    displayName: "Gemini Models",
    buckets: [
      { bucketId: "gemini-5h", remainingFraction: 1, resetTime: "2026-12-20T06:14:30Z" },
      { bucketId: "gemini-weekly", remainingFraction: 1, resetTime: "2026-12-20T01:39:30Z" }
    ]
  },
  {
    displayName: "Claude & GPT",
    buckets: [
      { bucketId: "3p-5h", remainingFraction: 1, resetTime: "" },
      { bucketId: "3p-weekly", remainingFraction: 1, resetTime: "2026-12-20T01:30:00Z" }
    ]
  }
];
renderQuotaCard();
const groupsB = bodyEl.querySelectorAll(".mgy-dock-qgroup");
const gemRowsB = groupsB[0].querySelectorAll(".mgy-dock-qrow");
assert.strictEqual(gemRowsB[0].querySelector(".mgy-dock-qval").textContent, "100%");
assert.strictEqual(gemRowsB[0].querySelector(".mgy-dock-qcd").textContent, "4时35分", "remainingFraction===1 with valid future resetTime MUST display countdown");
assert.strictEqual(gemRowsB[1].querySelector(".mgy-dock-qval").textContent, "100%");
assert.strictEqual(gemRowsB[1].querySelector(".mgy-dock-qcd").textContent, "<1分", "remainingFraction===1 with <60s future resetTime MUST display <1分");

const claudeRowsB = groupsB[1].querySelectorAll(".mgy-dock-qrow");
assert.strictEqual(claudeRowsB[0].querySelector(".mgy-dock-qcd").textContent, "", "empty resetTime must stay empty");
assert.strictEqual(claudeRowsB[1].querySelector(".mgy-dock-qcd").textContent, "", "expired past resetTime must stay empty");

// Scenario C: Unified Settings Center renderAccountBucketRow (/api/v1/cockpit/quotas payload)
const htmlGem5h = renderAccountBucketRow("5 小时", {
  remaining_fraction: 0.99641347,
  remaining_percent: 99.6,
  reset_time: "2026-12-20T06:06:45Z",
  reset_friendly: "4h 27m"
}, false);
assert.ok(htmlGem5h.includes(">100%<"), "99.6% rounds to 100% in badge");
assert.ok(htmlGem5h.includes('<span class="mgy-acct-qcd">4时27分</span>'), "99.6% in Settings Center must render reset countdown");

const htmlGemWeek = renderAccountBucketRow("每周", {
  remaining_fraction: 0.99910337,
  remaining_percent: 99.9,
  reset_time: "2026-12-27T00:19:49Z",
  reset_friendly: "6d 22h 40m"
}, false);
assert.ok(htmlGemWeek.includes(">100%<"));
assert.ok(htmlGemWeek.includes('<span class="mgy-acct-qcd">6天22时</span>'), "99.9% in Settings Center must render reset countdown");

const htmlFullWithReset = renderAccountBucketRow("5 小时", {
  remaining_fraction: 1,
  remaining_percent: 100,
  reset_time: "2026-12-20T06:14:30Z",
  reset_friendly: "4h 35m"
}, false);
assert.ok(htmlFullWithReset.includes(">100%<"));
assert.ok(htmlFullWithReset.includes('<span class="mgy-acct-qcd">4时35分</span>'), "100% (fraction=1) with future reset_time in Settings Center must render reset countdown");

const htmlClaude5hEmpty = renderAccountBucketRow("5 小时", {
  remaining_fraction: 1,
  remaining_percent: 100,
  reset_time: "",
  reset_friendly: "已就绪"
}, false);
assert.ok(htmlClaude5hEmpty.includes(">100%<"));
assert.ok(htmlClaude5hEmpty.includes('<span class="mgy-acct-qcd">已就绪</span>'), "100% with empty reset_time must keep default ready text without bogus countdown");

const htmlExpiredReset = renderAccountBucketRow("5 小时", {
  remaining_fraction: 0.95,
  remaining_percent: 95,
  reset_time: "2026-12-20T01:30:00Z",
  reset_friendly: "3m"
}, false);
assert.ok(htmlExpiredReset.includes('<span class="mgy-acct-qcd"></span>'), "expired reset_time must not fall back to stale snapshot reset_friendly");

process.stdout.write("QUOTA_RESET_100_OK");
`

	runCmd := exec.Command(nodeBin, "-")
	runCmd.Stdin = strings.NewReader(harness)
	if out, err := runCmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "QUOTA_RESET_100_OK" {
		t.Fatalf("quota reset time at 100%% behavioral test failed: err=%v out=%s", err, string(out))
	}
}

func TestMobileSettingsInterceptAndBottomSheetParity(t *testing.T) {
	pt := desktopPowerToolsScriptRaw
	sw := desktopEngineSwitcherScriptRaw

	for _, want := range []string{
		`testid === "mobile-open-settings"`,
		`[data-testid="mobile-open-settings"]`,
		`function findHostedNativeSettingsContainer()`,
		`data-mgy-native-mobile-sheet`,
		`data-testid="bottom-sheet-grabber"`,
		`align-items: flex-end;`,
		`border-radius: var(--agy-radius-panel, 21px) var(--agy-radius-panel, 21px) 0 0 !important;`,
		`function syncMobileTitlebarIcons()`,
		`data-mgy-icon="search"`,
		`data-mgy-icon="settings"`,
		`function syncMobileFastpickSheet()`,
		`function dismissFastpickDialog(fp)`,
		`data-mgy-fastpick-grip`,
		`data-mgy-fastpick-close`,
		`[data-testid="fast-pick-viewport"]`,
	} {
		if !strings.Contains(pt, want) {
			t.Fatalf("desktop_power_tools.js missing mobile unified settings bottom-sheet fragment %q", want)
		}
	}

	for _, want := range []string{
		`function syncHostLiveThemeToStorage()`,
		`mgy_ag_live_theme_v1`,
		`mgy_ui_theme_explicit_v1`,
	} {
		if !strings.Contains(sw, want) {
			t.Fatalf("desktop_engine_switcher.js missing live theme sync fragment %q", want)
		}
	}

	// Verify AntiGravity slash (/) & mention (@) palette aligns 1:1 with ChatGPT .cx-composer-palette
	raw := desktopUnifiedThemeCSS
	for _, want := range []string{
		`.surface-composer [role="listbox"][data-mention-menu]`,
		`max-height: min(360px, 48vh) !important;`,
		`mask-image: none !important;`,
		`min-height: 36px !important;`,
		`padding: 7px 10px !important;`,
		`font-size: 13.5px !important;`,
		`font-size: 12.5px !important;`,
		`max-height: min(260px, 38dvh) !important;`,
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("desktop static bundle missing slash/mention palette parity fragment %q", want)
		}
	}
}

func TestMediaModalConversationGalleryAndWheelZoom(t *testing.T) {
	pt := desktopPowerToolsScriptRaw
	for _, want := range []string{
		`function resolveMessageImageScope(triggerOrImg)`,
		`function collectConversationImageTriggers()`,
		`function navigateNativeMediaModal(delta)`,
		`function bindNativeMediaModalWheelZoom(modal)`,
		`function bindNativeMediaModalBlankClose(modal)`,
		`function syncNativeMediaModalResetButton(modal)`,
		`function syncNativeMediaModalEnhancements()`,
		`data-mgy-native-gallery-ui`,
		`mgy-media-modal-reset-default`,
		`__mgySyntheticZoom`,
		`previewResetDefault:`,
		`previewPrev:`,
		`previewNext:`,
		`[data-testid="media-modal-previous"][data-mgy-ai-ui="1"]`,
		`[data-testid="media-modal-next"][data-mgy-ai-ui="1"]`,
		`top: 50% !important;`,
	} {
		if !strings.Contains(pt, want) {
			t.Fatalf("desktop_power_tools.js missing native media-modal gallery/wheel fragment %q", want)
		}
	}
	if strings.Contains(desktopUnifiedThemeCSS, "top: auto !important;\n    transform: none !important;\n    bottom: calc(env(safe-area-inset-bottom, 0px) + 16px) !important;") {
		t.Fatalf("proxy_desktop_static.go must keep mobile media-modal prev/next buttons vertically centered instead of bottom-pinned")
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping built-in gallery & wheel behavioral checks")
	}

	// Verify openBuiltinImagePreviewModal supports multi-image gallery switching and modal-level wheel zoom
	startMarker := "// ---- Image Viewer Top-Bar Preview Button (Unified MediaModal Lightbox) ----"
	endMarker := "// ---- Boot & Lifecycle ----"
	sIdx := strings.Index(pt, startMarker)
	eIdx := strings.Index(pt, endMarker)
	if sIdx < 0 || eIdx <= sIdx {
		t.Fatalf("could not locate Image Viewer slice markers in desktop_power_tools.js")
	}
	slice := pt[sIdx:eIdx]

	harness := `
const assert = require("assert");
class FakeEl {
  constructor(tag) {
    this.tagName = tag.toUpperCase();
    this.attrs = new Map();
    this.children = [];
    this.parentElement = null;
    this.style = {};
    this.dataset = {};
    this.listeners = new Map();
    this.className = "";
    this.textContent = "";
    this.disabled = false;
    this.classList = { toggle() {}, add() {}, remove() {} };
  }
  setAttribute(k, v) { this.attrs.set(k, String(v)); }
  getAttribute(k) { return this.attrs.has(k) ? this.attrs.get(k) : null; }
  appendChild(c) { c.parentElement = this; this.children.push(c); return c; }
  remove() { if (this.parentElement) this.parentElement.children = this.parentElement.children.filter(x => x !== this); this.parentElement = null; }
  addEventListener(t, fn) { if (!this.listeners.has(t)) this.listeners.set(t, []); this.listeners.get(t).push(fn); }
  dispatchEvent(ev) { (this.listeners.get(ev.type) || []).forEach(fn => fn(ev)); }
  click() { this.dispatchEvent({ type: "click", target: this, preventDefault(){}, stopPropagation(){} }); }
  getBoundingClientRect() { return { left: 0, top: 0, width: 1200, height: 800 }; }
  querySelector(sel) {
    const m = sel.match(/^\[([a-z0-9-]+)="([^"]+)"\]$/i);
    const idm = sel.match(/^#([a-z0-9-]+)$/i);
    const walk = (n) => {
      for (const c of n.children) {
        if (m && c.getAttribute(m[1]) === m[2]) return c;
        if (idm && c.getAttribute("id") === idm[1]) return c;
        const found = walk(c);
        if (found) return found;
      }
      return null;
    };
    return walk(this);
  }
}
const body = new FakeEl("body");
const docListeners = new Map();
global.window = { innerWidth: 1280, innerHeight: 800 };
global.document = {
  body,
  createElement: (tag) => new FakeEl(tag),
  querySelector: (sel) => body.querySelector(sel),
  querySelectorAll: () => [],
  addEventListener: (t, fn) => { if (!docListeners.has(t)) docListeners.set(t, []); docListeners.get(t).push(fn); },
  removeEventListener: (t, fn) => { if (docListeners.has(t)) docListeners.set(t, docListeners.get(t).filter(x => x !== fn)); },
};
const T = { previewClose: "关闭", previewDownload: "下载", previewZoomIn: "放大", previewZoomOut: "缩小", previewZoomReset: "重置", previewResetDefault: "恢复默认", previewPrev: "上一张", previewNext: "下一张" };
const ICONS = { previewImage: "" };
function hideGlobalTooltip() {}
` + slice + `
openBuiltinImagePreviewModal({
  items: [
    { src: "/img1.png", title: "img1.png" },
    { src: "/img2.png", title: "img2.png" },
    { src: "/img3.png", title: "img3.png" }
  ],
  index: 0
});
const root = document.querySelector("#mgy-media-lightbox-root");
assert(root, "builtin gallery root must mount");
const modal = root.querySelector('[data-testid="media-modal"]');
const prevBtn = root.querySelector('[data-testid="media-modal-previous"]');
const nextBtn = root.querySelector('[data-testid="media-modal-next"]');
const counter = root.querySelector('[data-testid="media-modal-counter"]');
const img = root.querySelector('[data-testid="media-modal-image"]');
const zoomReset = root.querySelector('[data-testid="media-modal-zoom-reset"]');
const resetDefaultBtn = root.querySelector('[data-testid="mgy-media-modal-reset-default"]');
assert(prevBtn && nextBtn && counter, "multi-image builtin modal must render prev, next and counter");
assert(resetDefaultBtn && resetDefaultBtn.disabled === true, "reset-default button must start disabled at 100%");
assert.strictEqual(resetDefaultBtn.textContent, "恢复默认");
assert.strictEqual(counter.textContent, "1 / 3");
assert.strictEqual(img.getAttribute("src"), "/img1.png");

nextBtn.click();
assert.strictEqual(counter.textContent, "2 / 3");
assert.strictEqual(img.getAttribute("src"), "/img2.png");

prevBtn.click();
assert.strictEqual(counter.textContent, "1 / 3");
prevBtn.click();
assert.strictEqual(counter.textContent, "3 / 3");
assert.strictEqual(img.getAttribute("src"), "/img3.png");

// Wheel zoom on modal container scales smoothly and activates reset-default button
let prevented = false;
modal.dispatchEvent({ type: "wheel", deltaY: -120, deltaMode: 0, clientX: 600, clientY: 400, preventDefault(){ prevented = true; }, stopPropagation(){} });
assert.strictEqual(prevented, true);
assert(parseInt(zoomReset.textContent, 10) > 120, "wheel up must zoom in builtin modal");
assert.strictEqual(resetDefaultBtn.disabled, false, "reset-default button must activate when zoom != 100%");

// Clicking reset-default restores 100% and disables button again
resetDefaultBtn.click();
assert.strictEqual(zoomReset.textContent, "100%");
assert.strictEqual(resetDefaultBtn.disabled, true, "reset-default button must re-disable at 100%");

// Clicking blank modal area closes preview
const stage = root.querySelector('[data-testid="media-modal-stage"]');
stage.dispatchEvent({ type: "click", target: stage, preventDefault(){}, stopPropagation(){} });
assert.strictEqual(document.querySelector("#mgy-media-lightbox-root"), null, "clicking blank stage area must close builtin modal");
process.stdout.write("GALLERY_WHEEL_OK");
`
	cmd := exec.Command(nodeBin, "-")
	cmd.Stdin = strings.NewReader(harness)
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "GALLERY_WHEEL_OK" {
		t.Fatalf("builtin media-modal gallery & wheel test failed: err=%v out=%s", err, string(out))
	}
}
