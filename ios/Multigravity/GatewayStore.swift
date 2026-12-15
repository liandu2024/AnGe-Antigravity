import Combine
import Foundation

struct GatewayProfile: Identifiable, Codable, Equatable, Sendable {
    let id: String
    var name: String
    var primaryURL: String
    var fallbackURL: String?
    var extraURLs: [String]
    var lastUsedAt: Date

    init(
        id: String = UUID().uuidString,
        name: String,
        primaryURL: String,
        fallbackURL: String? = nil,
        extraURLs: [String] = [],
        lastUsedAt: Date = Date()
    ) {
        self.id = id
        self.name = name
        self.primaryURL = primaryURL
        self.fallbackURL = fallbackURL
        self.extraURLs = extraURLs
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
}

enum PairingLinkParser {
    private static let supportedSchemes: Set<String> = ["agy", "multigravity", "antigravity"]

    nonisolated static func isPrivateOrLocalHost(_ rawHost: String) -> Bool {
        let host = rawHost
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            .lowercased()
        guard !host.isEmpty else { return false }

        if host == "localhost"
            || host == "::1"
            || host == "0.0.0.0"
            || host.hasSuffix(".local")
            || host.hasSuffix(".lan")
            || host.hasSuffix(".home.arpa")
            || host.hasPrefix("127.")
            || host.hasPrefix("10.")
            || host.hasPrefix("192.168.")
            || host.hasPrefix("169.254.")
            || host.hasPrefix("fe80:")
            || host.hasPrefix("fc")
            || host.hasPrefix("fd")
        {
            return true
        }

        let octets = host.split(separator: ".").compactMap { Int($0) }
        if octets.count == 4 {
            if octets[0] == 172, (16...31).contains(octets[1]) {
                return true
            }
            if octets[0] == 100, (64...127).contains(octets[1]) {
                return true
            }
        }
        return false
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

    /// Tolerantly extracts the first pairing URI (`agy://pair?...`, `multigravity://pair?...`,
    /// or `antigravity://pair?...`) even when copied from wrapped terminal output.
    nonisolated static func extractPairingURI(from rawText: String) -> String? {
        let normalized = rawText
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        let lines = normalized.components(separatedBy: "\n")
        let prefixes = ["agy://pair?", "multigravity://pair?", "antigravity://pair?"]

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
        let scheme = ssl ? "https://" : "http://"
        var cleanHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        if !cleanHost.hasPrefix("["), cleanHost.filter({ $0 == ":" }).count >= 2 {
            cleanHost = "[\(cleanHost)]"
        }
        if (ssl && port == 443) || (!ssl && port == 80) {
            return "\(scheme)\(cleanHost)"
        }
        return "\(scheme)\(cleanHost):\(port)"
    }

    private nonisolated static func normalizeEndpointString(_ raw: String, defaultPort: Int, defaultSSL: Bool) -> String? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }

        if trimmed.lowercased().hasPrefix("http://") || trimmed.lowercased().hasPrefix("https://") {
            guard let components = URLComponents(string: trimmed), let host = components.host, !host.isEmpty else {
                return nil
            }
            let ssl = components.scheme?.lowercased() == "https"
            let port = components.port ?? (ssl ? 443 : 80)
            return formatBaseURL(host: host, port: port, ssl: ssl)
        }

        let synthetic = (defaultSSL ? "https://" : "http://") + trimmed
        guard let components = URLComponents(string: synthetic), let host = components.host, !host.isEmpty else {
            return nil
        }
        let port = components.port ?? defaultPort
        return formatBaseURL(host: host, port: port, ssl: defaultSSL)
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

    /// Parses `agy://pair?...`, `multigravity://pair?...`, `https://...`, `http://...`,
    /// or bare `host[:port]` input into a normalized gateway configuration.
    nonisolated static func parse(_ rawInput: String, overrideCode: String? = nil) -> ParsedPairingLink? {
        let trimmedOverride = overrideCode?.trimmingCharacters(in: .whitespacesAndNewlines)
        let explicitCode = (trimmedOverride?.isEmpty == false) ? trimmedOverride : nil

        if let pairingURI = extractPairingURI(from: rawInput),
           let parsed = parsePairingURI(pairingURI, explicitCode: explicitCode)
        {
            return parsed
        }

        let trimmed = rawInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }

        if let parsed = parsePairingURI(trimmed, explicitCode: explicitCode) {
            return parsed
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

        for item in items {
            let value = item.value?.trimmingCharacters(in: .whitespacesAndNewlines)
            guard let value, !value.isEmpty else { continue }
            switch item.name.lowercased() {
            case "host", "public":
                host = value
            case "port":
                if let parsedPort = Int(value), (1...65535).contains(parsedPort) {
                    port = parsedPort
                }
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
            default:
                break
            }
        }

        guard let rawHost = host ?? lanHost ?? relayHost ?? ddnsHost else {
            return nil
        }

        let isLocalPrimary = isPrivateOrLocalHost(rawHost)
        let effectivePort = port ?? (isLocalPrimary ? 58900 : 443)
        let effectiveSSL: Bool
        if let sslExplicit {
            effectiveSSL = sslExplicit
        } else {
            effectiveSSL = (effectivePort == 443 && !isLocalPrimary)
        }

        guard let primaryURL = normalizeEndpointString(rawHost, defaultPort: effectivePort, defaultSSL: effectiveSSL) else {
            return nil
        }

        var alternates: [String] = []
        if let lan = lanHost {
            let lanPort = (effectiveSSL && effectivePort == 443) ? 58900 : effectivePort
            let lanSSL = (effectiveSSL && effectivePort == 443) ? false : effectiveSSL
            if let lanURL = normalizeEndpointString(lan, defaultPort: lanPort, defaultSSL: lanSSL),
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
            pairCode: explicitCode ?? code
        )
    }

    private nonisolated static func parseDirectURL(_ raw: String, explicitCode: String?) -> ParsedPairingLink? {
        let lower = raw.lowercased()
        let hasScheme = lower.hasPrefix("http://") || lower.hasPrefix("https://")
        var working = raw

        if !hasScheme {
            let hostPart = raw.split(separator: "/").first.map(String.init) ?? raw
            let bareHost: String
            if hostPart.hasPrefix("["), let end = hostPart.firstIndex(of: "]") {
                bareHost = String(hostPart[hostPart.index(after: hostPart.startIndex)..<end])
            } else if hostPart.filter({ $0 == ":" }).count == 1, let colon = hostPart.lastIndex(of: ":") {
                bareHost = String(hostPart[..<colon])
            } else {
                bareHost = hostPart
            }
            let isLocal = isPrivateOrLocalHost(bareHost)
            let hasPort = hostPart.contains(":") && (!hostPart.hasPrefix("[") || hostPart.contains("]:"))
            if isLocal {
                working = hasPort ? "http://\(raw)" : "http://\(raw):58900"
            } else {
                working = "https://\(raw)"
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

        let ssl = (scheme == "https")
        let port = components.port ?? (ssl ? 443 : 80)
        let primaryURL = formatBaseURL(host: host, port: port, ssl: ssl)

        let queryCode = components.queryItems?.first(where: {
            let key = $0.name.lowercased()
            return key == "pair_code" || key == "code"
        })?.value?.trimmingCharacters(in: .whitespacesAndNewlines)

        let resolvedCode = explicitCode ?? ((queryCode?.isEmpty == false) ? queryCode : nil)

        return ParsedPairingLink(
            name: host,
            primaryURL: primaryURL,
            fallbackURL: nil,
            extraURLs: [],
            pairCode: resolvedCode
        )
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
                if let host = URL(string: candidate)?.host?.lowercased() {
                    hosts.insert(host)
                }
            }
        }
        return hosts
    }

    func connect(parsed: ParsedPairingLink) {
        let now = Date()
        if let idx = profiles.firstIndex(where: { $0.primaryURL.caseInsensitiveCompare(parsed.primaryURL) == .orderedSame }) {
            profiles[idx].name = parsed.name
            if let fb = parsed.fallbackURL {
                profiles[idx].fallbackURL = fb
            }
            if !parsed.extraURLs.isEmpty {
                profiles[idx].extraURLs = parsed.extraURLs
            }
            profiles[idx].lastUsedAt = now
            activeProfileID = profiles[idx].id
        } else {
            let profile = GatewayProfile(
                name: parsed.name,
                primaryURL: parsed.primaryURL,
                fallbackURL: parsed.fallbackURL,
                extraURLs: parsed.extraURLs,
                lastUsedAt: now
            )
            profiles.insert(profile, at: 0)
            activeProfileID = profile.id
        }

        activeEndpointOverride = nil
        pendingPairCode = parsed.pairCode
        pendingDeepLinkPath = nil
        sortProfiles()
        save()
        reloadToken = UUID()
    }

    func selectProfile(_ id: String) {
        guard let idx = profiles.firstIndex(where: { $0.id == id }) else { return }
        profiles[idx].lastUsedAt = Date()
        activeProfileID = id
        activeEndpointOverride = nil
        pendingPairCode = nil
        pendingDeepLinkPath = nil
        sortProfiles()
        save()
        reloadToken = UUID()
    }

    func removeProfile(_ id: String) {
        profiles.removeAll { $0.id == id }
        if activeProfileID == id {
            activeProfileID = profiles.first?.id
            activeEndpointOverride = nil
            pendingPairCode = nil
            pendingDeepLinkPath = nil
            reloadToken = UUID()
        }
        save()
    }

    func switchEndpoint(to urlString: String) {
        activeEndpointOverride = urlString
        reloadToken = UUID()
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
        }
        if let code = pendingPairCode, !code.isEmpty {
            var items = components.queryItems ?? []
            items.removeAll { $0.name == "pair_code" || $0.name == "code" }
            items.append(URLQueryItem(name: "pair_code", value: code))
            components.queryItems = items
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
                let id = url.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                if !id.isEmpty, activeProfile != nil {
                    pendingDeepLinkPath = "/?cascade=\(id)"
                    reloadToken = UUID()
                    return true
                }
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
