const CACHE_NAME = "ange-gravity-v49";
const ASSETS = [
  "/js/e2ee.js?v=6",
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

const SW_IS_RELAY_HOST = self.location.protocol === "https:" && self.location.hostname.toLowerCase().startsWith("r-");
const SW_IDB_NAME = "mgy-e2ee-sw";
const SW_IDB_STORE = "kv";
const SW_ENC = new TextEncoder();
const SW_DEC = new TextDecoder();
const SW_SUPPORTS_DEFLATE_RAW = (() => {
  try {
    if (typeof DecompressionStream === "undefined") return false;
    new DecompressionStream("deflate-raw");
    return true;
  } catch (_) {
    return false;
  }
})();

let swCredsCache = null;
let swCredsLoaded = false;
let swAesKey = null;
let swAesKeyB64 = null;

function openSwIDB() {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(SW_IDB_NAME, 1);
    req.onupgradeneeded = () => {
      if (!req.result.objectStoreNames.contains(SW_IDB_STORE)) {
        req.result.createObjectStore(SW_IDB_STORE);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function idbGetCreds() {
  try {
    const db = await openSwIDB();
    return await new Promise((resolve) => {
      const tx = db.transaction(SW_IDB_STORE, "readonly");
      const req = tx.objectStore(SW_IDB_STORE).get("creds");
      req.onsuccess = () => resolve(req.result || null);
      req.onerror = () => resolve(null);
    });
  } catch (_) {
    return null;
  }
}

async function idbSetCreds(creds) {
  try {
    const db = await openSwIDB();
    await new Promise((resolve) => {
      const tx = db.transaction(SW_IDB_STORE, "readwrite");
      const store = tx.objectStore(SW_IDB_STORE);
      if (creds) store.put(creds, "creds");
      else store.delete("creds");
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
    });
  } catch (_) {}
}

async function loadSwCreds() {
  if (swCredsLoaded) return swCredsCache;
  swCredsCache = await idbGetCreds();
  swCredsLoaded = true;
  return swCredsCache;
}

function swB64Decode(str) {
  let s = String(str || "").trim().replace(/-/g, "+").replace(/_/g, "/");
  const rem = s.length % 4;
  if (rem > 0) s += "=".repeat(4 - rem);
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

async function swGetAesKey(keyB64) {
  if (swAesKey && swAesKeyB64 === keyB64) return swAesKey;
  const raw = swB64Decode(keyB64);
  swAesKey = await self.crypto.subtle.importKey("raw", raw, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  swAesKeyB64 = keyB64;
  return swAesKey;
}

function swRandomHex16() {
  const b = self.crypto.getRandomValues(new Uint8Array(16));
  let s = "";
  for (let i = 0; i < b.length; i++) s += b[i].toString(16).padStart(2, "0");
  return s;
}

async function swInflateRaw(u8) {
  const ds = new DecompressionStream("deflate-raw");
  const stream = new Blob([u8]).stream().pipeThrough(ds);
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

function shouldBridgeRelayE2EEPath(pathname, method) {
  if (method !== "GET") return false;
  return (
    pathname.startsWith("/static/artifacts/") ||
    pathname.startsWith("/api/v1/files/raw") ||
    pathname.startsWith("/api/v1/files/zip-entry") ||
    pathname.startsWith("/gateway/sidecar-ui/") ||
    pathname.startsWith("/gateway/artifact-raw")
  );
}

async function fetchViaRelayE2EE(request, url) {
  const creds = await loadSwCreds();
  if (!creds || !creds.deviceId || !creds.keyB64 || !self.crypto || !self.crypto.subtle) {
    return fetch(request);
  }
  const headersObj = {};
  request.headers.forEach((v, k) => {
    const lower = k.toLowerCase();
    if (lower === "accept-encoding" || lower === "cookie") return;
    headersObj[k] = v;
  });
  if (!headersObj["Authorization"] && creds.bearer) {
    headersObj["Authorization"] = "Bearer " + creds.bearer;
  }
  const inner = {
    m: "GET",
    p: (url.pathname || "/") + (url.search || ""),
    h: headersObj,
    ts: Date.now(),
    id: swRandomHex16(),
  };
  const aesKey = await swGetAesKey(creds.keyB64);
  const nonce = self.crypto.getRandomValues(new Uint8Array(12));
  const c2sAad = SW_ENC.encode("mgy-e2ee-v1:" + creds.deviceId.trim() + ":c2s");
  const ct = new Uint8Array(
    await self.crypto.subtle.encrypt(
      { name: "AES-GCM", iv: nonce, additionalData: c2sAad },
      aesKey,
      SW_ENC.encode(JSON.stringify(inner))
    )
  );
  const frame = new Uint8Array(12 + ct.length);
  frame.set(nonce, 0);
  frame.set(ct, 12);

  const outerResp = await fetch("/api/v1/e2ee/rpc", {
    method: "POST",
    credentials: "omit",
    headers: {
      "Content-Type": "application/octet-stream",
      "X-Mgy-E2EE-Device": creds.deviceId,
      "X-Mgy-E2EE-Enc": SW_SUPPORTS_DEFLATE_RAW ? "bin2,flate" : "bin2",
    },
    body: frame,
  });
  if (outerResp.status !== 200) {
    if (outerResp.status === 401) {
      let isClockSkew = false;
      try {
        const errJson = await outerResp.clone().json();
        if (errJson && errJson.error === "e2ee_replay_clock_skew") isClockSkew = true;
      } catch (_) {}
      if (!isClockSkew) {
        swCredsCache = null;
        swAesKey = null;
        swAesKeyB64 = null;
        await idbSetCreds(null);
      }
    }
    return outerResp;
  }

  const encBytes = new Uint8Array(await outerResp.arrayBuffer());
  const s2cAad = SW_ENC.encode("mgy-e2ee-v1:" + creds.deviceId.trim() + ":s2c");
  const plainBytes = new Uint8Array(
    await self.crypto.subtle.decrypt(
      { name: "AES-GCM", iv: encBytes.subarray(0, 12), additionalData: s2cAad },
      aesKey,
      encBytes.subarray(12)
    )
  );

  let status = 200;
  let decodedHeaders = null;
  let respBody = null;
  if (plainBytes.length > 0 && (plainBytes[0] === 0x01 || plainBytes[0] === 0x02)) {
    const unpacked =
      plainBytes[0] === 0x02 ? await swInflateRaw(plainBytes.subarray(1)) : plainBytes.subarray(1);
    const dv = new DataView(unpacked.buffer, unpacked.byteOffset, unpacked.byteLength);
    const metaLen = dv.getUint32(0, false);
    const meta = JSON.parse(SW_DEC.decode(unpacked.subarray(4, 4 + metaLen)));
    status = meta.s || 200;
    decodedHeaders = meta.h || null;
    const bodySlice = unpacked.subarray(4 + metaLen);
    respBody = bodySlice.length > 0 ? bodySlice : null;
  } else {
    const decoded = JSON.parse(SW_DEC.decode(plainBytes));
    status = decoded.s || 200;
    decodedHeaders = decoded.h || null;
    respBody = decoded.b ? swB64Decode(decoded.b) : null;
  }

  const respHeaders = new Headers();
  if (decodedHeaders && typeof decodedHeaders === "object") {
    for (const [k, v] of Object.entries(decodedHeaders)) {
      const lower = k.toLowerCase();
      if (lower === "set-cookie" || lower === "content-length" || lower === "transfer-encoding") continue;
      try { respHeaders.set(k, String(v)); } catch (_) {}
    }
  }
  return new Response(status === 204 || status === 304 ? null : respBody, {
    status,
    headers: respHeaders,
  });
}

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
  if (data.type !== "MGY_E2EE_CREDS") return;
  swCredsCache = data.creds || null;
  swCredsLoaded = true;
  swAesKey = null;
  swAesKeyB64 = null;
  event.waitUntil(idbSetCreds(swCredsCache));
});

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(ASSETS)).catch(() => {})
  );
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(
        keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k))
      )
    )
  );
  self.clients.claim();
});

self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url);

  if (url.origin === self.location.origin && shouldBridgeRelayE2EEPath(url.pathname, event.request.method)) {
    if (SW_IS_RELAY_HOST || swCredsCache || !swCredsLoaded) {
      event.respondWith(fetchViaRelayE2EE(event.request, url));
      return;
    }
  }

  // On relay origins (https://r-* or active E2EE), never serve cached HTML for navigations so Desktop/ChatGPT shell & 503 auto-heal always hit network.
  if ((SW_IS_RELAY_HOST || Boolean(swCredsCache)) && (event.request.mode === "navigate" || url.pathname === "/" || url.pathname === "/desktop" || url.pathname === "/chatgpt" || url.pathname === "/chatgpt/" || url.pathname === "/admin" || url.pathname === "/admin/" || url.pathname === "/pwa")) {
    return;
  }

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
  if (event.request.mode === "navigate" || url.pathname === "/" || url.pathname === "/index.html" || url.pathname === "/desktop" || url.pathname === "/chatgpt" || url.pathname === "/chatgpt/" || url.pathname === "/admin" || url.pathname === "/admin/" || url.pathname === "/pwa") {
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

  // Network-first for PWA manifests so brand name & icon URL updates propagate immediately
  if (url.pathname.startsWith("/manifest") && url.pathname.endsWith(".json")) {
    event.respondWith(
      fetch(event.request)
        .then(async (networkResponse) => {
          if (networkResponse && networkResponse.ok) {
            const cache = await caches.open(CACHE_NAME);
            await cache.put(event.request, networkResponse.clone());
          }
          return networkResponse;
        })
        .catch(async () => {
          const cache = await caches.open(CACHE_NAME);
          const cached = await cache.match(event.request, { ignoreSearch: true });
          return cached || new Response("Manifest not found", { status: 504 });
        })
    );
    return;
  }

  const isJsonAsset = url.pathname.endsWith(".json");
  const isCacheableResponse = (resp) => {
    if (!resp || !resp.ok) return false;
    if (isJsonAsset) {
      const ct = (resp.headers.get("content-type") || "").toLowerCase();
      if (!ct.includes("application/json") && !ct.includes("+json")) return false;
    }
    return true;
  };

  // Immutable versioned assets (?v=...) use pure Cache-First: zero redundant background SWR fetches
  // on startup, while on-demand heavy assets (e.g. mermaid.min.js?v=1, jsQR.js, /i18n/<locale>.json?v=...) lazy-cache on first use.
  const hasVersionParam = url.searchParams.has("v");
  if (hasVersionParam) {
    event.respondWith(
      caches.open(CACHE_NAME).then(async (cache) => {
        const cachedResponse = await cache.match(event.request);
        if (cachedResponse && isCacheableResponse(cachedResponse)) return cachedResponse;
        try {
          const networkResponse = await fetch(event.request);
          if (isCacheableResponse(networkResponse)) {
            await cache.put(event.request, networkResponse.clone());
          }
          return networkResponse;
        } catch (_) {
          const fallback = await cache.match(event.request, { ignoreSearch: true });
          if (fallback && isCacheableResponse(fallback)) return fallback;
          return new Response("Asset not found", { status: 504 });
        }
      })
    );
    return;
  }

  // Unversioned same-origin shell assets: stale-while-revalidate with offline fallback
  event.respondWith(
    caches.open(CACHE_NAME).then(async (cache) => {
      const cachedRaw = await cache.match(event.request, { ignoreSearch: true });
      const cachedResponse = cachedRaw && isCacheableResponse(cachedRaw) ? cachedRaw : null;
      const networkFetch = fetch(event.request)
        .then(async (networkResponse) => {
          if (isCacheableResponse(networkResponse)) {
            await cache.put(event.request, networkResponse.clone());
          }
          return networkResponse;
        })
        .catch(async () => {
          if (cachedResponse) return cachedResponse;
          return new Response("Asset not found", { status: 504 });
        });

      event.waitUntil(networkFetch.catch(() => {}));
      return cachedResponse || networkFetch;
    })
  );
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
