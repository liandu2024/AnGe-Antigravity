import SwiftUI

/// Upgraded full-screen error state with plain-language diagnosis, numbered checks,
/// optional 1-click 4-hop link probe, recovery actions, and collapsible technical details (Onyx v2).
public struct ErrorDiagnosticStateView: View {
    @Environment(\.onyxRadii) private var radii
    let rawError: String
    let headerOverride: String?
    let actionContext: String?
    let onRetry: (() -> Void)?
    let onSmartProbe: (() -> Void)?
    let onStartNewSession: (() -> Void)?
    let onOpenSettings: (() -> Void)?
    let onSwitchGateway: (() -> Void)?

    @State private var showTechnicalDetail = false
    @State private var copiedDiagnostic = false
    @State private var isProbing = false
    @State private var probeResults: [DiagnosticHopResult] = []

    public init(
        rawError: String,
        headerOverride: String? = nil,
        actionContext: String? = nil,
        onRetry: (() -> Void)? = nil,
        onSmartProbe: (() -> Void)? = nil,
        onStartNewSession: (() -> Void)? = nil,
        onOpenSettings: (() -> Void)? = nil,
        onSwitchGateway: (() -> Void)? = nil
    ) {
        self.rawError = rawError
        self.headerOverride = headerOverride
        self.actionContext = actionContext
        self.onRetry = onRetry
        self.onSmartProbe = onSmartProbe
        self.onStartNewSession = onStartNewSession
        self.onOpenSettings = onOpenSettings
        self.onSwitchGateway = onSwitchGateway
    }

    private var guide: FriendlyErrorGuide {
        ErrorDiagnostics.diagnose(message: rawError, action: actionContext)
    }

    private var accentColor: Color {
        guide.severity == .critical ? OnyxTheme.error : OnyxTheme.warning
    }

    public var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                ZStack {
                    radii.cardShape
                        .fill(accentColor.opacity(0.10))
                        .frame(width: 52, height: 52)
                        .overlay(
                            radii.cardShape
                                .stroke(accentColor.opacity(0.24), lineWidth: 0.8)
                        )
                    Image(systemName: guide.severity == .critical ? "wifi.exclamationmark" : "exclamationmark.triangle")
                        .font(OnyxFont.sans(22, weight: .semibold))
                        .foregroundColor(accentColor)
                }
                .padding(.top, 22)

                VStack(spacing: 6) {
                    Text(headerOverride ?? guide.title)
                        .font(OnyxFont.sans(OnyxFont.lg, weight: .bold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .multilineTextAlignment(.center)

                    if headerOverride != nil && headerOverride != guide.title {
                        Text(guide.title)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                            .foregroundColor(accentColor)
                            .multilineTextAlignment(.center)
                    }

                    Text(guide.summary)
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .multilineTextAlignment(.center)
                        .lineSpacing(3)
                }
                .padding(.horizontal, 24)

                // Numbered troubleshooting checklist
                if !guide.checks.isEmpty {
                    OnyxGroupedCard(padding: 14) {
                        VStack(alignment: .leading, spacing: 10) {
                            Text("建议排查步骤")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkMuted)

                            ForEach(Array(guide.checks.enumerated()), id: \.offset) { idx, item in
                                HStack(alignment: .top, spacing: 10) {
                                    Text("\(idx + 1)")
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .bold))
                                        .monospacedDigit()
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .frame(width: 20, height: 20)
                                        .background(OnyxTheme.frame)
                                        .clipShape(Circle())
                                        .overlay(Circle().stroke(OnyxTheme.border, lineWidth: 0.6))
                                    Text(item)
                                        .font(OnyxFont.sans(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .fixedSize(horizontal: false, vertical: true)
                                }
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .padding(.horizontal, 18)
                }

                // Live 4-hop probe results
                if !probeResults.isEmpty || isProbing {
                    DiagnosticProbeCard(hops: probeResults, isProbing: isProbing)
                        .padding(.horizontal, 18)
                }

                // Primary & secondary action buttons
                VStack(spacing: 10) {
                    let primaryShowsSettings = (guide.primaryAction == .openSettings && onOpenSettings != nil)
                    let primaryShowsSmartProbe = !primaryShowsSettings && onSmartProbe != nil

                    HStack(spacing: 10) {
                        if primaryShowsSettings, let onOpenSettings {
                            Button("打开连接设置") { onOpenSettings() }
                                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        } else if primaryShowsSmartProbe, let onSmartProbe {
                            Button("智能重测端点") { onSmartProbe() }
                                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        } else if guide.primaryAction == .newSession, let onStartNewSession {
                            Button("新建对话测试") { onStartNewSession() }
                                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        } else if let onRetry {
                            Button("重试") { onRetry() }
                                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        }

                        if primaryShowsSettings {
                            if let onSmartProbe {
                                Button("智能重测端点") { onSmartProbe() }
                                    .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                            } else if let onRetry {
                                Button("重试") { onRetry() }
                                    .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                            }
                        } else if primaryShowsSmartProbe, let onRetry {
                            Button("重试") { onRetry() }
                                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        } else if guide.primaryAction == .newSession, let onRetry {
                            Button("重试") { onRetry() }
                                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        } else if guide.primaryAction != .newSession, let onStartNewSession,
                                  (guide.category == .requestRejected || guide.category == .contextOverflow || guide.category == .notFound) {
                            Button("新建对话") { onStartNewSession() }
                                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        }
                    }
                    .padding(.horizontal, 18)

                    HStack(spacing: 18) {
                        if guide.showsLinkDiagnostics {
                            Button {
                                runProbe()
                            } label: {
                                Label(
                                    isProbing ? String(localized: "检测中...") : String(localized: "一键链路自检"),
                                    systemImage: "stethoscope"
                                )
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                            }
                            .buttonStyle(.plain)
                            .disabled(isProbing)
                        }

                        if let onSwitchGateway {
                            Button("切换其他主机") { onSwitchGateway() }
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .buttonStyle(.plain)
                        }

                        if let onOpenSettings, !primaryShowsSettings {
                            Button("打开设置") { onOpenSettings() }
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .buttonStyle(.plain)
                        }
                    }
                    .padding(.top, 2)
                }

                // Collapsible technical detail + copy
                TechnicalDetailDisclosure(
                    detail: guide.technicalDetail,
                    isExpanded: $showTechnicalDetail,
                    copied: $copiedDiagnostic
                ) {
                    copyDiagnostic()
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 24)
            }
            .frame(maxWidth: 460)
            .frame(maxWidth: .infinity)
        }
        .background(OnyxTheme.shell)
    }

    private func runProbe() {
        guard !isProbing else { return }
        isProbing = true
        Task { @MainActor in
            probeResults = await LinkDiagnosticRunner.runFullProbe()
            isProbing = false
        }
    }

    private func copyDiagnostic() {
        UIPasteboard.general.string = LinkDiagnosticRunner.formatReport(guide: guide, hops: probeResults)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copiedDiagnostic = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            copiedDiagnostic = false
        }
    }
}

/// Half/large sheet opened when tapping the compact in-chat error banner (Onyx v2).
public struct ErrorTroubleshootSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    let rawError: String
    let onRetry: (() -> Void)?
    let onStartNewSession: (() -> Void)?
    let onOpenSettings: (() -> Void)?

    @State private var showTechnicalDetail = false
    @State private var copiedDiagnostic = false
    @State private var isProbing = false
    @State private var probeResults: [DiagnosticHopResult] = []

    public init(
        rawError: String,
        onRetry: (() -> Void)? = nil,
        onStartNewSession: (() -> Void)? = nil,
        onOpenSettings: (() -> Void)? = nil
    ) {
        self.rawError = rawError
        self.onRetry = onRetry
        self.onStartNewSession = onStartNewSession
        self.onOpenSettings = onOpenSettings
    }

    private var guide: FriendlyErrorGuide {
        ErrorDiagnostics.diagnose(message: rawError)
    }

    private var accentColor: Color {
        guide.severity == .critical ? OnyxTheme.error : OnyxTheme.warning
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "排查建议"),
                showBottomDivider: true,
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    OnyxGroupedCard(padding: 14) {
                        HStack(alignment: .top, spacing: 12) {
                            ZStack {
                                RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                    .fill(accentColor.opacity(0.12))
                                    .frame(width: 40, height: 40)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                            .stroke(accentColor.opacity(0.24), lineWidth: 0.6)
                                    )
                                Image(systemName: guide.severity == .critical ? "wifi.exclamationmark" : "exclamationmark.triangle")
                                    .font(OnyxFont.sans(17, weight: .semibold))
                                    .foregroundColor(accentColor)
                            }
                            VStack(alignment: .leading, spacing: 4) {
                                Text(guide.title)
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Text(guide.summary)
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineSpacing(3)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }

                    if !guide.checks.isEmpty {
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 10) {
                                Text("建议排查步骤")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                ForEach(Array(guide.checks.enumerated()), id: \.offset) { idx, step in
                                    HStack(alignment: .top, spacing: 10) {
                                        Text("\(idx + 1)")
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .bold))
                                            .monospacedDigit()
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .frame(width: 20, height: 20)
                                            .background(OnyxTheme.frame)
                                            .clipShape(Circle())
                                            .overlay(Circle().stroke(OnyxTheme.border, lineWidth: 0.6))
                                        Text(step)
                                            .font(OnyxFont.sans(OnyxFont.base))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .fixedSize(horizontal: false, vertical: true)
                                    }
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }

                    if !probeResults.isEmpty || isProbing {
                        DiagnosticProbeCard(hops: probeResults, isProbing: isProbing)
                    }

                    HStack(spacing: 10) {
                        if guide.primaryAction == .newSession, let onStartNewSession {
                            Button {
                                dismiss()
                                onStartNewSession()
                            } label: {
                                Text("新建对话测试")
                            }
                            .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        } else if let onRetry {
                            Button {
                                dismiss()
                                onRetry()
                            } label: {
                                Text("重试")
                            }
                            .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        }

                        if guide.showsLinkDiagnostics {
                            Button {
                                runProbe()
                            } label: {
                                Label(
                                    isProbing ? String(localized: "检测中...") : String(localized: "链路自检"),
                                    systemImage: "stethoscope"
                                )
                            }
                            .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                            .disabled(isProbing)
                        } else if guide.primaryAction != .newSession, let onStartNewSession,
                                  (guide.category == .requestRejected || guide.category == .contextOverflow) {
                            Button {
                                dismiss()
                                onStartNewSession()
                            } label: {
                                Text("新建对话")
                            }
                            .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                        }
                    }

                    if let onOpenSettings {
                        Button {
                            dismiss()
                            onOpenSettings()
                        } label: {
                            Label("打开连接与网关设置", systemImage: "gearshape")
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                    }

                    TechnicalDetailDisclosure(
                        detail: guide.technicalDetail,
                        isExpanded: $showTechnicalDetail,
                        copied: $copiedDiagnostic
                    ) {
                        copyDiagnostic()
                    }
                }
                .padding(16)
            }
        }
        .onyxSheetSurface()
    }

    private func runProbe() {
        guard !isProbing else { return }
        isProbing = true
        Task { @MainActor in
            probeResults = await LinkDiagnosticRunner.runFullProbe()
            isProbing = false
        }
    }

    private func copyDiagnostic() {
        UIPasteboard.general.string = LinkDiagnosticRunner.formatReport(guide: guide, hops: probeResults)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copiedDiagnostic = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            copiedDiagnostic = false
        }
    }
}

/// Guided in-chat error bubble card for known upstream error kinds (400 / 429 / auth / 503 / network).
public struct GuidedBubbleErrorCard: View {
    @Environment(\.onyxRadii) private var radii
    let guide: FriendlyErrorGuide
    let badgeText: String
    let rawContent: String
    let onStartNewSession: (() -> Void)?

    @State private var showRawError = false
    @State private var copied = false

    private var accentColor: Color {
        guide.severity == .critical ? OnyxTheme.error : OnyxTheme.warning
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .top, spacing: 8) {
                Circle()
                    .fill(accentColor.opacity(0.14))
                    .frame(width: 28, height: 28)
                    .overlay(
                        Image(systemName: "exclamationmark.triangle")
                            .font(OnyxFont.sans(13, weight: .semibold))
                            .foregroundColor(accentColor)
                    )
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 6) {
                        OnyxMonochromeBadge(badgeText.uppercased(), tone: .semantic(accentColor))
                    }
                    Text(guide.title)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .bold))
                        .foregroundColor(accentColor)
                    Text(guide.summary)
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
            }

            if !guide.checks.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(Array(guide.checks.enumerated()), id: \.offset) { idx, check in
                        HStack(alignment: .top, spacing: 6) {
                            Text("\(idx + 1).")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                .monospacedDigit()
                                .foregroundColor(accentColor)
                            Text(check)
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
            }

            HStack(spacing: 8) {
                if guide.primaryAction == .newSession, let onStartNewSession {
                    Button(action: onStartNewSession) {
                        Text("开启新会话")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                    }
                    .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 6, horizontalPadding: 12))
                }

                Button {
                    withAnimation(.easeInOut(duration: 0.18)) {
                        showRawError.toggle()
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text(showRawError ? String(localized: "收起原始报错") : String(localized: "查看原始报错"))
                        Image(systemName: showRawError ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                    }
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                }
                .buttonStyle(.plain)

                Spacer()

                Button {
                    UIPasteboard.general.string = rawContent
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    copied = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        copied = false
                    }
                } label: {
                    Label(copied ? String(localized: "已复制") : String(localized: "复制"), systemImage: copied ? "checkmark" : "doc.on.doc")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(copied ? OnyxTheme.success : OnyxTheme.inkMuted)
                }
                .buttonStyle(.plain)
            }

            if showRawError && !rawContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Text(rawContent)
                    .font(OnyxFont.mono(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineSpacing(2)
                    .textSelection(.enabled)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(OnyxTheme.frame)
                    .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.6)
                    )
            }
        }
        .padding(13)
        .background(OnyxTheme.surface)
        .overlay(
            RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                .stroke(accentColor.opacity(0.32), lineWidth: 0.8)
        )
        .clipShape(RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous))
    }
}

struct DiagnosticProbeCard: View {
    @Environment(\.onyxRadii) private var radii
    let hops: [DiagnosticHopResult]
    let isProbing: Bool

    var body: some View {
        OnyxGroupedCard(padding: 14) {
            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 6) {
                    Text("链路自检结果")
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted)
                    if isProbing {
                        ProgressView()
                            .scaleEffect(0.75)
                    }
                    Spacer()
                }

                ForEach(hops) { hop in
                    HStack(alignment: .top, spacing: 8) {
                        hopIcon(for: hop.status)
                            .font(.system(size: 13))
                            .frame(width: 16, height: 18)
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Text(hop.title)
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                if let ms = hop.latencyMs {
                                    Text("\(ms)ms")
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .monospacedDigit()
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                            }
                            Text(hop.detail)
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    @ViewBuilder
    private func hopIcon(for status: DiagnosticHopResult.Status) -> some View {
        switch status {
        case .ok:
            Image(systemName: "checkmark.circle.fill").foregroundColor(OnyxTheme.success)
        case .warning:
            Image(systemName: "exclamationmark.circle.fill").foregroundColor(OnyxTheme.warning)
        case .failed:
            Image(systemName: "xmark.circle.fill").foregroundColor(OnyxTheme.error)
        case .running, .pending:
            Image(systemName: "circle.dotted").foregroundColor(OnyxTheme.inkMuted)
        }
    }
}

private struct TechnicalDetailDisclosure: View {
    @Environment(\.onyxRadii) private var radii
    let detail: String
    @Binding var isExpanded: Bool
    @Binding var copied: Bool
    let onCopy: () -> Void

    var body: some View {
        OnyxGroupedCard(padding: 12) {
            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    Button {
                        withAnimation(.easeInOut(duration: 0.18)) {
                            isExpanded.toggle()
                        }
                    } label: {
                        HStack(spacing: 5) {
                            Text(isExpanded ? String(localized: "收起技术详情") : String(localized: "查看技术详情"))
                            Image(systemName: "chevron.down")
                                .font(.system(size: 10, weight: .semibold))
                                .rotationEffect(.degrees(isExpanded ? 180 : 0))
                        }
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                        .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .buttonStyle(.plain)

                    Spacer()

                    Button(action: onCopy) {
                        Label(
                            copied ? String(localized: "已复制诊断信息") : String(localized: "复制诊断信息"),
                            systemImage: copied ? "checkmark" : "doc.on.doc"
                        )
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                        .foregroundColor(copied ? OnyxTheme.success : OnyxTheme.inkPrimary)
                    }
                    .buttonStyle(.plain)
                }

                if isExpanded && !detail.isEmpty {
                    Text(detail)
                        .font(OnyxFont.mono(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .textSelection(.enabled)
                        .padding(10)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.6)
                        )
                }
            }
        }
    }
}
