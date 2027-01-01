(() => {
  if (window.__MGY_DESKTOP_POWER_TOOLS_LOADED__) return;
  window.__MGY_DESKTOP_POWER_TOOLS_LOADED__ = true;

  const UI_LANG = String(window.__MGY_DESKTOP_LANG__ || "zh").toLowerCase();
  const IS_ZH = UI_LANG === "zh" || UI_LANG === "zh-hans";
  const IS_ZH_HANT = UI_LANG === "zh-hant";
  const IS_JA = UI_LANG === "ja";
  const IS_TR = UI_LANG === "tr";
  const IS_EN = !IS_ZH && !IS_ZH_HANT && !IS_JA && !IS_TR;

  // Crisp monochrome stroke SVGs matching Antigravity native icon weight (zero emojis anywhere)
  const ICONS = {
    toc: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>`,
    up: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m18 15-6-6-6 6"/></svg>`,
    down: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    arrowDown: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="m19 12-7 7-7-7"/></svg>`,
    toTop: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h14"/><path d="m18 13-6-6-6 6"/><path d="M12 7v13"/></svg>`,
    toBottom: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 20h14"/><path d="m18 11-6 6-6-6"/><path d="M12 17V4"/></svg>`,
    chevronRight: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`,
    chevronDownSm: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`,
    chart: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>`,
    settings: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`,
    refresh: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`,
    close: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    closeSm: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    edit: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/></svg>`,
    reply: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 10 4 15 9 20"/><path d="M20 4v7a4 4 0 0 1-4 4H4"/></svg>`,
    compress: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/></svg>`,
    search: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`,
    checkCircle: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>`,
    bell: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/></svg>`,
    alertCircle: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>`,
    sfAll: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><line x1="2.5" y1="4" x2="13.5" y2="4"/><line x1="2.5" y1="8" x2="11" y2="8"/><line x1="2.5" y1="12" x2="8.5" y2="12"/></svg>`,
    sfRunning: `<svg class="mgy-ico-4dot" width="13" height="13" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><circle class="d1" cx="5.2" cy="5.2" r="1.65"/><circle class="d2" cx="10.8" cy="5.2" r="1.65"/><circle class="d3" cx="10.8" cy="10.8" r="1.65"/><circle class="d4" cx="5.2" cy="10.8" r="1.65"/></svg>`,
    sfWaiting: `<svg class="mgy-ico-wait" width="13" height="13" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="5.4" stroke="currentColor" stroke-width="1.45" stroke-opacity="0.72"/><circle class="mgy-wait-core" cx="8" cy="8" r="2.1" fill="currentColor"/></svg>`,
    sfDraft: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11.35 2.45a1.62 1.62 0 1 1 2.28 2.28L5.6 12.76 2.5 13.5l.74-3.1 8.11-7.95Z"/></svg>`,
    sfDone: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3.2 8.4 6.5 11.7 12.8 4.8"/></svg>`,
    sfError: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><circle cx="8" cy="8" r="5.6"/><line x1="8" y1="5.1" x2="8" y2="8.4"/><circle cx="8" cy="10.9" r="0.7" fill="currentColor" stroke="none"/></svg>`,
    brandMark: `<svg width="18" height="18" viewBox="0 0 512 512" fill="none" aria-hidden="true"><g fill="currentColor" transform="translate(256 256) scale(1.32) translate(-256 -252)"><path d="M 256.00 98.16 C 312.43 98.16, 330.19 176.54, 349.00 254.91 C 362.59 321.79, 402.30 374.04, 416.93 392.85 C 421.11 399.12, 414.84 406.44, 404.39 405.39 C 399.16 405.39, 396.03 403.30, 392.89 401.21 C 316.61 349.53, 323.93 239.24, 256.00 239.24 C 188.07 239.24, 195.39 349.53, 119.11 401.21 C 115.97 403.30, 112.84 405.39, 107.61 405.39 C 97.16 406.44, 90.89 399.12, 95.07 392.85 C 109.70 374.04, 149.41 321.79, 163.00 254.91 C 181.81 176.54, 199.57 98.16, 256.00 98.16 Z"/><path d="M 256.00 275.00 C 288.00 275.00, 300.00 312.00, 316.00 348.00 C 326.00 371.00, 342.00 386.00, 351.00 394.00 C 355.00 398.00, 351.00 404.00, 342.00 404.00 C 335.00 404.00, 329.00 400.00, 323.00 394.00 C 296.00 371.00, 286.00 332.00, 256.00 332.00 C 226.00 332.00, 216.00 371.00, 189.00 394.00 C 183.00 400.00, 177.00 404.00, 170.00 404.00 C 161.00 404.00, 157.00 398.00, 161.00 394.00 C 170.00 386.00, 186.00 371.00, 196.00 348.00 C 212.00 312.00, 224.00 275.00, 256.00 275.00 Z"/></g></svg>`,
    check: `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3.2 8.4 6.5 11.7 12.8 4.8"/></svg>`,
    fullscreen: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 9V5.75A.75.75 0 0 1 5.75 5H9"/><path d="M15 5h3.25a.75.75 0 0 1 .75.75V9"/><path d="M19 15v3.25a.75.75 0 0 1-.75.75H15"/><path d="M9 19H5.75a.75.75 0 0 1-.75-.75V15"/></svg>`,
    fullscreenExit: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 5v3.25a.75.75 0 0 1-.75.75H5"/><path d="M19 9h-3.25a.75.75 0 0 1-.75-.75V5"/><path d="M15 19v-3.25a.75.75 0 0 1 .75-.75H19"/><path d="M5 15h3.25a.75.75 0 0 1 .75.75V19"/></svg>`,
    mic: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3Z"/><path d="M19 10v2a7 7 0 0 1-14 0v-2"/><line x1="12" y1="19" x2="12" y2="22"/></svg>`,
    attach: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>`,
    play: `<svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5.14v14l11-7-11-7Z"/></svg>`,
    pause: `<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/></svg>`,
    memory: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"/><path d="M8 7h8"/><path d="M8 11h6"/></svg>`,
    archive: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/></svg>`,
    bot: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 8V4H8"/><rect width="16" height="12" x="4" y="8" rx="2"/><path d="M2 14h2"/><path d="M20 14h2"/><path d="M15 13v2"/><path d="M9 13v2"/></svg>`,
    plug: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 22v-5"/><path d="M9 8V2"/><path d="M15 8V2"/><path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"/></svg>`,
    shield: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 12 2 2 4-4"/></svg>`,
    pulse: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 12h-4l-3 9L9 3l-3 9H2"/></svg>`,
    plus: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 5v14"/><path d="M5 12h14"/></svg>`,
    trash: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`,
    previewImage: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/><path d="M11 8v6"/><path d="M8 11h6"/></svg>`
  };

  const T = IS_EN ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Turn ${cur} of ${tot} · Conversation Outline`,
    outlineTitle: "Conversation Outline",
    filterPh: "Filter turns...",
    jumpTop: "Top",
    jumpBottom: "Bottom",
    prevTurn: "Previous turn",
    nextTurn: "Next turn",
    maximizePane: "Maximize Pane",
    restorePane: "Restore Pane",
    askAnything: "Ask anything",
    workingStatus: "Working...",
    attachedCount: (n) => `${n} Attached`,
    recordAudio: "Record audio",
    playAnim: "Play animation",
    pauseAnim: "Pause animation",
    toolsUnit: (n) => `${n} tools`,
    noTurns: "No turns yet",
    ctxTitle: "Context Window & Token Usage",
    ctxUsed: "Context Window",
    ctxCompacted: (n) => `Compacted${n > 1 ? " x" + n : ""}`,
    turnIn: "Last Input",
    turnOut: "Last Output",
    turnCache: "Cache Read",
    turnThink: "Thinking",
    sessTotal: "Session Total",
    sessSplitTitle: "Session Token Breakdown",
    sessMainLabel: (steps) => steps > 0 ? `Main Chat (${steps} steps)` : "Main Chat",
    sessSubLabel: (n, steps) => steps > 0 ? `Subagents ×${n} (${steps} steps)` : `Subagents ×${n}`,
    cacheHit: "Cache Hit Rate",
    genSpeed: "Gen Speed",
    estCost: "Est. API Value",
    composition: "Context Composition",
    topSteps: "Highest Token Steps",
    compactBtn: "Compact Context Now (/compact)",
    compactSending: "Starting /compact...",
    compactSentTitle: "Compacting Context",
    compactSentBody: "Triggered /compact for this conversation.",
    compactFailBody: "Failed to trigger /compact. Please try again.",
    ctxLoadingTip: "Loading context usage...",
    cockpitTitle: "AnGe-Gravity Control Center",
    tabAccounts: "Accounts & Quotas",
    tabTokens: "Token History & ROI",
    tabNotif: "Browser Alerts",
    refresh: "Refresh",
    refreshing: "Refreshing...",
    maskEmail: "Mask emails",
    currentBadge: "Active",
    switchBtn: "Switch Account",
    switching: "Switching...",
    switchConfirm: (em) => `Switch active Antigravity account to ${em}?`,
    paceOk: "Healthy pace",
    paceFast: "Fast burn",
    w5h: "5-Hour",
    wWeek: "Weekly",
    kpiToday: "Today",
    kpi7d: "Last 7 Days",
    kpiMonth: "This Month",
    kpiValue: "Est. API Value",
    dailyChart: "Daily Token Trend (Last 14 Days)",
    modelRank: "Usage by Model",
    nextSugLabel: "Follow-up",
    editTip: "Insert into composer to edit",
    dismissTip: "Dismiss suggestions",
    notifSecTitle: "Browser Live Alerts",
    notifEnable: "Task completion & approval alerts",
    notifEnableDesc: "Notify when a background conversation finishes, needs approval, or encounters an error.",
    notifSound: "Alert chime",
    notifSoundDesc: "Play a subtle audio chime on state transitions (works on LAN HTTP as well).",
    notifSysPerm: "System Desktop Notification",
    notifGrantBtn: "Allow",
    notifTestBtn: "Send Test",
    notifGranted: "Allowed",
    notifDenied: "Blocked by browser",
    notifDefault: "Not set",
    notifInsecure: "LAN HTTP mode (chime + tab title blink active)",
    notifDoneTitle: "Task Completed",
    notifActionTitle: "Approval Required",
    notifErrorTitle: "Execution Error",
    notifClickView: "Open conversation →",
    notifClearAll: "Clear All",
    notifCountLabel: (n) => `${n} alerts`,
    notifSteps: (n) => `${n} steps`,
    notifTestBody: "Browser alert chime, system notification, and tab title indicator are working.",
    copiedToast: "Copied to clipboard",
    fileUploadTitle: "Max single-file upload limit",
    fileUploadDesc: "Unlimited by default on direct connections (localhost / LAN / public IP reverse proxy), lifting native 20 MB limits; E2EE relay is capped at 64 MB.",
    filePreviewTitle: "Inline preview size limit",
    filePreviewDesc: "Unlimited by default on direct connections (localhost / LAN / public IP reverse proxy) with zero-RAM media streaming; E2EE relay is capped at 64 MB.",
    fileDownloadTitle: "Max single-file download limit",
    fileDownloadDesc: "Unlimited by default on direct connections (localhost / LAN / public IP reverse proxy); E2EE relay enforces a hard 64 MB single-file ceiling.",
    fileUnlimited: "Unlimited (Direct)",
    fileLanOnlyTag: "Direct only",
    fileRelayCapTag: "Relay cap",
    uploadBlockedMsg: (sizeMB, capMB) => `File (${sizeMB} MB) exceeds your ${capMB} MB upload limit. Adjust it in Gateway Settings → Alerts & File Limits.`,
    relayUploadBlockedMsg: (sizeMB) => `File (${sizeMB} MB) exceeds the 64 MB E2EE relay upload limit. Switch to direct LAN/reverse proxy to upload larger files.`,
    previewBlockedMsg: (sizeMB, capMB) => `File size (${sizeMB} MB) exceeds the ${capMB} MB inline preview limit. Preview is disabled; please download directly below.`,
    downloadBlockedMsg: (sizeMB, capMB) => `File (${sizeMB} MB) exceeds your ${capMB} MB download limit. You can adjust it in AnGe-Gravity Settings Center.`,
    relayDownloadBlockedMsg: (sizeMB) => `File (${sizeMB} MB) exceeds the 64 MB relay single-file limit. Please switch to direct LAN to preview or download.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Direct Download (${sizeMB} MB)` : "Direct Download",
    sbFilterAll: "All",
    sbFilterRunning: "Running",
    sbFilterWaiting: "Action",
    sbFilterDrafts: "Drafts",
    sbFilterDone: "Done",
    sbBadgeRunning: "Running",
    sbBadgeWaiting: "Action",
    sbBadgeDraft: "Draft",
    sbBadgeError: "Error",
    sbBackAll: "All",
    sbEmptyRunning: "No running conversations right now.",
    sbEmptyWaiting: "No conversations waiting for approval or input.",
    sbEmptyDrafts: "No unsent drafts across devices.",
    sbEmptyDone: "No completed conversations found.",
    sbStandaloneWs: "Standalone",
    sbUntitled: "Untitled Conversation",
    sbNewDraftTag: "New Draft",
    sbAttCount: (n) => `${n} file${n > 1 ? "s" : ""}`,
    sbStepsUnit: (n) => `${n} steps`,
    sbDraftPreviewTip: (txt, att, dev) => `Draft${dev ? " · " + dev : ""}${att ? " · " + att + " attachment(s)" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Delete draft",
    sbJustNow: "Just now",
    sbMinsAgo: (m) => `${m}m`,
    sbHoursAgo: (h) => `${h}h`,
    sbDaysAgo: (d) => `${d}d`,
    previewImage: "Preview image",
    previewClose: "Close",
    previewDownload: "Download",
    previewZoomIn: "Zoom in",
    previewZoomOut: "Zoom out",
    previewZoomReset: "Reset zoom",
    previewResetDefault: "Reset",
    previewPrev: "Previous image",
    previewNext: "Next image"
  } : IS_TR ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `Tur ${cur} / ${tot} · Sohbet Anahattı`,
    outlineTitle: "Sohbet Anahattı",
    filterPh: "Turları filtrele...",
    jumpTop: "Başa",
    jumpBottom: "Sona",
    prevTurn: "Önceki tur",
    nextTurn: "Sonraki tur",
    maximizePane: "Paneli Büyüt",
    restorePane: "Paneli Geri Yükle",
    askAnything: "Herhangi bir şey sor",
    workingStatus: "Çalışıyor...",
    attachedCount: (n) => `${n} Ek`,
    recordAudio: "Ses kaydet",
    playAnim: "Animasyonu oynat",
    pauseAnim: "Animasyonu duraklat",
    toolsUnit: (n) => `${n} araç`,
    noTurns: "Henüz tur yok",
    ctxTitle: "Bağlam Penceresi ve Token Kullanımı",
    ctxUsed: "Bağlam Penceresi",
    ctxCompacted: (n) => `Sıkıştırıldı${n > 1 ? " x" + n : ""}`,
    turnIn: "Son Girdi",
    turnOut: "Son Çıktı",
    turnCache: "Önbellek Okuma",
    turnThink: "Düşünme",
    sessTotal: "Oturum Toplamı",
    sessSplitTitle: "Oturum Token Dağılımı",
    sessMainLabel: (steps) => steps > 0 ? `Ana Sohbet (${steps} adım)` : "Ana Sohbet",
    sessSubLabel: (n, steps) => steps > 0 ? `Alt Ajanlar ×${n} (${steps} adım)` : `Alt Ajanlar ×${n}`,
    cacheHit: "Önbellek İsabeti",
    genSpeed: "Üretim Hızı",
    estCost: "Tahmini API Değeri",
    composition: "Bağlam Bileşimi",
    topSteps: "En Yüksek Token Adımları",
    compactBtn: "Bağlamı Şimdi Sıkıştır (/compact)",
    compactSending: "/compact başlatılıyor...",
    compactSentTitle: "Bağlam Sıkıştırılıyor",
    compactSentBody: "Bu sohbet için /compact tetiklendi.",
    compactFailBody: "/compact tetiklenemedi. Lütfen tekrar deneyin.",
    ctxLoadingTip: "Bağlam kullanımı yükleniyor...",
    cockpitTitle: "AnGe-Gravity Kontrol Merkezi",
    tabAccounts: "Hesaplar ve Kotalar",
    tabTokens: "Token Geçmişi ve Değeri",
    tabNotif: "Tarayıcı Uyarıları",
    refresh: "Yenile",
    refreshing: "Yenileniyor...",
    maskEmail: "E-postaları gizle",
    currentBadge: "Etkin",
    switchBtn: "Hesap Değiştir",
    switching: "Değiştiriliyor...",
    switchConfirm: (em) => `Etkin Antigravity hesabı ${em} olarak değiştirilsin mi?`,
    paceOk: "Dengeli hız",
    paceFast: "Hızlı tüketim",
    w5h: "5 Saatlik",
    wWeek: "Haftalık",
    kpiToday: "Bugün",
    kpi7d: "Son 7 Gün",
    kpiMonth: "Bu Ay",
    kpiValue: "Tahmini API Değeri",
    dailyChart: "Günlük Token Eğilimi (Son 14 Gün)",
    modelRank: "Modele Göre Kullanım",
    nextSugLabel: "Takip Önerisi",
    editTip: "Düzenlemek için giriş kutusuna ekle",
    dismissTip: "Önerileri kapat",
    notifSecTitle: "Canlı Tarayıcı Uyarıları",
    notifEnable: "Görev tamamlama ve onay uyarıları",
    notifEnableDesc: "Arka plandaki bir sohbet tamamlandığında, onay gerektirdiğinde veya hata verdiğinde bildir.",
    notifSound: "Uyarı sesi",
    notifSoundDesc: "Durum değişikliklerinde hafif uyarı sesi çal (LAN HTTP üzerinde de çalışır).",
    notifSysPerm: "Sistem Masaüstü Bildirimi",
    notifGrantBtn: "İzin Ver",
    notifTestBtn: "Test Gönder",
    notifGranted: "İzin verildi",
    notifDenied: "Tarayıcı tarafından engellendi",
    notifDefault: "Ayarlanmadı",
    notifInsecure: "LAN HTTP modu (ses + sekme başlığı yanıp sönme etkin)",
    notifDoneTitle: "Görev Tamamlandı",
    notifActionTitle: "Onay Gerekli",
    notifErrorTitle: "Yürütme Hatası",
    notifClickView: "Sohbeti aç →",
    notifClearAll: "Tümünü Temizle",
    notifCountLabel: (n) => `${n} uyarı`,
    notifSteps: (n) => `${n} adım`,
    notifTestBody: "Tarayıcı uyarı sesi, sistem bildirimi ve sekme göstergesi çalışıyor.",
    copiedToast: "Panoya kopyalandı",
    fileUploadTitle: "Tek dosya maksimum yükleme sınırı",
    fileUploadDesc: "Doğrudan bağlantılarda varsayılan olarak sınırsızdır (yerel 20 MB sınırını aşar); E2EE Relay 64 MB ile sınırlıdır.",
    filePreviewTitle: "Çevrimiçi önizleme boyut sınırı",
    filePreviewDesc: "Doğrudan bağlantılarda (yerel / LAN / genel IP ters proxy) sıfır RAM medya akışıyla varsayılan olarak sınırsızdır; E2EE Relay 64 MB ile sınırlıdır.",
    fileDownloadTitle: "Tek dosya maksimum indirme sınırı",
    fileDownloadDesc: "Doğrudan bağlantılarda varsayılan olarak sınırsızdır; E2EE Relay bağlantısında tek dosya kesin sınırı 64 MB'tır.",
    fileUnlimited: "Sınırsız (Doğrudan)",
    fileLanOnlyTag: "Doğrudan",
    fileRelayCapTag: "Relay sınırı",
    uploadBlockedMsg: (sizeMB, capMB) => `Dosya (${sizeMB} MB), ${capMB} MB yükleme sınırınızı aşıyor. Ağ Geçidi Ayarları → Uyarılar ve Dosya Sınırları bölümünden değiştirebilirsiniz.`,
    relayUploadBlockedMsg: (sizeMB) => `Dosya (${sizeMB} MB), 64 MB E2EE Relay yükleme sınırını aşıyor. Daha büyük dosyalar için doğrudan LAN'a geçin.`,
    previewBlockedMsg: (sizeMB, capMB) => `Dosya boyutu (${sizeMB} MB), ${capMB} MB çevrimiçi önizleme sınırını aşıyor. Önizleme devre dışı; lütfen aşağıdan doğrudan indirin.`,
    downloadBlockedMsg: (sizeMB, capMB) => `Dosya (${sizeMB} MB), ${capMB} MB indirme sınırınızı aşıyor. AnGe-Gravity Ayar Merkezi'nden değiştirebilirsiniz.`,
    relayDownloadBlockedMsg: (sizeMB) => `Dosya (${sizeMB} MB), 64 MB Relay tek dosya sınırını aşıyor. Önizlemek veya indirmek için doğrudan LAN'a geçin.`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `Doğrudan İndir (${sizeMB} MB)` : "Doğrudan İndir",
    sbFilterAll: "Tümü",
    sbFilterRunning: "Çalışıyor",
    sbFilterWaiting: "Onay",
    sbFilterDrafts: "Taslaklar",
    sbFilterDone: "Tamamlandı",
    sbBadgeRunning: "Çalışıyor",
    sbBadgeWaiting: "Onay",
    sbBadgeDraft: "Taslak",
    sbBadgeError: "Hata",
    sbBackAll: "Tümü",
    sbEmptyRunning: "Şu anda çalışan sohbet yok.",
    sbEmptyWaiting: "Onay veya girdi bekleyen sohbet yok.",
    sbEmptyDrafts: "Cihazlar arasında gönderilmemiş taslak yok.",
    sbEmptyDone: "Tamamlanmış sohbet bulunamadı.",
    sbStandaloneWs: "Bağımsız",
    sbUntitled: "Başlıksız Sohbet",
    sbNewDraftTag: "Yeni Taslak",
    sbAttCount: (n) => `${n} dosya`,
    sbStepsUnit: (n) => `${n} adım`,
    sbDraftPreviewTip: (txt, att, dev) => `Taslak${dev ? " · " + dev : ""}${att ? " · " + att + " ek" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "Taslağı sil",
    sbJustNow: "Az önce",
    sbMinsAgo: (m) => `${m}dk`,
    sbHoursAgo: (h) => `${h}sa`,
    sbDaysAgo: (d) => `${d}g`,
    previewImage: "Resmi önizle",
    previewClose: "Kapat",
    previewDownload: "İndir",
    previewZoomIn: "Yakınlaştır",
    previewZoomOut: "Uzaklaştır",
    previewZoomReset: "Yakınlaştırmayı sıfırla",
    previewResetDefault: "Varsayılan",
    previewPrev: "Önceki görsel",
    previewNext: "Sonraki görsel"
  } : IS_JA ? {
    turnFmt: (cur, tot) => `${cur} / ${tot}`,
    turnTip: (cur, tot) => `${cur}/${tot} ターン · 会話アウトライン`,
    outlineTitle: "会話アウトライン",
    filterPh: "プロンプトやターンを検索...",
    jumpTop: "先頭",
    jumpBottom: "末尾",
    prevTurn: "前のターン",
    nextTurn: "次のターン",
    maximizePane: "パネルを最大化",
    restorePane: "パネルを復元",
    askAnything: "何でも質問する",
    workingStatus: "作業中...",
    attachedCount: (n) => `${n} 件添付`,
    recordAudio: "音声を録音",
    playAnim: "アニメーションを再生",
    pauseAnim: "アニメーションを一時停止",
    toolsUnit: (n) => `ツール ${n}`,
    noTurns: "まだターンがありません",
    ctxTitle: "コンテキストとトークン詳細",
    ctxUsed: "コンテキスト使用量",
    ctxCompacted: (n) => `圧縮済み${n > 1 ? " x" + n : ""}`,
    turnIn: "直近入力",
    turnOut: "直近出力",
    turnCache: "キャッシュ読取",
    turnThink: "思考トークン",
    sessTotal: "セッション累計",
    sessSplitTitle: "累計トークン内訳",
    sessMainLabel: (steps) => steps > 0 ? `メイン会話 (${steps} ステップ)` : "メイン会話",
    sessSubLabel: (n, steps) => steps > 0 ? `サブエージェント ×${n} (${steps} ステップ)` : `サブエージェント ×${n}`,
    cacheHit: "キャッシュ効率",
    genSpeed: "生成速度",
    estCost: "API 換算価値",
    composition: "コンテキスト内訳",
    topSteps: "消費上位ステップ",
    compactBtn: "今すぐコンテキストを圧縮 (/compact)",
    compactSending: "圧縮を開始中...",
    compactSentTitle: "コンテキスト圧縮を開始",
    compactSentBody: "この会話で /compact を実行しました。",
    compactFailBody: "/compact の開始に失敗しました。もう一度お試しください。",
    ctxLoadingTip: "トークン使用量を読み込み中...",
    cockpitTitle: "AnGe-Gravity 統合設定センター",
    tabAccounts: "アカウントと残枠",
    tabTokens: "トークン履歴 & ROI",
    tabNotif: "ブラウザ通知",
    refresh: "更新",
    refreshing: "更新中...",
    maskEmail: "メールを隠す",
    currentBadge: "使用中",
    switchBtn: "切替",
    switching: "切替中...",
    switchConfirm: (em) => `${em} に切り替えますか？`,
    paceOk: "ペース良好",
    paceFast: "消費速め",
    w5h: "5時間枠",
    wWeek: "週間枠",
    kpiToday: "今日",
    kpi7d: "直近7日",
    kpiMonth: "今月",
    kpiValue: "API 換算価値",
    dailyChart: "日別トークン推移（直近14日）",
    modelRank: "モデル別内訳",
    nextSugLabel: "次の提案",
    editTip: "入力欄に挿入して編集",
    dismissTip: "閉じる",
    notifSecTitle: "ブラウザリアルタイム通知",
    notifEnable: "完了・承認待ち通知",
    notifEnableDesc: "バックグラウンドの会話が完了・承認待ち・エラーになった際に通知します。",
    notifSound: "通知サウンド",
    notifSoundDesc: "状態変化時に控えめな通知音を再生します（LAN HTTP でも動作）。",
    notifSysPerm: "OS デスクトップ通知権限",
    notifGrantBtn: "許可する",
    notifTestBtn: "テスト送信",
    notifGranted: "許可済み",
    notifDenied: "ブラウザでブロック中",
    notifDefault: "未設定",
    notifInsecure: "LAN HTTP モード（通知音・タブ点滅が有効）",
    notifDoneTitle: "タスク完了",
    notifActionTitle: "承認・入力待ち",
    notifErrorTitle: "エラー発生",
    notifClickView: "会話を開く →",
    notifClearAll: "すべて消去",
    notifCountLabel: (n) => `${n} 件の通知`,
    notifSteps: (n) => `${n} ステップ`,
    notifTestBody: "システム通知・サウンド・タブ点滅は正常に動作しています。",
    copiedToast: "クリップボードにコピーしました",
    fileUploadTitle: "単一ファイルの最大アップロード上限",
    fileUploadDesc: "直結（ローカル / LAN / リバースプロキシ）ではデフォルト無制限で 20 MB 制限を解除。E2EEリレーのみ 64 MB 上限です。",
    filePreviewTitle: "オンラインプレビュー上限サイズ",
    filePreviewDesc: "直結（ローカル / LAN / グローバルIPリバースプロキシ）ではデフォルト無制限・ゼロメモリ動画ストリーミング対応。E2EEリレーのみ 64 MB 上限です。",
    fileDownloadTitle: "単一ファイルの最大ダウンロード上限",
    fileDownloadDesc: "直結（ローカル / LAN / リバースプロキシ）ではデフォルト無制限。E2EEリレー接続のみ単一ファイル絶対上限 64 MB です。",
    fileUnlimited: "無制限（直結）",
    fileLanOnlyTag: "直結のみ",
    fileRelayCapTag: "リレー上限",
    uploadBlockedMsg: (sizeMB, capMB) => `ファイル（${sizeMB} MB）がアップロード上限（${capMB} MB）を超えています。ゲートウェイ設定で変更できます。`,
    relayUploadBlockedMsg: (sizeMB) => `ファイル（${sizeMB} MB）がE2EEリレーのアップロード上限（64 MB）を超えています。LAN直結に切り替えてください。`,
    previewBlockedMsg: (sizeMB, capMB) => `ファイルサイズ（${sizeMB} MB）がプレビュー上限（${capMB} MB）を超えているためプレビューできません。下のボタンから直接ダウンロードしてください。`,
    downloadBlockedMsg: (sizeMB, capMB) => `ファイル（${sizeMB} MB）がダウンロード上限（${capMB} MB）を超えています。AnGe-Gravity 設定センターで変更できます。`,
    relayDownloadBlockedMsg: (sizeMB) => `ファイル（${sizeMB} MB）がリレー単一ファイル上限（64 MB）を超えています。LAN 直結に切り替えてください。`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `直接ダウンロード (${sizeMB} MB)` : "直接ダウンロード",
    sbFilterAll: "すべて",
    sbFilterRunning: "実行中",
    sbFilterWaiting: "要対応",
    sbFilterDrafts: "下書き",
    sbFilterDone: "完了",
    sbBadgeRunning: "実行中",
    sbBadgeWaiting: "要対応",
    sbBadgeDraft: "下書き",
    sbBadgeError: "エラー",
    sbBackAll: "すべて表示",
    sbEmptyRunning: "実行中の会話はありません",
    sbEmptyWaiting: "承認・入力待ちの会話はありません",
    sbEmptyDrafts: "未送信の下書きはありません",
    sbEmptyDone: "完了済みの会話はありません",
    sbStandaloneWs: "独立した会話",
    sbUntitled: "無題の会話",
    sbNewDraftTag: "新規下書き",
    sbAttCount: (n) => `添付 ${n} 件`,
    sbStepsUnit: (n) => `${n} ステップ`,
    sbDraftPreviewTip: (txt, att, dev) => `下書き${dev ? " · " + dev : ""}${att ? " · 添付 " + att + " 件" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "下書きを削除",
    sbJustNow: "たった今",
    sbMinsAgo: (m) => `${m}分`,
    sbHoursAgo: (h) => `${h}時間`,
    sbDaysAgo: (d) => `${d}日`,
    previewImage: "画像をプレビュー",
    previewClose: "閉じる",
    previewDownload: "ダウンロード",
    previewZoomIn: "拡大",
    previewZoomOut: "縮小",
    previewZoomReset: "倍率をリセット",
    previewResetDefault: "リセット",
    previewPrev: "前の画像",
    previewNext: "次の画像"
  } : IS_ZH_HANT ? {
    turnFmt: (cur, tot) => `第 ${cur}/${tot} 輪`,
    turnTip: (cur, tot) => `第 ${cur}/${tot} 輪 · 點擊展開對話大綱`,
    outlineTitle: "對話大綱",
    filterPh: "搜尋提問或輪次...",
    jumpTop: "頂部",
    jumpBottom: "底部",
    prevTurn: "上一輪提問",
    nextTurn: "下一輪提問",
    maximizePane: "最大化面板",
    restorePane: "恢復面板",
    askAnything: "輸入任意內容",
    workingStatus: "工作中...",
    attachedCount: (n) => `${n} 個附件`,
    recordAudio: "錄製音訊",
    playAnim: "播放動畫",
    pauseAnim: "暫停動畫",
    toolsUnit: (n) => `${n} 次工具`,
    noTurns: "暫無對話輪次",
    ctxTitle: "上下文視窗與 Token 明細",
    ctxUsed: "上下文視窗佔用",
    ctxCompacted: (n) => `已壓縮${n > 1 ? " x" + n : ""}`,
    turnIn: "本輪輸入",
    turnOut: "本輪輸出",
    turnCache: "快取讀取",
    turnThink: "思考消耗",
    sessTotal: "會話累計",
    sessSplitTitle: "累計消耗分項明細",
    sessMainLabel: (steps) => steps > 0 ? `主對話（${steps} 步）` : "主對話",
    sessSubLabel: (n, steps) => steps > 0 ? `子智慧體 ×${n}（${steps} 步）` : `子智慧體 ×${n}`,
    cacheHit: "快取命中率",
    genSpeed: "生成速度",
    estCost: "折算 API 價值",
    composition: "上下文構成",
    topSteps: "高消耗步驟 Top 3",
    compactBtn: "立即壓縮上下文 (/compact)",
    compactSending: "正在發起壓縮...",
    compactSentTitle: "已發起上下文壓縮",
    compactSentBody: "正在對目前對話執行 /compact 壓縮。",
    compactFailBody: "發起壓縮失敗，請稍後重試。",
    ctxLoadingTip: "正在載入上下文與 Token 用量...",
    cockpitTitle: "AnGe-Gravity 統一設定中心",
    tabAccounts: "多帳號配額與切號",
    tabTokens: "Token 歷史與價值",
    tabNotif: "瀏覽器通知",
    refresh: "重新整理",
    refreshing: "整理中...",
    maskEmail: "隱藏信箱",
    currentBadge: "目前生效",
    switchBtn: "切換帳號",
    switching: "切換中...",
    switchConfirm: (em) => `確定將目前生效帳號切換為 ${em} 嗎？`,
    paceOk: "進度健康",
    paceFast: "消耗偏快",
    w5h: "5小時",
    wWeek: "每週",
    kpiToday: "今日消耗",
    kpi7d: "近 7 日",
    kpiMonth: "本月累計",
    kpiValue: "折算 API 價值",
    dailyChart: "近 14 日 Token 消耗趨勢",
    modelRank: "模型消耗分佈",
    nextSugLabel: "後續建議",
    editTip: "填入輸入框編輯",
    dismissTip: "收起建議",
    notifSecTitle: "瀏覽器即時提醒",
    notifEnable: "任務完成與待審批提醒",
    notifEnableDesc: "當背景對話執行完成、等待確認審批或發生錯誤時即時提醒。",
    notifSound: "狀態提示音",
    notifSoundDesc: "狀態切換時播放輕柔提示音（區網 HTTP 環境下同樣生效）。",
    notifSysPerm: "系統桌面通知權限",
    notifGrantBtn: "授權通知",
    notifTestBtn: "測試提醒",
    notifGranted: "已授權",
    notifDenied: "瀏覽器已封鎖",
    notifDefault: "未決定（需授權）",
    notifInsecure: "區網 HTTP 模式（已自動啟用提示音與標籤頁閃爍）",
    notifDoneTitle: "任務已完成",
    notifActionTitle: "等待審批或輸入",
    notifErrorTitle: "任務執行出錯",
    notifClickView: "點擊切換至該對話 →",
    notifClearAll: "一鍵清除",
    notifCountLabel: (n) => `${n} 則提醒`,
    notifSteps: (n) => `${n} 步`,
    notifTestBody: "提示音、系統通知與標籤頁提醒均運作正常。",
    copiedToast: "已複製到剪貼簿",
    fileUploadTitle: "單一檔案最大上傳上限",
    fileUploadDesc: "本機 / 區網 / 公網反代直連預設不限制，突破原生 20 MB 限制；僅 E2EE 中繼受 64 MB 約束。",
    filePreviewTitle: "線上預覽大小上限",
    filePreviewDesc: "本機 / 區網 / 公網反代直連預設不限制，音影片走零記憶體串流直出；僅 E2EE 中繼強制封頂 64 MB。",
    fileDownloadTitle: "單一檔案最大下載上限",
    fileDownloadDesc: "本機 / 區網 / 公網反代直連預設不限制；僅 E2EE 中繼節點單檔絕對上限 64 MB。",
    fileUnlimited: "不限制（直連）",
    fileLanOnlyTag: "僅直連",
    fileRelayCapTag: "中繼上限",
    uploadBlockedMsg: (sizeMB, capMB) => `檔案（${sizeMB} MB）超過目前單檔上傳上限（${capMB} MB），可在「閘道設定 → 提醒與檔案限制」調整。`,
    relayUploadBlockedMsg: (sizeMB) => `檔案（${sizeMB} MB）超過中繼 64 MB 單檔上傳上限，請切換區網/反代直連後上傳。`,
    previewBlockedMsg: (sizeMB, capMB) => `檔案大小（${sizeMB} MB）超過目前線上預覽上限（${capMB} MB），已禁止預覽，請點擊下方按鈕直接下載。`,
    downloadBlockedMsg: (sizeMB, capMB) => `檔案（${sizeMB} MB）超過目前設定的單檔下載上限（${capMB} MB），可在 AnGe-Gravity 設定中心調整。`,
    relayDownloadBlockedMsg: (sizeMB) => `檔案（${sizeMB} MB）超過中繼 64 MB 單檔傳輸上限，請切換區域網路直連後預覽或下載。`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `直接下載原檔案 (${sizeMB} MB)` : "直接下載原檔案",
    sbFilterAll: "全部",
    sbFilterRunning: "執行中",
    sbFilterWaiting: "待處理",
    sbFilterDrafts: "草稿",
    sbFilterDone: "已完成",
    sbBadgeRunning: "執行中",
    sbBadgeWaiting: "待處理",
    sbBadgeDraft: "草稿",
    sbBadgeError: "異常",
    sbBackAll: "返回全部",
    sbEmptyRunning: "目前沒有執行中的對話",
    sbEmptyWaiting: "目前沒有等待確認或輸入的對話",
    sbEmptyDrafts: "暫無未傳送的草稿（跨端自動同步）",
    sbEmptyDone: "暫無已完成的對話",
    sbStandaloneWs: "獨立對話",
    sbUntitled: "未命名對話",
    sbNewDraftTag: "新建草稿",
    sbAttCount: (n) => `${n} 個附件`,
    sbStepsUnit: (n) => `${n} 步`,
    sbDraftPreviewTip: (txt, att, dev) => `草稿${dev ? " · " + dev : ""}${att ? " · " + att + " 個附件" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "刪除草稿",
    sbJustNow: "剛剛",
    sbMinsAgo: (m) => `${m}分鐘`,
    sbHoursAgo: (h) => `${h}小時`,
    sbDaysAgo: (d) => `${d}天`,
    previewImage: "預覽圖片",
    previewClose: "關閉",
    previewDownload: "下載",
    previewZoomIn: "放大",
    previewZoomOut: "縮小",
    previewZoomReset: "重設縮放",
    previewResetDefault: "恢復預設",
    previewPrev: "上一張",
    previewNext: "下一張"
  } : {
    turnFmt: (cur, tot) => `第 ${cur}/${tot} 轮`,
    turnTip: (cur, tot) => `第 ${cur}/${tot} 轮 · 点击展开对话大纲`,
    outlineTitle: "对话大纲",
    filterPh: "搜索提问或轮次...",
    jumpTop: "顶部",
    jumpBottom: "底部",
    prevTurn: "上一轮提问",
    nextTurn: "下一轮提问",
    maximizePane: "最大化面板",
    restorePane: "恢复面板",
    askAnything: "输入任意内容",
    workingStatus: "工作中...",
    attachedCount: (n) => `${n} 个附件`,
    recordAudio: "录制音频",
    playAnim: "播放动画",
    pauseAnim: "暂停动画",
    toolsUnit: (n) => `${n} 次工具`,
    noTurns: "暂无对话轮次",
    ctxTitle: "上下文窗口与 Token 明细",
    ctxUsed: "上下文窗口占用",
    ctxCompacted: (n) => `已压缩${n > 1 ? " x" + n : ""}`,
    turnIn: "本轮输入",
    turnOut: "本轮输出",
    turnCache: "缓存读取",
    turnThink: "思考消耗",
    sessTotal: "会话累计",
    sessSplitTitle: "累计消耗分项明细",
    sessMainLabel: (steps) => steps > 0 ? `主对话（${steps} 步）` : "主对话",
    sessSubLabel: (n, steps) => steps > 0 ? `子智能体 ×${n}（${steps} 步）` : `子智能体 ×${n}`,
    cacheHit: "缓存命中率",
    genSpeed: "生成速度",
    estCost: "折算 API 价值",
    composition: "上下文构成",
    topSteps: "高消耗步骤 Top 3",
    compactBtn: "立即压缩上下文 (/compact)",
    compactSending: "正在发起压缩...",
    compactSentTitle: "已发起上下文压缩",
    compactSentBody: "正在对当前对话执行 /compact 压缩。",
    compactFailBody: "发起压缩失败，请稍后重试。",
    ctxLoadingTip: "正在加载上下文与 Token 用量...",
    cockpitTitle: "AnGe-Gravity 统一设置中心",
    tabAccounts: "多账号配额与切号",
    tabTokens: "Token 历史与价值",
    tabNotif: "浏览器通知",
    refresh: "刷新",
    refreshing: "刷新中...",
    maskEmail: "隐藏邮箱",
    currentBadge: "当前生效",
    switchBtn: "切换账号",
    switching: "切换中...",
    switchConfirm: (em) => `确定将当前 Antigravity 账号切换为 ${em} 吗？`,
    paceOk: "节奏健康",
    paceFast: "消耗偏快",
    w5h: "5小时",
    wWeek: "每周",
    kpiToday: "今日消耗",
    kpi7d: "近 7 日",
    kpiMonth: "本月累计",
    kpiValue: "折算 API 价值",
    dailyChart: "近 14 日每日 Token 趋势",
    modelRank: "各模型消耗明细",
    nextSugLabel: "建议下一步",
    editTip: "填入输入框微调",
    dismissTip: "收起本轮建议",
    notifSecTitle: "浏览器实时提醒",
    notifEnable: "任务完成与待审批提醒",
    notifEnableDesc: "当后台会话执行完成、等待审批确认或运行出错时自动发出提醒。",
    notifSound: "播放状态提示音",
    notifSoundDesc: "状态变更时播放轻柔提示音（局域网 HTTP 访问下同样生效）。",
    notifSysPerm: "系统桌面通知权限",
    notifGrantBtn: "授权通知",
    notifTestBtn: "测试提醒",
    notifGranted: "已开启系统通知",
    notifDenied: "浏览器已拦截权限",
    notifDefault: "未决定（需授权）",
    notifInsecure: "局域网 HTTP 模式（已自动启用提示音与标签页闪烁）",
    notifDoneTitle: "任务已完成",
    notifActionTitle: "等待审批确认",
    notifErrorTitle: "任务运行出错",
    notifClickView: "点击切换至该对话 →",
    notifClearAll: "一键清除",
    notifCountLabel: (n) => `${n} 条提醒`,
    notifSteps: (n) => `${n} 步`,
    notifTestBody: "提示音、系统通知与标签页提醒均工作正常。",
    copiedToast: "已复制到剪贴板",
    fileUploadTitle: "单文件上传上限",
    fileUploadDesc: "本机 / 局域网 / 公网反代直连默认不限制，突破原生 20 MB 限制；仅 E2EE 中继受 64 MB 约束。",
    filePreviewTitle: "文件在线预览大小上限",
    filePreviewDesc: "本机 / 局域网 / 公网反代直连默认不限制，音视频走零内存流式直出；仅 E2EE 中继强制封顶 64 MB。",
    fileDownloadTitle: "单文件最大下载上限",
    fileDownloadDesc: "本机 / 局域网 / 公网反代直连默认不限制；仅 E2EE 中继节点单文件绝对上限 64 MB。",
    fileUnlimited: "不限制（直连）",
    fileLanOnlyTag: "仅直连",
    fileRelayCapTag: "中继上限",
    uploadBlockedMsg: (sizeMB, capMB) => `文件（${sizeMB} MB）超过当前单文件上传上限（${capMB} MB），可在「网关设置 → 提醒与文件限制」调整。`,
    relayUploadBlockedMsg: (sizeMB) => `文件（${sizeMB} MB）超过 E2EE 中继 64 MB 单文件上传上限，请切换局域网/反代直连后上传。`,
    previewBlockedMsg: (sizeMB, capMB) => `文件大小（${sizeMB} MB）超过当前在线预览上限（${capMB} MB），已禁止在线预览，请点击下方按钮直接下载。`,
    downloadBlockedMsg: (sizeMB, capMB) => `文件（${sizeMB} MB）超过当前设置的单文件下载上限（${capMB} MB），可在 AnGe-Gravity 设置中心调整。`,
    relayDownloadBlockedMsg: (sizeMB) => `文件（${sizeMB} MB）超过中继 64 MB 单文件传输上限，请切换局域网直连后预览或下载。`,
    directDownloadBtn: (sizeMB) => sizeMB > 0 ? `直接下载原文件 (${sizeMB} MB)` : "直接下载原文件",
    sbFilterAll: "全部",
    sbFilterRunning: "运行中",
    sbFilterWaiting: "待处理",
    sbFilterDrafts: "草稿",
    sbFilterDone: "已完成",
    sbBadgeRunning: "运行中",
    sbBadgeWaiting: "待处理",
    sbBadgeDraft: "草稿",
    sbBadgeError: "异常",
    sbBackAll: "返回全部",
    sbEmptyRunning: "当前没有运行中的会话",
    sbEmptyWaiting: "当前没有等待确认或输入的会话",
    sbEmptyDrafts: "暂无未发送的草稿（跨端自动同步）",
    sbEmptyDone: "暂无已完成的会话",
    sbStandaloneWs: "独立会话",
    sbUntitled: "未命名会话",
    sbNewDraftTag: "新建草稿",
    sbAttCount: (n) => `${n} 个附件`,
    sbStepsUnit: (n) => `${n} 步`,
    sbDraftPreviewTip: (txt, att, dev) => `草稿${dev ? " · " + dev : ""}${att ? " · " + att + " 个附件" : ""}${txt ? "\n" + txt : ""}`,
    sbDeleteDraftTip: "删除草稿",
    sbJustNow: "刚刚",
    sbMinsAgo: (m) => `${m}分钟`,
    sbHoursAgo: (h) => `${h}小时`,
    sbDaysAgo: (d) => `${d}天`,
    previewImage: "预览图片",
    previewClose: "关闭",
    previewDownload: "下载",
    previewZoomIn: "放大",
    previewZoomOut: "缩小",
    previewZoomReset: "重置缩放",
    previewResetDefault: "恢复默认",
    previewPrev: "上一张",
    previewNext: "下一张"
  };

  // ---- Sandboxed HTML Artifact / Embed Iframe Clipboard Bridge ----
  // Electron grants `clipboard-sanitized-write` to opaque-origin `sandbox="allow-scripts"` iframes,
  // whereas standard browsers block `navigator.clipboard.writeText` without `allow="clipboard-write"`
  // and omit `navigator.clipboard` altogether on non-HTTPS LAN origins.

  const IFRAME_CLIPBOARD_BRIDGE_BODY = `(function(){
    if (window.__MGY_IFRAME_CLIPBOARD_BRIDGE__) return;
    window.__MGY_IFRAME_CLIPBOARD_BRIDGE__ = true;
    var seq = 0;
    var pending = Object.create(null);
    window.addEventListener("message", function(e) {
      if (!e || e.source !== window.parent || !e.data || e.data.type !== "mgy:clipboard-write:ack") return;
      var entry = pending[e.data.id];
      if (!entry) return;
      delete pending[e.data.id];
      clearTimeout(entry.timer);
      if (e.data.ok !== false) entry.resolve();
      else entry.reject(new Error(e.data.error || "Clipboard write failed"));
    });
    function execCopySync(text) {
      try {
        var host = document.body || document.documentElement;
        if (!host) return false;
        var ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.setAttribute("aria-hidden", "true");
        ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;";
        var prev = document.activeElement;
        host.appendChild(ta);
        try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
        ta.select();
        try { ta.setSelectionRange(0, text.length); } catch (_) {}
        var ok = false;
        try { ok = !!document.execCommand("copy"); } catch (_) {}
        ta.remove();
        if (prev && prev !== ta && typeof prev.focus === "function") {
          try { prev.focus({ preventScroll: true }); } catch (_) {}
        }
        return ok;
      } catch (_) {
        return false;
      }
    }
    var nav = window.navigator;
    if (!nav) return;
    var origClipboard = null;
    try { origClipboard = nav.clipboard || null; } catch (_) {}
    var origWriteText = origClipboard && typeof origClipboard.writeText === "function"
      ? origClipboard.writeText.bind(origClipboard)
      : null;
    function bridgeWriteText(rawText) {
      var text = String(rawText == null ? "" : rawText);
      var syncOk = execCopySync(text);
      var nativePromise = null;
      if (origWriteText) {
        try { nativePromise = origWriteText(text); } catch (_) { nativePromise = null; }
      }
      function postToHost(alreadyCopied) {
        if (!window.parent || window.parent === window || typeof window.parent.postMessage !== "function") {
          return alreadyCopied ? Promise.resolve() : Promise.reject(new Error("Clipboard unavailable"));
        }
        return new Promise(function(resolve, reject) {
          var id = "mgy_cb_" + (++seq) + "_" + Date.now();
          var timer = setTimeout(function() {
            if (!pending[id]) return;
            delete pending[id];
            resolve();
          }, 300);
          pending[id] = { resolve: resolve, reject: reject, timer: timer };
          try {
            window.parent.postMessage({
              type: "mgy:clipboard-write",
              id: id,
              text: text,
              syncCopied: !!alreadyCopied
            }, "*");
          } catch (err) {
            delete pending[id];
            clearTimeout(timer);
            if (alreadyCopied) resolve();
            else reject(err);
          }
        });
      }
      if (nativePromise && typeof nativePromise.then === "function") {
        return nativePromise.then(
          function() {
            try {
              if (window.parent && window.parent !== window) {
                window.parent.postMessage({
                  type: "mgy:clipboard-write",
                  id: "mgy_cb_native_" + (++seq),
                  text: text,
                  syncCopied: true
                }, "*");
              }
            } catch (_) {}
          },
          function() { return postToHost(syncOk); }
        );
      }
      return postToHost(syncOk);
    }
    function fallbackWriteItems(items, fallbackErr) {
      if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === "function") {
        return items[0].getType("text/plain")
          .then(function(blob) { return blob.text(); })
          .then(function(txt) { return bridgeWriteText(txt); });
      }
      return Promise.reject(fallbackErr);
    }
    function bridgeWrite(items) {
      if (origClipboard && typeof origClipboard.write === "function") {
        try {
          return origClipboard.write(items).catch(function(err) { return fallbackWriteItems(items, err); });
        } catch (_) {}
      }
      return fallbackWriteItems(items, new Error("ClipboardItem write unavailable"));
    }
    try {
      if (origClipboard) {
        try {
          Object.defineProperty(origClipboard, "writeText", { configurable: true, writable: true, value: bridgeWriteText });
          return;
        } catch (_) {}
        if (typeof Clipboard !== "undefined" && Clipboard.prototype) {
          try {
            Object.defineProperty(Clipboard.prototype, "writeText", { configurable: true, writable: true, value: bridgeWriteText });
            return;
          } catch (_) {}
        }
      }
      var shim = { writeText: bridgeWriteText, write: bridgeWrite };
      try {
        Object.defineProperty(nav, "clipboard", { configurable: true, get: function() { return shim; } });
        return;
      } catch (_) {}
      if (typeof Navigator !== "undefined" && Navigator.prototype) {
        Object.defineProperty(Navigator.prototype, "clipboard", { configurable: true, get: function() { return shim; } });
      }
    } catch (_) {}
  })();`;

  function injectClipboardBridgeIntoSrcdoc(rawHtml) {
    if (typeof rawHtml !== "string" || !rawHtml) return rawHtml;
    if (rawHtml.includes('id="mgy-iframe-clipboard-bridge"')) return rawHtml;

    let nonceAttr = "";
    const cspMatch = rawHtml.match(/<meta\b[^>]*http-equiv\s*=\s*(["']?)Content-Security-Policy\1[^>]*>/i);
    if (cspMatch) {
      const tag = cspMatch[0];
      const contentMatch = tag.match(/\bcontent\s*=\s*(["'])([\s\S]*?)\1/i);
      if (contentMatch) {
        const policy = contentMatch[2];
        const scriptSrcMatch = policy.match(/(?:^|;)\s*script-src\s+([^;]+)/i);
        if (scriptSrcMatch) {
          const dir = scriptSrcMatch[1];
          if (/\b'none'/i.test(dir)) return rawHtml;
          if (!/'unsafe-inline'/i.test(dir)) {
            const nonceMatch = dir.match(/'nonce-([^']+)'/i);
            if (!nonceMatch) return rawHtml;
            nonceAttr = ` nonce="${nonceMatch[1]}"`;
          }
        } else if (/(?:^|;)\s*default-src\s+[^;]*'none'/i.test(policy)) {
          return rawHtml;
        }
      }
    }

    const scriptTag = `<script id="mgy-iframe-clipboard-bridge"${nonceAttr}>${IFRAME_CLIPBOARD_BRIDGE_BODY}\x3c/script>`;
    if (cspMatch && typeof cspMatch.index === "number") {
      const insertPos = cspMatch.index + cspMatch[0].length;
      return rawHtml.slice(0, insertPos) + scriptTag + rawHtml.slice(insertPos);
    }
    if (/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i.test(rawHtml)) {
      return rawHtml.replace(/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i, (m) => m + scriptTag);
    }
    if (/<html\b[^>]*>/i.test(rawHtml)) {
      return rawHtml.replace(/<html\b[^>]*>/i, (m) => m + scriptTag);
    }
    return scriptTag + rawHtml;
  }

  function execParentCopyFallback(text, restoreEl) {
    try {
      const host = document.body || document.documentElement;
      if (!host) return false;
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.setAttribute("aria-hidden", "true");
      ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;";
      host.appendChild(ta);
      try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
      ta.select();
      try { ta.setSelectionRange(0, text.length); } catch (_) {}
      let ok = false;
      try { ok = !!document.execCommand("copy"); } catch (_) {}
      ta.remove();
      if (restoreEl && typeof restoreEl.focus === "function") {
        try { restoreEl.focus({ preventScroll: true }); } catch (_) {}
      }
      return ok;
    } catch (_) {
      return false;
    }
  }

  function findMountedSourceIframe(sourceWin) {
    if (!sourceWin) return null;
    const frames = document.querySelectorAll("iframe");
    for (let i = 0; i < frames.length; i++) {
      if (frames[i].isConnected && frames[i].contentWindow === sourceWin) {
        return frames[i];
      }
    }
    return null;
  }

  function showCompactCopyToast() {
    // Disabled: do not render floating in-app toast banners.
    const stack = document.getElementById("mgy-toast-stack");
    if (stack) stack.remove();
    return null;
  }

  function installSandboxedIframeClipboardBridge() {
    const prevSetAttribute = Element.prototype.setAttribute;
    function ensureAllowClipboardWrite(iframe) {
      if (!iframe || iframe.tagName !== "IFRAME") return;
      const cur = iframe.getAttribute("allow") || "";
      if (/\bclipboard-write\b/i.test(cur)) return;
      const next = cur.trim() ? `${cur.trim().replace(/;\s*$/, "")}; clipboard-write` : "clipboard-write";
      prevSetAttribute.call(iframe, "allow", next);
    }

    if (typeof HTMLIFrameElement !== "undefined" && HTMLIFrameElement.prototype) {
      const desc = Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, "srcdoc");
      if (desc && typeof desc.set === "function" && desc.configurable) {
        Object.defineProperty(HTMLIFrameElement.prototype, "srcdoc", {
          configurable: true,
          enumerable: desc.enumerable,
          get: desc.get,
          set: function(val) {
            try {
              ensureAllowClipboardWrite(this);
              if (val != null) {
                const str = typeof val === "string" ? val : String(val);
                return desc.set.call(this, injectClipboardBridgeIntoSrcdoc(str));
              }
            } catch (_) {}
            return desc.set.call(this, val);
          }
        });
      }
    }

    Element.prototype.setAttribute = function(name, val) {
      if (this && this.tagName === "IFRAME" && typeof name === "string") {
        const lower = name.toLowerCase();
        if (lower === "srcdoc") {
          ensureAllowClipboardWrite(this);
          val = injectClipboardBridgeIntoSrcdoc(String(val == null ? "" : val));
        } else if (lower === "sandbox" && String(val || "").includes("allow-scripts")) {
          ensureAllowClipboardWrite(this);
        }
      }
      return prevSetAttribute.call(this, name, val);
    };

    const copyWriteTimestamps = [];
    window.addEventListener("message", async (e) => {
      if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:clipboard-write") return;
      const sourceFrame = findMountedSourceIframe(e.source);
      if (!sourceFrame) return;
      e.stopImmediatePropagation();

      const text = typeof e.data.text === "string" ? e.data.text : "";
      const reqId = e.data.id;
      const reply = (ok, error) => {
        try {
          sourceFrame.contentWindow?.postMessage({
            type: "mgy:clipboard-write:ack",
            id: reqId,
            ok: !!ok,
            error: error || undefined
          }, "*");
        } catch (_) {}
      };

      if (!text || text.length > 1048576) {
        reply(false, "Invalid clipboard payload");
        return;
      }

      const now = Date.now();
      while (copyWriteTimestamps.length > 0 && now - copyWriteTimestamps[0] > 2000) {
        copyWriteTimestamps.shift();
      }
      if (copyWriteTimestamps.length >= 8) {
        reply(false, "Rate limited");
        return;
      }
      copyWriteTimestamps.push(now);

      let copied = !!e.data.syncCopied;
      if (window.isSecureContext && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        try {
          await navigator.clipboard.writeText(text);
          copied = true;
        } catch (_) {}
      }
      if (!copied) {
        copied = execParentCopyFallback(text, sourceFrame);
      }

      reply(copied, copied ? undefined : "Clipboard write blocked");
      if (copied) {
        showCompactCopyToast();
      }
    }, true);
  }

  installSandboxedIframeClipboardBridge();

  // ---- Shared Utilities ----

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function fmtTok(n) {
    const v = Number(n || 0);
    if (!Number.isFinite(v) || v <= 0) return "0";
    if (v >= 1e9) return (v / 1e9).toFixed(2) + "B";
    if (v >= 1e6) return (v / 1e6).toFixed(2) + "M";
    if (v >= 1e3) return (v / 1e3).toFixed(v >= 1e5 ? 0 : 1) + "K";
    return String(Math.round(v));
  }

  function fmtNum(n) {
    return Number(n || 0).toLocaleString();
  }

  function serverNow() {
    return window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
  }

  function fmtCountdown(iso) {
    if (!iso) return "";
    const ts = Date.parse(iso);
    if (!Number.isFinite(ts)) return "";
    const diffMs = ts - serverNow();
    if (diffMs <= 0) return "";
    const diff = Math.floor(diffMs / 1000);
    if (diff < 60) return IS_EN ? "<1m" : (IS_TR ? "<1dk" : "<1分");
    const d = Math.floor(diff / 86400);
    const h = Math.floor((diff % 86400) / 3600);
    const m = Math.floor((diff % 3600) / 60);
    if (IS_EN) return d > 0 ? `${d}d ${h}h` : (h > 0 ? `${h}h ${m}m` : `${m}m`);
    if (IS_TR) return d > 0 ? `${d}g ${h}sa` : (h > 0 ? `${h}sa ${m}dk` : `${m}dk`);
    if (IS_JA) return d > 0 ? `${d}日${h}時間` : (h > 0 ? `${h}時間${m}分` : `${m}分`);
    const uH = IS_ZH_HANT ? "時" : "时";
    return d > 0 ? `${d}天${h}${uH}` : (h > 0 ? `${h}${uH}${m}分` : `${m}分`);
  }

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function maskEmailAddr(email, masked) {
    const s = String(email || "");
    if (!masked || !s.includes("@")) return s;
    const [u, dom] = s.split("@");
    const head = u.slice(0, Math.min(2, u.length));
    const tail = u.length > 3 ? u.slice(-1) : "";
    return `${head}***${tail}@${dom}`;
  }

  function pctColor(pct, invertForUsage) {
    if (invertForUsage) {
      if (pct >= 85) return "var(--mgy-red-text)";
      if (pct >= 62) return "var(--mgy-orange-text)";
      return "var(--mgy-green-text)";
    }
    if (pct <= 15) return "var(--mgy-red-text)";
    if (pct < 40) return "var(--mgy-orange-text)";
    return "var(--mgy-green-text)";
  }

  function contextRingSvg(pct, color) {
    const r = 5.5;
    const c = 2 * Math.PI * r;
    const clamped = Math.max(0, Math.min(100, Number(pct || 0)));
    const dash = (clamped / 100) * c;
    return `<svg class="mgy-ctx-ring-svg" width="13" height="13" viewBox="0 0 16 16" style="flex:0 0 auto;transform:rotate(-90deg);"><circle cx="8" cy="8" r="${r}" fill="none" stroke="currentColor" stroke-opacity="0.22" stroke-width="2"/><circle cx="8" cy="8" r="${r}" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-dasharray="${dash.toFixed(2)} ${c.toFixed(2)}"/></svg>`;
  }

  // ---- Native Design-Token Styles (100% bound to Antigravity CSS variables) ----

  function ensureStyles() {
    if (document.getElementById("mgy-power-tools-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-power-tools-css";
    st.textContent = `
      /* Composer context-bar inline turn controls — aligned right beside host/project/branch triggers */
      #mgy-titlebar-turn-group {
        display: none;
        align-items: center;
        gap: 2px;
        height: 28px;
        margin-left: auto;
        margin-right: 0;
        flex: 0 0 auto;
        flex-shrink: 0;
        -webkit-app-region: no-drag;
        user-select: none;
      }
      .mgy-tb-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: 28px;
        padding: 0 7px;
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        touch-action: manipulation;
        transition: background-color 120ms ease, color 120ms ease, opacity 120ms ease;
      }
      .mgy-tb-btn.icon-only {
        width: calc(28px * var(--app-font-scale, 1));
        min-width: 28px;
        padding: 0;
      }
      #mgy-tb-outline .mgy-tb-label-compact {
        display: none;
      }
      @media (hover: hover) and (pointer: fine) {
        .mgy-tb-btn:hover:not(:disabled) {
          background: var(--mgy-surface-hover);
          color: var(--mgy-ink);
        }
      }
      .mgy-tb-btn:active:not(:disabled),
      .mgy-tb-btn.active {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-tb-btn:disabled {
        opacity: 0.32;
        cursor: default;
        pointer-events: none;
      }
      .mgy-tb-sep {
        width: 1px;
        height: 14px;
        background: var(--mgy-line-strong);
        margin: 0 3px;
        flex: 0 0 auto;
      }

      /* Turn-jump target highlight: translucent design-system wash + dashed accent outline + global corner radius */
      .mgy-turn-jump-highlight {
        border-radius: var(--agy-radius-card, 19px) !important;
        background-color: var(--mgy-accent-soft, rgba(15, 118, 110, 0.09)) !important;
        outline: 1.5px dashed var(--mgy-accent, #0f766e);
        outline: 1.5px dashed color-mix(in srgb, var(--mgy-accent, #0f766e) 58%, transparent) !important;
        outline-offset: -1.5px;
        transition: background-color 280ms var(--mgy-ease), outline-color 280ms var(--mgy-ease);
      }
      .mgy-turn-jump-highlight.is-fading {
        background-color: transparent !important;
        outline-color: transparent !important;
      }

      /* Main conversation pane fullscreen toggle (mounted before overflow menu in pane-titlebar-toolbar) */
      #mgy-main-fullscreen-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 28px;
        height: 28px;
        min-width: 28px;
        min-height: 28px;
        padding: 0;
        border: none;
        border-radius: var(--agy-radius-field, 18px);
        background: transparent;
        color: var(--secondary-foreground, var(--mgy-ink-2));
        cursor: pointer;
        flex: 0 0 auto;
        -webkit-app-region: no-drag;
        app-region: no-drag;
        user-select: none;
        touch-action: manipulation;
        transition: background-color 140ms ease, color 140ms ease;
      }
      #mgy-main-fullscreen-btn svg {
        width: 18px;
        height: 18px;
        display: block;
        pointer-events: none;
      }
      @media (hover: hover) and (pointer: fine) {
        #mgy-main-fullscreen-btn:hover {
          background: var(--secondary, var(--mgy-surface-hover));
          color: var(--foreground, var(--mgy-ink));
        }
      }
      #mgy-main-fullscreen-btn:active {
        background: var(--secondary, var(--mgy-surface-active));
        color: var(--foreground, var(--mgy-ink));
      }
      #mgy-main-fullscreen-btn:focus-visible {
        outline: 2px solid var(--mgy-accent);
        outline-offset: 2px;
      }
      .mgy-img-preview-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 28px;
        height: 28px;
        min-width: 28px;
        min-height: 28px;
        padding: 0;
        border: none;
        border-radius: var(--agy-radius-field, 8px);
        background: transparent;
        color: var(--secondary-foreground, var(--mgy-ink-2));
        cursor: pointer;
        flex: 0 0 auto;
        -webkit-app-region: no-drag;
        app-region: no-drag;
        user-select: none;
        touch-action: manipulation;
        transition: background-color 140ms ease, color 140ms ease, transform 110ms ease;
      }
      .mgy-img-preview-btn svg {
        width: 18px;
        height: 18px;
        display: block;
        pointer-events: none;
      }
      @media (hover: hover) and (pointer: fine) {
        .mgy-img-preview-btn:hover {
          background: var(--secondary, var(--mgy-surface-hover));
          color: var(--foreground, var(--mgy-ink));
        }
      }
      .mgy-img-preview-btn:active {
        background: var(--secondary, var(--mgy-surface-active));
        color: var(--foreground, var(--mgy-ink));
        transform: scale(0.95);
      }
      .mgy-img-preview-btn:focus-visible {
        outline: 2px solid var(--mgy-accent);
        outline-offset: 2px;
      }
      #mgy-media-lightbox-root {
        position: fixed;
        inset: 0;
        z-index: 2147483000;
        pointer-events: auto;
      }
      #mgy-media-lightbox-root [data-testid="modal-backdrop"] {
        position: absolute;
        inset: 0;
        background: rgba(15, 23, 42, 0.74);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
      }
      html.dark #mgy-media-lightbox-root [data-testid="modal-backdrop"],
      html[style*="color-scheme: dark"] #mgy-media-lightbox-root [data-testid="modal-backdrop"],
      body.dark #mgy-media-lightbox-root [data-testid="modal-backdrop"],
      body.theme-dark #mgy-media-lightbox-root [data-testid="modal-backdrop"] {
        background: rgba(7, 11, 20, 0.84);
      }
      #mgy-media-lightbox-root [data-testid="media-modal"] {
        position: absolute;
        inset: 0;
        display: flex;
        flex-direction: column;
        justify-content: space-between;
        overflow: hidden;
        outline: none;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-header"] {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 12px;
        width: 100%;
        flex: 0 0 auto;
        pointer-events: none;
      }
      #mgy-media-lightbox-root .mgy-mm-header-left,
      #mgy-media-lightbox-root .mgy-mm-header-actions {
        display: inline-flex;
        align-items: center;
        gap: 8px;
        min-width: 0;
        pointer-events: auto;
      }
      #mgy-media-lightbox-root .mgy-mm-title-pill,
      #mgy-media-lightbox-root .mgy-mm-counter-pill,
      [data-testid="media-modal"] .mgy-mm-counter-pill[data-mgy-native-gallery-ui="1"] {
        padding: 5px 12px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--card, #ffffff);
        border: 1px solid var(--border, #e4e4e7);
        color: var(--foreground, #18181b);
        font-size: 12.5px;
        font-weight: 500;
        line-height: 1.35;
        box-shadow: 0 2px 8px rgba(0, 0, 0, 0.14);
      }
      #mgy-media-lightbox-root .mgy-mm-title-pill {
        max-width: min(64vw, 560px);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        user-select: text;
      }
      #mgy-media-lightbox-root .mgy-mm-counter-pill,
      [data-testid="media-modal"] .mgy-mm-counter-pill[data-mgy-native-gallery-ui="1"] {
        flex: 0 0 auto;
        font-variant-numeric: tabular-nums;
        user-select: none;
      }
      [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
      [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
      #mgy-media-lightbox-root [data-testid="media-modal-previous"],
      #mgy-media-lightbox-root [data-testid="media-modal-next"] {
        position: absolute;
        top: 50%;
        transform: translateY(-50%);
        z-index: 25;
        width: 36px;
        height: 36px;
        padding: 0;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--card, #ffffff);
        border: 1px solid var(--border, #e4e4e7);
        color: var(--foreground, #18181b);
        box-shadow: 0 4px 14px rgba(0, 0, 0, 0.18);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        pointer-events: auto;
        touch-action: manipulation;
        transition: background-color 140ms ease, border-color 140ms ease, opacity 140ms ease;
      }
      [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
      #mgy-media-lightbox-root [data-testid="media-modal-previous"] {
        left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px));
      }
      [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
      #mgy-media-lightbox-root [data-testid="media-modal-next"] {
        right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px));
      }
      [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      #mgy-media-lightbox-root [data-testid="media-modal-previous"]:hover:not(:disabled),
      #mgy-media-lightbox-root [data-testid="media-modal-next"]:hover:not(:disabled) {
        background: #f4f4f5;
        border-color: #d4d4d8;
      }
      html.dark [data-testid="media-modal"] .mgy-mm-counter-pill[data-mgy-native-gallery-ui="1"],
      html[style*="color-scheme: dark"] [data-testid="media-modal"] .mgy-mm-counter-pill[data-mgy-native-gallery-ui="1"],
      body.dark [data-testid="media-modal"] .mgy-mm-counter-pill[data-mgy-native-gallery-ui="1"],
      body.theme-dark [data-testid="media-modal"] .mgy-mm-counter-pill[data-mgy-native-gallery-ui="1"],
      html.dark [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
      html.dark [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
      html[style*="color-scheme: dark"] [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
      html[style*="color-scheme: dark"] [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
      body.dark [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
      body.dark [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
      body.theme-dark [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
      body.theme-dark [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"] {
        background: var(--popover, #2b3b52);
        border-color: rgba(148, 179, 218, 0.38);
        color: var(--popover-foreground, #edf2f7);
      }
      html.dark [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      html.dark [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      html[style*="color-scheme: dark"] [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      html[style*="color-scheme: dark"] [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      body.dark [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      body.dark [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      body.theme-dark [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"]:hover:not(:disabled),
      body.theme-dark [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"]:hover:not(:disabled) {
        background: #334560;
        border-color: rgba(148, 179, 218, 0.44);
      }
      @media (max-width: 640px) {
        [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
        [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
        #mgy-media-lightbox-root [data-testid="media-modal-previous"],
        #mgy-media-lightbox-root [data-testid="media-modal-next"] {
          top: 50% !important;
          bottom: auto !important;
          transform: translateY(-50%) !important;
          width: 38px !important;
          height: 38px !important;
        }
        [data-testid="media-modal"] [data-testid="media-modal-previous"][data-mgy-ai-ui="1"],
        #mgy-media-lightbox-root [data-testid="media-modal-previous"] {
          left: max(10px, calc(env(safe-area-inset-left, 0px) + 10px)) !important;
        }
        [data-testid="media-modal"] [data-testid="media-modal-next"][data-mgy-ai-ui="1"],
        #mgy-media-lightbox-root [data-testid="media-modal-next"] {
          right: max(10px, calc(env(safe-area-inset-right, 0px) + 10px)) !important;
        }
      }
      #mgy-mm-switch-veil {
        position: fixed;
        inset: 0;
        z-index: 4999;
        background: rgba(0, 0, 0, 0.45);
        pointer-events: none;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-header"] button {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        padding: 0;
        border: 1px solid var(--border, #e4e4e7);
      }
      #mgy-media-lightbox-root [data-testid="media-modal-stage"] {
        position: relative;
        flex: 1 1 0%;
        min-height: 0;
        width: 100%;
        display: flex;
        align-items: center;
        justify-content: center;
        overflow: hidden;
        cursor: zoom-out;
      }
      #mgy-media-lightbox-root .mgy-mm-stage-inner {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 100%;
        height: 100%;
        min-height: 0;
        box-sizing: border-box;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-image"] {
        max-width: min(92vw, 100%);
        max-height: 100%;
        width: auto;
        height: auto;
        object-fit: contain;
        display: block;
        border-radius: 6px;
        box-shadow: 0 20px 56px rgba(0, 0, 0, 0.42);
        transform-origin: center center;
        transition: transform 120ms ease-out;
        will-change: transform;
        cursor: zoom-in;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-image"].is-interacting {
        transition: none !important;
      }
      #mgy-media-lightbox-root .mgy-mm-footer {
        display: flex;
        align-items: center;
        justify-content: center;
        gap: 8px;
        width: 100%;
        flex: 0 0 auto;
        pointer-events: none;
      }
      [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"] {
        pointer-events: auto;
        box-sizing: border-box;
        height: 34px;
        padding: 0 12px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--card, #ffffff);
        border: 1px solid var(--border, #e4e4e7);
        color: var(--foreground, #18181b);
        box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex: 0 0 auto;
        font-family: inherit;
        font-size: 12px;
        font-weight: 500;
        line-height: 1;
        white-space: nowrap;
        cursor: pointer;
        touch-action: manipulation;
        transition: background-color 140ms ease, border-color 140ms ease, opacity 140ms ease;
      }
      @media (max-width: 640px) {
        [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"] {
          height: 40px;
          padding: 0 14px;
          font-size: 13px;
        }
      }
      [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"]:hover:not(:disabled) {
        background: #f4f4f5;
        border-color: #d4d4d8;
      }
      [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"]:disabled {
        opacity: 0.42;
        cursor: default;
        pointer-events: none;
      }
      html.dark [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"],
      html[style*="color-scheme: dark"] [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"],
      body.dark [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"],
      body.theme-dark [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"] {
        background: var(--popover, #2b3b52);
        border-color: rgba(148, 179, 218, 0.38);
        color: var(--popover-foreground, #edf2f7);
      }
      html.dark [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"]:hover:not(:disabled),
      html[style*="color-scheme: dark"] [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"]:hover:not(:disabled),
      body.dark [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"]:hover:not(:disabled),
      body.theme-dark [data-testid="media-modal"] [data-testid="mgy-media-modal-reset-default"]:hover:not(:disabled) {
        background: #334560;
        border-color: rgba(148, 179, 218, 0.44);
      }
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] {
        pointer-events: auto;
        display: inline-flex;
        align-items: center;
        background: var(--card, #ffffff);
        border: 1px solid var(--border, #e4e4e7);
        color: var(--foreground, #18181b);
        box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);
      }
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] button {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        border: none;
        background: transparent;
        color: var(--foreground, #18181b);
        font-size: 12px;
        font-weight: 600;
        font-variant-numeric: tabular-nums;
        cursor: pointer;
        padding: 0 8px;
        transition: background-color 120ms ease;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-out"],
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-in"] {
        padding: 0;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] button[data-testid="media-modal-zoom-reset"] {
        min-width: 54px;
      }
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] button:hover:not(:disabled) {
        background: var(--secondary, rgba(128, 128, 128, 0.14));
      }
      #mgy-media-lightbox-root [data-testid="media-modal-zoom-controls"] button:disabled {
        opacity: 0.42;
        cursor: default;
      }
      @media (max-width: 560px) {
        #mgy-main-fullscreen-btn {
          display: none !important;
        }
      }
      [data-testid="mobile-layout"] #mgy-main-fullscreen-btn {
        display: none !important;
      }
      /* Maximized main conversation pane — mirrors native data-side-panel-maximized full-viewport inset card */
      html[data-mgy-main-maximized="1"] .agy-inset-shell > .absolute.left-0.top-0,
      html[data-mgy-main-maximized="1"] .agy-inset-shell > [data-testid="sidebar-peek-hot-zone"],
      html[data-mgy-main-maximized="1"] .agy-inset-shell > [data-testid="sidebar-split"] > :first-child,
      html[data-mgy-main-maximized="1"] .agy-inset-shell > [data-testid="sidebar-split"] > [data-split-sash],
      html[data-mgy-main-maximized="1"] .agy-inset-shell [data-testid="aux-pane-split"] > [data-split-sash],
      html[data-mgy-main-maximized="1"] .agy-inset-shell [data-testid="aux-pane-split"] > :last-child,
      html[data-mgy-main-maximized="1"] .agy-inset-shell > .absolute.right-0 [data-testid="toggle-maximize-pane"],
      html[data-mgy-main-maximized="1"] .agy-inset-shell > .absolute.right-0 [data-testid="right-cluster-fade"] {
        display: none !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell > [data-testid="sidebar-split"] > :last-child,
      html[data-mgy-main-maximized="1"] .agy-inset-shell [data-testid="aux-pane-split"] > :first-child {
        flex: 1 1 100% !important;
        width: 100% !important;
        max-width: 100% !important;
        min-width: 0 !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-layout-vars {
        --sidebar-width: 0px !important;
        --aux-pane-width: 0px !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-header] {
        padding-left: var(--card-gap, 8px) !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell [data-main-content-header] .agy-layout-vars:not([data-testid="pane-titlebar-toolbar"]) {
        padding-left: 8px !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell:has(> .absolute.right-0 [data-testid="toggle-aux-sidebar"]) [data-main-content-header] [data-testid="pane-titlebar-toolbar"] {
        padding-right: 40px !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body],
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body] .agy-layout-vars {
        --card-gap-left: var(--card-gap, 8px) !important;
        --card-gap-right: var(--card-gap, 8px) !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body] {
        margin: 0 var(--card-gap, 8px) var(--card-gap, 8px) var(--card-gap, 8px) !important;
        border-radius: var(--agy-radius-shell, var(--card-radius, 20px)) !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body]::after {
        right: 0 !important;
        border-radius: var(--agy-radius-shell, var(--card-radius, 20px)) !important;
        box-shadow: inset 0 0 0 1px var(--card-edge) !important;
      }
      html[data-mgy-main-maximized="1"] .agy-inset-shell .agy-sheet[data-sheet-inset] [data-main-content-body]::before {
        box-shadow: none !important;
      }
      html[data-mgy-main-maximized="1"] body [data-testid="aux-pane-split"][data-mgy-split-open="1"] .browser-hole-opaque > div.flex-1.min-h-0.flex.flex-col:not(.rounded-full):not([class*="rounded-full"]),
      html[data-mgy-main-maximized="1"] body [data-testid="aux-pane-split"] .browser-hole-opaque > div.flex-1.min-h-0.flex.flex-col:not(.rounded-full):not([class*="rounded-full"]) {
        border-radius: var(--agy-radius-shell, 29px) !important;
      }
      /* Maximized main chat floating composer (mirrors native agy-floating-composer-pill / expanded) */
      @keyframes mgyMainComposerFadeIn {
        from { opacity: 0; }
        to { opacity: 1; }
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="collapsed"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] [data-testid="autoscroll-viewport"] > div {
        padding-bottom: 84px !important;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] [data-testid="autoscroll-viewport"] > div {
        padding-bottom: var(--mgy-main-fc-safe-bottom, 168px) !important;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="collapsed"] .agy-inset-shell [data-main-content-body] .agy-scroll-bottom {
        bottom: 76px !important;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"] .agy-inset-shell [data-main-content-body] .agy-scroll-bottom {
        bottom: calc(var(--mgy-main-fc-safe-bottom, 168px) - 4px) !important;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="collapsed"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] > div:has([data-testid="agent-input-box"]) {
        display: none !important;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"] .agy-inset-shell [data-main-content-body] [data-testid="conversation-view"] > div:has([data-testid="agent-input-box"]) {
        position: fixed !important;
        left: 0 !important;
        right: 0 !important;
        bottom: 28px !important;
        margin: 0 auto !important;
        width: min(680px, calc(100vw - 32px)) !important;
        max-width: calc(100vw - 32px) !important;
        padding: 0 !important;
        z-index: 40 !important;
        animation: mgyMainComposerFadeIn 160ms var(--mgy-ease);
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"] .agy-inset-shell [data-main-content-body] [data-testid="agent-input-box"] .surface-composer {
        box-shadow: 0 12px 32px -10px rgb(10 10 12 / 0.16), 0 4px 12px -2px rgb(10 10 12 / 0.08) !important;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="expanded"]:is(.dark, .theme-dark, [style*="color-scheme: dark"], [style*="color-scheme:dark"], :has(> body.dark), :has(> body.theme-dark)) .agy-inset-shell [data-main-content-body] [data-testid="agent-input-box"] .surface-composer {
        box-shadow: 0 18px 44px -10px rgb(0 0 0 / 0.56), 0 4px 12px -2px rgb(0 0 0 / 0.34) !important;
      }
      #mgy-main-floating-composer-host {
        position: fixed;
        left: 0;
        right: 0;
        bottom: 28px;
        z-index: 35;
        display: none;
        justify-content: center;
        padding: 0 16px;
        pointer-events: none;
      }
      html[data-mgy-main-maximized="1"][data-mgy-main-composer="collapsed"] #mgy-main-floating-composer-host[data-visible="1"] {
        display: flex;
      }
      #mgy-main-floating-pill {
        pointer-events: auto;
        position: relative;
        display: flex;
        flex-direction: column;
        width: min(240px, calc(100vw - 32px));
        padding: 0;
        border-radius: var(--agy-radius-panel, 21px) !important;
        background: var(--card, var(--mgy-surface));
        box-shadow: 0 12px 32px -10px rgb(10 10 12 / 0.16), 0 4px 12px -2px rgb(10 10 12 / 0.08) !important;
        font-family: inherit;
        transition: width 200ms var(--mgy-ease), box-shadow 180ms var(--mgy-ease);
      }
      #mgy-main-floating-pill[data-has-attachments="true"],
      #mgy-main-floating-pill[data-has-draft="true"] {
        width: min(296px, calc(100vw - 32px));
      }
      #mgy-main-floating-pill[data-has-status="true"] {
        width: min(332px, calc(100vw - 32px));
      }
      #mgy-main-floating-pill[data-has-status="true"][data-has-attachments="true"] {
        width: min(392px, calc(100vw - 32px));
      }
      :root:has(> body.dark) #mgy-main-floating-pill,
      :root:has(> body.theme-dark) #mgy-main-floating-pill,
      html.dark #mgy-main-floating-pill,
      html.theme-dark #mgy-main-floating-pill,
      html[style*="color-scheme: dark"] #mgy-main-floating-pill,
      html[style*="color-scheme:dark"] #mgy-main-floating-pill {
        box-shadow: 0 18px 44px -10px rgb(0 0 0 / 0.56), 0 4px 12px -2px rgb(0 0 0 / 0.34) !important;
      }
      #mgy-main-floating-pill .mgy-fc-card {
        display: flex;
        align-items: center;
        gap: 8px;
        min-height: 44px;
        width: 100%;
        padding: 8px !important;
        background: var(--card, var(--mgy-surface));
        border-radius: max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) !important;
        box-sizing: border-box;
      }
      #mgy-main-floating-trigger {
        display: flex;
        align-items: center;
        gap: 8px;
        flex: 1 1 auto;
        min-width: 0;
        min-height: 28px;
        align-self: stretch;
        margin: 0;
        padding: 0;
        border: none;
        background: transparent;
        text-align: left;
        cursor: text;
        outline: none;
        font-family: inherit;
      }
      #mgy-main-floating-pill .mgy-fc-status {
        display: none;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        white-space: nowrap;
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        line-height: 20px;
        color: var(--muted-foreground, var(--mgy-ink-2));
        user-select: none;
      }
      #mgy-main-floating-pill .mgy-fc-status svg {
        width: 14px;
        height: 14px;
        flex: 0 0 auto;
      }
      #mgy-main-floating-pill[data-has-status="true"] .mgy-fc-status {
        display: inline-flex;
      }
      #mgy-main-floating-pill .mgy-fc-sep {
        display: none;
        width: 1px;
        height: 14px;
        background: var(--mgy-line-strong);
        flex: 0 0 auto;
      }
      #mgy-main-floating-pill[data-has-status="true"] .mgy-fc-sep {
        display: inline-block;
      }
      #mgy-main-floating-text {
        flex: 1 1 auto;
        min-width: 0;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        font-size: var(--mgy-fs-base);
        line-height: 20px;
        color: var(--foreground, var(--mgy-ink));
        opacity: 0.6;
        user-select: none;
      }
      #mgy-main-floating-pill[data-has-draft="true"] #mgy-main-floating-text {
        opacity: 0.9;
      }
      #mgy-main-floating-badge {
        display: none;
        align-items: center;
        gap: 4px;
        flex-shrink: 0;
        padding: 2px 6px;
        border-radius: var(--agy-radius-micro, 6px);
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--secondary-foreground, var(--mgy-ink-2));
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        white-space: nowrap;
        user-select: none;
      }
      #mgy-main-floating-pill[data-has-attachments="true"] #mgy-main-floating-badge {
        display: inline-flex;
      }
      #mgy-main-floating-mic {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 28px;
        height: 28px;
        flex: 0 0 auto;
        margin: 0;
        padding: 0;
        border: none;
        border-radius: var(--agy-radius-field, 18px);
        background: transparent;
        color: var(--secondary-foreground, var(--mgy-ink-2));
        cursor: pointer;
        outline: none;
        transition: background-color 150ms ease, color 150ms ease;
      }
      #mgy-main-floating-mic svg {
        width: 18px;
        height: 18px;
        display: block;
        pointer-events: none;
      }
      @media (hover: hover) and (pointer: fine) {
        #mgy-main-floating-mic:hover {
          background: var(--secondary, var(--mgy-surface-hover));
          color: var(--foreground, var(--mgy-ink));
        }
      }
      #mgy-main-floating-mic:active {
        background: var(--secondary, var(--mgy-surface-active));
      }

      /* Animated image (GIF / animated WebP / APNG) click-to-play overlay — paused on frame 0 by default */
      .mgy-anim-toggle-btn {
        position: absolute;
        z-index: 25;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        border: 1px solid rgba(255, 255, 255, 0.22);
        background: rgba(15, 23, 42, 0.72);
        color: #ffffff;
        backdrop-filter: blur(8px);
        -webkit-backdrop-filter: blur(8px);
        box-shadow: 0 6px 20px rgba(0, 0, 0, 0.28);
        cursor: pointer;
        outline: none;
        user-select: none;
        -webkit-user-select: none;
        transition: transform 150ms cubic-bezier(0.16, 1, 0.3, 1), background-color 150ms ease, opacity 150ms ease;
      }
      .mgy-anim-toggle-btn.is-paused {
        top: 50%;
        left: 50%;
        transform: translate(-50%, -50%);
        width: 48px;
        height: 48px;
        padding: 0;
        border-radius: 9999px;
      }
      .mgy-anim-toggle-btn.is-paused svg {
        margin-left: 2px;
      }
      .mgy-anim-toggle-btn.is-playing {
        right: 12px;
        bottom: 12px;
        height: 30px;
        padding: 0 10px;
        border-radius: 9999px;
        font-size: 12px;
        font-weight: 500;
        line-height: 1;
        opacity: 0.82;
      }
      @media (hover: hover) and (pointer: fine) {
        .mgy-anim-toggle-btn.is-paused:hover {
          background: rgba(15, 23, 42, 0.88);
          transform: translate(-50%, -50%) scale(1.06);
        }
        .mgy-anim-toggle-btn.is-playing:hover {
          background: rgba(15, 23, 42, 0.88);
          opacity: 1;
        }
      }
      .mgy-anim-toggle-btn.is-paused:active {
        transform: translate(-50%, -50%) scale(0.96);
      }
      .mgy-anim-toggle-btn.is-playing:active {
        transform: scale(0.96);
      }
      .mgy-anim-toggle-btn:focus-visible {
        box-shadow: 0 0 0 2px #ffffff, 0 0 0 4px rgba(15, 23, 42, 0.85);
      }
      .mgy-svg-inline-paused,
      .mgy-svg-inline-paused * {
        animation-play-state: paused !important;
      }

      /* Composer footer context indicator — matches native agy-composer-footer controls with zero layout shift */
      @keyframes mgyCtxPulse {
        0%, 100% { opacity: 0.34; }
        50% { opacity: 0.72; }
      }
      #mgy-composer-ctx-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 5px;
        min-width: calc(82px * var(--app-font-scale, 1));
        height: calc(var(--spacing, 0.25rem) * 7);
        padding: 0 8px;
        margin-right: 2px;
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        transition: background-color 120ms ease, color 120ms ease;
      }
      #mgy-composer-ctx-btn > * {
        pointer-events: none;
      }
      #mgy-composer-ctx-btn.mgy-ctx-loading {
        cursor: default;
        pointer-events: none;
      }
      .mgy-ctx-skel-ring {
        width: 12px;
        height: 12px;
        border-radius: 999px;
        border: 1.75px solid var(--mgy-ink-3);
        flex: 0 0 auto;
        animation: mgyCtxPulse 1.35s ease-in-out infinite;
      }
      .mgy-ctx-skel-bar {
        width: 48px;
        height: 9px;
        border-radius: var(--agy-radius-micro, 8px);
        background: var(--mgy-surface-hover);
        flex: 0 0 auto;
        animation: mgyCtxPulse 1.35s ease-in-out infinite;
      }
      /* Portrait phone composer declutter: show compact "^ 34/50 v" turn nav (hide TOC icon & verbose label), collapse context token pill to tap-for-details ring icon */
      @media (max-width: 560px) {
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group,
        .surface-composer #mgy-titlebar-turn-group {
          gap: 1px;
        }
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group #mgy-tb-outline,
        .surface-composer #mgy-titlebar-turn-group #mgy-tb-outline {
          padding: 0 4px;
          gap: 0;
          min-width: 0;
          height: 28px;
          font-size: var(--mgy-fs-sm);
        }
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group #mgy-tb-outline svg,
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group #mgy-tb-outline .mgy-tb-label-full,
        .surface-composer #mgy-titlebar-turn-group #mgy-tb-outline svg,
        .surface-composer #mgy-titlebar-turn-group #mgy-tb-outline .mgy-tb-label-full {
          display: none !important;
        }
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group #mgy-tb-outline .mgy-tb-label-compact,
        .surface-composer #mgy-titlebar-turn-group #mgy-tb-outline .mgy-tb-label-compact {
          display: inline;
        }
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group .mgy-tb-btn.icon-only,
        .surface-composer #mgy-titlebar-turn-group .mgy-tb-btn.icon-only {
          width: 26px;
          min-width: 26px;
          height: 28px;
          flex: 0 0 26px;
        }
        [data-testid="mobile-layout"] #mgy-titlebar-turn-group .mgy-tb-btn.icon-only svg,
        .surface-composer #mgy-titlebar-turn-group .mgy-tb-btn.icon-only svg {
          width: 15px;
          height: 15px;
        }
        [data-testid="mobile-layout"] #mgy-composer-ctx-btn,
        .surface-composer #mgy-composer-ctx-btn {
          min-width: calc(var(--spacing, 0.25rem) * 7);
          width: calc(var(--spacing, 0.25rem) * 7);
          height: calc(var(--spacing, 0.25rem) * 7);
          padding: 0;
          gap: 0;
          margin-right: 0;
        }
        [data-testid="mobile-layout"] #mgy-composer-ctx-btn .mgy-ctx-label,
        [data-testid="mobile-layout"] #mgy-composer-ctx-btn .mgy-ctx-skel-bar,
        .surface-composer #mgy-composer-ctx-btn .mgy-ctx-label,
        .surface-composer #mgy-composer-ctx-btn .mgy-ctx-skel-bar {
          display: none !important;
        }
        [data-testid="mobile-layout"] #mgy-composer-ctx-btn .mgy-ctx-ring-svg,
        .surface-composer #mgy-composer-ctx-btn .mgy-ctx-ring-svg {
          width: 16px;
          height: 16px;
        }
        [data-testid="mobile-layout"] #mgy-composer-ctx-btn .mgy-ctx-skel-ring,
        .surface-composer #mgy-composer-ctx-btn .mgy-ctx-skel-ring {
          width: 15px;
          height: 15px;
        }
        #mgy-ctx-popover {
          max-height: calc(100dvh - env(safe-area-inset-top, 0px) - 72px) !important;
        }
      }
      :root,
      #mgy-pt-modal,
      #mgy-sc-select-popover,
      #mgy-global-tooltip,
      .mgy-native-popover,
      #mgy-next-prompt-bar,
      #mgy-desktop-quota-card {
        --mgy-fs-2xs: calc(0.75rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem));
        --mgy-fs-xs: var(--text-xs, calc(0.8125rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));
        --mgy-fs-sm: var(--text-sm, calc(0.8125rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));
        --mgy-fs-md: var(--text-compact, calc(0.875rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));
        --mgy-fs-base: var(--text-base, calc(0.875rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));
        --mgy-fs-lg: var(--text-lg, calc(1rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));
        --mgy-fs-xl: var(--text-xl, calc(1.125rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));
      }
      :root {
        --mgy-ease: cubic-bezier(0.16, 1, 0.3, 1);
        --mgy-spring: cubic-bezier(0.34, 1.32, 0.64, 1);
        --mgy-ink: #18181b;
        --mgy-ink-2: #52525b;
        --mgy-ink-3: #71717a;
        --mgy-on-ink: #ffffff;
        --mgy-accent: #0f766e;
        --mgy-accent-soft: rgba(15, 118, 110, 0.09);
        --mgy-green: #15803d;
        --mgy-green-text: #15803d;
        --mgy-green-soft: rgba(21, 128, 61, 0.1);
        --mgy-orange: #b45309;
        --mgy-orange-text: #b45309;
        --mgy-orange-soft: rgba(180, 83, 9, 0.1);
        --mgy-red: #b91c1c;
        --mgy-red-text: #b91c1c;
        --mgy-red-soft: rgba(185, 28, 28, 0.09);
        --mgy-link: #0f766e;
        --mgy-line: #e4e4e7;
        --mgy-line-strong: #d4d4d8;
        --mgy-border: #e4e4e7;
        --mgy-surface: #ffffff;
        --mgy-surface-sub: #fafafa;
        --mgy-surface-card: #ffffff;
        --mgy-popover: #ffffff;
        --mgy-surface-hover: rgba(24, 24, 27, 0.045);
        --mgy-surface-active: rgba(24, 24, 27, 0.07);
        --mgy-seg-bg: #ebedf0;
        --mgy-seg-border: #d8dce3;
        --mgy-seg-active: #ffffff;
        --mgy-seg-ink: #52525b;
        --mgy-seg-active-ink: #18181b;
        --mgy-switch-off: #d4d4d8;
        --mgy-shadow: 0 12px 32px -6px rgba(24, 24, 27, 0.12), 0 4px 12px -2px rgba(24, 24, 27, 0.06), 0 0 0 1px rgba(24, 24, 27, 0.07);
        --mgy-modal-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.25);
      }
      :root:has(> body.dark),
      :root:has(> body.dark-theme),
      :root:has(> body.theme-dark),
      body.dark,
      body.dark-theme,
      body.theme-dark,
      html.dark,
      html.dark-theme,
      html.theme-dark,
      html[style*="color-scheme: dark"],
      html[style*="color-scheme:dark"],
      [data-theme="dark"] {
        --mgy-ink: #edf2f7;
        --mgy-ink-2: #c5d1e0;
        --mgy-ink-3: #94a3b8;
        --mgy-on-ink: #0f172a;
        --mgy-accent: #2dd4bf;
        --mgy-accent-soft: rgba(45, 212, 191, 0.16);
        --mgy-green: #4ade80;
        --mgy-green-text: #4ade80;
        --mgy-green-soft: rgba(74, 222, 128, 0.16);
        --mgy-orange: #fbbf24;
        --mgy-orange-text: #fbbf24;
        --mgy-orange-soft: rgba(251, 191, 36, 0.16);
        --mgy-red: #f87171;
        --mgy-red-text: #f87171;
        --mgy-red-soft: rgba(248, 113, 113, 0.16);
        --mgy-link: #2dd4bf;
        --mgy-line: rgba(148, 179, 218, 0.22);
        --mgy-line-strong: rgba(148, 179, 218, 0.36);
        --mgy-border: rgba(148, 179, 218, 0.26);
        --mgy-surface: #1e293b;
        --mgy-surface-sub: #131c2e;
        --mgy-surface-card: #263449;
        --mgy-popover: #2b3b52;
        --mgy-surface-hover: rgba(148, 179, 218, 0.10);
        --mgy-surface-active: rgba(74, 93, 128, 0.36);
        --mgy-seg-bg: #1b2538;
        --mgy-seg-border: #31425c;
        --mgy-seg-active: #334563;
        --mgy-seg-ink: #9fb0c8;
        --mgy-seg-active-ink: #f8fafc;
        --mgy-switch-off: rgba(148, 179, 218, 0.26);
        --mgy-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
        --mgy-modal-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
      }
      #mgy-composer-ctx-btn:hover,
      #mgy-composer-ctx-btn.active {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      #mgy-desktop-cockpit-btn {
        flex: 0 0 auto;
        width: calc(24px * var(--app-font-scale, 1));
        height: calc(24px * var(--app-font-scale, 1));
        display: inline-flex;
        align-items: center;
        justify-content: center;
        background: transparent;
        border: none;
        color: var(--mgy-ink-3);
        cursor: pointer;
        padding: 0;
        border-radius: var(--agy-radius-field, 18px);
        line-height: 1;
        transition: background-color 160ms var(--mgy-ease), color 160ms var(--mgy-ease), transform 220ms var(--mgy-spring);
      }
      #mgy-desktop-cockpit-btn svg {
        width: calc(14px * var(--app-font-scale, 1));
        height: calc(14px * var(--app-font-scale, 1));
        display: block;
      }
      #mgy-desktop-cockpit-btn:hover {
        color: var(--mgy-ink);
        background: var(--sidebar-muted, var(--mgy-surface-hover));
      }
      #mgy-desktop-cockpit-btn:active {
        transform: scale(0.92);
      }

      /* Custom Global-Radius Tooltip (replaces native OS/browser title tooltips) */
      #mgy-global-tooltip {
        position: fixed;
        left: 0;
        top: 0;
        z-index: 100020;
        max-width: min(340px, calc(100vw - 16px));
        padding: calc(5px * var(--app-font-scale, 1)) calc(11px * var(--app-font-scale, 1));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--card, var(--mgy-surface));
        color: var(--foreground, var(--mgy-ink));
        border: 1px solid var(--border, var(--mgy-border));
        box-shadow: 0 8px 24px -6px rgba(0, 0, 0, 0.14), 0 2px 6px -2px rgba(0, 0, 0, 0.06);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        line-height: 1.4;
        font-weight: 450;
        white-space: pre-line;
        word-break: break-word;
        pointer-events: none;
        opacity: 0;
        transform: translate3d(var(--tx, 0px), var(--ty, 0px), 0) scale(0.96);
        transition: opacity 130ms var(--mgy-ease), transform 170ms var(--mgy-ease);
      }
      #mgy-global-tooltip.is-visible {
        opacity: 1;
        transform: translate3d(var(--tx, 0px), var(--ty, 0px), 0) scale(1);
      }
      :root:has(> body.dark) #mgy-global-tooltip,
      :root:has(> body.dark-theme) #mgy-global-tooltip,
      :root:has(> body.theme-dark) #mgy-global-tooltip,
      body.dark #mgy-global-tooltip,
      body.dark-theme #mgy-global-tooltip,
      body.theme-dark #mgy-global-tooltip,
      html.dark #mgy-global-tooltip,
      html.dark-theme #mgy-global-tooltip,
      html.theme-dark #mgy-global-tooltip,
      html[style*="color-scheme: dark"] #mgy-global-tooltip,
      html[style*="color-scheme:dark"] #mgy-global-tooltip,
      [data-theme="dark"] #mgy-global-tooltip {
        background: var(--popover, #2b3b52);
        color: var(--popover-foreground, #edf2f7);
        border-color: rgba(148, 179, 218, 0.38);
        box-shadow: 0 14px 36px -6px rgba(4, 10, 22, 0.68), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
      }

      /* Floating popovers (Outline & Context Details) — smooth entrance & exit, zero hard cuts */
      @keyframes mgyPopIn {
        from { opacity: 0; transform: translateY(6px) scale(0.98); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }
      .mgy-native-popover {
        position: fixed;
        z-index: 8100;
        background: var(--mgy-popover);
        color: var(--mgy-ink);
        border: 1px solid var(--mgy-line-strong);
        border-radius: var(--agy-radius-panel, 21px);
        box-shadow: var(--mgy-shadow);
        font-family: inherit;
        display: flex;
        flex-direction: column;
        overflow: hidden;
        opacity: 0;
        visibility: hidden;
        pointer-events: none;
        transform: translateY(6px) scale(0.978);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-ease), visibility 0s linear 180ms;
      }
      .mgy-native-popover[data-mgy-pop-dir="down"]:not(.is-open) {
        transform: translateY(-6px) scale(0.978);
      }
      .mgy-native-popover.is-open {
        opacity: 1;
        visibility: visible;
        pointer-events: auto;
        transform: translateY(0) scale(1);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-ease), visibility 0s linear 0s;
      }
      #mgy-outline-popover {
        width: min(calc(380px * var(--app-font-scale, 1)), calc(100vw - 16px));
        max-width: calc(100vw - 16px);
        max-height: calc(100dvh - 64px);
        font-size: var(--mgy-fs-sm);
        contain: layout style paint;
      }
      .mgy-ol-filter-input {
        width: 100%;
        box-sizing: border-box;
        min-height: calc(30px * var(--app-font-scale, 1));
        padding: calc(5px * var(--app-font-scale, 1)) 10px calc(5px * var(--app-font-scale, 1)) calc(28px * var(--app-font-scale, 1));
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-border);
        background: var(--mgy-surface-sub);
        color: var(--mgy-ink);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        outline: none;
      }
      .mgy-ol-filter-input:focus {
        border-color: var(--mgy-ink-2);
      }
      #mgy-ctx-popover {
        width: min(calc(412px * var(--app-font-scale, 1)), calc(100vw - 16px));
        max-width: calc(100vw - 16px);
        max-height: calc(100dvh - 16px);
        overflow-y: auto;
        overscroll-behavior: contain;
        scrollbar-width: none !important;
        -ms-overflow-style: none !important;
        padding: 8px;
        gap: 8px;
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        box-sizing: border-box;
        contain: layout style paint;
      }
      #mgy-ctx-popover::-webkit-scrollbar {
        display: none !important;
        width: 0 !important;
        height: 0 !important;
      }
      .mgy-ctx-summary-card,
      .mgy-ctx-split-card {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding: 8px;
        border-radius: var(--agy-radius-card, 19px);
        background: var(--mgy-surface-card);
        border: 1px solid var(--mgy-line);
        font-size: var(--mgy-fs-sm);
        font-variant-numeric: tabular-nums;
        flex-shrink: 0;
      }
      .mgy-ctx-metrics-card {
        display: grid;
        grid-template-columns: 1fr 1fr;
        border-radius: var(--agy-radius-card, 19px);
        background: var(--mgy-surface-card);
        border: 1px solid var(--mgy-line);
        overflow: hidden;
        font-size: var(--mgy-fs-sm);
        font-variant-numeric: tabular-nums;
        flex-shrink: 0;
      }
      .mgy-ctx-metric-cell {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 8px;
        min-width: 0;
        box-sizing: border-box;
        border-bottom: 1px solid var(--mgy-line);
      }
      .mgy-ctx-metric-cell:nth-child(odd) {
        border-right: 1px solid var(--mgy-line);
      }
      .mgy-ctx-metric-cell:nth-last-child(-n+2) {
        border-bottom: none;
      }
      .mgy-ctx-metric-lbl {
        color: var(--mgy-ink-2);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-ctx-metric-val {
        color: var(--mgy-ink);
        font-weight: 600;
        white-space: nowrap;
        flex-shrink: 0;
      }
      .mgy-ctx-sec-lbl {
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        color: var(--mgy-ink-3);
      }
      .mgy-ctx-tag {
        display: inline-flex;
        align-items: center;
        gap: 3px;
        padding: calc(3px * var(--app-font-scale, 1)) 9px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-2);
        font-size: var(--mgy-fs-xs);
        line-height: 1.35;
        white-space: nowrap;
      }
      .mgy-turn-item {
        padding: 8px;
        border-radius: var(--agy-radius-field, 18px);
        cursor: pointer;
        border: 1px solid transparent;
        display: flex;
        flex-direction: column;
        gap: 4px;
        transition: background-color 100ms ease, border-color 100ms ease;
      }
      .mgy-turn-item:hover {
        background: var(--mgy-surface-hover);
      }
      .mgy-turn-item.active {
        background: var(--mgy-accent-soft);
        border-color: color-mix(in srgb, var(--mgy-accent) 35%, transparent);
      }
      .mgy-ctx-step-btn {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        min-height: calc(32px * var(--app-font-scale, 1));
        padding: 8px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-line);
        background: var(--mgy-surface-card);
        color: var(--mgy-ink);
        cursor: pointer;
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        line-height: 1.3;
        font-variant-numeric: tabular-nums;
        text-align: left;
        transition: background-color 120ms var(--mgy-ease), border-color 120ms var(--mgy-ease);
      }
      .mgy-ctx-step-btn:hover {
        background: var(--mgy-surface-hover);
        border-color: var(--mgy-line-strong);
      }
      .mgy-ctx-compact-btn {
        display: flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        min-height: calc(36px * var(--app-font-scale, 1));
        padding: calc(7px * var(--app-font-scale, 1)) 12px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-line-strong);
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        line-height: 1.25;
        font-weight: 500;
        cursor: pointer;
        flex-shrink: 0;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease), transform 120ms var(--mgy-spring);
      }
      .mgy-ctx-compact-btn:hover:not(:disabled) {
        border-color: var(--mgy-accent);
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
      }
      .mgy-ctx-compact-btn:active:not(:disabled) {
        transform: scale(0.985);
      }
      .mgy-ctx-cache-card {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding: 8px;
        border-radius: var(--agy-radius-card, 19px);
        background: var(--mgy-surface-card);
        border: 1px solid var(--mgy-line);
        font-size: var(--mgy-fs-sm);
        font-variant-numeric: tabular-nums;
        flex-shrink: 0;
      }
      .mgy-ctx-cache-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        min-height: calc(30px * var(--app-font-scale, 1));
        padding: 4px 10px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid color-mix(in srgb, var(--mgy-accent) 42%, var(--mgy-line));
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        font-weight: 600;
        cursor: pointer;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease), transform 120ms var(--mgy-spring);
      }
      .mgy-ctx-cache-btn:hover:not(:disabled) {
        border-color: var(--mgy-accent);
        background: color-mix(in srgb, var(--mgy-accent) 18%, transparent);
      }
      .mgy-ctx-cache-btn:active:not(:disabled) {
        transform: scale(0.98);
      }
      .mgy-ctx-cache-btn:disabled {
        opacity: 0.55;
        cursor: not-allowed;
      }
      .mgy-v240-toolbar {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        flex-wrap: wrap;
      }
      .mgy-v240-seg-group {
        display: inline-flex;
        align-items: center;
        gap: 2px;
        padding: 2px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--border, var(--mgy-border));
        background: var(--mgy-surface-hover);
      }
      .mgy-v240-seg-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        padding: calc(4px * var(--app-font-scale, 1)) 10px;
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 2px));
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-v240-seg-btn:hover:not(.active) {
        color: var(--mgy-ink);
      }
      .mgy-v240-seg-btn.active {
        background: var(--background, var(--mgy-surface));
        color: var(--mgy-ink);
        font-weight: 600;
        box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);
      }
      .mgy-v240-input,
      .mgy-v240-textarea {
        width: 100%;
        box-sizing: border-box;
        padding: calc(6px * var(--app-font-scale, 1)) 10px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--background, var(--mgy-surface));
        color: var(--mgy-ink);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        line-height: 1.45;
        outline: none;
        transition: border-color 140ms var(--mgy-ease);
      }
      .mgy-v240-input:focus,
      .mgy-v240-textarea:focus {
        border-color: var(--mgy-accent);
      }
      .mgy-v240-textarea {
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
        font-size: var(--mgy-fs-xs);
        line-height: 1.55;
        min-height: 220px;
        resize: vertical;
        scrollbar-width: none !important;
      }
      .mgy-v240-textarea::-webkit-scrollbar {
        display: none !important;
      }
      .mgy-v240-split {
        display: grid;
        grid-template-columns: minmax(210px, 38%) minmax(0, 1fr);
        border: 1px solid var(--border, var(--mgy-border));
        border-radius: var(--agy-radius-card, 19px);
        overflow: hidden;
        min-height: 360px;
        background: transparent;
      }
      @media (max-width: 720px) {
        .mgy-v240-split {
          grid-template-columns: 1fr;
        }
        .mgy-v240-mem-list {
          border-right: none !important;
          border-bottom: 1px solid var(--border, var(--mgy-line));
          max-height: 210px;
        }
      }
      .mgy-v240-mem-list {
        border-right: 1px solid var(--border, var(--mgy-line));
        max-height: 440px;
        overflow-y: auto;
        scrollbar-width: none !important;
        -ms-overflow-style: none !important;
      }
      .mgy-v240-mem-list::-webkit-scrollbar {
        display: none !important;
      }
      .mgy-v240-mem-row {
        width: 100%;
        box-sizing: border-box;
        display: flex;
        flex-direction: column;
        align-items: flex-start;
        gap: 4px;
        padding: 10px 12px;
        border: none;
        border-bottom: 1px solid var(--border, var(--mgy-line));
        background: transparent;
        color: var(--mgy-ink);
        text-align: left;
        cursor: pointer;
        font-family: inherit;
        transition: background-color 120ms var(--mgy-ease);
      }
      .mgy-v240-mem-row:last-child {
        border-bottom: none;
      }
      .mgy-v240-mem-row:hover:not(.active) {
        background: var(--mgy-surface-hover);
      }
      .mgy-v240-mem-row.active {
        background: var(--mgy-accent-soft);
      }
      .mgy-v240-mem-pane {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding: 12px;
        min-width: 0;
      }
      .mgy-v240-mono {
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        word-break: break-all;
      }
      .mgy-v240-badge {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 2px 8px;
        border-radius: var(--agy-radius-field, 18px);
        font-size: var(--mgy-fs-2xs, 11px);
        font-weight: 500;
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-2);
        border: 1px solid var(--border, var(--mgy-line));
        white-space: nowrap;
      }
      .mgy-v240-badge.micro {
        border-radius: var(--agy-radius-micro, 8px);
        padding: 1px 6px;
      }
      .mgy-v240-badge.ok {
        background: var(--mgy-green-soft);
        color: var(--mgy-green-text);
        border-color: color-mix(in srgb, var(--mgy-green) 28%, transparent);
      }
      .mgy-v240-badge.warn {
        background: color-mix(in srgb, var(--mgy-orange) 12%, transparent);
        color: var(--mgy-orange-text);
        border-color: color-mix(in srgb, var(--mgy-orange) 28%, transparent);
      }
      .mgy-v240-badge.err {
        background: var(--mgy-red-soft);
        color: var(--mgy-red-text);
        border-color: color-mix(in srgb, var(--mgy-red) 28%, transparent);
      }
      .mgy-v240-badge.accent {
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
        border-color: color-mix(in srgb, var(--mgy-accent) 30%, transparent);
      }
      .mgy-v240-row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 10px;
        padding: 10px 12px;
        border-bottom: 1px solid var(--border, var(--mgy-line));
        min-height: calc(44px * var(--app-font-scale, 1));
        box-sizing: border-box;
      }
      .mgy-v240-row:last-child {
        border-bottom: none;
      }
      .mgy-v240-avail-list {
        display: flex;
        flex-direction: column;
        gap: 6px;
        padding-top: 8px;
        border-top: 1px solid var(--border, var(--mgy-line));
      }
      .mgy-v240-avail-item {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        font-size: var(--mgy-fs-xs);
      }
      .mgy-v240-empty {
        padding: 28px 16px;
        text-align: center;
        color: var(--mgy-ink-3);
        font-size: var(--mgy-fs-sm);
        line-height: 1.5;
      }
      .mgy-ghost-sm {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        min-height: calc(28px * var(--app-font-scale, 1));
        padding: 4px 8px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-border);
        background: transparent;
        color: var(--mgy-ink-2);
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        cursor: pointer;
        transition: background-color 110ms ease, color 110ms ease, border-color 110ms ease;
      }
      .mgy-ghost-sm:hover:not(:disabled) {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }

      /* Next-prompt suggestion strip styles are provided by shared /js/next-prompt-bar.js (window.AgyNextPromptBar) */

      /* Unified Multigravity Settings Center — Restrained Architectural Studio Modal */
      #mgy-pt-backdrop {
        position: fixed;
        inset: 0;
        z-index: 99992;
        background: rgba(7, 13, 26, 0.56);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 20px;
        opacity: 0;
        transition: opacity 220ms var(--mgy-ease);
      }
      #mgy-pt-backdrop.is-open {
        opacity: 1;
      }
      #mgy-pt-backdrop.is-closing {
        opacity: 0;
        transition: opacity 150ms ease-in;
        pointer-events: none;
      }
      @keyframes mgySkelPulse {
        0%, 100% { opacity: 0.35; }
        50% { opacity: 0.72; }
      }
      @keyframes mgyTabIn {
        from { opacity: 0; transform: translateY(7px); }
        to { opacity: 1; transform: translateY(0); }
      }
      #mgy-pt-modal {
        width: min(calc(980px * var(--app-font-scale, 1)), 94vw);
        height: min(calc(720px * var(--app-font-scale, 1)), 88vh);
        background: var(--background, var(--mgy-surface));
        color: var(--foreground, var(--mgy-ink));
        border: 1px solid var(--border, var(--mgy-border));
        border-radius: var(--agy-radius-panel, 21px);
        display: flex;
        flex-direction: column;
        overflow: hidden;
        contain: layout style paint;
        box-shadow: var(--mgy-modal-shadow);
        font-family: inherit;
        font-size: var(--mgy-fs-md);
        -webkit-font-smoothing: antialiased;
        transform: translateY(10px) scale(0.976);
        opacity: 0;
        transition: transform 280ms var(--mgy-ease), opacity 220ms var(--mgy-ease);
      }
      .mgy-sc-topbar {
        display: grid;
        grid-template-columns: 1fr auto 1fr;
        align-items: center;
        gap: 10px;
        min-height: calc(56px * var(--app-font-scale, 1));
        padding: 0 14px;
        box-sizing: border-box;
        background: var(--background, var(--mgy-surface));
        border-bottom: 1px solid var(--border, var(--mgy-line));
        flex-shrink: 0;
        user-select: none;
      }
      .mgy-sc-topbar-left {
        grid-column: 1;
        display: inline-flex;
        align-items: center;
        gap: 8px;
        min-width: 0;
      }
      .mgy-sc-topbar-center {
        grid-column: 2;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 0;
      }
      .mgy-sc-topbar-right {
        grid-column: 3;
        justify-self: end;
        display: inline-flex;
        align-items: center;
        justify-content: flex-end;
        gap: 8px;
        min-width: 0;
      }
      .mgy-sc-status-pill {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        padding: 3px 9px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--secondary, var(--mgy-surface-hover));
        border: 1px solid var(--border, var(--mgy-line));
        color: var(--muted-foreground, var(--mgy-ink-3));
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
      }
      .mgy-sc-status-dot {
        width: 6px;
        height: 6px;
        border-radius: 999px;
        background: var(--mgy-green, #0f766e);
        flex-shrink: 0;
      }
      .mgy-sc-stage {
        flex: 1 1 auto;
        min-height: 0;
        position: relative;
        display: flex;
        overflow: hidden;
        background: var(--background, var(--mgy-surface));
      }
      .mgy-sc-pane {
        display: none;
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        width: 100%;
        height: 100%;
        overflow: hidden;
      }
      .mgy-sc-pane.is-active {
        display: flex;
      }
      .mgy-sc-pane--ag {
        flex-direction: row;
      }
      .mgy-sc-pane--embed {
        flex-direction: column;
        position: relative;
      }
      .mgy-sc-embed-frame {
        flex: 1 1 auto;
        width: 100%;
        height: 100%;
        border: 0;
        display: block;
        background: var(--background, var(--mgy-surface));
      }
      .mgy-sc-empty-pane {
        flex: 1 1 auto;
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 24px;
        background: var(--background, var(--mgy-surface));
      }
      .mgy-sc-empty-card {
        width: min(440px, 100%);
        padding: 20px;
        display: flex;
        flex-direction: column;
        gap: 12px;
      }
      .mgy-sc-subseg-bar {
        padding: 8px;
        border-bottom: 1px solid var(--border, var(--mgy-line));
        flex-shrink: 0;
        box-sizing: border-box;
      }
      .mgy-sc-subseg {
        width: 100%;
        display: grid;
        grid-template-columns: repeat(3, minmax(0, 1fr));
        box-sizing: border-box;
        flex-shrink: 0;
      }
      .mgy-sc-subseg .mgy-sc-seg-btn {
        width: 100%;
        min-width: 0;
        text-align: center;
        padding: calc(5px * var(--app-font-scale, 1)) 4px;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-sc-acct-footer {
        display: flex;
        align-items: center;
        gap: 10px;
        width: 100%;
        height: calc(68px * var(--app-font-scale, 1));
        min-height: calc(68px * var(--app-font-scale, 1));
        box-sizing: border-box;
        padding: 0 16px;
        margin-top: auto;
        border: none;
        border-top: 1px solid var(--border, var(--mgy-line));
        border-radius: 0;
        background: transparent;
        color: inherit;
        font-family: inherit;
        cursor: pointer;
        text-align: left;
        flex-shrink: 0;
        transition: background-color 140ms var(--mgy-ease);
      }
      .mgy-sc-acct-footer:hover {
        background: var(--sidebar-muted, var(--mgy-surface-hover));
        border-radius: 0;
      }
      .mgy-sc-acct-avatar {
        width: calc(28px * var(--app-font-scale, 1));
        height: calc(28px * var(--app-font-scale, 1));
        border-radius: 999px;
        background: var(--secondary, var(--mgy-surface-hover));
        border: 1px solid var(--border, var(--mgy-line));
        color: var(--foreground, var(--mgy-ink));
        font-size: calc(11px * var(--app-font-scale, 1));
        font-weight: 600;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        overflow: hidden;
        flex-shrink: 0;
      }
      .mgy-sc-acct-avatar.has-img {
        border: none;
        background: transparent;
      }
      .mgy-sc-acct-avatar-img {
        width: 100%;
        height: 100%;
        object-fit: cover;
        display: block;
      }
      .mgy-sc-acct-info {
        min-width: 0;
        flex: 1 1 auto;
        display: flex;
        flex-direction: column;
        gap: 1px;
      }
      .mgy-sc-acct-name {
        font-size: calc(13.5px * var(--app-font-scale, 1));
        font-weight: 500;
        color: var(--foreground, var(--mgy-ink));
        line-height: 1.3;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-sc-acct-email {
        font-size: calc(12px * var(--app-font-scale, 1));
        font-weight: 400;
        color: var(--muted-foreground, var(--mgy-ink-3));
        line-height: 1.3;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      #mgy-native-subseg-float {
        position: fixed;
        z-index: 99996;
        top: var(--mgy-native-top, 80px);
        left: var(--mgy-native-left, 40px);
        width: calc(var(--mgy-native-sidebar-w, 224px) - 1px);
        padding: 8px;
        background: var(--mgy-native-sidebar-solid, var(--sidebar, var(--mgy-surface-sub)));
        border-bottom: 1px solid var(--border, var(--mgy-line));
        box-sizing: border-box;
        display: none;
        pointer-events: auto;
      }
      html[data-mgy-native-hosted="1"] #mgy-native-subseg-float.is-visible {
        display: block;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-ag-native-scope="native"] > [data-mgy-ag-sec="projects"],
      html[data-mgy-native-hosted="1"] [data-mgy-ag-native-scope="native"] > [data-mgy-ag-proj-empty="1"] {
        display: none !important;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-ag-native-scope="projects"] > [data-mgy-ag-sec="native"] {
        display: none !important;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-ag-native-scope="projects"] > [data-mgy-ag-sec="projects"][data-mgy-ag-sec-role="heading"],
      html[data-mgy-native-hosted="1"] [data-mgy-ag-native-scope="projects"] [data-mgy-ag-proj-toggle="1"] {
        display: none !important;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-ag-native-scope="projects"] > [data-mgy-ag-sec="projects"][data-mgy-ag-sec-role="list"] {
        padding-top: 4px !important;
      }
      .mgy-ag-proj-empty {
        padding: 16px 12px;
        font-size: var(--mgy-fs-sm);
        color: var(--muted-foreground, var(--mgy-ink-3));
        text-align: center;
        user-select: none;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-native-host-wrap="1"] {
        z-index: 99994 !important;
        background: transparent !important;
        backdrop-filter: none !important;
        -webkit-backdrop-filter: none !important;
        pointer-events: none !important;
      }
      html[data-mgy-native-hosted="1"] .settings-modal-container,
      html[data-mgy-native-hosted="1"] [data-mgy-native-mobile-sheet="1"] {
        position: fixed !important;
        z-index: 99995 !important;
        top: var(--mgy-native-top, 80px) !important;
        left: var(--mgy-native-left, 40px) !important;
        width: var(--mgy-native-width, 980px) !important;
        height: var(--mgy-native-height, 660px) !important;
        max-width: none !important;
        max-height: none !important;
        min-width: 0 !important;
        min-height: 0 !important;
        margin: 0 !important;
        transform: none !important;
        border: none !important;
        box-shadow: none !important;
        border-radius: 0 0 var(--agy-radius-panel, 21px) var(--agy-radius-panel, 21px) !important;
        pointer-events: auto !important;
        overflow: hidden !important;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-native-mobile-sheet="1"] {
        border-radius: 0 !important;
        padding-top: 52px !important;
        background: var(--background, var(--mgy-surface)) !important;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-native-mobile-sheet="1"] > div:has([data-testid="bottom-sheet-grabber"]) {
        display: none !important;
      }
      .mgy-sc-sheet-grip {
        display: none;
        width: 100%;
        padding: 8px 0 4px;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        cursor: pointer;
        user-select: none;
        touch-action: none;
        background: var(--background, var(--mgy-surface));
      }
      .mgy-sc-sheet-grip-bar {
        width: 36px;
        height: 4px;
        border-radius: 9999px;
        background: rgba(148, 179, 218, 0.36);
      }
      :root:not(.dark):not(.theme-dark):not([data-theme="dark"]):not(:has(> body.dark)):not(:has(> body.theme-dark)):not(:has(> body.dark-theme)) .mgy-sc-sheet-grip-bar {
        background: rgba(24, 24, 27, 0.22);
      }
      /* Align AntiGravity mobile topbar Search & Settings icons 1:1 with ChatGPT crisp 1.65px outline SVGs */
      [data-testid="mobile-search-conversations"][data-mgy-icon-synced="1"] > :not([data-mgy-icon]),
      [data-testid="mobile-open-settings"][data-mgy-icon-synced="1"] > :not([data-mgy-icon]) {
        display: none !important;
      }
      [data-testid="mobile-search-conversations"] > svg[data-mgy-icon],
      [data-testid="mobile-open-settings"] > svg[data-mgy-icon] {
        pointer-events: none;
        flex-shrink: 0;
      }
      [data-mgy-fastpick-grip="1"],
      [data-mgy-fastpick-close="1"] {
        display: none !important;
      }
      html[data-mgy-native-hosted="1"] .settings-modal-container .bg-sidebar,
      html[data-mgy-native-hosted="1"] .settings-modal-container [data-testid="settings-sidebar"] {
        width: var(--mgy-native-sidebar-w, 224px) !important;
        min-width: var(--mgy-native-sidebar-w, 224px) !important;
        max-width: var(--mgy-native-sidebar-w, 224px) !important;
      }
      html[data-mgy-native-hosted="1"] .settings-modal-container .bg-sidebar .sticky.top-0:has(input),
      html[data-mgy-native-hosted="1"] .settings-modal-container [data-testid="settings-sidebar"] .sticky.top-0:has(input) {
        display: none !important;
      }
      html[data-mgy-native-hosted="1"] .settings-modal-container .bg-sidebar > .overflow-y-auto,
      html[data-mgy-native-hosted="1"] .settings-modal-container [data-testid="settings-sidebar"] > .overflow-y-auto {
        padding-top: calc(56px * var(--app-font-scale, 1)) !important;
      }
      html[data-mgy-native-hosted="1"] [data-mgy-native-close-hidden="1"] {
        display: none !important;
      }
      html[data-mgy-settings-embed="antigravity"] #mgy-pt-backdrop {
        inset: 0 !important;
        padding: 0 !important;
        background: var(--background, var(--mgy-surface)) !important;
        backdrop-filter: none !important;
        -webkit-backdrop-filter: none !important;
      }
      html[data-mgy-settings-embed="antigravity"] #mgy-pt-modal {
        width: 100% !important;
        height: 100% !important;
        max-width: none !important;
        max-height: none !important;
        border: none !important;
        border-radius: 0 !important;
        box-shadow: none !important;
      }
      html[data-mgy-settings-embed="antigravity"] .mgy-sc-sheet-grip,
      html[data-mgy-settings-embed="antigravity"] .mgy-sc-topbar,
      html[data-mgy-settings-embed="antigravity"] #mgy-ag-engine-switcher,
      html[data-mgy-settings-embed="antigravity"] #mgy-main-fullscreen-btn {
        display: none !important;
      }
      html[data-mgy-settings-embed="antigravity"][data-mgy-native-hosted="1"] .settings-modal-container {
        border-radius: 0 !important;
      }
      #mgy-pt-backdrop.is-open #mgy-pt-modal {
        transform: translateY(0) scale(1);
        opacity: 1;
      }
      #mgy-pt-backdrop.is-closing #mgy-pt-modal {
        transform: translateY(6px) scale(0.982);
        opacity: 0;
        transition: transform 150ms ease-in, opacity 140ms ease-in;
      }
      .mgy-sc-sidebar {
        width: clamp(216px, calc(224px * var(--app-font-scale, 1)), 304px);
        flex: 0 0 clamp(216px, calc(224px * var(--app-font-scale, 1)), 304px);
        min-height: 0;
        overflow: hidden;
        background: var(--sidebar, var(--mgy-surface-sub));
        border-right: 1px solid var(--border, var(--mgy-line));
        display: flex;
        flex-direction: column;
        padding: 0;
        gap: 0;
        user-select: none;
      }
      .mgy-sc-brand {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-shrink: 0;
        min-height: calc(48px * var(--app-font-scale, 1));
        box-sizing: border-box;
        padding: 0 8px 8px 8px;
        margin-bottom: 0;
        border-bottom: 1px solid var(--border, var(--mgy-line));
      }
      .mgy-sc-brand-badge {
        width: calc(32px * var(--app-font-scale, 1));
        height: calc(32px * var(--app-font-scale, 1));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--background, var(--mgy-surface));
        border: 1px solid var(--border, var(--mgy-line));
        color: var(--foreground, var(--mgy-ink));
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        box-shadow: none;
      }
      .mgy-sc-brand-logo {
        width: calc(20px * var(--app-font-scale, 1));
        height: calc(20px * var(--app-font-scale, 1));
        display: block;
        object-fit: contain;
      }
      .mgy-sc-brand-title {
        font-size: var(--mgy-fs-base);
        font-weight: 600;
        letter-spacing: -0.02em;
        line-height: 1.2;
        color: var(--mgy-ink);
      }
      .mgy-sc-brand-sub {
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        margin-top: 2px;
      }
      .mgy-sc-nav-wrap {
        position: relative;
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        scrollbar-width: none;
        display: flex;
        flex-direction: column;
        gap: 4px;
        padding: 8px 8px 12px;
      }
      .mgy-sc-nav-wrap::-webkit-scrollbar {
        display: none;
      }
      .mgy-sc-nav-indicator {
        position: absolute;
        left: 8px;
        right: 8px;
        top: 0;
        height: calc(40px * var(--app-font-scale, 1));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--sidebar-secondary, var(--mgy-surface-active));
        box-shadow: none;
        transform: translateY(var(--y, 0px));
        opacity: 0;
        pointer-events: none;
        transition: transform 320ms var(--mgy-spring), height 220ms var(--mgy-ease), opacity 180ms var(--mgy-ease);
      }
      .mgy-sc-nav-indicator.is-ready {
        opacity: 1;
      }
      .mgy-sc-nav-group-lbl {
        font-size: calc(11px * var(--app-font-scale, 1));
        font-weight: 500;
        letter-spacing: 0.03em;
        text-transform: uppercase;
        color: var(--muted-foreground, var(--mgy-ink-3));
        padding: 16px 12px 6px;
        margin-top: 0;
      }
      .mgy-sc-nav-wrap > .mgy-sc-nav-group-lbl:first-of-type {
        padding-top: 10px;
        margin-top: 0;
      }
      .mgy-sc-nav-btn {
        position: relative;
        z-index: 1;
        width: 100%;
        display: flex;
        align-items: center;
        gap: 9px;
        min-height: calc(40px * var(--app-font-scale, 1));
        height: auto;
        padding: 9px 12px;
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--secondary-foreground, var(--mgy-ink-2));
        font-family: inherit;
        font-size: calc(13.5px * var(--app-font-scale, 1));
        line-height: 1.35;
        font-weight: 400;
        cursor: pointer;
        text-align: left;
        transition: color 180ms var(--mgy-ease), background-color 140ms var(--mgy-ease);
      }
      .mgy-sc-nav-btn:hover:not(.active) {
        background: var(--sidebar-muted, var(--mgy-surface-hover));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-sc-nav-btn.active {
        color: var(--foreground, var(--mgy-ink));
        font-weight: 500;
      }
      .mgy-sc-nav-btn svg {
        width: calc(14px * var(--app-font-scale, 1));
        height: calc(14px * var(--app-font-scale, 1));
        flex: 0 0 auto;
        opacity: 0.78;
        transition: opacity 180ms var(--mgy-ease), transform 260ms var(--mgy-spring);
      }
      .mgy-sc-nav-btn.active svg {
        opacity: 1;
      }
      .mgy-sc-main {
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        overflow: hidden;
        display: flex;
        flex-direction: column;
        background: var(--background, var(--mgy-surface));
      }
      .mgy-sc-header {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        min-height: calc(56px * var(--app-font-scale, 1));
        box-sizing: border-box;
        padding: 8px;
        background: var(--background, var(--mgy-surface));
        border-bottom: 1px solid var(--border, var(--mgy-line));
        flex-shrink: 0;
      }
      .mgy-sc-header-title {
        font-size: var(--mgy-fs-lg);
        font-weight: 600;
        letter-spacing: -0.02em;
        line-height: 1.3;
        color: var(--mgy-ink);
        transition: opacity 160ms var(--mgy-ease), transform 220ms var(--mgy-ease);
      }
      .mgy-sc-header-sub {
        font-size: var(--mgy-fs-sm);
        color: var(--mgy-ink-3);
        margin-top: 2px;
        line-height: 1.4;
      }
      .mgy-sc-sync-pill {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 4px 8px;
        border-radius: var(--agy-radius-field, 18px);
        font-size: var(--mgy-fs-xs);
        font-weight: 600;
        background: var(--mgy-green-soft);
        color: var(--mgy-green);
        opacity: 0;
        transform: translateY(-3px) scale(0.96);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-spring);
        pointer-events: none;
      }
      .mgy-sc-sync-pill.show {
        opacity: 1;
        transform: translateY(0) scale(1);
      }
      .mgy-sc-sync-pill.err {
        background: var(--mgy-red-soft);
        color: var(--mgy-red);
      }
      .mgy-sc-body {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        -webkit-overflow-scrolling: touch;
        padding: 8px;
        display: flex;
        flex-direction: column;
        gap: 16px;
      }
      .mgy-sc-body.is-entering > * {
        animation: mgyTabIn 240ms var(--mgy-ease) both;
      }
      .mgy-sc-body > * {
        flex-shrink: 0;
      }
      #mgy-sc-ai-mount,
      #mgy-sc-ange-mount {
        display: flex;
        flex-direction: column;
        gap: 16px;
        flex-shrink: 0;
      }
      #mgy-sc-ai-mount > *,
      #mgy-sc-ange-mount > * {
        flex-shrink: 0;
      }
      .mgy-sc-sec-title {
        font-size: var(--mgy-fs-sm);
        font-weight: 600;
        letter-spacing: 0.01em;
        color: var(--mgy-ink-3);
        padding: 0 8px;
        margin-bottom: 0;
        display: flex;
        align-items: center;
        gap: 8px;
        flex-shrink: 0;
      }
      .mgy-sc-sec-title + .mgy-sc-card,
      .mgy-sc-sec-title + .mgy-sc-sec-hint {
        margin-top: -8px;
      }
      .mgy-sc-sec-hint {
        font-size: var(--mgy-fs-sm);
        color: var(--mgy-ink-3);
        padding: 0 8px;
        margin-top: 0;
        margin-bottom: 0;
        line-height: 1.5;
      }
      .mgy-sc-card {
        border: 1px solid var(--border, var(--mgy-border));
        border-radius: var(--agy-radius-card, 19px);
        background: transparent;
        box-shadow: none;
        overflow: hidden;
        flex-shrink: 0;
        transition: border-color 180ms var(--mgy-ease);
      }
      .mgy-sc-card-pad {
        padding: 8px;
        display: flex;
        flex-direction: column;
        gap: 8px;
      }
      .mgy-acct-qrow {
        display: grid;
        grid-template-columns: 4.4em minmax(80px, 1fr) 3.2em 12.5em 5.2em;
        align-items: center;
        column-gap: 10px;
        width: 100%;
        font-size: var(--mgy-fs-sm);
        font-variant-numeric: tabular-nums;
      }
      .mgy-acct-qrow.no-tok {
        grid-template-columns: 4.4em minmax(80px, 1fr) 3.2em 5.2em;
      }
      .mgy-acct-qlbl {
        min-width: 0;
        color: var(--mgy-ink-3);
        font-size: var(--mgy-fs-sm);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-acct-qtrack {
        width: 100%;
        min-width: 0;
        height: 4px;
        border-radius: 999px;
        background: color-mix(in srgb, var(--mgy-ink) 9%, transparent);
        overflow: hidden;
      }
      .mgy-acct-qfill {
        height: 100%;
        border-radius: 999px;
        transition: width 420ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      .mgy-acct-qpct {
        min-width: 0;
        text-align: right;
        font-weight: 580;
        font-size: var(--mgy-fs-sm);
        white-space: nowrap;
      }
      .mgy-acct-qtok {
        min-width: 0;
        text-align: right;
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-acct-qcd {
        min-width: 0;
        text-align: right;
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        opacity: 0.85;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      @media (max-width: 560px) {
        .mgy-acct-qrow,
        .mgy-acct-qrow.no-tok {
          grid-template-columns: 4.2em minmax(64px, 1fr) 3.1em 4.8em;
          column-gap: 8px;
        }
        .mgy-acct-qtok {
          display: none;
        }
      }
      .mgy-sc-card-accent {
        position: relative;
        padding: 8px;
        font-size: var(--mgy-fs-md);
        font-weight: 500;
        border-color: var(--border, var(--mgy-border));
        background: var(--accent, var(--mgy-accent-soft));
      }
      .mgy-sc-row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 8px;
        border-bottom: 1px solid var(--border, var(--mgy-line));
        transition: background-color 140ms var(--mgy-ease), opacity 200ms var(--mgy-ease);
      }
      .mgy-sc-row:last-child {
        border-bottom: none;
      }
      .mgy-sc-row-main {
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sc-row-title {
        font-size: var(--mgy-fs-base);
        line-height: 1.38;
        font-weight: 500;
        color: var(--mgy-ink);
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
        letter-spacing: -0.01em;
      }
      .mgy-sc-row-desc {
        font-size: var(--mgy-fs-sm);
        color: var(--mgy-ink-3);
        margin-top: 4px;
        line-height: 1.48;
      }
      .mgy-sc-btn {
        min-height: calc(30px * var(--app-font-scale, 1));
        height: auto;
        padding: calc(4px * var(--app-font-scale, 1)) 10px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid transparent;
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--secondary-foreground, var(--mgy-ink-2));
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        line-height: 1.25;
        font-weight: 500;
        cursor: pointer;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 8px;
        flex-shrink: 0;
        transition: background-color 150ms var(--mgy-ease), border-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-btn.sm {
        min-height: calc(28px * var(--app-font-scale, 1));
        padding: calc(4px * var(--app-font-scale, 1)) 10px;
      }
      .mgy-sc-btn:hover:not(:disabled) {
        background: var(--sidebar-secondary, var(--secondary, var(--mgy-surface-active)));
        border-color: var(--border, var(--mgy-line));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-sc-btn:active:not(:disabled) {
        transform: scale(0.97);
      }
      .mgy-sc-btn:disabled {
        opacity: 0.44;
        cursor: not-allowed;
      }
      .mgy-sc-btn.primary {
        border-color: transparent;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-weight: 600;
      }
      .mgy-sc-btn.primary:hover:not(:disabled) {
        opacity: 0.88;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        border-color: transparent;
      }
      .mgy-sc-btn.active {
        border-color: color-mix(in srgb, var(--primary, var(--mgy-accent)) 55%, var(--border, var(--mgy-line)));
        background: var(--accent, var(--mgy-accent-soft));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-sc-btn.danger {
        border-color: transparent;
        background: #dc2626;
        color: #ffffff;
        font-weight: 600;
      }
      .mgy-sc-select {
        min-height: calc(32px * var(--app-font-scale, 1));
        height: auto;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid transparent;
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--secondary-foreground, var(--mgy-ink-2));
        padding: calc(5px * var(--app-font-scale, 1)) 8px;
        font-family: inherit;
        font-size: var(--mgy-fs-md);
        font-weight: 400;
        cursor: pointer;
        flex-shrink: 0;
        transition: border-color 150ms var(--mgy-ease), background-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease);
      }
      .mgy-sc-select option {
        background: var(--popover, var(--mgy-popover));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-sc-select:focus {
        border-color: var(--primary, var(--mgy-accent));
        outline: none;
      }
      select.mgy-sc-select-native-hidden {
        position: absolute !important;
        width: 1px !important;
        height: 1px !important;
        padding: 0 !important;
        margin: -1px !important;
        overflow: hidden !important;
        clip: rect(0, 0, 0, 0) !important;
        white-space: nowrap !important;
        border: 0 !important;
        pointer-events: none !important;
      }
      .mgy-sc-select-trigger {
        appearance: none;
        -webkit-appearance: none;
        min-height: calc(32px * var(--app-font-scale, 1));
        min-width: 120px;
        width: 100%;
        padding: calc(5px * var(--app-font-scale, 1)) 8px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid transparent;
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--secondary-foreground, var(--mgy-ink-2));
        font-family: inherit;
        font-size: var(--mgy-fs-md);
        line-height: 1.25;
        font-weight: 400;
        cursor: pointer;
        box-sizing: border-box;
        display: inline-flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        flex-shrink: 0;
        transition: border-color 150ms var(--mgy-ease), background-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), box-shadow 150ms var(--mgy-ease);
      }
      .mgy-sc-row > .mgy-sc-select-trigger,
      .mgy-sc-row > div > .mgy-sc-select-trigger,
      .mgy-ai-row > .mgy-sc-select-trigger {
        width: auto;
        min-width: calc(140px * var(--app-font-scale, 1));
      }
      .mgy-sc-select-trigger:hover:not(:disabled),
      .mgy-sc-select-trigger.is-open {
        background: var(--sidebar-secondary, var(--secondary, var(--mgy-surface-active)));
        color: var(--foreground, var(--mgy-ink));
        border-color: var(--border, var(--mgy-line));
      }
      .mgy-sc-select-trigger:disabled {
        opacity: 0.44;
        cursor: not-allowed;
      }
      .mgy-sc-select-label {
        flex: 1 1 auto;
        min-width: 0;
        text-align: left;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-sc-select-chevron {
        flex: 0 0 auto;
        color: var(--mgy-ink-3);
        transition: transform 160ms var(--mgy-ease);
      }
      .mgy-sc-select-trigger.is-open .mgy-sc-select-chevron {
        transform: rotate(180deg);
      }
      #mgy-sc-select-popover:not(.mgy-sc-select-panel) {
        position: fixed;
        z-index: 100010;
        box-sizing: border-box;
        font-family: inherit;
        background: var(--card, var(--mgy-surface));
        color: var(--foreground, var(--mgy-ink));
        border: 1px solid var(--border, var(--mgy-line-strong));
        border-radius: var(--agy-radius-card, 19px);
        box-shadow: 0 12px 32px -8px rgba(0, 0, 0, 0.18), 0 4px 12px -4px rgba(0, 0, 0, 0.08);
        padding: 8px;
        min-width: 160px;
        max-width: min(320px, calc(100vw - 16px));
        max-height: min(300px, calc(100dvh - 16px));
        overflow-y: auto;
        display: flex;
        flex-direction: column;
        gap: 4px;
        animation: mgyPopIn 140ms var(--mgy-ease);
      }
      :root:has(> body.dark) #mgy-sc-select-popover,
      :root:has(> body.dark-theme) #mgy-sc-select-popover,
      :root:has(> body.theme-dark) #mgy-sc-select-popover,
      body.dark #mgy-sc-select-popover,
      body.dark-theme #mgy-sc-select-popover,
      body.theme-dark #mgy-sc-select-popover,
      html.dark #mgy-sc-select-popover,
      html.dark-theme #mgy-sc-select-popover,
      html.theme-dark #mgy-sc-select-popover,
      html[style*="color-scheme: dark"] #mgy-sc-select-popover,
      html[style*="color-scheme:dark"] #mgy-sc-select-popover,
      [data-theme="dark"] #mgy-sc-select-popover {
        background: var(--popover, #2b3b52);
        color: var(--popover-foreground, #edf2f7);
        border-color: rgba(148, 179, 218, 0.38);
        box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
      }
      #mgy-sc-select-popover:not(.mgy-sc-select-panel) .mgy-sc-select-option {
        appearance: none;
        -webkit-appearance: none;
        border: none;
        margin: 0;
        width: 100%;
        min-height: calc(32px * var(--app-font-scale, 1));
        padding: calc(6px * var(--app-font-scale, 1)) 8px;
        border-radius: var(--agy-radius-field, 18px);
        background: transparent;
        color: inherit;
        font-family: inherit;
        font-size: var(--mgy-fs-md);
        line-height: 1.3;
        font-weight: 400;
        text-align: left;
        cursor: pointer;
        box-sizing: border-box;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        transition: background-color 120ms ease;
      }
      #mgy-sc-select-popover:not(.mgy-sc-select-panel) .mgy-sc-select-option:hover,
      #mgy-sc-select-popover:not(.mgy-sc-select-panel) .mgy-sc-select-option:focus-visible {
        background: var(--sidebar-muted, var(--mgy-surface-hover));
        outline: none;
      }
      #mgy-sc-select-popover:not(.mgy-sc-select-panel) .mgy-sc-select-option.is-selected {
        background: var(--sidebar-secondary, var(--mgy-surface-active));
        color: var(--foreground, var(--mgy-ink));
        font-weight: 500;
      }
      .mgy-sc-seg {
        display: inline-flex;
        padding: 3px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-seg-bg);
        border: 1px solid var(--mgy-seg-border);
        box-shadow: none;
        gap: 2px;
        flex-shrink: 0;
        opacity: 1;
      }
      .mgy-sc-seg-btn {
        border: none;
        background: transparent;
        color: var(--mgy-seg-ink);
        font-family: inherit;
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        padding: calc(4px * var(--app-font-scale, 1)) 10px;
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 3px));
        cursor: pointer;
        opacity: 1;
        transition: background-color 180ms var(--mgy-ease), color 180ms var(--mgy-ease), box-shadow 180ms var(--mgy-ease);
      }
      .mgy-sc-seg-btn:hover:not(.active) {
        color: var(--mgy-seg-active-ink);
      }
      .mgy-sc-seg-btn.active {
        background: var(--mgy-seg-active);
        color: var(--mgy-seg-active-ink);
        font-weight: 600;
        box-shadow: 0 1px 2px rgba(0, 0, 0, 0.14);
      }
      .mgy-sc-close-btn {
        width: calc(30px * var(--app-font-scale, 1));
        height: calc(30px * var(--app-font-scale, 1));
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        cursor: pointer;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        transition: background-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-close-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-close-btn:active {
        transform: scale(0.92);
      }
      .mgy-sc-skel {
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-surface-hover);
        animation: mgySkelPulse 1.3s ease-in-out infinite;
      }

      /* Accessible keyboard focus rings & clean hidden scrollbars across all Multigravity overlays */
      #mgy-pt-modal :is(button, select, input, a):focus-visible,
      .mgy-native-popover :is(button, input):focus-visible,
      #mgy-toast-stack button:focus-visible,
      #mgy-desktop-cockpit-btn:focus-visible {
        outline: 2px solid var(--mgy-accent);
        outline-offset: 2px;
      }
      #mgy-pt-modal .mgy-sc-body,
      #mgy-pt-modal .mgy-sc-sidebar,
      #mgy-pt-modal .mgy-ai-body,
      #mgy-pt-modal .mgy-ai-models-scroll,
      .mgy-sc-body,
      .mgy-sc-sidebar,
      #mgy-outline-popover [data-ol-list],
      #mgy-sc-select-popover:not(.mgy-sc-select-panel),
      #mgy-sidebar-filtered-view,
      .mgy-sc-chart-scroll,
      #mgy-toast-stack {
        scrollbar-width: none !important;
        -ms-overflow-style: none !important;
      }
      #mgy-pt-modal .mgy-sc-body::-webkit-scrollbar,
      #mgy-pt-modal .mgy-sc-sidebar::-webkit-scrollbar,
      #mgy-pt-modal .mgy-ai-body::-webkit-scrollbar,
      #mgy-pt-modal .mgy-ai-models-scroll::-webkit-scrollbar,
      .mgy-sc-body::-webkit-scrollbar,
      .mgy-sc-sidebar::-webkit-scrollbar,
      #mgy-outline-popover [data-ol-list]::-webkit-scrollbar,
      #mgy-sc-select-popover:not(.mgy-sc-select-panel)::-webkit-scrollbar,
      #mgy-sidebar-filtered-view::-webkit-scrollbar,
      .mgy-sc-chart-scroll::-webkit-scrollbar,
      #mgy-toast-stack::-webkit-scrollbar {
        display: none !important;
        width: 0 !important;
        height: 0 !important;
      }

      /* About Tab (Swiss Editorial Studio — aligned with Control Center tokens & global radius) */
      .mgy-ab-wrap {
        display: flex;
        flex-direction: column;
        gap: 16px;
        padding-bottom: 6px;
      }
      .mgy-ab-hero-card {
        border-radius: var(--agy-radius-card, 18px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--card, var(--mgy-surface));
        overflow: hidden;
      }
      .mgy-ab-hero-top {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 14px;
        padding: 18px 20px;
      }
      .mgy-ab-hero-left {
        display: flex;
        align-items: center;
        gap: 14px;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-ab-logo-box {
        width: 48px;
        height: 48px;
        flex-shrink: 0;
        border-radius: var(--agy-radius-field, 14px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--secondary, var(--mgy-surface-hover));
        display: inline-flex;
        align-items: center;
        justify-content: center;
        overflow: hidden;
      }
      .mgy-ab-logo-box img {
        width: 30px;
        height: 30px;
        object-fit: contain;
        display: block;
      }
      .mgy-ab-title-row {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 7px;
      }
      .mgy-ab-title {
        font-size: calc(16px * var(--app-font-scale, 1));
        font-weight: 650;
        letter-spacing: -0.02em;
        color: var(--mgy-ink);
        line-height: 1.25;
      }
      .mgy-ab-pill {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        padding: 2px 9px;
        border-radius: 999px;
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        line-height: 1.45;
        font-variant-numeric: tabular-nums;
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--mgy-ink-2);
        border: 1px solid var(--border, var(--mgy-line));
        white-space: nowrap;
      }
      .mgy-ab-pill.teal {
        background: var(--mgy-green-bg, rgba(15, 118, 110, 0.1));
        color: var(--mgy-green-text, #0f766e);
        border-color: color-mix(in srgb, var(--mgy-green-text, #0f766e) 22%, transparent);
      }
      .mgy-ab-pill.warn {
        background: color-mix(in srgb, #b45309 11%, transparent);
        color: #b45309;
        border-color: color-mix(in srgb, #b45309 24%, transparent);
      }
      .mgy-ab-dot {
        width: 6px;
        height: 6px;
        border-radius: 50%;
        background: currentColor;
        flex-shrink: 0;
      }
      .mgy-ab-sub {
        margin-top: 5px;
        font-size: var(--mgy-fs-sm);
        color: var(--mgy-ink-3);
        line-height: 1.48;
        text-wrap: pretty;
      }
      .mgy-ab-hero-actions {
        display: inline-flex;
        align-items: center;
        gap: 8px;
        flex-shrink: 0;
      }
      .mgy-ab-link-btn {
        text-decoration: none;
      }
      .mgy-ab-update-strip {
        border-top: 1px solid var(--border, var(--mgy-line));
        background: color-mix(in srgb, var(--secondary, var(--mgy-surface-hover)) 48%, transparent);
        padding: 12px 20px;
        display: flex;
        flex-direction: column;
        gap: 10px;
      }
      .mgy-ab-update-row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 12px;
        flex-wrap: wrap;
      }
      .mgy-ab-update-row + .mgy-ab-update-row {
        padding-top: 10px;
        border-top: 1px dashed var(--border, var(--mgy-line));
      }
      .mgy-ab-update-info {
        display: flex;
        align-items: center;
        gap: 8px;
        min-width: 0;
        flex: 1 1 240px;
        flex-wrap: wrap;
        font-size: var(--mgy-fs-sm);
        line-height: 1.45;
      }
      .mgy-ab-update-lead {
        font-weight: 600;
        color: var(--mgy-ink);
        display: inline-flex;
        align-items: center;
        gap: 6px;
        font-variant-numeric: tabular-nums;
      }
      .mgy-ab-update-lead.is-accent {
        color: var(--mgy-green-text, #0f766e);
      }
      .mgy-ab-update-lead.is-err {
        color: #dc2626;
      }
      .mgy-ab-update-meta {
        color: var(--mgy-ink-3);
        font-variant-numeric: tabular-nums;
      }
      .mgy-ab-update-actions {
        display: inline-flex;
        align-items: center;
        gap: 8px;
        flex-shrink: 0;
        flex-wrap: wrap;
      }
      .mgy-ab-ext-text-link {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        color: var(--mgy-ink-2);
        text-decoration: none;
        padding: 4px 6px;
        border-radius: var(--agy-radius-micro, 8px);
        transition: color 140ms var(--mgy-ease), background-color 140ms var(--mgy-ease);
      }
      .mgy-ab-ext-text-link:hover {
        color: var(--mgy-ink);
        background: var(--secondary, var(--mgy-surface-hover));
      }
      .mgy-ab-prog-track {
        width: 100%;
        height: 5px;
        border-radius: 999px;
        background: var(--border, var(--mgy-line));
        overflow: hidden;
      }
      .mgy-ab-prog-fill {
        height: 100%;
        border-radius: 999px;
        background: var(--mgy-green-text, #0f766e);
        transition: width 180ms var(--mgy-ease);
      }
      .mgy-ab-prog-fill.is-indet {
        width: 38%;
        animation: mgy-ab-indet 1.3s ease-in-out infinite;
      }
      @keyframes mgy-ab-indet {
        0% { transform: translateX(-110%); }
        100% { transform: translateX(300%); }
      }
      @keyframes mgy-ab-spin {
        from { transform: rotate(0deg); }
        to { transform: rotate(360deg); }
      }
      .mgy-ab-spin {
        animation: mgy-ab-spin 0.9s linear infinite;
      }
      .mgy-ab-community {
        border-top: 1px solid var(--border, var(--mgy-line));
        padding: 12px 20px;
        display: flex;
        flex-wrap: wrap;
        gap: 8px;
      }
      .mgy-ab-chip {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        padding: 6px 11px;
        border-radius: var(--agy-radius-field, 12px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--card, var(--mgy-surface));
        color: var(--mgy-ink-2);
        text-decoration: none;
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        line-height: 1.25;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease), transform 180ms var(--mgy-spring);
      }
      .mgy-ab-chip:hover {
        background: var(--secondary, var(--mgy-surface-hover));
        border-color: color-mix(in srgb, var(--mgy-ink) 20%, var(--border, var(--mgy-line)));
        color: var(--mgy-ink);
      }
      .mgy-ab-chip:active {
        transform: scale(0.98);
      }
      .mgy-ab-chip .mgy-ab-arrow {
        opacity: 0.48;
        transition: opacity 140ms var(--mgy-ease), transform 160ms var(--mgy-ease);
      }
      .mgy-ab-chip:hover .mgy-ab-arrow {
        opacity: 0.92;
        transform: translate(1px, -1px);
      }
      .mgy-ab-sec-head {
        display: flex;
        align-items: baseline;
        justify-content: space-between;
        gap: 10px;
        flex-wrap: wrap;
        padding: 2px 2px 0;
      }
      .mgy-ab-sec-title {
        font-size: var(--mgy-fs-md);
        font-weight: 600;
        color: var(--mgy-ink);
        letter-spacing: -0.01em;
      }
      .mgy-ab-sec-hint {
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
      }
      .mgy-ab-spotlight {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 14px;
        padding: 13px 15px;
        border-radius: var(--agy-radius-card, 18px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--card, var(--mgy-surface));
        text-decoration: none;
        color: inherit;
        transition: background-color 150ms var(--mgy-ease), border-color 150ms var(--mgy-ease), transform 180ms var(--mgy-spring);
      }
      .mgy-ab-spotlight:hover {
        background: color-mix(in srgb, var(--secondary, var(--mgy-surface-hover)) 55%, var(--card, var(--mgy-surface)));
        border-color: color-mix(in srgb, var(--mgy-green-text, #0f766e) 32%, var(--border, var(--mgy-line)));
      }
      .mgy-ab-spotlight:active {
        transform: scale(0.992);
      }
      .mgy-ab-spotlight-left {
        display: flex;
        align-items: center;
        gap: 13px;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-ab-icon-box {
        width: 38px;
        height: 38px;
        flex-shrink: 0;
        border-radius: min(var(--agy-radius-field, 11px), 12px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--mgy-ink-2);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        overflow: hidden;
      }
      .mgy-ab-icon-box.is-site-tile {
        border: none;
        background: transparent;
        box-shadow: 0 0 0 1px color-mix(in srgb, var(--mgy-ink) 10%, transparent);
      }
      .mgy-ab-icon-box.is-site-paper {
        background: #ffffff;
        padding: 6px;
        border-color: color-mix(in srgb, var(--mgy-ink) 12%, transparent);
      }
      .mgy-ab-site-img {
        width: 100%;
        height: 100%;
        object-fit: contain;
        display: block;
      }
      .mgy-ab-icon-box.is-site-tile .mgy-ab-site-img {
        object-fit: cover;
      }
      .mgy-ab-icon-box.is-site-inset .mgy-ab-site-img {
        transform: scale(1.07);
      }
      .mgy-ab-spotlight-right {
        display: inline-flex;
        align-items: center;
        gap: 12px;
        flex-shrink: 0;
      }
      .mgy-ab-domain {
        font-family: var(--agy-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        letter-spacing: -0.01em;
      }
      .mgy-ab-cta-pill {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        padding: 6px 11px;
        border-radius: var(--agy-radius-field, 12px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--card, var(--mgy-surface));
        color: var(--mgy-ink);
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        white-space: nowrap;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease);
      }
      .mgy-ab-spotlight:hover .mgy-ab-cta-pill {
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        border-color: transparent;
      }
      .mgy-ab-eco-grid {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: 10px;
      }
      .mgy-ab-eco-card {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 12px;
        padding: 12px 15px;
        border-radius: var(--agy-radius-card, 18px);
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--card, var(--mgy-surface));
        text-decoration: none;
        color: inherit;
        min-width: 0;
        transition: background-color 150ms var(--mgy-ease), border-color 150ms var(--mgy-ease), transform 180ms var(--mgy-spring);
      }
      .mgy-ab-eco-card:hover {
        background: color-mix(in srgb, var(--secondary, var(--mgy-surface-hover)) 55%, var(--card, var(--mgy-surface)));
        border-color: color-mix(in srgb, var(--mgy-ink) 20%, var(--border, var(--mgy-line)));
      }
      .mgy-ab-eco-card:active {
        transform: scale(0.99);
      }
      .mgy-ab-eco-head {
        display: flex;
        align-items: center;
        gap: 12px;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-ab-eco-body {
        display: flex;
        flex-direction: column;
        gap: 3px;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-ab-eco-name-row {
        display: flex;
        align-items: center;
        gap: 6px;
        min-width: 0;
      }
      .mgy-ab-eco-name {
        font-size: var(--mgy-fs-base);
        font-weight: 600;
        color: var(--mgy-ink);
        line-height: 1.3;
        white-space: nowrap;
        flex-shrink: 0;
      }
      .mgy-ab-eco-domain-inline {
        font-family: var(--agy-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
        font-size: calc(11.5px * var(--app-font-scale, 1));
        color: var(--mgy-ink-3);
        letter-spacing: -0.01em;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        min-width: 0;
      }
      .mgy-ab-eco-desc {
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        line-height: 1.4;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-ab-eco-arrow {
        color: var(--mgy-ink-3);
        flex-shrink: 0;
        transition: color 140ms var(--mgy-ease), transform 160ms var(--mgy-ease);
      }
      .mgy-ab-eco-card:hover .mgy-ab-eco-arrow {
        color: var(--mgy-ink);
        transform: translate(1px, -1px);
      }
      .mgy-ab-footer {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 10px;
        flex-wrap: wrap;
        padding: 4px 2px 0;
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
      }

      @media (max-width: 839px) {
        .mgy-ab-hero-top {
          flex-direction: column;
          align-items: stretch;
          padding: 15px 14px;
        }
        .mgy-ab-hero-actions {
          width: 100%;
        }
        .mgy-ab-hero-actions > * {
          flex: 1 1 0;
          min-height: 38px;
        }
        .mgy-ab-update-strip, .mgy-ab-community {
          padding: 12px 14px;
        }
        .mgy-ab-spotlight {
          flex-direction: column;
          align-items: stretch;
          padding: 14px;
        }
        .mgy-ab-spotlight-right {
          justify-content: space-between;
          padding-top: 8px;
          border-top: 1px solid var(--border, var(--mgy-line));
        }
        .mgy-ab-eco-grid {
          grid-template-columns: 1fr;
        }
        #mgy-pt-backdrop {
          padding: 0;
          align-items: flex-end;
          justify-content: center;
        }
        #mgy-pt-modal {
          flex-direction: column;
          width: 100%;
          height: min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px));
          max-height: min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px));
          border-radius: var(--agy-radius-panel, 21px) var(--agy-radius-panel, 21px) 0 0 !important;
          border: 1px solid var(--popover-border, var(--border, var(--mgy-border)));
          border-bottom: none;
          padding-bottom: max(0px, env(safe-area-inset-bottom, 0px));
          transform: translateY(28px);
        }
        #mgy-pt-backdrop.is-open #mgy-pt-modal {
          transform: translateY(0);
        }
        #mgy-pt-backdrop.is-closing #mgy-pt-modal {
          transform: translateY(24px);
        }
        .mgy-sc-sheet-grip {
          display: flex;
        }
        .mgy-sc-topbar {
          grid-template-columns: 1fr auto;
          padding: 4px 12px 8px;
          min-height: calc(46px * var(--app-font-scale, 1));
        }
        .mgy-sc-topbar-left {
          display: none;
        }
        .mgy-sc-non-admin .mgy-sc-topbar-left {
          display: inline-flex;
          grid-column: 1;
        }
        .mgy-sc-topbar-center {
          grid-column: 1;
          width: 100%;
          justify-content: stretch;
        }
        .mgy-sc-topbar-right {
          grid-column: 2;
          justify-self: end;
        }
        .mgy-sc-topbar-center .mgy-sc-seg {
          width: 100%;
          display: grid;
          grid-template-columns: repeat(3, 1fr);
        }
        .mgy-sc-topbar-center .mgy-sc-seg-btn {
          width: 100%;
          text-align: center;
          padding: 5px 6px;
          white-space: nowrap;
        }
        .mgy-sc-pane--ag {
          flex-direction: column;
        }
        .mgy-sc-sidebar {
          width: 100%;
          flex: 0 0 auto;
          flex-direction: column;
          overflow: visible;
          border-right: none;
          border-bottom: 1px solid var(--border, var(--mgy-line));
          padding: 8px 10px;
          gap: 8px;
        }
        .mgy-sc-subseg-bar {
          padding: 0;
          border-bottom: none;
        }
        .mgy-sc-nav-wrap {
          flex-direction: row;
          align-items: center;
          flex: 0 0 auto;
          overflow-x: auto;
          overflow-y: hidden;
          padding: 0;
        }
        .mgy-sc-nav-indicator {
          display: none;
        }
        .mgy-sc-sidebar::-webkit-scrollbar,
        .mgy-sc-nav-wrap::-webkit-scrollbar {
          display: none;
        }
        .mgy-sc-brand, .mgy-sc-nav-group-lbl, .mgy-sc-acct-footer {
          display: none;
        }
        .mgy-sc-nav-btn {
          width: auto;
          flex: 0 0 auto;
          white-space: nowrap;
        }
        .mgy-sc-nav-btn.active {
          background: var(--sidebar-secondary, var(--mgy-surface-active));
        }
        .mgy-sc-row {
          flex-wrap: wrap;
        }
        #mgy-native-subseg-float {
          top: var(--mgy-native-top, 0px);
          left: var(--mgy-native-left, 0px);
          width: var(--mgy-native-width, 100vw);
          padding: 8px 10px;
        }
        html[data-mgy-native-hosted="1"] .settings-modal-container {
          border-radius: 0 !important;
          padding-top: 52px !important;
        }
        html[data-mgy-native-hosted="1"] .settings-modal-container .bg-sidebar,
        html[data-mgy-native-hosted="1"] .settings-modal-container [data-testid="settings-sidebar"] {
          width: auto !important;
          min-width: 0 !important;
          max-width: none !important;
        }
        html[data-mgy-native-hosted="1"] .settings-modal-container .bg-sidebar > .overflow-y-auto,
        html[data-mgy-native-hosted="1"] .settings-modal-container [data-testid="settings-sidebar"] > .overflow-y-auto {
          padding-top: 8px !important;
        }
        /* Mobile Search FastPick Modal -> 1:1 Unified Bottom-Sheet (with grabber + close button) */
        [data-testid="fast-pick-viewport"] {
          padding: 0 !important;
          align-items: flex-end !important;
          justify-content: center !important;
          --fastpick-max-list-h: calc(min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px)) - 86px) !important;
        }
        [data-testid="fast-pick-viewport"] > [role="dialog"],
        [data-testid="fast-pick-viewport"] > [role="dialog"] > div {
          width: 100% !important;
          max-width: 100% !important;
          display: flex !important;
          flex-direction: column !important;
          border-radius: var(--agy-radius-panel, 21px) var(--agy-radius-panel, 21px) 0 0 !important;
          background: transparent !important;
          box-shadow: none !important;
        }
        html body [data-testid="fast-pick-viewport"] [data-testid="fastpick"],
        html body [data-testid="fast-pick-viewport"] .agy-fastpick,
        html body [data-testid="fast-pick-viewport"] [data-testid="fastpick"].agy-fastpick.rounded-xl {
          width: 100% !important;
          max-width: 100% !important;
          height: min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px)) !important;
          max-height: min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px)) !important;
          border-radius: var(--agy-radius-panel, 21px) var(--agy-radius-panel, 21px) 0 0 !important;
          border: 1px solid var(--popover-border, var(--border, var(--mgy-border))) !important;
          border-bottom: none !important;
          padding-bottom: max(0px, env(safe-area-inset-bottom, 0px)) !important;
          display: flex !important;
          flex-direction: column !important;
        }
        html body [data-testid="fast-pick-viewport"] .agy-fastpick > .border-t {
          flex: 1 1 auto !important;
          min-height: 0 !important;
          overflow-y: auto !important;
          border-radius: 0 !important;
        }
        html body [data-testid="fast-pick-viewport"] [data-mgy-fastpick-grip="1"] {
          display: flex !important;
          background: transparent !important;
        }
        html body [data-testid="fast-pick-viewport"] button[data-mgy-fastpick-close="1"] {
          display: inline-flex !important;
          width: 32px !important;
          height: 32px !important;
          padding: 0 !important;
          flex-shrink: 0 !important;
          align-items: center !important;
          justify-content: center !important;
        }
      }
      @media (prefers-reduced-motion: reduce) {
        #mgy-pt-backdrop, #mgy-pt-modal, .mgy-native-popover, .mgy-notif-toast, .mgy-sc-skel,
        .mgy-sf-thumb, .mgy-sf-glide-tip, #mgy-global-tooltip, #mgy-sc-select-popover, .mgy-sc-nav-indicator, .mgy-switch-thumb,
        .mgy-ico-4dot circle, .mgy-wait-core, .mgy-sc-body > * {
          animation: none !important;
          transition: none !important;
        }
      }

      /* Tactile Stretchy Switch Toggle aligned with native Antigravity switch */
      .mgy-switch {
        position: relative;
        width: 40px;
        height: 22px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-switch-off);
        box-shadow: none;
        border: none;
        cursor: pointer;
        flex: 0 0 auto;
        transition: background-color 220ms var(--mgy-ease);
        padding: 0;
      }
      .mgy-switch[aria-checked="true"] {
        background: var(--primary, var(--mgy-accent));
        box-shadow: none;
      }
      .mgy-switch:disabled {
        opacity: 0.42;
        cursor: not-allowed;
      }
      .mgy-switch-thumb {
        position: absolute;
        top: 3px;
        left: 3px;
        width: 16px;
        height: 16px;
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 2px));
        background: #ffffff;
        box-shadow: 0 1px 2px rgba(0, 0, 0, 0.18);
        transition: transform 280ms var(--mgy-spring), width 160ms var(--mgy-ease);
        pointer-events: none;
      }
      .mgy-switch:active:not(:disabled) .mgy-switch-thumb {
        width: 20px;
      }
      .mgy-switch[aria-checked="true"] .mgy-switch-thumb {
        transform: translateX(18px);
      }
      .mgy-switch[aria-checked="true"]:active:not(:disabled) .mgy-switch-thumb {
        transform: translateX(14px);
      }

      /* Unified Project Edit & New Project Modals (1:1 Swiss Editorial Studio Stitch Parity) */
      .mgy-proj-backdrop {
        position: fixed;
        inset: 0;
        z-index: 2147483050;
        background: rgba(15, 23, 42, 0.36);
        backdrop-filter: blur(4px);
        -webkit-backdrop-filter: blur(4px);
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 16px;
        opacity: 0;
        transition: opacity 180ms var(--mgy-ease, cubic-bezier(0.16, 1, 0.3, 1));
      }
      .mgy-proj-backdrop.is-open {
        opacity: 1;
      }
      .mgy-proj-card {
        width: 100%;
        max-height: calc(100dvh - 32px);
        overflow-y: auto;
        background: var(--background, var(--mgy-surface, #ffffff));
        color: var(--foreground, var(--mgy-ink, #18181b));
        border: 1px solid var(--border, var(--mgy-line, #e4e4e7));
        border-radius: var(--agy-radius-panel, 21px);
        box-shadow: 0 24px 64px rgba(15, 23, 42, 0.22);
        padding: 20px 22px 20px;
        display: flex;
        flex-direction: column;
        gap: 16px;
        font-family: var(--agy-font-sans, inherit);
        transform: translateY(6px) scale(0.985);
        transition: transform 200ms var(--mgy-ease, cubic-bezier(0.16, 1, 0.3, 1));
      }
      .mgy-proj-backdrop.is-open .mgy-proj-card {
        transform: translateY(0) scale(1);
      }
      .mgy-proj-card.is-edit {
        max-width: 480px;
      }
      .mgy-proj-card.is-create {
        max-width: 520px;
      }
      .mgy-proj-head {
        display: flex;
        align-items: flex-start;
        justify-content: space-between;
        gap: 12px;
      }
      .mgy-proj-head.is-center {
        align-items: center;
      }
      .mgy-proj-title {
        margin: 0;
        font-size: 16px;
        font-weight: 600;
        letter-spacing: -0.015em;
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-proj-sub {
        margin: 3px 0 0;
        font-size: 13px;
        color: var(--muted-foreground, var(--mgy-ink-3));
      }
      .mgy-proj-close {
        width: 30px;
        height: 30px;
        border: none;
        border-radius: var(--agy-radius-field, 18px);
        background: transparent;
        color: var(--muted-foreground, var(--mgy-ink-2));
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        flex: 0 0 auto;
        transition: background-color 150ms ease, color 150ms ease;
      }
      .mgy-proj-close:hover {
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-proj-field {
        display: flex;
        flex-direction: column;
        gap: 8px;
      }
      .mgy-proj-label {
        font-size: 13px;
        font-weight: 500;
        color: var(--secondary-foreground, var(--mgy-ink-2));
      }
      .mgy-proj-combo {
        display: flex;
        align-items: center;
        width: 100%;
        height: 40px;
        border: 1px solid var(--border, var(--mgy-line));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--background, var(--mgy-surface));
        overflow: hidden;
        transition: border-color 160ms ease, box-shadow 160ms ease;
      }
      .mgy-proj-combo:focus-within {
        border-color: var(--mgy-accent, #0f766e);
        box-shadow: 0 0 0 3px var(--mgy-accent-soft, rgba(15, 118, 110, 0.1));
      }
      .mgy-proj-combo-prefix {
        flex: 0 0 42px;
        height: 100%;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        color: var(--secondary-foreground, var(--mgy-ink-2));
        border-right: 1px solid var(--border, var(--mgy-line));
      }
      .mgy-proj-combo-input {
        flex: 1 1 auto;
        min-width: 0;
        height: 100%;
        padding: 0 12px;
        border: none;
        background: transparent;
        color: var(--foreground, var(--mgy-ink));
        font-family: inherit;
        font-size: 14px;
      }
      .mgy-proj-combo-input:focus {
        outline: none;
      }
      .mgy-proj-preview {
        font-family: var(--agy-font-mono, ui-monospace, monospace);
        font-size: 12.5px;
        color: var(--muted-foreground, var(--mgy-ink-3));
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        padding-left: 2px;
      }
      .mgy-proj-list-card {
        display: flex;
        flex-direction: column;
        border: 1px solid var(--border, var(--mgy-line));
        border-radius: var(--agy-radius-card, 19px);
        background: var(--background, var(--mgy-surface));
        overflow: hidden;
      }
      .mgy-proj-folder-row {
        display: flex;
        align-items: center;
        gap: 10px;
        padding: 11px 12px 11px 14px;
        border-bottom: 1px solid var(--border, var(--mgy-line));
      }
      .mgy-proj-folder-info {
        flex: 1 1 auto;
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: 2px;
      }
      .mgy-proj-folder-name {
        font-size: 14px;
        font-weight: 500;
        color: var(--foreground, var(--mgy-ink));
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-proj-folder-path {
        font-family: var(--agy-font-mono, ui-monospace, monospace);
        font-size: 12.5px;
        color: var(--muted-foreground, var(--mgy-ink-3));
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-proj-folder-rm {
        width: 28px;
        height: 28px;
        border: none;
        border-radius: var(--agy-radius-field, 18px);
        background: transparent;
        color: var(--muted-foreground, var(--mgy-ink-3));
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        flex: 0 0 auto;
        transition: background-color 150ms ease, color 150ms ease;
      }
      .mgy-proj-folder-rm:hover:not(:disabled) {
        background: var(--secondary, var(--mgy-surface-hover));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-proj-folder-rm:disabled {
        opacity: 0.3;
        cursor: not-allowed;
      }
      .mgy-proj-add-row {
        width: 100%;
        min-height: 44px;
        padding: 10px 14px;
        border: none;
        background: transparent;
        color: var(--foreground, var(--mgy-ink));
        font-family: inherit;
        font-size: 14px;
        display: flex;
        align-items: center;
        gap: 10px;
        cursor: pointer;
        text-align: left;
        transition: background-color 150ms ease;
      }
      .mgy-proj-add-row:hover {
        background: var(--secondary, var(--mgy-surface-hover));
      }
      .mgy-proj-add-row.is-open {
        background: var(--muted, var(--mgy-surface-hover));
        border-bottom: 1px solid var(--border, var(--mgy-line));
      }
      .mgy-proj-browser-head {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding: 10px 12px;
        background: var(--muted, var(--mgy-surface-hover));
        border-bottom: 1px solid var(--border, var(--mgy-line));
      }
      .mgy-proj-path-row {
        display: flex;
        align-items: center;
        gap: 8px;
      }
      .mgy-proj-path-wrap {
        flex: 1 1 auto;
        min-width: 0;
        display: flex;
        align-items: center;
        gap: 8px;
        height: 36px;
        padding: 0 10px;
        border: 1px solid var(--border, var(--mgy-line));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--background, var(--mgy-surface));
      }
      .mgy-proj-path-wrap:focus-within {
        border-color: var(--mgy-accent, #0f766e);
        box-shadow: 0 0 0 2px var(--mgy-accent-soft, rgba(15, 118, 110, 0.1));
      }
      .mgy-proj-path-input {
        flex: 1 1 auto;
        min-width: 0;
        height: 100%;
        border: none;
        background: transparent;
        color: var(--foreground, var(--mgy-ink));
        font-family: var(--agy-font-mono, ui-monospace, monospace);
        font-size: 13px;
      }
      .mgy-proj-path-input:focus {
        outline: none;
      }
      .mgy-proj-chips {
        display: flex;
        flex-wrap: wrap;
        gap: 6px;
      }
      .mgy-proj-chip {
        height: 28px;
        padding: 0 10px;
        border: 1px solid var(--border, var(--mgy-line));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--background, var(--mgy-surface));
        color: var(--secondary-foreground, var(--mgy-ink-2));
        font-family: inherit;
        font-size: 12.5px;
        font-weight: 500;
        cursor: pointer;
        transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease;
      }
      .mgy-proj-chip:hover,
      .mgy-proj-chip.is-active {
        border-color: var(--mgy-accent, #0f766e);
        background: var(--mgy-accent-soft, rgba(15, 118, 110, 0.09));
        color: var(--mgy-accent, #0f766e);
      }
      .mgy-proj-dirs-list {
        max-height: 210px;
        overflow-y: auto;
        background: var(--background, var(--mgy-surface));
      }
      .mgy-proj-dirs-list.is-compact {
        max-height: 164px;
      }
      .mgy-proj-dir-row {
        width: 100%;
        min-height: 40px;
        padding: 6px 12px;
        border: none;
        border-bottom: 1px solid var(--border, var(--mgy-line));
        background: transparent;
        color: var(--foreground, var(--mgy-ink));
        font-family: inherit;
        font-size: 13.5px;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        cursor: pointer;
        text-align: left;
        transition: background-color 140ms ease;
      }
      .mgy-proj-dir-row:last-child {
        border-bottom: none;
      }
      .mgy-proj-dir-row:hover {
        background: var(--secondary, var(--mgy-surface-hover));
      }
      .mgy-proj-dir-main {
        min-width: 0;
        flex: 1 1 auto;
        display: inline-flex;
        align-items: center;
        gap: 9px;
      }
      .mgy-proj-dir-name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-proj-dir-meta {
        flex: 0 0 auto;
        display: inline-flex;
        align-items: center;
        gap: 6px;
      }
      .mgy-proj-dir-badge {
        display: inline-flex;
        align-items: center;
        height: 20px;
        padding: 0 6px;
        border: 1px solid var(--border, var(--mgy-line));
        border-radius: var(--agy-radius-micro, 10px);
        background: var(--muted, var(--mgy-surface-hover));
        color: var(--muted-foreground, var(--mgy-ink-3));
        font-size: 11.5px;
        font-weight: 500;
      }
      .mgy-proj-dir-chev {
        color: var(--muted-foreground, var(--mgy-ink-3));
        opacity: 0;
        transition: opacity 140ms ease;
      }
      .mgy-proj-dir-row:hover .mgy-proj-dir-chev {
        opacity: 0.9;
      }
      .mgy-proj-dir-empty {
        padding: 16px 12px;
        text-align: center;
        font-size: 13px;
        color: var(--muted-foreground, var(--mgy-ink-3));
      }
      .mgy-proj-settings-link {
        align-self: flex-start;
        border: none;
        background: transparent;
        padding: 2px 0;
        color: var(--muted-foreground, var(--mgy-ink-2));
        font-family: inherit;
        font-size: 13px;
        display: inline-flex;
        align-items: center;
        gap: 4px;
        cursor: pointer;
        transition: color 150ms ease;
      }
      .mgy-proj-settings-link:hover {
        color: var(--mgy-accent, #0f766e);
      }
      .mgy-proj-foot {
        display: flex;
        align-items: center;
        justify-content: flex-end;
        gap: 8px;
        padding-top: 2px;
      }
      .mgy-proj-foot.is-split {
        justify-content: space-between;
      }
      .mgy-proj-foot-right {
        display: inline-flex;
        align-items: center;
        gap: 8px;
      }
      .mgy-proj-btn {
        height: 38px;
        padding: 0 16px;
        border-radius: var(--agy-radius-field, 18px);
        font-family: inherit;
        font-size: 13.5px;
        font-weight: 500;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 150ms ease, border-color 150ms ease, color 150ms ease, transform 120ms ease, opacity 150ms ease;
      }
      .mgy-proj-btn:active:not(:disabled) {
        transform: scale(0.98);
      }
      .mgy-proj-btn:disabled {
        opacity: 0.45;
        cursor: not-allowed;
      }
      .mgy-proj-btn.is-compact {
        height: 36px;
        padding: 0 12px;
        font-size: 13px;
      }
      .mgy-proj-btn-primary {
        border: 1px solid transparent;
        background: var(--foreground, var(--mgy-ink, #18181b));
        color: var(--background, #ffffff);
      }
      .mgy-proj-btn-primary:hover:not(:disabled) {
        opacity: 0.9;
      }
      .mgy-proj-btn-secondary {
        border: 1px solid var(--border, var(--mgy-line));
        background: var(--background, var(--mgy-surface));
        color: var(--foreground, var(--mgy-ink));
      }
      .mgy-proj-btn-secondary:hover:not(:disabled) {
        background: var(--secondary, var(--mgy-surface-hover));
      }
      .mgy-proj-btn-danger-soft {
        border: 1px solid transparent;
        background: rgba(185, 28, 28, 0.09);
        color: #b91c1c;
      }
      .mgy-proj-btn-danger-soft:hover:not(:disabled) {
        background: rgba(185, 28, 28, 0.15);
      }
      .mgy-proj-btn-danger-soft.is-confirming {
        background: #b91c1c;
        color: #ffffff;
      }
      html.dark .mgy-proj-btn-danger-soft,
      body.dark .mgy-proj-btn-danger-soft,
      body.theme-dark .mgy-proj-btn-danger-soft {
        background: rgba(248, 113, 113, 0.14);
        color: #f87171;
      }
      html.dark .mgy-proj-btn-danger-soft.is-confirming,
      body.dark .mgy-proj-btn-danger-soft.is-confirming,
      body.theme-dark .mgy-proj-btn-danger-soft.is-confirming {
        background: #dc2626;
        color: #ffffff;
      }
      .mgy-proj-seg {
        display: flex;
        width: 100%;
        padding: 3px;
        gap: 3px;
        border: 1px solid var(--border, var(--mgy-line));
        border-radius: var(--agy-radius-field, 18px);
        background: var(--muted, var(--mgy-surface-hover));
      }
      .mgy-proj-seg-btn {
        flex: 1 1 0%;
        height: 34px;
        border: none;
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 3px));
        background: transparent;
        color: var(--muted-foreground, var(--mgy-ink-2));
        font-family: inherit;
        font-size: 13.5px;
        font-weight: 500;
        cursor: pointer;
        transition: background-color 160ms ease, color 160ms ease, box-shadow 160ms ease;
      }
      .mgy-proj-seg-btn.is-active {
        background: var(--background, var(--mgy-surface));
        color: var(--foreground, var(--mgy-ink));
        box-shadow: 0 1px 2px rgba(24, 24, 27, 0.08);
      }
      /* Global Top-Center 3000ms Floating Toast (Strict Green / Red) */
      #mgy-global-action-toast {
        position: fixed;
        top: 16px;
        left: 50%;
        transform: translateX(-50%);
        z-index: 2147483647;
        padding: 9px 16px;
        border-radius: var(--agy-radius-field, 18px);
        font-family: var(--agy-font-sans, inherit);
        font-size: 13.5px;
        font-weight: 500;
        color: #ffffff;
        box-shadow: 0 10px 30px rgba(15, 23, 42, 0.22);
        cursor: pointer;
        max-width: min(460px, calc(100vw - 32px));
        text-align: center;
        transition: opacity 180ms ease, transform 180ms ease;
      }
      #mgy-global-action-toast.is-success {
        background: #15803d;
      }
      #mgy-global-action-toast.is-error {
        background: #b91c1c;
      }

      /* Match GPT AgySelect thin scrollbar on overflowing native project/dropdown menus */
      [role="menu"] .overflow-y-auto.scrollbar-none,
      [role="listbox"] .overflow-y-auto.scrollbar-none,
      .agy-overlay .overflow-y-auto.scrollbar-none {
        scrollbar-width: thin !important;
        -ms-overflow-style: auto !important;
        scrollbar-color: rgba(24, 24, 27, 0.24) transparent !important;
      }
      html.dark [role="menu"] .overflow-y-auto.scrollbar-none,
      body.dark [role="menu"] .overflow-y-auto.scrollbar-none,
      body.theme-dark [role="menu"] .overflow-y-auto.scrollbar-none,
      html[style*="color-scheme: dark"] [role="menu"] .overflow-y-auto.scrollbar-none,
      html.dark .agy-overlay .overflow-y-auto.scrollbar-none,
      body.dark .agy-overlay .overflow-y-auto.scrollbar-none,
      body.theme-dark .agy-overlay .overflow-y-auto.scrollbar-none,
      html[style*="color-scheme: dark"] .agy-overlay .overflow-y-auto.scrollbar-none {
        scrollbar-color: rgba(148, 179, 218, 0.34) transparent !important;
      }
      [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar,
      [role="listbox"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar,
      .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar {
        display: block !important;
        width: 8px !important;
        height: 8px !important;
      }
      [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-track,
      [role="listbox"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-track,
      .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-track {
        background: transparent !important;
      }
      [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      [role="listbox"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb {
        background-color: rgba(24, 24, 27, 0.24) !important;
        border-radius: 9999px !important;
      }
      [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      [role="listbox"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover {
        background-color: rgba(24, 24, 27, 0.38) !important;
      }
      html.dark [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      body.dark [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      body.theme-dark [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      html[style*="color-scheme: dark"] [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      html.dark .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      body.dark .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      body.theme-dark .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb,
      html[style*="color-scheme: dark"] .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb {
        background-color: rgba(148, 179, 218, 0.34) !important;
      }
      html.dark [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      body.dark [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      body.theme-dark [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      html[style*="color-scheme: dark"] [role="menu"] .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      html.dark .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      body.dark .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      body.theme-dark .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover,
      html[style*="color-scheme: dark"] .agy-overlay .overflow-y-auto.scrollbar-none::-webkit-scrollbar-thumb:hover {
        background-color: rgba(148, 179, 218, 0.5) !important;
      }

      /* In-app floating toast notifications disabled */
      #mgy-toast-stack,
      .mgy-notif-toast {
        display: none !important;
      }
      .mgy-notif-clear-bar {
        pointer-events: auto;
        flex-shrink: 0;
        width: 356px;
        max-width: calc(100vw - 36px);
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 5px 10px 5px 12px;
        border-radius: var(--agy-radius-card, 19px);
        background: var(--mgy-surface);
        backdrop-filter: blur(12px);
        -webkit-backdrop-filter: blur(12px);
        border: 1px solid var(--mgy-border);
        box-shadow: var(--mgy-shadow);
        font-size: var(--mgy-fs-sm);
        color: var(--mgy-ink-2);
      }
      .mgy-notif-clear-btn {
        border: none;
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        padding: 3px 9px;
        border-radius: var(--agy-radius-field, 18px);
        cursor: pointer;
        transition: background-color 120ms ease, color 120ms ease;
      }
      .mgy-notif-clear-btn:hover {
        background: var(--mgy-red-soft);
        color: var(--mgy-red-text);
      }
      .mgy-notif-toast {
        position: relative;
        pointer-events: auto;
        flex-shrink: 0;
        cursor: pointer;
        width: 356px;
        max-width: calc(100vw - 36px);
        padding: 11px 32px 11px 13px;
        border-radius: var(--agy-radius-card, 19px);
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: 1px solid var(--mgy-border);
        box-shadow: var(--mgy-shadow);
        display: flex;
        align-items: flex-start;
        gap: 10px;
        font-size: var(--mgy-fs-sm);
        animation: mgyPopIn 160ms cubic-bezier(0.2, 0.8, 0.2, 1);
        transition: border-color 140ms ease, background-color 140ms ease, box-shadow 140ms ease;
      }
      .mgy-notif-toast[data-mgy-copy-toast="1"] {
        width: auto;
        min-width: 180px;
      }
      .mgy-notif-meta {
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
        font-size: var(--mgy-fs-sm);
        line-height: 1.35;
      }
      .mgy-notif-status {
        font-weight: 600;
      }
      .mgy-notif-ws-pill {
        display: inline-flex;
        align-items: center;
        max-width: 132px;
        padding: 1px 6px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-2);
        font-size: var(--mgy-fs-sm);
        font-weight: 500;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-notif-steps {
        color: var(--mgy-ink-3);
        font-size: var(--mgy-fs-sm);
        font-variant-numeric: tabular-nums;
      }
      .mgy-notif-title {
        font-weight: 600;
        font-size: var(--mgy-fs-base);
        color: var(--mgy-ink);
        margin-top: 3px;
        line-height: 1.4;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-notif-summary {
        color: var(--mgy-ink-2);
        font-size: var(--mgy-fs-sm);
        margin-top: 3px;
        line-height: 1.45;
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
      }
      .mgy-notif-cta {
        font-size: 11px;
        color: var(--mgy-link);
        margin-top: 5px;
        font-weight: 500;
      }
      .mgy-notif-close {
        position: absolute;
        top: 8px;
        right: 8px;
        width: 22px;
        height: 22px;
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        padding: 0;
        transition: background-color 120ms ease, color 120ms ease;
      }
      .mgy-notif-close:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-notif-toast:hover {
        border-color: var(--mgy-accent);
        box-shadow: var(--mgy-shadow), 0 0 0 1px color-mix(in srgb, var(--mgy-accent) 30%, transparent);
      }

      /* Dual-pinned conversation (pinned inside a pinned folder): highlight native pin icon cleanly */
      [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"] {
        color: #f59e0b !important;
        opacity: 0.92;
      }
      :root.light [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      body.light [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      html[style*="color-scheme: light"] [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      [data-theme="light"] [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"] {
        color: #d97706 !important;
      }

      /* Desktop Sidebar Iconographic Status Rail — Official Antigravity 4-Dot Monochrome Language */
      /* Opacity-only animations on SVG circles avoid SVG fill-box layout churn (0.00 layouts/sec). */
      @keyframes mgy4DotOrbit {
        0%, 100% { opacity: 0.24; }
        35% { opacity: 1; }
      }
      @keyframes mgyWaitPulse {
        0%, 100% { opacity: 0.36; }
        50% { opacity: 1; }
      }
      @keyframes mgySfPanelIn {
        from { opacity: 0; transform: translateY(5px); }
        to { opacity: 1; transform: translateY(0); }
      }
      .is-live .mgy-ico-4dot .d1, .mgy-ico-4dot.is-live .d1 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0s; }
      .is-live .mgy-ico-4dot .d2, .mgy-ico-4dot.is-live .d2 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0.34s; }
      .is-live .mgy-ico-4dot .d3, .mgy-ico-4dot.is-live .d3 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0.68s; }
      .is-live .mgy-ico-4dot .d4, .mgy-ico-4dot.is-live .d4 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 1.02s; }
      .is-live .mgy-wait-core, .mgy-ico-wait.is-live .mgy-wait-core {
        animation: mgyWaitPulse 1.9s ease-in-out infinite;
      }

      #mgy-sidebar-status-bar {
        display: none !important;
      }
      .mgy-sf-track {
        position: relative;
        display: flex;
        align-items: center;
        width: 100%;
        height: 30px;
        padding: 2.5px;
        border-radius: var(--agy-radius-field, 18px);
        background: color-mix(in srgb, var(--mgy-ink) 5%, transparent);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
      }
      .mgy-sf-thumb {
        position: absolute;
        top: 2.5px;
        bottom: 2.5px;
        left: 0;
        width: var(--w, 40px);
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 3px));
        background: var(--mgy-surface-active);
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14), inset 0 0 0 1px var(--mgy-line);
        transform: translateX(var(--x, 2.5px));
        opacity: 0;
        pointer-events: none;
        transition: transform 320ms var(--mgy-spring), width 320ms var(--mgy-spring), opacity 160ms var(--mgy-ease);
      }
      .mgy-sf-thumb.is-ready {
        opacity: 1;
      }
      .mgy-sf-btn {
        position: relative;
        z-index: 1;
        flex: 1 1 0;
        min-width: 0;
        height: 100%;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 3px));
        padding: 0 3px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 3px;
        cursor: pointer;
        transition: color 180ms var(--mgy-ease), background-color 160ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sf-btn.has-items {
        color: var(--mgy-ink-2);
      }
      .mgy-sf-btn:hover {
        color: var(--mgy-ink);
      }
      .mgy-sf-btn:hover:not(.active) {
        background: var(--mgy-surface-hover);
      }
      .mgy-sf-btn:active {
        transform: scale(0.93);
      }
      .mgy-sf-btn.active,
      .mgy-sf-btn.has-items.active {
        color: var(--mgy-ink);
      }
      .mgy-sf-btn.sf-waiting.has-items .mgy-wait-core {
        fill: var(--mgy-orange);
      }
      .mgy-sf-btn .mgy-sf-pin {
        position: absolute;
        top: 4px;
        right: 5px;
        width: 4px;
        height: 4px;
        border-radius: 999px;
        background: var(--mgy-orange);
        opacity: 0;
        transform: scale(0.4);
        transition: opacity 200ms var(--mgy-ease), transform 260ms var(--mgy-spring);
        pointer-events: none;
      }
      .mgy-sf-btn.sf-waiting.has-items .mgy-sf-pin {
        opacity: 1;
        transform: scale(1);
      }
      .mgy-sf-cnt {
        font-size: var(--mgy-fs-2xs);
        font-weight: 560;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        opacity: 1;
        transition: opacity 160ms var(--mgy-ease);
      }
      .mgy-sf-cnt:empty {
        display: none;
      }
      .mgy-sf-btn.active .mgy-sf-cnt {
        opacity: 1;
      }

      /* Gliding Liquid Tooltip (Bencho glide-tip pattern) */
      .mgy-sf-glide-tip {
        position: absolute;
        left: 8px;
        top: calc(100% + 1px);
        padding: 4px 8px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        font-weight: 520;
        line-height: 1.2;
        letter-spacing: -0.01em;
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
        pointer-events: none;
        box-shadow: 0 8px 20px -6px rgba(0, 0, 0, 0.34);
        opacity: 0;
        transform: translate3d(var(--tx, 0px), -3px, 0) scale(0.95);
        transition: transform 220ms var(--mgy-ease), opacity 150ms var(--mgy-ease);
        z-index: 20;
      }
      .mgy-sf-glide-tip.is-visible {
        opacity: 1;
        transform: translate3d(var(--tx, 0px), 0px, 0) scale(1);
      }

      /* Native Sidebar Row Pure Graphic Status Micro-Icons (Zero Colored Text Pills) */
      .mgy-row-badges {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        margin-right: 2px;
      }
      .mgy-ri {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 15px;
        height: 15px;
        flex: 0 0 auto;
        color: var(--mgy-ink-3);
        transition: color 160ms var(--mgy-ease), opacity 160ms var(--mgy-ease);
      }
      .mgy-ri-waiting {
        color: var(--mgy-orange);
      }
      .mgy-ri-draft {
        color: var(--mgy-ink-3);
        opacity: 0.68;
      }
      [data-testid="conversation-row-sidebar"]:hover .mgy-ri-draft,
      .mgy-sf-item:hover .mgy-ri-draft {
        color: var(--mgy-ink);
        opacity: 1;
      }
      .mgy-ri-error {
        color: var(--mgy-red);
      }
      .mgy-ri-running {
        color: var(--mgy-ink-2);
      }

      /* Filtered Results Panel — Smooth Crossfade Reveal */
      #mgy-sidebar-filtered-view {
        display: none;
        flex-direction: column;
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 2px 6px 14px;
        gap: 2px;
      }
      #mgy-sidebar-filtered-view.is-visible {
        display: flex;
        animation: mgySfPanelIn 200ms var(--mgy-ease) both;
      }
      .mgy-sf-subheader {
        display: flex;
        align-items: center;
        justify-content: space-between;
        padding: 3px 6px 6px;
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        color: var(--mgy-ink-3);
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-clear-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        font-weight: 500;
        cursor: pointer;
        padding: 2px 6px;
        border-radius: var(--agy-radius-field, 18px);
        transition: background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-sf-clear-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sf-group-hdr {
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 8px 6px 3px;
        font-family: inherit;
        font-size: var(--mgy-fs-xs);
        font-weight: 600;
        color: var(--mgy-ink-3);
        user-select: none;
      }
      .mgy-sf-group-cnt {
        font-size: var(--mgy-fs-2xs);
        opacity: 0.65;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-item {
        position: relative;
        display: flex;
        flex-direction: column;
        gap: 3px;
        padding: 7px 8px;
        border-radius: var(--agy-radius-field, 18px);
        cursor: pointer;
        border: 1px solid transparent;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sf-item:hover {
        background: var(--sidebar-muted, var(--mgy-surface-hover));
      }
      .mgy-sf-item:active {
        transform: scale(0.99);
      }
      .mgy-sf-item.is-active {
        background: var(--sidebar-secondary, var(--mgy-surface-active));
        border-color: var(--mgy-line);
      }
      .mgy-sf-item-top {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 6px;
        min-width: 0;
      }
      .mgy-sf-item-title {
        font-family: inherit;
        font-size: var(--mgy-fs-md);
        font-weight: 500;
        color: var(--mgy-ink);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sf-item-meta {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: var(--mgy-fs-xs);
        color: var(--mgy-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-draft-preview {
        font-size: var(--mgy-fs-sm);
        line-height: 1.42;
        color: var(--mgy-ink-2);
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
        background: var(--mgy-surface-hover);
        padding: 4px 7px;
        border-radius: var(--agy-radius-field, 18px);
        margin-top: 1px;
      }
      .mgy-sf-del-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        width: 18px;
        height: 18px;
        border-radius: var(--agy-radius-field, 18px);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        opacity: 0;
        flex: 0 0 auto;
        transition: opacity 140ms var(--mgy-ease), background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-sf-item:hover .mgy-sf-del-btn { opacity: 0.85; }
      .mgy-sf-del-btn:hover { background: var(--mgy-red-soft); color: var(--mgy-red); opacity: 1; }
      .mgy-sf-empty {
        padding: 32px 14px;
        text-align: center;
        font-size: var(--mgy-fs-sm);
        color: var(--mgy-ink-3);
        line-height: 1.5;
      }
    `;
    document.head.appendChild(st);
  }

  // ---- Lexical Composer & Direct Cascade Message Helpers ----

  function findComposerEditor() {
    const comp =
      document.getElementById("antigravity.agentSidePanelInputBox") ||
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[data-testid="chat-composer"]');
    if (!comp) return null;
    return comp.querySelector('[contenteditable="true"]');
  }

  async function sendCascadeDirectText(cascadeId, text, opts) {
    if (!cascadeId || !text) return false;
    const preserveDraft = !(opts && opts.preserveDraft === false);
    const msgId = (typeof crypto !== "undefined" && crypto.randomUUID)
      ? crypto.randomUUID()
      : ("mgy-" + Date.now() + "-" + Math.random().toString(36).slice(2, 10));
    const headers = {
      "Content-Type": "application/json",
      "Connect-Protocol-Version": "1",
      "X-Client-Message-Id": msgId
    };
    if (preserveDraft) {
      headers["X-Mgy-Preserve-Draft"] = "1";
    }
    try {
      const res = await fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
        method: "POST",
        credentials: "same-origin",
        headers: headers,
        body: JSON.stringify({
          cascadeId: cascadeId,
          items: [{ text: text }]
        })
      });
      return res.ok;
    } catch (_) {
      return false;
    }
  }

  function fillComposerText(text, autoSend) {
    const cid = getActiveCascadeId();
    if (autoSend && cid) {
      sendCascadeDirectText(cid, text).then((ok) => {
        if (ok) {
          setTimeout(() => fetchActiveSessionMeta(true), 350);
        }
      });
      return true;
    }
    const editor = findComposerEditor();
    if (!editor) return false;
    const desired = String(text == null ? "" : text).replace(/\u200b/g, "").replace(/\r\n/g, "\n").trim();
    if (!desired) return false;

    // Delegate to shared single-source writer (AgyNextPromptBar -> window.__mgySetComposerText -> single-path fallback)
    // to prevent Lexical double insertion (execCommand + paste) and idempotently avoid duplicate repeats.
    if (window.AgyNextPromptBar && typeof window.AgyNextPromptBar.applyToContentEditable === "function") {
      window.AgyNextPromptBar.applyToContentEditable(editor, desired);
    } else if (typeof window.__mgySetComposerText === "function") {
      window.__mgySetComposerText(desired, { userInitiated: true, keepFocus: true, caretAtEnd: true });
    } else {
      const cur = String(editor.textContent || "").replace(/\u200b/g, "").replace(/\r\n/g, "\n").trim();
      editor.focus();
      if (cur !== desired) {
        if (cur.length > 0) {
          try {
            const sel = window.getSelection();
            if (sel) {
              const range = document.createRange();
              range.selectNodeContents(editor);
              sel.removeAllRanges();
              sel.addRange(range);
            }
            document.execCommand("delete", false);
          } catch (_) {}
        }
        let sawBeforeInput = false;
        const onBI = () => { sawBeforeInput = true; };
        editor.addEventListener("beforeinput", onBI, true);
        let ok = false;
        try {
          ok = Boolean(document.execCommand("insertText", false, desired));
        } catch (_) {
        } finally {
          editor.removeEventListener("beforeinput", onBI, true);
        }
        if (!ok && !sawBeforeInput && String(editor.textContent || "").replace(/\u200b/g, "").trim() !== desired) {
          try {
            editor.dispatchEvent(new InputEvent("beforeinput", {
              inputType: "insertText",
              data: desired,
              bubbles: true,
              cancelable: true
            }));
          } catch (_) {}
        }
      }
    }

    if (autoSend) {
      setTimeout(() => {
        const sendBtn =
          document.querySelector('[data-testid="chat-composer-send"]') ||
          document.querySelector('[data-testid="chat-composer-send-wrapper"] button');
        if (sendBtn && !sendBtn.disabled) {
          sendBtn.click();
        }
      }, 90);
    }
    return true;
  }

  // ---- Per-Conversation Live Session Metadata (/gateway/cascade/messages?fields=meta) ----

  const sessionState = {
    cascadeId: "",
    loadedForCid: "",
    status: "",
    hasRunningTasks: false,
    hasRunningSubagents: false,
    title: "",
    turnOutline: [],
    totalSteps: 0,
    chapterGroups: [],
    chaptersSig: "",
    chaptersFetching: false,
    chaptersAbortCtrl: null,
    contextMeter: null,
    suggestedResponses: [],
    dismissedSugKey: "",
    currentTurnIdx: 1,
    totalTurns: 0,
    atTop: true,
    atBottom: true,
    manualNavTurn: 0,
    manualNavUntil: 0,
    pinnedTurn: 0,
    jumpSeq: 0,
    activeReanchorCleanup: null,
    ctxPopoverOpen: false,
    outlineOpen: false,
    outlineFilter: "",
    fetching: false,
    lastFetchedAt: 0,
    etag: "",
    cachePingBusy: false,
    cachePingResult: null,
    cachePingError: "",
    cacheAutoKeepAlive: false,
    cacheAutoPingCount: 0,
    cacheAutoMaxPings: 6,
    cacheAutoForCid: "",
    cacheAutoTimer: null
  };

  function stopPromptCacheAutoKeepAlive() {
    if (sessionState.cacheAutoTimer) {
      clearInterval(sessionState.cacheAutoTimer);
      sessionState.cacheAutoTimer = null;
    }
    sessionState.cacheAutoKeepAlive = false;
    sessionState.cacheAutoPingCount = 0;
    sessionState.cacheAutoForCid = "";
  }

  async function triggerPromptCachePing(isAuto) {
    const cid = getActiveCascadeId();
    if (!cid || sessionState.cachePingBusy) return false;
    sessionState.cachePingBusy = true;
    sessionState.cachePingError = "";
    renderContextPopover();
    try {
      const res = await fetch("/gateway/prompt-cache/ping", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: cid })
      });
      const data = await res.json().catch(() => ({}));
      if (data && data.unsupported) {
        sessionState.cachePingError = IS_EN ? "Requires Antigravity 2.40.0+" : (IS_JA ? "Antigravity 2.40.0+ が必要" : "需要 Antigravity 2.40.0+");
        stopPromptCacheAutoKeepAlive();
        return false;
      }
      if (res.status === 429 || (data && data.rateLimited)) {
        const sec = Math.max(1, Math.ceil(Number((data && data.retryAfterMs) || 5000) / 1000));
        sessionState.cachePingError = IS_EN ? `Cooldown: retry in ${sec}s` : (IS_JA ? `${sec}秒後に再試行してください` : `冷却中，请 ${sec} 秒后再试`);
        return false;
      }
      if (!res.ok || !data || !data.ok) {
        sessionState.cachePingError = (data && (data.error || data.message)) || (IS_EN ? "Keep-alive failed" : "缓存保活失败");
        return false;
      }
      sessionState.cachePingResult = Object.assign({ cascadeId: cid }, data);
      if (isAuto) {
        sessionState.cacheAutoPingCount++;
        if (sessionState.cacheAutoPingCount >= sessionState.cacheAutoMaxPings) {
          if (sessionState.cacheAutoTimer) {
            clearInterval(sessionState.cacheAutoTimer);
            sessionState.cacheAutoTimer = null;
          }
          sessionState.cacheAutoKeepAlive = false;
        }
      }
      return true;
    } catch (_) {
      sessionState.cachePingError = IS_EN ? "Network error" : "网络请求失败";
      return false;
    } finally {
      sessionState.cachePingBusy = false;
      renderContextPopover();
    }
  }

  function setPromptCacheAutoKeepAlive(enabled) {
    const cid = getActiveCascadeId();
    if (!enabled || !cid) {
      stopPromptCacheAutoKeepAlive();
      renderContextPopover();
      return;
    }
    stopPromptCacheAutoKeepAlive();
    sessionState.cacheAutoKeepAlive = true;
    sessionState.cacheAutoForCid = cid;
    sessionState.cacheAutoPingCount = 0;
    sessionState.cacheAutoTimer = setInterval(() => {
      const curCid = getActiveCascadeId();
      if (!sessionState.cacheAutoKeepAlive || !curCid || curCid !== sessionState.cacheAutoForCid) {
        stopPromptCacheAutoKeepAlive();
        return;
      }
      if (document.hidden || sessionState.hasRunningTasks) return;
      if (sessionState.cacheAutoPingCount >= sessionState.cacheAutoMaxPings) {
        stopPromptCacheAutoKeepAlive();
        renderContextPopover();
        return;
      }
      triggerPromptCachePing(true);
    }, 240000);
    renderContextPopover();
  }

  function currentMetaRoute() {
    const q = new URLSearchParams(location.search || "");
    const node = String(q.get("mgy_node") || q.get("node") || q.get("nodeId") || "").trim();
    const gw = String(q.get("gw") || q.get("gateway_id") || q.get("gatewayId") ||
      window.__MGY_GATEWAY_ID__ || window.__AGY_GATEWAY_ID__ || "").trim();
    const cid = getActiveCascadeId();
    return { node, gw, cid, key: JSON.stringify([gw, node, cid]) };
  }

  let pendingMeta = null;
  function fetchActiveSessionMeta(force) {
    const route = currentMetaRoute();
    if (pendingMeta && pendingMeta.key === route.key) return pendingMeta.promise;
    const request = { key: route.key };
    request.promise = fetchSessionMetaForRoute(force, route).finally(() => {
      if (pendingMeta === request) pendingMeta = null;
    });
    pendingMeta = request;
    return request.promise;
  }

  async function fetchSessionMetaForRoute(force, route) {
    const cid = route.cid;
    if (!cid) {
      if (sessionState.cascadeId) {
        if (sessionState.abortCtrl) sessionState.abortCtrl.abort();
        sessionState.metaRoute = "";
        sessionState.cascadeId = "";
        sessionState.loadedForCid = "";
        sessionState.status = "";
        sessionState.hasRunningTasks = false;
        sessionState.hasRunningSubagents = false;
        sessionState.turnOutline = [];
        sessionState.totalSteps = 0;
        sessionState.chapterGroups = [];
        sessionState.chaptersSig = "";
        sessionState.contextMeter = null;
        sessionState.suggestedResponses = [];
        sessionState.outlineOpen = false;
        sessionState.ctxPopoverOpen = false;
        syncConversationWidgets();
      }
      return;
    }
    const switched = route.key !== sessionState.metaRoute;
    if (switched) {
      sessionState.metaRoute = route.key;
      sessionState.cascadeId = cid;
      sessionState.loadedForCid = "";
      sessionState.status = "";
      sessionState.hasRunningTasks = false;
      sessionState.hasRunningSubagents = false;
      sessionState.turnOutline = [];
      sessionState.totalSteps = 0;
      sessionState.chapterGroups = [];
      sessionState.chaptersSig = "";
      if (sessionState.chaptersAbortCtrl) {
        try { sessionState.chaptersAbortCtrl.abort(); } catch (_) {}
        sessionState.chaptersAbortCtrl = null;
        sessionState.chaptersFetching = false;
      }
      sessionState.contextMeter = null;
      sessionState.suggestedResponses = [];
      sessionState.ctxPopoverOpen = false;
      sessionState.outlineOpen = false;
      sessionState.outlineFilter = "";
      sessionState.etag = "";
      sessionState.manualNavTurn = 0;
      sessionState.manualNavUntil = 0;
      sessionState.pinnedTurn = 0;
      sessionState.jumpSeq = (sessionState.jumpSeq || 0) + 1;
      if (typeof sessionState.activeReanchorCleanup === "function") {
        try { sessionState.activeReanchorCleanup(); } catch (_) {}
        sessionState.activeReanchorCleanup = null;
      }
      updateVisibleTurnFromDOM();
      syncConversationWidgets();
      if (sessionState.abortCtrl) {
        try { sessionState.abortCtrl.abort(); } catch (_) {}
        sessionState.abortCtrl = null;
        sessionState.fetching = false;
      }
    }
    if (sessionState.fetching && !switched) return;
    if (!force && !switched && Date.now() - sessionState.lastFetchedAt < 3500) return;

    const reqSeq = (sessionState.fetchSeq = (sessionState.fetchSeq || 0) + 1);
    const ctrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    sessionState.abortCtrl = ctrl;
    sessionState.fetching = true;
    try {
      const headers = {};
      if (!force && sessionState.etag) headers["If-None-Match"] = sessionState.etag;
      const metaFetchOpts = {
        credentials: "same-origin",
        headers: headers,
        signal: ctrl ? ctrl.signal : undefined
      };
      if (!force && !switched) {
        metaFetchOpts.priority = "low";
      }
      const nodeParam = route.node ? "&mgy_node=" + encodeURIComponent(route.node) : "";
      const res = await fetch(`/gateway/cascade/messages?cascadeId=${encodeURIComponent(cid)}&fields=meta${nodeParam}`, metaFetchOpts);
      if (sessionState.fetchSeq !== reqSeq || currentMetaRoute().key !== route.key) return;
      if (res.status === 304 && headers["If-None-Match"] && sessionState.loadedForCid === cid) {
        sessionState.loadedForCid = cid;
        sessionState.lastFetchedAt = Date.now();
        renderComposerContextButton();
        renderMainFloatingComposerPill();
        return true;
      }
      if (!res.ok) {
        if (getActiveCascadeId() === cid) {
          sessionState.loadedForCid = cid;
          renderComposerContextButton();
        }
        return;
      }
      const reportedNode = (res.headers.get("X-Mgy-Node") || "").trim();
      if (reportedNode && route.node && reportedNode !== route.node) return false;
      const et = res.headers.get("ETag") || "";
      const data = await res.json();
      if (sessionState.fetchSeq !== reqSeq || currentMetaRoute().key !== route.key) return;
      if (!data || data.error || data.ok === false || data.cascadeId !== cid ||
          (data.nodeId && route.node && data.nodeId !== route.node) ||
          (data.sourceNodeId && route.node && data.sourceNodeId !== route.node) ||
          (data.gatewayId && route.gw && data.gatewayId !== route.gw)) return false;
      sessionState.loadedForCid = cid;
      sessionState.etag = et;
      sessionState.lastFetchedAt = Date.now();
      sessionState.status = data.status || "";
      sessionState.hasRunningTasks = Boolean(data.hasRunningTasks);
      sessionState.hasRunningSubagents = Boolean(data.hasRunningSubagents);
      sessionState.title = data.title || "";
      sessionState.turnOutline = Array.isArray(data.turnOutline) ? data.turnOutline : [];
      sessionState.totalSteps = Number(data.totalSteps || 0);
      sessionState.contextMeter = data.contextMeter || null;
      sessionState.suggestedResponses = Array.isArray(data.suggestedResponses) ? data.suggestedResponses : [];
      updateVisibleTurnFromDOM();
      syncConversationWidgets();
      if (sessionState.outlineOpen) {
        fetchOutlineChapters(false);
        renderOutlinePopover();
      }
      if (sessionState.ctxPopoverOpen) {
        renderContextPopover();
      }
      return true;
    } catch (_) {
      return false;
    } finally {
      if (sessionState.fetchSeq === reqSeq) {
        sessionState.fetching = false;
        sessionState.abortCtrl = null;
      }
    }
  }

  // ---- Chat Viewport & Turn Scroll Tracking ----

  function findChatOverlayHost() {
    return document.querySelector("[data-autoscroll-overlay-host]");
  }

  function findChatScrollViewport(host) {
    const h = host || findChatOverlayHost();
    if (!h) return null;
    const byTestId = h.querySelector('[data-testid="autoscroll-viewport"]');
    if (byTestId) return byTestId;
    const stepList = h.querySelector("[data-step-list]");
    let el = stepList ? stepList.parentElement : null;
    while (el && el !== h) {
      const oy = getComputedStyle(el).overflowY;
      if (oy === "auto" || oy === "scroll" || el.scrollHeight > el.clientHeight + 20) {
        return el;
      }
      el = el.parentElement;
    }
    return null;
  }

  function parseStepIndex(el) {
    if (!el) return -1;
    const raw = el.getAttribute("data-step-index");
    if (raw === null || raw === "") return -1;
    const n = Number(raw);
    return Number.isFinite(n) && n >= 0 ? n : -1;
  }

  function resolveElementStepIndex(el) {
    const direct = parseStepIndex(el);
    if (direct >= 0) return direct;
    if (!el) return -1;
    const anc = el.closest ? el.closest("[data-step-index]") : null;
    const ancIdx = parseStepIndex(anc);
    if (ancIdx >= 0) return ancIdx;
    const desc = el.querySelector ? el.querySelector("[data-step-index]") : null;
    return parseStepIndex(desc);
  }

  function getDomUserMessages(host) {
    const h = host || findChatOverlayHost() || document;
    const all = h.querySelectorAll('[data-testid="user-message"]');
    const out = [];
    for (let i = 0; i < all.length; i++) {
      const el = all[i];
      // Skip inner [data-bubble-side="user"] bubble nested inside an outer [data-testid="user-message"] wrapper
      if (el.parentElement && el.parentElement.closest('[data-testid="user-message"]')) continue;
      out.push(el);
    }
    return out;
  }

  function mapStepToTurn(stepIdx, outline) {
    let best = outline[0].turnIndex || 1;
    for (let i = 0; i < outline.length; i++) {
      const s = outline[i].startStepIndex;
      const e = outline[i].endStepIndex;
      const tIdx = outline[i].turnIndex || (i + 1);
      if (s != null && stepIdx >= s) {
        best = tIdx;
        if (e != null && stepIdx <= e) {
          return tIdx;
        }
      }
    }
    return best;
  }

  let domMutationVersion = 0;
  let domTurnsCache = {
    host: null,
    outline: null,
    outlineLen: -1,
    totalHint: -1,
    version: -1,
    turns: null
  };

  function invalidateDomTurnsCache() {
    domMutationVersion++;
    domTurnsCache.host = null;
    domTurnsCache.outline = null;
    domTurnsCache.outlineLen = -1;
    domTurnsCache.totalHint = -1;
    domTurnsCache.version = -1;
    domTurnsCache.turns = null;
  }

  function collectDomTurns(host, outline, totalHint) {
    const h = host || findChatOverlayHost() || document;
    const outlineLen = outline ? outline.length : 0;
    const hint = totalHint || 0;
    if (
      domTurnsCache.turns &&
      domTurnsCache.version === domMutationVersion &&
      domTurnsCache.host === h &&
      domTurnsCache.outline === outline &&
      domTurnsCache.outlineLen === outlineLen &&
      domTurnsCache.totalHint === hint
    ) {
      const cached = domTurnsCache.turns;
      if (
        cached.length === 0 ||
        (cached[0].userEl && cached[0].userEl.isConnected && cached[cached.length - 1].userEl && cached[cached.length - 1].userEl.isConnected)
      ) {
        return cached;
      }
    }
    const vp = findChatScrollViewport(h);
    const domMsgs = getDomUserMessages(h);
    const out = [];
    if (!domMsgs.length) {
      domTurnsCache = { host: h, outline, outlineLen, totalHint: hint, version: domMutationVersion, turns: out };
      return out;
    }

    const ancestorCounts = new Map();
    for (let i = 0; i < domMsgs.length; i++) {
      let p = domMsgs[i].parentElement;
      let depth = 0;
      while (p && p !== h && p !== vp && depth < 6) {
        if (p.hasAttribute && p.hasAttribute("data-quotable-root")) break;
        ancestorCounts.set(p, (ancestorCounts.get(p) || 0) + 1);
        p = p.parentElement;
        depth++;
      }
    }

    const anchors = [];
    for (let i = 0; i < domMsgs.length; i++) {
      const userEl = domMsgs[i];
      let turnEl = userEl;
      let p = userEl.parentElement;
      let depth = 0;
      while (p && p !== h && p !== vp && depth < 6) {
        if (p.hasAttribute && p.hasAttribute("data-quotable-root")) break;
        if (ancestorCounts.get(p) !== 1) break;
        if (p.querySelector && p.querySelector('[data-testid="load-older-messages-button"]')) break;
        turnEl = p;
        p = p.parentElement;
        depth++;
      }

      let mappedTurn = 0;
      if (outline && outline.length > 0) {
        const directStep = resolveElementStepIndex(userEl);
        if (directStep >= 0) {
          mappedTurn = mapStepToTurn(directStep, outline);
        } else {
          const stepNodes = turnEl.querySelectorAll("[data-step-index]");
          for (let j = 0; j < stepNodes.length; j++) {
            const s = parseStepIndex(stepNodes[j]);
            if (s >= 0) {
              mappedTurn = mapStepToTurn(s, outline);
              break;
            }
          }
        }
      }
      if (mappedTurn > 0) {
        anchors.push({ idx: i, turnIndex: mappedTurn });
      }
      out.push({ idx: i, turnIndex: mappedTurn, anchored: mappedTurn > 0, userEl, turnEl });
    }

    const effectiveTotal = outline && outline.length > 0
      ? outline.length
      : Math.max(totalHint || 0, domMsgs.length);
    if (anchors.length > 0) {
      for (let i = 0; i < out.length; i++) {
        if (out[i].turnIndex > 0) continue;
        let prevA = null;
        let nextA = null;
        for (let k = 0; k < anchors.length; k++) {
          if (anchors[k].idx < i) prevA = anchors[k];
          else if (anchors[k].idx > i && !nextA) {
            nextA = anchors[k];
            break;
          }
        }
        let inferred = 1;
        if (prevA && nextA) {
          if (prevA.turnIndex >= nextA.turnIndex) {
            inferred = prevA.turnIndex;
          } else {
            const spanIdx = nextA.idx - prevA.idx;
            const spanTurn = nextA.turnIndex - prevA.turnIndex;
            inferred = prevA.turnIndex + Math.round(((i - prevA.idx) / spanIdx) * spanTurn);
            inferred = Math.max(prevA.turnIndex, Math.min(nextA.turnIndex, inferred));
          }
        } else if (prevA) {
          inferred = Math.min(effectiveTotal, prevA.turnIndex + (i - prevA.idx));
        } else if (nextA) {
          inferred = Math.max(1, nextA.turnIndex - (nextA.idx - i));
        }
        out[i].turnIndex = Math.max(1, Math.min(effectiveTotal, inferred));
      }
    } else {
      const offset = Math.max(0, effectiveTotal - out.length);
      for (let i = 0; i < out.length; i++) {
        out[i].turnIndex = Math.max(1, Math.min(effectiveTotal, offset + i + 1));
      }
    }

    domTurnsCache = { host: h, outline, outlineLen, totalHint: hint, version: domMutationVersion, turns: out };
    return out;
  }

  function findFirstLandingTurn(domTurns, minTop, maxTop, anchorTop) {
    const n = domTurns.length;
    if (n <= 8) {
      let landingBest = null;
      let landingDist = Infinity;
      for (let i = 0; i < n; i++) {
        const r = domTurns[i].userEl.getBoundingClientRect();
        if (r.height === 0 && r.width === 0) continue;
        if (r.top >= minTop && r.top <= maxTop) {
          const dist = Math.abs(r.top - anchorTop);
          if (dist < landingDist) {
            landingDist = dist;
            landingBest = domTurns[i];
          }
        }
      }
      return landingBest;
    }

    // Binary search for the first turn whose user bubble is at or below minTop
    let lo = 0;
    let hi = n - 1;
    let firstCand = n;
    let sawHiddenMid = false;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      const r = domTurns[mid].userEl.getBoundingClientRect();
      if (r.height === 0 && r.width === 0) {
        sawHiddenMid = true;
        break;
      }
      if (r.top >= minTop) {
        firstCand = mid;
        hi = mid - 1;
      } else {
        lo = mid + 1;
      }
    }
    if (sawHiddenMid) {
      let landingBest = null;
      let landingDist = Infinity;
      for (let i = 0; i < n; i++) {
        const r = domTurns[i].userEl.getBoundingClientRect();
        if (r.height === 0 && r.width === 0) continue;
        if (r.top >= minTop && r.top <= maxTop) {
          const dist = Math.abs(r.top - anchorTop);
          if (dist < landingDist) {
            landingDist = dist;
            landingBest = domTurns[i];
          }
        }
      }
      return landingBest;
    }

    let landingBest = null;
    let landingDist = Infinity;
    for (let i = Math.max(0, firstCand - 1); i < n; i++) {
      const r = domTurns[i].userEl.getBoundingClientRect();
      if (r.height === 0 && r.width === 0) continue;
      if (r.top < minTop) continue;
      if (r.top > maxTop) break;
      const dist = Math.abs(r.top - anchorTop);
      if (dist < landingDist) {
        landingDist = dist;
        landingBest = domTurns[i];
      }
    }
    return landingBest;
  }

  function findLastTurnAtOrAboveProbe(domTurns, probeY) {
    const n = domTurns.length;
    if (n <= 8) {
      let chosen = null;
      for (let i = 0; i < n; i++) {
        const tr = domTurns[i].turnEl.getBoundingClientRect();
        if (tr.height === 0 && tr.width === 0) continue;
        if (tr.top <= probeY) {
          chosen = domTurns[i];
        } else {
          break;
        }
      }
      return chosen;
    }

    let lo = 0;
    let hi = n - 1;
    let chosenIdx = -1;
    let sawHiddenMid = false;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      const tr = domTurns[mid].turnEl.getBoundingClientRect();
      if (tr.height === 0 && tr.width === 0) {
        sawHiddenMid = true;
        break;
      }
      if (tr.top <= probeY) {
        chosenIdx = mid;
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    }
    if (!sawHiddenMid) {
      return chosenIdx >= 0 ? domTurns[chosenIdx] : null;
    }
    let chosen = null;
    for (let i = 0; i < n; i++) {
      const tr = domTurns[i].turnEl.getBoundingClientRect();
      if (tr.height === 0 && tr.width === 0) continue;
      if (tr.top <= probeY) {
        chosen = domTurns[i];
      } else {
        break;
      }
    }
    return chosen;
  }

  function updateVisibleTurnFromDOM() {
    const host = findChatOverlayHost();
    if (!host) return;
    const vp = findChatScrollViewport(host);
    const outline = sessionState.turnOutline;
    const domTurns = collectDomTurns(host, outline, Math.max(outline.length, sessionState.totalTurns || 0));
    const total = outline.length > 0 ? outline.length : domTurns.length;
    sessionState.totalTurns = total;

    if (vp) {
      sessionState.atTop = vp.scrollTop <= 20;
      sessionState.atBottom = (vp.scrollHeight - vp.scrollTop - vp.clientHeight) <= 80;
    }

    if (!total) {
      sessionState.currentTurnIdx = 0;
      return;
    }

    // Hold explicit user turn-jump target while smooth scroll / lazy-load reanchor settles
    if (sessionState.manualNavTurn > 0 && Date.now() < sessionState.manualNavUntil) {
      sessionState.currentTurnIdx = Math.max(1, Math.min(total, sessionState.manualNavTurn));
      return;
    }

    const vpRect = vp ? vp.getBoundingClientRect() : host.getBoundingClientRect();

    // Respect user-pinned turn (e.g. clicking Prev on short bottom turns where atBottom stays true) while that bubble remains visible
    if (sessionState.pinnedTurn > 0 && domTurns.length > 0) {
      const pinned = domTurns.find((t) => t.turnIndex === sessionState.pinnedTurn);
      if (pinned && pinned.userEl && pinned.userEl.isConnected) {
        const pr = pinned.userEl.getBoundingClientRect();
        if (pr.top >= vpRect.top - 32 && pr.top <= vpRect.bottom - 24) {
          sessionState.currentTurnIdx = Math.max(1, Math.min(total, sessionState.pinnedTurn));
          return;
        }
      }
    }

    if (domTurns.length > 0) {
      const anchorTop = vpRect.top + 24;
      const probeY = vpRect.top + Math.min(140, vpRect.height * 0.28);

      // 1. If a user message bubble sits in the upper landing zone of the viewport, prefer the one closest to anchorTop
      const landingBest = findFirstLandingTurn(domTurns, vpRect.top - 24, probeY, anchorTop);
      if (landingBest) {
        sessionState.currentTurnIdx = Math.max(1, Math.min(total, landingBest.turnIndex));
        return;
      }

      // 2. When naturally scrolled all the way to the bottom (not pinned to an earlier short turn), show latest turn
      if (sessionState.atBottom && !sessionState.pinnedTurn) {
        sessionState.currentTurnIdx = total;
        return;
      }

      // 3. Otherwise select the last turn whose top has passed the upper probe line (reading inside a long turn)
      const chosen = findLastTurnAtOrAboveProbe(domTurns, probeY);
      if (chosen) {
        sessionState.currentTurnIdx = Math.max(1, Math.min(total, chosen.turnIndex));
        return;
      }
      sessionState.currentTurnIdx = Math.max(1, Math.min(total, domTurns[0].turnIndex));
      return;
    }

    if (sessionState.atBottom) {
      sessionState.currentTurnIdx = total;
      return;
    }

    // Fallback when no user-message nodes are rendered yet
    if (outline.length > 0) {
      const probeY = vpRect.top + Math.min(200, vpRect.height * 0.32);
      const stepEls = host.querySelectorAll("[data-step-index]");
      let bestStep = -1;
      let firstVisibleStep = -1;
      for (let i = 0; i < stepEls.length; i++) {
        const el = stepEls[i];
        const sIdx = parseStepIndex(el);
        if (sIdx < 0) continue;
        const r = el.getBoundingClientRect();
        if (r.height === 0 && r.width === 0) continue;
        if (r.bottom >= vpRect.top && firstVisibleStep < 0) {
          firstVisibleStep = sIdx;
        }
        if (r.top <= probeY && r.bottom >= vpRect.top - 2000) {
          if (sIdx >= bestStep) bestStep = sIdx;
        }
      }
      const chosenStep = bestStep >= 0 ? bestStep : firstVisibleStep;
      if (chosenStep >= 0) {
        sessionState.currentTurnIdx = mapStepToTurn(chosenStep, outline);
        return;
      }
    }

    sessionState.currentTurnIdx = total;
  }

  let activeJumpHighlightEl = null;
  let activeJumpHighlightFadeTimer = null;
  let activeJumpHighlightClearTimer = null;

  function clearJumpHighlight(el) {
    const target = el || activeJumpHighlightEl;
    if (activeJumpHighlightFadeTimer) {
      clearTimeout(activeJumpHighlightFadeTimer);
      activeJumpHighlightFadeTimer = null;
    }
    if (activeJumpHighlightClearTimer) {
      clearTimeout(activeJumpHighlightClearTimer);
      activeJumpHighlightClearTimer = null;
    }
    if (target && target.classList) {
      target.classList.remove("mgy-turn-jump-highlight", "is-fading");
    }
    if (!el || target === activeJumpHighlightEl) {
      activeJumpHighlightEl = null;
    }
  }

  function highlightTurnElement(targetEl) {
    if (!targetEl || !targetEl.isConnected) return;
    ensureStyles();
    ensureCornerRadiusVars();
    clearJumpHighlight();
    activeJumpHighlightEl = targetEl;
    targetEl.classList.remove("is-fading");
    targetEl.classList.add("mgy-turn-jump-highlight");
    activeJumpHighlightFadeTimer = setTimeout(() => {
      activeJumpHighlightFadeTimer = null;
      if (activeJumpHighlightEl === targetEl && targetEl.isConnected) {
        targetEl.classList.add("is-fading");
      }
    }, 900);
    activeJumpHighlightClearTimer = setTimeout(() => {
      activeJumpHighlightClearTimer = null;
      if (activeJumpHighlightEl === targetEl) {
        clearJumpHighlight(targetEl);
      }
    }, 1220);
  }

  function cancelActiveJumpReanchor() {
    if (typeof sessionState.activeReanchorCleanup === "function") {
      try { sessionState.activeReanchorCleanup(); } catch (_) {}
      sessionState.activeReanchorCleanup = null;
    }
  }

  async function jumpToTurn(turnNumber) {
    const host = findChatOverlayHost();
    if (!host) return;
    const vp = findChatScrollViewport(host);
    const outline = sessionState.turnOutline;
    const initialTurns = collectDomTurns(host, outline, Math.max(outline.length, sessionState.totalTurns || 0));
    const total = outline.length > 0 ? outline.length : Math.max(sessionState.totalTurns || 0, initialTurns.length, turnNumber || 1);
    sessionState.totalTurns = total;
    const clampedTurn = Math.max(1, Math.min(total, turnNumber));

    cancelActiveJumpReanchor();
    const mySeq = (sessionState.jumpSeq = (sessionState.jumpSeq || 0) + 1);
    sessionState.manualNavTurn = clampedTurn;
    sessionState.manualNavUntil = Date.now() + 950;
    sessionState.pinnedTurn = clampedTurn;
    sessionState.currentTurnIdx = clampedTurn;
    renderTitlebarTurnNav();

    const targetOutline = outline.find((t) => t.turnIndex === clampedTurn) || outline[clampedTurn - 1];
    const targetStep = targetOutline && targetOutline.startStepIndex != null ? targetOutline.startStepIndex : null;
    const targetEndStep = targetOutline && targetOutline.endStepIndex != null ? targetOutline.endStepIndex : targetStep;

    const tryFindTargetEl = () => {
      invalidateDomTurnsCache();
      const domTurns = collectDomTurns(host, outline, total);
      const matched = domTurns.find((t) => t.turnIndex === clampedTurn);
      if (matched && matched.userEl && matched.userEl.isConnected) {
        return { el: matched.userEl, domTurns };
      }
      if (targetStep != null) {
        const exactUser = host.querySelector(`[data-testid="user-message"][data-step-index="${targetStep}"]`);
        if (exactUser) return { el: exactUser, domTurns };
        const exactAny = host.querySelector(`[data-step-index="${targetStep}"]`);
        if (exactAny) return { el: exactAny, domTurns };
        if (targetEndStep != null) {
          const allSteps = host.querySelectorAll("[data-step-index]");
          for (let i = 0; i < allSteps.length; i++) {
            const s = parseStepIndex(allSteps[i]);
            if (s >= targetStep && s <= targetEndStep) return { el: allSteps[i], domTurns };
          }
        }
      }
      return { el: null, domTurns };
    };

    let found = tryFindTargetEl();
    let el = found.el;
    let loadedOlderPages = false;

    // Only trigger older-message loading if the requested turn is genuinely earlier than the oldest rendered DOM turn
    if (!el && vp) {
      const earliestRendered = found.domTurns.length ? found.domTurns[0].turnIndex : (total + 1);
      if (clampedTurn >= total) {
        vp.scrollTo({ top: Math.max(0, vp.scrollHeight - vp.clientHeight), behavior: "smooth" });
        return;
      }
      if (clampedTurn < earliestRendered) {
        let stagnantRounds = 0;
        for (let attempt = 0; attempt < 30 && !el; attempt++) {
          if (sessionState.jumpSeq !== mySeq) return;
          sessionState.manualNavUntil = Date.now() + 1200;
          const prevCount = found.domTurns.length;
          const prevEarliest = found.domTurns.length ? found.domTurns[0].turnIndex : earliestRendered;
          const loadBtn = host.querySelector('[data-testid="load-older-messages-button"], [data-testid="load-more-status-pill"] button');
          if (loadBtn) {
            if (!loadBtn.disabled) loadBtn.click();
          } else if (vp.scrollTop > 4) {
            vp.scrollTop = 0;
            vp.dispatchEvent(new Event("scroll"));
          } else {
            break;
          }

          let progressed = false;
          const waitStart = Date.now();
          while (Date.now() - waitStart < 1200) {
            await new Promise((r) => setTimeout(r, 80));
            if (sessionState.jumpSeq !== mySeq) return;
            found = tryFindTargetEl();
            if (found.el) {
              el = found.el;
              progressed = true;
              loadedOlderPages = true;
              break;
            }
            const curEarliest = found.domTurns.length ? found.domTurns[0].turnIndex : prevEarliest;
            if (found.domTurns.length > prevCount || curEarliest < prevEarliest) {
              progressed = true;
              loadedOlderPages = true;
              break;
            }
          }
          if (el) break;
          if (!progressed) {
            stagnantRounds++;
            if (stagnantRounds >= 2) break;
          } else {
            stagnantRounds = 0;
          }
        }
      }
    }

    if (sessionState.jumpSeq !== mySeq) return;
    if (!el || !el.isConnected) return;

    const TOP_PAD = 24;
    const computeDesiredTop = (targetEl) => {
      if (!vp || !targetEl || !targetEl.isConnected) return 0;
      const vpRect = vp.getBoundingClientRect();
      const elRect = targetEl.getBoundingClientRect();
      const maxTop = Math.max(0, vp.scrollHeight - vp.clientHeight);
      const raw = vp.scrollTop + (elRect.top - vpRect.top) - TOP_PAD;
      return Math.max(0, Math.min(maxTop, raw));
    };

    const highlightEl = (targetEl) => {
      highlightTurnElement(targetEl);
    };

    if (vp) {
      sessionState.manualNavUntil = Date.now() + 1200;
      let lastScrollHeight = vp.scrollHeight;
      let targetRef = el;
      const initialTop = computeDesiredTop(targetRef);
      const jumpDist = Math.abs(initialTop - vp.scrollTop);
      const useInstant = loadedOlderPages || jumpDist > vp.clientHeight * 3.5;
      vp.scrollTo({ top: initialTop, behavior: useInstant ? "instant" : "smooth" });
      highlightEl(targetRef);

      // Guard against Antigravity lazy-loading older turns mid-scroll (which spikes scrollHeight and shifts the target down)
      const reanchorIfShifted = (forceCorrect) => {
        if (sessionState.jumpSeq !== mySeq) return;
        if (!targetRef || !targetRef.isConnected) {
          const refound = tryFindTargetEl().el;
          if (!refound || !refound.isConnected) return;
          targetRef = refound;
        }
        const curSh = vp.scrollHeight;
        const heightChanged = Math.abs(curSh - lastScrollHeight) > 30;
        if (heightChanged) {
          lastScrollHeight = curSh;
        }
        if (heightChanged || forceCorrect) {
          const vpRect = vp.getBoundingClientRect();
          const elRect = targetRef.getBoundingClientRect();
          const curOffset = elRect.top - vpRect.top;
          const maxTop = Math.max(0, curSh - vp.clientHeight);
          const desired = computeDesiredTop(targetRef);
          const canMove = Math.abs(desired - vp.scrollTop) > 12 && (desired > 0 || vp.scrollTop > 0) && (desired < maxTop || vp.scrollTop < maxTop);
          if ((heightChanged && Math.abs(curOffset - TOP_PAD) > 12) || (forceCorrect && Math.abs(curOffset - TOP_PAD) > 28 && canMove)) {
            sessionState.manualNavUntil = Math.max(sessionState.manualNavUntil, Date.now() + 450);
            vp.scrollTo({ top: desired, behavior: "instant" });
          }
        }
      };

      let ro = null;
      const quotableRoot = host.querySelector('[data-quotable-root="true"]');
      const watchNode = vp.firstElementChild || vp;
      if (typeof ResizeObserver === "function") {
        ro = new ResizeObserver(() => reanchorIfShifted(false));
        try { if (watchNode) ro.observe(watchNode); } catch (_) {}
        try { if (quotableRoot && quotableRoot !== watchNode) ro.observe(quotableRoot); } catch (_) {}
      }
      const t1 = setTimeout(() => {
        reanchorIfShifted(true);
        if (sessionState.jumpSeq === mySeq) {
          updateVisibleTurnFromDOM();
          renderTitlebarTurnNav();
          if (sessionState.outlineOpen) renderOutlinePopover();
        }
      }, 480);
      const t2 = setTimeout(() => {
        reanchorIfShifted(true);
        cancelActiveJumpReanchor();
        if (sessionState.jumpSeq === mySeq) {
          updateVisibleTurnFromDOM();
          renderTitlebarTurnNav();
          if (sessionState.outlineOpen) renderOutlinePopover();
        }
      }, 1050);

      sessionState.activeReanchorCleanup = () => {
        if (ro) {
          try { ro.disconnect(); } catch (_) {}
          ro = null;
        }
        clearTimeout(t1);
        clearTimeout(t2);
      };
    } else {
      el.scrollIntoView({ behavior: "smooth", block: "start" });
      highlightEl(el);
    }
  }

  function jumpToTop() {
    const host = findChatOverlayHost();
    const domTurns = host ? collectDomTurns(host, sessionState.turnOutline, sessionState.totalTurns || 0) : [];
    const firstTurnLoaded = domTurns.some((t) => t.turnIndex === 1);
    if (sessionState.totalTurns > 1 && !firstTurnLoaded) {
      jumpToTurn(1);
      return;
    }
    cancelActiveJumpReanchor();
    const mySeq = (sessionState.jumpSeq = (sessionState.jumpSeq || 0) + 1);
    sessionState.manualNavTurn = 1;
    sessionState.manualNavUntil = Date.now() + 750;
    sessionState.pinnedTurn = 1;
    sessionState.currentTurnIdx = 1;
    renderTitlebarTurnNav();
    const vp = findChatScrollViewport(host);
    if (vp) {
      const useInstant = vp.scrollTop > vp.clientHeight * 3.5;
      vp.scrollTo({ top: 0, behavior: useInstant ? "instant" : "smooth" });
      setTimeout(() => {
        if (sessionState.jumpSeq !== mySeq) return;
        updateVisibleTurnFromDOM();
        renderTitlebarTurnNav();
      }, useInstant ? 160 : 480);
    }
  }

  function jumpToBottom() {
    cancelActiveJumpReanchor();
    const mySeq = (sessionState.jumpSeq = (sessionState.jumpSeq || 0) + 1);
    const total = sessionState.totalTurns || 1;
    sessionState.manualNavTurn = total;
    sessionState.manualNavUntil = Date.now() + 850;
    sessionState.pinnedTurn = 0;
    sessionState.currentTurnIdx = total;
    renderTitlebarTurnNav();
    const vp = findChatScrollViewport();
    if (vp) {
      const targetTop = Math.max(0, vp.scrollHeight - vp.clientHeight);
      const useInstant = Math.abs(targetTop - vp.scrollTop) > vp.clientHeight * 3.5;
      vp.scrollTo({ top: targetTop, behavior: useInstant ? "instant" : "smooth" });
      setTimeout(() => {
        if (sessionState.jumpSeq !== mySeq) return;
        const maxNow = Math.max(0, vp.scrollHeight - vp.clientHeight);
        if (maxNow - vp.scrollTop > 36) {
          vp.scrollTo({ top: maxNow, behavior: "instant" });
        }
        updateVisibleTurnFromDOM();
        renderTitlebarTurnNav();
      }, useInstant ? 160 : 520);
    }
  }

  // ---- Feature 1: Native Titlebar Turn Navigator + Dropdown Outline ----

  let boundViewport = null;
  let boundViewportCleanup = null;
  let vpScrollRaf = false;

  function ensureScrollListener() {
    const vp = findChatScrollViewport();
    if (vp && vp !== boundViewport) {
      if (typeof boundViewportCleanup === "function") {
        try { boundViewportCleanup(); } catch (_) {}
        boundViewportCleanup = null;
      }
      boundViewport = vp;
      const clearManualNav = () => {
        cancelActiveJumpReanchor();
        sessionState.jumpSeq = (sessionState.jumpSeq || 0) + 1;
        sessionState.manualNavTurn = 0;
        sessionState.manualNavUntil = 0;
        sessionState.pinnedTurn = 0;
      };
      const onScroll = () => {
        if (vpScrollRaf) return;
        vpScrollRaf = true;
        requestAnimationFrame(() => {
          vpScrollRaf = false;
          const prevCur = sessionState.currentTurnIdx;
          const prevTotal = sessionState.totalTurns;
          const prevAtTop = sessionState.atTop;
          const prevAtBottom = sessionState.atBottom;
          updateVisibleTurnFromDOM();
          if (
            sessionState.currentTurnIdx !== prevCur ||
            sessionState.totalTurns !== prevTotal ||
            sessionState.atTop !== prevAtTop ||
            sessionState.atBottom !== prevAtBottom ||
            !document.getElementById("mgy-titlebar-turn-group")
          ) {
            renderTitlebarTurnNav();
          }
        });
      };
      vp.addEventListener("wheel", clearManualNav, { passive: true });
      vp.addEventListener("touchmove", clearManualNav, { passive: true });
      vp.addEventListener("pointerdown", clearManualNav, { passive: true });
      vp.addEventListener("scroll", onScroll, { passive: true });
      boundViewportCleanup = () => {
        vp.removeEventListener("wheel", clearManualNav);
        vp.removeEventListener("touchmove", clearManualNav);
        vp.removeEventListener("pointerdown", clearManualNav);
        vp.removeEventListener("scroll", onScroll);
      };
    }
  }

  function isInsideAuxPaneNode(el) {
    let cur = el;
    while (cur && cur.nodeType === 1) {
      const id = String((cur.getAttribute && cur.getAttribute("id")) || cur.id || "").toLowerCase();
      const cls = typeof cur.className === "string" ? cur.className.toLowerCase() : "";
      const tid = String((cur.getAttribute && cur.getAttribute("data-testid")) || "").toLowerCase();
      const pane = String((cur.getAttribute && cur.getAttribute("data-pane")) || "").toLowerCase();
      // Main conversation lives inside the outer split container [data-testid="aux-pane-split"];
      // reaching [data-testid="conversation-view"] confirms this is the primary chat pane.
      if (tid === "conversation-view") {
        return false;
      }
      if (tid === "aux-pane-split" || id === "aux-pane-split") {
        cur = cur.parentElement;
        continue;
      }
      if (
        cur.hasAttribute("data-side-panel-body") ||
        id.indexOf("aux-pane") !== -1 ||
        cls.indexOf("aux-pane") !== -1 ||
        tid.indexOf("aux-pane") !== -1 ||
        pane.indexOf("aux") !== -1
      ) {
        return true;
      }
      cur = cur.parentElement;
    }
    return false;
  }

  function findComposerContextBarHost() {
    // 1. Primary: conversation context bar mounted at the top of the main .surface-composer
    const ctxBars = document.querySelectorAll('#mgy-convo-context-bar, [data-mgy-context-bar="1"]');
    for (let i = 0; i < ctxBars.length; i++) {
      const bar = ctxBars[i];
      if (!bar || !bar.isConnected || isInsideAuxPaneNode(bar)) continue;
      if (bar.closest(".surface-composer")) return bar;
    }

    // 2. Fallback: native context toolbar sitting above .surface-composer-card inside main composer
    const composers = document.querySelectorAll(".surface-composer:not(.agy-floating-composer-pill)");
    for (let i = 0; i < composers.length; i++) {
      const comp = composers[i];
      if (!comp || !comp.isConnected || isInsideAuxPaneNode(comp)) continue;
      const card = comp.querySelector(".surface-composer-card");
      if (!card) continue;
      const nativeTb = comp.querySelector('[data-testid="input-box-bottom-toolbar"]');
      if (nativeTb && !card.contains(nativeTb)) {
        return nativeTb;
      }
    }
    return null;
  }

  function renderTitlebarTurnNav() {
    ensureStyles();
    ensureScrollListener();

    // Clean up any legacy overlay elements if present
    const legacyHud = document.getElementById("mgy-chat-top-hud");
    if (legacyHud) legacyHud.remove();
    const legacyStep = document.getElementById("mgy-jump-stepper");
    if (legacyStep) legacyStep.remove();

    const host = findComposerContextBarHost();
    const cid = getActiveCascadeId();

    // Deduplicate any stray turn groups outside the active host
    const allGroups = document.querySelectorAll("#mgy-titlebar-turn-group");
    let group = (host && host.querySelector("#mgy-titlebar-turn-group")) || allGroups[0] || null;
    for (let i = 0; i < allGroups.length; i++) {
      if (allGroups[i] !== group) {
        allGroups[i].remove();
      }
    }

    if (!host) {
      if (group) {
        group.style.display = "none";
        if (!group.closest || !group.closest(".surface-composer")) {
          group.remove();
        }
      }
      return;
    }

    if (!group) {
      group = document.createElement("div");
      group.id = "mgy-titlebar-turn-group";
      group.className = "no-focus-agent-input";
      group.setAttribute("data-mgy-ai-ui", "1");
      group.addEventListener("pointerdown", (ev) => {
        ev.stopPropagation();
      });

      const prevBtn = document.createElement("button");
      prevBtn.type = "button";
      prevBtn.id = "mgy-tb-prev";
      prevBtn.className = "mgy-tb-btn icon-only";
      prevBtn.setAttribute("data-mgy-tip", T.prevTurn);
      prevBtn.setAttribute("aria-label", T.prevTurn);
      prevBtn.innerHTML = ICONS.up;
      prevBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (prevBtn.disabled || sessionState.totalTurns <= 1) return;
        const cur = Math.max(1, Math.min(sessionState.totalTurns || 1, sessionState.currentTurnIdx || sessionState.totalTurns || 1));
        if (cur > 1) jumpToTurn(cur - 1);
        else jumpToTop();
      });

      const outlineBtn = document.createElement("button");
      outlineBtn.type = "button";
      outlineBtn.id = "mgy-tb-outline";
      outlineBtn.className = "mgy-tb-btn";
      outlineBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        sessionState.outlineOpen = !sessionState.outlineOpen;
        if (sessionState.outlineOpen) {
          sessionState.ctxPopoverOpen = false;
          fetchActiveSessionMeta(true);
        }
        renderTitlebarTurnNav();
        renderOutlinePopover();
        renderContextPopover();
      });

      const nextBtn = document.createElement("button");
      nextBtn.type = "button";
      nextBtn.id = "mgy-tb-next";
      nextBtn.className = "mgy-tb-btn icon-only";
      nextBtn.setAttribute("data-mgy-tip", T.nextTurn);
      nextBtn.setAttribute("aria-label", T.nextTurn);
      nextBtn.innerHTML = ICONS.down;
      nextBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (nextBtn.disabled || sessionState.totalTurns <= 1) return;
        const total = sessionState.totalTurns || 1;
        const cur = Math.max(1, Math.min(total, sessionState.currentTurnIdx || total));
        if (cur < total) jumpToTurn(cur + 1);
      });

      group.appendChild(prevBtn);
      group.appendChild(outlineBtn);
      group.appendChild(nextBtn);
    } else {
      if (!group.classList.contains("no-focus-agent-input")) {
        group.classList.add("no-focus-agent-input");
      }
      const staleSep = group.querySelector(".mgy-tb-sep");
      if (staleSep) staleSep.remove();
    }

    if (group.parentElement !== host || host.lastElementChild !== group) {
      host.appendChild(group);
    }

    if (!cid) {
      group.style.display = "none";
      group.dataset.navSig = "";
      return;
    }

    const total = sessionState.totalTurns || 0;
    const hasTurns = total > 0;
    group.style.display = "inline-flex";
    const cur = hasTurns
      ? Math.max(1, Math.min(total, sessionState.currentTurnIdx || total))
      : 0;
    const navSig = `${cur}:${total}:${sessionState.atTop ? 1 : 0}:${sessionState.atBottom ? 1 : 0}:${sessionState.outlineOpen ? 1 : 0}`;
    if (group.dataset.navSig === navSig) return;
    group.dataset.navSig = navSig;

    const prevBtn = group.querySelector("#mgy-tb-prev");
    const outlineBtn = group.querySelector("#mgy-tb-outline");
    const nextBtn = group.querySelector("#mgy-tb-next");
    const singleTurn = sessionState.totalTurns <= 1;

    if (prevBtn) {
      prevBtn.style.display = "inline-flex";
      prevBtn.disabled = singleTurn || (cur <= 1 && sessionState.atTop);
    }
    if (outlineBtn) {
      outlineBtn.style.display = hasTurns ? "" : "none";
      outlineBtn.classList.toggle("active", !!sessionState.outlineOpen);
      if (hasTurns) {
        const tipText = T.turnTip(cur, total);
        outlineBtn.setAttribute("data-mgy-tip", tipText);
        outlineBtn.setAttribute("aria-label", tipText);
        outlineBtn.innerHTML = `${ICONS.toc}<span class="mgy-tb-label-full">${esc(T.turnFmt(cur, total))}</span><span class="mgy-tb-label-compact">${esc(`${cur}/${total}`)}</span>`;
      }
    }
    if (nextBtn) {
      const onLast = !hasTurns || cur >= total;
      nextBtn.style.display = "inline-flex";
      nextBtn.disabled = singleTurn || onLast;
      nextBtn.innerHTML = ICONS.down;
    }
  }

  function ensureBodyPopover(id) {
    let el = document.getElementById(id);
    if (!el) {
      el = document.createElement("div");
      el.id = id;
      el.className = "mgy-native-popover";
      el.setAttribute("data-mgy-ai-ui", "1");
      el.addEventListener("click", (ev) => ev.stopPropagation());
      document.body.appendChild(el);
    } else if (el.parentElement !== document.body) {
      document.body.appendChild(el);
    }
    return el;
  }

  function computeOutlineChapterRanges(turns, totalSteps) {
    if (!Array.isArray(turns) || turns.length < 2) return [];
    const groupSize = turns.length <= 6 ? 2 : (turns.length <= 16 ? 3 : Math.ceil(turns.length / 8));
    const ranges = [];
    for (let i = 0; i < turns.length; i += groupSize) {
      const first = turns[i];
      const lastIdx = Math.min(turns.length - 1, i + groupSize - 1);
      const last = turns[lastIdx];
      const start = Math.max(0, Number(first.startStepIndex || 0));
      let end = 0;
      if (lastIdx + 1 < turns.length) {
        end = Number(turns[lastIdx + 1].startStepIndex || 0);
      }
      if (end <= start) {
        const lastEnd = Number(last.endStepIndex || last.startStepIndex || start) + 1;
        end = Math.max(totalSteps || 0, lastEnd);
      }
      if (end > start) {
        ranges.push({ startStepIndex: start, endStepIndexExclusive: end });
      }
      if (ranges.length >= 16) break;
    }
    return ranges;
  }

  async function fetchOutlineChapters(force) {
    const cid = sessionState.cascadeId;
    const turns = sessionState.turnOutline;
    if (!cid || !Array.isArray(turns) || turns.length < 2) return;
    const aiPrefs = (typeof window.__MGY_GET_AI_PREFS__ === "function" ? window.__MGY_GET_AI_PREFS__() : null) || {};
    const targetLang = (typeof window.__MGY_GET_AI_TARGET_LANG__ === "function" ? window.__MGY_GET_AI_TARGET_LANG__() : "") || "";
    const sig = `${cid}:${sessionState.totalSteps}:${turns.length}:${targetLang}:${aiPrefs.chapterTitleTranslateEnabled ? 1 : 0}`;
    if (!force && sessionState.chaptersSig === sig) return;
    if (sessionState.chaptersFetching && !force) return;
    const ranges = computeOutlineChapterRanges(turns, sessionState.totalSteps);
    if (!ranges.length) return;
    if (sessionState.chaptersAbortCtrl) {
      try { sessionState.chaptersAbortCtrl.abort(); } catch (_) {}
    }
    const ctrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    sessionState.chaptersAbortCtrl = ctrl;
    sessionState.chaptersFetching = true;
    sessionState.chaptersSig = sig;
    try {
      const payload = { cascadeId: cid, ranges };
      if (targetLang) payload.targetLang = targetLang;
      const res = await fetch("/gateway/cascade/chapters", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
        signal: ctrl ? ctrl.signal : undefined
      });
      if (!res.ok || sessionState.cascadeId !== cid) return;
      const data = await res.json();
      if (sessionState.cascadeId !== cid || sessionState.chaptersSig !== sig) return;
      sessionState.chapterGroups = Array.isArray(data && data.chapters) ? data.chapters.filter((c) => c && c.title) : [];
      if (sessionState.outlineOpen) {
        renderOutlinePopover();
      }
    } catch (_) {
      if (sessionState.chaptersSig === sig && !sessionState.chapterGroups.length) {
        sessionState.chaptersSig = "";
      }
    } finally {
      if (sessionState.chaptersAbortCtrl === ctrl) {
        sessionState.chaptersAbortCtrl = null;
        sessionState.chaptersFetching = false;
      }
    }
  }

  window.addEventListener("mgy-ai-prefs-updated", () => {
    sessionState.chaptersSig = "";
    sessionState.chapterGroups = [];
    sessionState.etag = "";
    if (sessionState.outlineOpen) {
      fetchOutlineChapters(true);
    }
    if (sessionState.cascadeId) {
      fetchActiveSessionMeta(true);
    }
  });

  function renderOutlinePopover() {
    ensureStyles();
    ensureCornerRadiusVars();
    const pop = ensureBodyPopover("mgy-outline-popover");
    const anchor = document.getElementById("mgy-tb-outline");

    if (!sessionState.outlineOpen || !anchor || !anchor.isConnected || window.getComputedStyle(anchor).display === "none") {
      pop.classList.remove("is-open");
      return;
    }

    const wasOpen = pop.classList.contains("is-open");

    const r = anchor.getBoundingClientRect();
    const composerEl = anchor.closest && anchor.closest(".surface-composer");
    const composerRect = composerEl ? composerEl.getBoundingClientRect() : null;
    const topEdge = composerRect ? composerRect.top : r.top;
    const topSafeMargin = 54;
    const spaceAbove = Math.floor(topEdge - topSafeMargin - 8);
    const spaceBelow = Math.floor(window.innerHeight - r.bottom - 18);
    const openUpward = spaceAbove >= 220 || spaceAbove >= spaceBelow;
    const maxH = Math.max(220, openUpward ? spaceAbove : spaceBelow);

    let turns = sessionState.turnOutline.slice();
    if (!turns.length) {
      const domMsgs = getDomUserMessages();
      turns = domMsgs.map((el, i) => ({
        turnIndex: i + 1,
        startStepIndex: Number(el.getAttribute("data-step-index") || i),
        promptSummary: (el.textContent || "").replace(/^You said\s*/i, "").trim().slice(0, 100)
      }));
    }

    // Build header + search input ONCE so CJK IME composition & input focus never break
    if (!pop.querySelector("[data-ol-list]")) {
      pop.innerHTML = `
        <div style="padding:8px;border-bottom:1px solid var(--mgy-line);display:flex;flex-direction:column;gap:8px;flex-shrink:0;">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="font-weight:600;font-size:var(--mgy-fs-base);color:var(--mgy-ink);letter-spacing:-0.01em;">${esc(T.outlineTitle)} <span data-ol-count style="color:var(--mgy-ink-3);font-weight:400;"></span></span>
            <div style="display:inline-flex;align-items:center;gap:8px;">
              <button data-ol-top type="button" class="mgy-ghost-sm">${ICONS.toTop}<span>${esc(T.jumpTop)}</span></button>
              <button data-ol-bot type="button" class="mgy-ghost-sm">${ICONS.toBottom}<span>${esc(T.jumpBottom)}</span></button>
            </div>
          </div>
          <div style="position:relative;display:flex;align-items:center;">
            <span style="position:absolute;left:9px;display:inline-flex;color:var(--mgy-ink-3);pointer-events:none;">${ICONS.search}</span>
            <input data-ol-filter type="text" class="mgy-ol-filter-input" placeholder="${esc(T.filterPh)}" />
          </div>
        </div>
        <div data-ol-list style="flex:1 1 auto;min-height:0;overflow-y:auto;overscroll-behavior:contain;padding:8px;display:flex;flex-direction:column;gap:8px;"></div>
      `;
      pop.querySelector("[data-ol-top]").addEventListener("click", () => {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        jumpToTop();
      });
      pop.querySelector("[data-ol-bot]").addEventListener("click", () => {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        jumpToBottom();
      });
      const filterInp = pop.querySelector("[data-ol-filter]");
      filterInp.value = sessionState.outlineFilter || "";
      filterInp.addEventListener("input", () => {
        sessionState.outlineFilter = filterInp.value;
        renderOutlinePopover();
      });
      filterInp.addEventListener("keydown", (ev) => {
        if (ev.key === "Escape") {
          sessionState.outlineOpen = false;
          renderTitlebarTurnNav();
          renderOutlinePopover();
          return;
        }
        ev.stopPropagation();
      });
    }

    const countEl = pop.querySelector("[data-ol-count]");
    if (countEl) countEl.textContent = `(${turns.length})`;
    const filterInp = pop.querySelector("[data-ol-filter]");
    if (filterInp && document.activeElement !== filterInp && filterInp.value !== (sessionState.outlineFilter || "")) {
      filterInp.value = sessionState.outlineFilter || "";
    }

    if (sessionState.turnOutline.length >= 2) {
      fetchOutlineChapters(false);
    }

    const q = (sessionState.outlineFilter || "").trim().toLowerCase();
    const qNum = q.replace(/^#/, "");
    const chapters = Array.isArray(sessionState.chapterGroups) ? sessionState.chapterGroups : [];
    const findChapterForTurn = (t) => {
      if (!chapters.length) return null;
      const s = Number(t.startStepIndex || 0);
      for (let i = 0; i < chapters.length; i++) {
        const ch = chapters[i];
        if (s >= Number(ch.startStepIndex || 0) && s < Number(ch.endStepIndexExclusive || 0)) {
          return ch;
        }
      }
      return null;
    };
    const filtered = q
      ? turns.filter((t) => {
          const ch = findChapterForTurn(t);
          return (
            String(t.promptSummary || "").toLowerCase().includes(q) ||
            String(t.turnIndex) === qNum ||
            (ch && String(ch.title || "").toLowerCase().includes(q))
          );
        })
      : turns;

    let listHtml = "";
    if (!filtered.length) {
      listHtml = `<div style="color:var(--mgy-ink-3);font-size:var(--mgy-fs-sm);padding:18px;text-align:center;">${esc(T.noTurns)}</div>`;
    } else if (chapters.length > 0) {
      let lastChapKey = "";
      const parts = [];
      for (let i = 0; i < filtered.length; i++) {
        const t = filtered[i];
        const ch = findChapterForTurn(t);
        const chapKey = ch ? `${ch.startStepIndex}:${ch.endStepIndexExclusive}` : "";
        if (ch && chapKey !== lastChapKey) {
          lastChapKey = chapKey;
          parts.push(
            `<div class="mgy-outline-chapter-hdr" style="font-size:11px;font-weight:600;color:var(--mgy-ink-3);padding:${parts.length ? "8px" : "2px"} 6px 2px;letter-spacing:0.01em;display:flex;align-items:center;gap:6px;">` +
            `<span style="width:5px;height:5px;border-radius:999px;background:var(--mgy-accent,#0f766e);opacity:0.7;flex-shrink:0;"></span>` +
            `<span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(ch.title)}</span></div>`
          );
        }
        parts.push(renderTurnRowHtml(t));
      }
      listHtml = parts.join("");
    } else {
      listHtml = filtered.map(renderTurnRowHtml).join("");
    }

    const listEl = pop.querySelector("[data-ol-list]");
    const prevScroll = listEl ? listEl.scrollTop : 0;
    if (listEl) {
      listEl.innerHTML = listHtml;
      listEl.scrollTop = prevScroll;
      listEl.querySelectorAll("[data-turn-jump]").forEach((row) => {
        row.addEventListener("click", () => {
          const tn = Number(row.getAttribute("data-turn-jump"));
          sessionState.outlineOpen = false;
          renderTitlebarTurnNav();
          renderOutlinePopover();
          jumpToTurn(tn);
        });
      });
    }
    const popW = Math.min(window.innerWidth - 16, Math.ceil(pop.offsetWidth || 380));
    const groupEl = document.getElementById("mgy-titlebar-turn-group");
    const alignRight = composerRect
      ? composerRect.right
      : ((groupEl && groupEl.isConnected) ? groupEl.getBoundingClientRect().right : r.right);
    const leftPos = Math.max(8, Math.min(window.innerWidth - popW - 8, alignRight - popW));
    pop.style.left = `${Math.round(leftPos)}px`;
    pop.style.right = "auto";
    if (openUpward) {
      const bottomGap = Math.max(8, window.innerHeight - topEdge + 8);
      pop.style.bottom = `${Math.round(bottomGap)}px`;
      pop.style.top = "auto";
      pop.setAttribute("data-mgy-pop-dir", "up");
    } else {
      pop.style.top = `${Math.round(r.bottom + 8)}px`;
      pop.style.bottom = "auto";
      pop.setAttribute("data-mgy-pop-dir", "down");
    }
    pop.style.maxHeight = `${Math.round(maxH)}px`;
    const centerActiveRow = () => {
      if (!listEl || !listEl.isConnected) return;
      const activeRow = listEl.querySelector(".mgy-turn-item.active");
      if (!activeRow) return;
      const lr = listEl.getBoundingClientRect();
      const rr = activeRow.getBoundingClientRect();
      if (lr.height <= 0) return;
      const targetTop = listEl.scrollTop + (rr.top - lr.top) - Math.max(0, (lr.height - rr.height) / 2);
      listEl.scrollTop = Math.max(0, Math.min(Math.max(0, listEl.scrollHeight - listEl.clientHeight), Math.round(targetTop)));
    };
    if (!wasOpen) {
      requestAnimationFrame(() => {
        if (!sessionState.outlineOpen) return;
        pop.classList.add("is-open");
        if (!q) centerActiveRow();
      });
    }
  }

  function renderTurnRowHtml(t) {
    const idx = Number(t.turnIndex || 1);
    const active = idx === sessionState.currentTurnIdx;
    const summary = (t.promptSummary || "").trim() || `Turn #${idx}`;
    const metaParts = [];
    if (t.modelName) metaParts.push(t.modelName.replace(/\s*\([^)]*\)/g, ""));
    if (t.totalTools > 0) metaParts.push(T.toolsUnit(t.totalTools));
    return `
      <div data-turn-jump="${idx}" class="mgy-turn-item${active ? " active" : ""}">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;font-size:var(--mgy-fs-xs);">
          <span style="font-weight:600;color:${active ? "var(--mgy-accent)" : "var(--mgy-ink-2)"};">#${idx}</span>
          <span style="color:var(--mgy-ink-3);font-size:var(--mgy-fs-xs);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(metaParts.join(" · "))}</span>
        </div>
        <div style="font-size:var(--mgy-fs-sm);line-height:1.38;color:var(--mgy-ink);display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;word-break:break-word;">${esc(summary)}</div>
      </div>
    `;
  }

  // ---- Feature 2: Native Composer Footer Context Window Ring + Popover ----

  function findComposerRightSlot() {
    const box = document.querySelector('[data-testid="agent-input-box"]') || document.querySelector('[data-testid="chat-composer"]');
    if (!box) return null;
    const footer = box.querySelector(".agy-composer-footer");
    if (!footer || !footer.lastElementChild) return null;
    return footer.lastElementChild;
  }

  function renderComposerContextButton() {
    ensureStyles();
    const rightSlot = findComposerRightSlot();
    if (!rightSlot) return;

    let btn = document.getElementById("mgy-composer-ctx-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-composer-ctx-btn";
      btn.className = "no-focus-agent-input";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.addEventListener("pointerdown", (ev) => {
        ev.stopPropagation();
      });
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        sessionState.ctxPopoverOpen = !sessionState.ctxPopoverOpen;
        if (sessionState.ctxPopoverOpen) {
          sessionState.outlineOpen = false;
          fetchActiveSessionMeta(true);
        }
        renderComposerContextButton();
        renderContextPopover();
        renderTitlebarTurnNav();
        renderOutlinePopover();
      });
    }

    // Insert right before the Send/Mic button (last child of rightSlot)
    const sendTarget = rightSlot.lastElementChild;
    if (btn.parentElement !== rightSlot || (sendTarget && btn.nextElementSibling !== sendTarget)) {
      rightSlot.insertBefore(btn, sendTarget || null);
    }

    const cid = getActiveCascadeId();
    if (!cid) {
      btn.style.display = "none";
      btn.classList.remove("mgy-ctx-loading", "active");
      btn.removeAttribute("data-ctx-state");
      return;
    }

    const isLoaded = sessionState.loadedForCid === cid;
    if (!isLoaded) {
      btn.classList.add("mgy-ctx-loading");
      btn.classList.remove("active");
      btn.setAttribute("data-mgy-tip", T.ctxLoadingTip);
      btn.setAttribute("aria-label", T.ctxLoadingTip);
      if (btn.getAttribute("data-ctx-state") !== "loading") {
        btn.setAttribute("data-ctx-state", "loading");
        btn.innerHTML = `<span class="mgy-ctx-skel-ring"></span><span class="mgy-ctx-skel-bar"></span>`;
      }
      btn.style.display = "inline-flex";
      return;
    }

    btn.classList.remove("mgy-ctx-loading");
    const cm = sessionState.contextMeter;
    const usedTok = cm ? Number(cm.usedTokens || 0) : 0;
    const sessTok = cm ? Number(cm.sessionTotalTokens || 0) : 0;
    const maxTok = cm ? Number(cm.maxTokens || 0) : 0;
    const pct = cm ? Math.max(0, Math.min(100, Number(cm.percentage || 0))) : 0;
    const col = pctColor(pct, true);
    const shortLabel = (usedTok <= 0 && sessTok <= 0)
      ? "0% · 0"
      : (maxTok > 0
          ? `${pct.toFixed(pct >= 10 ? 0 : 1)}% · ${fmtTok(usedTok)}`
          : `${fmtTok(sessTok || usedTok)}`);
    const fullTip = maxTok > 0
      ? `${T.ctxUsed}: ${pct.toFixed(1)}% (${fmtNum(usedTok)} / ${fmtNum(maxTok)})`
      : T.ctxTitle;

    btn.classList.toggle("active", !!sessionState.ctxPopoverOpen);
    btn.setAttribute("data-mgy-tip", fullTip);
    btn.setAttribute("aria-label", fullTip);
    const stateKey = `ready:${pct.toFixed(1)}:${shortLabel}`;
    if (btn.getAttribute("data-ctx-state") !== stateKey) {
      btn.setAttribute("data-ctx-state", stateKey);
      btn.innerHTML = `${contextRingSvg(pct, col)}<span class="mgy-ctx-label">${esc(shortLabel)}</span>`;
    }
    btn.style.display = "inline-flex";
  }

  function renderContextPopover() {
    ensureStyles();
    ensureCornerRadiusVars();
    const pop = ensureBodyPopover("mgy-ctx-popover");
    const btn = document.getElementById("mgy-composer-ctx-btn");
    const cm = sessionState.contextMeter || {
      percentage: 0,
      usedTokens: 0,
      maxTokens: 0,
      inputTokens: 0,
      outputTokens: 0,
      cacheReadTokens: 0,
      thinkingTokens: 0,
      sessionTotalTokens: 0
    };

    if (!sessionState.ctxPopoverOpen || !getActiveCascadeId() || !btn || !btn.isConnected) {
      pop.classList.remove("is-open");
      return;
    }

    const r = btn.getBoundingClientRect();
    const bottomGap = Math.max(8, window.innerHeight - r.top + 8);
    const maxH = Math.max(240, Math.floor(r.top - 16));
    const prevScroll = pop.scrollTop;

    const pct = Math.max(0, Math.min(100, Number(cm.percentage || 0)));
    const col = pctColor(pct, true);
    const hitRate = cm.cacheHitRate != null
      ? (cm.cacheHitRate * (cm.cacheHitRate <= 1 ? 100 : 1)).toFixed(1) + "%"
      : (cm.sessionCacheHitRate != null ? (cm.sessionCacheHitRate * (cm.sessionCacheHitRate <= 1 ? 100 : 1)).toFixed(1) + "%" : "—");
    const speed = cm.tokensPerSecond ? `${Number(cm.tokensPerSecond).toFixed(1)} tok/s` : "—";
    const cost = cm.sessionCostUsd > 0 ? `$${Number(cm.sessionCostUsd).toFixed(3)}` : "—";

    const cats = cm.breakdown && Array.isArray(cm.breakdown.categories) ? cm.breakdown.categories : [];
    const topSteps = cm.breakdown && Array.isArray(cm.breakdown.topConsumers) ? cm.breakdown.topConsumers.slice(0, 3) : [];
    const subCount = Number(cm.subagentCount || 0);
    const subTok = Number(cm.subagentTotalTokens || 0);
    const hasSubSplit = subCount > 0 || subTok > 0;
    const mainTok = Number(cm.mainSessionTotalTokens != null ? cm.mainSessionTotalTokens : Math.max(0, Number(cm.sessionTotalTokens || 0) - subTok));
    const mainSteps = Number(cm.mainSessionSteps || 0);
    const subSteps = Number(cm.subagentSteps || 0);
    const mainCostStr = cm.mainSessionCostUsd > 0 ? ` · $${Number(cm.mainSessionCostUsd).toFixed(3)}` : "";
    const subCostStr = cm.subagentCostUsd > 0 ? ` · $${Number(cm.subagentCostUsd).toFixed(3)}` : "";
    const isCompacting = sessionState.compactingCid && sessionState.compactingCid === getActiveCascadeId();
    const activeCid = getActiveCascadeId();
    if (sessionState.cacheAutoForCid && sessionState.cacheAutoForCid !== activeCid) {
      stopPromptCacheAutoKeepAlive();
    }
    const lastPing = sessionState.cachePingResult && sessionState.cachePingResult.cascadeId === activeCid ? sessionState.cachePingResult : null;
    const pingTitle = IS_EN ? "Prompt Cache Keep-Alive" : (IS_JA ? "Prompt キャッシュ保温" : (IS_ZH_HANT ? "Prompt 快取保活" : "Prompt 缓存保活"));
    const pingBtnLbl = sessionState.cachePingBusy
      ? (IS_EN ? "Warming…" : (IS_JA ? "保温中…" : "保活中…"))
      : (IS_EN ? "Keep Warm" : (IS_JA ? "キャッシュ保温" : (IS_ZH_HANT ? "保活快取" : "保活缓存")));
    const autoLbl = IS_EN
      ? `Auto keep-alive (${sessionState.cacheAutoPingCount}/${sessionState.cacheAutoMaxPings})`
      : (IS_JA
        ? `自動保温 (${sessionState.cacheAutoPingCount}/${sessionState.cacheAutoMaxPings})`
        : `自动保活（${sessionState.cacheAutoPingCount}/${sessionState.cacheAutoMaxPings} 次）`);
    const pingStatusText = lastPing
      ? `${IS_EN ? "Read" : "已读"} ${fmtTok(lastPing.cacheReadTokens || 0)} · ${IS_EN ? "Write" : "写入"} ${fmtTok(lastPing.cacheWriteTokens || 0)}`
      : (cm.cacheReadTokens > 0
        ? `${IS_EN ? "Cached" : "当前缓存"} ${fmtTok(cm.cacheReadTokens)}`
        : (IS_EN ? "Warm idle context cache" : "空闲时可主动保活前缀缓存"));

    pop.innerHTML = `
      <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-shrink:0;">
        <span style="font-weight:600;font-size:var(--mgy-fs-base);color:var(--mgy-ink);letter-spacing:-0.01em;">${esc(T.ctxTitle)}</span>
        <button data-ctx-close type="button" class="mgy-sc-close-btn" style="width:calc(26px * var(--app-font-scale, 1));height:calc(26px * var(--app-font-scale, 1));" aria-label="Close">${ICONS.closeSm}</button>
      </div>
      <div class="mgy-ctx-summary-card">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
          <span style="color:var(--mgy-ink-2);">${esc(T.ctxUsed)}</span>
          <span style="font-weight:600;color:${col};white-space:nowrap;">${pct.toFixed(1)}% (${fmtTok(cm.usedTokens)} / ${fmtTok(cm.maxTokens)})</span>
        </div>
        <div style="height:5px;border-radius:min(999px, var(--agy-radius-micro, 8px));background:var(--mgy-surface-hover);overflow:hidden;">
          <div style="height:100%;width:${pct}%;background:${col};border-radius:min(999px, var(--agy-radius-micro, 8px));"></div>
        </div>
        ${cm.compacted ? `<div style="font-size:var(--mgy-fs-xs);color:var(--mgy-link);">${esc(T.ctxCompacted(cm.checkpointCount || 1))}</div>` : ""}
      </div>
      <div class="mgy-ctx-metrics-card">
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.turnIn)}</span><b class="mgy-ctx-metric-val">${fmtTok(cm.inputTokens)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.turnOut)}</span><b class="mgy-ctx-metric-val">${fmtTok(cm.outputTokens)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.turnCache)}</span><b class="mgy-ctx-metric-val">${fmtTok(cm.cacheReadTokens)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.turnThink)}</span><b class="mgy-ctx-metric-val">${fmtTok(cm.thinkingTokens)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.cacheHit)}</span><b class="mgy-ctx-metric-val">${esc(hitRate)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.genSpeed)}</span><b class="mgy-ctx-metric-val">${esc(speed)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.sessTotal)}</span><b class="mgy-ctx-metric-val">${fmtTok(cm.sessionTotalTokens)}</b></div>
        <div class="mgy-ctx-metric-cell"><span class="mgy-ctx-metric-lbl">${esc(T.estCost)}</span><b class="mgy-ctx-metric-val">${esc(cost)}</b></div>
      </div>
      ${hasSubSplit ? `
        <div class="mgy-ctx-split-card">
          <div class="mgy-ctx-sec-lbl">${esc(T.sessSplitTitle)}</div>
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="color:var(--mgy-ink-2);">${esc(T.sessMainLabel(mainSteps))}</span>
            <b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(mainTok)}<span style="font-weight:400;color:var(--mgy-ink-3);">${esc(mainCostStr)}</span></b>
          </div>
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="color:var(--mgy-ink-2);">${esc(T.sessSubLabel(Math.max(1, subCount), subSteps))}</span>
            <b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(subTok)}<span style="font-weight:400;color:var(--mgy-ink-3);">${esc(subCostStr)}</span></b>
          </div>
        </div>
      ` : ""}
      ${cats.length ? `
        <div style="display:flex;flex-direction:column;gap:8px;flex-shrink:0;">
          <div class="mgy-ctx-sec-lbl">${esc(T.composition)}</div>
          <div style="display:flex;flex-wrap:wrap;gap:8px;">
            ${cats.map((c) => `<span class="mgy-ctx-tag">${esc(c.key || c.label || "")}: <b style="color:var(--mgy-ink);">${fmtTok(c.tokens)}</b> (${Number(c.percent || 0).toFixed(0)}%)</span>`).join("")}
          </div>
        </div>
      ` : ""}
      ${topSteps.length ? `
        <div style="display:flex;flex-direction:column;gap:8px;flex-shrink:0;">
          <div class="mgy-ctx-sec-lbl">${esc(T.topSteps)}</div>
          ${topSteps.map((s) => `
            <button data-jump-step="${Number(s.stepIndex || 0)}" type="button" class="mgy-ctx-step-btn">
              <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">#${Number(s.stepIndex || 0)} · ${esc(s.label || s.kind || "step")}</span>
              <b style="flex:0 0 auto;color:var(--mgy-ink-2);">${fmtTok(s.tokens)}</b>
            </button>
          `).join("")}
        </div>
      ` : ""}
      <div class="mgy-ctx-cache-card">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
          <span style="font-weight:600;color:var(--mgy-ink);display:inline-flex;align-items:center;gap:6px;">${ICONS.pulse}<span>${esc(pingTitle)}</span></span>
          <span class="mgy-v240-badge ${lastPing ? "ok" : ""}">${esc(lastPing ? (IS_EN ? "Warmed" : "已保活") : (sessionState.cacheAutoKeepAlive ? (IS_EN ? "Auto" : "守护中") : (IS_EN ? "Idle" : "空闲")))}</span>
        </div>
        <div style="font-size:var(--mgy-fs-xs);color:${sessionState.cachePingError ? "var(--mgy-red-text)" : "var(--mgy-ink-2)"};">${esc(sessionState.cachePingError || pingStatusText)}</div>
        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
          <button data-ctx-cache-ping type="button" class="mgy-ctx-cache-btn" ${sessionState.cachePingBusy ? "disabled" : ""}>${ICONS.pulse}<span>${esc(pingBtnLbl)}</span></button>
          <div style="display:inline-flex;align-items:center;gap:6px;font-size:var(--mgy-fs-xs);color:var(--mgy-ink-2);">
            <span>${esc(autoLbl)}</span>
            <button type="button" role="switch" aria-checked="${sessionState.cacheAutoKeepAlive ? "true" : "false"}" class="mgy-switch" data-ctx-cache-auto="1"><span class="mgy-switch-thumb"></span></button>
          </div>
        </div>
      </div>
      <button data-ctx-compact type="button" class="mgy-ctx-compact-btn" ${isCompacting ? "disabled" : ""}>
        ${ICONS.compress}<span>${esc(isCompacting ? T.compactSending : T.compactBtn)}</span>
      </button>
    `;
    const popW = Math.min(window.innerWidth - 16, Math.ceil(pop.getBoundingClientRect().width || pop.offsetWidth || 412));
    const leftPos = Math.max(8, Math.min(window.innerWidth - popW - 8, r.right - popW));
    pop.style.bottom = `${Math.round(bottomGap)}px`;
    pop.style.left = `${Math.round(leftPos)}px`;
    pop.style.right = "auto";
    pop.style.top = "auto";
    pop.style.maxHeight = `${Math.round(maxH)}px`;
    pop.scrollTop = prevScroll;
    if (!pop.classList.contains("is-open")) {
      requestAnimationFrame(() => { if (sessionState.ctxPopoverOpen) pop.classList.add("is-open"); });
    }

    pop.querySelector("[data-ctx-close]").addEventListener("click", () => {
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
    });
    const pingBtn = pop.querySelector("[data-ctx-cache-ping]");
    if (pingBtn) {
      pingBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        triggerPromptCachePing(false);
      });
    }
    const autoSw = pop.querySelector("[data-ctx-cache-auto]");
    if (autoSw) {
      autoSw.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const nextVal = autoSw.getAttribute("aria-checked") !== "true";
        setPromptCacheAutoKeepAlive(nextVal);
      });
    }
    pop.querySelector("[data-ctx-compact]").addEventListener("click", async (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const cid = getActiveCascadeId();
      if (!cid || sessionState.compactingCid === cid) return;
      sessionState.compactingCid = cid;
      const compactBtn = ev.currentTarget;
      compactBtn.disabled = true;
      compactBtn.innerHTML = `${ICONS.compress}<span>${esc(T.compactSending)}</span>`;
      const ok = await sendCascadeDirectText(cid, "/compact");
      if (sessionState.compactingCid === cid) sessionState.compactingCid = "";
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
      if (ok) {
        setTimeout(() => fetchActiveSessionMeta(true), 450);
      } else {
        console.warn("[AnGe-Gravity] /compact trigger failed");
      }
    });
    pop.querySelectorAll("[data-jump-step]").forEach((b) => {
      b.addEventListener("click", () => {
        const targetStep = Number(b.getAttribute("data-jump-step"));
        const turns = sessionState.turnOutline;
        let tNum = 1;
        for (let i = 0; i < turns.length; i++) {
          if ((turns[i].startStepIndex || 0) <= targetStep) tNum = turns[i].turnIndex || (i + 1);
        }
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        jumpToTurn(tNum);
      });
    });
  }

  // ---- Feature 4: Next-Prompt Suggestions Strip Above Input Card ----

  function renderNextPromptBar() {
    const inputBox = document.querySelector('[data-testid="agent-input-box"]');
    const cardOuter = document.getElementById("antigravity.agentSidePanelInputBox") || document.querySelector('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return;
    ensureStyles();

    const mountParent = (inputBox && cardOuter.parentElement === inputBox) ? inputBox : cardOuter.parentElement;
    const sugs = Array.isArray(sessionState.suggestedResponses)
      ? sessionState.suggestedResponses.map((s) => String(s || "").trim()).filter(Boolean)
      : [];
    const isIdle = !sessionState.status || sessionState.status.includes("IDLE");

    if (window.AgyNextPromptBar && typeof window.AgyNextPromptBar.render === "function") {
      window.AgyNextPromptBar.render({
        mountParent,
        insertBefore: cardOuter,
        barId: "mgy-next-prompt-bar",
        suggestions: sugs,
        visible: isIdle,
        scopeKey: sessionState.cascadeId || "",
        dismissedKey: sessionState.dismissedSugKey || "",
        labelText: T.nextSugLabel,
        dismissTip: T.dismissTip,
        onSelect: (s) => {
          fillComposerText(s, false);
        },
        onDismiss: (sugKey) => {
          sessionState.dismissedSugKey = sugKey;
          renderNextPromptBar();
        }
      });
      return;
    }

    // Minimal fallback only if /js/next-prompt-bar.js failed to load
    const bar = document.getElementById("mgy-next-prompt-bar");
    if (bar && (!sugs.length || !isIdle)) {
      bar.style.display = "none";
      bar.textContent = "";
      bar.dataset.sugKey = "";
    }
  }

  // ---- Feature 1b: Main Conversation Pane Fullscreen / Restore Toggle + Floating Composer Pill ----

  const mainFullscreenState = {
    active: false,
    auxWasOpenOnEnter: false,
    composerExpanded: false,
    outsidePointerDown: false,
    composerResizeObs: null
  };

  function disconnectMainComposerResizeObserver() {
    if (mainFullscreenState.composerResizeObs) {
      try { mainFullscreenState.composerResizeObs.disconnect(); } catch (_) {}
      mainFullscreenState.composerResizeObs = null;
    }
  }

  function syncMainComposerSafeBottom(keepAtBottom) {
    const root = document.documentElement;
    if (!mainFullscreenState.active || !mainFullscreenState.composerExpanded) {
      root.style.removeProperty("--mgy-main-fc-safe-bottom");
      return;
    }
    const box = getMainConversationComposerBox();
    if (!box) return;
    const rect = box.getBoundingClientRect();
    if (rect.height <= 0) return;
    // Card bottom sits 8px above viewport bottom; composer sits at bottom:28px (+20px inside card) + 16px breathing room
    const safePx = Math.ceil(rect.height + 36);
    root.style.setProperty("--mgy-main-fc-safe-bottom", `${safePx}px`);
    if (keepAtBottom) {
      const vp = findChatScrollViewport();
      if (vp) vp.scrollTop = vp.scrollHeight;
    }
  }

  function getMainConversationComposerBox() {
    const body = document.querySelector(".agy-inset-shell [data-main-content-body]");
    if (!body) return null;
    return body.querySelector('[data-testid="conversation-view"] [data-testid="agent-input-box"]') || null;
  }

  function readMainComposerLiveMeta() {
    const body = document.querySelector(".agy-inset-shell [data-main-content-body]");
    const box = body ? (body.querySelector('[data-testid="conversation-view"] [data-testid="agent-input-box"]') || null) : null;
    if (!box) return { exists: false, draft: "", attachments: 0, running: false };
    let draft = "";
    const ed = box.querySelector('[contenteditable="true"], textarea');
    if (ed) {
      const raw = ed.tagName === "TEXTAREA" ? (ed.value || "") : (ed.innerText || ed.textContent || "");
      draft = String(raw).replace(/[\u200B-\u200D\uFEFF]/g, "").replace(/\s+/g, " ").trim();
    }
    let attachments = 0;
    const attSet = new Set();
    const attNodes = box.querySelectorAll('[data-testid*="attachment"], .mgy-dr-att-img-chip, .mgy-dr-att-file-chip, [data-testid="context-chip"], img[src^="blob:"], img[src^="data:"]');
    for (let i = 0; i < attNodes.length; i++) {
      const n = attNodes[i];
      if (!n || !n.isConnected) continue;
      if (n.closest && n.closest('[data-mgy-context-bar="1"], #mgy-convo-context-bar')) continue;
      const chip = (n.closest && n.closest('[data-testid*="attachment"], .mgy-dr-att-img-chip, .mgy-dr-att-file-chip, [data-testid="context-chip"]')) || n;
      attSet.add(chip);
    }
    attachments = attSet.size;
    const domRunning = Boolean(
      box.querySelector('[data-testid="input-cancel-button"]') ||
      (body && body.querySelector('[data-testid="live-status-row"], [data-testid="idle-status-text"]'))
    );
    const cid = getActiveCascadeId();
    const metaMatches = !cid || sessionState.cascadeId === cid;
    const stStr = metaMatches ? String(sessionState.status || "").toUpperCase() : "";
    const metaRunning = Boolean(
      metaMatches && (
        sessionState.hasRunningTasks ||
        sessionState.hasRunningSubagents ||
        (stStr && !stStr.includes("IDLE") && !stStr.includes("DONE") && !stStr.includes("ERROR") && !stStr.includes("FAILED") && !stStr.includes("UNSPECIFIED"))
      )
    );
    const sbRec = cid ? sidebarStatusState.trajectories.get(cid) : null;
    const sidebarRunning = Boolean(sbRec && sbRec.statusKind === "running");
    const running = domRunning || metaRunning || sidebarRunning;
    return { exists: true, draft: draft, attachments: attachments, running: running };
  }

  function renderMainFloatingComposerPill() {
    let host = document.getElementById("mgy-main-floating-composer-host");
    if (!mainFullscreenState.active || mainFullscreenState.composerExpanded) {
      if (host) host.setAttribute("data-visible", "0");
      return;
    }
    const meta = readMainComposerLiveMeta();
    if (!meta.exists) {
      if (host) host.setAttribute("data-visible", "0");
      return;
    }
    ensureStyles();
    ensureCornerRadiusVars();
    if (!host) {
      host = document.createElement("div");
      host.id = "mgy-main-floating-composer-host";
      host.setAttribute("data-mgy-ai-ui", "1");
      host.innerHTML = `
        <div id="mgy-main-floating-pill" class="agy-floating-composer-pill surface-composer" data-mode="collapsed" data-has-attachments="false" data-has-status="false" data-has-draft="false">
          <div class="surface-composer-card mgy-fc-card">
            <button id="mgy-main-floating-trigger" type="button" aria-expanded="false">
              <span id="mgy-main-floating-status" class="mgy-fc-status is-live">${ICONS.sfRunning}<span>${esc(T.workingStatus)}</span></span>
              <span class="mgy-fc-sep" aria-hidden="true"></span>
              <span id="mgy-main-floating-text">${esc(T.askAnything)}</span>
              <span id="mgy-main-floating-badge"></span>
            </button>
            <button id="mgy-main-floating-mic" type="button" data-mgy-tip="${esc(T.recordAudio)}" aria-label="${esc(T.recordAudio)}">${ICONS.mic}</button>
          </div>
        </div>
      `;
      document.body.appendChild(host);
      const trigger = host.querySelector("#mgy-main-floating-trigger");
      const micBtn = host.querySelector("#mgy-main-floating-mic");
      if (trigger) {
        trigger.addEventListener("pointerdown", (ev) => ev.stopPropagation());
        trigger.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          setMainComposerExpanded(true, { startMic: false });
        });
      }
      if (micBtn) {
        micBtn.addEventListener("pointerdown", (ev) => ev.stopPropagation());
        micBtn.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          setMainComposerExpanded(true, { startMic: true });
        });
      }
    } else if (host.parentElement !== document.body) {
      document.body.appendChild(host);
    }

    const pill = host.querySelector("#mgy-main-floating-pill");
    const txtEl = host.querySelector("#mgy-main-floating-text");
    const badgeEl = host.querySelector("#mgy-main-floating-badge");
    if (pill) {
      pill.setAttribute("data-has-status", meta.running ? "true" : "false");
      pill.setAttribute("data-has-attachments", meta.attachments > 0 ? "true" : "false");
      pill.setAttribute("data-has-draft", meta.draft ? "true" : "false");
    }
    if (txtEl) {
      const wantTxt = meta.draft || T.askAnything;
      if (txtEl.textContent !== wantTxt) txtEl.textContent = wantTxt;
    }
    if (badgeEl) {
      if (meta.attachments > 0) {
        const wantHtml = `${ICONS.attach}<span>${esc(T.attachedCount(meta.attachments))}</span>`;
        if (badgeEl.dataset.attCount !== String(meta.attachments)) {
          badgeEl.dataset.attCount = String(meta.attachments);
          badgeEl.innerHTML = wantHtml;
        }
      } else if (badgeEl.dataset.attCount) {
        badgeEl.dataset.attCount = "";
        badgeEl.innerHTML = "";
      }
    }
    host.setAttribute("data-visible", "1");
  }

  function setMainComposerExpanded(nextExpanded, opts) {
    if (!mainFullscreenState.active) {
      mainFullscreenState.composerExpanded = false;
      disconnectMainComposerResizeObserver();
      document.documentElement.removeAttribute("data-mgy-main-composer");
      document.documentElement.style.removeProperty("--mgy-main-fc-safe-bottom");
      renderMainFloatingComposerPill();
      return;
    }
    const vpBefore = findChatScrollViewport();
    const wasAtBottom = !!(vpBefore && (vpBefore.scrollHeight - vpBefore.scrollTop - vpBefore.clientHeight) <= 48);
    const expanded = !!nextExpanded;
    mainFullscreenState.composerExpanded = expanded;
    document.documentElement.setAttribute("data-mgy-main-composer", expanded ? "expanded" : "collapsed");
    if (!expanded) {
      disconnectMainComposerResizeObserver();
      document.documentElement.style.removeProperty("--mgy-main-fc-safe-bottom");
      if (sessionState.outlineOpen) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
      }
      if (sessionState.ctxPopoverOpen) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
      }
      hideGlobalTooltip();
      renderMainFloatingComposerPill();
      return;
    }
    renderMainFloatingComposerPill();
    requestAnimationFrame(() => {
      const box = getMainConversationComposerBox();
      if (!box) return;
      syncMainComposerSafeBottom(wasAtBottom);
      disconnectMainComposerResizeObserver();
      if (typeof ResizeObserver === "function") {
        const ro = new ResizeObserver(() => {
          const vpNow = findChatScrollViewport();
          const nearBottom = !!(vpNow && (vpNow.scrollHeight - vpNow.scrollTop - vpNow.clientHeight) <= 48);
          syncMainComposerSafeBottom(nearBottom);
        });
        try {
          ro.observe(box);
          mainFullscreenState.composerResizeObs = ro;
        } catch (_) {}
      }
      if (opts && opts.startMic) {
        const nativeMic = box.querySelector('button[aria-label*="录制"], button[aria-label*="錄製"], button[aria-label*="语音"], button[aria-label*="語音"], button[aria-label*="Voice"], button[aria-label*="Record"], button[aria-label*="Dictat"], button[data-testid*="mic"], button[data-testid*="voice"]');
        if (nativeMic && !nativeMic.disabled) {
          nativeMic.click();
          return;
        }
      }
      const ed = box.querySelector('[contenteditable="true"], textarea');
      if (ed && typeof ed.focus === "function") {
        try { ed.focus({ preventScroll: true }); } catch (_) { ed.focus(); }
      }
    });
  }

  function isTargetInsideExpandedComposerSystem(target) {
    if (!target || target.nodeType !== 1 || !target.closest) return false;
    if (target.closest('[data-testid="agent-input-box"]')) return true;
    if (target.closest('#mgy-main-floating-composer-host, #mgy-convo-context-popover, #mgy-outline-popover, #mgy-ctx-popover, #mgy-sc-select-popover, #mgy-pt-backdrop, #mgy-main-fullscreen-btn')) return true;
    if (target.closest('.no-focus-agent-input, .selection-popup, [role="menu"], [role="listbox"], [role="dialog"], [role="alertdialog"], [data-select-popup], [data-popover-popup], [data-hover-card-popup], [data-base-ui-portal], [data-floating-ui-portal]')) return true;
    return false;
  }

  function findMainTitlebarActionRow() {
    if (document.querySelector('[data-testid="mobile-layout"]')) return null;
    const shell = document.querySelector(".agy-inset-shell");
    if (!shell) return null;
    const hdr = shell.querySelector("[data-main-content-header]");
    if (!hdr) return null;
    const tb = hdr.querySelector('[data-testid="pane-titlebar-toolbar"]');
    if (!tb) return null;
    return tb.querySelector("div.flex.items-center") || tb;
  }

  function isAuxPanelCurrentlyOpen() {
    const sheet = document.querySelector(".agy-inset-shell .agy-sheet[data-sheet-inset]");
    if (!sheet) return false;
    if (sheet.hasAttribute("data-side-panel-docked") || sheet.hasAttribute("data-side-panel-maximized")) {
      return true;
    }
    const split = sheet.querySelector('[data-testid="aux-pane-split"]');
    return !!(split && split.getAttribute("data-mgy-split-open") === "1");
  }

  function updateMainFullscreenButtonUI() {
    const btn = document.getElementById("mgy-main-fullscreen-btn");
    if (!btn || !btn.isConnected) return;
    const isMax = !!mainFullscreenState.active;
    const label = isMax ? T.restorePane : T.maximizePane;
    const wantIcon = isMax ? "exit" : "enter";
    if (btn.dataset.fsState !== wantIcon) {
      btn.dataset.fsState = wantIcon;
      btn.innerHTML = isMax ? ICONS.fullscreenExit : ICONS.fullscreen;
    }
    if (btn.getAttribute("data-mgy-tip") !== label) btn.setAttribute("data-mgy-tip", label);
    if (btn.getAttribute("aria-label") !== label) btn.setAttribute("aria-label", label);
    btn.setAttribute("aria-pressed", isMax ? "true" : "false");
    btn.classList.toggle("is-maximized", isMax);
  }

  function setMainPaneMaximized(nextActive) {
    const canMaximize = !document.querySelector('[data-testid="mobile-layout"]')
      && (typeof window.innerWidth !== "number" || window.innerWidth > 560)
      && !!document.querySelector(".agy-inset-shell");
    const active = !!nextActive && canMaximize;
    if (mainFullscreenState.active === active) {
      updateMainFullscreenButtonUI();
      return;
    }
    mainFullscreenState.active = active;
    if (active) {
      mainFullscreenState.auxWasOpenOnEnter = isAuxPanelCurrentlyOpen();
      mainFullscreenState.composerExpanded = false;
      document.documentElement.setAttribute("data-mgy-main-maximized", "1");
      document.documentElement.setAttribute("data-mgy-main-composer", "collapsed");
    } else {
      mainFullscreenState.auxWasOpenOnEnter = false;
      mainFullscreenState.composerExpanded = false;
      disconnectMainComposerResizeObserver();
      document.documentElement.removeAttribute("data-mgy-main-maximized");
      document.documentElement.removeAttribute("data-mgy-main-composer");
      document.documentElement.style.removeProperty("--mgy-main-fc-safe-bottom");
    }
    if (sessionState.outlineOpen) {
      sessionState.outlineOpen = false;
      renderTitlebarTurnNav();
      renderOutlinePopover();
    }
    if (sessionState.ctxPopoverOpen) {
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
    }
    hideGlobalTooltip();
    updateMainFullscreenButtonUI();
    renderMainFloatingComposerPill();
    try { window.dispatchEvent(new Event("resize")); } catch (_) {}
  }

  function renderMainFullscreenButton() {
    ensureStyles();
    ensureCornerRadiusVars();

    if (mainFullscreenState.active) {
      const sheet = document.querySelector(".agy-inset-shell .agy-sheet[data-sheet-inset]");
      const isNarrow = typeof window.innerWidth === "number" && window.innerWidth <= 560;
      const nativeAuxMax = !!(sheet && sheet.hasAttribute("data-side-panel-maximized"));
      const auxNewlyOpened = !mainFullscreenState.auxWasOpenOnEnter && isAuxPanelCurrentlyOpen();
      if (!sheet || isNarrow || document.querySelector('[data-testid="mobile-layout"]') || nativeAuxMax || auxNewlyOpened) {
        setMainPaneMaximized(false);
      }
    }

    const row = findMainTitlebarActionRow();
    const allBtns = document.querySelectorAll("#mgy-main-fullscreen-btn");
    let btn = (row && row.querySelector("#mgy-main-fullscreen-btn")) || allBtns[0] || null;
    for (let i = 0; i < allBtns.length; i++) {
      if (allBtns[i] !== btn) allBtns[i].remove();
    }

    if (!row) {
      if (btn) btn.remove();
      return;
    }

    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-main-fullscreen-btn";
      btn.setAttribute("data-testid", "mgy-toggle-maximize-main-pane");
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.addEventListener("pointerdown", (ev) => {
        ev.stopPropagation();
      });
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        setMainPaneMaximized(!mainFullscreenState.active);
      });
    }

    // Insert right before the first native toolbar action button (e.g. ⋮ overflow menu), after any MGY drafts badge
    let anchor = null;
    for (let i = 0; i < row.children.length; i++) {
      const ch = row.children[i];
      if (ch === btn) continue;
      if (ch.id === "mgy-drafts-inbox-btn" || ch.getAttribute("data-mgy-drafts-ui") === "1") continue;
      anchor = ch;
      break;
    }
    if (btn.parentElement !== row || btn.nextElementSibling !== anchor) {
      row.insertBefore(btn, anchor);
    }

    updateMainFullscreenButtonUI();
    renderMainFloatingComposerPill();
  }

  function syncConversationWidgets() {
    renderMainFullscreenButton();
    renderTitlebarTurnNav();
    renderComposerContextButton();
    renderNextPromptBar();
  }

  // ---- Feature 5: Browser Live Notifications + Native System Settings Integration ----

  const notifPrefs = {
    enabled: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_notif_enabled");
        return v === null ? true : v === "1";
      } catch (_) { return true; }
    })(),
    sound: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_notif_sound");
        return v === null ? true : v === "1";
      } catch (_) { return true; }
    })()
  };

  let prevSummariesMap = null;
  let titleBlinkTimer = null;
  let baseDocTitle = document.title || "AnGe-Gravity";
  let audioCtx = null;

  function playAlertChime(kind) {
    if (!notifPrefs.sound) return;
    try {
      const Ctx = window.AudioContext || window.webkitAudioContext;
      if (!Ctx) return;
      if (!audioCtx) audioCtx = new Ctx();
      if (audioCtx.state === "suspended") audioCtx.resume().catch(() => {});
      const now = audioCtx.currentTime;
      const notes = kind === "action" ? [587.33, 880] : (kind === "error" ? [330, 261.63] : [523.25, 659.25, 783.99]);
      notes.forEach((freq, i) => {
        const osc = audioCtx.createOscillator();
        const gain = audioCtx.createGain();
        osc.type = "sine";
        osc.frequency.setValueAtTime(freq, now + i * 0.11);
        gain.gain.setValueAtTime(0.001, now + i * 0.11);
        gain.gain.exponentialRampToValueAtTime(0.08, now + i * 0.11 + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, now + i * 0.11 + 0.24);
        osc.connect(gain);
        gain.connect(audioCtx.destination);
        osc.start(now + i * 0.11);
        osc.stop(now + i * 0.11 + 0.25);
      });
    } catch (_) {}
  }

  function startTitleBlink(badgeText) {
    if (!document.hidden) return;
    stopTitleBlink();
    baseDocTitle = document.title.replace(/^\[[^\]]+\]\s*/, "") || "AnGe-Gravity";
    let flip = false;
    titleBlinkTimer = setInterval(() => {
      if (!document.hidden) {
        stopTitleBlink();
        return;
      }
      flip = !flip;
      document.title = flip ? `[${badgeText}] ${baseDocTitle}` : baseDocTitle;
    }, 1100);
  }

  function stopTitleBlink() {
    if (titleBlinkTimer) {
      clearInterval(titleBlinkTimer);
      titleBlinkTimer = null;
      document.title = baseDocTitle;
    }
  }

  window.addEventListener("focus", stopTitleBlink);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) stopTitleBlink();
  });

  const activeSysNotifs = new Map();

  function lookupSidebarTitleByCascadeId(cascadeId) {
    if (!cascadeId) return "";
    try {
      const link = document.querySelector(`a[href="/c/${CSS.escape(cascadeId)}"], [data-cascade-id="${CSS.escape(cascadeId)}"]`);
      if (link) {
        const txt = String(link.getAttribute("title") || link.textContent || "").trim().split("\n")[0].trim();
        if (txt && txt.length >= 2) return txt.slice(0, 80);
      }
    } catch (_) {}
    return "";
  }

  function clearAllInAppToasts() {
    const stack = document.getElementById("mgy-toast-stack");
    if (stack) {
      stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])').forEach((el) => el.remove());
      const bar = stack.querySelector(".mgy-notif-clear-bar");
      if (bar) bar.remove();
    }
    activeSysNotifs.forEach((n) => {
      try { n.close(); } catch (_) {}
    });
    activeSysNotifs.clear();
    stopTitleBlink();
  }

  function syncToastClearBar(stack) {
    if (!stack) return;
    const cards = Array.from(stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])'));
    let bar = stack.querySelector(".mgy-notif-clear-bar");
    if (cards.length < 2) {
      if (bar) bar.remove();
      return;
    }
    if (!bar) {
      bar = document.createElement("div");
      bar.className = "mgy-notif-clear-bar";
      bar.innerHTML = `
        <span data-notif-count></span>
        <button type="button" class="mgy-notif-clear-btn" data-notif-clear-all="1">${esc(T.notifClearAll)}</button>
      `;
      bar.querySelector("[data-notif-clear-all]").addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        clearAllInAppToasts();
      });
      stack.prepend(bar);
    }
    const countEl = bar.querySelector("[data-notif-count]");
    if (countEl) countEl.textContent = T.notifCountLabel(cards.length);
  }

  function showInAppToast() {
    // Disabled: floating in-app toast cards are intentionally suppressed.
    const stack = document.getElementById("mgy-toast-stack");
    if (stack) stack.remove();
    return null;
  }

  function dispatchConversationNotification(kind, payloadOrBody, cascadeId, forceEvenIfActive) {
    if (!notifPrefs.enabled && !forceEvenIfActive) return;
    const isObj = payloadOrBody && typeof payloadOrBody === "object";
    const resolvedCid = String(cascadeId || (isObj ? payloadOrBody.cascadeId : "") || "").trim();
    // An alert's source is determined by the gateway. Never substitute the node
    // being viewed for an older notification, even if both use the same ID.
    const sourceNodeId = String(isObj && payloadOrBody.sourceNodeId || "").trim();
    const gatewayId = String(isObj && payloadOrBody.gatewayId || "").trim();
    const eventId = String(isObj && payloadOrBody.eventId || "").trim();
    const key = JSON.stringify([gatewayId, sourceNodeId, resolvedCid]);
    const onSource = () => {
      const q = new URLSearchParams(window.location.search || "");
      const node = q.get("mgy_node") || q.get("node") || "local";
      const gw = q.get("gw") || q.get("gateway_id") || q.get("gatewayId") ||
        window.__MGY_GATEWAY_ID__ || window.__AGY_GATEWAY_ID__ || "";
      return sourceNodeId === node && (!gw || gw === gatewayId);
    };
    const isViewingSame = onSource() && !document.hidden && document.hasFocus() && resolvedCid && getActiveCascadeId() === resolvedCid;
    if (isViewingSame && !forceEvenIfActive) return;

    const heading = kind === "action" ? T.notifActionTitle : (kind === "error" ? T.notifErrorTitle : T.notifDoneTitle);
    const rawBody = stripPushEmojiPrefix(isObj ? (payloadOrBody.body || payloadOrBody.title || "") : String(payloadOrBody || ""));
    const rawConvTitle = stripPushEmojiPrefix(isObj ? (payloadOrBody.conversationTitle || "") : "") || (onSource() ? lookupSidebarTitleByCascadeId(resolvedCid) : "");
    const rawWorkspace = String(isObj ? (payloadOrBody.workspaceName || "") : "").trim();
    const rawSummary = String(isObj ? (payloadOrBody.summary || "") : "").trim();
    const stepCount = Number(isObj ? (payloadOrBody.stepCount || 0) : 0);

    const meta = {
      conversationTitle: rawConvTitle,
      workspaceName: rawWorkspace,
      summary: rawSummary || rawBody,
      body: rawBody,
      stepCount: stepCount
    };

    playAlertChime(kind);
    startTitleBlink(rawConvTitle ? `${heading} · ${rawConvTitle}` : heading);

    const osTitle = rawConvTitle
      ? (rawWorkspace ? `[${rawWorkspace}] ${rawConvTitle}` : rawConvTitle)
      : heading;
    const osBody = meta.summary ? `${heading} · ${meta.summary}` : heading;

    let sysNotif = null;
    if (typeof window.__AGY_NATIVE_NOTIFY__ === "function") {
      try {
        window.__AGY_NATIVE_NOTIFY__({
          title: osTitle,
          body: osBody,
          kind: kind || "done",
          cascadeId: resolvedCid || "",
          gatewayId, sourceNodeId, eventId
        });
      } catch (_) {}
    } else if ("Notification" in window && Notification.permission === "granted") {
      try {
        if (resolvedCid && activeSysNotifs.has(key)) {
          try { activeSysNotifs.get(key).close(); } catch (_) {}
          activeSysNotifs.delete(key);
        }
        const n = new Notification(osTitle, {
          body: osBody,
          tag: "mgy-" + key,
          requireInteraction: true
        });
        sysNotif = n;
        if (resolvedCid) activeSysNotifs.set(key, n);
        n.onclick = () => {
          window.focus();
          if (resolvedCid) activeSysNotifs.delete(key);
          if (resolvedCid && sourceNodeId && gatewayId) {
            const stack = document.getElementById("mgy-toast-stack");
            if (stack) {
              stack.querySelectorAll(`[data-notif-cid="${CSS.escape(resolvedCid)}"]`).forEach((el) => el.remove());
              syncToastClearBar(stack);
            }
            const isGPT = resolvedCid.startsWith("cx_");
            if (isGPT || !onSource()) {
              const q = new URLSearchParams();
              q.set(isGPT ? "thread" : "cascade", isGPT ? resolvedCid.slice(3) : resolvedCid);
              q.set("node", sourceNodeId);
              q.set("gw", gatewayId);
              window.location.assign((isGPT ? "/chatgpt?" : "/desktop?") + q);
            } else if (getActiveCascadeId() !== resolvedCid) {
              history.pushState(null, "", `/c/${encodeURIComponent(resolvedCid)}${window.location.search || ""}`);
              window.dispatchEvent(new PopStateEvent("popstate"));
            }
          }
          n.close();
        };
      } catch (_) {}
    }

    // Floating in-app toast cards disabled; OS notification / chime / title indicator remain available when enabled.
  }

  let notificationNavigation = 0;
  async function openCascadeFromNotification(cascadeId, nodeId, meta) {
    const cid = String(cascadeId || "").trim();
    if (!cid || cid.startsWith("cx_")) return false;
    const seq = ++notificationNavigation;
    try {
      const current = currentMetaRoute();
      const node = String(nodeId || current.node).trim();
      const gw = String((meta && (meta.gw || meta.gatewayId)) || current.gw).trim();
      if (gw && current.gw && gw !== current.gw) return false;
      const target = JSON.stringify([gw, node, cid]);
      if (current.key !== target) {
        const q = new URLSearchParams();
        if (node) q.set("node", node);
        if (gw) q.set("gw", gw);
        const suffix = q.toString();
        history.pushState(null, "", "/c/" + encodeURIComponent(cid) + (suffix ? "?" + suffix : ""));
        window.dispatchEvent(new PopStateEvent("popstate"));
      }
      if (currentMetaRoute().key !== target) return false;
      const loaded = await fetchActiveSessionMeta(true);
      return loaded === true && seq === notificationNavigation && currentMetaRoute().key === target;
    } catch (_) {
      return false;
    }
  }
  // desktop_engine_switcher owns the sole service-worker message listener and
  // delivers both initial and warm navigation through this same handler.
  window.__agyOpenCascade = openCascadeFromNotification;

  function urlBase64ToUint8Array(base64String) {
    const s = String(base64String || "").trim().replace(/-/g, "+").replace(/_/g, "/");
    const pad = "=".repeat((4 - (s.length % 4)) % 4);
    const raw = atob(s + pad);
    const out = new Uint8Array(raw.length);
    for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
    return out;
  }

  let webPushSubscribing = false;
  async function syncWebPushSubscription(unsubscribe) {
    if (typeof window.__AGY_NATIVE_APP__ === "object" && window.__AGY_NATIVE_APP__) return;
    if (!("serviceWorker" in navigator) || !("PushManager" in window) || !window.isSecureContext) return;
    if (webPushSubscribing) return;
    webPushSubscribing = true;
    try {
      const reg = await navigator.serviceWorker.ready;
      if (!reg || !reg.pushManager) return;
      if (unsubscribe) {
        const existing = await reg.pushManager.getSubscription();
        if (existing) {
          const ep = existing.endpoint;
          try { await existing.unsubscribe(); } catch (_) {}
          try {
            await fetch("/api/v1/push/web-unsubscribe", {
              method: "POST",
              credentials: "include",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ endpoint: ep })
            });
          } catch (_) {}
        }
        return;
      }
      if (!("Notification" in window) || Notification.permission !== "granted") return;
      const keyRes = await fetch("/api/v1/push/vapid-key", { credentials: "include" });
      if (!keyRes.ok) return;
      const keyJson = await keyRes.json();
      if (!keyJson || !keyJson.enabled || !keyJson.public_key) return;
      let sub = await reg.pushManager.getSubscription();
      if (!sub) {
        sub = await reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: urlBase64ToUint8Array(keyJson.public_key)
        });
      }
      if (!sub) return;
      const subJson = typeof sub.toJSON === "function" ? sub.toJSON() : {};
      await fetch("/api/v1/push/web-subscribe", {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          endpoint: sub.endpoint,
          keys: subJson.keys || {},
          lang: (document.documentElement.lang || navigator.language || "zh").slice(0, 12)
        })
      });
    } catch (_) {
    } finally {
      webPushSubscribing = false;
    }
  }
  setTimeout(() => {
    if (notifPrefs.enabled) syncWebPushSubscription(false);
  }, 2200);

  function buildNotificationControlsHtml(includeHeading) {
    const isNativeShell = Boolean(window.__AGY_NATIVE_APP__);
    const hasSys = isNativeShell || ("Notification" in window && window.isSecureContext);
    const perm = isNativeShell ? "granted" : (("Notification" in window) ? Notification.permission : "unsupported");
    const permText = !hasSys
      ? T.notifInsecure
      : (perm === "granted"
          ? T.notifGranted
          : (perm === "denied"
              ? T.notifDenied
              : (perm === "default" ? T.notifDefault : perm)));

    return `
      ${includeHeading ? `<div class="mgy-sc-sec-title">${esc(T.notifSecTitle)}</div>` : ""}
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifEnable)}</div>
            <div class="mgy-sc-row-desc">${esc(T.notifEnableDesc)}</div>
          </div>
          <button data-nf-switch="enabled" type="button" role="switch" aria-checked="${notifPrefs.enabled ? "true" : "false"}" class="mgy-switch"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifSound)}</div>
            <div class="mgy-sc-row-desc">${esc(T.notifSoundDesc)}</div>
          </div>
          <button data-nf-switch="sound" type="button" role="switch" aria-checked="${notifPrefs.sound ? "true" : "false"}" class="mgy-switch"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifSysPerm)}</div>
            <div class="mgy-sc-row-desc">${esc(permText)}</div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex:0 0 auto;">
            ${hasSys && perm === "default" ? `
              <button data-nf-grant type="button" class="mgy-sc-btn primary sm">${esc(T.notifGrantBtn)}</button>
            ` : ""}
            <button data-nf-test type="button" class="mgy-sc-btn sm">${esc(T.notifTestBtn)}</button>
          </div>
        </div>
      </div>
    `;
  }

  function bindNotificationControlEvents(container, rerender) {
    container.querySelectorAll("[data-nf-switch]").forEach((sw) => {
      sw.addEventListener("click", () => {
        const key = sw.getAttribute("data-nf-switch");
        notifPrefs[key] = !notifPrefs[key];
        sw.setAttribute("aria-checked", notifPrefs[key] ? "true" : "false");
        try {
          localStorage.setItem(
            key === "enabled" ? "mgy_desktop_notif_enabled" : "mgy_desktop_notif_sound",
            notifPrefs[key] ? "1" : "0"
          );
        } catch (_) {}
        if (key === "enabled") {
          syncWebPushSubscription(!notifPrefs.enabled);
        }
        if (typeof flashCockpitSyncPill === "function" && container.closest("#mgy-pt-modal")) {
          flashCockpitSyncPill(IS_EN ? "Saved" : IS_TR ? "Kaydedildi" : IS_JA ? "保存済み" : IS_ZH_HANT ? "已儲存" : "已保存", false);
        }
      });
    });
    const grantBtn = container.querySelector("[data-nf-grant]");
    if (grantBtn) {
      grantBtn.addEventListener("click", async () => {
        try {
          const res = await Notification.requestPermission();
          if (res === "granted") {
            await syncWebPushSubscription(false);
          }
        } catch (_) {}
        rerender();
      });
    }
    const testBtn = container.querySelector("[data-nf-test]");
    if (testBtn) {
      testBtn.addEventListener("click", () => {
        const activeCid = getActiveCascadeId();
        const fallbackTitle = IS_EN
          ? "AnGe-Gravity Test Session"
          : (IS_TR ? "AnGe-Gravity Test Oturumu" : (IS_JA ? "AnGe-Gravity テスト会話" : (IS_ZH_HANT ? "AnGe-Gravity 測試對話" : "AnGe-Gravity 测试对话")));
        dispatchConversationNotification("done", {
          conversationTitle: lookupSidebarTitleByCascadeId(activeCid) || fallbackTitle,
          workspaceName: "AnGe-Gravity",
          summary: T.notifTestBody,
          stepCount: 18
        }, "", true);
      });
    }
  }

  // ---- Feature 6: Configurable File Inline Preview Limit & Direct Disk-Streamed Download ----

  const DEFAULT_MAX_UPLOAD_MB = 0;
  const DEFAULT_MAX_PREVIEW_MB = 0;
  const DEFAULT_MEDIA_PREVIEW_MB = 200;
  const RELAY_MAX_SINGLE_FILE_MB = 64;
  const DIRECT_STREAM_MEDIA_RE = /\.(mp3|wav|ogg|m4a|mp4|webm|mov|m4v|mkv)$/i;
  const DIRECT_STREAM_IMAGE_RE = /\.(png|jpe?g|gif|webp|ico)$/i;
  const DIRECT_STREAM_ARCHIVE_BIN_RE = /\.(gz|tgz|zip|tar|bz2|tbz|tbz2|xz|txz|zst|7z|rar|br|bin|exe|dll|so|dylib|o|a|class|pyc|pyo|wasm|pb|binpb|pftrace|parquet|feather|h5|hdf5|npy|npz|db|sqlite|sqlite3)$/i;

  function isRelayOriginDesktop() {
    return false;
  }

  function formatFileLimitOption(v, isDownload) {
    if (v === 0) return T.fileUnlimited;
    const base = v >= 1024 && v % 1024 === 0 ? `${v / 1024} GB` : `${v} MB`;
    if (v === RELAY_MAX_SINGLE_FILE_MB) return `${base} (${T.fileRelayCapTag})`;
    if (v > RELAY_MAX_SINGLE_FILE_MB) return `${base} (${T.fileLanOnlyTag})`;
    return base;
  }

  function syncFileLimitSelects() {
    const modal = document.getElementById("mgy-pt-modal");
    if (!modal) return;
    const upSel = modal.querySelector('[data-fl-sel="maxUploadMB"]');
    if (upSel && Array.from(upSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxUploadMB)) {
      upSel.value = String(fileLimitPrefs.maxUploadMB);
    }
    const prevSel = modal.querySelector('[data-fl-sel="maxPreviewMB"]');
    if (prevSel && Array.from(prevSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxPreviewMB)) {
      prevSel.value = String(fileLimitPrefs.maxPreviewMB);
    }
    const dlSel = modal.querySelector('[data-fl-sel="maxDownloadMB"]');
    if (dlSel && Array.from(dlSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxDownloadMB)) {
      dlSel.value = String(fileLimitPrefs.maxDownloadMB);
    }
  }

  const fileLimitPrefs = {
    maxUploadMB: (() => {
      try {
        const raw = localStorage.getItem("mgy_max_upload_mb");
        if (raw === null) return DEFAULT_MAX_UPLOAD_MB;
        const v = Number(raw);
        return Number.isFinite(v) && (v === 0 || v >= 5) ? v : DEFAULT_MAX_UPLOAD_MB;
      } catch (_) { return DEFAULT_MAX_UPLOAD_MB; }
    })(),
    maxPreviewMB: (() => {
      try {
        const raw = localStorage.getItem("mgy_max_preview_mb");
        if (raw === null) return DEFAULT_MAX_PREVIEW_MB;
        const v = Number(raw);
        return Number.isFinite(v) && (v === 0 || v >= 5) ? v : DEFAULT_MAX_PREVIEW_MB;
      } catch (_) { return DEFAULT_MAX_PREVIEW_MB; }
    })(),
    maxDownloadMB: (() => {
      try {
        const raw = localStorage.getItem("mgy_max_download_mb");
        if (raw === null) return 0;
        const v = Number(raw);
        return Number.isFinite(v) && v >= 0 ? v : 0;
      } catch (_) { return 0; }
    })()
  };

  function applyFileLimitStateFromServer(d) {
    if (!d || typeof d !== "object") return false;
    let changed = false;
    if (typeof d.maxUploadMB === "number" && (d.maxUploadMB === 0 || d.maxUploadMB >= 5)) {
      if (fileLimitPrefs.maxUploadMB !== d.maxUploadMB) changed = true;
      fileLimitPrefs.maxUploadMB = d.maxUploadMB;
      try { localStorage.setItem("mgy_max_upload_mb", String(d.maxUploadMB)); } catch (_) {}
    }
    if (typeof d.maxPreviewMB === "number" && (d.maxPreviewMB === 0 || d.maxPreviewMB >= 5)) {
      if (fileLimitPrefs.maxPreviewMB !== d.maxPreviewMB) changed = true;
      fileLimitPrefs.maxPreviewMB = d.maxPreviewMB;
      try { localStorage.setItem("mgy_max_preview_mb", String(d.maxPreviewMB)); } catch (_) {}
    }
    if (typeof d.maxDownloadMB === "number" && d.maxDownloadMB >= 0) {
      if (fileLimitPrefs.maxDownloadMB !== d.maxDownloadMB) changed = true;
      fileLimitPrefs.maxDownloadMB = d.maxDownloadMB;
      try { localStorage.setItem("mgy_max_download_mb", String(d.maxDownloadMB)); } catch (_) {}
    }
    return changed;
  }

  async function pullFileLimitsFromGateway() {
    try {
      const res = await fetch("/gateway/file-limits", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      const changed = applyFileLimitStateFromServer(d);
      if (changed && typeof cockpitState !== "undefined" && cockpitState.tab === "system") {
        const modal = document.getElementById("mgy-pt-modal");
        if (modal) renderCockpitBody(modal, { resetScroll: false });
      } else {
        syncFileLimitSelects();
      }
    } catch (_) {}
  }

  async function pushFileLimitsToGateway(patch) {
    if (typeof patch.maxUploadMB === "number") {
      fileLimitPrefs.maxUploadMB = patch.maxUploadMB;
      try { localStorage.setItem("mgy_max_upload_mb", String(patch.maxUploadMB)); } catch (_) {}
    }
    if (typeof patch.maxPreviewMB === "number") {
      fileLimitPrefs.maxPreviewMB = patch.maxPreviewMB;
      try { localStorage.setItem("mgy_max_preview_mb", String(patch.maxPreviewMB)); } catch (_) {}
    }
    if (typeof patch.maxDownloadMB === "number") {
      fileLimitPrefs.maxDownloadMB = patch.maxDownloadMB;
      try { localStorage.setItem("mgy_max_download_mb", String(patch.maxDownloadMB)); } catch (_) {}
    }
    try {
      const res = await fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) return false;
      try {
        const d = await res.json();
        applyFileLimitStateFromServer(d);
      } catch (_) {}
      if (typeof cockpitState !== "undefined" && cockpitState.tab === "system") {
        const modal = document.getElementById("mgy-pt-modal");
        if (modal) renderCockpitBody(modal, { resetScroll: false });
      }
      return true;
    } catch (_) {
      return false;
    }
  }

  window.__mgyUploadLimitMB = function() {
    const raw = Number(fileLimitPrefs.maxUploadMB);
    const onRelay = isRelayOriginDesktop();
    if (!Number.isFinite(raw) || raw <= 0) {
      return onRelay ? RELAY_MAX_SINGLE_FILE_MB : 0;
    }
    return onRelay ? Math.min(raw, RELAY_MAX_SINGLE_FILE_MB) : raw;
  };

  window.__mgyUploadLimitBytes = function() {
    const mb = window.__mgyUploadLimitMB();
    if (!Number.isFinite(mb) || mb <= 0) return Number.MAX_SAFE_INTEGER;
    return mb * 1024 * 1024;
  };

  window.__mgyUploadBlockedMsg = function(sizeBytes, capBytes) {
    const sizeMB = Math.max(1, Math.ceil((Number(sizeBytes) || 0) / 1048576));
    const onRelay = isRelayOriginDesktop();
    const raw = Number(fileLimitPrefs.maxUploadMB);
    if (onRelay && (!Number.isFinite(raw) || raw <= 0 || raw > RELAY_MAX_SINGLE_FILE_MB) && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return T.relayUploadBlockedMsg(sizeMB);
    }
    const capMB = Math.max(1, Math.round((Number(capBytes) || 20 * 1048576) / 1048576));
    return T.uploadBlockedMsg(sizeMB, capMB);
  };

  window.__mgyPreviewLimitBytes = function(isMedia) {
    const raw = Number(fileLimitPrefs.maxPreviewMB);
    const maxDlMB = Number(fileLimitPrefs.maxDownloadMB) || 0;
    const onRelay = isRelayOriginDesktop();
    // 0 means unlimited on direct connections (localhost / LAN / public IP reverse proxy);
    // E2EE Relay always enforces its 64MB single-response protocol ceiling.
    if (!Number.isFinite(raw) || raw <= 0) {
      if (onRelay) {
        const relayCap = maxDlMB > 0 ? Math.min(maxDlMB, RELAY_MAX_SINGLE_FILE_MB) : RELAY_MAX_SINGLE_FILE_MB;
        return relayCap * 1024 * 1024;
      }
      if (maxDlMB > 0) return maxDlMB * 1024 * 1024;
      return Number.MAX_SAFE_INTEGER;
    }
    let tierMB = isMedia && raw >= 20 ? Math.max(raw, DEFAULT_MEDIA_PREVIEW_MB) : raw;
    if (maxDlMB > 0) tierMB = Math.min(tierMB, maxDlMB);
    const eff = onRelay ? Math.min(tierMB, RELAY_MAX_SINGLE_FILE_MB) : tierMB;
    return eff * 1024 * 1024;
  };

  function buildGatewayRawInlineUrl(rawUri, convId, mtime) {
    let clean = String(rawUri || "").trim();
    if (!clean) return "";
    try {
      if (clean.startsWith("file://")) {
        clean = decodeURIComponent(clean.slice(7));
      } else if (/^[a-z0-9+.-]+:\/\//i.test(clean) && !clean.startsWith("http://") && !clean.startsWith("https://")) {
        const u = new URL(clean);
        clean = decodeURIComponent(u.pathname || "");
      }
    } catch (_) {}
    clean = clean.split("#")[0].split("?")[0];
    if (!clean) return "";
    const params = new URLSearchParams();
    params.set("uri", clean);
    const cid = convId || getActiveCascadeId() || "";
    if (cid) params.set("cascade_id", cid);
    if (mtime != null && String(mtime) !== "") params.set("v", String(mtime));
    return `/api/v1/files/raw?${params.toString()}`;
  }

  // Zero-RAM HTTP Range streaming for local audio/video, large raster images (>4MB), and
  // non-previewable archives/binaries on direct connections (localhost / LAN / public IP reverse proxy).
  // Verified with a fast HEAD probe so remote SSH/VM paths or paths outside allowlist gracefully
  // fall back to upstream readFile without breaking anything.
  window.__mgyResolveDirectMediaUrl = async function(uriObj, convId, statObj) {
    try {
      if (isRelayOriginDesktop() || !uriObj) return null;
      const isObj = typeof uriObj === "object";
      if (isObj) {
        if (uriObj.scheme && uriObj.scheme !== "file") return null;
        if (uriObj.authority) return null;
      }
      const rawStr = typeof uriObj === "string"
        ? uriObj
        : (typeof uriObj.toString === "function" ? uriObj.toString() : String(uriObj.path || ""));
      if (!rawStr) return null;
      if (/^[a-z0-9+.-]+:\/\//i.test(rawStr) && !rawStr.startsWith("file:///")) return null;
      const cleanPath = (isObj && typeof uriObj.path === "string" ? uriObj.path : rawStr).split("#")[0].split("?")[0];
      const isStreamMedia = DIRECT_STREAM_MEDIA_RE.test(cleanPath);
      const isLargeImage = DIRECT_STREAM_IMAGE_RE.test(cleanPath) && statObj && !statObj.content && Number(statObj.size || 0) > 4 * 1024 * 1024;
      const isArchiveBin = DIRECT_STREAM_ARCHIVE_BIN_RE.test(cleanPath);
      if (!isStreamMedia && !isLargeImage && !isArchiveBin) return null;
      const url = buildGatewayRawInlineUrl(rawStr, convId, statObj && statObj.mtime);
      if (!url) return null;
      const res = await fetch(url, { method: "HEAD", credentials: "same-origin" });
      if (!res || !res.ok) return null;
      return url;
    } catch (_) {
      return null;
    }
  };

  window.__mgyPreviewBlockedMsg = function(sizeBytes, capBytes) {
    const sizeMB = Math.max(1, Math.ceil((Number(sizeBytes) || 0) / 1048576));
    if (isRelayOriginDesktop() && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return T.relayDownloadBlockedMsg(sizeMB);
    }
    const capMB = Math.max(1, Math.round((Number(capBytes) || 20 * 1048576) / 1048576));
    return T.previewBlockedMsg(sizeMB, capMB);
  };

  function buildGatewayRawDownloadUrl(rawUri, convId) {
    let clean = String(rawUri || "").trim();
    if (!clean) return "";
    // Only intercept local filesystem URIs (file:///) or plain local paths (POSIX / Windows drive);
    // reject remote/virtual schemes (vscode-remote://, ssh://, blob:, data:, untitled:, http(s):) so upstream downloadBlob handles them.
    const isFileTripleSlash = /^file:\/\/\//i.test(clean);
    const isWinDrivePath = /^[a-z]:(?:[\\/]|$)/i.test(clean);
    if (!isFileTripleSlash && !isWinDrivePath && /^[a-z][a-z0-9+.-]*:/i.test(clean)) {
      return "";
    }
    // Strip raw URL fragment/query BEFORE percent-decoding so filenames containing %23 ('#') or %3F ('?') stay intact.
    clean = clean.split("#")[0].split("?")[0];
    try {
      if (isFileTripleSlash) {
        clean = decodeURIComponent(clean.slice(7));
      }
    } catch (_) {}
    if (!clean) return "";
    const params = new URLSearchParams();
    params.set("uri", clean);
    const cid = (typeof convId === "string" ? convId.trim() : "") || getActiveCascadeId() || "";
    if (cid) params.set("cascade_id", cid);
    params.set("download", "1");
    return `/api/v1/files/raw?${params.toString()}`;
  }

  window.__mgyTriggerDirectDownload = function(rawUri, convId, knownSizeBytes) {
    const dlUrl = buildGatewayRawDownloadUrl(rawUri, convId);
    if (!dlUrl) return false;
    const sizeBytes = Number(knownSizeBytes) || 0;
    const maxDlMB = Number(fileLimitPrefs.maxDownloadMB) || 0;
    const onRelay = isRelayOriginDesktop();
    if (onRelay) {
      if (maxDlMB > 0 && maxDlMB < RELAY_MAX_SINGLE_FILE_MB && sizeBytes > maxDlMB * 1048576) {
        const sizeMB = Math.ceil(sizeBytes / 1048576);
        showInAppToast("error", T.notifErrorTitle, T.downloadBlockedMsg(sizeMB, maxDlMB), "");
        return true;
      }
      if (sizeBytes > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
        const sizeMB = Math.ceil(sizeBytes / 1048576);
        showInAppToast("error", T.notifErrorTitle, T.relayDownloadBlockedMsg(sizeMB), "");
        return true;
      }
    } else if (maxDlMB > 0 && sizeBytes > maxDlMB * 1048576) {
      const sizeMB = Math.ceil(sizeBytes / 1048576);
      showInAppToast("error", T.notifErrorTitle, T.downloadBlockedMsg(sizeMB, maxDlMB), "");
      return true;
    }
    const a = document.createElement("a");
    a.href = dlUrl;
    a.setAttribute("download", "");
    a.rel = "noopener";
    a.style.display = "none";
    document.body.appendChild(a);
    a.click();
    setTimeout(() => a.remove(), 1000);
    return true;
  };

  window.__mgyRenderDirectDownloadBtn = function(ReactObj, rawUri, convId, sizeBytes) {
    if (!ReactObj || typeof ReactObj.createElement !== "function" || !rawUri) return null;
    if (isRelayOriginDesktop() && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return null;
    }
    const sizeMB = sizeBytes > 0 ? Math.max(1, Math.ceil(Number(sizeBytes) / 1048576)) : 0;
    return ReactObj.createElement(
      "button",
      {
        type: "button",
        onClick: (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          window.__mgyTriggerDirectDownload(rawUri, convId, sizeBytes);
        },
        style: {
          marginTop: "14px",
          height: "32px",
          padding: "0 14px",
          borderRadius: "var(--agy-radius-field, 18px)",
          border: "1px solid var(--mgy-border, #e4e4e7)",
          background: "var(--mgy-accent, #0f766e)",
          color: "var(--primary-foreground, #ffffff)",
          fontSize: "var(--mgy-fs-sm)",
          fontWeight: 500,
          cursor: "pointer",
          display: "inline-flex",
          alignItems: "center",
          gap: "6px"
        }
      },
      T.directDownloadBtn(sizeMB)
    );
  };

  // ---- Feature 3: Unified AnGe-Gravity Control Center (Accounts, Tokens, AI, System) ----

  const IS_SETTINGS_EMBED_MODE = (() => {
    try {
      return new URLSearchParams(location.search || "").get("mgy_settings_embed") === "antigravity";
    } catch (_) {
      return false;
    }
  })();

  const nativeHostState = {
    allowNativeClick: false,
    closeBtnRef: null,
    hostWrapRef: null,
    watchTimer: null,
    observer: null
  };

  const cockpitState = {
    topTab: "gateway", // "gateway" | "antigravity" | "chatgpt"
    gatewaySubTab: "engines",
    agSubMode: "native", // "native" | "projects" | "enhanced"
    gatewayPort: (() => {
      if (window.__mgyGatewayPort) return String(window.__mgyGatewayPort);
      return location.port || "58900";
    })(),
    enginesStatusLoaded: false,
    tab: "accounts", // "accounts" | "tokens" | "ai" | "memories" | "ai_logs" | "remote_agents" | "remote_plugins" | "projects_archive"
    quotas: null,
    autoSwitch: null,
    tokenHistory: null,
    gatewayVersion: "",
    uiPrefs: null,
    loadingQuotas: false,
    loadingTokens: false,
    switchingId: "",
    confirmSwitchId: "",
    savingAutoSwitch: false,
    pendingPrefsPatches: 0,
    syncPillTimer: null,
    loadedTabs: Object.create(null),
    memories: {
      loading: false,
      items: [],
      nativeEnabled: false,
      nativeScopes: [],
      memoryRoot: "",
      scopeFilter: "all",
      query: "",
      selectedId: "",
      creating: false,
      draftTitle: "",
      draftScope: "user",
      draftPath: "",
      draftContent: "",
      draftSource: "native",
      draftEtag: "",
      saving: false,
      deleting: false,
      confirmDeleteId: "",
      confirmClearScope: "",
      conflictMsg: "",
      error: ""
    },
    projectsArchive: {
      loading: false,
      items: [],
      busyId: "",
      showArchived: true,
      error: ""
    },
    about: {
      loading: false,
      checkedOnce: false,
      data: null,
      error: "",
      confirmGatewayApply: false,
      gatewayApplying: false,
      reconnecting: false,
      reconnectMessage: "",
      upgradedToVersion: "",
      pollTimer: null,
      androidUpdate: {
        state: "idle", // "idle" | "downloading" | "verifying" | "permission_required" | "installing" | "error"
        progress: 0,
        downloadedBytes: 0,
        totalBytes: 0,
        version: "",
        message: "",
        error: ""
      }
    },
    remoteAgents: {
      loading: false,
      supported: true,
      agents: [],
      unreadStates: [],
      invitations: [],
      explicitMembershipEnabled: false,
      busyKey: "",
      presenceAgentId: "",
      presenceSessionId: "",
      presenceData: null,
      avatarPrompt: "",
      avatarColor: "#0F766E",
      avatarIcons: [],
      quotaAgentId: "",
      quotaReason: "",
      quotaResult: null,
      cancelAgentId: "",
      cancelSessionId: "",
      cancelMessageId: "",
      error: ""
    },
    remotePlugins: {
      loading: false,
      supported: true,
      plugins: [],
      sessionValid: false,
      sessionError: "",
      userScope: "",
      busyKey: "",
      tokenCheckMap: Object.create(null),
      error: ""
    },
    maskEmail: (() => {
      try { return localStorage.getItem("mgy_cockpit_mask_email") === "1"; } catch (_) { return false; }
    })()
  };

  function getLiveCockpitModal() {
    const el = document.getElementById("mgy-pt-modal");
    return el && el.isConnected ? el : null;
  }

  function flashCockpitSyncPill(msg, isError) {
    const modal = getLiveCockpitModal();
    if (!modal) return;
    const pill = modal.querySelector("[data-ck-sync-pill]");
    if (!pill) return;
    pill.textContent = msg || (IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步");
    pill.classList.toggle("err", !!isError);
    pill.classList.add("show");
    if (cockpitState.syncPillTimer) clearTimeout(cockpitState.syncPillTimer);
    cockpitState.syncPillTimer = setTimeout(() => {
      cockpitState.syncPillTimer = null;
      const livePill = document.querySelector("#mgy-pt-modal [data-ck-sync-pill]");
      if (livePill) livePill.classList.remove("show");
    }, isError ? 2600 : 1600);
  }

  window.__mgyFlashCenterSyncPill = flashCockpitSyncPill;

  async function loadUIPreferences() {
    try {
      const res = await fetch("/gateway/ui-preferences", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      if (!d || typeof d !== "object") return;
      if (cockpitState.pendingPrefsPatches > 0) return;
      const prevMask = cockpitState.maskEmail;
      cockpitState.uiPrefs = d;
      if (typeof d.cockpitEmailMasked === "boolean" && Number(d.updatedAtMs) > 0) {
        cockpitState.maskEmail = d.cockpitEmailMasked;
        try { localStorage.setItem("mgy_cockpit_mask_email", d.cockpitEmailMasked ? "1" : "0"); } catch (_) {}
      }
      const modal = getLiveCockpitModal();
      if (!modal) return;
      updateCockpitChrome(modal);
      if (cockpitState.tab === "accounts" && prevMask !== cockpitState.maskEmail) {
        renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  async function patchUIPreferences(patch, opts) {
    const silentRender = !!(opts && opts.silentRender);
    const prevPrefs = cockpitState.uiPrefs ? Object.assign({}, cockpitState.uiPrefs) : null;
    const prevMask = cockpitState.maskEmail;
    cockpitState.uiPrefs = Object.assign({}, cockpitState.uiPrefs || {}, patch);
    if (typeof patch.cockpitEmailMasked === "boolean") {
      cockpitState.maskEmail = patch.cockpitEmailMasked;
      try { localStorage.setItem("mgy_cockpit_mask_email", patch.cockpitEmailMasked ? "1" : "0"); } catch (_) {}
    }
    const modalNow = getLiveCockpitModal();
    if (modalNow) {
      updateCockpitChrome(modalNow);
      if (!silentRender && cockpitState.tab === "accounts") {
        renderCockpitBody(modalNow, { resetScroll: false });
      }
    }
    cockpitState.pendingPrefsPatches++;
    try {
      const res = await fetch("/gateway/ui-preferences", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const updated = await res.json().catch(() => null);
      if (cockpitState.pendingPrefsPatches <= 1 && updated && typeof updated === "object") {
        cockpitState.uiPrefs = updated;
      }
      flashCockpitSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
    } catch (_) {
      if (cockpitState.pendingPrefsPatches <= 1) {
        if (prevPrefs) cockpitState.uiPrefs = prevPrefs;
        cockpitState.maskEmail = prevMask;
        try { localStorage.setItem("mgy_cockpit_mask_email", prevMask ? "1" : "0"); } catch (__) {}
        const liveModal = getLiveCockpitModal();
        if (liveModal) {
          updateCockpitChrome(liveModal);
          if (cockpitState.tab === "accounts") {
            renderCockpitBody(liveModal, { resetScroll: false });
          }
        }
      }
      const errMsg = IS_EN ? "Sync failed" : IS_TR ? "Eşitleme başarısız" : IS_JA ? "同期失敗" : IS_ZH_HANT ? "同步失敗" : "同步失败";
      flashCockpitSyncPill(errMsg, true);
    } finally {
      cockpitState.pendingPrefsPatches = Math.max(0, cockpitState.pendingPrefsPatches - 1);
    }
  }

  function renderFileLimitsCardHtml() {
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    const secTitle = pick("文件上传、预览与下载上限", "檔案上傳、預覽與下載上限", "File Upload, Preview & Download Limits", "ファイルアップロード・プレビュー・ダウンロード上限", "Dosya Yükleme, Önizleme ve İndirme Sınırları");
    const upValues = [20, 50, 100, 200, 500, 1024, 2048, 0];
    if (fileLimitPrefs.maxUploadMB > 0 && !upValues.includes(fileLimitPrefs.maxUploadMB)) {
      upValues.splice(upValues.length - 1, 0, fileLimitPrefs.maxUploadMB);
      const nonZeroUp = upValues.filter((v) => v > 0).sort((a, b) => a - b);
      upValues.length = 0;
      upValues.push(...nonZeroUp, 0);
    }
    const prevOpts = [10, 20, 32, 50, 64, 100, 200, 0];
    if (fileLimitPrefs.maxPreviewMB > 0 && !prevOpts.includes(fileLimitPrefs.maxPreviewMB)) {
      prevOpts.splice(prevOpts.length - 1, 0, fileLimitPrefs.maxPreviewMB);
      const nonZeroPrev = prevOpts.filter((v) => v > 0).sort((a, b) => a - b);
      prevOpts.length = 0;
      prevOpts.push(...nonZeroPrev, 0);
    }
    const dlValues = [20, 32, 50, 64, 200, 500, 1024, 2048, 0];
    if (fileLimitPrefs.maxDownloadMB > 0 && !dlValues.includes(fileLimitPrefs.maxDownloadMB)) {
      dlValues.splice(dlValues.length - 1, 0, fileLimitPrefs.maxDownloadMB);
      const nonZero = dlValues.filter((v) => v > 0).sort((a, b) => a - b);
      dlValues.length = 0;
      dlValues.push(...nonZero, 0);
    }
    const dlOpts = dlValues.map((v) => ({ v, l: formatFileLimitOption(v, true) }));
    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.fileUploadTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.fileUploadDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-fl-sel="maxUploadMB">
            ${upValues.map((v) => `<option value="${v}"${fileLimitPrefs.maxUploadMB === v ? " selected" : ""}>${esc(formatFileLimitOption(v, true))}</option>`).join("")}
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.filePreviewTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.filePreviewDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-fl-sel="maxPreviewMB">
            ${prevOpts.map((v) => `<option value="${v}"${fileLimitPrefs.maxPreviewMB === v ? " selected" : ""}>${esc(formatFileLimitOption(v, false))}</option>`).join("")}
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.fileDownloadTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.fileDownloadDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-fl-sel="maxDownloadMB">
            ${dlOpts.map((o) => `<option value="${o.v}"${fileLimitPrefs.maxDownloadMB === o.v ? " selected" : ""}>${esc(o.l)}</option>`).join("")}
          </select>
        </div>
      </div>
    `;
  }

  function bindFileLimitEvents(container) {
    if (!container) return;
    container.querySelectorAll("[data-fl-sel]").forEach((sel) => {
      sel.addEventListener("change", async () => {
        const key = sel.getAttribute("data-fl-sel");
        const patch = {};
        patch[key] = Number(sel.value);
        const ok = await pushFileLimitsToGateway(patch);
        flashCockpitSyncPill(
          ok
            ? (IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步")
            : (IS_EN ? "Sync failed" : IS_TR ? "Eşitleme başarısız" : IS_JA ? "同期失敗" : IS_ZH_HANT ? "同步失敗" : "同步失败"),
          !ok
        );
      });
    });
  }

  function calcWeeklyPaceBadge(weeklyBucket) {
    if (!weeklyBucket || typeof weeklyBucket.remaining_percent !== "number" || !weeklyBucket.reset_time) return null;
    const resetMs = Date.parse(weeklyBucket.reset_time);
    if (!Number.isFinite(resetMs)) return null;
    const remSec = Math.max(0, (resetMs - serverNow()) / 1000);
    const weekSec = 7 * 86400;
    if (remSec <= 0 || remSec > weekSec) return null;
    const idealRemainingPct = (remSec / weekSec) * 100;
    const diff = weeklyBucket.remaining_percent - idealRemainingPct;
    const healthy = diff >= -8;
    return {
      healthy: healthy,
      label: healthy ? T.paceOk : T.paceFast
    };
  }

  function ensureTabDataLoaded(tab) {
    if (tab === "accounts") {
      if (!cockpitState.loadedTabs.accounts) {
        cockpitState.loadedTabs.accounts = true;
        loadCockpitQuotas(false);
        loadAutoSwitchConfig();
        if (!cockpitState.uiPrefs) loadUIPreferences();
      }
    } else if (tab === "tokens") {
      if (!cockpitState.loadedTabs.tokens) {
        cockpitState.loadedTabs.tokens = true;
        loadTokenHistory(false);
      }
    } else if (tab === "memories") {
      if (!cockpitState.loadedTabs.memories) {
        cockpitState.loadedTabs.memories = true;
        loadV240Memories(false);
      }
    } else if (tab === "projects_archive") {
      if (!cockpitState.loadedTabs.projects_archive) {
        cockpitState.loadedTabs.projects_archive = true;
        loadV240ProjectsArchive(false);
      }
    } else if (tab === "remote_agents") {
      if (!cockpitState.loadedTabs.remote_agents) {
        cockpitState.loadedTabs.remote_agents = true;
        loadV240RemoteAgents(false);
      }
    } else if (tab === "remote_plugins") {
      if (!cockpitState.loadedTabs.remote_plugins) {
        cockpitState.loadedTabs.remote_plugins = true;
        loadV240RemotePlugins(false);
      }
    } else if (tab === "system") {
      if (!cockpitState.loadedTabs.system) {
        cockpitState.loadedTabs.system = true;
        pullFileLimitsFromGateway();
      }
    } else if (tab === "about") {
      syncAndroidUpdateStateFromNative();
      if (!cockpitState.loadedTabs.about) {
        cockpitState.loadedTabs.about = true;
        loadAboutUpdateStatus(false);
      }
    }
    if (!cockpitState.loadedTabs._verChecked && !cockpitState.gatewayVersion) {
      cockpitState.loadedTabs._verChecked = true;
      loadGatewayVersion();
    }
  }

  function ensureCornerRadiusVars() {
    try {
      const root = document.documentElement;
      if (!root || !root.style) return;
      if (root.style.getPropertyValue("--agy-radius-field")) return;
      let raw = 18;
      try {
        const stored = localStorage.getItem("mgy_ui_prefs_v1");
        if (stored) {
          const parsed = JSON.parse(stored);
          if (parsed && typeof parsed.globalCornerRadius === "number" && isFinite(parsed.globalCornerRadius)) {
            raw = parsed.globalCornerRadius;
          }
        }
      } catch (_) {}
      const r = Math.max(0, Math.min(32, Math.round(Number(raw))));
      const tiers = r === 0
        ? { base: 0, field: 0, card: 0, panel: 0, shell: 0, micro: 0 }
        : {
            base: r,
            field: r,
            card: r + 1,
            panel: r + 3,
            shell: Math.min(42, (r + 3) + Math.min(9, Math.max(4, Math.round(r * 0.45)))),
            micro: Math.min(8, Math.max(4, Math.round(r * 0.45)))
          };
      root.style.setProperty("--agy-radius-base", tiers.base + "px");
      root.style.setProperty("--agy-radius-field", tiers.field + "px");
      root.style.setProperty("--agy-radius-card", tiers.card + "px");
      root.style.setProperty("--agy-radius-panel", tiers.panel + "px");
      root.style.setProperty("--agy-radius-shell", tiers.shell + "px");
      root.style.setProperty("--agy-radius-micro", tiers.micro + "px");
    } catch (_) {}
  }

  let activeCustomSelect = null;
  let desktopDismissShield = null;
  let desktopShieldSeq = 0;
  let dismissShieldTouchEndBound = false;
  let dismissShieldTimer = 0;

  function unbindDismissShieldTouchEnd() {
    if (!dismissShieldTouchEndBound) return;
    dismissShieldTouchEndBound = false;
    if (typeof document.removeEventListener === "function") {
      document.removeEventListener("touchend", swallowDesktopGestureEnd, true);
    }
  }

  function clearDesktopDismissShield() {
    if (dismissShieldTimer) {
      clearTimeout(dismissShieldTimer);
      dismissShieldTimer = 0;
    }
    desktopDismissShield = null;
    unbindDismissShieldTouchEnd();
  }

  function scheduleDismissShieldExpiry(ms) {
    if (dismissShieldTimer) {
      clearTimeout(dismissShieldTimer);
    }
    dismissShieldTimer = setTimeout(() => {
      dismissShieldTimer = 0;
      if (desktopDismissShield && Date.now() > desktopDismissShield.until) {
        desktopDismissShield = null;
        unbindDismissShieldTouchEnd();
      } else if (!desktopDismissShield) {
        unbindDismissShieldTouchEnd();
      }
    }, Math.max(50, ms + 30));
  }

  function swallowDesktopGestureEnd(ev) {
    if (!isDesktopShieldActive()) {
      unbindDismissShieldTouchEnd();
      return;
    }
    desktopDismissShield.ended = true;
    desktopDismissShield.until = Date.now() + 420;
    // Once touchend is swallowed, unbind non-passive touchend immediately so subsequent taps stay compositor-friendly
    if (ev && ev.type === "touchend") {
      unbindDismissShieldTouchEnd();
    }
    scheduleDismissShieldExpiry(420);
    if (ev.cancelable !== false) ev.preventDefault();
    ev.stopPropagation();
    ev.stopImmediatePropagation();
  }

  function bindDismissShieldTouchEnd() {
    if (dismissShieldTouchEndBound) return;
    dismissShieldTouchEndBound = true;
    document.addEventListener("touchend", swallowDesktopGestureEnd, { capture: true, passive: false });
  }

  function armDesktopDismissShield(ev, opts) {
    const ms = opts && Number(opts.ms) > 0 ? Number(opts.ms) : 420;
    desktopDismissShield = {
      seq: desktopShieldSeq,
      ended: Boolean(opts && opts.ended),
      until: Date.now() + ms,
    };
    if (!desktopDismissShield.ended) {
      bindDismissShieldTouchEnd();
    }
    scheduleDismissShieldExpiry(ms);
    if (ev) {
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
    }
  }

  function isDesktopShieldActive() {
    if (!desktopDismissShield) {
      unbindDismissShieldTouchEnd();
      return false;
    }
    if (Date.now() > desktopDismissShield.until) {
      clearDesktopDismissShield();
      return false;
    }
    return desktopDismissShield.seq === desktopShieldSeq;
  }

  function closeCustomSelectPopover() {
    if (!activeCustomSelect) {
      const stale = document.getElementById("mgy-sc-select-popover");
      if (stale) stale.remove();
      return;
    }
    const st = activeCustomSelect;
    activeCustomSelect = null;
    if (st.popover && st.popover.isConnected) st.popover.remove();
    if (st.trigger) {
      st.trigger.classList.remove("is-open");
      st.trigger.setAttribute("aria-expanded", "false");
    }
    if (st.cleanup) {
      try { st.cleanup(); } catch (_) {}
    }
  }

  function syncCustomSelectTrigger(sel, trigger) {
    if (!sel || !trigger) return;
    const opt = sel.options && sel.selectedIndex >= 0 ? sel.options[sel.selectedIndex] : null;
    const lblEl = trigger.querySelector(".mgy-sc-select-label");
    if (lblEl) lblEl.textContent = opt ? opt.textContent : "";
    trigger.disabled = !!sel.disabled;
  }

  function setNativeSelectValue(sel, nextVal) {
    if (!sel) return;
    const desc = typeof HTMLSelectElement !== "undefined"
      ? Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value")
      : null;
    if (desc && typeof desc.set === "function") {
      desc.set.call(sel, nextVal);
    } else {
      sel.value = nextVal;
    }
  }

  function resolveSelectAnchor(sel, trigger) {
    if (trigger && trigger !== sel) return trigger;
    if (!sel) return trigger;
    try {
      const cs = getComputedStyle(sel);
      if (parseFloat(cs.opacity) <= 0.05 && sel.parentElement) {
        return sel.parentElement;
      }
    } catch (_) {}
    return sel;
  }

  function openCustomSelectPopover(sel, trigger) {
    if (!sel || !trigger || sel.disabled) return;
    hideGlobalTooltip();
    if (activeCustomSelect && activeCustomSelect.select === sel) {
      closeCustomSelectPopover();
      return;
    }
    closeCustomSelectPopover();
    ensureStyles();
    ensureCornerRadiusVars();

    const anchorEl = resolveSelectAnchor(sel, trigger);
    const pop = document.createElement("div");
    pop.id = "mgy-sc-select-popover";
    pop.setAttribute("role", "listbox");
    pop.setAttribute("data-mgy-ai-ui", "1");

    const opts = Array.from(sel.options || []);
    opts.forEach((opt) => {
      const item = document.createElement("button");
      item.type = "button";
      item.className = "mgy-sc-select-option" + (opt.value === sel.value ? " is-selected" : "");
      item.setAttribute("role", "option");
      item.setAttribute("aria-selected", opt.value === sel.value ? "true" : "false");
      item.disabled = !!opt.disabled;
      const textSpan = document.createElement("span");
      textSpan.textContent = opt.textContent || "";
      textSpan.style.cssText = "flex:1 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
      item.appendChild(textSpan);
      if (opt.value === sel.value) {
        const chk = document.createElement("span");
        chk.style.cssText = "display:inline-flex;align-items:center;flex:0 0 auto;color:var(--mgy-ink);";
        chk.innerHTML = ICONS.check;
        item.appendChild(chk);
      }
      item.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const changed = sel.value !== opt.value;
        setNativeSelectValue(sel, opt.value);
        if (trigger !== sel) syncCustomSelectTrigger(sel, trigger);
        closeCustomSelectPopover();
        if (changed) {
          sel.dispatchEvent(new Event("input", { bubbles: true }));
          sel.dispatchEvent(new Event("change", { bubbles: true }));
        }
        try { (trigger || sel).focus({ preventScroll: true }); } catch (_) {}
      });
      pop.appendChild(item);
    });

    document.body.appendChild(pop);
    const trRect = anchorEl.getBoundingClientRect();
    const minW = Math.max(160, Math.round(trRect.width));
    pop.style.minWidth = `${minW}px`;
    const popRect = pop.getBoundingClientRect();
    const gap = 8;
    const pad = 8;
    const spaceBelow = window.innerHeight - trRect.bottom - gap - pad;
    const spaceAbove = trRect.top - gap - pad;
    let topPos = trRect.bottom + gap;
    if (popRect.height > spaceBelow && spaceAbove > spaceBelow) {
      topPos = Math.max(pad, trRect.top - gap - popRect.height);
    } else {
      topPos = Math.min(window.innerHeight - popRect.height - pad, topPos);
    }
    let leftPos = trRect.left;
    if (leftPos + popRect.width > window.innerWidth - pad) {
      leftPos = Math.max(pad, trRect.right - popRect.width);
    }
    leftPos = Math.max(pad, Math.min(window.innerWidth - popRect.width - pad, leftPos));
    pop.style.top = `${Math.round(topPos)}px`;
    pop.style.left = `${Math.round(leftPos)}px`;

    trigger.classList.add("is-open");
    trigger.setAttribute("aria-expanded", "true");

    const onDocPointerDown = (ev) => {
      const target = ev.target;
      if (target && (pop.contains(target) || trigger.contains(target) || anchorEl.contains(target))) return;
      closeCustomSelectPopover();
      armDesktopDismissShield(ev, { ended: false });
    };
    const onScroll = (ev) => {
      const t = ev && ev.target;
      if (t && pop.contains(t)) return;
      if (
        t &&
        t !== window &&
        t !== document &&
        t !== document.documentElement &&
        t !== document.body &&
        typeof t.contains === "function" &&
        !t.contains(trigger) &&
        !t.contains(anchorEl)
      ) {
        return;
      }
      closeCustomSelectPopover();
    };
    const onKeyDown = (ev) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        closeCustomSelectPopover();
        try { trigger.focus({ preventScroll: true }); } catch (_) {}
        return;
      }
      if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
        ev.preventDefault();
        const items = Array.from(pop.querySelectorAll(".mgy-sc-select-option:not(:disabled)"));
        if (!items.length) return;
        const curIdx = items.indexOf(document.activeElement);
        const dir = ev.key === "ArrowDown" ? 1 : -1;
        const nextIdx = curIdx < 0 ? (dir > 0 ? 0 : items.length - 1) : (curIdx + dir + items.length) % items.length;
        try { items[nextIdx].focus({ preventScroll: true }); } catch (_) {}
      }
    };
    const onResize = () => closeCustomSelectPopover();

    document.addEventListener("pointerdown", onDocPointerDown, true);
    window.addEventListener("scroll", onScroll, true);
    document.addEventListener("keydown", onKeyDown, true);
    window.addEventListener("resize", onResize, { passive: true });

    activeCustomSelect = {
      select: sel,
      trigger: trigger,
      popover: pop,
      cleanup: () => {
        document.removeEventListener("pointerdown", onDocPointerDown, true);
        window.removeEventListener("scroll", onScroll, true);
        document.removeEventListener("keydown", onKeyDown, true);
        window.removeEventListener("resize", onResize);
      }
    };

    const selectedBtn = pop.querySelector(".mgy-sc-select-option.is-selected");
    if (selectedBtn && typeof selectedBtn.scrollIntoView === "function") {
      try { selectedBtn.scrollIntoView({ block: "nearest" }); } catch (_) {}
    }
  }

  function enhanceCustomSelects(root) {
    if (!root || !root.querySelectorAll) return;
    const selects = root.querySelectorAll("select.mgy-sc-select, select.mgy-ai-select");
    selects.forEach((sel) => {
      if (sel.dataset.mgyCustomSel === "1") {
        const nextTrig = sel.nextElementSibling;
        if (nextTrig && nextTrig.classList.contains("mgy-sc-select-trigger")) {
          syncCustomSelectTrigger(sel, nextTrig);
        }
        return;
      }
      sel.dataset.mgyCustomSel = "1";
      sel.classList.add("mgy-sc-select-native-hidden");
      sel.tabIndex = -1;
      sel.setAttribute("aria-hidden", "true");

      const trigger = document.createElement("button");
      trigger.type = "button";
      trigger.className = "mgy-sc-select-trigger";
      trigger.setAttribute("aria-haspopup", "listbox");
      trigger.setAttribute("aria-expanded", "false");
      const inlineWidth = String(sel.style && sel.style.width || "").trim();
      if (inlineWidth && inlineWidth !== "100%") {
        const pxMatch = inlineWidth.match(/^(\d+(?:\.\d+)?)px$/i);
        if (pxMatch) {
          const scaledW = `calc(${pxMatch[1]}px * var(--app-font-scale, 1))`;
          trigger.style.width = scaledW;
          trigger.style.minWidth = scaledW;
        } else {
          trigger.style.width = inlineWidth;
        }
        trigger.style.maxWidth = "100%";
      }
      trigger.innerHTML = `<span class="mgy-sc-select-label"></span><span class="mgy-sc-select-chevron">${ICONS.chevronDownSm}</span>`;
      syncCustomSelectTrigger(sel, trigger);

      trigger.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openCustomSelectPopover(sel, trigger);
      });
      sel.addEventListener("change", () => {
        syncCustomSelectTrigger(sel, trigger);
      });

      if (sel.parentNode) {
        sel.parentNode.insertBefore(trigger, sel.nextSibling);
      }
    });
  }

  window.__mgyEnhanceCustomSelects = enhanceCustomSelects;

  let nativeSelectInterceptorInstalled = false;
  function isInterceptableNativeSelect(el) {
    if (!el || el.tagName !== "SELECT") return false;
    if (el.disabled || el.multiple || (Number(el.size) || 0) > 1) return false;
    if (el.classList && el.classList.contains("mgy-sc-select-native-hidden")) return false;
    return true;
  }

  function installGlobalNativeSelectInterceptor() {
    if (nativeSelectInterceptorInstalled) return;
    nativeSelectInterceptorInstalled = true;
    const handlePointer = (ev) => {
      if (ev.button && ev.button !== 0) return;
      const target = ev.target;
      if (!isInterceptableNativeSelect(target)) return;
      ev.preventDefault();
      ev.stopPropagation();
      openCustomSelectPopover(target, target);
    };
    document.addEventListener("mousedown", handlePointer, true);
    document.addEventListener("keydown", (ev) => {
      const target = ev.target;
      if (!isInterceptableNativeSelect(target)) return;
      if (ev.key === "Enter" || ev.key === " " || ev.key === "ArrowDown" || ev.key === "ArrowUp") {
        ev.preventDefault();
        ev.stopPropagation();
        openCustomSelectPopover(target, target);
      }
    }, true);
  }

  let overlayScrollbarGuardInstalled = false;

  function installOverlayScrollbarGuard() {
    if (overlayScrollbarGuardInstalled) return;
    overlayScrollbarGuardInstalled = true;
    const recentTargets = [];
    const sbTargetMap = new WeakMap();
    let rafId = 0;
    let pendingScrollAncestor = null;

    const rememberTarget = (el) => {
      if (!(el instanceof HTMLElement)) return;
      if (el === document.documentElement || el === document.body) return;
      if (el.hasAttribute("data-overlay-scrollbar-track")) return;
      const idx = recentTargets.indexOf(el);
      if (idx !== -1) recentTargets.splice(idx, 1);
      recentTargets.unshift(el);
      if (recentTargets.length > 24) recentTargets.length = 24;
    };

    const expectedScrollbarGeom = (el, isHoriz) => {
      const r = el.getBoundingClientRect();
      if (isHoriz) {
        return {
          top: r.top + el.clientTop + (el.clientHeight || r.height) - 14,
          left: r.left + el.clientLeft + 2,
          len: Math.max(0, el.clientWidth - 4),
        };
      }
      return {
        top: r.top + el.clientTop + 2,
        left: r.left + el.clientLeft + (el.clientWidth || r.width) - 14,
        len: Math.max(0, el.clientHeight - 4),
      };
    };

    const matchTargetForScrollbar = (sb, isHoriz) => {
      const cached = sbTargetMap.get(sb);
      if (cached && cached.isConnected) return cached;
      const sbTop = parseFloat(sb.style.top);
      const sbLeft = parseFloat(sb.style.left);
      const sbLen = parseFloat(isHoriz ? sb.style.width : sb.style.height);
      if (!Number.isFinite(sbTop) || !Number.isFinite(sbLeft)) return null;
      const tryList = (candidates) => {
        let best = null;
        let bestScore = Infinity;
        for (const el of candidates) {
          if (!el || !el.isConnected) continue;
          const g = expectedScrollbarGeom(el, isHoriz);
          const dTop = Math.abs(g.top - sbTop);
          const dLeft = Math.abs(g.left - sbLeft);
          const dLen = Number.isFinite(sbLen) ? Math.abs(g.len - sbLen) : 0;
          if (dTop <= 4 && dLeft <= 4 && dLen <= 4) {
            const score = dTop + dLeft + dLen;
            if (score < bestScore) {
              bestScore = score;
              best = el;
            }
          }
        }
        return best;
      };
      let found = tryList(recentTargets);
      if (!found && typeof document.elementsFromPoint === "function") {
        const probeX = Math.max(1, Math.min(window.innerWidth - 2, isHoriz ? sbLeft + 12 : sbLeft - 6));
        const probeY = Math.max(1, Math.min(window.innerHeight - 2, isHoriz ? sbTop - 6 : sbTop + 12));
        const hitEls = document.elementsFromPoint(probeX, probeY);
        const candidates = [];
        for (const hit of hitEls) {
          let cur = hit instanceof HTMLElement ? hit : null;
          while (cur && cur !== document.body && cur !== document.documentElement) {
            if (candidates.indexOf(cur) === -1 && (cur.scrollHeight > cur.clientHeight + 1 || cur.scrollWidth > cur.clientWidth + 1)) {
              candidates.push(cur);
            }
            cur = cur.parentElement;
          }
        }
        found = tryList(candidates);
      }
      if (found) {
        sbTargetMap.set(sb, found);
        rememberTarget(found);
      }
      return found;
    };

    const computeVisibleClipRect = (el) => {
      let top = 0;
      let left = 0;
      let bottom = window.innerHeight;
      let right = window.innerWidth;
      let cur = el.parentElement;
      while (cur && cur !== document.body && cur !== document.documentElement) {
        const cs = window.getComputedStyle(cur);
        const clipY = cs.overflowY === "auto" || cs.overflowY === "scroll" || cs.overflowY === "hidden" || cs.overflowY === "clip";
        const clipX = cs.overflowX === "auto" || cs.overflowX === "scroll" || cs.overflowX === "hidden" || cs.overflowX === "clip";
        if (clipY || clipX) {
          const r = cur.getBoundingClientRect();
          if (clipY) {
            const cTop = r.top + cur.clientTop;
            const cBot = cTop + (cur.clientHeight || r.height);
            if (cTop > top) top = cTop;
            if (cBot < bottom) bottom = cBot;
          }
          if (clipX) {
            const cLeft = r.left + cur.clientLeft;
            const cRight = cLeft + (cur.clientWidth || r.width);
            if (cLeft > left) left = cLeft;
            if (cRight < right) right = cRight;
          }
        }
        cur = cur.parentElement;
      }
      return { top, left, bottom, right };
    };

    const syncFloatingScrollbars = () => {
      rafId = 0;
      const scrolledAnc = pendingScrollAncestor;
      pendingScrollAncestor = null;
      if (!document.body) return;
      const children = document.body.children;
      // Phase 1 (READ-ONLY): compute all target geometries and clip rects before mutating any inline style
      const pendingWrites = [];
      for (let i = 0; i < children.length; i++) {
        const sb = children[i];
        if (!sb || sb.getAttribute("data-testid") !== "overlay-scrollbar") continue;
        if (!sb.classList.contains("fixed")) continue;
        const isHoriz = sb.getAttribute("data-orientation") === "horizontal";
        const target = matchTargetForScrollbar(sb, isHoriz);
        if (!target) continue;
        const g = expectedScrollbarGeom(target, isHoriz);
        const reposition = Boolean(scrolledAnc && scrolledAnc !== target && scrolledAnc.contains(target));
        const parsedTop = parseFloat(sb.style.top);
        const parsedLeft = parseFloat(sb.style.left);
        const parsedW = parseFloat(sb.style.width);
        const parsedH = parseFloat(sb.style.height);
        const sbTop = reposition ? g.top : (Number.isFinite(parsedTop) ? parsedTop : g.top);
        const sbLeft = reposition ? g.left : (Number.isFinite(parsedLeft) ? parsedLeft : g.left);
        const sbW = isHoriz
          ? (reposition ? g.len : (Number.isFinite(parsedW) ? parsedW : g.len))
          : (sb.offsetWidth || 12);
        const sbH = isHoriz
          ? (sb.offsetHeight || 12)
          : (reposition ? g.len : (Number.isFinite(parsedH) ? parsedH : g.len));
        const clip = computeVisibleClipRect(target);
        const cutTop = Math.max(0, clip.top - sbTop);
        const cutBottom = Math.max(0, (sbTop + sbH) - clip.bottom);
        const cutLeft = Math.max(0, clip.left - sbLeft);
        const cutRight = Math.max(0, (sbLeft + sbW) - clip.right);
        const visH = sbH - cutTop - cutBottom;
        const visW = sbW - cutLeft - cutRight;
        let nextClipPath = "";
        let hidePointer = false;
        if (visH <= 4 || visW <= 4) {
          nextClipPath = "inset(100%)";
          hidePointer = true;
        } else if (cutTop > 0.5 || cutRight > 0.5 || cutBottom > 0.5 || cutLeft > 0.5) {
          nextClipPath = `inset(${cutTop.toFixed(1)}px ${cutRight.toFixed(1)}px ${cutBottom.toFixed(1)}px ${cutLeft.toFixed(1)}px)`;
        }
        pendingWrites.push({
          sb,
          reposition,
          isHoriz,
          topStr: reposition ? `${g.top}px` : "",
          leftStr: reposition ? `${g.left}px` : "",
          lenStr: reposition ? `${g.len}px` : "",
          nextClipPath,
          hidePointer
        });
      }

      // Phase 2 (WRITE-ONLY): apply batched style mutations only when values changed
      for (let i = 0; i < pendingWrites.length; i++) {
        const w = pendingWrites[i];
        const st = w.sb.style;
        if (w.reposition) {
          if (st.top !== w.topStr) st.top = w.topStr;
          if (st.left !== w.leftStr) st.left = w.leftStr;
          if (w.isHoriz) {
            if (st.width !== w.lenStr) st.width = w.lenStr;
          } else if (st.height !== w.lenStr) {
            st.height = w.lenStr;
          }
        }
        if (w.hidePointer) {
          if (st.clipPath !== w.nextClipPath) st.clipPath = w.nextClipPath;
          if (st.pointerEvents !== "none") st.pointerEvents = "none";
        } else if (w.nextClipPath) {
          if (st.clipPath !== w.nextClipPath) st.clipPath = w.nextClipPath;
        } else if (st.clipPath) {
          st.clipPath = "";
        }
      }
    };

    const scheduleSync = (scrolledEl) => {
      if (scrolledEl instanceof HTMLElement) pendingScrollAncestor = scrolledEl;
      if (rafId) return;
      rafId = window.requestAnimationFrame(syncFloatingScrollbars);
    };

    document.addEventListener("scroll", (ev) => {
      const t = ev.target;
      if (t instanceof HTMLElement) {
        rememberTarget(t);
        scheduleSync(t);
      }
    }, { capture: true, passive: true });

    if (typeof MutationObserver === "function" && document.body) {
      const mo = new MutationObserver((muts) => {
        for (const m of muts) {
          for (const node of m.addedNodes) {
            if (node instanceof HTMLElement && node.getAttribute("data-testid") === "overlay-scrollbar") {
              scheduleSync(null);
              return;
            }
          }
        }
      });
      mo.observe(document.body, { childList: true });
    }
  }

  const NATIVE_SETTINGS_BTN_RE = /^(设置|設定|Settings|Ayarlar)$/i;

  function isNativeSettingsButton(el) {
    if (!el || el.nodeType !== 1) return false;
    const btn = el.tagName === "BUTTON" ? el : (el.closest ? el.closest("button") : null);
    if (!btn) return null;
    if (btn.id === "mgy-desktop-lang-select" || btn.id === "mgy-desktop-account-btn" || btn.id === "mgy-desktop-logout-btn" || btn.getAttribute("data-mgy-footer-control") === "1" || btn.closest('[data-mgy-footer-control="1"]') || btn.closest('[data-mgy-ai-ui="1"]') || btn.closest("#mgy-ag-engine-switcher") || btn.closest(".settings-modal-container")) {
      return null;
    }
    const testid = String(btn.getAttribute("data-testid") || "").trim();
    if (testid === "mobile-open-settings") {
      return btn;
    }
    const mobileBar = btn.closest('[data-testid="mobile-title-bar"]');
    if (mobileBar) {
      const mobileLbl = String(btn.getAttribute("aria-label") || btn.getAttribute("title") || btn.textContent || "").trim();
      if (NATIVE_SETTINGS_BTN_RE.test(mobileLbl)) return btn;
    }
    const footerRow = btn.closest("#mgy-desktop-footer-row");
    if (footerRow) return btn;
    const sidebar = btn.closest(".bg-sidebar");
    if (sidebar && NATIVE_SETTINGS_BTN_RE.test(String(btn.textContent || "").trim())) {
      return btn;
    }
    return null;
  }

  function findNativeSettingsButton() {
    const inFooter = document.querySelector('#mgy-desktop-footer-row button:not(#mgy-desktop-lang-select):not(#mgy-desktop-account-btn):not(#mgy-desktop-logout-btn):not([data-mgy-footer-control="1"])');
    if (inFooter) return inFooter;
    const btns = document.querySelectorAll(".bg-sidebar button");
    for (let i = btns.length - 1; i >= 0; i--) {
      if (isNativeSettingsButton(btns[i])) return btns[i];
    }
    const mobileBtn = document.querySelector('[data-testid="mobile-open-settings"]');
    if (mobileBtn) return mobileBtn;
    const mobileBarBtns = document.querySelectorAll('[data-testid="mobile-title-bar"] button');
    for (let i = mobileBarBtns.length - 1; i >= 0; i--) {
      if (isNativeSettingsButton(mobileBarBtns[i])) return mobileBarBtns[i];
    }
    return null;
  }

  function findHostedNativeSettingsContainer() {
    const desktop = document.querySelector(".settings-modal-container");
    if (desktop) return { el: desktop, isMobileSheet: false };
    const sheets = document.querySelectorAll('[data-testid="bottom-sheet"]');
    const isSettingsUrl = /(?:^|[?&])settingsOpen=true(?:&|$)/i.test(String(location.search || ""));
    for (let i = sheets.length - 1; i >= 0; i--) {
      const s = sheets[i];
      if (!s || s.hasAttribute("data-closed") || s.hasAttribute("data-ending-style")) continue;
      const rect = typeof s.getBoundingClientRect === "function" ? s.getBoundingClientRect() : null;
      if (rect && rect.height < 80) continue;
      if (
        isSettingsUrl ||
        s.getAttribute("data-mgy-native-mobile-sheet") === "1" ||
        s.querySelector('[data-testid^="settings-nav-item-"], [data-testid="settings-sidebar"]')
      ) {
        return { el: s, isMobileSheet: true };
      }
    }
    return null;
  }

  function isCurrentUserAdminDesktop() {
    const me = window.__MGY_AUTH_ME__;
    if (me && me.user && typeof me.user.role === "string") {
      return me.user.role === "admin";
    }
    return true;
  }

  function defaultGatewaySubTabDesktop() {
    return isCurrentUserAdminDesktop() ? "engines" : "security";
  }

  function isChatGPTPlatformEnabled() {
    const me = window.__MGY_AUTH_ME__;
    if (me && me.effective_platforms && me.effective_platforms.chatgpt === false) return false;
    const st = window.__mgyEnginesState;
    if (!st || typeof st !== "object") return false;
    if (st.chatgpt && typeof st.chatgpt.enabled === "boolean") return st.chatgpt.enabled;
    if (Array.isArray(st.enabledEngines)) return st.enabledEngines.indexOf("chatgpt") !== -1;
    return false;
  }

  function getCurrentThemeMode() {
    try {
      const root = document.documentElement;
      if (root && root.classList.contains("dark")) return "dark";
      if (document.body && (document.body.classList.contains("dark") || document.body.classList.contains("dark-theme") || document.body.classList.contains("theme-dark"))) return "dark";
      const cs = root && root.style && root.style.colorScheme;
      if (cs && cs.indexOf("dark") !== -1) return "dark";
    } catch (_) {}
    return "light";
  }

  function postThemeAndRadiusToFrame(frame) {
    if (!frame || !frame.contentWindow) return;
    try {
      const origin = location.origin || "*";
      frame.contentWindow.postMessage({ type: "mgy:sync-theme", theme: getCurrentThemeMode() }, origin);
      const rawR = getComputedStyle(document.documentElement).getPropertyValue("--agy-radius-field");
      const parsed = parseInt(rawR, 10);
      if (Number.isFinite(parsed)) {
        frame.contentWindow.postMessage({ type: "mgy:sync-radius", radius: parsed }, origin);
      }
    } catch (_) {}
  }

  function locateNativeSettingsCloseButton(container) {
    if (!container) return null;
    const candidates = container.querySelectorAll("button");
    const cRect = container.getBoundingClientRect ? container.getBoundingClientRect() : null;
    for (let i = 0; i < candidates.length; i++) {
      const b = candidates[i];
      if (b.closest('[data-testid="settings-sidebar"]') || b.closest(".bg-sidebar")) continue;
      const aria = String(b.getAttribute("aria-label") || b.getAttribute("title") || "").toLowerCase();
      if (/close|关闭|關閉|閉じる|kapat/.test(aria)) return b;
      if (cRect && cRect.width > 120 && typeof b.getBoundingClientRect === "function") {
        const br = b.getBoundingClientRect();
        const hasSvg = !!b.querySelector("svg");
        const noText = !String(b.textContent || "").trim();
        if (hasSvg && noText && br.width > 0 && br.width <= 48 && br.top - cRect.top <= 48 && cRect.right - br.right <= 48) {
          return b;
        }
      }
    }
    return null;
  }

  function locateNativeBackdropWrapper(container) {
    let cur = container ? container.parentElement : null;
    let best = null;
    while (cur && cur !== document.body && cur !== document.documentElement) {
      const cls = typeof cur.className === "string" ? cur.className : "";
      let pos = "";
      try { pos = getComputedStyle(cur).position; } catch (_) {}
      if (pos === "fixed" || /\bfixed\b/.test(cls) || /\binset-0\b/.test(cls)) {
        best = cur;
      }
      cur = cur.parentElement;
    }
    return best;
  }

  function isHostedNativeAgMode(mode) {
    return mode === "native" || mode === "projects";
  }

  function normalizeAgSubMode(mode) {
    if (mode === "enhanced" || mode === "projects") return mode;
    return "native";
  }

  const NATIVE_PROJECTS_HEADING_RE = /^(项目|專案|Projects|プロジェクト|Projeler)$/i;
  const NATIVE_PROJECTS_SHOW_ALL_RE = /^(显示全部|顯示全部|Show all|すべて表示|Tümünü göster)(\s*\(\d+\))?$/i;
  const NATIVE_PROJECTS_SHOW_LESS_RE = /^(收起|显示更少|顯示更少|隱藏|Show less|折りたたむ|一部を表示|Daha az göster)$/i;

  function isOpaqueSolidCssColor(raw) {
    const s = String(raw || "").trim().toLowerCase();
    if (!s || s === "transparent") return false;
    const m = /^rgba\(\s*[\d.]+\s*,\s*[\d.]+\s*,\s*[\d.]+\s*,\s*([\d.]+)\s*\)$/.exec(s);
    if (m) return Number(m[1]) >= 0.99;
    return true;
  }

  function isNativeNavBtnSelected(btn) {
    if (!btn) return false;
    if (btn.getAttribute("aria-current") === "page" || btn.getAttribute("aria-selected") === "true" || btn.getAttribute("data-active") === "true") {
      return true;
    }
    const cls = typeof btn.className === "string" ? btn.className : "";
    return /\b(bg-sidebar-secondary|bg-accent|bg-secondary|active|is-active)\b/.test(cls);
  }

  function syncNativeFloatTabState(mode) {
    const flt = document.getElementById("mgy-native-subseg-float");
    if (!flt) return;
    const norm = normalizeAgSubMode(mode);
    flt.querySelectorAll("[data-native-float-mode]").forEach((b) => {
      const active = b.getAttribute("data-native-float-mode") === norm;
      b.classList.toggle("active", active);
      b.setAttribute("aria-selected", active ? "true" : "false");
    });
  }

  function syncNativeSidebarModeView(mode, opts) {
    const scope = mode === "projects" ? "projects" : "native";
    const container = document.querySelector(".settings-modal-container");
    if (!container) return;
    const sidebar = container.querySelector('[data-testid="settings-sidebar"]') || container.querySelector(".bg-sidebar");
    if (!sidebar) return;

    // Match the floating header strip background to the native sidebar's solid background color (zero transparency bleed).
    try {
      const sbBg = getComputedStyle(sidebar).backgroundColor;
      if (isOpaqueSolidCssColor(sbBg)) {
        document.documentElement.style.setProperty("--mgy-native-sidebar-solid", sbBg);
      } else {
        document.documentElement.style.removeProperty("--mgy-native-sidebar-solid");
      }
    } catch (_) {}

    const scrollEl = sidebar.querySelector(":scope > .overflow-y-auto") || sidebar.querySelector(".overflow-y-auto");
    if (!scrollEl) return;

    const children = Array.from(scrollEl.children || []);
    let projectsListEl = null;
    const nativeNavButtons = [];

    for (let i = 0; i < children.length; i++) {
      const child = children[i];
      if (!child || child.getAttribute("data-mgy-ag-proj-empty") === "1") continue;
      if (child.querySelector && child.querySelector("input")) continue;
      const h2 = child.querySelector ? child.querySelector("h2") : null;
      const h2Text = h2 ? String(h2.textContent || "").trim() : "";
      if (h2 && NATIVE_PROJECTS_HEADING_RE.test(h2Text)) {
        child.setAttribute("data-mgy-ag-sec", "projects");
        child.setAttribute("data-mgy-ag-sec-role", "heading");
        const next = children[i + 1];
        if (next && !(next.querySelector && next.querySelector("h2"))) {
          next.setAttribute("data-mgy-ag-sec", "projects");
          next.setAttribute("data-mgy-ag-sec-role", "list");
          projectsListEl = next;
          i += 1;
        }
        continue;
      }
      child.setAttribute("data-mgy-ag-sec", "native");
      child.removeAttribute("data-mgy-ag-sec-role");
      if (child.querySelectorAll) {
        child.querySelectorAll("button").forEach((b) => {
          if (b && !b.disabled) nativeNavButtons.push(b);
        });
      }
    }

    const projectButtons = [];
    let showAllBtn = null;
    if (projectsListEl && projectsListEl.querySelectorAll) {
      projectsListEl.querySelectorAll("button").forEach((b) => {
        const txt = String(b.textContent || "").trim();
        const hasSvg = !!(b.querySelector && b.querySelector("svg"));
        if (!hasSvg && NATIVE_PROJECTS_SHOW_ALL_RE.test(txt)) {
          showAllBtn = b;
          b.removeAttribute("data-mgy-ag-proj-toggle");
          return;
        }
        if (!hasSvg && NATIVE_PROJECTS_SHOW_LESS_RE.test(txt)) {
          b.setAttribute("data-mgy-ag-proj-toggle", "1");
          return;
        }
        b.removeAttribute("data-mgy-ag-proj-toggle");
        projectButtons.push(b);
      });
    }

    scrollEl.setAttribute("data-mgy-ag-native-scope", scope);

    if (scope === "projects" && showAllBtn) {
      try { showAllBtn.click(); } catch (_) {}
    }

    const existingEmpty = scrollEl.querySelector('[data-mgy-ag-proj-empty="1"]');
    if (scope === "projects" && projectButtons.length === 0) {
      if (!existingEmpty) {
        const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
        const empty = document.createElement("div");
        empty.className = "mgy-ag-proj-empty";
        empty.setAttribute("data-mgy-ag-proj-empty", "1");
        empty.textContent = pick("暂无项目设置", "暫無專案設定", "No project settings available", "プロジェクト設定はありません", "Proje ayarı yok");
        scrollEl.appendChild(empty);
      }
    } else if (existingEmpty) {
      existingEmpty.remove();
    }

    if (opts && opts.autoSelect) {
      scrollEl.scrollTop = 0;
      if (scope === "projects") {
        const wantProjectName = String(cockpitState.pendingProjectName || "").trim().toLowerCase();
        if (wantProjectName && projectButtons.length > 0) {
          const matchedBtn = projectButtons.find((b) => String(b.textContent || "").trim().toLowerCase() === wantProjectName);
          if (matchedBtn) {
            cockpitState.pendingProjectName = "";
            try { matchedBtn.click(); } catch (_) {}
            return;
          }
        }
        const hasActiveProject = projectButtons.some((b) => isNativeNavBtnSelected(b));
        if (!hasActiveProject && projectButtons.length > 0) {
          try { projectButtons[0].click(); } catch (_) {}
        }
      } else {
        const onProjectScreen = projectButtons.some((b) => isNativeNavBtnSelected(b));
        if (onProjectScreen && nativeNavButtons.length > 0) {
          try { nativeNavButtons[0].click(); } catch (_) {}
        }
      }
    }
  }

  function ensureNativeSubsegFloat() {
    let el = document.getElementById("mgy-native-subseg-float");
    if (el) return el;
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    el = document.createElement("div");
    el.id = "mgy-native-subseg-float";
    el.setAttribute("data-mgy-ai-ui", "1");
    el.innerHTML = `
      <div class="mgy-sc-seg mgy-sc-subseg" role="tablist" aria-label="${esc(pick("AntiGravity 设置模式", "AntiGravity 設定模式", "AntiGravity Mode", "AntiGravity モード", "AntiGravity Modu"))}">
        <button type="button" class="mgy-sc-seg-btn active" data-native-float-mode="native" role="tab" aria-selected="true">${esc(pick("原生", "原生", "Native", "ネイティブ", "Yerel"))}</button>
        <button type="button" class="mgy-sc-seg-btn" data-native-float-mode="projects" role="tab" aria-selected="false">${esc(pick("项目", "專案", "Projects", "プロジェクト", "Projeler"))}</button>
        <button type="button" class="mgy-sc-seg-btn" data-native-float-mode="enhanced" role="tab" aria-selected="false">${esc(pick("增强", "增強", "Enhanced", "拡張", "Gelişmiş"))}</button>
      </div>
    `;
    el.querySelectorAll("[data-native-float-mode]").forEach((btn) => {
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const nextMode = btn.getAttribute("data-native-float-mode") || "native";
        const modal = getLiveCockpitModal();
        if (modal) setAntigravitySubMode(modal, nextMode);
      });
    });
    document.body.appendChild(el);
    return el;
  }

  function syncNativeSettingsHostRect(modal) {
    const live = modal || getLiveCockpitModal();
    if (!live || document.documentElement.getAttribute("data-mgy-native-hosted") !== "1") return;
    const stage = live.querySelector("[data-sc-stage]");
    if (!stage || typeof stage.getBoundingClientRect !== "function") return;
    const rect = stage.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    const root = document.documentElement;
    const sidebarEl = live.querySelector(".mgy-sc-sidebar");
    const sbW = sidebarEl && sidebarEl.offsetWidth > 120 ? sidebarEl.offsetWidth : 224;
    root.style.setProperty("--mgy-native-top", `${Math.round(rect.top)}px`);
    root.style.setProperty("--mgy-native-left", `${Math.round(rect.left)}px`);
    root.style.setProperty("--mgy-native-width", `${Math.round(rect.width)}px`);
    root.style.setProperty("--mgy-native-height", `${Math.round(rect.height)}px`);
    root.style.setProperty("--mgy-native-sidebar-w", `${Math.round(sbW)}px`);
  }

  function attachNativeSettingsContainer(modal) {
    const found = findHostedNativeSettingsContainer();
    if (!found || !found.el) return false;
    const container = found.el;
    if (found.isMobileSheet) {
      container.setAttribute("data-mgy-native-mobile-sheet", "1");
      nativeHostState.mobileSheetRef = container;
    }
    const wrap = locateNativeBackdropWrapper(container);
    if (wrap) {
      wrap.setAttribute("data-mgy-native-host-wrap", "1");
      nativeHostState.hostWrapRef = wrap;
    }
    const closeBtn = locateNativeSettingsCloseButton(container);
    if (closeBtn) {
      closeBtn.setAttribute("data-mgy-native-close-hidden", "1");
      nativeHostState.closeBtnRef = closeBtn;
    }
    syncNativeSettingsHostRect(modal);
    captureNativeAccountAvatar();
    const flt = ensureNativeSubsegFloat();
    syncNativeFloatTabState(cockpitState.agSubMode);
    flt.classList.add("is-visible");
    if (!found.isMobileSheet) {
      syncNativeSidebarModeView(cockpitState.agSubMode, { autoSelect: true });
    }
    const placeholder = modal && modal.querySelector("[data-ag-native-placeholder]");
    if (placeholder) placeholder.style.display = "none";
    return true;
  }

  function closeNativeSettingsHosted(opts) {
    const dismissNative = !opts || opts.dismissNative !== false;
    if (nativeHostState.watchTimer) {
      clearInterval(nativeHostState.watchTimer);
      nativeHostState.watchTimer = null;
    }
    if (nativeHostState.observer) {
      try { nativeHostState.observer.disconnect(); } catch (_) {}
      nativeHostState.observer = null;
    }
    const flt = document.getElementById("mgy-native-subseg-float");
    if (flt) flt.classList.remove("is-visible");
    document.documentElement.removeAttribute("data-mgy-native-hosted");
    if (nativeHostState.hostWrapRef && nativeHostState.hostWrapRef.isConnected) {
      nativeHostState.hostWrapRef.removeAttribute("data-mgy-native-host-wrap");
    }
    const liveFound = findHostedNativeSettingsContainer();
    const mobileSheet = nativeHostState.mobileSheetRef && nativeHostState.mobileSheetRef.isConnected
      ? nativeHostState.mobileSheetRef
      : (liveFound && liveFound.isMobileSheet ? liveFound.el : null);
    if (mobileSheet) {
      mobileSheet.removeAttribute("data-mgy-native-mobile-sheet");
    }
    const closeBtn = nativeHostState.closeBtnRef && nativeHostState.closeBtnRef.isConnected
      ? nativeHostState.closeBtnRef
      : locateNativeSettingsCloseButton(liveFound ? liveFound.el : null);
    if (closeBtn) {
      closeBtn.removeAttribute("data-mgy-native-close-hidden");
    }
    nativeHostState.hostWrapRef = null;
    nativeHostState.closeBtnRef = null;
    nativeHostState.mobileSheetRef = null;
    if (dismissNative && liveFound && liveFound.el) {
      if (closeBtn) {
        try { closeBtn.click(); } catch (_) {}
      } else {
        try {
          document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true }));
        } catch (_) {}
        if (liveFound.isMobileSheet && /(?:^|[?&])settingsOpen=true(?:&|$)/i.test(String(location.search || ""))) {
          try {
            const u = new URL(location.href);
            u.searchParams.delete("settingsOpen");
            u.searchParams.delete("settingsScreen");
            history.replaceState(history.state, "", u.pathname + (u.search || "") + (u.hash || ""));
            window.dispatchEvent(new PopStateEvent("popstate"));
          } catch (_) {}
        }
      }
    }
  }

  function openNativeSettingsHosted(modal) {
    if (!modal || !modal.isConnected) return;
    document.documentElement.setAttribute("data-mgy-native-hosted", "1");
    syncNativeSettingsHostRect(modal);
    captureNativeAccountAvatar();
    const flt = ensureNativeSubsegFloat();
    flt.classList.remove("is-visible");

    const already = findHostedNativeSettingsContainer();
    if (!already) {
      const nativeBtn = findNativeSettingsButton();
      if (nativeBtn) {
        nativeHostState.allowNativeClick = true;
        try {
          nativeBtn.click();
        } finally {
          nativeHostState.allowNativeClick = false;
        }
      }
    }

    let attempts = 0;
    let sidebarResyncScheduled = false;
    const tryAttach = () => {
      if (cockpitState.topTab !== "antigravity" || !isHostedNativeAgMode(cockpitState.agSubMode)) return true;
      if (attachNativeSettingsContainer(modal)) {
        if (!nativeHostState.observer && typeof MutationObserver === "function" && document.body) {
          nativeHostState.observer = new MutationObserver(() => {
            if (cockpitState.topTab === "antigravity" && isHostedNativeAgMode(cockpitState.agSubMode)) {
              const curHosted = findHostedNativeSettingsContainer();
              if (!curHosted) {
                closeNativeSettingsHosted({ dismissNative: false });
                const live = getLiveCockpitModal();
                if (live) {
                  cockpitState.agSubMode = "enhanced";
                  updateCockpitChrome(live);
                }
                return;
              }
              if (!curHosted.isMobileSheet && !sidebarResyncScheduled) {
                sidebarResyncScheduled = true;
                requestAnimationFrame(() => {
                  sidebarResyncScheduled = false;
                  if (cockpitState.topTab === "antigravity" && isHostedNativeAgMode(cockpitState.agSubMode)) {
                    syncNativeSidebarModeView(cockpitState.agSubMode, { autoSelect: false });
                  }
                });
              }
            }
          });
          nativeHostState.observer.observe(document.body, { childList: true, subtree: true });
        }
        return true;
      }
      return false;
    };

    if (!tryAttach()) {
      if (nativeHostState.watchTimer) clearInterval(nativeHostState.watchTimer);
      nativeHostState.watchTimer = setInterval(() => {
        attempts += 1;
        if (tryAttach() || attempts >= 24) {
          clearInterval(nativeHostState.watchTimer);
          nativeHostState.watchTimer = null;
          if (!findHostedNativeSettingsContainer() && isHostedNativeAgMode(cockpitState.agSubMode)) {
            const ph = modal.querySelector("[data-ag-native-placeholder]");
            if (ph) ph.style.display = "flex";
          }
        }
      }, 60);
    }
  }

  function closeCockpitModal() {
    cockpitState.confirmSwitchId = "";
    closeNativeSettingsHosted({ dismissNative: true });
    closeCustomSelectPopover();
    hideGlobalTooltip();
    if (typeof window.__mgyUnmountAngeSettingsTab === "function") {
      try { window.__mgyUnmountAngeSettingsTab(); } catch (_) {}
    }
    if (IS_SETTINGS_EMBED_MODE) {
      try {
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: "mgy:admin-close" }, location.origin || "*");
        }
      } catch (_) {}
      return;
    }
    const bd = document.getElementById("mgy-pt-backdrop");
    if (!bd || bd.classList.contains("is-closing")) return;
    bd.classList.remove("is-open");
    bd.classList.add("is-closing");
    setTimeout(() => {
      if (bd.isConnected && bd.classList.contains("is-closing")) {
        bd.remove();
      }
    }, 165);
  }

  function syncCockpitNavIndicator(modal) {
    if (!modal || !modal.isConnected) return;
    const wrap = modal.querySelector(".mgy-sc-nav-wrap");
    const ind = modal.querySelector(".mgy-sc-nav-indicator");
    const activeBtn = modal.querySelector(".mgy-sc-nav-btn.active");
    if (!wrap || !ind || !activeBtn) return;
    const top = activeBtn.offsetTop;
    const h = activeBtn.offsetHeight;
    if (h > 0) {
      ind.style.setProperty("--y", `${top}px`);
      ind.style.height = `${h}px`;
      ind.classList.add("is-ready");
    }
  }

  function captureNativeAccountAvatar() {
    try {
      const scopes = [];
      const container = document.querySelector(".settings-modal-container");
      if (container) scopes.push(container);
      scopes.push(document);
      for (const scope of scopes) {
        const imgs = scope.querySelectorAll ? scope.querySelectorAll("img[src]") : [];
        for (let i = imgs.length - 1; i >= 0; i--) {
          const img = imgs[i];
          const src = String((img.getAttribute && img.getAttribute("src")) || "").trim();
          if (!src || src.indexOf("/icons/") >= 0) continue;
          const low = src.toLowerCase();
          if (!(low.startsWith("https://") || low.startsWith("http://") || low.startsWith("/") || low.startsWith("data:image/"))) {
            continue;
          }
          const cls = String(img.className || "").toLowerCase();
          const alt = String((img.getAttribute && img.getAttribute("alt")) || "").toLowerCase();
          if (
            low.indexOf("googleusercontent") >= 0 ||
            low.indexOf("ggpht") >= 0 ||
            low.indexOf("avatar") >= 0 ||
            low.startsWith("data:image/") ||
            cls.indexOf("rounded-full") >= 0 ||
            alt.indexOf("avatar") >= 0 ||
            alt.indexOf("profile") >= 0
          ) {
            cockpitState.nativeAvatarUrl = src;
            return src;
          }
        }
      }
    } catch (_) {}
    return cockpitState.nativeAvatarUrl || "";
  }

  function syncAntigravityAccountFooter(modal) {
    if (!modal || !modal.isConnected) return;
    const foot = modal.querySelector("[data-ag-acct-footer]");
    if (!foot) return;
    const q = cockpitState.quotas;
    const cur = (q && q.current_account) || (q && Array.isArray(q.accounts) && q.accounts.find((a) => a && a.is_current)) || (q && Array.isArray(q.accounts) && q.accounts[0]) || null;
    const rawEmail = cur ? String(cur.email || "") : "";
    const rawName = cur ? String(cur.name || cur.display_name || "") : "";
    const tier = cur ? String(cur.subscription_tier || "") : "";
    const primaryLabel = rawName || (tier ? `Antigravity ${tier}` : (rawEmail ? rawEmail.split("@")[0] : "Antigravity"));
    const dispEmail = rawEmail ? maskEmailAddr(rawEmail, cockpitState.maskEmail) : (IS_EN ? "Account & Quotas" : "账号与额度");
    const initials = String(primaryLabel || rawEmail || "AG").replace(/[^A-Za-z0-9\u4e00-\u9fa5]/g, "").slice(0, 2).toUpperCase() || "AG";
    const av = foot.querySelector("[data-ag-acct-avatar]");
    const nm = foot.querySelector("[data-ag-acct-name]");
    const em = foot.querySelector("[data-ag-acct-email]");
    if (av) {
      const avatarSrc = captureNativeAccountAvatar();
      if (avatarSrc && typeof document.createElement === "function") {
        const existingImg = av.querySelector && av.querySelector("img.mgy-sc-acct-avatar-img");
        if (!existingImg || existingImg.getAttribute("src") !== avatarSrc) {
          av.textContent = "";
          const img = document.createElement("img");
          img.className = "mgy-sc-acct-avatar-img";
          img.setAttribute("src", avatarSrc);
          img.setAttribute("alt", "");
          img.addEventListener("error", () => {
            cockpitState.nativeAvatarUrl = "";
            av.classList.remove("has-img");
            av.textContent = initials;
          });
          av.appendChild(img);
        }
        av.classList.add("has-img");
      } else {
        av.classList.remove("has-img");
        av.textContent = initials;
      }
    }
    if (nm) nm.textContent = primaryLabel;
    if (em) em.textContent = dispEmail;
  }

  function syncGatewayEmbedFrame(modal, targetSubTab) {
    const pane = modal && modal.querySelector('[data-sc-pane="gateway"]');
    if (!pane) return;
    let frame = pane.querySelector('iframe[data-mgy-embed="gateway"]');
    const fallbackSub = defaultGatewaySubTabDesktop();
    let sub = targetSubTab || cockpitState.gatewaySubTab || fallbackSub;
    if (!isCurrentUserAdminDesktop() && (sub === "engines" || sub === "users" || sub === "oidc" || sub === "network")) {
      sub = "security";
    }
    cockpitState.gatewaySubTab = sub;
    const desiredSrc = "/admin?embed=1&unified=1&tab=" + encodeURIComponent(sub);
    if (!frame) {
      frame = document.createElement("iframe");
      frame.className = "mgy-sc-embed-frame";
      frame.setAttribute("data-mgy-embed", "gateway");
      frame.setAttribute("title", "AI Gateway Settings");
      frame.src = desiredSrc;
      frame.addEventListener("load", () => {
        postThemeAndRadiusToFrame(frame);
        if (cockpitState.gatewaySubTab && frame.contentWindow) {
          try {
            frame.contentWindow.postMessage({ type: "mgy:admin-navigate", tab: cockpitState.gatewaySubTab }, location.origin || "*");
          } catch (_) {}
        }
      });
      pane.innerHTML = "";
      pane.appendChild(frame);
    } else {
      postThemeAndRadiusToFrame(frame);
      if (frame.contentWindow) {
        try {
          frame.contentWindow.postMessage({ type: "mgy:admin-navigate", tab: sub }, location.origin || "*");
        } catch (_) {}
      }
    }
  }

  function syncChatGPTEmbedPane(modal) {
    const pane = modal && modal.querySelector('[data-sc-pane="chatgpt"]');
    if (!pane) return;
    const enabled = isChatGPTPlatformEnabled();
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    if (!enabled) {
      pane.innerHTML = `
        <div class="mgy-sc-empty-pane">
          <div class="mgy-sc-card mgy-sc-empty-card">
            <div class="mgy-sc-row-title">${esc(pick("ChatGPT · Codex 平台尚未启用", "ChatGPT · Codex 平台尚未啟用", "ChatGPT · Codex is not enabled", "ChatGPT · Codex は無効です", "ChatGPT · Codex etkin değil"))}</div>
            <div class="mgy-sc-row-desc">${esc(pick("在「网关设置 → 接入平台」开启 ChatGPT · Codex 后，即可在此直接管理账号额度、审批权限与守护配置。", "在「網關設定 → 接入平台」開啟 ChatGPT · Codex 後，即可在此直接管理帳號額度、審批權限與守護設定。", "Enable ChatGPT · Codex under Gateway Settings → Platforms to manage quotas, approvals and daemon settings here.", "「ゲートウェイ設定 → 接続プラットフォーム」で有効にすると、ここで設定を管理できます。", "Kota, onay ve servis ayarlarını yönetmek için Ağ Geçidi Ayarları → Platformlar altından etkinleştirin."))}</div>
            <div style="display:flex;gap:8px;margin-top:4px;">
              <button type="button" class="mgy-sc-btn primary" data-go-gw-engines="1">${esc(pick("前往网关设置开启", "前往網關設定開啟", "Open Gateway Settings", "ゲートウェイ設定を開く", "Ağ Geçidi Ayarlarını Aç"))}</button>
            </div>
          </div>
        </div>
      `;
      const btn = pane.querySelector("[data-go-gw-engines]");
      if (btn) {
        btn.addEventListener("click", () => switchUnifiedTopTab(modal, "gateway", { subTab: "engines" }));
      }
      return;
    }
    let frame = pane.querySelector('iframe[data-mgy-embed="chatgpt"]');
    if (!frame) {
      frame = document.createElement("iframe");
      frame.className = "mgy-sc-embed-frame";
      frame.setAttribute("data-mgy-embed", "chatgpt");
      frame.setAttribute("title", "ChatGPT Settings");
      frame.src = "/chatgpt?mgy_settings_embed=chatgpt";
      frame.addEventListener("load", () => {
        postThemeAndRadiusToFrame(frame);
      });
      pane.innerHTML = "";
      pane.appendChild(frame);
    } else {
      postThemeAndRadiusToFrame(frame);
    }
  }

  function setAntigravitySubMode(modal, mode) {
    const prevMode = normalizeAgSubMode(cockpitState.agSubMode);
    const nextMode = normalizeAgSubMode(mode);
    cockpitState.agSubMode = nextMode;
    if (isHostedNativeAgMode(nextMode)) {
      closeCustomSelectPopover();
      hideGlobalTooltip();
      updateCockpitChrome(modal);
      if (isHostedNativeAgMode(prevMode) && document.documentElement.getAttribute("data-mgy-native-hosted") === "1" && findHostedNativeSettingsContainer()) {
        syncNativeFloatTabState(nextMode);
        if (document.querySelector(".settings-modal-container")) {
          syncNativeSidebarModeView(nextMode, { autoSelect: true });
        }
      } else {
        openNativeSettingsHosted(modal);
      }
    } else {
      captureNativeAccountAvatar();
      closeNativeSettingsHosted({ dismissNative: true });
      updateCockpitChrome(modal);
      syncAntigravityAccountFooter(modal);
      renderCockpitBody(modal, { resetScroll: false, animate: false });
      ensureTabDataLoaded(cockpitState.tab);
      requestAnimationFrame(() => syncCockpitNavIndicator(modal));
    }
  }

  function switchUnifiedTopTab(modal, topTab, opts) {
    if (!modal || !modal.isConnected) return;
    const isAdmin = isCurrentUserAdminDesktop();
    const valid = !isAdmin && !IS_SETTINGS_EMBED_MODE
      ? "gateway"
      : (topTab === "gateway" || topTab === "chatgpt" ? topTab : "antigravity");
    const prevTop = cockpitState.topTab;
    cockpitState.topTab = valid;
    if (valid !== "antigravity") {
      closeNativeSettingsHosted({ dismissNative: true });
      closeCustomSelectPopover();
      hideGlobalTooltip();
    }
    if (valid === "gateway") {
      if (opts && opts.subTab) cockpitState.gatewaySubTab = String(opts.subTab);
      updateCockpitChrome(modal);
      syncGatewayEmbedFrame(modal, cockpitState.gatewaySubTab);
      return;
    }
    if (valid === "chatgpt") {
      updateCockpitChrome(modal);
      syncChatGPTEmbedPane(modal);
      return;
    }
    // antigravity
    if (opts && opts.agSubMode) {
      cockpitState.agSubMode = normalizeAgSubMode(opts.agSubMode);
    }
    if (opts && opts.subTab) {
      const agValid = new Set(["accounts", "tokens", "ai", "memories", "ai_logs", "remote_agents", "remote_plugins", "projects_archive"]);
      if (agValid.has(opts.subTab)) cockpitState.tab = opts.subTab;
    }
    updateCockpitChrome(modal);
    if (isHostedNativeAgMode(cockpitState.agSubMode)) {
      openNativeSettingsHosted(modal);
    } else {
      renderCockpitBody(modal, { resetScroll: prevTop !== "antigravity", animate: true });
      ensureTabDataLoaded(cockpitState.tab);
      requestAnimationFrame(() => syncCockpitNavIndicator(modal));
    }
  }

  function parseOpenCockpitRequest(arg) {
    const isAdmin = isCurrentUserAdminDesktop();
    const defGw = defaultGatewaySubTabDesktop();
    const gwAlias = {
      gateway: defGw,
      engines: isAdmin ? "engines" : "security",
      users: isAdmin ? "users" : "security",
      oidc: isAdmin ? "oidc" : "security",
      network: isAdmin ? "network" : "security",
      appearance: "appearance",
      system: "system",
      notif: "system",
      roaming: "system",
      sync: "system",
      security: "security",
      profile: "security",
      me: "security",
      account: "security",
      password: "security",
      about: "about"
    };
    if (!isAdmin && !IS_SETTINGS_EMBED_MODE) {
      const rawSub = arg && typeof arg === "object"
        ? String(arg.subTab || arg.section || arg.tab || "").trim()
        : String(arg || "").trim();
      return {
        topTab: "gateway",
        gatewaySubTab: gwAlias[rawSub] || "security",
        agTab: cockpitState.tab || "accounts",
        agSubMode: "enhanced"
      };
    }
    const agAlias = {
      accounts: "accounts",
      quota: "accounts",
      tokens: "tokens",
      history: "tokens",
      ai: "ai",
      memories: "memories",
      memory: "memories",
      ai_logs: "ai_logs",
      logs: "ai_logs",
      remote_agents: "remote_agents",
      agents: "remote_agents",
      remote_plugins: "remote_plugins",
      plugins: "remote_plugins",
      projects_archive: "projects_archive",
      projects: "projects_archive"
    };
    if (arg && typeof arg === "object") {
      const top =
        arg.topTab === "gateway" || arg.topTab === "antigravity" || arg.topTab === "chatgpt"
          ? arg.topTab
          : (arg.section ? "gateway" : "gateway");
      const sub = arg.subTab || arg.section || arg.tab || "";
      const agSubMode = arg.agSubMode
        ? normalizeAgSubMode(arg.agSubMode)
        : (top === "antigravity" && sub && agAlias[sub] ? "enhanced" : "native");
      return {
        topTab: top,
        gatewaySubTab: top === "gateway" ? (gwAlias[sub] || "engines") : cockpitState.gatewaySubTab,
        agTab: top === "antigravity" ? (agAlias[sub] || cockpitState.tab || "accounts") : cockpitState.tab,
        agSubMode
      };
    }
    const str = String(arg || "").trim();
    if (!str) {
      return { topTab: "gateway", gatewaySubTab: "engines", agTab: "accounts", agSubMode: "native" };
    }
    if (str === "chatgpt") {
      return { topTab: "chatgpt", gatewaySubTab: cockpitState.gatewaySubTab, agTab: cockpitState.tab || "accounts", agSubMode: "native" };
    }
    if (str === "native") {
      return { topTab: "antigravity", gatewaySubTab: cockpitState.gatewaySubTab, agTab: cockpitState.tab || "accounts", agSubMode: "native" };
    }
    if (gwAlias[str]) {
      return { topTab: "gateway", gatewaySubTab: gwAlias[str], agTab: cockpitState.tab || "accounts", agSubMode: "native" };
    }
    return { topTab: "antigravity", gatewaySubTab: cockpitState.gatewaySubTab, agTab: agAlias[str] || "accounts", agSubMode: "enhanced" };
  }

  async function ensureEnginesStatusFetched() {
    if (window.__mgyEnginesState && typeof window.__mgyEnginesState === "object") return;
    if (cockpitState.enginesStatusLoaded) return;
    cockpitState.enginesStatusLoaded = true;
    try {
      const res = await fetch("/gateway/status", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      if (d && d.engines) {
        window.__mgyEnginesState = d.engines;
        const live = getLiveCockpitModal();
        if (live && cockpitState.topTab === "chatgpt") syncChatGPTEmbedPane(live);
      }
      if (d && d.port) {
        cockpitState.gatewayPort = String(d.port);
        const live = getLiveCockpitModal();
        if (live) updateCockpitChrome(live);
      }
    } catch (_) {}
  }

  function openCockpitModal(initialArg) {
    ensureStyles();
    ensureCornerRadiusVars();
    closeCustomSelectPopover();
    hideGlobalTooltip();
    const req = parseOpenCockpitRequest(initialArg);
    cockpitState.topTab = IS_SETTINGS_EMBED_MODE ? "antigravity" : req.topTab;
    cockpitState.gatewaySubTab = req.gatewaySubTab || "engines";
    cockpitState.tab = req.agTab || "accounts";
    cockpitState.agSubMode = req.agSubMode || "enhanced";
    cockpitState.pendingProjectName = (initialArg && typeof initialArg === "object" && initialArg.projectName) ? String(initialArg.projectName).trim() : "";
    cockpitState.confirmSwitchId = "";
    cockpitState.loadedTabs = Object.create(null);

    let bd = document.getElementById("mgy-pt-backdrop");
    let modal = bd ? bd.querySelector("#mgy-pt-modal") : null;
    if (bd && bd.classList.contains("is-closing")) {
      bd.remove();
      bd = null;
      modal = null;
    }
    if (!bd || !modal) {
      if (bd) bd.remove();
      bd = document.createElement("div");
      bd.id = "mgy-pt-backdrop";
      bd.setAttribute("data-mgy-ai-ui", "1");
      bd.addEventListener("click", (ev) => {
        if (ev.target === bd && !IS_SETTINGS_EMBED_MODE) {
          closeCockpitModal();
        }
      });

      modal = document.createElement("div");
      modal.id = "mgy-pt-modal";
      modal.setAttribute("role", "dialog");
      modal.setAttribute("aria-modal", "true");
      bd.appendChild(modal);
      document.body.appendChild(bd);
    }

    ensureCockpitShell(modal);
    ensureEnginesStatusFetched();
    if (isCurrentUserAdminDesktop() && !cockpitState.quotas) loadCockpitQuotas(false);
    switchUnifiedTopTab(modal, cockpitState.topTab, {
      subTab: cockpitState.topTab === "gateway" ? cockpitState.gatewaySubTab : cockpitState.tab,
      agSubMode: cockpitState.agSubMode
    });
    requestAnimationFrame(() => {
      if (!bd.isConnected) return;
      bd.classList.add("is-open");
      syncCockpitNavIndicator(modal);
      syncNativeSettingsHostRect(modal);
    });
  }

  async function loadGatewayVersion() {
    try {
      const res = await fetch("/gateway/self/update", { credentials: "same-origin" });
      if (!res.ok) return;
      const data = await res.json();
      if (data && data.currentVersion) {
        cockpitState.gatewayVersion = String(data.currentVersion).replace(/^v/i, "");
        if (!cockpitState.about.data) {
          cockpitState.about.data = data;
          cockpitState.about.checkedOnce = true;
        }
        const modal = getLiveCockpitModal();
        if (modal) updateCockpitChrome(modal);
      }
    } catch (_) {}
  }

  function compareSemver(a, b) {
    const parse = (v) => String(v || "").trim().replace(/^v/i, "").split("-")[0].split(".").map((n) => parseInt(n, 10) || 0);
    const pa = parse(a);
    const pb = parse(b);
    const len = Math.max(pa.length, pb.length, 3);
    for (let i = 0; i < len; i++) {
      const da = pa[i] || 0;
      const db = pb[i] || 0;
      if (da > db) return 1;
      if (da < db) return -1;
    }
    return 0;
  }

  function formatBytesShort(n) {
    const num = Number(n || 0);
    if (!Number.isFinite(num) || num <= 0) return "";
    if (num >= 1024 * 1024) return (num / (1024 * 1024)).toFixed(1) + " MB";
    if (num >= 1024) return Math.round(num / 1024) + " KB";
    return num + " B";
  }

  function syncAndroidUpdateStateFromNative() {
    try {
      if (typeof window.__AGY_NATIVE_GET_APP_UPDATE_STATE__ === "function") {
        const snap = window.__AGY_NATIVE_GET_APP_UPDATE_STATE__();
        if (snap && typeof snap === "object" && snap.state) {
          cockpitState.about.androidUpdate = Object.assign({}, cockpitState.about.androidUpdate, snap);
        }
      }
    } catch (_) {}
  }

  function handleAndroidUpdateEvent(ev) {
    if (!ev || typeof ev !== "object") return;
    cockpitState.about.androidUpdate = Object.assign({}, cockpitState.about.androidUpdate, ev);
    const modal = getLiveCockpitModal();
    if (modal && cockpitState.tab === "about") {
      renderCockpitBody(modal, { resetScroll: false });
    }
  }
  window.__AGY_ANDROID_UPDATE_EVENT__ = handleAndroidUpdateEvent;

  function clearAboutPollTimer() {
    if (cockpitState.about.pollTimer) {
      clearTimeout(cockpitState.about.pollTimer);
      cockpitState.about.pollTimer = null;
    }
  }

  function isGatewayUpdateActiveState(st) {
    return st === "checking" || st === "downloading" || st === "verifying" || st === "replacing" || st === "restarting";
  }

  async function loadAboutUpdateStatus(forceRefresh) {
    const ab = cockpitState.about;
    if (ab.loading) return;
    ab.loading = true;
    ab.error = "";
    if (forceRefresh) {
      ab.upgradedToVersion = "";
      ab.confirmGatewayApply = false;
    }
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "about") {
      renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const url = forceRefresh ? "/gateway/self/update?refresh=1" : "/gateway/self/update";
      const res = await fetch(url, { credentials: "same-origin" });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error((data && data.error) || ("HTTP " + res.status));
      ab.data = data;
      ab.checkedOnce = true;
      if (data && data.currentVersion) {
        cockpitState.gatewayVersion = String(data.currentVersion).replace(/^v/i, "");
      }
      if (data && isGatewayUpdateActiveState(data.state)) {
        ab.gatewayApplying = true;
        scheduleGatewayUpdatePoll(data.targetVersion || data.latestVersion || "");
      }
    } catch (err) {
      ab.error = (err && err.message) ? String(err.message) : "检查更新失败";
    } finally {
      ab.loading = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "about") {
          renderCockpitBody(modal, { resetScroll: false });
        }
      }
    }
  }

  function scheduleGatewayUpdatePoll(targetVer) {
    clearAboutPollTimer();
    cockpitState.about.pollTimer = setTimeout(() => {
      pollGatewayUpdateProgress(targetVer, 0, false);
    }, 1100);
  }

  async function pollGatewayUpdateProgress(targetVer, reconnectAttempts, sawRestart) {
    clearAboutPollTimer();
    const ab = cockpitState.about;
    try {
      const res = await fetch("/gateway/self/update", { credentials: "same-origin", cache: "no-store" });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const data = await res.json();
      ab.data = data;
      if (data && data.currentVersion) {
        cockpitState.gatewayVersion = String(data.currentVersion).replace(/^v/i, "");
      }
      const st = String((data && data.state) || "idle");
      const curVer = String((data && data.currentVersion) || "").replace(/^v/i, "");
      const normTarget = String(targetVer || (data && data.targetVersion) || "").replace(/^v/i, "");

      if (sawRestart || (normTarget && curVer && compareSemver(curVer, normTarget) >= 0 && !isGatewayUpdateActiveState(st))) {
        ab.gatewayApplying = false;
        ab.reconnecting = false;
        ab.reconnectMessage = "";
        ab.upgradedToVersion = curVer || normTarget;
        ab.error = "";
        const modal = getLiveCockpitModal();
        if (modal) {
          updateCockpitChrome(modal);
          if (cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
        }
        flashCockpitSyncPill(IS_EN ? `Updated to v${ab.upgradedToVersion}` : `网关已升级至 v${ab.upgradedToVersion}`, false);
        return;
      }

      if (st === "restarting") {
        ab.reconnecting = true;
        ab.reconnectMessage = (data && data.stageMessage) || (IS_EN ? "Restarting gateway..." : "新版本已安装，正在热重启并等待网关恢复...");
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
        ab.pollTimer = setTimeout(() => pollGatewayUpdateProgress(normTarget, reconnectAttempts + 1, true), 1300);
        return;
      }

      if (isGatewayUpdateActiveState(st)) {
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
        ab.pollTimer = setTimeout(() => pollGatewayUpdateProgress(normTarget, reconnectAttempts, false), 1100);
        return;
      }

      ab.gatewayApplying = false;
      ab.reconnecting = false;
      ab.reconnectMessage = "";
      if (st === "failed" && data && data.error) {
        ab.error = data.error;
      } else if (st === "completed") {
        ab.upgradedToVersion = curVer || normTarget;
      }
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {
      // Transient connection drop is expected while syscall.Exec restarts the gateway binary.
      if (reconnectAttempts < 35) {
        ab.reconnecting = true;
        ab.reconnectMessage = IS_EN ? "Gateway restarting, reconnecting..." : "网关正在重启，正在自动重连...";
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
        ab.pollTimer = setTimeout(() => pollGatewayUpdateProgress(targetVer, reconnectAttempts + 1, true), 1300);
      } else {
        ab.gatewayApplying = false;
        ab.reconnecting = false;
        ab.reconnectMessage = "";
        ab.error = IS_EN ? "Gateway restart took too long; please refresh the page." : "等待网关重启超时，请手动刷新页面确认新版本状态。";
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function triggerGatewaySelfUpdate() {
    const ab = cockpitState.about;
    if (ab.gatewayApplying) return;
    const data = ab.data || {};
    if (Number(data.runningCount || 0) > 0 && !ab.confirmGatewayApply) {
      ab.confirmGatewayApply = true;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
      return;
    }
    ab.confirmGatewayApply = false;
    ab.gatewayApplying = true;
    ab.reconnecting = false;
    ab.upgradedToVersion = "";
    ab.error = "";
    const modal0 = getLiveCockpitModal();
    if (modal0 && cockpitState.tab === "about") renderCockpitBody(modal0, { resetScroll: false });
    try {
      const res = await fetch("/gateway/self/update/apply", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ confirm: true })
      });
      const payload = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error((payload && payload.error) || ("HTTP " + res.status));
      if (ab.data) {
        ab.data.state = (payload && payload.state) || "checking";
        ab.data.stageMessage = (payload && payload.message) || "";
      }
      const modal1 = getLiveCockpitModal();
      if (modal1 && cockpitState.tab === "about") renderCockpitBody(modal1, { resetScroll: false });
      scheduleGatewayUpdatePoll(data.latestVersion || "");
    } catch (err) {
      ab.gatewayApplying = false;
      ab.error = (err && err.message) ? String(err.message) : "发起网关更新失败";
      const modal2 = getLiveCockpitModal();
      if (modal2 && cockpitState.tab === "about") renderCockpitBody(modal2, { resetScroll: false });
    }
  }

  function triggerAndroidNativeUpdate() {
    const ab = cockpitState.about;
    const data = ab.data || {};
    const fallbacks = [];
    if (Array.isArray(data.androidApkMirrors)) {
      data.androidApkMirrors.forEach((u) => { if (u) fallbacks.push(String(u)); });
    }
    if (data.androidApkDirectUrl) fallbacks.push(String(data.androidApkDirectUrl));
    const primaryUrl = data.androidApkUrl || fallbacks.shift() || "";
    if (!primaryUrl) {
      ab.androidUpdate = Object.assign({}, ab.androidUpdate, {
        state: "error",
        error: IS_EN ? "No Android APK asset found in this release." : "当前版本暂未附带 Android 安装包，请前往 GitHub Releases 查看。"
      });
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
      return;
    }
    if (typeof window.__AGY_NATIVE_START_APP_UPDATE__ === "function") {
      const started = window.__AGY_NATIVE_START_APP_UPDATE__({
        primaryUrl,
        fallbackUrls: fallbacks,
        expectedSha256: data.androidApkSha256 || "",
        version: data.latestVersion || data.tag || ""
      });
      if (started) {
        ab.androidUpdate = Object.assign({}, ab.androidUpdate, {
          state: "downloading",
          progress: 0,
          message: IS_EN ? "Connecting to update source..." : "正在连接更新源...",
          error: ""
        });
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "about") renderCockpitBody(modal, { resetScroll: false });
        return;
      }
    }
    window.open(data.androidApkDirectUrl || data.releaseUrl || "https://github.com/liandu2024/AnGe-Antigravity/releases", "_blank", "noopener,noreferrer");
  }

  function renderAboutTabHtml() {
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    const ab = cockpitState.about;
    const data = ab.data || {};
    const curVer = String(data.currentVersion || cockpitState.gatewayVersion || "1.5.0").replace(/^v/i, "");
    const latestVer = String(data.latestVersion || "").replace(/^v/i, "");
    const releaseUrl = data.releaseUrl || "https://github.com/liandu2024/AnGe-Antigravity/releases";
    const publishedAt = data.publishedAt ? ` · ${data.publishedAt}` : "";
    const gwUpdateAvail = Boolean(data.updateAvailable && latestVer && compareSemver(latestVer, curVer) > 0);
    const gwState = String(data.state || "idle");
    const gwActive = ab.gatewayApplying || ab.reconnecting || isGatewayUpdateActiveState(gwState);

    const nativeApp = window.__AGY_NATIVE_APP__ && typeof window.__AGY_NATIVE_APP__ === "object" ? window.__AGY_NATIVE_APP__ : null;
    const isAndroidApp = Boolean(nativeApp && nativeApp.platform === "android");
    const isIosApp = Boolean(nativeApp && nativeApp.platform === "ios");
    const nativeVer = nativeApp && nativeApp.version ? String(nativeApp.version).replace(/^v/i, "") : "";
    const androidUpdateAvail = Boolean(isAndroidApp && latestVer && nativeVer && compareSemver(latestVer, nativeVer) > 0);
    const iosUpdateAvail = Boolean(isIosApp && latestVer && nativeVer && compareSemver(latestVer, nativeVer) > 0);
    const androidSt = ab.androidUpdate || {};
    const androidBusy = androidSt.state === "downloading" || androidSt.state === "verifying";

    const extArrowSvg = `<svg class="mgy-ab-arrow" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7"/><path d="M9 7h8v8"/></svg>`;
    const cardArrowSvg = `<svg class="mgy-ab-eco-arrow" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7"/><path d="M9 7h8v8"/></svg>`;
    const githubSvg = `<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"/></svg>`;
    const refreshIconSvg = `<svg class="${ab.loading ? "mgy-ab-spin" : ""}" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>`;

    // 1. Build Gateway Update Row HTML
    let gwRowHtml = "";
    if (ab.loading && !gwActive) {
      gwRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead">${refreshIconSvg}<span>${esc(pick("正在检测最新版本...", "正在檢測最新版本...", "Checking for updates...", "最新バージョンを確認中...", "Güncellemeler denetleniyor..."))}</span></span>
          </div>
        </div>
      `;
    } else if (gwActive) {
      const stageText = ab.reconnectMessage || data.stageMessage || pick("正在执行自动升级...", "正在執行自動升級...", "Applying gateway update...", "自動更新を実行中...", "Güncelleme uygulanıyor...");
      gwRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(stageText)}</span></span>
            ${latestVer ? `<span class="mgy-ab-update-meta">v${esc(curVer)} → v${esc(latestVer)}</span>` : ""}
          </div>
        </div>
        <div class="mgy-ab-prog-track"><div class="mgy-ab-prog-fill is-indet"></div></div>
      `;
    } else if (ab.upgradedToVersion) {
      gwRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(pick(`网关已成功升级至 v${ab.upgradedToVersion}`, `閘道已成功升級至 v${ab.upgradedToVersion}`, `Gateway updated to v${ab.upgradedToVersion}`, `ゲートウェイを v${ab.upgradedToVersion} に更新しました`, `Gateway v${ab.upgradedToVersion} sürümüne güncellendi`))}</span></span>
          </div>
          <div class="mgy-ab-update-actions">
            <button data-ab-reload type="button" class="mgy-sc-btn sm">${esc(pick("刷新工作台", "重新整理工作台", "Reload Workbench", "再読み込み", "Yenile"))}</button>
          </div>
        </div>
      `;
    } else if (ab.error || data.checkError) {
      const errMsg = ab.error || data.checkError;
      gwRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead is-err">${esc(pick("检测或升级遇到问题", "檢測或升級遇到問題", "Update check failed", "更新確認に失敗しました", "Güncelleme denetimi başarısız"))}</span>
            <span class="mgy-ab-update-meta">${esc(errMsg)}</span>
          </div>
          <div class="mgy-ab-update-actions">
            <a class="mgy-ab-ext-text-link" href="${esc(releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("前往发布页", "前往發布頁", "Releases", "リリース", "Sürümler"))}${extArrowSvg}</a>
            <button data-ab-check type="button" class="mgy-sc-btn sm">${esc(pick("重试", "重試", "Retry", "再試行", "Tekrar dene"))}</button>
          </div>
        </div>
      `;
    } else if (gwUpdateAvail) {
      const canSelf = data.canSelfUpdate !== false;
      const runCnt = Number(data.runningCount || 0);
      let actionHtml = "";
      if (!canSelf) {
        actionHtml = `<a class="mgy-sc-btn sm primary mgy-ab-link-btn" href="${esc(releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("下载新版", "下載新版", "Download", "ダウンロード", "İndir"))}${extArrowSvg}</a>`;
      } else if (ab.confirmGatewayApply) {
        actionHtml = `
          <span class="mgy-ab-update-meta">${esc(pick(`当前有 ${runCnt} 个任务运行中`, `目前有 ${runCnt} 個任務執行中`, `${runCnt} active task(s)`, `${runCnt} 件のタスク実行中`, `${runCnt} aktif görev`))}</span>
          <button data-ab-gw-cancel type="button" class="mgy-sc-btn sm">${esc(pick("取消", "取消", "Cancel", "キャンセル", "İptal"))}</button>
          <button data-ab-gw-apply type="button" class="mgy-sc-btn sm primary">${esc(pick("确认升级并重启", "確認升級並重啟", "Confirm & Restart", "更新して再起動", "Onayla ve Yeniden Başlat"))}</button>
        `;
      } else {
        actionHtml = `
          <a class="mgy-ab-ext-text-link" href="${esc(releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("更新日志", "更新日誌", "Changelog", "変更履歴", "Değişiklikler"))}${extArrowSvg}</a>
          <button data-ab-gw-apply type="button" class="mgy-sc-btn sm primary">${esc(pick("立即升级网关", "立即升級閘道", "Upgrade Gateway", "今すぐ更新", "Ağ Geçidini Güncelle"))}</button>
        `;
      }
      gwRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(pick(`发现网关新版本 v${latestVer}`, `發現閘道新版本 v${latestVer}`, `Gateway v${latestVer} available`, `ゲートウェイ v${latestVer} が利用可能`, `Gateway v${latestVer} mevcut`))}</span></span>
            <span class="mgy-ab-update-meta">${esc(canSelf ? pick("支持一键自动热升级并无感重启", "支援一鍵自動熱升級並無感重啟", "One-click automatic self-update & restart", "ワンクリック自動更新・再起動に対応", "Tek tıkla otomatik güncelleme") : (data.cannotUpdateReason || pick("请前往发布页手动升级", "請前往發布頁手動升級", "Manual upgrade required", "手動更新が必要です", "Manuel güncelleme gerekli")))}${esc(publishedAt)}</span>
          </div>
          <div class="mgy-ab-update-actions">${actionHtml}</div>
        </div>
      `;
    } else {
      gwRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead"><span class="mgy-ab-dot" style="color:var(--mgy-green-text,#0f766e);"></span><span>${esc(pick(`网关已是最新版本 v${curVer}`, `閘道已是最新版本 v${curVer}`, `Gateway is up to date (v${curVer})`, `ゲートウェイは最新です (v${curVer})`, `Ağ geçidi güncel (v${curVer})`))}</span></span>
            <span class="mgy-ab-update-meta">${esc(pick("支持 PC 网关自动热升级与 Android 客户端一键更新", "支援 PC 閘道自動熱升級與 Android 客戶端一鍵更新", "Supports PC gateway auto-update & Android in-app upgrade", "PC自動更新・Androidアプリ内更新に対応", "PC ve Android otomatik güncellemeyi destekler"))}${esc(publishedAt)}</span>
          </div>
          <div class="mgy-ab-update-actions">
            <a class="mgy-ab-ext-text-link" href="${esc(releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("版本发布", "版本發布", "Releases", "リリース", "Sürümler"))}${extArrowSvg}</a>
          </div>
        </div>
      `;
    }

    // 2. Build Mobile Client Update Row HTML (Android in-app auto-updater / iOS release notice)
    let clientRowHtml = "";
    if (isAndroidApp && (androidUpdateAvail || androidBusy || androidSt.state === "permission_required" || androidSt.state === "installing" || androidSt.state === "error")) {
      const apkSizeStr = formatBytesShort(data.androidApkSize || androidSt.totalBytes);
      const dlStr = formatBytesShort(androidSt.downloadedBytes);
      const totStr = formatBytesShort(androidSt.totalBytes || data.androidApkSize);
      const pct = Number(androidSt.progress || 0);
      if (androidBusy) {
        const metaText = dlStr && totStr ? `${dlStr} / ${totStr}` : (apkSizeStr || "");
        clientRowHtml = `
          <div class="mgy-ab-update-row">
            <div class="mgy-ab-update-info">
              <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(androidSt.message || pick("正在下载 Android 更新包...", "正在下載 Android 更新包...", "Downloading Android APK...", "Android APK をダウンロード中...", "Android APK indiriliyor..."))}</span></span>
              ${metaText ? `<span class="mgy-ab-update-meta">${esc(metaText)}</span>` : ""}
            </div>
          </div>
          <div class="mgy-ab-prog-track"><div class="mgy-ab-prog-fill ${pct > 0 ? "" : "is-indet"}" ${pct > 0 ? `style="width:${Math.min(100, pct)}%;"` : ""}></div></div>
        `;
      } else if (androidSt.state === "permission_required") {
        clientRowHtml = `
          <div class="mgy-ab-update-row">
            <div class="mgy-ab-update-info">
              <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(androidSt.message || pick("请授予“安装未知应用”权限，返回后将自动继续安装", "請授予「安裝未知應用」權限，返回後將自動繼續安裝", "Grant install permission in Android settings to continue automatically", "権限を許可して戻ると自動でインストールします", "Devam etmek için kurulum izni verin"))}</span></span>
            </div>
            <div class="mgy-ab-update-actions">
              <button data-ab-android-apply type="button" class="mgy-sc-btn sm primary">${esc(pick("继续安装", "繼續安裝", "Resume Install", "インストール続行", "Devam Et"))}</button>
            </div>
          </div>
        `;
      } else if (androidSt.state === "installing") {
        clientRowHtml = `
          <div class="mgy-ab-update-row">
            <div class="mgy-ab-update-info">
              <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(androidSt.message || pick("已校验完成，请在系统安装弹窗中确认更新", "已校驗完成，請在系統安裝彈窗中確認更新", "Verified! Confirm upgrade in the Android installer prompt", "検証完了。システムのインストール画面で確定してください", "Doğrulandı! Android yükleyicide onaylayın"))}</span></span>
            </div>
            <div class="mgy-ab-update-actions">
              <button data-ab-android-apply type="button" class="mgy-sc-btn sm">${esc(pick("重新唤起", "重新喚起", "Reopen", "再表示", "Yeniden Aç"))}</button>
            </div>
          </div>
        `;
      } else if (androidSt.state === "error") {
        clientRowHtml = `
          <div class="mgy-ab-update-row">
            <div class="mgy-ab-update-info">
              <span class="mgy-ab-update-lead is-err">${esc(pick("Android 自动更新失败", "Android 自動更新失敗", "Android update failed", "Android 更新失敗", "Android güncellemesi başarısız"))}</span>
              <span class="mgy-ab-update-meta">${esc(androidSt.error || "")}</span>
            </div>
            <div class="mgy-ab-update-actions">
              <a class="mgy-ab-ext-text-link" href="${esc(data.androidApkDirectUrl || releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("手动下载", "手動下載", "Manual", "手動取得", "Manuel"))}${extArrowSvg}</a>
              <button data-ab-android-apply type="button" class="mgy-sc-btn sm primary">${esc(pick("重试更新", "重試更新", "Retry", "再試行", "Tekrar Dene"))}</button>
            </div>
          </div>
        `;
      } else {
        const canDirect = nativeApp && nativeApp.canSelfUpdate !== false && typeof window.__AGY_NATIVE_START_APP_UPDATE__ === "function";
        clientRowHtml = `
          <div class="mgy-ab-update-row">
            <div class="mgy-ab-update-info">
              <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(pick(`发现 Android 客户端新版本 v${latestVer}`, `發現 Android 客戶端新版本 v${latestVer}`, `Android App v${latestVer} available`, `Android アプリ v${latestVer} が利用可能`, `Android Uygulaması v${latestVer} mevcut`))}</span></span>
              <span class="mgy-ab-update-meta">${esc(pick(`当前 v${nativeVer}`, `目前 v${nativeVer}`, `Current v${nativeVer}`, `現在 v${nativeVer}`, `Mevcut v${nativeVer}`))}${apkSizeStr ? ` · ${esc(apkSizeStr)}` : ""}</span>
            </div>
            <div class="mgy-ab-update-actions">
              ${canDirect
                ? `<button data-ab-android-apply type="button" class="mgy-sc-btn sm primary">${esc(pick("一键更新客户端", "一鍵更新客戶端", "Update Android App", "アプリを更新", "Uygulamayı Güncelle"))}</button>`
                : `<a class="mgy-sc-btn sm primary mgy-ab-link-btn" href="${esc(data.androidApkDirectUrl || releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("下载新版 APK", "下載新版 APK", "Download APK", "APK を取得", "APK İndir"))}${extArrowSvg}</a>`
              }
            </div>
          </div>
        `;
      }
    } else if (isIosApp && iosUpdateAvail) {
      clientRowHtml = `
        <div class="mgy-ab-update-row">
          <div class="mgy-ab-update-info">
            <span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>${esc(pick(`发现 iOS 客户端新版本 v${latestVer}`, `發現 iOS 客戶端新版本 v${latestVer}`, `iOS App v${latestVer} available`, `iOS アプリ v${latestVer} が利用可能`, `iOS Uygulaması v${latestVer} mevcut`))}</span></span>
            <span class="mgy-ab-update-meta">${esc(pick(`当前 v${nativeVer} · 请通过 Xcode 或发布页更新`, `目前 v${nativeVer} · 請透過 Xcode 或發布頁更新`, `Current v${nativeVer} · Update via Xcode or Releases`, `現在 v${nativeVer} · Xcode または Releases から更新`, `Mevcut v${nativeVer}`))}</span>
          </div>
          <div class="mgy-ab-update-actions">
            <a class="mgy-sc-btn sm mgy-ab-link-btn" href="${esc(releaseUrl)}" target="_blank" rel="noopener noreferrer">${esc(pick("前往发布页", "前往發布頁", "Releases", "リリース", "Sürümler"))}${extArrowSvg}</a>
          </div>
        </div>
      `;
    }

    const ecoCards = [
      {
        name: "AnGe-Panel",
        badge: pick("官网", "官網", "Official", "公式", "Resmi"),
        desc: pick("颜值+体验，双天花板的网站书签收藏导航系统", "顏值+體驗，雙天花板的網站書籤收藏導航系統", "Self-hosted bookmark & personal navigation dashboard", "軽量で美しいセルフホスト型ブックマークナビ", "Kendi kendine barındırılan modern yer imi paneli"),
        domain: "panel.angeworld.cc",
        href: "https://panel.angeworld.cc",
        iconSrc: "/icons/eco/panel.svg?v=1",
        iconBoxCls: "is-site-paper"
      },
      {
        name: "OPENDOOR",
        badge: "",
        desc: pick("按需付费 AI 接口", "按量付費 AI 介面", "Pay-as-you-go AI API gateway", "従量課金 AI API サービス", "Kullandıkça öde AI API"),
        domain: "ai.opendoor.sbs",
        href: "https://ai.opendoor.sbs",
        iconSrc: "/icons/eco/opendoor.svg?v=1",
        iconBoxCls: "is-site-tile"
      },
      {
        name: "DownMan",
        badge: "",
        desc: pick("极速下载工具", "極速下載工具", "High-speed multi-protocol downloader", "高速ダウンローダー", "Yüksek hızlı indirme aracı"),
        domain: "downman.sbs",
        href: "https://downman.sbs",
        iconSrc: "/icons/eco/downman.svg?v=1",
        iconBoxCls: "is-site-tile is-site-inset"
      },
      {
        name: "TOPIP",
        badge: "",
        desc: pick("纯净住宅 IP", "純淨住宅 IP", "Clean residential IP network", "クリーン住宅用 IP", "Temiz konut IP hizmeti"),
        domain: "topip.sbs",
        href: "https://topip.sbs",
        iconSrc: "/icons/eco/topip.svg?v=1",
        iconBoxCls: "is-site-tile"
      }
    ];

    return `
      <div class="mgy-ab-wrap">
        <div class="mgy-ab-hero-card">
          <div class="mgy-ab-hero-top">
            <div class="mgy-ab-hero-left">
              <span class="mgy-ab-logo-box"><img src="/icons/icon.svg?v=6" alt="AnGe-Gravity" /></span>
              <div style="min-width:0;">
                <div class="mgy-ab-title-row">
                  <span class="mgy-ab-title">AnGe-Gravity</span>
                  <span class="mgy-ab-pill">v${esc(curVer)}</span>
                  <span class="mgy-ab-pill teal"><span class="mgy-ab-dot"></span><span>${esc(pick("Gateway 在线", "Gateway 在線", "Gateway Online", "Gateway オンライン", "Gateway Çevrimiçi"))}</span></span>
                  ${nativeVer ? `<span class="mgy-ab-pill">${esc(isAndroidApp ? "Android" : "iOS")} v${esc(nativeVer)}</span>` : ""}
                </div>
                <div class="mgy-ab-sub">${esc(pick("Antigravity 多端工作台网关 · 桌面端、PWA 与原生客户端互联", "Antigravity 多端工作台閘道 · 桌面端、PWA 與原生客戶端互聯", "Multi-device workbench gateway for Antigravity · Desktop, PWA & Native Apps", "Antigravity マルチ端末ゲートウェイ · デスクトップ / PWA / ネイティブ対応", "Antigravity çoklu cihaz ağ geçidi · Masaüstü, PWA ve Yerel Uygulamalar"))}</div>
              </div>
            </div>
            <div class="mgy-ab-hero-actions">
              <button data-ab-check type="button" class="mgy-sc-btn primary" ${ab.loading || gwActive ? "disabled" : ""}>${refreshIconSvg}<span>${esc(ab.loading ? pick("检测中...", "檢測中...", "Checking...", "確認中...", "Denetleniyor...") : pick("检测升级", "檢測升級", "Check Updates", "更新を確認", "Güncelleme Denetle"))}</span></button>
              <a class="mgy-sc-btn mgy-ab-link-btn" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">${githubSvg}<span>${esc(pick("GitHub 仓库", "GitHub 倉庫", "GitHub", "GitHub", "GitHub"))}</span></a>
            </div>
          </div>

          <div class="mgy-ab-update-strip">
            ${gwRowHtml}
            ${clientRowHtml}
          </div>

          <div class="mgy-ab-community">
            <a class="mgy-ab-chip" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">
              ${githubSvg}
              <span>liandu2024/AnGe-Antigravity</span>
              ${extArrowSvg}
            </a>
            <a class="mgy-ab-chip" href="https://www.youtube.com/@Ange-Digital-Life" target="_blank" rel="noopener noreferrer">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="5.5" width="19" height="13" rx="3.5"/><path d="M10.2 9.5 15 12l-4.8 2.5V9.5Z" fill="currentColor" stroke="none"/></svg>
              <span>${esc(pick("YouTube 频道", "YouTube 頻道", "YouTube Channel", "YouTube チャンネル", "YouTube Kanalı"))}</span>
              ${extArrowSvg}
            </a>
            <a class="mgy-ab-chip" href="https://t.me/angeworld2024" target="_blank" rel="noopener noreferrer">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 5 2 12.5l7 2.2L18.5 8 11.5 15.8l.4 4.2 3.2-2.9 4.2 2.9L21 5Z"/></svg>
              <span>${esc(pick("安格视界 TG 群", "安格視界 TG 群", "Telegram Group", "Telegram グループ", "Telegram Grubu"))}</span>
              ${extArrowSvg}
            </a>
            <a class="mgy-ab-chip" href="https://github.com/liandu2024/AnGe-Antigravity/issues" target="_blank" rel="noopener noreferrer">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
              <span>${esc(pick("反馈与建议", "回饋與建議", "Feedback & Issues", "フィードバック", "Geri Bildirim"))}</span>
              ${extArrowSvg}
            </a>
          </div>
        </div>

        <div class="mgy-ab-sec-head">
          <div class="mgy-ab-sec-title">${esc(pick("安格生态与推荐", "安格生態與推薦", "AnGe Ecosystem & Partners", "AnGe エコシステムとおすすめ", "AnGe Ekosistemi"))}</div>
          <div class="mgy-ab-sec-hint">${esc(pick("同系列自托管工具与精选基础设施", "同系列自託管工具與精選基礎設施", "Self-hosted tools & curated infrastructure", "セルフホストツールと厳選サービス", "Kendi kendine barındırılan araçlar ve seçkin hizmetler"))}</div>
        </div>

        <a class="mgy-ab-spotlight" href="https://blog.angeworld.cc/market" target="_blank" rel="noopener noreferrer">
          <div class="mgy-ab-spotlight-left">
            <span class="mgy-ab-icon-box is-site-tile">
              <img class="mgy-ab-site-img" src="/icons/eco/market.svg?v=1" alt="AnGe Market" loading="lazy" />
            </span>
            <div style="min-width:0;">
              <div class="mgy-ab-eco-name-row">
                <span class="mgy-ab-eco-name">${esc(pick("安格超市", "安格超市", "AnGe Market", "AnGe マーケット", "AnGe Market"))}</span>
                <span class="mgy-ab-pill teal">${esc(pick("精选推荐", "精選推薦", "Featured", "おすすめ", "Öne Çıkan"))}</span>
              </div>
              <div class="mgy-ab-eco-desc">${esc(pick("VPS / 住宅 IP / 账号等精选资源", "VPS / 住宅 IP / 帳號等精選資源", "VPS, residential IPs, accounts & curated digital resources", "VPS・住宅用IP・アカウント等の厳選リソース", "VPS, konut IP ve seçkin dijital kaynaklar"))}</div>
            </div>
          </div>
          <div class="mgy-ab-spotlight-right">
            <span class="mgy-ab-domain">blog.angeworld.cc/market</span>
            <span class="mgy-ab-cta-pill"><span>${esc(pick("立即前往", "立即前往", "Visit", "開く", "Ziyaret Et"))}</span>${extArrowSvg}</span>
          </div>
        </a>

        <div class="mgy-ab-eco-grid">
          ${ecoCards.map((item) => `
            <a class="mgy-ab-eco-card" href="${esc(item.href)}" target="_blank" rel="noopener noreferrer">
              <div class="mgy-ab-eco-head">
                <span class="mgy-ab-icon-box ${esc(item.iconBoxCls || "is-site-tile")}"><img class="mgy-ab-site-img" src="${esc(item.iconSrc)}" alt="${esc(item.name)}" loading="lazy" /></span>
                <div class="mgy-ab-eco-body">
                  <div class="mgy-ab-eco-name-row">
                    <span class="mgy-ab-eco-name">${esc(item.name)}</span>
                    ${item.badge ? `<span class="mgy-ab-pill teal">${esc(item.badge)}</span>` : ""}
                    <span class="mgy-ab-eco-domain-inline">${esc(item.domain)}</span>
                  </div>
                  <div class="mgy-ab-eco-desc">${esc(item.desc)}</div>
                </div>
              </div>
              ${cardArrowSvg}
            </a>
          `).join("")}
        </div>

        <div class="mgy-ab-footer">
          <span>${esc(pick("基于 Antigravity 本地直连安全代理 · 零第三方中转", "基於 Antigravity 本地直連安全代理 · 零第三方中轉", "Direct local secure proxy for Antigravity · Zero third-party relay", "ローカル直結セキュアプロキシ・第三者リレー不使用", "Yerel güvenli proxy · Üçüncü taraf röle yok"))}</span>
          <span class="mgy-ab-domain">MIT License · AnGe World</span>
        </div>
      </div>
    `;
  }

  function bindAboutTabEvents(bodyEl, modal) {
    bodyEl.querySelectorAll("[data-ab-check]").forEach((btn) => {
      btn.addEventListener("click", () => {
        loadAboutUpdateStatus(true);
      });
    });
    const gwApply = bodyEl.querySelector("[data-ab-gw-apply]");
    if (gwApply) {
      gwApply.addEventListener("click", () => {
        triggerGatewaySelfUpdate();
      });
    }
    const gwCancel = bodyEl.querySelector("[data-ab-gw-cancel]");
    if (gwCancel) {
      gwCancel.addEventListener("click", () => {
        cockpitState.about.confirmGatewayApply = false;
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    const androidApply = bodyEl.querySelector("[data-ab-android-apply]");
    if (androidApply) {
      androidApply.addEventListener("click", () => {
        triggerAndroidNativeUpdate();
      });
    }
    const reloadBtn = bodyEl.querySelector("[data-ab-reload]");
    if (reloadBtn) {
      reloadBtn.addEventListener("click", () => {
        location.reload();
      });
    }
  }

  function renderBankedResetsRow(acc) {
    const list = Array.isArray(acc && acc.banked_resets)
      ? acc.banked_resets.filter((c) => c && Number(c.remaining_count || 0) > 0)
      : [];
    if (!list.length) return "";
    return `
      <div style="display:flex;flex-wrap:wrap;gap:6px;padding-top:6px;border-top:1px dashed var(--mgy-border);">
        ${list.map((c) => {
          const title = c.display_label || "Banked Reset";
          const cnt = Number(c.remaining_count || 0);
          const exp = c.expire_time ? fmtCountdown(c.expire_time) : "";
          const badgeColor = c.claimable ? "var(--mgy-green-text)" : "var(--mgy-ink-2)";
          return `<span style="display:inline-flex;align-items:center;gap:4px;padding:2px 8px;border-radius:var(--agy-radius-field, 18px);font-size:var(--mgy-fs-xs);background:var(--mgy-surface-hover);color:${badgeColor};border:1px solid var(--mgy-border);">
            <b>×${cnt}</b><span>${esc(title)}</span>${exp ? `<span style="color:var(--mgy-ink-3);">· ${esc(exp)}</span>` : ""}
          </span>`;
        }).join("")}
      </div>
    `;
  }

  function renderModelAvailabilitiesRow(acc) {
    const list = Array.isArray(acc && acc.model_availabilities) ? acc.model_availabilities.filter((m) => m && m.model_id) : [];
    if (!list.length) return "";
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    const secLbl = pick("模型可用状态（2.40）", "模型可用狀態（2.40）", "Model Availability (2.40)", "モデル利用可否 (2.40)", "Model Kullanılabilirliği (2.40)");
    return `
      <div class="mgy-v240-avail-list">
        <div style="font-size:var(--mgy-fs-xs);font-weight:600;color:var(--mgy-ink-2);">${esc(secLbl)}</div>
        ${list.map((m) => {
          const st = String(m.state || "").toUpperCase();
          const isOk = st.includes("AVAILABLE") && !st.includes("UNAVAILABLE");
          const isBad = st.includes("UNAVAILABLE") || st.includes("DENIED") || st.includes("BLOCKED");
          const cls = isOk ? "ok" : (isBad ? "err" : "warn");
          const stLbl = isOk
            ? pick("可用", "可用", "Available", "利用可能", "Kullanılabilir")
            : (isBad
              ? pick("不可用", "不可用", "Unavailable", "利用不可", "Kullanılamaz")
              : pick("受限", "受限", "Restricted", "制限あり", "Kısıtlı"));
          return `
            <div class="mgy-v240-avail-item">
              <div style="min-width:0;display:flex;flex-direction:column;gap:2px;">
                <span class="mgy-v240-mono" style="color:var(--mgy-ink);font-weight:500;">${esc(m.model_id)}</span>
                ${m.explanation ? `<span style="color:var(--mgy-ink-3);line-height:1.35;">${esc(m.explanation)}</span>` : ""}
              </div>
              <span class="mgy-v240-badge ${cls}">${esc(stLbl)}</span>
            </div>
          `;
        }).join("")}
      </div>
    `;
  }

  // ---- Antigravity 2.40.0 Native Memories, Project Archive, Remote Agents & Remote Plugins ----

  function syncSelectedMemoryDraft(item) {
    const st = cockpitState.memories;
    if (!item) {
      st.selectedId = "";
      st.draftTitle = "";
      st.draftScope = "user";
      st.draftPath = "";
      st.draftContent = "";
      st.draftSource = st.nativeEnabled ? "native" : "local";
      st.draftEtag = "";
      st.conflictMsg = "";
      return;
    }
    st.creating = false;
    st.selectedId = item.id || "";
    st.draftTitle = item.title || "";
    st.draftScope = item.scope || "user";
    st.draftPath = item.path || "";
    st.draftContent = item.content || "";
    st.draftSource = item.source || "local";
    st.draftEtag = item.etag || "";
    st.conflictMsg = "";
    st.confirmDeleteId = "";
  }

  async function loadV240Memories(forceRefreshSelected) {
    const st = cockpitState.memories;
    if (st.loading) return;
    st.loading = true;
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "memories" && !st.items.length) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const res = await fetch("/gateway/memories", { credentials: "same-origin" });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error((data && data.error) || ("HTTP " + res.status));
      st.items = Array.isArray(data.items) ? data.items : [];
      st.nativeEnabled = !!data.nativeEnabled;
      st.nativeScopes = Array.isArray(data.nativeScopes) ? data.nativeScopes : [];
      st.memoryRoot = String(data.memoryRoot || "");
      const existing = st.items.find((it) => it && it.id === st.selectedId);
      if (existing) {
        if (forceRefreshSelected || !st.creating) syncSelectedMemoryDraft(existing);
      } else if (!st.creating && st.items.length) {
        syncSelectedMemoryDraft(st.items[0]);
      } else if (!st.items.length) {
        syncSelectedMemoryDraft(null);
      }
    } catch (e) {
      st.error = String((e && e.message) || e || "加载失败");
    } finally {
      st.loading = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "memories") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function refreshSelectedNativeMemory() {
    const st = cockpitState.memories;
    if (st.draftSource !== "native" || !st.draftPath) return;
    try {
      const qs = new URLSearchParams({ action: "get", scope: st.draftScope || "", path: st.draftPath });
      const res = await fetch("/gateway/memories?" + qs.toString(), { credentials: "same-origin" });
      const data = await res.json().catch(() => ({}));
      if (res.ok && data && data.ok && data.item) {
        const idx = st.items.findIndex((x) => x.id === data.item.id || (x.source === "native" && x.scope === data.item.scope && x.path === data.item.path));
        if (idx >= 0) st.items[idx] = data.item;
        syncSelectedMemoryDraft(data.item);
        flashCockpitSyncPill(IS_EN ? "Refreshed" : "已刷新最新版本", false);
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "memories") renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  async function saveV240Memory() {
    const st = cockpitState.memories;
    if (st.saving) return;
    st.saving = true;
    st.conflictMsg = "";
    st.error = "";
    const modal0 = getLiveCockpitModal();
    if (modal0 && cockpitState.tab === "memories") renderCockpitBody(modal0, { resetScroll: false });
    try {
      const payload = {
        action: "upsert",
        source: st.draftSource || (st.nativeEnabled ? "native" : "local"),
        scope: st.draftScope || "user",
        path: st.draftPath || "",
        title: st.draftTitle || "",
        content: st.draftContent || "",
        expectedEtag: st.draftEtag || ""
      };
      const res = await fetch("/gateway/memories", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
      });
      const data = await res.json().catch(() => ({}));
      if (res.status === 409 || res.status === 412 || /etag|conflict|precondition/i.test(String((data && data.error) || ""))) {
        st.conflictMsg = IS_EN
          ? "ETag conflict: this memory changed upstream. Refresh to merge latest content."
          : "ETag 版本冲突：该记忆已在其他端更新，请先刷新最新版本后再保存。";
        flashCockpitSyncPill(IS_EN ? "ETag conflict" : "ETag 冲突", true);
        return;
      }
      if (!res.ok || (data && data.ok === false)) {
        throw new Error((data && (data.error || data.message)) || ("HTTP " + res.status));
      }
      st.creating = false;
      if (data && data.item) {
        st.selectedId = data.item.id || st.selectedId;
      }
      await loadV240Memories(true);
      flashCockpitSyncPill(IS_EN ? "Saved" : "记忆已保存", false);
    } catch (e) {
      st.error = String((e && e.message) || e || "保存失败");
      flashCockpitSyncPill(IS_EN ? "Save failed" : "保存失败", true);
    } finally {
      st.saving = false;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "memories") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  async function deleteV240Memory(item) {
    const st = cockpitState.memories;
    if (!item || st.deleting) return;
    st.deleting = true;
    st.error = "";
    try {
      const res = await fetch("/gateway/memories", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          action: "delete",
          source: item.source || "local",
          scope: item.scope || "",
          path: item.path || "",
          expectedEtag: item.etag || ""
        })
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok || (data && data.ok === false)) {
        throw new Error((data && (data.error || data.message)) || ("HTTP " + res.status));
      }
      st.confirmDeleteId = "";
      st.selectedId = "";
      await loadV240Memories(true);
      flashCockpitSyncPill(IS_EN ? "Deleted" : "已删除记忆", false);
    } catch (e) {
      st.error = String((e && e.message) || e || "删除失败");
      flashCockpitSyncPill(IS_EN ? "Delete failed" : "删除失败", true);
    } finally {
      st.deleting = false;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "memories") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  async function clearV240NativeScope(scope) {
    const st = cockpitState.memories;
    if (!scope || st.deleting) return;
    st.deleting = true;
    st.error = "";
    try {
      const res = await fetch("/gateway/memories", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action: "clear_scope", source: "native", scope: scope })
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok || (data && data.ok === false)) {
        throw new Error((data && (data.error || data.message)) || ("HTTP " + res.status));
      }
      st.confirmClearScope = "";
      st.selectedId = "";
      await loadV240Memories(true);
      const cnt = Number((data && data.deletedCount) || 0);
      flashCockpitSyncPill(IS_EN ? `Cleared ${cnt}` : `已清空 ${cnt} 条记忆`, false);
    } catch (e) {
      st.error = String((e && e.message) || e || "清空失败");
      flashCockpitSyncPill(IS_EN ? "Clear failed" : "清空失败", true);
    } finally {
      st.deleting = false;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "memories") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  async function loadV240ProjectsArchive() {
    const st = cockpitState.projectsArchive;
    if (st.loading) return;
    st.loading = true;
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "projects_archive" && !st.items.length) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const res = await fetch("/gateway/projects", { credentials: "same-origin" });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error((data && data.error) || ("HTTP " + res.status));
      st.items = Array.isArray(data.projects) ? data.projects : (Array.isArray(data) ? data : []);
    } catch (e) {
      st.error = String((e && e.message) || e || "加载项目列表失败");
    } finally {
      st.loading = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "projects_archive") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function toggleV240ProjectArchive(projectId, archived) {
    const st = cockpitState.projectsArchive;
    if (!projectId || st.busyId) return;
    st.busyId = projectId;
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "projects_archive") renderCockpitBody(m0, { resetScroll: false });
    try {
      const res = await fetch("/gateway/projects/archive", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: projectId, archived: !!archived })
      });
      const data = await res.json().catch(() => ({}));
      if (data && data.unsupported) {
        st.error = data.message || (IS_EN ? "Requires Antigravity 2.40.0+" : "需要 Antigravity 2.40.0+");
        flashCockpitSyncPill(IS_EN ? "Unsupported" : "版本不支持", true);
        return;
      }
      if (!res.ok || !data || !data.ok) {
        throw new Error((data && (data.error || data.message)) || ("HTTP " + res.status));
      }
      st.items = st.items.map((p) => (p && p.id === projectId ? Object.assign({}, p, { archived: !!archived }) : p));
      flashCockpitSyncPill(archived ? (IS_EN ? "Project archived" : "项目已归档") : (IS_EN ? "Project restored" : "项目已恢复"), false);
    } catch (e) {
      st.error = String((e && e.message) || e || "操作失败");
      flashCockpitSyncPill(IS_EN ? "Failed" : "操作失败", true);
    } finally {
      st.busyId = "";
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "projects_archive") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  async function loadV240RemoteAgents() {
    const st = cockpitState.remoteAgents;
    if (st.loading) return;
    st.loading = true;
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "remote_agents" && !st.agents.length && !st.invitations.length) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const res = await fetch("/gateway/remote-agents", { credentials: "same-origin" });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error((data && data.error) || ("HTTP " + res.status));
      st.supported = data.supported !== false;
      st.agents = Array.isArray(data.agents) ? data.agents : [];
      st.unreadStates = Array.isArray(data.unreadStates) ? data.unreadStates : [];
      st.invitations = Array.isArray(data.invitations) ? data.invitations : [];
      st.explicitMembershipEnabled = !!data.explicitMembershipEnabled;
    } catch (e) {
      st.error = String((e && e.message) || e || "加载远程智能体失败");
    } finally {
      st.loading = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "remote_agents") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function postV240RemoteAgentAction(payload, busyKey, okMsg) {
    const st = cockpitState.remoteAgents;
    if (st.busyKey) return null;
    st.busyKey = busyKey || "op";
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "remote_agents") renderCockpitBody(m0, { resetScroll: false });
    try {
      const res = await fetch("/gateway/remote-agents", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok || !data || data.ok === false) {
        throw new Error((data && (data.error || data.message)) || (data && data.unsupported ? "当前版本不支持" : ("HTTP " + res.status)));
      }
      if (okMsg) flashCockpitSyncPill(okMsg, false);
      return data;
    } catch (e) {
      st.error = String((e && e.message) || e || "操作失败");
      flashCockpitSyncPill(IS_EN ? "Action failed" : "操作失败", true);
      return null;
    } finally {
      st.busyKey = "";
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "remote_agents") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  async function loadV240RemotePlugins() {
    const st = cockpitState.remotePlugins;
    if (st.loading) return;
    st.loading = true;
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "remote_plugins" && !st.plugins.length) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const qs = st.userScope ? ("?userScope=" + encodeURIComponent(st.userScope)) : "";
      const res = await fetch("/gateway/remote-plugins" + qs, { credentials: "same-origin" });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error((data && data.error) || ("HTTP " + res.status));
      st.supported = data.supported !== false;
      st.plugins = Array.isArray(data.plugins) ? data.plugins : [];
      st.sessionValid = !!data.sessionValid;
      st.sessionError = String(data.sessionError || "");
    } catch (e) {
      st.error = String((e && e.message) || e || "加载远程插件失败");
    } finally {
      st.loading = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "remote_plugins") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function postV240RemotePluginAction(payload, busyKey, okMsg) {
    const st = cockpitState.remotePlugins;
    if (st.busyKey) return null;
    st.busyKey = busyKey || "op";
    st.error = "";
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "remote_plugins") renderCockpitBody(m0, { resetScroll: false });
    try {
      const res = await fetch("/gateway/remote-plugins", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok || !data || data.ok === false) {
        throw new Error((data && (data.error || data.message)) || (data && data.unsupported ? "当前版本不支持" : ("HTTP " + res.status)));
      }
      if (okMsg) flashCockpitSyncPill(okMsg, false);
      return data;
    } catch (e) {
      st.error = String((e && e.message) || e || "操作失败");
      flashCockpitSyncPill(IS_EN ? "Action failed" : "操作失败", true);
      return null;
    } finally {
      st.busyKey = "";
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "remote_plugins") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  function filterV240Memories(st) {
    const q = String(st.query || "").trim().toLowerCase();
    const sf = String(st.scopeFilter || "all");
    return (Array.isArray(st.items) ? st.items : []).filter((it) => {
      if (!it) return false;
      const scope = String(it.scope || "").toLowerCase();
      const src = String(it.source || "local").toLowerCase();
      if (sf === "user" && !(src === "native" && scope !== "workspace")) return false;
      if (sf === "workspace" && scope !== "workspace") return false;
      if (sf === "rules" && src === "native") return false;
      if (q) {
        const hay = `${it.title || ""} ${it.path || ""} ${it.description || ""} ${it.content || ""}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }

  function renderV240MemoriesTabHtml(pick) {
    const st = cockpitState.memories;
    if (st.loading && !st.items.length) return renderLoadingSkeletonHtml("accounts");
    const filtered = filterV240Memories(st);
    const activeItem = !st.creating ? (filtered.find((x) => x.id === st.selectedId) || st.items.find((x) => x.id === st.selectedId) || null) : null;
    const scopes = [
      { id: "all", label: pick("全部", "全部", "All", "すべて", "Tümü") },
      { id: "user", label: pick("用户记忆", "使用者記憶", "User Memory", "ユーザー記憶", "Kullanıcı Belleği") },
      { id: "workspace", label: pick("工作区记忆", "工作區記憶", "Workspace", "ワークスペース", "Çalışma Alanı") },
      { id: "rules", label: pick("全局规则", "全域規則", "Rules", "ルール", "Kurallar") }
    ];
    const clearTargetScope = st.scopeFilter === "workspace" ? "workspace" : (st.nativeScopes[0] || "user");
    const isConfirmingClear = st.confirmClearScope && st.confirmClearScope === clearTargetScope;

    return `
      <div class="mgy-v240-toolbar">
        <div class="mgy-v240-seg-group" role="tablist">
          ${scopes.map((sc) => `
            <button type="button" role="tab" aria-selected="${st.scopeFilter === sc.id ? "true" : "false"}" data-mem-scope="${esc(sc.id)}" class="mgy-v240-seg-btn${st.scopeFilter === sc.id ? " active" : ""}">${esc(sc.label)}</button>
          `).join("")}
        </div>
        <div style="display:inline-flex;align-items:center;gap:8px;flex-wrap:wrap;">
          <input type="search" data-mem-search class="mgy-v240-input" style="width:180px;" placeholder="${esc(pick("搜索路径或内容…", "搜尋路徑或內容…", "Search memories…", "パスや内容を検索…", "Belleklerde ara…"))}" value="${esc(st.query || "")}" />
          <button type="button" data-mem-new class="mgy-sc-btn sm">${ICONS.plus}<span>${esc(pick("新建记忆", "新增記憶", "New Memory", "新規記憶", "Yeni Bellek"))}</span></button>
          ${st.nativeEnabled ? (isConfirmingClear ? `
            <button type="button" data-mem-clear-confirm="${esc(clearTargetScope)}" class="mgy-sc-btn danger sm" ${st.deleting ? "disabled" : ""}>${esc(pick("确认清空", "確認清空", "Confirm Clear", "消去を確定", "Temizlemeyi Onayla"))}</button>
            <button type="button" data-mem-clear-cancel class="mgy-sc-btn sm">${esc(pick("取消", "取消", "Cancel", "キャンセル", "İptal"))}</button>
          ` : `
            <button type="button" data-mem-clear-ask="${esc(clearTargetScope)}" class="mgy-sc-btn sm" data-mgy-tip="${esc(pick("清空当前作用域下的全部原生记忆", "清空目前作用域下的全部原生記憶", "Clear all native memories in this scope", "このスコープのネイティブ記憶をすべて削除", "Bu kapsamdaki tüm yerel bellekleri temizle"))}">${ICONS.trash}<span>${esc(pick("清空作用域", "清空作用域", "Clear Scope", "スコープ消去", "Kapsamı Temizle"))}</span></button>
          `) : ""}
        </div>
      </div>
      ${st.memoryRoot ? `<div class="mgy-v240-mono" style="padding:0 4px;">${esc(pick("原生记忆根目录", "原生記憶根目錄", "Memory Root", "メモリルート", "Bellek Kökü"))}: ${esc(st.memoryRoot)}</div>` : ""}
      ${st.error ? `<div class="mgy-sc-card mgy-sc-card-pad" style="border-color:var(--mgy-red);color:var(--mgy-red-text);font-size:var(--mgy-fs-xs);">${esc(st.error)}</div>` : ""}
      <div class="mgy-v240-split">
        <div class="mgy-v240-mem-list">
          ${filtered.length ? filtered.map((it) => {
            const isSel = !st.creating && it.id === st.selectedId;
            const isNative = it.source === "native";
            const scopeLbl = isNative ? (it.scope || "native") : (it.scope || it.source || "rule");
            return `
              <button type="button" data-mem-select="${esc(it.id)}" class="mgy-v240-mem-row${isSel ? " active" : ""}">
                <div style="width:100%;display:flex;align-items:center;justify-content:space-between;gap:6px;">
                  <span style="font-size:var(--mgy-fs-sm);font-weight:500;color:var(--mgy-ink);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(it.title || it.path || "Memory")}</span>
                  <span class="mgy-v240-badge micro ${isNative ? "accent" : ""}">${esc(scopeLbl)}</span>
                </div>
                <span class="mgy-v240-mono" style="max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(it.path || "")}</span>
                ${it.description ? `<span style="font-size:var(--mgy-fs-2xs, 11px);color:var(--mgy-ink-3);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:100%;">${esc(it.description)}</span>` : ""}
              </button>
            `;
          }).join("") : `<div class="mgy-v240-empty">${esc(pick("当前筛选下暂无记忆或规则文件", "目前篩選下暫無記憶或規則檔案", "No memories or rules match the current filter.", "一致する記憶やルールがありません。", "Mevcut filtreyle eşleşen bellek veya kural yok."))}</div>`}
        </div>
        <div class="mgy-v240-mem-pane">
          ${(st.creating || activeItem) ? `
            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
              <div style="min-width:0;display:flex;flex-direction:column;gap:4px;">
                <div style="font-weight:600;font-size:var(--mgy-fs-base);color:var(--mgy-ink);">${esc(st.creating ? pick("新建原生记忆", "新增原生記憶", "Create Memory", "記憶を新規作成", "Yeni Bellek Oluştur") : (activeItem.title || activeItem.path))}</div>
                ${!st.creating && st.draftPath ? `<div class="mgy-v240-mono">${esc(st.draftPath)}</div>` : ""}
              </div>
              <div style="display:inline-flex;align-items:center;gap:6px;flex-wrap:wrap;">
                ${st.draftSource === "native" && st.draftEtag ? `<span class="mgy-v240-badge ok" data-mgy-tip="${esc("ETag: " + st.draftEtag)}">${ICONS.shield}<span>${esc(pick("ETag 校验已启用", "ETag 校驗已啟用", "ETag Protected", "ETag 保護有効", "ETag Korumalı"))}</span></span>` : ""}
                ${!st.creating && st.draftSource === "native" ? `<button type="button" data-mem-get-fresh class="mgy-sc-btn sm" data-mgy-tip="${esc(pick("拉取上游最新内容与 ETag", "拉取上游最新內容與 ETag", "Fetch latest content & ETag", "最新内容と ETag を取得", "Son içerik ve ETag al"))}">${ICONS.refresh}</button>` : ""}
              </div>
            </div>
            ${st.creating ? `
              <div style="display:grid;grid-template-columns:1fr 1fr;gap:8px;">
                <input type="text" data-mem-draft-title class="mgy-v240-input" placeholder="${esc(pick("记忆标题或文件名（如 style.md）", "記憶標題或檔名", "Title or path (e.g. style.md)", "タイトルまたはファイル名", "Başlık veya dosya adı"))}" value="${esc(st.draftTitle || "")}" />
                <select data-mem-draft-scope class="mgy-sc-select">
                  ${st.nativeEnabled ? `<option value="user"${st.draftScope === "user" ? " selected" : ""}>${esc(pick("原生 · 用户记忆", "原生 · 使用者記憶", "Native · User", "ネイティブ・ユーザー", "Yerel · Kullanıcı"))}</option>` : ""}
                  <option value="workspace"${st.draftScope === "workspace" ? " selected" : ""}>${esc(pick("工作区记忆", "工作區記憶", "Workspace", "ワークスペース", "Çalışma Alanı"))}</option>
                  <option value="global"${st.draftScope === "global" ? " selected" : ""}>${esc(pick("全局规则 (.agents/rules)", "全域規則 (.agents/rules)", "Global Rule", "グローバルルール", "Genel Kural"))}</option>
                </select>
              </div>
            ` : ""}
            ${st.conflictMsg ? `
              <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 10px;border-radius:var(--agy-radius-field, 18px);background:var(--mgy-red-soft);color:var(--mgy-red-text);font-size:var(--mgy-fs-xs);">
                <span>${esc(st.conflictMsg)}</span>
                <button type="button" data-mem-get-fresh class="mgy-sc-btn sm">${esc(pick("刷新版本", "重新整理", "Reload Latest", "最新を読込", "Yenile"))}</button>
              </div>
            ` : ""}
            <textarea data-mem-draft-content class="mgy-v240-textarea" placeholder="${esc(pick("输入 Markdown 格式的记忆或规则内容…", "輸入 Markdown 格式的記憶或規則內容…", "Write memory or rule instructions in Markdown…", "Markdown 形式で記憶やルールを入力…", "Markdown formatında bellek içeriği yazın…"))}" ${!st.creating && activeItem && activeItem.editable === false ? "readonly" : ""}>${esc(st.draftContent || "")}</textarea>
            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
              <div style="display:inline-flex;align-items:center;gap:6px;">
                ${!st.creating && activeItem && activeItem.editable !== false ? (st.confirmDeleteId === activeItem.id ? `
                  <button type="button" data-mem-del-confirm class="mgy-sc-btn danger sm" ${st.deleting ? "disabled" : ""}>${esc(pick("确认删除", "確認刪除", "Confirm Delete", "削除を確定", "Silmeyi Onayla"))}</button>
                  <button type="button" data-mem-del-cancel class="mgy-sc-btn sm">${esc(pick("取消", "取消", "Cancel", "キャンセル", "İptal"))}</button>
                ` : `
                  <button type="button" data-mem-del-ask class="mgy-sc-btn sm">${ICONS.trash}<span>${esc(pick("删除", "刪除", "Delete", "削除", "Sil"))}</span></button>
                `) : ""}
              </div>
              <div style="display:inline-flex;align-items:center;gap:8px;">
                ${st.creating ? `<button type="button" data-mem-create-cancel class="mgy-sc-btn sm">${esc(pick("取消", "取消", "Cancel", "キャンセル", "İptal"))}</button>` : ""}
                ${(st.creating || (activeItem && activeItem.editable !== false)) ? `<button type="button" data-mem-save class="mgy-sc-btn primary sm" ${st.saving ? "disabled" : ""}>${esc(st.saving ? pick("保存中…", "儲存中…", "Saving…", "保存中…", "Kaydediliyor…") : pick("保存记忆", "儲存記憶", "Save Memory", "記憶を保存", "Belleği Kaydet"))}</button>` : `<span class="mgy-v240-badge">${esc(pick("只读规则", "唯讀規則", "Read-only", "読み取り専用", "Salt okunur"))}</span>`}
              </div>
            </div>
          ` : `<div class="mgy-v240-empty">${esc(pick("从左侧选择一条记忆查看或编辑，或点击右上角新建。", "從左側選擇一條記憶檢視或編輯，或點擊右上角新增。", "Select a memory on the left to inspect or edit, or create a new one.", "左側から記憶を選択して編集するか、新規作成してください。", "Düzenlemek için soldan bir bellek seçin veya yeni oluşturun."))}</div>`}
        </div>
      </div>
    `;
  }

  function bindV240MemoriesEvents(bodyEl, modal) {
    const st = cockpitState.memories;
    bodyEl.querySelectorAll("[data-mem-scope]").forEach((b) => {
      b.addEventListener("click", () => {
        st.scopeFilter = b.getAttribute("data-mem-scope") || "all";
        st.confirmClearScope = "";
        renderCockpitBody(modal, { resetScroll: false });
      });
    });
    const searchEl = bodyEl.querySelector("[data-mem-search]");
    if (searchEl) {
      searchEl.addEventListener("input", () => {
        st.query = searchEl.value;
        renderCockpitBody(modal, { resetScroll: false });
        const liveInput = modal.querySelector("[data-mem-search]");
        if (liveInput) {
          liveInput.focus();
          liveInput.setSelectionRange(liveInput.value.length, liveInput.value.length);
        }
      });
    }
    const newBtn = bodyEl.querySelector("[data-mem-new]");
    if (newBtn) {
      newBtn.addEventListener("click", () => {
        st.creating = true;
        st.draftTitle = "";
        st.draftPath = "";
        st.draftContent = "";
        st.draftScope = st.nativeEnabled ? "user" : "global";
        st.draftSource = st.nativeEnabled ? "native" : "local";
        st.draftEtag = "";
        st.conflictMsg = "";
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    bodyEl.querySelectorAll("[data-mem-select]").forEach((b) => {
      b.addEventListener("click", () => {
        const id = b.getAttribute("data-mem-select");
        const found = st.items.find((x) => x && x.id === id);
        if (found) {
          syncSelectedMemoryDraft(found);
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    });
    const titleEl = bodyEl.querySelector("[data-mem-draft-title]");
    if (titleEl) {
      titleEl.addEventListener("input", () => {
        st.draftTitle = titleEl.value;
        if (st.creating) st.draftPath = "";
      });
    }
    const scopeSel = bodyEl.querySelector("[data-mem-draft-scope]");
    if (scopeSel) {
      scopeSel.addEventListener("change", () => {
        st.draftScope = scopeSel.value;
        st.draftSource = (st.nativeEnabled && (st.draftScope === "user" || st.draftScope === "workspace")) ? "native" : "local";
      });
    }
    const contentEl = bodyEl.querySelector("[data-mem-draft-content]");
    if (contentEl) {
      contentEl.addEventListener("input", () => { st.draftContent = contentEl.value; });
    }
    const saveBtn = bodyEl.querySelector("[data-mem-save]");
    if (saveBtn) saveBtn.addEventListener("click", () => saveV240Memory());
    const cancelCreateBtn = bodyEl.querySelector("[data-mem-create-cancel]");
    if (cancelCreateBtn) {
      cancelCreateBtn.addEventListener("click", () => {
        st.creating = false;
        const fallback = st.items.find((x) => x && x.id === st.selectedId) || st.items[0] || null;
        syncSelectedMemoryDraft(fallback);
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    bodyEl.querySelectorAll("[data-mem-get-fresh]").forEach((b) => {
      b.addEventListener("click", () => refreshSelectedNativeMemory());
    });
    const delAsk = bodyEl.querySelector("[data-mem-del-ask]");
    if (delAsk) {
      delAsk.addEventListener("click", () => {
        st.confirmDeleteId = st.selectedId;
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    const delCancel = bodyEl.querySelector("[data-mem-del-cancel]");
    if (delCancel) {
      delCancel.addEventListener("click", () => {
        st.confirmDeleteId = "";
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    const delConfirm = bodyEl.querySelector("[data-mem-del-confirm]");
    if (delConfirm) {
      delConfirm.addEventListener("click", () => {
        const cur = st.items.find((x) => x && x.id === st.selectedId);
        if (cur) deleteV240Memory(cur);
      });
    }
    const clearAsk = bodyEl.querySelector("[data-mem-clear-ask]");
    if (clearAsk) {
      clearAsk.addEventListener("click", () => {
        st.confirmClearScope = clearAsk.getAttribute("data-mem-clear-ask") || "";
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    const clearCancel = bodyEl.querySelector("[data-mem-clear-cancel]");
    if (clearCancel) {
      clearCancel.addEventListener("click", () => {
        st.confirmClearScope = "";
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    const clearConfirm = bodyEl.querySelector("[data-mem-clear-confirm]");
    if (clearConfirm) {
      clearConfirm.addEventListener("click", () => {
        const sc = clearConfirm.getAttribute("data-mem-clear-confirm") || "";
        if (sc) clearV240NativeScope(sc);
      });
    }
  }

  function renderV240ProjectsArchiveTabHtml(pick) {
    const st = cockpitState.projectsArchive;
    if (st.loading && !st.items.length) return renderLoadingSkeletonHtml("accounts");
    const active = st.items.filter((p) => p && !p.archived);
    const archived = st.items.filter((p) => p && !!p.archived);
    const renderRow = (p, isArch) => {
      const canToggle = Boolean(p.id);
      const isBusy = st.busyId === p.id;
      return `
        <div class="mgy-v240-row">
          <div style="min-width:0;display:flex;flex-direction:column;gap:3px;">
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
              <span style="font-size:var(--mgy-fs-sm);font-weight:600;color:var(--mgy-ink);">${esc(p.alias || p.name || p.path || "Project")}</span>
              ${Number(p.sessionCount || 0) > 0 ? `<span class="mgy-v240-badge micro">${Number(p.sessionCount)} ${esc(pick("会话", "會話", "chats", "会話", "sohbet"))}</span>` : ""}
              ${isArch ? `<span class="mgy-v240-badge micro warn">${esc(pick("已归档", "已歸檔", "Archived", "アーカイブ済み", "Arşivlendi"))}</span>` : ""}
            </div>
            <div class="mgy-v240-mono">${esc(p.path || p.uri || "")}</div>
          </div>
          ${canToggle ? `
            <button type="button" data-proj-archive="${esc(p.id)}" data-proj-next="${isArch ? "0" : "1"}" class="mgy-sc-btn sm" ${isBusy ? "disabled" : ""}>
              ${esc(isBusy ? pick("处理中…", "處理中…", "Working…", "処理中…", "İşleniyor…") : (isArch ? pick("恢复项目", "恢復專案", "Restore", "復元", "Geri Yükle") : pick("归档", "歸檔", "Archive", "アーカイブ", "Arşivle")))}
            </button>
          ` : `<span class="mgy-v240-badge micro">${esc(pick("仅本地目录", "僅本地目錄", "Local only", "ローカルのみ", "Yalnızca yerel"))}</span>`}
        </div>
      `;
    };
    return `
      ${st.error ? `<div class="mgy-sc-card mgy-sc-card-pad" style="border-color:var(--mgy-red);color:var(--mgy-red-text);font-size:var(--mgy-fs-xs);">${esc(st.error)}</div>` : ""}
      <div class="mgy-sc-sec-title">${esc(pick("活跃项目", "活躍專案", "Active Projects", "アクティブなプロジェクト", "Etkin Projeler"))} (${active.length})</div>
      <div class="mgy-sc-card">
        ${active.length ? active.map((p) => renderRow(p, false)).join("") : `<div class="mgy-v240-empty">${esc(pick("暂无活跃项目", "暫無活躍專案", "No active projects", "アクティブなプロジェクトはありません", "Etkin proje yok"))}</div>`}
      </div>
      <div class="mgy-sc-sec-title" style="justify-content:space-between;">
        <span>${esc(pick("已归档项目", "已歸檔專案", "Archived Projects", "アーカイブ済みプロジェクト", "Arşivlenen Projeler"))} (${archived.length})</span>
        <button type="button" data-proj-toggle-archived class="mgy-ghost-sm">${esc(st.showArchived ? pick("收起", "收起", "Collapse", "折りたたむ", "Daralt") : pick("展开", "展開", "Expand", "展開", "Genişlet"))}</button>
      </div>
      ${st.showArchived ? `
        <div class="mgy-sc-card">
          ${archived.length ? archived.map((p) => renderRow(p, true)).join("") : `<div class="mgy-v240-empty">${esc(pick("暂无已归档项目", "暫無已歸檔專案", "No archived projects yet.", "アーカイブされたプロジェクトはありません。", "Henüz arşivlenen proje yok."))}</div>`}
        </div>
      ` : ""}
    `;
  }

  function bindV240ProjectsArchiveEvents(bodyEl, modal) {
    const st = cockpitState.projectsArchive;
    const tog = bodyEl.querySelector("[data-proj-toggle-archived]");
    if (tog) {
      tog.addEventListener("click", () => {
        st.showArchived = !st.showArchived;
        renderCockpitBody(modal, { resetScroll: false });
      });
    }
    bodyEl.querySelectorAll("[data-proj-archive]").forEach((b) => {
      b.addEventListener("click", () => {
        const id = b.getAttribute("data-proj-archive");
        const nextArch = b.getAttribute("data-proj-next") === "1";
        if (id) toggleV240ProjectArchive(id, nextArch);
      });
    });
  }

  function renderV240RemoteAgentsTabHtml(pick) {
    const st = cockpitState.remoteAgents;
    if (st.loading && !st.agents.length && !st.invitations.length) return renderLoadingSkeletonHtml("accounts");
    if (!st.supported) {
      return `<div class="mgy-sc-card"><div class="mgy-v240-empty">${esc(pick("当前 Antigravity 实例未启用 2.40 远程智能体协作能力。", "目前 Antigravity 實例未啟用 2.40 遠端智能體協作能力。", "Remote agent collaboration requires Antigravity 2.40.0+.", "リモートエージェント連携には Antigravity 2.40.0+ が必要です。", "Uzak ajan iş birliği için Antigravity 2.40.0+ gerekir."))}</div></div>`;
    }
    const unreadByAgent = Object.create(null);
    (st.unreadStates || []).forEach((u) => {
      if (u && u.agentId) unreadByAgent[u.agentId] = u;
    });
    return `
      ${st.error ? `<div class="mgy-sc-card mgy-sc-card-pad" style="border-color:var(--mgy-red);color:var(--mgy-red-text);font-size:var(--mgy-fs-xs);">${esc(st.error)}</div>` : ""}
      <div class="mgy-sc-sec-title">${esc(pick("待处理邀请", "待處理邀請", "Pending Invitations", "保留中の招待", "Bekleyen Davetler"))} (${st.invitations.length})</div>
      <div class="mgy-sc-card">
        ${st.invitations.length ? st.invitations.map((inv) => {
          const aid = inv.agentId || "";
          return `
            <div class="mgy-v240-row">
              <div style="min-width:0;display:flex;flex-direction:column;gap:3px;">
                <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                  <span style="font-weight:600;color:var(--mgy-ink);font-size:var(--mgy-fs-sm);">${esc(inv.displayName || aid || "Remote Agent")}</span>
                  ${inv.role ? `<span class="mgy-v240-badge micro">${esc(inv.role)}</span>` : ""}
                </div>
                <div style="font-size:var(--mgy-fs-xs);color:var(--mgy-ink-3);">${esc(inv.invitedByUsername ? (pick("邀请人", "邀請人", "Invited by", "招待者", "Davet eden") + ": " + inv.invitedByUsername) : aid)}</div>
              </div>
              <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;">
                <button type="button" data-ra-invite-act="ACCEPT" data-ra-id="${esc(aid)}" class="mgy-sc-btn primary sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("接受", "接受", "Accept", "承諾", "Kabul Et"))}</button>
                <button type="button" data-ra-invite-act="DECLINE" data-ra-id="${esc(aid)}" class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("拒绝", "拒絕", "Decline", "辞退", "Reddet"))}</button>
              </div>
            </div>
          `;
        }).join("") : `<div class="mgy-v240-empty">${esc(pick("暂无待处理的智能体协作邀请", "暫無待處理的智能體協作邀請", "No pending agent invitations.", "保留中の招待はありません。", "Bekleyen ajan daveti yok."))}</div>`}
      </div>

      <div class="mgy-sc-sec-title">${esc(pick("远程智能体与未读汇总", "遠端智能體與未讀彙總", "Remote Agents & Unread States", "リモートエージェントと未読状態", "Uzak Ajanlar ve Okunmamışlar"))} (${st.agents.length})</div>
      <div class="mgy-sc-card">
        ${st.agents.length ? st.agents.map((ag) => {
          const aid = ag.agentId || ag.id || ag.name || "";
          const u = unreadByAgent[aid] || {};
          const mentions = Number(u.unreadMentionCount || 0);
          const cards = Number(u.pendingCardCount || 0);
          const actionable = Number(u.actionableSessionCount || 0);
          return `
            <div class="mgy-v240-row">
              <div style="min-width:0;display:flex;flex-direction:column;gap:3px;">
                <span style="font-weight:600;color:var(--mgy-ink);font-size:var(--mgy-fs-sm);">${esc(ag.displayName || ag.name || aid)}</span>
                <span class="mgy-v240-mono">${esc(aid)}</span>
              </div>
              <div style="display:inline-flex;align-items:center;gap:6px;flex-wrap:wrap;justify-content:flex-end;">
                ${u.hasUnread ? `<span class="mgy-v240-badge accent">${esc(pick("有未读", "有未讀", "Unread", "未読あり", "Okunmamış"))}</span>` : `<span class="mgy-v240-badge">${esc(pick("已读", "已讀", "Caught up", "既読", "Güncel"))}</span>`}
                ${mentions > 0 ? `<span class="mgy-v240-badge warn">@${mentions}</span>` : ""}
                ${cards > 0 ? `<span class="mgy-v240-badge warn">${cards} ${esc(pick("待审批", "待審批", "pending", "保留カード", "bekleyen"))}</span>` : ""}
                ${actionable > 0 ? `<span class="mgy-v240-badge">${actionable} ${esc(pick("待处理", "待處理", "actionable", "要対応", "işlem"))}</span>` : ""}
                <button type="button" data-ra-pick-agent="${esc(aid)}" class="mgy-sc-btn sm">${esc(pick("协作工具", "協作工具", "Tools", "ツール", "Araçlar"))}</button>
              </div>
            </div>
          `;
        }).join("") : `<div class="mgy-v240-empty">${esc(pick("当前账号尚未加入任何远程智能体", "目前帳號尚未加入任何遠端智能體", "No remote agents configured for this account.", "リモートエージェントはまだ登録されていません。", "Bu hesap için yapılandırılmış uzak ajan yok."))}</div>`}
      </div>

      <div class="mgy-sc-sec-title">${esc(pick("协作操作（在线状态 / 取消消息 / 头像生成 / 配额申请）", "協作操作（在線狀態 / 取消訊息 / 頭像生成 / 配額申請）", "Collaboration Actions (Presence · Cancel · Avatars · Quota)", "連携アクション（プレゼンス・取消・アバター・クォータ）", "İş Birliği İşlemleri"))}</div>
      <div class="mgy-sc-card mgy-sc-card-pad" style="gap:12px;">
        <div style="display:grid;grid-template-columns:1fr 1fr auto auto;gap:8px;align-items:center;">
          <input type="text" data-ra-pres-agent class="mgy-v240-input" placeholder="agentId" value="${esc(st.presenceAgentId || "")}" />
          <input type="text" data-ra-pres-session class="mgy-v240-input" placeholder="sessionId" value="${esc(st.presenceSessionId || "")}" />
          <button type="button" data-ra-pres-get class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("查在线", "查在線", "Presence", "在席確認", "Durum"))}</button>
          <button type="button" data-ra-pres-report class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("上报在线", "上報在線", "Report Active", "在席報告", "Bildir"))}</button>
        </div>
        ${st.presenceData ? `<div class="mgy-v240-mono" style="padding:6px 8px;border-radius:var(--agy-radius-field, 18px);background:var(--mgy-surface-hover);">${esc(JSON.stringify(st.presenceData))}</div>` : ""}

        <div style="display:grid;grid-template-columns:1fr 1fr 1fr auto;gap:8px;align-items:center;padding-top:8px;border-top:1px solid var(--border, var(--mgy-line));">
          <input type="text" data-ra-cancel-agent class="mgy-v240-input" placeholder="agentId" value="${esc(st.cancelAgentId || st.presenceAgentId || "")}" />
          <input type="text" data-ra-cancel-session class="mgy-v240-input" placeholder="sessionId" value="${esc(st.cancelSessionId || st.presenceSessionId || "")}" />
          <input type="text" data-ra-cancel-msg class="mgy-v240-input" placeholder="messageId" value="${esc(st.cancelMessageId || "")}" />
          <button type="button" data-ra-cancel-send class="mgy-sc-btn danger sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("取消消息", "取消訊息", "Cancel Msg", "送信取消", "İptal"))}</button>
        </div>

        <div style="display:grid;grid-template-columns:1fr 110px auto;gap:8px;align-items:center;padding-top:8px;border-top:1px solid var(--border, var(--mgy-line));">
          <input type="text" data-ra-avatar-prompt class="mgy-v240-input" placeholder="${esc(pick("输入智能体头像生成提示词…", "輸入智能體頭像生成提示詞…", "Describe agent avatar to generate…", "アバター生成プロンプト…", "Avatar açıklaması…"))}" value="${esc(st.avatarPrompt || "")}" />
          <input type="text" data-ra-avatar-color class="mgy-v240-input" placeholder="#0F766E" value="${esc(st.avatarColor || "#0F766E")}" />
          <button type="button" data-ra-avatar-gen class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("生成头像", "生成頭像", "Generate Avatars", "アバター生成", "Avatar Üret"))}</button>
        </div>
        ${Array.isArray(st.avatarIcons) && st.avatarIcons.length ? `
          <div style="display:flex;flex-wrap:wrap;gap:8px;">
            ${st.avatarIcons.slice(0, 6).map((ic) => {
              const src = typeof ic === "string" ? (ic.startsWith("data:") || ic.startsWith("http") ? ic : ("data:image/png;base64," + ic)) : "";
              return src ? `<img src="${esc(src)}" alt="Avatar" style="width:44px;height:44px;object-fit:cover;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--border, var(--mgy-line));" />` : "";
            }).join("")}
          </div>
        ` : ""}

        <div style="display:grid;grid-template-columns:1fr 1fr auto;gap:8px;align-items:center;padding-top:8px;border-top:1px solid var(--border, var(--mgy-line));">
          <input type="text" data-ra-quota-agent class="mgy-v240-input" placeholder="agentId" value="${esc(st.quotaAgentId || st.presenceAgentId || "")}" />
          <input type="text" data-ra-quota-reason class="mgy-v240-input" placeholder="${esc(pick("配额申请说明…", "配額申請說明…", "Quota request reason…", "申請理由…", "Kota talep nedeni…"))}" value="${esc(st.quotaReason || "")}" />
          <button type="button" data-ra-quota-send class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("申请配额", "申請配額", "Request Quota", "クォータ申請", "Kota İste"))}</button>
        </div>
        ${st.quotaResult ? `<div class="mgy-v240-mono" style="color:var(--mgy-green-text);">${esc((st.quotaResult.bugId ? ("#" + st.quotaResult.bugId + " · ") : "") + (st.quotaResult.bugUrl || st.quotaResult.normalizedTarget || "OK"))}</div>` : ""}
      </div>
    `;
  }

  function bindV240RemoteAgentsEvents(bodyEl, modal) {
    const st = cockpitState.remoteAgents;
    bodyEl.querySelectorAll("[data-ra-invite-act]").forEach((b) => {
      b.addEventListener("click", async () => {
        const act = b.getAttribute("data-ra-invite-act");
        const aid = b.getAttribute("data-ra-id");
        if (!aid || !act) return;
        const ok = await postV240RemoteAgentAction(
          { action: "manage_membership", agentId: aid, membershipAction: act },
          "inv:" + aid,
          act === "ACCEPT" ? (IS_EN ? "Invitation accepted" : "已接受邀请") : (IS_EN ? "Invitation declined" : "已拒绝邀请")
        );
        if (ok) loadV240RemoteAgents();
      });
    });
    bodyEl.querySelectorAll("[data-ra-pick-agent]").forEach((b) => {
      b.addEventListener("click", () => {
        const aid = b.getAttribute("data-ra-pick-agent") || "";
        st.presenceAgentId = aid;
        st.cancelAgentId = aid;
        st.quotaAgentId = aid;
        renderCockpitBody(modal, { resetScroll: false });
      });
    });
    const bindInput = (sel, prop) => {
      const el = bodyEl.querySelector(sel);
      if (el) el.addEventListener("input", () => { st[prop] = el.value; });
    };
    bindInput("[data-ra-pres-agent]", "presenceAgentId");
    bindInput("[data-ra-pres-session]", "presenceSessionId");
    bindInput("[data-ra-cancel-agent]", "cancelAgentId");
    bindInput("[data-ra-cancel-session]", "cancelSessionId");
    bindInput("[data-ra-cancel-msg]", "cancelMessageId");
    bindInput("[data-ra-avatar-prompt]", "avatarPrompt");
    bindInput("[data-ra-avatar-color]", "avatarColor");
    bindInput("[data-ra-quota-agent]", "quotaAgentId");
    bindInput("[data-ra-quota-reason]", "quotaReason");

    const presGet = bodyEl.querySelector("[data-ra-pres-get]");
    if (presGet) {
      presGet.addEventListener("click", async () => {
        if (!st.presenceAgentId || !st.presenceSessionId) return;
        st.busyKey = "pres_get";
        renderCockpitBody(modal, { resetScroll: false });
        try {
          const qs = new URLSearchParams({ action: "presence", agentId: st.presenceAgentId, sessionId: st.presenceSessionId });
          const res = await fetch("/gateway/remote-agents?" + qs.toString(), { credentials: "same-origin" });
          const data = await res.json().catch(() => ({}));
          if (!res.ok || data.ok === false) throw new Error((data && data.error) || "查询失败");
          st.presenceData = data.presence || {};
        } catch (e) {
          st.error = String((e && e.message) || e);
        } finally {
          st.busyKey = "";
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    }
    const presReport = bodyEl.querySelector("[data-ra-pres-report]");
    if (presReport) {
      presReport.addEventListener("click", async () => {
        if (!st.presenceAgentId || !st.presenceSessionId) return;
        const data = await postV240RemoteAgentAction(
          { action: "report_presence", agentId: st.presenceAgentId, sessionId: st.presenceSessionId, tabId: "desktop-web", state: "ACTIVE" },
          "pres_report",
          IS_EN ? "Presence reported" : "已上报在线状态"
        );
        if (data && data.presence) {
          st.presenceData = data.presence;
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    }
    const cancelSend = bodyEl.querySelector("[data-ra-cancel-send]");
    if (cancelSend) {
      cancelSend.addEventListener("click", async () => {
        const aid = st.cancelAgentId || st.presenceAgentId;
        const sid = st.cancelSessionId || st.presenceSessionId;
        if (!aid || !sid || !st.cancelMessageId) return;
        await postV240RemoteAgentAction(
          { action: "cancel_message", agentId: aid, sessionId: sid, messageId: st.cancelMessageId },
          "cancel_msg",
          IS_EN ? "Message cancelled" : "已取消消息"
        );
      });
    }
    const avGen = bodyEl.querySelector("[data-ra-avatar-gen]");
    if (avGen) {
      avGen.addEventListener("click", async () => {
        if (!st.avatarPrompt.trim()) return;
        const data = await postV240RemoteAgentAction(
          { action: "generate_avatars", prompt: st.avatarPrompt.trim(), color: st.avatarColor.trim() },
          "avatars",
          IS_EN ? "Avatars generated" : "头像已生成"
        );
        if (data && Array.isArray(data.icons)) {
          st.avatarIcons = data.icons;
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    }
    const qSend = bodyEl.querySelector("[data-ra-quota-send]");
    if (qSend) {
      qSend.addEventListener("click", async () => {
        const aid = st.quotaAgentId || st.presenceAgentId;
        if (!aid) return;
        const data = await postV240RemoteAgentAction(
          { action: "request_quota", agentId: aid, reason: st.quotaReason.trim() },
          "quota",
          IS_EN ? "Quota requested" : "已提交配额申请"
        );
        if (data) {
          st.quotaResult = data;
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    }
  }

  function renderV240RemotePluginsTabHtml(pick) {
    const st = cockpitState.remotePlugins;
    if (st.loading && !st.plugins.length) return renderLoadingSkeletonHtml("accounts");
    if (!st.supported) {
      return `<div class="mgy-sc-card"><div class="mgy-v240-empty">${esc(pick("当前 Antigravity 实例未启用 2.40 远程插件会话管理。", "目前 Antigravity 實例未啟用 2.40 遠端外掛會話管理。", "Remote plugin session management requires Antigravity 2.40.0+.", "リモートプラグインセッション管理には Antigravity 2.40.0+ が必要です。", "Uzak eklenti oturumu için Antigravity 2.40.0+ gerekir."))}</div></div>`;
    }
    return `
      ${st.error ? `<div class="mgy-sc-card mgy-sc-card-pad" style="border-color:var(--mgy-red);color:var(--mgy-red-text);font-size:var(--mgy-fs-xs);">${esc(st.error)}</div>` : ""}
      <div class="mgy-sc-card mgy-sc-card-pad">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
          <div style="display:flex;align-items:center;gap:8px;">
            <span style="font-weight:600;color:var(--mgy-ink);font-size:var(--mgy-fs-sm);">${esc(pick("远程插件会话状态", "遠端外掛會話狀態", "Remote Plugin Session", "リモートプラグインセッション", "Uzak Eklenti Oturumu"))}</span>
            <span class="mgy-v240-badge ${st.sessionValid ? "ok" : "warn"}">${esc(st.sessionValid ? pick("会话有效", "會話有效", "Valid", "有効", "Geçerli") : pick("未验证 / 已过期", "未驗證 / 已過期", "Needs Validation", "要再検証", "Doğrulama Gerekli"))}</span>
          </div>
          <div style="display:inline-flex;align-items:center;gap:8px;">
            <input type="text" data-rp-scope class="mgy-v240-input" style="width:160px;" placeholder="${esc(pick("userScope（可选）", "userScope（可選）", "userScope (optional)", "userScope (任意)", "userScope (isteğe bağlı)"))}" value="${esc(st.userScope || "")}" />
            <button type="button" data-rp-validate class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${ICONS.shield}<span>${esc(pick("验证会话", "驗證會話", "Validate", "セッション検証", "Doğrula"))}</span></button>
          </div>
        </div>
        ${st.sessionError ? `<div style="font-size:var(--mgy-fs-xs);color:var(--mgy-ink-3);">${esc(st.sessionError)}</div>` : ""}
      </div>

      <div class="mgy-sc-sec-title">${esc(pick("远程插件列表", "遠端外掛清單", "Remote Plugins", "リモートプラグイン一覧", "Uzak Eklentiler"))} (${st.plugins.length})</div>
      <div class="mgy-sc-card">
        ${st.plugins.length ? st.plugins.map((pl) => {
          const pid = pl.pluginId || pl.id || pl.name || "";
          const backend = pl.backend || "";
          const account = pl.account || "";
          const tokInfo = st.tokenCheckMap[pid];
          return `
            <div class="mgy-v240-row">
              <div style="min-width:0;display:flex;flex-direction:column;gap:3px;">
                <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                  <span style="font-weight:600;color:var(--mgy-ink);font-size:var(--mgy-fs-sm);">${esc(pl.displayName || pl.name || pid)}</span>
                  ${pl.isDefault ? `<span class="mgy-v240-badge accent micro">${esc(pick("默认", "預設", "Default", "既定", "Varsayılan"))}</span>` : ""}
                  ${tokInfo ? `<span class="mgy-v240-badge micro ${tokInfo.hasToken ? "ok" : "warn"}">${esc(tokInfo.hasToken ? ((tokInfo.tokenType || "Token") + " · " + pick("凭据正常", "憑據正常", "Healthy", "正常", "Sağlıklı")) : pick("无凭据", "無憑據", "No Token", "未取得", "Token Yok"))}</span>` : ""}
                </div>
                <span class="mgy-v240-mono">${esc([pid, backend, account].filter(Boolean).join(" · "))}</span>
              </div>
              <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;">
                <button type="button" data-rp-default="${esc(pid)}" data-rp-backend="${esc(backend)}" data-rp-account="${esc(account)}" class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("设为默认", "設為預設", "Set Default", "既定にする", "Varsayılan Yap"))}</button>
                <button type="button" data-rp-token="${esc(pid)}" data-rp-account="${esc(account)}" class="mgy-sc-btn sm" ${st.busyKey ? "disabled" : ""}>${esc(pick("检测凭据", "檢測憑據", "Check Token", "トークン確認", "Token Kontrol"))}</button>
              </div>
            </div>
          `;
        }).join("") : `<div class="mgy-v240-empty">${esc(pick("暂未发现远程插件，已配置时将自动显示在此处。", "暫未發現遠端外掛，已配置時將自動顯示在此處。", "No remote plugins discovered for this instance.", "リモートプラグインは見つかりませんでした。", "Uzak eklenti bulunamadı."))}</div>`}
      </div>
    `;
  }

  function bindV240RemotePluginsEvents(bodyEl, modal) {
    const st = cockpitState.remotePlugins;
    const scopeEl = bodyEl.querySelector("[data-rp-scope]");
    if (scopeEl) scopeEl.addEventListener("input", () => { st.userScope = scopeEl.value; });
    const valBtn = bodyEl.querySelector("[data-rp-validate]");
    if (valBtn) {
      valBtn.addEventListener("click", async () => {
        const data = await postV240RemotePluginAction(
          { action: "validate_session", userScope: st.userScope.trim() },
          "validate",
          IS_EN ? "Session checked" : "会话校验完成"
        );
        if (data) {
          st.sessionValid = !!data.sessionValid;
          st.sessionError = String(data.message || "");
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    }
    bodyEl.querySelectorAll("[data-rp-default]").forEach((b) => {
      b.addEventListener("click", async () => {
        const pid = b.getAttribute("data-rp-default");
        const backend = b.getAttribute("data-rp-backend") || "";
        const account = b.getAttribute("data-rp-account") || "";
        if (!pid) return;
        const ok = await postV240RemotePluginAction(
          { action: "set_default", pluginId: pid, backend: backend, account: account },
          "def:" + pid,
          IS_EN ? "Default plugin updated" : "已更新默认远程插件"
        );
        if (ok) loadV240RemotePlugins();
      });
    });
    bodyEl.querySelectorAll("[data-rp-token]").forEach((b) => {
      b.addEventListener("click", async () => {
        const pid = b.getAttribute("data-rp-token");
        const account = b.getAttribute("data-rp-account") || "";
        if (!pid) return;
        const data = await postV240RemotePluginAction(
          { action: "access_token", pluginId: pid, account: account, userScope: st.userScope.trim(), forceRefresh: false },
          "tok:" + pid,
          IS_EN ? "Token health checked" : "凭据状态已校验"
        );
        if (data) {
          st.tokenCheckMap[pid] = { hasToken: !!data.hasToken, tokenType: data.tokenType || "", expiry: data.expiry || "" };
          renderCockpitBody(modal, { resetScroll: false });
        }
      });
    });
  }

  function resolveDesktopBookEquiv(th) {
    const s = th && th.summary;
    if (!s) return "";
    const tok = Number(s.last_7d_tokens || s.total_tokens || 0);
    if (tok < 50000) return "";
    const books = [
      { tok: 1200000, zh: "《三体》全三册", zht: "《三體》全三冊", en: "The Three-Body Problem Trilogy", ja: "『三体』全三部作", tr: "Üç Cisim Problemi Üçlemesi" },
      { tok: 1500000, zh: "《哈利·波特》全套", zht: "《哈利·波特》全套", en: "Complete Harry Potter Series", ja: "『ハリー・ポッター』全巻", tr: "Harry Potter Serisi" },
      { tok: 750000, zh: "《红楼梦》", zht: "《紅樓夢》", en: "Dream of the Red Chamber", ja: "『紅楼夢』", tr: "Kızıl Köşkün Rüyası" },
      { tok: 580000, zh: "《魔戒》三部曲", zht: "《魔戒》三部曲", en: "The Lord of the Rings", ja: "『指輪物語』三部作", tr: "Yüzüklerin Efendisi Üçlemesi" },
      { tok: 180000, zh: "《沙丘》", zht: "《沙丘》", en: "Dune", ja: "『デューン』", tr: "Dune" }
    ];
    const picked = books.find((b) => tok >= b.tok * 0.4) || books[books.length - 1];
    const count = (tok / picked.tok).toFixed(1);
    const is7d = Number(s.last_7d_tokens || 0) >= 50000;
    if (IS_EN) return `${is7d ? "Last 7d" : "Total"} usage ≈ ${count}× ${picked.en}`;
    if (IS_TR) return `${is7d ? "Son 7 gün" : "Toplam"} kullanım ≈ ${count}× ${picked.tr}`;
    if (IS_JA) return `${is7d ? "直近7日" : "累計"}の使用量は ${picked.ja} 約 ${count} 冊分に相当`;
    if (IS_ZH_HANT) return `${is7d ? "近 7 日" : "累計"}用量約相當於 ${count} 部${picked.zht}`;
    return `${is7d ? "近 7 日" : "累计"}用量约相当于 ${count} 部${picked.zh}`;
  }

  function getOtherAccountsCount() {
    const q = cockpitState.quotas;
    if (!q || q.cockpit_installed === false || !Array.isArray(q.accounts)) return 0;
    const curId = q.current_account && q.current_account.id;
    const curEmail = q.current_account && q.current_account.email;
    return q.accounts.filter((a) => a && !a.is_current && a.id !== curId && (!curEmail || a.email !== curEmail)).length;
  }

  async function loadAutoSwitchConfig() {
    try {
      const res = await fetch("/api/v1/cockpit/auto-switch", { credentials: "same-origin" });
      if (res.ok) {
        cockpitState.autoSwitch = await res.json();
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  function formatAutoSwitchState(st) {
    const stateMap = {
      disabled: IS_EN ? "Off" : (IS_TR ? "Kapalı" : (IS_JA ? "オフ" : (IS_ZH_HANT ? "已關閉" : "已关闭"))),
      watching: IS_EN ? "Watching" : (IS_TR ? "İzleniyor" : (IS_JA ? "監視中" : (IS_ZH_HANT ? "監控中" : "监控中"))),
      pending_debounce: IS_EN ? "Confirming..." : (IS_TR ? "Onaylanıyor..." : (IS_JA ? "確認中..." : (IS_ZH_HANT ? "等待確認中" : "等待确认中"))),
      waiting_idle: IS_EN ? "Waiting Idle" : (IS_TR ? "Boşta Bekleniyor" : (IS_JA ? "完了待ち" : (IS_ZH_HANT ? "等待空閒" : "等待空闲"))),
      cooldown: IS_EN ? "Cooldown" : (IS_TR ? "Bekleme Süresi" : (IS_JA ? "クールダウン" : (IS_ZH_HANT ? "冷卻中" : "冷却中"))),
      no_candidates: IS_EN ? "No Backups" : (IS_TR ? "Yedek Yok" : (IS_JA ? "候補なし" : (IS_ZH_HANT ? "無可用備號" : "无可用备号"))),
      switched: IS_EN ? "Switched" : (IS_TR ? "Değiştirildi" : (IS_JA ? "切替済み" : (IS_ZH_HANT ? "已切換" : "已切换"))),
      error: IS_EN ? "Error" : (IS_TR ? "Hata" : (IS_JA ? "エラー" : (IS_ZH_HANT ? "異常" : "异常")))
    };
    return stateMap[st] || st || "";
  }

  async function saveAutoSwitchPatch(patch) {
    const prev = cockpitState.autoSwitch ? JSON.parse(JSON.stringify(cockpitState.autoSwitch)) : null;
    if (cockpitState.autoSwitch && cockpitState.autoSwitch.config) {
      Object.assign(cockpitState.autoSwitch.config, patch);
    }
    cockpitState.savingAutoSwitch = true;
    try {
      const res = await fetch("/api/v1/cockpit/auto-switch", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      cockpitState.autoSwitch = await res.json();
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "accounts") {
        const badge = modal.querySelector("[data-as-status-badge]");
        const cfg = cockpitState.autoSwitch && cockpitState.autoSwitch.config;
        const st = cockpitState.autoSwitch && cockpitState.autoSwitch.status;
        if (badge && cfg) {
          badge.textContent = formatAutoSwitchState(st && st.state);
          badge.style.color = cfg.enabled ? "var(--mgy-green-text)" : "var(--mgy-ink-3)";
        }
      }
      flashCockpitSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
    } catch (_) {
      if (prev) cockpitState.autoSwitch = prev;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      flashCockpitSyncPill(IS_EN ? "Sync failed" : IS_TR ? "Eşitleme başarısız" : IS_JA ? "同期失敗" : IS_ZH_HANT ? "同步失敗" : "同步失败", true);
    } finally {
      cockpitState.savingAutoSwitch = false;
    }
  }

  function renderAutoSwitchCardHtml(otherAccountCount) {
    const as = cockpitState.autoSwitch;
    if (!as || !as.config || as.cockpit_installed === false) return "";
    if (cockpitState.quotas && cockpitState.quotas.cockpit_installed === false) return "";
    if (!otherAccountCount || otherAccountCount <= 0) return "";
    const cfg = as.config;
    const st = as.status || {};
    const secTitle = IS_EN ? "Automation" : (IS_TR ? "Otomasyon" : (IS_JA ? "自動化" : (IS_ZH_HANT ? "自動化規則" : "自动化规则")));
    const title = IS_EN ? "Threshold Auto-Switch" : (IS_TR ? "Eşik Otomatik Değiştirme" : (IS_JA ? "しきい値自動アカウント切替" : (IS_ZH_HANT ? "低額度自動切號" : "低额度自动切号")));
    const sub = IS_EN ? "Automatically switch to a backup account when remaining quota drops below threshold." : (IS_TR ? "Kalan kota eşiğin altına düştüğünde otomatik olarak yedek hesaba geçer." : (IS_JA ? "残枠がしきい値を下回ると自動で予備アカウントへ切り替えます。" : (IS_ZH_HANT ? "當目前帳號剩餘額度低於閾值時，自動切換至備用帳號。" : "当当前账号剩余额度低于阈值时，自动切换至备用账号。")));
    const lblBucket = IS_EN ? "Watch Pool" : (IS_TR ? "İzlenen Havuz" : (IS_JA ? "監視対象プール" : (IS_ZH_HANT ? "監控額度池" : "监控额度池")));
    const lblThresh = IS_EN ? "Switch Below" : (IS_TR ? "Eşik Altı" : (IS_JA ? "切替しきい値" : (IS_ZH_HANT ? "觸發閾值" : "触发阈值")));
    const lblIdle = IS_EN ? "Wait until active tasks finish" : (IS_TR ? "Etkin görevlerin bitmesini bekle" : (IS_JA ? "実行中タスク完了後に切替" : (IS_ZH_HANT ? "等待進行中任務完成再切換" : "等待进行中任务完成后切换")));
    const stText = formatAutoSwitchState(st.state);
    const depStyle = cfg.enabled ? "" : "opacity:0.46;pointer-events:none;";
    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">
              <span style="font-weight:600;">${esc(title)}</span>
              ${stText ? `<span data-as-status-badge style="padding:2px 8px;border-radius:var(--agy-radius-field, 18px);font-size:var(--mgy-fs-xs);font-weight:600;background:var(--mgy-surface-hover);color:${cfg.enabled ? "var(--mgy-green-text)" : "var(--mgy-ink-3)"};">${esc(stText)}</span>` : ""}
            </div>
            <div class="mgy-sc-row-desc">${esc(sub)}</div>
          </div>
          <button type="button" role="switch" aria-checked="${cfg.enabled ? "true" : "false"}" class="mgy-switch" data-as-enabled="1"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div data-as-dep="1" style="display:grid;grid-template-columns:1fr 1fr;gap:8px;padding:8px;border-bottom:1px solid var(--border, var(--mgy-line));${depStyle}">
          <label style="display:flex;flex-direction:column;gap:8px;font-size:var(--mgy-fs-sm);color:var(--mgy-ink-2);">
            <span>${esc(lblBucket)}</span>
            <select data-as-bucket="1" class="mgy-sc-select">
              <option value="gemini_5h" ${cfg.target_bucket === "gemini_5h" ? "selected" : ""}>Gemini · 5h</option>
              <option value="gemini_weekly" ${cfg.target_bucket === "gemini_weekly" ? "selected" : ""}>Gemini · Weekly</option>
              <option value="claude_5h" ${cfg.target_bucket === "claude_5h" ? "selected" : ""}>Claude · 5h</option>
              <option value="claude_weekly" ${cfg.target_bucket === "claude_weekly" ? "selected" : ""}>Claude · Weekly</option>
            </select>
          </label>
          <label style="display:flex;flex-direction:column;gap:8px;font-size:var(--mgy-fs-sm);color:var(--mgy-ink-2);">
            <span>${esc(lblThresh)}</span>
            <select data-as-thresh="1" class="mgy-sc-select">
              ${[5, 10, 15, 20, 25, 30].map((v) => `<option value="${v}" ${Math.round(Number(cfg.threshold_percent || 10)) === v ? "selected" : ""}>≤ ${v}%</option>`).join("")}
            </select>
          </label>
        </div>
        <div class="mgy-sc-row" data-as-dep="1" style="${depStyle}">
          <div class="mgy-sc-row-main"><div class="mgy-sc-row-title">${esc(lblIdle)}</div></div>
          <button type="button" role="switch" aria-checked="${cfg.wait_until_idle !== false ? "true" : "false"}" class="mgy-switch" data-as-idle="1"><span class="mgy-switch-thumb"></span></button>
        </div>
      </div>
    `;
  }

  window.__mgyOpenCockpitModal = openCockpitModal;
  window.__mgyOpenSettingsCenter = openCockpitModal;
  window.__mgyCloseUnifiedSettings = closeCockpitModal;
  window.__mgyOpenNotifSettings = () => openCockpitModal({ topTab: "gateway", subTab: "system" });

  async function loadCockpitQuotas(manual) {
    if (cockpitState.loadingQuotas) return;
    cockpitState.loadingQuotas = true;
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "accounts" && !cockpitState.quotas) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const url = manual ? "/api/v1/cockpit/refresh?mode=manual" : "/api/v1/cockpit/quotas";
      const res = await fetch(url, {
        method: manual ? "POST" : "GET",
        credentials: "same-origin"
      });
      if (res.ok) {
        cockpitState.quotas = await res.json();
      }
      if (manual && window.__mgyRefreshSidebarQuota) {
        window.__mgyRefreshSidebarQuota();
      }
    } catch (_) {
    } finally {
      cockpitState.loadingQuotas = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function loadTokenHistory(force) {
    if (cockpitState.loadingTokens) return;
    cockpitState.loadingTokens = true;
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "tokens" && !cockpitState.tokenHistory) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const res = await fetch("/api/v1/cockpit/tokens/history" + (force ? "?force=true" : ""), {
        credentials: "same-origin"
      });
      if (res.ok) {
        cockpitState.tokenHistory = await res.json();
      }
    } catch (_) {
    } finally {
      cockpitState.loadingTokens = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "tokens") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  function renderAccountBucketRow(label, bk, showTokCol = true) {
    if (!bk || typeof bk.remaining_percent !== "number") return "";
    const pct = Math.max(0, Math.min(100, Math.round(bk.remaining_percent)));
    const col = pct <= 15 ? "var(--mgy-red-text)" : (pct < 40 ? "var(--mgy-orange-text)" : "var(--primary, var(--mgy-accent))");
    const hasValidResetTs = !!(bk.reset_time && Number.isFinite(Date.parse(bk.reset_time)));
    const cd = hasValidResetTs ? fmtCountdown(bk.reset_time) : (bk.reset_friendly || "");
    const tokHint = bk.est_total_tokens > 0
      ? `${fmtTok(bk.est_remaining_tokens)} / ${fmtTok(bk.est_total_tokens)} tok`
      : "";
    return `
      <div class="mgy-acct-qrow${showTokCol ? "" : " no-tok"}">
        <span class="mgy-acct-qlbl">${esc(label)}</span>
        <div class="mgy-acct-qtrack">
          <div class="mgy-acct-qfill" style="width:${pct}%;background:${col};"></div>
        </div>
        <span class="mgy-acct-qpct" style="color:${pct <= 15 ? "var(--mgy-red)" : "var(--mgy-ink)"};">${pct}%</span>
        ${showTokCol ? `<span class="mgy-acct-qtok">${esc(tokHint)}</span>` : ""}
        <span class="mgy-acct-qcd">${esc(cd)}</span>
      </div>
    `;
  }

  function getCockpitNavMeta() {
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    const hasMulti = getOtherAccountsCount() > 0;
    return [
      {
        group: pick("额度与统计", "額度與統計", "Usage", "クォータ", "Kullanım"),
        items: [
          {
            id: "accounts",
            label: hasMulti
              ? pick("账号额度与切号", "帳號額度與切號", "Accounts & Quotas", "アカウントと残量", "Hesaplar ve Kotalar")
              : pick("账号额度", "帳號額度", "Account Quotas", "アカウント残量", "Hesap Kotaları"),
            sub: hasMulti
              ? pick("实时额度池、待领取重置卡与低额度自动切号", "即時額度池、待領取重置卡與低額度自動切號", "Live quota pools, banked resets & threshold auto-switch", "クォータ残量と自動アカウント切替", "Canlı kota havuzları ve otomatik hesap değiştirme")
              : pick("实时额度池与待领取重置卡", "即時額度池與待領取重置卡", "Live quota pools & banked resets", "リアルタイム残量とリセットカード", "Canlı kota havuzları ve sıfırlama hakları"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z"/></svg>`
          },
          {
            id: "tokens",
            label: pick("Token 历史与价值", "Token 歷史與價值", "Token History", "トークン履歴", "Token Geçmişi"),
            sub: pick("近 14 日趋势、经典名著体量换算与模型速率", "近 14 日趨勢、名著體量換算與模型速率", "14-day trend, book equivalents & model throughput", "14日トレンド・名著換算・モデル速度", "14 günlük eğilim, kitap eşdeğeri ve model hızı"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>`
          }
        ]
      },
      {
        group: pick("智能辅助", "智慧輔助", "Intelligence", "AI アシスト", "AI Yardım"),
        items: [
          {
            id: "ai",
            label: pick("智能辅助与翻译", "智慧輔助與翻譯", "AI Assist & Translate", "AI 補助と翻訳", "AI Yardım ve Çeviri"),
            sub: pick("标题/步骤/大纲翻译、提示词建议、压缩补回记忆与推理通道", "標題/步驟/大綱翻譯、提示詞建議、壓縮補回記憶與推理通道", "Translation toggles, next-prompt, memory restore & custom engines", "翻訳・プロンプト提案・記憶補完・推論エンジン", "Çeviri anahtarları, öneri, bağlam geri yükleme ve özel motorlar"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>`
          },
          {
            id: "memories",
            label: pick("原生记忆与规则", "原生記憶與規則", "Memories & Rules", "ネイティブ記憶とルール", "Bellek ve Kurallar"),
            sub: pick("Antigravity 2.40 原生记忆工作台（ETag 并发校验）与本地规则", "Antigravity 2.40 原生記憶工作台（ETag 並發校驗）與本地規則", "Antigravity 2.40 native memories with ETag guard & local rules", "Antigravity 2.40 ネイティブ記憶（ETag 保護）とローカルルール", "ETag korumalı yerel bellekler ve kurallar"),
            icon: ICONS.memory
          },
          {
            id: "ai_logs",
            label: pick("翻译日志与诊断", "翻譯日誌與診斷", "Translation Logs", "翻訳ログと診断", "Çeviri Günlükleri"),
            sub: pick("按模块筛选近期翻译请求、缓存命中与耗时", "按模組篩選近期翻譯請求、快取命中與耗時", "Filter recent translation calls, cache hits & latency", "モジュール別の翻訳ログとキャッシュ状況", "Son çeviri çağrılarını, önbellek isabetini ve gecikmeyi filtrele"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>`
          }
        ]
      },
      {
        group: pick("协作与插件", "協作與外掛", "Collaboration", "コラボ・プラグイン", "İş Birliği"),
        items: [
          {
            id: "remote_agents",
            label: pick("远程智能体", "遠端智能體", "Remote Agents", "リモートエージェント", "Uzak Ajanlar"),
            sub: pick("待处理邀请、未读提醒、实时在线状态、头像生成与配额申请", "待處理邀請、未讀提醒、即時在線狀態、頭像生成與配額申請", "Invitations, unread counters, live presence, avatars & quota", "招待・未読・プレゼンス・アバター生成・クォータ申請", "Davetler, okunmamışlar, çevrimiçi durum, avatar ve kota"),
            icon: ICONS.bot
          },
          {
            id: "remote_plugins",
            label: pick("远程插件会话", "遠端外掛會話", "Remote Plugins", "リモートプラグイン", "Uzak Eklentiler"),
            sub: pick("远程插件列表、默认插件绑定、会话验证与脱敏凭据巡检", "遠端外掛清單、預設外掛綁定、會話驗證與脫敏憑據巡檢", "Remote plugins, default binding, session checks & token health", "リモートプラグイン一覧・デフォルト設定・セッション検証", "Uzak eklentiler, varsayılan bağlama ve oturum doğrulama"),
            icon: ICONS.plug
          }
        ]
      },
      {
        group: pick("工作区", "工作區", "Workspace", "ワークスペース", "Çalışma Alanı"),
        items: [
          {
            id: "projects_archive",
            label: pick("项目归档", "專案歸檔", "Archived Projects", "プロジェクトアーカイブ", "Arşivlenen Projeler"),
            sub: pick("一键归档低频工作区或从已归档列表中快速恢复项目", "一鍵歸檔低頻工作區或從已歸檔清單中快速恢復專案", "Archive inactive workspaces or restore archived projects", "非アクティブなプロジェクトのアーカイブ・復元", "Pasif çalışma alanlarını arşivleyin veya geri yükleyin"),
            icon: ICONS.archive
          }
        ]
      }
    ];
  }

  function ensureCockpitShell(modal) {
    if (!modal || modal.dataset.shellBuilt === "1") return;
    modal.dataset.shellBuilt = "1";
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    const navMeta = getCockpitNavMeta();
    const sidebarHtml = navMeta.map((grp) => `
      <div class="mgy-sc-nav-group-lbl">${esc(grp.group)}</div>
      ${grp.items.map((it) => `
        <button data-ck-tab="${esc(it.id)}" type="button" class="mgy-sc-nav-btn">
          ${it.icon}
          <span>${esc(it.label)}</span>
        </button>
      `).join("")}
    `).join("");

    modal.innerHTML = `
      <div class="mgy-sc-sheet-grip" data-ck-sheet-grip aria-hidden="true">
        <span class="mgy-sc-sheet-grip-bar" data-testid="bottom-sheet-grabber"></span>
      </div>
      <header class="mgy-sc-topbar">
        <div class="mgy-sc-topbar-left">
          <span class="mgy-sc-brand-badge"><img class="mgy-sc-brand-logo" src="/icons/icon.svg?v=6" alt="AnGe-Gravity" /></span>
          <span class="mgy-sc-brand-title">${esc(pick("设置", "設定", "Settings", "設定", "Ayarlar"))}</span>
          <span class="mgy-sc-status-pill" data-sc-port-pill>
            <span class="mgy-sc-status-dot" aria-hidden="true"></span>
            <span data-sc-port-text>${esc(pick("在线", "在線", "Online", "オンライン", "Çevrimiçi"))} · ${esc(cockpitState.gatewayPort || "58900")}</span>
          </span>
        </div>
        <div class="mgy-sc-topbar-center">
          <div class="mgy-sc-seg" role="tablist" aria-label="${esc(pick("设置分类", "設定分類", "Settings Scope", "設定カテゴリ", "Ayar Kapsamı"))}">
            <button type="button" class="mgy-sc-seg-btn" data-sc-top-tab="gateway" role="tab" aria-selected="false">${esc(pick("网关设置", "網關設定", "Gateway", "ゲートウェイ", "Ağ Geçidi"))}</button>
            <button type="button" class="mgy-sc-seg-btn active" data-sc-top-tab="antigravity" role="tab" aria-selected="true">AntiGravity</button>
            <button type="button" class="mgy-sc-seg-btn" data-sc-top-tab="chatgpt" role="tab" aria-selected="false">ChatGPT</button>
          </div>
        </div>
        <div class="mgy-sc-topbar-right">
          ${window.__AGY_NATIVE_APP__ ? `<button data-ck-native-hosts type="button" class="mgy-sc-btn sm">${esc(pick("切换主机", "切換主機", "Hosts", "ホスト切替", "Sunucular"))}</button>` : ""}
          <button data-ck-close type="button" class="mgy-sc-close-btn" aria-label="Close">${ICONS.close}</button>
        </div>
      </header>
      <div class="mgy-sc-stage" data-sc-stage>
        <div class="mgy-sc-pane mgy-sc-pane--embed" data-sc-pane="gateway"></div>
        <div class="mgy-sc-pane mgy-sc-pane--ag is-active" data-sc-pane="antigravity">
          <aside class="mgy-sc-sidebar">
            <div class="mgy-sc-subseg-bar">
              <div class="mgy-sc-seg mgy-sc-subseg" role="tablist" aria-label="${esc(pick("AntiGravity 设置模式", "AntiGravity 設定模式", "AntiGravity Mode", "AntiGravity モード", "AntiGravity Modu"))}">
                <button type="button" class="mgy-sc-seg-btn" data-ag-sub-mode="native" role="tab" aria-selected="false">${esc(pick("原生", "原生", "Native", "ネイティブ", "Yerel"))}</button>
                <button type="button" class="mgy-sc-seg-btn" data-ag-sub-mode="projects" role="tab" aria-selected="false">${esc(pick("项目", "專案", "Projects", "プロジェクト", "Projeler"))}</button>
                <button type="button" class="mgy-sc-seg-btn active" data-ag-sub-mode="enhanced" role="tab" aria-selected="true">${esc(pick("增强", "增強", "Enhanced", "拡張", "Gelişmiş"))}</button>
              </div>
            </div>
            <div class="mgy-sc-nav-wrap">
              <span class="mgy-sc-nav-indicator" aria-hidden="true"></span>
              ${sidebarHtml}
            </div>
            <button type="button" class="mgy-sc-acct-footer" data-ag-acct-footer>
              <span class="mgy-sc-acct-avatar" data-ag-acct-avatar>AG</span>
              <span class="mgy-sc-acct-info">
                <span class="mgy-sc-acct-name" data-ag-acct-name>Antigravity</span>
                <span class="mgy-sc-acct-email" data-ag-acct-email>${esc(pick("账号与额度", "帳號與額度", "Account & Quotas", "アカウントと残量", "Hesap ve Kota"))}</span>
              </span>
            </button>
          </aside>
          <section class="mgy-sc-main" data-ag-enhanced-main>
            <header class="mgy-sc-header">
              <div style="min-width:0;">
                <div data-ck-title class="mgy-sc-header-title"></div>
                <div data-ck-sub class="mgy-sc-header-sub"></div>
              </div>
              <div style="display:inline-flex;align-items:center;gap:8px;flex-shrink:0;">
                <span data-ck-sync-pill class="mgy-sc-sync-pill" role="status" aria-live="polite"></span>
                <button data-ck-mask-btn type="button" class="mgy-sc-btn sm" style="display:none;"><span>${esc(T.maskEmail)}</span></button>
                <button data-ck-refresh type="button" class="mgy-sc-btn sm" style="display:none;">${ICONS.refresh}<span data-ck-refresh-lbl>${esc(T.refresh)}</span></button>
              </div>
            </header>
            <div data-ck-body class="mgy-sc-body"></div>
          </section>
          <div class="mgy-sc-empty-pane" data-ag-native-placeholder style="display:none;">
            <div class="mgy-sc-card mgy-sc-empty-card">
              <div class="mgy-sc-row-title">${esc(pick("原生设置面板加载中", "原生設定面板載入中", "Loading Native Settings", "ネイティブ設定を読み込み中", "Yerel Ayarlar Yükleniyor"))}</div>
              <div class="mgy-sc-row-desc">${esc(pick("若当前工作台尚未挂载 Antigravity 原生设置界面，可返回增强设置继续操作。", "若目前工作台尚未掛載 Antigravity 原生設定介面，可返回增強設定繼續操作。", "If the native Antigravity settings view is unavailable here, return to Enhanced Settings.", "ネイティブ設定が利用できない場合は、拡張設定へ戻ってください。", "Yerel ayarlar görünümü kullanılamıyorsa Gelişmiş Ayarlara dönebilirsiniz."))}</div>
              <div style="display:flex;gap:8px;margin-top:4px;">
                <button type="button" class="mgy-sc-btn primary" data-ag-back-enhanced="1">${esc(pick("返回增强设置", "返回增強設定", "Back to Enhanced", "拡張設定へ戻る", "Gelişmişe Dön"))}</button>
              </div>
            </div>
          </div>
        </div>
        <div class="mgy-sc-pane mgy-sc-pane--embed" data-sc-pane="chatgpt"></div>
      </div>
    `;

    modal.querySelector("[data-ck-close]").addEventListener("click", () => {
      closeCockpitModal();
    });
    const sheetGrip = modal.querySelector("[data-ck-sheet-grip]");
    if (sheetGrip) {
      let gripStartY = null;
      sheetGrip.addEventListener("pointerdown", (ev) => {
        gripStartY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
      });
      sheetGrip.addEventListener("pointerup", (ev) => {
        const endY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
        if (gripStartY !== null && endY !== null && endY - gripStartY >= 36) {
          closeCockpitModal();
        }
        gripStartY = null;
      });
      sheetGrip.addEventListener("click", () => {
        closeCockpitModal();
      });
    }
    const nativeHostsBtn = modal.querySelector("[data-ck-native-hosts]");
    if (nativeHostsBtn) {
      nativeHostsBtn.addEventListener("click", () => {
        closeCockpitModal();
        try {
          if (typeof window.__AGY_NATIVE_OPEN_HOSTS__ === "function") {
            window.__AGY_NATIVE_OPEN_HOSTS__();
          } else if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
            window.webkit.messageHandlers.agyNative.postMessage({ type: "openHosts" });
          } else if (window.AgyNative && typeof window.AgyNative.openHostManager === "function") {
            window.AgyNative.openHostManager();
          }
        } catch (_) {}
      });
    }
    modal.querySelectorAll("[data-sc-top-tab]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const next = btn.getAttribute("data-sc-top-tab") || "antigravity";
        if (next === cockpitState.topTab) return;
        switchUnifiedTopTab(modal, next);
      });
    });
    modal.querySelectorAll("[data-ag-sub-mode]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const mode = btn.getAttribute("data-ag-sub-mode") || "enhanced";
        if (mode === cockpitState.agSubMode) return;
        setAntigravitySubMode(modal, mode);
      });
    });
    const backEnhBtn = modal.querySelector("[data-ag-back-enhanced]");
    if (backEnhBtn) {
      backEnhBtn.addEventListener("click", () => setAntigravitySubMode(modal, "enhanced"));
    }
    const acctFooter = modal.querySelector("[data-ag-acct-footer]");
    if (acctFooter) {
      acctFooter.addEventListener("click", () => {
        if (cockpitState.agSubMode !== "enhanced") {
          setAntigravitySubMode(modal, "enhanced");
        }
        cockpitState.tab = "accounts";
        cockpitState.confirmSwitchId = "";
        updateCockpitChrome(modal);
        renderCockpitBody(modal, { resetScroll: true, animate: true });
        ensureTabDataLoaded("accounts");
      });
    }
    modal.querySelector("[data-ck-refresh]").addEventListener("click", () => {
      if (cockpitState.tab === "accounts") loadCockpitQuotas(true);
      else if (cockpitState.tab === "tokens") loadTokenHistory(true);
      else if (cockpitState.tab === "memories") loadV240Memories(true);
      else if (cockpitState.tab === "projects_archive") loadV240ProjectsArchive(true);
      else if (cockpitState.tab === "remote_agents") loadV240RemoteAgents(true);
      else if (cockpitState.tab === "remote_plugins") loadV240RemotePlugins(true);
    });
    modal.querySelector("[data-ck-mask-btn]").addEventListener("click", () => {
      patchUIPreferences({ cockpitEmailMasked: !cockpitState.maskEmail }, { silentRender: false });
    });
    modal.querySelectorAll("[data-ck-tab]").forEach((b) => {
      b.addEventListener("click", () => {
        const nextTab = b.getAttribute("data-ck-tab") || "accounts";
        if (cockpitState.agSubMode !== "enhanced") {
          cockpitState.tab = nextTab;
          setAntigravitySubMode(modal, "enhanced");
          return;
        }
        if (nextTab === cockpitState.tab) return;
        closeCustomSelectPopover();
        hideGlobalTooltip();
        cockpitState.tab = nextTab;
        cockpitState.confirmSwitchId = "";
        updateCockpitChrome(modal);
        renderCockpitBody(modal, { resetScroll: true, animate: true });
        ensureTabDataLoaded(nextTab);
      });
    });
  }

  function updateCockpitChrome(modal) {
    if (!modal || !modal.isConnected) return;
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
    const topTab = cockpitState.topTab || "antigravity";
    const isAdmin = isCurrentUserAdminDesktop();
    const me = window.__MGY_AUTH_ME__;
    const allowChatGPT = isAdmin && !(me && me.effective_platforms && me.effective_platforms.chatgpt === false);
    const titleBrandEl = modal.querySelector(".mgy-sc-brand-title");
    if (titleBrandEl) {
      titleBrandEl.textContent = isAdmin
        ? pick("设置", "設定", "Settings", "設定", "Ayarlar")
        : pick("个人设置", "個人設定", "Personal Settings", "個人設定", "Kişisel Ayarlar");
    }
    const portPill = modal.querySelector("[data-sc-port-pill]");
    if (portPill) {
      portPill.style.display = isAdmin ? "" : "none";
    }
    modal.classList.toggle("mgy-sc-non-admin", !isAdmin);
    const topCenter = modal.querySelector(".mgy-sc-topbar-center");
    if (topCenter) {
      topCenter.style.display = isAdmin ? "" : "none";
    }
    modal.querySelectorAll("[data-sc-top-tab]").forEach((b) => {
      const id = b.getAttribute("data-sc-top-tab");
      const active = id === topTab;
      b.classList.toggle("active", active);
      b.setAttribute("aria-selected", active ? "true" : "false");
      if (id === "chatgpt") {
        b.style.display = allowChatGPT ? "" : "none";
      } else if (id === "antigravity") {
        b.style.display = isAdmin ? "" : "none";
      } else if (id === "gateway") {
        b.textContent = isAdmin
          ? pick("网关设置", "網關設定", "Gateway", "ゲートウェイ", "Ağ Geçidi")
          : pick("个人设置", "個人設定", "Personal Settings", "個人設定", "Kişisel Ayarlar");
      }
    });
    modal.querySelectorAll("[data-sc-pane]").forEach((p) => {
      p.classList.toggle("is-active", p.getAttribute("data-sc-pane") === topTab);
    });
    const portText = modal.querySelector("[data-sc-port-text]");
    if (portText) {
      portText.textContent = `${pick("在线", "在線", "Online", "オンライン", "Çevrimiçi")} · ${cockpitState.gatewayPort || "58900"}`;
    }
    const agMode = normalizeAgSubMode(cockpitState.agSubMode);
    modal.querySelectorAll("[data-ag-sub-mode]").forEach((b) => {
      const active = b.getAttribute("data-ag-sub-mode") === agMode;
      b.classList.toggle("active", active);
      b.setAttribute("aria-selected", active ? "true" : "false");
    });
    syncNativeFloatTabState(agMode);
    const enhMain = modal.querySelector("[data-ag-enhanced-main]");
    const natPh = modal.querySelector("[data-ag-native-placeholder]");
    const isNativeHosted = isHostedNativeAgMode(agMode);
    if (enhMain) enhMain.style.display = isNativeHosted ? "none" : "flex";
    if (natPh && !isNativeHosted) natPh.style.display = "none";

    const navMeta = getCockpitNavMeta();
    const flatItems = navMeta.flatMap((g) => g.items);
    const tab = flatItems.some((it) => it.id === cockpitState.tab) ? cockpitState.tab : "accounts";
    cockpitState.tab = tab;
    const activeMeta = flatItems.find((it) => it.id === tab) || flatItems[0];
    const busy = tab === "accounts" ? cockpitState.loadingQuotas
      : (tab === "tokens" ? cockpitState.loadingTokens
      : (tab === "memories" ? cockpitState.memories.loading
      : (tab === "projects_archive" ? cockpitState.projectsArchive.loading
      : (tab === "remote_agents" ? cockpitState.remoteAgents.loading
      : (tab === "remote_plugins" ? cockpitState.remotePlugins.loading : false)))));

    modal.querySelectorAll("[data-ck-tab]").forEach((b) => {
      const id = b.getAttribute("data-ck-tab");
      b.classList.toggle("active", id === tab);
      const itemMeta = flatItems.find((it) => it.id === id);
      const lblSpan = b.querySelector("span");
      if (itemMeta && lblSpan && lblSpan.textContent !== itemMeta.label) {
        lblSpan.textContent = itemMeta.label;
      }
    });
    syncCockpitNavIndicator(modal);
    syncAntigravityAccountFooter(modal);
    const titleEl = modal.querySelector("[data-ck-title]");
    if (titleEl) titleEl.textContent = activeMeta.label;
    const subEl = modal.querySelector("[data-ck-sub]");
    if (subEl) subEl.textContent = activeMeta.sub;

    const maskBtn = modal.querySelector("[data-ck-mask-btn]");
    if (maskBtn) {
      maskBtn.style.display = tab === "accounts" ? "inline-flex" : "none";
      maskBtn.classList.toggle("active", !!cockpitState.maskEmail);
    }
    const refBtn = modal.querySelector("[data-ck-refresh]");
    if (refBtn) {
      const showRef = tab === "accounts" || tab === "tokens" || tab === "memories" || tab === "projects_archive" || tab === "remote_agents" || tab === "remote_plugins";
      refBtn.style.display = showRef ? "inline-flex" : "none";
      refBtn.disabled = !!busy;
      const lbl = refBtn.querySelector("[data-ck-refresh-lbl]");
      if (lbl) lbl.textContent = busy ? T.refreshing : T.refresh;
    }
  }

  function renderLoadingSkeletonHtml(kind) {
    if (kind === "tokens") {
      return `
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:8px;">
          ${[0, 1, 2, 3].map(() => `<div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;"><div class="mgy-sc-skel" style="height:11px;width:54%;"></div><div class="mgy-sc-skel" style="height:22px;width:72%;"></div></div>`).join("")}
        </div>
        <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
          <div class="mgy-sc-skel" style="height:12px;width:36%;"></div>
          <div class="mgy-sc-skel" style="height:108px;width:100%;"></div>
        </div>
      `;
    }
    return [0, 1].map(() => `
      <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;">
          <div class="mgy-sc-skel" style="height:16px;width:44%;"></div>
          <div class="mgy-sc-skel" style="height:26px;width:78px;"></div>
        </div>
        <div class="mgy-sc-skel" style="height:10px;width:100%;"></div>
        <div class="mgy-sc-skel" style="height:10px;width:86%;"></div>
      </div>
    `).join("");
  }

  function renderCockpitBody(modal, opts) {
    if (!modal || !modal.isConnected) return;
    ensureCockpitShell(modal);
    const bodyEl = modal.querySelector("[data-ck-body]");
    if (!bodyEl) return;

    const resetScroll = !!(opts && opts.resetScroll);
    const shouldAnimate = !!(opts && opts.animate);
    const prevScroll = resetScroll ? 0 : bodyEl.scrollTop;
    if (shouldAnimate) {
      bodyEl.classList.remove("is-entering");
      void bodyEl.offsetWidth;
      bodyEl.classList.add("is-entering");
    } else {
      bodyEl.classList.remove("is-entering");
    }
    const tab = (cockpitState.tab === "notif" || cockpitState.tab === "roaming") ? "system" : (cockpitState.tab || "accounts");
    const busy = tab === "accounts" ? cockpitState.loadingQuotas
      : (tab === "tokens" ? cockpitState.loadingTokens
      : (tab === "memories" ? cockpitState.memories.loading
      : (tab === "projects_archive" ? cockpitState.projectsArchive.loading
      : (tab === "remote_agents" ? cockpitState.remoteAgents.loading
      : (tab === "remote_plugins" ? cockpitState.remotePlugins.loading : false)))));
    const pick = (zh, zht, en, ja, tr) => IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));

    if (tab !== "appearance" && typeof window.__mgyUnmountAngeSettingsTab === "function") {
      try { window.__mgyUnmountAngeSettingsTab(); } catch (_) {}
    }

    let bodyHtml = "";
    if (tab === "appearance") {
      bodyHtml = `<div id="mgy-sc-ange-mount"></div>`;
    } else if (tab === "system") {
      bodyHtml = buildNotificationControlsHtml(true) + renderFileLimitsCardHtml();
    } else if (tab === "about") {
      bodyHtml = renderAboutTabHtml();
    } else if (tab === "ai" || tab === "ai_logs") {
      bodyHtml = `<div id="mgy-sc-ai-mount"></div>`;
    } else if (tab === "accounts") {
      const q = cockpitState.quotas;
      const allAccs = [];
      if (q && q.current_account) allAccs.push(q.current_account);
      if (q && Array.isArray(q.accounts)) {
        q.accounts.forEach((a) => {
          if (!allAccs.some((x) => x.id === a.id || (x.email && x.email === a.email))) {
            allAccs.push(a);
          }
        });
      }
      if (!allAccs.length) {
        bodyHtml = busy
          ? renderLoadingSkeletonHtml("accounts")
          : `<div style="padding:36px;text-align:center;color:var(--mgy-ink-3);">—</div>`;
      } else {
        const confirmLbl = pick("确认切号", "確認切號", "Confirm", "確定", "Onayla");
        const cancelLbl = pick("取消", "取消", "Cancel", "キャンセル", "İptal");
        const hasAnyTok = allAccs.some((a) =>
          [a.gemini_5h, a.gemini_weekly, a.claude_5h, a.claude_weekly].some((b) => b && b.est_total_tokens > 0)
        );
        bodyHtml = allAccs.map((acc) => {
          const isCur = !!acc.is_current;
          const pace = calcWeeklyPaceBadge(acc.gemini_weekly);
          const dispEmail = maskEmailAddr(acc.email || acc.name || acc.id, cockpitState.maskEmail);
          const isConfirming = !isCur && acc.id && cockpitState.confirmSwitchId === acc.id;
          return `
            <div class="mgy-sc-card mgy-sc-card-pad">
              <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
                <div style="display:flex;align-items:center;gap:8px;min-width:0;flex-wrap:wrap;">
                  <span style="font-size:var(--mgy-fs-base);font-weight:600;letter-spacing:-0.015em;color:var(--mgy-ink);">${esc(dispEmail)}</span>
                  ${acc.subscription_tier ? `<span style="padding:2px 8px;border-radius:var(--agy-radius-field, 18px);font-size:var(--mgy-fs-xs);font-weight:500;background:var(--secondary, var(--mgy-surface-hover));color:var(--secondary-foreground, var(--mgy-ink-2));">${esc(acc.subscription_tier)}</span>` : ""}
                  ${isCur ? `<span style="padding:2px 8px;border-radius:var(--agy-radius-field, 18px);font-size:var(--mgy-fs-xs);font-weight:500;background:var(--accent, var(--mgy-accent-soft));color:var(--primary, var(--mgy-accent));">${esc(T.currentBadge)}</span>` : ""}
                  ${pace ? `<span style="padding:2px 8px;border-radius:var(--agy-radius-field, 18px);font-size:var(--mgy-fs-xs);font-weight:500;background:var(--secondary, var(--mgy-surface-hover));color:${pace.healthy ? "var(--secondary-foreground, var(--mgy-ink-2))" : "var(--mgy-orange)"};">${esc(pace.label)}</span>` : ""}
                </div>
                ${!isCur && acc.id ? (isConfirming ? `
                  <div style="display:inline-flex;align-items:center;gap:8px;flex-shrink:0;">
                    <button data-acc-confirm="${esc(acc.id)}" type="button" class="mgy-sc-btn danger sm" ${cockpitState.switchingId ? "disabled" : ""}>
                      ${cockpitState.switchingId === acc.id ? esc(T.switching) : esc(confirmLbl)}
                    </button>
                    <button data-acc-cancel type="button" class="mgy-sc-btn sm" ${cockpitState.switchingId ? "disabled" : ""}>${esc(cancelLbl)}</button>
                  </div>
                ` : `
                  <button data-acc-switch="${esc(acc.id)}" type="button" class="mgy-sc-btn sm" ${cockpitState.switchingId ? "disabled" : ""}>
                    ${cockpitState.switchingId === acc.id ? esc(T.switching) : esc(T.switchBtn)}
                  </button>
                `) : ""}
              </div>
              <div style="display:flex;flex-direction:column;gap:8px;">
                <div style="font-size:var(--mgy-fs-xs);font-weight:600;color:var(--mgy-ink-2);">Gemini</div>
                ${renderAccountBucketRow(T.w5h, acc.gemini_5h, hasAnyTok)}
                ${renderAccountBucketRow(T.wWeek, acc.gemini_weekly, hasAnyTok)}
              </div>
              ${(acc.claude_5h || acc.claude_weekly) ? `
                <div style="display:flex;flex-direction:column;gap:8px;">
                  <div style="font-size:var(--mgy-fs-xs);font-weight:600;color:var(--mgy-ink-2);">Claude / GPT</div>
                  ${renderAccountBucketRow(T.w5h, acc.claude_5h, hasAnyTok)}
                  ${renderAccountBucketRow(T.wWeek, acc.claude_weekly, hasAnyTok)}
                </div>
              ` : ""}
              ${renderBankedResetsRow(acc)}
              ${renderModelAvailabilitiesRow(acc)}
            </div>
          `;
        }).join("") + renderAutoSwitchCardHtml(getOtherAccountsCount());
      }
    } else if (tab === "memories") {
      bodyHtml = renderV240MemoriesTabHtml(pick);
    } else if (tab === "projects_archive") {
      bodyHtml = renderV240ProjectsArchiveTabHtml(pick);
    } else if (tab === "remote_agents") {
      bodyHtml = renderV240RemoteAgentsTabHtml(pick);
    } else if (tab === "remote_plugins") {
      bodyHtml = renderV240RemotePluginsTabHtml(pick);
    } else {
      const th = cockpitState.tokenHistory;
      if (!th || !th.summary) {
        bodyHtml = busy
          ? renderLoadingSkeletonHtml("tokens")
          : `<div style="padding:36px;text-align:center;color:var(--mgy-ink-3);">—</div>`;
      } else {
        const s = th.summary;
        const days = Array.isArray(th.daily_matrix) ? th.daily_matrix.slice(-14) : [];
        const maxDay = Math.max(1, ...days.map((d) => Number(d.total || 0)));
        const modelsObj = th.model_summary || {};
        const modelRows = Array.isArray(modelsObj)
          ? modelsObj
          : Object.entries(modelsObj).map(([k, v]) => Object.assign({ model: k }, v));
        modelRows.sort((a, b) => Number(b.total || b.total_tokens || 0) - Number(a.total || a.total_tokens || 0));
        const maxMod = Math.max(1, ...modelRows.map((m) => Number(m.total || m.total_tokens || 0)));
        const bk = resolveDesktopBookEquiv(th);

        bodyHtml = `
          <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:8px;font-variant-numeric:tabular-nums;">
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
              <div style="font-size:var(--mgy-fs-xs);color:var(--mgy-ink-2);">${esc(T.kpiToday)}</div>
              <div style="font-size:var(--mgy-fs-xl);font-weight:700;color:var(--mgy-ink);">${fmtTok(s.today_tokens)}</div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
              <div style="font-size:var(--mgy-fs-xs);color:var(--mgy-ink-2);">${esc(T.kpi7d)}</div>
              <div style="font-size:var(--mgy-fs-xl);font-weight:700;color:var(--mgy-ink);">${fmtTok(s.last_7d_tokens)}</div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
              <div style="font-size:var(--mgy-fs-xs);color:var(--mgy-ink-2);">${esc(T.kpiMonth)}</div>
              <div style="font-size:var(--mgy-fs-xl);font-weight:700;color:var(--mgy-ink);">${fmtTok(s.this_month_tokens)} <span style="font-size:var(--mgy-fs-xs);font-weight:400;color:var(--mgy-ink-3);">(${fmtNum(s.total_steps)})</span></div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
              <div style="font-size:var(--mgy-fs-xs);color:var(--mgy-ink-2);">${esc(T.kpiValue)}</div>
              <div style="font-size:var(--mgy-fs-xl);font-weight:700;color:var(--mgy-green-text);">$${Number(s.estimated_cost_usd || 0).toFixed(2)} ${s.monthly_roi_multiple ? `<span style="font-size:var(--mgy-fs-xs);font-weight:500;">(${Number(s.monthly_roi_multiple).toFixed(1)}x)</span>` : ""}</div>
            </div>
          </div>
          ${bk ? `<div class="mgy-sc-card mgy-sc-card-accent" style="color:var(--mgy-ink);">${esc(bk)}</div>` : ""}
          ${days.length ? `
            <div class="mgy-sc-card mgy-sc-card-pad">
              <div style="font-weight:600;font-size:var(--mgy-fs-sm);color:var(--mgy-ink-2);">${esc(T.dailyChart)}</div>
              <div class="mgy-sc-chart-scroll" style="overflow-x:auto;padding-bottom:2px;">
                <div style="min-width:360px;height:118px;display:flex;align-items:flex-end;gap:8px;padding-top:8px;">
                  ${days.map((d, idx) => {
                    const hPct = Math.max(4, Math.round((Number(d.total || 0) / maxDay) * 100));
                    const shortDate = String(d.date || "").slice(5);
                    const tip = `${d.date}: ${fmtTok(d.total)} tok · $${Number(d.cost_usd || 0).toFixed(2)}`;
                    return `
                      <div data-mgy-tip="${esc(tip)}" style="flex:1 1 0;min-width:20px;height:100%;display:flex;flex-direction:column;justify-content:flex-end;align-items:center;gap:4px;">
                        <div style="width:100%;max-width:26px;height:${hPct}%;border-radius:var(--agy-radius-micro, 8px) var(--agy-radius-micro, 8px) 0 0;background:var(--mgy-accent);opacity:${idx === days.length - 1 ? "1" : "0.72"};"></div>
                        <span style="font-size:var(--mgy-fs-2xs);color:var(--mgy-ink-3);white-space:nowrap;">${esc(shortDate)}</span>
                      </div>
                    `;
                  }).join("")}
                </div>
              </div>
            </div>
          ` : ""}
          ${modelRows.length ? `
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;">
              <div style="font-weight:600;font-size:var(--mgy-fs-sm);color:var(--mgy-ink-2);">${esc(T.modelRank)}</div>
              ${modelRows.slice(0, 10).map((m) => {
                const tot = Number(m.total || m.total_tokens || 0);
                const wPct = Math.max(2, Math.round((tot / maxMod) * 100));
                const usd = m.cost_usd != null ? `$${Number(m.cost_usd).toFixed(2)}` : "";
                const speed = m.median_tps > 0.1 ? `${Math.round(m.median_tps)} t/s` : "";
                return `
                  <div style="display:flex;flex-direction:column;gap:4px;font-size:var(--mgy-fs-sm);">
                    <div style="display:flex;justify-content:space-between;gap:8px;">
                      <span style="font-weight:500;color:var(--mgy-ink);">${esc(m.model || m.name || "Model")}</span>
                      <span style="color:var(--mgy-ink-2);font-variant-numeric:tabular-nums;"><b style="color:var(--mgy-ink);">${fmtTok(tot)}</b>${usd ? ` · ${esc(usd)}` : ""}${speed ? ` · <span style="color:var(--mgy-green-text);font-weight:600;">${esc(speed)}</span>` : ""}</span>
                    </div>
                    <div style="height:5px;border-radius:999px;background:var(--mgy-surface-hover);overflow:hidden;">
                      <div style="height:100%;width:${wPct}%;background:var(--mgy-accent);border-radius:999px;"></div>
                    </div>
                  </div>
                `;
              }).join("")}
            </div>
          ` : ""}
        `;
      }
    }

    bodyEl.innerHTML = bodyHtml;
    bodyEl.scrollTop = prevScroll;

    if (tab === "appearance") {
      const mountEl = bodyEl.querySelector("#mgy-sc-ange-mount");
      if (mountEl && typeof window.__mgyMountAngeSettingsTab === "function") {
        window.__mgyMountAngeSettingsTab(mountEl);
      }
    } else if (tab === "ai" || tab === "ai_logs") {
      const mountEl = bodyEl.querySelector("#mgy-sc-ai-mount");
      if (mountEl && typeof window.__mgyMountAIAssistTab === "function") {
        window.__mgyMountAIAssistTab(mountEl, tab === "ai_logs" ? "logs" : "settings");
      }
    } else if (tab === "system") {
      bindNotificationControlEvents(bodyEl, () => renderCockpitBody(modal, { resetScroll: false }));
      bindFileLimitEvents(bodyEl);
    } else if (tab === "about") {
      bindAboutTabEvents(bodyEl, modal);
    } else if (tab === "memories") {
      bindV240MemoriesEvents(bodyEl, modal);
    } else if (tab === "projects_archive") {
      bindV240ProjectsArchiveEvents(bodyEl, modal);
    } else if (tab === "remote_agents") {
      bindV240RemoteAgentsEvents(bodyEl, modal);
    } else if (tab === "remote_plugins") {
      bindV240RemotePluginsEvents(bodyEl, modal);
    } else if (tab === "accounts") {
      bodyEl.querySelectorAll("[data-acc-switch]").forEach((b) => {
        b.addEventListener("click", () => {
          const id = b.getAttribute("data-acc-switch");
          if (!id) return;
          cockpitState.confirmSwitchId = id;
          renderCockpitBody(modal, { resetScroll: false });
        });
      });
      bodyEl.querySelectorAll("[data-acc-cancel]").forEach((b) => {
        b.addEventListener("click", () => {
          cockpitState.confirmSwitchId = "";
          renderCockpitBody(modal, { resetScroll: false });
        });
      });
      bodyEl.querySelectorAll("[data-acc-confirm]").forEach((b) => {
        b.addEventListener("click", async () => {
          const id = b.getAttribute("data-acc-confirm");
          if (!id) return;
          cockpitState.switchingId = id;
          cockpitState.confirmSwitchId = "";
          renderCockpitBody(modal, { resetScroll: false });
          try {
            const res = await fetch("/api/v1/cockpit/switch", {
              method: "POST",
              credentials: "same-origin",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ account_id: id })
            });
            if (res.ok) {
              const payload = await res.json().catch(() => ({}));
              await loadCockpitQuotas(false);
              if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
              flashCockpitSyncPill(IS_EN ? "Switched · Syncing…" : IS_TR ? "Değiştirildi · Eşitleniyor…" : IS_JA ? "切替済み・同期中…" : IS_ZH_HANT ? "已切換・同步中…" : "已切换 · 正在同步工作台…", false);
              scheduleAccountSwitchSoftReload(payload && payload.account_epoch, payload && payload.email, "manual_switch");
            } else {
              flashCockpitSyncPill(IS_EN ? "Switch failed" : IS_TR ? "Değiştirme başarısız" : "切换失败", true);
            }
          } catch (_) {
            flashCockpitSyncPill(IS_EN ? "Switch failed" : IS_TR ? "Değiştirme başarısız" : "切换失败", true);
          } finally {
            cockpitState.switchingId = "";
            const liveModal = getLiveCockpitModal();
            if (liveModal && cockpitState.tab === "accounts") renderCockpitBody(liveModal, { resetScroll: false });
          }
        });
      });
      const asEn = bodyEl.querySelector("[data-as-enabled]");
      if (asEn) {
        asEn.addEventListener("click", () => {
          const nextVal = asEn.getAttribute("aria-checked") !== "true";
          asEn.setAttribute("aria-checked", nextVal ? "true" : "false");
          bodyEl.querySelectorAll('[data-as-dep="1"]').forEach((row) => {
            row.style.opacity = nextVal ? "" : "0.46";
            row.style.pointerEvents = nextVal ? "" : "none";
          });
          saveAutoSwitchPatch({ enabled: nextVal });
        });
      }
      const asBk = bodyEl.querySelector("[data-as-bucket]");
      if (asBk) {
        asBk.addEventListener("change", () => saveAutoSwitchPatch({ target_bucket: asBk.value }));
      }
      const asTh = bodyEl.querySelector("[data-as-thresh]");
      if (asTh) {
        asTh.addEventListener("change", () => saveAutoSwitchPatch({ threshold_percent: Number(asTh.value) }));
      }
      const asId = bodyEl.querySelector("[data-as-idle]");
      if (asId) {
        asId.addEventListener("click", () => {
          const nextVal = asId.getAttribute("aria-checked") !== "true";
          asId.setAttribute("aria-checked", nextVal ? "true" : "false");
          saveAutoSwitchPatch({ wait_until_idle: nextVal });
        });
      }
    }
    enhanceCustomSelects(bodyEl);
  }

  // ---- Real-Time Events WebSocket (/gateway/events) via Shared Singleton Bus ----
  // Authoritative task alerts ("done" | "action" | "error") are emitted by the Go server's
  // notifier.Watcher (which tracks background tasks, subagents, transitional messages, and dedup)
  // rather than naive client-side status diffing.

  let eventsBus = null;
  let eventsUnsub = null;
  let metaRefreshTimer = null;
  let lastMetaPollAt = 0;

  function ensureSharedEventsBus() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      return window.__MGY_GET_EVENTS_BUS__();
    }
    let busInstance = null;
    window.__MGY_GET_EVENTS_BUS__ = function() {
      if (busInstance) return busInstance;
      const subscribers = new Set();
      let ws = null;
      let reconnectTimer = null;
      let retryDelay = 2000;

      function scheduleReconnect() {
        if (reconnectTimer || document.hidden || subscribers.size === 0) return;
        const delay = retryDelay;
        retryDelay = Math.min(30000, Math.round(retryDelay * 1.8));
        reconnectTimer = setTimeout(() => {
          reconnectTimer = null;
          if (!document.hidden && subscribers.size > 0) connect();
        }, delay);
      }

      function connect() {
        if (window.__MGY_DESKTOP_SESSION_ENDED__) return;
        if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
        if (reconnectTimer) {
          clearTimeout(reconnectTimer);
          reconnectTimer = null;
        }
        try {
          const proto = location.protocol === "https:" ? "wss:" : "ws:";
          const sock = new WebSocket(`${proto}//${location.host}/gateway/events?delta=1`);
          ws = sock;
          sock.onopen = () => {
            retryDelay = 2000;
          };
          sock.onmessage = (ev) => {
            let msg = null;
            try { msg = JSON.parse(ev.data); } catch (_) { return; }
            if (!msg || typeof msg !== "object") return;
            subscribers.forEach((fn) => {
              try { fn(msg); } catch (_) {}
            });
          };
          sock.onclose = async () => {
            if (ws !== sock) return;
            ws = null;
            const check = window.__MGY_CHECK_DESKTOP_SESSION__;
            if (typeof check === "function" && !(await check())) return;
            scheduleReconnect();
          };
          sock.onerror = () => {
            try { sock.close(); } catch (_) {}
          };
        } catch (_) {
          scheduleReconnect();
        }
      }

      document.addEventListener("visibilitychange", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });
      window.addEventListener("online", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });

      busInstance = {
        subscribe(fn) {
          if (typeof fn !== "function") return () => {};
          subscribers.add(fn);
          if (!document.hidden) connect();
          return () => {
            subscribers.delete(fn);
          };
        },
        isOpen() {
          return Boolean(ws && ws.readyState === WebSocket.OPEN);
        },
        reconnect() {
          retryDelay = 2000;
          if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
          }
          if (ws && ws.readyState !== WebSocket.OPEN && ws.readyState !== WebSocket.CONNECTING) {
            ws = null;
          }
          connect();
        }
      };
      return busInstance;
    };
    return window.__MGY_GET_EVENTS_BUS__();
  }

  function scheduleActiveMetaRefresh() {
    if (metaRefreshTimer || !getActiveCascadeId()) return;
    metaRefreshTimer = setTimeout(() => {
      metaRefreshTimer = null;
      if (getActiveCascadeId()) {
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(false);
      }
    }, 600);
  }

  function stripPushEmojiPrefix(s) {
    return String(s || "").replace(/^[^\w\u4e00-\u9fff\u3040-\u30ff\[【(（]+/u, "").trim();
  }

  let accountReloadScheduled = false;

  function showAccountReloadToast(text) {
    try {
      let el = document.getElementById("mgy-account-reload-toast");
      if (!el) {
        el = document.createElement("div");
        el.id = "mgy-account-reload-toast";
        el.style.cssText = [
          "position:fixed",
          "top:16px",
          "left:50%",
          "transform:translateX(-50%)",
          "z-index:2147483647",
          "padding:8px 16px",
          "border-radius:var(--agy-radius-field, 18px)",
          "background:rgba(43,59,82,0.96)",
          "color:#edf2f7",
          "font-family:inherit",
          "font-size:var(--mgy-fs-sm, calc(0.75rem * var(--app-font-scale, 1)))",
          "font-weight:600",
          "box-shadow:0 12px 32px rgba(4,10,22,0.62)",
          "border:1px solid var(--mgy-line-strong, rgba(148,179,218,0.38))",
          "backdrop-filter:blur(10px)",
          "pointer-events:none",
          "white-space:nowrap",
        ].join(";");
        document.body.appendChild(el);
      }
      el.textContent = text;
    } catch (_) {}
  }

  function scheduleAccountSwitchSoftReload(epoch, email, reason) {
    if (accountReloadScheduled) return;
    const epochNum = Number(epoch || 0) || 0;
    try {
      const lastEpoch = Number(sessionStorage.getItem("mgy_last_reload_account_epoch") || "0") || 0;
      const lastTs = Number(sessionStorage.getItem("mgy_last_reload_account_ts") || "0") || 0;
      if (epochNum > 0 && epochNum <= lastEpoch) return;
      if (Date.now() - lastTs < 4000) return;
      if (epochNum > 0) sessionStorage.setItem("mgy_last_reload_account_epoch", String(epochNum));
      sessionStorage.setItem("mgy_last_reload_account_ts", String(Date.now()));
    } catch (_) {}
    accountReloadScheduled = true;
    const label = IS_EN
      ? "Account switched — syncing workbench…"
      : IS_TR
        ? "Hesap değiştirildi — çalışma alanı eşitleniyor…"
        : IS_JA
          ? "アカウントを切り替えました。ワークベンチを同期中…"
          : IS_ZH_HANT
            ? "帳號已切換，正在同步工作台…"
            : "账号已切换，正在同步工作台…";
    showAccountReloadToast(label);
    setTimeout(() => {
      try {
        window.location.reload();
      } catch (_) {
        accountReloadScheduled = false;
      }
    }, 450);
  }

  function connectEventsSocket() {
    if (eventsUnsub) return;
    eventsBus = ensureSharedEventsBus();
    if (!eventsBus || typeof eventsBus.subscribe !== "function") return;
    eventsUnsub = eventsBus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "alert" && msg.alert && msg.alert.kind) {
        dispatchConversationNotification(msg.alert.kind, msg.alert, msg.alert.cascadeId || "", false);
        scheduleSidebarStatusRefresh();
      } else if (msg.type === "summaries_delta" && msg.summariesDelta) {
        if (applySidebarTrajectoriesDelta(msg.summariesDelta)) {
          scheduleActiveMetaRefresh();
        } else {
          scheduleActiveMetaRefresh();
          scheduleSidebarStatusRefresh();
        }
      } else if (msg.type === "hello" || msg.type === "changed") {
        scheduleActiveMetaRefresh();
        scheduleSidebarStatusRefresh();
      } else if (msg.type === "account_switched") {
        if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
        scheduleAccountSwitchSoftReload(msg.account && msg.account.epoch, msg.account && msg.account.email, msg.account && msg.account.reason);
      } else if (msg.type === "quota_changed") {
        if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
        if (getLiveCockpitModal()) loadCockpitQuotas(false);
      } else if (msg.type === "drafts_changed") {
        renderSidebarStatusUI();
      } else if (msg.type === "ui_preferences_changed") {
        loadUIPreferences();
      }
    });
  }

  // ---- Desktop Sidebar Status Filter Bar & Native Conversation Status / Draft Badges ----

  const sidebarStatusState = {
    filter: "all", // "all" | "running" | "waiting" | "drafts" | "done"
    trajectories: new Map(), // cascadeId -> { cascadeId, title, workspace, statusKind, rawStatus, stepCount, updatedAtMs, pinned, archived }
    inFlight: false,
    lastFetchedAt: 0,
    lastEtag: "",
    refreshTimer: null,
    lastBarSig: "",
    lastViewSig: "",
  };

  function classifyTrajectoryStatus(item) {
    if (!item || typeof item !== "object") return "done";
    const st = String(item.status || "").toUpperCase();
    const isRunning =
      !item.killed &&
      !item.hasError && (
        st === "CASCADE_RUN_STATUS_RUNNING" ||
        st === "CASCADE_RUN_STATUS_BUSY" ||
        st === "CASCADE_RUN_STATUS_TASK_RUNNING" ||
        st === "CASCADE_RUN_STATUS_CANCELING" ||
        Boolean(item.hasRunningTasks) ||
        Boolean(item.hasRunningSubagents) ||
        Number(item.backgroundTaskCount || 0) > 0 ||
        Boolean(item.notFullyIdle) ||
        Number(item.swarmWorkingCount || 0) > 0
      );
    if (isRunning) {
      return "running";
    }
    const term = String(item.latestExecutorTerminationReason || "").toUpperCase();
    if (
      item.hasError ||
      st === "CASCADE_RUN_STATUS_ERROR" ||
      st === "CASCADE_RUN_STATUS_FAILED" ||
      term === "EXECUTOR_TERMINATION_REASON_ERROR"
    ) {
      return "error";
    }
    if (item.needsInput || st.includes("WAITING")) {
      return "waiting";
    }
    return "done";
  }

  function parseIsoOrProtoMs(val) {
    if (!val) return 0;
    if (typeof val === "number" && Number.isFinite(val)) return val;
    if (typeof val === "string") {
      const ms = Date.parse(val);
      return Number.isFinite(ms) ? ms : 0;
    }
    if (typeof val === "object" && val.seconds != null) {
      return Number(val.seconds) * 1000 + Math.round(Number(val.nanos || 0) / 1e6);
    }
    return 0;
  }

  function fmtRelShort(ms) {
    if (!ms || !Number.isFinite(ms)) return "";
    const diff = Math.max(0, Date.now() - ms);
    const mins = Math.floor(diff / 60000);
    if (mins < 1) return T.sbJustNow;
    if (mins < 60) return T.sbMinsAgo(mins);
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return T.sbHoursAgo(hrs);
    return T.sbDaysAgo(Math.floor(hrs / 24));
  }

  function extractWorkspaceLabel(item) {
    if (!item || typeof item !== "object") return "";
    if (item.workspaceName && String(item.workspaceName).trim()) {
      return String(item.workspaceName).trim();
    }
    const wss = Array.isArray(item.workspaces) ? item.workspaces : [];
    for (const w of wss) {
      const uri = String(w?.workspaceFolderAbsoluteUri || w?.gitRootAbsoluteUri || "").trim();
      if (uri) {
        const clean = uri.replace(/^file:\/\//, "").replace(/\/+$/, "");
        const base = clean.split("/").pop();
        if (base) return decodeURIComponent(base);
      }
      if (w?.repository?.computedName) {
        const parts = String(w.repository.computedName).split("/");
        return parts[parts.length - 1] || String(w.repository.computedName);
      }
    }
    return "";
  }

  function getActiveDraftsList() {
    try {
      if (window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts === "function") {
        const arr = window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts();
        if (Array.isArray(arr)) return arr;
      }
    } catch (_) {}
    return [];
  }

  function getDraftsByCascadeMap() {
    const map = new Map();
    const list = getActiveDraftsList();
    for (const d of list) {
      if (d && d.cascadeId) {
        map.set(d.cascadeId, d);
      }
    }
    return { list, byCascade: map };
  }

  function buildSidebarTrajectoryRecord(cid, item) {
    if (!item || typeof item !== "object" || item.isSideQuestion === true) return null;
    const ann = item.annotations && typeof item.annotations === "object" ? item.annotations : {};
    if (ann.archived) return null;
    const title = String(ann.title || item.summary || "").trim() || T.sbUntitled;
    const statusKind = classifyTrajectoryStatus(item);
    const updatedAtMs = parseIsoOrProtoMs(item.lastModifiedTime) || parseIsoOrProtoMs(item.createdTime);
    return {
      cascadeId: cid,
      title,
      workspace: extractWorkspaceLabel(item) || T.sbStandaloneWs,
      statusKind,
      rawStatus: String(item.status || ""),
      stepCount: Number(item.stepCount || 0) || 0,
      updatedAtMs,
      pinned: Boolean(ann.pinned),
    };
  }

  function applySidebarTrajectoriesDelta(delta) {
    if (!delta || typeof delta !== "object" || sidebarStatusState.trajectories.size === 0) {
      return false;
    }
    let mutated = false;
    if (Array.isArray(delta.removed)) {
      for (const cid of delta.removed) {
        if (sidebarStatusState.trajectories.delete(cid)) mutated = true;
      }
    }
    if (delta.upserted && typeof delta.upserted === "object") {
      for (const [cid, item] of Object.entries(delta.upserted)) {
        const rec = buildSidebarTrajectoryRecord(cid, item);
        if (rec) {
          sidebarStatusState.trajectories.set(cid, rec);
        } else {
          sidebarStatusState.trajectories.delete(cid);
        }
        mutated = true;
      }
    }
    if (mutated) {
      sidebarStatusState.lastEtag = "";
      sidebarStatusState.lastFetchedAt = Date.now();
      renderSidebarStatusUI();
      renderMainFloatingComposerPill();
    }
    return true;
  }

  async function fetchSidebarTrajectories(force) {
    if (sidebarStatusState.inFlight) return;
    const now = Date.now();
    if (!force && now - sidebarStatusState.lastFetchedAt < 2500) return;
    sidebarStatusState.inFlight = true;
    try {
      const headers = {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      };
      if (sidebarStatusState.lastEtag) {
        headers["If-None-Match"] = sidebarStatusState.lastEtag;
      }
      const sidebarFetchOpts = {
        method: "POST",
        credentials: "same-origin",
        headers,
        body: "{}",
      };
      if (!force) {
        sidebarFetchOpts.priority = "low";
      }
      const res = await fetch("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", sidebarFetchOpts);
      if (res.status === 304) {
        sidebarStatusState.lastFetchedAt = Date.now();
        return;
      }
      if (!res.ok) return;
      const nextEtag = res.headers.get("ETag") || "";
      if (nextEtag) sidebarStatusState.lastEtag = nextEtag;
      const data = await res.json();
      const sums = data && data.trajectorySummaries && typeof data.trajectorySummaries === "object"
        ? data.trajectorySummaries
        : null;
      if (!sums) return;
      const next = new Map();
      for (const [cid, item] of Object.entries(sums)) {
        const rec = buildSidebarTrajectoryRecord(cid, item);
        if (rec) next.set(cid, rec);
      }
      sidebarStatusState.trajectories = next;
      sidebarStatusState.lastFetchedAt = Date.now();
      renderSidebarStatusUI();
      renderMainFloatingComposerPill();
    } catch (_) {
    } finally {
      sidebarStatusState.inFlight = false;
    }
  }

  function scheduleSidebarStatusRefresh() {
    if (sidebarStatusState.refreshTimer) return;
    sidebarStatusState.refreshTimer = setTimeout(() => {
      sidebarStatusState.refreshTimer = null;
      if (document.visibilityState === "visible") {
        fetchSidebarTrajectories(true);
      }
    }, 550);
  }

  function computeSidebarStatusCounts() {
    let running = 0;
    let waiting = 0;
    let done = 0;
    for (const item of sidebarStatusState.trajectories.values()) {
      if (item.statusKind === "running") running++;
      else if (item.statusKind === "waiting") waiting++;
      else done++;
    }
    const { list: draftsList } = getDraftsByCascadeMap();
    return {
      all: sidebarStatusState.trajectories.size,
      running,
      waiting,
      drafts: draftsList.length,
      done,
    };
  }

  function setSidebarFilter() {
    sidebarStatusState.filter = "all";
    sidebarStatusState.lastBarSig = "";
    sidebarStatusState.lastViewSig = "";
    renderSidebarStatusUI();
  }

  function navigateToCascadeSPA(cid) {
    if (!cid) return;
    try {
      if (location.pathname !== `/c/${cid}`) {
        history.pushState(null, "", `/c/${cid}`);
        window.dispatchEvent(new PopStateEvent("popstate"));
      }
    } catch (_) {
      location.href = `/c/${cid}`;
    }
    sidebarStatusState.lastViewSig = "";
    setTimeout(renderSidebarStatusUI, 80);
  }

  function decorateNativeSidebarRows() {
    const rows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-cascade-id]');
    if (!rows.length) return;
    const { byCascade: draftsByCid } = getDraftsByCascadeMap();
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      const cid = row.getAttribute("data-cascade-id");
      if (!cid) continue;
      const info = sidebarStatusState.trajectories.get(cid);
      const draft = draftsByCid.get(cid);
      const kind = info ? info.statusKind : "";
      const hasDraft = Boolean(draft);
      const draftTip = hasDraft
        ? T.sbDraftPreviewTip(
            String(draft.text || "").slice(0, 120),
            draft.attachmentCount || 0,
            draft.deviceLabel || ""
          )
        : "";
      const statusHost = row.querySelector(".agy-row-status");
      if (!statusHost) continue;
      // Avoid duplicating Antigravity's native red (!) SVG when the row is already read,
      // while always surfacing our red (!) badge on unread errored rows where native UI only shows a blue dot.
      const hasNativeStatusSvg = Boolean(statusHost.querySelector(":scope > svg, :scope > :not(.mgy-row-badges) svg"));
      const showErrorBadge = kind === "error" && !hasNativeStatusSvg;
      const sig = `${kind}|${showErrorBadge ? "1" : "0"}|${hasDraft ? "1" : "0"}|${draftTip.slice(0, 48)}`;
      if (row.dataset.mgyBadgeSig === sig) continue;
      row.dataset.mgyBadgeSig = sig;

      let holder = statusHost.querySelector(":scope > .mgy-row-badges");
      // Running state is already expressed natively by Antigravity's 4-dot animated indicator;
      // only attach crisp restrained vector glyphs for unsent drafts, waiting approval, or unread error.
      const wantAny = hasDraft || kind === "waiting" || showErrorBadge;
      if (!wantAny) {
        if (holder) holder.remove();
        continue;
      }
      if (!holder) {
        holder = document.createElement("span");
        holder.className = "mgy-row-badges";
        holder.setAttribute("data-mgy-ai-ui", "1");
        statusHost.insertBefore(holder, statusHost.firstChild);
      }
      let html = "";
      if (hasDraft) {
        html += `<span class="mgy-ri mgy-ri-draft" data-mgy-tip="${esc(draftTip)}">${ICONS.sfDraft}</span>`;
      }
      if (kind === "waiting") {
        html += `<span class="mgy-ri mgy-ri-waiting is-live" data-mgy-tip="${esc(T.sbBadgeWaiting)}">${ICONS.sfWaiting}</span>`;
      } else if (showErrorBadge) {
        html += `<span class="mgy-ri mgy-ri-error" data-mgy-tip="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>`;
      }
      holder.innerHTML = html;
    }
  }

  function renderSidebarFilteredPanel(panelEl) {
    const filter = sidebarStatusState.filter;
    if (filter === "all") {
      panelEl.classList.remove("is-visible");
      return;
    }
    const wasVisible = panelEl.classList.contains("is-visible");
    if (!wasVisible) {
      panelEl.classList.add("is-visible");
    }
    const activeCid = getActiveCascadeId();
    const { list: draftsList, byCascade: draftsByCid } = getDraftsByCascadeMap();

    if (filter === "drafts") {
      const sig = "drafts|" + activeCid + "|" + draftsList.map((d) => `${d.scopeKey}:${d.updatedAtMs}:${(d.text || "").length}:${d.attachmentCount}`).join(",");
      if (sig === sidebarStatusState.lastViewSig) return;
      sidebarStatusState.lastViewSig = sig;

      let html = `<div class="mgy-sf-subheader"><span>${esc(T.sbFilterDrafts)} · ${draftsList.length}</span><button type="button" class="mgy-sf-clear-btn" data-mgy-sf-clear="1">${esc(T.sbBackAll)}</button></div>`;
      if (draftsList.length === 0) {
        html += `<div class="mgy-sf-empty">${esc(T.sbEmptyDrafts)}</div>`;
      } else {
        for (const d of draftsList) {
          const info = d.cascadeId ? sidebarStatusState.trajectories.get(d.cascadeId) : null;
          const title = (info && info.title) || d.title || (d.cascadeId ? T.sbUntitled : T.sbNewDraftTag);
          const ws = (info && info.workspace) || d.workspaceName || (d.cascadeId ? "" : T.sbNewDraftTag);
          const isActive = Boolean(d.cascadeId && d.cascadeId === activeCid);
          const metaParts = [];
          if (ws) metaParts.push(ws);
          if (d.attachmentCount > 0) metaParts.push(T.sbAttCount(d.attachmentCount));
          if (d.deviceLabel) metaParts.push(d.deviceLabel);
          if (d.updatedAtMs) metaParts.push(fmtRelShort(d.updatedAtMs));
          const preview = String(d.text || "").trim();
          html += `
            <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-scope="${esc(d.scopeKey)}" data-mgy-sf-cid="${esc(d.cascadeId || "")}">
              <div class="mgy-sf-item-top">
                <span class="mgy-sf-item-title">${esc(title)}</span>
                <span class="mgy-ri mgy-ri-draft" data-mgy-tip="${esc(d.cascadeId ? T.sbBadgeDraft : T.sbNewDraftTag)}">${ICONS.sfDraft}</span>
                <button type="button" class="mgy-sf-del-btn" data-mgy-sf-del="${esc(d.scopeKey)}" data-mgy-tip="${esc(T.sbDeleteDraftTip)}" aria-label="${esc(T.sbDeleteDraftTip)}">${ICONS.closeSm}</button>
              </div>
              ${preview ? `<div class="mgy-sf-draft-preview">${esc(preview.slice(0, 180))}</div>` : ""}
              <div class="mgy-sf-item-meta">${esc(metaParts.join(" · "))}</div>
            </div>
          `;
        }
      }
      panelEl.innerHTML = html;
      return;
    }

    const matched = [];
    for (const item of sidebarStatusState.trajectories.values()) {
      if (filter === "running" && item.statusKind === "running") matched.push(item);
      else if (filter === "waiting" && item.statusKind === "waiting") matched.push(item);
      else if (filter === "done" && (item.statusKind === "done" || item.statusKind === "error")) matched.push(item);
    }
    matched.sort((a, b) => {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
      return (b.updatedAtMs || 0) - (a.updatedAtMs || 0);
    });

    const sig = `${filter}|${activeCid}|${matched.length}|` + matched.slice(0, 40).map((m) => `${m.cascadeId}:${m.statusKind}:${m.stepCount}:${draftsByCid.has(m.cascadeId) ? 1 : 0}`).join(",");
    if (sig === sidebarStatusState.lastViewSig) return;
    sidebarStatusState.lastViewSig = sig;

    const filterLabel = filter === "running" ? T.sbFilterRunning : filter === "waiting" ? T.sbFilterWaiting : T.sbFilterDone;
    let html = `<div class="mgy-sf-subheader"><span>${esc(filterLabel)} · ${matched.length}</span><button type="button" class="mgy-sf-clear-btn" data-mgy-sf-clear="1">${esc(T.sbBackAll)}</button></div>`;
    if (matched.length === 0) {
      const emptyMsg = filter === "running" ? T.sbEmptyRunning : filter === "waiting" ? T.sbEmptyWaiting : T.sbEmptyDone;
      html += `<div class="mgy-sf-empty">${esc(emptyMsg)}</div>`;
    } else {
      const groups = new Map();
      for (const item of matched) {
        const ws = item.workspace || T.sbStandaloneWs;
        if (!groups.has(ws)) groups.set(ws, []);
        groups.get(ws).push(item);
      }
      for (const [wsName, items] of groups.entries()) {
        html += `<div class="mgy-sf-group-hdr"><span>${esc(wsName)}</span><span class="mgy-sf-group-cnt">${items.length}</span></div>`;
        for (const item of items) {
          const isActive = item.cascadeId === activeCid;
          const draft = draftsByCid.get(item.cascadeId);
          const statusGlyph = item.statusKind === "running"
            ? `<span class="mgy-ri mgy-ri-running is-live" data-mgy-tip="${esc(T.sbBadgeRunning)}">${ICONS.sfRunning}</span>`
            : item.statusKind === "waiting"
              ? `<span class="mgy-ri mgy-ri-waiting is-live" data-mgy-tip="${esc(T.sbBadgeWaiting)}">${ICONS.sfWaiting}</span>`
              : item.statusKind === "error"
                ? `<span class="mgy-ri mgy-ri-error" data-mgy-tip="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>`
                : "";
          const draftGlyph = draft ? `<span class="mgy-ri mgy-ri-draft" data-mgy-tip="${esc(T.sbBadgeDraft)}">${ICONS.sfDraft}</span>` : "";
          const metaParts = [];
          if (item.stepCount > 0) metaParts.push(T.sbStepsUnit(item.stepCount));
          if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
          const draftPrev = draft && draft.text ? String(draft.text).trim().slice(0, 110) : "";
          html += `
            <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
              <div class="mgy-sf-item-top">
                <span class="mgy-sf-item-title">${esc(item.title)}</span>
                ${draftGlyph}${statusGlyph}
              </div>
              ${draftPrev ? `<div class="mgy-sf-draft-preview">${esc(draftPrev)}</div>` : ""}
              <div class="mgy-sf-item-meta">${esc(metaParts.join(" · "))}</div>
            </div>
          `;
        }
      }
    }
    panelEl.innerHTML = html;
  }

  function syncSidebarFilterThumb(bar) {
    if (!bar || !bar.isConnected) return;
    const track = bar.querySelector(".mgy-sf-track");
    const thumb = bar.querySelector(".mgy-sf-thumb");
    const activeBtn = bar.querySelector(".mgy-sf-btn.active");
    if (!track || !thumb || !activeBtn) return;
    const w = activeBtn.offsetWidth;
    if (w <= 0) return;
    thumb.style.setProperty("--x", `${activeBtn.offsetLeft}px`);
    thumb.style.setProperty("--w", `${w}px`);
    thumb.classList.add("is-ready");
  }

  function positionSidebarGlideTip(bar, btn) {
    if (!bar || !btn) return;
    const track = bar.querySelector(".mgy-sf-track");
    const tip = bar.querySelector(".mgy-sf-glide-tip");
    if (!track || !tip) return;
    const label = btn.getAttribute("data-mgy-sf-tip") || "";
    if (!label) return;
    tip.textContent = label;
    const maxX = Math.max(0, track.clientWidth - tip.offsetWidth);
    const center = btn.offsetLeft + btn.offsetWidth / 2 - tip.offsetWidth / 2;
    const clamped = Math.max(0, Math.min(maxX, Math.round(center)));
    tip.style.setProperty("--tx", `${clamped}px`);
    tip.classList.add("is-visible");
  }

  function renderSidebarStatusUI() {
    sidebarStatusState.filter = "all";
    const staleBar = document.getElementById("mgy-sidebar-status-bar");
    if (staleBar && staleBar.parentNode) staleBar.parentNode.removeChild(staleBar);
    const stalePanel = document.getElementById("mgy-sidebar-filtered-view");
    if (stalePanel && stalePanel.parentNode) stalePanel.parentNode.removeChild(stalePanel);

    const sidebarList = document.querySelector('[data-testid="conversation-list-sidebar"]');
    if (sidebarList) {
      sidebarList.style.display = "";
    }
    decorateNativeSidebarRows();
  }

  // ---- Custom Global-Radius Tooltip (Replaces Native OS/Browser Title Popups) ----

  let globalTipTimer = null;
  let globalTipTarget = null;
  let globalTipVisible = false;
  let globalTipInstalled = false;

  function ensureGlobalTooltipEl() {
    let el = document.getElementById("mgy-global-tooltip");
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-global-tooltip";
      el.setAttribute("role", "tooltip");
      el.setAttribute("data-mgy-ai-ui", "1");
      document.body.appendChild(el);
    } else if (el.parentElement !== document.body) {
      document.body.appendChild(el);
    }
    return el;
  }

  function hideGlobalTooltip() {
    if (globalTipTimer) {
      clearTimeout(globalTipTimer);
      globalTipTimer = null;
    }
    globalTipTarget = null;
    globalTipVisible = false;
    const el = document.getElementById("mgy-global-tooltip");
    if (el) el.classList.remove("is-visible");
  }

  function positionGlobalTooltip(el, target) {
    if (!el || !target || !target.isConnected) return;
    const r = target.getBoundingClientRect();
    if (!r || (r.width === 0 && r.height === 0)) {
      hideGlobalTooltip();
      return;
    }
    const tipRect = el.getBoundingClientRect();
    const tipW = tipRect.width || el.offsetWidth || 0;
    const tipH = tipRect.height || el.offsetHeight || 0;
    const gap = 8;
    const pad = 8;
    let ty = r.top - tipH - gap;
    if (ty < pad) {
      ty = r.bottom + gap;
    }
    if (ty + tipH > window.innerHeight - pad) {
      ty = Math.max(pad, window.innerHeight - tipH - pad);
    }
    let tx = r.left + r.width / 2 - tipW / 2;
    tx = Math.max(pad, Math.min(window.innerWidth - tipW - pad, tx));
    el.style.setProperty("--tx", `${Math.round(tx)}px`);
    el.style.setProperty("--ty", `${Math.round(ty)}px`);
  }

  const NATIVE_TITLE_SKIP_TAGS = new Set(["IFRAME", "TITLE", "LINK", "STYLE", "SCRIPT", "META", "HEAD", "HTML", "BODY"]);

  function normTipText(s) {
    return String(s || "").replace(/\s+/g, " ").trim();
  }

  function absorbNativeTitle(el) {
    if (!el || el.nodeType !== 1 || !el.hasAttribute || !el.hasAttribute("title")) return;
    if (NATIVE_TITLE_SKIP_TAGS.has(el.tagName)) return;
    const raw = normTipText(el.getAttribute("title"));
    el.removeAttribute("title");
    if (!raw) return;
    if (el.hasAttribute("data-mgy-tip") || el.hasAttribute("data-tooltip-id") || el.getAttribute("data-mgy-no-tip") === "1") {
      return;
    }
    el.setAttribute("data-mgy-tip", raw);
  }

  function absorbNativeTitleChain(node) {
    let cur = node && node.nodeType === 1 ? node : (node && node.parentElement ? node.parentElement : null);
    let steps = 0;
    while (cur && steps < 12) {
      if (cur.hasAttribute && cur.hasAttribute("title")) {
        absorbNativeTitle(cur);
      }
      cur = cur.parentElement;
      steps++;
    }
  }

  function scrubNativeTitles(root) {
    const scope = root && root.querySelectorAll ? root : document;
    if (!scope || !scope.querySelectorAll) return;
    const list = scope.querySelectorAll("[title]");
    for (let i = 0; i < list.length; i++) {
      absorbNativeTitle(list[i]);
    }
  }

  function isElementVisuallyTruncated(el) {
    if (!el || el.nodeType !== 1) return false;
    const checkOne = (node) => {
      if (!node || node.nodeType !== 1) return false;
      try {
        const cs = getComputedStyle(node);
        const clipX = cs.overflowX === "hidden" || cs.overflowX === "clip" || cs.textOverflow === "ellipsis";
        const clipY = cs.overflowY === "hidden" || cs.overflowY === "clip" || (cs.webkitLineClamp && cs.webkitLineClamp !== "none");
        if (clipX && node.scrollWidth > node.clientWidth + 1.5) return true;
        if (clipY && node.scrollHeight > node.clientHeight + 1.5) return true;
      } catch (_) {}
      return false;
    };
    if (checkOne(el)) return true;
    const kids = el.querySelectorAll ? el.querySelectorAll(".truncate, .mgy-task-title, .mgy-ctx-path-text, span, div, p, a") : [];
    for (let i = 0; i < kids.length && i < 12; i++) {
      if (checkOne(kids[i])) return true;
    }
    return false;
  }

  function isRedundantTooltip(host, tipText) {
    const tipNorm = normTipText(tipText);
    if (!tipNorm || !host) return true;
    const hostText = normTipText(host.innerText || host.textContent);
    if (!hostText) return false;
    if (hostText === tipNorm) {
      return !isElementVisuallyTruncated(host);
    }
    const candidates = host.querySelectorAll ? host.querySelectorAll(".truncate, .mgy-task-title, .mgy-ctx-path-text, .mgy-ctx-loc-title, span, div, p, a, h1, h2, h3, h4, h5, h6") : [];
    for (let i = 0; i < candidates.length && i < 16; i++) {
      const c = candidates[i];
      if (normTipText(c.innerText || c.textContent) === tipNorm) {
        return !isElementVisuallyTruncated(c);
      }
    }
    return false;
  }

  function showGlobalTooltip(target, immediate) {
    if (!target || !target.isConnected) {
      hideGlobalTooltip();
      return;
    }
    const text = (target.getAttribute("data-mgy-tip") || "").trim();
    if (!text || isRedundantTooltip(target, text)) {
      hideGlobalTooltip();
      return;
    }
    if (globalTipTimer) {
      clearTimeout(globalTipTimer);
      globalTipTimer = null;
    }
    globalTipTarget = target;
    const present = () => {
      if (globalTipTarget !== target || !target.isConnected) return;
      const latestText = (target.getAttribute("data-mgy-tip") || "").trim();
      if (!latestText || isRedundantTooltip(target, latestText)) {
        hideGlobalTooltip();
        return;
      }
      ensureStyles();
      ensureCornerRadiusVars();
      const el = ensureGlobalTooltipEl();
      el.textContent = latestText;
      positionGlobalTooltip(el, target);
      globalTipVisible = true;
      requestAnimationFrame(() => {
        if (globalTipTarget !== target || !target.isConnected) return;
        positionGlobalTooltip(el, target);
        el.classList.add("is-visible");
      });
    };
    if (immediate || globalTipVisible) {
      present();
    } else {
      globalTipTimer = setTimeout(() => {
        globalTipTimer = null;
        present();
      }, 110);
    }
  }

  function findTipHost(node) {
    if (!node) return null;
    absorbNativeTitleChain(node);
    const el = node.nodeType === 1 ? node : node.parentElement;
    if (!el || !el.closest) return null;
    const host = el.closest("[data-mgy-tip]");
    if (!host) return null;
    const txt = (host.getAttribute("data-mgy-tip") || "").trim();
    if (!txt || isRedundantTooltip(host, txt)) return null;
    return host;
  }

  function installGlobalTooltip() {
    if (globalTipInstalled) return;
    globalTipInstalled = true;
    scrubNativeTitles(document);
    document.addEventListener("mouseover", (ev) => {
      absorbNativeTitleChain(ev.target);
    }, true);
    document.addEventListener("pointerover", (ev) => {
      absorbNativeTitleChain(ev.target);
      if (ev.pointerType === "touch") return;
      const host = findTipHost(ev.target);
      if (!host) {
        if (globalTipTarget) hideGlobalTooltip();
        return;
      }
      if (host === globalTipTarget && globalTipVisible) return;
      showGlobalTooltip(host, false);
    }, true);
    document.addEventListener("pointerout", (ev) => {
      if (!globalTipTarget) return;
      const related = ev.relatedTarget;
      const nextHost = findTipHost(related);
      if (nextHost && nextHost === globalTipTarget) return;
      if (nextHost) {
        showGlobalTooltip(nextHost, true);
      } else {
        hideGlobalTooltip();
      }
    }, true);
    document.addEventListener("focusin", (ev) => {
      const host = findTipHost(ev.target);
      if (host && typeof host.matches === "function" && host.matches(":focus-visible")) {
        showGlobalTooltip(host, false);
      }
    }, true);
    document.addEventListener("focusout", () => {
      hideGlobalTooltip();
    }, true);
    document.addEventListener("pointerdown", () => {
      hideGlobalTooltip();
    }, true);
    window.addEventListener("scroll", () => {
      if (globalTipVisible || globalTipTimer) hideGlobalTooltip();
    }, true);
    window.addEventListener("blur", () => {
      hideGlobalTooltip();
    });
  }

  window.__mgyHideGlobalTooltip = hideGlobalTooltip;

  // ---- All Settings Converged to Bottom-Left Entry (Remove Redundant Quota Card Gear) ----

  function mountSidebarButtons() {
    const staleBtn = document.getElementById("mgy-desktop-cockpit-btn");
    if (staleBtn && staleBtn.parentNode) {
      staleBtn.parentNode.removeChild(staleBtn);
    }
  }

  // ---- Single-Play Media & Animated Image/SVG Click-to-Play Controller ----
  // 1. Interactive <video controls> & <audio> players: enforce single-play (no looping) while
  //    leaving non-interactive background/NUX/WebRTC <video> elements untouched.
  // 2. Animated images (GIF / animated WebP / APNG) and animated SVGs (SMIL / CSS): freeze on
  //    frame 0 by default and play strictly once when clicked, holding the final frame.

  const INTERACTIVE_MEDIA_SELECTOR = [
    "video[controls]",
    "audio[controls]",
    '[data-side-panel-body] audio',
    '[data-testid="artifact-view"] audio',
    '[data-testid="media-modal-stage"] audio',
    '[data-testid="media-card-frame"] audio'
  ].join(", ");
  const singlePlayMediaBound = new WeakSet();

  function enforceSinglePlayOnMediaEl(el) {
    if (!el || !el.isConnected) return;
    if (el.closest && el.closest('[data-mgy-ai-ui="1"]')) return;
    if (el.tagName === "VIDEO" && !el.controls && !el.hasAttribute("controls")) return;
    if (el.loop) el.loop = false;
    if (el.hasAttribute("loop")) el.removeAttribute("loop");
    if (!singlePlayMediaBound.has(el)) {
      singlePlayMediaBound.add(el);
      if (el.tagName === "AUDIO") {
        if (el.autoplay) el.autoplay = false;
        if (el.hasAttribute("autoplay")) el.removeAttribute("autoplay");
      }
      const stripLoop = () => {
        if (el.loop) el.loop = false;
        if (el.hasAttribute("loop")) el.removeAttribute("loop");
      };
      el.addEventListener("loadedmetadata", stripLoop);
      el.addEventListener("play", stripLoop);
    }
  }

  function syncInteractiveMediaSinglePlay() {
    const els = document.querySelectorAll(INTERACTIVE_MEDIA_SELECTOR);
    for (let i = 0; i < els.length; i++) {
      enforceSinglePlayOnMediaEl(els[i]);
    }
  }

  const ANIM_IMG_SELECTOR = [
    '[data-testid="image-file-viewer"] img',
    '[data-testid="media-modal-stage"] img[data-testid="media-modal-image"]',
    '[data-testid="artifact-view"] img',
    '[data-side-panel-body] img',
    '[data-testid="media-card-frame"] img'
  ].join(", ");
  const ANIM_INLINE_SVG_SELECTOR = [
    '[data-testid="image-file-viewer"] svg',
    '[data-testid="media-modal-stage"] svg',
    '[data-testid="artifact-view"] svg',
    '[data-side-panel-body] svg'
  ].join(", ");
  const STATIC_EXT_RE = /\.(?:jpe?g|ico|bmp|tiff?)(?:[?#].*)?$/i;
  const SVG_EXT_RE = /\.svg(?:[?#].*)?$/i;
  const MAX_ANIM_REWRITE_BYTES = 16 * 1024 * 1024;
  const MAX_SVG_INSPECT_BYTES = 2 * 1024 * 1024;
  const animDetectCache = new Map();
  const animImgStates = new WeakMap();
  const trackedAnimImgs = new Set();
  const inlineSvgStates = new WeakMap();
  const trackedInlineSvgs = new Set();

  function isAnimatedImageBytes(u8, truncated) {
    if (!u8 || u8.length < 12) return false;
    // 1. WebP: RIFF....WEBP -> VP8X animation flag (bit 1) or ANIM chunk
    if (u8[0] === 0x52 && u8[1] === 0x49 && u8[2] === 0x46 && u8[3] === 0x46 &&
        u8[8] === 0x57 && u8[9] === 0x45 && u8[10] === 0x42 && u8[11] === 0x50) {
      let off = 12;
      while (off + 8 <= u8.length) {
        const c0 = u8[off], c1 = u8[off + 1], c2 = u8[off + 2], c3 = u8[off + 3];
        const size = (u8[off + 4] | (u8[off + 5] << 8) | (u8[off + 6] << 16) | (u8[off + 7] << 24)) >>> 0;
        if (c0 === 0x56 && c1 === 0x50 && c2 === 0x38 && c3 === 0x58) {
          return off + 8 < u8.length && (u8[off + 8] & 0x02) !== 0;
        }
        if (c0 === 0x41 && c1 === 0x4E && c2 === 0x49 && c3 === 0x4D) {
          return true;
        }
        off += 8 + size + (size & 1);
      }
      return false;
    }
    // 2. GIF87a / GIF89a: >=2 image descriptors, or truncated stream with NETSCAPE2.0/ANIMEXTS1.0 loop ext
    if (u8[0] === 0x47 && u8[1] === 0x49 && u8[2] === 0x46 && u8[3] === 0x38 &&
        (u8[4] === 0x37 || u8[4] === 0x39) && u8[5] === 0x61) {
      if (u8.length < 13) return false;
      const packed = u8[10];
      let pos = 13 + ((packed & 0x80) ? 3 * (1 << ((packed & 0x07) + 1)) : 0);
      let frames = 0;
      let hasLoopExt = false;
      while (pos < u8.length) {
        const b = u8[pos++];
        if (b === 0x3B) break;
        if (b === 0x2C) {
          frames += 1;
          if (frames >= 2) return true;
          if (pos + 9 > u8.length) break;
          const lp = u8[pos + 8];
          pos += 9;
          if (lp & 0x80) pos += 3 * (1 << ((lp & 0x07) + 1));
          pos += 1; // LZW min code size
          while (pos < u8.length && u8[pos] > 0) pos += 1 + u8[pos];
          pos += 1;
        } else if (b === 0x21) {
          if (pos >= u8.length) break;
          const label = u8[pos++];
          if (label === 0xFF && pos + 12 <= u8.length && u8[pos] === 11) {
            let appId = "";
            for (let k = 0; k < 11; k++) appId += String.fromCharCode(u8[pos + 1 + k]);
            if (appId === "NETSCAPE2.0" || appId === "ANIMEXTS1.0") hasLoopExt = true;
          }
          while (pos < u8.length && u8[pos] > 0) pos += 1 + u8[pos];
          pos += 1;
        } else {
          break;
        }
      }
      return frames >= 2 || (!!truncated && hasLoopExt);
    }
    // 3. APNG: PNG signature + acTL chunk with num_frames > 1 before IDAT
    if (u8[0] === 0x89 && u8[1] === 0x50 && u8[2] === 0x4E && u8[3] === 0x47 &&
        u8[4] === 0x0D && u8[5] === 0x0A && u8[6] === 0x1A && u8[7] === 0x0A) {
      let off = 8;
      while (off + 12 <= u8.length) {
        const len = ((u8[off] << 24) | (u8[off + 1] << 16) | (u8[off + 2] << 8) | u8[off + 3]) >>> 0;
        const t0 = u8[off + 4], t1 = u8[off + 5], t2 = u8[off + 6], t3 = u8[off + 7];
        if (t0 === 0x61 && t1 === 0x63 && t2 === 0x54 && t3 === 0x4C && len >= 4 && off + 12 <= u8.length) {
          const numFrames = ((u8[off + 8] << 24) | (u8[off + 9] << 16) | (u8[off + 10] << 8) | u8[off + 11]) >>> 0;
          return numFrames > 1;
        }
        if ((t0 === 0x49 && t1 === 0x44 && t2 === 0x41 && t3 === 0x54) ||
            (t0 === 0x49 && t1 === 0x45 && t2 === 0x4E && t3 === 0x44)) {
          return false;
        }
        off += 12 + len;
      }
    }
    return false;
  }

  const MGY_CRC32_TABLE = (() => {
    const tbl = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
      tbl[n] = c >>> 0;
    }
    return tbl;
  })();

  function mgyCrc32(u8, start, len) {
    let c = 0xFFFFFFFF;
    for (let i = start; i < start + len; i++) {
      c = MGY_CRC32_TABLE[(c ^ u8[i]) & 0xFF] ^ (c >>> 8);
    }
    return (c ^ 0xFFFFFFFF) >>> 0;
  }

  function rewriteAnimatedImageBytesSinglePlay(u8) {
    if (!u8 || u8.length < 12) return null;
    // 1. GIF87a / GIF89a: strip NETSCAPE2.0 / ANIMEXTS1.0 loop extensions so browser plays strictly 1 cycle
    if (u8[0] === 0x47 && u8[1] === 0x49 && u8[2] === 0x46 && u8[3] === 0x38 &&
        (u8[4] === 0x37 || u8[4] === 0x39) && u8[5] === 0x61) {
      if (u8.length < 13) return null;
      const packed = u8[10];
      let pos = 13 + ((packed & 0x80) ? 3 * (1 << ((packed & 0x07) + 1)) : 0);
      if (pos > u8.length) return null;
      const chunks = [u8.subarray(0, pos)];
      let totalLen = pos;
      let frames = 0;
      let totalMs = 0;
      let pendingDelayMs = null;
      while (pos < u8.length) {
        const blockStart = pos;
        const b = u8[pos++];
        if (b === 0x3B) {
          chunks.push(u8.subarray(blockStart, pos));
          totalLen += pos - blockStart;
          break;
        }
        if (b === 0x2C) {
          frames += 1;
          totalMs += pendingDelayMs !== null ? pendingDelayMs : 100;
          pendingDelayMs = null;
          if (pos + 9 > u8.length) {
            chunks.push(u8.subarray(blockStart));
            totalLen += u8.length - blockStart;
            break;
          }
          const lp = u8[pos + 8];
          pos += 9;
          if (lp & 0x80) pos += 3 * (1 << ((lp & 0x07) + 1));
          if (pos < u8.length) pos += 1; // LZW min code size
          while (pos < u8.length && u8[pos] > 0) pos += 1 + u8[pos];
          if (pos < u8.length) pos += 1;
          const end = Math.min(pos, u8.length);
          chunks.push(u8.subarray(blockStart, end));
          totalLen += end - blockStart;
        } else if (b === 0x21) {
          if (pos >= u8.length) {
            chunks.push(u8.subarray(blockStart));
            totalLen += u8.length - blockStart;
            break;
          }
          const label = u8[pos++];
          let skipBlock = false;
          if (label === 0xF9 && pos + 4 < u8.length && u8[pos] >= 4) {
            const cs = u8[pos + 2] | (u8[pos + 3] << 8);
            pendingDelayMs = cs < 2 ? 100 : cs * 10;
          } else if (label === 0xFF && pos + 12 <= u8.length && u8[pos] === 11) {
            let appId = "";
            for (let k = 0; k < 11; k++) appId += String.fromCharCode(u8[pos + 1 + k]);
            if (appId === "NETSCAPE2.0" || appId === "ANIMEXTS1.0") skipBlock = true;
          }
          while (pos < u8.length && u8[pos] > 0) pos += 1 + u8[pos];
          if (pos < u8.length) pos += 1;
          const end = Math.min(pos, u8.length);
          if (!skipBlock) {
            chunks.push(u8.subarray(blockStart, end));
            totalLen += end - blockStart;
          }
        } else {
          chunks.push(u8.subarray(blockStart));
          totalLen += u8.length - blockStart;
          break;
        }
      }
      if (frames < 2) return null;
      const out = new Uint8Array(totalLen);
      let cursor = 0;
      for (let i = 0; i < chunks.length; i++) {
        out.set(chunks[i], cursor);
        cursor += chunks[i].length;
      }
      return { bytes: out, durationMs: totalMs, frames: frames, mime: "image/gif" };
    }
    // 2. Animated WebP: set ANIM loop_count (uint16 LE at payload+4) to 1 and sum ANMF durations
    if (u8[0] === 0x52 && u8[1] === 0x49 && u8[2] === 0x46 && u8[3] === 0x46 &&
        u8[8] === 0x57 && u8[9] === 0x45 && u8[10] === 0x42 && u8[11] === 0x50) {
      const out = new Uint8Array(u8);
      let off = 12;
      let hasAnim = false;
      let frames = 0;
      let totalMs = 0;
      while (off + 8 <= out.length) {
        const c0 = out[off], c1 = out[off + 1], c2 = out[off + 2], c3 = out[off + 3];
        const size = (out[off + 4] | (out[off + 5] << 8) | (out[off + 6] << 16) | (out[off + 7] << 24)) >>> 0;
        const dataOff = off + 8;
        if (c0 === 0x41 && c1 === 0x4E && c2 === 0x49 && c3 === 0x4D && size >= 6 && dataOff + 6 <= out.length) {
          out[dataOff + 4] = 1;
          out[dataOff + 5] = 0;
          hasAnim = true;
        } else if (c0 === 0x41 && c1 === 0x4E && c2 === 0x4D && c3 === 0x46 && size >= 16 && dataOff + 16 <= out.length) {
          const dur = out[dataOff + 12] | (out[dataOff + 13] << 8) | (out[dataOff + 14] << 16);
          totalMs += dur <= 10 ? 100 : dur;
          frames += 1;
        }
        off = dataOff + size + (size & 1);
      }
      if (!hasAnim && frames < 2) return null;
      return { bytes: out, durationMs: totalMs, frames: frames, mime: "image/webp" };
    }
    // 3. APNG: set acTL num_plays (uint32 BE at payload+4) to 1 + recompute CRC32, sum fcTL durations
    if (u8[0] === 0x89 && u8[1] === 0x50 && u8[2] === 0x4E && u8[3] === 0x47 &&
        u8[4] === 0x0D && u8[5] === 0x0A && u8[6] === 0x1A && u8[7] === 0x0A) {
      const out = new Uint8Array(u8);
      let off = 8;
      let hasActl = false;
      let numFrames = 0;
      let fctlFrames = 0;
      let totalMs = 0;
      while (off + 12 <= out.length) {
        const len = ((out[off] << 24) | (out[off + 1] << 16) | (out[off + 2] << 8) | out[off + 3]) >>> 0;
        const t0 = out[off + 4], t1 = out[off + 5], t2 = out[off + 6], t3 = out[off + 7];
        const dataOff = off + 8;
        const crcOff = dataOff + len;
        if (crcOff + 4 > out.length) break;
        if (t0 === 0x61 && t1 === 0x63 && t2 === 0x54 && t3 === 0x4C && len >= 8) {
          numFrames = ((out[dataOff] << 24) | (out[dataOff + 1] << 16) | (out[dataOff + 2] << 8) | out[dataOff + 3]) >>> 0;
          if (numFrames > 1) {
            out[dataOff + 4] = 0;
            out[dataOff + 5] = 0;
            out[dataOff + 6] = 0;
            out[dataOff + 7] = 1;
            const crc = mgyCrc32(out, off + 4, 4 + len);
            out[crcOff] = (crc >>> 24) & 0xFF;
            out[crcOff + 1] = (crc >>> 16) & 0xFF;
            out[crcOff + 2] = (crc >>> 8) & 0xFF;
            out[crcOff + 3] = crc & 0xFF;
            hasActl = true;
          }
        } else if (t0 === 0x66 && t1 === 0x63 && t2 === 0x54 && t3 === 0x4C && len >= 24) {
          const delayNum = (out[dataOff + 20] << 8) | out[dataOff + 21];
          const delayDen = ((out[dataOff + 22] << 8) | out[dataOff + 23]) || 100;
          const ms = (delayNum * 1000) / delayDen;
          totalMs += ms < 11 ? 100 : ms;
          fctlFrames += 1;
        } else if (t0 === 0x49 && t1 === 0x45 && t2 === 0x4E && t3 === 0x44) {
          break;
        }
        off = crcOff + 4;
      }
      if (!hasActl) return null;
      return { bytes: out, durationMs: Math.round(totalMs), frames: Math.max(numFrames, fctlFrames), mime: "image/png" };
    }
    return null;
  }

  function parseSvgClockMs(raw) {
    if (!raw || typeof raw !== "string") return 0;
    const s = raw.trim().toLowerCase();
    if (!s || s === "indefinite" || s === "media") return 0;
    const parts = s.split(";").map((p) => p.trim()).filter(Boolean);
    let maxMs = 0;
    for (let i = 0; i < parts.length; i++) {
      const v = parts[i];
      let ms = 0;
      let m;
      if ((m = /^(-?\d+(?:\.\d+)?)ms$/.exec(v))) ms = parseFloat(m[1]);
      else if ((m = /^(-?\d+(?:\.\d+)?)s$/.exec(v))) ms = parseFloat(m[1]) * 1000;
      else if ((m = /^(-?\d+(?:\.\d+)?)min$/.exec(v))) ms = parseFloat(m[1]) * 60000;
      else if ((m = /^(-?\d+(?:\.\d+)?)h$/.exec(v))) ms = parseFloat(m[1]) * 3600000;
      else if ((m = /^(\d+):(\d{2})(?::(\d{2}(?:\.\d+)?))?$/.exec(v))) {
        ms = m[3] !== undefined
          ? (parseInt(m[1], 10) * 3600 + parseInt(m[2], 10) * 60 + parseFloat(m[3])) * 1000
          : (parseInt(m[1], 10) * 60 + parseFloat(m[2])) * 1000;
      } else if ((m = /^(\d+(?:\.\d+)?)$/.exec(v))) {
        ms = parseFloat(m[1]) * 1000;
      }
      if (Number.isFinite(ms) && ms > maxMs) maxMs = ms;
    }
    return maxMs;
  }

  function rewriteCssAnimationDecls(cssText) {
    if (!cssText || typeof cssText !== "string") return { css: cssText || "", animated: false, maxEndMs: 0 };
    let animated = false;
    let maxEndMs = 0;
    const stripped = cssText.replace(/\/\*[\s\S]*?\*\//g, "");

    // Collect animation-duration / animation-delay hints for longhand declarations
    let longDurMs = 0;
    let longDelayMs = 0;
    stripped.replace(/(?:^|[;{\s])(?:-webkit-)?animation-duration\s*:\s*([^;}{]+)/gi, (_, val) => {
      val.split(",").forEach((part) => {
        const ms = parseSvgClockMs(part.trim());
        if (ms > longDurMs) longDurMs = ms;
      });
      return "";
    });
    stripped.replace(/(?:^|[;{\s])(?:-webkit-)?animation-delay\s*:\s*([^;}{]+)/gi, (_, val) => {
      val.split(",").forEach((part) => {
        const ms = parseSvgClockMs(part.trim());
        if (ms > longDelayMs) longDelayMs = ms;
      });
      return "";
    });

    // Check active animation-name (non-none)
    stripped.replace(/(?:^|[;{\s])(?:-webkit-)?animation-name\s*:\s*([^;}{]+)/gi, (_, val) => {
      const active = val.split(",").some((p) => {
        const k = p.replace(/!important/gi, "").trim().toLowerCase();
        return k && k !== "none" && k !== "initial" && k !== "inherit" && k !== "unset";
      });
      if (active) {
        animated = true;
        if (longDurMs > 0) maxEndMs = Math.max(maxEndMs, longDurMs + Math.max(0, longDelayMs));
      }
      return "";
    });

    // Rewrite shorthand `animation:` and `-webkit-animation:`
    let out = cssText.replace(/((?:^|[;{\s])(?:-webkit-)?animation\s*:\s*)([^;}{]+)/gi, (full, prefix, rawVal) => {
      const impMatch = /\s*!important\s*$/i.exec(rawVal);
      const impSuffix = impMatch ? impMatch[0] : "";
      const body = impMatch ? rawVal.slice(0, impMatch.index) : rawVal;
      const items = [];
      let cur = "";
      let depth = 0;
      for (let i = 0; i < body.length; i++) {
        const ch = body[i];
        if (ch === "(") depth += 1;
        else if (ch === ")" && depth > 0) depth -= 1;
        if (ch === "," && depth === 0) {
          items.push(cur);
          cur = "";
        } else {
          cur += ch;
        }
      }
      items.push(cur);

      const nextItems = items.map((item) => {
        const trimmed = item.trim();
        if (!trimmed) return item;
        const lowerTrim = trimmed.toLowerCase();
        if (lowerTrim === "none" || lowerTrim === "initial" || lowerTrim === "inherit" || lowerTrim === "unset") {
          return item;
        }
        animated = true;
        // Mask parenthesized expressions (e.g. cubic-bezier(...), steps(...)) before tokenizing
        const parens = [];
        const masked = trimmed.replace(/\([^()]*\)/g, (m) => {
          const idx = parens.length;
          parens.push(m);
          return `\u0000P${idx}\u0000`;
        });
        const tokens = masked.split(/\s+/);
        let timeIdx = 0;
        let durMs = 0;
        let delayMs = 0;
        let rewrote = false;
        let hasFill = false;
        const nextTokens = tokens.map((tok) => {
          const lt = tok.toLowerCase();
          if (lt === "forwards" || lt === "both") hasFill = true;
          if (/^-?\d+(?:\.\d+)?(?:ms|s)$/.test(lt)) {
            const ms = parseSvgClockMs(lt);
            if (timeIdx === 0) durMs = ms;
            else if (timeIdx === 1) delayMs = ms;
            timeIdx += 1;
            return tok;
          }
          if (lt === "infinite") {
            rewrote = true;
            return "1";
          }
          if (/^\d+(?:\.\d+)?$/.test(lt) && parseFloat(lt) > 1) {
            rewrote = true;
            return "1";
          }
          return tok;
        });
        if (durMs > 0) maxEndMs = Math.max(maxEndMs, durMs + Math.max(0, delayMs));
        if (rewrote && !hasFill) nextTokens.push("forwards");
        const restored = nextTokens.join(" ").replace(/\u0000P(\d+)\u0000/g, (_, idx) => parens[Number(idx)] || "");
        return restored;
      });
      return prefix + nextItems.join(", ") + impSuffix;
    });

    // Rewrite longhand `animation-iteration-count:`
    out = out.replace(/((?:^|[;{\s])(?:-webkit-)?animation-iteration-count\s*:\s*)([^;}{]+)/gi, (full, prefix, rawVal) => {
      const impMatch = /\s*!important\s*$/i.exec(rawVal);
      const impSuffix = impMatch ? impMatch[0] : "";
      const body = impMatch ? rawVal.slice(0, impMatch.index) : rawVal;
      let changed = false;
      const parts = body.split(",").map((p) => {
        const t = p.trim();
        const lt = t.toLowerCase();
        if (lt === "infinite" || (/^\d+(?:\.\d+)?$/.test(lt) && parseFloat(lt) > 1)) {
          changed = true;
          return "1";
        }
        return t;
      });
      if (!changed) return full;
      const fillProp = prefix.toLowerCase().includes("-webkit-") ? "-webkit-animation-fill-mode" : "animation-fill-mode";
      return `${prefix}${parts.join(", ")}${impSuffix}; ${fillProp}: forwards${impSuffix}`;
    });

    return { css: out, animated: animated, maxEndMs: Math.round(maxEndMs) };
  }

  function analyzeAndRewriteAnimatedSvg(svgText) {
    if (!svgText || typeof svgText !== "string") return { animated: false, svg: svgText || "", durationMs: 0 };
    if (!/<svg\b/i.test(svgText)) return { animated: false, svg: svgText, durationMs: 0 };

    // Protect XML comments so commented-out animations are ignored
    const comments = [];
    let work = svgText.replace(/<!--[\s\S]*?-->/g, (m) => {
      const idx = comments.length;
      comments.push(m);
      return `\u0000C${idx}\u0000`;
    });

    let animated = false;
    let maxEndMs = 0;

    // 1. SMIL animation elements (<animate>, <animateTransform>, <animateMotion>, <animateColor>, <set>)
    work = work.replace(/<((?:[a-z0-9_-]+:)?(?:animate|animateTransform|animateMotion|animateColor|set))\b([^>]*?)(\/?)>/gi, (full, tag, attrs, selfClose) => {
      animated = true;
      let durMs = 0;
      let beginMs = 0;
      const durMatch = /\bdur\s*=\s*(["'])([^"']*)\1/i.exec(attrs);
      if (durMatch) durMs = parseSvgClockMs(durMatch[2]);
      const beginMatch = /\bbegin\s*=\s*(["'])([^"']*)\1/i.exec(attrs);
      if (beginMatch) beginMs = parseSvgClockMs(beginMatch[2]);
      if (durMs > 0) maxEndMs = Math.max(maxEndMs, Math.max(0, beginMs) + durMs);

      let nextAttrs = attrs;
      let rewroteRepeat = false;
      nextAttrs = nextAttrs.replace(/(\brepeatCount\s*=\s*)(["'])([^"']*)\2/gi, (m, p, q, v) => {
        const lv = v.trim().toLowerCase();
        if (lv === "indefinite" || (/^\d+(?:\.\d+)?$/.test(lv) && parseFloat(lv) > 1)) {
          rewroteRepeat = true;
          return `${p}${q}1${q}`;
        }
        return m;
      });
      nextAttrs = nextAttrs.replace(/\s+\brepeatDur\s*=\s*(["'])indefinite\1/gi, () => {
        rewroteRepeat = true;
        return "";
      });
      if (rewroteRepeat) {
        if (/\bfill\s*=\s*(["'])remove\1/i.test(nextAttrs)) {
          nextAttrs = nextAttrs.replace(/\bfill\s*=\s*(["'])remove\1/i, 'fill="freeze"');
        } else if (!/\bfill\s*=/i.test(nextAttrs)) {
          nextAttrs += ' fill="freeze"';
        }
      }
      return `<${tag}${nextAttrs}${selfClose}>`;
    });

    // 2. CSS <style> blocks inside SVG
    work = work.replace(/(<style\b[^>]*>)([\s\S]*?)(<\/style>)/gi, (full, openTag, cssBody, closeTag) => {
      const cdataMatch = /^(\s*<!\[CDATA\[)([\s\S]*?)(\]\]>\s*)$/.exec(cssBody);
      const rawCss = cdataMatch ? cdataMatch[2] : cssBody;
      const res = rewriteCssAnimationDecls(rawCss);
      if (res.animated) animated = true;
      if (res.maxEndMs > maxEndMs) maxEndMs = res.maxEndMs;
      const nextBody = cdataMatch ? `${cdataMatch[1]}${res.css}${cdataMatch[3]}` : res.css;
      return openTag + nextBody + closeTag;
    });

    // 3. Inline style="..." attributes
    work = work.replace(/(\bstyle\s*=\s*)(["'])([^"']*)\2/gi, (full, prefix, q, styleVal) => {
      if (!/animation/i.test(styleVal)) return full;
      const res = rewriteCssAnimationDecls(styleVal);
      if (res.animated) animated = true;
      if (res.maxEndMs > maxEndMs) maxEndMs = res.maxEndMs;
      return `${prefix}${q}${res.css}${q}`;
    });

    const restored = work.replace(/\u0000C(\d+)\u0000/g, (_, idx) => comments[Number(idx)] || "");
    return { animated: animated, svg: restored, durationMs: Math.round(maxEndMs) };
  }

  function isSameOriginOrLocalImageUrl(src) {
    if (!src || typeof src !== "string") return false;
    if (src.startsWith("blob:") || src.startsWith("data:")) return true;
    try {
      const u = new URL(src, location.href);
      if (u.origin !== location.origin) return false;
      const uriParam = u.searchParams.get("uri") || "";
      if (uriParam && STATIC_EXT_RE.test(uriParam)) return false;
      if (!uriParam && STATIC_EXT_RE.test(u.pathname)) return false;
      return true;
    } catch (_) {
      return false;
    }
  }

  function isLikelySvgUrl(src) {
    if (!src || typeof src !== "string") return false;
    if (src.startsWith("data:image/svg")) return true;
    try {
      const u = new URL(src, location.href);
      const uriParam = u.searchParams.get("uri") || "";
      if (uriParam && SVG_EXT_RE.test(uriParam)) return true;
      if (!uriParam && SVG_EXT_RE.test(u.pathname)) return true;
    } catch (_) {}
    return false;
  }

  function looksLikeSvgBytes(u8) {
    if (!u8 || u8.length < 4) return false;
    const limit = Math.min(u8.length, 512);
    let str = "";
    for (let i = 0; i < limit; i++) str += String.fromCharCode(u8[i]);
    const trimmed = str.replace(/^\uFEFF/, "").trimStart().toLowerCase();
    return trimmed.startsWith("<svg") || (trimmed.startsWith("<?xml") && trimmed.includes("<svg"));
  }

  async function detectAnimatedMediaUrl(src) {
    if (animDetectCache.has(src)) return animDetectCache.get(src);
    if (!isSameOriginOrLocalImageUrl(src)) {
      const neg = { animated: false, kind: "static", durationMs: 0, playOnceBlob: null };
      animDetectCache.set(src, neg);
      return neg;
    }
    if (animDetectCache.size > 64) {
      const firstKey = animDetectCache.keys().next().value;
      if (firstKey !== undefined) animDetectCache.delete(firstKey);
    }
    const p = (async () => {
      const neg = { animated: false, kind: "static", durationMs: 0, playOnceBlob: null };
      try {
        const isLocal = src.startsWith("blob:") || src.startsWith("data:");
        const likelySvg = isLikelySvgUrl(src);
        const probeRes = await fetch(src, (isLocal || likelySvg) ? {} : { headers: { Range: "bytes=0-131071" }, credentials: "same-origin" });
        if (!probeRes || (!probeRes.ok && probeRes.status !== 206)) return neg;
        const ct = String(probeRes.headers.get("content-type") || "").toLowerCase();
        const clHeader = Number(probeRes.headers.get("content-length") || 0);
        const crHeader = String(probeRes.headers.get("content-range") || "");
        let totalSize = clHeader;
        const crMatch = /\/(\d+)$/.exec(crHeader);
        if (crMatch) totalSize = Number(crMatch[1]) || totalSize;

        if (likelySvg || ct.includes("svg")) {
          if (totalSize > MAX_SVG_INSPECT_BYTES) return neg;
          const svgText = await probeRes.text();
          if (svgText.length > MAX_SVG_INSPECT_BYTES) return neg;
          const res = analyzeAndRewriteAnimatedSvg(svgText);
          if (!res.animated) return neg;
          const blob = new Blob([res.svg], { type: "image/svg+xml;charset=utf-8" });
          return { animated: true, kind: "svg", durationMs: res.durationMs, playOnceBlob: blob };
        }

        const buf = await probeRes.arrayBuffer();
        const u8 = new Uint8Array(buf);
        if (looksLikeSvgBytes(u8)) {
          if (u8.byteLength > MAX_SVG_INSPECT_BYTES) return neg;
          const svgText = new TextDecoder("utf-8").decode(u8);
          const res = analyzeAndRewriteAnimatedSvg(svgText);
          if (!res.animated) return neg;
          const blob = new Blob([res.svg], { type: "image/svg+xml;charset=utf-8" });
          return { animated: true, kind: "svg", durationMs: res.durationMs, playOnceBlob: blob };
        }

        if (ct && !ct.includes("gif") && !ct.includes("webp") && !ct.includes("png") && !ct.includes("octet-stream")) {
          return neg;
        }
        const truncated = probeRes.status === 206 || buf.byteLength >= 131072;
        if (!isAnimatedImageBytes(u8, truncated)) return neg;

        // Fetch full bytes (within memory cap) to rewrite into a strict single-play Blob
        let fullU8 = u8;
        if (truncated) {
          if (totalSize > MAX_ANIM_REWRITE_BYTES) {
            return { animated: true, kind: "raster", durationMs: 0, playOnceBlob: null };
          }
          const fullRes = await fetch(src, { credentials: "same-origin" });
          if (!fullRes || !fullRes.ok) {
            return { animated: true, kind: "raster", durationMs: 0, playOnceBlob: null };
          }
          const fullBuf = await fullRes.arrayBuffer();
          if (fullBuf.byteLength > MAX_ANIM_REWRITE_BYTES) {
            return { animated: true, kind: "raster", durationMs: 0, playOnceBlob: null };
          }
          fullU8 = new Uint8Array(fullBuf);
        }
        const rewritten = rewriteAnimatedImageBytesSinglePlay(fullU8);
        if (!rewritten) {
          return { animated: true, kind: "raster", durationMs: 0, playOnceBlob: null };
        }
        const blob = new Blob([rewritten.bytes], { type: rewritten.mime });
        return { animated: true, kind: "raster", durationMs: rewritten.durationMs, playOnceBlob: blob };
      } catch (_) {
        return neg;
      }
    })();
    animDetectCache.set(src, p);
    const result = await p;
    animDetectCache.set(src, result);
    return result;
  }

  function resolveImgTargetSrc(img) {
    if (!img) return "";
    const attrSrc = img.getAttribute("src") || "";
    if (!img.hasAttribute("srcset") && attrSrc) return img.src || attrSrc;
    return img.currentSrc || attrSrc || "";
  }

  function clearAnimDoneTimer(st) {
    if (st && st.doneTimer) {
      clearTimeout(st.doneTimer);
      st.doneTimer = 0;
    }
  }

  function revokeAnimPlayUrl(st) {
    if (st && st.activePlayUrl) {
      try { URL.revokeObjectURL(st.activePlayUrl); } catch (_) {}
      st.activePlayUrl = "";
    }
  }

  function teardownAnimImgState(img) {
    const st = animImgStates.get(img);
    if (!st) return;
    clearAnimDoneTimer(st);
    animImgStates.delete(img);
    trackedAnimImgs.delete(img);
    if (img.dataset && img.dataset.mgyAnimLoadBound) {
      delete img.dataset.mgyAnimLoadBound;
    }
    if (st.onLoad) {
      try { img.removeEventListener("load", st.onLoad); } catch (_) {}
    }
    if (st.btn && st.btn.parentNode) st.btn.remove();
    if (st.host && st.patchedHostPos) {
      st.host.style.position = st.prevHostPos || "";
    }
    revokeAnimPlayUrl(st);
    if (st.posterUrl) {
      try { URL.revokeObjectURL(st.posterUrl); } catch (_) {}
    }
  }

  function updateAnimToggleButton(st) {
    if (!st || !st.btn) return;
    const playing = !!st.playing;
    st.btn.classList.toggle("is-playing", playing);
    st.btn.classList.toggle("is-paused", !playing);
    const label = playing ? T.pauseAnim : T.playAnim;
    st.btn.setAttribute("aria-label", label);
    st.btn.setAttribute("data-mgy-tip", label);
    st.btn.setAttribute("aria-pressed", playing ? "true" : "false");
    st.btn.innerHTML = playing ? `${ICONS.pause}<span>${esc(label)}</span>` : ICONS.play;
  }

  function isKnownAnimImgSrc(st, src) {
    if (!st || !src) return false;
    return src === st.posterUrl || src === st.origSrc || (st.activePlayUrl && src === st.activePlayUrl);
  }

  function setAnimImgPlaying(img, st, nextPlaying) {
    if (!img || !st || !st.posterUrl || !st.origSrc) return;
    const want = !!nextPlaying;
    clearAnimDoneTimer(st);
    if (!want) {
      if (!st.playing && resolveImgTargetSrc(img) === st.posterUrl) return;
      st.playing = false;
      img.src = st.posterUrl;
      revokeAnimPlayUrl(st);
      updateAnimToggleButton(st);
      return;
    }
    st.playing = true;
    updateAnimToggleButton(st);
    if (st.playOnceBlob) {
      const prevUrl = st.activePlayUrl;
      const freshUrl = URL.createObjectURL(st.playOnceBlob);
      st.activePlayUrl = freshUrl;
      img.src = freshUrl;
      if (prevUrl) {
        setTimeout(() => { try { URL.revokeObjectURL(prevUrl); } catch (_) {} }, 1000);
      }
      if (st.durationMs > 0) {
        const clampedMs = Math.min(120000, Math.max(200, st.durationMs + 120));
        st.doneTimer = setTimeout(() => {
          if (animImgStates.get(img) !== st || !st.playing) return;
          st.doneTimer = 0;
          st.playing = false;
          // Hold final frame rendered by single-play Blob; next click creates fresh URL to replay
          updateAnimToggleButton(st);
        }, clampedMs);
      }
    } else {
      // Fallback for oversized (>16MB) animated images: bounce through poster to restart from frame 0
      if (resolveImgTargetSrc(img) === st.origSrc) {
        img.src = st.posterUrl;
        requestAnimationFrame(() => {
          if (animImgStates.get(img) === st && st.playing) img.src = st.origSrc;
        });
      } else {
        img.src = st.origSrc;
      }
      if (st.durationMs > 0) {
        const clampedMs = Math.min(120000, Math.max(200, st.durationMs + 80));
        st.doneTimer = setTimeout(() => {
          if (animImgStates.get(img) !== st || !st.playing) return;
          st.doneTimer = 0;
          setAnimImgPlaying(img, st, false);
        }, clampedMs);
      }
    }
  }

  function captureFirstFramePoster(img) {
    return new Promise((resolve) => {
      try {
        const nw = Math.max(img.naturalWidth || 0, Math.round(img.clientWidth || 0));
        const nh = Math.max(img.naturalHeight || 0, Math.round(img.clientHeight || 0));
        if (nw < 48 || nh < 48) { resolve(""); return; }
        const maxSide = 2048;
        const scale = Math.max(nw, nh) > maxSide ? (maxSide / Math.max(nw, nh)) : 1;
        const canvas = document.createElement("canvas");
        canvas.width = Math.max(1, Math.round(nw * scale));
        canvas.height = Math.max(1, Math.round(nh * scale));
        const ctx = canvas.getContext("2d");
        if (!ctx) { resolve(""); return; }
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        canvas.toBlob((blob) => {
          resolve(blob ? URL.createObjectURL(blob) : "");
        }, "image/png");
      } catch (_) {
        resolve("");
      }
    });
  }

  function resolveAnimButtonHost(el) {
    if (!el) return null;
    if (el.matches && el.matches('[data-testid="media-modal-image"]')) {
      return el.closest('[data-testid="media-modal-stage"]') || el.parentElement;
    }
    const card = el.closest && el.closest('[data-testid="media-card-frame"]');
    if (card) return card;
    return el.parentElement;
  }

  function inspectCandidateAnimImage(img) {
    if (!img || !img.isConnected) return;
    if (img.closest && img.closest('[data-mgy-ai-ui="1"]')) return;
    const curSrc = resolveImgTargetSrc(img);
    if (!curSrc) return;

    const existing = animImgStates.get(img);
    if (existing) {
      if (isKnownAnimImgSrc(existing, curSrc)) return;
      teardownAnimImgState(img);
    }

    if (!img.complete) {
      if (img.dataset.mgyAnimLoadBound !== curSrc) {
        img.dataset.mgyAnimLoadBound = curSrc;
        img.addEventListener("load", () => {
          if (img.dataset && img.dataset.mgyAnimLoadBound === curSrc) {
            delete img.dataset.mgyAnimLoadBound;
          }
          inspectCandidateAnimImage(img);
        }, { once: true });
      }
      return;
    }
    if (img.dataset && img.dataset.mgyAnimLoadBound) {
      delete img.dataset.mgyAnimLoadBound;
    }
    const effW = Math.max(img.naturalWidth || 0, Math.round(img.clientWidth || 0));
    const effH = Math.max(img.naturalHeight || 0, Math.round(img.clientHeight || 0));
    if (effW < 48 || effH < 48) return;
    if (!isSameOriginOrLocalImageUrl(curSrc)) return;

    const st = {
      origSrc: curSrc,
      posterUrl: "",
      playOnceBlob: null,
      activePlayUrl: "",
      durationMs: 0,
      doneTimer: 0,
      playing: false,
      pending: true,
      btn: null,
      host: null,
      patchedHostPos: false,
      prevHostPos: "",
      onLoad: null
    };
    st.onLoad = () => {
      if (animImgStates.get(img) !== st) return;
      const nowSrc = resolveImgTargetSrc(img);
      if (nowSrc && !isKnownAnimImgSrc(st, nowSrc)) {
        teardownAnimImgState(img);
        inspectCandidateAnimImage(img);
      }
    };
    img.addEventListener("load", st.onLoad);
    animImgStates.set(img, st);
    trackedAnimImgs.add(img);

    detectAnimatedMediaUrl(curSrc).then(async (info) => {
      if (animImgStates.get(img) !== st || !img.isConnected || resolveImgTargetSrc(img) !== st.origSrc) return;
      if (!info || !info.animated) {
        st.pending = false;
        return;
      }
      st.playOnceBlob = info.playOnceBlob || null;
      st.durationMs = Number(info.durationMs) || 0;
      const posterUrl = await captureFirstFramePoster(img);
      if (animImgStates.get(img) !== st || !img.isConnected || resolveImgTargetSrc(img) !== st.origSrc || !img.complete) {
        if (posterUrl) { try { URL.revokeObjectURL(posterUrl); } catch (_) {} }
        return;
      }
      if (!posterUrl) {
        st.pending = false;
        return;
      }
      const host = resolveAnimButtonHost(img);
      if (!host) {
        try { URL.revokeObjectURL(posterUrl); } catch (_) {}
        st.pending = false;
        return;
      }
      st.posterUrl = posterUrl;
      st.pending = false;
      st.host = host;
      try {
        const cs = window.getComputedStyle(host);
        if (cs && cs.position === "static") {
          st.prevHostPos = host.style.position || "";
          host.style.position = "relative";
          st.patchedHostPos = true;
        }
      } catch (_) {}

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "mgy-anim-toggle-btn is-paused";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.setAttribute("data-testid", "mgy-anim-play-toggle");
      btn.addEventListener("pointerdown", (ev) => ev.stopPropagation());
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        hideGlobalTooltip();
        const liveSrc = resolveImgTargetSrc(img);
        if (!isKnownAnimImgSrc(st, liveSrc)) {
          teardownAnimImgState(img);
          inspectCandidateAnimImage(img);
          return;
        }
        setAnimImgPlaying(img, st, !st.playing);
      });
      st.btn = btn;
      updateAnimToggleButton(st);
      host.appendChild(btn);
      img.src = posterUrl;
    });
  }

  function teardownInlineSvgState(svg) {
    const st = inlineSvgStates.get(svg);
    if (!st) return;
    clearAnimDoneTimer(st);
    inlineSvgStates.delete(svg);
    trackedInlineSvgs.delete(svg);
    if (st.btn && st.btn.parentNode) st.btn.remove();
    if (st.host && st.patchedHostPos) {
      st.host.style.position = st.prevHostPos || "";
    }
    svg.classList.remove("mgy-svg-inline-paused");
  }

  function setInlineSvgPlaying(svg, st, nextPlaying) {
    if (!svg || !st) return;
    clearAnimDoneTimer(st);
    const want = !!nextPlaying;
    st.playing = want;
    if (!want) {
      svg.classList.add("mgy-svg-inline-paused");
      try {
        if (typeof svg.pauseAnimations === "function") svg.pauseAnimations();
      } catch (_) {}
      updateAnimToggleButton(st);
      return;
    }
    svg.classList.remove("mgy-svg-inline-paused");
    try {
      if (typeof svg.setCurrentTime === "function") svg.setCurrentTime(0);
      if (typeof svg.unpauseAnimations === "function") svg.unpauseAnimations();
    } catch (_) {}
    try {
      if (typeof svg.getAnimations === "function") {
        const anims = svg.getAnimations({ subtree: true });
        for (let i = 0; i < anims.length; i++) {
          anims[i].currentTime = 0;
          anims[i].play();
        }
      }
    } catch (_) {}
    updateAnimToggleButton(st);
    if (st.durationMs > 0) {
      const clampedMs = Math.min(120000, Math.max(200, st.durationMs + 120));
      st.doneTimer = setTimeout(() => {
        if (inlineSvgStates.get(svg) !== st || !st.playing) return;
        st.doneTimer = 0;
        st.playing = false;
        updateAnimToggleButton(st);
      }, clampedMs);
    }
  }

  function inspectCandidateInlineSvg(svg) {
    if (!svg || !svg.isConnected || inlineSvgStates.has(svg)) return;
    if (svg.closest && svg.closest('[data-mgy-ai-ui="1"], button, a, .mermaid')) return;
    if (svg.parentElement && svg.parentElement.closest && svg.parentElement.closest("svg")) return;
    let rect;
    try { rect = svg.getBoundingClientRect(); } catch (_) { return; }
    if (!rect || rect.width < 48 || rect.height < 48) return;

    const smilEls = svg.querySelectorAll("animate, animateTransform, animateMotion, animateColor, set");
    const styleEls = svg.querySelectorAll("style");
    const styledEls = svg.querySelectorAll("[style]");
    let hasAnim = smilEls.length > 0;
    let maxEndMs = 0;

    for (let i = 0; i < smilEls.length; i++) {
      const el = smilEls[i];
      const durMs = parseSvgClockMs(el.getAttribute("dur") || "");
      const beginMs = parseSvgClockMs(el.getAttribute("begin") || "");
      if (durMs > 0) maxEndMs = Math.max(maxEndMs, Math.max(0, beginMs) + durMs);
      const rc = String(el.getAttribute("repeatCount") || "").trim().toLowerCase();
      let rewrote = false;
      if (rc === "indefinite" || (/^\d+(?:\.\d+)?$/.test(rc) && parseFloat(rc) > 1)) {
        el.setAttribute("repeatCount", "1");
        rewrote = true;
      }
      if (String(el.getAttribute("repeatDur") || "").trim().toLowerCase() === "indefinite") {
        el.removeAttribute("repeatDur");
        rewrote = true;
      }
      if (rewrote) {
        const curFill = String(el.getAttribute("fill") || "").trim().toLowerCase();
        if (!curFill || curFill === "remove") el.setAttribute("fill", "freeze");
      }
    }

    for (let i = 0; i < styleEls.length; i++) {
      const sEl = styleEls[i];
      const res = rewriteCssAnimationDecls(sEl.textContent || "");
      if (res.animated) {
        hasAnim = true;
        if (res.css !== sEl.textContent) sEl.textContent = res.css;
        if (res.maxEndMs > maxEndMs) maxEndMs = res.maxEndMs;
      }
    }
    for (let i = 0; i < styledEls.length; i++) {
      const sAttr = styledEls[i].getAttribute("style") || "";
      if (!/animation/i.test(sAttr)) continue;
      const res = rewriteCssAnimationDecls(sAttr);
      if (res.animated) {
        hasAnim = true;
        if (res.css !== sAttr) styledEls[i].setAttribute("style", res.css);
        if (res.maxEndMs > maxEndMs) maxEndMs = res.maxEndMs;
      }
    }

    if (!hasAnim) {
      inlineSvgStates.set(svg, { static: true });
      return;
    }

    const host = resolveAnimButtonHost(svg);
    if (!host) return;
    const st = { playing: false, durationMs: maxEndMs, doneTimer: 0, btn: null, host: host, patchedHostPos: false, prevHostPos: "" };
    try {
      const cs = window.getComputedStyle(host);
      if (cs && cs.position === "static") {
        st.prevHostPos = host.style.position || "";
        host.style.position = "relative";
        st.patchedHostPos = true;
      }
    } catch (_) {}

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "mgy-anim-toggle-btn is-paused";
    btn.setAttribute("data-mgy-ai-ui", "1");
    btn.setAttribute("data-testid", "mgy-anim-play-toggle");
    btn.addEventListener("pointerdown", (ev) => ev.stopPropagation());
    btn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      hideGlobalTooltip();
      setInlineSvgPlaying(svg, st, !st.playing);
    });
    st.btn = btn;
    inlineSvgStates.set(svg, st);
    trackedInlineSvgs.add(svg);
    updateAnimToggleButton(st);
    host.appendChild(btn);
    svg.classList.add("mgy-svg-inline-paused");
    try {
      if (typeof svg.pauseAnimations === "function") {
        svg.pauseAnimations();
        if (typeof svg.setCurrentTime === "function") svg.setCurrentTime(0);
      }
    } catch (_) {}
  }

  function syncAnimatedImagePreviews() {
    syncInteractiveMediaSinglePlay();
    for (const img of Array.from(trackedAnimImgs)) {
      const st = animImgStates.get(img);
      if (!st || !img.isConnected) {
        teardownAnimImgState(img);
        continue;
      }
      const curSrc = resolveImgTargetSrc(img);
      if (curSrc && !isKnownAnimImgSrc(st, curSrc)) {
        teardownAnimImgState(img);
        inspectCandidateAnimImage(img);
        continue;
      }
      if (st.playing && img.offsetParent === null) {
        try {
          if (window.getComputedStyle(img).position !== "fixed") {
            setAnimImgPlaying(img, st, false);
          }
        } catch (_) {}
      }
    }
    for (const svg of Array.from(trackedInlineSvgs)) {
      const st = inlineSvgStates.get(svg);
      if (!st || !svg.isConnected) {
        teardownInlineSvgState(svg);
        continue;
      }
      if (st.playing && svg.offsetParent === null) {
        try {
          if (window.getComputedStyle(svg).position !== "fixed") {
            setInlineSvgPlaying(svg, st, false);
          }
        } catch (_) {}
      }
    }
    const imgs = document.querySelectorAll(ANIM_IMG_SELECTOR);
    for (let i = 0; i < imgs.length; i++) {
      inspectCandidateAnimImage(imgs[i]);
    }
    const svgs = document.querySelectorAll(ANIM_INLINE_SVG_SELECTOR);
    for (let i = 0; i < svgs.length; i++) {
      inspectCandidateInlineSvg(svgs[i]);
    }
  }

  // ---- Image Viewer Top-Bar Preview Button (Unified MediaModal Lightbox) ----

  const imgPreviewBtnState = new WeakMap();
  const NON_IMAGE_VIEW_SELECTOR = '[data-markdown-root], [data-print-root], .monaco-editor, video, audio, iframe';
  let builtinMediaLightboxState = null;

  function isImgViewerElementVisible(el) {
    if (!el || !el.isConnected) return false;
    if (el.closest && el.closest('[hidden], [aria-hidden="true"]')) return false;
    let cur = el;
    while (cur && cur.nodeType === 1 && cur !== document.documentElement) {
      if (cur.hidden) return false;
      const st = cur.style;
      if (st && (st.display === "none" || st.visibility === "hidden")) return false;
      cur = cur.parentElement;
    }
    if (typeof el.offsetParent !== "undefined" && el.offsetParent === null) {
      if (typeof window.getComputedStyle === "function") {
        const cs = window.getComputedStyle(el);
        if (cs && cs.position === "fixed") return true;
        if (cs && (cs.display === "none" || cs.visibility === "hidden")) return false;
      }
      if (typeof el.getBoundingClientRect === "function") {
        const rc = el.getBoundingClientRect();
        if (rc && rc.width > 0 && rc.height > 0) return true;
      }
      return false;
    }
    return true;
  }

  function serializeSvgForPreview(svg) {
    if (!svg) return "";
    let markup = "";
    try {
      if (typeof XMLSerializer !== "undefined") {
        const clone = typeof svg.cloneNode === "function" ? svg.cloneNode(true) : svg;
        if (clone && clone.classList && typeof clone.classList.remove === "function") {
          clone.classList.remove("mgy-svg-inline-paused");
        }
        if (clone && clone.getAttribute && !clone.getAttribute("xmlns")) {
          clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
        }
        markup = new XMLSerializer().serializeToString(clone);
      }
    } catch (_) {}
    if (!markup && typeof svg.outerHTML === "string" && svg.outerHTML) {
      markup = svg.outerHTML.replace(/\bmgy-svg-inline-paused\b/g, "");
      if (!/\bxmlns\s*=/.test(markup)) {
        markup = markup.replace(/^<svg\b/i, '<svg xmlns="http://www.w3.org/2000/svg"');
      }
    }
    if (!markup) return "";
    return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(markup);
  }

  function resolveImageViewerSrc(mediaEl) {
    if (!mediaEl) return "";
    const tag = String(mediaEl.tagName || "").toLowerCase();
    if (tag === "svg") {
      return serializeSvgForPreview(mediaEl);
    }
    const animState = animImgStates.get(mediaEl);
    if (animState && typeof animState.origSrc === "string" && animState.origSrc) {
      return animState.origSrc;
    }
    const resolved = resolveImgTargetSrc(mediaEl);
    if (resolved) return resolved;
    return mediaEl.currentSrc || mediaEl.src || (mediaEl.getAttribute && mediaEl.getAttribute("src")) || "";
  }

  function findPrimaryImageInViewer(view) {
    if (!view || !view.querySelectorAll) return null;
    const imgs = view.querySelectorAll("img");
    let best = null;
    let bestArea = -1;
    for (let i = 0; i < imgs.length; i++) {
      const img = imgs[i];
      if (!isImgViewerElementVisible(img)) continue;
      if (img.closest && img.closest('[data-mgy-ai-ui="1"], [data-testid="artifact-editor-header"], button, [role="button"]')) {
        continue;
      }
      const natW = Number(img.naturalWidth) || 0;
      const natH = Number(img.naturalHeight) || 0;
      if (natW > 0 && natH > 0 && natW <= 32 && natH <= 32) continue;
      const attrW = Number(img.getAttribute("width")) || 0;
      const attrH = Number(img.getAttribute("height")) || 0;
      if (attrW > 0 && attrH > 0 && attrW <= 32 && attrH <= 32) continue;
      const src = resolveImageViewerSrc(img);
      if (!src) continue;
      let area = natW * natH;
      if (area <= 0 && typeof img.getBoundingClientRect === "function") {
        const rc = img.getBoundingClientRect();
        if (rc && rc.width > 0 && rc.height > 0) area = rc.width * rc.height;
      }
      if (!best || area > bestArea) {
        best = img;
        bestArea = area;
      }
    }
    if (best) return best;

    // Fallback for inline <svg> files rendered inside image-file-viewer / image artifact-view
    const svgs = view.querySelectorAll("svg");
    let bestSvg = null;
    let bestSvgArea = -1;
    for (let i = 0; i < svgs.length; i++) {
      const svg = svgs[i];
      if (!isImgViewerElementVisible(svg)) continue;
      if (svg.parentElement && svg.parentElement.closest && svg.parentElement.closest("svg")) continue;
      if (svg.closest && svg.closest('[data-mgy-ai-ui="1"], [data-testid="artifact-editor-header"], button, [role="button"], a, .mermaid')) {
        continue;
      }
      const attrW = parseFloat(svg.getAttribute("width") || "0") || 0;
      const attrH = parseFloat(svg.getAttribute("height") || "0") || 0;
      if (attrW > 0 && attrH > 0 && attrW <= 32 && attrH <= 32) continue;
      let area = attrW * attrH;
      if (typeof svg.getBoundingClientRect === "function") {
        const rc = svg.getBoundingClientRect();
        if (rc && rc.width > 0 && rc.height > 0) {
          if (rc.width <= 32 && rc.height <= 32) continue;
          area = Math.max(area, rc.width * rc.height);
        }
      }
      if (!bestSvg || area > bestSvgArea) {
        bestSvg = svg;
        bestSvgArea = area;
      }
    }
    return bestSvg;
  }

  function resolveActionMountInHeader(header) {
    if (!header || !isImgViewerElementVisible(header)) return null;
    const overflowBtn = header.querySelector('[data-testid="more-actions-overflow"]');
    if (overflowBtn && overflowBtn.parentElement) {
      return { header, container: overflowBtn.parentElement, anchor: overflowBtn };
    }
    const nativeBtn = header.querySelector('[data-testid="artifact-refresh"], [data-testid="sidebar-toggle"]');
    if (nativeBtn && nativeBtn.parentElement) {
      const container = nativeBtn.parentElement;
      let firstNative = nativeBtn;
      const kids = container.children || [];
      for (let i = 0; i < kids.length; i++) {
        const k = kids[i];
        if (k.getAttribute && k.getAttribute("data-mgy-ai-ui") === "1") continue;
        firstNative = k;
        break;
      }
      return { header, container, anchor: firstNative };
    }
    const innerRow = header.firstElementChild;
    if (innerRow && innerRow.lastElementChild) {
      const rightGroup = innerRow.lastElementChild;
      let anchor = null;
      const kids = rightGroup.children || [];
      for (let i = 0; i < kids.length; i++) {
        const k = kids[i];
        if (k.getAttribute && k.getAttribute("data-mgy-ai-ui") === "1") continue;
        anchor = k;
        break;
      }
      return { header, container: rightGroup, anchor };
    }
    return null;
  }

  function findImageViewerHeaderMount(view) {
    if (!view) return null;
    // 1. Standalone Editor header inside artifact-view or adjacent to image-file-viewer
    const inlineEdHeader = view.querySelector('[data-testid="artifact-editor-header"]');
    if (inlineEdHeader) {
      const m = resolveActionMountInHeader(inlineEdHeader);
      if (m) return m;
    }
    // 2. Manager Side Panel / shared top header: walk up (including through zoomable-media-viewport)
    //    and inspect previous siblings for the file/artifact header bar.
    let cur = view;
    for (let depth = 0; depth < 24 && cur && cur !== document.body && cur !== document.documentElement; depth++) {
      let prev = cur.previousElementSibling;
      while (prev) {
        if (prev.nodeType === 1 && !prev.contains(view)) {
          const prevTestId = (prev.getAttribute && prev.getAttribute("data-testid")) || "";
          const isHeaderCandidate = prevTestId !== "media-viewport-toolbar" && Boolean(
            prevTestId === "artifact-editor-header" ||
            prev.querySelector('[data-testid="more-actions-overflow"]') ||
            prev.querySelector('[data-testid="sidebar-toggle"]') ||
            prev.querySelector('[data-testid="artifact-refresh"]') ||
            prev.querySelector('[data-testid="breadcrumb-segment"]') ||
            (prev.classList && prev.classList.contains("browser-hole-opaque")) ||
            /header$/i.test((prev.getAttribute && prev.getAttribute("aria-label")) || "")
          );
          if (isHeaderCandidate) {
            const m = resolveActionMountInHeader(prev);
            if (m) return m;
          }
        }
        prev = prev.previousElementSibling;
      }
      if (cur.hasAttribute && cur.hasAttribute("data-side-panel-body")) break;
      cur = cur.parentElement;
    }
    // 3. Fallback: overflow button directly inside view
    const directOverflow = view.querySelector('[data-testid="more-actions-overflow"]');
    if (directOverflow && directOverflow.parentElement) {
      return { header: view, container: directOverflow.parentElement, anchor: directOverflow };
    }
    return null;
  }

  function extractCleanNodeText(node) {
    if (!node) return "";
    if (!node.children || node.children.length === 0) {
      if (node.matches && node.matches('[aria-hidden="true"], .google-symbols, .material-symbols, .material-icons, svg')) {
        return "";
      }
      return String(node.textContent || "").replace(/\s+/g, " ").trim();
    }
    const parts = [];
    const walk = (el) => {
      if (!el) return;
      if (el.matches && el.matches('[aria-hidden="true"], [data-mgy-ai-ui="1"], .google-symbols, .material-symbols, .material-icons, svg')) {
        return;
      }
      if (!el.children || el.children.length === 0) {
        const t = String(el.textContent || "").replace(/\s+/g, " ").trim();
        if (t) parts.push(t);
        return;
      }
      for (let i = 0; i < el.children.length; i++) {
        walk(el.children[i]);
      }
    };
    walk(node);
    const joined = parts.join(" ").replace(/\s+/g, " ").trim();
    if (joined) return joined;
    return String(node.textContent || "").replace(/\s+/g, " ").trim();
  }

  function resolveImageViewerTitle(header, view, img, actionContainer) {
    if (header && header.querySelectorAll) {
      // 1. Prefer the last [data-testid="breadcrumb-segment"] in file-panel breadcrumb bars
      //    (e.g. "AnGe-Chrome > docs > screenshots > settings-dark.png" -> "settings-dark.png").
      const crumbs = header.querySelectorAll('[data-testid="breadcrumb-segment"]');
      for (let i = crumbs.length - 1; i >= 0; i--) {
        const seg = crumbs[i];
        if (!seg) continue;
        if (actionContainer && (seg === actionContainer || actionContainer.contains(seg))) continue;
        if (seg.closest && seg.closest('[data-mgy-ai-ui="1"]')) continue;
        const txt = extractCleanNodeText(seg).replace(/^[>/\\]+|[>/\\]+$/g, "").trim();
        if (txt && txt.length <= 200) return txt;
      }

      // 2. Fallback: first non-button title/leaf text inside header
      const nodes = header.querySelectorAll('h1, h2, h3, [data-testid*="title"], [class*="truncate"], span, div, p');
      for (let i = 0; i < nodes.length; i++) {
        const n = nodes[i];
        if (!n) continue;
        if (actionContainer && (n === actionContainer || actionContainer.contains(n) || n.contains(actionContainer))) {
          continue;
        }
        if (n.closest && n.closest('button, [role="button"], [data-mgy-ai-ui="1"], [data-testid="image-comment-hint"], [aria-hidden="true"], .google-symbols, .material-symbols, .material-icons, svg')) {
          continue;
        }
        if (n.children && n.children.length > 0) continue;
        const txt = String(n.textContent || "").replace(/\s+/g, " ").trim();
        if (txt && txt.length <= 200) return txt;
      }
    }
    const alt = img && img.getAttribute ? String(img.getAttribute("alt") || img.getAttribute("aria-label") || "").trim() : "";
    if (alt) return alt;
    const src = resolveImageViewerSrc(img);
    if (src && !src.startsWith("data:") && !src.startsWith("blob:")) {
      try {
        const clean = src.split(/[?#]/)[0];
        const seg = decodeURIComponent(clean.substring(clean.lastIndexOf("/") + 1));
        if (seg) return seg;
      } catch (_) {}
    }
    return "image";
  }

  function closeBuiltinImagePreviewModal() {
    const st = builtinMediaLightboxState;
    builtinMediaLightboxState = null;
    if (st) {
      if (st.onKeyDown && typeof document.removeEventListener === "function") {
        document.removeEventListener("keydown", st.onKeyDown, true);
      }
      if (st.root && typeof st.root.remove === "function") {
        st.root.remove();
      }
      const focusEl = st.finalFocus;
      const isCoarseTouch = Boolean(
        window && typeof window.matchMedia === "function" && window.matchMedia("(pointer: coarse)").matches
      );
      if (!isCoarseTouch && focusEl && focusEl.isConnected && typeof focusEl.focus === "function") {
        try { focusEl.focus({ preventScroll: true }); } catch (_) {
          try { focusEl.focus(); } catch (_) {}
        }
      }
      const restoreScroll = () => {
        try {
          if (st.savedViewport && st.savedViewport.isConnected && typeof st.savedViewportTop === "number") {
            const curSH = Number(st.savedViewport.scrollHeight) || 0;
            if (!st.savedViewportSH || Math.abs(curSH - st.savedViewportSH) <= 4) {
              if (Math.abs((Number(st.savedViewport.scrollTop) || 0) - st.savedViewportTop) > 2) {
                st.savedViewport.scrollTop = st.savedViewportTop;
              }
            }
          }
          if (typeof st.savedWinY === "number" && typeof window.scrollY === "number" && Math.abs(window.scrollY - st.savedWinY) > 2 && typeof window.scrollTo === "function") {
            window.scrollTo(0, st.savedWinY);
          }
        } catch (_) {}
      };
      restoreScroll();
      if (typeof requestAnimationFrame === "function") {
        const until = Date.now() + 520;
        let remainingFrames = 40;
        let inSyncTick = false;
        let aborted = false;
        const onUserMove = () => { aborted = true; cleanupMove(); };
        const cleanupMove = () => {
          if (typeof window.removeEventListener === "function") {
            window.removeEventListener("wheel", onUserMove, true);
            window.removeEventListener("touchmove", onUserMove, true);
          }
        };
        if (typeof window.addEventListener === "function") {
          window.addEventListener("wheel", onUserMove, { passive: true, capture: true });
          window.addEventListener("touchmove", onUserMove, { passive: true, capture: true });
        }
        const tickRestore = () => {
          if (inSyncTick || aborted || remainingFrames-- <= 0 || Date.now() > until) {
            cleanupMove();
            return;
          }
          inSyncTick = true;
          restoreScroll();
          requestAnimationFrame(tickRestore);
          inSyncTick = false;
        };
        requestAnimationFrame(tickRestore);
      }
    } else if (document && typeof document.querySelector === "function") {
      const stale = document.querySelector("#mgy-media-lightbox-root") || document.querySelector('[data-mgy-builtin-media-modal="1"]');
      if (stale && typeof stale.remove === "function") stale.remove();
    }
  }

  function openBuiltinImagePreviewModal(opts) {
    const galleryItems = [];
    if (opts && Array.isArray(opts.items) && opts.items.length > 0) {
      for (let i = 0; i < opts.items.length; i++) {
        const it = opts.items[i];
        if (!it) continue;
        const itemSrc = typeof it === "string" ? it : String(it.src || "");
        if (!itemSrc) continue;
        const itemTitle = (typeof it === "object" ? String(it.originalFilePath || it.filename || it.title || "").trim() : "") || "image";
        galleryItems.push({ src: itemSrc, title: itemTitle });
      }
    } else if (opts && typeof opts.src === "string" && opts.src) {
      const rawTitle = String(opts.originalFilePath || opts.title || "").trim();
      galleryItems.push({ src: opts.src, title: rawTitle || "image" });
    }
    if (galleryItems.length === 0) {
      closeBuiltinImagePreviewModal();
      return;
    }
    closeBuiltinImagePreviewModal();
    if (!document || !document.body || typeof document.createElement !== "function") return;

    const total = galleryItems.length;
    let currentIndex = Number.isInteger(opts && opts.index) ? opts.index : 0;
    if (currentIndex < 0) currentIndex = 0;
    if (currentIndex >= total) currentIndex = total - 1;
    const finalFocus = (opts && opts.finalFocus) || null;

    const lblClose = (T && T.previewClose) || "Close";
    const lblDownload = (T && T.previewDownload) || "Download";
    const lblZoomIn = (T && T.previewZoomIn) || "Zoom in";
    const lblZoomOut = (T && T.previewZoomOut) || "Zoom out";
    const lblZoomReset = (T && T.previewZoomReset) || "Reset zoom";
    const lblResetDefault = (T && T.previewResetDefault) || "恢复默认";
    const lblPrev = (T && T.previewPrev) || "Previous image";
    const lblNext = (T && T.previewNext) || "Next image";

    const root = document.createElement("div");
    root.setAttribute("id", "mgy-media-lightbox-root");
    root.setAttribute("data-mgy-ai-ui", "1");
    root.setAttribute("data-mgy-builtin-media-modal", "1");

    const backdrop = document.createElement("div");
    backdrop.setAttribute("data-testid", "modal-backdrop");
    root.appendChild(backdrop);

    const modal = document.createElement("div");
    modal.setAttribute("id", "mgy-builtin-media-modal");
    modal.setAttribute("data-testid", "media-modal");
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    modal.setAttribute("aria-label", galleryItems[currentIndex].title);
    modal.setAttribute("tabindex", "-1");
    root.appendChild(modal);

    // Top header bar: filename pill + counter + download + close
    const header = document.createElement("div");
    header.setAttribute("data-testid", "media-modal-header");

    const headerLeft = document.createElement("div");
    headerLeft.className = "mgy-mm-header-left";
    const titlePill = document.createElement("div");
    titlePill.className = "mgy-mm-title-pill";
    titlePill.setAttribute("data-testid", "media-modal-filename");
    titlePill.textContent = galleryItems[currentIndex].title;
    headerLeft.appendChild(titlePill);
    let counterPill = null;
    if (total > 1) {
      counterPill = document.createElement("div");
      counterPill.className = "mgy-mm-counter-pill";
      counterPill.setAttribute("data-testid", "media-modal-counter");
      counterPill.textContent = `${currentIndex + 1} / ${total}`;
      headerLeft.appendChild(counterPill);
    }
    header.appendChild(headerLeft);

    const headerActions = document.createElement("div");
    headerActions.className = "mgy-mm-header-actions";

    const downloadBtn = document.createElement("button");
    downloadBtn.type = "button";
    downloadBtn.setAttribute("data-testid", "media-modal-download");
    downloadBtn.setAttribute("data-mgy-tip", lblDownload);
    downloadBtn.setAttribute("aria-label", lblDownload);
    downloadBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>';
    downloadBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof hideGlobalTooltip === "function") hideGlobalTooltip();
      const cur = galleryItems[currentIndex];
      try {
        const a = document.createElement("a");
        a.setAttribute("href", cur.src);
        a.setAttribute("download", cur.title);
        a.setAttribute("rel", "noopener");
        a.style.display = "none";
        document.body.appendChild(a);
        if (typeof a.click === "function") a.click();
        a.remove();
      } catch (_) {}
    });
    headerActions.appendChild(downloadBtn);

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.setAttribute("data-testid", "media-modal-close");
    closeBtn.setAttribute("data-mgy-tip", lblClose);
    closeBtn.setAttribute("aria-label", lblClose);
    closeBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
    closeBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof hideGlobalTooltip === "function") hideGlobalTooltip();
      closeBuiltinImagePreviewModal();
    });
    headerActions.appendChild(closeBtn);
    header.appendChild(headerActions);
    modal.appendChild(header);

    // Interactive zoomable stage
    const stage = document.createElement("div");
    stage.setAttribute("data-testid", "media-modal-stage");
    stage.setAttribute("data-mgy-zoom", "1");
    if (!stage.dataset) stage.dataset = {};
    stage.dataset.mgyZoom = "1";

    let prevBtn = null;
    let nextBtn = null;
    if (total > 1) {
      prevBtn = document.createElement("button");
      prevBtn.type = "button";
      prevBtn.setAttribute("data-testid", "media-modal-previous");
      prevBtn.setAttribute("data-mgy-ai-ui", "1");
      prevBtn.setAttribute("data-mgy-tip", lblPrev);
      prevBtn.setAttribute("aria-label", lblPrev);
      prevBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>';
      stage.appendChild(prevBtn);

      nextBtn = document.createElement("button");
      nextBtn.type = "button";
      nextBtn.setAttribute("data-testid", "media-modal-next");
      nextBtn.setAttribute("data-mgy-ai-ui", "1");
      nextBtn.setAttribute("data-mgy-tip", lblNext);
      nextBtn.setAttribute("aria-label", lblNext);
      nextBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>';
      stage.appendChild(nextBtn);
    }

    const stageInner = document.createElement("div");
    stageInner.className = "mgy-mm-stage-inner";

    const img = document.createElement("img");
    img.setAttribute("data-testid", "media-modal-image");
    img.setAttribute("src", galleryItems[currentIndex].src);
    img.setAttribute("alt", galleryItems[currentIndex].title);
    img.setAttribute("draggable", "false");
    stageInner.appendChild(img);
    stage.appendChild(stageInner);
    modal.appendChild(stage);

    // Bottom zoom controls bar
    const footer = document.createElement("div");
    footer.className = "mgy-mm-footer";
    footer.setAttribute("data-testid", "media-modal-footer");

    const zoomControls = document.createElement("div");
    zoomControls.setAttribute("data-testid", "media-modal-zoom-controls");

    const zoomOutBtn = document.createElement("button");
    zoomOutBtn.type = "button";
    zoomOutBtn.setAttribute("data-testid", "media-modal-zoom-out");
    zoomOutBtn.setAttribute("data-mgy-tip", lblZoomOut);
    zoomOutBtn.setAttribute("aria-label", lblZoomOut);
    zoomOutBtn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="5" y1="12" x2="19" y2="12"/></svg>';

    const zoomResetBtn = document.createElement("button");
    zoomResetBtn.type = "button";
    zoomResetBtn.setAttribute("data-testid", "media-modal-zoom-reset");
    zoomResetBtn.setAttribute("data-mgy-tip", lblZoomReset);
    zoomResetBtn.setAttribute("aria-label", lblZoomReset);
    zoomResetBtn.textContent = "100%";

    const zoomInBtn = document.createElement("button");
    zoomInBtn.type = "button";
    zoomInBtn.setAttribute("data-testid", "media-modal-zoom-in");
    zoomInBtn.setAttribute("data-mgy-tip", lblZoomIn);
    zoomInBtn.setAttribute("aria-label", lblZoomIn);
    zoomInBtn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>';

    zoomControls.appendChild(zoomOutBtn);
    zoomControls.appendChild(zoomResetBtn);
    zoomControls.appendChild(zoomInBtn);
    footer.appendChild(zoomControls);

    const resetDefaultBtn = document.createElement("button");
    resetDefaultBtn.type = "button";
    resetDefaultBtn.setAttribute("data-testid", "mgy-media-modal-reset-default");
    resetDefaultBtn.setAttribute("data-mgy-ai-ui", "1");
    resetDefaultBtn.setAttribute("aria-label", lblResetDefault);
    resetDefaultBtn.textContent = lblResetDefault;
    resetDefaultBtn.disabled = true;
    footer.appendChild(resetDefaultBtn);

    modal.appendChild(footer);

    // Zoom & Pan state machine
    const MIN_ZOOM = 0.25;
    const MAX_ZOOM = 8;
    let zoom = 1;
    let panX = 0;
    let panY = 0;
    let drag = null;
    let pinch = null;
    let suppressBackdropCloseUntil = 0;

    const getStageRect = () => {
      if (typeof stage.getBoundingClientRect === "function") {
        const r = stage.getBoundingClientRect();
        if (r && r.width > 0 && r.height > 0) return r;
      }
      return { left: 0, top: 0, width: (window && window.innerWidth) || 1280, height: (window && window.innerHeight) || 800 };
    };

    const clampPan = (z, px, py) => {
      if (z <= 1) return { x: 0, y: 0 };
      const rc = getStageRect();
      const mx = Math.max(0, (rc.width * (z - 1)) / (2 * z)) + rc.width * 0.25;
      const my = Math.max(0, (rc.height * (z - 1)) / (2 * z)) + rc.height * 0.25;
      return {
        x: Math.max(-mx, Math.min(mx, px)),
        y: Math.max(-my, Math.min(my, py))
      };
    };

    const applyTransform = (interacting) => {
      const zRounded = Math.round(zoom * 1000) / 1000;
      stage.setAttribute("data-mgy-zoom", String(zRounded));
      if (stage.dataset) stage.dataset.mgyZoom = String(zRounded);
      if (img.classList && typeof img.classList.toggle === "function") {
        img.classList.toggle("is-interacting", Boolean(interacting));
      } else if (interacting) {
        img.classList.add("is-interacting");
      }
      const tx = zoom > 1 ? Math.round(panX * 100) / 100 : 0;
      const ty = zoom > 1 ? Math.round(panY * 100) / 100 : 0;
      img.style.transform = `scale(${zRounded}) translate(${tx}px, ${ty}px)`;
      img.style.cursor = zoom > 1 ? (interacting ? "grabbing" : "grab") : "zoom-in";
      stage.style.cursor = zoom > 1 ? (interacting ? "grabbing" : "grab") : "zoom-out";
      const pct = Math.round(zoom * 100);
      zoomResetBtn.textContent = `${pct}%`;
      zoomOutBtn.disabled = zoom <= MIN_ZOOM + 1e-3;
      zoomInBtn.disabled = zoom >= MAX_ZOOM - 1e-3;
      resetDefaultBtn.disabled = pct === 100;
    };

    const zoomTo = (nextZoom, anchorX, anchorY) => {
      const oz = zoom;
      const nz = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, nextZoom));
      if (Math.abs(nz - oz) < 1e-4) return;
      if (nz <= 1) {
        zoom = nz;
        panX = 0;
        panY = 0;
      } else {
        const rc = getStageRect();
        const cx = rc.left + rc.width / 2;
        const cy = rc.top + rc.height / 2;
        const ox = (typeof anchorX === "number" ? anchorX : cx) - cx;
        const oy = (typeof anchorY === "number" ? anchorY : cy) - cy;
        const baseX = oz > 1 ? panX : 0;
        const baseY = oz > 1 ? panY : 0;
        const clamped = clampPan(nz, baseX + ox * (1 / nz - 1 / oz), baseY + oy * (1 / nz - 1 / oz));
        zoom = nz;
        panX = clamped.x;
        panY = clamped.y;
      }
      applyTransform(false);
    };

    const resetZoom = () => {
      zoom = 1;
      panX = 0;
      panY = 0;
      applyTransform(false);
    };

    const goToGalleryIndex = (nextIdx) => {
      if (total <= 1) return;
      const wrapped = ((nextIdx % total) + total) % total;
      if (wrapped === currentIndex) return;
      currentIndex = wrapped;
      const cur = galleryItems[currentIndex];
      drag = null;
      pinch = null;
      zoom = 1;
      panX = 0;
      panY = 0;
      img.setAttribute("src", cur.src);
      img.setAttribute("alt", cur.title);
      modal.setAttribute("aria-label", cur.title);
      titlePill.textContent = cur.title;
      if (counterPill) counterPill.textContent = `${currentIndex + 1} / ${total}`;
      applyTransform(false);
    };

    if (prevBtn) {
      prevBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        goToGalleryIndex(currentIndex - 1);
      });
    }
    if (nextBtn) {
      nextBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        goToGalleryIndex(currentIndex + 1);
      });
    }

    zoomOutBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      zoomTo(zoom / 1.25);
    });
    zoomInBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      zoomTo(zoom * 1.25);
    });
    zoomResetBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      resetZoom();
    });
    resetDefaultBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (resetDefaultBtn.disabled) return;
      resetZoom();
    });

    img.addEventListener("dblclick", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      suppressBackdropCloseUntil = Date.now() + 260;
      if (Math.abs(zoom - 1) > 0.05) {
        resetZoom();
      } else {
        zoomTo(2, ev.clientX, ev.clientY);
      }
    });

    const onBuiltinWheel = (ev) => {
      if (!ev || ev.__mgyLightboxWheelHandled) return;
      ev.__mgyLightboxWheelHandled = true;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      const rawDy = ev.deltaMode === 1 ? ev.deltaY * 24 : (ev.deltaMode === 2 ? ev.deltaY * 240 : ev.deltaY);
      const dy = Math.max(-260, Math.min(260, Number(rawDy) || 0));
      if (!dy) return;
      const factor = (ev.ctrlKey || ev.metaKey) ? Math.exp(-dy * 0.01) : Math.exp(-dy * 0.003);
      zoomTo(zoom * factor, ev.clientX, ev.clientY);
    };
    stage.addEventListener("wheel", onBuiltinWheel, { passive: false });
    modal.addEventListener("wheel", onBuiltinWheel, { passive: false });

    // Pointer drag-to-pan when zoomed > 1
    img.addEventListener("pointerdown", (ev) => {
      if (zoom <= 1 || (typeof ev.button === "number" && ev.button !== 0) || pinch) return;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      try { if (typeof img.setPointerCapture === "function") img.setPointerCapture(ev.pointerId); } catch (_) {}
      drag = { id: ev.pointerId, sx: ev.clientX, sy: ev.clientY, px: panX, py: panY, moved: false };
      applyTransform(true);
    });
    img.addEventListener("pointermove", (ev) => {
      if (!drag || (typeof drag.id !== "undefined" && typeof ev.pointerId !== "undefined" && ev.pointerId !== drag.id)) return;
      const dx = ev.clientX - drag.sx;
      const dy = ev.clientY - drag.sy;
      if (!drag.moved && (Math.abs(dx) > 3 || Math.abs(dy) > 3)) drag.moved = true;
      if (drag.moved) {
        const clamped = clampPan(zoom, drag.px + dx / zoom, drag.py + dy / zoom);
        panX = clamped.x;
        panY = clamped.y;
        applyTransform(true);
      }
    });
    const endPointerDrag = (ev) => {
      if (!drag) return;
      if (ev && typeof drag.id !== "undefined" && typeof ev.pointerId !== "undefined" && ev.pointerId !== drag.id) return;
      const wasMoved = drag.moved;
      drag = null;
      if (wasMoved) suppressBackdropCloseUntil = Date.now() + 260;
      applyTransform(false);
    };
    img.addEventListener("pointerup", endPointerDrag);
    img.addEventListener("pointercancel", endPointerDrag);

    // Single-finger swipe prev/next & two-finger touch pinch-to-zoom on mobile/touch viewports
    const touchMid = (touches) => {
      const a = touches[0];
      const b = touches[1];
      return {
        d: Math.hypot(b.clientX - a.clientX, b.clientY - a.clientY),
        mx: (a.clientX + b.clientX) / 2,
        my: (a.clientY + b.clientY) / 2
      };
    };
    let swipe = null;
    stage.addEventListener("touchstart", (ev) => {
      if (!ev || !ev.touches) return;
      if (ev.touches.length === 1) {
        if (!window.__AGY_MOBILE_GESTURES_INSTALLED__ && total > 1 && zoom <= 1.02 && !pinch) {
          const t0 = ev.touches[0];
          swipe = { sx: t0.clientX, sy: t0.clientY, lx: t0.clientX, ly: t0.clientY, t: Date.now(), moved: false };
        } else {
          swipe = null;
        }
        return;
      }
      if (ev.touches.length < 2) return;
      swipe = null;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      drag = null;
      const m = touchMid(ev.touches);
      pinch = { d0: Math.max(10, m.d), mx0: m.mx, my0: m.my, z0: zoom, px0: zoom > 1 ? panX : 0, py0: zoom > 1 ? panY : 0 };
      applyTransform(true);
    }, { passive: false });
    stage.addEventListener("touchmove", (ev) => {
      if (!ev || !ev.touches) return;
      if (swipe && ev.touches.length === 1 && !pinch && zoom <= 1.02) {
        const t1 = ev.touches[0];
        swipe.lx = t1.clientX;
        swipe.ly = t1.clientY;
        const sdx = t1.clientX - swipe.sx;
        const sdy = t1.clientY - swipe.sy;
        if (!swipe.moved && Math.abs(sdx) > 10 && Math.abs(sdx) > Math.abs(sdy) * 1.15) {
          swipe.moved = true;
        }
        if (swipe.moved) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (img.classList && typeof img.classList.add === "function") img.classList.add("is-interacting");
          img.style.transform = `translate3d(${(sdx * 0.65).toFixed(1)}px, 0, 0)`;
        }
        return;
      }
      if (!pinch || ev.touches.length < 2) return;
      swipe = null;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      const m = touchMid(ev.touches);
      const rc = getStageRect();
      const cx = rc.left + rc.width / 2;
      const cy = rc.top + rc.height / 2;
      const nz = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, pinch.z0 * (m.d / pinch.d0)));
      zoom = nz;
      if (nz <= 1) {
        panX = 0;
        panY = 0;
      } else {
        const clamped = clampPan(
          nz,
          pinch.px0 + (m.mx - cx) / nz - (pinch.mx0 - cx) / pinch.z0,
          pinch.py0 + (m.my - cy) / nz - (pinch.my0 - cy) / pinch.z0
        );
        panX = clamped.x;
        panY = clamped.y;
      }
      applyTransform(true);
    }, { passive: false });
    const endPinch = (ev) => {
      if (swipe && (!ev || !ev.touches || ev.touches.length === 0)) {
        const sw = swipe;
        swipe = null;
        if (sw.moved && total > 1 && zoom <= 1.02) {
          const fdx = sw.lx - sw.sx;
          const fdy = sw.ly - sw.sy;
          const elapsed = Math.max(1, Date.now() - sw.t);
          const velocity = Math.abs(fdx) / elapsed;
          suppressBackdropCloseUntil = Date.now() + 340;
          if ((Math.abs(fdx) >= 44 || (Math.abs(fdx) >= 26 && velocity >= 0.35)) && Math.abs(fdx) > Math.abs(fdy) * 1.15) {
            if (fdx < 0) goToGalleryIndex(currentIndex + 1);
            else goToGalleryIndex(currentIndex - 1);
          } else {
            applyTransform(false);
          }
        }
      }
      if (!pinch) return;
      if (!ev || !ev.touches || ev.touches.length < 2) {
        pinch = null;
        suppressBackdropCloseUntil = Date.now() + 340;
        if (zoom < 1) {
          zoom = 1;
          panX = 0;
          panY = 0;
        }
        applyTransform(false);
      }
    };
    stage.addEventListener("touchend", endPinch);
    stage.addEventListener("touchcancel", endPinch);

    // Click backdrop / any blank area outside image & interactive controls to close
    const onBackdropOrStageClick = (ev) => {
      if (Date.now() < suppressBackdropCloseUntil) return;
      const t = ev && ev.target;
      const hitInteractive =
        t &&
        typeof t.closest === "function" &&
        Boolean(
          t.closest(
            '[data-testid="media-modal-image"], button, a, [data-testid="media-modal-zoom-controls"], [data-testid="mgy-media-modal-reset-default"], .mgy-mm-title-pill, .mgy-mm-counter-pill, .mgy-mm-header-left, .mgy-mm-header-actions'
          )
        );
      if (!t || (!hitInteractive && t !== img)) {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        closeBuiltinImagePreviewModal();
      }
    };
    backdrop.addEventListener("click", onBackdropOrStageClick);
    stage.addEventListener("click", onBackdropOrStageClick);
    modal.addEventListener("click", onBackdropOrStageClick);

    // Capture-phase Escape & keyboard zoom shortcuts
    const onKeyDown = (ev) => {
      if (!ev || !builtinMediaLightboxState || builtinMediaLightboxState.root !== root) return;
      if (ev.key === "Escape") {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
        if (typeof hideGlobalTooltip === "function") hideGlobalTooltip();
        closeBuiltinImagePreviewModal();
        return;
      }
      if (!ev.ctrlKey && !ev.metaKey && !ev.altKey) {
        if (ev.key === "+" || ev.key === "=") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          zoomTo(zoom * 1.25);
        } else if (ev.key === "-" || ev.key === "_") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          zoomTo(zoom / 1.25);
        } else if (ev.key === "0") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          resetZoom();
        } else if (ev.key === "ArrowLeft" && total > 1) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          goToGalleryIndex(currentIndex - 1);
        } else if (ev.key === "ArrowRight" && total > 1) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          goToGalleryIndex(currentIndex + 1);
        }
      }
    };
    modal.addEventListener("keydown", onKeyDown);
    if (typeof document.addEventListener === "function") {
      document.addEventListener("keydown", onKeyDown, true);
    }

    const savedWinY = typeof window.scrollY === "number" ? window.scrollY : 0;
    const savedViewport = (typeof findChatScrollViewport === "function" ? findChatScrollViewport() : null) ||
      (typeof document.getElementById === "function" ? document.getElementById("cx-stream-viewport") : null);
    const savedViewportTop = savedViewport ? (Number(savedViewport.scrollTop) || 0) : null;
    const savedViewportSH = savedViewport ? (Number(savedViewport.scrollHeight) || 0) : 0;

    applyTransform(false);
    builtinMediaLightboxState = { root, modal, img, stage, finalFocus, onKeyDown, savedWinY, savedViewport, savedViewportTop, savedViewportSH };
    document.body.appendChild(root);
    const isCoarseOnOpen = Boolean(
      window && typeof window.matchMedia === "function" && window.matchMedia("(pointer: coarse)").matches
    );
    if (!isCoarseOnOpen && typeof modal.focus === "function") {
      try { modal.focus({ preventScroll: true }); } catch (_) {
        try { modal.focus(); } catch (_) {}
      }
    }
  }

  function ensureBuiltinMediaModalBridge() {
    if (!window) return;
    if (typeof window.__mgyOpenMediaModal !== "function") {
      const fallbackOpen = function (opts) {
        openBuiltinImagePreviewModal(opts);
      };
      fallbackOpen.__isMgyBuiltinFallback = true;
      window.__mgyOpenMediaModal = fallbackOpen;
    }
    if (typeof window.__mgyCloseMediaModal !== "function") {
      const fallbackClose = function () {
        closeBuiltinImagePreviewModal();
      };
      fallbackClose.__isMgyBuiltinFallback = true;
      window.__mgyCloseMediaModal = fallbackClose;
    }
  }

  function openUnifiedImagePreview(opts) {
    ensureBuiltinMediaModalBridge();
    const extOpen = window && window.__mgyOpenMediaModal;
    if (typeof extOpen === "function" && !extOpen.__isMgyBuiltinFallback) {
      try {
        extOpen(opts);
      } catch (_) {
        openBuiltinImagePreviewModal(opts);
        return;
      }
      // In real browsers where PatchMainJS bridged upstream MediaModal, verify that an upstream
      // [data-testid="media-modal"] actually rendered; if upstream 2.42+ props changed and rendered
      // nothing, fall back automatically to our self-hosted fullscreen lightbox.
      const raf = (window && typeof window.requestAnimationFrame === "function" && window.requestAnimationFrame) ||
        (typeof requestAnimationFrame === "function" ? requestAnimationFrame : null);
      const setTimer = (window && typeof window.setTimeout === "function" && window.setTimeout) ||
        (typeof setTimeout === "function" ? setTimeout : null);
      if (window.__MGY_MEDIA_MODAL_HOST_COMP__ && raf && setTimer) {
        raf(() => {
          setTimer(() => {
            const upstreamModal = document.querySelector('[data-testid="media-modal"]:not(#mgy-builtin-media-modal)');
            if (!upstreamModal || !isImgViewerElementVisible(upstreamModal)) {
              openBuiltinImagePreviewModal(opts);
            }
          }, 48);
        });
      }
      return;
    }
    openBuiltinImagePreviewModal(opts);
  }

  ensureBuiltinMediaModalBridge();

  function createImagePreviewButton() {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "mgy-img-preview-btn";
    btn.setAttribute("data-testid", "mgy-image-preview-btn");
    btn.setAttribute("data-mgy-ai-ui", "1");
    btn.setAttribute("data-mgy-tip", T.previewImage);
    btn.setAttribute("aria-label", T.previewImage);
    btn.innerHTML = ICONS.previewImage;
    const stopOnly = (ev) => {
      ev.stopPropagation();
    };
    btn.addEventListener("pointerdown", stopOnly);
    btn.addEventListener("mousedown", stopOnly);
    btn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      hideGlobalTooltip();
      let st = imgPreviewBtnState.get(btn);
      if (!st || !st.view || !st.view.isConnected || !findPrimaryImageInViewer(st.view)) {
        syncImageViewerPreviewButtons();
        st = imgPreviewBtnState.get(btn);
      }
      if (!st || !st.view || !st.view.isConnected) return;
      const liveImg = findPrimaryImageInViewer(st.view);
      const src = resolveImageViewerSrc(liveImg);
      if (!src) return;
      const title = resolveImageViewerTitle(st.header, st.view, liveImg, st.container);
      openUnifiedImagePreview({
        src,
        mediaType: "image",
        originalFilePath: title,
        itemKey: src,
        finalFocus: btn
      });
    });
    return btn;
  }

  function syncImageViewerPreviewButtons() {
    ensureBuiltinMediaModalBridge();
    const activeButtons = new Set();
    const handledContainers = new Set();
    const views = document.querySelectorAll('[data-testid="image-file-viewer"], [data-testid="artifact-view"]');
    for (let i = 0; i < views.length; i++) {
      const view = views[i];
      if (!isImgViewerElementVisible(view)) continue;
      const testId = view.getAttribute ? view.getAttribute("data-testid") : "";
      if (testId === "artifact-view" && view.querySelector(NON_IMAGE_VIEW_SELECTOR)) {
        continue;
      }
      const primaryImg = findPrimaryImageInViewer(view);
      if (!primaryImg) continue;
      const mount = findImageViewerHeaderMount(view);
      if (!mount || !mount.container) continue;
      if (handledContainers.has(mount.container)) continue;
      handledContainers.add(mount.container);

      let btn = mount.container.querySelector('[data-testid="mgy-image-preview-btn"]');
      if (!btn) {
        btn = createImagePreviewButton();
      } else {
        if (btn.getAttribute("data-mgy-tip") !== T.previewImage) {
          btn.setAttribute("data-mgy-tip", T.previewImage);
          btn.setAttribute("aria-label", T.previewImage);
        }
      }
      imgPreviewBtnState.set(btn, { view, header: mount.header, container: mount.container });
      if (mount.anchor && mount.anchor.parentElement === mount.container) {
        if (btn.parentElement !== mount.container || btn.nextElementSibling !== mount.anchor) {
          mount.container.insertBefore(btn, mount.anchor);
        }
      } else if (btn.parentElement !== mount.container) {
        mount.container.insertBefore(btn, mount.container.firstElementChild || null);
      }
      activeButtons.add(btn);
    }

    const existing = document.querySelectorAll('[data-testid="mgy-image-preview-btn"]');
    for (let i = 0; i < existing.length; i++) {
      if (!activeButtons.has(existing[i])) {
        existing[i].remove();
      }
    }
  }

  // ---- Boot & Lifecycle ----

  const MOBILE_BAR_SEARCH_SVG = `<svg data-mgy-icon="search" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7.5"/><line x1="20" y1="20" x2="16.35" y2="16.35"/></svg>`;
  const MOBILE_BAR_SETTINGS_SVG = `<svg data-mgy-icon="settings" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`;

  function syncMobileTitlebarIcons() {
    try {
      const pairs = [
        { sel: '[data-testid="mobile-search-conversations"]', key: "search", svg: MOBILE_BAR_SEARCH_SVG },
        { sel: '[data-testid="mobile-open-settings"]', key: "settings", svg: MOBILE_BAR_SETTINGS_SVG }
      ];
      for (let i = 0; i < pairs.length; i++) {
        const btn = document.querySelector(pairs[i].sel);
        if (!btn) continue;
        if (!btn.querySelector(`svg[data-mgy-icon="${pairs[i].key}"]`)) {
          const tpl = document.createElement("template");
          tpl.innerHTML = pairs[i].svg;
          const node = tpl.content.firstElementChild;
          if (node) btn.appendChild(node);
        }
        if (btn.getAttribute("data-mgy-icon-synced") !== "1") {
          btn.setAttribute("data-mgy-icon-synced", "1");
        }
      }
    } catch (_) {}
  }

  function dismissFastpickDialog(fp) {
    try {
      const input = fp && fp.querySelector ? fp.querySelector("input") : null;
      const evInit = { key: "Escape", code: "Escape", keyCode: 27, which: 27, bubbles: true, cancelable: true };
      if (input) input.dispatchEvent(new KeyboardEvent("keydown", evInit));
      if (fp) fp.dispatchEvent(new KeyboardEvent("keydown", evInit));
      document.dispatchEvent(new KeyboardEvent("keydown", evInit));
      window.dispatchEvent(new KeyboardEvent("keydown", evInit));
    } catch (_) {}
  }

  function syncMobileFastpickSheet() {
    try {
      const vp = document.querySelector('[data-testid="fast-pick-viewport"]');
      const fp = vp ? (vp.querySelector('[data-testid="fastpick"]') || vp.querySelector(".agy-fastpick")) : null;
      if (!vp || !fp) return;
      if (vp.getAttribute("data-mgy-fp-backdrop-bound") !== "1") {
        vp.setAttribute("data-mgy-fp-backdrop-bound", "1");
        vp.addEventListener("click", (ev) => {
          if (ev.target === vp) dismissFastpickDialog(fp);
        });
      }
      if (!fp.querySelector('[data-mgy-fastpick-grip="1"]')) {
        const grip = document.createElement("div");
        grip.className = "mgy-sc-sheet-grip";
        grip.setAttribute("data-mgy-fastpick-grip", "1");
        grip.setAttribute("data-mgy-ai-ui", "1");
        grip.setAttribute("aria-label", IS_EN ? "Close search" : "关闭搜索");
        grip.innerHTML = `<span class="mgy-sc-sheet-grip-bar" data-testid="bottom-sheet-grabber"></span>`;
        let startY = null;
        grip.addEventListener("pointerdown", (ev) => {
          startY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
        });
        grip.addEventListener("pointerup", (ev) => {
          const endY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
          if (startY !== null && endY !== null && endY - startY >= 32) {
            dismissFastpickDialog(fp);
          }
          startY = null;
        });
        grip.addEventListener("click", (ev) => {
          ev.stopPropagation();
          dismissFastpickDialog(fp);
        });
        fp.insertBefore(grip, fp.firstChild);
      }
      const headerRow = fp.querySelector(":scope > .box-border > div.flex") || fp.querySelector(":scope > div:not([data-mgy-fastpick-grip]) > div.flex");
      if (headerRow && !headerRow.querySelector('[data-mgy-fastpick-close="1"]')) {
        const closeBtn = document.createElement("button");
        closeBtn.type = "button";
        closeBtn.className = "mgy-sc-close-btn";
        closeBtn.setAttribute("data-mgy-fastpick-close", "1");
        closeBtn.setAttribute("data-mgy-ai-ui", "1");
        closeBtn.setAttribute("aria-label", IS_EN ? "Close search" : "关闭搜索");
        closeBtn.innerHTML = ICONS.close;
        closeBtn.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          dismissFastpickDialog(fp);
        });
        headerRow.appendChild(closeBtn);
      }
    } catch (_) {}
  }

  // ---- Native MediaModal Gallery Switching & Wheel Zoom Enhancement ----
  const nativeMediaGalleryState = {
    activeBtn: null,
    activeScope: null,
    activeIndex: -1,
    activeName: "",
    activeFromConversation: false,
    switching: false,
    switchToken: 0,
    lastFallbackZoomAt: 0,
    veilEl: null,
    resetObserver: null
  };

  function isConversationPreviewImage(img) {
    if (!img || !img.tagName || String(img.tagName).toUpperCase() !== "IMG") return false;
    if (img.closest && img.closest('[data-testid="media-modal"], [data-mgy-ai-ui="1"], nav, aside, [data-testid="model-selector-trigger"]')) {
      return false;
    }
    const src = String((img.getAttribute && img.getAttribute("src")) || "");
    if (!src) return false;
    if (src.includes("/symbols-icons/") || src.includes("gemini-model-icon") || src.includes("/assets/icons/") || src.startsWith("data:image/svg+xml")) {
      return false;
    }
    const rect = typeof img.getBoundingClientRect === "function" ? img.getBoundingClientRect() : null;
    const natW = Number(img.naturalWidth || 0);
    const natH = Number(img.naturalHeight || 0);
    if (rect && (rect.width > 0 || rect.height > 0)) {
      if (rect.width < 24 && rect.height < 24 && natW < 48 && natH < 48) return false;
    }
    return true;
  }

  function resolveMessageImageScope(triggerOrImg) {
    if (!triggerOrImg || typeof triggerOrImg.closest !== "function") return null;
    return (
      triggerOrImg.closest('[data-testid="user-message-media-scroll"]') ||
      triggerOrImg.closest('[data-testid="user-input-step"]') ||
      triggerOrImg.closest('[data-testid="user-message"]') ||
      triggerOrImg.closest('[data-testid="agent-response"]') ||
      triggerOrImg.closest('[data-testid="agent-input-box"]') ||
      triggerOrImg.closest('[data-testid="artifact-view"]') ||
      triggerOrImg.closest('[data-testid="commentable-content"]') ||
      null
    );
  }

  function collectConversationImageTriggers() {
    let scope = nativeMediaGalleryState.activeScope;
    if (!scope || scope.isConnected === false) {
      scope = resolveMessageImageScope(nativeMediaGalleryState.activeBtn);
      nativeMediaGalleryState.activeScope = scope;
    }
    if (!scope || typeof scope.querySelectorAll !== "function") {
      if (nativeMediaGalleryState.activeBtn && nativeMediaGalleryState.activeBtn.isConnected !== false) {
        const trigger = nativeMediaGalleryState.activeBtn;
        const img = String(trigger.tagName || "").toUpperCase() === "IMG"
          ? trigger
          : (trigger.querySelector && trigger.querySelector("img"));
        return [{
          trigger,
          img: img || trigger,
          name: nativeMediaGalleryState.activeName || "image",
          src: String((img && img.getAttribute && img.getAttribute("src")) || "")
        }];
      }
      return [];
    }
    const imgs = scope.querySelectorAll("img");
    const out = [];
    const seen = new Set();
    for (let i = 0; i < imgs.length; i++) {
      const img = imgs[i];
      if (!isConversationPreviewImage(img)) continue;
      const trigger = (img.closest && img.closest('button, [role="button"]')) || img;
      if (!trigger || seen.has(trigger)) continue;
      seen.add(trigger);
      const name = String(
        (trigger.getAttribute && trigger.getAttribute("aria-label")) ||
        (img.getAttribute && img.getAttribute("alt")) ||
        "image"
      ).trim() || "image";
      out.push({
        trigger,
        img,
        name,
        src: String((img.getAttribute && img.getAttribute("src")) || "")
      });
    }
    return out;
  }

  function clearNativeMediaSwitchVeil() {
    const el = nativeMediaGalleryState.veilEl || document.getElementById("mgy-mm-switch-veil");
    if (el && typeof el.remove === "function") el.remove();
    nativeMediaGalleryState.veilEl = null;
  }

  function ensureNativeMediaSwitchVeil() {
    if (!document || !document.body || typeof document.createElement !== "function") return;
    let el = document.getElementById("mgy-mm-switch-veil");
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-mm-switch-veil";
      el.setAttribute("data-mgy-ai-ui", "1");
      document.body.appendChild(el);
    }
    nativeMediaGalleryState.veilEl = el;
  }

  function resolveNativeGalleryIndex(list) {
    if (!Array.isArray(list) || list.length === 0) return -1;
    if (nativeMediaGalleryState.activeBtn) {
      const byNode = list.findIndex((item) => item.trigger === nativeMediaGalleryState.activeBtn);
      if (byNode >= 0) return byNode;
    }
    if (nativeMediaGalleryState.activeName) {
      const byName = list.findIndex((item) => item.name === nativeMediaGalleryState.activeName);
      if (byName >= 0) return byName;
    }
    if (nativeMediaGalleryState.activeIndex >= 0 && nativeMediaGalleryState.activeIndex < list.length) {
      return nativeMediaGalleryState.activeIndex;
    }
    return 0;
  }

  function navigateNativeMediaModal(delta) {
    if (nativeMediaGalleryState.switching) return false;
    const modal = document.querySelector('[data-testid="media-modal"]:not(#mgy-builtin-media-modal)');
    if (!modal) return false;
    const list = collectConversationImageTriggers();
    if (list.length <= 1) return false;
    const curIdx = resolveNativeGalleryIndex(list);
    if (curIdx < 0) return false;
    const nextIdx = ((curIdx + delta) % list.length + list.length) % list.length;
    if (nextIdx === curIdx) return false;
    const nextEntry = list[nextIdx];
    if (!nextEntry || !nextEntry.trigger || typeof nextEntry.trigger.click !== "function") return false;

    if (typeof hideGlobalTooltip === "function") hideGlobalTooltip();
    nativeMediaGalleryState.switching = true;
    nativeMediaGalleryState.switchToken += 1;
    const myToken = nativeMediaGalleryState.switchToken;
    nativeMediaGalleryState.activeBtn = nextEntry.trigger;
    nativeMediaGalleryState.activeIndex = nextIdx;
    nativeMediaGalleryState.activeName = nextEntry.name;
    nativeMediaGalleryState.activeFromConversation = true;

    ensureNativeMediaSwitchVeil();

    const closeBtn = modal.querySelector('[data-testid="media-modal-close"]');
    if (closeBtn && typeof closeBtn.click === "function") {
      closeBtn.click();
    } else {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
    }

    const savedVp = typeof findChatScrollViewport === "function" ? findChatScrollViewport() : null;
    const savedVpTop = savedVp ? (Number(savedVp.scrollTop) || 0) : null;
    const savedWinY = typeof window.scrollY === "number" ? window.scrollY : 0;
    const restoreSwitchScroll = () => {
      try {
        if (savedVp && savedVp.isConnected && savedVpTop !== null && Math.abs((Number(savedVp.scrollTop) || 0) - savedVpTop) > 2) {
          savedVp.scrollTop = savedVpTop;
        }
        if (typeof window.scrollY === "number" && Math.abs(window.scrollY - savedWinY) > 2 && typeof window.scrollTo === "function") {
          window.scrollTo(0, savedWinY);
        }
      } catch (_) {}
    };

    const startedAt = Date.now();
    const triggerNext = () => {
      if (nativeMediaGalleryState.switchToken !== myToken) return;
      const stillOld = document.querySelector('[data-testid="media-modal"]:not(#mgy-builtin-media-modal)');
      if (stillOld === modal && Date.now() - startedAt < 120) {
        if (typeof requestAnimationFrame === "function") {
          requestAnimationFrame(triggerNext);
        } else {
          setTimeout(triggerNext, 16);
        }
        return;
      }
      try {
        if (nextEntry.trigger.isConnected !== false) {
          nextEntry.trigger.click();
        }
      } catch (_) {}
      restoreSwitchScroll();
      setTimeout(() => {
        if (nativeMediaGalleryState.switchToken !== myToken) return;
        nativeMediaGalleryState.switching = false;
        clearNativeMediaSwitchVeil();
        restoreSwitchScroll();
        syncNativeMediaModalEnhancements();
      }, 60);
    };

    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(triggerNext);
    } else {
      setTimeout(triggerNext, 16);
    }
    setTimeout(() => {
      if (nativeMediaGalleryState.switchToken === myToken) {
        nativeMediaGalleryState.switching = false;
        clearNativeMediaSwitchVeil();
      }
    }, 520);
    return true;
  }

  function bindNativeMediaModalWheelZoom(modal) {
    if (!modal || modal.getAttribute("data-mgy-wheel-zoom-bound") === "1") return;
    modal.setAttribute("data-mgy-wheel-zoom-bound", "1");
    modal.addEventListener("wheel", (ev) => {
      if (!ev || ev.__mgySyntheticZoom) return;
      if (ev.ctrlKey || ev.metaKey) return;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      const rawDy = ev.deltaMode === 1 ? ev.deltaY * 24 : (ev.deltaMode === 2 ? ev.deltaY * 240 : ev.deltaY);
      const dy = Math.max(-260, Math.min(260, Number(rawDy) || 0));
      if (!dy) return;
      const stage = modal.querySelector('[data-testid="media-modal-stage"]') || modal;
      const zoomReset = modal.querySelector('[data-testid="media-modal-zoom-reset"]');
      const imgEl = modal.querySelector('[data-testid="media-modal-image"]');
      const beforeZoomText = zoomReset ? String(zoomReset.textContent || "") : "";
      const beforeTransform = imgEl && imgEl.style ? String(imgEl.style.transform || "") : "";
      let dispatched = false;
      try {
        if (typeof WheelEvent === "function") {
          const synth = new WheelEvent("wheel", {
            deltaX: 0,
            deltaY: dy * 0.38,
            deltaMode: 0,
            ctrlKey: true,
            clientX: typeof ev.clientX === "number" ? ev.clientX : 0,
            clientY: typeof ev.clientY === "number" ? ev.clientY : 0,
            bubbles: true,
            cancelable: true
          });
          synth.__mgySyntheticZoom = true;
          stage.dispatchEvent(synth);
          dispatched = true;
        }
      } catch (_) {}
      const triggerFallback = () => {
        if (!modal.isConnected) return;
        const afterZoomText = zoomReset ? String(zoomReset.textContent || "") : "";
        const afterTransform = imgEl && imgEl.style ? String(imgEl.style.transform || "") : "";
        if (afterZoomText !== beforeZoomText || afterTransform !== beforeTransform) return;
        const now = Date.now();
        if (now - nativeMediaGalleryState.lastFallbackZoomAt < 80) return;
        nativeMediaGalleryState.lastFallbackZoomAt = now;
        const btn = modal.querySelector(dy < 0 ? '[data-testid="media-modal-zoom-in"]' : '[data-testid="media-modal-zoom-out"]');
        if (btn && !btn.disabled && typeof btn.click === "function") {
          btn.click();
        }
      };
      if (!dispatched) {
        triggerFallback();
      } else {
        setTimeout(triggerFallback, 40);
      }
    }, { passive: false });
  }

  function bindNativeMediaModalBlankClose(modal) {
    if (!modal || modal.getAttribute("data-mgy-blank-close-bound") === "1") return;
    modal.setAttribute("data-mgy-blank-close-bound", "1");
    let downPt = null;
    let suppressCloseUntil = 0;
    modal.addEventListener("pointerdown", (ev) => {
      if (!ev || (typeof ev.button === "number" && ev.button !== 0)) return;
      downPt = { x: ev.clientX || 0, y: ev.clientY || 0, moved: false };
    }, true);
    modal.addEventListener("pointermove", (ev) => {
      if (!downPt || !ev) return;
      if (!downPt.moved && (Math.abs((ev.clientX || 0) - downPt.x) > 5 || Math.abs((ev.clientY || 0) - downPt.y) > 5)) {
        downPt.moved = true;
      }
    }, true);
    const endDown = () => {
      if (downPt && downPt.moved) {
        suppressCloseUntil = Date.now() + 260;
      }
      downPt = null;
    };
    modal.addEventListener("pointerup", endDown, true);
    modal.addEventListener("pointercancel", endDown, true);
    modal.addEventListener("click", (ev) => {
      if (!ev || !modal.isConnected) return;
      if (Date.now() < suppressCloseUntil) return;
      const t = ev.target;
      if (t && typeof t.closest === "function") {
        if (
          t.closest(
            '[data-testid="media-modal-image"], button, [role="button"], a, [data-testid="media-modal-zoom-controls"], [data-testid="mgy-media-modal-reset-default"], .mgy-mm-counter-pill, .mgy-mm-title-pill'
          )
        ) {
          return;
        }
      }
      const closeBtn = modal.querySelector('[data-testid="media-modal-close"]');
      if (closeBtn && typeof closeBtn.click === "function") {
        closeBtn.click();
      } else {
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
      }
    });
  }

  function disconnectNativeMediaResetObserver() {
    if (nativeMediaGalleryState.resetObserver) {
      try { nativeMediaGalleryState.resetObserver.disconnect(); } catch (_) {}
      nativeMediaGalleryState.resetObserver = null;
    }
  }

  function syncNativeMediaModalResetButton(modal) {
    if (!modal) return;
    const zoomControls = modal.querySelector('[data-testid="media-modal-zoom-controls"]');
    if (!zoomControls || !zoomControls.parentElement) return;
    const footerRow = zoomControls.parentElement;
    if (footerRow.style) {
      if (!footerRow.style.gap) footerRow.style.gap = "8px";
      footerRow.style.alignItems = "center";
    }
    const zoomResetEl = zoomControls.querySelector('[data-testid="media-modal-zoom-reset"]');
    const lblResetDefault = (T && T.previewResetDefault) || "恢复默认";
    let resetBtn = footerRow.querySelector('[data-testid="mgy-media-modal-reset-default"]');
    if (!resetBtn) {
      resetBtn = document.createElement("button");
      resetBtn.type = "button";
      resetBtn.setAttribute("data-testid", "mgy-media-modal-reset-default");
      resetBtn.setAttribute("data-mgy-ai-ui", "1");
      resetBtn.setAttribute("aria-label", lblResetDefault);
      resetBtn.textContent = lblResetDefault;
      resetBtn.disabled = true;
      resetBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (resetBtn.disabled) return;
        const liveReset = modal.querySelector('[data-testid="media-modal-zoom-reset"]');
        if (liveReset && typeof liveReset.click === "function" && !liveReset.disabled) {
          liveReset.click();
        } else {
          modal.dispatchEvent(new KeyboardEvent("keydown", { key: "0", code: "Digit0", bubbles: true, cancelable: true }));
          document.dispatchEvent(new KeyboardEvent("keydown", { key: "0", code: "Digit0", bubbles: true, cancelable: true }));
        }
      });
      if (zoomControls.nextSibling) {
        footerRow.insertBefore(resetBtn, zoomControls.nextSibling);
      } else {
        footerRow.appendChild(resetBtn);
      }
    } else if (resetBtn.textContent !== lblResetDefault) {
      resetBtn.textContent = lblResetDefault;
      resetBtn.setAttribute("aria-label", lblResetDefault);
    }

    const syncDisabled = () => {
      const liveReset = modal.querySelector('[data-testid="media-modal-zoom-reset"]');
      if (!liveReset) {
        resetBtn.disabled = true;
        return;
      }
      const txt = String(liveReset.textContent || "").trim();
      const pct = parseInt(txt, 10);
      const isDefault = Number.isFinite(pct) ? pct === 100 : Boolean(liveReset.disabled);
      resetBtn.disabled = isDefault;
    };
    const syncResetHeight = () => {
      if (!zoomControls || typeof zoomControls.getBoundingClientRect !== "function" || !resetBtn.style) return;
      const rect = zoomControls.getBoundingClientRect();
      const h = rect && Number(rect.height);
      if (Number.isFinite(h) && h >= 24 && h <= 56) {
        resetBtn.style.height = `${Math.round(h)}px`;
      }
    };
    syncDisabled();
    syncResetHeight();
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(syncResetHeight);
    }

    if (zoomResetEl && zoomResetEl.getAttribute("data-mgy-reset-observed") !== "1" && typeof MutationObserver === "function") {
      disconnectNativeMediaResetObserver();
      zoomResetEl.setAttribute("data-mgy-reset-observed", "1");
      const mo = new MutationObserver(() => syncDisabled());
      mo.observe(zoomResetEl, { characterData: true, childList: true, subtree: true, attributes: true, attributeFilter: ["disabled"] });
      nativeMediaGalleryState.resetObserver = mo;
    }
  }

  function syncNativeMediaModalEnhancements() {
    try {
      const modal = document.querySelector('[data-testid="media-modal"]:not(#mgy-builtin-media-modal)');
      if (!modal) {
        disconnectNativeMediaResetObserver();
        if (!nativeMediaGalleryState.switching) {
          clearNativeMediaSwitchVeil();
        }
        return;
      }
      if (nativeMediaGalleryState.switching) {
        nativeMediaGalleryState.switching = false;
        clearNativeMediaSwitchVeil();
      }

      bindNativeMediaModalWheelZoom(modal);
      bindNativeMediaModalBlankClose(modal);
      syncNativeMediaModalResetButton(modal);

      const stage = modal.querySelector('[data-testid="media-modal-stage"]');
      const header = modal.querySelector('[data-testid="media-modal-header"]');
      if (!stage) return;

      const hasUpstreamNav =
        Boolean(modal.querySelector('[data-testid="media-modal-previous"]:not([data-mgy-native-gallery-ui="1"])')) ||
        Boolean(modal.querySelector('[data-testid="media-modal-next"]:not([data-mgy-native-gallery-ui="1"])'));
      const list = nativeMediaGalleryState.activeFromConversation ? collectConversationImageTriggers() : [];

      if (hasUpstreamNav || list.length <= 1) {
        modal.querySelectorAll('[data-mgy-native-gallery-ui="1"]').forEach((n) => {
          if (typeof n.remove === "function") n.remove();
        });
        return;
      }

      const curIdx = resolveNativeGalleryIndex(list);
      nativeMediaGalleryState.activeIndex = curIdx;
      const lblPrev = (T && T.previewPrev) || "上一张";
      const lblNext = (T && T.previewNext) || "下一张";

      let prevBtn = stage.querySelector('[data-testid="media-modal-previous"][data-mgy-native-gallery-ui="1"]');
      if (!prevBtn) {
        prevBtn = document.createElement("button");
        prevBtn.type = "button";
        prevBtn.setAttribute("data-testid", "media-modal-previous");
        prevBtn.setAttribute("data-mgy-ai-ui", "1");
        prevBtn.setAttribute("data-mgy-native-gallery-ui", "1");
        prevBtn.setAttribute("data-mgy-tip", lblPrev);
        prevBtn.setAttribute("aria-label", lblPrev);
        prevBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>';
        prevBtn.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          navigateNativeMediaModal(-1);
        });
        stage.appendChild(prevBtn);
      }

      let nextBtn = stage.querySelector('[data-testid="media-modal-next"][data-mgy-native-gallery-ui="1"]');
      if (!nextBtn) {
        nextBtn = document.createElement("button");
        nextBtn.type = "button";
        nextBtn.setAttribute("data-testid", "media-modal-next");
        nextBtn.setAttribute("data-mgy-ai-ui", "1");
        nextBtn.setAttribute("data-mgy-native-gallery-ui", "1");
        nextBtn.setAttribute("data-mgy-tip", lblNext);
        nextBtn.setAttribute("aria-label", lblNext);
        nextBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>';
        nextBtn.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          navigateNativeMediaModal(1);
        });
        stage.appendChild(nextBtn);
      }

      if (header) {
        let counterPill = header.querySelector('[data-testid="media-modal-counter"][data-mgy-native-gallery-ui="1"]');
        if (!counterPill) {
          counterPill = document.createElement("div");
          counterPill.className = "mgy-mm-counter-pill";
          counterPill.setAttribute("data-testid", "media-modal-counter");
          counterPill.setAttribute("data-mgy-ai-ui", "1");
          counterPill.setAttribute("data-mgy-native-gallery-ui", "1");
          counterPill.style.marginRight = "auto";
          counterPill.style.marginLeft = "8px";
          counterPill.style.pointerEvents = "auto";
          header.insertBefore(counterPill, header.firstChild || null);
        }
        const nextText = `${curIdx + 1} / ${list.length}`;
        if (counterPill.textContent !== nextText) {
          counterPill.textContent = nextText;
        }
      }
    } catch (_) {}
  }

  let lastPath = "";
  let domSyncScheduled = false;
  let lastTurnScanAt = 0;
  let lastHeavySweepAt = 0;
  let heavySweepTimer = 0;

  function runHeavyDomSweep() {
    if (heavySweepTimer) {
      clearTimeout(heavySweepTimer);
      heavySweepTimer = 0;
    }
    lastHeavySweepAt = Date.now();
    syncAnimatedImagePreviews();
    scrubNativeTitles(document);
  }

  function scheduleHeavyDomSweep() {
    const elapsed = Date.now() - lastHeavySweepAt;
    if (elapsed >= 400) {
      runHeavyDomSweep();
      return;
    }
    if (heavySweepTimer) return;
    heavySweepTimer = setTimeout(() => {
      heavySweepTimer = 0;
      if (document.visibilityState === "hidden") return;
      runHeavyDomSweep();
    }, 400 - elapsed);
  }

  function onDomActivity() {
    if (domSyncScheduled) return;
    domSyncScheduled = true;
    requestAnimationFrame(() => {
      domSyncScheduled = false;
      mountSidebarButtons();
      syncMobileTitlebarIcons();
      syncMobileFastpickSheet();
      renderSidebarStatusUI();
      renderMainFullscreenButton();
      syncImageViewerPreviewButtons();
      syncNativeMediaModalEnhancements();
      if (location.pathname !== lastPath) {
        lastPath = location.pathname;
        disconnectNativeMediaResetObserver();
        nativeMediaGalleryState.activeBtn = null;
        nativeMediaGalleryState.activeScope = null;
        nativeMediaGalleryState.activeIndex = -1;
        nativeMediaGalleryState.activeName = "";
        nativeMediaGalleryState.activeFromConversation = false;
        invalidateDomTurnsCache();
        runHeavyDomSweep();
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(true);
        sidebarStatusState.lastViewSig = "";
        renderSidebarStatusUI();
      } else {
        scheduleHeavyDomSweep();
        const now = Date.now();
        if (now - lastTurnScanAt >= 160) {
          lastTurnScanAt = now;
          updateVisibleTurnFromDOM();
        }
        syncConversationWidgets();
      }
    });
  }

  // ---- Unified Lightweight Edit Project & New Project Modals (AntiGravity) ----
  const projModalState = {
    lastHintName: "",
    lastHintId: "",
    lastHintAt: 0,
    lastHintRoute: "",
    allowNativeUntil: 0,
    interceptPending: false,
    cachedProjects: null,
    cachedProjectsAt: 0,
    cachedRoute: "",
    listSeq: 0,
    openSeq: 0,
    toastTimer: null,
  };

  function showUnifiedActionToast(msg, isError) {
    const text = String(msg || "").trim();
    if (!text) return;
    if (window.AgyToast && typeof window.AgyToast.show === "function") {
      try {
        window.AgyToast.show(text, isError ? "error" : "success");
        return;
      } catch (_) {}
    }
    ensureStyles();
    if (projModalState.toastTimer) {
      clearTimeout(projModalState.toastTimer);
      projModalState.toastTimer = null;
    }
    let el = document.getElementById("mgy-global-action-toast");
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-global-action-toast";
      el.setAttribute("data-mgy-ai-ui", "1");
      el.setAttribute("role", "status");
      el.addEventListener("click", () => {
        if (projModalState.toastTimer) {
          clearTimeout(projModalState.toastTimer);
          projModalState.toastTimer = null;
        }
        el.remove();
      });
      document.body.appendChild(el);
    }
    el.className = isError ? "is-error" : "is-success";
    el.textContent = text;
    projModalState.toastTimer = setTimeout(() => {
      projModalState.toastTimer = null;
      if (el && el.isConnected) el.remove();
    }, 3000);
  }

  function projText(zh, zht, en, ja, tr) {
    return IS_TR ? (tr || en) : (IS_EN ? en : (IS_JA ? ja : (IS_ZH_HANT ? zht : zh)));
  }

  function projShortenDisplayPath(raw) {
    const clean = String(raw || "").trim();
    if (!clean) return "";
    const m = clean.match(/^\/(?:Users|home)\/[^/]+(\/.*)?$/);
    return m ? ("~" + (m[1] || "")) : clean;
  }

  function projBaseName(raw) {
    const clean = String(raw || "").trim().replace(/\/+$/, "");
    if (!clean) return "";
    const idx = clean.lastIndexOf("/");
    return idx >= 0 ? clean.slice(idx + 1) : clean;
  }

  function projDirName(raw) {
    const clean = String(raw || "").trim().replace(/\/+$/, "");
    if (!clean || clean === "/") return clean || "";
    const idx = clean.lastIndexOf("/");
    return idx <= 0 ? "/" : clean.slice(0, idx);
  }

  function projJoinPath(parent, child) {
    const p = String(parent || "").trim().replace(/\/+$/, "");
    const c = String(child || "").trim().replace(/^\/+|\/+$/g, "");
    if (!p) return c;
    if (!c) return p;
    return p + "/" + c;
  }

  const MGY_SVG_FOLDER = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>';
  const MGY_SVG_FOLDER_PLUS = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><line x1="12" y1="11" x2="12" y2="17"/><line x1="9" y1="14" x2="15" y2="14"/></svg>';
  const MGY_SVG_CLOSE = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
  const MGY_SVG_CLOSE_SM = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
  const MGY_SVG_UP = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="19" x2="12" y2="5"/><polyline points="5 12 12 5 19 12"/></svg>';
  const MGY_SVG_CHEV_RIGHT = '<svg class="mgy-proj-dir-chev" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>';

  function closeProjectOverlayModals() {
    projModalState.openSeq++;
    let closed = false;
    ["mgy-project-edit-backdrop", "mgy-project-create-backdrop"].forEach((id) => {
      const el = document.getElementById(id);
      if (el) {
        el.remove();
        closed = true;
      }
    });
    return closed;
  }

  function currentProjectRouteKey() {
    const { gw, node } = currentMetaRoute();
    return JSON.stringify([gw, node]);
  }

  function requireProjectRoute(key) {
    if (key !== currentProjectRouteKey()) {
      throw new Error(projText("网关或节点已切换", "閘道或節點已切換", "Gateway or node changed", "ゲートウェイまたはノードが変更されました", "Ağ geçidi veya düğüm değişti"));
    }
  }

  function cachedGatewayProjects() {
    return projModalState.cachedRoute === currentProjectRouteKey() &&
      Date.now() - projModalState.cachedProjectsAt < 5000 ? projModalState.cachedProjects : null;
  }

  window.addEventListener("mgy:projects-changed", () => {
    projModalState.listSeq++;
    projModalState.cachedProjects = null;
    projModalState.cachedProjectsAt = 0;
  });

  async function fetchGatewayProjectsListSafe(force) {
    const cached = !force && cachedGatewayProjects();
    if (cached) return cached;
    const route = currentProjectRouteKey();
    const seq = ++projModalState.listSeq;
    try {
      const res = await fetch("/gateway/projects", { credentials: "same-origin" });
      if (!res.ok) return [];
      const data = await res.json();
      if (seq !== projModalState.listSeq || currentProjectRouteKey() !== route) return [];
      const list = Array.isArray(data) ? data : [];
      projModalState.cachedProjects = list;
      projModalState.cachedProjectsAt = Date.now();
      projModalState.cachedRoute = route;
      return list;
    } catch (_) {
      return [];
    }
  }

  function matchLocalProjectFromList(list, hintId, hintName) {
    if (!Array.isArray(list) || list.length === 0) return null;
    const id = String(hintId || "").trim();
    if (id) {
      return list.find((p) => p && String(p.id || "").trim() === id) || null;
    }
    const name = String(hintName || "").trim().toLowerCase();
    if (name) {
      const byName = list.filter((p) => p && (
        String(p.name || "").trim().toLowerCase() === name ||
        String(p.alias || "").trim().toLowerCase() === name
      ));
      if (byName.length === 1) return byName[0];
    }
    return null;
  }

  async function fetchGatewayDirsSafe(dirPath) {
    const q = dirPath ? ("?path=" + encodeURIComponent(dirPath)) : "";
    const res = await fetch("/gateway/fs/dirs" + q, { credentials: "same-origin" });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
    return data;
  }

  function closeNativeSettingsSilently() {
    const container = document.querySelector(".settings-modal-container");
    if (!container) return;
    const closeBtn = container.querySelector('button[data-autofocus="true"], button[aria-label*="Close"], button[aria-label*="关闭"], button[aria-label*="關閉"], button[aria-label*="閉じる"]');
    if (closeBtn) {
      try { closeBtn.click(); } catch (_) {}
    } else {
      try {
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true }));
      } catch (_) {}
    }
  }

  async function openAntigravityProjectEditModal(projectOrHint) {
    ensureStyles();
    ensureCornerRadiusVars();
    closeProjectOverlayModals();

    const hintId = (projectOrHint && typeof projectOrHint === "object" && projectOrHint.id) ? String(projectOrHint.id).trim() : "";
    const hintName = typeof projectOrHint === "string"
      ? projectOrHint.trim()
      : ((projectOrHint && typeof projectOrHint === "object" && projectOrHint.name) ? String(projectOrHint.name).trim() : "");

    const openSeq = projModalState.openSeq;
    const projectRoute = currentProjectRouteKey();
    const allProjects = await fetchGatewayProjectsListSafe(true);
    if (projModalState.openSeq !== openSeq || projectRoute !== currentProjectRouteKey()) return;
    const project = matchLocalProjectFromList(allProjects, hintId, hintName);

    if (!project || !project.id) {
      showUnifiedActionToast(projText("未找到可编辑的本地项目", "未找到可編輯的本機專案", "Project not found", "プロジェクトが見つかりません"), true);
      return;
    }

    const origName = String(project.name || projBaseName(project.path) || "").trim();
    const origRoots = (Array.isArray(project.rootPaths) && project.rootPaths.length > 0)
      ? project.rootPaths.map((r) => String(r || "").trim()).filter(Boolean)
      : (project.path ? [String(project.path).trim()] : []);
    const state = {
      name: origName,
      rootPaths: origRoots.slice(),
      pickerOpen: false,
      pickerPath: "",
      pickerParent: "",
      pickerCanGoUp: false,
      pickerSeq: 0,
      recommendedDirs: [],
      confirmingDelete: false,
      confirmTimer: null,
      saving: false,
    };

    const bd = document.createElement("div");
    bd.id = "mgy-project-edit-backdrop";
    bd.className = "mgy-proj-backdrop";
    bd.setAttribute("data-mgy-ai-ui", "1");
    bd.setAttribute("role", "dialog");
    bd.setAttribute("aria-modal", "true");
    bd.innerHTML = `
      <div class="mgy-proj-card is-edit" data-testid="mgy-project-edit-modal">
        <div class="mgy-proj-head is-center">
          <h2 class="mgy-proj-title">${esc(projText("编辑项目", "編輯專案", "Edit Project", "プロジェクトを編集", "Projeyi Düzenle"))}</h2>
          <button type="button" class="mgy-proj-close" data-pe-close aria-label="${esc(projText("关闭弹窗", "關閉彈窗", "Close dialog", "閉じる", "Kapat"))}">${MGY_SVG_CLOSE}</button>
        </div>

        <div class="mgy-proj-combo">
          <span class="mgy-proj-combo-prefix">${MGY_SVG_FOLDER}</span>
          <input type="text" class="mgy-proj-combo-input" data-pe-name maxlength="120" autocomplete="off" placeholder="${esc(projText("请输入项目名称", "請輸入專案名稱", "Project name", "プロジェクト名", "Proje adı"))}" value="${esc(origName)}" />
        </div>

        <div class="mgy-proj-field">
          <span class="mgy-proj-label">${esc(projText("源文件夹", "來源資料夾", "Source Folders", "ソースフォルダ", "Kaynak Klasörler"))}</span>
          <div class="mgy-proj-list-card">
            <div data-pe-folders></div>
            <button type="button" class="mgy-proj-add-row" data-pe-add-toggle>
              ${MGY_SVG_FOLDER_PLUS}
              <span>${esc(projText("添加文件夹", "新增資料夾", "Add Folder", "フォルダを追加", "Klasör Ekle"))}</span>
            </button>
            <div data-pe-picker style="display:none;">
              <div class="mgy-proj-browser-head">
                <div class="mgy-proj-path-row">
                  <div class="mgy-proj-path-wrap">
                    ${MGY_SVG_FOLDER}
                    <input type="text" class="mgy-proj-path-input" data-pe-picker-input placeholder="~/Code" autocomplete="off" />
                  </div>
                  <button type="button" class="mgy-proj-btn mgy-proj-btn-secondary is-compact" data-pe-picker-up>${MGY_SVG_UP}<span>${esc(projText("上一级", "上一層", "Up", "上へ", "Üst"))}</span></button>
                  <button type="button" class="mgy-proj-btn mgy-proj-btn-primary is-compact" data-pe-picker-add-cur>${esc(projText("添加当前", "新增目前", "Add Here", "ここを追加", "Ekle"))}</button>
                </div>
                <div class="mgy-proj-chips" data-pe-picker-chips></div>
              </div>
              <div class="mgy-proj-dirs-list is-compact" data-pe-picker-dirs></div>
            </div>
          </div>
          <button type="button" class="mgy-proj-settings-link" data-pe-open-settings>
            <span>${esc(projText("在设置中心管理该项目插件与技能 →", "在設定中心管理此專案外掛與技能 →", "Manage project plugins & skills in Settings →", "設定センターでプラグインとスキルを管理 →", "Ayarlar'da eklenti ve becerileri yönet →"))}</span>
          </button>
        </div>

        <div class="mgy-proj-foot is-split">
          <button type="button" class="mgy-proj-btn mgy-proj-btn-danger-soft" data-pe-delete>${esc(projText("移除本地项目", "移除本機專案", "Remove Local Project", "ローカルプロジェクトを削除", "Yerel Projeyi Kaldır"))}</button>
          <div class="mgy-proj-foot-right">
            <button type="button" class="mgy-proj-btn mgy-proj-btn-secondary" data-pe-cancel>${esc(projText("取消", "取消", "Cancel", "キャンセル", "İptal"))}</button>
            <button type="button" class="mgy-proj-btn mgy-proj-btn-primary" data-pe-save disabled>${esc(projText("保存", "儲存", "Save", "保存", "Kaydet"))}</button>
          </div>
        </div>
      </div>
    `;

    const nameInput = bd.querySelector("[data-pe-name]");
    const foldersBox = bd.querySelector("[data-pe-folders]");
    const addToggle = bd.querySelector("[data-pe-add-toggle]");
    const pickerEl = bd.querySelector("[data-pe-picker]");
    const pickerInput = bd.querySelector("[data-pe-picker-input]");
    const pickerUp = bd.querySelector("[data-pe-picker-up]");
    const pickerAddCur = bd.querySelector("[data-pe-picker-add-cur]");
    const pickerChips = bd.querySelector("[data-pe-picker-chips]");
    const pickerDirs = bd.querySelector("[data-pe-picker-dirs]");
    const saveBtn = bd.querySelector("[data-pe-save]");
    const delBtn = bd.querySelector("[data-pe-delete]");
    const settingsLink = bd.querySelector("[data-pe-open-settings]");

    const cleanup = () => {
      if (state.confirmTimer) clearTimeout(state.confirmTimer);
      bd.remove();
    };

    const syncSave = () => {
      const n = String(nameInput.value || "").trim();
      const sameName = n === origName;
      const sameRoots = state.rootPaths.length === origRoots.length && state.rootPaths.every((p, i) => p === origRoots[i]);
      saveBtn.disabled = state.saving || !n || state.rootPaths.length === 0 || (sameName && sameRoots);
    };

    const renderFolders = () => {
      foldersBox.innerHTML = "";
      const canRm = state.rootPaths.length > 1;
      state.rootPaths.forEach((fp, idx) => {
        const row = document.createElement("div");
        row.className = "mgy-proj-folder-row";
        row.innerHTML = `
          <span style="color:var(--muted-foreground, var(--mgy-ink-3));display:inline-flex;">${MGY_SVG_FOLDER}</span>
          <div class="mgy-proj-folder-info">
            <div class="mgy-proj-folder-name">${esc(projBaseName(fp) || fp)}</div>
            <div class="mgy-proj-folder-path">${esc(projShortenDisplayPath(fp))}</div>
          </div>
        `;
        const rm = document.createElement("button");
        rm.type = "button";
        rm.className = "mgy-proj-folder-rm";
        rm.disabled = !canRm || state.saving;
        rm.innerHTML = MGY_SVG_CLOSE_SM;
        rm.addEventListener("click", () => {
          if (state.rootPaths.length <= 1 || state.saving) return;
          state.rootPaths.splice(idx, 1);
          renderFolders();
          syncSave();
        });
        row.appendChild(rm);
        foldersBox.appendChild(row);
      });
    };

    const browseInline = async (targetPath) => {
      state.pickerSeq += 1;
      const seq = state.pickerSeq;
      try {
        requireProjectRoute(projectRoute);
        const data = await fetchGatewayDirsSafe(targetPath);
        requireProjectRoute(projectRoute);
        if (!bd.isConnected || state.pickerSeq !== seq) return;
        if (Array.isArray(data.recommendedDirs) && data.recommendedDirs.length > 0) {
          state.recommendedDirs = data.recommendedDirs;
        }
        state.pickerPath = String(data.currentPath || data.defaultDir || targetPath || "");
        state.pickerParent = String(data.parentPath || "");
        state.pickerCanGoUp = Boolean(data.canGoUp);
        pickerInput.value = state.pickerPath;
        pickerUp.disabled = !state.pickerCanGoUp;

        pickerChips.innerHTML = "";
        state.recommendedDirs.slice(0, 5).forEach((d) => {
          if (!d || !d.path) return;
          const chip = document.createElement("button");
          chip.type = "button";
          chip.className = "mgy-proj-chip" + (d.path === state.pickerPath ? " is-active" : "");
          chip.textContent = d.label || d.name || projBaseName(d.path);
          chip.addEventListener("click", () => browseInline(d.path));
          pickerChips.appendChild(chip);
        });

        pickerDirs.innerHTML = "";
        const entries = Array.isArray(data.entries) ? data.entries : [];
        if (entries.length === 0) {
          pickerDirs.innerHTML = `<div class="mgy-proj-dir-empty">${esc(projText("此目录下无子文件夹，可点击上方「添加当前」", "此目錄下無子資料夾，可點擊上方「新增目前」", "No subfolders — click Add Here above", "サブフォルダなし", "Alt klasör yok"))}</div>`;
          return;
        }
        entries.forEach((ent) => {
          const row = document.createElement("button");
          row.type = "button";
          row.className = "mgy-proj-dir-row";
          const badge = ent.isGitRepo ? "Git" : (ent.isProject ? projText("项目", "專案", "Project", "プロジェクト", "Proje") : "");
          row.innerHTML = `
            <span class="mgy-proj-dir-main">
              <span style="color:var(--muted-foreground, var(--mgy-ink-3));display:inline-flex;">${MGY_SVG_FOLDER}</span>
              <span class="mgy-proj-dir-name">${esc(ent.name)}</span>
            </span>
            <span class="mgy-proj-dir-meta">
              ${badge ? `<span class="mgy-proj-dir-badge">${esc(badge)}</span>` : ""}
              ${MGY_SVG_CHEV_RIGHT}
            </span>
          `;
          row.addEventListener("click", () => browseInline(ent.path));
          pickerDirs.appendChild(row);
        });
      } catch (err) {
        if (!bd.isConnected || state.pickerSeq !== seq) return;
        showUnifiedActionToast(projText("无法读取目录：", "無法讀取目錄：", "Failed to read folder: ", "ディレクトリ読込失敗: ") + err.message, true);
      }
    };

    const addFolder = (p) => {
      const clean = String(p || "").trim();
      if (!clean) return;
      if (state.rootPaths.includes(clean)) {
        showUnifiedActionToast(projText("该文件夹已在源文件夹列表中", "此資料夾已在來源資料夾清單中", "Folder already added", "すでに追加されています"), true);
        return;
      }
      state.rootPaths.push(clean);
      state.pickerOpen = false;
      pickerEl.style.display = "none";
      addToggle.classList.remove("is-open");
      renderFolders();
      syncSave();
    };

    addToggle.addEventListener("click", () => {
      state.pickerOpen = !state.pickerOpen;
      pickerEl.style.display = state.pickerOpen ? "block" : "none";
      addToggle.classList.toggle("is-open", state.pickerOpen);
      if (state.pickerOpen) {
        const startDir = state.rootPaths[0] ? projDirName(state.rootPaths[0]) : "";
        browseInline(startDir);
      }
    });
    pickerInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) {
        e.preventDefault();
        browseInline(pickerInput.value.trim());
      }
    });
    pickerUp.addEventListener("click", () => {
      if (state.pickerCanGoUp && state.pickerParent) browseInline(state.pickerParent);
    });
    pickerAddCur.addEventListener("click", () => addFolder(pickerInput.value.trim() || state.pickerPath));

    settingsLink.addEventListener("click", () => {
      projModalState.allowNativeUntil = Date.now() + 6000;
      cleanup();
      openCockpitModal({ topTab: "antigravity", agSubMode: "projects", projectName: origName });
    });

    nameInput.addEventListener("input", syncSave);
    nameInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing && !saveBtn.disabled) {
        e.preventDefault();
        saveBtn.click();
      }
    });

    saveBtn.addEventListener("click", async () => {
      if (state.saving || saveBtn.disabled) return;
      const nextName = String(nameInput.value || "").trim();
      if (!nextName || state.rootPaths.length === 0) return;
      state.saving = true;
      syncSave();
      try {
        requireProjectRoute(projectRoute);
        const res = await fetch("/gateway/projects/update", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id: project.id, name: nextName, rootPaths: state.rootPaths }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || data.error) throw new Error(data.error || ("HTTP " + res.status));
        cleanup();
        window.dispatchEvent(new CustomEvent("mgy:projects-changed"));
        showUnifiedActionToast(projText("项目已更新", "專案已更新", "Project updated", "プロジェクトを更新しました"), false);
      } catch (err) {
        state.saving = false;
        syncSave();
        showUnifiedActionToast(projText("保存项目失败：", "儲存專案失敗：", "Failed to save project: ", "保存失敗: ") + err.message, true);
      }
    });

    delBtn.addEventListener("click", async () => {
      if (state.saving) return;
      if (!state.confirmingDelete) {
        state.confirmingDelete = true;
        delBtn.classList.add("is-confirming");
        delBtn.textContent = projText("确认移除？(不删文件)", "確認移除？(不刪檔案)", "Confirm Remove? (Files Kept)", "削除を確認？(ファイル保持)", "Kaldırmayı Onayla?");
        state.confirmTimer = setTimeout(() => {
          state.confirmingDelete = false;
          delBtn.classList.remove("is-confirming");
          delBtn.textContent = projText("移除本地项目", "移除本機專案", "Remove Local Project", "ローカルプロジェクトを削除", "Yerel Projeyi Kaldır");
        }, 3500);
        return;
      }
      if (state.confirmTimer) clearTimeout(state.confirmTimer);
      state.saving = true;
      delBtn.disabled = true;
      syncSave();
      try {
        requireProjectRoute(projectRoute);
        const res = await fetch("/gateway/projects/delete", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id: project.id }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || data.error) throw new Error(data.error || ("HTTP " + res.status));
        cleanup();
        window.dispatchEvent(new CustomEvent("mgy:projects-changed"));
        showUnifiedActionToast(projText("已移除本地项目", "已移除本機專案", "Removed local project", "ローカルプロジェクトを削除しました"), false);
      } catch (err) {
        state.saving = false;
        delBtn.disabled = false;
        syncSave();
        showUnifiedActionToast(projText("移除本地项目失败：", "移除本機專案失敗：", "Failed to remove project: ", "削除失敗: ") + err.message, true);
      }
    });

    bd.querySelector("[data-pe-close]").addEventListener("click", cleanup);
    bd.querySelector("[data-pe-cancel]").addEventListener("click", cleanup);
    bd.addEventListener("click", (ev) => {
      if (ev.target === bd) cleanup();
    });

    renderFolders();
    syncSave();
    document.body.appendChild(bd);
    requestAnimationFrame(() => {
      bd.classList.add("is-open");
      try { nameInput.focus(); nameInput.select(); } catch (_) {}
    });
  }

  function openAntigravityNewProjectModal(opts) {
    ensureStyles();
    ensureCornerRadiusVars();
    closeProjectOverlayModals();

    const projectRoute = currentProjectRouteKey();
    const cfg = opts && typeof opts === "object" ? opts : {};
    const state = {
      mode: "create",
      currentPath: "",
      parentPath: "",
      canGoUp: false,
      recommendedDirs: [],
      browseSeq: 0,
      saving: false,
    };

    const bd = document.createElement("div");
    bd.id = "mgy-project-create-backdrop";
    bd.className = "mgy-proj-backdrop";
    bd.setAttribute("data-mgy-ai-ui", "1");
    bd.setAttribute("role", "dialog");
    bd.setAttribute("aria-modal", "true");
    bd.innerHTML = `
      <div class="mgy-proj-card is-create" data-testid="mgy-project-create-modal">
        <div class="mgy-proj-head">
          <div>
            <h2 class="mgy-proj-title">${esc(projText("新建项目", "新建專案", "New Project", "新規プロジェクト", "Yeni Proje"))}</h2>
            <p class="mgy-proj-sub">${esc(projText("创建新的本地目录或导入已有目录作为项目", "建立新的本機目錄或匯入已有目錄作為專案", "Create a new local folder or import an existing directory as a project", "新しいローカルフォルダを作成または既存ディレクトリを追加", "Yeni klasör oluşturun veya mevcut klasörü ekleyin"))}</p>
          </div>
          <button type="button" class="mgy-proj-close" data-pc-close aria-label="${esc(projText("关闭弹窗", "關閉彈窗", "Close dialog", "閉じる", "Kapat"))}">${MGY_SVG_CLOSE}</button>
        </div>

        <div class="mgy-proj-seg" role="tablist">
          <button type="button" class="mgy-proj-seg-btn is-active" data-pc-mode="create" role="tab" aria-selected="true">${esc(projText("新建文件夹", "新建資料夾", "Create Folder", "新規フォルダ", "Klasör Oluştur"))}</button>
          <button type="button" class="mgy-proj-seg-btn" data-pc-mode="existing" role="tab" aria-selected="false">${esc(projText("选择已有目录", "選擇已有目錄", "Existing Folder", "既存ディレクトリ", "Mevcut Klasör"))}</button>
        </div>

        <div class="mgy-proj-field" data-pc-name-group>
          <span class="mgy-proj-label">${esc(projText("项目名称", "專案名稱", "Project Name", "プロジェクト名", "Proje Adı"))}</span>
          <div class="mgy-proj-combo">
            <span class="mgy-proj-combo-prefix">${MGY_SVG_FOLDER}</span>
            <input type="text" class="mgy-proj-combo-input" data-pc-name maxlength="120" autocomplete="off" placeholder="${esc(projText("例如：my-new-project", "例如：my-new-project", "e.g. my-new-project", "例: my-new-project", "örn. my-new-project"))}" />
          </div>
          <div class="mgy-proj-preview" data-pc-preview></div>
        </div>

        <div class="mgy-proj-field">
          <span class="mgy-proj-label" data-pc-loc-label>${esc(projText("存放位置", "存放位置", "Location", "保存先", "Konum"))}</span>
          <div class="mgy-proj-list-card">
            <div class="mgy-proj-browser-head">
              <div class="mgy-proj-path-row">
                <div class="mgy-proj-path-wrap">
                  <span style="color:var(--muted-foreground, var(--mgy-ink-3));display:inline-flex;">${MGY_SVG_FOLDER}</span>
                  <input type="text" class="mgy-proj-path-input" data-pc-path-input placeholder="~/Code" autocomplete="off" />
                </div>
                <button type="button" class="mgy-proj-btn mgy-proj-btn-secondary is-compact" data-pc-up disabled>${MGY_SVG_UP}<span>${esc(projText("上一级", "上一層", "Up", "上へ", "Üst"))}</span></button>
              </div>
              <div class="mgy-proj-chips" data-pc-chips></div>
            </div>
            <div class="mgy-proj-dirs-list" data-pc-dirs></div>
          </div>
        </div>

        <div class="mgy-proj-foot">
          <button type="button" class="mgy-proj-btn mgy-proj-btn-secondary" data-pc-cancel>${esc(projText("取消", "取消", "Cancel", "キャンセル", "İptal"))}</button>
          <button type="button" class="mgy-proj-btn mgy-proj-btn-primary" data-pc-confirm disabled>${esc(projText("创建项目", "建立專案", "Create Project", "プロジェクトを作成", "Proje Oluştur"))}</button>
        </div>
      </div>
    `;

    const nameGroup = bd.querySelector("[data-pc-name-group]");
    const nameInput = bd.querySelector("[data-pc-name]");
    const previewEl = bd.querySelector("[data-pc-preview]");
    const locLabel = bd.querySelector("[data-pc-loc-label]");
    const pathInput = bd.querySelector("[data-pc-path-input]");
    const upBtn = bd.querySelector("[data-pc-up]");
    const chipsBox = bd.querySelector("[data-pc-chips]");
    const dirsBox = bd.querySelector("[data-pc-dirs]");
    const confirmBtn = bd.querySelector("[data-pc-confirm]");
    const modeBtns = Array.from(bd.querySelectorAll("[data-pc-mode]"));

    const cleanup = () => bd.remove();

    const syncPreview = () => {
      if (state.mode !== "create") {
        previewEl.textContent = "";
        return;
      }
      const parent = String(pathInput.value || state.currentPath || "").trim();
      const name = String(nameInput.value || "").trim();
      if (!parent && !name) {
        previewEl.textContent = "";
        return;
      }
      const target = name ? projJoinPath(parent || "~", name) : parent;
      const parentBase = parent ? projBaseName(parent) : "";
      if (name && parentBase && parentBase.toLowerCase() === name.toLowerCase()) {
        previewEl.textContent = projText(
          "提示：当前位置已是「" + parentBase + "」，如要导入请切到「选择已有目录」，否则会创建 ",
          "提示：目前位置已是「" + parentBase + "」，如要匯入請切到「選擇已有目錄」，否則會建立 ",
          'Tip: already inside "' + parentBase + '" — switch to "Existing Folder" to import, or this creates ',
          "ヒント: 既に「" + parentBase + "」内です。既存追加は「既存ディレクトリ」へ切替、または新規作成: ",
          'İpucu: Zaten "' + parentBase + '" içindesiniz — içe aktarmak için "Mevcut Klasör" sekmesine geçin: '
        ) + projShortenDisplayPath(target);
      } else {
        previewEl.textContent = projText("将创建于 ", "將建立於 ", "Will create at ", "作成先: ", "Konum: ") + projShortenDisplayPath(target);
      }
    };

    const setMode = (nextMode) => {
      state.mode = nextMode === "existing" ? "existing" : "create";
      const isCreate = state.mode === "create";
      modeBtns.forEach((b) => {
        const active = b.getAttribute("data-pc-mode") === state.mode;
        b.classList.toggle("is-active", active);
        b.setAttribute("aria-selected", String(active));
      });
      nameGroup.style.display = isCreate ? "flex" : "none";
      locLabel.textContent = isCreate
        ? projText("存放位置", "存放位置", "Location", "保存先", "Konum")
        : projText("选择已有目录", "選擇已有目錄", "Select Folder", "ディレクトリを選択", "Klasör Seç");
      confirmBtn.textContent = isCreate
        ? projText("创建项目", "建立專案", "Create Project", "プロジェクトを作成", "Proje Oluştur")
        : projText("添加项目", "新增專案", "Add Project", "プロジェクトを追加", "Proje Ekle");
      syncPreview();
    };

    const browse = async (targetPath) => {
      state.browseSeq += 1;
      const seq = state.browseSeq;
      confirmBtn.disabled = true;
      try {
        requireProjectRoute(projectRoute);
        const data = await fetchGatewayDirsSafe(targetPath);
        requireProjectRoute(projectRoute);
        if (!bd.isConnected || state.browseSeq !== seq) return;
        if (Array.isArray(data.recommendedDirs) && data.recommendedDirs.length > 0) {
          state.recommendedDirs = data.recommendedDirs;
        }
        state.currentPath = String(data.currentPath || data.defaultDir || targetPath || "");
        state.parentPath = String(data.parentPath || "");
        state.canGoUp = Boolean(data.canGoUp);
        pathInput.value = state.currentPath;
        upBtn.disabled = !state.canGoUp;
        syncPreview();

        chipsBox.innerHTML = "";
        state.recommendedDirs.slice(0, 6).forEach((d) => {
          if (!d || !d.path) return;
          const chip = document.createElement("button");
          chip.type = "button";
          chip.className = "mgy-proj-chip" + (d.path === state.currentPath ? " is-active" : "");
          chip.textContent = d.label || d.name || projBaseName(d.path);
          chip.addEventListener("click", () => browse(d.path));
          chipsBox.appendChild(chip);
        });

        dirsBox.innerHTML = "";
        const entries = Array.isArray(data.entries) ? data.entries : [];
        if (entries.length === 0) {
          dirsBox.innerHTML = `<div class="mgy-proj-dir-empty">${esc(projText("此目录下无子文件夹，可直接创建或添加", "此目錄下無子資料夾，可直接建立或新增", "Empty directory — ready to create or add here", "サブフォルダなし", "Alt klasör yok"))}</div>`;
        } else {
          entries.forEach((ent) => {
            const row = document.createElement("button");
            row.type = "button";
            row.className = "mgy-proj-dir-row";
            const badge = ent.isGitRepo ? "Git" : (ent.isProject ? projText("项目", "專案", "Project", "プロジェクト", "Proje") : "");
            row.innerHTML = `
              <span class="mgy-proj-dir-main">
                <span style="color:var(--muted-foreground, var(--mgy-ink-3));display:inline-flex;">${MGY_SVG_FOLDER}</span>
                <span class="mgy-proj-dir-name">${esc(ent.name)}</span>
              </span>
              <span class="mgy-proj-dir-meta">
                ${badge ? `<span class="mgy-proj-dir-badge">${esc(badge)}</span>` : ""}
                ${MGY_SVG_CHEV_RIGHT}
              </span>
            `;
            row.addEventListener("click", () => browse(ent.path));
            dirsBox.appendChild(row);
          });
        }
      } catch (err) {
        if (!bd.isConnected || state.browseSeq !== seq) return;
        showUnifiedActionToast(projText("无法读取目录：", "無法讀取目錄：", "Failed to read folder: ", "ディレクトリ読込失敗: ") + err.message, true);
      } finally {
        if (bd.isConnected && state.browseSeq === seq && !state.saving) {
          confirmBtn.disabled = false;
        }
      }
    };

    const submit = async () => {
      if (state.saving || confirmBtn.disabled) return;
      const basePath = String(pathInput.value || state.currentPath || "").trim();
      if (!basePath) {
        showUnifiedActionToast(projText("请选择有效的存放位置", "請選擇有效的存放位置", "Please choose a folder location", "保存先を選択してください"), true);
        return;
      }
      if (state.mode === "create") {
        const rawName = String(nameInput.value || "").trim();
        if (!rawName) {
          showUnifiedActionToast(projText("请输入新建项目名称", "請輸入新建專案名稱", "Please enter a project name", "プロジェクト名を入力してください"), true);
          try { nameInput.focus(); } catch (_) {}
          return;
        }
        if (rawName === "." || rawName === ".." || /[/\\\0]/.test(rawName)) {
          showUnifiedActionToast(projText("项目名称不能包含斜杠或非法路径字符", "專案名稱不能包含斜線或非法路徑字元", "Project name cannot contain path separators", "不正な文字が含まれています"), true);
          return;
        }
        const parentBase = projBaseName(basePath);
        if (parentBase && parentBase.toLowerCase() === rawName.toLowerCase()) {
          showUnifiedActionToast(
            projText(
              "当前目录已是「" + parentBase + "」，导入已有目录请切到「选择已有目录」避免套娃新建",
              "目前目錄已是「" + parentBase + "」，匯入已有目錄請切到「選擇已有目錄」避免巢狀新建",
              'Current folder is already "' + parentBase + '" — switch to "Existing Folder" to import it',
              "現在のフォルダは既に「" + parentBase + "」です。「既存ディレクトリ」に切り替えて追加してください"
            ),
            true
          );
          return;
        }
        state.saving = true;
        confirmBtn.disabled = true;
        try {
          requireProjectRoute(projectRoute);
          const mkRes = await fetch("/gateway/fs/mkdir", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ parentPath: basePath, name: rawName }),
          });
          const mkData = await mkRes.json().catch(() => ({}));
          if (!mkRes.ok || mkData.error) throw new Error(mkData.error || ("HTTP " + mkRes.status));
          const createdDir = String(mkData.path || projJoinPath(basePath, rawName));

          requireProjectRoute(projectRoute);
          const prjRes = await fetch("/gateway/projects/create", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ path: createdDir, name: rawName, startSession: false }),
          });
          const prjData = await prjRes.json().catch(() => ({}));
          if (!prjRes.ok || prjData.error) throw new Error(prjData.error || ("HTTP " + prjRes.status));
          const projObj = prjData.project || { id: "", name: rawName, path: createdDir };
          cleanup();
          window.dispatchEvent(new CustomEvent("mgy:projects-changed"));
          if (typeof cfg.onCreated === "function") cfg.onCreated(projObj);
          showUnifiedActionToast(projText("已创建项目 ", "已建立專案 ", "Created project ", "プロジェクトを作成しました: ") + (projObj.name || rawName), false);
        } catch (err) {
          state.saving = false;
          confirmBtn.disabled = false;
          showUnifiedActionToast(projText("创建项目失败：", "建立專案失敗：", "Failed to create project: ", "作成失敗: ") + err.message, true);
        }
        return;
      }

      state.saving = true;
      confirmBtn.disabled = true;
      try {
        requireProjectRoute(projectRoute);
        const prjRes = await fetch("/gateway/projects/create", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ path: basePath, startSession: false }),
        });
        const prjData = await prjRes.json().catch(() => ({}));
        if (!prjRes.ok || prjData.error) throw new Error(prjData.error || ("HTTP " + prjRes.status));
        const projObj = prjData.project || { id: "", name: projBaseName(basePath), path: basePath };
        cleanup();
        window.dispatchEvent(new CustomEvent("mgy:projects-changed"));
        if (typeof cfg.onCreated === "function") cfg.onCreated(projObj);
        showUnifiedActionToast(projText("已添加项目 ", "已新增專案 ", "Added project ", "プロジェクトを追加しました: ") + (projObj.name || projBaseName(basePath)), false);
      } catch (err) {
        state.saving = false;
        confirmBtn.disabled = false;
        showUnifiedActionToast(projText("添加项目失败：", "新增專案失敗：", "Failed to add project: ", "追加失敗: ") + err.message, true);
      }
    };

    modeBtns.forEach((b) => b.addEventListener("click", () => setMode(b.getAttribute("data-pc-mode"))));
    nameInput.addEventListener("input", syncPreview);
    nameInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) {
        e.preventDefault();
        submit();
      }
    });
    pathInput.addEventListener("input", syncPreview);
    pathInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) {
        e.preventDefault();
        browse(pathInput.value.trim());
      }
    });
    upBtn.addEventListener("click", () => {
      if (state.canGoUp && state.parentPath) browse(state.parentPath);
    });
    confirmBtn.addEventListener("click", submit);
    bd.querySelector("[data-pc-close]").addEventListener("click", cleanup);
    bd.querySelector("[data-pc-cancel]").addEventListener("click", cleanup);
    bd.addEventListener("click", (ev) => {
      if (ev.target === bd) cleanup();
    });

    document.body.appendChild(bd);
    requestAnimationFrame(() => {
      bd.classList.add("is-open");
      try { nameInput.focus(); } catch (_) {}
    });
    browse("");
  }

  const NATIVE_PROJECT_EDIT_MENU_RE = /^(项目设置|工程项目设置|编辑项目|專案設定|編輯專案|プロジェクト設定|Project Settings|Edit project|Proje Ayarları)$/i;
  const NATIVE_PROJECT_SETTINGS_DESC_RE = /(管理项目文件夹|管理專案資料夾|Manage project folders|プロジェクトのフォルダ|Proje klasörlerini)/i;
  const SIDEBAR_IGNORED_LABELS_RE = /^(新建对话|新建對話|New conversation|自动化|自動化|Automations|插件|外掛|Plugins|任务|任務|Tasks|已完成|Completed|项目|專案|Projects|设置|設定|Settings|更多|More)$/i;

  function captureProjectHintFromSidebarClick(target) {
    if (!target || !target.closest) return;
    const sidebar = target.closest('.bg-sidebar, [data-testid="sidebar"]');
    if (!sidebar) return;
    let node = target.nodeType === 1 ? target : target.parentElement;
    let foundId = "";
    let foundName = "";
    for (let depth = 0; depth < 8 && node && node !== sidebar; depth += 1) {
      if (!foundId && node.getAttribute) {
        const pid = String(node.getAttribute("data-project-id") || "").trim();
        if (pid) foundId = pid;
      }
      if (!foundName && node.querySelectorAll) {
        const cands = node.querySelectorAll("span.truncate, .truncate, span");
        for (let i = 0; i < cands.length; i += 1) {
          const el = cands[i];
          if (el.closest('[data-mgy-ai-ui="1"]')) continue;
          const txt = String(el.textContent || "").trim().split("\n")[0].trim();
          if (!txt || txt.length > 80 || SIDEBAR_IGNORED_LABELS_RE.test(txt)) continue;
          if (/^\d+$/.test(txt)) continue;
          foundName = txt;
          break;
        }
      }
      if (foundId && foundName) break;
      node = node.parentElement;
    }
    if (foundId || foundName) {
      projModalState.lastHintId = foundId;
      projModalState.lastHintName = foundName;
      projModalState.lastHintAt = Date.now();
      projModalState.lastHintRoute = currentProjectRouteKey();
    }
  }

  function extractNativeSettingsProjectHint(container) {
    let urlId = "";
    try {
      const sp = new URLSearchParams(window.location.search || "");
      urlId = String(sp.get("settingsProjectId") || "").trim();
    } catch (_) {}

    let selectedName = "";
    if (container) {
      const side = container.querySelector('.bg-sidebar, [data-testid="settings-sidebar"]');
      if (side) {
        const btns = side.querySelectorAll("button");
        for (let i = 0; i < btns.length; i += 1) {
          const b = btns[i];
          if (typeof isNativeNavBtnSelected === "function" && isNativeNavBtnSelected(b)) {
            const t = String(b.textContent || "").trim().split("\n")[0].trim();
            if (t && !/^(常规|外觀|外观|音色|键盘快捷键|通知|模型与用量|权限|浏览器|环境|General|Appearance|Models|Permissions|Browser|Environments)$/i.test(t)) {
              selectedName = t;
              break;
            }
          }
        }
      }
    }
    const recentHint = Date.now() - projModalState.lastHintAt < 15000 &&
      projModalState.lastHintRoute === currentProjectRouteKey();
    if (!selectedName && recentHint) selectedName = projModalState.lastHintName;
    return {
      id: urlId || (recentHint && selectedName === projModalState.lastHintName ? projModalState.lastHintId : ""),
      name: selectedName,
    };
  }

  function tryInterceptNativeProjectSettingsModal() {
    if (IS_SETTINGS_EMBED_MODE) return;
    if (document.documentElement.getAttribute("data-mgy-native-hosted") === "1") return;
    if (Date.now() < projModalState.allowNativeUntil) return;
    if (projModalState.interceptPending) return;
    if (document.getElementById("mgy-project-edit-backdrop")) return;
    const container = document.querySelector(".settings-modal-container");
    if (!container) return;

    const hint = extractNativeSettingsProjectHint(container);
    const fullText = String(container.textContent || "");
    const looksLikeProjectPage = Boolean(hint.id) || NATIVE_PROJECT_SETTINGS_DESC_RE.test(fullText);
    if (!looksLikeProjectPage) return;

    projModalState.interceptPending = true;
    fetchGatewayProjectsListSafe(false).then((list) => {
      projModalState.interceptPending = false;
      if (document.documentElement.getAttribute("data-mgy-native-hosted") === "1") return;
      if (Date.now() < projModalState.allowNativeUntil) return;
      if (document.getElementById("mgy-project-edit-backdrop")) return;
      if (document.querySelector(".settings-modal-container") !== container) return;

      const freshHint = extractNativeSettingsProjectHint(container);
      const matched = matchLocalProjectFromList(list, freshHint.id, freshHint.name);
      if (!matched) {
        return;
      }
      closeNativeSettingsSilently();
      openAntigravityProjectEditModal(matched);
    }).catch(() => {
      projModalState.interceptPending = false;
    });
  }

  window.__mgyOpenProjectEditModal = openAntigravityProjectEditModal;
  window.__mgyOpenNewProjectModal = openAntigravityNewProjectModal;

  function boot() {
    ensureStyles();
    ensureCornerRadiusVars();
    installGlobalTooltip();
    installGlobalNativeSelectInterceptor();
    fetchGatewayProjectsListSafe(false);
    installOverlayScrollbarGuard();
    mountSidebarButtons();
    syncMobileTitlebarIcons();
    syncMobileFastpickSheet();
    renderSidebarStatusUI();
    renderMainFullscreenButton();
    syncImageViewerPreviewButtons();
    syncNativeMediaModalEnhancements();
    syncAnimatedImagePreviews();
    lastPath = location.pathname;
    lastMetaPollAt = Date.now();
    fetchActiveSessionMeta(true);
    fetchSidebarTrajectories(true);
    pullFileLimitsFromGateway();
    connectEventsSocket();

    window.addEventListener("mgy-drafts-changed", () => {
      renderSidebarStatusUI();
    });
    window.addEventListener("storage", (ev) => {
      if (ev && (ev.key === "inputDrafts" || ev.key === "pinnedProjectIds" || ev.key === "pinned_conversations_order")) {
        renderSidebarStatusUI();
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        fetchSidebarTrajectories(false);
      }
    });

    window.addEventListener("mgy-ai-prefs-updated", () => {
      sessionState.etag = "";
      sessionState.dismissedSugKey = "";
      lastMetaPollAt = Date.now();
      fetchActiveSessionMeta(true);
    });

    if (IS_SETTINGS_EMBED_MODE) {
      document.documentElement.setAttribute("data-mgy-settings-embed", "antigravity");
      const qSub = (() => {
        try {
          const raw = new URLSearchParams(location.search || "").get("ag_sub");
          return raw === "enhanced" || raw === "projects" ? raw : "native";
        } catch (_) {
          return "native";
        }
      })();
      openCockpitModal({ topTab: "antigravity", agSubMode: qSub });
    }

    window.addEventListener("mgy-engines-updated", () => {
      const liveModal = getLiveCockpitModal();
      if (liveModal && cockpitState.topTab === "chatgpt") {
        syncChatGPTEmbedPane(liveModal);
      }
    });
    window.addEventListener("mgy-gateway-meta-updated", (ev) => {
      const d = ev && ev.detail;
      if (d && d.port) {
        cockpitState.gatewayPort = String(d.port);
        const liveModal = getLiveCockpitModal();
        if (liveModal) updateCockpitChrome(liveModal);
      }
    });
    window.addEventListener("message", (ev) => {
      if (!ev || !ev.data || typeof ev.data !== "object") return;
      if (location.origin && ev.origin && ev.origin !== location.origin) return;
      const msg = ev.data;
      if (msg.type === "mgy:sync-theme" && typeof msg.theme === "string") {
        const dark = msg.theme === "dark";
        document.documentElement.classList.toggle("dark", dark);
        document.documentElement.style.colorScheme = dark ? "dark" : "light";
        if (document.body) document.body.classList.toggle("dark", dark);
        return;
      }
      if (msg.type === "mgy:sync-radius" && typeof msg.radius === "number") {
        const r = Math.max(0, Math.min(28, Math.round(msg.radius)));
        document.documentElement.style.setProperty("--agy-radius-field", `${r}px`);
        document.documentElement.style.setProperty("--agy-radius-card", `${Math.min(28, r + 1)}px`);
        document.documentElement.style.setProperty("--agy-radius-panel", `${Math.min(30, r + 3)}px`);
        return;
      }
      if (msg.type === "mgy:settings-navigate" && IS_SETTINGS_EMBED_MODE) {
        const liveModal = getLiveCockpitModal();
        if (liveModal) {
          if (msg.agSubMode) setAntigravitySubMode(liveModal, msg.agSubMode);
          if (msg.subTab) switchUnifiedTopTab(liveModal, "antigravity", { subTab: msg.subTab });
        }
        return;
      }
      if (msg.type === "mgy:admin-meta" && msg.port) {
        cockpitState.gatewayPort = String(msg.port);
        window.__mgyGatewayPort = msg.port;
        const liveModal = getLiveCockpitModal();
        if (liveModal) updateCockpitChrome(liveModal);
        return;
      }
      if (msg.type === "mgy:admin-close" && !IS_SETTINGS_EMBED_MODE) {
        closeCockpitModal();
        return;
      }
      if (msg.type === "mgy:profile-updated" && msg.user && typeof msg.user === "object") {
        if (window.__MGY_AUTH_ME__ && window.__MGY_AUTH_ME__.user) {
          window.__MGY_AUTH_ME__.user = Object.assign({}, window.__MGY_AUTH_ME__.user, msg.user);
          try { window.dispatchEvent(new CustomEvent("mgy-auth-me-updated", { detail: window.__MGY_AUTH_ME__ })); } catch (_) {}
        }
        return;
      }
      if (msg.type === "mgy:admin-updated" && msg.kind === "file-limits" && msg.payload) {
        applyFileLimitStateFromServer(msg.payload);
        syncFileLimitSelects();
        return;
      }
      if (msg.type === "mgy:admin-updated" && (msg.kind === "ui-prefs" || msg.kind === "ui-preferences") && msg.payload) {
        const liveModal = getLiveCockpitModal();
        if (liveModal) {
          setTimeout(() => {
            liveModal.querySelectorAll("iframe.mgy-sc-embed-frame").forEach((fr) => postThemeAndRadiusToFrame(fr));
          }, 30);
        }
      }
    });

    window.addEventListener("resize", () => {
      renderMainFullscreenButton();
      if (sessionState.outlineOpen) renderOutlinePopover();
      if (sessionState.ctxPopoverOpen) renderContextPopover();
      const liveModal = getLiveCockpitModal();
      if (liveModal) {
        syncCockpitNavIndicator(liveModal);
        syncNativeSettingsHostRect(liveModal);
      }
      renderSidebarStatusUI();
    }, { passive: true });

    document.addEventListener("pointerdown", (ev) => {
      if (ev && ev.isPrimary === false) return;
      if (desktopDismissShield) {
        clearDesktopDismissShield();
      }
      desktopShieldSeq += 1;
      const t = ev.target;
      if (mainFullscreenState.active && mainFullscreenState.composerExpanded) {
        mainFullscreenState.outsidePointerDown = !isTargetInsideExpandedComposerSystem(t);
      } else {
        mainFullscreenState.outsidePointerDown = false;
      }
      let closedAny = false;
      if (sessionState.ctxPopoverOpen && t && !t.closest("#mgy-ctx-popover")) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        closedAny = true;
      }
      if (sessionState.outlineOpen && t && !t.closest("#mgy-outline-popover")) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        closedAny = true;
      }
      if (closedAny) {
        armDesktopDismissShield(ev, { ended: false });
      }
    }, true);

    document.addEventListener("mousedown", (ev) => {
      if (!isDesktopShieldActive()) return;
      ev.preventDefault();
      ev.stopPropagation();
      ev.stopImmediatePropagation();
    }, true);

    document.addEventListener("pointerup", swallowDesktopGestureEnd, true);
    document.addEventListener("mouseup", swallowDesktopGestureEnd, true);

    document.addEventListener("click", (ev) => {
      if (isDesktopShieldActive()) {
        ev.preventDefault();
        ev.stopPropagation();
        ev.stopImmediatePropagation();
        clearDesktopDismissShield();
        return;
      }
      const t = ev.target;
      if (t && t.closest && !t.closest('[data-testid="media-modal"]')) {
        const clickableWrap = t.closest('button, [role="button"], [data-testid="media-card-frame"]');
        const clickedImg =
          (String(t.tagName || "").toUpperCase() === "IMG" && t) ||
          (clickableWrap && clickableWrap.querySelector && clickableWrap.querySelector("img"));
        if (clickedImg && isConversationPreviewImage(clickedImg)) {
          const trigger = (clickedImg.closest && clickedImg.closest('button, [role="button"]')) || clickedImg;
          nativeMediaGalleryState.activeBtn = trigger;
          nativeMediaGalleryState.activeScope = resolveMessageImageScope(trigger);
          const list = collectConversationImageTriggers();
          const idx = list.findIndex((item) => item.trigger === trigger);
          if (idx >= 0) {
            nativeMediaGalleryState.activeIndex = idx;
            nativeMediaGalleryState.activeName = list[idx].name;
            nativeMediaGalleryState.activeFromConversation = true;
          } else {
            nativeMediaGalleryState.activeIndex = 0;
            nativeMediaGalleryState.activeName = String((trigger.getAttribute && trigger.getAttribute("aria-label")) || (clickedImg.getAttribute && clickedImg.getAttribute("alt")) || "image");
            nativeMediaGalleryState.activeFromConversation = true;
          }
        } else if (t.closest('[data-testid="mgy-image-preview-btn"], [data-testid="image-file-viewer"]')) {
          nativeMediaGalleryState.activeScope = null;
          nativeMediaGalleryState.activeFromConversation = false;
        }
      }
      if (!nativeHostState.allowNativeClick && !IS_SETTINGS_EMBED_MODE) {
        captureProjectHintFromSidebarClick(t);
        const menuActionBtn = t && t.closest ? t.closest('[role="menuitem"], [role="option"], [data-radix-collection-item], button') : null;
        if (menuActionBtn && !menuActionBtn.closest('[data-mgy-ai-ui="1"]') && !menuActionBtn.closest(".settings-modal-container")) {
          const menuTxt = String(menuActionBtn.textContent || "").trim();
          const insideMenu = Boolean(menuActionBtn.closest('[role="menu"], [data-radix-popper-content-wrapper], [data-radix-menu-content], .agy-overlay'));
          if (insideMenu && NATIVE_PROJECT_EDIT_MENU_RE.test(menuTxt) && projModalState.lastHintRoute === currentProjectRouteKey() && Date.now() - projModalState.lastHintAt < 15000 && (projModalState.lastHintName || projModalState.lastHintId)) {
            const cachedMatch = matchLocalProjectFromList(cachedGatewayProjects(), projModalState.lastHintId, projModalState.lastHintName);
            if (cachedMatch) {
              ev.preventDefault();
              ev.stopPropagation();
              ev.stopImmediatePropagation();
              hideGlobalTooltip();
              try { document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true })); } catch (_) {}
              openAntigravityProjectEditModal(cachedMatch);
              return;
            }
          }
        }
        const nativeSettingsTrigger = isNativeSettingsButton(t);
        if (nativeSettingsTrigger) {
          ev.preventDefault();
          ev.stopPropagation();
          ev.stopImmediatePropagation();
          hideGlobalTooltip();
          openCockpitModal({ topTab: "gateway", subTab: "engines" });
          return;
        }
      }
      if (mainFullscreenState.active && t && t.closest) {
        const auxToggle = t.closest('[data-testid="toggle-aux-sidebar"]');
        if (auxToggle) {
          const revealDocked = mainFullscreenState.auxWasOpenOnEnter;
          setMainPaneMaximized(false);
          if (revealDocked) {
            ev.preventDefault();
            ev.stopPropagation();
            ev.stopImmediatePropagation();
          }
          return;
        }
        const toolbarBtn = t.closest('[data-testid="pane-titlebar-toolbar"] button');
        if (toolbarBtn && toolbarBtn.id !== "mgy-main-fullscreen-btn" && !toolbarBtn.closest('[data-mgy-ai-ui="1"]')) {
          const lbl = String(toolbarBtn.getAttribute("aria-label") || toolbarBtn.getAttribute("data-mgy-tip") || "");
          if (/概览|概覽|overview|概要|genel|artifacts|产物|產物/i.test(lbl)) {
            setMainPaneMaximized(false);
          }
        }
        if (mainFullscreenState.composerExpanded) {
          const sendBtn = t.closest('[data-testid="agent-input-box"] .agy-send-button');
          if (sendBtn && !sendBtn.disabled) {
            setTimeout(() => {
              if (mainFullscreenState.active && mainFullscreenState.composerExpanded) {
                const m = readMainComposerLiveMeta();
                if (!m.draft && m.attachments === 0) setMainComposerExpanded(false);
              }
            }, 260);
          } else if (mainFullscreenState.outsidePointerDown && !isTargetInsideExpandedComposerSystem(t)) {
            mainFullscreenState.outsidePointerDown = false;
            const sel = window.getSelection ? window.getSelection() : null;
            if (!sel || sel.isCollapsed) {
              setMainComposerExpanded(false);
            }
          }
        }
      }
      let closedAny = false;
      if (sessionState.ctxPopoverOpen && t && !t.closest("#mgy-ctx-popover")) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        closedAny = true;
      }
      if (sessionState.outlineOpen && t && !t.closest("#mgy-outline-popover")) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        closedAny = true;
      }
      if (closedAny) {
        ev.preventDefault();
        ev.stopPropagation();
        ev.stopImmediatePropagation();
      }
    }, true);

    document.addEventListener("keydown", (ev) => {
      if ((ev.key === "ArrowLeft" || ev.key === "ArrowRight") && !ev.ctrlKey && !ev.metaKey && !ev.altKey) {
        const nativeModal = document.querySelector('[data-testid="media-modal"]:not(#mgy-builtin-media-modal)');
        if (nativeModal && nativeModal.querySelector('[data-mgy-native-gallery-ui="1"]')) {
          ev.preventDefault();
          ev.stopPropagation();
          if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
          navigateNativeMediaModal(ev.key === "ArrowLeft" ? -1 : 1);
        }
      }
    }, true);

    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter" && !ev.shiftKey && !ev.altKey && !ev.ctrlKey && !ev.metaKey && !ev.isComposing && ev.keyCode !== 229) {
        if (mainFullscreenState.active && mainFullscreenState.composerExpanded && ev.target && ev.target.closest && ev.target.closest('[data-testid="agent-input-box"]')) {
          const ed = ev.target.closest('[contenteditable="true"]');
          if (!ed || ed.getAttribute("aria-expanded") !== "true") {
            setTimeout(() => {
              if (mainFullscreenState.active && mainFullscreenState.composerExpanded) {
                const m = readMainComposerLiveMeta();
                if (!m.draft && m.attachments === 0) setMainComposerExpanded(false);
              }
            }, 260);
          }
        }
        return;
      }
      if (ev.key !== "Escape") return;
      hideGlobalTooltip();
      if (closeProjectOverlayModals()) {
        return;
      }
      if (activeCustomSelect) {
        closeCustomSelectPopover();
        return;
      }
      if (sessionState.ctxPopoverOpen) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        return;
      }
      if (sessionState.outlineOpen) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        return;
      }
      if (cockpitState.confirmSwitchId) {
        cockpitState.confirmSwitchId = "";
        const liveModal = getLiveCockpitModal();
        if (liveModal && cockpitState.tab === "accounts") renderCockpitBody(liveModal, { resetScroll: false });
        return;
      }
      if (document.getElementById("mgy-ange-dismiss-popover")) {
        return;
      }
      const bd = document.getElementById("mgy-pt-backdrop");
      if (bd) {
        closeCockpitModal();
        return;
      }
      if (mainFullscreenState.active && mainFullscreenState.composerExpanded && !ev.isComposing && ev.keyCode !== 229) {
        const box = getMainConversationComposerBox();
        const ed = box && box.querySelector('[contenteditable="true"]');
        if (!ed || ed.getAttribute("aria-expanded") !== "true") {
          setMainComposerExpanded(false);
          return;
        }
      }
      if (sidebarStatusState.filter !== "all") {
        setSidebarFilter("all");
      }
    });

    const unlockAudio = () => {
      try {
        const Ctx = window.AudioContext || window.webkitAudioContext;
        if (Ctx && !audioCtx) audioCtx = new Ctx();
        if (audioCtx && audioCtx.state === "suspended") audioCtx.resume().catch(() => {});
      } catch (_) {}
      document.removeEventListener("pointerdown", unlockAudio);
    };
    document.addEventListener("pointerdown", unlockAudio, { passive: true });

    const obs = new MutationObserver((mutations) => {
      let sawExternal = false;
      for (let i = 0; i < mutations.length; i++) {
        const t = mutations[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"]')) continue;
        sawExternal = true;
        break;
      }
      if (!sawExternal) return;
      invalidateDomTurnsCache();
      // Mount the composer context skeleton & turn nav synchronously before browser paint so controls never jump
      if (!document.getElementById("mgy-main-fullscreen-btn") && document.querySelector(".agy-inset-shell [data-main-content-header] [data-testid=\"pane-titlebar-toolbar\"]")) {
        renderMainFullscreenButton();
      }
      if (!document.getElementById("mgy-composer-ctx-btn") && getActiveCascadeId()) {
        renderComposerContextButton();
      }
      if (!document.getElementById("mgy-titlebar-turn-group") && getActiveCascadeId()) {
        renderTitlebarTurnNav();
      }
      if (document.querySelector('[data-testid="media-modal"]:not(#mgy-builtin-media-modal)')) {
        syncNativeMediaModalEnhancements();
      }
      if (document.querySelector(".settings-modal-container")) {
        tryInterceptNativeProjectSettingsModal();
      }
      onDomActivity();
    });
    obs.observe(document.documentElement, { childList: true, subtree: true });

    setInterval(() => {
      if (document.visibilityState !== "visible") return;
      const wsHealthy = Boolean(eventsBus && eventsBus.isOpen());
      if (!wsHealthy && Date.now() - sidebarStatusState.lastFetchedAt >= 8000) {
        fetchSidebarTrajectories(false);
      }
      if (!getActiveCascadeId()) return;
      const isIdle = (!sessionState.status || sessionState.status.includes("IDLE")) && !sessionState.hasRunningTasks && !sessionState.hasRunningSubagents;
      if (wsHealthy && isIdle) return;
      if (Date.now() - lastMetaPollAt >= 8000) {
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(false);
      }
    }, 8000);

    // Native iOS/Android PWA Shell bridge: back navigation + live theme status-bar sync
    window.__agyHandleBack = function () {
      if (closeProjectOverlayModals()) return true;
      const selPop = document.getElementById("mgy-sc-select-popover");
      if (selPop) {
        if (window.AgySelect && typeof window.AgySelect.close === "function") {
          window.AgySelect.close();
        }
        closeCustomSelectPopover();
        return true;
      }
      const bd = document.getElementById("mgy-pt-backdrop");
      if (bd) { closeCockpitModal(); return true; }
      if (sessionState.ctxPopoverOpen) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        return true;
      }
      if (sessionState.outlineOpen) {
        sessionState.outlineOpen = false;
        renderOutlinePopover();
        return true;
      }
      const draftsPop = document.getElementById("mgy-drafts-popover");
      if (draftsPop && draftsPop.style.display !== "none") {
        const btn = document.getElementById("mgy-drafts-inbox-btn");
        if (btn) btn.click();
        return true;
      }
      const openDialog = document.querySelector('[role="dialog"]:not(#mgy-pt-modal)');
      if (openDialog) {
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true }));
        return true;
      }
      const mobileBack = document.querySelector('[data-testid="mobile-layout"] button[aria-label*="Back"], [data-testid="mobile-layout"] button[aria-label*="返回"]');
      if (mobileBack) {
        mobileBack.click();
        return true;
      }
      return false;
    };
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
