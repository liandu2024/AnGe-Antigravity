(function () {
  "use strict";

  const ENGINE_LABELS = {
    antigravity: "Antigravity",
    chatgpt: "ChatGPT · Codex",
  };

  const GW_TABS = ["engines", "pairing", "network", "devices", "appearance", "system", "security", "about"];
  const PROTECTED_TABS = new Set(["engines", "pairing", "network", "devices", "security"]);

  const TAB_META = {
    engines: {
      title: "接入平台",
      sub: "管理本机启用的 AI 工作台引擎、运行条件预检与默认打开入口",
    },
    pairing: {
      title: "扫码配对",
      sub: "使用移动端 App 或浏览器扫码接入当前网关（支持高兼容直连与 E2EE 中继）",
    },
    network: {
      title: "网络地址",
      sub: "配置反向代理域名与局域网私网 IP，保存后即时更新配对二维码与访问入口",
    },
    devices: {
      title: "已配对设备",
      sub: "查看所有已授权的手机、平板与浏览器会话，可随时吊销单个终端授权",
    },
    appearance: {
      title: "外观与任务",
      sub: "配置主题模式、全局圆角、已完成任务保留时间与发送快捷键（跨端实时同步）",
    },
    system: {
      title: "提醒与文件限制",
      sub: "配置浏览器实时提醒、系统通知授权与工作区文件预览/下载体积上限",
    },
    security: {
      title: "安全与密码",
      sub: "修改网关配置台访问密码或退出当前管理会话",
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
    initialized: false,
    authenticated: false,
    setupAllowed: true,
    statusLoaded: false,
    consoleLoaded: false,
    activeTab: "engines",
    version: "",
    port: 58900,
    gatewayName: "",
    preferDirect: true,
    qrMode: "compat",
    interfaces: [],
    devices: [],
    currentPair: null,
    expiresAtMs: 0,
    countdownTimer: null,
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
      upgradedTo: "",
      error: "",
      data: null,
      pollTimer: null,
    },
  };

  const confirmModalState = {
    mode: "takeover",
    deviceID: "",
    deviceName: "",
    triggerBtn: null,
    inFlight: false,
  };

  const TAKEOVER_MODAL_TITLE = "一键接管桌面 ChatGPT.app";
  const TAKEOVER_MODAL_DESC =
    "将优雅退出并重新打开本机 ChatGPT.app 以接入共享守护服务。请先确认桌面端当前没有正在生成或等待审批的任务。";

  // Strict RAM-only session token for E2EE relay tunneling (never stored in localStorage/sessionStorage).
  let adminSessionToken = "";
  let fetchHookInstalled = false;
  let dismissSelectCtrl = null;
  let uploadLimitSelectCtrl = null;
  let previewLimitSelectCtrl = null;
  let downloadLimitSelectCtrl = null;
  let radiusSaveTimer = null;

  function getSearchParam(key) {
    try {
      if (typeof window === "undefined" || !window.location) return "";
      const s = String(window.location.search || "");
      if (typeof URLSearchParams === "function") {
        return new URLSearchParams(s).get(key) || "";
      }
      const m = s.match(new RegExp("(?:^\\?|&)" + key + "=([^&]*)"));
      return m ? decodeURIComponent(m[1]) : "";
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

  function installAdminSessionFetchHook() {
    if (fetchHookInstalled || typeof window === "undefined" || typeof window.fetch !== "function") return;
    fetchHookInstalled = true;
    const baseFetch = window.fetch.bind(window);
    window.fetch = async function (input, init) {
      let urlStr = "";
      if (typeof input === "string") urlStr = input;
      else if (input && typeof input.url === "string") urlStr = input.url;
      let pathname = "";
      let sameOrigin = true;
      if (urlStr) {
        if (typeof URL === "function" && window.location && window.location.origin) {
          try {
            const parsed = new URL(urlStr, window.location.origin);
            sameOrigin = parsed.origin === window.location.origin;
            pathname = parsed.pathname || "";
          } catch (_) {}
        } else if (urlStr.indexOf("/") === 0 && urlStr.indexOf("//") !== 0) {
          pathname = urlStr.split("?")[0] || "";
        }
      }
      const isAdminAPI = sameOrigin && pathname.indexOf("/api/v1/admin/") === 0;
      const isSharedGatewayAPI =
        sameOrigin &&
        (pathname === "/gateway/ui-prefs" ||
          pathname === "/gateway/ui-preferences" ||
          pathname === "/gateway/file-limits" ||
          pathname === "/gateway/self/update" ||
          pathname === "/gateway/self/update/apply");
      let nextInit = init;
      if (adminSessionToken && (isAdminAPI || isSharedGatewayAPI)) {
        nextInit = Object.assign({}, init || {});
        const hdrs = new Headers(
          (init && init.headers) || (typeof Request !== "undefined" && input instanceof Request ? input.headers : undefined) || {}
        );
        if (!hdrs.has("X-Admin-Session")) {
          hdrs.set("X-Admin-Session", adminSessionToken);
        }
        nextInit.headers = hdrs;
      }
      const res = await baseFetch(input, nextInit);
      if (isAdminAPI && res && res.status === 401) {
        adminSessionToken = "";
      }
      return res;
    };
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
      initialized: state.initialized,
      authenticated: state.authenticated,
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
    postToParentWorkbench({
      type: "mgy:admin-updated",
      kind,
      payload,
    });
  }

  function showToast(msg, isError) {
    const errFlag = isError === true || isError === "error";
    if (typeof window !== "undefined" && window.AgyToast && typeof window.AgyToast.show === "function") {
      return window.AgyToast.show($("toast-container"), msg, errFlag, {
        baseClass: "toast",
        successClass: "toast-success",
        errorClass: "toast-error",
        leavingClass: "is-leaving",
      });
    }
    const box = $("toast-container");
    if (!box || !msg) return null;
    const item = document.createElement("div");
    item.className = "toast " + (errFlag ? "toast-error" : "toast-success");
    item.setAttribute("role", errFlag ? "alert" : "status");
    item.textContent = String(msg);
    let dismissed = false;
    let timerId = null;
    const dismiss = () => {
      if (dismissed) return;
      dismissed = true;
      if (timerId !== null) {
        clearTimeout(timerId);
        timerId = null;
      }
      if (item.classList) item.classList.add("is-leaving");
      setTimeout(() => {
        if (typeof item.remove === "function") item.remove();
      }, 180);
    };
    if (typeof item.addEventListener === "function") {
      item.addEventListener("click", dismiss);
    }
    box.appendChild(item);
    timerId = setTimeout(dismiss, 3000);
    return { element: item, dismiss };
  }

  async function apiRequest(url, options) {
    const opts = Object.assign(
      {
        method: "GET",
        credentials: "same-origin",
        headers: {},
      },
      options || {}
    );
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
    if (resp.status === 401) {
      adminSessionToken = "";
    }
    if (!resp.ok) {
      const err = new Error(data.error || data.reason || "请求失败 (" + resp.status + ")");
      err.status = resp.status;
      err.data = data;
      throw err;
    }
    if (data && typeof data.session_token === "string" && data.session_token.trim()) {
      adminSessionToken = data.session_token.trim();
    }
    return data;
  }

  function isPrivateOrLoopbackHost(hostname) {
    const h = (hostname || "").toLowerCase().replace(/^\[|\]$/g, "");
    if (!h || h === "localhost" || h.endsWith(".localhost") || h.endsWith(".local") || h.endsWith(".ts.net")) {
      return true;
    }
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

  // ---- Password Eye-Toggle & One-Click Copy Controls ----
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
    if (copyBtn) {
      copyBtn.classList.toggle("hidden", !hasValue);
    }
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

  function updateSetupMatchUI() {
    const pwd = ($("setup-password") && $("setup-password").value) || "";
    const confirm = ($("setup-confirm") && $("setup-confirm").value) || "";
    const countEl = $("setup-char-count");
    const confirmInput = $("setup-confirm");

    if (countEl) {
      countEl.textContent = pwd.length + " / 4+";
      countEl.style.color = pwd.length >= 4 ? "var(--accent)" : "var(--ink-muted)";
    }
    if (!confirmInput) return;
    confirmInput.classList.remove("input-error", "input-valid");
    if (!confirm || pwd.length < 4) return;
    confirmInput.classList.add(pwd === confirm ? "input-valid" : "input-error");
  }

  // ---- Navigation & Sliding Indicator (1:1 Project .mgy-sc-nav-indicator) ----
  function normalizeTabName(raw) {
    const s = String(raw || "").trim().toLowerCase().replace(/^#/, "");
    if (s === "common" || s === "general") return "engines";
    if (s === "qr") return "pairing";
    if (s === "notif" || s === "notifications") return "system";
    if (s === "password") return "security";
    return GW_TABS.includes(s) ? s : "engines";
  }

  function updateNavIndicator() {
    const wrap = $("admin-nav-wrap");
    const ind = $("admin-nav-indicator");
    if (!wrap || !ind) return;
    const activeBtn = wrap.querySelector('.mgy-sc-nav-btn[data-gw-tab="' + state.activeTab + '"]');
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

  function syncActivePanelVisibility() {
    const tab = state.activeTab;
    const meta = TAB_META[tab] || TAB_META.engines;
    const titleEl = $("admin-section-title");
    const subEl = $("admin-section-sub");
    if (titleEl) titleEl.textContent = meta.title;
    if (subEl) subEl.textContent = meta.sub;

    const needsAuth = PROTECTED_TABS.has(tab);
    const showSetupGate = needsAuth && !state.initialized;
    const showLoginGate = needsAuth && state.initialized && !state.authenticated;
    const gateActive = showSetupGate || showLoginGate;

    const setupEl = $("view-setup");
    const loginEl = $("view-login");
    if (setupEl) setupEl.classList.toggle("hidden", !showSetupGate);
    if (loginEl) loginEl.classList.toggle("hidden", !showLoginGate);

    if (showSetupGate) {
      resetPasswordFieldControls(["setup-password", "setup-confirm"]);
      const submitBtn = $("setup-submit-btn");
      if (submitBtn) submitBtn.disabled = state.setupAllowed === false;
    } else if (showLoginGate) {
      const metaSpan = $("login-gateway-meta");
      if (metaSpan) metaSpan.textContent = "在线 · " + state.port;
      resetPasswordFieldControls(["login-password"]);
    }

    document.querySelectorAll("[data-gw-panel]").forEach((sec) => {
      const key = sec.getAttribute("data-gw-panel");
      const show = !gateActive && key === tab;
      sec.classList.toggle("hidden", !show);
    });

    const recheckBtn = $("recheck-engines-btn");
    if (recheckBtn) recheckBtn.classList.toggle("hidden", gateActive || tab !== "engines");
    const aboutCheckBtn = $("about-check-update-btn");
    if (aboutCheckBtn) aboutCheckBtn.classList.toggle("hidden", tab !== "about");

    const logoutTopBtn = $("logout-btn");
    if (logoutTopBtn) logoutTopBtn.classList.toggle("hidden", !state.authenticated);

    document.querySelectorAll("[data-gw-tab]").forEach((btn) => {
      const on = btn.getAttribute("data-gw-tab") === tab;
      btn.classList.toggle("is-active", on);
      btn.setAttribute("aria-selected", String(on));
      if (on && btn.classList.contains("mgy-sc-mobile-pill")) {
        const pillsWrap = $("admin-mobile-pills");
        if (pillsWrap) {
          pillsWrap.scrollLeft = Math.max(0, (Number(btn.offsetLeft) || 0) - 24);
        }
      }
    });

    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(updateNavIndicator);
    } else {
      updateNavIndicator();
    }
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
      if (!state.fileLimits.loaded) loadFileLimits();
    } else if (next === "about") {
      renderAboutTab();
      if (!state.about.loaded && !state.about.loading) fetchAboutUpdateStatus(false);
    } else if (next === "pairing" && state.authenticated && !state.currentPair) {
      generateQR(state.qrMode);
    }

    if (!opts || opts.updateHash !== false) {
      if (typeof window !== "undefined" && window.history && typeof window.history.replaceState === "function") {
        try {
          const u = new URL(window.location.href);
          u.hash = next === "engines" ? "" : "#" + next;
          window.history.replaceState({}, "", u.toString());
        } catch (_) {}
      }
    }
  }

  // ---- Engine & Preflight UI Rendering ----
  function resolveEffectiveDefaultEngine(eng) {
    const ag = !!eng.antigravityEnabled;
    const cx = !!eng.chatgptEnabled;
    if (ag && !cx) return "antigravity";
    if (!ag && cx) return "chatgpt";
    if (eng.effectiveDefaultEngine === "chatgpt" || eng.defaultEngine === "chatgpt") {
      return cx ? "chatgpt" : "antigravity";
    }
    return "antigravity";
  }

  function applyEnginesSnapshot(enginesObj, preflightObj) {
    if (enginesObj && typeof enginesObj === "object") {
      state.engines.antigravityEnabled = !!enginesObj.antigravityEnabled;
      state.engines.chatgptEnabled = !!enginesObj.chatgptEnabled;
      state.engines.defaultEngine = enginesObj.defaultEngine || "antigravity";
      state.engines.codexBinPath = enginesObj.codexBinPath || "";
      state.engines.effectiveDefaultEngine =
        enginesObj.effectiveDefaultEngine || resolveEffectiveDefaultEngine(state.engines);
    }
    if (preflightObj && typeof preflightObj === "object") {
      if (preflightObj.antigravity) state.preflight.antigravity = preflightObj.antigravity;
      if (preflightObj.chatgpt) state.preflight.chatgpt = preflightObj.chatgpt;
    }
    renderEnginesCard();
    updateBackWorkbenchLink();
    updateQRCaption();
  }

  function updateBackWorkbenchLink() {
    const link = $("back-workbench-link");
    if (!link) return;
    const eff = resolveEffectiveDefaultEngine(state.engines);
    link.setAttribute("href", eff === "chatgpt" ? "/chatgpt" : "/desktop");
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
    if ($("toggle-engine-antigravity")) {
      $("toggle-engine-antigravity").setAttribute("aria-checked", String(!!state.engines.antigravityEnabled));
    }

    if ($("cx-preflight-dot")) $("cx-preflight-dot").className = dotClassForPreflight("chatgpt", cxPf);
    if ($("cx-preflight-text")) $("cx-preflight-text").textContent = summaryForPreflight("chatgpt", cxPf);
    if ($("toggle-engine-chatgpt")) {
      $("toggle-engine-chatgpt").setAttribute("aria-checked", String(!!state.engines.chatgptEnabled));
    }

    const soleAgBtn = $("switch-sole-antigravity-btn");
    if (soleAgBtn) {
      const showSoleAg =
        !state.engines.antigravityEnabled &&
        !!state.engines.chatgptEnabled &&
        !!(cxPf && cxPf.canEnable === false) &&
        !(agPf && agPf.canEnable === false);
      soleAgBtn.classList.toggle("hidden", !showSoleAg);
    }
    const soleCxBtn = $("switch-sole-chatgpt-btn");
    if (soleCxBtn) {
      const showSoleCx =
        !state.engines.chatgptEnabled &&
        !!state.engines.antigravityEnabled &&
        !!(agPf && agPf.canEnable === false) &&
        !(cxPf && cxPf.canEnable === false);
      soleCxBtn.classList.toggle("hidden", !showSoleCx);
    }

    const takeoverBtn = $("chatgpt-takeover-btn");
    if (takeoverBtn) {
      const needsTakeoverBtn = !!(cxPf && cxPf.takeoverState === "unattached_stdio");
      takeoverBtn.classList.toggle("hidden", !needsTakeoverBtn);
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
        if ($("default-engine-locked-text")) {
          $("default-engine-locked-text").textContent = ENGINE_LABELS[eff] || "Antigravity";
        }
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
    const wanEl = $("wan-input");
    const lanEl = $("lan-input");
    return {
      public_url: ((wanEl && wanEl.value) || "").trim(),
      lan_host: ((lanEl && lanEl.value) || "").trim(),
      prefer_public_direct: !!state.preferDirect,
      qr_compat_mode: state.qrMode || "compat",
    };
  }

  function buildSoleEngineSwitchPatch(targetEngineId) {
    const isAg = targetEngineId === "antigravity";
    return buildConfigPostBody({
      antigravityEnabled: isAg,
      chatgptEnabled: !isAg,
      defaultEngine: isAg ? "antigravity" : "chatgpt",
    });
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
    const soleBtn = $(isAg ? "switch-sole-antigravity-btn" : "switch-sole-chatgpt-btn");
    if (toggleBtn) toggleBtn.disabled = true;
    if (soleBtn) soleBtn.disabled = true;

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
      let bodyPayload;
      if (switchSole) {
        state.blockReasons[isAg ? "chatgpt" : "antigravity"] = "";
        bodyPayload = buildSoleEngineSwitchPatch(engineId);
      } else {
        const diff = {};
        diff[isAg ? "antigravityEnabled" : "chatgptEnabled"] = nextEnabled;
        bodyPayload = buildConfigPostBody(diff);
      }

      const saved = await apiRequest("/api/v1/admin/config", {
        method: "POST",
        body: bodyPayload,
      });
      applyEnginesSnapshot(saved && saved.engines, saved && saved.preflight);
      notifyParentUpdated("engines", buildParentEnginesPayload());
      showToast(
        switchSole
          ? "已切换为唯一启用平台：" + (ENGINE_LABELS[engineId] || engineId)
          : (ENGINE_LABELS[engineId] || engineId) + (nextEnabled ? " 已启用" : " 已停用")
      );
    } catch (err) {
      if (err.status === 401) {
        await bootstrap();
        return;
      }
      if (err.data && err.data.preflight) state.preflight[engineId] = err.data.preflight;
      if (nextEnabled) state.blockReasons[engineId] = err.message;
      renderEnginesCard();
      showToast(err.message, true);
    } finally {
      if (toggleBtn) toggleBtn.disabled = false;
      if (soleBtn) soleBtn.disabled = false;
    }
  }

  async function handleDefaultEngineChange(nextDefault) {
    if (nextDefault !== "antigravity" && nextDefault !== "chatgpt") return;
    const curEff = resolveEffectiveDefaultEngine(state.engines);
    if (curEff === nextDefault && state.engines.defaultEngine === nextDefault) return;

    try {
      const saved = await apiRequest("/api/v1/admin/config", {
        method: "POST",
        body: buildConfigPostBody({ defaultEngine: nextDefault }),
      });
      applyEnginesSnapshot(saved.engines, saved.preflight);
      notifyParentUpdated("engines", buildParentEnginesPayload());
      showToast("默认打开平台已切换为 " + ENGINE_LABELS[nextDefault]);
    } catch (err) {
      if (err.status === 401) {
        await bootstrap();
        return;
      }
      showToast(err.message, true);
    }
  }

  async function handleRecheckPreflight() {
    const btn = $("recheck-engines-btn");
    const icon = $("recheck-engines-icon");
    const label = $("recheck-engines-label");
    if (btn) btn.disabled = true;
    if (icon) icon.classList.add("spin-anim");
    if (label) label.textContent = "检测中…";
    try {
      const data = await apiRequest("/api/v1/admin/engines/preflight");
      state.blockReasons.antigravity = "";
      state.blockReasons.chatgpt = "";
      applyEnginesSnapshot(data.engines || state.engines, data.preflight);
      showToast("已完成本机运行条件检测");
    } catch (err) {
      if (err.status === 401) {
        await bootstrap();
        return;
      }
      showToast(err.message, true);
    } finally {
      if (btn) btn.disabled = false;
      if (icon) icon.classList.remove("spin-anim");
      if (label) label.textContent = "重新检测";
    }
  }

  // ---- Confirm Modal (Takeover & Device Unbind) ----
  function configureConfirmModal(mode, title, desc, confirmLabel, isDanger) {
    confirmModalState.mode = mode;
    const titleEl = $("takeover-modal-title");
    const descEl = $("takeover-modal-desc");
    const confirmBtn = $("confirm-takeover-modal-btn");
    if (titleEl) titleEl.textContent = title;
    if (descEl) descEl.textContent = desc;
    if (confirmBtn) {
      confirmBtn.textContent = confirmLabel;
      confirmBtn.disabled = false;
      confirmBtn.classList.toggle("btn-danger", !!isDanger);
      confirmBtn.classList.toggle("btn-primary", !isDanger);
    }
  }

  function toggleTakeoverModal(open, forceClose) {
    const modal = $("takeover-confirm-modal");
    if (!modal) return;
    if (!open && confirmModalState.inFlight && !forceClose) return;
    confirmModalState.deviceID = "";
    confirmModalState.deviceName = "";
    confirmModalState.triggerBtn = null;
    if (open) {
      configureConfirmModal("takeover", TAKEOVER_MODAL_TITLE, TAKEOVER_MODAL_DESC, "确认接管", false);
    }
    modal.classList.toggle("hidden", !open);
  }

  function openRevokeDeviceModal(deviceID, deviceName, btn) {
    const modal = $("takeover-confirm-modal");
    if (!modal || confirmModalState.inFlight) return;
    confirmModalState.deviceID = deviceID;
    confirmModalState.deviceName = deviceName;
    confirmModalState.triggerBtn = btn || null;
    configureConfirmModal(
      "revoke-device",
      "移除已授权设备",
      "确定要移除设备「" + deviceName + "」的配对授权吗？移除后该设备需重新扫码配对。",
      "确认移除",
      true
    );
    modal.classList.remove("hidden");
  }

  async function handleConfirmTakeover() {
    if (confirmModalState.inFlight) return;
    if (confirmModalState.mode === "revoke-device") {
      await executeConfirmedRevokeDevice();
      return;
    }
    const btn = $("confirm-takeover-modal-btn");
    confirmModalState.inFlight = true;
    if (btn) btn.disabled = true;
    const origText = btn ? btn.textContent : "确认接管";
    if (btn) btn.textContent = "正在接管…";
    try {
      const data = await apiRequest("/api/v1/admin/engines/chatgpt/takeover", { method: "POST" });
      if (data.preflight) state.preflight.chatgpt = data.preflight;
      state.blockReasons.chatgpt = "";
      renderEnginesCard();
      toggleTakeoverModal(false, true);
      notifyParentUpdated("takeover", buildParentEnginesPayload());
      showToast("已完成本机 ChatGPT.app 实时接管");
    } catch (err) {
      if (err.status === 401) {
        toggleTakeoverModal(false, true);
        await bootstrap();
        return;
      }
      if (err.data && err.data.preflight) {
        state.preflight.chatgpt = err.data.preflight;
        renderEnginesCard();
      }
      showToast(err.message, true);
    } finally {
      confirmModalState.inFlight = false;
      if (btn) {
        btn.disabled = false;
        btn.textContent = origText;
      }
    }
  }

  // ---- Network & QR Pairing ----
  function setQrModeUI(mode) {
    state.qrMode = mode === "e2ee" ? "e2ee" : "compat";
    if ($("mode-compat-btn")) $("mode-compat-btn").classList.toggle("active", state.qrMode === "compat");
    if ($("mode-e2ee-btn")) $("mode-e2ee-btn").classList.toggle("active", state.qrMode === "e2ee");
  }

  function formatEndpointDisplay() {
    const wanVal = (($("wan-input") && $("wan-input").value) || "").trim();
    const lanVal = (($("lan-input") && $("lan-input").value) || "").trim();
    if (lanVal) {
      return lanVal.includes(":") && !lanVal.startsWith("[")
        ? "[" + lanVal + "]:" + state.port
        : lanVal + ":" + state.port;
    }
    if (wanVal) return wanVal.replace(/^https?:\/\//i, "").replace(/\/+$/, "");
    if (state.currentPair && state.currentPair.lan_url) {
      return state.currentPair.lan_url.replace(/^https?:\/\//i, "").replace(/\/+$/, "");
    }
    return "127.0.0.1:" + state.port;
  }

  function updateQRCaption() {
    const el = $("qr-caption");
    if (!el) return;
    const eff = resolveEffectiveDefaultEngine(state.engines);
    const engineLabel = ENGINE_LABELS[eff] || "Antigravity";
    el.textContent = "默认接入：" + engineLabel + " · " + formatEndpointDisplay();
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
        updateQRCaption();
      });
      container.appendChild(btn);
    });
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

  function createDeviceSVG(platform) {
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("width", "16");
    svg.setAttribute("height", "16");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "1.6");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    const p = (platform || "").toLowerCase();
    if (p.includes("mac") || p.includes("win") || p.includes("linux") || p.includes("web")) {
      const r = document.createElementNS(ns, "rect");
      r.setAttribute("x", "2");
      r.setAttribute("y", "3");
      r.setAttribute("width", "20");
      r.setAttribute("height", "14");
      r.setAttribute("rx", "2");
      const l1 = document.createElementNS(ns, "line");
      l1.setAttribute("x1", "8");
      l1.setAttribute("x2", "16");
      l1.setAttribute("y1", "21");
      l1.setAttribute("y2", "21");
      const l2 = document.createElementNS(ns, "line");
      l2.setAttribute("x1", "12");
      l2.setAttribute("x2", "12");
      l2.setAttribute("y1", "17");
      l2.setAttribute("y2", "21");
      svg.append(r, l1, l2);
    } else {
      const r = document.createElementNS(ns, "rect");
      r.setAttribute("x", "5");
      r.setAttribute("y", "2");
      r.setAttribute("width", "14");
      r.setAttribute("height", "20");
      r.setAttribute("rx", "2");
      const l = document.createElementNS(ns, "line");
      l.setAttribute("x1", "12");
      l.setAttribute("x2", "12.01");
      l.setAttribute("y1", "18");
      l.setAttribute("y2", "18");
      svg.append(r, l);
    }
    return svg;
  }

  function renderDevices(devices) {
    const list = $("devices-list");
    const countPill = $("device-count-pill");
    const tabCountPill = $("device-tab-count");
    const mobileTabCountPill = $("mobile-device-tab-count");
    const items = Array.isArray(devices) ? devices : [];
    state.devices = items;
    if (countPill) countPill.textContent = String(items.length);
    if (tabCountPill) tabCountPill.textContent = String(items.length);
    if (mobileTabCountPill) mobileTabCountPill.textContent = String(items.length);
    if (!list) return;
    list.textContent = "";

    if (items.length === 0) {
      const empty = document.createElement("div");
      empty.className = "devices-empty";
      empty.textContent = "暂无已配对设备，前往「扫码配对」使用手机或平板扫码添加。";
      list.appendChild(empty);
      return;
    }

    items.forEach((dev) => {
      const row = document.createElement("div");
      row.className = "device-row";

      const info = document.createElement("div");
      info.className = "device-info";

      const iconBox = document.createElement("div");
      iconBox.className = "device-icon-box";
      iconBox.appendChild(createDeviceSVG(dev.platform));

      const textBox = document.createElement("div");
      textBox.className = "device-text";

      const nameLine = document.createElement("div");
      nameLine.className = "device-name-line";
      const nameSpan = document.createElement("span");
      nameSpan.className = "device-name";
      nameSpan.textContent = dev.device_name || dev.device_id;
      nameLine.appendChild(nameSpan);

      if (dev.e2ee_ready) {
        const dot = document.createElement("span");
        dot.className = "dot dot-positive";
        dot.setAttribute("data-mgy-tip", "E2EE 就绪");
        nameLine.appendChild(dot);
      }

      const sub = document.createElement("div");
      sub.className = "device-sub";
      const parts = [dev.platform || "客户端", dev.e2ee_ready ? "E2EE" : "局域网"];
      if (dev.last_seen_ip) parts.push(dev.last_seen_ip);
      parts.push(formatRelativeTime(dev.last_seen_at));
      sub.textContent = parts.join(" · ");

      textBox.append(nameLine, sub);
      info.append(iconBox, textBox);

      const revokeBtn = document.createElement("button");
      revokeBtn.type = "button";
      revokeBtn.className = "btn btn-danger-outline btn-sm";
      revokeBtn.textContent = "移除";
      revokeBtn.addEventListener("click", () =>
        openRevokeDeviceModal(dev.device_id, dev.device_name || dev.device_id, revokeBtn)
      );

      row.append(info, revokeBtn);
      list.appendChild(row);
    });
  }

  async function executeConfirmedRevokeDevice() {
    const deviceID = confirmModalState.deviceID;
    const deviceName = confirmModalState.deviceName;
    const triggerBtn = confirmModalState.triggerBtn;
    if (!deviceID) {
      toggleTakeoverModal(false, true);
      return;
    }
    const confirmBtn = $("confirm-takeover-modal-btn");
    confirmModalState.inFlight = true;
    if (confirmBtn) {
      confirmBtn.disabled = true;
      confirmBtn.textContent = "正在移除…";
    }
    if (triggerBtn) triggerBtn.disabled = true;
    try {
      const data = await apiRequest("/api/v1/admin/devices/" + encodeURIComponent(deviceID), {
        method: "DELETE",
      });
      toggleTakeoverModal(false, true);
      renderDevices(data.devices || []);
      showToast("已移除设备「" + deviceName + "」");
    } catch (err) {
      if (err.status === 401) {
        toggleTakeoverModal(false, true);
        await bootstrap();
        return;
      }
      showToast(err.message, true);
    } finally {
      confirmModalState.inFlight = false;
      if (confirmBtn) {
        confirmBtn.disabled = false;
        confirmBtn.textContent = "确认移除";
      }
      if (triggerBtn) triggerBtn.disabled = false;
    }
  }

  function updateCountdownDisplay() {
    const el = $("countdown-timer");
    const overlay = $("qr-expired-overlay");
    if (!el || !overlay) return;
    if (!state.expiresAtMs) {
      el.textContent = "05:00";
      overlay.classList.add("hidden");
      return;
    }
    const remSec = Math.max(0, Math.floor((state.expiresAtMs - Date.now()) / 1000));
    const m = String(Math.floor(remSec / 60)).padStart(2, "0");
    const s = String(remSec % 60).padStart(2, "0");
    el.textContent = m + ":" + s;
    overlay.classList.toggle("hidden", remSec > 0);
    if (remSec <= 0 && state.countdownTimer) {
      clearInterval(state.countdownTimer);
      state.countdownTimer = null;
    }
  }

  function setSafeSVGBody(container, svgMarkup) {
    if (!container) return;
    container.textContent = "";
    if (!svgMarkup) return;
    const doc = new DOMParser().parseFromString(svgMarkup, "image/svg+xml");
    const svgEl = doc.documentElement;
    if (svgEl && svgEl.nodeName.toLowerCase() === "svg") {
      container.appendChild(document.importNode(svgEl, true));
    }
  }

  async function generateQR(modeOverride) {
    const mode = modeOverride || state.qrMode;
    setQrModeUI(mode);
    const wanVal = (($("wan-input") && $("wan-input").value) || "").trim();
    const lanVal = (($("lan-input") && $("lan-input").value) || "").trim();

    try {
      const data = await apiRequest("/api/v1/admin/pair", {
        method: "POST",
        body: { mode: mode, public_url: wanVal, lan_host: lanVal },
      });
      state.currentPair = data;
      setSafeSVGBody($("main-qr-box"), data.svg);
      setSafeSVGBody($("zoom-qr-box"), data.svg);
      if ($("zoom-modal-meta")) {
        $("zoom-modal-meta").textContent = data.code
          ? "6 位配对码：" + data.code + " · " + (mode === "compat" ? "高兼容模式" : "E2EE 模式")
          : "矢量黑白高对比";
      }
      updateQRCaption();

      const ttlSec = data.expires_in_seconds || 300;
      state.expiresAtMs = Date.now() + ttlSec * 1000;
      if (state.countdownTimer) clearInterval(state.countdownTimer);
      updateCountdownDisplay();
      state.countdownTimer = setInterval(updateCountdownDisplay, 1000);
    } catch (err) {
      if (err.status === 401) {
        await bootstrap();
        return;
      }
      showToast(err.message, true);
    }
  }

  async function copyText(text, btn, okLabel) {
    if (!text) {
      showToast("暂无可复制内容", true);
      return;
    }
    try {
      await writeClipboardRaw(text);
      showToast(okLabel || "已复制");
      if (btn) {
        const span = (typeof btn.querySelector === "function" && btn.querySelector("span")) || btn;
        const prev = span.textContent;
        span.textContent = okLabel;
        setTimeout(() => {
          span.textContent = prev;
        }, 1500);
      }
    } catch (_) {
      showToast("复制失败，请手动复制", true);
    }
  }

  async function loadConsoleData(refreshQRAfter) {
    const cfg = await apiRequest("/api/v1/admin/config");
    state.consoleLoaded = true;
    state.port = cfg.port || state.port;
    state.version = cfg.version || state.version;
    state.gatewayName = cfg.gateway_name || state.gatewayName;
    state.interfaces = cfg.interfaces || [];
    state.preferDirect = cfg.prefer_public_direct !== false;

    if ($("status-badge-text")) $("status-badge-text").textContent = "在线 · " + state.port;
    notifyParentMeta();

    let effectivePublicURL = cfg.public_url || "";
    if (!effectivePublicURL) {
      const originSuggestion = browserPublicOrigin() || cfg.detected_public_url || "";
      if (originSuggestion) effectivePublicURL = originSuggestion;
    }
    if ($("wan-input")) $("wan-input").value = effectivePublicURL;
    if ($("lan-input")) $("lan-input").value = cfg.lan_host || "";

    setQrModeUI(cfg.qr_compat_mode || "compat");
    renderInterfaces(state.interfaces);
    renderDevices(cfg.devices || []);
    applyEnginesSnapshot(cfg.engines, cfg.preflight);

    if (refreshQRAfter) {
      await generateQR(state.qrMode);
    }
  }

  function toggleFullscreenModal(open) {
    const modal = $("fullscreen-qr-modal");
    if (modal) modal.classList.toggle("hidden", !open);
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
      const raw = String(localStorage.getItem("sendMessageShortcut") || "").trim();
      if (raw.toLowerCase() === "modenter") return "modEnter";
    } catch (_) {}
    return "enter";
  }

  function syncAppearanceCardUI() {
    const prefs =
      typeof window !== "undefined" && window.AgyUIPrefs && typeof window.AgyUIPrefs.getState === "function"
        ? window.AgyUIPrefs.getState()
        : {
            globalCornerRadius: 18,
            completedTaskDismissMinutes: 30,
            sendMessageShortcut: "enter",
            appTheme: "system",
          };
    const radius = clampAdminRadius(prefs.globalCornerRadius);
    const theme = prefs.appTheme === "dark" || prefs.appTheme === "light" ? prefs.appTheme : "system";
    const shortcut = readEffectiveSendShortcut(prefs);
    const dismissMins =
      typeof prefs.completedTaskDismissMinutes === "number" && Number.isFinite(prefs.completedTaskDismissMinutes)
        ? prefs.completedTaskDismissMinutes
        : 30;

    document.querySelectorAll("[data-admin-theme]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-admin-theme") === theme);
    });
    document.querySelectorAll("[data-radius-preset]").forEach((btn) => {
      btn.classList.toggle("active", Number(btn.getAttribute("data-radius-preset")) === radius);
    });
    document.querySelectorAll("[data-admin-shortcut]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-admin-shortcut") === shortcut);
    });

    const rInput = $("admin-radius-input");
    if (rInput && document.activeElement !== rInput) rInput.value = String(radius);
    if ($("admin-radius-dec-btn")) $("admin-radius-dec-btn").disabled = radius <= 0;
    if ($("admin-radius-inc-btn")) $("admin-radius-inc-btn").disabled = radius >= 32;
    if ($("admin-radius-reset-btn")) $("admin-radius-reset-btn").classList.toggle("hidden", radius === 18);

    const summaryEl = $("admin-radius-summary");
    if (summaryEl) {
      const tiers =
        window.AgyUIPrefs && typeof window.AgyUIPrefs.computeRadiusTiers === "function"
          ? window.AgyUIPrefs.computeRadiusTiers(radius)
          : { field: radius + "px", card: (radius === 0 ? 0 : radius + 1) + "px", panel: (radius === 0 ? 0 : radius + 3) + "px" };
      summaryEl.textContent = "控件 " + tiers.field + " · 卡片 " + tiers.card + " · 面板 " + tiers.panel;
    }

    if (dismissSelectCtrl) {
      const matchedOpt = DISMISS_TIME_OPTIONS.some((o) => o.value === String(dismissMins))
        ? String(dismissMins)
        : "30";
      dismissSelectCtrl.setValue(matchedOpt);
    }
  }

  function persistAdminRadius(nextRadius, debounceMs) {
    const r = clampAdminRadius(nextRadius);
    if (window.AgyUIPrefs && typeof window.AgyUIPrefs.applyRadius === "function") {
      window.AgyUIPrefs.applyRadius(r);
    }
    syncAppearanceCardUI();
    notifyParentUpdated("ui-prefs", { globalCornerRadius: r });

    if (radiusSaveTimer) {
      clearTimeout(radiusSaveTimer);
      radiusSaveTimer = null;
    }
    const commit = async () => {
      if (!window.AgyUIPrefs || typeof window.AgyUIPrefs.savePrefs !== "function") return;
      const res = await window.AgyUIPrefs.savePrefs({ globalCornerRadius: r });
      if (!res || !res.ok) {
        showToast((res && res.error) || "保存全局圆角失败", true);
        syncAppearanceCardUI();
        return;
      }
      notifyParentUpdated("ui-prefs", { globalCornerRadius: r });
    };
    if (debounceMs && debounceMs > 0) radiusSaveTimer = setTimeout(commit, debounceMs);
    else commit();
  }

  // ---- System Tab: Notifications & File Limits ----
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
    const grantBtn = $("sys-notif-grant-btn");
    if (grantBtn) grantBtn.classList.toggle("hidden", !(hasSys && perm === "default"));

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
  let fileLimitsWrites = Promise.resolve();
  const fileLimitKeys = {
    maxUploadMB: "mgy_max_upload_mb",
    maxPreviewMB: "mgy_max_preview_mb",
    maxDownloadMB: "mgy_max_download_mb",
  };

  function applyFileLimits(snapshot, required) {
    const valid = key => Number.isSafeInteger(snapshot?.[key]) && snapshot[key] >= 0;
    if (!required.every(valid)) throw new Error("文件限制响应无效");
    for (const [key, storageKey] of Object.entries(fileLimitKeys)) {
      if (!valid(key)) continue;
      state.fileLimits[key] = snapshot[key];
      try { localStorage.setItem(storageKey, String(snapshot[key])); } catch (_) {}
    }
    state.fileLimits.loaded = true;
    syncSystemTabUI();
  }

  async function loadFileLimits() {
    const readSeq = ++fileLimitsReadSeq;
    await fileLimitsWrites;
    if (readSeq !== fileLimitsReadSeq) return;
    try {
      const res = await fetch("/gateway/file-limits", { credentials: "same-origin" });
      if (!res.ok) throw new Error("读取文件限制失败");
      const snapshot = await res.json();
      if (readSeq !== fileLimitsReadSeq) return;
      // Older gateways do not expose the upload limit.
      applyFileLimits(snapshot, ["maxPreviewMB", "maxDownloadMB"]);
    } catch (_) {
      if (readSeq === fileLimitsReadSeq) showToast("读取文件限制失败", true);
    }
  }

  function saveFileLimitsPatch(patch) {
    // Each write returns all three limits. Preserve selection order and ignore
    // older reads so a late snapshot cannot overwrite a successful save.
    ++fileLimitsReadSeq;
    fileLimitsWrites = fileLimitsWrites.then(async () => {
      try {
        const res = await fetch("/gateway/file-limits", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(patch),
        });
        if (!res.ok) throw new Error("保存文件限制失败");
        const snapshot = await res.json().catch(() => null);
        applyFileLimits(snapshot, Object.keys(patch));
        notifyParentUpdated("file-limits", {
          maxUploadMB: state.fileLimits.maxUploadMB,
          maxPreviewMB: state.fileLimits.maxPreviewMB,
          maxDownloadMB: state.fileLimits.maxDownloadMB,
        });
        showToast("文件上限配置已同步");
      } catch (err) {
        syncSystemTabUI();
        showToast(err.message || "保存文件限制失败", true);
      }
    });
    return fileLimitsWrites;
  }

  // ---- About Tab (1:1 Aligned with desktop_power_tools.js) ----
  function compareSemver(a, b) {
    const pa = String(a || "").replace(/^v/i, "").split(".").map((n) => parseInt(n, 10) || 0);
    const pb = String(b || "").replace(/^v/i, "").split(".").map((n) => parseInt(n, 10) || 0);
    for (let i = 0; i < 3; i++) {
      if ((pa[i] || 0) !== (pb[i] || 0)) return (pa[i] || 0) - (pb[i] || 0);
    }
    return 0;
  }

  function isGatewayUpdateActive(st) {
    return st === "downloading" || st === "verifying" || st === "replacing" || st === "restarting";
  }

  async function fetchAboutUpdateStatus(forceRefresh) {
    if (state.about.loading) return;
    state.about.loading = true;
    state.about.error = "";
    renderAboutTab();
    const checkIcon = $("about-check-icon");
    const checkBtn = $("about-check-update-btn");
    if (checkIcon) checkIcon.classList.add("spin-anim");
    if (checkBtn) checkBtn.disabled = true;
    try {
      const url = forceRefresh ? "/gateway/self/update?refresh=1" : "/gateway/self/update";
      const res = await fetch(url, { credentials: "same-origin", cache: "no-store" });
      if (!res.ok) throw new Error("检测版本失败 (" + res.status + ")");
      const d = await res.json();
      state.about.data = d;
      state.about.loaded = true;
      if (d && d.currentVersion) state.version = d.currentVersion;
      if (d && isGatewayUpdateActive(d.state)) {
        startAboutUpdatePoll();
      }
    } catch (err) {
      state.about.error = err.message || "无法连接更新检测接口";
    } finally {
      state.about.loading = false;
      if (checkIcon) checkIcon.classList.remove("spin-anim");
      if (checkBtn) checkBtn.disabled = false;
      renderAboutTab();
    }
  }

  function startAboutUpdatePoll() {
    if (state.about.pollTimer) return;
    const prevVer = String((state.about.data && state.about.data.currentVersion) || state.version || "").replace(/^v/i, "");
    state.about.pollTimer = setInterval(async () => {
      try {
        const res = await fetch("/gateway/self/update", { credentials: "same-origin", cache: "no-store" });
        if (!res.ok) return;
        const d = await res.json();
        state.about.data = d;
        const nextVer = String((d && d.currentVersion) || "").replace(/^v/i, "");
        if (nextVer && prevVer && compareSemver(nextVer, prevVer) > 0) {
          state.about.upgradedTo = nextVer;
          state.about.applying = false;
          clearInterval(state.about.pollTimer);
          state.about.pollTimer = null;
        } else if (d && !isGatewayUpdateActive(d.state)) {
          state.about.applying = false;
          clearInterval(state.about.pollTimer);
          state.about.pollTimer = null;
        }
        renderAboutTab();
      } catch (_) {
        // Gateway restarting
      }
    }, 2000);
  }

  async function applyGatewaySelfUpdate() {
    const data = state.about.data || {};
    const runCnt = Number(data.runningCount || 0);
    if (runCnt > 0 && !state.about.confirmApply) {
      state.about.confirmApply = true;
      renderAboutTab();
      return;
    }
    state.about.confirmApply = false;
    state.about.applying = true;
    state.about.error = "";
    renderAboutTab();
    try {
      const res = await fetch("/gateway/self/update/apply", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ force: runCnt > 0 }),
      });
      const d = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(d.error || "启动升级失败 (" + res.status + ")");
      showToast("已开始网关热升级，完成后自动重启");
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
    const curVer = String(data.currentVersion || state.version || "1.7.0").replace(/^v/i, "");
    const latestVer = String(data.latestVersion || "").replace(/^v/i, "");
    const releaseUrl = data.releaseUrl || "https://github.com/liandu2024/AnGe-Antigravity/releases";
    const publishedAt = data.publishedAt ? " · " + data.publishedAt : "";
    const gwUpdateAvail = Boolean(data.updateAvailable && latestVer && compareSemver(latestVer, curVer) > 0);
    const gwState = String(data.state || "idle");
    const gwActive = ab.applying || isGatewayUpdateActive(gwState);

    const extArrowSvg =
      '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7"/><path d="M9 7h8v8"/></svg>';
    const cardArrowSvg =
      '<svg class="mgy-ab-eco-arrow" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17 17 7"/><path d="M9 7h8v8"/></svg>';
    const githubSvg =
      '<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"/></svg>';

    let gwRowHtml = "";
    if (ab.loading && !gwActive) {
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead">正在检测最新版本…</span></div></div>';
    } else if (gwActive) {
      const stageText = data.stageMessage || "正在执行网关自动升级…";
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>' +
        escHtml(stageText) +
        "</span></span>" +
        (latestVer ? '<span class="mgy-ab-update-meta">v' + escHtml(curVer) + " → v" + escHtml(latestVer) + "</span>" : "") +
        '</div></div><div class="mgy-ab-prog-track"><div class="mgy-ab-prog-fill is-indet"></div></div>';
    } else if (ab.upgradedTo) {
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>网关已成功升级至 v' +
        escHtml(ab.upgradedTo) +
        '</span></span></div><div class="mgy-ab-update-actions"><button data-ab-reload type="button" class="btn btn-secondary btn-sm">刷新工作台</button></div></div>';
    } else if (ab.error || data.checkError) {
      const errMsg = ab.error || data.checkError;
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-err">检测或升级遇到问题</span><span class="mgy-ab-update-meta">' +
        escHtml(errMsg) +
        '</span></div><div class="mgy-ab-update-actions"><a class="mgy-ab-ext-text-link" href="' +
        escHtml(releaseUrl) +
        '" target="_blank" rel="noopener noreferrer">前往发布页' +
        extArrowSvg +
        '</a><button data-ab-check type="button" class="btn btn-secondary btn-sm">重试</button></div></div>';
    } else if (gwUpdateAvail) {
      const canSelf = data.canSelfUpdate !== false;
      const runCnt = Number(data.runningCount || 0);
      let actionHtml = "";
      if (!canSelf) {
        actionHtml =
          '<a class="btn btn-primary btn-sm" href="' + escHtml(releaseUrl) + '" target="_blank" rel="noopener noreferrer">下载新版' + extArrowSvg + "</a>";
      } else if (ab.confirmApply) {
        actionHtml =
          '<span class="mgy-ab-update-meta">当前有 ' +
          runCnt +
          ' 个任务运行中</span><button data-ab-cancel type="button" class="btn btn-secondary btn-sm">取消</button><button data-ab-apply type="button" class="btn btn-primary btn-sm">确认升级并重启</button>';
      } else {
        actionHtml =
          '<a class="mgy-ab-ext-text-link" href="' +
          escHtml(releaseUrl) +
          '" target="_blank" rel="noopener noreferrer">更新日志' +
          extArrowSvg +
          '</a><button data-ab-apply type="button" class="btn btn-primary btn-sm">立即升级网关</button>';
      }
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead is-accent"><span class="mgy-ab-dot"></span><span>发现网关新版本 v' +
        escHtml(latestVer) +
        '</span></span><span class="mgy-ab-update-meta">' +
        escHtml(canSelf ? "支持一键自动热升级并无感重启" : data.cannotUpdateReason || "请前往发布页手动升级") +
        escHtml(publishedAt) +
        '</span></div><div class="mgy-ab-update-actions">' +
        actionHtml +
        "</div></div>";
    } else {
      gwRowHtml =
        '<div class="mgy-ab-update-row"><div class="mgy-ab-update-info"><span class="mgy-ab-update-lead"><span class="mgy-ab-dot" style="color:var(--accent);"></span><span>网关已是最新版本 v' +
        escHtml(curVer) +
        '</span></span><span class="mgy-ab-update-meta">支持 PC 网关自动热升级与移动端互联' +
        escHtml(publishedAt) +
        '</span></div><div class="mgy-ab-update-actions"><a class="mgy-ab-ext-text-link" href="' +
        escHtml(releaseUrl) +
        '" target="_blank" rel="noopener noreferrer">版本发布' +
        extArrowSvg +
        "</a></div></div>";
    }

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

    mount.innerHTML =
      '<div class="mgy-ab-hero-card">' +
      '<div class="mgy-ab-hero-top">' +
      '<div class="mgy-ab-hero-left">' +
      '<span class="mgy-ab-logo-box"><img src="/icons/icon.svg?v=6" alt="AnGe-Gravity" /></span>' +
      '<div style="min-width:0;">' +
      '<div class="mgy-ab-title-row">' +
      '<span class="mgy-ab-title">AnGe-Gravity</span>' +
      '<span class="mgy-ab-pill">v' + escHtml(curVer) + "</span>" +
      '<span class="mgy-ab-pill teal"><span class="mgy-ab-dot"></span><span>Gateway 在线 · ' + escHtml(state.port) + "</span></span>" +
      "</div>" +
      '<div class="mgy-ab-sub">Antigravity &amp; ChatGPT 多端工作台网关 · 桌面端、PWA 与原生客户端互联</div>' +
      "</div></div>" +
      '<div class="mgy-ab-hero-actions">' +
      '<a class="btn btn-secondary btn-sm" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">' +
      githubSvg +
      "<span>GitHub 仓库</span></a>" +
      "</div></div>" +
      '<div class="mgy-ab-update-strip">' + gwRowHtml + "</div>" +
      '<div class="mgy-ab-community">' +
      '<a class="mgy-ab-chip" href="https://github.com/liandu2024/AnGe-Antigravity" target="_blank" rel="noopener noreferrer">' + githubSvg + "<span>liandu2024/AnGe-Antigravity</span>" + extArrowSvg + "</a>" +
      '<a class="mgy-ab-chip" href="https://www.youtube.com/@Ange-Digital-Life" target="_blank" rel="noopener noreferrer"><span>YouTube 频道</span>' + extArrowSvg + "</a>" +
      '<a class="mgy-ab-chip" href="https://t.me/angeworld2024" target="_blank" rel="noopener noreferrer"><span>安格视界 TG 群</span>' + extArrowSvg + "</a>" +
      '<a class="mgy-ab-chip" href="https://github.com/liandu2024/AnGe-Antigravity/issues" target="_blank" rel="noopener noreferrer"><span>反馈与建议</span>' + extArrowSvg + "</a>" +
      "</div></div>" +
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

    const retryBtn = mount.querySelector("[data-ab-check]");
    if (retryBtn) retryBtn.addEventListener("click", () => fetchAboutUpdateStatus(true));
    const applyBtn = mount.querySelector("[data-ab-apply]");
    if (applyBtn) applyBtn.addEventListener("click", applyGatewaySelfUpdate);
    const cancelBtn = mount.querySelector("[data-ab-cancel]");
    if (cancelBtn) {
      cancelBtn.addEventListener("click", () => {
        state.about.confirmApply = false;
        renderAboutTab();
      });
    }
    const reloadBtn = mount.querySelector("[data-ab-reload]");
    if (reloadBtn) {
      reloadBtn.addEventListener("click", () => {
        if (window.parent && window.parent !== window) {
          try { window.parent.location.reload(); return; } catch (_) {}
        }
        window.location.reload();
      });
    }
  }

  // ---- Bootstrap ----
  async function bootstrap() {
    try {
      const st = await apiRequest("/api/v1/admin/status");
      state.initialized = !!st.initialized;
      state.authenticated = !!st.authenticated;
      state.setupAllowed = st.setup_allowed !== false;
      state.port = st.port || 58900;
      state.version = st.version || "";
      state.gatewayName = st.gateway_name || "";
      state.statusLoaded = true;

      if ($("status-badge-text")) $("status-badge-text").textContent = "在线 · " + state.port;
      notifyParentMeta();

      if ($("view-loading")) $("view-loading").classList.add("hidden");
      if ($("view-console")) $("view-console").classList.remove("hidden");

      if (typeof window !== "undefined" && window.AgyUIPrefs && typeof window.AgyUIPrefs.init === "function") {
        window.AgyUIPrefs.init().then(() => syncAppearanceCardUI()).catch(() => {});
      }
      syncAppearanceCardUI();
      syncSystemTabUI();

      const initialHashTab = normalizeTabName((window.location && window.location.hash) || "");
      setActiveGatewayTab(initialHashTab, { updateHash: false });

      if (!state.initialized && state.setupAllowed === false && PROTECTED_TABS.has(state.activeTab)) {
        showToast(
          "出于安全限制，请在本机或私网直连地址（例如 http:" +
            "//127.0.0.1:" +
            state.port +
            "/admin）完成首次密码初始化后再通过反向代理登录。",
          true
        );
      }

      if (state.authenticated) {
        await loadConsoleData(true);
      }
    } catch (err) {
      showToast("无法连接到网关服务：" + err.message, true);
    }
  }

  function applyHashNavigation() {
    if (typeof window === "undefined" || !window.location) return;
    const h = String(window.location.hash || "").trim();
    if (!h) return;
    setActiveGatewayTab(normalizeTabName(h), { updateHash: false });
  }

  function bindEvents() {
    // Sidebar + Mobile pills tab navigation
    const handleTabClick = (e) => {
      const btn = e.target && e.target.closest ? e.target.closest("[data-gw-tab]") : null;
      if (!btn) return;
      setActiveGatewayTab(btn.getAttribute("data-gw-tab"));
    };
    if ($("admin-nav-wrap")) $("admin-nav-wrap").addEventListener("click", handleTabClick);
    if ($("admin-mobile-pills")) $("admin-mobile-pills").addEventListener("click", handleTabClick);

    // Password eye toggle + one-click copy across all 6 password inputs
    ["setup-password", "setup-confirm", "login-password", "cur-pwd", "new-pwd", "new-pwd-confirm"].forEach((id) => {
      const input = $(id);
      if (!input) return;
      input.addEventListener("input", () => syncPasswordFieldControls(id));
    });

    document.querySelectorAll("[data-toggle-pwd]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.getAttribute("data-toggle-pwd");
        const input = $(id);
        if (!input) return;
        input.type = input.type === "password" ? "text" : "password";
        syncPasswordFieldControls(id);
      });
    });

    document.querySelectorAll("[data-copy-pwd]").forEach((btn) => {
      btn.addEventListener("click", async () => {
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
      });
    });

    if ($("setup-password")) $("setup-password").addEventListener("input", updateSetupMatchUI);
    if ($("setup-confirm")) $("setup-confirm").addEventListener("input", updateSetupMatchUI);

    if ($("setup-form")) {
      $("setup-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const pwd = ($("setup-password") && $("setup-password").value) || "";
        const confirm = ($("setup-confirm") && $("setup-confirm").value) || "";
        if (pwd.length < 4) {
          showToast("密码长度至少需要 4 位", true);
          if ($("setup-password")) $("setup-password").focus();
          return;
        }
        if (pwd !== confirm) {
          showToast("两次输入的密码不一致", true);
          if ($("setup-confirm")) $("setup-confirm").focus();
          return;
        }
        const btn = $("setup-submit-btn");
        if (btn) btn.disabled = true;
        try {
          await apiRequest("/api/v1/admin/setup", {
            method: "POST",
            body: { password: pwd, confirm_password: confirm },
          });
          showToast("管理密码已初始化");
          await bootstrap();
        } catch (err) {
          showToast(err.message, true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    if ($("login-form")) {
      $("login-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const pwd = ($("login-password") && $("login-password").value) || "";
        if (!pwd) {
          showToast("请输入管理密码", true);
          if ($("login-password")) $("login-password").focus();
          return;
        }
        const btn = $("login-submit-btn");
        if (btn) btn.disabled = true;
        try {
          await apiRequest("/api/v1/admin/login", {
            method: "POST",
            body: { password: pwd },
          });
          if ($("login-password")) $("login-password").value = "";
          resetPasswordFieldControls(["login-password"]);
          showToast("已解锁网关管理");
          await bootstrap();
        } catch (err) {
          showToast(err.message, true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    const doLogout = async () => {
      try {
        await apiRequest("/api/v1/admin/logout", { method: "POST" });
        adminSessionToken = "";
        state.authenticated = false;
        if (state.countdownTimer) clearInterval(state.countdownTimer);
        showToast("已退出网关管理会话");
        await bootstrap();
      } catch (err) {
        showToast(err.message, true);
      }
    };
    if ($("logout-btn")) $("logout-btn").addEventListener("click", doLogout);
    if ($("security-logout-btn")) $("security-logout-btn").addEventListener("click", doLogout);

    if ($("embed-close-btn")) $("embed-close-btn").addEventListener("click", requestEmbedClose);
    if ($("gate-embed-close-btn")) $("gate-embed-close-btn").addEventListener("click", requestEmbedClose);

    // Engines
    if ($("recheck-engines-btn")) $("recheck-engines-btn").addEventListener("click", handleRecheckPreflight);
    if ($("toggle-engine-antigravity")) $("toggle-engine-antigravity").addEventListener("click", () => handleEngineToggleClick("antigravity"));
    if ($("toggle-engine-chatgpt")) $("toggle-engine-chatgpt").addEventListener("click", () => handleEngineToggleClick("chatgpt"));
    if ($("switch-sole-antigravity-btn")) {
      $("switch-sole-antigravity-btn").addEventListener("click", () => handleEngineToggleClick("antigravity", { switchSole: true }));
    }
    if ($("switch-sole-chatgpt-btn")) {
      $("switch-sole-chatgpt-btn").addEventListener("click", () => handleEngineToggleClick("chatgpt", { switchSole: true }));
    }
    document.querySelectorAll("[data-default-engine]").forEach((btn) => {
      btn.addEventListener("click", () => handleDefaultEngineChange(btn.getAttribute("data-default-engine")));
    });

    // Takeover / Revoke modal
    if ($("chatgpt-takeover-btn")) $("chatgpt-takeover-btn").addEventListener("click", () => toggleTakeoverModal(true));
    if ($("close-takeover-modal-btn")) $("close-takeover-modal-btn").addEventListener("click", () => toggleTakeoverModal(false));
    if ($("cancel-takeover-modal-btn")) $("cancel-takeover-modal-btn").addEventListener("click", () => toggleTakeoverModal(false));
    if ($("confirm-takeover-modal-btn")) $("confirm-takeover-modal-btn").addEventListener("click", handleConfirmTakeover);
    if ($("takeover-confirm-modal")) {
      $("takeover-confirm-modal").addEventListener("click", (e) => {
        if (e.target === $("takeover-confirm-modal")) toggleTakeoverModal(false);
      });
    }

    // QR Pairing
    if ($("mode-compat-btn")) $("mode-compat-btn").addEventListener("click", () => generateQR("compat"));
    if ($("mode-e2ee-btn")) $("mode-e2ee-btn").addEventListener("click", () => generateQR("e2ee"));
    if ($("regen-qr-btn")) $("regen-qr-btn").addEventListener("click", () => generateQR(state.qrMode));
    if ($("expired-refresh-btn")) $("expired-refresh-btn").addEventListener("click", () => generateQR(state.qrMode));
    if ($("copy-uri-btn")) $("copy-uri-btn").addEventListener("click", () => copyText(state.currentPair && state.currentPair.uri, $("copy-uri-btn"), "已复制"));
    if ($("copy-code-btn")) $("copy-code-btn").addEventListener("click", () => copyText(state.currentPair && state.currentPair.code, $("copy-code-btn"), "已复制"));
    if ($("open-zoom-btn")) $("open-zoom-btn").addEventListener("click", () => toggleFullscreenModal(true));
    if ($("qr-canvas-trigger")) {
      $("qr-canvas-trigger").addEventListener("click", () => toggleFullscreenModal(true));
      $("qr-canvas-trigger").addEventListener("keydown", (e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          toggleFullscreenModal(true);
        }
      });
    }
    if ($("close-zoom-btn")) $("close-zoom-btn").addEventListener("click", () => toggleFullscreenModal(false));
    if ($("fullscreen-qr-modal")) {
      $("fullscreen-qr-modal").addEventListener("click", (e) => {
        if (e.target === $("fullscreen-qr-modal")) toggleFullscreenModal(false);
      });
    }

    // Network
    if ($("auto-wan-btn")) {
      $("auto-wan-btn").addEventListener("click", async () => {
        const origin = browserPublicOrigin();
        if (origin) {
          if ($("wan-input")) $("wan-input").value = origin;
          updateQRCaption();
          showToast("已填入当前访问的反向代理地址：" + origin);
          return;
        }
        try {
          const cfg = await apiRequest("/api/v1/admin/config");
          const detected = cfg.detected_public_url || "";
          if (detected) {
            if ($("wan-input")) $("wan-input").value = detected;
            updateQRCaption();
            showToast("已获取本机已配置的反向代理地址");
          } else {
            showToast("当前经本机私网访问且未探测到反代域名，请手动填写或通过反代域名打开本页", true);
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
    if ($("lan-input")) {
      $("lan-input").addEventListener("input", () => {
        highlightActiveLanChip($("lan-input").value);
        updateQRCaption();
      });
    }
    if ($("wan-input")) $("wan-input").addEventListener("input", updateQRCaption);
    if ($("config-form")) {
      $("config-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const btn = $("save-config-btn");
        if (btn) btn.disabled = true;
        try {
          const saved = await apiRequest("/api/v1/admin/config", {
            method: "POST",
            body: buildConfigPostBody(),
          });
          applyEnginesSnapshot(saved.engines, saved.preflight);
          showToast("网络地址配置已保存并热生效");
          await generateQR(state.qrMode);
        } catch (err) {
          if (err.status === 401) {
            await bootstrap();
            return;
          }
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
          if (!res || !res.ok) {
            showToast((res && res.error) || "保存主题模式失败", true);
            return;
          }
          notifyParentUpdated("ui-preferences", { appTheme: nextTheme });
        }
      });
    }
    if ($("admin-radius-presets")) {
      $("admin-radius-presets").addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-radius-preset]") : null;
        if (!btn) return;
        persistAdminRadius(Number(btn.getAttribute("data-radius-preset")), 0);
      });
    }
    if ($("admin-radius-dec-btn")) {
      $("admin-radius-dec-btn").addEventListener("click", () => {
        const cur = window.AgyUIPrefs ? window.AgyUIPrefs.getState().globalCornerRadius : 18;
        persistAdminRadius(clampAdminRadius(cur - 1), 160);
      });
    }
    if ($("admin-radius-inc-btn")) {
      $("admin-radius-inc-btn").addEventListener("click", () => {
        const cur = window.AgyUIPrefs ? window.AgyUIPrefs.getState().globalCornerRadius : 18;
        persistAdminRadius(clampAdminRadius(cur + 1), 160);
      });
    }
    if ($("admin-radius-reset-btn")) {
      $("admin-radius-reset-btn").addEventListener("click", () => persistAdminRadius(18, 0));
    }
    if ($("admin-radius-input")) {
      $("admin-radius-input").addEventListener("input", () => {
        const rawStr = String($("admin-radius-input").value || "").trim();
        if (!rawStr) return;
        const parsed = parseInt(rawStr, 10);
        if (!Number.isNaN(parsed)) persistAdminRadius(clampAdminRadius(parsed), 180);
      });
      $("admin-radius-input").addEventListener("change", () => {
        const parsed = parseInt(String($("admin-radius-input").value || ""), 10);
        const cur = window.AgyUIPrefs ? window.AgyUIPrefs.getState().globalCornerRadius : 18;
        const next = Number.isNaN(parsed) ? cur : clampAdminRadius(parsed);
        $("admin-radius-input").value = String(next);
        persistAdminRadius(next, 0);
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
          if (Number.isNaN(mins)) return;
          if (window.AgyUIPrefs && typeof window.AgyUIPrefs.savePrefs === "function") {
            const res = await window.AgyUIPrefs.savePrefs({ completedTaskDismissMinutes: mins });
            syncAppearanceCardUI();
            if (!res || !res.ok) {
              showToast((res && res.error) || "保存任务保留时间失败", true);
              return;
            }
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
          if (!res || !res.ok) {
            showToast((res && res.error) || "保存发送快捷键失败", true);
            return;
          }
          notifyParentUpdated("ui-prefs", { sendMessageShortcut: nextShortcut });
        }
      });
    }

    // System: Notifications & File Limits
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
        } catch (_) {
          showToast("请求通知权限失败", true);
        }
      });
    }
    if ($("sys-notif-test-btn")) {
      $("sys-notif-test-btn").addEventListener("click", () => {
        notifyParentUpdated("notif-test", {});
        if (typeof window !== "undefined" && "Notification" in window && Notification.permission === "granted") {
          try {
            new Notification("AnGe-Gravity 测试提醒", {
              body: "提醒通道工作正常，后台任务完成或需要审批时会第一时间通知您。",
            });
          } catch (_) {}
        }
        showToast("已发送测试提醒");
      });
    }
    if ($("sys-upload-limit-select") && window.AgySelect && typeof window.AgySelect.mount === "function") {
      uploadLimitSelectCtrl = window.AgySelect.mount($("sys-upload-limit-select"), {
        options: buildLimitOptions(UPLOAD_LIMIT_VALUES, state.fileLimits.maxUploadMB, true),
        value: String(state.fileLimits.maxUploadMB),
        minWidth: 168,
        align: "end",
        onChange: (nextVal) => {
          const mb = parseInt(String(nextVal), 10);
          if (!Number.isNaN(mb)) saveFileLimitsPatch({ maxUploadMB: mb });
        },
      });
    }
    if ($("sys-preview-limit-select") && window.AgySelect && typeof window.AgySelect.mount === "function") {
      previewLimitSelectCtrl = window.AgySelect.mount($("sys-preview-limit-select"), {
        options: buildLimitOptions(PREVIEW_LIMIT_VALUES, state.fileLimits.maxPreviewMB, false),
        value: String(state.fileLimits.maxPreviewMB),
        minWidth: 168,
        align: "end",
        onChange: (nextVal) => {
          const mb = parseInt(String(nextVal), 10);
          if (!Number.isNaN(mb)) saveFileLimitsPatch({ maxPreviewMB: mb });
        },
      });
    }
    if ($("sys-download-limit-select") && window.AgySelect && typeof window.AgySelect.mount === "function") {
      downloadLimitSelectCtrl = window.AgySelect.mount($("sys-download-limit-select"), {
        options: buildLimitOptions(DOWNLOAD_LIMIT_VALUES, state.fileLimits.maxDownloadMB, true),
        value: String(state.fileLimits.maxDownloadMB),
        minWidth: 168,
        align: "end",
        onChange: (nextVal) => {
          const mb = parseInt(String(nextVal), 10);
          if (!Number.isNaN(mb)) saveFileLimitsPatch({ maxDownloadMB: mb });
        },
      });
    }

    // Security: Change Password Form
    if ($("change-password-form")) {
      $("change-password-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const current_password = ($("cur-pwd") && $("cur-pwd").value) || "";
        const new_password = ($("new-pwd") && $("new-pwd").value) || "";
        const confirm_password = ($("new-pwd-confirm") && $("new-pwd-confirm").value) || "";

        if (!current_password) {
          showToast("请输入当前管理密码", true);
          if ($("cur-pwd")) $("cur-pwd").focus();
          return;
        }
        if (new_password.length < 4) {
          showToast("新密码长度至少需要 4 位", true);
          if ($("new-pwd")) $("new-pwd").focus();
          return;
        }
        if (new_password !== confirm_password) {
          showToast("两次输入的新密码不一致", true);
          if ($("new-pwd-confirm")) $("new-pwd-confirm").focus();
          return;
        }
        const btn = $("submit-pwd-modal-btn");
        if (btn) btn.disabled = true;
        try {
          await apiRequest("/api/v1/admin/password", {
            method: "POST",
            body: { current_password, new_password, confirm_password },
          });
          $("change-password-form").reset();
          resetPasswordFieldControls(["cur-pwd", "new-pwd", "new-pwd-confirm"]);
          showToast("管理密码已更新，并已保持当前登录状态");
        } catch (err) {
          showToast(err.message, true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    // About: header check update button
    if ($("about-check-update-btn")) {
      $("about-check-update-btn").addEventListener("click", () => fetchAboutUpdateStatus(true));
    }

    // Escape key & cross-frame messages
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        const hadOpenInnerModal =
          !($("fullscreen-qr-modal") && $("fullscreen-qr-modal").classList.contains("hidden")) ||
          !($("takeover-confirm-modal") && $("takeover-confirm-modal").classList.contains("hidden"));
        toggleFullscreenModal(false);
        toggleTakeoverModal(false);
        if (!hadOpenInnerModal && isEmbedMode) requestEmbedClose();
      }
    });

    if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
      window.addEventListener("hashchange", applyHashNavigation);
      window.addEventListener("resize", updateNavIndicator);
      window.addEventListener("message", (ev) => {
        if (!ev || !ev.data || typeof ev.data !== "object") return;
        if (window.location && window.location.origin && ev.origin && ev.origin !== window.location.origin) return;
        const msg = ev.data;
        if (msg.type === "mgy:admin-navigate" && msg.tab) {
          setActiveGatewayTab(msg.tab, { updateHash: false });
        } else if (msg.type === "mgy:sync-theme" && msg.theme && window.AgyUIPrefs) {
          window.AgyUIPrefs.applyTheme(msg.theme, { skipStorage: true });
          syncAppearanceCardUI();
        } else if (msg.type === "mgy:sync-radius" && typeof msg.radius === "number" && window.AgyUIPrefs) {
          window.AgyUIPrefs.applyRadius(msg.radius, { skipStorage: true });
          syncAppearanceCardUI();
        }
      });
    }
  }

  document.addEventListener("DOMContentLoaded", () => {
    if (document.documentElement) {
      if (isEmbedMode) document.documentElement.classList.add("is-embed");
      if (isUnifiedEmbedMode) document.documentElement.classList.add("is-unified-embed");
    }
    installAdminSessionFetchHook();
    if (typeof window !== "undefined" && window.AgyUIPrefs && typeof window.AgyUIPrefs.init === "function") {
      if (typeof window.AgyUIPrefs.subscribe === "function") {
        window.AgyUIPrefs.subscribe(() => syncAppearanceCardUI());
      }
      window.AgyUIPrefs.init();
    }
    if (typeof window !== "undefined" && window.AgyTooltip && typeof window.AgyTooltip.install === "function") {
      window.AgyTooltip.install();
    }
    bindEvents();
    syncAppearanceCardUI();
    syncSystemTabUI();
    bootstrap();
  });
})();
