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

private func testM01SharedVectors() {
    let encLan59000 = "http%3A%2F%2F192.168.1.20%3A59000"
    let encLan58900 = "http%3A%2F%2F192.168.1.20%3A58900"
    let encSameHostLan = "http%3A%2F%2F\(pubDomain)%3A58900"

    let v1 = PairingLinkParser.parse(agyPair("code=vec1code&host=\(pubDomain)&lan=192.168.1.20"))
    expectEqual(v1?.primaryURL, httpsU(pubDomain), "M01.v1.primary")
    expectEqual(v1?.fallbackURL, httpU("192.168.1.20:58900"), "M01.v1.fallback")

    let v2 = PairingLinkParser.parse(agyPair("code=vec2code&host=\(pubDomain)&lan=\(encLan59000)"))
    expectEqual(v2?.primaryURL, httpsU(pubDomain), "M01.v2.primary")
    expectEqual(v2?.fallbackURL, httpU("192.168.1.20:59000"), "M01.v2.fallback")

    let v3 = PairingLinkParser.parse(agyPair("code=vec3code&host=\(pubDomain)&lan=\(encLan58900)&port=58943&ssl=1"))
    expectEqual(v3?.primaryURL, httpsU("\(pubDomain):58943"), "M01.v3.primary")
    expectEqual(v3?.fallbackURL, httpU("192.168.1.20:58900"), "M01.v3.fallback")

    let v4 = PairingLinkParser.parse(agyPair("code=vec4code&host=\(pubDomain)&lan=\(encLan59000)&port=58943&ssl=1"))
    expectEqual(v4?.primaryURL, httpsU("\(pubDomain):58943"), "M01.v4.primary")
    expectEqual(v4?.fallbackURL, httpU("192.168.1.20:59000"), "M01.v4.fallback")

    let v5 = PairingLinkParser.parse(agyPair("code=vec5code&host=\(pubDomain)&lan=\(encSameHostLan)&port=58943&ssl=1"))
    expectEqual(v5?.primaryURL, httpsU("\(pubDomain):58943"), "M01.v5.primary")
    expectEqual(v5?.fallbackURL, httpU("\(pubDomain):58900"), "M01.v5.fallback")

    let legacy = PairingLinkParser.parse(agyPair("code=legacy1&host=\(pubDomain)&lan=192.168.1.20&port=58943&ssl=1"))
    expectEqual(legacy?.primaryURL, httpsU("\(pubDomain):58943"), "M01.legacy.primary")
    expectEqual(legacy?.fallbackURL, httpU("192.168.1.20:58900"), "M01.legacy.fallback")

    let legacyHostPort = PairingLinkParser.parse(agyPair("code=legacy2&host=\(pubDomain)&lan=192.168.1.20%3A59000&port=58943&ssl=1"))
    expectEqual(legacyHostPort?.primaryURL, httpsU("\(pubDomain):58943"), "M01.legacyHostPort.primary")
    expectEqual(legacyHostPort?.fallbackURL, httpU("192.168.1.20:59000"), "M01.legacyHostPort.fallback")
}

private func testM02IPv6AndFailClosedPairingSchemes() {
    let bareV6 = PairingLinkParser.parse(agyPair("code=demo&host=fd7a%3A115c%3Aa1e0%3A%3A1&port=58900"))
    expectEqual(bareV6?.primaryURL, httpU("[fd7a:115c:a1e0::1]:58900"), "M02.bareIPv6.primary")
    expectEqual(bareV6?.pairCode, "demo", "M02.bareIPv6.code")

    let bracketedV6 = PairingLinkParser.parse(agyPair("code=demo2&host=%5Bfd7a%3A115c%3Aa1e0%3A%3A1%5D&port=58900"))
    expectEqual(bracketedV6?.primaryURL, httpU("[fd7a:115c:a1e0::1]:58900"), "M02.bracketedIPv6.primary")

    let dualV6 = PairingLinkParser.parse(agyPair("code=demo3&host=2001%3Adb8%3A%3A10&lan=fd7a%3A115c%3Aa1e0%3A%3A2"))
    expectEqual(dualV6?.primaryURL, httpsU("[2001:db8::10]"), "M02.dualIPv6.primary")
    expectEqual(dualV6?.fallbackURL, httpU("[fd7a:115c:a1e0::2]:58900"), "M02.dualIPv6.fallback")

    let directV6 = PairingLinkParser.parse("fd7a:115c:a1e0::1")
    expectEqual(directV6?.primaryURL, httpU("[fd7a:115c:a1e0::1]:58900"), "M02.directBareIPv6")

    let domain = PairingLinkParser.parse(pubDomain, overrideCode: "c9")
    expectEqual(domain?.primaryURL, httpsU(pubDomain), "M02.domain.primary")
    expectEqual(domain?.pairCode, "c9", "M02.domain.code")

    expectEqual(PairingLinkParser.parse(agyPair("code=only")), nil, "M02.malformed.missingHost")
    expectEqual(PairingLinkParser.parse("AGY" + sep + "pair?code=only"), nil, "M02.malformed.uppercaseScheme")
    expectEqual(PairingLinkParser.parse(mgyPair("code=only")), nil, "M02.malformed.multigravityMissingHost")
    expectEqual(PairingLinkParser.parse(agyPair("code=demo&host=\(pubDomain)&port=99999")), nil, "M02.malformed.invalidPort")
}

private func extractIOSBridgeJS() -> String? {
    guard let src = try? String(contentsOfFile: "ios/Multigravity/DesktopWorkbenchWebView.swift", encoding: .utf8),
          let startRange = src.range(of: "private static let nativeBridgeScript: String = \"\"\"\n"),
          let endRange = src.range(of: "\n    \"\"\"", range: startRange.upperBound..<src.endIndex)
    else {
        return nil
    }
    return String(src[startRange.upperBound..<endRange.lowerBound])
        .replacingOccurrences(of: "\\(appMarketingVersion)", with: "1.7.0")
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
        .replacingOccurrences(of: "${BuildConfig.VERSION_NAME}", with: "1.7.0")
        .replacingOccurrences(of: "${BuildConfig.DISTRIBUTION_CHANNEL == \"direct\"}", with: "true")
}

private func runBridgeJSM03Scenario(platform: String, bridgeJS: String) {
    let ctx = JSContext()!
    var jsErrors: [String] = []
    ctx.exceptionHandler = { _, exc in
        if let msg = exc?.toString() {
            jsErrors.append(msg)
        }
    }

    let harness = """
    var globalObj = this;
    var window = globalObj;
    var __consumedCount = 0;
    var __paired = null;
    window.__AGY_PAIR_ATTEMPT_ID__ = "attempt-r5";
    var __submittedCodes = [];
    var __timers = [];
    var __mutationCb = null;
    var __pendingFetchResolve = null;
    var __pendingFetchReject = null;

    function URLSearchParams(qs) {
      this._map = {};
      var s = String(qs || "");
      if (s.charAt(0) === "?") s = s.slice(1);
      if (s) {
        var parts = s.split("&");
        for (var i = 0; i < parts.length; i++) {
          var kv = parts[i].split("=");
          var k = decodeURIComponent(kv[0] || "");
          var v = decodeURIComponent(kv.slice(1).join("=") || "");
          if (k) this._map[k] = v;
        }
      }
    }
    URLSearchParams.prototype.get = function (k) {
      return Object.prototype.hasOwnProperty.call(this._map, k) ? this._map[k] : null;
    };
    URLSearchParams.prototype.has = function (k) {
      return Object.prototype.hasOwnProperty.call(this._map, k);
    };
    URLSearchParams.prototype.set = function (k, v) { this._map[k] = v; };
    URLSearchParams.prototype.delete = function (k) {
      delete this._map[k];
    };
    URLSearchParams.prototype.toString = function () {
      var out = [];
      for (var k in this._map) {
        if (Object.prototype.hasOwnProperty.call(this._map, k)) {
          out.push(encodeURIComponent(k) + "=" + encodeURIComponent(this._map[k]));
        }
      }
      return out.join("&");
    };

    var location = {
      pathname: "/",
      search: "?pair_code=code_slow_77&cascade=c1",
      hash: "",
      origin: "https" + ":" + "//" + "gw." + "example" + ".com"
    };
    window.location = location;

    var history = {
      state: null,
      replaceState: function (_st, _title, nextUrl) {
        var str = String(nextUrl || "");
        var qIdx = str.indexOf("?");
        if (qIdx >= 0) {
          location.pathname = str.slice(0, qIdx) || "/";
          location.search = str.slice(qIdx);
        } else {
          location.pathname = str || "/";
          location.search = "";
        }
      }
    };
    window.history = history;

    function setTimeout(fn, ms) {
      __timers.push(fn);
      return __timers.length;
    }
    function clearTimeout() {}
    function getComputedStyle() { return { backgroundColor: "rgb(19, 28, 46)" }; }
    function MutationObserver(cb) { __mutationCb = cb; }
    MutationObserver.prototype.observe = function () {};

    var __input = { id: "code", value: "" };
    var __btn = {
      id: "btn",
      disabled: false,
      click: function () { __form.requestSubmit(__btn); }
    };
    var __form = {
      id: "f",
      classList: { contains: function () { return false; } },
      requestSubmit: function () {
        __submittedCodes.push(__input.value);
        window.fetch("/api/v1/auth/pair", { method: "POST", body: JSON.stringify({ pairing_code: __input.value }) });
      }
    };

    var document = {
      readyState: "complete",
      documentElement: {
        getAttribute: function () { return "dark"; },
        className: "",
        classList: { contains: function () { return false; }, add: function () {} }
      },
      body: {
        classList: { contains: function () { return false; } }
      },
      addEventListener: function () {},
      getElementById: function (id) {
        if (id === "code") return __input;
        if (id === "f") return __form;
        if (id === "btn") return __btn;
        return null;
      }
    };
    window.document = document;
    window.matchMedia = function () { return { matches: true, addEventListener: function () {} }; };
    window.addEventListener = function () {};

    window.fetch = function (_url, _init) {
      return new Promise(function (resolve, reject) {
        __pendingFetchResolve = resolve;
        __pendingFetchReject = reject;
      });
    };

    window.webkit = {
      messageHandlers: {
        agyNative: {
          postMessage: function (payload) {
            if (payload && payload.type === "pairCodeConsumed") {
              __paired = payload;
              __consumedCount += 1;
            }
          }
        }
      }
    };
    window.AgyNative = {
      onThemeChanged: function () {},
      onPairCodeConsumed: function (attemptId, origin, gatewayId) {
        __paired = {attemptId:attemptId, origin:origin, gatewayId:gatewayId};
        __consumedCount += 1;
      }
    };

    function __flushTimers() {
      var list = __timers.slice();
      __timers = [];
      for (var i = 0; i < list.length; i++) list[i]();
    }
    """

    _ = ctx.evaluateScript(harness)
    _ = ctx.evaluateScript(bridgeJS)
    expectEqual(jsErrors, [], "M03.\(platform).jsNoSyntaxOrInitError")

    expectEqual(ctx.evaluateScript("__consumedCount")?.toInt32(), 0, "M03.\(platform).notConsumedBeforeSubmitTimer")

    _ = ctx.evaluateScript("__flushTimers()")
    expectEqual(ctx.evaluateScript("__submittedCodes.length")?.toInt32(), 1, "M03.\(platform).submittedOnce")
    expectEqual(ctx.evaluateScript("__submittedCodes[0]")?.toString(), "code_slow_77", "M03.\(platform).filledCode")
    expectEqual(ctx.evaluateScript("__consumedCount")?.toInt32(), 0, "M03.\(platform).notConsumedWhileInFlight")

    _ = ctx.evaluateScript("__pendingFetchReject(new Error('offline'));")
    expectEqual(ctx.evaluateScript("__consumedCount")?.toInt32(), 0, "M03.\(platform).notConsumedOnNetworkError")
    _ = ctx.evaluateScript("if (__mutationCb) __mutationCb(); __flushTimers();")
    expectEqual(ctx.evaluateScript("__submittedCodes.length")?.toInt32(), 1, "M03.\(platform).noInfiniteRetryLoopOnMutation")

    _ = ctx.evaluateScript("""
    __btn.click();
    __pendingFetchResolve({
      status: 200, ok: true,
      clone: function () { return {json: function () {
        return Promise.resolve({device_id:"demo-device", gateway_id:"GB", device_token:"discard"});
      }}; }
    });
    """)
    expectEqual(ctx.evaluateScript("__paired.attemptId")?.toString(), "attempt-r5", "M03.attemptId")
    expectEqual(ctx.evaluateScript("__paired.origin")?.toString(), httpsU(pubDomain), "M03.origin")
    expectEqual(ctx.evaluateScript("__paired.gatewayId")?.toString(), "GB", "M03.gatewayId")
    expectEqual(ctx.evaluateScript("typeof __paired.device_token")?.toString(), "undefined", "M03.noDeviceToken")
    expectEqual(ctx.evaluateScript("__consumedCount")?.toInt32(), 1, "M03.\(platform).consumedOnceAfter200OK")
    expectEqual(ctx.evaluateScript("location.search")?.toString(), "?cascade=c1&gw=GB", "M03.\(platform).cleanedPairCodePreservingCascade")

    _ = ctx.evaluateScript("if (__mutationCb) __mutationCb(); __flushTimers();")
    expectEqual(ctx.evaluateScript("__consumedCount")?.toInt32(), 1, "M03.\(platform).idempotentSingleConsume")
}

private func testM03NativeReloadPolicy() {
    let tokA = UUID()
    let tokB = UUID()
    let withPair = URL(string: httpsU("\(pubDomain)/?pair_code=code42"))!
    let bareRoot = URL(string: httpsU("\(pubDomain)/"))!
    let bareNoSlash = URL(string: httpsU(pubDomain))!
    let withCascadeAndPair = URL(string: httpsU("\(pubDomain)/?cascade=abc-123&pair_code=code42"))!
    let withCascadeOnly = URL(string: httpsU("\(pubDomain)/?cascade=abc-123"))!
    let withDifferentPair = URL(string: httpsU("\(pubDomain)/?pair_code=code99"))!
    let differentHost = URL(string: httpU("192.168.1.20:58900/"))!

    expectTrue(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withPair,
            previousToken: tokA,
            nextURL: bareRoot,
            nextToken: tokA,
            hasLoadError: false
        ),
        "M03.reloadPolicy.skipWhenOnlyPairCodeRemoved"
    )
    expectTrue(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withPair,
            previousToken: tokA,
            nextURL: bareNoSlash,
            nextToken: tokA,
            hasLoadError: false
        ),
        "M03.reloadPolicy.skipWhenOnlyPairCodeRemovedEmptyRootPath"
    )
    expectTrue(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withCascadeAndPair,
            previousToken: tokA,
            nextURL: withCascadeOnly,
            nextToken: tokA,
            hasLoadError: false
        ),
        "M03.reloadPolicy.skipPreservingOtherQueryItems"
    )

    // Manual reload (token changed), main-frame load error, new pair code, or host switch MUST reload
    expectFalse(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withPair,
            previousToken: tokA,
            nextURL: bareRoot,
            nextToken: tokB,
            hasLoadError: false
        ),
        "M03.reloadPolicy.reloadWhenTokenChanged"
    )
    expectFalse(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withPair,
            previousToken: tokA,
            nextURL: bareRoot,
            nextToken: tokA,
            hasLoadError: true
        ),
        "M03.reloadPolicy.reloadWhenHasLoadError"
    )
    expectFalse(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withPair,
            previousToken: tokA,
            nextURL: withDifferentPair,
            nextToken: tokA,
            hasLoadError: false
        ),
        "M03.reloadPolicy.reloadWhenPairCodeChanged"
    )
    expectFalse(
        LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: withPair,
            previousToken: tokA,
            nextURL: differentHost,
            nextToken: tokA,
            hasLoadError: false
        ),
        "M03.reloadPolicy.reloadWhenHostChanged"
    )
}

private func testM03BridgeScripts() {
    guard let iosJS = extractIOSBridgeJS() else {
        failures.append("Failed to extract iOS nativeBridgeScript")
        return
    }
    guard let androidJS = extractAndroidBridgeJS() else {
        failures.append("Failed to extract Android ANDROID_NATIVE_BRIDGE_JS")
        return
    }
    runBridgeJSM03Scenario(platform: "ios", bridgeJS: iosJS)
    runBridgeJSM03Scenario(platform: "android", bridgeJS: androidJS)
}

private func testM07PendingCascadeAckStateMachine() {
    let ctx = JSContext()!
    _ = ctx.evaluateScript("var window = this; var __opened = []; window.location = {search: '?gw=GA'};")

    // 1. Cold start: workbench not ready (__agyOpenCascade undefined) -> returns "PENDING" and preserves pending navigation
    var tracker = CascadeNavigationTracker()
    let nav1 = tracker.enqueue(cascadeId: "cas-alpha-001", eventId: "ev-cold-1", nodeId: "local", gatewayId: "GA")
    expectEqual(nav1, PendingCascadeNavigation(eventId: "ev-cold-1", cascadeId: "cas-alpha-001", nodeId: "local", gatewayId: "GA"), "M07.cold.enqueued")

    let script1 = CascadeNavigationTracker.buildDispatchScript(for: nav1!)
    let resNotReady = ctx.evaluateScript(script1)?.toString()
    expectEqual(resNotReady, "PENDING", "M07.cold.returnsPendingBeforeReady")
    expectFalse(tracker.acknowledge(rawResult: resNotReady, attemptedEventId: "ev-cold-1"), "M07.cold.notClearedOnPending")
    expectEqual(tracker.pending, nav1, "M07.cold.preservedUntilReady")

    // 2. Workbench mounts window.__agyOpenCascade -> didFinish re-evaluates -> delivers once and returns "ACK:ev-cold-1"
    _ = ctx.evaluateScript("window.__agyOpenCascade = function (cid) { __opened.push(cid); return true; };")
    let resReady = ctx.evaluateScript(script1)?.toString()
    expectEqual(resReady, "ACK:ev-cold-1", "M07.cold.returnsAckWhenReady")
    expectEqual(ctx.evaluateScript("__opened.length")?.toInt32(), 1, "M07.cold.invokedOnce")
    expectEqual(ctx.evaluateScript("__opened[0]")?.toString(), "cas-alpha-001", "M07.cold.openedTarget")
    expectTrue(tracker.acknowledge(rawResult: resReady, attemptedEventId: "ev-cold-1"), "M07.cold.clearedOnMatchingAck")
    expectEqual(tracker.pending, nil, "M07.cold.pendingIsNilAfterAck")

    // 3. Reload / user switches session: pending is nil, and duplicate evaluation with same eventId is idempotent in JS
    let dupEval = ctx.evaluateScript(script1)?.toString()
    expectEqual(dupEval, "ACK:ev-cold-1", "M07.reload.idempotentJsAck")
    expectEqual(ctx.evaluateScript("__opened.length")?.toInt32(), 1, "M07.reload.neverReInvokesSameEventId")

    // 4. Hot start + cx_ cross-engine thread notification (+ Android JSON-quoted ACK compatibility)
    let navCx = tracker.enqueue(cascadeId: "cx_thr_codex_42", eventId: "ev-hot-cx", nodeId: "local", gatewayId: "GA")!
    let scriptCx = CascadeNavigationTracker.buildDispatchScript(for: navCx)
    let resCx = ctx.evaluateScript(scriptCx)?.toString()
    expectEqual(resCx, "ACK:ev-hot-cx", "M07.cx.returnsAck")
    expectEqual(ctx.evaluateScript("__opened[1]")?.toString(), "cx_thr_codex_42", "M07.cx.openedCodexThread")
    expectTrue(tracker.acknowledge(rawResult: "\"ACK:ev-hot-cx\"", attemptedEventId: "ev-hot-cx"), "M07.cx.handlesQuotedAck")
    expectEqual(tracker.pending, nil, "M07.cx.cleared")

    // 5. Two consecutive notifications: stale ACK from ev-A must NOT clear newly arrived ev-B!
    _ = tracker.enqueue(cascadeId: "cas-first", eventId: "ev-A")
    let navB = tracker.enqueue(cascadeId: "cas-second", eventId: "ev-B")
    expectFalse(tracker.acknowledge(rawResult: "ACK:ev-A", attemptedEventId: "ev-A"), "M07.race.staleAckIgnored")
    expectEqual(tracker.pending, navB, "M07.race.newerNotificationPreserved")
    expectTrue(tracker.acknowledge(rawResult: "ACK:ev-B", attemptedEventId: "ev-B"), "M07.race.newerAckClears")
    expectEqual(tracker.pending, nil, "M07.race.emptyAfterNewerAck")
}

private func testBatch5AM01M02M07M08Regressions() {
    // M01/M02: fc/fd-prefixed public domains are NOT IPv6 ULA private hosts
    expectFalse(PairingLinkParser.isPrivateOrLocalHost("fdocs.example.com"), "B5A.M02.fdocsIsPublic")
    expectFalse(PairingLinkParser.isPrivateOrLocalHost("fcloud.example.com"), "B5A.M02.fcloudIsPublic")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("fd7a:115c:a1e0::1"), "B5A.M02.ulaIPv6IsPrivate")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("fe80::1"), "B5A.M02.linkLocalIPv6IsPrivate")

    expectEqual(
        PairingLinkParser.parse("fdocs.example.com")?.primaryURL,
        httpsU("fdocs.example.com"),
        "B5A.M02.fdocsDirect"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=fdocs.example.com"))?.primaryURL,
        httpsU("fdocs.example.com"),
        "B5A.M02.fdocsPairURI"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=fcloud.example.com"))?.primaryURL,
        httpsU("fcloud.example.com"),
        "B5A.M02.fcloudPairURI"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=box.local&ssl=1"))?.primaryURL,
        httpsU("box.local"),
        "B5A.M02.boxLocalSsl1"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=box.local&port=443"))?.primaryURL,
        httpsU("box.local"),
        "B5A.M02.boxLocalPort443"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=box.local&port=443&ssl=0"))?.primaryURL,
        httpU("box.local:443"),
        "B5A.M02.boxLocalPort443Ssl0"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=\(pubDomain)&ssl=0"))?.primaryURL,
        httpU(pubDomain),
        "B5A.M02.pubSsl0Port80"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=\(pubDomain)&port=443&ssl=0"))?.primaryURL,
        httpU("\(pubDomain):443"),
        "B5A.M02.pubPort443Ssl0"
    )

    // M07/H04: Per-cascade event dedup (C1 done:3 does NOT drop C2 done:3) + 3-arg signature + cross-shell redirect PENDING
    var tracker = CascadeNavigationTracker()
    let c1 = tracker.enqueue(cascadeId: "C1", eventId: "done:3", nodeId: "node-1", gatewayId: "gw-1")
    expectTrue(c1 != nil, "B5A.M07.c1Enqueued")
    expectTrue(tracker.acknowledge(rawResult: "ACK:done:3", attemptedEventId: "done:3"), "B5A.M07.c1Acked")
    expectEqual(tracker.enqueue(cascadeId: "C1", eventId: "done:3", nodeId: "node-1", gatewayId: "gw-1"), nil, "B5A.M07.c1DuplicateBlocked")
    let c2 = tracker.enqueue(cascadeId: "C2", eventId: "done:3", nodeId: "node-1", gatewayId: "gw-1")
    expectTrue(c2 != nil, "B5A.M07.c2SameEventNumberAccepted")

    let ctx = JSContext()!
    _ = ctx.evaluateScript("""
    var window = this;
    var __calls = [];
    window.location = {
      pathname: "/desktop",
      search: "?gw=gw-alpha",
      assign: function (u) { __calls.push(["assign", u]); },
      replace: function (u) { __calls.push(["replace", u]); }
    };
    window.__agyOpenCascade = function (cid, nid, meta) {
      __calls.push([cid, typeof nid, String(nid || ""), meta ? meta.gatewayId : ""]);
      if (cid.indexOf("cx_") === 0) {
        window.location.assign("/chatgpt?thread=" + cid.slice(3) + "&node=" + encodeURIComponent(nid || ""));
        return;
      }
      return true;
    };
    """)
    let navCrossShell = PendingCascadeNavigation(eventId: "evt-cx", cascadeId: "cx_thread9", nodeId: "node-B", gatewayId: "gw-alpha")
    let crossRes = ctx.evaluateScript(CascadeNavigationTracker.buildDispatchScript(for: navCrossShell))?.toString()
    expectEqual(crossRes, "PENDING", "B5A.M07.crossShellRedirectHoldsPending")
    expectEqual(ctx.evaluateScript("__calls[0][1]")?.toString(), "string", "B5A.M07.secondArgIsStringNodeId")
    expectEqual(ctx.evaluateScript("__calls[0][2]")?.toString(), "node-B", "B5A.M07.secondArgMatchesNodeB")
    expectEqual(ctx.evaluateScript("__calls[0][3]")?.toString(), "gw-alpha", "B5A.M07.thirdArgCarriesGatewayId")

    // M08: document.open/write/close root replacement rebinds MutationObserver onto new body & ignores detached old body
    guard let iosJS = extractIOSBridgeJS(), let androidJS = extractAndroidBridgeJS() else {
        failures.append("B5A.M08.extractBridgeFailed")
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
        function URLSearchParams(qs) {
          this._map = {};
          var s = String(qs || "");
          if (s.charAt(0) === "?") s = s.slice(1);
          if (s) {
            var parts = s.split("&");
            for (var i = 0; i < parts.length; i++) {
              var kv = parts[i].split("=");
              var k = decodeURIComponent(kv[0] || "");
              var v = decodeURIComponent(kv.slice(1).join("=") || "");
              if (k) this._map[k] = v;
            }
          }
        }
        URLSearchParams.prototype.get = function (k) {
          return Object.prototype.hasOwnProperty.call(this._map, k) ? this._map[k] : null;
        };
        URLSearchParams.prototype.has = function (k) {
          return Object.prototype.hasOwnProperty.call(this._map, k);
        };
        URLSearchParams.prototype.set = function (k, v) { this._map[k] = v; };
        URLSearchParams.prototype.delete = function (k) {
          delete this._map[k];
        };
        URLSearchParams.prototype.toString = function () { return ""; };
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
        window.history = { state: null, replaceState: function () {} };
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
          onPairCodeConsumed: function () {}
        };
        """
        _ = m08Ctx.evaluateScript(domHarness)
        _ = m08Ctx.evaluateScript(script)
        _ = m08Ctx.evaluateScript("flushAll(); document.body.style.backgroundColor = 'white'; flushAll();")
        let regular = m08Ctx.evaluateScript("JSON.stringify(reports)")?.toString()
        expectEqual(regular, "[true,false]", "B5A.M08.\(platform).regularThemeReports")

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
        expectEqual(m08Errors, [], "B5A.M08.\(platform).noJSError")
        expectEqual(m08Ctx.evaluateScript("detachedCount")?.toInt32(), 0, "B5A.M08.\(platform).detachedOldBodyIgnored")
        expectEqual(m08Ctx.evaluateScript("JSON.stringify(reports)")?.toString(), "[true]", "B5A.M08.\(platform).afterRewriteReportsDark")
    }
}

private func testFourthReviewM01M02M03M07Regressions() {
    let tenEdge = "10.edge." + "example" + ".com"
    let proxy192 = "192.168.proxy." + "example" + ".com"
    let fdocs = "fdocs." + "example" + ".com"

    // M01: Numeric-label public domains must NOT match private IPv4 prefix heuristics
    expectFalse(PairingLinkParser.isPrivateOrLocalHost(tenEdge), "R4.M01.tenEdgePublic")
    expectFalse(PairingLinkParser.isPrivateOrLocalHost(proxy192), "R4.M01.proxy192Public")
    expectFalse(PairingLinkParser.isPrivateOrLocalHost("10.20.30.300"), "R4.M01.invalidOctetNotPrivateIP")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("10.0.0.5"), "R4.M01.real10Private")
    expectTrue(PairingLinkParser.isPrivateOrLocalHost("192.168.50.9"), "R4.M01.real192Private")

    expectEqual(PairingLinkParser.parse(agyPair("code=test&host=\(tenEdge)"))?.primaryURL, httpsU(tenEdge), "R4.M01.tenEdgeURI")
    expectEqual(PairingLinkParser.parse(agyPair("code=test&host=\(proxy192)"))?.primaryURL, httpsU(proxy192), "R4.M01.proxy192URI")
    expectEqual(PairingLinkParser.parse(agyPair("code=test&host=\(fdocs)"))?.primaryURL, httpsU(fdocs), "R4.M01.fdocsURI")

    // M02: Scheme-prefixed host without inline port honors explicit port query param; conflicting inline vs query port fails closed
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=https%3A%2F%2Fbox.local&port=58943"))?.primaryURL,
        httpsU("box.local:58943"),
        "R4.M02.schemeHostHonorsExplicitPort"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=https%3A%2F%2Fbox.local%3A58943&port=58943"))?.primaryURL,
        httpsU("box.local:58943"),
        "R4.M02.matchingInlineAndQueryPort"
    )
    expectEqual(
        PairingLinkParser.parse(agyPair("code=test&host=https%3A%2F%2Fbox.local%3A8443&port=58943")),
        nil,
        "R4.M02.conflictingInlineAndQueryPortFailsClosed"
    )

    // M03: Mounted workbench without matching auth request or with different pair code MUST NOT consume pending pair code
    if let iosJS = extractIOSBridgeJS(), let androidJS = extractAndroidBridgeJS() {
        for (platform, script) in [("ios", iosJS), ("android", androidJS)] {
            let ctx = JSContext()!
            _ = ctx.evaluateScript("""
            var window = this;
            var __consumed = 0;
            var __timers = [];
            function URLSearchParams(qs) {
              this._map = {};
              var s = String(qs || "");
              if (s.charAt(0) === "?") s = s.slice(1);
              if (s) {
                var parts = s.split("&");
                for (var i = 0; i < parts.length; i++) {
                  var kv = parts[i].split("=");
                  var k = decodeURIComponent(kv[0] || "");
                  var v = decodeURIComponent(kv.slice(1).join("=") || "");
                  if (k) this._map[k] = v;
                }
              }
            }
            URLSearchParams.prototype.get = function (k) { return Object.prototype.hasOwnProperty.call(this._map, k) ? this._map[k] : null; };
            URLSearchParams.prototype.has = function (k) { return Object.prototype.hasOwnProperty.call(this._map, k); };
            URLSearchParams.prototype.set = function (k, v) { this._map[k] = v; };
            URLSearchParams.prototype.delete = function (k) { delete this._map[k]; };
            URLSearchParams.prototype.toString = function () { return ""; };
            window.location = { pathname: "/desktop", search: "?pair_code=demo", hash: "", origin: "https" + ":" + "//" + "gw." + "example" + ".com" };
            window.history = { state: null, replaceState: function () {} };
            function setTimeout(fn) { __timers.push(fn); return __timers.length; }
            function clearTimeout() {}
            function getComputedStyle() { return { backgroundColor: "rgb(0, 0, 0)" }; }
            function MutationObserver(cb) { this.cb = cb; }
            MutationObserver.prototype.observe = function () {};
            window.document = {
              readyState: "complete",
              documentElement: { className: "", getAttribute: function () { return null; }, classList: { contains: function () { return false; }, add: function () {} } },
              body: { classList: { contains: function () { return false; } } },
              addEventListener: function () {},
              getElementById: function () { return null; }
            };
            window.matchMedia = function () { return { matches: true, addEventListener: function () {} }; };
            window.addEventListener = function () {};
            window.__agyOpenCascade = function () { return false; };
            window.fetch = function () {
              return Promise.resolve({
                status: 200,
                ok: true,
                clone: function () { return { headers: { get: function () { return "application/json"; } }, json: function () { return Promise.resolve({ ok: true }); } }; }
              });
            };
            window.webkit = { messageHandlers: { agyNative: { postMessage: function (p) { if (p && p.type === "pairCodeConsumed") __consumed += 1; } } } };
            window.AgyNative = { onThemeChanged: function () {}, onPairCodeConsumed: function () { __consumed += 1; } };
            """)
            _ = ctx.evaluateScript(script)
            _ = ctx.evaluateScript("for (var i = 0; i < __timers.length; i++) __timers[i]();")
            expectEqual(ctx.evaluateScript("__consumed")?.toInt32(), 0, "R4.M03.\(platform).mountedShellWithoutAuthNeverConsumes")
            _ = ctx.evaluateScript("window.fetch('/api/v1/auth/pair', { method: 'POST', body: JSON.stringify({ pairing_code: 'different' }) });")
            expectEqual(ctx.evaluateScript("__consumed")?.toInt32(), 0, "R4.M03.\(platform).differentPairCodeNeverConsumes")
        }
    }

    // M07: Distinct attempt tokens when eventId collides across C1/C2 + cross-gateway dispatch guard + paired gatewayIDs & relative APNs hint
    var nav = CascadeNavigationTracker()
    let a = nav.enqueue(cascadeId: "C1", eventId: "done:3", nodeId: "node-A", gatewayId: "GA")!
    let b = nav.enqueue(cascadeId: "C2", eventId: "done:3", nodeId: "node-B", gatewayId: "GB")!
    expectFalse(a.eventId == b.eventId, "R4.M07.distinctAttemptEventTokens")
    expectFalse(nav.acknowledge(rawResult: "ACK:" + a.eventId, attemptedEventId: a.eventId), "R4.M07.staleC1AckRejected")
    expectEqual(nav.pending, b, "R4.M07.c2PendingPreserved")
    expectFalse(nav.isAcknowledged(eventId: b.eventId, cascadeId: b.cascadeId, nodeId: b.nodeId, gatewayId: b.gatewayId), "R4.M07.c2NotAckedYet")

    let gwCtx = JSContext()!
    _ = gwCtx.evaluateScript("""
    var window = this;
    var __opened = [];
    window.location = {
      pathname: "/chatgpt",
      search: "?gw=GA&node=node-A&thread=old",
      href: "http" + ":" + "//" + "local-gw/chatgpt?gw=GA&node=node-A&thread=old"
    };
    window.__agyOpenCascade = function (cid) { __opened.push(cid); return true; };
    """)
    let scriptGB = CascadeNavigationTracker.buildDispatchScript(for: PendingCascadeNavigation(eventId: "evt-77", cascadeId: "cx_shared", nodeId: "node-B", gatewayId: "GB"))
    expectEqual(gwCtx.evaluateScript(scriptGB)?.toString(), "PENDING", "R4.M07.crossGatewayBlockedOnGA")
    expectEqual(gwCtx.evaluateScript("__opened.length")?.toInt32(), 0, "R4.M07.crossGatewayZeroCallsOnGA")

    MainActor.assumeIsolated {
        let suiteName = "agy.r4.m07.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suiteName)!
        defer { defaults.removePersistentDomain(forName: suiteName) }
        let store = GatewayStore(defaults: defaults)
        let hostA = "a." + "example" + ".com"
        let hostB = "b." + "example" + ".com"
        store.connect(parsed: PairingLinkParser.parse(agyPair("code=test&host=\(hostB)"))!)
        store.connect(parsed: PairingLinkParser.parse(agyPair("code=test&host=\(hostA)"))!)
        expectTrue(store.profiles.allSatisfy { ($0.gatewayID ?? "").isEmpty == false }, "R4.M07.nonNilGatewayIDsAfterPairing")
        let matchedUnknown = store.routeToGatewayForNotification(
            gatewayID: "GB",
            gatewayURLHint: "/chatgpt?thread=shared&gw=GB&node=node-B",
            cascadeID: "cx_shared",
            nodeID: "node-B"
        )
        expectFalse(matchedUnknown, "R4.M07.relativeHintUnknownGatewayNotMatched")
        expectEqual(store.activeProfile?.primaryURL, httpsU(hostA), "R4.M07.activeProfileUnchangedOnMismatch")
    }
}

private func testVerifiedPairingAndNotificationRoute() {
    let push: [AnyHashable: Any] = [
        "gateway_id": "GB", "node_id": "node-B", "cascade_id": "cx_t", "event_id": "event",
        "url": "/chatgpt?thread=t&node=node-B&gw=GB"
    ]
    expectEqual(PendingCascadeNavigation.fromNotification(push, fallbackEventID: "fallback"),
                PendingCascadeNavigation(eventId: "event", cascadeId: "cx_t", nodeId: "node-B", gatewayId: "GB"),
                "R5.apnsValid")
    for (key, value) in ["gatewayId": "GA", "nodeId": "node-A", "cascade": "cx_other",
                         "url": "/chatgpt?thread=t&node=node-A&gw=GB"] {
        var conflicting = push
        conflicting[key] = value
        expectEqual(PendingCascadeNavigation.fromNotification(conflicting, fallbackEventID: ""), nil,
                    "R5.apnsConflict." + key)
    }
    MainActor.assumeIsolated {
        let suite = "agy.r5.pair.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = GatewayStore(defaults: defaults)
        let base = httpsU(pubDomain)
        store.connect(parsed: PairingLinkParser.parse(agyPair("code=first&host=\(pubDomain)&lan=192.168.1.10"))!)
        let old = store.reloadToken
        store.connect(parsed: PairingLinkParser.parse(agyPair("code=second&host=\(pubDomain)&gw=GB"))!)
        let current = store.reloadToken
        let page = URL(string: base)!
        let pairingURL = store.buildLaunchURL()
        expectFalse(store.canDeliverNotificationToActiveGateway(gatewayID: "GB"), "R5.unverifiedQr")
        expectFalse(store.completePairing(attempt: old, pageURL: page, gatewayID: "GB"), "R5.latePair")
        expectFalse(store.completePairing(attempt: current, pageURL: URL(string: base + ":58943")!, gatewayID: "GB"), "R5.otherPort")
        expectFalse(store.completePairing(attempt: current, pageURL: page, gatewayID: "GA"), "R5.wrongGateway")
        expectEqual(store.pendingPairCode, "second", "R5.currentCode")
        expectTrue(store.completePairing(attempt: current, pageURL: page, gatewayID: "GB"), "R5.validPair")
        expectTrue(LaunchURLNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            previousURL: pairingURL, previousToken: current, nextURL: store.buildLaunchURL()!,
            nextToken: current, hasLoadError: false, verifiedGatewayID: "GB"
        ), "R5.doNotReloadPairedPage")
        expectFalse(store.completePairing(attempt: current, pageURL: page, gatewayID: "GA"), "R5.ignoreDuplicate")
        expectEqual(store.pendingPairCode, nil, "R5.cleared")
        let reopened = GatewayStore(defaults: defaults)
        expectTrue(reopened.canDeliverNotificationToActiveGateway(gatewayID: "GB"), "R5.reopenVerified")
        expectFalse(reopened.canDeliverNotificationToActiveGateway(gatewayID: nil), "R5.missingGateway")
        expectFalse(reopened.canDeliverNotificationToActiveGateway(gatewayID: "GB", gatewayURLHint: "/?gw=GA"), "R5.conflictingGateway")
        let original = reopened.activeProfile!
        let retry = PairingLinkParser.parse(agyPair("code=retry&host=\(pubDomain)&lan=192.168.1.12"))!
        reopened.connect(parsed: retry)
        expectEqual(reopened.activeProfile, original, "repeatScan.noPrematureUpdate")
        expectEqual(reopened.nextFallbackEndpoint(), nil, "repeatScan.unverifiedAlias")
        expectEqual(GatewayStore(defaults: defaults).activeProfile, original, "repeatScan.reopen")
        let retryToken = reopened.reloadToken
        expectFalse(reopened.completePairing(attempt: retryToken, pageURL: page, gatewayID: "GA"), "repeatScan.wrongGateway")
        expectFalse(reopened.completePairing(attempt: retryToken, pageURL: URL(string: retry.fallbackURL!)!, gatewayID: "GB"), "repeatScan.wrongOrigin")
        reopened.selectProfile(original.id)
        expectFalse(reopened.completePairing(attempt: retryToken, pageURL: page, gatewayID: "GB"), "repeatScan.cancel")
        expectEqual(reopened.nextFallbackEndpoint(), nil, "repeatScan.cancelledAlias")
        reopened.connect(parsed: retry)
        expectTrue(reopened.completePairing(attempt: reopened.reloadToken, pageURL: page, gatewayID: "GB"), "repeatScan.success")
        expectEqual(GatewayStore(defaults: defaults).activeProfile?.fallbackURL, retry.fallbackURL, "repeatScan.verifiedAlias")
        reopened.connect(parsed: PairingLinkParser.parse(agyPair("code=other&host=\(pubDomain)&gw=GC"))!)
        expectEqual(reopened.activeProfile?.verifiedGatewayID, nil, "repeatScan.otherGatewayUntrusted")
        expectFalse(reopened.completePairing(attempt: reopened.reloadToken, pageURL: page, gatewayID: "GB"), "repeatScan.otherGatewayMismatch")
        reopened.connect(parsed: PairingLinkParser.parse(agyPair("code=third&host=alt.\(pubDomain)"))!)
        expectTrue(reopened.completePairing(attempt: reopened.reloadToken, pageURL: reopened.buildLaunchURL()!, gatewayID: "GA"), "R5.legacyQrVerified")
        expectFalse(reopened.routeToGatewayForNotification(gatewayID: "GB", gatewayURLHint: nil, cascadeID: "cx_t", nodeID: nil), "R5.missingNode")
        expectTrue(reopened.routeToGatewayForNotification(gatewayID: "GB", gatewayURLHint: "/chatgpt?gw=GB&node=local", cascadeID: "cx_t", nodeID: "local"), "R5.switchToVerifiedGateway")
        expectEqual(reopened.activeProfile?.primaryURL, base, "R5.switchOrigin")
    }
    let ctx = JSContext()!
    _ = ctx.evaluateScript("var window=this;var calls=0;window.location={};window.__agyOpenCascade=function(){calls++;return true;};")
    for (gw, node) in [("GB", "local"), ("", "local"), ("GB", "")] {
        let nav = PendingCascadeNavigation(eventId: "r5", cascadeId: "cx_t", nodeId: node, gatewayId: gw)
        expectEqual(ctx.evaluateScript(CascadeNavigationTracker.buildDispatchScript(for: nav))?.toString(), "PENDING", "R5.unknownDestination")
    }
    let nav = PendingCascadeNavigation(eventId: "conflict", cascadeId: "cx_t", nodeId: "local", gatewayId: "GB")
    _ = ctx.evaluateScript("window.location.search='?gw=GB&gateway_id=GA'")
    expectEqual(ctx.evaluateScript(CascadeNavigationTracker.buildDispatchScript(for: nav))?.toString(), "PENDING", "R5.conflictingAliases")
    expectEqual(ctx.evaluateScript("calls")?.toInt32(), 0, "R5.unknownDestinationZeroCalls")
    _ = ctx.evaluateScript("window.location.search='?gw=GB';window.__agyOpenCascade=function(){}")
    expectEqual(ctx.evaluateScript(CascadeNavigationTracker.buildDispatchScript(for: nav))?.toString(), "PENDING", "R5.noImplicitAck")
}

private func testFallbackAndSessionLinks() {
    for raw in ["123456", "manual-code", "ab_CD-12"] {
        expectTrue(PairingLinkParser.isBareScanCode(raw), "scan.bareCode")
    }
    for raw in ["localhost", "host.local", pubDomain, agyPair("host=box.local&code=123456")] {
        expectFalse(PairingLinkParser.isBareScanCode(raw), "scan.gateway")
    }
    expectEqual(PairingLinkParser.parse("myhost")?.primaryURL, httpsU("myhost"), "scan.manualHostStillValid")
    MainActor.assumeIsolated {
        let suite = "agy.mobile.route.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = GatewayStore(defaults: defaults)
        let parsed = PairingLinkParser.parse(agyPair("host=\(pubDomain)&code=first&lan=box.local&relay=relay.\(pubDomain)"))!
        store.connect(parsed: parsed)
        let primary = store.reloadToken
        expectTrue(store.tryAutomaticFallback(attempt: primary), "fallback.first")
        expectEqual(store.currentBaseURLString, parsed.fallbackURL, "fallback.lan")
        expectFalse(store.tryAutomaticFallback(attempt: primary), "fallback.ignoreOldFailure")
        store.recordLoadSuccess(attempt: primary)
        expectTrue(store.tryAutomaticFallback(attempt: store.reloadToken), "fallback.second")
        expectEqual(store.currentBaseURLString, parsed.extraURLs.first, "fallback.relay")
        expectFalse(store.tryAutomaticFallback(attempt: store.reloadToken), "fallback.noLoop")
        expectEqual(store.pendingPairCode, "first", "fallback.keepCode")
        store.triggerReload()
        expectTrue(store.tryAutomaticFallback(attempt: store.reloadToken), "fallback.manualRetry")
        expectEqual(store.currentBaseURLString, parsed.primaryURL, "fallback.retryPrimary")
        store.recordLoadSuccess(attempt: store.reloadToken)
        expectTrue(store.tryAutomaticFallback(attempt: store.reloadToken), "fallback.resetAfterSuccess")
        store.recordLoadSuccess(attempt: store.reloadToken)
        expectTrue(store.tryAutomaticFallback(attempt: store.reloadToken), "fallback.reuseRecoveredPrimary")
        expectEqual(store.currentBaseURLString, parsed.primaryURL, "fallback.recoveredPrimary")

        expectTrue(store.completePairing(attempt: store.reloadToken, pageURL: store.buildLaunchURL()!, gatewayID: "GA"), "session.paired")
        let session = URL(string: "agy" + sep + "session/cx_task?gw=GA&node=node-A")!
        expectTrue(store.handleIncomingURL(session), "session.open")
        expectEqual(store.buildLaunchURL()?.absoluteString, httpsU(pubDomain) + "/chatgpt?thread=task&node=node-A&gw=GA", "session.codexRoute")
        let wrong = URL(string: "antigravity" + sep + "cascade/cas?gw=GB")!
        expectFalse(store.handleIncomingURL(wrong), "session.rejectOtherGateway")
        let conflict = URL(string: "agy" + sep + "cascade/cas?node=A&node_id=B")!
        expectFalse(store.handleIncomingURL(conflict), "session.rejectConflictingNodes")
        let legacy = URL(string: "antigravity" + sep + "cascade/cas%26more?action=review")!
        expectTrue(store.handleIncomingURL(legacy), "session.legacy")
        expectEqual(store.buildLaunchURL()?.absoluteString, httpsU(pubDomain) + "/desktop?cascade=cas%26more&gw=GA", "session.escapedRoute")
    }
}

@main
enum Batch04A1ReviewTestsRunner {
    static func main() {
        testM01SharedVectors()
        testM02IPv6AndFailClosedPairingSchemes()
        testM03BridgeScripts()
        testM03NativeReloadPolicy()
        testM07PendingCascadeAckStateMachine()
        testBatch5AM01M02M07M08Regressions()
        testFourthReviewM01M02M03M07Regressions()
        testVerifiedPairingAndNotificationRoute()
        testFallbackAndSessionLinks()

        if failures.isEmpty {
            print("PASS: All Swift & JavaScriptCore Batch04A1 tests passed.")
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
