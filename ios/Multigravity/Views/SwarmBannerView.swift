import SwiftUI

// MARK: - Shared Swarm Status Metadata

enum SwarmStatusPresentation {
    struct Badge: Equatable {
        let label: String
        let dotColor: Color
    }

    static func badge(for brief: SwarmBrief?) -> Badge? {
        guard let brief else { return nil }
        let phaseLower = brief.phase.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let isFinishedPhase = phaseLower.contains("done")
            || phaseLower.contains("complete")
            || phaseLower.contains("finish")
            || phaseLower.contains("完成")
        let isPlanningPhase = phaseLower.contains("plan") || phaseLower.contains("规划")

        if brief.attentionCount > 0 && brief.workingCount == 0 {
            return Badge(
                label: String(localized: "待处理 · \(brief.attentionCount)"),
                dotColor: OnyxTheme.warning
            )
        }
        if brief.workingCount > 0 {
            if brief.totalMembers > 0 {
                return Badge(
                    label: String(localized: "进行中 · \(brief.workingCount)/\(brief.totalMembers)"),
                    dotColor: OnyxTheme.primary
                )
            }
            return Badge(label: String(localized: "执行中"), dotColor: OnyxTheme.primary)
        }
        if isFinishedPhase || (!brief.active && brief.latestSeq > 0) {
            return Badge(label: String(localized: "已完成"), dotColor: OnyxTheme.success)
        }
        if isPlanningPhase || (brief.active && brief.latestSeq == 0 && brief.totalMembers <= 1) {
            return Badge(label: String(localized: "规划中"), dotColor: OnyxTheme.inkMuted)
        }
        if brief.active {
            return Badge(label: String(localized: "执行中"), dotColor: OnyxTheme.primary)
        }
        return nil
    }
}

// MARK: - In-Chat Inline "Open the Swarm UI ›" Card

/// 对话流内 `sidecar://swarm/swarm_board` 链接渲染的 Antigravity Onyx 单行交互卡片。
public struct SwarmInlineLinkCardView: View {
    @Environment(\.openURL) private var openURL
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared

    public let title: String
    public let urlString: String
    public let brief: SwarmBrief?
    public let isInteractive: Bool

    public init(
        title: String,
        urlString: String,
        brief: SwarmBrief? = nil,
        isInteractive: Bool = true
    ) {
        self.title = title
        self.urlString = urlString
        self.brief = brief
        self.isInteractive = isInteractive
    }

    private var displayTitle: String {
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? "Open the Swarm UI" : trimmed
    }

    private var statusBadge: SwarmStatusPresentation.Badge? {
        SwarmStatusPresentation.badge(for: brief)
    }

    public var body: some View {
        let cardContent = HStack(spacing: 10) {
            Image(systemName: "point.3.connected.trianglepath.dotted")
                .font(.system(size: 16, weight: .medium))
                .foregroundColor(OnyxTheme.ink)
                .frame(width: 22, height: 22)

            Text(displayTitle)
                .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1)
                .truncationMode(.tail)
                .layoutPriority(1)

            if let badge = statusBadge {
                HStack(spacing: 5) {
                    Circle()
                        .fill(badge.dotColor)
                        .frame(width: 6, height: 6)
                    Text(badge.label)
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
                .padding(.horizontal, 8)
                .padding(.vertical, 3.5)
                .background(OnyxTheme.frame)
                .clipShape(uiPrefs.microShape)
                .overlay(
                    uiPrefs.microShape
                        .stroke(OnyxTheme.border, lineWidth: 0.75)
                )
            }

            Spacer(minLength: 4)

            Image(systemName: "chevron.right")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(OnyxTheme.inkMuted)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(OnyxTheme.surface)
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                .stroke(OnyxTheme.cardEdge, lineWidth: 0.75)
        )

        if isInteractive {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                let raw = urlString.trimmingCharacters(in: .whitespacesAndNewlines)
                if let url = URL(string: raw) {
                    openURL(url)
                } else if let fallback = URL(string: "sidecar://swarm/swarm_board") {
                    openURL(fallback)
                }
            } label: {
                cardContent
            }
            .buttonStyle(SwarmCardPressStyle())
            .accessibilityLabel(String(localized: "打开蜂群协同视图"))
        } else {
            cardContent
        }
    }
}

private struct SwarmCardPressStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.985 : 1.0)
            .opacity(configuration.isPressed ? 0.86 : 1.0)
            .animation(.easeOut(duration: 0.14), value: configuration.isPressed)
    }
}

// MARK: - Top Compact Swarm Banner (100% Onyx Solid Surface)

public struct SwarmBannerView: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    public let brief: SwarmBrief
    public let onTap: () -> Void

    public init(brief: SwarmBrief, onTap: @escaping () -> Void) {
        self.brief = brief
        self.onTap = onTap
    }

    private var statusBadge: SwarmStatusPresentation.Badge {
        SwarmStatusPresentation.badge(for: brief)
            ?? SwarmStatusPresentation.Badge(label: String(localized: "执行中"), dotColor: OnyxTheme.primary)
    }

    public var body: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onTap()
        } label: {
            HStack(spacing: 10) {
                Image(systemName: "point.3.connected.trianglepath.dotted")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(OnyxTheme.ink)
                    .frame(width: 20, height: 20)

                Text(brief.title.isEmpty ? String(localized: "蜂群协同") : brief.title)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                    .foregroundColor(OnyxTheme.ink)
                    .lineLimit(1)
                    .truncationMode(.tail)

                Spacer(minLength: 4)

                HStack(spacing: 5) {
                    Circle()
                        .fill(statusBadge.dotColor)
                        .frame(width: 6, height: 6)
                    Text(statusBadge.label)
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
                .padding(.horizontal, 8)
                .padding(.vertical, 3.5)
                .background(OnyxTheme.frame)
                .clipShape(uiPrefs.microShape)
                .overlay(
                    uiPrefs.microShape
                        .stroke(OnyxTheme.border, lineWidth: 0.75)
                )

                Image(systemName: "chevron.right")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkMuted)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 9)
            .background(OnyxTheme.surface)
            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                    .stroke(OnyxTheme.cardEdge, lineWidth: 0.75)
            )
        }
        .buttonStyle(SwarmCardPressStyle())
        .accessibilityLabel(String(localized: "打开蜂群协同视图"))
    }
}
