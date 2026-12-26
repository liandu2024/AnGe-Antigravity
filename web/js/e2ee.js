// Multigravity Zero-Knowledge E2EE Transport Layer (mgy-e2ee-v1)
// Loaded before core.js so both paired API calls and initial pairing transparently encrypt
// over relay_v1 hosts (`r-*`) using native Web Crypto API (ECDH P-256 + HKDF-SHA256 + AES-256-GCM).
(function () {
  "use strict";

  if (typeof window === "undefined" || !window.crypto || !window.crypto.subtle) {
    return;
  }
  if (window.__MGY_E2EE_INSTALLED__) {
    return;
  }
  window.__MGY_E2EE_INSTALLED__ = true;

  const subtle = window.crypto.subtle;
  const nativeFetch = window.fetch.bind(window);
  const NativeWebSocket = window.WebSocket;

  const LS_DEVICE_ID = "agy_e2ee_device_id";
  const LS_KEY_B64 = "agy_e2ee_key_b64";
  const LS_BEARER = "agy_e2ee_bearer";
  const LS_PORTAL = "agy_e2ee_portal";
  const LS_PORTAL_SYNCED = "agy_e2ee_portal_synced";
  const SS_PORTAL_SSO_TRIED = "mgy_portal_sso_tried";
  const SS_PORTAL_SYNC_TRIED = "mgy_portal_sync_tried";
  const HEADER_DEVICE_ID = "X-Mgy-E2EE-Device";
  const HEADER_ACCEPT_ENC = "X-Mgy-E2EE-Enc";
  const HEADER_CAPS = "X-Mgy-E2EE-Caps";
  const CAP_REQ_BIN2 = "req-bin2";
  const CAP_WS_SEQ1 = "ws-seq1";
  const PAIR_SALT = new TextEncoder().encode("mgy-e2ee-pair-v1");

  const SUPPORTS_DEFLATE_RAW = (() => {
    try {
      if (typeof DecompressionStream === "undefined") return false;
      new DecompressionStream("deflate-raw");
      return true;
    } catch (_) {
      return false;
    }
  })();

  async function inflateRawBytes(u8) {
    if (!u8 || u8.length === 0) return new Uint8Array(0);
    const ds = new DecompressionStream("deflate-raw");
    const stream = new Blob([u8]).stream().pipeThrough(ds);
    return new Uint8Array(await new Response(stream).arrayBuffer());
  }

  const enc = new TextEncoder();
  const dec = new TextDecoder();

  let forceE2EEOrigin = Boolean(typeof window !== "undefined" && window.__MGY_FORCE_E2EE__ === true);
  let cachedGatewayPub = null;
  let cachedAesKey = null;
  let cachedAesKeyB64 = null;
  const serverCaps = new Set();
  let clockOffsetMs = 0;

  function observeCapsFromHeader(raw) {
    if (!raw || typeof raw !== "string") return;
    raw.split(",").forEach((t) => {
      const clean = t.trim().toLowerCase();
      if (clean) serverCaps.add(clean);
    });
  }

  function observeCaps(resp) {
    try {
      if (resp && resp.headers && typeof resp.headers.get === "function") {
        observeCapsFromHeader(resp.headers.get(HEADER_CAPS));
      }
    } catch (_) {}
  }

  function generateRequestId() {
    const bytes = window.crypto.getRandomValues(new Uint8Array(16));
    let hex = "";
    for (let i = 0; i < bytes.length; i++) {
      hex += bytes[i].toString(16).padStart(2, "0");
    }
    return hex;
  }

  function adjustedTimestampMs() {
    return Math.round(Date.now() + clockOffsetMs);
  }

  function isLocalHost(host) {
    const h = (host || "").toLowerCase().replace(/^\[|\]$/g, "");
    if (!h) return true;
    if (h === "localhost" || h === "127.0.0.1" || h === "::1" || h.endsWith(".local")) return true;
    if (h.startsWith("192.168.") || h.startsWith("10.") || h.startsWith("127.")) return true;
    if (h.startsWith("172.")) {
      const parts = h.split(".");
      const second = parseInt(parts[1] || "0", 10);
      if (second >= 16 && second <= 31) return true;
    }
    if (h.startsWith("100.")) {
      const parts = h.split(".");
      const second = parseInt(parts[1] || "0", 10);
      if (second >= 64 && second <= 127) return true;
    }
    if (h.endsWith(".ts.net")) return true;
    return false;
  }

  function isRelayOrigin() {
    if (window.__MGY_FORCE_E2EE__ === true) return true;
    if (window.location.protocol !== "https:") return false;
    const h = (window.location.hostname || "").toLowerCase();
    if (isLocalHost(h)) return false;
    return forceE2EEOrigin;
  }

  function b64UrlEncode(bytes) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    let bin = "";
    for (let i = 0; i < u8.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
    }
    return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }

  function b64StdEncode(bytes) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    let bin = "";
    for (let i = 0; i < u8.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
    }
    return btoa(bin);
  }

  function b64DecodeFlexible(str) {
    let s = (str || "").trim().replace(/-/g, "+").replace(/_/g, "/");
    const rem = s.length % 4;
    if (rem > 0) s += "=".repeat(4 - rem);
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  async function hmacSha256(keyBytes, dataBytes) {
    const k = await subtle.importKey(
      "raw",
      keyBytes,
      { name: "HMAC", hash: "SHA-256" },
      false,
      ["sign"]
    );
    return new Uint8Array(await subtle.sign("HMAC", k, dataBytes));
  }

  async function hkdfSha256(ikm, salt, info) {
    const effSalt = salt && salt.length ? salt : new Uint8Array(32);
    const prk = await hmacSha256(effSalt, ikm);
    const expandInput = new Uint8Array(info.length + 1);
    expandInput.set(info, 0);
    expandInput[info.length] = 0x01;
    return await hmacSha256(prk, expandInput);
  }

  async function generateEphemeralKeyPair() {
    const kp = await subtle.generateKey(
      { name: "ECDH", namedCurve: "P-256" },
      true,
      ["deriveBits"]
    );
    const rawPub = new Uint8Array(await subtle.exportKey("raw", kp.publicKey));
    return { privateKey: kp.privateKey, publicKeyB64: b64UrlEncode(rawPub) };
  }

  async function computeSharedSecret(privateKey, peerPubB64) {
    const rawPeer = b64DecodeFlexible(peerPubB64);
    const peerKey = await subtle.importKey(
      "raw",
      rawPeer,
      { name: "ECDH", namedCurve: "P-256" },
      false,
      []
    );
    const bits = await subtle.deriveBits({ name: "ECDH", public: peerKey }, privateKey, 256);
    return new Uint8Array(bits);
  }

  async function importAesKey(raw32) {
    return await subtle.importKey("raw", raw32, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  }

  async function aesEncrypt(cryptoKey, plaintextBytes, aadBytes) {
    const nonce = window.crypto.getRandomValues(new Uint8Array(12));
    const ct = new Uint8Array(
      await subtle.encrypt(
        { name: "AES-GCM", iv: nonce, additionalData: aadBytes },
        cryptoKey,
        plaintextBytes
      )
    );
    const frame = new Uint8Array(12 + ct.length);
    frame.set(nonce, 0);
    frame.set(ct, 12);
    return frame;
  }

  async function aesDecrypt(cryptoKey, frameBytes, aadBytes) {
    const u8 = frameBytes instanceof Uint8Array ? frameBytes : new Uint8Array(frameBytes);
    if (u8.length < 28) throw new Error("e2ee frame too short");
    const nonce = u8.slice(0, 12);
    const ct = u8.slice(12);
    return new Uint8Array(
      await subtle.decrypt(
        { name: "AES-GCM", iv: nonce, additionalData: aadBytes },
        cryptoKey,
        ct
      )
    );
  }

  function frameAad(deviceId, dir) {
    return enc.encode("mgy-e2ee-v1:" + deviceId.trim() + ":" + dir);
  }

  function frameSeqAad(deviceId, dir, seq) {
    return enc.encode("mgy-e2ee-v1:" + deviceId.trim() + ":" + dir + ":" + seq);
  }

  function pairFrameAad(clientPubB64, dir) {
    return enc.encode("mgy-e2ee-pair-v1:" + clientPubB64.trim() + ":" + dir);
  }

  function getStoredCreds() {
    try {
      const deviceId = (localStorage.getItem(LS_DEVICE_ID) || "").trim();
      const keyB64 = (localStorage.getItem(LS_KEY_B64) || "").trim();
      const bearer = (localStorage.getItem(LS_BEARER) || "").trim();
      if (deviceId && keyB64) return { deviceId, keyB64, bearer };
    } catch (_) {}
    return null;
  }

  async function syncCredsToSW() {
    if (typeof navigator === "undefined" || !navigator || !("serviceWorker" in navigator) || !isRelayOrigin()) return;
    const creds = getStoredCreds();
    const msg = { type: "MGY_E2EE_CREDS", creds: creds || null };
    try {
      if (navigator.serviceWorker.controller) {
        navigator.serviceWorker.controller.postMessage(msg);
      }
      const reg = await navigator.serviceWorker.getRegistration("/");
      if (reg) {
        if (reg.active) reg.active.postMessage(msg);
        if (reg.waiting) reg.waiting.postMessage(msg);
        if (reg.installing) reg.installing.postMessage(msg);
      }
    } catch (_) {}
  }

  function saveStoredCreds(deviceId, keyB64, bearer) {
    try {
      localStorage.setItem(LS_DEVICE_ID, deviceId);
      localStorage.setItem(LS_KEY_B64, keyB64);
      if (bearer) localStorage.setItem(LS_BEARER, bearer);
      cachedAesKey = null;
      cachedAesKeyB64 = null;
    } catch (_) {}
    syncCredsToSW();
  }

  function clearStoredCreds() {
    try {
      localStorage.removeItem(LS_DEVICE_ID);
      localStorage.removeItem(LS_KEY_B64);
      localStorage.removeItem(LS_BEARER);
      localStorage.removeItem(LS_PORTAL_SYNCED);
      cachedAesKey = null;
      cachedAesKeyB64 = null;
    } catch (_) {}
    syncCredsToSW();
  }

  function getOfficialPortalOrigin() {
    return "";
  }

  function tryPortalSSO() {
    return false;
  }

  function syncCredsToPortal() {
    return false;
  }

  const portalRedirecting = false;

  async function autoHealOnOffline() {
    return false;
  }

  async function getActiveAesKey(keyB64) {
    if (cachedAesKey && cachedAesKeyB64 === keyB64) return cachedAesKey;
    const raw = b64DecodeFlexible(keyB64);
    if (raw.length !== 32) throw new Error("invalid e2ee key length");
    cachedAesKey = await importAesKey(raw);
    cachedAesKeyB64 = keyB64;
    return cachedAesKey;
  }

  async function fetchGatewayPubKey() {
    if (cachedGatewayPub) return cachedGatewayPub;
    try {
      const resp = await nativeFetch("/healthz", { credentials: "omit" });
      observeCaps(resp);
      if (resp.ok) {
        const j = await resp.json();
        if (j && Array.isArray(j.e2ee_caps)) {
          j.e2ee_caps.forEach((c) => observeCapsFromHeader(String(c)));
        }
        if (j && j.e2ee_pub) {
          cachedGatewayPub = String(j.e2ee_pub).trim();
          return cachedGatewayPub;
        }
      }
    } catch (_) {}
    return null;
  }

  function extractPairCodeInfoFromBody(rawBodyStr) {
    let code = "";
    let hasExplicitCode = false;
    if (typeof rawBodyStr === "string" && rawBodyStr.trim()) {
      try {
        const parsed = JSON.parse(rawBodyStr);
        if (parsed && typeof parsed === "object") {
          const keys = ["pairing_code", "pair_code", "code"];
          for (let i = 0; i < keys.length; i++) {
            const k = keys[i];
            if (
              Object.prototype.hasOwnProperty.call(parsed, k) &&
              parsed[k] !== undefined &&
              parsed[k] !== null
            ) {
              hasExplicitCode = true;
              code = String(parsed[k]).trim();
              break;
            }
          }
        }
      } catch (_) {}
    }
    if (code && /^(?:agy|multigravity|antigravity|https?):\/\//i.test(code)) {
      const m = code.match(/[?&](?:pair_code|code)=([A-Za-z0-9_-]+)/i);
      if (m && m[1]) code = m[1].trim();
    }
    return { code, hasExplicitCode };
  }

  const HEADER_RELAY_OUTER_ERROR = "X-Mgy-Relay-Outer-Error";

  function notifyNativePairOutcome(codeInfo, status, extra) {
    if (typeof window.__agyNotifyPairAttemptResult === "function") {
      try {
        const opts = extra && typeof extra === "object" ? extra : {};
        const innerExecuted = opts.innerExecuted !== false;
        const relayOuterError = Boolean(opts.relayOuterError);
        window.__agyNotifyPairAttemptResult({
          code: codeInfo ? codeInfo.code : "",
          hasExplicitCode: Boolean(codeInfo && codeInfo.hasExplicitCode),
          status: innerExecuted && typeof status === "number" ? status : 0,
          gateway_id: opts.gatewayID || "",
          innerExecuted,
          relayOuterError,
          outerStatus: typeof opts.outerStatus === "number" ? opts.outerStatus : 0,
        });
      } catch (_) {}
    }
  }

  async function notifyDirectPairOutcome(codeInfo, response) {
    if (!response || response.redirected ||
        (response.headers && response.headers.get(HEADER_RELAY_OUTER_ERROR) === "1")) return;
    if (!response.ok) {
      notifyNativePairOutcome(codeInfo, response.status, { innerExecuted: true });
      return;
    }
    if (typeof window.__agyNotifyPairAttemptResult !== "function") return;
    try {
      const body = await response.clone().json();
      if (!body.device_id || !body.gateway_id) return;
      notifyNativePairOutcome(codeInfo, response.status, {
        innerExecuted: true,
        gatewayID: body.gateway_id,
      });
    } catch (_) {
      // Never consume an incomplete response or interfere with the caller's copy.
    }
  }

  async function wrapRelayOuterErrorResponse(outerResp) {
    const hdrs = new Headers(outerResp && outerResp.headers ? outerResp.headers : undefined);
    hdrs.set(HEADER_RELAY_OUTER_ERROR, "1");
    let bodyBytes = null;
    if (outerResp && typeof outerResp.arrayBuffer === "function") {
      try {
        bodyBytes = await outerResp.arrayBuffer();
      } catch (_) {}
    } else if (outerResp && typeof outerResp.text === "function") {
      try {
        bodyBytes = await outerResp.text();
      } catch (_) {}
    }
    const st = outerResp && typeof outerResp.status === "number" ? outerResp.status : 502;
    return new Response(st === 204 || st === 304 ? null : bodyBytes, {
      status: st,
      statusText: (outerResp && outerResp.statusText) || "",
      headers: hdrs,
    });
  }

  async function handleEncryptedPairFetch(options) {
    const rawBodyInput = options && typeof options.body === "string" ? options.body : "";
    const codeInfo = extractPairCodeInfoFromBody(rawBodyInput);
    const gwPub = await fetchGatewayPubKey();
    if (!gwPub) {
      try {
        const directResp = await nativeFetch("/api/v1/auth/pair", options);
        await notifyDirectPairOutcome(codeInfo, directResp);
        return directResp;
      } catch (err) {
        notifyNativePairOutcome(codeInfo, 0, { innerExecuted: false });
        throw err;
      }
    }

    const kp = await generateEphemeralKeyPair();
    const shared = await computeSharedSecret(kp.privateKey, gwPub);
    const pairKeyRaw = await hkdfSha256(
      shared,
      PAIR_SALT,
      enc.encode("pair:" + kp.publicKeyB64 + ":" + gwPub)
    );
    const pairAes = await importAesKey(pairKeyRaw);

    let plainBodyStr = rawBodyInput || "{}";
    try {
      const parsed = JSON.parse(plainBodyStr);
      if (!parsed.e2ee_pub) parsed.e2ee_pub = kp.publicKeyB64;
      plainBodyStr = JSON.stringify(parsed);
    } catch (_) {}

    const cipherFrame = await aesEncrypt(
      pairAes,
      enc.encode(plainBodyStr),
      pairFrameAad(kp.publicKeyB64, "c2s")
    );

    let outerResp;
    try {
      outerResp = await nativeFetch("/api/v1/e2ee/pair", {
        method: "POST",
        credentials: "omit",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          client_pub: kp.publicKeyB64,
          ciphertext: b64StdEncode(cipherFrame),
        }),
      });
    } catch (err) {
      notifyNativePairOutcome(codeInfo, 0, {
        innerExecuted: false,
        relayOuterError: true,
        outerStatus: 0,
      });
      throw err;
    }

    if (!outerResp.ok) {
      notifyNativePairOutcome(codeInfo, 0, {
        innerExecuted: false,
        relayOuterError: true,
        outerStatus: outerResp.status,
      });
      return await wrapRelayOuterErrorResponse(outerResp);
    }

    let wrapped;
    try {
      const outerJson = await outerResp.json();
      const respCipher = b64DecodeFlexible(outerJson.ciphertext || "");
      const wrappedPlain = await aesDecrypt(
        pairAes,
        respCipher,
        pairFrameAad(kp.publicKeyB64, "s2c")
      );
      wrapped = JSON.parse(dec.decode(wrappedPlain));
    } catch (err) {
      notifyNativePairOutcome(codeInfo, 0, {
        innerExecuted: false,
        relayOuterError: true,
        outerStatus: outerResp.status,
      });
      throw err;
    }
    const status = wrapped.status || 200;
    const bodyObj = wrapped.body || {};

    if (status === 200 && bodyObj.device_id && bodyObj.e2ee_gateway_pub && bodyObj.e2ee_salt) {
      const devShared = await computeSharedSecret(kp.privateKey, bodyObj.e2ee_gateway_pub);
      const saltBytes = b64DecodeFlexible(bodyObj.e2ee_salt);
      const devKeyRaw = await hkdfSha256(
        devShared,
        saltBytes,
        enc.encode("mgy-e2ee-device-v1:" + bodyObj.device_id)
      );
      saveStoredCreds(bodyObj.device_id, b64UrlEncode(devKeyRaw), bodyObj.device_token || "");
    }

    notifyNativePairOutcome(codeInfo, status, {
      gatewayID: bodyObj.device_id ? bodyObj.gateway_id : "",
      innerExecuted: true,
      relayOuterError: false,
      outerStatus: outerResp.status,
    });
    return new Response(JSON.stringify(bodyObj), {
      status,
      headers: { "Content-Type": "application/json; charset=utf-8" },
    });
  }

  async function serializeFetchBodyBytes(body) {
    if (body == null) return new Uint8Array(0);
    if (typeof body === "string") return enc.encode(body);
    if (body instanceof ArrayBuffer) return new Uint8Array(body);
    if (ArrayBuffer.isView(body)) {
      return new Uint8Array(body.buffer, body.byteOffset, body.byteLength);
    }
    if (body instanceof Blob) {
      return new Uint8Array(await body.arrayBuffer());
    }
    if (body instanceof URLSearchParams) {
      return enc.encode(body.toString());
    }
    if (typeof Response !== "undefined") {
      try {
        return new Uint8Array(await new Response(body).arrayBuffer());
      } catch (_) {}
    }
    return enc.encode(String(body));
  }

  async function normalizeFetchRequest(input, init) {
    const isReq = typeof Request !== "undefined" && input instanceof Request;
    const method = String((init && init.method) || (isReq && input.method) || "GET").toUpperCase();
    const hdrs = new Headers(isReq ? input.headers : undefined);
    if (init && init.headers) {
      new Headers(init.headers).forEach((v, k) => hdrs.set(k, v));
    }
    let bodyBytes = new Uint8Array(0);
    if (init && init.body !== undefined) {
      bodyBytes = await serializeFetchBodyBytes(init.body);
    } else if (isReq && method !== "GET" && method !== "HEAD") {
      try {
        bodyBytes = new Uint8Array(await input.clone().arrayBuffer());
      } catch (_) {}
    }
    const signal = (init && init.signal) || (isReq ? input.signal : undefined);
    const redirect = String((init && init.redirect) || (isReq && input.redirect) || "follow").toLowerCase();
    return { method, headers: hdrs, bodyBytes, signal, redirect };
  }

  async function executeEncryptedRPC(parsedUrl, reqNorm, creds, retriedClockSkew, redirectHops) {
    const method = reqNorm.method || "GET";
    const pathWithQuery = (parsedUrl.pathname || "/") + (parsedUrl.search || "");
    const headersObj = {};
    let hasAuth = false;
    if (reqNorm.headers) {
      reqNorm.headers.forEach((v, k) => {
        if (k.toLowerCase() === "accept-encoding") return;
        if (k.toLowerCase() === "authorization") hasAuth = true;
        headersObj[k] = v;
      });
    }
    if (!hasAuth && creds.bearer) {
      headersObj["Authorization"] = "Bearer " + creds.bearer;
    }

    const bodyBytes = reqNorm.bodyBytes instanceof Uint8Array ? reqNorm.bodyBytes : new Uint8Array(0);
    let plainReqBytes;
    if (serverCaps.has(CAP_REQ_BIN2) || bodyBytes.length > 1024 * 1024) {
      const metaBytes = enc.encode(
        JSON.stringify({
          m: method,
          p: pathWithQuery,
          h: headersObj,
          ts: adjustedTimestampMs(),
          id: generateRequestId(),
        })
      );
      plainReqBytes = new Uint8Array(1 + 4 + metaBytes.length + bodyBytes.length);
      plainReqBytes[0] = 0x01;
      new DataView(plainReqBytes.buffer).setUint32(1, metaBytes.length, false);
      plainReqBytes.set(metaBytes, 5);
      if (bodyBytes.length > 0) plainReqBytes.set(bodyBytes, 5 + metaBytes.length);
    } else {
      const inner = {
        m: method,
        p: pathWithQuery,
        h: headersObj,
        ts: adjustedTimestampMs(),
        id: generateRequestId(),
      };
      if (bodyBytes.length > 0) inner.b = b64StdEncode(bodyBytes);
      plainReqBytes = enc.encode(JSON.stringify(inner));
    }

    const aesKey = await getActiveAesKey(creds.keyB64);
    const encPayload = await aesEncrypt(aesKey, plainReqBytes, frameAad(creds.deviceId, "c2s"));

    const outerResp = await nativeFetch("/api/v1/e2ee/rpc", {
      method: "POST",
      credentials: "omit",
      headers: {
        "Content-Type": "application/octet-stream",
        [HEADER_DEVICE_ID]: creds.deviceId,
        [HEADER_ACCEPT_ENC]: SUPPORTS_DEFLATE_RAW ? "bin2,flate" : "bin2",
      },
      body: encPayload,
      signal: reqNorm.signal,
    });

    observeCaps(outerResp);
    if (outerResp.status !== 200) {
      if (outerResp.status === 503) {
        try {
          const errJson = await outerResp.clone().json();
          if (errJson && errJson.error === "gateway_offline") {
            autoHealOnOffline();
          }
        } catch (_) {}
      }
      if (outerResp.status === 401) {
        if (!retriedClockSkew) {
          try {
            const errJson = await outerResp.clone().json();
            if (
              errJson &&
              errJson.error === "e2ee_replay_clock_skew" &&
              typeof errJson.server_ts_ms === "number" &&
              errJson.server_ts_ms > 0
            ) {
              clockOffsetMs = errJson.server_ts_ms - Date.now();
              return await executeEncryptedRPC(parsedUrl, reqNorm, creds, true);
            }
          } catch (_) {}
        }
        clearStoredCreds();
      }
      return outerResp;
    }

    const encRespBytes = new Uint8Array(await outerResp.arrayBuffer());
    const plainBytes = await aesDecrypt(aesKey, encRespBytes, frameAad(creds.deviceId, "s2c"));
    let status = 200;
    let decodedHeaders = null;
    let respBody = null;

    if (plainBytes.length > 0 && (plainBytes[0] === 0x01 || plainBytes[0] === 0x02)) {
      const unpacked =
        plainBytes[0] === 0x02 ? await inflateRawBytes(plainBytes.subarray(1)) : plainBytes.subarray(1);
      const dv = new DataView(unpacked.buffer, unpacked.byteOffset, unpacked.byteLength);
      const metaLen = dv.getUint32(0, false);
      const meta = JSON.parse(dec.decode(unpacked.subarray(4, 4 + metaLen)));
      status = meta.s || 200;
      decodedHeaders = meta.h || null;
      const bodySlice = unpacked.subarray(4 + metaLen);
      respBody = bodySlice.length > 0 ? bodySlice : null;
    } else {
      const decoded = JSON.parse(dec.decode(plainBytes));
      status = decoded.s || 200;
      decodedHeaders = decoded.h || null;
      respBody = decoded.b ? b64DecodeFlexible(decoded.b) : null;
    }

    const respHeaders = new Headers();
    if (decodedHeaders && typeof decodedHeaders === "object") {
      for (const [k, v] of Object.entries(decodedHeaders)) {
        const lower = k.toLowerCase();
        if (lower === "set-cookie" || lower === "content-length" || lower === "transfer-encoding") continue;
        try {
          respHeaders.set(k, String(v));
        } catch (_) {}
      }
    }
    if (status === 401) {
      const innerPath = parsedUrl?.pathname || "";
      const isUpstreamSubroute = /^\/gateway\/(?:plugins|mcp|oauth|marketplace|desktop|self)(?:\/|$)/.test(innerPath) ||
        /^\/api\/v1\/cockpit(?:\/|$)/.test(innerPath) ||
        /^\/api\/v1\/admin(?:\/|$)/.test(innerPath);
      if (!isUpstreamSubroute) {
        clearStoredCreds();
      }
    }
    if (
      (status === 301 || status === 302 || status === 303 || status === 307 || status === 308) &&
      reqNorm.redirect !== "manual" &&
      (method === "GET" || method === "HEAD") &&
      (redirectHops || 0) < 3
    ) {
      const rawLoc = String(respHeaders.get("Location") || "").trim();
      if (rawLoc && !rawLoc.startsWith("//")) {
        try {
          const nextUrl = new URL(rawLoc, window.location.origin);
          if (
            nextUrl.origin === window.location.origin &&
            nextUrl.pathname.startsWith("/") &&
            !nextUrl.pathname.startsWith("//")
          ) {
            ["thread", "cascade", "gw"].forEach((k) => {
              if (!nextUrl.searchParams.has(k) && parsedUrl.searchParams.has(k)) {
                nextUrl.searchParams.set(k, parsedUrl.searchParams.get(k));
              }
            });
            const followed = await executeEncryptedRPC(
              nextUrl,
              reqNorm,
              creds,
              retriedClockSkew,
              (redirectHops || 0) + 1
            );
            try {
              if (!followed.headers.get("X-Mgy-Final-Url")) {
                followed.headers.set(
                  "X-Mgy-Final-Url",
                  nextUrl.pathname + (nextUrl.search || "") + (nextUrl.hash || "")
                );
              }
            } catch (_) {}
            return followed;
          }
        } catch (_) {}
      }
    }
    return new Response(status === 204 || status === 304 ? null : respBody, {
      status,
      headers: respHeaders,
    });
  }

  function shouldBypassPath(pathname) {
    if (!pathname) return true;
    if (pathname === "/healthz" || pathname.startsWith("/api/v1/e2ee/")) return true;
    if (
      pathname === "/index.html" ||
      pathname === "/admin.css" ||
      pathname === "/admin.js" ||
      pathname === "/style.css" ||
      pathname === "/antigravity-parity.css" ||
      pathname === "/sw.js" ||
      pathname === "/favicon.ico" ||
      pathname === "/mermaid.min.js" ||
      pathname === "/main.js" ||
      pathname === "/jetbox.css" ||
      pathname === "/compiled_tailwind.css" ||
      pathname === "/prism_bundle.js" ||
      pathname === "/diff_worker.js" ||
      pathname === "/audio_processor.js" ||
      pathname === "/icon.png" ||
      pathname.startsWith("/_chatgpt/") ||
      pathname.startsWith("/js/") ||
      pathname.startsWith("/icons/") ||
      pathname.startsWith("/symbols-icons/") ||
      pathname.startsWith("/i18n/") ||
      pathname.startsWith("/manifest")
    ) {
      return true;
    }
    return false;
  }

  const underlyingPairHooked = Boolean(window.fetch && window.fetch.__agyPairHooked);

  // Wrap window.fetch transparently
  const e2eeFetch = async function (input, init) {
    const rawUrl = typeof input === "string" ? input : input && input.url ? input.url : "";
    let parsedUrl = null;
    try {
      parsedUrl = new URL(rawUrl, window.location.origin);
    } catch (_) {
      return nativeFetch(input, init);
    }

    if (parsedUrl.origin !== window.location.origin || shouldBypassPath(parsedUrl.pathname)) {
      const bypassResp = await nativeFetch(input, init);
      if (parsedUrl.origin === window.location.origin && parsedUrl.pathname === "/healthz") {
        observeCaps(bypassResp);
      }
      return bypassResp;
    }

    // Clear E2EE creds on logout/unpair
    if (parsedUrl.pathname === "/api/v1/auth/logout" || parsedUrl.pathname === "/api/v1/auth/unpair") {
      const creds = getStoredCreds();
      if (isRelayOrigin() && creds) {
        try {
          const reqNorm = await normalizeFetchRequest(input, init);
          return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
        } finally {
          clearStoredCreds();
        }
      }
      clearStoredCreds();
      return nativeFetch(input, init);
    }

    // Encrypted pairing on relay origins
    if (parsedUrl.pathname === "/api/v1/auth/pair" && isRelayOrigin()) {
      const reqNorm = await normalizeFetchRequest(input, init);
      const bodyStr = reqNorm.bodyBytes.length > 0 ? dec.decode(reqNorm.bodyBytes) : "{}";
      return await handleEncryptedPairFetch({ ...(init || {}), body: bodyStr });
    }

    const creds = getStoredCreds();
    if (isRelayOrigin() && creds) {
      const reqNorm = await normalizeFetchRequest(input, init);
      return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
    }

    let directPairCodeInfo = null;
    if (!underlyingPairHooked && parsedUrl.pathname === "/api/v1/auth/pair") {
      try {
        const reqClone = typeof Request !== "undefined" && input instanceof Request ? input.clone() : input;
        const reqNorm = await normalizeFetchRequest(reqClone, init);
        const bodyStr = reqNorm.bodyBytes.length > 0 ? dec.decode(reqNorm.bodyBytes) : "{}";
        if (reqNorm.method === "POST") directPairCodeInfo = extractPairCodeInfoFromBody(bodyStr);
      } catch (_) {}
    }

    const resp = await nativeFetch(input, init);
    if (resp && resp.status === 426) {
      forceE2EEOrigin = true;
      if (parsedUrl.pathname === "/api/v1/auth/pair") {
        const reqNorm = await normalizeFetchRequest(input, init);
        const bodyStr = reqNorm.bodyBytes.length > 0 ? dec.decode(reqNorm.bodyBytes) : "{}";
        return await handleEncryptedPairFetch({ ...(init || {}), body: bodyStr });
      }
      if (creds) {
        const reqNorm = await normalizeFetchRequest(input, init);
        return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
      }
    }
    if (directPairCodeInfo) await notifyDirectPairOutcome(directPairCodeInfo, resp);
    return resp;
  };
  e2eeFetch.__agyPairHooked = true;
  window.fetch = e2eeFetch;

  // Transparent E2EE WebSocket wrapper for relay origins
  class E2EEWebSocket extends EventTarget {
    constructor(url, protocols) {
      super();
      this.url = url;
      this.protocol = "";
      this.extensions = "";
      this.bufferedAmount = 0;
      this.binaryType = "blob";
      this.readyState = NativeWebSocket.CONNECTING;
      this.onopen = null;
      this.onmessage = null;
      this.onerror = null;
      this.onclose = null;

      const parsed = new URL(url, window.location.href);
      const creds = getStoredCreds();
      const innerPath = (parsed.pathname || "/") + (parsed.search || "");
      const wsProto = parsed.protocol === "https:" || parsed.protocol === "wss:" ? "wss:" : "ws:";
      const outerUrl = `${wsProto}//${parsed.host}/api/v1/e2ee/ws?d=${encodeURIComponent(creds.deviceId)}`;

      this._creds = creds;
      this._aesPromise = getActiveAesKey(creds.keyB64);
      this._pendingSends = [];
      this._useSeq = serverCaps.has(CAP_WS_SEQ1);
      this._c2sSeq = 0;
      this._s2cSeq = 0;
      this._sendChain = Promise.resolve();
      this._recvChain = Promise.resolve();
      this._raw = new NativeWebSocket(outerUrl);
      this._raw.binaryType = "arraybuffer";

      this._raw.addEventListener("open", () => {
        this._sendChain = this._sendChain.then(async () => {
          try {
            const aesKey = await this._aesPromise;
            this._useSeq = serverCaps.has(CAP_WS_SEQ1);
            const openHeaders = {};
            if (creds.bearer) openHeaders["Authorization"] = "Bearer " + creds.bearer;
            if (protocols) {
              openHeaders["Sec-WebSocket-Protocol"] = Array.isArray(protocols)
                ? protocols.join(", ")
                : String(protocols);
            }
            const openFrame = {
              path: innerPath,
              headers: openHeaders,
              ts: adjustedTimestampMs(),
              id: generateRequestId(),
            };
            if (SUPPORTS_DEFLATE_RAW) openFrame.enc = "flate";
            if (this._useSeq) openFrame.seq = "v1";
            const frame0 = await aesEncrypt(
              aesKey,
              enc.encode(JSON.stringify(openFrame)),
              frameAad(creds.deviceId, "ws-open")
            );
            this._raw.send(frame0);
            this.readyState = NativeWebSocket.OPEN;
            while (this._pendingSends.length > 0) {
              const item = this._pendingSends.shift();
              this._sendEncrypted(item);
            }
            const ev = new Event("open");
            if (typeof this.onopen === "function") this.onopen(ev);
            this.dispatchEvent(ev);
          } catch (err) {
            this.close(1008, "e2ee_open_failed");
          }
        });
      });

      this._raw.addEventListener("message", (ev) => {
        const rawData = ev.data;
        this._recvChain = this._recvChain.then(async () => {
          let seq = 0;
          try {
            const aesKey = await this._aesPromise;
            let buf;
            if (rawData instanceof ArrayBuffer) {
              buf = new Uint8Array(rawData);
            } else if (rawData instanceof Blob) {
              buf = new Uint8Array(await rawData.arrayBuffer());
            } else {
              return;
            }
            seq = this._s2cSeq++;
            const aad = this._useSeq
              ? frameSeqAad(creds.deviceId, "ws-s2c", seq)
              : frameAad(creds.deviceId, "ws-s2c");
            const plain = await aesDecrypt(aesKey, buf, aad);
            if (!plain || plain.length < 1) return;
            const headerByte = plain[0];
            const isCompressed = (headerByte & 0x80) !== 0;
            const msgType = headerByte & 0x7f;
            const rawPayload = plain.slice(1);
            const payload = isCompressed ? await inflateRawBytes(rawPayload) : rawPayload;
            let outData;
            if (msgType === 1) {
              outData = dec.decode(payload);
            } else if (this.binaryType === "arraybuffer") {
              outData = payload.buffer.slice(payload.byteOffset, payload.byteOffset + payload.byteLength);
            } else {
              outData = new Blob([payload]);
            }
            const msgEv = new MessageEvent("message", { data: outData });
            if (typeof this.onmessage === "function") this.onmessage(msgEv);
            this.dispatchEvent(msgEv);
          } catch (_) {
            if (this._useSeq && seq === 0) {
              serverCaps.delete(CAP_WS_SEQ1);
            }
            this.close(1008, "e2ee_decrypt_failed");
          }
        });
      });

      this._raw.addEventListener("error", (ev) => {
        if (typeof this.onerror === "function") this.onerror(ev);
        this.dispatchEvent(new Event("error"));
      });

      this._raw.addEventListener("close", (ev) => {
        if (ev && typeof ev.reason === "string" && ev.reason.startsWith("e2ee_replay_clock_skew:")) {
          const parsedTs = parseInt(ev.reason.slice("e2ee_replay_clock_skew:".length), 10);
          if (Number.isFinite(parsedTs) && parsedTs > 0) {
            clockOffsetMs = parsedTs - Date.now();
          }
        }
        this.readyState = NativeWebSocket.CLOSED;
        const closeEv = new CloseEvent("close", {
          code: ev.code,
          reason: ev.reason,
          wasClean: ev.wasClean,
        });
        if (typeof this.onclose === "function") this.onclose(closeEv);
        this.dispatchEvent(closeEv);
      });
    }

    send(data) {
      if (typeof window.__MGY_ON_WS_SEND__ === "function") {
        try {
          const nextData = window.__MGY_ON_WS_SEND__(this.url, data, this);
          if (typeof nextData === "string" && typeof data === "string") {
            data = nextData;
          }
        } catch (_) {}
      }
      if (this.readyState !== NativeWebSocket.OPEN) {
        this._pendingSends.push(data);
        return;
      }
      this._sendEncrypted(data);
    }

    _sendEncrypted(data) {
      this._sendChain = this._sendChain.then(async () => {
        try {
          const aesKey = await this._aesPromise;
          let msgType = 1;
          let payload;
          if (typeof data === "string") {
            msgType = 1;
            payload = enc.encode(data);
          } else if (data instanceof ArrayBuffer) {
            msgType = 2;
            payload = new Uint8Array(data);
          } else if (ArrayBuffer.isView(data)) {
            msgType = 2;
            payload = new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
          } else if (data instanceof Blob) {
            msgType = 2;
            payload = new Uint8Array(await data.arrayBuffer());
          } else {
            msgType = 1;
            payload = enc.encode(String(data));
          }
          const buf = new Uint8Array(1 + payload.length);
          buf[0] = msgType;
          buf.set(payload, 1);
          const seq = this._c2sSeq++;
          const aad = this._useSeq
            ? frameSeqAad(this._creds.deviceId, "ws-c2s", seq)
            : frameAad(this._creds.deviceId, "ws-c2s");
          const frame = await aesEncrypt(aesKey, buf, aad);
          this._raw.send(frame);
        } catch (_) {}
      });
    }

    close(code, reason) {
      this.readyState = NativeWebSocket.CLOSING;
      try {
        this._raw.close(code, reason);
      } catch (_) {}
    }
  }

  E2EEWebSocket.CONNECTING = NativeWebSocket.CONNECTING;
  E2EEWebSocket.OPEN = NativeWebSocket.OPEN;
  E2EEWebSocket.CLOSING = NativeWebSocket.CLOSING;
  E2EEWebSocket.CLOSED = NativeWebSocket.CLOSED;

  window.WebSocket = function (url, protocols) {
    try {
      const parsed = new URL(url, window.location.href);
      const creds = getStoredCreds();
      if (
        creds &&
        parsed.host === window.location.host &&
        !parsed.pathname.startsWith("/api/v1/e2ee/") &&
        isRelayOrigin()
      ) {
        return new E2EEWebSocket(url, protocols);
      }
    } catch (_) {}
    return protocols !== undefined ? new NativeWebSocket(url, protocols) : new NativeWebSocket(url);
  };
  window.WebSocket.CONNECTING = NativeWebSocket.CONNECTING;
  window.WebSocket.OPEN = NativeWebSocket.OPEN;
  window.WebSocket.CLOSING = NativeWebSocket.CLOSING;
  window.WebSocket.CLOSED = NativeWebSocket.CLOSED;
  window.WebSocket.prototype = NativeWebSocket.prototype;

  function finalizeRelayInitialCascadeConsumed(cid, liveParams, entryParams) {
    window.__MGY_INITIAL_CASCADE_CONSUMED__ = cid;
    if (liveParams && liveParams.has("cascade")) {
      liveParams.delete("cascade");
      const nextSearch = liveParams.toString();
      const nextUrl =
        String(window.location.pathname || "/") +
        (nextSearch ? "?" + nextSearch : "") +
        String(window.location.hash || "");
      try {
        window.history.replaceState(window.history.state, "", nextUrl);
      } catch (_) {}
    }
    if (typeof window.__MGY_ENTRY_SEARCH__ === "string" && entryParams && entryParams.has("cascade")) {
      entryParams.delete("cascade");
      const nextEntry = entryParams.toString();
      window.__MGY_ENTRY_SEARCH__ = nextEntry ? "?" + nextEntry : "";
    }
  }

  function consumeRelayInitialCascade(attempt) {
    if (window.__MGY_INITIAL_CASCADE_CONSUMED__ || window.__MGY_INITIAL_CASCADE_INFLIGHT__) return;
    let cid = "";
    const nextAttempt = (attempt || 0) + 1;
    const scheduleRetry = () => {
      window.__MGY_INITIAL_CASCADE_INFLIGHT__ = false;
      if (nextAttempt <= 40) {
        setTimeout(() => consumeRelayInitialCascade(nextAttempt), 120);
      }
    };
    try {
      const liveParams = new URLSearchParams(String(window.location.search || ""));
      const entryParams = new URLSearchParams(
        typeof window.__MGY_ENTRY_SEARCH__ === "string" ? window.__MGY_ENTRY_SEARCH__ : ""
      );
      cid = String(liveParams.get("cascade") || entryParams.get("cascade") || "").trim();
      if (!cid) return;
      if (typeof window.__agyOpenCascade !== "function") {
        scheduleRetry();
        return;
      }
      window.__MGY_INITIAL_CASCADE_INFLIGHT__ = true;
      let res;
      try {
        res = window.__agyOpenCascade(cid);
      } catch (_) {
        scheduleRetry();
        return;
      }
      if (res === false || res === "PENDING") {
        scheduleRetry();
        return;
      }
      if (res && (typeof res === "object" || typeof res === "function") && typeof res.then === "function") {
        res.then(
          (ok) => {
            window.__MGY_INITIAL_CASCADE_INFLIGHT__ = false;
            if (ok === false || ok === "PENDING") {
              scheduleRetry();
              return;
            }
            finalizeRelayInitialCascadeConsumed(cid, liveParams, entryParams);
          },
          () => {
            scheduleRetry();
          }
        );
        return;
      }
      window.__MGY_INITIAL_CASCADE_INFLIGHT__ = false;
      finalizeRelayInitialCascadeConsumed(cid, liveParams, entryParams);
    } catch (_) {
      window.__MGY_INITIAL_CASCADE_INFLIGHT__ = false;
    }
  }

  if (typeof document !== "undefined") {
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", () => consumeRelayInitialCascade(0), { once: true });
    } else {
      setTimeout(() => consumeRelayInitialCascade(0), 0);
    }
  }

  window.__MGY_E2EE__ = {
    getCreds: getStoredCreds,
    clearCreds: clearStoredCreds,
    syncSW: syncCredsToSW,
    isRelayOrigin: isRelayOrigin,
    enableRelayOrigin: () => {
      forceE2EEOrigin = true;
    },
    autoHealOnOffline: autoHealOnOffline,
    getOfficialPortalOrigin: getOfficialPortalOrigin,
    tryPortalSSO: tryPortalSSO,
    syncCredsToPortal: syncCredsToPortal,
    isPortalRedirecting: () => portalRedirecting,
    consumeInitialCascade: () => consumeRelayInitialCascade(0),
    E2EEWebSocket: E2EEWebSocket,
  };
})();
