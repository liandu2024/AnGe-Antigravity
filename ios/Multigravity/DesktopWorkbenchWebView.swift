import AuthenticationServices
import Foundation
import SafariServices
import SwiftUI
import UIKit
import WebKit

struct WebThemeUpdate: Equatable, Sendable {
    let isDark: Bool
    let backgroundHex: String?
}

struct DesktopWorkbenchWebView: UIViewRepresentable {
    let url: URL
    let reloadToken: UUID
    let verifiedGatewayID: String?
    let allowedHosts: Set<String>
    let hasLoadError: Bool
    let onThemeChanged: (WebThemeUpdate) -> Void
    let onProgressChanged: (Double) -> Void
    let onLoadingChanged: (Bool) -> Void
    let onLoadSucceeded: () -> Void
    let onLoadFailed: (String) -> Void
    let onOpenHostManager: () -> Void
    let onAuthSessionChanged: (UUID, URL, String?, String?, String?, Bool) -> Void
    let canDeliver: (UUID, URL, String) -> Bool
    let onToast: (String, Bool) -> Void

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
                source: Self.nativeBridgeScript,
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
        return safe.isEmpty ? "2.0.0" : safe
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

      window.__AGY_NATIVE_APP__ = { platform: "ios", version: "\(appMarketingVersion)", authMode: "accounts_v2" };
      window.__AGY_NATIVE_OPEN_HOSTS__ = function () {
        post({ type: "openHosts" });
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

      function syncNativeAuthSession() {
        try {
          if (typeof window.fetch !== "function") return;
          window.fetch("/api/v1/auth/status", { method: "GET", credentials: "same-origin" })
            .then(function (r) { return r && r.ok ? r.json() : null; })
            .then(function (st) {
              if (!st || typeof st !== "object") return;
              var gwId = String(st.gateway_id || "").trim();
              var gwName = String(st.gateway_name || "").trim();
              if (gwId) window.__AGY_GATEWAY_ID__ = gwId;
              if (!st.authenticated) {
                post({
                  type: "authSession",
                  gatewayId: gwId,
                  gatewayName: gwName,
                  username: "",
                  authenticated: false
                });
                return;
              }
              return window.fetch("/api/v1/auth/me", { method: "GET", credentials: "same-origin" })
                .then(function (r2) { return r2 && r2.ok ? r2.json() : null; })
                .then(function (me) {
                  var u = me && me.user ? me.user : null;
                  post({
                    type: "authSession",
                    gatewayId: gwId,
                    gatewayName: gwName,
                    username: u ? String(u.username || "") : "",
                    authenticated: Boolean(u)
                  });
                });
            })
            .catch(function () {});
        } catch (_) {}
      }

      function ensureAuthFetchHook() {
        try {
          var curFetch = window.fetch;
          if (typeof curFetch !== "function" || curFetch.__agyAuthHooked) return;
          var hookedFetch = function (resource) {
            var urlStr = typeof resource === "string" ? resource : ((resource && typeof resource.url === "string") ? resource.url : "");
            var isAuthMutation = /\\/api\\/v1\\/auth\\/(login|setup|mobile-exchange|logout)(?:[?#]|$)/.test(urlStr);
            var p = curFetch.apply(this, arguments);
            if (isAuthMutation && p && typeof p.then === "function") {
              return p.then(function (resp) {
                if (resp && resp.ok) {
                  setTimeout(syncNativeAuthSession, 120);
                }
                return resp;
              });
            }
            return p;
          };
          hookedFetch.__agyAuthHooked = true;
          window.fetch = hookedFetch;
        } catch (_) {}
      }

      ensureAuthFetchHook();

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
            bgHex = isDark ? "#0b0c0e" : "#fafafa";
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
            themeObs.observe(curRoot, { attributes: true, attributeFilter: THEME_ATTRS, subtree: false });
            observedRootEl = curRoot;
          }
          if (curBody) {
            themeObs.observe(curBody, { attributes: true, attributeFilter: THEME_ATTRS, subtree: false });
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
            docRootObs.observe(document, { childList: true, subtree: false });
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
        ensureAuthFetchHook();
        reportTheme();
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
        try {
          if (window.matchMedia) {
            var mq = window.matchMedia("(prefers-color-scheme: dark)");
            if (mq.addEventListener) mq.addEventListener("change", scheduleReportTheme);
          }
        } catch (_) {}
      }

      window.__AGY_SYNC_NATIVE_AUTH__ = syncNativeAuthSession;

      if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", startObservers, { once: true });
      } else {
        startObservers();
      }
      window.addEventListener("load", function () {
        ensureAuthFetchHook();
        observeThemeRoots();
        ensureDocumentRewriteHooks();
        scheduleReportTheme();
        syncNativeAuthSession();
      }, { once: true });
    })();
    """

    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate, ASWebAuthenticationPresentationContextProviding {
        var parent: DesktopWorkbenchWebView
        private weak var webView: WKWebView?
        private var lastLoadedURL: URL?
        private var lastLoadedToken: UUID?
        private var hasMainFrameLoadError = false
        private var documentReady = false
        private var inFlightCascadeEventID: String?
        private var progressObservation: NSKeyValueObservation?
        private var openCascadeObserver: NSObjectProtocol?
        private var tokenUpdatedObserver: NSObjectProtocol?
        private var activeDownloadDestinations: [ObjectIdentifier: URL] = [:]
        private var activeOIDCSession: ASWebAuthenticationSession?
        private var pendingOIDCVerifier: String?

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
            activeOIDCSession?.cancel()
            activeOIDCSession = nil
            pendingOIDCVerifier = nil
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

        // MARK: - ASWebAuthenticationPresentationContextProviding

        func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
            let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
            if let key = scenes.flatMap(\.windows).first(where: \.isKeyWindow) {
                return key
            }
            if let first = scenes.first?.windows.first {
                return first
            }
            return ASPresentationAnchor()
        }

        private func startMobileOIDCLogin(rawStartURL: String) {
            guard let webView,
                  let currentPageURL = webView.url ?? lastLoadedURL,
                  let baseURL = URL(string: rawStartURL),
                  PairingLinkParser.sameOrigin(baseURL, currentPageURL),
                  var comps = URLComponents(url: baseURL, resolvingAgainstBaseURL: false)
            else {
                parent.onToast("OIDC 登录地址校验失败", true)
                return
            }

            let pkce = PKCEHelper.generate()
            var items = comps.queryItems ?? []
            items.removeAll { ["client", "code_challenge", "code_challenge_method"].contains($0.name.lowercased()) }
            items.append(URLQueryItem(name: "client", value: "mobile"))
            items.append(URLQueryItem(name: "code_challenge", value: pkce.challenge))
            items.append(URLQueryItem(name: "code_challenge_method", value: "S256"))
            comps.queryItems = items

            guard let authURL = comps.url else {
                parent.onToast("无法构造 OIDC 登录链接", true)
                return
            }

            activeOIDCSession?.cancel()
            pendingOIDCVerifier = pkce.verifier

            let session = ASWebAuthenticationSession(url: authURL, callbackURLScheme: "agy") { [weak self] callbackURL, error in
                Task { @MainActor [weak self] in
                    guard let self else { return }
                    let verifier = self.pendingOIDCVerifier
                    self.pendingOIDCVerifier = nil
                    self.activeOIDCSession = nil

                    if let authErr = error as? ASWebAuthenticationSessionError,
                       authErr.code == .canceledLogin
                    {
                        return
                    }
                    if let error {
                        self.parent.onToast("OIDC 登录已中断：\(error.localizedDescription)", true)
                        return
                    }
                    guard let callbackURL,
                          let cbComps = URLComponents(url: callbackURL, resolvingAgainstBaseURL: false)
                    else {
                        self.parent.onToast("OIDC 回调无效", true)
                        return
                    }
                    let qMap = Dictionary(
                        (cbComps.queryItems ?? []).map { ($0.name.lowercased(), $0.value ?? "") },
                        uniquingKeysWith: { _, last in last }
                    )
                    if let errCode = qMap["error"], !errCode.isEmpty {
                        let msg = qMap["message"]?.trimmingCharacters(in: .whitespacesAndNewlines)
                        if errCode == "oidc_conflict" {
                            let field = qMap["conflict_field"] == "email" ? "邮箱" : "用户名"
                            self.parent.onToast("该 OIDC 账号的\(field)已被现有账号占用，已拒绝自动合并，请联系管理员处理", true)
                        } else {
                            self.parent.onToast((msg?.isEmpty == false) ? msg! : "OIDC 登录失败 (\(errCode))", true)
                        }
                        return
                    }
                    guard let code = qMap["code"], !code.isEmpty,
                          let verifier, !verifier.isEmpty,
                          let wv = self.webView
                    else {
                        self.parent.onToast("OIDC 回调缺少有效凭据", true)
                        return
                    }
                    let codeLit = CascadeNavigationTracker.jsStringLiteral(code)
                    let verLit = CascadeNavigationTracker.jsStringLiteral(verifier)
                    let js = "(function(){if(typeof window.__agyCompleteMobileOidc==='function'){window.__agyCompleteMobileOidc(\(codeLit),\(verLit));}})();"
                    wv.evaluateJavaScript(js, completionHandler: nil)
                }
            }
            session.presentationContextProvider = self
            session.prefersEphemeralWebBrowserSession = false
            activeOIDCSession = session
            session.start()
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
            webView.configuration.websiteDataStore.httpCookieStore.getAllCookies { cookies in
                Task { @MainActor in
                    PushNotificationHub.shared.registerTokenWithGateway(
                        pageURL: pageURL,
                        cookies: cookies
                    )
                }
            }
        }

        func load(url: URL, token: UUID, in webView: WKWebView) {
            guard lastLoadedURL != url || lastLoadedToken != token else { return }
            hasMainFrameLoadError = false
            inFlightCascadeEventID = nil
            lastLoadedURL = url
            lastLoadedToken = token
            parent.onLoadingChanged(true)
            let request = URLRequest(url: url, cachePolicy: .useProtocolCachePolicy, timeoutInterval: 20)
            webView.load(request)
        }

        // MARK: - WKScriptMessageHandler

        func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.name == "agyNative",
                  let body = message.body as? [String: Any],
                  let kind = (body["type"] as? String) ?? (body["action"] as? String)
            else {
                return
            }

            switch kind {
            case "openHosts":
                parent.onOpenHostManager()
            case "startOidcLogin":
                guard message.frameInfo.isMainFrame,
                      let rawURL = body["url"] as? String, !rawURL.isEmpty
                else { return }
                startMobileOIDCLogin(rawStartURL: rawURL)
            case "authSession":
                guard message.frameInfo.isMainFrame, message.webView === webView,
                      let pageURL = message.frameInfo.request.url ?? webView?.url
                else { return }
                let gwID = body["gatewayId"] as? String
                let gwName = body["gatewayName"] as? String
                let username = body["username"] as? String
                let authed = (body["authenticated"] as? Bool) ?? false
                parent.onAuthSessionChanged(parent.reloadToken, pageURL, gwID, gwName, username, authed)
                if authed {
                    syncPushTokenIfPossible()
                } else {
                    PushNotificationHub.shared.resetRegistrationCache()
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
                let notifKind = (body["kind"] as? String) ?? "done"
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
                    kind: notifKind,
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
            webView.evaluateJavaScript("window.__AGY_SYNC_NATIVE_AUTH__ && window.__AGY_SYNC_NATIVE_AUTH__();", completionHandler: nil)
            syncPushTokenIfPossible()
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in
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
            parent.onToast(message, true)
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptConfirmPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo
        ) async -> Bool {
            parent.onToast(message, true)
            return false
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptTextInputPanelWithPrompt prompt: String,
            defaultText: String?,
            initiatedByFrame frame: WKFrameInfo
        ) async -> String? {
            parent.onToast(prompt, true)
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
            parent.onToast(error.localizedDescription, true)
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
