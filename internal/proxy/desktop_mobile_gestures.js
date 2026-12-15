// Mobile Touch Gesture & Back-Navigation Integration for AnGe-Gravity
// - Leaves page-to-page edge-swipe navigation 100% to native OS/WebKit gestures
//   (iOS WKWebView `allowsBackForwardNavigationGestures = true`, iOS Safari PWA native swipe, Android system predictive back).
// - Provides unified layered `window.__agyHandleBack()` (for Android BackHandler & Escape fallback).
// - Provides native-feel media lightbox gestures (swipe-down-to-dismiss, horizontal swipe prev/next)
//   and swipe-down-to-close for custom mobile sheets/modals when scrolled to top.
(function () {
  if (window.__AGY_MOBILE_GESTURES_INSTALLED__) return;
  window.__AGY_MOBILE_GESTURES_INSTALLED__ = true;

  const SPRING = "cubic-bezier(0.22, 1, 0.36, 1)";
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

  function getMediaModalZoom(modal) {
    if (!modal) return 1;
    const stage = modal.querySelector('[data-testid="media-modal-stage"]');
    if (stage && stage.dataset && stage.dataset.mgyZoom) {
      const z = parseFloat(stage.dataset.mgyZoom);
      if (Number.isFinite(z) && z > 0) return z;
    }
    const img = modal.querySelector('[data-testid="media-modal-image"]');
    if (img) {
      const tr = (img.style && img.style.transform) || "";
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
      const tr = (img.style && img.style.transform) || "";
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

  // Install unified back handler (used by Android native BackHandler and Escape fallback)
  function installUnifiedBackHandler() {
    const prevHandler = typeof window.__agyHandleBack === "function" && !window.__agyHandleBack.__mgyUnified
      ? window.__agyHandleBack
      : (window.__agyHandleBack && window.__agyHandleBack.__mgyPrev) || null;

    const unified = function () {
      if (document.fullscreenElement || document.webkitFullscreenElement) {
        try {
          if (document.exitFullscreen) document.exitFullscreen();
          else if (document.webkitExitFullscreen) document.webkitExitFullscreen();
        } catch (_) {}
        return true;
      }
      const draftLb = document.getElementById("mgy-draft-lightbox");
      if (draftLb && isVisible(draftLb)) {
        return closeDraftLightbox(draftLb);
      }
      const mediaModal = document.querySelector('[data-testid="media-modal"]');
      if (mediaModal && isVisible(mediaModal)) {
        return closeMediaModal(mediaModal);
      }
      const jumpBd = document.querySelector('[data-testid="mobile-layer-jump-backdrop"]');
      if (jumpBd && isVisible(jumpBd)) {
        jumpBd.click();
        return true;
      }
      const aiBackdrop = document.getElementById("mgy-ai-backdrop");
      if (aiBackdrop && isVisible(aiBackdrop)) {
        const aiClose = aiBackdrop.querySelector('[data-ai-close], .mgy-ai-close, button[aria-label*="关闭"], button[aria-label*="Close"]');
        if (aiClose) aiClose.click();
        else aiBackdrop.click();
        return true;
      }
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
      const dlg = findTopDialog();
      if (dlg) {
        dispatchEscapeOn(dlg);
        return true;
      }
      const mobileBack = findMobileBackButton();
      if (mobileBack) {
        mobileBack.click();
        return true;
      }
      if (prevHandler && prevHandler()) return true;
      return false;
    };

    unified.__mgyUnified = true;
    unified.__mgyPrev = prevHandler;
    window.__agyHandleBack = unified;
  }

  installUnifiedBackHandler();
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => {
      setTimeout(installUnifiedBackHandler, 0);
    }, { once: true });
  } else {
    setTimeout(installUnifiedBackHandler, 0);
  }
  window.addEventListener("load", installUnifiedBackHandler, { once: true });

  // Only bind touch content gestures (photo lightbox dismiss/pager + custom sheet dismiss) on touch devices.
  // Never intercept screen-edge swipes so native iOS WKWebView/Safari back-forward gestures remain 100% native.
  const isTouchCapable = ("ontouchstart" in window) || ((navigator && navigator.maxTouchPoints) > 0);
  if (!isTouchCapable) return;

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

  function isInVideoControlBar(target, sy) {
    if (!(target instanceof Element)) return false;
    const video = target.closest("video");
    if (!video) return false;
    try {
      const r = video.getBoundingClientRect();
      return r.height > 100 && (r.bottom - sy) <= 54;
    } catch (_) {
      return false;
    }
  }

  function cleanupGestureVisuals(state, animate) {
    if (!state) return;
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

    // 1. Media Lightbox or Draft Lightbox
    const mediaModal = target instanceof Element ? target.closest('[data-testid="media-modal"]') : null;
    const draftLb = target instanceof Element ? target.closest("#mgy-draft-lightbox") : null;

    if (mediaModal && isVisible(mediaModal)) {
      if (target instanceof Element && target.closest('[data-testid="media-modal-header"], [data-testid="media-modal-zoom-controls"], [data-testid="media-modal-previous"], [data-testid="media-modal-next"], [data-testid="media-modal-footer"], button, a, input')) {
        return;
      }
      if (getMediaModalZoom(mediaModal) > 1.02) {
        return;
      }
      if (isInVideoControlBar(target, y)) {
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
        samples: [{ x, y, t: now }],
        modal: mediaModal,
        draftLb: null,
        visualEl: visualEl,
        backdropEl: getMediaBackdrop(mediaModal),
        headerEl: mediaModal.querySelector('[data-testid="media-modal-header"]'),
        footerEl: mediaModal.querySelector('[data-testid="media-modal-zoom-controls"]')?.parentElement || mediaModal.querySelector('[data-testid="media-modal-footer"]'),
        prevBtn: mediaModal.querySelector('[data-testid="media-modal-previous"]'),
        nextBtn: mediaModal.querySelector('[data-testid="media-modal-next"]'),
        crossed: false
      };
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
        samples: [{ x, y, t: now }],
        modal: null,
        draftLb: draftLb,
        visualEl: img,
        backdropEl: null,
        headerEl: null,
        footerEl: null,
        prevBtn: null,
        nextBtn: null,
        crossed: false
      };
      return;
    }

    // 2. Custom mobile sheet/modal swipe-down-to-close (when scrolled at top)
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

    if (g.kind === "media") {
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
        if (dy > 10 && dy > adx * 1.15) {
          g.mode = "mediaDismiss";
          if (g.visualEl) g.visualEl.style.willChange = "transform";
        } else if (hasPager && adx > 12 && adx > ady * 1.3) {
          g.mode = "mediaPager";
          if (g.visualEl) g.visualEl.style.willChange = "transform";
        } else if (ady > 16 && dy < 0) {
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

    if (ev && typeof ev.stopPropagation === "function") {
      const suppress = (ce) => {
        ce.stopPropagation();
        ce.preventDefault();
      };
      window.addEventListener("click", suppress, { capture: true, once: true });
      setTimeout(() => { window.removeEventListener("click", suppress, true); }, 280);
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

  window.addEventListener("touchstart", onTouchStart, { passive: true, capture: false });
  window.addEventListener("touchmove", onTouchMove, { passive: false, capture: false });
  window.addEventListener("touchend", onTouchEnd, { passive: true, capture: false });
  window.addEventListener("touchcancel", onTouchCancel, { passive: true, capture: false });
})();
