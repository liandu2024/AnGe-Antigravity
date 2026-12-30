(function (global) {
  "use strict";

  var STYLE_ID = "mgy-media-lightbox-style";
  var ROOT_ID = "mgy-media-lightbox-root";
  var MIN_ZOOM = 0.25;
  var MAX_ZOOM = 8;
  var ZOOM_STEP = 1.25;

  var activeLightbox = null;
  var lightboxPendingSelfPops = 0;
  var lightboxHistorySeq = 0;
  var lightboxPopBound = false;
  var lightboxScrollGuardRaf = 0;
  var lightboxScrollGuardUntil = 0;
  var lightboxScrollGuardAnchors = [];
  var lightboxScrollTouchOrigin = null;

  function stopLightboxScrollGuard() {
    if (lightboxScrollGuardRaf && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(lightboxScrollGuardRaf);
    }
    lightboxScrollGuardRaf = 0;
    lightboxScrollGuardUntil = 0;
    lightboxScrollTouchOrigin = null;
  }

  function applyLightboxSavedScroll(anchors) {
    if (!anchors || !anchors.length) return;
    for (var si = 0; si < anchors.length; si++) {
      var rec = anchors[si];
      try {
        if (rec.isWindow && typeof window !== "undefined" && typeof window.scrollTo === "function") {
          if (Math.abs((window.scrollY || 0) - rec.top) > 2) window.scrollTo(0, rec.top);
        } else if (rec.el && rec.el.isConnected) {
          var curSH = Number(rec.el.scrollHeight) || 0;
          if (rec.sh > 0 && Math.abs(curSH - rec.sh) > 4) continue;
          if (Math.abs((Number(rec.el.scrollTop) || 0) - rec.top) > 2) {
            rec.el.scrollTop = rec.top;
          }
        }
      } catch (_) {}
    }
  }

  function startLightboxScrollGuard(anchors, durationMs) {
    if (!anchors || !anchors.length) return;
    stopLightboxScrollGuard();
    lightboxScrollGuardAnchors = anchors;
    lightboxScrollGuardUntil = Date.now() + (durationMs || 620);
    applyLightboxSavedScroll(anchors);
    if (typeof requestAnimationFrame === "function") {
      var remainingFrames = 48;
      var inSyncTick = false;
      var tick = function () {
        lightboxScrollGuardRaf = 0;
        if (inSyncTick || remainingFrames-- <= 0 || Date.now() > lightboxScrollGuardUntil) {
          lightboxScrollGuardUntil = 0;
          return;
        }
        inSyncTick = true;
        applyLightboxSavedScroll(lightboxScrollGuardAnchors);
        lightboxScrollGuardRaf = requestAnimationFrame(tick);
        inSyncTick = false;
      };
      lightboxScrollGuardRaf = requestAnimationFrame(tick);
    }
  }

  function isStandaloneMobileTouch() {
    if (typeof window === "undefined" || !window) return false;
    // When AntiGravity's desktop_mobile_gestures.js is active, it already manages history sentinels & scroll guard.
    if (window.__AGY_MOBILE_GESTURES_INSTALLED__) return false;
    var hasTouch = ("ontouchstart" in window) || Boolean(typeof navigator !== "undefined" && navigator && navigator.maxTouchPoints > 0);
    if (!hasTouch) return false;
    var coarse = Boolean(typeof window.matchMedia === "function" && window.matchMedia("(pointer: coarse)").matches);
    var ua = (typeof navigator !== "undefined" && navigator && navigator.userAgent) || "";
    return coarse || /iPhone|iPad|iPod|Android/i.test(ua);
  }

  function ensureStandalonePopListener() {
    if (lightboxPopBound || typeof window === "undefined" || typeof window.addEventListener !== "function") return;
    lightboxPopBound = true;
    window.addEventListener("popstate", function (ev) {
      if (lightboxPendingSelfPops > 0) {
        lightboxPendingSelfPops--;
        if (lightboxScrollGuardAnchors.length > 0 && lightboxScrollGuardUntil > Date.now()) {
          applyLightboxSavedScroll(lightboxScrollGuardAnchors);
        }
        if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        return;
      }
      if (activeLightbox && activeLightbox.historySentinelSeq) {
        activeLightbox.closedFromPop = true;
        if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        close();
      }
    }, true);
    window.addEventListener("touchstart", function (ev) {
      if (!lightboxScrollGuardUntil) return;
      var pt = ev && ev.touches && ev.touches[0];
      lightboxScrollTouchOrigin = pt ? { x: pt.clientX, y: pt.clientY } : null;
    }, { passive: true, capture: true });
    window.addEventListener("touchmove", function (ev) {
      if (!lightboxScrollGuardUntil || !lightboxScrollTouchOrigin) return;
      var pt = ev && ev.touches && ev.touches[0];
      if (pt && (Math.abs(pt.clientY - lightboxScrollTouchOrigin.y) > 10 || Math.abs(pt.clientX - lightboxScrollTouchOrigin.x) > 10)) {
        stopLightboxScrollGuard();
      }
    }, { passive: true, capture: true });
    window.addEventListener("wheel", stopLightboxScrollGuard, { passive: true, capture: true });
  }

  function getDoc() {
    return typeof document !== "undefined" && document ? document : null;
  }

  function ensureStyles() {
    var doc = getDoc();
    if (!doc || typeof doc.createElement !== "function") return;
    if (typeof doc.getElementById === "function" && doc.getElementById(STYLE_ID)) return;

    var style = doc.createElement("style");
    style.id = STYLE_ID;
    style.textContent = [
      "#mgy-media-lightbox-root {",
      "  position: fixed;",
      "  inset: 0;",
      "  z-index: 2147483000;",
      "  pointer-events: auto;",
      "  font-family: var(--agy-font-sans, -apple-system, BlinkMacSystemFont, \"SF Pro Text\", \"PingFang SC\", \"Noto Sans SC\", sans-serif);",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"modal-backdrop\"] {",
      "  position: absolute;",
      "  inset: 0;",
      "  background: rgba(15, 23, 42, 0.74);",
      "  backdrop-filter: blur(10px);",
      "  -webkit-backdrop-filter: blur(10px);",
      "  touch-action: none;",
      "  overscroll-behavior: contain;",
      "}",
      "html.dark #mgy-media-lightbox-root [data-testid=\"modal-backdrop\"],",
      "html[style*=\"color-scheme: dark\"] #mgy-media-lightbox-root [data-testid=\"modal-backdrop\"],",
      "body.dark #mgy-media-lightbox-root [data-testid=\"modal-backdrop\"],",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"modal-backdrop\"],",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"modal-backdrop\"] {",
      "  background: rgba(7, 11, 20, 0.84);",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal\"] {",
      "  position: absolute;",
      "  inset: 0;",
      "  display: flex;",
      "  flex-direction: column;",
      "  justify-content: space-between;",
      "  overflow: hidden;",
      "  outline: none;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-header\"] {",
      "  position: relative;",
      "  z-index: 20;",
      "  min-height: 56px;",
      "  padding: calc(env(safe-area-inset-top, 0px) + 12px) max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) 12px max(16px, calc(env(safe-area-inset-left, 0px) + 16px));",
      "  box-sizing: border-box;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: space-between;",
      "  gap: 12px;",
      "  width: 100%;",
      "  flex: 0 0 auto;",
      "  pointer-events: none;",
      "}",
      "#mgy-media-lightbox-root .mgy-mm-header-left,",
      "#mgy-media-lightbox-root .mgy-mm-header-actions {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  gap: 8px;",
      "  min-width: 0;",
      "  pointer-events: auto;",
      "}",
      "#mgy-media-lightbox-root .mgy-mm-title-pill,",
      "#mgy-media-lightbox-root .mgy-mm-counter-pill {",
      "  padding: 5px 12px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: var(--card, #ffffff);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  color: var(--foreground, #18181b);",
      "  font-size: 12.5px;",
      "  font-weight: 500;",
      "  line-height: 1.35;",
      "  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.14);",
      "}",
      "#mgy-media-lightbox-root .mgy-mm-title-pill {",
      "  max-width: min(60vw, 520px);",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "  white-space: nowrap;",
      "  user-select: text;",
      "}",
      "#mgy-media-lightbox-root .mgy-mm-counter-pill {",
      "  flex: 0 0 auto;",
      "  font-variant-numeric: tabular-nums;",
      "  user-select: none;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button {",
      "  width: 32px;",
      "  height: 32px;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  padding: 0;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: var(--card, #ffffff);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  color: var(--foreground, #18181b);",
      "  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.14);",
      "  cursor: pointer;",
      "  touch-action: manipulation;",
      "  transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button:hover:not(:disabled) {",
      "  background: #f4f4f5;",
      "  border-color: #d4d4d8;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-stage\"] {",
      "  position: relative;",
      "  flex: 1 1 0%;",
      "  min-height: 0;",
      "  width: 100%;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  overflow: hidden;",
      "  cursor: zoom-out;",
      "  touch-action: none;",
      "  user-select: none;",
      "  -webkit-user-select: none;",
      "}",
      "#mgy-media-lightbox-root .mgy-mm-stage-inner {",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  width: 100%;",
      "  height: 100%;",
      "  min-height: 0;",
      "  padding: 8px max(24px, calc(env(safe-area-inset-right, 0px) + 24px)) 8px max(24px, calc(env(safe-area-inset-left, 0px) + 24px));",
      "  box-sizing: border-box;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-image\"] {",
      "  max-width: min(92vw, 100%);",
      "  max-height: 100%;",
      "  width: auto;",
      "  height: auto;",
      "  object-fit: contain;",
      "  display: block;",
      "  border-radius: 6px;",
      "  box-shadow: 0 20px 56px rgba(0, 0, 0, 0.42);",
      "  transform-origin: center center;",
      "  transition: transform 120ms ease-out;",
      "  will-change: transform;",
      "  cursor: zoom-in;",
      "  touch-action: none;",
      "  user-select: none;",
      "  -webkit-user-select: none;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-image\"].is-interacting {",
      "  transition: none !important;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-next\"] {",
      "  position: absolute;",
      "  top: 50%;",
      "  transform: translateY(-50%);",
      "  z-index: 25;",
      "  width: 36px;",
      "  height: 36px;",
      "  padding: 0;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: var(--card, #ffffff);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  color: var(--foreground, #18181b);",
      "  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.18);",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  cursor: pointer;",
      "  touch-action: manipulation;",
      "  transition: background-color 140ms ease, border-color 140ms ease, opacity 140ms ease;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-previous\"] {",
      "  left: max(16px, calc(env(safe-area-inset-left, 0px) + 16px));",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-next\"] {",
      "  right: max(16px, calc(env(safe-area-inset-right, 0px) + 16px));",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-previous\"]:hover:not(:disabled),",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-next\"]:hover:not(:disabled) {",
      "  background: #f4f4f5;",
      "  border-color: #d4d4d8;",
      "}",
      "#mgy-media-lightbox-root .mgy-mm-footer {",
      "  position: relative;",
      "  z-index: 20;",
      "  min-height: 56px;",
      "  padding: 12px 16px calc(env(safe-area-inset-bottom, 0px) + 14px);",
      "  box-sizing: border-box;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  gap: 8px;",
      "  width: 100%;",
      "  flex: 0 0 auto;",
      "  pointer-events: none;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"] {",
      "  pointer-events: auto;",
      "  box-sizing: border-box;",
      "  height: 34px;",
      "  padding: 0 12px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: var(--card, #ffffff);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  color: var(--foreground, #18181b);",
      "  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  flex: 0 0 auto;",
      "  font-family: inherit;",
      "  font-size: 12px;",
      "  font-weight: 500;",
      "  line-height: 1;",
      "  white-space: nowrap;",
      "  cursor: pointer;",
      "  touch-action: manipulation;",
      "  transition: background-color 140ms ease, border-color 140ms ease, opacity 140ms ease;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"]:hover:not(:disabled) {",
      "  background: #f4f4f5;",
      "  border-color: #d4d4d8;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"]:disabled {",
      "  opacity: 0.42;",
      "  cursor: default;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] {",
      "  pointer-events: auto;",
      "  box-sizing: border-box;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  padding: 2px;",
      "  gap: 2px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: var(--card, #ffffff);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  color: var(--foreground, #18181b);",
      "  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button {",
      "  height: 28px;",
      "  border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 2px));",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  border: none;",
      "  background: transparent;",
      "  color: inherit;",
      "  font-family: inherit;",
      "  font-size: 12px;",
      "  font-weight: 600;",
      "  font-variant-numeric: tabular-nums;",
      "  cursor: pointer;",
      "  padding: 0 8px;",
      "  touch-action: manipulation;",
      "  transition: background-color 120ms ease;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button[data-testid=\"media-modal-zoom-out\"],",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button[data-testid=\"media-modal-zoom-in\"] {",
      "  width: 28px;",
      "  padding: 0;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button[data-testid=\"media-modal-zoom-reset\"] {",
      "  min-width: 54px;",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button:hover:not(:disabled) {",
      "  background: var(--secondary, rgba(24, 24, 27, 0.068));",
      "}",
      "#mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button:disabled {",
      "  opacity: 0.42;",
      "  cursor: default;",
      "}",
      "html.dark #mgy-media-lightbox-root .mgy-mm-title-pill,",
      "html.dark #mgy-media-lightbox-root .mgy-mm-counter-pill,",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button,",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-next\"],",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"],",
      "html.dark #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"],",
      "body.dark #mgy-media-lightbox-root .mgy-mm-title-pill,",
      "body.dark #mgy-media-lightbox-root .mgy-mm-counter-pill,",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button,",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-next\"],",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"],",
      "body.dark #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"],",
      "body.theme-dark #mgy-media-lightbox-root .mgy-mm-title-pill,",
      "body.theme-dark #mgy-media-lightbox-root .mgy-mm-counter-pill,",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button,",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-next\"],",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"],",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"],",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root .mgy-mm-title-pill,",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root .mgy-mm-counter-pill,",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button,",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-next\"],",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"],",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"] {",
      "  background: var(--popover, #2b3b52);",
      "  border-color: rgba(148, 179, 218, 0.38);",
      "  color: var(--popover-foreground, #edf2f7);",
      "}",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button:hover:not(:disabled),",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"]:hover:not(:disabled),",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-next\"]:hover:not(:disabled),",
      "html.dark #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"]:hover:not(:disabled),",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button:hover:not(:disabled),",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"]:hover:not(:disabled),",
      "body.dark #mgy-media-lightbox-root [data-testid=\"media-modal-next\"]:hover:not(:disabled),",
      "body.dark #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"]:hover:not(:disabled),",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button:hover:not(:disabled),",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"]:hover:not(:disabled),",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"media-modal-next\"]:hover:not(:disabled),",
      "body.theme-dark #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"]:hover:not(:disabled),",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button:hover:not(:disabled),",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"]:hover:not(:disabled),",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-next\"]:hover:not(:disabled),",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"]:hover:not(:disabled) {",
      "  background: #334560;",
      "  border-color: rgba(148, 179, 218, 0.44);",
      "}",
      "html.dark #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button:hover:not(:disabled),",
      "[data-theme=\"dark\"] #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button:hover:not(:disabled) {",
      "  background: rgba(74, 93, 128, 0.38);",
      "}",
      "@media (prefers-color-scheme: dark) {",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root [data-testid=\"modal-backdrop\"] {",
      "    background: rgba(7, 11, 20, 0.84);",
      "  }",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root .mgy-mm-title-pill,",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root .mgy-mm-counter-pill,",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button,",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root [data-testid=\"media-modal-next\"],",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"],",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"] {",
      "    background: var(--popover, #2b3b52);",
      "    border-color: rgba(148, 179, 218, 0.38);",
      "    color: var(--popover-foreground, #edf2f7);",
      "  }",
      "}",
      "@media (max-width: 640px) {",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-header\"] button {",
      "    width: 38px;",
      "    height: 38px;",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] {",
      "    padding: 3px;",
      "    gap: 3px;",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button {",
      "    height: 32px;",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"mgy-media-modal-reset-default\"] {",
      "    height: 40px;",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button[data-testid=\"media-modal-zoom-out\"],",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-zoom-controls\"] button[data-testid=\"media-modal-zoom-in\"] {",
      "    width: 32px;",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"],",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-next\"] {",
      "    top: 50%;",
      "    bottom: auto;",
      "    transform: translateY(-50%);",
      "    width: 38px;",
      "    height: 38px;",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-previous\"] {",
      "    left: max(10px, calc(env(safe-area-inset-left, 0px) + 10px));",
      "  }",
      "  #mgy-media-lightbox-root [data-testid=\"media-modal-next\"] {",
      "    right: max(10px, calc(env(safe-area-inset-right, 0px) + 10px));",
      "  }",
      "}",
    ].join("\n");

    var mountNode = doc.head || doc.documentElement || doc.body;
    if (mountNode && typeof mountNode.appendChild === "function") {
      mountNode.appendChild(style);
    }
  }

  function safeRemove(el) {
    if (!el) return;
    if (typeof el.remove === "function") {
      el.remove();
      return;
    }
    var p = el.parentNode || el.parentElement;
    if (p && typeof p.removeChild === "function") {
      p.removeChild(el);
    }
  }

  function hideTooltipIfPresent() {
    if (global.AgyTooltip && typeof global.AgyTooltip.hide === "function") {
      global.AgyTooltip.hide();
    } else if (typeof global.__mgyHideGlobalTooltip === "function") {
      global.__mgyHideGlobalTooltip();
    }
  }

  function normalizeGalleryItems(opts) {
    var list = [];
    if (Array.isArray(opts.items) && opts.items.length > 0) {
      for (var i = 0; i < opts.items.length; i++) {
        var it = opts.items[i];
        if (!it) continue;
        var itemSrc = typeof it === "string" ? it : String(it.src || "");
        if (!itemSrc) continue;
        var itemFilename = typeof it === "object" ? String(it.filename || it.originalFilePath || it.title || "").trim() : "";
        var itemTitle = typeof it === "object" ? String(it.title || it.filename || it.originalFilePath || "").trim() : "";
        list.push({
          src: itemSrc,
          title: itemTitle || itemFilename || "image",
          filename: itemFilename || itemTitle || "image",
        });
      }
    } else if (opts && typeof opts.src === "string" && opts.src) {
      var fn = String(opts.filename || opts.originalFilePath || opts.title || "").trim();
      var tt = String(opts.title || opts.filename || opts.originalFilePath || "").trim();
      list.push({
        src: opts.src,
        title: tt || fn || "image",
        filename: fn || tt || "image",
      });
    }
    return list;
  }

  function close() {
    var doc = getDoc();
    if (!activeLightbox) {
      var stray = doc && typeof doc.getElementById === "function" ? doc.getElementById(ROOT_ID) : null;
      if (stray) safeRemove(stray);
      return;
    }
    var st = activeLightbox;
    activeLightbox = null;
    hideTooltipIfPresent();

    if (doc && typeof doc.removeEventListener === "function" && st.onKeyDown) {
      doc.removeEventListener("keydown", st.onKeyDown, true);
    }
    if (st.root) {
      safeRemove(st.root);
    }
    var focusTarget = st.triggerEl;
    var isCoarseTouch =
      typeof window !== "undefined" &&
      window &&
      typeof window.matchMedia === "function" &&
      window.matchMedia("(pointer: coarse)").matches;
    if (!isCoarseTouch && focusTarget && typeof focusTarget.focus === "function") {
      try {
        focusTarget.focus({ preventScroll: true });
      } catch (_) {
        try { focusTarget.focus(); } catch (__) {}
      }
    }
    if (st.historySentinelSeq && !st.closedFromPop && typeof history !== "undefined" && history && typeof history.back === "function") {
      try {
        var curSeq = history.state && typeof history.state.__mgyLightboxSeq === "number" ? history.state.__mgyLightboxSeq : 0;
        if (curSeq === st.historySentinelSeq) {
          lightboxPendingSelfPops++;
          setTimeout(function () {
            if (lightboxPendingSelfPops > 0) lightboxPendingSelfPops--;
          }, 600);
          history.back();
        }
      } catch (_) {}
    }
    if (st.savedScroll && st.savedScroll.length > 0) {
      startLightboxScrollGuard(st.savedScroll, 620);
    }
    if (typeof st.onClose === "function") {
      try { st.onClose(); } catch (_) {}
    }
  }

  function open(options) {
    var opts = options || {};
    var items = normalizeGalleryItems(opts);
    if (items.length === 0) {
      close();
      return null;
    }
    close();

    var doc = getDoc();
    if (!doc || !doc.body || typeof doc.createElement !== "function") return null;
    ensureStyles();

    var total = items.length;
    var currentIndex = typeof opts.index === "number" && Number.isFinite(opts.index)
      ? Math.max(0, Math.min(total - 1, Math.floor(opts.index)))
      : 0;
    var triggerEl = opts.triggerEl || opts.finalFocus || null;

    var lblClose = (opts.labels && opts.labels.close) || "关闭";
    var lblDownload = (opts.labels && opts.labels.download) || "下载原图";
    var lblZoomIn = (opts.labels && opts.labels.zoomIn) || "放大";
    var lblZoomOut = (opts.labels && opts.labels.zoomOut) || "缩小";
    var lblZoomReset = (opts.labels && opts.labels.zoomReset) || "重置缩放";
    var isEnLang = doc && doc.documentElement && /^en/i.test(String(doc.documentElement.getAttribute && doc.documentElement.getAttribute("lang") || ""));
    var lblResetDefault = (opts.labels && opts.labels.resetDefault) || (isEnLang ? "Reset" : "恢复默认");
    var lblPrev = (opts.labels && opts.labels.prev) || "上一张";
    var lblNext = (opts.labels && opts.labels.next) || "下一张";

    var root = doc.createElement("div");
    root.setAttribute("id", ROOT_ID);
    root.setAttribute("data-mgy-ai-ui", "1");
    root.setAttribute("data-mgy-builtin-media-modal", "1");

    var backdrop = doc.createElement("div");
    backdrop.setAttribute("data-testid", "modal-backdrop");
    root.appendChild(backdrop);

    var modal = doc.createElement("div");
    modal.setAttribute("id", "mgy-builtin-media-modal");
    modal.setAttribute("data-testid", "media-modal");
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    modal.setAttribute("aria-label", items[currentIndex].title);
    modal.setAttribute("tabindex", "-1");
    root.appendChild(modal);

    var header = doc.createElement("div");
    header.setAttribute("data-testid", "media-modal-header");

    var headerLeft = doc.createElement("div");
    headerLeft.className = "mgy-mm-header-left";

    var titlePill = doc.createElement("div");
    titlePill.className = "mgy-mm-title-pill";
    titlePill.setAttribute("data-testid", "media-modal-filename");
    titlePill.textContent = items[currentIndex].title;
    headerLeft.appendChild(titlePill);

    var counterPill = null;
    if (total > 1) {
      counterPill = doc.createElement("div");
      counterPill.className = "mgy-mm-counter-pill";
      counterPill.setAttribute("data-testid", "media-modal-counter");
      counterPill.textContent = (currentIndex + 1) + " / " + total;
      headerLeft.appendChild(counterPill);
    }
    header.appendChild(headerLeft);

    var headerActions = doc.createElement("div");
    headerActions.className = "mgy-mm-header-actions";

    var downloadBtn = doc.createElement("button");
    downloadBtn.type = "button";
    downloadBtn.setAttribute("data-testid", "media-modal-download");
    downloadBtn.setAttribute("data-mgy-tip", lblDownload);
    downloadBtn.setAttribute("aria-label", lblDownload);
    downloadBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>';
    downloadBtn.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      hideTooltipIfPresent();
      var cur = items[currentIndex];
      try {
        var a = doc.createElement("a");
        a.setAttribute("href", cur.src);
        a.setAttribute("download", cur.filename || cur.title || "image");
        a.setAttribute("rel", "noopener");
        if (a.style) a.style.display = "none";
        doc.body.appendChild(a);
        if (typeof a.click === "function") a.click();
        safeRemove(a);
      } catch (_) {}
    });
    headerActions.appendChild(downloadBtn);

    var closeBtn = doc.createElement("button");
    closeBtn.type = "button";
    closeBtn.setAttribute("data-testid", "media-modal-close");
    closeBtn.setAttribute("data-mgy-tip", lblClose);
    closeBtn.setAttribute("aria-label", lblClose);
    closeBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
    closeBtn.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      close();
    });
    headerActions.appendChild(closeBtn);
    header.appendChild(headerActions);
    modal.appendChild(header);

    var stage = doc.createElement("div");
    stage.setAttribute("data-testid", "media-modal-stage");
    stage.setAttribute("data-mgy-zoom", "1");
    if (!stage.dataset) stage.dataset = {};
    stage.dataset.mgyZoom = "1";

    var prevBtn = null;
    var nextBtn = null;
    if (total > 1) {
      prevBtn = doc.createElement("button");
      prevBtn.type = "button";
      prevBtn.setAttribute("data-testid", "media-modal-previous");
      prevBtn.setAttribute("data-mgy-tip", lblPrev);
      prevBtn.setAttribute("aria-label", lblPrev);
      prevBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>';
      stage.appendChild(prevBtn);

      nextBtn = doc.createElement("button");
      nextBtn.type = "button";
      nextBtn.setAttribute("data-testid", "media-modal-next");
      nextBtn.setAttribute("data-mgy-tip", lblNext);
      nextBtn.setAttribute("aria-label", lblNext);
      nextBtn.innerHTML = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>';
      stage.appendChild(nextBtn);
    }

    var stageInner = doc.createElement("div");
    stageInner.className = "mgy-mm-stage-inner";

    var img = doc.createElement("img");
    img.setAttribute("data-testid", "media-modal-image");
    img.setAttribute("src", items[currentIndex].src);
    img.setAttribute("alt", items[currentIndex].title);
    img.setAttribute("draggable", "false");
    stageInner.appendChild(img);
    stage.appendChild(stageInner);
    modal.appendChild(stage);

    var footer = doc.createElement("div");
    footer.className = "mgy-mm-footer";
    footer.setAttribute("data-testid", "media-modal-footer");

    var zoomControls = doc.createElement("div");
    zoomControls.setAttribute("data-testid", "media-modal-zoom-controls");

    var zoomOutBtn = doc.createElement("button");
    zoomOutBtn.type = "button";
    zoomOutBtn.setAttribute("data-testid", "media-modal-zoom-out");
    zoomOutBtn.setAttribute("data-mgy-tip", lblZoomOut);
    zoomOutBtn.setAttribute("aria-label", lblZoomOut);
    zoomOutBtn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="5" y1="12" x2="19" y2="12"/></svg>';

    var zoomResetBtn = doc.createElement("button");
    zoomResetBtn.type = "button";
    zoomResetBtn.setAttribute("data-testid", "media-modal-zoom-reset");
    zoomResetBtn.setAttribute("data-mgy-tip", lblZoomReset);
    zoomResetBtn.setAttribute("aria-label", lblZoomReset);
    zoomResetBtn.textContent = "100%";

    var zoomInBtn = doc.createElement("button");
    zoomInBtn.type = "button";
    zoomInBtn.setAttribute("data-testid", "media-modal-zoom-in");
    zoomInBtn.setAttribute("data-mgy-tip", lblZoomIn);
    zoomInBtn.setAttribute("aria-label", lblZoomIn);
    zoomInBtn.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>';

    zoomControls.appendChild(zoomOutBtn);
    zoomControls.appendChild(zoomResetBtn);
    zoomControls.appendChild(zoomInBtn);
    footer.appendChild(zoomControls);

    var resetDefaultBtn = doc.createElement("button");
    resetDefaultBtn.type = "button";
    resetDefaultBtn.setAttribute("data-testid", "mgy-media-modal-reset-default");
    resetDefaultBtn.setAttribute("aria-label", lblResetDefault);
    resetDefaultBtn.textContent = lblResetDefault;
    resetDefaultBtn.disabled = true;
    footer.appendChild(resetDefaultBtn);

    modal.appendChild(footer);

    var zoom = 1;
    var panX = 0;
    var panY = 0;
    var drag = null;
    var pinch = null;
    var suppressBackdropCloseUntil = 0;

    function getStageRect() {
      if (typeof stage.getBoundingClientRect === "function") {
        var r = stage.getBoundingClientRect();
        if (r && r.width > 0 && r.height > 0) return r;
      }
      return {
        left: 0,
        top: 0,
        width: (global && global.innerWidth) || 1280,
        height: (global && global.innerHeight) || 800,
      };
    }

    function clampPan(z, px, py) {
      if (z <= 1) return { x: 0, y: 0 };
      var rc = getStageRect();
      var mx = Math.max(0, (rc.width * (z - 1)) / (2 * z)) + rc.width * 0.25;
      var my = Math.max(0, (rc.height * (z - 1)) / (2 * z)) + rc.height * 0.25;
      return {
        x: Math.max(-mx, Math.min(mx, px)),
        y: Math.max(-my, Math.min(my, py)),
      };
    }

    function applyTransform(interacting) {
      var zRounded = Math.round(zoom * 1000) / 1000;
      stage.setAttribute("data-mgy-zoom", String(zRounded));
      if (stage.dataset) stage.dataset.mgyZoom = String(zRounded);
      if (img.classList) {
        if (typeof img.classList.toggle === "function") {
          img.classList.toggle("is-interacting", Boolean(interacting));
        } else if (interacting && typeof img.classList.add === "function") {
          img.classList.add("is-interacting");
        } else if (!interacting && typeof img.classList.remove === "function") {
          img.classList.remove("is-interacting");
        }
      }
      var tx = zoom > 1 ? Math.round(panX * 100) / 100 : 0;
      var ty = zoom > 1 ? Math.round(panY * 100) / 100 : 0;
      if (!img.style) img.style = {};
      if (!stage.style) stage.style = {};
      img.style.transform = "scale(" + zRounded + ") translate(" + tx + "px, " + ty + "px)";
      img.style.cursor = zoom > 1 ? (interacting ? "grabbing" : "grab") : "zoom-in";
      stage.style.cursor = zoom > 1 ? (interacting ? "grabbing" : "grab") : "zoom-out";
      var pct = Math.round(zoom * 100);
      zoomResetBtn.textContent = pct + "%";
      zoomOutBtn.disabled = zoom <= MIN_ZOOM + 1e-3;
      zoomInBtn.disabled = zoom >= MAX_ZOOM - 1e-3;
      resetDefaultBtn.disabled = pct === 100;
    }

    function zoomTo(nextZoom, anchorX, anchorY) {
      var oz = zoom;
      var num = Number(nextZoom);
      if (!Number.isFinite(num)) return;
      var nz = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, num));
      if (Math.abs(nz - oz) < 1e-4) return;
      if (nz <= 1) {
        zoom = nz;
        panX = 0;
        panY = 0;
      } else {
        var rc = getStageRect();
        var cx = rc.left + rc.width / 2;
        var cy = rc.top + rc.height / 2;
        var ox = (typeof anchorX === "number" ? anchorX : cx) - cx;
        var oy = (typeof anchorY === "number" ? anchorY : cy) - cy;
        var baseX = oz > 1 ? panX : 0;
        var baseY = oz > 1 ? panY : 0;
        var clamped = clampPan(nz, baseX + ox * (1 / nz - 1 / oz), baseY + oy * (1 / nz - 1 / oz));
        zoom = nz;
        panX = clamped.x;
        panY = clamped.y;
      }
      applyTransform(false);
    }

    function resetZoom() {
      zoom = 1;
      panX = 0;
      panY = 0;
      applyTransform(false);
    }

    function goTo(nextIdx) {
      if (total <= 1) return currentIndex;
      var wrapped = ((nextIdx % total) + total) % total;
      if (wrapped === currentIndex) return currentIndex;
      currentIndex = wrapped;
      var cur = items[currentIndex];
      drag = null;
      pinch = null;
      zoom = 1;
      panX = 0;
      panY = 0;
      img.setAttribute("src", cur.src);
      img.setAttribute("alt", cur.title);
      modal.setAttribute("aria-label", cur.title);
      titlePill.textContent = cur.title;
      if (counterPill) {
        counterPill.textContent = (currentIndex + 1) + " / " + total;
      }
      applyTransform(false);
      return currentIndex;
    }

    function prev() {
      return goTo(currentIndex - 1);
    }

    function next() {
      return goTo(currentIndex + 1);
    }

    if (prevBtn) {
      prevBtn.addEventListener("click", function (ev) {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        prev();
      });
    }
    if (nextBtn) {
      nextBtn.addEventListener("click", function (ev) {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        next();
      });
    }

    zoomOutBtn.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      zoomTo(zoom / ZOOM_STEP);
    });
    zoomInBtn.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      zoomTo(zoom * ZOOM_STEP);
    });
    zoomResetBtn.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      resetZoom();
    });
    resetDefaultBtn.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      if (resetDefaultBtn.disabled) return;
      resetZoom();
    });

    img.addEventListener("dblclick", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      suppressBackdropCloseUntil = Date.now() + 260;
      if (Math.abs(zoom - 1) > 0.05) {
        resetZoom();
      } else {
        zoomTo(2, ev && ev.clientX, ev && ev.clientY);
      }
    });

    var onWheelZoom = function (ev) {
      if (!ev || ev.__mgyLightboxWheelHandled) return;
      ev.__mgyLightboxWheelHandled = true;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      var rawDy = ev.deltaMode === 1 ? ev.deltaY * 24 : (ev.deltaMode === 2 ? ev.deltaY * 240 : ev.deltaY);
      var dy = Math.max(-260, Math.min(260, Number(rawDy) || 0));
      if (!dy) return;
      var factor = (ev.ctrlKey || ev.metaKey) ? Math.exp(-dy * 0.01) : Math.exp(-dy * 0.003);
      zoomTo(zoom * factor, ev.clientX, ev.clientY);
    };
    stage.addEventListener("wheel", onWheelZoom, { passive: false });
    modal.addEventListener("wheel", onWheelZoom, { passive: false });

    img.addEventListener("pointerdown", function (ev) {
      if (zoom <= 1 || (typeof ev.button === "number" && ev.button !== 0) || pinch) return;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      try {
        if (typeof img.setPointerCapture === "function") img.setPointerCapture(ev.pointerId);
      } catch (_) {}
      drag = { id: ev.pointerId, sx: ev.clientX, sy: ev.clientY, px: panX, py: panY, moved: false };
      applyTransform(true);
    });
    img.addEventListener("pointermove", function (ev) {
      if (!drag || (drag.id !== undefined && ev.pointerId !== undefined && ev.pointerId !== drag.id)) return;
      var dx = ev.clientX - drag.sx;
      var dy = ev.clientY - drag.sy;
      if (!drag.moved && (Math.abs(dx) > 3 || Math.abs(dy) > 3)) drag.moved = true;
      if (drag.moved) {
        var clamped = clampPan(zoom, drag.px + dx / zoom, drag.py + dy / zoom);
        panX = clamped.x;
        panY = clamped.y;
        applyTransform(true);
      }
    });
    var endPointerDrag = function (ev) {
      if (!drag) return;
      if (ev && drag.id !== undefined && ev.pointerId !== undefined && ev.pointerId !== drag.id) return;
      var wasMoved = drag.moved;
      drag = null;
      if (wasMoved) suppressBackdropCloseUntil = Date.now() + 260;
      applyTransform(false);
    };
    img.addEventListener("pointerup", endPointerDrag);
    img.addEventListener("pointercancel", endPointerDrag);

    function touchMid(touches) {
      var a = touches[0];
      var b = touches[1];
      return {
        d: Math.hypot(b.clientX - a.clientX, b.clientY - a.clientY),
        mx: (a.clientX + b.clientX) / 2,
        my: (a.clientY + b.clientY) / 2,
      };
    }

    var swipe = null;

    stage.addEventListener("touchstart", function (ev) {
      if (!ev || !ev.touches) return;
      if (ev.touches.length === 1) {
        if (total > 1 && zoom <= 1.02 && !pinch) {
          var t0 = ev.touches[0];
          swipe = { sx: t0.clientX, sy: t0.clientY, lx: t0.clientX, ly: t0.clientY, t: Date.now(), moved: false };
        } else {
          swipe = null;
        }
        return;
      }
      if (ev.touches.length < 2) return;
      swipe = null;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      drag = null;
      var m = touchMid(ev.touches);
      pinch = {
        d0: Math.max(10, m.d),
        mx0: m.mx,
        my0: m.my,
        z0: zoom,
        px0: zoom > 1 ? panX : 0,
        py0: zoom > 1 ? panY : 0,
      };
      applyTransform(true);
    }, { passive: false });

    stage.addEventListener("touchmove", function (ev) {
      if (!ev || !ev.touches) return;
      if (swipe && ev.touches.length === 1 && !pinch && zoom <= 1.02) {
        var t1 = ev.touches[0];
        swipe.lx = t1.clientX;
        swipe.ly = t1.clientY;
        var sdx = t1.clientX - swipe.sx;
        var sdy = t1.clientY - swipe.sy;
        if (!swipe.moved && Math.abs(sdx) > 10 && Math.abs(sdx) > Math.abs(sdy) * 1.15) {
          swipe.moved = true;
        }
        if (swipe.moved) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (img.classList && typeof img.classList.add === "function") img.classList.add("is-interacting");
          if (!img.style) img.style = {};
          img.style.transform = "translate3d(" + (sdx * 0.65).toFixed(1) + "px, 0, 0)";
        }
        return;
      }
      if (!pinch || ev.touches.length < 2) return;
      swipe = null;
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      var m = touchMid(ev.touches);
      var rc = getStageRect();
      var cx = rc.left + rc.width / 2;
      var cy = rc.top + rc.height / 2;
      var nz = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, pinch.z0 * (m.d / pinch.d0)));
      zoom = nz;
      if (nz <= 1) {
        panX = 0;
        panY = 0;
      } else {
        var clamped = clampPan(
          nz,
          pinch.px0 + (m.mx - cx) / nz - (pinch.mx0 - cx) / pinch.z0,
          pinch.py0 + (m.my - cy) / nz - (pinch.my0 - cy) / pinch.z0
        );
        panX = clamped.x;
        panY = clamped.y;
      }
      applyTransform(true);
    }, { passive: false });

    var endPinch = function (ev) {
      if (swipe && (!ev || !ev.touches || ev.touches.length === 0)) {
        var sw = swipe;
        swipe = null;
        if (sw.moved && total > 1 && zoom <= 1.02) {
          var fdx = sw.lx - sw.sx;
          var fdy = sw.ly - sw.sy;
          var elapsed = Math.max(1, Date.now() - sw.t);
          var velocity = Math.abs(fdx) / elapsed;
          suppressBackdropCloseUntil = Date.now() + 340;
          if ((Math.abs(fdx) >= 44 || (Math.abs(fdx) >= 26 && velocity >= 0.35)) && Math.abs(fdx) > Math.abs(fdy) * 1.15) {
            if (fdx < 0) next();
            else prev();
          } else {
            applyTransform(false);
          }
        }
      }
      if (!pinch) return;
      if (!ev || !ev.touches || ev.touches.length < 2) {
        pinch = null;
        suppressBackdropCloseUntil = Date.now() + 340;
        if (zoom < 1) {
          zoom = 1;
          panX = 0;
          panY = 0;
        }
        applyTransform(false);
      }
    };
    stage.addEventListener("touchend", endPinch);
    stage.addEventListener("touchcancel", endPinch);

    var onBackdropOrStageClick = function (ev) {
      if (Date.now() < suppressBackdropCloseUntil) return;
      var t = ev && ev.target;
      var hitInteractive =
        t &&
        typeof t.closest === "function" &&
        Boolean(
          t.closest(
            '[data-testid="media-modal-image"], button, a, [data-testid="media-modal-zoom-controls"], [data-testid="mgy-media-modal-reset-default"], .mgy-mm-title-pill, .mgy-mm-counter-pill, .mgy-mm-header-left, .mgy-mm-header-actions'
          )
        );
      if (!t || (!hitInteractive && t !== img)) {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        close();
      }
    };
    backdrop.addEventListener("click", onBackdropOrStageClick);
    stage.addEventListener("click", onBackdropOrStageClick);
    modal.addEventListener("click", onBackdropOrStageClick);

    var onKeyDown = function (ev) {
      if (!ev || !activeLightbox || activeLightbox.root !== root) return;
      if (ev.key === "Escape") {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
        close();
        return;
      }
      if (!ev.ctrlKey && !ev.metaKey && !ev.altKey) {
        if (ev.key === "+" || ev.key === "=") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          zoomTo(zoom * ZOOM_STEP);
        } else if (ev.key === "-" || ev.key === "_") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          zoomTo(zoom / ZOOM_STEP);
        } else if (ev.key === "0") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          resetZoom();
        } else if (ev.key === "ArrowLeft" && total > 1) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          prev();
        } else if (ev.key === "ArrowRight" && total > 1) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          next();
        }
      }
    };

    modal.addEventListener("keydown", onKeyDown);
    if (typeof doc.addEventListener === "function") {
      doc.addEventListener("keydown", onKeyDown, true);
    }

    applyTransform(false);

    var savedScroll = [];
    try {
      if (typeof window !== "undefined" && typeof window.scrollY === "number") {
        savedScroll.push({ isWindow: true, top: window.scrollY });
      }
      var vpEl = doc.getElementById && doc.getElementById("cx-stream-viewport");
      if (vpEl && Number(vpEl.scrollHeight) > Number(vpEl.clientHeight)) {
        savedScroll.push({ el: vpEl, top: Number(vpEl.scrollTop) || 0, sh: Number(vpEl.scrollHeight) || 0 });
      }
      var agVp = doc.querySelector && doc.querySelector('[data-testid="autoscroll-viewport"]');
      if (agVp && agVp !== vpEl && Number(agVp.scrollHeight) > Number(agVp.clientHeight)) {
        savedScroll.push({ el: agVp, top: Number(agVp.scrollTop) || 0, sh: Number(agVp.scrollHeight) || 0 });
      }
    } catch (_) {}

    var historySentinelSeq = 0;
    if (isStandaloneMobileTouch() && typeof history !== "undefined" && history && typeof history.pushState === "function" && typeof location !== "undefined" && location && location.href) {
      ensureStandalonePopListener();
      try {
        var curHState = history.state && typeof history.state === "object" ? history.state : {};
        historySentinelSeq = ++lightboxHistorySeq;
        history.pushState(Object.assign({}, curHState, { __mgyLightboxSeq: historySentinelSeq }), "", location.href);
      } catch (_) {
        historySentinelSeq = 0;
      }
    }

    activeLightbox = {
      root: root,
      modal: modal,
      img: img,
      stage: stage,
      triggerEl: triggerEl,
      savedScroll: savedScroll,
      historySentinelSeq: historySentinelSeq,
      closedFromPop: false,
      onClose: opts.onClose || null,
      onKeyDown: onKeyDown,
      zoomTo: zoomTo,
      resetZoom: resetZoom,
      next: next,
      prev: prev,
      goTo: goTo,
      getState: function () {
        var cur = items[currentIndex];
        return {
          open: true,
          index: currentIndex,
          total: total,
          zoom: zoom,
          panX: panX,
          panY: panY,
          src: cur.src,
          title: cur.title,
          filename: cur.filename,
        };
      },
    };

    doc.body.appendChild(root);
    var isCoarseTouchOpen =
      typeof window !== "undefined" &&
      window &&
      typeof window.matchMedia === "function" &&
      window.matchMedia("(pointer: coarse)").matches;
    if (!isCoarseTouchOpen && typeof modal.focus === "function") {
      try {
        modal.focus({ preventScroll: true });
      } catch (_) {
        try { modal.focus(); } catch (__) {}
      }
    }

    return activeLightbox;
  }

  global.AgyLightbox = {
    ROOT_ID: ROOT_ID,
    MIN_ZOOM: MIN_ZOOM,
    MAX_ZOOM: MAX_ZOOM,
    open: open,
    close: close,
    isOpen: function () { return Boolean(activeLightbox); },
    next: function () { return activeLightbox ? activeLightbox.next() : -1; },
    prev: function () { return activeLightbox ? activeLightbox.prev() : -1; },
    goTo: function (idx) { return activeLightbox ? activeLightbox.goTo(idx) : -1; },
    zoomTo: function (z, ax, ay) { if (activeLightbox) activeLightbox.zoomTo(z, ax, ay); },
    resetZoom: function () { if (activeLightbox) activeLightbox.resetZoom(); },
    getState: function () {
      return activeLightbox
        ? activeLightbox.getState()
        : { open: false, index: -1, total: 0, zoom: 1, panX: 0, panY: 0, src: "", title: "", filename: "" };
    },
  };
})(typeof window !== "undefined" ? window : globalThis);
