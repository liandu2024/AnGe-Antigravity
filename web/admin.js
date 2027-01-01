(function () {
  "use strict";

  const ENGINE_LABELS = {
    antigravity: "Antigravity",
    chatgpt: "ChatGPT · Codex",
  };

  const AG_CEILING_LABELS = {
    strict: "请求审查",
    auto: "自动",
    turbo: "极速",
  };

  const CX_CEILING_LABELS = {
    "read-only": "只读分析",
    "workspace-write": "读写工作区",
    "danger-full-access": "完全访问",
  };

  const GW_TABS = ["engines", "users", "oidc", "network", "security", "appearance", "system", "about"];
  const ADMIN_ONLY_TABS = new Set(["engines", "users", "oidc", "network"]);

  const TAB_META = {
    engines: {
      title: "接入平台",
      sub: "管理本机启用的 AI 工作台引擎、运行条件预检与默认打开入口",
    },
    users: {
      title: "用户与权限",
      sub: "管理多端成员账号、平台开通、项目访问白名单与双平台本地/执行权限上限",
    },
    oidc: {
      title: "OIDC 单点登录",
      sub: "接入一个外部标准 OIDC 提供方（支持 PKCE 与首次登录自动创建零权限账号）",
    },
    network: {
      title: "网络地址",
      sub: "配置反向代理域名与局域网私网 IP，同时用作 OIDC 回调地址与多端访问入口",
    },
    appearance: {
      title: "外观与任务",
      sub: "配置主题模式、全局圆角、已完成任务保留时间与发送快捷键（按当前账号同步）",
    },
    system: {
      title: "提醒与文件限制",
      sub: "配置浏览器实时提醒、系统通知授权与工作区文件体积上限",
    },
    security: {
      title: "我的信息",
      sub: "管理个人昵称、登录密码、OIDC 单点登录绑定与活跃会话",
    },
    about: {
      title: "关于",
      sub: "开源仓库、网关热升级、社区交流与安格生态推荐",
    },
  };

  const DISMISS_TIME_OPTIONS = [
    { value: "0", label: "立即移出" },
    { value: "5", label: "5 分钟" },
    { value: "15", label: "15 分钟" },
    { value: "30", label: "30 分钟（默认）" },
    { value: "60", label: "1 小时" },
    { value: "120", label: "2 小时" },
    { value: "360", label: "6 小时" },
    { value: "1440", label: "24 小时" },
    { value: "-1", label: "永不自动移出" },
  ];

  const UPLOAD_LIMIT_VALUES = [20, 50, 100, 200, 500, 1024, 2048, 0];
  const PREVIEW_LIMIT_VALUES = [10, 20, 32, 50, 64, 100, 200, 0];
  const DOWNLOAD_LIMIT_VALUES = [20, 32, 50, 64, 200, 500, 1024, 2048, 0];

  const state = {
    authenticated: false,
    isAdmin: false,
    currentUser: null,
    currentSessionID: "",
    effectiveDefaultEngine: "antigravity",
    oidcEnabledGlobal: false,
    oidcDisplayNameGlobal: "OIDC",
    activeTab: "engines",
    version: "",
    port: 58900,
    gatewayName: "",
    preferDirect: true,
    interfaces: [],
    engines: {
      antigravityEnabled: true,
      chatgptEnabled: false,
      defaultEngine: "antigravity",
      effectiveDefaultEngine: "antigravity",
      codexBinPath: "",
    },
    preflight: {
      antigravity: null,
      chatgpt: null,
    },
    blockReasons: {
      antigravity: "",
      chatgpt: "",
    },
    users: [],
    usersLoaded: false,
    userFilter: "all",
    allowedProjectRoots: [],
    assignableProjects: [],
    assignableProjectsLoaded: false,
    drawerUser: null,
    drawerSelectedKeys: new Set(),
    drawerProjectMode: "none",
    drawerAGCeiling: "strict",
    drawerCXCeiling: "read-only",
    oidcConfig: null,
    oidcCallbackURL: "",
    oidcLoaded: false,
    oidcSecretRevealed: false,
    oidcSecretDirty: false,
    mySessions: [],
    fileLimits: {
      maxUploadMB: 0,
      maxPreviewMB: 0,
      maxDownloadMB: 0,
      loaded: false,
    },
    about: {
      loading: false,
      loaded: false,
      applying: false,
      confirmApply: false,
      allowMajor: false,
      upgradedTo: "",
      error: "",
      data: null,
      pollTimer: null,
    },
  };

  const confirmModalState = {
    mode: "takeover",
    targetID: "",
    targetLabel: "",
    inFlight: false,
  };

  const TAKEOVER_MODAL_TITLE = "一键接管桌面 ChatGPT.app";
  const TAKEOVER_MODAL_DESC =
    "将优雅退出并重新打开本机 ChatGPT.app 以接入共享守护服务。请先确认桌面端当前没有正在生成或等待审批的任务。";

  let dismissSelectCtrl = null;
  let uploadLimitSelectCtrl = null;
  let previewLimitSelectCtrl = null;
  let downloadLimitSelectCtrl = null;
  let radiusSaveTimer = null;

  function getSearchParam(key) {
    try {
      return new URLSearchParams(window.location.search || "").get(key) || "";
    } catch (_) {
      return "";
    }
  }

  const isEmbedMode = getSearchParam("embed") === "1";
  const isUnifiedEmbedMode = getSearchParam("unified") === "1";

  function $(id) {
    return document.getElementById(id);
  }

  function escHtml(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function postToParentWorkbench(payload) {
    if (!isEmbedMode || typeof window === "undefined" || !window.parent || window.parent === window) return;
    try {
      window.parent.postMessage(payload, window.location.origin);
    } catch (_) {}
  }

  function requestEmbedClose() {
    postToParentWorkbench({ type: "mgy:admin-close" });
  }

  function notifyParentMeta() {
    postToParentWorkbench({
      type: "mgy:admin-meta",
      port: state.port,
      version: state.version,
      authenticated: state.authenticated,
      isAdmin: state.isAdmin,
    });
  }

  function buildParentEnginesPayload() {
    const enabledEngines = [];
    if (state.engines.antigravityEnabled) enabledEngines.push("antigravity");
    if (state.engines.chatgptEnabled) enabledEngines.push("chatgpt");
    const agPf = state.preflight.antigravity || {};
    const cxPf = state.preflight.chatgpt || {};
    return {
      enabledEngines,
      defaultEngine: resolveEffectiveDefaultEngine(state.engines),
      antigravity: {
        enabled: !!state.engines.antigravityEnabled,
        healthy: agPf.state === "ready" || agPf.state === "installed_idle",
      },
      chatgpt: {
        enabled: !!state.engines.chatgptEnabled,
        healthy:
          cxPf.state === "ready" ||
          cxPf.takeoverState === "attached" ||
          cxPf.takeoverState === "unattached_stdio",
        takeoverState: cxPf.takeoverState || (cxPf.state === "ready" ? "attached" : "app_closed"),
        version: cxPf.version || "",
      },
    };
  }

  function notifyParentUpdated(kind, payload) {
    postToParentWorkbench({ type: "mgy:admin-updated", kind, payload });
  }

  function showToast(msg, isError) {
    const errFlag = isError === true || isError === "error";
    if (window.AgyToast && typeof window.AgyToast.show === "function") {
      return window.AgyToast.show($("toast-container"), msg, errFlag, {
        baseClass: "toast",
        successClass: "toast-success",
        errorClass: "toast-error",
        leavingClass: "is-leaving",
      });
    }
    return null;
  }

  function topLocation() {
    return (window.top || window.parent || window).location;
  }

  function redirectToAuth(signedOut = false) {
    const loc = topLocation();
    if (signedOut) {
      try { window.localStorage.setItem("agy_account_changed_v2", String(Date.now())); } catch (_) {}
      loc.replace("/auth");
      return;
    }
    const next = (loc.pathname || "/") + (loc.search || "") + (loc.hash || "");
    loc.replace("/auth?next=" + encodeURIComponent(next));
  }

  function consumeOIDCBindingResult() {
    const error = getSearchParam("oidc_error");
    if (!error && getSearchParam("oidc_bound") !== "1") return false;
    const u = new URL(window.location.href);
    u.searchParams.delete("oidc_error");
    u.searchParams.delete("oidc_bound");
    u.hash = "security";
    window.history.replaceState({}, "", u.toString());
    if (!error && state.currentUser?.oidc_bound) {
      showToast("已绑定 " + (state.oidcDisplayNameGlobal || "OIDC") + " 账号");
    } else if (error === "oidc_already_bound") showToast("该 OIDC 身份已绑定至其他账号", true);
    else showToast("绑定 OIDC 账号失败，请重试或联系管理员", true);
    return true;
  }

  async function apiRequest(url, options) {
    const opts = Object.assign({ method: "GET", credentials: "same-origin", headers: {} }, options || {});
    if (opts.body && typeof opts.body !== "string") {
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
      const err = new Error(data.message || data.error || data.reason || "请求失败 (" + resp.status + ")");
      err.status = resp.status;
      err.code = data.code || "";
      err.data = data;
      throw err;
    }
    return data;
  }

  async function writeClipboardRaw(text) {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return;
    }
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }

  function syncPasswordFieldControls(inputId) {
    const input = $(inputId);
    if (!input) return;
    const isRevealed = input.type === "text";
    const hasValue = (input.value || "").length > 0;
    const toggleBtn = document.querySelector('[data-toggle-pwd="' + inputId + '"]');
    if (toggleBtn) {
      toggleBtn.setAttribute("aria-pressed", String(isRevealed));
      const openIcon = toggleBtn.querySelector(".eye-open-icon");
      const offIcon = toggleBtn.querySelector(".eye-off-icon");
      if (openIcon && offIcon) {
        openIcon.classList.toggle("hidden", isRevealed);
        offIcon.classList.toggle("hidden", !isRevealed);
      }
    }
    const copyBtn = document.querySelector('[data-copy-pwd="' + inputId + '"]');
    if (copyBtn) copyBtn.classList.toggle("hidden", !hasValue);
  }

  function resetPasswordFieldControls(ids) {
    ids.forEach((id) => {
      const input = $(id);
      if (input) {
        input.type = "password";
        syncPasswordFieldControls(id);
      }
    });
  }

  function generateStrongPassword() {
    const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%&*";
    const arr = new Uint32Array(14);
    if (window.crypto && typeof window.crypto.getRandomValues === "function") {
      window.crypto.getRandomValues(arr);
    } else {
      for (let i = 0; i < arr.length; i++) arr[i] = Math.floor(Math.random() * chars.length);
    }
    let out = "";
    for (let i = 0; i < arr.length; i++) out += chars[arr[i] % chars.length];
    return out;
  }

  function isPrivateOrLoopbackHost(hostname) {
    const h = (hostname || "").toLowerCase().replace(/^\[|\]$/g, "");
    if (!h || h === "localhost" || h.endsWith(".localhost") || h.endsWith(".local") || h.endsWith(".ts.net")) return true;
    if (h === "::1" || h.startsWith("127.")) return true;
    if (h.startsWith("10.") || h.startsWith("192.168.")) return true;
    if (/^172\.(1[6-9]|2\d|3[0-1])\./.test(h)) return true;
    if (/^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\./.test(h)) return true;
    return false;
  }

  function browserPublicOrigin() {
    if (!window.location || !window.location.hostname) return "";
    if (isPrivateOrLoopbackHost(window.location.hostname)) return "";
    return window.location.origin;
  }

  function formatRelativeTime(isoStr) {
    if (!isoStr) return "刚刚活跃";
    const t = Date.parse(isoStr);
    if (Number.isNaN(t)) return "未知";
    const sec = Math.max(0, Math.floor((Date.now() - t) / 1000));
    if (sec < 60) return "刚刚活跃";
    if (sec < 3600) return Math.floor(sec / 60) + " 分钟前";
    if (sec < 86400) return Math.floor(sec / 3600) + " 小时前";
    return Math.floor(sec / 86400) + " 天前";
  }

  // ---- Role Visibility & Tab Navigation ----
  function applyRoleVisibility() {
    document.querySelectorAll('[data-admin-only="1"]').forEach((el) => {
      if (!el.hasAttribute("data-gw-panel")) {
        el.classList.toggle("hidden", !state.isAdmin);
      }
    });
    if ($("admin-brand-title")) {
      $("admin-brand-title").textContent = state.isAdmin ? "网关与个人设置" : "个人设置";
    }
    if ($("system-nav-label")) {
      $("system-nav-label").textContent = state.isAdmin ? "提醒与文件限制" : "提醒偏好";
    }
    if ($("mobile-system-pill")) {
      $("mobile-system-pill").textContent = state.isAdmin ? "提醒与限制" : "提醒偏好";
    }
    const pill = $("topbar-user-pill");
    if (pill && state.currentUser) {
      pill.textContent = (state.currentUser.display_name || state.currentUser.username) + (state.isAdmin ? " · 管理员" : "");
      pill.classList.remove("hidden");
    }
    if (state.currentUser) {
      const u = state.currentUser;
      const name = String(u.display_name || u.username || "").trim() || "U";
      const sub = String(u.email || u.oidc_email || ("@" + u.username)).trim();
      if ($("sidebar-acct-avatar")) $("sidebar-acct-avatar").textContent = name.slice(0, 1).toUpperCase() || "U";
      if ($("sidebar-acct-name")) $("sidebar-acct-name").textContent = name;
      if ($("sidebar-acct-email")) $("sidebar-acct-email").textContent = sub;
    }
  }

  function normalizeTabName(raw) {
    const s = String(raw || "").trim().toLowerCase().replace(/^#/, "");
    let mapped = s;
    if (s === "common" || s === "general") mapped = "engines";
    else if (s === "notif" || s === "notifications") mapped = "system";
    else if (s === "password" || s === "account" || s === "profile" || s === "me") mapped = "security";
    else if (s === "sso") mapped = "oidc";
    if (!GW_TABS.includes(mapped)) mapped = state.isAdmin ? "engines" : "security";
    if (!state.isAdmin && ADMIN_ONLY_TABS.has(mapped)) return "security";
    return mapped;
  }

  function updateNavIndicator() {
    const wrap = $("admin-nav-wrap");
    const ind = $("admin-nav-indicator");
    if (!wrap || !ind) return;
    const activeBtn = wrap.querySelector('.mgy-sc-nav-btn[data-gw-tab="' + state.activeTab + '"]:not(.hidden)');
    if (!activeBtn) {
      ind.classList.remove("is-ready");
      wrap.classList.remove("has-indicator");
      return;
    }
    const y = Number(activeBtn.offsetTop) || 0;
    const h = Number(activeBtn.offsetHeight) || 34;
    ind.style.setProperty("--y", y + "px");
    ind.style.setProperty("--h", h + "px");
    ind.classList.add("is-ready");
    wrap.classList.add("has-indicator");
  }

  function syncActivePanelVisibility() {
    const tab = state.activeTab;
    const meta = TAB_META[tab] || TAB_META.security;
    if ($("admin-section-title")) {
      $("admin-section-title").textContent = tab === "system" && !state.isAdmin ? "提醒偏好" : meta.title;
    }
    if ($("admin-section-sub")) {
      if (tab === "system" && !state.isAdmin) {
        $("admin-section-sub").textContent = "配置浏览器实时提醒与系统通知授权";
      } else if (tab === "about" && !state.isAdmin) {
        $("admin-section-sub").textContent = "查看当前版本信息与开源项目仓库";
      } else {
        $("admin-section-sub").textContent = meta.sub;
      }
    }

    document.querySelectorAll("[data-gw-panel]").forEach((sec) => {
      const key = sec.getAttribute("data-gw-panel");
      const show = key === tab && (state.isAdmin || !ADMIN_ONLY_TABS.has(key));
      sec.classList.toggle("hidden", !show);
    });

    if ($("recheck-engines-btn")) $("recheck-engines-btn").classList.toggle("hidden", !(state.isAdmin && tab === "engines"));
    if ($("open-create-user-btn")) $("open-create-user-btn").classList.toggle("hidden", !(state.isAdmin && tab === "users"));
    if ($("about-check-update-btn")) $("about-check-update-btn").classList.toggle("hidden", !(state.isAdmin && tab === "about"));
    if ($("security-logout-btn")) $("security-logout-btn").classList.toggle("hidden", tab !== "security");

    document.querySelectorAll("[data-gw-tab]").forEach((btn) => {
      const on = btn.getAttribute("data-gw-tab") === tab;
      btn.classList.toggle("is-active", on);
      btn.setAttribute("aria-selected", String(on));
      if (on && btn.classList.contains("mgy-sc-mobile-pill")) {
        const pillsWrap = $("admin-mobile-pills");
        if (pillsWrap) pillsWrap.scrollLeft = Math.max(0, (Number(btn.offsetLeft) || 0) - 24);
      }
    });

    if (typeof requestAnimationFrame === "function") requestAnimationFrame(updateNavIndicator);
    else updateNavIndicator();
  }

  function setActiveGatewayTab(tabName, opts) {
    const next = normalizeTabName(tabName);
    const changed = state.activeTab !== next;
    state.activeTab = next;
    syncActivePanelVisibility();

    const scrollBody = $("admin-scroll-body");
    if (scrollBody && changed) scrollBody.scrollTop = 0;

    if (next === "appearance") {
      syncAppearanceCardUI();
    } else if (next === "system") {
      syncSystemTabUI();
      if (state.isAdmin && !state.fileLimits.loaded) loadFileLimits();
    } else if (next === "security") {
      renderPersonalSecurityTab();
      loadMySessions();
    } else if (next === "users" && state.isAdmin) {
      if (!state.usersLoaded) loadUsersData();
      if (!state.assignableProjectsLoaded) loadAssignableProjects();
    } else if (next === "oidc" && state.isAdmin) {
      if (!state.oidcLoaded) loadOIDCConfig();
    } else if (next === "about") {
      renderAboutTab();
      if (state.isAdmin && !state.about.loaded && !state.about.loading) fetchAboutUpdateStatus(false);
    }

    if (!opts || opts.updateHash !== false) {
      try {
        const u = new URL(window.location.href);
        u.hash = "#" + next;
        window.history.replaceState({}, "", u.toString());
      } catch (_) {}
    }
  }

  // ---- Engines & Network (Admin) ----
  function resolveEffectiveDefaultEngine(eng) {
    const ag = !!eng.antigravityEnabled;
    const cx = !!eng.chatgptEnabled;
    if (ag && !cx) return "antigravity";
    if (!ag && cx) return "chatgpt";
    if (eng.effectiveDefaultEngine === "chatgpt" || eng.defaultEngine === "chatgpt") return cx ? "chatgpt" : "antigravity";
    return "antigravity";
  }

  function updateBackWorkbenchLink() {
    const link = $("back-workbench-link");
    if (!link) return;
    if (state.currentUser && !state.currentUser.has_any_access && !state.isAdmin) {
      link.setAttribute("href", "/auth");
      return;
    }
    const target = state.effectiveDefaultEngine === "chatgpt" ? "/chatgpt" : "/desktop";
    link.setAttribute("href", target);
  }

  function applyEnginesSnapshot(enginesObj, preflightObj) {
    if (enginesObj && typeof enginesObj === "object") {
      state.engines.antigravityEnabled = !!enginesObj.antigravityEnabled;
      state.engines.chatgptEnabled = !!enginesObj.chatgptEnabled;
      state.engines.defaultEngine = enginesObj.defaultEngine || "antigravity";
      state.engines.codexBinPath = enginesObj.codexBinPath || "";
      state.engines.effectiveDefaultEngine = enginesObj.effectiveDefaultEngine || resolveEffectiveDefaultEngine(state.engines);
      if (state.isAdmin) state.effectiveDefaultEngine = state.engines.effectiveDefaultEngine;
    }
    if (preflightObj && typeof preflightObj === "object") {
      if (preflightObj.antigravity) state.preflight.antigravity = preflightObj.antigravity;
      if (preflightObj.chatgpt) state.preflight.chatgpt = preflightObj.chatgpt;
    }
    renderEnginesCard();
    updateBackWorkbenchLink();
  }

  function dotClassForPreflight(engineId, pf) {
    if (!pf || !pf.state) return "dot dot-muted";
    if (engineId === "antigravity") {
      if (pf.state === "ready" || pf.state === "installed_idle") return "dot dot-positive";
      if (pf.state === "unavailable") return state.blockReasons.antigravity ? "dot dot-error" : "dot dot-muted";
      return "dot dot-muted";
    }
    if (pf.state === "ready") return "dot dot-positive";
    if (pf.state === "needs_takeover") return "dot dot-warning";
    if (pf.state === "unavailable") return state.blockReasons.chatgpt ? "dot dot-error" : "dot dot-muted";
    return "dot dot-muted";
  }

  function summaryForPreflight(engineId, pf) {
    if (pf && pf.summary) return pf.summary;
    if (!pf) return "尚未完成检测";
    if (pf.state === "ready") return engineId === "chatgpt" ? "运行条件就绪 · 桌面已实时接管" : "运行条件就绪";
    if (pf.state === "installed_idle") return "已安装 · 将在访问时按需唤醒";
    if (pf.state === "needs_takeover") return "已登录 · 桌面端需切换一次开启实时接管";
    return "运行条件未就绪";
  }

  function renderEnginesCard() {
    const agPf = state.preflight.antigravity;
    const cxPf = state.preflight.chatgpt;
    if ($("ag-preflight-dot")) $("ag-preflight-dot").className = dotClassForPreflight("antigravity", agPf);
    if ($("ag-preflight-text")) $("ag-preflight-text").textContent = summaryForPreflight("antigravity", agPf);
    if ($("toggle-engine-antigravity")) $("toggle-engine-antigravity").setAttribute("aria-checked", String(!!state.engines.antigravityEnabled));
    if ($("cx-preflight-dot")) $("cx-preflight-dot").className = dotClassForPreflight("chatgpt", cxPf);
    if ($("cx-preflight-text")) $("cx-preflight-text").textContent = summaryForPreflight("chatgpt", cxPf);
    if ($("toggle-engine-chatgpt")) $("toggle-engine-chatgpt").setAttribute("aria-checked", String(!!state.engines.chatgptEnabled));

    if ($("switch-sole-antigravity-btn")) {
      const showSoleAg = !state.engines.antigravityEnabled && !!state.engines.chatgptEnabled && !!(cxPf && cxPf.canEnable === false) && !(agPf && agPf.canEnable === false);
      $("switch-sole-antigravity-btn").classList.toggle("hidden", !showSoleAg);
    }
    if ($("switch-sole-chatgpt-btn")) {
      const showSoleCx = !state.engines.chatgptEnabled && !!state.engines.antigravityEnabled && !!(agPf && agPf.canEnable === false) && !(cxPf && cxPf.canEnable === false);
      $("switch-sole-chatgpt-btn").classList.toggle("hidden", !showSoleCx);
    }
    if ($("chatgpt-takeover-btn")) {
      $("chatgpt-takeover-btn").classList.toggle("hidden", !(cxPf && cxPf.takeoverState === "unattached_stdio"));
    }

    const bothEnabled = !!state.engines.antigravityEnabled && !!state.engines.chatgptEnabled;
    const seg = $("default-engine-seg");
    const locked = $("default-engine-locked");
    const eff = resolveEffectiveDefaultEngine(state.engines);
    if (seg && locked) {
      if (bothEnabled) {
        seg.classList.remove("hidden");
        locked.classList.add("hidden");
        seg.querySelectorAll("[data-default-engine]").forEach((btn) => {
          btn.classList.toggle("active", btn.getAttribute("data-default-engine") === eff);
        });
      } else {
        seg.classList.add("hidden");
        locked.classList.remove("hidden");
        if ($("default-engine-locked-text")) $("default-engine-locked-text").textContent = ENGINE_LABELS[eff] || "Antigravity";
      }
    }
  }

  function buildConfigPostBody(patch) {
    if (patch && typeof patch === "object") {
      const diff = {};
      Object.keys(patch).forEach((key) => {
        if (patch[key] !== undefined) diff[key] = patch[key];
      });
      return diff;
    }
    return {
      public_url: (($("wan-input") && $("wan-input").value) || "").trim(),
      lan_host: (($("lan-input") && $("lan-input").value) || "").trim(),
      prefer_public_direct: !!state.preferDirect,
    };
  }

  async function handleEngineToggleClick(engineId, opts) {
    const isAg = engineId === "antigravity";
    const switchSole = !!(opts && opts.switchSole);
    const curEnabled = isAg ? !!state.engines.antigravityEnabled : !!state.engines.chatgptEnabled;
    const otherEnabled = isAg ? !!state.engines.chatgptEnabled : !!state.engines.antigravityEnabled;
    const nextEnabled = switchSole ? true : !curEnabled;
    if (!nextEnabled && !otherEnabled) {
      showToast("至少需保留一个启用中的平台", true);
      return;
    }
    const toggleBtn = $(isAg ? "toggle-engine-antigravity" : "toggle-engine-chatgpt");
    if (toggleBtn) toggleBtn.disabled = true;
    try {
      if (nextEnabled) {
        const pfResp = await apiRequest("/api/v1/admin/engines/preflight?engine=" + encodeURIComponent(engineId));
        if (pfResp && pfResp.preflight) {
          if (pfResp.preflight.antigravity) state.preflight.antigravity = pfResp.preflight.antigravity;
          if (pfResp.preflight.chatgpt) state.preflight.chatgpt = pfResp.preflight.chatgpt;
        }
        const res = (pfResp && pfResp.result) || (pfResp && pfResp.preflight && pfResp.preflight[engineId]);
        if (!res || res.canEnable === false) {
          const reason = (res && res.summary) || "运行条件未满足，暂时无法启用该平台";
          state.blockReasons[engineId] = reason;
          renderEnginesCard();
          showToast(reason, true);
          return;
        }
      }
      state.blockReasons[engineId] = "";
      const bodyPayload = switchSole
        ? buildConfigPostBody({ antigravityEnabled: isAg, chatgptEnabled: !isAg, defaultEngine: isAg ? "antigravity" : "chatgpt" })
        : buildConfigPostBody({ [isAg ? "antigravityEnabled" : "chatgptEnabled"]: nextEnabled });
      const saved = await apiRequest("/api/v1/admin/config", { method: "POST", body: bodyPayload });
      applyEnginesSnapshot(saved && saved.engines, saved && saved.preflight);
      notifyParentUpdated("engines", buildParentEnginesPayload());
      showToast((ENGINE_LABELS[engineId] || engineId) + (nextEnabled ? " 已启用" : " 已停用"));
    } catch (err) {
      if (err.status === 401) { redirectToAuth(); return; }
      showToast(err.message, true);
    } finally {
      if (toggleBtn) toggleBtn.disabled = false;
    }
  }

  async function handleDefaultEngineChange(nextDefault) {
    if (nextDefault !== "antigravity" && nextDefault !== "chatgpt") return;
    try {
      const saved = await apiRequest("/api/v1/admin/config", {
        method: "POST",
        body: buildConfigPostBody({ defaultEngine: nextDefault }),
      });
      applyEnginesSnapshot(saved.engines, saved.preflight);
      notifyParentUpdated("engines", buildParentEnginesPayload());
      showToast("默认打开平台已切换为 " + ENGINE_LABELS[nextDefault]);
    } catch (err) {
      if (err.status === 401) { redirectToAuth(); return; }
      showToast(err.message, true);
    }
  }

  async function handleRecheckPreflight() {
    const btn = $("recheck-engines-btn");
    const icon = $("recheck-engines-icon");
    if (btn) btn.disabled = true;
    if (icon) icon.classList.add("spin-anim");
    try {
      const data = await apiRequest("/api/v1/admin/engines/preflight");
      state.blockReasons.antigravity = "";
      state.blockReasons.chatgpt = "";
      applyEnginesSnapshot(data.engines || state.engines, data.preflight);
      showToast("已完成本机运行条件检测");
    } catch (err) {
      showToast(err.message, true);
    } finally {
      if (btn) btn.disabled = false;
      if (icon) icon.classList.remove("spin-anim");
    }
  }

  function highlightActiveLanChip(currentLanValue) {
    const val = (currentLanValue || "").trim();
    document.querySelectorAll(".lan-chip").forEach((chip) => {
      chip.classList.toggle("active", (chip.getAttribute("data-ip") || "") === val);
    });
  }

  function renderInterfaces(interfaces) {
    const container = $("interface-chips");
    if (!container) return;
    container.textContent = "";
    if (!Array.isArray(interfaces) || interfaces.length === 0) {
      const empty = document.createElement("span");
      empty.className = "tabular-meta";
      empty.textContent = "未探测到私网网卡，可手动输入 IP";
      container.appendChild(empty);
      return;
    }
    const currentLan = (($("lan-input") && $("lan-input").value) || "").trim();
    interfaces.forEach((iface) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "lan-chip" + (iface.ip === currentLan ? " active" : "");
      btn.setAttribute("data-ip", iface.ip);
      btn.textContent = iface.ip + (iface.name ? " · " + iface.name : "");
      btn.addEventListener("click", () => {
        if ($("lan-input")) $("lan-input").value = iface.ip;
        highlightActiveLanChip(iface.ip);
      });
      container.appendChild(btn);
    });
  }

  async function loadAdminConfigData() {
    const cfg = await apiRequest("/api/v1/admin/config");
    state.port = cfg.port || state.port;
    state.version = cfg.version || state.version;
    state.gatewayName = cfg.gateway_name || state.gatewayName;
    state.interfaces = cfg.interfaces || [];
    state.preferDirect = cfg.prefer_public_direct !== false;
    if ($("status-badge-text")) $("status-badge-text").textContent = "在线 · " + state.port;
    notifyParentMeta();

    let effectivePublicURL = cfg.public_url || "";
    if (!effectivePublicURL) effectivePublicURL = browserPublicOrigin() || cfg.detected_public_url || "";
    if ($("wan-input")) $("wan-input").value = effectivePublicURL;
    if ($("lan-input")) $("lan-input").value = cfg.lan_host || "";
    renderInterfaces(state.interfaces);
    applyEnginesSnapshot(cfg.engines, cfg.preflight);
  }

  // ---- Users & RBAC Management (Admin) ----
  async function loadUsersData() {
    try {
      const data = await apiRequest("/api/v1/admin/users");
      state.users = Array.isArray(data.users) ? data.users : [];
      state.allowedProjectRoots = Array.isArray(data.allowed_project_roots) ? data.allowed_project_roots : [];
      state.usersLoaded = true;
      renderProjectRoots();
      renderUsersTab();
    } catch (err) {
      if (err.status === 401) { redirectToAuth(); return; }
      showToast(err.message, true);
    }
  }

  async function loadAssignableProjects() {
    try {
      const data = await apiRequest("/api/v1/admin/projects/assignable");
      state.assignableProjects = Array.isArray(data.projects) ? data.projects : [];
      state.assignableProjectsLoaded = true;
      if (state.drawerUser) renderDrawerProjectPicker();
    } catch (_) {}
  }

  function renderProjectRoots() {
    const box = $("project-roots-chips");
    if (!box) return;
    box.textContent = "";
    if (!state.allowedProjectRoots.length) {
      const hint = document.createElement("span");
      hint.className = "mgy-sc-desc";
      hint.textContent = "尚未配置根目录（指定项目模式的成员将无法新建或克隆项目）";
      box.appendChild(hint);
      return;
    }
    state.allowedProjectRoots.forEach((rootPath) => {
      const chip = document.createElement("span");
      chip.className = "root-chip";
      const lbl = document.createElement("span");
      lbl.textContent = rootPath;
      const rmBtn = document.createElement("button");
      rmBtn.type = "button";
      rmBtn.className = "root-chip-remove";
      rmBtn.setAttribute("aria-label", "移除根目录 " + rootPath);
      rmBtn.textContent = "×";
      rmBtn.addEventListener("click", () => {
        const next = state.allowedProjectRoots.filter((p) => p !== rootPath);
        saveProjectRoots(next);
      });
      chip.append(lbl, rmBtn);
      box.appendChild(chip);
    });
  }

  async function saveProjectRoots(nextRoots) {
    try {
      const res = await apiRequest("/api/v1/admin/project-roots", {
        method: "PUT",
        body: { allowed_project_roots: nextRoots },
      });
      state.allowedProjectRoots = Array.isArray(res.allowed_project_roots) ? res.allowed_project_roots : [];
      renderProjectRoots();
      showToast("允许新建项目根目录已保存");
    } catch (err) {
      showToast(err.message, true);
    }
  }

  function isPendingUser(u) {
    return u && u.role !== "admin" && u.enabled && !u.has_any_access;
  }

  function renderUsersTab() {
    const listEl = $("users-list");
    if (!listEl) return;

    const allCount = state.users.length;
    const pendingCount = state.users.filter(isPendingUser).length;
    const disabledCount = state.users.filter((u) => !u.enabled).length;

    if ($("users-count-all")) $("users-count-all").textContent = String(allCount);
    if ($("users-count-pending")) $("users-count-pending").textContent = String(pendingCount);
    if ($("users-count-disabled")) $("users-count-disabled").textContent = String(disabledCount);

    ["users-pending-pill", "mobile-users-pending-pill"].forEach((id) => {
      const el = $(id);
      if (el) {
        el.textContent = String(pendingCount);
        el.classList.toggle("hidden", pendingCount === 0);
      }
    });

    document.querySelectorAll("[data-user-filter]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-user-filter") === state.userFilter);
    });

    const filtered = state.users.filter((u) => {
      if (state.userFilter === "pending") return isPendingUser(u);
      if (state.userFilter === "disabled") return !u.enabled;
      return true;
    });

    listEl.textContent = "";
    if (!filtered.length) {
      const empty = document.createElement("div");
      empty.className = "devices-empty";
      empty.textContent = state.userFilter === "pending" ? "暂无等待分配权限的新账号" : "暂无符合条件的用户";
      listEl.appendChild(empty);
      return;
    }

    filtered.forEach((u) => {
      const row = document.createElement("div");
      row.className = "user-row";

      const perms = u.permissions || {};
      const plats = perms.platforms || {};
      const name = u.display_name || u.username;
      const initial = name.trim().slice(0, 1).toUpperCase() || "U";

      const badges = [];
      if (u.role === "admin") badges.push('<span class="role-badge role-badge-admin">管理员</span>');
      if (!u.enabled) badges.push('<span class="role-badge role-badge-danger">已禁用</span>');
      else if (isPendingUser(u)) badges.push('<span class="role-badge role-badge-warn">待分配权限</span>');
      if (u.oidc_bound) badges.push('<span class="role-badge">OIDC</span>');

      const chips = [];
      if (u.role === "admin") {
        chips.push('<span class="policy-chip policy-chip-accent">全部平台 · 全部项目 · 无上限</span>');
      } else {
        if (plats.antigravity) {
          chips.push('<span class="policy-chip policy-chip-accent">Antigravity · ' + escHtml(AG_CEILING_LABELS[perms.antigravity_max_permission] || "请求审查") + "</span>");
        }
        if (plats.chatgpt) {
          chips.push('<span class="policy-chip policy-chip-accent">Codex · ' + escHtml(CX_CEILING_LABELS[perms.codex_max_sandbox] || "只读分析") + "</span>");
        }
        if (perms.project_mode === "all") {
          chips.push('<span class="policy-chip">全部项目</span>');
        } else if (perms.project_mode === "selected") {
          const n = Array.isArray(perms.project_keys) ? perms.project_keys.length : 0;
          chips.push('<span class="policy-chip">指定 ' + n + " 个项目</span>");
        } else {
          chips.push('<span class="policy-chip">未分配项目</span>');
        }
        if (perms.can_create_project) {
          chips.push('<span class="policy-chip">允许新建项目</span>');
        }
      }

      const subParts = ["@" + u.username];
      if (u.email) subParts.push(u.email);
      subParts.push((u.session_count || 0) + " 个活跃会话");
      if (u.last_login_at) subParts.push("最近登录 " + formatRelativeTime(u.last_login_at));

      const isSelfBuiltInAdmin = Boolean(state.currentUser && u.id === state.currentUser.id && u.role === "admin");
      row.innerHTML =
        '<div class="user-row-main">' +
        '<div class="user-avatar" aria-hidden="true">' + escHtml(initial) + "</div>" +
        '<div class="user-row-body">' +
        '<div class="user-title-line"><span class="mgy-sc-title">' + escHtml(name) + "</span>" + badges.join("") + "</div>" +
        '<div class="user-sub-line">' + escHtml(subParts.join(" · ")) + "</div>" +
        '<div class="user-policy-chips">' + chips.join("") + "</div>" +
        "</div></div>" +
        '<div class="user-row-actions">' +
        '<button type="button" class="btn btn-secondary btn-sm" data-edit-user="' + escHtml(u.id) + '">' +
        (isSelfBuiltInAdmin ? "我的信息" : (isPendingUser(u) ? "分配权限" : "编辑权限")) +
        "</button></div>";

      const editBtn = row.querySelector("[data-edit-user]");
      if (editBtn) {
        editBtn.addEventListener("click", () => {
          if (isSelfBuiltInAdmin) setActiveGatewayTab("security");
          else openUserDrawer(u);
        });
      }
      listEl.appendChild(row);
    });
  }

  function toggleCreateUserModal(open) {
    const modal = $("create-user-modal");
    if (!modal) return;
    modal.classList.toggle("hidden", !open);
    if (open) {
      if ($("create-user-form")) $("create-user-form").reset();
      resetPasswordFieldControls(["cu-password"]);
      if ($("cu-username")) $("cu-username").focus();
    }
  }

  function openUserDrawer(user) {
    state.drawerUser = user;
    const isBuiltInAdmin = user.role === "admin";
    const perms = user.permissions || {};
    const plats = perms.platforms || {};

    state.drawerProjectMode = isBuiltInAdmin ? "all" : (perms.project_mode || "none");
    state.drawerSelectedKeys = new Set(Array.isArray(perms.project_keys) ? perms.project_keys : []);
    state.drawerAGCeiling = perms.antigravity_max_permission || "strict";
    state.drawerCXCeiling = perms.codex_max_sandbox || "read-only";

    if ($("drawer-user-title")) $("drawer-user-title").textContent = user.display_name || user.username;
    if ($("drawer-user-sub")) $("drawer-user-sub").textContent = "@" + user.username + (user.email ? " · " + user.email : "");
    if ($("drawer-user-badge")) {
      $("drawer-user-badge").textContent = isBuiltInAdmin ? "内置管理员" : (user.oidc_bound ? "OIDC 成员" : "本地成员");
      $("drawer-user-badge").className = "role-badge " + (isBuiltInAdmin ? "role-badge-admin" : "");
    }

    if ($("du-display-name")) $("du-display-name").value = user.display_name || "";
    if ($("du-email")) $("du-email").value = user.email || "";
    if ($("du-enabled-row")) $("du-enabled-row").classList.toggle("hidden", isBuiltInAdmin);
    if ($("du-enabled-switch")) $("du-enabled-switch").setAttribute("aria-checked", String(!!user.enabled));

    if ($("du-rbac-block")) $("du-rbac-block").classList.toggle("hidden", isBuiltInAdmin);
    if ($("du-admin-notice")) $("du-admin-notice").classList.toggle("hidden", !isBuiltInAdmin);
    if ($("du-danger-section")) $("du-danger-section").classList.toggle("hidden", isBuiltInAdmin);

    if ($("du-plat-ag-switch")) $("du-plat-ag-switch").setAttribute("aria-checked", String(!!plats.antigravity));
    if ($("du-plat-cx-switch")) $("du-plat-cx-switch").setAttribute("aria-checked", String(!!plats.chatgpt));
    if ($("du-can-create-switch")) $("du-can-create-switch").setAttribute("aria-checked", String(!!perms.can_create_project));

    if ($("du-reset-pwd")) $("du-reset-pwd").value = "";
    resetPasswordFieldControls(["du-reset-pwd"]);
    if ($("du-unbind-oidc-btn")) $("du-unbind-oidc-btn").classList.toggle("hidden", !user.oidc_bound);
    if ($("du-project-search")) $("du-project-search").value = "";

    syncDrawerRBACUI();
    if (!state.assignableProjectsLoaded) loadAssignableProjects();
    renderDrawerProjectPicker();

    if ($("user-drawer-backdrop")) $("user-drawer-backdrop").classList.remove("hidden");
  }

  function closeUserDrawer() {
    state.drawerUser = null;
    if ($("user-drawer-backdrop")) $("user-drawer-backdrop").classList.add("hidden");
  }

  function syncDrawerRBACUI() {
    document.querySelectorAll("[data-du-proj-mode]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-du-proj-mode") === state.drawerProjectMode);
    });
    if ($("du-project-picker-wrap")) {
      $("du-project-picker-wrap").classList.toggle("hidden", state.drawerProjectMode !== "selected");
    }
    document.querySelectorAll("[data-ag-ceiling]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-ag-ceiling") === state.drawerAGCeiling);
    });
    document.querySelectorAll("[data-cx-ceiling]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-cx-ceiling") === state.drawerCXCeiling);
    });
  }

  function renderDrawerProjectPicker() {
    const container = $("du-project-list");
    if (!container) return;
    const query = (($("du-project-search") && $("du-project-search").value) || "").trim().toLowerCase();
    container.textContent = "";

    const items = state.assignableProjects.filter((it) => {
      if (!query) return true;
      return (
        String(it.name || "").toLowerCase().includes(query) ||
        String(it.path || "").toLowerCase().includes(query) ||
        String(it.node_name || "").toLowerCase().includes(query)
      );
    });

    if (!items.length) {
      const empty = document.createElement("div");
      empty.className = "devices-empty";
      empty.textContent = state.assignableProjectsLoaded ? "未找到匹配的项目" : "正在加载可分配项目…";
      container.appendChild(empty);
      return;
    }

    const byNode = new Map();
    items.forEach((it) => {
      const nk = it.node_name || it.node_id || "本机";
      if (!byNode.has(nk)) byNode.set(nk, []);
      byNode.get(nk).push(it);
    });

    byNode.forEach((groupItems, nodeLabel) => {
      const grp = document.createElement("div");
      grp.className = "project-picker-group-lbl";
      grp.textContent = nodeLabel + " (" + groupItems.length + ")";
      container.appendChild(grp);

      groupItems.forEach((it) => {
        const label = document.createElement("label");
        label.className = "project-picker-item";
        const cb = document.createElement("input");
        cb.type = "checkbox";
        cb.checked = state.drawerSelectedKeys.has(it.project_key);
        cb.addEventListener("change", () => {
          if (cb.checked) state.drawerSelectedKeys.add(it.project_key);
          else state.drawerSelectedKeys.delete(it.project_key);
        });
        const meta = document.createElement("div");
        meta.className = "project-picker-meta";
        const engTags = (Array.isArray(it.engines) ? it.engines : [])
          .map((e) => '<span class="role-badge">' + (e === "chatgpt" ? "Codex" : "AG") + "</span>")
          .join("");
        meta.innerHTML =
          '<div class="project-picker-name"><span>' + escHtml(it.name || it.path) + "</span>" + engTags + "</div>" +
          '<div class="project-picker-path">' + escHtml(it.path || it.uri || it.project_key) + "</div>";
        label.append(cb, meta);
        container.appendChild(label);
      });
    });
  }

  async function saveUserDrawer() {
    if (!state.drawerUser) return;
    const u = state.drawerUser;
    const isBuiltInAdmin = u.role === "admin";
    const btn = $("save-user-drawer-btn");
    if (btn) btn.disabled = true;

    const payload = {
      display_name: (($("du-display-name") && $("du-display-name").value) || "").trim(),
      email: (($("du-email") && $("du-email").value) || "").trim(),
    };
    if (!isBuiltInAdmin) {
      payload.enabled = $("du-enabled-switch") && $("du-enabled-switch").getAttribute("aria-checked") === "true";
      payload.permissions = {
        platforms: {
          antigravity: $("du-plat-ag-switch") && $("du-plat-ag-switch").getAttribute("aria-checked") === "true",
          chatgpt: $("du-plat-cx-switch") && $("du-plat-cx-switch").getAttribute("aria-checked") === "true",
        },
        project_mode: state.drawerProjectMode,
        project_keys: state.drawerProjectMode === "selected" ? Array.from(state.drawerSelectedKeys) : [],
        can_create_project: $("du-can-create-switch") && $("du-can-create-switch").getAttribute("aria-checked") === "true",
        antigravity_max_permission: state.drawerAGCeiling,
        codex_max_sandbox: state.drawerCXCeiling,
      };
    }

    try {
      await apiRequest("/api/v1/admin/users/" + encodeURIComponent(u.id), {
        method: "PATCH",
        body: payload,
      });
      showToast("用户权限已保存并实时生效");
      closeUserDrawer();
      await loadUsersData();
    } catch (err) {
      showToast(err.message, true);
      if (err.data?.partial_success) {
        closeUserDrawer();
        await loadUsersData();
      }
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  // ---- OIDC Config Management (Admin) ----
  function syncOIDCSecretEyeUI() {
    const input = $("oidc-client-secret");
    const revealBtn = $("oidc-reveal-secret-btn");
    const copyBtn = $("oidc-copy-secret-btn");
    if (!input || !revealBtn) return;
    const isVisible = input.type === "text";
    revealBtn.setAttribute("aria-pressed", String(isVisible));
    const openIcon = revealBtn.querySelector(".eye-open-icon");
    const offIcon = revealBtn.querySelector(".eye-off-icon");
    if (openIcon && offIcon) {
      openIcon.classList.toggle("hidden", isVisible);
      offIcon.classList.toggle("hidden", !isVisible);
    }
    if (copyBtn) {
      const canCopy = (input.value || "").length > 0;
      copyBtn.classList.toggle("hidden", !canCopy);
    }
  }

  async function loadOIDCConfig() {
    try {
      const data = await apiRequest("/api/v1/admin/oidc");
      state.oidcConfig = data.oidc || {};
      state.oidcCallbackURL = data.callback_url || "";
      state.oidcLoaded = true;
      state.oidcSecretRevealed = false;
      state.oidcSecretDirty = false;
      renderOIDCTab();
    } catch (err) {
      if (err.status === 401) { redirectToAuth(); return; }
      showToast(err.message, true);
    }
  }

  function renderOIDCTab() {
    const cfg = state.oidcConfig || {};
    if ($("oidc-enabled-switch")) $("oidc-enabled-switch").setAttribute("aria-checked", String(!!cfg.enabled));
    if ($("oidc-callback-url")) $("oidc-callback-url").value = state.oidcCallbackURL || (window.location.origin + "/api/v1/auth/oidc/callback");
    if ($("oidc-display-name")) $("oidc-display-name").value = cfg.display_name || "OIDC 单点登录";
    if ($("oidc-issuer-url")) $("oidc-issuer-url").value = cfg.issuer_url || "";
    if ($("oidc-client-id")) $("oidc-client-id").value = cfg.client_id || "";
    if ($("oidc-scopes")) $("oidc-scopes").value = Array.isArray(cfg.scopes) && cfg.scopes.length ? cfg.scopes.join(" ") : "openid profile email";
    if ($("oidc-private-switch")) $("oidc-private-switch").setAttribute("aria-checked", String(!!cfg.allow_private_discovery));

    const secInput = $("oidc-client-secret");
    if (secInput) {
      secInput.value = "";
      secInput.type = "password";
      secInput.placeholder = cfg.has_client_secret
        ? "已封存 (" + (cfg.client_secret_mask || "••••") + ")，点右侧小眼睛解密查看或直接输入新密钥"
        : "请输入 Client Secret（公共 PKCE 客户端可留空）";
    }
    if ($("oidc-secret-status")) {
      $("oidc-secret-status").textContent = cfg.has_client_secret ? "已加密封存 · " + (cfg.client_secret_mask || "••••") : "未设置";
    }
    syncOIDCSecretEyeUI();
  }

  async function handleToggleOIDCSecretEye() {
    const secInput = $("oidc-client-secret");
    if (!secInput) return;

    // If user already typed or already revealed plaintext, toggle visibility directly.
    if (secInput.value.length > 0) {
      secInput.type = secInput.type === "password" ? "text" : "password";
      syncOIDCSecretEyeUI();
      return;
    }

    // If saved sealed secret exists on server, fetch plaintext via Web-admin-session-only reveal endpoint.
    if (state.oidcConfig && state.oidcConfig.has_client_secret && !state.oidcSecretRevealed) {
      const btn = $("oidc-reveal-secret-btn");
      if (btn) btn.disabled = true;
      try {
        const res = await apiRequest("/api/v1/admin/oidc/reveal-secret", { method: "POST" });
        secInput.value = res.client_secret || "";
        secInput.type = "text";
        state.oidcSecretRevealed = true;
        state.oidcSecretDirty = false;
        syncOIDCSecretEyeUI();
        showToast("已解密显示 Client Secret（已记录审计日志）");
      } catch (err) {
        showToast(err.message, true);
      } finally {
        if (btn) btn.disabled = false;
      }
      return;
    }
    showToast("尚未保存或输入 Client Secret", true);
  }

  async function testOIDCConnection() {
    const iss = (($("oidc-issuer-url") && $("oidc-issuer-url").value) || "").trim();
    const allowPriv = $("oidc-private-switch") && $("oidc-private-switch").getAttribute("aria-checked") === "true";
    if (!iss) {
      showToast("请先填写 Issuer URL", true);
      return;
    }
    const btn = $("oidc-test-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiRequest("/api/v1/admin/oidc/test", {
        method: "POST",
        body: { issuer_url: iss, allow_private_discovery: allowPriv },
      });
      showToast("OIDC 发现成功：" + (res.issuer || iss));
    } catch (err) {
      showToast(err.message, true);
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function saveOIDCConfig(e) {
    e.preventDefault();
    const enabled = $("oidc-enabled-switch") && $("oidc-enabled-switch").getAttribute("aria-checked") === "true";
    const displayName = (($("oidc-display-name") && $("oidc-display-name").value) || "").trim();
    const issuerURL = (($("oidc-issuer-url") && $("oidc-issuer-url").value) || "").trim();
    const clientID = (($("oidc-client-id") && $("oidc-client-id").value) || "").trim();
    const scopesRaw = (($("oidc-scopes") && $("oidc-scopes").value) || "").trim();
    const scopes = scopesRaw ? scopesRaw.split(/[\s,]+/).filter(Boolean) : ["openid", "profile", "email"];
    const allowPriv = $("oidc-private-switch") && $("oidc-private-switch").getAttribute("aria-checked") === "true";

    const body = {
      enabled,
      display_name: displayName || "OIDC 单点登录",
      issuer_url: issuerURL,
      client_id: clientID,
      scopes,
      allow_private_discovery: allowPriv,
    };
    const secVal = ($("oidc-client-secret") && $("oidc-client-secret").value) || "";
    if (state.oidcSecretDirty && secVal) {
      body.client_secret = secVal;
    }

    const btn = $("save-oidc-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiRequest("/api/v1/admin/oidc", { method: "PUT", body });
      state.oidcConfig = res.oidc || {};
      state.oidcCallbackURL = res.callback_url || state.oidcCallbackURL;
      state.oidcEnabledGlobal = Boolean(state.oidcConfig.enabled && state.oidcConfig.issuer_url && state.oidcConfig.client_id);
      state.oidcDisplayNameGlobal = state.oidcConfig.display_name || "OIDC";
      if (res.invalidated_bindings > 0 && state.currentUser) {
        state.currentUser.oidc_bound = false;
        state.currentUser.oidc_email = "";
        state.currentUser.oidc_issuer = "";
      }
      state.oidcSecretRevealed = false;
      state.oidcSecretDirty = false;
      renderOIDCTab();
      renderPersonalSecurityTab();
      const extra = res.invalidated_bindings > 0 ? "（已自动解绑 " + res.invalidated_bindings + " 个旧提供方绑定）" : "";
      showToast("OIDC 配置已保存" + extra);
    } catch (err) {
      showToast(err.message, true);
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  // ---- Personal Profile, Security & Active Sessions (All Users) ----
  function syncProfileFormState() {
    const u = state.currentUser;
    if (!u) return;
    const dnInput = $("me-profile-display-name");
    const emInput = $("me-profile-email");
    const saveBtn = $("me-profile-save-btn");
    const curDN = String(u.display_name || u.username || "").trim();
    const curEM = String(u.email || "").trim();
    const nextDN = dnInput ? String(dnInput.value || "").trim() : curDN;
    const nextEM = emInput ? String(emInput.value || "").trim() : curEM;
    const previewName = nextDN || u.username || "U";
    if ($("me-avatar")) $("me-avatar").textContent = previewName.slice(0, 1).toUpperCase() || "U";
    const effNextDN = nextDN || u.username || "";
    const dirty = effNextDN !== curDN || nextEM.toLowerCase() !== curEM.toLowerCase();
    if (saveBtn) saveBtn.disabled = !dirty;
  }

  function renderPersonalSecurityTab() {
    const u = state.currentUser;
    if (!u) return;
    const name = u.display_name || u.username;
    const providerName = state.oidcDisplayNameGlobal || "OIDC";
    if ($("me-avatar")) $("me-avatar").textContent = name.trim().slice(0, 1).toUpperCase() || "U";
    if ($("me-display-name")) $("me-display-name").textContent = name;
    if ($("me-role-pill")) {
      $("me-role-pill").textContent = u.role === "admin" ? "管理员" : "成员";
      $("me-role-pill").className = "role-badge " + (u.role === "admin" ? "role-badge-admin" : "");
    }
    if ($("me-oidc-status-pill")) {
      $("me-oidc-status-pill").textContent = "已绑定 " + providerName;
      $("me-oidc-status-pill").classList.toggle("hidden", !u.oidc_bound);
    }

    const subParts = ["@" + u.username];
    const sessCount = Array.isArray(state.mySessions) && state.mySessions.length ? state.mySessions.length : Number(u.session_count || 0);
    if (sessCount > 0) subParts.push(sessCount + " 个活跃会话");
    if (u.last_login_at) subParts.push("最近登录 " + formatRelativeTime(u.last_login_at));
    if ($("me-subline")) $("me-subline").textContent = subParts.join(" · ");

    if ($("me-profile-display-name")) $("me-profile-display-name").value = u.display_name || "";
    if ($("me-profile-email")) $("me-profile-email").value = u.email || "";
    if ($("me-profile-hint")) {
      $("me-profile-hint").textContent = "昵称用于多端顶部标识与成员列表展示，用户名 @" + u.username + " 不可修改";
    }
    syncProfileFormState();

    const hasPwd = !!u.has_password;
    if ($("cur-pwd-group")) $("cur-pwd-group").classList.toggle("hidden", !hasPwd);
    if ($("me-pwd-status-pill")) {
      $("me-pwd-status-pill").textContent = hasPwd ? "已设置密码" : "未设置本地密码";
      $("me-pwd-status-pill").className = "role-badge" + (hasPwd ? "" : " role-badge-warn");
    }
    if ($("me-pwd-hint")) {
      $("me-pwd-hint").textContent = hasPwd
        ? "修改成功后，除当前会话外的其他登录终端将自动失效"
        : "设置本地密码后可使用账号密码登录，也允许解绑 OIDC";
    }
    if ($("submit-pwd-modal-btn")) {
      $("submit-pwd-modal-btn").textContent = hasPwd ? "更新密码" : "设置本地密码";
    }

    const oidcRow = $("me-oidc-row");
    if (oidcRow) {
      oidcRow.classList.remove("hidden");
      if ($("me-oidc-title")) {
        $("me-oidc-title").textContent = (state.oidcEnabledGlobal || u.oidc_bound) ? (providerName + " 单点登录") : "OIDC 单点登录";
      }
      if ($("me-oidc-pill")) {
        if (u.oidc_bound) {
          $("me-oidc-pill").textContent = "已绑定";
          $("me-oidc-pill").className = "role-badge role-badge-admin";
        } else if (state.oidcEnabledGlobal) {
          $("me-oidc-pill").textContent = "未绑定";
          $("me-oidc-pill").className = "role-badge";
        } else {
          $("me-oidc-pill").textContent = "未启用";
          $("me-oidc-pill").className = "role-badge";
        }
      }
      if ($("me-oidc-desc")) {
        if (u.oidc_bound) {
          const boundTarget = u.oidc_email || u.oidc_issuer || (providerName + " 账号");
          $("me-oidc-desc").textContent = hasPwd
            ? "已绑定 " + boundTarget + " · 下次可直接使用 " + providerName + " 一键免密登录"
            : "已绑定 " + boundTarget + " · 解绑前请先在下方设置本地密码，以免无法登录";
        } else if (state.oidcEnabledGlobal) {
          $("me-oidc-desc").textContent = "绑定后可使用 " + providerName + " 一键免密登录，并与当前账号权限及会话数据完全互通";
        } else if (state.isAdmin) {
          $("me-oidc-desc").textContent = "尚未启用外部 OIDC 提供方，配置完成后可在此绑定个人账号";
        } else {
          $("me-oidc-desc").textContent = "管理员尚未启用外部 OIDC 登录，当前可使用账号密码登录";
        }
      }
      if ($("me-oidc-bind-btn")) {
        $("me-oidc-bind-btn").textContent = "绑定 " + providerName;
        $("me-oidc-bind-btn").classList.toggle("hidden", !!u.oidc_bound || !state.oidcEnabledGlobal);
      }
      if ($("me-oidc-unbind-btn")) {
        $("me-oidc-unbind-btn").classList.toggle("hidden", !u.oidc_bound);
      }
      if ($("me-oidc-goto-config-btn")) {
        $("me-oidc-goto-config-btn").classList.toggle("hidden", !!u.oidc_bound || state.oidcEnabledGlobal || !state.isAdmin);
      }
    }
  }

  async function saveOwnProfile(e) {
    if (e && typeof e.preventDefault === "function") e.preventDefault();
    const u = state.currentUser;
    if (!u) return;
    const display_name = ($("me-profile-display-name") && $("me-profile-display-name").value) || "";
    const email = ($("me-profile-email") && $("me-profile-email").value) || "";
    const trimmedDN = display_name.trim();
    const trimmedEM = email.trim();
    if (trimmedDN.length > 64) {
      showToast("昵称长度不能超过 64 个字符", true);
      return;
    }
    if (trimmedEM && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmedEM)) {
      showToast("请输入有效的邮箱地址", true);
      return;
    }
    const btn = $("me-profile-save-btn");
    if (btn) btn.disabled = true;
    try {
      const res = await apiRequest("/api/v1/auth/me", {
        method: "PATCH",
        body: { display_name: trimmedDN, email: trimmedEM },
      });
      if (res && res.user) {
        state.currentUser = Object.assign({}, state.currentUser, res.user);
      }
      applyRoleVisibility();
      renderPersonalSecurityTab();
      if (state.isAdmin && state.usersLoaded) {
        loadUsersData().catch(() => {});
      }
      if (isEmbedMode && window.parent && window.parent !== window) {
        try {
          window.parent.postMessage({ type: "mgy:profile-updated", user: state.currentUser }, window.location.origin);
        } catch (_) {}
      }
      showToast("个人资料已保存");
    } catch (err) {
      if (err && err.status === 401) {
        redirectToAuth();
        return;
      }
      showToast((err && err.message) || "保存个人资料失败", true);
      syncProfileFormState();
    }
  }

  async function loadMySessions() {
    try {
      const data = await apiRequest("/api/v1/auth/sessions");
      state.mySessions = Array.isArray(data.sessions) ? data.sessions : [];
      renderMySessions();
    } catch (err) {
      if (err.status === 401) redirectToAuth();
      else showToast(err.message || "无法加载登录会话", true);
    }
  }

  function renderMySessions() {
    const list = $("my-sessions-list");
    if (!list) return;
    if ($("my-sessions-count")) $("my-sessions-count").textContent = String(state.mySessions.length);
    if (state.currentUser && $("me-subline")) {
      const subParts = ["@" + state.currentUser.username];
      if (state.mySessions.length > 0) subParts.push(state.mySessions.length + " 个活跃会话");
      if (state.currentUser.last_login_at) subParts.push("最近登录 " + formatRelativeTime(state.currentUser.last_login_at));
      $("me-subline").textContent = subParts.join(" · ");
    }
    list.textContent = "";
    if (!state.mySessions.length) {
      const empty = document.createElement("div");
      empty.className = "devices-empty";
      empty.textContent = "暂无活跃登录会话";
      list.appendChild(empty);
      return;
    }
    state.mySessions.forEach((sess) => {
      const row = document.createElement("div");
      row.className = "user-row";
      const label = sess.client_name || sess.client_type || "Web 浏览器";
      const sub = [sess.last_seen_ip || "未知 IP", "最近活跃 " + formatRelativeTime(sess.last_seen_at)].join(" · ");
      row.innerHTML =
        '<div class="user-row-main"><div class="user-row-body">' +
        '<div class="user-title-line"><span class="mgy-sc-title">' + escHtml(label) + "</span>" +
        (sess.current ? '<span class="role-badge role-badge-admin">当前会话</span>' : "") +
        '</div><div class="user-sub-line">' + escHtml(sub) + "</div></div></div>" +
        '<div class="user-row-actions">' +
        '<button type="button" class="btn btn-danger-outline btn-sm" data-revoke-sess="' + escHtml(sess.session_id) + '">' +
        (sess.current ? "退出" : "下线") + "</button></div>";
      const btn = row.querySelector("[data-revoke-sess]");
      if (btn) {
        btn.addEventListener("click", async () => {
          btn.disabled = true;
          try {
            const result = await apiRequest("/api/v1/auth/sessions/" + encodeURIComponent(sess.session_id), { method: "DELETE" });
            if (!result?.ok) throw new Error("未确认会话已下线，请重试");
            if (sess.current) {
              redirectToAuth(true);
              return;
            }
            showToast("已下线该会话");
            await loadMySessions();
          } catch (err) {
            if (err.status === 401) redirectToAuth();
            else showToast(err.message, true);
            btn.disabled = false;
          }
        });
      }
      list.appendChild(row);
    });
  }

  // ---- Confirm Modal (Takeover & Delete User) ----
  function openConfirmModal(mode, title, desc, confirmLabel, isDanger, targetID, targetLabel) {
    confirmModalState.mode = mode;
    confirmModalState.targetID = targetID || "";
    confirmModalState.targetLabel = targetLabel || "";
    if ($("takeover-modal-title")) $("takeover-modal-title").textContent = title;
    if ($("takeover-modal-desc")) $("takeover-modal-desc").textContent = desc;
    const btn = $("confirm-takeover-modal-btn");
    if (btn) {
      btn.textContent = confirmLabel;
      btn.disabled = false;
      btn.classList.toggle("btn-danger", !!isDanger);
      btn.classList.toggle("btn-primary", !isDanger);
    }
    if ($("takeover-confirm-modal")) $("takeover-confirm-modal").classList.remove("hidden");
  }

  function closeConfirmModal(force) {
    if (confirmModalState.inFlight && !force) return;
    if ($("takeover-confirm-modal")) $("takeover-confirm-modal").classList.add("hidden");
  }

  async function handleConfirmModalSubmit() {
    if (confirmModalState.inFlight) return;
    const btn = $("confirm-takeover-modal-btn");
    confirmModalState.inFlight = true;
    if (btn) btn.disabled = true;
    try {
      if (confirmModalState.mode === "delete-user") {
        await apiRequest("/api/v1/admin/users/" + encodeURIComponent(confirmModalState.targetID), { method: "DELETE" });
        closeConfirmModal(true);
        closeUserDrawer();
        showToast("已删除用户「" + confirmModalState.targetLabel + "」");
        await loadUsersData();
        return;
      }
      const data = await apiRequest("/api/v1/admin/engines/chatgpt/takeover", { method: "POST" });
      if (data.preflight) state.preflight.chatgpt = data.preflight;
      state.blockReasons.chatgpt = "";
      renderEnginesCard();
      closeConfirmModal(true);
      notifyParentUpdated("takeover", buildParentEnginesPayload());
      showToast("已完成本机 ChatGPT.app 实时接管");
    } catch (err) {
      showToast(err.message, true);
      if (confirmModalState.mode === "delete-user" && err.data?.partial_success) {
        closeConfirmModal(true);
        closeUserDrawer();
        await loadUsersData();
      }
    } finally {
      confirmModalState.inFlight = false;
      if (btn) btn.disabled = false;
    }
  }

  // ---- Appearance & Tasks ----
  function clampAdminRadius(raw) {
    const n = Number(raw);
    if (!Number.isFinite(n)) return 18;
    return Math.max(0, Math.min(32, Math.round(n)));
  }

  function readEffectiveSendShortcut(prefsSnap) {
    const fromPrefs = prefsSnap && prefsSnap.sendMessageShortcut;
    if (fromPrefs === "modEnter" || fromPrefs === "enter") return fromPrefs;
    try {
      if (String(localStorage.getItem("sendMessageShortcut") || "").trim().toLowerCase() === "modenter") return "modEnter";
    } catch (_) {}
    return "enter";
  }

  function syncAppearanceCardUI() {
    const prefs =
      window.AgyUIPrefs && typeof window.AgyUIPrefs.getState === "function"
        ? window.AgyUIPrefs.getState()
        : { globalCornerRadius: 18, completedTaskDismissMinutes: 30, sendMessageShortcut: "enter", appTheme: "system" };
    const radius = clampAdminRadius(prefs.globalCornerRadius);
    const theme = prefs.appTheme === "dark" || prefs.appTheme === "light" ? prefs.appTheme : "system";
    const shortcut = readEffectiveSendShortcut(prefs);
    const dismissMins = typeof prefs.completedTaskDismissMinutes === "number" ? prefs.completedTaskDismissMinutes : 30;

    document.querySelectorAll("[data-admin-theme]").forEach((btn) => btn.classList.toggle("active", btn.getAttribute("data-admin-theme") === theme));
    document.querySelectorAll("[data-radius-preset]").forEach((btn) => btn.classList.toggle("active", Number(btn.getAttribute("data-radius-preset")) === radius));
    document.querySelectorAll("[data-admin-shortcut]").forEach((btn) => btn.classList.toggle("active", btn.getAttribute("data-admin-shortcut") === shortcut));

    const rInput = $("admin-radius-input");
    if (rInput && document.activeElement !== rInput) rInput.value = String(radius);
    if ($("admin-radius-dec-btn")) $("admin-radius-dec-btn").disabled = radius <= 0;
    if ($("admin-radius-inc-btn")) $("admin-radius-inc-btn").disabled = radius >= 32;
    if ($("admin-radius-reset-btn")) $("admin-radius-reset-btn").classList.toggle("hidden", radius === 18);

    const summaryEl = $("admin-radius-summary");
    if (summaryEl) {
      const tiers = window.AgyUIPrefs && typeof window.AgyUIPrefs.computeRadiusTiers === "function"
        ? window.AgyUIPrefs.computeRadiusTiers(radius)
        : { field: radius + "px", card: (radius === 0 ? 0 : radius + 1) + "px", panel: (radius === 0 ? 0 : radius + 3) + "px" };
      summaryEl.textContent = "控件 " + tiers.field + " · 卡片 " + tiers.card + " · 面板 " + tiers.panel;
    }
    if (dismissSelectCtrl) {
      const matchedOpt = DISMISS_TIME_OPTIONS.some((o) => o.value === String(dismissMins)) ? String(dismissMins) : "30";
      dismissSelectCtrl.setValue(matchedOpt);
    }
  }

  function persistAdminRadius(nextRadius, debounceMs) {
    const r = clampAdminRadius(nextRadius);
    if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyRadius === "function") window.AgyUIPrefs.applyRadius(r);
    syncAppearanceCardUI();
    notifyParentUpdated("ui-prefs", { globalCornerRadius: r });
    if (radiusSaveTimer) { clearTimeout(radiusSaveTimer); radiusSaveTimer = null; }
    const commit = async () => {
      if (!window.AgyUIPrefs || typeof window.AgyUIPrefs.savePrefs !== "function") return;
      const res = await window.AgyUIPrefs.savePrefs({ globalCornerRadius: r });
      if (!res || !res.ok) { showToast((res && res.error) || "保存全局圆角失败", true); syncAppearanceCardUI(); return; }
      notifyParentUpdated("ui-prefs", { globalCornerRadius: r });
    };
    if (debounceMs && debounceMs > 0) radiusSaveTimer = setTimeout(commit, debounceMs);
    else commit();
  }

  // ---- System: Notifications & File Limits ----
  function readNotifBool(key, defaultVal) {
    try {
      const raw = localStorage.getItem(key);
      if (raw === null) return defaultVal;
      return raw === "1" || raw === "true";
    } catch (_) {
      return defaultVal;
    }
  }

  function formatFileLimitOption(mb, isDownload) {
    if (mb === 0) return isDownload ? "不限制（直连）" : "不限制";
    if (mb >= 1024 && mb % 1024 === 0) return mb / 1024 + " GB";
    return mb + " MB";
  }

  function buildLimitOptions(baseVals, currentVal, isDownload) {
    const vals = baseVals.slice();
    if (currentVal > 0 && !vals.includes(currentVal)) {
      vals.splice(vals.length - 1, 0, currentVal);
      const nonZero = vals.filter((v) => v > 0).sort((a, b) => a - b);
      vals.length = 0;
      vals.push(...nonZero, 0);
    }
    return vals.map((v) => ({ value: String(v), label: formatFileLimitOption(v, isDownload) }));
  }

  function syncSystemTabUI() {
    const enabled = readNotifBool("mgy_desktop_notif_enabled", true);
    const sound = readNotifBool("mgy_desktop_notif_sound", true);
    if ($("sys-notif-enabled-switch")) $("sys-notif-enabled-switch").setAttribute("aria-checked", String(enabled));
    if ($("sys-notif-sound-switch")) $("sys-notif-sound-switch").setAttribute("aria-checked", String(sound));

    const hasSys = typeof window !== "undefined" && "Notification" in window && window.isSecureContext;
    const perm = hasSys ? Notification.permission : "unsupported";
    const descEl = $("sys-notif-perm-desc");
    if (descEl) {
      if (!hasSys) descEl.textContent = "当前非 HTTPS 安全上下文，仅支持页面内与推送通道提醒";
      else if (perm === "granted") descEl.textContent = "已开启系统桌面通知权限";
      else if (perm === "denied") descEl.textContent = "系统通知权限已在浏览器中被拒绝，请在地址栏站点设置中恢复";
      else descEl.textContent = "尚未授权系统通知，点击右侧按钮请求浏览器授权";
    }
    if ($("sys-notif-grant-btn")) $("sys-notif-grant-btn").classList.toggle("hidden", !(hasSys && perm === "default"));
    if (uploadLimitSelectCtrl) {
      uploadLimitSelectCtrl.setOptions(buildLimitOptions(UPLOAD_LIMIT_VALUES, state.fileLimits.maxUploadMB, true));
      uploadLimitSelectCtrl.setValue(String(state.fileLimits.maxUploadMB));
    }
    if (previewLimitSelectCtrl) {
      previewLimitSelectCtrl.setOptions(buildLimitOptions(PREVIEW_LIMIT_VALUES, state.fileLimits.maxPreviewMB, false));
      previewLimitSelectCtrl.setValue(String(state.fileLimits.maxPreviewMB));
    }
    if (downloadLimitSelectCtrl) {
      downloadLimitSelectCtrl.setOptions(buildLimitOptions(DOWNLOAD_LIMIT_VALUES, state.fileLimits.maxDownloadMB, true));
      downloadLimitSelectCtrl.setValue(String(state.fileLimits.maxDownloadMB));
    }
  }

  let fileLimitsReadSeq = 0;
  let fileLimitsWriteSeq = 0;
  let fileLimitsSaving = false;
  let fileLimitsQueuedPatch = null;
  let fileLimitsQueuedResolvers = [];

  function applyFileLimitsSnapshot(snapshot) {
    if (!snapshot || typeof snapshot !== "object") return false;
    let applied = false;
    const lsMap = {
      maxUploadMB: "mgy_max_upload_mb",
      maxPreviewMB: "mgy_max_preview_mb",
      maxDownloadMB: "mgy_max_download_mb",
    };
    ["maxUploadMB", "maxPreviewMB", "maxDownloadMB"].forEach((k) => {
      if (Number.isSafeInteger(snapshot[k]) && snapshot[k] >= 0) {
        state.fileLimits[k] = snapshot[k];
        applied = true;
        try {
          if (typeof localStorage !== "undefined" && localStorage && typeof localStorage.setItem === "function") {
            localStorage.setItem(lsMap[k], String(snapshot[k]));
          }
        } catch (_) {}
      }
    });
    return applied;
  }

  async function loadFileLimits() {
    const seq = ++fileLimitsReadSeq;
    const writeAtStart = fileLimitsWriteSeq;
    try {
      const snapshot = await apiRequest("/gateway/file-limits");
      if (seq !== fileLimitsReadSeq || fileLimitsWriteSeq !== writeAtStart || fileLimitsSaving) return;
      applyFileLimitsSnapshot(snapshot);
      state.fileLimits.loaded = true;
      syncSystemTabUI();
    } catch (_) {}
  }

  async function flushFileLimitsQueue() {
    if (fileLimitsSaving) return;
    fileLimitsSaving = true;
    try {
      while (fileLimitsQueuedPatch) {
        const patch = fileLimitsQueuedPatch;
        const resolvers = fileLimitsQueuedResolvers;
        fileLimitsQueuedPatch = null;
        fileLimitsQueuedResolvers = [];
        fileLimitsWriteSeq += 1;
        try {
          const snapshot = await apiRequest("/gateway/file-limits", { method: "POST", body: patch });
          const valid = applyFileLimitsSnapshot(snapshot);
          if (!valid) {
            syncSystemTabUI();
            showToast("保存文件限制失败：服务端返回无效数据", true);
          } else {
            syncSystemTabUI();
            notifyParentUpdated("file-limits", Object.assign({}, state.fileLimits));
            showToast("文件上限配置已同步");
          }
        } catch (err) {
          syncSystemTabUI();
          showToast(err.message || "保存文件限制失败", true);
        } finally {
          resolvers.forEach((fn) => {
            try { fn(); } catch (_) {}
          });
        }
      }
    } finally {
      fileLimitsSaving = false;
    }
  }

  function saveFileLimitsPatch(patch) {
    if (!patch || typeof patch !== "object") return Promise.resolve();
    fileLimitsQueuedPatch = Object.assign({}, fileLimitsQueuedPatch || {}, patch);
    return new Promise((resolve) => {
      fileLimitsQueuedResolvers.push(resolve);
      flushFileLimitsQueue();
    });
  }

  // ---- About & Self Update ----
  function compareSemver(a, b) {
    const pa = String(a || "").replace(/^v/i, "").split(".").map((n) => parseInt(n, 10) || 0);
    const pb = String(b || "").replace(/^v/i, "").split(".").map((n) => parseInt(n, 10) || 0);
    for (let i = 0; i < 3; i++) {
      if ((pa[i] || 0) !== (pb[i] || 0)) return (pa[i] || 0) - (pb[i] || 0);
    }
    return 0;
  }

  function isMajorUpgrade(curVer, latestVer) {
    const cMaj = parseInt(String(curVer || "").replace(/^v/i, "").split(".")[0], 10) || 0;
    const lMaj = parseInt(String(latestVer || "").replace(/^v/i, "").split(".")[0], 10) || 0;
    return cMaj > 0 && lMaj > cMaj;
  }

  function isGatewayUpdateActive(st) {
    return st === "checking" || st === "downloading" || st === "verifying" || st === "replacing" || st === "restarting";
  }

  async function fetchAboutUpdateStatus(forceRefresh) {
    if (state.about.loading || state.about.applying || state.about.pollTimer) return;
    state.about.loading = true;
    state.about.error = "";
    state.about.confirmApply = false;
    state.about.allowMajor = false;
    state.about.upgradedTo = "";
    renderAboutTab();
    if ($("about-check-icon")) $("about-check-icon").classList.add("spin-anim");
    if ($("about-check-update-btn")) $("about-check-update-btn").disabled = true;
    try {
      const d = await apiRequest(forceRefresh ? "/gateway/self/update?refresh=1" : "/gateway/self/update");
      state.about.data = d;
      state.about.loaded = true;
      if (d && d.currentVersion) state.version = d.currentVersion;
      if (d && isGatewayUpdateActive(d.state)) startAboutUpdatePoll();
      else if (d.state === "failed" || d.checkError) {
        state.about.error = d.error || d.checkError || "网关升级失败，请重试";
        showToast(state.about.error, true);
      }
    } catch (err) {
      state.about.error = err.message || "无法连接更新检测接口";
      showToast(state.about.error, true);
    } finally {
      state.about.loading = false;
      if ($("about-check-icon")) $("about-check-icon").classList.remove("spin-anim");
      if ($("about-check-update-btn")) $("about-check-update-btn").disabled = false;
      renderAboutTab();
    }
  }

  function startAboutUpdatePoll() {
    const ab = state.about;
    if (ab.pollTimer) return;
    const prevVer = String(ab.data?.currentVersion || state.version || "").replace(/^v/i, "");
    const deadline = Date.now() + 7 * 60 * 1000;
    // Schedule only after the previous request completes. A gateway restart can
    // temporarily drop the status connection while the new binary starts.
    const poll = async () => {
      let keepPolling = true;
      try {
        const d = await apiRequest("/gateway/self/update", { cache: "no-store" });
        ab.data = d;
        const nextVer = String(d.currentVersion || "").replace(/^v/i, "");
        if (nextVer && prevVer && compareSemver(nextVer, prevVer) > 0) {
          state.version = nextVer;
          ab.upgradedTo = nextVer;
          keepPolling = false;
          showToast("网关已成功升级至 v" + nextVer);
        } else if (!isGatewayUpdateActive(d.state)) {
          keepPolling = false;
          if (d.state === "failed") ab.error = d.error || "网关升级失败，请重试";
          else if (d.state === "completed") showToast(d.stageMessage || "网关升级完成");
        }
      } catch (err) {
        if (err.status === 401 || err.status === 403) {
          keepPolling = false;
          ab.error = err.message;
        }
      }
      if (keepPolling && Date.now() >= deadline) {
        keepPolling = false;
        ab.error = "无法确认升级结果，请重新检查版本";
      }
      if (!keepPolling) {
        ab.applying = false;
        ab.pollTimer = null;
        if (ab.error) showToast(ab.error, true);
      } else {
        ab.pollTimer = setTimeout(poll, 2000);
      }
      renderAboutTab();
    };
    ab.pollTimer = setTimeout(poll, 2000);
  }

  async function applyGatewaySelfUpdate() {
    if (state.about.loading || state.about.applying || state.about.pollTimer) return;
    const data = state.about.data || {};
    const curVer = String(data.currentVersion || state.version || "2.0.0").replace(/^v/i, "");
    const latestVer = String(data.latestVersion || "").replace(/^v/i, "");
    const major = isMajorUpgrade(curVer, latestVer);
    if (major && !state.about.allowMajor) {
      showToast("请先勾选跨大版本升级风险确认项", true);
      return;
    }
    const runCnt = Number(data.runningCount || 0);
    if (runCnt > 0 && !state.about.confirmApply) {
      state.about.confirmApply = true;
      showToast("仍有 " + runCnt + " 个任务运行中，升级将重启网关，请再次确认", true);
      renderAboutTab();
      return;
    }
    state.about.confirmApply = false;
    state.about.applying = true;
    state.about.error = "";
    renderAboutTab();
    try {
      const result = await apiRequest("/gateway/self/update/apply", {
        method: "POST",
        body: { confirm: true, allowMajor: major },
      });
      if (!result?.accepted) throw new Error("网关未确认升级请求，请重试");
      showToast(result.message || "已启动网关升级");
      startAboutUpdatePoll();
    } catch (err) {
      state.about.applying = false;
      state.about.error = err.message || "启动升级失败";
      showToast(state.about.error, true);
      renderAboutTab();
    }
  }

  function renderAboutTab() {
    const mount = $("about-mount");
    if (!mount) return;
    const ab = state.about;
    const data = ab.data || {};
    const curVer = String(data.currentVersion || state.version || "2.0.0").replace(/^v/i, "");
    const latestVer = String(data.latestVersion || "").replace(/^v/i, "");
    const releaseUrl = data.releaseUrl || "https://github.com/liandu2024/AnGe-Antigravity/releases";
    const publishedAt = data.publishedAt ? " · " + data.publishedAt : "";
    const gwUpdateAvail = Boolean(data.updateAvailable && latestVer && compareSemver(latestVer, curVer) > 0);
    const major = gwUpdateAvail && isMajorUpgrade(curVer, latestVer);
    const gwState = String(data.state || "idle");
    const gwActive = !ab.error && (ab.applying || isGatewayUpdateActive(gwState));
    if ($("about-check-update-btn")) $("about-check-update-btn").disabled = ab.loading || gwActive;
    const extArrowSvg = '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7"/><path d="M9 7h8v8"/></svg>';
    const cardArrowSvg = '<svg class="mgy-ab-eco-arrow" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7"/><path d="M9 7h8v8"/></svg>';
    const githubSvg = '<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"/></svg>';

    const ecoCards = [
      {
        name: "AnGe-Panel",
        badge: "官网",
        desc: "颜值+体验，双天花板的网站书签收藏导航系统",
        domain: "panel.angeworld.cc",
        href: "https://panel.angeworld.cc",
        iconSrc: "/icons/eco/panel.svg?v=1",
        iconBoxCls: "is-site-paper",
      },
      {
        name: "OPENDOOR",
        badge: "",
        desc: "按需付费 AI 接口",
        domain: "ai.opendoor.sbs",
        href: "https://ai.opendoor.sbs",
        iconSrc: "/icons/eco/opendoor.svg?v=1",
        iconBoxCls: "is-site-tile",
      },
      {
        name: "DownMan",
        badge: "",
        desc: "极速下载工具",
        domain: "downman.sbs",
        href: "https://downman.sbs",
        iconSrc: "/icons/eco/downman.svg?v=1",
        iconBoxCls: "is-site-tile",
      },
      {
        name: "TOPIP",
        badge: "",
        desc: "纯净住宅 IP",
        domain: "topip.sbs",
        href: "https://topip.sbs",
        iconSrc: "/icons/eco/topip.svg?v=1",
        iconBoxCls: "is-site-tile",
      },
    ];

    const communityHtml =
      '<div class="mgy-ab-community">' +
      '<a class="mgy-ab-chip" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">' + githubSvg + "<span>liandu2024/AnGe-Antigravity</span>" + extArrowSvg + "</a>" +
      '<a class="mgy-ab-chip" href="https://www.youtube.com/@Ange-Digital-Life" target="_blank" rel="noopener noreferrer"><span>YouTube 频道</span>' + extArrowSvg + "</a>" +
      '<a class="mgy-ab-chip" href="https://t.me/angeworld2024" target="_blank" rel="noopener noreferrer"><span>安格视界 TG 群</span>' + extArrowSvg + "</a>" +
      '<a class="mgy-ab-chip" href="https://github.com/liandu2024/AnGe-Antigravity/issues" target="_blank" rel="noopener noreferrer"><span>反馈与建议</span>' + extArrowSvg + "</a>" +
      "</div>";

    const ecoSectionHtml =
      '<div class="mgy-ab-sec-head"><div class="mgy-ab-sec-title">安格生态与推荐</div><div class="mgy-ab-sec-hint">同系列自托管工具与精选基础设施</div></div>' +
      '<a class="mgy-ab-spotlight" href="https://blog.angeworld.cc/market" target="_blank" rel="noopener noreferrer">' +
      '<div class="mgy-ab-spotlight-left"><span class="mgy-ab-icon-box is-site-tile"><img class="mgy-ab-site-img" src="/icons/eco/market.svg?v=1" alt="AnGe Market" loading="lazy" /></span>' +
      '<div style="min-width:0;"><div class="mgy-ab-eco-name-row"><span class="mgy-ab-eco-name">安格超市</span><span class="mgy-ab-pill teal">精选推荐</span></div>' +
      '<div class="mgy-ab-eco-desc">VPS / 住宅 IP / 账号等精选资源</div></div></div>' +
      '<div class="mgy-ab-spotlight-right"><span class="mgy-ab-domain">blog.angeworld.cc/market</span><span class="mgy-ab-cta-pill"><span>立即前往</span>' + extArrowSvg + "</span></div></a>" +
      '<div class="mgy-ab-eco-grid">' +
      ecoCards
        .map(
          (item) =>
            '<a class="mgy-ab-eco-card" href="' +
            escHtml(item.href) +
            '" target="_blank" rel="noopener noreferrer"><div class="mgy-ab-eco-head"><span class="mgy-ab-icon-box ' +
            escHtml(item.iconBoxCls) +
            '"><img class="mgy-ab-site-img" src="' +
            escHtml(item.iconSrc) +
            '" alt="' +
            escHtml(item.name) +
            '" loading="lazy" /></span><div class="mgy-ab-eco-body"><div class="mgy-ab-eco-name-row"><span class="mgy-ab-eco-name">' +
            escHtml(item.name) +
            "</span>" +
            (item.badge ? '<span class="mgy-ab-pill teal">' + escHtml(item.badge) + "</span>" : "") +
            '<span class="mgy-ab-eco-domain-inline">' +
            escHtml(item.domain) +
            '</span></div><div class="mgy-ab-eco-desc">' +
            escHtml(item.desc) +
            "</div></div></div>" +
            cardArrowSvg +
            "</a>"
        )
        .join("") +
      "</div>";

    if (!state.isAdmin) {
      mount.innerHTML =
        '<div class="mgy-ab-hero-card"><div class="mgy-ab-hero-top"><div class="mgy-ab-hero-left"><span class="mgy-ab-logo-box"><img src="/icons/icon.svg?v=6" alt="AnGe-Gravity" /></span><div style="min-width:0;"><div class="mgy-ab-title-row"><span class="mgy-ab-title">AnGe-Gravity</span><span class="mgy-ab-pill">v' + escHtml(curVer) + '</span></div><div class="mgy-ab-sub">Antigravity &amp; ChatGPT 多端工作台 · Web / iOS / Android</div></div></div><div class="mgy-ab-hero-actions"><a class="btn btn-secondary btn-sm" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">' + githubSvg + '<span>GitHub 仓库</span></a></div></div>' + communityHtml + '</div>' + ecoSectionHtml;
      return;
    }

    let gwRowHtml = "";
    if (ab.loading && !gwActive) {
      gwRowHtml = '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead">正在检测最新版本…</span></div></div>';
    } else if (gwActive) {
      gwRowHtml = '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>' + escHtml(data.stageMessage || "正在执行网关自动升级…") + '</span></span></div></div><div class="mgy-ab-prog-track"><div class="mgy-ab-prog-fill is-indet"></div></div>';
    } else if (ab.upgradedTo) {
      gwRowHtml = '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>网关已成功升级至 v' + escHtml(ab.upgradedTo) + '</span></span></div><div class="mgy-ab-update-actions"><button data-ab-reload type="button" class="btn btn-secondary btn-sm">刷新工作台</button></div></div>';
    } else if (ab.error || data.checkError) {
      gwRowHtml = '<div class="mgy-ab-update-row"><div class="mgy-ab-update-actions"><button data-ab-check type="button" class="btn btn-secondary btn-sm">重试</button></div></div>';
    } else if (gwState === "completed" && data.targetVersion && compareSemver(data.targetVersion, curVer) > 0) {
      gwRowHtml = '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead">' + escHtml(data.stageMessage || "请重启网关使新版本生效") + "</span></div></div>";
    } else if (gwUpdateAvail) {
      const majorBox = major
        ? '<label class="major-upgrade-confirm"><input id="ab-major-check" type="checkbox"' + (ab.allowMajor ? " checked" : "") + ' /><span>我已知晓跨大版本升级可能带来架构变更，升级后需使用新版客户端登录</span></label>'
        : "";
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>发现网关新版本 v' + escHtml(latestVer) + '</span></span><span class="mgy-ab-update-meta">' + escHtml((data.canSelfUpdate !== false ? "支持一键热升级" : data.cannotUpdateReason || "请手动升级") + publishedAt) + "</span>" + majorBox + '</div><div class="mgy-ab-update-actions"><a class="mgy-ab-ext-text-link" href="' + escHtml(releaseUrl) + '" target="_blank" rel="noopener noreferrer">更新日志' + extArrowSvg + '</a>' +
        (data.canSelfUpdate !== false ? '<button data-ab-apply type="button" class="btn btn-primary btn-sm">' + (ab.confirmApply ? "确认重启并升级" : "立即升级网关") + "</button>" : "") +
        "</div></div>";
    } else {
      gwRowHtml = '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead"><span class="mgy-ab-dot" style="color:var(--accent);"></span><span>网关已是最新版本 v' + escHtml(curVer) + '</span></span><span class="mgy-ab-update-meta">多用户账号与 OIDC 模式（v2）' + escHtml(publishedAt) + '</span></div><div class="mgy-ab-update-actions"><a class="mgy-ab-ext-text-link" href="' + escHtml(releaseUrl) + '" target="_blank" rel="noopener noreferrer">版本发布' + extArrowSvg + "</a></div></div>";
    }

    mount.innerHTML =
      '<div class="mgy-ab-hero-card"><div class="mgy-ab-hero-top"><div class="mgy-ab-hero-left"><span class="mgy-ab-logo-box"><img src="/icons/icon.svg?v=6" alt="AnGe-Gravity" /></span><div style="min-width:0;"><div class="mgy-ab-title-row"><span class="mgy-ab-title">AnGe-Gravity</span><span class="mgy-ab-pill">v' + escHtml(curVer) + '</span><span class="mgy-ab-pill teal"><span class="mgy-ab-dot"></span><span>Gateway 在线 · ' + escHtml(state.port) + '</span></span></div><div class="mgy-ab-sub">Antigravity &amp; ChatGPT 多用户多端工作台网关 · Web / iOS / Android</div></div></div><div class="mgy-ab-hero-actions"><a class="btn btn-secondary btn-sm" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">' + githubSvg + '<span>GitHub 仓库</span></a></div></div><div class="mgy-ab-update-strip">' + gwRowHtml + "</div>" + communityHtml + "</div>" + ecoSectionHtml;

    const majorCheck = mount.querySelector("#ab-major-check");
    if (majorCheck) majorCheck.addEventListener("change", () => {
      state.about.allowMajor = !!majorCheck.checked;
      if (state.about.confirmApply) {
        state.about.confirmApply = false;
        renderAboutTab();
      }
    });
    const retryBtn = mount.querySelector("[data-ab-check]");
    if (retryBtn) retryBtn.addEventListener("click", () => fetchAboutUpdateStatus(true));
    const applyBtn = mount.querySelector("[data-ab-apply]");
    if (applyBtn) applyBtn.addEventListener("click", applyGatewaySelfUpdate);
    const reloadBtn = mount.querySelector("[data-ab-reload]");
    if (reloadBtn) reloadBtn.addEventListener("click", () => topLocation().reload());
  }

  // ---- Bootstrap ----
  async function bootstrap() {
    try {
      const me = await apiRequest("/api/v1/auth/me");
      state.authenticated = true;
      state.currentUser = me.user || null;
      state.currentSessionID = me.session_id || "";
      state.isAdmin = !!(me.user && me.user.role === "admin");
      state.effectiveDefaultEngine = me.effective_default_engine || "antigravity";
      state.oidcEnabledGlobal = !!me.oidc_enabled;
      state.oidcDisplayNameGlobal = me.oidc_display_name || "OIDC";
      state.version = me.version || state.version;
      state.gatewayName = me.gateway_name || state.gatewayName;

      applyRoleVisibility();
      updateBackWorkbenchLink();

      if ($("view-loading")) $("view-loading").classList.add("hidden");
      if ($("view-console")) $("view-console").classList.remove("hidden");

      if (window.AgyUIPrefs && typeof window.AgyUIPrefs.init === "function") {
        window.AgyUIPrefs.init().then(() => syncAppearanceCardUI()).catch(() => {});
      }
      syncAppearanceCardUI();
      syncSystemTabUI();
      renderPersonalSecurityTab();

      const initialTab = consumeOIDCBindingResult() ? "security" : window.location.hash || getSearchParam("tab");
      setActiveGatewayTab(initialTab, { updateHash: false });

      if (state.isAdmin) {
        await Promise.allSettled([loadAdminConfigData(), loadUsersData()]);
      }
    } catch (err) {
      if (err && err.status === 401) {
        redirectToAuth();
        return;
      }
      showToast("无法加载设置信息：" + ((err && err.message) || "网络异常"), true);
    }
  }

  function bindEvents() {
    const handleTabClick = (e) => {
      const btn = e.target && e.target.closest ? e.target.closest("[data-gw-tab]") : null;
      if (!btn || btn.classList.contains("hidden")) return;
      setActiveGatewayTab(btn.getAttribute("data-gw-tab"));
    };
    if ($("admin-nav-wrap")) $("admin-nav-wrap").addEventListener("click", handleTabClick);
    if ($("admin-mobile-pills")) $("admin-mobile-pills").addEventListener("click", handleTabClick);

    // Password eye toggle + one-click copy for all password inputs (direct binding)
    const handleTogglePwd = (btn) => {
      const id = btn.getAttribute("data-toggle-pwd");
      const input = $(id);
      if (input) {
        input.type = input.type === "password" ? "text" : "password";
        syncPasswordFieldControls(id);
      }
    };
    const handleCopyPwd = async (btn) => {
      const id = btn.getAttribute("data-copy-pwd");
      const input = $(id);
      if (!input || !input.value) {
        showToast("请先输入密码再复制", true);
        return;
      }
      try {
        await writeClipboardRaw(input.value);
        showToast("已复制密码");
      } catch (_) {
        showToast("复制失败，请手动选中复制", true);
      }
    };
    if (typeof document.querySelectorAll === "function") {
      document.querySelectorAll("[data-toggle-pwd]").forEach((btn) => {
        btn.addEventListener("click", () => handleTogglePwd(btn));
      });
      document.querySelectorAll("[data-copy-pwd]").forEach((btn) => {
        btn.addEventListener("click", () => handleCopyPwd(btn));
      });
    }

    ["cur-pwd", "new-pwd", "new-pwd-confirm", "cu-password", "du-reset-pwd"].forEach((id) => {
      const el = $(id);
      if (el) el.addEventListener("input", () => syncPasswordFieldControls(id));
    });

    const doLogout = async () => {
      const buttons = [$("logout-btn"), $("security-logout-btn"), $("sidebar-logout-btn")].filter(Boolean);
      buttons.forEach((btn) => { btn.disabled = true; });
      try {
        const result = await apiRequest("/api/v1/auth/logout", { method: "POST" });
        if (!result?.ok || result.authenticated !== false) throw new Error("未确认退出，请重试");
        redirectToAuth(true);
      } catch (err) {
        if (err.status === 401) redirectToAuth(true);
        else showToast(err.message || "退出登录失败，请重试", true);
      } finally {
        buttons.forEach((btn) => { btn.disabled = false; });
      }
    };
    if ($("logout-btn")) $("logout-btn").addEventListener("click", doLogout);
    if ($("security-logout-btn")) $("security-logout-btn").addEventListener("click", doLogout);
    if ($("sidebar-logout-btn")) $("sidebar-logout-btn").addEventListener("click", doLogout);
    if ($("sidebar-acct-btn")) $("sidebar-acct-btn").addEventListener("click", () => setActiveGatewayTab("security"));
    if ($("embed-close-btn")) $("embed-close-btn").addEventListener("click", requestEmbedClose);
    if ($("gate-embed-close-btn")) $("gate-embed-close-btn").addEventListener("click", requestEmbedClose);

    // Engines
    if ($("recheck-engines-btn")) $("recheck-engines-btn").addEventListener("click", handleRecheckPreflight);
    if ($("toggle-engine-antigravity")) $("toggle-engine-antigravity").addEventListener("click", () => handleEngineToggleClick("antigravity"));
    if ($("toggle-engine-chatgpt")) $("toggle-engine-chatgpt").addEventListener("click", () => handleEngineToggleClick("chatgpt"));
    if ($("switch-sole-antigravity-btn")) $("switch-sole-antigravity-btn").addEventListener("click", () => handleEngineToggleClick("antigravity", { switchSole: true }));
    if ($("switch-sole-chatgpt-btn")) $("switch-sole-chatgpt-btn").addEventListener("click", () => handleEngineToggleClick("chatgpt", { switchSole: true }));
    document.querySelectorAll("[data-default-engine]").forEach((btn) => {
      btn.addEventListener("click", () => handleDefaultEngineChange(btn.getAttribute("data-default-engine")));
    });

    // Confirm Modal
    if ($("chatgpt-takeover-btn")) $("chatgpt-takeover-btn").addEventListener("click", () => openConfirmModal("takeover", TAKEOVER_MODAL_TITLE, TAKEOVER_MODAL_DESC, "确认接管", false));
    if ($("close-takeover-modal-btn")) $("close-takeover-modal-btn").addEventListener("click", () => closeConfirmModal(false));
    if ($("cancel-takeover-modal-btn")) $("cancel-takeover-modal-btn").addEventListener("click", () => closeConfirmModal(false));
    if ($("confirm-takeover-modal-btn")) $("confirm-takeover-modal-btn").addEventListener("click", handleConfirmModalSubmit);

    // Users & Project Roots
    if ($("add-project-root-btn")) {
      $("add-project-root-btn").addEventListener("click", () => {
        const val = (($("new-project-root-input") && $("new-project-root-input").value) || "").trim();
        if (!val) { showToast("请输入目录绝对路径", true); return; }
        const next = state.allowedProjectRoots.includes(val) ? state.allowedProjectRoots : state.allowedProjectRoots.concat([val]);
        if ($("new-project-root-input")) $("new-project-root-input").value = "";
        saveProjectRoots(next);
      });
    }
    if ($("users-filter-seg")) {
      $("users-filter-seg").addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-user-filter]") : null;
        if (!btn) return;
        state.userFilter = btn.getAttribute("data-user-filter") || "all";
        renderUsersTab();
      });
    }
    if ($("open-create-user-btn")) $("open-create-user-btn").addEventListener("click", () => toggleCreateUserModal(true));
    if ($("close-create-user-btn")) $("close-create-user-btn").addEventListener("click", () => toggleCreateUserModal(false));
    if ($("cancel-create-user-btn")) $("cancel-create-user-btn").addEventListener("click", () => toggleCreateUserModal(false));
    if ($("cu-gen-pwd-btn")) {
      $("cu-gen-pwd-btn").addEventListener("click", () => {
        const inp = $("cu-password");
        if (inp) {
          inp.value = generateStrongPassword();
          inp.type = "text";
          syncPasswordFieldControls("cu-password");
        }
      });
    }
    if ($("create-user-form")) {
      $("create-user-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const username = (($("cu-username") && $("cu-username").value) || "").trim().toLowerCase();
        const display_name = (($("cu-display-name") && $("cu-display-name").value) || "").trim();
        const email = (($("cu-email") && $("cu-email").value) || "").trim();
        const password = ($("cu-password") && $("cu-password").value) || "";
        if (!username) { showToast("请输入用户名", true); return; }
        if (password.length < 8) { showToast("初始密码至少需要 8 位", true); return; }
        const btn = $("submit-create-user-btn");
        if (btn) btn.disabled = true;
        try {
          const res = await apiRequest("/api/v1/admin/users", {
            method: "POST",
            body: {
              username,
              display_name,
              email,
              password,
              permissions: {
                platforms: { antigravity: false, chatgpt: false },
                project_mode: "none",
                can_create_project: false,
                antigravity_max_permission: "strict",
                codex_max_sandbox: "read-only",
              },
            },
          });
          toggleCreateUserModal(false);
          showToast("成员账号已创建，请分配平台与项目权限");
          await loadUsersData();
          if (res && res.user) openUserDrawer(res.user);
        } catch (err) {
          showToast(err.message, true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    // Drawer Controls
    if ($("close-user-drawer-btn")) $("close-user-drawer-btn").addEventListener("click", closeUserDrawer);
    if ($("cancel-user-drawer-btn")) $("cancel-user-drawer-btn").addEventListener("click", closeUserDrawer);
    if ($("user-drawer-backdrop")) {
      $("user-drawer-backdrop").addEventListener("click", (e) => {
        if (e.target === $("user-drawer-backdrop")) closeUserDrawer();
      });
    }
    if ($("save-user-drawer-btn")) $("save-user-drawer-btn").addEventListener("click", saveUserDrawer);

    ["du-enabled-switch", "du-plat-ag-switch", "du-plat-cx-switch", "du-can-create-switch", "oidc-enabled-switch", "oidc-private-switch"].forEach((id) => {
      const sw = $(id);
      if (!sw) return;
      sw.addEventListener("click", () => {
        const next = sw.getAttribute("aria-checked") !== "true";
        sw.setAttribute("aria-checked", String(next));
      });
    });

    if ($("du-project-mode-seg")) {
      $("du-project-mode-seg").addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-du-proj-mode]") : null;
        if (!btn) return;
        state.drawerProjectMode = btn.getAttribute("data-du-proj-mode") || "none";
        syncDrawerRBACUI();
      });
    }
    if ($("du-project-search")) $("du-project-search").addEventListener("input", renderDrawerProjectPicker);
    if ($("du-proj-select-all")) {
      $("du-proj-select-all").addEventListener("click", () => {
        state.assignableProjects.forEach((p) => state.drawerSelectedKeys.add(p.project_key));
        renderDrawerProjectPicker();
      });
    }
    if ($("du-proj-clear-all")) {
      $("du-proj-clear-all").addEventListener("click", () => {
        state.drawerSelectedKeys.clear();
        renderDrawerProjectPicker();
      });
    }
    if ($("du-ag-ceiling-grid")) {
      $("du-ag-ceiling-grid").addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-ag-ceiling]") : null;
        if (!btn) return;
        state.drawerAGCeiling = btn.getAttribute("data-ag-ceiling") || "strict";
        syncDrawerRBACUI();
      });
    }
    if ($("du-cx-ceiling-grid")) {
      $("du-cx-ceiling-grid").addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-cx-ceiling]") : null;
        if (!btn) return;
        state.drawerCXCeiling = btn.getAttribute("data-cx-ceiling") || "read-only";
        syncDrawerRBACUI();
      });
    }
    if ($("du-reset-pwd-btn")) {
      $("du-reset-pwd-btn").addEventListener("click", async () => {
        if (!state.drawerUser) return;
        const pwd = ($("du-reset-pwd") && $("du-reset-pwd").value) || "";
        if (pwd.length < 8) { showToast("新密码至少需要 8 位", true); return; }
        const btn = $("du-reset-pwd-btn");
        btn.disabled = true;
        try {
          await apiRequest("/api/v1/admin/users/" + encodeURIComponent(state.drawerUser.id) + "/reset-password", {
            method: "POST",
            body: { new_password: pwd },
          });
          $("du-reset-pwd").value = "";
          resetPasswordFieldControls(["du-reset-pwd"]);
          showToast("密码已重置并踢出该用户的全部旧会话");
          await loadUsersData();
        } catch (err) {
          showToast(err.message, true);
          if (err.data?.partial_success) {
            $("du-reset-pwd").value = "";
            resetPasswordFieldControls(["du-reset-pwd"]);
            await loadUsersData();
          }
        } finally {
          btn.disabled = false;
        }
      });
    }
    if ($("du-kick-sessions-btn")) {
      $("du-kick-sessions-btn").addEventListener("click", async () => {
        if (!state.drawerUser) return;
        try {
          const res = await apiRequest("/api/v1/admin/users/" + encodeURIComponent(state.drawerUser.id) + "/sessions", { method: "DELETE" });
          showToast("已强制下线 " + (res.revoked_sessions || 0) + " 个活跃会话");
          await loadUsersData();
        } catch (err) {
          showToast(err.message, true);
        }
      });
    }
    if ($("du-unbind-oidc-btn")) {
      $("du-unbind-oidc-btn").addEventListener("click", async () => {
        if (!state.drawerUser) return;
        try {
          const res = await apiRequest("/api/v1/admin/users/" + encodeURIComponent(state.drawerUser.id) + "/unbind-oidc", { method: "POST" });
          if (res && res.user) state.drawerUser = res.user;
          if ($("du-unbind-oidc-btn")) $("du-unbind-oidc-btn").classList.add("hidden");
          showToast("已解绑该用户的 OIDC 身份");
          await loadUsersData();
        } catch (err) {
          showToast(err.message, true);
        }
      });
    }
    if ($("du-delete-user-btn")) {
      $("du-delete-user-btn").addEventListener("click", () => {
        if (!state.drawerUser) return;
        openConfirmModal(
          "delete-user",
          "删除成员账号",
          "确定要永久删除成员「" + (state.drawerUser.display_name || state.drawerUser.username) + "」吗？删除后其全部登录会话将立即失效。",
          "确认删除",
          true,
          state.drawerUser.id,
          state.drawerUser.display_name || state.drawerUser.username
        );
      });
    }

    // OIDC Settings
    if ($("copy-oidc-callback-btn")) {
      $("copy-oidc-callback-btn").addEventListener("click", async () => {
        const val = ($("oidc-callback-url") && $("oidc-callback-url").value) || "";
        if (!val) return;
        try { await writeClipboardRaw(val); showToast("已复制 OIDC 回调地址"); } catch (_) { showToast("复制失败", true); }
      });
    }
    if ($("oidc-client-secret")) {
      $("oidc-client-secret").addEventListener("input", () => {
        state.oidcSecretDirty = true;
        syncOIDCSecretEyeUI();
      });
    }
    if ($("oidc-reveal-secret-btn")) $("oidc-reveal-secret-btn").addEventListener("click", handleToggleOIDCSecretEye);
    if ($("oidc-copy-secret-btn")) {
      $("oidc-copy-secret-btn").addEventListener("click", async () => {
        const val = ($("oidc-client-secret") && $("oidc-client-secret").value) || "";
        if (!val) return;
        try { await writeClipboardRaw(val); showToast("已复制 Client Secret"); } catch (_) { showToast("复制失败", true); }
      });
    }
    if ($("oidc-test-btn")) $("oidc-test-btn").addEventListener("click", testOIDCConnection);
    if ($("oidc-form")) $("oidc-form").addEventListener("submit", saveOIDCConfig);

    // Network
    if ($("auto-wan-btn")) {
      $("auto-wan-btn").addEventListener("click", async () => {
        const origin = browserPublicOrigin();
        if (origin) {
          if ($("wan-input")) $("wan-input").value = origin;
          showToast("已填入当前访问的反向代理地址：" + origin);
          return;
        }
        try {
          const cfg = await apiRequest("/api/v1/admin/config");
          if (cfg.detected_public_url) {
            if ($("wan-input")) $("wan-input").value = cfg.detected_public_url;
            showToast("已获取本机已配置的反向代理地址");
          } else {
            showToast("未探测到反代域名，请手动填写或通过反代域名打开本页", true);
          }
        } catch (err) {
          showToast(err.message, true);
        }
      });
    }
    if ($("refresh-ifaces-btn")) {
      $("refresh-ifaces-btn").addEventListener("click", async () => {
        try {
          const cfg = await apiRequest("/api/v1/admin/config");
          state.interfaces = cfg.interfaces || [];
          renderInterfaces(state.interfaces);
          showToast("已重新探测本机网卡");
        } catch (err) {
          showToast(err.message, true);
        }
      });
    }
    if ($("lan-input")) $("lan-input").addEventListener("input", () => highlightActiveLanChip($("lan-input").value));
    if ($("config-form")) {
      $("config-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const btn = $("save-config-btn");
        if (btn) btn.disabled = true;
        try {
          const saved = await apiRequest("/api/v1/admin/config", { method: "POST", body: buildConfigPostBody() });
          applyEnginesSnapshot(saved.engines, saved.preflight);
          state.oidcLoaded = false;
          showToast("网络地址配置已保存并热生效");
        } catch (err) {
          showToast(err.message, true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    // Appearance & Tasks
    if ($("admin-theme-seg")) {
      $("admin-theme-seg").addEventListener("click", async (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-admin-theme]") : null;
        if (!btn) return;
        const nextTheme = btn.getAttribute("data-admin-theme") || "system";
        if (window.AgyUIPrefs && typeof window.AgyUIPrefs.savePreferences === "function") {
          const res = await window.AgyUIPrefs.savePreferences({ appTheme: nextTheme });
          syncAppearanceCardUI();
          if (!res || !res.ok) { showToast((res && res.error) || "保存主题模式失败", true); return; }
          notifyParentUpdated("ui-preferences", { appTheme: nextTheme });
        }
      });
    }
    if ($("admin-radius-presets")) {
      $("admin-radius-presets").addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-radius-preset]") : null;
        if (btn) persistAdminRadius(Number(btn.getAttribute("data-radius-preset")), 0);
      });
    }
    if ($("admin-radius-dec-btn")) $("admin-radius-dec-btn").addEventListener("click", () => persistAdminRadius(clampAdminRadius((window.AgyUIPrefs ? window.AgyUIPrefs.getState().globalCornerRadius : 18) - 1), 160));
    if ($("admin-radius-inc-btn")) $("admin-radius-inc-btn").addEventListener("click", () => persistAdminRadius(clampAdminRadius((window.AgyUIPrefs ? window.AgyUIPrefs.getState().globalCornerRadius : 18) + 1), 160));
    if ($("admin-radius-reset-btn")) $("admin-radius-reset-btn").addEventListener("click", () => persistAdminRadius(18, 0));
    if ($("admin-radius-input")) {
      $("admin-radius-input").addEventListener("input", () => {
        const p = parseInt(String($("admin-radius-input").value || "").trim(), 10);
        if (!Number.isNaN(p)) persistAdminRadius(clampAdminRadius(p), 180);
      });
    }
    if ($("admin-dismiss-select") && window.AgySelect && typeof window.AgySelect.mount === "function") {
      dismissSelectCtrl = window.AgySelect.mount($("admin-dismiss-select"), {
        options: DISMISS_TIME_OPTIONS,
        value: "30",
        minWidth: 168,
        align: "end",
        onChange: async (nextVal) => {
          const mins = parseInt(String(nextVal), 10);
          if (!Number.isNaN(mins) && window.AgyUIPrefs && typeof window.AgyUIPrefs.savePrefs === "function") {
            const res = await window.AgyUIPrefs.savePrefs({ completedTaskDismissMinutes: mins });
            syncAppearanceCardUI();
            if (!res || !res.ok) { showToast((res && res.error) || "保存失败", true); return; }
            notifyParentUpdated("ui-prefs", { completedTaskDismissMinutes: mins });
          }
        },
      });
    }
    if ($("admin-shortcut-seg")) {
      $("admin-shortcut-seg").addEventListener("click", async (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-admin-shortcut]") : null;
        if (!btn) return;
        const nextShortcut = btn.getAttribute("data-admin-shortcut") === "modEnter" ? "modEnter" : "enter";
        try { localStorage.setItem("sendMessageShortcut", nextShortcut); } catch (_) {}
        if (window.AgyUIPrefs && typeof window.AgyUIPrefs.savePrefs === "function") {
          const res = await window.AgyUIPrefs.savePrefs({ sendMessageShortcut: nextShortcut });
          syncAppearanceCardUI();
          if (!res || !res.ok) { showToast((res && res.error) || "保存失败", true); return; }
          notifyParentUpdated("ui-prefs", { sendMessageShortcut: nextShortcut });
        }
      });
    }

    // System & Notifications
    if ($("sys-notif-enabled-switch")) {
      $("sys-notif-enabled-switch").addEventListener("click", () => {
        const next = !readNotifBool("mgy_desktop_notif_enabled", true);
        try { localStorage.setItem("mgy_desktop_notif_enabled", next ? "1" : "0"); } catch (_) {}
        syncSystemTabUI();
        notifyParentUpdated("notif-prefs", { enabled: next });
        showToast(next ? "已开启任务完成与审批提醒" : "已关闭任务提醒");
      });
    }
    if ($("sys-notif-sound-switch")) {
      $("sys-notif-sound-switch").addEventListener("click", () => {
        const next = !readNotifBool("mgy_desktop_notif_sound", true);
        try { localStorage.setItem("mgy_desktop_notif_sound", next ? "1" : "0"); } catch (_) {}
        syncSystemTabUI();
        notifyParentUpdated("notif-prefs", { sound: next });
        showToast(next ? "已开启提醒提示音" : "已静音提醒提示音");
      });
    }
    if ($("sys-notif-grant-btn")) {
      $("sys-notif-grant-btn").addEventListener("click", async () => {
        try {
          const res = await Notification.requestPermission();
          syncSystemTabUI();
          showToast(res === "granted" ? "已获得系统通知权限" : "未获得系统通知权限", res !== "granted");
        } catch (_) { showToast("请求通知权限失败", true); }
      });
    }
    if ($("sys-notif-test-btn")) {
      $("sys-notif-test-btn").addEventListener("click", () => {
        notifyParentUpdated("notif-test", {});
        showToast("已发送测试提醒");
      });
    }
    if ($("sys-upload-limit-select") && window.AgySelect) {
      uploadLimitSelectCtrl = window.AgySelect.mount($("sys-upload-limit-select"), {
        options: buildLimitOptions(UPLOAD_LIMIT_VALUES, state.fileLimits.maxUploadMB, true),
        value: String(state.fileLimits.maxUploadMB),
        minWidth: 168,
        align: "end",
        onChange: (v) => { const mb = parseInt(String(v), 10); if (!Number.isNaN(mb)) saveFileLimitsPatch({ maxUploadMB: mb }); },
      });
    }
    if ($("sys-preview-limit-select") && window.AgySelect) {
      previewLimitSelectCtrl = window.AgySelect.mount($("sys-preview-limit-select"), {
        options: buildLimitOptions(PREVIEW_LIMIT_VALUES, state.fileLimits.maxPreviewMB, false),
        value: String(state.fileLimits.maxPreviewMB),
        minWidth: 168,
        align: "end",
        onChange: (v) => { const mb = parseInt(String(v), 10); if (!Number.isNaN(mb)) saveFileLimitsPatch({ maxPreviewMB: mb }); },
      });
    }
    if ($("sys-download-limit-select") && window.AgySelect) {
      downloadLimitSelectCtrl = window.AgySelect.mount($("sys-download-limit-select"), {
        options: buildLimitOptions(DOWNLOAD_LIMIT_VALUES, state.fileLimits.maxDownloadMB, true),
        value: String(state.fileLimits.maxDownloadMB),
        minWidth: 168,
        align: "end",
        onChange: (v) => { const mb = parseInt(String(v), 10); if (!Number.isNaN(mb)) saveFileLimitsPatch({ maxDownloadMB: mb }); },
      });
    }

    // Personal Profile & Security: Nickname/Email, Own Password & OIDC Self-Bind/Unbind
    if ($("profile-form")) {
      $("profile-form").addEventListener("submit", saveOwnProfile);
    }
    if ($("me-profile-display-name")) {
      $("me-profile-display-name").addEventListener("input", syncProfileFormState);
    }
    if ($("me-profile-email")) {
      $("me-profile-email").addEventListener("input", syncProfileFormState);
    }
    if ($("me-oidc-goto-config-btn")) {
      $("me-oidc-goto-config-btn").addEventListener("click", () => {
        if (state.isAdmin) setActiveGatewayTab("oidc");
      });
    }
    if ($("me-oidc-bind-btn")) {
      $("me-oidc-bind-btn").addEventListener("click", () => {
        topLocation().assign("/api/v1/auth/oidc/start?mode=bind");
      });
    }
    if ($("me-oidc-unbind-btn")) {
      $("me-oidc-unbind-btn").addEventListener("click", async () => {
        try {
          const res = await apiRequest("/api/v1/auth/oidc/unbind", { method: "POST" });
          if (res && res.user) state.currentUser = Object.assign({}, state.currentUser, res.user);
          renderPersonalSecurityTab();
          showToast("已解绑个人 OIDC 账号");
        } catch (err) {
          showToast(err.message, true);
        }
      });
    }
    if ($("change-password-form")) {
      $("change-password-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const needCurrent = !!(state.currentUser && state.currentUser.has_password);
        const current_password = ($("cur-pwd") && $("cur-pwd").value) || "";
        const new_password = ($("new-pwd") && $("new-pwd").value) || "";
        const confirm_password = ($("new-pwd-confirm") && $("new-pwd-confirm").value) || "";
        if (needCurrent && !current_password) { showToast("请输入当前密码", true); return; }
        if (new_password.length < 8) { showToast("新密码长度至少需要 8 位", true); return; }
        if (new_password !== confirm_password) { showToast("两次输入的新密码不一致", true); return; }
        const btn = $("submit-pwd-modal-btn");
        if (btn) btn.disabled = true;
        const reflectUpdatedPassword = () => {
          $("change-password-form").reset();
          resetPasswordFieldControls(["cur-pwd", "new-pwd", "new-pwd-confirm"]);
          if (state.currentUser) state.currentUser.has_password = true;
          renderPersonalSecurityTab();
        };
        try {
          await apiRequest("/api/v1/auth/password", {
            method: "POST",
            body: { current_password, new_password, confirm_password },
          });
          reflectUpdatedPassword();
          showToast("密码已更新，并已保持当前登录状态");
          await loadMySessions();
        } catch (err) {
          showToast(err.message, true);
          if (err.data?.partial_success) {
            reflectUpdatedPassword();
            await loadMySessions();
          }
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    if ($("about-check-update-btn")) $("about-check-update-btn").addEventListener("click", () => fetchAboutUpdateStatus(true));

    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        const hadOpen =
          !($("user-drawer-backdrop") && $("user-drawer-backdrop").classList.contains("hidden")) ||
          !($("create-user-modal") && $("create-user-modal").classList.contains("hidden")) ||
          !($("takeover-confirm-modal") && $("takeover-confirm-modal").classList.contains("hidden"));
        closeUserDrawer();
        toggleCreateUserModal(false);
        closeConfirmModal(false);
        if (!hadOpen && isEmbedMode) requestEmbedClose();
      }
    });

    if (typeof window.addEventListener === "function") {
      window.addEventListener("storage", (event) => {
        if (event.key === "agy_account_changed_v2" && !isEmbedMode) window.location.reload();
      });
      window.addEventListener("hashchange", () => {
        const h = String(window.location.hash || "").trim();
        if (h) setActiveGatewayTab(normalizeTabName(h), { updateHash: false });
      });
      window.addEventListener("resize", updateNavIndicator);
      window.addEventListener("message", (ev) => {
        if (!ev || !ev.data || typeof ev.data !== "object") return;
        if (window.location && window.location.origin && ev.origin && ev.origin !== window.location.origin) return;
        const msg = ev.data;
        if (msg.type === "mgy:admin-navigate" && msg.tab) setActiveGatewayTab(msg.tab, { updateHash: false });
        else if (msg.type === "mgy:sync-theme" && msg.theme && window.AgyUIPrefs) { window.AgyUIPrefs.applyTheme(msg.theme, { skipStorage: true }); syncAppearanceCardUI(); }
        else if (msg.type === "mgy:sync-radius" && typeof msg.radius === "number" && window.AgyUIPrefs) { window.AgyUIPrefs.applyRadius(msg.radius, { skipStorage: true }); syncAppearanceCardUI(); }
      });
    }
  }

  document.addEventListener("DOMContentLoaded", () => {
    if (document.documentElement) {
      if (isEmbedMode) document.documentElement.classList.add("is-embed");
      if (isUnifiedEmbedMode) document.documentElement.classList.add("is-unified-embed");
    }
    if (window.AgyUIPrefs && typeof window.AgyUIPrefs.subscribe === "function") {
      window.AgyUIPrefs.subscribe(() => syncAppearanceCardUI());
    }
    if (window.AgyTooltip && typeof window.AgyTooltip.install === "function") {
      window.AgyTooltip.install();
    }
    bindEvents();
    bootstrap();
  });
})();
