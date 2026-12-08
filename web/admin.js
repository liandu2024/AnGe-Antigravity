(function () {
  "use strict";

  const state = {
    initialized: false,
    authenticated: false,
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
  };

  function $(id) {
    return document.getElementById(id);
  }

  function showToast(msg, isError) {
    const box = $("toast-container");
    if (!box) return;
    const item = document.createElement("div");
    item.className = "toast" + (isError ? " toast-error" : "");
    item.textContent = msg;
    box.appendChild(item);
    setTimeout(() => {
      item.remove();
    }, 3000);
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
    if (!resp.ok) {
      const err = new Error(data.error || "请求失败 (" + resp.status + ")");
      err.status = resp.status;
      throw err;
    }
    return data;
  }

  function switchView(name) {
    ["view-loading", "view-setup", "view-login", "view-console"].forEach((id) => {
      const el = $(id);
      if (el) el.classList.toggle("hidden", id !== name);
    });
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

  function updateSetupMatchUI() {
    const pwd = $("setup-password").value || "";
    const confirm = $("setup-confirm").value || "";
    const countEl = $("setup-char-count");
    const matchEl = $("setup-match-hint");
    const confirmInput = $("setup-confirm");

    countEl.textContent = pwd.length + " / 4+";
    countEl.style.color = pwd.length >= 4 ? "var(--accent)" : "var(--ink-muted)";

    confirmInput.classList.remove("input-error", "input-valid");
    if (!confirm) {
      matchEl.className = "match-hint";
      matchEl.textContent = "";
      return;
    }
    if (pwd.length < 4) {
      matchEl.className = "match-hint warn";
      matchEl.textContent = "主密码长度尚未达到 4 位";
      return;
    }
    if (pwd === confirm) {
      matchEl.className = "match-hint ok";
      matchEl.textContent = "两次输入密码一致";
      confirmInput.classList.add("input-valid");
    } else {
      matchEl.className = "match-hint err";
      matchEl.textContent = "两次输入的密码不一致";
      confirmInput.classList.add("input-error");
    }
  }

  function setRoutingPreference() {
    state.preferDirect = true;
  }

  function setQrModeUI(mode) {
    state.qrMode = mode === "e2ee" ? "e2ee" : "compat";
    $("mode-compat-btn").classList.toggle("active", state.qrMode === "compat");
    $("mode-e2ee-btn").classList.toggle("active", state.qrMode === "e2ee");
  }

  function highlightActiveLanChip(currentLanValue) {
    const val = (currentLanValue || "").trim();
    document.querySelectorAll(".lan-chip").forEach((chip) => {
      const ip = chip.getAttribute("data-ip") || "";
      chip.classList.toggle("active", ip === val);
    });
  }

  function renderInterfaces(interfaces) {
    const container = $("interface-chips");
    container.textContent = "";
    if (!Array.isArray(interfaces) || interfaces.length === 0) {
      const empty = document.createElement("span");
      empty.className = "mono-meta";
      empty.textContent = "未探测到私有局域网网卡，可手动输入 IP";
      container.appendChild(empty);
      return;
    }
    const currentLan = ($("lan-input").value || "").trim();
    interfaces.forEach((iface) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "lan-chip" + (iface.ip === currentLan ? " active" : "");
      btn.setAttribute("data-ip", iface.ip);

      const dot = document.createElement("span");
      dot.className = "dot " + (iface.ip === currentLan ? "dot-accent" : "dot-muted");
      const label = document.createElement("span");
      label.textContent = iface.name + " · " + iface.ip;

      btn.appendChild(dot);
      btn.appendChild(label);
      btn.addEventListener("click", () => {
        $("lan-input").value = iface.ip;
        highlightActiveLanChip(iface.ip);
        renderInterfaces(state.interfaces);
      });
      container.appendChild(btn);
    });
  }

  function formatRelativeTime(isoStr) {
    if (!isoStr) return "刚刚";
    const t = Date.parse(isoStr);
    if (Number.isNaN(t)) return "未知";
    const sec = Math.max(0, Math.floor((Date.now() - t) / 1000));
    if (sec < 60) return "刚刚活跃";
    if (sec < 3600) return Math.floor(sec / 60) + " 分钟前活跃";
    if (sec < 86400) return Math.floor(sec / 3600) + " 小时前活跃";
    return Math.floor(sec / 86400) + " 天前活跃";
  }

  function createDeviceSVG(platform) {
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("width", "16");
    svg.setAttribute("height", "16");
    svg.setAttribute("viewBox", "0 0 16 16");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "1.5");
    const p = (platform || "").toLowerCase();
    if (p.includes("mac") || p.includes("win") || p.includes("linux") || p.includes("web")) {
      const r = document.createElementNS(ns, "rect");
      r.setAttribute("x", "2"); r.setAttribute("y", "2"); r.setAttribute("width", "12"); r.setAttribute("height", "9"); r.setAttribute("rx", "1");
      const l1 = document.createElementNS(ns, "line");
      l1.setAttribute("x1", "5"); l1.setAttribute("x2", "11"); l1.setAttribute("y1", "14"); l1.setAttribute("y2", "14");
      const l2 = document.createElementNS(ns, "line");
      l2.setAttribute("x1", "8"); l2.setAttribute("x2", "8"); l2.setAttribute("y1", "11"); l2.setAttribute("y2", "14");
      svg.append(r, l1, l2);
    } else {
      const r = document.createElementNS(ns, "rect");
      r.setAttribute("x", "4"); r.setAttribute("y", "2"); r.setAttribute("width", "8"); r.setAttribute("height", "12"); r.setAttribute("rx", "1.5");
      const l = document.createElementNS(ns, "line");
      l.setAttribute("x1", "7.5"); l.setAttribute("x2", "8.5"); l.setAttribute("y1", "11.5"); l.setAttribute("y2", "11.5");
      svg.append(r, l);
    }
    return svg;
  }

  function renderDevices(devices) {
    const list = $("devices-list");
    const countPill = $("device-count-pill");
    const items = Array.isArray(devices) ? devices : [];
    state.devices = items;
    countPill.textContent = String(items.length);
    list.textContent = "";

    if (items.length === 0) {
      const empty = document.createElement("div");
      empty.className = "devices-empty";
      empty.textContent = "暂无已配对设备，使用右侧二维码扫码即可添加手机或平板。";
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
        dot.title = "E2EE 就绪";
        nameLine.appendChild(dot);
      }

      const sub = document.createElement("div");
      sub.className = "device-sub";
      const channelText = dev.e2ee_ready ? "E2EE" : "Direct";
      sub.textContent =
        (dev.platform || "unknown") +
        " · " +
        channelText +
        " · " +
        (dev.last_seen_ip || "-") +
        " · " +
        formatRelativeTime(dev.last_seen_at);

      textBox.append(nameLine, sub);
      info.append(iconBox, textBox);

      const revokeBtn = document.createElement("button");
      revokeBtn.type = "button";
      revokeBtn.className = "btn btn-secondary btn-sm btn-danger-ghost";
      revokeBtn.textContent = "解除配对";
      revokeBtn.addEventListener("click", () => handleRevokeDevice(dev.device_id, dev.device_name || dev.device_id, revokeBtn));

      row.append(info, revokeBtn);
      list.appendChild(row);
    });
  }

  async function handleRevokeDevice(deviceID, deviceName, btn) {
    if (!window.confirm("确定要解除设备「" + deviceName + "」的配对授权吗？")) {
      return;
    }
    btn.disabled = true;
    try {
      const data = await apiRequest("/api/v1/admin/devices/" + encodeURIComponent(deviceID), {
        method: "DELETE",
      });
      renderDevices(data.devices || []);
      showToast("已解除「" + deviceName + "」的配对授权");
    } catch (err) {
      if (err.status === 401) {
        await bootstrap();
        return;
      }
      showToast(err.message, true);
    } finally {
      btn.disabled = false;
    }
  }

  function updateCountdownDisplay() {
    const el = $("countdown-timer");
    const overlay = $("qr-expired-overlay");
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
    const wanVal = ($("wan-input").value || "").trim();
    const lanVal = ($("lan-input").value || "").trim();

    try {
      const data = await apiRequest("/api/v1/admin/pair", {
        method: "POST",
        body: {
          mode: mode,
          public_url: wanVal,
          lan_host: lanVal,
        },
      });
      state.currentPair = data;
      setSafeSVGBody($("main-qr-box"), data.svg);
      setSafeSVGBody($("zoom-qr-box"), data.svg);

      const matrixMeta = data.matrix_size
        ? data.matrix_size + "×" + data.matrix_size + " 模块 · " + (mode === "compat" ? "大格点高兼容" : "含 E2EE 公钥")
        : "矢量黑白高对比";
      $("qr-matrix-meta").textContent = matrixMeta;
      $("zoom-modal-meta").textContent = matrixMeta;
      $("summary-wan").textContent = data.public_url || "— 未配置公网地址";
      $("summary-lan").textContent = data.lan_url || "— 未配置局域网 IP";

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
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        document.execCommand("copy");
        ta.remove();
      }
      const span = btn.querySelector("span");
      const prev = span.textContent;
      span.textContent = okLabel;
      setTimeout(() => {
        span.textContent = prev;
      }, 1500);
    } catch (_) {
      showToast("复制失败，请手动复制", true);
    }
  }

  async function loadConsoleData(refreshQRAfter) {
    const cfg = await apiRequest("/api/v1/admin/config");
    state.port = cfg.port || state.port;
    state.version = cfg.version || state.version;
    state.gatewayName = cfg.gateway_name || state.gatewayName;
    state.interfaces = cfg.interfaces || [];

    $("status-badge-text").textContent =
      "在线 · 端口 " + state.port + (state.version ? " · v" + state.version : "");
    $("lan-port-meta").textContent = "PORT " + state.port;
    if (state.gatewayName) {
      $("gateway-name-pill").textContent = state.gatewayName;
      $("gateway-name-pill").classList.remove("hidden");
    }

    let effectivePublicURL = cfg.public_url || "";
    if (!effectivePublicURL) {
      const originSuggestion = browserPublicOrigin() || cfg.detected_public_url || "";
      if (originSuggestion) {
        effectivePublicURL = originSuggestion;
        $("wan-hint").querySelector("span").textContent =
          "已自动探测建议反向代理地址，确认后点击下方「保存配置并即时生效」即可写入配置";
      }
    }
    $("wan-input").value = effectivePublicURL;
    $("lan-input").value = cfg.lan_host || "";

    setRoutingPreference();
    setQrModeUI(cfg.qr_compat_mode || "compat");
    renderInterfaces(state.interfaces);
    renderDevices(cfg.devices || []);

    if (refreshQRAfter) {
      await generateQR(state.qrMode);
    }
  }

  function toggleFullscreenModal(open) {
    const modal = $("fullscreen-qr-modal");
    modal.classList.toggle("hidden", !open);
  }

  function togglePasswordModal(open) {
    const modal = $("password-modal");
    modal.classList.toggle("hidden", !open);
    if (open) {
      $("change-password-form").reset();
      $("pwd-modal-error").classList.add("hidden");
      $("cur-pwd").focus();
    }
  }

  async function bootstrap() {
    try {
      const st = await apiRequest("/api/v1/admin/status");
      state.initialized = !!st.initialized;
      state.authenticated = !!st.authenticated;
      state.port = st.port || 58900;
      state.version = st.version || "";
      state.gatewayName = st.gateway_name || "";

      if (!state.initialized) {
        switchView("view-setup");
        const errBox = $("setup-error");
        const submitBtn = $("setup-submit-btn");
        if (st.setup_allowed === false) {
          if (errBox) {
            errBox.textContent = "出于安全限制，请在本机或私网直连地址（例如 http://127.0.0.1:" + state.port + "/admin）完成首次密码初始化后再通过反向代理登录。";
            errBox.classList.remove("hidden");
          }
          if (submitBtn) submitBtn.disabled = true;
        } else {
          if (errBox) errBox.classList.add("hidden");
          if (submitBtn) submitBtn.disabled = false;
          $("setup-password").focus();
        }
        return;
      }
      if (!state.authenticated) {
        $("login-gateway-meta").textContent =
          "端口 " + state.port + (state.version ? " · v" + state.version : "");
        switchView("view-login");
        $("login-password").focus();
        return;
      }

      switchView("view-console");
      await loadConsoleData(true);
    } catch (err) {
      showToast("无法连接到网关服务：" + err.message, true);
    }
  }

  function bindEvents() {
    document.querySelectorAll("[data-toggle-pwd]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const input = $(btn.getAttribute("data-toggle-pwd"));
        if (!input) return;
        input.type = input.type === "password" ? "text" : "password";
      });
    });

    $("setup-password").addEventListener("input", updateSetupMatchUI);
    $("setup-confirm").addEventListener("input", updateSetupMatchUI);

    $("setup-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const errBox = $("setup-error");
      const pwd = $("setup-password").value || "";
      const confirm = $("setup-confirm").value || "";
      errBox.classList.add("hidden");

      if (pwd.length < 4) {
        errBox.textContent = "密码长度至少需要 4 位";
        errBox.classList.remove("hidden");
        $("setup-password").focus();
        return;
      }
      if (pwd !== confirm) {
        errBox.textContent = "两次输入的密码不一致";
        errBox.classList.remove("hidden");
        $("setup-confirm").focus();
        return;
      }

      const btn = $("setup-submit-btn");
      btn.disabled = true;
      try {
        await apiRequest("/api/v1/admin/setup", {
          method: "POST",
          body: { password: pwd, confirm_password: confirm },
        });
        showToast("管理密码已初始化");
        await bootstrap();
      } catch (err) {
        errBox.textContent = err.message;
        errBox.classList.remove("hidden");
      } finally {
        btn.disabled = false;
      }
    });

    $("login-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const errBox = $("login-error");
      const pwd = $("login-password").value || "";
      errBox.classList.add("hidden");
      if (!pwd) {
        errBox.textContent = "请输入管理密码";
        errBox.classList.remove("hidden");
        return;
      }
      const btn = $("login-submit-btn");
      btn.disabled = true;
      try {
        await apiRequest("/api/v1/admin/login", {
          method: "POST",
          body: { password: pwd },
        });
        $("login-password").value = "";
        await bootstrap();
      } catch (err) {
        errBox.textContent = err.message;
        errBox.classList.remove("hidden");
      } finally {
        btn.disabled = false;
      }
    });

    $("logout-btn").addEventListener("click", async () => {
      try {
        await apiRequest("/api/v1/admin/logout", { method: "POST" });
        if (state.countdownTimer) clearInterval(state.countdownTimer);
        await bootstrap();
      } catch (err) {
        showToast(err.message, true);
      }
    });

    $("auto-wan-btn").addEventListener("click", async () => {
      const origin = browserPublicOrigin();
      if (origin) {
        $("wan-input").value = origin;
        showToast("已填入当前访问的反向代理地址：" + origin);
        return;
      }
      try {
        const cfg = await apiRequest("/api/v1/admin/config");
        const detected = cfg.detected_public_url || "";
        if (detected) {
          $("wan-input").value = detected;
          showToast("已获取本机已配置的反向代理地址");
        } else {
          showToast("当前经本机私网访问且未探测到反代域名，请手动填写或通过反向代理域名打开本页", true);
        }
      } catch (err) {
        showToast(err.message, true);
      }
    });

    $("refresh-ifaces-btn").addEventListener("click", async () => {
      try {
        const cfg = await apiRequest("/api/v1/admin/config");
        state.interfaces = cfg.interfaces || [];
        renderInterfaces(state.interfaces);
        showToast("已重新扫描本机网卡");
      } catch (err) {
        showToast(err.message, true);
      }
    });

    $("lan-input").addEventListener("input", () => {
      highlightActiveLanChip($("lan-input").value);
    });

    $("config-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const btn = $("save-config-btn");
      btn.disabled = true;
      try {
        await apiRequest("/api/v1/admin/config", {
          method: "POST",
          body: {
            public_url: ($("wan-input").value || "").trim(),
            lan_host: ($("lan-input").value || "").trim(),
            prefer_public_direct: state.preferDirect,
            qr_compat_mode: state.qrMode,
          },
        });
        $("save-status-text").textContent = "配置已保存并实时热生效";
        showToast("配置已保存并即时生效");
        await generateQR(state.qrMode);
      } catch (err) {
        if (err.status === 401) {
          await bootstrap();
          return;
        }
        showToast(err.message, true);
      } finally {
        btn.disabled = false;
      }
    });

    $("mode-compat-btn").addEventListener("click", () => generateQR("compat"));
    $("mode-e2ee-btn").addEventListener("click", () => generateQR("e2ee"));
    $("regen-qr-btn").addEventListener("click", () => generateQR(state.qrMode));
    $("expired-refresh-btn").addEventListener("click", () => generateQR(state.qrMode));

    $("copy-uri-btn").addEventListener("click", () => {
      copyText(state.currentPair && state.currentPair.uri, $("copy-uri-btn"), "已复制链接");
    });
    $("copy-code-btn").addEventListener("click", () => {
      copyText(state.currentPair && state.currentPair.code, $("copy-code-btn"), "已复制配对码");
    });

    $("open-zoom-btn").addEventListener("click", () => toggleFullscreenModal(true));
    $("qr-canvas-trigger").addEventListener("click", () => toggleFullscreenModal(true));
    $("qr-canvas-trigger").addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        toggleFullscreenModal(true);
      }
    });
    $("close-zoom-btn").addEventListener("click", () => toggleFullscreenModal(false));
    $("fullscreen-qr-modal").addEventListener("click", (e) => {
      if (e.target === $("fullscreen-qr-modal")) toggleFullscreenModal(false);
    });

    $("open-password-modal-btn").addEventListener("click", () => togglePasswordModal(true));
    $("close-pwd-modal-btn").addEventListener("click", () => togglePasswordModal(false));
    $("cancel-pwd-modal-btn").addEventListener("click", () => togglePasswordModal(false));
    $("password-modal").addEventListener("click", (e) => {
      if (e.target === $("password-modal")) togglePasswordModal(false);
    });

    $("change-password-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const errBox = $("pwd-modal-error");
      errBox.classList.add("hidden");
      const current_password = $("cur-pwd").value || "";
      const new_password = $("new-pwd").value || "";
      const confirm_password = $("new-pwd-confirm").value || "";

      if (new_password.length < 4) {
        errBox.textContent = "新密码长度至少需要 4 位";
        errBox.classList.remove("hidden");
        return;
      }
      if (new_password !== confirm_password) {
        errBox.textContent = "两次输入的新密码不一致";
        errBox.classList.remove("hidden");
        return;
      }
      const btn = $("submit-pwd-modal-btn");
      btn.disabled = true;
      try {
        await apiRequest("/api/v1/admin/password", {
          method: "POST",
          body: { current_password, new_password, confirm_password },
        });
        togglePasswordModal(false);
        showToast("管理密码已更新，并已保持当前登录状态");
      } catch (err) {
        errBox.textContent = err.message;
        errBox.classList.remove("hidden");
      } finally {
        btn.disabled = false;
      }
    });

    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        toggleFullscreenModal(false);
        togglePasswordModal(false);
      }
    });
  }

  document.addEventListener("DOMContentLoaded", () => {
    bindEvents();
    bootstrap();
  });
})();
