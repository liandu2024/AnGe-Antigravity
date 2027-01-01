(() => {
  "use strict";
  if (window.__MGY_DESKTOP_ENGINE_SWITCHER_LOADED__) return;
  window.__MGY_DESKTOP_ENGINE_SWITCHER_LOADED__ = true;

  const LS_ACTIVE_ENGINE = "mgy_active_engine";
  const STYLE_ID = "mgy-ag-engine-switcher-css";
  const SWITCHER_ID = "mgy-ag-engine-switcher";
  const TRIGGER_ID = "mgy-ag-engine-trigger";
  const POPOVER_ID = "mgy-ag-engine-popover";
  const DUAL_ATTR = "data-mgy-dual-engine";
  const BRAND_HIDDEN_ATTR = "data-mgy-dual-brand-hidden";
  const BRAND_TEXT_RE = /^(AnGe-Gravity|Google\s+Antigravity|Antigravity|Multigravity|multigravity|MULTIGRAVITY)(\s*\((?:SSH|WSL):[^)]*\))?$/;

  let enginesState = null;
  let popoverOpen = false;
  let bareRootChecked = false;
  let lastCxRedirectTarget = "";
  let lastCxRedirectAt = 0;
  let mountScheduled = false;

  function rememberActiveEngine(engine) {
    try {
      localStorage.setItem(LS_ACTIVE_ENGINE, engine);
    } catch (_) {}
    try {
      document.cookie =
        LS_ACTIVE_ENGINE +
        "=" +
        encodeURIComponent(engine) +
        "; Path=/; Max-Age=31536000; SameSite=Lax" +
        (location.protocol === "https:" ? "; Secure" : "");
    } catch (_) {}
  }

  function readRememberedEngine() {
    try {
      const v = String(localStorage.getItem(LS_ACTIVE_ENGINE) || "").trim().toLowerCase();
      if (v === "antigravity" || v === "chatgpt") return v;
    } catch (_) {}
    return "";
  }

  function getEntryPath() {
    return typeof window.__MGY_ENTRY_PATH__ === "string"
      ? window.__MGY_ENTRY_PATH__
      : String(location.pathname || "/");
  }

  function getEntrySearch() {
    return typeof window.__MGY_ENTRY_SEARCH__ === "string"
      ? window.__MGY_ENTRY_SEARCH__
      : String(location.search || "");
  }

  function isExplicitAntigravityEntry() {
    const ep = getEntryPath();
    const curPath = String(location.pathname || "");
    if (
      ep === "/desktop" ||
      ep === "/desktop/" ||
      ep.indexOf("/desktop/c/") === 0 ||
      ep.indexOf("/c/") === 0 ||
      curPath.indexOf("/c/") === 0
    ) {
      return true;
    }
    try {
      const q = new URLSearchParams(getEntrySearch() || String(location.search || ""));
      if (String(q.get("engine") || "").trim().toLowerCase() === "antigravity") {
        return true;
      }
      const qCid = String(q.get("cascade") || "").trim();
      if (qCid && qCid.indexOf("cx_") !== 0) {
        return true;
      }
    } catch (_) {}
    return false;
  }

  function isBareRootEntry() {
    if (getEntryPath() !== "/") return false;
    try {
      const q = new URLSearchParams(getEntrySearch() || String(location.search || ""));
      if (q.get("engine") || q.get("pair_code") || q.get("cascade")) return false;
    } catch (_) {}
    return true;
  }

  if (isExplicitAntigravityEntry()) {
    rememberActiveEngine("antigravity");
  }

  // ---- Cross-Engine Notification Deep Link (`window.__agyOpenCascade` & SW `mgy-open-cascade`) ----
  function extractSearchString(raw) {
    const s = String(raw || "").trim();
    if (!s) return "";
    if (s.charAt(0) === "?") return s.split("#")[0];
    const qIdx = s.indexOf("?");
    if (qIdx === -1) return "";
    const after = s.slice(qIdx);
    const hIdx = after.indexOf("#");
    return hIdx === -1 ? after : after.slice(0, hIdx);
  }

  function extractRoutingInfoFromSearch(rawSearch) {
    const cleanSearch = extractSearchString(rawSearch);
    const params = new URLSearchParams(cleanSearch);
    const nodeSet = new Set();
    ["node", "mgy_node", "nodeId"].forEach((k) => {
      const vals = typeof params.getAll === "function" ? params.getAll(k) : [params.get(k)];
      for (let i = 0; i < vals.length; i++) {
        const v = String(vals[i] || "").trim();
        if (v) nodeSet.add(v);
      }
    });
    const gwSet = new Set();
    ["gw", "gateway_id", "gatewayId"].forEach((k) => {
      const vals = typeof params.getAll === "function" ? params.getAll(k) : [params.get(k)];
      for (let i = 0; i < vals.length; i++) {
        const v = String(vals[i] || "").trim();
        if (v) gwSet.add(v);
      }
    });
    const conflict = nodeSet.size > 1 || gwSet.size > 1;
    const node = !conflict && nodeSet.size === 1 ? Array.from(nodeSet)[0] : "";
    const gw = !conflict && gwSet.size === 1 ? Array.from(gwSet)[0] : "";
    return { node, gw, conflict };
  }

  function getCurrentRouteParams() {
    const liveSearch =
      typeof location !== "undefined" && location && typeof location.search === "string" && location.search
        ? extractSearchString(location.search)
        : typeof location !== "undefined" && location && typeof location.href === "string"
        ? extractSearchString(location.href)
        : "";
    const liveInfo = extractRoutingInfoFromSearch(liveSearch);
    const entryInfo = extractRoutingInfoFromSearch(getEntrySearch());
    if (liveInfo.conflict || entryInfo.conflict) {
      return { node: "", gw: "", conflict: true };
    }
    const expGwRaw =
      (typeof window !== "undefined" && (window.__MGY_GATEWAY_ID__ || window.__AGY_GATEWAY_ID__)) || "";
    const expGw = typeof expGwRaw === "string" ? expGwRaw.trim() : "";
    const node = liveInfo.node || entryInfo.node;
    const gw = liveInfo.gw || entryInfo.gw || expGw;
    return { node, gw, conflict: false };
  }

  function parseOpenCascadeArgs(secondArg, thirdArg) {
    let nodeId = "";
    let gw = "";
    let eventId = "";
    let conflict = false;
    const inspectObj = (obj) => {
      if (!obj || typeof obj !== "object") return;
      const candNode = obj.nodeId != null ? obj.nodeId : (obj.node || obj.sourceNodeId);
      if ([obj.nodeId, obj.node, obj.sourceNodeId].some((v) =>
        typeof v === "string" && v.trim() && v.trim() !== String(candNode || "").trim())) conflict = true;
      if (typeof candNode === "string" && candNode.trim()) {
        const cleanNode = candNode.trim();
        if (nodeId && nodeId !== cleanNode) conflict = true;
        else if (!nodeId) nodeId = cleanNode;
      }
      const candGw = obj.gw != null ? obj.gw : obj.gatewayId;
      if (typeof candGw === "string" && candGw.trim()) {
        const cleanGw = candGw.trim();
        if (gw && gw.toLowerCase() !== cleanGw.toLowerCase()) conflict = true;
        else if (!gw) gw = cleanGw;
      }
      if (!eventId && typeof obj.eventId === "string" && obj.eventId.trim()) {
        eventId = obj.eventId.trim();
      }
      if (typeof obj.url === "string" && obj.url.trim()) {
        const uInfo = extractRoutingInfoFromSearch(obj.url);
        if (uInfo.conflict) {
          conflict = true;
        } else {
          if (nodeId && uInfo.node && uInfo.node !== nodeId) conflict = true;
          if (!nodeId && uInfo.node) nodeId = uInfo.node;
          if (uInfo.gw) {
            if (gw && gw.toLowerCase() !== uInfo.gw.toLowerCase()) conflict = true;
            else if (!gw) gw = uInfo.gw;
          }
        }
      }
    };
    if (typeof secondArg === "string") {
      nodeId = secondArg.trim();
    } else if (secondArg && typeof secondArg === "object") {
      inspectObj(secondArg);
    }
    if (typeof thirdArg === "string") {
      const cleanThirdGw = thirdArg.trim();
      if (cleanThirdGw) {
        if (gw && gw.toLowerCase() !== cleanThirdGw.toLowerCase()) conflict = true;
        else if (!gw) gw = cleanThirdGw;
      }
    } else if (thirdArg && typeof thirdArg === "object") {
      inspectObj(thirdArg);
    }
    return { nodeId: conflict ? "" : nodeId, gw: conflict ? "" : gw, eventId, conflict };
  }

  function isNotReadyOpenResult(v) {
    return (
      v == null || v === false ||
      v === "PENDING" ||
      (Boolean(v) &&
        typeof v === "object" &&
        (v.ok === false ||
          v.ready === false ||
          v.pending === true ||
          v.redirecting === true ||
          v.status === "pending" ||
          v.status === "retry"))
    );
  }

  function notifyNativeCascadeNavAck(req) {
    if (!req || !req.eventId) return;
    const eid = String(req.eventId).trim();
    if (!eid) return;
    const key =
      String(req.gw || "") +
      "|" +
      String(req.nodeId || "") +
      "|" +
      String(req.cid || "") +
      "|" +
      eid;
    const st = (window.__AGY_CASCADE_NAV_STATE__ = window.__AGY_CASCADE_NAV_STATE__ || {});
    st[key] = "done";
    window.__AGY_LAST_ACKED_CASCADE_KEY__ = key;
    try {
      if (
        window.webkit &&
        window.webkit.messageHandlers &&
        window.webkit.messageHandlers.agyNative &&
        typeof window.webkit.messageHandlers.agyNative.postMessage === "function"
      ) {
        window.webkit.messageHandlers.agyNative.postMessage({
          type: "cascadeNavAck",
          eventId: eid,
        });
      }
    } catch (_) {}
    try {
      if (window.AgyNative && typeof window.AgyNative.onCascadeNavAck === "function") {
        window.AgyNative.onCascadeNavAck(eid);
      }
    } catch (_) {}
  }

  function buildRoutingQuerySuffix(nodeId, gw) {
    const parts = [];
    if (nodeId) parts.push("node=" + encodeURIComponent(nodeId));
    if (gw) parts.push("gw=" + encodeURIComponent(gw));
    return parts.length > 0 ? "?" + parts.join("&") : "";
  }

  function redirectToCodexThread(cid, secondArg, thirdArg) {
    const clean = String(cid || "").trim();
    if (clean.indexOf("cx_") !== 0) return false;
    const rawTid = clean.slice(3).trim();
    const callArgs = parseOpenCascadeArgs(secondArg, thirdArg);
    const curRoute = getCurrentRouteParams();
    if (
      callArgs.conflict ||
      (callArgs.eventId && !callArgs.nodeId) ||
      curRoute.conflict ||
      (curRoute.gw && callArgs.gw && curRoute.gw.toLowerCase() !== callArgs.gw.toLowerCase())
    ) {
      return false;
    }
    const targetNode = callArgs.nodeId || curRoute.node;
    const targetGw = callArgs.gw || curRoute.gw;
    let target = rawTid ? "/chatgpt?thread=" + encodeURIComponent(rawTid) : "/chatgpt";
    if (targetNode) {
      target += (target.indexOf("?") === -1 ? "?" : "&") + "node=" + encodeURIComponent(targetNode);
    }
    if (targetGw) {
      target += (target.indexOf("?") === -1 ? "?" : "&") + "gw=" + encodeURIComponent(targetGw);
    }
    const now = Date.now();
    if (target === lastCxRedirectTarget && now - lastCxRedirectAt < 500) {
      return true;
    }
    lastCxRedirectTarget = target;
    lastCxRedirectAt = now;
    rememberActiveEngine("chatgpt");
    window.location.assign(target);
    return true;
  }

  let underlyingOpenCascade =
    typeof window.__agyOpenCascade === "function" ? window.__agyOpenCascade : null;
  let pendingOpenRequest = null;

  function flushPendingOpenRequest(fn) {
    if (!pendingOpenRequest || typeof fn !== "function" || fn.__mgyEngineWrapped) return;
    const req = pendingOpenRequest;
    pendingOpenRequest = null;
    try {
      const res = fn(req.cid, req.nodeId || undefined, req);
      if (isNotReadyOpenResult(res)) {
        pendingOpenRequest = req;
        return;
      }
      if (res && (typeof res === "object" || typeof res === "function") && typeof res.then === "function") {
        res.then(
          (ok) => {
            if (isNotReadyOpenResult(ok)) {
              if (!pendingOpenRequest) pendingOpenRequest = req;
              return;
            }
            notifyNativeCascadeNavAck(req);
          },
          () => {
            if (!pendingOpenRequest) pendingOpenRequest = req;
          }
        );
        return;
      }
      notifyNativeCascadeNavAck(req);
    } catch (_) {
      pendingOpenRequest = req;
    }
  }

  function wrappedOpenCascade(cid, secondArg, thirdArg) {
    const clean = String(cid == null ? "" : cid).trim();
    if (!clean) return false;
    const callArgs = parseOpenCascadeArgs(secondArg, thirdArg);
    const curRoute = getCurrentRouteParams();
    if (
      callArgs.conflict ||
      (callArgs.eventId && !callArgs.nodeId) ||
      curRoute.conflict ||
      (curRoute.gw && callArgs.gw && curRoute.gw.toLowerCase() !== callArgs.gw.toLowerCase())
    ) {
      return false;
    }
    if (clean.indexOf("cx_") === 0) {
      redirectToCodexThread(clean, secondArg, thirdArg);
      // Cross-shell redirect initiated; /chatgpt has not loaded yet so native must keep PENDING.
      return false;
    }
    const targetNode = callArgs.nodeId || curRoute.node;
    const targetGw = callArgs.gw || curRoute.gw;
    rememberActiveEngine("antigravity");
    if (typeof underlyingOpenCascade === "function" && underlyingOpenCascade !== wrappedOpenCascade) {
      pendingOpenRequest = null;
      return underlyingOpenCascade.call(this, clean, targetNode || undefined, {
        nodeId: targetNode, gw: targetGw, eventId: callArgs.eventId,
      });
    }
    pendingOpenRequest = {
      cid: clean,
      nodeId: targetNode,
      gw: targetGw,
      eventId: callArgs.eventId,
    };
    const qsSuffix = buildRoutingQuerySuffix(targetNode, targetGw);
    try {
      history.pushState(null, "", "/c/" + encodeURIComponent(clean) + qsSuffix);
      window.dispatchEvent(new PopStateEvent("popstate"));
    } catch (_) {
      let fallbackUrl = "/desktop?cascade=" + encodeURIComponent(clean);
      if (targetNode) fallbackUrl += "&node=" + encodeURIComponent(targetNode);
      if (targetGw) fallbackUrl += "&gw=" + encodeURIComponent(targetGw);
      window.location.assign(fallbackUrl);
    }
    // Underlying workbench open handler has not confirmed yet; never return truthy/ACK prematurely.
    return false;
  }
  wrappedOpenCascade.__mgyEngineWrapped = true;

  try {
    Object.defineProperty(window, "__agyOpenCascade", {
      configurable: true,
      enumerable: true,
      get() {
        return wrappedOpenCascade;
      },
      set(fn) {
        if (typeof fn === "function" && !fn.__mgyEngineWrapped) {
          underlyingOpenCascade = fn;
          flushPendingOpenRequest(fn);
        }
      },
    });
  } catch (_) {
    window.__agyOpenCascade = wrappedOpenCascade;
  }

  function consumeInitialCascadeQueryParam() {
    if (window.__MGY_INITIAL_CASCADE_CONSUMED__) return;
    let targetCid = "";
    let initNode = "";
    let initGw = "";
    try {
      const liveSearch = extractSearchString(
        (location && (location.search || location.href)) || ""
      );
      const liveInfo = extractRoutingInfoFromSearch(liveSearch);
      const entryInfo = extractRoutingInfoFromSearch(getEntrySearch());
      if (liveInfo.conflict || entryInfo.conflict) return;
      initNode = liveInfo.node || entryInfo.node;
      initGw = liveInfo.gw || entryInfo.gw;
      const liveParams = new URLSearchParams(liveSearch);
      const entryParams = new URLSearchParams(extractSearchString(getEntrySearch()));
      targetCid = String(liveParams.get("cascade") || entryParams.get("cascade") || "").trim();
      if (!targetCid) return;
      window.__MGY_INITIAL_CASCADE_CONSUMED__ = targetCid;

      if (liveParams.has("cascade")) {
        liveParams.delete("cascade");
        const nextSearch = liveParams.toString();
        const nextUrl =
          String(location.pathname || "/") +
          (nextSearch ? "?" + nextSearch : "") +
          String(location.hash || "");
        try {
          history.replaceState(history.state, "", nextUrl);
        } catch (_) {}
      }
      if (typeof window.__MGY_ENTRY_SEARCH__ === "string" && entryParams.has("cascade")) {
        entryParams.delete("cascade");
        const nextEntry = entryParams.toString();
        window.__MGY_ENTRY_SEARCH__ = nextEntry ? "?" + nextEntry : "";
      }
    } catch (_) {
      return;
    }
    wrappedOpenCascade(targetCid, { nodeId: initNode, gw: initGw });
  }

  consumeInitialCascadeQueryParam();

  try {
    if (typeof navigator !== "undefined" && "serviceWorker" in navigator && navigator.serviceWorker) {
      navigator.serviceWorker.addEventListener("message", (ev) => {
        const data = ev && ev.data;
        if (!data || data.type !== "mgy-open-cascade" || !data.cascadeId) return;
        const cid = String(data.cascadeId).trim();
        if (!cid) return;
        const msgArgs = parseOpenCascadeArgs(data);
        let opened = false;
        if (!msgArgs.conflict && (!msgArgs.eventId || msgArgs.nodeId)) {
          try {
            opened = cid.indexOf("cx_") === 0
              ? redirectToCodexThread(cid, data)
              : wrappedOpenCascade(cid, data);
          } catch (_) {}
        }
        const result = Promise.resolve(opened).then((ok) => ok === true, () => false);
        if (typeof data.__mgyReportAck === "function") {
          try { data.__mgyReportAck(result); } catch (_) {}
        }
        result.then((ok) => {
          try {
            const worker = ev.source || navigator.serviceWorker.controller;
            if (worker) worker.postMessage({
              type: "mgy-open-cascade-ack", cascadeId: cid, url: data.url || "", ok,
            });
          } catch (_) {}
        });
      });
    }
  } catch (_) {}

  // ---- Scoped Styles (Swiss Editorial Studio Light & Dark, Zero Indigo / Emoji) ----
  function detectDarkTheme() {
    const docEl = document.documentElement;
    const body = document.body;
    if (
      docEl &&
      (docEl.classList.contains("dark") ||
        docEl.classList.contains("theme-dark") ||
        docEl.getAttribute("data-theme") === "dark" ||
        (docEl.style && String(docEl.style.colorScheme || "").indexOf("dark") !== -1))
    ) {
      return true;
    }
    if (
      body &&
      (body.classList.contains("dark") ||
        body.classList.contains("theme-dark") ||
        body.classList.contains("dark-theme") ||
        body.getAttribute("data-theme") === "dark")
    ) {
      return true;
    }
    if (body && body.classList.contains("theme-light")) return false;
    try {
      return Boolean(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
    } catch (_) {
      return false;
    }
  }

  function ensureStyles() {
    if (document.getElementById(STYLE_ID)) return;
    const style = document.createElement("style");
    style.id = STYLE_ID;
    style.textContent = [
      "html[" + DUAL_ATTR + "='1'] #mgy-mobile-brand-header,",
      "html[" + DUAL_ATTR + "='1'] [" + BRAND_HIDDEN_ATTR + "='1'] {",
      "  display: none !important;",
      "}",
      "html[" + DUAL_ATTR + "='1'] .agy-inset-shell {",
      "  --static-cluster-width: 264px !important;",
      "}",
      "html[" + DUAL_ATTR + "='1'] .agy-inset-shell > .absolute.left-0.top-0,",
      "html[" + DUAL_ATTR + "='1'] .agy-inset-shell > .absolute.left-0.top-0 > div {",
      "  pointer-events: auto;",
      "  z-index: 45;",
      "}",
      "#" + SWITCHER_ID + " {",
      "  --mgy-sw-ink: #18181B;",
      "  --mgy-sw-sub: #52525B;",
      "  --mgy-sw-muted: #71717A;",
      "  --mgy-sw-hover: rgba(24, 24, 27, 0.055);",
      "  --mgy-sw-open: rgba(24, 24, 27, 0.08);",
      "  --mgy-sw-border: #E4E4E7;",
      "  --mgy-sw-accent: #0F766E;",
      "  --mgy-sw-accent-soft: rgba(15, 118, 110, 0.10);",
      "  --mgy-sw-ok: #15803D;",
      "  --mgy-sw-warn: #B45309;",
      "  --mgy-sw-warn-soft: rgba(180, 83, 9, 0.12);",
      "  position: relative;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  flex: 0 0 auto;",
      "  margin-left: 0;",
      "  margin-right: 4px;",
      "  pointer-events: auto;",
      "  -webkit-app-region: no-drag;",
      "  app-region: no-drag;",
      "}",
      "#" + SWITCHER_ID + "[data-mgy-fallback='fixed'] {",
      "  position: fixed;",
      "  left: 52px;",
      "  top: calc(env(safe-area-inset-top, 0px) + 8px);",
      "  z-index: 8200;",
      "  margin-left: 0;",
      "}",
      "#" + SWITCHER_ID + "[data-mgy-theme='dark'],",
      "html.dark #" + SWITCHER_ID + ",",
      "body.dark #" + SWITCHER_ID + ",",
      "body.theme-dark #" + SWITCHER_ID + ",",
      "html[style*='color-scheme: dark'] #" + SWITCHER_ID + " {",
      "  --mgy-sw-ink: #EDF2F7;",
      "  --mgy-sw-sub: #CBD5E1;",
      "  --mgy-sw-muted: #94A3B8;",
      "  --mgy-sw-hover: rgba(148, 179, 218, 0.12);",
      "  --mgy-sw-open: rgba(74, 93, 128, 0.38);",
      "  --mgy-sw-border: rgba(148, 179, 218, 0.28);",
      "  --mgy-sw-accent: #2DD4BF;",
      "  --mgy-sw-accent-soft: rgba(45, 212, 191, 0.16);",
      "  --mgy-sw-ok: #4ADE80;",
      "  --mgy-sw-warn: #FBBF24;",
      "  --mgy-sw-warn-soft: rgba(251, 191, 36, 0.16);",
      "}",
      "#" + TRIGGER_ID + " {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  gap: 7px;",
      "  height: 30px;",
      "  padding: 0 9px;",
      "  border: 1px solid transparent;",
      "  border-radius: var(--agy-radius-field, 10px);",
      "  background: transparent;",
      "  color: var(--mgy-sw-ink);",
      "  font-family: var(--agy-font-sans, -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif);",
      "  font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));",
      "  font-weight: 600;",
      "  line-height: 1.25;",
      "  cursor: pointer;",
      "  white-space: nowrap;",
      "  user-select: none;",
      "  -webkit-user-select: none;",
      "  touch-action: manipulation;",
      "  transition: background-color 150ms cubic-bezier(0.16, 1, 0.3, 1), border-color 150ms cubic-bezier(0.16, 1, 0.3, 1), color 150ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      "#" + TRIGGER_ID + ":hover {",
      "  background: var(--mgy-sw-hover);",
      "}",
      "#" + TRIGGER_ID + ".is-open {",
      "  background: var(--mgy-sw-open);",
      "  border-color: var(--mgy-sw-border);",
      "}",
      "#" + TRIGGER_ID + ":focus-visible {",
      "  outline: none;",
      "  border-color: var(--mgy-sw-accent);",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-name {",
      "  font-size: inherit;",
      "  line-height: inherit;",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-dot,",
      "#" + POPOVER_ID + " .mgy-ag-sw-dot {",
      "  width: 7px;",
      "  height: 7px;",
      "  border-radius: 50%;",
      "  flex: 0 0 auto;",
      "  background: var(--mgy-sw-muted);",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-dot.is-ok,",
      "#" + POPOVER_ID + " .mgy-ag-sw-dot.is-ok {",
      "  background: var(--mgy-sw-ok);",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-dot.is-warn,",
      "#" + POPOVER_ID + " .mgy-ag-sw-dot.is-warn {",
      "  background: var(--mgy-sw-warn);",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-badge {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  min-width: 19px;",
      "  height: 19px;",
      "  padding: 0 6px;",
      "  border-radius: 999px;",
      "  background: var(--mgy-sw-warn-soft);",
      "  color: var(--mgy-sw-warn);",
      "  font-size: 13px;",
      "  font-weight: 600;",
      "  font-variant-numeric: tabular-nums;",
      "  line-height: 1;",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-badge.is-hidden {",
      "  display: none;",
      "}",
      "#" + TRIGGER_ID + " .mgy-ag-sw-chevron {",
      "  flex: 0 0 auto;",
      "  color: var(--mgy-sw-muted);",
      "  transition: transform 160ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      "#" + TRIGGER_ID + ".is-open .mgy-ag-sw-chevron {",
      "  transform: rotate(180deg);",
      "}",
      "#" + POPOVER_ID + " {",
      "  --mgy-sw-pop-bg: #FFFFFF;",
      "  --mgy-sw-pop-ink: #18181B;",
      "  --mgy-sw-pop-sub: #52525B;",
      "  --mgy-sw-pop-muted: #71717A;",
      "  --mgy-sw-pop-border: #E4E4E7;",
      "  --mgy-sw-pop-hover: #F4F4F5;",
      "  --mgy-sw-pop-active: rgba(15, 118, 110, 0.08);",
      "  --mgy-sw-accent: #0F766E;",
      "  --mgy-sw-ok: #15803D;",
      "  --mgy-sw-warn: #B45309;",
      "  --mgy-sw-warn-soft: rgba(180, 83, 9, 0.12);",
      "  position: fixed;",
      "  z-index: 9400;",
      "  width: 264px;",
      "  max-width: calc(100vw - 16px);",
      "  padding: 6px;",
      "  border-radius: var(--agy-radius-card, 14px);",
      "  background: var(--mgy-sw-pop-bg);",
      "  color: var(--mgy-sw-pop-ink);",
      "  border: 1px solid var(--mgy-sw-pop-border);",
      "  box-shadow: 0 12px 32px -6px rgba(24, 24, 27, 0.14), 0 4px 10px -3px rgba(24, 24, 27, 0.06);",
      "  font-family: var(--agy-font-sans, -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif);",
      "  display: flex;",
      "  flex-direction: column;",
      "  gap: 4px;",
      "  box-sizing: border-box;",
      "}",
      "#" + POPOVER_ID + "[data-mgy-theme='dark'],",
      "html.dark #" + POPOVER_ID + ",",
      "body.dark #" + POPOVER_ID + ",",
      "body.theme-dark #" + POPOVER_ID + ",",
      "html[style*='color-scheme: dark'] #" + POPOVER_ID + " {",
      "  --mgy-sw-pop-bg: #2B3B52;",
      "  --mgy-sw-pop-ink: #EDF2F7;",
      "  --mgy-sw-pop-sub: #CBD5E1;",
      "  --mgy-sw-pop-muted: #94A3B8;",
      "  --mgy-sw-pop-border: rgba(148, 179, 218, 0.36);",
      "  --mgy-sw-pop-hover: rgba(148, 179, 218, 0.12);",
      "  --mgy-sw-pop-active: rgba(45, 212, 191, 0.14);",
      "  --mgy-sw-accent: #2DD4BF;",
      "  --mgy-sw-ok: #4ADE80;",
      "  --mgy-sw-warn: #FBBF24;",
      "  --mgy-sw-warn-soft: rgba(251, 191, 36, 0.18);",
      "  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22);",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  width: 100%;",
      "  border: none;",
      "  margin: 0;",
      "  padding: 9px 10px;",
      "  border-radius: var(--agy-radius-field, 10px);",
      "  background: transparent;",
      "  color: inherit;",
      "  font-family: inherit;",
      "  text-align: left;",
      "  cursor: pointer;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: space-between;",
      "  gap: 10px;",
      "  box-sizing: border-box;",
      "  transition: background-color 140ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item:hover,",
      "#" + POPOVER_ID + " .mgy-ag-sw-item:focus-visible {",
      "  outline: none;",
      "  background: var(--mgy-sw-pop-hover);",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item.is-active {",
      "  background: var(--mgy-sw-pop-active);",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item-main {",
      "  display: flex;",
      "  align-items: center;",
      "  gap: 9px;",
      "  min-width: 0;",
      "  flex: 1 1 auto;",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item-copy {",
      "  display: flex;",
      "  flex-direction: column;",
      "  gap: 2px;",
      "  min-width: 0;",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item-title {",
      "  font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));",
      "  font-weight: 600;",
      "  line-height: 1.25;",
      "  color: var(--mgy-sw-pop-ink);",
      "  white-space: nowrap;",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-item-sub {",
      "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));",
      "  font-weight: 400;",
      "  line-height: 1.25;",
      "  color: var(--mgy-sw-pop-muted);",
      "  white-space: nowrap;",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-check {",
      "  color: var(--mgy-sw-accent);",
      "  flex: 0 0 auto;",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-pill {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  padding: 2px 8px;",
      "  border-radius: 999px;",
      "  background: var(--mgy-sw-warn-soft);",
      "  color: var(--mgy-sw-warn);",
      "  font-size: 13px;",
      "  font-weight: 600;",
      "  font-variant-numeric: tabular-nums;",
      "  white-space: nowrap;",
      "  flex: 0 0 auto;",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-divider {",
      "  height: 1px;",
      "  margin: 2px 4px;",
      "  background: var(--mgy-sw-pop-border);",
      "}",
      "#" + POPOVER_ID + " .mgy-ag-sw-gear {",
      "  width: 15px;",
      "  height: 15px;",
      "  color: var(--mgy-sw-pop-sub);",
      "  flex: 0 0 auto;",
      "}",
      "#mgy-gw-settings-modal {",
      "  position: fixed;",
      "  inset: 0;",
      "  z-index: 9850;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  padding: 16px;",
      "  background: rgba(4, 10, 22, 0.54);",
      "  backdrop-filter: blur(4px);",
      "  -webkit-backdrop-filter: blur(4px);",
      "  box-sizing: border-box;",
      "}",
      "#mgy-gw-settings-modal.is-hidden {",
      "  display: none !important;",
      "}",
      "#mgy-gw-settings-modal .mgy-gw-settings-card {",
      "  width: min(1120px, 94vw);",
      "  height: min(860px, 90vh);",
      "  border-radius: var(--agy-radius-panel, 21px);",
      "  background: #FFFFFF;",
      "  border: 1px solid #E4E4E7;",
      "  box-shadow: 0 28px 72px rgba(4, 10, 22, 0.34);",
      "  overflow: hidden;",
      "  display: flex;",
      "  flex-direction: column;",
      "}",
      "#mgy-gw-settings-modal[data-mgy-theme='dark'] .mgy-gw-settings-card,",
      "html.dark #mgy-gw-settings-modal .mgy-gw-settings-card,",
      "body.dark #mgy-gw-settings-modal .mgy-gw-settings-card,",
      "body.theme-dark #mgy-gw-settings-modal .mgy-gw-settings-card {",
      "  background: #1E293B;",
      "  border-color: rgba(148, 179, 218, 0.28);",
      "  box-shadow: 0 28px 80px rgba(4, 10, 22, 0.76);",
      "}",
      "#mgy-gw-settings-iframe {",
      "  width: 100%;",
      "  height: 100%;",
      "  border: none;",
      "  display: block;",
      "  background: transparent;",
      "}",
      "@media (max-width: 839px) {",
      "  #mgy-gw-settings-modal { padding: 0; align-items: flex-end; justify-content: center; }",
      "  #mgy-gw-settings-modal .mgy-gw-settings-card {",
      "    width: 100%;",
      "    height: min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px));",
      "    max-width: 100%;",
      "    max-height: min(95dvh, calc(100dvh - max(20px, env(safe-area-inset-top, 0px)) - 4px));",
      "    border-radius: var(--agy-radius-panel, 21px) var(--agy-radius-panel, 21px) 0 0;",
      "    border: 1px solid rgba(148, 179, 218, 0.34);",
      "    border-bottom: none;",
      "    padding-top: 0;",
      "    padding-bottom: max(0px, env(safe-area-inset-bottom, 0px));",
      "    box-sizing: border-box;",
      "    background: #FAFAFA;",
      "  }",
      "  #mgy-gw-settings-modal[data-mgy-theme='dark'] .mgy-gw-settings-card,",
      "  html.dark #mgy-gw-settings-modal .mgy-gw-settings-card,",
      "  body.dark #mgy-gw-settings-modal .mgy-gw-settings-card,",
      "  body.theme-dark #mgy-gw-settings-modal .mgy-gw-settings-card {",
      "    background: #131C2E;",
      "  }",
      "}",
      "@media (max-width: 839px) and (prefers-color-scheme: dark) {",
      "  html:not([data-theme='light']) #mgy-gw-settings-modal:not([data-mgy-theme='light']) .mgy-gw-settings-card {",
      "    background: #131C2E;",
      "  }",
      "}",
    ].join("\n");
    const styleHost = document.head || document.body || document.documentElement;
    if (styleHost && typeof styleHost.appendChild === "function") {
      styleHost.appendChild(style);
    }
  }

  function isChatGPTEnabled(eng) {
    const authMe = window.__MGY_AUTH_ME__;
    if (authMe && authMe.effective_platforms && authMe.effective_platforms.chatgpt === false) {
      return false;
    }
    if (!eng || typeof eng !== "object") return false;
    if (eng.chatgpt && typeof eng.chatgpt.enabled === "boolean") {
      return eng.chatgpt.enabled;
    }
    if (Array.isArray(eng.enabledEngines)) {
      return eng.enabledEngines.indexOf("chatgpt") !== -1;
    }
    return false;
  }

  function defaultGatewaySectionForUser() {
    const authMe = window.__MGY_AUTH_ME__;
    if (authMe && authMe.user && authMe.user.role !== "admin") {
      return "security";
    }
    return "engines";
  }

  function detectEnglishUI() {
    const rawLang = String(
      window.__MGY_DESKTOP_LANG__ ||
        (document.documentElement && document.documentElement.getAttribute("lang")) ||
        ""
    ).toLowerCase();
    return rawLang.indexOf("en") === 0;
  }

  function openGatewaySettingsModal(opts) {
    closePopover();
    const section = opts && typeof opts.section === "string" && opts.section ? opts.section : defaultGatewaySectionForUser();
    if (typeof window.__mgyOpenSettingsCenter === "function") {
      window.__mgyOpenSettingsCenter({ topTab: "gateway", subTab: section });
      return;
    }
    window.location.assign("/admin" + (section && section !== "engines" ? "#" + section : ""));
  }

  function closeGatewaySettingsModal() {
    if (typeof window.__mgyCloseUnifiedSettings === "function") {
      window.__mgyCloseUnifiedSettings();
    }
  }

  window.__mgyOpenGatewaySettings = openGatewaySettingsModal;
  window.__mgyCloseGatewaySettings = closeGatewaySettingsModal;

  function applyHotRadiusToDocument(rawRadius) {
    const n = Number(rawRadius);
    if (!Number.isFinite(n)) return;
    const r = Math.max(0, Math.min(32, Math.round(n)));
    const root = document.documentElement;
    if (root && root.style && typeof root.style.setProperty === "function") {
      if (r === 0) {
        root.style.setProperty("--agy-radius-base", "0px");
        root.style.setProperty("--agy-radius-field", "0px");
        root.style.setProperty("--agy-radius-card", "0px");
        root.style.setProperty("--agy-radius-panel", "0px");
        root.style.setProperty("--agy-radius-micro", "0px");
        root.style.setProperty("--agy-radius-shell", "0px");
      } else {
        const micro = Math.min(8, Math.max(4, Math.round(r * 0.45)));
        const panel = r + 3;
        const shell = Math.min(42, panel + Math.min(9, Math.max(4, Math.round(r * 0.45))));
        root.style.setProperty("--agy-radius-base", r + "px");
        root.style.setProperty("--agy-radius-field", r + "px");
        root.style.setProperty("--agy-radius-card", r + 1 + "px");
        root.style.setProperty("--agy-radius-panel", panel + "px");
        root.style.setProperty("--agy-radius-micro", micro + "px");
        root.style.setProperty("--agy-radius-shell", shell + "px");
      }
    }
  }

  function applyHotThemeToDocument(rawMode) {
    const s = String(rawMode || "system").trim().toLowerCase();
    const mode = s === "dark" || s === "nord" ? "dark" : s === "light" ? "light" : "system";
    let sysDark = false;
    try {
      sysDark = Boolean(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
    } catch (_) {}
    const resolved = mode === "system" ? (sysDark ? "dark" : "light") : mode;
    try {
      localStorage.setItem("mgy_ui_theme_v1", mode);
      localStorage.setItem("mgy_ui_theme_explicit_v1", "1");
      localStorage.setItem("mgy_ag_live_theme_v1", resolved);
      localStorage.setItem("antigravity_theme", resolved);
    } catch (_) {}
    const root = document.documentElement;
    if (root) {
      if (root.setAttribute) {
        root.setAttribute("data-theme", resolved);
        root.setAttribute("data-theme-mode", mode);
      }
      if (root.classList) {
        if (resolved === "dark") root.classList.add("dark");
        else root.classList.remove("dark");
      }
      if (root.style && typeof root.style.setProperty === "function") {
        root.style.setProperty("color-scheme", resolved);
      }
    }
    if (document.body && document.body.classList) {
      if (document.body.classList.contains("theme-dark") || document.body.classList.contains("theme-light")) {
        document.body.classList.remove(resolved === "dark" ? "theme-light" : "theme-dark");
        document.body.classList.add(resolved === "dark" ? "theme-dark" : "theme-light");
      }
    }
    const sw = document.getElementById(SWITCHER_ID);
    if (sw) sw.setAttribute("data-mgy-theme", resolved);
    const gwModal = document.getElementById("mgy-gw-settings-modal");
    if (gwModal) gwModal.setAttribute("data-mgy-theme", resolved);
    try {
      const tcColor = resolved === "dark" ? "#131c2e" : "#fafafa";
      const tcMetas = document.querySelectorAll ? document.querySelectorAll('meta[name="theme-color"]') : [];
      for (let i = 0; i < tcMetas.length; i++) {
        const tm = tcMetas[i];
        const mediaAttr = String((tm.getAttribute && tm.getAttribute("media")) || "").toLowerCase();
        if (mode === "system" && mediaAttr.indexOf("prefers-color-scheme") >= 0) {
          tm.setAttribute("content", mediaAttr.indexOf("dark") >= 0 ? "#131c2e" : "#fafafa");
        } else if (tm.setAttribute) {
          tm.setAttribute("content", tcColor);
        }
      }
    } catch (_) {}
  }

  let lastSyncedHostLiveTheme = "";
  function syncHostLiveThemeToStorage() {
    try {
      const body = document.body;
      const root = document.documentElement;
      let explicitLive = "";
      if (body && body.classList) {
        if (body.classList.contains("theme-dark") || body.classList.contains("dark") || body.classList.contains("dark-theme")) {
          explicitLive = "dark";
        } else if (body.classList.contains("theme-light")) {
          explicitLive = "light";
        }
      }
      if (!explicitLive && root && root.classList) {
        if (root.classList.contains("dark") || root.classList.contains("theme-dark")) {
          explicitLive = "dark";
        } else if (root.classList.contains("theme-light")) {
          explicitLive = "light";
        }
      }
      if (!explicitLive) return;
      let sysDark = false;
      try {
        sysDark = Boolean(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
      } catch (_) {}
      const sysResolved = sysDark ? "dark" : "light";
      const alignedMode = explicitLive === sysResolved ? "system" : explicitLive;
      try {
        localStorage.setItem("mgy_ag_live_theme_v1", explicitLive);
        localStorage.setItem("antigravity_theme", explicitLive);
        if (localStorage.getItem("mgy_ui_theme_explicit_v1") !== "1") {
          localStorage.setItem("mgy_ui_theme_v1", alignedMode);
        }
      } catch (_) {}
      if (explicitLive !== lastSyncedHostLiveTheme) {
        lastSyncedHostLiveTheme = explicitLive;
        const sw = document.getElementById(SWITCHER_ID);
        if (sw) sw.setAttribute("data-mgy-theme", explicitLive);
        const gwModal = document.getElementById("mgy-gw-settings-modal");
        if (gwModal) gwModal.setAttribute("data-mgy-theme", explicitLive);
        const tcColor = explicitLive === "dark" ? "#131c2e" : "#fafafa";
        const tcMetas = document.querySelectorAll ? document.querySelectorAll('meta[name="theme-color"]') : [];
        for (let i = 0; i < tcMetas.length; i++) {
          const tm = tcMetas[i];
          const mediaAttr = String((tm.getAttribute && tm.getAttribute("media")) || "").toLowerCase();
          if (alignedMode === "system" && mediaAttr.indexOf("prefers-color-scheme") >= 0) {
            tm.setAttribute("content", mediaAttr.indexOf("dark") >= 0 ? "#131c2e" : "#fafafa");
          } else if (tm.setAttribute) {
            tm.setAttribute("content", tcColor);
          }
        }
      }
    } catch (_) {}
  }

  function formatCodexSubtitle(cx) {
    if (!cx || !cx.healthy) return "离线";
    if (cx.takeoverState === "attached") return "桌面已实时接管";
    if (cx.takeoverState === "unattached_stdio") return "待切换接管";
    return "后台守护已就绪";
  }

  function closePopover() {
    popoverOpen = false;
    const trig = document.getElementById(TRIGGER_ID);
    if (trig) {
      trig.classList.remove("is-open");
      trig.setAttribute("aria-expanded", "false");
    }
    const pop = document.getElementById(POPOVER_ID);
    if (pop && pop.parentNode) {
      pop.parentNode.removeChild(pop);
    }
  }

  function unmountSwitcher() {
    closePopover();
    if (document.documentElement) {
      document.documentElement.removeAttribute(DUAL_ATTR);
    }
    const shell = document.querySelector ? document.querySelector(".agy-inset-shell") : null;
    if (shell && shell.style && typeof shell.style.removeProperty === "function") {
      shell.style.removeProperty("--static-cluster-width");
    }
    const hiddenNodes = document.querySelectorAll
      ? document.querySelectorAll("[" + BRAND_HIDDEN_ATTR + "='1']")
      : [];
    for (let i = 0; i < hiddenNodes.length; i++) {
      hiddenNodes[i].removeAttribute(BRAND_HIDDEN_ATTR);
    }
    const sw = document.getElementById(SWITCHER_ID);
    if (sw && sw.parentNode) {
      sw.parentNode.removeChild(sw);
    }
  }

  function hideBrandSiblingsInCluster(clusterEl) {
    if (!clusterEl || !clusterEl.children) return;
    for (let i = 0; i < clusterEl.children.length; i++) {
      const ch = clusterEl.children[i];
      if (!ch || ch.id === SWITCHER_ID) continue;
      const tag = String(ch.tagName || "").toUpperCase();
      if (tag === "BUTTON" || tag === "A" || tag === "INPUT") continue;
      if (ch.querySelector && ch.querySelector("button, a, input")) continue;
      const txt = String(ch.textContent || "").trim();
      if (txt && BRAND_TEXT_RE.test(txt)) {
        ch.setAttribute(BRAND_HIDDEN_ATTR, "1");
      }
    }
  }

  function isMobileDetailScreen() {
    if (typeof document.querySelector !== "function") return false;
    const mobileBar = document.querySelector('[data-testid="mobile-title-bar"]');
    const mobileLayout = document.querySelector('[data-testid="mobile-layout"]');
    if (!mobileBar && !mobileLayout) return false;

    if (mobileBar && mobileBar.getAttribute && mobileBar.getAttribute("data-mobile-titlebar-nested") === "true") {
      return true;
    }
    if (
      mobileBar &&
      mobileBar.querySelector &&
      mobileBar.querySelector(
        '[data-testid="mobile-back-to-home"], [data-testid="titlebar-custom-back-button"], [data-testid="mobile-back-stack-back"], [data-testid="mobile-plugin-view-title"], [data-testid="breadcrumb-segment"], button[aria-label*="Back"], button[aria-label*="返回"], button[aria-label*="Go Back"]'
      )
    ) {
      return true;
    }
    if (document.querySelector('[data-testid="conversation-view"]')) {
      return true;
    }
    const loc = (typeof location !== "undefined" && location) || (window && window.location) || null;
    const pathname = String((loc && loc.pathname) || "");
    if (/\/c\/[^/]+/.test(pathname)) {
      return true;
    }
    const rawSearch = String((loc && loc.search) || "");
    if (rawSearch) {
      try {
        const sp = new URLSearchParams(rawSearch.charAt(0) === "?" ? rawSearch.slice(1) : rawSearch);
        const cascade = sp.get("cascade");
        if (cascade && String(cascade).trim() !== "") return true;
      } catch (_) {}
    }
    return false;
  }

  function findBestMountTarget() {
    if (isMobileDetailScreen()) {
      return { suppressed: true };
    }

    // 1. Mobile Title Bar (`[data-testid="mobile-title-bar"]`)
    const mobileBar = document.querySelector('[data-testid="mobile-title-bar"]');
    if (mobileBar) {
      const leftSlot = mobileBar.firstElementChild || mobileBar;
      hideBrandSiblingsInCluster(leftSlot);
      return {
        parent: leftSlot,
        before: leftSlot.firstChild || null,
        placeFirst: true,
        fallbackFixed: false,
      };
    }

    // 2. Desktop Inset Shell Top-Left Static Cluster (`.agy-inset-shell > .absolute.left-0.top-0 > div`)
    const shell = document.querySelector(".agy-inset-shell");
    if (shell && shell.children) {
      for (let i = 0; i < shell.children.length; i++) {
        const ch = shell.children[i];
        if (
          ch &&
          ch.classList &&
          ch.classList.contains("left-0") &&
          ch.classList.contains("top-0")
        ) {
          const inner = ch.firstElementChild || ch;
          hideBrandSiblingsInCluster(inner);
          return {
            parent: inner,
            before: inner.firstChild || null,
            placeFirst: true,
            fallbackFixed: false,
            insetShell: shell,
            clusterInner: inner,
          };
        }
      }
    }

    // 3. Generic `<header>` container if present
    const hdr = document.querySelector("header");
    if (hdr) {
      const slot = hdr.firstElementChild || hdr;
      hideBrandSiblingsInCluster(slot);
      return {
        parent: slot,
        before: slot.firstChild || null,
        placeFirst: true,
        fallbackFixed: false,
      };
    }

    // 4. Safe non-overlapping fixed top-left fallback (offset right of 44px sidebar hamburger button)
    const body = document.body || document.documentElement;
    if (!body) return null;
    return {
      parent: body,
      before: null,
      fallbackFixed: true,
    };
  }

  function positionPopover(trig, pop) {
    if (!trig || !pop || typeof trig.getBoundingClientRect !== "function") return;
    const rect = trig.getBoundingClientRect();
    const vw = window.innerWidth || 1024;
    let left = Math.max(8, rect.left);
    if (left + 264 > vw - 8) {
      left = Math.max(8, vw - 264 - 8);
    }
    const top = Math.max(8, rect.bottom + 6);
    pop.style.left = Math.round(left) + "px";
    pop.style.top = Math.round(top) + "px";
  }

  function renderPopoverContents(pop) {
    if (!pop) return;
    const eng = enginesState || {};
    const ag = eng.antigravity || {};
    const cx = eng.chatgpt || {};
    const cxEnabled = isChatGPTEnabled(eng);
    const cxPending = cxEnabled ? Math.max(0, Number(cx.pendingApprovals || 0)) : 0;
    const agDotCls = ag.healthy !== false ? "mgy-ag-sw-dot is-ok" : "mgy-ag-sw-dot";
    let cxDotCls = "mgy-ag-sw-dot";
    if (cxPending > 0 || (cx.healthy && cx.takeoverState === "unattached_stdio")) {
      cxDotCls = "mgy-ag-sw-dot is-warn";
    } else if (cx.healthy) {
      cxDotCls = "mgy-ag-sw-dot is-ok";
    }
    const isEn = detectEnglishUI();

    pop.textContent = "";

    // Option 1: Antigravity (active)
    const agBtn = document.createElement("button");
    agBtn.type = "button";
    agBtn.className = "mgy-ag-sw-item is-active";
    agBtn.setAttribute("role", "menuitemradio");
    agBtn.setAttribute("aria-checked", "true");
    agBtn.innerHTML =
      '<span class="mgy-ag-sw-item-main">' +
      '<span class="' +
      agDotCls +
      '"></span>' +
      '<span class="mgy-ag-sw-item-copy">' +
      '<span class="mgy-ag-sw-item-title">Antigravity</span>' +
      '<span class="mgy-ag-sw-item-sub">' +
      (ag.healthy !== false
        ? isEn
          ? "Active · Running"
          : "当前平台 · 运行中"
        : isEn
        ? "Active · Connecting"
        : "当前平台 · 连接中") +
      "</span>" +
      "</span>" +
      "</span>" +
      '<svg class="mgy-ag-sw-check" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>';
    agBtn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      rememberActiveEngine("antigravity");
      closePopover();
    });
    pop.appendChild(agBtn);

    // Option 2: ChatGPT · Codex (shown only when ChatGPT engine is enabled)
    if (cxEnabled) {
      const cxBtn = document.createElement("button");
      cxBtn.type = "button";
      cxBtn.id = "mgy-ag-switch-to-chatgpt";
      cxBtn.className = "mgy-ag-sw-item";
      cxBtn.setAttribute("role", "menuitemradio");
      cxBtn.setAttribute("aria-checked", "false");

      const cxMain = document.createElement("span");
      cxMain.className = "mgy-ag-sw-item-main";
      const cxDot = document.createElement("span");
      cxDot.className = cxDotCls;
      const cxCopy = document.createElement("span");
      cxCopy.className = "mgy-ag-sw-item-copy";
      const cxTitle = document.createElement("span");
      cxTitle.className = "mgy-ag-sw-item-title";
      cxTitle.textContent = "ChatGPT · Codex";
      const cxSub = document.createElement("span");
      cxSub.className = "mgy-ag-sw-item-sub";
      cxSub.textContent = formatCodexSubtitle(cx);
      cxCopy.appendChild(cxTitle);
      cxCopy.appendChild(cxSub);
      cxMain.appendChild(cxDot);
      cxMain.appendChild(cxCopy);
      cxBtn.appendChild(cxMain);

      if (cxPending > 0) {
        const pill = document.createElement("span");
        pill.className = "mgy-ag-sw-pill";
        pill.textContent = cxPending + (isEn ? " pending" : " 待审批");
        cxBtn.appendChild(pill);
      }

      cxBtn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        closePopover();
        rememberActiveEngine("chatgpt");
        window.location.assign("/chatgpt");
      });
      pop.appendChild(cxBtn);
    }

    // Popover strictly handles platform switching; all gateway settings are unified under bottom-left Settings.
  }

  function openPopover(trig) {
    closePopover();
    ensureStyles();
    const dark = detectDarkTheme();
    const pop = document.createElement("div");
    pop.id = POPOVER_ID;
    pop.setAttribute("data-no-i18n", "1");
    pop.setAttribute("data-agy-powertools-root", "1");
    pop.setAttribute("role", "menu");
    pop.setAttribute("aria-label", detectEnglishUI() ? "Switch Platform" : "切换智能体平台");
    pop.setAttribute("data-mgy-theme", dark ? "dark" : "light");
    pop.addEventListener("pointerdown", (e) => e.stopPropagation());
    renderPopoverContents(pop);
    (document.body || document.documentElement).appendChild(pop);
    popoverOpen = true;
    trig.classList.add("is-open");
    trig.setAttribute("aria-expanded", "true");
    positionPopover(trig, pop);
  }

  function mountOrUpdateSwitcher() {
    if (!document || typeof document.querySelector !== "function") return;
    if (!isChatGPTEnabled(enginesState)) {
      unmountSwitcher();
      return;
    }
    ensureStyles();
    if (document.documentElement && document.documentElement.getAttribute(DUAL_ATTR) !== "1") {
      document.documentElement.setAttribute(DUAL_ATTR, "1");
    }

    const target = findBestMountTarget();
    if (target && target.suppressed) {
      closePopover();
      const existing = document.getElementById(SWITCHER_ID);
      if (existing && existing.parentNode) {
        existing.parentNode.removeChild(existing);
      }
      return;
    }
    if (!target || !target.parent) return;

    let sw = document.getElementById(SWITCHER_ID);
    if (!sw) {
      sw = document.createElement("div");
      sw.id = SWITCHER_ID;
      sw.setAttribute("data-no-i18n", "1");
      sw.setAttribute("data-agy-powertools-root", "1");
      sw.innerHTML =
        '<button type="button" id="' +
        TRIGGER_ID +
        '" aria-haspopup="menu" aria-expanded="false" data-mgy-tip="切换智能体平台">' +
        '<span class="mgy-ag-sw-dot is-ok"></span>' +
        '<span class="mgy-ag-sw-name">Antigravity</span>' +
        '<span class="mgy-ag-sw-badge is-hidden">0</span>' +
        '<svg class="mgy-ag-sw-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"/></svg>' +
        "</button>";
      const trig = typeof sw.querySelector === "function" ? sw.querySelector("#" + TRIGGER_ID) : null;
      if (!trig || typeof trig.addEventListener !== "function") return;
      trig.addEventListener("pointerdown", (e) => e.stopPropagation());
      trig.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        if (popoverOpen) closePopover();
        else openPopover(trig);
      });
    }

    if (target.fallbackFixed) {
      sw.setAttribute("data-mgy-fallback", "fixed");
    } else if (typeof sw.removeAttribute === "function") {
      sw.removeAttribute("data-mgy-fallback");
    }
    sw.setAttribute("data-mgy-theme", detectDarkTheme() ? "dark" : "light");

    if (sw.parentElement !== target.parent || (target.placeFirst && target.parent.firstElementChild !== sw)) {
      const refNode =
        target.before && target.before.parentNode === target.parent && target.before !== sw
          ? target.before
          : target.placeFirst
          ? target.parent.firstChild
          : null;
      if (refNode && refNode.parentNode === target.parent && typeof target.parent.insertBefore === "function") {
        if (refNode !== sw) target.parent.insertBefore(sw, refNode);
      } else if (typeof target.parent.appendChild === "function") {
        target.parent.appendChild(sw);
      }
    }

    if (
      target.insetShell &&
      target.clusterInner &&
      typeof target.clusterInner.getBoundingClientRect === "function" &&
      target.insetShell.style &&
      typeof target.insetShell.style.setProperty === "function"
    ) {
      const rect = target.clusterInner.getBoundingClientRect();
      if (rect && rect.width > 200) {
        target.insetShell.style.setProperty(
          "--static-cluster-width",
          Math.max(264, Math.ceil(rect.width) + 8) + "px",
          "important"
        );
      }
    }

    const ag = (enginesState && enginesState.antigravity) || {};
    const cx = (enginesState && enginesState.chatgpt) || {};
    const cxEnabled = isChatGPTEnabled(enginesState);
    const cxPending = cxEnabled ? Math.max(0, Number(cx.pendingApprovals || 0)) : 0;

    const nameEl = sw.querySelector(".mgy-ag-sw-name");
    if (nameEl && nameEl.textContent !== "Antigravity") {
      nameEl.textContent = "Antigravity";
    }
    const dotEl = sw.querySelector(".mgy-ag-sw-dot");
    if (dotEl) {
      dotEl.className = ag.healthy !== false ? "mgy-ag-sw-dot is-ok" : "mgy-ag-sw-dot";
    }
    const badgeEl = sw.querySelector(".mgy-ag-sw-badge");
    if (badgeEl) {
      if (cxPending > 0) {
        badgeEl.textContent = String(cxPending);
        badgeEl.classList.remove("is-hidden");
      } else {
        badgeEl.classList.add("is-hidden");
      }
    }

    if (popoverOpen) {
      const pop = document.getElementById(POPOVER_ID);
      const trig = document.getElementById(TRIGGER_ID);
      if (pop && trig) {
        pop.setAttribute("data-mgy-theme", detectDarkTheme() ? "dark" : "light");
        renderPopoverContents(pop);
        positionPopover(trig, pop);
      }
    }
  }

  function scheduleMountSync() {
    if (mountScheduled) return;
    mountScheduled = true;
    const flush = () => {
      mountScheduled = false;
      mountOrUpdateSwitcher();
    };
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(flush);
    } else {
      setTimeout(flush, 16);
    }
  }

  function applyEnginesPayload(engines) {
    if (!engines || typeof engines !== "object") return;
    enginesState = engines;
    window.__mgyEnginesState = engines;
    try {
      window.dispatchEvent(new CustomEvent("mgy-engines-updated", { detail: engines }));
    } catch (_) {}

    if (restoreRememberedEngine()) return;
    mountOrUpdateSwitcher();
  }

  // Status and the account lookup race at boot. A previous user's preference
  // must not override the current member's effective platforms.
  function restoreRememberedEngine() {
    const me = window.__MGY_AUTH_ME__;
    if (bareRootChecked || !enginesState || !me || !me.effective_platforms) return false;
    bareRootChecked = true;
    if (isBareRootEntry() && !isExplicitAntigravityEntry() && me.effective_platforms.chatgpt &&
        readRememberedEngine() === "chatgpt" && isChatGPTEnabled(enginesState)) {
      leaveDesktop("/chatgpt");
      return true;
    }
    return false;
  }

  let sessionCheck = null;

  function leaveDesktop(target, destination = window.location) {
    if (window.__MGY_DESKTOP_SESSION_ENDED__) return;
    window.__MGY_DESKTOP_SESSION_ENDED__ = true;
    destination.replace(target);
  }

  // Multiple desktop modules can own the shared events socket. Recheck the
  // gateway account on disconnect without treating a network outage as logout.
  function fetchAuthMeForDesktop() {
    if (window.__MGY_DESKTOP_SESSION_ENDED__) return Promise.resolve(false);
    if (!sessionCheck) {
      sessionCheck = refreshDesktopAccount().then(() => {
        sessionCheck = null;
        return !window.__MGY_DESKTOP_SESSION_ENDED__;
      });
    }
    return sessionCheck;
  }
  window.__MGY_CHECK_DESKTOP_SESSION__ = fetchAuthMeForDesktop;

  async function refreshDesktopAccount() {
    if (typeof fetch !== "function") return;
    try {
      const resp = await fetch("/api/v1/auth/me", {
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
      });
      if (!resp) return;
      if (resp.status === 401) {
        let dest = window.location;
        if (/(?:^|[?&])mgy_settings_embed=/.test(String(location.search || "")) && window.parent && window.parent !== window) {
          try {
            if (window.parent.location.origin === location.origin) dest = window.parent.location;
          } catch (_) {}
        }
        leaveDesktop("/auth?next=" + encodeURIComponent(dest.pathname + dest.search + (dest.hash || "")), dest);
        return;
      }
      if (!resp.ok) return;
      const me = await resp.json();
      if (!me || typeof me !== "object") return;
      const previous = window.__MGY_AUTH_ME__;
      const initial = window.__MGY_DESKTOP_ACCOUNT_SCOPE__;
      const changedDuringLoad = Array.isArray(initial) && me.user &&
        (initial[0] !== me.gateway_id || initial[1] !== me.user.id || initial[2] !== me.user.acl_version);
      if (changedDuringLoad || (previous && ((previous.session_id && previous.session_id !== me.session_id) ||
          (previous.user && me.user && (previous.user.id !== me.user.id || previous.user.acl_version !== me.user.acl_version))))) {
        // Discard the old account's in-memory conversations and drafts.
        leaveDesktop(location.href || (location.pathname + location.search + (location.hash || "")));
        return;
      }
      window.__MGY_AUTH_ME__ = me;
      try {
        window.dispatchEvent(new CustomEvent("mgy-auth-me-updated", { detail: me }));
      } catch (_) {}
      if (me.has_any_access === false) {
        leaveDesktop("/auth");
        return;
      }
      if (me.effective_platforms && me.effective_platforms.antigravity === false) {
        if (me.effective_platforms.chatgpt) {
          leaveDesktop("/chatgpt");
        } else {
          leaveDesktop("/auth");
        }
        return;
      }
      if (!restoreRememberedEngine()) mountOrUpdateSwitcher();
    } catch (_) {}
  }

  async function fetchGatewayStatus() {
    if (typeof fetch !== "function") return;
    try {
      const resp = await fetch("/gateway/status", {
        method: "GET",
        credentials: "same-origin",
      });
      if (!resp || !resp.ok) return;
      const data = await resp.json();
      if (data && data.engines) {
        applyEnginesPayload(data.engines);
      }
    } catch (_) {}
  }

  // ---- Subscribe to Shared `/gateway/events` Singleton Bus (Zero Duplicate WS Connections) ----
  function subscribeEventsStream() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      try {
        window.__MGY_GET_EVENTS_BUS__().subscribe((msg) => {
          if (msg && msg.engines) {
            applyEnginesPayload(msg.engines);
          }
        });
        return;
      } catch (_) {}
    }

    if (typeof WebSocket === "undefined") return;
    let ws = null;
    let retryMs = 2000;
    const connectFallback = () => {
      if (window.__MGY_DESKTOP_SESSION_ENDED__) return;
      if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
        subscribeEventsStream();
        return;
      }
      if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
        return;
      }
      try {
        const proto = location.protocol === "https:" ? "wss:" : "ws:";
        ws = new WebSocket(proto + "//" + location.host + "/gateway/events?delta=1");
        ws.onopen = () => {
          retryMs = 2000;
        };
        ws.onmessage = (ev) => {
          try {
            const msg = JSON.parse(String(ev.data || "{}"));
            if (msg && msg.engines) applyEnginesPayload(msg.engines);
          } catch (_) {}
        };
        ws.onclose = async () => {
          ws = null;
          if (!(await fetchAuthMeForDesktop())) return;
          const d = retryMs;
          retryMs = Math.min(30000, Math.round(retryMs * 1.8));
          setTimeout(connectFallback, d);
        };
        ws.onerror = () => {
          try { ws.close(); } catch (_) {}
        };
      } catch (_) {}
    };
    connectFallback();
  }

  // ---- Global Dismiss & SPA DOM Mutation Sync ----
  document.addEventListener(
    "pointerdown",
    (e) => {
      if (!popoverOpen) return;
      const t = e && e.target;
      const insidePop = t && t.closest && t.closest("#" + POPOVER_ID);
      const insideSw = t && t.closest && t.closest("#" + SWITCHER_ID);
      if (!insidePop && !insideSw) {
        closePopover();
      }
    },
    true
  );

  document.addEventListener(
    "keydown",
    (e) => {
      if (e && e.key === "Escape") {
        if (popoverOpen) {
          e.stopPropagation();
          closePopover();
          return;
        }
        const gwModal = document.getElementById("mgy-gw-settings-modal");
        if (gwModal && !gwModal.classList.contains("is-hidden")) {
          e.stopPropagation();
          closeGatewaySettingsModal();
        }
      }
    },
    true
  );

  window.addEventListener("message", (ev) => {
    if (!ev || !ev.data || typeof ev.data !== "object") return;
    if (window.location && window.location.origin && ev.origin && ev.origin !== window.location.origin) {
      return;
    }
    const msg = ev.data;
    if (msg.type === "mgy:admin-meta" && msg.port) {
      window.__mgyGatewayPort = msg.port;
      try {
        window.dispatchEvent(new CustomEvent("mgy-gateway-meta-updated", { detail: msg }));
      } catch (_) {}
      return;
    }
    if (msg.type === "mgy:admin-close") {
      closeGatewaySettingsModal();
      return;
    }
    if (msg.type === "mgy:admin-updated") {
      if ((msg.kind === "engines" || msg.kind === "takeover") && msg.payload) {
        applyEnginesPayload(msg.payload);
        fetchGatewayStatus();
      } else if (msg.kind === "ui-prefs" && msg.payload && typeof msg.payload === "object") {
        if (typeof msg.payload.globalCornerRadius === "number") {
          applyHotRadiusToDocument(msg.payload.globalCornerRadius);
        }
        try {
          const prev = JSON.parse(localStorage.getItem("mgy_ui_prefs_v1") || "{}") || {};
          localStorage.setItem("mgy_ui_prefs_v1", JSON.stringify(Object.assign({}, prev, msg.payload)));
          if (typeof msg.payload.sendMessageShortcut === "string" && msg.payload.sendMessageShortcut) {
            localStorage.setItem("sendMessageShortcut", msg.payload.sendMessageShortcut);
          }
        } catch (_) {}
      } else if (msg.kind === "ui-preferences" && msg.payload && typeof msg.payload.appTheme === "string") {
        applyHotThemeToDocument(msg.payload.appTheme);
      }
    }
  });

  window.addEventListener("resize", () => {
    if (popoverOpen) closePopover();
    scheduleMountSync();
  });

  window.addEventListener("popstate", () => {
    if (popoverOpen) closePopover();
    scheduleMountSync();
  });

  if (typeof document.addEventListener === "function") {
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) {
        fetchAuthMeForDesktop();
        fetchGatewayStatus();
      }
    });
  }
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) fetchAuthMeForDesktop();
  });
  window.addEventListener("storage", (event) => {
    if (event.key === "agy_account_changed_v2") fetchAuthMeForDesktop();
  });

  function ensureHistoryRouteHooks() {
    const h = (typeof history !== "undefined" && history) || (window && window.history) || null;
    if (!h || h.__mgyEngineHistoryHooked) return;
    h.__mgyEngineHistoryHooked = true;
    const wrapMethod = (methodName) => {
      const orig = h[methodName];
      if (typeof orig !== "function") return;
      h[methodName] = function () {
        const res = orig.apply(this, arguments);
        if (popoverOpen) closePopover();
        scheduleMountSync();
        return res;
      };
    };
    wrapMethod("pushState");
    wrapMethod("replaceState");
  }

  function startObserverAndBoot() {
    ensureHistoryRouteHooks();
    syncHostLiveThemeToStorage();
    mountOrUpdateSwitcher();
    fetchAuthMeForDesktop();
    fetchGatewayStatus();
    subscribeEventsStream();
    if (typeof MutationObserver === "function" && document.documentElement) {
      const themeObs = new MutationObserver(() => {
        syncHostLiveThemeToStorage();
      });
      themeObs.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "style", "data-theme"] });
      if (document.body) {
        themeObs.observe(document.body, { attributes: true, attributeFilter: ["class", "style", "data-theme"] });
      }
      const obs = new MutationObserver((mutations) => {
        for (let i = 0; i < mutations.length; i++) {
          const m = mutations[i];
          const target = m.target;
          if (
            target &&
            target.closest &&
            (target.closest("#" + SWITCHER_ID) || target.closest("#" + POPOVER_ID))
          ) {
            continue;
          }
          const sw = document.getElementById(SWITCHER_ID);
          const shouldHide = isMobileDetailScreen();
          if (
            (shouldHide && sw && sw.isConnected) ||
            (!shouldHide &&
              (!sw ||
                !sw.isConnected ||
                sw.getAttribute("data-mgy-fallback") === "fixed" ||
                (sw.parentElement && sw.parentElement.firstElementChild !== sw)))
          ) {
            scheduleMountSync();
            break;
          }
        }
      });
      obs.observe(document.documentElement, { childList: true, subtree: true });
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", startObserverAndBoot, { once: true });
  } else {
    startObserverAndBoot();
  }
})();
