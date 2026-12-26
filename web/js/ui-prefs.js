(function (global) {
  "use strict";

  var STORAGE_KEY_PREFS = "mgy_ui_prefs_v1";
  var STORAGE_KEY_THEME = "mgy_ui_theme_v1";
  var STORAGE_KEY_AG_LIVE_THEME = "mgy_ag_live_theme_v1";
  var STORAGE_KEY_THEME_EXPLICIT = "mgy_ui_theme_explicit_v1";
  var STORAGE_KEY_LANGUAGE = "antigravity_language";
  var COOKIE_LANGUAGE = "mgy_lang";

  var DEFAULT_CORNER_RADIUS = 18;
  var MIN_CORNER_RADIUS = 0;
  var MAX_CORNER_RADIUS = 32;
  var DEFAULT_DISMISS_MINUTES = 30;
  var MIN_DISMISS_MINUTES = -1;
  var MAX_DISMISS_MINUTES = 1440;
  var DEFAULT_CONVERSATION_WIDTH = "48rem";

  var state = {
    globalCornerRadius: DEFAULT_CORNER_RADIUS,
    sendMessageShortcut: "",
    conversationWidth: DEFAULT_CONVERSATION_WIDTH,
    completedTaskDismissMinutes: DEFAULT_DISMISS_MINUTES,
    appTheme: "system",
    resolvedTheme: "light",
    appLanguage: "system",
    language: "auto",
    initialized: false,
  };

  var subscribers = [];
  var mediaQueryList = null;
  var mediaListenerBound = false;
  var storageListenerBound = false;

  function getDoc() {
    return typeof document !== "undefined" && document ? document : null;
  }

  function getStorage() {
    try {
      if (global && global.localStorage) return global.localStorage;
      if (typeof localStorage !== "undefined" && localStorage) return localStorage;
    } catch (_) {}
    return null;
  }

  function safeGetStorageItem(key) {
    var st = getStorage();
    if (!st || typeof st.getItem !== "function") return null;
    try {
      return st.getItem(key);
    } catch (_) {
      return null;
    }
  }

  function safeSetStorageItem(key, val) {
    var st = getStorage();
    if (!st || typeof st.setItem !== "function") return;
    try {
      st.setItem(key, String(val));
    } catch (_) {}
  }

  function safeRemoveStorageItem(key) {
    var st = getStorage();
    if (!st || typeof st.removeItem !== "function") return;
    try {
      st.removeItem(key);
    } catch (_) {}
  }

  function clampCornerRadius(raw) {
    var n = Number(raw);
    if (!Number.isFinite(n)) return DEFAULT_CORNER_RADIUS;
    return Math.max(MIN_CORNER_RADIUS, Math.min(MAX_CORNER_RADIUS, Math.round(n)));
  }

  function clampDismissMinutes(raw) {
    var n = Number(raw);
    if (!Number.isFinite(n)) return DEFAULT_DISMISS_MINUTES;
    return Math.max(MIN_DISMISS_MINUTES, Math.min(MAX_DISMISS_MINUTES, Math.round(n)));
  }

  function normalizeShortcut(raw) {
    var s = String(raw == null ? "" : raw).trim().toLowerCase();
    if (s === "enter") return "enter";
    if (s === "modenter") return "modEnter";
    return "";
  }

  function normalizeConversationWidth(raw) {
    var s = String(raw == null ? "" : raw).trim().toLowerCase();
    if (s === "40rem" || s === "2" || s === "compact") return "40rem";
    if (s === "48rem" || s === "1" || s === "standard" || s === "default") return "48rem";
    if (s === "60rem" || s === "3" || s === "wide") return "60rem";
    if (s === "100%" || s === "4" || s === "full") return "100%";
    return "";
  }

  function normalizeThemeMode(raw) {
    var s = String(raw == null ? "" : raw).trim().toLowerCase();
    if (s === "dark" || s === "nord") return "dark";
    if (s === "light") return "light";
    return "system";
  }

  function normalizeUILanguage(raw) {
    var s = String(raw == null ? "" : raw).trim().replace(/_/g, "-");
    var low = s.toLowerCase();
    if (!low || low === "auto" || low === "system") return "auto";
    if (low === "zh-hant" || low.indexOf("zh-hant-") === 0 || low === "zh-tw" || low === "zh-hk" || low === "zh-mo") {
      return "zh-Hant";
    }
    if (low === "zh" || low === "zh-cn" || low.indexOf("zh-hans") === 0) return "zh";
    if (low === "en" || low.indexOf("en-") === 0) return "en";
    if (low === "ja" || low.indexOf("ja-") === 0) return "ja";
    if (low === "tr" || low.indexOf("tr-") === 0) return "tr";
    return "auto";
  }

  function uiLangToAppLanguage(uiLang) {
    var norm = normalizeUILanguage(uiLang);
    if (norm === "auto") return "system";
    if (norm === "zh") return "zh-CN";
    return norm;
  }

  function appLanguageToUILang(appLang) {
    return normalizeUILanguage(appLang);
  }

  function computeRadiusTiers(raw) {
    var r = clampCornerRadius(raw);
    if (r === 0) {
      return {
        radius: 0,
        base: "0px",
        field: "0px",
        card: "0px",
        panel: "0px",
        micro: "0px",
        shell: "0px",
      };
    }
    var micro = Math.min(8, Math.max(4, Math.round(r * 0.45)));
    var panel = r + 3;
    var shell = Math.min(42, panel + Math.min(9, Math.max(4, Math.round(r * 0.45))));
    return {
      radius: r,
      base: r + "px",
      field: r + "px",
      card: r + 1 + "px",
      panel: panel + "px",
      micro: micro + "px",
      shell: shell + "px",
    };
  }

  function setStyleProp(styleObj, prop, val) {
    if (!styleObj) return;
    if (typeof styleObj.setProperty === "function") {
      styleObj.setProperty(prop, val);
    } else {
      styleObj[prop] = val;
    }
  }

  function readStoredPrefsObject() {
    var raw = safeGetStorageItem(STORAGE_KEY_PREFS);
    if (!raw) return {};
    try {
      var parsed = JSON.parse(raw);
      return parsed && typeof parsed === "object" ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  function writeStoredPrefsObject(patch) {
    var cur = readStoredPrefsObject();
    var next = Object.assign({}, cur, patch || {});
    safeSetStorageItem(STORAGE_KEY_PREFS, JSON.stringify(next));
    return next;
  }

  function snapshot() {
    return {
      globalCornerRadius: state.globalCornerRadius,
      sendMessageShortcut: state.sendMessageShortcut,
      completedTaskDismissMinutes: state.completedTaskDismissMinutes,
      appTheme: state.appTheme,
      resolvedTheme: state.resolvedTheme,
      appLanguage: state.appLanguage,
      language: state.language,
    };
  }

  function notifySubscribers(reason) {
    var snap = snapshot();
    for (var i = 0; i < subscribers.length; i++) {
      try {
        subscribers[i](snap, reason || "update");
      } catch (_) {}
    }
  }

  function applyRadius(raw, options) {
    var opts = options || {};
    var tiers = computeRadiusTiers(raw);
    state.globalCornerRadius = tiers.radius;

    var doc = getDoc();
    var root = doc && doc.documentElement;
    if (root && root.style) {
      setStyleProp(root.style, "--agy-radius-base", tiers.base);
      setStyleProp(root.style, "--agy-radius-field", tiers.field);
      setStyleProp(root.style, "--agy-radius-card", tiers.card);
      setStyleProp(root.style, "--agy-radius-panel", tiers.panel);
      setStyleProp(root.style, "--agy-radius-micro", tiers.micro);
      setStyleProp(root.style, "--agy-radius-shell", tiers.shell);
    }

    if (!opts.skipStorage) {
      writeStoredPrefsObject({ globalCornerRadius: tiers.radius });
    }
    if (!opts.silent) {
      notifySubscribers("radius");
    }
    return tiers;
  }

  function applyConversationWidth(raw, options) {
    var opts = options || {};
    var norm = normalizeConversationWidth(raw) || DEFAULT_CONVERSATION_WIDTH;
    state.conversationWidth = norm;
    var doc = getDoc();
    var root = doc && doc.documentElement;
    if (root && root.style) {
      setStyleProp(root.style, "--max-conversation-width", norm);
    }
    if (!opts.skipStorage) {
      writeStoredPrefsObject({ conversationWidth: norm });
    }
    if (!opts.silent) {
      notifySubscribers("conversationWidth");
    }
    return norm;
  }

  function detectSystemDark() {
    try {
      var mm = (global && typeof global.matchMedia === "function" && global.matchMedia) ||
        (typeof matchMedia === "function" ? matchMedia : null);
      if (mm) {
        var mql = mm.call(global, "(prefers-color-scheme: dark)");
        return Boolean(mql && mql.matches);
      }
    } catch (_) {}
    return false;
  }

  function ensureSystemThemeListener() {
    if (mediaListenerBound) return;
    try {
      var mm = (global && typeof global.matchMedia === "function" && global.matchMedia) ||
        (typeof matchMedia === "function" ? matchMedia : null);
      if (!mm) return;
      mediaQueryList = mm.call(global, "(prefers-color-scheme: dark)");
      if (!mediaQueryList) return;
      var onChange = function () {
        if (state.appTheme === "system") {
          applyTheme("system", { skipStorage: true });
        }
      };
      if (typeof mediaQueryList.addEventListener === "function") {
        mediaQueryList.addEventListener("change", onChange);
        mediaListenerBound = true;
      } else if (typeof mediaQueryList.addListener === "function") {
        mediaQueryList.addListener(onChange);
        mediaListenerBound = true;
      }
    } catch (_) {}
  }

  function applyTheme(mode, options) {
    var opts = options || {};
    var normMode = normalizeThemeMode(mode);
    var resolved = normMode === "system" ? (detectSystemDark() ? "dark" : "light") : normMode;
    var isDark = resolved === "dark";

    state.appTheme = normMode;
    state.resolvedTheme = resolved;

    if (normMode === "system") {
      ensureSystemThemeListener();
    }

    var doc = getDoc();
    var root = doc && doc.documentElement;
    if (root) {
      if (typeof root.setAttribute === "function") {
        root.setAttribute("data-theme", resolved);
        root.setAttribute("data-theme-mode", normMode);
      }
      if (root.classList) {
        if (isDark) {
          if (typeof root.classList.add === "function") root.classList.add("dark");
        } else if (typeof root.classList.remove === "function") {
          root.classList.remove("dark");
        }
      }
      if (root.style) {
        root.style.colorScheme = resolved;
        setStyleProp(root.style, "color-scheme", resolved);
      }
    }
    syncThemeColorMeta(doc, resolved, normMode);

    if (!opts.skipStorage) {
      safeSetStorageItem(STORAGE_KEY_THEME, normMode);
    }
    if (!opts.silent) {
      notifySubscribers("theme");
    }
    return { mode: normMode, resolved: resolved };
  }

  function syncThemeColorMeta(doc, resolved, mode) {
    if (!doc) return;
    try {
      var lightColor = "#fafafa";
      var darkColor = "#131c2e";
      var targetColor = resolved === "dark" ? darkColor : lightColor;
      var metas = typeof doc.querySelectorAll === "function"
        ? doc.querySelectorAll('meta[name="theme-color"]')
        : [];
      if (metas && metas.length > 0) {
        for (var i = 0; i < metas.length; i++) {
          var m = metas[i];
          if (!m || typeof m.setAttribute !== "function") continue;
          var media = typeof m.getAttribute === "function"
            ? String(m.getAttribute("media") || "").toLowerCase()
            : "";
          if (mode === "system" && media.indexOf("prefers-color-scheme") >= 0) {
            m.setAttribute("content", media.indexOf("dark") >= 0 ? darkColor : lightColor);
          } else {
            m.setAttribute("content", targetColor);
          }
        }
        return;
      }
      if (doc.head && typeof doc.createElement === "function" && typeof doc.head.appendChild === "function") {
        var meta = doc.createElement("meta");
        meta.setAttribute("name", "theme-color");
        meta.setAttribute("content", targetColor);
        doc.head.appendChild(meta);
      }
    } catch (_) {}
  }

  function readCookieValue(name) {
    var doc = getDoc();
    if (!doc || typeof doc.cookie !== "string" || !doc.cookie) return "";
    var parts = doc.cookie.split(";");
    for (var i = 0; i < parts.length; i++) {
      var seg = parts[i].trim();
      if (seg.indexOf(name + "=") === 0) {
        var rawVal = seg.slice(name.length + 1).trim();
        try {
          return decodeURIComponent(rawVal);
        } catch (_) {
          return rawVal;
        }
      }
    }
    return "";
  }

  function getLanguage() {
    var cookieLang = readCookieValue(COOKIE_LANGUAGE);
    if (cookieLang) {
      var normCookie = normalizeUILanguage(cookieLang);
      if (normCookie !== "auto") return normCookie;
    }
    var storedLang = safeGetStorageItem(STORAGE_KEY_LANGUAGE);
    if (storedLang) {
      return appLanguageToUILang(storedLang);
    }
    if (state.language && state.language !== "auto") {
      return state.language;
    }
    return "auto";
  }

  function getFetch() {
    if (global && typeof global.fetch === "function") return global.fetch.bind(global);
    if (typeof fetch === "function") return fetch;
    return null;
  }

  function applyLanguage(lang, options) {
    var opts = options || {};
    var uiLang = normalizeUILanguage(lang);
    var appLang = uiLangToAppLanguage(uiLang);
    state.language = uiLang;
    state.appLanguage = appLang;

    var doc = getDoc();
    if (doc) {
      try {
        if (uiLang === "auto") {
          doc.cookie = COOKIE_LANGUAGE + "=; Path=/; Max-Age=0; SameSite=Lax";
        } else {
          doc.cookie = COOKIE_LANGUAGE + "=" + uiLang + "; Path=/; Max-Age=31536000; SameSite=Lax";
        }
      } catch (_) {}
    }

    if (!opts.skipStorage) {
      if (uiLang === "auto") {
        safeRemoveStorageItem(STORAGE_KEY_LANGUAGE);
      } else {
        safeSetStorageItem(STORAGE_KEY_LANGUAGE, appLang);
      }
    }

    var remotePromise = Promise.resolve({ ok: true, language: uiLang, appLanguage: appLang });
    if (!opts.skipRemote) {
      var fn = getFetch();
      if (fn) {
        remotePromise = Promise.resolve()
          .then(function () {
            return fn("/gateway/ui-preferences", {
              method: "POST",
              credentials: "same-origin",
              keepalive: true,
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ appLanguage: appLang }),
            });
          })
          .then(function (res) {
            if (!res || !res.ok) {
              return {
                ok: false,
                status: res ? res.status : 0,
                error: "HTTP " + (res ? res.status : 0),
                language: uiLang,
                appLanguage: appLang,
              };
            }
            return { ok: true, language: uiLang, appLanguage: appLang };
          })
          .catch(function (err) {
            return {
              ok: false,
              error: (err && err.message) || "Failed to persist language",
              language: uiLang,
              appLanguage: appLang,
            };
          });
      }
    }

    if (!opts.silent) {
      notifySubscribers("language");
    }

    if (opts.reload && global && global.location && typeof global.location.replace === "function") {
      try {
        var u = new URL(global.location.href);
        u.searchParams.delete("lang");
        global.location.replace(u.toString());
      } catch (_) {}
    }

    return remotePromise;
  }

  function readEffectiveLocalThemeMode() {
    var explicit = safeGetStorageItem(STORAGE_KEY_THEME_EXPLICIT) === "1";
    var storedTheme = safeGetStorageItem(STORAGE_KEY_THEME);
    if (explicit && storedTheme) {
      return normalizeThemeMode(storedTheme);
    }
    var agLive = String(safeGetStorageItem(STORAGE_KEY_AG_LIVE_THEME) || "").trim().toLowerCase();
    if (agLive === "dark" || agLive === "light") {
      var sysResolved = detectSystemDark() ? "dark" : "light";
      return agLive === sysResolved ? "system" : agLive;
    }
    return storedTheme ? normalizeThemeMode(storedTheme) : "system";
  }

  function applyLocalCacheSync() {
    var storedPrefs = readStoredPrefsObject();
    var initialRadius = typeof storedPrefs.globalCornerRadius === "number" && Number.isFinite(storedPrefs.globalCornerRadius)
      ? storedPrefs.globalCornerRadius
      : DEFAULT_CORNER_RADIUS;
    if (typeof storedPrefs.sendMessageShortcut === "string") {
      state.sendMessageShortcut = normalizeShortcut(storedPrefs.sendMessageShortcut);
    }
    var initialWidth = typeof storedPrefs.conversationWidth === "string"
      ? (normalizeConversationWidth(storedPrefs.conversationWidth) || DEFAULT_CONVERSATION_WIDTH)
      : DEFAULT_CONVERSATION_WIDTH;
    applyConversationWidth(initialWidth, { skipStorage: true, silent: true });
    if (typeof storedPrefs.completedTaskDismissMinutes === "number" && Number.isFinite(storedPrefs.completedTaskDismissMinutes)) {
      state.completedTaskDismissMinutes = clampDismissMinutes(storedPrefs.completedTaskDismissMinutes);
    }
    applyRadius(initialRadius, { skipStorage: true, silent: true });

    applyTheme(readEffectiveLocalThemeMode(), { skipStorage: true, silent: true });

    var detectedLang = getLanguage();
    state.language = detectedLang;
    state.appLanguage = uiLangToAppLanguage(detectedLang);
  }

  function bindStorageSync() {
    if (storageListenerBound || !global || typeof global.addEventListener !== "function") return;
    storageListenerBound = true;
    global.addEventListener("storage", function (ev) {
      if (!ev || !ev.key) {
        applyLocalCacheSync();
        notifySubscribers("storage");
        return;
      }
      if (ev.key === STORAGE_KEY_PREFS) {
        var obj = readStoredPrefsObject();
        if (typeof obj.globalCornerRadius === "number") {
          applyRadius(obj.globalCornerRadius, { skipStorage: true, silent: true });
        }
        if (typeof obj.sendMessageShortcut === "string") {
          state.sendMessageShortcut = normalizeShortcut(obj.sendMessageShortcut);
        }
        if (typeof obj.conversationWidth === "string") {
          applyConversationWidth(obj.conversationWidth, { skipStorage: true, silent: true });
        }
        if (typeof obj.completedTaskDismissMinutes === "number") {
          state.completedTaskDismissMinutes = clampDismissMinutes(obj.completedTaskDismissMinutes);
        }
        notifySubscribers("storage:prefs");
      } else if (ev.key === STORAGE_KEY_THEME || ev.key === STORAGE_KEY_AG_LIVE_THEME || ev.key === STORAGE_KEY_THEME_EXPLICIT) {
        applyTheme(readEffectiveLocalThemeMode(), { skipStorage: true, silent: true });
        notifySubscribers("storage:theme");
      } else if (ev.key === STORAGE_KEY_LANGUAGE) {
        var nextUi = ev.newValue ? appLanguageToUILang(ev.newValue) : "auto";
        state.language = nextUi;
        state.appLanguage = uiLangToAppLanguage(nextUi);
        notifySubscribers("storage:language");
      }
    });
  }

  function applyRemoteUIPrefsData(d) {
    if (!d || typeof d !== "object") return false;
    var changed = false;
    var storagePatch = {};
    if (typeof d.globalCornerRadius === "number" && Number.isFinite(d.globalCornerRadius)) {
      var r = clampCornerRadius(d.globalCornerRadius);
      storagePatch.globalCornerRadius = r;
      if (r !== state.globalCornerRadius) changed = true;
      applyRadius(r, { skipStorage: true, silent: true });
    }
    if (typeof d.sendMessageShortcut === "string") {
      var sc = normalizeShortcut(d.sendMessageShortcut);
      storagePatch.sendMessageShortcut = sc;
      if (sc !== state.sendMessageShortcut) {
        state.sendMessageShortcut = sc;
        changed = true;
      }
    }
    if (typeof d.conversationWidth === "string") {
      var cw = normalizeConversationWidth(d.conversationWidth);
      if (cw) {
        storagePatch.conversationWidth = cw;
        if (cw !== state.conversationWidth) changed = true;
        applyConversationWidth(cw, { skipStorage: true, silent: true });
      }
    }
    if (typeof d.completedTaskDismissMinutes === "number" && Number.isFinite(d.completedTaskDismissMinutes)) {
      var dm = clampDismissMinutes(d.completedTaskDismissMinutes);
      storagePatch.completedTaskDismissMinutes = dm;
      if (dm !== state.completedTaskDismissMinutes) {
        state.completedTaskDismissMinutes = dm;
        changed = true;
      }
    }
    if (Object.keys(storagePatch).length > 0) {
      writeStoredPrefsObject(storagePatch);
    }
    return changed;
  }

  function applyRemoteUIPreferencesData(d) {
    if (!d || typeof d !== "object") return false;
    var changed = false;
    var hasRemoteTimestamp = typeof d.updatedAtMs === "number" && d.updatedAtMs > 0;
    var agLive = String(safeGetStorageItem(STORAGE_KEY_AG_LIVE_THEME) || "").trim().toLowerCase();
    var hasDeviceAgTheme = agLive === "dark" || agLive === "light";
    if (typeof d.appTheme === "string" && !hasDeviceAgTheme && (hasRemoteTimestamp || !safeGetStorageItem(STORAGE_KEY_THEME))) {
      var nextTheme = normalizeThemeMode(d.appTheme);
      if (nextTheme !== state.appTheme) changed = true;
      applyTheme(nextTheme, { skipStorage: false, silent: true });
    }
    if (typeof d.appLanguage === "string") {
      var nextAppLang = uiLangToAppLanguage(appLanguageToUILang(d.appLanguage));
      var cookieLang = readCookieValue(COOKIE_LANGUAGE);
      if (!cookieLang && hasRemoteTimestamp) {
        var nextUiLang = appLanguageToUILang(nextAppLang);
        if (nextUiLang !== state.language || nextAppLang !== state.appLanguage) {
          state.language = nextUiLang;
          state.appLanguage = nextAppLang;
          if (nextUiLang === "auto") {
            safeRemoveStorageItem(STORAGE_KEY_LANGUAGE);
          } else {
            safeSetStorageItem(STORAGE_KEY_LANGUAGE, nextAppLang);
          }
          changed = true;
        }
      }
    }
    return changed;
  }

  function init(options) {
    var opts = options || {};
    applyLocalCacheSync();
    bindStorageSync();
    state.initialized = true;

    if (typeof opts.onChange === "function") {
      subscribe(opts.onChange);
    }

    if (opts.skipRemote) {
      return Promise.resolve(snapshot());
    }

    var fn = getFetch();
    if (!fn) {
      return Promise.resolve(snapshot());
    }

    var p1 = Promise.resolve()
      .then(function () {
        return fn("/gateway/ui-prefs", {
          method: "GET",
          cache: "no-store",
          credentials: "same-origin",
        });
      })
      .then(function (res) {
        return res && res.ok ? res.json() : null;
      })
      .then(function (data) {
        return applyRemoteUIPrefsData(data);
      })
      .catch(function () {
        return false;
      });

    var p2 = Promise.resolve()
      .then(function () {
        return fn("/gateway/ui-preferences", {
          method: "GET",
          cache: "no-store",
          credentials: "same-origin",
        });
      })
      .then(function (res) {
        return res && res.ok ? res.json() : null;
      })
      .then(function (data) {
        return applyRemoteUIPreferencesData(data);
      })
      .catch(function () {
        return false;
      });

    return Promise.all([p1, p2]).then(function (flags) {
      if (flags[0] || flags[1]) {
        notifySubscribers("remote");
      }
      return snapshot();
    });
  }

  function savePrefs(patch, options) {
    var opts = options || {};
    var body = {};
    var prev = snapshot();
    var prevStored = readStoredPrefsObject();

    if (patch && typeof patch === "object") {
      if (patch.globalCornerRadius !== undefined) {
        var r = clampCornerRadius(patch.globalCornerRadius);
        body.globalCornerRadius = r;
        applyRadius(r, { silent: true });
      }
      if (patch.sendMessageShortcut !== undefined) {
        var sc = normalizeShortcut(patch.sendMessageShortcut);
        body.sendMessageShortcut = sc;
        state.sendMessageShortcut = sc;
        writeStoredPrefsObject({ sendMessageShortcut: sc });
      }
      if (patch.conversationWidth !== undefined) {
        var cw = normalizeConversationWidth(patch.conversationWidth) || DEFAULT_CONVERSATION_WIDTH;
        body.conversationWidth = cw;
        applyConversationWidth(cw, { silent: true });
      }
      if (patch.completedTaskDismissMinutes !== undefined) {
        var dm = clampDismissMinutes(patch.completedTaskDismissMinutes);
        body.completedTaskDismissMinutes = dm;
        state.completedTaskDismissMinutes = dm;
        writeStoredPrefsObject({ completedTaskDismissMinutes: dm });
      }
    }
    notifySubscribers("optimistic:prefs");

    var fn = getFetch();
    if (!fn) {
      return Promise.resolve({ ok: true, data: snapshot() });
    }

    return Promise.resolve()
      .then(function () {
        return fn("/gateway/ui-prefs", {
          method: opts.method || "PUT",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        });
      })
      .then(function (res) {
        if (!res || !res.ok) {
          return Promise.resolve(res && typeof res.json === "function" ? res.json().catch(function () { return {}; }) : {}).then(function (errData) {
            var msg = (errData && (errData.error || errData.message)) || ("HTTP " + (res ? res.status : 0));
            var err = new Error(msg);
            err.status = res ? res.status : 0;
            throw err;
          });
        }
        return typeof res.json === "function" ? res.json().catch(function () { return null; }) : null;
      })
      .then(function (updated) {
        if (updated && typeof updated === "object") {
          applyRemoteUIPrefsData(updated);
          notifySubscribers("saved:prefs");
        }
        return { ok: true, data: updated || snapshot() };
      })
      .catch(function (err) {
        state.sendMessageShortcut = prev.sendMessageShortcut;
        state.completedTaskDismissMinutes = prev.completedTaskDismissMinutes;
        safeSetStorageItem(STORAGE_KEY_PREFS, JSON.stringify(prevStored));
        applyRadius(prev.globalCornerRadius, { skipStorage: true, silent: true });
        applyConversationWidth(prev.conversationWidth, { skipStorage: true, silent: true });
        notifySubscribers("rollback:prefs");
        if (opts.throwOnError) throw err;
        return {
          ok: false,
          status: (err && err.status) || 0,
          error: (err && err.message) || "Failed to save UI preferences",
          cause: err,
        };
      });
  }

  function savePreferences(patch, options) {
    var opts = options || {};
    var body = Object.assign({}, patch || {});
    var prev = snapshot();

    if (body.appTheme !== undefined) {
      var normTheme = normalizeThemeMode(body.appTheme);
      body.appTheme = normTheme;
      var appliedTheme = applyTheme(normTheme, { silent: true });
      safeSetStorageItem(STORAGE_KEY_THEME_EXPLICIT, "1");
      if (appliedTheme && (appliedTheme.resolved === "dark" || appliedTheme.resolved === "light")) {
        safeSetStorageItem(STORAGE_KEY_AG_LIVE_THEME, appliedTheme.resolved);
      }
    }
    if (body.appLanguage !== undefined) {
      var uiLang = appLanguageToUILang(body.appLanguage);
      var appLang = uiLangToAppLanguage(uiLang);
      body.appLanguage = appLang;
      applyLanguage(uiLang, { skipRemote: true, silent: true });
    }
    notifySubscribers("optimistic:preferences");

    var fn = getFetch();
    if (!fn) {
      return Promise.resolve({ ok: true, data: snapshot() });
    }

    return Promise.resolve()
      .then(function () {
        return fn("/gateway/ui-preferences", {
          method: "POST",
          credentials: "same-origin",
          keepalive: Boolean(opts.keepalive),
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        });
      })
      .then(function (res) {
        if (!res || !res.ok) {
          return Promise.resolve(res && typeof res.json === "function" ? res.json().catch(function () { return {}; }) : {}).then(function (errData) {
            var msg = (errData && (errData.error || errData.message)) || ("HTTP " + (res ? res.status : 0));
            var err = new Error(msg);
            err.status = res ? res.status : 0;
            throw err;
          });
        }
        return typeof res.json === "function" ? res.json().catch(function () { return null; }) : null;
      })
      .then(function (updated) {
        if (updated && typeof updated === "object") {
          applyRemoteUIPreferencesData(updated);
          notifySubscribers("saved:preferences");
        }
        return { ok: true, data: updated || snapshot() };
      })
      .catch(function (err) {
        if (body.appTheme !== undefined) {
          applyTheme(prev.appTheme, { silent: true });
        }
        if (body.appLanguage !== undefined) {
          applyLanguage(prev.language, { skipRemote: true, silent: true });
        }
        notifySubscribers("rollback:preferences");
        if (opts.throwOnError) throw err;
        return {
          ok: false,
          status: (err && err.status) || 0,
          error: (err && err.message) || "Failed to save roaming UI preferences",
          cause: err,
        };
      });
  }

  function subscribe(fn) {
    if (typeof fn !== "function") return function () {};
    subscribers.push(fn);
    return function unsubscribe() {
      var idx = subscribers.indexOf(fn);
      if (idx >= 0) subscribers.splice(idx, 1);
    };
  }

  applyLocalCacheSync();

  global.AgyUIPrefs = {
    STORAGE_KEY_PREFS: STORAGE_KEY_PREFS,
    STORAGE_KEY_THEME: STORAGE_KEY_THEME,
    STORAGE_KEY_LANGUAGE: STORAGE_KEY_LANGUAGE,
    COOKIE_LANGUAGE: COOKIE_LANGUAGE,
    DEFAULT_CORNER_RADIUS: DEFAULT_CORNER_RADIUS,
    DEFAULT_CONVERSATION_WIDTH: DEFAULT_CONVERSATION_WIDTH,
    computeRadiusTiers: computeRadiusTiers,
    applyRadius: applyRadius,
    applyConversationWidth: applyConversationWidth,
    applyTheme: applyTheme,
    getTheme: function () { return state.appTheme; },
    getResolvedTheme: function () { return state.resolvedTheme; },
    getLanguage: getLanguage,
    applyLanguage: applyLanguage,
    getState: snapshot,
    getPrefs: snapshot,
    applyPrefsPatch: function (patch) {
      applyRemoteUIPrefsData(patch);
      notifySubscribers("patch:prefs");
      return snapshot();
    },
    init: init,
    savePrefs: savePrefs,
    savePreferences: savePreferences,
    subscribe: subscribe,
  };
})(typeof window !== "undefined" ? window : globalThis);
