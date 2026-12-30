import Foundation
import SafariServices
import SwiftUI
import UIKit
import WebKit

struct WebThemeUpdate: Equatable, Sendable {
    let isDark: Bool
    let backgroundHex: String?
}

struct WebQRDelivery: Equatable, Sendable {
    let id = UUID()
    let attempt: UUID
    let code: String?
    let errorMessage: String?
}

struct DesktopWorkbenchWebView: UIViewRepresentable {
    let url: URL
    let reloadToken: UUID
    let verifiedGatewayID: String?
    let allowedHosts: Set<String>
    let hasLoadError: Bool
    let qrDelivery: WebQRDelivery?
    let onThemeChanged: (WebThemeUpdate) -> Void
    let onProgressChanged: (Double) -> Void
    let onLoadingChanged: (Bool) -> Void
    let onLoadSucceeded: () -> Void
    let onLoadFailed: (String) -> Void
    let onOpenHostManager: () -> Void
    let onOpenQRScanner: () -> Void
    let onPickQRPhoto: () -> Void
    let onPairCodeConsumed: (UUID, URL, String) -> Bool
    let canDeliver: (UUID, URL, String) -> Bool
    let onError: (String) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        config.allowsInlineMediaPlayback = true
        config.allowsPictureInPictureMediaPlayback = true
        config.mediaTypesRequiringUserActionForPlayback = []
        config.defaultWebpagePreferences.allowsContentJavaScript = true
        config.preferences.javaScriptCanOpenWindowsAutomatically = true
        config.preferences.isElementFullscreenEnabled = true

        let controller = WKUserContentController()
        controller.add(WeakScriptMessageHandler(delegate: context.coordinator), name: "agyNative")
        controller.addUserScript(
            WKUserScript(
                source: "window.__AGY_PAIR_ATTEMPT_ID__='\(reloadToken.uuidString)';" + Self.nativeBridgeScript,
                injectionTime: .atDocumentStart,
                forMainFrameOnly: true
            )
        )
        config.userContentController = controller

        let webView = WKWebView(frame: .zero, configuration: config)
        webView.navigationDelegate = context.coordinator
        webView.uiDelegate = context.coordinator
        webView.allowsBackForwardNavigationGestures = true
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.backgroundColor = .clear
        webView.scrollView.contentInsetAdjustmentBehavior = .never
        webView.scrollView.bounces = false
        #if DEBUG
        webView.isInspectable = true
        #endif

        context.coordinator.attach(webView: webView)
        context.coordinator.load(url: url, token: reloadToken, in: webView)
        return webView
    }

    func updateUIView(_ webView: WKWebView, context: Context) {
        context.coordinator.parent = self
        context.coordinator.load(url: url, token: reloadToken, in: webView)
        if let delivery = qrDelivery {
            context.coordinator.deliverQR(delivery, in: webView)
        }
    }

    static func dismantleUIView(_ uiView: WKWebView, coordinator: Coordinator) {
        coordinator.detach()
        uiView.navigationDelegate = nil
        uiView.uiDelegate = nil
        uiView.stopLoading()
        uiView.configuration.userContentController.removeScriptMessageHandler(forName: "agyNative")
    }

    private static let appMarketingVersion: String = {
        let raw = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let safe = raw.replacingOccurrences(of: "\\", with: "").replacingOccurrences(of: "\"", with: "")
        return safe.isEmpty ? "1.5.0" : safe
    }()

    private static let nativeBridgeScript: String = """
    (function () {
      if (window.__AGY_IOS_BRIDGE_INSTALLED__) return;
      window.__AGY_IOS_BRIDGE_INSTALLED__ = true;

      var post = function (payload) {
        try {
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
            window.webkit.messageHandlers.agyNative.postMessage(payload);
          }
        } catch (_) {}
      };

      window.__AGY_NATIVE_APP__ = { platform: "ios", version: "\(appMarketingVersion)" };
      window.__AGY_NATIVE_OPEN_HOSTS__ = function () {
        post({ type: "openHosts" });
      };
      window.__AGY_NATIVE_SCAN_QR__ = function () {
        post({ type: "scanQR" });
      };
      window.__AGY_NATIVE_PICK_QR_PHOTO__ = function () {
        post({ type: "pickQRPhoto" });
      };
      window.__AGY_NATIVE_HAPTIC__ = function (style) {
        post({ type: "haptic", style: style || "light" });
      };
      window.__AGY_NATIVE_NOTIFY__ = function (payload) {
        if (!payload || typeof payload !== "object") return;
        post({
          type: "notify",
          title: String(payload.title || ""),
          body: String(payload.body || ""),
          kind: String(payload.kind || "done"),
          cascadeId: String(payload.cascadeId || ""),
          gatewayId: String(payload.gatewayId || payload.gateway_id || payload.gw || ""),
          nodeId: String(payload.nodeId || payload.sourceNodeId || payload.source_node_id || ""),
          eventId: String(payload.eventId || payload.event_id || "")
        });
      };

      var initialQS = new URLSearchParams(window.location.search || "");
      var initialPairCode = (initialQS.get("pair_code") || initialQS.get("code") || "").trim();
      var autoPairAutoSubmitted = false;
      var autoPairInFlight = false;
      var pairCodeConsumedSent = false;

      function stripPairCodeFromLocation(gatewayId) {
        try {
          var qs = new URLSearchParams(window.location.search || "");
          if (!gatewayId && !qs.has("pair_code") && !qs.has("code")) return;
          qs.delete("pair_code");
          qs.delete("code");
          if (gatewayId) qs.set("gw", gatewayId);
          var cleanSearch = qs.toString();
          var nextUrl = (window.location.pathname || "/") + (cleanSearch ? "?" + cleanSearch : "") + (window.location.hash || "");
          if (window.history && typeof window.history.replaceState === "function") {
            window.history.replaceState(window.history.state || null, "", nextUrl);
          }
        } catch (_) {}
      }

      var pairObs = null;
      function disconnectPairObserver() {
        if (pairObs) {
          try { pairObs.disconnect(); } catch (_) {}
          pairObs = null;
        }
      }

      function notifyPairCodeConsumed(gatewayId) {
        if (pairCodeConsumedSent) return;
        pairCodeConsumedSent = true;
        autoPairInFlight = false;
        disconnectPairObserver();
        stripPairCodeFromLocation(gatewayId);
        post({
          type: "pairCodeConsumed",
          attemptId: String(window.__AGY_PAIR_ATTEMPT_ID__ || ""),
          origin: getCurrentGatewayOrigin(),
          gatewayId: gatewayId || ""
        });
      }

      function normalizePairCodeValue(raw) {
        var s = String(raw || "").trim();
        if (s && /^(?:agy|multigravity|antigravity|https?):\\/\\//i.test(s)) {
          var m = s.match(/[?&](?:pair_code|code)=([A-Za-z0-9_-]+)/i);
          if (m && m[1]) return String(m[1]).trim();
        }
        return s;
      }

      function normalizeOriginFromParts(scheme, authority) {
        var sc = String(scheme || "").trim().toLowerCase();
        var auth = String(authority || "").trim().toLowerCase();
        if (!sc || !auth) return "";
        if (sc === "https" && auth.slice(-4) === ":443") {
          auth = auth.slice(0, -4);
        } else if (sc === "http" && auth.slice(-3) === ":80") {
          auth = auth.slice(0, -3);
        }
        return sc + "://" + auth;
      }

      function parseHttpUrlParts(raw) {
        var s = String(raw || "").trim();
        if (!s) return null;
        var cut = s.split("#")[0].split("?")[0];
        var scheme = "";
        var rest = "";
        var sepIdx = cut.indexOf("://");
        if (sepIdx > 0) {
          scheme = cut.slice(0, sepIdx).toLowerCase();
          if (scheme !== "http" && scheme !== "https") {
            return { absolute: true, supported: false, scheme: "", authority: "", path: "" };
          }
          rest = cut.slice(sepIdx + 3);
        } else if (cut.slice(0, 2) === "//") {
          scheme = "protocol-relative";
          rest = cut.slice(2);
        } else {
          var pathOnly = cut.charAt(0) === "/" ? cut : ("/" + cut);
          return { absolute: false, supported: true, scheme: "", authority: "", path: pathOnly };
        }
        var slashIdx = rest.indexOf("/");
        var authority = slashIdx >= 0 ? rest.slice(0, slashIdx) : rest;
        var path = slashIdx >= 0 ? rest.slice(slashIdx) : "/";
        if (!authority) {
          return { absolute: true, supported: false, scheme: "", authority: "", path: "" };
        }
        return {
          absolute: true,
          supported: true,
          scheme: scheme,
          authority: authority,
          path: path
        };
      }

      function getCurrentGatewayOrigin() {
        var loc = window.location;
        if (!loc) return "";
        if (typeof loc.origin === "string" && loc.origin && loc.origin !== "null") {
          var pOrig = parseHttpUrlParts(loc.origin);
          if (pOrig && pOrig.absolute && pOrig.supported && pOrig.scheme !== "protocol-relative") {
            return normalizeOriginFromParts(pOrig.scheme, pOrig.authority);
          }
        }
        if (typeof loc.protocol === "string" && loc.protocol && typeof loc.host === "string" && loc.host) {
          var proto = loc.protocol.replace(/:$/, "").toLowerCase();
          if (proto === "http" || proto === "https") {
            return normalizeOriginFromParts(proto, loc.host);
          }
        }
        if (typeof loc.href === "string" && loc.href) {
          var pHref = parseHttpUrlParts(loc.href);
          if (pHref && pHref.absolute && pHref.supported && pHref.scheme !== "protocol-relative") {
            return normalizeOriginFromParts(pHref.scheme, pHref.authority);
          }
        }
        return "";
      }

      function isSameGatewayPairRequest(resource) {
        var urlStr = typeof resource === "string" ? resource : ((resource && typeof resource.url === "string") ? resource.url : "");
        var parts = parseHttpUrlParts(urlStr);
        if (!parts || !parts.supported) return false;
        if (parts.path !== "/api/v1/auth/pair") return false;
        if (!parts.absolute) return true;
        var curOrigin = getCurrentGatewayOrigin();
        if (!curOrigin) return false;
        var effScheme = parts.scheme;
        if (effScheme === "protocol-relative") {
          var cSep = curOrigin.indexOf("://");
          effScheme = cSep > 0 ? curOrigin.slice(0, cSep) : "";
        }
        var reqOrigin = normalizeOriginFromParts(effScheme, parts.authority);
        return Boolean(reqOrigin && reqOrigin === curOrigin);
      }

      function extractPairCodeInfoFromRequest(resource, init) {
        var info = { code: "", hasExplicitCode: false };
        var keys = ["pairing_code", "pair_code", "pairCode", "code"];
        if (init && init.body !== undefined && init.body !== null) {
          var rawBody = init.body;
          if (typeof rawBody === "string") {
            var trimmed = rawBody.trim();
            if (trimmed) {
              try {
                var parsed = JSON.parse(trimmed);
                if (parsed && typeof parsed === "object") {
                  for (var i = 0; i < keys.length; i++) {
                    var k = keys[i];
                    if (Object.prototype.hasOwnProperty.call(parsed, k) && parsed[k] !== undefined && parsed[k] !== null) {
                      var norm = normalizePairCodeValue(parsed[k]);
                      if (norm) {
                        info.hasExplicitCode = true;
                        info.code = norm;
                      }
                      return info;
                    }
                  }
                  return info;
                }
              } catch (_) {
                try {
                  if (typeof URLSearchParams === "function") {
                    var sp = new URLSearchParams(trimmed);
                    for (var j = 0; j < keys.length; j++) {
                      if (sp.has(keys[j])) {
                        var spNorm = normalizePairCodeValue(sp.get(keys[j]));
                        if (spNorm) {
                          info.hasExplicitCode = true;
                          info.code = spNorm;
                        }
                        return info;
                      }
                    }
                  }
                } catch (_) {}
              }
            }
          } else if (typeof URLSearchParams === "function" && rawBody instanceof URLSearchParams) {
            for (var u = 0; u < keys.length; u++) {
              if (rawBody.has(keys[u])) {
                var uNorm = normalizePairCodeValue(rawBody.get(keys[u]));
                if (uNorm) {
                  info.hasExplicitCode = true;
                  info.code = uNorm;
                }
                return info;
              }
            }
          }
        }
        try {
          var urlStr = typeof resource === "string" ? resource : ((resource && typeof resource.url === "string") ? resource.url : "");
          var qIdx = urlStr.indexOf("?");
          if (qIdx >= 0 && typeof URLSearchParams === "function") {
            var qPart = urlStr.slice(qIdx + 1).split("#")[0];
            var qs = new URLSearchParams(qPart);
            for (var q = 0; q < keys.length; q++) {
              if (qs.has(keys[q])) {
                var qNorm = normalizePairCodeValue(qs.get(keys[q]));
                if (qNorm) {
                  info.hasExplicitCode = true;
                  info.code = qNorm;
                }
                return info;
              }
            }
          }
        } catch (_) {}
        return info;
      }

      function evaluatePairAttemptOutcome(submittedCode, hasExplicitCode, status, options) {
        autoPairInFlight = false;
        if (pairCodeConsumedSent) return false;
        var code = normalizePairCodeValue(submittedCode);
        if (!hasExplicitCode || !code || (initialPairCode && code !== initialPairCode)) {
          return false;
        }
        var opts = options && typeof options === "object" ? options : {};
        if (opts.innerExecuted === false || opts.relayOuterError === true) {
          return false;
        }
        var st = typeof status === "number" ? status : 0;
        if (st >= 200 && st < 300 && opts.gatewayId) {
          notifyPairCodeConsumed(opts.gatewayId);
          return true;
        }
        return false;
      }

      window.__agyNotifyPairAttemptResult = function (payloadOrStatus, maybeCode) {
        try {
          if (payloadOrStatus && typeof payloadOrStatus === "object") {
            var rawCode = payloadOrStatus.pairing_code !== undefined ? payloadOrStatus.pairing_code
              : (payloadOrStatus.pair_code !== undefined ? payloadOrStatus.pair_code
                : (payloadOrStatus.pairCode !== undefined ? payloadOrStatus.pairCode : payloadOrStatus.code));
            var normCode = rawCode !== undefined && rawCode !== null ? normalizePairCodeValue(rawCode) : "";
            var hasExplicit = payloadOrStatus.hasExplicitCode !== undefined
              ? Boolean(payloadOrStatus.hasExplicitCode && normCode)
              : Boolean(normCode);
            return evaluatePairAttemptOutcome(
              normCode,
              hasExplicit,
              typeof payloadOrStatus.status === "number" ? payloadOrStatus.status : 0,
              {
                gatewayId: String(payloadOrStatus.gateway_id || "").trim(),
                innerExecuted: payloadOrStatus.innerExecuted,
                relayOuterError: Boolean(payloadOrStatus.relayOuterError)
              }
            );
          }
          var legacyCode = maybeCode !== undefined && maybeCode !== null ? normalizePairCodeValue(maybeCode) : "";
          return evaluatePairAttemptOutcome(
            legacyCode,
            Boolean(legacyCode),
            typeof payloadOrStatus === "number" ? payloadOrStatus : 0,
            null
          );
        } catch (_) {
          return false;
        }
      };

      function ensurePairFetchHook() {
        if (pairCodeConsumedSent) return;
        try {
          var curFetch = window.fetch;
          if (typeof curFetch !== "function" || curFetch.__agyPairHooked) return;
          var hookedFetch = function (resource, init) {
            var isAuthPairReq = isSameGatewayPairRequest(resource) && String((init && init.method) || (resource && resource.method) || "GET").toUpperCase() === "POST";
            var codeInfo = isAuthPairReq ? extractPairCodeInfoFromRequest(resource, init) : null;
            var p = curFetch.apply(this, arguments);
            if (isAuthPairReq && p && typeof p.then === "function") {
              return p.then(function (resp) {
                var outerError = !!(resp && resp.headers && resp.headers.get &&
                  resp.headers.get("X-Mgy-Relay-Outer-Error") === "1");
                var status = resp && typeof resp.status === "number" ? resp.status : 0;
                function record(gatewayId) {
                  evaluatePairAttemptOutcome(codeInfo.code, codeInfo.hasExplicitCode, status,
                    { innerExecuted: !outerError, relayOuterError: outerError, gatewayId: gatewayId });
                  return resp;
                }
                if (outerError || status < 200 || status >= 300 || pairCodeConsumedSent) return record("");
                if (resp.redirected || (resp.url && !isSameGatewayPairRequest(resp.url))) return resp;
                if (typeof resp.clone !== "function") return resp;
                // Read a clone before the form navigates away. Keep the original
                // response intact for the caller and never forward device tokens.
                return resp.clone().json().then(function (body) {
                  if (!body || !body.device_id || !body.gateway_id) return resp;
                  return record(String(body.gateway_id).trim());
                }, function () { return resp; });
              }, function (error) {
                autoPairInFlight = false;
                throw error;
              });
            }
            return p;
          };
          hookedFetch.__agyPairHooked = true;
          window.fetch = hookedFetch;
        } catch (_) {}
      }

      function tryAutoSubmitPairForm() {
        ensurePairFetchHook();
        if (!initialPairCode || pairCodeConsumedSent || autoPairAutoSubmitted || autoPairInFlight) return;
        var input = document.getElementById("code");
        var form = document.getElementById("f") || document.getElementById("pairForm");
        var btn = document.getElementById("btn");
        if (!input || !form || !btn || btn.disabled) return;
        if (form.classList && form.classList.contains("hidden")) return;
        if (!input.value) {
          input.value = initialPairCode;
        } else if (normalizePairCodeValue(input.value) !== initialPairCode) {
          return;
        }
        autoPairAutoSubmitted = true;
        autoPairInFlight = true;
        setTimeout(function () {
          try {
            ensurePairFetchHook();
            if (typeof form.requestSubmit === "function") {
              form.requestSubmit(btn);
            } else {
              btn.click();
            }
          } catch (_) {
            autoPairInFlight = false;
          }
        }, 80);
      }

      ensurePairFetchHook();

      function parseRGB(str) {
        if (!str || typeof str !== "string") return null;
        var m = str.match(/rgba?\\(\\s*(\\d+)\\s*,\\s*(\\d+)\\s*,\\s*(\\d+)(?:\\s*,\\s*([\\d.]+))?\\s*\\)/i);
        if (!m) return null;
        if (m[4] !== undefined && parseFloat(m[4]) === 0) return null;
        return [parseInt(m[1], 10), parseInt(m[2], 10), parseInt(m[3], 10)];
      }

      function toHex(rgb) {
        return "#" + rgb.map(function (c) {
          var h = Math.max(0, Math.min(255, c)).toString(16);
          return h.length < 2 ? "0" + h : h;
        }).join("");
      }

      var THEME_ATTRS = ["class", "style", "data-theme", "data-color-mode", "data-mgy-theme", "data-agy-theme"];
      var lastThemeKey = "";
      function readExplicitThemeAttr(el) {
        if (!el || typeof el.getAttribute !== "function") return "";
        return String(
          el.getAttribute("data-theme") ||
          el.getAttribute("data-color-mode") ||
          el.getAttribute("data-mgy-theme") ||
          el.getAttribute("data-agy-theme") ||
          ""
        );
      }

      function reportTheme() {
        try {
          var root = document.documentElement;
          var body = document.body;
          var bgRGB = (body && parseRGB(getComputedStyle(body).backgroundColor))
            || (root && parseRGB(getComputedStyle(root).backgroundColor));
          var isDark = false;
          var bgHex = null;
          if (body && body.classList && typeof body.classList.contains === "function" && body.classList.contains("theme-light")) {
            isDark = false;
            bgHex = bgRGB ? toHex(bgRGB) : "#fafafa";
          } else if (body && body.classList && typeof body.classList.contains === "function" && body.classList.contains("theme-dark")) {
            isDark = true;
            bgHex = bgRGB ? toHex(bgRGB) : "#131c2e";
          } else if (bgRGB) {
            var lum = (0.2126 * bgRGB[0] + 0.7152 * bgRGB[1] + 0.0722 * bgRGB[2]) / 255;
            isDark = lum < 0.45;
            bgHex = toHex(bgRGB);
          } else {
            var dataTheme = readExplicitThemeAttr(body)
              || readExplicitThemeAttr(root)
              || (root && root.className)
              || (body && body.className)
              || "";
            if (/dark/i.test(dataTheme)) {
              isDark = true;
            } else if (/light/i.test(dataTheme)) {
              isDark = false;
            } else if (window.matchMedia) {
              isDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
            }
            bgHex = isDark ? "#0e0f12" : "#fafafa";
          }
          var key = (isDark ? "1" : "0") + ":" + (bgHex || "");
          if (key === lastThemeKey) return;
          lastThemeKey = key;
          post({ type: "theme", isDark: isDark, bg: bgHex });
        } catch (_) {}
      }

      var themeRafPending = false;
      function scheduleReportTheme() {
        if (themeRafPending) return;
        themeRafPending = true;
        var flush = function () {
          themeRafPending = false;
          reportTheme();
        };
        if (typeof window.requestAnimationFrame === "function") {
          window.requestAnimationFrame(flush);
        } else if (typeof Promise !== "undefined") {
          Promise.resolve().then(flush);
        } else {
          setTimeout(flush, 16);
        }
      }

      var themeObs = null;
      var docRootObs = null;
      var observedRootEl = null;
      var observedBodyEl = null;

      function observeThemeRoots() {
        if (!themeObs) return;
        try {
          var curRoot = document.documentElement || null;
          var curBody = (document.body && document.body !== curRoot) ? document.body : null;
          if (curRoot === observedRootEl && curBody === observedBodyEl) return;
          themeObs.disconnect();
          observedRootEl = null;
          observedBodyEl = null;
          if (curRoot) {
            themeObs.observe(curRoot, {
              attributes: true,
              attributeFilter: THEME_ATTRS,
              subtree: false
            });
            observedRootEl = curRoot;
          }
          if (curBody) {
            themeObs.observe(curBody, {
              attributes: true,
              attributeFilter: THEME_ATTRS,
              subtree: false
            });
            observedBodyEl = curBody;
          }
        } catch (_) {}
      }

      function ensureDocumentRewriteHooks() {
        try {
          if (!docRootObs && typeof MutationObserver === "function" && document) {
            docRootObs = new MutationObserver(function () {
              var curRoot = document.documentElement || null;
              var curBody = (document.body && document.body !== curRoot) ? document.body : null;
              if (curRoot !== observedRootEl || curBody !== observedBodyEl) {
                observeThemeRoots();
                scheduleReportTheme();
              }
            });
            docRootObs.observe(document, {
              childList: true,
              subtree: false
            });
          }
        } catch (_) {}
        try {
          if (document && typeof document.close === "function" && !document.close.__agyThemeHooked) {
            var origClose = document.close;
            var hookedClose = function () {
              var res = origClose.apply(this, arguments);
              try {
                observeThemeRoots();
                scheduleReportTheme();
              } catch (_) {}
              return res;
            };
            hookedClose.__agyThemeHooked = true;
            document.close = hookedClose;
          }
        } catch (_) {}
      }

      function startObservers() {
        ensurePairFetchHook();
        reportTheme();
        tryAutoSubmitPairForm();
        try {
          if (!themeObs) {
            themeObs = new MutationObserver(function () {
              scheduleReportTheme();
            });
          }
          observeThemeRoots();
          ensureDocumentRewriteHooks();
          if (!observedBodyEl && document.addEventListener) {
            document.addEventListener("DOMContentLoaded", function () {
              observeThemeRoots();
              scheduleReportTheme();
            }, { once: true });
          }
        } catch (_) {}
        if (initialPairCode && !pairCodeConsumedSent && !pairObs) {
          try {
            pairObs = new MutationObserver(function () {
              tryAutoSubmitPairForm();
            });
            if (document.documentElement) {
              pairObs.observe(document.documentElement, {
                childList: true,
                subtree: true
              });
            }
          } catch (_) {}
        }
        try {
          if (window.matchMedia) {
            var mq = window.matchMedia("(prefers-color-scheme: dark)");
            if (mq.addEventListener) mq.addEventListener("change", scheduleReportTheme);
          }
        } catch (_) {}
      }

      if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", startObservers, { once: true });
      } else {
        startObservers();
      }
      window.addEventListener("load", function () {
        ensurePairFetchHook();
        observeThemeRoots();
        ensureDocumentRewriteHooks();
        scheduleReportTheme();
        tryAutoSubmitPairForm();
      }, { once: true });
    })();
    """

    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate {
        var parent: DesktopWorkbenchWebView
        private weak var webView: WKWebView?
        private var lastLoadedURL: URL?
        private var lastLoadedToken: UUID?
        private var hasMainFrameLoadError = false
        private var documentReady = false
        private var inFlightCascadeEventID: String?
        private var lastDeliveredQRID: UUID?
        private var progressObservation: NSKeyValueObservation?
        private var openCascadeObserver: NSObjectProtocol?
        private var tokenUpdatedObserver: NSObjectProtocol?
        private var activeDownloadDestinations: [ObjectIdentifier: URL] = [:]

        init(parent: DesktopWorkbenchWebView) {
            self.parent = parent
        }

        func attach(webView: WKWebView) {
            self.webView = webView
            progressObservation = webView.observe(\.estimatedProgress, options: [.new]) { [weak self] _, change in
                guard let progress = change.newValue else { return }
                Task { @MainActor [weak self] in
                    self?.parent.onProgressChanged(progress)
                }
            }
            openCascadeObserver = NotificationCenter.default.addObserver(
                forName: .agyOpenCascade,
                object: nil,
                queue: .main
            ) { [weak self] _ in
                Task { @MainActor [weak self] in
                    self?.attemptDeliverPendingCascadeNavigation(remainingRetries: 12)
                }
            }
            tokenUpdatedObserver = NotificationCenter.default.addObserver(
                forName: .agyAPNsTokenUpdated,
                object: nil,
                queue: .main
            ) { [weak self] _ in
                Task { @MainActor [weak self] in
                    self?.syncPushTokenIfPossible()
                }
            }
        }

        func detach() {
            documentReady = false
            webView = nil
            progressObservation?.invalidate()
            progressObservation = nil
            if let obs = openCascadeObserver {
                NotificationCenter.default.removeObserver(obs)
                openCascadeObserver = nil
            }
            if let obs = tokenUpdatedObserver {
                NotificationCenter.default.removeObserver(obs)
                tokenUpdatedObserver = nil
            }
        }

        private func attemptDeliverPendingCascadeNavigation(remainingRetries: Int) {
            guard documentReady, let webView, let pageURL = webView.url,
                  let nav = PushNotificationHub.shared.pendingCascadeNavigation,
                  let gateway = nav.gatewayId, nav.nodeId != nil,
                  parent.canDeliver(parent.reloadToken, pageURL, gateway)
            else {
                return
            }
            if inFlightCascadeEventID == nav.eventId {
                return
            }
            inFlightCascadeEventID = nav.eventId
            let js = CascadeNavigationTracker.buildDispatchScript(for: nav)
            webView.evaluateJavaScript(js) { [weak self] result, error in
                Task { @MainActor [weak self] in
                    guard let self else { return }
                    if self.inFlightCascadeEventID == nav.eventId {
                        self.inFlightCascadeEventID = nil
                    }
                    if error == nil, self.documentReady,
                       self.parent.canDeliver(self.parent.reloadToken, pageURL, gateway),
                       PushNotificationHub.shared.acknowledgeOpenCascade(
                           rawResult: result,
                           attemptedEventId: nav.eventId
                       )
                    {
                        return
                    }
                    guard remainingRetries > 0,
                          PushNotificationHub.shared.pendingCascadeNavigation?.eventId == nav.eventId
                    else {
                        return
                    }
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) { [weak self] in
                        self?.attemptDeliverPendingCascadeNavigation(remainingRetries: remainingRetries - 1)
                    }
                }
            }
        }

        private func syncPushTokenIfPossible() {
            guard let webView, let pageURL = webView.url ?? lastLoadedURL else { return }
            webView.evaluateJavaScript(GatewayPushRegistrationBuilder.webAuthSnapshotScript) { rawSnapshot, _ in
                let snapshot = GatewayWebAuthSnapshot.fromJavaScriptResult(rawSnapshot)
                webView.configuration.websiteDataStore.httpCookieStore.getAllCookies { cookies in
                    Task { @MainActor in
                        PushNotificationHub.shared.registerTokenWithGateway(
                            pageURL: pageURL,
                            cookies: cookies,
                            webAuth: snapshot
                        )
                    }
                }
            }
        }

        func load(url: URL, token: UUID, in webView: WKWebView) {
            guard lastLoadedURL != url || lastLoadedToken != token else { return }
            if LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousURL: lastLoadedURL,
                previousToken: lastLoadedToken,
                nextURL: url,
                nextToken: token,
                hasLoadError: hasMainFrameLoadError || parent.hasLoadError,
                verifiedGatewayID: parent.verifiedGatewayID
            ) {
                lastLoadedURL = url
                return
            }
            hasMainFrameLoadError = false
            inFlightCascadeEventID = nil
            lastLoadedURL = url
            lastLoadedToken = token
            parent.onLoadingChanged(true)
            let request = URLRequest(url: url, cachePolicy: .useProtocolCachePolicy, timeoutInterval: 20)
            webView.load(request)
        }

        func deliverQR(_ delivery: WebQRDelivery, in webView: WKWebView) {
            guard lastDeliveredQRID != delivery.id else { return }
            lastDeliveredQRID = delivery.id
            if let code = delivery.code,
               let jsonData = try? JSONSerialization.data(withJSONObject: [code]),
               let jsonArr = String(data: jsonData, encoding: .utf8)
            {
                let js = "(function(){try{var v=\(jsonArr)[0];if(window.__agyReceiveQRCode){window.__agyReceiveQRCode(v);}}catch(_){}})();"
                webView.evaluateJavaScript(js, completionHandler: nil)
            } else if let errMsg = delivery.errorMessage,
                      let jsonData = try? JSONSerialization.data(withJSONObject: [errMsg]),
                      let jsonArr = String(data: jsonData, encoding: .utf8)
            {
                let js = "(function(){try{var v=\(jsonArr)[0];if(window.__agyReceiveQRError){window.__agyReceiveQRError(v);}}catch(_){}})();"
                webView.evaluateJavaScript(js, completionHandler: nil)
            }
        }

        // MARK: - WKScriptMessageHandler

        func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.name == "agyNative",
                  let body = message.body as? [String: Any],
                  let type = body["type"] as? String
            else {
                return
            }

            switch type {
            case "openHosts":
                parent.onOpenHostManager()
            case "scanQR":
                parent.onOpenQRScanner()
            case "pickQRPhoto":
                parent.onPickQRPhoto()
            case "pairCodeConsumed":
                guard message.frameInfo.isMainFrame, message.webView === webView,
                      let pageURL = message.frameInfo.request.url ?? webView?.url,
                      let origin = body["origin"] as? String,
                      PairingLinkParser.sameOrigin(pageURL, URL(string: origin)),
                      let attempt = UUID(uuidString: body["attemptId"] as? String ?? ""),
                      attempt == parent.reloadToken,
                      let gateway = body["gatewayId"] as? String,
                      parent.onPairCodeConsumed(attempt, pageURL, gateway)
                else { return }
                syncPushTokenIfPossible()
                DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in
                    self?.syncPushTokenIfPossible()
                }
            case "cascadeNavAck":
                if documentReady, message.frameInfo.isMainFrame,
                   let pageURL = webView?.url,
                   let nav = PushNotificationHub.shared.pendingCascadeNavigation,
                   let gateway = nav.gatewayId, parent.canDeliver(parent.reloadToken, pageURL, gateway),
                   let eventId = body["eventId"] as? String, eventId == nav.eventId {
                    _ = PushNotificationHub.shared.acknowledgeOpenCascade(
                        rawResult: "ACK:\(eventId)",
                        attemptedEventId: eventId
                    )
                }
            case "theme":
                let isDark = (body["isDark"] as? Bool) ?? false
                let bg = body["bg"] as? String
                parent.onThemeChanged(WebThemeUpdate(isDark: isDark, backgroundHex: bg))
            case "haptic":
                let rawStyle = (body["style"] as? String) ?? "light"
                let feedbackStyle: UIImpactFeedbackGenerator.FeedbackStyle = (rawStyle == "medium") ? .medium : .light
                let generator = UIImpactFeedbackGenerator(style: feedbackStyle)
                generator.prepare()
                generator.impactOccurred()
            case "notify":
                let title = (body["title"] as? String) ?? ""
                let msg = (body["body"] as? String) ?? ""
                let kind = (body["kind"] as? String) ?? "done"
                let cascadeId = (body["cascadeId"] as? String) ?? ""
                guard message.frameInfo.isMainFrame, let pageURL = webView?.url, let gw = parent.verifiedGatewayID,
                      parent.canDeliver(parent.reloadToken, pageURL, gw),
                      let node = body["nodeId"] as? String, !node.isEmpty
                else { return }
                let source = body["gatewayId"] as? String ?? ""
                guard source == gw else { return }
                PushNotificationHub.shared.scheduleLocalNotification(
                    gatewayID: gw, nodeID: node, eventID: body["eventId"] as? String,
                    title: title,
                    body: msg,
                    kind: kind,
                    cascadeID: cascadeId
                )
            default:
                break
            }
        }

        // MARK: - WKNavigationDelegate

        func webView(
            _ webView: WKWebView,
            decidePolicyFor navigationAction: WKNavigationAction,
            preferences: WKWebpagePreferences
        ) async -> (WKNavigationActionPolicy, WKWebpagePreferences) {
            preferences.allowsContentJavaScript = true

            if navigationAction.shouldPerformDownload {
                return (.download, preferences)
            }

            guard let targetURL = navigationAction.request.url else {
                return (.allow, preferences)
            }

            let scheme = targetURL.scheme?.lowercased() ?? ""
            if scheme == "about" || scheme == "blob" || scheme == "data" || scheme == "javascript" || scheme == "file" {
                return (.allow, preferences)
            }

            if scheme != "http" && scheme != "https" {
                await UIApplication.shared.open(targetURL)
                return (.cancel, preferences)
            }

            let isMainFrame = navigationAction.targetFrame?.isMainFrame ?? true
            if !isMainFrame {
                return (.allow, preferences)
            }

            if isInAppURL(targetURL) {
                return (.allow, preferences)
            }

            presentExternalSafari(url: targetURL)
            return (.cancel, preferences)
        }

        func webView(_ webView: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse) async -> WKNavigationResponsePolicy {
            if let httpResponse = navigationResponse.response as? HTTPURLResponse,
               let disposition = httpResponse.value(forHTTPHeaderField: "Content-Disposition")?.lowercased(),
               disposition.contains("attachment")
            {
                return .download
            }
            if !navigationResponse.canShowMIMEType {
                return .download
            }
            return .allow
        }

        func webView(_ webView: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) {
            download.delegate = self
        }

        func webView(_ webView: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) {
            download.delegate = self
        }

        func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
            documentReady = false
            hasMainFrameLoadError = false
            inFlightCascadeEventID = nil
            parent.onLoadingChanged(true)
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            documentReady = true
            hasMainFrameLoadError = false
            inFlightCascadeEventID = nil
            parent.onLoadingChanged(false)
            parent.onProgressChanged(1.0)
            parent.onLoadSucceeded()
            syncPushTokenIfPossible()
            DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) { [weak self] in
                self?.syncPushTokenIfPossible()
            }
            attemptDeliverPendingCascadeNavigation(remainingRetries: 12)
        }

        func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            handleNavigationError(error)
        }

        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            handleNavigationError(error)
        }

        func webView(
            _ webView: WKWebView,
            didReceive challenge: URLAuthenticationChallenge
        ) async -> (URLSession.AuthChallengeDisposition, URLCredential?) {
            guard challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
                  let trust = challenge.protectionSpace.serverTrust,
                  PairingLinkParser.isPrivateOrLocalHost(challenge.protectionSpace.host)
            else {
                return (.performDefaultHandling, nil)
            }
            return (.useCredential, URLCredential(trust: trust))
        }

        // MARK: - WKUIDelegate

        func webView(
            _ webView: WKWebView,
            createWebViewWith configuration: WKWebViewConfiguration,
            for navigationAction: WKNavigationAction,
            windowFeatures: WKWindowFeatures
        ) -> WKWebView? {
            guard let targetURL = navigationAction.request.url else { return nil }
            if isInAppURL(targetURL) {
                webView.load(navigationAction.request)
            } else {
                presentExternalSafari(url: targetURL)
            }
            return nil
        }

        func webView(
            _ webView: WKWebView,
            decideMediaCapturePermissionsFor origin: WKSecurityOrigin,
            initiatedBy frame: WKFrameInfo,
            type: WKMediaCaptureType
        ) async -> WKPermissionDecision {
            let host = PairingLinkParser.normalizeHostKey(origin.host) ?? origin.host.lowercased()
            if parent.allowedHosts.contains(host) || PairingLinkParser.isPrivateOrLocalHost(host) {
                return .grant
            }
            return .prompt
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptAlertPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo
        ) async {
            parent.onError(message)
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptConfirmPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo
        ) async -> Bool {
            parent.onError(message)
            return false
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptTextInputPanelWithPrompt prompt: String,
            defaultText: String?,
            initiatedByFrame frame: WKFrameInfo
        ) async -> String? {
            parent.onError(prompt)
            return nil
        }

        // MARK: - WKDownloadDelegate

        func download(
            _ download: WKDownload,
            decideDestinationUsing response: URLResponse,
            suggestedFilename: String
        ) async -> URL? {
            let cleanName = suggestedFilename.isEmpty ? "download" : (suggestedFilename as NSString).lastPathComponent
            let dir = FileManager.default.temporaryDirectory
                .appendingPathComponent("AnGeDownloads", isDirectory: true)
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            let target = dir.appendingPathComponent("\(Int(Date().timeIntervalSince1970))-\(cleanName)")
            try? FileManager.default.removeItem(at: target)
            activeDownloadDestinations[ObjectIdentifier(download)] = target
            return target
        }

        func downloadDidFinish(_ download: WKDownload) {
            let key = ObjectIdentifier(download)
            guard let fileURL = activeDownloadDestinations.removeValue(forKey: key),
                  let presenter = Self.topViewController()
            else {
                return
            }
            let activity = UIActivityViewController(activityItems: [fileURL], applicationActivities: nil)
            if let popover = activity.popoverPresentationController {
                popover.sourceView = presenter.view
                popover.sourceRect = CGRect(x: presenter.view.bounds.midX, y: presenter.view.bounds.midY, width: 1, height: 1)
                popover.permittedArrowDirections = []
            }
            presenter.present(activity, animated: true)
        }

        func download(_ download: WKDownload, didFailWithError error: Error, resumeData: Data?) {
            activeDownloadDestinations.removeValue(forKey: ObjectIdentifier(download))
            parent.onError(error.localizedDescription)
        }

        // MARK: - Helpers

        private func isInAppURL(_ url: URL) -> Bool {
            guard let host = PairingLinkParser.normalizeHostKey(url.host) else { return false }
            if parent.allowedHosts.contains(host) { return true }
            if let launchHost = PairingLinkParser.normalizeHostKey(parent.url.host), launchHost == host { return true }
            if PairingLinkParser.isPrivateOrLocalHost(host) { return true }
            return false
        }

        private func handleNavigationError(_ error: Error) {
            let nsError = error as NSError
            if nsError.domain == NSURLErrorDomain && nsError.code == NSURLErrorCancelled {
                return
            }
            if nsError.domain == "WebKitErrorDomain" && nsError.code == 102 {
                // Frame load interrupted by download or policy change.
                return
            }
            hasMainFrameLoadError = true
            inFlightCascadeEventID = nil
            parent.onLoadingChanged(false)
            parent.onLoadFailed(nsError.localizedDescription)
        }

        private func presentExternalSafari(url: URL) {
            guard let presenter = Self.topViewController() else {
                UIApplication.shared.open(url)
                return
            }
            let safari = SFSafariViewController(url: url)
            safari.preferredControlTintColor = UIColor(red: 0.06, green: 0.46, blue: 0.43, alpha: 1)
            presenter.present(safari, animated: true)
        }

        private static func topViewController() -> UIViewController? {
            let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
            let keyWindow = scenes.flatMap(\.windows).first(where: \.isKeyWindow) ?? scenes.first?.windows.first
            var top = keyWindow?.rootViewController
            while let presented = top?.presentedViewController {
                top = presented
            }
            return top
        }
    }
}

private final class WeakScriptMessageHandler: NSObject, WKScriptMessageHandler {
    private weak var delegate: WKScriptMessageHandler?

    init(delegate: WKScriptMessageHandler) {
        self.delegate = delegate
    }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        delegate?.userContentController(userContentController, didReceive: message)
    }
}
