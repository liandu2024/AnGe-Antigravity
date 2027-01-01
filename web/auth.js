(function () {
  "use strict";

  function $(id) {
    return document.getElementById(id);
  }

  function showToast(msg, isError) {
    if (window.AgyToast && typeof window.AgyToast.show === "function") {
      window.AgyToast.show("toast-container", msg, isError ? "error" : "success");
    }
  }

  function getSearchParam(key) {
    try {
      return new URLSearchParams(window.location.search || "").get(key) || "";
    } catch (_) {
      return "";
    }
  }

  function safeNextURL(raw) {
    const val = String(raw || "").trim();
    if (!val.startsWith("/") || val.startsWith("//") || /[\\\r\n\t]/.test(val)) return "";
    try {
      const dest = new URL(val, window.location.origin);
      if (dest.origin !== window.location.origin || dest.pathname.startsWith("//") ||
          /^\/(auth|login)(?:\/|$)/.test(dest.pathname)) return "";
      // On an HTTP redirect the original fragment is inherited by the login URL.
      return dest.pathname + dest.search + (dest.hash || window.location.hash || "");
    } catch (_) {
      return "";
    }
  }

  function resolveLandingURL(hasAccess) {
    const requested = safeNextURL(getSearchParam("next"));
    // Personal settings remain available while waiting for workbench access.
    if (/^\/admin\/?(?:[?#]|$)/.test(requested)) return requested;
    // The gateway selects among local and Hub engines, honoring the device preference.
    return hasAccess ? requested || "/" : "";
  }

  function notifyAccountChange() {
    try { window.localStorage.setItem("agy_account_changed_v2", String(Date.now())); } catch (_) {}
  }

  function finishSignIn(user, hasAccess, changed = false) {
    if (!user) throw new Error("未取得登录信息，请重新登录");
    if (changed) notifyAccountChange();
    const target = resolveLandingURL(hasAccess);
    if (target) window.location.replace(target);
    else {
      renderPendingView(user);
      if (changed) showToast("登录成功，等待管理员分配权限");
    }
  }

  async function apiRequest(path, options) {
    const opts = Object.assign({ credentials: "same-origin" }, options || {});
    const headers = Object.assign({}, opts.headers || {});
    if (opts.body && typeof opts.body === "object") {
      headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    opts.headers = headers;
    const resp = await fetch(path, opts);
    let data = null;
    try {
      data = await resp.json();
    } catch (_) {}
    if (!resp.ok) {
      const errMsg = (data && (data.message || data.error)) || ("请求失败 (" + resp.status + ")");
      const err = new Error(errMsg);
      err.status = resp.status;
      err.code = data && data.code ? data.code : "";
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
    if (copyBtn) {
      copyBtn.classList.toggle("hidden", !hasValue);
    }
  }

  function updateSetupMatchUI() {
    const pwd = ($("setup-password") && $("setup-password").value) || "";
    const confirm = ($("setup-confirm") && $("setup-confirm").value) || "";
    const countEl = $("setup-char-count");
    const confirmInput = $("setup-confirm");
    if (countEl) {
      countEl.textContent = pwd.length + " / 8+";
      countEl.style.color = pwd.length >= 8 ? "var(--accent)" : "var(--ink-muted)";
    }
    if (!confirmInput) return;
    confirmInput.classList.remove("input-valid", "input-error");
    if (!confirm || pwd.length < 8) return;
    confirmInput.classList.add(pwd === confirm ? "input-valid" : "input-error");
  }

  function showView(name) {
    ["view-loading", "view-setup", "view-login", "view-pending"].forEach((id) => {
      const el = $(id);
      if (el) el.classList.toggle("hidden", id !== "view-" + name);
    });
    const hosts = $("native-hosts-btn");
    const card = $("view-" + name);
    if (hosts && card && canOpenHostManager()) {
      card.insertBefore(hosts, card.querySelector("footer"));
      hosts.classList.remove("hidden");
    }
    if (name === "setup") {
      document.title = "首次初始化 · AnGe-Gravity";
      if ($("setup-password")) $("setup-password").focus();
    } else if (name === "login") {
      document.title = "登录 · AnGe-Gravity";
      if ($("login-username")) $("login-username").focus();
    } else if (name === "pending") {
      document.title = "等待分配权限 · AnGe-Gravity";
    }
  }

  function renderPendingView(user) {
    const name = (user && (user.display_name || user.username)) || "用户";
    const initial = name.trim().slice(0, 1).toUpperCase() || "U";
    if ($("pending-avatar")) $("pending-avatar").textContent = initial;
    if ($("pending-display-name")) $("pending-display-name").textContent = name;
    const subParts = [];
    if (user && user.username) subParts.push("@" + user.username);
    if (user && user.email) subParts.push(user.email);
    if ($("pending-subline")) $("pending-subline").textContent = subParts.join(" · ") || "已登录账号";
    const badge = $("pending-source-tag");
    if (badge) {
      badge.textContent = user && user.oidc_bound ? "OIDC" : "本地账号";
    }
    showView("pending");
  }

  function showAuthErrorFromQuery() {
    const code = getSearchParam("auth_error");
    if (!code) return;
    const field = getSearchParam("conflict_field");
    let msg = "";
    switch (code) {
      case "oidc_conflict":
        msg = "该 OIDC 账号的" + (field === "email" ? "邮箱" : "用户名") + "已被现有账号占用，已拒绝自动合并。请联系管理员或先登录后手动绑定 OIDC。";
        break;
      case "oidc_disabled":
      case "oidc_not_configured":
        msg = "管理员尚未启用 OIDC 登录";
        break;
      case "oidc_pending_limit":
      case "oidc_pending_cap":
        msg = "待审批 OIDC 新账号数量已达上限，请联系管理员清理或直接创建账号";
        break;
      case "user_disabled":
        msg = "当前账号已被管理员停用，无法登录";
        break;
      case "oidc_bind_conflict":
        msg = "该外部 OIDC 身份已绑定至其他账号";
        break;
      default:
        msg = "单点登录失败，请稍后重试或改用本地账号登录";
        break;
    }
    showToast(msg, true);
    try {
      const u = new URL(window.location.href);
      u.searchParams.delete("auth_error");
      u.searchParams.delete("auth_message");
      u.searchParams.delete("conflict_field");
      window.history.replaceState({}, "", u.toString());
    } catch (_) {}
  }

  function nativePlatform() {
    if (window.webkit?.messageHandlers?.agyNative) return "ios";
    if (typeof window.AgyNative?.startOidcLogin === "function") return "android";
    return "web";
  }

  function canOpenHostManager() {
    return typeof window.__AGY_NATIVE_OPEN_HOSTS__ === "function" ||
      typeof window.AgyNative?.openHostManager === "function" ||
      !!window.webkit?.messageHandlers?.agyNative;
  }

  function openHostManager() {
    if (typeof window.__AGY_NATIVE_OPEN_HOSTS__ === "function") window.__AGY_NATIVE_OPEN_HOSTS__();
    else if (window.webkit?.messageHandlers?.agyNative) window.webkit.messageHandlers.agyNative.postMessage({ type: "openHosts" });
    else if (typeof window.AgyNative?.openHostManager === "function") window.AgyNative.openHostManager();
  }

  async function bootstrap() {
    showAuthErrorFromQuery();
    try {
      const status = await apiRequest("/api/v1/auth/status", { method: "GET" });

      if (!status.initialized) {
        showView("setup");
        return;
      }

      if ($("login-gateway-meta")) {
        $("login-gateway-meta").textContent = status.gateway_name
          ? status.gateway_name
          : "网关在线";
      }

      if (status.authenticated) {
        try {
          const me = await apiRequest("/api/v1/auth/me", { method: "GET" });
          finishSignIn(me.user, me.has_any_access);
          return;
        } catch (err) {
          if (err.status !== 401) throw err;
        }
      }

      const oidcBlock = $("oidc-login-block");
      if (oidcBlock) {
        const oidcEnabled = !!status.oidc_enabled;
        oidcBlock.classList.toggle("hidden", !oidcEnabled);
        if (oidcEnabled && $("oidc-login-label")) {
          const display = status.oidc_display_name || "OIDC";
          $("oidc-login-label").textContent = "使用 " + display + " 登录";
        }
      }
      showView("login");
    } catch (err) {
      showView("login");
      showToast((err && err.message) || "无法连接网关认证服务", true);
    }
  }

  // Mobile native WebView OIDC callback bridge:
  // iOS ASWebAuthenticationSession / Android Chrome Custom Tabs invokes this with the single-use code + PKCE verifier.
  window.__agyCompleteMobileOidc = async function (code, codeVerifier) {
    try {
      const res = await apiRequest("/api/v1/auth/mobile-exchange", {
        method: "POST",
        body: { code: String(code || ""), code_verifier: String(codeVerifier || ""), client_type: nativePlatform() },
      });
      const user = res && res.user;
      finishSignIn(user, user?.has_any_access, true);
    } catch (err) {
      showToast((err && err.message) || "移动端 OIDC 换取会话失败", true);
    }
  };

  function bindEvents() {
    window.addEventListener("storage", (event) => {
      if (event.key === "agy_account_changed_v2") window.location.reload();
    });
    $("native-hosts-btn")?.addEventListener("click", openHostManager);
    document.addEventListener("click", async (e) => {
      const toggleBtn = e.target && e.target.closest ? e.target.closest("[data-toggle-pwd]") : null;
      if (toggleBtn) {
        const id = toggleBtn.getAttribute("data-toggle-pwd");
        const input = $(id);
        if (input) {
          input.type = input.type === "password" ? "text" : "password";
          syncPasswordFieldControls(id);
          input.focus();
        }
        return;
      }
      const copyBtn = e.target && e.target.closest ? e.target.closest("[data-copy-pwd]") : null;
      if (copyBtn) {
        const id = copyBtn.getAttribute("data-copy-pwd");
        const input = $(id);
        if (input && input.value) {
          try {
            await writeClipboardRaw(input.value);
            showToast("密码已复制到剪贴板");
          } catch (_) {
            showToast("复制失败，请手动选中复制", true);
          }
        }
      }
    });

    ["setup-password", "setup-confirm", "login-password"].forEach((id) => {
      const el = $(id);
      if (!el) return;
      el.addEventListener("input", () => {
        syncPasswordFieldControls(id);
        if (id === "setup-password" || id === "setup-confirm") {
          updateSetupMatchUI();
        }
      });
    });

    if ($("setup-form")) {
      $("setup-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const password = ($("setup-password") && $("setup-password").value) || "";
        const confirm_password = ($("setup-confirm") && $("setup-confirm").value) || "";
        if (password.length < 8) {
          showToast("管理员密码长度至少需要 8 位", true);
          if ($("setup-password")) $("setup-password").focus();
          return;
        }
        if (password !== confirm_password) {
          showToast("两次输入的密码不一致", true);
          if ($("setup-confirm")) $("setup-confirm").focus();
          return;
        }
        const btn = $("setup-submit-btn");
        if (btn) btn.disabled = true;
        try {
          const res = await apiRequest("/api/v1/auth/setup", {
            method: "POST",
            body: { password, confirm_password, client_type: nativePlatform() },
          });
          showToast("管理员密码初始化成功，正在进入…");
          finishSignIn(res?.user, true, true);
        } catch (err) {
          showToast((err && err.message) || "初始化失败", true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    if ($("login-form")) {
      $("login-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        const username = ($("login-username") && $("login-username").value.trim()) || "";
        const password = ($("login-password") && $("login-password").value) || "";
        if (!username) {
          showToast("请输入用户名", true);
          if ($("login-username")) $("login-username").focus();
          return;
        }
        if (!password) {
          showToast("请输入密码", true);
          if ($("login-password")) $("login-password").focus();
          return;
        }
        const btn = $("login-submit-btn");
        if (btn) btn.disabled = true;
        try {
          const res = await apiRequest("/api/v1/auth/login", {
            method: "POST",
            body: { username, password, client_type: nativePlatform() },
          });
          const user = res && res.user;
          finishSignIn(user, user?.has_any_access, true);
        } catch (err) {
          showToast((err && err.message) || "用户名或密码错误", true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    if ($("oidc-login-btn")) {
      $("oidc-login-btn").addEventListener("click", () => {
        const next = safeNextURL(getSearchParam("next"));
        if (nativePlatform() !== "web") {
          const oidcURL = window.location.origin + "/api/v1/auth/oidc/start?client=mobile";
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
            window.webkit.messageHandlers.agyNative.postMessage({
              action: "startOidcLogin",
              url: oidcURL,
            });
            return;
          }
          if (window.AgyNative && typeof window.AgyNative.startOidcLogin === "function") {
            window.AgyNative.startOidcLogin(oidcURL);
            return;
          }
        }
        let url = "/api/v1/auth/oidc/start";
        if (next) url += "?next=" + encodeURIComponent(next);
        window.location.href = url;
      });
    }

    if ($("pending-refresh-btn")) {
      $("pending-refresh-btn").addEventListener("click", async () => {
        const btn = $("pending-refresh-btn");
        if (btn) btn.disabled = true;
        try {
          const me = await apiRequest("/api/v1/auth/me", { method: "GET" });
          const user = me && me.user;
          if (user && me.has_any_access) {
            showToast("权限已生效，正在进入工作台…");
            finishSignIn(user, true);
            return;
          }
          showToast("管理员尚未为您分配权限，请稍后再试", true);
        } catch (err) {
          if (err && err.status === 401) {
            window.location.reload();
            return;
          }
          showToast((err && err.message) || "刷新状态失败", true);
        } finally {
          if (btn) btn.disabled = false;
        }
      });
    }

    if ($("pending-logout-btn")) {
      $("pending-logout-btn").addEventListener("click", async () => {
        const btn = $("pending-logout-btn");
        btn.disabled = true;
        try {
          const result = await apiRequest("/api/v1/auth/logout", { method: "POST" });
          if (!result?.ok || result.authenticated !== false) throw new Error("未确认退出，请重试");
          notifyAccountChange();
          window.location.replace("/auth");
        } catch (err) {
          if (err.status === 401) window.location.replace("/auth");
          else showToast(err.message || "退出登录失败，请重试", true);
        } finally {
          btn.disabled = false;
        }
      });
    }
  }

  document.addEventListener("DOMContentLoaded", () => {
    if (window.AgyTooltip && typeof window.AgyTooltip.install === "function") {
      window.AgyTooltip.install();
    }
    bindEvents();
    bootstrap();
  });
})();
