// AnGe-Gravity — Official Antigravity 2.37.0 Workbench Shell, Project Tree & Native Anchored Popovers
(function () {
  const SIDEBAR_COLLAPSED_KEY = "agy_sidebar_collapsed";
  const COMPOSER_COLLAPSED_KEY = "agy_composer_collapsed";
  const HOME_TAB_KEY = "agy_home_tab";
  const COLLAPSED_PROJECTS_KEY = "agy_collapsed_projects";
  const UI_PREFS_STORAGE_KEY = "mgy_ui_prefs_v1";
  const CLICKED_COMPLETED_STORAGE_KEY = "mgy_clicked_completed_v2";
  const DEFAULT_COMPLETED_TASK_DISMISS_MINUTES = 30;
  const MIN_COMPLETED_TASK_DISMISS_MINUTES = -1;
  const MAX_COMPLETED_TASK_DISMISS_MINUTES = 1440;
  const DEFAULT_GLOBAL_CORNER_RADIUS = 18;
  const MIN_GLOBAL_CORNER_RADIUS = 0;
  const MAX_GLOBAL_CORNER_RADIUS = 32;
  const SEND_MESSAGE_SHORTCUT_ENTER = "enter";
  const SEND_MESSAGE_SHORTCUT_MOD_ENTER = "modEnter";
  const DEFAULT_SEND_MESSAGE_SHORTCUT = SEND_MESSAGE_SHORTCUT_ENTER;
  const RECENT_COMPLETION_WINDOW_MS = 24 * 3600 * 1000;
  const COLD_START_AUTO_VIEW_GRACE_MS = 10 * 60 * 1000;
  const SAME_COMPLETION_TOLERANCE_MS = 5000;
  const CLICKED_COMPLETED_PRUNE_MS = 7 * 24 * 3600 * 1000;
  const CLICKED_COMPLETED_MAX_ENTRIES = 200;
  const COMPLETED_DISMISS_TICK_MS = 15000;
  const SPLIT_BREAKPOINT = 700;
  const DEFAULT_PROJECT_PREVIEW_LIMIT = 3;

  const esc = (s) => (typeof escapeHtml === "function"
    ? escapeHtml(s)
    : String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"));
  const tr = (s) => (typeof t === "function" ? t(s) : s);

  const SVG_FOLDER = '<svg class="agy-proj-folder-ico" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"></path></svg>';
  const SVG_CHAT = '<svg class="agy-proj-folder-ico" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path></svg>';
  const SVG_PLUS = '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg>';
  const SVG_MORE = '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="5" r="1.1" fill="currentColor"></circle><circle cx="12" cy="12" r="1.1" fill="currentColor"></circle><circle cx="12" cy="19" r="1.1" fill="currentColor"></circle></svg>';
  const SVG_CHEVRON_DOWN = '<svg class="agy-select-chevron-svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>';
  const SVG_CHECK = '<svg class="agy-select-check-svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>';

  // --- Pure Helpers (exported for unit tests) ---
  function clampCompletedTaskDismissMinutes(raw) {
    if (raw === null || raw === undefined || raw === "") {
      return DEFAULT_COMPLETED_TASK_DISMISS_MINUTES;
    }
    const n = Number(raw);
    if (!Number.isFinite(n)) return DEFAULT_COMPLETED_TASK_DISMISS_MINUTES;
    const rounded = Math.round(n);
    if (rounded < MIN_COMPLETED_TASK_DISMISS_MINUTES) return MIN_COMPLETED_TASK_DISMISS_MINUTES;
    if (rounded > MAX_COMPLETED_TASK_DISMISS_MINUTES) return MAX_COMPLETED_TASK_DISMISS_MINUTES;
    return rounded;
  }

  function clampGlobalCornerRadius(raw) {
    if (raw === null || raw === undefined || raw === "") {
      return DEFAULT_GLOBAL_CORNER_RADIUS;
    }
    const n = Number(raw);
    if (!Number.isFinite(n)) return DEFAULT_GLOBAL_CORNER_RADIUS;
    const rounded = Math.round(n);
    if (rounded < MIN_GLOBAL_CORNER_RADIUS) return MIN_GLOBAL_CORNER_RADIUS;
    if (rounded > MAX_GLOBAL_CORNER_RADIUS) return MAX_GLOBAL_CORNER_RADIUS;
    return rounded;
  }

  function normalizeSendMessageShortcut(raw) {
    const val = typeof raw === "string" ? raw.trim().toLowerCase() : "";
    return val === "modenter" ? SEND_MESSAGE_SHORTCUT_MOD_ENTER : SEND_MESSAGE_SHORTCUT_ENTER;
  }

  function deriveCornerRadiusTokens(rawBase) {
    const base = clampGlobalCornerRadius(rawBase);
    if (base === 0) {
      return { base: 0, field: 0, card: 0, panel: 0, micro: 0 };
    }
    return {
      base,
      field: base,
      card: base + 1,
      panel: base + 3,
      micro: Math.min(8, Math.max(4, Math.round(base * 0.45))),
    };
  }

  function applyGlobalCornerRadius(rawBase, doc) {
    const tokens = deriveCornerRadiusTokens(rawBase);
    const targetDoc = doc || (typeof document !== "undefined" ? document : null);
    const root = targetDoc && targetDoc.documentElement;
    if (root && root.style && typeof root.style.setProperty === "function") {
      root.style.setProperty("--agy-radius-base", `${tokens.base}px`);
      root.style.setProperty("--agy-radius-field", `${tokens.field}px`);
      root.style.setProperty("--agy-radius-card", `${tokens.card}px`);
      root.style.setProperty("--agy-radius-panel", `${tokens.panel}px`);
      root.style.setProperty("--agy-radius-micro", `${tokens.micro}px`);
      if (typeof root.setAttribute === "function") {
        root.setAttribute("data-agy-radius", String(tokens.base));
      }
    }
    return tokens;
  }

  function normalizeUIPrefs(raw) {
    const src = raw && typeof raw === "object" ? raw : {};
    const updatedAt = Number(src.updatedAt);
    return {
      version: Number(src.version) > 0 ? Math.round(Number(src.version)) : 1,
      completedTaskDismissMinutes: clampCompletedTaskDismissMinutes(src.completedTaskDismissMinutes),
      globalCornerRadius: clampGlobalCornerRadius(src.globalCornerRadius),
      sendMessageShortcut: normalizeSendMessageShortcut(src.sendMessageShortcut),
      updatedAt: Number.isFinite(updatedAt) && updatedAt > 0 ? Math.floor(updatedAt) : 0,
    };
  }

  function loadStoredUIPrefs() {
    try {
      const raw = localStorage.getItem(UI_PREFS_STORAGE_KEY);
      if (!raw) return normalizeUIPrefs(null);
      return normalizeUIPrefs(JSON.parse(raw));
    } catch (_) {
      return normalizeUIPrefs(null);
    }
  }

  function saveStoredUIPrefs(prefs) {
    try {
      localStorage.setItem(UI_PREFS_STORAGE_KEY, JSON.stringify(normalizeUIPrefs(prefs)));
    } catch (_) {}
  }

  function normalizeClickedEntry(raw) {
    if (typeof raw === "number") {
      return Number.isFinite(raw) && raw > 0 ? { clickedAt: Math.floor(raw), completedMs: 0 } : null;
    }
    if (raw && typeof raw === "object") {
      const cAt = Number(raw.clickedAt);
      const compMs = Number(raw.completedMs);
      if (Number.isFinite(cAt) && cAt > 0) {
        return {
          clickedAt: Math.floor(cAt),
          completedMs: Number.isFinite(compMs) && compMs > 0 ? Math.floor(compMs) : 0,
        };
      }
    }
    return null;
  }

  function resolveLockedClickMs(rawEntry, completionRefMs) {
    const entry = normalizeClickedEntry(rawEntry);
    if (!entry) return 0;
    if (completionRefMs > 0) {
      if (entry.completedMs > 0) {
        if (Math.abs(entry.completedMs - completionRefMs) > SAME_COMPLETION_TOLERANCE_MS) {
          return 0;
        }
      } else if (entry.clickedAt + SAME_COMPLETION_TOLERANCE_MS < completionRefMs) {
        return 0;
      }
    }
    return entry.clickedAt;
  }

  function pruneClickedCompletedMap(map, nowMs = Date.now(), dismissMinutes = DEFAULT_COMPLETED_TASK_DISMISS_MINUTES) {
    const src = map && typeof map === "object" ? map : {};
    const keepWindowMs = dismissMinutes < 0
      ? Number.POSITIVE_INFINITY
      : Math.max(CLICKED_COMPLETED_PRUNE_MS, (Math.max(0, dismissMinutes) * 60000) + RECENT_COMPLETION_WINDOW_MS);
    const entries = [];
    for (const [id, rawVal] of Object.entries(src)) {
      if (!id) continue;
      const entry = normalizeClickedEntry(rawVal);
      if (!entry) continue;
      if (Number.isFinite(keepWindowMs) && (nowMs - entry.clickedAt) > keepWindowMs) continue;
      entries.push([id, entry]);
    }
    entries.sort((a, b) => b[1].clickedAt - a[1].clickedAt);
    const out = {};
    for (let i = 0; i < Math.min(entries.length, CLICKED_COMPLETED_MAX_ENTRIES); i++) {
      out[entries[i][0]] = entries[i][1];
    }
    return out;
  }

  function loadClickedCompletedMap(dismissMinutes = DEFAULT_COMPLETED_TASK_DISMISS_MINUTES) {
    try {
      const raw = localStorage.getItem(CLICKED_COMPLETED_STORAGE_KEY);
      if (!raw) return {};
      return pruneClickedCompletedMap(JSON.parse(raw), Date.now(), dismissMinutes);
    } catch (_) {
      return {};
    }
  }

  function saveClickedCompletedMap(map, dismissMinutes = DEFAULT_COMPLETED_TASK_DISMISS_MINUTES) {
    const cleaned = pruneClickedCompletedMap(map, Date.now(), dismissMinutes);
    try {
      localStorage.setItem(CLICKED_COMPLETED_STORAGE_KEY, JSON.stringify(cleaned));
    } catch (_) {}
    return cleaned;
  }

  function resolveLocalViewMs(id, getLocalViewMs) {
    if (!id) return 0;
    if (typeof getLocalViewMs === "function") {
      const v = Number(getLocalViewMs(id));
      return Number.isFinite(v) && v > 0 ? v : 0;
    }
    try {
      const stored = localStorage.getItem(`ag_last_view_${id}`);
      const v = stored ? Number(stored) : 0;
      return Number.isFinite(v) && v > 0 ? v : 0;
    } catch (_) {
      return 0;
    }
  }

  function normalizeHomeTab(raw) {
    if (raw === "tasks" || raw === "chats") return "tasks";
    if (raw === "completed") return "completed";
    if (raw === "projects") return "projects";
    return "projects";
  }

  function defaultIsSubagent(item) {
    if (!item || item.isSideQuestion === true) return false;
    const meta = item.trajectoryMetadata;
    if (!meta) return false;
    if (typeof meta.parentConversationId === "string" && meta.parentConversationId.trim()) return true;
    if (meta.isBattleModeFork === true) return true;
    if (meta.subagentSpec || meta.agentScript) return true;
    if (typeof meta.nestingDepth === "number" && meta.nestingDepth > 0) return true;
    return false;
  }

  function defaultIsNeedsAction(item) {
    if (!item) return false;
    if (item.needsInput) return true;
    if (Array.isArray(item.waitingSteps) && item.waitingSteps.length > 0) return true;
    const st = String(item.status || "").toUpperCase();
    return st.includes("WAITING");
  }

  function defaultIsRunning(item, isNeedsActionFn = defaultIsNeedsAction) {
    if (!item) return false;
    const st = String(item.status || "").toUpperCase();
    if (item.hasError || st === "CASCADE_RUN_STATUS_ERROR" || st === "CASCADE_RUN_STATUS_FAILED") return false;
    if (isNeedsActionFn(item)) return false;
    const hasActiveTasksFromList = Array.isArray(item.runningTasks) && item.runningTasks.some((t) => t && !t.isDaemon);
    const onlyDaemonTasksFromList = Array.isArray(item.runningTasks) && item.runningTasks.length > 0 && !hasActiveTasksFromList;
    const hasNonIdleHint = !onlyDaemonTasksFromList && (Boolean(item.notFullyIdle) || Number(item.backgroundTaskCount || 0) > 0);
    return (
      st === "CASCADE_RUN_STATUS_RUNNING" ||
      st === "CASCADE_RUN_STATUS_BUSY" ||
      st === "CASCADE_RUN_STATUS_CANCELING" ||
      Boolean(item.hasRunningTasks) ||
      hasActiveTasksFromList ||
      Boolean(item.hasRunningSubagents) ||
      Number(item.swarmWorkingCount || 0) > 0 ||
      hasNonIdleHint
    );
  }

  function defaultIsUnread(item, { isRunningFn = defaultIsRunning, isNeedsActionFn = defaultIsNeedsAction, getLocalViewMs } = {}) {
    if (!item) return false;
    if (isRunningFn(item) || isNeedsActionFn(item)) return false;
    if (!item.isSideQuestion && item.annotations?.archived) return false;
    if (item.annotations?.markedAsUnread) return true;
    const lastMod = item.lastModifiedTime ? new Date(item.lastModifiedTime).getTime() : 0;
    if (!lastMod || !Number.isFinite(lastMod)) return false;
    const serverView = item.annotations?.lastUserViewTime ? new Date(item.annotations.lastUserViewTime).getTime() : 0;
    let localView = 0;
    if (typeof getLocalViewMs === "function") {
      localView = Number(getLocalViewMs(item.id)) || 0;
    } else {
      try {
        const stored = localStorage.getItem(`ag_last_view_${item.id}`);
        if (stored) localView = Number(stored) || 0;
      } catch (_) {}
    }
    const effectiveView = Math.max(Number.isFinite(serverView) ? serverView : 0, Number.isFinite(localView) ? localView : 0);
    return lastMod > effectiveView;
  }

  function classifyTasksForTab(conversations, opts = {}) {
    const isSubagentFn = opts.isSubagentFn || (typeof isSubagentSummary === "function" ? isSubagentSummary : defaultIsSubagent);
    const isNeedsActionFn = opts.isNeedsActionFn || (typeof isConversationNeedsAction === "function" ? isConversationNeedsAction : defaultIsNeedsAction);
    const isRunningFn = opts.isRunningFn || (typeof isConversationRunning === "function" ? isConversationRunning : (it) => defaultIsRunning(it, isNeedsActionFn));
    const hasCustomUnreadFn = typeof opts.isUnreadFn === "function";
    const isUnreadFn = opts.isUnreadFn || (typeof isConversationUnread === "function"
      ? isConversationUnread
      : (it) => defaultIsUnread(it, { isRunningFn, isNeedsActionFn, getLocalViewMs: opts.getLocalViewMs }));

    const dismissMinutes = opts.dismissMinutes !== undefined
      ? clampCompletedTaskDismissMinutes(opts.dismissMinutes)
      : (state && state.uiPrefs ? state.uiPrefs.completedTaskDismissMinutes : DEFAULT_COMPLETED_TASK_DISMISS_MINUTES);
    const clickedMap = opts.clickedCompletedAt !== undefined
      ? (opts.clickedCompletedAt || {})
      : ((state && state.clickedCompletedAt) || {});
    const nowMs = Number.isFinite(Number(opts.nowMs)) ? Number(opts.nowMs) : Date.now();

    const inProgress = [];
    const completed = [];
    const completedUnread = [];
    const completedRead = [];
    const completedReadIds = new Set();

    const parseMs = (raw) => {
      if (!raw) return 0;
      if (typeof raw === "number") return Number.isFinite(raw) && raw > 0 ? raw : 0;
      const ms = new Date(raw).getTime();
      return Number.isFinite(ms) && ms > 0 ? ms : 0;
    };
    const toMs = (it) => parseMs(it?.lastModifiedTime);
    const toInProgressSortMs = (it) => (
      parseMs(it?.lastUserInputTime) ||
      parseMs(it?.createdTime) ||
      parseMs(it?.trajectoryMetadata?.createdAt) ||
      parseMs(it?.lastModifiedTime)
    );
    const toCompletedSortMs = (it) => (
      parseMs(it?.completedTime) ||
      parseMs(it?.lastModifiedTime) ||
      parseMs(it?.lastUserInputTime) ||
      parseMs(it?.createdTime) ||
      parseMs(it?.trajectoryMetadata?.createdAt)
    );

    for (const item of conversations || []) {
      if (!item) continue;
      if (item.isSideQuestion === true) continue;
      if (isSubagentFn(item)) continue;
      if (item.annotations?.archived) continue;

      const needsAction = Boolean(isNeedsActionFn(item));
      const running = !needsAction && Boolean(isRunningFn(item));
      if (needsAction || running) {
        inProgress.push(item);
        continue;
      }

      const markedAsUnread = Boolean(item.annotations?.markedAsUnread);
      const lastModMs = toMs(item);
      const serverViewRaw = item.annotations?.lastUserViewTime ? new Date(item.annotations.lastUserViewTime).getTime() : 0;
      const serverViewMs = Number.isFinite(serverViewRaw) && serverViewRaw > 0 ? serverViewRaw : 0;
      const localViewMs = resolveLocalViewMs(item.id, opts.getLocalViewMs);
      const effectiveViewMs = Math.max(serverViewMs, localViewMs);

      const isUnread = hasCustomUnreadFn
        ? Boolean(isUnreadFn(item))
        : (markedAsUnread || (lastModMs > 0 && lastModMs > effectiveViewMs));

      if (isUnread) {
        completedUnread.push(item);
        completed.push(item);
        continue;
      }

      // Already viewed completed task: lock dismiss countdown to first view after completion
      // so repeated opens never extend the timer and revisiting old history never resurrects it.
      if (!markedAsUnread && effectiveViewMs > 0 && effectiveViewMs >= lastModMs) {
        if (dismissMinutes === 0) {
          continue;
        }
        const completionRefMs = toCompletedSortMs(item) || lastModMs;
        const serverFirstViewedMs = parseMs(item.completedFirstViewedTime);
        const lockedClickMs = resolveLockedClickMs(clickedMap[item.id], completionRefMs);

        if (dismissMinutes < 0) {
          const isRecentForNeverDismiss = Boolean(lockedClickMs > 0) ||
            Boolean(serverFirstViewedMs > 0 && (completionRefMs <= 0 || (serverFirstViewedMs - completionRefMs) <= RECENT_COMPLETION_WINDOW_MS)) ||
            (completionRefMs > 0 && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= RECENT_COMPLETION_WINDOW_MS);
          if (isRecentForNeverDismiss) {
            completedRead.push(item);
            completedReadIds.add(item.id);
            completed.push(item);
          }
          continue;
        }

        let anchorViewMs = 0;
        let hasExplicitAnchor = false;
        if (serverFirstViewedMs > 0) {
          anchorViewMs = serverFirstViewedMs;
          hasExplicitAnchor = true;
        } else if (lockedClickMs > 0) {
          anchorViewMs = lockedClickMs;
          hasExplicitAnchor = true;
        } else if (completionRefMs > 0 && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= COLD_START_AUTO_VIEW_GRACE_MS) {
          anchorViewMs = effectiveViewMs;
          hasExplicitAnchor = true;
        }

        if (hasExplicitAnchor && (nowMs - anchorViewMs) < dismissMinutes * 60000) {
          completedRead.push(item);
          completedReadIds.add(item.id);
          completed.push(item);
        }
      }
    }

    const compareInProgressDesc = (a, b) => {
      const diff = toInProgressSortMs(b) - toInProgressSortMs(a);
      if (diff !== 0) return diff;
      const modDiff = toMs(b) - toMs(a);
      if (modDiff !== 0) return modDiff;
      return String(a.id || "").localeCompare(String(b.id || ""));
    };

    const compareCompletedDesc = (a, b) => {
      const diff = toCompletedSortMs(b) - toCompletedSortMs(a);
      if (diff !== 0) return diff;
      return String(a.id || "").localeCompare(String(b.id || ""));
    };

    inProgress.sort(compareInProgressDesc);

    completed.sort(compareCompletedDesc);
    completedUnread.sort(compareCompletedDesc);
    completedRead.sort(compareCompletedDesc);

    return { inProgress, completed, completedUnread, completedRead, completedReadIds };
  }

  function normalizeWorkspaceKey(uriOrPath) {
    return String(uriOrPath || "").trim().replace(/^file:\/\//i, "").replace(/\/+$/, "").toLowerCase();
  }

  function extractWorkspaceInfoFromItem(item) {
    const uri = item?.workspaceUris?.[0] || item?.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
    const cleanPath = String(uri || "").replace(/^file:\/\//i, "").replace(/\/+$/, "");
    const rawName = String(item?.workspaceName || "").trim();
    const isChat = !cleanPath && (!rawName || rawName.toLowerCase() === "chat");
    if (isChat) {
      return { key: "__chat__", name: "Chat", uri: "", path: "", isPure: true };
    }
    const name = rawName || cleanPath.split("/").filter(Boolean).pop() || "Workspace";
    const key = cleanPath ? normalizeWorkspaceKey(cleanPath) : `name:${name.toLowerCase()}`;
    return { key, name, uri: uri || (cleanPath ? `file://${cleanPath}` : ""), path: cleanPath, isPure: false };
  }

  function buildProjectTree(conversations, discoveredProjectsList) {
    const groupsMap = new Map();
    const isNeedsActionFn = typeof isConversationNeedsAction === "function" ? isConversationNeedsAction : defaultIsNeedsAction;
    const isRunningFn = typeof isConversationRunning === "function" ? isConversationRunning : (it) => defaultIsRunning(it, isNeedsActionFn);

    const ensureGroup = (info) => {
      if (!groupsMap.has(info.key)) {
        groupsMap.set(info.key, {
          key: info.key,
          name: info.name,
          uri: info.uri || "",
          path: info.path || "",
          rawId: info.rawId || "",
          isPure: Boolean(info.isPure),
          items: [],
          latestMs: 0,
          hasRunning: false,
        });
      }
      return groupsMap.get(info.key);
    };

    for (const item of conversations || []) {
      if (item.isSideQuestion) continue;
      const info = extractWorkspaceInfoFromItem(item);
      const grp = ensureGroup(info);
      grp.items.push(item);
      if (!item.annotations?.archived && (Boolean(isRunningFn(item)) || Boolean(isNeedsActionFn(item)))) {
        grp.hasRunning = true;
      }
      const modMs = new Date(item.lastModifiedTime || 0).getTime() || 0;
      if (modMs > grp.latestMs) grp.latestMs = modMs;
    }

    for (const p of discoveredProjectsList || []) {
      const cleanPath = String(p.path || p.uri || "").replace(/^file:\/\//i, "").replace(/\/+$/, "");
      if (!cleanPath && !p.name) continue;
      const key = cleanPath ? normalizeWorkspaceKey(cleanPath) : `name:${String(p.name).toLowerCase()}`;
      const existing = groupsMap.get(key);
      const rawId = p.rawId || (p.id && p.id !== p.path ? p.id : "");
      if (existing) {
        if (!existing.path && cleanPath) existing.path = cleanPath;
        if (!existing.uri && (p.uri || cleanPath)) existing.uri = p.uri || `file://${cleanPath}`;
        if (!existing.rawId && rawId) existing.rawId = rawId;
        if (p.name) existing.name = p.name;
      } else {
        ensureGroup({
          key,
          name: p.name || cleanPath.split("/").filter(Boolean).pop() || "Workspace",
          uri: p.uri || (cleanPath ? `file://${cleanPath}` : ""),
          path: cleanPath,
          rawId,
          isPure: false,
        });
      }
    }

    return Array.from(groupsMap.values()).sort((a, b) => {
      if (a.items.length > 0 && b.items.length === 0) return -1;
      if (a.items.length === 0 && b.items.length > 0) return 1;
      if (b.latestMs !== a.latestMs) return b.latestMs - a.latestMs;
      if (a.isPure !== b.isPure) return a.isPure ? 1 : -1;
      return a.name.localeCompare(b.name);
    });
  }

  function formatCompactRelativeTime(iso) {
    if (!iso) return "";
    const diffSec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
    if (!Number.isFinite(diffSec)) return "";
    if (diffSec < 60) return tr("刚刚");
    const m = Math.floor(diffSec / 60);
    if (m < 60) return `${m}m`;
    const h = Math.floor(m / 60);
    if (h < 24) return `${h}h`;
    const d = Math.floor(h / 24);
    if (d < 30) return `${d}d`;
    return `${Math.floor(d / 30)}mo`;
  }

  function loadJsonSet(key) {
    try {
      const raw = JSON.parse(localStorage.getItem(key) || "[]");
      return new Set(Array.isArray(raw) ? raw : []);
    } catch (_) {
      return new Set();
    }
  }

  function saveJsonSet(key, set) {
    try {
      localStorage.setItem(key, JSON.stringify(Array.from(set)));
    } catch (_) {}
  }

  // --- Shell Runtime State ---
  const initialUIPrefs = loadStoredUIPrefs();
  const state = {
    homeTab: (() => {
      try {
        const saved = localStorage.getItem(HOME_TAB_KEY);
        if (saved === "chats") {
          localStorage.setItem(HOME_TAB_KEY, "tasks");
          return "tasks";
        }
        if (saved === "tasks" || saved === "completed" || saved === "projects") return saved;
      } catch (_) {}
      return "projects";
    })(),
    filterMode: "all", // "all" | "running" | "action" | "archived"
    sidebarCollapsed: (() => {
      try { return localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === "1"; } catch (_) { return false; }
    })(),
    composerCollapsed: (() => {
      try { return localStorage.getItem(COMPOSER_COLLAPSED_KEY) === "1"; } catch (_) { return false; }
    })(),
    workspaceFullscreen: false,
    headerTrayExpanded: false,
    collapsedProjects: loadJsonSet(COLLAPSED_PROJECTS_KEY),
    expandedProjectMore: new Set(),
    projectsCache: [],
    remotesCache: [],
    selectedHostLabel: "",
    gitStatus: null,
    changesSummary: null,
    activePopoverTrigger: null,
    dictationRecognition: null,
    dictating: false,
    initialized: false,
    uiPrefs: initialUIPrefs,
    clickedCompletedAt: loadClickedCompletedMap(initialUIPrefs.completedTaskDismissMinutes),
    uiPrefsListeners: new Set(),
    uiPrefsMutationSeq: 0,
    uiPrefsSyncedOnce: false,
    uiPrefsFetchPromise: null,
    uiPrefsPutTimer: null,
    uiPrefsPendingPatch: null,
    completedDismissTimer: null,
    lastVisibleTasksSignature: "",
  };

  // Apply cached global corner radius immediately on script load (0ms fallback alongside index.html inline script)
  applyGlobalCornerRadius(state.uiPrefs.globalCornerRadius);

  function notifyUIPrefsListeners() {
    const snap = { ...state.uiPrefs };
    const tokens = deriveCornerRadiusTokens(snap.globalCornerRadius);
    state.uiPrefsListeners.forEach((fn) => {
      try { fn(snap, tokens); } catch (_) {}
    });
  }

  function refreshConversationListForUIPrefs() {
    if (typeof renderConversationList === "function" && typeof currentTrajectories !== "undefined" && currentTrajectories) {
      renderConversationList(currentTrajectories, { forceReorder: false });
    }
  }

  function collectActiveTrajectoryItems() {
    if (typeof currentTrajectories === "undefined" || !currentTrajectories) return [];
    return Object.entries(currentTrajectories)
      .filter(([, info]) => info && (typeof isSubagentSummary !== "function" || !isSubagentSummary(info)))
      .map(([id, info]) => ({ id, ...info }));
  }

  function computeTasksSignature(classified) {
    const inIds = (classified.inProgress || []).map((it) => it.id).join(",");
    const compIds = (classified.completed || []).map((it) => `${it.id}:${classified.completedReadIds?.has(it.id) ? "r" : "u"}`).join(",");
    return `${inIds}|${compIds}`;
  }

  function stopCompletedDismissTimer() {
    if (state.completedDismissTimer) {
      clearInterval(state.completedDismissTimer);
      state.completedDismissTimer = null;
    }
  }

  function syncCompletedDismissTimer(items) {
    const dismissMinutes = state.uiPrefs.completedTaskDismissMinutes;
    const list = Array.isArray(items) ? items : collectActiveTrajectoryItems();
    const classified = classifyTasksForTab(list);
    state.lastVisibleTasksSignature = computeTasksSignature(classified);
    const needsTimer = dismissMinutes > 0 && classified.completedRead.length > 0;
    if (!needsTimer) {
      stopCompletedDismissTimer();
      return;
    }
    if (state.completedDismissTimer) return;
    if (typeof setInterval !== "function") return;
    state.completedDismissTimer = setInterval(() => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
      const curItems = collectActiveTrajectoryItems();
      const next = classifyTasksForTab(curItems);
      const nextSig = computeTasksSignature(next);
      if (next.completedRead.length === 0 || state.uiPrefs.completedTaskDismissMinutes <= 0) {
        stopCompletedDismissTimer();
      }
      if (nextSig !== state.lastVisibleTasksSignature) {
        state.lastVisibleTasksSignature = nextSig;
        syncTasksTabCount(curItems);
        refreshConversationListForUIPrefs();
      }
    }, COMPLETED_DISMISS_TICK_MS);
  }

  function recordCompletedTaskClick(id, nowMs = Date.now(), completedMs = 0) {
    if (!id) return;
    let compRef = Number.isFinite(Number(completedMs)) && Number(completedMs) > 0 ? Math.floor(Number(completedMs)) : 0;
    if (compRef <= 0 && typeof currentTrajectories !== "undefined" && currentTrajectories && currentTrajectories[id]) {
      const info = currentTrajectories[id];
      const rawComp = info.completedTime || info.lastModifiedTime || info.lastUserInputTime || info.createdTime;
      const parsed = rawComp ? new Date(rawComp).getTime() : 0;
      if (Number.isFinite(parsed) && parsed > 0) compRef = Math.floor(parsed);
    }
    const existingLocked = resolveLockedClickMs(state.clickedCompletedAt[id], compRef);
    if (existingLocked > 0) {
      return;
    }
    const ts = Number.isFinite(Number(nowMs)) ? Math.floor(Number(nowMs)) : Date.now();
    state.clickedCompletedAt = saveClickedCompletedMap(
      { ...state.clickedCompletedAt, [id]: { clickedAt: ts, completedMs: compRef } },
      state.uiPrefs.completedTaskDismissMinutes
    );
  }

  function adoptUIPrefs(nextRaw, { rerenderList = true } = {}) {
    const prev = state.uiPrefs;
    const next = normalizeUIPrefs(nextRaw);
    const radiusChanged = prev.globalCornerRadius !== next.globalCornerRadius;
    const dismissChanged = prev.completedTaskDismissMinutes !== next.completedTaskDismissMinutes;
    const shortcutChanged = prev.sendMessageShortcut !== next.sendMessageShortcut;
    const updatedChanged = prev.updatedAt !== next.updatedAt;
    state.uiPrefs = next;
    saveStoredUIPrefs(next);
    applyGlobalCornerRadius(next.globalCornerRadius);
    if (radiusChanged || dismissChanged || shortcutChanged || updatedChanged) {
      notifyUIPrefsListeners();
    }
    if (dismissChanged && rerenderList) {
      refreshConversationListForUIPrefs();
      syncCompletedDismissTimer();
    }
    return { ...state.uiPrefs };
  }

  async function syncUIPrefsFromGateway({ force = false, rerenderOnChange = true } = {}) {
    if (typeof fetch !== "function") return { ...state.uiPrefs };
    if (state.uiPrefsFetchPromise && !force) return state.uiPrefsFetchPromise;
    const startSeq = state.uiPrefsMutationSeq;
    const req = (async () => {
      try {
        const res = await fetch("/gateway/ui-prefs", { cache: "no-store" });
        if (!res || !res.ok) return { ...state.uiPrefs };
        const data = await res.json();
        if (!data || typeof data !== "object") return { ...state.uiPrefs };
        state.uiPrefsSyncedOnce = true;
        // Never let an older GET clobber a newer local edit in flight
        if (state.uiPrefsMutationSeq !== startSeq) {
          return { ...state.uiPrefs };
        }
        return adoptUIPrefs(data, { rerenderList: rerenderOnChange });
      } catch (_) {
        return { ...state.uiPrefs };
      } finally {
        if (state.uiPrefsFetchPromise === req) {
          state.uiPrefsFetchPromise = null;
        }
      }
    })();
    state.uiPrefsFetchPromise = req;
    return req;
  }

  async function flushPendingUIPrefsPut(expectedSeq) {
    const patch = state.uiPrefsPendingPatch;
    state.uiPrefsPendingPatch = null;
    if (!patch || typeof fetch !== "function") return { ...state.uiPrefs };
    try {
      const res = await fetch("/gateway/ui-prefs", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch),
      });
      if (!res || !res.ok) return { ...state.uiPrefs };
      const data = await res.json();
      if (data && typeof data === "object" && state.uiPrefsMutationSeq === expectedSeq) {
        state.uiPrefsSyncedOnce = true;
        return adoptUIPrefs(data, { rerenderList: true });
      }
    } catch (_) {}
    return { ...state.uiPrefs };
  }

  function updateUIPrefs(patch, { debounceMs = 0 } = {}) {
    if (!patch || typeof patch !== "object") return Promise.resolve({ ...state.uiPrefs });
    const nextPatch = {};
    const merged = { ...state.uiPrefs };
    if (patch.completedTaskDismissMinutes !== undefined) {
      const clamped = clampCompletedTaskDismissMinutes(patch.completedTaskDismissMinutes);
      nextPatch.completedTaskDismissMinutes = clamped;
      merged.completedTaskDismissMinutes = clamped;
    }
    if (patch.globalCornerRadius !== undefined) {
      const clamped = clampGlobalCornerRadius(patch.globalCornerRadius);
      nextPatch.globalCornerRadius = clamped;
      merged.globalCornerRadius = clamped;
    }
    if (patch.sendMessageShortcut !== undefined) {
      const normalized = normalizeSendMessageShortcut(patch.sendMessageShortcut);
      nextPatch.sendMessageShortcut = normalized;
      merged.sendMessageShortcut = normalized;
    }
    if (Object.keys(nextPatch).length === 0) {
      return Promise.resolve({ ...state.uiPrefs });
    }

    state.uiPrefsMutationSeq += 1;
    const mySeq = state.uiPrefsMutationSeq;
    adoptUIPrefs(merged, { rerenderList: true });

    state.uiPrefsPendingPatch = { ...(state.uiPrefsPendingPatch || {}), ...nextPatch };
    if (state.uiPrefsPutTimer) {
      clearTimeout(state.uiPrefsPutTimer);
      state.uiPrefsPutTimer = null;
    }
    if (debounceMs > 0 && typeof setTimeout === "function") {
      return new Promise((resolve) => {
        state.uiPrefsPutTimer = setTimeout(() => {
          state.uiPrefsPutTimer = null;
          flushPendingUIPrefsPut(mySeq).then(resolve);
        }, debounceMs);
      });
    }
    return flushPendingUIPrefsPut(mySeq);
  }

  async function resetUIPrefsToDefaults() {
    state.uiPrefsMutationSeq += 1;
    const mySeq = state.uiPrefsMutationSeq;
    state.uiPrefsPendingPatch = null;
    if (state.uiPrefsPutTimer) {
      clearTimeout(state.uiPrefsPutTimer);
      state.uiPrefsPutTimer = null;
    }
    adoptUIPrefs({
      version: 1,
      completedTaskDismissMinutes: DEFAULT_COMPLETED_TASK_DISMISS_MINUTES,
      globalCornerRadius: DEFAULT_GLOBAL_CORNER_RADIUS,
      sendMessageShortcut: DEFAULT_SEND_MESSAGE_SHORTCUT,
      updatedAt: state.uiPrefs.updatedAt,
    }, { rerenderList: true });

    if (typeof fetch !== "function") return { ...state.uiPrefs };
    try {
      const res = await fetch("/gateway/ui-prefs", { method: "DELETE" });
      if (!res || !res.ok) return { ...state.uiPrefs };
      const data = await res.json();
      if (data && typeof data === "object" && state.uiPrefsMutationSeq === mySeq) {
        state.uiPrefsSyncedOnce = true;
        return adoptUIPrefs(data, { rerenderList: true });
      }
    } catch (_) {}
    return { ...state.uiPrefs };
  }

  function handleGatewayEventsFrame(frame) {
    if (!frame || typeof frame !== "object") return false;
    const remoteUpdatedAt = Number(frame.uiPrefsUpdatedAt || 0);
    if (Number.isFinite(remoteUpdatedAt) && remoteUpdatedAt > 0) {
      if (!state.uiPrefsSyncedOnce || remoteUpdatedAt > state.uiPrefs.updatedAt) {
        syncUIPrefsFromGateway({ force: false, rerenderOnChange: true });
        return true;
      }
      return false;
    }
    if (frame.type === "changed") {
      syncUIPrefsFromGateway({ force: false, rerenderOnChange: true });
      return true;
    }
    return false;
  }

  const AgyUIPrefs = {
    STORAGE_KEY: UI_PREFS_STORAGE_KEY,
    CLICKED_COMPLETED_STORAGE_KEY,
    DEFAULTS: {
      version: 1,
      completedTaskDismissMinutes: DEFAULT_COMPLETED_TASK_DISMISS_MINUTES,
      globalCornerRadius: DEFAULT_GLOBAL_CORNER_RADIUS,
      sendMessageShortcut: DEFAULT_SEND_MESSAGE_SHORTCUT,
    },
    get: () => ({ ...state.uiPrefs }),
    getDerivedRadius: () => deriveCornerRadiusTokens(state.uiPrefs.globalCornerRadius),
    deriveCornerRadiusTokens,
    applyGlobalCornerRadius,
    clampCompletedTaskDismissMinutes,
    clampGlobalCornerRadius,
    normalizeSendMessageShortcut,
    subscribe(fn) {
      if (typeof fn !== "function") return () => {};
      state.uiPrefsListeners.add(fn);
      return () => state.uiPrefsListeners.delete(fn);
    },
    update: updateUIPrefs,
    resetToDefaults: resetUIPrefsToDefaults,
    syncFromGateway: syncUIPrefsFromGateway,
    handleEventsFrame: handleGatewayEventsFrame,
    recordCompletedTaskClick,
    getClickedCompletedAt: () => ({ ...state.clickedCompletedAt }),
    syncCompletedDismissTimer,
  };

  function isSplitLayout() {
    return window.innerWidth >= SPLIT_BREAKPOINT;
  }

  // --- Universal Native Top-Layer Anchored Popover (6px directly above or below trigger) ---
  let _anchoredReqSeq = 0;
  let _anchoredReposition = null;

  function isAnchoredPopoverStillValid(pop, anchorEl, expectedId, reqSeq) {
    if (!pop || reqSeq !== _anchoredReqSeq) return false;
    const isOpen = typeof window !== "undefined" && window.AgyPopover
      ? window.AgyPopover.isOpen(pop)
      : !pop.classList.contains("hidden");
    return Boolean(isOpen && state.activePopoverTrigger === anchorEl && pop.dataset.anchorId === expectedId);
  }

  let _anchoredRepositionCleanup = null;

  function _clearAnchoredReposition() {
    _anchoredReposition = null;
    if (typeof _anchoredRepositionCleanup === "function") {
      try { _anchoredRepositionCleanup(); } catch (_) {}
    }
    _anchoredRepositionCleanup = null;
  }

  function _bindAnchoredReposition(fn) {
    _clearAnchoredReposition();
    _anchoredReposition = fn;
    if (typeof fn !== "function" || typeof window === "undefined") return;
    const onViewport = () => _anchoredReposition?.();
    const t1 = typeof setTimeout === "function" ? setTimeout(onViewport, 160) : 0;
    const t2 = typeof setTimeout === "function" ? setTimeout(onViewport, 340) : 0;
    window.addEventListener?.("resize", onViewport);
    window.visualViewport?.addEventListener?.("resize", onViewport);
    _anchoredRepositionCleanup = () => {
      clearTimeout(t1);
      clearTimeout(t2);
      window.removeEventListener?.("resize", onViewport);
      window.visualViewport?.removeEventListener?.("resize", onViewport);
    };
  }

  function closeAnchoredPopover(opts = {}) {
    _anchoredReqSeq += 1;
    _clearAnchoredReposition();
    const pop = document.getElementById("agy-anchor-popover");
    if (pop) {
      if (!opts.fromPopover && typeof window !== "undefined" && window.AgyPopover) {
        window.AgyPopover.close(pop, { silent: true });
      } else {
        pop.classList.add("hidden");
      }
      pop.replaceChildren();
      pop.style.left = "";
      pop.style.top = "";
      pop.style.bottom = "";
      pop.style.right = "";
      pop.style.maxHeight = "";
      pop.style.width = "";
      pop.dataset.anchorId = "";
    }
    if (state.activePopoverTrigger) {
      state.activePopoverTrigger.setAttribute("aria-expanded", "false");
      state.activePopoverTrigger = null;
    }
  }

  function openAnchoredPopover(anchorEl, html, opts = {}) {
    const pop = document.getElementById("agy-anchor-popover");
    if (!pop || !anchorEl) return null;

    const chatInput = document.getElementById("chat-input");
    if (chatInput && document.activeElement === chatInput) {
      try { chatInput.blur(); } catch (_) {}
    }

    if (typeof dismissWebModelPicker === "function") dismissWebModelPicker();
    if (typeof closeCustomSelect === "function") closeCustomSelect();
    if (typeof window !== "undefined" && window.Phase3?.closePermMenu) {
      window.Phase3.closePermMenu();
    } else {
      document.getElementById("phase3-perm-menu")?.classList.add("hidden");
    }

    const anchorId = opts.id || anchorEl.id || "";
    const isAlreadyOpen = typeof window !== "undefined" && window.AgyPopover
      ? window.AgyPopover.isOpen(pop)
      : !pop.classList.contains("hidden");
    if (isAlreadyOpen && anchorId && pop.dataset.anchorId === anchorId) {
      closeAnchoredPopover();
      return null;
    }
    if (typeof window !== "undefined" && window.AgyPopover?.wasJustDismissedBy?.(pop, anchorEl)) {
      closeAnchoredPopover();
      return null;
    }

    _anchoredReqSeq += 1;

    if (state.activePopoverTrigger && state.activePopoverTrigger !== anchorEl) {
      state.activePopoverTrigger.setAttribute("aria-expanded", "false");
    }

    pop.innerHTML = html;
    pop.dataset.anchorId = anchorId;
    anchorEl.setAttribute("aria-expanded", "true");
    state.activePopoverTrigger = anchorEl;

    const placement = opts.placement || "above";
    const align = opts.align || "start";
    const gap = opts.gap ?? 6;
    const explicitW = opts.width ? Math.min(opts.width, window.innerWidth - 20) : 0;
    if (explicitW) pop.style.width = `${explicitW}px`;
    else pop.style.width = "";

    const fallbackPosition = () => {
      const rect = anchorEl.getBoundingClientRect();
      const popRect = pop.getBoundingClientRect();
      const popW = Math.min(opts.width || popRect.width || 240, window.innerWidth - 20);
      if (opts.width) pop.style.width = `${popW}px`;
      else pop.style.width = "";

      let left = align === "end" ? rect.right - popW : rect.left;
      left = Math.max(10, Math.min(left, window.innerWidth - popW - 10));
      pop.style.left = `${Math.round(left)}px`;
      pop.style.right = "auto";

      if (placement === "above") {
        const vvTop = window.visualViewport ? Math.max(0, window.visualViewport.offsetTop) : 0;
        const spaceAbove = rect.top - vvTop - 16;
        const bottomPx = Math.max(10, window.innerHeight - rect.top + gap);
        pop.style.bottom = `${Math.round(bottomPx)}px`;
        pop.style.top = "auto";
        pop.style.maxHeight = `${Math.max(140, Math.min(380, Math.round(spaceAbove)))}px`;
        pop.style.transformOrigin = align === "end" ? "bottom right" : "bottom left";
      } else {
        const spaceBelow = window.innerHeight - rect.bottom - 16;
        const topPx = Math.max(10, rect.bottom + gap);
        pop.style.top = `${Math.round(topPx)}px`;
        pop.style.bottom = "auto";
        pop.style.maxHeight = `${Math.max(150, Math.min(380, Math.round(spaceBelow)))}px`;
        pop.style.transformOrigin = align === "end" ? "top right" : "top left";
      }
    };

    if (typeof window !== "undefined" && window.AgyPopover) {
      const res = window.AgyPopover.open(pop, {
        anchorEl,
        anchorName: "--agy-anchor-pop",
        placement,
        align,
        onClose: () => closeAnchoredPopover({ fromPopover: true }),
        fallbackPosition,
      });
      if (!res || !res.opened) {
        closeAnchoredPopover();
        return null;
      }
      if (res.usedAnchor) {
        _clearAnchoredReposition();
        pop.style.maxHeight = "";
        pop.style.transformOrigin = `${placement === "above" ? "bottom" : "top"} ${align === "end" ? "right" : "left"}`;
      } else {
        _bindAnchoredReposition(fallbackPosition);
      }
    } else {
      pop.classList.remove("hidden");
      fallbackPosition();
      _bindAnchoredReposition(fallbackPosition);
    }
    return pop;
  }

  // --- Sidebar Collapse & Search ---
  function applySidebarState() {
    const app = document.getElementById("app");
    if (!app) return;
    const isCollapsed = Boolean(state.sidebarCollapsed && isSplitLayout());
    if (isCollapsed) {
      app.setAttribute("data-sidebar-collapsed", "1");
      document.documentElement?.setAttribute("data-sidebar-collapsed", "1");
    } else {
      app.removeAttribute("data-sidebar-collapsed");
      document.documentElement?.removeAttribute("data-sidebar-collapsed");
    }
    const expandBtn = document.getElementById("btn-sidebar-expand");
    if (expandBtn) {
      expandBtn.classList.toggle("hidden", !isCollapsed);
    }
    if (isCollapsed) {
      const chatView = document.getElementById("view-chat");
      if (chatView) {
        chatView.inert = false;
        chatView.style.pointerEvents = "auto";
      }
    } else {
      const chatView = document.getElementById("view-chat");
      if (chatView && chatView.style.pointerEvents === "auto") {
        chatView.style.pointerEvents = "";
      }
    }
  }

  function setSidebarCollapsed(collapsed) {
    state.sidebarCollapsed = Boolean(collapsed);
    try { localStorage.setItem(SIDEBAR_COLLAPSED_KEY, state.sidebarCollapsed ? "1" : "0"); } catch (_) {}
    applySidebarState();
  }

  function applyComposerCollapsedState() {
    const frame = document.getElementById("agy-composer-frame") || document.querySelector(".agy-composer-frame");
    const btn = document.getElementById("btn-composer-collapse");
    const collapsed = Boolean(state.composerCollapsed);
    if (frame) {
      frame.classList.toggle("is-collapsed", collapsed);
      frame.setAttribute("data-collapsed", collapsed ? "1" : "0");
    }
    if (btn) {
      const label = collapsed ? tr("展开对话框") : tr("收缩对话框");
      btn.setAttribute("aria-expanded", collapsed ? "false" : "true");
      btn.setAttribute("title", label);
      btn.setAttribute("aria-label", label);
    }
  }

  function setComposerCollapsed(collapsed, opts = {}) {
    const next = Boolean(collapsed);
    state.composerCollapsed = next;
    if (opts.persist !== false) {
      try { localStorage.setItem(COMPOSER_COLLAPSED_KEY, next ? "1" : "0"); } catch (_) {}
    }
    if (next) {
      const chatInput = document.getElementById("chat-input");
      if (chatInput && document.activeElement === chatInput) {
        try { chatInput.blur(); } catch (_) {}
      }
      if (typeof dismissWebModelPicker === "function") dismissWebModelPicker();
      if (typeof window !== "undefined" && window.Phase3?.closePermMenu) window.Phase3.closePermMenu();
      closeAnchoredPopover();
    }
    applyComposerCollapsedState();
  }

  function toggleComposerCollapsed() {
    setComposerCollapsed(!state.composerCollapsed);
  }

  function syncFullscreenButtons() {
    const active = Boolean(state.workspaceFullscreen && isSplitLayout());
    const label = active ? tr("退出全屏") : tr("全屏展开");
    const btns = typeof document !== "undefined" && typeof document.querySelectorAll === "function"
      ? document.querySelectorAll("[data-agy-fullscreen-toggle]")
      : [];
    btns.forEach((btn) => {
      if (!btn) return;
      btn.setAttribute("aria-pressed", active ? "true" : "false");
      btn.setAttribute("title", label);
      btn.setAttribute("aria-label", label);
      btn.querySelector(".agy-fs-icon-expand")?.classList?.toggle("hidden", active);
      btn.querySelector(".agy-fs-icon-exit")?.classList?.toggle("hidden", !active);
    });
  }

  function applyWorkspaceFullscreenState() {
    const app = document.getElementById("app");
    const split = isSplitLayout();
    const active = Boolean(state.workspaceFullscreen && split);
    if (!split && state.workspaceFullscreen) {
      state.workspaceFullscreen = false;
    }
    if (app) {
      if (active) app.setAttribute("data-workspace-fullscreen", "1");
      else app.removeAttribute("data-workspace-fullscreen");
    }
    if (typeof document !== "undefined" && document.documentElement) {
      if (active) document.documentElement.setAttribute("data-workspace-fullscreen", "1");
      else document.documentElement.removeAttribute("data-workspace-fullscreen");
    }
    syncFullscreenButtons();
    if (active) {
      const chatView = document.getElementById("view-chat");
      if (chatView) {
        chatView.inert = false;
        chatView.style.pointerEvents = "auto";
      }
    }
    syncThemeColor();
  }

  function setWorkspaceFullscreen(fullscreen) {
    state.workspaceFullscreen = Boolean(fullscreen && isSplitLayout());
    if (state.workspaceFullscreen) {
      setHeaderTrayExpanded(false);
    }
    applyWorkspaceFullscreenState();
    applySidebarState();
  }

  function toggleWorkspaceFullscreen() {
    setWorkspaceFullscreen(!state.workspaceFullscreen);
  }

  function toggleSearchBar(forceOpen = null) {
    const header = document.getElementById("agy-sidebar-header");
    const wrap = document.getElementById("agy-search-wrap");
    const input = document.getElementById("conv-search");
    const desktopBtn = document.getElementById("btn-sidebar-search-toggle");
    const mobileBtn = document.getElementById("btn-agy-mobile-search");
    if (!wrap) return;
    const isCollapsed = wrap.classList.contains("is-collapsed");
    const open = forceOpen !== null ? Boolean(forceOpen) : isCollapsed;
    wrap.classList.toggle("is-collapsed", !open);
    header?.classList.toggle("is-search-open", open);
    desktopBtn?.classList.toggle("is-active", open);
    mobileBtn?.classList.toggle("is-active", open);
    desktopBtn?.setAttribute("aria-expanded", String(open));
    mobileBtn?.setAttribute("aria-expanded", String(open));
    if (open && input) {
      setTimeout(() => { try { input.focus(); input.select(); } catch (_) {} }, 40);
    } else if (!open && input) {
      try { input.blur(); } catch (_) {}
      if (input.value) {
        input.value = "";
        input.dispatchEvent(new Event("input", { bubbles: true }));
      }
    }
  }

  // --- Home 3-Tab Switcher (任务 | 已完成 | 项目) & Filter ---
  function setHomeTab(tab) {
    const normalized = tab === "chats" ? "tasks" : tab;
    if (normalized !== "tasks" && normalized !== "completed" && normalized !== "projects") return;
    state.homeTab = normalized;
    try { localStorage.setItem(HOME_TAB_KEY, normalized); } catch (_) {}
    syncHomeTabsUI();
    if (typeof renderConversationList === "function" && typeof currentTrajectories !== "undefined") {
      renderConversationList(currentTrajectories);
    }
  }

  function syncHomeTabsUI() {
    const chatsBtn = document.getElementById("tab-home-chats");
    const completedBtn = document.getElementById("tab-home-completed");
    const projBtn = document.getElementById("tab-home-projects");
    const listEl = document.getElementById("conversations-list");
    const isTasks = state.homeTab === "tasks";
    const isCompleted = state.homeTab === "completed";
    const isProjects = state.homeTab === "projects";
    if (chatsBtn) {
      chatsBtn.setAttribute("aria-selected", String(isTasks));
      chatsBtn.classList.toggle("is-active", isTasks);
    }
    if (completedBtn) {
      completedBtn.setAttribute("aria-selected", String(isCompleted));
      completedBtn.classList.toggle("is-active", isCompleted);
    }
    if (projBtn) {
      projBtn.setAttribute("aria-selected", String(isProjects));
      projBtn.classList.toggle("is-active", isProjects);
    }
    if (listEl) {
      const labelledBy = isProjects ? "tab-home-projects" : (isCompleted ? "tab-home-completed" : "tab-home-chats");
      listEl.setAttribute("aria-labelledby", labelledBy);
    }
  }

  function filterItemsByMode(items) {
    if (state.filterMode === "running") {
      return items.filter((it) => typeof isConversationRunning === "function" && isConversationRunning(it));
    }
    if (state.filterMode === "action") {
      return items.filter((it) => typeof isConversationNeedsAction === "function" && isConversationNeedsAction(it));
    }
    return items;
  }

  function syncTasksTabCount(items, overrideTotal = null) {
    const tabBtn = document.getElementById("tab-home-chats");
    if (!tabBtn) return 0;
    let total = overrideTotal;
    if (total === null || total === undefined) {
      const classified = classifyTasksForTab(items || []);
      total = classified.inProgress.length + classified.completed.length;
    }
    const count = Math.max(0, Number(total) || 0);
    let badge = typeof document.getElementById === "function" ? document.getElementById("agy-tab-tasks-count") : null;
    if (!badge && typeof document.createElement === "function" && typeof tabBtn.appendChild === "function") {
      badge = document.createElement("span");
      badge.id = "agy-tab-tasks-count";
      badge.className = "agy-tab-count tabular-nums";
      badge.setAttribute("data-i18n-skip", "1");
      tabBtn.appendChild(badge);
    }
    if (badge) {
      badge.textContent = count > 0 ? String(count) : "";
      if (badge.classList && typeof badge.classList.toggle === "function") {
        badge.classList.toggle("hidden", count <= 0);
      }
    }
    return count;
  }

  function renderProjectTreeList(listEl, items, { archivedBannerHtml = "", archivedFooterHtml = "", query = "" } = {}) {
    if (!listEl) return;
    syncTasksTabCount(items);
    syncCompletedDismissTimer(items);
    const filteredItems = filterItemsByMode(items);
    const projectsForTree = query || state.filterMode !== "all" || (typeof showArchivedOnly !== "undefined" && showArchivedOnly)
      ? []
      : state.projectsCache;
    const groups = buildProjectTree(filteredItems, projectsForTree);

    const filterLabelMap = {
      running: tr("仅看运行中"),
      action: tr("仅看待处理"),
    };
    const filterBanner = state.filterMode !== "all" && state.filterMode !== "archived"
      ? `<div class="agy-filter-banner"><span>${esc(filterLabelMap[state.filterMode] || "")} (${filteredItems.length})</span><button type="button" data-agy-clear-filter="1">${esc(tr("显示全部"))}</button></div>`
      : "";

    const isArchivedView = typeof showArchivedOnly !== "undefined" && Boolean(showArchivedOnly);
    const addProjectFooterHtml = !isArchivedView && !query
      ? `<button type="button" class="agy-proj-add-footer-btn" data-agy-open-new-project="1">${SVG_PLUS}<span>${esc(tr("添加或打开项目"))}</span></button>`
      : "";

    if (!groups.length) {
      const contentBusy = !!query && typeof contentSearch !== "undefined" && contentSearch.query === query && (contentSearch.loading || contentSearch.results.length > 0);
      listEl.innerHTML = archivedBannerHtml + filterBanner + `
        <div class="loading-state no-match-state${contentBusy ? " hidden" : ""}">
          <p>${esc(tr("暂无匹配项目或会话"))}</p>
        </div>` + addProjectFooterHtml + archivedFooterHtml;
      bindProjectTreeEvents(listEl);
      return;
    }

    const activeId = typeof activeCascadeId !== "undefined" ? activeCascadeId : null;
    const activeDraftUri = (typeof activeDraftSession !== "undefined" && activeDraftSession && !activeDraftSession.isPure)
      ? normalizeWorkspaceKey(activeDraftSession.uri || activeDraftSession.path)
      : "";
    const isNeedsActionFn = typeof isConversationNeedsAction === "function" ? isConversationNeedsAction : defaultIsNeedsAction;
    const isRunningFn = typeof isConversationRunning === "function" ? isConversationRunning : (it) => defaultIsRunning(it, isNeedsActionFn);
    const isUnreadFn = typeof isConversationUnread === "function"
      ? isConversationUnread
      : (it) => defaultIsUnread(it, { isRunningFn, isNeedsActionFn });

    const htmlParts = groups.map((grp) => {
      const isCollapsed = !query && state.collapsedProjects.has(grp.key);
      const isExpandedMore = Boolean(query) || state.expandedProjectMore.has(grp.key);
      const visibleItems = isExpandedMore ? grp.items : grp.items.slice(0, DEFAULT_PROJECT_PREVIEW_LIMIT);
      const hiddenCount = Math.max(0, grp.items.length - visibleItems.length);
      const hasActiveChild = grp.items.some((it) => it.id === activeId) || (activeDraftUri && grp.key === activeDraftUri);
      const hasRunning = Boolean(grp.hasRunning) || grp.items.some((it) => !it.annotations?.archived && (Boolean(isRunningFn(it)) || Boolean(isNeedsActionFn(it))));

      const childrenHtml = visibleItems.length
        ? visibleItems.map((it) => {
            const title = typeof formatConversationTitle === "function"
              ? formatConversationTitle(it.annotations, it.summary, tr("未命名会话"))
              : (it.summary || tr("未命名会话"));
            const isSelected = Boolean(activeId && it.id === activeId);
            const action = Boolean(isNeedsActionFn(it));
            const running = !action && Boolean(isRunningFn(it));
            const unread = !action && !running && Boolean(isUnreadFn(it));
            const leadingIndicatorHtml = running
              ? `<span class="agy-running-dot-pulse" aria-hidden="true"></span>`
              : (action
                  ? `<span class="agy-tree-status-dot action" aria-hidden="true"></span>`
                  : (unread ? `<span class="agy-tree-status-dot unread" aria-hidden="true"></span>` : ""));
            const relTime = formatCompactRelativeTime(it.lastModifiedTime);
            const runningSpinnerHtml = running && !action
              ? `<span class="agy-running-dots" data-testid="status-loading-spinner" aria-hidden="true"><span style="animation-delay:0s"></span><span style="animation-delay:-1.05s"></span><span style="animation-delay:-0.35s"></span><span style="animation-delay:-0.7s"></span></span>`
              : "";
            return `
              <div class="agy-tree-item${isSelected ? " is-selected" : ""}${running ? " is-running" : ""}" data-agy-conv-id="${esc(it.id)}" data-agy-conv-title="${esc(title)}" role="button" tabindex="0">
                <span class="agy-tree-item-lead" aria-hidden="true">${leadingIndicatorHtml}</span>
                <span class="agy-tree-item-title" data-i18n-skip="1">${esc(title)}</span>
                <span class="agy-tree-item-trail">
                  ${runningSpinnerHtml || (relTime ? `<span class="agy-tree-item-time">${esc(relTime)}</span>` : "")}
                  <button type="button" class="agy-tree-item-menu" data-agy-conv-menu="${esc(it.id)}" data-agy-conv-title="${esc(title)}" title="${esc(tr("会话操作"))}" aria-label="${esc(tr("会话操作"))}">${SVG_MORE}</button>
                </span>
              </div>`;
          }).join("")
        : `<div class="agy-proj-empty-hint">${esc(tr("暂无会话，点右侧 + 新建"))}</div>`;

      const moreHtml = hiddenCount > 0
        ? `<button type="button" class="agy-proj-more-btn" data-agy-proj-more="${esc(grp.key)}">${esc(tr("查看全部"))} (${grp.items.length})</button>`
        : (isExpandedMore && grp.items.length > DEFAULT_PROJECT_PREVIEW_LIMIT && !query
            ? `<button type="button" class="agy-proj-more-btn" data-agy-proj-less="${esc(grp.key)}">${esc(tr("收起部分会话"))}</button>`
            : "");

      return `
        <div class="agy-proj-group${isCollapsed ? " is-collapsed" : ""}${hasActiveChild ? " is-active-project" : ""}${hasRunning ? " is-project-running" : ""}" data-proj-key="${esc(grp.key)}">
          <div class="agy-proj-row${hasRunning ? " is-project-running" : ""}" data-agy-proj-toggle="${esc(grp.key)}" role="button" tabindex="0">
            <div class="agy-proj-main">
              <span class="agy-proj-icon-wrap${hasRunning ? " is-project-running" : ""}" aria-hidden="true">${grp.isPure ? SVG_CHAT : SVG_FOLDER}</span>
              <span class="agy-proj-name" data-i18n-skip="1">${esc(grp.name)}</span>
              ${grp.items.length > 0 ? `<span class="agy-proj-count">${grp.items.length}</span>` : ""}
            </div>
            <div class="agy-proj-actions">
              <button type="button" class="agy-proj-act-btn" data-agy-proj-new="${esc(grp.key)}" data-proj-name="${esc(grp.name)}" data-proj-path="${esc(grp.path)}" data-proj-uri="${esc(grp.uri)}" data-proj-rawid="${esc(grp.rawId)}" data-proj-pure="${grp.isPure ? "1" : "0"}" title="${esc(tr("在此项目新建会话"))}" aria-label="${esc(tr("在此项目新建会话"))}">${SVG_PLUS}</button>
            </div>
          </div>
          <div class="agy-proj-children">
            ${childrenHtml}
            ${moreHtml}
          </div>
        </div>`;
    });

    listEl.innerHTML = archivedBannerHtml + filterBanner + htmlParts.join("") + addProjectFooterHtml + archivedFooterHtml;
    bindProjectTreeEvents(listEl);
  }

  function renderTasksList(listEl, items, { query = "" } = {}) {
    if (!listEl) return;
    const isNeedsActionFn = typeof isConversationNeedsAction === "function" ? isConversationNeedsAction : defaultIsNeedsAction;
    const classified = classifyTasksForTab(items);
    let inProgress = classified.inProgress;
    let completed = classified.completed;
    const completedReadIds = classified.completedReadIds || new Set();

    if (state.filterMode === "running") {
      inProgress = inProgress.filter((it) => !isNeedsActionFn(it));
      completed = [];
    } else if (state.filterMode === "action") {
      inProgress = inProgress.filter((it) => isNeedsActionFn(it));
      completed = [];
    }

    const filterLabelMap = {
      running: tr("仅看运行中"),
      action: tr("仅看待处理"),
    };
    const totalCount = inProgress.length + completed.length;
    syncTasksTabCount(items, totalCount);
    syncCompletedDismissTimer(items);
    const filterBanner = state.filterMode !== "all" && state.filterMode !== "archived"
      ? `<div class="agy-filter-banner"><span>${esc(filterLabelMap[state.filterMode] || "")} (${totalCount})</span><button type="button" data-agy-clear-filter="1">${esc(tr("显示全部"))}</button></div>`
      : "";

    if (totalCount === 0) {
      const contentBusy = Boolean(query) && typeof contentSearch !== "undefined" && contentSearch.query === query && (contentSearch.loading || contentSearch.results.length > 0);
      const nonSubItemsCount = (items || []).filter((it) => it && !it.isSideQuestion).length;
      const emptyMsg = query ? tr("暂无匹配任务") : tr("当前没有进行中或未查看的已完成任务");
      const actionBtnHtml = query
        ? (nonSubItemsCount > 0
            ? `<button type="button" class="agy-task-empty-btn" data-agy-switch-projects="1">${esc(tr("在项目中查看"))} (${nonSubItemsCount})</button>`
            : "")
        : `<button type="button" class="agy-task-empty-btn" data-agy-switch-projects="1">${esc(tr("查看项目"))}</button>`;
      listEl.innerHTML = filterBanner + `
        <div class="agy-task-empty no-match-state${contentBusy ? " hidden" : ""}">
          <div class="agy-task-empty-icon" aria-hidden="true">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="9"></circle>
              <polyline points="8.5 12.5 11 15 15.5 9.5"></polyline>
            </svg>
          </div>
          <p class="agy-task-empty-text">${esc(emptyMsg)}</p>
          ${actionBtnHtml}
        </div>`;
      bindProjectTreeEvents(listEl);
      return;
    }

    const activeId = typeof activeCascadeId !== "undefined" ? activeCascadeId : null;

    const renderTaskRow = (it, kind) => {
      const title = typeof formatConversationTitle === "function"
        ? formatConversationTitle(it.annotations, it.summary, tr("未命名会话"))
        : (it.summary || tr("未命名会话"));
      const wsInfo = extractWorkspaceInfoFromItem(it);
      const projName = wsInfo.isPure ? "Chat" : wsInfo.name;
      const displayIso = kind === "inProgress"
        ? (it.lastUserInputTime || it.createdTime || it.trajectoryMetadata?.createdAt || it.lastModifiedTime)
        : (it.completedTime || it.lastModifiedTime || it.lastUserInputTime || it.createdTime || it.trajectoryMetadata?.createdAt);
      const relTime = formatCompactRelativeTime(displayIso);
      const isSelected = Boolean(activeId && it.id === activeId);
      const isAction = kind === "inProgress" && Boolean(isNeedsActionFn(it));
      const isCompletedRead = kind === "completed" && completedReadIds.has(it.id);
      const dotClass = isAction
        ? "is-action"
        : (kind === "inProgress" ? "is-running" : (isCompletedRead ? "is-read" : "is-unread"));
      const metaParts = [`<span class="agy-task-meta-proj" data-i18n-skip="1">${esc(projName)}</span>`];
      if (isAction) {
        metaParts.push(`<span class="agy-task-meta-sep" aria-hidden="true">·</span><span class="agy-task-meta-action">${esc(tr("待审批"))}</span>`);
      }
      if (relTime) {
        metaParts.push(`<span class="agy-task-meta-sep" aria-hidden="true">·</span><span class="agy-task-meta-time">${esc(relTime)}</span>`);
      }

      const taskSpinnerHtml = kind === "inProgress" && !isAction
        ? `<span class="agy-running-dots" data-testid="status-loading-spinner" aria-hidden="true"><span style="animation-delay:0s"></span><span style="animation-delay:-1.05s"></span><span style="animation-delay:-0.35s"></span><span style="animation-delay:-0.7s"></span></span>`
        : "";

      const rowClasses = [
        "agy-task-item",
        isSelected ? "is-selected" : "",
        isCompletedRead ? "is-completed-read" : "",
      ].filter(Boolean).join(" ");

      return `
        <div class="${rowClasses}" data-agy-conv-id="${esc(it.id)}" data-agy-conv-title="${esc(title)}" data-task-kind="${esc(kind)}" data-completed-read="${isCompletedRead ? "1" : "0"}" role="button" tabindex="0">
          <span class="agy-task-dot ${dotClass}" aria-hidden="true"></span>
          <div class="agy-task-body">
            <span class="agy-task-title" data-i18n-skip="1">${esc(title)}</span>
            <span class="agy-task-meta">${metaParts.join("")}</span>
          </div>
          ${taskSpinnerHtml}
          <button type="button" class="agy-tree-item-menu" data-agy-conv-menu="${esc(it.id)}" data-agy-conv-title="${esc(title)}" title="${esc(tr("会话操作"))}" aria-label="${esc(tr("会话操作"))}">${SVG_MORE}</button>
        </div>`;
    };

    const sections = [];
    if (inProgress.length > 0) {
      sections.push(`
        <section class="agy-task-section" data-task-section="in-progress">
          <div class="agy-task-section-head">
            <span>${esc(tr("进行中"))}</span>
            <span class="agy-task-section-count">${inProgress.length}</span>
          </div>
          <div class="agy-task-section-list">
            ${inProgress.map((it) => renderTaskRow(it, "inProgress")).join("")}
          </div>
        </section>`);
    }
    if (completed.length > 0) {
      sections.push(`
        <section class="agy-task-section" data-task-section="completed">
          <div class="agy-task-section-head">
            <span>${esc(tr("已完成"))}</span>
            <span class="agy-task-section-count">${completed.length}</span>
          </div>
          <div class="agy-task-section-list">
            ${completed.map((it) => renderTaskRow(it, "completed")).join("")}
          </div>
        </section>`);
    }

    listEl.innerHTML = filterBanner + sections.join("");
    bindProjectTreeEvents(listEl);
  }

  function renderCompletedList(listEl, items, { query = "" } = {}) {
    if (!listEl) return;
    const isSubagentFn = typeof isSubagentSummary === "function" ? isSubagentSummary : defaultIsSubagent;
    const isNeedsActionFn = typeof isConversationNeedsAction === "function" ? isConversationNeedsAction : defaultIsNeedsAction;
    const isRunningFn = typeof isConversationRunning === "function" ? isConversationRunning : (it) => defaultIsRunning(it, isNeedsActionFn);
    const isUnreadFn = typeof isConversationUnread === "function"
      ? isConversationUnread
      : (it) => defaultIsUnread(it, { isRunningFn, isNeedsActionFn });

    syncTasksTabCount(items);
    syncCompletedDismissTimer(items);

    const parseMs = (raw) => {
      if (!raw) return 0;
      if (typeof raw === "number") return Number.isFinite(raw) && raw > 0 ? raw : 0;
      const ms = new Date(raw).getTime();
      return Number.isFinite(ms) && ms > 0 ? ms : 0;
    };
    const toCompletedSortMs = (it) => (
      parseMs(it?.completedTime) ||
      parseMs(it?.lastModifiedTime) ||
      parseMs(it?.lastUserInputTime) ||
      parseMs(it?.createdTime) ||
      parseMs(it?.trajectoryMetadata?.createdAt)
    );

    let completedAll = [];
    if (state.filterMode !== "running" && state.filterMode !== "action") {
      for (const item of items || []) {
        if (!item) continue;
        if (item.isSideQuestion === true) continue;
        if (isSubagentFn(item)) continue;
        if (item.annotations?.archived) continue;
        if (Boolean(isNeedsActionFn(item)) || Boolean(isRunningFn(item))) continue;
        completedAll.push(item);
      }
      completedAll.sort((a, b) => {
        const diff = toCompletedSortMs(b) - toCompletedSortMs(a);
        if (diff !== 0) return diff;
        return String(a.id || "").localeCompare(String(b.id || ""));
      });
    }

    const filterLabelMap = {
      running: tr("仅看运行中"),
      action: tr("仅看待处理"),
    };
    const filterBanner = state.filterMode !== "all" && state.filterMode !== "archived"
      ? `<div class="agy-filter-banner"><span>${esc(filterLabelMap[state.filterMode] || "")} (${completedAll.length})</span><button type="button" data-agy-clear-filter="1">${esc(tr("显示全部"))}</button></div>`
      : "";

    if (completedAll.length === 0) {
      const contentBusy = Boolean(query) && typeof contentSearch !== "undefined" && contentSearch.query === query && (contentSearch.loading || contentSearch.results.length > 0);
      const emptyMsg = query ? tr("暂无匹配任务") : tr("暂无已完成的任务");
      listEl.innerHTML = filterBanner + `
        <div class="agy-task-empty no-match-state${contentBusy ? " hidden" : ""}">
          <div class="agy-task-empty-icon" aria-hidden="true">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="9"></circle>
              <polyline points="8.5 12.5 11 15 15.5 9.5"></polyline>
            </svg>
          </div>
          <p class="agy-task-empty-text">${esc(emptyMsg)}</p>
        </div>`;
      bindProjectTreeEvents(listEl);
      return;
    }

    const activeId = typeof activeCascadeId !== "undefined" ? activeCascadeId : null;
    const rowsHtml = completedAll.map((it) => {
      const title = typeof formatConversationTitle === "function"
        ? formatConversationTitle(it.annotations, it.summary, tr("未命名会话"))
        : (it.summary || tr("未命名会话"));
      const wsInfo = extractWorkspaceInfoFromItem(it);
      const projName = wsInfo.isPure ? "Chat" : wsInfo.name;
      const displayIso = it.completedTime || it.lastModifiedTime || it.lastUserInputTime || it.createdTime || it.trajectoryMetadata?.createdAt;
      const relTime = formatCompactRelativeTime(displayIso);
      const isSelected = Boolean(activeId && it.id === activeId);
      const unread = Boolean(isUnreadFn(it));
      const isCompletedRead = !unread;
      const dotClass = unread ? "is-unread" : "is-read";
      const metaParts = [`<span class="agy-task-meta-proj" data-i18n-skip="1">${esc(projName)}</span>`];
      if (relTime) {
        metaParts.push(`<span class="agy-task-meta-sep" aria-hidden="true">·</span><span class="agy-task-meta-time">${esc(relTime)}</span>`);
      }
      const rowClasses = [
        "agy-task-item",
        isSelected ? "is-selected" : "",
        isCompletedRead ? "is-completed-read" : "",
      ].filter(Boolean).join(" ");
      return `
        <div class="${rowClasses}" data-agy-conv-id="${esc(it.id)}" data-agy-conv-title="${esc(title)}" data-task-kind="completed" data-completed-read="${isCompletedRead ? "1" : "0"}" role="button" tabindex="0">
          <span class="agy-task-dot ${dotClass}" aria-hidden="true"></span>
          <div class="agy-task-body">
            <span class="agy-task-title" data-i18n-skip="1">${esc(title)}</span>
            <span class="agy-task-meta">${metaParts.join("")}</span>
          </div>
          <button type="button" class="agy-tree-item-menu" data-agy-conv-menu="${esc(it.id)}" data-agy-conv-title="${esc(title)}" title="${esc(tr("会话操作"))}" aria-label="${esc(tr("会话操作"))}">${SVG_MORE}</button>
        </div>`;
    }).join("");

    listEl.innerHTML = filterBanner + `
      <section class="agy-task-section agy-completed-section" data-task-section="completed-all">
        <div class="agy-task-section-list">
          ${rowsHtml}
        </div>
      </section>`;
    bindProjectTreeEvents(listEl);
  }

  function bindProjectTreeEvents(listEl) {
    if (!listEl || listEl.__agyTreeBound) return;
    listEl.__agyTreeBound = true;
    listEl.addEventListener("click", (e) => {
      const switchProjBtn = e.target.closest("[data-agy-switch-projects]");
      if (switchProjBtn) {
        setHomeTab("projects");
        return;
      }
      const clearFilterBtn = e.target.closest("[data-agy-clear-filter]");
      if (clearFilterBtn) {
        state.filterMode = "all";
        updateFilterButtonState();
        if (typeof renderConversationList === "function") renderConversationList(currentTrajectories);
        return;
      }
      const openNewProjBtn = e.target.closest("[data-agy-open-new-project]");
      if (openNewProjBtn) {
        e.stopPropagation();
        if (typeof openNewSheet === "function") openNewSheet();
        return;
      }
      const newProjBtn = e.target.closest("[data-agy-proj-new]");
      if (newProjBtn) {
        e.stopPropagation();
        const isPure = newProjBtn.getAttribute("data-proj-pure") === "1";
        const name = newProjBtn.getAttribute("data-proj-name") || "新对话";
        const path = newProjBtn.getAttribute("data-proj-path") || "";
        const uri = newProjBtn.getAttribute("data-proj-uri") || "";
        const rawId = newProjBtn.getAttribute("data-proj-rawid") || "";
        if (typeof startDraftSession === "function") {
          startDraftSession(isPure
            ? { isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" }
            : { isPure: false, name, path, uri: uri || (path ? `file://${path}` : ""), rawId: rawId || undefined });
        }
        return;
      }
      const menuBtn = e.target.closest("[data-agy-conv-menu]");
      if (menuBtn) {
        e.stopPropagation();
        const id = menuBtn.getAttribute("data-agy-conv-menu");
        const title = menuBtn.getAttribute("data-agy-conv-title") || "";
        window.Phase4?.openConvContextMenu?.(id, title);
        return;
      }
      const moreBtn = e.target.closest("[data-agy-proj-more]");
      if (moreBtn) {
        e.stopPropagation();
        state.expandedProjectMore.add(moreBtn.getAttribute("data-agy-proj-more"));
        if (typeof renderConversationList === "function") renderConversationList(currentTrajectories);
        return;
      }
      const lessBtn = e.target.closest("[data-agy-proj-less]");
      if (lessBtn) {
        e.stopPropagation();
        state.expandedProjectMore.delete(lessBtn.getAttribute("data-agy-proj-less"));
        if (typeof renderConversationList === "function") renderConversationList(currentTrajectories);
        return;
      }
      const convRow = e.target.closest("[data-agy-conv-id]");
      if (convRow) {
        const id = convRow.getAttribute("data-agy-conv-id");
        if (id && convRow.getAttribute("data-task-kind") === "completed") {
          recordCompletedTaskClick(id);
        }
        if (id && typeof navigateTo === "function") {
          navigateTo("#c=" + id);
        }
        return;
      }
      const toggleRow = e.target.closest("[data-agy-proj-toggle]");
      if (toggleRow) {
        const key = toggleRow.getAttribute("data-agy-proj-toggle");
        if (state.collapsedProjects.has(key)) state.collapsedProjects.delete(key);
        else state.collapsedProjects.add(key);
        saveJsonSet(COLLAPSED_PROJECTS_KEY, state.collapsedProjects);
        toggleRow.closest(".agy-proj-group")?.classList.toggle("is-collapsed", state.collapsedProjects.has(key));
      }
    });

    listEl.addEventListener("contextmenu", (e) => {
      const convRow = e.target.closest("[data-agy-conv-id]");
      if (!convRow) return;
      e.preventDefault();
      const id = convRow.getAttribute("data-agy-conv-id");
      const title = convRow.getAttribute("data-agy-conv-title") || "";
      window.Phase4?.openConvContextMenu?.(id, title);
    });
  }

  function updateFilterButtonState() {
    const btn = document.getElementById("btn-agy-filter");
    if (!btn) return;
    const isArchived = typeof showArchivedOnly !== "undefined" && Boolean(showArchivedOnly);
    btn.classList.toggle("is-filtered", state.filterMode !== "all" || isArchived);
  }

  // --- Data Loaders (Projects & SSH Remotes) ---
  async function loadProjectsForShell(quiet = true) {
    try {
      const res = await fetch("/gateway/projects");
      if (!res.ok) return state.projectsCache;
      const list = await res.json();
      if (Array.isArray(list)) {
        state.projectsCache = list;
        if (typeof discoveredProjects !== "undefined") discoveredProjects = list;
        if (!quiet && state.homeTab === "projects" && typeof renderConversationList === "function" && typeof currentTrajectories !== "undefined") {
          renderConversationList(currentTrajectories);
        }
      }
    } catch (_) {}
    return state.projectsCache;
  }

  async function loadRemotesForShell() {
    try {
      const res = await fetch("/gateway/remotes");
      if (!res.ok) return state.remotesCache;
      const data = await res.json();
      const list = Array.isArray(data) ? data : (Array.isArray(data?.remotes) ? data.remotes : []);
      state.remotesCache = list;
    } catch (_) {}
    return state.remotesCache;
  }

  // --- Context Bar Sync (Host | Project | Git Branch) ---
  function resolveCurrentWorkspaceContext() {
    if (typeof activeCascadeId !== "undefined" && activeCascadeId) {
      const sum = typeof currentTrajectories !== "undefined" ? currentTrajectories[activeCascadeId] : null;
      const wsUri = sum?.workspaceUris?.[0] || sum?.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
      const cleanPath = String(wsUri || "").replace(/^file:\/\//i, "").replace(/\/+$/, "");
      const name = sum?.workspaceName || cleanPath.split("/").filter(Boolean).pop() || "Chat";
      return {
        isDraft: false,
        isPure: !cleanPath && name.toLowerCase() === "chat",
        name,
        uri: wsUri,
        path: cleanPath,
      };
    }
    if (typeof activeDraftSession !== "undefined" && activeDraftSession) {
      return {
        isDraft: true,
        isPure: Boolean(activeDraftSession.isPure),
        name: activeDraftSession.isPure ? "Chat" : (activeDraftSession.name || "Workspace"),
        uri: activeDraftSession.uri || "",
        path: activeDraftSession.path || "",
      };
    }
    return { isDraft: true, isPure: true, name: "Chat", uri: "", path: "" };
  }

  function syncBreadcrumbAndContextBar() {
    const ctx = resolveCurrentWorkspaceContext();
    const hostLabel = document.getElementById("ctx-host-label");
    const projLabel = document.getElementById("ctx-project-label");
    const branchBtn = document.getElementById("btn-ctx-branch");
    const branchLabel = document.getElementById("ctx-branch-label");
    const branchDirty = document.getElementById("ctx-branch-dirty");
    const crumbWs = document.getElementById("chat-workspace-text");
    const crumbSep = document.getElementById("agy-crumb-sep");
    const crumbTitle = document.getElementById("chat-title-text");

    if (hostLabel) {
      hostLabel.textContent = state.selectedHostLabel || tr("本机电脑");
    }
    if (projLabel) {
      projLabel.textContent = ctx.isPure ? tr("无项目") : ctx.name;
    }
    if (crumbWs) {
      const wsDisplay = ctx.isPure ? "AnGe-Gravity" : ctx.name;
      crumbWs.textContent = wsDisplay;
      crumbWs.title = ctx.path || wsDisplay;
    }
    if (crumbSep && crumbTitle) {
      const hasTitle = Boolean(crumbTitle.textContent && crumbTitle.textContent.trim());
      crumbSep.classList.toggle("hidden", !hasTitle);
    }

    // Update branch chip visibility & label
    if (branchBtn && branchLabel) {
      const st = state.gitStatus;
      if (!ctx.isPure && st && st.branch) {
        branchBtn.classList.remove("hidden");
        branchLabel.textContent = st.branch;
        if (branchDirty) {
          const dirty = !st.clean || (Array.isArray(st.files) && st.files.length > 0);
          branchDirty.classList.toggle("hidden", !dirty);
        }
      } else if (!ctx.isPure && (typeof activeCascadeId !== "undefined" && activeCascadeId)) {
        // Show placeholder until git status probe finishes
        branchBtn.classList.remove("hidden");
        branchLabel.textContent = st?.branch || "git";
        if (branchDirty) branchDirty.classList.add("hidden");
      } else {
        branchBtn.classList.add("hidden");
      }
    }

    // Sync active highlight in sidebar
    const activeId = typeof activeCascadeId !== "undefined" ? activeCascadeId : null;
    document.querySelectorAll("#conversations-list .agy-tree-item, #conversations-list .agy-task-item").forEach((el) => {
      el.classList.toggle("is-selected", Boolean(activeId && el.getAttribute("data-agy-conv-id") === activeId));
    });
    document.querySelectorAll("#conversations-list .conv-swipe-wrapper").forEach((el) => {
      el.classList.toggle("is-selected", Boolean(activeId && el.getAttribute("data-id") === activeId));
    });
  }

  function syncThemeColor() {
    const tcMeta = document.getElementById("meta-theme-color");
    if (!tcMeta) return;
    const rootTheme = document.documentElement?.getAttribute?.("data-theme") || "";
    const prefersDark = Boolean(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
    const isDark = rootTheme === "dark" || (rootTheme !== "light" && prefersDark);
    const chatActive = Boolean(document.getElementById("view-chat")?.classList?.contains("active"));
    const isMobileChat = !isSplitLayout() && chatActive;
    const isFullscreenCard = Boolean(state.workspaceFullscreen && isSplitLayout());
    const color = (isMobileChat || isFullscreenCard)
      ? (isDark ? "#1e293b" : "#ffffff")
      : (isDark ? "#131c2e" : "#fafafa");
    tcMeta.setAttribute("content", color);
  }

  function syncHeaderTrayIndicator() {
    const dot = document.getElementById("agy-header-tray-dot");
    if (dot) {
      dot.classList.add("hidden");
      dot.classList.remove("is-warn");
    }
  }

  function syncHeaderTrayLayout() {
    const tray = document.getElementById("agy-chat-actions-tray");
    const toggleBtn = document.getElementById("btn-agy-header-tray-toggle");
    const expanded = Boolean(state.headerTrayExpanded);
    if (tray) {
      tray.setAttribute("data-expanded", expanded ? "1" : "0");
      if (!expanded) {
        tray.setAttribute("inert", "");
      } else {
        tray.removeAttribute("inert");
      }
    }
    if (typeof document !== "undefined" && document.documentElement) {
      if (expanded) {
        document.documentElement.setAttribute("data-header-tray-open", "1");
      } else {
        document.documentElement.removeAttribute("data-header-tray-open");
      }
    }
    if (toggleBtn) {
      toggleBtn.setAttribute("aria-expanded", expanded ? "true" : "false");
      const label = expanded ? tr("收起操作栏") : tr("展开操作栏");
      toggleBtn.setAttribute("title", label);
      toggleBtn.setAttribute("aria-label", label);
    }
    syncHeaderTrayIndicator();
  }

  function setHeaderTrayExpanded(expanded) {
    state.headerTrayExpanded = Boolean(expanded);
    syncHeaderTrayLayout();
  }

  function toggleHeaderTray() {
    setHeaderTrayExpanded(!state.headerTrayExpanded);
  }

  function updateGitContext(git, changes) {
    state.gitStatus = git || null;
    state.changesSummary = changes || null;
    const dot = document.getElementById("agy-changes-dot");
    if (dot) {
      const hasDiff = Boolean((changes && changes.hasChanges) || (git && (git.files || []).length > 0));
      dot.classList.toggle("hidden", !hasDiff);
    }
    syncHeaderTrayIndicator();
    syncBreadcrumbAndContextBar();
  }

  function buildPcWelcomeStageHtml() {
    return `
      <div class="agy-welcome-stage">
        <div class="agy-welcome-mark" aria-hidden="true">
          <svg class="agy-welcome-logo" width="54" height="54" viewBox="0 0 512 512" fill="none" aria-hidden="true">
            <defs>
              <linearGradient id="agy-welcome-arch-grad" x1="256" y1="70" x2="256" y2="450" gradientUnits="userSpaceOnUse">
                <stop offset="0%" stop-color="currentColor" stop-opacity="0.46"></stop>
                <stop offset="58%" stop-color="currentColor" stop-opacity="0.30"></stop>
                <stop offset="100%" stop-color="currentColor" stop-opacity="0.14"></stop>
              </linearGradient>
            </defs>
            <g fill="url(#agy-welcome-arch-grad)" transform="translate(256 256) scale(1.38) translate(-256 -252)">
              <path d="M 256.00 98.16 C 312.43 98.16, 330.19 176.54, 349.00 254.91 C 362.59 321.79, 402.30 374.04, 416.93 392.85 C 421.11 399.12, 414.84 406.44, 404.39 405.39 C 399.16 405.39, 396.03 403.30, 392.89 401.21 C 316.61 349.53, 323.93 239.24, 256.00 239.24 C 188.07 239.24, 195.39 349.53, 119.11 401.21 C 115.97 403.30, 112.84 405.39, 107.61 405.39 C 97.16 406.44, 90.89 399.12, 95.07 392.85 C 109.70 374.04, 149.41 321.79, 163.00 254.91 C 181.81 176.54, 199.57 98.16, 256.00 98.16 Z"></path>
              <path d="M 256.00 275.00 C 288.00 275.00, 300.00 312.00, 316.00 348.00 C 326.00 371.00, 342.00 386.00, 351.00 394.00 C 355.00 398.00, 351.00 404.00, 342.00 404.00 C 335.00 404.00, 329.00 400.00, 323.00 394.00 C 296.00 371.00, 286.00 332.00, 256.00 332.00 C 226.00 332.00, 216.00 371.00, 189.00 394.00 C 183.00 400.00, 177.00 404.00, 170.00 404.00 C 161.00 404.00, 157.00 398.00, 161.00 394.00 C 170.00 386.00, 186.00 371.00, 196.00 348.00 C 212.00 312.00, 224.00 275.00, 256.00 275.00 Z"></path>
            </g>
          </svg>
        </div>
        <div class="agy-welcome-title">${esc(tr("今天我们一起构建什么？"))}</div>
      </div>`;
  }

  function renderDesktopWelcomeState() {
    const streamEl = document.getElementById("messages-stream");
    const titleEl = document.getElementById("chat-title-text");
    if (titleEl) titleEl.textContent = tr("新对话");
    if (!streamEl) return;
    if (typeof activeDraftSession !== "undefined" && !activeDraftSession) {
      activeDraftSession = { isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" };
    }
    streamEl.innerHTML = buildPcWelcomeStageHtml();
    if (state.composerCollapsed) {
      setComposerCollapsed(false, { persist: false });
    }
    syncBreadcrumbAndContextBar();
  }

  // --- Anchored Popover Menus for Context Bar & Toolbars ---
  async function openHostPopover(anchorEl) {
    const loadingHtml = `<div class="agy-pop-head"><span>${esc(tr("运行环境与主机"))}</span></div><div style="padding:12px 10px;font-size:13px;color:var(--agy-fg-muted);">${esc(tr("正在读取主机列表…"))}</div>`;
    const pop = openAnchoredPopover(anchorEl, loadingHtml, { id: "ctx-host", placement: "above", width: 252 });
    if (!pop) return;
    const reqSeq = ++_anchoredReqSeq;

    const remotes = await loadRemotesForShell();
    if (!isAnchoredPopoverStillValid(pop, anchorEl, "ctx-host", reqSeq)) return;

    const cur = state.selectedHostLabel || tr("本机电脑");
    const localSelected = cur === tr("本机电脑") || !state.selectedHostLabel;
    const remoteRows = remotes.map((r) => {
      const label = r.name || r.host || "Remote";
      const sub = [r.user ? `${r.user}@${r.host}` : r.host, r.port && r.port !== 22 ? `:${r.port}` : ""].filter(Boolean).join("");
      const sel = state.selectedHostLabel === label;
      return `
        <button type="button" class="agy-pop-item${sel ? " is-selected" : ""}" data-host-label="${esc(label)}">
          <span class="agy-pop-item-main">
            <span class="agy-pop-item-text">
              <span class="agy-pop-item-title">${esc(label)}</span>
              ${sub ? `<span class="agy-pop-item-sub monospaced">${esc(sub)}</span>` : ""}
            </span>
          </span>
          <span>${sel ? "✓" : ""}</span>
        </button>`;
    }).join("");

    pop.innerHTML = `
      <div class="agy-pop-head"><span>${esc(tr("运行环境与主机"))}</span></div>
      <button type="button" class="agy-pop-item${localSelected ? " is-selected" : ""}" data-host-label="">
        <span class="agy-pop-item-main">
          <span class="agy-pop-item-text">
            <span class="agy-pop-item-title">${esc(tr("本机电脑"))}</span>
            <span class="agy-pop-item-sub">${esc(tr("当前本地直连 agy 网关"))}</span>
          </span>
        </span>
        <span>${localSelected ? "✓" : ""}</span>
      </button>
      ${remoteRows}
      <div class="agy-pop-divider"></div>
      <button type="button" class="agy-pop-item" data-host-action="manage">
        <span class="agy-pop-item-title">${esc(tr("管理 SSH 主机与网关设置…"))}</span>
        <span>›</span>
      </button>
    `;
    _anchoredReposition?.();

    pop.querySelectorAll("[data-host-label]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.selectedHostLabel = btn.getAttribute("data-host-label") || "";
        syncBreadcrumbAndContextBar();
        closeAnchoredPopover();
      });
    });
    pop.querySelector('[data-host-action="manage"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openNewSheet === "function") openNewSheet();
    });
  }

  async function openProjectPopover(anchorEl) {
    const renderProjectsInto = (pop, projects) => {
      const ctx = resolveCurrentWorkspaceContext();
      const curKey = ctx.isPure ? "__chat__" : normalizeWorkspaceKey(ctx.path || ctx.uri);
      const actionHint = ctx.isDraft ? tr("选择当前会话项目") : tr("切换项目并开启新会话");

      const rows = projects.map((p, idx) => {
        const pKey = normalizeWorkspaceKey(p.path || p.uri);
        const sel = !ctx.isPure && pKey === curKey;
        return `
          <button type="button" class="agy-pop-item${sel ? " is-selected" : ""}" data-proj-idx="${idx}">
            <span class="agy-pop-item-main">
              ${SVG_FOLDER}
              <span class="agy-pop-item-text">
                <span class="agy-pop-item-title" data-i18n-skip="1">${esc(p.name)}</span>
                ${p.path ? `<span class="agy-pop-item-sub monospaced">${esc(p.path)}</span>` : ""}
              </span>
            </span>
            <span>${sel ? "✓" : ""}</span>
          </button>`;
      }).join("");

      pop.innerHTML = `
        <div class="agy-pop-head"><span>${esc(actionHint)}</span></div>
        <button type="button" class="agy-pop-item${ctx.isPure ? " is-selected" : ""}" data-proj-pure="1">
          <span class="agy-pop-item-main">
            ${SVG_CHAT}
            <span class="agy-pop-item-text">
              <span class="agy-pop-item-title">${esc(tr("无项目 (Chat)"))}</span>
              <span class="agy-pop-item-sub">${esc(tr("纯对话模式，不绑定工作区"))}</span>
            </span>
          </span>
          <span>${ctx.isPure ? "✓" : ""}</span>
        </button>
        ${rows ? `<div class="agy-pop-divider"></div>${rows}` : ""}
        <div class="agy-pop-divider"></div>
        <button type="button" class="agy-pop-item" data-proj-action="open-new-sheet">
          <span class="agy-pop-item-title">${esc(tr("+ 添加本地目录或克隆仓库…"))}</span>
          <span>›</span>
        </button>
      `;
      _anchoredReposition?.();

      const applyProject = (info) => {
        closeAnchoredPopover();
        if (typeof startDraftSession === "function") {
          startDraftSession(info);
        }
        syncBreadcrumbAndContextBar();
      };

      pop.querySelector("[data-proj-pure]")?.addEventListener("click", () => {
        applyProject({ isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" });
      });
      pop.querySelectorAll("[data-proj-idx]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const p = projects[parseInt(btn.getAttribute("data-proj-idx"), 10)];
          if (!p) return;
          applyProject({
            isPure: false,
            name: p.name,
            path: p.path,
            uri: p.uri || (p.path ? `file://${p.path}` : ""),
            rawId: p.rawId || (p.id !== p.path ? p.id : undefined),
          });
        });
      });
      pop.querySelector('[data-proj-action="open-new-sheet"]')?.addEventListener("click", () => {
        closeAnchoredPopover();
        if (typeof openNewSheet === "function") openNewSheet();
      });
    };

    const hasCached = state.projectsCache.length > 0;
    const initialHtml = `<div class="agy-pop-head"><span>${esc(tr("项目列表"))}</span></div><div style="padding:12px 10px;font-size:13px;color:var(--agy-fg-muted);">${esc(tr("正在读取项目列表…"))}</div>`;
    const pop = openAnchoredPopover(anchorEl, initialHtml, { id: "ctx-project", placement: "above", width: 286 });
    if (!pop) return;
    if (hasCached) {
      renderProjectsInto(pop, state.projectsCache);
      return;
    }
    const reqSeq = ++_anchoredReqSeq;
    const projects = await loadProjectsForShell(true);
    if (!isAnchoredPopoverStillValid(pop, anchorEl, "ctx-project", reqSeq)) return;
    renderProjectsInto(pop, projects);
  }

  async function openBranchPopover(anchorEl) {
    if (typeof activeCascadeId === "undefined" || !activeCascadeId) {
      if (typeof showToast === "function") showToast(tr("发送首条消息后可切换当前仓库 Git 分支"));
      return;
    }
    const targetCascadeId = activeCascadeId;
    const loadingHtml = `<div class="agy-pop-head"><span>${esc(tr("Git 分支"))}</span></div><div style="padding:12px 10px;font-size:13px;color:var(--agy-fg-muted);">${esc(tr("正在读取分支列表…"))}</div>`;
    const pop = openAnchoredPopover(anchorEl, loadingHtml, { id: "ctx-branch", placement: "above", width: 268 });
    if (!pop) return;
    const reqSeq = ++_anchoredReqSeq;

    try {
      const data = await postGatewayJson("/gateway/git/branches", { cascadeId: targetCascadeId });
      if (!isAnchoredPopoverStillValid(pop, anchorEl, "ctx-branch", reqSeq)) return;
      const branches = Array.isArray(data.branches) ? data.branches : [];
      const cur = data.current || state.gitStatus?.branch || "";
      const rowsHtml = branches.slice(0, 30).map((b) => {
        const sel = b === cur;
        return `
          <button type="button" class="agy-pop-item${sel ? " is-selected" : ""}" data-branch-name="${esc(b)}">
            <span class="agy-pop-item-title monospaced">${esc(b)}</span>
            <span>${sel ? "✓" : ""}</span>
          </button>`;
      }).join("");

      pop.innerHTML = `
        <div class="agy-pop-head"><span>${esc(tr("切换或新建分支"))}</span><span class="monospaced">${esc(cur)}</span></div>
        <div class="agy-pop-branch-create">
          <input type="text" id="agy-new-branch-input" placeholder="${esc(tr("输入新分支名…"))}" autocomplete="off" />
          <button type="button" id="agy-new-branch-go">${esc(tr("新建"))}</button>
        </div>
        ${rowsHtml ? `<div class="agy-pop-divider"></div>${rowsHtml}` : ""}
        <div class="agy-pop-divider"></div>
        <button type="button" class="agy-pop-item" data-branch-action="git-sheet">
          <span class="agy-pop-item-title">${esc(tr("打开 Git 提交与 PR 面板…"))}</span>
          <span>›</span>
        </button>
      `;
      _anchoredReposition?.();

      const doCheckout = async (branchName, create) => {
        const target = String(branchName || "").trim();
        if (!target) return;
        closeAnchoredPopover();
        try {
          await postGatewayJson("/gateway/git/checkout", { cascadeId: targetCascadeId, branch: target, create });
          showToast?.(`${tr("已切换至分支")} ${target}`);
          if (typeof refreshActionAvailability === "function") refreshActionAvailability();
        } catch (err) {
          showToast?.(err.message || tr("切换分支失败"));
        }
      };

      pop.querySelectorAll("[data-branch-name]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const b = btn.getAttribute("data-branch-name");
          if (b && b !== cur) doCheckout(b, false);
          else closeAnchoredPopover();
        });
      });
      const newInput = pop.querySelector("#agy-new-branch-input");
      pop.querySelector("#agy-new-branch-go")?.addEventListener("click", () => doCheckout(newInput?.value, true));
      newInput?.addEventListener("keydown", (e) => {
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") {
          e.preventDefault();
          doCheckout(newInput.value, true);
        }
      });
      pop.querySelector('[data-branch-action="git-sheet"]')?.addEventListener("click", () => {
        closeAnchoredPopover();
        if (typeof openGitSheet === "function") openGitSheet();
      });
    } catch (err) {
      if (!isAnchoredPopoverStillValid(pop, anchorEl, "ctx-branch", reqSeq)) return;
      pop.innerHTML = `<div class="agy-pop-head"><span>${esc(tr("Git 分支"))}</span></div><div style="padding:10px;font-size:13px;color:var(--agy-fg-muted);">${esc(err.message || tr("当前目录不是 Git 仓库"))}</div>`;
      _anchoredReposition?.();
    }
  }

  function openPlusMenuPopover(anchorEl) {
    const html = `
      <div class="agy-pop-head"><span>${esc(tr("添加上下文与快捷操作"))}</span></div>
      <button type="button" class="agy-pop-item" data-plus-act="file">
        <span class="agy-pop-item-title">${esc(tr("添加图片或本地附件"))}</span>
        <span class="agy-pop-item-sub">200MB</span>
      </button>
      <button type="button" class="agy-pop-item" data-plus-act="mention">
        <span class="agy-pop-item-title">${esc(tr("引用文件或上下文 (@)"))}</span>
        <span class="monospaced" style="color:var(--agy-fg-muted)">@</span>
      </button>
      <button type="button" class="agy-pop-item" data-plus-act="slash">
        <span class="agy-pop-item-title">${esc(tr("触发斜杠指令或技能 (/)"))}</span>
        <span class="monospaced" style="color:var(--agy-fg-muted)">/</span>
      </button>
      <div class="agy-pop-divider"></div>
      <button type="button" class="agy-pop-item" data-plus-act="workflow">
        <span class="agy-pop-item-title">${esc(tr("Workflow 提示词模板"))}</span>
        <span>›</span>
      </button>
    `;
    const pop = openAnchoredPopover(anchorEl, html, { id: "composer-plus", placement: "above", width: 244 });
    if (!pop) return;
    const insertToken = (tok) => {
      const input = document.getElementById("chat-input");
      if (!input) return;
      const val = input.value || "";
      const needsSpace = val.length > 0 && !/\s$/.test(val);
      input.value = val + (needsSpace ? " " : "") + tok;
      input.focus();
      input.dispatchEvent(new Event("input", { bubbles: true }));
    };
    pop.querySelector('[data-plus-act="file"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      document.getElementById("image-file-input")?.click();
    });
    pop.querySelector('[data-plus-act="mention"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      insertToken("@");
    });
    pop.querySelector('[data-plus-act="slash"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      insertToken("/");
    });
    pop.querySelector('[data-plus-act="workflow"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openWorkflowSheet === "function") openWorkflowSheet(false);
    });
  }

  function openLanguagePopover(anchorEl) {
    const cur = (() => {
      try { return localStorage.getItem("antigravity_language") || "system"; } catch (_) { return "system"; }
    })();
    const langs = [
      { id: "system", label: tr("自动") },
      { id: "zh-CN", label: "简体中文" },
      { id: "zh-Hant", label: "繁體中文" },
      { id: "en", label: "English" },
      { id: "ja", label: "日本語" },
    ];
    const html = `
      <div class="agy-pop-head"><span>${esc(tr("界面语言"))}</span></div>
      ${langs.map((l) => `
        <button type="button" class="agy-pop-item${cur === l.id ? " is-selected" : ""}" data-lang-id="${esc(l.id)}">
          <span class="agy-pop-item-title">${esc(l.label)}</span>
          ${cur === l.id ? SVG_CHECK : ""}
        </button>`).join("")}
    `;
    const pop = openAnchoredPopover(anchorEl, html, { id: "footer-lang", placement: "above", align: "end", width: 176 });
    if (!pop) return;
    pop.querySelectorAll("[data-lang-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const next = btn.getAttribute("data-lang-id") || "system";
        closeAnchoredPopover();
        if (window.I18n && typeof window.I18n.setLanguage === "function") {
          window.I18n.setLanguage(next);
        } else {
          try { localStorage.setItem("antigravity_language", next); } catch (_) {}
        }
        syncLanguageLabel();
      });
    });
  }

  function syncLanguageLabel() {
    const el = document.getElementById("agy-lang-label");
    if (!el) return;
    let pref = "system";
    try { pref = localStorage.getItem("antigravity_language") || "system"; } catch (_) {}
    const map = { system: tr("自动"), "zh-CN": "简体中文", "zh-Hant": "繁體中文", en: "English", ja: "日本語" };
    el.textContent = map[pref] || tr("自动");
  }

  function openFilterPopover(anchorEl) {
    const isArchived = typeof showArchivedOnly !== "undefined" && Boolean(showArchivedOnly);
    const sortOrder = typeof getConversationSortOrder === "function" ? getConversationSortOrder() : "updated";
    const opts = [
      { id: "all", label: tr("全部会话"), selected: !isArchived && state.filterMode === "all" },
      { id: "running", label: tr("仅看运行中"), selected: !isArchived && state.filterMode === "running" },
      { id: "action", label: tr("仅看待审批 / 待输入"), selected: !isArchived && state.filterMode === "action" },
      { id: "archived", label: tr("已归档会话"), selected: isArchived },
    ];
    const html = `
      <div class="agy-pop-head"><span>${esc(tr("筛选会话"))}</span></div>
      ${opts.map((o) => `
        <button type="button" class="agy-pop-item${o.selected ? " is-selected" : ""}" data-filter-id="${o.id}">
          <span class="agy-pop-item-title">${esc(o.label)}</span>
          <span>${o.selected ? "✓" : ""}</span>
        </button>`).join("")}
      <div class="agy-pop-divider"></div>
      <div class="agy-pop-head"><span>${esc(tr("排序方式"))}</span></div>
      <button type="button" class="agy-pop-item${sortOrder !== "created" ? " is-selected" : ""}" data-sort-id="updated">
        <span class="agy-pop-item-title">${esc(tr("按最近活跃"))}</span>
        <span>${sortOrder !== "created" ? "✓" : ""}</span>
      </button>
      <button type="button" class="agy-pop-item${sortOrder === "created" ? " is-selected" : ""}" data-sort-id="created">
        <span class="agy-pop-item-title">${esc(tr("按创建时间"))}</span>
        <span>${sortOrder === "created" ? "✓" : ""}</span>
      </button>
      <div class="agy-pop-divider"></div>
      <button type="button" class="agy-pop-item" data-filter-action="open-new-sheet">
        <span class="agy-pop-item-main">
          ${SVG_FOLDER}
          <span class="agy-pop-item-title">${esc(tr("新建或打开项目工作区…"))}</span>
        </span>
        <span>›</span>
      </button>
    `;
    const pop = openAnchoredPopover(anchorEl, html, { id: "sidebar-filter", placement: "below", align: "end", width: 228 });
    if (!pop) return;
    pop.querySelectorAll("[data-filter-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.getAttribute("data-filter-id");
        closeAnchoredPopover();
        if (id === "archived") {
          if (typeof showArchivedOnly !== "undefined") showArchivedOnly = true;
          state.filterMode = "all";
        } else {
          if (typeof showArchivedOnly !== "undefined") showArchivedOnly = false;
          state.filterMode = id || "all";
        }
        updateFilterButtonState();
        if (typeof renderConversationList === "function") renderConversationList(currentTrajectories, { forceReorder: true });
      });
    });
    pop.querySelectorAll("[data-sort-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const s = btn.getAttribute("data-sort-id");
        closeAnchoredPopover();
        if (typeof setConversationSortOrder === "function") setConversationSortOrder(s);
        if (typeof renderConversationList === "function") renderConversationList(currentTrajectories, { forceReorder: true });
      });
    });
    pop.querySelector('[data-filter-action="open-new-sheet"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openNewSheet === "function") openNewSheet();
    });
  }

  function openChatMorePopover(anchorEl) {
    const hasCascade = Boolean(typeof activeCascadeId !== "undefined" && activeCascadeId);
    const html = `
      <div class="agy-pop-head"><span>${esc(tr("会话工具"))}</span></div>
      <button type="button" class="agy-pop-item" data-more-act="tools">
        <span class="agy-pop-item-title">${esc(tr("工具、扩展与任务"))}</span><span>›</span>
      </button>
      <button type="button" class="agy-pop-item" data-more-act="workflow">
        <span class="agy-pop-item-title">${esc(tr("Workflow 模板"))}</span><span>›</span>
      </button>
      <button type="button" class="agy-pop-item" data-more-act="changes"${hasCascade ? "" : " disabled style='opacity:0.45'"}>
        <span class="agy-pop-item-title">${esc(tr("本会话改动 (Changes)"))}</span><span>›</span>
      </button>
      <button type="button" class="agy-pop-item" data-more-act="git"${hasCascade ? "" : " disabled style='opacity:0.45'"}>
        <span class="agy-pop-item-title">${esc(tr("Git 提交、分支与 PR"))}</span><span>›</span>
      </button>
      <button type="button" class="agy-pop-item" data-more-act="btw"${hasCascade ? "" : " disabled style='opacity:0.45'"}>
        <span class="agy-pop-item-title">${esc(tr("旁路快问 (/btw)"))}</span><span>›</span>
      </button>
      <div class="agy-pop-divider"></div>
      <button type="button" class="agy-pop-item" data-more-act="quota">
        <span class="agy-pop-item-title">${esc(tr("查看额度使用"))}</span><span>›</span>
      </button>
      <button type="button" class="agy-pop-item" data-more-act="settings">
        <span class="agy-pop-item-title">${esc(tr("系统设置"))}</span><span>›</span>
      </button>
    `;
    const pop = openAnchoredPopover(anchorEl, html, { id: "chat-more", placement: "below", align: "end", width: 224 });
    if (!pop) return;
    pop.querySelector('[data-more-act="tools"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      window.Phase3?.openToolsBoard?.("mcp");
    });
    pop.querySelector('[data-more-act="workflow"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openWorkflowSheet === "function") openWorkflowSheet(false);
    });
    pop.querySelector('[data-more-act="changes"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openChangesSheet === "function") openChangesSheet();
    });
    pop.querySelector('[data-more-act="git"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openGitSheet === "function") openGitSheet();
    });
    pop.querySelector('[data-more-act="btw"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (hasCascade) window.V233?.openBtwModal?.({ parentCascadeId: activeCascadeId });
    });
    pop.querySelector('[data-more-act="quota"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openQuotaSheet === "function") openQuotaSheet();
    });
    pop.querySelector('[data-more-act="settings"]')?.addEventListener("click", () => {
      closeAnchoredPopover();
      if (typeof openSettingsSheet === "function") openSettingsSheet();
      syncUIPrefsFromGateway({ force: false, rerenderOnChange: true });
    });
  }

  // --- Dictation (Microphone button: prefers Phase3 native gateway streaming dictation, falls back to Web Speech API) ---
  let dictationPollStopTimer = 0;

  function clearDictationPollTimer() {
    if (dictationPollStopTimer) {
      clearInterval(dictationPollStopTimer);
      dictationPollStopTimer = 0;
    }
  }

  function toggleDictation() {
    const btn = document.getElementById("btn-dictate");
    const input = document.getElementById("chat-input");
    if (window.Phase3 && typeof window.Phase3.startDictation === "function" && typeof window.Phase3.stopDictation === "function") {
      if (window.Phase3.isDictating) {
        clearDictationPollTimer();
        window.Phase3.stopDictation();
        btn?.classList.remove("is-listening");
      } else {
        clearDictationPollTimer();
        btn?.classList.add("is-listening");
        Promise.resolve(window.Phase3.startDictation()).catch(() => {
          clearDictationPollTimer();
          btn?.classList.remove("is-listening");
        });
        dictationPollStopTimer = setInterval(() => {
          if (!window.Phase3?.isDictating) {
            btn?.classList.remove("is-listening");
            clearDictationPollTimer();
          }
        }, 400);
      }
      return;
    }
    if (state.dictating && state.dictationRecognition) {
      try { state.dictationRecognition.stop(); } catch (_) {}
      state.dictating = false;
      btn?.classList.remove("is-listening");
      return;
    }
    const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
    if (!SR) {
      if (typeof WebVoiceCallManager !== "undefined" && !WebVoiceCallManager.isInCall) {
        WebVoiceCallManager.startCall();
      } else {
        showToast?.(tr("当前浏览器不支持网页听写，可使用右侧语音通话按钮"));
      }
      return;
    }
    try {
      const rec = new SR();
      const docLang = document.documentElement.getAttribute("lang") || "zh-CN";
      rec.lang = docLang === "en" ? "en-US" : (docLang === "ja" ? "ja-JP" : (docLang === "zh-Hant" ? "zh-TW" : "zh-CN"));
      rec.interimResults = true;
      rec.continuous = false;
      const baseText = input ? input.value : "";
      const prefix = baseText && !/\s$/.test(baseText) ? `${baseText} ` : baseText;
      rec.onstart = () => {
        state.dictating = true;
        btn?.classList.add("is-listening");
      };
      rec.onresult = (e) => {
        if (!input) return;
        let transcript = "";
        for (let i = 0; i < e.results.length; i++) {
          transcript += e.results[i][0]?.transcript || "";
        }
        input.value = prefix + transcript;
        input.dispatchEvent(new Event("input", { bubbles: true }));
      };
      rec.onerror = () => {
        state.dictating = false;
        btn?.classList.remove("is-listening");
      };
      rec.onend = () => {
        state.dictating = false;
        state.dictationRecognition = null;
        btn?.classList.remove("is-listening");
        input?.focus();
      };
      state.dictationRecognition = rec;
      rec.start();
    } catch (_) {
      state.dictating = false;
      btn?.classList.remove("is-listening");
    }
  }

  // --- Global Onyx Custom Select Controller (replaces all native <select> popups) ---
  const customSelectMeta = new WeakMap();
  const customSelectRegistry = new Set();
  const customSelectState = {
    initialized: false,
    protoHooked: false,
    rootObserver: null,
    popoverEl: null,
    openSelect: null,
    activeOptionIdx: -1,
    globalListenersBound: false,
  };

  function getSelectOptionsList(selectEl) {
    if (!selectEl) return [];
    if (selectEl.options && typeof selectEl.options.length === "number") {
      return Array.from(selectEl.options);
    }
    if (typeof selectEl.querySelectorAll === "function") {
      return Array.from(selectEl.querySelectorAll("option"));
    }
    return Array.isArray(selectEl.children)
      ? selectEl.children.filter((c) => String(c?.tagName || "").toUpperCase() === "OPTION")
      : [];
  }

  function resolveSelectedOption(selectEl) {
    if (!selectEl) return null;
    if (selectEl.selectedOptions && selectEl.selectedOptions.length > 0) {
      return selectEl.selectedOptions[0];
    }
    const opts = getSelectOptionsList(selectEl);
    if (typeof selectEl.selectedIndex === "number" && selectEl.selectedIndex >= 0 && opts[selectEl.selectedIndex]) {
      return opts[selectEl.selectedIndex];
    }
    const val = selectEl.value;
    const byVal = opts.find((o) => String(o.value ?? "") === String(val ?? ""));
    if (byVal) return byVal;
    const byAttr = opts.find((o) => Boolean(o.selected) || (typeof o.hasAttribute === "function" && o.hasAttribute("selected")));
    return byAttr || opts[0] || null;
  }

  function detectCustomSelectVariant(selectEl) {
    if (!selectEl) return "compact";
    const cl = selectEl.classList;
    const id = String(selectEl.id || "");
    if (id === "p3-auto-logs-file" || (cl && cl.contains("p4-bv-tabs"))) return "mini";
    if (cl && cl.contains("p3-input")) return "block";
    return "compact";
  }

  function ensureCustomSelectPopover() {
    if (customSelectState.popoverEl) return customSelectState.popoverEl;
    if (typeof document === "undefined" || typeof document.createElement !== "function") return null;
    let pop = typeof document.getElementById === "function" ? document.getElementById("agy-select-popover") : null;
    if (!pop) {
      pop = document.createElement("div");
      pop.id = "agy-select-popover";
      pop.className = "agy-select-popover agy-popover hidden";
      pop.setAttribute("role", "listbox");
      pop.setAttribute("tabindex", "-1");
      if (document.body && typeof document.body.appendChild === "function") {
        document.body.appendChild(pop);
      }
    }
    if (typeof window !== "undefined" && window.AgyPopover) {
      window.AgyPopover.ensure(pop, "auto");
    }
    customSelectState.popoverEl = pop;
    return pop;
  }

  function closeCustomSelect({ restoreFocus = false, fromPopover = false } = {}) {
    const prevSelect = customSelectState.openSelect;
    const prevMeta = prevSelect ? customSelectMeta.get(prevSelect) : null;
    customSelectState.openSelect = null;
    customSelectState.activeOptionIdx = -1;
    const pop = customSelectState.popoverEl;
    if (pop) {
      if (!fromPopover && typeof window !== "undefined" && window.AgyPopover) {
        window.AgyPopover.close(pop, { silent: true });
      } else {
        pop.classList?.add("hidden");
      }
      pop.replaceChildren?.();
      if (pop.style) {
        pop.style.left = "";
        pop.style.top = "";
        pop.style.bottom = "";
        pop.style.right = "";
        pop.style.width = "";
        pop.style.maxHeight = "";
      }
      pop.removeAttribute?.("data-open-for");
    }
    if (prevMeta?.trigger) {
      prevMeta.trigger.setAttribute?.("aria-expanded", "false");
      prevMeta.trigger.classList?.remove("is-open");
      if (restoreFocus && typeof prevMeta.trigger.focus === "function") {
        try { prevMeta.trigger.focus(); } catch (_) {}
      }
    }
  }

  function applyCustomSelectOptionHighlight(pop, nextIdx) {
    if (!pop || typeof pop.querySelectorAll !== "function") return;
    const btns = Array.from(pop.querySelectorAll(".agy-select-option:not([disabled])"));
    if (!btns.length) {
      customSelectState.activeOptionIdx = -1;
      return;
    }
    const clamped = ((nextIdx % btns.length) + btns.length) % btns.length;
    customSelectState.activeOptionIdx = clamped;
    btns.forEach((btn, idx) => {
      btn.classList?.toggle("is-highlighted", idx === clamped);
    });
    const target = btns[clamped];
    if (target && typeof target.scrollIntoView === "function") {
      try { target.scrollIntoView({ block: "nearest" }); } catch (_) {}
    }
  }

  function selectCustomOptionValue(selectEl, value) {
    if (!selectEl) return;
    const prevVal = selectEl.value;
    selectEl.value = value;
    syncCustomSelect(selectEl);
    closeCustomSelect({ restoreFocus: true });
    if (String(prevVal) !== String(selectEl.value) && typeof selectEl.dispatchEvent === "function") {
      try {
        const EvCtor = typeof Event === "function" ? Event : null;
        if (EvCtor) {
          selectEl.dispatchEvent(new EvCtor("input", { bubbles: true }));
          selectEl.dispatchEvent(new EvCtor("change", { bubbles: true }));
        } else {
          selectEl.dispatchEvent({ type: "input", bubbles: true });
          selectEl.dispatchEvent({ type: "change", bubbles: true });
        }
      } catch (_) {}
    }
  }

  function renderCustomSelectPopover(selectEl) {
    const pop = ensureCustomSelectPopover();
    const meta = customSelectMeta.get(selectEl);
    if (!pop || !meta) return null;

    const currentVal = String(selectEl.value ?? "");
    const parts = [];
    const childList = selectEl.children && selectEl.children.length > 0
      ? Array.from(selectEl.children)
      : getSelectOptionsList(selectEl);

    const renderOptionBtn = (opt) => {
      const val = String(opt.value ?? "");
      const label = (opt.textContent || opt.label || val).trim();
      const isSel = val === currentVal;
      const isDis = Boolean(opt.disabled);
      return `<button type="button" class="agy-select-option${isSel ? " is-selected" : ""}" role="option" aria-selected="${isSel ? "true" : "false"}" data-opt-value="${esc(val)}"${isDis ? " disabled" : ""}>
        <span class="agy-select-option-label" data-i18n-skip="1">${esc(label)}</span>
        <span class="agy-select-option-check" aria-hidden="true">${isSel ? SVG_CHECK : ""}</span>
      </button>`;
    };

    for (const child of childList) {
      const tag = String(child?.tagName || "").toUpperCase();
      if (tag === "OPTGROUP") {
        const grpLabel = String(child.label || child.getAttribute?.("label") || "").trim();
        if (grpLabel) {
          parts.push(`<div class="agy-select-group-label" data-i18n-skip="1">${esc(grpLabel)}</div>`);
        }
        const subOpts = child.children ? Array.from(child.children) : [];
        for (const sub of subOpts) {
          if (String(sub?.tagName || "").toUpperCase() === "OPTION") {
            parts.push(renderOptionBtn(sub));
          }
        }
      } else if (tag === "OPTION") {
        parts.push(renderOptionBtn(child));
      }
    }

    if (!parts.length) {
      parts.push(`<div class="agy-select-empty">${esc(tr("暂无可选项"))}</div>`);
    }

    pop.innerHTML = parts.join("");
    pop.setAttribute?.("data-open-for", selectEl.id || "");
    if (typeof pop.querySelectorAll === "function") {
      const optBtns = Array.from(pop.querySelectorAll(".agy-select-option"));
      let selectedEnabledIdx = -1;
      let enabledIdx = 0;
      optBtns.forEach((btn) => {
        if (!btn.disabled) {
          if (btn.classList?.contains("is-selected")) selectedEnabledIdx = enabledIdx;
          const myIdx = enabledIdx;
          btn.addEventListener?.("mouseenter", () => applyCustomSelectOptionHighlight(pop, myIdx));
          enabledIdx += 1;
        }
        btn.addEventListener?.("click", (e) => {
          e.stopPropagation?.();
          if (btn.disabled) return;
          const v = btn.getAttribute?.("data-opt-value") ?? "";
          selectCustomOptionValue(selectEl, v);
        });
      });
      if (selectedEnabledIdx >= 0) {
        applyCustomSelectOptionHighlight(pop, selectedEnabledIdx);
      } else {
        customSelectState.activeOptionIdx = -1;
      }
    }
    return pop;
  }

  function positionCustomSelectPopover(pop, trigger) {
    if (!pop || !trigger || !pop.style) return;
    const vw = typeof window !== "undefined" && Number(window.innerWidth) > 0 ? window.innerWidth : 390;
    const vh = typeof window !== "undefined" && Number(window.innerHeight) > 0 ? window.innerHeight : 844;
    const rect = typeof trigger.getBoundingClientRect === "function"
      ? trigger.getBoundingClientRect()
      : { left: 16, right: 200, top: 120, bottom: 152, width: 184, height: 32 };
    const popRect = typeof pop.getBoundingClientRect === "function"
      ? pop.getBoundingClientRect()
      : { width: 200, height: 220 };
    const minW = Math.max(rect.width || 0, 168);
    const popW = Math.min(Math.max(minW, popRect.width || 0), Math.min(340, vw - 20));
    pop.style.width = `${Math.round(popW)}px`;

    const alignEnd = (rect.left + (rect.width || 0) / 2) > (vw / 2);
    let left = alignEnd ? (rect.right - popW) : rect.left;
    left = Math.max(10, Math.min(left, vw - popW - 10));
    pop.style.left = `${Math.round(left)}px`;
    pop.style.right = "auto";

    const gap = 6;
    const spaceBelow = vh - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const estimatedH = Math.min(popRect.height || 240, 320);
    const placeBelow = spaceBelow >= Math.min(estimatedH, 200) || spaceBelow >= spaceAbove;
    if (placeBelow) {
      pop.style.top = `${Math.round(Math.max(10, rect.bottom + gap))}px`;
      pop.style.bottom = "auto";
      pop.style.maxHeight = `${Math.max(120, Math.min(320, Math.round(spaceBelow)))}px`;
      pop.style.transformOrigin = alignEnd ? "top right" : "top left";
    } else {
      pop.style.bottom = `${Math.round(Math.max(10, vh - rect.top + gap))}px`;
      pop.style.top = "auto";
      pop.style.maxHeight = `${Math.max(120, Math.min(320, Math.round(spaceAbove)))}px`;
      pop.style.transformOrigin = alignEnd ? "bottom right" : "bottom left";
    }
  }

  function openCustomSelect(selectEl) {
    if (!selectEl || selectEl.disabled) return null;
    const meta = customSelectMeta.get(selectEl) || upgradeCustomSelect(selectEl);
    if (!meta) return null;

    if (customSelectState.openSelect === selectEl) {
      closeCustomSelect();
      return null;
    }

    const existingPop = ensureCustomSelectPopover();
    if (existingPop && typeof window !== "undefined" && window.AgyPopover?.wasJustDismissedBy?.(existingPop, meta.trigger)) {
      return null;
    }

    closeAnchoredPopover();
    if (typeof dismissWebModelPicker === "function") dismissWebModelPicker();
    if (typeof window !== "undefined" && window.Phase3?.closePermMenu) {
      window.Phase3.closePermMenu();
    } else {
      document.getElementById?.("phase3-perm-menu")?.classList?.add("hidden");
    }
    closeCustomSelect();

    const pop = renderCustomSelectPopover(selectEl);
    if (!pop) return null;

    customSelectState.openSelect = selectEl;
    meta.trigger.setAttribute?.("aria-expanded", "true");
    meta.trigger.classList?.add("is-open");

    if (typeof window !== "undefined" && window.AgyPopover) {
      const vw = Number(window.innerWidth) > 0 ? window.innerWidth : 390;
      const vh = Number(window.innerHeight) > 0 ? window.innerHeight : 844;
      const rect = typeof meta.trigger.getBoundingClientRect === "function"
        ? meta.trigger.getBoundingClientRect()
        : { left: 16, right: 200, top: 120, bottom: 152, width: 184, height: 32 };
      const alignEnd = (rect.left + (rect.width || 0) / 2) > (vw / 2);
      const spaceBelow = vh - rect.bottom - 12;
      const spaceAbove = rect.top - 12;
      const placement = (spaceBelow >= 200 || spaceBelow >= spaceAbove) ? "below" : "above";
      const res = window.AgyPopover.open(pop, {
        anchorEl: meta.trigger,
        anchorName: "--agy-select-anchor",
        placement,
        align: alignEnd ? "end" : "start",
        onClose: () => closeCustomSelect({ fromPopover: true }),
        fallbackPosition: (p, trig) => positionCustomSelectPopover(p, trig),
      });
      if (res && res.toggledOff) {
        closeCustomSelect();
        return null;
      }
      if (res && res.usedAnchor && pop.style) {
        pop.style.width = "";
        pop.style.maxHeight = "";
        pop.style.transformOrigin = `${placement === "below" ? "top" : "bottom"} ${alignEnd ? "right" : "left"}`;
      }
    } else {
      pop.classList?.remove("hidden");
      positionCustomSelectPopover(pop, meta.trigger);
    }
    return pop;
  }

  function syncCustomSelect(selectEl) {
    const meta = customSelectMeta.get(selectEl);
    if (!meta) return false;
    const selectedOpt = resolveSelectedOption(selectEl);
    const text = (selectedOpt?.textContent || selectedOpt?.label || "").trim();
    meta.labelEl.textContent = text || tr("请选择");

    const isHidden = Boolean(
      selectEl.hidden ||
      selectEl.classList?.contains("hidden") ||
      (selectEl.style && selectEl.style.display === "none")
    );
    meta.trigger.classList?.toggle("hidden", isHidden);
    meta.trigger.disabled = Boolean(selectEl.disabled);
    meta.trigger.classList?.toggle("is-disabled", Boolean(selectEl.disabled));

    const ariaLabel = selectEl.getAttribute?.("aria-label");
    if (ariaLabel) meta.trigger.setAttribute?.("aria-label", ariaLabel);
    const ariaLabelledBy = selectEl.getAttribute?.("aria-labelledby");
    if (ariaLabelledBy) meta.trigger.setAttribute?.("aria-labelledby", ariaLabelledBy);

    if (customSelectState.openSelect === selectEl) {
      if (isHidden || selectEl.disabled) {
        closeCustomSelect();
      } else {
        renderCustomSelectPopover(selectEl);
        if (!window.AgyPopover?.supportsAnchorPositioning) {
          positionCustomSelectPopover(customSelectState.popoverEl, meta.trigger);
        }
      }
    }
    return true;
  }

  function cleanupCustomSelect(selectEl) {
    const meta = customSelectMeta.get(selectEl);
    if (!meta) return;
    if (customSelectState.openSelect === selectEl) {
      closeCustomSelect();
    }
    try { meta.observer?.disconnect?.(); } catch (_) {}
    if (meta.trigger?.parentNode) {
      try { meta.trigger.parentNode.removeChild(meta.trigger); } catch (_) {}
    }
    customSelectMeta.delete(selectEl);
    customSelectRegistry.delete(selectEl);
    selectEl.classList?.remove("agy-select-native");
    selectEl.removeAttribute?.("data-agy-select-upgraded");
    selectEl.removeAttribute?.("tabindex");
    selectEl.removeAttribute?.("aria-hidden");
  }

  function upgradeCustomSelect(selectEl) {
    if (!selectEl || String(selectEl.tagName || "").toUpperCase() !== "SELECT") return null;
    if (selectEl.multiple) return null;
    if (selectEl.hasAttribute?.("data-agy-native-select")) return null;
    const existing = customSelectMeta.get(selectEl);
    if (existing) {
      syncCustomSelect(selectEl);
      return existing;
    }
    if (typeof document === "undefined" || typeof document.createElement !== "function") return null;

    selectEl.classList?.add("agy-select-native");
    selectEl.setAttribute?.("data-agy-select-upgraded", "1");
    selectEl.setAttribute?.("tabindex", "-1");
    selectEl.setAttribute?.("aria-hidden", "true");

    const variant = detectCustomSelectVariant(selectEl);
    const trigger = document.createElement("button");
    trigger.type = "button";
    trigger.className = `agy-select-trigger agy-select-trigger--${variant}`;
    trigger.setAttribute?.("data-agy-select-trigger", "1");
    if (selectEl.id) {
      trigger.setAttribute?.("data-agy-select-for", selectEl.id);
    }
    trigger.setAttribute?.("aria-haspopup", "listbox");
    trigger.setAttribute?.("aria-expanded", "false");

    const labelEl = document.createElement("span");
    labelEl.className = "agy-select-label";
    labelEl.setAttribute?.("data-i18n-skip", "1");

    const chevronEl = document.createElement("span");
    chevronEl.className = "agy-select-chevron";
    chevronEl.setAttribute?.("aria-hidden", "true");
    chevronEl.innerHTML = SVG_CHEVRON_DOWN;

    trigger.appendChild?.(labelEl);
    trigger.appendChild?.(chevronEl);

    if (selectEl.parentNode && typeof selectEl.parentNode.insertBefore === "function") {
      selectEl.parentNode.insertBefore(trigger, selectEl.nextSibling || null);
    }

    let selectObserver = null;
    if (typeof MutationObserver === "function") {
      try {
        selectObserver = new MutationObserver(() => {
          syncCustomSelect(selectEl);
        });
        selectObserver.observe(selectEl, {
          childList: true,
          subtree: true,
          characterData: true,
          attributes: true,
          attributeFilter: ["class", "disabled", "hidden", "style", "aria-label", "aria-labelledby", "selected"],
        });
      } catch (_) {
        selectObserver = null;
      }
    }

    const meta = { select: selectEl, trigger, labelEl, observer: selectObserver };
    customSelectMeta.set(selectEl, meta);
    customSelectRegistry.add(selectEl);

    trigger.addEventListener?.("click", (e) => {
      e.preventDefault?.();
      e.stopPropagation?.();
      openCustomSelect(selectEl);
    });
    trigger.addEventListener?.("keydown", (e) => {
      const k = e.key;
      if (k === "ArrowDown" || k === "ArrowUp" || k === "Enter" || k === " ") {
        e.preventDefault?.();
        e.stopPropagation?.();
        if (customSelectState.openSelect !== selectEl) {
          openCustomSelect(selectEl);
        } else if (k === "ArrowDown") {
          applyCustomSelectOptionHighlight(customSelectState.popoverEl, customSelectState.activeOptionIdx + 1);
        } else if (k === "ArrowUp") {
          applyCustomSelectOptionHighlight(customSelectState.popoverEl, customSelectState.activeOptionIdx - 1);
        }
      }
    });

    selectEl.addEventListener?.("change", () => syncCustomSelect(selectEl));
    selectEl.addEventListener?.("input", () => syncCustomSelect(selectEl));

    syncCustomSelect(selectEl);
    return meta;
  }

  function upgradeAllCustomSelects(root) {
    const scope = root || (typeof document !== "undefined" ? document : null);
    if (!scope) return 0;
    let count = 0;
    if (String(scope.tagName || "").toUpperCase() === "SELECT") {
      if (upgradeCustomSelect(scope)) count += 1;
      return count;
    }
    if (typeof scope.querySelectorAll === "function") {
      const nodes = scope.querySelectorAll("select");
      for (const sel of nodes) {
        if (upgradeCustomSelect(sel)) count += 1;
      }
    }
    return count;
  }

  function syncAllCustomSelects() {
    for (const sel of Array.from(customSelectRegistry)) {
      if (sel.isConnected === false) {
        cleanupCustomSelect(sel);
        continue;
      }
      syncCustomSelect(sel);
    }
  }

  function installSelectPrototypeHooks() {
    if (customSelectState.protoHooked) return;
    if (typeof HTMLSelectElement === "undefined" || !HTMLSelectElement.prototype) return;
    customSelectState.protoHooked = true;
    for (const prop of ["value", "selectedIndex"]) {
      try {
        const desc = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, prop);
        if (!desc || typeof desc.set !== "function" || typeof desc.get !== "function") continue;
        Object.defineProperty(HTMLSelectElement.prototype, prop, {
          configurable: true,
          enumerable: desc.enumerable,
          get() {
            return desc.get.call(this);
          },
          set(nextVal) {
            desc.set.call(this, nextVal);
            if (customSelectMeta.has(this)) {
              syncCustomSelect(this);
            }
          },
        });
      } catch (_) {}
    }
  }

  function bindCustomSelectGlobalListeners() {
    if (customSelectState.globalListenersBound) return;
    if (typeof document === "undefined" || typeof document.addEventListener !== "function") return;
    customSelectState.globalListenersBound = true;

    document.addEventListener("click", (e) => {
      if (typeof window !== "undefined" && window.AgyPopover?.supportsPopover) return;
      if (!customSelectState.openSelect) return;
      const target = e.target;
      const pop = customSelectState.popoverEl;
      const meta = customSelectMeta.get(customSelectState.openSelect);
      const inPop = pop && typeof pop.contains === "function" && pop.contains(target);
      const inTrigger = meta?.trigger && typeof meta.trigger.contains === "function" && meta.trigger.contains(target);
      if (!inPop && !inTrigger) {
        closeCustomSelect();
      }
    });

    document.addEventListener("keydown", (e) => {
      if (!customSelectState.openSelect) return;
      const pop = customSelectState.popoverEl;
      const k = e.key;
      if (k === "Escape" || k === "Tab") {
        e.preventDefault?.();
        closeCustomSelect({ restoreFocus: k === "Escape" });
        return;
      }
      if (!pop || typeof pop.querySelectorAll !== "function") return;
      const enabledBtns = Array.from(pop.querySelectorAll(".agy-select-option:not([disabled])"));
      if (!enabledBtns.length) return;
      if (k === "ArrowDown") {
        e.preventDefault?.();
        applyCustomSelectOptionHighlight(pop, customSelectState.activeOptionIdx < 0 ? 0 : customSelectState.activeOptionIdx + 1);
      } else if (k === "ArrowUp") {
        e.preventDefault?.();
        applyCustomSelectOptionHighlight(pop, customSelectState.activeOptionIdx < 0 ? enabledBtns.length - 1 : customSelectState.activeOptionIdx - 1);
      } else if (k === "Home") {
        e.preventDefault?.();
        applyCustomSelectOptionHighlight(pop, 0);
      } else if (k === "End") {
        e.preventDefault?.();
        applyCustomSelectOptionHighlight(pop, enabledBtns.length - 1);
      } else if (k === "Enter" || k === " ") {
        e.preventDefault?.();
        const target = enabledBtns[customSelectState.activeOptionIdx] || enabledBtns[0];
        if (target) {
          selectCustomOptionValue(customSelectState.openSelect, target.getAttribute?.("data-opt-value") ?? "");
        }
      }
    });
  }

  function initCustomSelects(root) {
    installSelectPrototypeHooks();
    bindCustomSelectGlobalListeners();
    upgradeAllCustomSelects(root);
    if (!customSelectState.initialized && typeof MutationObserver === "function") {
      const target = root || (typeof document !== "undefined" ? (document.body || document.documentElement) : null);
      if (target) {
        try {
          customSelectState.rootObserver = new MutationObserver((mutations) => {
            for (const m of mutations || []) {
              if (m.addedNodes) {
                for (const node of m.addedNodes) {
                  if (!node || node.nodeType !== 1) continue;
                  upgradeAllCustomSelects(node);
                }
              }
              if (m.removedNodes) {
                for (const node of m.removedNodes) {
                  if (!node || node.nodeType !== 1) continue;
                  if (String(node.tagName || "").toUpperCase() === "SELECT") {
                    cleanupCustomSelect(node);
                  } else if (typeof node.querySelectorAll === "function") {
                    for (const sel of node.querySelectorAll("select")) {
                      cleanupCustomSelect(sel);
                    }
                  }
                }
              }
            }
          });
          customSelectState.rootObserver.observe(target, { childList: true, subtree: true });
          customSelectState.initialized = true;
        } catch (_) {}
      }
    }
    return AgyCustomSelect;
  }

  const AgyCustomSelect = {
    init: initCustomSelects,
    upgrade: upgradeCustomSelect,
    upgradeAll: upgradeAllCustomSelects,
    sync: syncCustomSelect,
    syncAll: syncAllCustomSelects,
    open: openCustomSelect,
    close: closeCustomSelect,
    isOpen: () => Boolean(customSelectState.openSelect),
    getTrigger: (selectEl) => customSelectMeta.get(selectEl)?.trigger || null,
  };

  // --- Init Wiring ---
  function init() {
    if (state.initialized) return;
    state.initialized = true;

    applySidebarState();
    applyWorkspaceFullscreenState();
    const initialInput = document.getElementById("chat-input");
    if (state.composerCollapsed && initialInput && String(initialInput.value || "").trim()) {
      state.composerCollapsed = false;
    }
    applyComposerCollapsedState();
    syncHomeTabsUI();
    syncLanguageLabel();
    updateFilterButtonState();
    syncHeaderTrayLayout();
    syncThemeColor();
    applyGlobalCornerRadius(state.uiPrefs.globalCornerRadius);
    syncUIPrefsFromGateway({ force: true, rerenderOnChange: true });
    loadProjectsForShell(false);
    AgyCustomSelect.init();

    // Sidebar controls
    document.getElementById("btn-sidebar-collapse")?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      setSidebarCollapsed(true);
    });
    document.getElementById("btn-sidebar-expand")?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      setSidebarCollapsed(false);
    });
    document.getElementById("btn-sidebar-search-toggle")?.addEventListener("click", () => toggleSearchBar());
    document.getElementById("btn-agy-mobile-search")?.addEventListener("click", () => toggleSearchBar());
    document.getElementById("btn-agy-new-chat")?.addEventListener("click", () => {
      if (state.composerCollapsed) setComposerCollapsed(false, { persist: false });
      const ctx = resolveCurrentWorkspaceContext();
      if (typeof startDraftSession === "function") {
        startDraftSession(ctx.isPure
          ? { isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" }
          : { isPure: false, name: ctx.name, path: ctx.path, uri: ctx.uri || (ctx.path ? `file://${ctx.path}` : "") });
      }
    });
    document.getElementById("btn-agy-automations")?.addEventListener("click", () => {
      window.Phase3?.openToolsBoard?.("automations");
    });
    document.getElementById("btn-agy-extensions")?.addEventListener("click", () => {
      window.Phase3?.openToolsBoard?.("mcp");
    });

    // 3-Tab Switcher (任务 | 已完成 | 项目)
    document.getElementById("tab-home-chats")?.addEventListener("click", () => setHomeTab("tasks"));
    document.getElementById("tab-home-completed")?.addEventListener("click", () => setHomeTab("completed"));
    document.getElementById("tab-home-projects")?.addEventListener("click", () => setHomeTab("projects"));

    // Filter & Language popovers
    document.getElementById("btn-agy-filter")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openFilterPopover(e.currentTarget);
    });
    document.getElementById("btn-agy-lang")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openLanguagePopover(e.currentTarget);
    });

    // Top chat header controls & mobile collapsible actions tray
    document.getElementById("btn-agy-header-tray-toggle")?.addEventListener("click", (e) => {
      e.stopPropagation();
      toggleHeaderTray();
    });
    document.getElementById("btn-agy-chat-more")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openChatMorePopover(e.currentTarget);
    });
    document.getElementById("btn-agy-chat-changes")?.addEventListener("click", () => {
      if (state.changesSummary?.hasChanges && typeof openChangesSheet === "function") {
        openChangesSheet();
      } else if (typeof openGitSheet === "function") {
        openGitSheet();
      }
    });

    // Composer outer context bar (Host | Project | Branch | Collapse V) & Unified Card/Sheet Fullscreen
    document.addEventListener("click", (e) => {
      const fsBtn = e.target && typeof e.target.closest === "function"
        ? e.target.closest("[data-agy-fullscreen-toggle]")
        : null;
      if (!fsBtn) return;
      e.preventDefault();
      e.stopPropagation();
      toggleWorkspaceFullscreen();
    });
    document.getElementById("btn-composer-collapse")?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      toggleComposerCollapsed();
    });
    document.getElementById("agy-context-bar")?.addEventListener("click", (e) => {
      if (!state.composerCollapsed) return;
      if (e.target && typeof e.target.closest === "function" && e.target.closest("button")) return;
      setComposerCollapsed(false);
    });
    document.getElementById("btn-ctx-host")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openHostPopover(e.currentTarget);
    });
    document.getElementById("btn-ctx-project")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openProjectPopover(e.currentTarget);
    });
    document.getElementById("btn-ctx-branch")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openBranchPopover(e.currentTarget);
    });

    // Dictation mic button
    document.getElementById("btn-dictate")?.addEventListener("click", toggleDictation);

    // Collapse top-right expandable search bar when clicking empty / outside areas
    document.addEventListener("pointerdown", (e) => {
      const wrap = document.getElementById("agy-search-wrap");
      if (!wrap || wrap.classList.contains("is-collapsed")) return;
      const target = e.target;
      if (target && typeof target.closest === "function") {
        if (target.closest("#agy-search-wrap, #btn-agy-mobile-search, #btn-sidebar-search-toggle")) return;
        // Let clicks on search result items navigate first without shifting DOM before click fires
        if (target.closest("[data-agy-conv-id], .conv-swipe-wrapper, #content-hits")) return;
      }
      toggleSearchBar(false);
    });

    // Global dismissal & Cmd/Ctrl+K shortcut
    document.addEventListener("click", (e) => {
      if (typeof window !== "undefined" && window.AgyPopover?.supportsPopover) return;
      const pop = document.getElementById("agy-anchor-popover");
      if (pop && !pop.classList.contains("hidden") && !e.target.closest("#agy-anchor-popover")) {
        if (!state.activePopoverTrigger || !state.activePopoverTrigger.contains(e.target)) {
          closeAnchoredPopover();
        }
      }
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        const searchWrap = document.getElementById("agy-search-wrap");
        const hadOpenSearch = Boolean(searchWrap && !searchWrap.classList.contains("is-collapsed"));
        if (hadOpenSearch) {
          toggleSearchBar(false);
        }
        if (!(typeof window !== "undefined" && window.AgyPopover?.supportsPopover)) {
          closeAnchoredPopover();
          if (typeof dismissWebModelPicker === "function") dismissWebModelPicker();
        }
        const hasOpenDialog = Boolean(document.querySelector?.("dialog[open]"));
        const activeTag = String(document.activeElement?.tagName || "").toUpperCase();
        if (!hadOpenSearch && !hasOpenDialog && state.workspaceFullscreen && activeTag !== "TEXTAREA" && activeTag !== "INPUT") {
          setWorkspaceFullscreen(false);
        }
      }
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        if (state.sidebarCollapsed && isSplitLayout()) setSidebarCollapsed(false);
        toggleSearchBar(true);
      }
    });
    window.addEventListener("resize", () => {
      applySidebarState();
      applyWorkspaceFullscreenState();
      syncHeaderTrayLayout();
      syncThemeColor();
      closeAnchoredPopover();
      closeCustomSelect();
      if (typeof dismissWebModelPicker === "function") dismissWebModelPicker();
    });
    if (window.matchMedia) {
      try {
        const mq = window.matchMedia("(prefers-color-scheme: dark)");
        if (typeof mq.addEventListener === "function") {
          mq.addEventListener("change", syncThemeColor);
        } else if (typeof mq.addListener === "function") {
          mq.addListener(syncThemeColor);
        }
      } catch (_) {}
    }
    window.addEventListener("mgy:languagechange", () => {
      syncHeaderTrayLayout();
      applyComposerCollapsedState();
      applyWorkspaceFullscreenState();
      syncLanguageLabel();
      AgyCustomSelect.syncAll();
    });
    window.addEventListener("storage", (e) => {
      if (!e || e.key !== UI_PREFS_STORAGE_KEY || !e.newValue) return;
      try {
        adoptUIPrefs(JSON.parse(e.newValue), { rerenderList: true });
      } catch (_) {}
    });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        syncUIPrefsFromGateway({ force: false, rerenderOnChange: true });
        const curItems = collectActiveTrajectoryItems();
        if (curItems.length > 0) {
          const next = classifyTasksForTab(curItems);
          const nextSig = computeTasksSignature(next);
          if (nextSig !== state.lastVisibleTasksSignature) {
            state.lastVisibleTasksSignature = nextSig;
            syncTasksTabCount(curItems);
            refreshConversationListForUIPrefs();
          }
          syncCompletedDismissTimer(curItems);
        }
      }
    });
  }

  window.AgyShellHelpers = {
    normalizeHomeTab,
    classifyTasksForTab,
    normalizeWorkspaceKey,
    extractWorkspaceInfoFromItem,
    buildProjectTree,
    formatCompactRelativeTime,
    clampCompletedTaskDismissMinutes,
    clampGlobalCornerRadius,
    deriveCornerRadiusTokens,
    applyGlobalCornerRadius,
    normalizeUIPrefs,
    pruneClickedCompletedMap,
  };

  window.AgyUIPrefs = AgyUIPrefs;
  window.AgyCustomSelect = AgyCustomSelect;

  // iOS 26/27 Standalone PWA: drop stale GPU compositing bitmap on #agy-chat-header
  // immediately after #view-chat slide-in transition finishes so header glyphs stay razor sharp.
  if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
    document.addEventListener("transitionend", (ev) => {
      try {
        if (document.documentElement?.getAttribute("data-ios-standalone") !== "1") return;
        const tEl = ev && ev.target;
        if (!tEl || tEl.id !== "view-chat" || !tEl.classList?.contains("active")) return;
        const hdr = document.getElementById("agy-chat-header");
        if (!hdr || !hdr.style) return;
        hdr.style.opacity = "0.999";
        void hdr.offsetHeight;
        hdr.style.opacity = "";
      } catch (_) {}
    }, true);
  }

  window.AgyShell = {
    init,
    isSplitLayout,
    isSidebarCollapsed: () => Boolean(state.sidebarCollapsed && isSplitLayout()),
    setSidebarCollapsed,
    isComposerCollapsed: () => Boolean(state.composerCollapsed),
    setComposerCollapsed,
    toggleComposerCollapsed,
    isWorkspaceFullscreen: () => Boolean(state.workspaceFullscreen && isSplitLayout()),
    setWorkspaceFullscreen,
    toggleWorkspaceFullscreen,
    syncFullscreenButtons,
    getHomeTab: () => state.homeTab,
    setHomeTab,
    toggleSearchBar,
    renderProjectTreeList,
    renderTasksList,
    renderCompletedList,
    syncTasksTabCount,
    recordCompletedTaskClick,
    setHeaderTrayExpanded,
    toggleHeaderTray,
    syncHeaderTrayIndicator,
    syncThemeColor,
    syncBreadcrumbAndContextBar,
    updateGitContext,
    renderDesktopWelcomeState,
    buildPcWelcomeStageHtml,
    openPlusMenuPopover,
    openAnchoredPopover,
    closeAnchoredPopover,
    loadProjectsForShell,
    syncLanguageLabel,
  };
})();
