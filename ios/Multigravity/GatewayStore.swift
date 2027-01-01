import Combine
import CryptoKit
import Foundation
import Security

struct GatewayProfile: Identifiable, Codable, Equatable, Sendable {
    let id: String
    var name: String
    var primaryURL: String
    var fallbackURL: String?
    var extraURLs: [String]
    var gatewayID: String?
    var gatewayIDVerified: Bool?
    var loggedInUsername: String?
    var verifiedGatewayID: String? { gatewayIDVerified == true ? gatewayID : nil }
    var lastUsedAt: Date

    init(
        id: String = UUID().uuidString,
        name: String,
        primaryURL: String,
        fallbackURL: String? = nil,
        extraURLs: [String] = [],
        gatewayID: String? = nil,
        gatewayIDVerified: Bool? = nil,
        loggedInUsername: String? = nil,
        lastUsedAt: Date = Date()
    ) {
        self.id = id
        self.name = name
        self.primaryURL = primaryURL
        self.fallbackURL = fallbackURL
        self.extraURLs = extraURLs
        self.gatewayID = gatewayID
        self.gatewayIDVerified = gatewayIDVerified
        self.loggedInUsername = loggedInUsername
        self.lastUsedAt = lastUsedAt
    }

    var allCandidateURLs: [String] {
        var result: [String] = []
        for raw in [primaryURL, fallbackURL].compactMap({ $0 }) + extraURLs {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty, !result.contains(trimmed) {
                result.append(trimmed)
            }
        }
        return result
    }
}

struct ParsedGatewayAddress: Equatable, Sendable {
    let name: String
    let primaryURL: String
    let fallbackURL: String?
    let extraURLs: [String]
    let gatewayID: String?

    nonisolated init(
        name: String,
        primaryURL: String,
        fallbackURL: String? = nil,
        extraURLs: [String] = [],
        gatewayID: String? = nil
    ) {
        self.name = name
        self.primaryURL = primaryURL
        self.fallbackURL = fallbackURL
        self.extraURLs = extraURLs
        let cleanGw = gatewayID?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.gatewayID = (cleanGw?.isEmpty == false) ? cleanGw : nil
    }
}

struct PKCEPair: Equatable, Sendable {
    let verifier: String
    let challenge: String
}

enum PKCEHelper {
    nonisolated static func generate() -> PKCEPair {
        var raw = [UInt8](repeating: 0, count: 48)
        let status = SecRandomCopyBytes(kSecRandomDefault, raw.count, &raw)
        if status != errSecSuccess {
            for idx in raw.indices {
                raw[idx] = UInt8.random(in: 0...255)
            }
        }
        let verifier = base64URLEncode(Data(raw))
        let challenge = computeChallenge(verifier: verifier)
        return PKCEPair(verifier: verifier, challenge: challenge)
    }

    nonisolated static func computeChallenge(verifier: String) -> String {
        let digest = SHA256.hash(data: Data(verifier.utf8))
        return base64URLEncode(Data(digest))
    }

    nonisolated static func base64URLEncode(_ data: Data) -> String {
        data.base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }
}

final class GatewayLocalNetworkSession: NSObject, URLSessionDelegate {
    static let sharedDelegate = GatewayLocalNetworkSession()
    static let shared: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 8
        config.timeoutIntervalForResource = 12
        return URLSession(configuration: config, delegate: sharedDelegate, delegateQueue: nil)
    }()

    func urlSession(
        _ session: URLSession,
        didReceive challenge: URLAuthenticationChallenge,
        completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
    ) {
        if challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
           let trust = challenge.protectionSpace.serverTrust,
           PairingLinkParser.isPrivateOrLocalHost(challenge.protectionSpace.host)
        {
            completionHandler(.useCredential, URLCredential(trust: trust))
            return
        }
        completionHandler(.performDefaultHandling, nil)
    }
}

struct GatewayProbeResult: Equatable, Sendable {
    let baseURL: String
    let reachable: Bool
    let isAccountsV2: Bool
    let isLegacyV1: Bool
    let initialized: Bool
    let authenticated: Bool
    let oidcEnabled: Bool
    let oidcDisplayName: String?
    let gatewayID: String?
    let gatewayName: String?
    let version: String?
    let errorMessage: String?

    var statusSummary: String {
        if !reachable {
            return errorMessage ?? "无法连接到该网关地址"
        }
        if isLegacyV1 {
            return "检测到旧版 v1 网关，请先将服务端升级至 v2.0.0+"
        }
        let verLabel = (version?.isEmpty == false) ? "v\(version!.trimmingCharacters(in: CharacterSet(charactersIn: "vV")))" : "v2.0"
        if !initialized {
            return "已检测到网关 · \(verLabel) · 待初始化管理员密码"
        }
        if oidcEnabled {
            let idp = oidcDisplayName?.isEmpty == false ? oidcDisplayName! : "OIDC"
            return "已检测到网关 · \(verLabel) · 支持密码与 \(idp) 登录"
        }
        return "已检测到网关 · \(verLabel) · 支持账号密码登录"
    }
}

enum GatewayProber {
    static func probe(baseURL: String) async -> GatewayProbeResult {
        let cleanBase = baseURL.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard let statusURL = URL(string: cleanBase + "/api/v1/auth/status") else {
            return GatewayProbeResult(
                baseURL: cleanBase, reachable: false, isAccountsV2: false, isLegacyV1: false,
                initialized: false, authenticated: false, oidcEnabled: false, oidcDisplayName: nil,
                gatewayID: nil, gatewayName: nil, version: nil, errorMessage: "地址格式无效"
            )
        }
        var req = URLRequest(url: statusURL, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 5)
        req.httpMethod = "GET"
        do {
            let (data, resp) = try await GatewayLocalNetworkSession.shared.data(for: req)
            guard let http = resp as? HTTPURLResponse else {
                return GatewayProbeResult(
                    baseURL: cleanBase, reachable: false, isAccountsV2: false, isLegacyV1: false,
                    initialized: false, authenticated: false, oidcEnabled: false, oidcDisplayName: nil,
                    gatewayID: nil, gatewayName: nil, version: nil, errorMessage: "无有效 HTTP 响应"
                )
            }
            if http.statusCode == 404 || http.statusCode == 410 {
                return GatewayProbeResult(
                    baseURL: cleanBase, reachable: true, isAccountsV2: false, isLegacyV1: true,
                    initialized: false, authenticated: false, oidcEnabled: false, oidcDisplayName: nil,
                    gatewayID: nil, gatewayName: nil, version: nil, errorMessage: nil
                )
            }
            guard http.statusCode == 200,
                  let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
            else {
                return GatewayProbeResult(
                    baseURL: cleanBase, reachable: false, isAccountsV2: false, isLegacyV1: false,
                    initialized: false, authenticated: false, oidcEnabled: false, oidcDisplayName: nil,
                    gatewayID: nil, gatewayName: nil, version: nil, errorMessage: "网关返回异常状态 (\(http.statusCode))"
                )
            }
            let authMode = (obj["auth_mode"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let isV2 = (authMode == "accounts_v2") || (obj["initialized"] is Bool)
            let gwID = (obj["gateway_id"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let gwName = (obj["gateway_name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let ver = (obj["version"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let oidcName = (obj["oidc_display_name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            return GatewayProbeResult(
                baseURL: cleanBase,
                reachable: true,
                isAccountsV2: isV2,
                isLegacyV1: !isV2,
                initialized: (obj["initialized"] as? Bool) ?? false,
                authenticated: (obj["authenticated"] as? Bool) ?? false,
                oidcEnabled: (obj["oidc_enabled"] as? Bool) ?? false,
                oidcDisplayName: (oidcName?.isEmpty == false) ? oidcName : nil,
                gatewayID: (gwID?.isEmpty == false) ? gwID : nil,
                gatewayName: (gwName?.isEmpty == false) ? gwName : nil,
                version: (ver?.isEmpty == false) ? ver : nil,
                errorMessage: nil
            )
        } catch {
            return GatewayProbeResult(
                baseURL: cleanBase, reachable: false, isAccountsV2: false, isLegacyV1: false,
                initialized: false, authenticated: false, oidcEnabled: false, oidcDisplayName: nil,
                gatewayID: nil, gatewayName: nil, version: nil, errorMessage: "无法连接：\(error.localizedDescription)"
            )
        }
    }
}

enum PairingLinkParser {
    private nonisolated static let schemeSeparator = ":" + "//"
    private nonisolated static let retiredSchemes: Set<String> = ["agy", "multigravity", "antigravity"]

    nonisolated static func deriveEndpointGatewayID(_ primaryURL: String) -> String {
        "origin:" + primaryURL.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    nonisolated static func sameOrigin(_ lhs: URL?, _ rhs: URL?) -> Bool {
        guard let lhs, let rhs, let scheme = lhs.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              scheme == rhs.scheme?.lowercased(),
              let host = normalizeHostKey(lhs.host), host == normalizeHostKey(rhs.host)
        else { return false }
        let defaultPort = scheme == "https" ? 443 : 80
        return (lhs.port ?? defaultPort) == (rhs.port ?? defaultPort)
    }

    nonisolated static func normalizeHostKey(_ rawHost: String?) -> String? {
        guard let rawHost else { return nil }
        let cleaned = rawHost
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            .lowercased()
        return cleaned.isEmpty ? nil : cleaned
    }

    nonisolated static func isValidIPv4Literal(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = trimmed.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4 else { return false }
        for part in parts {
            guard (1...3).contains(part.count),
                  part.allSatisfy({ $0 >= "0" && $0 <= "9" }),
                  let val = Int(part),
                  (0...255).contains(val)
            else {
                return false
            }
        }
        return true
    }

    nonisolated static func isPrivateOrLocalHost(_ rawHost: String) -> Bool {
        guard let host = normalizeHostKey(rawHost) else { return false }

        if host == "localhost"
            || host == "::1"
            || host == "::"
            || host.hasSuffix(".local")
            || host.hasSuffix(".lan")
            || host.hasSuffix(".home.arpa")
        {
            return true
        }

        if isValidIPv4Literal(host) {
            let octets = host.split(separator: ".", omittingEmptySubsequences: false).compactMap { Int($0) }
            guard octets.count == 4 else { return false }
            if octets[0] == 0 && octets[1] == 0 && octets[2] == 0 && octets[3] == 0 {
                return true
            }
            if octets[0] == 127 || octets[0] == 10 {
                return true
            }
            if octets[0] == 192 && octets[1] == 168 {
                return true
            }
            if octets[0] == 169 && octets[1] == 254 {
                return true
            }
            if octets[0] == 172, (16...31).contains(octets[1]) {
                return true
            }
            if octets[0] == 100, (64...127).contains(octets[1]) {
                return true
            }
            return false
        }

        if isValidBareIPv6Literal(host) {
            let firstGroup = String(host.prefix { $0 != ":" })
            if !firstGroup.isEmpty, let word = UInt16(firstGroup, radix: 16) {
                if (word & 0xFE00) == 0xFC00 || (word & 0xFFC0) == 0xFE80 {
                    return true
                }
            }
            return false
        }

        return false
    }

    nonisolated static func isValidBareIPv6Literal(_ raw: String) -> Bool {
        let candidate = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !candidate.isEmpty,
              !candidate.hasPrefix("["),
              !candidate.hasSuffix("]"),
              !candidate.contains(schemeSeparator),
              candidate.filter({ $0 == ":" }).count >= 2,
              !candidate.contains(":::")
        else {
            return false
        }
        if candidate.hasPrefix(":") && !candidate.hasPrefix("::") {
            return false
        }
        if candidate.hasSuffix(":") && !candidate.hasSuffix("::") {
            return false
        }
        for scalar in candidate.unicodeScalars {
            let v = scalar.value
            let isHex = (0x30...0x39).contains(v) || (0x41...0x46).contains(v) || (0x61...0x66).contains(v)
            if !isHex && v != 0x3A && v != 0x2E {
                return false
            }
        }

        let doubleColonParts = candidate.components(separatedBy: "::")
        guard doubleColonParts.count == 1 || doubleColonParts.count == 2 else {
            return false
        }

        let leftTokens = doubleColonParts[0].isEmpty
            ? []
            : doubleColonParts[0].split(separator: ":", omittingEmptySubsequences: false).map(String.init)
        let rightTokens = (doubleColonParts.count == 2 && !doubleColonParts[1].isEmpty)
            ? doubleColonParts[1].split(separator: ":", omittingEmptySubsequences: false).map(String.init)
            : []

        if leftTokens.contains(where: \.isEmpty) || rightTokens.contains(where: \.isEmpty) {
            return false
        }

        let allTokens = leftTokens + rightTokens
        var groupCount = 0
        for (idx, token) in allTokens.enumerated() {
            if token.contains(".") {
                guard idx == allTokens.count - 1 else { return false }
                let octets = token.split(separator: ".", omittingEmptySubsequences: false)
                guard octets.count == 4 else { return false }
                for oct in octets {
                    guard !oct.isEmpty, oct.count <= 3, let val = Int(oct), (0...255).contains(val) else {
                        return false
                    }
                }
                groupCount += 2
            } else {
                guard (1...4).contains(token.count), UInt16(token, radix: 16) != nil else {
                    return false
                }
                groupCount += 1
            }
        }

        if doubleColonParts.count == 2 {
            return groupCount < 8
        }
        return groupCount == 8
    }

    nonisolated static func formatBaseURL(host: String, port: Int, ssl: Bool) -> String {
        let scheme = (ssl ? "https" : "http") + schemeSeparator
        let bareHost = host
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        let cleanHost = bareHost.contains(":") ? "[\(bareHost)]" : bareHost
        if (ssl && port == 443) || (!ssl && port == 80) {
            return "\(scheme)\(cleanHost)"
        }
        return "\(scheme)\(cleanHost):\(port)"
    }

    nonisolated static func isRetiredPairingScheme(_ raw: String) -> Bool {
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        for scheme in retiredSchemes {
            if lower.hasPrefix(scheme + schemeSeparator + "pair") {
                return true
            }
        }
        return false
    }

    /// Parses full `http(s)://...` URLs or bare `host[:port]` (including bare IPv6)
    /// into a normalized gateway address. Retired pairing URI schemes fail closed.
    nonisolated static func parseGatewayURL(_ rawInput: String) -> ParsedGatewayAddress? {
        let trimmed = rawInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !trimmed.contains("\n"), !trimmed.contains("\r") else { return nil }
        if isRetiredPairingScheme(trimmed) {
            return nil
        }

        let lower = trimmed.lowercased()
        let httpPrefix = "http" + schemeSeparator
        let httpsPrefix = "https" + schemeSeparator
        let hasScheme = lower.hasPrefix(httpPrefix) || lower.hasPrefix(httpsPrefix)
        var working = trimmed

        if !hasScheme {
            guard !trimmed.contains(schemeSeparator) else {
                return nil
            }
            let splitIndex = trimmed.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? trimmed.endIndex
            let hostPart = String(trimmed[..<splitIndex]).trimmingCharacters(in: .whitespacesAndNewlines)
            guard !hostPart.isEmpty else {
                return nil
            }
            let rawSuffix = String(trimmed[splitIndex...])
            let suffix = (rawSuffix.hasPrefix("?") || rawSuffix.hasPrefix("#")) ? "/\(rawSuffix)" : rawSuffix

            if isValidBareIPv6Literal(hostPart) {
                let isLocal = isPrivateOrLocalHost(hostPart)
                working = isLocal
                    ? "\(httpPrefix)[\(hostPart)]:58900\(suffix)"
                    : "\(httpsPrefix)[\(hostPart)]\(suffix)"
            } else if hostPart.hasPrefix("[") {
                guard let end = hostPart.firstIndex(of: "]") else {
                    return nil
                }
                let bareHost = String(hostPart[hostPart.index(after: hostPart.startIndex)..<end])
                guard isValidBareIPv6Literal(bareHost) else {
                    return nil
                }
                let afterBracket = String(hostPart[hostPart.index(after: end)...])
                let hasPort: Bool
                if afterBracket.isEmpty {
                    hasPort = false
                } else if afterBracket.hasPrefix(":") {
                    let portStr = String(afterBracket.dropFirst())
                    guard let parsedPort = Int(portStr), (1...65535).contains(parsedPort) else {
                        return nil
                    }
                    hasPort = true
                } else {
                    return nil
                }
                let isLocal = isPrivateOrLocalHost(bareHost)
                working = isLocal
                    ? (hasPort ? "\(httpPrefix)\(hostPart)\(suffix)" : "\(httpPrefix)\(hostPart):58900\(suffix)")
                    : "\(httpsPrefix)\(hostPart)\(suffix)"
            } else {
                guard !hostPart.contains("["), !hostPart.contains("]") else {
                    return nil
                }
                let colonCount = hostPart.filter({ $0 == ":" }).count
                guard colonCount <= 1 else {
                    return nil
                }
                let bareHost: String
                let hasPort: Bool
                if colonCount == 1, let colon = hostPart.firstIndex(of: ":") {
                    bareHost = String(hostPart[..<colon])
                    let portStr = String(hostPart[hostPart.index(after: colon)...])
                    guard !bareHost.isEmpty, let parsedPort = Int(portStr), (1...65535).contains(parsedPort) else {
                        return nil
                    }
                    hasPort = true
                } else {
                    bareHost = hostPart
                    hasPort = false
                }
                let isLocal = isPrivateOrLocalHost(bareHost)
                working = isLocal
                    ? (hasPort ? "\(httpPrefix)\(hostPart)\(suffix)" : "\(httpPrefix)\(hostPart):58900\(suffix)")
                    : "\(httpsPrefix)\(hostPart)\(suffix)"
            }
        }

        guard let components = URLComponents(string: working),
              let scheme = components.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              let host = components.host,
              !host.isEmpty
        else {
            return nil
        }

        let bareHost = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if bareHost.contains(":"), !isValidBareIPv6Literal(bareHost) {
            return nil
        }

        let ssl = (scheme == "https")
        let port: Int
        if let explicitPort = components.port {
            guard (1...65535).contains(explicitPort) else { return nil }
            port = explicitPort
        } else {
            port = ssl ? 443 : 80
        }
        let primaryURL = formatBaseURL(host: bareHost, port: port, ssl: ssl)

        let queryGw = components.queryItems?.first(where: {
            let key = $0.name.lowercased()
            return key == "gw" || key == "gateway_id" || key == "gatewayid"
        })?.value?.trimmingCharacters(in: .whitespacesAndNewlines)

        return ParsedGatewayAddress(
            name: bareHost,
            primaryURL: primaryURL,
            fallbackURL: nil,
            extraURLs: [],
            gatewayID: (queryGw?.isEmpty == false) ? queryGw : nil
        )
    }
}

struct PendingCascadeNavigation: Equatable, Sendable {
    nonisolated static func fromNotification(_ userInfo: [AnyHashable: Any], fallbackEventID: String) -> Self? {
        var gateways = Set<String>(), nodes = Set<String>(), cascades = Set<String>(), events = Set<String>()
        func collect(_ name: String, _ raw: String?) {
            let value = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            switch name.lowercased() {
            case "gw", "gateway_id", "gatewayid": gateways.insert(value)
            case "node", "node_id", "nodeid", "mgy_node", "sourcenodeid", "source_node_id": nodes.insert(value)
            case "cascade", "cascade_id", "cascadeid": cascades.insert(value)
            case "thread": cascades.insert(value.isEmpty || value.hasPrefix("cx_") ? value : "cx_" + value)
            case "event_id", "eventid": if !value.isEmpty { events.insert(value) }
            default: break
            }
        }
        for (key, value) in userInfo {
            if let key = key as? String { collect(key, value as? String) }
        }
        for key in ["url", "gateway_url", "origin"] {
            guard let raw = userInfo[key] as? String, !raw.isEmpty else { continue }
            guard let link = URLComponents(string: raw) else { return nil }
            for item in link.queryItems ?? [] { collect(item.name, item.value) }
        }
        guard gateways.count == 1, let gateway = gateways.first, !gateway.isEmpty,
              nodes.count == 1, let node = nodes.first, !node.isEmpty,
              cascades.count == 1, let cascade = cascades.first, !cascade.isEmpty, cascade != "cx_",
              events.count <= 1 else { return nil }
        return Self(eventId: events.first ?? fallbackEventID, cascadeId: cascade, nodeId: node, gatewayId: gateway)
    }

    let eventId: String
    let cascadeId: String
    let nodeId: String?
    let gatewayId: String?

    nonisolated init(
        eventId: String,
        cascadeId: String,
        nodeId: String? = nil,
        gatewayId: String? = nil
    ) {
        self.eventId = eventId
        self.cascadeId = cascadeId
        let cleanNode = nodeId?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.nodeId = (cleanNode?.isEmpty == false) ? cleanNode : nil
        let cleanGw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.gatewayId = (cleanGw?.isEmpty == false) ? cleanGw : nil
    }
}

struct CascadeNavigationTracker: Sendable {
    private(set) var pending: PendingCascadeNavigation?
    private var acknowledgedKeys: [String] = []
    private var issuedEventTokens: Set<String> = []
    private var rawKeyByToken: [String: String] = [:]
    private var attemptSeq: Int = 0

    nonisolated init(pending: PendingCascadeNavigation? = nil) {
        self.pending = pending
        if let pending {
            issuedEventTokens.insert(pending.eventId)
            rawKeyByToken[pending.eventId] = Self.dedupKey(for: pending)
        }
    }

    private nonisolated static func dedupKey(for nav: PendingCascadeNavigation) -> String {
        "\(nav.gatewayId ?? "")|\(nav.nodeId ?? "")|\(nav.cascadeId)|\(nav.eventId)"
    }

    nonisolated mutating func cancelPending(attemptedEventId: String? = nil) {
        if let raw = attemptedEventId?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty {
            if pending?.eventId == raw {
                pending = nil
            }
        } else {
            pending = nil
        }
    }

    nonisolated func isAcknowledged(
        eventId: String,
        cascadeId: String? = nil,
        nodeId: String? = nil,
        gatewayId: String? = nil
    ) -> Bool {
        let cleanEid = eventId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanEid.isEmpty else { return false }
        if let mappedKey = rawKeyByToken[cleanEid] {
            return acknowledgedKeys.contains(mappedKey)
        }
        if let cascadeId {
            let nav = PendingCascadeNavigation(
                eventId: cleanEid,
                cascadeId: cascadeId.trimmingCharacters(in: .whitespacesAndNewlines),
                nodeId: nodeId,
                gatewayId: gatewayId
            )
            return acknowledgedKeys.contains(Self.dedupKey(for: nav))
        }
        let suffix = "|\(cleanEid)"
        return acknowledgedKeys.contains(where: { $0.hasSuffix(suffix) })
    }

    @discardableResult
    nonisolated mutating func enqueue(
        cascadeId: String,
        eventId: String = UUID().uuidString,
        nodeId: String? = nil,
        gatewayId: String? = nil
    ) -> PendingCascadeNavigation? {
        let cleanCid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanEid = eventId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanCid.isEmpty, !cleanEid.isEmpty else { return nil }
        let rawNav = PendingCascadeNavigation(
            eventId: cleanEid,
            cascadeId: cleanCid,
            nodeId: nodeId,
            gatewayId: gatewayId
        )
        let rawKey = Self.dedupKey(for: rawNav)
        guard !acknowledgedKeys.contains(rawKey) else { return nil }
        let attemptToken: String
        if !issuedEventTokens.contains(cleanEid) {
            attemptToken = cleanEid
        } else {
            var candidate: String
            repeat {
                attemptSeq += 1
                candidate = "\(cleanEid)#\(attemptSeq)"
            } while issuedEventTokens.contains(candidate)
            attemptToken = candidate
        }
        issuedEventTokens.insert(attemptToken)
        rawKeyByToken[attemptToken] = rawKey
        let nav = PendingCascadeNavigation(
            eventId: attemptToken,
            cascadeId: cleanCid,
            nodeId: nodeId,
            gatewayId: gatewayId
        )
        pending = nav
        return nav
    }

    nonisolated static func normalizeEvaluationResult(_ raw: Any?) -> String? {
        guard let str = raw as? String else { return nil }
        var trimmed = str.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.count >= 2, trimmed.hasPrefix("\""), trimmed.hasSuffix("\"") {
            trimmed.removeFirst()
            trimmed.removeLast()
            trimmed = trimmed
                .replacingOccurrences(of: "\\\"", with: "\"")
                .replacingOccurrences(of: "\\\\", with: "\\")
        }
        return trimmed.isEmpty ? nil : trimmed
    }

    @discardableResult
    nonisolated mutating func acknowledge(
        rawResult: Any?,
        attemptedEventId: String
    ) -> Bool {
        let cleanAttempt = attemptedEventId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanAttempt.isEmpty,
              let current = pending,
              current.eventId == cleanAttempt,
              let normalized = Self.normalizeEvaluationResult(rawResult),
              normalized == "ACK:\(cleanAttempt)"
        else {
            return false
        }
        let key = rawKeyByToken[current.eventId] ?? Self.dedupKey(for: current)
        if !acknowledgedKeys.contains(key) {
            acknowledgedKeys.append(key)
            if acknowledgedKeys.count > 64 {
                acknowledgedKeys.removeFirst(acknowledgedKeys.count - 64)
            }
        }
        pending = nil
        return true
    }

    nonisolated static func jsStringLiteral(_ value: String) -> String {
        var out = "\""
        for scalar in value.unicodeScalars {
            switch scalar.value {
            case 0x22: out += "\\\""
            case 0x5C: out += "\\\\"
            case 0x08: out += "\\b"
            case 0x0C: out += "\\f"
            case 0x0A: out += "\\n"
            case 0x0D: out += "\\r"
            case 0x09: out += "\\t"
            case 0x3C: out += "\\u003c"
            case 0x3E: out += "\\u003e"
            case 0x2028: out += "\\u2028"
            case 0x2029: out += "\\u2029"
            case 0x00...0x1F:
                out += String(format: "\\u%04x", scalar.value)
            default:
                out.unicodeScalars.append(scalar)
            }
        }
        out += "\""
        return out
    }

    nonisolated static func buildDispatchScript(for navigation: PendingCascadeNavigation) -> String {
        let eidLit = jsStringLiteral(navigation.eventId)
        let cidLit = jsStringLiteral(navigation.cascadeId)
        let nidLit = jsStringLiteral(navigation.nodeId ?? "")
        let gwLit = jsStringLiteral(navigation.gatewayId ?? "")
        return """
        (function(){try{var eid=\(eidLit);var cid=\(cidLit);var nid=\(nidLit);var gwid=\(gwLit);if(!cid||!eid){return "PENDING";}var readPageGw=function(){var loc=window.location||{},id="",conflict=false;var add=function(v){v=String(v||"").trim();if(!v)return;if(id&&v!==id)conflict=true;id=v;};var query=function(q){if(!q)return;var text=String(q).split("#")[0],i=text.indexOf("?");if(i>=0)text=text.slice(i+1);text.split("&").forEach(function(item){var p=item.indexOf("=");if(p<0)return;var k=decodeURIComponent(item.slice(0,p)).toLowerCase();if(k==="gw"||k==="gateway_id"||k==="gatewayid")add(decodeURIComponent(item.slice(p+1)));});};if(loc.href&&loc.href.indexOf("?")>=0)query(loc.href);query(loc.search);query(window.__MGY_ENTRY_SEARCH__);add(window.__MGY_GATEWAY_ID__);add(window.__AGY_GATEWAY_ID__);return conflict?"":id;};var pageGw=readPageGw();if(!gwid||!nid||pageGw!==gwid){return "PENDING";}var key=gwid+"|"+nid+"|"+cid+"|"+eid;var st=(window.__AGY_CASCADE_NAV_STATE__=window.__AGY_CASCADE_NAV_STATE__||{});if(st[key]==="done"||window.__AGY_LAST_ACKED_CASCADE_KEY__===key){st[key]="done";return "ACK:" + eid;}if(st[key]==="inflight"){return "INFLIGHT:" + eid;}var rts=(window.__AGY_CASCADE_REDIRECT_TS__=window.__AGY_CASCADE_REDIRECT_TS__||{});if(rts[key]&&(Date.now()-rts[key])<300){return "PENDING";}if(typeof window.__agyOpenCascade === "function"){if(window.__agyOpenCascade.__mgyEngineWrapped===true&&!window.__MGY_DESKTOP_POWER_TOOLS_LOADED__&&cid.indexOf("cx_")!==0){return "PENDING";}var isNotReady=function(v){return v==null||v===false||v==="PENDING"||(!!v&&typeof v==="object"&&(v.ok===false||v.ready===false||v.pending===true||v.redirecting===true||v.status==="pending"||v.status==="retry"));};var meta={eventId:eid,cascadeId:cid,nodeId:nid,gatewayId:gwid};var loc=window.location;var curPath=(loc&&typeof loc.pathname==="string")?loc.pathname:"";var didRedirect=false;var origAssign=null;var origReplace=null;var hookedLoc=false;if(loc){try{if(typeof loc.assign==="function"){origAssign=loc.assign;loc.assign=function(){didRedirect=true;return origAssign.apply(this,arguments);};hookedLoc=true;}if(typeof loc.replace==="function"){origReplace=loc.replace;loc.replace=function(){didRedirect=true;return origReplace.apply(this,arguments);};hookedLoc=true;}}catch(_){}}st[key]="inflight";var res;try{res=nid?window.__agyOpenCascade(cid,nid,meta):window.__agyOpenCascade(cid,undefined,meta);}catch(_){delete st[key];return "PENDING";}finally{if(hookedLoc&&loc){try{if(origAssign)loc.assign=origAssign;if(origReplace)loc.replace=origReplace;}catch(_){}}}if(!didRedirect&&curPath){if(curPath.indexOf("/desktop")===0&&cid.indexOf("cx_")===0){didRedirect=true;}else if(curPath.indexOf("/chatgpt")===0&&cid.indexOf("cx_")!==0&&(!window.state||String(window.state.activeThreadId||"")!==cid)){didRedirect=true;}}if(didRedirect){delete st[key];rts[key]=Date.now();return "PENDING";}if(isNotReady(res)){delete st[key];return "PENDING";}if(res&&(typeof res==="object"||typeof res==="function")&&typeof res.then==="function"){res.then(function(ok){if(isNotReady(ok)){if(st[key]==="inflight")delete st[key];return;}st[key]="done";window.__AGY_LAST_ACKED_CASCADE_KEY__=key;try{if(window.webkit&&window.webkit.messageHandlers&&window.webkit.messageHandlers.agyNative){window.webkit.messageHandlers.agyNative.postMessage({type:"cascadeNavAck",eventId:eid});}}catch(_){}try{if(window.AgyNative&&typeof window.AgyNative.onCascadeNavAck==="function"){window.AgyNative.onCascadeNavAck(eid);}}catch(_){}},function(){if(st[key]==="inflight")delete st[key];});return "INFLIGHT:" + eid;}st[key]="done";window.__AGY_LAST_ACKED_CASCADE_KEY__=key;return "ACK:" + eid;}return "PENDING";}catch(_){return "PENDING";}})()
        """
    }
}

enum GatewayPushRegistrationBuilder {
    nonisolated static let sessionCookieName = "agy_sess"

    struct PreparedRequest: Sendable {
        let urlRequest: URLRequest
    }

    enum VerificationOutcome: Equatable, Sendable {
        case succeeded
        case failed
    }

    nonisolated static func matchingCookies(from cookies: [HTTPCookie], forHost host: String) -> [HTTPCookie] {
        let lowerHost = host
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            .lowercased()
        guard !lowerHost.isEmpty else { return [] }
        return cookies.filter { cookie in
            let domain = cookie.domain
                .trimmingCharacters(in: CharacterSet(charactersIn: ".[]"))
                .lowercased()
            return lowerHost == domain || lowerHost.hasSuffix("." + domain)
        }
    }

    nonisolated static func hasAuthenticatedSessionCookie(_ matchingCookies: [HTTPCookie]) -> Bool {
        matchingCookies.contains { cookie in
            cookie.name.lowercased() == sessionCookieName &&
                !cookie.value.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        }
    }

    nonisolated static func buildRequest(
        pageURL: URL,
        token: String,
        apnsEnv: String,
        lang: String,
        cookies: [HTTPCookie]
    ) -> PreparedRequest? {
        let cleanToken = token.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !cleanToken.isEmpty,
              let scheme = pageURL.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let host = pageURL.host,
              !host.isEmpty
        else {
            return nil
        }

        let matchedCookies = matchingCookies(from: cookies, forHost: host)
        guard hasAuthenticatedSessionCookie(matchedCookies) else {
            return nil
        }

        let payload: [String: Any] = [
            "platform": "ios",
            "token_type": "alert",
            "token": cleanToken,
            "apns_env": apnsEnv,
            "notifications_enabled": true,
            "live_activities_enabled": false,
            "lang": String(lang.prefix(12))
        ]
        guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else {
            return nil
        }

        var directComps = URLComponents()
        directComps.scheme = scheme
        directComps.host = host
        directComps.port = pageURL.port
        directComps.path = "/api/v1/device/push-token"
        guard let directURL = directComps.url else { return nil }

        var req = URLRequest(url: directURL, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 10)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("same-origin", forHTTPHeaderField: "Sec-Fetch-Site")
        if let cookieHeader = HTTPCookie.requestHeaderFields(with: matchedCookies)["Cookie"],
           !cookieHeader.isEmpty
        {
            req.setValue(cookieHeader, forHTTPHeaderField: "Cookie")
        }
        var originComps = URLComponents()
        originComps.scheme = scheme
        originComps.host = host
        originComps.port = pageURL.port
        if let origin = originComps.url?.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")) {
            req.setValue(origin, forHTTPHeaderField: "Origin")
        }
        req.httpBody = bodyData
        return PreparedRequest(urlRequest: req)
    }

    nonisolated static func verifyResponse(
        data: Data?,
        response: URLResponse?,
        error: Error?
    ) -> VerificationOutcome {
        guard error == nil, let http = response as? HTTPURLResponse else {
            return .failed
        }
        return (200...299).contains(http.statusCode) ? .succeeded : .failed
    }
}

@MainActor
final class GatewayStore: ObservableObject {
    private static let profilesKey = "agy_pwa_gateway_profiles_v1"
    private static let activeIDKey = "agy_pwa_active_gateway_id_v1"

    @Published private(set) var profiles: [GatewayProfile] = []
    @Published private(set) var activeProfileID: String?
    @Published private(set) var activeEndpointOverride: String?
    @Published var pendingDeepLinkPath: String?
    @Published var reloadToken = UUID()
    @Published var retiredLinkNotice: String?

    private var failedEndpoints = Set<String>()
    private let defaults: UserDefaults

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        load()
    }

    var activeProfile: GatewayProfile? {
        guard let activeProfileID else { return nil }
        return profiles.first(where: { $0.id == activeProfileID })
    }

    var currentBaseURLString: String? {
        if let override = activeEndpointOverride, !override.isEmpty {
            return override
        }
        return activeProfile?.primaryURL
    }

    var currentAllowedHosts: Set<String> {
        var hosts = Set<String>()
        if let profile = activeProfile {
            for candidate in profile.allCandidateURLs {
                if let host = PairingLinkParser.normalizeHostKey(URL(string: candidate)?.host) {
                    hosts.insert(host)
                }
            }
        }
        return hosts
    }

    func clearRetiredLinkNotice() {
        retiredLinkNotice = nil
    }

    func connectHost(
        primaryURL: String,
        fallbackURL: String? = nil,
        name: String? = nil,
        gatewayID: String? = nil,
        verified: Bool = false
    ) {
        let now = Date()
        let cleanPrimary = primaryURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanPrimary.isEmpty else { return }
        let cleanFallback = fallbackURL?.trimmingCharacters(in: .whitespacesAndNewlines)
        let effectiveFallback = (cleanFallback?.isEmpty == false && cleanFallback != cleanPrimary) ? cleanFallback : nil
        let cleanGw = gatewayID?.trimmingCharacters(in: .whitespacesAndNewlines)
        let effectiveGw = (cleanGw?.isEmpty == false) ? cleanGw : nil
        let fallbackHostLabel = URL(string: cleanPrimary)?.host ?? cleanPrimary
        let cleanName = name?.trimmingCharacters(in: .whitespacesAndNewlines)
        let effectiveName = (cleanName?.isEmpty == false) ? cleanName! : fallbackHostLabel

        if let idx = profiles.firstIndex(where: {
            PairingLinkParser.sameOrigin(URL(string: $0.primaryURL), URL(string: cleanPrimary))
        }) {
            var updated = profiles[idx]
            if let cleanName, !cleanName.isEmpty {
                updated.name = cleanName
            }
            if let effectiveFallback {
                updated.fallbackURL = effectiveFallback
            }
            if let effectiveGw {
                updated.gatewayID = effectiveGw
                if verified {
                    updated.gatewayIDVerified = true
                }
            }
            updated.lastUsedAt = now
            profiles[idx] = updated
            activeProfileID = updated.id
        } else {
            let profile = GatewayProfile(
                name: effectiveName,
                primaryURL: cleanPrimary,
                fallbackURL: effectiveFallback,
                extraURLs: [],
                gatewayID: effectiveGw ?? PairingLinkParser.deriveEndpointGatewayID(cleanPrimary),
                gatewayIDVerified: verified && effectiveGw != nil,
                loggedInUsername: nil,
                lastUsedAt: now
            )
            profiles.insert(profile, at: 0)
            activeProfileID = profile.id
        }

        activeEndpointOverride = nil
        pendingDeepLinkPath = nil
        sortProfiles()
        save()
        triggerReload()
    }

    func recordAuthSession(
        attempt: UUID,
        pageURL: URL,
        gatewayID: String?,
        gatewayName: String?,
        username: String?,
        authenticated: Bool
    ) {
        guard reloadToken == attempt,
              let base = currentBaseURLString,
              PairingLinkParser.sameOrigin(pageURL, URL(string: base)),
              let idx = profiles.firstIndex(where: { $0.id == activeProfileID })
        else {
            return
        }
        var updated = profiles[idx]
        var changed = false

        if let gw = gatewayID?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty {
            if updated.gatewayID != gw || updated.gatewayIDVerified != true {
                updated.gatewayID = gw
                updated.gatewayIDVerified = true
                changed = true
            }
        }
        if let gn = gatewayName?.trimmingCharacters(in: .whitespacesAndNewlines), !gn.isEmpty {
            let hostLabel = URL(string: updated.primaryURL)?.host ?? ""
            if updated.name == hostLabel || updated.name.isEmpty {
                updated.name = gn
                changed = true
            }
        }
        let nextUser: String? = authenticated ? username?.trimmingCharacters(in: .whitespacesAndNewlines).nilIfEmpty : nil
        if updated.loggedInUsername != nextUser {
            updated.loggedInUsername = nextUser
            changed = true
        }
        if changed {
            profiles[idx] = updated
            save()
        }
    }

    func selectProfile(_ id: String) {
        guard let idx = profiles.firstIndex(where: { $0.id == id }) else { return }
        profiles[idx].lastUsedAt = Date()
        activeProfileID = id
        activeEndpointOverride = nil
        pendingDeepLinkPath = nil
        sortProfiles()
        save()
        triggerReload()
    }

    private static func makeNotificationDeepLinkPath(
        cascadeID: String,
        nodeID: String?,
        gatewayID: String?
    ) -> String {
        let cleanCid = cascadeID.trimmingCharacters(in: .whitespacesAndNewlines)
        var comps = URLComponents()
        var items: [URLQueryItem] = []
        if cleanCid.hasPrefix("cx_") {
            comps.path = "/chatgpt"
            let rawTid = String(cleanCid.dropFirst(3)).trimmingCharacters(in: .whitespacesAndNewlines)
            if !rawTid.isEmpty {
                items.append(URLQueryItem(name: "thread", value: rawTid))
            }
        } else {
            comps.path = "/desktop"
            if !cleanCid.isEmpty {
                items.append(URLQueryItem(name: "cascade", value: cleanCid))
            }
        }
        if let node = nodeID?.trimmingCharacters(in: .whitespacesAndNewlines), !node.isEmpty {
            items.append(URLQueryItem(name: "node", value: node))
        }
        if let gw = gatewayID?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty {
            items.append(URLQueryItem(name: "gw", value: gw))
        }
        comps.queryItems = items.isEmpty ? nil : items
        return comps.string ?? "/?cascade=\(cleanCid)"
    }

    private static func notificationGatewayID(_ id: String?, _ hint: String?) -> String? {
        var ids = Set<String>()
        if let id { ids.insert(id.trimmingCharacters(in: .whitespacesAndNewlines)) }
        if let hint, let items = URLComponents(string: hint)?.queryItems {
            for item in items where ["gw", "gateway_id", "gatewayid"].contains(item.name.lowercased()) {
                ids.insert((item.value ?? "").trimmingCharacters(in: .whitespacesAndNewlines))
            }
        }
        ids.remove("")
        return ids.count == 1 ? ids.first : nil
    }

    func canDeliverNotificationToActiveGateway(
        gatewayID: String?,
        gatewayURLHint: String? = nil
    ) -> Bool {
        guard let id = Self.notificationGatewayID(gatewayID, gatewayURLHint) else { return false }
        return activeProfile?.verifiedGatewayID == id
    }

    @discardableResult
    func routeToGatewayForNotification(
        gatewayID: String?,
        gatewayURLHint: String?,
        cascadeID: String,
        nodeID: String?
    ) -> Bool {
        guard let gateway = Self.notificationGatewayID(gatewayID, gatewayURLHint),
              let node = nodeID?.trimmingCharacters(in: .whitespacesAndNewlines), !node.isEmpty,
              let matchedProfile = profiles.first(where: { $0.verifiedGatewayID == gateway })
        else { return false }

        if matchedProfile.id != activeProfileID {
            if let idx = profiles.firstIndex(where: { $0.id == matchedProfile.id }) {
                profiles[idx].lastUsedAt = Date()
            }
            activeProfileID = matchedProfile.id
            activeEndpointOverride = nil
            pendingDeepLinkPath = Self.makeNotificationDeepLinkPath(
                cascadeID: cascadeID,
                nodeID: nodeID,
                gatewayID: gateway
            )
            sortProfiles()
            save()
            triggerReload()
            return true
        }

        return true
    }

    func removeProfile(_ id: String) {
        profiles.removeAll { $0.id == id }
        if activeProfileID == id {
            activeProfileID = profiles.first?.id
            activeEndpointOverride = nil
            pendingDeepLinkPath = nil
            triggerReload()
        }
        save()
    }

    func switchEndpoint(to urlString: String) {
        activeEndpointOverride = urlString
        triggerReload()
    }

    func tryAutomaticFallback(attempt: UUID) -> Bool {
        guard attempt == reloadToken, let current = currentBaseURLString, let profile = activeProfile else {
            return false
        }
        failedEndpoints.insert(current)
        guard let next = profile.allCandidateURLs.first(where: { !failedEndpoints.contains($0) }) else {
            return false
        }
        activeEndpointOverride = next
        reloadToken = UUID()
        return true
    }

    func recordLoadSuccess(attempt: UUID) {
        if attempt == reloadToken { failedEndpoints.removeAll() }
    }

    func nextFallbackEndpoint() -> String? {
        guard let profile = activeProfile else { return nil }
        let candidates = profile.allCandidateURLs
        guard candidates.count > 1 else { return nil }
        let current = currentBaseURLString ?? profile.primaryURL
        if let idx = candidates.firstIndex(of: current) {
            let nextIdx = (idx + 1) % candidates.count
            return candidates[nextIdx] != current ? candidates[nextIdx] : nil
        }
        return candidates.first
    }

    func triggerReload() {
        failedEndpoints.removeAll()
        reloadToken = UUID()
    }

    func buildLaunchURL() -> URL? {
        guard let base = currentBaseURLString, var components = URLComponents(string: base) else {
            return nil
        }
        if let deepPath = pendingDeepLinkPath, !deepPath.isEmpty {
            if let deepComp = URLComponents(string: deepPath) {
                if !deepComp.path.isEmpty {
                    components.path = deepComp.path
                }
                if let items = deepComp.queryItems, !items.isEmpty {
                    components.queryItems = items
                }
                if let fragment = deepComp.fragment {
                    components.fragment = fragment
                }
            }
        } else if components.path.isEmpty {
            components.path = "/"
        }
        if pendingDeepLinkPath == nil, let gw = activeProfile?.verifiedGatewayID {
            components.queryItems = [URLQueryItem(name: "gw", value: gw)]
        }
        return components.url
    }

    @discardableResult
    func handleIncomingURL(_ url: URL) -> Bool {
        let scheme = url.scheme?.lowercased() ?? ""
        let host = url.host?.lowercased() ?? ""

        if scheme == "agy" || scheme == "multigravity" || scheme == "antigravity" {
            if host == "pair" {
                retiredLinkNotice = "二维码配对已在 v2.0 下线，请直接输入网关地址使用账号密码或 OIDC 登录"
                return false
            }
            if host == "session" || host == "cascade" {
                guard let profile = activeProfile,
                      let components = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return false }
                let id = components.path.trimmingCharacters(in: CharacterSet(charactersIn: "/").union(.whitespacesAndNewlines))
                guard !id.isEmpty, id != "cx_" else { return false }
                var nodes = Set<String>()
                for item in components.queryItems ?? [] {
                    let value = (item.value ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                    switch item.name.lowercased() {
                    case "gw", "gateway_id", "gatewayid":
                        guard !value.isEmpty, value == profile.verifiedGatewayID else { return false }
                    case "node", "node_id", "nodeid", "mgy_node", "sourcenodeid", "source_node_id":
                        guard !value.isEmpty else { return false }
                        nodes.insert(value)
                    default: break
                    }
                }
                guard nodes.count <= 1 else { return false }
                pendingDeepLinkPath = Self.makeNotificationDeepLinkPath(
                    cascadeID: id, nodeID: nodes.first, gatewayID: profile.verifiedGatewayID
                )
                triggerReload()
                return true
            }
            return false
        }

        if scheme == "http" || scheme == "https", let parsed = PairingLinkParser.parseGatewayURL(url.absoluteString) {
            connectHost(primaryURL: parsed.primaryURL, fallbackURL: parsed.fallbackURL, name: parsed.name, gatewayID: parsed.gatewayID, verified: false)
            return true
        }

        return false
    }

    private func sortProfiles() {
        profiles.sort { $0.lastUsedAt > $1.lastUsedAt }
    }

    private func load() {
        if let data = defaults.data(forKey: Self.profilesKey),
           let decoded = try? JSONDecoder().decode([GatewayProfile].self, from: data)
        {
            profiles = decoded
        }
        let savedActive = defaults.string(forKey: Self.activeIDKey)
        if let savedActive, profiles.contains(where: { $0.id == savedActive }) {
            activeProfileID = savedActive
        } else {
            activeProfileID = profiles.first?.id
        }
    }

    private func save() {
        if let data = try? JSONEncoder().encode(profiles) {
            defaults.set(data, forKey: Self.profilesKey)
        }
        defaults.set(activeProfileID, forKey: Self.activeIDKey)
    }
}

private extension String {
    var nilIfEmpty: String? {
        isEmpty ? nil : self
    }
}
