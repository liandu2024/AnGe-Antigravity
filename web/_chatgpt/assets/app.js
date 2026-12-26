(function () {
  "use strict";

  const LS_ACTIVE_ENGINE = "mgy_active_engine";
  const LS_DEVICE_ID = "mgy_cx_draft_device_id";
  const LS_LAST_CWD = "mgy_cx_last_cwd";
  const LS_LAST_CWD_NODE = "agy_cx_last_cwd_node";
  const LS_SIDEBAR_COLLAPSED = "mgy_cx_sidebar_collapsed";
  const LS_SIDEBAR_WIDTH = "mgy_cx_sidebar_width_v1";
  const DEFAULT_SIDEBAR_WIDTH_PX = 256;
  const MIN_SIDEBAR_WIDTH_PX = 200;
  const MAX_SIDEBAR_WIDTH_CAP_PX = 480;
  const LS_COLLAPSED_PROJECTS = "cx_collapsed_projects_v1";
  const LS_EXPANDED_PROJECTS = "cx_expanded_projects_v1";
  const LS_HIDDEN_PROJECTS = "cx_hidden_projects_v1";
  const LS_QUOTA_COLLAPSED = "cx_quota_collapsed_v1";
  const LS_UNSYNCED_DRAFTS = "mgy_cx_unsynced_drafts_v1";
  const LS_PENDING_SUBMISSIONS = "mgy_cx_pending_submissions_v1";
  const LS_TASK_READS = "cx_task_reads_v1";
  const LS_PREFERRED_EFFORT = "mgy_cx_preferred_effort";
  const LS_THREADS_SNAPSHOT = "mgy_cx_threads_snapshot_v1";
  const THREADS_SNAPSHOT_MAX_ITEMS = 50;
  const DRAFT_SAVE_RETRY_DELAYS_MS = [1500, 3000, 6000];
  const APPROVAL_KEY_SEP = "::";
  const NODE_FIELDS = ["node", "mgy_node", "nodeId", "node_id", "source_node_id", "sourceNodeId"];
  const GATEWAY_FIELDS = ["gw", "gateway_id", "gatewayId"];

  function currentGatewayKey() {
    try {
      const href = window && window.location && (window.location.href || window.location.search || "");
      if (href) {
        const u = new URL(String(href), "http://local-gw");
        const g = String(u.searchParams.get("gw") || u.searchParams.get("gateway_id") || u.searchParams.get("gatewayId") || "").trim();
        if (g) return g;
      }
    } catch (_) {}
    return String(window.__MGY_GATEWAY_ID__ || "").trim();
  }

  function lastCwdStorageKeys(explicitGw) {
    const gw = String(explicitGw != null ? explicitGw : currentGatewayKey()).trim();
    if (!gw) {
      return { cwdKey: LS_LAST_CWD, nodeKey: LS_LAST_CWD_NODE };
    }
    return {
      cwdKey: LS_LAST_CWD + "::gw:" + gw,
      nodeKey: LS_LAST_CWD_NODE + "::gw:" + gw,
    };
  }

  function threadsSnapshotStorageKey(explicitGw) {
    const gw = String(explicitGw != null ? explicitGw : currentGatewayKey()).trim();
    return gw ? LS_THREADS_SNAPSHOT + "::gw:" + gw : LS_THREADS_SNAPSHOT;
  }

  function normalizeApprovalNodeKey(nodeId) {
    return String(nodeId || "").trim() || "local";
  }

  function isCompositeApprovalKey(key) {
    const s = String(key || "");
    const first = s.indexOf(APPROVAL_KEY_SEP);
    if (first < 0) return false;
    return s.indexOf(APPROVAL_KEY_SEP, first + APPROVAL_KEY_SEP.length) >= 0;
  }

  function makeApprovalCompositeKey(nodeId, threadId, approvalKey) {
    const k = String(approvalKey || "").trim();
    if (!k) return "";
    if (isCompositeApprovalKey(k)) return k;
    const gw = currentGatewayKey();
    const nk = normalizeApprovalNodeKey(nodeId);
    const scopedNode = gw ? gw + "@" + nk : nk;
    const tid = typeof rawThreadId === "function" ? String(rawThreadId(threadId) || "").trim() : String(threadId || "").trim();
    return scopedNode + APPROVAL_KEY_SEP + tid + APPROVAL_KEY_SEP + k;
  }

  class ApprovalRegistryMap extends Map {
    _resolveBareKey(rawKey) {
      const k = String(rawKey || "").trim();
      if (!k) return "";
      if (isCompositeApprovalKey(k) || super.has(k)) return k;
      const matches = [];
      for (const [ck, pa] of super.entries()) {
        if (pa && pa.approvalKey === k) {
          matches.push({ ck, pa });
        }
      }
      if (matches.length === 1) return matches[0].ck;
      if (matches.length > 1) {
        const actNode = normalizeApprovalNodeKey(state.activeThreadNodeId || state.activeNodeId || "local");
        const actTid = String(rawThreadId(state.activeThreadId) || "").trim();
        const exact = matches.filter(
          (m) => normalizeApprovalNodeKey(m.pa.nodeId) === actNode && String(rawThreadId(m.pa.threadId) || "").trim() === actTid
        );
        if (exact.length === 1) return exact[0].ck;
        const byNode = matches.filter((m) => normalizeApprovalNodeKey(m.pa.nodeId) === actNode);
        if (byNode.length === 1) return byNode[0].ck;
      }
      return "";
    }
    set(key, val) {
      if (isCompositeApprovalKey(key)) {
        return super.set(String(key), val);
      }
      const rawK = String((val && val.approvalKey) || key || "").trim();
      const knownNode = val && val.threadId && typeof getKnownThreadNodeId === "function" ? getKnownThreadNodeId(val.threadId) : "";
      const n = (val && val.nodeId) || knownNode || state.activeThreadNodeId || state.activeNodeId || "local";
      const t = (val && val.threadId) || state.activeThreadId || "";
      return super.set(makeApprovalCompositeKey(n, t, rawK), val);
    }
    get(key) {
      if (isCompositeApprovalKey(key)) return super.get(String(key));
      const ck = this._resolveBareKey(key);
      return ck ? super.get(ck) : undefined;
    }
    has(key) {
      if (isCompositeApprovalKey(key)) return super.has(String(key));
      const ck = this._resolveBareKey(key);
      if (ck) return true;
      const k = String(key || "").trim();
      if (!k) return false;
      for (const pa of super.values()) {
        if (pa && pa.approvalKey === k) return true;
      }
      return false;
    }
    delete(key) {
      if (isCompositeApprovalKey(key)) return super.delete(String(key));
      const ck = this._resolveBareKey(key);
      return ck ? super.delete(ck) : false;
    }
  }

  const state = {
    engines: {
      enabledEngines: ["chatgpt"],
      defaultEngine: "chatgpt",
      antigravity: { enabled: false, healthy: false, pendingApprovals: 0, runningCount: 0 },
      chatgpt: { enabled: true, healthy: false, takeoverState: "app_closed", pendingApprovals: 0, runningCount: 0, version: "" },
    },
    codexStatus: null,
    models: [],
    threads: [],
    threadsLoaded: false,
    threadsFromCache: false,
    lastSidebarRenderSig: "",
    searchQuery: "",
    activeThreadId: "",
    activeThreadNodeId: "",
    activeThread: null,
    pendingSwitchDetail: false,
    pinnedInitialNodeId: "",
    newThreadCwd: "",
    newThreadCwdNodeId: "",
    routeNodeConflict: false,
    pendingApprovals: new ApprovalRegistryMap(), // "node::tid::approvalKey" -> PendingApproval
    expandedItems: new Set(),    // itemKey ("turnId:itemId") expanded state
    composerMentions: [],        // [{ type: "skill"|"mention", kind, name, displayName, path, relPath, id }]
    composerServiceTier: "",     // "" | "fast"
    composerCollabMode: "",      // "" | "plan"
    codexCatalog: {
      key: "",
      fetchedAt: 0,
      skills: [],
      plugins: [],
      mcpServers: [],
      collaborationModes: [],
    },
    codexCatalogInFlight: null,
    composerPalette: {
      open: false,
      mode: "",         // "" | "slash" | "mention"
      subMenu: "",      // "" | "effort"
      query: "",
      triggerStart: -1,
      triggerEnd: -1,
      items: [],
      selectedIndex: 0,
      filesLoading: false,
      filesQueryKey: "",
      filesResults: [],
      filesTimer: null,
      filesSeq: 0,
    },
    contextMenuThreadId: "",
    contextMenuThreadNodeId: "",
    renameThreadId: "",
    renameThreadNodeId: "",
    fsCurrentPath: "",
    fsParentPath: "",
    fsCanGoUp: false,
    fsBrowseSeq: 0,
    recentProjects: [],
    projectsCache: null,
    projectsLoadedAt: 0,
    projectsInFlight: null,
    sidebarAnimTimer: null,
    activeNodeId: "",
    newThreadNodeId: "",
    wsModalNodeId: "",
    workspaceGeneration: null,
    takeoverModalOpen: false,
    takeoverTargetNodeId: "",
    takeoverFrozenInvalidated: false,
    codexStatusByNode: new Map(),
    hasMultiNode: false,
    seenNodeIds: new Set(),
    threadNodes: new Map(),      // rawThreadId -> unambiguous owning nodeId
    threadNodeSets: new Map(),   // rawThreadId -> Set<nodeId>
    codexWSNodeId: "",
    attachments: [],             // [{attachmentId, kind, filename, mimeType, sizeBytes, sha256, gatewayPath, nodeId}]
    removedAttachmentIds: [],
    composerBuffers: new Map(),  // compositeKey ("[gw@]<nodeKey>::<baseScopeKey>") -> buffer
    pendingSubmissions: new Map(),
    submissionSeq: 0,
    remoteDraftGraceTimer: null,
    switchGeneration: 0,
    composerReady: false,
    composerBoundScope: "",
    draftsByScope: new Map(),    // scopeKey/compKey -> {rev} (observed latestRemoteRev ONLY)
    draftOpQueues: new Map(),    // compKey -> Promise
    legacyMigratedScopes: new Set(),
    unverifiedLegacyDrafts: new Map(),
    draftTimer: null,
    draftTimerTarget: null,
    draftClientSeq: 0,
    lastUserTypeAtMs: 0,
    deviceId: "",
    writerId: "",
    draftSessionId: "",
    resolveDraftConflict: null,
    sending: false,
    sendingScopes: new Set(),
    uploadingCountsByScope: new Map(),
    interruptInFlight: false,
    detailReqSeq: 0,
    appliedDetailReqByThread: new Map(),
    inFlightDetailLoads: new Map(),
    gapReloadInFlightByThread: new Set(),
    recentlyResolvedApprovals: new Map(),
    liveEventOrder: 0,
    threadLiveWatermarks: new Map(),
    lastConnEpoch: 0,
    connEpochByNode: new Map(),
    connEpochSocketByNode: new Map(),
    codexWSInstanceId: 0,
    latestNavSeq: 0,
    lastCrossRedirectDest: "",
    lastCrossRedirectAt: 0,
    codexWS: null,
    eventsWS: null,
    codexRetryMs: 600,
    eventsRetryMs: 800,
    scrollPinnedBottom: true,
    sidebarTab: "projects",
    workspaceView: "chat",
    automationsFilter: "all",
    editingAutomationId: "",
    automationForm: null,
    workspaceLists: new Map(),
    visibleWorkspaceList: null,
    pluginsTab: "discover",
    pluginsQuery: "",
    autoFreqPicker: null,
    autoCwdPicker: null,
    expandedProjects: new Set(),
    expandedProjectsLoaded: false,
    lastOrderedProjectKeys: [],
    collapsedProjects: new Set(),
    collapsedProjectsLoaded: false,
    quotaCollapsed: false,
    quotaCollapsedLoaded: false,
    expandedUserBubbles: new Set(),
    modelPicker: null,
    effortPicker: null,
    sandboxPicker: null,
    userTouchedEffort: false,
    preferredEffort: "",
    uiLanguage: "auto",
    sendMessageShortcut: "",
    sidebarWidthPx: DEFAULT_SIDEBAR_WIDTH_PX,
    hasCustomSidebarWidth: false,
    mainMaximized: false,
    mainComposerExpanded: false,
    mainComposerResizeObs: null,
    selectOpenAtPointerDown: false,
    railOpen: false,
    railMaximized: false,
    railTab: "review",
    railReqGen: 0,
    railGitRequest: 0,
    railGitStatus: null,
    railGitDiffCache: new Map(),
    railExpandedGitDiffs: new Set(),
    railExpandedTreeDirs: new Set(),
    railTreeCache: new Map(),
    railSearchQuery: "",
    railSearchTimer: null,
    railActiveFile: null,
    gitBranchReqGen: 0,
    liveGitStatus: null,
    turnNavIndex: 0,
    outlineOpen: false,
    outlineFilter: "",
    ptTopTab: "chatgpt",
    ptGatewaySubTab: "engines",
    ptActiveTab: "general",
    gatewayPort: (() => {
      try {
        if (typeof window !== "undefined" && window.location && window.location.port) {
          return String(window.location.port);
        }
      } catch (_) {}
      return "58900";
    })(),
    isSettingsEmbed: (() => {
      try {
        if (typeof window !== "undefined" && window.location) {
          return /(?:^|\?|&)mgy_settings_embed=chatgpt(?:&|$)/.test(String(window.location.search || ""));
        }
      } catch (_) {}
      return false;
    })(),
    maskQuotaEmail: false,
    maskQuotaEmailLoaded: false,
    codexSettings: null,
    settingsOwner: null,
    settingsCache: new Map(),
    settingsRequest: 0,
    modelRequest: 0,
    modelOwner: null,
    composerChoices: new Set(),
    codexSettingsLoaded: false,
    codexSettingsSaving: false,
    codexSettingsReadOnly: false,
    scModelPicker: null,
    scEffortPicker: null,
    scApprovalPicker: null,
    scMaxThreadsPicker: null,
    scMaxDepthPicker: null,
    searchModalOpen: false,
    searchModalQuery: "",
    searchModalIndex: 0,
    mobileView: "home",
    pendingResyncOnHealthy: false,
    taskReads: new Map(),
    taskReadsBaselineMs: 0,
    taskReadsLoaded: false,
    liveRunningSeenKeys: new Set(),
    taskDismissTimerId: null,
    wsModalMode: "existing",
    wsRegisterProject: false,
    wsRecommendedDirs: [],
    wsDefaultParentDir: "",
    contextMenuMode: "thread",
    contextMenuProjectPath: "",
    contextMenuProjectLabel: "",
    renameMode: "thread",
    renameProjectPath: "",
    renameProjectNodeId: "",
  };

  function $(id) {
    return typeof document !== "undefined" && document && typeof document.getElementById === "function"
      ? document.getElementById(id)
      : null;
  }

  function clearElementChildren(el) {
    if (!el) return;
    el.textContent = "";
    if (Array.isArray(el.children) && el.children.length > 0) {
      el.children.length = 0;
    }
  }

  function rawThreadId(id) {
    const s = String(id || "").trim();
    return s.startsWith("cx_") ? s.slice(3) : s;
  }

  function rememberActiveEngine(engine) {
    try {
      localStorage.setItem(LS_ACTIVE_ENGINE, engine);
    } catch (_) {}
    try {
      document.cookie =
        LS_ACTIVE_ENGINE + "=" + encodeURIComponent(engine) + "; Path=/; Max-Age=31536000; SameSite=Lax";
    } catch (_) {}
  }

  let draftWriterInstanceSeq = 0;
  function createDraftWriterId() {
    let randHex = "";
    try {
      const bytes = new Uint8Array(6);
      if (window.crypto && window.crypto.getRandomValues) {
        window.crypto.getRandomValues(bytes);
        randHex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
      }
    } catch (_) {}
    const mathPart = Math.random().toString(36).slice(2, 10);
    draftWriterInstanceSeq += 1;
    return (
      "cxw-" +
      Date.now().toString(36) +
      "-" +
      draftWriterInstanceSeq.toString(36) +
      "-" +
      mathPart +
      (randHex ? "-" + randHex.slice(0, 8) : "")
    );
  }

  function getOrCreateDraftDeviceId() {
    try {
      let id = localStorage.getItem("agy_e2ee_device_id") || localStorage.getItem(LS_DEVICE_ID) || "";
      if (!id) {
        const bytes = new Uint8Array(8);
        if (window.crypto && window.crypto.getRandomValues) {
          window.crypto.getRandomValues(bytes);
        }
        id = "web-" + Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
        localStorage.setItem(LS_DEVICE_ID, id);
      }
      return id;
    } catch (_) {
      return "web-chatgpt";
    }
  }

  function ensureDraftClientIdentity() {
    if (!state.deviceId) {
      state.deviceId = getOrCreateDraftDeviceId();
    }
    if (!state.writerId) {
      state.writerId = createDraftWriterId();
    }
    if (!state.draftSessionId) {
      state.draftSessionId = createDraftWriterId();
    }
  }

  function getStoredBearerToken() {
    try {
      return (
        localStorage.getItem("agy_device_token") ||
        localStorage.getItem("mgy_device_token") ||
        localStorage.getItem("agy_e2ee_bearer") ||
        ""
      ).trim();
    } catch (_) {
      return "";
    }
  }

  function showToast(msg, isError) {
    const errFlag = isError === true || isError === "error";
    if (typeof window !== "undefined" && window.AgyToast && typeof window.AgyToast.show === "function") {
      return window.AgyToast.show($("cx-toast-container"), msg, errFlag, {
        baseClass: "cx-toast",
        successClass: "cx-toast-success",
        errorClass: "cx-toast-error",
        leavingClass: "is-leaving",
      });
    }
    const box = $("cx-toast-container");
    if (!box || !msg) return null;
    const el = document.createElement("div");
    el.className = "cx-toast " + (errFlag ? "cx-toast-error" : "cx-toast-success");
    el.setAttribute("role", errFlag ? "alert" : "status");
    el.textContent = msg;
    let dismissed = false;
    let timerId = null;
    const dismiss = () => {
      if (dismissed) return;
      dismissed = true;
      if (timerId) {
        clearTimeout(timerId);
        timerId = null;
      }
      if (el.classList) el.classList.add("is-leaving");
      setTimeout(() => {
        if (typeof el.remove === "function") el.remove();
      }, 180);
    };
    if (typeof el.addEventListener === "function") {
      el.addEventListener("click", dismiss);
    }
    box.appendChild(el);
    timerId = setTimeout(dismiss, 3000);
    return { element: el, dismiss };
  }

  async function apiFetch(url, options) {
    const opts = Object.assign(
      {
        method: "GET",
        credentials: "same-origin",
        headers: {},
      },
      options || {}
    );
    const bearer = getStoredBearerToken();
    if (bearer && !opts.headers["Authorization"]) {
      opts.headers["Authorization"] = "Bearer " + bearer;
    }
    if (
      opts.body &&
      typeof opts.body !== "string" &&
      !(opts.body instanceof Blob) &&
      !(opts.body instanceof ArrayBuffer) &&
      !ArrayBuffer.isView(opts.body)
    ) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    const resp = await fetch(url, opts);
    let data = {};
    try {
      data = await resp.json();
    } catch (_) {
      data = {};
    }
    if (!resp.ok) {
      const err = new Error(data.message || data.error || "请求失败 (" + resp.status + ")");
      err.status = resp.status;
      err.code = data.error || "";
      err.data = data;
      throw err;
    }
    return data;
  }

  // ---- Tooltip, URI & Lightweight Bilingual UI Dictionary ----
  function setTip(el, tipText) {
    if (!el || typeof el.setAttribute !== "function") return;
    const clean = String(tipText == null ? "" : tipText).trim();
    if (clean) {
      el.setAttribute("data-mgy-tip", clean);
    } else if (typeof el.removeAttribute === "function") {
      el.removeAttribute("data-mgy-tip");
    } else {
      el.setAttribute("data-mgy-tip", "");
    }
  }

  function localPathToFileURI(rawPath) {
    const p = stripNodeHintFromPath(rawPath || "");
    if (!p) return "";
    if (/^file:\/\//i.test(p)) return p;
    const norm = p.replace(/\\/g, "/");
    if (norm.startsWith("~/")) return norm;
    const lead = norm.startsWith("/") ? norm : "/" + norm;
    return "file://" + encodeURI(lead);
  }

  const UI_I18N = {
    zh: {
      langAuto: "自动",
      newTask: "新建对话",
      loadingTasks: "正在加载任务…",
      searchThreads: "搜索项目或会话…",
      searchFiles: "按文件名搜索工作区…",
      tabTasks: "任务",
      tabCompleted: "已完成",
      tabProjects: "项目",
      navAutomations: "定时任务",
      navPlugins: "插件",
      automationsTitle: "定时任务",
      automationsNewBtn: "新建任务",
      automationModalCreateTitle: "新建定时任务",
      automationModalEditTitle: "编辑定时任务",
      automationModalSub: "与本机 ChatGPT · Codex 定时任务数据库实时同步",
      automationNameLabel: "任务名称",
      automationNamePlaceholder: "例如：每日项目代码巡检",
      automationPromptLabel: "执行指令",
      automationPromptPlaceholder: "描述定时触发时希望 ChatGPT · Codex 执行的具体任务…",
      automationFreqLabel: "重复周期",
      automationTimeLabel: "执行时间",
      automationIntervalLabel: "间隔小时数",
      automationWeekdaysLabel: "重复星期",
      automationProjectLabel: "关联项目目录",
      pluginsTitle: "插件",
      pluginsDesc: "浏览与管理 ChatGPT · Codex 插件、技能与 MCP 扩展",
      pluginsSearchPlaceholder: "搜索插件、技能或 MCP…",
      pluginsTabDiscover: "插件市场",
      pluginsTabInstalled: "已安装",
      pluginsTabSkills: "技能",
      expandAllProjects: "展开全部项目",
      collapseAllProjects: "折叠全部项目",
      modelQuota: "模型剩余额度",
      settings: "设置",
      settingsCenter: "设置中心",
      codexSettingsCenter: "Codex 设置中心",
      ptGroupGeneral: "常规与模型",
      ptGroupSecurity: "安全与扩展",
      ptGroupSystem: "连接与系统",
      ptGeneral: "常规与模型",
      ptAppearance: "外观与交互",
      ptQuota: "账号与额度",
      ptPermissions: "权限与沙箱",
      ptMemory: "记忆与全局规则",
      ptMemoryShort: "记忆与规则",
      ptExtensions: "MCP、插件与技能",
      ptExtensionsShort: "MCP与插件",
      ptConnection: "守护连接与接管",
      ptConnectionShort: "连接与接管",
      ptAbout: "关于",
      ptSyncedLive: "已实时同步",
      ptSyncSaving: "保存中…",
      ptSyncReadOnly: "访客只读",
      maskEmail: "邮箱脱敏",
      unmaskEmail: "显示邮箱",
      refresh: "刷新",
      workingStatus: "工作中…",
      askAnything: "输入任意内容",
      expandComposer: "展开输入框",
      maximizePane: "最大化对话",
      restorePane: "退出最大化",
      scSecModelDefaults: "模型与推理默认值",
      scDefaultModel: "默认模型",
      scDefaultModelDesc: "新建对话时默认使用的 Codex 模型",
      scDefaultEffort: "默认推理强度",
      scDefaultEffortDesc: "随所选模型能力动态联动",
      scVerbosity: "回复详略度",
      scVerbosityDesc: "控制模型输出解释的详细程度",
      scReasoningSummary: "推理摘要",
      scReasoningSummaryDesc: "对话中展示的思考过程摘要级别",
      scSecDesktopBehavior: "对话与桌面行为",
      scFollowUpMode: "追问排队模式",
      scFollowUpModeDesc: "任务运行中发送补充指令的处理方式",
      scQueueModeQueue: "排队",
      scQueueModeSteer: "中途引导",
      scDetailMode: "对话步骤展示密度",
      scDetailModeDesc: "控制工具执行与中间步骤的默认折叠粒度",
      scDetailCompact: "紧凑",
      scDetailDefault: "标准",
      scDetailDetailed: "详细",
      scPreventSleep: "运行时防止系统休眠",
      scPreventSleepDesc: "长耗时 Codex 任务执行期间保持本机唤醒",
      scShowCtxUsage: "显示上下文窗口占用",
      scShowCtxUsageDesc: "在输入框底栏展示 Token 与缓存命中率",
      scPlainTextComposer: "输入框纯文本模式",
      scPlainTextComposerDesc: "关闭富文本智能补全，保持纯代码文本输入",
      scKeepRemoteAwake: "接通电源时保持远程唤醒",
      scKeepRemoteAwakeDesc: "外接供电状态下维持远程守护即时响应",
      scAmbientSuggestions: "环境智能建议",
      scAmbientSuggestionsDesc: "根据当前工作区变更提供快捷任务提示",
      scWebSearch: "联网搜索模式",
      scWebSearchDesc: "控制模型网页检索策略",
      scSearchLive: "实时",
      scSearchCached: "缓存",
      scSearchDisabled: "关闭",
      scSecApprovalSandbox: "默认审批与沙箱策略",
      scApprovalPolicy: "命令与变更审批策略",
      scApprovalPolicyDesc: "控制执行沙箱外命令或写操作时何时请求人工确认",
      scSandboxMode: "默认文件系统沙箱",
      scSandboxModeDesc: "新建任务时的默认文件读写隔离边界",
      scSecTrustedProjects: "工程目录信任级别 ([projects])",
      scTrustCurrentCwd: "信任当前工作区",
      scSecMemoryMultiAgent: "跨会话记忆与多智能体并发",
      scFeatMemories: "启用跨会话记忆 ([features].memories)",
      scFeatMemoriesDesc: "开启本地开发偏好与仓库约定持久记忆",
      scGenMemories: "自动生成记忆摘要",
      scGenMemoriesDesc: "从已完成会话中自动归纳关键工程知识",
      scUseMemories: "对话中自动注入记忆",
      scUseMemoriesDesc: "新任务启动时自动匹配相关历史工程记忆",
      scFeatMultiAgent: "启用多智能体协同 ([features].multi_agent)",
      scFeatMultiAgentDesc: "允许主任务派生并行子代理进行检索与验证",
      scMaxThreads: "最大并发子代理线程",
      scMaxThreadsDesc: "对应 [agents].max_threads（1–32）",
      scMaxDepth: "最大代理嵌套深度",
      scMaxDepthDesc: "对应 [agents].max_depth（1–8）",
      scSecAgentsMd: "全局规则指令 (~/.codex/AGENTS.md)",
      scSaveAgentsMd: "保存全局规则",
      scSecMcpServers: "MCP 工具服务器（已自动隐去环境变量与密钥）",
      scSecPlugins: "已配置插件 ([plugins])",
      scSecSkills: "本地技能库 (~/.codex/skills · 只读摘要)",
      scConfigFileLocation: "本地配置文件",
      mobileGatewayEntry: "AI 网关设置（外观、平台与扫码）",
      themeMode: "主题模式",
      themeModeDesc: "浅色与 4 层深灰蓝暗色主题，自动跨端同步",
      themeSystem: "跟随系统",
      themeLight: "浅色",
      themeDark: "深色",
      cornerRadius: "全局圆角",
      cornerRadiusDesc: "6 阶动态圆角比例（0–32px），实时更新外壳与控件",
      radiusCompact: "紧凑 12",
      radiusStandard: "标准 18",
      radiusLarge: "大圆角 24",
      radiusReset: "重置默认 (18px)",
      sendShortcut: "发送快捷键",
      sendShortcutDesc: "控制桌面端输入框键盘发送行为",
      shortcutEnter: "Enter 发送",
      shortcutModEnter: "⌘/Ctrl + Enter 发送",
      uiLanguage: "界面语言",
      uiLanguageDesc: "与左下角语言选择器实时联动",
      accountAndQuota: "账号与速率余量",
      refreshQuota: "刷新额度",
      daemonAndTakeover: "守护连接与桌面接管",
      oneClickTakeover: "一键接管桌面",
      aiGatewaySettings: "AI 网关设置",
      aiGatewaySettingsSub: "外观、接入平台与扫码配对",
      ptGatewayEntrySub: "外观、平台与扫码",
      openGatewayModalBtn: "打开 AI 网关设置",
      gatewayAdminTitle: "网关配置台",
      gatewayAdminDesc: "管理外观与任务、双引擎开关、移动端扫码配对、局域网/中继地址与设备会话",
      openAdminConsole: "打开 AI 网关设置",
      runtimeVersion: "守护版本",
      heroTitle: "我们要构建什么？",
      heroSub: "支持与桌面端 ChatGPT.app 双向同步实时流式输出、终端命令与文件变更审批。",
      takeoverReady: "待接管 · 一键接管",
      takeoverShort: "接管",
      interrupt: "中断",
      stopGenerating: "停止生成",
      sendAction: "发送指令",
      steerAction: "发送补充指令",
      scrollToTop: "回到顶部",
      scrollToBottom: "回到底部",
      outlineTitle: "对话大纲",
      outlineJumpTop: "顶部",
      outlineJumpBottom: "底部",
      outlineFilterPlaceholder: "搜索提问或轮次...",
      outlineNoTurns: "暂无匹配轮次",
      resizeSidebar: "调整侧边栏宽度",
      railReview: "审查",
      railFiles: "文件",
      railArtifacts: "产物",
      rename: "重命名",
      archive: "归档",
      defaultModel: "默认模型",
      modelHeader: "选择模型",
      modelStepBack: "返回",
      effortHeader: "推理强度",
      sandboxHeader: "执行权限",
      viewQuotaUsage: "查看额度使用",
      copy: "复制",
      copied: "已复制",
      copyFailed: "复制失败",
      copiedCode: "代码已复制",
      expandFull: "展开全文",
      collapseFull: "收起",
      unnamedTask: "未命名项目任务",
      newLocalTask: "新建本地项目任务",
      pickWorkspace: "选择工作区目录…",
      pickLocalDir: "选择本地项目目录",
      workspaceShort: "工作区",
      localNode: "本机",
      quota5h: "5小时",
      quotaWeekly: "每周",
      resetSoon: "即将重置",
      placeholderSteer: "当前任务运行中：可直接输入补充指令进行中途引导…",
      placeholderEnter: "输入项目任务指令，Enter 发送（Shift+Enter 换行）…",
      placeholderModEnter: "输入项目任务指令，⌘/Ctrl+Enter 发送（Enter 换行）…",
      sandboxWrite: "读写工作区",
      sandboxRead: "只读分析",
      sandboxFullAccess: "完全访问",
      sandboxWriteShort: "读写",
      sandboxReadShort: "只读",
      sandboxFullAccessShort: "完全访问",
      sandboxWriteDesc: "默认权限，仅允许修改工作区内文件",
      sandboxReadDesc: "仅读取代码与分析，禁止写入修改",
      sandboxFullAccessDesc: "不限制沙箱与命令审批，完全自动执行",
      voiceInputStart: "语音输入",
      voiceInputStop: "停止语音输入",
      backToList: "返回列表",
      viewSource: "查看源代码",
      renderPreview: "渲染预览",
      fullscreenPreview: "全屏预览",
      reviewAction: "审查",
      gatewaySettings: "网关设置",
      daemonAttached: "桌面已接管",
      daemonOnline: "守护在线",
      daemonConnecting: "连接中…",
      menuSelfConnecting: "正在连接共享守护…",
      menuSelfAttached: "桌面已实时接管",
      menuSelfUnattached: "待切换接管",
      menuSelfDaemonReady: "后台守护已就绪",
      menuAgRunning: "运行中",
      menuAgOffline: "离线",
      menuAgPendingSuffix: " 待审批",
      tipTakeover: "一键接管桌面 ChatGPT.app",
      tipDaemonStatus: "Codex 守护连接状态",
      codexBoundaryNotice: "仅显示本机 ChatGPT.app 中的 Work / Codex 本地代码项目任务（网页端日常闲聊不会同步至此）",
      localRecoveryCopies: "本地副本",
      recoveryModalSub: "恢复只会填入输入框。发送结果未知时，请先核对会话记录，避免重复发送。",
      closeDialog: "关闭弹窗",
      wsModalTitle: "选择本地项目工作区",
      wsModalSub: "可直接选用最近项目、浏览宿主机目录或手动填写路径",
      wsCreateModalTitle: "新建工程项目",
      wsCreateModalSub: "创建新的本地项目文件夹并自动加入工程项目列表，或将已有目录添加为项目",
      wsModeCreate: "新建项目文件夹",
      wsModeExisting: "选择已有目录",
      newProjectNameLabel: "项目名称",
      newProjectNamePlaceholder: "例如：my-new-project",
      parentProjectDir: "父级存放目录",
      recommendedParentDirs: "推荐存放位置",
      createAndSwitchProject: "创建并切换项目",
      addAndSwitchProject: "添加并切换项目",
      searchProjectsPlaceholder: "搜索工程项目",
      noMatchingProjects: "无匹配工程项目",
      createNewProject: "新建项目",
      noProject: "无项目",
      newChatInProject: "在此项目新建对话",
      copyProjectPath: "复制项目路径",
      renameProjectAlias: "设置项目别名",
      renameProjectTitle: "设置项目显示别名",
      renameProjectPlaceholder: "请输入项目显示名称（留空恢复默认文件夹名）",
      archiveProject: "移出项目列表",
      hostProjectPath: "宿主机项目路径",
      browsePath: "浏览此路径",
      browseOtherDir: "选择其他目录…",
      projectsLoading: "正在加载项目…",
      noProjectsYet: "暂无已记录项目",
      recentWorkspaces: "最近工作区",
      parentDir: "上一级",
      cancel: "取消",
      save: "保存",
      newTaskInFolder: "在此目录新建任务",
      renameThreadTitle: "重命名线程",
      renameThreadPlaceholder: "请输入新的线程标题",
      takeoverModalTitle: "一键接管桌面 ChatGPT.app",
      takeoverModalCopy: "将优雅退出并重新打开目标设备 ChatGPT.app 以接入共享守护服务。请先确认桌面端当前没有正在生成或等待审批的任务。",
      confirmTakeover: "确认接管",
    },
    en: {
      langAuto: "Auto",
      newTask: "New Conversation",
      loadingTasks: "Loading tasks…",
      searchThreads: "Search projects or threads…",
      searchFiles: "Search workspace files…",
      tabTasks: "Tasks",
      tabCompleted: "Completed",
      tabProjects: "Projects",
      navAutomations: "Scheduled",
      navPlugins: "Plugins",
      automationsTitle: "Scheduled Tasks",
      automationsNewBtn: "New task",
      automationModalCreateTitle: "New Scheduled Task",
      automationModalEditTitle: "Edit Scheduled Task",
      automationModalSub: "Synced directly with your local ChatGPT · Codex automations database",
      automationNameLabel: "Task Name",
      automationNamePlaceholder: "e.g. Daily repository health check",
      automationPromptLabel: "Prompt",
      automationPromptPlaceholder: "Describe what ChatGPT · Codex should run on schedule…",
      automationFreqLabel: "Schedule",
      automationTimeLabel: "Time",
      automationIntervalLabel: "Every (hours)",
      automationWeekdaysLabel: "Weekdays",
      automationProjectLabel: "Project Workspace",
      pluginsTitle: "Plugins",
      pluginsDesc: "Discover and manage ChatGPT · Codex plugins, skills, and MCP servers",
      pluginsSearchPlaceholder: "Search plugins, skills, or MCP…",
      pluginsTabDiscover: "Discover",
      pluginsTabInstalled: "Installed",
      pluginsTabSkills: "Skills",
      expandAllProjects: "Expand all projects",
      collapseAllProjects: "Collapse all projects",
      modelQuota: "Model Quota",
      settings: "Settings",
      settingsCenter: "Settings",
      codexSettingsCenter: "Codex Settings",
      ptGroupGeneral: "General & Models",
      ptGroupSecurity: "Security & Extensions",
      ptGroupSystem: "Connection & System",
      ptGeneral: "General & Models",
      ptAppearance: "Appearance",
      ptQuota: "Account & Quota",
      ptPermissions: "Permissions & Sandbox",
      ptMemory: "Memory & Global Rules",
      ptMemoryShort: "Memory & Rules",
      ptExtensions: "MCP, Plugins & Skills",
      ptExtensionsShort: "MCP & Plugins",
      ptConnection: "Connection & Takeover",
      ptConnectionShort: "Connection",
      ptAbout: "About",
      ptSyncedLive: "Synced live",
      ptSyncSaving: "Saving…",
      ptSyncReadOnly: "Read-only",
      maskEmail: "Mask Email",
      unmaskEmail: "Show Email",
      refresh: "Refresh",
      workingStatus: "Working…",
      askAnything: "Ask anything",
      expandComposer: "Expand composer",
      maximizePane: "Maximize conversation",
      restorePane: "Restore view",
      scSecModelDefaults: "Model & Reasoning Defaults",
      scDefaultModel: "Default Model",
      scDefaultModelDesc: "Default Codex model for new conversations",
      scDefaultEffort: "Default Reasoning Effort",
      scDefaultEffortDesc: "Adapts dynamically to selected model capabilities",
      scVerbosity: "Response Verbosity",
      scVerbosityDesc: "Controls detail level of model explanations",
      scReasoningSummary: "Reasoning Summary",
      scReasoningSummaryDesc: "Summary granularity shown for model thinking",
      scSecDesktopBehavior: "Conversation & Desktop Behavior",
      scFollowUpMode: "Follow-Up Mode",
      scFollowUpModeDesc: "How follow-up messages behave while a turn is running",
      scQueueModeQueue: "Queue",
      scQueueModeSteer: "Steer",
      scDetailMode: "Step Display Density",
      scDetailModeDesc: "Default folding density for tool calls and intermediate steps",
      scDetailCompact: "Compact",
      scDetailDefault: "Default",
      scDetailDetailed: "Detailed",
      scPreventSleep: "Prevent System Sleep While Running",
      scPreventSleepDesc: "Keep Mac awake while long Codex tasks execute",
      scShowCtxUsage: "Show Context Window Usage",
      scShowCtxUsageDesc: "Display token usage and cache hit rate in composer footer",
      scPlainTextComposer: "Plain-Text Composer Mode",
      scPlainTextComposerDesc: "Disable smart formatting helpers in the composer",
      scKeepRemoteAwake: "Keep Remote Awake on AC Power",
      scKeepRemoteAwakeDesc: "Maintain instant remote daemon response while plugged in",
      scAmbientSuggestions: "Ambient Suggestions",
      scAmbientSuggestionsDesc: "Offer contextual task suggestions from workspace changes",
      scWebSearch: "Web Search Mode",
      scWebSearchDesc: "Controls web search strategy for Codex",
      scSearchLive: "Live",
      scSearchCached: "Cached",
      scSearchDisabled: "Disabled",
      scSecApprovalSandbox: "Default Approval & Sandbox Policy",
      scApprovalPolicy: "Command & Change Approval Policy",
      scApprovalPolicyDesc: "When human confirmation is required for commands or writes",
      scSandboxMode: "Default Filesystem Sandbox",
      scSandboxModeDesc: "Default filesystem isolation mode for new tasks",
      scSecTrustedProjects: "Project Directory Trust ([projects])",
      scTrustCurrentCwd: "Trust Current Workspace",
      scSecMemoryMultiAgent: "Cross-Session Memory & Multi-Agent",
      scFeatMemories: "Enable Cross-Session Memory ([features].memories)",
      scFeatMemoriesDesc: "Persist repository conventions and engineering preferences",
      scGenMemories: "Generate Memories Automatically",
      scGenMemoriesDesc: "Summarize durable project learnings from completed sessions",
      scUseMemories: "Inject Memories in Conversations",
      scUseMemoriesDesc: "Recall relevant engineering memories when starting tasks",
      scFeatMultiAgent: "Enable Multi-Agent Collaboration ([features].multi_agent)",
      scFeatMultiAgentDesc: "Allow spawning parallel sub-agents for search and verification",
      scMaxThreads: "Max Concurrent Sub-Agent Threads",
      scMaxThreadsDesc: "Maps to [agents].max_threads (1–32)",
      scMaxDepth: "Max Agent Nesting Depth",
      scMaxDepthDesc: "Maps to [agents].max_depth (1–8)",
      scSecAgentsMd: "Global Instructions (~/.codex/AGENTS.md)",
      scSaveAgentsMd: "Save Global Rules",
      scSecMcpServers: "MCP Tool Servers (env & secrets automatically redacted)",
      scSecPlugins: "Configured Plugins ([plugins])",
      scSecSkills: "Local Skills (~/.codex/skills · Read-only)",
      scConfigFileLocation: "Local Configuration Files",
      mobileGatewayEntry: "AI Gateway Settings (Appearance, Engines & QR)",
      themeMode: "Theme",
      themeModeDesc: "Light and 4-layer Deep Slate-Blue dark theme synced across devices",
      themeSystem: "System",
      themeLight: "Light",
      themeDark: "Dark",
      cornerRadius: "Corner Radius",
      cornerRadiusDesc: "6-tier dynamic radius scale (0–32px)",
      radiusCompact: "Compact 12",
      radiusStandard: "Standard 18",
      radiusLarge: "Rounded 24",
      radiusReset: "Reset (18px)",
      sendShortcut: "Send Shortcut",
      sendShortcutDesc: "Keyboard shortcut to send messages on desktop",
      shortcutEnter: "Enter to Send",
      shortcutModEnter: "⌘/Ctrl + Enter",
      uiLanguage: "Language",
      uiLanguageDesc: "Synced live with the sidebar language switcher",
      accountAndQuota: "Account & Rate Limits",
      refreshQuota: "Refresh Quota",
      daemonAndTakeover: "Daemon & Desktop Takeover",
      oneClickTakeover: "Take Over Desktop",
      aiGatewaySettings: "AI Gateway Settings",
      aiGatewaySettingsSub: "Appearance, engines & pairing",
      ptGatewayEntrySub: "Appearance, engines & QR",
      openGatewayModalBtn: "Open AI Gateway Settings",
      gatewayAdminTitle: "Gateway Console",
      gatewayAdminDesc: "Configure appearance & tasks, dual engines, QR pairing, LAN/relay addresses, and sessions",
      openAdminConsole: "Open AI Gateway Settings",
      runtimeVersion: "Runtime Version",
      heroTitle: "What should we build?",
      heroSub: "Two-way live streaming, terminal command execution, and diff approvals with ChatGPT.app.",
      takeoverReady: "Unattached · Take Over",
      takeoverShort: "Takeover",
      interrupt: "Stop",
      stopGenerating: "Stop",
      sendAction: "Send message",
      steerAction: "Send follow-up",
      scrollToTop: "Scroll to Top",
      scrollToBottom: "Scroll to Bottom",
      outlineTitle: "Conversation Outline",
      outlineJumpTop: "Top",
      outlineJumpBottom: "Bottom",
      outlineFilterPlaceholder: "Filter prompts or turn #...",
      outlineNoTurns: "No matching turns",
      resizeSidebar: "Resize sidebar",
      railReview: "Review",
      railFiles: "Files",
      railArtifacts: "Artifacts",
      rename: "Rename",
      archive: "Archive",
      defaultModel: "Default Model",
      modelHeader: "Model",
      modelStepBack: "Back",
      effortHeader: "Reasoning Effort",
      sandboxHeader: "Sandbox Mode",
      viewQuotaUsage: "View Quota Usage",
      copy: "Copy",
      copied: "Copied",
      copyFailed: "Copy failed",
      copiedCode: "Code copied",
      expandFull: "Show more",
      collapseFull: "Show less",
      unnamedTask: "Untitled Task",
      newLocalTask: "New Local Project Task",
      pickWorkspace: "Select workspace…",
      pickLocalDir: "Choose Project Folder",
      workspaceShort: "Workspace",
      localNode: "Local",
      quota5h: "5h",
      quotaWeekly: "Weekly",
      resetSoon: "Soon",
      placeholderSteer: "Task running: type follow-up instructions to steer live…",
      placeholderEnter: "Ask Codex… Enter to send (Shift+Enter for new line)",
      placeholderModEnter: "Ask Codex… ⌘/Ctrl+Enter to send (Enter for new line)",
      sandboxWrite: "Workspace Write",
      sandboxRead: "Read Only",
      sandboxFullAccess: "Full Access",
      sandboxWriteShort: "Write",
      sandboxReadShort: "Read",
      sandboxFullAccessShort: "Full Access",
      sandboxWriteDesc: "Default permissions within workspace",
      sandboxReadDesc: "Inspect code only without modifying files",
      sandboxFullAccessDesc: "Unrestricted sandbox & automatic command execution",
      voiceInputStart: "Voice input",
      voiceInputStop: "Stop voice input",
      backToList: "Back",
      viewSource: "View source",
      renderPreview: "Preview",
      fullscreenPreview: "Fullscreen",
      reviewAction: "Review",
      gatewaySettings: "Gateway Settings",
      daemonAttached: "Desktop Attached",
      daemonOnline: "Daemon Online",
      daemonConnecting: "Connecting…",
      menuSelfConnecting: "Connecting to shared daemon…",
      menuSelfAttached: "Attached to desktop live",
      menuSelfUnattached: "Ready to take over",
      menuSelfDaemonReady: "Background daemon ready",
      menuAgRunning: "Running",
      menuAgOffline: "Offline",
      menuAgPendingSuffix: " pending",
      tipTakeover: "Take over desktop ChatGPT.app",
      tipDaemonStatus: "Codex daemon connection status",
      codexBoundaryNotice: "Shows only local Work / Codex repository tasks from ChatGPT.app on this Mac (general web chats are not synced here).",
      localRecoveryCopies: "Recovery Copies",
      recoveryModalSub: "Restoring only fills the composer. Check thread history first when send status was uncertain to avoid duplicates.",
      closeDialog: "Close dialog",
      wsModalTitle: "Choose Local Project Workspace",
      wsModalSub: "Pick a recent repository, browse host directories, or enter a path manually",
      wsCreateModalTitle: "New Project",
      wsCreateModalSub: "Create a new local project folder or register an existing directory",
      wsModeCreate: "Create Folder",
      wsModeExisting: "Existing Folder",
      newProjectNameLabel: "Project Name",
      newProjectNamePlaceholder: "e.g. my-new-project",
      parentProjectDir: "Parent Directory",
      recommendedParentDirs: "Recommended Locations",
      createAndSwitchProject: "Create & Switch",
      addAndSwitchProject: "Add & Switch",
      searchProjectsPlaceholder: "Search Projects",
      noMatchingProjects: "No matching projects",
      createNewProject: "New Project",
      noProject: "No Project",
      newChatInProject: "New Conversation Here",
      copyProjectPath: "Copy Workspace Path",
      renameProjectAlias: "Rename Project Alias",
      renameProjectTitle: "Set Project Display Alias",
      renameProjectPlaceholder: "Enter display name (leave blank to reset)",
      archiveProject: "Remove from Projects",
      hostProjectPath: "Host Project Path",
      browsePath: "Browse Path",
      browseOtherDir: "Choose Other Folder…",
      projectsLoading: "Loading projects…",
      noProjectsYet: "No projects yet",
      recentWorkspaces: "Recent Workspaces",
      parentDir: "Up",
      cancel: "Cancel",
      save: "Save",
      newTaskInFolder: "Start Task Here",
      renameThreadTitle: "Rename Thread",
      renameThreadPlaceholder: "Enter a new thread title",
      takeoverModalTitle: "Take Over Desktop ChatGPT.app",
      takeoverModalCopy: "Gracefully restarts ChatGPT.app on the target machine to attach the shared daemon. Make sure no desktop turn is actively streaming or awaiting approval.",
      confirmTakeover: "Confirm Takeover",
    },
  };

  function resolveEffectiveUILang(rawLang) {
    const raw = String(
      rawLang !== undefined
        ? rawLang
        : (typeof window !== "undefined" && window.AgyUIPrefs && typeof window.AgyUIPrefs.getLanguage === "function"
            ? window.AgyUIPrefs.getLanguage()
            : state.uiLanguage || "auto")
    ).trim();
    const low = raw.toLowerCase();
    if (low === "en" || low.startsWith("en-") || low === "ja" || low === "tr") return "en";
    if (low === "zh" || low === "zh-cn" || low === "zh-hant" || low.startsWith("zh-")) return "zh";
    try {
      const nav = String((typeof navigator !== "undefined" && navigator && navigator.language) || "").toLowerCase();
      if (nav && !nav.startsWith("zh")) return "en";
    } catch (_) {}
    return "zh";
  }

  function uiText(key) {
    const pack = UI_I18N[resolveEffectiveUILang()] || UI_I18N.zh;
    return pack[key] !== undefined ? pack[key] : (UI_I18N.zh[key] || key);
  }

  function stripOrphanLeadingQuotes(raw) {
    let out = String(raw || "").trim();
    if (!out) return "";
    out = out.replace(/^['"`‘’“”]+(?=\s)/, "").trim();
    if (/^(?:'`|`'|"`|`"|'"|"')/.test(out)) {
      out = out.replace(/^['"`‘’“”]+/, "").trim();
    } else if (/^['"`]/.test(out)) {
      const lead = out[0];
      if (out.indexOf(lead, 1) < 0) {
        out = out.slice(1).trim();
      }
    }
    return out;
  }

  function cleanThreadTitle(rawTitle) {
    const s = String(rawTitle == null ? "" : rawTitle).trim();
    if (!s) return uiText("unnamedTask");
    if (!s.startsWith("<")) {
      const direct = stripOrphanLeadingQuotes(s);
      return direct || uiText("unnamedTask");
    }
    const looksXmlEnvelope = /^<(open_design_[a-z0-9_-]*|system[_a-z0-9-]*|context[_a-z0-9-]*|environment_context|user_instructions|developer_instructions|turn_context|user_request|task|prompt)\b/i.test(s);
    if (!looksXmlEnvelope && !/^<[a-zA-Z_][a-zA-Z0-9_:-]*(\s[^>]*)?>/.test(s)) {
      return stripOrphanLeadingQuotes(s) || uiText("unnamedTask");
    }
    const reqMatch =
      /<user_request[^>]*>([\s\S]*?)<\/user_request>/i.exec(s) ||
      /<task[^>]*>([\s\S]*?)<\/task>/i.exec(s) ||
      /<prompt[^>]*>([\s\S]*?)<\/prompt>/i.exec(s);
    if (reqMatch && reqMatch[1]) {
      const inner = stripOrphanLeadingQuotes(reqMatch[1].replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim());
      if (inner) return inner.length > 84 ? inner.slice(0, 84) + "…" : inner;
    }
    const openTag = /^<[^>]+>/.exec(s);
    if (openTag) {
      const attrMatch = /\b(?:title|name|summary|topic)\s*=\s*["']([^"']+)["']/i.exec(openTag[0]);
      if (attrMatch && attrMatch[1] && attrMatch[1].trim()) {
        const attrClean = stripOrphanLeadingQuotes(attrMatch[1].trim());
        if (attrClean) return attrClean;
      }
    }
    let stripped = stripOrphanLeadingQuotes(
      s
        .replace(/<(system[_a-z0-9-]*|environment_context|user_instructions|developer_instructions|permissions)[^>]*>[\s\S]*?<\/\1>/gi, " ")
        .replace(/<[^>]+>/g, " ")
        .replace(/\s+/g, " ")
        .trim()
    );
    if (!stripped) return uiText("unnamedTask");
    return stripped.length > 84 ? stripped.slice(0, 84) + "…" : stripped;
  }

  // ---- XSS-Safe HTML & Markdown Helpers ----
  function escapeHTML(str) {
    return String(str == null ? "" : str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function isSafeWorkspaceFileHref(rawHref) {
    const h = String(rawHref || "").trim();
    if (!h) return false;
    if (/^(https?:|mailto:|tel:|javascript:|data:|vbscript:|#)/i.test(h)) return false;
    if (/^file:\/\//i.test(h)) return true;
    return /^[./~a-zA-Z0-9_\u4e00-\u9fa5-]/.test(h);
  }

  function unescapeBasicHTML(str) {
    return String(str == null ? "" : str)
      .replace(/&quot;/g, '"')
      .replace(/&#39;/g, "'")
      .replace(/&lt;/g, "<")
      .replace(/&gt;/g, ">")
      .replace(/&amp;/g, "&");
  }

  function unwrapMarkdownDestination(escapedRaw) {
    let raw = unescapeBasicHTML(escapedRaw).trim();
    if (!raw) return "";
    if (raw.startsWith("<") && raw.endsWith(">")) {
      return raw.slice(1, -1).trim();
    }
    if (raw.startsWith("<") && raw.includes(">")) {
      return raw.slice(1, raw.indexOf(">")).trim();
    }
    return raw.replace(/\s+(?:"[^"]*"|'[^']*')\s*$/, "").trim();
  }

  function resolveMarkdownImageSrc(escapedHref, mdOpts) {
    const raw = unwrapMarkdownDestination(escapedHref);
    if (!raw) return "";
    if (/^(javascript:|vbscript:|mailto:|tel:)/i.test(raw)) return "";
    if (/^data:/i.test(raw)) {
      if (/^data:image\/(png|jpeg|jpg|gif|webp|avif);base64,[a-z0-9+/=\s]+$/i.test(raw)) {
        return raw;
      }
      return "";
    }
    if (/^https?:\/\//i.test(raw)) {
      return raw;
    }
    if (/^\/api\/v1\/files\/raw\?/i.test(raw)) {
      return raw;
    }
    if (!isSafeWorkspaceFileHref(raw)) return "";

    let localPath = raw;
    if (/^file:\/\//i.test(localPath)) {
      localPath = localPath.replace(/^file:\/\//i, "");
      try {
        localPath = decodeURIComponent(localPath);
      } catch (_) {}
    } else {
      localPath = localPath.replace(/#.*$/, "");
      if (!localPath.startsWith("/") && !localPath.startsWith("~") && !/^[a-zA-Z]:[\\/]/.test(localPath)) {
        const baseFilePath = mdOpts && mdOpts.baseFilePath ? String(mdOpts.baseFilePath).trim() : "";
        if (baseFilePath && typeof resolveWorkspaceTargetFilePath === "function") {
          localPath = resolveWorkspaceTargetFilePath(localPath, baseFilePath);
        } else {
          const baseCwd =
            typeof currentEffectiveWorkspaceCwd === "function"
              ? String(currentEffectiveWorkspaceCwd() || "").trim()
              : "";
          if (baseCwd && (typeof isNoProjectCwd !== "function" || !isNoProjectCwd(baseCwd))) {
            localPath = baseCwd.replace(/\/+$/, "") + "/" + localPath.replace(/^\.\//, "");
          }
        }
      }
    }
    const msgNodeId = String(
      (state.activeThread && state.activeThread.nodeId) ||
        state.activeThreadNodeId ||
        (typeof getKnownThreadNodeId === "function" ? getKnownThreadNodeId(state.activeThreadId) : "") ||
        ""
    ).trim();
    const nodeSuffix =
      msgNodeId && (state.hasMultiNode || msgNodeId !== "local")
        ? "&node=" + encodeURIComponent(msgNodeId)
        : "";
    return "/api/v1/files/raw?path=" + encodeURIComponent(localPath) + nodeSuffix;
  }

  function formatInlineMarkdown(escapedLine, mdOpts) {
    const codeTokens = [];
    let out = String(escapedLine == null ? "" : escapedLine)
      .replace(/\u0000/g, "")
      .replace(/`([^`]+)`/g, (_, codeBody) => {
        const idx = codeTokens.length;
        codeTokens.push('<code class="cx-inline-code">' + codeBody + "</code>");
        return "\u0000CODE_" + idx + "\u0000";
      });
    const imgTokens = [];
    // Parse Markdown inline images BEFORE links so ![alt](path) and ![alt](<path with spaces>) render real <img>
    out = out.replace(
      /!\[([^\]]*)\]\((&lt;(?:(?!&gt;).)+&gt;|[^\s)]+(?:\s+(?:&quot;(?:(?!&quot;).)*&quot;|&#39;(?:(?!&#39;).)*&#39;))?)\)/g,
      (full, rawAlt, rawHref) => {
        const resolvedSrc = resolveMarkdownImageSrc(rawHref, mdOpts);
        if (!resolvedSrc) return full;
        const safeSrc = escapeHTML(resolvedSrc);
        const cleanAlt = String(rawAlt || "").trim();
        const fname = basenameFromAnyPath(unwrapMarkdownDestination(rawHref)) || "image";
        const displayName = cleanAlt || escapeHTML(fname);
        const idx = imgTokens.length;
        imgTokens.push(
          '<span class="cx-md-image-wrap">' +
            '<img class="cx-md-image" loading="lazy" src="' +
            safeSrc +
            '" data-lightbox-src="' +
            safeSrc +
            '" data-lightbox-name="' +
            displayName +
            '" alt="' +
            displayName +
            '" />' +
            "</span>"
        );
        return "\u0000IMG_" + idx + "\u0000";
      }
    );
    const linkTokens = [];
    out = out.replace(
      /\[([^\]]+)\]\((&lt;(?:(?!&gt;).)+&gt;|[^\s)]+(?:\s+(?:&quot;(?:(?!&quot;).)*&quot;|&#39;(?:(?!&#39;).)*&#39;))?)\)/g,
      (full, label, rawHref) => {
        const formattedLabel = label.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
        const dest = unwrapMarkdownDestination(rawHref);
        if (!dest) return full;
        if (/^https?:\/\//i.test(dest)) {
          const idx = linkTokens.length;
          linkTokens.push(
            '<a href="' + escapeHTML(dest) + '" target="_blank" rel="noopener noreferrer">' + formattedLabel + "</a>"
          );
          return "\u0000LINK_" + idx + "\u0000";
        }
        if (isSafeWorkspaceFileHref(dest)) {
          const lineMatch = /(?:#L(\d+)|:(\d+)(?::\d+)?)$/i.exec(dest);
          const targetLine = lineMatch ? Number(lineMatch[1] || lineMatch[2] || 0) : 0;
          const cleanHref = dest.replace(/#L\d+.*$/i, "").replace(/:\d+(?::\d+)?$/, "");
          const lineAttr = targetLine > 0 ? ' data-ws-file-line="' + targetLine + '"' : "";
          const idx = linkTokens.length;
          linkTokens.push(
            '<button type="button" class="cx-ws-file-chip" data-ws-file-path="' +
              escapeHTML(cleanHref) +
              '"' +
              lineAttr +
              ">" +
              '<span class="cx-ws-file-icon" aria-hidden="true"></span>' +
              "<span>" +
              formattedLabel +
              "</span></button>"
          );
          return "\u0000LINK_" + idx + "\u0000";
        }
        return full;
      }
    );
    out = out.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
    out = out.replace(/~~([^~\n]+)~~/g, "<del>$1</del>");
    out = out.replace(/(^|[^\w*])\*([^\s*](?:[^*\n]*?[^\s*])?)\*(?!\*)/g, "$1<em>$2</em>");
    // Autolink bare http(s) URLs in prose (all code spans, images, and explicit links are tokenized above)
    out = out.replace(/(^|[\s(（\[【>])(https?:\/\/[^\s<>"'\u0000]+)/g, (full, prefix, rawUrl) => {
      let cleanUrl = rawUrl;
      let trailing = "";
      while (cleanUrl.length > 8 && /[.,;:!?)\]】）》。，、；：！？]$/.test(cleanUrl)) {
        const lastCh = cleanUrl[cleanUrl.length - 1];
        if (lastCh === ")" && (cleanUrl.match(/\(/g) || []).length >= (cleanUrl.match(/\)/g) || []).length) {
          break;
        }
        trailing = lastCh + trailing;
        cleanUrl = cleanUrl.slice(0, -1);
      }
      const unescapedHref = cleanUrl.replace(/&amp;/g, "&");
      const idx = linkTokens.length;
      linkTokens.push(
        '<a href="' + escapeHTML(unescapedHref) + '" target="_blank" rel="noopener noreferrer">' + cleanUrl + "</a>"
      );
      return prefix + "\u0000LINK_" + idx + "\u0000" + trailing;
    });
    out = out.replace(/\u0000IMG_(\d+)\u0000/g, (_, idx) => imgTokens[Number(idx)] || "");
    out = out.replace(/\u0000LINK_(\d+)\u0000/g, (_, idx) => linkTokens[Number(idx)] || "");
    out = out.replace(/\u0000CODE_(\d+)\u0000/g, (_, idx) => codeTokens[Number(idx)] || "");
    return out;
  }

  function renderMarkdownSafe(rawText, mdOpts) {
    const src = String(rawText || "").replace(/\r\n/g, "\n");
    if (!src.trim()) return "";

    const blocks = [];
    const fenceRe = /```([a-zA-Z0-9_+-]*)\n?([\s\S]*?)```/g;
    let lastIdx = 0;
    let match;

    while ((match = fenceRe.exec(src)) !== null) {
      if (match.index > lastIdx) {
        blocks.push({ type: "prose", text: src.slice(lastIdx, match.index) });
      }
      blocks.push({ type: "code", lang: match[1] || "", text: match[2] || "" });
      lastIdx = fenceRe.lastIndex;
    }
    if (lastIdx < src.length) {
      blocks.push({ type: "prose", text: src.slice(lastIdx) });
    }

    const htmlParts = [];
    const copyLabel = escapeHTML(uiText("copy"));
    for (const blk of blocks) {
      if (blk.type === "code") {
        const langLabel = escapeHTML(blk.lang || "code");
        htmlParts.push(
          '<div class="cx-code-wrap">' +
            '<div class="cx-code-head"><span class="cx-code-lang">' +
            langLabel +
            '</span><button type="button" class="cx-code-copy-btn" data-copy-code="1">' +
            '<span class="cx-copy-icon" aria-hidden="true"></span>' +
            '<span data-i18n="copy">' +
            copyLabel +
            "</span></button></div>" +
            '<pre class="cx-code-block"><code>' +
            escapeHTML(blk.text.replace(/\n$/, "")) +
            "</code></pre></div>"
        );
        continue;
      }
      const lines = blk.text.split("\n");
      let paraBuf = [];
      let ulBuf = [];
      let olBuf = [];
      let quoteBuf = [];

      const flushPara = () => {
        if (paraBuf.length > 0) {
          htmlParts.push("<p>" + paraBuf.join("<br />") + "</p>");
          paraBuf = [];
        }
      };
      const flushUl = () => {
        if (ulBuf.length > 0) {
          htmlParts.push("<ul>" + ulBuf.map((entry) => (typeof entry === "string" ? "<li>" + entry + "</li>" : entry.html)).join("") + "</ul>");
          ulBuf = [];
        }
      };
      const flushOl = () => {
        if (olBuf.length > 0) {
          htmlParts.push("<ol>" + olBuf.map((entry) => (typeof entry === "string" ? "<li>" + entry + "</li>" : entry.html)).join("") + "</ol>");
          olBuf = [];
        }
      };
      const flushQuote = () => {
        if (quoteBuf.length > 0) {
          htmlParts.push("<blockquote>" + quoteBuf.join("<br />") + "</blockquote>");
          quoteBuf = [];
        }
      };
      const flushAll = () => {
        flushPara();
        flushUl();
        flushOl();
        flushQuote();
      };

      const splitTableCells = (line) => {
        let s = String(line || "").trim();
        if (!s || s.indexOf("|") === -1) return null;
        if (s.startsWith("|")) s = s.slice(1);
        if (s.endsWith("|")) s = s.slice(0, -1);
        const cells = [];
        let cur = "";
        for (let ci = 0; ci < s.length; ci++) {
          if (s[ci] === "\\" && ci + 1 < s.length && s[ci + 1] === "|") {
            cur += "|";
            ci += 1;
            continue;
          }
          if (s[ci] === "|") {
            cells.push(cur.trim());
            cur = "";
          } else {
            cur += s[ci];
          }
        }
        cells.push(cur.trim());
        return cells;
      };
      const parseTableAligns = (sepLine, expectedCols) => {
        const cells = splitTableCells(sepLine);
        if (!cells || cells.length < 2) return null;
        if (expectedCols && cells.length !== expectedCols) return null;
        const aligns = [];
        for (const c of cells) {
          if (!/^:?-{3,}:?$/.test(c)) return null;
          const left = c.startsWith(":");
          const right = c.endsWith(":");
          aligns.push(left && right ? "center" : right ? "right" : left ? "left" : "");
        }
        return aligns;
      };

      for (let li = 0; li < lines.length; li++) {
        const rawLn = lines[li];
        const trimmed = rawLn.trim();
        if (!trimmed) {
          flushAll();
          continue;
        }
        if (/^(?:-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
          flushAll();
          htmlParts.push("<hr />");
          continue;
        }
        const headingMatch = /^(#{1,6})\s+(.+)$/.exec(trimmed);
        if (headingMatch) {
          flushAll();
          const lvl = Math.min(6, Math.max(1, headingMatch[1].length));
          htmlParts.push("<h" + lvl + ">" + formatInlineMarkdown(escapeHTML(headingMatch[2]), mdOpts) + "</h" + lvl + ">");
          continue;
        }
        // GFM pipe table: header row + delimiter row (e.g. |---|---|) + 0..N body rows
        if (trimmed.indexOf("|") !== -1 && li + 1 < lines.length) {
          const headerCells = splitTableCells(trimmed);
          const aligns = headerCells && headerCells.length >= 2 ? parseTableAligns(lines[li + 1], headerCells.length) : null;
          if (aligns) {
            flushAll();
            const thHtml = headerCells
              .map((cell, idx) => {
                const alignAttr = aligns[idx] ? ' style="text-align:' + aligns[idx] + '"' : "";
                return "<th" + alignAttr + ">" + formatInlineMarkdown(escapeHTML(cell), mdOpts) + "</th>";
              })
              .join("");
            const bodyRows = [];
            li += 2;
            while (li < lines.length) {
              const rowTrimmed = lines[li].trim();
              if (!rowTrimmed || rowTrimmed.indexOf("|") === -1) {
                li -= 1;
                break;
              }
              const rowCells = splitTableCells(rowTrimmed);
              if (!rowCells) {
                li -= 1;
                break;
              }
              const tds = [];
              for (let cIdx = 0; cIdx < headerCells.length; cIdx++) {
                const alignAttr = aligns[cIdx] ? ' style="text-align:' + aligns[cIdx] + '"' : "";
                tds.push("<td" + alignAttr + ">" + formatInlineMarkdown(escapeHTML(rowCells[cIdx] || ""), mdOpts) + "</td>");
              }
              bodyRows.push("<tr>" + tds.join("") + "</tr>");
              li += 1;
            }
            htmlParts.push(
              '<div class="cx-md-table-wrap"><table class="cx-md-table"><thead><tr>' +
                thHtml +
                "</tr></thead>" +
                (bodyRows.length > 0 ? "<tbody>" + bodyRows.join("") + "</tbody>" : "") +
                "</table></div>"
            );
            continue;
          }
        }
        const quoteMatch = /^>\s?(.*)$/.exec(trimmed);
        if (quoteMatch) {
          flushPara();
          flushUl();
          flushOl();
          quoteBuf.push(formatInlineMarkdown(escapeHTML(quoteMatch[1]), mdOpts));
          continue;
        }
        const leadingSpaces = rawLn.length - rawLn.replace(/^[ \t]+/, "").length;
        const isNestedItem = leadingSpaces >= 2;
        const taskMatch = /^[-*+]\s+\[([ xX])\]\s+(.+)$/.exec(trimmed);
        if (taskMatch) {
          flushPara();
          flushOl();
          flushQuote();
          const checked = taskMatch[1].toLowerCase() === "x";
          const cls = "cx-md-task-item" + (isNestedItem ? " cx-md-li-nested" : "");
          const box =
            '<span class="cx-md-task-box' +
            (checked ? " is-checked" : "") +
            '" aria-hidden="true">' +
            (checked
              ? '<svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>'
              : "") +
            "</span>";
          ulBuf.push({
            html: '<li class="' + cls + '">' + box + "<span>" + formatInlineMarkdown(escapeHTML(taskMatch[2]), mdOpts) + "</span></li>",
          });
          continue;
        }
        const ulMatch = /^[-*+]\s+(.+)$/.exec(trimmed);
        if (ulMatch) {
          flushPara();
          flushOl();
          flushQuote();
          const liInner = formatInlineMarkdown(escapeHTML(ulMatch[1]), mdOpts);
          ulBuf.push(isNestedItem ? { html: '<li class="cx-md-li-nested">' + liInner + "</li>" } : liInner);
          continue;
        }
        const olMatch = /^\d+\.\s+(.+)$/.exec(trimmed);
        if (olMatch) {
          flushPara();
          flushUl();
          flushQuote();
          const liInner = formatInlineMarkdown(escapeHTML(olMatch[1]), mdOpts);
          olBuf.push(isNestedItem ? { html: '<li class="cx-md-li-nested">' + liInner + "</li>" } : liInner);
          continue;
        }
        flushUl();
        flushOl();
        flushQuote();
        paraBuf.push(formatInlineMarkdown(escapeHTML(rawLn), mdOpts));
      }
      flushAll();
    }
    return htmlParts.join("");
  }

  // ---- Hash & Scope Keys for Roaming Drafts ----
  function simpleHashHex(str) {
    let h1 = 0x811c9dc5;
    const s = String(str || "");
    for (let i = 0; i < s.length; i++) {
      h1 ^= s.charCodeAt(i);
      h1 = Math.imul(h1, 0x01000193);
    }
    return (h1 >>> 0).toString(16).padStart(8, "0");
  }

  function stripNodeHintFromPath(rawPath) {
    let s = String(rawPath || "").trim();
    if (!s) return "";
    const qIdx = s.indexOf("?");
    if (qIdx >= 0 && /[?&]mgy_node=/.test(s.slice(qIdx))) {
      const base = s.slice(0, qIdx);
      const rest = s
        .slice(qIdx + 1)
        .split("&")
        .filter((kv) => kv && !kv.startsWith("mgy_node="));
      s = rest.length > 0 ? base + "?" + rest.join("&") : base;
    }
    return s.trim();
  }

  function extractNodeHintFromURI(rawURI) {
    const s = String(rawURI || "").trim();
    if (!s) return "";
    const m = /[?&]mgy_node=([^&#]+)/.exec(s);
    if (!m || !m[1]) return "";
    try {
      return decodeURIComponent(m[1]).trim();
    } catch (_) {
      return String(m[1]).trim();
    }
  }

  function extractProjectNodeId(proj) {
    if (!proj || typeof proj !== "object") return "";
    const explicit = String(proj.nodeId || "").trim();
    if (explicit) return explicit;
    const pid = String(proj.id || "").trim();
    if (pid) {
      const idMatch = /^(?:mgy-node|hub):([^:]+):/.exec(pid);
      if (idMatch && idMatch[1]) {
        try {
          const decoded = decodeURIComponent(idMatch[1]).trim();
          if (decoded) return decoded;
        } catch (_) {
          const fallback = String(idMatch[1]).trim();
          if (fallback) return fallback;
        }
      }
    }
    for (const candidate of [proj.uri, proj.workspaceUri, proj.path]) {
      const hinted = extractNodeHintFromURI(candidate);
      if (hinted) return hinted;
    }
    return "";
  }

  function observeNodeId(nodeId) {
    const nid = String(nodeId || "").trim();
    if (!nid) return;
    state.seenNodeIds.add(nid);
    if (nid !== "local" || state.seenNodeIds.size >= 2) {
      state.hasMultiNode = true;
    }
  }

  function baseDraftScopeKey() {
    if (state.activeThreadId) {
      return "conv:cx_" + rawThreadId(state.activeThreadId);
    }
    const cwd = stripNodeHintFromPath(state.newThreadCwd || "");
    if (cwd) {
      return "new:project:cx_" + simpleHashHex(cwd);
    }
    return "new:home";
  }

  function isMultiNodeDraftPartitionActive() {
    return Boolean(
      state.hasMultiNode ||
        (state.activeThreadNodeId && state.activeThreadNodeId !== "local") ||
        (state.newThreadNodeId && state.newThreadNodeId !== "local")
    );
  }

  function stripCx1ScopePrefix(scopeKey) {
    const s = String(scopeKey || "");
    const m = /^cx1:[^:]+:(.+)$/.exec(s);
    return m ? m[1] : s;
  }

  function currentDraftScopeKey() {
    const base = baseDraftScopeKey();
    if (isMultiNodeDraftPartitionActive()) {
      return "cx1:" + currentNodeKey() + ":" + base;
    }
    return base;
  }

  function recordThreadNode(threadId, nodeId) {
    const tid = rawThreadId(threadId);
    const nid = String(nodeId || "").trim();
    if (!tid || !nid) return;
    observeNodeId(nid);
    let set = state.threadNodeSets.get(tid);
    if (!set) {
      set = new Set();
      state.threadNodeSets.set(tid, set);
    }
    set.add(nid);
    if (set.size === 1) {
      state.threadNodes.set(tid, nid);
    } else {
      state.threadNodes.delete(tid);
    }
  }

  function collectThreadOwnerNodes(threadId) {
    const tid = rawThreadId(threadId);
    const owners = new Set();
    if (!tid) return owners;
    if (Array.isArray(state.threads)) {
      state.threads.forEach((t) => {
        if (t && rawThreadId(t.id) === tid) {
          const n = String(t.nodeId || "").trim();
          if (n) owners.add(n);
        }
      });
    }
    const recorded = state.threadNodeSets.get(tid);
    if (recorded) {
      recorded.forEach((n) => {
        if (n) owners.add(n);
      });
    }
    return owners;
  }

  function isThreadUnambiguouslyOwnedByNode(threadId, nodeId) {
    const nid = String(nodeId || "").trim();
    if (!nid) return false;
    const owners = collectThreadOwnerNodes(threadId);
    return owners.size === 1 && owners.has(nid);
  }

  function getKnownThreadNodeId(threadId, preferredNodeId) {
    const pref = String(preferredNodeId || "").trim();
    if (pref) return pref;
    const tid = rawThreadId(threadId);
    if (!tid) return "";
    if (rawThreadId(state.activeThreadId) === tid && state.activeThreadNodeId) {
      return String(state.activeThreadNodeId).trim();
    }
    if (state.activeThread && rawThreadId(state.activeThread.id) === tid && state.activeThread.nodeId) {
      return String(state.activeThread.nodeId).trim();
    }
    const listOwners = new Set();
    if (Array.isArray(state.threads)) {
      state.threads.forEach((t) => {
        if (t && rawThreadId(t.id) === tid) {
          const n = String(t.nodeId || "").trim();
          if (n) listOwners.add(n);
        }
      });
    }
    if (listOwners.size === 1) {
      return Array.from(listOwners)[0];
    }
    if (listOwners.size > 1) {
      return "";
    }
    const recordedSet = state.threadNodeSets.get(tid);
    if (recordedSet && recordedSet.size === 1) {
      return Array.from(recordedSet)[0];
    }
    if (recordedSet && recordedSet.size > 1) {
      return "";
    }
    return String(state.threadNodes.get(tid) || "").trim();
  }

  function withNodeQuery(path, nodeId) {
    const nid = String(nodeId || "").trim();
    if (!nid) return path;
    const sep = path.includes("?") ? "&" : "?";
    return path + sep + "node=" + encodeURIComponent(nid);
  }

  function currentTargetCodexNodeId() {
    if (state.activeThreadId) {
      return String(
        state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || ""
      ).trim();
    }
    return String(
      state.newThreadNodeId ||
        state.activeNodeId ||
        (state.codexStatus && state.codexStatus.nodeId) ||
        ""
    ).trim();
  }

  function targetSettingsKey(node = currentTargetCodexNodeId()) {
    return JSON.stringify([currentGatewayKey(), node]);
  }

  function matchesTargetNode(node, data) {
    if (node !== currentTargetCodexNodeId()) return false;
    return !data?.nodeId || !node || String(data.nodeId).trim() === node;
  }

  function syncSettingsOwner() {
    const key = targetSettingsKey();
    syncWorkspaceListOwner();
    if (state.settingsOwner === key || state.routeNodeConflict) return;
    if (state.settingsOwner !== null && state.modelOwner !== key) loadModels();
    loadCodexSettings(true);
  }

  function invalidateFrozenTakeoverIfChanged() {
    if (!state.takeoverModalOpen) return;
    if (currentTargetCodexNodeId() !== state.takeoverTargetNodeId) {
      state.takeoverFrozenInvalidated = true;
    }
  }

  function desiredCodexWSNodeId() {
    if (state.activeThreadId) {
      return String(
        state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || ""
      ).trim();
    }
    return String(state.newThreadNodeId || "").trim();
  }

  function currentNodeKey() {
    if (state.activeThreadId) {
      const ownedNode = String(
        state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || ""
      ).trim();
      if (ownedNode) return ownedNode;
    } else if (state.newThreadNodeId) {
      return String(state.newThreadNodeId).trim();
    }
    return String(state.activeNodeId || "local").trim() || "local";
  }

  function makeCompositeScopeKey(scopeKey, nodeId, explicitGw) {
    const nk = String(nodeId != null ? nodeId : currentNodeKey()).trim() || "local";
    const gw = String(explicitGw != null ? explicitGw : currentGatewayKey()).trim();
    const left = gw ? gw + "@" + nk : nk;
    return left + "::" + stripCx1ScopePrefix(scopeKey);
  }

  function currentCompositeScopeKey() {
    return makeCompositeScopeKey(currentDraftScopeKey());
  }

  function cloneAttachmentEntry(att) {
    return att && typeof att === "object" ? Object.assign({}, att) : att;
  }

  function cloneAttachmentArray(list) {
    return Array.isArray(list) ? list.map(cloneAttachmentEntry) : [];
  }

  function attachmentsEqualShallow(a, b) {
    const la = Array.isArray(a) ? a : [];
    const lb = Array.isArray(b) ? b : [];
    if (la.length !== lb.length) return false;
    for (let i = 0; i < la.length; i++) {
      const xa = la[i] || {};
      const xb = lb[i] || {};
      if (
        (xa.attachmentId || "") !== (xb.attachmentId || "") ||
        (xa.gatewayPath || "") !== (xb.gatewayPath || "") ||
        (xa.filename || "") !== (xb.filename || "")
      ) {
        return false;
      }
    }
    return true;
  }

  function storedObject(key) {
    try {
      const value = JSON.parse(localStorage.getItem(key));
      return value && typeof value === "object" && !Array.isArray(value) ? value : {};
    } catch (_) {
      return {};
    }
  }

  // Each write owns an independent storage key. A late ack in another tab cannot
  // remove it. The v1 maps remain readable for older clients and migration.
  function storedRecords(namespace) {
    const records = storedObject(namespace);
    try {
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i);
        if (key && key.startsWith(namespace + "/")) {
          const id = key.slice(namespace.length + 1);
          records[id] = storedObject(key);
        }
      }
    } catch (_) {}
    return records;
  }

  function saveRecord(namespace, id, entry) {
    try {
      const key = namespace + "/" + id;
      if (entry) localStorage.setItem(key, JSON.stringify(entry));
      else localStorage.removeItem(key);
      // Older storage adapters without key() require the v1 index for discovery.
      if (typeof localStorage.key !== "function" || !entry) {
        const index = storedObject(namespace);
        if (entry) index[id] = entry;
        else delete index[id];
        if (Object.keys(index).length) localStorage.setItem(namespace, JSON.stringify(index));
        else localStorage.removeItem(namespace);
      }
      return true;
    } catch (_) {
      showToast("无法保存本地副本，请检查浏览器存储空间", true);
      return false;
    }
  }

  function draftRecordId(compKey, writerId) {
    return encodeURIComponent(compKey) + "/" + writerId;
  }

  function tabDraftRecordId(compKey) {
    try {
      return window.sessionStorage?.getItem(LS_UNSYNCED_DRAFTS + "/" + compKey) || "";
    } catch (_) {
      return "";
    }
  }

  // Storage may be disabled or full. Preserve the snapshot for this page
  // even when it cannot survive a reload. Sending still works in that case.
  const volatileSubmissions = new Map();

  function readPendingSubmissionsStore() {
    const store = storedRecords(LS_PENDING_SUBMISSIONS);
    for (const [id, entry] of volatileSubmissions) store[id] = entry;
    return store;
  }

  function persistPendingSubmissionToLocal(record) {
    if (!record || !record.submissionId) return;
    const entry = Object.assign({}, record, {
      attachments: cloneAttachmentArray(record.attachments),
      updatedAtMs: Date.now(),
    });
    const saved = saveRecord(LS_PENDING_SUBMISSIONS, entry.submissionId, entry);
    if (saved) volatileSubmissions.delete(entry.submissionId);
    else if (entry.status !== "draft") volatileSubmissions.set(entry.submissionId, entry);
    if (saved || entry.status !== "draft") state.pendingSubmissions.set(entry.submissionId, entry);
    return saved;
  }

  function updatePendingSubmissionStatusInLocal(submissionId, status) {
    if (!submissionId) return;
    const store = readPendingSubmissionsStore();
    const existing = store[submissionId] || state.pendingSubmissions.get(submissionId);
    if (!existing) return;
    persistPendingSubmissionToLocal({ ...existing, status: String(status || "failed") });
  }

  function removePendingSubmissionFromLocal(submissionId) {
    if (!submissionId) return;
    if (!saveRecord(LS_PENDING_SUBMISSIONS, submissionId, null) && !volatileSubmissions.has(submissionId)) return false;
    volatileSubmissions.delete(submissionId);
    state.pendingSubmissions.delete(submissionId);
    return true;
  }

  function loadPendingSubmissionsFromLocalForScope(compKey) {
    const store = readPendingSubmissionsStore();
    const matched = [];
    state.pendingSubmissions.clear();
    for (const [id, rec] of Object.entries(store)) {
      if (rec && rec.compKey === compKey && rec.submissionId === id &&
          String(rec.gw || "") === currentGatewayKey() &&
          (!rec.nodeKey || rec.nodeKey === extractNodeFromCompositeKey(compKey))) {
        state.pendingSubmissions.set(id, rec);
        matched.push(rec);
      }
    }
    return matched.sort((a, b) => b.updatedAtMs - a.updatedAtMs);
  }

  function clearUnsyncedDraftFromLocal(compKey, opts = {}) {
    if (!compKey || !state.writerId) return;
    const id = draftRecordId(compKey, state.writerId);
    const index = storedObject(LS_UNSYNCED_DRAFTS);
    const record = storedObject(LS_UNSYNCED_DRAFTS + "/" + id);
    const matches = entry => entry && entry.writerId === state.writerId &&
      (opts.maxEditVersion === undefined || entry.editVersion <= opts.maxEditVersion) &&
      (!opts.onlyIfMatchesSnapshot || (String(entry.text || "") === String(opts.text || "") &&
        attachmentsEqualShallow(entry.attachments, opts.attachments)));
    if (matches(record)) saveRecord(LS_UNSYNCED_DRAFTS, id, null);
    if (matches(index[compKey])) saveRecord(LS_UNSYNCED_DRAFTS, compKey, null);
  }

  function persistUnsyncedDraftToLocal(compKey, scopeKey, buf, cwd) {
    if (!compKey || !buf) return;
    ensureDraftClientIdentity();
    const hasRecoverableContent =
      Boolean(buf.text && buf.text.length > 0) ||
      (Array.isArray(buf.attachments) && buf.attachments.length > 0) ||
      (Array.isArray(buf.removedAttachmentIds) && buf.removedAttachmentIds.length > 0) ||
      hasDraftContext(buf) || Boolean(buf.hasUnresolvedConflict);
    if (!hasRecoverableContent) {
      clearUnsyncedDraftFromLocal(compKey, { onlyIfOwnedBySelf: true });
      return;
    }
    const entry = {
      compKey,
      scopeKey: String(scopeKey || ""),
      cwd: String(cwd || ""),
      writerId: String(state.writerId || ""),
      editVersion: Number(buf.editVersion || 0),
      text: String(buf.text || ""),
      ...draftContext(buf),
      attachments: cloneAttachmentArray(buf.attachments),
      removedAttachmentIds: Array.isArray(buf.removedAttachmentIds)
        ? buf.removedAttachmentIds.slice()
        : [],
      confirmedBaseRev: Number(buf.syncedRev || 0),
      confirmedWriterId: String(buf.confirmedWriterId || "").trim(),
      hasUnresolvedConflict: Boolean(buf.hasUnresolvedConflict),
      conflictRev: Number(buf.conflictRev || 0),
      conflictServerDraft: buf.conflictServerDraft
        ? Object.assign({}, buf.conflictServerDraft, {
            attachments: cloneAttachmentArray(buf.conflictServerDraft.attachments),
          })
        : null,
      localConflictSnapshot: buf.localConflictSnapshot
        ? Object.assign({}, buf.localConflictSnapshot, {
            attachments: cloneAttachmentArray(buf.localConflictSnapshot.attachments),
          })
        : null,
      updatedAtMs: Date.now(),
    };
    const id = draftRecordId(compKey, state.writerId);
    if (!saveRecord(LS_UNSYNCED_DRAFTS, id, entry)) return false;
    try {
      // A tab remembers which writer's copy to restore across a reload.
      window.sessionStorage?.setItem(LS_UNSYNCED_DRAFTS + "/" + compKey, id);
    } catch (_) {}
    if (typeof localStorage.key !== "function") {
      const index = storedObject(LS_UNSYNCED_DRAFTS);
      index[compKey] = entry;
      try { localStorage.setItem(LS_UNSYNCED_DRAFTS, JSON.stringify(index)); } catch (_) {}
    }
    return true;
  }

  function restoreUnsyncedDraftFromLocalIfNeeded(compKey, buf) {
    if (!compKey || !buf) return false;
    loadPendingSubmissionsFromLocalForScope(compKey);
    if (buf.hasLocalState || buf.editVersion > 0) return false;
    const store = storedRecords(LS_UNSYNCED_DRAFTS);
    const previousId = tabDraftRecordId(compKey);
    // A remembered but cleared copy means this tab already synced its draft.
    // Do not resurrect a different tab's unsaved work over the server copy.
    const entry = previousId ? store[previousId] : store[compKey] ||
      Object.values(store).filter(rec => rec?.compKey === compKey)
        .sort((a, b) => b.updatedAtMs - a.updatedAtMs)[0];
    if (!entry || typeof entry !== "object" || (entry.compKey && entry.compKey !== compKey)) return false;
    const recText = String(entry.text || "");
    const recAtts = cloneAttachmentArray(entry.attachments);
    const recRem = Array.isArray(entry.removedAttachmentIds)
      ? entry.removedAttachmentIds.slice()
      : [];
    if (!recText && recAtts.length === 0 && recRem.length === 0 && !hasDraftContext(entry) && !entry.hasUnresolvedConflict) {
      return false;
    }
    Object.assign(buf, draftContext(entry));
    buf.text = recText;
    buf.attachments = recAtts;
    buf.removedAttachmentIds = recRem;
    buf.syncedRev = Number(entry.confirmedBaseRev || 0);
    buf.confirmedWriterId = String(entry.confirmedWriterId || "").trim();
    buf.hasLocalState = recText.length > 0 || recAtts.length > 0 || recRem.length > 0 || hasDraftContext(buf);
    buf.pendingSave = true;
    buf.saveRetryCount = 0;
    buf.hasUnresolvedConflict = Boolean(entry.hasUnresolvedConflict);
    const snapDraft = entry.conflictServerDraft
      ? Object.assign({}, entry.conflictServerDraft, {
          attachments: cloneAttachmentArray(entry.conflictServerDraft.attachments),
        })
      : null;
    buf.conflictServerDraft = snapDraft;
    buf.conflictRev = snapDraft && typeof snapDraft.rev === "number" ? snapDraft.rev : Number(entry.conflictRev || 0);
    buf.localConflictSnapshot = entry.localConflictSnapshot
      ? Object.assign({}, entry.localConflictSnapshot, {
          attachments: cloneAttachmentArray(entry.localConflictSnapshot.attachments),
        })
      : null;
    buf.editVersion = 1;
    buf.lastSavedEditVersion = 0;
    // Reload creates a new writer. Retire only the exact snapshot this tab
    // restored, after the new writer's copy is durable.
    if (previousId && previousId === draftRecordId(compKey, entry.writerId) &&
        persistUnsyncedDraftToLocal(compKey, entry.scopeKey, buf, entry.cwd) &&
        previousId !== tabDraftRecordId(compKey) &&
        JSON.stringify(storedObject(LS_UNSYNCED_DRAFTS + "/" + previousId)) === JSON.stringify(entry)) {
      saveRecord(LS_UNSYNCED_DRAFTS, previousId, null);
    }
    return true;
  }

  // The draft API stores text and attachments. Keep structured inputs with
  // their local scope and recovery copies instead of encoding them as text.
  function draftContext(draft) {
    return {
      mentions: cloneAttachmentArray(draft?.mentions),
      collabMode: draft?.collabMode === "plan" ? "plan" : "",
    };
  }

  function hasDraftContext(draft) {
    return Boolean(draft?.mentions?.length || draft?.collabMode === "plan");
  }

  function restoreComposerContext(draft) {
    const context = draftContext(draft);
    state.composerMentions = context.mentions;
    state.composerCollabMode = context.collabMode;
  }

  function getOrCreateComposerBuffer(compositeKey) {
    let buf = state.composerBuffers.get(compositeKey);
    if (!buf) {
      buf = {
        ...draftContext(),
        text: "",
        attachments: [],
        removedAttachmentIds: [],
        editVersion: 0,
        lastSavedEditVersion: 0,
        lastAttemptedSaveVersion: 0,
        syncedEditVersion: 0,
        hasLocalState: false,
        syncedRev: 0,
        confirmedWriterId: "",
        latestRemoteRev: 0,
        initialGetConfirmed: false,
        pendingSave: false,
        saveRetryCount: 0,
        retryTimerId: null,
        hasUnresolvedConflict: false,
        conflictRev: 0,
        conflictNotifiedRev: 0,
        conflictServerDraft: null,
        localConflictSnapshot: null,
      };
      state.composerBuffers.set(compositeKey, buf);
    }
    return buf;
  }

  function isComposerReadyForCurrentScope() {
    if (state.routeNodeConflict) return false;
    if (!state.composerReady) return false;
    const curComp = currentCompositeScopeKey();
    if (!state.composerBoundScope || state.composerBoundScope !== curComp) {
      return false;
    }
    if (state.activeThreadId) {
      if (!state.activeThread) return false;
      if (rawThreadId(state.activeThread.id) !== rawThreadId(state.activeThreadId)) {
        return false;
      }
      if (
        state.activeThreadNodeId &&
        state.activeThread.nodeId &&
        String(state.activeThread.nodeId).trim() !== state.activeThreadNodeId
      ) {
        return false;
      }
    }
    return true;
  }

  function canSubmitComposerForCurrentScope() {
    if (state.routeNodeConflict) return false;
    if (!isComposerReadyForCurrentScope()) return false;
    const curComp = state.composerBoundScope || currentCompositeScopeKey();
    if (state.sendingScopes.has(curComp)) return false;
    if ((state.uploadingCountsByScope.get(curComp) || 0) > 0) return false;
    return true;
  }

  function composerHasUnsentContent() {
    const ta = $("cx-composer-input");
    const hasText = Boolean(ta && String(ta.value || "").trim().length > 0);
    const hasAtts = Array.isArray(state.attachments) && state.attachments.length > 0;
    const hasMentions = Array.isArray(state.composerMentions) && state.composerMentions.length > 0;
    return hasText || hasAtts || hasMentions;
  }

  function isActiveThreadTurnRunning(ready) {
    const isReady = ready !== undefined ? Boolean(ready) : isComposerReadyForCurrentScope();
    if (!isReady || !state.activeThreadId || !state.activeThread) return false;
    const td = state.activeThread;
    if (rawThreadId(td.id) !== rawThreadId(state.activeThreadId)) return false;
    const activeTurnId = String(td.activeTurnId || "").trim();
    return Boolean(activeTurnId !== "" && (td.isRunning || activeTurnId !== ""));
  }

  function syncSendingStateForCurrentScope() {
    const ready = isComposerReadyForCurrentScope();
    const curComp = state.composerBoundScope || currentCompositeScopeKey();
    const isScopeSending = state.sendingScopes.has(curComp);
    const isUploading = (state.uploadingCountsByScope.get(curComp) || 0) > 0;
    state.sending = isScopeSending;

    const ta = $("cx-composer-input");
    if (ta) {
      ta.disabled = !ready;
    }
    const attachBtn = $("cx-attach-btn");
    if (attachBtn) {
      attachBtn.disabled = !ready || isScopeSending;
    }
    const voiceBtn = $("cx-voice-btn");
    if (voiceBtn) {
      voiceBtn.disabled = !ready || isScopeSending;
      if (voiceBtn.disabled && voiceState.active && typeof stopVoiceInput === "function") {
        stopVoiceInput({ abort: true });
      }
    }
    const fileInput = $("cx-file-input");
    if (fileInput) {
      fileInput.disabled = !ready || isScopeSending;
    }

    const sendBtn = $("cx-send-btn");
    if (sendBtn) {
      const hasContent = composerHasUnsentContent();
      const canInterrupt = isActiveThreadTurnRunning(ready);
      const isStopMode = Boolean(canInterrupt && !hasContent && !isScopeSending && !isUploading);
      const isSteerMode = Boolean(canInterrupt && hasContent);
      const actionMode = isStopMode ? "stop" : (isSteerMode ? "steer" : "send");
      if (sendBtn.classList) {
        sendBtn.classList.toggle("is-stop-mode", isStopMode);
        sendBtn.classList.toggle("is-steer-mode", isSteerMode);
      }
      if (typeof sendBtn.setAttribute === "function") {
        sendBtn.setAttribute("data-action-mode", actionMode);
      }
      const actionLabel = isStopMode
        ? uiText("stopGenerating")
        : isSteerMode
        ? uiText("steerAction")
        : uiText("sendAction");
      setTip(sendBtn, actionLabel);
      if (typeof sendBtn.setAttribute === "function") {
        sendBtn.setAttribute("aria-label", actionLabel);
      }
      if (isStopMode) {
        sendBtn.disabled = !ready || Boolean(state.interruptInFlight);
      } else {
        sendBtn.disabled = !ready || !hasContent || isScopeSending || isUploading;
      }
    }
    if (typeof renderMainFloatingComposerPill === "function") {
      renderMainFloatingComposerPill();
    }
  }

  function syncActiveComposerDOMToBuffer() {
    if (!isComposerReadyForCurrentScope()) return null;
    const compKey = state.composerBoundScope || currentCompositeScopeKey();
    const buf = getOrCreateComposerBuffer(compKey);
    const ta = $("cx-composer-input");
    const domText = ta ? String(ta.value || "") : "";
    const domAtts = cloneAttachmentArray(state.attachments);
    const domRemoved = Array.isArray(state.removedAttachmentIds)
      ? state.removedAttachmentIds.slice()
      : [];

    const textDiff = domText !== buf.text;
    const attsDiff = !attachmentsEqualShallow(domAtts, buf.attachments);
    const remDiff =
      domRemoved.length !== buf.removedAttachmentIds.length ||
      domRemoved.some((id, idx) => id !== buf.removedAttachmentIds[idx]);

    const contextDiff = buf.collabMode !== state.composerCollabMode ||
      JSON.stringify(buf.mentions || []) !== JSON.stringify(state.composerMentions || []);
    if (textDiff || attsDiff || remDiff || contextDiff) {
      buf.mentions = cloneAttachmentArray(state.composerMentions);
      buf.collabMode = state.composerCollabMode;
      buf.text = domText;
      buf.attachments = domAtts;
      buf.removedAttachmentIds = domRemoved;
      buf.editVersion += 1;
      buf.pendingSave = true;
      buf.saveRetryCount = 0;
      if (buf.retryTimerId) {
        clearTimeout(buf.retryTimerId);
        buf.retryTimerId = null;
      }
      if (domText.length > 0 || domAtts.length > 0 || domRemoved.length > 0 || hasDraftContext(buf)) {
        buf.hasLocalState = true;
      }
      if (buf.hasUnresolvedConflict) {
        buf.localConflictSnapshot = {
          text: domText,
          attachments: cloneAttachmentArray(domAtts),
          capturedAtMs: Date.now(),
        };
      }
      const curCwd = state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "";
      persistUnsyncedDraftToLocal(compKey, currentDraftScopeKey(), buf, curCwd);
    }
    return buf;
  }

  function scheduleBackgroundRetryForBuffer(scopeKey, compKey, cwd, delayMs) {
    if (!scopeKey || !compKey) return;
    const buf = getOrCreateComposerBuffer(compKey);
    if (buf.retryTimerId) {
      clearTimeout(buf.retryTimerId);
      buf.retryTimerId = null;
    }
    const frozenScope = String(scopeKey);
    const frozenComp = String(compKey);
    const frozenCwd = String(cwd || "");
    buf.retryTimerId = setTimeout(() => {
      buf.retryTimerId = null;
      if (buf.lastSavedEditVersion !== buf.editVersion && !buf.hasUnresolvedConflict) {
        saveDraftForScope(frozenScope, frozenComp, frozenCwd, false);
      }
    }, delayMs);
  }

  function archiveCurrentComposerBeforeSwitch() {
    if (isComposerReadyForCurrentScope()) {
      const originScopeKey = currentDraftScopeKey();
      const originCompKey = state.composerBoundScope || currentCompositeScopeKey();
      const originCwd =
        state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "";
      const originBuf = syncActiveComposerDOMToBuffer() || getOrCreateComposerBuffer(originCompKey);
      if (state.draftTimer) {
        clearTimeout(state.draftTimer);
        const target = state.draftTimerTarget || {
          scopeKey: originScopeKey,
          compKey: originCompKey,
          cwd: originCwd,
        };
        state.draftTimer = null;
        state.draftTimerTarget = null;
        if (target.isRetry) {
          scheduleBackgroundRetryForBuffer(
            target.scopeKey,
            target.compKey,
            target.cwd,
            target.retryDelayMs || DRAFT_SAVE_RETRY_DELAYS_MS[0]
          );
        } else {
          saveDraftForScope(target.scopeKey, target.compKey, target.cwd, false);
        }
      } else if (
        originBuf.hasLocalState &&
        originBuf.lastSavedEditVersion !== originBuf.editVersion &&
        originBuf.lastAttemptedSaveVersion !== originBuf.editVersion &&
        !originBuf.hasUnresolvedConflict
      ) {
        saveDraftForScope(originScopeKey, originCompKey, originCwd, false);
      }
    } else if (state.draftTimer) {
      clearTimeout(state.draftTimer);
      state.draftTimer = null;
      if (state.draftTimerTarget) {
        const target = state.draftTimerTarget;
        state.draftTimerTarget = null;
        if (target.isRetry) {
          scheduleBackgroundRetryForBuffer(
            target.scopeKey,
            target.compKey,
            target.cwd,
            target.retryDelayMs || DRAFT_SAVE_RETRY_DELAYS_MS[0]
          );
        } else {
          saveDraftForScope(target.scopeKey, target.compKey, target.cwd, false);
        }
      }
    }
  }

  function disableInteractiveDescendants(root) {
    if (!root) return;
    const stack = Array.isArray(root.children) ? root.children.slice() : [];
    while (stack.length > 0) {
      const node = stack.pop();
      if (!node) continue;
      const tag = String(node.tagName || "").toUpperCase();
      if (
        "disabled" in node ||
        tag === "BUTTON" ||
        tag === "INPUT" ||
        tag === "TEXTAREA" ||
        tag === "SELECT"
      ) {
        node.disabled = true;
      }
      if (Array.isArray(node.children) && node.children.length > 0) {
        for (let i = 0; i < node.children.length; i++) stack.push(node.children[i]);
      }
    }
    if (typeof root.querySelectorAll === "function") {
      const els = root.querySelectorAll("button, input, textarea, select") || [];
      Array.from(els).forEach((el) => {
        if (el) el.disabled = true;
      });
    }
  }

  function unbindComposerForPendingSwitch() {
    closeWorkspaceModal();
    clearElementChildren($("cx-recovery-content"));
    for (const modal of ["cx-draft-conflict-modal", "cx-recovery-modal"]) {
      const el = $(modal);
      if (el) el.classList.add("hidden");
    }
    state.composerReady = false;
    state.composerBoundScope = "";
    restoreComposerContext();
    renderRecoveryTrigger();
    const ta = $("cx-composer-input");
    if (ta) ta.value = "";
    state.attachments = [];
    state.removedAttachmentIds = [];
    const apprSlot = $("cx-approvals-slot");
    if (apprSlot) {
      disableInteractiveDescendants(apprSlot);
      clearElementChildren(apprSlot);
      apprSlot.classList.add("hidden");
    }
    if (state.activeThreadId && !state.activeThread) {
      const titleEl = $("cx-active-title");
      if (titleEl) titleEl.textContent = "正在加载会话…";
    }
    autoResizeTextarea();
    renderAttachmentsBar();
    syncSendingStateForCurrentScope();
  }

  function bindComposerToCurrentScope(expectedGen) {
    if (expectedGen !== undefined && state.switchGeneration !== expectedGen) return false;
    syncSettingsOwner();
    const compKey = currentCompositeScopeKey();
    const buf = getOrCreateComposerBuffer(compKey);
    restoreUnsyncedDraftFromLocalIfNeeded(compKey, buf);
    const ta = $("cx-composer-input");
    if (ta) ta.value = buf.text || "";
    state.attachments = cloneAttachmentArray(buf.attachments);
    state.removedAttachmentIds = Array.isArray(buf.removedAttachmentIds)
      ? buf.removedAttachmentIds.slice()
      : [];
    restoreComposerContext(buf);
    if (typeof closeComposerPalette === "function") {
      closeComposerPalette();
    }
    state.composerBoundScope = compKey;
    state.composerReady = true;
    autoResizeTextarea();
    renderAttachmentsBar();
    renderDraftConflictTrigger();
    renderRecoveryTrigger();
    renderApprovalsForActiveThread();
    syncSendingStateForCurrentScope();
    return true;
  }

  function parseRouteQueryParams(hrefOrSearch) {
    const out = {
      thread: "",
      gw: "",
      entry: "",
      nodes: [],
      node: "",
      conflict: false,
      hasMgyNode: false,
    };
    const raw = String(hrefOrSearch || "").trim();
    if (!raw) return out;
    try {
      const u = new URL(raw, "http://local-gw");
      const threads = new Set(u.searchParams.getAll("thread").map(rawThreadId).filter(Boolean));
      const gateways = new Set(GATEWAY_FIELDS.flatMap(k => u.searchParams.getAll(k)).map(v => v.trim()).filter(Boolean));
      out.thread = [...threads][0] || "";
      out.gw = [...gateways][0] || "";
      out.conflict = threads.size > 1 || gateways.size > 1;
      out.entry = String(u.searchParams.get("entry") || "").trim();
      const seen = new Set();
      for (const key of NODE_FIELDS) {
        const vals = u.searchParams.getAll(key);
        for (const item of vals) {
          const v = String(item || "").trim();
          if (!v) continue;
          if (key === "mgy_node") out.hasMgyNode = true;
          if (!seen.has(v)) {
            seen.add(v);
            out.nodes.push(v);
          }
        }
      }
      if (out.nodes.length > 1) {
        out.conflict = true;
      } else if (out.nodes.length === 1) {
        out.node = out.nodes[0];
      }
    } catch (_) {}
    return out;
  }

  function enterRouteNodeConflictState() {
    state.routeNodeConflict = true;
    state.pendingSwitchDetail = false;
    state.activeThreadId = "";
    state.activeThreadNodeId = "";
    state.activeThread = null;
    state.activeNodeId = "";
    state.newThreadNodeId = "";
    state.newThreadCwd = "";
    state.newThreadCwdNodeId = "";
    unbindComposerForPendingSwitch();
    showToast("链接包含冲突的目标节点参数，请重新选择目标会话", true);
  }

  // ---- Cross-Engine Deep Link Hook (`window.__agyOpenCascade` & SW `mgy-open-cascade`) ----
  function normalizeOpenCascadeCall(secondArg, thirdArg) {
    const nodes = new Set(), gateways = new Set(), urls = new Set();
    let eventId = "";
    for (const [arg, target] of [[secondArg, nodes], [thirdArg, gateways]]) {
      if (typeof arg === "string" && arg.trim()) target.add(arg.trim());
      if (!arg || typeof arg !== "object") continue;
      for (const [fields, values] of [[NODE_FIELDS, nodes], [GATEWAY_FIELDS, gateways]]) {
        for (const field of fields) {
          if (typeof arg[field] === "string" && arg[field].trim()) values.add(arg[field].trim());
        }
      }
      if (arg.eventId || arg.event_id) eventId = String(arg.eventId || arg.event_id).trim();
      if (typeof arg.url === "string" && arg.url.trim()) urls.add(arg.url.trim());
    }
    if (urls.size > 1) return { conflict: true };
    const url = [...urls][0] || "";
    if (url) {
      const route = parseRouteQueryParams(url);
      if (route.conflict) return { conflict: true };
      if (route.node) nodes.add(route.node);
      if (route.gw) gateways.add(route.gw);
    }
    return { nodeId: [...nodes][0] || "", gw: [...gateways][0] || "", eventId, url,
      conflict: nodes.size > 1 || gateways.size > 1 };
  }

  window.__agyOpenCascade = function (cid, secondArg, thirdArg) {
    const clean = String(cid || "").trim();
    if (!clean) return Promise.resolve(false);
    const normTid = clean.startsWith("cx_") ? clean.slice(3).trim() : clean;
    const callArgs = normalizeOpenCascadeCall(secondArg, thirdArg);
    if (callArgs.conflict) return Promise.resolve(false);
    let targetNode = callArgs.nodeId;
    const hrefStr =
      window.location && typeof window.location.href === "string"
        ? window.location.href
        : window.location && typeof window.location.search === "string"
        ? window.location.search
        : "";
    const parsedHref = parseRouteQueryParams(hrefStr);
    const bridgeGw = String(window.__MGY_GATEWAY_ID__ || "").trim();
    if (parsedHref.conflict || (bridgeGw && parsedHref.gw && bridgeGw !== parsedHref.gw)) return Promise.resolve(false);
    if (!parsedHref.gw) parsedHref.gw = bridgeGw;
    if (callArgs.gw && parsedHref.gw !== callArgs.gw) {
      return Promise.resolve(false);
    }
    if (callArgs.url) {
      const parsedArgUrl = parseRouteQueryParams(callArgs.url);
      if (parsedArgUrl.conflict || (parsedArgUrl.thread && parsedArgUrl.thread !== normTid)) {
        enterRouteNodeConflictState();
        return Promise.resolve(false);
      }
      if (parsedHref.gw && parsedArgUrl.gw && parsedHref.gw !== parsedArgUrl.gw) {
        return Promise.resolve(false);
      }
      if (!targetNode && parsedArgUrl.node) {
        targetNode = parsedArgUrl.node;
      }
    }
    const targetGw = callArgs.gw || parsedHref.gw;
    if (!targetNode) {
      if (parsedHref.conflict) {
        enterRouteNodeConflictState();
        return Promise.resolve(false);
      }
      if (callArgs.eventId || callArgs.url) {
        if (parsedHref.node || state.hasMultiNode || state.activeThreadNodeId) return Promise.resolve(false);
      } else if (!clean.startsWith("cx_")) {
        targetNode = parsedHref.node;
      }
    }

    state.latestNavSeq = (state.latestNavSeq || 0) + 1;
    const myNavSeq = state.latestNavSeq;

    if (clean.startsWith("cx_")) {
      if (normTid) {
        rememberActiveEngine("chatgpt");
        if (typeof selectThread === "function") {
          return selectThread(normTid, true, targetNode, myNavSeq, !targetNode);
        }
        return Promise.resolve(false);
      }
      return Promise.resolve(false);
    }
    const knownThreads = state && Array.isArray(state.threads) ? state.threads : [];
    const matchedList = knownThreads.filter((t) => {
      if (!t || !t.id) return false;
      const tid = String(t.id).trim().replace(/^cx_/, "");
      return tid === clean && (!targetNode || String(t.nodeId || "").trim() === targetNode);
    });
    if (matchedList.length > 0) {
      rememberActiveEngine("chatgpt");
      const pickedNode = targetNode || (matchedList.length === 1 ? String(matchedList[0].nodeId || "").trim() : "");
      if (typeof selectThread === "function") {
        return selectThread(clean, true, pickedNode, myNavSeq);
      }
      return Promise.resolve(false);
    }
    // Non-cx_ ID belongs to Antigravity workbench (relay-safe /desktop?cascade= replaces legacy /desktop/c/)
    rememberActiveEngine("antigravity");
    let dest = "/desktop?cascade=" + encodeURIComponent(clean);
    if (targetNode) dest += "&node=" + encodeURIComponent(targetNode);
    if (targetGw) dest += "&gw=" + encodeURIComponent(targetGw);
    const now = Date.now();
    if (
      window.location &&
      typeof window.location.assign === "function" &&
      (dest !== state.lastCrossRedirectDest || now - (state.lastCrossRedirectAt || 0) >= 500)
    ) {
      state.lastCrossRedirectDest = dest;
      state.lastCrossRedirectAt = now;
      window.location.assign(dest);
    }
    // Cross-shell redirect initiated; /desktop has not loaded yet so resolve false (PENDING).
    return Promise.resolve(false);
  };

  if ("serviceWorker" in navigator && navigator.serviceWorker) {
    if (typeof navigator.serviceWorker.register === "function") {
      navigator.serviceWorker.register("/sw.js").catch(() => {});
    }
    if (typeof navigator.serviceWorker.addEventListener === "function") {
      navigator.serviceWorker.addEventListener("message", (event) => {
        const data = event && event.data;
        if (data && data.type === "mgy-open-cascade" && data.cascadeId) {
          const sendAck = (ackLike) => {
            const p = Promise.resolve(ackLike).then(Boolean, () => false);
            if (typeof data.__mgyReportAck === "function") {
              try { data.__mgyReportAck(p); } catch (_) {}
            }
            p.then((ok) => {
              const replyTarget =
                (event && event.source && typeof event.source.postMessage === "function" && event.source) ||
                (navigator.serviceWorker.controller &&
                  typeof navigator.serviceWorker.controller.postMessage === "function" &&
                  navigator.serviceWorker.controller) ||
                null;
              if (replyTarget) {
                try {
                  replyTarget.postMessage({
                    type: "mgy-open-cascade-ack",
                    cascadeId: String(data.cascadeId || ""),
                    url: String(data.url || ""),
                    ok: Boolean(ok),
                  });
                } catch (_) {}
              }
            });
          };
          const openPromise = window.__agyOpenCascade(data.cascadeId, {
            ...data, eventId: data.eventId || data.event_id || "service-worker",
          });
          sendAck(openPromise);
        }
      });
    }
  }

  // ---- Dual WebSockets (`/gateway/codex/ws` + `/gateway/events`) with `ws-ticket` ----
  async function mintWSTicket() {
    try {
      const res = await apiFetch("/api/v1/auth/ws-ticket", { method: "POST" });
      return (res && res.ticket) ? String(res.ticket).trim() : "";
    } catch (_) {
      return "";
    }
  }

  function buildWSURL(pathname, ticket, nodeId) {
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    const u = new URL(proto + "//" + window.location.host + pathname);
    if (ticket) {
      u.searchParams.set("ticket", ticket);
    }
    const nid = String(nodeId || "").trim();
    if (nid) {
      u.searchParams.set("node", nid);
    }
    return u.toString();
  }

  function isWSOpenOrConnecting(ws) {
    if (!ws) return false;
    return (
      ws.readyState === 0 ||
      ws.readyState === 1 ||
      ws.readyState === WebSocket.OPEN ||
      ws.readyState === WebSocket.CONNECTING
    );
  }

  let codexWSConnectEpoch = 0;
  let codexWSInFlightPromise = null;
  let codexWSInFlightNodeId = "";
  let codexReconnectTimer = null;

  async function connectCodexWS() {
    const targetWSNodeId = desiredCodexWSNodeId();
    if (
      !codexWSInFlightPromise &&
      isWSOpenOrConnecting(state.codexWS) &&
      (state.codexWSNodeId || "") === targetWSNodeId
    ) {
      return;
    }
    if (codexWSInFlightPromise && codexWSInFlightNodeId === targetWSNodeId) {
      return codexWSInFlightPromise;
    }

    codexWSConnectEpoch += 1;
    const myEpoch = codexWSConnectEpoch;
    if (codexReconnectTimer) {
      clearTimeout(codexReconnectTimer);
      codexReconnectTimer = null;
    }
    if (state.codexWS) {
      const prevWS = state.codexWS;
      state.codexWS = null;
      prevWS.__mgySuperseded = true;
      try { prevWS.close(); } catch (_) {}
    }

    codexWSInFlightNodeId = targetWSNodeId;
    const connectPromise = (async () => {
      const ticket = await mintWSTicket();
      if (myEpoch !== codexWSConnectEpoch) {
        return;
      }
      const finalWSNodeId = desiredCodexWSNodeId() || targetWSNodeId;
      if (
        isWSOpenOrConnecting(state.codexWS) &&
        (state.codexWSNodeId || "") === finalWSNodeId
      ) {
        return;
      }
      let ws;
      try {
        ws = new WebSocket(buildWSURL("/gateway/codex/ws", ticket, finalWSNodeId));
      } catch (_) {
        if (myEpoch === codexWSConnectEpoch) {
          scheduleCodexReconnect();
        }
        return;
      }
      if (myEpoch !== codexWSConnectEpoch) {
        ws.__mgySuperseded = true;
        try { ws.close(); } catch (_) {}
        return;
      }
      ws.__mgyInstanceId = myEpoch;
      state.codexWS = ws;
      state.codexWSInstanceId = myEpoch;
      state.codexWSNodeId = finalWSNodeId;

      ws.addEventListener("open", () => {
        if (ws.__mgySuperseded || state.codexWS !== ws) return;
        state.codexRetryMs = 600;
      });

      ws.addEventListener("message", (ev) => {
        if (ws.__mgySuperseded || state.codexWS !== ws) return;
        let msg;
        try {
          msg = JSON.parse(typeof ev.data === "string" ? ev.data : "");
        } catch (_) {
          return;
        }
        handleCodexWSEvent(msg, ws);
      });

      ws.addEventListener("close", () => {
        if (ws.__mgySuperseded || myEpoch !== codexWSConnectEpoch) return;
        if (state.codexWS === ws) state.codexWS = null;
        scheduleCodexReconnect();
      });

      ws.addEventListener("error", () => {
        try { ws.close(); } catch (_) {}
      });
    })();

    codexWSInFlightPromise = connectPromise;
    try {
      await connectPromise;
    } finally {
      if (codexWSInFlightPromise === connectPromise) {
        codexWSInFlightPromise = null;
        codexWSInFlightNodeId = "";
      }
    }
  }

  function scheduleCodexReconnect() {
    if (codexReconnectTimer) {
      clearTimeout(codexReconnectTimer);
      codexReconnectTimer = null;
    }
    const delay = state.codexRetryMs;
    state.codexRetryMs = Math.min(8000, Math.round(state.codexRetryMs * 1.8));
    codexReconnectTimer = setTimeout(() => {
      codexReconnectTimer = null;
      connectCodexWS();
      if (state.codexStatus && state.codexStatus.healthy === false) {
        state.pendingResyncOnHealthy = true;
        return;
      }
      refreshThreadsList(false);
      if (state.activeThreadId) {
        loadThreadDetail(state.activeThreadId, false, undefined, state.activeThreadNodeId);
      }
    }, delay);
  }

  async function connectGatewayEventsWS() {
    if (state.eventsWS && (state.eventsWS.readyState === WebSocket.OPEN || state.eventsWS.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const ticket = await mintWSTicket();
    let ws;
    try {
      ws = new WebSocket(buildWSURL("/gateway/events", ticket));
    } catch (_) {
      scheduleEventsReconnect();
      return;
    }
    state.eventsWS = ws;

    ws.addEventListener("open", () => {
      state.eventsRetryMs = 800;
    });

    ws.addEventListener("message", (ev) => {
      let msg;
      try {
        msg = JSON.parse(typeof ev.data === "string" ? ev.data : "");
      } catch (_) {
        return;
      }
      if ((msg.type === "hello" || msg.type === "beat") && msg.engines) {
        applyEnginesStatus(msg.engines);
      } else if (msg.type === "drafts_changed" && msg.draft) {
        handleRemoteDraftChanged(msg.draft);
      } else if (msg.type === "alert" && msg.alert && state.eventsWS === ws) {
        // Direct Android connections use GatewayNotificationService. A relay
        // has only the workbench's encrypted event stream, even in foreground.
        if (window.__AGY_NATIVE_APP__?.platform !== "android" ||
            typeof window.__AGY_NATIVE_NOTIFY__ !== "function" ||
            !(window.__MGY_FORCE_E2EE__ === true || window.__MGY_E2EE__?.isRelayOrigin?.())) return;
        const alert = msg.alert;
        const identity = (...aliases) => {
          const values = new Set();
          for (const part of [msg, alert]) {
            for (const key of aliases) {
              if (Object.prototype.hasOwnProperty.call(part, key)) values.add(typeof part[key] === "string" ? part[key].trim() : "");
            }
          }
          return values.size > 1 ? null : [...values][0] || "";
        };
        const gatewayId = identity("gatewayId", "gateway_id", "gw");
        const nodeId = identity("sourceNodeId", "source_node_id", "nodeId", "node_id", "node");
        const cascadeId = identity("cascadeId", "cascade_id");
        const eventId = identity("eventId", "event_id");
        const kind = alert.kind;
        if (!gatewayId || !nodeId || !cascadeId || eventId === null || !["done", "action", "error"].includes(kind)) return;
        if (window.__MGY_GATEWAY_ID__ && window.__MGY_GATEWAY_ID__ !== gatewayId) return;
        const title = String(alert.title || alert.conversationTitle || "AnGe-Gravity");
        const body = String(alert.body || alert.summary || "");
        const key = JSON.stringify([gatewayId, nodeId, cascadeId, eventId || [kind, title, body]]);
        const seen = state.nativeRelayAlerts || (state.nativeRelayAlerts = new Map());
        const now = Date.now();
        if (seen.has(key) && now - seen.get(key) < (eventId ? 120000 : 3500)) return;
        window.__AGY_NATIVE_NOTIFY__({ title, body, kind, cascadeId, gatewayId, nodeId, eventId });
        seen.delete(key);
        seen.set(key, now);
        if (seen.size > 256) seen.delete(seen.keys().next().value);
      }
    });

    ws.addEventListener("close", () => {
      if (state.eventsWS === ws) state.eventsWS = null;
      scheduleEventsReconnect();
    });

    ws.addEventListener("error", () => {
      try { ws.close(); } catch (_) {}
    });
  }

  function scheduleEventsReconnect() {
    const delay = state.eventsRetryMs;
    state.eventsRetryMs = Math.min(10000, Math.round(state.eventsRetryMs * 1.8));
    setTimeout(() => {
      connectGatewayEventsWS();
    }, delay);
  }

  // ---- Topbar & Dual-Platform Dropdown Switcher Rendering ----
  function applyEnginesStatus(engines) {
    if (!engines || typeof engines !== "object") return;
    state.engines = Object.assign({}, state.engines, engines);
    renderTopbarState();
    const modal = $("mgy-pt-modal");
    if (modal && modal.classList && !modal.classList.contains("hidden") && state.ptTopTab === "antigravity") {
      syncAntigravityEmbedPane();
    }
  }

  const EFFORT_TIER_RANK_ORDER = [
    "none",
    "minimal",
    "low",
    "medium",
    "high",
    "xhigh",
    "max",
    "ultra",
    "persistent",
  ];

  const FALLBACK_EFFORT_TIERS = ["minimal", "low", "medium", "high", "xhigh", "max"];

  const EFFORT_TIER_META = {
    none: {
      zhLabel: "None",
      zhShort: "None",
      zhSub: "跳过额外推理，即时输出",
      enLabel: "None",
      enShort: "None",
      enSub: "Direct response without extra reasoning",
    },
    minimal: {
      zhLabel: "Minimal",
      zhShort: "Minimal",
      zhSub: "最快响应，极轻量推理",
      enLabel: "Minimal",
      enShort: "Minimal",
      enSub: "Fastest response",
    },
    low: {
      zhLabel: "Low",
      zhShort: "Low",
      zhSub: "快速响应，轻量推理",
      enLabel: "Low",
      enShort: "Low",
      enSub: "Fast responses with lighter reasoning",
    },
    medium: {
      zhLabel: "Medium",
      zhShort: "Medium",
      zhSub: "均衡速度与日常任务推理深度",
      enLabel: "Medium",
      enShort: "Medium",
      enSub: "Balances speed and reasoning depth for everyday tasks",
    },
    high: {
      zhLabel: "High",
      zhShort: "High",
      zhSub: "针对复杂问题的更深层推理",
      enLabel: "High",
      enShort: "High",
      enSub: "Greater reasoning depth for complex problems",
    },
    xhigh: {
      zhLabel: "Extra High",
      zhShort: "Extra High",
      zhSub: "针对高难复杂问题的超深层推理",
      enLabel: "Extra High",
      enShort: "Extra High",
      enSub: "Extra high reasoning depth for complex problems",
    },
    max: {
      zhLabel: "Max",
      zhShort: "Max",
      zhSub: "针对极难架构问题的最大推理深度",
      enLabel: "Max",
      enShort: "Max",
      enSub: "Maximum reasoning depth for the hardest problems",
    },
    ultra: {
      zhLabel: "Ultra",
      zhShort: "Ultra",
      zhSub: "自动委派任务的最高深度推理",
      enLabel: "Ultra",
      enShort: "Ultra",
      enSub: "Maximum reasoning with automatic task delegation",
    },
    persistent: {
      zhLabel: "Persistent",
      zhShort: "Persistent",
      zhSub: "持续推进长耗时任务",
      enLabel: "Persistent",
      enShort: "Persistent",
      enSub: "Keep working on long-running tasks",
    },
  };

  function ensurePreferredEffortLoaded() {
    if (state.preferredEffort) return state.preferredEffort;
    try {
      const saved = String(localStorage.getItem(LS_PREFERRED_EFFORT) || "").trim();
      if (saved) state.preferredEffort = saved;
    } catch (_) {}
    return state.preferredEffort;
  }

  function findModelInfo(modelOrId) {
    if (modelOrId && typeof modelOrId === "object") return modelOrId;
    const models = Array.isArray(state.models) ? state.models : [];
    if (models.length === 0) return null;
    const modelEl = $("cx-model-select");
    const targetId = String(
      modelOrId !== undefined && modelOrId !== null
        ? modelOrId
        : (modelEl && modelEl.value) || (state.activeThread && state.activeThread.model) || ""
    ).trim();
    if (targetId) {
      const hit = models.find((m) => m && String(m.model || m.id || "").trim() === targetId);
      if (hit) return hit;
    }
    return models.find((m) => m && m.isDefault) || models[0] || null;
  }

  function hasExplicitEmptySupportedEfforts(modelObj) {
    if (!modelObj || typeof modelObj !== "object") return false;
    let raw =
      modelObj.supportedReasoningEfforts !== undefined
        ? modelObj.supportedReasoningEfforts
        : modelObj.supported_reasoning_efforts;
    if (typeof raw === "string") {
      const trimmed = raw.trim();
      if (!trimmed) return false;
      try {
        raw = JSON.parse(trimmed);
      } catch (_) {
        return false;
      }
    }
    return Array.isArray(raw) && raw.length === 0;
  }

  function extractModelSupportedEfforts(modelObj) {
    if (!modelObj || typeof modelObj !== "object") return null;
    let raw =
      modelObj.supportedReasoningEfforts !== undefined
        ? modelObj.supportedReasoningEfforts
        : modelObj.supported_reasoning_efforts;
    if (typeof raw === "string") {
      const trimmed = raw.trim();
      if (!trimmed) return null;
      try {
        raw = JSON.parse(trimmed);
      } catch (_) {
        return null;
      }
    }
    if (!Array.isArray(raw) || raw.length === 0) return null;
    const seen = new Set();
    const out = [];
    raw.forEach((entry) => {
      let val = "";
      let desc = "";
      if (typeof entry === "string" || typeof entry === "number") {
        val = String(entry).trim();
      } else if (entry && typeof entry === "object") {
        val = String(
          entry.reasoningEffort !== undefined
            ? entry.reasoningEffort
            : entry.reasoning_effort !== undefined
            ? entry.reasoning_effort
            : entry.effort !== undefined
            ? entry.effort
            : entry.value !== undefined
            ? entry.value
            : entry.id || ""
        ).trim();
        desc = String(entry.description || entry.subtitle || "").trim();
      }
      if (!val || seen.has(val)) return;
      seen.add(val);
      out.push({ value: val, description: desc });
    });
    return out.length > 0 ? out : null;
  }

  function buildEffortOptionItem(effortKey, serverDescription, isEn) {
    const key = String(effortKey || "").trim();
    const desc = String(serverDescription || "").trim();
    const meta = EFFORT_TIER_META[key];
    if (meta) {
      return {
        value: key,
        label: isEn ? meta.enLabel : meta.zhLabel,
        shortLabel: isEn ? meta.enShort : meta.zhShort,
        subtitle: isEn ? (desc || meta.enSub || "") : (meta.zhSub || desc || ""),
      };
    }
    return {
      value: key,
      label: key,
      shortLabel: key,
      subtitle: desc,
    };
  }

  function formatEffortTriggerShortLabel(matched, curVal) {
    const val = String((matched && matched.value) || curVal || "").trim();
    if (val && EFFORT_TIER_META[val]) {
      return EFFORT_TIER_META[val].enShort;
    }
    if (matched && matched.shortLabel) return matched.shortLabel;
    if (matched && matched.label) {
      const m = /^([^(]+)\(/.exec(matched.label);
      return m ? m[1].trim() : matched.label;
    }
    return val || "High";
  }

  function getEffortPickerOptions(modelOrId) {
    const isEn = resolveEffectiveUILang() === "en";
    const modelObj = findModelInfo(modelOrId);
    if (hasExplicitEmptySupportedEfforts(modelObj)) {
      return [];
    }
    const supported = extractModelSupportedEfforts(modelObj);
    if (supported && supported.length > 0) {
      return supported.map((entry) => buildEffortOptionItem(entry.value, entry.description, isEn));
    }
    return FALLBACK_EFFORT_TIERS.map((tier) => buildEffortOptionItem(tier, "", isEn));
  }

  function getCurrentEffortValue() {
    const effortEl = $("cx-effort-select");
    if (state.effortPicker && typeof state.effortPicker.getValue === "function") {
      const v = String(state.effortPicker.getValue() || "").trim();
      if (v) return v;
    }
    if (effortEl) {
      const v = String(effortEl.value || (effortEl.getAttribute && effortEl.getAttribute("data-value")) || "").trim();
      if (v) return v;
    }
    return "high";
  }

  let refreshingCombinedModelLabel = false;
  function formatCombinedModelEffortTriggerLabel(matchedModelOpt, curModelVal) {
    const modelId = String((matchedModelOpt && matchedModelOpt.value) || curModelVal || "").trim();
    const modelObj = modelId ? findModelInfo(modelId) : null;
    const baseModelLabel = String(
      (matchedModelOpt && matchedModelOpt.label) ||
      (modelObj && (modelObj.displayName || modelObj.model || modelObj.id)) ||
      modelId ||
      uiText("defaultModel")
    );
    if (modelObj && hasExplicitEmptySupportedEfforts(modelObj)) {
      return { primary: baseModelLabel, suffix: "", suffixClass: "cx-model-effort-suffix" };
    }
    const curEffort = getCurrentEffortValue();
    if (!curEffort) {
      return { primary: baseModelLabel, suffix: "", suffixClass: "cx-model-effort-suffix" };
    }
    const effortShort = formatEffortTriggerShortLabel(null, curEffort);
    return {
      primary: baseModelLabel,
      suffix: effortShort || "",
      suffixClass: "cx-model-effort-suffix",
    };
  }

  function refreshCombinedModelTriggerLabel() {
    if (refreshingCombinedModelLabel) return;
    refreshingCombinedModelLabel = true;
    try {
      if (state.modelPicker && typeof state.modelPicker.refreshLabel === "function") {
        state.modelPicker.refreshLabel();
      }
    } finally {
      refreshingCombinedModelLabel = false;
    }
  }

  const MODEL_STEP_CHEVRON_SVG =
    '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 6l6 6-6 6"/></svg>';

  function commitUnifiedModelAndEffort(nextModelVal, nextEffortVal, markUserTouchedEffort) {
    state.composerChoices.add("model");
    state.composerChoices.add("effort");
    const cleanModel = String(nextModelVal || "").trim();
    const cleanEffort = String(nextEffortVal || "").trim();
    if (markUserTouchedEffort && cleanEffort) {
      state.userTouchedEffort = true;
      state.preferredEffort = cleanEffort;
      try {
        localStorage.setItem(LS_PREFERRED_EFFORT, cleanEffort);
      } catch (_) {}
    }
    const modelEl = $("cx-model-select");
    if (state.modelPicker) {
      state.modelPicker.setValue(cleanModel, { emit: false });
    } else if (modelEl) {
      modelEl.value = cleanModel;
    }
    if (cleanEffort) {
      syncEffortPickerForModel(cleanModel, {
        explicitEffort: cleanEffort,
        allowHistoricalAppend: false,
      });
    } else {
      syncEffortPickerForModel(cleanModel, { reason: "model_switch" });
    }
    refreshCombinedModelTriggerLabel();
  }

  function openUnifiedModelEffortPopover(triggerEl) {
    if (
      !triggerEl ||
      triggerEl.disabled ||
      typeof window === "undefined" ||
      !window.AgySelect ||
      typeof window.AgySelect.open !== "function"
    ) {
      return null;
    }

    const getCommittedModel = () =>
      String(
        (state.modelPicker ? state.modelPicker.getValue() : triggerEl.value || (triggerEl.getAttribute && triggerEl.getAttribute("data-value"))) ||
          ""
      ).trim();

    const resolveEffortStepMeta = (candidateModelVal) => {
      const isEn = resolveEffectiveUILang() === "en";
      const candModelObj =
        (Array.isArray(state.models) && state.models.find((m) => m && String(m.model || m.id || "").trim() === candidateModelVal)) ||
        null;
      const candDisplayName =
        (candModelObj && (candModelObj.displayName || candModelObj.model || candModelObj.id)) ||
        candidateModelVal ||
        uiText("defaultModel");
      const effortOpts = getEffortPickerOptions(candModelObj || candidateModelVal);
      const committedEffort = getCurrentEffortValue();
      const defEffort = candModelObj
        ? String(candModelObj.defaultReasoningEffort || candModelObj.default_reasoning_effort || "").trim()
        : "";
      const highlightedEffort = effortOpts.some((o) => o.value === committedEffort)
        ? committedEffort
        : resolveFallbackEffortForModel(candModelObj, effortOpts, committedEffort);

      const step2Items = effortOpts.map((opt) => ({
        value: opt.value,
        label: opt.label,
        subtitle: opt.subtitle || "",
        badge: defEffort && opt.value === defEffort ? (isEn ? "Default" : "默认") : "",
      }));

      return {
        candModelObj,
        candDisplayName,
        effortOpts,
        highlightedEffort,
        step2Items,
      };
    };

    const buildEffortCascadeSubmenu = (candidateModelVal) => {
      const meta = resolveEffortStepMeta(candidateModelVal);
      if (meta.step2Items.length <= 1) return null;
      return {
        header: uiText("effortHeader"),
        ariaLabel: uiText("effortHeader") + " · " + meta.candDisplayName,
        minWidth: 236,
        maxWidth: 304,
        value: meta.highlightedEffort,
        items: meta.step2Items,
        onSelect: (pickedEffort) => {
          commitUnifiedModelAndEffort(candidateModelVal, pickedEffort, true);
        },
      };
    };

    const buildStep1ModelRecords = () => {
      const committedModel = getCommittedModel();
      const committedEffort = getCurrentEffortValue();
      const isEn = resolveEffectiveUILang() === "en";
      const curEffortShort = committedEffort ? formatEffortTriggerShortLabel(null, committedEffort) : "";
      const records = [];

      if (Array.isArray(state.models) && state.models.length > 0) {
        let hasCommitted = false;
        state.models.forEach((m) => {
          const val = String((m && (m.model || m.id)) || "").trim();
          if (!val) return;
          if (val === committedModel) hasCommitted = true;
          const effortOpts = getEffortPickerOptions(m);
          const multiEffort = effortOpts.length > 1;
          const badges = [];
          if (m.isDefault) badges.push(isEn ? "Default" : "默认");
          if (val === committedModel && curEffortShort && effortOpts.length > 0) {
            badges.push(curEffortShort);
          }
          records.push({
            value: val,
            label: m.displayName || val,
            badge: badges.join(" · "),
            subtitle: m.description ? String(m.description) : "",
            keepOpen: multiEffort,
            trailingIcon: multiEffort ? MODEL_STEP_CHEVRON_SVG : null,
            submenu: multiEffort ? () => buildEffortCascadeSubmenu(val) : null,
            effortOpts,
            modelObj: m,
          });
        });
        if (committedModel && !hasCommitted) {
          const fallbackEfforts = getEffortPickerOptions(committedModel);
          const multiEffort = fallbackEfforts.length > 1;
          records.unshift({
            value: committedModel,
            label: committedModel,
            badge: curEffortShort || "",
            subtitle: "",
            keepOpen: multiEffort,
            trailingIcon: multiEffort ? MODEL_STEP_CHEVRON_SVG : null,
            submenu: multiEffort ? () => buildEffortCascadeSubmenu(committedModel) : null,
            effortOpts: fallbackEfforts,
            modelObj: null,
          });
        }
      } else {
        const rawOpts = Array.isArray(triggerEl.options) && triggerEl.options.length > 0
          ? triggerEl.options
          : [{ value: committedModel, label: committedModel || uiText("defaultModel") }];
        rawOpts.forEach((opt) => {
          const val = String((opt && opt.value) || "").trim();
          const lbl = String((opt && (opt.label || opt.textContent)) || val || uiText("defaultModel"));
          const effortOpts = getEffortPickerOptions(val);
          const multiEffort = effortOpts.length > 1;
          records.push({
            value: val,
            label: lbl,
            badge: val === committedModel && curEffortShort ? curEffortShort : "",
            subtitle: opt && opt.subtitle ? String(opt.subtitle) : "",
            keepOpen: multiEffort,
            trailingIcon: multiEffort ? MODEL_STEP_CHEVRON_SVG : null,
            submenu: multiEffort ? () => buildEffortCascadeSubmenu(val) : null,
            effortOpts,
            modelObj: null,
          });
        });
      }
      return records;
    };

    const openEffortStep = (candidateModelVal) => {
      const meta = resolveEffortStepMeta(candidateModelVal);

      return window.AgySelect.open({
        trigger: triggerEl,
        preferPlacement: "top",
        minWidth: 252,
        maxWidth: 320,
        replaceOpen: true,
        value: meta.highlightedEffort,
        ariaLabel: uiText("effortHeader") + " · " + meta.candDisplayName,
        header: {
          backLabel: uiText("modelStepBack"),
          backTestId: "model-selector-mode-back",
          title: meta.candDisplayName,
          onBack: () => openModelStep(true),
        },
        onEscape: () => {
          openModelStep(true);
          return true;
        },
        items: meta.step2Items,
        onSelect: (pickedEffort) => {
          commitUnifiedModelAndEffort(candidateModelVal, pickedEffort, true);
        },
      });
    };

    const openModelStep = (replaceOpen) => {
      const committedModel = getCommittedModel();
      const step1Items = buildStep1ModelRecords();
      return window.AgySelect.open({
        trigger: triggerEl,
        preferPlacement: "top",
        minWidth: 252,
        maxWidth: 320,
        replaceOpen: Boolean(replaceOpen),
        value: committedModel,
        ariaLabel: uiText("modelHeader"),
        header: uiText("modelHeader"),
        items: step1Items,
        footer: {
          label: uiText("viewQuotaUsage"),
          onClick: () => {
            if (typeof openSettingsModal === "function") openSettingsModal("quota");
          },
        },
        onSelect: (pickedModel, rawItem) => {
          const itemEfforts = rawItem && Array.isArray(rawItem.effortOpts)
            ? rawItem.effortOpts
            : getEffortPickerOptions(pickedModel);
          if (itemEfforts.length <= 1) {
            const singleEffort = itemEfforts.length === 1 ? itemEfforts[0].value : "";
            commitUnifiedModelAndEffort(pickedModel, singleEffort, Boolean(singleEffort));
            return;
          }
          openEffortStep(pickedModel);
        },
      });
    };

    return openModelStep(false);
  }

  function resolveFallbackEffortForModel(modelObj, effortOpts, prevEffort) {
    const opts = Array.isArray(effortOpts) ? effortOpts : [];
    const validSet = new Set(opts.map((o) => o.value));
    const defEffort = modelObj ? String(modelObj.defaultReasoningEffort || modelObj.default_reasoning_effort || "").trim() : "";
    if (defEffort && validSet.has(defEffort)) {
      return defEffort;
    }
    const prevRank = EFFORT_TIER_RANK_ORDER.indexOf(String(prevEffort || "").trim());
    if (prevRank >= 0 && opts.length > 0) {
      let bestVal = "";
      let bestDist = Infinity;
      opts.forEach((o) => {
        const r = EFFORT_TIER_RANK_ORDER.indexOf(o.value);
        if (r < 0) return;
        const dist = Math.abs(r - prevRank);
        if (dist < bestDist) {
          bestDist = dist;
          bestVal = o.value;
        }
      });
      if (bestVal) return bestVal;
    }
    return opts.length > 0 ? opts[0].value : (defEffort || "medium");
  }

  function applyNativeEffortFallbackOptions(sel, opts, targetVal) {
    if (!sel) return;
    sel.textContent = "";
    if (Array.isArray(sel.children)) sel.children.length = 0;
    if (Array.isArray(sel.options)) sel.options.length = 0;
    (opts || []).forEach((item) => {
      const opt = document.createElement("option");
      opt.value = item.value;
      opt.textContent = item.label;
      if (item.subtitle) opt.subtitle = item.subtitle;
      if (item.value === targetVal) opt.selected = true;
      sel.appendChild(opt);
    });
    sel.value = targetVal;
  }

  function syncEffortPickerForModel(modelOrId, syncOpts) {
    const sel = $("cx-effort-select");
    if (!sel) return "";
    mountComposerPickersIfAvailable();
    const cfg = syncOpts || {};
    const isEn = resolveEffectiveUILang() === "en";
    const modelObj = findModelInfo(modelOrId);
    let opts = getEffortPickerOptions(modelObj || modelOrId);
    if (opts.length === 0) {
      refreshCombinedModelTriggerLabel();
      return "";
    }
    const curVal = String(
      (state.effortPicker ? state.effortPicker.getValue() : (sel.value || (sel.getAttribute && sel.getAttribute("data-value")))) || ""
    ).trim();
    const savedPref = ensurePreferredEffortLoaded();
    let targetVal = curVal;

    if (cfg.explicitEffort) {
      const exp = String(cfg.explicitEffort).trim();
      if (opts.some((o) => o.value === exp)) {
        targetVal = exp;
      } else if (cfg.allowHistoricalAppend) {
        opts = opts.concat([buildEffortOptionItem(exp, "", isEn)]);
        targetVal = exp;
      } else {
        targetVal = resolveFallbackEffortForModel(modelObj, opts, exp);
      }
    } else if (cfg.reason === "lang_switch" || cfg.reason === "lang_change") {
      if (curVal && !opts.some((o) => o.value === curVal)) {
        opts = opts.concat([buildEffortOptionItem(curVal, "", isEn)]);
      }
      targetVal = curVal || resolveFallbackEffortForModel(modelObj, opts, curVal);
    } else if (cfg.reason === "models_loaded" && !state.userTouchedEffort) {
      const histEffort = state.activeThread ? String(state.activeThread.reasoningEffort || "").trim() : "";
      const defEffort = modelObj ? String(modelObj.defaultReasoningEffort || modelObj.default_reasoning_effort || "").trim() : "";
      if (histEffort) {
        if (!opts.some((o) => o.value === histEffort)) {
          opts = opts.concat([buildEffortOptionItem(histEffort, "", isEn)]);
        }
        targetVal = histEffort;
      } else if (savedPref && opts.some((o) => o.value === savedPref)) {
        targetVal = savedPref;
      } else if (defEffort && opts.some((o) => o.value === defEffort)) {
        targetVal = defEffort;
      } else if (curVal && opts.some((o) => o.value === curVal)) {
        targetVal = curVal;
      } else {
        targetVal = resolveFallbackEffortForModel(modelObj, opts, curVal);
      }
    } else {
      if (curVal && opts.some((o) => o.value === curVal)) {
        targetVal = curVal;
      } else {
        targetVal = resolveFallbackEffortForModel(modelObj, opts, curVal);
      }
    }

    if (state.effortPicker) {
      state.effortPicker.setOptions(opts, targetVal);
    } else {
      applyNativeEffortFallbackOptions(sel, opts, targetVal);
    }
    refreshCombinedModelTriggerLabel();
    return targetVal;
  }

  const LS_PREFERRED_SANDBOX = "mgy_cx_preferred_sandbox_v1";

  function normalizeSandboxModeValue(raw) {
    const s = String(raw || "").trim().toLowerCase();
    if (s === "read-only" || s === "workspace-write" || s === "danger-full-access") {
      return s;
    }
    return "workspace-write";
  }

  function syncSandboxTriggerVisual(val) {
    const mode = normalizeSandboxModeValue(val);
    const el = $("cx-sandbox-select");
    if (el && el.setAttribute) {
      el.setAttribute("data-sandbox-mode", mode);
    }
    return mode;
  }

  function resolveEffectiveApprovalPolicyForSandbox(sandbox) {
    const mode = normalizeSandboxModeValue(sandbox);
    if (mode === "danger-full-access") {
      return "never";
    }
    if (!state.codexSettingsLoaded || state.settingsOwner !== targetSettingsKey()) return "on-request";
    const configured = String(
      (state.codexSettings && state.codexSettings.permissions && state.codexSettings.permissions.approvalPolicy) || ""
    ).trim().toLowerCase();
    if (configured === "untrusted" || configured === "on-failure" || configured === "on-request" || configured === "never") {
      return configured;
    }
    return "on-request";
  }

  function getSandboxPickerOptions() {
    return [
      {
        value: "workspace-write",
        label: uiText("sandboxWrite"),
        shortLabel: uiText("sandboxWriteShort"),
        description: uiText("sandboxWriteDesc"),
      },
      {
        value: "read-only",
        label: uiText("sandboxRead"),
        shortLabel: uiText("sandboxReadShort"),
        description: uiText("sandboxReadDesc"),
      },
      {
        value: "danger-full-access",
        label: uiText("sandboxFullAccess"),
        shortLabel: uiText("sandboxFullAccessShort"),
        description: uiText("sandboxFullAccessDesc"),
      },
    ];
  }

  function mountComposerPickersIfAvailable() {
    if (typeof window === "undefined" || !window.AgySelect || typeof window.AgySelect.mount !== "function") {
      return;
    }
    const modelEl = $("cx-model-select");
    if (modelEl && !state.modelPicker) {
      const initModelVal = String(modelEl.value || (modelEl.getAttribute && modelEl.getAttribute("data-value")) || "").trim();
      state.modelPicker = window.AgySelect.mount(modelEl, {
        preferPlacement: "top",
        minWidth: 252,
        fallbackFirst: true,
        options: [{ value: initModelVal, label: initModelVal || uiText("defaultModel") }],
        value: initModelVal,
        header: () => uiText("modelHeader"),
        formatTriggerLabel: (matched, curVal) => formatCombinedModelEffortTriggerLabel(matched, curVal),
        customOpen: () => openUnifiedModelEffortPopover(modelEl),
        onChange: (pickedModel) => {
          state.composerChoices.add("model");
          syncEffortPickerForModel(pickedModel, { reason: "model_switch" });
        },
        footer: () => ({
          label: uiText("viewQuotaUsage"),
          onClick: () => {
            if (typeof openSettingsModal === "function") openSettingsModal("quota");
          },
        }),
      });
    }
    const effortEl = $("cx-effort-select");
    if (effortEl && !state.effortPicker) {
      const initEffortVal = String(effortEl.value || (effortEl.getAttribute && effortEl.getAttribute("data-value")) || "high").trim() || "high";
      const effortOpts = getEffortPickerOptions();
      state.effortPicker = window.AgySelect.mount(effortEl, {
        preferPlacement: "top",
        minWidth: 224,
        options: effortOpts,
        value: initEffortVal,
        header: () => uiText("effortHeader"),
        formatTriggerLabel: (matched, curVal) => {
          const shortLbl = formatEffortTriggerShortLabel(matched, curVal);
          refreshCombinedModelTriggerLabel();
          return shortLbl;
        },
        onChange: (pickedEffort) => {
          state.composerChoices.add("effort");
          const cleanEffort = String(pickedEffort || "").trim();
          state.userTouchedEffort = true;
          state.preferredEffort = cleanEffort;
          try {
            if (cleanEffort) localStorage.setItem(LS_PREFERRED_EFFORT, cleanEffort);
          } catch (_) {}
          refreshCombinedModelTriggerLabel();
        },
      });
      refreshCombinedModelTriggerLabel();
    }
    const sandboxEl = $("cx-sandbox-select");
    if (sandboxEl && !state.sandboxPicker) {
      let savedSandbox = "";
      try {
        savedSandbox = String(localStorage.getItem(LS_PREFERRED_SANDBOX) || "").trim();
      } catch (_) {}
      const initSandboxVal = normalizeSandboxModeValue(
        savedSandbox ||
          sandboxEl.value ||
          (sandboxEl.getAttribute && sandboxEl.getAttribute("data-value")) ||
          "workspace-write"
      );
      const sbOpts = getSandboxPickerOptions();
      state.sandboxPicker = window.AgySelect.mount(sandboxEl, {
        preferPlacement: "top",
        minWidth: 236,
        options: sbOpts,
        value: initSandboxVal,
        header: () => uiText("sandboxHeader"),
        formatTriggerLabel: (matched, curVal) => {
          const compact = typeof isMobileViewport === "function" && isMobileViewport();
          if (curVal === "read-only") return compact ? uiText("sandboxReadShort") : uiText("sandboxRead");
          if (curVal === "danger-full-access") return compact ? uiText("sandboxFullAccessShort") : uiText("sandboxFullAccess");
          return compact ? uiText("sandboxWriteShort") : uiText("sandboxWrite");
        },
        onChange: (nextVal) => {
          state.composerChoices.add("sandbox");
          const norm = syncSandboxTriggerVisual(nextVal);
          try {
            localStorage.setItem(LS_PREFERRED_SANDBOX, norm);
          } catch (_) {}
        },
      });
      syncSandboxTriggerVisual(initSandboxVal);
    }
  }

  function setEffortSelectValue(effort, opts) {
    const sel = $("cx-effort-select");
    const val = String(effort || "").trim();
    if (!sel || !val) return;
    const allowHistoricalAppend = !opts || opts.allowHistoricalAppend !== false;
    syncEffortPickerForModel(undefined, {
      explicitEffort: val,
      allowHistoricalAppend,
    });
  }

  function applyCodexStatus(st, sourceNodeId) {
    if (!st || typeof st !== "object") return;
    const stNodeId = String(st.nodeId || sourceNodeId || "").trim();
    if (stNodeId) {
      const wasBoundNew = !state.activeThreadId && !state.pendingSwitchDetail && state.composerReady;
      st.nodeId = stNodeId;
      observeNodeId(stNodeId);
      if (!state.activeNodeId) {
        state.activeNodeId = stNodeId;
      }
      if (
        !state.activeThreadId &&
        !state.newThreadNodeId &&
        state.newThreadCwd &&
        (!state.newThreadCwdNodeId || state.newThreadCwdNodeId === "local") &&
        state.seenNodeIds.size <= 1
      ) {
        state.newThreadCwdNodeId = stNodeId;
      }
      if (wasBoundNew && state.composerBoundScope !== currentCompositeScopeKey()) {
        archiveCurrentComposerBeforeSwitch();
        bindComposerToCurrentScope(state.switchGeneration);
        loadDraftForCurrentScope(state.switchGeneration);
      }
    }
    if (state.settingsOwner !== null && !state.pendingSwitchDetail) syncSettingsOwner();
    const statusKey = stNodeId || currentTargetCodexNodeId() || "local";
    state.codexStatusByNode.set(statusKey, st);
    const isAttachedNow = st.takeoverState === "attached" || st.attached === true;
    const isDisabledNow = st.enabled === false;
    if (
      state.takeoverModalOpen &&
      (isDisabledNow || isAttachedNow) &&
      (!state.takeoverTargetNodeId || !stNodeId || stNodeId === state.takeoverTargetNodeId)
    ) {
      state.takeoverFrozenInvalidated = true;
    }
    const wasHealthy = !!(state.codexStatus && state.codexStatus.healthy);
    state.codexStatus = st;
    if (state.engines && state.engines.chatgpt) {
      state.engines.chatgpt = Object.assign({}, state.engines.chatgpt, {
        healthy: !!st.healthy,
        takeoverState: st.takeoverState || state.engines.chatgpt.takeoverState,
        pendingApprovals: typeof st.pendingApprovalsCount === "number" ? st.pendingApprovalsCount : state.engines.chatgpt.pendingApprovals,
        runningCount: typeof st.activeTurnsCount === "number" ? st.activeTurnsCount : state.engines.chatgpt.runningCount,
        version: st.version || state.engines.chatgpt.version,
      });
    }
    renderTopbarState();
    renderTelemetryPill();
    if (typeof renderQuotaCard === "function") renderQuotaCard();
    if (typeof renderSettingsModalDynamicSections === "function") renderSettingsModalDynamicSections();
    if (!wasHealthy && !!st.healthy) {
      if (state.models.length === 0) {
        loadModels(currentTargetCodexNodeId());
      }
      if (state.pendingResyncOnHealthy) {
        state.pendingResyncOnHealthy = false;
        refreshThreadsList(false);
        if (state.activeThreadId) {
          const genAtHeal = state.switchGeneration;
          const tidAtHeal = state.activeThreadId;
          const nodeAtHeal = state.activeThreadNodeId;
          loadThreadDetail(tidAtHeal, false, genAtHeal, nodeAtHeal).then((ok) => {
            if (
              ok &&
              !state.composerReady &&
              state.switchGeneration === genAtHeal &&
              state.activeThreadId === tidAtHeal
            ) {
              bindComposerToCurrentScope(genAtHeal);
              loadDraftForCurrentScope(genAtHeal);
            }
          });
        }
      } else if (state.threads.length === 0 || !state.threadsLoaded || state.threadsFromCache) {
        if (!threadsRefreshInFlightPromise) {
          refreshThreadsList(false);
        }
      }
    }
  }

  function renderTopbarState() {
    const eng = state.engines || {};
    const enabledList = Array.isArray(eng.enabledEngines) ? eng.enabledEngines : [];
    const dualEnabled =
      enabledList.length >= 2 || (!!(eng.antigravity && eng.antigravity.enabled) && !!(eng.chatgpt && eng.chatgpt.enabled));

    const cxSt = state.codexStatus || {};
    const takeoverState = cxSt.takeoverState || (eng.chatgpt && eng.chatgpt.takeoverState) || "app_closed";
    const healthy = cxSt.healthy != null ? !!cxSt.healthy : !!(eng.chatgpt && eng.chatgpt.healthy);
    const ver = cxSt.version || (eng.chatgpt && eng.chatgpt.version) || "";

    // Online dot on platform title
    const dotEl = $("cx-engine-dot");
    const menuSelfDot = $("cx-menu-self-dot");
    let dotClass = "cx-dot cx-dot-muted";
    if (healthy && takeoverState === "unattached_stdio") {
      dotClass = "cx-dot cx-dot-warning";
    } else if (healthy) {
      dotClass = "cx-dot cx-dot-positive";
    }
    dotEl.className = dotClass;
    menuSelfDot.className = dotClass;

    // Self subtitle in dropdown
    let selfSub = uiText("menuSelfConnecting");
    if (healthy) {
      if (takeoverState === "attached") selfSub = uiText("menuSelfAttached");
      else if (takeoverState === "unattached_stdio") selfSub = uiText("menuSelfUnattached");
      else selfSub = uiText("menuSelfDaemonReady");
      if (ver) selfSub += " · " + ver.replace(/^codex-cli\s+/i, "v");
    }
    $("cx-menu-self-sub").textContent = selfSub;

    // Dual-engine mode enables switcher menu; single-engine ChatGPT stays static (settings unified at bottom-left)
    const trigger = $("cx-engine-trigger");
    const chevron = $("cx-engine-chevron");
    const otherBadge = $("cx-other-pending-badge");
    const agSwitchBtn = $("cx-switch-to-antigravity");
    const agInfo = eng.antigravity || {};
    const agEnabled = Boolean(dualEnabled || agInfo.enabled || enabledList.includes("antigravity"));
    const agPending = agEnabled ? Number(agInfo.pendingApprovals || 0) : 0;

    if (trigger) trigger.classList.toggle("is-static", !agEnabled);
    if (chevron) chevron.classList.toggle("hidden", !agEnabled);
    if (!agEnabled) {
      const menu = $("cx-engine-menu");
      if (menu) menu.classList.add("hidden");
      if (trigger) trigger.setAttribute("aria-expanded", "false");
    }
    if (agSwitchBtn) {
      agSwitchBtn.classList.toggle("hidden", !agEnabled);
    }

    if (agEnabled) {
      if (agPending > 0) {
        otherBadge.textContent = String(agPending);
        otherBadge.classList.remove("hidden");
      } else {
        otherBadge.classList.add("hidden");
      }

      $("cx-menu-ag-dot").className =
        "cx-dot " + (agPending > 0 ? "cx-dot-warning" : agInfo.healthy ? "cx-dot-positive" : "cx-dot-muted");
      $("cx-menu-ag-sub").textContent =
        agInfo.healthy || Number(agInfo.runningCount || 0) > 0 ? uiText("menuAgRunning") : uiText("menuAgOffline");
      const menuAgBadge = $("cx-menu-ag-badge");
      if (agPending > 0) {
        menuAgBadge.textContent = agPending + uiText("menuAgPendingSuffix");
        menuAgBadge.classList.remove("hidden");
      } else {
        menuAgBadge.classList.add("hidden");
      }
    } else {
      otherBadge.classList.add("hidden");
      const agSubEl = $("cx-menu-ag-sub");
      if (agSubEl) agSubEl.textContent = uiText("menuAgOffline");
    }

    // Right takeover button vs daemon status pill
    const takeoverPillBtn = $("cx-takeover-pill-btn");
    const daemonPill = $("cx-daemon-pill");
    setTip(takeoverPillBtn, uiText("tipTakeover"));
    setTip(daemonPill, uiText("tipDaemonStatus"));
    if (takeoverState === "unattached_stdio") {
      takeoverPillBtn.classList.remove("hidden");
      daemonPill.classList.add("hidden");
    } else {
      takeoverPillBtn.classList.add("hidden");
      daemonPill.classList.remove("hidden");
      $("cx-daemon-dot").className = healthy ? "cx-dot cx-dot-positive" : "cx-dot cx-dot-muted";
      $("cx-daemon-text").textContent = healthy
        ? takeoverState === "attached"
          ? uiText("daemonAttached")
          : uiText("daemonOnline")
        : uiText("daemonConnecting");
    }
  }

  // ---- Models & Thread List ----
  async function loadModels(explicitNodeId) {
    const targetNode = explicitNodeId !== undefined
      ? String(explicitNodeId || "").trim() : currentTargetCodexNodeId();
    if (targetNode !== currentTargetCodexNodeId()) return;
    const request = ++state.modelRequest;
    const key = targetSettingsKey(targetNode);
    state.modelOwner = key;
    try {
      const data = await apiFetch(withNodeQuery("/gateway/codex/models", targetNode));
      if (request !== state.modelRequest || key !== targetSettingsKey() || !matchesTargetNode(targetNode, data)) return;
      const list = Array.isArray(data.models) ? data.models : [];
      state.models = list;
      renderModelSelect();
    } catch (_) {}
  }

  function renderModelSelect(preferredModelId, syncReason) {
    const sel = $("cx-model-select");
    if (!sel) return;
    mountComposerPickersIfAvailable();
    const rawCur = preferredModelId !== undefined
      ? String(preferredModelId || "").trim()
      : String(sel.value || (state.activeThread && state.activeThread.model) || "").trim();
    const reason = syncReason || "models_loaded";

    if (state.modelPicker) {
      if (state.models.length === 0) {
        state.modelPicker.setOptions(
          [{ value: rawCur || "", label: rawCur || uiText("defaultModel") }],
          rawCur || ""
        );
        syncEffortPickerForModel(rawCur || "", { reason });
        return;
      }
      let matched = false;
      let defaultId = "";
      const pickerOpts = [];
      state.models.forEach((m) => {
        const val = m.model || m.id || "";
        if (!val) return;
        if (m.isDefault && !defaultId) defaultId = val;
        if (rawCur && val === rawCur) matched = true;
        pickerOpts.push({
          value: val,
          label: m.displayName || val,
          badge: m.isDefault ? (resolveEffectiveUILang() === "en" ? "Default" : "默认") : "",
          subtitle: m.description ? String(m.description) : "",
        });
      });
      let nextVal = rawCur;
      if (!matched && rawCur) {
        if (preferredModelId !== undefined || (state.activeThread && state.activeThread.model === rawCur)) {
          pickerOpts.unshift({ value: rawCur, label: rawCur });
          nextVal = rawCur;
        } else if (defaultId) {
          nextVal = defaultId;
        } else if (pickerOpts.length > 0) {
          nextVal = pickerOpts[0].value;
        }
      } else if (!matched && defaultId) {
        nextVal = defaultId;
      } else if (!nextVal && pickerOpts.length > 0) {
        nextVal = pickerOpts[0].value;
      }
      state.modelPicker.setOptions(pickerOpts, nextVal);
      syncEffortPickerForModel(nextVal, { reason });
      return;
    }

    sel.textContent = "";
    if (Array.isArray(sel.children)) sel.children.length = 0;
    if (Array.isArray(sel.options)) sel.options.length = 0;

    if (state.models.length === 0) {
      const opt = document.createElement("option");
      opt.value = rawCur || "";
      opt.textContent = rawCur || uiText("defaultModel");
      sel.appendChild(opt);
      sel.value = rawCur || "";
      return;
    }

    let matched = false;
    let defaultId = "";
    state.models.forEach((m) => {
      const val = m.model || m.id || "";
      if (!val) return;
      if (m.isDefault && !defaultId) defaultId = val;
      const opt = document.createElement("option");
      opt.value = val;
      opt.textContent = m.displayName || val;
      if (rawCur && val === rawCur) {
        opt.selected = true;
        matched = true;
      }
      sel.appendChild(opt);
    });

    let nextVal = rawCur;
    if (!matched && rawCur) {
      if (preferredModelId !== undefined || (state.activeThread && state.activeThread.model === rawCur)) {
        const custom = document.createElement("option");
        custom.value = rawCur;
        custom.textContent = rawCur;
        custom.selected = true;
        sel.insertBefore(custom, sel.firstChild);
        nextVal = rawCur;
      } else if (defaultId) {
        nextVal = defaultId;
      } else if (sel.options && sel.options.length > 0) {
        nextVal = sel.options[0].value;
      }
    } else if (!matched && defaultId) {
      nextVal = defaultId;
    } else if (!nextVal && sel.options && sel.options.length > 0) {
      nextVal = sel.options[0].value;
    }
    sel.value = nextVal;
    syncEffortPickerForModel(nextVal, { reason });
  }

  function parseGitBranch(gitInfo) {
    if (!gitInfo) return "";
    let obj = gitInfo;
    if (typeof gitInfo === "string") {
      try { obj = JSON.parse(gitInfo); } catch (_) { return ""; }
    }
    if (obj && typeof obj === "object") {
      return String(obj.branch || obj.headBranch || obj.ref || "").trim();
    }
    return "";
  }

  function shortenCwd(cwd) {
    const s = String(cwd || "").trim();
    if (!s) return resolveEffectiveUILang() === "en" ? "Unbound folder" : "未绑定目录";
    const m = /^\/Users\/[^/]+\/(.+)$/.exec(s) || /^\/home\/[^/]+\/(.+)$/.exec(s);
    if (m) return "~/" + m[1];
    return s;
  }

  function parseThreadTimestampMs(val) {
    if (!val) return 0;
    if (typeof val === "number") {
      return val < 1e12 ? val * 1000 : val;
    }
    const parsed = Date.parse(String(val));
    return Number.isNaN(parsed) ? 0 : parsed;
  }

  function formatRelativeShort(val) {
    const ms = parseThreadTimestampMs(val);
    if (!ms) return "";
    const sec = Math.max(0, Math.floor((Date.now() - ms) / 1000));
    const isEn = resolveEffectiveUILang() === "en";
    if (sec < 60) return isEn ? "Just now" : "刚刚";
    if (sec < 3600) return Math.floor(sec / 60) + (isEn ? "m ago" : " 分钟前");
    if (sec < 86400) return Math.floor(sec / 3600) + (isEn ? "h ago" : " 小时前");
    return Math.floor(sec / 86400) + (isEn ? "d ago" : " 天前");
  }

  const THREADS_REFRESH_COOLDOWN_MS = 180;
  let threadsRefreshInFlightPromise = null;
  let threadsRefreshPendingTrailing = false;
  let threadsRefreshPendingAutoSelect = false;
  let threadsRefreshCooldownTimer = null;
  let sidebarRenderQueued = false;

  function scheduleNextFrame(fn) {
    if (typeof requestAnimationFrame === "function") {
      return requestAnimationFrame(fn);
    }
    if (typeof window !== "undefined" && typeof window.requestAnimationFrame === "function") {
      return window.requestAnimationFrame(fn);
    }
    return setTimeout(fn, 16);
  }

  function scheduleSidebarRender() {
    if (sidebarRenderQueued) return;
    sidebarRenderQueued = true;
    scheduleNextFrame(() => {
      sidebarRenderQueued = false;
      renderThreadsSidebar();
    });
  }

  function recordThreadLiveWatermark(tid, nodeId, opts) {
    if (!tid || !opts) return;
    const key = (String(nodeId || "").trim() || "_") + "::" + tid;
    state.liveEventOrder += 1;
    const prev = state.threadLiveWatermarks.get(key) || {};
    const next = {
      order: state.liveEventOrder,
      seq: Math.max(Number(prev.seq || 0), Number(opts.seq || 0)),
      isRunning: typeof opts.isRunning === "boolean" ? opts.isRunning : prev.isRunning,
      activeTurnId: typeof opts.activeTurnId === "string" ? opts.activeTurnId : prev.activeTurnId,
      updatedAtMs: opts.updatedAtMs ? Math.max(Number(prev.updatedAtMs || 0), Number(opts.updatedAtMs)) : prev.updatedAtMs,
    };
    state.threadLiveWatermarks.set(key, next);
    if (state.threadLiveWatermarks.size > 512) {
      const oldest = state.threadLiveWatermarks.keys().next().value;
      if (oldest !== undefined) state.threadLiveWatermarks.delete(oldest);
    }
  }

  function updateThreadSummaryInPlace(threadId, patch, explicitNodeId) {
    const tid = rawThreadId(threadId);
    if (!tid) return false;
    const targetNode = String(explicitNodeId || "").trim();
    const opts = patch || {};
    let idx = -1;
    if (Array.isArray(state.threads)) {
      if (targetNode) {
        idx = state.threads.findIndex(
          (t) => t && rawThreadId(t.id) === tid && (!t.nodeId || String(t.nodeId).trim() === targetNode)
        );
      } else {
        const matches = [];
        state.threads.forEach((t, i) => {
          if (t && rawThreadId(t.id) === tid) matches.push(i);
        });
        if (matches.length === 1) idx = matches[0];
      }
    }
    const resolvedEntryNode = idx >= 0 ? String(state.threads[idx].nodeId || targetNode || "").trim() : targetNode;
    recordThreadLiveWatermark(tid, resolvedEntryNode, opts);
    if (idx < 0) return false;
    const entry = state.threads[idx];
    const entryNode = resolvedEntryNode;
    if (typeof opts.isRunning === "boolean") {
      entry.isRunning = opts.isRunning;
    }
    if (typeof opts.activeTurnId === "string") {
      entry.activeTurnId = opts.activeTurnId;
    }
    if (typeof opts.hasPendingApproval === "boolean") {
      entry.hasPendingApproval = opts.hasPendingApproval;
    } else {
      entry.hasPendingApproval = hasPendingApprovalForThread(tid, entryNode);
    }
    if (entry.isRunning || entry.hasPendingApproval) {
      const liveKey = makeTaskReadThreadKey(entry, entryNode);
      if (liveKey) state.liveRunningSeenKeys.add(liveKey);
    }
    if (opts.updatedAtMs) {
      const prevMs = parseThreadTimestampMs(entry.updatedAt);
      const nextMs = Number(opts.updatedAtMs) || Date.now();
      if (nextMs >= prevMs) {
        entry.updatedAt = nextMs;
      }
    }
    if (opts.promote && idx > 0) {
      state.threads.splice(idx, 1);
      state.threads.unshift(entry);
    }
    if (opts.immediateRender) {
      renderThreadsSidebar();
    } else {
      scheduleSidebarRender();
    }
    return true;
  }

  function persistThreadsSnapshotLocal(threadsList, explicitGw) {
    if (state.routeNodeConflict) return;
    try {
      const list = Array.isArray(threadsList) ? threadsList : [];
      const slim = [];
      for (let i = 0; i < list.length && slim.length < THREADS_SNAPSHOT_MAX_ITEMS; i++) {
        const t = list[i];
        if (!t || !t.id) continue;
        const tid = rawThreadId(t.id);
        if (!tid) continue;
        const branch = parseGitBranch(t.gitInfo);
        slim.push({
          id: tid,
          name: String(t.name || "").slice(0, 200),
          title: String(t.title || "").slice(0, 200),
          preview: String(t.preview || "").slice(0, 240),
          cwd: String(t.cwd || "").slice(0, 320),
          nodeId: String(t.nodeId || "").trim(),
          nodeName: String(t.nodeName || "").trim(),
          gitInfo: branch ? { branch } : undefined,
          isRunning: Boolean(t.isRunning),
          hasPendingApproval: Boolean(t.hasPendingApproval),
          activeTurnId: String(t.activeTurnId || ""),
          updatedAt: t.updatedAt || t.updatedAtMs || 0,
          createdAt: t.createdAt || 0,
        });
      }
      localStorage.setItem(
        threadsSnapshotStorageKey(explicitGw),
        JSON.stringify({ v: 1, savedAt: Date.now(), threads: slim })
      );
    } catch (_) {}
  }

  function hydrateThreadsSnapshotLocal(explicitGw) {
    if (state.threadsLoaded || (Array.isArray(state.threads) && state.threads.length > 0)) {
      return false;
    }
    try {
      const raw = localStorage.getItem(threadsSnapshotStorageKey(explicitGw));
      if (!raw) return false;
      const parsed = JSON.parse(raw);
      const rawArr = Array.isArray(parsed) ? parsed : (parsed && Array.isArray(parsed.threads) ? parsed.threads : null);
      if (!rawArr || rawArr.length === 0) return false;
      const hydrated = dedupeThreadsList(
        rawArr
          .filter((item) => item && typeof item === "object" && rawThreadId(item.id))
          .slice(0, THREADS_SNAPSHOT_MAX_ITEMS)
          .map((item) => Object.assign({}, item, { id: rawThreadId(item.id) }))
      );
      if (hydrated.length === 0) return false;
      hydrated.forEach((t) => {
        const tid = rawThreadId(t.id);
        const rowNode = String(t.nodeId || "").trim();
        if (tid && rowNode) recordThreadNode(tid, rowNode);
      });
      state.threads = hydrated;
      state.threadsFromCache = true;
      return true;
    } catch (_) {
      return false;
    }
  }

  function scheduleThreadsListRefresh() {
    if (threadsRefreshInFlightPromise || threadsRefreshCooldownTimer) {
      threadsRefreshPendingTrailing = true;
      return;
    }
    refreshThreadsList(false);
  }

  async function refreshThreadsList(autoSelectFirst) {
    if (threadsRefreshInFlightPromise) {
      threadsRefreshPendingTrailing = true;
      if (autoSelectFirst) threadsRefreshPendingAutoSelect = true;
      return threadsRefreshInFlightPromise;
    }
    threadsRefreshInFlightPromise = (async () => {
      try {
        const gateway = currentGatewayKey();
        const reqStartOrder = state.liveEventOrder;
        const wasFromCache = Boolean(state.threadsFromCache);
        const prevMap = new Map();
        if (!wasFromCache && Array.isArray(state.threads)) {
          state.threads.forEach((oldT) => {
            if (!oldT || !oldT.id) return;
            const k = (String(oldT.nodeId || "").trim() || "_") + "::" + rawThreadId(oldT.id);
            prevMap.set(k, oldT);
          });
        }
        const data = await apiFetch("/gateway/codex/threads?limit=50");
        if (gateway !== currentGatewayKey() || !Array.isArray(data?.threads)) return;
        const failed = new Set(Array.isArray(data.partialNodes) ? data.partialNodes : []);
        const retained = failed.size
          ? state.threads.filter(t => t && failed.has(String(t.nodeId || "").trim() || "local"))
          : [];
        const nextList = dedupeThreadsList(data.threads.concat(retained));
        nextList.forEach((t) => {
          if (t && t.id) {
            const tid = rawThreadId(t.id);
            const rowNode = String(t.nodeId || "").trim();
            if (rowNode) recordThreadNode(tid, rowNode);
            const prevKey = (rowNode || "_") + "::" + tid;
            const wm = state.threadLiveWatermarks.get(prevKey) || state.threadLiveWatermarks.get("_::" + tid) || null;
            if (wm && wm.order > reqStartOrder) {
              if (typeof wm.isRunning === "boolean") t.isRunning = wm.isRunning;
              if (typeof wm.activeTurnId === "string") t.activeTurnId = wm.activeTurnId;
              if (wm.updatedAtMs && wm.updatedAtMs > getThreadCompletedMs(t)) {
                t.updatedAt = wm.updatedAtMs;
              }
            } else {
              const prevEntry = prevMap.get(prevKey);
              if (prevEntry) {
                const prevTs = getThreadCompletedMs(prevEntry);
                const nextTs = getThreadCompletedMs(t);
                if (prevTs > 0 && nextTs > 0 && prevTs > nextTs) {
                  t.isRunning = prevEntry.isRunning;
                  t.activeTurnId = prevEntry.activeTurnId;
                  t.updatedAt = prevEntry.updatedAt;
                }
              }
            }
            if (hasPendingApprovalForThread(tid, rowNode)) t.hasPendingApproval = true;
            if (t.isRunning || t.hasPendingApproval) {
              const liveKey = makeTaskReadThreadKey(t, rowNode);
              if (liveKey) state.liveRunningSeenKeys.add(liveKey);
            }
          }
        });
        state.threads = nextList;
        state.threadsLoaded = true;
        state.threadsFromCache = false;
        // A partial read must not evict the missing nodes from the bounded disk snapshot.
        persistThreadsSnapshotLocal(retained.length ? retained.concat(data.threads) : nextList);
        if (!state.newThreadCwd && state.threads.length > 0 && !state.routeNodeConflict) {
          const pinnedNewNode = String(state.newThreadNodeId || "").trim();
          const targetNewNode = String(pinnedNewNode || state.activeNodeId || "").trim();
          let cand = state.threads.find((t) => {
            if (!t || !t.cwd) return false;
            if (!targetNewNode) return true;
            const tNode = String(t.nodeId || "").trim();
            if (tNode) return tNode === targetNewNode;
            return !pinnedNewNode && state.seenNodeIds.size <= 1
              ? true
              : targetNewNode === "local" && !state.hasMultiNode;
          });
          if (!cand && !pinnedNewNode) {
            cand = state.threads.find((t) => t && t.cwd) || null;
          }
          if (cand && cand.cwd) {
            const wasBoundNew = !state.activeThreadId && !state.pendingSwitchDetail && state.composerReady;
            if (wasBoundNew) archiveCurrentComposerBeforeSwitch();
            state.newThreadCwd = stripNodeHintFromPath(cand.cwd);
            const candNode = String(cand.nodeId || targetNewNode || "").trim();
            if (!state.newThreadNodeId && cand.nodeId) {
              state.newThreadNodeId = String(cand.nodeId).trim();
            }
            state.newThreadCwdNodeId = candNode;
            updateNewThreadHeaderAndLabels();
            if (wasBoundNew && state.composerBoundScope !== currentCompositeScopeKey()) {
              bindComposerToCurrentScope(state.switchGeneration);
              loadDraftForCurrentScope(state.switchGeneration);
            }
          }
        }
        renderThreadsSidebar();
      } catch (_) {
        state.threadsLoaded = true;
        renderThreadsSidebar();
      } finally {
        threadsRefreshInFlightPromise = null;
        if (!threadsRefreshCooldownTimer) {
          threadsRefreshCooldownTimer = setTimeout(() => {
            threadsRefreshCooldownTimer = null;
            if (threadsRefreshPendingTrailing) {
              const autoSel = threadsRefreshPendingAutoSelect;
              threadsRefreshPendingTrailing = false;
              threadsRefreshPendingAutoSelect = false;
              if (state.codexStatus && state.codexStatus.healthy === false) {
                state.pendingResyncOnHealthy = true;
                return;
              }
              refreshThreadsList(autoSel);
            }
          }, THREADS_REFRESH_COOLDOWN_MS);
        }
      }
    })();
    return threadsRefreshInFlightPromise;
  }

  function getThreadCompletedMs(t) {
    if (!t || typeof t !== "object") return 0;
    return Math.max(
      parseThreadTimestampMs(t.updatedAt),
      parseThreadTimestampMs(t.updatedAtMs),
      parseThreadTimestampMs(t.createdAt),
      parseThreadTimestampMs(t.createdAtMs)
    );
  }

  function makeTaskReadThreadKey(tOrId, explicitNodeId) {
    const isObj = Boolean(tOrId && typeof tOrId === "object");
    const tid = rawThreadId(isObj ? tOrId.id : tOrId);
    if (!tid) return "";
    const nodePart =
      String(explicitNodeId || (isObj && tOrId.nodeId) || "").trim() ||
      getKnownThreadNodeId(tid) ||
      "local";
    return nodePart + "::" + tid;
  }

  function dedupeThreadsList(rawList) {
    if (!Array.isArray(rawList) || rawList.length === 0) return [];
    const out = [];
    const indexByKey = new Map();
    for (let i = 0; i < rawList.length; i++) {
      const item = rawList[i];
      if (!item || !item.id) continue;
      const key = (String(item.nodeId || "").trim() || "local") + "::" + rawThreadId(item.id);
      const ts = getThreadCompletedMs(item);
      if (!indexByKey.has(key)) {
        indexByKey.set(key, { idx: out.length, ts });
        out.push(item);
      } else {
        const prev = indexByKey.get(key);
        if (ts >= prev.ts) {
          out[prev.idx] = item;
          prev.ts = ts;
        }
      }
    }
    return out;
  }

  function ensureTaskReadsLocalLoaded() {
    if (state.taskReadsLoaded) return;
    state.taskReadsLoaded = true;
    try {
      const raw = localStorage.getItem(LS_TASK_READS);
      if (!raw) return;
      const parsed = JSON.parse(raw);
      if (!parsed || typeof parsed !== "object") return;
      if (Number(parsed.baselineMs) > 0 && Number(parsed.baselineMs) > state.taskReadsBaselineMs) {
        state.taskReadsBaselineMs = Math.round(Number(parsed.baselineMs));
      }
      if (parsed.reads && typeof parsed.reads === "object") {
        for (const [k, v] of Object.entries(parsed.reads)) {
          if (!k || !v || typeof v !== "object") continue;
          const clickedAt = Math.max(0, Math.round(Number(v.clickedAt) || 0));
          const completedMs = Math.max(0, Math.round(Number(v.completedMs) || 0));
          if (clickedAt <= 0 && completedMs <= 0) continue;
          const prev = state.taskReads.get(k);
          state.taskReads.set(k, {
            clickedAt: Math.max((prev && prev.clickedAt) || 0, clickedAt),
            completedMs: Math.max((prev && prev.completedMs) || 0, completedMs),
          });
        }
      }
    } catch (_) {}
  }

  function persistTaskReadsLocal() {
    try {
      const entries = Array.from(state.taskReads.entries());
      entries.sort((a, b) => {
        const aTs = Math.max((a[1] && a[1].clickedAt) || 0, (a[1] && a[1].completedMs) || 0);
        const bTs = Math.max((b[1] && b[1].clickedAt) || 0, (b[1] && b[1].completedMs) || 0);
        return bTs - aTs;
      });
      const capped = entries.slice(0, 200);
      if (entries.length > 200) {
        state.taskReads.clear();
        capped.forEach(([k, v]) => state.taskReads.set(k, v));
      }
      const readsObj = {};
      capped.forEach(([k, v]) => {
        readsObj[k] = {
          clickedAt: Math.max(0, Math.round(Number(v && v.clickedAt) || 0)),
          completedMs: Math.max(0, Math.round(Number(v && v.completedMs) || 0)),
        };
      });
      localStorage.setItem(
        LS_TASK_READS,
        JSON.stringify({
          baselineMs: state.taskReadsBaselineMs || 0,
          reads: readsObj,
          updatedAt: Date.now(),
        })
      );
    } catch (_) {}
  }

  async function syncTaskReadsFromServer() {
    ensureTaskReadsLocalLoaded();
    let needPush = false;
    const localDiffToPush = {};
    try {
      const remote = await apiFetch("/gateway/codex/task-reads");
      const remoteBaseline = remote && Number(remote.baselineMs) > 0 ? Math.round(Number(remote.baselineMs)) : 0;
      if (remoteBaseline > 0) {
        if (state.taskReadsBaselineMs <= 0 || remoteBaseline < state.taskReadsBaselineMs) {
          state.taskReadsBaselineMs = remoteBaseline;
        }
      } else if (state.taskReadsBaselineMs <= 0) {
        state.taskReadsBaselineMs = Date.now() - 24 * 60 * 60 * 1000;
        needPush = true;
      } else {
        needPush = true;
      }
      const remoteReads = remote && remote.reads && typeof remote.reads === "object" ? remote.reads : {};
      for (const [k, v] of Object.entries(remoteReads)) {
        if (!k || !v || typeof v !== "object") continue;
        const rClick = Math.max(0, Math.round(Number(v.clickedAt) || 0));
        const rComp = Math.max(0, Math.round(Number(v.completedMs) || 0));
        const prev = state.taskReads.get(k);
        state.taskReads.set(k, {
          clickedAt: Math.max((prev && prev.clickedAt) || 0, rClick),
          completedMs: Math.max((prev && prev.completedMs) || 0, rComp),
        });
      }
      for (const [k, localV] of state.taskReads.entries()) {
        const remV = remoteReads[k];
        const remClick = remV ? Math.max(0, Math.round(Number(remV.clickedAt) || 0)) : 0;
        const remComp = remV ? Math.max(0, Math.round(Number(remV.completedMs) || 0)) : 0;
        if ((localV.clickedAt || 0) > remClick || (localV.completedMs || 0) > remComp) {
          localDiffToPush[k] = {
            clickedAt: localV.clickedAt || 0,
            completedMs: localV.completedMs || 0,
          };
          needPush = true;
        }
      }
      persistTaskReadsLocal();
      if (needPush) {
        const putBody = { baselineMs: state.taskReadsBaselineMs };
        if (Object.keys(localDiffToPush).length > 0) {
          putBody.reads = localDiffToPush;
        }
        await apiFetch("/gateway/codex/task-reads", {
          method: "PUT",
          body: putBody,
        }).catch(() => {});
      }
    } catch (_) {
      if (state.taskReadsBaselineMs <= 0) {
        state.taskReadsBaselineMs = Date.now() - 24 * 60 * 60 * 1000;
        persistTaskReadsLocal();
      }
    }
    renderThreadsSidebar();
  }

  function findThreadSummaryForRead(threadOrId, explicitNodeId) {
    if (threadOrId && typeof threadOrId === "object" && threadOrId.id) {
      return threadOrId;
    }
    const tid = rawThreadId(threadOrId);
    if (!tid) return null;
    const targetNode = String(explicitNodeId || "").trim();
    if (Array.isArray(state.threads)) {
      const hit = state.threads.find((item) => {
        if (!item || rawThreadId(item.id) !== tid) return false;
        if (!targetNode) return true;
        const itemNode = String(item.nodeId || "").trim();
        return !itemNode || itemNode === targetNode;
      });
      if (hit) return hit;
    }
    if (state.activeThread && rawThreadId(state.activeThread.id) === tid) {
      return state.activeThread;
    }
    return null;
  }

  function recordCompletedTaskRead(threadOrId, explicitNodeId) {
    ensureTaskReadsLocalLoaded();
    const thread = findThreadSummaryForRead(threadOrId, explicitNodeId);
    if (!thread) return false;
    const flags = getThreadLiveFlags(thread);
    if (flags.isRun || flags.hasAppr) return false;
    const key = makeTaskReadThreadKey(thread, explicitNodeId || flags.rowNodeId);
    if (!key) return false;
    const now = Date.now();
    const completedMs = getThreadCompletedMs(thread) || now;
    const existing = state.taskReads.get(key);
    if (
      existing &&
      existing.clickedAt > 0 &&
      Math.abs((existing.completedMs || 0) - completedMs) <= 2000
    ) {
      return false;
    }
    const nextEntry = {
      clickedAt: now,
      completedMs: Math.max(completedMs, (existing && existing.completedMs) || 0),
    };
    state.taskReads.set(key, nextEntry);
    persistTaskReadsLocal();
    renderThreadsSidebar();
    apiFetch("/gateway/codex/task-reads", {
      method: "PUT",
      body: {
        threadKey: key,
        clickedAt: nextEntry.clickedAt,
        completedMs: nextEntry.completedMs,
        baselineMs: state.taskReadsBaselineMs || 0,
      },
    }).catch(() => {});
    return true;
  }

  function getCompletedTaskDismissMinutes() {
    if (typeof window !== "undefined" && window.AgyUIPrefs) {
      const snap =
        typeof window.AgyUIPrefs.getPrefs === "function"
          ? window.AgyUIPrefs.getPrefs()
          : typeof window.AgyUIPrefs.getState === "function"
          ? window.AgyUIPrefs.getState()
          : null;
      if (
        snap &&
        typeof snap.completedTaskDismissMinutes === "number" &&
        Number.isFinite(snap.completedTaskDismissMinutes)
      ) {
        return Math.max(-1, Math.min(1440, Math.round(snap.completedTaskDismissMinutes)));
      }
    }
    try {
      const raw = localStorage.getItem("mgy_ui_prefs_v1");
      if (raw) {
        const parsed = JSON.parse(raw);
        if (
          parsed &&
          typeof parsed.completedTaskDismissMinutes === "number" &&
          Number.isFinite(parsed.completedTaskDismissMinutes)
        ) {
          return Math.max(-1, Math.min(1440, Math.round(parsed.completedTaskDismissMinutes)));
        }
      }
    } catch (_) {}
    return 30;
  }

  function classifyCompletedTaskState(t, nowMs, dismissMinutes) {
    const key = makeTaskReadThreadKey(t);
    const completedMs = getThreadCompletedMs(t);
    const entry = key ? state.taskReads.get(key) : null;
    const isReadForCurrent = Boolean(
      entry &&
        entry.clickedAt > 0 &&
        !(completedMs > 0 && completedMs > (entry.completedMs || 0) + 2000)
    );
    if (!isReadForCurrent) {
      const beforeBaseline =
        state.taskReadsBaselineMs > 0 &&
        completedMs > 0 &&
        completedMs < state.taskReadsBaselineMs &&
        !(key && state.liveRunningSeenKeys.has(key));
      if (beforeBaseline) {
        return { visibleInTasks: false, readState: "historical", remainMs: Infinity };
      }
      return { visibleInTasks: true, readState: "unread", remainMs: Infinity };
    }
    if (dismissMinutes === 0) {
      return { visibleInTasks: false, readState: "read", remainMs: 0 };
    }
    if (dismissMinutes < 0) {
      return { visibleInTasks: true, readState: "read", remainMs: Infinity };
    }
    const remainMs = entry.clickedAt + dismissMinutes * 60000 - nowMs;
    if (remainMs > 0) {
      return { visibleInTasks: true, readState: "read", remainMs };
    }
    return { visibleInTasks: false, readState: "read", remainMs: 0 };
  }

  function ensureCollapsedProjectsLoaded() {
    if (state.expandedProjectsLoaded) return;
    state.expandedProjectsLoaded = true;
    state.collapsedProjectsLoaded = true;
    try {
      const raw = localStorage.getItem(LS_EXPANDED_PROJECTS);
      if (raw) {
        const arr = JSON.parse(raw);
        if (Array.isArray(arr)) {
          arr.forEach((k) => {
            if (typeof k === "string" && k) state.expandedProjects.add(k);
          });
        }
      }
    } catch (_) {}
  }

  function persistCollapsedProjects() {
    try {
      localStorage.setItem(LS_EXPANDED_PROJECTS, JSON.stringify(Array.from(state.expandedProjects)));
    } catch (_) {}
  }

  function syncProjectsExpandToggleUI() {
    const btn = $("cx-projects-expand-toggle");
    if (!btn) return;
    const isProjectsTab = state.sidebarTab === "projects";
    if (btn.classList) btn.classList.toggle("hidden", !isProjectsTab);
    if (!isProjectsTab) return;
    const keys = Array.isArray(state.lastOrderedProjectKeys) ? state.lastOrderedProjectKeys : [];
    const anyExpanded = keys.length > 0
      ? keys.some((k) => state.expandedProjects.has(k))
      : state.expandedProjects.size > 0;
    if (btn.classList) btn.classList.toggle("is-expanded", anyExpanded);
    if (typeof btn.setAttribute === "function") {
      btn.setAttribute("aria-expanded", anyExpanded ? "true" : "false");
    }
    const label = anyExpanded ? uiText("collapseAllProjects") : uiText("expandAllProjects");
    setTip(btn, label);
    if (typeof btn.setAttribute === "function") btn.setAttribute("aria-label", label);
  }

  function toggleAllProjectsExpanded() {
    ensureCollapsedProjectsLoaded();
    const keys = Array.isArray(state.lastOrderedProjectKeys) ? state.lastOrderedProjectKeys : [];
    const anyExpanded = keys.length > 0
      ? keys.some((k) => state.expandedProjects.has(k))
      : state.expandedProjects.size > 0;
    if (anyExpanded) {
      state.expandedProjects.clear();
    } else {
      keys.forEach((k) => {
        if (k) state.expandedProjects.add(k);
      });
    }
    persistCollapsedProjects();
    state.lastSidebarRenderSig = "";
    renderThreadsSidebar();
    syncProjectsExpandToggleUI();
  }

  function getThreadLiveFlags(t) {
    const tid = rawThreadId(t && t.id);
    const rowNodeId = String((t && t.nodeId) || "").trim();
    const isSelected =
      Boolean(tid) &&
      tid === state.activeThreadId &&
      (!state.activeThreadNodeId || !rowNodeId || rowNodeId === state.activeThreadNodeId);
    const hasAppr = Boolean(t && t.hasPendingApproval) || (tid ? hasPendingApprovalForThread(tid, rowNodeId) : false);
    const isRun =
      Boolean(t && t.isRunning) ||
      (isSelected && Boolean(state.activeThread && state.activeThread.isRunning));
    return { tid, rowNodeId, isSelected, hasAppr, isRun };
  }

  function createTaskSpinnerElement() {
    const spinner = document.createElement("span");
    spinner.className = "cx-task-spinner";
    spinner.setAttribute("aria-hidden", "true");
    spinner.setAttribute("data-testid", "status-loading-spinner");
    for (let i = 0; i < 4; i++) {
      const spDot = document.createElement("span");
      spDot.className = "cx-task-spinner-dot";
      spDot.setAttribute("data-agent-state-dot", "");
      spinner.appendChild(spDot);
    }
    return spinner;
  }

  function buildSingleLineThreadRow(t, hiddenByCollapse) {
    const { tid, rowNodeId, isSelected, hasAppr, isRun } = getThreadLiveFlags(t);
    const row = document.createElement("div");
    row.className =
      "cx-thread-item" +
      (isSelected ? " is-selected" : "") +
      (hiddenByCollapse ? " hidden" : "");
    if (row.classList) {
      row.classList.add("cx-thread-item");
      if (isSelected) row.classList.add("is-selected");
      if (hiddenByCollapse) row.classList.add("hidden");
    }
    row.setAttribute("data-thread-id", tid);
    if (rowNodeId) {
      row.setAttribute("data-node-id", rowNodeId);
    }

    const top = document.createElement("div");
    top.className = "cx-thread-item-top";

    const cleanedTitle = cleanThreadTitle(t.name || t.title || t.preview || uiText("unnamedTask"));
    const nameEl = document.createElement("div");
    nameEl.className = "cx-thread-item-name";
    nameEl.textContent = cleanedTitle;
    setTip(nameEl, cleanedTitle);

    top.appendChild(nameEl);
    row.appendChild(top);

    const foot = document.createElement("div");
    foot.className = "cx-thread-item-foot";

    if (isRun || hasAppr) {
      const dot = document.createElement("span");
      dot.className = "cx-thread-status-dot " + (hasAppr ? "is-approval" : "is-running");
      foot.appendChild(dot);
    }

    if (isRun && !hasAppr) {
      foot.appendChild(createTaskSpinnerElement());
    } else {
      const timeEl = document.createElement("span");
      timeEl.className = "cx-thread-time";
      timeEl.textContent = formatRelativeShort(t.updatedAt || t.updatedAtMs || t.createdAt);
      foot.appendChild(timeEl);
    }
    row.appendChild(foot);

    let suppressNextClick = false;
    row.addEventListener("click", (e) => {
      if (suppressNextClick) {
        suppressNextClick = false;
        if (e && typeof e.preventDefault === "function") e.preventDefault();
        return;
      }
      recordCompletedTaskRead(t, rowNodeId);
      selectThread(tid, true, rowNodeId);
      closeMobileDrawer();
    });
    row.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      openThreadContextMenu(tid, e.clientX, e.clientY, rowNodeId);
    });
    bindTouchLongPress(row, (x, y) => {
      suppressNextClick = true;
      openThreadContextMenu(tid, x, y, rowNodeId);
    });
    return row;
  }

  function setSidebarTab(nextTab) {
    const norm = nextTab === "tasks" || nextTab === "completed" || nextTab === "projects" ? nextTab : "tasks";
    state.sidebarTab = norm;
    const sbTabs = $("cx-sidebar-tabs");
    if (sbTabs && typeof sbTabs.querySelectorAll === "function") {
      Array.from(sbTabs.querySelectorAll("[data-sidebar-tab]") || []).forEach((b) => {
        const on = b.getAttribute("data-sidebar-tab") === norm;
        if (b.classList) b.classList.toggle("is-active", on);
        if (b.setAttribute) b.setAttribute("aria-selected", String(on));
      });
    }
    syncProjectsExpandToggleUI();
  }

  function buildTaskThreadRow(t, rowOpts) {
    const { tid, rowNodeId, isSelected, hasAppr, isRun } = getThreadLiveFlags(t);
    const tabMode = (rowOpts && rowOpts.tabMode) || "tasks";
    const readState = (rowOpts && rowOpts.readState) || "unread";
    const isReadRow = tabMode === "tasks" && !isRun && !hasAppr && readState === "read";
    const isEnRow = resolveEffectiveUILang() === "en";
    const row = document.createElement("div");
    row.className =
      "cx-thread-item cx-task-row" +
      (isSelected ? " is-selected" : "") +
      (isReadRow ? " is-read" : "");
    if (row.classList) {
      row.classList.add("cx-thread-item", "cx-task-row");
      if (isSelected) row.classList.add("is-selected");
      if (isReadRow) row.classList.add("is-read");
    }
    row.setAttribute("data-thread-id", tid);
    if (rowNodeId) {
      row.setAttribute("data-node-id", rowNodeId);
    }

    if (hasAppr || isRun || (tabMode === "tasks" && readState === "unread")) {
      const dot = document.createElement("span");
      dot.className =
        "cx-thread-status-dot " +
        (hasAppr ? "is-approval" : isRun ? "is-running" : "is-unread");
      row.appendChild(dot);
    }

    const body = document.createElement("div");
    body.className = "cx-task-row-body";

    const top = document.createElement("div");
    top.className = "cx-thread-item-top";

    const cleanedTitle = cleanThreadTitle(t.name || t.title || t.preview || uiText("unnamedTask"));
    const nameEl = document.createElement("div");
    nameEl.className = "cx-thread-item-name";
    nameEl.textContent = cleanedTitle;
    setTip(nameEl, cleanedTitle);
    top.appendChild(nameEl);
    body.appendChild(top);

    const meta = document.createElement("div");
    meta.className = "cx-task-row-meta";
    const cwdClean = stripNodeHintFromPath(t.cwd || "");
    const projectBase = cwdClean
      ? cwdClean.split("/").filter(Boolean).pop() || shortenCwd(cwdClean)
      : uiText("workspaceShort");
    setTip(meta, cwdClean || projectBase);

    const projSpan = document.createElement("span");
    projSpan.className = "cx-task-project";
    projSpan.textContent = projectBase;
    meta.appendChild(projSpan);

    const makeSep = () => {
      const sep = document.createElement("span");
      sep.setAttribute("aria-hidden", "true");
      sep.textContent = "·";
      return sep;
    };

    if (hasAppr) {
      meta.appendChild(makeSep());
      const waitTag = document.createElement("span");
      waitTag.className = "cx-task-wait-tag";
      waitTag.textContent = isEnRow ? "Awaiting approval" : "等待处理";
      meta.appendChild(waitTag);
    }

    meta.appendChild(makeSep());
    const timeEl = document.createElement("span");
    timeEl.className = "cx-thread-time";
    timeEl.textContent = formatRelativeShort(t.updatedAt || t.updatedAtMs || t.createdAt);
    meta.appendChild(timeEl);

    if (rowNodeId && (state.hasMultiNode || rowNodeId !== "local")) {
      meta.appendChild(makeSep());
      const nodeSpan = document.createElement("span");
      nodeSpan.className = "cx-task-node";
      nodeSpan.textContent = String(t.nodeName || rowNodeId).trim();
      meta.appendChild(nodeSpan);
    }

    body.appendChild(meta);
    row.appendChild(body);

    if (isRun && !hasAppr) {
      const actions = document.createElement("div");
      actions.className = "cx-task-row-actions";
      actions.appendChild(createTaskSpinnerElement());
      row.appendChild(actions);
    }

    let suppressNextClick = false;
    row.addEventListener("click", (e) => {
      if (suppressNextClick) {
        suppressNextClick = false;
        if (e && typeof e.preventDefault === "function") e.preventDefault();
        return;
      }
      recordCompletedTaskRead(t, rowNodeId);
      selectThread(tid, true, rowNodeId);
      closeMobileDrawer();
    });
    row.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      openThreadContextMenu(tid, e.clientX, e.clientY, rowNodeId);
    });
    bindTouchLongPress(row, (x, y) => {
      suppressNextClick = true;
      openThreadContextMenu(tid, x, y, rowNodeId);
    });
    return row;
  }

  function buildTaskSectionBlock(sectionKey, labelText, items) {
    const sec = document.createElement("div");
    sec.className = "cx-group-block cx-task-section";
    if (sec.classList) sec.classList.add("cx-group-block", "cx-task-section");
    sec.setAttribute("data-task-section", sectionKey);

    const hdr = document.createElement("div");
    hdr.className = "cx-task-section-hdr";
    const titleSpan = document.createElement("span");
    titleSpan.textContent = labelText;
    const countSpan = document.createElement("span");
    countSpan.className = "cx-task-section-count";
    countSpan.textContent = String(items.length);
    hdr.append(titleSpan, countSpan);
    sec.appendChild(hdr);

    items.forEach((entry) => {
      const t = entry && entry.thread ? entry.thread : entry;
      const readState = (entry && entry.readState) || "unread";
      sec.appendChild(buildTaskThreadRow(t, { tabMode: "tasks", readState }));
    });
    return sec;
  }

  function buildSidebarRenderSignature(tabMode, isEn, q, threadsList, runningItems, visibleCompletedItems) {
    const showLoadingPlaceholder = !state.threadsLoaded && threadsList.length === 0 && !q;
    const baseParts = [
      tabMode,
      isEn ? "en" : "zh",
      q,
      showLoadingPlaceholder ? "loading" : "content",
      state.activeThreadId || "",
      state.activeThreadNodeId || "",
      state.hasMultiNode ? "1" : "0",
      Array.from(state.expandedProjects).sort().join(","),
    ];
    const itemSig = (t, extra) => {
      const flags = getThreadLiveFlags(t);
      const title = cleanThreadTitle(t.name || t.title || t.preview || uiText("unnamedTask"));
      const rel = formatRelativeShort(t.updatedAt || t.updatedAtMs || t.createdAt);
      const cwd = stripNodeHintFromPath(t.cwd || "");
      const br = parseGitBranch(t.gitInfo);
      return [
        flags.tid,
        flags.rowNodeId,
        String(t.nodeName || "").trim(),
        title,
        cwd,
        br,
        flags.isSelected ? "1" : "0",
        flags.isRun ? "1" : "0",
        flags.hasAppr ? "1" : "0",
        rel,
        extra || "",
      ].join("|");
    };
    if (tabMode === "tasks") {
      return (
        baseParts.join("::") +
        "##R:" +
        runningItems.map((e) => itemSig(e.thread, e.readState)).join(";;") +
        "##C:" +
        visibleCompletedItems.map((e) => itemSig(e.thread, e.readState)).join(";;")
      );
    }
    const projCacheSig =
      tabMode === "projects" && Array.isArray(state.projectsCache)
        ? "##P:" + state.projectsCache.map((p) => (p ? (p.path || p.uri || "") + "|" + (p.alias || p.name || "") : "")).join(";;")
        : "";
    return (
      baseParts.join("::") +
      "##L:" +
      threadsList.map((t) => (t ? itemSig(t, "") : "")).join(";;") +
      projCacheSig
    );
  }

  function buildThreadsLoadingPlaceholder() {
    const wrap = document.createElement("div");
    wrap.className = "cx-threads-loading";
    wrap.setAttribute("role", "status");
    const spinner = document.createElement("span");
    spinner.className = "cx-task-spinner";
    spinner.setAttribute("aria-hidden", "true");
    for (let i = 0; i < 4; i++) {
      const spDot = document.createElement("span");
      spDot.className = "cx-task-spinner-dot";
      spinner.appendChild(spDot);
    }
    const txt = document.createElement("span");
    txt.textContent = uiText("loadingTasks");
    wrap.append(spinner, txt);
    return wrap;
  }

  function renderThreadsSidebar() {
    ensureCollapsedProjectsLoaded();
    ensureTaskReadsLocalLoaded();
    if (state.taskDismissTimerId !== null) {
      clearTimeout(state.taskDismissTimerId);
      state.taskDismissTimerId = null;
    }

    const threadsList = dedupeThreadsList(state.threads);
    const nowMs = Date.now();
    const dismissMinutes = getCompletedTaskDismissMinutes();
    const q = (state.searchQuery || "").trim().toLowerCase();
    const isEn = resolveEffectiveUILang() === "en";
    const matchesQuery = (t) => {
      if (!q) return true;
      const hay = [
        t.name || "",
        t.title || "",
        t.preview || "",
        cleanThreadTitle(t.name || t.title || t.preview || ""),
        t.cwd || "",
        t.nodeName || "",
        t.nodeId || "",
        parseGitBranch(t.gitInfo),
      ]
        .join(" ")
        .toLowerCase();
      return hay.includes(q);
    };

    let totalVisibleTasksCount = 0;
    let minExpiryRemainMs = Infinity;
    const runningItems = [];
    const visibleCompletedItems = [];

    threadsList.forEach((t) => {
      if (!t) return;
      const rowNodeId = String(t.nodeId || "").trim();
      if (rowNodeId) observeNodeId(rowNodeId);
      const flags = getThreadLiveFlags(t);
      const matches = matchesQuery(t);
      if (flags.isRun || flags.hasAppr) {
        const liveKey = makeTaskReadThreadKey(t, rowNodeId);
        if (liveKey) state.liveRunningSeenKeys.add(liveKey);
        totalVisibleTasksCount += 1;
        if (matches) runningItems.push({ thread: t, readState: "running" });
      } else {
        const cls = classifyCompletedTaskState(t, nowMs, dismissMinutes);
        if (cls.visibleInTasks) {
          totalVisibleTasksCount += 1;
          if (Number.isFinite(cls.remainMs) && cls.remainMs > 0) {
            minExpiryRemainMs = Math.min(minExpiryRemainMs, cls.remainMs);
          }
          if (matches) {
            visibleCompletedItems.push({ thread: t, readState: cls.readState });
          }
        }
      }
    });

    if (Number.isFinite(minExpiryRemainMs) && minExpiryRemainMs > 0) {
      const delayMs = Math.max(10, Math.min(Math.ceil(minExpiryRemainMs), 60000));
      state.taskDismissTimerId = setTimeout(() => {
        state.taskDismissTimerId = null;
        renderThreadsSidebar();
      }, delayMs);
    }

    const countEl = $("cx-tab-count-tasks");
    if (countEl) {
      countEl.textContent = totalVisibleTasksCount > 0 ? String(totalVisibleTasksCount) : "";
    }

    const container = $("cx-thread-groups");
    if (!container) return;

    const tabMode = state.sidebarTab || "tasks";
    const nextSig = buildSidebarRenderSignature(
      tabMode,
      isEn,
      q,
      threadsList,
      runningItems,
      visibleCompletedItems
    );
    const hasRenderedChildren =
      (container.children && container.children.length > 0) ||
      Boolean(container.firstChild);
    if (hasRenderedChildren && state.lastSidebarRenderSig === nextSig) {
      return;
    }
    state.lastSidebarRenderSig = nextSig;
    clearElementChildren(container);

    if (!state.threadsLoaded && threadsList.length === 0 && !q) {
      container.appendChild(buildThreadsLoadingPlaceholder());
      return;
    }

    if (tabMode === "tasks") {
      if (runningItems.length === 0 && visibleCompletedItems.length === 0) {
        const empty = document.createElement("div");
        empty.className = "cx-threads-empty";
        empty.textContent = q
          ? (isEn ? "No matching project threads" : "没有匹配的本地项目线程")
          : (isEn ? "No running or unread completed tasks" : "暂无进行中或未查看的已完成任务");
        container.appendChild(empty);
        return;
      }
      if (runningItems.length > 0) {
        container.appendChild(
          buildTaskSectionBlock("running", isEn ? "In Progress" : "进行中", runningItems)
        );
      }
      if (visibleCompletedItems.length > 0) {
        container.appendChild(
          buildTaskSectionBlock("completed", isEn ? "Completed" : "已完成", visibleCompletedItems)
        );
      }
      return;
    }

    const filtered = threadsList.filter((t) => {
      if (!t) return false;
      const flags = getThreadLiveFlags(t);
      if (tabMode === "completed" && (flags.isRun || flags.hasAppr)) return false;
      return matchesQuery(t);
    });

    if (tabMode === "completed") {
      if (filtered.length === 0) {
        const empty = document.createElement("div");
        empty.className = "cx-threads-empty";
        empty.textContent = q
          ? (isEn ? "No matching project threads" : "没有匹配的本地项目线程")
          : (isEn ? "No completed project threads yet" : "暂无已完成项目线程");
        container.appendChild(empty);
        return;
      }
      const listBlock = document.createElement("div");
      listBlock.className = "cx-group-block";
      filtered.forEach((t) => {
        listBlock.appendChild(buildTaskThreadRow(t, { tabMode: "completed", readState: "read" }));
      });
      container.appendChild(listBlock);
      return;
    }

    // Projects tab: formal /gateway/projects merged with grouped threads

    if (!Array.isArray(state.projectsCache) && !state.projectsInFlight) {
      fetchProjectsForPicker(false).then(() => {
        if (state.sidebarTab === "projects") renderThreadsSidebar();
      });
    }

    // Group by (nodeId, normalized cwd) preserving order of most-recent thread in each group
    const groupsMap = new Map();
    const noProjectGroups = [];
    const ensureGroup = (rowNodeId, rawCwd, nodeNameHint, preferredLabel) => {
      const normNode = String(rowNodeId || "").trim();
      const isNoProj = !rawCwd || isNoProjectCwd(rawCwd);
      const normCwd = isNoProj ? NO_PROJECT_CWD : normalizeWorkspacePathForCompare(rawCwd);
      const key = (normNode ? normNode + "::" : "") + (normCwd || NO_PROJECT_CWD);
      if (!groupsMap.has(key)) {
        const g = {
          key,
          nodeId: normNode,
          nodeName: String(nodeNameHint || "").trim(),
          cwd: normCwd,
          isNoProject: isNoProj,
          preferredLabel: String(preferredLabel || "").trim(),
          branch: "",
          hasRunning: false,
          latestAtMs: 0,
          items: [],
        };
        groupsMap.set(key, g);
        if (isNoProj) noProjectGroups.push(g);
      }
      const existing = groupsMap.get(key);
      if (preferredLabel && !existing.preferredLabel) {
        existing.preferredLabel = String(preferredLabel).trim();
      }
      if (nodeNameHint && !existing.nodeName) {
        existing.nodeName = String(nodeNameHint).trim();
      }
      return existing;
    };

    const normalizeThreadTsMs = (t) => {
      const candidates = [t && t.updatedAtMs, t && t.updatedAt, t && t.createdAtMs, t && t.createdAt];
      for (let i = 0; i < candidates.length; i++) {
        const v = candidates[i];
        if (v == null || v === "") continue;
        const num = Number(v);
        if (Number.isFinite(num) && num > 0) return num < 1e12 ? num * 1000 : num;
        if (typeof v === "string") {
          const parsed = Date.parse(v);
          if (Number.isFinite(parsed) && parsed > 0) return parsed;
        }
      }
      return 0;
    };

    filtered.forEach((t) => {
      const rowNodeId = String(t.nodeId || "").trim();
      const cwdClean = stripNodeHintFromPath(t.cwd || "");
      const grp = ensureGroup(rowNodeId, cwdClean, t.nodeName, "");
      if (!grp.branch && !grp.isNoProject) grp.branch = parseGitBranch(t.gitInfo);
      const flags = getThreadLiveFlags(t);
      if (flags.isRun || flags.hasAppr) grp.hasRunning = true;
      const tsMs = normalizeThreadTsMs(t);
      if (tsMs > grp.latestAtMs) grp.latestAtMs = tsMs;
      grp.items.push(t);
    });
    for (const grp of groupsMap.values()) {
      if (grp.items.length > 1) {
        grp.items.sort((a, b) => normalizeThreadTsMs(b) - normalizeThreadTsMs(a));
      }
    }

    if (Array.isArray(state.projectsCache)) {
      state.projectsCache.forEach((p) => {
        if (!p || p.archived || p.id === "outside-of-project") return;
        const rawP = p.path || p.uri || "";
        const normP = normalizeWorkspacePathForCompare(rawP);
        if (!normP || normP.startsWith("hub://") || isNoProjectCwd(normP)) return;
        const pNode = extractProjectNodeId(p);
        const pLabel = String(p.alias || p.name || "").trim();
        if (q) {
          const hay = (pLabel + " " + normP).toLowerCase();
          if (!hay.includes(q)) return;
        }
        const effectiveNode = pNode || (state.hasMultiNode ? "local" : "");
        const altKey = normP;
        if (effectiveNode && groupsMap.has(altKey) && !groupsMap.has(effectiveNode + "::" + normP)) {
          const gAlt = groupsMap.get(altKey);
          if (pLabel && !gAlt.preferredLabel) gAlt.preferredLabel = pLabel;
          return;
        }
        ensureGroup(effectiveNode, normP, "", pLabel);
      });
    }

    const orderedGroups = [];
    for (const grp of groupsMap.values()) {
      if (!grp.isNoProject && !isProjectHidden(grp.cwd, grp.nodeId)) orderedGroups.push(grp);
    }
    orderedGroups.sort((a, b) => {
      if (b.latestAtMs !== a.latestAtMs) return b.latestAtMs - a.latestAtMs;
      const la = resolveProjectDisplayLabel(a.cwd, a.nodeId, a.preferredLabel);
      const lb = resolveProjectDisplayLabel(b.cwd, b.nodeId, b.preferredLabel);
      return la.localeCompare(lb);
    });
    noProjectGroups.sort((a, b) => b.latestAtMs - a.latestAtMs);
    noProjectGroups.forEach((g) => orderedGroups.push(g));
    state.lastOrderedProjectKeys = orderedGroups.map((g) => g.key);
    syncProjectsExpandToggleUI();

    if (orderedGroups.length === 0) {
      const empty = document.createElement("div");
      empty.className = "cx-threads-empty";
      empty.textContent = q
        ? (isEn ? "No matching project threads" : "没有匹配的本地项目线程")
        : (isEn
            ? "No local Codex projects yet."
            : "暂无工程项目");
      container.appendChild(empty);
      return;
    }

    for (const grp of orderedGroups) {
      const isCollapsed = !q && !state.expandedProjects.has(grp.key);
      const block = document.createElement("div");
      block.className = "cx-group-block" + (isCollapsed ? " is-collapsed" : "");
      if (block.classList) {
        block.classList.add("cx-group-block");
        if (isCollapsed) block.classList.add("is-collapsed");
      }
      block.setAttribute("data-group-key", grp.key);

      const hdr = document.createElement("div");
      hdr.className = "cx-group-header" + (grp.hasRunning ? " has-running" : "");
      if (hdr.classList) {
        hdr.classList.add("cx-group-header");
        if (grp.hasRunning) hdr.classList.add("has-running");
      }
      hdr.setAttribute("aria-expanded", isCollapsed ? "false" : "true");
      if (!grp.isNoProject) {
        hdr.setAttribute("data-project-icon", "folder");
      }
      const folderSvg = grp.isNoProject
        ? PROJECT_NONE_ICON_SVG.replace('width="14" height="14"', 'class="cx-group-folder-icon" width="16" height="16"')
        : '<svg class="cx-group-folder-icon" xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 -960 960 960" fill="currentColor" aria-hidden="true"><path d="M172.31-180Q142-180 121-201t-21-51.31V-707.69Q100-738 121-759t51.31-21H362q14.46 0 27.81 5.62T413-758.92L471.92-700H787.69Q818-700 839-679t21 51.31v375.38Q860-222 839-201t-51.31 21H172.31Zm0-60H787.69q5.39 0 8.85-3.46t3.46-8.85v-375.38q0-5.39-3.46-8.85t-8.85-3.46H447.38l-80-80H172.31q-5.39 0-8.85 3.46t-3.46 8.85v455.38q0 5.39 3.46 8.85t8.85 3.46ZM160-240v-480 480Z"/></svg>';
      hdr.innerHTML = '<span class="cx-group-icon-wrap">' + folderSvg + "</span>";

      const pathSpan = document.createElement("span");
      pathSpan.className = "cx-group-path";
      const showNodePrefix = Boolean(
        grp.nodeId && (state.hasMultiNode || grp.nodeId !== "local")
      );
      const nodeBadgeText = showNodePrefix
        ? "[" + (grp.nodeName || grp.nodeId) + "] "
        : "";
      const baseFolder = grp.isNoProject
        ? uiText("noProject")
        : resolveProjectDisplayLabel(grp.cwd, grp.nodeId, grp.preferredLabel);
      pathSpan.textContent = nodeBadgeText + baseFolder;
      setTip(
        hdr,
        nodeBadgeText +
          (grp.isNoProject ? uiText("noProject") : (grp.cwd || (isEn ? "Unbound folder" : "未指定目录"))) +
          (grp.branch ? " (" + grp.branch + ")" : "")
      );
      hdr.appendChild(pathSpan);

      if (!grp.isNoProject && grp.cwd) {
        const moreBtn = document.createElement("button");
        moreBtn.type = "button";
        moreBtn.className = "cx-group-more-btn";
        setTip(moreBtn, isEn ? "More actions" : "更多操作");
        moreBtn.setAttribute("aria-label", isEn ? "More actions" : "更多操作");
        moreBtn.innerHTML =
          '<svg xmlns="http://www.w3.org/2000/svg" width="15" height="15" viewBox="0 -960 960 960" fill="currentColor" aria-hidden="true"><path d="M480-189.23q-24.75,0-42.37-17.62T420-249.23t17.62-42.37T480-309.23t42.37,17.62T540-249.23t-17.62,42.37T480-189.23ZM480-420q-24.75,0-42.37-17.62T420-480t17.62-42.37T480-540t42.37,17.62T540-480t-17.62,42.37T480-420Zm0-230.77q-24.75,0-42.37-17.62T420-710.77t17.62-42.37T480-770.77t42.37,17.62T540-710.77t-17.62,42.37T480-650.77Z"/></svg>';
        moreBtn.addEventListener("click", (e) => {
          e.stopPropagation();
          const rect = typeof moreBtn.getBoundingClientRect === "function" ? moreBtn.getBoundingClientRect() : null;
          openProjectContextMenu(
            grp.cwd,
            baseFolder,
            rect ? rect.right : e.clientX || 0,
            rect ? rect.bottom : e.clientY || 0,
            grp.nodeId
          );
        });
        hdr.appendChild(moreBtn);
      }

      const quickAddBtn = document.createElement("button");
      quickAddBtn.type = "button";
      quickAddBtn.className = "cx-group-quick-add";
      setTip(quickAddBtn, uiText("newTask") + " · " + baseFolder);
      quickAddBtn.setAttribute("aria-label", uiText("newTask"));
      quickAddBtn.innerHTML =
        '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>';
      quickAddBtn.addEventListener("click", (e) => {
        e.stopPropagation();
        closeMobileDrawer();
        enterNewThreadMode(grp.isNoProject ? NO_PROJECT_CWD : grp.cwd, grp.nodeId);
        focusWithoutScroll($("cx-composer-input"));
      });
      hdr.appendChild(quickAddBtn);

      const childRows = [];
      let suppressHdrClick = false;
      hdr.addEventListener("click", (e) => {
        if (suppressHdrClick) {
          suppressHdrClick = false;
          if (e && typeof e.preventDefault === "function") e.preventDefault();
          return;
        }
        const nextExpanded = !state.expandedProjects.has(grp.key);
        const nextCollapsed = !nextExpanded;
        if (nextExpanded) state.expandedProjects.add(grp.key);
        else state.expandedProjects.delete(grp.key);
        persistCollapsedProjects();
        block.classList.toggle("is-collapsed", nextCollapsed);
        hdr.setAttribute("aria-expanded", nextExpanded ? "true" : "false");
        childRows.forEach((r) => r.classList.toggle("hidden", nextCollapsed));
        syncProjectsExpandToggleUI();
      });
      if (!grp.isNoProject && grp.cwd) {
        hdr.addEventListener("contextmenu", (e) => {
          e.preventDefault();
          openProjectContextMenu(grp.cwd, baseFolder, e.clientX, e.clientY, grp.nodeId);
        });
        bindTouchLongPress(hdr, (x, y) => {
          suppressHdrClick = true;
          openProjectContextMenu(grp.cwd, baseFolder, x, y, grp.nodeId);
        });
      }
      block.appendChild(hdr);

      grp.items.forEach((t) => {
        const row = buildSingleLineThreadRow(t, isCollapsed);
        childRows.push(row);
        block.appendChild(row);
      });

      container.appendChild(block);
    }
  }

  function hasPendingApprovalForThread(tid, nodeId) {
    const targetNode = String(nodeId || "").trim();
    for (const pa of state.pendingApprovals.values()) {
      if (rawThreadId(pa.threadId) !== tid) continue;
      const paNode = String(pa.nodeId || "").trim();
      if (targetNode && paNode && paNode !== targetNode) continue;
      return true;
    }
    return false;
  }

  // ---- Thread Selection, Reading & Streaming Render ----
  function updateURLThreadParam(tid, explicitNodeId) {
    try {
      const u = new URL(window.location.href);
      u.searchParams.delete("entry");
      u.searchParams.delete("mgy_node");
      u.searchParams.delete("nodeId");
      u.searchParams.delete("source_node_id");
      if (tid) {
        u.searchParams.set("thread", tid);
        const nid = String(
          explicitNodeId !== undefined
            ? explicitNodeId
            : state.activeThreadNodeId || getKnownThreadNodeId(tid) || ""
        ).trim();
        if (state.hasMultiNode) {
          u.searchParams.set("node", nid || "local");
        } else if (nid && nid !== "local") {
          u.searchParams.set("node", nid);
        } else {
          u.searchParams.delete("node");
        }
      } else {
        u.searchParams.delete("thread");
        const newNid = String(
          explicitNodeId !== undefined ? explicitNodeId : state.newThreadNodeId || ""
        ).trim();
        if (newNid && (state.hasMultiNode || newNid !== "local")) {
          u.searchParams.set("node", newNid);
        } else {
          u.searchParams.delete("node");
        }
      }
      window.history.replaceState({}, "", u.toString());
    } catch (_) {}
  }

  async function selectThread(threadId, updateURL, explicitNodeId, explicitNavSeq, verifyOwner = false, selectOpts = null) {
    if (typeof setWorkspaceView === "function" && state.workspaceView !== "chat") {
      setWorkspaceView("chat", { skipHeaderRestore: true, skipMobileSync: true });
    }
    if (typeof stopVoiceInput === "function" && voiceState && voiceState.active) {
      stopVoiceInput();
    }
    if (typeof closeTurnOutlinePopover === "function") {
      closeTurnOutlinePopover({ clearFilter: true });
    }
    if (typeof resetStreamOverlayScrollbarState === "function") {
      resetStreamOverlayScrollbarState();
    }
    const tid = rawThreadId(threadId);
    if (!tid) return false;
    const isAutoSelected = Boolean(selectOpts && selectOpts.autoSelected);
    const myNavSeq =
      typeof explicitNavSeq === "number" && explicitNavSeq > 0
        ? explicitNavSeq
        : (state.latestNavSeq = (state.latestNavSeq || 0) + 1);
    state.routeNodeConflict = false;
    state.pinnedInitialNodeId = "";
    state.pendingSwitchDetail = true;
    state.fsBrowseSeq += 1;
    const prevNode = currentTargetCodexNodeId();
    archiveCurrentComposerBeforeSwitch();
    state.switchGeneration += 1;
    const myGen = state.switchGeneration;
    // The hub verifies unique ownership for unscoped notifications. A cached
    // list can be partial and must not turn the current page into a routing hint.
    const resolvedNode = verifyOwner ? "" :
      (typeof explicitNodeId === "string" ? explicitNodeId.trim() : "") || getKnownThreadNodeId(tid);
    if (resolvedNode) observeNodeId(resolvedNode);
    state.activeThreadId = tid;
    state.activeThreadNodeId = resolvedNode;
    if (resolvedNode) {
      state.activeNodeId = resolvedNode;
    }
    state.activeThread = null;
    setMobileView("chat");
    if (resolvedNode) syncSettingsOwner();
    invalidateFrozenTakeoverIfChanged();
    unbindComposerForPendingSwitch();
    if (updateURL) updateURLThreadParam(tid, resolvedNode);
    if (!isAutoSelected) {
      recordCompletedTaskRead(tid, resolvedNode);
    }
    renderThreadsSidebar();

    const ok = await loadThreadDetail(tid, true, myGen, resolvedNode, verifyOwner);
    if (
      myNavSeq !== state.latestNavSeq ||
      state.switchGeneration !== myGen ||
      state.activeThreadId !== tid ||
      (resolvedNode && state.activeThreadNodeId && state.activeThreadNodeId !== resolvedNode)
    ) {
      return false;
    }
    if (!ok) {
      state.pendingSwitchDetail = true;
      state.composerReady = false;
      state.composerBoundScope = "";
      renderApprovalsForActiveThread();
      syncSendingStateForCurrentScope();
      return false;
    }
    const afterNode = currentTargetCodexNodeId();
    if (!isAutoSelected && state.activeThread) {
      recordCompletedTaskRead(state.activeThread, afterNode || resolvedNode);
    }
    if (afterNode && afterNode !== prevNode) {
      if (state.modelOwner !== targetSettingsKey(afterNode)) loadModels(afterNode);
      if (state.codexWS && (state.codexWSNodeId || "") !== desiredCodexWSNodeId()) {
        connectCodexWS();
      }
    }
    bindComposerToCurrentScope(myGen);
    await loadDraftForCurrentScope(myGen);
    if (
      myNavSeq !== state.latestNavSeq ||
      state.switchGeneration !== myGen ||
      state.activeThreadId !== tid ||
      (resolvedNode && state.activeThreadNodeId && state.activeThreadNodeId !== resolvedNode)
    ) {
      return false;
    }
    return true;
  }

  function enterNewThreadMode(cwd, explicitNodeId, opts) {
    if (typeof setWorkspaceView === "function" && state.workspaceView !== "chat") {
      setWorkspaceView("chat", { skipHeaderRestore: true, skipMobileSync: true });
    }
    if (typeof stopVoiceInput === "function" && voiceState && voiceState.active) {
      stopVoiceInput();
    }
    if (typeof closeTurnOutlinePopover === "function") {
      closeTurnOutlinePopover({ clearFilter: true });
    }
    if (typeof resetStreamOverlayScrollbarState === "function") {
      resetStreamOverlayScrollbarState();
    }
    state.latestNavSeq = (state.latestNavSeq || 0) + 1;
    state.routeNodeConflict = false;
    state.pendingSwitchDetail = false;
    state.fsBrowseSeq += 1;
    const wasBlankNewThread = !state.activeThreadId;
    const prevCompKey = currentCompositeScopeKey();
    const prevNode = currentTargetCodexNodeId();
    archiveCurrentComposerBeforeSwitch();
    const prevBuf = wasBlankNewThread ? state.composerBuffers.get(prevCompKey) : null;
    state.switchGeneration += 1;
    const myGen = state.switchGeneration;
    state.activeThreadId = "";
    state.activeThreadNodeId = "";
    state.activeThread = null;
    if (!(opts && opts.keepMobileHome) && isMobileViewport()) {
      setMobileView("chat");
    } else {
      syncMobileViewBodyClass();
    }
    if (explicitNodeId !== undefined) {
      const nextNode = String(explicitNodeId || "").trim();
      if (!cwd) {
        if (cwd === "" || (state.newThreadCwdNodeId && nextNode && state.newThreadCwdNodeId !== nextNode)) {
          state.newThreadCwd = "";
          state.newThreadCwdNodeId = "";
        }
      }
      state.newThreadNodeId = nextNode;
      if (nextNode) {
        observeNodeId(nextNode);
        state.activeNodeId = nextNode;
      }
    }
    if (cwd) {
      const strippedCwd = stripNodeHintFromPath(cwd);
      const cleanCwd = isNoProjectCwd(strippedCwd) ? NO_PROJECT_CWD : strippedCwd;
      const cwdOwnerNode = String(
        (explicitNodeId !== undefined ? explicitNodeId : state.newThreadNodeId) ||
          state.activeNodeId ||
          ""
      ).trim();
      state.newThreadCwd = cleanCwd;
      state.newThreadCwdNodeId = cwdOwnerNode;
      if (opts?.carryBlankDraft) setProjectHidden(cleanCwd, cwdOwnerNode, false);
      try {
        const lsKeys = lastCwdStorageKeys();
        localStorage.setItem(lsKeys.cwdKey, cleanCwd);
        if (cwdOwnerNode) localStorage.setItem(lsKeys.nodeKey, cwdOwnerNode);
        else localStorage.removeItem(lsKeys.nodeKey);
      } catch (_) {}
    }
    if (
      opts &&
      opts.carryBlankDraft &&
      wasBlankNewThread &&
      prevBuf &&
      !hasDraftContext(prevBuf) &&
      (String(prevBuf.text || "").length > 0 || (Array.isArray(prevBuf.attachments) && prevBuf.attachments.length > 0))
    ) {
      const nextNodeKey = currentTargetCodexNodeId();
      const nextScopeKey = currentDraftScopeKey();
      const nextCompKey = currentCompositeScopeKey();
      if (nextCompKey !== prevCompKey && (nextNodeKey || "local") === (prevNode || "local")) {
        const destBuf = getOrCreateComposerBuffer(nextCompKey);
        restoreUnsyncedDraftFromLocalIfNeeded(nextCompKey, destBuf);
        const destEmpty =
          !hasDraftContext(destBuf) &&
          !String(destBuf.text || "").length &&
          (!Array.isArray(destBuf.attachments) || destBuf.attachments.length === 0);
        if (destEmpty) {
          destBuf.text = String(prevBuf.text || "");
          destBuf.attachments = cloneAttachmentArray(prevBuf.attachments);
          destBuf.hasLocalState = true;
          destBuf.pendingSave = true;
          destBuf.editVersion = (destBuf.editVersion || 0) + 1;
          persistUnsyncedDraftToLocal(
            nextCompKey,
            nextScopeKey,
            destBuf,
            stripNodeHintFromPath(state.newThreadCwd || "")
          );
          if (Number(prevBuf.syncedRev || 0) === 0) {
            prevBuf.text = "";
            prevBuf.attachments = [];
            prevBuf.hasLocalState = false;
            prevBuf.pendingSave = false;
          }
        }
      }
    }
    invalidateFrozenTakeoverIfChanged();
    unbindComposerForPendingSwitch();
    updateURLThreadParam("", state.newThreadNodeId);
    renderThreadsSidebar();
    updateNewThreadHeaderAndLabels();
    $("cx-empty-hero").classList.remove("hidden");
    const streamListEl = $("cx-stream-list");
    if (streamListEl) streamListEl.__renderedThreadKey = "";
    clearElementChildren(streamListEl);
    state.scrollPinnedBottom = true;
    if (typeof syncTurnNavigatorState === "function") syncTurnNavigatorState();
    if (typeof syncScrollBottomButtonVisibility === "function") syncScrollBottomButtonVisibility();
    if (typeof onWorkspaceOrThreadSwitched === "function") onWorkspaceOrThreadSwitched();
    renderApprovalsForActiveThread();
    syncComposerModePlaceholder();
    const afterNode = currentTargetCodexNodeId();
    if (afterNode && afterNode !== prevNode) {
      if (state.modelOwner !== targetSettingsKey(afterNode)) loadModels(afterNode);
      if (state.codexWS && (state.codexWSNodeId || "") !== desiredCodexWSNodeId()) {
        connectCodexWS();
      }
    }
    bindComposerToCurrentScope(myGen);
    loadDraftForCurrentScope(myGen);
  }

  function updateNewThreadHeaderAndLabels() {
    const cwd = stripNodeHintFromPath(state.newThreadCwd || "");
    const isExplicitNoProj = Boolean(cwd && isNoProjectCwd(cwd));
    const targetNode = currentTargetCodexNodeId();
    const baseName = isExplicitNoProj
      ? uiText("noProject")
      : (cwd ? resolveProjectDisplayLabel(cwd, targetNode) : "");
    const shortLabel = isExplicitNoProj
      ? uiText("noProject")
      : (cwd ? shortenCwd(cwd) : uiText("pickWorkspace"));
    const tipLabel = isExplicitNoProj ? uiText("noProject") : (cwd || uiText("pickWorkspace"));
    if (!state.activeThreadId) {
      const titleTxt = uiText("newLocalTask");
      $("cx-active-title").textContent = titleTxt;
      $("cx-active-cwd-text").textContent = baseName || shortLabel;
      setTip($("cx-active-cwd-chip"), tipLabel);
      syncCwdButtonFolderIcon($("cx-active-cwd-chip"), isExplicitNoProj);
      const topBranchChip = $("cx-active-branch-chip");
      if (topBranchChip) topBranchChip.classList.add("hidden");
      const composerBranchBtn = $("cx-composer-branch-btn");
      if (composerBranchBtn) composerBranchBtn.classList.add("hidden");
      const mobTopTitle = $("cx-topbar-mobile-title");
      if (mobTopTitle) mobTopTitle.textContent = titleTxt;
      const mobCwd = $("cx-mobile-cwd-text");
      if (mobCwd) mobCwd.textContent = baseName || uiText("workspaceShort");
      syncCwdButtonFolderIcon($("cx-mobile-cwd-btn"), isExplicitNoProj);
      const mobTitle = $("cx-mobile-title-text");
      if (mobTitle) mobTitle.textContent = titleTxt;
      const mobBranchChip = $("cx-mobile-branch-chip");
      if (mobBranchChip) mobBranchChip.classList.add("hidden");
    }
    const heroCwdLabel = $("cx-hero-cwd-label");
    if (heroCwdLabel) {
      heroCwdLabel.textContent = isExplicitNoProj
        ? uiText("noProject")
        : (cwd
            ? (resolveEffectiveUILang() === "en" ? "Workspace: " : "工作区：") + shortenCwd(cwd)
            : uiText("pickLocalDir"));
    }
    const heroPickBtn = $("cx-hero-pick-cwd-btn");
    if (heroPickBtn) syncCwdButtonFolderIcon(heroPickBtn, isExplicitNoProj);
    $("cx-composer-cwd-label").textContent = baseName || uiText("workspaceShort");
    setTip($("cx-composer-cwd-btn"), isExplicitNoProj ? uiText("noProject") : (cwd || uiText("pickLocalDir")));
    syncCwdButtonFolderIcon($("cx-composer-cwd-btn"), isExplicitNoProj);
    if (typeof syncComposerNodeAndBranchContext === "function") {
      syncComposerNodeAndBranchContext();
    }
  }

  function isTerminalTurnStatus(status) {
    const st = String(status || "").trim().toLowerCase();
    return (
      st === "completed" ||
      st === "failed" ||
      st === "error" ||
      st === "interrupted" ||
      st === "cancelled" ||
      st === "canceled"
    );
  }

  function isOptimisticUserItemId(id) {
    return String(id || "").startsWith("optimistic_user_");
  }

  const CMD_OUTPUT_HEAD_MAX_BYTES = 64 * 1024;
  const CMD_OUTPUT_TAIL_MAX_BYTES = 256 * 1024;
  const IN_FLIGHT_LOAD_MAX_BYTES = 512 * 1024;
  const RECENTLY_RESOLVED_APPROVALS_MAX = 256;
  const CMD_OUTPUT_TRUNC_MARKER = "\n... [输出超长已截断，保留首 64KB 与尾 256KB] ...\n";
  const SYM_OUT_WIN = Symbol("cxOutWin");
  const SYM_STREAM_OFFSETS = Symbol("cxStreamOffsets");

  function isHighSurrogateCode(code) {
    return code >= 0xd800 && code <= 0xdbff;
  }

  function isLowSurrogateCode(code) {
    return code >= 0xdc00 && code <= 0xdfff;
  }

  function utf8ByteLen(str) {
    const s = String(str || "");
    let bytes = 0;
    for (let i = 0; i < s.length; i++) {
      const c = s.charCodeAt(i);
      if (c < 0x80) {
        bytes += 1;
      } else if (c < 0x800) {
        bytes += 2;
      } else if (isHighSurrogateCode(c) && i + 1 < s.length && isLowSurrogateCode(s.charCodeAt(i + 1))) {
        bytes += 4;
        i += 1;
      } else {
        bytes += 3;
      }
    }
    return bytes;
  }

  function exceedsOutputWindowUTF8(str) {
    const s = String(str || "");
    const limit = CMD_OUTPUT_HEAD_MAX_BYTES + CMD_OUTPUT_TAIL_MAX_BYTES;
    if (s.length * 3 <= limit) return false;
    if (s.length > limit) return true;
    return utf8ByteLen(s) > limit;
  }

  function slicePrefixMaxUTF8Bytes(str, maxBytes) {
    const s = String(str || "");
    if (maxBytes <= 0 || !s) return { headSlice: "", headBytes: 0, rest: s };
    let bytes = 0;
    let i = 0;
    while (i < s.length) {
      const c = s.charCodeAt(i);
      let cpBytes = 3;
      let step = 1;
      if (c < 0x80) {
        cpBytes = 1;
      } else if (c < 0x800) {
        cpBytes = 2;
      } else if (isHighSurrogateCode(c) && i + 1 < s.length && isLowSurrogateCode(s.charCodeAt(i + 1))) {
        cpBytes = 4;
        step = 2;
      }
      if (bytes + cpBytes > maxBytes) {
        break;
      }
      bytes += cpBytes;
      i += step;
    }
    return { headSlice: s.slice(0, i), headBytes: bytes, rest: s.slice(i) };
  }

  function sliceSuffixMaxUTF8Bytes(str, maxBytes) {
    const s = String(str || "");
    if (maxBytes <= 0 || !s) return { tailSlice: "", tailBytes: 0 };
    let bytes = 0;
    let i = s.length;
    while (i > 0) {
      const low = s.charCodeAt(i - 1);
      let cpBytes = 3;
      let step = 1;
      if (isLowSurrogateCode(low) && i - 2 >= 0 && isHighSurrogateCode(s.charCodeAt(i - 2))) {
        cpBytes = 4;
        step = 2;
      } else if (low < 0x80) {
        cpBytes = 1;
      } else if (low < 0x800) {
        cpBytes = 2;
      }
      if (bytes + cpBytes > maxBytes) {
        break;
      }
      bytes += cpBytes;
      i -= step;
    }
    return { tailSlice: s.slice(i), tailBytes: bytes };
  }

  function dropPrefixMinUTF8Bytes(str, minDropBytes) {
    const s = String(str || "");
    if (minDropBytes <= 0 || !s) return { keptSlice: s, droppedBytes: 0 };
    let dropped = 0;
    let i = 0;
    while (i < s.length && dropped < minDropBytes) {
      const c = s.charCodeAt(i);
      let cpBytes = 3;
      let step = 1;
      if (c < 0x80) {
        cpBytes = 1;
      } else if (c < 0x800) {
        cpBytes = 2;
      } else if (isHighSurrogateCode(c) && i + 1 < s.length && isLowSurrogateCode(s.charCodeAt(i + 1))) {
        cpBytes = 4;
        step = 2;
      }
      dropped += cpBytes;
      i += step;
    }
    return { keptSlice: s.slice(i), droppedBytes: dropped };
  }

  function sliceFromUTF8ByteOffset(str, skipBytes) {
    const s = String(str || "");
    if (skipBytes <= 0 || !s) return s;
    let skipped = 0;
    let i = 0;
    while (i < s.length && skipped < skipBytes) {
      const c = s.charCodeAt(i);
      let cpBytes = 3;
      let step = 1;
      if (c < 0x80) {
        cpBytes = 1;
      } else if (c < 0x800) {
        cpBytes = 2;
      } else if (isHighSurrogateCode(c) && i + 1 < s.length && isLowSurrogateCode(s.charCodeAt(i + 1))) {
        cpBytes = 4;
        step = 2;
      }
      skipped += cpBytes;
      i += step;
    }
    return s.slice(i);
  }

  function createEmptyOutputWindowState(initialTruncated) {
    return {
      head: "",
      headBytes: 0,
      tail: "",
      tailBytes: 0,
      headSealed: false,
      truncated: Boolean(initialTruncated),
    };
  }

  function attachOutputWindow(item, win) {
    Object.defineProperty(item, SYM_OUT_WIN, {
      value: win,
      writable: true,
      configurable: true,
      enumerable: false,
    });
    return win;
  }

  function appendRawToWindowState(win, chunk) {
    let p = String(chunk || "");
    if (!p) return;
    const markerIdx = p.indexOf(CMD_OUTPUT_TRUNC_MARKER);
    if (markerIdx >= 0) {
      const before = p.slice(0, markerIdx);
      const after = p.slice(markerIdx + CMD_OUTPUT_TRUNC_MARKER.length);
      if (before) {
        const extraBefore = before.startsWith(win.head) ? before.slice(win.head.length) : before;
        if (extraBefore && !win.headSealed) {
          appendRawToWindowState(win, extraBefore);
        }
      }
      win.headSealed = true;
      win.truncated = true;
      if (after) {
        const suf = sliceSuffixMaxUTF8Bytes(after, CMD_OUTPUT_TAIL_MAX_BYTES);
        win.tail = suf.tailSlice;
        win.tailBytes = suf.tailBytes;
      }
      return;
    }

    if (!win.headSealed && win.headBytes < CMD_OUTPUT_HEAD_MAX_BYTES) {
      const needHead = CMD_OUTPUT_HEAD_MAX_BYTES - win.headBytes;
      if (p.length * 3 <= needHead) {
        const pb = utf8ByteLen(p);
        win.head += p;
        win.headBytes += pb;
        if (win.headBytes >= CMD_OUTPUT_HEAD_MAX_BYTES) {
          win.headSealed = true;
        }
        return;
      }
      const split = slicePrefixMaxUTF8Bytes(p, needHead);
      win.head += split.headSlice;
      win.headBytes += split.headBytes;
      if (!split.rest) {
        if (win.headBytes >= CMD_OUTPUT_HEAD_MAX_BYTES) {
          win.headSealed = true;
        }
        return;
      }
      win.headSealed = true;
      p = split.rest;
    } else {
      win.headSealed = true;
    }
    if (!p) return;
    const windowMaxBytes = CMD_OUTPUT_HEAD_MAX_BYTES + CMD_OUTPUT_TAIL_MAX_BYTES;
    if (p.length > windowMaxBytes) {
      const suf = sliceSuffixMaxUTF8Bytes(p, CMD_OUTPUT_TAIL_MAX_BYTES);
      win.truncated = true;
      win.tail = suf.tailSlice;
      win.tailBytes = suf.tailBytes;
      return;
    }
    const pBytes = utf8ByteLen(p);
    if (!win.truncated && win.headBytes + win.tailBytes + pBytes <= windowMaxBytes) {
      win.tail += p;
      win.tailBytes += pBytes;
      return;
    }
    win.truncated = true;
    if (pBytes >= CMD_OUTPUT_TAIL_MAX_BYTES) {
      const suf = sliceSuffixMaxUTF8Bytes(p, CMD_OUTPUT_TAIL_MAX_BYTES);
      win.tail = suf.tailSlice;
      win.tailBytes = suf.tailBytes;
      return;
    }
    if (win.tailBytes + pBytes > CMD_OUTPUT_TAIL_MAX_BYTES) {
      const needDrop = win.tailBytes + pBytes - CMD_OUTPUT_TAIL_MAX_BYTES;
      const dropped = dropPrefixMinUTF8Bytes(win.tail, needDrop);
      win.tail = dropped.keptSlice + p;
      win.tailBytes = Math.max(0, win.tailBytes - dropped.droppedBytes) + pBytes;
      return;
    }
    win.tail += p;
    win.tailBytes += pBytes;
  }

  function formatOutputWindowState(win) {
    if (!win) return "";
    if (!win.truncated) {
      return win.tail ? win.head + win.tail : win.head;
    }
    return win.head + CMD_OUTPUT_TRUNC_MARKER + win.tail;
  }

  function getOrInitItemOutputWindow(item) {
    if (item && item[SYM_OUT_WIN]) {
      return item[SYM_OUT_WIN];
    }
    const win = createEmptyOutputWindowState(Boolean(item && item.truncated));
    const existing = String((item && item.aggregatedOutput) || "");
    if (existing) {
      appendRawToWindowState(win, existing);
    }
    if (item && typeof item === "object") {
      attachOutputWindow(item, win);
      item.aggregatedOutput = formatOutputWindowState(win);
      if (win.truncated) item.truncated = true;
    }
    return win;
  }

  function appendChunkToItemOutputWindow(item, chunk, forceTruncated) {
    const s = String(chunk || "");
    if (!item || !s) return;
    const win = getOrInitItemOutputWindow(item);
    appendRawToWindowState(win, s);
    if (forceTruncated && win.headBytes + win.tailBytes > CMD_OUTPUT_HEAD_MAX_BYTES + CMD_OUTPUT_TAIL_MAX_BYTES) {
      win.truncated = true;
    }
    item.aggregatedOutput = formatOutputWindowState(win);
    if (win.truncated || forceTruncated) {
      item.truncated = true;
    }
  }

  function streamOffsetKeyForKind(deltaKind, idx) {
    if (deltaKind === "reasoningSummary") return "reasoningSummary:" + idx;
    if (deltaKind === "reasoningText") return "reasoningText:" + idx;
    if (deltaKind === "commandOutput" || deltaKind === "fileChangeOutput") return "output";
    return "agentMessage";
  }

  function getOrInitItemStreamOffsets(item) {
    if (!item || typeof item !== "object") return {};
    if (item[SYM_STREAM_OFFSETS]) return item[SYM_STREAM_OFFSETS];
    const map = {};
    const textVal = String(item.text || "");
    const explicitTextBytes = Number(item.textBytes || 0);
    map.agentMessage = explicitTextBytes > 0 ? explicitTextBytes : (textVal ? utf8ByteLen(textVal) : 0);
    if (Array.isArray(item.summary)) {
      const sb = Array.isArray(item.summaryBytes) ? item.summaryBytes : [];
      item.summary.forEach((sm, i) => {
        const eb = Number(sb[i] || 0);
        map["reasoningSummary:" + i] = eb > 0 ? eb : utf8ByteLen(sm || "");
      });
    }
    if (Array.isArray(item.content)) {
      const cb = Array.isArray(item.contentBytes) ? item.contentBytes : [];
      item.content.forEach((ct, i) => {
        if (typeof ct === "string") {
          const eb = Number(cb[i] || 0);
          map["reasoningText:" + i] = eb > 0 ? eb : utf8ByteLen(ct);
        }
      });
    }
    const explicitOutBytes = Number(item.outputBytes || 0);
    if (explicitOutBytes > 0) {
      map.output = explicitOutBytes;
    } else if (item.aggregatedOutput && !item.truncated) {
      map.output = utf8ByteLen(item.aggregatedOutput);
    } else {
      map.output = 0;
    }
    Object.defineProperty(item, SYM_STREAM_OFFSETS, {
      value: map,
      writable: true,
      configurable: true,
      enumerable: false,
    });
    return map;
  }

  function getItemStreamOffset(item, deltaKind, idx) {
    const map = getOrInitItemStreamOffsets(item);
    const key = streamOffsetKeyForKind(deltaKind, idx);
    return Number(map[key] || 0);
  }

  function setItemStreamOffset(item, deltaKind, idx, nextOffset) {
    if (!item || typeof item !== "object") return;
    const map = getOrInitItemStreamOffsets(item);
    const key = streamOffsetKeyForKind(deltaKind, idx);
    const val = Math.max(0, Number(nextOffset || 0));
    map[key] = val;
    if (key === "agentMessage") {
      item.textBytes = val;
    } else if (key === "output") {
      item.outputBytes = val;
    } else if (deltaKind === "reasoningSummary") {
      if (!Array.isArray(item.summaryBytes)) item.summaryBytes = [];
      item.summaryBytes[idx] = val;
    } else if (deltaKind === "reasoningText") {
      if (!Array.isArray(item.contentBytes)) item.contentBytes = [];
      item.contentBytes[idx] = val;
    }
  }

  function cloneTurnItemClient(it) {
    if (!it || typeof it !== "object") return it;
    const cp = Object.assign({}, it);
    if (Array.isArray(it.images)) cp.images = it.images.slice();
    if (Array.isArray(it.summary)) cp.summary = it.summary.slice();
    if (Array.isArray(it.summaryBytes)) cp.summaryBytes = it.summaryBytes.slice();
    if (Array.isArray(it.content)) cp.content = it.content.slice();
    if (Array.isArray(it.contentBytes)) cp.contentBytes = it.contentBytes.slice();
    if (Array.isArray(it.commandActions)) cp.commandActions = it.commandActions.map((a) => Object.assign({}, a));
    if (it[SYM_OUT_WIN]) {
      const srcWin = it[SYM_OUT_WIN];
      attachOutputWindow(cp, {
        head: srcWin.head,
        headBytes: srcWin.headBytes,
        tail: srcWin.tail,
        tailBytes: srcWin.tailBytes,
        headSealed: srcWin.headSealed,
        truncated: srcWin.truncated,
      });
    } else if (cp.aggregatedOutput && exceedsOutputWindowUTF8(cp.aggregatedOutput)) {
      getOrInitItemOutputWindow(cp);
    }
    if (it[SYM_STREAM_OFFSETS]) {
      Object.defineProperty(cp, SYM_STREAM_OFFSETS, {
        value: Object.assign({}, it[SYM_STREAM_OFFSETS]),
        writable: true,
        configurable: true,
        enumerable: false,
      });
    }
    return cp;
  }

  function cloneTurnClient(turn) {
    if (!turn || typeof turn !== "object") return turn;
    const cp = Object.assign({}, turn);
    cp.items = Array.isArray(turn.items) ? turn.items.map(cloneTurnItemClient) : [];
    return cp;
  }

  function mergeStringListsMonotonic(olderArr, newerArr, preferAuthoritativeNewer) {
    const a = Array.isArray(olderArr) ? olderArr : [];
    const b = Array.isArray(newerArr) ? newerArr : [];
    const len = Math.max(a.length, b.length);
    const out = [];
    for (let i = 0; i < len; i++) {
      const sa = typeof a[i] === "string" ? a[i] : "";
      const sb = typeof b[i] === "string" ? b[i] : "";
      if (preferAuthoritativeNewer && sb.length > 0) {
        out.push(sb);
      } else {
        out.push(sa.length > sb.length ? sa : sb);
      }
    }
    return out;
  }

  function mergeTurnItemMonotonic(olderItem, newerItem, parentTurnTerminal) {
    if (!olderItem) return cloneTurnItemClient(newerItem);
    if (!newerItem) return cloneTurnItemClient(olderItem);
    const out = Object.assign({}, olderItem, newerItem);
    out.type = newerItem.type || olderItem.type || "agentMessage";
    const isAuthoritativeTerminal = Boolean(parentTurnTerminal || isTerminalTurnStatus(newerItem.status));

    const olderText = String(olderItem.text || "");
    const newerText = String(newerItem.text || "");
    const hasExplicitNewerText = typeof newerItem.text === "string" && newerItem.text.length > 0;
    const overwriteTerminalText = isAuthoritativeTerminal && hasExplicitNewerText;
    if (overwriteTerminalText) {
      out.text = newerText;
      const explicitNewerTextBytes = Number(newerItem.textBytes || 0);
      out.textBytes = explicitNewerTextBytes > 0 ? explicitNewerTextBytes : utf8ByteLen(out.text);
    } else {
      out.text = olderText.length > newerText.length ? olderText : newerText;
      out.textBytes = Math.max(
        Number(olderItem.textBytes || 0),
        Number(newerItem.textBytes || 0),
        out.text ? utf8ByteLen(out.text) : 0
      );
    }

    const olderOut = String(olderItem.aggregatedOutput || "");
    const newerOut = String(newerItem.aggregatedOutput || "");
    const hasExplicitNewerOut = typeof newerItem.aggregatedOutput === "string" && newerItem.aggregatedOutput.length > 0;
    const overwriteTerminalOut = isAuthoritativeTerminal && hasExplicitNewerOut;
    let pickedFromOlder = false;
    if (overwriteTerminalOut) {
      out.aggregatedOutput = newerOut;
      pickedFromOlder = false;
      out.truncated = Boolean(newerItem.truncated);
      delete out[SYM_OUT_WIN];
      const explicitNewerOutBytes = Number(newerItem.outputBytes || 0);
      out.outputBytes = explicitNewerOutBytes > 0
        ? explicitNewerOutBytes
        : (out.truncated ? 0 : utf8ByteLen(out.aggregatedOutput));
    } else {
      if (olderOut.length > newerOut.length && !newerItem.truncated) {
        out.aggregatedOutput = olderOut;
        pickedFromOlder = true;
      } else {
        out.aggregatedOutput = newerOut || olderOut;
        pickedFromOlder = !newerOut && Boolean(olderOut);
      }
      out.truncated = Boolean(olderItem.truncated || newerItem.truncated);
      out.outputBytes = Math.max(Number(olderItem.outputBytes || 0), Number(newerItem.outputBytes || 0));
    }
    const winSrc = pickedFromOlder ? olderItem[SYM_OUT_WIN] : newerItem[SYM_OUT_WIN];
    if (winSrc) {
      attachOutputWindow(out, {
        head: winSrc.head,
        headBytes: winSrc.headBytes,
        tail: winSrc.tail,
        tailBytes: winSrc.tailBytes,
        headSealed: winSrc.headSealed,
        truncated: winSrc.truncated,
      });
    } else if (out.aggregatedOutput && exceedsOutputWindowUTF8(out.aggregatedOutput)) {
      getOrInitItemOutputWindow(out);
    }

    if (typeof newerItem.exitCode === "number") out.exitCode = newerItem.exitCode;
    else if (typeof olderItem.exitCode === "number") out.exitCode = olderItem.exitCode;

    if (isTerminalTurnStatus(olderItem.status) && !isTerminalTurnStatus(newerItem.status)) {
      out.status = olderItem.status;
    } else {
      out.status = newerItem.status || olderItem.status || "";
    }

    if (Array.isArray(olderItem.summary) || Array.isArray(newerItem.summary)) {
      out.summary = mergeStringListsMonotonic(olderItem.summary, newerItem.summary, isAuthoritativeTerminal);
    }
    if (
      out.type === "reasoning" &&
      (Array.isArray(olderItem.content) || Array.isArray(newerItem.content))
    ) {
      out.content = mergeStringListsMonotonic(olderItem.content, newerItem.content, isAuthoritativeTerminal);
    } else if (Array.isArray(newerItem.content) && newerItem.content.length > 0) {
      out.content = newerItem.content.slice();
    } else if (Array.isArray(olderItem.content) && olderItem.content.length > 0) {
      out.content = olderItem.content.slice();
    }

    if (Array.isArray(newerItem.commandActions) && newerItem.commandActions.length > 0) {
      out.commandActions = newerItem.commandActions.map((a) => Object.assign({}, a));
    } else if (Array.isArray(olderItem.commandActions) && olderItem.commandActions.length > 0) {
      out.commandActions = olderItem.commandActions.map((a) => Object.assign({}, a));
    }
    if (typeof newerItem.durationMs === "number") out.durationMs = newerItem.durationMs;
    else if (typeof olderItem.durationMs === "number") out.durationMs = olderItem.durationMs;
    if (newerItem.phase) out.phase = newerItem.phase;
    else if (olderItem.phase) out.phase = olderItem.phase;
    if (newerItem.hasEncryptedContent || olderItem.hasEncryptedContent) {
      out.hasEncryptedContent = true;
    }

    if (Array.isArray(olderItem.images) || Array.isArray(newerItem.images)) {
      const imgs = [];
      (olderItem.images || []).concat(newerItem.images || []).forEach((p) => {
        if (typeof p === "string" && p.trim() && !imgs.includes(p.trim())) {
          imgs.push(p.trim());
        }
      });
      out.images = imgs;
    }

    const olderOff = getOrInitItemStreamOffsets(olderItem);
    const newerOff = getOrInitItemStreamOffsets(newerItem);
    const mergedOff = {};
    Object.keys(olderOff).concat(Object.keys(newerOff)).forEach((k) => {
      mergedOff[k] = Math.max(Number(olderOff[k] || 0), Number(newerOff[k] || 0));
    });
    mergedOff.agentMessage = overwriteTerminalText
      ? (out.textBytes || 0)
      : Math.max(Number(mergedOff.agentMessage || 0), out.textBytes || 0);
    mergedOff.output = overwriteTerminalOut
      ? (out.outputBytes || 0)
      : Math.max(Number(mergedOff.output || 0), out.outputBytes || 0);
    Object.defineProperty(out, SYM_STREAM_OFFSETS, {
      value: mergedOff,
      writable: true,
      configurable: true,
      enumerable: false,
    });
    return out;
  }

  function reconcileOptimisticUserItems(items) {
    const list = Array.isArray(items) ? items : [];
    const realUser = list.find(
      (it) => it && it.type === "userMessage" && !isOptimisticUserItemId(it.id)
    );
    if (!realUser) {
      let seenOpt = false;
      return list.filter((it) => {
        if (!it || !isOptimisticUserItemId(it.id)) return true;
        if (seenOpt) return false;
        seenOpt = true;
        return true;
      });
    }
    const optItems = list.filter((it) => it && isOptimisticUserItemId(it.id));
    if (optItems.length > 0) {
      const realPayload = extractUserMessagePayload(realUser);
      const optPayload = extractUserMessagePayload(optItems[0]);
      if (!realPayload.text && optPayload.text && !realUser.text) {
        realUser.text = optPayload.text;
      }
      if (
        (!Array.isArray(realUser.images) || realUser.images.length === 0) &&
        optPayload.images.length > 0
      ) {
        realUser.images = optPayload.images.slice();
      }
    }
    return list.filter((it) => it && !isOptimisticUserItemId(it.id));
  }

  function mergeTurnSnapshotsClient(baseTurn, incomingTurn) {
    if (!baseTurn) {
      const cp = cloneTurnClient(incomingTurn);
      if (cp) cp.items = reconcileOptimisticUserItems(cp.items);
      return cp;
    }
    if (!incomingTurn) {
      const cp = cloneTurnClient(baseTurn);
      if (cp) cp.items = reconcileOptimisticUserItems(cp.items);
      return cp;
    }
    const out = Object.assign({}, baseTurn, incomingTurn);
    const incomingTurnTerminal = isTerminalTurnStatus(incomingTurn.status);
    if (isTerminalTurnStatus(baseTurn.status) && !incomingTurnTerminal) {
      out.status = baseTurn.status;
    } else {
      out.status = incomingTurn.status || baseTurn.status || "inProgress";
    }
    const baseDiff = String(baseTurn.diff || "");
    const incDiff = String(incomingTurn.diff || "");
    const hasExplicitIncDiff = typeof incomingTurn.diff === "string" && incomingTurn.diff.length > 0;
    out.diff = incomingTurnTerminal && hasExplicitIncDiff
      ? incDiff
      : (baseDiff.length > incDiff.length ? baseDiff : incDiff);
    out.plan = incomingTurn.plan || baseTurn.plan;
    out.error = extractTurnErrorText(incomingTurn.error)
      ? incomingTurn.error
      : baseTurn.error || incomingTurn.error;
    out.tokenUsage = incomingTurn.tokenUsage || baseTurn.tokenUsage;
    const bStart = Number(baseTurn.startedAtMs || 0);
    const iStart = Number(incomingTurn.startedAtMs || 0);
    out.startedAtMs = bStart > 0 && iStart > 0 ? Math.min(bStart, iStart) : (bStart || iStart);
    out.completedAtMs = incomingTurn.completedAtMs || baseTurn.completedAtMs;

    const baseItems = (baseTurn.items || []).map(cloneTurnItemClient).filter((it) => it && it.id);
    const incItems = (incomingTurn.items || []).map(cloneTurnItemClient).filter((it) => it && it.id);

    const realIncUser = incItems.find((it) => it.type === "userMessage" && !isOptimisticUserItemId(it.id));
    if (realIncUser) {
      const optIdx = baseItems.findIndex((it) => isOptimisticUserItemId(it.id));
      if (optIdx >= 0) {
        const mergedOpt = mergeTurnItemMonotonic(baseItems[optIdx], realIncUser, incomingTurnTerminal);
        mergedOpt.id = realIncUser.id;
        baseItems[optIdx] = mergedOpt;
      }
    }

    const baseById = new Map();
    baseItems.forEach((it, idx) => {
      if (!baseById.has(it.id)) baseById.set(it.id, { item: it, idx });
    });
    const incById = new Map();
    incItems.forEach((it, idx) => {
      if (!incById.has(it.id)) incById.set(it.id, { item: it, idx });
    });

    let firstBaseAnchorIdx = -1;
    let firstIncAnchorIdx = -1;
    for (let i = 0; i < baseItems.length; i++) {
      const hit = incById.get(baseItems[i].id);
      if (hit) {
        firstBaseAnchorIdx = i;
        firstIncAnchorIdx = hit.idx;
        break;
      }
    }

    const mergedItems = [];
    const emitted = new Set();
    const emit = (item) => {
      if (!item || !item.id || emitted.has(item.id)) return;
      emitted.add(item.id);
      mergedItems.push(item);
    };

    const baseHasUser = baseItems.some((it) => it.type === "userMessage");
    const incHasUser = incItems.some((it) => it.type === "userMessage");

    if (firstBaseAnchorIdx >= 0) {
      const incPrefixHasUser = incItems.slice(0, firstIncAnchorIdx).some((it) => it.type === "userMessage");
      if (incPrefixHasUser && !baseHasUser) {
        for (let j = 0; j < firstIncAnchorIdx; j++) {
          emit(incItems[j]);
        }
        for (let i = 0; i < firstBaseAnchorIdx; i++) {
          if (!incById.has(baseItems[i].id)) emit(baseItems[i]);
        }
      } else {
        for (let i = 0; i < firstBaseAnchorIdx; i++) {
          if (!incById.has(baseItems[i].id)) emit(baseItems[i]);
        }
        for (let j = 0; j < firstIncAnchorIdx; j++) {
          if (!baseById.has(incItems[j].id)) emit(incItems[j]);
        }
      }
      for (let j = firstIncAnchorIdx; j < incItems.length; j++) {
        const inc = incItems[j];
        const hit = baseById.get(inc.id);
        emit(hit ? mergeTurnItemMonotonic(hit.item, inc, incomingTurnTerminal) : inc);
      }
      for (let i = firstBaseAnchorIdx + 1; i < baseItems.length; i++) {
        if (!emitted.has(baseItems[i].id)) emit(baseItems[i]);
      }
    } else if (!baseHasUser && incHasUser) {
      incItems.forEach((it) => emit(it));
      baseItems.forEach((it) => emit(it));
    } else {
      baseItems.forEach((it) => emit(it));
      incItems.forEach((it) => emit(it));
    }

    out.items = reconcileOptimisticUserItems(mergedItems);
    return out;
  }

  // Single offset-based delta merge rule (C06 / C07): slices overlapping [startOffset, endOffset) across
  // snapshot boundaries, preserves legitimate repeated tokens (e.g. "Hello" + "Hello"), and detects gaps.
  function applyDeltaToTurnObject(turn, ev) {
    if (!turn || !ev || !ev.itemId) return { gap: false };
    const items = Array.isArray(turn.items) ? turn.items : [];
    let item = items.find((it) => it && it.id === ev.itemId);
    if (!item) {
      let inferredType = "agentMessage";
      if (ev.deltaKind === "reasoningSummary" || ev.deltaKind === "reasoningText") inferredType = "reasoning";
      else if (ev.deltaKind === "commandOutput") inferredType = "commandExecution";
      else if (ev.deltaKind === "fileChangeOutput") inferredType = "fileChange";
      else if (ev.deltaKind === "plan") inferredType = "plan";
      item = { id: ev.itemId, type: inferredType, text: "", summary: [], content: "", aggregatedOutput: "" };
      items.push(item);
      turn.items = items;
    }
    let chunk = String(ev.delta || "");
    if (!chunk) return { gap: false };
    const idx = Math.max(0, Number(ev.index || 0));
    const isCmdKind = ev.deltaKind === "commandOutput" || ev.deltaKind === "fileChangeOutput";
    const hasOffsets = Boolean(
      ev.hasOffsets ||
        (typeof ev.startOffset === "number" && typeof ev.endOffset === "number" && ev.endOffset > 0)
    );

    let nextApplied = 0;
    if (hasOffsets) {
      const startOff = Number(ev.startOffset || 0);
      const endOff = Number(ev.endOffset || 0);
      const applied = getItemStreamOffset(item, ev.deltaKind, idx);
      if (endOff <= applied) {
        return { gap: false };
      }
      if (startOff > applied) {
        return { gap: true };
      }
      if (startOff < applied) {
        const skipBytes = applied - startOff;
        const spanBytes = endOff - startOff;
        const chunkBytes = utf8ByteLen(chunk);
        if (chunkBytes === spanBytes) {
          chunk = sliceFromUTF8ByteOffset(chunk, skipBytes);
        } else if (isCmdKind) {
          const uncoveredBytes = endOff - applied;
          chunk = sliceSuffixMaxUTF8Bytes(chunk, uncoveredBytes).tailSlice;
        } else {
          return { gap: true };
        }
        if (!chunk) {
          setItemStreamOffset(item, ev.deltaKind, idx, endOff);
          return { gap: false };
        }
      }
      nextApplied = endOff;
    } else {
      const applied = getItemStreamOffset(item, ev.deltaKind, idx);
      nextApplied = applied + utf8ByteLen(chunk);
    }

    switch (ev.deltaKind) {
      case "agentMessage":
      case "plan":
        item.text = String(item.text || "") + chunk;
        setItemStreamOffset(item, ev.deltaKind, idx, nextApplied);
        break;
      case "reasoningSummary":
        if (!Array.isArray(item.summary)) item.summary = [];
        while (item.summary.length <= idx) item.summary.push("");
        item.summary[idx] = String(item.summary[idx] || "") + chunk;
        setItemStreamOffset(item, ev.deltaKind, idx, nextApplied);
        break;
      case "reasoningText":
        if (!Array.isArray(item.content)) item.content = [];
        while (item.content.length <= idx) item.content.push("");
        item.content[idx] = String(item.content[idx] || "") + chunk;
        setItemStreamOffset(item, ev.deltaKind, idx, nextApplied);
        break;
      case "commandOutput":
      case "fileChangeOutput":
        appendChunkToItemOutputWindow(item, chunk, Boolean(ev.truncated));
        setItemStreamOffset(item, ev.deltaKind, idx, nextApplied);
        break;
    }
    return { gap: false };
  }

  function scheduleGapDetailReload(tid, explicitNodeId) {
    const cleanTid = rawThreadId(tid);
    if (!cleanTid || cleanTid !== state.activeThreadId) return;
    const nodeId = String(explicitNodeId || state.activeThreadNodeId || "").trim();
    const key = (nodeId || currentNodeKey()) + "::" + cleanTid;
    if (state.gapReloadInFlightByThread.has(key)) return;
    state.gapReloadInFlightByThread.add(key);
    Promise.resolve()
      .then(() => loadThreadDetail(cleanTid, false, undefined, nodeId))
      .finally(() => {
        state.gapReloadInFlightByThread.delete(key);
      });
  }

  function findPendingApprovalEntries(approvalKey, nodeId, threadId) {
    const wantK = String(approvalKey || "").trim();
    if (!wantK) return [];
    if (isCompositeApprovalKey(wantK)) {
      const val = state.pendingApprovals.get(wantK);
      return val ? [[wantK, val]] : [];
    }
    const wantNode = String(nodeId || "").trim();
    const wantTid = String(rawThreadId(threadId) || "").trim();
    if (wantNode && wantTid) {
      const exactCK = makeApprovalCompositeKey(wantNode, wantTid, wantK);
      const exactVal = state.pendingApprovals.get(exactCK);
      if (exactVal) return [[exactCK, exactVal]];
    }
    const matches = [];
    for (const [ck, pa] of state.pendingApprovals.entries()) {
      if (!pa || pa.approvalKey !== wantK) continue;
      if (wantNode && normalizeApprovalNodeKey(pa.nodeId) !== normalizeApprovalNodeKey(wantNode)) continue;
      if (wantTid && String(rawThreadId(pa.threadId) || "").trim() !== wantTid) continue;
      matches.push([ck, pa]);
    }
    return matches;
  }

  function clearRecentlyResolvedApproval(approvalKey, nodeId, threadId) {
    const rawK = String(approvalKey || "").trim();
    if (!rawK) return;
    if (nodeId || threadId || isCompositeApprovalKey(rawK)) {
      state.recentlyResolvedApprovals.delete(makeApprovalCompositeKey(nodeId, threadId, rawK));
    } else {
      state.recentlyResolvedApprovals.delete(rawK);
    }
  }

  function hasRecentlyResolvedApproval(approvalKey, nodeId, threadId) {
    const rawK = String(approvalKey || "").trim();
    if (!rawK) return false;
    if (isCompositeApprovalKey(rawK)) return state.recentlyResolvedApprovals.has(rawK);
    if (nodeId || threadId) {
      const ck = makeApprovalCompositeKey(nodeId, threadId, rawK);
      if (state.recentlyResolvedApprovals.has(ck)) return true;
    }
    const bare = state.recentlyResolvedApprovals.get(rawK);
    return Boolean(bare && bare.unscoped);
  }

  function markApprovalRecentlyResolved(approvalKey, seq, fromHttpOnly, nodeId, threadId, connEpoch, approvalRev) {
    const rawK = String(approvalKey || "").trim();
    if (!rawK) return;
    const hasScope = Boolean(nodeId || threadId || isCompositeApprovalKey(rawK));
    const key = hasScope ? makeApprovalCompositeKey(nodeId, threadId, rawK) : rawK;
    const prev = state.recentlyResolvedApprovals.get(key);
    const nextSeq = Math.max(Number((prev && prev.seq) || 0), Number(seq || 0));
    const nextEpoch = Math.max(Number((prev && prev.connEpoch) || 0), Number(connEpoch || 0));
    const nextRev = Math.max(Number((prev && prev.approvalRev) || 0), Number(approvalRev || 0));
    state.recentlyResolvedApprovals.delete(key);
    state.recentlyResolvedApprovals.set(key, {
      seq: nextSeq,
      connEpoch: nextEpoch,
      approvalRev: nextRev,
      ts: Date.now(),
      fromHttpOnly: Boolean(fromHttpOnly && (!prev || prev.fromHttpOnly)),
      unscoped: !hasScope,
    });
    while (state.recentlyResolvedApprovals.size > RECENTLY_RESOLVED_APPROVALS_MAX) {
      const oldest = state.recentlyResolvedApprovals.keys().next().value;
      if (oldest === undefined) break;
      state.recentlyResolvedApprovals.delete(oldest);
    }
  }

  function isApprovalSupersededByRecentResolve(approvalKey, snapshotSeq, nodeId, threadId, connEpoch, approvalRev) {
    const rawK = String(approvalKey || "").trim();
    if (!rawK) return false;
    let info = null;
    if (isCompositeApprovalKey(rawK)) {
      info = state.recentlyResolvedApprovals.get(rawK);
    } else {
      if (nodeId || threadId) {
        info = state.recentlyResolvedApprovals.get(makeApprovalCompositeKey(nodeId, threadId, rawK));
      }
      if (!info) {
        const bare = state.recentlyResolvedApprovals.get(rawK);
        if (bare && bare.unscoped) info = bare;
      }
    }
    if (!info) return false;
    const evEpoch = Number(connEpoch || 0);
    if (evEpoch > 0 && info.connEpoch > 0 && evEpoch !== info.connEpoch) {
      return evEpoch < info.connEpoch;
    }
    const evRev = Number(approvalRev || 0);
    if (evRev > 0 && info.approvalRev > 0) {
      return evRev <= info.approvalRev;
    }
    const snapSeq = Number(snapshotSeq || 0);
    if (info.seq > 0 && snapSeq > 0) {
      return snapSeq <= info.seq;
    }
    return Date.now() - info.ts < 15000;
  }

  function recomputeThreadRunningState(td) {
    if (!td || typeof td !== "object") return;
    const turns = Array.isArray(td.turns) ? td.turns : [];
    let runningTurnId = "";
    for (let i = turns.length - 1; i >= 0; i--) {
      const t = turns[i];
      if (t && t.id && !isTerminalTurnStatus(t.status)) {
        runningTurnId = t.id;
        break;
      }
    }
    td.isRunning = Boolean(runningTurnId);
    td.activeTurnId = runningTurnId;
  }

  function upsertAndMergeTurnOnThread(td, incomingTurn) {
    if (!td || !incomingTurn || !incomingTurn.id) return null;
    const turns = Array.isArray(td.turns) ? td.turns.slice() : [];
    const idx = turns.findIndex((t) => t && t.id === incomingTurn.id);
    let merged;
    if (idx >= 0) {
      merged = mergeTurnSnapshotsClient(turns[idx], incomingTurn);
      turns[idx] = merged;
    } else {
      merged = mergeTurnSnapshotsClient(null, incomingTurn);
      turns.push(merged);
    }
    td.turns = turns;
    if (merged && merged.tokenUsage) td.tokenUsage = merged.tokenUsage;
    recomputeThreadRunningState(td);
    return merged;
  }

  function makeOverflowApprovalStub(pa) {
    if (!pa || typeof pa !== "object") return pa;
    return {
      threadId: pa.threadId || "",
      nodeId: pa.nodeId || "",
      turnId: pa.turnId || "",
      itemId: pa.itemId || "",
      approvalKey: pa.approvalKey || "",
      approvalRev: pa.approvalRev || 0,
      connEpoch: pa.connEpoch || 0,
      requestId: pa.requestId || "",
      contentHash: pa.contentHash || "",
      previewIncomplete: true,
      kind: pa.kind || "command_execution",
      __overflowStub: true,
    };
  }

  function approxBufferedEventBytes(ev) {
    // Include every retained field, escaping, the array separators and brackets.
    return utf8ByteLen(JSON.stringify(ev)) + 2;
  }

  function enforceLoadWindowByteBudget(win, targetLimit) {
    const limit = typeof targetLimit === "number" ? Math.max(0, targetLimit) : IN_FLIGHT_LOAD_MAX_BYTES;
    if (!win || win.totalBytes <= limit) return;
    let i = 0;
    while (i < win.events.length && win.totalBytes > limit) {
      const cand = win.events[i];
      if (cand && (cand.type === "delta" || cand.type === "turn_updated")) {
        win.totalBytes = Math.max(0, win.totalBytes - Number(cand.__approxBytes || 0));
        if (cand.__cmdWindowKey && win.cmdWindows) {
          const curRec = win.cmdWindows.get(cand.__cmdWindowKey);
          if (!curRec || curRec.eventObj === cand) {
            win.cmdWindows.delete(cand.__cmdWindowKey);
          }
        }
        win.events.splice(i, 1);
        win.overflowed = true;
        continue;
      }
      if (cand && cand.type === "approval_requested" && cand.approval && !cand.approval.__overflowStub) {
        const oldBytes = Number(cand.__approxBytes || 0);
        cand.approval = makeOverflowApprovalStub(cand.approval);
        const stubBytes = approxBufferedEventBytes(cand);
        cand.__approxBytes = stubBytes;
        win.totalBytes = Math.max(0, win.totalBytes - oldBytes) + stubBytes;
        win.overflowed = true;
        i += 1;
        continue;
      }
      if (cand && Array.isArray(cand.pendingApprovals) && cand.pendingApprovals.some((pa) => pa && !pa.__overflowStub)) {
        const oldBytes = Number(cand.__approxBytes || 0);
        cand.pendingApprovals = cand.pendingApprovals.map(makeOverflowApprovalStub);
        const stubBytes = approxBufferedEventBytes(cand);
        cand.__approxBytes = stubBytes;
        win.totalBytes = Math.max(0, win.totalBytes - oldBytes) + stubBytes;
        win.overflowed = true;
        i += 1;
        continue;
      }
      i += 1;
    }
    while (win.events.length > 0 && win.totalBytes > limit) {
      const dropped = win.events.shift();
      win.totalBytes = Math.max(0, win.totalBytes - Number((dropped && dropped.__approxBytes) || 0));
      win.overflowed = true;
    }
  }

  function recordInFlightThreadWSEvent(ev) {
    if (!ev || !ev.type || state.inFlightDetailLoads.size === 0) return;
    const evNode = String(ev.nodeId || (ev.approval && ev.approval.nodeId) || "").trim();
    const fallbackNodeKey = currentNodeKey();
    const evTid = ev.threadId
      ? rawThreadId(ev.threadId)
      : ev.approval && ev.approval.threadId
      ? rawThreadId(ev.approval.threadId)
      : "";
    const isCmdDelta =
      ev.type === "delta" &&
      (ev.deltaKind === "commandOutput" || ev.deltaKind === "fileChangeOutput") &&
      ev.turnId &&
      ev.itemId;

    for (const win of state.inFlightDetailLoads.values()) {
      if (evNode) {
        if (win.reqNodeId && win.reqNodeId !== evNode) continue;
        if (!win.reqNodeId && win.nodeKey !== evNode) continue;
      } else if (win.nodeKey !== fallbackNodeKey) {
        continue;
      }
      if (ev.type === "approval_resolved") {
        if (evTid && evTid !== win.tid) {
          continue;
        }
      } else if (
        ev.type !== "hello" &&
        ev.type !== "resync_required" &&
        !(evTid && evTid === win.tid)
      ) {
        continue;
      }
      if (!win.cmdWindows) win.cmdWindows = new Map();
      if (typeof win.totalBytes !== "number") win.totalBytes = 0;

      if (isCmdDelta) {
        const cmdKey = String(ev.turnId) + "\u0000" + String(ev.itemId) + "\u0000" + String(ev.deltaKind);
        const evHasOffsets = Boolean(
          ev.hasOffsets || (typeof ev.startOffset === "number" && typeof ev.endOffset === "number" && ev.endOffset > 0)
        );
        const evStart = evHasOffsets ? Number(ev.startOffset || 0) : 0;
        const evEnd = evHasOffsets ? Number(ev.endOffset || 0) : 0;
        const rawDelta = String(ev.delta || "");
        let rec = win.cmdWindows.get(cmdKey);

        const pushNewCmdRecord = () => {
          const wState = createEmptyOutputWindowState(Boolean(ev.truncated));
          appendRawToWindowState(wState, rawDelta);
          const boundedStr = formatOutputWindowState(wState);
          const cp = Object.assign({}, ev, {
            delta: boundedStr,
            truncated: Boolean(wState.truncated || ev.truncated),
          });
          const approx = approxBufferedEventBytes(cp);
          Object.defineProperty(cp, "__approxBytes", { value: approx, writable: true, enumerable: false });
          Object.defineProperty(cp, "__cmdWindowKey", { value: cmdKey, writable: true, enumerable: false });
          const newRec = {
            wState,
            eventObj: cp,
            hasOffsets: evHasOffsets,
            startOffset: evStart,
            endOffset: evEnd,
          };
          win.cmdWindows.set(cmdKey, newRec);
          win.events.push(cp);
          win.totalBytes += approx;
        };

        if (!rec) {
          pushNewCmdRecord();
        } else if (rec.hasOffsets && evHasOffsets) {
          if (evEnd <= rec.endOffset) {
            // Already covered by buffered window; only advance metadata if newer.
            if (Number(ev.seq || 0) > Number(rec.eventObj.seq || 0)) {
              rec.eventObj.seq = ev.seq;
              rec.eventObj.ts = ev.ts;
              const bytes = approxBufferedEventBytes(rec.eventObj);
              win.totalBytes += bytes - rec.eventObj.__approxBytes;
              rec.eventObj.__approxBytes = bytes;
              enforceLoadWindowByteBudget(win);
            }
            continue;
          }
          if (evStart > rec.endOffset) {
            // Byte gap between in-flight command deltas: flag overflow reload and start a fresh segment.
            win.overflowed = true;
            pushNewCmdRecord();
            enforceLoadWindowByteBudget(win);
            continue;
          }
          win.totalBytes = Math.max(0, win.totalBytes - Number(rec.eventObj.__approxBytes || 0));
          const rawBytes = utf8ByteLen(rawDelta);
          const spanBytes = evEnd - evStart;
          if (evStart <= rec.startOffset && rawBytes === spanBytes) {
            rec.wState = createEmptyOutputWindowState(Boolean(ev.truncated));
            appendRawToWindowState(rec.wState, rawDelta);
            rec.startOffset = evStart;
            rec.endOffset = evEnd;
            rec.eventObj.startOffset = evStart;
            rec.eventObj.endOffset = evEnd;
          } else {
            let tailChunk = "";
            if (evStart === rec.endOffset) {
              tailChunk = rawDelta;
            } else if (rawBytes === spanBytes) {
              tailChunk = sliceFromUTF8ByteOffset(rawDelta, rec.endOffset - evStart);
            } else {
              tailChunk = sliceSuffixMaxUTF8Bytes(rawDelta, evEnd - rec.endOffset).tailSlice;
            }
            if (tailChunk) {
              appendRawToWindowState(rec.wState, tailChunk);
            }
            rec.endOffset = evEnd;
            rec.eventObj.endOffset = evEnd;
          }
          if (ev.truncated) rec.wState.truncated = true;
          rec.eventObj.hasOffsets = true;
          rec.eventObj.delta = formatOutputWindowState(rec.wState);
          rec.eventObj.truncated = Boolean(rec.wState.truncated || ev.truncated);
          rec.eventObj.ts = ev.ts;
          rec.eventObj.seq = ev.seq;
          const pos = win.events.indexOf(rec.eventObj);
          if (pos >= 0 && pos < win.events.length - 1) {
            win.events.splice(pos, 1);
            win.events.push(rec.eventObj);
          }
          const approx = approxBufferedEventBytes(rec.eventObj);
          rec.eventObj.__approxBytes = approx;
          win.totalBytes += approx;
        } else {
          win.totalBytes = Math.max(0, win.totalBytes - Number(rec.eventObj.__approxBytes || 0));
          appendRawToWindowState(rec.wState, rawDelta);
          if (ev.truncated) rec.wState.truncated = true;
          rec.hasOffsets = false;
          rec.eventObj.hasOffsets = false;
          delete rec.eventObj.startOffset;
          delete rec.eventObj.endOffset;
          rec.eventObj.delta = formatOutputWindowState(rec.wState);
          rec.eventObj.truncated = Boolean(rec.wState.truncated || ev.truncated);
          rec.eventObj.ts = ev.ts;
          rec.eventObj.seq = ev.seq;
          const pos = win.events.indexOf(rec.eventObj);
          if (pos >= 0 && pos < win.events.length - 1) {
            win.events.splice(pos, 1);
            win.events.push(rec.eventObj);
          }
          const approx = approxBufferedEventBytes(rec.eventObj);
          rec.eventObj.__approxBytes = approx;
          win.totalBytes += approx;
        }
        enforceLoadWindowByteBudget(win);
        continue;
      }

      const cp = Object.assign({}, ev);
      if (typeof cp.delta !== "string") cp.delta = "";
      if (ev.turn) cp.turn = cloneTurnClient(ev.turn);
      if (ev.approval) cp.approval = Object.assign({}, ev.approval);
      if (Array.isArray(ev.pendingApprovals)) {
        cp.pendingApprovals = ev.pendingApprovals.map((pa) =>
          pa && typeof pa === "object" ? Object.assign({}, pa) : pa
        );
      }
      let approx = approxBufferedEventBytes(cp);
      if (win.totalBytes + approx > IN_FLIGHT_LOAD_MAX_BYTES) {
        win.overflowed = true;
        if (cp.type === "approval_requested" && cp.approval) {
          cp.approval = makeOverflowApprovalStub(cp.approval);
          approx = approxBufferedEventBytes(cp);
        } else if (Array.isArray(cp.pendingApprovals) && cp.pendingApprovals.length > 0) {
          cp.pendingApprovals = cp.pendingApprovals.map(makeOverflowApprovalStub);
          approx = approxBufferedEventBytes(cp);
        }
        if (approx > IN_FLIGHT_LOAD_MAX_BYTES) {
          continue;
        }
        if (win.totalBytes + approx > IN_FLIGHT_LOAD_MAX_BYTES) {
          enforceLoadWindowByteBudget(win, IN_FLIGHT_LOAD_MAX_BYTES - approx);
        }
        if (win.totalBytes + approx > IN_FLIGHT_LOAD_MAX_BYTES) {
          continue;
        }
      }
      Object.defineProperty(cp, "__approxBytes", { value: approx, writable: true, enumerable: false });
      win.events.push(cp);
      win.totalBytes += approx;
    }
  }

  function mergeFetchedThreadWithLiveUpdates(fetchedTd, preExistingTd, bufferedEvents, tid) {
    const fetchedSeq = Number((fetchedTd && fetchedTd.seq) || 0);
    const out = Object.assign({}, fetchedTd, { id: rawThreadId(fetchedTd.id || tid) || tid });
    const turns = Array.isArray(fetchedTd.turns) ? fetchedTd.turns.map(cloneTurnClient) : [];
    let sawReplayGap = false;

    const upsertLocalTurn = (incTurn) => {
      if (!incTurn || !incTurn.id) return;
      const idx = turns.findIndex((t) => t && t.id === incTurn.id);
      if (idx >= 0) {
        turns[idx] = mergeTurnSnapshotsClient(turns[idx], incTurn);
      } else {
        turns.push(mergeTurnSnapshotsClient(null, incTurn));
      }
    };

    let maxSeq = fetchedSeq;
    const fetchedNode = String(fetchedTd.nodeId || (preExistingTd && preExistingTd.nodeId) || "").trim();
    const apprMap = new Map();
    if (Array.isArray(fetchedTd.pendingApprovals)) {
      fetchedTd.pendingApprovals.forEach((pa) => {
        if (!pa || !pa.approvalKey) return;
        const paNode = String(pa.nodeId || fetchedNode || "").trim();
        if (fetchedNode && paNode && paNode !== fetchedNode) return;
        if (!isApprovalSupersededByRecentResolve(pa.approvalKey, fetchedSeq, paNode, tid, pa.connEpoch, pa.approvalRev)) {
          apprMap.set(pa.approvalKey, pa);
        }
      });
    }

    (bufferedEvents || []).forEach((ev) => {
      if (!ev || !ev.type) return;
      const evSeq = Number(ev.seq || 0);
      if (evSeq > maxSeq) maxSeq = evSeq;
      const hasStrictSeqOrder = fetchedSeq > 0 && evSeq > 0;
      if (hasStrictSeqOrder && evSeq <= fetchedSeq) {
        return;
      }

      if (ev.type === "hello" || ev.type === "resync_required") {
        if (Array.isArray(ev.pendingApprovals)) {
          const evNode = String(ev.nodeId || "").trim();
          if (!evNode || !fetchedNode || evNode === fetchedNode) {
            apprMap.clear();
          }
          ev.pendingApprovals.forEach((pa) => {
            if (!pa || !pa.approvalKey || rawThreadId(pa.threadId) !== tid) return;
            const paNode = String(pa.nodeId || evNode || fetchedNode || "").trim();
            if (fetchedNode && paNode && paNode !== fetchedNode) return;
            if (!isApprovalSupersededByRecentResolve(pa.approvalKey, evSeq, paNode, tid, pa.connEpoch, pa.approvalRev)) {
              apprMap.set(pa.approvalKey, pa);
            }
          });
        }
        return;
      }
      if (ev.type === "approval_requested" && ev.approval && ev.approval.approvalKey) {
        const paNode = String(ev.approval.nodeId || ev.nodeId || "").trim();
        if (fetchedNode && paNode && paNode !== fetchedNode) return;
        if (rawThreadId(ev.approval.threadId || ev.threadId) === tid &&
            !isApprovalSupersededByRecentResolve(ev.approval.approvalKey, evSeq, paNode, tid,
              ev.approval.connEpoch || ev.connEpoch, ev.approval.approvalRev)) {
          apprMap.set(ev.approval.approvalKey, ev.approval);
        }
        return;
      }
      if (ev.type === "approval_resolved" && ev.approvalKey) {
        const evNode = String(ev.nodeId || "").trim();
        const evResolvedTid = ev.threadId ? rawThreadId(ev.threadId) : "";
        if (
          (!fetchedNode || !evNode || evNode === fetchedNode) &&
          (!evResolvedTid || evResolvedTid === tid)
        ) {
          const current = apprMap.get(ev.approvalKey);
          if ((!current?.approvalRev || !ev.approvalRev || current.approvalRev === ev.approvalRev) &&
              (!current?.connEpoch || !ev.connEpoch || current.connEpoch === ev.connEpoch)) {
            apprMap.delete(ev.approvalKey);
          }
        }
        return;
      }
      if (ev.type === "turn_updated" && ev.turn) {
        upsertLocalTurn(ev.turn);
        if (ev.turn.tokenUsage) out.tokenUsage = ev.turn.tokenUsage;
        return;
      }
      if (ev.type === "delta" && ev.turnId && ev.itemId) {
        let turn = turns.find((t) => t && t.id === ev.turnId);
        if (!turn) {
          turn = { id: ev.turnId, status: "inProgress", items: [] };
          turns.push(turn);
        }
        if (!isTerminalTurnStatus(turn.status)) {
          const res = applyDeltaToTurnObject(turn, ev);
          if (res && res.gap) sawReplayGap = true;
        }
      }
    });

    if (preExistingTd && rawThreadId(preExistingTd.id) === tid) {
      const curSeq = Number(preExistingTd.seq || 0);
      if (curSeq > maxSeq) maxSeq = curSeq;
      if (preExistingTd.tokenUsage && !out.tokenUsage) {
        out.tokenUsage = preExistingTd.tokenUsage;
      }
      (preExistingTd.turns || []).forEach((curTurn) => {
        if (!curTurn || !curTurn.id) return;
        const idx = turns.findIndex((t) => t && t.id === curTurn.id);
        if (idx >= 0) {
          // The older live copy only supplies fields absent from the newer authoritative snapshot.
          turns[idx] = (fetchedSeq > 0 && fetchedSeq >= curSeq) ||
            (isTerminalTurnStatus(turns[idx].status) && !isTerminalTurnStatus(curTurn.status))
            ? mergeTurnSnapshotsClient(curTurn, turns[idx])
            : mergeTurnSnapshotsClient(turns[idx], curTurn);
        } else if (!fetchedSeq || curSeq > fetchedSeq || isTerminalTurnStatus(curTurn.status)) {
          turns.push(mergeTurnSnapshotsClient(null, curTurn));
        }
      });
    }

    out.turns = turns;
    out.seq = maxSeq;
    out.pendingApprovals = Array.from(apprMap.values());
    out.hasPendingApproval = out.pendingApprovals.length > 0;
    if (sawReplayGap) {
      Object.defineProperty(out, "__needsGapReload", { value: true, enumerable: false });
    }
    if (turns.length > 0 || (fetchedTd && fetchedTd.isRunning && turns.length === 0)) {
      if (turns.length > 0) {
        recomputeThreadRunningState(out);
      }
    }
    return out;
  }

  async function loadThreadDetail(threadId, scrollBottom, expectedGen, explicitNodeId, verifyOwner = false) {
    const tid = rawThreadId(threadId);
    if (!tid) return false;
    const reqNodeId = verifyOwner ? "" : String(
      explicitNodeId ||
        (rawThreadId(state.activeThreadId) === tid ? state.activeThreadNodeId : "") ||
        getKnownThreadNodeId(tid) ||
        ""
    ).trim();
    const nodeAtStart = reqNodeId || currentNodeKey();
    const threadKey = nodeAtStart + "::" + tid;
    state.detailReqSeq += 1;
    const reqId = state.detailReqSeq;
    const loadWindow = {
      reqId,
      nodeKey: nodeAtStart,
      reqNodeId,
      tid,
      events: [],
      totalBytes: 0,
      cmdWindows: new Map(),
      overflowed: false,
    };
    state.inFlightDetailLoads.set(reqId, loadWindow);

    try {
      const data = await apiFetch(
        withNodeQuery("/gateway/codex/threads/" + encodeURIComponent(tid), reqNodeId)
      );
      if (expectedGen !== undefined && state.switchGeneration !== expectedGen) return false;
      if (state.activeThreadId !== tid) return false;
      if (reqNodeId && state.activeThreadNodeId && state.activeThreadNodeId !== reqNodeId) {
        return false;
      }
      if (!reqNodeId && currentNodeKey() !== nodeAtStart) return false;
      const lastApplied = Number(state.appliedDetailReqByThread.get(threadKey) || 0);
      if (reqId < lastApplied) {
        if (state.activeThread && rawThreadId(state.activeThread.id) === tid) {
          return true;
        }
        return false;
      }

      const candTd = data && data.thread && typeof data.thread === "object" ? data.thread : null;
      const candTid = candTd ? rawThreadId(candTd.id) : "";
      if (!candTd || !candTid) return false;
      if (candTid !== tid) {
        showToast("会话详情目标不匹配，已拒绝绑定错误会话", true);
        return false;
      }
      const respNodeId = String(candTd.nodeId || "").trim();
      if ((reqNodeId && respNodeId && respNodeId !== reqNodeId) ||
          (verifyOwner && state.hasMultiNode && !respNodeId)) {
        showToast("会话详情归属节点不匹配，已拒绝跨节点绑定", true);
        return false;
      }
      const rawTd = candTd;
      if (!Array.isArray(rawTd.pendingApprovals) && Array.isArray(data && data.pendingApprovals)) {
        rawTd.pendingApprovals = data.pendingApprovals;
      }
      const resolvedNodeId = String(reqNodeId || respNodeId || "").trim();
      if (resolvedNodeId) {
        rawTd.nodeId = resolvedNodeId;
        observeNodeId(resolvedNodeId);
      }
      if (resolvedNodeId && Array.isArray(rawTd.pendingApprovals)) {
        rawTd.pendingApprovals.forEach((pa) => {
          if (pa && !pa.nodeId) pa.nodeId = resolvedNodeId;
        });
      }

      const prevTargetNode = currentTargetCodexNodeId();
      state.appliedDetailReqByThread.set(threadKey, reqId);
      const td = mergeFetchedThreadWithLiveUpdates(
        rawTd,
        state.activeThread,
        loadWindow.events,
        tid
      );
      delete td.__syntheticFromWS;
      state.pendingSwitchDetail = false;
      if (resolvedNodeId) {
        td.nodeId = resolvedNodeId;
        state.activeThreadNodeId = resolvedNodeId;
        state.activeNodeId = resolvedNodeId;
        recordThreadNode(tid, resolvedNodeId);
        invalidateFrozenTakeoverIfChanged();
      }
      state.activeThread = td;
      if (state.codexWS && (state.codexWSNodeId || "") !== desiredCodexWSNodeId()) {
        connectCodexWS();
      }
      if (resolvedNodeId && resolvedNodeId !== prevTargetNode) syncSettingsOwner();
      if (td.cwd) {
        const cleanCwd = stripNodeHintFromPath(td.cwd);
        const cwdOwnerNode = String(resolvedNodeId || state.activeNodeId || "").trim();
        state.newThreadCwd = cleanCwd;
        state.newThreadCwdNodeId = cwdOwnerNode;
        if (resolvedNodeId) {
          state.newThreadNodeId = resolvedNodeId;
        }
        try {
          const lsKeys = lastCwdStorageKeys();
          localStorage.setItem(lsKeys.cwdKey, cleanCwd);
          if (cwdOwnerNode) localStorage.setItem(lsKeys.nodeKey, cwdOwnerNode);
          else localStorage.removeItem(lsKeys.nodeKey);
        } catch (_) {}
      }

      // Sync thread-scoped pending approvals into state map without resurrecting WS-resolved approvals
      const prevSubmitting = new Set();
      for (const [k, v] of state.pendingApprovals.entries()) {
        if (rawThreadId(v.threadId) !== tid) continue;
        const vNode = String((v && v.nodeId) || "").trim();
        if (resolvedNodeId && vNode && vNode !== resolvedNodeId) continue;
        if (v && v.status === "submitting") {
          prevSubmitting.add(k);
          prevSubmitting.add(v.approvalKey);
        }
        state.pendingApprovals.delete(k);
      }
      if (Array.isArray(td.pendingApprovals)) {
        td.pendingApprovals.forEach((pa) => {
          if (!pa || !pa.approvalKey) return;
          if (resolvedNodeId && !pa.nodeId) pa.nodeId = resolvedNodeId;
          const paNode = String(pa.nodeId || resolvedNodeId || "").trim();
          const ck = makeApprovalCompositeKey(paNode, tid, pa.approvalKey);
          if (!isApprovalSupersededByRecentResolve(pa.approvalKey, td.seq, paNode, tid, pa.connEpoch, pa.approvalRev)) {
            if ((prevSubmitting.has(ck) || prevSubmitting.has(pa.approvalKey)) && !pa.status) {
              pa.status = "submitting";
            }
            state.pendingApprovals.set(ck, pa);
          }
        });
      }

      if (td.model) {
        renderModelSelect(td.model, "thread_load");
      }
      if (td.reasoningEffort) {
        setEffortSelectValue(td.reasoningEffort);
      } else if (td.model) {
        syncEffortPickerForModel(td.model, { reason: "thread_load" });
      }

      renderActiveThreadHeader();
      renderFullThreadStream(td, { incremental: !scrollBottom });
      if (typeof updateThreadSummaryInPlace === "function") {
        let detailUpdatedMs = getThreadCompletedMs(td);
        if (Array.isArray(td.turns) && td.turns.length > 0) {
          for (let i = td.turns.length - 1; i >= 0; i--) {
            const tr = td.turns[i];
            if (!tr || !tr.id || tr.id === "history_paginated_notice" || tr.id === "history_truncated_notice") continue;
            const trMs = Number(tr.completedAtMs || tr.startedAtMs || 0);
            if (trMs > detailUpdatedMs) detailUpdatedMs = trMs;
            break;
          }
        }
        updateThreadSummaryInPlace(
          tid,
          {
            isRunning: Boolean(td.isRunning),
            activeTurnId: String(td.activeTurnId || ""),
            hasPendingApproval: Boolean(
              td.hasPendingApproval || (Array.isArray(td.pendingApprovals) && td.pendingApprovals.length > 0)
            ),
            updatedAtMs: detailUpdatedMs || undefined,
            seq: Number(td.seq || 0),
            immediateRender: true,
          },
          resolvedNodeId
        );
      }
      if (typeof onWorkspaceOrThreadSwitched === "function") onWorkspaceOrThreadSwitched();
      if (typeof reconcileSubmittedDraftForActiveThread === "function") {
        reconcileSubmittedDraftForActiveThread(td);
      }
      renderApprovalsForActiveThread();
      syncComposerModePlaceholder();
      syncSendingStateForCurrentScope();
      if (scrollBottom) {
        scrollStreamToBottom(true);
      } else if (state.scrollPinnedBottom) {
        scrollStreamToBottom(false);
      } else if (typeof syncScrollBottomButtonVisibility === "function") {
        syncScrollBottomButtonVisibility();
      }
      if (loadWindow.overflowed || td.__needsGapReload) {
        scheduleGapDetailReload(tid, resolvedNodeId);
      }
      return true;
    } catch (err) {
      const lastApplied = Number(state.appliedDetailReqByThread.get(threadKey) || 0);
      if (
        lastApplied > reqId &&
        state.activeThread &&
        rawThreadId(state.activeThread.id) === tid &&
        (!reqNodeId || !state.activeThreadNodeId || state.activeThreadNodeId === reqNodeId)
      ) {
        return true;
      }
      if (
        (expectedGen === undefined || state.switchGeneration === expectedGen) &&
        state.activeThreadId === tid &&
        (!reqNodeId || !state.activeThreadNodeId || state.activeThreadNodeId === reqNodeId)
      ) {
        showToast("读取线程详情失败：" + err.message, true);
      }
      return false;
    } finally {
      state.inFlightDetailLoads.delete(reqId);
    }
  }

  function renderActiveThreadHeader() {
    const td = state.activeThread;
    if (!td) {
      updateNewThreadHeaderAndLabels();
      return;
    }
    const cleanedTitle = cleanThreadTitle(td.name || td.title || td.preview || uiText("unnamedTask"));
    $("cx-active-title").textContent = cleanedTitle;
    const cwd = stripNodeHintFromPath(td.cwd || state.newThreadCwd || "");
    const isNoProj = !cwd || isNoProjectCwd(cwd);
    const targetNode = currentTargetCodexNodeId();
    const baseName = isNoProj
      ? uiText("noProject")
      : resolveProjectDisplayLabel(cwd, targetNode);
    const tipCwd = isNoProj ? uiText("noProject") : cwd;
    $("cx-active-cwd-text").textContent = baseName || (cwd ? shortenCwd(cwd) : uiText("workspaceShort"));
    setTip($("cx-active-cwd-chip"), tipCwd);
    syncCwdButtonFolderIcon($("cx-active-cwd-chip"), isNoProj);
    $("cx-composer-cwd-label").textContent = baseName || uiText("workspaceShort");
    setTip($("cx-composer-cwd-btn"), tipCwd);
    syncCwdButtonFolderIcon($("cx-composer-cwd-btn"), isNoProj);

    const mobTopTitle = $("cx-topbar-mobile-title");
    if (mobTopTitle) mobTopTitle.textContent = cleanedTitle;
    const mobCwd = $("cx-mobile-cwd-text");
    if (mobCwd) mobCwd.textContent = baseName || uiText("workspaceShort");
    syncCwdButtonFolderIcon($("cx-mobile-cwd-btn"), isNoProj);
    const mobTitle = $("cx-mobile-title-text");
    if (mobTitle) mobTitle.textContent = cleanedTitle;

    const branch = isNoProj
      ? ""
      : (parseGitBranch(td.gitInfo) || (state.liveGitStatus && state.liveGitStatus.branch) || "");
    const mobBranchChip = $("cx-mobile-branch-chip");
    const mobBranchText = $("cx-mobile-branch-text");
    if (branch) {
      if (mobBranchText) mobBranchText.textContent = branch;
      if (mobBranchChip) mobBranchChip.classList.remove("hidden");
    } else {
      if (mobBranchChip) mobBranchChip.classList.add("hidden");
    }

    if (typeof syncComposerNodeAndBranchContext === "function") {
      syncComposerNodeAndBranchContext();
    }
    syncSendingStateForCurrentScope();
    renderTelemetryPill();
  }

  function formatCompactCount(n) {
    const v = Number(n || 0);
    if (!Number.isFinite(v) || v <= 0) return "";
    if (v >= 1000000) return (v / 1000000).toFixed(1) + "M";
    if (v >= 1000) return (v / 1000).toFixed(1) + "k";
    return String(v);
  }

  function renderTelemetryPill() {
    const pill = $("cx-telemetry-pill");
    if (!pill) return;
    const showCtx = !(state.codexSettings && state.codexSettings.general && state.codexSettings.general.desktop && state.codexSettings.general.desktop.showContextWindowUsage === false);
    if (!showCtx) {
      pill.classList.add("hidden");
      return;
    }
    const parts = [];
    const isEn = resolveEffectiveUILang() === "en";
    const td = state.activeThread;
    if (td && td.tokenUsage) {
      let tu = td.tokenUsage;
      if (typeof tu === "string") {
        try { tu = JSON.parse(tu); } catch (_) { tu = null; }
      }
      if (tu && typeof tu === "object") {
        const last = tu.last || tu.total || tu;
        const tot = Number(last.totalTokens || last.total_tokens || last.inputTokens || 0);
        const cached = Number(last.cachedInputTokens || last.cached_input_tokens || 0);
        const inp = Number(last.inputTokens || last.input_tokens || 0);
        if (tot > 0) parts.push((isEn ? "Ctx " : "上下文 ") + formatCompactCount(tot));
        if (inp > 0 && cached > 0) {
          parts.push((isEn ? "Cache " : "缓存 ") + Math.min(100, Math.round((cached / inp) * 100)) + "%");
        }
      }
    }
    if (parts.length > 0) {
      pill.textContent = parts.join(" · ");
      pill.classList.remove("hidden");
    } else {
      pill.classList.add("hidden");
    }
  }

  function syncComposerModePlaceholder() {
    const input = $("cx-composer-input");
    if (!input) return;
    const td = state.activeThread;
    const hasActiveTurn = !!(td && (td.activeTurnId || td.isRunning));
    if (hasActiveTurn) {
      input.placeholder = uiText("placeholderSteer");
    } else {
      const sc =
        state.sendMessageShortcut ||
        (typeof window !== "undefined" &&
          window.AgyUIPrefs &&
          typeof window.AgyUIPrefs.getState === "function" &&
          window.AgyUIPrefs.getState().sendMessageShortcut) ||
        "";
      input.placeholder = sc === "modEnter" ? uiText("placeholderModEnter") : uiText("placeholderEnter");
    }
  }

  // ---- Turn & Item Incremental Renderer ----
  // A large turn can straddle pages in the middle of a UTF-8 code point.
  // Consume a single complete turn before replacing its truncated preview.
  async function readHistoryPage(td, node, valid) {
    let cursor = td.nextHistoryCursor;
    const visited = new Set();
    const parts = [];
    let decoder, turnId, total;
    const invalid = () => new Error("历史记录不完整或与当前会话不匹配");
    while (cursor) {
      visited.add(cursor);
      const page = await apiFetch(withNodeQuery("/gateway/codex/threads/" +
        encodeURIComponent(td.id) + "/turns?cursor=" + encodeURIComponent(cursor), node));
      if (!valid()) return null;
      if (!Array.isArray(page?.turns) || rawThreadId(page.threadId) !== rawThreadId(td.id) ||
          (page.nodeId && page.nodeId !== (node || "local")) ||
          (page.hasMore && !page.nextCursor) || visited.has(page.nextCursor)) throw invalid();
      const turns = page.turns;
      const chunk = turns[0]?.historyChunk;
      if (chunk) {
        if (!parts.length) {
          decoder = new TextDecoder("utf-8", { fatal: true });
          turnId = turns[0].id;
          total = chunk.total;
        }
        if (turns.length !== 1 || turns[0].id !== turnId || chunk.index !== parts.length ||
            chunk.total !== total || !Number.isSafeInteger(total) || total < 1) throw invalid();
        const raw = atob(chunk.data);
        const bytes = new Uint8Array(raw.length);
        for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
        parts.push(decoder.decode(bytes, { stream: parts.length + 1 < total }));
        if (parts.length < total) {
          cursor = page.nextCursor;
          continue;
        }
        turns[0] = JSON.parse(parts.join(""));
        if (turns[0]?.id !== turnId) throw invalid();
      } else if (parts.length) throw invalid();
      if (turns.some(t => !t?.id || t.historyChunk ||
          (t.threadId && rawThreadId(t.threadId) !== rawThreadId(td.id)))) throw invalid();
      return page;
    }
    throw invalid();
  }

  async function loadHistoryPage(td, button) {
    const generation = state.switchGeneration;
    const node = state.activeThreadNodeId;
    const cursor = td.nextHistoryCursor;
    const valid = () => state.activeThread === td && state.switchGeneration === generation &&
      node === state.activeThreadNodeId && cursor === td.nextHistoryCursor;
    if (button.disabled || !cursor || !valid()) return;
    button.disabled = true;
    try {
      const page = await readHistoryPage(td, node, valid);
      if (!valid() || !page) return;
      const existing = (td.turns || []).filter(t => t.id !== "history_paginated_notice");
      const indexes = new Map(existing.map((t, i) => [t.id, i]));
      const earlier = [];
      for (const turn of page.turns) {
        const idx = indexes.get(turn.id);
        if (idx === undefined) {
          earlier.push(turn);
          continue;
        }
        const shown = existing[idx];
        if (!shown.truncated && !shown.hasMoreItems) continue;
        if (turn.totalItems > (turn.items || []).length) {
          const ids = new Set((turn.items || []).map(item => item.id));
          const tail = (shown.items || []).filter(item =>
            item.id !== "turn_items_paginated_notice" && !ids.has(item.id));
          turn.items = (turn.items || []).concat(tail);
        }
        if (!isTerminalTurnStatus(shown.status) || isTerminalTurnStatus(turn.status)) {
          existing[idx] = turn;
        }
      }
      const vp = $("cx-stream-viewport");
      const before = vp.scrollHeight - vp.scrollTop;
      const prevTurnNavIdx = state.turnNavIndex;
      td.turns = earlier.concat(existing);
      td.nextHistoryCursor = page.nextCursor || "";
      td.historyTruncated = !!td.nextHistoryCursor;
      renderFullThreadStream(td, {
        preserveTurnIndex: prevTurnNavIdx > 0 ? prevTurnNavIdx + earlier.length : undefined,
      });
      vp.scrollTop = Math.max(0, vp.scrollHeight - before);
    } catch (err) {
      if (valid()) showToast("加载历史记录失败：" + err.message, true);
    } finally {
      button.disabled = false;
    }
  }

  function getNextElementChild(parent, prevNode) {
    if (!parent) return null;
    if (prevNode) {
      if (prevNode.nextElementSibling !== undefined) return prevNode.nextElementSibling;
      if (Array.isArray(parent.children)) {
        const idx = parent.children.indexOf(prevNode);
        return idx >= 0 ? (parent.children[idx + 1] || null) : null;
      }
      return null;
    }
    if (parent.firstElementChild !== undefined) return parent.firstElementChild;
    if (Array.isArray(parent.children)) return parent.children[0] || null;
    return parent.firstChild || null;
  }

  function placeChildAfterCursor(parent, child, prevCursor) {
    if (!parent || !child || child.id === "sub") return prevCursor;
    if (!parent.nodeType && Array.isArray(parent.children)) {
      if (child.parentElement !== parent && !parent.children.includes(child)) {
        parent.appendChild(child);
      }
      return child;
    }
    const expectedSlot = getNextElementChild(parent, prevCursor);
    if (child.parentElement === parent && expectedSlot === child) {
      return child;
    }
    if (!expectedSlot) {
      if (child.parentElement === parent && parent.lastChild === child) {
        return child;
      }
      parent.appendChild(child);
      return child;
    }
    if (typeof parent.insertBefore === "function") {
      if (Array.isArray(parent.children) && child.parentNode === parent && typeof parent.removeChild === "function") {
        parent.removeChild(child);
      }
      parent.insertBefore(child, expectedSlot);
      return child;
    }
    parent.appendChild(child);
    return child;
  }

  function renderFullThreadStream(td, renderOpts) {
    const list = $("cx-stream-list");
    const hero = $("cx-empty-hero");
    const turns = Array.isArray(td.turns) ? td.turns : [];
    const threadNodeKey = String((td && td.nodeId) || state.activeThreadNodeId || "").trim();
    const threadKey = threadNodeKey + "::" + rawThreadId(td && td.id);
    const canIncremental = Boolean(
      renderOpts &&
        renderOpts.incremental &&
        list &&
        list.nodeType === 1 &&
        list.__renderedThreadKey === threadKey &&
        typeof list.querySelectorAll === "function"
    );

    if (!canIncremental) {
      clearElementChildren(list);
      if (list) list.__renderedThreadKey = threadKey;
      if (td.nextHistoryCursor) {
        const earlier = makeActionButton("加载完整历史记录", "cx-secondary-btn", () => loadHistoryPage(td, earlier));
        earlier.setAttribute("data-history-load-more", "1");
        list.appendChild(earlier);
      }
      if (!td.nextHistoryCursor && turns.length === 0) {
        hero.classList.remove("hidden");
        if (typeof syncTurnNavigatorState === "function") syncTurnNavigatorState();
        return;
      }
      hero.classList.add("hidden");
      turns.forEach((turn) => {
        upsertTurnElement(turn, { historical: true, skipTurnNavSync: true });
      });
    } else {
      let cursor = null;
      let earlierBtn = typeof list.querySelector === "function" ? list.querySelector('[data-history-load-more="1"]') : null;
      if (earlierBtn && earlierBtn.id === "sub") earlierBtn = null;
      if (td.nextHistoryCursor) {
        if (!earlierBtn) {
          const createdBtn = makeActionButton("加载完整历史记录", "cx-secondary-btn", () => loadHistoryPage(td, createdBtn));
          createdBtn.setAttribute("data-history-load-more", "1");
          earlierBtn = createdBtn;
        }
        cursor = placeChildAfterCursor(list, earlierBtn, null);
      } else if (earlierBtn && typeof earlierBtn.remove === "function") {
        earlierBtn.remove();
      }

      const validTurnIds = new Set(turns.filter((t) => t && t.id).map((t) => String(t.id)));
      const mountedTurns = Array.from(list.querySelectorAll("[data-turn-id]") || []);
      mountedTurns.forEach((node) => {
        if (!node || node.parentElement !== list) return;
        const tidAttr = typeof node.getAttribute === "function" ? node.getAttribute("data-turn-id") : "";
        if (tidAttr && !validTurnIds.has(tidAttr) && typeof node.remove === "function") {
          node.remove();
        }
      });

      if (!td.nextHistoryCursor && turns.length === 0) {
        hero.classList.remove("hidden");
        if (typeof syncTurnNavigatorState === "function") syncTurnNavigatorState();
        return;
      }
      hero.classList.add("hidden");
      turns.forEach((turn) => {
        if (!turn || !turn.id) return;
        upsertTurnElement(turn, { historical: true, skipTurnNavSync: true });
        const tEl = typeof list.querySelector === "function"
          ? list.querySelector('[data-turn-id="' + CSS.escape(turn.id) + '"]')
          : null;
        if (tEl && tEl.id !== "sub") {
          cursor = placeChildAfterCursor(list, tEl, cursor);
        }
      });
    }

    if (typeof syncTurnNavigatorState === "function") {
      if (renderOpts && typeof renderOpts.preserveTurnIndex === "number" && renderOpts.preserveTurnIndex >= 1) {
        state.turnNavIndex = renderOpts.preserveTurnIndex;
        syncTurnNavigatorState();
      } else if (canIncremental && !state.scrollPinnedBottom && state.turnNavIndex >= 1) {
        syncTurnNavigatorState();
      } else {
        syncTurnNavigatorState({ pinToEnd: true });
      }
    }
  }

  function upsertTurnElement(turn, opts) {
    if (!turn || !turn.id) return;
    $("cx-empty-hero").classList.add("hidden");
    const list = $("cx-stream-list");
    let turnEl = list.querySelector('[data-turn-id="' + CSS.escape(turn.id) + '"]');
    const isNewTurnEl = !turnEl;
    if (!turnEl) {
      turnEl = document.createElement("div");
      turnEl.className = "cx-turn-block";
      turnEl.setAttribute("data-turn-id", turn.id);
      list.appendChild(turnEl);
    }

    const items = Array.isArray(turn.items) ? turn.items : [];
    const keepIds = new Set(items.filter((it) => it && it.id).map((it) => it.id));
    if (typeof turnEl.querySelectorAll === "function") {
      const existingNodes = turnEl.querySelectorAll("[data-item-id]") || [];
      Array.from(existingNodes).forEach((node) => {
        const nid = node && typeof node.getAttribute === "function" ? node.getAttribute("data-item-id") : "";
        if (typeof isOptimisticUserItemId === "function" && isOptimisticUserItemId(nid) && !keepIds.has(nid) && typeof node.remove === "function") {
          node.remove();
        }
      });
    }
    if (Array.isArray(turnEl.children)) {
      for (let i = turnEl.children.length - 1; i >= 0; i--) {
        const child = turnEl.children[i];
        const cid = child && typeof child.getAttribute === "function" ? child.getAttribute("data-item-id") : "";
        if (typeof isOptimisticUserItemId === "function" && isOptimisticUserItemId(cid) && !keepIds.has(cid)) {
          if (typeof child.remove === "function") child.remove();
          turnEl.children.splice(i, 1);
        }
      }
    }
    if (items.length > 0 && typeof renderTurnTimelineNative === "function") {
      renderTurnTimelineNative(turnEl, turn, items, opts);
    } else {
      items.forEach((item) => {
        upsertTurnItemElement(turnEl, turn.id, item, turn.diff, {
          deferFoldedOutput: true,
          historical: Boolean(opts?.historical),
        });
      });
    }

    if (turn.plan && typeof renderTurnPlanCard === "function") {
      renderTurnPlanCard(turnEl, turn);
    } else if (typeof clearTurnPlanCard === "function") {
      clearTurnPlanCard(turnEl);
    }

    if (typeof renderTurnFileChangeSummaryBar === "function") {
      renderTurnFileChangeSummaryBar(turnEl, turn);
    }
    if (typeof renderTurnFooterBar === "function") {
      renderTurnFooterBar(turnEl, turn);
    }
    if (!opts?.skipTurnNavSync && typeof syncTurnNavigatorState === "function") {
      syncTurnNavigatorState({ pinToEnd: Boolean(isNewTurnEl && state.scrollPinnedBottom) });
    }
    if (typeof syncRightRailIndicatorDot === "function") {
      syncRightRailIndicatorDot();
    }

    // Route live turn-level errors to top-center 3000ms floating toast without inline layout shift
    const errBanner = turnEl.querySelector(".cx-turn-error");
    if (errBanner && typeof errBanner.remove === "function") {
      errBanner.remove();
    }
    const errText = extractTurnErrorText(turn.error);
    if (errText) {
      turnEl.setAttribute("data-turn-status", "error");
      if (opts && opts.historical) {
        turnEl.__lastToastedErr = errText;
      } else if (turnEl.__lastToastedErr !== errText) {
        turnEl.__lastToastedErr = errText;
        if (typeof showToast === "function") {
          showToast(errText, true);
        }
      }
    } else {
      turnEl.__lastToastedErr = "";
    }
  }

  const pendingExpandedOutputFlushes = new Map();
  let expandedOutputFlushQueued = false;

  function lookupLatestTurnItem(turnId, itemId) {
    if (!state.activeThread || !Array.isArray(state.activeThread.turns)) return null;
    const turn = state.activeThread.turns.find((t) => t && t.id === turnId);
    if (!turn || !Array.isArray(turn.items)) return null;
    const item = turn.items.find((it) => it && it.id === itemId);
    return item ? { turn, item } : null;
  }

  function flushExpandedOutputDom() {
    expandedOutputFlushQueued = false;
    if (pendingExpandedOutputFlushes.size === 0) return;
    const entries = Array.from(pendingExpandedOutputFlushes.values());
    pendingExpandedOutputFlushes.clear();

    const list = $("cx-stream-list");
    if (!list) return;

    entries.forEach(({ turnId, itemId }) => {
      const found = lookupLatestTurnItem(turnId, itemId);
      if (!found) return;
      const turnEl = list.querySelector('[data-turn-id="' + CSS.escape(turnId) + '"]');
      if (!turnEl) return;
      const el = turnEl.querySelector('[data-item-id="' + CSS.escape(itemId) + '"]');
      if (!el) return;
      const itemKey = turnId + ":" + itemId;
      const type = found.item.type || "agentMessage";
      if (type === "commandExecution") {
        const outText = found.item.aggregatedOutput || "";
        el.__latestCmdOutput = outText;
        if (state.expandedItems.has(itemKey)) {
          el.querySelector(".cx-cmd-output-box").textContent = outText;
        }
      } else if (type === "fileChange") {
        const parsedDiff = extractFileChangesSummary(found.item, found.turn.diff);
        el.querySelector(".cx-fold-title").textContent = parsedDiff.title;
        if (state.expandedItems.has(itemKey)) {
          renderDiffLines(el.querySelector(".cx-diff-box"), parsedDiff.diffText);
        }
      }
    });

    if (state.scrollPinnedBottom) {
      scrollStreamToBottom(false);
    } else if (typeof syncScrollBottomButtonVisibility === "function") {
      syncScrollBottomButtonVisibility();
    }
  }

  function scheduleExpandedOutputDomFlush(turnId, itemId) {
    const itemKey = turnId + ":" + itemId;
    pendingExpandedOutputFlushes.set(itemKey, { turnId, itemId });
    if (expandedOutputFlushQueued) return;
    expandedOutputFlushQueued = true;
    scheduleNextFrame(flushExpandedOutputDom);
  }

  function extractTurnErrorText(errRaw) {
    if (!errRaw) return "";
    if (typeof errRaw === "string") return errRaw === "null" ? "" : errRaw;
    if (typeof errRaw === "object" && errRaw.message) return String(errRaw.message);
    return "";
  }

  function extractUserMessagePayload(item) {
    if (!item || typeof item !== "object") return { text: "", images: [] };
    let text = String(item.text || "");
    const images = [];
    const addImage = (rawPath) => {
      if (typeof rawPath !== "string") return;
      const trimmed = rawPath.trim();
      if (trimmed && !images.includes(trimmed)) {
        images.push(trimmed);
      }
    };
    const consumeContentList = (contentList) => {
      if (!Array.isArray(contentList)) return;
      const textParts = [];
      contentList.forEach((c) => {
        if (typeof c === "string") {
          textParts.push(c);
        } else if (c && typeof c === "object") {
          if (c.type === "localImage" || c.type === "image") {
            addImage(c.path);
          } else if (c.text) {
            textParts.push(c.text);
          }
        }
      });
      if (!text && textParts.length > 0) text = textParts.join("\n");
    };
    if (Array.isArray(item.images)) {
      item.images.forEach(addImage);
    }
    if (Array.isArray(item.content)) {
      consumeContentList(item.content);
    }
    if (item.raw) {
      let rawObj = item.raw;
      if (typeof rawObj === "string") {
        try { rawObj = JSON.parse(rawObj); } catch (_) { rawObj = null; }
      }
      if (rawObj && Array.isArray(rawObj.content)) {
        consumeContentList(rawObj.content);
      }
    }
    return { text, images };
  }

  // ---- 1:1 ChatGPT.app (Codex) Native Output Helpers ----
  function extractReasoningPlainText(item) {
    if (!item || typeof item !== "object") return "";
    const chunks = [];
    const pushVal = (v) => {
      if (typeof v === "string") {
        const t = v.trim();
        if (t) chunks.push(t);
      } else if (v && typeof v === "object" && typeof v.text === "string") {
        const t = v.text.trim();
        if (t) chunks.push(t);
      }
    };
    if (Array.isArray(item.summary)) item.summary.forEach(pushVal);
    if (Array.isArray(item.content)) item.content.forEach(pushVal);
    else if (typeof item.content === "string") pushVal(item.content);
    if (typeof item.text === "string") pushVal(item.text);
    return chunks.join("\n\n");
  }

  function summarizeReasoningFirstLine(rawText, isEn) {
    const fallback = isEn ? "Thought" : "推理摘要";
    if (!rawText) return fallback;
    const firstLine = String(rawText)
      .replace(/\r\n/g, "\n")
      .split("\n")
      .map((l) =>
        l
          .replace(/^#+\s*/, "")
          .replace(/^[-*+]\s+/, "")
          .replace(/\*\*([^*]+)\*\*/g, "$1")
          .replace(/__([^_]+)__/g, "$1")
          .replace(/`([^`]+)`/g, "$1")
          .trim()
      )
      .find(Boolean);
    if (!firstLine) return fallback;
    return firstLine.length > 68 ? firstLine.slice(0, 67) + "…" : firstLine;
  }

  function formatCommandDurationShort(durationMs) {
    if (typeof durationMs !== "number" || !Number.isFinite(durationMs) || durationMs <= 0) return "";
    if (durationMs >= 60000) {
      const mins = Math.floor(durationMs / 60000);
      const secs = Math.round((durationMs % 60000) / 1000);
      return mins + "m " + secs + "s";
    }
    return (Math.max(100, durationMs) / 1000).toFixed(1) + "s";
  }

  function basenameFromAnyPath(rawPath) {
    const clean = String(rawPath || "").replace(/[\\/]+$/, "");
    if (!clean) return "";
    const parts = clean.split(/[\\/]/);
    return parts[parts.length - 1] || clean;
  }

  function stripShellCommandWrapper(rawCmd) {
    let s = String(rawCmd || "").trim();
    if (!s) return "";
    const shellMatch = s.match(/^(?:\/usr\/bin\/env\s+)?(?:\/(?:usr\/)?bin\/)?(?:zsh|bash|sh)\s+-(?:l?c|cl)\s+([\s\S]+)$/i);
    if (shellMatch) {
      s = shellMatch[1].trim();
      if (
        (s.startsWith("'") && s.endsWith("'") && s.length >= 2) ||
        (s.startsWith('"') && s.endsWith('"') && s.length >= 2)
      ) {
        s = s.slice(1, -1).trim();
      }
    }
    return s;
  }

  function summarizeCommandExecutionNative(item, isEn, isRunning) {
    const actions = Array.isArray(item && item.commandActions) ? item.commandActions : [];
    if (actions.length > 0) {
      const normType = (t) => String(t || "").trim().toLowerCase().replace(/[_-]/g, "");
      const allReads = actions.every((a) => {
        const nt = normType(a && a.type);
        return nt === "read" || nt === "readfile";
      });
      if (allReads) {
        if (actions.length === 1) {
          const targetName = actions[0].name || basenameFromAnyPath(actions[0].path) || (isEn ? "file" : "文件");
          return isRunning
            ? (isEn ? "Reading " + targetName + "…" : "正在读取 " + targetName + "…")
            : (isEn ? "Read " + targetName : "读取了 " + targetName);
        }
        return isRunning
          ? (isEn ? "Reading " + actions.length + " files…" : "正在读取 " + actions.length + " 个文件…")
          : (isEn ? "Read " + actions.length + " files" : "读取了 " + actions.length + " 个文件");
      }
      const allSearches = actions.every((a) => {
        const nt = normType(a && a.type);
        return nt === "search" || nt === "grep" || nt === "ripgrep";
      });
      if (allSearches) {
        const q = String(actions[0].query || actions[0].path || "").trim();
        const qShort = q.length > 42 ? q.slice(0, 41) + "…" : q;
        if (qShort) {
          return isRunning
            ? (isEn ? "Searching " + qShort + "…" : "正在搜索 " + qShort + "…")
            : (isEn ? "Searched " + qShort : "搜索了 " + qShort);
        }
        return isRunning ? (isEn ? "Searching files…" : "正在搜索代码…") : (isEn ? "Searched files" : "搜索了代码");
      }
      const allLists = actions.every((a) => {
        const nt = normType(a && a.type);
        return nt === "listfiles" || nt === "list" || nt === "ls" || nt === "listdir";
      });
      if (allLists) {
        const dirName = basenameFromAnyPath(actions[0].path || "");
        if (dirName) {
          return isRunning
            ? (isEn ? "Listing " + dirName + "…" : "正在列出目录 " + dirName + "…")
            : (isEn ? "Listed " + dirName : "列出了目录 " + dirName);
        }
        return isRunning ? (isEn ? "Listing directory…" : "正在列出目录…") : (isEn ? "Listed directory" : "列出了目录");
      }
    }

    const stripped = stripShellCommandWrapper(item && item.command);
    const isSimpleShort =
      Boolean(stripped) &&
      stripped.length <= 80 &&
      !stripped.includes("\n") &&
      !stripped.includes("\r") &&
      !/[;|]|&&|\|\|/.test(stripped);
    if (isSimpleShort) {
      return isRunning
        ? (isEn ? "Running " + stripped + "…" : "正在运行 " + stripped + "…")
        : (isEn ? "Ran " + stripped : "已运行 " + stripped);
    }
    return isRunning ? (isEn ? "Running command…" : "正在运行命令…") : (isEn ? "Ran command" : "已运行命令");
  }

  function isItemFailedOrDeclined(item) {
    if (!item || typeof item !== "object") return false;
    if (typeof item.exitCode === "number" && item.exitCode !== 0) return true;
    const st = String(item.status || "").trim().toLowerCase();
    return st === "failed" || st === "error" || st === "declined" || st === "cancelled" || st === "canceled" || st === "rejected";
  }

  function isItemCompletedForWorkGroup(item, turnTerminal) {
    if (!item || typeof item !== "object") return false;
    if (isItemFailedOrDeclined(item)) return false;
    const st = String(item.status || "").trim().toLowerCase();
    if (st === "inprogress" || st === "in_progress" || st === "running" || st === "pending") {
      return Boolean(turnTerminal);
    }
    if (st === "completed" || st === "done" || st === "succeeded") return true;
    if (typeof item.exitCode === "number" && item.exitCode === 0) return true;
    return Boolean(turnTerminal);
  }

  function isTurnFailedStatus(status) {
    const st = String(status || "").trim().toLowerCase();
    return st === "failed" || st === "error" || st === "interrupted" || st === "cancelled" || st === "canceled";
  }

  function formatNativeWorkedDuration(ms, isEn) {
    const n = Number(ms);
    if (!Number.isFinite(n) || n <= 0) return "";
    if (n < 1000) {
      if (n < 100) return isEn ? "Worked for <1s" : "用时 <1秒";
      const s0 = (n / 1000).toFixed(1).replace(/\.0$/, "");
      return isEn ? "Worked for " + s0 + "s" : "用时 " + s0 + "秒";
    }
    if (n < 60000) {
      const sec = n / 1000;
      const secStr = sec < 10 && Math.abs(sec - Math.round(sec)) >= 0.05
        ? sec.toFixed(1).replace(/\.0$/, "")
        : String(Math.round(sec));
      return isEn ? "Worked for " + secStr + "s" : "用时 " + secStr + "秒";
    }
    const totalSec = Math.round(n / 1000);
    const hours = Math.floor(totalSec / 3600);
    const mins = Math.floor((totalSec % 3600) / 60);
    const secs = totalSec % 60;
    if (isEn) {
      const p = [];
      if (hours > 0) p.push(hours + "h");
      if (mins > 0) p.push(mins + "m");
      if (secs > 0 || p.length === 0) p.push(secs + "s");
      return "Worked for " + p.join(" ");
    }
    const p = [];
    if (hours > 0) p.push(hours + "小时");
    if (mins > 0) p.push(mins + "分钟");
    if (secs > 0 || p.length === 0) p.push(secs + "秒");
    return "用时 " + p.join(" ");
  }

  function parseItemRawObject(item) {
    if (!item || typeof item !== "object") return {};
    let rawObj = item.raw;
    if (typeof rawObj === "string") {
      try {
        rawObj = JSON.parse(rawObj);
      } catch (_) {
        rawObj = {};
      }
    }
    if (rawObj && typeof rawObj === "object") return rawObj;
    return item;
  }

  function isSubAgentItemType(type) {
    const t = String(type || "").trim().toLowerCase();
    return t === "subagentactivity" || t === "sub_agent_activity" || t === "collabagenttoolcall" || t === "collab_agent_tool_call";
  }

  function formatSubAgentShortName(agentPath, fallbackId) {
    const raw = String(agentPath || "").trim();
    if (raw) {
      const cleaned = raw.replace(/^\/+/, "").replace(/^root\//i, "");
      const parts = cleaned.split("/").filter(Boolean);
      return parts.length > 0 ? parts[parts.length - 1] : raw;
    }
    const fid = String(fallbackId || "").trim();
    return fid ? fid.slice(0, 8) : "agent";
  }

  function extractSubAgentRecords(item) {
    if (!item || typeof item !== "object") return [];
    const raw = parseItemRawObject(item);
    const t = String(item.type || "").trim().toLowerCase();
    if (t === "subagentactivity" || t === "sub_agent_activity") {
      const threadId = String(raw.agentThreadId || raw.agent_thread_id || item.agentThreadId || item.agent_thread_id || "").trim();
      const agentPath = String(raw.agentPath || raw.agent_path || item.agentPath || item.agent_path || "").trim();
      const kind = String(raw.kind || item.kind || "").trim().toLowerCase();
      const model = String(raw.model || item.model || "").trim();
      const effort = String(raw.reasoningEffort || raw.reasoning_effort || item.reasoningEffort || item.reasoning_effort || "").trim();
      const key = threadId || agentPath || item.id;
      let status = "running";
      if (kind === "completed") status = "completed";
      else if (kind === "interrupted") status = "interrupted";
      else if (kind === "failed" || kind === "error") status = "failed";
      return [
        {
          key,
          threadId,
          agentPath,
          name: formatSubAgentShortName(agentPath, threadId || item.id),
          kind,
          status,
          model,
          effort,
          item,
        },
      ];
    }
    if (t === "collabagenttoolcall" || t === "collab_agent_tool_call") {
      const toolName = String(raw.tool || item.tool || "").trim();
      const rawSt = String(raw.status || item.status || "").trim().toLowerCase();
      const receiverIds = Array.isArray(raw.receiverThreadIds)
        ? raw.receiverThreadIds
        : Array.isArray(raw.receiver_thread_ids)
        ? raw.receiver_thread_ids
        : [];
      const statesMap =
        raw.agentsStates && typeof raw.agentsStates === "object"
          ? raw.agentsStates
          : raw.agents_states && typeof raw.agents_states === "object"
          ? raw.agents_states
          : {};
      const mapKeys = Object.keys(statesMap);
      const ids = receiverIds.length > 0 ? receiverIds : mapKeys.length > 0 ? mapKeys : [item.id];
      return ids.map((rid) => {
        const stObj = statesMap[rid] || {};
        const stVal = String(stObj.status || rawSt || "").trim().toLowerCase();
        let status = "running";
        if (stVal === "completed" || stVal === "done" || stVal === "succeeded") status = "completed";
        else if (stVal === "interrupted") status = "interrupted";
        else if (stVal === "failed" || stVal === "errored" || stVal === "error") status = "failed";
        const ap = String(stObj.agentPath || stObj.agent_path || stObj.name || "").trim();
        return {
          key: String(rid || item.id),
          threadId: String(rid || ""),
          agentPath: ap,
          name: formatSubAgentShortName(ap, rid || toolName || item.id),
          kind: toolName || stVal || "collab",
          status,
          model: String(stObj.model || "").trim(),
          effort: String(stObj.reasoningEffort || stObj.reasoning_effort || "").trim(),
          item,
        };
      });
    }
    return [];
  }

  function isItemRunningNow(item, turnTerminal) {
    if (!item || typeof item !== "object" || turnTerminal) return false;
    if (isItemFailedOrDeclined(item)) return false;
    const st = String(item.status || "").trim().toLowerCase();
    if (st === "inprogress" || st === "in_progress" || st === "running" || st === "pending") return true;
    const t = String(item.type || "").trim().toLowerCase();
    if (t === "commandexecution" && !st && typeof item.exitCode !== "number") return true;
    return false;
  }

  function countEditedFilesInItem(item) {
    if (!item || item.type !== "fileChange") return 0;
    let rawChanges = item.changes;
    if (typeof rawChanges === "string") {
      try {
        rawChanges = JSON.parse(rawChanges);
      } catch (_) {
        rawChanges = null;
      }
    }
    if (Array.isArray(rawChanges) && rawChanges.length > 0) return rawChanges.length;
    if (rawChanges && typeof rawChanges === "object") {
      const kLen = Object.keys(rawChanges).length;
      if (kLen > 0) return kLen;
    }
    return 1;
  }

  function extractGeneratedImagePath(item) {
    if (!item || typeof item !== "object") return "";
    const t = String(item.type || "").trim().toLowerCase();
    const raw = parseItemRawObject(item);
    const kind = String(raw.kind || item.kind || "").trim().toLowerCase();
    if (t === "imagegeneration" || t === "image_generation" || (t === "extension" && kind.includes("image_gen"))) {
      return String(raw.savedPath || raw.saved_path || item.savedPath || "").trim();
    }
    return "";
  }

  function computeEffectiveTurnDurationMs(turn, items) {
    let minStart = Number(turn && turn.startedAtMs) > 0 ? Number(turn.startedAtMs) : 0;
    let maxEnd = Number(turn && turn.completedAtMs) > 0 ? Number(turn.completedAtMs) : 0;
    (items || []).forEach((it) => {
      if (!it || typeof it !== "object") return;
      const raw = parseItemRawObject(it);
      const s = Number(it.startedAtMs || raw.startedAtMs || 0);
      const e = Number(it.completedAtMs || raw.completedAtMs || 0);
      if (s > 0 && (minStart === 0 || s < minStart)) minStart = s;
      if (e > 0 && e > maxEnd) maxEnd = e;
    });
    if (minStart > 0 && maxEnd >= minStart) {
      return maxEnd - minStart;
    }
    return 0;
  }

  function getNativeActivityIconSVG(kind) {
    if (kind === "edit") {
      return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>';
    }
    if (kind === "command") {
      return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3"/><polyline points="7.5 14.5 10.5 11.5 7.5 8.5"/><line x1="12.5" y1="14.5" x2="16.5" y2="14.5"/></svg>';
    }
    if (kind === "search") {
      return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><line x1="20" y1="20" x2="16.65" y2="16.65"/></svg>';
    }
    if (kind === "tool") {
      return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/></svg>';
    }
    return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15 14"/></svg>';
  }

  function getSubAgentBadgesHTML(count) {
    const n = Math.max(1, Math.min(3, Number(count) || 1));
    const specs = [
      {
        tone: "tone-coral",
        svg: '<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2.5 14.3 8.2 20.4 7.6 15.8 11.8 18.2 17.6 12.6 14.7 7.8 18.4 9 12.4 3.8 8.8 9.8 8.2Z"/></svg>',
      },
      {
        tone: "tone-blue",
        svg: '<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="12" cy="6.5" r="2.6"/><circle cx="7.2" cy="11.5" r="2.6"/><circle cx="16.8" cy="11.5" r="2.6"/><circle cx="9.2" cy="17.2" r="2.6"/><circle cx="14.8" cy="17.2" r="2.6"/></svg>',
      },
      {
        tone: "tone-teal",
        svg: '<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 3 19.5 18.5H4.5Z"/></svg>',
      },
    ];
    let html = '<span class="cx-subagent-badges" aria-hidden="true">';
    for (let i = 0; i < n; i++) {
      html += '<span class="cx-subagent-badge-dot ' + specs[i].tone + '">' + specs[i].svg + "</span>";
    }
    html += "</span>";
    return html;
  }

  function formatSubAgentGroupSummary(agents, isEn) {
    const total = Array.isArray(agents) ? agents.length : 0;
    let runningCount = 0;
    let failedCount = 0;
    let interruptedCount = 0;
    (agents || []).forEach((a) => {
      if (a.status === "running") runningCount += 1;
      else if (a.status === "failed") failedCount += 1;
      else if (a.status === "interrupted") interruptedCount += 1;
    });
    if (isEn) {
      const noun = total === 1 ? "agent" : "agents";
      if (runningCount > 0) return total + " " + noun + " running";
      if (failedCount > 0) return total + " " + noun + " failed";
      if (interruptedCount > 0) return total + " " + noun + " interrupted";
      return total + " " + noun + " completed";
    }
    if (runningCount > 0) return total + " 个智能体 运行中";
    if (failedCount > 0) return total + " 个智能体 异常";
    if (interruptedCount > 0) return total + " 个智能体 已中断";
    return total + " 个智能体 已完成";
  }

  function formatNativeActivitySegmentSummary(segItems, isEn, turnTerminal) {
    let cmdCount = 0;
    let fileCount = 0;
    let webCount = 0;
    let mcpCount = 0;
    let imageCount = 0;
    let reasoningCount = 0;
    let runningCount = 0;
    let failedCount = 0;

    (segItems || []).forEach((it) => {
      if (!it) return;
      if (isItemRunningNow(it, turnTerminal)) runningCount += 1;
      if (isItemFailedOrDeclined(it)) failedCount += 1;
      if (it.type === "commandExecution") cmdCount += 1;
      else if (it.type === "fileChange") fileCount += countEditedFilesInItem(it);
      else if (it.type === "webSearch") webCount += 1;
      else if (it.type === "mcpToolCall" || it.type === "dynamicToolCall") mcpCount += 1;
      else if (it.type === "imageView" || it.type === "imageGeneration") imageCount += 1;
      else if (it.type === "reasoning") reasoningCount += 1;
    });

    const isLive = runningCount > 0;
    let iconKind = "clock";
    if (fileCount > 0) iconKind = "edit";
    else if (cmdCount > 0) iconKind = "command";
    else if (webCount > 0) iconKind = "search";
    else if (mcpCount > 0) iconKind = "tool";

    // Single unambiguous read/search command -> reuse readable native command phrase
    if (
      segItems.length === 1 &&
      segItems[0].type === "commandExecution" &&
      Array.isArray(segItems[0].commandActions) &&
      segItems[0].commandActions.length > 0 &&
      !isLive
    ) {
      const singleLabel = summarizeCommandExecutionNative(segItems[0], isEn, false);
      if (singleLabel && singleLabel !== "已运行命令" && singleLabel !== "Ran command") {
        return { label: singleLabel, iconKind, isLive, failedCount };
      }
    }

    const parts = [];
    if (fileCount > 0) {
      if (isEn) {
        parts.push((isLive ? "Editing " : "Edited ") + fileCount + (fileCount === 1 ? " file" : " files"));
      } else {
        parts.push((isLive ? "正在编辑 " : "已编辑 ") + fileCount + " 个文件");
      }
    }
    if (cmdCount > 0) {
      if (isEn) {
        parts.push((isLive ? "Running " : "Ran ") + cmdCount + (cmdCount === 1 ? " command" : " commands"));
      } else {
        parts.push((isLive ? "正在执行 " : "已运行 ") + cmdCount + " 条命令");
      }
    }
    if (webCount > 0) {
      parts.push(
        isEn
          ? (isLive ? "Searching web (" : "Searched web (") + webCount + ")"
          : (isLive ? "正在搜索网页 " : "已搜索网页 ") + webCount + " 次"
      );
    }
    if (mcpCount > 0) {
      parts.push(
        isEn
          ? (isLive ? "Calling " : "Called ") + mcpCount + (mcpCount === 1 ? " tool" : " tools")
          : (isLive ? "正在调用 " : "已调用 ") + mcpCount + " 次工具"
      );
    }
    if (imageCount > 0) {
      parts.push(
        isEn
          ? (isLive ? "Viewing " : "Viewed ") + imageCount + (imageCount === 1 ? " image" : " images")
          : (isLive ? "正在查看 " : "已查看 ") + imageCount + " 张图片"
      );
    }
    if (parts.length === 0) {
      if (reasoningCount > 0) {
        parts.push(isEn ? (isLive ? "Thinking…" : "Thought") : isLive ? "思考中…" : "已思考");
      } else {
        parts.push(
          isEn
            ? (isLive ? "Running " : "Completed ") + segItems.length + (segItems.length === 1 ? " step" : " steps")
            : (isLive ? "正在执行 " : "已执行 ") + segItems.length + " 个步骤"
        );
      }
    }

    const label = isEn ? parts.join(", ") : parts.join("，");
    return { label, iconKind, isLive, failedCount };
  }

  function ensureSubAgentGroupElement(turnEl, turnId, groupId, agents) {
    const groupKey = turnId + ":" + groupId;
    let wgEl =
      typeof turnEl.querySelector === "function"
        ? turnEl.querySelector('[data-work-group-id="' + CSS.escape(groupId) + '"]')
        : null;
    const isOpen = state.expandedItems.has(groupKey);
    const isEn = resolveEffectiveUILang() === "en";
    const summaryLabel = formatSubAgentGroupSummary(agents, isEn);
    const hasLive = (agents || []).some((a) => a.status === "running");
    const badgesHTML = getSubAgentBadgesHTML(agents.length);

    if (!wgEl) {
      wgEl = document.createElement("div");
      wgEl.className = "cx-work-group cx-work-group-subagents" + (isOpen ? " is-open" : "") + (hasLive ? " is-live" : "");
      wgEl.setAttribute("data-work-group-id", groupId);
      wgEl.innerHTML =
        '<button type="button" class="cx-work-group-head" aria-expanded="' +
        String(isOpen) +
        '">' +
        badgesHTML +
        '<span class="cx-work-group-title">' +
        escapeHTML(summaryLabel) +
        "</span>" +
        '<svg class="cx-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 15 12 9 18"/></svg>' +
        "</button>" +
        '<div class="cx-work-group-body' +
        (isOpen ? "" : " hidden") +
        '"><div class="cx-subagent-list"></div></div>';
      const headBtn = wgEl.querySelector(".cx-work-group-head");
      if (headBtn) {
        headBtn.addEventListener("click", () => {
          const body = wgEl.querySelector(".cx-work-group-body");
          const openNow = !state.expandedItems.has(groupKey);
          if (openNow) {
            state.expandedItems.add(groupKey);
            wgEl.classList.add("is-open");
            if (body) body.classList.remove("hidden");
          } else {
            state.expandedItems.delete(groupKey);
            wgEl.classList.remove("is-open");
            if (body) body.classList.add("hidden");
          }
          headBtn.setAttribute("aria-expanded", String(openNow));
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
        });
      }
      turnEl.appendChild(wgEl);
    } else {
      wgEl.classList.toggle("is-open", isOpen);
      wgEl.classList.toggle("is-live", hasLive);
      const titleSpan = wgEl.querySelector(".cx-work-group-title");
      if (titleSpan && titleSpan.textContent !== summaryLabel) titleSpan.textContent = summaryLabel;
      const headBtn = wgEl.querySelector(".cx-work-group-head");
      if (headBtn) headBtn.setAttribute("aria-expanded", String(isOpen));
      const body = wgEl.querySelector(".cx-work-group-body");
      if (body) body.classList.toggle("hidden", !isOpen);
    }

    const listBox = wgEl.querySelector(".cx-subagent-list");
    if (listBox) {
      const tones = ["tone-coral", "tone-blue", "tone-teal"];
      const listHTML = (agents || [])
        .map((a, idx) => {
          const tone = tones[idx % tones.length];
          const metaParts = [];
          if (a.model) metaParts.push(a.model);
          if (a.effort) metaParts.push(a.effort);
          const metaStr = metaParts.join(" · ");
          const stCls =
            a.status === "running"
              ? " is-running"
              : a.status === "failed" || a.status === "interrupted"
              ? " is-failed"
              : "";
          const stText =
            a.status === "running"
              ? isEn
                ? "Running"
                : "运行中"
              : a.status === "failed"
              ? isEn
                ? "Failed"
                : "异常"
              : a.status === "interrupted"
              ? isEn
                ? "Interrupted"
                : "已中断"
              : isEn
              ? "Completed"
              : "已完成";
          return (
            '<div class="cx-subagent-row" data-agent-key="' +
            escapeHTML(a.key) +
            '">' +
            '<span class="cx-subagent-row-left">' +
            '<span class="cx-subagent-badge-dot ' +
            tone +
            '" aria-hidden="true"><svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor"><circle cx="12" cy="12" r="7"/></svg></span>' +
            '<span class="cx-subagent-row-name">' +
            escapeHTML(a.name) +
            "</span>" +
            (metaStr ? '<span class="cx-subagent-row-meta">' + escapeHTML(metaStr) + "</span>" : "") +
            "</span>" +
            '<span class="cx-subagent-row-status' +
            stCls +
            '">' +
            escapeHTML(stText) +
            "</span>" +
            "</div>"
          );
        })
        .join("");
      if (listBox.__lastSubAgentHTML !== listHTML) {
        listBox.__lastSubAgentHTML = listHTML;
        listBox.innerHTML = listHTML;
      }
    }
    return wgEl;
  }

  function ensureNativeActivityGroupElement(turnEl, turnId, groupId, segItems, turnTerminal) {
    const groupKey = turnId + ":" + groupId;
    let wgEl =
      typeof turnEl.querySelector === "function"
        ? turnEl.querySelector('[data-work-group-id="' + CSS.escape(groupId) + '"]')
        : null;
    const isOpen = state.expandedItems.has(groupKey);
    const isEn = resolveEffectiveUILang() === "en";
    const info = formatNativeActivitySegmentSummary(segItems, isEn, turnTerminal);
    const iconHTML = '<span class="cx-work-group-icon" aria-hidden="true">' + getNativeActivityIconSVG(info.iconKind) + "</span>";
    const failHTML =
      info.failedCount > 0
        ? '<span class="cx-work-group-fail-tag">' +
          escapeHTML(isEn ? "· " + info.failedCount + " failed" : "· " + info.failedCount + " 项异常") +
          "</span>"
        : "";

    if (!wgEl) {
      wgEl = document.createElement("div");
      wgEl.className =
        "cx-work-group cx-work-group-activity" +
        (isOpen ? " is-open" : "") +
        (info.isLive ? " is-live" : "") +
        (info.failedCount > 0 ? " is-has-failed" : "");
      wgEl.setAttribute("data-work-group-id", groupId);
      wgEl.innerHTML =
        '<button type="button" class="cx-work-group-head" aria-expanded="' +
        String(isOpen) +
        '">' +
        iconHTML +
        '<span class="cx-work-group-title">' +
        escapeHTML(info.label) +
        "</span>" +
        failHTML +
        '<svg class="cx-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 15 12 9 18"/></svg>' +
        "</button>" +
        '<div class="cx-work-group-body' +
        (isOpen ? "" : " hidden") +
        '"></div>';
      const headBtn = wgEl.querySelector(".cx-work-group-head");
      if (headBtn) {
        headBtn.addEventListener("click", () => {
          const body = wgEl.querySelector(".cx-work-group-body");
          const openNow = !state.expandedItems.has(groupKey);
          if (openNow) {
            state.expandedItems.add(groupKey);
            wgEl.classList.add("is-open");
            if (body) body.classList.remove("hidden");
          } else {
            state.expandedItems.delete(groupKey);
            wgEl.classList.remove("is-open");
            if (body) body.classList.add("hidden");
          }
          headBtn.setAttribute("aria-expanded", String(openNow));
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
        });
      }
      turnEl.appendChild(wgEl);
    } else {
      wgEl.classList.toggle("is-open", isOpen);
      wgEl.classList.toggle("is-live", info.isLive);
      wgEl.classList.toggle("is-has-failed", info.failedCount > 0);
      const iconSpan = wgEl.querySelector(".cx-work-group-icon");
      const nextIconSvg = getNativeActivityIconSVG(info.iconKind);
      if (iconSpan && iconSpan.__lastIconKind !== info.iconKind) {
        iconSpan.__lastIconKind = info.iconKind;
        iconSpan.innerHTML = nextIconSvg;
      }
      const titleSpan = wgEl.querySelector(".cx-work-group-title");
      if (titleSpan && titleSpan.textContent !== info.label) titleSpan.textContent = info.label;
      let failSpan = wgEl.querySelector(".cx-work-group-fail-tag");
      if (info.failedCount > 0) {
        const failTxt = isEn ? "· " + info.failedCount + " failed" : "· " + info.failedCount + " 项异常";
        if (!failSpan) {
          const headBtn = wgEl.querySelector(".cx-work-group-head");
          const chev = headBtn && headBtn.querySelector(".cx-chevron");
          failSpan = document.createElement("span");
          failSpan.className = "cx-work-group-fail-tag";
          failSpan.textContent = failTxt;
          if (headBtn && chev && typeof headBtn.insertBefore === "function") {
            headBtn.insertBefore(failSpan, chev);
          } else if (headBtn) {
            headBtn.appendChild(failSpan);
          }
        } else if (failSpan.textContent !== failTxt) {
          failSpan.textContent = failTxt;
        }
      } else if (failSpan && typeof failSpan.remove === "function") {
        failSpan.remove();
      }
      const headBtn = wgEl.querySelector(".cx-work-group-head");
      if (headBtn) headBtn.setAttribute("aria-expanded", String(isOpen));
      const body = wgEl.querySelector(".cx-work-group-body");
      if (body) body.classList.toggle("hidden", !isOpen);
    }
    return wgEl;
  }

  function ensureCompactionNoteElement(turnEl, groupId) {
    let noteEl =
      typeof turnEl.querySelector === "function"
        ? turnEl.querySelector('[data-work-group-id="' + CSS.escape(groupId) + '"]')
        : null;
    const isEn = resolveEffectiveUILang() === "en";
    const label = isEn ? "Context compacted automatically" : "上下文已自动压缩";
    if (!noteEl) {
      noteEl = document.createElement("div");
      noteEl.className = "cx-compaction-note";
      noteEl.setAttribute("data-work-group-id", groupId);
      noteEl.innerHTML =
        '<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/></svg>' +
        "<span>" +
        escapeHTML(label) +
        "</span>";
      turnEl.appendChild(noteEl);
    } else {
      const sp = noteEl.querySelector("span");
      if (sp && sp.textContent !== label) sp.textContent = label;
    }
    return noteEl;
  }

  function isGroupableIntermediateItem(item, turnTerminal) {
    if (!item || !item.id) return false;
    const t = item.type || "agentMessage";
    if (t === "userMessage" || t === "agentMessage" || t === "plan") return false;
    if (!isItemCompletedForWorkGroup(item, turnTerminal)) return false;
    if (t === "reasoning") {
      return extractReasoningPlainText(item).length > 0;
    }
    return true;
  }

  function formatWorkGroupSummary(groupItems, isEn, turnDurationMs) {
    let itemsDurationMs = 0;
    let cmdCount = 0;
    let fileChangeCount = 0;
    groupItems.forEach((it) => {
      if (typeof it.durationMs === "number" && Number.isFinite(it.durationMs) && it.durationMs > 0) {
        itemsDurationMs += it.durationMs;
      }
      if (it.type === "commandExecution") cmdCount += 1;
      else if (it.type === "fileChange") fileChangeCount += 1;
    });
    const effDurationMs =
      typeof turnDurationMs === "number" && Number.isFinite(turnDurationMs) && turnDurationMs > 0
        ? turnDurationMs
        : itemsDurationMs;
    if (effDurationMs > 0) {
      return formatNativeWorkedDuration(effDurationMs, isEn);
    }
    const parts = [];
    if (cmdCount > 0 && fileChangeCount > 0) {
      parts.push(isEn ? cmdCount + " cmds · " + fileChangeCount + " edits" : "运行了 " + cmdCount + " 条命令 · 修改了 " + fileChangeCount + " 个文件");
    } else if (cmdCount > 0) {
      parts.push(isEn ? "Ran " + cmdCount + (cmdCount === 1 ? " command" : " commands") : "运行了 " + cmdCount + " 条命令");
    } else if (fileChangeCount > 0) {
      parts.push(isEn ? "Edited " + fileChangeCount + (fileChangeCount === 1 ? " file" : " files") : "修改了 " + fileChangeCount + " 个文件");
    } else {
      parts.push(isEn ? "Completed " + groupItems.length + " steps" : "已执行 " + groupItems.length + " 个步骤");
    }
    return parts.join(" · ");
  }

  function hasVisibleItemAfterIndex(items, startIdx) {
    for (let k = startIdx + 1; k < items.length; k++) {
      const nxt = items[k];
      if (!nxt || !nxt.id) continue;
      if (nxt.type === "reasoning" && !extractReasoningPlainText(nxt)) continue;
      if (nxt.type === "agentMessage" && !String(nxt.text || "").trim()) continue;
      return true;
    }
    return false;
  }

  function ensureWorkGroupElement(turnEl, turnId, groupId, groupItems, turnDurationMs) {
    const groupKey = turnId + ":" + groupId;
    let wgEl = typeof turnEl.querySelector === "function"
      ? turnEl.querySelector('[data-work-group-id="' + CSS.escape(groupId) + '"]')
      : null;
    const isOpen = state.expandedItems.has(groupKey);
    const isEn = resolveEffectiveUILang() === "en";
    const summaryLabel = formatWorkGroupSummary(groupItems, isEn, turnDurationMs);

    if (!wgEl) {
      wgEl = document.createElement("div");
      wgEl.className = "cx-work-group" + (isOpen ? " is-open" : "");
      wgEl.setAttribute("data-work-group-id", groupId);
      wgEl.innerHTML =
        '<button type="button" class="cx-work-group-head" aria-expanded="' + String(isOpen) + '">' +
        '<span class="cx-work-group-title">' + escapeHTML(summaryLabel) + "</span>" +
        '<svg class="cx-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 15 12 9 18"/></svg>' +
        "</button>" +
        '<div class="cx-work-group-body' + (isOpen ? "" : " hidden") + '"></div>';
      const headBtn = wgEl.querySelector(".cx-work-group-head");
      if (headBtn) {
        headBtn.addEventListener("click", () => {
          const body = wgEl.querySelector(".cx-work-group-body");
          const openNow = !state.expandedItems.has(groupKey);
          if (openNow) {
            state.expandedItems.add(groupKey);
            wgEl.classList.add("is-open");
            if (body) body.classList.remove("hidden");
          } else {
            state.expandedItems.delete(groupKey);
            wgEl.classList.remove("is-open");
            if (body) body.classList.add("hidden");
          }
          headBtn.setAttribute("aria-expanded", String(openNow));
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
        });
      }
      turnEl.appendChild(wgEl);
    } else {
      wgEl.classList.toggle("is-open", isOpen);
      const titleSpan = wgEl.querySelector(".cx-work-group-title");
      if (titleSpan && titleSpan.textContent !== summaryLabel) titleSpan.textContent = summaryLabel;
      const headBtn = wgEl.querySelector(".cx-work-group-head");
      if (headBtn) headBtn.setAttribute("aria-expanded", String(isOpen));
      const body = wgEl.querySelector(".cx-work-group-body");
      if (body) body.classList.toggle("hidden", !isOpen);
    }
    return wgEl;
  }

  function renderTurnTimelineNative(turnEl, turn, items, opts) {
    const turnTerminal = isTerminalTurnStatus(turn.status);
    const turnRunning = !turnTerminal;
    const turnFailed = isTurnFailedStatus(turn.status);
    const activeGroupIds = new Set();
    let topCursor = null;

    // 1:1 Native ChatGPT Desktop Collapsed Work Summary for completed successful turns:
    // Collapse ALL intermediate steps (commands, tools, reasoning, fileChanges, subagents, commentary updates)
    // into a single clean "用时 X分钟 Y秒 >" toggle, keeping only user messages (incl. mid-turn interjections),
    // an optional opening ack before mid-turn interjection, and the final_answer directly visible.
    if (turnTerminal && !turnFailed) {
      const nonEmptyAgents = [];
      const explicitFinalIds = new Set();
      const userMsgIndices = [];
      for (let i = 0; i < items.length; i++) {
        const it = items[i];
        if (!it || !it.id) continue;
        if (it.type === "userMessage") {
          userMsgIndices.push(i);
        } else if (it.type === "agentMessage" && String(it.text || "").trim()) {
          nonEmptyAgents.push({ idx: i, item: it });
          if (String(it.phase || "").toLowerCase() === "final_answer") {
            explicitFinalIds.add(it.id);
          }
        }
      }
      const keepVisibleAgentIds = new Set(explicitFinalIds);
      if (keepVisibleAgentIds.size === 0 && nonEmptyAgents.length > 0) {
        keepVisibleAgentIds.add(nonEmptyAgents[nonEmptyAgents.length - 1].item.id);
      }
      // If user interjected mid-turn (>= 2 userMessages in the same turn), keep the very first opening
      // commentary ack before the interjection so the interjection keeps its conversational context (1:1 ChatGPT desktop).
      if (userMsgIndices.length >= 2) {
        const firstUserIdx = userMsgIndices[0];
        const secondUserIdx = userMsgIndices[1];
        for (let i = firstUserIdx + 1; i < secondUserIdx; i++) {
          const it = items[i];
          if (it && it.id && it.type === "agentMessage" && String(it.text || "").trim()) {
            keepVisibleAgentIds.add(it.id);
            break;
          }
        }
      }

      // If visible agentMessages do not already embed Markdown images, keep completed generated images
      // directly visible in the top-level stream (1:1 ChatGPT.app image generation output)
      const visibleAgentHasMdImg = items.some(
        (it) =>
          it &&
          it.type === "agentMessage" &&
          keepVisibleAgentIds.has(it.id) &&
          /!\[[^\]]*\]\([^)]+\)/.test(String(it.text || ""))
      );
      const keepVisibleGenImgIds = new Set();
      if (!visibleAgentHasMdImg) {
        items.forEach((it) => {
          if (it && it.id && extractGeneratedImagePath(it)) {
            keepVisibleGenImgIds.add(it.id);
          }
        });
      }

      const workStepItems = [];
      const workStepIdSet = new Set();
      for (let i = 0; i < items.length; i++) {
        const it = items[i];
        if (!it || !it.id) continue;
        if (it.type === "userMessage" || it.type === "plan") continue;
        if (keepVisibleGenImgIds.has(it.id)) continue;
        if (it.type === "reasoning" && !extractReasoningPlainText(it)) {
          const staleNode = typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(it.id) + '"]')
            : null;
          if (staleNode && staleNode.id !== "sub" && typeof staleNode.remove === "function") staleNode.remove();
          continue;
        }
        if (it.type === "agentMessage") {
          if (!String(it.text || "").trim()) {
            const emptyAg = typeof turnEl.querySelector === "function"
              ? turnEl.querySelector('[data-item-id="' + CSS.escape(it.id) + '"]')
              : null;
            if (emptyAg && emptyAg.id !== "sub" && typeof emptyAg.remove === "function") emptyAg.remove();
            continue;
          }
          if (keepVisibleAgentIds.has(it.id)) continue;
        }
        workStepItems.push(it);
        workStepIdSet.add(it.id);
      }

      if (workStepItems.length > 0) {
        const firstUserIdx = userMsgIndices.length > 0 ? userMsgIndices[0] : -1;
        let groupMounted = false;
        const mountUnifiedWorkGroup = () => {
          if (groupMounted) return;
          groupMounted = true;
          const groupId = "wg_turn_" + turn.id;
          activeGroupIds.add(groupId);
          const turnDurMs = computeEffectiveTurnDurationMs(turn, items);
          const wgEl = ensureWorkGroupElement(turnEl, turn.id, groupId, workStepItems, turnDurMs);
          topCursor = placeChildAfterCursor(turnEl, wgEl, topCursor);
          const wgBody = wgEl.querySelector(".cx-work-group-body") || wgEl;
          let wgCursor = null;

          // Deduplicate subAgentActivity/collabAgentToolCall inside completed work-group body too
          const doneAgentsMap = new Map();
          let firstDoneAgentItemId = "";
          workStepItems.forEach((stepItem) => {
            if (!isSubAgentItemType(stepItem.type)) return;
            if (!firstDoneAgentItemId) firstDoneAgentItemId = stepItem.id;
            extractSubAgentRecords(stepItem).forEach((rec) => {
              let existing = doneAgentsMap.get(rec.key);
              if (!existing) {
                existing = {
                  key: rec.key,
                  threadId: rec.threadId,
                  agentPath: rec.agentPath,
                  name: rec.name,
                  model: rec.model,
                  effort: rec.effort,
                  status: rec.status === "running" ? "completed" : rec.status,
                  firstItemId: stepItem.id,
                  items: [stepItem],
                };
                doneAgentsMap.set(rec.key, existing);
              } else {
                if (rec.model && !existing.model) existing.model = rec.model;
                if (rec.effort && !existing.effort) existing.effort = rec.effort;
                if (rec.status === "completed" || rec.status === "interrupted" || rec.status === "failed") {
                  existing.status = rec.status;
                }
                existing.items.push(stepItem);
              }
            });
          });
          let mountedDoneAgents = false;

          workStepItems.forEach((stepItem) => {
            if (isSubAgentItemType(stepItem.type)) {
              const staleSub =
                typeof turnEl.querySelector === "function"
                  ? turnEl.querySelector('[data-item-id="' + CSS.escape(stepItem.id) + '"]')
                  : null;
              if (staleSub && staleSub.id !== "sub" && typeof staleSub.remove === "function") staleSub.remove();
              if (!mountedDoneAgents && doneAgentsMap.size > 0) {
                mountedDoneAgents = true;
                const subId = "wg_done_agents_" + (firstDoneAgentItemId || turn.id);
                activeGroupIds.add(subId);
                const agEl = ensureSubAgentGroupElement(wgBody, turn.id, subId, Array.from(doneAgentsMap.values()));
                wgCursor = placeChildAfterCursor(wgBody, agEl, wgCursor);
              }
              return;
            }
            const existingEl = typeof turnEl.querySelector === "function"
              ? turnEl.querySelector('[data-item-id="' + CSS.escape(stepItem.id) + '"]')
              : null;
            if (existingEl && existingEl.id !== "sub" && existingEl.parentElement && existingEl.parentElement !== wgBody) {
              placeChildAfterCursor(wgBody, existingEl, wgCursor);
            }
            upsertTurnItemElement(wgBody, turn.id, stepItem, turn.diff, {
              deferFoldedOutput: true,
              historical: Boolean(opts?.historical),
              turn,
            });
            const stepEl = typeof wgBody.querySelector === "function"
              ? wgBody.querySelector('[data-item-id="' + CSS.escape(stepItem.id) + '"]')
              : null;
            if (stepEl && stepEl.id !== "sub") {
              wgCursor = placeChildAfterCursor(wgBody, stepEl, wgCursor);
            }
          });
        };

        if (firstUserIdx < 0) {
          mountUnifiedWorkGroup();
        }
        for (let i = 0; i < items.length; i++) {
          const item = items[i];
          if (!item || !item.id || workStepIdSet.has(item.id)) continue;
          if (item.type === "reasoning" && !extractReasoningPlainText(item)) continue;
          if (item.type === "agentMessage" && !String(item.text || "").trim()) continue;
          const existingTop = typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]')
            : null;
          if (existingTop && existingTop.id !== "sub" && existingTop.parentElement && existingTop.parentElement !== turnEl) {
            placeChildAfterCursor(turnEl, existingTop, topCursor);
          }
          upsertTurnItemElement(turnEl, turn.id, item, turn.diff, {
            deferFoldedOutput: true,
            historical: Boolean(opts?.historical),
            turn,
          });
          const curTop = typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]')
            : null;
          if (curTop && curTop.id !== "sub") {
            topCursor = placeChildAfterCursor(turnEl, curTop, topCursor);
          }
          if (i === firstUserIdx) {
            mountUnifiedWorkGroup();
          }
        }
        mountUnifiedWorkGroup();

        if (typeof turnEl.querySelectorAll === "function") {
          const allGroups = turnEl.querySelectorAll("[data-work-group-id]") || [];
          Array.from(allGroups).forEach((gNode) => {
            const gid = gNode && gNode.getAttribute ? gNode.getAttribute("data-work-group-id") : "";
            if (gid && !activeGroupIds.has(gid) && typeof gNode.remove === "function") {
              gNode.remove();
            }
          });
        }
        return;
      }
    }

    // 1:1 Native ChatGPT.app Live / Interrupted Timeline:
    // Segment intermediate steps between user/agent messages into at most 2 clean borderless rows:
    //   1) Sub-agent summary row (deduplicated per turn by agentThreadId/agentPath, anchored at first spawn segment):
    //      e.g. "[badges] 6 个智能体 已完成"
    //   2) Activity summary row (merging commands, fileChanges, searches, MCP tools, non-empty reasoning):
    //      e.g. "[terminal] 已运行 9 条命令" / "[pencil] 已编辑 1 个文件，已运行 13 条命令" / "[terminal] 正在执行 20 条命令"
    const isTopLevelBoundary = (it) => {
      if (!it || !it.id) return false;
      const t = it.type || "agentMessage";
      if (t === "userMessage" || t === "plan") return true;
      if (t === "agentMessage") return Boolean(String(it.text || "").trim());
      return false;
    };

    const segments = [];
    const subAgentByKey = new Map();
    const subAgentOrderBySeg = new Map();
    let curSeg = null;
    const ensureCurrentSeg = () => {
      if (!curSeg) {
        curSeg = { kind: "segment", segIdx: segments.length, items: [] };
        segments.push(curSeg);
      }
      return curSeg;
    };

    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      if (!it || !it.id) continue;
      if (isTopLevelBoundary(it)) {
        curSeg = null;
        segments.push({ kind: "boundary", item: it, itemIndex: i });
        continue;
      }
      if (it.type === "agentMessage" && !String(it.text || "").trim()) {
        if (turnTerminal) {
          const emptyAg =
            typeof turnEl.querySelector === "function"
              ? turnEl.querySelector('[data-item-id="' + CSS.escape(it.id) + '"]')
              : null;
          if (emptyAg && emptyAg.id !== "sub" && typeof emptyAg.remove === "function") emptyAg.remove();
        }
        continue;
      }
      const segObj = ensureCurrentSeg();
      if (isSubAgentItemType(it.type)) {
        const recs = extractSubAgentRecords(it);
        recs.forEach((rec) => {
          let existing = subAgentByKey.get(rec.key);
          if (!existing) {
            existing = {
              key: rec.key,
              threadId: rec.threadId,
              agentPath: rec.agentPath,
              name: rec.name,
              model: rec.model,
              effort: rec.effort,
              status: rec.status,
              firstSegIdx: segObj.segIdx,
              firstItemId: it.id,
              items: [it],
            };
            subAgentByKey.set(rec.key, existing);
            let listForSeg = subAgentOrderBySeg.get(segObj.segIdx);
            if (!listForSeg) {
              listForSeg = [];
              subAgentOrderBySeg.set(segObj.segIdx, listForSeg);
            }
            listForSeg.push(existing);
          } else {
            if (rec.model && !existing.model) existing.model = rec.model;
            if (rec.effort && !existing.effort) existing.effort = rec.effort;
            if (rec.agentPath && !existing.agentPath) {
              existing.agentPath = rec.agentPath;
              existing.name = rec.name;
            }
            if (rec.status === "completed" || rec.status === "interrupted" || rec.status === "failed") {
              existing.status = rec.status;
            } else if (existing.status !== "completed") {
              existing.status = rec.status;
            }
            existing.items.push(it);
          }
        });
        // Remove any stale standalone subAgentActivity card previously mounted at top-level
        const staleSub =
          typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(it.id) + '"]')
            : null;
        if (staleSub && staleSub.id !== "sub" && typeof staleSub.remove === "function") staleSub.remove();
        continue;
      }
      segObj.items.push({ item: it, itemIndex: i });
    }

    if (turnTerminal) {
      subAgentByKey.forEach((ag) => {
        if (ag.status === "running") {
          ag.status = turnFailed ? "interrupted" : "completed";
        }
      });
    }

    segments.forEach((seg) => {
      if (seg.kind === "boundary") {
        const item = seg.item;
        const existingTop =
          typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]')
            : null;
        if (existingTop && existingTop.id !== "sub" && existingTop.parentElement && existingTop.parentElement !== turnEl) {
          placeChildAfterCursor(turnEl, existingTop, topCursor);
        }
        upsertTurnItemElement(turnEl, turn.id, item, turn.diff, {
          deferFoldedOutput: true,
          historical: Boolean(opts?.historical),
          turn,
        });
        const curTop =
          typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]')
            : null;
        if (curTop && curTop.id !== "sub") {
          topCursor = placeChildAfterCursor(turnEl, curTop, topCursor);
        }
        return;
      }

      // 1) Render native borderless sub-agent summary row anchored to this segment (if any new agents started here)
      const newAgents = subAgentOrderBySeg.get(seg.segIdx) || [];
      if (newAgents.length > 0) {
        const agGroupId = "wg_agents_" + newAgents[0].firstItemId;
        activeGroupIds.add(agGroupId);
        const agEl = ensureSubAgentGroupElement(turnEl, turn.id, agGroupId, newAgents);
        topCursor = placeChildAfterCursor(turnEl, agEl, topCursor);
      }

      // 2) Partition remaining items in this segment into visible work steps vs trailing live empty reasoning
      const workItems = [];
      let trailingLiveReasoning = null;
      let compactionItem = null;

      seg.items.forEach(({ item, itemIndex }) => {
        if (item.type === "reasoning" && !extractReasoningPlainText(item)) {
          const isTrailingLive = turnRunning && !hasVisibleItemAfterIndex(items, itemIndex);
          if (isTrailingLive) {
            trailingLiveReasoning = item;
          } else {
            const staleNode =
              typeof turnEl.querySelector === "function"
                ? turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]')
                : null;
            if (staleNode && staleNode.id !== "sub" && typeof staleNode.remove === "function") staleNode.remove();
          }
          return;
        }
        if (item.type === "contextCompaction") {
          compactionItem = item;
          const staleComp =
            typeof turnEl.querySelector === "function"
              ? turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]')
              : null;
          if (staleComp && staleComp.id !== "sub" && typeof staleComp.remove === "function") staleComp.remove();
          return;
        }
        workItems.push(item);
      });

      if (workItems.length > 0) {
        const segGroupId = "wg_seg_" + workItems[0].id;
        activeGroupIds.add(segGroupId);
        const wgEl = ensureNativeActivityGroupElement(turnEl, turn.id, segGroupId, workItems, turnTerminal);
        topCursor = placeChildAfterCursor(turnEl, wgEl, topCursor);
        const wgBody = wgEl.querySelector(".cx-work-group-body") || wgEl;
        let wgCursor = null;
        workItems.forEach((stepItem) => {
          const existingEl =
            typeof turnEl.querySelector === "function"
              ? turnEl.querySelector('[data-item-id="' + CSS.escape(stepItem.id) + '"]')
              : null;
          if (existingEl && existingEl.id !== "sub" && existingEl.parentElement && existingEl.parentElement !== wgBody) {
            placeChildAfterCursor(wgBody, existingEl, wgCursor);
          }
          upsertTurnItemElement(wgBody, turn.id, stepItem, turn.diff, {
            deferFoldedOutput: true,
            historical: Boolean(opts?.historical),
            turn,
          });
          const stepEl =
            typeof wgBody.querySelector === "function"
              ? wgBody.querySelector('[data-item-id="' + CSS.escape(stepItem.id) + '"]')
              : null;
          if (stepEl && stepEl.id !== "sub") {
            wgCursor = placeChildAfterCursor(wgBody, stepEl, wgCursor);
          }
        });
      } else if (compactionItem) {
        const compGroupId = "wg_compact_" + compactionItem.id;
        activeGroupIds.add(compGroupId);
        const compEl = ensureCompactionNoteElement(turnEl, compGroupId);
        topCursor = placeChildAfterCursor(turnEl, compEl, topCursor);
      }

      if (trailingLiveReasoning) {
        upsertTurnItemElement(turnEl, turn.id, trailingLiveReasoning, turn.diff, {
          deferFoldedOutput: true,
          historical: Boolean(opts?.historical),
          isLiveTrailingPlaceholder: true,
        });
        const liveEl =
          typeof turnEl.querySelector === "function"
            ? turnEl.querySelector('[data-item-id="' + CSS.escape(trailingLiveReasoning.id) + '"]')
            : null;
        if (liveEl && liveEl.id !== "sub") {
          topCursor = placeChildAfterCursor(turnEl, liveEl, topCursor);
        }
      }
    });

    if (typeof turnEl.querySelectorAll === "function") {
      const allGroups = turnEl.querySelectorAll("[data-work-group-id]") || [];
      Array.from(allGroups).forEach((gNode) => {
        const gid = gNode && gNode.getAttribute ? gNode.getAttribute("data-work-group-id") : "";
        if (gid && !activeGroupIds.has(gid) && typeof gNode.remove === "function") {
          gNode.remove();
        }
      });
    }
  }

  function clearTurnPlanCard(turnEl) {
    if (!turnEl || typeof turnEl.querySelector !== "function") return;
    const oldPlan = turnEl.querySelector('.cx-plan-card[data-turn-plan="1"]');
    if (oldPlan && oldPlan.id !== "sub" && typeof oldPlan.remove === "function") oldPlan.remove();
  }

  function parseTurnPlanPayload(rawPlan) {
    if (!rawPlan) return null;
    let obj = rawPlan;
    if (typeof obj === "string") {
      const trimmed = obj.trim();
      if (!trimmed || trimmed === "null" || trimmed === "{}") return null;
      try {
        obj = JSON.parse(trimmed);
      } catch (_) {
        return { explanation: trimmed, steps: [] };
      }
    }
    if (!obj || typeof obj !== "object") return null;
    const rawSteps = Array.isArray(obj) ? obj : (Array.isArray(obj.steps) ? obj.steps : (Array.isArray(obj.plan) ? obj.plan : []));
    const steps = [];
    rawSteps.forEach((st) => {
      if (typeof st === "string" && st.trim()) {
        steps.push({ text: st.trim(), status: "pending" });
      } else if (st && typeof st === "object") {
        const lbl = String(st.step || st.text || st.title || st.description || "").trim();
        if (lbl) {
          steps.push({ text: lbl, status: String(st.status || "pending").trim() });
        }
      }
    });
    const explanation = !Array.isArray(obj) && typeof obj.explanation === "string" ? obj.explanation.trim() : "";
    if (!explanation && steps.length === 0) return null;
    return { explanation, steps };
  }

  function renderTurnPlanCard(turnEl, turn) {
    if (!turnEl || !turn || typeof turnEl.querySelector !== "function") return;
    const parsed = parseTurnPlanPayload(turn.plan);
    if (!parsed) {
      clearTurnPlanCard(turnEl);
      return;
    }
    let card = turnEl.querySelector('.cx-plan-card[data-turn-plan="1"]');
    if (!card || card.id === "sub") {
      card = document.createElement("div");
      card.className = "cx-plan-card";
      card.setAttribute("data-turn-plan", "1");
      turnEl.appendChild(card);
    }
    const isEn = resolveEffectiveUILang() === "en";
    const stepsHTML = parsed.steps
      .map((s) => {
        const low = s.status.toLowerCase();
        const isDone = low === "completed" || low === "done";
        const isActive = low === "inprogress" || low === "in_progress" || low === "running";
        const cls = isDone ? " is-done" : isActive ? " is-active" : "";
        const iconSvg = isDone
          ? '<svg class="cx-plan-step-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>'
          : isActive
          ? '<svg class="cx-plan-step-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="5"/></svg>'
          : '<svg class="cx-plan-step-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><circle cx="12" cy="12" r="7"/></svg>';
        return '<div class="cx-plan-step' + cls + '">' + iconSvg + "<span>" + escapeHTML(s.text) + "</span></div>";
      })
      .join("");
    const nextPlanHTML =
      '<div class="cx-plan-head">' +
      '<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>' +
      "<span>" +
      escapeHTML(isEn ? "Plan" : "执行计划") +
      "</span></div>" +
      (parsed.explanation ? '<div class="cx-plan-exp">' + escapeHTML(parsed.explanation) + "</div>" : "") +
      (stepsHTML ? '<div class="cx-plan-steps">' + stepsHTML + "</div>" : "");
    if (card.__lastPlanHTML !== nextPlanHTML) {
      card.__lastPlanHTML = nextPlanHTML;
      card.innerHTML = nextPlanHTML;
    }
  }

  function upsertTurnItemElement(turnEl, turnId, item, turnDiffFallback, opts) {
    if (!item || !item.id) return;
    const itemKey = turnId + ":" + item.id;
    let el = turnEl.querySelector('[data-item-id="' + CSS.escape(item.id) + '"]');
    const type = item.type || "agentMessage";

    if (type === "userMessage") {
      if (!el) {
        el = document.createElement("div");
        el.className = "cx-user-row";
        el.setAttribute("data-item-id", item.id);
        turnEl.appendChild(el);
      }
      const payload = extractUserMessagePayload(item);
      let imgHTML = "";
      if (payload.images.length > 0) {
        const msgNodeId = String(
          item.nodeId ||
            (state.activeThread && state.activeThread.nodeId) ||
            state.activeThreadNodeId ||
            getKnownThreadNodeId(state.activeThreadId) ||
            ""
        ).trim();
        const nodeSuffix =
          msgNodeId && (state.hasMultiNode || msgNodeId !== "local")
            ? "&node=" + encodeURIComponent(msgNodeId)
            : "";
        imgHTML =
          '<div class="cx-user-images">' +
          payload.images
            .map((p, idx) => {
              const srcUrl = "/api/v1/files/raw?path=" + encodeURIComponent(p) + nodeSuffix;
              const fname = String(p || "").split("/").pop() || "image";
              return (
                '<img class="cx-user-thumb" loading="lazy" src="' +
                srcUrl +
                '" data-lightbox-src="' +
                srcUrl +
                '" data-lightbox-name="' +
                escapeHTML(fname) +
                '" data-lightbox-idx="' +
                idx +
                '" alt="' +
                escapeHTML(fname) +
                '" />'
              );
            })
            .join("") +
          "</div>";
      }
      const rawUserText = String(payload.text || "");
      const lineCount = rawUserText ? rawUserText.replace(/\r\n/g, "\n").split("\n").length : 0;
      const isLongUserMsg = lineCount > 6 || rawUserText.length > 380;
      const isExpandedUser = state.expandedUserBubbles.has(itemKey);
      const renderedUserHTML = renderMarkdownSafe(rawUserText);
      let textBodyHTML = renderedUserHTML;
      if (isLongUserMsg) {
        const toggleLabel = escapeHTML(isExpandedUser ? uiText("collapseFull") : uiText("expandFull"));
        textBodyHTML =
          '<div class="cx-user-text-body' +
          (isExpandedUser ? "" : " is-collapsed") +
          '">' +
          renderedUserHTML +
          "</div>" +
          '<button type="button" class="cx-user-expand-btn" data-user-expand-key="' +
          escapeHTML(itemKey) +
          '">' +
          toggleLabel +
          "</button>";
      }
      const isEn = resolveEffectiveUILang() === "en";
      const userTsMs = resolveTurnTimestampMs(opts && opts.turn, "user", item);
      const userTimeText = userTsMs ? formatNativeChatTimestamp(userTsMs, "user") : "";
      const userTimeAbs = userTsMs ? formatAbsoluteTimestamp(userTsMs) : "";
      const userRefAttr = escapeHTML(String(turnId || "") + "::" + String(item.id || ""));
      const copyTip = escapeHTML(isEn ? "Copy message" : "复制提问");
      const editTip = escapeHTML(isEn ? "Edit message" : "编辑提问");
      const userFooterHTML =
        '<div class="cx-msg-footer cx-user-footer-bar">' +
        (userTimeText
          ? '<span class="cx-msg-footer-time"' +
            (userTimeAbs ? ' data-mgy-tip="' + escapeHTML(userTimeAbs) + '"' : "") +
            ">" +
            escapeHTML(userTimeText) +
            "</span>"
          : "") +
        '<button type="button" class="cx-msg-footer-btn" data-cx-copy-user="' +
        userRefAttr +
        '" data-mgy-tip="' +
        copyTip +
        '" aria-label="' +
        copyTip +
        '">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
        '<rect x="9" y="9" width="13" height="13" rx="2" ry="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>' +
        "</svg></button>" +
        '<button type="button" class="cx-msg-footer-btn" data-cx-reuse-user="' +
        userRefAttr +
        '" data-mgy-tip="' +
        editTip +
        '" aria-label="' +
        editTip +
        '">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
        '<path d="M17 3a2.83 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/><path d="m15 5 4 4"/>' +
        "</svg></button>" +
        "</div>";
      const nextUserHTML = '<div class="cx-user-bubble">' + imgHTML + textBodyHTML + "</div>" + userFooterHTML;
      if (el.__lastUserHTML !== nextUserHTML) {
        el.__lastUserHTML = nextUserHTML;
        el.innerHTML = nextUserHTML;
      }
      return;
    }

    if (type === "agentMessage") {
      if (!el) {
        el = document.createElement("div");
        el.className = "cx-agent-prose";
        el.setAttribute("data-item-id", item.id);
        turnEl.appendChild(el);
      }
      const rawText = item.text || "";
      if (el.__lastRawText !== rawText) {
        el.__lastRawText = rawText;
        el.innerHTML = renderMarkdownSafe(rawText);
      }
      return;
    }

    if (type === "reasoning") {
      const combined = extractReasoningPlainText(item);
      const isEn = resolveEffectiveUILang() === "en";
      if (!combined) {
        if (opts && opts.isLiveTrailingPlaceholder) {
          if (!el || !el.classList || !el.classList.contains("cx-thinking-live")) {
            if (el && typeof el.remove === "function") el.remove();
            el = document.createElement("div");
            el.className = "cx-thinking-live";
            el.setAttribute("data-item-id", item.id);
            turnEl.appendChild(el);
          }
          const nextThinkingHTML =
            '<span class="cx-thinking-dot" aria-hidden="true"></span><span>' +
            escapeHTML(isEn ? "Thinking…" : "思考中…") +
            "</span>";
          if (el.__lastThinkingHTML !== nextThinkingHTML) {
            el.__lastThinkingHTML = nextThinkingHTML;
            el.innerHTML = nextThinkingHTML;
          }
        } else if (el && typeof el.remove === "function") {
          el.remove();
        }
        return;
      }

      if (el && el.classList && el.classList.contains("cx-thinking-live")) {
        if (typeof el.remove === "function") el.remove();
        el = null;
      }

      const isOpen = state.expandedItems.has(itemKey);
      const headingText = summarizeReasoningFirstLine(combined, isEn);

      if (!el) {
        el = document.createElement("div");
        el.className = "cx-reasoning-card";
        el.setAttribute("data-item-id", item.id);
        el.innerHTML =
          '<button type="button" class="cx-fold-head" aria-expanded="' + String(isOpen) + '">' +
          '<span class="cx-fold-title">' + escapeHTML(headingText) + "</span>" +
          '<svg class="cx-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>' +
          "</button>" +
          '<div class="cx-fold-body' + (isOpen ? "" : " hidden") + '"></div>';
        const btn = el.querySelector(".cx-fold-head");
        if (btn) {
          btn.addEventListener("click", () => {
            const body = el.querySelector(".cx-fold-body");
            const openNow = !state.expandedItems.has(itemKey);
            if (openNow) {
              state.expandedItems.add(itemKey);
              if (body) body.classList.remove("hidden");
            } else {
              state.expandedItems.delete(itemKey);
              if (body) body.classList.add("hidden");
            }
            btn.setAttribute("aria-expanded", String(openNow));
            if (typeof noteUserStreamFoldInteraction === "function") {
              noteUserStreamFoldInteraction();
            }
          });
        }
        turnEl.appendChild(el);
      } else {
        const titleSpan = el.querySelector(".cx-fold-title");
        if (titleSpan) titleSpan.textContent = headingText;
      }
      const bodyEl = el.querySelector(".cx-fold-body");
      if (bodyEl && el.__lastReasoningMd !== combined) {
        el.__lastReasoningMd = combined;
        bodyEl.innerHTML = renderMarkdownSafe(combined);
      }
      return;
    }

    if (type === "commandExecution") {
      if (!opts?.historical && item.aggregatedOutput && exceedsOutputWindowUTF8(item.aggregatedOutput) && !item[SYM_OUT_WIN]) {
        getOrInitItemOutputWindow(item);
      }
      const isOpen = state.expandedItems.has(itemKey);
      const isEn = resolveEffectiveUILang() === "en";
      const created = !el;
      if (created) {
        el = document.createElement("div");
      }
      if (!el.__cmdCardInit) {
        el.__cmdCardInit = true;
        el.className = "cx-tool-card cx-cmd-card" + (isOpen ? " is-open" : "");
        el.setAttribute("data-item-id", item.id);
        el.innerHTML =
          '<button type="button" class="cx-cmd-row-head cx-cmd-toggle-btn" aria-expanded="' + String(isOpen) + '">' +
          '<span class="cx-cmd-row-left">' +
          '<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg>' +
          '<span class="cx-cmd-row-title cx-cmd-toggle-label"></span>' +
          "</span>" +
          '<span class="cx-cmd-row-right">' +
          '<span class="cx-cmd-dur hidden"></span>' +
          '<span class="cx-exit-badge"></span>' +
          '<svg class="cx-cmd-row-chev" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>' +
          "</span>" +
          "</button>" +
          '<div class="cx-cmd-detail' + (isOpen ? "" : " hidden") + '">' +
          '<div class="cx-cmd-detail-meta">' +
          '<span class="cx-cmd-cwd"></span>' +
          '<button type="button" class="cx-cmd-copy-btn"></button>' +
          "</div>" +
          '<pre class="cx-cmd-line"></pre>' +
          '<div class="cx-trunc-note hidden"></div>' +
          '<div class="cx-cmd-output-box' + (isOpen ? "" : " hidden") + '"></div>' +
          "</div>";
        const toggleBtn = el.querySelector(".cx-cmd-toggle-btn");
        toggleBtn.addEventListener("click", () => {
          const detailBox = el.querySelector(".cx-cmd-detail");
          const outBox = el.querySelector(".cx-cmd-output-box");
          const openNow = !state.expandedItems.has(itemKey);
          if (openNow) {
            state.expandedItems.add(itemKey);
            el.classList.add("is-open");
            if (detailBox) detailBox.classList.remove("hidden");
            if (outBox) outBox.classList.remove("hidden");
            const found = lookupLatestTurnItem(turnId, item.id);
            const latest = found ? (found.item.aggregatedOutput || "") : (el.__latestCmdOutput || "");
            if (outBox) outBox.textContent = latest;
          } else {
            state.expandedItems.delete(itemKey);
            el.classList.remove("is-open");
            if (detailBox) detailBox.classList.add("hidden");
            if (outBox) outBox.classList.add("hidden");
          }
          toggleBtn.setAttribute("aria-expanded", String(openNow));
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
        });
        const copyCmdBtn = el.querySelector(".cx-cmd-copy-btn");
        if (copyCmdBtn) {
          copyCmdBtn.addEventListener("click", (ev) => {
            ev.stopPropagation();
            const found = lookupLatestTurnItem(turnId, item.id);
            const rawCmd = (found && found.item && found.item.command) || el.__latestRawCmd || "";
            if (typeof copyTextWithFeedback === "function") {
              copyTextWithFeedback(rawCmd, resolveEffectiveUILang() === "en" ? "Command copied" : "命令已复制");
            }
          });
        }
      }
      if (created) {
        turnEl.appendChild(el);
      }

      const rawSt = String(item.status || "").trim().toLowerCase();
      const isDeclined = rawSt === "declined" || rawSt === "rejected";
      const isCancelled = rawSt === "cancelled" || rawSt === "canceled";
      const isFailed = isItemFailedOrDeclined(item);
      const isRunning =
        !isFailed &&
        rawSt !== "completed" &&
        rawSt !== "done" &&
        rawSt !== "succeeded" &&
        typeof item.exitCode !== "number";

      el.classList.toggle("is-failed", isFailed);
      el.classList.toggle("is-open", isOpen);

      const summaryTitle = summarizeCommandExecutionNative(item, isEn, isRunning);
      const titleEl = el.querySelector(".cx-cmd-row-title");
      if (titleEl) titleEl.textContent = summaryTitle;

      const durText = formatCommandDurationShort(item.durationMs);
      const durEl = el.querySelector(".cx-cmd-dur");
      if (durEl) {
        durEl.textContent = durText;
        durEl.classList.toggle("hidden", !durText);
      }

      const badge = el.querySelector(".cx-exit-badge");
      if (isDeclined) {
        badge.textContent = isEn ? "Declined" : "已拒绝";
        badge.className = "cx-exit-badge cx-exit-err";
      } else if (isCancelled) {
        badge.textContent = isEn ? "Cancelled" : "已取消";
        badge.className = "cx-exit-badge cx-exit-err";
      } else if (typeof item.exitCode === "number" && item.exitCode !== 0) {
        badge.textContent = (isEn ? "Exit " : "退出码 ") + item.exitCode;
        badge.className = "cx-exit-badge cx-exit-err";
      } else if (isRunning) {
        badge.textContent = isEn ? "Running" : "执行中";
        badge.className = "cx-exit-badge cx-exit-run";
      } else {
        badge.textContent = "";
        badge.className = "cx-exit-badge hidden";
      }

      const cwdEl = el.querySelector(".cx-cmd-cwd");
      if (cwdEl) {
        cwdEl.textContent = item.cwd
          ? (isEn ? "CWD: " : "目录：") + shortenCwd(item.cwd)
          : (isEn ? "Terminal Command" : "终端命令");
      }
      const copyBtn = el.querySelector(".cx-cmd-copy-btn");
      if (copyBtn) copyBtn.textContent = uiText("copy");

      el.__latestRawCmd = item.command || "";
      el.querySelector(".cx-cmd-line").textContent = item.command || "(shell command)";

      const truncEl = el.querySelector(".cx-trunc-note");
      if (truncEl) {
        truncEl.textContent = isEn
          ? "Long output truncated in the middle (head & tail preserved)"
          : "输出较长，已自动截断中间部分（保留首尾关键日志）";
        truncEl.classList.toggle("hidden", !item.truncated);
      }

      const outText = item.aggregatedOutput || "";
      el.__latestCmdOutput = outText;
      const detailBox = el.querySelector(".cx-cmd-detail");
      const outBox = el.querySelector(".cx-cmd-output-box");
      if (detailBox) detailBox.classList.toggle("hidden", !isOpen);
      if (outBox) outBox.classList.toggle("hidden", !isOpen);

      if (outText) {
        const deferFolded = Boolean(opts && opts.deferFoldedOutput);
        const coalesceExpanded = Boolean(opts && opts.coalesceExpandedOutput);
        if (!deferFolded) {
          outBox.textContent = outText;
        } else if (isOpen) {
          if (coalesceExpanded) {
            scheduleExpandedOutputDomFlush(turnId, item.id);
          } else {
            outBox.textContent = outText;
          }
        }
      }
      return;
    }

    if (type === "fileChange") {
      if (!opts?.historical && item.aggregatedOutput && exceedsOutputWindowUTF8(item.aggregatedOutput) && !item[SYM_OUT_WIN]) {
        getOrInitItemOutputWindow(item);
      }
      const isOpen = state.expandedItems.has(itemKey);
      const isEn = resolveEffectiveUILang() === "en";
      if (!el) {
        el = document.createElement("div");
        el.className = "cx-tool-card";
        el.setAttribute("data-item-id", item.id);
        el.innerHTML =
          '<button type="button" class="cx-fold-head" aria-expanded="' + String(isOpen) + '">' +
          '<div class="cx-fold-title-wrap">' +
          '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>' +
          '<span class="cx-fold-title"></span>' +
          "</div>" +
          '<span class="cx-fold-sub"></span>' +
          "</button>" +
          '<div class="cx-diff-box' + (isOpen ? "" : " hidden") + '"></div>';
        const headBtn = el.querySelector(".cx-fold-head");
        headBtn.addEventListener("click", () => {
          const diffBox = el.querySelector(".cx-diff-box");
          const openNow = !state.expandedItems.has(itemKey);
          if (openNow) {
            state.expandedItems.add(itemKey);
            diffBox.classList.remove("hidden");
            const found = lookupLatestTurnItem(turnId, item.id);
            const parsedNow = extractFileChangesSummary(found ? found.item : item, found ? found.turn.diff : turnDiffFallback);
            renderDiffLines(diffBox, parsedNow.diffText);
          } else {
            state.expandedItems.delete(itemKey);
            diffBox.classList.add("hidden");
          }
          headBtn.setAttribute("aria-expanded", String(openNow));
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
        });
        turnEl.appendChild(el);
      }
      el.querySelector(".cx-fold-sub").textContent = isEn ? "File change" : "文件变更";

      if (opts && opts.coalesceExpandedOutput) {
        scheduleExpandedOutputDomFlush(turnId, item.id);
      } else {
        const parsedDiff = extractFileChangesSummary(item, turnDiffFallback);
        el.querySelector(".cx-fold-title").textContent = parsedDiff.title;
        const diffBox = el.querySelector(".cx-diff-box");
        diffBox.classList.toggle("hidden", !isOpen);
        if (isOpen) {
          renderDiffLines(diffBox, parsedDiff.diffText);
        }
      }
      return;
    }

    // Native generated image block (imageGeneration / Extension image_gen.generation with savedPath)
    const genImgPath = extractGeneratedImagePath(item);
    if (genImgPath) {
      const resolvedSrc = resolveMarkdownImageSrc(escapeHTML(genImgPath));
      if (resolvedSrc) {
        if (!el || !el.classList || !el.classList.contains("cx-imggen-block")) {
          if (el && typeof el.remove === "function") el.remove();
          el = document.createElement("div");
          el.className = "cx-imggen-block cx-agent-prose";
          el.setAttribute("data-item-id", item.id);
          turnEl.appendChild(el);
        }
        const fname = basenameFromAnyPath(genImgPath) || "generated-image.png";
        const safeSrc = escapeHTML(resolvedSrc);
        const safeName = escapeHTML(fname);
        const nextImgHTML =
          '<span class="cx-md-image-wrap">' +
          '<img class="cx-md-image" loading="lazy" src="' +
          safeSrc +
          '" data-lightbox-src="' +
          safeSrc +
          '" data-lightbox-name="' +
          safeName +
          '" alt="' +
          safeName +
          '" />' +
          "</span>";
        if (el.__lastGenImgHTML !== nextImgHTML) {
          el.__lastGenImgHTML = nextImgHTML;
          el.innerHTML = nextImgHTML;
        }
        return;
      }
    }

    // Fallback for mcpToolCall / plan / webSearch / imageView / other items
    const isOpenOther = state.expandedItems.has(itemKey);
    if (!el) {
      el = document.createElement("div");
      el.className = "cx-tool-card";
      el.setAttribute("data-item-id", item.id);
      el.innerHTML =
        '<button type="button" class="cx-fold-head" aria-expanded="' + String(isOpenOther) + '">' +
        '<div class="cx-fold-title-wrap">' +
        '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>' +
        '<span class="cx-fold-title"></span>' +
        "</div>" +
        '<span class="cx-fold-sub"></span>' +
        "</button>" +
        '<div class="cx-fold-body' + (isOpenOther ? "" : " hidden") + '"></div>';
      const foldHead = el.querySelector(".cx-fold-head");
      foldHead.addEventListener("click", () => {
        const body = el.querySelector(".cx-fold-body");
        const openNow = !state.expandedItems.has(itemKey);
        if (openNow) {
          state.expandedItems.add(itemKey);
          body.classList.remove("hidden");
        } else {
          state.expandedItems.delete(itemKey);
          body.classList.add("hidden");
        }
        foldHead.setAttribute("aria-expanded", String(openNow));
        if (typeof noteUserStreamFoldInteraction === "function") {
          noteUserStreamFoldInteraction();
        }
      });
      turnEl.appendChild(el);
    }

    const labelInfo = describeOtherToolItem(item);
    el.querySelector(".cx-fold-title").textContent = labelInfo.title;
    el.querySelector(".cx-fold-sub").textContent = labelInfo.status;
    const otherBody = el.querySelector(".cx-fold-body");
    if (otherBody) {
      if (labelInfo.detailHTML) {
        if (otherBody.__lastDetailHTML !== labelInfo.detailHTML) {
          otherBody.__lastDetailHTML = labelInfo.detailHTML;
          otherBody.innerHTML = labelInfo.detailHTML;
        }
      } else {
        otherBody.textContent = labelInfo.detail;
      }
    }
  }

  function countDiffAddDel(diffText) {
    let additions = 0;
    let deletions = 0;
    const lines = String(diffText || "").replace(/\r\n/g, "\n").split("\n");
    for (let i = 0; i < lines.length; i++) {
      const ln = lines[i];
      if (ln.startsWith("+") && !ln.startsWith("+++")) additions += 1;
      else if (ln.startsWith("-") && !ln.startsWith("---")) deletions += 1;
    }
    return { additions, deletions };
  }

  function extractFileChangesSummary(item, turnDiffFallback) {
    const files = [];
    const diffChunks = [];
    let ch = item && item.changes;
    if (typeof ch === "string") {
      try { ch = JSON.parse(ch); } catch (_) { ch = null; }
    }
    if (Array.isArray(ch)) {
      ch.forEach((entry) => {
        if (!entry || typeof entry !== "object") return;
        const p = entry.path || entry.file || "";
        if (p) files.push(p);
        if (entry.diff) diffChunks.push(entry.diff);
      });
    } else if (ch && typeof ch === "object") {
      Object.entries(ch).forEach(([k, val]) => {
        files.push(k);
        if (val && typeof val === "object" && (val.diff || val.unified_diff)) {
          diffChunks.push(val.diff || val.unified_diff);
        }
      });
    }
    const diffText =
      diffChunks.join("\n") ||
      (item && item.aggregatedOutput) ||
      turnDiffFallback ||
      (files.length ? files.map((f) => "+ " + f).join("\n") : "已应用文件修改");
    if (files.length === 0 && diffText) {
      const hdrRe = /^\+\+\+\s+(?:b\/)?([^\s]+)$/gm;
      let m;
      while ((m = hdrRe.exec(diffText)) !== null) {
        if (m[1] && m[1] !== "/dev/null" && !files.includes(m[1])) files.push(m[1]);
      }
    }
    const counts = countDiffAddDel(diffText);
    const title = files.length > 0 ? files.join(", ") : "工作区文件修改";
    return { title, files, diffText, additions: counts.additions, deletions: counts.deletions };
  }

  function renderDiffLines(container, diffText) {
    if (!container) return;
    const normDiff = String(diffText || "");
    if (container.__lastDiffText === normDiff && Array.isArray(container.children) ? container.children.length > 0 : Boolean(container.firstChild)) {
      return;
    }
    container.__lastDiffText = normDiff;
    clearElementChildren(container);
    const table = document.createElement("div");
    table.className = "cx-udiff-table";
    const text = String(diffText || "").replace(/\r\n/g, "\n");
    const allLines = text.split("\n");
    const cap = 260;
    const slice = allLines.length > cap ? allLines.slice(0, cap) : allLines;
    let oldLn = 0;
    let newLn = 0;
    let hasHunk = false;
    slice.forEach((ln) => {
      const hunkMatch = /^@@\s+-(\d+)(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@/.exec(ln);
      const row = document.createElement("div");
      if (hunkMatch) {
        hasHunk = true;
        oldLn = Number(hunkMatch[1] || 1);
        newLn = Number(hunkMatch[2] || 1);
        row.className = "cx-udiff-row is-hunk cx-diff-hunk";
        row.innerHTML =
          '<span class="cx-udiff-num">..</span><span class="cx-udiff-num">..</span><span class="cx-udiff-code">' +
          escapeHTML(ln) +
          "</span>";
        table.appendChild(row);
        return;
      }
      if (ln.startsWith("diff --git") || ln.startsWith("index ") || ln.startsWith("--- ") || ln.startsWith("+++ ")) {
        row.className = "cx-udiff-row is-hunk";
        row.innerHTML =
          '<span class="cx-udiff-num"></span><span class="cx-udiff-num"></span><span class="cx-udiff-code">' +
          escapeHTML(ln) +
          "</span>";
        table.appendChild(row);
        return;
      }
      if (ln.startsWith("+") && !ln.startsWith("+++")) {
        const nStr = hasHunk ? String(newLn++) : "+";
        row.className = "cx-udiff-row is-add cx-diff-add";
        row.innerHTML =
          '<span class="cx-udiff-num"></span><span class="cx-udiff-num">' +
          nStr +
          '</span><span class="cx-udiff-code">' +
          escapeHTML(ln) +
          "</span>";
      } else if (ln.startsWith("-") && !ln.startsWith("---")) {
        const oStr = hasHunk ? String(oldLn++) : "-";
        row.className = "cx-udiff-row is-del cx-diff-del";
        row.innerHTML =
          '<span class="cx-udiff-num">' +
          oStr +
          '</span><span class="cx-udiff-num"></span><span class="cx-udiff-code">' +
          escapeHTML(ln) +
          "</span>";
      } else {
        const oStr = hasHunk ? String(oldLn++) : "";
        const nStr = hasHunk ? String(newLn++) : "";
        row.className = "cx-udiff-row";
        row.innerHTML =
          '<span class="cx-udiff-num">' +
          oStr +
          '</span><span class="cx-udiff-num">' +
          nStr +
          '</span><span class="cx-udiff-code">' +
          escapeHTML(ln || " ") +
          "</span>";
      }
      table.appendChild(row);
    });
    if (allLines.length > cap) {
      const moreRow = document.createElement("div");
      moreRow.className = "cx-udiff-row is-hunk";
      moreRow.innerHTML =
        '<span class="cx-udiff-num"></span><span class="cx-udiff-num"></span><span class="cx-udiff-code">… (' +
        (allLines.length - cap) +
        " more lines)</span>";
      table.appendChild(moreRow);
    }
    container.appendChild(table);
  }

  function renderTurnFileChangeSummaryBar(turnEl, turn) {
    if (!turnEl || !turn) return;
    const items = Array.isArray(turn.items) ? turn.items : [];
    const fcItems = items.filter((it) => it && it.type === "fileChange");
    if (fcItems.length === 0 && !turn.diff) return;
    const fileSet = new Set();
    let addTotal = 0;
    let delTotal = 0;
    if (fcItems.length > 0) {
      fcItems.forEach((it) => {
        const sum = extractFileChangesSummary(it, turn.diff);
        (sum.files || []).forEach((f) => fileSet.add(f));
        addTotal += sum.additions || 0;
        delTotal += sum.deletions || 0;
      });
    } else if (turn.diff) {
      const sum = extractFileChangesSummary({}, turn.diff);
      (sum.files || []).forEach((f) => fileSet.add(f));
      addTotal += sum.additions || 0;
      delTotal += sum.deletions || 0;
    }
    const fileCount = Math.max(fileSet.size, fcItems.length);
    if (fileCount <= 0 && addTotal === 0 && delTotal === 0) return;

    let bar = null;
    if (Array.isArray(turnEl.children)) {
      bar = turnEl.children.find((c) => c && String(c.className || "").includes("cx-turn-diff-bar")) || null;
    } else if (typeof turnEl.querySelector === "function") {
      bar = turnEl.querySelector(".cx-turn-diff-bar");
    }
    if (!bar || bar.id === "sub") {
      bar = document.createElement("div");
      bar.className = "cx-turn-diff-bar";
      turnEl.appendChild(bar);
    }
    const isEn = resolveEffectiveUILang() === "en";
    const singleFileName = fileSet.size === 1 ? basenameFromAnyPath(Array.from(fileSet)[0]) : "";
    const labelTxt = singleFileName
      ? (isEn ? "Edited " + singleFileName : "已编辑 " + singleFileName)
      : isEn
      ? "Changed " + fileCount + (fileCount === 1 ? " file" : " files")
      : "已更改 " + fileCount + " 个文件";
    const diffIconSVG =
      '<span class="cx-turn-diff-icon" aria-hidden="true">' +
      '<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' +
      '<line x1="12" y1="5" x2="12" y2="13"/><line x1="8" y1="9" x2="16" y2="9"/><line x1="8" y1="18" x2="16" y2="18"/>' +
      "</svg></span>";
    const nextDiffBarHTML =
      '<div class="cx-turn-diff-stats">' +
      diffIconSVG +
      "<span>" +
      escapeHTML(labelTxt) +
      '</span><span class="cx-diff-stat-add">+' +
      addTotal +
      '</span><span class="cx-diff-stat-del">-' +
      delTotal +
      "</span></div>" +
      '<button type="button" class="cx-turn-review-btn" data-open-rail-review="1">' +
      escapeHTML(uiText("reviewAction")) +
      "</button>";
    if (bar.__lastDiffBarHTML !== nextDiffBarHTML) {
      bar.__lastDiffBarHTML = nextDiffBarHTML;
      bar.innerHTML = nextDiffBarHTML;
    }
    if (turnEl.lastChild !== bar && typeof turnEl.appendChild === "function" && !Array.isArray(turnEl.children)) {
      turnEl.appendChild(bar);
    }
  }

  function formatClockHHMM(ms) {
    if (!ms || !Number.isFinite(ms)) return "";
    try {
      const d = new Date(ms);
      if (Number.isNaN(d.getTime())) return "";
      const pad = (n) => (n < 10 ? "0" + n : String(n));
      return pad(d.getHours()) + ":" + pad(d.getMinutes());
    } catch (_) {
      return "";
    }
  }

  function formatNativeChatTimestamp(ms, mode) {
    if (!ms || !Number.isFinite(ms)) return "";
    try {
      const d = new Date(ms);
      if (Number.isNaN(d.getTime())) return "";
      const hhmm = formatClockHHMM(ms);
      if (!hhmm) return "";
      const now = new Date();
      const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
      const startOfTarget = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
      const diffDays = Math.round((startOfToday - startOfTarget) / 86400000);
      const isEn = resolveEffectiveUILang() === "en";
      if (mode === "assistant") {
        if (diffDays <= 6 && diffDays >= 0) return hhmm;
        if (d.getFullYear() === now.getFullYear()) {
          if (isEn) {
            const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
            return months[d.getMonth()] + " " + d.getDate() + " " + hhmm;
          }
          return (d.getMonth() + 1) + "月" + d.getDate() + "日 " + hhmm;
        }
        return d.getFullYear() + "/" + (d.getMonth() + 1) + "/" + d.getDate() + " " + hhmm;
      }
      // mode === "user": today -> HH:mm, yesterday -> 昨天 HH:mm, within 7 days -> 星期五HH:mm (matches native ChatGPT desktop)
      if (diffDays === 0) return hhmm;
      if (diffDays === 1) return (isEn ? "Yesterday " : "昨天 ") + hhmm;
      if (diffDays > 1 && diffDays <= 6) {
        if (isEn) {
          const wEn = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
          return wEn[d.getDay()] + " " + hhmm;
        }
        const wZh = ["星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"];
        return wZh[d.getDay()] + hhmm;
      }
      if (d.getFullYear() === now.getFullYear()) {
        if (isEn) {
          const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
          return months[d.getMonth()] + " " + d.getDate() + " " + hhmm;
        }
        return (d.getMonth() + 1) + "月" + d.getDate() + "日 " + hhmm;
      }
      return d.getFullYear() + "/" + (d.getMonth() + 1) + "/" + d.getDate() + " " + hhmm;
    } catch (_) {
      return "";
    }
  }

  const CX_TURN_FEEDBACK_KEY = "cx_turn_feedback_v1";
  let activeSpeechTurnId = "";

  function readTurnFeedbackMap() {
    try {
      const raw = storageGet(CX_TURN_FEEDBACK_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === "object" ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  function getTurnFeedback(turnId) {
    if (!turnId) return "";
    const m = readTurnFeedbackMap();
    const v = m[String(turnId)];
    return v === "up" || v === "down" ? v : "";
  }

  function setTurnFeedback(turnId, val) {
    if (!turnId) return "";
    const m = readTurnFeedbackMap();
    const nextVal = val === "up" || val === "down" ? val : "";
    if (nextVal) {
      m[String(turnId)] = nextVal;
    } else {
      delete m[String(turnId)];
    }
    const keys = Object.keys(m);
    if (keys.length > 200) {
      keys.slice(0, keys.length - 200).forEach((k) => delete m[k]);
    }
    try {
      storageSet(CX_TURN_FEEDBACK_KEY, JSON.stringify(m));
    } catch (_) {}
    return nextVal;
  }

  function refreshTurnFooterUI(turnId) {
    const td = state.activeThread;
    const turnObj = td && Array.isArray(td.turns) ? td.turns.find((t) => t && t.id === turnId) : null;
    const list = $("cx-stream-list");
    if (!turnObj || !list || typeof list.querySelector !== "function") return;
    const turnEl = list.querySelector('[data-turn-id="' + String(turnId).replace(/"/g, '\\"') + '"]');
    if (turnEl) renderTurnFooterBar(turnEl, turnObj);
  }

  function stopActiveTurnSpeech() {
    const prevId = activeSpeechTurnId;
    activeSpeechTurnId = "";
    try {
      if (typeof window !== "undefined" && window.speechSynthesis && typeof window.speechSynthesis.cancel === "function") {
        window.speechSynthesis.cancel();
      }
    } catch (_) {}
    if (prevId) refreshTurnFooterUI(prevId);
  }

  function toggleTurnSpeech(turnObj) {
    const isEn = resolveEffectiveUILang() === "en";
    if (!turnObj || !turnObj.id) return;
    if (activeSpeechTurnId === turnObj.id) {
      stopActiveTurnSpeech();
      return;
    }
    const rawTxt = extractTurnReplyCopyText(turnObj);
    const plainTxt = String(rawTxt || "")
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/`([^`]+)`/g, "$1")
      .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
      .replace(/[#>*_~|-]+/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    if (!plainTxt) {
      showToast(isEn ? "No text to read aloud" : "暂无可朗读的回复内容", true);
      return;
    }
    const synth = typeof window !== "undefined" ? window.speechSynthesis : null;
    const Utter = typeof window !== "undefined" ? window.SpeechSynthesisUtterance : null;
    if (!synth || typeof synth.speak !== "function" || typeof Utter !== "function") {
      showToast(isEn ? "Browser speech synthesis is unavailable" : "当前浏览器不支持语音朗读", true);
      return;
    }
    stopActiveTurnSpeech();
    try {
      const u = new Utter(plainTxt);
      u.lang = /[\u4e00-\u9fa5]/.test(plainTxt) ? "zh-CN" : "en-US";
      activeSpeechTurnId = turnObj.id;
      u.onend = () => {
        if (activeSpeechTurnId === turnObj.id) {
          activeSpeechTurnId = "";
          refreshTurnFooterUI(turnObj.id);
        }
      };
      u.onerror = () => {
        if (activeSpeechTurnId === turnObj.id) {
          activeSpeechTurnId = "";
          refreshTurnFooterUI(turnObj.id);
        }
      };
      synth.speak(u);
      refreshTurnFooterUI(turnObj.id);
    } catch (_) {
      activeSpeechTurnId = "";
      showToast(isEn ? "Failed to read aloud" : "朗读启动失败", true);
    }
  }

  function formatAbsoluteTimestamp(ms) {
    if (!ms || !Number.isFinite(ms)) return "";
    try {
      const d = new Date(ms);
      if (Number.isNaN(d.getTime())) return "";
      const pad = (n) => (n < 10 ? "0" + n : String(n));
      return (
        d.getFullYear() +
        "-" +
        pad(d.getMonth() + 1) +
        "-" +
        pad(d.getDate()) +
        " " +
        pad(d.getHours()) +
        ":" +
        pad(d.getMinutes())
      );
    } catch (_) {
      return "";
    }
  }

  function resolveTurnTimestampMs(turn, role, item) {
    const pick = (...vals) => {
      for (const v of vals) {
        const ms = parseThreadTimestampMs(v);
        if (ms > 0) return ms;
      }
      return 0;
    };
    if (role === "user") {
      const direct = pick(
        item && item.createdAtMs,
        item && item.createdAt,
        turn && turn.startedAtMs,
        turn && turn.createdAtMs,
        turn && turn.createdAt
      );
      if (direct > 0) return direct;
    } else {
      const direct = pick(
        turn && turn.completedAtMs,
        turn && turn.completedAt,
        turn && turn.updatedAtMs,
        turn && turn.startedAtMs
      );
      if (direct > 0) return direct;
    }
    const td = state.activeThread;
    if (!td || !Array.isArray(td.turns) || !turn || !turn.id) return 0;
    const idx = td.turns.findIndex((t) => t && t.id === turn.id);
    if (idx < 0) return 0;
    if (role === "user" && idx === 0) {
      return pick(td.createdAt, td.turns.length === 1 ? td.updatedAt : 0);
    }
    if (idx === td.turns.length - 1) {
      return pick(td.updatedAt, td.createdAt);
    }
    return 0;
  }

  function extractTurnReplyCopyText(turn) {
    if (!turn || !Array.isArray(turn.items)) return "";
    const finalParts = [];
    const allParts = [];
    for (const it of turn.items) {
      if (!it || it.type !== "agentMessage") continue;
      const txt = String(it.text || "").trim();
      if (!txt) continue;
      allParts.push(txt);
      if (String(it.phase || "").toLowerCase() === "final_answer") {
        finalParts.push(txt);
      }
    }
    if (finalParts.length > 0) return finalParts.join("\n\n");
    if (allParts.length > 0) return allParts.join("\n\n");
    const planObj = parseTurnPlanPayload(turn.plan);
    if (planObj && (planObj.explanation || (Array.isArray(planObj.steps) && planObj.steps.length > 0))) {
      const lines = [];
      if (planObj.explanation) lines.push(planObj.explanation);
      (planObj.steps || []).forEach((s) => {
        if (s && s.step) lines.push("- " + s.step);
      });
      return lines.join("\n");
    }
    return "";
  }

  function extractTurnUserPromptText(turn, itemId) {
    if (!turn || !Array.isArray(turn.items)) return "";
    const target = itemId
      ? turn.items.find((it) => it && it.type === "userMessage" && it.id === itemId)
      : turn.items.find((it) => it && it.type === "userMessage");
    if (!target) return "";
    const payload = extractUserMessagePayload(target);
    return String((payload && payload.text) || "").trim();
  }

  function renderTurnFooterBar(turnEl, turn) {
    if (!turnEl || !turn || !turn.id) return;
    let bar = null;
    if (Array.isArray(turnEl.children)) {
      bar = turnEl.children.find((c) => c && String(c.className || "").includes("cx-turn-footer-bar")) || null;
    } else if (typeof turnEl.querySelector === "function") {
      bar = turnEl.querySelector(".cx-turn-footer-bar");
    }
    const items = Array.isArray(turn.items) ? turn.items : [];
    const hasAgentContent = items.some((it) => it && it.type !== "userMessage");
    const showFooter = isTerminalTurnStatus(turn.status) && hasAgentContent;
    if (!showFooter) {
      if (bar && bar.id !== "sub" && typeof bar.remove === "function") bar.remove();
      return;
    }
    if (!bar || bar.id === "sub") {
      bar = document.createElement("div");
      bar.className = "cx-msg-footer cx-turn-footer-bar";
      turnEl.appendChild(bar);
    }
    const isEn = resolveEffectiveUILang() === "en";
    const copyTip = escapeHTML(isEn ? "Copy reply" : "复制回复");
    const feedbackVal = getTurnFeedback(turn.id);
    const feedbackTip = escapeHTML(
      feedbackVal === "up"
        ? (isEn ? "Helpful feedback recorded" : "已反馈：有帮助")
        : feedbackVal === "down"
        ? (isEn ? "Unhelpful feedback recorded" : "已反馈：待改进")
        : (isEn ? "Provide feedback" : "反馈评价")
    );
    const isSpeaking = activeSpeechTurnId === turn.id;
    const speakTip = escapeHTML(isSpeaking ? (isEn ? "Stop reading" : "停止朗读") : (isEn ? "Read aloud" : "朗读回复"));
    const moreTip = escapeHTML(isEn ? "More actions" : "更多操作");
    const tsMs = resolveTurnTimestampMs(turn, "assistant");
    const timeText = tsMs ? formatNativeChatTimestamp(tsMs, "assistant") : "";
    const absTime = tsMs ? formatAbsoluteTimestamp(tsMs) : "";
    const tidAttr = escapeHTML(String(turn.id));
    const speakIconSVG = isSpeaking
      ? '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>'
      : '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/></svg>';
    const feedbackIconSVG =
      feedbackVal === "up"
        ? '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/></svg>'
        : feedbackVal === "down"
        ? '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17 14V2"/><path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/></svg>'
        : '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.5 3.6c.4-.4 1-.4 1.3.1l.4.8c.2.4.1.9-.1 1.3l-.5.7h3.2c.9 0 1.5.8 1.3 1.7l-.7 3.2c-.2.7-.8 1.1-1.5 1.1H6.2c-.7 0-1.2-.5-1.2-1.2V7.6c0-.7.5-1.2 1.2-1.2h1.3l2-2.8Z"/><path d="M7.5 6.4v6.1"/><path d="M14.5 20.4c-.4.4-1 .4-1.3-.1l-.4-.8c-.2-.4-.1-.9.1-1.3l.5-.7h-3.2c-.9 0-1.5-.8-1.3-1.7l.7-3.2c.2-.7.8-1.1 1.5-1.1h6.7c.7 0 1.2.5 1.2 1.2v3.7c0 .7-.5 1.2-1.2 1.2h-1.3l-2 2.8Z"/><path d="M16.5 17.6v-6.1"/></svg>';
    const nextFooterHTML =
      '<button type="button" class="cx-msg-footer-btn" data-cx-copy-turn="' +
      tidAttr +
      '" data-mgy-tip="' +
      copyTip +
      '" aria-label="' +
      copyTip +
      '">' +
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
      '<rect x="9" y="9" width="13" height="13" rx="2" ry="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>' +
      "</svg></button>" +
      '<button type="button" class="cx-msg-footer-btn' +
      (feedbackVal ? " is-active" : "") +
      '" data-cx-feedback-turn="' +
      tidAttr +
      '" data-feedback-val="' +
      escapeHTML(feedbackVal) +
      '" data-mgy-tip="' +
      feedbackTip +
      '" aria-label="' +
      feedbackTip +
      '" aria-haspopup="listbox" aria-expanded="false">' +
      feedbackIconSVG +
      "</button>" +
      '<button type="button" class="cx-msg-footer-btn' +
      (isSpeaking ? " is-active" : "") +
      '" data-cx-speak-turn="' +
      tidAttr +
      '" data-mgy-tip="' +
      speakTip +
      '" aria-label="' +
      speakTip +
      '">' +
      speakIconSVG +
      "</button>" +
      '<button type="button" class="cx-msg-footer-btn" data-cx-more-turn="' +
      tidAttr +
      '" data-mgy-tip="' +
      moreTip +
      '" aria-label="' +
      moreTip +
      '" aria-haspopup="menu" aria-expanded="false">' +
      '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">' +
      '<circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/>' +
      "</svg></button>" +
      (timeText
        ? '<span class="cx-msg-footer-time"' +
          (absTime ? ' data-mgy-tip="' + escapeHTML(absTime) + '"' : "") +
          ">" +
          escapeHTML(timeText) +
          "</span>"
        : "");
    if (bar.__lastFooterHTML !== nextFooterHTML) {
      bar.__lastFooterHTML = nextFooterHTML;
      bar.innerHTML = nextFooterHTML;
    }
    if (turnEl.lastChild !== bar && typeof turnEl.appendChild === "function" && !Array.isArray(turnEl.children)) {
      turnEl.appendChild(bar);
    }
  }

  function describeOtherToolItem(item) {
    const isEn = resolveEffectiveUILang() === "en";
    const rawObj = parseItemRawObject(item);
    const t = item.type || "tool";
    const rawSt = String(item.status || rawObj.status || "").trim().toLowerCase();
    const statusLabel =
      rawSt === "completed" || rawSt === "done" || rawSt === "succeeded" || !rawSt
        ? (isEn ? "Completed" : "已完成")
        : rawSt === "inprogress" || rawSt === "in_progress" || rawSt === "running"
        ? (isEn ? "Running" : "运行中")
        : rawSt === "interrupted"
        ? (isEn ? "Interrupted" : "已中断")
        : rawSt === "failed" || rawSt === "error"
        ? (isEn ? "Failed" : "异常")
        : item.status || rawObj.status || (isEn ? "Done" : "已完成");
    if (t === "subAgentActivity" || t === "sub_agent_activity") {
      const rec = extractSubAgentRecords(item)[0] || { name: "agent", kind: "", model: "", effort: "", agentPath: "" };
      const kindMap = isEn
        ? { started: "Started", interacted: "Interacted", completed: "Completed", interrupted: "Interrupted" }
        : { started: "已启动", interacted: "交互", completed: "已完成", interrupted: "已中断" };
      const kindLbl = kindMap[rec.kind] || (isEn ? "Activity" : "活动");
      const modelSuffix = rec.model ? " · " + rec.model + (rec.effort ? " (" + rec.effort + ")" : "") : "";
      return {
        title: (isEn ? "Sub-agent " : "子智能体 ") + rec.name + modelSuffix,
        status: kindLbl,
        detail: [
          rec.agentPath ? (isEn ? "Path: " : "路径：") + rec.agentPath : "",
          rec.threadId ? (isEn ? "Thread: " : "线程：") + rec.threadId : "",
          rec.model ? (isEn ? "Model: " : "模型：") + rec.model + (rec.effort ? " / " + rec.effort : "") : "",
        ]
          .filter(Boolean)
          .join("\n"),
      };
    }
    if (t === "collabAgentToolCall" || t === "collab_agent_tool_call") {
      const toolMap = isEn
        ? {
            spawnAgent: "Spawn agent",
            sendInput: "Send input to agent",
            resumeAgent: "Resume agent",
            wait: "Wait for agents",
            closeAgent: "Close agent",
            sendMessage: "Message agent",
            followupTask: "Follow-up task",
            interruptAgent: "Interrupt agent",
            listAgents: "List agents",
          }
        : {
            spawnAgent: "启动子智能体",
            sendInput: "向智能体发送指令",
            resumeAgent: "恢复子智能体",
            wait: "等待智能体结果",
            closeAgent: "关闭子智能体",
            sendMessage: "与智能体通信",
            followupTask: "派发后续任务",
            interruptAgent: "中断子智能体",
            listAgents: "查看子智能体列表",
          };
      const toolLbl = toolMap[rawObj.tool] || (isEn ? "Agent collaboration" : "智能体协作");
      return {
        title: toolLbl,
        status: statusLabel,
        detail: rawObj.prompt || JSON.stringify(rawObj, null, 2),
      };
    }
    if (t === "contextCompaction") {
      return {
        title: isEn ? "Context compacted automatically" : "上下文已自动压缩",
        status: isEn ? "Done" : "已完成",
        detail: isEn ? "Earlier context was automatically compacted to free context window." : "较早对话上下文已自动压缩以释放窗口空间。",
      };
    }
    if (t === "mcpToolCall") {
      const name = [rawObj.server, rawObj.tool].filter(Boolean).join(" / ") || (isEn ? "MCP Tool" : "MCP 工具调用");
      return {
        title: "MCP · " + name,
        status: statusLabel,
        detail: JSON.stringify(rawObj.arguments || rawObj.result || rawObj, null, 2),
      };
    }
    if (t === "dynamicToolCall") {
      const name = rawObj.tool || rawObj.name || (isEn ? "Tool" : "工具调用");
      return {
        title: (isEn ? "Tool · " : "工具 · ") + name,
        status: statusLabel,
        detail: JSON.stringify(rawObj.arguments || rawObj.contentItems || rawObj, null, 2),
      };
    }
    if (t === "webSearch") {
      const q = String(rawObj.query || item.text || "").trim();
      const results = Array.isArray(rawObj.results) ? rawObj.results : [];
      const linksHTML = results
        .filter((r) => r && typeof r.url === "string" && /^https?:\/\//i.test(r.url))
        .slice(0, 8)
        .map((r) => {
          const title = String(r.title || r.domain || r.url).trim();
          const dom = String(r.domain || "").trim();
          return (
            '<a class="cx-websearch-link" href="' +
            escapeHTML(r.url) +
            '" target="_blank" rel="noopener noreferrer"><span>' +
            escapeHTML(title) +
            "</span>" +
            (dom ? '<span class="cx-websearch-domain">' + escapeHTML(dom) + "</span>" : "") +
            "</a>"
          );
        })
        .join("");
      return {
        title: (isEn ? "Web Search · " : "网页检索 · ") + (q || (isEn ? "query" : "查询")),
        status: statusLabel,
        detail: q,
        detailHTML: linksHTML
          ? '<div class="cx-websearch-links">' +
            (q ? '<div class="cx-websearch-domain">' + escapeHTML(q) + "</div>" : "") +
            linksHTML +
            "</div>"
          : "",
      };
    }
    if (t === "imageView") {
      const rawPath = String(rawObj.path || item.path || "").trim();
      const fname = basenameFromAnyPath(rawPath) || (isEn ? "image" : "图片");
      const thumbSrc = rawPath ? resolveMarkdownImageSrc(escapeHTML(rawPath)) : "";
      const detailHTML = thumbSrc
        ? '<div class="cx-imageview-detail">' +
          '<img class="cx-imageview-thumb" loading="lazy" src="' +
          escapeHTML(thumbSrc) +
          '" data-lightbox-src="' +
          escapeHTML(thumbSrc) +
          '" data-lightbox-name="' +
          escapeHTML(fname) +
          '" alt="' +
          escapeHTML(fname) +
          '" />' +
          '<div class="cx-websearch-domain">' +
          escapeHTML(rawPath) +
          "</div></div>"
        : "";
      return {
        title: (isEn ? "Viewed image · " : "查看图片 · ") + fname,
        status: isEn ? "Done" : "已完成",
        detail: rawPath,
        detailHTML,
      };
    }
    if (t === "imageGeneration") {
      return {
        title: isEn ? "Generated image" : "生成图片",
        status: statusLabel,
        detail: String(rawObj.revisedPrompt || rawObj.savedPath || ""),
      };
    }
    if (t === "sleep") {
      const dur = formatCommandDurationShort(rawObj.durationMs || item.durationMs);
      return {
        title: (isEn ? "Waited" : "等待") + (dur ? " " + dur : ""),
        status: isEn ? "Done" : "已完成",
        detail: dur || "",
      };
    }
    if (t === "enteredReviewMode" || t === "exitedReviewMode") {
      return {
        title:
          t === "enteredReviewMode"
            ? isEn
              ? "Entered code review mode"
              : "进入代码审查模式"
            : isEn
            ? "Exited code review mode"
            : "退出代码审查模式",
        status: isEn ? "Done" : "已完成",
        detail: String(rawObj.review || ""),
      };
    }
    if (t === "plan") {
      return {
        title: isEn ? "Plan updated" : "执行计划更新",
        status: statusLabel,
        detail: item.text || JSON.stringify(rawObj, null, 2),
      };
    }
    return {
      title: isEn ? "Step" : "执行步骤",
      status: statusLabel,
      detail: item.text || JSON.stringify(rawObj, null, 2),
    };
  }

  // ---- Handle Real-Time 40ms WS Deltas & Events ----
  function recordSocketEpoch(node, epoch, socketId, handshake) {
    const key = normalizeApprovalNodeKey(node);
    const prev = state.connEpochByNode.get(key) || 0;
    if (handshake && epoch < prev) {
      const gw = currentGatewayKey();
      const prefix = (gw ? gw + "@" + key : key) + APPROVAL_KEY_SEP;
      for (const rk of state.recentlyResolvedApprovals.keys()) {
        if (rk.startsWith(prefix)) state.recentlyResolvedApprovals.delete(rk);
      }
    }
    if (prev && epoch !== prev && state.activeThread && currentNodeKey() === key) {
      state.activeThread.seq = 0;
    }
    state.connEpochByNode.set(key, epoch);
    if (socketId) state.connEpochSocketByNode.set(key, socketId);
    state.lastConnEpoch = epoch;
  }

  function handleCodexWSEvent(ev, sourceWS) {
    if (!ev || !ev.type) return;
    if (sourceWS && (sourceWS.__mgySuperseded || (state.codexWS && state.codexWS !== sourceWS))) {
      return;
    }
    const wsInstId = sourceWS && typeof sourceWS.__mgyInstanceId === "number" ? sourceWS.__mgyInstanceId : 0;
    const evNodeId = String(
      ev.nodeId || (ev.status && ev.status.nodeId) || (ev.approval && ev.approval.nodeId) || ""
    ).trim();
    const evConnEpoch = Number(ev.connEpoch || 0);
    if (sourceWS && ev.type === "resync_required" && ev.reconnect && evNodeId && !evConnEpoch) {
      // A legacy child reconnected behind the same aggregate socket. Its first
      // stamped frame will establish the new epoch without resetting its peers.
      state.connEpochSocketByNode.delete(normalizeApprovalNodeKey(evNodeId));
    }
    if (sourceWS && ev.type === "hello" && !sourceWS.__mgyHelloReceived) {
      sourceWS.__mgyHelloReceived = true;
      for (const [id, epoch] of Object.entries(ev.nodeEpochs || {})) {
        if (Number.isSafeInteger(epoch) && epoch > 0) {
          recordSocketEpoch(id, epoch, wsInstId, true);
        }
      }
    }
    if (evConnEpoch > 0) {
      const isMergedFrameless = Boolean(
        !evNodeId && (ev.mergedApprovals || ev.nodeEpochs)
      );
      if (!isMergedFrameless) {
        const epochNodeKey = normalizeApprovalNodeKey(
          evNodeId ||
            (ev.threadId && getKnownThreadNodeId(ev.threadId)) ||
            state.codexWSNodeId ||
            state.activeThreadNodeId ||
            state.activeNodeId ||
            "local"
        );
        const prevNodeEpoch = Number(state.connEpochByNode.get(epochNodeKey) || 0);
        const prevWsInst = Number(state.connEpochSocketByNode.get(epochNodeKey) || 0);
        // Legacy and aggregate hello frames may omit connEpoch. The first stamped
        // frame after the handshake establishes each node's clock independently.
        const isFreshSocketHello = Boolean(wsInstId && sourceWS.__mgyHelloReceived &&
          (prevWsInst !== wsInstId || (ev.type === "resync_required" && ev.reconnect && evNodeId)));
        if (!isFreshSocketHello && prevNodeEpoch > 0 && evConnEpoch < prevNodeEpoch) return;
        recordSocketEpoch(epochNodeKey, evConnEpoch, wsInstId, isFreshSocketHello);
        if (!isFreshSocketHello && prevNodeEpoch > 0 && evConnEpoch > prevNodeEpoch) {
          const activeNodeKey = normalizeApprovalNodeKey(
            state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || state.activeNodeId || "local"
          );
          if (state.activeThreadId && ev.type !== "resync_required" && activeNodeKey === epochNodeKey) {
            scheduleGapDetailReload(state.activeThreadId, state.activeThreadNodeId);
          }
        }
      } else {
        state.lastConnEpoch = evConnEpoch;
      }
    }
    if (evNodeId) {
      observeNodeId(evNodeId);
    }
    if (ev.threadId && evNodeId) {
      recordThreadNode(ev.threadId, evNodeId);
    }
    recordInFlightThreadWSEvent(ev);

    if (ev.type === "task_reads_updated") {
      syncTaskReadsFromServer();
      return;
    }

    if (ev.type === "hello") {
      if (ev.status) applyCodexStatus(ev.status, evNodeId);
      if (evNodeId && !ev.mergedApprovals) {
        const targetNorm = normalizeApprovalNodeKey(evNodeId);
        for (const [ck, existing] of state.pendingApprovals.entries()) {
          if (normalizeApprovalNodeKey(existing && existing.nodeId) === targetNorm) {
            state.pendingApprovals.delete(ck);
          }
        }
      } else {
        state.pendingApprovals.clear();
      }
      if (Array.isArray(ev.pendingApprovals)) {
        ev.pendingApprovals.forEach((pa) => {
          if (pa && pa.approvalKey) {
            if (evNodeId && !pa.nodeId) pa.nodeId = evNodeId;
            if (pa.nodeId) observeNodeId(pa.nodeId);
            if (pa.threadId && pa.nodeId) recordThreadNode(pa.threadId, pa.nodeId);
            if (isApprovalSupersededByRecentResolve(pa.approvalKey, ev.seq, pa.nodeId || evNodeId,
              pa.threadId, pa.connEpoch || evConnEpoch, pa.approvalRev)) return;
            const ck = makeApprovalCompositeKey(pa.nodeId || evNodeId, pa.threadId, pa.approvalKey);
            clearRecentlyResolvedApproval(pa.approvalKey, pa.nodeId || evNodeId, pa.threadId);
            clearRecentlyResolvedApproval(pa.approvalKey);
            state.pendingApprovals.set(ck, pa);
          }
        });
      }
      renderThreadsSidebar();
      renderApprovalsForActiveThread();
      if (ev.nextApprovalsCursor && state.activeThreadId) scheduleGapDetailReload(state.activeThreadId, state.activeThreadNodeId);
      return;
    }

    if (ev.type === "resync_required") {
      if (ev.status) applyCodexStatus(ev.status, evNodeId);
      if (Array.isArray(ev.pendingApprovals)) {
        if (evNodeId && !ev.mergedApprovals) {
          const targetNorm = normalizeApprovalNodeKey(evNodeId);
          for (const [ck, existing] of state.pendingApprovals.entries()) {
            if (normalizeApprovalNodeKey(existing && existing.nodeId) === targetNorm) {
              state.pendingApprovals.delete(ck);
            }
          }
        } else {
          state.pendingApprovals.clear();
        }
        ev.pendingApprovals.forEach((pa) => {
          if (pa && pa.approvalKey) {
            if (evNodeId && !pa.nodeId) pa.nodeId = evNodeId;
            if (pa.nodeId) observeNodeId(pa.nodeId);
            if (pa.threadId && pa.nodeId) recordThreadNode(pa.threadId, pa.nodeId);
            if (isApprovalSupersededByRecentResolve(pa.approvalKey, ev.seq, pa.nodeId || evNodeId,
              pa.threadId, pa.connEpoch || evConnEpoch, pa.approvalRev)) return;
            const ck = makeApprovalCompositeKey(pa.nodeId || evNodeId, pa.threadId, pa.approvalKey);
            clearRecentlyResolvedApproval(pa.approvalKey, pa.nodeId || evNodeId, pa.threadId);
            clearRecentlyResolvedApproval(pa.approvalKey);
            state.pendingApprovals.set(ck, pa);
          }
        });
      }
      renderThreadsSidebar();
      renderApprovalsForActiveThread();
      const statusTargetNode = desiredCodexWSNodeId();
      const explicitlyUnhealthy = Boolean(
        (ev.status && ev.status.healthy === false) ||
          (!ev.status && state.codexStatus && state.codexStatus.healthy === false)
      );
      apiFetch(withNodeQuery("/gateway/codex/status", statusTargetNode))
        .then((st) => applyCodexStatus(st, statusTargetNode))
        .catch(() => {});
      if (explicitlyUnhealthy) {
        state.pendingResyncOnHealthy = true;
        return;
      }
      state.pendingResyncOnHealthy = false;
      refreshThreadsList(false);
      if (state.activeThreadId) {
        const genAtResync = state.switchGeneration;
        const tidAtResync = state.activeThreadId;
        const nodeAtResync = state.activeThreadNodeId;
        loadThreadDetail(tidAtResync, false, genAtResync, nodeAtResync).then((ok) => {
          if (
            ok &&
            !state.composerReady &&
            state.switchGeneration === genAtResync &&
            state.activeThreadId === tidAtResync
          ) {
            bindComposerToCurrentScope(genAtResync);
            loadDraftForCurrentScope(genAtResync);
          }
        });
      }
      return;
    }

    if (ev.type === "status_changed" && ev.status) {
      applyCodexStatus(ev.status, evNodeId);
      return;
    }

    if (ev.type === "threads_changed") {
      scheduleThreadsListRefresh();
      return;
    }

    if (ev.type === "approval_requested" && ev.approval) {
      const apprTid = rawThreadId(ev.approval.threadId || ev.threadId);
      const apprNode = String(
        ev.approval.nodeId || evNodeId || getKnownThreadNodeId(apprTid) || ""
      ).trim();
      if (apprNode && !ev.approval.nodeId) {
        ev.approval.nodeId = apprNode;
      }
      if (evConnEpoch > 0 && !ev.approval.connEpoch) {
        ev.approval.connEpoch = evConnEpoch;
      }
      if (apprTid && apprNode) {
        recordThreadNode(apprTid, apprNode);
      }
      if (
        isApprovalSupersededByRecentResolve(
          ev.approval.approvalKey,
          ev.seq,
          apprNode,
          apprTid,
          evConnEpoch || ev.approval.connEpoch,
          ev.approval.approvalRev
        )
      ) {
        return;
      }
      const ck = makeApprovalCompositeKey(apprNode, apprTid, ev.approval.approvalKey);
      clearRecentlyResolvedApproval(ev.approval.approvalKey, apprNode, apprTid);
      clearRecentlyResolvedApproval(ev.approval.approvalKey);
      state.pendingApprovals.set(ck, ev.approval);
      if (
        !updateThreadSummaryInPlace(
          apprTid,
          { hasPendingApproval: true, updatedAtMs: ev.ts || Date.now(), seq: ev.seq, immediateRender: true },
          apprNode
        )
      ) {
        renderThreadsSidebar();
      }
      const matchesActive =
        apprTid === state.activeThreadId &&
        (!state.activeThreadNodeId || !apprNode || apprNode === state.activeThreadNodeId);
      if (matchesActive) {
        renderApprovalsForActiveThread();
        scrollStreamToBottom(false);
      }
      return;
    }

    if (ev.type === "approval_resolved" && ev.approvalKey) {
      const matched = findPendingApprovalEntries(ev.approvalKey, evNodeId, ev.threadId);
      if (matched.length > 1 || matched.some(([, pa]) =>
          (ev.approvalRev && pa.approvalRev && ev.approvalRev !== pa.approvalRev) ||
          (evConnEpoch && pa.connEpoch && evConnEpoch !== pa.connEpoch))) return;
      const prevAppr = matched.length > 0 ? matched[0][1] : null;
      const resolvedTid = rawThreadId(ev.threadId || (prevAppr && prevAppr.threadId));
      const resolvedNode = String(
        evNodeId || (prevAppr && prevAppr.nodeId) || ""
      ).trim();
      const evRev = Number(ev.approvalRev || (prevAppr && prevAppr.approvalRev) || 0);
      if (matched.length > 0) {
        matched.forEach(([ck, pa]) => {
          const mTid = rawThreadId(ev.threadId || (pa && pa.threadId));
          const mNode = String(evNodeId || (pa && pa.nodeId) || "").trim();
          const mRev = Number(ev.approvalRev || (pa && pa.approvalRev) || 0);
          markApprovalRecentlyResolved(ev.approvalKey, ev.seq, false, mNode, mTid, evConnEpoch, mRev);
          state.pendingApprovals.delete(ck);
        });
      } else {
        markApprovalRecentlyResolved(ev.approvalKey, ev.seq, false, resolvedNode, resolvedTid, evConnEpoch, evRev);
        if (resolvedNode || resolvedTid) {
          state.pendingApprovals.delete(makeApprovalCompositeKey(resolvedNode, resolvedTid, ev.approvalKey));
        }
      }
      if (
        !updateThreadSummaryInPlace(
          resolvedTid,
          { hasPendingApproval: hasPendingApprovalForThread(resolvedTid, resolvedNode), seq: ev.seq, immediateRender: true },
          resolvedNode
        )
      ) {
        renderThreadsSidebar();
      }
      if (!resolvedTid || resolvedTid === state.activeThreadId) dismissApprovalCardSmoothly(ev.approvalKey, resolvedNode);
      return;
    }

    const tid = rawThreadId(ev.threadId);
    const matchesActiveThread =
      Boolean(tid && tid === state.activeThreadId) &&
      (!state.activeThreadNodeId || !evNodeId || evNodeId === state.activeThreadNodeId);
    if (!matchesActiveThread) {
      if (ev.type === "turn_updated") {
        const bgTurn = ev.turn || null;
        const bgRunning = bgTurn ? !isTerminalTurnStatus(bgTurn.status) : true;
        const bgTurnId = bgRunning ? String((bgTurn && bgTurn.id) || ev.turnId || "") : "";
        const updatedInPlace =
          tid &&
          updateThreadSummaryInPlace(
            tid,
            {
              isRunning: bgRunning,
              activeTurnId: bgTurnId,
              updatedAtMs: ev.ts || Date.now(),
              seq: ev.seq,
              promote: true,
            },
            evNodeId
          );
        if (!updatedInPlace) {
          scheduleThreadsListRefresh();
        }
      }
      return;
    }

    if (ev.type === "turn_updated" && ev.turn) {
      if (!state.activeThread) {
        const synTd = { id: tid, nodeId: state.activeThreadNodeId || evNodeId || "", turns: [] };
        Object.defineProperty(synTd, "__syntheticFromWS", { value: true, configurable: true, enumerable: false });
        state.activeThread = synTd;
      }
      const evSeq = Number(ev.seq || 0);
      const curSeq = Number(state.activeThread.seq || 0);
      if (evSeq > 0 && curSeq > evSeq) return;
      if (evSeq > curSeq) state.activeThread.seq = evSeq;
      const mergedTurn = upsertAndMergeTurnOnThread(state.activeThread, ev.turn);

      renderActiveThreadHeader();
      if (mergedTurn) upsertTurnElement(mergedTurn);
      if (mergedTurn && isTerminalTurnStatus(mergedTurn.status)) {
        for (const [key, pa] of state.pendingApprovals) {
          if (pa.turnId !== mergedTurn.id || rawThreadId(pa.threadId) !== tid ||
              normalizeApprovalNodeKey(pa.nodeId) !== currentNodeKey()) continue;
          markApprovalRecentlyResolved(pa.approvalKey, evSeq, false, pa.nodeId, tid, pa.connEpoch, pa.approvalRev);
          state.pendingApprovals.delete(key);
          dismissApprovalCardSmoothly(pa.approvalKey, pa.nodeId);
        }
      }
      syncComposerModePlaceholder();
      syncSendingStateForCurrentScope();
      if (
        !updateThreadSummaryInPlace(
          tid,
          {
            isRunning: Boolean(state.activeThread.isRunning),
            activeTurnId: String(state.activeThread.activeTurnId || ""),
            updatedAtMs: ev.ts || Date.now(),
            seq: ev.seq,
            immediateRender: true,
          },
          state.activeThreadNodeId || evNodeId
        )
      ) {
        renderThreadsSidebar();
      }
      if (state.scrollPinnedBottom) scrollStreamToBottom(false);
      return;
    }

    if (ev.type === "delta" && ev.turnId && ev.itemId) {
      applyIncrementalDelta(tid, ev);
    }
  }

  const STICK_TO_BOTTOM_THRESHOLD_PX = 48;
  const SCROLL_FAB_THRESHOLD_PX = 100;
  let streamAutoFollowQueued = false;
  let streamProgrammaticScrollDepth = 0;
  let streamProgrammaticTargetTop = null;
  let streamLastObservedScrollTop = 0;
  let streamLastObservedScrollHeight = 0;
  let streamTouchLastY = null;
  let streamPointerOnScrollbar = false;
  let streamScrollbarDragState = null;
  let streamScrollbarStageHovered = false;
  let streamScrollbarActivityVisible = false;
  let streamScrollbarHideTimer = null;

  function clearStreamScrollbarHideTimer() {
    if (streamScrollbarHideTimer) {
      clearTimeout(streamScrollbarHideTimer);
      streamScrollbarHideTimer = null;
    }
  }

  function resetStreamOverlayScrollbarState() {
    clearStreamScrollbarHideTimer();
    streamScrollbarStageHovered = false;
    streamScrollbarActivityVisible = false;
    const track = $("cx-stream-scrollbar");
    if (track && typeof track.setAttribute === "function") {
      track.setAttribute("data-hovered", "false");
      track.setAttribute("data-visible", "false");
    }
  }

  function flashStreamOverlayScrollbarActivity() {
    streamScrollbarActivityVisible = true;
    clearStreamScrollbarHideTimer();
    streamScrollbarHideTimer = setTimeout(() => {
      streamScrollbarHideTimer = null;
      streamScrollbarActivityVisible = false;
      syncStreamOverlayScrollbar();
    }, 900);
    syncStreamOverlayScrollbar();
  }

  function syncStreamOverlayScrollbar() {
    const track = $("cx-stream-scrollbar");
    const thumb = $("cx-stream-scrollbar-thumb");
    const vp = $("cx-stream-viewport");
    if (!track || !thumb || !vp) return;
    const clientH = Math.max(0, Number(vp.clientHeight) || 0);
    const scrollH = Math.max(0, Number(vp.scrollHeight) || 0);
    const scrollT = Math.max(0, Number(vp.scrollTop) || 0);
    if (clientH <= 0 || scrollH <= clientH + 1) {
      if (typeof track.setAttribute === "function") track.setAttribute("data-visible", "false");
      return;
    }
    const trackH =
      Number(track.clientHeight) > 0 ? Number(track.clientHeight) : Math.max(0, clientH - 4);
    const thumbH = Math.min(trackH, Math.max(28, Math.round((clientH / scrollH) * trackH)));
    const maxScroll = Math.max(1, scrollH - clientH);
    const maxThumbOffset = Math.max(0, trackH - thumbH);
    const thumbY = Math.round(Math.min(1, Math.max(0, scrollT / maxScroll)) * maxThumbOffset);
    if (thumb.style) {
      thumb.style.height = thumbH + "px";
      thumb.style.transform = "translate(0px, " + thumbY + "px)";
    }
    const shouldShow = Boolean(
      streamScrollbarStageHovered ||
        streamPointerOnScrollbar ||
        streamScrollbarDragState !== null ||
        streamScrollbarActivityVisible
    );
    if (typeof track.setAttribute === "function") {
      track.setAttribute("data-visible", shouldShow ? "true" : "false");
    }
  }

  function getStreamBottomDistance(vp) {
    if (!vp) return 0;
    return Math.max(
      0,
      (Number(vp.scrollHeight) || 0) - (Number(vp.scrollTop) || 0) - (Number(vp.clientHeight) || 0)
    );
  }

  function applyScrollFabButtonState(btn, shouldShow, label) {
    if (!btn) return;
    if (btn.classList && typeof btn.classList.toggle === "function") {
      btn.classList.toggle("hidden", !shouldShow);
      btn.classList.toggle("is-visible", Boolean(shouldShow));
    }
    if (typeof btn.setAttribute === "function") {
      btn.setAttribute("aria-hidden", shouldShow ? "false" : "true");
      btn.setAttribute("aria-label", label);
    }
    btn.tabIndex = shouldShow ? 0 : -1;
    setTip(btn, label);
  }

  function syncScrollBottomButtonVisibility() {
    const topBtn = $("cx-scroll-top-btn");
    const bottomBtn = $("cx-scroll-bottom-btn");
    if (!topBtn && !bottomBtn) return;
    const vp = $("cx-stream-viewport");
    const hasTurns = Boolean(
      state.activeThread && Array.isArray(state.activeThread.turns) && state.activeThread.turns.length > 0
    );
    const curTop = Math.max(0, Number(vp && vp.scrollTop) || 0);
    const maxScroll = Math.max(0, (Number(vp && vp.scrollHeight) || 0) - (Number(vp && vp.clientHeight) || 0));
    const dist = getStreamBottomDistance(vp);
    const shouldShowTop = Boolean(hasTurns && maxScroll > SCROLL_FAB_THRESHOLD_PX && curTop > SCROLL_FAB_THRESHOLD_PX);
    const shouldShowBottom = Boolean(hasTurns && !state.scrollPinnedBottom && dist > SCROLL_FAB_THRESHOLD_PX);
    applyScrollFabButtonState(topBtn, shouldShowTop, uiText("scrollToTop"));
    applyScrollFabButtonState(bottomBtn, shouldShowBottom, uiText("scrollToBottom"));
    syncStreamOverlayScrollbar();
  }

  function disengageStreamAutoFollow() {
    state.scrollPinnedBottom = false;
    streamAutoFollowQueued = false;
    streamProgrammaticTargetTop = null;
    const vp = $("cx-stream-viewport");
    if (vp) {
      streamLastObservedScrollTop = Number(vp.scrollTop) || 0;
      streamLastObservedScrollHeight = Number(vp.scrollHeight) || 0;
    }
    syncScrollBottomButtonVisibility();
  }

  function noteUserStreamFoldInteraction() {
    const vp = $("cx-stream-viewport");
    if (isActiveThreadTurnRunning() || getStreamBottomDistance(vp) > STICK_TO_BOTTOM_THRESHOLD_PX) {
      disengageStreamAutoFollow();
    }
    scheduleNextFrame(syncScrollBottomButtonVisibility);
  }

  function performImmediateStreamScrollToBottom(vp) {
    if (!vp) return;
    streamProgrammaticScrollDepth += 1;
    try {
      const targetMaxTop = Math.max(0, (Number(vp.scrollHeight) || 0) - (Number(vp.clientHeight) || 0));
      vp.scrollTop = vp.scrollHeight;
      const appliedTop = Number(vp.scrollTop) || 0;
      streamProgrammaticTargetTop = appliedTop > 0 ? appliedTop : targetMaxTop;
      streamLastObservedScrollTop = appliedTop;
      streamLastObservedScrollHeight = Number(vp.scrollHeight) || 0;
    } finally {
      streamProgrammaticScrollDepth = Math.max(0, streamProgrammaticScrollDepth - 1);
    }
  }

  function scheduleStreamAutoFollow() {
    if (!state.scrollPinnedBottom || streamAutoFollowQueued) return;
    streamAutoFollowQueued = true;
    scheduleNextFrame(() => {
      streamAutoFollowQueued = false;
      if (!state.scrollPinnedBottom) {
        syncScrollBottomButtonVisibility();
        return;
      }
      const curVp = $("cx-stream-viewport");
      if (!curVp) return;
      performImmediateStreamScrollToBottom(curVp);
      if (typeof syncTurnNavigatorState === "function") {
        syncTurnNavigatorState({ pinToEnd: true });
      }
      syncScrollBottomButtonVisibility();
    });
  }

  function applyIncrementalDelta(tid, ev) {
    const wasRunning = Boolean(state.activeThread && (state.activeThread.isRunning || state.activeThread.activeTurnId));

    if (!state.activeThread) {
      state.activeThread = {
        id: tid,
        nodeId: state.activeThreadNodeId || String(ev.nodeId || "").trim() || "",
        isRunning: true,
        activeTurnId: ev.turnId,
        turns: [],
      };
    }
    const evSeq = Number(ev.seq || 0);
    const curSeq = Number(state.activeThread.seq || 0);
    if (curSeq > 0 && evSeq > 0 && evSeq <= curSeq) {
      return;
    }

    let turn = (state.activeThread.turns || []).find((t) => t.id === ev.turnId);
    if (!turn) {
      turn = { id: ev.turnId, status: "inProgress", items: [] };
      state.activeThread.turns = (state.activeThread.turns || []).concat([turn]);
    }
    if (isTerminalTurnStatus(turn.status)) {
      if (evSeq > curSeq) state.activeThread.seq = evSeq;
      return;
    }
    const mergeRes = applyDeltaToTurnObject(turn, ev);
    if (mergeRes && mergeRes.gap) {
      scheduleGapDetailReload(tid, state.activeThreadNodeId || String(ev.nodeId || "").trim());
      return;
    }
    if (evSeq > curSeq) {
      state.activeThread.seq = evSeq;
    }
    recomputeThreadRunningState(state.activeThread);

    if (!wasRunning) {
      renderActiveThreadHeader();
      syncComposerModePlaceholder();
      syncSendingStateForCurrentScope();
    }

    const isHeavyOutputDelta = ev.deltaKind === "commandOutput" || ev.deltaKind === "fileChangeOutput";
    $("cx-empty-hero").classList.add("hidden");
    const list = $("cx-stream-list");
    let turnEl = list.querySelector('[data-turn-id="' + CSS.escape(turn.id) + '"]');
    if (!turnEl) {
      turnEl = document.createElement("div");
      turnEl.className = "cx-turn-block";
      turnEl.setAttribute("data-turn-id", turn.id);
      list.appendChild(turnEl);
    }
    const targetItem = (turn.items || []).find((it) => it && it.id === ev.itemId);
    if (targetItem) {
      const existingEl = typeof turnEl.querySelector === "function"
        ? turnEl.querySelector('[data-item-id="' + CSS.escape(targetItem.id) + '"]')
        : null;
      if (!isHeavyOutputDelta && targetItem.type === "reasoning" && (!existingEl || (existingEl.classList && existingEl.classList.contains("cx-thinking-live")))) {
        upsertTurnElement(turn);
      } else {
        const hostEl = (existingEl && existingEl.parentElement) ? existingEl.parentElement : turnEl;
        upsertTurnItemElement(hostEl, turn.id, targetItem, turn.diff, {
          deferFoldedOutput: true,
          coalesceExpandedOutput: isHeavyOutputDelta,
        });
      }
    }

    if (state.scrollPinnedBottom) {
      scrollStreamToBottom(false);
    } else {
      syncScrollBottomButtonVisibility();
    }
  }

  function scrollStreamToTop() {
    const vp = $("cx-stream-viewport");
    if (!vp) return;
    state.scrollPinnedBottom = false;
    streamAutoFollowQueued = false;
    state.turnNavJumpLockUntil = Date.now() + 500;
    streamProgrammaticTargetTop = 0;
    if (typeof vp.scrollTo === "function") {
      streamProgrammaticScrollDepth += 1;
      try {
        vp.scrollTo({ top: 0, behavior: "smooth" });
      } finally {
        streamProgrammaticScrollDepth = Math.max(0, streamProgrammaticScrollDepth - 1);
      }
    } else {
      streamProgrammaticScrollDepth += 1;
      try {
        vp.scrollTop = 0;
        streamLastObservedScrollTop = Number(vp.scrollTop) || 0;
      } finally {
        streamProgrammaticScrollDepth = Math.max(0, streamProgrammaticScrollDepth - 1);
      }
    }
    if (typeof syncTurnNavigatorState === "function") {
      state.turnNavIndex = 1;
      syncTurnNavigatorState();
    }
    syncScrollBottomButtonVisibility();
  }

  function scrollStreamToBottom(force, opts) {
    const vp = $("cx-stream-viewport");
    if (!vp) return;
    if (force) {
      state.scrollPinnedBottom = true;
      state.turnNavJumpLockUntil = 0;
      if (opts && opts.smooth && typeof vp.scrollTo === "function") {
        const maxTop = Math.max(0, (Number(vp.scrollHeight) || 0) - (Number(vp.clientHeight) || 0));
        streamProgrammaticTargetTop = maxTop;
        streamProgrammaticScrollDepth += 1;
        try {
          vp.scrollTo({ top: vp.scrollHeight, behavior: "smooth" });
        } finally {
          streamProgrammaticScrollDepth = Math.max(0, streamProgrammaticScrollDepth - 1);
        }
      } else {
        performImmediateStreamScrollToBottom(vp);
        scheduleStreamAutoFollow();
      }
      if (typeof syncTurnNavigatorState === "function") {
        syncTurnNavigatorState({ pinToEnd: true });
      }
      syncScrollBottomButtonVisibility();
      return;
    }
    if (state.scrollPinnedBottom) {
      performImmediateStreamScrollToBottom(vp);
      scheduleStreamAutoFollow();
      syncScrollBottomButtonVisibility();
    } else {
      syncScrollBottomButtonVisibility();
    }
  }

  // ---- Bidirectional Inline Approvals & User Input Questions ----
  function isApprovalTargetDetailReady() {
    if (state.routeNodeConflict) return false;
    if (state.pendingSwitchDetail) return false;
    if (!state.activeThreadId || !state.activeThread) return false;
    if (state.activeThread.__syntheticFromWS) return false;
    return true;
  }

  function canSubmitApprovalCard(pa, targetNodeId, cardSwitchGen) {
    if (!isApprovalTargetDetailReady()) return false;
    if (!pa || !pa.approvalKey || approvalIsIncomplete(pa) || pa.status === "submitting") return false;
    if (pa.turnId && (state.activeThread.turns || []).some(t => t.id === pa.turnId && isTerminalTurnStatus(t.status))) return false;
    if (cardSwitchGen !== undefined && state.switchGeneration !== cardSwitchGen) return false;
    const paTid = rawThreadId(pa.threadId);
    if (rawThreadId(state.activeThreadId) !== paTid || rawThreadId(state.activeThread.id) !== paTid) {
      return false;
    }
    if (state.activeThreadNodeId && targetNodeId && state.activeThreadNodeId !== targetNodeId) {
      return false;
    }
    const effNode = targetNodeId || pa.nodeId || state.activeThreadNodeId || "";
    if (
      isApprovalSupersededByRecentResolve(
        pa.approvalKey,
        pa.seq || 0,
        effNode,
        paTid,
        pa.connEpoch,
        pa.approvalRev
      )
    ) {
      return false;
    }
    const ck = makeApprovalCompositeKey(effNode, paTid, pa.approvalKey);
    return state.pendingApprovals.get(ck) === pa;
  }

  function makeActionButton(label, className, action) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = className;
    btn.textContent = label;
    btn.addEventListener("click", action);
    return btn;
  }

  async function loadFullApproval(pa, node, generation, button) {
    const key = makeApprovalCompositeKey(node, pa.threadId, pa.approvalKey);
    const valid = () => state.switchGeneration === generation && isApprovalTargetDetailReady() &&
      state.pendingApprovals.get(key) === pa && rawThreadId(pa.threadId) === state.activeThreadId;
    if (button.disabled || !valid()) return;
    button.disabled = true;
    try {
      const fields = ["approvalRev", "connEpoch", "requestId", "contentHash"];
      if (!fields.every(k => pa[k])) {
        scheduleGapDetailReload(state.activeThreadId, node);
        return;
      }
      const params = new URLSearchParams(fields.map(k => [k, String(pa[k])]));
      const result = await apiFetch(withNodeQuery("/gateway/codex/approvals/" +
        encodeURIComponent(pa.approvalKey) + "?" + params, node));
      if (!valid()) return;
      const full = result?.approval;
      if (!full || full.previewIncomplete || !full.previewToken ||
          full.approvalKey !== pa.approvalKey || full.kind !== pa.kind ||
          rawThreadId(full.threadId) !== rawThreadId(pa.threadId) ||
          (full.nodeId && full.nodeId !== (node || "local")) ||
          !fields.every(k => full[k] === pa[k])) {
        throw new Error("审批内容已变化，请重新查看");
      }
      if (!full.nodeId && node) full.nodeId = node;
      state.pendingApprovals.set(key, full);
      renderApprovalsForActiveThread();
    } catch (err) {
      if (valid()) showToast("读取完整审批失败：" + err.message, true);
    } finally {
      button.disabled = false;
    }
  }

  function approvalIsIncomplete(pa) {
    return !!(pa.previewIncomplete || pa.__overflowStub || (pa.contentHash && !pa.previewToken));
  }

  async function loadMoreApprovals(td, button) {
    const generation = state.switchGeneration;
    const node = state.activeThreadNodeId;
    const valid = () => state.switchGeneration === generation && state.activeThread === td;
    if (!valid() || !td.nextApprovalsCursor || button.disabled) return;
    button.disabled = true;
    try {
      const data = await apiFetch(withNodeQuery("/gateway/codex/threads/" + encodeURIComponent(td.id) +
        "?approvalsCursor=" + encodeURIComponent(td.nextApprovalsCursor), node));
      if (!valid()) return;
      const page = data?.thread;
      if (!page || rawThreadId(page.id) !== rawThreadId(td.id) ||
          (page.nodeId && page.nodeId !== (node || "local")) ||
          page.nextApprovalsCursor === td.nextApprovalsCursor || !Array.isArray(page.pendingApprovals || [])) {
        throw new Error("审批列表与当前会话不匹配");
      }
      for (const pa of page.pendingApprovals || []) {
        if (!pa?.approvalKey || rawThreadId(pa.threadId) !== rawThreadId(td.id) ||
            (pa.nodeId && pa.nodeId !== (node || "local"))) continue;
        if (node) pa.nodeId = node;
        const key = makeApprovalCompositeKey(node, td.id, pa.approvalKey);
        if (state.pendingApprovals.has(key) ||
            isApprovalSupersededByRecentResolve(pa.approvalKey, page.seq, node, td.id, pa.connEpoch, pa.approvalRev)) continue;
        state.pendingApprovals.set(key, pa);
      }
      td.nextApprovalsCursor = page.nextApprovalsCursor || "";
      renderApprovalsForActiveThread();
    } catch (err) {
      if (valid()) showToast("读取审批列表失败：" + err.message, true);
    } finally {
      button.disabled = false;
    }
  }

  function buildApprovalRenderSignature(pa) {
    if (!pa) return "";
    return [
      pa.approvalKey || "",
      String(pa.nodeId || "").trim(),
      Number(pa.approvalRev || 0),
      Number(pa.connEpoch || 0),
      String(pa.requestId || ""),
      String(pa.contentHash || ""),
      String(pa.previewToken || ""),
      String(pa.status || ""),
      pa.previewIncomplete ? "1" : "0",
      pa.__overflowStub ? "1" : "0",
      Number(state.switchGeneration || 0),
      isApprovalTargetDetailReady() ? "1" : "0",
    ].join("|");
  }

  function renderApprovalsForActiveThread() {
    const slot = $("cx-approvals-slot");
    if (!slot) return;
    if (!state.activeThreadId || !state.activeThread) {
      clearElementChildren(slot);
      slot.classList.add("hidden");
      return;
    }

    const list = [];
    const finished = new Set((state.activeThread.turns || []).filter(t => isTerminalTurnStatus(t.status)).map(t => t.id));
    for (const pa of state.pendingApprovals.values()) {
      if (rawThreadId(pa.threadId) !== state.activeThreadId || (pa.turnId && finished.has(pa.turnId))) continue;
      const paNode = String(pa.nodeId || "").trim();
      if (state.activeThreadNodeId && paNode && paNode !== state.activeThreadNodeId) continue;
      list.push(pa);
    }

    if (slot.nodeType === 1 && typeof slot.querySelectorAll === "function") {
      const existingBySig = new Map();
      const existingChildren = Array.from(slot.children || []);
      existingChildren.forEach((ch) => {
        if (!ch) return;
        if (ch.classList && ch.classList.contains("is-resolving")) return;
        if (ch.__approvalCompositeSig && ch.__approvalRef) {
          existingBySig.set(ch.__approvalCompositeSig, ch);
        }
      });
      const keptNodes = new Set();
      let cursor = null;
      list.forEach((pa) => {
        const sig = buildApprovalRenderSignature(pa);
        let card = existingBySig.get(sig);
        if (!card || card.__approvalRef !== pa) {
          card = buildApprovalCard(pa);
          card.__approvalCompositeSig = sig;
          card.__approvalRef = pa;
        }
        keptNodes.add(card);
        cursor = placeChildAfterCursor(slot, card, cursor);
      });
      const td = state.activeThread;
      if (td.nextApprovalsCursor) {
        let moreBtn = existingChildren.find(
          (ch) => ch && typeof ch.getAttribute === "function" && ch.getAttribute("data-approvals-more") === "1"
        );
        if (!moreBtn || moreBtn.__boundTd !== td || moreBtn.__boundCursor !== td.nextApprovalsCursor) {
          const createdMore = makeActionButton("查看更多审批", "cx-secondary-btn", () => loadMoreApprovals(td, createdMore));
          createdMore.setAttribute("data-approvals-more", "1");
          createdMore.__boundTd = td;
          createdMore.__boundCursor = td.nextApprovalsCursor;
          moreBtn = createdMore;
        }
        keptNodes.add(moreBtn);
        cursor = placeChildAfterCursor(slot, moreBtn, cursor);
      }
      Array.from(slot.children || []).forEach((ch) => {
        if (!ch || keptNodes.has(ch)) return;
        if (ch.classList && ch.classList.contains("is-resolving")) return;
        if (typeof ch.remove === "function") ch.remove();
      });
      slot.classList.toggle("hidden", !list.length && !td.nextApprovalsCursor);
      return;
    }

    clearElementChildren(slot);
    list.forEach((pa) => {
      const card = buildApprovalCard(pa);
      card.__approvalCompositeSig = buildApprovalRenderSignature(pa);
      card.__approvalRef = pa;
      slot.appendChild(card);
    });
    const td = state.activeThread;
    if (td.nextApprovalsCursor) {
      const more = makeActionButton("查看更多审批", "cx-secondary-btn", () => loadMoreApprovals(td, more));
      slot.appendChild(more);
    }
    slot.classList.toggle("hidden", !list.length && !td.nextApprovalsCursor);
  }

  function dismissApprovalCardSmoothly(approvalKey, nodeId) {
    const slot = $("cx-approvals-slot");
    if (!slot) return;
    const targetNode = String(nodeId || "").trim();
    const cardMatches = (ch) => {
      if (!ch || typeof ch.getAttribute !== "function") return false;
      if (ch.getAttribute("data-approval-key") !== approvalKey) return false;
      const cardNode = String(ch.getAttribute("data-node-id") || "").trim();
      if (targetNode && cardNode && cardNode !== targetNode) return false;
      return true;
    };
    let card = null;
    if (Array.isArray(slot.children)) {
      card = slot.children.find(cardMatches) || null;
    }
    if (!card && typeof slot.querySelector === "function") {
      const candidate = slot.querySelector('[data-approval-key="' + CSS.escape(approvalKey) + '"]');
      if (cardMatches(candidate)) {
        card = candidate;
      }
    }
    if (!card) return;
    card.classList.add("is-resolving");
    setTimeout(() => {
      if (typeof card.remove === "function") card.remove();
      if (Array.isArray(slot.children)) {
        const idx = slot.children.indexOf(card);
        if (idx >= 0) slot.children.splice(idx, 1);
      }
    }, 180);
  }

  function buildApprovalCard(pa) {
    const cardSwitchGen = state.switchGeneration;
    const approvalNodeId = String(pa.nodeId || getKnownThreadNodeId(pa.threadId) || "").trim();
    const card = document.createElement("section");
    card.className = "cx-approval-card";
    card.setAttribute("data-approval-key", pa.approvalKey);
    if (approvalNodeId) {
      card.setAttribute("data-node-id", approvalNodeId);
    }

    const preview = pa.preview || {};
    const riskLevel = (preview.riskLevel || "low").toLowerCase();
    const riskLabel =
      riskLevel === "high" ? "高风险操作" : riskLevel === "medium" ? "中等风险" : "低风险操作";
    const riskClass =
      riskLevel === "high" ? "cx-risk-high" : riskLevel === "medium" ? "cx-risk-medium" : "cx-risk-low";

    const kindTitle =
      pa.kind === "file_change"
        ? "待审批文件修改"
        : pa.kind === "user_input"
        ? "等待补充提问确认"
        : "待审批命令执行";

    const banner = document.createElement("div");
    banner.className = "cx-approval-banner";
    banner.innerHTML =
      '<div class="cx-approval-banner-left"><span class="cx-dot cx-dot-accent cx-dot-breathing"></span><span>' +
      escapeHTML(kindTitle) +
      "</span></div>" +
      (pa.kind === "user_input" || approvalIsIncomplete(pa)
        ? ""
        : '<span class="cx-risk-pill ' + riskClass + '">' + escapeHTML(riskLabel) + "</span>");
    card.appendChild(banner);

    const body = document.createElement("div");
    body.className = "cx-approval-body";

    if (approvalIsIncomplete(pa)) {
      const load = makeActionButton("查看完整审批内容", "cx-secondary-btn", () =>
        loadFullApproval(pa, approvalNodeId, cardSwitchGen, load));
      load.disabled = !isApprovalTargetDetailReady();
      body.appendChild(load);
      card.appendChild(body);
      return card;
    }
    if (pa.reason) {
      const reason = document.createElement("div");
      reason.className = "cx-approval-sync-note";
      reason.textContent = pa.reason;
      body.appendChild(reason);
    }
    if (pa.kind === "user_input") {
      appendUserInputForm(body, pa, card, approvalNodeId, cardSwitchGen);
      card.appendChild(body);
      return card;
    }

    if (preview.riskReasons && preview.riskReasons.length > 0) {
      const reasons = document.createElement("div");
      reasons.className = "cx-approval-sync-note";
      reasons.textContent = "风险提示：" + preview.riskReasons.join("；");
      body.appendChild(reasons);
    }

    if (pa.kind === "command" || pa.command) {
      const cmdBox = document.createElement("div");
      cmdBox.className = "cx-cmd-line";
      cmdBox.textContent = pa.command || "(请求执行命令)";
      body.appendChild(cmdBox);
    }

    if (pa.kind === "file_change") {
      if (preview.displayPath || pa.grantRoot) {
        const target = document.createElement("div");
        target.className = "cx-cmd-line";
        const stats =
          preview.addedLines || preview.removedLines
            ? " (+" + (preview.addedLines || 0) + " -" + (preview.removedLines || 0) + ")"
            : "";
        target.textContent = (preview.displayPath || pa.grantRoot) + stats;
        body.appendChild(target);
      }
      if (preview.diffPreview) {
        const diffBox = document.createElement("div");
        diffBox.className = "cx-diff-box";
        renderDiffLines(diffBox, preview.diffPreview);
        body.appendChild(diffBox);
      } else if (preview.previewUnavailable || !preview.diffPreview) {
        const missingNote = document.createElement("div");
        missingNote.className = "cx-approval-sync-note cx-preview-unavailable";
        missingNote.textContent = "暂无本条目差异预览详情，请核对上方目标文件路径后谨慎审批";
        body.appendChild(missingNote);
      }
    }

    if (pa.cwd) {
      const cwdEl = document.createElement("div");
      cwdEl.className = "cx-approval-cwd";
      cwdEl.textContent = "工作目录：" + pa.cwd;
      body.appendChild(cwdEl);
    }

    const syncNote = document.createElement("p");
    syncNote.className = "cx-approval-sync-note";
    syncNote.textContent = "在此批准后，Mac 桌面端 ChatGPT.app 审批弹窗将同步自动关闭";
    body.appendChild(syncNote);

    const actions = document.createElement("div");
    actions.className = "cx-approval-actions";

    const acceptBtn = document.createElement("button");
    acceptBtn.type = "button";
    acceptBtn.className = "cx-approve-primary-btn";
    const defaultAcceptHTML =
      '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg><span>批准执行</span>';
    acceptBtn.innerHTML = defaultAcceptHTML;

    const secRow = document.createElement("div");
    secRow.className = "cx-approve-secondary-row";

    const sessBtn = document.createElement("button");
    sessBtn.type = "button";
    sessBtn.className = "cx-secondary-btn";
    sessBtn.textContent = "本会话允许";

    const decBtn = document.createElement("button");
    decBtn.type = "button";
    decBtn.className = "cx-decline-btn";
    decBtn.textContent = "拒绝";

    const allBtns = [acceptBtn, sessBtn, decBtn];
    const setCardSubmittingUI = () => {
      card.classList.add("is-submitting");
      allBtns.forEach((b) => { b.disabled = true; });
      acceptBtn.innerHTML = "<span>提交中…</span>";
    };
    if (pa.status === "submitting") {
      setCardSubmittingUI();
    } else if (!isApprovalTargetDetailReady()) {
      allBtns.forEach((b) => { b.disabled = true; });
    }

    const submitDecision = async (decision, clickedBtn) => {
      if (clickedBtn && clickedBtn.disabled) return;
      const targetNodeId = String(pa.nodeId || approvalNodeId || getKnownThreadNodeId(pa.threadId) || "").trim();
      if (!canSubmitApprovalCard(pa, targetNodeId, cardSwitchGen)) return;
      allBtns.forEach((b) => { b.disabled = true; });
      const postBody = { decision };
      if (typeof pa.approvalRev === "number" && pa.approvalRev > 0) postBody.approvalRev = pa.approvalRev;
      if (typeof pa.connEpoch === "number" && pa.connEpoch > 0) postBody.connEpoch = pa.connEpoch;
      if (pa.requestId != null && pa.requestId !== "") postBody.requestId = pa.requestId;
      if (pa.contentHash) postBody.contentHash = pa.contentHash;
      if (pa.previewToken) postBody.previewToken = pa.previewToken;
      try {
        const res = await apiFetch(
          withNodeQuery("/gateway/codex/approvals/" + encodeURIComponent(pa.approvalKey), targetNodeId),
          {
            method: "POST",
            body: postBody,
          }
        );
        const apprCK = makeApprovalCompositeKey(targetNodeId, pa.threadId, pa.approvalKey);
        if (state.pendingApprovals.get(apprCK) !== pa) return;
        if (res && res.status === "submitting") {
          if (
            hasRecentlyResolvedApproval(pa.approvalKey, targetNodeId, pa.threadId) ||
            !state.pendingApprovals.has(apprCK)
          ) {
            return;
          }
          pa.status = "submitting";
          state.pendingApprovals.set(apprCK, pa);
          setCardSubmittingUI();
          renderThreadsSidebar();
          return;
        }
        markApprovalRecentlyResolved(pa.approvalKey, 0, true, targetNodeId, pa.threadId, pa.connEpoch, pa.approvalRev);
        state.pendingApprovals.delete(apprCK);
        dismissApprovalCardSmoothly(pa.approvalKey, targetNodeId);
        renderThreadsSidebar();
      } catch (err) {
        card.classList.remove("is-submitting");
        acceptBtn.innerHTML = defaultAcceptHTML;
        allBtns.forEach((b) => { b.disabled = false; });
        showToast("提交审批失败：" + err.message, true);
      }
    };

    acceptBtn.addEventListener("click", () => submitDecision("accept", acceptBtn));
    sessBtn.addEventListener("click", () => submitDecision("acceptForSession", sessBtn));
    decBtn.addEventListener("click", () => submitDecision("decline", decBtn));

    secRow.append(sessBtn, decBtn);
    actions.append(acceptBtn, secRow);
    body.appendChild(actions);
    card.appendChild(body);
    return card;
  }

  function appendUserInputForm(container, pa, card, capturedNodeId, cardSwitchGen) {
    let questions = pa.questions;
    if (typeof questions === "string") {
      try { questions = JSON.parse(questions); } catch (_) { questions = []; }
    }
    const qList = Array.isArray(questions) ? questions : [];
    const answersState = {};

    if (qList.length === 0) {
      qList.push({ id: "default", question: pa.reason || "请补充所需参数或说明：" });
    }

    qList.forEach((q, idx) => {
      const qId = String(q.id || "q_" + idx);
      const block = document.createElement("div");
      block.className = "cx-question-block";

      const title = document.createElement("div");
      title.className = "cx-question-title";
      title.textContent = q.question || q.header || "问题 " + (idx + 1);
      block.appendChild(title);

      const opts = Array.isArray(q.options) ? q.options : [];
      const selected = new Set();

      if (opts.length > 0) {
        const optsWrap = document.createElement("div");
        optsWrap.className = "cx-question-options";
        opts.forEach((opt) => {
          const val = String(opt.label || opt.text || opt.id || "");
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "cx-option-choice";
          btn.textContent = val + (opt.description ? " — " + opt.description : "");
          btn.addEventListener("click", () => {
            if (q.isMultiSelect) {
              if (selected.has(val)) selected.delete(val);
              else selected.add(val);
              btn.classList.toggle("is-picked", selected.has(val));
            } else {
              selected.clear();
              selected.add(val);
              optsWrap.querySelectorAll(".cx-option-choice").forEach((b) => b.classList.remove("is-picked"));
              btn.classList.add("is-picked");
            }
            answersState[qId] = Array.from(selected);
          });
          optsWrap.appendChild(btn);
        });
        block.appendChild(optsWrap);
      }

      const writeIn = document.createElement("input");
      writeIn.type = "text";
      writeIn.className = "cx-text-input";
      writeIn.placeholder = opts.length > 0 ? "或输入自定义回答（可选）…" : "请输入回答…";
      writeIn.addEventListener("input", () => {
        const v = writeIn.value.trim();
        if (v) {
          answersState[qId] = Array.from(selected).concat([v]);
        } else {
          answersState[qId] = Array.from(selected);
        }
      });
      block.appendChild(writeIn);
      container.appendChild(block);
    });

    const submitBtn = document.createElement("button");
    submitBtn.type = "button";
    submitBtn.className = "cx-approve-primary-btn";
    submitBtn.textContent = pa.status === "submitting" ? "提交中…" : "提交回答";
    if (pa.status === "submitting") {
      submitBtn.disabled = true;
      if (card) card.classList.add("is-submitting");
    } else if (!isApprovalTargetDetailReady()) {
      submitBtn.disabled = true;
    }
    submitBtn.addEventListener("click", async () => {
      if (submitBtn.disabled) return;
      const targetNodeId = String(
        pa.nodeId || capturedNodeId || getKnownThreadNodeId(pa.threadId) || ""
      ).trim();
      if (!canSubmitApprovalCard(pa, targetNodeId, cardSwitchGen)) return;
      submitBtn.disabled = true;
      const formattedAnswers = {};
      Object.entries(answersState).forEach(([k, arr]) => {
        formattedAnswers[k] = { answers: Array.isArray(arr) ? arr : [String(arr)] };
      });
      const postBody = { decision: "accept", answers: formattedAnswers };
      if (typeof pa.approvalRev === "number" && pa.approvalRev > 0) postBody.approvalRev = pa.approvalRev;
      if (typeof pa.connEpoch === "number" && pa.connEpoch > 0) postBody.connEpoch = pa.connEpoch;
      if (pa.requestId != null && pa.requestId !== "") postBody.requestId = pa.requestId;
      if (pa.contentHash) postBody.contentHash = pa.contentHash;
      if (pa.previewToken) postBody.previewToken = pa.previewToken;
      try {
        const res = await apiFetch(
          withNodeQuery("/gateway/codex/approvals/" + encodeURIComponent(pa.approvalKey), targetNodeId),
          {
            method: "POST",
            body: postBody,
          }
        );
        const apprCK = makeApprovalCompositeKey(targetNodeId, pa.threadId, pa.approvalKey);
        if (state.pendingApprovals.get(apprCK) !== pa) return;
        if (res && res.status === "submitting") {
          if (
            hasRecentlyResolvedApproval(pa.approvalKey, targetNodeId, pa.threadId) ||
            !state.pendingApprovals.has(apprCK)
          ) {
            return;
          }
          pa.status = "submitting";
          state.pendingApprovals.set(apprCK, pa);
          submitBtn.textContent = "提交中…";
          if (card) card.classList.add("is-submitting");
          renderThreadsSidebar();
          return;
        }
        markApprovalRecentlyResolved(pa.approvalKey, 0, true, targetNodeId, pa.threadId, pa.connEpoch, pa.approvalRev);
        state.pendingApprovals.delete(apprCK);
        dismissApprovalCardSmoothly(pa.approvalKey, targetNodeId);
        renderThreadsSidebar();
      } catch (err) {
        if (card) card.classList.remove("is-submitting");
        submitBtn.textContent = "提交回答";
        submitBtn.disabled = false;
        showToast("提交回答失败：" + err.message, true);
      }
    });
    container.appendChild(submitBtn);
  }

  // ---- Attachments Upload (`POST /api/v1/attachments`) ----
  async function handleFilesSelected(fileList) {
    const files = Array.from(fileList || []);
    if (files.length === 0) return;
    if (!isComposerReadyForCurrentScope()) return;

    syncActiveComposerDOMToBuffer();
    const uploadScopeKey = currentDraftScopeKey();
    const uploadCompKey = state.composerBoundScope || currentCompositeScopeKey();
    const uploadNodeId = state.activeThreadId
      ? String(state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || "").trim()
      : String(state.newThreadNodeId || "").trim();
    const pinnedOwnerNode = String(uploadNodeId || currentNodeKey() || "local").trim() || "local";
    const uploadCwd =
      state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "";

    let touchedActive = false;
    let touchedBackground = false;
    state.uploadingCountsByScope.set(
      uploadCompKey,
      (state.uploadingCountsByScope.get(uploadCompKey) || 0) + files.length
    );
    syncSendingStateForCurrentScope();

    for (const file of files) {
      try {
        const headers = {
          "X-File-Name": encodeURIComponent(file.name || "attachment"),
        };
        const bearer = getStoredBearerToken();
        if (bearer) headers["Authorization"] = "Bearer " + bearer;

        const resp = await fetch(withNodeQuery("/api/v1/attachments", uploadNodeId), {
          method: "POST",
          credentials: "same-origin",
          headers,
          body: file,
        });
        const data = await resp.json().catch(() => ({}));
        if (!resp.ok) {
          throw new Error(data.message || data.error || "上传失败 (" + resp.status + ")");
        }
        const isImg =
          data.kind === "image" ||
          String(data.mime || file.type || "").toLowerCase().startsWith("image/");
        const attItem = {
          attachmentId: data.id,
          kind: isImg ? "image" : data.kind || "file",
          filename: data.name || file.name,
          mimeType: data.mime || file.type || "application/octet-stream",
          sizeBytes: data.size || file.size || 0,
          sha256: data.sha256 || "",
          gatewayPath: data.path || "",
          line: data.line || "",
          nodeId: String(data.nodeId || pinnedOwnerNode).trim() || pinnedOwnerNode,
        };

        if (
          isComposerReadyForCurrentScope() &&
          (state.composerBoundScope || currentCompositeScopeKey()) === uploadCompKey
        ) {
          state.attachments.push(attItem);
          syncActiveComposerDOMToBuffer();
          touchedActive = true;
        } else {
          const bgBuf = getOrCreateComposerBuffer(uploadCompKey);
          bgBuf.attachments = cloneAttachmentArray(bgBuf.attachments);
          bgBuf.attachments.push(attItem);
          bgBuf.editVersion += 1;
          bgBuf.hasLocalState = true;
          bgBuf.pendingSave = true;
          bgBuf.saveRetryCount = 0;
          persistUnsyncedDraftToLocal(uploadCompKey, uploadScopeKey, bgBuf, uploadCwd);
          touchedBackground = true;
        }
      } catch (err) {
        showToast("上传附件失败：" + err.message, true);
      } finally {
        const rem = (state.uploadingCountsByScope.get(uploadCompKey) || 1) - 1;
        if (rem > 0) {
          state.uploadingCountsByScope.set(uploadCompKey, rem);
        } else {
          state.uploadingCountsByScope.delete(uploadCompKey);
        }
        syncSendingStateForCurrentScope();
      }
    }
    if (touchedActive) {
      renderAttachmentsBar();
      scheduleDraftSave();
    }
    if (touchedBackground) {
      await saveDraftForScope(uploadScopeKey, uploadCompKey, uploadCwd, false);
    }
  }

  function renderAttachmentsBar() {
    syncSendingStateForCurrentScope();
    if (typeof syncMainFloatingComposerSafeBottom === "function") {
      syncMainFloatingComposerSafeBottom(false);
    }
    const bar = $("cx-attachments-bar");
    if (!bar) return;
    clearElementChildren(bar);
    const hasFastMode = state.composerServiceTier === "fast";
    const hasPlanMode = state.composerCollabMode === "plan";
    const mentions = Array.isArray(state.composerMentions) ? state.composerMentions : [];
    if (state.attachments.length === 0 && mentions.length === 0 && !hasFastMode && !hasPlanMode) {
      bar.classList.add("hidden");
      return;
    }
    bar.classList.remove("hidden");

    const appendContextChip = (opts) => {
      const chip = document.createElement("div");
      chip.className = "cx-att-chip cx-att-chip-ctx" + (opts.isMode ? " cx-att-chip-mode" : "");
      if (opts.dataType) chip.setAttribute("data-ctx-type", opts.dataType);
      const ico = document.createElement("span");
      ico.className = "cx-att-chip-icon";
      ico.innerHTML = opts.iconSvg;
      const nameSpan = document.createElement("span");
      nameSpan.className = "cx-att-chip-name";
      nameSpan.textContent = opts.label;
      if (opts.tip) setTip(nameSpan, opts.tip);
      const rmBtn = document.createElement("button");
      rmBtn.type = "button";
      rmBtn.className = "cx-att-remove";
      rmBtn.setAttribute("aria-label", opts.removeAria || "移除");
      rmBtn.innerHTML =
        '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
      rmBtn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        opts.onRemove();
      });
      chip.append(ico, nameSpan, rmBtn);
      bar.appendChild(chip);
    };

    if (hasFastMode) {
      appendContextChip({
        isMode: true,
        dataType: "fast",
        label: resolveEffectiveUILang() === "en" ? "Fast" : "快速模式",
        tip: resolveEffectiveUILang() === "en" ? "Fast service tier active" : "已启用快速响应模式",
        removeAria: "关闭快速模式",
        iconSvg:
          '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>',
        onRemove: () => {
          state.composerServiceTier = "";
          renderAttachmentsBar();
          showToast(resolveEffectiveUILang() === "en" ? "Returned to standard speed" : "已关闭快速模式，恢复标准速度");
        },
      });
    }

    if (hasPlanMode) {
      appendContextChip({
        isMode: true,
        dataType: "plan",
        label: resolveEffectiveUILang() === "en" ? "Plan" : "计划模式",
        tip: resolveEffectiveUILang() === "en" ? "Plan before editing" : "先制定计划再执行",
        removeAria: "关闭计划模式",
        iconSvg:
          '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18h6"/><path d="M10 22h4"/><path d="M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/></svg>',
        onRemove: () => {
          state.composerCollabMode = "";
          scheduleDraftSave();
          renderAttachmentsBar();
          showToast(resolveEffectiveUILang() === "en" ? "Plan mode disabled" : "已关闭计划模式");
        },
      });
    }

    mentions.forEach((m, mIdx) => {
      if (!m) return;
      const isSkill = m.type === "skill";
      const isPlugin = m.kind === "plugin";
      const isDir = m.kind === "directory";
      const iconSvg = isSkill
        ? '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2.5"/><line x1="8" y1="9" x2="16" y2="9"/><line x1="8" y1="13" x2="13" y2="13"/></svg>'
        : isPlugin
        ? '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22v-5"/><path d="M9 8V2"/><path d="M15 8V2"/><path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"/></svg>'
        : isDir
        ? '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>'
        : '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>';
      const rawChipLbl = String(m.displayName || m.relPath || m.name || "").trim();
      const chipPrefix = isSkill
        ? (rawChipLbl.startsWith("/") ? "" : "/")
        : (rawChipLbl.startsWith("@") ? "" : "@");
      appendContextChip({
        isMode: false,
        dataType: m.type || "mention",
        label: chipPrefix + rawChipLbl,
        tip: m.relPath || m.path || m.name || "",
        removeAria: "移除引用",
        iconSvg,
        onRemove: () => {
          state.composerMentions.splice(mIdx, 1);
          scheduleDraftSave();
          renderAttachmentsBar();
          syncSendingStateForCurrentScope();
        },
      });
    });

    const imgGalleryItems = [];
    state.attachments.forEach((att) => {
      if (att && att.kind === "image") {
        const attNodeId = String(
          att.nodeId ||
            (state.activeThread && state.activeThread.nodeId) ||
            state.activeThreadNodeId ||
            state.newThreadNodeId ||
            ""
        ).trim();
        const nodeQs =
          attNodeId && (state.hasMultiNode || attNodeId !== "local")
            ? "&node=" + encodeURIComponent(attNodeId)
            : "";
        const srcUrl = att.gatewayPath
          ? "/api/v1/files/raw?path=" + encodeURIComponent(att.gatewayPath) + nodeQs
          : att.attachmentId
          ? "/api/v1/attachments/" +
            encodeURIComponent(att.attachmentId) +
            (nodeQs ? "?" + nodeQs.slice(1) : "")
          : "";
        if (srcUrl) {
          imgGalleryItems.push({
            src: srcUrl,
            title: att.filename || "image",
            filename: att.filename || "image",
            attachmentId: att.attachmentId,
          });
        }
      }
    });

    state.attachments.forEach((att, idx) => {
      const chip = document.createElement("div");
      chip.className = "cx-att-chip";
      const attNodeId = String(
        att.nodeId ||
          (state.activeThread && state.activeThread.nodeId) ||
          state.activeThreadNodeId ||
          state.newThreadNodeId ||
          ""
      ).trim();
      let attPreviewSrc = "";
      if (att.attachmentId) {
        const attUrl =
          "/api/v1/attachments/" +
          encodeURIComponent(att.attachmentId) +
          (attNodeId && (state.hasMultiNode || attNodeId !== "local")
            ? "?node=" + encodeURIComponent(attNodeId)
            : "");
        chip.setAttribute("data-attachment-url", attUrl);
        if (attNodeId) chip.setAttribute("data-node-id", attNodeId);
        attPreviewSrc = att.gatewayPath
          ? "/api/v1/files/raw?path=" +
            encodeURIComponent(att.gatewayPath) +
            (attNodeId && (state.hasMultiNode || attNodeId !== "local")
              ? "&node=" + encodeURIComponent(attNodeId)
              : "")
          : attUrl;
      }

      const nameSpan = document.createElement("span");
      nameSpan.className = "cx-att-chip-name";
      nameSpan.textContent = att.filename || att.attachmentId;
      setTip(nameSpan, att.gatewayPath || att.filename);

      const rmBtn = document.createElement("button");
      rmBtn.type = "button";
      rmBtn.className = "cx-att-remove";
      rmBtn.setAttribute("aria-label", "移除附件");
      rmBtn.innerHTML =
        '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
      rmBtn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        if (att.attachmentId) state.removedAttachmentIds.push(att.attachmentId);
        state.attachments.splice(idx, 1);
        syncActiveComposerDOMToBuffer();
        renderAttachmentsBar();
        scheduleDraftSave();
      });

      chip.append(nameSpan, rmBtn);

      if (att.kind === "image" && attPreviewSrc) {
        const thumb = document.createElement("img");
        thumb.className = "cx-att-thumb";
        thumb.setAttribute("src", attPreviewSrc);
        thumb.setAttribute("alt", att.filename || "image");
        thumb.addEventListener("click", (ev) => {
          ev.stopPropagation();
          if (typeof window !== "undefined" && window.AgyLightbox && typeof window.AgyLightbox.open === "function") {
            const gIdx = Math.max(0, imgGalleryItems.findIndex((g) => g.attachmentId === att.attachmentId || g.src === attPreviewSrc));
            window.AgyLightbox.open({
              items: imgGalleryItems.length > 0 ? imgGalleryItems : [{ src: attPreviewSrc, title: att.filename || "image" }],
              index: gIdx,
              triggerEl: thumb,
            });
          }
        });
        chip.appendChild(thumb);
      }

      bar.appendChild(chip);
    });
  }

  // ---- Roaming Drafts (`/gateway/drafts`) with Per-Scope Serial Queue & Confirmed-vs-Remote Rev Separation ----
  function enqueueDraftOp(compKey, taskFn) {
    const key = String(compKey || "");
    const prev = state.draftOpQueues.get(key) || Promise.resolve();
    const next = prev.catch(() => {}).then(taskFn);
    const tracked = next.finally(() => {
      if (state.draftOpQueues.get(key) === tracked) {
        state.draftOpQueues.delete(key);
      }
    });
    state.draftOpQueues.set(key, tracked);
    return next;
  }

  function extractNodeFromCompositeKey(compKey) {
    const s = String(compKey || "");
    const sep = s.indexOf("::");
    if (sep < 0) return "";
    const left = s.slice(0, sep).trim();
    const atIdx = left.lastIndexOf("@");
    return (atIdx >= 0 ? left.slice(atIdx + 1) : left).trim();
  }

  function scopeKeyFromCompositeKey(compKey) {
    const s = String(compKey || "");
    const sep = s.indexOf("::");
    if (sep < 0) return currentDraftScopeKey();
    const nodePart = extractNodeFromCompositeKey(s) || "local";
    const barePart = s.slice(sep + 2);
    if (isMultiNodeDraftPartitionActive()) {
      return "cx1:" + nodePart + ":" + barePart;
    }
    return barePart;
  }

  async function refreshConflictSnapshotFromServer(scopeKey, compKey) {
    if (!scopeKey || !compKey) return false;
    const buf = getOrCreateComposerBuffer(compKey);
    if (buf.__conflictRefreshPromise) return buf.__conflictRefreshPromise;
    const p = (async () => {
      try {
        const data = await apiFetch("/gateway/drafts?scopeKey=" + encodeURIComponent(scopeKey));
        const d = data && data.draft;
        const dRev = d && typeof d.rev === "number" ? d.rev : 0;
        if (d && dRev > 0) {
          const curMeta = state.draftsByScope.get(compKey) || state.draftsByScope.get(scopeKey) || { rev: 0 };
          const nextRev = Math.max(Number(curMeta.rev || 0), dRev);
          state.draftsByScope.set(compKey, { rev: nextRev });
          state.draftsByScope.set(scopeKey, { rev: nextRev });
          buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), dRev);
          const prevSnapRev = Number((buf.conflictServerDraft && buf.conflictServerDraft.rev) || 0);
          if (buf.hasUnresolvedConflict && dRev >= prevSnapRev) {
            buf.conflictServerDraft = Object.assign({}, d, {
              attachments: cloneAttachmentArray(d.attachments),
            });
            buf.conflictRev = dRev;
            persistUnsyncedDraftToLocal(compKey, scopeKey, buf, "");
            renderDraftConflictTrigger();
            const openModal = $("cx-draft-conflict-modal");
            if (openModal && openModal.classList && !openModal.classList.contains("hidden")) {
              openDraftConflictModal();
            }
          }
          return true;
        }
      } catch (_) {}
      return false;
    })();
    Object.defineProperty(buf, "__conflictRefreshPromise", { value: p, configurable: true, enumerable: false });
    try {
      return await p;
    } finally {
      delete buf.__conflictRefreshPromise;
    }
  }

  function draftFileList(attachments) {
    return (attachments || []).map(att => "\n" + (att.filename || att.gatewayPath || att.attachmentId)).join("");
  }

  function mergeDraftFiles(buf, remote, node) {
    const files = new Map();
    const removed = new Set([...(buf.removedAttachmentIds || []), ...(remote.removedAttachmentIds || [])]);
    for (const att of [...(buf.attachments || []), ...(remote.attachments || [])]) {
      const owner = String(att.nodeId || (node === "local" && !state.hasMultiNode ? "local" : "")).trim();
      if (owner !== node || !att.attachmentId) {
        showToast("无法核实附件归属，请先检查两份草稿", true);
        return false;
      }
      if (removed.has(att.attachmentId)) continue;
      const existing = files.get(att.attachmentId);
      if (existing && existing.gatewayPath !== att.gatewayPath) {
        showToast("附件路径冲突，请分别核对后再合并", true);
        return false;
      }
      files.set(att.attachmentId, cloneAttachmentEntry(att));
    }
    if (files.size > 24) {
      showToast("合并后超过 24 个附件，请先移除部分附件", true);
      return false;
    }
    buf.attachments = [...files.values()];
    buf.removedAttachmentIds = [...removed];
    buf.hasLocalState = !!buf.text || files.size > 0 || removed.size > 0;
    buf.editVersion += 1;
    return true;
  }

  function renderRecoveryTrigger() {
    const trigger = $("cx-recovery-btn");
    if (!trigger) return;
    const copies = isComposerReadyForCurrentScope()
      ? loadPendingSubmissionsFromLocalForScope(state.composerBoundScope) : [];
    trigger.classList.toggle("hidden", copies.length === 0);
    trigger.textContent = "本地副本 (" + copies.length + ")";
  }

  function closeRecoveryModal() {
    const modal = $("cx-recovery-modal");
    if (!modal || modal.classList.contains("hidden")) return;
    modal.classList.add("hidden");
    clearElementChildren($("cx-recovery-content"));
    $("cx-recovery-btn").focus();
  }

  function openRecoveryModal() {
    if (!isComposerReadyForCurrentScope()) return;
    const compKey = state.composerBoundScope;
    const generation = state.switchGeneration;
    const copies = loadPendingSubmissionsFromLocalForScope(compKey);
    if (!copies.length) return closeRecoveryModal();
    const contents = $("cx-recovery-content");
    clearElementChildren(contents);
    for (const copy of copies) {
      const valid = () => {
        if (generation !== state.switchGeneration || !isComposerReadyForCurrentScope() ||
            state.composerBoundScope !== compKey || $("cx-recovery-modal").classList.contains("hidden")) return false;
        if (state.sendingScopes.has(compKey)) {
          showToast("请等待当前消息发送完成", true);
          return false;
        }
        const latest = loadPendingSubmissionsFromLocalForScope(compKey)
          .find(entry => entry.submissionId === copy.submissionId);
        if (JSON.stringify(latest) === JSON.stringify(copy)) return true;
        showToast("本地副本已变化，请重新查看", true);
        renderRecoveryTrigger();
        openRecoveryModal();
        return false;
      };
      const row = document.createElement("div");
      row.className = "cx-field-group";
      const title = document.createElement("div");
      title.className = "cx-ws-section-title";
      const status = copy.status === "draft" ? "草稿" : copy.status === "failed" ? "发送失败" : "发送结果未知";
      title.textContent = status + " · " + new Date(copy.updatedAtMs).toLocaleString();
      const preview = document.createElement("pre");
      preview.className = "cx-code-block";
      preview.textContent = String(copy.text || "") + draftFileList(copy.attachments);
      const actions = document.createElement("div");
      actions.className = "cx-approve-secondary-row";
      const restore = makeActionButton("恢复到输入框", "cx-secondary-btn", () => {
        if (!valid()) return;
        const buf = syncActiveComposerDOMToBuffer();
        if (!buf || buf.hasUnresolvedConflict) {
          showToast("请先处理当前草稿冲突", true);
          return;
        }
        const hasDraft = buf.text || buf.attachments.length || buf.removedAttachmentIds.length || hasDraftContext(buf);
        const alreadySaved = loadPendingSubmissionsFromLocalForScope(compKey).some(rec => rec.text === buf.text &&
          attachmentsEqualShallow(rec.attachments, buf.attachments) &&
          JSON.stringify(draftContext(rec)) === JSON.stringify(draftContext(buf)) &&
          JSON.stringify(rec.removedAttachmentIds || []) === JSON.stringify(buf.removedAttachmentIds));
        if (hasDraft && !alreadySaved && !persistPendingSubmissionToLocal({
          submissionId: "draft-" + createDraftWriterId(),
          gw: currentGatewayKey(), nodeKey: currentNodeKey(), compKey, scopeKey: currentDraftScopeKey(),
          text: buf.text, attachments: buf.attachments, ...draftContext(buf),
          removedAttachmentIds: buf.removedAttachmentIds.slice(), status: "draft",
        })) return;
        $("cx-composer-input").value = String(copy.text || "");
        state.attachments = cloneAttachmentArray(copy.attachments);
        restoreComposerContext(copy);
        state.removedAttachmentIds = (copy.removedAttachmentIds || []).slice();
        scheduleDraftSave();
        renderAttachmentsBar();
        autoResizeTextarea();
        closeRecoveryModal();
        renderRecoveryTrigger();
        $("cx-composer-input").focus();
        showToast("已恢复到输入框");
      });
      let confirmDiscard = false;
      const discard = makeActionButton("放弃副本", "cx-decline-btn", () => {
        if (!valid()) return;
        if (!confirmDiscard) {
          confirmDiscard = true;
          discard.textContent = "确认放弃副本";
          return;
        }
        if (!removePendingSubmissionFromLocal(copy.submissionId)) return;
        renderRecoveryTrigger();
        openRecoveryModal();
        showToast("已放弃本地副本");
      });
      actions.append(restore, discard);
      row.append(title, preview, actions);
      contents.appendChild(row);
    }
    $("cx-recovery-modal").classList.remove("hidden");
    $("cx-recovery-close").focus();
  }

  function openDraftConflictModal() {
    if (typeof document === "undefined" || !document || !document.body) return;
    if (!isComposerReadyForCurrentScope()) return;
    const compKey = state.composerBoundScope || currentCompositeScopeKey();
    const scopeKey = currentDraftScopeKey();
    const buf = getOrCreateComposerBuffer(compKey);
    if (!buf.hasUnresolvedConflict) return;

    let modal = $("cx-draft-conflict-modal");
    if (!modal) {
      modal = document.createElement("div");
      modal.id = "cx-draft-conflict-modal";
      modal.className = "cx-modal-backdrop";
      modal.setAttribute("role", "dialog");
      modal.setAttribute("aria-modal", "true");
      document.body.appendChild(modal);
    }
    clearElementChildren(modal);
    modal.classList.remove("hidden");

    const snapDraft = buf.conflictServerDraft;
    const snapRev = Number((snapDraft && typeof snapDraft.rev === "number" ? snapDraft.rev : buf.conflictRev) || 0);
    const hasNewerUnreadRemote =
      !snapDraft || Number(buf.latestRemoteRev || 0) > snapRev;
    if (hasNewerUnreadRemote) {
      refreshConflictSnapshotFromServer(scopeKey, compKey);
    }
    const localText = String((buf.localConflictSnapshot && buf.localConflictSnapshot.text) || buf.text || "");
    const remoteText = String((snapDraft && snapDraft.text) || "");
    const localFiles = draftFileList(buf.attachments);
    const remoteFiles = draftFileList(snapDraft?.attachments);

    const card = document.createElement("div");
    card.className = "cx-modal-card cx-modal-wide";
    card.innerHTML =
      '<div class="cx-modal-head"><div><h2>草稿版本冲突 (远端 v' +
      escapeHTML(String(snapRev)) +
      ')</h2><p class="cx-modal-sub">已同时保留您的本地草稿与远端最新草稿，请选择处理方式</p></div></div>' +
      '<div class="cx-ws-modal-body">' +
      '<div class="cx-field-group"><label>本地未同步草稿（基准 v' +
      escapeHTML(String(buf.syncedRev || 0)) +
      '）</label><pre class="cx-code-block"><code>' +
      escapeHTML((localText + localFiles) || "(空)") +
      "</code></pre></div>" +
      '<div class="cx-field-group"><label>远端草稿（v' +
      escapeHTML(String(snapRev)) +
      '）</label><pre class="cx-code-block"><code>' +
      escapeHTML((remoteText + remoteFiles) || "(空)") +
      "</code></pre></div>" +
      "</div>";

    const actions = document.createElement("div");
    actions.className = "cx-approve-secondary-row";

    const useLocalBtn = document.createElement("button");
    useLocalBtn.type = "button";
    useLocalBtn.className = "cx-approve-primary-btn";
    useLocalBtn.disabled = hasNewerUnreadRemote;
    useLocalBtn.textContent = hasNewerUnreadRemote
      ? "正在拉取远端最新草稿…"
      : "采用本地草稿覆盖 v" + snapRev;
    useLocalBtn.addEventListener("click", async () => {
      if (useLocalBtn.disabled) return;
      modal.classList.add("hidden");
      await resolveDraftConflict("use_local", snapRev, compKey);
    });

    const useRemoteBtn = document.createElement("button");
    useRemoteBtn.type = "button";
    useRemoteBtn.className = "cx-secondary-btn";
    useRemoteBtn.disabled = hasNewerUnreadRemote;
    useRemoteBtn.textContent = "采用远端草稿 v" + snapRev;
    useRemoteBtn.addEventListener("click", async () => {
      if (useRemoteBtn.disabled) return;
      modal.classList.add("hidden");
      await resolveDraftConflict("use_remote", snapRev, compKey);
    });

    const mergeBtn = document.createElement("button");
    mergeBtn.type = "button";
    mergeBtn.className = "cx-secondary-btn";
    mergeBtn.disabled = hasNewerUnreadRemote;
    mergeBtn.textContent = "合并两份草稿";
    mergeBtn.addEventListener("click", async () => {
      if (mergeBtn.disabled) return;
      modal.classList.add("hidden");
      await resolveDraftConflict("merge", snapRev, compKey);
    });

    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "cx-secondary-btn";
    cancelBtn.textContent = "稍后处理";
    cancelBtn.addEventListener("click", () => {
      modal.classList.add("hidden");
    });

    actions.append(useLocalBtn, useRemoteBtn, mergeBtn, cancelBtn);
    card.appendChild(actions);
    modal.appendChild(card);
  }

  function renderDraftConflictTrigger() {
    if (typeof document === "undefined" || !document || !document.body) return;
    const dock = $("cx-composer-dock");
    if (!dock || typeof dock.querySelector !== "function") return;
    const rightBox = dock.querySelector(".cx-controls-right");
    if (!rightBox || typeof rightBox.appendChild !== "function") return;
    let btn = $("cx-draft-conflict-btn");
    const activeReady = isComposerReadyForCurrentScope();
    const compKey = activeReady ? (state.composerBoundScope || currentCompositeScopeKey()) : "";
    const buf = compKey ? state.composerBuffers.get(compKey) : null;
    const show = Boolean(activeReady && buf && buf.hasUnresolvedConflict);
    if (!show) {
      if (btn && btn.classList) btn.classList.add("hidden");
      return;
    }
    if (!btn) {
      btn = document.createElement("button");
      btn.id = "cx-draft-conflict-btn";
      btn.type = "button";
      btn.className = "cx-control-chip";
      btn.addEventListener("click", openDraftConflictModal);
      rightBox.appendChild(btn);
    }
    const snapRev = Number(
      (buf.conflictServerDraft && typeof buf.conflictServerDraft.rev === "number"
        ? buf.conflictServerDraft.rev
        : buf.conflictRev) || 0
    );
    btn.textContent = "处理草稿冲突 (v" + snapRev + ")";
    if (btn.classList) btn.classList.remove("hidden");
  }

  async function resolveDraftConflict(mode, expectedConflictRev, explicitCompKey) {
    const compKey = String(
      explicitCompKey || state.composerBoundScope || currentCompositeScopeKey() || ""
    ).trim();
    if (!compKey) return false;
    const buf = getOrCreateComposerBuffer(compKey);
    if (!buf.hasUnresolvedConflict) return false;
    const snapDraft = buf.conflictServerDraft;
    const snapRev = Number(
      (snapDraft && typeof snapDraft.rev === "number" ? snapDraft.rev : buf.conflictRev) || 0
    );
    const currentConflictRev = Number(buf.conflictRev || 0);
    if (snapRev !== currentConflictRev) {
      return false;
    }
    if (
      expectedConflictRev !== undefined &&
      Number(expectedConflictRev) !== snapRev
    ) {
      return false;
    }
    const targetRev = expectedConflictRev !== undefined ? Number(expectedConflictRev) : snapRev;
    if (!(targetRev > 0)) return false;

    const isActiveBound =
      isComposerReadyForCurrentScope() &&
      (state.composerBoundScope || currentCompositeScopeKey()) === compKey;
    const scopeKeyForSave = isActiveBound ? currentDraftScopeKey() : scopeKeyFromCompositeKey(compKey);

    if (!snapDraft || Number(buf.latestRemoteRev || 0) > snapRev) {
      refreshConflictSnapshotFromServer(scopeKeyForSave, compKey);
      return false;
    }

    if (mode === "use_remote") {
      const remote = snapDraft;
      const nextText = remote && !remote.deleted ? String(remote.text || "") : "";
      const nextAtts =
        remote && !remote.deleted && Array.isArray(remote.attachments)
          ? cloneAttachmentArray(remote.attachments)
          : [];
      Object.assign(buf, draftContext());
      buf.text = nextText;
      buf.attachments = nextAtts;
      buf.removedAttachmentIds = [];
      buf.syncedRev = targetRev;
      buf.confirmedWriterId = String((remote && remote.updatedByWriterId) || "").trim();
      buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), targetRev);
      buf.initialGetConfirmed = true;
      buf.hasLocalState = nextText.length > 0 || nextAtts.length > 0;
      buf.pendingSave = false;
      buf.saveRetryCount = 0;
      buf.hasUnresolvedConflict = false;
      buf.conflictRev = 0;
      buf.conflictNotifiedRev = 0;
      buf.conflictServerDraft = null;
      buf.localConflictSnapshot = null;
      buf.editVersion += 1;
      buf.lastSavedEditVersion = buf.editVersion;
      buf.syncedEditVersion = buf.editVersion;
      clearUnsyncedDraftFromLocal(compKey, { onlyIfOwnedBySelf: true });
      if (isActiveBound) {
        const ta = $("cx-composer-input");
        if (ta) ta.value = nextText;
        restoreComposerContext(buf);
        state.attachments = cloneAttachmentArray(nextAtts);
        state.removedAttachmentIds = [];
        autoResizeTextarea();
        renderAttachmentsBar();
        renderDraftConflictTrigger();
      }
      return true;
    }

    if (mode !== "use_local" && mode !== "merge") {
      return false;
    }
    if (isActiveBound) {
      syncActiveComposerDOMToBuffer();
    }
    if (mode === "merge") {
      if (!mergeDraftFiles(buf, snapDraft, extractNodeFromCompositeKey(compKey))) return false;
      if (isActiveBound) {
        state.attachments = cloneAttachmentArray(buf.attachments);
        state.removedAttachmentIds = buf.removedAttachmentIds.slice();
        renderAttachmentsBar();
      }
    }
    if (mode === "merge" && snapDraft && snapDraft.text) {
      const remoteText = String(snapDraft.text || "");
      const localText = String(buf.text || "");
      if (remoteText && remoteText !== localText) {
        const merged = localText ? localText + "\n\n" + remoteText : remoteText;
        buf.text = merged;
        buf.hasLocalState = merged.length > 0 || buf.attachments.length > 0;
        buf.editVersion += 1;
        if (isActiveBound) {
          const ta = $("cx-composer-input");
          if (ta) ta.value = merged;
          autoResizeTextarea();
        }
      }
    }
    const cwdForSave = isActiveBound ? state.newThreadCwd || state.activeThread?.cwd || "" : "";
    persistUnsyncedDraftToLocal(compKey, scopeKeyForSave, buf, cwdForSave);
    await saveDraftForScope(scopeKeyForSave, compKey, cwdForSave, false, {
      explicitConflictRev: targetRev,
    });
    return !buf.hasUnresolvedConflict;
  }

  state.resolveDraftConflict = resolveDraftConflict;
  if (typeof window !== "undefined" && window) {
    window.__cxResolveDraftConflict = resolveDraftConflict;
  }

  function parseUuidV7TimestampMs(id) {
    const s = String(id || "").trim();
    if (s.length !== 36 || s[8] !== "-" || s[13] !== "-" || s[18] !== "-" || s[23] !== "-") {
      return 0;
    }
    if (s[14] !== "7") return 0;
    const hexTs = s.slice(0, 8) + s.slice(9, 13);
    if (!/^[0-9a-fA-F]{12}$/.test(hexTs)) return 0;
    const ms = parseInt(hexTs, 16);
    return Number.isFinite(ms) && ms > 0 ? ms : 0;
  }

  function normalizeSubmittedDraftText(s) {
    return String(s || "").replace(/\r\n/g, "\n").trim();
  }

  function extractSubmittedUserMessages(td) {
    if (!td || !Array.isArray(td.turns) || td.turns.length === 0) return [];
    const out = [];
    for (let i = td.turns.length - 1; i >= 0; i--) {
      const tr = td.turns[i];
      if (!tr || !tr.id || tr.id === "history_paginated_notice" || tr.id === "history_truncated_notice") {
        continue;
      }
      const turnTsMs =
        Number(tr.startedAtMs || 0) ||
        Number(tr.completedAtMs || 0) ||
        parseUuidV7TimestampMs(tr.id) ||
        0;
      const items = Array.isArray(tr.items) ? tr.items : [];
      const userEntries = [];
      let maxItemTsMs = turnTsMs;
      for (let j = 0; j < items.length; j++) {
        const it = items[j];
        if (it && it.type === "userMessage" && typeof it.text === "string") {
          const clean = normalizeSubmittedDraftText(it.text);
          if (!clean) continue;
          const itemTsMs = Math.max(
            turnTsMs,
            Number(it.startedAtMs || 0),
            parseUuidV7TimestampMs(it.id)
          );
          if (itemTsMs > maxItemTsMs) maxItemTsMs = itemTsMs;
          userEntries.push({ text: clean, tsMs: itemTsMs });
        }
      }
      if (userEntries.length === 0) continue;
      if (maxItemTsMs <= 0) continue;
      out.push({
        turnId: String(tr.id || ""),
        text: userEntries.map((u) => u.text).join("\n").trim(),
        entries: userEntries,
        tsMs: maxItemTsMs,
      });
    }
    return out;
  }

  function isDraftAlreadySubmittedInThread(draftText, draftAtts, draftUpdatedAtMs, td) {
    const cleanDraft = normalizeSubmittedDraftText(draftText);
    if (!cleanDraft) return false;
    if (Array.isArray(draftAtts) && draftAtts.length > 0) return false;
    const draftTs = Number(draftUpdatedAtMs || 0);
    if (draftTs <= 0) return false;
    const submittedTurns = extractSubmittedUserMessages(td);
    for (let i = 0; i < submittedTurns.length; i++) {
      const entry = submittedTurns[i];
      if (entry.text === cleanDraft && entry.tsMs > 0 && draftTs <= entry.tsMs + 10000) {
        return true;
      }
      for (let j = 0; j < entry.entries.length; j++) {
        const ue = entry.entries[j];
        if (ue.text === cleanDraft && ue.tsMs > 0 && draftTs <= ue.tsMs + 10000) {
          return true;
        }
      }
    }
    return false;
  }

  function reconcileSubmittedDraftForActiveThread(td) {
    if (!td || !state.activeThreadId || rawThreadId(td.id) !== rawThreadId(state.activeThreadId)) {
      return false;
    }
    if (!isComposerReadyForCurrentScope()) return false;
    const compKey = state.composerBoundScope || currentCompositeScopeKey();
    const scopeKey = currentDraftScopeKey();
    if (!compKey || !scopeKey || state.sendingScopes.has(compKey)) return false;
    const curBuf = getOrCreateComposerBuffer(compKey);
    if (!curBuf || curBuf.pendingSave || !curBuf.text || hasDraftContext(curBuf)) return false;
    const draftTs = Number(curBuf.remoteUpdatedAtMs || 0);
    if (!isDraftAlreadySubmittedInThread(curBuf.text, curBuf.attachments, draftTs, td)) {
      return false;
    }
    const staleText = curBuf.text || "";
    const staleRev = Number(curBuf.syncedRev || curBuf.latestRemoteRev || 0);
    const staleWriter = String(curBuf.confirmedWriterId || state.writerId || "").trim();
    curBuf.text = "";
    curBuf.attachments = [];
    curBuf.removedAttachmentIds = [];
    curBuf.hasLocalState = false;
    curBuf.pendingSave = false;
    curBuf.remoteUpdatedAtMs = 0;
    curBuf.editVersion += 1;
    curBuf.lastSavedEditVersion = curBuf.editVersion;
    curBuf.syncedEditVersion = curBuf.editVersion;
    clearUnsyncedDraftFromLocal(compKey, {
      onlyIfMatchesSnapshot: true,
      text: staleText,
      attachments: [],
    });
    const ta = $("cx-composer-input");
    if (ta) ta.value = "";
    state.attachments = [];
    state.removedAttachmentIds = [];
    autoResizeTextarea();
    renderAttachmentsBar();
    renderDraftConflictTrigger();
    syncSendingStateForCurrentScope();
    if (staleRev > 0) {
      markDraftSentForScope(scopeKey, compKey, staleRev, curBuf.editVersion, staleWriter, undefined, {
        sentText: staleText,
        sentAttachments: [],
      });
    }
    return true;
  }

  async function loadDraftForCurrentScope(expectedGen) {
    const nodeKey = currentNodeKey();
    const scopeKey = currentDraftScopeKey();
    const baseKey = baseDraftScopeKey();
    const compKey = makeCompositeScopeKey(scopeKey, nodeKey);
    const genAtStart = expectedGen !== undefined ? expectedGen : state.switchGeneration;

    if (state.draftOpQueues.has(compKey)) {
      try {
        await state.draftOpQueues.get(compKey);
      } catch (_) {}
      if (state.switchGeneration !== genAtStart) return;
      if (currentCompositeScopeKey() !== compKey || !isComposerReadyForCurrentScope()) return;
    }

    const bufAtStart = syncActiveComposerDOMToBuffer() || getOrCreateComposerBuffer(compKey);
    if (restoreUnsyncedDraftFromLocalIfNeeded(compKey, bufAtStart)) {
      if (currentCompositeScopeKey() === compKey && isComposerReadyForCurrentScope()) {
        const ta = $("cx-composer-input");
        if (ta) ta.value = bufAtStart.text || "";
        state.attachments = cloneAttachmentArray(bufAtStart.attachments);
        restoreComposerContext(bufAtStart);
        state.removedAttachmentIds = Array.isArray(bufAtStart.removedAttachmentIds)
          ? bufAtStart.removedAttachmentIds.slice()
          : [];
        autoResizeTextarea();
        renderAttachmentsBar();
        renderDraftConflictTrigger();
      }
    }
    const editVersionAtStart = bufAtStart.editVersion;

    try {
      const data = await apiFetch("/gateway/drafts?scopeKey=" + encodeURIComponent(scopeKey));
      let d = data && data.draft;
      let migratedFromLegacy = false;

      if (
        !d &&
        scopeKey.startsWith("cx1:") &&
        baseKey.startsWith("conv:cx_") &&
        !state.legacyMigratedScopes.has(scopeKey)
      ) {
        state.legacyMigratedScopes.add(scopeKey);
        const tidForMig = rawThreadId(baseKey.slice("conv:".length));
        if (tidForMig && isThreadUnambiguouslyOwnedByNode(tidForMig, nodeKey)) {
          try {
            const legacyRes = await apiFetch("/gateway/drafts?scopeKey=" + encodeURIComponent(baseKey));
            const legacyDraft = legacyRes && legacyRes.draft;
            if (
              legacyDraft &&
              !legacyDraft.deleted &&
              ((legacyDraft.text && legacyDraft.text.length > 0) ||
                (Array.isArray(legacyDraft.attachments) && legacyDraft.attachments.length > 0))
            ) {
              const legacyOriginNode = String(
                legacyDraft.originNodeId || legacyDraft.nodeId || ""
              ).trim();
              const legacyOriginTid = legacyDraft.originThreadId
                ? rawThreadId(legacyDraft.originThreadId)
                : "";
              const rawAtts = Array.isArray(legacyDraft.attachments)
                ? cloneAttachmentArray(legacyDraft.attachments)
                : [];
              const originVerified =
                Boolean(legacyOriginNode) &&
                legacyOriginNode === nodeKey &&
                (!legacyOriginTid || legacyOriginTid === tidForMig) &&
                rawAtts.every((att) => {
                  const attNode = String((att && att.nodeId) || "").trim();
                  return Boolean(attNode) && attNode === nodeKey;
                });
              if (originVerified) {
                const verifiedAtts = rawAtts.map((att) =>
                  Object.assign({}, att, {
                    nodeId: String((att && att.nodeId) || "").trim(),
                  })
                );
                d = Object.assign({}, legacyDraft, {
                  rev: 0,
                  nodeId: nodeKey,
                  originNodeId: nodeKey,
                  originThreadId: tidForMig,
                  attachments: verifiedAtts,
                });
                migratedFromLegacy = true;
              } else {
                state.unverifiedLegacyDrafts.set(
                  baseKey,
                  Object.assign({}, legacyDraft, { attachments: rawAtts })
                );
              }
            }
          } catch (_) {}
        }
      }

      const remoteRev = d ? Number(d.rev || 0) : 0;
      const prevMeta = state.draftsByScope.get(compKey) || state.draftsByScope.get(scopeKey) || { rev: 0 };
      const nextRev = Math.max(Number(prevMeta.rev || 0), remoteRev);
      state.draftsByScope.set(compKey, { rev: nextRev });
      state.draftsByScope.set(scopeKey, { rev: nextRev });
      bufAtStart.latestRemoteRev = Math.max(Number(bufAtStart.latestRemoteRev || 0), remoteRev);

      if (state.switchGeneration !== genAtStart) return;
      if (currentCompositeScopeKey() !== compKey || !isComposerReadyForCurrentScope()) return;

      const curBuf = syncActiveComposerDOMToBuffer() || getOrCreateComposerBuffer(compKey);
      curBuf.latestRemoteRev = Math.max(Number(curBuf.latestRemoteRev || 0), remoteRev);
      curBuf.initialGetConfirmed = true;
      if (curBuf.editVersion !== editVersionAtStart) return;

      if (curBuf.hasLocalState) {
        if (!d || remoteRev <= Number(curBuf.syncedRev || 0)) {
          if (
            curBuf.pendingSave &&
            !curBuf.hasUnresolvedConflict &&
            curBuf.lastSavedEditVersion !== curBuf.editVersion &&
            !state.draftTimer &&
            !curBuf.retryTimerId
          ) {
            const cwdForRecovery =
              state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "";
            scheduleRetryAfterSaveFailure(
              scopeKey,
              compKey,
              cwdForRecovery,
              DRAFT_SAVE_RETRY_DELAYS_MS[0]
            );
          }
          return;
        }
        if (
          (curBuf.hasUnresolvedConflict && remoteRev <= Number(curBuf.conflictRev || 0)) ||
          curBuf.lastSavedEditVersion !== curBuf.editVersion
        ) {
          if (
            d &&
            !d.deleted &&
            remoteRev > Number(curBuf.syncedRev || 0) &&
            (d.text || "") === (curBuf.text || "") &&
            attachmentsEqualShallow(d.attachments, curBuf.attachments)
          ) {
            curBuf.syncedRev = remoteRev;
            curBuf.confirmedWriterId = String(d.updatedByWriterId || "").trim();
            curBuf.pendingSave = false;
            curBuf.saveRetryCount = 0;
            curBuf.hasUnresolvedConflict = false;
            curBuf.conflictRev = 0;
            curBuf.conflictNotifiedRev = 0;
            curBuf.conflictServerDraft = null;
            curBuf.localConflictSnapshot = null;
            curBuf.lastSavedEditVersion = curBuf.editVersion;
            curBuf.syncedEditVersion = curBuf.editVersion;
            clearUnsyncedDraftFromLocal(compKey, {
              onlyIfMatchesSnapshot: true,
              text: d.text || "",
              attachments: d.attachments,
            });
            renderDraftConflictTrigger();
            return;
          }
          if (
            d &&
            !d.deleted &&
            remoteRev > Number(curBuf.syncedRev || 0) &&
            (!d.updatedByWriterId || d.updatedByWriterId !== state.writerId)
          ) {
            curBuf.hasUnresolvedConflict = true;
            if (!curBuf.conflictServerDraft || remoteRev >= Number(curBuf.conflictServerDraft.rev || 0)) {
              curBuf.conflictServerDraft = Object.assign({}, d, {
                attachments: cloneAttachmentArray(d.attachments),
              });
              curBuf.conflictRev = remoteRev;
            }
            curBuf.localConflictSnapshot = {
              text: curBuf.text || "",
              attachments: cloneAttachmentArray(curBuf.attachments),
              capturedAtMs: Date.now(),
            };
            persistUnsyncedDraftToLocal(compKey, scopeKey, curBuf, "");
            renderDraftConflictTrigger();
          }
          return;
        }
      }

      if (d && !d.deleted) {
        const remoteDraftTs = Number(d.updatedAtMs || d.clientUpdatedAtMs || 0);
        if ((d.text || "") !== curBuf.text || !attachmentsEqualShallow(d.attachments, curBuf.attachments)) {
          Object.assign(curBuf, draftContext());
          restoreComposerContext();
        }
        const alreadySubmitted =
          !hasDraftContext(curBuf) && state.activeThread &&
          state.activeThreadId &&
          rawThreadId(state.activeThread.id) === rawThreadId(state.activeThreadId) &&
          isDraftAlreadySubmittedInThread(d.text || "", d.attachments, remoteDraftTs, state.activeThread);
        if (alreadySubmitted) {
          const staleText = d.text || "";
          const staleWriter = String(d.updatedByWriterId || "").trim();
          curBuf.text = "";
          curBuf.attachments = [];
          curBuf.removedAttachmentIds = [];
          curBuf.syncedRev = remoteRev;
          curBuf.confirmedWriterId = staleWriter;
          curBuf.remoteUpdatedAtMs = 0;
          curBuf.hasLocalState = false;
          curBuf.pendingSave = false;
          curBuf.saveRetryCount = 0;
          curBuf.hasUnresolvedConflict = false;
          curBuf.conflictRev = 0;
          curBuf.conflictNotifiedRev = 0;
          curBuf.conflictServerDraft = null;
          curBuf.localConflictSnapshot = null;
          curBuf.editVersion += 1;
          curBuf.lastSavedEditVersion = curBuf.editVersion;
          curBuf.syncedEditVersion = curBuf.editVersion;
          clearUnsyncedDraftFromLocal(compKey, {
            onlyIfMatchesSnapshot: true,
            text: staleText,
            attachments: [],
          });
          $("cx-composer-input").value = "";
          state.attachments = [];
          state.removedAttachmentIds = [];
          if (remoteRev > 0 && !migratedFromLegacy) {
            markDraftSentForScope(scopeKey, compKey, remoteRev, curBuf.editVersion, staleWriter, undefined, {
              sentText: staleText,
              sentAttachments: [],
            });
          }
        } else {
          const nextText = d.text || "";
          const nextAtts = Array.isArray(d.attachments) ? cloneAttachmentArray(d.attachments) : [];
          const nextConfirmedWriter = migratedFromLegacy
            ? ""
            : String(d.updatedByWriterId || "").trim();
          const appliedNewDraftState =
            nextText !== (curBuf.text || "") ||
            !attachmentsEqualShallow(nextAtts, curBuf.attachments) ||
            (!migratedFromLegacy && remoteRev !== Number(curBuf.syncedRev || 0)) ||
            (!migratedFromLegacy && nextConfirmedWriter !== String(curBuf.confirmedWriterId || ""));
          curBuf.text = nextText;
          curBuf.attachments = nextAtts;
          curBuf.removedAttachmentIds = [];
          curBuf.syncedRev = migratedFromLegacy ? 0 : remoteRev;
          curBuf.confirmedWriterId = nextConfirmedWriter;
          curBuf.remoteUpdatedAtMs = remoteDraftTs;
          curBuf.hasLocalState = nextText.length > 0 || nextAtts.length > 0 || hasDraftContext(curBuf);
          curBuf.pendingSave = Boolean(migratedFromLegacy);
          curBuf.saveRetryCount = 0;
          curBuf.hasUnresolvedConflict = false;
          curBuf.conflictRev = 0;
          curBuf.conflictNotifiedRev = 0;
          curBuf.conflictServerDraft = null;
          curBuf.localConflictSnapshot = null;
          if (migratedFromLegacy) {
            curBuf.editVersion += 1;
            curBuf.lastSavedEditVersion = 0;
          } else {
            if (appliedNewDraftState) {
              curBuf.editVersion += 1;
            }
            curBuf.lastSavedEditVersion = curBuf.editVersion;
            curBuf.syncedEditVersion = curBuf.editVersion;
            clearUnsyncedDraftFromLocal(compKey, {
              onlyIfMatchesSnapshot: true,
              text: nextText,
              attachments: nextAtts,
            });
          }
          $("cx-composer-input").value = nextText;
          state.attachments = cloneAttachmentArray(nextAtts);
          state.removedAttachmentIds = [];
          if (migratedFromLegacy) {
            const migCwd = state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "";
            saveDraftForScope(scopeKey, compKey, migCwd, false);
          }
        }
      } else {
        // A mention-only draft can have an empty server representation.
        if (curBuf.text || curBuf.attachments.length || (d?.deleted && remoteRev > curBuf.syncedRev)) {
          Object.assign(curBuf, draftContext());
          restoreComposerContext();
        }
        const appliedClearDiff =
          Boolean(curBuf.text) ||
          (Array.isArray(curBuf.attachments) && curBuf.attachments.length > 0) ||
          remoteRev !== Number(curBuf.syncedRev || 0);
        curBuf.text = "";
        curBuf.attachments = [];
        curBuf.removedAttachmentIds = [];
        curBuf.syncedRev = remoteRev;
        curBuf.confirmedWriterId = d ? String(d.updatedByWriterId || "").trim() : "";
        curBuf.hasLocalState = hasDraftContext(curBuf);
        curBuf.pendingSave = false;
        curBuf.saveRetryCount = 0;
        curBuf.hasUnresolvedConflict = false;
        curBuf.conflictRev = 0;
        curBuf.conflictNotifiedRev = 0;
        curBuf.conflictServerDraft = null;
        curBuf.localConflictSnapshot = null;
        if (appliedClearDiff) {
          curBuf.editVersion += 1;
        }
        curBuf.lastSavedEditVersion = curBuf.editVersion;
        curBuf.syncedEditVersion = curBuf.editVersion;
        // An empty GET has no proof about edits made after the request began.
        clearUnsyncedDraftFromLocal(compKey, { maxEditVersion: editVersionAtStart });
        $("cx-composer-input").value = "";
        state.attachments = [];
        state.removedAttachmentIds = [];
      }
      autoResizeTextarea();
      renderAttachmentsBar();
      renderDraftConflictTrigger();
    } catch (_) {
      // GET failed (e.g. 503): keep initialGetConfirmed=false and never pretend draft is synced!
    }
  }

  function handleRemoteDraftChanged(ev) {
    if (!ev || !ev.scopeKey) return;
    const curScope = currentDraftScopeKey();
    const curBase = baseDraftScopeKey();
    const curNode = currentNodeKey();
    let scopeMatches = ev.scopeKey === curScope;
    if (!scopeMatches && curScope.startsWith("cx1:") && ev.scopeKey === curBase && state.activeThreadId) {
      scopeMatches = isThreadUnambiguouslyOwnedByNode(state.activeThreadId, curNode);
    }
    if (!scopeMatches) return;
    if (!isComposerReadyForCurrentScope()) return;
    ensureDraftClientIdentity();
    const curComp = state.composerBoundScope || currentCompositeScopeKey();
    const curBuf = getOrCreateComposerBuffer(curComp);
    if (typeof ev.rev === "number" && ev.rev > 0) {
      const prevMeta = state.draftsByScope.get(curComp) || state.draftsByScope.get(curScope) || { rev: 0 };
      const nextRev = Math.max(Number(prevMeta.rev || 0), ev.rev);
      state.draftsByScope.set(curComp, { rev: nextRev });
      state.draftsByScope.set(curScope, { rev: nextRev });
      curBuf.latestRemoteRev = Math.max(Number(curBuf.latestRemoteRev || 0), ev.rev);
    }
    const isSameWriter = Boolean(ev.updatedByWriterId && ev.updatedByWriterId === state.writerId);
    if (isSameWriter) return;
    const isSameDeviceLegacy =
      !ev.updatedByWriterId && Boolean(ev.updatedByDeviceId && ev.updatedByDeviceId === state.deviceId);
    if (isSameDeviceLegacy && ev.deletedReason !== "sent") return;
    const elapsedSinceType = Date.now() - state.lastUserTypeAtMs;
    if (elapsedSinceType < 2200) {
      if (state.remoteDraftGraceTimer) clearTimeout(state.remoteDraftGraceTimer);
      const genAtEvent = state.switchGeneration;
      state.remoteDraftGraceTimer = setTimeout(() => {
        state.remoteDraftGraceTimer = null;
        if (state.switchGeneration === genAtEvent && isComposerReadyForCurrentScope()) {
          loadDraftForCurrentScope(genAtEvent);
        }
      }, Math.max(50, 2200 - elapsedSinceType));
      return;
    }
    loadDraftForCurrentScope(state.switchGeneration);
  }

  function scheduleDraftSaveForTarget(target, delayMs) {
    if (!target || !target.scopeKey || !target.compKey) return;
    if (state.draftTimer) clearTimeout(state.draftTimer);
    state.draftTimerTarget = target;
    state.draftTimer = setTimeout(() => {
      state.draftTimer = null;
      state.draftTimerTarget = null;
      saveDraftForScope(target.scopeKey, target.compKey, target.cwd, false);
    }, typeof delayMs === "number" ? delayMs : 420);
  }

  function scheduleDraftSave() {
    if (!isComposerReadyForCurrentScope()) {
      const ta = $("cx-composer-input");
      if (ta && ta.value) ta.value = "";
      syncSendingStateForCurrentScope();
      return;
    }
    const buf = syncActiveComposerDOMToBuffer();
    syncSendingStateForCurrentScope();
    if (buf) {
      buf.pendingSave = true;
      buf.saveRetryCount = 0;
    }
    state.lastUserTypeAtMs = Date.now();
    const target = {
      scopeKey: currentDraftScopeKey(),
      compKey: state.composerBoundScope || currentCompositeScopeKey(),
      cwd: state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "",
      isRetry: false,
    };
    if (buf) {
      persistUnsyncedDraftToLocal(target.compKey, target.scopeKey, buf, target.cwd);
    }
    scheduleDraftSaveForTarget(target, 420);
  }

  function flushPendingDraftSave() {
    if (state.draftTimer) {
      clearTimeout(state.draftTimer);
      const target = state.draftTimerTarget;
      state.draftTimer = null;
      state.draftTimerTarget = null;
      if (target) {
        if (isComposerReadyForCurrentScope() && (state.composerBoundScope || currentCompositeScopeKey()) === target.compKey) {
          syncActiveComposerDOMToBuffer();
        }
        saveDraftForScope(target.scopeKey, target.compKey, target.cwd, false);
      } else {
        saveCurrentDraft(false);
      }
    }
  }

  function scheduleRetryAfterSaveFailure(scopeKey, effectiveCompKey, workspaceUri, delayMs) {
    const isStillActiveScope =
      isComposerReadyForCurrentScope() &&
      (state.composerBoundScope || currentCompositeScopeKey()) === effectiveCompKey;
    if (isStillActiveScope && !state.draftTimer) {
      scheduleDraftSaveForTarget(
        {
          scopeKey,
          compKey: effectiveCompKey,
          cwd: workspaceUri || "",
          isRetry: true,
          retryDelayMs: delayMs,
        },
        delayMs
      );
      return;
    }
    scheduleBackgroundRetryForBuffer(scopeKey, effectiveCompKey, workspaceUri || "", delayMs);
  }

  function saveDraftForScope(scopeKey, compKey, workspaceUri, force, options) {
    if (!scopeKey) return Promise.resolve();
    ensureDraftClientIdentity();
    const effectiveCompKey = compKey || makeCompositeScopeKey(scopeKey);
    const buf = getOrCreateComposerBuffer(effectiveCompKey);
    if (buf.retryTimerId) {
      clearTimeout(buf.retryTimerId);
      buf.retryTimerId = null;
    }
    const editVersionAtSend = buf.editVersion;
    buf.lastAttemptedSaveVersion = editVersionAtSend;
    const text = buf.text || "";
    const attachments = cloneAttachmentArray(buf.attachments);
    const removedAttachmentIds = Array.isArray(buf.removedAttachmentIds)
      ? buf.removedAttachmentIds.slice()
      : [];
    const explicitConflictRev =
      options && typeof options.explicitConflictRev === "number" && options.explicitConflictRev > 0
        ? Number(options.explicitConflictRev)
        : 0;
    const cx1Match = /^cx1:([^:]+):/.exec(scopeKey);
    const compNodePart = extractNodeFromCompositeKey(effectiveCompKey);
    const targetNodeKey = String((cx1Match && cx1Match[1]) || compNodePart || currentNodeKey() || "").trim();
    const bareScope = stripCx1ScopePrefix(scopeKey);
    const originThreadId = bareScope.startsWith("conv:")
      ? rawThreadId(bareScope.slice("conv:".length))
      : "";
    return enqueueDraftOp(effectiveCompKey, async () => {
      const baseRevToUse = explicitConflictRev > 0 ? explicitConflictRev : Number(buf.syncedRev || 0);
      state.draftClientSeq += 1;
      try {
        const res = await apiFetch("/gateway/drafts", {
          method: "PUT",
          body: {
            scopeKey,
            nodeId: targetNodeKey,
            originNodeId: targetNodeKey,
            originThreadId,
            baseRev: baseRevToUse,
            clientUpdatedAtMs: Date.now(),
            clientSeq: state.draftClientSeq,
            deviceId: state.deviceId,
            writerId: state.writerId,
            sessionId: state.draftSessionId,
            deviceLabel: "ChatGPT Workbench",
            text,
            attachments,
            removedAttachmentIds,
            workspaceUri: workspaceUri || "",
            force: !!force,
          },
        });
        if (res && res.draft && typeof res.draft.rev === "number") {
          if (
            res.status !== "stale_ignored" &&
            res.status !== "superseded_by_sent" &&
            res.status !== "superseded_by_delete"
          ) {
            const curMeta =
              state.draftsByScope.get(effectiveCompKey) ||
              state.draftsByScope.get(scopeKey) ||
              { rev: 0 };
            const nextRev = Math.max(Number(curMeta.rev || 0), res.draft.rev);
            state.draftsByScope.set(effectiveCompKey, { rev: nextRev });
            state.draftsByScope.set(scopeKey, { rev: nextRev });
            buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), res.draft.rev);
            buf.syncedRev = Math.max(Number(buf.syncedRev || 0), res.draft.rev);
            buf.confirmedWriterId = String(
              (res.draft && res.draft.updatedByWriterId) || state.writerId || ""
            ).trim();
            buf.initialGetConfirmed = true;
            buf.syncedEditVersion = Math.max(Number(buf.syncedEditVersion || 0), editVersionAtSend);
            buf.saveRetryCount = 0;
            if (buf.editVersion === editVersionAtSend) {
              buf.lastSavedEditVersion = editVersionAtSend;
              buf.pendingSave = false;
              buf.hasUnresolvedConflict = false;
              buf.conflictRev = 0;
              buf.conflictNotifiedRev = 0;
              buf.conflictServerDraft = null;
              buf.localConflictSnapshot = null;
              clearUnsyncedDraftFromLocal(effectiveCompKey, {
                onlyIfOwnedBySelf: true,
                maxEditVersion: editVersionAtSend,
              });
              renderDraftConflictTrigger();
            }
          } else {
            buf.pendingSave = buf.lastSavedEditVersion !== buf.editVersion;
            persistUnsyncedDraftToLocal(effectiveCompKey, scopeKey, buf, workspaceUri || "");
          }
        }
      } catch (err) {
        if (err && err.status === 409) {
          const remoteDraft = err.data && err.data.serverDraft;
          const remoteRev =
            remoteDraft && typeof remoteDraft.rev === "number" ? remoteDraft.rev : 0;
          const curMeta =
            state.draftsByScope.get(effectiveCompKey) ||
            state.draftsByScope.get(scopeKey) ||
            { rev: 0 };
          const alignedRev = Math.max(Number(curMeta.rev || 0), remoteRev);
          state.draftsByScope.set(effectiveCompKey, { rev: alignedRev });
          state.draftsByScope.set(scopeKey, { rev: alignedRev });
          buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), alignedRev);
          buf.hasUnresolvedConflict = true;
          const prevSnapRev = Number(
            (buf.conflictServerDraft && typeof buf.conflictServerDraft.rev === "number"
              ? buf.conflictServerDraft.rev
              : 0)
          );
          if (remoteDraft && remoteRev >= prevSnapRev) {
            buf.conflictServerDraft = Object.assign({}, remoteDraft, {
              attachments: cloneAttachmentArray(remoteDraft.attachments),
            });
            buf.conflictRev = remoteRev;
          } else if (!buf.conflictServerDraft) {
            buf.conflictRev = remoteRev;
          }
          buf.localConflictSnapshot = {
            text: buf.text || text,
            attachments: cloneAttachmentArray(
              buf.attachments && buf.attachments.length > 0 ? buf.attachments : attachments
            ),
            capturedAtMs: Date.now(),
          };
          buf.pendingSave = true;
          buf.saveRetryCount = 0;
          persistUnsyncedDraftToLocal(effectiveCompKey, scopeKey, buf, workspaceUri || "");
          renderDraftConflictTrigger();
          if (Number(buf.latestRemoteRev || 0) > Number(buf.conflictRev || 0)) {
            refreshConflictSnapshotFromServer(scopeKey, effectiveCompKey);
          }
          if (
            Number(buf.conflictNotifiedRev || 0) < Math.max(alignedRev, Number(buf.conflictRev || 0)) ||
            Number(buf.conflictRev || 0) === 0
          ) {
            buf.conflictNotifiedRev = Math.max(alignedRev, Number(buf.conflictRev || 0));
            showToast("检测到其他设备的草稿更新，已为您保留当前本地草稿", true);
          }
          return;
        }
        // Non-409 save failure (e.g. 503 or network outage): retain pendingSave, persist locally, and schedule bounded retry
        buf.pendingSave = true;
        persistUnsyncedDraftToLocal(effectiveCompKey, scopeKey, buf, workspaceUri || "");
        if (
          !buf.hasUnresolvedConflict &&
          buf.lastSavedEditVersion !== buf.editVersion &&
          Number(buf.saveRetryCount || 0) < DRAFT_SAVE_RETRY_DELAYS_MS.length
        ) {
          const retryIdx = Number(buf.saveRetryCount || 0);
          const retryDelayMs = DRAFT_SAVE_RETRY_DELAYS_MS[retryIdx];
          buf.saveRetryCount = retryIdx + 1;
          scheduleRetryAfterSaveFailure(scopeKey, effectiveCompKey, workspaceUri || "", retryDelayMs);
        }
      }
    });
  }

  async function saveCurrentDraft(force) {
    if (!isComposerReadyForCurrentScope()) return;
    syncActiveComposerDOMToBuffer();
    const scopeKey = currentDraftScopeKey();
    const compKey = state.composerBoundScope || currentCompositeScopeKey();
    const cwd = state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || "";
    await saveDraftForScope(scopeKey, compKey, cwd, force);
  }

  function markDraftSentForScope(
    scopeKey,
    compKey,
    expectedBaseRev,
    clearedEditVersion,
    expectedOriginWriterId,
    sentEditVersion,
    sentSnapshot
  ) {
    if (!scopeKey) return Promise.resolve();
    ensureDraftClientIdentity();
    const effectiveCompKey = compKey || makeCompositeScopeKey(scopeKey);
    const bufCheck = getOrCreateComposerBuffer(effectiveCompKey);
    if (
      state.draftTimer &&
      (!state.draftTimerTarget || state.draftTimerTarget.compKey === effectiveCompKey) &&
      (clearedEditVersion === undefined || bufCheck.editVersion <= clearedEditVersion)
    ) {
      clearTimeout(state.draftTimer);
      state.draftTimer = null;
      state.draftTimerTarget = null;
    }
    return enqueueDraftOp(effectiveCompKey, async () => {
      const buf = getOrCreateComposerBuffer(effectiveCompKey);
      if (
        clearedEditVersion !== undefined &&
        (buf.hasLocalState || buf.editVersion > clearedEditVersion)
      ) {
        return;
      }
      let baseRevToUse;
      let originWriterToUse;
      if (expectedBaseRev !== undefined) {
        const ownInFlightPutForSameSend =
          sentEditVersion !== undefined &&
          Number(buf.syncedRev || 0) > Number(expectedBaseRev || 0) &&
          String(buf.confirmedWriterId || "") === String(state.writerId || "") &&
          Number(buf.syncedEditVersion || 0) === Number(sentEditVersion);
        if (ownInFlightPutForSameSend) {
          baseRevToUse = Number(buf.syncedRev || 0);
          originWriterToUse = String(state.writerId || "").trim();
        } else {
          baseRevToUse = Number(expectedBaseRev || 0);
          originWriterToUse = String(
            expectedOriginWriterId !== undefined
              ? expectedOriginWriterId
              : (baseRevToUse > 0 ? buf.confirmedWriterId : "") || state.writerId || ""
          ).trim();
        }
      } else {
        baseRevToUse = Number(buf.syncedRev || 0);
        originWriterToUse = String(
          (baseRevToUse > 0 ? buf.confirmedWriterId : "") || state.writerId || ""
        ).trim();
      }
      state.draftClientSeq += 1;
      let delUrl =
        "/gateway/drafts?scopeKey=" +
        encodeURIComponent(scopeKey) +
        "&reason=sent&deviceId=" +
        encodeURIComponent(state.deviceId) +
        "&writerId=" +
        encodeURIComponent(state.writerId) +
        "&sessionId=" +
        encodeURIComponent(state.draftSessionId) +
        "&baseRev=" +
        encodeURIComponent(String(baseRevToUse)) +
        "&clientTsMs=" +
        Date.now() +
        "&clientSeq=" +
        state.draftClientSeq;
      if (originWriterToUse) {
        delUrl += "&originWriterId=" + encodeURIComponent(originWriterToUse);
      }
      try {
        const delRes = await apiFetch(delUrl, { method: "DELETE" });
        if (delRes && delRes.draft && typeof delRes.draft.rev === "number") {
          const curMeta =
            state.draftsByScope.get(effectiveCompKey) ||
            state.draftsByScope.get(scopeKey) ||
            { rev: 0 };
          const nextRev = Math.max(Number(curMeta.rev || 0), delRes.draft.rev);
          state.draftsByScope.set(effectiveCompKey, { rev: nextRev });
          state.draftsByScope.set(scopeKey, { rev: nextRev });
          buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), delRes.draft.rev);
          if (
            !buf.hasLocalState &&
            (clearedEditVersion === undefined || buf.editVersion === clearedEditVersion)
          ) {
            buf.syncedRev = Math.max(Number(buf.syncedRev || 0), delRes.draft.rev);
            buf.confirmedWriterId = state.writerId;
            buf.initialGetConfirmed = true;
          }
        }
      } catch (err) {
        if (
          err &&
          err.status === 409 &&
          err.data &&
          err.data.serverDraft &&
          typeof err.data.serverDraft.rev === "number"
        ) {
          const srvDraft = err.data.serverDraft;
          const curMeta =
            state.draftsByScope.get(effectiveCompKey) ||
            state.draftsByScope.get(scopeKey) ||
            { rev: 0 };
          const alignedRev = Math.max(Number(curMeta.rev || 0), srvDraft.rev);
          state.draftsByScope.set(effectiveCompKey, { rev: alignedRev });
          state.draftsByScope.set(scopeKey, { rev: alignedRev });
          buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), alignedRev);
          // Retry DELETE once when the 409 server draft matches the exact prompt we just sent
          // (or was written by our own in-flight PUT right before send), preventing zombie drafts.
          const snapText = sentSnapshot && typeof sentSnapshot.sentText === "string"
            ? sentSnapshot.sentText.trim()
            : "";
          const snapAtts = sentSnapshot && Array.isArray(sentSnapshot.sentAttachments)
            ? sentSnapshot.sentAttachments
            : null;
          const matchesSentContent =
            Boolean(sentSnapshot) &&
            !srvDraft.deleted &&
            String(srvDraft.text || "").trim() === snapText &&
            (snapAtts === null || attachmentsEqualShallow(srvDraft.attachments || [], snapAtts));
          const sameWriterUnedited =
            !srvDraft.deleted &&
            !buf.hasLocalState &&
            String(srvDraft.updatedByWriterId || "").trim() === String(state.writerId || "").trim();
          if (
            (matchesSentContent || sameWriterUnedited) &&
            (clearedEditVersion === undefined || buf.editVersion <= clearedEditVersion)
          ) {
            state.draftClientSeq += 1;
            const retryWriter = String(srvDraft.updatedByWriterId || originWriterToUse || state.writerId || "").trim();
            let retryDelUrl =
              "/gateway/drafts?scopeKey=" +
              encodeURIComponent(scopeKey) +
              "&reason=sent&deviceId=" +
              encodeURIComponent(state.deviceId) +
              "&writerId=" +
              encodeURIComponent(state.writerId) +
              "&sessionId=" +
              encodeURIComponent(state.draftSessionId) +
              "&baseRev=" +
              encodeURIComponent(String(srvDraft.rev)) +
              "&clientTsMs=" +
              Date.now() +
              "&clientSeq=" +
              state.draftClientSeq;
            if (retryWriter) {
              retryDelUrl += "&originWriterId=" + encodeURIComponent(retryWriter);
            }
            try {
              const retryRes = await apiFetch(retryDelUrl, { method: "DELETE" });
              if (retryRes && retryRes.draft && typeof retryRes.draft.rev === "number") {
                const retryRev = Math.max(alignedRev, retryRes.draft.rev);
                state.draftsByScope.set(effectiveCompKey, { rev: retryRev });
                state.draftsByScope.set(scopeKey, { rev: retryRev });
                buf.latestRemoteRev = Math.max(Number(buf.latestRemoteRev || 0), retryRev);
                if (!buf.hasLocalState && (clearedEditVersion === undefined || buf.editVersion === clearedEditVersion)) {
                  buf.syncedRev = Math.max(Number(buf.syncedRev || 0), retryRev);
                  buf.confirmedWriterId = state.writerId;
                  buf.initialGetConfirmed = true;
                }
              }
            } catch (_) {}
          }
        }
      }
    });
  }

  async function markCurrentDraftSent(scopeKey) {
    await markDraftSentForScope(scopeKey, makeCompositeScopeKey(scopeKey));
  }

  async function clearSentOriginComposerAndDraft(sendOrigin) {
    const stillSameScope =
      isComposerReadyForCurrentScope() &&
      (state.composerBoundScope || currentCompositeScopeKey()) === sendOrigin.compKey;
    if (stillSameScope) {
      syncActiveComposerDOMToBuffer();
    }
    const buf = getOrCreateComposerBuffer(sendOrigin.compKey);
    const bufferChangedDuringSend = buf.editVersion !== sendOrigin.editVersion;
    if (!bufferChangedDuringSend) {
      if (
        state.draftTimer &&
        (!state.draftTimerTarget || state.draftTimerTarget.compKey === sendOrigin.compKey)
      ) {
        clearTimeout(state.draftTimer);
        state.draftTimer = null;
        state.draftTimerTarget = null;
      }
      if (buf.retryTimerId) {
        clearTimeout(buf.retryTimerId);
        buf.retryTimerId = null;
      }
      Object.assign(buf, draftContext());
      buf.text = "";
      buf.attachments = [];
      buf.removedAttachmentIds = [];
      buf.hasLocalState = false;
      buf.pendingSave = false;
      buf.saveRetryCount = 0;
      buf.hasUnresolvedConflict = false;
      buf.conflictRev = 0;
      buf.conflictNotifiedRev = 0;
      buf.conflictServerDraft = null;
      buf.localConflictSnapshot = null;
      buf.editVersion += 1;
      buf.lastSavedEditVersion = buf.editVersion;
      buf.syncedEditVersion = buf.editVersion;
      clearUnsyncedDraftFromLocal(sendOrigin.compKey, {
        onlyIfOwnedBySelf: true,
        maxEditVersion: sendOrigin.editVersion,
      });
      if (stillSameScope) {
        const ta = $("cx-composer-input");
        if (ta) ta.value = "";
        state.attachments = [];
        state.removedAttachmentIds = [];
        restoreComposerContext();
        if (typeof closeComposerPalette === "function") closeComposerPalette();
        autoResizeTextarea();
        renderAttachmentsBar();
        renderDraftConflictTrigger();
      }
      await markDraftSentForScope(
        sendOrigin.scopeKey,
        sendOrigin.compKey,
        sendOrigin.originBaseRev,
        buf.editVersion,
        sendOrigin.originWriterId,
        sendOrigin.editVersion,
        {
          sentText: sendOrigin.sentText || "",
          sentAttachments: sendOrigin.sentAttachments || [],
        }
      );
      return;
    }
    const hasPendingTimerForScope = Boolean(
      state.draftTimer &&
        state.draftTimerTarget &&
        state.draftTimerTarget.compKey === sendOrigin.compKey
    );
    if (!hasPendingTimerForScope && buf.lastSavedEditVersion !== buf.editVersion) {
      await saveDraftForScope(
        sendOrigin.scopeKey,
        sendOrigin.compKey,
        sendOrigin.draftCwd || sendOrigin.cwd,
        false
      );
    }
  }

  function retainUnsavedDraftAfterAbortedSend(sendOrigin) {
    if (!sendOrigin || !sendOrigin.compKey) return;
    const latestOriginBuf = getOrCreateComposerBuffer(sendOrigin.compKey);
    if (
      !latestOriginBuf.hasLocalState ||
      latestOriginBuf.lastSavedEditVersion === latestOriginBuf.editVersion
    ) {
      return;
    }
    latestOriginBuf.pendingSave = true;
    const targetCwd = sendOrigin.draftCwd || sendOrigin.cwd || "";
    persistUnsyncedDraftToLocal(sendOrigin.compKey, sendOrigin.scopeKey, latestOriginBuf, targetCwd);
    if (latestOriginBuf.hasUnresolvedConflict) return;
    const stillBoundToOrigin =
      isComposerReadyForCurrentScope() &&
      (state.composerBoundScope || currentCompositeScopeKey()) === sendOrigin.compKey;
    if (stillBoundToOrigin) {
      if (!state.draftTimer) {
        scheduleDraftSaveForTarget(
          {
            scopeKey: sendOrigin.scopeKey,
            compKey: sendOrigin.compKey,
            cwd: targetCwd,
            isRetry: false,
          },
          420
        );
      }
    } else {
      saveDraftForScope(sendOrigin.scopeKey, sendOrigin.compKey, targetCwd, false);
    }
  }

  // ---- Native Slash (/) & Mention (@) Command Palette ----
  const PALETTE_ICONS = {
    mcp: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 2l4.5 4.5L12 11 7.5 6.5 12 2z"/><path d="M17.5 7.5L22 12l-4.5 4.5L13 12l4.5-4.5z"/><path d="M6.5 7.5L11 12l-4.5 4.5L2 12l4.5-4.5z"/><path d="M12 13l4.5 4.5L12 22l-4.5-4.5L12 13z"/></svg>',
    persistent: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18.178 8c5.096 0 5.096 8 0 8-5.095 0-7.133-8-12.739-8-4.585 0-4.585 8 0 8 5.606 0 7.644-8 12.74-8z"/></svg>',
    quota: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 12l4-2.5"/><path d="M12 7v1"/></svg>',
    init: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="9" y1="13" x2="15" y2="13"/><line x1="9" y1="17" x2="13" y2="17"/></svg>',
    project: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>',
    fast: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>',
    reasoning: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.5 2a3.5 3.5 0 0 0-3.46 3.04A3.5 3.5 0 0 0 4 8.25c0 .9.34 1.72.9 2.34A3.5 3.5 0 0 0 5.5 17a3.5 3.5 0 0 0 3.5 3.5h.5V2Z"/><path d="M14.5 2a3.5 3.5 0 0 1 3.46 3.04A3.5 3.5 0 0 1 20 8.25c0 .9-.34 1.72-.9 2.34A3.5 3.5 0 0 1 18.5 17a3.5 3.5 0 0 1-3.5 3.5h-.5V2Z"/></svg>',
    plan: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 18h6"/><path d="M10 22h4"/><path d="M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/></svg>',
    compact: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/></svg>',
    newChat: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>',
    skill: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2.5"/><line x1="8" y1="9" x2="16" y2="9"/><line x1="8" y1="13" x2="13" y2="13"/></svg>',
    upload: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>',
    target: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1.5" fill="currentColor"/></svg>',
    plugin: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 22v-5"/><path d="M9 8V2"/><path d="M15 8V2"/><path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"/></svg>',
    file: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>',
    chevronRight: '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>',
    chevronLeft: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>',
    check: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>',
  };

  function currentPaletteWorkspaceCwd() {
    const raw = state.activeThreadId
      ? (state.activeThread && state.activeThread.cwd) || ""
      : state.newThreadCwd || "";
    const clean = stripNodeHintFromPath(raw);
    if (!clean || isNoProjectCwd(clean)) return "";
    return clean;
  }

  function currentPaletteNodeId() {
    return currentTargetCodexNodeId();
  }

  function currentCatalogKey() {
    return JSON.stringify([currentGatewayKey(), currentPaletteNodeId(), currentPaletteWorkspaceCwd()]);
  }

  async function ensureCodexCatalogLoaded(force) {
    const cwd = currentPaletteWorkspaceCwd();
    const nodeId = currentPaletteNodeId();
    const cacheKey = currentCatalogKey();
    if (state.codexCatalog?.key !== cacheKey) state.codexCatalog = null;
    const now = Date.now();
    if (
      !force &&
      state.codexCatalog &&
      state.codexCatalog.key === cacheKey &&
      now - (state.codexCatalog.fetchedAt || 0) < 30000
    ) {
      return state.codexCatalog;
    }
    if (!force && state.codexCatalogInFlight?.key === cacheKey) {
      return state.codexCatalogInFlight.promise;
    }
    const qs = cwd ? "?cwd=" + encodeURIComponent(cwd) : "";
    const url = withNodeQuery("/gateway/codex/catalog" + qs, nodeId);
    const p = apiFetch(url)
      .then((data) => {
        if (state.codexCatalogInFlight?.promise !== p || currentCatalogKey() !== cacheKey ||
            !matchesTargetNode(nodeId, data)) return null;
        if (data && typeof data === "object") {
          state.codexCatalog = {
            key: cacheKey,
            fetchedAt: Date.now(),
            skills: Array.isArray(data.skills) ? data.skills : [],
            plugins: Array.isArray(data.plugins) ? data.plugins : [],
            mcpServers: Array.isArray(data.mcpServers) ? data.mcpServers : [],
            collaborationModes: Array.isArray(data.collaborationModes) ? data.collaborationModes : [],
          };
          if (state.composerPalette && state.composerPalette.open) {
            renderComposerPalette();
          }
        }
        return state.codexCatalog;
      })
      .catch(() => state.codexCatalog)
      .finally(() => {
        if (state.codexCatalogInFlight?.promise === p) {
          state.codexCatalogInFlight = null;
        }
      });
    state.codexCatalogInFlight = { key: cacheKey, promise: p };
    return p;
  }

  function parseComposerTriggerToken(rawText, cursorPos) {
    const text = String(rawText || "");
    const pos =
      typeof cursorPos === "number" && Number.isFinite(cursorPos)
        ? Math.max(0, Math.min(text.length, cursorPos))
        : text.length;
    const before = text.slice(0, pos);
    let start = pos;
    while (start > 0 && !/\s/.test(before[start - 1])) {
      start -= 1;
    }
    const token = before.slice(start);
    if (!token) return null;
    if (start > 0 && !/\s/.test(before[start - 1])) return null;
    const lead = token[0];
    if (lead === "/" || lead === "／") {
      const q = token.slice(1);
      // Do not hijack UNIX paths like `/usr/local/...`
      if (q.includes("/") || q.includes("／")) return null;
      return { mode: "slash", query: q, start, end: pos };
    }
    if (lead === "@" || lead === "＠") {
      const q = token.slice(1);
      return { mode: "mention", query: q, start, end: pos };
    }
    return null;
  }

  function paletteQueryMatches(query, fields) {
    const q = String(query || "").trim().toLowerCase();
    if (!q) return true;
    for (let i = 0; i < fields.length; i++) {
      const f = String(fields[i] || "").toLowerCase();
      if (f && f.includes(q)) return true;
    }
    return false;
  }

  function formatCurrentEffortDisplayLabel() {
    const cur = getCurrentEffortValue();
    const opts = getEffortPickerOptions();
    const matched = opts.find((o) => o && o.value === cur);
    if (matched && matched.label) return matched.label;
    if (String(cur).toLowerCase() === "persistent") return "Persistent";
    return formatEffortTriggerShortLabel(matched, cur) || cur || "高";
  }

  function buildEffortSubmenuItems() {
    const cur = getCurrentEffortValue();
    const opts = getEffortPickerOptions().slice();
    const hasPersistent = opts.some((o) => o && String(o.value || "").toLowerCase() === "persistent");
    if (!hasPersistent) {
      opts.push({
        value: "persistent",
        label: "Persistent",
        subtitle: resolveEffectiveUILang() === "en" ? "Sustained reasoning for long tasks" : "持续处理长时间运行的任务",
      });
    }
    return opts.map((opt) => ({
      id: "effort:" + opt.value,
      group: "",
      icon: String(opt.value).toLowerCase() === "persistent" ? PALETTE_ICONS.persistent : PALETTE_ICONS.reasoning,
      title: opt.label || opt.value,
      desc: opt.subtitle || "",
      active: String(opt.value) === String(cur),
      rightHtml: String(opt.value) === String(cur) ? PALETTE_ICONS.check : "",
      action: () => {
        const cleanVal = String(opt.value || "").trim();
        setEffortSelectValue(cleanVal, { allowHistoricalAppend: true });
        state.userTouchedEffort = true;
        state.preferredEffort = cleanVal;
        try {
          if (cleanVal) localStorage.setItem(LS_PREFERRED_EFFORT, cleanVal);
        } catch (_) {}
        replaceComposerTriggerToken("");
        closeComposerPalette();
        showToast(
          (resolveEffectiveUILang() === "en" ? "Reasoning effort set to: " : "已切换推理强度：") +
            (opt.label || cleanVal)
        );
      },
    }));
  }

  function togglePersistentEffortFromPalette() {
    const isEn = resolveEffectiveUILang() === "en";
    const cur = String(getCurrentEffortValue() || "").trim().toLowerCase();
    if (cur === "persistent") {
      const modelObj = findModelInfo();
      const defEff = String((modelObj && (modelObj.defaultReasoningEffort || modelObj.default_reasoning_effort)) || "high").trim() || "high";
      const nextEff = defEff.toLowerCase() === "persistent" ? "high" : defEff;
      setEffortSelectValue(nextEff, { allowHistoricalAppend: true });
      state.userTouchedEffort = true;
      state.preferredEffort = nextEff;
      try { localStorage.setItem(LS_PREFERRED_EFFORT, nextEff); } catch (_) {}
      showToast(isEn ? "Persistent mode turned off" : "已关闭 Persistent 模式");
      return;
    }
    setEffortSelectValue("persistent", { allowHistoricalAppend: true });
    state.userTouchedEffort = true;
    state.preferredEffort = "persistent";
    try { localStorage.setItem(LS_PREFERRED_EFFORT, "persistent"); } catch (_) {}
    showToast(isEn ? "Persistent mode enabled" : "已开启 Persistent 模式");
  }

  function addComposerMentionItem(entry) {
    if (!entry || !entry.name || !entry.path) return;
    if (!Array.isArray(state.composerMentions)) state.composerMentions = [];
    const key = String(entry.type || "mention") + "|" + String(entry.path || "");
    const exists = state.composerMentions.some(
      (m) => m && String(m.type || "mention") + "|" + String(m.path || "") === key
    );
    if (!exists) {
      state.composerMentions.push(entry);
      syncActiveComposerDOMToBuffer();
    }
    renderAttachmentsBar();
    syncSendingStateForCurrentScope();
  }

  async function compactActiveThreadFromPalette() {
    const isEn = resolveEffectiveUILang() === "en";
    const tid = rawThreadId(state.activeThreadId);
    if (!tid) {
      showToast(isEn ? "No active conversation to compact yet" : "当前为新建对话，尚无需压缩上下文", true);
      return;
    }
    try {
      await apiFetch(
        withNodeQuery("/gateway/codex/threads/" + encodeURIComponent(tid) + "/compact", currentPaletteNodeId()),
        { method: "POST" }
      );
      showToast(isEn ? "Context compaction started" : "已触发上下文压缩");
    } catch (err) {
      showToast((err && err.message) || (isEn ? "Failed to compact context" : "压缩上下文失败"), true);
    }
  }

  function openProjectPickerFromPalette() {
    const anchor = $("cx-composer-cwd-btn") || $("cx-active-cwd-chip");
    if (anchor && typeof openProjectSelectPopover === "function") {
      setTimeout(() => openProjectSelectPopover(anchor, "top"), 0);
    } else if (typeof openWorkspaceModal === "function") {
      openWorkspaceModal();
    }
  }

  function buildSlashPaletteItems(query) {
    const isEn = resolveEffectiveUILang() === "en";
    const cat = state.codexCatalog || {};
    const mcpList = Array.isArray(cat.mcpServers) ? cat.mcpServers : [];
    const connectedMcpCount = mcpList.filter(
      (s) => s && (String(s.status || "").toLowerCase() === "connected" || s.enabled)
    ).length;
    const isPersistent = String(getCurrentEffortValue() || "").trim().toLowerCase() === "persistent";
    const isFast = state.composerServiceTier === "fast";
    const isPlan = state.composerCollabMode === "plan";
    const effortLabel = formatCurrentEffortDisplayLabel();

    const builtins = [
      {
        id: "slash:mcp",
        group: "",
        icon: PALETTE_ICONS.mcp,
        title: "MCP",
        desc:
          mcpList.length > 0
            ? (isEn ? `Show MCP servers (${connectedMcpCount}/${mcpList.length} enabled)` : `显示 MCP 服务器状态（${connectedMcpCount}/${mcpList.length} 已启用）`)
            : (isEn ? "Show MCP server status" : "显示 MCP 服务器状态"),
        keywords: ["mcp", "server", "服务器", "工具", "extensions"],
        rightHtml: PALETTE_ICONS.chevronRight,
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          openSettingsModal("extensions");
        },
      },
      {
        id: "slash:persistent",
        group: "",
        icon: PALETTE_ICONS.persistent,
        title: isEn ? "Persistent Mode" : "Persistent 模式",
        desc: isPersistent
          ? (isEn ? "Turn off Persistent mode" : "关闭 Persistent 持久运行模式")
          : (isEn ? "Continue handling long-running tasks" : "持续处理长时间运行的任务"),
        keywords: ["persistent", "持久", "长任务", "目标", "long"],
        rightHtml: isPersistent ? `<span class="cx-pal-badge">${isEn ? "On" : "已开启"}</span>` : "",
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          togglePersistentEffortFromPalette();
        },
      },
      {
        id: "slash:usage",
        group: "",
        icon: PALETTE_ICONS.quota,
        title: isEn ? "Usage & Billing" : "使用情况和计费",
        desc: isEn ? "Open usage and quota settings" : "打开用量和账单设置",
        keywords: ["usage", "billing", "quota", "额度", "用量", "计费", "账单"],
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          openSettingsModal("quota");
        },
      },
      {
        id: "slash:init",
        group: "",
        icon: PALETTE_ICONS.init,
        title: isEn ? "Init" : "初始化",
        desc: isEn ? "Create AGENTS.md with Codex instructions" : "创建包含 Codex 指令的 AGENTS.md 文件",
        keywords: ["init", "agents", "agents.md", "初始化", "指令"],
        action: () => {
          const prompt = isEn
            ? "Inspect this repository and create or update AGENTS.md with project architecture, build/test commands, and coding conventions."
            : "请分析当前代码库的目录结构、构建与测试命令及核心开发规范，并在仓库根目录创建或更新 AGENTS.md 文件。";
          replaceComposerTriggerToken(prompt);
          closeComposerPalette();
          focusWithoutScroll($("cx-composer-input"));
        },
      },
      {
        id: "slash:work",
        group: "",
        icon: PALETTE_ICONS.project,
        title: isEn ? "Work in Project" : "在项目中使用 Work",
        desc: isEn ? "Choose a local project folder" : "为新聊天选择项目",
        keywords: ["work", "project", "cwd", "目录", "项目", "工作区"],
        rightHtml: PALETTE_ICONS.chevronRight,
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          openProjectPickerFromPalette();
        },
      },
      {
        id: "slash:fast",
        group: "",
        icon: PALETTE_ICONS.fast,
        title: isEn ? "Fast" : "快速",
        desc: isFast
          ? (isEn ? "Turn off Fast and return to standard speed" : "关闭 快速 并返回标准速度")
          : (isEn ? "Enable Fast mode for quicker responses" : "开启 快速 模式以获得更低延迟"),
        keywords: ["fast", "speed", "快速", "加速", "极速"],
        rightHtml: isFast ? `<span class="cx-pal-badge">${isEn ? "On" : "已开启"}</span>` : "",
        action: () => {
          state.composerServiceTier = isFast ? "" : "fast";
          replaceComposerTriggerToken("");
          closeComposerPalette();
          renderAttachmentsBar();
          showToast(
            state.composerServiceTier === "fast"
              ? (isEn ? "Fast mode enabled" : "已开启快速模式")
              : (isEn ? "Returned to standard speed" : "已关闭快速模式，返回标准速度")
          );
        },
      },
      {
        id: "slash:reasoning",
        group: "",
        icon: PALETTE_ICONS.reasoning,
        title: isEn ? "Reasoning" : "推理",
        desc: effortLabel,
        keywords: ["reasoning", "effort", "think", "推理", "思考", "强度"],
        hasSubMenu: "effort",
        rightHtml: PALETTE_ICONS.chevronRight,
        action: () => {
          state.composerPalette.subMenu = "effort";
          state.composerPalette.selectedIndex = 0;
          renderComposerPalette();
        },
      },
      {
        id: "slash:plan",
        group: "",
        icon: PALETTE_ICONS.plan,
        title: isEn ? "Plan Mode" : "计划",
        desc: isPlan
          ? (isEn ? "Disable Plan mode" : "关闭“计划”模式")
          : (isEn ? "Plan steps before editing" : "使用“计划”模式先规划再执行"),
        keywords: ["plan", "计划", "规划", "方案"],
        rightHtml: isPlan ? `<span class="cx-pal-badge">${isEn ? "On" : "已开启"}</span>` : "",
        action: () => {
          state.composerCollabMode = isPlan ? "" : "plan";
          replaceComposerTriggerToken("");
          closeComposerPalette();
          renderAttachmentsBar();
          showToast(
            state.composerCollabMode === "plan"
              ? (isEn ? "Plan mode enabled" : "已开启计划模式")
              : (isEn ? "Plan mode disabled" : "已关闭计划模式")
          );
        },
      },
    ];

    if (state.activeThreadId) {
      builtins.push({
        id: "slash:compact",
        group: "",
        icon: PALETTE_ICONS.compact,
        title: isEn ? "Compact" : "压缩上下文",
        desc: isEn ? "Compact conversation context window" : "压缩当前会话上下文以释放额度",
        keywords: ["compact", "compress", "压缩", "上下文"],
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          compactActiveThreadFromPalette();
        },
      });
    }

    builtins.push({
      id: "slash:new",
      group: "",
      icon: PALETTE_ICONS.newChat,
      title: isEn ? "New Chat" : "新建对话",
      desc: isEn ? "Start a fresh blank conversation" : "在当前项目开启全新空白会话",
      keywords: ["new", "chat", "thread", "新建", "对话"],
      action: () => {
        replaceComposerTriggerToken("");
        closeComposerPalette();
        const btn = $("cx-new-thread-btn");
        if (btn && typeof btn.click === "function") btn.click();
      },
    });

    const out = builtins.filter((it) =>
      paletteQueryMatches(query, [it.title, it.desc].concat(it.keywords || []))
    );

    const skills = Array.isArray(cat.skills) ? cat.skills : [];
    const matchedSkills = skills.filter((sk) =>
      sk &&
      paletteQueryMatches(query, [sk.displayName, sk.name, sk.description])
    );
    matchedSkills.slice(0, 30).forEach((sk) => {
      out.push({
        id: "slash:skill:" + sk.name + ":" + sk.path,
        group: matchedSkills.length > 0 && out.length > 0 ? (isEn ? "Skills" : "技能") : "",
        icon: PALETTE_ICONS.skill,
        title: sk.displayName || sk.name,
        desc: sk.description || "",
        action: () => {
          addComposerMentionItem({
            type: "skill",
            kind: "skill",
            name: sk.name,
            displayName: sk.displayName || sk.name,
            path: sk.path,
          });
          replaceComposerTriggerToken("");
          closeComposerPalette();
          focusWithoutScroll($("cx-composer-input"));
        },
      });
    });

    return out;
  }

  function schedulePaletteFilesSearch(query) {
    const pal = state.composerPalette;
    const cwd = currentPaletteWorkspaceCwd();
    const nodeId = currentPaletteNodeId();
    const q = String(query || "").trim();
    const qKey = JSON.stringify([currentCatalogKey(), q]);
    if (!cwd) {
      pal.filesLoading = false;
      pal.filesQueryKey = "";
      pal.filesResults = [];
      return;
    }
    if (pal.filesQueryKey === qKey && !pal.filesLoading) {
      return;
    }
    if (pal.filesTimer) {
      clearTimeout(pal.filesTimer);
      pal.filesTimer = null;
    }
    if (pal.filesQueryKey !== qKey) pal.filesResults = [];
    pal.filesQueryKey = qKey;
    pal.filesLoading = true;
    const reqSeq = (pal.filesSeq || 0) + 1;
    pal.filesSeq = reqSeq;

    const runFetch = () => {
      pal.filesTimer = null;
      const url = withNodeQuery(
        "/gateway/codex/files/search?cwd=" +
          encodeURIComponent(cwd) +
          "&q=" +
          encodeURIComponent(q) +
          "&limit=18",
        nodeId
      );
      apiFetch(url)
        .then((res) => {
          if (pal.filesSeq !== reqSeq || pal.filesQueryKey !== qKey) return;
          pal.filesLoading = false;
          pal.filesResults = res && Array.isArray(res.files) ? res.files : [];
          if (pal.open && pal.mode === "mention") {
            renderComposerPalette();
          }
        })
        .catch(() => {
          if (pal.filesSeq !== reqSeq || pal.filesQueryKey !== qKey) return;
          pal.filesLoading = false;
          pal.filesResults = [];
          if (pal.open && pal.mode === "mention") {
            renderComposerPalette();
          }
        });
    };
    pal.filesTimer = setTimeout(runFetch, q ? 110 : 10);
  }

  function buildMentionPaletteItems(query) {
    const isEn = resolveEffectiveUILang() === "en";
    const cat = state.codexCatalog || {};
    const pal = state.composerPalette;
    const isPlan = state.composerCollabMode === "plan";
    const isPersistent = String(getCurrentEffortValue() || "").trim().toLowerCase() === "persistent";
    const out = [];

    const addGroupLabel = isEn ? "Add" : "添加";
    const addActions = [
      {
        id: "mention:upload",
        group: addGroupLabel,
        icon: PALETTE_ICONS.upload,
        title: isEn ? "Files and folders" : "文件和文件夹",
        desc: "",
        keywords: ["file", "folder", "upload", "attach", "文件", "文件夹", "上传", "附件"],
        rightHtml: '<span class="cx-pal-kbd">⌘U</span>',
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          const fi = $("cx-file-input");
          if (fi && typeof fi.click === "function") fi.click();
        },
      },
      {
        id: "mention:work",
        group: addGroupLabel,
        icon: PALETTE_ICONS.project,
        title: isEn ? "Work in Project" : "在项目中使用 Work",
        desc: isEn ? "Choose a local project folder" : "为新聊天选择项目",
        keywords: ["work", "project", "项目", "目录", "工作区"],
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          openProjectPickerFromPalette();
        },
      },
      {
        id: "mention:goal",
        group: addGroupLabel,
        icon: PALETTE_ICONS.target,
        title: isEn ? "Goal" : "目标",
        desc: isEn
          ? "Use Persistent mode for long-running tasks"
          : "现在使用 Persistent 模式执行长时间运行的任务",
        keywords: ["goal", "persistent", "目标", "持久", "长任务"],
        rightHtml: isPersistent ? `<span class="cx-pal-badge">${isEn ? "On" : "已开启"}</span>` : "",
        action: () => {
          replaceComposerTriggerToken("");
          closeComposerPalette();
          togglePersistentEffortFromPalette();
        },
      },
      {
        id: "mention:plan",
        group: addGroupLabel,
        icon: PALETTE_ICONS.plan,
        title: isEn ? "Plan" : "计划",
        desc: isEn ? 'Use "Plan" mode' : "使用“计划”技能",
        keywords: ["plan", "计划", "规划"],
        rightHtml: isPlan ? `<span class="cx-pal-badge">${isEn ? "On" : "已开启"}</span>` : "",
        action: () => {
          state.composerCollabMode = isPlan ? "" : "plan";
          replaceComposerTriggerToken("");
          closeComposerPalette();
          renderAttachmentsBar();
          showToast(
            state.composerCollabMode === "plan"
              ? (isEn ? "Plan mode enabled" : "已开启计划模式")
              : (isEn ? "Plan mode disabled" : "已关闭计划模式")
          );
        },
      },
    ];
    addActions.forEach((it) => {
      if (paletteQueryMatches(query, [it.title, it.desc].concat(it.keywords || []))) {
        out.push(it);
      }
    });

    // Workspace files & directories (live fuzzy search)
    const files = Array.isArray(pal.filesResults) ? pal.filesResults : [];
    const filesGroupLabel = isEn ? "Workspace Files" : "工作区文件";
    files.forEach((f) => {
      if (!f || !f.path) return;
      const isDir = String(f.matchType || "").toLowerCase() === "directory";
      const rel = f.relPath || f.fileName || f.path;
      out.push({
        id: "mention:file:" + f.path,
        group: filesGroupLabel,
        icon: isDir ? PALETTE_ICONS.project : PALETTE_ICONS.file,
        title: f.fileName || rel,
        desc: rel !== f.fileName ? rel : "",
        action: () => {
          addComposerMentionItem({
            type: "mention",
            kind: isDir ? "directory" : "file",
            name: f.fileName || rel,
            displayName: rel,
            relPath: rel,
            path: f.path,
          });
          replaceComposerTriggerToken("@" + rel + " ");
          closeComposerPalette();
          focusWithoutScroll($("cx-composer-input"));
        },
      });
    });

    // Installed Plugins
    const plugins = Array.isArray(cat.plugins) ? cat.plugins : [];
    const pluginGroupLabel = isEn ? "Plugins" : "插件";
    plugins
      .filter((pl) => pl && paletteQueryMatches(query, [pl.displayName, pl.name, pl.id, pl.description]))
      .slice(0, 20)
      .forEach((pl) => {
        out.push({
          id: "mention:plugin:" + pl.id,
          group: pluginGroupLabel,
          icon: PALETTE_ICONS.plugin,
          title: pl.displayName || pl.name || pl.id,
          desc: pl.description || (pl.marketplace ? pl.marketplace : ""),
          action: () => {
            addComposerMentionItem({
              type: "mention",
              kind: "plugin",
              id: pl.id,
              name: pl.name || pl.id,
              displayName: pl.displayName || pl.name || pl.id,
              path: "plugin://" + pl.id,
            });
            replaceComposerTriggerToken("");
            closeComposerPalette();
            focusWithoutScroll($("cx-composer-input"));
          },
        });
      });

    // Skills
    const skills = Array.isArray(cat.skills) ? cat.skills : [];
    const skillGroupLabel = isEn ? "Skills" : "技能";
    skills
      .filter((sk) => sk && paletteQueryMatches(query, [sk.displayName, sk.name, sk.description]))
      .slice(0, 20)
      .forEach((sk) => {
        out.push({
          id: "mention:skill:" + sk.name + ":" + sk.path,
          group: skillGroupLabel,
          icon: PALETTE_ICONS.skill,
          title: sk.displayName || sk.name,
          desc: sk.description || "",
          action: () => {
            addComposerMentionItem({
              type: "skill",
              kind: "skill",
              name: sk.name,
              displayName: sk.displayName || sk.name,
              path: sk.path,
            });
            replaceComposerTriggerToken("");
            closeComposerPalette();
            focusWithoutScroll($("cx-composer-input"));
          },
        });
      });

    return out;
  }

  function replaceComposerTriggerToken(replacement) {
    const ta = $("cx-composer-input");
    const pal = state.composerPalette;
    if (!ta || pal.triggerStart < 0 || pal.triggerEnd < pal.triggerStart) return;
    const val = String(ta.value || "");
    const before = val.slice(0, pal.triggerStart);
    const after = val.slice(pal.triggerEnd);
    const rep = String(replacement == null ? "" : replacement);
    const nextVal = before + rep + after;
    const nextCaret = before.length + rep.length;
    ta.value = nextVal;
    if (typeof ta.setSelectionRange === "function") {
      try {
        ta.setSelectionRange(nextCaret, nextCaret);
      } catch (_) {}
    } else {
      ta.selectionStart = nextCaret;
      ta.selectionEnd = nextCaret;
    }
    syncActiveComposerDOMToBuffer();
    autoResizeTextarea();
    syncSendingStateForCurrentScope();
    scheduleDraftSave();
  }

  function closeComposerPalette() {
    const pal = state.composerPalette;
    if (!pal) return;
    if (pal.filesTimer) {
      clearTimeout(pal.filesTimer);
      pal.filesTimer = null;
    }
    pal.filesSeq = (pal.filesSeq || 0) + 1;
    pal.filesQueryKey = "";
    pal.filesLoading = false;
    pal.filesResults = [];
    pal.open = false;
    pal.mode = "";
    pal.subMenu = "";
    pal.query = "";
    pal.triggerStart = -1;
    pal.triggerEnd = -1;
    pal.items = [];
    pal.selectedIndex = 0;
    const el = $("cx-composer-palette");
    if (el) {
      el.classList.add("hidden");
      clearElementChildren(el);
    }
  }

  function renderComposerPalette() {
    const pal = state.composerPalette;
    const el = $("cx-composer-palette");
    if (!el || !pal || !pal.open) {
      if (el) el.classList.add("hidden");
      return;
    }

    let items = [];
    if (pal.subMenu === "effort") {
      items = buildEffortSubmenuItems();
    } else if (pal.mode === "slash") {
      items = buildSlashPaletteItems(pal.query);
    } else if (pal.mode === "mention") {
      items = buildMentionPaletteItems(pal.query);
    }
    pal.items = items;
    if (items.length === 0) {
      pal.selectedIndex = 0;
    } else if (pal.selectedIndex < 0) {
      pal.selectedIndex = 0;
    } else if (pal.selectedIndex >= items.length) {
      pal.selectedIndex = items.length - 1;
    }

    clearElementChildren(el);
    el.classList.remove("hidden");
    el.setAttribute("data-palette-mode", pal.subMenu ? pal.mode + ":" + pal.subMenu : pal.mode);

    if (pal.subMenu === "effort") {
      const hdr = document.createElement("div");
      hdr.className = "cx-pal-header";
      const backBtn = document.createElement("button");
      backBtn.type = "button";
      backBtn.className = "cx-pal-back-btn";
      backBtn.innerHTML =
        PALETTE_ICONS.chevronLeft +
        "<span>" +
        (resolveEffectiveUILang() === "en" ? "Reasoning Effort" : "推理强度") +
        "</span>";
      backBtn.addEventListener("mousedown", (ev) => {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      });
      backBtn.addEventListener("click", (ev) => {
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        pal.subMenu = "";
        pal.selectedIndex = 0;
        renderComposerPalette();
      });
      hdr.appendChild(backBtn);
      el.appendChild(hdr);
    }

    if (items.length === 0) {
      const empty = document.createElement("div");
      empty.className = "cx-pal-empty";
      empty.textContent = pal.filesLoading
        ? (resolveEffectiveUILang() === "en" ? "Searching workspace files…" : "正在检索工作区文件…")
        : (resolveEffectiveUILang() === "en" ? "No matching commands or items" : "未找到匹配的命令或项目");
      el.appendChild(empty);
      return;
    }

    let lastGroup = "";
    items.forEach((item, idx) => {
      if (item.group && item.group !== lastGroup) {
        lastGroup = item.group;
        const grp = document.createElement("div");
        grp.className = "cx-pal-group";
        grp.textContent = item.group;
        el.appendChild(grp);
      }
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className =
        "cx-pal-item" +
        (idx === pal.selectedIndex ? " is-selected" : "") +
        (item.active ? " is-active" : "");
      btn.setAttribute("role", "option");
      btn.setAttribute("aria-selected", String(idx === pal.selectedIndex));
      btn.setAttribute("data-palette-id", item.id);

      const left = document.createElement("span");
      left.className = "cx-pal-item-left";
      const iconWrap = document.createElement("span");
      iconWrap.className = "cx-pal-icon";
      iconWrap.innerHTML = item.icon || "";
      const txtWrap = document.createElement("span");
      txtWrap.className = "cx-pal-text";
      const titleEl = document.createElement("span");
      titleEl.className = "cx-pal-title";
      titleEl.textContent = item.title || "";
      txtWrap.appendChild(titleEl);
      if (item.desc) {
        const descEl = document.createElement("span");
        descEl.className = "cx-pal-desc";
        descEl.textContent = item.desc;
        txtWrap.appendChild(descEl);
      }
      left.append(iconWrap, txtWrap);
      btn.appendChild(left);

      if (item.rightHtml) {
        const right = document.createElement("span");
        right.className = "cx-pal-right";
        right.innerHTML = item.rightHtml;
        btn.appendChild(right);
      }

      btn.addEventListener("mouseenter", () => {
        if (pal.selectedIndex === idx) return;
        pal.selectedIndex = idx;
        updateComposerPaletteSelectionDOM();
      });
      btn.addEventListener("mousedown", (ev) => {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      });
      btn.addEventListener("click", (ev) => {
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        pal.selectedIndex = idx;
        executeComposerPaletteItem(idx);
      });
      el.appendChild(btn);
    });
  }

  function updateComposerPaletteSelectionDOM() {
    const pal = state.composerPalette;
    const el = $("cx-composer-palette");
    if (!el || !pal || !pal.open) return;
    const rows = el.querySelectorAll ? Array.from(el.querySelectorAll(".cx-pal-item")) : [];
    rows.forEach((row, i) => {
      const sel = i === pal.selectedIndex;
      if (row.classList) row.classList.toggle("is-selected", sel);
      if (row.setAttribute) row.setAttribute("aria-selected", String(sel));
      if (sel && typeof row.offsetTop === "number" && typeof el.clientHeight === "number" && el.clientHeight > 0) {
        const top = row.offsetTop;
        const bottom = top + (Number(row.offsetHeight) || 36);
        if (top < el.scrollTop) {
          el.scrollTop = top;
        } else if (bottom > el.scrollTop + el.clientHeight) {
          el.scrollTop = bottom - el.clientHeight;
        }
      }
    });
  }

  function executeComposerPaletteItem(index) {
    const pal = state.composerPalette;
    if (!pal || !pal.open) return;
    const idx = typeof index === "number" ? index : pal.selectedIndex;
    const item = pal.items && pal.items[idx];
    if (!item || typeof item.action !== "function") return;
    item.action();
  }

  function syncComposerPaletteFromInput() {
    const ta = $("cx-composer-input");
    if (!ta || !isComposerReadyForCurrentScope()) {
      closeComposerPalette();
      return;
    }
    const val = String(ta.value || "");
    const caret = typeof ta.selectionStart === "number" ? ta.selectionStart : val.length;
    const match = parseComposerTriggerToken(val, caret);
    if (!match) {
      if (state.composerPalette.open) closeComposerPalette();
      return;
    }
    const pal = state.composerPalette;
    const modeChanged = !pal.open || pal.mode !== match.mode;
    const queryChanged = pal.query !== match.query;
    pal.open = true;
    pal.mode = match.mode;
    if (modeChanged || queryChanged) {
      pal.subMenu = "";
      pal.selectedIndex = 0;
    }
    pal.query = match.query;
    pal.triggerStart = match.start;
    pal.triggerEnd = match.end;

    ensureCodexCatalogLoaded(false);
    if (match.mode === "mention") {
      schedulePaletteFilesSearch(match.query);
    }
    renderComposerPalette();
  }

  function handleComposerPaletteKeydown(e) {
    const pal = state.composerPalette;
    if (!e || !pal || !pal.open || e.isComposing) return false;
    const key = e.key;
    if (key === "ArrowDown") {
      if (typeof e.preventDefault === "function") e.preventDefault();
      if (pal.items.length > 0) {
        pal.selectedIndex = (pal.selectedIndex + 1) % pal.items.length;
        updateComposerPaletteSelectionDOM();
      }
      return true;
    }
    if (key === "ArrowUp") {
      if (typeof e.preventDefault === "function") e.preventDefault();
      if (pal.items.length > 0) {
        pal.selectedIndex = (pal.selectedIndex - 1 + pal.items.length) % pal.items.length;
        updateComposerPaletteSelectionDOM();
      }
      return true;
    }
    if (key === "ArrowRight") {
      const cur = pal.items && pal.items[pal.selectedIndex];
      if (cur && cur.hasSubMenu) {
        if (typeof e.preventDefault === "function") e.preventDefault();
        pal.subMenu = cur.hasSubMenu;
        pal.selectedIndex = 0;
        renderComposerPalette();
        return true;
      }
      return false;
    }
    if (key === "ArrowLeft" && pal.subMenu) {
      if (typeof e.preventDefault === "function") e.preventDefault();
      pal.subMenu = "";
      pal.selectedIndex = 0;
      renderComposerPalette();
      return true;
    }
    if (key === "Escape") {
      if (typeof e.preventDefault === "function") e.preventDefault();
      if (pal.subMenu) {
        pal.subMenu = "";
        pal.selectedIndex = 0;
        renderComposerPalette();
      } else {
        closeComposerPalette();
      }
      return true;
    }
    if (key === "Enter" || key === "Tab") {
      if (pal.items.length > 0) {
        if (typeof e.preventDefault === "function") e.preventDefault();
        if (typeof e.stopPropagation === "function") e.stopPropagation();
        executeComposerPaletteItem(pal.selectedIndex);
        return true;
      }
      if (key === "Tab") {
        if (typeof e.preventDefault === "function") e.preventDefault();
        return true;
      }
    }
    return false;
  }

  // ---- Composer Send (`turns`, `threads`, and `steer` with HTTP 409 input preservation!) ----
  function buildTurnInputs(rawPrompt, attachments, mentions) {
    const inputs = [];
    const fileLines = [];
    const imagePaths = [];

    (attachments || []).forEach((att) => {
      const p = (att.gatewayPath || "").trim();
      if (!p) return;
      const isImg =
        att.kind === "image" || String(att.mimeType || "").toLowerCase().startsWith("image/");
      if (isImg) {
        inputs.push({ type: "localImage", path: p });
        imagePaths.push(p);
      } else {
        fileLines.push(att.line || "- " + p + " (" + (att.filename || "file") + ")");
      }
    });

    (mentions || []).forEach((m) => {
      if (!m) return;
      const name = String(m.name || "").trim();
      const path = String(m.path || "").trim();
      if (!name || !path) return;
      if (m.type === "skill") {
        inputs.push({ type: "skill", name, path });
      } else if (m.type === "mention") {
        inputs.push({ type: "mention", name, path });
      }
    });

    let combinedText = String(rawPrompt || "").trim();
    if (fileLines.length > 0) {
      const block = "参考附件（已上传至宿主机，可直接读取）：\n" + fileLines.join("\n");
      combinedText = combinedText ? combinedText + "\n\n" + block : block;
    }
    if (combinedText) {
      inputs.unshift({ type: "text", text: combinedText });
    }
    return { combinedText, inputs, imagePaths };
  }

  function buildCollaborationModePayload(model, effort) {
    if (state.composerCollabMode !== "plan") return undefined;
    const presets = (state.codexCatalog?.key === currentCatalogKey() && Array.isArray(state.codexCatalog.collaborationModes))
      ? state.codexCatalog.collaborationModes
      : [];
    const planPreset = presets.find((p) => p && String(p.mode || "").toLowerCase() === "plan");
    const effectiveModel = String(model || (planPreset && planPreset.model) || "").trim();
    if (!effectiveModel) return undefined;
    return {
      mode: "plan",
      settings: {
        model: effectiveModel,
        reasoning_effort: String(effort || (planPreset && planPreset.reasoningEffort) || "").trim() || null,
        developer_instructions: null,
      },
    };
  }

  function turnReceiptMatches(res, tid, nodeId, submissionId) {
    if (!res || res.ok === false || res.error || String(res.outcome || "").toLowerCase() === "unknown" ||
        res.code === "turn_start_outcome_unknown" || !res.turn || typeof res.turn.id !== "string" ||
        !res.turn.id.trim() || !tid) return false;
    const userItems = Array.isArray(res.turn.items)
      ? res.turn.items.filter(it => it && (it.type === "userMessage" || it.type === "user_message")) : [];
    return [res, res.turn, ...userItems].every(part =>
      (!part.threadId || rawThreadId(part.threadId) === tid) &&
      (!part.nodeId || part.nodeId === (nodeId || "local")) &&
      [part.clientSubmissionId, part.submissionId, part.clientUserMessageId].every(id => !id || id === submissionId)
    ) && (!res.thread || (rawThreadId(res.thread.id) === tid &&
      (!res.thread.nodeId || res.thread.nodeId === (nodeId || "local"))));
  }

  const voiceState = {
    active: false,
    recognition: null,
    prefix: "",
    suffix: "",
    finalText: "",
    interimText: "",
    hadSpeech: false,
    stopping: false,
  };

  function resolveVoiceRecognitionLang() {
    const raw = String(state.uiLanguage || "auto").trim();
    if (raw === "zh") return "zh-CN";
    if (raw === "zh-Hant") return "zh-TW";
    if (raw === "en") return "en-US";
    if (raw === "ja") return "ja-JP";
    if (raw === "tr") return "tr-TR";
    try {
      const navLang = typeof navigator !== "undefined" && navigator && navigator.language ? String(navigator.language).trim() : "";
      if (navLang) return navLang;
    } catch (_) {}
    return "zh-CN";
  }

  function syncVoiceButtonUI() {
    const btn = $("cx-voice-btn");
    if (!btn) return;
    const recording = Boolean(voiceState.active);
    const tip = recording ? uiText("voiceInputStop") : uiText("voiceInputStart");
    if (btn.setAttribute) {
      btn.setAttribute("data-voice-state", recording ? "recording" : "idle");
      btn.setAttribute("aria-pressed", recording ? "true" : "false");
      btn.setAttribute("aria-label", tip);
    }
    setTip(btn, tip);
  }

  function applyVoiceTranscriptToComposer() {
    const ta = $("cx-composer-input");
    if (!ta) return;
    const spoken = String((voiceState.finalText || "") + (voiceState.interimText || ""));
    const prefix = String(voiceState.prefix || "");
    const suffix = String(voiceState.suffix || "");
    const sepBefore = prefix && spoken && !/[\s\n]$/.test(prefix) && /^[A-Za-z0-9]/.test(spoken) ? " " : "";
    const nextVal = prefix + sepBefore + spoken + suffix;
    const caretPos = (prefix + sepBefore + spoken).length;
    ta.value = nextVal;
    if (typeof ta.dispatchEvent === "function") {
      ta.dispatchEvent(typeof Event === "function" ? new Event("input", { bubbles: true }) : { type: "input", bubbles: true });
    }
    if (typeof ta.setSelectionRange === "function") {
      try { ta.setSelectionRange(caretPos, caretPos); } catch (_) {}
    }
  }

  function stopVoiceInput(opts) {
    const rec = voiceState.recognition;
    const wasActive = voiceState.active;
    voiceState.active = false;
    voiceState.stopping = true;
    voiceState.recognition = null;
    if (rec) {
      try {
        if (opts && opts.abort && typeof rec.abort === "function") rec.abort();
        else if (typeof rec.stop === "function") rec.stop();
      } catch (_) {}
    }
    if (wasActive && voiceState.interimText) {
      voiceState.finalText = (voiceState.finalText || "") + voiceState.interimText;
      voiceState.interimText = "";
      applyVoiceTranscriptToComposer();
    }
    voiceState.interimText = "";
    voiceState.stopping = false;
    syncVoiceButtonUI();
    return wasActive;
  }

  function toggleVoiceInput() {
    const isEn = resolveEffectiveUILang() === "en";
    if (voiceState.active) {
      stopVoiceInput();
      return false;
    }
    const Ctor =
      typeof window !== "undefined" && window
        ? window.SpeechRecognition || window.webkitSpeechRecognition
        : null;
    if (typeof Ctor !== "function") {
      showToast(
        isEn
          ? "Voice input is unavailable in this browser context (requires SpeechRecognition over HTTPS or localhost)"
          : "当前浏览器环境不支持语音输入（需在 HTTPS 或本机环境下使用支持语音识别的浏览器）",
        true
      );
      return false;
    }
    const ta = $("cx-composer-input");
    if (!ta || ta.disabled) {
      showToast(isEn ? "Composer is not ready yet" : "输入框尚未就绪", true);
      return false;
    }
    if (state.mainMaximized && !state.mainComposerExpanded && typeof setMainComposerExpanded === "function") {
      setMainComposerExpanded(true, { focusInput: false });
    }
    const curVal = String(ta.value || "");
    const selStart = typeof ta.selectionStart === "number" ? Math.max(0, Math.min(curVal.length, ta.selectionStart)) : curVal.length;
    const selEnd = typeof ta.selectionEnd === "number" ? Math.max(selStart, Math.min(curVal.length, ta.selectionEnd)) : selStart;
    voiceState.prefix = curVal.slice(0, selStart);
    voiceState.suffix = curVal.slice(selEnd);
    voiceState.finalText = "";
    voiceState.interimText = "";
    voiceState.hadSpeech = false;
    voiceState.stopping = false;

    let rec;
    try {
      rec = new Ctor();
    } catch (_) {
      showToast(isEn ? "Failed to initialize voice input" : "无法初始化语音输入引擎", true);
      return false;
    }
    rec.lang = resolveVoiceRecognitionLang();
    rec.continuous = true;
    rec.interimResults = true;
    rec.maxAlternatives = 1;

    rec.onresult = (ev) => {
      if (voiceState.recognition !== rec || !voiceState.active) return;
      const results = ev && ev.results ? ev.results : [];
      let fin = "";
      let intr = "";
      for (let i = 0; i < results.length; i++) {
        const res = results[i];
        const alt = res && res[0] ? String(res[0].transcript || "") : "";
        if (!alt) continue;
        if (res.isFinal) fin += alt;
        else intr += alt;
      }
      voiceState.finalText = fin;
      voiceState.interimText = intr;
      if (fin || intr) voiceState.hadSpeech = true;
      applyVoiceTranscriptToComposer();
    };

    rec.onerror = (ev) => {
      if (voiceState.recognition !== rec) return;
      const code = String((ev && ev.error) || "").trim().toLowerCase();
      voiceState.active = false;
      voiceState.recognition = null;
      syncVoiceButtonUI();
      if (code === "aborted" || voiceState.stopping) return;
      if (code === "not-allowed" || code === "service-not-allowed") {
        showToast(
          isEn
            ? "Microphone permission denied. Please allow microphone access in browser settings."
            : "麦克风权限被拒绝，请在浏览器设置中允许访问麦克风",
          true
        );
      } else if (code === "audio-capture") {
        showToast(isEn ? "No microphone device detected" : "未检测到可用麦克风设备", true);
      } else if (code === "no-speech") {
        showToast(isEn ? "No speech detected" : "未检测到语音输入", true);
      } else {
        showToast(
          (isEn ? "Voice input error: " : "语音识别出错：") + (code || (isEn ? "unknown" : "未知错误")),
          true
        );
      }
    };

    rec.onend = () => {
      if (voiceState.recognition !== rec) return;
      voiceState.active = false;
      voiceState.recognition = null;
      if (voiceState.interimText) {
        voiceState.finalText = (voiceState.finalText || "") + voiceState.interimText;
        voiceState.interimText = "";
        applyVoiceTranscriptToComposer();
      }
      syncVoiceButtonUI();
    };

    voiceState.recognition = rec;
    voiceState.active = true;
    syncVoiceButtonUI();
    try {
      rec.start();
    } catch (_) {
      voiceState.active = false;
      voiceState.recognition = null;
      syncVoiceButtonUI();
      showToast(isEn ? "Unable to start microphone recording" : "无法启动麦克风录音", true);
      return false;
    }
    focusWithoutScroll(ta);
    return true;
  }

  async function handleSendComposer() {
    if (voiceState.active) {
      stopVoiceInput();
    }
    if (!canSubmitComposerForCurrentScope()) return;
    syncSettingsOwner();
    ensureDraftClientIdentity();
    const originScopeKey = currentDraftScopeKey();
    const originCompKey = state.composerBoundScope || currentCompositeScopeKey();
    if (state.sendingScopes.has(originCompKey)) return;

    const originBuf = syncActiveComposerDOMToBuffer() || getOrCreateComposerBuffer(originCompKey);
    const textarea = $("cx-composer-input");
    const rawText = textarea ? (textarea.value || "") : (originBuf.text || "");
    const originAttachments = cloneAttachmentArray(state.attachments);
    const originMentions = Array.isArray(state.composerMentions)
      ? state.composerMentions.map((m) => Object.assign({}, m))
      : [];
    const built = buildTurnInputs(rawText, originAttachments, originMentions);
    if (built.inputs.length === 0) return;

    const targetThreadNode = state.activeThreadId
      ? String(state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || "").trim()
      : String(state.newThreadNodeId || "").trim();
    if (!state.activeThreadId) {
      const cleanNewCwd = stripNodeHintFromPath(state.newThreadCwd || "");
      const effectiveNewNode = String(targetThreadNode || state.activeNodeId || "").trim();
      if (
        !cleanNewCwd ||
        (state.newThreadCwdNodeId && effectiveNewNode && state.newThreadCwdNodeId !== effectiveNewNode)
      ) {
        openWorkspaceModal();
        showToast("请先选择当前目标设备下的工作区目录", true);
        return;
      }
    }
    const expectedAttNode = String(targetThreadNode || currentNodeKey() || "local").trim() || "local";
    const requireExplicitAttNode = Boolean(
      state.hasMultiNode || (expectedAttNode && expectedAttNode !== "local")
    );
    const mismatchedAtt = originAttachments.find((att) => {
      const attNode = String((att && att.nodeId) || "").trim();
      if (!attNode) return requireExplicitAttNode;
      return attNode !== expectedAttNode;
    });
    if (mismatchedAtt) {
      showToast("附件归属节点与当前目标设备不一致，请移除后重新上传", true);
      return;
    }
    if (isMobileViewport() && state.mobileView !== "chat") {
      setMobileView("chat");
    }

    const frozenBaseRev = Number(originBuf.syncedRev || 0);
    const frozenOriginWriterId = String(
      (frozenBaseRev > 0 ? originBuf.confirmedWriterId : "") || state.writerId || ""
    ).trim();
    const sendOrigin = {
      gen: state.switchGeneration,
      nodeKey: currentNodeKey(),
      threadNodeId: targetThreadNode,
      threadId: state.activeThreadId ? rawThreadId(state.activeThreadId) : "",
      scopeKey: originScopeKey,
      compKey: originCompKey,
      editVersion: originBuf.editVersion,
      originBaseRev: frozenBaseRev,
      originWriterId: frozenOriginWriterId,
      cwd: stripNodeHintFromPath(state.newThreadCwd || ""),
      draftCwd: stripNodeHintFromPath(
        state.newThreadCwd || (state.activeThread && state.activeThread.cwd) || ""
      ),
      ...draftContext(originBuf),
      sentText: rawText,
      sentAttachments: cloneAttachmentArray(originAttachments),
    };

    if (
      state.draftTimer &&
      state.draftTimerTarget &&
      state.draftTimerTarget.compKey === originCompKey &&
      !state.draftTimerTarget.isRetry
    ) {
      clearTimeout(state.draftTimer);
      state.draftTimer = null;
      state.draftTimerTarget = null;
    }

    const model = $("cx-model-select").value || "";
    const effort = $("cx-effort-select").value || "high";
    const sandbox = normalizeSandboxModeValue($("cx-sandbox-select").value || "workspace-write");
    const approvalPolicy = resolveEffectiveApprovalPolicyForSandbox(sandbox);
    const serviceTier = String(state.composerServiceTier || "").trim();
    const collaborationMode = buildCollaborationModePayload(model, effort);

    const td = state.activeThread;
    const activeTurnId = td && td.activeTurnId ? String(td.activeTurnId).trim() : "";
    const prevTurnIdsBeforeSend = new Set(
      ((td && Array.isArray(td.turns) ? td.turns : []) || []).map((t) => t && t.id).filter(Boolean)
    );
    state.submissionSeq = (state.submissionSeq || 0) + 1;
    const clientSubmissionId = "cxs-" + state.writerId + "-" + state.submissionSeq;
    persistPendingSubmissionToLocal({
      submissionId: clientSubmissionId,
      gw: currentGatewayKey(),
      nodeKey: sendOrigin.nodeKey,
      threadNodeId: sendOrigin.threadNodeId,
      threadId: sendOrigin.threadId,
      scopeKey: originScopeKey,
      compKey: originCompKey,
      cwd: sendOrigin.draftCwd || sendOrigin.cwd || "",
      text: rawText,
      ...draftContext(sendOrigin),
      attachments: originAttachments,
      removedAttachmentIds: originBuf.removedAttachmentIds.slice(),
      status: "in_flight",
    });

    state.sendingScopes.add(originCompKey);
    syncSendingStateForCurrentScope();

    try {
      // Branch 1: In-flight steering (`turn/steer`)
      if (sendOrigin.threadId && activeTurnId) {
        try {
          const steer = await apiFetch(
            withNodeQuery(
              "/gateway/codex/threads/" + encodeURIComponent(sendOrigin.threadId) + "/steer",
              sendOrigin.threadNodeId
            ),
            {
              method: "POST",
              body: {
                expectedTurnId: activeTurnId,
                input: built.inputs,
                clientUserMessageId: clientSubmissionId,
              },
            }
          );
          if (!steer || steer.ok !== true || steer.error || steer.outcome === "unknown" ||
              (steer.turnId && steer.turnId !== activeTurnId) ||
              (steer.threadId && rawThreadId(steer.threadId) !== sendOrigin.threadId) ||
              (steer.nodeId && steer.nodeId !== sendOrigin.nodeKey)) {
            throw new Error("中途引导结果未确认，请先查看当前会话");
          }
          removePendingSubmissionFromLocal(clientSubmissionId);
          await clearSentOriginComposerAndDraft(sendOrigin);
          showToast("已注入中途引导指令");
          return;
        } catch (err) {
          // CRITICAL 409 CONTRACT: Never clear user text when previous turn just completed!
          if (err.status === 409 || err.code === "turn_already_completed") {
            updatePendingSubmissionStatusInLocal(clientSubmissionId, "failed");
            retainUnsavedDraftAfterAbortedSend(sendOrigin);
            if (
              currentNodeKey() === sendOrigin.nodeKey &&
              rawThreadId(state.activeThreadId) === sendOrigin.threadId
            ) {
              if (state.activeThread) {
                state.activeThread.activeTurnId = "";
                state.activeThread.isRunning = false;
              }
              renderActiveThreadHeader();
              syncComposerModePlaceholder();
              syncSendingStateForCurrentScope();
              loadThreadDetail(sendOrigin.threadId, false, undefined, sendOrigin.threadNodeId);
            }
            showToast("上一轮任务刚刚结束，已保留您输入的内容，再次点击即可作为新一轮发送");
            return;
          }
          throw err;
        }
      }

      // Branch 2: Start new thread (`POST /gateway/codex/threads`)
      if (!sendOrigin.threadId) {
        const matchesOrigin = reply => {
          const thread = reply && reply.thread;
          return !!(thread && typeof thread.id === "string" && rawThreadId(thread.id) &&
            (!reply.threadId || rawThreadId(reply.threadId) === rawThreadId(thread.id)) &&
            (!reply.turn?.threadId || rawThreadId(reply.turn.threadId) === rawThreadId(thread.id)) &&
            [reply.nodeId, thread.nodeId, reply.turn?.nodeId].every(n => !n ||
              String(n).trim() === sendOrigin.nodeKey));
        };
        const preserveNewThreadDraftOnPartial = async (partialId, partialNode) => {
          if (!partialId) return;
          if (partialNode) recordThreadNode(partialId, partialNode);
          const ownerNode = partialNode || sendOrigin.nodeKey;
          const targetScopeKey = isMultiNodeDraftPartitionActive()
            ? "cx1:" + ownerNode + ":conv:cx_" + partialId
            : "conv:cx_" + partialId;
          const targetCompKey = makeCompositeScopeKey(
            "conv:cx_" + partialId,
            ownerNode
          );
          const partialBuf = getOrCreateComposerBuffer(targetCompKey);
          if (!partialBuf.hasLocalState) {
            Object.assign(partialBuf, draftContext(sendOrigin));
            partialBuf.text = rawText;
            partialBuf.attachments = cloneAttachmentArray(originAttachments);
            partialBuf.editVersion += 1;
            partialBuf.hasLocalState = Boolean(rawText || originAttachments.length > 0 || hasDraftContext(partialBuf));
            partialBuf.pendingSave = partialBuf.hasLocalState;
            persistUnsyncedDraftToLocal(targetCompKey, targetScopeKey, partialBuf, sendOrigin.cwd || "");
          }
          await refreshThreadsList(false);
          const stillOnOriginNewScope =
            state.switchGeneration === sendOrigin.gen &&
            currentNodeKey() === sendOrigin.nodeKey &&
            !state.activeThreadId &&
            currentCompositeScopeKey() === sendOrigin.compKey;
          if (stillOnOriginNewScope) {
            await selectThread(partialId, true, partialNode);
          }
        };
        let res;
        const effectivePostNode = String(
          sendOrigin.threadNodeId || (state.hasMultiNode ? sendOrigin.nodeKey || "local" : "")
        ).trim();
        try {
          const newThreadBody = {
            cwd: sendOrigin.cwd,
            model,
            effort,
            sandbox,
            approvalPolicy,
            input: built.inputs,
            clientSubmissionId,
          };
          if (serviceTier) newThreadBody.serviceTier = serviceTier;
          if (collaborationMode) newThreadBody.collaborationMode = collaborationMode;
          res = await apiFetch(withNodeQuery("/gateway/codex/threads", effectivePostNode), {
            method: "POST",
            body: newThreadBody,
          });
        } catch (err) {
          const partialId = err && err.data && err.data.thread && rawThreadId(err.data.thread.id);
          if (partialId && matchesOrigin(err.data)) {
            const partialNode = String(
              (err.data.thread && err.data.thread.nodeId) || sendOrigin.threadNodeId || ""
            ).trim();
            await preserveNewThreadDraftOnPartial(partialId, partialNode);
          }
          throw err;
        }
        const createdId = res && res.thread && rawThreadId(res.thread.id);
        const createdNodeId = String(
          (res && res.thread && res.thread.nodeId) || sendOrigin.threadNodeId || ""
        ).trim();
        const isUnconfirmedNewThreadTurn = !matchesOrigin(res) ||
          !turnReceiptMatches(res, createdId, createdNodeId, clientSubmissionId);
        if (isUnconfirmedNewThreadTurn) {
          updatePendingSubmissionStatusInLocal(clientSubmissionId, "unknown");
          retainUnsavedDraftAfterAbortedSend(sendOrigin);
          if (matchesOrigin(res)) await preserveNewThreadDraftOnPartial(createdId, createdNodeId);
          showToast("首条消息发送结果未确认，已保留当前草稿", true);
          return;
        }
        removePendingSubmissionFromLocal(clientSubmissionId);
        if (createdId) {
          if (createdNodeId) {
            recordThreadNode(createdId, createdNodeId);
          }
          await clearSentOriginComposerAndDraft(sendOrigin);
          await refreshThreadsList(false);
          const stillOnOriginNewScope =
            state.switchGeneration === sendOrigin.gen &&
            currentNodeKey() === sendOrigin.nodeKey &&
            !state.activeThreadId &&
            currentCompositeScopeKey() === sendOrigin.compKey;
          if (stillOnOriginNewScope) {
            await selectThread(createdId, true, createdNodeId);
          }
        }
        return;
      }

      // Branch 3: Idle turn on existing thread (`POST /gateway/codex/threads/{id}/turns`)
      let turnRes;
      try {
        const turnBody = {
          input: built.inputs,
          model,
          effort,
          sandbox,
          approvalPolicy,
          clientSubmissionId,
        };
        if (serviceTier) turnBody.serviceTier = serviceTier;
        if (collaborationMode) turnBody.collaborationMode = collaborationMode;
        turnRes = await apiFetch(
          withNodeQuery(
            "/gateway/codex/threads/" + encodeURIComponent(sendOrigin.threadId) + "/turns",
            sendOrigin.threadNodeId
          ),
          {
            method: "POST",
            body: turnBody,
          }
        );
        const unconfirmedOutcome = !turnReceiptMatches(turnRes, sendOrigin.threadId, sendOrigin.threadNodeId, clientSubmissionId) ||
          prevTurnIdsBeforeSend.has(String(turnRes.turn.id).trim());
        if (unconfirmedOutcome) {
          const unknownErr = new Error(
            (turnRes && (turnRes.message || turnRes.error)) || "turn_start_outcome_unknown"
          );
          unknownErr.code = "turn_start_outcome_unknown";
          unknownErr.data = turnRes;
          throw unknownErr;
        }
      } catch (turnErr) {
        const errData = (turnErr && turnErr.data) || {};
        const errCode = String(
          (turnErr && turnErr.code) || errData.code || errData.error || ""
        ).trim();
        const errOutcome = String(errData.outcome || errData.state || "")
          .trim()
          .toLowerCase();
        const errName = String((turnErr && turnErr.name) || "").trim();
        const errMsgLower = String((turnErr && turnErr.message) || "").toLowerCase();
        const isTurnOutcomeUnknown =
          errCode === "turn_start_outcome_unknown" ||
          errCode === "delivery_outcome_unknown" ||
          errCode === "outcome_unknown" ||
          errOutcome === "unknown" ||
          (turnErr && (turnErr.status === 504 || turnErr.status === 408)) ||
          errName === "TimeoutError" ||
          errName === "AbortError" ||
          errMsgLower.includes("turn_start_outcome_unknown") ||
          errMsgLower.includes("outcome_unknown") ||
          errMsgLower.includes("outcome unknown") ||
          errMsgLower.includes("timed out") ||
          errMsgLower.includes("timeout") ||
          errMsgLower.includes("超时");
        if (isTurnOutcomeUnknown) {
          updatePendingSubmissionStatusInLocal(clientSubmissionId, "unknown");
          retainUnsavedDraftAfterAbortedSend(sendOrigin);
          const preservedBuf = getOrCreateComposerBuffer(sendOrigin.compKey);
          persistUnsyncedDraftToLocal(
            sendOrigin.compKey,
            sendOrigin.scopeKey,
            preservedBuf,
            sendOrigin.draftCwd || sendOrigin.cwd || ""
          );
          showToast(
            "发送结果未能确认，已为您保留当前草稿；请核对会话最新消息后再决定是否重发",
            true
          );
          if (
            currentNodeKey() === sendOrigin.nodeKey &&
            rawThreadId(state.activeThreadId) === sendOrigin.threadId
          ) {
            await loadThreadDetail(
              sendOrigin.threadId,
              false,
              sendOrigin.gen,
              sendOrigin.threadNodeId
            );
          } else {
            refreshThreadsList(false);
          }
          return;
        }
        throw turnErr;
      }
      const confirmedTurnId = turnRes && turnRes.turn ? String(turnRes.turn.id || "").trim() : "";
      if (confirmedTurnId) {
        removePendingSubmissionFromLocal(clientSubmissionId);
        await clearSentOriginComposerAndDraft(sendOrigin);
        if (
          state.activeThread &&
          currentNodeKey() === sendOrigin.nodeKey &&
          rawThreadId(state.activeThreadId) === sendOrigin.threadId &&
          rawThreadId(state.activeThread.id) === sendOrigin.threadId
        ) {
          const liveActiveBeforeReply = String(state.activeThread.activeTurnId || "").trim();
          // A different turn may already have finished by the time the HTTP reply arrives.
          const observedLaterTurn = (state.activeThread.turns || []).some(
            turn => turn && turn.id !== confirmedTurnId && !prevTurnIdsBeforeSend.has(turn.id)
          );
          if (!liveActiveBeforeReply && observedLaterTurn) return;
          const newerWsActiveTurnExists = Boolean(
            liveActiveBeforeReply &&
              liveActiveBeforeReply !== confirmedTurnId &&
              !prevTurnIdsBeforeSend.has(liveActiveBeforeReply)
          );
          const newTurn = {
            id: confirmedTurnId,
            status: turnRes.turn.status || "inProgress",
            items: [
              {
                id: "optimistic_user_" + Date.now(),
                type: "userMessage",
                text: built.combinedText,
                images: built.imagePaths,
              },
            ],
          };
          let mergedTurn = null;
          if (newerWsActiveTurnExists) {
            if (!Array.isArray(state.activeThread.turns)) state.activeThread.turns = [];
            const existingIdx = state.activeThread.turns.findIndex((t) => t && t.id === confirmedTurnId);
            if (existingIdx >= 0) {
              mergedTurn = mergeTurnSnapshotsClient(state.activeThread.turns[existingIdx], newTurn);
              state.activeThread.turns[existingIdx] = mergedTurn;
            } else {
              mergedTurn = mergeTurnSnapshotsClient(null, newTurn);
              const newerIdx = state.activeThread.turns.findIndex((t) => t && t.id === liveActiveBeforeReply);
              if (newerIdx >= 0) {
                state.activeThread.turns.splice(newerIdx, 0, mergedTurn);
              } else {
                state.activeThread.turns.unshift(mergedTurn);
              }
            }
            recomputeThreadRunningState(state.activeThread);
            state.activeThread.activeTurnId = liveActiveBeforeReply;
            state.activeThread.isRunning = true;
          } else {
            mergedTurn = upsertAndMergeTurnOnThread(state.activeThread, newTurn);
          }
          renderActiveThreadHeader();
          if (mergedTurn) upsertTurnElement(mergedTurn);
          syncComposerModePlaceholder();
          syncSendingStateForCurrentScope();
          scrollStreamToBottom(true);
        }
      } else {
        removePendingSubmissionFromLocal(clientSubmissionId);
      }
    } catch (err) {
      const unknown = err.status === 504 || err.status === 408 || err.data?.outcome === "unknown";
      updatePendingSubmissionStatusInLocal(clientSubmissionId, unknown ? "unknown" : "failed");
      retainUnsavedDraftAfterAbortedSend(sendOrigin);
      showToast("发送失败：" + err.message, true);
    } finally {
      state.sendingScopes.delete(originCompKey);
      syncSendingStateForCurrentScope();
      renderRecoveryTrigger();
    }
  }

  async function handleInterruptTurn() {
    if (!isComposerReadyForCurrentScope() || !state.activeThreadId || !state.activeThread) return;
    const tid = rawThreadId(state.activeThreadId);
    if (rawThreadId(state.activeThread.id) !== tid) return;
    const turnId = String(state.activeThread.activeTurnId || "").trim();
    if (!turnId) return;
    const targetNodeId = String(
      state.activeThreadNodeId || getKnownThreadNodeId(tid) || ""
    ).trim();
    state.interruptInFlight = true;
    syncSendingStateForCurrentScope();
    try {
      await apiFetch(
        withNodeQuery("/gateway/codex/threads/" + encodeURIComponent(tid) + "/interrupt", targetNodeId),
        {
          method: "POST",
          body: { turnId },
        }
      );
      showToast("已发送中断指令");
    } catch (err) {
      showToast("中断失败：" + err.message, true);
    } finally {
      state.interruptInFlight = false;
      syncSendingStateForCurrentScope();
    }
  }

  function handlePrimaryComposerAction() {
    const sendBtn = $("cx-send-btn");
    const mode =
      sendBtn && typeof sendBtn.getAttribute === "function"
        ? String(sendBtn.getAttribute("data-action-mode") || "")
        : "";
    if (mode === "stop" || (isActiveThreadTurnRunning() && !composerHasUnsentContent())) {
      return handleInterruptTurn();
    }
    return handleSendComposer();
  }

  // ---- Thread & Project Context Menu (Desktop Right-Click + Mobile 460ms Long-Press) ----
  function bindTouchLongPress(el, onLongPress) {
    if (!el || typeof el.addEventListener !== "function" || typeof onLongPress !== "function") return;
    let timerId = null;
    let startX = 0;
    let startY = 0;
    const clearTimer = () => {
      if (timerId) {
        clearTimeout(timerId);
        timerId = null;
      }
    };
    el.addEventListener(
      "touchstart",
      (ev) => {
        clearTimer();
        const t = ev && ev.touches && ev.touches[0];
        if (!t) return;
        startX = Number(t.clientX) || 0;
        startY = Number(t.clientY) || 0;
        timerId = setTimeout(() => {
          timerId = null;
          onLongPress(startX, startY);
        }, 460);
      },
      { passive: true }
    );
    el.addEventListener(
      "touchmove",
      (ev) => {
        if (!timerId) return;
        const t = ev && ev.touches && ev.touches[0];
        if (!t) return;
        if (Math.abs((Number(t.clientX) || 0) - startX) > 10 || Math.abs((Number(t.clientY) || 0) - startY) > 10) {
          clearTimer();
        }
      },
      { passive: true }
    );
    el.addEventListener("touchend", clearTimer, { passive: true });
    el.addEventListener("touchcancel", clearTimer, { passive: true });
  }

  function positionContextMenuAt(menu, x, y) {
    if (!menu) return;
    menu.classList.remove("hidden");
    const maxX = Math.max(12, window.innerWidth - 196);
    const maxY = Math.max(12, window.innerHeight - 168);
    menu.style.left = Math.min(Math.max(8, x), maxX) + "px";
    menu.style.top = Math.min(Math.max(8, y), maxY) + "px";
  }

  function openThreadContextMenu(tid, x, y, explicitNodeId) {
    const targetNode = String(explicitNodeId || "").trim();
    state.contextMenuMode = "thread";
    state.contextMenuThreadId = tid;
    state.contextMenuThreadNodeId = targetNode;
    const t = state.threads.find(
      (item) =>
        item &&
        rawThreadId(item.id) === tid &&
        (!targetNode || !item.nodeId || String(item.nodeId).trim() === targetNode)
    );
    const rawCwd = t && t.cwd ? stripNodeHintFromPath(t.cwd) : "";
    const hasRealPath = Boolean(rawCwd && !isNoProjectCwd(rawCwd));
    state.contextMenuProjectPath = hasRealPath ? normalizeWorkspacePathForCompare(rawCwd) : "";
    state.contextMenuProjectLabel = "";

    const newChatBtn = $("cx-ctx-new-chat-btn");
    const copyPathBtn = $("cx-ctx-copy-path-btn");
    const renameLbl = $("cx-ctx-rename-label");
    const archiveLbl = $("cx-ctx-archive-label");
    if (newChatBtn) newChatBtn.classList.toggle("hidden", !hasRealPath);
    if (copyPathBtn) copyPathBtn.classList.toggle("hidden", !hasRealPath);
    if (renameLbl) renameLbl.textContent = uiText("rename");
    if (archiveLbl) archiveLbl.textContent = uiText("archive");
    positionContextMenuAt($("cx-thread-context-menu"), x, y);
  }

  function openProjectContextMenu(projectPath, projectLabel, x, y, explicitNodeId) {
    const normPath = normalizeWorkspacePathForCompare(projectPath);
    if (!normPath || isNoProjectCwd(normPath)) return;
    state.contextMenuMode = "project";
    state.contextMenuThreadId = "";
    state.contextMenuThreadNodeId = String(explicitNodeId || "").trim();
    state.contextMenuProjectPath = normPath;
    state.contextMenuProjectLabel = String(projectLabel || "").trim();

    const newChatBtn = $("cx-ctx-new-chat-btn");
    const copyPathBtn = $("cx-ctx-copy-path-btn");
    const renameLbl = $("cx-ctx-rename-label");
    const archiveLbl = $("cx-ctx-archive-label");
    if (newChatBtn) newChatBtn.classList.remove("hidden");
    if (copyPathBtn) copyPathBtn.classList.remove("hidden");
    if (renameLbl) renameLbl.textContent = uiText("renameProjectAlias");
    if (archiveLbl) archiveLbl.textContent = uiText("archiveProject");
    positionContextMenuAt($("cx-thread-context-menu"), x, y);
  }

  function closeThreadContextMenu() {
    const menu = $("cx-thread-context-menu");
    if (menu) menu.classList.add("hidden");
  }

  function openRenameModal(tid, explicitNodeId) {
    state.renameMode = "thread";
    state.renameThreadId = tid;
    const targetNode = String(explicitNodeId || "").trim();
    state.renameThreadNodeId = targetNode;
    const titleEl = $("cx-rename-modal-title");
    if (titleEl) titleEl.textContent = uiText("renameThreadTitle");
    const inputEl = $("cx-rename-input");
    if (inputEl) inputEl.placeholder = uiText("renameThreadPlaceholder");
    const t = state.threads.find(
      (item) =>
        item &&
        rawThreadId(item.id) === tid &&
        (!targetNode || !item.nodeId || String(item.nodeId).trim() === targetNode)
    );
    const rawRenameTitle = (t && (t.name || t.title || t.preview)) || "";
    if (inputEl) inputEl.value = rawRenameTitle ? cleanThreadTitle(rawRenameTitle) : "";
    $("cx-rename-modal").classList.remove("hidden");
    if (inputEl && typeof inputEl.focus === "function") inputEl.focus();
  }

  function openProjectAliasModal(projectPath, currentLabel, explicitNodeId) {
    const normPath = normalizeWorkspacePathForCompare(projectPath);
    if (!normPath) return;
    state.renameMode = "project";
    state.renameProjectPath = normPath;
    state.renameProjectNodeId = String(explicitNodeId || "").trim();
    const titleEl = $("cx-rename-modal-title");
    if (titleEl) titleEl.textContent = uiText("renameProjectTitle");
    const inputEl = $("cx-rename-input");
    if (inputEl) {
      inputEl.placeholder = uiText("renameProjectPlaceholder");
      inputEl.value = String(currentLabel || "").trim();
    }
    $("cx-rename-modal").classList.remove("hidden");
    if (inputEl && typeof inputEl.focus === "function") inputEl.focus();
  }

  async function submitRenameThread(e) {
    e.preventDefault();
    const btn = $("cx-submit-rename-btn");
    if (state.renameMode === "project") {
      const normPath = state.renameProjectPath;
      if (!normPath) return;
      const alias = ($("cx-rename-input").value || "").trim();
      const effNode = String(
        state.renameProjectNodeId || (state.hasMultiNode ? "local" : "")
      ).trim();
      btn.disabled = true;
      try {
        await apiFetch(withNodeQuery("/gateway/projects/alias", effNode), {
          method: "POST",
          body: { path: normPath, alias },
        });
        $("cx-rename-modal").classList.add("hidden");
        state.projectsLoadedAt = 0;
        await fetchProjectsForPicker(true);
        renderThreadsSidebar();
        renderActiveThreadHeader();
        showToast(resolveEffectiveUILang() === "en" ? "Project alias updated" : "项目显示名称已更新");
      } catch (err) {
        showToast((resolveEffectiveUILang() === "en" ? "Rename failed: " : "设置项目别名失败：") + err.message, true);
      } finally {
        btn.disabled = false;
      }
      return;
    }

    const tid = state.renameThreadId;
    const targetNode = String(
      state.renameThreadNodeId || getKnownThreadNodeId(tid) || ""
    ).trim();
    const name = ($("cx-rename-input").value || "").trim();
    if (!tid || !name) return;
    btn.disabled = true;
    try {
      await apiFetch(
        withNodeQuery("/gateway/codex/threads/" + encodeURIComponent(tid) + "/rename", targetNode),
        {
          method: "POST",
          body: { name },
        }
      );
      $("cx-rename-modal").classList.add("hidden");
      if (
        state.activeThread &&
        state.activeThreadId === tid &&
        (!state.activeThreadNodeId || !targetNode || state.activeThreadNodeId === targetNode)
      ) {
        state.activeThread.name = name;
        renderActiveThreadHeader();
      }
      await refreshThreadsList(false);
      showToast("线程已重命名");
    } catch (err) {
      showToast("重命名失败：" + err.message, true);
    } finally {
      btn.disabled = false;
    }
  }

  // Codex groups include directories with no Antigravity project ID. Hiding a
  // group affects this browser's Projects tab only; it never archives threads.
  function hiddenProjectKey(path, node) {
    return LS_HIDDEN_PROJECTS + JSON.stringify([currentGatewayKey(), node || "local", normalizeWorkspacePathForCompare(path)]);
  }

  function isProjectHidden(path, node) {
    try { return localStorage.getItem(hiddenProjectKey(path, node)) === "1"; } catch (_) { return false; }
  }

  function setProjectHidden(path, node, hidden) {
    try {
      if (hidden) localStorage.setItem(hiddenProjectKey(path, node), "1");
      else if (isProjectHidden(path, node)) localStorage.removeItem(hiddenProjectKey(path, node));
      // A second tab may have already changed the local preference.
      state.lastSidebarRenderSig = "";
      if (state.sidebarTab === "projects") renderThreadsSidebar();
      if (hidden) showToast(resolveEffectiveUILang() === "en" ? "Removed from projects" : "已从项目列表移出");
    } catch (err) {
      showToast((resolveEffectiveUILang() === "en" ? "Failed: " : "更新项目列表失败：") + err.message, true);
    }
  }

  function handleArchiveProject(projectPath, explicitNodeId) {
    const normPath = normalizeWorkspacePathForCompare(projectPath);
    if (!normPath) return;
    setProjectHidden(normPath, explicitNodeId, true);
  }

  async function handleArchiveThread(tid, explicitNodeId) {
    if (!tid) return;
    const targetNode = String(
      explicitNodeId || getKnownThreadNodeId(tid) || ""
    ).trim();
    try {
      await apiFetch(
        withNodeQuery("/gateway/codex/threads/" + encodeURIComponent(tid) + "/archive", targetNode),
        {
          method: "POST",
        }
      );
      if (
        state.activeThreadId === tid &&
        (!state.activeThreadNodeId || !targetNode || state.activeThreadNodeId === targetNode)
      ) {
        enterNewThreadMode(state.newThreadCwd, state.activeThreadNodeId || targetNode);
      }
      await refreshThreadsList(false);
      showToast("线程已归档");
    } catch (err) {
      showToast("归档失败：" + err.message, true);
    }
  }

  // ---- Workspace Picker & Create New Project Modal (`/gateway/projects/create` + `/gateway/fs/mkdir`) ----
  function dirnameOfPosixPath(rawPath) {
    const norm = normalizeWorkspacePathForCompare(rawPath);
    if (!norm || norm === "/") return norm || "";
    const idx = norm.lastIndexOf("/");
    if (idx <= 0) return "/";
    return norm.slice(0, idx);
  }

  function joinPosixPath(parentDir, childName) {
    const base = normalizeWorkspacePathForCompare(parentDir);
    const sub = String(childName || "").trim().replace(/^[/\\]+|[/\\]+$/g, "");
    if (!base) return sub;
    if (!sub) return base;
    return (base === "/" ? "" : base) + "/" + sub;
  }

  function syncNewProjectTargetPreview() {
    const previewEl = $("cx-new-project-preview");
    if (!previewEl) return;
    if (state.wsModalMode !== "create") {
      previewEl.textContent = "";
      return;
    }
    const parentDir = stripNodeHintFromPath(($("cx-manual-cwd-input") && $("cx-manual-cwd-input").value) || state.fsCurrentPath || "").trim();
    const projName = String(($("cx-new-project-name-input") && $("cx-new-project-name-input").value) || "").trim();
    const isEn = resolveEffectiveUILang() === "en";
    if (!parentDir && !projName) {
      previewEl.textContent = "";
      return;
    }
    const target = projName ? joinPosixPath(parentDir || "~", projName) : parentDir;
    previewEl.textContent = (isEn ? "Target: " : "目标路径：") + target;
  }

  function setWorkspaceModalMode(mode) {
    const normMode = mode === "create" ? "create" : "existing";
    state.wsModalMode = normMode;
    const isCreate = normMode === "create";
    const createTabBtn = $("cx-ws-mode-create-btn");
    const existTabBtn = $("cx-ws-mode-existing-btn");
    if (createTabBtn) {
      createTabBtn.classList.toggle("is-active", isCreate);
      createTabBtn.setAttribute("aria-selected", String(isCreate));
    }
    if (existTabBtn) {
      existTabBtn.classList.toggle("is-active", !isCreate);
      existTabBtn.setAttribute("aria-selected", String(!isCreate));
    }
    const nameGroup = $("cx-new-project-name-group");
    if (nameGroup) nameGroup.classList.toggle("hidden", !isCreate);
    const titleEl = $("cx-ws-modal-title");
    const subEl = $("cx-ws-modal-sub");
    const cwdLbl = $("cx-manual-cwd-label");
    const confirmBtn = $("cx-confirm-ws-modal-btn");
    const chipsTitle = $("cx-recent-projects-title");
    if (titleEl) {
      titleEl.textContent = isCreate || state.wsRegisterProject ? uiText("wsCreateModalTitle") : uiText("wsModalTitle");
    }
    if (subEl) {
      subEl.textContent = isCreate || state.wsRegisterProject ? uiText("wsCreateModalSub") : uiText("wsModalSub");
    }
    if (cwdLbl) {
      cwdLbl.textContent = isCreate ? uiText("parentProjectDir") : uiText("hostProjectPath");
    }
    if (chipsTitle) {
      chipsTitle.textContent = isCreate ? uiText("recommendedParentDirs") : uiText("recentWorkspaces");
    }
    if (confirmBtn) {
      confirmBtn.textContent = isCreate
        ? uiText("createAndSwitchProject")
        : (state.wsRegisterProject ? uiText("addAndSwitchProject") : uiText("newTaskInFolder"));
    }
    renderRecentProjectChips();
    syncNewProjectTargetPreview();
  }

  function closeWorkspaceModal() {
    state.fsBrowseSeq += 1;
    state.workspaceGeneration = null;
    state.wsModalNodeId = "";
    state.wsModalMode = "existing";
    state.wsRegisterProject = false;
    state.wsRecommendedDirs = [];
    state.wsDefaultParentDir = "";
    state.fsCurrentPath = "";
    state.fsParentPath = "";
    state.fsCanGoUp = false;
    state.recentProjects = [];
    $("cx-workspace-modal").classList.add("hidden");
    $("cx-confirm-ws-modal-btn").disabled = true;
    $("cx-manual-cwd-input").value = "";
    if ($("cx-new-project-name-input")) $("cx-new-project-name-input").value = "";
    if ($("cx-new-project-preview")) $("cx-new-project-preview").textContent = "";
    clearElementChildren($("cx-recent-projects-list"));
    clearElementChildren($("cx-fs-dirs-list"));
  }

  function openCreateProjectModal() {
    return openWorkspaceModal({ mode: "create", registerProject: true });
  }

  async function openWorkspaceModal(opts) {
    const isOptsObj = Boolean(opts && typeof opts === "object" && !opts.preventDefault && !opts.target);
    const reqMode = isOptsObj && opts.mode === "create" ? "create" : "existing";
    state.wsRegisterProject = Boolean(isOptsObj && (opts.registerProject || opts.mode === "create"));
    state.wsRecommendedDirs = [];
    state.wsDefaultParentDir = "";
    state.fsBrowseSeq += 1;
    const openModalSeq = state.fsBrowseSeq;
    state.workspaceGeneration = state.switchGeneration;
    $("cx-confirm-ws-modal-btn").disabled = true;
    if ($("cx-new-project-name-input")) $("cx-new-project-name-input").value = "";
    $("cx-workspace-modal").classList.remove("hidden");
    const modalNode = state.activeThreadId
      ? String(state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || "").trim()
      : String(state.newThreadNodeId || "").trim();
    state.wsModalNodeId = modalNode;
    let initialCwd = "";
    if (state.activeThreadId) {
      if (
        state.activeThread &&
        state.activeThread.cwd &&
        !isNoProjectCwd(state.activeThread.cwd) &&
        (!modalNode || !state.activeThread.nodeId || String(state.activeThread.nodeId).trim() === modalNode)
      ) {
        initialCwd = stripNodeHintFromPath(state.activeThread.cwd);
      }
    } else if (
      state.newThreadCwd &&
      !isNoProjectCwd(state.newThreadCwd) &&
      (!modalNode || !state.newThreadCwdNodeId || state.newThreadCwdNodeId === modalNode)
    ) {
      initialCwd = stripNodeHintFromPath(state.newThreadCwd);
    }
    if (reqMode === "create" && initialCwd) {
      initialCwd = dirnameOfPosixPath(initialCwd) || initialCwd;
    }
    state.fsCurrentPath = initialCwd;
    state.fsParentPath = "";
    state.fsCanGoUp = false;
    state.recentProjects = [];
    $("cx-manual-cwd-input").value = initialCwd;
    $("cx-fs-current-path").textContent = initialCwd || "/";
    $("cx-fs-up-btn").disabled = true;
    clearElementChildren($("cx-recent-projects-list"));
    clearElementChildren($("cx-fs-dirs-list"));
    setWorkspaceModalMode(reqMode);
    if (reqMode === "create" && !isMobileViewport() && $("cx-new-project-name-input")) {
      focusWithoutScroll($("cx-new-project-name-input"));
    }

    try {
      const projects = await apiFetch("/gateway/projects");
      if (Array.isArray(projects)) {
        const validProjects = projects.filter(
          (p) =>
            p &&
            p.id !== "outside-of-project" &&
            !p.archived &&
            (p.path || p.uri) &&
            !String(p.path || p.uri).startsWith("hub://") &&
            !isNoProjectCwd(p.path || p.uri)
        );
        validProjects.forEach((p) => {
          const pNode = extractProjectNodeId(p);
          if (pNode) observeNodeId(pNode);
        });
        state.projectsCache = validProjects;
        state.projectsLoadedAt = Date.now();
      }
      if (state.fsBrowseSeq !== openModalSeq || String(state.wsModalNodeId || "").trim() !== modalNode) {
        return;
      }
      state.recentProjects = Array.isArray(projects)
        ? projects.filter(
            (p) =>
              p &&
              !p.archived &&
              p.id !== "outside-of-project" &&
              p.path &&
              !String(p.path).startsWith("hub://") &&
              !isNoProjectCwd(p.path)
          )
        : [];
    } catch (_) {
      if (state.fsBrowseSeq !== openModalSeq || String(state.wsModalNodeId || "").trim() !== modalNode) {
        return;
      }
      state.recentProjects = [];
    }
    renderRecentProjectChips();
    await browseHostDirectories(initialCwd, state.wsModalNodeId);
  }

  function renderRecentProjectChips() {
    const generation = state.workspaceGeneration;
    const sec = $("cx-recent-projects-section");
    const box = $("cx-recent-projects-list");
    if (!sec || !box) return;
    clearElementChildren(box);
    if (state.wsModalMode === "create") {
      const seenRoots = new Set();
      const parentChips = [];
      const pushRoot = (p, label, nodeId) => {
        const clean = normalizeWorkspacePathForCompare(p);
        if (!clean || isNoProjectCwd(clean) || seenRoots.has(clean)) return;
        seenRoots.add(clean);
        parentChips.push({ path: clean, label: label || shortenCwd(clean), nodeId: String(nodeId || "").trim() });
      };
      if (Array.isArray(state.wsRecommendedDirs)) {
        state.wsRecommendedDirs.forEach((d) => {
          if (d && d.path) pushRoot(d.path, d.label || d.name || shortenCwd(d.path), state.wsModalNodeId);
        });
      }
      if (state.wsDefaultParentDir) {
        pushRoot(state.wsDefaultParentDir, shortenCwd(state.wsDefaultParentDir), state.wsModalNodeId);
      }
      state.recentProjects.forEach((proj) => {
        const projNode = extractProjectNodeId(proj);
        if (state.wsModalNodeId && projNode && projNode !== state.wsModalNodeId) return;
        const parentP = dirnameOfPosixPath(proj.path);
        if (parentP && parentP !== "/") pushRoot(parentP, shortenCwd(parentP), projNode);
      });
      if (parentChips.length === 0) {
        sec.classList.add("hidden");
        return;
      }
      sec.classList.remove("hidden");
      parentChips.slice(0, 8).forEach((rootItem) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "cx-ws-chip";
        btn.textContent = rootItem.label;
        setTip(btn, rootItem.path);
        btn.addEventListener("click", () => {
          if (generation === null || generation !== state.workspaceGeneration) return;
          state.fsBrowseSeq += 1;
          if (rootItem.nodeId) state.wsModalNodeId = rootItem.nodeId;
          state.fsCurrentPath = rootItem.path;
          state.fsParentPath = "";
          state.fsCanGoUp = false;
          $("cx-manual-cwd-input").value = rootItem.path;
          $("cx-fs-up-btn").disabled = true;
          syncNewProjectTargetPreview();
          clearElementChildren($("cx-fs-dirs-list"));
          browseHostDirectories(rootItem.path, state.wsModalNodeId);
        });
        box.appendChild(btn);
      });
      return;
    }
    if (state.recentProjects.length === 0) {
      sec.classList.add("hidden");
      return;
    }
    sec.classList.remove("hidden");
    state.recentProjects.slice(0, 8).forEach((proj) => {
      const projNodeId = extractProjectNodeId(proj);
      const cleanPath = stripNodeHintFromPath(proj.path);
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "cx-ws-chip";
      btn.textContent = proj.alias || proj.name || shortenCwd(cleanPath);
      setTip(btn, cleanPath);
      if (projNodeId) {
        btn.setAttribute("data-node-id", projNodeId);
      }
      btn.addEventListener("click", () => {
        if (generation === null || generation !== state.workspaceGeneration || !state.recentProjects.includes(proj)) return;
        state.fsBrowseSeq += 1;
        state.wsModalNodeId = projNodeId;
        state.fsCurrentPath = cleanPath;
        state.fsParentPath = "";
        state.fsCanGoUp = false;
        $("cx-manual-cwd-input").value = cleanPath;
        $("cx-fs-up-btn").disabled = true;
        clearElementChildren($("cx-fs-dirs-list"));
        browseHostDirectories(cleanPath, projNodeId);
      });
      box.appendChild(btn);
    });
  }

  async function browseHostDirectories(targetPath, explicitNodeId) {
    state.fsBrowseSeq += 1;
    const mySeq = state.fsBrowseSeq;
    $("cx-confirm-ws-modal-btn").disabled = true;
    const listBox = $("cx-fs-dirs-list");
    const cleanTarget = stripNodeHintFromPath(targetPath);
    const browseNode =
      explicitNodeId !== undefined
        ? String(explicitNodeId || "").trim()
        : String(state.wsModalNodeId || "").trim();
    try {
      const q = cleanTarget ? "?path=" + encodeURIComponent(cleanTarget) : "";
      const effBrowseNode = browseNode || (state.hasMultiNode ? "local" : "");
      const res = await apiFetch(withNodeQuery("/gateway/fs/dirs" + q, effBrowseNode));
      if (state.fsBrowseSeq !== mySeq || String(state.wsModalNodeId || "").trim() !== browseNode) {
        return;
      }
      if (Array.isArray(res.recommendedDirs) && res.recommendedDirs.length > 0) {
        state.wsRecommendedDirs = res.recommendedDirs;
      }
      if (res.defaultDir) {
        state.wsDefaultParentDir = stripNodeHintFromPath(res.defaultDir);
      }
      state.fsCurrentPath = stripNodeHintFromPath(res.currentPath || res.defaultDir || cleanTarget || "");
      state.fsParentPath = stripNodeHintFromPath(res.parentPath || "");
      state.fsCanGoUp = !!res.canGoUp;

      $("cx-fs-current-path").textContent = res.currentDisplay || state.fsCurrentPath || "/";
      if (!$("cx-manual-cwd-input").value && state.fsCurrentPath) {
        $("cx-manual-cwd-input").value = state.fsCurrentPath;
      }
      $("cx-fs-up-btn").disabled = !state.fsCanGoUp;
      if (state.wsModalMode === "create") {
        renderRecentProjectChips();
        syncNewProjectTargetPreview();
      }

      clearElementChildren(listBox);
      const entries = Array.isArray(res.entries) ? res.entries : [];
      if (entries.length === 0) {
        const empty = document.createElement("div");
        empty.className = "cx-threads-empty";
        empty.textContent =
          state.wsModalMode === "create"
            ? (resolveEffectiveUILang() === "en"
                ? "Empty directory — enter a project name above to create it here"
                : "此目录下无子文件夹，可在上方输入项目名称直接在此新建")
            : "此目录下无子文件夹，可直接点击右下角「在此目录新建任务」";
        listBox.appendChild(empty);
        return;
      }

      entries.forEach((ent) => {
        const entPath = stripNodeHintFromPath(ent.path);
        const row = document.createElement("button");
        row.type = "button";
        row.className = "cx-fs-dir-row";
        const badge = ent.isGitRepo ? "Git" : ent.isProject ? "项目" : "";
        row.innerHTML =
          "<span>" +
          escapeHTML(ent.name) +
          "</span>" +
          (badge ? '<span class="cx-fold-sub">' + escapeHTML(badge) + "</span>" : "");
        row.addEventListener("click", () => {
          if (state.fsBrowseSeq !== mySeq || String(state.wsModalNodeId || "").trim() !== browseNode) {
            return;
          }
          $("cx-manual-cwd-input").value = entPath;
          syncNewProjectTargetPreview();
          browseHostDirectories(entPath, browseNode);
        });
        listBox.appendChild(row);
      });
    } catch (err) {
      if (state.fsBrowseSeq !== mySeq || String(state.wsModalNodeId || "").trim() !== browseNode) {
        return;
      }
      state.fsCanGoUp = false;
      state.fsParentPath = "";
      if (cleanTarget) {
        state.fsCurrentPath = cleanTarget;
        $("cx-fs-current-path").textContent = cleanTarget;
      }
      $("cx-fs-up-btn").disabled = true;
      const remoteUnsupported =
        Boolean(browseNode && browseNode !== "local") &&
        (err.status === 404 || err.status === 501 || err.status === 503 || /unsupported|not implemented|offline/i.test(String(err.message || err.code || "")));
      const notice = remoteUnsupported
        ? "该远端节点（" + browseNode + "）暂不支持远程目录浏览，请直接在上方输入路径后点击右下角确认"
        : "无法读取该路径：" + err.message;
      showToast(notice, true);
      clearElementChildren(listBox);
    } finally {
      if (state.fsBrowseSeq === mySeq && state.workspaceGeneration === state.switchGeneration) {
        $("cx-confirm-ws-modal-btn").disabled = false;
      }
    }
  }

  async function handleConfirmWorkspaceModal() {
    const btn = $("cx-confirm-ws-modal-btn");
    if (state.workspaceGeneration !== state.switchGeneration || !btn || btn.disabled) return;
    const modalGen = state.workspaceGeneration;
    const pickedNode = String(state.wsModalNodeId || "").trim();
    const effPostNode = pickedNode || (state.hasMultiNode ? "local" : "");
    const isEn = resolveEffectiveUILang() === "en";

    if (state.wsModalMode === "create") {
      const rawName = String(($("cx-new-project-name-input") && $("cx-new-project-name-input").value) || "").trim();
      const parentDir = stripNodeHintFromPath(
        (($("cx-manual-cwd-input") && $("cx-manual-cwd-input").value) || state.fsCurrentPath || state.wsDefaultParentDir || "").trim()
      );
      if (!rawName) {
        showToast(isEn ? "Please enter a project name" : "请输入新建项目名称", true);
        if ($("cx-new-project-name-input")) focusWithoutScroll($("cx-new-project-name-input"));
        return;
      }
      if (rawName === "." || rawName === ".." || /[/\\\0]/.test(rawName)) {
        showToast(isEn ? "Project name cannot contain path separators" : "项目名称不能包含斜杠或非法路径字符", true);
        return;
      }
      if (!parentDir) {
        showToast(isEn ? "Please choose a parent directory" : "请选择或填写父级存放目录", true);
        return;
      }
      btn.disabled = true;
      try {
        const mkdirRes = await apiFetch(withNodeQuery("/gateway/fs/mkdir", effPostNode), {
          method: "POST",
          body: { parentPath: parentDir, name: rawName },
        });
        const createdPath = normalizeWorkspacePathForCompare(
          (mkdirRes && mkdirRes.path) || joinPosixPath(parentDir, rawName)
        );
        const createRes = await apiFetch(withNodeQuery("/gateway/projects/create", effPostNode), {
          method: "POST",
          body: { path: createdPath, name: rawName, startSession: false },
        });
        const finalPath = normalizeWorkspacePathForCompare(
          (createRes && createRes.path) || createdPath
        );
        const finalName = String((createRes && createRes.name) || rawName).trim() || rawName;
        state.projectsLoadedAt = 0;
        await fetchProjectsForPicker(true);
        if (state.switchGeneration !== modalGen) return;
        closeWorkspaceModal();
        enterNewThreadMode(finalPath, pickedNode || undefined, { carryBlankDraft: true });
        showToast((isEn ? "Created project " : "已创建项目 ") + finalName);
        if (!isMobileViewport()) {
          focusWithoutScroll($("cx-composer-input"));
        }
      } catch (err) {
        showToast((isEn ? "Failed to create project: " : "创建项目失败：") + err.message, true);
      } finally {
        if (!$("cx-workspace-modal").classList.contains("hidden")) {
          btn.disabled = false;
        }
      }
      return;
    }

    const picked = stripNodeHintFromPath(
      (($("cx-manual-cwd-input") && $("cx-manual-cwd-input").value) || state.fsCurrentPath || "").trim()
    );
    if (state.wsRegisterProject && picked) {
      btn.disabled = true;
      let finalPath = normalizeWorkspacePathForCompare(picked);
      let finalName = projectDisplayNameFromPath(finalPath, "");
      try {
        const createRes = await apiFetch(withNodeQuery("/gateway/projects/create", effPostNode), {
          method: "POST",
          body: { path: finalPath, startSession: false },
        });
        if (createRes && createRes.path) {
          finalPath = normalizeWorkspacePathForCompare(createRes.path);
        }
        if (createRes && createRes.name) {
          finalName = String(createRes.name).trim() || finalName;
        }
        state.projectsLoadedAt = 0;
        await fetchProjectsForPicker(true);
        if (state.switchGeneration !== modalGen) return;
        closeWorkspaceModal();
        enterNewThreadMode(finalPath, pickedNode || undefined, { carryBlankDraft: true });
        showToast((isEn ? "Added project " : "已添加项目 ") + finalName);
        if (!isMobileViewport()) {
          focusWithoutScroll($("cx-composer-input"));
        }
      } catch (err) {
        showToast((isEn ? "Failed to add project: " : "添加项目失败：") + err.message, true);
      } finally {
        if (!$("cx-workspace-modal").classList.contains("hidden")) {
          btn.disabled = false;
        }
      }
      return;
    }

    closeWorkspaceModal();
    enterNewThreadMode(picked, pickedNode, { carryBlankDraft: true });
    if (!isMobileViewport()) {
      focusWithoutScroll($("cx-composer-input"));
    }
  }

  // ---- Remote One-Click Takeover (`POST /gateway/codex/takeover`) ----
  function closeTakeoverModal() {
    state.takeoverModalOpen = false;
    state.takeoverFrozenInvalidated = false;
    $("cx-takeover-modal").classList.add("hidden");
  }

  async function handleConfirmDesktopTakeover() {
    if (state.takeoverModalOpen && state.takeoverFrozenInvalidated) {
      closeTakeoverModal();
      showToast("目标设备已变更，请重新确认接管目标", true);
      return;
    }
    const targetNodeId = state.takeoverModalOpen
      ? String(state.takeoverTargetNodeId || "").trim()
      : currentTargetCodexNodeId();
    const knownSt =
      state.codexStatusByNode.get(targetNodeId || "local") ||
      (!targetNodeId || (state.codexStatus && state.codexStatus.nodeId === targetNodeId)
        ? state.codexStatus
        : null);
    if (knownSt && (knownSt.takeoverState === "attached" || knownSt.attached === true)) {
      state.takeoverFrozenInvalidated = true;
      closeTakeoverModal();
      showToast("目标设备桌面已接入共享守护，无需重复接管");
      return;
    }
    if (state.hasMultiNode && !targetNodeId) {
      showToast("请先选择要接管的目标设备或项目", true);
      return;
    }
    const genAtTakeover = state.switchGeneration;
    const btn = $("cx-confirm-takeover-btn");
    btn.disabled = true;
    const orig = btn.textContent;
    btn.textContent = "正在接管…";
    try {
      const data = await apiFetch(withNodeQuery("/gateway/codex/takeover", targetNodeId), {
        method: "POST",
      });
      if (data && data.status) applyCodexStatus(data.status, targetNodeId);
      let latestSt =
        (data && data.status) ||
        state.codexStatusByNode.get(targetNodeId || "local") ||
        state.codexStatus;
      if (latestSt && latestSt.healthy === false) {
        for (let pollIdx = 0; pollIdx < 12; pollIdx++) {
          if (state.switchGeneration !== genAtTakeover) break;
          await new Promise((resolve) => setTimeout(resolve, 400));
          if (state.switchGeneration !== genAtTakeover) break;
          try {
            const polled = await apiFetch(withNodeQuery("/gateway/codex/status", targetNodeId));
            if (polled) {
              applyCodexStatus(polled, targetNodeId);
              latestSt = polled;
              if (polled.healthy) break;
            }
          } catch (_) {}
        }
      }
      closeTakeoverModal();
      if (latestSt && latestSt.healthy && latestSt.takeoverState === "unattached_stdio") {
        showToast("后台共享 Codex 守护已就绪（Web 端可直接使用），桌面 ChatGPT 窗口仍保持独立会话");
      } else {
        showToast("目标设备 ChatGPT.app 已重启并接入共享守护服务");
      }
      if (state.switchGeneration === genAtTakeover) {
        await refreshThreadsList(false);
        if (state.activeThreadId && state.switchGeneration === genAtTakeover) {
          await loadThreadDetail(state.activeThreadId, false, genAtTakeover, state.activeThreadNodeId);
        }
      }
    } catch (err) {
      showToast("接管失败：" + err.message, true);
    } finally {
      btn.disabled = false;
      btn.textContent = orig;
    }
  }

  // ---- Sidebar, Mobile Home <-> Chat Drill-Down & Drawer Controls ----
  function isMobileViewport() {
    if (typeof window !== "undefined" && typeof window.innerWidth === "number" && window.innerWidth > 0) {
      return window.innerWidth < 840;
    }
    return Boolean(
      typeof window !== "undefined" &&
        window.matchMedia &&
        window.matchMedia("(max-width: 839px)").matches
    );
  }

  function syncMobileViewBodyClass() {
    if (typeof document === "undefined" || !document || !document.body || !document.body.classList) return;
    const inMobileChat = Boolean(isMobileViewport() && state.mobileView === "chat");
    document.body.classList.toggle("is-mobile-chat", inMobileChat);
    document.body.classList.toggle("is-thread-active", Boolean(state.activeThreadId));
  }

  function setMobileView(mode) {
    state.mobileView = mode === "chat" ? "chat" : "home";
    syncMobileViewBodyClass();
  }

  function returnToMobileHome() {
    if (typeof setWorkspaceView === "function" && state.workspaceView !== "chat") {
      setWorkspaceView("chat", { skipHeaderRestore: true, skipMobileSync: true });
    }
    archiveCurrentComposerBeforeSwitch();
    const prevThreadCwd = stripNodeHintFromPath((state.activeThread && state.activeThread.cwd) || "");
    const prevThreadNodeId = String(
      state.activeThreadNodeId ||
        (state.activeThread && state.activeThread.nodeId) ||
        (state.activeThreadId ? getKnownThreadNodeId(state.activeThreadId) : "") ||
        ""
    ).trim();
    if (state.railOpen) closeRightRail();
    closeThreadContextMenu();
    state.pendingSwitchDetail = false;
    state.switchGeneration += 1;
    const myGen = state.switchGeneration;
    state.activeThreadId = "";
    state.activeThreadNodeId = "";
    state.activeThread = null;
    const curEffectiveNewNode = String(state.newThreadNodeId || state.activeNodeId || "").trim();
    const hasCwdNodeMismatch = Boolean(
      state.newThreadCwd &&
        state.newThreadCwdNodeId &&
        curEffectiveNewNode &&
        state.newThreadCwdNodeId !== curEffectiveNewNode
    );
    if ((!state.newThreadCwd || hasCwdNodeMismatch) && prevThreadCwd) {
      state.newThreadCwd = prevThreadCwd;
      if (!state.newThreadNodeId && prevThreadNodeId) {
        state.newThreadNodeId = prevThreadNodeId;
      }
      state.newThreadCwdNodeId = String(
        state.newThreadNodeId || prevThreadNodeId || state.activeNodeId || ""
      ).trim();
    }
    invalidateFrozenTakeoverIfChanged();
    unbindComposerForPendingSwitch();
    setMobileView("home");
    updateURLThreadParam("", state.newThreadNodeId || prevThreadNodeId);
    renderThreadsSidebar();
    updateNewThreadHeaderAndLabels();
    $("cx-empty-hero").classList.remove("hidden");
    clearElementChildren($("cx-stream-list"));
    if (typeof syncTurnNavigatorState === "function") syncTurnNavigatorState();
    renderApprovalsForActiveThread();
    syncComposerModePlaceholder();
    bindComposerToCurrentScope(myGen);
    loadDraftForCurrentScope(myGen);
  }

  function closeMobileDrawer() {
    $("cx-sidebar").classList.remove("is-drawer-open");
    $("cx-drawer-backdrop").classList.add("hidden");
  }

  function setSidebarCollapsedBodyClass(collapsed) {
    if (typeof document !== "undefined" && document && document.body && document.body.classList) {
      document.body.classList.toggle("is-sidebar-collapsed", Boolean(collapsed));
    }
    scheduleConversationNavigatorFits();
  }

  function computeSidebarMaxWidthPx(vwOverride) {
    const vw =
      Number(vwOverride) > 0
        ? Number(vwOverride)
        : (typeof window !== "undefined" && window && Number(window.innerWidth) > 0 ? Number(window.innerWidth) : 1280);
    return Math.min(MAX_SIDEBAR_WIDTH_CAP_PX, Math.max(280, Math.floor(vw * 0.45)));
  }

  function clampSidebarWidthPx(rawPx, vwOverride) {
    const maxW = computeSidebarMaxWidthPx(vwOverride);
    const numeric = Number(rawPx);
    const base = Number.isFinite(numeric) && numeric > 0 ? Math.round(numeric) : DEFAULT_SIDEBAR_WIDTH_PX;
    return Math.max(MIN_SIDEBAR_WIDTH_PX, Math.min(maxW, base));
  }

  function syncSidebarResizerAria(widthPx) {
    const resizer = $("cx-sidebar-resizer");
    if (!resizer || typeof resizer.setAttribute !== "function") return;
    const maxW = computeSidebarMaxWidthPx();
    resizer.setAttribute("aria-valuemin", String(MIN_SIDEBAR_WIDTH_PX));
    resizer.setAttribute("aria-valuemax", String(maxW));
    resizer.setAttribute("aria-valuenow", String(Math.round(widthPx || DEFAULT_SIDEBAR_WIDTH_PX)));
    resizer.setAttribute("aria-label", uiText("resizeSidebar"));
  }

  function applySidebarWidthPx(rawPx, opts) {
    const options = opts || {};
    const clamped = clampSidebarWidthPx(rawPx, options.vw);
    state.sidebarWidthPx = clamped;
    state.hasCustomSidebarWidth = options.custom !== false;
    if (typeof document !== "undefined" && document && document.documentElement && document.documentElement.style && typeof document.documentElement.style.setProperty === "function") {
      document.documentElement.style.setProperty("--cx-sidebar-width", clamped + "px");
    }
    syncSidebarResizerAria(clamped);
    scheduleConversationNavigatorFits();
    if (options.persist) {
      try {
        localStorage.setItem(LS_SIDEBAR_WIDTH, String(clamped));
      } catch (_) {}
    }
    return clamped;
  }

  function restoreSavedSidebarWidth() {
    let restored = false;
    try {
      const raw = localStorage.getItem(LS_SIDEBAR_WIDTH);
      if (raw !== null && String(raw).trim() !== "") {
        const parsed = parseInt(raw, 10);
        if (Number.isFinite(parsed) && parsed > 0) {
          applySidebarWidthPx(parsed, { persist: false, custom: true });
          restored = true;
        }
      }
    } catch (_) {}
    if (!restored) {
      state.sidebarWidthPx = DEFAULT_SIDEBAR_WIDTH_PX;
      state.hasCustomSidebarWidth = false;
      syncSidebarResizerAria(DEFAULT_SIDEBAR_WIDTH_PX);
    }
  }

  function resetSidebarWidthToDefault() {
    state.sidebarWidthPx = DEFAULT_SIDEBAR_WIDTH_PX;
    state.hasCustomSidebarWidth = false;
    if (typeof document !== "undefined" && document && document.documentElement && document.documentElement.style && typeof document.documentElement.style.setProperty === "function") {
      document.documentElement.style.setProperty("--cx-sidebar-width", DEFAULT_SIDEBAR_WIDTH_PX + "px");
    }
    try {
      localStorage.removeItem(LS_SIDEBAR_WIDTH);
    } catch (_) {}
    syncSidebarResizerAria(DEFAULT_SIDEBAR_WIDTH_PX);
    return DEFAULT_SIDEBAR_WIDTH_PX;
  }

  function reclampSidebarWidthOnViewportResize() {
    if (isMobileViewport()) return;
    if (state.hasCustomSidebarWidth || state.sidebarWidthPx !== DEFAULT_SIDEBAR_WIDTH_PX) {
      applySidebarWidthPx(state.sidebarWidthPx, { persist: state.hasCustomSidebarWidth, custom: state.hasCustomSidebarWidth });
    } else {
      syncSidebarResizerAria(DEFAULT_SIDEBAR_WIDTH_PX);
    }
  }

  function toggleSidebarOrDrawer() {
    if (isMobileViewport()) {
      if (state.mobileView === "chat") {
        returnToMobileHome();
        return;
      }
      const sbMob = $("cx-sidebar");
      const open = sbMob.classList.toggle("is-drawer-open");
      $("cx-drawer-backdrop").classList.toggle("hidden", !open);
      return;
    }
    if (typeof document !== "undefined" && document && document.body && document.body.classList) {
      document.body.classList.add("is-sidebar-animating");
      if (state.sidebarAnimTimer) clearTimeout(state.sidebarAnimTimer);
      state.sidebarAnimTimer = setTimeout(() => {
        state.sidebarAnimTimer = null;
        if (document.body && document.body.classList) {
          document.body.classList.remove("is-sidebar-animating");
        }
      }, 220);
    }
    const sb = $("cx-sidebar");
    const collapsed = sb.classList.toggle("is-collapsed");
    setSidebarCollapsedBodyClass(collapsed);
    try {
      localStorage.setItem(LS_SIDEBAR_COLLAPSED, collapsed ? "1" : "0");
    } catch (_) {}
  }

  function focusWithoutScroll(el) {
    if (!el || typeof el.focus !== "function") return;
    try {
      el.focus({ preventScroll: true });
    } catch (_) {
      try {
        el.focus();
      } catch (__) {}
    }
  }

  function resetRootHorizontalScroll() {
    try {
      if (typeof document !== "undefined" && document) {
        if (document.documentElement && document.documentElement.scrollLeft) {
          document.documentElement.scrollLeft = 0;
        }
        if (document.body && document.body.scrollLeft) {
          document.body.scrollLeft = 0;
        }
        const shellBody = typeof document.querySelector === "function" ? document.querySelector(".cx-shell-body") : null;
        if (shellBody && shellBody.scrollLeft) {
          shellBody.scrollLeft = 0;
        }
        const sheetEl = $("cx-sheet");
        if (sheetEl && sheetEl.scrollLeft) {
          sheetEl.scrollLeft = 0;
        }
      }
      if (typeof window !== "undefined" && window && window.scrollX && typeof window.scrollTo === "function") {
        window.scrollTo(0, window.scrollY || 0);
      }
    } catch (_) {}
  }

  function autoResizeTextarea() {
    const ta = $("cx-composer-input");
    if (!ta) return;
    ta.style.height = "auto";
    ta.style.height = Math.min(168, Math.max(40, ta.scrollHeight)) + "px";
  }

  function findClosestNode(startNode, predicate) {
    let cur = startNode;
    let depth = 0;
    while (cur && depth < 16) {
      if (predicate(cur)) return cur;
      cur = cur.parentElement || cur.parentNode || null;
      depth += 1;
    }
    return null;
  }

  async function copyTextToClipboard(text) {
    const val = String(text == null ? "" : text);
    if (
      typeof navigator !== "undefined" &&
      navigator &&
      navigator.clipboard &&
      typeof navigator.clipboard.writeText === "function"
    ) {
      try {
        await navigator.clipboard.writeText(val);
        return true;
      } catch (_) {
        // Non-HTTPS, unfocused document, or clipboard permission denial -> fallback below
      }
    }
    if (typeof document !== "undefined" && document && document.body && typeof document.createElement === "function") {
      let ta = null;
      const prevActive = document.activeElement || null;
      try {
        ta = document.createElement("textarea");
        ta.value = val;
        if (typeof ta.setAttribute === "function") {
          ta.setAttribute("readonly", "");
          ta.setAttribute("aria-hidden", "true");
        }
        if (ta.style) {
          ta.style.position = "fixed";
          ta.style.top = "-9999px";
          ta.style.left = "-9999px";
          ta.style.opacity = "0";
          ta.style.pointerEvents = "none";
        }
        document.body.appendChild(ta);
        if (typeof ta.focus === "function") {
          try {
            ta.focus({ preventScroll: true });
          } catch (_) {
            try { ta.focus(); } catch (__) {}
          }
        }
        if (typeof ta.select === "function") ta.select();
        if (typeof ta.setSelectionRange === "function") {
          try { ta.setSelectionRange(0, val.length); } catch (_) {}
        }
        if (typeof document.execCommand === "function") {
          const copied = document.execCommand("copy");
          return Boolean(copied);
        }
      } catch (_) {
        return false;
      } finally {
        if (ta) {
          if (typeof ta.remove === "function") ta.remove();
          else if (ta.parentNode && typeof ta.parentNode.removeChild === "function") {
            ta.parentNode.removeChild(ta);
          }
        }
        if (prevActive && prevActive !== ta && typeof prevActive.focus === "function") {
          try {
            prevActive.focus({ preventScroll: true });
          } catch (_) {}
        }
      }
    }
    return false;
  }
  const copyPlainTextToClipboard = copyTextToClipboard;

  // ---- Quota Accordion (#mgy-desktop-quota-card) & RateLimit Parser ----
  function ensureQuotaCollapsedLoaded() {
    if (state.quotaCollapsedLoaded) return;
    state.quotaCollapsedLoaded = true;
    try {
      state.quotaCollapsed = localStorage.getItem(LS_QUOTA_COLLAPSED) === "1";
    } catch (_) {
      state.quotaCollapsed = false;
    }
    const card = $("mgy-desktop-quota-card");
    if (card && card.classList) {
      card.classList.toggle("is-collapsed", state.quotaCollapsed);
    }
  }

  function parseResetTimestampMs(rawReset) {
    if (rawReset == null || rawReset === "") return 0;
    if (typeof rawReset === "number" && Number.isFinite(rawReset)) {
      if (rawReset <= 0) return 0;
      return rawReset < 1e11 ? Math.round(rawReset * 1000) : Math.round(rawReset);
    }
    const s = String(rawReset).trim();
    if (!s) return 0;
    if (/^\d+(?:\.\d+)?$/.test(s)) {
      const num = Number(s);
      return num < 1e11 ? Math.round(num * 1000) : Math.round(num);
    }
    const parsed = Date.parse(s);
    return Number.isNaN(parsed) ? 0 : parsed;
  }

  function formatQuotaCountdown(resetMs, nowMs) {
    if (!resetMs || resetMs <= 0) return "--";
    const now = typeof nowMs === "number" ? nowMs : Date.now();
    const diffSec = Math.floor((resetMs - now) / 1000);
    if (diffSec <= 0) return uiText("resetSoon");
    const isEn = resolveEffectiveUILang() === "en";
    const days = Math.floor(diffSec / 86400);
    const hours = Math.floor((diffSec % 86400) / 3600);
    const mins = Math.max(1, Math.floor((diffSec % 3600) / 60));
    if (days > 0) {
      return isEn ? days + "d " + hours + "h" : days + "天" + hours + "时";
    }
    if (hours > 0) {
      const remMins = Math.floor((diffSec % 3600) / 60);
      return isEn ? hours + "h " + remMins + "m" : hours + "时" + remMins + "分";
    }
    return isEn ? mins + "m" : mins + "分";
  }

  function formatQuotaExactResetTime(resetMs) {
    if (!resetMs || resetMs <= 0) return "";
    const dt = new Date(resetMs);
    if (Number.isNaN(dt.getTime())) return "";
    const pad2 = (n) => String(n).padStart(2, "0");
    const stamp =
      pad2(dt.getMonth() + 1) +
      "/" +
      pad2(dt.getDate()) +
      " " +
      pad2(dt.getHours()) +
      ":" +
      pad2(dt.getMinutes());
    return resolveEffectiveUILang() === "en" ? "Resets " + stamp : stamp + " 重置";
  }

  function parseSingleQuotaWindow(winObj, fallbackKey) {
    if (!winObj || typeof winObj !== "object") return null;
    let remPct = null;
    if (typeof winObj.remainingPercent === "number" && Number.isFinite(winObj.remainingPercent)) {
      remPct = Math.max(0, Math.min(100, Math.round(winObj.remainingPercent)));
    } else if (typeof winObj.usedPercent === "number" && Number.isFinite(winObj.usedPercent)) {
      remPct = Math.max(0, Math.min(100, Math.round(100 - winObj.usedPercent)));
    } else if (typeof winObj.used_percent === "number" && Number.isFinite(winObj.used_percent)) {
      remPct = Math.max(0, Math.min(100, Math.round(100 - winObj.used_percent)));
    } else if (
      typeof winObj.remaining === "number" &&
      typeof winObj.limit === "number" &&
      winObj.limit > 0
    ) {
      remPct = Math.max(0, Math.min(100, Math.round((winObj.remaining / winObj.limit) * 100)));
    }
    if (remPct === null) return null;

    const durMins = Number(
      winObj.windowDurationMins ||
        winObj.window_minutes ||
        (typeof winObj.windowSeconds === "number" ? Math.round(winObj.windowSeconds / 60) : 0) ||
        0
    );
    const isEn = resolveEffectiveUILang() === "en";
    let label = "";
    let slot = "other";
    if (durMins > 0 && durMins <= 360) {
      slot = "5h";
      label = durMins === 300 ? uiText("quota5h") : isEn ? Math.round(durMins / 60) + "h" : Math.round(durMins / 60) + "小时";
    } else if (durMins >= 1440) {
      slot = "7d";
      label = durMins >= 10000 ? uiText("quotaWeekly") : isEn ? Math.round(durMins / 1440) + "d" : Math.round(durMins / 1440) + "天";
    } else if (fallbackKey === "primary" && !durMins) {
      slot = "5h";
      label = uiText("quota5h");
    } else if (fallbackKey === "secondary" && !durMins) {
      slot = "7d";
      label = uiText("quotaWeekly");
    } else if (durMins > 0) {
      slot = "other";
      const hrs = Math.max(1, Math.round(durMins / 60));
      label = isEn ? hrs + "h" : hrs + "小时";
    } else {
      label = String(winObj.label || fallbackKey || "Quota");
    }

    let resetMs = parseResetTimestampMs(winObj.resetsAt ?? winObj.resetAt ?? winObj.resets_at);
    if (!resetMs && typeof winObj.resetInSeconds === "number" && winObj.resetInSeconds > 0) {
      resetMs = Date.now() + Math.round(winObj.resetInSeconds * 1000);
    }
    const severity = remPct <= 15 ? "crit" : remPct < 40 ? "warn" : "ok";
    return {
      slot,
      label,
      windowDurationMins: durMins,
      remainingPercent: remPct,
      resetMs,
      countdown: formatQuotaCountdown(resetMs),
      exactResetText: formatQuotaExactResetTime(resetMs),
      severity,
    };
  }

  function parseCodexQuotaPools(codexStatus) {
    const pools = [];
    const wrap = codexStatus && codexStatus.rateLimits;
    if (!wrap) return { pools, primary5h: null, secondary7d: null, fallbackOther: null };

    let rootObj = wrap;
    if (typeof rootObj === "string") {
      try { rootObj = JSON.parse(rootObj); } catch (_) { rootObj = null; }
    }
    if (!rootObj || typeof rootObj !== "object") return { pools, primary5h: null, secondary7d: null, fallbackOther: null };

    let mainRL = rootObj.rateLimits !== undefined ? rootObj.rateLimits : rootObj;
    if (typeof mainRL === "string") {
      try { mainRL = JSON.parse(mainRL); } catch (_) { mainRL = null; }
    }
    let byId = rootObj.rateLimitsByLimitId;
    if (typeof byId === "string") {
      try { byId = JSON.parse(byId); } catch (_) { byId = null; }
    }

    const consumePool = (poolId, poolTitle, rlData) => {
      if (!rlData || typeof rlData !== "object") return;
      const rows = [];
      const pWin = parseSingleQuotaWindow(rlData.primary, "primary");
      const sWin = parseSingleQuotaWindow(rlData.secondary, "secondary");
      if (pWin) rows.push(pWin);
      if (sWin) rows.push(sWin);
      if (rows.length === 0) {
        const directWin = parseSingleQuotaWindow(rlData, poolId);
        if (directWin) rows.push(directWin);
      }
      if (rows.length > 0) {
        pools.push({ id: poolId, title: poolTitle, rows });
      }
    };

    if (mainRL && typeof mainRL === "object") {
      const mainTitle = String(mainRL.limitName || mainRL.planType || "Codex").trim() || "Codex";
      consumePool("default", mainTitle, mainRL);
    }
    if (byId && typeof byId === "object") {
      Object.entries(byId).forEach(([limitKey, entry]) => {
        if (!entry || typeof entry !== "object") return;
        if (limitKey === "codex" && pools.length > 0) return;
        const title = String(entry.limitName || entry.model || limitKey).trim() || limitKey;
        consumePool(limitKey, title, entry);
      });
    }

    let primary5h = null;
    let secondary7d = null;
    let fallbackOther = null;
    if (pools.length > 0) {
      pools[0].rows.forEach((r) => {
        if (!primary5h && r.slot === "5h") primary5h = r;
        else if (!secondary7d && r.slot === "7d") secondary7d = r;
        else if (!fallbackOther && r.slot === "other") fallbackOther = r;
      });
    }
    return { pools, primary5h, secondary7d, fallbackOther };
  }

  function quotaSeverityClass(row) {
    if (!row) return "";
    if (row.severity === "crit") return " is-crit";
    if (row.severity === "warn") return " is-warn";
    return "";
  }

  function formatCompactQuotaWindowRatio(win, nowMs) {
    if (!win) return "";
    const durMins = Number(win.windowDurationMins || 0);
    let total = 0;
    let unit = "";
    let unitMs = 0;
    if (win.slot === "5h") {
      total = durMins > 0 ? Math.max(1, Math.round(durMins / 60)) : 5;
      unit = total + "h";
      unitMs = 3600000;
    } else if (win.slot === "7d") {
      total = durMins >= 1440 ? Math.max(1, Math.round(durMins / 1440)) : 7;
      unit = total + "d";
      unitMs = 86400000;
    } else if (durMins > 0 && durMins < 1440) {
      total = Math.max(1, Math.round(durMins / 60));
      unit = total + "h";
      unitMs = 3600000;
    } else if (durMins >= 1440) {
      total = Math.max(1, Math.round(durMins / 1440));
      unit = total + "d";
      unitMs = 86400000;
    } else {
      return String(win.label || "").trim();
    }

    const isFullUnconsumed =
      typeof win.remainingPercent === "number" &&
      Number.isFinite(win.remainingPercent) &&
      win.remainingPercent >= 100;
    const resetMs = Number(win.resetMs || 0);
    if (Number.isFinite(resetMs) && resetMs > 0) {
      const refNow =
        typeof nowMs === "number" && Number.isFinite(nowMs)
          ? nowMs
          : typeof window !== "undefined" && typeof window.__mgyServerNow === "function"
            ? window.__mgyServerNow()
            : Date.now();
      const diffMs = resetMs - refNow;
      if (diffMs > 0) {
        const rem = Math.min(total, Math.max(0, Math.floor(diffMs / unitMs)));
        return rem + "/" + unit;
      }
      return (isFullUnconsumed ? total : 0) + "/" + unit;
    }
    if (isFullUnconsumed) {
      return total + "/" + unit;
    }
    return unit;
  }

  function renderCompactQuotaCell(el, win) {
    if (!el) return;
    clearElementChildren(el);
    if (!win) {
      el.className = "mgy-qcompact-col hidden";
      return;
    }
    el.className = "mgy-qcompact-col" + quotaSeverityClass(win);
    const pctEl = document.createElement("span");
    pctEl.className = "mgy-dock-qcompact-pct";
    pctEl.textContent = win.remainingPercent + "%";
    el.appendChild(pctEl);

    const ratioText = formatCompactQuotaWindowRatio(win);
    if (ratioText) {
      const unitEl = document.createElement("span");
      unitEl.className = "mgy-dock-qcompact-unit";
      unitEl.textContent = ratioText;
      el.appendChild(unitEl);
    }
  }

  function renderQuotaCard() {
    ensureQuotaCollapsedLoaded();
    const card = $("mgy-desktop-quota-card");
    const body = $("mgy-desktop-quota-body");
    if (!card || !body) return;
    card.classList.toggle("is-collapsed", state.quotaCollapsed);

    const parsed = parseCodexQuotaPools(state.codexStatus);
    const c5h = $("mgy-qcompact-5h");
    const c7d = $("mgy-qcompact-7d");
    if (parsed.pools.length === 0) {
      if (c5h) {
        clearElementChildren(c5h);
        c5h.className = "mgy-qcompact-col hidden";
      }
      if (c7d) {
        clearElementChildren(c7d);
        c7d.textContent = "--";
        c7d.className = "mgy-qcompact-col";
      }
    } else {
      renderCompactQuotaCell(c5h, parsed.primary5h);
      if (parsed.secondary7d) {
        renderCompactQuotaCell(c7d, parsed.secondary7d);
      } else if (!parsed.primary5h && parsed.fallbackOther) {
        renderCompactQuotaCell(c7d, parsed.fallbackOther);
      } else {
        renderCompactQuotaCell(c7d, null);
      }
    }

    clearElementChildren(body);
    if (parsed.pools.length === 0) {
      const empty = document.createElement("div");
      empty.className = "mgy-dock-qempty";
      empty.textContent =
        resolveEffectiveUILang() === "en" ? "Waiting for Codex rate limits…" : "正在同步速率余量…";
      body.appendChild(empty);
      return;
    }

    const multiPool = parsed.pools.length > 1;
    parsed.pools.forEach((pool) => {
      if (multiPool) {
        const gTitle = document.createElement("div");
        gTitle.className = "mgy-dock-qgroup-title";
        gTitle.textContent = pool.title;
        body.appendChild(gTitle);
      }
      pool.rows.forEach((r) => {
        const row = document.createElement("div");
        row.className = "mgy-dock-qrow";
        const sevCls = r.severity === "crit" ? " is-crit" : r.severity === "warn" ? " is-warn" : "";
        row.innerHTML =
          '<span class="mgy-dock-qlabel">' +
          escapeHTML(r.label) +
          "</span>" +
          '<div class="mgy-dock-qtrack"><div class="mgy-dock-qfill' +
          sevCls +
          '" style="width:' +
          r.remainingPercent +
          '%"></div></div>' +
          '<span class="mgy-dock-qpct' +
          sevCls +
          '">' +
          r.remainingPercent +
          "%</span>" +
          '<span class="mgy-dock-qreset">' +
          escapeHTML(r.countdown) +
          "</span>";
        body.appendChild(row);
      });
    });
  }

  async function refreshCodexQuotaStatus() {
    const btn = $("mgy-desktop-quota-refresh");
    if (btn && btn.classList) btn.classList.add("is-spinning");
    try {
      const targetNode = currentTargetCodexNodeId();
      const st = await apiFetch(withNodeQuery("/gateway/codex/status?refresh_quota=1", targetNode));
      if (st) applyCodexStatus(st, targetNode);
    } catch (err) {
      showToast((resolveEffectiveUILang() === "en" ? "Quota refresh failed: " : "刷新额度失败：") + err.message, true);
    } finally {
      if (btn && btn.classList) btn.classList.remove("is-spinning");
    }
  }

  // ---- Language Popover (#mgy-desktop-lang-select) & Live UI Updates ----
  function getLanguageOptionItems() {
    return [
      { value: "auto", label: uiText("langAuto") },
      { value: "en", label: "English" },
      { value: "ja", label: "日本語" },
      { value: "tr", label: "Türkçe" },
      { value: "zh", label: "简体中文" },
      { value: "zh-Hant", label: "繁體中文" },
    ];
  }

  function displayLabelForLanguageCode(code) {
    const c = String(code || "auto").trim();
    if (c === "en") return "English";
    if (c === "ja") return "日本語";
    if (c === "tr") return "Türkçe";
    if (c === "zh" || c === "zh-CN") return "简体中文";
    if (c === "zh-Hant") return "繁體中文";
    return uiText("langAuto");
  }

  function applyUILanguageToDOM(langCode) {
    const rawCode =
      langCode !== undefined
        ? String(langCode || "auto")
        : (typeof window !== "undefined" &&
            window.AgyUIPrefs &&
            typeof window.AgyUIPrefs.getLanguage === "function"
            ? window.AgyUIPrefs.getLanguage()
            : state.uiLanguage || "auto");
    state.uiLanguage = rawCode;
    const eff = resolveEffectiveUILang(rawCode);

    if (typeof document !== "undefined" && document && document.documentElement) {
      if (typeof document.documentElement.setAttribute === "function") {
        document.documentElement.setAttribute("lang", eff === "en" ? "en" : "zh-CN");
      }
      if (typeof document.querySelectorAll === "function") {
        const i18nNodes = document.querySelectorAll("[data-i18n]") || [];
        Array.from(i18nNodes).forEach((el) => {
          const key = el.getAttribute && el.getAttribute("data-i18n");
          if (key) el.textContent = uiText(key);
        });
        const phNodes = document.querySelectorAll("[data-i18n-placeholder]") || [];
        Array.from(phNodes).forEach((el) => {
          const key = el.getAttribute && el.getAttribute("data-i18n-placeholder");
          if (key) el.placeholder = uiText(key);
        });
        const ariaNodes = document.querySelectorAll("[data-i18n-aria]") || [];
        Array.from(ariaNodes).forEach((el) => {
          const key = el.getAttribute && el.getAttribute("data-i18n-aria");
          if (key && typeof el.setAttribute === "function") {
            el.setAttribute("aria-label", uiText(key));
          }
        });
        const tipNodes = document.querySelectorAll("[data-i18n-tip]") || [];
        Array.from(tipNodes).forEach((el) => {
          const key = el.getAttribute && el.getAttribute("data-i18n-tip");
          if (key) setTip(el, uiText(key));
        });
      }
    }

    const langBtn = $("mgy-desktop-lang-select");
    const disp = displayLabelForLanguageCode(rawCode);
    if (langBtn) {
      const lbl = typeof langBtn.querySelector === "function" ? langBtn.querySelector(".mgy-lang-label") : null;
      if (lbl && lbl.id !== "sub") lbl.textContent = disp;
      else if (!lbl) langBtn.textContent = disp;
    }
    const ptLangLbl = $("mgy-pt-lang-label");
    if (ptLangLbl) ptLangLbl.textContent = disp;

    if (state.sandboxPicker) {
      const curSb = normalizeSandboxModeValue(state.sandboxPicker.getValue() || "workspace-write");
      state.sandboxPicker.setOptions(getSandboxPickerOptions(), curSb);
      syncSandboxTriggerVisual(curSb);
    }
    syncVoiceButtonUI();
    renderModelSelect(undefined, "lang_change");
    syncSendingStateForCurrentScope();
    if (typeof syncScrollBottomButtonVisibility === "function") {
      syncScrollBottomButtonVisibility();
    }
    renderTopbarState();
    renderThreadsSidebar();
    renderQuotaCard();
    renderActiveThreadHeader();
    syncComposerModePlaceholder();
    if (typeof updateMainFullscreenButtonUI === "function") updateMainFullscreenButtonUI();
    if (typeof renderMainFloatingComposerPill === "function") renderMainFloatingComposerPill();
    switchSettingsTab(state.ptActiveTab || "general");
    renderSettingsModalState();
    renderSettingsModalDynamicSections();
    if (typeof renderCodexSettingsToDOM === "function") renderCodexSettingsToDOM();
    if (state.railOpen) {
      renderRightRailActiveTab(false);
    }
  }

  function openLanguageSelectPopover(triggerEl, preferPlacement) {
    if (
      !triggerEl ||
      typeof window === "undefined" ||
      !window.AgySelect ||
      typeof window.AgySelect.open !== "function"
    ) {
      return;
    }
    const curCode =
      (window.AgyUIPrefs && typeof window.AgyUIPrefs.getLanguage === "function"
        ? window.AgyUIPrefs.getLanguage()
        : state.uiLanguage) || "auto";
    window.AgySelect.open({
      trigger: triggerEl,
      preferPlacement: preferPlacement || "top",
      align: "end",
      minWidth: 168,
      value: curCode,
      items: getLanguageOptionItems(),
      onSelect: (picked) => {
        state.uiLanguage = picked;
        if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyLanguage === "function") {
          window.AgyUIPrefs.applyLanguage(picked);
        }
        applyUILanguageToDOM(picked);
      },
    });
  }

  // ---- Composer Top Context Bar (Node / Project Popover / Live Git Branch / Turn Jumper) ----
  const PROJECTS_CACHE_TTL_MS = 5000;
  const NO_PROJECT_CWD = "outside-of-project";
  const NO_PROJECT_SCRATCH_SUFFIX = "/codex-scratch";
  const FOLDER_BASE_SVG_INNER =
    '<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>';
  const FOLDER_NONE_SVG_INNER =
    '<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><line x1="3" y1="21" x2="21" y2="3"/>';
  const PROJECT_FOLDER_ICON_SVG =
    '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    FOLDER_BASE_SVG_INNER +
    "</svg>";
  const PROJECT_CREATE_ICON_SVG =
    '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    FOLDER_BASE_SVG_INNER +
    '<line x1="12" y1="11" x2="12" y2="17"/><line x1="9" y1="14" x2="15" y2="14"/></svg>';
  const PROJECT_NONE_ICON_SVG =
    '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    FOLDER_NONE_SVG_INNER +
    "</svg>";

  function isNoProjectCwd(rawPath) {
    const s = stripNodeHintFromPath(rawPath || "").trim();
    if (!s) return false;
    if (s.toLowerCase() === NO_PROJECT_CWD) return true;
    const norm = normalizeWorkspacePathForCompare(s);
    if (!norm) return false;
    const low = norm.toLowerCase();
    return low === NO_PROJECT_CWD || low === "codex-scratch" || low.endsWith(NO_PROJECT_SCRATCH_SUFFIX);
  }

  function syncCwdButtonFolderIcon(btnEl, isNoProj) {
    if (!btnEl || typeof btnEl.querySelector !== "function") return;
    const firstSvg = btnEl.querySelector("svg");
    if (!firstSvg || firstSvg.classList?.contains("cx-ctx-chev")) return;
    firstSvg.innerHTML = isNoProj ? FOLDER_NONE_SVG_INNER : FOLDER_BASE_SVG_INNER;
  }

  function resolveProjectDisplayLabel(rawPath, targetNode, preferredLabel) {
    const pref = String(preferredLabel || "").trim();
    if (pref) return pref;
    if (isNoProjectCwd(rawPath)) return uiText("noProject");
    const norm = normalizeWorkspacePathForCompare(rawPath);
    if (!norm) return uiText("workspaceShort");
    const wantNode = String(targetNode || "").trim();
    if (Array.isArray(state.projectsCache)) {
      const matched = state.projectsCache.find((p) => {
        if (!p || p.archived || p.id === "outside-of-project") return false;
        const pNorm = normalizeWorkspacePathForCompare(p.path || p.uri || "");
        if (pNorm !== norm) return false;
        if (!wantNode) return true;
        const pNode = extractProjectNodeId(p);
        if (!pNode) return wantNode === "local" || !state.hasMultiNode;
        return pNode === wantNode;
      });
      if (matched && (matched.alias || matched.name)) {
        return String(matched.alias || matched.name).trim();
      }
    }
    return projectDisplayNameFromPath(norm, "");
  }

  function currentEffectiveWorkspaceCwd() {
    if (state.activeThreadId && state.pendingSwitchDetail && !state.activeThread) return "";
    const tdCwd = state.activeThread && state.activeThread.cwd ? stripNodeHintFromPath(state.activeThread.cwd) : "";
    return tdCwd || stripNodeHintFromPath(state.newThreadCwd || "");
  }

  function normalizeWorkspacePathForCompare(rawPath) {
    let s = stripNodeHintFromPath(rawPath || "");
    if (!s) return "";
    if (/^file:\/\//i.test(s)) {
      let rest = s.slice(7);
      if (/^localhost\//i.test(rest)) rest = rest.slice(9);
      try {
        rest = decodeURIComponent(rest);
      } catch (_) {}
      if (/^\/[A-Za-z]:\//.test(rest)) rest = rest.slice(1);
      s = rest;
    }
    s = s.replace(/\\/g, "/");
    if (s.length > 1) s = s.replace(/\/+$/, "");
    return s;
  }

  function projectDisplayNameFromPath(cleanPath, preferredName) {
    const pref = String(preferredName || "").trim();
    if (pref) return pref;
    if (isNoProjectCwd(cleanPath)) return uiText("noProject");
    const norm = normalizeWorkspacePathForCompare(cleanPath);
    if (!norm) return uiText("workspaceShort");
    const seg = norm.split("/").filter(Boolean).pop();
    return seg || shortenCwd(norm);
  }

  function fetchProjectsForPicker(force) {
    const fresh =
      Array.isArray(state.projectsCache) &&
      state.projectsLoadedAt > 0 &&
      Date.now() - state.projectsLoadedAt < PROJECTS_CACHE_TTL_MS;
    if (!force && fresh) {
      return Promise.resolve(state.projectsCache);
    }
    if (!force && state.projectsInFlight) {
      return state.projectsInFlight;
    }
    const req = apiFetch("/gateway/projects")
      .then((list) => {
        const arr = Array.isArray(list)
          ? list.filter(
              (p) =>
                p &&
                p.id !== "outside-of-project" &&
                !p.archived &&
                (p.path || p.uri) &&
                !String(p.path || p.uri).startsWith("hub://") &&
                !isNoProjectCwd(p.path || p.uri)
            )
          : [];
        arr.forEach((p) => {
          const pNode = extractProjectNodeId(p);
          if (pNode) observeNodeId(pNode);
        });
        state.projectsCache = arr;
        state.projectsLoadedAt = Date.now();
        return arr;
      })
      .catch(() => {
        return Array.isArray(state.projectsCache) ? state.projectsCache : [];
      })
      .finally(() => {
        if (state.projectsInFlight === req) {
          state.projectsInFlight = null;
        }
      });
    state.projectsInFlight = req;
    return req;
  }

  function buildProjectSelectItems(targetNode, currentPathNorm, isLoading) {
    const wantNode = String(targetNode || "local").trim() || "local";
    const byPath = new Map();
    const ordered = [];

    const matchesNode = (candNodeRaw) => {
      const cNode = String(candNodeRaw || "").trim();
      if (!cNode) {
        return wantNode === "local" || !state.hasMultiNode;
      }
      if (wantNode === "local" && !state.hasMultiNode && cNode === "local") return true;
      return cNode === wantNode;
    };

    const upsertProject = (rawPath, preferredLabel, explicitNodeId, fromGateway) => {
      const norm = normalizeWorkspacePathForCompare(rawPath);
      if (!norm || norm.startsWith("hub://") || isNoProjectCwd(norm)) return;
      const key = norm;
      const resolvedNode = String(explicitNodeId || (wantNode !== "local" ? wantNode : "")).trim();
      const existing = byPath.get(key);
      if (existing) {
        if (fromGateway && preferredLabel && !existing.fromGateway) {
          existing.label = projectDisplayNameFromPath(norm, preferredLabel);
          existing.fromGateway = true;
        }
        if (!existing.nodeId && resolvedNode) {
          existing.nodeId = resolvedNode;
        }
        return;
      }
      const entry = {
        value: norm,
        path: norm,
        label: projectDisplayNameFromPath(norm, preferredLabel),
        nodeId: resolvedNode,
        fromGateway: Boolean(fromGateway),
      };
      byPath.set(key, entry);
      ordered.push(entry);
    };

    if (Array.isArray(state.projectsCache)) {
      state.projectsCache.forEach((p) => {
        if (!p || p.archived || p.id === "outside-of-project") return;
        const pNode = extractProjectNodeId(p);
        if (!matchesNode(pNode)) return;
        const rawP = p.path || p.uri || "";
        upsertProject(rawP, p.alias || p.name || "", pNode, true);
      });
    }

    // Clean formal project list (1:1 Antigravity): do NOT pollute dropdown with historical thread scratch/clone cwds;
    // only include the currently active session cwd if non-empty, not No-Project, and not yet registered in /gateway/projects.
    if (currentPathNorm && !isNoProjectCwd(currentPathNorm)) {
      upsertProject(currentPathNorm, "", wantNode !== "local" ? wantNode : "", false);
    }

    if (ordered.length === 0) {
      if (isLoading) {
        return [
          {
            value: "__empty__",
            label: uiText("projectsLoading"),
            disabled: true,
            hideCheck: true,
          },
        ];
      }
      return [];
    }

    const labelCounts = new Map();
    ordered.forEach((ent) => {
      labelCounts.set(ent.label, (labelCounts.get(ent.label) || 0) + 1);
    });

    return ordered.map((ent) => ({
      value: ent.value,
      label: ent.label,
      subtitle: (labelCounts.get(ent.label) || 0) > 1 ? shortenCwd(ent.path) : "",
      searchText: ent.path,
      leadingIcon: PROJECT_FOLDER_ICON_SVG,
      nodeId: ent.nodeId,
      path: ent.path,
    }));
  }

  function selectNoProjectMode() {
    const curEff = currentEffectiveWorkspaceCwd();
    const targetNode = String(currentTargetCodexNodeId() || "").trim();
    if (!state.activeThreadId && isNoProjectCwd(curEff)) {
      return;
    }
    const keepHome = Boolean(isMobileViewport() && state.mobileView === "home" && !state.activeThreadId);
    enterNewThreadMode(
      NO_PROJECT_CWD,
      targetNode || undefined,
      Object.assign({ carryBlankDraft: true }, keepHome ? { keepMobileHome: true } : {})
    );
    if (!isMobileViewport()) {
      focusWithoutScroll($("cx-composer-input"));
    }
  }

  function openProjectSelectPopover(triggerEl, preferPlacement) {
    if (!triggerEl) return;
    if (typeof window === "undefined" || !window.AgySelect || typeof window.AgySelect.open !== "function") {
      openCreateProjectModal();
      return;
    }
    if (typeof window.AgySelect.isOpenFor === "function" && window.AgySelect.isOpenFor(triggerEl)) {
      window.AgySelect.close();
      return;
    }

    const targetNode = currentTargetCodexNodeId() || "local";
    const rawEffCwd = currentEffectiveWorkspaceCwd();
    const isCurNoProj = Boolean(rawEffCwd && isNoProjectCwd(rawEffCwd)) || Boolean(state.activeThreadId && !rawEffCwd);
    const curCwdNorm = isCurNoProj ? "" : normalizeWorkspacePathForCompare(rawEffCwd);
    const hasFreshCache =
      Array.isArray(state.projectsCache) &&
      state.projectsLoadedAt > 0 &&
      Date.now() - state.projectsLoadedAt < PROJECTS_CACHE_TTL_MS;
    const initialItems = buildProjectSelectItems(targetNode, curCwdNorm, !Array.isArray(state.projectsCache));

    const handleSelectProject = (pickedVal, rawOpt) => {
      if (!pickedVal || pickedVal === "__empty__") return;
      const pickedNorm = normalizeWorkspacePathForCompare(pickedVal);
      if (!pickedNorm) return;
      const pickedNode = String(
        (rawOpt && rawOpt.nodeId) ||
          (targetNode !== "local" ? targetNode : state.activeThreadNodeId || state.newThreadNodeId || "") ||
          ""
      ).trim();
      const curActiveNode = String(currentTargetCodexNodeId() || "").trim();
      const sameNode = (pickedNode || "local") === (curActiveNode || "local");
      if (!isCurNoProj && pickedNorm === curCwdNorm && sameNode) {
        setProjectHidden(pickedNorm, pickedNode, false);
        return;
      }
      const keepHome = Boolean(isMobileViewport() && state.mobileView === "home" && !state.activeThreadId);
      enterNewThreadMode(
        pickedNorm,
        pickedNode || undefined,
        Object.assign({ carryBlankDraft: true }, keepHome ? { keepMobileHome: true } : {})
      );
      if (!isMobileViewport()) {
        focusWithoutScroll($("cx-composer-input"));
      }
    };

    const mountPopoverWithItems = (itemsList, autoFocus, replaceOpen, initialSearch, noProjSelected, selectedVal) => {
      window.AgySelect.open({
        trigger: triggerEl,
        preferPlacement: preferPlacement || "top",
        minWidth: 236,
        maxWidth: 320,
        maxHeight: 380,
        value: noProjSelected ? "" : selectedVal,
        items: itemsList,
        searchable: true,
        searchPlaceholder: uiText("searchProjectsPlaceholder"),
        searchTestId: "project-select-search",
        initialSearch: initialSearch || "",
        emptyText: uiText("noMatchingProjects"),
        autoFocus,
        replaceOpen: Boolean(replaceOpen),
        ariaLabel: uiText("wsModalTitle"),
        footer: [
          {
            label: uiText("createNewProject"),
            leadingIcon: PROJECT_CREATE_ICON_SVG,
            hideArrow: true,
            testId: "project-select-create",
            onClick: () => openCreateProjectModal(),
          },
          {
            divider: true,
            label: uiText("noProject"),
            leadingIcon: PROJECT_NONE_ICON_SVG,
            hideArrow: true,
            selected: Boolean(noProjSelected),
            testId: "project-select-none",
            onClick: () => selectNoProjectMode(),
          },
        ],
        onSelect: handleSelectProject,
      });
    };

    const initialSig = initialItems.map((it) => it.value + "|" + it.label + "|" + (it.disabled ? "1" : "0")).join(";;");
    mountPopoverWithItems(initialItems, true, false, "", isCurNoProj, curCwdNorm);

    if (!hasFreshCache) {
      fetchProjectsForPicker(false).then(() => {
        if (
          typeof window === "undefined" ||
          !window.AgySelect ||
          typeof window.AgySelect.isOpenFor !== "function" ||
          !window.AgySelect.isOpenFor(triggerEl)
        ) {
          return;
        }
        const latestNode = currentTargetCodexNodeId() || "local";
        const latestEffCwd = currentEffectiveWorkspaceCwd();
        const latestNoProj = Boolean(latestEffCwd && isNoProjectCwd(latestEffCwd)) || Boolean(state.activeThreadId && !latestEffCwd);
        const latestCwdNorm = latestNoProj ? "" : normalizeWorkspacePathForCompare(latestEffCwd);
        const nextItems = buildProjectSelectItems(latestNode, latestCwdNorm, false);
        const nextSig = nextItems.map((it) => it.value + "|" + it.label + "|" + (it.disabled ? "1" : "0")).join(";;");
        if (nextSig !== initialSig) {
          const popEl = $("mgy-sc-select-popover");
          const searchEl = popEl && typeof popEl.querySelector === "function" ? popEl.querySelector(".mgy-sc-select-search-input") : null;
          const typedSearch = searchEl ? String(searchEl.value || "") : "";
          mountPopoverWithItems(nextItems, Boolean(typedSearch), true, typedSearch, latestNoProj, latestCwdNorm);
        }
      });
    }
  }

  function syncComposerNodeAndBranchContext() {
    const nodeBtn = $("cx-composer-node-btn");
    const nodeLbl = $("cx-composer-node-label");
    const curNode = currentTargetCodexNodeId() || "local";
    if (nodeLbl) {
      nodeLbl.textContent = !curNode || curNode === "local" ? uiText("localNode") : curNode;
    }
    if (nodeBtn) {
      setTip(nodeBtn, (resolveEffectiveUILang() === "en" ? "Node: " : "运行节点：") + (curNode || "local"));
    }

    const effCwd = currentEffectiveWorkspaceCwd();
    const isNoProj = !effCwd || isNoProjectCwd(effCwd);
    const tdBranch = !isNoProj && state.activeThread ? parseGitBranch(state.activeThread.gitInfo) : "";
    const liveBranch = !isNoProj && state.liveGitStatus && state.liveGitStatus.branch ? String(state.liveGitStatus.branch) : "";
    const branch = isNoProj ? "" : (liveBranch || tdBranch);
    const composerBranchBtn = $("cx-composer-branch-btn");
    const composerBranchLbl = $("cx-composer-branch-label");
    if (composerBranchBtn && composerBranchLbl) {
      if (branch) {
        composerBranchLbl.textContent = branch;
        composerBranchBtn.classList.remove("hidden");
        composerBranchBtn.setAttribute("data-branch", branch);
        setTip(composerBranchBtn, (resolveEffectiveUILang() === "en" ? "Switch Git branch: " : "切换 Git 分支：") + branch);
      } else {
        composerBranchLbl.textContent = "";
        composerBranchBtn.classList.add("hidden");
        if (typeof composerBranchBtn.removeAttribute === "function") {
          composerBranchBtn.removeAttribute("data-branch");
        }
      }
    }
    const mobBranchChip = $("cx-mobile-branch-chip");
    const mobBranchText = $("cx-mobile-branch-text");
    if (mobBranchChip && mobBranchText) {
      if (branch) {
        mobBranchText.textContent = branch;
        mobBranchChip.classList.remove("hidden");
      } else {
        mobBranchChip.classList.add("hidden");
      }
    }
  }

  async function openComposerBranchPicker(triggerEl) {
    if (!triggerEl || typeof window === "undefined" || !window.AgySelect || typeof window.AgySelect.open !== "function") {
      return;
    }
    if (typeof window.AgySelect.isOpenFor === "function" && window.AgySelect.isOpenFor(triggerEl)) {
      if (typeof window.AgySelect.close === "function") window.AgySelect.close();
      return;
    }
    const cwd = currentEffectiveWorkspaceCwd();
    if (!cwd || isNoProjectCwd(cwd)) return;
    const targetNode = currentTargetCodexNodeId() || "local";
    const isEn = resolveEffectiveUILang() === "en";
    const curBranch = String(
      (state.liveGitStatus && state.liveGitStatus.branch) ||
        (state.activeThread && parseGitBranch(state.activeThread.gitInfo)) ||
        (typeof triggerEl.getAttribute === "function" && triggerEl.getAttribute("data-branch")) ||
        ""
    ).trim();

    const buildBranchItems = (branches, activeBranch) => {
      const list = Array.isArray(branches) ? branches.filter((b) => typeof b === "string" && b.trim()) : [];
      if (activeBranch && !list.includes(activeBranch)) list.unshift(activeBranch);
      if (list.length === 0) {
        return [{ value: "", label: isEn ? "No branches available" : "暂无可用分支", disabled: true }];
      }
      return list.map((b) => ({
        value: b,
        label: b,
        leadingIcon:
          '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><line x1="6" y1="3" x2="6" y2="15"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M18 9a9 9 0 0 1-9 9"/></svg>',
      }));
    };

    const handleSelectBranch = async (pickedBranch) => {
      const nextBranch = String(pickedBranch || "").trim();
      if (!nextBranch || nextBranch === curBranch) return;
      triggerEl.disabled = true;
      try {
        const res = await apiFetch(withNodeQuery("/gateway/git/checkout", targetNode), {
          method: "POST",
          body: { workspaceUri: localPathToFileURI(cwd), branch: nextBranch },
        });
        const resolvedBranch = String((res && res.current) || nextBranch).trim();
        if (!state.liveGitStatus || typeof state.liveGitStatus !== "object") {
          state.liveGitStatus = { branch: resolvedBranch };
        } else {
          state.liveGitStatus.branch = resolvedBranch;
        }
        if (state.activeThread) {
          state.activeThread.gitInfo = Object.assign({}, state.activeThread.gitInfo || {}, { branch: resolvedBranch });
        }
        syncComposerNodeAndBranchContext();
        showToast(isEn ? "Switched to branch " + resolvedBranch : "已切换至分支 " + resolvedBranch, false);
        refreshLiveWorkspaceGitStatus().catch(() => {});
      } catch (err) {
        const msg = err && err.message ? String(err.message) : isEn ? "Failed to switch branch" : "切换分支失败";
        showToast(msg, true);
      } finally {
        triggerEl.disabled = false;
      }
    };

    window.AgySelect.open({
      trigger: triggerEl,
      preferPlacement: "top",
      value: curBranch,
      items: [{ value: "", label: isEn ? "Loading branches…" : "正在加载分支…", disabled: true }],
      onSelect: handleSelectBranch,
    });

    try {
      const res = await apiFetch(withNodeQuery("/gateway/git/branches", targetNode), {
        method: "POST",
        body: { workspaceUri: localPathToFileURI(cwd) },
      });
      if (typeof window.AgySelect.isOpenFor === "function" && !window.AgySelect.isOpenFor(triggerEl)) {
        return;
      }
      const latestCurrent = String((res && res.current) || curBranch).trim();
      const branches = Array.isArray(res && res.branches) ? res.branches : [];
      window.AgySelect.open({
        trigger: triggerEl,
        preferPlacement: "top",
        replaceOpen: true,
        value: latestCurrent,
        searchable: branches.length > 6,
        searchPlaceholder: isEn ? "Filter branches…" : "搜索分支…",
        items: buildBranchItems(branches, latestCurrent),
        onSelect: handleSelectBranch,
      });
    } catch (err) {
      if (typeof window.AgySelect.isOpenFor === "function" && window.AgySelect.isOpenFor(triggerEl)) {
        window.AgySelect.open({
          trigger: triggerEl,
          preferPlacement: "top",
          replaceOpen: true,
          value: curBranch,
          items: buildBranchItems(curBranch ? [curBranch] : [], curBranch),
          onSelect: handleSelectBranch,
        });
      }
    }
  }

  async function refreshLiveWorkspaceGitStatus() {
    const cwd = currentEffectiveWorkspaceCwd();
    const targetNode = currentTargetCodexNodeId();
    state.gitBranchReqGen += 1;
    const myGen = state.gitBranchReqGen;
    if (!cwd || isNoProjectCwd(cwd)) {
      state.liveGitStatus = null;
      syncComposerNodeAndBranchContext();
      syncRightRailIndicatorDot();
      return null;
    }
    try {
      const st = await apiFetch(withNodeQuery("/gateway/git/status", targetNode), {
        method: "POST",
        body: { workspaceUri: localPathToFileURI(cwd) },
      });
      if (myGen !== state.gitBranchReqGen) return null;
      state.liveGitStatus = st && typeof st === "object" ? st : null;
      syncComposerNodeAndBranchContext();
      syncRightRailIndicatorDot();
      return state.liveGitStatus;
    } catch (_) {
      if (myGen !== state.gitBranchReqGen) return null;
      state.liveGitStatus = null;
      syncComposerNodeAndBranchContext();
      syncRightRailIndicatorDot();
      return null;
    }
  }

  function getTurnElementsList() {
    const list = $("cx-stream-list");
    if (!list) return [];
    if (typeof list.querySelectorAll === "function") {
      const q = list.querySelectorAll(".cx-turn-block");
      if (q && q.length > 0) return Array.from(q);
    }
    if (Array.isArray(list.children)) {
      return list.children.filter((c) => c && String(c.className || "").includes("cx-turn-block"));
    }
    return [];
  }

  function getTurnPreviewMeta(turnEl, idx, total) {
    const isEn = resolveEffectiveUILang() === "en";
    const fallbackText = isEn ? "Turn " + (idx + 1) : "第 " + (idx + 1) + " 轮";
    let snippet = "";
    if (turnEl && typeof turnEl.querySelector === "function") {
      const bodyEl =
        turnEl.querySelector(".cx-user-text-body") ||
        turnEl.querySelector(".cx-user-bubble") ||
        turnEl.querySelector(".cx-md-body");
      const raw = bodyEl && bodyEl.textContent ? String(bodyEl.textContent).replace(/\s+/g, " ").trim() : "";
      if (raw) {
        snippet = raw.length > 90 ? raw.slice(0, 90) + "…" : raw;
      }
    }
    const turnId = turnEl && typeof turnEl.getAttribute === "function" ? String(turnEl.getAttribute("data-turn-id") || "") : "";
    const td = state.activeThread;
    const turnObj =
      td && Array.isArray(td.turns)
        ? (turnId ? td.turns.find((t) => t && t.id === turnId) : td.turns[idx])
        : null;
    const tsMs = turnObj ? resolveTurnTimestampMs(turnObj, "user") || resolveTurnTimestampMs(turnObj, "assistant") : 0;
    const clockTime = tsMs ? formatClockHHMM(tsMs) : "";
    return {
      text: snippet || fallbackText,
      indexLabel: (idx + 1) + "/" + total,
      timeLabel: clockTime,
      ariaLabel: (isEn ? "Turn " + (idx + 1) + " of " + total : "第 " + (idx + 1) + " 轮（共 " + total + " 轮）") + (snippet ? " · " + snippet : ""),
    };
  }

  function hideConversationNavigatorCard() {
    const card = $("cx-convo-nav-card");
    if (!card) return;
    if (card.classList && typeof card.classList.add === "function") card.classList.add("hidden");
    if (typeof card.setAttribute === "function") card.setAttribute("aria-hidden", "true");
  }

  let convoNavResizeObserver = null;
  let convoNavFitRafId = 0;

  // 1:1 Aligned with AntiGravity upstream conversation-navigator spatial visibility rule:
  // - Horizontal clearance: contentCol.left - nav.right >= 40px
  // - Vertical clearance: maxListHeight = max(1, min(navH - 48, round(navH * 0.45), 400, floor((bb - 32) * 2))) >= 104px
  function syncConversationNavigatorFits() {
    const rail = $("cx-conversation-navigator");
    const listEl = $("cx-conversation-navigator-list");
    const vp = $("cx-stream-viewport");
    if (!rail || !vp) return;
    const setAttr = (el, k, v) => {
      if (el && typeof el.setAttribute === "function") el.setAttribute(k, v);
    };
    const delAttr = (el, k) => {
      if (el && typeof el.removeAttribute === "function") el.removeAttribute(k);
    };
    if (rail.classList && typeof rail.classList.contains === "function" && rail.classList.contains("hidden")) {
      delAttr(rail, "data-fits");
      delAttr(rail, "data-too-short");
      setAttr(rail, "aria-hidden", "true");
      hideConversationNavigatorCard();
      return;
    }
    const col =
      (typeof vp.querySelector === "function" ? vp.querySelector(".cx-stream-column") : null) ||
      vp.firstElementChild ||
      null;
    if (
      !col ||
      typeof rail.getBoundingClientRect !== "function" ||
      typeof vp.getBoundingClientRect !== "function" ||
      typeof col.getBoundingClientRect !== "function"
    ) {
      return;
    }
    const navRect = rail.getBoundingClientRect();
    const vpRect = vp.getBoundingClientRect();
    const colRect = col.getBoundingClientRect();
    if (
      !navRect ||
      !vpRect ||
      !colRect ||
      !(Number(navRect.width) > 0) ||
      !(Number(colRect.width) > 0) ||
      !(Number(vpRect.height) > 0)
    ) {
      return;
    }
    const navHeight = Number(rail.clientHeight) > 0 ? Number(rail.clientHeight) : Number(navRect.height) || 0;
    const bb = Number(vpRect.bottom) - (Number(navRect.top) + navHeight / 2);
    const maxListHeight =
      navHeight > 0
        ? Math.max(
            1,
            Math.min(
              navHeight - 48,
              Math.round(navHeight * 0.45),
              400,
              Math.floor((bb - 32) * 2)
            )
          )
        : 0;
    const tooShort = maxListHeight > 0 && maxListHeight < 104;
    const fits = Number(colRect.left) - Number(navRect.right) >= 40;
    const visible = fits && !tooShort;

    setAttr(rail, "data-fits", fits ? "true" : "false");
    if (tooShort) {
      setAttr(rail, "data-too-short", "true");
    } else {
      delAttr(rail, "data-too-short");
    }
    setAttr(rail, "aria-hidden", visible ? "false" : "true");
    if (listEl && listEl.style && maxListHeight > 0) {
      listEl.style.maxHeight = maxListHeight + "px";
    }
    if (!visible) {
      hideConversationNavigatorCard();
    }
  }

  function scheduleConversationNavigatorFits() {
    if (typeof requestAnimationFrame !== "function") {
      syncConversationNavigatorFits();
      return;
    }
    if (convoNavFitRafId) return;
    convoNavFitRafId = requestAnimationFrame(() => {
      convoNavFitRafId = 0;
      syncConversationNavigatorFits();
    });
  }

  function ensureConversationNavigatorResizeObserver() {
    if (convoNavResizeObserver || typeof ResizeObserver !== "function") return;
    const rail = $("cx-conversation-navigator");
    const vp = $("cx-stream-viewport");
    if (!rail || !vp) return;
    const col =
      (typeof vp.querySelector === "function" ? vp.querySelector(".cx-stream-column") : null) ||
      vp.firstElementChild ||
      null;
    try {
      convoNavResizeObserver = new ResizeObserver(() => {
        scheduleConversationNavigatorFits();
      });
      convoNavResizeObserver.observe(rail);
      convoNavResizeObserver.observe(vp);
      if (col) convoNavResizeObserver.observe(col);
    } catch (_) {
      convoNavResizeObserver = null;
    }
  }

  function showConversationNavigatorCard(dotBtn) {
    const rail = $("cx-conversation-navigator");
    const card = $("cx-convo-nav-card");
    const textEl = $("cx-convo-nav-card-text");
    const idxEl = $("cx-convo-nav-card-index");
    const timeEl = $("cx-convo-nav-card-time");
    if (!rail || !card || !dotBtn) return;
    const getAttr = (el, k) => (el && typeof el.getAttribute === "function" ? String(el.getAttribute(k) || "") : "");
    if (getAttr(rail, "data-fits") === "false" || getAttr(rail, "data-too-short") === "true") {
      hideConversationNavigatorCard();
      return;
    }
    if (textEl) textEl.textContent = getAttr(dotBtn, "data-nav-snippet");
    if (idxEl) idxEl.textContent = getAttr(dotBtn, "data-nav-index");
    if (timeEl) timeEl.textContent = getAttr(dotBtn, "data-nav-time");
    if (card.classList && typeof card.classList.remove === "function") card.classList.remove("hidden");
    if (typeof card.setAttribute === "function") card.setAttribute("aria-hidden", "false");
    if (typeof rail.getBoundingClientRect === "function" && typeof dotBtn.getBoundingClientRect === "function" && card.style) {
      const rr = rail.getBoundingClientRect();
      const dr = dotBtn.getBoundingClientRect();
      if (rr && dr && rr.height > 0) {
        const rawTop = dr.top + dr.height / 2 - rr.top;
        const clampedTop = Math.max(44, Math.min(rr.height - 44, Math.round(rawTop)));
        card.style.top = clampedTop + "px";
      }
    }
  }

  function syncConversationNavigatorDots(turns, activeIdx) {
    const rail = $("cx-conversation-navigator");
    const listEl = $("cx-conversation-navigator-list");
    if (!rail || !listEl) return;
    const setAttr = (el, k, v) => {
      if (el && typeof el.setAttribute === "function") el.setAttribute(k, v);
    };
    const getAttr = (el, k) => (el && typeof el.getAttribute === "function" ? el.getAttribute(k) : null);
    const delAttr = (el, k) => {
      if (el && typeof el.removeAttribute === "function") el.removeAttribute(k);
    };
    const total = Array.isArray(turns) ? turns.length : 0;
    if (total === 0) {
      if (rail.classList && typeof rail.classList.add === "function") rail.classList.add("hidden");
      setAttr(rail, "data-turn-count", "0");
      delAttr(rail, "data-fits");
      delAttr(rail, "data-too-short");
      setAttr(rail, "aria-hidden", "true");
      if (listEl.innerHTML !== "") listEl.innerHTML = "";
      delAttr(listEl, "data-nav-sig");
      hideConversationNavigatorCard();
      return;
    }
    if (rail.classList && typeof rail.classList.remove === "function") rail.classList.remove("hidden");
    ensureConversationNavigatorResizeObserver();
    setAttr(rail, "data-turn-count", String(total));
    const isEn = resolveEffectiveUILang() === "en";
    setAttr(rail, "aria-label", isEn ? "Conversation turns" : "对话轮次");

    const sigParts = [String(total), isEn ? "en" : "zh"];
    const metas = [];
    for (let i = 0; i < total; i++) {
      const m = getTurnPreviewMeta(turns[i], i, total);
      metas.push(m);
      sigParts.push(m.text + "|" + m.indexLabel + "|" + m.timeLabel);
    }
    const nextSig = sigParts.join("\u001f");
    if (getAttr(listEl, "data-nav-sig") !== nextSig && typeof document !== "undefined" && typeof document.createElement === "function") {
      setAttr(listEl, "data-nav-sig", nextSig);
      listEl.innerHTML = "";
      for (let i = 0; i < total; i++) {
        const li = document.createElement("li");
        li.className = "cx-convo-nav-item";
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "cx-convo-nav-dot-btn";
        setAttr(btn, "data-testid", "conversation-navigator-turn");
        setAttr(btn, "data-turn-index", String(i));
        setAttr(btn, "aria-label", metas[i].ariaLabel);
        setAttr(btn, "data-nav-snippet", metas[i].text);
        setAttr(btn, "data-nav-index", metas[i].indexLabel);
        setAttr(btn, "data-nav-time", metas[i].timeLabel);
        const dot = document.createElement("span");
        dot.className = "cx-convo-nav-dot";
        setAttr(dot, "aria-hidden", "true");
        if (typeof btn.appendChild === "function") btn.appendChild(dot);
        if (typeof li.appendChild === "function") li.appendChild(btn);
        if (typeof listEl.appendChild === "function") listEl.appendChild(li);
      }
    }

    const activeZero = Math.max(0, Math.min(total - 1, (activeIdx || total) - 1));
    const dotBtns = typeof listEl.querySelectorAll === "function"
      ? Array.from(listEl.querySelectorAll('[data-testid="conversation-navigator-turn"]') || [])
      : [];
    let activeBtn = null;
    for (let i = 0; i < dotBtns.length; i++) {
      const b = dotBtns[i];
      const isCur = i === activeZero;
      if (isCur) {
        setAttr(b, "aria-current", "true");
        setAttr(b, "data-active", "true");
        setAttr(b, "tabindex", "0");
        activeBtn = b;
      } else {
        delAttr(b, "aria-current");
        delAttr(b, "data-active");
        setAttr(b, "tabindex", "-1");
      }
    }
    if (activeBtn && Number(listEl.scrollHeight) > Number(listEl.clientHeight)) {
      const btnTop = Number(activeBtn.offsetTop) || activeZero * 11;
      const btnBottom = btnTop + (Number(activeBtn.offsetHeight) || 11);
      const curTop = Number(listEl.scrollTop) || 0;
      const visH = Number(listEl.clientHeight) || 0;
      if (btnTop < curTop) {
        listEl.scrollTop = btnTop;
      } else if (btnBottom > curTop + visH) {
        listEl.scrollTop = Math.max(0, btnBottom - visH);
      }
    }
    syncConversationNavigatorFits();
    scheduleConversationNavigatorFits();
  }

  function countTurnToolCalls(turnObj) {
    if (!turnObj || !Array.isArray(turnObj.items)) return 0;
    let count = 0;
    for (let i = 0; i < turnObj.items.length; i++) {
      const it = turnObj.items[i];
      if (!it || typeof it !== "object") continue;
      const t = String(it.type || "");
      if (
        t === "commandExecution" ||
        t === "fileChange" ||
        t === "mcpToolCall" ||
        t === "dynamicToolCall" ||
        t === "collabAgentToolCall" ||
        t === "webSearch" ||
        t === "imageView" ||
        t === "imageGeneration"
      ) {
        count += 1;
      }
    }
    return count;
  }

  function formatTurnNavFullLabel(cur, total) {
    const isEn = resolveEffectiveUILang() === "en";
    return isEn ? cur + " / " + total : "第 " + cur + "/" + total + " 轮";
  }

  function formatTurnOutlineTip(cur, total) {
    const isEn = resolveEffectiveUILang() === "en";
    return isEn
      ? "Turn " + cur + " of " + total + " · Conversation Outline"
      : "第 " + cur + "/" + total + " 轮 · 点击展开对话大纲";
  }

  function closeTurnOutlinePopover(opts) {
    state.outlineOpen = false;
    if (opts && opts.clearFilter) {
      state.outlineFilter = "";
      const filterInp = $("cx-outline-filter");
      if (filterInp) filterInp.value = "";
    }
    const pop = $("cx-outline-popover");
    if (pop) {
      if (pop.classList) {
        pop.classList.remove("is-open");
        pop.classList.add("hidden");
      }
      if (typeof pop.setAttribute === "function") pop.setAttribute("aria-hidden", "true");
    }
    const outlineBtn = $("cx-turn-outline-btn");
    if (outlineBtn) {
      if (outlineBtn.classList) outlineBtn.classList.remove("active");
      if (typeof outlineBtn.setAttribute === "function") outlineBtn.setAttribute("aria-expanded", "false");
    }
  }

  function positionTurnOutlinePopover() {
    const pop = $("cx-outline-popover");
    const anchor = $("cx-turn-outline-btn");
    if (!pop || !anchor || !state.outlineOpen) return;
    if (typeof anchor.getBoundingClientRect !== "function" || typeof window === "undefined") return;
    const r = anchor.getBoundingClientRect();
    const dockEl = $("cx-composer-dock");
    const dockRect = dockEl && typeof dockEl.getBoundingClientRect === "function" ? dockEl.getBoundingClientRect() : null;
    const groupEl = $("cx-turn-nav-group");
    const groupRect = groupEl && typeof groupEl.getBoundingClientRect === "function" ? groupEl.getBoundingClientRect() : null;
    const winW = Math.max(320, Number(window.innerWidth) || 1280);
    const winH = Math.max(320, Number(window.innerHeight) || 800);
    const topEdge = dockRect && dockRect.top > 0 ? dockRect.top : r.top;
    const topSafeMargin = 54;
    const spaceAbove = Math.floor(topEdge - topSafeMargin - 8);
    const spaceBelow = Math.floor(winH - r.bottom - 18);
    const openUpward = spaceAbove >= 220 || spaceAbove >= spaceBelow;
    const maxH = Math.max(220, openUpward ? spaceAbove : spaceBelow);
    const popW = Math.min(winW - 16, Math.ceil(Number(pop.offsetWidth) || 380));
    const alignRight =
      dockRect && dockRect.right > 0
        ? dockRect.right
        : groupRect && groupRect.right > 0
          ? groupRect.right
          : r.right;
    const leftPos = Math.max(8, Math.min(winW - popW - 8, alignRight - popW));
    if (pop.style) {
      pop.style.left = Math.round(leftPos) + "px";
      pop.style.right = "auto";
      if (openUpward) {
        const bottomGap = Math.max(8, winH - topEdge + 8);
        pop.style.bottom = Math.round(bottomGap) + "px";
        pop.style.top = "auto";
      } else {
        pop.style.top = Math.round(r.bottom + 8) + "px";
        pop.style.bottom = "auto";
      }
      pop.style.maxHeight = Math.round(maxH) + "px";
    }
    if (typeof pop.setAttribute === "function") {
      pop.setAttribute("data-pop-dir", openUpward ? "up" : "down");
    }
  }

  function renderTurnOutlinePopover(opts) {
    const pop = $("cx-outline-popover");
    const listEl = $("cx-outline-list");
    const outlineBtn = $("cx-turn-outline-btn");
    if (!pop || !listEl) return;
    if (!state.outlineOpen) {
      closeTurnOutlinePopover();
      return;
    }
    const turns = getTurnElementsList();
    const total = turns.length;
    if (total === 0) {
      closeTurnOutlinePopover();
      return;
    }
    const wasOpen = Boolean(pop.classList && pop.classList.contains("is-open") && !pop.classList.contains("hidden"));
    const isEn = resolveEffectiveUILang() === "en";
    const titleEl = $("cx-outline-title");
    if (titleEl) titleEl.textContent = uiText("outlineTitle");
    const countBadgeEl = $("cx-outline-count");
    if (countBadgeEl) countBadgeEl.textContent = "(" + total + ")";
    const topLabelEl = $("cx-outline-top-label");
    if (topLabelEl) topLabelEl.textContent = uiText("outlineJumpTop");
    const botLabelEl = $("cx-outline-bottom-label");
    if (botLabelEl) botLabelEl.textContent = uiText("outlineJumpBottom");
    const filterInp = $("cx-outline-filter");
    if (filterInp) {
      filterInp.placeholder = uiText("outlineFilterPlaceholder");
      if (
        (typeof document === "undefined" || document.activeElement !== filterInp) &&
        filterInp.value !== (state.outlineFilter || "")
      ) {
        filterInp.value = state.outlineFilter || "";
      }
    }
    if (outlineBtn) {
      if (outlineBtn.classList) outlineBtn.classList.add("active");
      if (typeof outlineBtn.setAttribute === "function") outlineBtn.setAttribute("aria-expanded", "true");
    }

    const q = String(state.outlineFilter || "").trim().toLowerCase();
    const qNum = q.replace(/^#/, "");
    const td = state.activeThread;
    const threadTurns = td && Array.isArray(td.turns) ? td.turns : [];
    const activeTurnNum = Math.max(1, Math.min(total, state.turnNavIndex || total));
    const entries = [];
    for (let i = 0; i < total; i++) {
      const turnEl = turns[i];
      const meta = getTurnPreviewMeta(turnEl, i, total);
      const turnId =
        turnEl && typeof turnEl.getAttribute === "function" ? String(turnEl.getAttribute("data-turn-id") || "") : "";
      const turnObj =
        (turnId ? threadTurns.find((t) => t && t.id === turnId) : null) || threadTurns[i] || null;
      const toolCount = countTurnToolCalls(turnObj);
      const rawModel = String((turnObj && (turnObj.model || turnObj.modelName)) || "").trim();
      const metaParts = [];
      if (rawModel) {
        metaParts.push(rawModel.replace(/\s*\([^)]*\)/g, ""));
      }
      if (toolCount > 0) {
        metaParts.push(isEn ? toolCount + (toolCount === 1 ? " tool" : " tools") : toolCount + " 次工具");
      } else if (meta.timeLabel) {
        metaParts.push(meta.timeLabel);
      }
      const turnIndex = i + 1;
      if (
        !q ||
        String(meta.text || "").toLowerCase().includes(q) ||
        String(turnIndex) === qNum ||
        metaParts.join(" · ").toLowerCase().includes(q)
      ) {
        entries.push({
          turnIndex,
          active: turnIndex === activeTurnNum,
          summary: meta.text,
          metaInfo: metaParts.join(" · "),
        });
      }
    }

    const prevScroll = Number(listEl.scrollTop) || 0;
    listEl.innerHTML = "";
    if (typeof document !== "undefined" && typeof document.createElement === "function") {
      if (entries.length === 0) {
        const emptyEl = document.createElement("div");
        emptyEl.className = "cx-outline-empty";
        emptyEl.textContent = uiText("outlineNoTurns");
        if (typeof listEl.appendChild === "function") listEl.appendChild(emptyEl);
      } else {
        for (let i = 0; i < entries.length; i++) {
          const item = entries[i];
          const row = document.createElement("button");
          row.type = "button";
          row.className = "cx-outline-item" + (item.active ? " active" : "");
          if (typeof row.setAttribute === "function") {
            row.setAttribute("data-turn-jump", String(item.turnIndex));
          }
          const metaRow = document.createElement("div");
          metaRow.className = "cx-outline-item-meta";
          const numSpan = document.createElement("span");
          numSpan.className = "cx-outline-item-num";
          numSpan.textContent = "#" + item.turnIndex;
          const infoSpan = document.createElement("span");
          infoSpan.className = "cx-outline-item-info";
          infoSpan.textContent = item.metaInfo;
          if (typeof metaRow.appendChild === "function") {
            metaRow.appendChild(numSpan);
            metaRow.appendChild(infoSpan);
          }
          const textDiv = document.createElement("div");
          textDiv.className = "cx-outline-item-text";
          textDiv.textContent = item.summary;
          if (typeof row.appendChild === "function") {
            row.appendChild(metaRow);
            row.appendChild(textDiv);
          }
          row.addEventListener("click", () => {
            closeTurnOutlinePopover();
            jumpToTurnIndex(item.turnIndex);
          });
          if (typeof listEl.appendChild === "function") listEl.appendChild(row);
        }
      }
    }
    if (opts && opts.preserveScroll) {
      listEl.scrollTop = prevScroll;
    }

    if (pop.classList) pop.classList.remove("hidden");
    if (typeof pop.setAttribute === "function") pop.setAttribute("aria-hidden", "false");
    positionTurnOutlinePopover();

    const centerActiveRow = () => {
      if (!listEl || typeof listEl.querySelector !== "function") return;
      const activeRow = listEl.querySelector(".cx-outline-item.active");
      if (!activeRow || typeof listEl.getBoundingClientRect !== "function" || typeof activeRow.getBoundingClientRect !== "function") {
        return;
      }
      const lr = listEl.getBoundingClientRect();
      const rr = activeRow.getBoundingClientRect();
      if (!lr || lr.height <= 0) return;
      const targetTop = (Number(listEl.scrollTop) || 0) + (rr.top - lr.top) - Math.max(0, (lr.height - rr.height) / 2);
      const maxTop = Math.max(0, (Number(listEl.scrollHeight) || 0) - (Number(listEl.clientHeight) || 0));
      listEl.scrollTop = Math.max(0, Math.min(maxTop, Math.round(targetTop)));
    };

    if (!wasOpen) {
      if (pop.classList) pop.classList.add("is-open");
      scheduleNextFrame(() => {
        if (!state.outlineOpen) return;
        positionTurnOutlinePopover();
        if (!q) centerActiveRow();
      });
    }
  }

  function toggleTurnOutlinePopover() {
    if (state.outlineOpen) {
      closeTurnOutlinePopover();
      return;
    }
    const turns = getTurnElementsList();
    if (turns.length === 0) return;
    if (typeof window !== "undefined" && window.AgySelect && typeof window.AgySelect.closeAll === "function") {
      try {
        window.AgySelect.closeAll();
      } catch (_) {}
    }
    state.outlineOpen = true;
    renderTurnOutlinePopover();
  }

  function syncTurnNavigatorState(opts) {
    const nav = $("cx-turn-nav-group");
    const countEl = $("cx-turn-nav-count");
    const fullLabelEl = $("cx-turn-nav-label-full");
    const outlineBtn = $("cx-turn-outline-btn");
    const prevBtn = $("cx-turn-prev-btn");
    const nextBtn = $("cx-turn-next-btn");
    const turns = getTurnElementsList();
    const total = turns.length;
    if (total === 0) {
      if (nav) nav.classList.add("hidden");
      state.turnNavIndex = 0;
      if (state.outlineOpen) closeTurnOutlinePopover();
      syncConversationNavigatorDots(turns, 0);
      return;
    }
    if (nav) nav.classList.remove("hidden");
    if (opts && opts.pinToEnd) {
      state.turnNavIndex = total;
    } else if (state.turnNavIndex < 1 || state.turnNavIndex > total) {
      state.turnNavIndex = total;
    }
    if (countEl) countEl.textContent = state.turnNavIndex + "/" + total;
    if (fullLabelEl) fullLabelEl.textContent = formatTurnNavFullLabel(state.turnNavIndex, total);
    if (outlineBtn) {
      const tipText = formatTurnOutlineTip(state.turnNavIndex, total);
      setTip(outlineBtn, tipText);
      if (typeof outlineBtn.setAttribute === "function") {
        outlineBtn.setAttribute("aria-label", tipText);
        outlineBtn.setAttribute("aria-expanded", state.outlineOpen ? "true" : "false");
      }
      if (outlineBtn.classList) outlineBtn.classList.toggle("active", Boolean(state.outlineOpen));
    }
    if (prevBtn) prevBtn.disabled = total <= 1 || state.turnNavIndex <= 1;
    if (nextBtn) nextBtn.disabled = total <= 1 || state.turnNavIndex >= total;
    syncConversationNavigatorDots(turns, state.turnNavIndex);
    if (state.outlineOpen) {
      renderTurnOutlinePopover({ preserveScroll: true });
    }
  }

  function syncTurnNavFromScroll() {
    if (Date.now() < (state.turnNavJumpLockUntil || 0)) return;
    const vp = $("cx-stream-viewport");
    const turns = getTurnElementsList();
    const total = turns.length;
    if (!vp || total === 0) return;
    const dist = getStreamBottomDistance(vp);
    if (dist <= STICK_TO_BOTTOM_THRESHOLD_PX) {
      if (state.turnNavIndex !== total) {
        state.turnNavIndex = total;
        syncTurnNavigatorState();
      }
      return;
    }
    if (typeof vp.getBoundingClientRect !== "function") return;
    const vpRect = vp.getBoundingClientRect();
    if (!vpRect || vpRect.height <= 0) return;
    const probeY = vpRect.top + Math.min(120, vpRect.height * 0.35);
    let activeIdx = 1;
    for (let i = 0; i < total; i++) {
      const el = turns[i];
      if (!el || typeof el.getBoundingClientRect !== "function") continue;
      const r = el.getBoundingClientRect();
      if (r.top <= probeY) {
        activeIdx = i + 1;
      } else {
        break;
      }
    }
    if (state.turnNavIndex !== activeIdx) {
      state.turnNavIndex = activeIdx;
      syncTurnNavigatorState();
    }
  }

  function scrollElementWithinStreamViewport(target, blockMode) {
    const vp = $("cx-stream-viewport");
    if (!vp || !target || target.id === "sub") return;
    if (typeof vp.getBoundingClientRect !== "function" || typeof target.getBoundingClientRect !== "function") return;
    const vpRect = vp.getBoundingClientRect();
    const tRect = target.getBoundingClientRect();
    if (!vpRect || !tRect) return;
    const curTop = Number(vp.scrollTop) || 0;
    const relTop = tRect.top - vpRect.top;
    let nextTop = curTop + relTop - 12;
    if (blockMode === "center" && Number(vp.clientHeight) > 0) {
      nextTop = curTop + relTop - Math.max(12, (vp.clientHeight - (tRect.height || 0)) / 2);
    }
    const maxTop = Math.max(0, (Number(vp.scrollHeight) || 0) - (Number(vp.clientHeight) || 0));
    const clampedTop = Math.max(0, Math.min(maxTop, Math.round(nextTop)));
    const atBottom = maxTop - clampedTop <= STICK_TO_BOTTOM_THRESHOLD_PX;
    state.scrollPinnedBottom = atBottom;
    if (!atBottom) streamAutoFollowQueued = false;
    streamProgrammaticScrollDepth += 1;
    streamProgrammaticTargetTop = clampedTop;
    try {
      if (typeof vp.scrollTo === "function") {
        vp.scrollTo({ top: clampedTop, behavior: "smooth" });
      } else {
        vp.scrollTop = clampedTop;
      }
      streamLastObservedScrollTop = clampedTop;
    } finally {
      streamProgrammaticScrollDepth = Math.max(0, streamProgrammaticScrollDepth - 1);
    }
    syncScrollBottomButtonVisibility();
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

  function highlightTurnElement(turnEl) {
    if (!turnEl) return;
    const userRow =
      typeof turnEl.querySelector === "function" ? turnEl.querySelector(".cx-user-row") : null;
    const targetEl = userRow || turnEl;
    if (!targetEl || !targetEl.classList) return;
    clearJumpHighlight();
    activeJumpHighlightEl = targetEl;
    targetEl.classList.remove("is-fading");
    targetEl.classList.add("mgy-turn-jump-highlight");
    activeJumpHighlightFadeTimer = setTimeout(() => {
      activeJumpHighlightFadeTimer = null;
      if (activeJumpHighlightEl === targetEl && targetEl.classList) {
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

  function jumpToTurnIndex(targetOneBased) {
    const turns = getTurnElementsList();
    if (turns.length === 0) return;
    const nextIdx = Math.max(1, Math.min(turns.length, Number(targetOneBased) || turns.length));
    state.turnNavIndex = nextIdx;
    state.turnNavJumpLockUntil = Date.now() + 500;
    syncTurnNavigatorState();
    const target = turns[nextIdx - 1];
    if (target) {
      scrollElementWithinStreamViewport(target, "start");
      highlightTurnElement(target);
    }
  }

  function jumpToTurnOffset(delta) {
    const turns = getTurnElementsList();
    if (turns.length === 0) return;
    jumpToTurnIndex((state.turnNavIndex || turns.length) + delta);
  }

  function collectActiveThreadLightboxItems(clickedEl) {
    const msgScope =
      (clickedEl &&
        findClosestNode(clickedEl, (n) => {
          if (!n || !n.className) return false;
          const cls = String(n.className);
          return (
            cls.includes("cx-user-images") ||
            cls.includes("cx-user-bubble") ||
            cls.includes("cx-agent-prose") ||
            cls.includes("cx-agent-block") ||
            cls.includes("cx-md-body")
          );
        })) ||
      (clickedEl && clickedEl.parentElement) ||
      null;
    const scopeCls = msgScope ? String(msgScope.className || "") : "";
    const selector = scopeCls.includes("cx-md-body")
      ? "[data-lightbox-src], img"
      : "[data-lightbox-src], .cx-md-body img";
    const rawNodes =
      msgScope && typeof msgScope.querySelectorAll === "function"
        ? Array.from(msgScope.querySelectorAll(selector) || [])
        : [];
    const candidates = [];
    const seenNodes = new Set();
    for (let i = 0; i < rawNodes.length; i++) {
      const node = rawNodes[i];
      if (!node || seenNodes.has(node)) continue;
      seenNodes.add(node);
      const src =
        (typeof node.getAttribute === "function" && (node.getAttribute("data-lightbox-src") || node.getAttribute("src"))) ||
        "";
      if (!src) continue;
      if (typeof node.getAttribute === "function" && !node.getAttribute("data-lightbox-src")) {
        const w = Number(node.naturalWidth || node.width || 0);
        const h = Number(node.naturalHeight || node.height || 0);
        if ((w > 0 && w < 32) && (h > 0 && h < 32)) continue;
      }
      const name =
        (typeof node.getAttribute === "function" &&
          (node.getAttribute("data-lightbox-name") || node.getAttribute("alt"))) ||
        "image";
      candidates.push({ node, src, title: name, filename: name });
    }
    if (clickedEl && !seenNodes.has(clickedEl)) {
      const fallbackSrc =
        (typeof clickedEl.getAttribute === "function" &&
          (clickedEl.getAttribute("data-lightbox-src") || clickedEl.getAttribute("src"))) ||
        "";
      if (fallbackSrc) {
        const fallbackName =
          (typeof clickedEl.getAttribute === "function" &&
            (clickedEl.getAttribute("data-lightbox-name") || clickedEl.getAttribute("alt"))) ||
          "image";
        candidates.push({ node: clickedEl, src: fallbackSrc, title: fallbackName, filename: fallbackName });
      }
    }
    let idx = candidates.findIndex((c) => c.node === clickedEl);
    if (idx < 0 && clickedEl && typeof clickedEl.getAttribute === "function") {
      const clickedSrc = clickedEl.getAttribute("data-lightbox-src") || clickedEl.getAttribute("src") || "";
      if (clickedSrc) {
        idx = candidates.findIndex((c) => c.src === clickedSrc);
      }
    }
    return {
      items: candidates.map((c) => ({ src: c.src, title: c.title, filename: c.filename })),
      index: Math.max(0, idx),
    };
  }

  // ---- Right Split Aux Pane (#cx-right-rail: Review / Files / Artifacts) ----
  function collectSessionFileChanges() {
    const out = [];
    const td = state.activeThread;
    const turns = td && Array.isArray(td.turns) ? td.turns : [];
    turns.forEach((turn, tIdx) => {
      const items = Array.isArray(turn && turn.items) ? turn.items : [];
      items.forEach((it) => {
        if (it && it.type === "fileChange") {
          const sum = extractFileChangesSummary(it, turn.diff);
          out.push({
            id: turn.id + ":" + it.id,
            turnIndex: tIdx + 1,
            title: sum.title,
            diffText: sum.diffText,
            additions: sum.additions,
            deletions: sum.deletions,
          });
        }
      });
    });
    return out;
  }

  function collectSessionArtifacts() {
    const images = [];
    const plans = [];
    const commands = [];
    const td = state.activeThread;
    const msgNodeId = String(
      (td && td.nodeId) || state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId) || ""
    ).trim();
    const nodeSuffix =
      msgNodeId && (state.hasMultiNode || msgNodeId !== "local")
        ? "&node=" + encodeURIComponent(msgNodeId)
        : "";
    const turns = td && Array.isArray(td.turns) ? td.turns : [];
    turns.forEach((turn) => {
      const items = Array.isArray(turn && turn.items) ? turn.items : [];
      items.forEach((it) => {
        if (!it || !it.id) return;
        if (it.type === "userMessage") {
          const payload = extractUserMessagePayload(it);
          payload.images.forEach((p) => {
            const src = "/api/v1/files/raw?path=" + encodeURIComponent(p) + nodeSuffix;
            const fname = String(p || "").split("/").pop() || "image";
            images.push({ src, title: fname, filename: fname, itemId: it.id });
          });
        } else if (it.type === "plan") {
          plans.push({
            itemId: it.id,
            title: uiText("railArtifacts") + " · Plan",
            detail: String(it.text || "").trim(),
          });
        } else if (it.type === "commandExecution") {
          commands.push({
            itemId: it.id,
            command: String(it.command || "(shell command)"),
            exitCode: it.exitCode,
            status: it.status,
          });
        }
      });
    });
    state.attachments.forEach((att) => {
      if (att && att.kind === "image" && att.gatewayPath) {
        const src = "/api/v1/files/raw?path=" + encodeURIComponent(att.gatewayPath) + nodeSuffix;
        images.push({
          src,
          title: att.filename || "image",
          filename: att.filename || "image",
          itemId: "",
        });
      }
    });
    return { images, plans, commands };
  }

  function syncRightRailIndicatorDot() {
    const sessionChanges = collectSessionFileChanges();
    const gitFiles =
      state.liveGitStatus && Array.isArray(state.liveGitStatus.files)
        ? state.liveGitStatus.files
        : [];
    const totalReview = sessionChanges.length + gitFiles.length;
    const dot = $("cx-rail-change-dot");
    if (dot) dot.classList.toggle("hidden", totalReview === 0);
    const revCount = $("cx-rail-review-count");
    if (revCount) revCount.textContent = totalReview > 0 ? String(totalReview) : "";
    const arts = collectSessionArtifacts();
    const artTotal = arts.images.length + arts.plans.length + arts.commands.length;
    const artCount = $("cx-rail-artifacts-count");
    if (artCount) artCount.textContent = artTotal > 0 ? String(artTotal) : "";
  }

  function syncRightRailVisibilityDOM() {
    const split = $("cx-aux-split");
    const rail = $("cx-right-rail");
    const sash = $("cx-split-sash");
    const backdrop = $("cx-rail-backdrop");
    const toggleBtn = $("cx-right-rail-toggle");
    const maxBtn = $("cx-rail-maximize-btn");
    if (!rail || !split) return;

    rail.classList.toggle("hidden", !state.railOpen);
    split.classList.toggle("is-split-open", state.railOpen);
    split.classList.toggle("is-rail-maximized", Boolean(state.railOpen && state.railMaximized));
    if (sash) {
      sash.classList.toggle("hidden", !state.railOpen || state.railMaximized || isMobileViewport());
    }
    if (backdrop) {
      backdrop.classList.toggle("hidden", !(state.railOpen && isMobileViewport()));
    }
    if (toggleBtn) {
      toggleBtn.classList.toggle("is-active", state.railOpen);
      toggleBtn.setAttribute("aria-expanded", String(state.railOpen));
    }
    if (maxBtn) {
      maxBtn.classList.toggle("is-active", state.railMaximized);
      maxBtn.setAttribute("aria-pressed", String(state.railMaximized));
    }
    scheduleConversationNavigatorFits();
  }

  function openRightRail(tabName) {
    if (tabName) state.railTab = tabName;
    state.railOpen = true;
    if (state.mainMaximized) {
      toggleMainFullscreen(false);
    }
    syncRightRailVisibilityDOM();
    syncRightRailTabButtons();
    renderRightRailActiveTab(true);
  }

  function closeRightRail() {
    state.railOpen = false;
    state.railMaximized = false;
    syncRightRailVisibilityDOM();
  }

  function toggleRightRail() {
    if (state.railOpen) closeRightRail();
    else openRightRail(state.railTab || "review");
  }

  function toggleRightRailMaximize() {
    if (!state.railOpen) return;
    state.railMaximized = !state.railMaximized;
    syncRightRailVisibilityDOM();
  }

  function syncRightRailTabButtons() {
    const active = state.railTab || "review";
    if (typeof document !== "undefined" && document && typeof document.querySelectorAll === "function") {
      const tabs = document.querySelectorAll("[data-rail-tab]") || [];
      Array.from(tabs).forEach((btn) => {
        const t = btn.getAttribute && btn.getAttribute("data-rail-tab");
        const isAct = t === active;
        if (btn.classList) btn.classList.toggle("is-active", isAct);
        if (btn.setAttribute) btn.setAttribute("aria-selected", String(isAct));
      });
    }
    const pRev = $("cx-rail-panel-review");
    const pFiles = $("cx-rail-panel-files");
    const pArt = $("cx-rail-panel-artifacts");
    if (pRev) pRev.classList.toggle("hidden", active !== "review");
    if (pFiles) pFiles.classList.toggle("hidden", active !== "files");
    if (pArt) pArt.classList.toggle("hidden", active !== "artifacts");
  }

  function switchRightRailTab(tabName) {
    state.railTab = tabName || "review";
    if (!state.railOpen) {
      openRightRail(state.railTab);
      return;
    }
    syncRightRailTabButtons();
    renderRightRailActiveTab(true);
  }

  function onWorkspaceOrThreadSwitched() {
    state.railReqGen += 1;
    state.railGitStatus = null;
    state.railGitDiffCache.clear();
    state.railExpandedGitDiffs.clear();
    state.railExpandedTreeDirs.clear();
    state.railTreeCache.clear();
    state.railActiveFile = null;
    const viewer = $("cx-rail-file-viewer");
    const treeBox = $("cx-rail-files-tree");
    if (viewer) {
      viewer.classList.add("hidden");
      clearElementChildren(viewer);
    }
    if (treeBox) {
      treeBox.classList.remove("hidden");
      clearElementChildren(treeBox);
    }
    refreshLiveWorkspaceGitStatus();
    syncRightRailIndicatorDot();
    if (state.railOpen) {
      renderRightRailActiveTab(true);
    }
  }

  function renderRightRailActiveTab(fetchRemote) {
    syncRightRailIndicatorDot();
    const tab = state.railTab || "review";
    if (tab === "review") {
      renderRailReviewTab(Boolean(fetchRemote));
    } else if (tab === "files") {
      renderRailFilesTab(Boolean(fetchRemote));
    } else if (tab === "artifacts") {
      renderRailArtifactsTab();
    }
  }

  async function renderRailReviewTab(fetchRemote) {
    const box = $("cx-rail-review-content");
    if (!box) return;
    const myGen = state.railReqGen;
    const cwd = currentEffectiveWorkspaceCwd();
    const targetNode = currentTargetCodexNodeId();
    const isEn = resolveEffectiveUILang() === "en";

    if (fetchRemote && cwd && !isNoProjectCwd(cwd)) {
      const request = ++state.railGitRequest;
      const current = () => myGen === state.railReqGen && request === state.railGitRequest &&
        targetNode === currentTargetCodexNodeId() && cwd === currentEffectiveWorkspaceCwd();
      try {
        const st = await apiFetch(withNodeQuery("/gateway/git/status", targetNode), {
          method: "POST",
          body: { workspaceUri: localPathToFileURI(cwd) },
        });
        if (!current()) return;
        if (!Array.isArray(st?.files) && st?.clean !== true) throw new Error(isEn ? "Invalid Git status" : "Git 状态数据无效");
        state.railGitStatus = st;
        state.liveGitStatus = state.railGitStatus;
        syncComposerNodeAndBranchContext();
        syncRightRailIndicatorDot();
      } catch (err) {
        if (!current()) return;
        state.railGitStatus = null;
        state.liveGitStatus = null;
        syncComposerNodeAndBranchContext();
        syncRightRailIndicatorDot();
        showToast((isEn ? "Unable to read Git status: " : "读取 Git 状态失败：") + err.message, true);
      }
    }

    if (myGen !== state.railReqGen) return;
    clearElementChildren(box);

    // Upper Section: Session fileChange items
    const sessionChanges = collectSessionFileChanges();
    const sHdr = document.createElement("div");
    sHdr.className = "cx-rail-section-hdr";
    sHdr.textContent = isEn
      ? "Session File Changes (" + sessionChanges.length + ")"
      : "当前会话变更 (" + sessionChanges.length + ")";
    box.appendChild(sHdr);

    if (sessionChanges.length === 0) {
      const emptyS = document.createElement("div");
      emptyS.className = "cx-threads-empty";
      emptyS.textContent = isEn ? "No file edits recorded in this thread yet." : "当前会话暂无文件变更记录";
      box.appendChild(emptyS);
    } else {
      sessionChanges.forEach((sc) => {
        const card = document.createElement("div");
        card.className = "cx-rail-file-card";
        const rowBtn = document.createElement("button");
        rowBtn.type = "button";
        rowBtn.className = "cx-rail-file-row";
        rowBtn.innerHTML =
          '<span class="cx-rail-file-path">' +
          escapeHTML(sc.title) +
          "</span>" +
          '<span class="cx-turn-diff-stats"><span class="cx-diff-stat-add">+' +
          sc.additions +
          '</span><span class="cx-diff-stat-del">-' +
          sc.deletions +
          "</span></span>";
        const diffBox = document.createElement("div");
        diffBox.className = "cx-diff-box";
        renderDiffLines(diffBox, sc.diffText);
        rowBtn.addEventListener("click", () => {
          diffBox.classList.toggle("hidden");
        });
        card.append(rowBtn, diffBox);
        box.appendChild(card);
      });
    }

    // Lower Section: Live Workspace Git Status & On-Demand Git Diff
    const gitFiles =
      state.railGitStatus && Array.isArray(state.railGitStatus.files)
        ? state.railGitStatus.files
        : [];
    if (cwd && !isNoProjectCwd(cwd) && (!state.railGitStatus || (!gitFiles.length && state.railGitStatus.clean === false))) return;
    const gHdr = document.createElement("div");
    gHdr.className = "cx-rail-section-hdr";
    const branchLabel =
      state.railGitStatus && state.railGitStatus.branch ? " · " + state.railGitStatus.branch : "";
    gHdr.textContent =
      (isEn ? "Git Uncommitted (" : "工作区 Git 未提交 (") + gitFiles.length + ")" + branchLabel;
    box.appendChild(gHdr);

    if (!cwd || isNoProjectCwd(cwd)) {
      const noWs = document.createElement("div");
      noWs.className = "cx-threads-empty";
      noWs.textContent = isEn ? "Select a workspace folder to inspect Git changes." : "请先选择工作区目录以检查 Git 变更";
      box.appendChild(noWs);
      return;
    }
    if (gitFiles.length === 0) {
      const cleanEl = document.createElement("div");
      cleanEl.className = "cx-threads-empty";
      cleanEl.textContent = isEn ? "Working tree clean" : "工作区干净，无未提交修改";
      box.appendChild(cleanEl);
      return;
    }

    gitFiles.forEach((gf) => {
      const diffKey = (gf.staged ? "staged:" : "work:") + gf.path;
      const card = document.createElement("div");
      card.className = "cx-rail-file-card";
      const rowBtn = document.createElement("button");
      rowBtn.type = "button";
      rowBtn.className = "cx-rail-file-row";
      const tagTxt = (gf.staged ? "STAGED · " : "") + (gf.status || "MODIFIED");
      rowBtn.innerHTML =
        '<span class="cx-rail-file-path">' +
        escapeHTML(gf.path) +
        "</span>" +
        '<span class="cx-rail-status-tag">' +
        escapeHTML(tagTxt) +
        "</span>";

      const diffBox = document.createElement("div");
      diffBox.className = "cx-diff-box" + (state.railExpandedGitDiffs.has(diffKey) ? "" : " hidden");

      const populateGitDiffBox = (diffResp) => {
        clearElementChildren(diffBox);
        if (!diffResp) return;
        if (diffResp.binary) {
          const note = document.createElement("div");
          note.className = "cx-trunc-note";
          note.textContent = isEn ? "Binary file changed" : "二进制文件变更，不支持文本 Diff 预览";
          diffBox.appendChild(note);
          return;
        }
        renderDiffLines(diffBox, diffResp.diff || "");
        if (diffResp.untracked || diffResp.truncated) {
          const meta = document.createElement("div");
          meta.className = "cx-trunc-note";
          const flags = [];
          if (diffResp.untracked) flags.push(isEn ? "Untracked new file" : "未跟踪新文件");
          if (diffResp.truncated) flags.push(isEn ? "Diff truncated at 256 KiB" : "Diff 超长已截断至 256 KiB");
          meta.textContent = flags.join(" · ");
          if (typeof diffBox.insertBefore === "function" && diffBox.firstChild) {
            diffBox.insertBefore(meta, diffBox.firstChild);
          } else {
            diffBox.appendChild(meta);
          }
        }
      };

      if (state.railGitDiffCache.has(diffKey)) {
        populateGitDiffBox(state.railGitDiffCache.get(diffKey));
      }

      rowBtn.addEventListener("click", async () => {
        const willOpen = diffBox.classList.contains("hidden");
        if (!willOpen) {
          diffBox.classList.add("hidden");
          state.railExpandedGitDiffs.delete(diffKey);
          return;
        }
        state.railExpandedGitDiffs.add(diffKey);
        diffBox.classList.remove("hidden");
        if (state.railGitDiffCache.has(diffKey)) {
          populateGitDiffBox(state.railGitDiffCache.get(diffKey));
          return;
        }
        diffBox.textContent = isEn ? "Loading diff…" : "正在加载 Diff…";
        try {
          const dResp = await apiFetch(withNodeQuery("/gateway/git/diff", targetNode), {
            method: "POST",
            body: {
              workspaceUri: localPathToFileURI(cwd),
              path: gf.path,
              staged: Boolean(gf.staged),
            },
          });
          if (myGen !== state.railReqGen) return;
          state.railGitDiffCache.set(diffKey, dResp);
          populateGitDiffBox(dResp);
        } catch (err) {
          if (myGen !== state.railReqGen) return;
          diffBox.classList.add("hidden");
          state.railExpandedGitDiffs.delete(diffKey);
          showToast((isEn ? "Failed to load diff: " : "读取 Git Diff 失败：") + err.message, true);
        }
      });

      card.append(rowBtn, diffBox);
      box.appendChild(card);
    });
  }

  function isImagePathOrExt(filePath, explicitIsImage) {
    if (explicitIsImage) return true;
    return /\.(png|jpe?g|gif|webp|bmp|svg|ico)$/i.test(String(filePath || ""));
  }

  function isMarkdownPathOrExt(filePath) {
    return /\.(md|markdown|mdx)$/i.test(String(filePath || ""));
  }

  function isPdfPathOrExt(filePath) {
    return /\.pdf$/i.test(String(filePath || ""));
  }

  function isDownloadableBinaryPath(filePath) {
    return /\.(zip|tar|gz|tgz|bz2|xz|7z|rar|dmg|pkg|apk|ipa|exe|msi|bin|wasm|pdf|mp4|mov|webm|mp3|wav|m4a|docx?|xlsx?|pptx?)$/i.test(
      String(filePath || "")
    );
  }

  function renderRailBinaryFileView(viewer, actionsWrap, fullPath, fname, rawUrl, isPdf) {
    const isEn = resolveEffectiveUILang() === "en";
    const dlUrl = rawUrl + (rawUrl.includes("?") ? "&" : "?") + "download=1";
    const dlLink = document.createElement("a");
    dlLink.className = "cx-code-copy-btn";
    dlLink.setAttribute("href", dlUrl);
    dlLink.setAttribute("download", fname);
    dlLink.setAttribute("rel", "noopener");
    dlLink.textContent = isEn ? "Download" : "下载";
    actionsWrap.appendChild(dlLink);

    if (isPdf) {
      const openTab = document.createElement("a");
      openTab.className = "cx-code-copy-btn";
      openTab.setAttribute("href", rawUrl);
      openTab.setAttribute("target", "_blank");
      openTab.setAttribute("rel", "noopener noreferrer");
      openTab.textContent = isEn ? "Open" : "新窗口打开";
      actionsWrap.appendChild(openTab);

      const frame = document.createElement("iframe");
      frame.className = "cx-viewer-pdf-frame";
      frame.setAttribute("src", rawUrl);
      frame.setAttribute("title", fname);
      viewer.appendChild(frame);
      return;
    }

    const stage = document.createElement("div");
    stage.className = "cx-viewer-binary-stage";
    const card = document.createElement("div");
    card.className = "cx-viewer-binary-card";
    card.innerHTML =
      '<div class="cx-viewer-binary-icon" aria-hidden="true">' +
      '<svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round">' +
      '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>' +
      '<polyline points="14 2 14 8 20 8"/>' +
      '<path d="M12 12v6"/><polyline points="9 15 12 18 15 15"/>' +
      "</svg></div>" +
      '<div class="cx-viewer-binary-name">' +
      escapeHTML(fname) +
      "</div>" +
      '<div class="cx-viewer-binary-path">' +
      escapeHTML(fullPath) +
      "</div>" +
      '<a class="cx-primary-btn cx-viewer-binary-dl" href="' +
      escapeHTML(dlUrl) +
      '" download="' +
      escapeHTML(fname) +
      '" rel="noopener">' +
      escapeHTML(isEn ? "Download file" : "下载文件") +
      "</a>";
    stage.appendChild(card);
    viewer.appendChild(stage);
  }

  function fileSvgForEntry(name, isImage) {
    if (isImagePathOrExt(name, isImage)) {
      return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/></svg>';
    }
    return '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>';
  }

  function joinNormalizedPosixPath(baseDir, relPath) {
    const cleanBase = String(baseDir || "").replace(/\\/g, "/").replace(/\/+$/, "");
    const cleanRel = String(relPath || "").replace(/\\/g, "/");
    const combined = cleanBase ? cleanBase + "/" + cleanRel : cleanRel;
    const isAbs = combined.startsWith("/");
    const isHome = combined.startsWith("~/");
    const prefix = isHome ? "~/" : isAbs ? "/" : "";
    const body = isHome ? combined.slice(2) : isAbs ? combined.slice(1) : combined;
    const parts = [];
    body.split("/").forEach((seg) => {
      if (!seg || seg === ".") return;
      if (seg === "..") {
        if (parts.length > 0 && parts[parts.length - 1] !== "..") {
          parts.pop();
        } else if (!isAbs && !isHome) {
          parts.push("..");
        }
        return;
      }
      parts.push(seg);
    });
    return prefix + parts.join("/");
  }

  function resolveWorkspaceTargetFilePath(rawFileRef, baseFilePath) {
    const ref = stripNodeHintFromPath(rawFileRef || "");
    if (!ref) return "";
    if (/^file:\/\//i.test(ref)) {
      try {
        return decodeURIComponent(ref.replace(/^file:\/\//i, ""));
      } catch (_) {
        return ref.replace(/^file:\/\//i, "");
      }
    }
    const normRef = ref.replace(/\\/g, "/");
    if (normRef.startsWith("/") || normRef.startsWith("~/")) return normRef;
    if (baseFilePath) {
      const cleanBaseFile = stripNodeHintFromPath(baseFilePath).replace(/\\/g, "/");
      const slashIdx = cleanBaseFile.lastIndexOf("/");
      if (slashIdx >= 0) {
        const baseDir = slashIdx === 0 ? "/" : cleanBaseFile.slice(0, slashIdx);
        return joinNormalizedPosixPath(baseDir, normRef);
      }
    }
    const cwd = currentEffectiveWorkspaceCwd();
    if (!cwd) return normRef;
    return joinNormalizedPosixPath(cwd, normRef);
  }

  function renderRailTextViewerBody(scrollBox, content, mode) {
    if (!scrollBox) return;
    clearElementChildren(scrollBox);
    if (mode === "preview") {
      scrollBox.className = "cx-viewer-md-scroll";
      const prose = document.createElement("div");
      prose.className = "cx-agent-prose";
      const baseFilePath = state.railActiveFile && state.railActiveFile.path ? state.railActiveFile.path : "";
      prose.innerHTML = renderMarkdownSafe(content, baseFilePath ? { baseFilePath } : undefined);
      prose.addEventListener("click", (ev) => {
        const tgt = ev && ev.target;
        const imgEl = findClosestNode(tgt, (n) => n && String(n.tagName || "").toUpperCase() === "IMG" && n.getAttribute && n.getAttribute("src"));
        if (!imgEl || !window.AgyLightbox || typeof window.AgyLightbox.open !== "function") return;
        const allImgs = typeof prose.querySelectorAll === "function" ? Array.from(prose.querySelectorAll("img")) : [imgEl];
        const items = [];
        let activeIdx = 0;
        allImgs.forEach((node) => {
          const src = String((node && node.getAttribute && node.getAttribute("src")) || "").trim();
          if (!src) return;
          if (node === imgEl) activeIdx = items.length;
          const title = String((node.getAttribute && node.getAttribute("alt")) || "").trim() || "image";
          items.push({ src, title, filename: title });
        });
        if (items.length > 0) {
          ev.preventDefault();
          ev.stopPropagation();
          window.AgyLightbox.open({ items, index: activeIdx, triggerEl: imgEl });
        }
      });
      scrollBox.appendChild(prose);
      return;
    }
    scrollBox.className = "cx-viewer-code-scroll";
    const lines = String(content || "").replace(/\r\n/g, "\n").split("\n");
    const maxLines = 2500;
    const shown = lines.length > maxLines ? lines.slice(0, maxLines) : lines;
    const targetLine = Number(state.railActiveFile && state.railActiveFile.targetLine) || 0;
    let targetRowEl = null;
    shown.forEach((ln, idx) => {
      const lnNum = idx + 1;
      const row = document.createElement("div");
      row.className = "cx-viewer-line" + (targetLine > 0 && lnNum === targetLine ? " is-target-line" : "");
      row.setAttribute("data-line-number", String(lnNum));
      row.innerHTML =
        '<span class="cx-viewer-ln">' +
        lnNum +
        '</span><span class="cx-viewer-txt">' +
        escapeHTML(ln) +
        "</span>";
      if (targetLine > 0 && lnNum === targetLine) targetRowEl = row;
      scrollBox.appendChild(row);
    });
    if (targetRowEl) {
      scheduleNextFrame(() => {
        try {
          const boxRect = typeof scrollBox.getBoundingClientRect === "function" ? scrollBox.getBoundingClientRect() : null;
          const rowRect = typeof targetRowEl.getBoundingClientRect === "function" ? targetRowEl.getBoundingClientRect() : null;
          if (boxRect && rowRect && boxRect.height > 0) {
            const targetTop = scrollBox.scrollTop + (rowRect.top - boxRect.top) - Math.floor(boxRect.height * 0.35);
            scrollBox.scrollTop = Math.max(0, targetTop);
          } else {
            const approxTop = Math.max(0, (Number(targetRowEl.offsetTop) || 0) - Math.floor((Number(scrollBox.clientHeight) || 320) * 0.35));
            scrollBox.scrollTop = approxTop;
          }
        } catch (_) {}
      });
    }
  }

  async function openFileInRailViewer(absPath, displayName, explicitIsImage, baseFilePath, targetLine) {
    const fullPath = resolveWorkspaceTargetFilePath(absPath, baseFilePath);
    if (!fullPath) return;
    const myGen = state.railReqGen;
    const targetNode = currentTargetCodexNodeId();
    const treeBox = $("cx-rail-files-tree");
    const viewer = $("cx-rail-file-viewer");
    if (!viewer) return;

    const isImg = isImagePathOrExt(fullPath, explicitIsImage);
    const isMd = !isImg && isMarkdownPathOrExt(fullPath);
    const fname = displayName || fullPath.split("/").pop() || fullPath;
    const parsedLine = Number(targetLine) > 0 ? Math.floor(Number(targetLine)) : 0;
    state.railActiveFile = {
      path: fullPath,
      name: fname,
      isImage: isImg,
      isMarkdown: isMd,
      viewMode: isMd && parsedLine === 0 ? "preview" : "source",
      targetLine: parsedLine,
      content: "",
      loaded: false,
    };
    viewer.__fileContent = "";

    if (treeBox) treeBox.classList.add("hidden");
    viewer.classList.remove("hidden");
    clearElementChildren(viewer);

    const head = document.createElement("div");
    head.className = "cx-viewer-head";

    const backBtn = document.createElement("button");
    backBtn.type = "button";
    backBtn.className = "cx-link-btn";
    backBtn.setAttribute("data-i18n", "backToList");
    backBtn.textContent = uiText("backToList");
    backBtn.addEventListener("click", () => {
      state.railActiveFile = null;
      viewer.__fileContent = "";
      viewer.classList.add("hidden");
      clearElementChildren(viewer);
      if (treeBox) treeBox.classList.remove("hidden");
    });

    const crumb = document.createElement("span");
    crumb.className = "cx-viewer-crumb";
    crumb.textContent = fname;
    setTip(crumb, fullPath);

    const actionsWrap = document.createElement("div");
    actionsWrap.className = "cx-rail-actions";
    head.append(backBtn, crumb, actionsWrap);
    viewer.appendChild(head);

    const fileUri = localPathToFileURI(fullPath);
    const rawFileUrl = withNodeQuery("/api/v1/files/raw?uri=" + encodeURIComponent(fileUri), targetNode);
    if (isImg) {
      const rawUrl = rawFileUrl;
      const fsBtn = document.createElement("button");
      fsBtn.type = "button";
      fsBtn.className = "cx-code-copy-btn";
      fsBtn.setAttribute("data-i18n", "fullscreenPreview");
      fsBtn.textContent = uiText("fullscreenPreview");
      const stage = document.createElement("div");
      stage.className = "cx-viewer-img-stage";
      const img = document.createElement("img");
      img.className = "cx-viewer-img";
      img.setAttribute("src", rawUrl);
      img.setAttribute("alt", fname);
      const openLb = () => {
        if (typeof window !== "undefined" && window.AgyLightbox && typeof window.AgyLightbox.open === "function") {
          window.AgyLightbox.open({ src: rawUrl, title: fname, filename: fname, triggerEl: fsBtn });
        }
      };
      fsBtn.addEventListener("click", openLb);
      img.addEventListener("click", openLb);
      actionsWrap.appendChild(fsBtn);
      stage.appendChild(img);
      viewer.appendChild(stage);
      return;
    }

    if (isDownloadableBinaryPath(fullPath)) {
      renderRailBinaryFileView(viewer, actionsWrap, fullPath, fname, rawFileUrl, isPdfPathOrExt(fullPath));
      return;
    }

    let modeToggleBtn = null;
    if (isMd) {
      modeToggleBtn = document.createElement("button");
      modeToggleBtn.type = "button";
      modeToggleBtn.className = "cx-code-copy-btn";
      modeToggleBtn.setAttribute("data-toggle-rail-md-mode", "1");
      modeToggleBtn.disabled = true;
      const initLabelKey = parsedLine > 0 ? "renderPreview" : "viewSource";
      modeToggleBtn.setAttribute("data-i18n", initLabelKey);
      modeToggleBtn.textContent = uiText(initLabelKey);
      actionsWrap.appendChild(modeToggleBtn);
    }

    const copyBtn = document.createElement("button");
    copyBtn.type = "button";
    copyBtn.className = "cx-code-copy-btn";
    copyBtn.setAttribute("data-copy-rail-file", "1");
    copyBtn.disabled = true;
    copyBtn.innerHTML =
      '<span class="cx-copy-icon" aria-hidden="true"></span>' +
      '<span data-i18n="copy">' +
      escapeHTML(uiText("copy")) +
      "</span>";
    actionsWrap.appendChild(copyBtn);

    const scrollBox = document.createElement("div");
    scrollBox.className = isMd && parsedLine === 0 ? "cx-viewer-md-scroll" : "cx-viewer-code-scroll";
    scrollBox.textContent = resolveEffectiveUILang() === "en" ? "  Loading file…" : "  正在读取文件…";
    viewer.appendChild(scrollBox);

    try {
      const res = await apiFetch(
        withNodeQuery("/api/v1/files/content?uri=" + encodeURIComponent(fileUri), targetNode)
      );
      if (myGen !== state.railReqGen) return;
      const content = String((res && res.content) || "");
      const initialMode = isMd && parsedLine === 0 ? "preview" : "source";
      state.railActiveFile = {
        path: fullPath,
        name: fname,
        isImage: false,
        isMarkdown: isMd,
        viewMode: initialMode,
        targetLine: parsedLine,
        content,
        loaded: true,
      };
      viewer.__fileContent = content;
      copyBtn.disabled = false;
      if (modeToggleBtn) {
        modeToggleBtn.disabled = false;
        modeToggleBtn.addEventListener("click", () => {
          if (!state.railActiveFile || state.railActiveFile.path !== fullPath) return;
          const nextMode = state.railActiveFile.viewMode === "preview" ? "source" : "preview";
          state.railActiveFile.viewMode = nextMode;
          const labelKey = nextMode === "preview" ? "viewSource" : "renderPreview";
          modeToggleBtn.setAttribute("data-i18n", labelKey);
          modeToggleBtn.textContent = uiText(labelKey);
          renderRailTextViewerBody(scrollBox, content, nextMode);
        });
      }
      renderRailTextViewerBody(scrollBox, content, initialMode);
    } catch (err) {
      if (myGen !== state.railReqGen) return;
      const errMsg = String((err && err.message) || "");
      if (/binary\s+file|cannot\s+be\s+viewed\s+as\s+text/i.test(errMsg)) {
        scrollBox.remove();
        clearElementChildren(actionsWrap);
        renderRailBinaryFileView(viewer, actionsWrap, fullPath, fname, rawFileUrl, isPdfPathOrExt(fullPath));
        return;
      }
      clearElementChildren(scrollBox);
      showToast(
        (resolveEffectiveUILang() === "en" ? "Failed to read file: " : "读取文件失败：") + errMsg,
        true
      );
    }
  }

  async function openWorkspaceFileInRail(rawFileRef, targetLine) {
    openRightRail("files");
    await openFileInRailViewer(rawFileRef, "", false, "", targetLine);
  }

  async function loadRailDirectoryNode(dirPath, containerEl, myGen) {
    const targetNode = currentTargetCodexNodeId();
    const cleanDir = stripNodeHintFromPath(dirPath);
    let data = state.railTreeCache.get(cleanDir);
    if (!data) {
      data = await apiFetch(
        withNodeQuery(
          "/gateway/fs/dirs?path=" + encodeURIComponent(cleanDir) + "&includeFiles=1",
          targetNode
        )
      );
      if (myGen !== state.railReqGen) return;
      state.railTreeCache.set(cleanDir, data);
    }
    if (myGen !== state.railReqGen) return;
    clearElementChildren(containerEl);

    const dirs = Array.isArray(data && data.entries) ? data.entries : [];
    const files = Array.isArray(data && data.files) ? data.files : [];

    dirs.forEach((d) => {
      const dPath = stripNodeHintFromPath(d.path);
      const nodeWrap = document.createElement("div");
      nodeWrap.className = "cx-tree-node";
      const row = document.createElement("button");
      row.type = "button";
      row.className = "cx-tree-row";
      const isExpanded = state.railExpandedTreeDirs.has(dPath);
      row.innerHTML =
        '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><polyline points="' +
        (isExpanded ? "6 9 12 15 18 9" : "9 18 15 12 9 6") +
        '"/></svg>' +
        '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>' +
        '<span class="cx-tree-name">' +
        escapeHTML(d.name) +
        "</span>";
      const kidsBox = document.createElement("div");
      kidsBox.className = "cx-tree-children" + (isExpanded ? "" : " hidden");
      row.addEventListener("click", async () => {
        const nowOpen = kidsBox.classList.contains("hidden");
        if (!nowOpen) {
          kidsBox.classList.add("hidden");
          state.railExpandedTreeDirs.delete(dPath);
          return;
        }
        state.railExpandedTreeDirs.add(dPath);
        kidsBox.classList.remove("hidden");
        try {
          await loadRailDirectoryNode(dPath, kidsBox, myGen);
        } catch (err) {
          if (myGen === state.railReqGen) showToast(err.message, true);
        }
      });
      nodeWrap.append(row, kidsBox);
      containerEl.appendChild(nodeWrap);
      if (isExpanded) {
        loadRailDirectoryNode(dPath, kidsBox, myGen).catch(() => {});
      }
    });

    files.forEach((f) => {
      const fPath = f.path ? stripNodeHintFromPath(f.path) : cleanDir.replace(/\/+$/, "") + "/" + f.name;
      const row = document.createElement("button");
      row.type = "button";
      row.className = "cx-tree-row";
      row.innerHTML =
        '<span style="width:12px;display:inline-block"></span>' +
        fileSvgForEntry(f.name, f.isImage) +
        '<span class="cx-tree-name">' +
        escapeHTML(f.name) +
        "</span>";
      row.addEventListener("click", () => {
        openFileInRailViewer(fPath, f.name, Boolean(f.isImage));
      });
      containerEl.appendChild(row);
    });
  }

  async function renderRailFilesTab(fetchRemote) {
    const treeBox = $("cx-rail-files-tree");
    const viewer = $("cx-rail-file-viewer");
    if (!treeBox) return;
    const myGen = state.railReqGen;
    const cwd = currentEffectiveWorkspaceCwd();
    const targetNode = currentTargetCodexNodeId();
    const isEn = resolveEffectiveUILang() === "en";

    if (fetchRemote) {
      state.railTreeCache.clear();
    }
    if (state.railActiveFile && !fetchRemote) {
      return;
    }
    if (viewer) viewer.classList.add("hidden");
    treeBox.classList.remove("hidden");
    clearElementChildren(treeBox);

    if (!cwd) {
      const empty = document.createElement("div");
      empty.className = "cx-threads-empty";
      empty.textContent = isEn ? "Select a workspace folder to browse files." : "请先选择工作区目录以浏览项目文件";
      treeBox.appendChild(empty);
      return;
    }

    const q = String(state.railSearchQuery || "").trim();
    if (q) {
      try {
        const res = await apiFetch(withNodeQuery("/gateway/search/files", targetNode), {
          method: "POST",
          body: {
            workspaceUri: localPathToFileURI(cwd),
            query: q,
            maxResults: 60,
          },
        });
        if (myGen !== state.railReqGen) return;
        clearElementChildren(treeBox);
        const hits = Array.isArray(res && res.results) ? res.results : [];
        if (hits.length === 0) {
          const noHit = document.createElement("div");
          noHit.className = "cx-threads-empty";
          noHit.textContent = isEn ? "No matching files" : "未找到匹配的文件";
          treeBox.appendChild(noHit);
          return;
        }
        hits.forEach((hit) => {
          if (hit.isDirectory) return;
          const rel = hit.relativePath || hit.path || "";
          const fullP = hit.path || resolveWorkspaceTargetFilePath(rel);
          const row = document.createElement("button");
          row.type = "button";
          row.className = "cx-tree-row";
          row.innerHTML =
            fileSvgForEntry(rel, false) +
            '<span class="cx-tree-name">' +
            escapeHTML(rel) +
            "</span>";
          row.addEventListener("click", () => {
            openFileInRailViewer(fullP, rel, isImagePathOrExt(fullP, false));
          });
          treeBox.appendChild(row);
        });
      } catch (err) {
        if (myGen === state.railReqGen) showToast(err.message, true);
      }
      return;
    }

    try {
      await loadRailDirectoryNode(cwd, treeBox, myGen);
    } catch (err) {
      if (myGen === state.railReqGen) {
        showToast((isEn ? "Failed to list directory: " : "读取工作区目录失败：") + err.message, true);
      }
    }
  }

  function scrollStreamToItemId(itemId) {
    if (!itemId) return;
    const list = $("cx-stream-list");
    if (!list || typeof list.querySelector !== "function") return;
    const target = list.querySelector('[data-item-id="' + CSS.escape(itemId) + '"]');
    if (target && target.id !== "sub") {
      scrollElementWithinStreamViewport(target, "center");
    }
  }

  function renderRailArtifactsTab() {
    const box = $("cx-rail-artifacts-content");
    if (!box) return;
    clearElementChildren(box);
    const isEn = resolveEffectiveUILang() === "en";
    const { images, plans, commands } = collectSessionArtifacts();

    if (images.length === 0 && plans.length === 0 && commands.length === 0) {
      const empty = document.createElement("div");
      empty.className = "cx-threads-empty";
      empty.textContent = isEn
        ? "Images, plans, and executed commands in this thread will appear here."
        : "当前会话中的图片画廊、计划卡片与执行命令将自动汇总于此";
      box.appendChild(empty);
      return;
    }

    if (images.length > 0) {
      const h = document.createElement("div");
      h.className = "cx-rail-section-hdr";
      h.textContent = (isEn ? "Media Gallery (" : "图片画廊 (") + images.length + ")";
      box.appendChild(h);
      const grid = document.createElement("div");
      grid.className = "cx-artifacts-grid";
      images.forEach((imgItem, idx) => {
        const cardBtn = document.createElement("button");
        cardBtn.type = "button";
        cardBtn.className = "cx-artifact-img-card";
        cardBtn.innerHTML = '<img src="' + imgItem.src + '" alt="' + escapeHTML(imgItem.title) + '" loading="lazy" />';
        cardBtn.addEventListener("click", () => {
          if (typeof window !== "undefined" && window.AgyLightbox && typeof window.AgyLightbox.open === "function") {
            window.AgyLightbox.open({ items: images, index: idx, triggerEl: cardBtn });
          }
        });
        grid.appendChild(cardBtn);
      });
      box.appendChild(grid);
    }

    if (plans.length > 0) {
      const h = document.createElement("div");
      h.className = "cx-rail-section-hdr";
      h.textContent = (isEn ? "Execution Plans (" : "执行计划 (") + plans.length + ")";
      box.appendChild(h);
      plans.forEach((pl) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "cx-artifact-item-btn";
        btn.innerHTML =
          "<strong>" +
          escapeHTML(pl.title) +
          '</strong><span class="mgy-sc-desc">' +
          escapeHTML(pl.detail.slice(0, 140)) +
          "</span>";
        btn.addEventListener("click", () => scrollStreamToItemId(pl.itemId));
        box.appendChild(btn);
      });
    }

    if (commands.length > 0) {
      const h = document.createElement("div");
      h.className = "cx-rail-section-hdr";
      h.textContent = (isEn ? "Commands (" : "命令执行 (") + commands.length + ")";
      box.appendChild(h);
      commands.forEach((cmd) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "cx-artifact-item-btn";
        const statusTxt =
          typeof cmd.exitCode === "number" ? "exit " + cmd.exitCode : cmd.status || "running";
        btn.innerHTML =
          '<code class="cx-inline-code">' +
          escapeHTML(cmd.command.slice(0, 110)) +
          '</code><span class="mgy-sc-desc">' +
          escapeHTML(statusTxt) +
          "</span>";
        btn.addEventListener("click", () => scrollStreamToItemId(cmd.itemId));
        box.appendChild(btn);
      });
    }
  }

  // ---- Unified Settings Center Delegation & Command Search Modal (#cx-search-modal) ----
  function openGatewaySettingsModal(opts) {
    const menu = $("cx-engine-menu");
    const trig = $("cx-engine-trigger");
    if (menu) menu.classList.add("hidden");
    if (trig) trig.setAttribute("aria-expanded", "false");
    const subTab = (opts && (opts.subTab || opts.section)) || "engines";
    openSettingsModal({ topTab: "gateway", subTab });
  }

  function closeGatewaySettingsModal() {
    closeSettingsModal();
  }

  if (typeof window !== "undefined" && window) {
    window.__mgyOpenGatewaySettings = openGatewaySettingsModal;
    window.__mgyCloseGatewaySettings = closeGatewaySettingsModal;
    window.__mgyOpenSettingsCenter = openSettingsModal;
    window.__mgyCloseUnifiedSettings = closeSettingsModal;
  }

  function getFilteredSearchModalThreads() {
    const q = String(state.searchModalQuery || "").trim().toLowerCase();
    const list = (state.threads || []).filter(Boolean);
    if (!q) return list.slice(0, 30);
    return list.filter((t) => {
      const clean = cleanThreadTitle(t.name || t.title || t.preview || "");
      const base = basenameFromAnyPath(t.cwd || "");
      const hay = [
        clean,
        t.name || "",
        t.title || "",
        t.preview || "",
        base,
        t.cwd || "",
        t.nodeName || "",
        t.nodeId || "",
      ]
        .join(" ")
        .toLowerCase();
      return hay.includes(q);
    });
  }

  function renderSearchModalResults() {
    const container = $("cx-search-results");
    const clearBtn = $("cx-search-clear-btn");
    if (clearBtn) {
      clearBtn.classList.toggle("hidden", !String(state.searchModalQuery || "").length);
    }
    if (!container) return [];
    clearElementChildren(container);
    const matches = getFilteredSearchModalThreads();
    const isEn = resolveEffectiveUILang() === "en";
    if (matches.length === 0) {
      const empty = document.createElement("div");
      empty.className = "cx-search-empty";
      empty.textContent = isEn ? "No matching project threads" : "没有匹配的项目或会话";
      container.appendChild(empty);
      state.searchModalIndex = 0;
      return matches;
    }
    if (state.searchModalIndex >= matches.length) state.searchModalIndex = matches.length - 1;
    if (state.searchModalIndex < 0) state.searchModalIndex = 0;

    matches.forEach((t, idx) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "cx-search-item" + (idx === state.searchModalIndex ? " is-selected" : "");
      btn.setAttribute("role", "option");
      btn.setAttribute("aria-selected", String(idx === state.searchModalIndex));
      const flags = getThreadLiveFlags(t);
      const isRun = Boolean(flags.isRun || flags.hasAppr || t.isRunning);
      const dotCls = flags.hasAppr ? "cx-dot cx-dot-warning" : isRun ? "cx-dot cx-dot-positive" : "cx-dot cx-dot-muted";
      const titleTxt = cleanThreadTitle(t.name || t.title || t.preview || "") || uiText("unnamedTask");
      const projBase = !t.cwd || isNoProjectCwd(t.cwd)
        ? uiText("noProject")
        : resolveProjectDisplayLabel(t.cwd, t.nodeId);
      const relTime = formatRelativeShort(t.updatedAtMs || t.updatedAt || t.createdAt);
      btn.innerHTML =
        '<span class="cx-search-item-main">' +
        '<span class="' + dotCls + '"></span>' +
        '<span class="cx-search-item-title">' + escapeHTML(titleTxt) + "</span>" +
        "</span>" +
        '<span class="cx-search-item-meta">' +
        "<span>" + escapeHTML(projBase) + "</span>" +
        (relTime ? "<span>·</span><span>" + escapeHTML(relTime) + "</span>" : "") +
        "</span>";
      btn.addEventListener("click", () => {
        const targetNode = String(t.nodeId || "").trim() || undefined;
        closeSearchModal();
        closeMobileDrawer();
        selectThread(t.id, true, targetNode);
      });
      container.appendChild(btn);
      if (idx === state.searchModalIndex && container && typeof container.clientHeight === "number" && container.clientHeight > 0) {
        const bTop = Number(btn.offsetTop) || 0;
        const bBottom = bTop + (Number(btn.offsetHeight) || 36);
        const cTop = Number(container.scrollTop) || 0;
        const cHeight = Number(container.clientHeight) || 0;
        if (bTop < cTop) {
          container.scrollTop = bTop;
        } else if (bBottom > cTop + cHeight) {
          container.scrollTop = Math.max(0, bBottom - cHeight);
        }
      }
    });
    return matches;
  }

  function openSearchModal() {
    const modal = $("cx-search-modal");
    if (!modal) return;
    state.searchModalOpen = true;
    state.searchModalQuery = "";
    state.searchModalIndex = 0;
    const input = $("cx-thread-search");
    if (input) input.value = "";
    modal.classList.remove("hidden");
    renderSearchModalResults();
    if (input && typeof input.focus === "function") {
      input.focus();
    }
  }

  function closeSearchModal() {
    const modal = $("cx-search-modal");
    state.searchModalOpen = false;
    if (modal) modal.classList.add("hidden");
  }

  // ---- Unified Settings Center Modal (#mgy-pt-modal: Gateway / AntiGravity / ChatGPT) ----
  const PT_VALID_TABS = ["general", "quota", "permissions", "memory", "extensions", "connection"];
  const LS_MASK_QUOTA_EMAIL = "mgy_codex_mask_email";
  const MAXIMIZE_ENTER_ICON_SVG =
    '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 9V5.75A.75.75 0 0 1 5.75 5H9"/><path d="M15 5h3.25a.75.75 0 0 1 .75.75V9"/><path d="M19 15v3.25a.75.75 0 0 1-.75.75H15"/><path d="M9 19H5.75a.75.75 0 0 1-.75-.75V15"/></svg>';
  const MAXIMIZE_EXIT_ICON_SVG =
    '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 5v3.25a.75.75 0 0 1-.75.75H5"/><path d="M19 9h-3.25a.75.75 0 0 1-.75-.75V5"/><path d="M15 19v-3.25a.75.75 0 0 1 .75-.75H19"/><path d="M5 15h3.25a.75.75 0 0 1 .75.75V19"/></svg>';
  const PAPERCLIP_ATTACH_ICON_SVG =
    '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>';

  function ensureMaskEmailLoaded() {
    if (state.maskQuotaEmailLoaded) return state.maskQuotaEmail;
    state.maskQuotaEmailLoaded = true;
    try {
      state.maskQuotaEmail = localStorage.getItem(LS_MASK_QUOTA_EMAIL) === "1";
    } catch (_) {
      state.maskQuotaEmail = false;
    }
    return state.maskQuotaEmail;
  }

  function maskQuotaEmailString(email) {
    const raw = String(email || "").trim();
    if (!raw || !raw.includes("@")) return raw;
    const parts = raw.split("@");
    const local = parts[0] || "";
    const domain = parts.slice(1).join("@");
    if (local.length <= 2) {
      return (local[0] || "*") + "***@" + domain;
    }
    return local[0] + "***" + local[local.length - 1] + "@" + domain;
  }

  function getSettingsTabMeta(tabKey) {
    const isEn = resolveEffectiveUILang() === "en";
    switch (tabKey) {
      case "quota":
        return {
          headingKey: "ptQuota",
          sub: isEn
            ? "Live Codex account identity, active rate-limit pools, and exact reset timestamps"
            : "查看当前 Codex 账号身份、实际生效的速率窗口余量与精确重置时间",
        };
      case "permissions":
        return {
          headingKey: "ptPermissions",
          sub: isEn
            ? "Configure default command approval policy, filesystem sandbox, and trusted project roots"
            : "配置命令审批策略、默认文件系统沙箱边界与工程目录信任列表",
        };
      case "memory":
        return {
          headingKey: "ptMemory",
          sub: isEn
            ? "Manage cross-session memories, multi-agent concurrency, and global ~/.codex/AGENTS.md rules"
            : "管理跨会话记忆、多智能体并发深度及 ~/.codex/AGENTS.md 全局规则",
        };
      case "extensions":
        return {
          headingKey: "ptExtensions",
          sub: isEn
            ? "Toggle MCP tool servers and plugins safely (secrets redacted) and inspect local skills"
            : "安全启停 MCP 服务器与插件（敏感环境变量已脱敏）并浏览本地技能库",
        };
      case "connection":
        return {
          headingKey: "ptConnection",
          sub: isEn
            ? "Inspect shared Codex daemon health, runtime info, and one-click desktop takeover"
            : "检查共享 Codex 守护在线状态、运行环境信息与桌面 ChatGPT.app 一键接管",
        };
      default:
        return {
          headingKey: "ptGeneral",
          sub: isEn
            ? "Configure default model, reasoning effort, verbosity, and desktop behavior (~/.codex/config.toml)"
            : "配置默认模型、推理强度、输出详略与桌面行为（同步至 ~/.codex/config.toml）",
        };
    }
  }

  function updateSettingsNavIndicator() {
    const wrap = $("mgy-pt-nav-wrap");
    const ind = $("mgy-pt-nav-indicator");
    if (!wrap || !ind) return;
    let activeBtn = null;
    if (typeof wrap.querySelector === "function") {
      activeBtn = wrap.querySelector('.mgy-sc-nav-btn[data-pt-tab="' + state.ptActiveTab + '"]');
    }
    if (!activeBtn) {
      ind.classList.remove("is-ready");
      wrap.classList.remove("has-indicator");
      return;
    }
    let y = Number(activeBtn.offsetTop) || 0;
    let h = Number(activeBtn.offsetHeight) || 0;
    if (!h && typeof activeBtn.getBoundingClientRect === "function" && typeof wrap.getBoundingClientRect === "function") {
      const br = activeBtn.getBoundingClientRect();
      const wr = wrap.getBoundingClientRect();
      if (br && wr && br.height > 0) {
        y = Math.max(0, Math.round(br.top - wr.top + (Number(wrap.scrollTop) || 0)));
        h = Math.round(br.height);
      }
    }
    if (!h) h = 34;
    if (ind.style && typeof ind.style.setProperty === "function") {
      ind.style.setProperty("--y", y + "px");
      ind.style.setProperty("--h", h + "px");
    }
    ind.classList.add("is-ready");
    wrap.classList.add("has-indicator");
  }

  function setSettingsSyncPillState(mode) {
    const pill = $("mgy-pt-sync-pill");
    const txt = $("mgy-pt-sync-text");
    if (!pill || !txt) return;
    pill.classList.add("show");
    pill.classList.toggle("is-saving", mode === "saving");
    pill.classList.toggle("is-readonly", mode === "readonly");
    if (mode === "saving") {
      txt.textContent = uiText("ptSyncSaving");
    } else if (mode === "readonly") {
      txt.textContent = uiText("ptSyncReadOnly");
    } else {
      txt.textContent = uiText("ptSyncedLive");
    }
  }

  function updateUnifiedPortPill() {
    const portTxt = $("mgy-pt-port-text");
    if (!portTxt) return;
    const isEn = resolveEffectiveUILang() === "en";
    portTxt.textContent = (isEn ? "Online · " : "在线 · ") + String(state.gatewayPort || "58900");
  }

  function isAntigravityPlatformEnabled() {
    const eng = state.engines || {};
    const enabledList = Array.isArray(eng.enabledEngines) ? eng.enabledEngines : [];
    return Boolean((eng.antigravity && eng.antigravity.enabled) || enabledList.includes("antigravity"));
  }

  function postThemeAndRadiusToFrame(frame) {
    if (!frame || !frame.contentWindow) return;
    try {
      const origin = (window.location && window.location.origin) || "*";
      const theme =
        (document.documentElement && document.documentElement.getAttribute("data-theme")) ||
        (document.documentElement && document.documentElement.classList.contains("dark") ? "dark" : "light");
      frame.contentWindow.postMessage({ type: "mgy:sync-theme", theme }, origin);
      const prefs =
        window.AgyUIPrefs && typeof window.AgyUIPrefs.getState === "function" ? window.AgyUIPrefs.getState() : null;
      if (prefs && typeof prefs.globalCornerRadius === "number") {
        frame.contentWindow.postMessage({ type: "mgy:sync-radius", radius: prefs.globalCornerRadius }, origin);
      }
    } catch (_) {}
  }

  function postThemeAndRadiusToEmbedFrames() {
    if (typeof document === "undefined" || !document || typeof document.querySelectorAll !== "function") return;
    const frames = document.querySelectorAll("#mgy-pt-modal iframe.mgy-sc-embed-frame") || [];
    Array.from(frames).forEach((fr) => postThemeAndRadiusToFrame(fr));
  }

  function syncGatewayEmbedFrame(targetSubTab) {
    const pane = $("mgy-sc-pane-gateway");
    if (!pane) return;
    const sub = String(targetSubTab || state.ptGatewaySubTab || "engines").trim() || "engines";
    state.ptGatewaySubTab = sub;
    let frame = pane.querySelector ? pane.querySelector('iframe[data-mgy-embed="gateway"]') : null;
    const desiredSrc = "/admin?embed=1&unified=1&tab=" + encodeURIComponent(sub);
    if (!frame) {
      frame = document.createElement("iframe");
      frame.id = "mgy-gw-settings-iframe";
      frame.className = "mgy-sc-embed-frame";
      frame.setAttribute("data-mgy-embed", "gateway");
      frame.setAttribute("aria-label", "网关设置");
      frame.setAttribute("src", desiredSrc);
      frame.src = desiredSrc;
      frame.addEventListener("load", () => {
        postThemeAndRadiusToFrame(frame);
        if (state.ptGatewaySubTab && frame.contentWindow) {
          try {
            frame.contentWindow.postMessage(
              { type: "mgy:admin-navigate", tab: state.ptGatewaySubTab },
              (window.location && window.location.origin) || "*"
            );
          } catch (_) {}
        }
      });
      clearElementChildren(pane);
      pane.appendChild(frame);
    } else {
      postThemeAndRadiusToFrame(frame);
      if (frame.contentWindow) {
        try {
          frame.contentWindow.postMessage(
            { type: "mgy:admin-navigate", tab: sub },
            (window.location && window.location.origin) || "*"
          );
        } catch (_) {}
      }
    }
  }

  function syncAntigravityEmbedPane() {
    const pane = $("mgy-sc-pane-antigravity");
    if (!pane) return;
    const enabled = isAntigravityPlatformEnabled();
    const isEn = resolveEffectiveUILang() === "en";
    if (!enabled) {
      clearElementChildren(pane);
      const wrap = document.createElement("div");
      wrap.className = "mgy-sc-empty-pane";
      wrap.innerHTML =
        '<div class="mgy-sc-card mgy-sc-empty-card">' +
        '<div class="mgy-sc-title">' +
        escapeHTML(isEn ? "AntiGravity is not enabled" : "AntiGravity 平台尚未启用") +
        "</div>" +
        '<div class="mgy-sc-desc">' +
        escapeHTML(
          isEn
            ? "Enable AntiGravity under Gateway Settings → Platforms to manage its native and enhanced settings here."
            : "在「网关设置 → 接入平台」开启 AntiGravity 后，即可在此直接管理其原生设置与增强设置。"
        ) +
        "</div>" +
        '<div style="display:flex;gap:8px;margin-top:4px;">' +
        '<button type="button" class="cx-primary-btn" data-go-gw-engines="1">' +
        escapeHTML(isEn ? "Open Gateway Settings" : "前往网关设置开启") +
        "</button>" +
        "</div>" +
        "</div>";
      pane.appendChild(wrap);
      const goBtn = wrap.querySelector && wrap.querySelector("[data-go-gw-engines]");
      if (goBtn) {
        goBtn.addEventListener("click", () => switchUnifiedTopTab("gateway", { subTab: "engines" }));
      }
      return;
    }
    let frame = pane.querySelector ? pane.querySelector('iframe[data-mgy-embed="antigravity"]') : null;
    if (!frame) {
      frame = document.createElement("iframe");
      frame.className = "mgy-sc-embed-frame";
      frame.setAttribute("data-mgy-embed", "antigravity");
      frame.setAttribute("aria-label", "AntiGravity 设置");
      frame.setAttribute("src", "/desktop?mgy_settings_embed=antigravity");
      frame.src = "/desktop?mgy_settings_embed=antigravity";
      frame.addEventListener("load", () => {
        postThemeAndRadiusToFrame(frame);
      });
      clearElementChildren(pane);
      pane.appendChild(frame);
    } else {
      postThemeAndRadiusToFrame(frame);
    }
  }

  function switchUnifiedTopTab(topTab, opts) {
    const validTop = topTab === "gateway" || topTab === "antigravity" ? topTab : "chatgpt";
    state.ptTopTab = state.isSettingsEmbed ? "chatgpt" : validTop;
    updateUnifiedPortPill();
    if (typeof document !== "undefined" && document && typeof document.querySelectorAll === "function") {
      Array.from(document.querySelectorAll("[data-sc-top-tab]") || []).forEach((btn) => {
        const active = btn.getAttribute("data-sc-top-tab") === state.ptTopTab;
        if (btn.classList) btn.classList.toggle("is-active", active);
        if (btn.setAttribute) btn.setAttribute("aria-selected", String(active));
      });
      Array.from(document.querySelectorAll("[data-sc-pane]") || []).forEach((pane) => {
        const active = pane.getAttribute("data-sc-pane") === state.ptTopTab;
        if (pane.classList) pane.classList.toggle("is-active", active);
      });
    }
    if (state.ptTopTab === "gateway") {
      syncGatewayEmbedFrame((opts && opts.subTab) || state.ptGatewaySubTab || "engines");
      return;
    }
    if (state.ptTopTab === "antigravity") {
      syncAntigravityEmbedPane();
      return;
    }
    // chatgpt
    const requestedSub = opts && opts.subTab ? String(opts.subTab).trim() : "";
    const targetTab = PT_VALID_TABS.includes(requestedSub)
      ? requestedSub
      : (PT_VALID_TABS.includes(state.ptActiveTab) ? state.ptActiveTab : "general");
    switchSettingsTab(targetTab);
    scheduleNextFrame(updateSettingsNavIndicator);
  }

  function parseOpenSettingsRequest(initialArg) {
    const gwAlias = {
      gateway: "engines",
      engines: "engines",
      pairing: "pairing",
      network: "network",
      devices: "devices",
      appearance: "appearance",
      system: "system",
      security: "security",
      about: "about",
    };
    if (initialArg && typeof initialArg === "object") {
      const top =
        initialArg.topTab === "gateway" || initialArg.topTab === "antigravity" || initialArg.topTab === "chatgpt"
          ? initialArg.topTab
          : "gateway";
      const rawSub = String(initialArg.subTab || initialArg.section || initialArg.tab || "").trim();
      return {
        topTab: top,
        subTab: top === "gateway" ? (gwAlias[rawSub] || "engines") : rawSub,
      };
    }
    const requested = String(initialArg || "").trim();
    if (!requested) return { topTab: "gateway", subTab: "engines" };
    if (requested === "antigravity") return { topTab: "antigravity", subTab: "" };
    if (gwAlias[requested]) return { topTab: "gateway", subTab: gwAlias[requested] };
    return { topTab: "chatgpt", subTab: requested };
  }

  function openSettingsModal(initialArg) {
    const modal = $("mgy-pt-modal");
    if (!modal) return;
    ensureMaskEmailLoaded();
    const req = parseOpenSettingsRequest(initialArg);
    modal.classList.remove("hidden");
    mountSettingsCenterPickers();
    switchUnifiedTopTab(req.topTab, { subTab: req.subTab });
    renderSettingsModalState();
    renderSettingsModalDynamicSections();
    renderCodexSettingsToDOM();
    loadCodexSettings(true);
    scheduleNextFrame(updateSettingsNavIndicator);
  }

  function closeSettingsModal() {
    if (state.isSettingsEmbed) {
      try {
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: "mgy:admin-close" }, (window.location && window.location.origin) || "*");
        }
      } catch (_) {}
      return;
    }
    const modal = $("mgy-pt-modal");
    if (modal) modal.classList.add("hidden");
  }

  function switchSettingsTab(tabKey) {
    const active = PT_VALID_TABS.includes(tabKey) ? tabKey : "general";
    state.ptActiveTab = active;
    const meta = getSettingsTabMeta(active);
    const headingTxt = uiText(meta.headingKey);
    const headingEl = $("mgy-pt-section-heading");
    if (headingEl) headingEl.textContent = headingTxt;
    const subEl = $("mgy-pt-section-sub");
    if (subEl) subEl.textContent = meta.sub;
    const mobTitle = $("mgy-pt-mobile-sec-title");
    if (mobTitle) mobTitle.textContent = headingTxt;
    const mobSub = $("mgy-pt-mobile-sec-sub");
    if (mobSub) mobSub.textContent = meta.sub;

    const maskBtn = $("mgy-pt-mask-email-btn");
    if (maskBtn) {
      ensureMaskEmailLoaded();
      maskBtn.classList.toggle("hidden", active !== "quota");
      maskBtn.classList.toggle("is-active", Boolean(state.maskQuotaEmail));
      maskBtn.textContent = state.maskQuotaEmail ? uiText("unmaskEmail") : uiText("maskEmail");
    }

    if (typeof document !== "undefined" && document && typeof document.querySelectorAll === "function") {
      const navBtns = document.querySelectorAll("[data-pt-tab]") || [];
      Array.from(navBtns).forEach((b) => {
        const k = b.getAttribute && b.getAttribute("data-pt-tab");
        const on = k === active;
        if (b.classList) {
          b.classList.toggle("is-active", on);
          if (b.classList.contains("mgy-sc-nav-btn")) b.classList.toggle("active", on);
        }
        if (b.setAttribute && b.getAttribute("role") === "tab") {
          b.setAttribute("aria-selected", String(on));
        }
        if (on && b.classList && b.classList.contains("mgy-sc-mobile-pill")) {
          const pillsWrap = $("mgy-pt-mobile-pills");
          if (pillsWrap) {
            pillsWrap.scrollLeft = Math.max(0, (Number(b.offsetLeft) || 0) - 24);
          }
        }
      });
    }
    PT_VALID_TABS.forEach((k) => {
      const page = $("mgy-pt-page-" + k);
      if (page) page.classList.toggle("hidden", k !== active);
    });
    const scrollBody = $("mgy-pt-scroll-body");
    if (scrollBody) scrollBody.scrollTop = 0;
    updateSettingsNavIndicator();
  }

  function getSettingsApprovalOptions() {
    const isEn = resolveEffectiveUILang() === "en";
    return [
      { value: "on-request", label: isEn ? "On Request (Default)" : "按需请求审批（默认）" },
      { value: "on-failure", label: isEn ? "On Command Failure" : "仅命令失败时审批" },
      { value: "untrusted", label: isEn ? "Untrusted Commands" : "非信任命令必审" },
      { value: "never", label: isEn ? "Never (Full Auto)" : "从不询问（完全自动执行）" },
    ];
  }

  function getSettingsModelOptions(configuredModel) {
    const isEn = resolveEffectiveUILang() === "en";
    const cfgModel = String(configuredModel || "").trim();
    const opts = [];
    let seenCfg = false;
    (state.models || []).forEach((m) => {
      const val = String((m && (m.model || m.id)) || "").trim();
      if (!val) return;
      if (val === cfgModel) seenCfg = true;
      opts.push({
        value: val,
        label: m.displayName || val,
        badge: m.isDefault ? (isEn ? "Default" : "默认") : "",
      });
    });
    if (cfgModel && !seenCfg) {
      opts.unshift({ value: cfgModel, label: cfgModel });
    }
    if (opts.length === 0) {
      opts.push({ value: cfgModel || "", label: cfgModel || uiText("defaultModel") });
    }
    return opts;
  }

  function syncSettingsEffortPickerForModel(modelId, explicitEffort) {
    const btn = $("cx-sc-effort-select");
    const lbl = $("cx-sc-effort-label");
    if (!btn) return "";
    const modelObj = findModelInfo(modelId);
    let opts = getEffortPickerOptions(modelObj || modelId);
    if (!opts || opts.length === 0) {
      opts = [
        { value: "low", label: "Low" },
        { value: "medium", label: "Medium" },
        { value: "high", label: "High" },
      ];
    }
    const exp = String(explicitEffort || "").trim();
    let target = exp;
    if (!target || !opts.some((o) => o.value === target)) {
      target = resolveFallbackEffortForModel(modelObj, opts, exp || "high");
    }
    if (state.scEffortPicker) {
      state.scEffortPicker.setOptions(opts, target);
    } else {
      btn.setAttribute("data-value", target);
      const hit = opts.find((o) => o.value === target);
      if (lbl) lbl.textContent = (hit && hit.label) || target;
    }
    return target;
  }

  function mountSettingsCenterPickers() {
    if (typeof window === "undefined" || !window.AgySelect || typeof window.AgySelect.mount !== "function") {
      return;
    }
    const modelBtn = $("cx-sc-model-select");
    if (modelBtn && !state.scModelPicker) {
      const curModel = String((state.codexSettings && state.codexSettings.general && state.codexSettings.general.model) || "").trim();
      const mOpts = getSettingsModelOptions(curModel);
      const initModel = curModel || (mOpts[0] ? mOpts[0].value : "");
      state.scModelPicker = window.AgySelect.mount(modelBtn, {
        preferPlacement: "bottom",
        minWidth: 230,
        options: mOpts,
        value: initModel,
        header: () => uiText("scDefaultModel"),
        onChange: (pickedModel) => {
          const curEff = state.scEffortPicker
            ? state.scEffortPicker.getValue()
            : String((state.codexSettings && state.codexSettings.general && state.codexSettings.general.modelReasoningEffort) || "");
          const nextEff = syncSettingsEffortPickerForModel(pickedModel, curEff);
          const generalPatch = { model: pickedModel };
          if (nextEff) generalPatch.modelReasoningEffort = nextEff;
          patchCodexSettings({ general: generalPatch });
        },
      });
    }
    const effortBtn = $("cx-sc-effort-select");
    if (effortBtn && !state.scEffortPicker) {
      const curModel = state.scModelPicker ? state.scModelPicker.getValue() : "";
      const curEff = String((state.codexSettings && state.codexSettings.general && state.codexSettings.general.modelReasoningEffort) || "high").trim() || "high";
      const eOpts = getEffortPickerOptions(findModelInfo(curModel) || curModel);
      state.scEffortPicker = window.AgySelect.mount(effortBtn, {
        preferPlacement: "bottom",
        minWidth: 200,
        options: eOpts.length > 0 ? eOpts : [{ value: "high", label: "High" }],
        value: curEff,
        header: () => uiText("scDefaultEffort"),
        onChange: (pickedEffort) => {
          patchCodexSettings({ general: { modelReasoningEffort: pickedEffort } });
        },
      });
    }
    const apprBtn = $("cx-sc-approval-select");
    if (apprBtn && !state.scApprovalPicker) {
      const aOpts = getSettingsApprovalOptions();
      state.scApprovalPicker = window.AgySelect.mount(apprBtn, {
        preferPlacement: "bottom",
        minWidth: 210,
        options: aOpts,
        value: "on-request",
        header: () => uiText("scApprovalPolicy"),
        onChange: (val) => {
          patchCodexSettings({ permissions: { approvalPolicy: val } });
        },
      });
    }
    const thBtn = $("cx-sc-max-threads-select");
    if (thBtn && !state.scMaxThreadsPicker) {
      const tOpts = [1, 2, 4, 6, 8, 12, 16, 24, 32].map((n) => ({ value: String(n), label: String(n) }));
      state.scMaxThreadsPicker = window.AgySelect.mount(thBtn, {
        preferPlacement: "bottom",
        minWidth: 140,
        options: tOpts,
        value: "4",
        header: () => uiText("scMaxThreads"),
        onChange: (val) => {
          const n = Number(val);
          if (Number.isFinite(n) && n >= 1) {
            patchCodexSettings({ memory: { maxConcurrentThreads: n } });
          }
        },
      });
    }
    const dpBtn = $("cx-sc-max-depth-select");
    if (dpBtn && !state.scMaxDepthPicker) {
      const dOpts = [1, 2, 3, 4, 6, 8].map((n) => ({ value: String(n), label: String(n) }));
      state.scMaxDepthPicker = window.AgySelect.mount(dpBtn, {
        preferPlacement: "bottom",
        minWidth: 140,
        options: dOpts,
        value: "2",
        header: () => uiText("scMaxDepth"),
        onChange: (val) => {
          const n = Number(val);
          if (Number.isFinite(n) && n >= 1) {
            patchCodexSettings({ memory: { maxDepth: n } });
          }
        },
      });
    }
  }

  function formatUTF8ByteCounter(str) {
    const text = String(str || "");
    let bytes = text.length;
    try {
      if (typeof TextEncoder === "function") {
        bytes = new TextEncoder().encode(text).length;
      }
    } catch (_) {}
    if (bytes >= 1024) {
      return (bytes / 1024).toFixed(1) + " KB / 128 KB";
    }
    return bytes + " B / 128 KB";
  }

  function updateAgentsMdByteCounter() {
    const input = $("cx-sc-agents-md-input");
    const badge = $("cx-sc-agents-md-bytes");
    if (!input || !badge) return;
    badge.textContent = formatUTF8ByteCounter(input.value || "");
  }

  function applyCodexSettingsToBlankComposer(snap, syncFields) {
    if (!snap || typeof snap !== "object") return;
    renderTelemetryPill();
    const gen = snap.general || {};
    const perm = snap.permissions || {};
    const touchModel = !syncFields || syncFields.model;
    const touchEffort = !syncFields || syncFields.effort;
    const touchSandbox = !syncFields || syncFields.sandbox;
    if (!state.activeThreadId && touchModel && gen.model) {
      renderModelSelect(String(gen.model).trim(), "settings_sync");
    }
    if (!state.activeThreadId && touchEffort && gen.modelReasoningEffort) {
      const eff = String(gen.modelReasoningEffort).trim();
      state.preferredEffort = eff;
      try { localStorage.setItem(LS_PREFERRED_EFFORT, eff); } catch (_) {}
      const activeModelVal = (state.modelPicker && state.modelPicker.getValue()) || gen.model || "";
      syncEffortPickerForModel(activeModelVal, { explicitEffort: eff, reason: "settings_sync" });
    }
    if (
      touchSandbox &&
      (perm.sandboxMode === "read-only" || perm.sandboxMode === "workspace-write" || perm.sandboxMode === "danger-full-access")
    ) {
      if (state.sandboxPicker) {
        state.sandboxPicker.setOptions(getSandboxPickerOptions(), perm.sandboxMode);
      } else {
        const sbEl = $("cx-sandbox-select");
        if (sbEl) {
          sbEl.value = perm.sandboxMode;
          sbEl.setAttribute?.("data-value", perm.sandboxMode);
        }
      }
      syncSandboxTriggerVisual(perm.sandboxMode);
    }
  }

  function renderCodexSettingsToDOM() {
    mountSettingsCenterPickers();
    const snap = state.codexSettings;
    if (!snap || typeof snap !== "object") return;
    const isEn = resolveEffectiveUILang() === "en";
    const gen = snap.general || {};
    const desk = gen.desktop || {};
    const perm = snap.permissions || {};
    const mem = snap.memory || {};
    const ext = snap.extensions || {};

    const mOpts = getSettingsModelOptions(gen.model);
    const targetModel = String(gen.model || (mOpts[0] ? mOpts[0].value : "")).trim();
    if (state.scModelPicker) {
      state.scModelPicker.setOptions(mOpts, targetModel);
    } else {
      const mLbl = $("cx-sc-model-label");
      if (mLbl) mLbl.textContent = targetModel || uiText("defaultModel");
    }
    syncSettingsEffortPickerForModel(targetModel, gen.modelReasoningEffort || "high");

    const apprOpts = getSettingsApprovalOptions();
    const targetAppr = String(perm.approvalPolicy || "on-request").trim() || "on-request";
    if (state.scApprovalPicker) {
      state.scApprovalPicker.setOptions(apprOpts, targetAppr);
    } else {
      const aLbl = $("cx-sc-approval-label");
      const hit = apprOpts.find((o) => o.value === targetAppr);
      if (aLbl) aLbl.textContent = (hit && hit.label) || targetAppr;
    }

    const maxTh = String(mem.maxConcurrentThreads || 4);
    if (state.scMaxThreadsPicker) {
      const baseTh = [1, 2, 4, 6, 8, 12, 16, 24, 32].map((n) => ({ value: String(n), label: String(n) }));
      if (!baseTh.some((o) => o.value === maxTh)) baseTh.unshift({ value: maxTh, label: maxTh });
      state.scMaxThreadsPicker.setOptions(baseTh, maxTh);
    } else if ($("cx-sc-max-threads-label")) {
      $("cx-sc-max-threads-label").textContent = maxTh;
    }

    const maxDp = String(mem.maxDepth || 2);
    if (state.scMaxDepthPicker) {
      const baseDp = [1, 2, 3, 4, 6, 8].map((n) => ({ value: String(n), label: String(n) }));
      if (!baseDp.some((o) => o.value === maxDp)) baseDp.unshift({ value: maxDp, label: maxDp });
      state.scMaxDepthPicker.setOptions(baseDp, maxDp);
    } else if ($("cx-sc-max-depth-label")) {
      $("cx-sc-max-depth-label").textContent = maxDp;
    }

    const segValues = {
      modelVerbosity: gen.modelVerbosity || "medium",
      modelReasoningSummary: gen.modelReasoningSummary || "auto",
      webSearch: gen.webSearch || "cached",
      followUpQueueMode: desk.followUpQueueMode || "queue",
      conversationDetailMode: desk.conversationDetailMode || "default",
      sandboxMode: perm.sandboxMode || "workspace-write",
    };
    if (typeof document !== "undefined" && document && typeof document.querySelectorAll === "function") {
      Array.from(document.querySelectorAll("[data-sc-seg]") || []).forEach((grp) => {
        const segKey = grp.getAttribute && grp.getAttribute("data-sc-seg");
        const want = segValues[segKey];
        if (!want || typeof grp.querySelectorAll !== "function") return;
        Array.from(grp.querySelectorAll("[data-sc-val]") || []).forEach((btn) => {
          const v = btn.getAttribute && btn.getAttribute("data-sc-val");
          if (btn.classList) btn.classList.toggle("is-active", v === want);
        });
      });

      const boolValues = {
        preventSleepWhileRunning: Boolean(desk.preventSleepWhileRunning),
        showContextWindowUsage: desk.showContextWindowUsage !== false,
        composerPlainTextMode: Boolean(desk.composerPlainTextMode),
        keepRemoteControlAwakeWhilePluggedIn: Boolean(desk.keepRemoteControlAwakeWhilePluggedIn),
        ambientSuggestionsEnabled: desk.ambientSuggestionsEnabled !== false,
        featuresMemories: Boolean(mem.featuresMemories),
        generateMemories: mem.generateMemories !== false,
        useMemories: mem.useMemories !== false,
        featuresMultiAgent: Boolean(mem.featuresMultiAgent),
      };
      Array.from(document.querySelectorAll(".mgy-sc-switch[data-sc-toggle]") || []).forEach((sw) => {
        const k = sw.getAttribute && sw.getAttribute("data-sc-toggle");
        if (!(k in boolValues)) return;
        const on = Boolean(boolValues[k]);
        if (sw.classList) sw.classList.toggle("is-on", on);
        if (sw.setAttribute) sw.setAttribute("aria-checked", String(on));
      });
    }

    const agentsInput = $("cx-sc-agents-md-input");
    if (agentsInput && (typeof document === "undefined" || document.activeElement !== agentsInput)) {
      agentsInput.value = String(mem.agentsMd || "");
      updateAgentsMdByteCounter();
    }
    const agentsPathEl = $("cx-sc-agents-md-path");
    if (agentsPathEl) {
      agentsPathEl.textContent = String(snap.agentsMdPath || "~/.codex/AGENTS.md");
    }
    const cfgPathsEl = $("mgy-pt-config-paths");
    if (cfgPathsEl) {
      cfgPathsEl.textContent =
        String(snap.configPath || "~/.codex/config.toml") +
        " · " +
        String(snap.agentsMdPath || "~/.codex/AGENTS.md");
    }

    // Trusted projects list
    const trustBox = $("cx-sc-trusted-projects-list");
    const trustCurBtn = $("cx-sc-trust-current-cwd-btn");
    const projects = Array.isArray(perm.trustedProjects) ? perm.trustedProjects : [];
    const effCwd = stripNodeHintFromPath(currentEffectiveWorkspaceCwd() || "");
    if (trustCurBtn) {
      const hasReal = Boolean(effCwd && !isNoProjectCwd(effCwd));
      const alreadyTrusted = hasReal && projects.some((p) => p && p.path === effCwd && p.trustLevel === "trusted");
      trustCurBtn.classList.toggle("hidden", !hasReal || alreadyTrusted);
    }
    if (trustBox) {
      clearElementChildren(trustBox);
      if (projects.length === 0) {
        const empty = document.createElement("div");
        empty.className = "mgy-sc-empty";
        empty.textContent = isEn ? "No project trust overrides configured in config.toml yet." : "尚未在 config.toml 中配置工程目录信任记录";
        trustBox.appendChild(empty);
      } else {
        projects.forEach((proj) => {
          if (!proj || !proj.path) return;
          const isTrusted = String(proj.trustLevel || "").toLowerCase() === "trusted";
          const row = document.createElement("div");
          row.className = "mgy-sc-ext-row";
          row.innerHTML =
            '<div class="mgy-sc-ext-main">' +
            '<div class="mgy-sc-ext-title-row">' +
            '<span class="mgy-sc-title">' + escapeHTML(basenameFromAnyPath(proj.path) || proj.path) + "</span>" +
            '<span class="mgy-sc-badge' + (isTrusted ? " is-positive" : "") + '">' +
            escapeHTML(isTrusted ? (isEn ? "Trusted" : "已信任") : (isEn ? "Untrusted" : "受限")) +
            "</span></div>" +
            '<div class="mgy-sc-mono-hint">' + escapeHTML(proj.path) + "</div></div>" +
            '<div class="mgy-sc-header-actions">' +
            '<button type="button" class="mgy-sc-btn-sm" data-sc-trust-toggle="' + escapeHTML(proj.path) + '" data-sc-trust-next="' + (isTrusted ? "untrusted" : "trusted") + '">' +
            escapeHTML(isTrusted ? (isEn ? "Restrict" : "设为受限") : (isEn ? "Trust" : "设为信任")) +
            "</button>" +
            '<button type="button" class="mgy-sc-btn-sm" data-sc-trust-remove="' + escapeHTML(proj.path) + '">' +
            escapeHTML(isEn ? "Remove" : "移除") +
            "</button></div>";
          trustBox.appendChild(row);
        });
      }
    }

    // MCP servers
    const mcpBox = $("cx-sc-mcp-list");
    if (mcpBox) {
      clearElementChildren(mcpBox);
      const servers = Array.isArray(ext.mcpServers) ? ext.mcpServers : [];
      if (servers.length === 0) {
        const empty = document.createElement("div");
        empty.className = "mgy-sc-empty";
        empty.textContent = isEn ? "No MCP servers configured in ~/.codex/config.toml." : "~/.codex/config.toml 中暂无已配置的 MCP 工具服务器";
        mcpBox.appendChild(empty);
      } else {
        servers.forEach((srv) => {
          if (!srv || !srv.name) return;
          const on = srv.enabled !== false;
          const row = document.createElement("div");
          row.className = "mgy-sc-ext-row";
          row.innerHTML =
            '<div class="mgy-sc-ext-main">' +
            '<div class="mgy-sc-ext-title-row">' +
            '<span class="mgy-sc-title">' + escapeHTML(srv.name) + "</span>" +
            (srv.transport ? '<span class="mgy-sc-badge">' + escapeHTML(srv.transport) + "</span>" : "") +
            "</div>" +
            (srv.summary ? '<div class="mgy-sc-mono-hint">' + escapeHTML(srv.summary) + "</div>" : "") +
            "</div>" +
            '<button type="button" class="mgy-sc-switch' + (on ? " is-on" : "") + '" role="switch" aria-checked="' + String(on) + '" data-sc-mcp-name="' + escapeHTML(srv.name) + '"><span class="mgy-sc-switch-thumb"></span></button>';
          mcpBox.appendChild(row);
        });
      }
    }

    // Plugins
    const plugBox = $("cx-sc-plugins-list");
    if (plugBox) {
      clearElementChildren(plugBox);
      const plugins = Array.isArray(ext.plugins) ? ext.plugins : [];
      if (plugins.length === 0) {
        const empty = document.createElement("div");
        empty.className = "mgy-sc-empty";
        empty.textContent = isEn ? "No plugins configured in [plugins]." : "[plugins] 段暂无已配置插件";
        plugBox.appendChild(empty);
      } else {
        plugins.forEach((pl) => {
          if (!pl || !pl.id) return;
          const on = Boolean(pl.enabled);
          const row = document.createElement("div");
          row.className = "mgy-sc-ext-row";
          row.innerHTML =
            '<div class="mgy-sc-ext-main">' +
            '<div class="mgy-sc-ext-title-row">' +
            '<span class="mgy-sc-title">' + escapeHTML(pl.name || pl.id) + "</span>" +
            (pl.marketplace ? '<span class="mgy-sc-badge">' + escapeHTML(pl.marketplace) + "</span>" : "") +
            "</div>" +
            '<div class="mgy-sc-mono-hint">' + escapeHTML(pl.id) + "</div></div>" +
            '<button type="button" class="mgy-sc-switch' + (on ? " is-on" : "") + '" role="switch" aria-checked="' + String(on) + '" data-sc-plugin-id="' + escapeHTML(pl.id) + '"><span class="mgy-sc-switch-thumb"></span></button>';
          plugBox.appendChild(row);
        });
      }
    }

    // Local skills (read-only)
    const skillBox = $("cx-sc-skills-list");
    if (skillBox) {
      clearElementChildren(skillBox);
      const skills = Array.isArray(ext.skills) ? ext.skills : [];
      if (skills.length === 0) {
        const empty = document.createElement("div");
        empty.className = "mgy-sc-empty";
        empty.textContent = isEn ? "No local skills found under ~/.codex/skills." : "~/.codex/skills 下暂未发现本地技能包";
        skillBox.appendChild(empty);
      } else {
        skills.forEach((sk) => {
          if (!sk || !sk.name) return;
          const row = document.createElement("div");
          row.className = "mgy-sc-ext-row";
          row.innerHTML =
            '<div class="mgy-sc-ext-main">' +
            '<div class="mgy-sc-ext-title-row">' +
            '<span class="mgy-sc-title">' + escapeHTML(sk.name) + "</span>" +
            (sk.scope ? '<span class="mgy-sc-badge">' + escapeHTML(sk.scope) + "</span>" : "") +
            "</div>" +
            (sk.description ? '<div class="mgy-sc-desc">' + escapeHTML(sk.description) + "</div>" : "") +
            (sk.dir ? '<div class="mgy-sc-mono-hint">' + escapeHTML(sk.dir) + "</div>" : "") +
            "</div>";
          skillBox.appendChild(row);
        });
      }
    }
  }

  async function loadCodexSettings(silent) {
    const targetNode = currentTargetCodexNodeId();
    const key = targetSettingsKey(targetNode);
    const request = ++state.settingsRequest;
    const current = () => request === state.settingsRequest && key === targetSettingsKey();
    state.codexSettingsSaving = false;
    if (state.settingsOwner !== key) {
      const switching = state.settingsOwner !== null;
      state.settingsOwner = key;
      state.codexSettings = state.settingsCache.get(key) || {};
      state.codexSettingsLoaded = false;
      state.codexSettingsReadOnly = false;
      state.composerChoices.clear();
      // Cached display values may be stale. Never reuse another node's permissions.
      if (switching) {
        state.models = [];
        renderModelSelect(state.activeThread?.model || "");
      }
      const agentsInput = $("cx-sc-agents-md-input");
      if (agentsInput) agentsInput.value = String(state.codexSettings.memory?.agentsMd || "");
      applyCodexSettingsToBlankComposer({ permissions: { sandboxMode: "read-only" } });
      renderCodexSettingsToDOM();
    }
    const previousSandbox = $("cx-sandbox-select")?.value;
    try {
      const data = await apiFetch(withNodeQuery("/gateway/codex/settings", targetNode));
      if (!current() || !matchesTargetNode(targetNode, data)) return null;
      if (data && typeof data === "object") {
        state.settingsCache.set(key, data);
        state.codexSettings = data;
        state.codexSettingsLoaded = true;
        setSettingsSyncPillState(state.codexSettingsReadOnly ? "readonly" : "synced");
        renderCodexSettingsToDOM();
        applyCodexSettingsToBlankComposer(data, {
          model: !state.composerChoices.has("model"),
          effort: !state.composerChoices.has("effort"),
          sandbox: !state.composerChoices.has("sandbox") && $("cx-sandbox-select")?.value === previousSandbox,
        });
      }
      return data;
    } catch (err) {
      if (current() && !silent) {
        showToast((resolveEffectiveUILang() === "en" ? "Failed to load Codex settings: " : "读取 Codex 配置失败：") + err.message, true);
      }
      return null;
    }
  }

  async function patchCodexSettings(patchPayload, customToastMsg) {
    if (!patchPayload || typeof patchPayload !== "object") return null;
    const targetNode = currentTargetCodexNodeId();
    const key = targetSettingsKey(targetNode);
    if (state.routeNodeConflict || state.pendingSwitchDetail || state.settingsOwner !== key || !state.codexSettingsLoaded) {
      showToast(resolveEffectiveUILang() === "en" ? "Reload settings first" : "请先重新加载设置", true);
      return null;
    }
    const request = ++state.settingsRequest;
    const current = () => request === state.settingsRequest && key === targetSettingsKey();
    const previousSandbox = $("cx-sandbox-select")?.value;
    const previousModel = $("cx-model-select")?.value;
    const previousEffort = $("cx-effort-select")?.value;
    state.codexSettingsSaving = true;
    setSettingsSyncPillState("saving");
    try {
      const updated = await apiFetch(withNodeQuery("/gateway/codex/settings", targetNode), {
        method: "PATCH",
        body: JSON.stringify(patchPayload),
      });
      if (!current() || !matchesTargetNode(targetNode, updated)) return null;
      if (updated && typeof updated === "object") {
        state.settingsCache.set(key, updated);
        state.codexSettings = updated;
        state.codexSettingsLoaded = true;
        state.codexSettingsReadOnly = false;
        setSettingsSyncPillState("synced");
        renderCodexSettingsToDOM();
        applyCodexSettingsToBlankComposer(updated, {
          model: $("cx-model-select")?.value === previousModel &&
            Boolean(patchPayload.general && Object.prototype.hasOwnProperty.call(patchPayload.general, "model")),
          effort: $("cx-effort-select")?.value === previousEffort &&
            Boolean(patchPayload.general && Object.prototype.hasOwnProperty.call(patchPayload.general, "modelReasoningEffort")),
          sandbox: Boolean(patchPayload.permissions && Object.prototype.hasOwnProperty.call(patchPayload.permissions, "sandboxMode")) &&
            $("cx-sandbox-select")?.value === previousSandbox,
        });
        const msg =
          customToastMsg ||
          (resolveEffectiveUILang() === "en" ? "Codex settings saved" : "已同步保存至 Codex 配置");
        showToast(msg, false);
      }
      return updated;
    } catch (err) {
      if (!current()) return null;
      if (err && err.status === 403) {
        state.codexSettingsReadOnly = true;
        setSettingsSyncPillState("readonly");
      } else {
        setSettingsSyncPillState("synced");
      }
      renderCodexSettingsToDOM();
      showToast((resolveEffectiveUILang() === "en" ? "Save failed: " : "保存配置失败：") + (err && err.message ? err.message : "Error"), true);
      return null;
    } finally {
      if (current()) state.codexSettingsSaving = false;
    }
  }

  function renderSettingsModalState() {
    const prefs =
      typeof window !== "undefined" &&
      window.AgyUIPrefs &&
      typeof window.AgyUIPrefs.getState === "function"
        ? window.AgyUIPrefs.getState()
        : {
            globalCornerRadius: 18,
            sendMessageShortcut: state.sendMessageShortcut || "",
            appTheme: "system",
            language: state.uiLanguage || "auto",
          };
    state.sendMessageShortcut = prefs.sendMessageShortcut || "";
    const radius = typeof prefs.globalCornerRadius === "number" ? prefs.globalCornerRadius : 18;
    const rVal = $("mgy-pt-radius-val");
    if (rVal) rVal.textContent = radius + "px";

    const effShortcut = prefs.sendMessageShortcut === "modEnter" ? "modEnter" : "enter";
    if (typeof document !== "undefined" && document && typeof document.querySelectorAll === "function") {
      Array.from(document.querySelectorAll("[data-theme-val]") || []).forEach((b) => {
        const v = b.getAttribute && b.getAttribute("data-theme-val");
        if (b.classList) b.classList.toggle("is-active", v === (prefs.appTheme || "system"));
      });
      Array.from(document.querySelectorAll("[data-radius-preset]") || []).forEach((b) => {
        const v = Number(b.getAttribute && b.getAttribute("data-radius-preset"));
        if (b.classList) b.classList.toggle("is-active", v === radius);
      });
      Array.from(document.querySelectorAll("[data-shortcut-val]") || []).forEach((b) => {
        const v = b.getAttribute && b.getAttribute("data-shortcut-val");
        if (b.classList) b.classList.toggle("is-active", v === effShortcut);
      });
    }
    const ptLangLbl = $("mgy-pt-lang-label");
    if (ptLangLbl) ptLangLbl.textContent = displayLabelForLanguageCode(prefs.language || state.uiLanguage);
  }

  function renderSettingsModalDynamicSections() {
    ensureMaskEmailLoaded();
    const st = state.codexStatus || {};
    const isEn = resolveEffectiveUILang() === "en";

    const maskBtn = $("mgy-pt-mask-email-btn");
    if (maskBtn) {
      maskBtn.classList.toggle("hidden", state.ptActiveTab !== "quota");
      maskBtn.classList.toggle("is-active", Boolean(state.maskQuotaEmail));
      maskBtn.textContent = state.maskQuotaEmail ? uiText("unmaskEmail") : uiText("maskEmail");
    }

    // Sidebar Account Footer (1:1 Aligned with AntiGravity)
    const accObj = st.account || {};
    const rawEmail = String(accObj.email || "").trim();
    const rawPlan = String(accObj.planType || "").trim();
    const planDisplay = rawPlan
      ? "ChatGPT " + rawPlan.charAt(0).toUpperCase() + rawPlan.slice(1)
      : "ChatGPT · Codex";
    const acctName = String(accObj.name || accObj.displayName || "").trim() || planDisplay;
    const acctEmailText = rawEmail
      ? (state.maskQuotaEmail ? maskQuotaEmailString(rawEmail) : rawEmail)
      : (isEn ? "Local Codex Account" : "本地 Codex 账号");
    const acctInitials =
      String(accObj.name || rawEmail || "CX")
        .replace(/[^A-Za-z0-9\u4e00-\u9fa5]/g, "")
        .slice(0, 2)
        .toUpperCase() || "CX";
    const footAvatar = $("mgy-pt-acct-avatar");
    const footName = $("mgy-pt-acct-name");
    const footEmail = $("mgy-pt-acct-email");
    if (footAvatar) footAvatar.textContent = acctInitials;
    if (footName) footName.textContent = acctName;
    if (footEmail) footEmail.textContent = acctEmailText;

    // Quota detail page
    const accSub = $("mgy-pt-account-sub");
    if (accSub) {
      const acc = st.account || {};
      const parts = [];
      if (acc.email) {
        parts.push(state.maskQuotaEmail ? maskQuotaEmailString(acc.email) : acc.email);
      }
      if (acc.planType) parts.push(String(acc.planType).toUpperCase());
      accSub.textContent =
        parts.length > 0
          ? parts.join(" · ")
          : isEn
          ? "Local Codex CLI / ChatGPT account"
          : "本地 Codex 守护连接账号";
    }
    const qDetail = $("mgy-pt-quota-detail");
    if (qDetail) {
      clearElementChildren(qDetail);
      const parsed = parseCodexQuotaPools(st);
      if (parsed.pools.length === 0) {
        const empty = document.createElement("div");
        empty.className = "mgy-dock-qempty";
        empty.textContent = isEn ? "No rate limit snapshot reported yet." : "暂未收到速率窗口快照";
        qDetail.appendChild(empty);
      } else {
        parsed.pools.forEach((pool) => {
          const gTitle = document.createElement("div");
          gTitle.className = "mgy-dock-qgroup-title";
          gTitle.textContent = pool.title;
          qDetail.appendChild(gTitle);
          pool.rows.forEach((r) => {
            const row = document.createElement("div");
            row.className = "mgy-dock-qrow";
            const sevCls = r.severity === "crit" ? " is-crit" : r.severity === "warn" ? " is-warn" : "";
            const resetMeta =
              r.exactResetText && r.countdown && r.countdown !== "--"
                ? r.countdown + " · " + r.exactResetText
                : (r.exactResetText || r.countdown || "--");
            row.innerHTML =
              '<span class="mgy-dock-qlabel">' +
              escapeHTML(r.label) +
              "</span>" +
              '<div class="mgy-dock-qtrack"><div class="mgy-dock-qfill' +
              sevCls +
              '" style="width:' +
              r.remainingPercent +
              '%"></div></div>' +
              '<span class="mgy-dock-qpct' +
              sevCls +
              '">' +
              r.remainingPercent +
              "%</span>" +
              '<span class="mgy-dock-qreset">' +
              escapeHTML(resetMeta) +
              "</span>";
            qDetail.appendChild(row);
          });
        });
      }
    }

    // Connection & Takeover page
    const connSum = $("mgy-pt-conn-summary");
    const takeoverBtn = $("mgy-pt-takeover-btn");
    const takeoverState = st.takeoverState || "app_closed";
    const healthy = Boolean(st.healthy);
    if (connSum) {
      if (healthy && takeoverState === "attached") {
        connSum.textContent = isEn ? "Attached live to desktop ChatGPT.app" : "已实时接管桌面 ChatGPT.app 共享守护";
      } else if (healthy && takeoverState === "unattached_stdio") {
        connSum.textContent = isEn ? "ChatGPT.app unattached; click Take Over to attach." : "桌面端尚未接入共享守护，点击右侧按钮一键接管";
      } else if (healthy) {
        connSum.textContent = isEn ? "Background Codex daemon ready" : "后台 Codex 守护在线就绪";
      } else {
        connSum.textContent = isEn ? "Connecting to Codex daemon…" : "正在连接 Codex 守护服务…";
      }
    }
    if (takeoverBtn) {
      takeoverBtn.disabled = healthy && takeoverState === "attached";
    }
    const nodesBox = $("mgy-pt-nodes-list");
    if (nodesBox) {
      clearElementChildren(nodesBox);
      state.codexStatusByNode.forEach((nodeSt, nid) => {
        const r = document.createElement("div");
        r.className = "mgy-sc-notice";
        r.textContent =
          "[" +
          nid +
          "] " +
          (nodeSt && nodeSt.healthy ? "Online" : "Offline") +
          (nodeSt && nodeSt.takeoverState ? " · " + nodeSt.takeoverState : "");
        nodesBox.appendChild(r);
      });
    }

    // About page
    const verTxt = $("mgy-pt-version-text");
    if (verTxt) {
      const v = st.version || st.daemonVersion || (state.engines.chatgpt && state.engines.chatgpt.version) || "";
      verTxt.textContent = "AnGe-Gravity · ChatGPT Codex" + (v ? " (" + v + ")" : "");
    }
  }

  // ---- Maximized Dual-State 4-Corner Icon & Floating Capsule Composer (1:1 Antigravity) ----
  function composerHasDraftOrAttachments() {
    const ta = $("cx-composer-input");
    const hasTxt = Boolean(ta && String(ta.value || "").trim().length > 0);
    const hasAtt = Array.isArray(state.attachments) && state.attachments.length > 0;
    return hasTxt || hasAtt;
  }

  function disconnectMainComposerResizeObserver() {
    if (state.mainComposerResizeObs) {
      try { state.mainComposerResizeObs.disconnect(); } catch (_) {}
      state.mainComposerResizeObs = null;
    }
  }

  function syncMainFloatingComposerSafeBottom(keepPinnedBottom) {
    if (typeof document === "undefined" || !document || !document.documentElement) return;
    const rootStyle = document.documentElement.style;
    if (!rootStyle || typeof rootStyle.setProperty !== "function") return;
    if (!state.mainMaximized || !state.mainComposerExpanded) {
      if (typeof rootStyle.removeProperty === "function") {
        rootStyle.removeProperty("--cx-main-fc-safe-bottom");
        rootStyle.removeProperty("--cx-main-fc-fab-bottom");
      }
      return;
    }
    const dock = $("cx-composer-dock");
    let h = 148;
    if (dock) {
      const oh = Number(dock.offsetHeight) || 0;
      if (oh > 0) h = oh;
      else if (typeof dock.getBoundingClientRect === "function") {
        const r = dock.getBoundingClientRect();
        if (r && r.height > 0) h = Math.round(r.height);
      }
    }
    const safeBottom = Math.max(168, h + 38);
    const fabBottom = Math.max(160, h + 34);
    rootStyle.setProperty("--cx-main-fc-safe-bottom", safeBottom + "px");
    rootStyle.setProperty("--cx-main-fc-fab-bottom", fabBottom + "px");
    if (keepPinnedBottom) {
      const vp = $("cx-stream-viewport");
      if (vp) vp.scrollTop = vp.scrollHeight;
    }
  }

  function renderMainFloatingComposerPill() {
    const host = $("cx-floating-composer-host");
    const pill = $("cx-floating-composer-pill");
    if (!host || !pill) return;
    if (!state.mainMaximized || state.mainComposerExpanded) {
      host.setAttribute("data-visible", "0");
      pill.setAttribute("data-mode", state.mainMaximized ? "expanded" : "docked");
      const trig = $("cx-floating-composer-trigger");
      if (trig) trig.setAttribute("aria-expanded", state.mainMaximized && state.mainComposerExpanded ? "true" : "false");
      return;
    }
    const ready = isComposerReadyForCurrentScope();
    const isRunning = Boolean(isActiveThreadTurnRunning(ready) || state.sending);
    const ta = $("cx-composer-input");
    const rawTxt = ta ? String(ta.value || "").trim() : "";
    const firstLine = rawTxt ? rawTxt.split(/\r?\n/)[0].trim() : "";
    const attCount = Array.isArray(state.attachments) ? state.attachments.length : 0;
    const isEn = resolveEffectiveUILang() === "en";

    pill.setAttribute("data-mode", "collapsed");
    pill.setAttribute("data-has-status", isRunning ? "true" : "false");
    pill.setAttribute("data-has-draft", firstLine ? "true" : "false");
    pill.setAttribute("data-has-attachments", attCount > 0 ? "true" : "false");

    const trig = $("cx-floating-composer-trigger");
    if (trig) trig.setAttribute("aria-expanded", "false");
    const stTxt = $("cx-floating-composer-status-text");
    if (stTxt) stTxt.textContent = uiText("workingStatus");
    const txtEl = $("cx-floating-composer-text");
    if (txtEl) txtEl.textContent = firstLine || uiText("askAnything");
    const badgeEl = $("cx-floating-composer-badge");
    if (badgeEl) {
      if (attCount > 0) {
        const attLbl = isEn ? (attCount + (attCount === 1 ? " file" : " files")) : (attCount + "个附件");
        badgeEl.innerHTML = PAPERCLIP_ATTACH_ICON_SVG + "<span>" + escapeHTML(attLbl) + "</span>";
      } else {
        badgeEl.innerHTML = "";
      }
    }
    const actBtn = $("cx-floating-composer-action");
    if (actBtn) {
      let mode = "expand";
      let label = uiText("expandComposer");
      if (isRunning && !firstLine && attCount === 0) {
        mode = "stop";
        label = uiText("stopGenerating");
      } else if (firstLine || attCount > 0) {
        mode = "send";
        label = isRunning ? uiText("steerAction") : uiText("sendAction");
      }
      actBtn.setAttribute("data-action-mode", mode);
      actBtn.setAttribute("aria-label", label);
      setTip(actBtn, label);
    }
    host.setAttribute("data-visible", "1");
  }

  function setMainComposerExpanded(nextExpanded, opts) {
    const options = opts || {};
    if (!state.mainMaximized) {
      state.mainComposerExpanded = false;
      disconnectMainComposerResizeObserver();
      if (typeof document !== "undefined" && document && document.documentElement) {
        if (typeof document.documentElement.removeAttribute === "function") {
          document.documentElement.removeAttribute("data-mgy-main-composer");
        }
      }
      syncMainFloatingComposerSafeBottom(false);
      renderMainFloatingComposerPill();
      return;
    }
    const expanded = Boolean(nextExpanded);
    state.mainComposerExpanded = expanded;
    if (typeof document !== "undefined" && document && document.documentElement) {
      document.documentElement.setAttribute("data-mgy-main-composer", expanded ? "expanded" : "collapsed");
    }
    if (!expanded) {
      disconnectMainComposerResizeObserver();
      syncMainFloatingComposerSafeBottom(false);
      renderMainFloatingComposerPill();
      if (typeof syncScrollBottomButtonVisibility === "function") {
        syncScrollBottomButtonVisibility();
      }
      return;
    }
    renderMainFloatingComposerPill();
    syncMainFloatingComposerSafeBottom(Boolean(state.scrollPinnedBottom));
    disconnectMainComposerResizeObserver();
    const dock = $("cx-composer-dock");
    if (dock && typeof ResizeObserver === "function") {
      try {
        const ro = new ResizeObserver(() => {
          syncMainFloatingComposerSafeBottom(Boolean(state.scrollPinnedBottom));
        });
        ro.observe(dock);
        state.mainComposerResizeObs = ro;
      } catch (_) {}
    }
    if (options.focusInput) {
      scheduleNextFrame(() => {
        const ta = $("cx-composer-input");
        if (ta && !ta.disabled && typeof ta.focus === "function") {
          try { ta.focus({ preventScroll: true }); } catch (_) { ta.focus(); }
        }
      });
    }
    if (typeof syncScrollBottomButtonVisibility === "function") {
      syncScrollBottomButtonVisibility();
    }
  }

  function isAnySelectOrModalOpen() {
    if (typeof window !== "undefined" && window.AgySelect && typeof window.AgySelect.isOpen === "function" && window.AgySelect.isOpen()) {
      return true;
    }
    const pop = $("mgy-sc-select-popover");
    if (pop && !pop.classList.contains("hidden") && (!pop.style || pop.style.display !== "none") && pop.childNodes && pop.childNodes.length > 0) {
      // custom-select toggles visibility via class/is-open or display
      if (pop.classList.contains("is-open") || (pop.getAttribute && pop.getAttribute("data-open") === "1")) return true;
    }
    const modalIds = [
      "mgy-pt-modal",
      "cx-search-modal",
      "cx-workspace-modal",
      "cx-rename-modal",
      "cx-takeover-modal",
      "cx-recovery-modal",
      "cx-draft-conflict-modal",
      "cx-thread-context-menu",
      "cx-engine-menu",
      "cx-composer-palette",
      "cx-outline-popover",
    ];
    for (let i = 0; i < modalIds.length; i++) {
      const m = $(modalIds[i]);
      if (m && m.classList && !m.classList.contains("hidden")) return true;
    }
    return false;
  }

  function isTargetInsideExpandedComposerSystem(target) {
    if (!target) return false;
    return Boolean(
      findClosestNode(target, (n) => {
        if (!n) return false;
        const id = n.id || "";
        if (
          id === "cx-composer-dock" ||
          id === "cx-composer-palette" ||
          id === "cx-floating-composer-host" ||
          id === "cx-main-fullscreen-btn" ||
          id === "mgy-sc-select-popover" ||
          id === "mgy-sc-select-subpopover" ||
          id === "mgy-sc-select-hover-bridge" ||
          id === "mgy-pt-modal" ||
          id === "cx-outline-popover"
        ) {
          return true;
        }
        if (n.classList && (n.classList.contains("cx-composer-wrap") || n.classList.contains("mgy-sc-select-popover"))) {
          return true;
        }
        const role = n.getAttribute ? n.getAttribute("role") : "";
        return role === "listbox" || role === "menu" || role === "dialog" || role === "alertdialog";
      })
    );
  }

  function updateMainFullscreenButtonUI() {
    const fsBtn = $("cx-main-fullscreen-btn");
    if (!fsBtn) return;
    const isMax = Boolean(state.mainMaximized);
    const wantState = isMax ? "exit" : "enter";
    if (fsBtn.getAttribute("data-fs-state") !== wantState) {
      fsBtn.setAttribute("data-fs-state", wantState);
      fsBtn.innerHTML = isMax ? MAXIMIZE_EXIT_ICON_SVG : MAXIMIZE_ENTER_ICON_SVG;
    }
    const label = isMax ? uiText("restorePane") : uiText("maximizePane");
    fsBtn.classList.toggle("is-active", isMax);
    fsBtn.classList.toggle("is-maximized", isMax);
    fsBtn.setAttribute("aria-pressed", String(isMax));
    fsBtn.setAttribute("aria-label", label);
    setTip(fsBtn, label);
  }

  function toggleMainFullscreen(forceVal) {
    const next = typeof forceVal === "boolean" ? forceVal : !state.mainMaximized;
    state.mainMaximized = next;
    if (typeof document !== "undefined" && document && document.documentElement) {
      if (next) {
        document.documentElement.setAttribute("data-mgy-main-maximized", "1");
      } else if (typeof document.documentElement.removeAttribute === "function") {
        document.documentElement.removeAttribute("data-mgy-main-maximized");
        document.documentElement.removeAttribute("data-mgy-main-composer");
      } else {
        document.documentElement.setAttribute("data-mgy-main-maximized", "0");
      }
    }
    updateMainFullscreenButtonUI();
    if (next) {
      const ta = $("cx-composer-input");
      const isFocused = Boolean(ta && typeof document !== "undefined" && document.activeElement === ta);
      const shouldStartExpanded = isFocused || composerHasDraftOrAttachments();
      setMainComposerExpanded(shouldStartExpanded, { focusInput: false });
    } else {
      setMainComposerExpanded(false, { focusInput: false });
    }
  }

  // ---- Event Bindings & Bootstrap ----
  function bindUIEvents() {
    syncSendingStateForCurrentScope();
    mountComposerPickersIfAvailable();
    ensureQuotaCollapsedLoaded();
    ensureMaskEmailLoaded();
    updateMainFullscreenButtonUI();

    if (typeof window !== "undefined" && window.AgyTooltip && typeof window.AgyTooltip.install === "function") {
      window.AgyTooltip.install();
    }
    if (typeof window !== "undefined" && window.AgyUIPrefs && typeof window.AgyUIPrefs.init === "function") {
      window.AgyUIPrefs.init({
        onChange: (snap) => {
          if (snap) {
            state.sendMessageShortcut = snap.sendMessageShortcut || "";
            syncComposerModePlaceholder();
            renderSettingsModalState();
            renderThreadsSidebar();
            scheduleConversationNavigatorFits();
          }
        },
      });
      const initSnap = window.AgyUIPrefs.getState();
      state.sendMessageShortcut = (initSnap && initSnap.sendMessageShortcut) || "";
      state.uiLanguage = (initSnap && initSnap.language) || "auto";
    }
    applyUILanguageToDOM(state.uiLanguage);

    $("cx-sidebar-toggle").addEventListener("click", toggleSidebarOrDrawer);
    const mobSbBtn = $("cx-mobile-sidebar-btn");
    if (mobSbBtn) mobSbBtn.addEventListener("click", toggleSidebarOrDrawer);
    const drawerCloseBtn = $("cx-drawer-close-btn");
    if (drawerCloseBtn) drawerCloseBtn.addEventListener("click", closeMobileDrawer);
    $("cx-drawer-backdrop").addEventListener("click", closeMobileDrawer);
    window.addEventListener?.("resize", () => {
      syncMobileViewBodyClass();
      reclampSidebarWidthOnViewportResize();
      updateSettingsNavIndicator();
      syncConversationNavigatorFits();
      if (state.mainMaximized && state.mainComposerExpanded) {
        syncMainFloatingComposerSafeBottom(false);
      }
    });

    const searchFocusBtn = $("cx-search-focus-btn");
    if (searchFocusBtn) {
      searchFocusBtn.addEventListener("click", openSearchModal);
    }
    const mobHomeSearchBtn = $("cx-mobile-home-search-btn");
    if (mobHomeSearchBtn) {
      mobHomeSearchBtn.addEventListener("click", openSearchModal);
    }
    const mobHomeSettingsBtn = $("cx-mobile-home-settings-btn");
    if (mobHomeSettingsBtn) {
      mobHomeSettingsBtn.addEventListener("click", () => openSettingsModal({ topTab: "gateway", subTab: "engines" }));
    }

    const fsMainBtn = $("cx-main-fullscreen-btn");
    if (fsMainBtn) {
      fsMainBtn.addEventListener("click", () => toggleMainFullscreen());
    }

    const moreMenuBtn = $("cx-more-menu-btn");
    if (moreMenuBtn) {
      moreMenuBtn.addEventListener("click", () => {
        if (typeof window === "undefined" || !window.AgySelect || typeof window.AgySelect.open !== "function") return;
        const isEn = resolveEffectiveUILang() === "en";
        const hasTid = Boolean(state.activeThreadId);
        const effCwd = currentEffectiveWorkspaceCwd();
        const hasRealCwd = Boolean(effCwd && !isNoProjectCwd(effCwd));
        const iconSvg = (inner) =>
          '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
          inner +
          "</svg>";
        window.AgySelect.open({
          trigger: moreMenuBtn,
          align: "end",
          minWidth: 196,
          maxHeight: 360,
          items: [
            {
              value: "new_chat",
              label: uiText("newTask"),
              leadingIcon: iconSvg('<line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>'),
              hideCheck: true,
            },
            {
              value: "switch_project",
              label: isEn ? "Switch Project…" : "切换项目…",
              leadingIcon: PROJECT_FOLDER_ICON_SVG,
              hideCheck: true,
            },
            {
              value: "create_project",
              label: uiText("createNewProject") + "…",
              leadingIcon: PROJECT_CREATE_ICON_SVG,
              hideCheck: true,
            },
            {
              value: "toggle_rail",
              label: isEn ? "Changes & Files" : "查看变更与文件",
              leadingIcon: iconSvg('<rect x="3" y="3" width="18" height="18" rx="2.5"/><line x1="15" y1="3" x2="15" y2="21"/>'),
              hideCheck: true,
            },
            {
              value: "copy_cwd",
              label: uiText("copyProjectPath"),
              leadingIcon: iconSvg('<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>'),
              disabled: !hasRealCwd,
              hideCheck: true,
            },
            {
              value: "rename",
              label: uiText("rename"),
              leadingIcon: iconSvg('<path d="M12 20h9"/><path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/>'),
              disabled: !hasTid,
              hideCheck: true,
            },
            {
              value: "archive",
              label: uiText("archive"),
              leadingIcon: iconSvg('<polyline points="21 8 21 21 3 21 3 8"/><rect x="1" y="3" width="22" height="5"/><line x1="10" y1="12" x2="14" y2="12"/>'),
              disabled: !hasTid,
              hideCheck: true,
            },
            {
              value: "refresh",
              label: isEn ? "Refresh Thread" : "刷新当前会话",
              leadingIcon: iconSvg('<polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/>'),
              hideCheck: true,
            },
          ],
          onSelect: (act) => {
            if (act === "new_chat") {
              if ($("cx-new-thread-btn")) $("cx-new-thread-btn").click();
            } else if (act === "switch_project") {
              const anchor =
                (isMobileViewport() ? $("cx-mobile-cwd-btn") : $("cx-active-cwd-chip")) ||
                $("cx-composer-cwd-btn") ||
                moreMenuBtn;
              setTimeout(() => openProjectSelectPopover(anchor, "bottom"), 0);
            } else if (act === "create_project") {
              openCreateProjectModal();
            } else if (act === "toggle_rail") {
              toggleRightRail();
            } else if (act === "copy_cwd" && hasRealCwd) {
              copyTextToClipboard(normalizeWorkspacePathForCompare(effCwd))
                .then(() => showToast(uiText("copied")))
                .catch(() => showToast(uiText("copyFailed"), true));
            } else if (act === "rename" && state.activeThreadId) {
              openRenameModal(state.activeThreadId, state.activeThreadNodeId);
            } else if (act === "archive" && state.activeThreadId) {
              handleArchiveThread(state.activeThreadId, state.activeThreadNodeId);
            } else if (act === "refresh") {
              refreshThreadsList(false);
              if (state.activeThreadId) {
                loadThreadDetail(state.activeThreadId, false, undefined, state.activeThreadNodeId);
              }
            }
          },
        });
      });
    }

    // Sidebar 3-Tab Filter (#cx-sidebar-tabs)
    const sbTabs = $("cx-sidebar-tabs");
    if (sbTabs) {
      sbTabs.addEventListener("click", (e) => {
        const expBtn = findClosestNode(e.target, (n) => n && n.id === "cx-projects-expand-toggle");
        if (expBtn) {
          e.stopPropagation();
          toggleAllProjectsExpanded();
          return;
        }
        const btn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sidebar-tab"));
        if (!btn) return;
        const nextTab = btn.getAttribute("data-sidebar-tab") || "projects";
        setSidebarTab(nextTab);
        renderThreadsSidebar();
      });
    }

    // Sidebar Quota Card & Footer Settings / Language
    const quotaCard = $("mgy-desktop-quota-card");
    if (quotaCard) {
      quotaCard.addEventListener("click", (e) => {
        const hitAction = findClosestNode(e.target, (n) => n && n.id === "mgy-desktop-quota-refresh");
        if (hitAction) return;
        state.quotaCollapsed = !state.quotaCollapsed;
        quotaCard.classList.toggle("is-collapsed", state.quotaCollapsed);
        try {
          localStorage.setItem(LS_QUOTA_COLLAPSED, state.quotaCollapsed ? "1" : "0");
        } catch (_) {}
      });
    }
    const quotaRefreshBtn = $("mgy-desktop-quota-refresh");
    if (quotaRefreshBtn) {
      quotaRefreshBtn.addEventListener("click", (e) => {
        e.stopPropagation();
        refreshCodexQuotaStatus();
      });
    }
    const openSettingsBtn = $("cx-open-settings-btn");
    if (openSettingsBtn) {
      openSettingsBtn.addEventListener("click", () => {
        closeMobileDrawer();
        openSettingsModal({ topTab: "gateway", subTab: "engines" });
      });
    }
    const footerLangBtn = $("mgy-desktop-lang-select");
    if (footerLangBtn) {
      footerLangBtn.addEventListener("click", () => openLanguageSelectPopover(footerLangBtn, "top"));
    }

    // Unified Settings Center Modal Events (#mgy-pt-modal)
    const ptModal = $("mgy-pt-modal");
    if (ptModal) {
      ptModal.addEventListener("click", (e) => {
        if (e.target === ptModal) {
          closeSettingsModal();
          return;
        }
        const topTabBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-top-tab"));
        if (topTabBtn) {
          switchUnifiedTopTab(topTabBtn.getAttribute("data-sc-top-tab"));
          return;
        }
        const tabBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-pt-tab"));
        if (tabBtn) {
          switchSettingsTab(tabBtn.getAttribute("data-pt-tab"));
          return;
        }
        const segBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-val"));
        if (segBtn) {
          const grp = findClosestNode(segBtn, (n) => n && n.getAttribute && n.getAttribute("data-sc-seg"));
          const segKey = grp ? grp.getAttribute("data-sc-seg") : "";
          const val = segBtn.getAttribute("data-sc-val");
          if (segKey && val) {
            if (typeof grp.querySelectorAll === "function") {
              Array.from(grp.querySelectorAll("[data-sc-val]") || []).forEach((b) => {
                if (b.classList) b.classList.toggle("is-active", b === segBtn);
              });
            }
            if (segKey === "modelVerbosity" || segKey === "modelReasoningSummary" || segKey === "webSearch") {
              patchCodexSettings({ general: { [segKey]: val } });
            } else if (segKey === "followUpQueueMode" || segKey === "conversationDetailMode") {
              patchCodexSettings({ general: { desktop: { [segKey]: val } } });
            } else if (segKey === "sandboxMode") {
              patchCodexSettings({ permissions: { sandboxMode: val } });
            }
          }
          return;
        }
        const toggleBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-toggle"));
        if (toggleBtn) {
          const key = toggleBtn.getAttribute("data-sc-toggle");
          const nextOn = !(toggleBtn.classList && toggleBtn.classList.contains("is-on"));
          if (toggleBtn.classList) toggleBtn.classList.toggle("is-on", nextOn);
          if (toggleBtn.setAttribute) toggleBtn.setAttribute("aria-checked", String(nextOn));
          if (
            key === "preventSleepWhileRunning" ||
            key === "showContextWindowUsage" ||
            key === "composerPlainTextMode" ||
            key === "keepRemoteControlAwakeWhilePluggedIn" ||
            key === "ambientSuggestionsEnabled"
          ) {
            patchCodexSettings({ general: { desktop: { [key]: nextOn } } });
          } else if (
            key === "featuresMemories" ||
            key === "generateMemories" ||
            key === "useMemories" ||
            key === "featuresMultiAgent"
          ) {
            patchCodexSettings({ memory: { [key]: nextOn } });
          }
          return;
        }
        const mcpSw = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-mcp-name"));
        if (mcpSw) {
          const name = mcpSw.getAttribute("data-sc-mcp-name");
          const nextOn = !(mcpSw.classList && mcpSw.classList.contains("is-on"));
          if (mcpSw.classList) mcpSw.classList.toggle("is-on", nextOn);
          if (mcpSw.setAttribute) mcpSw.setAttribute("aria-checked", String(nextOn));
          patchCodexSettings({ extensions: { mcpServerEnabled: { [name]: nextOn } } });
          return;
        }
        const plugSw = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-plugin-id"));
        if (plugSw) {
          const pid = plugSw.getAttribute("data-sc-plugin-id");
          const nextOn = !(plugSw.classList && plugSw.classList.contains("is-on"));
          if (plugSw.classList) plugSw.classList.toggle("is-on", nextOn);
          if (plugSw.setAttribute) plugSw.setAttribute("aria-checked", String(nextOn));
          patchCodexSettings({ extensions: { pluginEnabled: { [pid]: nextOn } } });
          return;
        }
        const trustToggle = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-trust-toggle"));
        if (trustToggle) {
          const p = trustToggle.getAttribute("data-sc-trust-toggle");
          const nextLevel = trustToggle.getAttribute("data-sc-trust-next") || "trusted";
          if (p) patchCodexSettings({ permissions: { projectTrust: [{ path: p, trustLevel: nextLevel }] } });
          return;
        }
        const trustRem = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-sc-trust-remove"));
        if (trustRem) {
          const p = trustRem.getAttribute("data-sc-trust-remove");
          if (p) patchCodexSettings({ permissions: { projectTrust: [{ path: p, trustLevel: "remove" }] } });
        }
      });
    }
    const ptCloseBtn = $("mgy-pt-close-btn");
    if (ptCloseBtn) ptCloseBtn.addEventListener("click", closeSettingsModal);
    const ptSheetGrip = $("mgy-pt-sheet-grip");
    if (ptSheetGrip) {
      let gripStartY = null;
      ptSheetGrip.addEventListener("pointerdown", (ev) => {
        gripStartY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
      });
      ptSheetGrip.addEventListener("pointerup", (ev) => {
        const endY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
        if (gripStartY !== null && endY !== null && endY - gripStartY >= 36) {
          closeSettingsModal();
        }
        gripStartY = null;
      });
      ptSheetGrip.addEventListener("click", closeSettingsModal);
    }
    const ptAcctFooter = $("mgy-pt-account-footer");
    if (ptAcctFooter) {
      ptAcctFooter.addEventListener("click", () => {
        switchSettingsTab("quota");
      });
    }
    const refreshAllSettingsCenter = async () => {
      await Promise.all([loadCodexSettings(false), refreshCodexQuotaStatus()]);
    };
    const ptHdrRefreshBtn = $("mgy-pt-header-refresh-btn");
    if (ptHdrRefreshBtn) ptHdrRefreshBtn.addEventListener("click", refreshAllSettingsCenter);
    const ptMaskEmailBtn = $("mgy-pt-mask-email-btn");
    if (ptMaskEmailBtn) {
      ptMaskEmailBtn.addEventListener("click", () => {
        ensureMaskEmailLoaded();
        state.maskQuotaEmail = !state.maskQuotaEmail;
        try {
          localStorage.setItem(LS_MASK_QUOTA_EMAIL, state.maskQuotaEmail ? "1" : "0");
        } catch (_) {}
        renderSettingsModalDynamicSections();
      });
    }
    const trustCurCwdBtn = $("cx-sc-trust-current-cwd-btn");
    if (trustCurCwdBtn) {
      trustCurCwdBtn.addEventListener("click", () => {
        const effCwd = stripNodeHintFromPath(currentEffectiveWorkspaceCwd() || "");
        if (effCwd && !isNoProjectCwd(effCwd)) {
          patchCodexSettings({ permissions: { projectTrust: [{ path: effCwd, trustLevel: "trusted" }] } });
        }
      });
    }
    const agentsMdInput = $("cx-sc-agents-md-input");
    if (agentsMdInput) {
      agentsMdInput.addEventListener("input", updateAgentsMdByteCounter);
    }
    const saveAgentsMdBtn = $("cx-sc-save-agents-md-btn");
    if (saveAgentsMdBtn) {
      saveAgentsMdBtn.addEventListener("click", () => {
        const val = agentsMdInput ? String(agentsMdInput.value || "") : "";
        const isEn = resolveEffectiveUILang() === "en";
        patchCodexSettings(
          { memory: { agentsMd: val } },
          isEn ? "Global AGENTS.md instructions saved" : "已保存全局 AGENTS.md 规则指令"
        );
      });
    }
    const ptQuotaRefresh = $("mgy-pt-quota-refresh-btn");
    if (ptQuotaRefresh) ptQuotaRefresh.addEventListener("click", refreshCodexQuotaStatus);
    const ptTakeoverBtn = $("mgy-pt-takeover-btn");
    if (ptTakeoverBtn) {
      ptTakeoverBtn.addEventListener("click", () => {
        closeSettingsModal();
        state.takeoverModalOpen = true;
        state.takeoverFrozenInvalidated = false;
        state.takeoverTargetNodeId = currentTargetCodexNodeId();
        $("cx-takeover-modal").classList.remove("hidden");
      });
    }

    // Maximized Floating Capsule Composer Events (#cx-floating-composer-host)
    const fcTrigger = $("cx-floating-composer-trigger");
    if (fcTrigger) {
      fcTrigger.addEventListener("click", (e) => {
        if (e && typeof e.preventDefault === "function") e.preventDefault();
        if (e && typeof e.stopPropagation === "function") e.stopPropagation();
        setMainComposerExpanded(true, { focusInput: true });
      });
    }
    const fcActionBtn = $("cx-floating-composer-action");
    if (fcActionBtn) {
      fcActionBtn.addEventListener("click", (e) => {
        if (e && typeof e.preventDefault === "function") e.preventDefault();
        if (e && typeof e.stopPropagation === "function") e.stopPropagation();
        const mode = fcActionBtn.getAttribute("data-action-mode") || "expand";
        if (mode === "stop" || mode === "send") {
          handlePrimaryComposerAction();
        } else {
          setMainComposerExpanded(true, { focusInput: true });
        }
      });
    }

    // Right Split Aux Pane & Sash Resizer
    const railToggleBtn = $("cx-right-rail-toggle");
    if (railToggleBtn) railToggleBtn.addEventListener("click", toggleRightRail);
    const railCloseBtn = $("cx-rail-close-btn");
    if (railCloseBtn) railCloseBtn.addEventListener("click", closeRightRail);
    const railBackdrop = $("cx-rail-backdrop");
    if (railBackdrop) railBackdrop.addEventListener("click", closeRightRail);
    const railGrip = $("cx-rail-sheet-grip");
    if (railGrip) railGrip.addEventListener("click", closeRightRail);
    const railMaxBtn = $("cx-rail-maximize-btn");
    if (railMaxBtn) railMaxBtn.addEventListener("click", toggleRightRailMaximize);
    const railRefreshBtn = $("cx-rail-refresh-btn");
    if (railRefreshBtn) {
      railRefreshBtn.addEventListener("click", () => {
        state.railGitDiffCache.clear();
        state.railTreeCache.clear();
        renderRightRailActiveTab(true);
      });
    }
    const rightRailEl = $("cx-right-rail");
    if (rightRailEl) {
      rightRailEl.addEventListener("click", async (e) => {
        const tBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-rail-tab"));
        if (tBtn) {
          switchRightRailTab(tBtn.getAttribute("data-rail-tab"));
          return;
        }
        const copyFileBtn = findClosestNode(
          e.target,
          (n) => n && n.getAttribute && n.getAttribute("data-copy-rail-file") === "1"
        );
        if (copyFileBtn) {
          if (copyFileBtn.disabled) return;
          const viewerEl = $("cx-rail-file-viewer");
          const rawText =
            state.railActiveFile && state.railActiveFile.loaded
              ? String(state.railActiveFile.content || "")
              : viewerEl && typeof viewerEl.__fileContent === "string"
              ? viewerEl.__fileContent
              : "";
          const ok = await copyTextToClipboard(rawText);
          if (ok) {
            showToast(uiText("copied"), false);
          } else {
            showToast(uiText("copyFailed"), true);
          }
          return;
        }
        const copyCodeBtn = findClosestNode(
          e.target,
          (n) => n && n.getAttribute && n.getAttribute("data-copy-code") === "1"
        );
        if (copyCodeBtn) {
          const wrap = findClosestNode(copyCodeBtn, (n) => n && String(n.className || "").includes("cx-code-wrap"));
          const codeEl = wrap && typeof wrap.querySelector === "function" ? wrap.querySelector("code") : null;
          const rawCode = codeEl ? codeEl.textContent || "" : "";
          const ok = await copyTextToClipboard(rawCode);
          if (ok) {
            showToast(uiText("copied"), false);
          } else {
            showToast(uiText("copyFailed"), true);
          }
          return;
        }
        const railFileChip = findClosestNode(
          e.target,
          (n) => n && n.getAttribute && n.getAttribute("data-ws-file-path")
        );
        if (railFileChip) {
          const fpath = railFileChip.getAttribute("data-ws-file-path");
          const fline = Number(railFileChip.getAttribute("data-ws-file-line") || 0);
          const basePath = state.railActiveFile && state.railActiveFile.path ? state.railActiveFile.path : "";
          if (fpath) openFileInRailViewer(fpath, "", false, basePath, fline);
          return;
        }
      });
    }
    const railFileSearch = $("cx-rail-file-search");
    if (railFileSearch) {
      railFileSearch.addEventListener("input", (e) => {
        state.railSearchQuery = e.target.value || "";
        if (state.railSearchTimer) clearTimeout(state.railSearchTimer);
        state.railSearchTimer = setTimeout(() => {
          state.railSearchTimer = null;
          renderRailFilesTab(false);
        }, 180);
      });
    }
    const sidebarResizer = $("cx-sidebar-resizer");
    if (sidebarResizer) {
      sidebarResizer.addEventListener("pointerdown", (e) => {
        if (isMobileViewport()) return;
        if (e && typeof e.button === "number" && e.button !== 0) return;
        const sbEl = $("cx-sidebar");
        if (!sbEl || (sbEl.classList && sbEl.classList.contains("is-collapsed")) || state.mainMaximized) return;
        if (e && typeof e.preventDefault === "function") e.preventDefault();
        const sbRect = typeof sbEl.getBoundingClientRect === "function" ? sbEl.getBoundingClientRect() : null;
        const startWidth = (sbRect && sbRect.width >= MIN_SIDEBAR_WIDTH_PX) ? sbRect.width : (state.sidebarWidthPx || DEFAULT_SIDEBAR_WIDTH_PX);
        const startX = Number(e && e.clientX) || startWidth;
        const pointerId = e && e.pointerId;
        if (pointerId !== undefined && typeof sidebarResizer.setPointerCapture === "function") {
          try { sidebarResizer.setPointerCapture(pointerId); } catch (_) {}
        }
        sidebarResizer.classList.add("is-dragging");
        if (typeof document !== "undefined" && document && document.body && document.body.classList) {
          document.body.classList.add("is-sidebar-resizing");
        }
        let latestWidth = clampSidebarWidthPx(startWidth);
        let didMove = false;
        const onMove = (mv) => {
          const curX = Number(mv && mv.clientX);
          if (!Number.isFinite(curX)) return;
          didMove = true;
          const candidate = startWidth + (curX - startX);
          latestWidth = applySidebarWidthPx(candidate, { persist: false, custom: true });
        };
        const finishDrag = () => {
          sidebarResizer.classList.remove("is-dragging");
          if (typeof document !== "undefined" && document && document.body && document.body.classList) {
            document.body.classList.remove("is-sidebar-resizing");
          }
          if (pointerId !== undefined && typeof sidebarResizer.releasePointerCapture === "function") {
            try { sidebarResizer.releasePointerCapture(pointerId); } catch (_) {}
          }
          window.removeEventListener?.("pointermove", onMove);
          window.removeEventListener?.("pointerup", finishDrag);
          window.removeEventListener?.("pointercancel", finishDrag);
          if (didMove) {
            applySidebarWidthPx(latestWidth, { persist: true, custom: true });
          }
        };
        window.addEventListener?.("pointermove", onMove);
        window.addEventListener?.("pointerup", finishDrag);
        window.addEventListener?.("pointercancel", finishDrag);
      });
      sidebarResizer.addEventListener("dblclick", (e) => {
        if (isMobileViewport()) return;
        if (e && typeof e.preventDefault === "function") e.preventDefault();
        resetSidebarWidthToDefault();
      });
    }
    const splitSash = $("cx-split-sash");
    if (splitSash) {
      splitSash.addEventListener("pointerdown", (e) => {
        if (isMobileViewport() || !state.railOpen || state.railMaximized) return;
        e.preventDefault();
        const splitHost = $("cx-aux-split");
        if (!splitHost || typeof splitHost.getBoundingClientRect !== "function") return;
        splitSash.classList.add("is-dragging");
        const onMove = (mv) => {
          const rect = splitHost.getBoundingClientRect();
          if (!rect || rect.width <= 680) return;
          const minMain = 340;
          const maxMain = rect.width - 320;
          const clampedPx = Math.max(minMain, Math.min(maxMain, mv.clientX - rect.left));
          const pct = Math.round((clampedPx / rect.width) * 1000) / 10;
          if (splitHost.style && typeof splitHost.style.setProperty === "function") {
            splitHost.style.setProperty("--cx-main-pane-pct", pct + "%");
          }
        };
        const onUp = () => {
          splitSash.classList.remove("is-dragging");
          window.removeEventListener?.("pointermove", onMove);
          window.removeEventListener?.("pointerup", onUp);
        };
        window.addEventListener?.("pointermove", onMove);
        window.addEventListener?.("pointerup", onUp);
      });
    }

    // Composer Top Context Bar Controls
    const nodeCtxBtn = $("cx-composer-node-btn");
    if (nodeCtxBtn) {
      nodeCtxBtn.addEventListener("click", () => {
        if (typeof window === "undefined" || !window.AgySelect || typeof window.AgySelect.open !== "function") return;
        if (typeof window.AgySelect.isOpenFor === "function" && window.AgySelect.isOpenFor(nodeCtxBtn)) {
          window.AgySelect.close();
          return;
        }
        const nodeIds = new Set(["local"]);
        state.seenNodeIds.forEach((n) => { if (n) nodeIds.add(n); });
        const curNode = currentTargetCodexNodeId() || "local";
        const items = Array.from(nodeIds).map((nid) => ({
          value: nid,
          label: nid === "local" ? uiText("localNode") : nid,
        }));
        window.AgySelect.open({
          trigger: nodeCtxBtn,
          preferPlacement: "top",
          value: curNode,
          items,
          onSelect: (pickedNode) => {
            if (pickedNode !== curNode) {
              enterNewThreadMode("", pickedNode);
            }
          },
        });
      });
    }
    const turnPrevBtn = $("cx-turn-prev-btn");
    if (turnPrevBtn) turnPrevBtn.addEventListener("click", () => jumpToTurnOffset(-1));
    const turnOutlineBtn = $("cx-turn-outline-btn");
    if (turnOutlineBtn) {
      turnOutlineBtn.addEventListener("click", (ev) => {
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        toggleTurnOutlinePopover();
      });
    }
    const turnNextBtn = $("cx-turn-next-btn");
    if (turnNextBtn) turnNextBtn.addEventListener("click", () => jumpToTurnOffset(1));
    const outlinePop = $("cx-outline-popover");
    if (outlinePop) {
      outlinePop.addEventListener("click", (ev) => {
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      });
    }
    const outlineTopBtn = $("cx-outline-top-btn");
    if (outlineTopBtn) {
      outlineTopBtn.addEventListener("click", () => {
        closeTurnOutlinePopover();
        scrollStreamToTop();
      });
    }
    const outlineBottomBtn = $("cx-outline-bottom-btn");
    if (outlineBottomBtn) {
      outlineBottomBtn.addEventListener("click", () => {
        closeTurnOutlinePopover();
        scrollStreamToBottom(true, { smooth: true });
      });
    }
    const outlineFilterInput = $("cx-outline-filter");
    if (outlineFilterInput) {
      outlineFilterInput.addEventListener("input", () => {
        state.outlineFilter = String(outlineFilterInput.value || "");
        renderTurnOutlinePopover();
      });
      outlineFilterInput.addEventListener("keydown", (ev) => {
        if (!ev) return;
        if (ev.key === "Escape") {
          closeTurnOutlinePopover();
          return;
        }
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      });
    }
    if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
      window.addEventListener("resize", () => {
        if (state.outlineOpen) positionTurnOutlinePopover();
      });
      window.addEventListener("blur", () => {
        resetStreamOverlayScrollbarState();
      });
    }
    const composerBranchBtn = $("cx-composer-branch-btn");
    if (composerBranchBtn) {
      composerBranchBtn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        openComposerBranchPicker(composerBranchBtn);
      });
    }
    const convoNavEl = $("cx-conversation-navigator");
    const convoNavList = $("cx-conversation-navigator-list");
    if (convoNavList) {
      const findDotBtn = (target) =>
        findClosestNode(target, (n) => n && n.getAttribute && n.getAttribute("data-testid") === "conversation-navigator-turn");
      convoNavList.addEventListener("pointerover", (ev) => {
        const dotBtn = findDotBtn(ev.target);
        if (dotBtn) showConversationNavigatorCard(dotBtn);
      });
      convoNavList.addEventListener("mouseover", (ev) => {
        const dotBtn = findDotBtn(ev.target);
        if (dotBtn) showConversationNavigatorCard(dotBtn);
      });
      convoNavList.addEventListener("focusin", (ev) => {
        const dotBtn = findDotBtn(ev.target);
        if (dotBtn) showConversationNavigatorCard(dotBtn);
      });
      convoNavList.addEventListener("click", (ev) => {
        const dotBtn = findDotBtn(ev.target);
        if (!dotBtn) return;
        const rawIdx = Number(dotBtn.getAttribute("data-turn-index"));
        if (!Number.isFinite(rawIdx)) return;
        hideConversationNavigatorCard();
        jumpToTurnIndex(rawIdx + 1);
      });
    }
    if (convoNavEl) {
      ensureConversationNavigatorResizeObserver();
      convoNavEl.addEventListener("pointerleave", () => hideConversationNavigatorCard());
      convoNavEl.addEventListener("mouseleave", () => hideConversationNavigatorCard());
      convoNavEl.addEventListener("focusout", (ev) => {
        const rel = ev && ev.relatedTarget;
        if (!rel || (typeof convoNavEl.contains === "function" && !convoNavEl.contains(rel))) {
          hideConversationNavigatorCard();
        }
      });
    }

    // Delegated Stream Interactions (Code Copy, Workspace File Chips, User Expand, Lightbox, Turn Review)
    const streamListEl = $("cx-stream-list");
    if (streamListEl) {
      streamListEl.addEventListener("click", async (e) => {
        const copyBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-copy-code") === "1");
        if (copyBtn) {
          const wrap = findClosestNode(copyBtn, (n) => n && String(n.className || "").includes("cx-code-wrap"));
          const codeEl = wrap && typeof wrap.querySelector === "function" ? wrap.querySelector("code") : null;
          const rawCode = codeEl ? codeEl.textContent || "" : "";
          const ok = await copyTextToClipboard(rawCode);
          if (ok) {
            showToast(uiText("copied"), false);
          } else {
            showToast(uiText("copyFailed"), true);
          }
          return;
        }
        const fileChip = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-ws-file-path"));
        if (fileChip) {
          const fpath = fileChip.getAttribute("data-ws-file-path");
          const fline = Number(fileChip.getAttribute("data-ws-file-line") || 0);
          if (fpath) openWorkspaceFileInRail(fpath, fline);
          return;
        }
        const expandBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-user-expand-key"));
        if (expandBtn) {
          const key = expandBtn.getAttribute("data-user-expand-key");
          const bubble = findClosestNode(expandBtn, (n) => n && String(n.className || "").includes("cx-user-bubble"));
          const bodyEl = bubble && typeof bubble.querySelector === "function" ? bubble.querySelector(".cx-user-text-body") : null;
          const openNow = !state.expandedUserBubbles.has(key);
          if (openNow) {
            state.expandedUserBubbles.add(key);
            if (bodyEl && bodyEl.classList) bodyEl.classList.remove("is-collapsed");
            expandBtn.textContent = uiText("collapseFull");
          } else {
            state.expandedUserBubbles.delete(key);
            if (bodyEl && bodyEl.classList) bodyEl.classList.add("is-collapsed");
            expandBtn.textContent = uiText("expandFull");
          }
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
          return;
        }
        const thumbImg = findClosestNode(
          e.target,
          (n) =>
            n &&
            n.getAttribute &&
            (n.getAttribute("data-lightbox-src") ||
              (String(n.tagName || "").toUpperCase() === "IMG" &&
                n.getAttribute("src") &&
                findClosestNode(n, (p) => p && String(p.className || "").includes("cx-md-body"))))
        );
        if (thumbImg) {
          if (typeof window !== "undefined" && window.AgyLightbox && typeof window.AgyLightbox.open === "function") {
            const gallery = collectActiveThreadLightboxItems(thumbImg);
            if (gallery.items.length > 0) {
              window.AgyLightbox.open({ items: gallery.items, index: gallery.index, triggerEl: thumbImg });
            }
          }
          if (typeof noteUserStreamFoldInteraction === "function") {
            noteUserStreamFoldInteraction();
          }
          return;
        }
        const revBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-open-rail-review") === "1");
        if (revBtn) {
          openRightRail("review");
          return;
        }
        const copyTurnBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-cx-copy-turn"));
        if (copyTurnBtn) {
          const tid = copyTurnBtn.getAttribute("data-cx-copy-turn") || "";
          const td = state.activeThread;
          const turnObj = td && Array.isArray(td.turns) ? td.turns.find((t) => t && t.id === tid) : null;
          const replyTxt = extractTurnReplyCopyText(turnObj);
          const isEn = resolveEffectiveUILang() === "en";
          if (!replyTxt) {
            showToast(isEn ? "No reply text to copy" : "暂无可复制的回复内容", true);
            return;
          }
          copyTextToClipboard(replyTxt).then((ok) => {
            showToast(ok ? (isEn ? "Copied reply" : "已复制回复内容") : (isEn ? "Copy failed" : "复制失败"), !ok);
          });
          return;
        }
        const feedbackTurnBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-cx-feedback-turn"));
        if (feedbackTurnBtn) {
          e.stopPropagation();
          const tid = feedbackTurnBtn.getAttribute("data-cx-feedback-turn") || "";
          const curVal = getTurnFeedback(tid);
          const isEn = resolveEffectiveUILang() === "en";
          if (typeof window !== "undefined" && window.AgySelect && typeof window.AgySelect.open === "function") {
            const thumbUpSvg = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/></svg>';
            const thumbDownSvg = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="M17 14V2"/><path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/></svg>';
            window.AgySelect.open({
              trigger: feedbackTurnBtn,
              preferPlacement: "top",
              value: curVal,
              items: [
                { value: "up", label: isEn ? "Helpful" : "有帮助", leadingIcon: thumbUpSvg },
                { value: "down", label: isEn ? "Not helpful" : "待改进", leadingIcon: thumbDownSvg },
              ],
              onSelect: (picked) => {
                const next = picked === curVal ? "" : picked;
                setTurnFeedback(tid, next);
                refreshTurnFooterUI(tid);
                showToast(
                  next
                    ? (next === "up" ? (isEn ? "Marked helpful" : "已反馈：有帮助") : (isEn ? "Feedback saved" : "已记录改进反馈"))
                    : (isEn ? "Feedback cleared" : "已取消反馈"),
                  false
                );
              },
            });
          } else {
            const next = curVal === "up" ? "" : "up";
            setTurnFeedback(tid, next);
            refreshTurnFooterUI(tid);
            showToast(next ? (isEn ? "Marked helpful" : "已反馈：有帮助") : (isEn ? "Feedback cleared" : "已取消反馈"), false);
          }
          return;
        }
        const speakTurnBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-cx-speak-turn"));
        if (speakTurnBtn) {
          const tid = speakTurnBtn.getAttribute("data-cx-speak-turn") || "";
          const td = state.activeThread;
          const turnObj = td && Array.isArray(td.turns) ? td.turns.find((t) => t && t.id === tid) : null;
          toggleTurnSpeech(turnObj);
          return;
        }
        const moreTurnBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-cx-more-turn"));
        if (moreTurnBtn) {
          e.stopPropagation();
          const tid = moreTurnBtn.getAttribute("data-cx-more-turn") || "";
          const td = state.activeThread;
          const turnObj = td && Array.isArray(td.turns) ? td.turns.find((t) => t && t.id === tid) : null;
          const isEn = resolveEffectiveUILang() === "en";
          const hasUserPrompt = Boolean(extractTurnUserPromptText(turnObj));
          const isSpeaking = activeSpeechTurnId === tid;
          if (typeof window !== "undefined" && window.AgySelect && typeof window.AgySelect.open === "function") {
            const menuItems = [];
            if (hasUserPrompt) {
              menuItems.push({
                value: "edit_prompt",
                label: isEn ? "Edit & re-ask prompt" : "重新编辑提问",
                leadingIcon: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.83 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/></svg>',
              });
            }
            menuItems.push({
              value: "copy_md",
              label: isEn ? "Copy as Markdown" : "复制为 Markdown",
              leadingIcon: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>',
            });
            menuItems.push({
              value: "speak",
              label: isSpeaking ? (isEn ? "Stop reading" : "停止朗读") : (isEn ? "Read aloud" : "朗读回复"),
              leadingIcon: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/></svg>',
            });
            window.AgySelect.open({
              trigger: moreTurnBtn,
              preferPlacement: "top",
              value: "",
              items: menuItems,
              onSelect: (action) => {
                if (action === "edit_prompt") {
                  const promptTxt = extractTurnUserPromptText(turnObj);
                  if (!promptTxt) return;
                  if (state.mainMaximized && !state.mainComposerExpanded && typeof setMainComposerExpanded === "function") {
                    setMainComposerExpanded(true, { focusInput: false });
                  }
                  const ta = $("cx-composer-input");
                  if (ta) {
                    ta.value = promptTxt;
                    if (typeof ta.dispatchEvent === "function") {
                      ta.dispatchEvent(typeof Event === "function" ? new Event("input", { bubbles: true }) : { type: "input", bubbles: true });
                    }
                    focusWithoutScroll(ta);
                  }
                  showToast(isEn ? "Loaded into composer" : "已填入输入框");
                } else if (action === "copy_md") {
                  const replyTxt = extractTurnReplyCopyText(turnObj);
                  if (!replyTxt) {
                    showToast(isEn ? "No reply text to copy" : "暂无可复制的回复内容", true);
                    return;
                  }
                  copyTextToClipboard(replyTxt).then((ok) => {
                    showToast(ok ? (isEn ? "Copied Markdown" : "已复制 Markdown") : (isEn ? "Copy failed" : "复制失败"), !ok);
                  });
                } else if (action === "speak") {
                  toggleTurnSpeech(turnObj);
                }
              },
            });
          }
          return;
        }
        const copyUserBtn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-cx-copy-user"));
        if (copyUserBtn) {
          const ref = String(copyUserBtn.getAttribute("data-cx-copy-user") || "");
          const sepIdx = ref.indexOf("::");
          const tid = sepIdx >= 0 ? ref.slice(0, sepIdx) : ref;
          const iid = sepIdx >= 0 ? ref.slice(sepIdx + 2) : "";
          const td = state.activeThread;
          const turnObj = td && Array.isArray(td.turns) ? td.turns.find((t) => t && t.id === tid) : null;
          const userTxt = extractTurnUserPromptText(turnObj, iid);
          const isEn = resolveEffectiveUILang() === "en";
          if (!userTxt) {
            showToast(isEn ? "No text to copy" : "暂无可复制的提问内容", true);
            return;
          }
          copyTextToClipboard(userTxt).then((ok) => {
            showToast(ok ? (isEn ? "Copied" : "已复制") : (isEn ? "Copy failed" : "复制失败"), !ok);
          });
          return;
        }
        const reuseUserBtn = findClosestNode(
          e.target,
          (n) => n && n.getAttribute && (n.getAttribute("data-cx-reuse-user") || n.getAttribute("data-cx-reuse-turn"))
        );
        if (reuseUserBtn) {
          const userRef = reuseUserBtn.getAttribute("data-cx-reuse-user") || "";
          const turnRef = reuseUserBtn.getAttribute("data-cx-reuse-turn") || "";
          let tid = turnRef;
          let iid = "";
          if (userRef) {
            const sepIdx = userRef.indexOf("::");
            tid = sepIdx >= 0 ? userRef.slice(0, sepIdx) : userRef;
            iid = sepIdx >= 0 ? userRef.slice(sepIdx + 2) : "";
          }
          const td = state.activeThread;
          const turnObj = td && Array.isArray(td.turns) ? td.turns.find((t) => t && t.id === tid) : null;
          const promptTxt = extractTurnUserPromptText(turnObj, iid);
          const isEn = resolveEffectiveUILang() === "en";
          if (!promptTxt) {
            showToast(isEn ? "No prompt text found" : "未找到可填入的提问文本", true);
            return;
          }
          if (state.mainMaximized && !state.mainComposerExpanded && typeof setMainComposerExpanded === "function") {
            setMainComposerExpanded(true, { focusInput: false });
          }
          const ta = $("cx-composer-input");
          if (ta) {
            ta.value = promptTxt;
            if (typeof ta.dispatchEvent === "function") {
              ta.dispatchEvent(typeof Event === "function" ? new Event("input", { bubbles: true }) : { type: "input", bubbles: true });
            }
            focusWithoutScroll(ta);
            if (typeof ta.setSelectionRange === "function") {
              try { ta.setSelectionRange(promptTxt.length, promptTxt.length); } catch (_) {}
            }
          }
          showToast(isEn ? "Loaded into composer" : "已填入输入框");
          return;
        }
      });
    }

    // Platform Title Dropdown
    $("cx-engine-trigger").addEventListener("click", (e) => {
      e.stopPropagation();
      const trigger = $("cx-engine-trigger");
      if (trigger && trigger.classList && trigger.classList.contains("is-static")) return;
      const menu = $("cx-engine-menu");
      const open = menu.classList.toggle("hidden") === false;
      trigger.setAttribute("aria-expanded", String(open));
    });

    $("cx-switch-to-antigravity").addEventListener("click", () => {
      rememberActiveEngine("antigravity");
      window.location.assign("/desktop");
    });

    // Takeover Modal
    $("cx-takeover-pill-btn").addEventListener("click", () => {
      state.takeoverModalOpen = true;
      state.takeoverFrozenInvalidated = false;
      state.takeoverTargetNodeId = currentTargetCodexNodeId();
      $("cx-takeover-modal").classList.remove("hidden");
    });
    $("cx-close-takeover-btn").addEventListener("click", closeTakeoverModal);
    $("cx-cancel-takeover-btn").addEventListener("click", closeTakeoverModal);
    $("cx-confirm-takeover-btn").addEventListener("click", handleConfirmDesktopTakeover);

    $("cx-recovery-btn").addEventListener("click", openRecoveryModal);
    $("cx-recovery-close").addEventListener("click", closeRecoveryModal);
    window.addEventListener?.("storage", event => {
      if (!event.key || event.key.startsWith(LS_PENDING_SUBMISSIONS)) {
        renderRecoveryTrigger();
        if (!$("cx-recovery-modal").classList.contains("hidden")) openRecoveryModal();
      }
    });

    // Sidebar & Workspace Picker
    const triggerInstantNewConversation = () => {
      closeMobileDrawer();
      const targetNode = String(currentTargetCodexNodeId() || state.newThreadNodeId || state.activeNodeId || "").trim();
      let resolvedCwd = stripNodeHintFromPath(currentEffectiveWorkspaceCwd() || state.newThreadCwd || "");
      let resolvedNode = String(
        (state.activeThreadId
          ? state.activeThreadNodeId || getKnownThreadNodeId(state.activeThreadId)
          : state.newThreadCwdNodeId || state.newThreadNodeId) ||
          targetNode ||
          ""
      ).trim();
      if (!resolvedCwd) {
        try {
          const lsKeys = lastCwdStorageKeys();
          const savedCwd = stripNodeHintFromPath(localStorage.getItem(lsKeys.cwdKey) || "");
          const savedNode = String(localStorage.getItem(lsKeys.nodeKey) || "").trim();
          if (savedCwd && (!targetNode || !savedNode || savedNode === targetNode || (!state.hasMultiNode && targetNode === "local"))) {
            resolvedCwd = savedCwd;
            if (!resolvedNode && savedNode) resolvedNode = savedNode;
          }
        } catch (_) {}
      }
      if (!resolvedCwd && Array.isArray(state.threads) && state.threads.length > 0) {
        const cand =
          state.threads.find((t) => {
            if (!t || !t.cwd) return false;
            if (!targetNode) return true;
            const tNode = String(t.nodeId || "").trim();
            return tNode ? tNode === targetNode : targetNode === "local" && !state.hasMultiNode;
          }) || state.threads.find((t) => t && t.cwd);
        if (cand && cand.cwd) {
          const candRaw = stripNodeHintFromPath(cand.cwd);
          resolvedCwd = isNoProjectCwd(candRaw) ? NO_PROJECT_CWD : candRaw;
          if (!resolvedNode && cand.nodeId) resolvedNode = String(cand.nodeId).trim();
        }
      }
      if (!resolvedCwd && Array.isArray(state.projectsCache) && state.projectsCache.length > 0) {
        const pCand = state.projectsCache.find((p) => p && (p.path || p.uri) && !isNoProjectCwd(p.path || p.uri));
        if (pCand) {
          resolvedCwd = normalizeWorkspacePathForCompare(pCand.path || pCand.uri || "");
          const pNode = extractProjectNodeId(pCand);
          if (!resolvedNode && pNode) resolvedNode = pNode;
        }
      }
      if (!resolvedCwd) {
        resolvedCwd = NO_PROJECT_CWD;
      }
      enterNewThreadMode(resolvedCwd || undefined, resolvedNode || undefined);
      focusWithoutScroll($("cx-composer-input"));
    };
    $("cx-new-thread-btn").addEventListener("click", triggerInstantNewConversation);
    const heroPickBtn = $("cx-hero-pick-cwd-btn");
    if (heroPickBtn) {
      heroPickBtn.addEventListener("click", () => openWorkspaceModal());
    }
    const topCwdChip = $("cx-active-cwd-chip");
    if (topCwdChip) {
      topCwdChip.addEventListener("click", () => openProjectSelectPopover(topCwdChip, "bottom"));
    }
    const composerCwdBtn = $("cx-composer-cwd-btn");
    if (composerCwdBtn) {
      composerCwdBtn.addEventListener("click", () => openProjectSelectPopover(composerCwdBtn, "top"));
    }
    const mobCwdBtn = $("cx-mobile-cwd-btn");
    if (mobCwdBtn) {
      mobCwdBtn.addEventListener("click", () => openProjectSelectPopover(mobCwdBtn, "bottom"));
    }

    const wsModeSeg = $("cx-ws-mode-seg");
    if (wsModeSeg) {
      wsModeSeg.addEventListener("click", (e) => {
        const btn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-ws-mode"));
        if (!btn) return;
        setWorkspaceModalMode(btn.getAttribute("data-ws-mode") || "existing");
      });
    }
    const newProjNameInput = $("cx-new-project-name-input");
    if (newProjNameInput) {
      newProjNameInput.addEventListener("input", syncNewProjectTargetPreview);
      newProjNameInput.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && !e.isComposing) {
          e.preventDefault();
          handleConfirmWorkspaceModal();
        }
      });
    }
    $("cx-manual-cwd-input").addEventListener("input", syncNewProjectTargetPreview);
    $("cx-close-ws-modal-btn").addEventListener("click", closeWorkspaceModal);
    $("cx-cancel-ws-modal-btn").addEventListener("click", closeWorkspaceModal);
    $("cx-browse-cwd-btn").addEventListener("click", () => {
      browseHostDirectories(($("cx-manual-cwd-input").value || "").trim(), state.wsModalNodeId);
    });
    $("cx-fs-up-btn").addEventListener("click", () => {
      if (state.fsCanGoUp && state.fsParentPath) {
        $("cx-manual-cwd-input").value = state.fsParentPath;
        syncNewProjectTargetPreview();
        browseHostDirectories(state.fsParentPath, state.wsModalNodeId);
      }
    });
    $("cx-confirm-ws-modal-btn").addEventListener("click", handleConfirmWorkspaceModal);

    // Command-Palette Thread Search Modal (#cx-search-modal)
    const searchInputEl = $("cx-thread-search");
    if (searchInputEl) {
      searchInputEl.addEventListener("input", (e) => {
        state.searchModalQuery = (e && e.target && e.target.value) || searchInputEl.value || "";
        state.searchModalIndex = 0;
        renderSearchModalResults();
      });
      searchInputEl.addEventListener("keydown", (e) => {
        if (e.key === "ArrowDown") {
          if (typeof e.preventDefault === "function") e.preventDefault();
          const matches = getFilteredSearchModalThreads();
          if (matches.length > 0) {
            state.searchModalIndex = (state.searchModalIndex + 1) % matches.length;
            renderSearchModalResults();
          }
        } else if (e.key === "ArrowUp") {
          if (typeof e.preventDefault === "function") e.preventDefault();
          const matches = getFilteredSearchModalThreads();
          if (matches.length > 0) {
            state.searchModalIndex = (state.searchModalIndex - 1 + matches.length) % matches.length;
            renderSearchModalResults();
          }
        } else if (e.key === "Enter") {
          if (typeof e.preventDefault === "function") e.preventDefault();
          const matches = getFilteredSearchModalThreads();
          const target = matches[state.searchModalIndex] || matches[0];
          if (target) {
            const targetNode = String(target.nodeId || "").trim() || undefined;
            closeSearchModal();
            closeMobileDrawer();
            selectThread(target.id, true, targetNode);
          }
        } else if (e.key === "Escape") {
          if (typeof e.preventDefault === "function") e.preventDefault();
          closeSearchModal();
        }
      });
    }
    const searchModalEl = $("cx-search-modal");
    if (searchModalEl) {
      searchModalEl.addEventListener("click", (e) => {
        if (e.target === searchModalEl) closeSearchModal();
      });
    }
    const searchClearBtn = $("cx-search-clear-btn");
    if (searchClearBtn) {
      searchClearBtn.addEventListener("click", () => {
        state.searchModalQuery = "";
        state.searchModalIndex = 0;
        if (searchInputEl) {
          searchInputEl.value = "";
          if (typeof searchInputEl.focus === "function") searchInputEl.focus();
        }
        renderSearchModalResults();
      });
    }
    const searchCloseBtn = $("cx-search-close-btn");
    if (searchCloseBtn) {
      searchCloseBtn.addEventListener("click", closeSearchModal);
    }
    const searchSheetGrip = $("cx-search-sheet-grip");
    if (searchSheetGrip) {
      let gripStartY = null;
      searchSheetGrip.addEventListener("pointerdown", (ev) => {
        gripStartY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
      });
      searchSheetGrip.addEventListener("pointerup", (ev) => {
        const endY = ev && typeof ev.clientY === "number" ? ev.clientY : null;
        if (gripStartY !== null && endY !== null && endY - gripStartY >= 32) {
          closeSearchModal();
        }
        gripStartY = null;
      });
      searchSheetGrip.addEventListener("click", closeSearchModal);
    }

    // Thread & Project Context Menu & Rename
    const ctxNewChatBtn = $("cx-ctx-new-chat-btn");
    if (ctxNewChatBtn) {
      ctxNewChatBtn.addEventListener("click", () => {
        const projPath = state.contextMenuProjectPath;
        const targetNode = state.contextMenuThreadNodeId;
        closeThreadContextMenu();
        closeMobileDrawer();
        if (projPath) {
          enterNewThreadMode(projPath, targetNode || undefined);
          focusWithoutScroll($("cx-composer-input"));
        }
      });
    }
    const ctxCopyPathBtn = $("cx-ctx-copy-path-btn");
    if (ctxCopyPathBtn) {
      ctxCopyPathBtn.addEventListener("click", () => {
        const projPath = state.contextMenuProjectPath;
        closeThreadContextMenu();
        if (projPath) {
          copyTextToClipboard(projPath)
            .then(() => showToast(uiText("copied")))
            .catch(() => showToast(uiText("copyFailed"), true));
        }
      });
    }
    $("cx-ctx-rename-btn").addEventListener("click", () => {
      const mode = state.contextMenuMode;
      const tid = state.contextMenuThreadId;
      const projPath = state.contextMenuProjectPath;
      const projLabel = state.contextMenuProjectLabel;
      const targetNode = state.contextMenuThreadNodeId;
      closeThreadContextMenu();
      if (mode === "project" && projPath) {
        openProjectAliasModal(projPath, projLabel, targetNode);
      } else if (tid) {
        openRenameModal(tid, targetNode);
      }
    });
    $("cx-ctx-archive-btn").addEventListener("click", () => {
      const mode = state.contextMenuMode;
      const tid = state.contextMenuThreadId;
      const projPath = state.contextMenuProjectPath;
      const targetNode = state.contextMenuThreadNodeId;
      closeThreadContextMenu();
      if (mode === "project" && projPath) {
        handleArchiveProject(projPath, targetNode);
      } else if (tid) {
        handleArchiveThread(tid, targetNode);
      }
    });
    $("cx-close-rename-modal-btn").addEventListener("click", () => $("cx-rename-modal").classList.add("hidden"));
    $("cx-cancel-rename-btn").addEventListener("click", () => $("cx-rename-modal").classList.add("hidden"));
    $("cx-rename-form").addEventListener("submit", submitRenameThread);

    // Stream Viewport Smart Stick-to-Bottom, Immediate User Unlock & 1:1 Antigravity Overlay Scrollbar
    const vp = $("cx-stream-viewport");
    const streamStage = $("cx-stream-stage");
    if (vp) {
      streamLastObservedScrollTop = Number(vp.scrollTop) || 0;
      streamLastObservedScrollHeight = Number(vp.scrollHeight) || 0;
      vp.addEventListener(
        "wheel",
        (e) => {
          if (e && Number(e.deltaY) < 0) {
            disengageStreamAutoFollow();
          }
          flashStreamOverlayScrollbarActivity();
        },
        { passive: true }
      );
      vp.addEventListener(
        "touchstart",
        (e) => {
          const t = e && e.touches && e.touches[0];
          streamTouchLastY = t ? Number(t.clientY) : null;
        },
        { passive: true }
      );
      vp.addEventListener(
        "touchmove",
        (e) => {
          const t = e && e.touches && e.touches[0];
          if (!t || streamTouchLastY === null) return;
          const curY = Number(t.clientY);
          const dy = curY - streamTouchLastY;
          streamTouchLastY = curY;
          if (dy > 2) {
            disengageStreamAutoFollow();
          }
        },
        { passive: true }
      );
      vp.addEventListener("pointerdown", (e) => {
        if (!e || typeof vp.getBoundingClientRect !== "function") return;
        const rect = vp.getBoundingClientRect();
        if (rect && Number(vp.clientWidth) > 0 && Number(e.clientX) > rect.left + vp.clientWidth - 20) {
          streamPointerOnScrollbar = true;
          disengageStreamAutoFollow();
        }
      });
      vp.addEventListener("keydown", (e) => {
        if (!e) return;
        const k = String(e.key || "");
        if (k === "ArrowUp" || k === "PageUp" || k === "Home") {
          disengageStreamAutoFollow();
        }
      });
      vp.addEventListener("scroll", () => {
        const curTop = Number(vp.scrollTop) || 0;
        const curScrollHeight = Number(vp.scrollHeight) || 0;
        const dist = getStreamBottomDistance(vp);
        const matchesProgrammatic =
          streamProgrammaticScrollDepth > 0 ||
          (streamProgrammaticTargetTop !== null && Math.abs(curTop - streamProgrammaticTargetTop) <= 2);
        if (streamProgrammaticTargetTop !== null && Math.abs(curTop - streamProgrammaticTargetTop) <= 2) {
          streamProgrammaticTargetTop = null;
        }
        const movedUpward = curTop < streamLastObservedScrollTop - 1;
        const movedDownward = curTop > streamLastObservedScrollTop + 0.5;
        // When a collapsible tool/thinking group collapses while pinned to bottom, the browser clamps
        // scrollTop downward as scrollHeight shrinks — that is NOT a user upward scroll.
        const shrunkClampAtBottom =
          streamLastObservedScrollHeight > 0 &&
          curScrollHeight < streamLastObservedScrollHeight - 1 &&
          dist <= STICK_TO_BOTTOM_THRESHOLD_PX;
        if (movedUpward && !matchesProgrammatic && !shrunkClampAtBottom) {
          state.scrollPinnedBottom = false;
          streamAutoFollowQueued = false;
        } else if (
          !streamPointerOnScrollbar &&
          dist <= STICK_TO_BOTTOM_THRESHOLD_PX &&
          (state.scrollPinnedBottom || movedDownward || dist <= 1)
        ) {
          state.scrollPinnedBottom = true;
        } else if (
          state.scrollPinnedBottom &&
          !streamPointerOnScrollbar &&
          !movedUpward &&
          dist > 1
        ) {
          // Content grew below viewport while user remained pinned at bottom: keep pinned & follow!
          scheduleStreamAutoFollow();
        }
        const scrolledDelta = Math.abs(curTop - streamLastObservedScrollTop);
        if (!matchesProgrammatic && !shrunkClampAtBottom && scrolledDelta > 0.5) {
          flashStreamOverlayScrollbarActivity();
        }
        streamLastObservedScrollTop = curTop;
        streamLastObservedScrollHeight = curScrollHeight;
        syncTurnNavFromScroll();
        syncScrollBottomButtonVisibility();
      });

      const streamCol = vp.querySelector ? vp.querySelector(".cx-stream-column") : null;
      if (typeof ResizeObserver === "function") {
        const streamResizeObs = new ResizeObserver(() => {
          if (state.scrollPinnedBottom && !streamPointerOnScrollbar) {
            const distNow = getStreamBottomDistance(vp);
            if (distNow > 1) {
              performImmediateStreamScrollToBottom(vp);
              scheduleStreamAutoFollow();
            }
          }
          syncScrollBottomButtonVisibility();
        });
        try {
          streamResizeObs.observe(vp);
          if (streamCol) streamResizeObs.observe(streamCol);
        } catch (_) {}
      }

      const sbTrack = $("cx-stream-scrollbar");
      const sbThumb = $("cx-stream-scrollbar-thumb");
      if (streamStage) {
        streamStage.addEventListener("pointerenter", (e) => {
          if (e && e.pointerType === "touch") return;
          streamScrollbarStageHovered = true;
          syncStreamOverlayScrollbar();
        });
        streamStage.addEventListener("pointermove", (e) => {
          if (e && e.pointerType === "touch") return;
          if (!streamScrollbarStageHovered) {
            streamScrollbarStageHovered = true;
            syncStreamOverlayScrollbar();
          }
        });
        streamStage.addEventListener("pointerleave", () => {
          streamScrollbarStageHovered = false;
          if (sbTrack && typeof sbTrack.setAttribute === "function") {
            sbTrack.setAttribute("data-hovered", "false");
          }
          syncStreamOverlayScrollbar();
        });
      }
      if (sbTrack && sbThumb) {
        sbTrack.addEventListener("pointerenter", (e) => {
          if (e && e.pointerType === "touch") return;
          streamScrollbarStageHovered = true;
          if (typeof sbTrack.setAttribute === "function") sbTrack.setAttribute("data-hovered", "true");
          syncStreamOverlayScrollbar();
        });
        sbTrack.addEventListener("pointerleave", () => {
          if (typeof sbTrack.setAttribute === "function") sbTrack.setAttribute("data-hovered", "false");
          syncStreamOverlayScrollbar();
        });
        sbTrack.addEventListener("pointerdown", (e) => {
          if (!e || e.button !== 0) return;
          e.preventDefault();
          e.stopPropagation();
          streamPointerOnScrollbar = true;
          disengageStreamAutoFollow();
          if (typeof sbTrack.setAttribute === "function") sbTrack.setAttribute("data-dragging", "true");
          const clientH = Math.max(0, Number(vp.clientHeight) || 0);
          const scrollH = Math.max(0, Number(vp.scrollHeight) || 0);
          const maxScroll = Math.max(1, scrollH - clientH);
          const trackRect = typeof sbTrack.getBoundingClientRect === "function" ? sbTrack.getBoundingClientRect() : null;
          const trackH = trackRect && trackRect.height > 0 ? trackRect.height : Math.max(1, clientH - 4);
          const thumbH = Math.min(trackH, Math.max(28, Math.round((clientH / Math.max(1, scrollH)) * trackH)));
          const maxThumbOffset = Math.max(1, trackH - thumbH);
          if (e.target === sbTrack && trackRect) {
            const clickY = Number(e.clientY) - trackRect.top;
            const ratio = Math.min(1, Math.max(0, (clickY - thumbH / 2) / maxThumbOffset));
            vp.scrollTop = ratio * maxScroll;
          }
          streamScrollbarDragState = {
            startClientY: Number(e.clientY) || 0,
            startScrollTop: Number(vp.scrollTop) || 0,
            maxScroll,
            maxThumbOffset,
          };
          try {
            if (typeof sbTrack.setPointerCapture === "function") sbTrack.setPointerCapture(e.pointerId);
          } catch (_) {}
          syncScrollBottomButtonVisibility();
        });
        sbTrack.addEventListener("pointermove", (e) => {
          if (!streamScrollbarDragState || !e) return;
          const dy = (Number(e.clientY) || 0) - streamScrollbarDragState.startClientY;
          const nextTop =
            streamScrollbarDragState.startScrollTop +
            (dy / streamScrollbarDragState.maxThumbOffset) * streamScrollbarDragState.maxScroll;
          vp.scrollTop = Math.min(streamScrollbarDragState.maxScroll, Math.max(0, nextTop));
          syncScrollBottomButtonVisibility();
        });
        const finishScrollbarDrag = (e) => {
          if (!streamScrollbarDragState) return;
          streamScrollbarDragState = null;
          streamPointerOnScrollbar = false;
          if (typeof sbTrack.setAttribute === "function") sbTrack.setAttribute("data-dragging", "false");
          try {
            if (e && typeof sbTrack.hasPointerCapture === "function" && sbTrack.hasPointerCapture(e.pointerId)) {
              sbTrack.releasePointerCapture(e.pointerId);
            }
          } catch (_) {}
          if (getStreamBottomDistance(vp) <= STICK_TO_BOTTOM_THRESHOLD_PX) {
            state.scrollPinnedBottom = true;
          }
          syncScrollBottomButtonVisibility();
        };
        sbTrack.addEventListener("pointerup", finishScrollbarDrag);
        sbTrack.addEventListener("pointercancel", finishScrollbarDrag);
        sbTrack.addEventListener("lostpointercapture", finishScrollbarDrag);
      }
    }
    window.addEventListener?.("pointerup", () => {
      streamPointerOnScrollbar = false;
    });
    const scrollTopBtn = $("cx-scroll-top-btn");
    if (scrollTopBtn) {
      scrollTopBtn.addEventListener("click", () => {
        scrollStreamToTop();
      });
    }
    const scrollBottomBtn = $("cx-scroll-bottom-btn");
    if (scrollBottomBtn) {
      scrollBottomBtn.addEventListener("click", () => {
        scrollStreamToBottom(true, { smooth: true });
      });
    }
    const modelSelFallback = $("cx-model-select");
    if (modelSelFallback && !state.modelPicker) {
      modelSelFallback.addEventListener("change", () => {
        syncEffortPickerForModel(modelSelFallback.value, { reason: "model_switch" });
      });
    }
    const effortSelFallback = $("cx-effort-select");
    if (effortSelFallback && !state.effortPicker) {
      effortSelFallback.addEventListener("change", () => {
        const cleanEffort = String(effortSelFallback.value || "").trim();
        if (cleanEffort) {
          state.userTouchedEffort = true;
          state.preferredEffort = cleanEffort;
          try {
            localStorage.setItem(LS_PREFERRED_EFFORT, cleanEffort);
          } catch (_) {}
        }
      });
    }

    // Attachments & Composer
    $("cx-attach-btn").addEventListener("click", () => {
      if (!isComposerReadyForCurrentScope()) return;
      $("cx-file-input").click();
    });
    $("cx-file-input").addEventListener("change", (e) => {
      handleFilesSelected(e.target.files);
      e.target.value = "";
    });

    const textarea = $("cx-composer-input");
    const onComposerFocusLock = () => {
      if (state.mainMaximized && !state.mainComposerExpanded) {
        setMainComposerExpanded(true, { focusInput: false });
      }
      resetRootHorizontalScroll();
      scheduleNextFrame(resetRootHorizontalScroll);
    };
    textarea.addEventListener("focus", onComposerFocusLock);
    textarea.addEventListener("focusin", onComposerFocusLock);
    if (typeof window !== "undefined" && window && window.visualViewport && typeof window.visualViewport.addEventListener === "function") {
      window.visualViewport.addEventListener("resize", resetRootHorizontalScroll, { passive: true });
      window.visualViewport.addEventListener("scroll", resetRootHorizontalScroll, { passive: true });
    }
    textarea.addEventListener("input", () => {
      if (!isComposerReadyForCurrentScope()) {
        textarea.value = "";
        return;
      }
      if (state.mainMaximized && !state.mainComposerExpanded && String(textarea.value || "").trim().length > 0) {
        setMainComposerExpanded(true, { focusInput: false });
      }
      syncActiveComposerDOMToBuffer();
      syncSendingStateForCurrentScope();
      autoResizeTextarea();
      syncMainFloatingComposerSafeBottom(false);
      scheduleDraftSave();
      syncComposerPaletteFromInput();
    });
    textarea.addEventListener("compositionend", () => {
      if (isComposerReadyForCurrentScope()) {
        syncComposerPaletteFromInput();
      }
    });
    textarea.addEventListener("click", () => {
      if (isComposerReadyForCurrentScope()) {
        syncComposerPaletteFromInput();
      }
    });
    textarea.addEventListener("keyup", (e) => {
      if (!isComposerReadyForCurrentScope()) return;
      if (e && (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "Home" || e.key === "End")) {
        if (!state.composerPalette.open) syncComposerPaletteFromInput();
      }
    });
    textarea.addEventListener("paste", (e) => {
      if (!isComposerReadyForCurrentScope()) return;
      const cd = e && e.clipboardData;
      if (!cd) return;
      const pastedFiles = [];
      if (cd.items && cd.items.length) {
        for (let i = 0; i < cd.items.length; i++) {
          const it = cd.items[i];
          if (it && it.kind === "file" && typeof it.getAsFile === "function") {
            const f = it.getAsFile();
            if (f) pastedFiles.push(f);
          }
        }
      } else if (cd.files && cd.files.length) {
        for (let i = 0; i < cd.files.length; i++) {
          if (cd.files[i]) pastedFiles.push(cd.files[i]);
        }
      }
      if (pastedFiles.length === 0) return;
      if (state.mainMaximized && !state.mainComposerExpanded) {
        setMainComposerExpanded(true, { focusInput: false });
      }
      const plainTxt = typeof cd.getData === "function" ? String(cd.getData("text/plain") || "") : "";
      if (!plainTxt && typeof e.preventDefault === "function") {
        e.preventDefault();
      }
      handleFilesSelected(pastedFiles);
    });
    const composerDock = $("cx-composer-dock");
    const hasDragFiles = (ev) => {
      const dt = ev && ev.dataTransfer;
      if (!dt) return false;
      if (dt.files && dt.files.length > 0) return true;
      const types = Array.from(dt.types || []);
      return types.includes("Files");
    };
    const sheetEl = $("cx-sheet");
    if (sheetEl) {
      sheetEl.addEventListener("dragenter", (ev) => {
        if (!hasDragFiles(ev)) return;
        if (state.mainMaximized && !state.mainComposerExpanded) {
          setMainComposerExpanded(true, { focusInput: false });
        }
      });
    }
    if (composerDock) {
      let dragDepth = 0;
      composerDock.addEventListener("dragenter", (ev) => {
        if (!hasDragFiles(ev)) return;
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (state.mainMaximized && !state.mainComposerExpanded) {
          setMainComposerExpanded(true, { focusInput: false });
        }
        dragDepth += 1;
        composerDock.classList.add("is-dragover");
      });
      composerDock.addEventListener("dragover", (ev) => {
        if (!hasDragFiles(ev)) return;
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        composerDock.classList.add("is-dragover");
      });
      composerDock.addEventListener("dragleave", () => {
        dragDepth = Math.max(0, dragDepth - 1);
        if (dragDepth === 0) composerDock.classList.remove("is-dragover");
      });
      composerDock.addEventListener("drop", (ev) => {
        dragDepth = 0;
        composerDock.classList.remove("is-dragover");
        const dt = ev && ev.dataTransfer;
        if (!dt || !dt.files || dt.files.length === 0) return;
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (!isComposerReadyForCurrentScope()) return;
        if (state.mainMaximized && !state.mainComposerExpanded) {
          setMainComposerExpanded(true, { focusInput: false });
        }
        handleFilesSelected(dt.files);
      });
    }
    textarea.addEventListener("keydown", (e) => {
      if (handleComposerPaletteKeydown(e)) return;
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && String(e.key || "").toLowerCase() === "u") {
        if (typeof e.preventDefault === "function") e.preventDefault();
        if (isComposerReadyForCurrentScope() && $("cx-file-input")) {
          $("cx-file-input").click();
        }
        return;
      }
      if (e.key !== "Enter" || e.isComposing) return;
      const sc =
        state.sendMessageShortcut ||
        (typeof window !== "undefined" &&
          window.AgyUIPrefs &&
          typeof window.AgyUIPrefs.getState === "function" &&
          window.AgyUIPrefs.getState().sendMessageShortcut) ||
        "";
      if (sc === "modEnter") {
        if (e.metaKey || e.ctrlKey) {
          e.preventDefault();
          handleSendComposer();
        }
        return;
      }
      if ((e.metaKey || e.ctrlKey) || (!e.shiftKey && !isMobileViewport())) {
        e.preventDefault();
        handleSendComposer();
      }
    });
    $("cx-send-btn").addEventListener("click", handlePrimaryComposerAction);
    const voiceBtn = $("cx-voice-btn");
    if (voiceBtn) {
      voiceBtn.addEventListener("click", () => {
        toggleVoiceInput();
      });
    }
    syncVoiceButtonUI();

    // Capture pointerdown/mousedown state before AgySelect auto-closes on outside clicks
    const recordSelectOpenBeforePointer = () => {
      state.selectOpenAtPointerDown = isAnySelectOrModalOpen();
    };
    document.addEventListener("pointerdown", recordSelectOpenBeforePointer, true);
    document.addEventListener("mousedown", recordSelectOpenBeforePointer, true);

    // Global click & Escape dismissal
    document.addEventListener("click", (e) => {
      const wasMenuOpen = Boolean(state.selectOpenAtPointerDown);
      state.selectOpenAtPointerDown = false;
      if (!$("cx-engine-wrap").contains(e.target)) {
        $("cx-engine-menu").classList.add("hidden");
        $("cx-engine-trigger").setAttribute("aria-expanded", "false");
      }
      if (!$("cx-thread-context-menu").contains(e.target)) {
        closeThreadContextMenu();
      }
      if (state.outlineOpen) {
        const olPop = $("cx-outline-popover");
        const olBtn = $("cx-turn-outline-btn");
        const inOlPop = Boolean(olPop && typeof olPop.contains === "function" && olPop.contains(e.target));
        const inOlBtn = Boolean(olBtn && typeof olBtn.contains === "function" && olBtn.contains(e.target));
        if (!inOlPop && !inOlBtn) {
          closeTurnOutlinePopover();
        }
      }
      if (state.composerPalette && state.composerPalette.open) {
        const palEl = $("cx-composer-palette");
        const dockEl = $("cx-composer-dock");
        const inPal = Boolean(palEl && typeof palEl.contains === "function" && palEl.contains(e.target));
        const inDock = Boolean(dockEl && typeof dockEl.contains === "function" && dockEl.contains(e.target));
        if (!inPal && !inDock) {
          closeComposerPalette();
        }
      }
      if (
        state.mainMaximized &&
        state.mainComposerExpanded &&
        !wasMenuOpen &&
        !isAnySelectOrModalOpen() &&
        !isTargetInsideExpandedComposerSystem(e.target) &&
        !composerHasDraftOrAttachments()
      ) {
        if (textarea && typeof textarea.blur === "function" && document.activeElement === textarea) {
          try { textarea.blur(); } catch (_) {}
        }
        setMainComposerExpanded(false, { focusInput: false });
      }
    });

    document.addEventListener("keydown", (e) => {
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && String(e.key || "").toLowerCase() === "k") {
        if (typeof e.preventDefault === "function") e.preventDefault();
        if (state.searchModalOpen) closeSearchModal();
        else openSearchModal();
        return;
      }
      if (e.key === "PageUp" || e.key === "ArrowUp" || e.key === "Home") {
        const activeEl = (e && e.target) || (typeof document !== "undefined" ? document.activeElement : null);
        const tag = String((activeEl && activeEl.tagName) || "").toUpperCase();
        const isEditable =
          tag === "TEXTAREA" ||
          tag === "INPUT" ||
          tag === "SELECT" ||
          Boolean(activeEl && activeEl.getAttribute && activeEl.getAttribute("contenteditable") === "true");
        if (!isEditable && !state.searchModalOpen) {
          disengageStreamAutoFollow();
        }
      }
      if (e.key === "Escape") {
        if (state.composerPalette && state.composerPalette.open) {
          if (state.composerPalette.subMenu) {
            state.composerPalette.subMenu = "";
            state.composerPalette.selectedIndex = 0;
            renderComposerPalette();
          } else {
            closeComposerPalette();
          }
          return;
        }
        if (voiceState.active) {
          stopVoiceInput();
          return;
        }
        const hadOverlayOpen = isAnySelectOrModalOpen();
        $("cx-engine-menu").classList.add("hidden");
        $("cx-engine-trigger").setAttribute("aria-expanded", "false");
        closeTurnOutlinePopover();
        closeThreadContextMenu();
        closeRecoveryModal();
        closeWorkspaceModal();
        $("cx-rename-modal").classList.add("hidden");
        closeTakeoverModal();
        closeSettingsModal();
        closeSearchModal();
        closeGatewaySettingsModal();
        if (typeof closeAutomationModal === "function") closeAutomationModal();
        if (typeof closePluginDetailModal === "function") closePluginDetailModal();
        closeMobileDrawer();
        if (state.railOpen && isMobileViewport()) {
          closeRightRail();
        }
        if (
          !hadOverlayOpen &&
          state.mainMaximized &&
          state.mainComposerExpanded &&
          !composerHasDraftOrAttachments()
        ) {
          if (typeof e.preventDefault === "function") e.preventDefault();
          if (textarea && typeof textarea.blur === "function" && document.activeElement === textarea) {
            try { textarea.blur(); } catch (_) {}
          }
          setMainComposerExpanded(false, { focusInput: false });
        }
      }
    });

    window.addEventListener?.("message", (ev) => {
      if (!ev || !ev.data || typeof ev.data !== "object") return;
      if (window.location && window.location.origin && ev.origin && ev.origin !== window.location.origin) {
        return;
      }
      const msg = ev.data;
      if (msg.type === "mgy:sync-theme" && typeof msg.theme === "string") {
        if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyTheme === "function") {
          window.AgyUIPrefs.applyTheme(msg.theme);
        } else if (document.documentElement) {
          const dark = msg.theme === "dark";
          document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
          document.documentElement.classList.toggle("dark", dark);
          document.documentElement.style.colorScheme = dark ? "dark" : "light";
        }
        return;
      }
      if (msg.type === "mgy:sync-radius" && typeof msg.radius === "number") {
        if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyRadius === "function") {
          window.AgyUIPrefs.applyRadius(msg.radius);
        }
        return;
      }
      if (msg.type === "mgy:admin-meta" && msg.port) {
        state.gatewayPort = String(msg.port);
        updateUnifiedPortPill();
        return;
      }
      if (msg.type === "mgy:admin-close") {
        closeSettingsModal();
        return;
      }
      if (msg.type === "mgy:admin-updated") {
        if ((msg.kind === "engines" || msg.kind === "takeover") && msg.payload) {
          applyEnginesStatus(msg.payload);
          if (!msg.payload.antigravity && !msg.payload.chatgpt) {
            apiFetch("/gateway/status")
              .then((gw) => { if (gw && gw.engines) applyEnginesStatus(gw.engines); })
              .catch(() => {});
          }
          apiFetch(withNodeQuery("/gateway/codex/status", currentTargetCodexNodeId()))
            .then((st) => applyCodexStatus(st, currentTargetCodexNodeId()))
            .catch(() => {});
        } else if (msg.kind === "ui-prefs" && msg.payload && typeof msg.payload === "object") {
          if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyPrefsPatch === "function") {
            window.AgyUIPrefs.applyPrefsPatch(msg.payload);
          } else {
            if (typeof msg.payload.globalCornerRadius === "number" && window.AgyUIPrefs && typeof window.AgyUIPrefs.applyRadius === "function") {
              window.AgyUIPrefs.applyRadius(msg.payload.globalCornerRadius);
            }
            try {
              const cur = JSON.parse(localStorage.getItem("mgy_ui_prefs_v1") || "{}") || {};
              localStorage.setItem("mgy_ui_prefs_v1", JSON.stringify(Object.assign({}, cur, msg.payload)));
            } catch (_) {}
          }
          if (typeof msg.payload.sendMessageShortcut === "string" && msg.payload.sendMessageShortcut) {
            state.sendMessageShortcut = msg.payload.sendMessageShortcut;
            try { localStorage.setItem("sendMessageShortcut", msg.payload.sendMessageShortcut); } catch (_) {}
            syncComposerModePlaceholder();
          }
          renderThreadsSidebar();
          postThemeAndRadiusToEmbedFrames();
        } else if (msg.kind === "ui-preferences" && msg.payload && typeof msg.payload.appTheme === "string") {
          if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyTheme === "function") {
            window.AgyUIPrefs.applyTheme(msg.payload.appTheme);
          }
          postThemeAndRadiusToEmbedFrames();
        }
      }
    });
    bindAutomationsAndPluginsEvents();
  }

  async function bootstrap() {
    const bootSwitchGen = state.switchGeneration;
    state.composerReady = false;
    state.composerBoundScope = "";
    restoreComposerContext();
    syncSendingStateForCurrentScope();
    ensureDraftClientIdentity();
    const route = parseRouteQueryParams(window.location.href);
    const bridgeGw = String(window.__MGY_GATEWAY_ID__ || "").trim();
    if (!route.gw) route.gw = bridgeGw;
    if (route.conflict || (bridgeGw && bridgeGw !== route.gw)) {
      enterRouteNodeConflictState();
      try {
        const gwStatus = await apiFetch("/gateway/status");
        if (gwStatus && gwStatus.engines) applyEnginesStatus(gwStatus.engines);
      } catch (_) {}
      await refreshThreadsList(false);
      return;
    }
    state.routeNodeConflict = false;
    const urlThread = route.thread;
    const urlNode = route.node;
    const fromBareRoot = route.entry === "root";
    state.pinnedInitialNodeId = urlNode && !urlThread ? urlNode : "";
    state.pendingSwitchDetail = Boolean(urlThread);
    setSidebarTab("tasks");
    if (isMobileViewport()) {
      setMobileView(urlThread ? "chat" : "home");
    } else {
      syncMobileViewBodyClass();
    }

    restoreSavedSidebarWidth();
    try {
      if (!isMobileViewport() && localStorage.getItem(LS_SIDEBAR_COLLAPSED) === "1") {
        $("cx-sidebar").classList.add("is-collapsed");
        setSidebarCollapsedBodyClass(true);
      }
      const lsKeys = lastCwdStorageKeys(route.gw);
      const savedCwd = localStorage.getItem(lsKeys.cwdKey) || "";
      const savedCwdNode = (localStorage.getItem(lsKeys.nodeKey) || "").trim();
      if (urlNode) {
        if (savedCwd && savedCwdNode === urlNode) {
          state.newThreadCwd = stripNodeHintFromPath(savedCwd);
          state.newThreadCwdNodeId = savedCwdNode;
        } else {
          state.newThreadCwd = "";
          state.newThreadCwdNodeId = "";
        }
      } else if (savedCwd) {
        state.newThreadCwd = stripNodeHintFromPath(savedCwd);
        state.newThreadCwdNodeId = savedCwdNode;
      }
    } catch (_) {}

    if (urlNode) {
      observeNodeId(urlNode);
      state.activeNodeId = urlNode;
      if (!urlThread) {
        state.newThreadNodeId = urlNode;
      }
    }
    if (route.hasMgyNode) {
      try {
        const normU = new URL(window.location.href);
        normU.searchParams.delete("mgy_node");
        if (urlNode) normU.searchParams.set("node", urlNode);
        window.history.replaceState({}, "", normU.toString());
      } catch (_) {}
    }
    if (urlThread) {
      const titleEl = $("cx-active-title");
      if (titleEl) titleEl.textContent = "正在加载会话…";
    }

    // 0ms SWR instant task list render (or loading state before first response)
    ensureTaskReadsLocalLoaded();
    hydrateThreadsSnapshotLocal(route.gw);
    renderThreadsSidebar();

    if (!urlThread && !fromBareRoot && state.switchGeneration === bootSwitchGen && !state.activeThreadId) {
      updateNewThreadHeaderAndLabels();
    }

    // Launch threads, task-reads, gateway status, codex status, models, and WebSockets in parallel at 0ms
    const gwStatusPromise = apiFetch("/gateway/status").catch(() => null);
    const initialBootNode = urlNode;
    const threadsPromise = refreshThreadsList(false);
    const taskReadsPromise = syncTaskReadsFromServer();
    apiFetch(withNodeQuery("/gateway/codex/status", initialBootNode))
      .then((st) => applyCodexStatus(st, initialBootNode))
      .catch(() => {});
    loadModels(initialBootNode || undefined);
    loadCodexSettings(true);
    connectCodexWS();
    connectGatewayEventsWS();

    if (state.isSettingsEmbed) {
      if (typeof document !== "undefined" && document && document.documentElement) {
        document.documentElement.classList.add("is-settings-embed");
      }
      openSettingsModal({ topTab: "chatgpt", subTab: "general" });
      apiFetch(withNodeQuery("/gateway/codex/status", initialBootNode))
        .then((st) => applyCodexStatus(st, initialBootNode))
        .catch(() => {});
      loadModels(initialBootNode || undefined);
      loadCodexSettings(true);
      const gwStatusEmbed = await gwStatusPromise;
      if (gwStatusEmbed && gwStatusEmbed.port) {
        state.gatewayPort = String(gwStatusEmbed.port);
        updateUnifiedPortPill();
      }
      if (gwStatusEmbed && gwStatusEmbed.engines) {
        applyEnginesStatus(gwStatusEmbed.engines);
      }
      return;
    }

    // Check cross-engine status & bare-root client memory preference
    const gwStatus = await gwStatusPromise;
    if (gwStatus && gwStatus.port) {
      state.gatewayPort = String(gwStatus.port);
      updateUnifiedPortPill();
    }
    if (gwStatus && gwStatus.engines) {
      applyEnginesStatus(gwStatus.engines);
      if (fromBareRoot && !urlThread && state.switchGeneration === bootSwitchGen && !state.activeThreadId) {
        let remembered = "";
        try { remembered = localStorage.getItem(LS_ACTIVE_ENGINE) || ""; } catch (_) {}
        if (
          remembered === "antigravity" &&
          gwStatus.engines.antigravity &&
          gwStatus.engines.antigravity.enabled
        ) {
          window.location.replace("/desktop");
          return;
        }
      }
    }

    // Explicitly on /chatgpt now: record active engine preference
    rememberActiveEngine("chatgpt");
    ensureCodexCatalogLoaded(false).catch(() => {});
    const supersededDuringBoot = state.switchGeneration !== bootSwitchGen || Boolean(state.activeThreadId);
    const effectiveBootNode = supersededDuringBoot ? (currentTargetCodexNodeId() || urlNode) : urlNode;
    if (effectiveBootNode && effectiveBootNode !== initialBootNode) {
      apiFetch(withNodeQuery("/gateway/codex/status", effectiveBootNode))
        .then((st) => applyCodexStatus(st, effectiveBootNode))
        .catch(() => {});
      loadModels(effectiveBootNode);
    }
    if (!urlThread && state.switchGeneration === bootSwitchGen && !state.activeThreadId) {
      updateNewThreadHeaderAndLabels();
      refreshLiveWorkspaceGitStatus();
    }

    await Promise.all([threadsPromise, taskReadsPromise]);

    if (urlThread) {
      if (state.switchGeneration === bootSwitchGen && !state.activeThreadId) {
        await selectThread(urlThread, false, urlNode, undefined, !urlNode);
      }
    } else {
      if (state.switchGeneration === bootSwitchGen && !state.activeThreadId) {
        if (!state.newThreadCwd && state.threads.length > 0 && !state.routeNodeConflict) {
          const pinnedNewNode = String(state.newThreadNodeId || urlNode || "").trim();
          const cand = state.threads.find((t) => {
            if (!t || !t.cwd) return false;
            if (!pinnedNewNode) return true;
            const tNode = String(t.nodeId || "").trim();
            return tNode ? tNode === pinnedNewNode : pinnedNewNode === "local" && !state.hasMultiNode;
          });
          if (cand && cand.cwd) {
            const candRaw = stripNodeHintFromPath(cand.cwd);
            state.newThreadCwd = isNoProjectCwd(candRaw) ? NO_PROJECT_CWD : candRaw;
            const candNode = String(cand.nodeId || pinnedNewNode || state.activeNodeId || "").trim();
            if (!state.newThreadNodeId && cand.nodeId) {
              state.newThreadNodeId = String(cand.nodeId).trim();
            }
            state.newThreadCwdNodeId = candNode;
          }
        }
        updateNewThreadHeaderAndLabels();
        syncComposerModePlaceholder();
        if (typeof syncTurnNavigatorState === "function") syncTurnNavigatorState();
        bindComposerToCurrentScope(bootSwitchGen);
        await loadDraftForCurrentScope(bootSwitchGen);
      }
    }
  }

  // ---- Native ChatGPT Scheduled Tasks (Automations) & Plugins Workspace Views ----
  function getAutomationTemplates(isEn) {
    if (isEn) {
      return [
        {
          icon: "activity",
          name: "Daily Repository Health Check",
          desc: "Every day at 09:00, inspect git status, uncommitted changes, and recent test failures.",
          prompt: "Check the workspace git status, recent commits, and run targeted health checks; summarize any risks or pending tasks.",
          rrule: "FREQ=DAILY;BYHOUR=9;BYMINUTE=0",
        },
        {
          icon: "shield",
          name: "Weekly Dependency & Security Audit",
          desc: "Every Monday at 10:00, review outdated packages and potential security advisories.",
          prompt: "Audit project dependencies and configuration for outdated packages or security risks, and produce a concise prioritized checklist.",
          rrule: "FREQ=WEEKLY;BYDAY=MO;BYHOUR=10;BYMINUTE=0",
        },
        {
          icon: "summary",
          name: "Weekly Progress Digest",
          desc: "Every Friday at 18:00, summarize completed commits and propose next week's priorities.",
          prompt: "Summarize all key commits and milestones completed this week in this workspace and list suggested follow-ups for next week.",
          rrule: "FREQ=WEEKLY;BYDAY=FR;BYHOUR=18;BYMINUTE=0",
        },
      ];
    }
    return [
      {
        icon: "activity",
        name: "每日项目巡检",
        desc: "每天上午 09:00 自动检查工作区变更、构建状态与待办事项并汇总报告。",
        prompt: "检查当前工作区的 git 状态、近期提交与关键单测结果，输出简洁的风险提示与今日待办清单。",
        rrule: "FREQ=DAILY;BYHOUR=9;BYMINUTE=0",
      },
      {
        icon: "shield",
        name: "依赖与安全检查",
        desc: "每周一上午 10:00 排查依赖版本更新与潜在安全风险，生成修复建议。",
        prompt: "排查当前项目的依赖版本、配置安全与潜在隐患，按优先级列出可执行修复建议。",
        rrule: "FREQ=WEEKLY;BYDAY=MO;BYHOUR=10;BYMINUTE=0",
      },
      {
        icon: "summary",
        name: "每周进展周报",
        desc: "每周五下午 18:00 自动汇总本周提交记录、已完成功能与下周计划。",
        prompt: "汇总本周工作区的核心提交记录、已完成功能与验证情况，并整理下周优先推进事项。",
        rrule: "FREQ=WEEKLY;BYDAY=FR;BYHOUR=18;BYMINUTE=0",
      },
    ];
  }

  function renderSuggestionIconSVG(kind) {
    if (kind === "shield") {
      return '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>';
    }
    if (kind === "summary") {
      return '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>';
    }
    return '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15.5 14"/></svg>';
  }

  function formatAutomationRRuleLabel(rrule, isEn) {
    const parts = {};
    String(rrule || "")
      .toUpperCase()
      .split(";")
      .forEach((seg) => {
        const kv = seg.split("=");
        if (kv.length === 2 && kv[0]) parts[kv[0].trim()] = kv[1].trim();
      });
    const hh = String(Math.max(0, Math.min(23, parseInt(parts.BYHOUR || "9", 10) || 0))).padStart(2, "0");
    const mm = String(Math.max(0, Math.min(59, parseInt(parts.BYMINUTE || "0", 10) || 0))).padStart(2, "0");
    const freq = parts.FREQ || "DAILY";
    if (freq === "HOURLY") {
      const iv = Math.max(1, parseInt(parts.INTERVAL || "1", 10) || 1);
      return isEn ? `Every ${iv}h` : `每 ${iv} 小时`;
    }
    if (freq === "WEEKLY") {
      const dayNamesZh = { MO: "一", TU: "二", WE: "三", TH: "四", FR: "五", SA: "六", SU: "日" };
      const dayNamesEn = { MO: "Mon", TU: "Tue", WE: "Wed", TH: "Thu", FR: "Fri", SA: "Sat", SU: "Sun" };
      const days = String(parts.BYDAY || "MO")
        .split(",")
        .map((d) => d.trim())
        .filter(Boolean);
      const dayStr = isEn
        ? days.map((d) => dayNamesEn[d] || d).join(", ")
        : "周" + days.map((d) => dayNamesZh[d] || d).join("、");
      return isEn ? `Weekly ${dayStr} ${hh}:${mm}` : `每${dayStr} ${hh}:${mm}`;
    }
    return isEn ? `Daily ${hh}:${mm}` : `每天 ${hh}:${mm}`;
  }

  function formatAutomationTimestamp(ms, isEn) {
    const n = Number(ms || 0);
    if (!Number.isFinite(n) || n <= 0) return isEn ? "—" : "—";
    try {
      const d = new Date(n);
      const mo = String(d.getMonth() + 1).padStart(2, "0");
      const da = String(d.getDate()).padStart(2, "0");
      const hh = String(d.getHours()).padStart(2, "0");
      const mm = String(d.getMinutes()).padStart(2, "0");
      return `${mo}-${da} ${hh}:${mm}`;
    } catch (_) {
      return "—";
    }
  }

  function parseRRuleToFormState(rrule) {
    const parts = {};
    String(rrule || "FREQ=DAILY;BYHOUR=9;BYMINUTE=0")
      .toUpperCase()
      .split(";")
      .forEach((seg) => {
        const kv = seg.split("=");
        if (kv.length === 2 && kv[0]) parts[kv[0].trim()] = kv[1].trim();
      });
    const freq = parts.FREQ === "WEEKLY" || parts.FREQ === "HOURLY" ? parts.FREQ : "DAILY";
    const hh = String(Math.max(0, Math.min(23, parseInt(parts.BYHOUR || "9", 10) || 0))).padStart(2, "0");
    const mm = String(Math.max(0, Math.min(59, parseInt(parts.BYMINUTE || "0", 10) || 0))).padStart(2, "0");
    const interval = Math.max(1, Math.min(168, parseInt(parts.INTERVAL || "6", 10) || 6));
    const days = String(parts.BYDAY || "MO")
      .split(",")
      .map((d) => d.trim())
      .filter((d) => ["MO", "TU", "WE", "TH", "FR", "SA", "SU"].includes(d));
    return { freq, time: `${hh}:${mm}`, interval, days: days.length ? days : ["MO"] };
  }

  function buildRRuleFromForm() {
    const freq = ($("cx-auto-freq-select") && $("cx-auto-freq-select").value) || "DAILY";
    if (freq === "HOURLY") {
      const ivRaw = parseInt(($("cx-auto-interval-input") && $("cx-auto-interval-input").value) || "6", 10);
      const iv = Number.isFinite(ivRaw) ? Math.max(1, Math.min(168, ivRaw)) : 6;
      return `FREQ=HOURLY;INTERVAL=${iv};BYMINUTE=0`;
    }
    const timeRaw = String(($("cx-auto-time-input") && $("cx-auto-time-input").value) || "09:00");
    const [hhRaw, mmRaw] = timeRaw.split(":");
    const hh = Math.max(0, Math.min(23, parseInt(hhRaw || "9", 10) || 0));
    const mm = Math.max(0, Math.min(59, parseInt(mmRaw || "0", 10) || 0));
    if (freq === "WEEKLY") {
      const row = $("cx-auto-weekdays-row");
      const chips = row && typeof row.querySelectorAll === "function" ? Array.from(row.querySelectorAll(".cx-weekday-chip.is-selected")) : [];
      const days = chips.map((c) => c.getAttribute("data-day")).filter(Boolean);
      return `FREQ=WEEKLY;BYDAY=${(days.length ? days : ["MO"]).join(",")};BYHOUR=${hh};BYMINUTE=${mm}`;
    }
    return `FREQ=DAILY;BYHOUR=${hh};BYMINUTE=${mm}`;
  }

  function syncAutomationFreqFieldVisibility(freq) {
    const f = String(freq || "DAILY").toUpperCase();
    const timeGrp = $("cx-auto-time-group");
    const ivGrp = $("cx-auto-interval-group");
    const wdGrp = $("cx-auto-weekdays-group");
    if (timeGrp) timeGrp.classList.toggle("hidden", f === "HOURLY");
    if (ivGrp) ivGrp.classList.toggle("hidden", f !== "HOURLY");
    if (wdGrp) wdGrp.classList.toggle("hidden", f !== "WEEKLY");
  }

  function setWorkspaceView(view, opts) {
    const next = view === "automations" || view === "plugins" ? view : "chat";
    if (state.workspaceView !== next) {
      state.visibleWorkspaceList = null;
      closeAutomationModal();
      closePluginDetailModal();
    }
    state.workspaceView = next;
    const isSub = next !== "chat";
    if (typeof document !== "undefined" && document.body && document.body.classList) {
      document.body.classList.toggle("is-workspace-subpage", isSub);
      document.body.setAttribute("data-workspace-view", next);
    }
    const autoView = $("cx-automations-view");
    const plugView = $("cx-plugins-view");
    if (autoView) autoView.classList.toggle("hidden", next !== "automations");
    if (plugView) plugView.classList.toggle("hidden", next !== "plugins");

    const navAuto = $("cx-nav-automations-btn");
    const navPlug = $("cx-nav-plugins-btn");
    if (navAuto) {
      navAuto.classList.toggle("is-active", next === "automations");
      navAuto.setAttribute("aria-current", next === "automations" ? "page" : "false");
    }
    if (navPlug) {
      navPlug.classList.toggle("is-active", next === "plugins");
      navPlug.setAttribute("aria-current", next === "plugins" ? "page" : "false");
    }

    if (isSub) {
      if (state.railOpen) closeRightRail();
      closeMobileDrawer();
      const titleText = next === "automations" ? uiText("automationsTitle") : uiText("pluginsTitle");
      if ($("cx-active-title")) $("cx-active-title").textContent = titleText;
      if ($("cx-topbar-mobile-title")) $("cx-topbar-mobile-title").textContent = titleText;
      if (!(opts && opts.skipMobileSync) && isMobileViewport()) {
        setMobileView("chat");
      }
      if (next === "automations") {
        renderAutomationsView();
        loadAutomations(false);
      } else if (next === "plugins") {
        renderPluginsView();
        loadPluginsHub(false);
      }
    } else if (!(opts && opts.skipHeaderRestore)) {
      if (state.activeThread) {
        const tTitle = cleanThreadTitle(state.activeThread.name || state.activeThread.title || state.activeThread.preview || "");
        if ($("cx-active-title")) $("cx-active-title").textContent = tTitle || uiText("newLocalTask");
        if ($("cx-topbar-mobile-title")) $("cx-topbar-mobile-title").textContent = tTitle || uiText("newLocalTask");
      } else {
        updateNewThreadHeaderAndLabels();
      }
    }
  }

  function workspaceListKey(view) {
    return JSON.stringify([view, targetSettingsKey(), currentEffectiveWorkspaceCwd()]);
  }

  // Every card and modal keeps the exact source it was rendered from.
  function workspaceList(view) {
    const key = workspaceListKey(view);
    let list = state.workspaceLists.get(key);
    if (!list || list.generation !== state.switchGeneration) {
      list = {
        view, key, node: currentTargetCodexNodeId(), cwd: currentEffectiveWorkspaceCwd(),
        generation: state.switchGeneration, request: 0, loading: false, data: null,
      };
      state.workspaceLists.set(key, list);
      if (state.workspaceLists.size > 16) state.workspaceLists.delete(state.workspaceLists.keys().next().value);
    }
    return list;
  }

  function currentWorkspaceList(list) {
    return !!list && list.generation === state.switchGeneration && !state.routeNodeConflict && !state.pendingSwitchDetail &&
      list.key === workspaceListKey(list.view) && state.workspaceLists.get(list.key) === list;
  }

  // Startup and unscoped thread links can resolve their owner after a subpage opened.
  function syncWorkspaceListOwner() {
    const view = state.workspaceView;
    if (view !== "plugins" && view !== "automations") return;
    if (state.routeNodeConflict || state.pendingSwitchDetail || currentWorkspaceList(state.visibleWorkspaceList)) return;
    closeAutomationModal();
    closePluginDetailModal();
    loadWorkspaceList(view, false);
  }

  async function loadWorkspaceList(view, force) {
    if (state.routeNodeConflict || state.pendingSwitchDetail) return;
    const list = workspaceList(view);
    if (state.workspaceView === view) state.visibleWorkspaceList = list;
    if (list.loading && !force) return;
    const request = ++list.request;
    const current = () => currentWorkspaceList(list) && list.request === request;
    list.loading = true;
    const plugins = view === "plugins";
    const render = plugins ? renderPluginsView : renderAutomationsView;
    if (state.workspaceView === view) render();
    try {
      const q = new URLSearchParams();
      if (plugins && list.cwd && !isNoProjectCwd(list.cwd)) q.set("cwd", list.cwd);
      if (plugins && force) q.set("refresh", "1");
      const path = "/gateway/codex/" + view + (q.toString() ? "?" + q.toString() : "");
      const data = await apiFetch(withNodeQuery(path, list.node));
      if (!current() || !matchesTargetNode(list.node, data)) return;
      list.data = data;
      if (!plugins && state.automationForm?.source === list) syncAutomationSubmitButton();
    } catch (err) {
      if (current() && state.workspaceView === view) {
        const isEn = resolveEffectiveUILang() === "en";
        const prefix = plugins ? (isEn ? "Failed to load plugins: " : "加载插件列表失败：")
          : (isEn ? "Failed to load scheduled tasks: " : "加载定时任务失败：");
        showToast(prefix + err.message, true);
      }
    } finally {
      if (list.request === request) list.loading = false;
      if (current() && state.workspaceView === view) render();
    }
  }

  function loadAutomations(force) {
    return loadWorkspaceList("automations", force);
  }

  function insertWorkspacePrompt(source, prompt, skill) {
    if (!currentWorkspaceList(source) || !isComposerReadyForCurrentScope()) return;
    const ta = $("cx-composer-input");
    if (!ta) return;
    setWorkspaceView("chat");
    if (skill?.name && skill.path) {
      addComposerMentionItem({
        type: "skill", kind: "skill", name: skill.name, displayName: skill.displayName || skill.name, path: skill.path,
      });
      if (!ta.value && prompt) ta.value = prompt;
    } else {
      const text = prompt || (skill?.name ? "$" + skill.name + " " : "");
      if (text) ta.value = ta.value ? ta.value + "\n\n" + text : text;
    }
    scheduleDraftSave();
    autoResizeTextarea();
    focusWithoutScroll(ta);
  }

  function renderAutomationsView() {
    const box = $("cx-automations-body");
    if (!box) return;
    const isEn = resolveEffectiveUILang() === "en";
    clearElementChildren(box);

    const source = workspaceList("automations");
    if (source.loading && !source.data) {
      const loading = document.createElement("div");
      loading.className = "cx-subview-empty";
      loading.textContent = isEn ? "Loading scheduled tasks…" : "正在加载定时任务…";
      box.appendChild(loading);
      return;
    }

    const allItems = Array.isArray(source.data?.automations) ? source.data.automations : [];
    const templates = getAutomationTemplates(isEn);

    if (allItems.length === 0) {
      // Native ChatGPT Empty State: Centered Title + Subtitle + 3 Dashed Suggestion Cards
      const hero = document.createElement("div");
      hero.className = "cx-auto-empty-hero";
      hero.innerHTML =
        '<div class="cx-auto-empty-icon">' +
        '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15.5 14"/></svg>' +
        "</div>" +
        '<h2 class="cx-auto-empty-title">' +
        escapeHTML(isEn ? "Schedule recurring tasks with ChatGPT" : "安排 ChatGPT 定时执行任务") +
        "</h2>" +
        '<p class="cx-auto-empty-sub">' +
        escapeHTML(
          isEn
            ? "ChatGPT can handle recurring project checks, audits, and digests automatically on your schedule."
            : "ChatGPT 可以帮你处理持续性的项目巡检、代码审查与定期提醒。"
        ) +
        "</p>";
      box.appendChild(hero);

      const sugList = document.createElement("div");
      sugList.className = "cx-auto-suggestions";
      templates.forEach((tpl) => {
        const card = document.createElement("button");
        card.type = "button";
        card.className = "cx-auto-suggestion-card";
        card.innerHTML =
          '<span class="cx-auto-suggestion-ico">' +
          renderSuggestionIconSVG(tpl.icon) +
          "</span>" +
          '<span class="cx-auto-suggestion-copy">' +
          '<span class="cx-auto-suggestion-name">' +
          escapeHTML(tpl.name) +
          "</span>" +
          '<span class="cx-auto-suggestion-desc">' +
          escapeHTML(tpl.desc) +
          "</span>" +
          "</span>";
        card.addEventListener("click", () => {
          if (!currentWorkspaceList(source)) return;
          openAutomationModal({
            name: tpl.name,
            prompt: tpl.prompt,
            rrule: tpl.rrule,
            cwds: currentEffectiveWorkspaceCwd() && !isNoProjectCwd(currentEffectiveWorkspaceCwd())
              ? [currentEffectiveWorkspaceCwd()]
              : [],
          });
        });
        sugList.appendChild(card);
      });
      box.appendChild(sugList);

      const hint = document.createElement("div");
      hint.className = "cx-auto-chat-hint";
      const chatBtn = document.createElement("button");
      chatBtn.type = "button";
      chatBtn.className = "cx-secondary-btn";
      chatBtn.textContent = isEn ? "Set up in conversation" : "在对话中设置";
      chatBtn.addEventListener("click", () => {
        insertWorkspacePrompt(source, isEn
          ? "Help me set up a recurring scheduled task for this project: "
          : "帮我为当前项目规划一个定时执行任务：");
      });
      hint.appendChild(chatBtn);
      box.appendChild(hint);
      return;
    }

    // Active / Paused filter tabs
    const activeCount = allItems.filter((a) => String(a.status || "").toUpperCase() === "ACTIVE").length;
    const pausedCount = allItems.length - activeCount;
    const filterBar = document.createElement("div");
    filterBar.className = "cx-subview-tabs";
    filterBar.setAttribute("role", "tablist");
    [
      { id: "all", label: isEn ? "All" : "全部", count: allItems.length },
      { id: "active", label: isEn ? "Active" : "运行中", count: activeCount },
      { id: "paused", label: isEn ? "Paused" : "已暂停", count: pausedCount },
    ].forEach((tab) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "cx-sidebar-tab" + (state.automationsFilter === tab.id ? " is-active" : "");
      btn.setAttribute("role", "tab");
      btn.setAttribute("aria-selected", state.automationsFilter === tab.id ? "true" : "false");
      btn.innerHTML =
        "<span>" +
        escapeHTML(tab.label) +
        '</span><span class="mgy-tab-count">' +
        (tab.count > 0 ? String(tab.count) : "") +
        "</span>";
      btn.addEventListener("click", () => {
        state.automationsFilter = tab.id;
        renderAutomationsView();
      });
      filterBar.appendChild(btn);
    });
    box.appendChild(filterBar);

    const visibleItems = allItems.filter((it) => {
      const active = String(it.status || "").toUpperCase() === "ACTIVE";
      if (state.automationsFilter === "active") return active;
      if (state.automationsFilter === "paused") return !active;
      return true;
    });

    const listEl = document.createElement("div");
    listEl.className = "cx-auto-list";
    if (visibleItems.length === 0) {
      const emptyFilter = document.createElement("div");
      emptyFilter.className = "cx-subview-empty";
      emptyFilter.textContent = isEn ? "No scheduled tasks in this filter" : "当前筛选下暂无定时任务";
      listEl.appendChild(emptyFilter);
    } else {
      visibleItems.forEach((item) => {
        const isActive = String(item.status || "").toUpperCase() === "ACTIVE";
        const card = document.createElement("div");
        card.className = "cx-auto-card" + (isActive ? "" : " is-paused");
        card.setAttribute("data-automation-id", item.id);

        const top = document.createElement("div");
        top.className = "cx-auto-card-top";

        const titleGrp = document.createElement("div");
        titleGrp.className = "cx-auto-card-title-group";
        const cwdLabel =
          Array.isArray(item.cwds) && item.cwds.length > 0
            ? resolveProjectDisplayLabel(item.cwds[0], "", "")
            : isEn
            ? "General"
            : "通用";
        titleGrp.innerHTML =
          '<div class="cx-auto-card-title-row">' +
          '<span class="cx-dot ' +
          (isActive ? "cx-dot-positive" : "cx-dot-muted") +
          '"></span>' +
          '<span class="cx-auto-card-name">' +
          escapeHTML(item.name || "") +
          "</span>" +
          "</div>" +
          '<div class="cx-auto-meta-row">' +
          '<span class="cx-auto-pill">' +
          escapeHTML(formatAutomationRRuleLabel(item.rrule, isEn)) +
          "</span>" +
          '<span class="cx-auto-pill">' +
          escapeHTML(cwdLabel) +
          "</span>" +
          "</div>";

        const sw = document.createElement("button");
        sw.type = "button";
        sw.className = "mgy-pt-switch" + (isActive ? " is-on" : "");
        sw.setAttribute("role", "switch");
        sw.setAttribute("aria-checked", isActive ? "true" : "false");
        sw.setAttribute("aria-label", isActive ? (isEn ? "Pause task" : "暂停任务") : (isEn ? "Resume task" : "启用任务"));
        sw.addEventListener("click", async () => {
          const nextStatus = isActive ? "PAUSED" : "ACTIVE";
          try {
            if (!currentWorkspaceList(source)) return;
            const targetNode = source.node;
            await apiFetch(withNodeQuery("/gateway/codex/automations/" + encodeURIComponent(item.id), targetNode), {
              method: "PATCH",
              body: JSON.stringify({ status: nextStatus }),
            });
            if (!currentWorkspaceList(source)) return;
            showToast(
              nextStatus === "ACTIVE"
                ? isEn
                  ? "Task enabled"
                  : "已启用定时任务"
                : isEn
                ? "Task paused"
                : "已暂停定时任务",
              false
            );
            await loadAutomations(true);
          } catch (err) {
            if (!currentWorkspaceList(source)) return;
            showToast((isEn ? "Failed to update task: " : "更新定时任务失败：") + err.message, true);
          }
        });

        top.appendChild(titleGrp);
        top.appendChild(sw);
        card.appendChild(top);

        const promptP = document.createElement("p");
        promptP.className = "cx-auto-card-prompt";
        promptP.textContent = item.prompt || "";
        card.appendChild(promptP);

        const foot = document.createElement("div");
        foot.className = "cx-auto-card-foot";
        const times = document.createElement("div");
        times.className = "cx-auto-times";
        times.innerHTML =
          "<span>" +
          escapeHTML(isEn ? "Next: " : "下次运行：") +
          escapeHTML(isActive ? formatAutomationTimestamp(item.nextRunAt, isEn) : isEn ? "Paused" : "已暂停") +
          "</span>" +
          "<span>" +
          escapeHTML(isEn ? "Last: " : "上次运行：") +
          escapeHTML(formatAutomationTimestamp(item.lastRunAt, isEn)) +
          "</span>";

        const acts = document.createElement("div");
        acts.className = "cx-auto-actions";

        const runBtn = document.createElement("button");
        runBtn.type = "button";
        runBtn.className = "cx-secondary-btn cx-small-btn";
        runBtn.textContent = isEn ? "Run now" : "立即运行";
        runBtn.addEventListener("click", () => runAutomationNow(item.id, runBtn, source));

        const editBtn = document.createElement("button");
        editBtn.type = "button";
        editBtn.className = "cx-secondary-btn cx-small-btn";
        editBtn.textContent = isEn ? "Edit" : "编辑";
        editBtn.addEventListener("click", () => openAutomationModal(item, source));

        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "cx-secondary-btn cx-small-btn";
        delBtn.textContent = isEn ? "Delete" : "删除";
        delBtn.addEventListener("click", async () => {
          try {
            if (!currentWorkspaceList(source)) return;
            const targetNode = source.node;
            await apiFetch(withNodeQuery("/gateway/codex/automations/" + encodeURIComponent(item.id), targetNode), {
              method: "DELETE",
            });
            if (!currentWorkspaceList(source)) return;
            showToast(isEn ? "Task deleted" : "已删除定时任务", false);
            await loadAutomations(true);
          } catch (err) {
            if (!currentWorkspaceList(source)) return;
            showToast((isEn ? "Delete failed: " : "删除失败：") + err.message, true);
          }
        });

        acts.appendChild(runBtn);
        acts.appendChild(editBtn);
        acts.appendChild(delBtn);
        foot.appendChild(times);
        foot.appendChild(acts);
        card.appendChild(foot);

        if (Array.isArray(item.runs) && item.runs.length > 0) {
          const runsWrap = document.createElement("div");
          runsWrap.className = "cx-auto-runs";
          item.runs.slice(0, 3).forEach((run) => {
            const row = document.createElement("button");
            row.type = "button";
            row.className = "cx-auto-run-row";
            row.innerHTML =
              "<span>" +
              escapeHTML(run.threadTitle || run.inboxTitle || run.threadId) +
              "</span><span>" +
              escapeHTML((run.status || "") + " · " + formatAutomationTimestamp(run.createdAt, isEn)) +
              "</span>";
            row.addEventListener("click", () => {
              if (run.threadId) {
                if (currentWorkspaceList(source)) selectThread(run.threadId, true, source.node);
              }
            });
            runsWrap.appendChild(row);
          });
          card.appendChild(runsWrap);
        }

        listEl.appendChild(card);
      });
    }
    box.appendChild(listEl);
  }

  async function runAutomationNow(id, btnEl, source) {
    if (!currentWorkspaceList(source)) return;
    const isEn = resolveEffectiveUILang() === "en";
    if (btnEl) btnEl.disabled = true;
    try {
      const targetNode = source.node;
      const res = await apiFetch(
        withNodeQuery("/gateway/codex/automations/" + encodeURIComponent(id) + "/run", targetNode),
        { method: "POST", body: "{}" }
      );
      if (!currentWorkspaceList(source)) return;
      showToast(isEn ? "Scheduled task started" : "已触发定时任务执行", false);
      await loadAutomations(true);
      await refreshThreadsList(true);
      if (!currentWorkspaceList(source) || !matchesTargetNode(targetNode, res?.thread)) return;
      const tid = res && res.thread && res.thread.id;
      if (tid) {
        await selectThread(tid, true, targetNode);
      }
    } catch (err) {
      if (!currentWorkspaceList(source)) return;
      showToast((isEn ? "Failed to run task: " : "运行定时任务失败：") + err.message, true);
    } finally {
      if (btnEl) btnEl.disabled = false;
    }
  }

  function buildAutomationProjectSelectOptions(selectedCwd) {
    const isEn = resolveEffectiveUILang() === "en";
    const opts = [{ value: "", label: isEn ? "No project (General)" : "无项目（通用）" }];
    const seen = new Set([""]);
    const pushCwd = (rawCwd, labelHint) => {
      const clean = stripNodeHintFromPath(rawCwd || "");
      if (!clean || isNoProjectCwd(clean) || seen.has(clean)) return;
      seen.add(clean);
      opts.push({ value: clean, label: labelHint || resolveProjectDisplayLabel(clean, "", "") });
    };
    const owner = currentTargetCodexNodeId() || "local";
    if (selectedCwd) pushCwd(selectedCwd, "");
    if (Array.isArray(state.projectsCache)) {
      state.projectsCache.forEach((p) => {
        if (p && !p.archived && (extractProjectNodeId(p) || "local") === owner) {
          pushCwd(p.path || p.uri || "", p.alias || p.name || "");
        }
      });
    }
    if (Array.isArray(state.threads)) {
      state.threads.forEach((t) => {
        if (t?.cwd && (t.nodeId || "local") === owner) pushCwd(t.cwd, "");
      });
    }
    return opts;
  }

  function ensureAutomationModalPickers(selectedFreq, selectedCwd) {
    const isEn = resolveEffectiveUILang() === "en";
    const freqOpts = [
      { value: "DAILY", label: isEn ? "Daily" : "每天" },
      { value: "WEEKLY", label: isEn ? "Weekly" : "每周" },
      { value: "HOURLY", label: isEn ? "Every N hours" : "每隔小时" },
    ];
    const freqBtn = $("cx-auto-freq-select");
    if (freqBtn && window.AgySelect && typeof window.AgySelect.mount === "function") {
      if (!state.autoFreqPicker) {
        state.autoFreqPicker = window.AgySelect.mount(freqBtn, {
          options: freqOpts,
          value: selectedFreq || "DAILY",
          onChange: (val) => syncAutomationFreqFieldVisibility(val),
        });
      } else {
        state.autoFreqPicker.setOptions(freqOpts, selectedFreq || "DAILY");
      }
      freqBtn.value = selectedFreq || "DAILY";
    }
    const cwdOpts = buildAutomationProjectSelectOptions(selectedCwd);
    const cwdBtn = $("cx-auto-cwd-select");
    if (cwdBtn && window.AgySelect && typeof window.AgySelect.mount === "function") {
      if (!state.autoCwdPicker) {
        state.autoCwdPicker = window.AgySelect.mount(cwdBtn, {
          options: cwdOpts,
          value: selectedCwd || "",
        });
      } else {
        state.autoCwdPicker.setOptions(cwdOpts, selectedCwd || "");
      }
      cwdBtn.value = selectedCwd || "";
    }
  }

  function syncAutomationSubmitButton() {
    const form = state.automationForm;
    if (!form) return;
    form.paused = !state.editingAutomationId && form.source.data?.schedulerAvailable === false;
    const submit = $("cx-submit-automation-btn");
    if (submit) {
      submit.disabled = !!form.saving;
      submit.textContent = form.paused
        ? (resolveEffectiveUILang() === "en" ? "Save as paused" : "保存为暂停任务") : uiText("save");
    }
  }

  function openAutomationModal(itemOrPreset, source = workspaceList("automations")) {
    if (!currentWorkspaceList(source)) return;
    const modal = $("cx-automation-modal");
    if (!modal) return;
    const isEdit = Boolean(itemOrPreset && itemOrPreset.id);
    state.editingAutomationId = isEdit ? String(itemOrPreset.id) : "";
    const titleEl = $("cx-automation-modal-title");
    if (titleEl) {
      titleEl.textContent = isEdit ? uiText("automationModalEditTitle") : uiText("automationModalCreateTitle");
    }
    if ($("cx-auto-name-input")) $("cx-auto-name-input").value = (itemOrPreset && itemOrPreset.name) || "";
    if ($("cx-auto-prompt-input")) $("cx-auto-prompt-input").value = (itemOrPreset && itemOrPreset.prompt) || "";
    const parsed = parseRRuleToFormState(itemOrPreset && itemOrPreset.rrule);
    if ($("cx-auto-time-input")) $("cx-auto-time-input").value = parsed.time;
    if ($("cx-auto-interval-input")) $("cx-auto-interval-input").value = String(parsed.interval);
    const wdRow = $("cx-auto-weekdays-row");
    if (wdRow && typeof wdRow.querySelectorAll === "function") {
      wdRow.querySelectorAll(".cx-weekday-chip").forEach((chip) => {
        const d = chip.getAttribute("data-day");
        chip.classList.toggle("is-selected", parsed.days.includes(d));
      });
    }
    const defaultCwd =
      isEdit || (itemOrPreset && Array.isArray(itemOrPreset.cwds))
        ? itemOrPreset.cwds?.[0] || ""
        : currentEffectiveWorkspaceCwd() && !isNoProjectCwd(currentEffectiveWorkspaceCwd())
        ? currentEffectiveWorkspaceCwd()
        : "";
    ensureAutomationModalPickers(parsed.freq, defaultCwd);
    syncAutomationFreqFieldVisibility(parsed.freq);
    // A simplified form cannot round-trip arbitrary RRULEs or a multi-directory task.
    state.automationForm = {
      source, name: $("cx-auto-name-input").value.trim(),
      prompt: $("cx-auto-prompt-input").value.trim(),
      cwd: $("cx-auto-cwd-select").value || "", rrule: buildRRuleFromForm(),
    };
    syncAutomationSubmitButton();
    modal.classList.remove("hidden");
    focusWithoutScroll($("cx-auto-name-input"));
  }

  function closeAutomationModal() {
    const modal = $("cx-automation-modal");
    if (modal) modal.classList.add("hidden");
    state.editingAutomationId = "";
    state.automationForm = null;
  }

  async function submitAutomationForm(ev) {
    if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
    const isEn = resolveEffectiveUILang() === "en";
    const name = String(($("cx-auto-name-input") && $("cx-auto-name-input").value) || "").trim();
    const prompt = String(($("cx-auto-prompt-input") && $("cx-auto-prompt-input").value) || "").trim();
    if (!name) {
      showToast(isEn ? "Please enter a task name" : "请输入任务名称", true);
      return;
    }
    if (!prompt) {
      showToast(isEn ? "Please enter task instructions" : "请输入执行指令", true);
      return;
    }
    const form = state.automationForm;
    if (!form || form.saving || !currentWorkspaceList(form.source)) return;
    const source = form.source;
    const rrule = buildRRuleFromForm();
    const cwdVal = String(($("cx-auto-cwd-select") && $("cx-auto-cwd-select").value) || "").trim();
    const payload = {
      name,
      prompt,
      rrule,
      cwds: cwdVal ? [cwdVal] : [],
    };
    if (state.editingAutomationId) {
      if (form.name === name) delete payload.name;
      if (form.prompt === prompt) delete payload.prompt;
      if (form.cwd === cwdVal) delete payload.cwds;
      if (form.rrule === rrule) delete payload.rrule;
      if (!Object.keys(payload).length) return closeAutomationModal();
    } else if (form.paused) {
      payload.status = "PAUSED";
    }
    form.saving = true;
    syncAutomationSubmitButton();
    try {
      const targetNode = source.node;
      if (state.editingAutomationId) {
        await apiFetch(
          withNodeQuery("/gateway/codex/automations/" + encodeURIComponent(state.editingAutomationId), targetNode),
          { method: "PATCH", body: JSON.stringify(payload) }
        );
        if (form !== state.automationForm || !currentWorkspaceList(source)) return;
        showToast(isEn ? "Scheduled task updated" : "定时任务已更新", false);
      } else {
        await apiFetch(withNodeQuery("/gateway/codex/automations", targetNode), {
          method: "POST",
          body: JSON.stringify(payload),
        });
        if (form !== state.automationForm || !currentWorkspaceList(source)) return;
        showToast(form.paused ? (isEn ? "Saved as paused" : "已保存为暂停任务")
          : (isEn ? "Scheduled task created" : "定时任务已创建"), false);
      }
      closeAutomationModal();
      await loadAutomations(true);
    } catch (err) {
      if (form !== state.automationForm || !currentWorkspaceList(source)) return;
      showToast((isEn ? "Failed to save task: " : "保存定时任务失败：") + err.message, true);
    } finally {
      form.saving = false;
      if (form === state.automationForm) syncAutomationSubmitButton();
    }
  }

  function loadPluginsHub(force) {
    return loadWorkspaceList("plugins", force);
  }

  function renderPluginLogoContent(containerEl, plugin) {
    if (!containerEl) return;
    containerEl.textContent = "";
    const logoUrl = plugin && typeof plugin.logoUrl === "string" ? plugin.logoUrl.trim() : "";
    if (logoUrl && logoUrl.startsWith("https://")) {
      const img = document.createElement("img");
      img.setAttribute("src", logoUrl);
      img.setAttribute("alt", plugin.displayName || plugin.name || "");
      img.addEventListener("error", () => {
        containerEl.textContent = String((plugin.displayName || plugin.name || "P")).slice(0, 1).toUpperCase();
      });
      containerEl.appendChild(img);
      return;
    }
    containerEl.innerHTML =
      '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><line x1="17.5" y1="14" x2="17.5" y2="21"/><line x1="14" y1="17.5" x2="21" y2="17.5"/></svg>';
  }

  async function installPluginItem(plugin, btnEl, source) {
    if (!currentWorkspaceList(source)) return;
    const isEn = resolveEffectiveUILang() === "en";
    if (btnEl) btnEl.disabled = true;
    try {
      const targetNode = source.node;
      await apiFetch(withNodeQuery("/gateway/codex/plugins/install", targetNode), {
        method: "POST",
        body: JSON.stringify({
          pluginName: plugin.name || plugin.id,
          marketplacePath: plugin.marketplacePath || undefined,
          remoteMarketplaceName: plugin.remoteMarketplaceName || undefined,
        }),
      });
      if (!currentWorkspaceList(source)) return;
      showToast(isEn ? `Installed ${plugin.displayName || plugin.name}` : `已安装插件：${plugin.displayName || plugin.name}`, false);
      closePluginDetailModal();
      await loadPluginsHub(true);
      if (currentWorkspaceList(source)) ensureCodexCatalogLoaded(true).catch(() => {});
    } catch (err) {
      if (!currentWorkspaceList(source)) return;
      showToast((isEn ? "Install failed: " : "安装插件失败：") + err.message, true);
    } finally {
      if (btnEl) btnEl.disabled = false;
    }
  }

  async function uninstallPluginItem(plugin, btnEl, source) {
    if (!currentWorkspaceList(source)) return;
    const isEn = resolveEffectiveUILang() === "en";
    if (btnEl) btnEl.disabled = true;
    try {
      const targetNode = source.node;
      await apiFetch(withNodeQuery("/gateway/codex/plugins/uninstall", targetNode), {
        method: "POST",
        body: JSON.stringify({ pluginId: plugin.id }),
      });
      if (!currentWorkspaceList(source)) return;
      showToast(isEn ? `Uninstalled ${plugin.displayName || plugin.name}` : `已卸载插件：${plugin.displayName || plugin.name}`, false);
      closePluginDetailModal();
      await loadPluginsHub(true);
      if (currentWorkspaceList(source)) ensureCodexCatalogLoaded(true).catch(() => {});
    } catch (err) {
      if (!currentWorkspaceList(source)) return;
      showToast((isEn ? "Uninstall failed: " : "卸载插件失败：") + err.message, true);
    } finally {
      if (btnEl) btnEl.disabled = false;
    }
  }

  async function toggleExtensionItem(kind, payload, swEl, source) {
    if (!currentWorkspaceList(source)) return;
    const isEn = resolveEffectiveUILang() === "en";
    if (swEl) swEl.disabled = true;
    try {
      const targetNode = source.node;
      await apiFetch(withNodeQuery("/gateway/codex/plugins/toggle", targetNode), {
        method: "POST",
        body: JSON.stringify(Object.assign({ kind }, payload)),
      });
      if (!currentWorkspaceList(source)) return;
      showToast(
        payload.enabled
          ? isEn
            ? "Enabled"
            : "已启用"
          : isEn
          ? "Disabled"
          : "已停用",
        false
      );
      await loadPluginsHub(true);
      if (currentWorkspaceList(source)) ensureCodexCatalogLoaded(true).catch(() => {});
    } catch (err) {
      if (!currentWorkspaceList(source)) return;
      showToast((isEn ? "Toggle failed: " : "切换状态失败：") + err.message, true);
    } finally {
      if (swEl) swEl.disabled = false;
    }
  }

  function openPluginDetailModal(plugin, source) {
    if (!currentWorkspaceList(source)) return;
    const modal = $("cx-plugin-detail-modal");
    if (!modal || !plugin) return;
    const isEn = resolveEffectiveUILang() === "en";
    renderPluginLogoContent($("cx-plugin-detail-icon"), plugin);
    if ($("cx-plugin-detail-title")) $("cx-plugin-detail-title").textContent = plugin.displayName || plugin.name || plugin.id;
    const metaParts = [];
    if (plugin.developerName) metaParts.push(plugin.developerName);
    if (plugin.category) metaParts.push(plugin.category);
    if (plugin.marketplaceDisplayName || plugin.marketplace) metaParts.push(plugin.marketplaceDisplayName || plugin.marketplace);
    if (plugin.version) metaParts.push("v" + plugin.version);
    if ($("cx-plugin-detail-meta")) $("cx-plugin-detail-meta").textContent = metaParts.join(" · ") || plugin.id;

    const body = $("cx-plugin-detail-body");
    if (body) {
      clearElementChildren(body);
      const desc = document.createElement("p");
      desc.className = "cx-subview-desc";
      desc.textContent = plugin.longDescription || plugin.shortDescription || (isEn ? "No description available." : "暂无详细说明。");
      body.appendChild(desc);

      if (Array.isArray(plugin.capabilities) && plugin.capabilities.length > 0) {
        const capWrap = document.createElement("div");
        capWrap.className = "cx-auto-meta-row";
        plugin.capabilities.forEach((cap) => {
          const pill = document.createElement("span");
          pill.className = "cx-plugin-badge";
          pill.textContent = cap;
          capWrap.appendChild(pill);
        });
        body.appendChild(capWrap);
      }

      if (Array.isArray(plugin.defaultPrompt) && plugin.defaultPrompt.length > 0) {
        const promptSec = document.createElement("div");
        promptSec.className = "cx-field-group";
        const lbl = document.createElement("label");
        lbl.textContent = isEn ? "Try starter prompt" : "快捷使用示例";
        promptSec.appendChild(lbl);
        const plist = document.createElement("div");
        plist.className = "cx-plugin-prompt-list";
        plugin.defaultPrompt.forEach((pText) => {
          const pBtn = document.createElement("button");
          pBtn.type = "button";
          pBtn.className = "cx-plugin-prompt-btn";
          pBtn.textContent = pText;
          pBtn.addEventListener("click", () => insertWorkspacePrompt(source, pText));
          plist.appendChild(pBtn);
        });
        promptSec.appendChild(plist);
        body.appendChild(promptSec);
      }
    }

    const foot = $("cx-plugin-detail-foot");
    if (foot) {
      clearElementChildren(foot);
      const closeBtn = document.createElement("button");
      closeBtn.type = "button";
      closeBtn.className = "cx-secondary-btn";
      closeBtn.textContent = isEn ? "Close" : "关闭";
      closeBtn.addEventListener("click", closePluginDetailModal);
      foot.appendChild(closeBtn);

      if (plugin.installed) {
        const unBtn = document.createElement("button");
        unBtn.type = "button";
        unBtn.className = "cx-secondary-btn";
        unBtn.textContent = isEn ? "Uninstall" : "卸载";
        unBtn.addEventListener("click", () => uninstallPluginItem(plugin, unBtn, source));
        foot.appendChild(unBtn);
      } else {
        const inBtn = document.createElement("button");
        inBtn.type = "button";
        inBtn.className = "cx-primary-btn";
        inBtn.textContent = isEn ? "Install" : "安装";
        inBtn.addEventListener("click", () => installPluginItem(plugin, inBtn, source));
        foot.appendChild(inBtn);
      }
    }
    modal.classList.remove("hidden");
  }

  function closePluginDetailModal() {
    const modal = $("cx-plugin-detail-modal");
    if (modal) modal.classList.add("hidden");
  }

  function buildPluginCardEl(plugin, isEn, source) {
    const card = document.createElement("div");
    card.className = "cx-plugin-card";
    card.setAttribute("data-plugin-id", plugin.id);

    const iconBox = document.createElement("div");
    iconBox.className = "cx-plugin-icon-box";
    renderPluginLogoContent(iconBox, plugin);
    card.appendChild(iconBox);

    const copy = document.createElement("div");
    copy.className = "cx-plugin-copy";
    const nameRow = document.createElement("div");
    nameRow.className = "cx-plugin-name-row";
    const nameEl = document.createElement("span");
    nameEl.className = "cx-plugin-name";
    nameEl.textContent = plugin.displayName || plugin.name || plugin.id;
    nameRow.appendChild(nameEl);
    if (plugin.category || plugin.marketplaceDisplayName || plugin.marketplace) {
      const badge = document.createElement("span");
      badge.className = "cx-plugin-badge";
      badge.textContent = plugin.category || plugin.marketplaceDisplayName || plugin.marketplace;
      nameRow.appendChild(badge);
    }
    copy.appendChild(nameRow);

    const desc = document.createElement("p");
    desc.className = "cx-plugin-desc";
    desc.textContent = plugin.shortDescription || plugin.longDescription || plugin.id;
    copy.appendChild(desc);
    card.appendChild(copy);

    const actions = document.createElement("div");
    actions.className = "cx-plugin-card-actions";
    if (plugin.installed) {
      const sw = document.createElement("button");
      sw.type = "button";
      sw.className = "mgy-pt-switch" + (plugin.enabled ? " is-on" : "");
      sw.setAttribute("role", "switch");
      sw.setAttribute("aria-checked", plugin.enabled ? "true" : "false");
      sw.setAttribute("aria-label", plugin.displayName || plugin.name || plugin.id);
      sw.addEventListener("click", (ev) => {
        ev.stopPropagation();
        toggleExtensionItem("plugin", { id: plugin.id, enabled: !plugin.enabled }, sw, source);
      });
      const detailBtn = document.createElement("button");
      detailBtn.type = "button";
      detailBtn.className = "cx-secondary-btn cx-small-btn";
      detailBtn.textContent = isEn ? "Details" : "详情";
      detailBtn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        openPluginDetailModal(plugin, source);
      });
      actions.appendChild(sw);
      actions.appendChild(detailBtn);
    } else {
      const installBtn = document.createElement("button");
      installBtn.type = "button";
      installBtn.className = "cx-primary-btn cx-small-btn";
      installBtn.textContent = isEn ? "Add" : "安装";
      installBtn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        installPluginItem(plugin, installBtn, source);
      });
      const detailBtn = document.createElement("button");
      detailBtn.type = "button";
      detailBtn.className = "cx-secondary-btn cx-small-btn";
      detailBtn.textContent = isEn ? "Details" : "详情";
      detailBtn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        openPluginDetailModal(plugin, source);
      });
      actions.appendChild(installBtn);
      actions.appendChild(detailBtn);
    }
    card.appendChild(actions);
    return card;
  }

  function renderPluginsView() {
    const box = $("cx-plugins-body");
    if (!box) return;
    const isEn = resolveEffectiveUILang() === "en";
    clearElementChildren(box);

    const source = workspaceList("plugins");
    const hub = source.data || { plugins: [], skills: [], mcpServers: [], apps: [] };
    const allPlugins = Array.isArray(hub.plugins) ? hub.plugins : [];
    const installedPlugins = allPlugins.filter((p) => p && p.installed);
    const allSkills = Array.isArray(hub.skills) ? hub.skills : [];
    const allMcp = Array.isArray(hub.mcpServers) ? hub.mcpServers : [];

    if ($("cx-plugins-count-discover")) $("cx-plugins-count-discover").textContent = allPlugins.length > 0 ? String(allPlugins.length) : "";
    if ($("cx-plugins-count-installed")) $("cx-plugins-count-installed").textContent = installedPlugins.length > 0 ? String(installedPlugins.length) : "";
    if ($("cx-plugins-count-skills")) $("cx-plugins-count-skills").textContent = allSkills.length > 0 ? String(allSkills.length) : "";
    if ($("cx-plugins-count-mcp")) $("cx-plugins-count-mcp").textContent = allMcp.length > 0 ? String(allMcp.length) : "";

    const tabsWrap = $("cx-plugins-tabs");
    if (tabsWrap && typeof tabsWrap.querySelectorAll === "function") {
      tabsWrap.querySelectorAll("[data-plugins-tab]").forEach((btn) => {
        const active = btn.getAttribute("data-plugins-tab") === state.pluginsTab;
        btn.classList.toggle("is-active", active);
        btn.setAttribute("aria-selected", active ? "true" : "false");
      });
    }

    if (source.loading && !source.data) {
      const loading = document.createElement("div");
      loading.className = "cx-subview-empty";
      loading.textContent = isEn ? "Loading plugins…" : "正在加载插件与扩展…";
      box.appendChild(loading);
      return;
    }

    const q = String(state.pluginsQuery || "").trim().toLowerCase();
    const matchesQuery = (...fields) => {
      if (!q) return true;
      return fields.some((f) => String(f || "").toLowerCase().includes(q));
    };

    if (state.pluginsTab === "discover" || state.pluginsTab === "installed") {
      const base = state.pluginsTab === "installed" ? installedPlugins : allPlugins;
      const filtered = base.filter((p) =>
        matchesQuery(p.displayName, p.name, p.id, p.shortDescription, p.category, p.developerName, p.marketplace)
      );
      if (filtered.length === 0) {
        const empty = document.createElement("div");
        empty.className = "cx-subview-empty";
        empty.textContent = q
          ? isEn
            ? "No matching plugins found"
            : "没有匹配的插件"
          : state.pluginsTab === "installed"
          ? isEn
            ? "No installed Codex plugins yet"
            : "暂未安装 Codex 插件"
          : isEn
          ? "No plugins available from Codex daemon"
          : "当前未获取到可用插件（请确认本机 ChatGPT · Codex 已连接）";
        box.appendChild(empty);
        return;
      }

      if (state.pluginsTab === "discover" && !q) {
        const featured = filtered.filter((p) => p.featured);
        if (featured.length > 0) {
          const sec = document.createElement("div");
          sec.className = "cx-plugins-section";
          const head = document.createElement("div");
          head.className = "cx-plugins-section-head";
          head.innerHTML = '<h2 class="cx-plugins-section-title">' + escapeHTML(isEn ? "Featured" : "精选") + "</h2>";
          sec.appendChild(head);
          const grid = document.createElement("div");
          grid.className = "cx-plugins-grid";
          featured.forEach((p) => grid.appendChild(buildPluginCardEl(p, isEn, source)));
          sec.appendChild(grid);
          box.appendChild(sec);
        }
      }

      const secAll = document.createElement("div");
      secAll.className = "cx-plugins-section";
      if (state.pluginsTab === "discover") {
        const head = document.createElement("div");
        head.className = "cx-plugins-section-head";
        head.innerHTML =
          '<h2 class="cx-plugins-section-title">' +
          escapeHTML(isEn ? "All Plugins" : "全部插件") +
          "</h2>";
        secAll.appendChild(head);
      }
      const grid = document.createElement("div");
      grid.className = "cx-plugins-grid";
      filtered.forEach((p) => grid.appendChild(buildPluginCardEl(p, isEn, source)));
      secAll.appendChild(grid);
      box.appendChild(secAll);
      return;
    }

    if (state.pluginsTab === "skills") {
      const filtered = allSkills.filter((sk) =>
        matchesQuery(sk.displayName, sk.name, sk.description, sk.scope, sk.pluginId)
      );
      if (filtered.length === 0) {
        const empty = document.createElement("div");
        empty.className = "cx-subview-empty";
        empty.textContent = q
          ? isEn
            ? "No matching skills found"
            : "没有匹配的技能"
          : isEn
          ? "No Codex skills discovered yet"
          : "暂未发现本地或插件技能";
        box.appendChild(empty);
        return;
      }
      const grid = document.createElement("div");
      grid.className = "cx-plugins-grid";
      filtered.forEach((sk) => {
        const card = document.createElement("div");
        card.className = "cx-plugin-card";
        card.setAttribute("data-skill-name", sk.name);

        const copy = document.createElement("div");
        copy.className = "cx-plugin-copy";
        copy.innerHTML =
          '<div class="cx-plugin-name-row">' +
          '<span class="cx-plugin-name">' +
          escapeHTML(sk.displayName || sk.name) +
          "</span>" +
          (sk.scope ? '<span class="cx-plugin-badge">' + escapeHTML(sk.scope) + "</span>" : "") +
          "</div>" +
          '<p class="cx-plugin-desc">' +
          escapeHTML(sk.description || sk.path || "") +
          "</p>";
        card.appendChild(copy);

        const acts = document.createElement("div");
        acts.className = "cx-plugin-card-actions";
        const useBtn = document.createElement("button");
        useBtn.type = "button";
        useBtn.className = "cx-secondary-btn cx-small-btn";
        useBtn.textContent = isEn ? "Use" : "使用";
        useBtn.addEventListener("click", () => insertWorkspacePrompt(source, sk.defaultPrompt, sk));
        const sw = document.createElement("button");
        sw.type = "button";
        sw.className = "mgy-pt-switch" + (sk.enabled ? " is-on" : "");
        sw.setAttribute("role", "switch");
        sw.setAttribute("aria-checked", sk.enabled ? "true" : "false");
        sw.setAttribute("aria-label", sk.displayName || sk.name);
        sw.addEventListener("click", () => {
          toggleExtensionItem("skill", { name: sk.name, path: sk.path, enabled: !sk.enabled }, sw, source);
        });
        acts.appendChild(useBtn);
        acts.appendChild(sw);
        card.appendChild(acts);
        grid.appendChild(card);
      });
      box.appendChild(grid);
      return;
    }

    // MCP Tab
    const headRow = document.createElement("div");
    headRow.className = "cx-plugins-section-head";
    headRow.innerHTML =
      '<h2 class="cx-plugins-section-title">' +
      escapeHTML(isEn ? "Connected MCP Servers" : "已配置的 MCP 服务器") +
      "</h2>";
    const reloadBtn = document.createElement("button");
    reloadBtn.type = "button";
    reloadBtn.className = "cx-secondary-btn cx-small-btn";
    reloadBtn.textContent = isEn ? "Reload MCP" : "重载 MCP";
    reloadBtn.addEventListener("click", async () => {
      reloadBtn.disabled = true;
      try {
        if (!currentWorkspaceList(source)) return;
        const targetNode = source.node;
        await apiFetch(withNodeQuery("/gateway/codex/plugins/mcp-reload", targetNode), {
          method: "POST",
          body: "{}",
        });
        if (!currentWorkspaceList(source)) return;
        showToast(isEn ? "MCP servers reloaded" : "已重载 MCP 服务器", false);
        await loadPluginsHub(true);
      } catch (err) {
        if (!currentWorkspaceList(source)) return;
        showToast((isEn ? "MCP reload failed: " : "重载 MCP 失败：") + err.message, true);
      } finally {
        reloadBtn.disabled = false;
      }
    });
    headRow.appendChild(reloadBtn);
    box.appendChild(headRow);

    const filteredMcp = allMcp.filter((m) => matchesQuery(m.name, m.status, m.transport, m.pluginId));
    if (filteredMcp.length === 0) {
      const empty = document.createElement("div");
      empty.className = "cx-subview-empty";
      empty.textContent = q
        ? isEn
          ? "No matching MCP servers"
          : "没有匹配的 MCP 服务器"
        : isEn
        ? "No MCP servers configured"
        : "暂未配置 MCP 服务器";
      box.appendChild(empty);
      return;
    }

    const grid = document.createElement("div");
    grid.className = "cx-plugins-grid";
    filteredMcp.forEach((srv) => {
      const card = document.createElement("div");
      card.className = "cx-plugin-card";
      const stLower = String(srv.status || "").toLowerCase();
      const dotCls =
        !srv.enabled || stLower === "disabled"
          ? "cx-dot-muted"
          : stLower.includes("err") || stLower.includes("fail")
          ? "cx-dot-warning"
          : "cx-dot-positive";
      const copy = document.createElement("div");
      copy.className = "cx-plugin-copy";
      copy.innerHTML =
        '<div class="cx-plugin-name-row">' +
        '<span class="cx-dot ' +
        dotCls +
        '"></span>' +
        '<span class="cx-plugin-name">' +
        escapeHTML(srv.name) +
        "</span>" +
        (srv.transport ? '<span class="cx-plugin-badge">' + escapeHTML(srv.transport) + "</span>" : "") +
        "</div>" +
        '<p class="cx-plugin-desc">' +
        escapeHTML(
          (srv.status || (srv.enabled ? (isEn ? "Enabled" : "已启用") : isEn ? "Disabled" : "已停用")) +
            (Number(srv.toolCount || 0) > 0
              ? isEn
                ? ` · ${srv.toolCount} tools`
                : ` · ${srv.toolCount} 个工具`
              : "")
        ) +
        "</p>";
      card.appendChild(copy);

      const acts = document.createElement("div");
      acts.className = "cx-plugin-card-actions";
      const sw = document.createElement("button");
      sw.type = "button";
      sw.className = "mgy-pt-switch" + (srv.enabled ? " is-on" : "");
      sw.setAttribute("role", "switch");
      sw.setAttribute("aria-checked", srv.enabled ? "true" : "false");
      sw.setAttribute("aria-label", srv.name);
      sw.addEventListener("click", () => {
        toggleExtensionItem("mcp", { name: srv.name, enabled: !srv.enabled }, sw, source);
      });
      acts.appendChild(sw);
      card.appendChild(acts);
      grid.appendChild(card);
    });
    box.appendChild(grid);
  }

  let automationsPluginsEventsBound = false;
  function bindAutomationsAndPluginsEvents() {
    if (automationsPluginsEventsBound) return;
    automationsPluginsEventsBound = true;
    const navAuto = $("cx-nav-automations-btn");
    if (navAuto) {
      navAuto.addEventListener("click", () => setWorkspaceView("automations"));
    }
    const navPlug = $("cx-nav-plugins-btn");
    if (navPlug) {
      navPlug.addEventListener("click", () => setWorkspaceView("plugins"));
    }
    const autoRef = $("cx-automations-refresh-btn");
    if (autoRef) autoRef.addEventListener("click", () => loadAutomations(true));
    const autoNew = $("cx-automations-create-btn");
    if (autoNew) autoNew.addEventListener("click", () => openAutomationModal(null));
    const closeAutoBtn = $("cx-close-automation-modal-btn");
    if (closeAutoBtn) closeAutoBtn.addEventListener("click", closeAutomationModal);
    const cancelAutoBtn = $("cx-cancel-automation-btn");
    if (cancelAutoBtn) cancelAutoBtn.addEventListener("click", closeAutomationModal);
    const autoModal = $("cx-automation-modal");
    if (autoModal) {
      autoModal.addEventListener("click", (e) => {
        if (e.target === autoModal) closeAutomationModal();
      });
    }
    const autoForm = $("cx-automation-form");
    if (autoForm) autoForm.addEventListener("submit", submitAutomationForm);
    const wdRow = $("cx-auto-weekdays-row");
    if (wdRow) {
      wdRow.addEventListener("click", (e) => {
        const chip = findClosestNode(e.target, (n) => n && n.classList && n.classList.contains("cx-weekday-chip"));
        if (!chip) return;
        chip.classList.toggle("is-selected");
      });
    }

    const plugTabs = $("cx-plugins-tabs");
    if (plugTabs) {
      plugTabs.addEventListener("click", (e) => {
        const btn = findClosestNode(e.target, (n) => n && n.getAttribute && n.getAttribute("data-plugins-tab"));
        if (!btn) return;
        state.pluginsTab = btn.getAttribute("data-plugins-tab") || "discover";
        renderPluginsView();
      });
    }
    const plugRef = $("cx-plugins-refresh-btn");
    if (plugRef) plugRef.addEventListener("click", () => loadPluginsHub(true));
    const plugSearch = $("cx-plugins-search-input");
    if (plugSearch) {
      plugSearch.addEventListener("input", () => {
        state.pluginsQuery = plugSearch.value || "";
        renderPluginsView();
      });
    }
    const closePlugDetail = $("cx-close-plugin-detail-btn");
    if (closePlugDetail) closePlugDetail.addEventListener("click", closePluginDetailModal);
    const plugModal = $("cx-plugin-detail-modal");
    if (plugModal) {
      plugModal.addEventListener("click", (e) => {
        if (e.target === plugModal) closePluginDetailModal();
      });
    }
  }

  // Enforce initial disabled readiness state immediately on script load
  syncSendingStateForCurrentScope();

  document.addEventListener("DOMContentLoaded", () => {
    bindUIEvents();
    bootstrap();
  });
})();
