// Mobile Touch Gesture & Native History-Stack Overlay Sync for AnGe-Gravity
// - Leaves page-to-page edge-swipe navigation 100% to native OS/WebKit gestures
//   (iOS WKWebView `allowsBackForwardNavigationGestures = true`, iOS Safari PWA native swipe, Android system predictive back).
// - Pushes lightweight same-URL history sentinels whenever fullscreen modes (main/side pane maximize,
//   media lightbox, draft lightbox, feed expand) or mobile sheets/modals open on touch devices,
//   so native left-edge swipe-back restores the exact pre-fullscreen state instead of jumping to the previous tab/route,
//   while closing via UI buttons cleanly pops the sentinel so history never accumulates stale entries.
// - Provides unified layered `window.__agyHandleBack()` (for Android BackHandler & Escape fallback).
// - Provides native-feel media lightbox gestures (swipe-down-to-dismiss, horizontal swipe prev/next)
//   and swipe-down-to-close for custom mobile sheets/modals when scrolled to top.
(function () {
  if (window.__AGY_MOBILE_GESTURES_INSTALLED__) return;
  window.__AGY_MOBILE_GESTURES_INSTALLED__ = true;

  const SPRING = "cubic-bezier(0.22, 1, 0.36, 1)";
  const DISMISS_COMMIT_PX = 92;
  const DISMISS_COMMIT_VY = 0.48;
  const PAGER_COMMIT_PX = 48;
  const PAGER_COMMIT_VX = 0.35;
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

  function findExpandedFeedDetailsButton() {
    const btn = document.querySelector('[data-testid="feed-details-expand"]');
    if (!btn || !isVisible(btn)) return null;
    const lbl = (btn.getAttribute("aria-label") || "").toLowerCase();
    if (lbl.includes("collapse") || lbl.includes("收起") || lbl.includes("退出") || lbl.includes("split")) {
      return btn;
    }
    return null;
  }

  function isMainPaneMaximized() {
    return document.documentElement.getAttribute("data-mgy-main-maximized") === "1";
  }

  function isSidePaneMaximized() {
    return Boolean(document.querySelector('[data-side-panel-maximized="true"]'));
  }

  function isSidePaneOpen() {
    if (document.querySelector('[data-side-panel-docked="true"], [data-side-panel-maximized="true"]')) return true;
    const split = document.querySelector('[data-testid="aux-pane-split"]');
    if (split && split.getAttribute("data-mgy-split-open") === "1") return true;
    const toggle = document.querySelector('[data-testid="toggle-aux-sidebar"]');
    if (toggle && toggle.getAttribute("aria-expanded") === "true" && isVisible(toggle)) return true;
    return false;
  }

  function isSidebarPopoverOpen() {
    const bd = document.querySelector('[data-testid="sidebar-popover-backdrop"][data-browser-occluder="true"]');
    return Boolean(bd && isVisible(bd));
  }

  function isOverviewOverlayOpen() {
    const bd = document.querySelector('[data-testid="overview-panel-overlay-backdrop"]');
    return Boolean(bd && isVisible(bd));
  }

  function exitMainPaneMaximized() {
    if (!isMainPaneMaximized()) return false;
    const btn = document.getElementById("mgy-main-fullscreen-btn");
    if (btn && typeof btn.click === "function") {
      btn.click();
      return true;
    }
    document.documentElement.removeAttribute("data-mgy-main-maximized");
    return true;
  }

  function exitSidePaneMaximized() {
    if (!isSidePaneMaximized()) return false;
    const btn = document.querySelector('[data-testid="toggle-maximize-pane"]');
    if (btn && typeof btn.click === "function") {
      btn.click();
      return true;
    }
    return false;
  }

  function exitSidePaneOpen() {
    if (!isSidePaneOpen()) return false;
    const toggle = document.querySelector('[data-testid="toggle-aux-sidebar"]');
    if (toggle && typeof toggle.click === "function") {
      toggle.click();
      return true;
    }
    const mobToggle = document.querySelector('[data-testid="mobile-toggle-aux-sidebar"]');
    if (mobToggle && typeof mobToggle.click === "function") {
      mobToggle.click();
      return true;
    }
    return false;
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

  function isSheetActive(el) {
    if (!isVisible(el)) return false;
    if (el.hasAttribute("data-ending-style") || el.hasAttribute("data-closed")) return false;
    return true;
  }

  function findTopBottomSheet() {
    const sheets = Array.from(document.querySelectorAll('[data-bottom-sheet-popup]')).filter(isSheetActive);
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

  function closeBottomSheet(sheet) {
    if (!sheet) return false;
    dispatchEscapeOn(sheet);
    setTimeout(() => {
      if (sheet.isConnected && isSheetActive(sheet)) {
        const bds = document.querySelectorAll('[data-testid="bottom-sheet-backdrop"]');
        const bd = bds.length ? bds[bds.length - 1] : null;
        if (bd) {
          try { bd.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, cancelable: true, pointerType: "touch" })); } catch (_) {}
          try { bd.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true })); } catch (_) {}
          if (typeof bd.click === "function") bd.click();
        }
      }
    }, 30);
    return true;
  }

  let powerToolsBackHandler = null;

  function closeOverlayByKey(key) {
    if (key === "draft-lightbox") {
      const lb = document.getElementById("mgy-draft-lightbox");
      return lb && isVisible(lb) ? closeDraftLightbox(lb) : false;
    }
    if (key === "media-modal") {
      const modal = document.querySelector('[data-testid="media-modal"]');
      return modal && isVisible(modal) ? closeMediaModal(modal) : false;
    }
    if (key === "main-max") {
      return exitMainPaneMaximized();
    }
    if (key === "side-max") {
      return exitSidePaneMaximized();
    }
    if (key === "side-open") {
      return exitSidePaneOpen();
    }
    if (key === "sidebar-popover") {
      const bd = document.querySelector('[data-testid="sidebar-popover-backdrop"][data-browser-occluder="true"]');
      if (bd && typeof bd.click === "function") { bd.click(); return true; }
      return false;
    }
    if (key === "overview-panel") {
      const bd = document.querySelector('[data-testid="overview-panel-overlay-backdrop"]');
      if (bd && typeof bd.click === "function") { bd.click(); return true; }
      return false;
    }
    if (key === "feed-expand") {
      const btn = findExpandedFeedDetailsButton();
      if (btn) { btn.click(); return true; }
      return false;
    }
    if (key === "mgy-ctx-popover" || key === "mgy-outline-popover") {
      const el = document.getElementById(key);
      if (!el || !isVisible(el)) return false;
      if (powerToolsBackHandler && powerToolsBackHandler()) return true;
      dispatchEscapeOn(el);
      return true;
    }
    if (key === "mgy-pt-backdrop") {
      const bd = document.getElementById("mgy-pt-backdrop");
      if (!bd || !isVisible(bd)) return false;
      if (powerToolsBackHandler && powerToolsBackHandler()) return true;
      const closeBtn = bd.querySelector('#mgy-pt-close, button[aria-label*="关闭"], button[aria-label*="Close"]');
      if (closeBtn) closeBtn.click();
      else bd.click();
      return true;
    }
    if (key === "mgy-ai-backdrop") {
      const bd = document.getElementById("mgy-ai-backdrop");
      if (!bd || !isVisible(bd)) return false;
      const closeBtn = bd.querySelector('[data-ai-close], .mgy-ai-close, button[aria-label*="关闭"], button[aria-label*="Close"]');
      if (closeBtn) closeBtn.click();
      else bd.click();
      return true;
    }
    if (key === "mgy-drafts-popover") {
      const pop = document.getElementById("mgy-drafts-popover");
      if (!pop || !isVisible(pop)) return false;
      const btn = document.getElementById("mgy-drafts-inbox-btn");
      if (btn) { btn.click(); return true; }
      return false;
    }
    if (key.startsWith("bottom-sheet:")) {
      const sheet = findTopBottomSheet();
      return sheet ? closeBottomSheet(sheet) : false;
    }
    return false;
  }

  // Install unified back handler (used by Android native BackHandler and Escape fallback)
  function installUnifiedBackHandler() {
    const prevHandler = typeof window.__agyHandleBack === "function" && !window.__agyHandleBack.__mgyUnified
      ? window.__agyHandleBack
      : (window.__agyHandleBack && window.__agyHandleBack.__mgyPrev) || null;
    if (prevHandler) powerToolsBackHandler = prevHandler;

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
        return closeOverlayByKey("mgy-ai-backdrop");
      }
      const customEl = findCustomDismissibleOverlay();
      if (customEl) {
        if (customEl.id === "mgy-drafts-popover") {
          return closeOverlayByKey("mgy-drafts-popover");
        }
        if (prevHandler && prevHandler()) return true;
        dispatchEscapeOn(customEl);
        return true;
      }
      const sheet = findTopBottomSheet();
      if (sheet) {
        return closeBottomSheet(sheet);
      }
      const dlg = findTopDialog();
      if (dlg) {
        dispatchEscapeOn(dlg);
        return true;
      }
      if (isMainPaneMaximized()) {
        return exitMainPaneMaximized();
      }
      if (isSidePaneMaximized()) {
        return exitSidePaneMaximized();
      }
      if (isSidebarPopoverOpen()) {
        return closeOverlayByKey("sidebar-popover");
      }
      if (isOverviewOverlayOpen()) {
        return closeOverlayByKey("overview-panel");
      }
      const feedExp = findExpandedFeedDetailsButton();
      if (feedExp) {
        feedExp.click();
        return true;
      }
      if (isSidePaneOpen()) {
        return exitSidePaneOpen();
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

  // Only bind touch content gestures & native-back history sentinels on touch-capable mobile/tablet devices.
  const isTouchCapable = ("ontouchstart" in window) || ((navigator && navigator.maxTouchPoints) > 0);
  if (!isTouchCapable) return;
  const isMobileTouchDevice = Boolean(
    (window.matchMedia && window.matchMedia("(pointer: coarse)").matches) ||
    /iPhone|iPad|iPod|Android/i.test((navigator && navigator.userAgent) || "") ||
    ((navigator && navigator.platform) === "MacIntel" && (navigator && navigator.maxTouchPoints) > 1)
  );

  // ---- Native Swipe-Back History Sentinel Stack for Fullscreen, Side Panels & Overlays ----
  // When a fullscreen view, right side panel, drawer, lightbox, or mobile sheet opens on touch devices,
  // push a same-URL history sentinel so iOS native WKWebView/Safari swipe-back (`history.back()`)
  // restores the exact pre-open state of the current tab/conversation instead of jumping to the
  // previous tab/route. Closing via UI buttons silently pops the sentinel so history stays clean.
  const overlayStack = [];
  const recentlyPoppedUntil = new Map();
  let overlaySeq = (history.state && typeof history.state.__mgyOverlaySeq === "number")
    ? history.state.__mgyOverlaySeq
    : 0;
  let pendingSelfPops = 0;
  let pendingSelfPopCleanUrl = "";
  let closingFromPop = false;
  function normalizeOverlayRouteKey(rawHref) {
    try {
      const u = new URL(String(rawHref || ""), (typeof location !== "undefined" && location.origin) ? location.origin : "http://localhost");
      // AntiGravity opens/closes mobile file & image preview bottom sheets by toggling `?tab=file__...` via replaceState.
      // Treat `?tab=` changes on the same pathname as same-route overlay transitions rather than cross-page navigation!
      u.searchParams.delete("tab");
      const qs = u.searchParams.toString();
      return u.origin + u.pathname + (qs ? "?" + qs : "");
    } catch (_) {
      return String(rawHref || "").split("?")[0];
    }
  }
  let lastRouteKey = normalizeOverlayRouteKey(location.href);
  let baselinePanels = new Set();

  function getActiveOverlayKeys() {
    const keys = [];
    if (isSidePaneOpen()) keys.push("side-open");
    if (isMainPaneMaximized()) keys.push("main-max");
    if (isSidePaneMaximized()) keys.push("side-max");
    if (findExpandedFeedDetailsButton()) keys.push("feed-expand");
    if (isSidebarPopoverOpen()) keys.push("sidebar-popover");
    if (isOverviewOverlayOpen()) keys.push("overview-panel");
    const sheets = Array.from(document.querySelectorAll('[data-bottom-sheet-popup]')).filter(isSheetActive);
    if (sheets.length) {
      sheets.sort((a, b) => (parseInt(a.getAttribute("data-sheet-depth") || "0", 10) || 0) - (parseInt(b.getAttribute("data-sheet-depth") || "0", 10) || 0));
      for (let i = 0; i < sheets.length; i++) {
        const depth = sheets[i].getAttribute("data-sheet-depth") || String(i);
        keys.push("bottom-sheet:" + depth);
      }
    }
    if (isVisible(document.getElementById("mgy-pt-backdrop"))) keys.push("mgy-pt-backdrop");
    if (isVisible(document.getElementById("mgy-ai-backdrop"))) keys.push("mgy-ai-backdrop");
    if (isVisible(document.getElementById("mgy-drafts-popover"))) keys.push("mgy-drafts-popover");
    if (isVisible(document.getElementById("mgy-ctx-popover"))) keys.push("mgy-ctx-popover");
    if (isVisible(document.getElementById("mgy-outline-popover"))) keys.push("mgy-outline-popover");
    if (isVisible(document.querySelector('[data-testid="media-modal"]'))) keys.push("media-modal");
    if (isVisible(document.getElementById("mgy-draft-lightbox"))) keys.push("draft-lightbox");
    return keys;
  }

  function pushOverlaySentinel(key) {
    try {
      const cur = (history.state && typeof history.state === "object") ? history.state : {};
      const seq = ++overlaySeq;
      // Preserve cur.__TSR_index unchanged so TanStack Router never mistakes a same-URL
      // overlay sentinel push/pop for a route navigation that resets conversation scroll.
      const nextState = Object.assign({}, cur, {
        __mgyOverlay: key,
        __mgyOverlaySeq: seq
      });
      history.pushState(nextState, "", location.href);
      overlayStack.push({ key, seq });
    } catch (_) {}
  }

  let savedScrollAnchors = [];
  let scrollGuardRafId = 0;
  let scrollGuardActiveUntil = 0;
  let scrollGuardTouchOrigin = null;
  let lastPreviewClosedAt = 0;

  function isExcludedOverlayContainer(el) {
    if (!el || typeof el.closest !== "function") return false;
    return Boolean(
      el.closest('[data-testid="media-modal"]') ||
      el.closest("#mgy-media-lightbox-root") ||
      el.closest('[data-bottom-sheet-popup]') ||
      el.closest("[data-side-panel-body]") ||
      el.closest("#mgy-draft-lightbox")
    );
  }

  function isClosingOrClosedOverlayNode(el) {
    if (!el || typeof el.closest !== "function") return false;
    return Boolean(
      el.closest('[data-bottom-sheet-popup][data-closed], [data-bottom-sheet-popup][data-ending-style], [data-testid="media-modal"][data-closed], [data-testid="media-modal"][data-ending-style], [role="dialog"][data-closed], [role="dialog"][data-ending-style]')
    );
  }

  // On iOS Safari / WKWebView, Base UI FocusScope fires bare `.focus()` (without preventScroll)
  // on off-screen exiting bottom-sheets/media-modals ~550-600ms after close AND calls finalFocus
  // on background trigger buttons once inert/aria-hidden clears. Both yank the WebKit scroll viewport.
  if (isMobileTouchDevice && typeof HTMLElement !== "undefined" && HTMLElement.prototype && typeof HTMLElement.prototype.focus === "function" && !HTMLElement.prototype.focus.__mgyPreviewFocusGuard) {
    try {
      const origFocus = HTMLElement.prototype.focus;
      const guardedFocus = function (options) {
        try {
          if (this && this.nodeType === 1) {
            // 1. Never focus an already-closing / off-screen exiting dialog or bottom-sheet
            if (isClosingOrClosedOverlayNode(this)) {
              return;
            }
            // 2. While preview-close scroll guard is active (920ms after closing media-modal / bottom-sheet),
            //    skip programmatic focus return onto non-editable background buttons/triggers so iOS WebKit never jumps.
            const inCloseWindow = Boolean(scrollGuardActiveUntil && Date.now() <= scrollGuardActiveUntil) ||
              (lastPreviewClosedAt > 0 && (Date.now() - lastPreviewClosedAt) <= 950);
            if (inCloseWindow && !isTextInputTarget(this)) {
              const insideActiveOverlay = Boolean(
                typeof this.closest === "function" &&
                this.closest('[data-testid="media-modal"]:not([data-closed]):not([data-ending-style]), [data-bottom-sheet-popup]:not([data-closed]):not([data-ending-style]), #mgy-media-lightbox-root')
              );
              if (!insideActiveOverlay) {
                return;
              }
            }
            // 3. On touch devices, force preventScroll:true for any non-input element focus inside overlays/popups
            if (!isTextInputTarget(this)) {
              if (!options || typeof options !== "object" || options.preventScroll !== true) {
                return origFocus.call(this, Object.assign({}, (options && typeof options === "object") ? options : null, { preventScroll: true }));
              }
            }
          }
        } catch (_) {}
        return origFocus.apply(this, arguments);
      };
      guardedFocus.__mgyPreviewFocusGuard = true;
      HTMLElement.prototype.focus = guardedFocus;
    } catch (_) {}
  }

  function stopMainScrollGuard() {
    if (scrollGuardRafId && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(scrollGuardRafId);
    }
    scrollGuardRafId = 0;
    scrollGuardActiveUntil = 0;
    scrollGuardTouchOrigin = null;
  }

  function findVisualAnchorInViewport(vp) {
    if (!vp || typeof vp.querySelectorAll !== "function" || typeof vp.getBoundingClientRect !== "function") {
      return null;
    }
    try {
      const vr = vp.getBoundingClientRect();
      if (!vr || vr.height <= 0) return null;
      const items = vp.querySelectorAll('[data-testid="agent-response"], [data-testid="user-message"], [data-turn-id], [data-step-index]');
      for (let i = 0; i < items.length; i++) {
        const node = items[i];
        if (!node || !node.isConnected || typeof node.getBoundingClientRect !== "function") continue;
        const r = node.getBoundingClientRect();
        if (r.width <= 0 || r.height <= 0) continue;
        if (r.bottom >= vr.top + 8 && r.top <= vr.bottom - 8) {
          return { anchorEl: node, anchorOffset: r.top - vr.top };
        }
      }
    } catch (_) {}
    return null;
  }

  function collectMainScrollAnchors() {
    const out = [];
    if (!document || typeof document.querySelectorAll !== "function") return out;
    try {
      const winY = typeof window.scrollY === "number" ? window.scrollY : 0;
      // Always protect window.scrollY (even when 0!) so iOS WebKit cannot yank the root viewport downward on close.
      out.push({ isWindow: true, top: winY });
      const seen = new Set();
      const pushCandidate = (el) => {
        if (!el || seen.has(el) || !el.isConnected) return;
        seen.add(el);
        if (isExcludedOverlayContainer(el)) return;
        const sh = Number(el.scrollHeight) || 0;
        const ch = Number(el.clientHeight) || 0;
        if (sh <= ch + 20) return;
        const visual = findVisualAnchorInViewport(el);
        out.push({
          el,
          top: Number(el.scrollTop) || 0,
          sh,
          anchorEl: visual ? visual.anchorEl : null,
          anchorOffset: visual ? visual.anchorOffset : 0
        });
      };

      // 1. Primary AntiGravity & ChatGPT conversation viewports (exact selectors first)
      const primary = document.querySelectorAll('[data-testid="autoscroll-viewport"], #cx-stream-viewport');
      for (let i = 0; i < primary.length; i++) pushCandidate(primary[i]);

      // 2. Fallback: scrollable ancestor of [data-step-list] inside [data-autoscroll-overlay-host]
      if (typeof document.querySelector === "function") {
        const host = document.querySelector("[data-autoscroll-overlay-host]");
        const stepList = host && typeof host.querySelector === "function" ? host.querySelector("[data-step-list]") : null;
        let cur = stepList ? stepList.parentElement : null;
        while (cur && cur !== host) {
          pushCandidate(cur);
          cur = cur.parentElement;
        }
      }

      // 3. Generic main scrollable containers outside modals/sheets/side-panel
      const candidates = document.querySelectorAll('[class*="overflow-y-auto"], [class*="overflow-y-scroll"], [class*="overflow-auto"], main, [role="main"]');
      for (let i = 0; i < candidates.length; i++) pushCandidate(candidates[i]);
    } catch (_) {}
    return out;
  }

  function snapshotMainScrollIfIdle() {
    if (overlayStack.length === 0) {
      savedScrollAnchors = collectMainScrollAnchors();
    }
  }

  function applyScrollAnchors(anchors) {
    if (!anchors || !anchors.length) return;
    for (let i = 0; i < anchors.length; i++) {
      const a = anchors[i];
      try {
        if (a.isWindow) {
          if (typeof window.scrollY === "number" && Math.abs(window.scrollY - a.top) > 2 && typeof window.scrollTo === "function") {
            window.scrollTo(0, a.top);
          }
          continue;
        }
        if (!a.el || !a.el.isConnected) continue;
        // Prefer visual DOM anchor comparison so legitimate upstream history prepends (which grow
        // scrollHeight and shift scrollTop while keeping the visible message stationary) are NEVER fought!
        if (a.anchorEl && a.anchorEl.isConnected && typeof a.anchorEl.getBoundingClientRect === "function" && typeof a.el.getBoundingClientRect === "function") {
          const vr = a.el.getBoundingClientRect();
          const ar = a.anchorEl.getBoundingClientRect();
          if (vr.height > 0 && ar.width > 0 && ar.height > 0) {
            const visualDrift = (ar.top - vr.top) - a.anchorOffset;
            if (Math.abs(visualDrift) > 3) {
              a.el.scrollTop = Math.max(0, (Number(a.el.scrollTop) || 0) + visualDrift);
            }
            continue;
          }
        }
        // Fallback when no visual DOM anchor exists: only restore if scrollHeight did not grow due to prepended history.
        const curSH = Number(a.el.scrollHeight) || 0;
        if (a.sh > 0 && Math.abs(curSH - a.sh) > 4) continue;
        if (Math.abs((Number(a.el.scrollTop) || 0) - a.top) > 3) {
          a.el.scrollTop = a.top;
        }
      } catch (_) {}
    }
  }

  function guardMainScrollAfterOverlayClose(anchorsOverride, durationMs) {
    const anchors = Array.isArray(anchorsOverride) && anchorsOverride.length > 0
      ? anchorsOverride
      : (savedScrollAnchors.length > 0 ? savedScrollAnchors : collectMainScrollAnchors());
    if (!anchors || anchors.length === 0) return;
    const ms = typeof durationMs === "number" && durationMs > 0 ? durationMs : 920;
    lastPreviewClosedAt = Date.now();
    const targetUntil = lastPreviewClosedAt + ms;
    const prevUntil = scrollGuardActiveUntil;
    stopMainScrollGuard();
    // 920ms covers Base UI bottom-sheet exit transition (~550ms) + delayed V.request focus callbacks (~600ms) + async history.back()
    scrollGuardActiveUntil = Math.max(prevUntil, targetUntil);
    let remainingFrames = 72;
    let inSyncTick = false;
    const tick = () => {
      scrollGuardRafId = 0;
      if (inSyncTick || remainingFrames-- <= 0 || Date.now() > scrollGuardActiveUntil) {
        scrollGuardActiveUntil = 0;
        return;
      }
      inSyncTick = true;
      applyScrollAnchors(anchors);
      if (typeof requestAnimationFrame === "function") {
        scrollGuardRafId = requestAnimationFrame(tick);
      }
      inSyncTick = false;
    };
    applyScrollAnchors(anchors);
    if (typeof requestAnimationFrame === "function") {
      scrollGuardRafId = requestAnimationFrame(tick);
    }
  }

  if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
    // Only yield an active scroll guard once the user actually drags (>10px) or scrolls on main content
    // (a bare tap to close a modal/sheet must NEVER prematurely cancel the post-close guard!).
    window.addEventListener("touchstart", (ev) => {
      if (!scrollGuardActiveUntil) return;
      const t = ev && ev.target;
      if (t && typeof t.closest === "function" && (isExcludedOverlayContainer(t) || isClosingOrClosedOverlayNode(t))) {
        scrollGuardTouchOrigin = null;
        return;
      }
      const pt = ev && ev.touches && ev.touches[0];
      if (pt) {
        scrollGuardTouchOrigin = { x: pt.clientX, y: pt.clientY };
      }
    }, { passive: true, capture: true });
    window.addEventListener("touchmove", (ev) => {
      if (!scrollGuardActiveUntil || !scrollGuardTouchOrigin) return;
      const pt = ev && ev.touches && ev.touches[0];
      if (!pt) return;
      if (Math.abs(pt.clientY - scrollGuardTouchOrigin.y) > 10 || Math.abs(pt.clientX - scrollGuardTouchOrigin.x) > 10) {
        stopMainScrollGuard();
      }
    }, { passive: true, capture: true });
    window.addEventListener("touchend", () => {
      scrollGuardTouchOrigin = null;
    }, { passive: true, capture: true });
    window.addEventListener("wheel", stopMainScrollGuard, { passive: true, capture: true });
  }

  function isPreviewLikeOverlayKey(k) {
    return (
      k === "media-modal" ||
      k === "draft-lightbox" ||
      k === "side-open" ||
      String(k || "").startsWith("bottom-sheet:")
    );
  }

  function syncOverlayHistory() {
    if (!isMobileTouchDevice || closingFromPop) return;
    const activeKeys = getActiveOverlayKeys();
    const activeSet = new Set(activeKeys);

    // If the SPA navigated to a brand-new route (ignoring `?tab=` preview sheet query toggles),
    // drop previous page's stack cleanly without calling history.back().
    const curRouteKey = normalizeOverlayRouteKey(location.href);
    if (curRouteKey !== lastRouteKey) {
      lastRouteKey = curRouteKey;
      overlayStack.length = 0;
      baselinePanels = new Set();
      if (activeSet.has("side-open")) baselinePanels.add("side-open");
      return;
    }

    // Clear baseline lock once the user closes a pre-existing docked panel so reopening it pushes a sentinel.
    for (const bk of Array.from(baselinePanels)) {
      if (!activeSet.has(bk)) baselinePanels.delete(bk);
    }

    // 1. Check if top overlay(s) were closed via UI (not popstate) and clean up matching sentinels
    let popCount = 0;
    let closedPreviewOverlay = false;
    const curStateSeq = (history.state && typeof history.state.__mgyOverlaySeq === "number")
      ? history.state.__mgyOverlaySeq
      : 0;

    while (overlayStack.length > 0 && !activeSet.has(overlayStack[overlayStack.length - 1].key)) {
      const removed = overlayStack.pop();
      if (isPreviewLikeOverlayKey(removed.key)) closedPreviewOverlay = true;
      // Only unwind history if our sentinel is still at the tip of the history stack
      // (if user navigated to a brand new URL while overlay was open, curStateSeq won't match).
      if (popCount === 0 && curStateSeq === removed.seq) {
        popCount = 1;
      } else if (popCount > 0) {
        popCount++;
      }
    }

    // Remove any non-top stale entries silently without disturbing history above them
    for (let i = overlayStack.length - 1; i >= 0; i--) {
      if (!activeSet.has(overlayStack[i].key)) {
        if (isPreviewLikeOverlayKey(overlayStack[i].key)) closedPreviewOverlay = true;
        overlayStack.splice(i, 1);
      }
    }

    if (closedPreviewOverlay && overlayStack.length === 0) {
      guardMainScrollAfterOverlayClose();
    }

    if (popCount > 0) {
      pendingSelfPops++;
      pendingSelfPopCleanUrl = location.href;
      setTimeout(() => {
        if (pendingSelfPops > 0) pendingSelfPops--;
        if (pendingSelfPops === 0) pendingSelfPopCleanUrl = "";
      }, 600);
      try {
        if (popCount === 1) history.back();
        else history.go(-popCount);
      } catch (_) {
        if (pendingSelfPops > 0) pendingSelfPops--;
        if (pendingSelfPops === 0) pendingSelfPopCleanUrl = "";
      }
    }

    // Clear recentlyPopped cooldown immediately once the overlay has finished unmounting from DOM
    for (const rk of Array.from(recentlyPoppedUntil.keys())) {
      if (!activeSet.has(rk)) recentlyPoppedUntil.delete(rk);
    }

    // 2. Push sentinels for any newly opened overlay/fullscreen/side-panel states
    const now = Date.now();
    const trackedSet = new Set(overlayStack.map((item) => item.key));
    for (let i = 0; i < activeKeys.length; i++) {
      const k = activeKeys[i];
      const cooldownUntil = recentlyPoppedUntil.get(k) || 0;
      if (cooldownUntil > now) continue;
      if (cooldownUntil) recentlyPoppedUntil.delete(k);
      if (!trackedSet.has(k) && !baselinePanels.has(k)) {
        if (isPreviewLikeOverlayKey(k)) snapshotMainScrollIfIdle();
        pushOverlaySentinel(k);
        trackedSet.add(k);
      }
    }
  }

  let overlaySyncRafId = 0;

  function cancelScheduledOverlayHistorySync() {
    if (overlaySyncRafId && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(overlaySyncRafId);
    }
    overlaySyncRafId = 0;
  }

  function scheduleOverlayHistorySync() {
    if (!isMobileTouchDevice || closingFromPop) return;
    if (overlaySyncRafId) return;
    if (typeof requestAnimationFrame === "function") {
      overlaySyncRafId = requestAnimationFrame(() => {
        overlaySyncRafId = 0;
        syncOverlayHistory();
      });
    } else {
      syncOverlayHistory();
    }
  }

  function onPopState(ev) {
    if (!isMobileTouchDevice) return;
    if (pendingSelfPops > 0) {
      pendingSelfPops--;
      const targetCleanUrl = pendingSelfPopCleanUrl;
      if (pendingSelfPops === 0) pendingSelfPopCleanUrl = "";
      // If the underlying history entry still carries a stale `?tab=...` from AntiGravity's pre-sentinel replaceState,
      // scrub it back to the clean post-close URL so a future swipe-back won't resurrect the closed preview sheet.
      if (targetCleanUrl && location.href !== targetCleanUrl && normalizeOverlayRouteKey(location.href) === normalizeOverlayRouteKey(targetCleanUrl)) {
        try {
          if (typeof history.replaceState === "function") {
            history.replaceState(history.state, "", targetCleanUrl);
          }
        } catch (_) {}
      }
      // Re-assert saved scroll anchors right after async history.back() completes on iOS WebKit
      if (savedScrollAnchors.length > 0 && lastPreviewClosedAt > 0 && (Date.now() - lastPreviewClosedAt) < 1200) {
        guardMainScrollAfterOverlayClose(savedScrollAnchors, 550);
      }
      // Consume synthetic overlay-unwind popstate so SPA routers never re-trigger scroll restoration
      if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      return;
    }
    const curRouteKey = normalizeOverlayRouteKey(location.href);
    if (curRouteKey !== lastRouteKey) {
      cancelScheduledOverlayHistorySync();
      stopMainScrollGuard();
      savedScrollAnchors = [];
      lastRouteKey = curRouteKey;
      overlayStack.length = 0;
      recentlyPoppedUntil.clear();
      baselinePanels = new Set();
      if (isSidePaneOpen()) baselinePanels.add("side-open");
      return;
    }
    if (overlayStack.length === 0) return;

    const curSeq = (history.state && typeof history.state.__mgyOverlaySeq === "number")
      ? history.state.__mgyOverlaySeq
      : 0;

    const toClose = [];
    while (overlayStack.length > 0 && overlayStack[overlayStack.length - 1].seq > curSeq) {
      toClose.push(overlayStack.pop());
    }
    if (toClose.length === 0) return;

    // Stop propagation before TanStack Router sees this same-URL overlay popstate
    if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
    if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();

    const preCloseAnchors = savedScrollAnchors.length > 0 ? savedScrollAnchors : collectMainScrollAnchors();
    const closingPreview = toClose.some((item) => isPreviewLikeOverlayKey(item.key));

    cancelScheduledOverlayHistorySync();
    closingFromPop = true;
    const cooldownDeadline = Date.now() + 450;
    try {
      for (let i = 0; i < toClose.length; i++) {
        recentlyPoppedUntil.set(toClose[i].key, cooldownDeadline);
        closeOverlayByKey(toClose[i].key);
      }
    } finally {
      closingFromPop = false;
    }
    if (closingPreview) {
      guardMainScrollAfterOverlayClose(preCloseAnchors);
    }
  }

  window.addEventListener("popstate", onPopState, true);

  function startOverlayObserver() {
    if (!isMobileTouchDevice) return;
    try {
      const root = document.documentElement;
      if (!root) return;
      // Record any already-open docked side panel at initial page boot as baseline so we don't synthesize extra history on boot
      lastRouteKey = normalizeOverlayRouteKey(location.href);
      if (isSidePaneOpen()) baselinePanels.add("side-open");
      // Watch #mgy-drafts-popover style toggles directly instead of observing `style` across the entire document subtree
      let draftsPopoverObs = null;
      let draftsPopoverNode = null;
      const ensureDraftsPopoverStyleObserver = () => {
        const pop = document.getElementById("mgy-drafts-popover");
        if (pop === draftsPopoverNode && (!pop || pop.isConnected)) return;
        if (draftsPopoverObs) {
          draftsPopoverObs.disconnect();
          draftsPopoverObs = null;
        }
        draftsPopoverNode = pop && pop.isConnected ? pop : null;
        if (draftsPopoverNode) {
          draftsPopoverObs = new MutationObserver(() => {
            if (!closingFromPop) scheduleOverlayHistorySync();
          });
          draftsPopoverObs.observe(draftsPopoverNode, { attributes: true, attributeFilter: ["style"] });
        }
      };
      ensureDraftsPopoverStyleObserver();

      const mo = new MutationObserver((mutations) => {
        if (closingFromPop) return;
        let relevant = false;
        for (let i = 0; i < mutations.length; i++) {
          const m = mutations[i];
          if (m.type === "childList") {
            relevant = true;
            break;
          }
          if (m.type === "attributes") {
            const name = m.attributeName;
            if (
              name === "data-mgy-main-maximized" ||
              name === "data-side-panel-maximized" ||
              name === "data-side-panel-docked" ||
              name === "data-mgy-split-open" ||
              name === "data-browser-occluder" ||
              name === "data-open" ||
              name === "data-ending-style" ||
              name === "data-closed"
            ) {
              relevant = true;
              break;
            }
            if (name === "aria-expanded" && m.target && m.target.getAttribute && m.target.getAttribute("data-testid") === "toggle-aux-sidebar") {
              relevant = true;
              break;
            }
            if (name === "aria-label" && m.target && m.target.getAttribute && m.target.getAttribute("data-testid") === "feed-details-expand") {
              relevant = true;
              break;
            }
          }
        }
        if (relevant) {
          ensureDraftsPopoverStyleObserver();
          scheduleOverlayHistorySync();
        }
      });
      mo.observe(root, {
        childList: true,
        subtree: true,
        attributes: true,
        attributeFilter: [
          "data-mgy-main-maximized",
          "data-side-panel-maximized",
          "data-side-panel-docked",
          "data-mgy-split-open",
          "data-browser-occluder",
          "data-open",
          "data-ending-style",
          "data-closed",
          "aria-expanded",
          "aria-label"
        ]
      });
      syncOverlayHistory();
    } catch (_) {}
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startOverlayObserver, { once: true });
  } else {
    startOverlayObserver();
  }

  // ---- Content Touch Gestures (Photo Lightbox Dismiss/Pager + Custom Sheet Dismiss) ----
  let g = null;
  let activeTouchMoveBound = false;

  // Bind non-passive touchmove only while an eligible swipe gesture is tracked so idle
  // scrolling stays on the browser compositor thread without waiting on JS.
  function bindActiveTouchMove() {
    if (activeTouchMoveBound) return;
    activeTouchMoveBound = true;
    window.addEventListener("touchmove", onTouchMove, { passive: false, capture: false });
  }

  function unbindActiveTouchMove() {
    if (!activeTouchMoveBound) return;
    activeTouchMoveBound = false;
    if (typeof window.removeEventListener === "function") {
      window.removeEventListener("touchmove", onTouchMove, { capture: false });
    }
  }

  function clearActiveGesture(restoreVisuals, animate) {
    if (g && restoreVisuals) {
      cleanupGestureVisuals(g, animate);
    }
    g = null;
    unbindActiveTouchMove();
  }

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
    if (!ev || !ev.touches || ev.touches.length !== 1) {
      if (g) {
        clearActiveGesture(true, false);
      }
      return;
    }
    if (g) {
      clearActiveGesture(true, false);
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
      if (target instanceof Element && target.closest('[data-testid="media-modal-header"], [data-testid="media-modal-zoom-controls"], [data-testid="mgy-media-modal-reset-default"], [data-testid="media-modal-previous"], [data-testid="media-modal-next"], [data-testid="media-modal-footer"], button, a, input')) {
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
      bindActiveTouchMove();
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
      bindActiveTouchMove();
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
        bindActiveTouchMove();
      }
    }
  }

  function onTouchMove(ev) {
    if (!g) {
      unbindActiveTouchMove();
      return;
    }
    if (ev.touches.length !== 1) {
      clearActiveGesture(true, false);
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
        clearActiveGesture(true, false);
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
        } else if (hasPager && adx > 10 && adx > ady * 1.15) {
          g.mode = "mediaPager";
          if (g.visualEl) g.visualEl.style.willChange = "transform";
        } else if (ady > 16 && dy < 0) {
          clearActiveGesture(false, false);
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
          clearActiveGesture(false, false);
          return;
        }
        if (dy > 12 && dy > adx * 1.35) {
          g.mode = "sheetDismiss";
          g.sheetEl.style.willChange = "transform";
        } else if (dy < -10) {
          clearActiveGesture(false, false);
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
    if (!g) {
      unbindActiveTouchMove();
      return;
    }
    const state = g;
    g = null;
    unbindActiveTouchMove();

    if (!state.mode) return;
    const now = Date.now();
    const { vx, vy } = getVelocity(state, now);

    if (ev && typeof ev.stopPropagation === "function") {
      // Only suppress the synthetic ghost click emitted by the browser after touch release;
      // never swallow our own programmatic prevBtn.click() / nextBtn.click()!
      const suppress = (ce) => {
        if (!ce || ce.isTrusted === false) return;
        ce.stopPropagation();
        ce.preventDefault();
        window.removeEventListener("click", suppress, true);
      };
      window.addEventListener("click", suppress, { capture: true });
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
    if (!g) {
      unbindActiveTouchMove();
      return;
    }
    clearActiveGesture(true, true);
  }

  window.addEventListener("touchstart", onTouchStart, { passive: true, capture: true });
  window.addEventListener("touchend", onTouchEnd, { passive: true, capture: true });
  window.addEventListener("touchcancel", onTouchCancel, { passive: true, capture: true });
  window.addEventListener("blur", onTouchCancel, { passive: true });
  window.addEventListener("pagehide", onTouchCancel, { passive: true });
})();
