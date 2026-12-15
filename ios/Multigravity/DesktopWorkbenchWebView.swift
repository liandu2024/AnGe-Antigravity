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
    let code: String?
    let errorMessage: String?
}

struct DesktopWorkbenchWebView: UIViewRepresentable {
    let url: URL
    let reloadToken: UUID
    let allowedHosts: Set<String>
    let qrDelivery: WebQRDelivery?
    let onThemeChanged: (WebThemeUpdate) -> Void
    let onProgressChanged: (Double) -> Void
    let onLoadingChanged: (Bool) -> Void
    let onLoadFailed: (String) -> Void
    let onOpenHostManager: () -> Void
    let onOpenQRScanner: () -> Void
    let onPickQRPhoto: () -> Void
    let onPairCodeConsumed: () -> Void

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
        webView.allowsBackForwardNavigationGestures = false
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.backgroundColor = .clear
        webView.scrollView.contentInsetAdjustmentBehavior = .never
        webView.scrollView.bounces = false
        #if DEBUG
        webView.isInspectable = true
        #endif

        // True native UIKit left-edge swipe-back gesture recognizer:
        // captures touches from the physical left bezel (where WebKit delays/gates touchstart)
        // and routes cleanly through window.__agyHandleBack() with 120Hz spring visuals & Taptic feedback.
        let edgePan = UIScreenEdgePanGestureRecognizer(
            target: context.coordinator,
            action: #selector(Coordinator.handleEdgeBackPan(_:))
        )
        edgePan.edges = .left
        edgePan.cancelsTouchesInView = true
        edgePan.delaysTouchesBegan = false
        edgePan.delegate = context.coordinator
        webView.addGestureRecognizer(edgePan)
        webView.scrollView.panGestureRecognizer.require(toFail: edgePan)

        context.coordinator.attach(webView: webView, edgePan: edgePan)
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
        uiView.configuration.userContentController.removeScriptMessageHandler(forName: "agyNative")
    }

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

      window.__AGY_NATIVE_APP__ = { platform: "ios", version: "1.5.0", nativeEdgeBack: true };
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
      window.__AGY_NATIVE_BACK_STATE__ = function (canGoBack) {
        post({ type: "backState", canGoBack: !!canGoBack });
      };

      var initialQS = new URLSearchParams(window.location.search || "");
      var initialPairCode = (initialQS.get("pair_code") || initialQS.get("code") || "").trim();
      var autoPairSubmitted = false;

      function tryAutoSubmitPairForm() {
        if (!initialPairCode || autoPairSubmitted) return;
        var input = document.getElementById("code");
        var form = document.getElementById("f") || document.getElementById("pairForm");
        var btn = document.getElementById("btn");
        if (!input || !form || !btn) return;
        if (form.classList && form.classList.contains("hidden")) return;
        if (!input.value) input.value = initialPairCode;
        autoPairSubmitted = true;
        post({ type: "pairCodeConsumed" });
        setTimeout(function () {
          try {
            if (typeof form.requestSubmit === "function") {
              form.requestSubmit(btn);
            } else {
              btn.click();
            }
          } catch (_) {}
        }, 80);
      }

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

      var lastThemeKey = "";
      function reportTheme() {
        try {
          var root = document.documentElement;
          var body = document.body;
          var bgRGB = (body && parseRGB(getComputedStyle(body).backgroundColor))
            || (root && parseRGB(getComputedStyle(root).backgroundColor));
          var isDark = false;
          var bgHex = null;
          if (body && body.classList && body.classList.contains("theme-light")) {
            isDark = false;
            bgHex = bgRGB ? toHex(bgRGB) : "#fafafa";
          } else if (body && body.classList && body.classList.contains("theme-dark")) {
            isDark = true;
            bgHex = bgRGB ? toHex(bgRGB) : "#131c2e";
          } else if (bgRGB) {
            var lum = (0.2126 * bgRGB[0] + 0.7152 * bgRGB[1] + 0.0722 * bgRGB[2]) / 255;
            isDark = lum < 0.45;
            bgHex = toHex(bgRGB);
          } else {
            var dataTheme = (root && (root.getAttribute("data-theme") || root.className || "")) || "";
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

      function startObservers() {
        reportTheme();
        tryAutoSubmitPairForm();
        try {
          var obs = new MutationObserver(function () {
            reportTheme();
            tryAutoSubmitPairForm();
          });
          if (document.documentElement) {
            obs.observe(document.documentElement, {
              attributes: true,
              attributeFilter: ["class", "style", "data-theme"],
              subtree: true
            });
          }
        } catch (_) {}
        try {
          if (window.matchMedia) {
            var mq = window.matchMedia("(prefers-color-scheme: dark)");
            if (mq.addEventListener) mq.addEventListener("change", reportTheme);
          }
        } catch (_) {}
      }

      if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", startObservers, { once: true });
      } else {
        startObservers();
      }
      window.addEventListener("load", function () {
        reportTheme();
        tryAutoSubmitPairForm();
      }, { once: true });
    })();
    """

    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate, UIGestureRecognizerDelegate {
        var parent: DesktopWorkbenchWebView
        private weak var webView: WKWebView?
        private weak var edgePanRecognizer: UIScreenEdgePanGestureRecognizer?
        private var edgePillView: EdgeBackPillView?
        private var canHandleWebBack = false
        private var hasReceivedBackState = false
        private var didArmEdgeBack = false
        private var edgeHaptic: UIImpactFeedbackGenerator?
        private var lastLoadedURL: URL?
        private var lastLoadedToken: UUID?
        private var lastDeliveredQRID: UUID?
        private var progressObservation: NSKeyValueObservation?
        private var activeDownloadDestinations: [ObjectIdentifier: URL] = [:]

        init(parent: DesktopWorkbenchWebView) {
            self.parent = parent
        }

        func attach(webView: WKWebView, edgePan: UIScreenEdgePanGestureRecognizer) {
            self.webView = webView
            self.edgePanRecognizer = edgePan
            progressObservation = webView.observe(\.estimatedProgress, options: [.new]) { [weak self] _, change in
                guard let progress = change.newValue else { return }
                Task { @MainActor [weak self] in
                    self?.parent.onProgressChanged(progress)
                }
            }
        }

        func detach() {
            progressObservation?.invalidate()
            progressObservation = nil
            edgePillView?.removeFromSuperview()
            edgePillView = nil
        }

        // MARK: - Native Left-Edge Interactive Swipe-Back

        private func ensureEdgePill(in hostView: UIView) -> EdgeBackPillView {
            if let existing = edgePillView, existing.superview === hostView {
                hostView.bringSubviewToFront(existing)
                return existing
            }
            edgePillView?.removeFromSuperview()
            let pill = EdgeBackPillView()
            pill.alpha = 0
            hostView.addSubview(pill)
            edgePillView = pill
            return pill
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard gestureRecognizer === edgePanRecognizer, let webView else {
                return true
            }
            if !hasReceivedBackState {
                return true
            }
            return canHandleWebBack || webView.canGoBack
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            false
        }

        @objc func handleEdgeBackPan(_ gesture: UIScreenEdgePanGestureRecognizer) {
            guard let webView else { return }
            let hostView = webView.superview ?? webView
            let translation = gesture.translation(in: hostView)
            let velocity = gesture.velocity(in: hostView)
            let location = gesture.location(in: hostView)
            let tx = max(0, translation.x)
            let commitThreshold: CGFloat = 68

            switch gesture.state {
            case .began:
                didArmEdgeBack = false
                let generator = UIImpactFeedbackGenerator(style: .light)
                generator.prepare()
                edgeHaptic = generator

                let pill = ensureEdgePill(in: hostView)
                let clampedY = min(max(96, location.y), max(96, hostView.bounds.height - 96))
                pill.frame = CGRect(x: -44, y: clampedY - 23, width: 42, height: 46)
                pill.layoutIfNeeded()
                pill.setArmed(false, animated: false)
                pill.alpha = 0
                pill.transform = .identity

            case .changed:
                let progress = min(1, tx / commitThreshold)
                let pill = ensureEdgePill(in: hostView)
                let slideX = min(44, tx * 0.65)
                let scale = 0.92 + progress * 0.1
                pill.transform = CGAffineTransform(translationX: slideX, y: 0).scaledBy(x: scale, y: scale)
                pill.alpha = min(1, progress * 1.35)

                let pageShift = min(56, tx * 0.22)
                webView.transform = CGAffineTransform(translationX: pageShift, y: 0)

                let armed = tx >= commitThreshold
                if armed != didArmEdgeBack {
                    didArmEdgeBack = armed
                    pill.setArmed(armed, animated: true)
                    if armed {
                        edgeHaptic?.impactOccurred()
                    }
                }

            case .ended:
                let shouldCommit = (tx >= commitThreshold) || (tx >= 28 && velocity.x >= 360)
                if shouldCommit && !didArmEdgeBack {
                    edgeHaptic?.impactOccurred()
                }
                resetEdgeBackVisuals(webView: webView)
                if shouldCommit {
                    triggerWebBack(in: webView)
                }

            case .cancelled, .failed:
                resetEdgeBackVisuals(webView: webView)

            default:
                break
            }
        }

        private func resetEdgeBackVisuals(webView: WKWebView) {
            let pill = edgePillView
            edgeHaptic = nil
            didArmEdgeBack = false
            UIView.animate(
                withDuration: 0.24,
                delay: 0,
                usingSpringWithDamping: 0.86,
                initialSpringVelocity: 0.4,
                options: [.allowUserInteraction, .beginFromCurrentState]
            ) {
                webView.transform = .identity
                pill?.alpha = 0
                pill?.transform = .identity
            } completion: { _ in
                pill?.setArmed(false, animated: false)
            }
        }

        private func triggerWebBack(in webView: WKWebView) {
            let script = "(function(){try{return !!(window.__agyHandleBack && window.__agyHandleBack());}catch(_){return false;}})()"
            webView.evaluateJavaScript(script) { [weak webView] result, _ in
                let handled = (result as? Bool) ?? ((result as? NSNumber)?.boolValue ?? false)
                if !handled, let webView, webView.canGoBack {
                    webView.goBack()
                }
            }
        }

        func load(url: URL, token: UUID, in webView: WKWebView) {
            guard lastLoadedURL != url || lastLoadedToken != token else { return }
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
                parent.onPairCodeConsumed()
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
            case "backState":
                hasReceivedBackState = true
                canHandleWebBack = (body["canGoBack"] as? Bool) ?? false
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
            parent.onLoadingChanged(true)
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            parent.onLoadingChanged(false)
            parent.onProgressChanged(1.0)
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
            let host = origin.host.lowercased()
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
            await withCheckedContinuation { continuation in
                guard let presenter = Self.topViewController() else {
                    continuation.resume()
                    return
                }
                let alert = UIAlertController(title: nil, message: message, preferredStyle: .alert)
                alert.addAction(UIAlertAction(title: "确定", style: .default) { _ in
                    continuation.resume()
                })
                presenter.present(alert, animated: true)
            }
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptConfirmPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo
        ) async -> Bool {
            await withCheckedContinuation { continuation in
                guard let presenter = Self.topViewController() else {
                    continuation.resume(returning: false)
                    return
                }
                let alert = UIAlertController(title: nil, message: message, preferredStyle: .alert)
                alert.addAction(UIAlertAction(title: "取消", style: .cancel) { _ in
                    continuation.resume(returning: false)
                })
                alert.addAction(UIAlertAction(title: "确定", style: .default) { _ in
                    continuation.resume(returning: true)
                })
                presenter.present(alert, animated: true)
            }
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptTextInputPanelWithPrompt prompt: String,
            defaultText: String?,
            initiatedByFrame frame: WKFrameInfo
        ) async -> String? {
            await withCheckedContinuation { continuation in
                guard let presenter = Self.topViewController() else {
                    continuation.resume(returning: nil)
                    return
                }
                let alert = UIAlertController(title: nil, message: prompt, preferredStyle: .alert)
                alert.addTextField { field in
                    field.text = defaultText
                }
                alert.addAction(UIAlertAction(title: "取消", style: .cancel) { _ in
                    continuation.resume(returning: nil)
                })
                alert.addAction(UIAlertAction(title: "确定", style: .default) { _ in
                    continuation.resume(returning: alert.textFields?.first?.text)
                })
                presenter.present(alert, animated: true)
            }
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
        }

        // MARK: - Helpers

        private func isInAppURL(_ url: URL) -> Bool {
            guard let host = url.host?.lowercased() else { return false }
            if parent.allowedHosts.contains(host) { return true }
            if let launchHost = parent.url.host?.lowercased(), launchHost == host { return true }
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

private final class EdgeBackPillView: UIView {
    private let blurView = UIVisualEffectView(effect: UIBlurEffect(style: .systemChromeMaterial))
    private let accentOverlay = UIView()
    private let iconView = UIImageView()

    override init(frame: CGRect) {
        super.init(frame: frame)
        isUserInteractionEnabled = false
        backgroundColor = .clear

        layer.shadowColor = UIColor.black.cgColor
        layer.shadowOpacity = 0.16
        layer.shadowRadius = 8
        layer.shadowOffset = CGSize(width: 2, height: 3)

        blurView.clipsToBounds = true
        blurView.layer.cornerRadius = 23
        blurView.layer.maskedCorners = [.layerMaxXMinYCorner, .layerMaxXMaxYCorner]
        blurView.layer.borderWidth = 0.5
        blurView.layer.borderColor = UIColor.separator.cgColor
        addSubview(blurView)

        accentOverlay.backgroundColor = UIColor(red: 0.059, green: 0.463, blue: 0.431, alpha: 1.0)
        accentOverlay.alpha = 0
        blurView.contentView.addSubview(accentOverlay)

        let cfg = UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold)
        iconView.image = UIImage(systemName: "chevron.left", withConfiguration: cfg)
        iconView.tintColor = .label
        iconView.contentMode = .center
        blurView.contentView.addSubview(iconView)
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        blurView.frame = bounds
        accentOverlay.frame = blurView.bounds
        iconView.frame = CGRect(x: 0, y: 0, width: bounds.width - 4, height: bounds.height)
    }

    func setArmed(_ armed: Bool, animated: Bool) {
        let updates = {
            self.accentOverlay.alpha = armed ? 1 : 0
            self.iconView.tintColor = armed ? .white : .label
            self.iconView.transform = armed
                ? CGAffineTransform(translationX: -2, y: 0).scaledBy(x: 1.08, y: 1.08)
                : .identity
        }
        if animated {
            UIView.animate(withDuration: 0.16, delay: 0, options: [.beginFromCurrentState, .curveEaseOut], animations: updates)
        } else {
            updates()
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
