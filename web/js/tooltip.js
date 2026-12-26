(function (global) {
  "use strict";

  var STYLE_ID = "mgy-global-tooltip-style";
  var TOOLTIP_ID = "mgy-global-tooltip";
  var HOVER_DELAY_MS = 110;
  var GAP_PX = 8;
  var PAD_PX = 8;

  var SKIP_TAGS = {
    IFRAME: true,
    TITLE: true,
    LINK: true,
    STYLE: true,
    SCRIPT: true,
    META: true,
    HEAD: true,
    HTML: true,
    BODY: true,
  };

  var installed = false;
  var tipTimer = null;
  var tipTarget = null;
  var tipVisible = false;
  var tipEl = null;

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
      "#mgy-global-tooltip {",
      "  position: fixed;",
      "  left: 0;",
      "  top: 0;",
      "  z-index: 100020;",
      "  max-width: min(340px, calc(100vw - 16px));",
      "  padding: 5px 11px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: var(--card, #ffffff);",
      "  color: var(--foreground, #18181b);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  box-shadow: 0 8px 24px -6px rgba(0, 0, 0, 0.14), 0 2px 6px -2px rgba(0, 0, 0, 0.06);",
      "  font-family: var(--agy-font-sans, -apple-system, BlinkMacSystemFont, \"SF Pro Text\", \"PingFang SC\", \"Noto Sans SC\", sans-serif);",
      "  font-size: 13px;",
      "  line-height: 1.4;",
      "  font-weight: 450;",
      "  white-space: pre-line;",
      "  word-break: break-word;",
      "  pointer-events: none;",
      "  opacity: 0;",
      "  transform: translate3d(var(--tx, 0px), var(--ty, 0px), 0) scale(0.96);",
      "  transition: opacity 130ms cubic-bezier(0.16, 1, 0.3, 1), transform 170ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      "#mgy-global-tooltip.is-visible {",
      "  opacity: 1;",
      "  transform: translate3d(var(--tx, 0px), var(--ty, 0px), 0) scale(1);",
      "}",
      ":root:has(> body.dark) #mgy-global-tooltip,",
      ":root:has(> body.dark-theme) #mgy-global-tooltip,",
      ":root:has(> body.theme-dark) #mgy-global-tooltip,",
      "body.dark #mgy-global-tooltip,",
      "body.dark-theme #mgy-global-tooltip,",
      "body.theme-dark #mgy-global-tooltip,",
      "html.dark #mgy-global-tooltip,",
      "html.dark-theme #mgy-global-tooltip,",
      "html.theme-dark #mgy-global-tooltip,",
      "html[style*=\"color-scheme: dark\"] #mgy-global-tooltip,",
      "html[style*=\"color-scheme:dark\"] #mgy-global-tooltip,",
      "[data-theme=\"dark\"] #mgy-global-tooltip {",
      "  background: var(--popover, #2b3b52);",
      "  color: var(--popover-foreground, #edf2f7);",
      "  border-color: rgba(148, 179, 218, 0.38);",
      "  box-shadow: 0 14px 36px -6px rgba(4, 10, 22, 0.68), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
      "}",
      "@media (prefers-color-scheme: dark) {",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) #mgy-global-tooltip {",
      "    background: var(--popover, #2b3b52);",
      "    color: var(--popover-foreground, #edf2f7);",
      "    border-color: rgba(148, 179, 218, 0.38);",
      "    box-shadow: 0 14px 36px -6px rgba(4, 10, 22, 0.68), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
      "  }",
      "}",
    ].join("\n");

    var mount = doc.head || doc.documentElement || doc.body;
    if (mount && typeof mount.appendChild === "function") {
      mount.appendChild(style);
    }
  }

  function ensureTooltipEl() {
    var doc = getDoc();
    if (!doc || typeof doc.createElement !== "function") return null;
    if (tipEl && (tipEl.isConnected !== false)) return tipEl;
    var existing = typeof doc.getElementById === "function" ? doc.getElementById(TOOLTIP_ID) : null;
    if (existing) {
      tipEl = existing;
      return tipEl;
    }
    var el = doc.createElement("div");
    el.id = TOOLTIP_ID;
    el.setAttribute("role", "tooltip");
    el.setAttribute("aria-hidden", "true");
    var host = doc.body || doc.documentElement;
    if (host && typeof host.appendChild === "function") {
      host.appendChild(el);
    }
    tipEl = el;
    return el;
  }

  function setStyleProp(styleObj, prop, val) {
    if (!styleObj) return;
    if (typeof styleObj.setProperty === "function") {
      styleObj.setProperty(prop, val);
    } else {
      styleObj[prop] = val;
    }
  }

  function normTipText(s) {
    return String(s == null ? "" : s).replace(/[ \t]+/g, " ").trim();
  }

  function hasAttr(el, name) {
    if (!el) return false;
    if (typeof el.hasAttribute === "function") return el.hasAttribute(name);
    if (typeof el.getAttribute === "function") return el.getAttribute(name) !== null;
    return Boolean(el[name]);
  }

  function getAttr(el, name) {
    if (!el) return "";
    if (typeof el.getAttribute === "function") {
      var v = el.getAttribute(name);
      if (v !== null && v !== undefined) return String(v);
    }
    if (name === "title" && typeof el.title === "string" && el.title) {
      return el.title;
    }
    return "";
  }

  function removeAttr(el, name) {
    if (!el) return;
    if (typeof el.removeAttribute === "function") {
      el.removeAttribute(name);
      return;
    }
    if (name === "title" && "title" in el) {
      try { el.title = ""; } catch (_) {}
    }
  }

  function absorbNativeTitle(el) {
    if (!el || (el.nodeType && el.nodeType !== 1)) return false;
    var tag = String(el.tagName || "").toUpperCase();
    if (SKIP_TAGS[tag]) return false;
    var hasNative = hasAttr(el, "title") || (typeof el.title === "string" && el.title.length > 0);
    if (!hasNative) return false;
    var raw = normTipText(getAttr(el, "title"));
    removeAttr(el, "title");
    if (!raw) return false;
    if (hasAttr(el, "data-mgy-tip") || hasAttr(el, "data-tooltip-id") || getAttr(el, "data-mgy-no-tip") === "1") {
      return true;
    }
    if (typeof el.setAttribute === "function") {
      el.setAttribute("data-mgy-tip", raw);
    }
    return true;
  }

  function absorbNativeTitleChain(node) {
    var cur = node && (!node.nodeType || node.nodeType === 1) ? node : (node && node.parentElement ? node.parentElement : null);
    var steps = 0;
    while (cur && steps < 12) {
      absorbNativeTitle(cur);
      cur = cur.parentElement || cur.parentNode || null;
      steps++;
    }
  }

  function scrub(root) {
    var doc = getDoc();
    var scope = root && typeof root.querySelectorAll === "function" ? root : doc;
    if (!scope || typeof scope.querySelectorAll !== "function") return;
    var list = scope.querySelectorAll("[title]");
    for (var i = 0; i < list.length; i++) {
      absorbNativeTitle(list[i]);
    }
  }

  function isElementVisuallyTruncated(el) {
    if (!el || (el.nodeType && el.nodeType !== 1)) return false;
    var checkOne = function (node) {
      if (!node || (node.nodeType && node.nodeType !== 1)) return false;
      try {
        var csFn = (global && global.getComputedStyle) || (typeof getComputedStyle === "function" ? getComputedStyle : null);
        if (!csFn) return false;
        var cs = csFn(node);
        if (!cs) return false;
        var clipX = cs.overflowX === "hidden" || cs.overflowX === "clip" || cs.textOverflow === "ellipsis";
        var clipY = cs.overflowY === "hidden" || cs.overflowY === "clip" || Boolean(cs.webkitLineClamp && cs.webkitLineClamp !== "none");
        if (clipX && node.scrollWidth > node.clientWidth + 1.5) return true;
        if (clipY && node.scrollHeight > node.clientHeight + 1.5) return true;
      } catch (_) {}
      return false;
    };
    if (checkOne(el)) return true;
    var kids = typeof el.querySelectorAll === "function" ? el.querySelectorAll(".truncate, span, div, p, a") : [];
    for (var i = 0; i < kids.length && i < 12; i++) {
      if (checkOne(kids[i])) return true;
    }
    return false;
  }

  function isRedundantTooltip(host, tipText) {
    var tipNorm = normTipText(tipText);
    if (!tipNorm || !host) return true;
    var hostText = normTipText(host.innerText || host.textContent || "");
    if (!hostText) return false;
    if (hostText === tipNorm) {
      return !isElementVisuallyTruncated(host);
    }
    return false;
  }

  function positionTooltip(el, target) {
    if (!el || !target || target.isConnected === false) return;
    var r = typeof target.getBoundingClientRect === "function"
      ? target.getBoundingClientRect()
      : { left: 100, top: 100, right: 140, bottom: 132, width: 40, height: 32 };
    if (!r || (r.width === 0 && r.height === 0)) {
      hide();
      return;
    }
    var tipRect = typeof el.getBoundingClientRect === "function"
      ? el.getBoundingClientRect()
      : { width: el.offsetWidth || 120, height: el.offsetHeight || 28 };
    var tipW = tipRect.width || el.offsetWidth || 120;
    var tipH = tipRect.height || el.offsetHeight || 28;
    var vw = (global && global.innerWidth) || 1280;
    var vh = (global && global.innerHeight) || 800;

    var ty = r.top - tipH - GAP_PX;
    var placement = "top";
    if (ty < PAD_PX) {
      ty = r.bottom + GAP_PX;
      placement = "bottom";
    }
    if (ty + tipH > vh - PAD_PX) {
      ty = Math.max(PAD_PX, vh - tipH - PAD_PX);
    }
    var tx = r.left + r.width / 2 - tipW / 2;
    tx = Math.max(PAD_PX, Math.min(Math.max(PAD_PX, vw - tipW - PAD_PX), tx));

    setStyleProp(el.style, "--tx", Math.round(tx) + "px");
    setStyleProp(el.style, "--ty", Math.round(ty) + "px");
    if (typeof el.setAttribute === "function") {
      el.setAttribute("data-placement", placement);
    }
  }

  function hide() {
    if (tipTimer !== null) {
      clearTimeout(tipTimer);
      tipTimer = null;
    }
    tipTarget = null;
    tipVisible = false;
    var doc = getDoc();
    var el = tipEl || (doc && typeof doc.getElementById === "function" ? doc.getElementById(TOOLTIP_ID) : null);
    if (el) {
      if (el.classList && typeof el.classList.remove === "function") {
        el.classList.remove("is-visible");
      }
      if (typeof el.setAttribute === "function") {
        el.setAttribute("aria-hidden", "true");
      }
    }
  }

  function findTipHost(node) {
    if (!node) return null;
    absorbNativeTitleChain(node);
    var cur = !node.nodeType || node.nodeType === 1 ? node : (node.parentElement || node.parentNode);
    if (cur && typeof cur.closest === "function") {
      var closestHost = cur.closest("[data-mgy-tip]");
      if (!closestHost) return null;
      var txt = getAttr(closestHost, "data-mgy-tip").trim();
      if (!txt || isRedundantTooltip(closestHost, txt)) return null;
      return closestHost;
    }
    var steps = 0;
    while (cur && steps < 12) {
      if (hasAttr(cur, "data-mgy-tip")) {
        var t = getAttr(cur, "data-mgy-tip").trim();
        if (t && !isRedundantTooltip(cur, t)) return cur;
        return null;
      }
      cur = cur.parentElement || cur.parentNode || null;
      steps++;
    }
    return null;
  }

  function show(target, immediate) {
    if (!target || target.isConnected === false) {
      hide();
      return;
    }
    absorbNativeTitle(target);
    var text = getAttr(target, "data-mgy-tip").trim();
    if (!text || isRedundantTooltip(target, text)) {
      hide();
      return;
    }
    if (tipTimer !== null) {
      clearTimeout(tipTimer);
      tipTimer = null;
    }
    tipTarget = target;

    var present = function () {
      if (tipTarget !== target || target.isConnected === false) return;
      var latestText = getAttr(target, "data-mgy-tip").trim();
      if (!latestText || isRedundantTooltip(target, latestText)) {
        hide();
        return;
      }
      ensureStyles();
      var el = ensureTooltipEl();
      if (!el) return;
      el.textContent = latestText;
      if (typeof el.setAttribute === "function") {
        el.setAttribute("aria-hidden", "false");
      }
      positionTooltip(el, target);
      tipVisible = true;
      var reveal = function () {
        if (tipTarget !== target || target.isConnected === false) return;
        positionTooltip(el, target);
        if (el.classList && typeof el.classList.add === "function") {
          el.classList.add("is-visible");
        }
      };
      var raf = (global && typeof global.requestAnimationFrame === "function" && global.requestAnimationFrame) || null;
      if (raf) {
        raf(reveal);
      } else {
        reveal();
      }
    };

    if (immediate || tipVisible) {
      present();
    } else {
      tipTimer = setTimeout(function () {
        tipTimer = null;
        present();
      }, HOVER_DELAY_MS);
    }
  }

  function install() {
    var doc = getDoc();
    if (installed || !doc || typeof doc.addEventListener !== "function") return;
    installed = true;
    ensureStyles();
    scrub(doc);

    doc.addEventListener("mouseover", function (ev) {
      if (!ev) return;
      absorbNativeTitleChain(ev.target);
      if (typeof global.PointerEvent === "undefined") {
        var host = findTipHost(ev.target);
        if (!host) {
          if (tipTarget) hide();
          return;
        }
        if (host === tipTarget && tipVisible) return;
        show(host, false);
      }
    }, true);

    doc.addEventListener("mouseout", function (ev) {
      if (typeof global.PointerEvent !== "undefined" || !tipTarget) return;
      var nextHost = findTipHost(ev && ev.relatedTarget);
      if (nextHost && nextHost === tipTarget) return;
      if (nextHost) show(nextHost, true);
      else hide();
    }, true);

    doc.addEventListener("pointerover", function (ev) {
      if (!ev) return;
      absorbNativeTitleChain(ev.target);
      if (ev.pointerType === "touch") {
        hide();
        return;
      }
      var host = findTipHost(ev.target);
      if (!host) {
        if (tipTarget) hide();
        return;
      }
      if (host === tipTarget && tipVisible) return;
      show(host, false);
    }, true);

    doc.addEventListener("pointerout", function (ev) {
      if (!tipTarget) return;
      var related = ev && ev.relatedTarget;
      var nextHost = findTipHost(related);
      if (nextHost && nextHost === tipTarget) return;
      if (nextHost) {
        show(nextHost, true);
      } else {
        hide();
      }
    }, true);

    doc.addEventListener("focusin", function (ev) {
      if (!ev) return;
      absorbNativeTitleChain(ev.target);
      var host = findTipHost(ev.target);
      if (!host) return;
      if (typeof host.matches === "function") {
        try {
          if (!host.matches(":focus-visible")) return;
        } catch (_) {}
      }
      show(host, false);
    }, true);

    doc.addEventListener("focusout", function () {
      hide();
    }, true);

    doc.addEventListener("pointerdown", function () {
      hide();
    }, true);

    doc.addEventListener("click", function () {
      hide();
    }, true);

    doc.addEventListener("touchstart", function () {
      hide();
    }, { capture: true, passive: true });

    if (global && typeof global.addEventListener === "function") {
      global.addEventListener("scroll", function () {
        if (tipVisible || tipTimer !== null) hide();
      }, true);
      global.addEventListener("blur", function () {
        hide();
      });
      global.addEventListener("resize", function () {
        if (tipVisible || tipTimer !== null) hide();
      }, { passive: true });
    }
  }

  var docNow = getDoc();
  if (docNow && typeof docNow.addEventListener === "function") {
    if (docNow.readyState === "loading") {
      docNow.addEventListener("DOMContentLoaded", install, { once: true });
    } else {
      install();
    }
  }

  global.__mgyHideGlobalTooltip = hide;
  global.AgyTooltip = {
    HOVER_DELAY_MS: HOVER_DELAY_MS,
    install: install,
    hide: hide,
    show: show,
    scrub: scrub,
    absorbNativeTitle: absorbNativeTitle,
    isVisible: function () { return tipVisible; },
  };
})(typeof window !== "undefined" ? window : globalThis);
