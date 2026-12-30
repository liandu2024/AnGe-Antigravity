import Combine
import CryptoKit
import Foundation

struct GatewayProfile: Identifiable, Codable, Equatable, Sendable {
    let id: String
    var name: String
    var primaryURL: String
    var fallbackURL: String?
    var extraURLs: [String]
    var gatewayID: String?
    // Older profiles may contain a display name or an origin fallback. Only a
    // successful pairing response establishes a notification identity.
    var gatewayIDVerified: Bool?
    var verifiedGatewayID: String? { gatewayIDVerified == true ? gatewayID : nil }
    var lastUsedAt: Date

    init(
        id: String = UUID().uuidString,
        name: String,
        primaryURL: String,
        fallbackURL: String? = nil,
        extraURLs: [String] = [],
        gatewayID: String? = nil,
        lastUsedAt: Date = Date()
    ) {
        self.id = id
        self.name = name
        self.primaryURL = primaryURL
        self.fallbackURL = fallbackURL
        self.extraURLs = extraURLs
        self.gatewayID = gatewayID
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

struct ParsedPairingLink: Equatable, Sendable {
    let name: String
    let primaryURL: String
    let fallbackURL: String?
    let extraURLs: [String]
    let pairCode: String?
    let gatewayID: String?

    nonisolated init(
        name: String,
        primaryURL: String,
        fallbackURL: String?,
        extraURLs: [String],
        pairCode: String?,
        gatewayID: String? = nil
    ) {
        self.name = name
        self.primaryURL = primaryURL
        self.fallbackURL = fallbackURL
        self.extraURLs = extraURLs
        self.pairCode = pairCode
        let cleanGw = gatewayID?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.gatewayID = (cleanGw?.isEmpty == false) ? cleanGw : nil
    }
}

enum PairingLinkParser {
    private nonisolated static let schemeSeparator = ":" + "//"
    private nonisolated static let supportedSchemes: Set<String> = ["agy", "multigravity", "antigravity"]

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

    private nonisolated static func wrapBareIPv6IfNeeded(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if isValidBareIPv6Literal(trimmed) {
            return "[\(trimmed)]"
        }
        return trimmed
    }

    private nonisolated static func isPairingURIChar(_ scalar: UnicodeScalar) -> Bool {
        switch scalar.value {
        case 0x30...0x39, 0x41...0x5A, 0x61...0x7A:
            return true
        case 0x2D, 0x2E, 0x5F, 0x7E,
             0x25, 0x2B, 0x26, 0x3D,
             0x3A, 0x2F, 0x3F, 0x5B, 0x5D:
            return true
        default:
            return false
        }
    }

    private nonisolated static func startsWithSupportedPairingScheme(_ raw: String) -> Bool {
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        for scheme in supportedSchemes {
            if lower.hasPrefix(scheme + schemeSeparator) {
                return true
            }
        }
        return false
    }

    /// Tolerantly extracts the first pairing URI even when copied from wrapped terminal output.
    nonisolated static func extractPairingURI(from rawText: String) -> String? {
        let normalized = rawText
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        let lines = normalized.components(separatedBy: "\n")
        let prefixes = supportedSchemes.map { $0 + schemeSeparator + "pair?" }

        var matchLineIndex: Int?
        var matchRange: Range<String.Index>?
        for (idx, line) in lines.enumerated() {
            let lower = line.lowercased()
            for prefix in prefixes {
                if let range = lower.range(of: prefix),
                   matchRange == nil || range.lowerBound < matchRange!.lowerBound
                {
                    matchLineIndex = idx
                    matchRange = range
                }
            }
            if matchLineIndex != nil { break }
        }

        guard let startIdx = matchLineIndex, let startRange = matchRange else {
            return nil
        }

        let firstLine = lines[startIdx]
        let lowerFirst = firstLine.lowercased()
        let offset = lowerFirst.distance(from: lowerFirst.startIndex, to: startRange.lowerBound)
        guard let originalStart = firstLine.index(firstLine.startIndex, offsetBy: offset, limitedBy: firstLine.endIndex) else {
            return nil
        }

        let tail = firstLine[originalStart...]
        var uriEnd = tail.startIndex
        while uriEnd < tail.endIndex, tail[uriEnd].unicodeScalars.allSatisfy(isPairingURIChar) {
            uriEnd = tail.index(after: uriEnd)
        }

        var result = String(tail[..<uriEnd])
        let remainder = tail[uriEnd...].trimmingCharacters(in: .whitespacesAndNewlines)
        if remainder.isEmpty {
            var prevLen = firstLine.trimmingCharacters(in: .whitespacesAndNewlines).count
            var nextIdx = startIdx + 1
            while nextIdx < lines.count {
                let nextLine = lines[nextIdx].trimmingCharacters(in: .whitespacesAndNewlines)
                guard !nextLine.isEmpty, nextLine.unicodeScalars.allSatisfy(isPairingURIChar) else {
                    break
                }
                let lowerAcc = result.lowercased()
                let missingCore = !lowerAcc.contains("host=") || !lowerAcc.contains("code=")
                let continuesQuery = nextLine.hasPrefix("&") || nextLine.contains("=")
                if missingCore || continuesQuery || prevLen >= 32 {
                    result += nextLine
                    prevLen = nextLine.count
                    nextIdx += 1
                } else {
                    break
                }
            }
        }
        return result.isEmpty ? nil : result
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

    private nonisolated static func normalizeEndpointString(
        _ raw: String,
        defaultPort: Int,
        defaultSSL: Bool,
        explicitPortOverride: Int? = nil
    ) -> String? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let lower = trimmed.lowercased()
        let httpPrefix = "http" + schemeSeparator
        let httpsPrefix = "https" + schemeSeparator

        if lower.hasPrefix(httpPrefix) || lower.hasPrefix(httpsPrefix) {
            guard let components = URLComponents(string: trimmed),
                  let host = components.host,
                  !host.isEmpty
            else {
                return nil
            }
            let bare = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            if bare.contains(":"), !isValidBareIPv6Literal(bare) {
                return nil
            }
            let ssl = components.scheme?.lowercased() == "https"
            let port: Int
            if let inlinePort = components.port {
                guard (1...65535).contains(inlinePort) else { return nil }
                if let overridePort = explicitPortOverride, overridePort != inlinePort {
                    return nil
                }
                port = inlinePort
            } else if let overridePort = explicitPortOverride {
                guard (1...65535).contains(overridePort) else { return nil }
                port = overridePort
            } else {
                port = ssl ? 443 : 80
            }
            return formatBaseURL(host: bare, port: port, ssl: ssl)
        }

        guard !trimmed.contains(schemeSeparator) else {
            return nil
        }

        let splitIdx = trimmed.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? trimmed.endIndex
        let rawAuthority = String(trimmed[..<splitIdx])
        let suffix = String(trimmed[splitIdx...])
        guard !rawAuthority.isEmpty else { return nil }
        let authority = wrapBareIPv6IfNeeded(rawAuthority)
        let synthetic = (defaultSSL ? httpsPrefix : httpPrefix) + authority + suffix
        guard let components = URLComponents(string: synthetic),
              let host = components.host,
              !host.isEmpty
        else {
            return nil
        }
        let bare = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if bare.contains(":"), !isValidBareIPv6Literal(bare) {
            return nil
        }
        let port: Int
        if let inlinePort = components.port {
            guard (1...65535).contains(inlinePort) else { return nil }
            if let overridePort = explicitPortOverride, overridePort != inlinePort {
                return nil
            }
            port = inlinePort
        } else if let overridePort = explicitPortOverride {
            guard (1...65535).contains(overridePort) else { return nil }
            port = overridePort
        } else {
            port = defaultPort
        }
        return formatBaseURL(host: bare, port: port, ssl: defaultSSL)
    }

    private nonisolated static func extractAuthorityHostForLocality(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmed.lowercased()
        let httpPrefix = "http" + schemeSeparator
        let httpsPrefix = "https" + schemeSeparator
        if lower.hasPrefix(httpPrefix) || lower.hasPrefix(httpsPrefix) {
            return URLComponents(string: trimmed)?.host ?? trimmed
        }
        let splitIdx = trimmed.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? trimmed.endIndex
        let authority = String(trimmed[..<splitIdx])
        if authority.hasPrefix("["), let closeIdx = authority.firstIndex(of: "]") {
            return String(authority[authority.index(after: authority.startIndex)..<closeIdx])
        }
        if !isValidBareIPv6Literal(authority),
           authority.filter({ $0 == ":" }).count == 1,
           let colonIdx = authority.lastIndex(of: ":")
        {
            return String(authority[..<colonIdx])
        }
        return authority
    }

    private nonisolated static func displayName(host: String, platform: String?, explicitName: String?) -> String {
        if let name = explicitName?.trimmingCharacters(in: .whitespacesAndNewlines), !name.isEmpty {
            return name
        }
        let cleanHost = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        switch platform?.lowercased() {
        case "darwin", "macos", "mac":
            return "Mac · \(cleanHost)"
        case "windows", "win":
            return "Windows · \(cleanHost)"
        case "linux":
            return "Linux · \(cleanHost)"
        default:
            return cleanHost
        }
    }

    // Bare QR codes also parse as single-label hostnames. Only interpret them
    // as codes in the scanner flow. Manual address entry still supports hosts.
    nonisolated static func isBareScanCode(_ raw: String) -> Bool {
        raw.lowercased() != "localhost" && raw.range(of: "^[A-Za-z0-9_-]+$", options: .regularExpression) != nil
    }

    /// Parses pairing URIs, full http(s) URLs, or bare `host[:port]` (including bare IPv6)
    /// into a normalized gateway configuration. Recognized pairing schemes fail closed without
    /// falling back to direct host synthesis.
    nonisolated static func parse(_ rawInput: String, overrideCode: String? = nil) -> ParsedPairingLink? {
        let trimmedOverride = overrideCode?.trimmingCharacters(in: .whitespacesAndNewlines)
        let explicitCode = (trimmedOverride?.isEmpty == false) ? trimmedOverride : nil

        let trimmed = rawInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }

        if startsWithSupportedPairingScheme(trimmed) {
            if let pairingURI = extractPairingURI(from: rawInput) {
                return parsePairingURI(pairingURI, explicitCode: explicitCode)
            }
            return parsePairingURI(trimmed, explicitCode: explicitCode)
        }

        let lower = trimmed.lowercased()
        if (lower.hasPrefix("http" + schemeSeparator) || lower.hasPrefix("https" + schemeSeparator)),
           !trimmed.contains("\n"),
           !trimmed.contains("\r")
        {
            return parseDirectURL(trimmed, explicitCode: explicitCode)
        }

        if let pairingURI = extractPairingURI(from: rawInput) {
            return parsePairingURI(pairingURI, explicitCode: explicitCode)
        }

        return parseDirectURL(trimmed, explicitCode: explicitCode)
    }

    private nonisolated static func parsePairingURI(_ uriString: String, explicitCode: String?) -> ParsedPairingLink? {
        guard let url = URL(string: uriString),
              let scheme = url.scheme?.lowercased(),
              supportedSchemes.contains(scheme),
              url.host?.lowercased() == "pair",
              let components = URLComponents(url: url, resolvingAgainstBaseURL: false),
              let items = components.queryItems
        else {
            return nil
        }

        var host: String?
        var port: Int?
        var sslExplicit: Bool?
        var code: String?
        var lanHost: String?
        var ddnsHost: String?
        var relayHost: String?
        var platform: String?
        var explicitName: String?
        var explicitGatewayID: String?

        for item in items {
            let value = item.value?.trimmingCharacters(in: .whitespacesAndNewlines)
            guard let value, !value.isEmpty else { continue }
            switch item.name.lowercased() {
            case "host", "public":
                host = value
            case "port":
                guard let parsedPort = Int(value), (1...65535).contains(parsedPort) else {
                    return nil
                }
                port = parsedPort
            case "ssl", "https", "tls":
                let lower = value.lowercased()
                sslExplicit = (lower == "1" || lower == "true" || lower == "yes")
            case "code", "pair_code":
                code = value
            case "lan":
                lanHost = value
            case "ddns":
                ddnsHost = value
            case "relay":
                relayHost = value
            case "platform", "os":
                platform = value
            case "name":
                explicitName = value
            case "gw", "gateway_id", "gatewayid":
                explicitGatewayID = value
            default:
                break
            }
        }

        guard let rawHost = host ?? lanHost ?? relayHost ?? ddnsHost else {
            return nil
        }

        let lowerRawHost = rawHost.lowercased()
        let rawHostHasHTTPS = lowerRawHost.hasPrefix("https" + schemeSeparator)
        let rawHostHasHTTP = lowerRawHost.hasPrefix("http" + schemeSeparator)
        let isLocalPrimary = isPrivateOrLocalHost(extractAuthorityHostForLocality(rawHost))
        let effectivePort: Int
        if let port {
            effectivePort = port
        } else if rawHostHasHTTPS {
            effectivePort = 443
        } else if rawHostHasHTTP {
            effectivePort = 80
        } else if sslExplicit == true {
            effectivePort = 443
        } else if sslExplicit == false {
            effectivePort = isLocalPrimary ? 58900 : 80
        } else {
            effectivePort = isLocalPrimary ? 58900 : 443
        }
        let effectiveSSL: Bool
        if rawHostHasHTTPS {
            effectiveSSL = true
        } else if rawHostHasHTTP {
            effectiveSSL = false
        } else if let sslExplicit {
            effectiveSSL = sslExplicit
        } else {
            effectiveSSL = (effectivePort == 443)
        }

        guard let primaryURL = normalizeEndpointString(
            rawHost,
            defaultPort: effectivePort,
            defaultSSL: effectiveSSL,
            explicitPortOverride: port
        ) else {
            return nil
        }

        var alternates: [String] = []
        if let lan = lanHost {
            // M01: Full `http(s)://...` LAN URLs preserve their own scheme & port;
            // legacy bare `lan=<host>` (or `host:port`) defaults to plain HTTP + 58900,
            // never copying a public reverse proxy's HTTPS or custom public port.
            if let lanURL = normalizeEndpointString(lan, defaultPort: 58900, defaultSSL: false),
               lanURL != primaryURL,
               !alternates.contains(lanURL)
            {
                alternates.append(lanURL)
            }
        }
        if let relay = relayHost,
           let relayURL = normalizeEndpointString(relay, defaultPort: 443, defaultSSL: true),
           relayURL != primaryURL,
           !alternates.contains(relayURL)
        {
            alternates.append(relayURL)
        }
        if let ddns = ddnsHost,
           let ddnsURL = normalizeEndpointString(ddns, defaultPort: effectivePort, defaultSSL: effectiveSSL),
           ddnsURL != primaryURL,
           !alternates.contains(ddnsURL)
        {
            alternates.append(ddnsURL)
        }

        let primaryHostLabel = URL(string: primaryURL)?.host ?? rawHost
        return ParsedPairingLink(
            name: displayName(host: primaryHostLabel, platform: platform, explicitName: explicitName),
            primaryURL: primaryURL,
            fallbackURL: alternates.first,
            extraURLs: Array(alternates.dropFirst()),
            pairCode: explicitCode ?? code,
            gatewayID: explicitGatewayID
        )
    }

    private nonisolated static func parseDirectURL(_ raw: String, explicitCode: String?) -> ParsedPairingLink? {
        let lower = raw.lowercased()
        let httpPrefix = "http" + schemeSeparator
        let httpsPrefix = "https" + schemeSeparator
        let hasScheme = lower.hasPrefix(httpPrefix) || lower.hasPrefix(httpsPrefix)
        var working = raw

        if !hasScheme {
            guard !raw.contains(schemeSeparator) else {
                return nil
            }
            let splitIndex = raw.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? raw.endIndex
            let hostPart = String(raw[..<splitIndex]).trimmingCharacters(in: .whitespacesAndNewlines)
            guard !hostPart.isEmpty else {
                return nil
            }
            let rawSuffix = String(raw[splitIndex...])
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
                if isLocal {
                    working = hasPort
                        ? "\(httpPrefix)\(hostPart)\(suffix)"
                        : "\(httpPrefix)\(hostPart):58900\(suffix)"
                } else {
                    working = "\(httpsPrefix)\(hostPart)\(suffix)"
                }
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
                if isLocal {
                    working = hasPort
                        ? "\(httpPrefix)\(hostPart)\(suffix)"
                        : "\(httpPrefix)\(hostPart):58900\(suffix)"
                } else {
                    working = "\(httpsPrefix)\(hostPart)\(suffix)"
                }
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

        let queryCode = components.queryItems?.first(where: {
            let key = $0.name.lowercased()
            return key == "pair_code" || key == "code"
        })?.value?.trimmingCharacters(in: .whitespacesAndNewlines)
        let queryGw = components.queryItems?.first(where: {
            let key = $0.name.lowercased()
            return key == "gw" || key == "gateway_id" || key == "gatewayid"
        })?.value?.trimmingCharacters(in: .whitespacesAndNewlines)

        let resolvedCode = explicitCode ?? ((queryCode?.isEmpty == false) ? queryCode : nil)

        return ParsedPairingLink(
            name: bareHost,
            primaryURL: primaryURL,
            fallbackURL: nil,
            extraURLs: [],
            pairCode: resolvedCode,
            gatewayID: (queryGw?.isEmpty == false) ? queryGw : nil
        )
    }
}

enum LaunchURLNavigationPolicy {
    private nonisolated static func effectivePort(for components: URLComponents, scheme: String) -> Int {
        if let port = components.port {
            return port
        }
        return scheme == "https" ? 443 : 80
    }

    private nonisolated static func normalizedPath(_ rawPath: String) -> String {
        rawPath.isEmpty ? "/" : rawPath
    }

    /// Returns `true` when `nextURL` differs from `previousURL` solely by stripping the consumed
    /// `pair_code` query parameter while `reloadToken` is unchanged and no main-frame load error is active.
    nonisolated static func shouldSkipReloadAfterPairCodeRemoval(
        previousURL: URL?,
        previousToken: UUID?,
        nextURL: URL,
        nextToken: UUID,
        hasLoadError: Bool,
        verifiedGatewayID: String? = nil
    ) -> Bool {
        guard !hasLoadError,
              let previousURL,
              let previousToken,
              previousToken == nextToken,
              let prevComp = URLComponents(url: previousURL, resolvingAgainstBaseURL: false),
              let nextComp = URLComponents(url: nextURL, resolvingAgainstBaseURL: false),
              let prevScheme = prevComp.scheme?.lowercased(),
              let nextScheme = nextComp.scheme?.lowercased(),
              prevScheme == nextScheme,
              let prevHost = PairingLinkParser.normalizeHostKey(prevComp.host),
              let nextHost = PairingLinkParser.normalizeHostKey(nextComp.host),
              prevHost == nextHost,
              effectivePort(for: prevComp, scheme: prevScheme) == effectivePort(for: nextComp, scheme: nextScheme),
              normalizedPath(prevComp.path) == normalizedPath(nextComp.path),
              (prevComp.fragment ?? "") == (nextComp.fragment ?? "")
        else {
            return false
        }

        let prevItems = prevComp.queryItems ?? []
        let nextItems = nextComp.queryItems ?? []

        let prevHadPairCode = prevItems.contains { $0.name.lowercased() == "pair_code" }
        let nextHasPairCode = nextItems.contains { $0.name.lowercased() == "pair_code" }
        guard prevHadPairCode, !nextHasPairCode else {
            return false
        }

        let prevRemaining = prevItems.filter { $0.name.lowercased() != "pair_code" }
        if prevRemaining == nextItems { return true }
        guard let verifiedGatewayID, !verifiedGatewayID.isEmpty, prevRemaining.isEmpty else { return false }
        return nextItems == [URLQueryItem(name: "gw", value: verifiedGatewayID)]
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

    private nonisolated static func jsStringLiteral(_ value: String) -> String {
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

struct GatewayWebAuthSnapshot: Equatable, Sendable {
    let e2eeDeviceID: String?
    let e2eeKeyB64: String?
    let bearerToken: String?
    let preferEncryptedChannel: Bool

    nonisolated init(
        e2eeDeviceID: String? = nil,
        e2eeKeyB64: String? = nil,
        bearerToken: String? = nil,
        preferEncryptedChannel: Bool = false
    ) {
        let cleanDev = e2eeDeviceID?.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanKey = e2eeKeyB64?.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanBearer = bearerToken?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.e2eeDeviceID = (cleanDev?.isEmpty == false) ? cleanDev : nil
        self.e2eeKeyB64 = (cleanKey?.isEmpty == false) ? cleanKey : nil
        self.bearerToken = (cleanBearer?.isEmpty == false) ? cleanBearer : nil
        self.preferEncryptedChannel = preferEncryptedChannel
    }

    nonisolated static func fromJavaScriptResult(_ raw: Any?) -> GatewayWebAuthSnapshot? {
        guard let dict = raw as? [String: Any] else { return nil }
        return GatewayWebAuthSnapshot(
            e2eeDeviceID: dict["deviceId"] as? String,
            e2eeKeyB64: dict["keyB64"] as? String,
            bearerToken: dict["bearer"] as? String,
            preferEncryptedChannel: (dict["preferEncrypted"] as? Bool) ?? false
        )
    }
}

enum GatewayPushRegistrationBuilder {
    enum Transport: Sendable {
        case directHTTP
        case encryptedE2EE(deviceID: String, keyData: Data)
    }

    struct PreparedRequest: Sendable {
        let urlRequest: URLRequest
        let transport: Transport
    }

    enum VerificationOutcome: Equatable, Sendable {
        case succeeded
        case retryEncrypted
        case retryClockSkew(serverTimestampMs: Int64)
        case failed
    }

    private nonisolated static let uiPreferenceCookieNames: Set<String> = [
        "mgy_lang",
        "mgy_theme",
        "mgy_active_engine"
    ]

    nonisolated static let webAuthSnapshotScript: String = """
    (function(){try{var d="",k="",b="",p=false;if(window.__MGY_E2EE__&&typeof window.__MGY_E2EE__.getCreds==="function"){var c=window.__MGY_E2EE__.getCreds();if(c){d=String(c.deviceId||"");k=String(c.keyB64||"");b=String(c.bearer||"");}}if(window.localStorage){if(!d)d=String(localStorage.getItem("agy_e2ee_device_id")||"");if(!k)k=String(localStorage.getItem("agy_e2ee_key_b64")||"");if(!b)b=String(localStorage.getItem("agy_e2ee_bearer")||localStorage.getItem("agy_device_token")||localStorage.getItem("mgy_device_token")||"");}if(window.__MGY_FORCE_E2EE__===true||(window.__MGY_E2EE__&&typeof window.__MGY_E2EE__.isRelayOrigin==="function"&&window.__MGY_E2EE__.isRelayOrigin())){p=true;}return {deviceId:d,keyB64:k,bearer:b,preferEncrypted:p};}catch(_){return {};}})()
    """

    nonisolated static func decodeBase64Flexible(_ raw: String) -> Data? {
        var normalized = raw
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/")
        guard !normalized.isEmpty else { return nil }
        let rem = normalized.count % 4
        if rem > 0 {
            normalized += String(repeating: "=", count: 4 - rem)
        }
        return Data(base64Encoded: normalized)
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
            !uiPreferenceCookieNames.contains(cookie.name.lowercased())
        }
    }

    private nonisolated static func randomHex16Bytes() -> String {
        var bytes = [UInt8](repeating: 0, count: 16)
        for idx in bytes.indices {
            bytes[idx] = UInt8.random(in: 0...255)
        }
        return bytes.map { String(format: "%02x", $0) }.joined()
    }

    nonisolated static func buildRequest(
        pageURL: URL,
        token: String,
        apnsEnv: String,
        lang: String,
        cookies: [HTTPCookie],
        webAuth: GatewayWebAuthSnapshot?,
        forceEncrypted: Bool = false,
        clockOffsetMs: Int64 = 0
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
        let hasSessionCookie = hasAuthenticatedSessionCookie(matchedCookies)
        let bearer = webAuth?.bearerToken
        let e2eeKeyData: Data?
        if let keyB64 = webAuth?.e2eeKeyB64, let decoded = decodeBase64Flexible(keyB64), decoded.count == 32 {
            e2eeKeyData = decoded
        } else {
            e2eeKeyData = nil
        }
        let hasValidE2EE = (webAuth?.e2eeDeviceID != nil && e2eeKeyData != nil)

        // Do not send unauthenticated push registration while the WebView is still on an unpaired login screen.
        guard hasValidE2EE || (bearer != nil) || hasSessionCookie else {
            return nil
        }

        var payload: [String: Any] = [
            "platform": "ios",
            "token_type": "alert",
            "token": cleanToken,
            "apns_env": apnsEnv,
            "notifications_enabled": true,
            "live_activities_enabled": false,
            "lang": String(lang.prefix(12))
        ]
        if let devID = webAuth?.e2eeDeviceID {
            payload["device_id"] = devID
        }
        guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else {
            return nil
        }

        let shouldUseEncrypted = hasValidE2EE && (
            forceEncrypted ||
            (webAuth?.preferEncryptedChannel == true) ||
            !hasSessionCookie
        )

        if shouldUseEncrypted,
           let deviceID = webAuth?.e2eeDeviceID,
           let keyData = e2eeKeyData
        {
            var rpcComps = URLComponents()
            rpcComps.scheme = scheme
            rpcComps.host = host
            rpcComps.port = pageURL.port
            rpcComps.path = "/api/v1/e2ee/rpc"
            guard let rpcURL = rpcComps.url else { return nil }

            var innerHeaders: [String: String] = [
                "Content-Type": "application/json"
            ]
            if let bearer, !bearer.isEmpty {
                innerHeaders["Authorization"] = "Bearer \(bearer)"
            }
            let nowMs = Int64(Date().timeIntervalSince1970 * 1000) + clockOffsetMs
            let innerEnvelope: [String: Any] = [
                "m": "POST",
                "p": "/api/v1/device/push-token",
                "h": innerHeaders,
                "ts": nowMs,
                "id": randomHex16Bytes(),
                "b": bodyData.base64EncodedString()
            ]
            guard let innerPlain = try? JSONSerialization.data(withJSONObject: innerEnvelope) else {
                return nil
            }
            let symKey = SymmetricKey(data: keyData)
            let aad = Data("mgy-e2ee-v1:\(deviceID):c2s".utf8)
            guard let sealed = try? AES.GCM.seal(innerPlain, using: symKey, nonce: AES.GCM.Nonce(), authenticating: aad),
                  let combined = sealed.combined
            else {
                return nil
            }

            var req = URLRequest(url: rpcURL, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 10)
            req.httpMethod = "POST"
            req.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
            req.setValue(deviceID, forHTTPHeaderField: "X-Mgy-E2EE-Device")
            req.httpBody = combined
            return PreparedRequest(urlRequest: req, transport: .encryptedE2EE(deviceID: deviceID, keyData: keyData))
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
        if let bearer, !bearer.isEmpty {
            req.setValue("Bearer \(bearer)", forHTTPHeaderField: "Authorization")
        }
        if !matchedCookies.isEmpty,
           let cookieHeader = HTTPCookie.requestHeaderFields(with: matchedCookies)["Cookie"],
           !cookieHeader.isEmpty
        {
            req.setValue(cookieHeader, forHTTPHeaderField: "Cookie")
            var originComps = URLComponents()
            originComps.scheme = scheme
            originComps.host = host
            originComps.port = pageURL.port
            if let origin = originComps.url?.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")) {
                req.setValue(origin, forHTTPHeaderField: "Origin")
            }
        }
        req.httpBody = bodyData
        return PreparedRequest(urlRequest: req, transport: .directHTTP)
    }

    nonisolated static func verifyResponse(
        data: Data?,
        response: URLResponse?,
        error: Error?,
        transport: Transport
    ) -> VerificationOutcome {
        guard error == nil, let http = response as? HTTPURLResponse else {
            return .failed
        }
        switch transport {
        case .directHTTP:
            if http.statusCode == 426 {
                return .retryEncrypted
            }
            return (200...299).contains(http.statusCode) ? .succeeded : .failed

        case .encryptedE2EE(let deviceID, let keyData):
            if http.statusCode == 401,
               let data,
               let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
               (obj["error"] as? String) == "e2ee_replay_clock_skew",
               let serverTs = (obj["server_ts_ms"] as? NSNumber)?.int64Value,
               serverTs > 0
            {
                return .retryClockSkew(serverTimestampMs: serverTs)
            }
            guard http.statusCode == 200, let data, data.count >= 28 else {
                return .failed
            }
            let symKey = SymmetricKey(data: keyData)
            let aad = Data("mgy-e2ee-v1:\(deviceID):s2c".utf8)
            guard let box = try? AES.GCM.SealedBox(combined: data),
                  let plain = try? AES.GCM.open(box, using: symKey, authenticating: aad),
                  !plain.isEmpty
            else {
                return .failed
            }
            if plain[plain.startIndex] == 0x01 {
                guard plain.count >= 7 else { return .failed }
                let b1 = UInt32(plain[plain.startIndex + 1]) << 24
                let b2 = UInt32(plain[plain.startIndex + 2]) << 16
                let b3 = UInt32(plain[plain.startIndex + 3]) << 8
                let b4 = UInt32(plain[plain.startIndex + 4])
                let metaLen = Int(b1 | b2 | b3 | b4)
                guard metaLen >= 2, 5 + metaLen <= plain.count else { return .failed }
                let metaSlice = plain.subdata(in: 5..<(5 + metaLen))
                guard let meta = try? JSONSerialization.jsonObject(with: metaSlice) as? [String: Any] else {
                    return .failed
                }
                let innerStatus = (meta["s"] as? Int) ?? 200
                return (200...299).contains(innerStatus) ? .succeeded : .failed
            }
            guard let decoded = try? JSONSerialization.jsonObject(with: plain) as? [String: Any] else {
                return .failed
            }
            let innerStatus = (decoded["s"] as? Int) ?? 200
            return (200...299).contains(innerStatus) ? .succeeded : .failed
        }
    }
}

@MainActor
final class GatewayStore: ObservableObject {
    private static let profilesKey = "agy_pwa_gateway_profiles_v1"
    private static let activeIDKey = "agy_pwa_active_gateway_id_v1"

    @Published private(set) var profiles: [GatewayProfile] = []
    @Published private(set) var activeProfileID: String?
    @Published private(set) var activeEndpointOverride: String?
    @Published var pendingPairCode: String?
    private var expectedPairGatewayID: String?
    private var pendingProfileUpdate: GatewayProfile?
    private var completedPairAttempt: UUID?
    private var failedEndpoints = Set<String>()
    @Published var pendingDeepLinkPath: String?
    @Published var reloadToken = UUID()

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

    func connect(parsed: ParsedPairingLink) {
        let now = Date()
        pendingProfileUpdate = nil
        let matches = profiles.indices.filter { idx in
            let profile = profiles[idx]
            return PairingLinkParser.sameOrigin(URL(string: profile.primaryURL), URL(string: parsed.primaryURL)) &&
                (parsed.gatewayID == nil || profile.verifiedGatewayID == nil || profile.verifiedGatewayID == parsed.gatewayID)
        }
        if let idx = matches.first(where: { profiles[$0].verifiedGatewayID != nil }) ?? matches.first {
            var proposed = profiles[idx]
            proposed.name = parsed.name
            if parsed.fallbackURL != nil || proposed.verifiedGatewayID == nil {
                proposed.fallbackURL = parsed.fallbackURL
            }
            if !parsed.extraURLs.isEmpty || proposed.verifiedGatewayID == nil {
                proposed.extraURLs = parsed.extraURLs
            }
            let existingGw = proposed.gatewayID?.trimmingCharacters(in: .whitespacesAndNewlines)
            proposed.gatewayID = parsed.gatewayID
                ?? ((existingGw?.isEmpty == false) ? existingGw : nil)
                ?? PairingLinkParser.deriveEndpointGatewayID(parsed.primaryURL)
            proposed.gatewayIDVerified = false
            proposed.lastUsedAt = now
            // Keep the old identity and trusted endpoints on disk until the
            // current pairing succeeds. Abandoning a scan drops the proposal.
            if profiles[idx].verifiedGatewayID != nil {
                if parsed.pairCode != nil { pendingProfileUpdate = proposed }
            } else {
                profiles[idx] = proposed
            }
            activeProfileID = profiles[idx].id
        } else {
            let profile = GatewayProfile(
                name: parsed.name,
                primaryURL: parsed.primaryURL,
                fallbackURL: parsed.fallbackURL,
                extraURLs: parsed.extraURLs,
                gatewayID: parsed.gatewayID ?? PairingLinkParser.deriveEndpointGatewayID(parsed.primaryURL),
                lastUsedAt: now
            )
            profiles.insert(profile, at: 0)
            activeProfileID = profile.id
        }

        activeEndpointOverride = nil
        pendingPairCode = parsed.pairCode
        expectedPairGatewayID = parsed.gatewayID ?? activeProfile?.verifiedGatewayID
        pendingDeepLinkPath = nil
        sortProfiles()
        save()
        triggerReload()
    }

    @discardableResult
    func completePairing(attempt: UUID, pageURL: URL, gatewayID: String) -> Bool {
        let gw = gatewayID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard reloadToken == attempt, completedPairAttempt != attempt, !gw.isEmpty,
              let base = currentBaseURLString,
              PairingLinkParser.sameOrigin(pageURL, URL(string: base)),
              let index = profiles.firstIndex(where: { $0.id == activeProfileID }),
              profiles[index].verifiedGatewayID == nil || profiles[index].verifiedGatewayID == gw,
              pendingPairCode == nil || expectedPairGatewayID == nil || expectedPairGatewayID == gw
        else { return false }
        var verified = profiles[index]
        if pendingPairCode != nil, let proposed = pendingProfileUpdate, proposed.id == verified.id {
            verified = proposed
        }
        verified.gatewayID = gw
        verified.gatewayIDVerified = true
        profiles[index] = verified
        pendingProfileUpdate = nil
        completedPairAttempt = attempt
        expectedPairGatewayID = nil
        pendingPairCode = nil
        save()
        return true
    }

    func selectProfile(_ id: String) {
        guard let idx = profiles.firstIndex(where: { $0.id == id }) else { return }
        profiles[idx].lastUsedAt = Date()
        activeProfileID = id
        activeEndpointOverride = nil
        pendingPairCode = nil
        pendingProfileUpdate = nil
        expectedPairGatewayID = nil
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
            pendingPairCode = nil
            pendingProfileUpdate = nil
            expectedPairGatewayID = nil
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
            pendingPairCode = nil
            pendingProfileUpdate = nil
            expectedPairGatewayID = nil
            pendingDeepLinkPath = nil
            triggerReload()
        }
        save()
    }

    func switchEndpoint(to urlString: String) {
        activeEndpointOverride = urlString
        triggerReload()
    }

    // A failed page may report more than once or after another WebView has taken over.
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
        if let code = pendingPairCode, !code.isEmpty {
            var items = components.queryItems ?? []
            items.removeAll { $0.name == "pair_code" || $0.name == "code" }
            items.append(URLQueryItem(name: "pair_code", value: code))
            components.queryItems = items
        } else if pendingDeepLinkPath == nil, let gw = activeProfile?.verifiedGatewayID {
            components.queryItems = [URLQueryItem(name: "gw", value: gw)]
        }
        return components.url
    }

    @discardableResult
    func handleIncomingURL(_ url: URL) -> Bool {
        let scheme = url.scheme?.lowercased() ?? ""
        let host = url.host?.lowercased() ?? ""

        if scheme == "agy" || scheme == "multigravity" || scheme == "antigravity" {
            if host == "pair", let parsed = PairingLinkParser.parse(url.absoluteString) {
                connect(parsed: parsed)
                return true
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

        if scheme == "http" || scheme == "https", let parsed = PairingLinkParser.parse(url.absoluteString) {
            connect(parsed: parsed)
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
