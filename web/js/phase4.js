// Phase 4 Native Feature Pack for Web & PWA (Antigravity 2.35.2)
// Covers: BrowserViewerService live frame & touch takeover, RemotingService SSH + interactive prompts,
// Marketplace search/featured, Plugin uninstall & OAuth hybrid closure (host browser + loopback forwarder),
// Desktop self-update & changelog, Workspace Code/File search, Artifact snapshots, Worktree PR, Conversation Starring.

(function () {
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const _esc = (s) => (typeof escapeHtml === "function" ? escapeHtml(s) : String(s || "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])));

  const Phase4 = {
    _bv: {
      open: false,
      sessionId: "",
      tabId: "",
      controlToken: "",
      tabs: [],
      widthPx: 1280,
      heightPx: 800,
      pollTimer: 0,
      renewTick: 0,
    },
    _sshPollTimer: 0,
    _sshPollSeq: 0,
    _moveProjectReqSeq: 0,
    _activeSnapshots: [],
    _activeViewerOrig: null,

    init() {
      this.bindDesktopUpdateRow();
      this.bindArtifactHistoryButton();
    },

    // --- 1. BrowserViewerService (Live Frame Polling + Click/Scroll/Paste Takeover) ---
    ensureBrowserOverlay() {
      let el = document.getElementById("p4-browser-overlay");
      if (el) return el;
      el = document.createElement("dialog");
      el.id = "p4-browser-overlay";
      el.className = "p4-browser-overlay hidden";
      el.setAttribute("closedby", "any");
      el.setAttribute("aria-label", _t("宿主浏览器实时画面"));
      el.innerHTML = `
        <div class="p4-bv-topbar">
          <button type="button" class="p4-bv-icon" id="p4-bv-close" title="关闭" aria-label="关闭"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg></button>
          <button type="button" class="p4-bv-icon" id="p4-bv-back" title="后退" aria-label="后退"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"></polyline></svg></button>
          <button type="button" class="p4-bv-icon" id="p4-bv-fwd" title="前进" aria-label="前进"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"></polyline></svg></button>
          <button type="button" class="p4-bv-icon" id="p4-bv-reload" title="刷新" aria-label="刷新"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"></path><path d="M3 3v5h5"></path><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"></path><path d="M16 16h5v5"></path></svg></button>
          <input type="url" id="p4-bv-url" class="p4-bv-url monospaced" placeholder="https://..." />
          <button type="button" class="p4-bv-go onyx-btn-primary" id="p4-bv-go">跳转</button>
          <select id="p4-bv-tabs" class="p4-bv-tabs hidden" aria-label="切换标签页"></select>
        </div>
        <div id="p4-bv-notice" class="p4-bv-notice hidden"></div>
        <div class="p4-bv-stage" id="p4-bv-stage">
          <div id="p4-bv-loading" class="p4-bv-loading"><div class="ios-spinner"></div><p>正在连接宿主浏览器画面…</p></div>
          <img id="p4-bv-img" class="p4-bv-img hidden" alt="宿主浏览器实时画面" draggable="false" />
        </div>
        <div class="p4-bv-controls">
          <div class="p4-bv-actions">
            <button type="button" class="p3-mini-btn primary onyx-btn-primary" id="p4-bv-takeover">点击接管</button>
            <button type="button" class="p3-mini-btn onyx-btn-secondary" id="p4-bv-up">↑ 上滚</button>
            <button type="button" class="p3-mini-btn onyx-btn-secondary" id="p4-bv-down">↓ 下滚</button>
            <button type="button" class="p3-mini-btn onyx-btn-secondary" data-bv-key="Enter">Enter</button>
            <button type="button" class="p3-mini-btn onyx-btn-secondary" data-bv-key="Backspace">⌫</button>
            <button type="button" class="p3-mini-btn onyx-btn-secondary" data-bv-key="Escape">Esc</button>
          </div>
          <div class="p4-bv-paste-row">
            <input type="text" id="p4-bv-text" class="p3-input" placeholder="输入并粘贴文本到页面焦点…" />
            <button type="button" class="p3-mini-btn primary onyx-btn-primary" id="p4-bv-send-text">发送</button>
          </div>
        </div>`;
      document.body.appendChild(el);

      document.getElementById("p4-bv-close")?.addEventListener("click", () => this.closeBrowserViewer());
      document.getElementById("p4-bv-back")?.addEventListener("click", () => this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_BACK"));
      document.getElementById("p4-bv-fwd")?.addEventListener("click", () => this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_FORWARD"));
      document.getElementById("p4-bv-reload")?.addEventListener("click", () => this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_RELOAD"));
      document.getElementById("p4-bv-go")?.addEventListener("click", () => {
        const raw = document.getElementById("p4-bv-url")?.value.trim();
        if (!raw) return;
        const url = raw.includes("://") ? raw : "https://" + raw;
        document.getElementById("p4-bv-url").value = url;
        this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", { url });
      });
      document.getElementById("p4-bv-url")?.addEventListener("keydown", (e) => {
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") document.getElementById("p4-bv-go")?.click();
      });
      document.getElementById("p4-bv-tabs")?.addEventListener("change", (e) => {
        const tid = e.target.value;
        if (tid) this.openBrowserTab(tid);
      });
      document.getElementById("p4-bv-takeover")?.addEventListener("click", async () => {
        if (this._bv.controlToken) {
          await this.releaseBrowserControl();
        } else {
          await this.ensureBrowserControl();
        }
      });
      document.getElementById("p4-bv-up")?.addEventListener("click", () => {
        this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_WHEEL", xPx: Math.round(this._bv.widthPx / 2), yPx: Math.round(this._bv.heightPx / 2), deltaY: -420 },
        });
      });
      document.getElementById("p4-bv-down")?.addEventListener("click", () => {
        this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_WHEEL", xPx: Math.round(this._bv.widthPx / 2), yPx: Math.round(this._bv.heightPx / 2), deltaY: 420 },
        });
      });
      el.querySelectorAll("[data-bv-key]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const key = btn.getAttribute("data-bv-key");
          await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", { inputEvent: { kind: "KIND_KEY_DOWN", key } });
          await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", { inputEvent: { kind: "KIND_KEY_UP", key } });
        });
      });
      document.getElementById("p4-bv-send-text")?.addEventListener("click", async () => {
        const inp = document.getElementById("p4-bv-text");
        const text = inp?.value || "";
        if (!text) return;
        inp.value = "";
        await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", { inputEvent: { kind: "KIND_PASTE", text } });
      });
      document.getElementById("p4-bv-text")?.addEventListener("keydown", (e) => {
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") document.getElementById("p4-bv-send-text")?.click();
      });

      const img = document.getElementById("p4-bv-img");
      img?.addEventListener("click", async (e) => {
        const rect = img.getBoundingClientRect();
        if (!rect.width || !rect.height) return;
        const rx = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
        const ry = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height));
        const xPx = Math.round(rx * this._bv.widthPx);
        const yPx = Math.round(ry * this._bv.heightPx);
        await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_POINTER_DOWN", xPx, yPx, button: "MOUSE_BUTTON_LEFT" },
        });
        await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_POINTER_UP", xPx, yPx, button: "MOUSE_BUTTON_LEFT" },
        });
      });
      return el;
    },

    setBrowserNotice(msg, isErr) {
      const el = document.getElementById("p4-bv-notice");
      if (!el) return;
      if (!msg) {
        el.classList.add("hidden");
        el.textContent = "";
        return;
      }
      el.textContent = msg;
      el.classList.toggle("err", !!isErr);
      el.classList.remove("hidden");
    },

    updateTakeoverButton() {
      const btn = document.getElementById("p4-bv-takeover");
      if (!btn) return;
      btn.textContent = this._bv.controlToken ? _t("释放接管") : _t("点击接管");
    },

    async openBrowserViewer({ initialUrl = "", initialTabId = "" } = {}) {
      const overlay = this.ensureBrowserOverlay();
      if (typeof window !== "undefined" && window.AgySheet) {
        window.AgySheet.open(overlay, { onClose: () => this._cleanupBrowserViewerState() });
      } else {
        overlay.classList?.remove("hidden");
        if (typeof overlay.showModal === "function" && !overlay.open) {
          try { overlay.showModal(); } catch (_) { overlay.setAttribute?.("open", ""); }
        }
      }
      this._bv.open = true;
      this.setBrowserNotice("", false);
      await this.openBrowserTab(initialTabId, initialUrl);
    },

    async openBrowserTab(tabId, navigateUrl) {
      if (this._bv.pollTimer) {
        clearInterval(this._bv.pollTimer);
        this._bv.pollTimer = 0;
      }
      if (this._bv.sessionId && this._bv.tabId) {
        if (this._bv.controlToken) {
          fetch("/gateway/browser/release", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId, controlToken: this._bv.controlToken }),
          }).catch(() => {});
        }
        fetch("/gateway/browser/close", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId }),
        }).catch(() => {});
      }
      this._bv.sessionId = "";
      this._bv.tabId = "";
      this._bv.controlToken = "";
      this.updateTakeoverButton();

      const loading = document.getElementById("p4-bv-loading");
      const img = document.getElementById("p4-bv-img");
      loading?.classList.remove("hidden");
      img?.classList.add("hidden");

      try {
        const tRes = await fetch("/gateway/browser/tabs");
        const tData = await tRes.json().catch(() => ({}));
        this._bv.tabs = Array.isArray(tData.tabs) ? tData.tabs : [];
        const sel = document.getElementById("p4-bv-tabs");
        if (sel) {
          if (this._bv.tabs.length > 1) {
            sel.innerHTML = this._bv.tabs.map((tb) => `<option value="${_esc(tb.tabId)}">${_esc(tb.title || tb.url || tb.tabId)}</option>`).join("");
            sel.classList.remove("hidden");
          } else {
            sel.classList.add("hidden");
          }
        }
        const chosen = tabId || this._bv.tabs.find((x) => x.active)?.tabId || this._bv.tabs[0]?.tabId || "";
        const oRes = await fetch("/gateway/browser/open", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ tabId: chosen, leaseSeconds: 60 }),
        });
        const oData = await oRes.json().catch(() => ({}));
        if (!oRes.ok || !oData.sessionId) {
          this.setBrowserNotice(oData.error || _t("宿主浏览器未启动或无可用标签页"), true);
          loading?.classList.add("hidden");
          return;
        }
        this._bv.sessionId = oData.sessionId;
        this._bv.tabId = oData.tab?.tabId || chosen;
        if (sel && this._bv.tabId) sel.value = this._bv.tabId;
        const urlEl = document.getElementById("p4-bv-url");
        if (urlEl) urlEl.value = navigateUrl || oData.tab?.url || "";

        if (navigateUrl) {
          await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", { url: navigateUrl });
        } else {
          await this.pullBrowserFrame();
        }
        this._bv.renewTick = 0;
        this._bv.pollTimer = setInterval(() => {
          if (!this._bv.open) return;
          this.pullBrowserFrame();
          this._bv.renewTick++;
          if (this._bv.renewTick % 18 === 0 && this._bv.sessionId && this._bv.tabId) {
            fetch("/gateway/browser/renew", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId, leaseSeconds: 60 }),
            }).catch(() => {});
          }
        }, 850);
      } catch (err) {
        this.setBrowserNotice(err.message || _t("无法连接宿主浏览器"), true);
        loading?.classList.add("hidden");
      }
    },

    async pullBrowserFrame() {
      if (!this._bv.sessionId || !this._bv.tabId) return;
      try {
        const res = await fetch(`/gateway/browser/frame?sessionId=${encodeURIComponent(this._bv.sessionId)}&tabId=${encodeURIComponent(this._bv.tabId)}`);
        const d = await res.json().catch(() => ({}));
        if (d.widthPx > 0) this._bv.widthPx = d.widthPx;
        if (d.heightPx > 0) this._bv.heightPx = d.heightPx;
        if (d.imageData) {
          const src = d.imageData.startsWith("data:") ? d.imageData : `data:${d.mimeType || "image/jpeg"};base64,${d.imageData}`;
          const img = document.getElementById("p4-bv-img");
          const loading = document.getElementById("p4-bv-loading");
          if (img) {
            img.src = src;
            img.classList.remove("hidden");
          }
          loading?.classList.add("hidden");
        }
        if (d.tab?.url) {
          const urlEl = document.getElementById("p4-bv-url");
          if (urlEl && document.activeElement !== urlEl && !urlEl.value) urlEl.value = d.tab.url;
        }
      } catch (_) {}
    },

    async ensureBrowserControl() {
      if (this._bv.controlToken) return this._bv.controlToken;
      if (!this._bv.sessionId || !this._bv.tabId) return "";
      const res = await fetch("/gateway/browser/takeover", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId, leaseSeconds: 90 }),
      });
      const d = await res.json().catch(() => ({}));
      if (d.controlToken) {
        this._bv.controlToken = d.controlToken;
        this.updateTakeoverButton();
        this.setBrowserNotice(_t("已接管宿主浏览器控制权"), false);
        return d.controlToken;
      }
      this.setBrowserNotice(d.error || _t("接管浏览器失败"), true);
      return "";
    },

    async releaseBrowserControl() {
      if (this._bv.sessionId && this._bv.tabId && this._bv.controlToken) {
        await fetch("/gateway/browser/release", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId, controlToken: this._bv.controlToken }),
        }).catch(() => {});
      }
      this._bv.controlToken = "";
      this.updateTakeoverButton();
      this.setBrowserNotice(_t("已释放控制权"), false);
    },

    async sendBrowserAction(action, extra = {}) {
      const tok = await this.ensureBrowserControl();
      if (!tok) return;
      await fetch("/gateway/browser/control", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId: this._bv.sessionId,
          tabId: this._bv.tabId,
          controlToken: tok,
          action,
          ...extra,
        }),
      }).catch(() => {});
      setTimeout(() => this.pullBrowserFrame(), 120);
    },

    _cleanupBrowserViewerState() {
      this._bv.open = false;
      if (this._bv.pollTimer) {
        clearInterval(this._bv.pollTimer);
        this._bv.pollTimer = 0;
      }
      if (this._bv.sessionId && this._bv.tabId) {
        const sid = this._bv.sessionId;
        const tid = this._bv.tabId;
        const tok = this._bv.controlToken;
        if (tok) {
          fetch("/gateway/browser/release", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ sessionId: sid, tabId: tid, controlToken: tok }),
          }).catch(() => {});
        }
        fetch("/gateway/browser/close", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: sid, tabId: tid }),
        }).catch(() => {});
      }
      this._bv.sessionId = "";
      this._bv.tabId = "";
      this._bv.controlToken = "";
    },

    closeBrowserViewer() {
      this._cleanupBrowserViewerState();
      const overlay = document.getElementById("p4-browser-overlay");
      if (!overlay) return;
      if (typeof window !== "undefined" && window.AgySheet) {
        window.AgySheet.close(overlay, { silent: true });
      } else {
        overlay.classList?.add("hidden");
        try {
          if (overlay.open && typeof overlay.close === "function") overlay.close();
        } catch (_) {}
      }
    },

    // --- 2. OAuth Hybrid Modal (Host Browser Takeover + Loopback Callback Forward + MCP Auth Code) ---
    openOAuthHybrid({ title = _t("OAuth 登录"), startResponse = {}, mcpServerName = "", onCompleted = null } = {}) {
      let overlay = document.getElementById("p4-oauth-overlay");
      if (!overlay) {
        overlay = document.createElement("dialog");
        overlay.id = "p4-oauth-overlay";
        overlay.className = "ios-sheet-overlay agy-sheet-dialog hidden";
        overlay.setAttribute("closedby", "any");
        document.body.appendChild(overlay);
      }
      overlay.setAttribute("aria-label", title);
      const rawAuthUrl = typeof startResponse.authUrl === "string" ? startResponse.authUrl.trim() : "";
      const authUrl = /^https?:\/\//i.test(rawAuthUrl) ? rawAuthUrl : "";
      const isLoopback = !!startResponse.isLoopbackCallback;
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-header">
            <button type="button" class="sheet-header-btn agy-page-back-btn" id="p4-oauth-cancel" aria-label="${_esc(_t("返回"))}"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"></polyline></svg></button>
            <h2 class="sheet-title">${_esc(title)}</h2>
            <button type="button" class="sheet-header-btn primary" id="p4-oauth-done">${_esc(_t("完成"))}</button>
          </div>
          <div class="sheet-body" style="padding:14px 16px 24px;display:flex;flex-direction:column;gap:12px;">
            <div class="onyx-card" style="padding:14px;display:flex;flex-direction:column;gap:10px;">
              <p class="settings-note" style="margin:0;">${_esc(isLoopback
                ? _t("该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。推荐直接在宿主浏览器接管完成登录，或登录后将回调链接粘贴回此处转发给电脑端。")
                : _t("请打开下方授权链接完成登录，完成后点击「完成」。"))}</p>
              ${!authUrl ? `<div class="p4-warn-box">${_esc(startResponse.error || _t("未获取到有效的授权链接，请关闭后重试。"))}</div>` : ""}
              ${authUrl && isLoopback ? `<button type="button" class="git-btn primary onyx-btn-primary" id="p4-oauth-host-browser">${_esc(_t("在宿主浏览器直接接管登录"))}</button>` : ""}
              ${authUrl ? `<a class="git-btn onyx-btn-secondary" style="text-align:center;text-decoration:none;" href="${_esc(authUrl)}" target="_blank" rel="noopener noreferrer">${_esc(_t("在手机系统浏览器打开"))} ↗</a>` : ""}
            </div>
            ${isLoopback ? `
              <div class="p3-section-header onyx-sec-head">${_esc(_t("备用：粘贴回调 URL 转发至电脑"))}</div>
              <div class="onyx-card" style="padding:12px;display:flex;flex-direction:column;gap:8px;">
                <input type="url" id="p4-oauth-cb-url" class="p3-input monospaced" placeholder="http://127.0.0.1:.../callback?code=..." />
                <button type="button" class="p3-mini-btn primary onyx-btn-primary" id="p4-oauth-forward">${_esc(_t("转发回调完成授权"))}</button>
              </div>
            ` : ""}
            ${mcpServerName ? `
              <div class="p3-section-header onyx-sec-head">${_esc(_t("或手动提交 MCP 授权码 (Code)"))}</div>
              <div class="onyx-card" style="padding:12px;display:flex;flex-direction:column;gap:8px;">
                <input type="text" id="p4-oauth-mcp-code" class="p3-input monospaced" placeholder="code" />
                <button type="button" class="p3-mini-btn onyx-btn-secondary" id="p4-oauth-mcp-submit">${_esc(_t("提交 MCP 授权码"))}</button>
              </div>
            ` : ""}
            <div id="p4-oauth-status" class="settings-note" style="margin:0;"></div>
          </div>
        </div>`;
      if (window.AgySheet) window.AgySheet.open(overlay);
      else overlay.classList.remove("hidden");

      const dismiss = () => {
        if (window.AgySheet) window.AgySheet.close(overlay);
        else overlay.classList.add("hidden");
      };
      const done = () => {
        if (window.AgySheet) window.AgySheet.close(overlay);
        else overlay.classList.add("hidden");
        onCompleted?.();
      };
      document.getElementById("p4-oauth-cancel")?.addEventListener("click", dismiss);
      document.getElementById("p4-oauth-done")?.addEventListener("click", done);
      document.getElementById("p4-oauth-host-browser")?.addEventListener("click", () => {
        if (!authUrl) return;
        dismiss();
        this.openBrowserViewer({ initialUrl: authUrl });
      });
      document.getElementById("p4-oauth-forward")?.addEventListener("click", async () => {
        const cb = document.getElementById("p4-oauth-cb-url")?.value.trim();
        const stEl = document.getElementById("p4-oauth-status");
        if (!cb) return;
        const r = await fetch("/gateway/oauth/callback-forward", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ callbackUrl: cb }),
        });
        const d = await r.json().catch(() => ({}));
        if (stEl) stEl.textContent = r.ok && d.ok ? (d.message || _t("回调已成功转发至电脑端")) : (d.error || _t("转发失败"));
        if (r.ok && d.ok) onCompleted?.();
      });
      document.getElementById("p4-oauth-mcp-submit")?.addEventListener("click", async () => {
        const code = document.getElementById("p4-oauth-mcp-code")?.value.trim();
        const stEl = document.getElementById("p4-oauth-status");
        if (!code) return;
        const r = await fetch("/gateway/mcp/oauth/complete", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ serverName: mcpServerName, authorizationCode: code }),
        });
        const d = await r.json().catch(() => ({}));
        if (stEl) stEl.textContent = r.ok && d.ok !== false ? _t("MCP 授权已提交") : (d.error || _t("提交失败"));
        if (r.ok && d.ok !== false) onCompleted?.();
      });
    },

    // --- 3. Host Updates: Antigravity Desktop + agy Gateway (Settings -> About Subpage) ---
    bindDesktopUpdateRow() {
      const btn = document.getElementById("btn-settings-desktop-update");
      if (!btn) return;
      btn.addEventListener("click", () => {
        if (window.V233?.openSettingsSubpage) {
          window.V233.openSettingsSubpage("hostUpdates");
        }
      });
      this.refreshSettingsDesktopUpdateRow();
    },

    async refreshSettingsDesktopUpdateRow() {
      const verEl = document.getElementById("settings-desktop-version");
      const badgeEl = document.getElementById("settings-desktop-update-badge");
      if (!verEl && !badgeEl) return;
      try {
        const [dRes, gRes] = await Promise.all([
          fetch("/gateway/desktop/update").then((r) => (r.ok ? r.json() : null)).catch(() => null),
          fetch("/gateway/self/update").then((r) => (r.ok ? r.json() : null)).catch(() => null),
        ]);
        if (dRes) this._hostUpdatesCache = { ...(this._hostUpdatesCache || {}), desktop: dRes };
        if (gRes) this._hostUpdatesCache = { ...(this._hostUpdatesCache || {}), gateway: gRes };
        const anyUpdate = !!(dRes?.updateAvailable || gRes?.updateAvailable);
        const hasAny = !!(dRes || gRes);
        if (badgeEl) badgeEl.classList.toggle("hidden", !anyUpdate);
        if (verEl) verEl.textContent = !anyUpdate && hasAny ? _t("已是最新") : "";
      } catch (_) {}
    },

    unmountHostUpdatesSubpage() {
      if (this._gwUpdatePollTimer) {
        clearInterval(this._gwUpdatePollTimer);
        this._gwUpdatePollTimer = null;
      }
      this._hostUpdatesReload = null;
      this._hostUpdatesBusyFn = null;
      this._hostUpdatesRender = null;
    },

    rerenderHostUpdatesSubpage() {
      if (typeof this._hostUpdatesRender === "function") {
        this._hostUpdatesRender();
      }
    },

    refreshHostUpdatesSubpage() {
      if (typeof this._hostUpdatesReload === "function" && !(this._hostUpdatesBusyFn && this._hostUpdatesBusyFn())) {
        this._hostUpdatesReload(true);
      }
    },

    async mountHostUpdatesSubpage() {
      const container = document.getElementById("settings-sub-host-updates");
      if (!container) return;

      this.unmountHostUpdatesSubpage();

      const state = {
        desktop: this._hostUpdatesCache?.desktop || null,
        desktopErr: "",
        desktopNotice: "",
        changelog: "",
        gateway: this._hostUpdatesCache?.gateway || null,
        gatewayUnsupported: false,
        gatewayErr: "",
        gatewayNotice: "",
        gwWaitingReconnect: false,
        loading: true,
      };

      const isGwBusy = (g) => !!g && ["checking", "downloading", "verifying", "replacing", "restarting"].includes(g.state);

      const gwStageText = () => {
        if (state.gwWaitingReconnect) return _t("正在重启网关并自动重连...");
        if (state.gateway?.stageMessage) return state.gateway.stageMessage;
        switch (state.gateway?.state) {
          case "checking": return _t("正在检查 mgy 最新版本...");
          case "downloading": return _t("正在下载 mgy 新版本...");
          case "verifying": return _t("正在校验文件完整性...");
          case "replacing": return _t("正在替换网关程序...");
          case "restarting": return _t("正在重启网关并自动重连...");
          default: return _t("正在更新 agy 网关...");
        }
      };

      const render = () => {
        const body = document.getElementById("settings-sub-host-updates");
        if (!body) return;
        const d = state.desktop;
        const g = state.gateway;
        const busy = isGwBusy(g) || state.gwWaitingReconnect;
        const anyUpdate = !!(d?.updateAvailable || g?.updateAvailable);
        const hasAny = !!(d || g);
        const bothFailed = !state.loading && !hasAny && (!!state.desktopErr || !!state.gatewayErr);

        const refreshBtn = document.getElementById("btn-settings-host-refresh");
        if (refreshBtn) refreshBtn.disabled = state.loading || busy;

        const dCur = d?.currentVersion ? `v${d.currentVersion}` : (state.desktopErr ? _t("未连接") : "-");
        const dLatest = d?.latestVersion ? `v${d.latestVersion}` : "";
        const gCur = g?.currentVersion ? `v${g.currentVersion}` : "-";
        const gLatest = g?.latestVersion ? `v${g.latestVersion}` : "";

        const heroTone = (state.loading && !hasAny)
          ? "neutral"
          : (bothFailed ? "warn" : ((anyUpdate || busy) ? "accent" : "ok"));
        const heroTitle = (state.loading && !hasAny)
          ? _t("正在检查更新...")
          : (bothFailed
            ? _t("检查更新失败")
            : (state.gwWaitingReconnect
              ? _t("正在重启网关...")
              : (anyUpdate ? _t("发现新版本") : _t("已是最新版本"))));
        let heroSubtitle = "";
        if (!(state.loading && !hasAny) && !bothFailed) {
          if (state.gwWaitingReconnect) heroSubtitle = _t("agy 网关正在重启并恢复连接，请稍候");
          else if (d?.updateAvailable && g?.updateAvailable) heroSubtitle = _t("Antigravity 桌面端与 agy 网关均有新版本");
          else if (d?.updateAvailable) heroSubtitle = dLatest ? `${_t("Antigravity 桌面端")} → ${dLatest}` : _t("Antigravity 桌面端更新");
          else if (g?.updateAvailable) heroSubtitle = gLatest ? `${_t("agy 网关")} → ${gLatest}` : _t("agy 网关");
          else if (d && g) heroSubtitle = _t("宿主机 Antigravity 与 agy 网关均已是最新版本");
          else if (g) heroSubtitle = _t("宿主机 agy 网关已是最新版本");
          else if (d) heroSubtitle = _t("宿主机 Antigravity 已是最新版本");
        }

        const badgeSvg = heroTone === "ok"
          ? `<span class="p4-host-hero-badge ok">✓</span>`
          : (heroTone === "accent" && !busy
            ? `<span class="p4-host-hero-badge accent">↓</span>`
            : (heroTone === "warn" ? `<span class="p4-host-hero-badge warn">!</span>` : ""));

        const mdHtml = state.changelog && typeof renderMarkdown === "function"
          ? `<div class="p4-host-changelog-title onyx-sec-head">${_esc(_t("桌面端更新日志"))}</div><div class="p4-host-card onyx-card"><div class="md-viewer-markdown">${renderMarkdown(state.changelog)}</div></div>`
          : "";

        body.innerHTML = `
          <div class="p4-host-hero">
            <div class="p4-host-hero-ring ${heroTone}">
              ${(state.loading && !hasAny) || busy
                ? `<div class="ios-spinner"></div>`
                : `<svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="3" width="20" height="14" rx="2" ry="2"></rect><line x1="8" y1="21" x2="16" y2="21"></line><line x1="12" y1="17" x2="12" y2="21"></line></svg>`}
              ${badgeSvg}
            </div>
            <div class="p4-host-hero-title">${_esc(heroTitle)}</div>
            ${heroSubtitle ? `<div class="p4-host-hero-sub">${_esc(heroSubtitle)}</div>` : ""}
          </div>

          ${hasAny || !state.loading ? `
          <div class="p4-host-card onyx-card">
            <div class="p4-host-card-head">
              <span class="p4-host-card-title">${_esc(_t("Antigravity 桌面端"))}</span>
              ${d?.updateAvailable ? `<span class="p4-badge-warn">${_esc(_t("有更新"))}</span>` : (d ? `<span class="p4-host-ok-tag">${_esc(_t("已是最新"))}</span>` : "")}
            </div>
            <div class="p4-host-kv"><span>${_esc(_t("当前桌面端版本"))}</span><code class="tabular-nums">${_esc(dCur)}</code></div>
            ${dLatest ? `<div class="p4-host-kv"><span>${_esc(_t("最新可用版本"))}</span><code class="tabular-nums ${d?.updateAvailable ? "p4-host-ver-new" : ""}">${_esc(dLatest)}</code></div>` : ""}
            ${d?.updateAvailable && d.runningCount > 0 ? `<div class="p4-warn-box">${_esc(_t(`注意：电脑端当前有 ${d.runningCount} 个活跃会话运行中，应用更新会重启桌面客户端。`))}</div>` : ""}
            ${state.desktopNotice ? `<div class="p4-host-ok">${_esc(state.desktopNotice)}</div>` : ""}
            ${state.desktopErr ? `<div class="p4-host-err">${_esc(state.desktopErr)}</div>` : ""}
            ${d?.updateAvailable && !state.desktopNotice ? `<button type="button" class="p3-mini-btn primary p4-host-action-btn onyx-btn-primary" id="p4-du-apply">${_esc(_t("立即更新桌面端"))}</button>` : ""}
          </div>

          <div class="p4-host-card onyx-card">
            <div class="p4-host-card-head">
              <span class="p4-host-card-title">${_esc(_t("agy 网关"))}</span>
              ${g?.updateAvailable && !busy ? `<span class="p4-badge-warn">${_esc(_t("有更新"))}</span>` : (g && !busy && !state.gatewayUnsupported && !g.checkError ? `<span class="p4-host-ok-tag">${_esc(_t("已是最新"))}</span>` : "")}
            </div>
            ${state.gatewayUnsupported ? `<div class="p4-host-muted">${_esc(_t("当前网关版本暂不支持远程自更新检测，请在电脑端执行 agy update 升级。"))}</div>` : `
              <div class="p4-host-kv"><span>${_esc(_t("当前网关版本"))}</span><code class="tabular-nums">${_esc(gCur)}</code></div>
              ${gLatest ? `<div class="p4-host-kv"><span>${_esc(_t("最新可用版本"))}</span><code class="tabular-nums ${g?.updateAvailable ? "p4-host-ver-new" : ""}">${_esc(gLatest)}</code></div>` : (g?.checkError ? `<div class="p4-host-kv"><span>${_esc(_t("最新可用版本"))}</span><span class="p4-host-warn-text">${_esc(_t("检测失败"))}</span></div>` : "")}
              ${busy ? `<div class="p4-host-progress"><div class="ios-spinner" style="width:14px;height:14px;border-width:2px;"></div><span>${_esc(gwStageText())}</span></div>` : ""}
              ${g?.updateAvailable && !busy && g.runningCount > 0 ? `<div class="p4-warn-box">${_esc(_t(`当前有 ${g.runningCount} 个活跃会话运行中，重启网关会短暂断开重连，不会中断电脑端任务。`))}</div>` : ""}
              ${state.gatewayNotice ? `<div class="p4-host-ok">${_esc(state.gatewayNotice)}</div>` : ""}
              ${state.gatewayErr ? `<div class="p4-host-err">${_esc(state.gatewayErr)}</div>` : ""}
              ${g?.updateAvailable && !busy ? (g.canSelfUpdate
                ? `<button type="button" class="p3-mini-btn primary p4-host-action-btn onyx-btn-primary" id="p4-gw-apply">${_esc(_t("升级并重启 agy 网关"))}</button>`
                : `<div class="p4-warn-box">${_esc(g.cannotUpdateReason || _t("当前安装环境不支持一键覆盖，请在电脑端执行 agy update 升级。"))}</div>`) : ""}
            `}
          </div>

          ${mdHtml}` : ""}`;

        document.getElementById("p4-du-apply")?.addEventListener("click", async (e) => {
          const ok = await window.AgyModal.confirm({
            title: _t("重启并更新桌面端？"),
            message: _t("更新期间 Antigravity 将短暂重启，完成后自动恢复连接。"),
            confirmLabel: _t("立即更新"),
            cancelLabel: _t("稍后"),
            danger: false,
          });
          if (!ok) return;
          e.target.disabled = true;
          const r = await fetch("/gateway/desktop/update/apply", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ confirm: true }),
          });
          const res = await r.json().catch(() => ({}));
          if (r.ok && res.ok) {
            state.desktopNotice = res.message || _t("已下发桌面端更新指令");
            state.desktopErr = "";
            showToast?.(state.desktopNotice, 3000);
          } else {
            state.desktopErr = res.error || _t("触发更新失败");
            showToast?.(state.desktopErr, 3000);
          }
          render();
        });

        document.getElementById("p4-gw-apply")?.addEventListener("click", async (e) => {
          const ok = await window.AgyModal.confirm({
            title: _t("更新并重启 agy 网关？"),
            message: _t("电脑端将下载校验最新版本并重启，期间会短暂断开重连，不会中断后台任务。"),
            confirmLabel: _t("升级并重启"),
            cancelLabel: _t("取消"),
            danger: false,
          });
          if (!ok) return;
          e.target.disabled = true;
          state.gatewayErr = "";
          state.gatewayNotice = "";
          const prevVer = state.gateway?.currentVersion || "";
          const expectedVer = state.gateway?.latestVersion || "";
          try {
            const r = await fetch("/gateway/self/update/apply", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ confirm: true }),
            });
            const res = await r.json().catch(() => ({}));
            if (r.ok && res.ok) {
              if (state.gateway) state.gateway = { ...state.gateway, state: res.state || "checking", stageMessage: res.message || "" };
              render();
              startGwPoll(prevVer, expectedVer);
            } else {
              state.gatewayErr = res.error || _t("触发 agy 网关更新失败");
              render();
            }
          } catch (err) {
            state.gatewayErr = err.message || _t("触发 agy 网关更新失败");
            render();
          }
        });
      };

      const startGwPoll = (previousVersion, expectedVersion) => {
        if (this._gwUpdatePollTimer) {
          clearInterval(this._gwUpdatePollTimer);
          this._gwUpdatePollTimer = null;
        }
        let sawRestarting = state.gateway?.state === "restarting";
        let consecutiveErrors = 0;
        let attempts = 0;

        this._gwUpdatePollTimer = setInterval(async () => {
          attempts++;
          if (attempts > 180) {
            clearInterval(this._gwUpdatePollTimer);
            this._gwUpdatePollTimer = null;
            state.gwWaitingReconnect = false;
            state.gatewayErr = _t("等待更新超时，请刷新检查当前版本");
            render();
            return;
          }
          try {
            const r = await fetch("/gateway/self/update");
            if (!r.ok) throw new Error(`HTTP ${r.status}`);
            const st = await r.json();
            consecutiveErrors = 0;
            state.gateway = st;

            if (st.state === "restarting") {
              sawRestarting = true;
              state.gwWaitingReconnect = true;
              render();
              return;
            }
            if (isGwBusy(st)) {
              render();
              return;
            }
            if (st.state === "failed") {
              clearInterval(this._gwUpdatePollTimer);
              this._gwUpdatePollTimer = null;
              state.gwWaitingReconnect = false;
              state.gatewayErr = st.error || _t("agy 网关更新失败");
              render();
              return;
            }
            const cur = st.currentVersion || "";
            const versionChanged = cur && previousVersion && cur !== previousVersion;
            const reachedExpected = expectedVersion && cur === expectedVersion;
            if (sawRestarting || versionChanged || reachedExpected || st.state === "completed") {
              clearInterval(this._gwUpdatePollTimer);
              this._gwUpdatePollTimer = null;
              state.gwWaitingReconnect = false;
              state.gatewayNotice = cur && (sawRestarting || versionChanged || reachedExpected)
                ? `${_t("agy 网关已升级至")} v${cur}`
                : (st.stageMessage || _t("agy 网关更新完成"));
              try {
                const fr = await fetch("/gateway/self/update?refresh=1");
                if (fr.ok) state.gateway = await fr.json();
              } catch (_) {}
              render();
              this.refreshSettingsDesktopUpdateRow();
            }
          } catch (_) {
            consecutiveErrors++;
            if (sawRestarting || attempts <= 40) {
              state.gwWaitingReconnect = true;
              render();
              if (consecutiveErrors >= 35) {
                clearInterval(this._gwUpdatePollTimer);
                this._gwUpdatePollTimer = null;
                state.gwWaitingReconnect = false;
                state.gatewayErr = _t("网关重启重连超时，请刷新检查状态");
                render();
              }
            }
          }
        }, 1200);
      };

      const loadAll = async (forceRefresh) => {
        state.loading = true;
        state.desktopErr = "";
        state.gatewayErr = "";
        render();

        await Promise.all([
          fetch(forceRefresh ? "/gateway/desktop/update?refresh=1" : "/gateway/desktop/update")
            .then(async (r) => {
              const d = await r.json().catch(() => ({}));
              if (r.ok && d.ok !== false) state.desktop = d;
              else state.desktopErr = d.error || `HTTP ${r.status}`;
            })
            .catch((e) => { state.desktopErr = e.message; }),
          fetch("/gateway/desktop/changelog")
            .then((r) => (r.ok ? r.json() : {}))
            .then((cl) => { if (cl.markdown) state.changelog = cl.markdown; })
            .catch(() => {}),
          fetch(forceRefresh ? "/gateway/self/update?refresh=1" : "/gateway/self/update")
            .then(async (r) => {
              if (r.status === 404) {
                state.gatewayUnsupported = true;
                return;
              }
              const g = await r.json().catch(() => ({}));
              if (r.ok && g.ok !== false) {
                state.gatewayUnsupported = false;
                state.gateway = g;
                if (g.state === "failed" && g.error) state.gatewayErr = g.error;
                if (isGwBusy(g)) {
                  startGwPoll(g.currentVersion || "", g.targetVersion || g.latestVersion || "");
                }
              } else {
                state.gatewayErr = g.error || `HTTP ${r.status}`;
              }
            })
            .catch((e) => { state.gatewayErr = e.message; }),
        ]);

        state.loading = false;
        this._hostUpdatesCache = { desktop: state.desktop, gateway: state.gateway };
        render();
        this.refreshSettingsDesktopUpdateRow();
      };

      this._hostUpdatesReload = loadAll;
      this._hostUpdatesBusyFn = () => state.loading || isGwBusy(state.gateway) || state.gwWaitingReconnect;
      this._hostUpdatesRender = render;

      await loadAll(false);
    },

    // --- 4. Workspace Code & File Search (Embedded in #sheet-changes) ---
    renderWorkspaceSearchTab(container, cascadeId, mode) {
      if (!container) return;
      const isCode = mode === "code";
      container.innerHTML = `
        <div class="p4-search-bar">
          <input type="search" id="p4-ws-q" class="p3-input" placeholder="${_esc(isCode ? _t("输入代码关键字或正则…") : _t("输入文件名关键字…"))}" />
          <button type="button" id="p4-ws-go" class="p3-mini-btn primary onyx-btn-primary">${_esc(_t("搜索"))}</button>
        </div>
        ${isCode ? `
          <div class="p4-search-opts">
            <label><input type="checkbox" id="p4-ws-regex" /> ${_esc(_t("正则 .*"))}</label>
            <label><input type="checkbox" id="p4-ws-case" /> ${_esc(_t("区分大小写 Aa"))}</label>
          </div>` : ""}
        <div id="p4-ws-results" class="p4-search-results"><div class="p3-empty">${_esc(isCode ? _t("输入关键词检索工作区代码") : _t("输入文件名快速定位工作区文件"))}</div></div>`;

      const run = async () => {
        const q = document.getElementById("p4-ws-q")?.value.trim();
        const resEl = document.getElementById("p4-ws-results");
        if (!q || !resEl) return;
        resEl.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${_esc(_t("正在检索工作区…"))}</p></div>`;
        try {
          const endpoint = isCode ? "/gateway/search/code" : "/gateway/search/files";
          const payload = isCode
            ? { cascadeId, query: q, isRegex: !!document.getElementById("p4-ws-regex")?.checked, caseSensitive: !!document.getElementById("p4-ws-case")?.checked, maxResults: 60 }
            : { cascadeId, query: q, maxResults: 60 };
          const r = await fetch(endpoint, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
          const d = await r.json().catch(() => ({}));
          const hits = Array.isArray(d.results) ? d.results : [];
          if (!hits.length) {
            resEl.innerHTML = `<div class="p3-empty">${_esc(isCode ? _t("未找到匹配的代码片段") : _t("未找到匹配的文件"))}</div>`;
            return;
          }
          const searchChevronSvg = `<svg class="onyx-chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"></polyline></svg>`;
          resEl.innerHTML = `<div class="onyx-card onyx-search-list">` + hits.map((h, i) => isCode ? `
            <button type="button" class="p4-hit-card onyx-search-row" data-hit-idx="${i}">
              <div class="p4-hit-head"><span class="monospaced">${_esc(h.relativePath || h.path)}</span><span class="p4-hit-line tabular-nums">L${Number(h.lineNumber) || 1}</span></div>
              <div class="p4-hit-snippet monospaced">${_esc((h.snippet || "").trim())}</div>
            </button>` : `
            <button type="button" class="p4-hit-card onyx-search-row" data-hit-idx="${i}">
              <div class="p4-hit-head"><span class="monospaced" style="display:inline-flex;align-items:center;gap:6px;">${h.isDirectory
                ? `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`
                : `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline></svg>`}${_esc(h.relativePath || h.path)}</span>${searchChevronSvg}</div>
            </button>`).join("") + `</div>`;
          resEl.querySelectorAll("[data-hit-idx]").forEach((btn) => {
            btn.addEventListener("click", () => {
              const hit = hits[Number(btn.getAttribute("data-hit-idx"))];
              if (!hit || hit.isDirectory) return;
              if (typeof openMarkdownViewer === "function") {
                openMarkdownViewer(hit.uri || hit.path, hit.relativePath || hit.path);
              }
            });
          });
        } catch (err) {
          resEl.innerHTML = `<div class="sheet-state warn"><p>${_esc(err.message)}</p></div>`;
        }
      };

      document.getElementById("p4-ws-go")?.addEventListener("click", run);
      document.getElementById("p4-ws-q")?.addEventListener("keydown", (e) => {
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") run();
      });
    },

    // --- 5. RemotingService SSH Hosts (Embedded inside #sheet-new) ---
    async renderRemoteSshSection(container) {
      if (!container) return;
      container.innerHTML = `
        <div class="p4-ssh-section">
          <div class="p3-section-header onyx-sec-head">
            <span class="quota-section-header">${_esc(_t("SSH 远端主机"))}</span>
            <button type="button" class="p3-mini-btn onyx-btn-secondary onyx-btn-xs" id="p4-ssh-add-toggle">${_esc(_t("+ 添加主机"))}</button>
          </div>
          <div id="p4-ssh-add-form" class="p3-form-card onyx-card hidden">
            <input type="text" id="p4-ssh-name" class="p3-input" placeholder="${_esc(_t("主机名称"))}" />
            <input type="text" id="p4-ssh-host" class="p3-input monospaced" placeholder="${_esc(_t("主机地址 (IP / 域名)"))}" />
            <div style="display:flex;gap:8px;">
              <input type="text" id="p4-ssh-user" class="p3-input" style="flex:1;" placeholder="${_esc(_t("用户名"))}" />
              <input type="number" id="p4-ssh-port" class="p3-input monospaced tabular-nums" style="width:82px;" value="22" placeholder="22" />
            </div>
            <div class="p3-form-actions">
              <button type="button" class="p3-mini-btn onyx-btn-secondary" id="p4-ssh-add-cancel">${_esc(_t("取消"))}</button>
              <button type="button" class="p3-mini-btn primary onyx-btn-primary" id="p4-ssh-add-save">${_esc(_t("保存"))}</button>
            </div>
          </div>
          <div id="p4-ssh-list" class="p3-list onyx-ssh-list onyx-card"><div class="p3-empty">${_esc(_t("正在加载远端主机…"))}</div></div>
        </div>`;

      document.getElementById("p4-ssh-add-toggle")?.addEventListener("click", () => {
        document.getElementById("p4-ssh-add-form")?.classList.toggle("hidden");
      });
      document.getElementById("p4-ssh-add-cancel")?.addEventListener("click", () => {
        document.getElementById("p4-ssh-add-form")?.classList.add("hidden");
      });
      document.getElementById("p4-ssh-add-save")?.addEventListener("click", async () => {
        const host = document.getElementById("p4-ssh-host")?.value.trim();
        const name = document.getElementById("p4-ssh-name")?.value.trim() || host;
        const user = document.getElementById("p4-ssh-user")?.value.trim();
        const port = parseInt(document.getElementById("p4-ssh-port")?.value || "22", 10) || 22;
        if (!host) return;
        try {
          const r = await fetch("/gateway/remotes/save", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ name, host, user, port }),
          });
          const d = await r.json().catch(() => ({}));
          if (r.ok) {
            document.getElementById("p4-ssh-add-form")?.classList.add("hidden");
            this.renderRemoteSshSection(container);
          } else {
            showToast?.(d.error || _t("保存远端主机失败"), 2600);
          }
        } catch (err) {
          showToast?.(err?.message || _t("保存远端主机失败"), 2600);
        }
      });

      const listEl = document.getElementById("p4-ssh-list");
      try {
        const res = await fetch("/gateway/remotes");
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = await res.json().catch(() => ({}));
        const remotes = Array.isArray(data.remotes) ? data.remotes : [];
        const connectedIds = new Set((Array.isArray(data.connected) ? data.connected : []).map((c) => c.remoteId || c.name));
        if (!remotes.length) {
          listEl.innerHTML = `<div class="p3-empty">${_esc(_t("暂未配置 SSH 远端主机"))}</div>`;
          return;
        }
        const serverSvg = `<svg class="onyx-ws-ico" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="2" width="20" height="8" rx="2"></rect><rect x="2" y="14" width="20" height="8" rx="2"></rect><line x1="6" y1="6" x2="6.01" y2="6"></line><line x1="6" y1="18" x2="6.01" y2="18"></line></svg>`;
        listEl.innerHTML = remotes.map((rm, idx) => {
          const id = rm.remoteId || rm.name || "";
          const hop = rm.remoteMultiHop?.hops?.[0];
          const summary = hop?.host ? `${hop.user ? hop.user + "@" : ""}${hop.host}${hop.port && hop.port !== 22 ? ":" + hop.port : ""}` : (rm.description || "");
          const isConn = connectedIds.has(id);
          return `<div class="p3-row onyx-ssh-row">
            ${serverSvg}
            <div class="p3-row-main">
              <div class="p3-row-title">${_esc(rm.name || summary || id)} ${isConn ? `<span class="onyx-ssh-online"><span class="onyx-gw-dot connected" aria-hidden="true"></span><span>${_esc(_t("已连接"))}</span></span>` : ""}</div>
              ${summary ? `<div class="p3-row-sub monospaced">${_esc(summary)}</div>` : ""}
            </div>
            <div class="p3-row-actions">
              ${isConn
                ? `<button type="button" class="p3-mini-btn danger onyx-btn-danger onyx-btn-xs" data-ssh-disc="${idx}">${_esc(_t("断开"))}</button>`
                : `<button type="button" class="p3-mini-btn onyx-btn-secondary onyx-btn-xs" data-ssh-conn="${idx}">${_esc(_t("连接"))}</button>`}
            </div>
          </div>`;
        }).join("");

        listEl.querySelectorAll("[data-ssh-disc]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const rm = remotes[Number(btn.getAttribute("data-ssh-disc"))];
            if (!rm) return;
            try {
              const r = await fetch("/gateway/remotes/disconnect", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ remoteId: rm.remoteId || rm.name, name: rm.name }),
              });
              const d = await r.json().catch(() => ({}));
              if (!r.ok) {
                showToast?.(d.error || _t("断开远端主机失败"), 2600);
                return;
              }
              this.renderRemoteSshSection(container);
            } catch (err) {
              showToast?.(err?.message || _t("断开远端主机失败"), 2600);
            }
          });
        });
        listEl.querySelectorAll("[data-ssh-conn]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const rm = remotes[Number(btn.getAttribute("data-ssh-conn"))];
            if (!rm) return;
            const hop = rm.remoteMultiHop?.hops?.[0] || {};
            try {
              const r = await fetch("/gateway/remotes/connect", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ name: rm.name || hop.host, remoteId: rm.remoteId, host: hop.host, user: hop.user, port: hop.port }),
              });
              const d = await r.json().catch(() => ({}));
              if (r.ok && d.job?.jobId) {
                this.pollSshConnectJob(d.job.jobId, rm.name || hop.host, container);
              } else {
                showToast?.(d.error || _t("发起 SSH 连接失败"), 2600);
              }
            } catch (err) {
              showToast?.(err?.message || _t("发起 SSH 连接失败"), 2600);
            }
          });
        });
      } catch (_) {
        listEl.innerHTML = `<div class="p3-empty">${_esc(_t("暂未配置 SSH 远端主机"))}</div>`;
      }
    },

    _stopSshPolling() {
      this._sshPollSeq = (this._sshPollSeq || 0) + 1;
      if (this._sshPollTimer) {
        clearInterval(this._sshPollTimer);
        this._sshPollTimer = 0;
      }
    },

    _bindSshSheetCloseCleanup() {
      const sheetNew = document.getElementById("sheet-new");
      if (!sheetNew || sheetNew.__p4SshCloseBound || typeof sheetNew.addEventListener !== "function") return;
      sheetNew.__p4SshCloseBound = true;
      sheetNew.addEventListener("close", () => {
        this._stopSshPolling();
      });
    },

    pollSshConnectJob(jobId, name, container) {
      this._bindSshSheetCloseCleanup();
      this._stopSshPolling();
      const pollSeq = this._sshPollSeq;
      let promptOpen = false;
      let consecutiveFailures = 0;
      const MAX_CONSECUTIVE_FAILURES = 5;
      showToast?.(`${_t("正在连接 SSH")} ${name}…`);
      this._sshPollTimer = setInterval(async () => {
        if (pollSeq !== this._sshPollSeq) return;
        try {
          const r = await fetch(`/gateway/remotes/connect/status?jobId=${encodeURIComponent(jobId)}`);
          if (pollSeq !== this._sshPollSeq) return;
          if (!r.ok) {
            consecutiveFailures += 1;
            if (consecutiveFailures >= MAX_CONSECUTIVE_FAILURES) {
              this._stopSshPolling();
              showToast?.(_t("SSH 连接状态查询连续失败，已停止轮询"), 3200);
            }
            return;
          }
          consecutiveFailures = 0;
          const d = await r.json().catch(() => ({}));
          const job = d.job;
          if (!job) return;
          if (job.status === "prompt" && !promptOpen) {
            promptOpen = true;
            try {
              const ans = await window.AgyModal.prompt({
                title: _t("SSH 主机认证"),
                badge: name || "SSH",
                label: job.prompt?.message || _t("请输入 SSH 认证密码或私钥口令"),
                placeholder: "••••••••••••",
                inputType: "password",
                autocomplete: "off",
                hint: _t("凭据仅用于当前会话握手，不会以明文形式写入本地磁盘。"),
                confirmLabel: _t("验证并连接"),
                cancelLabel: _t("取消"),
              });
              if (pollSeq !== this._sshPollSeq) return;
              if (ans === null) {
                this._stopSshPolling();
                showToast?.(_t("已取消 SSH 连接"), 2200);
                return;
              }
              try {
                const pr = await fetch("/gateway/remotes/prompt", {
                  method: "POST",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ jobId, response: ans }),
                });
                const pd = await pr.json().catch(() => ({}));
                if (!pr.ok) {
                  this._stopSshPolling();
                  showToast?.(pd.error || _t("提交 SSH 认证凭据失败"), 3000);
                  return;
                }
              } catch (err) {
                this._stopSshPolling();
                showToast?.(err?.message || _t("提交 SSH 认证凭据失败"), 3000);
                return;
              }
            } finally {
              promptOpen = false;
            }
          } else if (job.status === "connected") {
            this._stopSshPolling();
            showToast?.(`${_t("已连接远端主机")} ${name}`);
            const sheetNew = document.getElementById("sheet-new");
            const sheetStillOpen = Boolean(
              sheetNew &&
              (typeof window !== "undefined" && window.AgySheet
                ? window.AgySheet.isOpen(sheetNew)
                : !sheetNew.classList.contains("hidden"))
            );
            if (sheetStillOpen) {
              this.renderRemoteSshSection(container);
              if (typeof openNewSheet === "function") openNewSheet();
            }
          } else if (job.status === "error" || job.done) {
            this._stopSshPolling();
            if (job.error) showToast?.(job.error, 3000);
          }
        } catch (_) {
          if (pollSeq !== this._sshPollSeq) return;
          consecutiveFailures += 1;
          if (consecutiveFailures >= MAX_CONSECUTIVE_FAILURES) {
            this._stopSshPolling();
            showToast?.(_t("SSH 连接状态查询连续失败，已停止轮询"), 3200);
          }
        }
      }, 950);
    },

    // --- 6. Worktree PR Create / Update (Embedded in #sheet-git) ---
    async openWorktreePrDialog(cascadeId, onDone) {
      const picked = await window.AgyModal.choice({
        title: _t("创建 Worktree Pull Request"),
        icon: "branch",
        showInput: true,
        label: _t("PR 标题（留空由桌面端自动生成）"),
        placeholder: _t("例如: feat: unify native onyx modal components"),
        actions: [
          { id: "", label: _t("取消"), variant: "ghost" },
          { id: "draft", label: _t("创建草稿 PR"), variant: "secondary" },
          { id: "ready", label: _t("创建正式 PR"), variant: "primary" },
        ],
      });
      if (!picked || !picked.action) return;
      const title = picked.value || "";
      const draft = picked.action === "draft";
      try {
        const r = await fetch("/gateway/worktree/pr", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId, title: title.trim(), draft }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) throw new Error(d.error || `HTTP ${r.status}`);
        showToast?.(d.prUrl ? `${_t("PR 已同步:")} ${d.prUrl}` : _t("Worktree PR 已创建 / 更新"), 3200);
        if (d.prUrl && typeof isSafeURL === "function" && isSafeURL(d.prUrl)) {
          window.open(d.prUrl, "_blank", "noopener,noreferrer");
        }
        onDone?.();
      } catch (err) {
        showToast?.(_t("同步 PR 失败: ") + (err.message || err), 3000);
      }
    },

    // --- 7. Artifact Version Snapshots (Shown ONLY when snapshots.length > 1) ---
    bindArtifactHistoryButton() {
      document.getElementById("btn-md-viewer-history")?.addEventListener("click", () => {
        this.openArtifactSnapshotsPicker();
      });
    },

    async refreshArtifactSnapshots(cascadeId, uri) {
      const btn = document.getElementById("btn-md-viewer-history");
      this._activeSnapshots = [];
      if (btn) btn.classList.add("hidden");
      if (!cascadeId || !uri) return;
      try {
        const res = await fetch(`/gateway/artifacts/snapshots?cascadeId=${encodeURIComponent(cascadeId)}&artifactUri=${encodeURIComponent(uri)}`);
        const d = await res.json().catch(() => ({}));
        const list = Array.isArray(d.snapshots) ? d.snapshots : [];
        this._activeSnapshots = list;
        if (btn && list.length > 1) {
          btn.classList.remove("hidden");
          btn.title = `${_t("历史版本快照")} (${list.length})`;
        }
      } catch (_) {}
    },

    openArtifactSnapshotsPicker() {
      const snaps = this._activeSnapshots || [];
      if (snaps.length <= 1) return;
      let overlay = document.getElementById("p4-snapshots-overlay");
      if (!overlay) {
        overlay = document.createElement("dialog");
        overlay.id = "p4-snapshots-overlay";
        overlay.className = "ios-sheet-overlay agy-sheet-dialog hidden";
        overlay.setAttribute("closedby", "any");
        overlay.setAttribute("aria-label", _t("历史版本快照"));
        document.body.appendChild(overlay);
      }
      const snapChevronSvg = `<svg class="onyx-chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"></polyline></svg>`;
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-header">
            <button type="button" class="sheet-header-btn agy-page-back-btn" id="p4-snap-close" aria-label="${_esc(_t("返回"))}"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"></polyline></svg></button>
            <h2 class="sheet-title tabular-nums">${_esc(_t("历史版本快照"))} (${snaps.length})</h2>
          </div>
          <div class="sheet-body" style="padding:12px 16px 24px;">
            <div class="onyx-card onyx-search-list">
              ${snaps.map((s, idx) => `
                <button type="button" class="p4-hit-card onyx-search-row" data-snap-idx="${idx}">
                  <div class="p4-hit-head"><span class="tabular-nums">v${idx + 1} · ${_esc(s.artifactName || "")}</span><span class="p4-hit-line tabular-nums">${_esc(s.lastEdited || "")} ${snapChevronSvg}</span></div>
                  ${s.summary ? `<div class="p4-hit-snippet">${_esc(s.summary)}</div>` : ""}
                </button>`).join("")}
            </div>
          </div>
        </div>`;
      const closeSnaps = () => {
        if (window.AgySheet) window.AgySheet.close(overlay);
        else overlay.classList.add("hidden");
      };
      if (window.AgySheet) window.AgySheet.open(overlay);
      else overlay.classList.remove("hidden");
      document.getElementById("p4-snap-close")?.addEventListener("click", closeSnaps);
      overlay.querySelectorAll("[data-snap-idx]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const idx = Number(btn.getAttribute("data-snap-idx"));
          const snap = snaps[idx];
          closeSnaps();
          const contentEl = document.getElementById("md-viewer-content");
          if (snap && contentEl && typeof renderMarkdown === "function") {
            contentEl.innerHTML = `<div class="p4-warn-box" style="display:flex;justify-content:space-between;align-items:center;"><span>${_esc(_t(`正在查看历史快照 v${idx + 1}`))}</span><button type="button" class="p3-mini-btn" id="p4-snap-latest">${_esc(_t("返回最新版"))}</button></div>` + renderMarkdown(snap.content || "");
            document.getElementById("p4-snap-latest")?.addEventListener("click", () => {
              if (typeof openMarkdownViewer === "function" && typeof currentViewerUri === "string") {
                openMarkdownViewer(currentViewerUri);
              }
            });
          }
        });
      });
    },

    // --- 8. Marketplace Search / Featured (Embedded in Tools -> Plugins Tab) ---
    async renderMarketplaceSection(container, installedIds, onInstalled, options = {}) {
      if (!container) return;
      if (options?.marketplaceDisabled) {
        container.innerHTML = `
          <div class="p3-section-header" style="margin-top:14px;"><span>${_esc(_t("插件市场"))}</span></div>
          <div class="p4-warn-box">${_esc(_t("该组织管理员已禁用插件市场"))}</div>`;
        return;
      }
      container.innerHTML = `
        <div class="p3-section-header onyx-sec-head" style="margin-top:14px;"><span>${_esc(_t("插件市场"))}</span></div>
        <div class="p4-search-bar" style="margin-bottom:8px;">
          <input type="search" id="p4-mkt-q" class="p3-input" placeholder="${_esc(_t("搜索插件市场…"))}" />
          <button type="button" id="p4-mkt-go" class="p3-mini-btn primary onyx-btn-primary">${_esc(_t("搜索"))}</button>
        </div>
        <div id="p4-mkt-list" class="p3-list onyx-card"><div class="p3-empty">${_esc(_t("加载精选插件中…"))}</div></div>`;

      const load = async (q) => {
        const listEl = document.getElementById("p4-mkt-list");
        if (!listEl) return;
        const url = q ? `/gateway/marketplace/search?q=${encodeURIComponent(q)}&limit=20` : "/gateway/marketplace/featured";
        try {
          const r = await fetch(url);
          const d = await r.json().catch(() => ({}));
          if (r.status === 403 || d.code === "MARKETPLACE_DISABLED_BY_ADMIN" || d.marketplaceDisabled) {
            listEl.innerHTML = `<div class="p4-warn-box">${_esc(d.error || _t("该组织管理员已禁用插件市场"))}</div>`;
            return;
          }
          if (!r.ok) {
            listEl.innerHTML = `<div class="p3-empty">${_esc(d.error || _t("加载插件市场失败"))}</div>`;
            return;
          }
          const items = Array.isArray(d.items) ? d.items : [];
          if (!items.length) {
            listEl.innerHTML = `<div class="p3-empty">${_esc(_t("未找到市场插件"))}</div>`;
            return;
          }
          listEl.innerHTML = items.map((it) => {
            const done = it.installed || installedIds.has(it.id);
            return `<div class="p3-row">
              <div class="p3-row-main">
                <div class="p3-row-title">${_esc(it.name || it.id)}</div>
                <div class="p3-row-sub">${_esc(it.description || it.author || "")}</div>
              </div>
              ${done
                ? `<span class="p3-badge onyx-badge-muted">${_esc(_t("已安装"))}</span>`
                : `<button type="button" class="p3-mini-btn primary onyx-btn-primary onyx-btn-xs" data-mkt-install="${_esc(it.id)}">${_esc(_t("安装"))}</button>`}
            </div>`;
          }).join("");
          listEl.querySelectorAll("[data-mkt-install]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const pluginId = btn.getAttribute("data-mkt-install");
              btn.disabled = true;
              const ir = await fetch("/gateway/plugins/install", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ pluginId, cascadeId: typeof activeCascadeId === "string" ? activeCascadeId : "", autoResume: false }),
              });
              if (ir.ok) {
                showToast?.(_t("插件安装成功"));
                onInstalled?.();
              } else {
                btn.disabled = false;
                showToast?.(_t("插件安装失败"));
              }
            });
          });
        } catch (_) {
          listEl.innerHTML = `<div class="p3-empty">${_esc(_t("加载插件市场失败"))}</div>`;
        }
      };

      document.getElementById("p4-mkt-go")?.addEventListener("click", () => load(document.getElementById("p4-mkt-q")?.value.trim()));
      document.getElementById("p4-mkt-q")?.addEventListener("keydown", (e) => {
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") load(e.target.value.trim());
      });
      load("");
    },

    // --- 9. Unified Long-Press Context ActionSheet (Rename / Move to Project / Pin / Archive / Delete) ---
    openConvContextMenu(id, title) {
      if (!id) return;
      const item = typeof currentTrajectories === "object" ? currentTrajectories[id] : null;
      const isSideQuestion = Boolean(item?.isSideQuestion);
      const isPinned = !isSideQuestion && Boolean(item?.annotations?.pinned);
      const isArchived = !isSideQuestion && Boolean(item?.annotations?.archived);

      let overlay = document.getElementById("p4-conv-menu-overlay");
      if (!overlay) {
        overlay = document.createElement("div");
        overlay.id = "p4-conv-menu-overlay";
        overlay.className = "ios-actionsheet-overlay hidden";
        document.body.appendChild(overlay);
      }
      const primaryActionButtons = isSideQuestion
        ? ""
        : `
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-rename">${_esc(_t("重命名会话"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-move">${_esc(_t("移动到项目"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-pin">${_esc(isPinned ? _t("取消置顶") : _t("置顶会话"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-archive">${_esc(isArchived ? _t("取消归档") : _t("归档会话"))}</button>`;
      overlay.innerHTML = `
        <div class="ios-actionsheet-backdrop" id="p4-conv-menu-backdrop"></div>
        <div class="ios-actionsheet-container">
          <div class="ios-actionsheet-group">
            <div class="ios-actionsheet-header">
              <span class="actionsheet-title">${_esc(title || _t("会话操作"))}</span>
            </div>${primaryActionButtons}
            <button type="button" class="ios-actionsheet-btn destructive" id="p4-cm-delete">${_esc(_t("删除会话"))}</button>
          </div>
          <div class="ios-actionsheet-group">
            <button type="button" class="ios-actionsheet-btn cancel" id="p4-cm-cancel">${_esc(_t("取消"))}</button>
          </div>
        </div>`;
      overlay.classList.remove("hidden");
      const close = () => overlay.classList.add("hidden");
      document.getElementById("p4-conv-menu-backdrop")?.addEventListener("click", close);
      document.getElementById("p4-cm-cancel")?.addEventListener("click", close);
      document.getElementById("p4-cm-rename")?.addEventListener("click", () => {
        close();
        if (typeof openRenameAlert === "function") openRenameAlert(id, title);
      });
      document.getElementById("p4-cm-move")?.addEventListener("click", () => {
        close();
        this.openMoveProjectSheet(id, title);
      });
      document.getElementById("p4-cm-pin")?.addEventListener("click", () => {
        close();
        this.togglePinConversation(id, !isPinned);
      });
      document.getElementById("p4-cm-archive")?.addEventListener("click", () => {
        close();
        if (typeof openArchiveActionSheet === "function") openArchiveActionSheet(id, !isArchived);
      });
      document.getElementById("p4-cm-delete")?.addEventListener("click", () => {
        close();
        if (typeof openDeleteActionSheet === "function") openDeleteActionSheet(id);
      });
    },

    async openMoveProjectSheet(id, title) {
      if (!id) return;
      const item = typeof currentTrajectories === "object" ? currentTrajectories[id] : null;
      if (item?.isSideQuestion) return;

      const normPath = (raw) => String(raw || "").trim().replace(/^file:\/\//i, "").replace(/\/+$/, "").toLowerCase();
      const rawCurPid = String(item?.trajectoryMetadata?.projectId || "").trim();
      const curProjectId = rawCurPid && rawCurPid !== "outside-of-project" ? rawCurPid : "";
      const curUri = item?.workspaceUris?.[0] || item?.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
      const curNormPath = normPath(curUri);
      const isInProject = Boolean(curProjectId || curNormPath);

      const folderSvg = '<svg class="agy-move-item-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"></path></svg>';
      const removeSvg = '<svg class="agy-move-item-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path></svg>';
      const closeSvg = '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg>';

      let overlay = document.getElementById("p4-move-project-overlay");
      if (!overlay) {
        overlay = document.createElement("dialog");
        overlay.id = "p4-move-project-overlay";
        overlay.className = "agy-move-overlay hidden";
        overlay.setAttribute("closedby", "any");
        overlay.setAttribute("aria-label", _t("移动到项目"));
        document.body.appendChild(overlay);
      }

      const reqSeq = (this._moveProjectReqSeq = (this._moveProjectReqSeq || 0) + 1);

      const isOverlayOpen = () => Boolean(
        typeof window !== "undefined" && window.AgySheet
          ? window.AgySheet.isOpen(overlay)
          : !overlay.classList.contains("hidden")
      );

      const close = () => {
        this._moveProjectReqSeq = (this._moveProjectReqSeq || 0) + 1;
        if (typeof window !== "undefined" && window.AgySheet) {
          window.AgySheet.close(overlay, { silent: true });
        } else {
          overlay.classList?.add("hidden");
          try {
            if (overlay.open && typeof overlay.close === "function") overlay.close();
          } catch (_) {}
        }
      };

      const renderModal = (projects, loading = false) => {
        const list = (Array.isArray(projects) ? projects : []).filter((p) => {
          if (!p) return false;
          const pid = String(p.id || p.rawId || "").trim();
          if (pid === "outside-of-project") return false;
          return Boolean(pid || p.path || p.uri || p.name);
        });

        const listHtml = loading && list.length === 0
          ? `<div class="agy-move-empty">${_esc(_t("加载中…"))}</div>`
          : list.length === 0
            ? `<div class="agy-move-empty">${_esc(_t("暂无可选项目"))}</div>`
            : list.map((p, idx) => {
                const pid = String(p.id || p.rawId || "").trim();
                const pUri = String(p.uri || (p.path ? `file://${p.path}` : "")).trim();
                const pNorm = normPath(p.path || pUri);
                const isCurrent = Boolean(
                  (curProjectId && pid && pid === curProjectId) ||
                  (curNormPath && pNorm && curNormPath === pNorm)
                );
                const displayName = p.alias || p.name || (p.path ? p.path.split("/").filter(Boolean).pop() : "") || pid;
                return `
                  <button type="button" class="agy-move-item${isCurrent ? " is-current" : ""}" data-move-proj-idx="${idx}"${isCurrent ? " disabled" : ""}>
                    <span class="agy-move-item-main">
                      ${folderSvg}
                      <span class="agy-move-item-text">
                        <span class="agy-move-item-name" data-i18n-skip="1">${_esc(displayName)}</span>
                        ${p.path ? `<span class="agy-move-item-path" data-i18n-skip="1">${_esc(p.path)}</span>` : ""}
                      </span>
                    </span>
                    ${isCurrent ? `<span class="agy-move-check" aria-label="${_esc(_t("当前所属"))}">✓</span>` : ""}
                  </button>`;
              }).join("");

        const removeFooterHtml = isInProject
          ? `<div class="agy-move-foot">
              <button type="button" class="agy-move-item agy-move-remove-btn" id="p4-move-remove-btn">
                <span class="agy-move-item-main">
                  ${removeSvg}
                  <span class="agy-move-item-name">${_esc(_t("移出项目（所有会话）"))}</span>
                </span>
              </button>
            </div>`
          : "";

        overlay.innerHTML = `
          <div class="agy-move-backdrop" id="p4-move-backdrop"></div>
          <div class="agy-move-dialog" aria-labelledby="p4-move-title">
            <div class="agy-move-head">
              <div class="agy-move-head-text">
                <div class="agy-move-title" id="p4-move-title">${_esc(_t("移动到项目"))}</div>
                ${title ? `<div class="agy-move-subtitle" data-i18n-skip="1">${_esc(title)}</div>` : ""}
              </div>
              <button type="button" class="agy-move-close" id="p4-move-close" aria-label="${_esc(_t("关闭"))}">${closeSvg}</button>
            </div>
            <div class="agy-move-list onyx-card">${listHtml}</div>
            ${removeFooterHtml}
          </div>`;

        overlay.querySelector("#p4-move-backdrop")?.addEventListener("click", close);
        overlay.querySelector("#p4-move-close")?.addEventListener("click", close);

        const setBusy = (busy) => {
          overlay.querySelectorAll(".agy-move-item").forEach((b) => {
            if (!b.classList.contains("is-current")) b.disabled = busy;
          });
        };

        overlay.querySelectorAll("[data-move-proj-idx]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const p = list[parseInt(btn.getAttribute("data-move-proj-idx"), 10)];
            if (!p) return;
            setBusy(true);
            const pid = String(p.id || p.rawId || "").trim();
            const pUri = String(p.uri || (p.path ? `file://${p.path}` : "")).trim();
            const pName = p.alias || p.name || (p.path ? p.path.split("/").filter(Boolean).pop() : "");
            const ok = await this.moveConversationToProject(id, {
              projectId: pid && pid !== p.path ? pid : "",
              workspaceUri: pUri,
              name: pName,
            });
            if (ok) close();
            else setBusy(false);
          });
        });

        overlay.querySelector("#p4-move-remove-btn")?.addEventListener("click", async () => {
          setBusy(true);
          const ok = await this.moveConversationToProject(id, {
            projectId: "outside-of-project",
            workspaceUri: "",
            name: "",
          });
          if (ok) close();
          else setBusy(false);
        });
      };

      const cached = Array.isArray(typeof discoveredProjects !== "undefined" ? discoveredProjects : null)
        ? discoveredProjects
        : [];
      renderModal(cached, cached.length === 0);
      if (typeof window !== "undefined" && window.AgySheet) {
        window.AgySheet.open(overlay, {
          onClose: () => {
            this._moveProjectReqSeq = (this._moveProjectReqSeq || 0) + 1;
          },
        });
      } else {
        overlay.classList?.remove("hidden");
        if (typeof overlay.showModal === "function" && !overlay.open) {
          try { overlay.showModal(); } catch (_) { overlay.setAttribute?.("open", ""); }
        }
      }

      try {
        const res = await fetch("/gateway/projects");
        if (res.ok) {
          const fresh = await res.json();
          if (Array.isArray(fresh) && reqSeq === this._moveProjectReqSeq && isOverlayOpen()) {
            if (typeof discoveredProjects !== "undefined") discoveredProjects = fresh;
            renderModal(fresh, false);
          }
        }
      } catch (_) {
        if (cached.length === 0 && reqSeq === this._moveProjectReqSeq && isOverlayOpen()) {
          renderModal([], false);
        }
      }
    },

    async moveConversationToProject(id, target = {}) {
      if (!id) return false;
      const targetPid = String(target.projectId || "").trim();
      const targetUri = String(target.workspaceUri || "").trim();
      const payload = {
        cascadeId: id,
        projectId: targetPid,
      };
      if (targetUri && targetPid !== "outside-of-project") {
        payload.workspaceUri = targetUri;
      }

      try {
        let data;
        if (typeof postGatewayJson === "function") {
          data = await postGatewayJson("/gateway/conversations/move-project", payload);
        } else {
          const resp = await fetch("/gateway/conversations/move-project", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(payload),
          });
          const body = await resp.json().catch(() => ({}));
          if (!resp.ok) {
            throw new Error(body?.error || body?.message || `HTTP ${resp.status}`);
          }
          data = body;
        }

        const resPid = String(data?.projectId || targetPid || "").trim();
        const resUri = String(data?.workspaceUri || (resPid === "outside-of-project" ? "" : targetUri) || "").trim();
        const resName = String(data?.workspaceName || (resPid === "outside-of-project" ? "" : target.name) || "").trim();

        if (typeof currentTrajectories === "object" && currentTrajectories && currentTrajectories[id]) {
          const traj = currentTrajectories[id];
          if (!traj.trajectoryMetadata || typeof traj.trajectoryMetadata !== "object") {
            traj.trajectoryMetadata = {};
          }
          if (resPid === "outside-of-project") {
            traj.trajectoryMetadata.projectId = "outside-of-project";
            traj.trajectoryMetadata.workspaceUris = [];
            traj.workspaceUris = [];
            delete traj.workspaces;
            traj.workspaceName = "";
          } else {
            if (resPid) traj.trajectoryMetadata.projectId = resPid;
            if (resUri) {
              traj.trajectoryMetadata.workspaceUris = [resUri];
              traj.workspaceUris = [resUri];
              traj.workspaces = [{ workspaceFolderAbsoluteUri: resUri }];
            }
            if (resName) traj.workspaceName = resName;
          }
          if (typeof renderConversationList === "function") {
            renderConversationList(currentTrajectories, { forceReorder: true });
          }
          window.AgyShell?.syncBreadcrumbAndContextBar?.();
        }

        window.AgyShell?.loadProjectsForShell?.(true);
        if (typeof loadConversations === "function") {
          loadConversations(true);
        }

        if (resPid === "outside-of-project") {
          showToast?.(_t("已移出项目"));
        } else {
          showToast?.(resName ? _t(`已移动到 ${resName}`) : _t("已移动到项目"));
        }
        return true;
      } catch (err) {
        showToast?.(err?.message || _t("移动失败"));
        return false;
      }
    },

    async togglePinConversation(id, pinned) {
      if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
      const prev = currentTrajectories?.[id]?.annotations?.pinned;
      if (currentTrajectories && currentTrajectories[id]) {
        if (!currentTrajectories[id].annotations) currentTrajectories[id].annotations = {};
        currentTrajectories[id].annotations.pinned = pinned;
        if (typeof renderConversationList === "function") {
          renderConversationList(currentTrajectories, { forceReorder: true });
        }
      }
      try {
        await rpc("UpdateConversationAnnotations", {
          cascadeIds: [id],
          annotations: { pinned },
          mergeAnnotations: true,
        });
        showToast?.(pinned ? _t("已置顶会话") : _t("已取消置顶"));
      } catch (_) {
        if (currentTrajectories && currentTrajectories[id]?.annotations) {
          currentTrajectories[id].annotations.pinned = prev;
          if (typeof renderConversationList === "function") {
            renderConversationList(currentTrajectories, { forceReorder: true });
          }
        }
        showToast?.(_t("置顶操作失败"));
      }
    },
  };

  window.Phase4 = Phase4;
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => Phase4.init());
  } else {
    Phase4.init();
  }
})();
