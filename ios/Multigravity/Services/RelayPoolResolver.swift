import Foundation

/// Private-network & reverse-proxy edition stub for relay pool resolution.
/// Managed public relay pools have been removed; this resolver never contacts
/// third-party dispatcher endpoints while preserving public API signatures.
public final class RelayPoolResolver: Sendable {
    public static let shared = RelayPoolResolver()

    public struct PoolNode: Decodable, Sendable {
        public let id: String
        public let region: String
        public let priority: Int?
        public let host_template: String
    }

    private init() {}

    public static func extractSID(from cloudURL: String?) -> String? {
        guard let raw = cloudURL?.trimmingCharacters(in: .whitespacesAndNewlines),
              !raw.isEmpty,
              let url = URL(string: raw),
              let host = url.host?.lowercased(),
              let firstLabel = host.split(separator: ".").first.map(String.init) else {
            return nil
        }
        let candidate = firstLabel.hasPrefix("r-") ? String(firstLabel.dropFirst(2)) : firstLabel
        guard candidate.count >= 6, candidate.count <= 16,
              candidate.allSatisfy({ $0.isHexDigit }) else {
            return nil
        }
        return candidate
    }

    public func isPoolDomainHost(_ host: String) -> Bool {
        false
    }

    public func isOfficialOrPoolHost(_ hostOrURL: String) -> Bool {
        false
    }

    public func fetchPoolNodes(forceRefresh: Bool = false) async -> [PoolNode] {
        []
    }

    public func resolveReachableCloudURL(
        currentCloudURL: String?,
        expectedEpoch: UInt64? = nil,
        expectedGatewayId: String? = nil
    ) async -> String? {
        nil
    }

    public func migrateRelayHostIfNeeded(
        failedURL: URL,
        expectedEpoch: UInt64? = nil
    ) async -> URL? {
        nil
    }

    public func discoverPeerRelayForPairing(
        failedURLString: String,
        e2eePubKey: String? = nil
    ) async -> String? {
        nil
    }
}
