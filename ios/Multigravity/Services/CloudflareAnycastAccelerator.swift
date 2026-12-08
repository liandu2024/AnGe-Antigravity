import Foundation

/// Private-network & reverse-proxy edition stub.
/// External Cloudflare Anycast edge probing is disabled; connections use system DNS / URLSession directly.
public final class CloudflareAnycastAccelerator: @unchecked Sendable {
    public static let shared = CloudflareAnycastAccelerator()

    public static let candidateEdgeIPs: [String] = []

    public var verifiedPrimaryIP: String? { nil }

    public static var verifiedPrimaryIP: String? { nil }

    public var currentPrimaryIP: String { "" }

    public static var primaryIP: String { "" }

    public init() {}

    public static func isCloudflareTunnelHost(_ host: String) -> Bool {
        false
    }

    public static func isError1034Body(_ data: Data) -> Bool {
        false
    }

    public func reportEdgeRestricted(ip: String) {
        // No-op in private-network / reverse-proxy edition.
    }

    public func triggerProbeIfNeeded(force: Bool = false) {
        // No-op in private-network / reverse-proxy edition.
    }
}
