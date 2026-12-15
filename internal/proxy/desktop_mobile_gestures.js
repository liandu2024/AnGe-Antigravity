// Native Mobile Gesture Engine for AnGe-Gravity (iOS Native App / iOS PWA / Android Native App / Mobile Web)
// Provides:
// 1. Unified layered back handler (`window.__agyHandleBack` / `window.__agyCanHandleBack`)
// 2. Interactive left-edge swipe-back with native edge pill indicator & damped page shift
// 3. Native photo/video lightbox gestures: swipe-down-to-dismiss with backdrop fade & spring bounce,
//    horizontal swipe prev/next with edge rubber-banding
// 4. Swipe-down-to-dismiss on custom mobile sheets/modals when scrolled to top
(function () {
  if (window.__AGY_MOBILE_GESTURES_INSTALLED__) return;
  window.__AGY_MOBILE_GESTURES_INSTALLED__ = true;

  const SPRING = "cubic-bezier(0.22, 1, 0.36, 1)";
  const EDGE_ZONE_PX = 48;
  const EDGE_COMMIT_PX = 68;
  const EDGE_COMMIT_VX = 0.42;
  const DISMISS_COMMIT_PX = 92;
  const DISMISS_COMMIT_VY = 0.48;
  const PAGER_COMMIT_PX = 64;
  const PAGER_COMMIT_VX = 0.42;
  const SHEET_COMMIT_PX = 84;
  const SHEET_COMMIT_VY = 0.48;

  function triggerHaptic(style) {
    try {
      if (typeof window.__AGY_NATIVE_HAPTIC__ === "function") {
        window.__AGY_NATIVE_HAPTIC__(style || "light");
        return;
      }
      if (navigator && typeof navigator.vibrate === "function") {
        navigator.vibrate(style === "medium" ? 12 : 7);
      }
    } catch (_) {}
  }

  function isVisible(el) {
    if (!el || !el.isConnected) return false;
    try {
      const cs = getComputedStyle(el);
      if (cs.display === "none" || cs.visibility === "hidden" || parseFloat(cs.opacity) === 0) {
        return false;
      }
      const r = el.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    } catch (_) {
      return false;
    }
  }

  function isTextInputTarget(el) {
    if (!el || !(el instanceof Element)) return false;
    return Boolean(el.closest('input, textarea, select, [contenteditable="true"], [contenteditable=""]'));
  }

  function hasHorizontalScrollToLeft(el) {
    let cur = el instanceof Element ? el : null;
    while (cur && cur !== document.body && cur !== document.documentElement) {
      try {
        if (cur.scrollWidth > cur.clientWidth + 4 && cur.scrollLeft > 2) {
          const ox = getComputedStyle(cur).overflowX;
          if (ox === "auto" || ox === "scroll") return true;
        }
      } catch (_) {}
      cur = cur.parentElement;
    }
    return false;
  }

  function getMediaModalZoom(modal) {
    if (!modal) return 1;
    const stage = modal.querySelector('[data-testid="media-modal-stage"]');
    if (stage && stage.dataset && stage.dataset.mgyZoom) {
      const z = parseFloat(stage.dataset.mgyZoom);
      if (Number.isFinite(z) && z > 0) return z;
    }
    const img = modal.querySelector('[data-testid="media-modal-image"]');
    if (img) {
      const tr = img.style && img.style.transform || "";
      const m = tr.match(/scale\(\s*([\d.]+)\s*\)/);
      if (m) {
        const z = parseFloat(m[1]);
        if (Number.isFinite(z) && z > 0) return z;
      }
    }
    return 1;
  }

  function getDraftLightboxZoom(lb) {
    if (!lb) return 1;
    if (lb.dataset && lb.dataset.mgyZoom) {
      const z = parseFloat(lb.dataset.mgyZoom);
      if (Number.isFinite(z) && z > 0) return z;
    }
    const img = lb.querySelector("img");
    if (img) {
      const tr = img.style && img.style.transform || "";
      const m = tr.match(/scale\(\s*([\d.]+)\s*\)/);
      if (m) {
        const z = parseFloat(m[1]);
        if (Number.isFinite(z) && z > 0) return z;
      }
    }
    return 1;
  }

  function findMobileBackButton() {
    const selectors = [
      '[data-testid="mobile-back-stack-back"]',
      '[data-testid="mobile-back-to-home"]',
      '[data-testid="titlebar-custom-back-button"]',
      '[data-testid="new-sidecar-back"]',
      '[data-testid="url-security-back"]',
      '[data-testid="browser-cert-back-button"]',
      '[data-testid="model-selector-mode-back"]',
      '[data-testid="mobile-title-bar"] button[aria-label*="Back"]',
      '[data-testid="mobile-title-bar"] button[aria-label*="返回"]',
      '[data-testid="mobile-title-bar"] button[aria-label*="Go Back"]',
      '[data-testid="mobile-layout"] button[aria-label*="Back"]',
      '[data-testid="mobile-layout"] button[aria-label*="返回"]'
    ];
    for (let i = 0; i < selectors.length; i++) {
      const btn = document.querySelector(selectors[i]);
      if (btn && !btn.disabled && isVisible(btn)) return btn;
    }
    return null;
  }

  function isAnyLightboxZoomed() {
    const mediaModal = document.querySelector('[data-testid="media-modal"]');
    if (mediaModal && isVisible(mediaModal) && getMediaModalZoom(mediaModal) > 1.02) return true;
    const draftLb = document.getElementById("mgy-draft-lightbox");
    if (draftLb && isVisible(draftLb) && getDraftLightboxZoom(draftLb) > 1.02) return true;
    return false;
  }

  function findTopBottomSheet() {
    const sheets = Array.from(document.querySelectorAll('[data-bottom-sheet-popup]')).filter(isVisible);
    if (!sheets.length) return null;
    sheets.sort((a, b) => (parseInt(a.getAttribute("data-sheet-depth") || "0", 10) || 0) - (parseInt(b.getAttribute("data-sheet-depth") || "0", 10) || 0));
    return sheets[sheets.length - 1];
  }

  function findTopDialog() {
    const dialogs = Array.from(document.querySelectorAll(
      '[role="dialog"][data-open]:not(#mgy-pt-modal):not(#mgy-ai-modal), ' +
      '[role="alertdialog"][data-open], ' +
      '[role="dialog"]:not(#mgy-pt-modal):not(#mgy-ai-modal):not([data-bottom-sheet-popup])'
    )).filter(isVisible);
    return dialogs.length ? dialogs[dialogs.length - 1] : null;
  }

  function findCustomDismissibleOverlay() {
    const ids = [
      "mgy-sc-select-popover",
      "mgy-pt-backdrop",
      "mgy-ai-backdrop",
      "mgy-ctx-popover",
      "mgy-outline-popover",
      "mgy-drafts-popover",
      "mgy-desktop-lang-popover",
      "mgy-move-project-submenu"
    ];
    for (let i = 0; i < ids.length; i++) {
      const el = document.getElementById(ids[i]);
      if (el && isVisible(el)) return el;
    }
    return null;
  }

  function canHandleBack() {
    if (document.fullscreenElement || document.webkitFullscreenElement) return true;
    if (isVisible(document.getElementById("mgy-draft-lightbox"))) return true;
    if (isVisible(document.querySelector('[data-testid="media-modal"]'))) return true;
    if (isVisible(document.querySelector('[data-testid="mobile-layer-jump-backdrop"]'))) return true;
    if (findCustomDismissibleOverlay()) return true;
    if (findTopBottomSheet()) return true;
    if (findTopDialog()) return true;
    if (findMobileBackButton()) return true;
    try {
      const p = location.pathname || "/";
      if (p !== "/" && p !== "" && window.history && window.history.length > 1) return true;
    } catch (_) {}
    return false;
  }

  function hasBlockingOverlayForPageShift() {
    return Boolean(
      isVisible(document.getElementById("mgy-draft-lightbox")) ||
      isVisible(document.querySelector('[data-testid="media-modal"]')) ||
      findCustomDismissibleOverlay() ||
      findTopBottomSheet() ||
      findTopDialog()
    );
  }

  function closeMediaModal(modal) {
    if (!modal) return false;
    const closeBtn = modal.querySelector('[data-testid="media-modal-close"]');
    if (closeBtn && typeof closeBtn.click === "function") {
      closeBtn.click();
      return true;
    }
    modal.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true }));
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true }));
    return true;
  }

  function closeDraftLightbox(lb) {
    if (!lb) return false;
    if (typeof lb.__mgyClose === "function") {
      lb.__mgyClose();
      return true;
    }
    lb.click();
    return true;
  }

  function dispatchEscapeOn(el) {
    const ev = new KeyboardEvent("keydown", { key: "Escape", code: "Escape", keyCode: 27, bubbles: true, cancelable: true });
    if (el && typeof el.dispatchEvent === "function") el.dispatchEvent(ev);
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", keyCode: 27, bubbles: true, cancelable: true }));
  }

  // Install unified back handler, chaining cleanly with PowerTools' handler for internal state popovers.
  function installUnifiedBackHandler() {
    const prevHandler = typeof window.__agyHandleBack === "function" && !window.__agyHandleBack.__mgyUnified
      ? window.__agyHandleBack
      : (window.__agyHandleBack && window.__agyHandleBack.__mgyPrev) || null;

    const unified = function () {
      // 1. HTML5 fullscreen video/element
      if (document.fullscreenElement || document.webkitFullscreenElement) {
        try {
          if (document.exitFullscreen) document.exitFullscreen();
          else if (document.webkitExitFullscreen) document.webkitExitFullscreen();
        } catch (_) {}
        return true;
      }
      // 2. Draft attachment lightbox
      const draftLb = document.getElementById("mgy-draft-lightbox");
      if (draftLb && isVisible(draftLb)) {
        return closeDraftLightbox(draftLb);
      }
      // 3. Antigravity media modal (image / video preview)
      const mediaModal = document.querySelector('[data-testid="media-modal"]');
      if (mediaModal && isVisible(mediaModal)) {
        return closeMediaModal(mediaModal);
      }
      // 3b. Mobile back-stack jump menu backdrop
      const jumpBd = document.querySelector('[data-testid="mobile-layer-jump-backdrop"]');
      if (jumpBd && isVisible(jumpBd)) {
        jumpBd.click();
        return true;
      }
      // 4. AI Assist modal backdrop
      const aiBackdrop = document.getElementById("mgy-ai-backdrop");
      if (aiBackdrop && isVisible(aiBackdrop)) {
        const aiClose = aiBackdrop.querySelector('[data-ai-close], .mgy-ai-close, button[aria-label*="关闭"], button[aria-label*="Close"]');
        if (aiClose) aiClose.click();
        else aiBackdrop.click();
        return true;
      }
      // 5. PowerTools / Drafts internal popovers & Cockpit modal
      const customEl = findCustomDismissibleOverlay();
      if (customEl) {
        if (customEl.id === "mgy-drafts-popover") {
          const btn = document.getElementById("mgy-drafts-inbox-btn");
          if (btn) { btn.click(); return true; }
        }
        if (prevHandler && prevHandler()) return true;
        dispatchEscapeOn(customEl);
        return true;
      }
      // 6. Antigravity mobile bottom sheet
      const sheet = findTopBottomSheet();
      if (sheet) {
        dispatchEscapeOn(sheet);
        setTimeout(() => {
          if (sheet.isConnected && isVisible(sheet)) {
            const bds = document.querySelectorAll('[data-testid="bottom-sheet-backdrop"]');
            const bd = bds.length ? bds[bds.length - 1] : null;
            if (bd && typeof bd.click === "function") bd.click();
          }
        }, 40);
        return true;
      }
      // 7. Generic open dialog
      const dlg = findTopDialog();
      if (dlg) {
        dispatchEscapeOn(dlg);
        return true;
      }
      // 8. Mobile back stack button (Antigravity 2.40.0 mobile-title-bar / back stack)
      const mobileBack = findMobileBackButton();
      if (mobileBack) {
        mobileBack.click();
        return true;
      }
      // 9. Previous handler fallback
      if (prevHandler && prevHandler()) return true;
      // 10. Non-root SPA route history back
      try {
        const p = location.pathname || "/";
        if (p !== "/" && p !== "" && window.history && window.history.length > 1) {
          window.history.back();
          return true;
        }
      } catch (_) {}
      return false;
    };

    unified.__mgyUnified = true;
    unified.__mgyPrev = prevHandler;
    window.__agyHandleBack = unified;
    window.__agyCanHandleBack = canHandleBack;
  }

  installUnifiedBackHandler();
  // Sync live back-navigation availability to native iOS/Android gesture recognizers (e.g., UIScreenEdgePanGestureRecognizer)
  let lastReportedNativeBack = null;
  let nativeBackSyncTimer = 0;
  function reportNativeBackStateNow() {
    nativeBackSyncTimer = 0;
    try {
      if (typeof window.__AGY_NATIVE_BACK_STATE__ !== "function") return;
      const canBack = Boolean(canHandleBack() && !isAnyLightboxZoomed());
      if (canBack === lastReportedNativeBack) return;
      lastReportedNativeBack = canBack;
      window.__AGY_NATIVE_BACK_STATE__(canBack);
    } catch (_) {}
  }
  function scheduleNativeBackSync(delayMs) {
    if (typeof window.__AGY_NATIVE_BACK_STATE__ !== "function") return;
    if (nativeBackSyncTimer) return;
    nativeBackSyncTimer = setTimeout(reportNativeBackStateNow, typeof delayMs === "number" ? delayMs : 90);
  }
  reportNativeBackStateNow();

  // Re-wrap once after DOMContentLoaded in case desktop_power_tools.js defines window.__agyHandleBack during boot()
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => {
      setTimeout(() => {
        installUnifiedBackHandler();
        reportNativeBackStateNow();
      }, 0);
    }, { once: true });
  } else {
    setTimeout(() => {
      installUnifiedBackHandler();
      reportNativeBackStateNow();
    }, 0);
  }
  window.addEventListener("load", () => {
    installUnifiedBackHandler();
    reportNativeBackStateNow();
  }, { once: true });
  window.addEventListener("popstate", () => scheduleNativeBackSync(40));
  window.addEventListener("hashchange", () => scheduleNativeBackSync(40));
  window.addEventListener("click", () => scheduleNativeBackSync(80), true);
  try {
    const startBackObserver = () => {
      if (typeof window.__AGY_NATIVE_BACK_STATE__ !== "function") return;
      const root = document.body || document.documentElement;
      if (!root) return;
      const mo = new MutationObserver(() => scheduleNativeBackSync(100));
      mo.observe(root, { childList: true, subtree: true, attributes: true, attributeFilter: ["data-open", "data-mgy-zoom", "style"] });
      reportNativeBackStateNow();
    };
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", startBackObserver, { once: true });
    } else {
      startBackObserver();
    }
  } catch (_) {}

  // Only bind touch gesture listeners on touch-capable devices
  const isTouchCapable = ("ontouchstart" in window) || ((navigator && navigator.maxTouchPoints) > 0);
  if (!isTouchCapable) return;

  // ---- Edge Swipe-Back Visual Indicator ----
  function ensureEdgeStyles() {
    if (document.getElementById("mgy-mobile-gestures-style")) return;
    const st = document.createElement("style");
    st.id = "mgy-mobile-gestures-style";
    st.textContent = `
      #mgy-edge-back-indicator {
        position: fixed;
        left: 0;
        top: 50%;
        z-index: 2147483640;
        width: 40px;
        height: 44px;
        border-radius: 0 22px 22px 0;
        display: flex;
        align-items: center;
        justify-content: center;
        padding-right: 4px;
        pointer-events: none;
        opacity: 0;
        transform: translate3d(-44px, -50%, 0);
        background: var(--card, rgba(255, 255, 255, 0.94));
        color: var(--foreground, #18181b);
        border: 1px solid var(--border, rgba(24, 24, 27, 0.12));
        border-left: none;
        box-shadow: 2px 4px 16px rgba(0, 0, 0, 0.16);
        will-change: transform, opacity;
      }
      html.dark #mgy-edge-back-indicator,
      body.dark #mgy-edge-back-indicator,
      body.theme-dark #mgy-edge-back-indicator {
        background: var(--card, rgba(30, 41, 59, 0.94));
        color: var(--foreground, #f1f5f9);
        border-color: var(--border, rgba(148, 163, 184, 0.25));
        box-shadow: 2px 4px 18px rgba(0, 0, 0, 0.42);
      }
      #mgy-edge-back-indicator.is-armed {
        background: var(--primary, #0f766e);
        color: #ffffff;
        border-color: transparent;
      }
      #mgy-edge-back-indicator svg {
        width: 18px;
        height: 18px;
        transition: transform 160ms ${SPRING};
      }
      #mgy-edge-back-indicator.is-armed svg {
        transform: translateX(-2px) scale(1.08);
      }
    `;
    (document.head || document.documentElement).appendChild(st);
  }

  let edgeIndicatorEl = null;
  function getEdgeIndicator() {
    if (edgeIndicatorEl && edgeIndicatorEl.isConnected) return edgeIndicatorEl;
    ensureEdgeStyles();
    const el = document.createElement("div");
    el.id = "mgy-edge-back-indicator";
    el.setAttribute("aria-hidden", "true");
    el.setAttribute("data-mgy-gesture-ui", "1");
    el.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>`;
    (document.body || document.documentElement).appendChild(el);
    edgeIndicatorEl = el;
    return el;
  }

  // ---- Gesture State Machine (mutually exclusive: edgeBack | mediaDismiss | mediaPager | sheetDismiss) ----
  let g = null;

  function sampleVelocity(state, x, y, now) {
    state.samples.push({ x, y, t: now });
    const cutoff = now - 90;
    while (state.samples.length > 2 && state.samples[0].t < cutoff) {
      state.samples.shift();
    }
  }

  function getVelocity(state, now) {
    const first = state.samples[0];
    const last = state.samples[state.samples.length - 1];
    if (!first || !last) return { vx: 0, vy: 0 };
    const dt = Math.max(16, (now || last.t) - first.t);
    return {
      vx: (last.x - first.x) / dt,
      vy: (last.y - first.y) / dt
    };
  }

  function findCustomSwipeSheet(target) {
    if (window.innerWidth > 640) return null;
    if (!(target instanceof Element)) return null;
    // Never fight upstream Antigravity bottom sheets (they already implement swipeDirection="down")
    if (target.closest('[data-bottom-sheet-popup]')) return null;
    const sheetSelectors = [
      "#mgy-drafts-popover",
      "#mgy-ctx-popover",
      "#mgy-outline-popover",
      "#mgy-pt-modal",
      "#mgy-ai-modal"
    ];
    for (let i = 0; i < sheetSelectors.length; i++) {
      const sheet = target.closest(sheetSelectors[i]);
      if (sheet && isVisible(sheet)) {
        // Only allow swipe-down when any scrollable ancestor inside the sheet is at scrollTop <= 0
        let cur = target;
        while (cur && cur !== sheet) {
          if (cur.scrollHeight > cur.clientHeight + 2 && cur.scrollTop > 2) {
            return null;
          }
          cur = cur.parentElement;
        }
        if (sheet.scrollHeight > sheet.clientHeight + 2 && sheet.scrollTop > 2) {
          return null;
        }
        return sheet;
      }
    }
    return null;
  }

  function getMediaVisualTarget(modal) {
    if (!modal) return null;
    const stage = modal.querySelector('[data-testid="media-modal-stage"]');
    if (stage) return stage;
    const vidWrap = modal.querySelector("video");
    if (vidWrap) return vidWrap.closest("div") || vidWrap;
    return null;
  }

  function getMediaBackdrop(modal) {
    if (!modal) return null;
    const parent = modal.parentElement;
    if (parent) {
      const bd = parent.querySelector('[data-testid="modal-backdrop"]');
      if (bd) return bd;
    }
    return document.querySelector('[data-testid="modal-backdrop"]');
  }

  function isInVideoControlBar(target) {
    if (!(target instanceof Element)) return false;
    const video = target.closest("video");
    if (!video) return false;
    try {
      const r = video.getBoundingClientRect();
      // Leave bottom 54px of native video element untouched for timeline scrubbing
      return r.height > 100 && (r.bottom - (g ? g.sy : 0)) <= 54;
    } catch (_) {
      return false;
    }
  }

  function cleanupGestureVisuals(state, animate) {
    if (!state) return;
    if (state.mode === "edgeBack") {
      const ind = edgeIndicatorEl;
      if (ind) {
        ind.classList.remove("is-armed");
        ind.style.transition = animate ? `transform 200ms ${SPRING}, opacity 180ms ease-out` : "none";
        ind.style.transform = "translate3d(-44px, -50%, 0)";
        ind.style.opacity = "0";
      }
      if (state.pageEl) {
        const pe = state.pageEl;
        pe.style.transition = animate ? `transform 220ms ${SPRING}, box-shadow 200ms ease-out` : "none";
        pe.style.transform = "";
        pe.style.boxShadow = "";
        setTimeout(() => {
          if (pe && pe.isConnected) {
            pe.style.transition = "";
            pe.style.willChange = "";
          }
        }, animate ? 240 : 0);
      }
      return;
    }

    if (state.mode === "mediaDismiss" || state.mode === "mediaPager") {
      const el = state.visualEl;
      const bd = state.backdropEl;
      const hdr = state.headerEl;
      const ftr = state.footerEl;
      if (el) {
        el.style.transition = animate ? `transform 240ms ${SPRING}, opacity 200ms ease-out` : "none";
        el.style.transform = "";
        el.style.opacity = "";
        setTimeout(() => {
          if (el && el.isConnected) {
            el.style.transition = "";
            el.style.willChange = "";
          }
        }, animate ? 260 : 0);
      }
      if (bd) {
        bd.style.transition = animate ? "opacity 200ms ease-out" : "none";
        bd.style.opacity = "";
        setTimeout(() => { if (bd && bd.isConnected) bd.style.transition = ""; }, animate ? 220 : 0);
      }
      if (state.draftLb) {
        state.draftLb.style.transition = animate ? "background 200ms ease-out" : "none";
        state.draftLb.style.background = "";
        setTimeout(() => { if (state.draftLb && state.draftLb.isConnected) state.draftLb.style.transition = ""; }, animate ? 220 : 0);
      }
      if (hdr) {
        hdr.style.transition = animate ? "opacity 180ms ease-out" : "none";
        hdr.style.opacity = "";
        setTimeout(() => { if (hdr && hdr.isConnected) hdr.style.transition = ""; }, animate ? 200 : 0);
      }
      if (ftr) {
        ftr.style.transition = animate ? "opacity 180ms ease-out" : "none";
        ftr.style.opacity = "";
        setTimeout(() => { if (ftr && ftr.isConnected) ftr.style.transition = ""; }, animate ? 200 : 0);
      }
      return;
    }

    if (state.mode === "sheetDismiss" && state.sheetEl) {
      const sh = state.sheetEl;
      sh.style.transition = animate ? `transform 220ms ${SPRING}, opacity 180ms ease-out` : "none";
      sh.style.transform = "";
      sh.style.opacity = "";
      setTimeout(() => {
        if (sh && sh.isConnected) {
          sh.style.transition = "";
          sh.style.willChange = "";
        }
      }, animate ? 240 : 0);
    }
  }

  function onTouchStart(ev) {
    if (ev.touches.length !== 1) {
      if (g) {
        cleanupGestureVisuals(g, false);
        g = null;
      }
      return;
    }

    const t = ev.touches[0];
    const x = t.clientX;
    const y = t.clientY;
    const now = Date.now();
    const target = ev.target;

    // 1. Check Media Lightbox or Draft Lightbox first
    const mediaModal = target instanceof Element ? target.closest('[data-testid="media-modal"]') : null;
    const draftLb = target instanceof Element ? target.closest("#mgy-draft-lightbox") : null;

    if (mediaModal && isVisible(mediaModal)) {
      // Do not intercept taps on header buttons, zoom toolbar, prev/next buttons, or inputs
      if (target instanceof Element && target.closest('[data-testid="media-modal-header"], [data-testid="media-modal-zoom-controls"], [data-testid="media-modal-previous"], [data-testid="media-modal-next"], [data-testid="media-modal-footer"], button, a, input')) {
        return;
      }
      // If zoomed in, let media-modal's own pinch/pan handler control single-finger panning
      if (getMediaModalZoom(mediaModal) > 1.02) {
        return;
      }
      const visualEl = getMediaVisualTarget(mediaModal);
      if (!visualEl) return;
      g = {
        kind: "media",
        mode: null,
        sx: x,
        sy: y,
        dx: 0,
        dy: 0,
        startTime: now,
        samples: [{ x, y, t: now }],
        modal: mediaModal,
        draftLb: null,
        visualEl: visualEl,
        backdropEl: getMediaBackdrop(mediaModal),
        headerEl: mediaModal.querySelector('[data-testid="media-modal-header"]'),
        footerEl: mediaModal.querySelector('[data-testid="media-modal-zoom-controls"]')?.parentElement || mediaModal.querySelector('[data-testid="media-modal-footer"]'),
        prevBtn: mediaModal.querySelector('[data-testid="media-modal-previous"]'),
        nextBtn: mediaModal.querySelector('[data-testid="media-modal-next"]'),
        fromEdge: x <= EDGE_ZONE_PX,
        crossed: false
      };
      if (isInVideoControlBar(target)) {
        g = null;
      }
      return;
    }

    if (draftLb && isVisible(draftLb)) {
      if (getDraftLightboxZoom(draftLb) > 1.02) return;
      const img = draftLb.querySelector("img");
      if (!img) return;
      g = {
        kind: "media",
        mode: null,
        sx: x,
        sy: y,
        dx: 0,
        dy: 0,
        startTime: now,
        samples: [{ x, y, t: now }],
        modal: null,
        draftLb: draftLb,
        visualEl: img,
        backdropEl: null,
        headerEl: null,
        footerEl: null,
        prevBtn: null,
        nextBtn: null,
        fromEdge: x <= EDGE_ZONE_PX,
        crossed: false
      };
      return;
    }

    // 2. Left-Edge Interactive Swipe-Back (works across conversations, subpages, sheets, modals)
    if (
      x <= EDGE_ZONE_PX &&
      y > 44 &&
      y < window.innerHeight - 36 &&
      !isTextInputTarget(target) &&
      !hasHorizontalScrollToLeft(target) &&
      canHandleBack()
    ) {
      const pageEl = !hasBlockingOverlayForPageShift()
        ? document.querySelector('[data-testid="mobile-layout"]')
        : null;
      g = {
        kind: "edgeBack",
        mode: null,
        sx: x,
        sy: y,
        dx: 0,
        dy: 0,
        startTime: now,
        samples: [{ x, y, t: now }],
        pageEl: pageEl,
        crossed: false
      };
      return;
    }

    // 3. Custom mobile sheet/modal swipe-down-to-close (when scrolled at top)
    if (!isTextInputTarget(target)) {
      const sheet = findCustomSwipeSheet(target);
      if (sheet) {
        g = {
          kind: "sheet",
          mode: null,
          sx: x,
          sy: y,
          dx: 0,
          dy: 0,
          startTime: now,
          samples: [{ x, y, t: now }],
          sheetEl: sheet,
          crossed: false
        };
      }
    }
  }

  function onTouchMove(ev) {
    if (!g) return;
    if (ev.touches.length !== 1) {
      cleanupGestureVisuals(g, false);
      g = null;
      return;
    }

    const t = ev.touches[0];
    const x = t.clientX;
    const y = t.clientY;
    const dx = x - g.sx;
    const dy = y - g.sy;
    const adx = Math.abs(dx);
    const ady = Math.abs(dy);
    const now = Date.now();
    g.dx = dx;
    g.dy = dy;
    sampleVelocity(g, x, y, now);

    // ---- Edge Swipe-Back ----
    if (g.kind === "edgeBack") {
      if (!g.mode) {
        if (ady > 16 && ady > adx * 1.15) {
          g = null;
          return;
        }
        if (dx > 8 && dx > ady * 1.15) {
          g.mode = "edgeBack";
          if (g.pageEl) g.pageEl.style.willChange = "transform";
        } else {
          return;
        }
      }

      ev.preventDefault();
      const clampedDx = Math.max(0, dx);
      const progress = Math.min(1, clampedDx / EDGE_COMMIT_PX);
      const ind = getEdgeIndicator();
      const topY = Math.max(96, Math.min(window.innerHeight - 96, g.sy));
      ind.style.top = topY + "px";
      ind.style.transition = "none";
      const slideX = Math.min(0, -40 + clampedDx * 0.56);
      ind.style.transform = `translate3d(${slideX}px, -50%, 0) scale(${0.92 + progress * 0.1})`;
      ind.style.opacity = String(Math.min(1, progress * 1.25));

      const armed = clampedDx >= EDGE_COMMIT_PX;
      if (armed !== g.crossed) {
        g.crossed = armed;
        ind.classList.toggle("is-armed", armed);
        if (armed) triggerHaptic("light");
      }

      if (g.pageEl) {
        const shift = Math.min(88, clampedDx * 0.28);
        g.pageEl.style.transition = "none";
        g.pageEl.style.transform = `translate3d(${shift}px, 0, 0)`;
        g.pageEl.style.boxShadow = `-8px 0 24px rgba(0, 0, 0, ${(0.14 * progress).toFixed(3)})`;
      }
      return;
    }

    // ---- Media Lightbox (Swipe-Down Dismiss / Horizontal Pager / Edge Back) ----
    if (g.kind === "media") {
      // Abort immediately if zoom state changed mid-gesture
      if ((g.modal && getMediaModalZoom(g.modal) > 1.02) || (g.draftLb && getDraftLightboxZoom(g.draftLb) > 1.02)) {
        cleanupGestureVisuals(g, false);
        g = null;
        return;
      }

      if (!g.mode) {
        if (adx < 10 && ady < 10) return;
        const hasPager = Boolean(
          (g.prevBtn && !g.prevBtn.disabled) || (g.nextBtn && !g.nextBtn.disabled)
        );
        if (g.fromEdge && dx > 12 && dx > ady * 1.35 && !(g.prevBtn && !g.prevBtn.disabled)) {
          g.kind = "edgeBack";
          g.mode = "edgeBack";
          g.pageEl = null;
          onTouchMove(ev);
          return;
        }
        if (dy > 10 && dy > adx * 1.15) {
          g.mode = "mediaDismiss";
          if (g.visualEl) g.visualEl.style.willChange = "transform";
        } else if (hasPager && adx > 12 && adx > ady * 1.3) {
          g.mode = "mediaPager";
          if (g.visualEl) g.visualEl.style.willChange = "transform";
        } else if (ady > 16 && dy < 0) {
          // Upward drag on unzoomed image: ignore
          g = null;
          return;
        } else {
          return;
        }
      }

      ev.preventDefault();
      if (g.mode === "mediaDismiss") {
        const pullY = Math.max(-24, dy);
        const progress = Math.min(1, Math.max(0, pullY / 260));
        const scale = Math.max(0.74, 1 - progress * 0.24);
        g.visualEl.style.transition = "none";
        g.visualEl.style.transform = `translate3d(${(dx * 0.32).toFixed(1)}px, ${pullY.toFixed(1)}px, 0) scale(${scale.toFixed(4)})`;
        if (g.backdropEl) {
          g.backdropEl.style.transition = "none";
          g.backdropEl.style.opacity = String(Math.max(0.08, 1 - progress * 0.88).toFixed(3));
        }
        if (g.draftLb) {
          g.draftLb.style.transition = "none";
          g.draftLb.style.background = `rgba(7, 13, 26, ${(0.78 * Math.max(0.1, 1 - progress * 0.88)).toFixed(3)})`;
        }
        const chromeOp = String(Math.max(0, 1 - progress * 2.4).toFixed(3));
        if (g.headerEl) {
          g.headerEl.style.transition = "none";
          g.headerEl.style.opacity = chromeOp;
        }
        if (g.footerEl) {
          g.footerEl.style.transition = "none";
          g.footerEl.style.opacity = chromeOp;
        }
        const armed = pullY >= DISMISS_COMMIT_PX;
        if (armed !== g.crossed) {
          g.crossed = armed;
          if (armed) triggerHaptic("light");
        }
        return;
      }

      if (g.mode === "mediaPager") {
        const canGo = (dx > 0 && g.prevBtn && !g.prevBtn.disabled) || (dx < 0 && g.nextBtn && !g.nextBtn.disabled);
        const resist = canGo ? 0.72 : 0.22;
        g.visualEl.style.transition = "none";
        g.visualEl.style.transform = `translate3d(${(dx * resist).toFixed(1)}px, 0, 0)`;
        return;
      }
    }

    // ---- Custom Mobile Sheet Swipe-Down ----
    if (g.kind === "sheet") {
      if (!g.mode) {
        if (adx > 14 && adx > ady * 1.1) {
          g = null;
          return;
        }
        if (dy > 12 && dy > adx * 1.35) {
          g.mode = "sheetDismiss";
          g.sheetEl.style.willChange = "transform";
        } else if (dy < -10) {
          g = null;
          return;
        } else {
          return;
        }
      }
      ev.preventDefault();
      const pullY = Math.max(0, dy);
      const progress = Math.min(1, pullY / 260);
      g.sheetEl.style.transition = "none";
      g.sheetEl.style.transform = `translate3d(0, ${pullY.toFixed(1)}px, 0)`;
      g.sheetEl.style.opacity = String(Math.max(0.65, 1 - progress * 0.35).toFixed(3));
      const armed = pullY >= SHEET_COMMIT_PX;
      if (armed !== g.crossed) {
        g.crossed = armed;
        if (armed) triggerHaptic("light");
      }
    }
  }

  function onTouchEnd(ev) {
    if (!g) return;
    const state = g;
    g = null;

    if (!state.mode) return;
    const now = Date.now();
    const { vx, vy } = getVelocity(state, now);

    // Prevent trailing synthetic click after a completed drag gesture
    if (ev && typeof ev.stopPropagation === "function") {
      const suppress = (ce) => {
        ce.stopPropagation();
        ce.preventDefault();
      };
      window.addEventListener("click", suppress, { capture: true, once: true });
      setTimeout(() => { window.removeEventListener("click", suppress, true); }, 280);
    }

    if (state.mode === "edgeBack") {
      const commit = state.dx >= EDGE_COMMIT_PX || (state.dx >= 32 && vx >= EDGE_COMMIT_VX);
      if (commit) {
        if (!state.crossed) triggerHaptic("light");
        cleanupGestureVisuals(state, true);
        setTimeout(() => {
          try { window.__agyHandleBack && window.__agyHandleBack(); } catch (_) {}
          scheduleNativeBackSync(80);
        }, 25);
      } else {
        cleanupGestureVisuals(state, true);
      }
      return;
    }

    if (state.mode === "mediaDismiss") {
      const commit = state.dy >= DISMISS_COMMIT_PX || (state.dy >= 42 && vy >= DISMISS_COMMIT_VY);
      if (commit) {
        if (!state.crossed) triggerHaptic("light");
        const outY = Math.max(state.dy + 180, window.innerHeight * 0.52);
        if (state.visualEl) {
          state.visualEl.style.transition = `transform 165ms ${SPRING}, opacity 160ms ease-out`;
          state.visualEl.style.transform = `translate3d(${(state.dx * 0.45).toFixed(1)}px, ${outY.toFixed(1)}px, 0) scale(0.72)`;
          state.visualEl.style.opacity = "0";
        }
        if (state.backdropEl) {
          state.backdropEl.style.transition = "opacity 160ms ease-out";
          state.backdropEl.style.opacity = "0";
        }
        if (state.draftLb) {
          state.draftLb.style.transition = "opacity 160ms ease-out";
          state.draftLb.style.opacity = "0";
        }
        setTimeout(() => {
          if (state.modal) closeMediaModal(state.modal);
          else if (state.draftLb) closeDraftLightbox(state.draftLb);
        }, 150);
      } else {
        cleanupGestureVisuals(state, true);
      }
      return;
    }

    if (state.mode === "mediaPager") {
      const wantPrev = state.dx > 0 && state.prevBtn && !state.prevBtn.disabled;
      const wantNext = state.dx < 0 && state.nextBtn && !state.nextBtn.disabled;
      const commit = (wantPrev || wantNext) && (Math.abs(state.dx) >= PAGER_COMMIT_PX || (Math.abs(state.dx) >= 28 && Math.abs(vx) >= PAGER_COMMIT_VX));
      if (commit) {
        triggerHaptic("light");
        cleanupGestureVisuals(state, false);
        if (wantPrev) state.prevBtn.click();
        else if (wantNext) state.nextBtn.click();
      } else {
        cleanupGestureVisuals(state, true);
      }
      return;
    }

    if (state.mode === "sheetDismiss") {
      const commit = state.dy >= SHEET_COMMIT_PX || (state.dy >= 40 && vy >= SHEET_COMMIT_VY);
      if (commit) {
        if (!state.crossed) triggerHaptic("light");
        state.sheetEl.style.transition = `transform 170ms ${SPRING}, opacity 160ms ease-out`;
        state.sheetEl.style.transform = `translate3d(0, ${Math.max(state.dy + 140, 280)}px, 0)`;
        state.sheetEl.style.opacity = "0";
        setTimeout(() => {
          cleanupGestureVisuals(state, false);
          try { window.__agyHandleBack && window.__agyHandleBack(); } catch (_) {}
        }, 150);
      } else {
        cleanupGestureVisuals(state, true);
      }
    }
  }

  function onTouchCancel() {
    if (!g) return;
    cleanupGestureVisuals(g, true);
    g = null;
  }

  window.addEventListener("touchstart", onTouchStart, { passive: true, capture: true });
  window.addEventListener("touchmove", onTouchMove, { passive: false, capture: true });
  window.addEventListener("touchend", (ev) => {
    onTouchEnd(ev);
    scheduleNativeBackSync(100);
  }, { passive: true, capture: true });
  window.addEventListener("touchcancel", onTouchCancel, { passive: true, capture: true });
})();
