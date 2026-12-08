/**
 * AnGe-Gravity Modern Web UI Primitives (ui_primitives.js)
 *
 * Implements Modern Web Guidance patterns:
 * - Native Top-Layer <dialog> modal kit (AgyModal, replaces all blocking alert/confirm/prompt)
 * - Native Top-Layer <dialog closedby="any"> sheet controller (AgySheet)
 * - Native Top-Layer [popover="auto"] + progressive CSS Anchor Positioning controller (AgyPopover)
 * - Progressive <dialog closedby="any"> light-dismiss fallback (pointerdown+pointerup outside bounds)
 * - Unified IME composition safety guard (isImeComposing)
 * - Progressive CSS `field-sizing: content` auto-resize helper
 */
(function () {
  if (typeof window === "undefined" || typeof document === "undefined") return;

  function _tr(s) {
    return typeof window.t === "function" ? window.t(s) : s;
  }

  function _esc(str) {
    return String(str == null ? "" : str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  /**
   * IME-safe Enter guard (CJK composition safety).
   * Always returns true while an IME composition is active so Enter confirms characters instead of submitting.
   */
  function isImeComposing(e) {
    if (!e) return false;
    return Boolean(e.isComposing || e.keyCode === 229);
  }

  /**
   * Auto-resize a textarea / form field using CSS `field-sizing: content` when supported,
   * falling back to scrollHeight calculation only on unsupported browsers.
   */
  const supportsFieldSizing =
    typeof CSS !== "undefined" &&
    typeof CSS.supports === "function" &&
    CSS.supports("field-sizing", "content");

  function autoResizeField(el, maxPx = 120) {
    if (!el) return;
    if (supportsFieldSizing) {
      el.style.removeProperty("height");
      return;
    }
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight || 0, maxPx) + "px";
  }

  function _restoreFocus(el) {
    if (el && el.isConnected && typeof el.focus === "function") {
      try {
        el.focus({ preventScroll: true });
      } catch (_) {
        try { el.focus(); } catch (__) {}
      }
    }
  }

  /**
   * Progressive light-dismiss fallback for <dialog closedby="any"> on browsers without native closedBy (e.g. Safari).
   * Requires both pointerdown and pointerup outside the dialog box so text-selection drags never dismiss accidentally.
   */
  const supportsClosedBy =
    typeof HTMLDialogElement !== "undefined" &&
    "closedBy" in HTMLDialogElement.prototype;

  const _boundLightDismiss = new WeakSet();

  function installDialogLightDismiss(dialog) {
    if (!dialog || supportsClosedBy || _boundLightDismiss.has(dialog)) return;
    _boundLightDismiss.add(dialog);
    const isOutside = (e) => {
      if (e && e.target && e.target !== dialog && typeof e.target.closest === "function" && e.target.closest("[popover]")) {
        return false;
      }
      const r = dialog.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    let pressedOutside = false;
    let activePointerId = null;
    let gestureSuppressed = false;
    dialog.__agyCancelLightDismiss = () => {
      pressedOutside = false;
      gestureSuppressed = true;
    };
    if (typeof dialog.addEventListener !== "function") return;
    dialog.addEventListener("pointerdown", (e) => {
      if (dialog.getAttribute?.("data-workspace-sheet") === "1") {
        pressedOutside = false;
        return;
      }
      if (e && e.isPrimary === false) return;
      activePointerId = e && e.pointerId !== undefined ? e.pointerId : null;
      gestureSuppressed = false;
      const suppressedByPopover = Boolean(
        (_pointerGestureSeq > 0 &&
          (dialog.__agyPopOpenOnDownSeq === _pointerGestureSeq ||
            dialog.__agyChildPopDismissGestureSeq === _pointerGestureSeq)) ||
        (dialog.__agyChildPopDismissAt && (Date.now() - dialog.__agyChildPopDismissAt) < 80)
      );
      if (suppressedByPopover) {
        pressedOutside = false;
        gestureSuppressed = true;
        return;
      }
      pressedOutside = Boolean(dialog.open) && isOutside(e);
    });
    dialog.addEventListener("pointerup", (e) => {
      if (e && e.isPrimary === false) return;
      const evPointerId = e && e.pointerId !== undefined ? e.pointerId : null;
      if (activePointerId !== null && evPointerId !== null && evPointerId !== activePointerId) {
        return;
      }
      const childDismissedThisGesture = Boolean(
        (_pointerGestureSeq > 0 && dialog.__agyChildPopDismissGestureSeq === _pointerGestureSeq) ||
        (dialog.__agyChildPopDismissAt && (Date.now() - dialog.__agyChildPopDismissAt) < 80)
      );
      if (!gestureSuppressed && !childDismissedThisGesture && pressedOutside && dialog.open && isOutside(e)) {
        dialog.close("");
      }
      pressedOutside = false;
      activePointerId = null;
      gestureSuppressed = false;
    });
    dialog.addEventListener("pointercancel", () => {
      pressedOutside = false;
      activePointerId = null;
      gestureSuppressed = false;
    });
  }

  const ICONS = {
    info: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"></circle><line x1="12" y1="16" x2="12" y2="12"></line><line x1="12" y1="8" x2="12.01" y2="8"></line></svg>`,
    danger: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"></path><line x1="12" y1="9" x2="12" y2="13"></line><line x1="12" y1="17" x2="12.01" y2="17"></line></svg>`,
    lock: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="11" width="18" height="11" rx="2"></rect><path d="M7 11V7a5 5 0 0 1 10 0v4"></path></svg>`,
    branch: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="6" y1="3" x2="6" y2="15"></line><circle cx="18" cy="6" r="3"></circle><circle cx="6" cy="18" r="3"></circle><path d="M18 9a9 9 0 0 1-9 9"></path></svg>`,
    edit: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 20h9"></path><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"></path></svg>`,
    close: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg>`,
    eye: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"></path><circle cx="12" cy="12" r="3"></circle></svg>`,
    eyeOff: `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9.88 9.88a3 3 0 1 0 4.24 4.24"></path><path d="M10.73 5.08A10.43 10.43 0 0 1 12 5c7 0 10 7 10 7a13.16 13.16 0 0 1-1.67 2.68"></path><path d="M6.61 6.61A13.526 13.526 0 0 0 2 12s3 7 10 7a9.74 9.74 0 0 0 5.39-1.61"></path><line x1="2" y1="2" x2="22" y2="22"></line></svg>`,
  };

  function _openDialog(opts) {
    return new Promise((resolve) => {
      const prevFocus = typeof document !== "undefined" ? document.activeElement : null;
      let dlg = null;
      let inputEl = null;
      let settled = false;
      let disconnectObserver = null;

      const clearSensitiveInput = () => {
        if (!inputEl) return;
        try { inputEl.value = ""; } catch (_) {}
        try { inputEl.defaultValue = ""; } catch (_) {}
        try { inputEl.type = "password"; } catch (_) {}
      };

      const settle = (action, value) => {
        if (settled) return;
        settled = true;
        if (disconnectObserver) {
          try { disconnectObserver.disconnect(); } catch (_) {}
          disconnectObserver = null;
        }
        if (dlg) {
          try { dlg.returnValue = ""; } catch (_) {}
        }
        clearSensitiveInput();
        if (dlg && typeof dlg.querySelectorAll === "function") {
          dlg.querySelectorAll(".agy-popover[popover]").forEach((p) => {
            try { AgyPopover.close(p, { silent: true }); } catch (_) {}
          });
        }
        if (dlg) {
          try { dlg.remove?.(); } catch (_) {}
        }
        _restoreFocus(prevFocus);
        resolve({ action: action || "", value: value || "" });
      };

      try {
        dlg = document.createElement("dialog");
        dlg.className = "agy-modal-dialog";
        dlg.setAttribute("closedby", opts.closedby || "any");
        const titleId = `agy-modal-title-${Date.now()}-${Math.floor(Math.random() * 10000)}`;
        dlg.setAttribute("aria-labelledby", titleId);

        const iconKey = opts.icon || (opts.danger ? "danger" : opts.inputType === "password" ? "lock" : "info");
        const iconTone = opts.danger ? "is-danger" : (opts.iconTone || "");
        const titleText = opts.title || _tr("请确认");

        const badgeHtml = opts.badge
          ? `<div class="agy-modal-badge">${_esc(opts.badge)}</div>`
          : "";
        const descHtml = opts.message
          ? `<p class="agy-modal-desc">${_esc(opts.message)}${opts.codeSnippet ? ` <code class="agy-modal-code">${_esc(opts.codeSnippet)}</code>` : ""}</p>`
          : (opts.codeSnippet ? `<p class="agy-modal-desc"><code class="agy-modal-code">${_esc(opts.codeSnippet)}</code></p>` : "");

        let fieldHtml = "";
        if (opts.showInput) {
          const isPwd = opts.inputType === "password";
          const acAttr = typeof opts.autocomplete === "string" && opts.autocomplete.trim()
            ? opts.autocomplete.trim()
            : "off";
          fieldHtml = `
            <div class="agy-modal-field">
              ${opts.label ? `<label class="agy-modal-label" for="${titleId}-input">${_esc(opts.label)}</label>` : ""}
              <div class="agy-modal-input-wrap">
                <input
                  id="${titleId}-input"
                  type="${isPwd ? "password" : (opts.inputType || "text")}"
                  class="agy-modal-input${isPwd ? " has-toggle" : ""}"
                  placeholder="${_esc(opts.placeholder || "")}"
                  value="${_esc(opts.defaultValue || "")}"
                  autocomplete="${_esc(acAttr)}"
                  autofocus
                />
                ${isPwd ? `<button type="button" class="agy-modal-eye-btn" data-toggle-pwd="1" aria-label="${_esc(_tr("显示或隐藏密码"))}">${ICONS.eye}</button>` : ""}
              </div>
              ${opts.hint ? `<p class="agy-modal-hint">${_esc(opts.hint)}</p>` : ""}
            </div>
          `;
        }

        let optionsHtml = "";
        if (Array.isArray(opts.options) && opts.options.length > 0) {
          optionsHtml = `
            <div class="agy-modal-choice-list">
              ${opts.options.map((opt) => `
                <button type="submit" value="${_esc(opt.id)}" class="agy-modal-choice-item${opt.danger ? " is-danger" : ""}">
                  <span>${_esc(opt.label)}</span>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 6 15 12 9 18"></polyline></svg>
                </button>
              `).join("")}
            </div>
          `;
        }

        const actions = Array.isArray(opts.actions) ? opts.actions : [];
        const footHtml = actions.length > 0
          ? `<div class="agy-modal-foot">
              ${actions.map((act) => {
                const cls = act.variant === "danger"
                  ? "is-danger"
                  : act.variant === "primary"
                  ? "is-primary"
                  : act.variant === "ghost"
                  ? "is-ghost"
                  : "is-secondary";
                const af = act.autofocus ? " autofocus" : "";
                return `<button type="submit" value="${_esc(act.id)}" class="agy-modal-btn ${cls}"${af}>${_esc(act.label)}</button>`;
              }).join("")}
            </div>`
          : "";

        dlg.innerHTML = `
          <form method="dialog" class="agy-modal-form">
            <div class="agy-modal-head">
              <span class="agy-modal-icon ${iconTone}">${ICONS[iconKey] || ICONS.info}</span>
              <h1 id="${titleId}" class="agy-modal-title">${_esc(titleText)}</h1>
              <button type="button" class="agy-modal-close" aria-label="${_esc(_tr("关闭"))}">${ICONS.close}</button>
            </div>
            <div class="agy-modal-body">
              ${badgeHtml}
              ${descHtml}
              ${fieldHtml}
              ${optionsHtml}
            </div>
            ${footHtml}
          </form>
        `;

        document.body.appendChild(dlg);
        installDialogLightDismiss(dlg);

        inputEl = typeof dlg.querySelector === "function" ? dlg.querySelector(`#${titleId}-input`) : null;
        const closeBtn = typeof dlg.querySelector === "function" ? dlg.querySelector(".agy-modal-close") : null;
        if (closeBtn && typeof closeBtn.addEventListener === "function") {
          closeBtn.addEventListener("click", () => {
            if (typeof dlg.close === "function") dlg.close("");
            else settle("", "");
          });
        }
        const eyeBtn = typeof dlg.querySelector === "function" ? dlg.querySelector("[data-toggle-pwd]") : null;
        if (eyeBtn && inputEl) {
          eyeBtn.addEventListener("click", () => {
            const showing = inputEl.type === "text";
            inputEl.type = showing ? "password" : "text";
            eyeBtn.innerHTML = showing ? ICONS.eye : ICONS.eyeOff;
          });
        }
        if (inputEl) {
          inputEl.addEventListener("keydown", (e) => {
            if (e.key !== "Enter") return;
            if (isImeComposing(e)) {
              e.preventDefault();
              return;
            }
            e.preventDefault();
            const formEl = typeof dlg.querySelector === "function" ? dlg.querySelector(".agy-modal-form") : null;
            const footBtns = typeof dlg.querySelectorAll === "function"
              ? Array.from(dlg.querySelectorAll('.agy-modal-foot button[type="submit"]'))
              : [];
            let submitBtn = null;
            if (opts.defaultActionId) {
              submitBtn = footBtns.find((b) => b.value === opts.defaultActionId) || null;
            }
            if (!submitBtn) {
              submitBtn = footBtns.find((b) => b.classList && b.classList.contains("is-primary")) || null;
            }
            if (!submitBtn) {
              submitBtn = footBtns.find((b) => b.value === "confirm") || null;
            }
            if (submitBtn) {
              if (formEl && typeof formEl.requestSubmit === "function") {
                formEl.requestSubmit(submitBtn);
              } else if (typeof dlg.close === "function") {
                dlg.close(submitBtn.value);
              } else {
                settle(submitBtn.value, inputEl.value);
              }
              return;
            }
            const fallbackAct =
              (opts.defaultActionId ? actions.find((a) => a.id === opts.defaultActionId) : null) ||
              actions.find((a) => a.variant === "primary") ||
              actions.find((a) => a.id === "confirm") ||
              null;
            if (fallbackAct && fallbackAct.id) {
              if (typeof dlg.close === "function") {
                dlg.close(fallbackAct.id);
              } else {
                settle(fallbackAct.id, inputEl.value);
              }
            }
          });
        }

        dlg.addEventListener("close", () => {
          const action = dlg.returnValue || "";
          const value = inputEl ? inputEl.value : "";
          settle(action, value);
        });

        if (typeof MutationObserver === "function" && document.body && typeof document.body.nodeType === "number") {
          try {
            disconnectObserver = new MutationObserver(() => {
              if (!settled && dlg && dlg.isConnected === false) {
                settle("", "");
              }
            });
            disconnectObserver.observe(document.body, { childList: true });
          } catch (_) {
            disconnectObserver = null;
          }
        }

        try {
          dlg.showModal();
        } catch (_) {
          try {
            dlg.setAttribute("open", "");
          } catch (__) {
            settle("", "");
            return;
          }
        }
        if (inputEl && opts.selectAll) {
          try { inputEl.select(); } catch (_) {}
        }
      } catch (_) {
        settle("", "");
      }
    });
  }

  const AgyModal = {
    /** Non-blocking notification replacing browser alert() */
    notice(message, opts = {}) {
      const text = String(message || "");
      const duration = opts.duration || (opts.tone === "error" ? 3600 : 2800);
      if (typeof window.showToast === "function") {
        window.showToast(text, duration);
        return;
      }
      // Fallback: open a clean dismissible native dialog only if showToast is unavailable
      _openDialog({
        title: opts.title || _tr("提示"),
        message: text,
        icon: opts.tone === "error" ? "danger" : "info",
        danger: opts.tone === "error",
        actions: [{ id: "ok", label: _tr("知道了"), variant: "primary", autofocus: true }],
      });
    },

    /** Accessible confirmation dialog replacing browser confirm() */
    async confirm(input, extra = {}) {
      const cfg = typeof input === "string" ? { message: input, ...extra } : (input || {});
      const isDanger = cfg.danger !== false && /删除|终止|丢弃|解除|关停|重置|清空|中断|覆写|delete|stop|discard|remove|unbind/i.test(`${cfg.title || ""} ${cfg.message || ""}`);
      const res = await _openDialog({
        title: cfg.title || (isDanger ? _tr("确认操作") : _tr("请确认")),
        message: cfg.message || "",
        codeSnippet: cfg.codeSnippet || "",
        badge: cfg.badge || "",
        danger: Boolean(cfg.danger ?? isDanger),
        icon: cfg.icon || (Boolean(cfg.danger ?? isDanger) ? "danger" : "info"),
        actions: [
          { id: "cancel", label: cfg.cancelLabel || _tr("取消"), variant: "secondary", autofocus: Boolean(cfg.danger ?? isDanger) },
          { id: "confirm", label: cfg.confirmLabel || (Boolean(cfg.danger ?? isDanger) ? _tr("确认") : _tr("确定")), variant: Boolean(cfg.danger ?? isDanger) ? "danger" : "primary", autofocus: !Boolean(cfg.danger ?? isDanger) },
        ],
      });
      return res.action === "confirm";
    },

    /** Accessible text/password prompt replacing browser prompt() */
    async prompt(input, defaultValueArg = "") {
      const cfg = typeof input === "string"
        ? { title: _tr("输入信息"), message: input, defaultValue: defaultValueArg }
        : (input || {});
      const res = await _openDialog({
        title: cfg.title || _tr("输入信息"),
        message: cfg.message || "",
        badge: cfg.badge || "",
        label: cfg.label || "",
        placeholder: cfg.placeholder || "",
        defaultValue: cfg.defaultValue ?? defaultValueArg ?? "",
        hint: cfg.hint || "",
        inputType: cfg.inputType || "text",
        autocomplete: cfg.autocomplete,
        defaultActionId: cfg.defaultActionId || "confirm",
        icon: cfg.icon || (cfg.inputType === "password" ? "lock" : "edit"),
        showInput: true,
        selectAll: Boolean(cfg.selectAll),
        actions: [
          { id: "cancel", label: cfg.cancelLabel || _tr("取消"), variant: "secondary" },
          { id: "confirm", label: cfg.confirmLabel || _tr("确认"), variant: "primary" },
        ],
      });
      if (res.action !== "confirm") return null;
      return res.value;
    },

    /** Multi-action choice / form dialog (replaces ambiguous confirm/prompt menus) */
    async choice(cfg = {}) {
      const res = await _openDialog({
        title: cfg.title || _tr("请选择操作"),
        message: cfg.message || "",
        badge: cfg.badge || "",
        label: cfg.label || "",
        placeholder: cfg.placeholder || "",
        defaultValue: cfg.defaultValue || "",
        hint: cfg.hint || "",
        inputType: cfg.inputType || "text",
        autocomplete: cfg.autocomplete,
        defaultActionId: cfg.defaultActionId,
        icon: cfg.icon || "info",
        danger: Boolean(cfg.danger),
        showInput: Boolean(cfg.showInput),
        options: cfg.options || [],
        actions: cfg.actions || [{ id: "", label: _tr("取消"), variant: "ghost" }],
      });
      if (!res.action) return null;
      return res;
    },
  };

  function _resolveEl(target) {
    if (!target) return null;
    if (typeof target === "string") {
      return typeof document.getElementById === "function" ? document.getElementById(target) : null;
    }
    return target;
  }

  /**
   * Unified Top-Layer <dialog closedby="any"> Sheet Controller.
   * On mobile (< 700px) opens as native Top-Layer modal (`showModal()`);
   * On wide split workbench (>= 700px) opens non-modal (`show()`) fitted strictly inside the
   * right-hand workspace card bounds so the left sidebar stays live and expand/collapse stays in sync.
   */
  const _workspaceSheetStack = [];
  let _workspaceEscBound = false;
  const _standaloneRootSheetIds = new Set([
    "sheet-settings",
    "sheet-new",
    "sheet-quota",
    "sheet-pairing",
    "sheet-workflows",
  ]);

  function _isWideSplitViewport() {
    return typeof window !== "undefined" && typeof window.innerWidth === "number" && window.innerWidth >= 700;
  }

  function _isWorkspaceEmbeddableSheet(dlg) {
    if (!dlg || typeof dlg.show !== "function") return false;
    const cl = dlg.classList;
    if (!cl) return false;
    return (
      cl.contains("agy-sheet-dialog") ||
      cl.contains("agy-active-tasks-dialog") ||
      cl.contains("v233-dialog")
    );
  }

  function _ensureSheetFullscreenBtn(dlg) {
    if (!dlg || typeof dlg.querySelectorAll !== "function" || typeof document === "undefined") return;
    const headers = dlg.querySelectorAll(".sheet-header, .v233-dialog-head");
    if (!headers || !headers.length) return;
    headers.forEach((hdr) => {
      if (!hdr || hdr.querySelector("[data-agy-fullscreen-toggle]")) return;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "agy-icon-btn agy-sheet-fullscreen-btn";
      btn.setAttribute("data-agy-fullscreen-toggle", "1");
      btn.setAttribute("aria-pressed", "false");
      btn.setAttribute("aria-label", _tr("全屏展开"));
      btn.title = _tr("全屏展开");
      btn.innerHTML = `<svg class="agy-fs-icon-expand" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 3 21 3 21 9"></polyline><polyline points="9 21 3 21 3 15"></polyline><line x1="21" y1="3" x2="14" y2="10"></line><line x1="3" y1="21" x2="10" y2="14"></line></svg><svg class="agy-fs-icon-exit hidden" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="4 14 10 14 10 20"></polyline><polyline points="20 10 14 10 14 4"></polyline><line x1="14" y1="10" x2="21" y2="3"></line><line x1="3" y1="21" x2="10" y2="14"></line></svg>`;
      hdr.appendChild(btn);
    });
    window.AgyShell?.syncFullscreenButtons?.();
  }

  function _setDialogClosedBy(dlg, mode) {
    if (!dlg) return;
    try {
      dlg.setAttribute?.("closedby", mode);
    } catch (_) {}
    try {
      if ("closedBy" in dlg) dlg.closedBy = mode;
    } catch (_) {}
  }

  function _syncWorkspaceSheetZOrder() {
    for (let i = _workspaceSheetStack.length - 1; i >= 0; i--) {
      const item = _workspaceSheetStack[i];
      if (!item || !item.open || item.getAttribute?.("data-workspace-sheet") !== "1") {
        _workspaceSheetStack.splice(i, 1);
      }
    }
    _workspaceSheetStack.forEach((item, idx) => {
      if (item && item.style) {
        item.style.zIndex = String(60 + idx * 2);
      }
    });
  }

  let _cardInsetSyncBound = false;
  let _cardInsetRafId = 0;

  function _syncWorkspaceCardInsets() {
    if (typeof document === "undefined" || typeof window === "undefined") return;
    const root = document.documentElement;
    if (!root || !root.style || typeof root.style.setProperty !== "function") return;
    if (!_isWideSplitViewport() || root.getAttribute?.("data-workspace-fullscreen") === "1") {
      root.removeAttribute?.("data-workspace-card-synced");
      return;
    }
    const card = typeof document.getElementById === "function" ? document.getElementById("agy-workspace-card") : null;
    if (!card || typeof card.getBoundingClientRect !== "function") return;
    const rect = card.getBoundingClientRect();
    if (!rect || rect.width < 100 || rect.height < 100) return;

    const vw = window.innerWidth || root.clientWidth || 0;
    const vh = window.innerHeight || root.clientHeight || 0;
    if (vw <= 0 || vh <= 0) return;

    const top = Math.max(0, rect.top);
    const left = Math.max(0, rect.left);
    const right = Math.max(0, vw - rect.right);
    const bottom = Math.max(0, vh - rect.bottom);
    root.style.setProperty("--agy-card-top", `${top.toFixed(2)}px`);
    root.style.setProperty("--agy-card-left", `${left.toFixed(2)}px`);
    root.style.setProperty("--agy-card-right", `${right.toFixed(2)}px`);
    root.style.setProperty("--agy-card-bottom", `${bottom.toFixed(2)}px`);

    const viewChat = document.getElementById("view-chat");
    if (viewChat && typeof viewChat.getBoundingClientRect === "function") {
      const chatRect = viewChat.getBoundingClientRect();
      if (chatRect && chatRect.width > 0 && chatRect.height > 0) {
        root.style.setProperty("--agy-card-in-chat-top", `${Math.max(0, rect.top - chatRect.top).toFixed(2)}px`);
        root.style.setProperty("--agy-card-in-chat-left", `${Math.max(0, rect.left - chatRect.left).toFixed(2)}px`);
        root.style.setProperty("--agy-card-in-chat-right", `${Math.max(0, chatRect.right - rect.right).toFixed(2)}px`);
        root.style.setProperty("--agy-card-in-chat-bottom", `${Math.max(0, chatRect.bottom - rect.bottom).toFixed(2)}px`);
      }
    }
    root.setAttribute("data-workspace-card-synced", "1");
  }

  function _scheduleWorkspaceCardInsetSync() {
    _syncWorkspaceCardInsets();
    if (typeof requestAnimationFrame === "function") {
      if (_cardInsetRafId) cancelAnimationFrame(_cardInsetRafId);
      _cardInsetRafId = requestAnimationFrame(() => {
        _cardInsetRafId = 0;
        _syncWorkspaceCardInsets();
      });
    }
  }

  function _bindWorkspaceCardInsetSync() {
    if (_cardInsetSyncBound || typeof window === "undefined" || typeof document === "undefined") return;
    _cardInsetSyncBound = true;
    if (typeof window.addEventListener === "function") {
      window.addEventListener("resize", _scheduleWorkspaceCardInsetSync, { passive: true });
    }
    const byId = (id) => (typeof document.getElementById === "function" ? document.getElementById(id) : null);
    if (typeof ResizeObserver === "function") {
      try {
        const ro = new ResizeObserver(() => _scheduleWorkspaceCardInsetSync());
        const card = byId("agy-workspace-card");
        const hdr = byId("agy-chat-header");
        if (card) ro.observe(card);
        if (hdr) ro.observe(hdr);
      } catch (_) {}
    }
    if (typeof MutationObserver === "function" && document.documentElement) {
      try {
        const mo = new MutationObserver(() => {
          _scheduleWorkspaceCardInsetSync();
          setTimeout(_syncWorkspaceCardInsets, 220);
        });
        mo.observe(document.documentElement, {
          attributes: true,
          attributeFilter: ["data-header-tray-open", "data-sidebar-collapsed", "data-workspace-fullscreen", "data-ios-standalone", "data-kb-open"],
        });
      } catch (_) {}
    }
    const hdr = byId("agy-chat-header");
    hdr?.addEventListener?.("transitionend", _scheduleWorkspaceCardInsetSync, { passive: true });
    const appShell = byId("app");
    appShell?.addEventListener?.("transitionend", _scheduleWorkspaceCardInsetSync, { passive: true });
    _scheduleWorkspaceCardInsetSync();
  }

  function _bindWorkspaceEscDismiss() {
    if (_workspaceEscBound || typeof document === "undefined" || typeof document.addEventListener !== "function") return;
    _workspaceEscBound = true;
    document.addEventListener("keydown", (ev) => {
      if (!ev || ev.key !== "Escape" || ev.defaultPrevented) return;
      if (_workspaceSheetStack.length === 0) return;
      // Do not intercept Escape if a true top-layer modal (e.g., lightbox/confirm) is open above
      if (typeof document.querySelector === "function" && document.querySelector("dialog:modal")) return;
      _syncWorkspaceSheetZOrder();
      const top = _workspaceSheetStack[_workspaceSheetStack.length - 1];
      if (top && top.open) {
        ev.preventDefault();
        AgySheet.close(top);
      }
    });
  }

  const AgySheet = {
    bind(target, opts = {}) {
      const dlg = _resolveEl(target);
      if (!dlg) return null;
      if (typeof opts.onClose === "function") {
        dlg.__agySheetOnClose = opts.onClose;
      }
      if (!dlg.__agySheetBound) {
        dlg.__agySheetBound = true;
        if (typeof dlg.getAttribute === "function" && !dlg.getAttribute("closedby") && typeof dlg.setAttribute === "function") {
          dlg.setAttribute("closedby", "any");
        }
        installDialogLightDismiss(dlg);
        if (typeof dlg.addEventListener === "function") {
          dlg.addEventListener("close", () => {
            dlg.classList?.add("hidden");
            if (dlg.getAttribute?.("data-workspace-sheet") === "1") {
              _setDialogClosedBy(dlg, "any");
            }
            dlg.removeAttribute?.("data-workspace-sheet");
            if (dlg.style) dlg.style.zIndex = "";
            const idx = _workspaceSheetStack.indexOf(dlg);
            if (idx >= 0) {
              _workspaceSheetStack.splice(idx, 1);
              _syncWorkspaceSheetZOrder();
            }
            if (typeof dlg.querySelectorAll === "function") {
              dlg.querySelectorAll(".agy-popover[popover]").forEach((p) => {
                try { AgyPopover.close(p); } catch (_) {}
              });
            }
            const card = typeof dlg.querySelector === "function" ? dlg.querySelector(".ios-sheet-card") : null;
            if (card && card.style) {
              card.style.transform = "";
              card.style.transition = "";
            }
            if (!dlg.__agySheetSuppressOnClose && !dlg.__agySheetInOnClose && typeof dlg.__agySheetOnClose === "function") {
              dlg.__agySheetInOnClose = true;
              try {
                dlg.__agySheetOnClose(dlg);
              } catch (_) {
              } finally {
                dlg.__agySheetInOnClose = false;
              }
            }
            const prevFocus = dlg.__agySheetPrevFocus;
            dlg.__agySheetPrevFocus = null;
            if (prevFocus && prevFocus !== dlg) {
              _restoreFocus(prevFocus);
            }
          });
        }
      }
      return dlg;
    },

    closeWorkspaceSheets(exceptDlg = null) {
      const snapshot = _workspaceSheetStack.slice();
      for (let i = snapshot.length - 1; i >= 0; i--) {
        const d = snapshot[i];
        if (d && d !== exceptDlg) {
          this.close(d);
        }
      }
    },

    open(target, opts = {}) {
      const dlg = this.bind(target, opts);
      if (!dlg || dlg.isConnected === false) return null;
      if (!this.isOpen(dlg)) {
        dlg.__agySheetPrevFocus = typeof document !== "undefined" ? document.activeElement : null;
      }
      const useWorkspaceNonModal = _isWideSplitViewport() && _isWorkspaceEmbeddableSheet(dlg);
      if (useWorkspaceNonModal && _standaloneRootSheetIds.has(dlg.id)) {
        this.closeWorkspaceSheets(dlg);
      }
      dlg.classList?.remove("hidden");
      if (useWorkspaceNonModal) {
        _bindWorkspaceCardInsetSync();
        _scheduleWorkspaceCardInsetSync();
        _bindWorkspaceEscDismiss();
        _ensureSheetFullscreenBtn(dlg);
        dlg.setAttribute?.("data-workspace-sheet", "1");
        _setDialogClosedBy(dlg, "none");
        if (!dlg.open) {
          try {
            dlg.show();
          } catch (_) {
            dlg.setAttribute?.("open", "");
          }
        }
        const existingIdx = _workspaceSheetStack.indexOf(dlg);
        if (existingIdx >= 0) _workspaceSheetStack.splice(existingIdx, 1);
        _workspaceSheetStack.push(dlg);
        _syncWorkspaceSheetZOrder();
      } else if (typeof dlg.showModal === "function") {
        dlg.removeAttribute?.("data-workspace-sheet");
        _setDialogClosedBy(dlg, "any");
        if (!dlg.open) {
          try {
            dlg.showModal();
          } catch (_) {
            dlg.setAttribute?.("open", "");
          }
        }
      } else {
        dlg.setAttribute?.("open", "");
      }
      if (!dlg.querySelector?.("[autofocus]")) {
        if (typeof dlg.hasAttribute === "function" && !dlg.hasAttribute("tabindex")) {
          dlg.setAttribute?.("tabindex", "-1");
        }
        try { dlg.focus?.({ preventScroll: true }); } catch (_) {}
      }
      return dlg;
    },

    close(target, opts = {}) {
      const dlg = _resolveEl(target);
      if (!dlg) return;
      const wasOpen = this.isOpen(dlg);
      dlg.classList?.add("hidden");
      if (dlg.getAttribute?.("data-workspace-sheet") === "1") {
        _setDialogClosedBy(dlg, "any");
      }
      dlg.removeAttribute?.("data-workspace-sheet");
      if (dlg.style) dlg.style.zIndex = "";
      const sIdx = _workspaceSheetStack.indexOf(dlg);
      if (sIdx >= 0) {
        _workspaceSheetStack.splice(sIdx, 1);
        _syncWorkspaceSheetZOrder();
      }
      if (opts.silent) dlg.__agySheetSuppressOnClose = true;
      try {
        if (typeof dlg.close === "function" && dlg.open) {
          try {
            dlg.close(opts.returnValue || "");
          } catch (_) {
            dlg.removeAttribute?.("open");
            const prevFocus = dlg.__agySheetPrevFocus;
            dlg.__agySheetPrevFocus = null;
            if (prevFocus && prevFocus !== dlg) _restoreFocus(prevFocus);
          }
        } else {
          dlg.removeAttribute?.("open");
          if (wasOpen && !opts.silent && !dlg.__agySheetInOnClose && typeof dlg.__agySheetOnClose === "function") {
            dlg.__agySheetInOnClose = true;
            try {
              dlg.__agySheetOnClose(dlg);
            } catch (_) {
            } finally {
              dlg.__agySheetInOnClose = false;
            }
          }
          const prevFocus = dlg.__agySheetPrevFocus;
          dlg.__agySheetPrevFocus = null;
          if (wasOpen && prevFocus && prevFocus !== dlg) {
            _restoreFocus(prevFocus);
          }
        }
      } finally {
        dlg.__agySheetSuppressOnClose = false;
      }
    },

    syncWorkspaceBounds() {
      _scheduleWorkspaceCardInsetSync();
    },

    isOpen(target) {
      const dlg = _resolveEl(target);
      if (!dlg) return false;
      if (typeof dlg.showModal === "function" || typeof dlg.show === "function") {
        return Boolean(dlg.open);
      }
      return Boolean(dlg.classList ? !dlg.classList.contains("hidden") : dlg.hasAttribute?.("open"));
    },
  };

  /**
   * Unified Top-Layer [popover="auto"] + Progressive CSS Anchor Positioning Controller.
   * Uses native Top-Layer popover (zero z-index conflicts + native Esc/light-dismiss) and
   * declarative CSS Anchor Positioning (`anchor-name`/`position-anchor`/`position-area`/`position-try-fallbacks`)
   * when supported, falling back cleanly to caller-provided geometric positioning otherwise.
   */
  const supportsPopover =
    typeof HTMLElement !== "undefined" &&
    "popover" in HTMLElement.prototype &&
    typeof HTMLElement.prototype.showPopover === "function" &&
    typeof HTMLElement.prototype.hidePopover === "function";

  const supportsAnchorPositioning =
    typeof CSS !== "undefined" &&
    typeof CSS.supports === "function" &&
    CSS.supports("anchor-name", "--agy-anchor-probe") &&
    CSS.supports("position-area", "top") &&
    CSS.supports("position-try-fallbacks", "flip-block");

  let _pointerGestureSeq = 0;
  let _activePointerGesture = null;
  const _justDismissedPopovers = [];

  function _clearTrackedJustDismissed(matchSeq) {
    for (let i = _justDismissedPopovers.length - 1; i >= 0; i--) {
      const p = _justDismissedPopovers[i];
      if (!p || !p.__agyPopJustDismissed) {
        _justDismissedPopovers.splice(i, 1);
        continue;
      }
      if (matchSeq === undefined || p.__agyPopJustDismissed.gestureSeq === matchSeq) {
        p.__agyPopJustDismissed = null;
        _justDismissedPopovers.splice(i, 1);
      }
    }
  }

  function _hasOpenAutoPopover(root) {
    if (!supportsPopover || !root || typeof root.querySelectorAll !== "function") return false;
    let pops = [];
    try { pops = root.querySelectorAll("[popover]"); } catch (_) { return false; }
    for (let i = 0; i < pops.length; i++) {
      const p = pops[i];
      if (!p) continue;
      const mode = typeof p.getAttribute === "function" ? String(p.getAttribute("popover") || "").toLowerCase() : "";
      if (mode === "manual") continue;
      if (_isNativePopoverOpen(p)) return true;
    }
    return false;
  }

  if (typeof document.addEventListener === "function") {
    document.addEventListener("pointerdown", (e) => {
      if (e && e.isPrimary === false) return;
      _pointerGestureSeq += 1;
      const target = e && e.target ? e.target : null;
      _activePointerGesture = {
        seq: _pointerGestureSeq,
        target,
        pointerId: e ? e.pointerId : undefined,
        at: Date.now(),
      };
      _clearTrackedJustDismissed();
      const activeDlg = _resolveActiveModalDialog(target);
      if (activeDlg && _hasOpenAutoPopover(activeDlg)) {
        activeDlg.__agyPopOpenOnDownSeq = _pointerGestureSeq;
      }
    }, true);

    document.addEventListener("click", () => {
      if (_justDismissedPopovers.length === 0) return;
      const curSeq = _pointerGestureSeq;
      if (typeof setTimeout === "function") {
        setTimeout(() => {
          _clearTrackedJustDismissed(curSeq);
        }, 0);
      } else {
        _clearTrackedJustDismissed(curSeq);
      }
    }, false);

    document.addEventListener("pointercancel", () => {
      _activePointerGesture = null;
      _clearTrackedJustDismissed();
    }, true);
  }

  function _isNativePopoverOpen(el) {
    if (!supportsPopover || !el || typeof el.matches !== "function") return false;
    try {
      return el.matches(":popover-open");
    } catch (_) {
      return false;
    }
  }

  function _clearPopoverAnchor(el) {
    const meta = el && el.__agyPopMeta;
    if (!meta) return;
    if (meta.anchorEl && meta.anchorEl.style && typeof meta.anchorEl.style.removeProperty === "function") {
      try {
        const cur = typeof meta.anchorEl.style.getPropertyValue === "function"
          ? meta.anchorEl.style.getPropertyValue("anchor-name").trim()
          : "";
        if (!meta.anchorName || !cur || cur === meta.anchorName) {
          meta.anchorEl.style.removeProperty("anchor-name");
        }
      } catch (_) {}
    }
    const target = meta.anchorTargetEl || el;
    if (target) {
      if (target.style && typeof target.style.removeProperty === "function") {
        try { target.style.removeProperty("position-anchor"); } catch (_) {}
      }
      target.removeAttribute?.("data-anchor-pos");
    }
  }

  function _resolveActiveModalDialog(anchorEl) {
    let hostDialog = null;
    if (anchorEl && typeof anchorEl.closest === "function") {
      try { hostDialog = anchorEl.closest("dialog:modal"); } catch (_) {}
      if (!hostDialog) {
        try { hostDialog = anchorEl.closest("dialog[open]"); } catch (_) {}
      }
    }
    if (!hostDialog && typeof document.querySelectorAll === "function") {
      let modals = [];
      try { modals = Array.from(document.querySelectorAll("dialog:modal")); } catch (_) {}
      if (!modals.length) {
        try { modals = Array.from(document.querySelectorAll("dialog[open]")); } catch (_) {}
      }
      hostDialog = modals.length ? modals[modals.length - 1] : null;
    }
    return hostDialog;
  }

  function _restorePopoverHome(el) {
    if (!el) return;
    const home = (el.__agyPopHomeParent && el.__agyPopHomeParent.isConnected !== false)
      ? el.__agyPopHomeParent
      : document.body;
    if (home && el.parentNode && el.parentNode !== home && typeof home.appendChild === "function") {
      home.appendChild(el);
    }
  }

  function _recordChildPopoverDismissed(el) {
    if (!el) return;
    let hostDlg = null;
    if (el.parentNode && String(el.parentNode.tagName || "").toUpperCase() === "DIALOG") {
      hostDlg = el.parentNode;
    } else if (typeof el.closest === "function") {
      try { hostDlg = el.closest("dialog"); } catch (_) {}
    }
    if (!hostDlg) return;
    hostDlg.__agyChildPopDismissGestureSeq = _pointerGestureSeq;
    hostDlg.__agyChildPopDismissAt = Date.now();
    if (typeof hostDlg.__agyCancelLightDismiss === "function") {
      hostDlg.__agyCancelLightDismiss();
    }
  }

  function _recordJustDismissedIfFromAnchor(el) {
    const meta = el && el.__agyPopMeta;
    const anchorEl = meta && meta.anchorEl ? meta.anchorEl : null;
    if (!anchorEl || !_activePointerGesture || !_activePointerGesture.target) return;
    const target = _activePointerGesture.target;
    const fromSameAnchor = Boolean(
      anchorEl === target ||
      (typeof anchorEl.contains === "function" && anchorEl.contains(target))
    );
    if (fromSameAnchor) {
      el.__agyPopJustDismissed = {
        anchorEl,
        gestureSeq: _activePointerGesture.seq,
        at: Date.now(),
      };
      if (_justDismissedPopovers.indexOf(el) === -1) {
        _justDismissedPopovers.push(el);
      }
    }
  }

  const AgyPopover = {
    supportsPopover,
    supportsAnchorPositioning,

    ensure(target, mode = "auto") {
      const el = _resolveEl(target);
      if (!el) return null;
      el.classList?.add("agy-popover");
      if (!el.__agyPopHomeParent && el.parentNode && String(el.parentNode.tagName || "").toUpperCase() !== "DIALOG") {
        el.__agyPopHomeParent = el.parentNode;
      }
      if (supportsPopover && typeof el.setAttribute === "function") {
        if (!el.getAttribute?.("popover")) {
          el.setAttribute("popover", mode);
        }
      }
      if (!el.__agyPopBound) {
        el.__agyPopBound = true;
        if (typeof el.addEventListener === "function") {
          el.addEventListener("beforetoggle", (e) => {
            if (!e || e.newState !== "closed") return;
            const seq = el.__agyPopSeq || 0;
            if (el.__agyPopSilentSeq === seq) return;
            _recordChildPopoverDismissed(el);
            _recordJustDismissedIfFromAnchor(el);
          });
          el.addEventListener("toggle", (e) => {
            if (!e || e.newState !== "closed") return;
            if (_isNativePopoverOpen(el)) return;
            const seq = el.__agyPopSeq || 0;
            if (el.__agyPopHandledCloseSeq === seq && !el.__agyPopMeta) {
              _restorePopoverHome(el);
              return;
            }
            el.__agyPopHandledCloseSeq = seq;
            const wasSilent = el.__agyPopSilentSeq === seq;
            if (!wasSilent) {
              _recordChildPopoverDismissed(el);
              _recordJustDismissedIfFromAnchor(el);
            }
            const meta = el.__agyPopMeta || {};
            _clearPopoverAnchor(el);
            el.classList?.add("hidden");
            _restorePopoverHome(el);
            const onClose = meta.onClose;
            el.__agyPopMeta = null;
            if (!wasSilent && typeof onClose === "function") {
              try { onClose(el, { native: true }); } catch (_) {}
            }
          });
        }
      }
      return el;
    },

    wasJustDismissedBy(target, anchorEl) {
      const el = _resolveEl(target);
      if (!el || !anchorEl) return false;
      const rec = el.__agyPopJustDismissed;
      if (!rec) return false;
      const sameGesture = rec.anchorEl === anchorEl &&
        _activePointerGesture &&
        rec.gestureSeq === _activePointerGesture.seq;
      el.__agyPopJustDismissed = null;
      return Boolean(sameGesture);
    },

    applyAnchor(target, anchorEl, anchorTargetEl, opts = {}) {
      const el = _resolveEl(target);
      if (!el) return false;
      const targetNode = anchorTargetEl || el;
      const anchorName = opts.anchorName || "";
      const canAnchor = Boolean(
        supportsAnchorPositioning &&
        opts.useAnchorPositioning !== false &&
        anchorEl &&
        anchorEl.style &&
        typeof anchorEl.style.setProperty === "function" &&
        targetNode &&
        targetNode.style &&
        typeof targetNode.style.setProperty === "function" &&
        anchorName
      );
      if (!canAnchor) {
        targetNode?.style?.removeProperty?.("position-anchor");
        targetNode?.removeAttribute?.("data-anchor-pos");
        return false;
      }
      if (el.__agyPopMeta) {
        el.__agyPopMeta.anchorEl = anchorEl;
        el.__agyPopMeta.anchorTargetEl = targetNode;
        el.__agyPopMeta.anchorName = anchorName;
      }
      anchorEl.style.setProperty("anchor-name", anchorName);
      targetNode.style.setProperty("position-anchor", anchorName);
      const posKey = `${opts.placement === "below" ? "below" : "above"}-${opts.align === "end" ? "end" : "start"}`;
      targetNode.setAttribute?.("data-anchor-pos", posKey);
      targetNode.style.left = "";
      targetNode.style.right = "";
      targetNode.style.top = "";
      targetNode.style.bottom = "";
      return true;
    },

    open(target, opts = {}) {
      const el = this.ensure(target, opts.mode || "auto");
      if (!el) return { opened: false, usedAnchor: false, toggledOff: false };
      const anchorEl = opts.anchorEl || null;
      if (opts.skipToggleGuard !== true && anchorEl && this.wasJustDismissedBy(el, anchorEl)) {
        return { opened: false, usedAnchor: false, toggledOff: true };
      }
      _clearPopoverAnchor(el);

      // Reparent inside active modal <dialog> before showPopover() so the popover is NOT inert!
      const hostDialog = _resolveActiveModalDialog(anchorEl);
      const targetParent = hostDialog || el.__agyPopHomeParent || document.body;
      if (targetParent && el.parentNode !== targetParent && typeof targetParent.appendChild === "function") {
        if (_isNativePopoverOpen(el) && typeof el.hidePopover === "function") {
          el.__agyPopSilentSeq = el.__agyPopSeq || 0;
          try { el.hidePopover(); } catch (_) {}
        }
        targetParent.appendChild(el);
      }

      const nextSeq = (el.__agyPopSeq || 0) + 1;
      el.__agyPopSeq = nextSeq;
      el.__agyPopHandledCloseSeq = 0;

      const anchorTargetEl = opts.anchorTargetEl || el;
      el.__agyPopMeta = {
        anchorEl,
        anchorTargetEl,
        anchorName: opts.anchorName || "",
        onClose: typeof opts.onClose === "function" ? opts.onClose : null,
      };
      el.classList?.remove("hidden");
      const usedAnchor = this.applyAnchor(el, anchorEl, anchorTargetEl, opts);

      if (supportsPopover && typeof el.showPopover === "function") {
        if (!_isNativePopoverOpen(el)) {
          let showFailed = false;
          try {
            el.showPopover();
          } catch (_) {
            showFailed = true;
          }
          if (showFailed || !_isNativePopoverOpen(el)) {
            _clearPopoverAnchor(el);
            el.classList?.add("hidden");
            el.__agyPopMeta = null;
            _restorePopoverHome(el);
            return { opened: false, usedAnchor: false, toggledOff: false };
          }
        }
      }

      if (!usedAnchor && typeof opts.fallbackPosition === "function") {
        opts.fallbackPosition(el, anchorEl);
      }
      return { opened: true, usedAnchor, toggledOff: false };
    },

    close(target, opts = {}) {
      const el = _resolveEl(target);
      if (!el) return;
      const meta = el.__agyPopMeta;
      const seq = el.__agyPopSeq || 0;
      if (opts.silent) {
        el.__agyPopSilentSeq = seq;
      } else {
        _recordChildPopoverDismissed(el);
      }
      _clearPopoverAnchor(el);
      el.classList?.add("hidden");
      if (supportsPopover && typeof el.hidePopover === "function" && _isNativePopoverOpen(el)) {
        try {
          el.hidePopover();
        } catch (_) {}
        _restorePopoverHome(el);
        if (opts.silent) {
          el.__agyPopHandledCloseSeq = seq;
          el.__agyPopMeta = null;
        }
      } else {
        el.__agyPopHandledCloseSeq = seq;
        el.__agyPopMeta = null;
        _restorePopoverHome(el);
        if (!opts.silent && meta && typeof meta.onClose === "function") {
          try { meta.onClose(el, { native: false }); } catch (_) {}
        }
      }
    },

    syncWorkspaceBounds() {
      _scheduleWorkspaceCardInsetSync();
    },

    isOpen(target) {
      const el = _resolveEl(target);
      if (!el) return false;
      if (supportsPopover && typeof el.hasAttribute === "function" && el.hasAttribute("popover")) {
        return _isNativePopoverOpen(el);
      }
      if (_isNativePopoverOpen(el)) return true;
      return Boolean(el.classList && !el.classList.contains("hidden"));
    },
  };

  // =========================================================================
  // Global Custom Tooltip Controller (replaces all native browser title boxes,
  // enforces global corner radius & user font scale, suppresses redundant tips)
  // =========================================================================
  const TOOLTIP_SKIP_TAGS = new Set(["IFRAME", "TITLE", "LINK", "STYLE", "SCRIPT", "META", "HEAD", "HTML", "BODY"]);
  const tooltipState = {
    installed: false,
    el: null,
    target: null,
    timer: null,
    visible: false,
    observer: null,
  };

  function _normTipText(s) {
    return String(s || "").replace(/\s+/g, " ").trim();
  }

  function _absorbNativeTitle(el) {
    if (!el || el.nodeType !== 1 || typeof el.hasAttribute !== "function" || !el.hasAttribute("title")) return;
    if (TOOLTIP_SKIP_TAGS.has(String(el.tagName || "").toUpperCase())) return;
    const raw = _normTipText(el.getAttribute("title"));
    try { el.removeAttribute("title"); } catch (_) {}
    if (!raw) return;
    if (el.getAttribute("data-agy-no-tip") === "1") return;
    if (!el.hasAttribute("data-agy-tip")) {
      try { el.setAttribute("data-agy-tip", raw); } catch (_) {}
    }
  }

  function _absorbNativeTitleChain(node) {
    let cur = node && node.nodeType === 1 ? node : (node && node.parentElement ? node.parentElement : null);
    let steps = 0;
    while (cur && steps < 12) {
      if (typeof cur.hasAttribute === "function" && cur.hasAttribute("title")) {
        _absorbNativeTitle(cur);
      }
      cur = cur.parentElement;
      steps++;
    }
  }

  function _scrubNativeTitles(root) {
    const scope = root && typeof root.querySelectorAll === "function" ? root : (typeof document !== "undefined" ? document : null);
    if (!scope || typeof scope.querySelectorAll !== "function") return;
    try {
      const list = scope.querySelectorAll("[title]");
      for (let i = 0; i < list.length; i++) {
        _absorbNativeTitle(list[i]);
      }
    } catch (_) {}
  }

  function _isVisuallyTruncated(el) {
    if (!el || el.nodeType !== 1 || typeof getComputedStyle !== "function") return false;
    const check = (n) => {
      if (!n || n.nodeType !== 1) return false;
      try {
        const cs = getComputedStyle(n);
        const clipX = cs.overflowX === "hidden" || cs.overflowX === "clip" || cs.textOverflow === "ellipsis";
        const clipY = cs.overflowY === "hidden" || cs.overflowY === "clip" || (cs.webkitLineClamp && cs.webkitLineClamp !== "none");
        if (clipX && n.scrollWidth > n.clientWidth + 1.5) return true;
        if (clipY && n.scrollHeight > n.clientHeight + 1.5) return true;
      } catch (_) {}
      return false;
    };
    if (check(el)) return true;
    if (typeof el.querySelectorAll === "function") {
      const kids = el.querySelectorAll(".agy-task-title, .agy-proj-name, .agy-tree-item-title, .diff-path, .image-thumb-name, span, div, p, a");
      for (let i = 0; i < kids.length && i < 12; i++) {
        if (check(kids[i])) return true;
      }
    }
    return false;
  }

  function _isRedundantTip(host, tipText) {
    const tipNorm = _normTipText(tipText);
    if (!tipNorm || !host) return true;
    const hostText = _normTipText(host.innerText || host.textContent);
    if (!hostText) return false;
    if (hostText === tipNorm) {
      return !_isVisuallyTruncated(host);
    }
    if (typeof host.querySelectorAll === "function") {
      const kids = host.querySelectorAll(".agy-task-title, .agy-proj-name, .agy-tree-item-title, .diff-path, .image-thumb-name, span, div, p, a, h1, h2, h3, h4, h5, h6");
      for (let i = 0; i < kids.length && i < 16; i++) {
        const c = kids[i];
        if (_normTipText(c.innerText || c.textContent) === tipNorm) {
          return !_isVisuallyTruncated(c);
        }
      }
    }
    return false;
  }

  function _ensureTooltipEl() {
    if (tooltipState.el && tooltipState.el.isConnected !== false) return tooltipState.el;
    if (typeof document === "undefined" || typeof document.createElement !== "function") return null;
    let el = typeof document.getElementById === "function" ? document.getElementById("agy-global-tooltip") : null;
    if (!el) {
      el = document.createElement("div");
      el.id = "agy-global-tooltip";
      el.className = "agy-global-tooltip";
      el.setAttribute("role", "tooltip");
      el.setAttribute("aria-hidden", "true");
      if (supportsPopover) {
        try { el.setAttribute("popover", "manual"); } catch (_) {}
      }
      if (document.body && typeof document.body.appendChild === "function") {
        document.body.appendChild(el);
      }
    }
    tooltipState.el = el;
    return el;
  }

  function _hideTooltip() {
    if (tooltipState.timer) {
      clearTimeout(tooltipState.timer);
      tooltipState.timer = null;
    }
    tooltipState.target = null;
    tooltipState.visible = false;
    const el = tooltipState.el;
    if (el) {
      el.classList?.remove("is-visible");
      el.setAttribute?.("aria-hidden", "true");
      if (supportsPopover && typeof el.hidePopover === "function" && _isNativePopoverOpen(el)) {
        try { el.hidePopover(); } catch (_) {}
      }
    }
  }

  function _positionTooltip(el, target) {
    if (!el || !target || target.isConnected === false || typeof target.getBoundingClientRect !== "function") return;
    const r = target.getBoundingClientRect();
    if (!r || (r.width === 0 && r.height === 0)) {
      _hideTooltip();
      return;
    }
    const tr = typeof el.getBoundingClientRect === "function" ? el.getBoundingClientRect() : { width: 0, height: 0 };
    const tipW = tr.width || el.offsetWidth || 0;
    const tipH = tr.height || el.offsetHeight || 0;
    const gap = 8;
    const pad = 8;
    const vw = typeof window !== "undefined" ? (window.innerWidth || 0) : 0;
    const vh = typeof window !== "undefined" ? (window.innerHeight || 0) : 0;
    let ty = r.top - tipH - gap;
    if (ty < pad) ty = r.bottom + gap;
    if (vh > 0 && ty + tipH > vh - pad) ty = Math.max(pad, vh - tipH - pad);
    let tx = r.left + r.width / 2 - tipW / 2;
    if (vw > 0) tx = Math.max(pad, Math.min(vw - tipW - pad, tx));
    if (el.style && typeof el.style.setProperty === "function") {
      el.style.setProperty("--tx", `${Math.round(tx)}px`);
      el.style.setProperty("--ty", `${Math.round(ty)}px`);
    }
  }

  function _findTooltipHost(node) {
    if (!node) return null;
    _absorbNativeTitleChain(node);
    const el = node.nodeType === 1 ? node : node.parentElement;
    if (!el || typeof el.closest !== "function") return null;
    const host = el.closest("[data-agy-tip]");
    if (!host) return null;
    const txt = _normTipText(host.getAttribute("data-agy-tip"));
    if (!txt || _isRedundantTip(host, txt)) return null;
    return host;
  }

  function _showTooltip(target, immediate) {
    if (!target || target.isConnected === false) {
      _hideTooltip();
      return;
    }
    const txt = _normTipText(target.getAttribute?.("data-agy-tip"));
    if (!txt || _isRedundantTip(target, txt)) {
      _hideTooltip();
      return;
    }
    if (tooltipState.timer) {
      clearTimeout(tooltipState.timer);
      tooltipState.timer = null;
    }
    tooltipState.target = target;
    const present = () => {
      if (tooltipState.target !== target || target.isConnected === false) return;
      const latest = _normTipText(target.getAttribute?.("data-agy-tip"));
      if (!latest || _isRedundantTip(target, latest)) {
        _hideTooltip();
        return;
      }
      const el = _ensureTooltipEl();
      if (!el) return;
      el.textContent = latest;
      el.setAttribute?.("aria-hidden", "false");
      if (supportsPopover && typeof el.showPopover === "function" && !_isNativePopoverOpen(el)) {
        try { el.showPopover(); } catch (_) {}
      }
      _positionTooltip(el, target);
      tooltipState.visible = true;
      const raf = typeof requestAnimationFrame === "function" ? requestAnimationFrame : (fn) => fn();
      raf(() => {
        if (tooltipState.target !== target || target.isConnected === false) return;
        _positionTooltip(el, target);
        el.classList?.add("is-visible");
      });
    };
    if (immediate || tooltipState.visible) {
      present();
    } else {
      tooltipState.timer = setTimeout(() => {
        tooltipState.timer = null;
        present();
      }, 140);
    }
  }

  const AgyTooltip = {
    scrub: _scrubNativeTitles,
    hide: _hideTooltip,
    isRedundant: _isRedundantTip,
    install() {
      if (tooltipState.installed || typeof document === "undefined" || typeof document.addEventListener !== "function") return;
      tooltipState.installed = true;
      _scrubNativeTitles(document);

      document.addEventListener("mouseover", (ev) => {
        _absorbNativeTitleChain(ev?.target);
      }, true);
      document.addEventListener("pointerover", (ev) => {
        _absorbNativeTitleChain(ev?.target);
        if (ev?.pointerType === "touch") return;
        const host = _findTooltipHost(ev?.target);
        if (!host) {
          if (tooltipState.target) _hideTooltip();
          return;
        }
        if (host === tooltipState.target && tooltipState.visible) return;
        _showTooltip(host, false);
      }, true);
      document.addEventListener("pointerout", (ev) => {
        if (!tooltipState.target) return;
        const nextHost = _findTooltipHost(ev?.relatedTarget);
        if (nextHost && nextHost === tooltipState.target) return;
        if (nextHost) _showTooltip(nextHost, true);
        else _hideTooltip();
      }, true);
      document.addEventListener("focusin", (ev) => {
        const host = _findTooltipHost(ev?.target);
        if (host && typeof host.matches === "function") {
          try {
            if (host.matches(":focus-visible")) _showTooltip(host, false);
          } catch (_) {}
        }
      }, true);
      document.addEventListener("focusout", _hideTooltip, true);
      document.addEventListener("pointerdown", _hideTooltip, true);
      if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
        window.addEventListener("scroll", () => {
          if (tooltipState.visible || tooltipState.timer) _hideTooltip();
        }, true);
        window.addEventListener("blur", _hideTooltip);
      }

      if (typeof MutationObserver === "function" && document.body && typeof document.body.nodeType === "number") {
        try {
          tooltipState.observer = new MutationObserver((mutations) => {
            for (let i = 0; i < mutations.length; i++) {
              const m = mutations[i];
              if (m.type === "attributes" && m.attributeName === "title") {
                _absorbNativeTitle(m.target);
              } else if (m.type === "childList" && m.addedNodes && m.addedNodes.length) {
                for (let j = 0; j < m.addedNodes.length; j++) {
                  const n = m.addedNodes[j];
                  if (n && n.nodeType === 1) {
                    _absorbNativeTitle(n);
                    _scrubNativeTitles(n);
                  }
                }
              }
            }
          });
          tooltipState.observer.observe(document.body, {
            subtree: true,
            childList: true,
            attributes: true,
            attributeFilter: ["title"],
          });
        } catch (_) {
          tooltipState.observer = null;
        }
      }
    },
  };

  window.AgyModal = AgyModal;
  window.AgySheet = AgySheet;
  window.AgyPopover = AgyPopover;
  window.AgyTooltip = AgyTooltip;
  window.isImeComposing = isImeComposing;
  window.autoResizeField = autoResizeField;
  window.installDialogLightDismiss = installDialogLightDismiss;

  // Automatically bind light-dismiss fallback, sheet lifecycle & global custom tooltip
  function bindStaticDialogs() {
    document.querySelectorAll?.('dialog[closedby="any"]').forEach((d) => installDialogLightDismiss(d));
    document.querySelectorAll?.("dialog.agy-sheet-dialog").forEach((d) => AgySheet.bind(d));
    document.querySelectorAll?.("[popover].agy-popover").forEach((p) => AgyPopover.ensure(p));
    AgyTooltip.install();
    _bindWorkspaceCardInsetSync();
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", bindStaticDialogs, { once: true });
  } else {
    bindStaticDialogs();
  }
})();
