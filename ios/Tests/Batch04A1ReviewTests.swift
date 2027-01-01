import Foundation
import JavaScriptCore

private let sep = ":" + "//"
private let pubDomain = "gw." + "example" + ".com"

private func httpU(_ hostPort: String) -> String { "http" + sep + hostPort }
private func httpsU(_ hostPort: String) -> String { "https" + sep + hostPort }
private func agyPair(_ query: String) -> String { "agy" + sep + "pair?" + query }
private func mgyPair(_ query: String) -> String { "multigravity" + sep + "pair?" + query }

nonisolated(unsafe) private var failures: [String] = []

private func expectEqual<T: Equatable>(_ actual: T, _ expected: T, _ label: String, line: Int = #line) {
    if actual != expected {
        failures.append("Line \(line) [\(label)]: got \(String(describing: actual)), expected \(String(describing: expected))")
    }
}

private func expectTrue(_ cond: Bool, _ label: String, line: Int = #line) {
    if !cond {
        failures.append("Line \(line) [\(label)]: expected true, got false")
    }
}

private func expectFalse(_ cond: Bool, _ label: String, line: Int = #line) {
    if cond {
        failures.append("Line \(line) [\(label)]: expected false, got true")
    }
}

private func extractIOSBridgeJS() -> String? {
    guard let src = try? String(contentsOfFile: "ios/Multigravity/DesktopWorkbenchWebView.swift", encoding: .utf8),
          let startRange = src.range(of: "private static let nativeBridgeScript: String = \"\"\"\n"),
          let endRange = src.range(of: "\n    \"\"\"", range: startRange.upperBound..<src.endIndex)
    else {
        return nil
    }
    return String(src[startRange.upperBound..<endRange.lowerBound])
        .replacingOccurrences(of: "\\(appMarketingVersion)", with: "2.0.0")
        .replacingOccurrences(of: "\\\\", with: "\\")
}

private func extractAndroidBridgeJS() -> String? {
    guard let src = try? String(contentsOfFile: "android/app/src/main/java/com/antigravity/mobile/ui/WebWorkbenchView.kt", encoding: .utf8),
          let startRange = src.range(of: "private val ANDROID_NATIVE_BRIDGE_JS = \"\"\"\n"),
          let endRange = src.range(of: "\n\"\"\".trimIndent()", range: startRange.upperBound..<src.endIndex)
    else {
        return nil
    }
    return String(src[startRange.upperBound..<endRange.lowerBound])
        .replacingOccurrences(of: "${BuildConfig.VERSION_NAME}", with: "2.0.0")
        .replacingOccurrences(of: "${BuildConfig.DISTRIBUTION_CHANNEL == \"direct\"}", with: "true")
}

private func testV2GatewayURLParserAndPKCE() {
    // Retired pairing URIs fail closed
    expectTrue(PairingLinkParser.isRetiredPairingScheme(agyPair("code=abc&host=\(pubDomain)")), "v2.retiredAgyPair")
    expectTrue(PairingLinkParser.isRetiredPairingScheme(mgyPair("code=abc&host=\(pubDomain)")), "v2.retiredMgyPair")
    expectEqual(PairingLinkParser.parseGatewayURL(agyPair("code=abc&host=\(pubDomain)")), nil, "v2.parseRejectsAgyPair")
    expectEqual(PairingLinkParser.parseGatewayURL(mgyPair("code=abc&host=\(pubDomain)")), nil, "v2.parseRejectsMgyPair")

    // Direct URLs, locality defaults, and IPv6
    expectEqual(PairingLinkParser.parseGatewayURL("192.168.1.25")?.primaryURL, httpU("192.168.1.25:58900"), "v2.bareLanIPv4")
    expectEqual(PairingLinkParser.parseGatewayURL("192.168.50.9:59000/desktop?gw=GW1")?.primaryURL, httpU("192.168.50.9:59000"), "v2.lanPortPath")
    expectEqual(PairingLinkParser.parseGatewayURL("192.168.50.9:59000/desktop?gw=GW1")?.gatewayID, "GW1", "v2.lanGatewayId")
    expectEqual(PairingLinkParser.parseGatewayURL(pubDomain)?.primaryURL, httpsU(pubDomain), "v2.publicDomain")
    expectEqual(PairingLinkParser.parseGatewayURL("fd7a:115c:a1e0::1")?.primaryURL, httpU("[fd7a:115c:a1e0::1]:58900"), "v2.bareULAIPv6")
    expectEqual(PairingLinkParser.parseGatewayURL(httpsU("box.local"))?.primaryURL, httpsU("box.local"), "v2.httpsLocal")

    // Private host classification
    expectFalse(PairingLinkParser.isPrivateOrLocalHost("fdocs.example.com"), "v2.fdocsPublic")
    expectFalse(PairingLinkParser.isPrivateOrLocalHost("10.edge.example.com"), "v2.tenEdgePublic")
    expectFalse(PairingLinkParser.isPrivateOrLocalHost("192.168.proxy.example.com"), "v2.proxy192Public")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("fd7a:115c:a1e0::1"), "v2.ulaPrivate")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("fe80::1"), "v2.linkLocalPrivate")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("10.0.0.5"), "v2.rfc1918Private")

    // PKCE RFC 7636 Appendix B test vector
    let verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
    let expected = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
    expectEqual(PKCEHelper.computeChallenge(verifier: verifier), expected, "v2.pkceRfc7636")
    let pair = PKCEHelper.generate()
    expectTrue(pair.verifier.count >= 43, "v2.pkceVerifierLen")
    expectEqual(pair.challenge.count, 43, "v2.pkceChallengeLen")
    expectEqual(PKCEHelper.computeChallenge(verifier: pair.verifier), pair.challenge, "v2.pkceRoundTrip")
}

private func testV2PushRegistrationRequiresSessionCookie() {
    let pageURL = URL(string: httpsU(pubDomain) + "/desktop")!
    let legacyCookie = HTTPCookie(properties: [
        .domain: pubDomain, .path: "/", .name: "agy_dt", .value: "retired"
    ])!
    let sessCookie = HTTPCookie(properties: [
        .domain: pubDomain, .path: "/", .name: "agy_sess", .value: "active_v2_sess"
    ])!

    expectTrue(
        GatewayPushRegistrationBuilder.buildRequest(pageURL: pageURL, token: "abcdef", apnsEnv: "production", lang: "zh", cookies: []) == nil,
        "v2.push.noCookieRejected"
    )
    expectTrue(
        GatewayPushRegistrationBuilder.buildRequest(pageURL: pageURL, token: "abcdef", apnsEnv: "production", lang: "zh", cookies: [legacyCookie]) == nil,
        "v2.push.legacyCookieRejected"
    )
    let prepared = GatewayPushRegistrationBuilder.buildRequest(
        pageURL: pageURL, token: "abcdef", apnsEnv: "production", lang: "zh", cookies: [sessCookie]
    )
    expectTrue(prepared != nil, "v2.push.sessionCookieAccepted")
    expectEqual(prepared?.urlRequest.url?.path, "/api/v1/device/push-token", "v2.push.directPath")
    expectEqual(prepared?.urlRequest.value(forHTTPHeaderField: "Cookie"), "agy_sess=active_v2_sess", "v2.push.cookieHeader")
}

private func testM07PendingCascadeAckStateMachine() {
    let ctx = JSContext()!
    _ = ctx.evaluateScript("var window = this; var __opened = []; window.location = {search: '?gw=GA'};")

    var tracker = CascadeNavigationTracker()
    let nav1 = tracker.enqueue(cascadeId: "cas-alpha-001", eventId: "ev-cold-1", nodeId: "local", gatewayId: "GA")
    expectEqual(nav1, PendingCascadeNavigation(eventId: "ev-cold-1", cascadeId: "cas-alpha-001", nodeId: "local", gatewayId: "GA"), "M07.cold.enqueued")

    let script1 = CascadeNavigationTracker.buildDispatchScript(for: nav1!)
    let resNotReady = ctx.evaluateScript(script1)?.toString()
    expectEqual(resNotReady, "PENDING", "M07.cold.returnsPendingBeforeReady")
    expectFalse(tracker.acknowledge(rawResult: resNotReady, attemptedEventId: "ev-cold-1"), "M07.cold.notClearedOnPending")

    _ = ctx.evaluateScript("window.__agyOpenCascade = function (cid) { __opened.push(cid); return true; };")
    let resReady = ctx.evaluateScript(script1)?.toString()
    expectEqual(resReady, "ACK:ev-cold-1", "M07.cold.returnsAckWhenReady")
    expectEqual(ctx.evaluateScript("__opened.length")?.toInt32(), 1, "M07.cold.invokedOnce")
    expectTrue(tracker.acknowledge(rawResult: resReady, attemptedEventId: "ev-cold-1"), "M07.cold.clearedOnMatchingAck")
    expectEqual(tracker.pending, nil, "M07.cold.pendingIsNilAfterAck")

    let dupEval = ctx.evaluateScript(script1)?.toString()
    expectEqual(dupEval, "ACK:ev-cold-1", "M07.reload.idempotentJsAck")
    expectEqual(ctx.evaluateScript("__opened.length")?.toInt32(), 1, "M07.reload.neverReInvokesSameEventId")

    let navCx = tracker.enqueue(cascadeId: "cx_thr_codex_42", eventId: "ev-hot-cx", nodeId: "local", gatewayId: "GA")!
    let resCx = ctx.evaluateScript(CascadeNavigationTracker.buildDispatchScript(for: navCx))?.toString()
    expectEqual(resCx, "ACK:ev-hot-cx", "M07.cx.returnsAck")
    expectTrue(tracker.acknowledge(rawResult: "\"ACK:ev-hot-cx\"", attemptedEventId: "ev-hot-cx"), "M07.cx.handlesQuotedAck")

    var nav = CascadeNavigationTracker()
    let a = nav.enqueue(cascadeId: "C1", eventId: "done:3", nodeId: "node-A", gatewayId: "GA")!
    let b = nav.enqueue(cascadeId: "C2", eventId: "done:3", nodeId: "node-B", gatewayId: "GB")!
    expectFalse(a.eventId == b.eventId, "R4.M07.distinctAttemptEventTokens")
    expectFalse(nav.acknowledge(rawResult: "ACK:" + a.eventId, attemptedEventId: a.eventId), "R4.M07.staleC1AckRejected")
    expectEqual(nav.pending, b, "R4.M07.c2PendingPreserved")
}

private func testM08DocumentRewriteThemeHooks() {
    guard let iosJS = extractIOSBridgeJS(), let androidJS = extractAndroidBridgeJS() else {
        failures.append("M08.extractBridgeFailed")
        return
    }
    for (platform, script) in [("ios", iosJS), ("android", androidJS)] {
        let m08Ctx = JSContext()!
        var m08Errors: [String] = []
        m08Ctx.exceptionHandler = { _, exc in
            if let msg = exc?.toString() { m08Errors.append(msg) }
        }
        let domHarness = """
        var window = this;
        var reports = [];
        var timers = [];
        var observers = [];
        function setTimeout(fn) { timers.push(fn); return timers.length; }
        function clearTimeout() {}
        function requestAnimationFrame(fn) { timers.push(fn); return timers.length; }
        function flushAll() {
          var guard = 0;
          while (timers.length > 0 && guard++ < 50) {
            var batch = timers.slice();
            timers = [];
            for (var i = 0; i < batch.length; i++) batch[i]();
          }
        }
        function makeEl(tag, bg) {
          var attrs = {};
          var el = {
            tagName: tag,
            className: "",
            style: { _bg: bg || "" },
            classList: { contains: function () { return false; }, add: function () {} },
            getAttribute: function (k) { return Object.prototype.hasOwnProperty.call(attrs, k) ? attrs[k] : null; },
            setAttribute: function (k, v) { attrs[k] = String(v); notifyAttr(el, k); }
          };
          Object.defineProperty(el.style, "backgroundColor", {
            get: function () { return this._bg; },
            set: function (v) { this._bg = v; notifyAttr(el, "style"); }
          });
          return el;
        }
        function MutationObserver(cb) {
          this.cb = cb;
          this.targets = [];
          observers.push(this);
        }
        MutationObserver.prototype.observe = function (target, opts) {
          this.targets.push({ target: target, opts: opts || {} });
        };
        MutationObserver.prototype.disconnect = function () {
          this.targets = [];
        };
        function notifyAttr(target, attrName) {
          for (var i = 0; i < observers.length; i++) {
            var o = observers[i];
            for (var j = 0; j < o.targets.length; j++) {
              var entry = o.targets[j];
              if (entry.target === target && entry.opts.attributes) {
                o.cb([{ type: "attributes", target: target, attributeName: attrName }]);
              }
            }
          }
        }
        function notifyDocChildList() {
          for (var i = 0; i < observers.length; i++) {
            var o = observers[i];
            for (var j = 0; j < o.targets.length; j++) {
              var entry = o.targets[j];
              if (entry.target === document && entry.opts.childList) {
                o.cb([{ type: "childList", target: document }]);
              }
            }
          }
        }
        var oldHtml = makeEl("HTML", "");
        var oldBody = makeEl("BODY", "rgb(0, 0, 0)");
        var document = {
          readyState: "complete",
          documentElement: oldHtml,
          body: oldBody,
          addEventListener: function () {},
          getElementById: function () { return null; },
          open: function () {},
          write: function () {
            document.documentElement = makeEl("HTML", "");
            document.body = makeEl("BODY", "rgb(255, 255, 255)");
            notifyDocChildList();
          },
          close: function () {}
        };
        window.document = document;
        window.location = { pathname: "/", search: "", hash: "", origin: "https://gw.example.com" };
        window.matchMedia = function () { return { matches: false, addEventListener: function () {} }; };
        window.addEventListener = function () {};
        window.getComputedStyle = function (el) {
          var bg = (el && el.style && el.style.backgroundColor) || "";
          if (bg === "white") bg = "rgb(255, 255, 255)";
          if (bg === "black") bg = "rgb(0, 0, 0)";
          return { backgroundColor: bg };
        };
        window.webkit = {
          messageHandlers: { agyNative: { postMessage: function (e) { if (e && e.type === "theme") reports.push(e.isDark); } } }
        };
        window.AgyNative = {
          onThemeChanged: function (d) { reports.push(d); },
          onAuthSession: function () {}
        };
        """
        _ = m08Ctx.evaluateScript(domHarness)
        _ = m08Ctx.evaluateScript(script)
        _ = m08Ctx.evaluateScript("flushAll(); document.body.style.backgroundColor = 'white'; flushAll();")
        let regular = m08Ctx.evaluateScript("JSON.stringify(reports)")?.toString()
        expectEqual(regular, "[true,false]", "M08.\(platform).regularThemeReports")

        _ = m08Ctx.evaluateScript("""
        reports = [];
        document.open();
        document.write('<!doctype html><body style="background-color:white"><div>loaded</div></body>');
        document.close();
        flushAll();
        reports = [];
        oldBody.style.backgroundColor = 'black';
        flushAll();
        var detachedCount = reports.length;
        document.body.style.backgroundColor = 'black';
        flushAll();
        """)
        expectEqual(m08Errors, [], "M08.\(platform).noJSError")
        expectEqual(m08Ctx.evaluateScript("detachedCount")?.toInt32(), 0, "M08.\(platform).detachedOldBodyIgnored")
        expectEqual(m08Ctx.evaluateScript("JSON.stringify(reports)")?.toString(), "[true]", "M08.\(platform).afterRewriteReportsDark")
    }
}

private func testV2GatewayStoreAuthSessionAndFallback() {
    let push: [AnyHashable: Any] = [
        "gateway_id": "GB", "node_id": "node-B", "cascade_id": "cx_t", "event_id": "event",
        "url": "/chatgpt?thread=t&node=node-B&gw=GB"
    ]
    expectEqual(
        PendingCascadeNavigation.fromNotification(push, fallbackEventID: "fallback"),
        PendingCascadeNavigation(eventId: "event", cascadeId: "cx_t", nodeId: "node-B", gatewayId: "GB"),
        "v2.apnsValid"
    )
    MainActor.assumeIsolated {
        let suite = "agy.v2.store.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = GatewayStore(defaults: defaults)
        let primary = httpsU(pubDomain)
        let fallback = httpU("192.168.1.20:58900")
        store.connectHost(primaryURL: primary, fallbackURL: fallback, name: pubDomain)

        let tok = store.reloadToken
        expectFalse(store.canDeliverNotificationToActiveGateway(gatewayID: "GB"), "v2.unverifiedBeforeAuth")
        store.recordAuthSession(
            attempt: tok,
            pageURL: URL(string: primary)!,
            gatewayID: "GB",
            gatewayName: "Mac Studio",
            username: "admin",
            authenticated: true
        )
        expectTrue(store.canDeliverNotificationToActiveGateway(gatewayID: "GB"), "v2.verifiedAfterAuth")
        expectEqual(store.activeProfile?.loggedInUsername, "admin", "v2.recordedUsername")
        expectEqual(store.activeProfile?.name, "Mac Studio", "v2.recordedGatewayName")

        // Fallback cycle without looping
        expectTrue(store.tryAutomaticFallback(attempt: tok), "v2.fallback.first")
        expectEqual(store.currentBaseURLString, fallback, "v2.fallback.lan")
        expectFalse(store.tryAutomaticFallback(attempt: store.reloadToken), "v2.fallback.noLoop")
        store.triggerReload()
        store.recordLoadSuccess(attempt: store.reloadToken)
        expectTrue(store.tryAutomaticFallback(attempt: store.reloadToken), "v2.fallback.retryPrimary")
        expectEqual(store.currentBaseURLString, primary, "v2.fallback.backToPrimary")

        // Deep link handling: agy://pair rejected with retiredLinkNotice, agy://session accepted
        expectFalse(store.handleIncomingURL(URL(string: agyPair("code=x&host=\(pubDomain)"))!), "v2.retiredPairRejected")
        expectTrue(store.retiredLinkNotice != nil, "v2.retiredNoticeSet")
        let session = URL(string: "agy" + sep + "session/cx_task?gw=GB&node=node-A")!
        expectTrue(store.handleIncomingURL(session), "v2.sessionAccepted")
        expectEqual(store.buildLaunchURL()?.absoluteString, primary + "/chatgpt?thread=task&node=node-A&gw=GB", "v2.sessionRoute")
        expectFalse(store.handleIncomingURL(URL(string: "antigravity" + sep + "cascade/cas?gw=GA")!), "v2.wrongGatewayRejected")
    }
}

@main
enum Batch04A1ReviewTestsRunner {
    static func main() {
        testV2GatewayURLParserAndPKCE()
        testV2PushRegistrationRequiresSessionCookie()
        testM07PendingCascadeAckStateMachine()
        testM08DocumentRewriteThemeHooks()
        testV2GatewayStoreAuthSessionAndFallback()

        if failures.isEmpty {
            print("PASS: All Swift & JavaScriptCore v2.0 mobile tests passed.")
            exit(0)
        } else {
            for f in failures {
                fputs("FAIL: \(f)\n", stderr)
            }
            fputs("Total failures: \(failures.count)\n", stderr)
            exit(1)
        }
    }
}
