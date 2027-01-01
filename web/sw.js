const CACHE_NAME = "ange-gravity-v72";
const ASSETS = [
  "/manifest.json?v=7",
  "/manifest-zh-hant.json?v=7",
  "/manifest-en.json?v=7",
  "/manifest-ja.json?v=7",
  "/manifest-tr.json?v=7",
  "/favicon.ico?v=6",
  "/icons/favicon-32.png?v=6",
  "/icons/apple-touch-icon.png?v=6",
  "/icons/icon.svg?v=6",
  "/icons/icon-192.png?v=6",
  "/icons/icon-512.png?v=6",
  "/icons/icon-maskable-512.png?v=6"
];

const swPendingOpenCascadeAcks = new Map();

function swAckKey(client, cascadeId, url) {
  return [client?.id || "", cascadeId || "", url || ""].join("\n");
}

self.addEventListener("message", (event) => {
  const data = event && event.data;
  if (!data || typeof data !== "object") return;
  if (data.type === "mgy-open-cascade-ack") {
    const key = swAckKey(event.source, data.cascadeId, data.url);
    const resolvers = swPendingOpenCascadeAcks.get(key);
    if (resolvers && resolvers.length > 0) {
      swPendingOpenCascadeAcks.delete(key);
      for (const resolve of resolvers) {
        try { resolve(data.ok === true); } catch (_) {}
      }
    }
    return;
  }
});

async function openAssetCache() {
  try { return await caches.open(CACHE_NAME); } catch (_) { return null; }
}

self.addEventListener("install", (event) => {
  event.waitUntil(Promise.all([
    openAssetCache().then(cache => cache?.addAll(ASSETS)).catch(() => {}),
    self.skipWaiting(),
  ]));
});

self.addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    try {
      const keys = await caches.keys();
      await Promise.all(keys.filter(key => /^ange-gravity-v[0-9]+$/.test(key) && key !== CACHE_NAME)
        .map(key => caches.delete(key)));
    } catch (_) {}
    await self.clients.claim();
  })());
});

self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url);

  // Network-only for cross-origin requests, APIs, dynamic gateway endpoints (including /gateway/mcp/app/frame), websocket
  if (
    url.origin !== self.location.origin ||
    url.pathname.startsWith("/api/") ||
    url.pathname.startsWith("/gateway/") ||
    url.pathname.startsWith("/static/") ||
    url.pathname.startsWith("/exa.language_server_pb.") ||
    url.pathname.startsWith("/i18n/") ||
    url.pathname === "/healthz" ||
    url.pathname === "/connect-websocket" ||
    url.pathname === "/voice/ws" ||
    url.pathname === "/main.js" ||
    event.request.method !== "GET"
  ) {
    return;
  }

  // Network-first for navigation requests (never serve stale cached workbench HTML)
  if (event.request.mode === "navigate" || url.pathname === "/" || url.pathname === "/index.html" || url.pathname === "/auth" || url.pathname === "/login" || url.pathname === "/desktop" || url.pathname === "/chatgpt" || url.pathname === "/chatgpt/" || url.pathname === "/admin" || url.pathname === "/admin/" || url.pathname === "/pwa") {
    let navReq = event.request;
    try {
      // Constructing a Request from a navigate-mode Request throws TypeError in Safari/WebKit;
      // build from URL with cache: "no-cache" so mobile Safari always revalidates HTML shell.
      navReq = new Request(event.request.url, {
        method: "GET",
        credentials: "same-origin",
        cache: "no-cache",
        redirect: "follow",
      });
    } catch (_) {}
    event.respondWith(
      fetch(navReq)
        .then((resp) => {
          if (resp && resp.redirected && resp.url) {
            try {
              return Response.redirect(resp.url, 302);
            } catch (_) {
              return new Response(resp.body, {
                status: resp.status || 200,
                statusText: resp.statusText,
                headers: resp.headers,
              });
            }
          }
          return resp;
        })
        .catch(() => {
        const navLang = String((self.navigator && self.navigator.language) || "").toLowerCase().replace(/_/g, "-");
        const offlineMsg = (navLang.startsWith("zh-hant") || navLang.startsWith("zh-tw") || navLang.startsWith("zh-hk") || navLang.startsWith("zh-mo"))
          ? "離線模式：無法連線至閘道"
          : (navLang.startsWith("zh")
              ? "离线模式：无法连接到网关"
              : (navLang.startsWith("ja")
                  ? "オフラインモード：ゲートウェイに接続できません"
                  : (navLang.startsWith("tr")
                      ? "Çevrimdışı: ağ geçidine bağlanılamıyor"
                      : "Offline: unable to connect to gateway")));
        return new Response(offlineMsg, {
          status: 503,
          headers: { "Content-Type": "text/html; charset=utf-8" }
        });
      })
    );
    return;
  }

  // The Cache API does not support partial responses and can return a full
  // cached body for a Range request. Let the network honor the requested range.
  if (event.request.headers.has("range")) return;

  const isJsonAsset = url.pathname.endsWith(".json");
  const isCacheableResponse = (resp) => {
    if (!resp || !resp.ok || resp.status === 206 || resp.redirected) return false;
    if (/\bno-store\b/i.test(resp.headers.get("cache-control") || "")) return false;
    const ct = (resp.headers.get("content-type") || "").toLowerCase();
    if (isJsonAsset && !ct.includes("application/json") && !ct.includes("+json")) return false;
    if (ct.includes("text/html") && /\.(js|css|svg|png|ico)$/i.test(url.pathname)) return false;
    return true;
  };

  // Storage can be unavailable, evicted, or full. Cache failures must never
  // discard a successful network response, including on a first visit.
  const cache = openAssetCache();
  const read = async (ignoreSearch = false) => {
    try {
      const response = await (await cache)?.match(event.request, { ignoreSearch });
      return isCacheableResponse(response) ? response : null;
    } catch (_) {
      return null;
    }
  };
  const refresh = async () => {
    const response = await fetch(event.request);
    if (isCacheableResponse(response)) {
      try {
        const copy = response.clone();
        event.waitUntil(cache.then(store => store?.put(event.request, copy)).catch(() => {}));
      } catch (_) {}
    }
    return response;
  };

  // Network-first for PWA manifests so brand name & icon URL updates propagate immediately
  if (url.pathname.startsWith("/manifest") && isJsonAsset) {
    event.respondWith(refresh().catch(async () =>
      (await read(true)) || new Response("Manifest not found", { status: 504 })));
    return;
  }

  // Immutable versioned assets (?v=...) use pure Cache-First: zero redundant background SWR fetches
  // on startup, while on-demand heavy assets (e.g. mermaid.min.js?v=1, jsQR.js, /i18n/<locale>.json?v=...) lazy-cache on first use.
  if (url.searchParams.has("v")) {
    event.respondWith(read().then(cached => cached || refresh().catch(async () =>
      (await read(true)) || new Response("Asset not found", { status: 504 }))));
    return;
  }

  // Unversioned same-origin shell assets: stale-while-revalidate with offline fallback
  const cached = read();
  const network = refresh().catch(() => new Response("Asset not found", { status: 504 }));
  event.waitUntil(network);
  event.respondWith(cached.then(response => response || network));
});

// ---- Standard Web Push (RFC 8030 + VAPID) Lock-Screen Notifications ----
function swExtractCascadeIdFromUrl(rawUrl) {
  if (!rawUrl) return "";
  try {
    const u = new URL(String(rawUrl), self.location.origin);
    if (u.origin !== self.location.origin) return "";
    const p = u.pathname || "/";
    if (p.startsWith("/c/") && p.length > 3) {
      return decodeURIComponent(p.slice(3).split("/")[0] || "").trim();
    }
    if (p.startsWith("/desktop/c/") && p.length > 11) {
      return decodeURIComponent(p.slice(11).split("/")[0] || "").trim();
    }
    const qCascade = (u.searchParams.get("cascade") || "").trim();
    if (qCascade) return qCascade;
    if ((p === "/chatgpt" || p === "/chatgpt/" || p.startsWith("/chatgpt/")) && u.searchParams.get("thread")) {
      return "cx_" + u.searchParams.get("thread").trim();
    }
  } catch (_) {}
  return "";
}

function swExtractRoutingParams(rawUrl, fallbackNode, fallbackGw, payload = {}) {
  const values = (xs) => new Set(xs.map((v) => String(v || "").trim()).filter(Boolean));
  const nodeFields = ["node", "mgy_node", "nodeId", "node_id", "source_node_id", "sourceNodeId"];
  const nodeSet = values([fallbackNode, ...nodeFields.map(k => payload[k])]);
  const gwSet = values([fallbackGw, payload.gw, payload.gatewayId, payload.gateway_id]);
  const ids = values([payload.cascadeId, payload.cascade_id]);
  if (rawUrl) {
    try {
      const u = new URL(String(rawUrl), self.location.origin);
      if (u.origin === self.location.origin) {
        for (const k of nodeFields) {
          for (const rawVal of u.searchParams.getAll(k)) {
            const v = String(rawVal || "").trim();
            if (v) nodeSet.add(v);
          }
        }
        for (const k of ["gw", "gateway_id", "gatewayId"]) {
          for (const rawVal of u.searchParams.getAll(k)) {
            const v = String(rawVal || "").trim();
            if (v) gwSet.add(v);
          }
        }
        const urlId = swExtractCascadeIdFromUrl(rawUrl);
        if (urlId) ids.add(urlId);
        for (const tid of u.searchParams.getAll("thread")) {
          if (tid.trim()) ids.add("cx_" + tid.trim());
        }
        for (const cid of u.searchParams.getAll("cascade")) {
          if (cid.trim()) ids.add(cid.trim());
        }
      }
    } catch (_) {}
  }
  const conflict = nodeSet.size > 1 || gwSet.size > 1 || ids.size > 1;
  return { node: conflict ? "" : [...nodeSet][0] || "", gw: conflict ? "" : [...gwSet][0] || "", conflict };
}

function swBuildShellURL(basePath, primaryKey, primaryVal, node, gw) {
  const parts = [];
  if (primaryKey && primaryVal) {
    parts.push(`${primaryKey}=${encodeURIComponent(primaryVal)}`);
  }
  if (node) {
    parts.push(`node=${encodeURIComponent(node)}`);
  }
  if (gw) {
    parts.push(`gw=${encodeURIComponent(gw)}`);
  }
  return parts.length > 0 ? `${basePath}?${parts.join("&")}` : basePath;
}

function swWorkbenchColdStartURL(cascadeId, rawUrl, fallbackNode, fallbackGw) {
  const cid = String(cascadeId || "").trim() || swExtractCascadeIdFromUrl(rawUrl);
  const { node, gw, conflict } = swExtractRoutingParams(rawUrl, fallbackNode, fallbackGw);
  if (conflict) {
    return String(rawUrl || "/");
  }
  if (cid) {
    if (cid.startsWith("cx_")) {
      const tid = cid.slice(3).trim();
      return swBuildShellURL("/chatgpt", "thread", tid, node, gw);
    }
    return swBuildShellURL("/desktop", "cascade", cid, node, gw);
  }
  if (rawUrl) {
    try {
      const u = new URL(String(rawUrl), self.location.origin);
      if (u.origin === self.location.origin) {
        if (u.pathname === "/admin" || u.pathname.startsWith("/admin/")) {
          return swBuildShellURL("/", "", "", node, gw);
        }
        if (node && !u.searchParams.get("node")) u.searchParams.set("node", node);
        if (gw && !u.searchParams.get("gw")) u.searchParams.set("gw", gw);
        return (u.pathname || "/") + (u.search || "") + (u.hash || "");
      }
    } catch (_) {}
  }
  return swBuildShellURL("/", "", "", node, gw);
}

function swClassifyWorkbenchClient(client) {
  if (!client || typeof client.focus !== "function" || !client.url) return null;
  let u;
  try {
    u = new URL(String(client.url), self.location.origin);
  } catch (_) {
    return null;
  }
  if (u.origin !== self.location.origin) return null;
  const p = u.pathname || "/";
  if (p === "/admin" || p.startsWith("/admin/")) return null;
  if (p === "/chatgpt" || p === "/chatgpt/" || p.startsWith("/chatgpt/")) {
    return "chatgpt";
  }
  if (
    p === "/" ||
    p === "/index.html" ||
    p === "/desktop" ||
    p === "/desktop/" ||
    p.startsWith("/desktop/") ||
    p === "/pwa" ||
    p === "/pwa/" ||
    p.startsWith("/pwa/") ||
    p.startsWith("/c/")
  ) {
    return "antigravity";
  }
  return null;
}

function swClientRoutingScore(client, targetNode, targetGw) {
  if (!targetNode && !targetGw) return 0;
  try {
    const u = new URL(String(client.url), self.location.origin);
    let score = 0;
    const cGw = (u.searchParams.get("gw") || "").trim();
    const cNode = (u.searchParams.get("node") || u.searchParams.get("mgy_node") || "").trim();
    if (targetGw && cGw === targetGw) score += 2;
    else if (!targetGw && !cGw) score += 1;
    if (targetNode && cNode === targetNode) score += 1;
    return score;
  } catch (_) {
    return 0;
  }
}

self.addEventListener("push", (event) => {
  let data = {};
  try {
    if (event.data) {
      try {
        data = event.data.json() || {};
      } catch (_) {
        data = { body: event.data.text() };
      }
    }
  } catch (_) {}

  const title = (data && data.title) ? String(data.title) : "AnGe-Gravity";
  const body = (data && data.body) ? String(data.body) : "任务状态已更新";
  const rawPushUrl = (data && data.url) ? String(data.url) : "";
  const explicitCascadeId = data && (data.cascade_id || data.cascadeId);
  const cascadeId = explicitCascadeId ? String(explicitCascadeId).trim() : swExtractCascadeIdFromUrl(rawPushUrl);
  const routing = swExtractRoutingParams(
    rawPushUrl,
    data && (data.node || data.source_node_id),
    data && (data.gw || data.gateway_id),
    data || {}
  );
  const url = routing.conflict
    ? rawPushUrl
    : swWorkbenchColdStartURL(cascadeId, rawPushUrl, routing.node, routing.gw);
  const tag = (data && data.tag) ? String(data.tag) : (cascadeId ? `agy-${cascadeId}` : "agy-alert");

  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      icon: "/icons/icon-192.png?v=6",
      badge: "/icons/icon-192.png?v=6",
      tag,
      renotify: true,
      requireInteraction: data && data.kind === "action",
      data: { url, cascadeId, node: routing.node, gw: routing.gw, conflict: routing.conflict,
        eventId: String(data.eventId || data.event_id || "") }
    })
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const payload = (event.notification && event.notification.data) || {};
  const rawUrl = payload.url ? String(payload.url) : "";
  const routing = swExtractRoutingParams(rawUrl, payload.node, payload.gw, payload);
  if (payload.conflict || routing.conflict) {
    return;
  }
  const cascadeId = (payload.cascadeId ? String(payload.cascadeId).trim() : "") || swExtractCascadeIdFromUrl(rawUrl);
  const coldStartUrl = swWorkbenchColdStartURL(cascadeId, rawUrl, routing.node, routing.gw);
  const preferredEngine = cascadeId.startsWith("cx_") ? "chatgpt" : "antigravity";

  event.waitUntil(
    (async () => {
      const clientList = (await self.clients.matchAll({ type: "window", includeUncontrolled: true })) || [];
      const primary = [];
      const secondary = [];
      for (const client of clientList) {
        const engine = swClassifyWorkbenchClient(client);
        if (!engine) continue;
        // An unscoped notification must resolve its owner independently.
        const clientRoute = swExtractRoutingParams(client.url);
        if (clientRoute.conflict || (!routing.node && clientRoute.node)) continue;
        const clientGw = clientRoute.gw;
        if (routing.gw && clientGw !== routing.gw) {
          continue;
        }
        if (!routing.gw && clientGw) {
          continue;
        }
        if (engine === preferredEngine) primary.push(client);
        else secondary.push(client);
      }
      if (routing.node || routing.gw) {
        primary.sort((a, b) => swClientRoutingScore(b, routing.node, routing.gw) - swClientRoutingScore(a, routing.node, routing.gw));
      }
      const postAndAwaitClientTakeover = async (client, expectAck) => {
        if (!cascadeId) return true;
        if (typeof client.postMessage !== "function") return false;
        let directAckPromise = null;
        const msg = { type: "mgy-open-cascade", cascadeId, url: coldStartUrl };
        if (payload.eventId) msg.eventId = payload.eventId;
        if (routing.node) msg.node = routing.node;
        if (routing.gw) msg.gw = routing.gw;
        try {
          Object.defineProperty(msg, "__mgyReportAck", {
            value: (ackLike) => {
              directAckPromise = Promise.resolve(ackLike).then(Boolean, () => false);
            },
            enumerable: false,
          });
        } catch (_) {}
        const ackKey = swAckKey(client, cascadeId, coldStartUrl);
        let waitMsgAck = null;
        if (expectAck && typeof setTimeout === "function") {
          waitMsgAck = new Promise((resolve) => {
            const list = swPendingOpenCascadeAcks.get(ackKey) || [];
            let settled = false;
            const finish = (ok) => {
              if (settled) return;
              settled = true;
              resolve(Boolean(ok));
            };
            list.push(finish);
            swPendingOpenCascadeAcks.set(ackKey, list);
            setTimeout(() => {
              const cur = swPendingOpenCascadeAcks.get(ackKey);
              if (cur) {
                const idx = cur.indexOf(finish);
                if (idx >= 0) cur.splice(idx, 1);
                if (cur.length === 0) swPendingOpenCascadeAcks.delete(ackKey);
              }
              finish(false);
            }, 900);
          });
        }
        client.postMessage(msg);
        if (!directAckPromise) {
          await Promise.resolve();
        }
        if (directAckPromise) {
          if (swPendingOpenCascadeAcks.has(ackKey)) {
            swPendingOpenCascadeAcks.delete(ackKey);
          }
          return await directAckPromise;
        }
        if (!expectAck) {
          return true;
        }
        if (waitMsgAck) {
          return await waitMsgAck;
        }
        return false;
      };
      const requireExplicitAck = preferredEngine === "chatgpt" || Boolean(routing.node);
      for (const client of primary) {
        try {
          await client.focus();
          const handled = await postAndAwaitClientTakeover(client, requireExplicitAck);
          if (handled) {
            return;
          }
        } catch (_) {
          // Stale or unloaded window failed focus() or postMessage(); continue to next same-gateway candidate.
        }
      }
      // No live window handled the takeover (or detail load failed / postMessage threw): open coldStartUrl preserving node & gw.
      if (self.clients.openWindow) {
        return await self.clients.openWindow(coldStartUrl);
      }
      for (const client of secondary) {
        try {
          await client.focus();
          if (await postAndAwaitClientTakeover(client, requireExplicitAck)) {
            return;
          }
        } catch (_) {}
      }
    })()
  );
});
