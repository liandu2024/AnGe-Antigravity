import SwiftUI

/// 工作流子智能体原位详情半屏抽屉 (SubagentDetailSheet)。
/// 用户在工作流拓扑看板中轻触 Sub-Agent 胶囊时呼出，不跳出主会话即可翻阅子智能体状态、Prompt 与产物。
public struct SubagentDetailSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    public let subagent: SubagentItem
    public let onStopSubagent: ((SubagentItem) async -> Void)?
    public let onAskBtw: ((String) -> Void)?
    
    @State private var isStopping: Bool = false
    @State private var guidanceText: String = ""
    @State private var isSendingGuidance: Bool = false
    @State private var guidanceFeedback: String? = nil
    @State private var browserState: BrowserSubagentResponse? = nil
    @State private var isBrowserActionBusy: Bool = false
    @State private var browserFeedback: String? = nil
    @State private var showBrowserViewer: Bool = false
    @State private var didCopySessionId: Bool = false
    @State private var copyResetTask: Task<Void, Never>? = nil

    private var isBrowserSubagent: Bool {
        let roleLower = (subagent.role ?? "").lowercased()
        let typeLower = (subagent.typeName ?? "").lowercased()
        return typeLower.contains("browser") || roleLower.contains("browser") || roleLower.contains("web")
    }
    
    public init(
        subagent: SubagentItem,
        onStopSubagent: ((SubagentItem) async -> Void)? = nil,
        onAskBtw: ((String) -> Void)? = nil
    ) {
        self.subagent = subagent
        self.onStopSubagent = onStopSubagent
        self.onAskBtw = onAskBtw
    }
    
    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "子代理详情"),
                showBottomDivider: true,
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    // Header Card
                    OnyxGroupedCard(padding: 14) {
                        HStack(spacing: 12) {
                            ZStack {
                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                    .fill(OnyxTheme.frame)
                                    .frame(width: 44, height: 44)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                            .stroke(OnyxTheme.border, lineWidth: 0.75)
                                    )
                                Image(systemName: "cpu")
                                    .font(OnyxFont.sans(OnyxFont.xl, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }

                            VStack(alignment: .leading, spacing: 4) {
                                Text(subagent.displayName)
                                    .font(OnyxFont.sans(OnyxFont.lg, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)

                                HStack(spacing: 6) {
                                    if let badge = subagent.modelBadgeText, !badge.isEmpty {
                                        OnyxMonochromeBadge(badge, tone: .inverted, isCapsule: false)
                                    }

                                    HStack(spacing: 4) {
                                        Circle()
                                            .fill(subagent.isRunning ? OnyxTheme.success : OnyxTheme.inkMuted)
                                            .frame(width: 6, height: 6)
                                        Text(subagent.statusText.isEmpty ? (subagent.isRunning ? String(localized: "运行中") : String(localized: "已就绪")) : subagent.statusText)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }

                                    if let steps = subagent.stepCount, steps > 0 {
                                        Text("· \(steps) 步")
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .monospacedDigit()
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                }
                            }

                            Spacer()
                        }
                    }

                    // Initial Prompt Section
                    if let prompt = subagent.prompt, !prompt.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "分配指令 (Initial Prompt)")) {
                                if let onAskBtw {
                                    Button {
                                        dismiss()
                                        onAskBtw(prompt)
                                    } label: {
                                        HStack(spacing: 4) {
                                            Image(systemName: "questionmark.bubble")
                                                .font(OnyxFont.sans(OnyxFont.xs))
                                            Text("旁路快问")
                                        }
                                    }
                                    .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                                }
                            }
                            OnyxGroupedCard(padding: 13) {
                                Text(prompt)
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .textSelection(.enabled)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                    }

                    // Metadata Info
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "运行时元数据"))
                        OnyxGroupedCard {
                            HStack {
                                Text("智能体类型")
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                Spacer()
                                Text(subagent.typeName ?? "self")
                                    .font(OnyxFont.mono(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 11)

                            if let rt = subagent.runtimeModel?.trimmingCharacters(in: .whitespacesAndNewlines), !rt.isEmpty {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                HStack(alignment: .top, spacing: 8) {
                                    Text("实际模型")
                                        .font(OnyxFont.sans(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                    Spacer()
                                    let suffix = subagent.requestedTierDisplay.map { " (\(String(localized: "请求")): \($0))" } ?? ""
                                    Text("\(rt)\(suffix)")
                                        .font(OnyxFont.mono(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .multilineTextAlignment(.trailing)
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 11)
                            }

                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            let trimmedConvId = subagent.conversationId.trimmingCharacters(in: .whitespacesAndNewlines)
                            if trimmedConvId.isEmpty {
                                HStack {
                                    Text("会话 ID")
                                        .font(OnyxFont.sans(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                    Spacer()
                                    Text("未生成")
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 11)
                            } else {
                                Button {
                                    copySubagentSessionId(trimmedConvId)
                                } label: {
                                    HStack(spacing: 6) {
                                        Text("会话 ID")
                                            .font(OnyxFont.sans(OnyxFont.compact))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                        Spacer(minLength: 8)
                                        Text(trimmedConvId)
                                            .font(OnyxFont.mono(OnyxFont.xs))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .lineLimit(1)
                                            .truncationMode(.middle)
                                        Image(systemName: didCopySessionId ? "checkmark" : "doc.on.doc")
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                            .foregroundColor(didCopySessionId ? OnyxTheme.success : OnyxTheme.inkMuted)
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 11)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(String(localized: "复制会话 ID"))
                            }
                        }
                    }

                    // Mid-run Guidance Input
                    if subagent.isRunning && !subagent.conversationId.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "向子代理发送指令"))
                            OnyxGroupedCard(padding: 12) {
                                VStack(alignment: .leading, spacing: 8) {
                                    HStack(spacing: 8) {
                                        TextField("输入补充要求或纠偏指令...", text: $guidanceText)
                                            .font(OnyxFont.sans(OnyxFont.base))
                                            .onyxInputField(verticalPadding: 8, horizontalPadding: 10)

                                        Button {
                                            sendGuidance()
                                        } label: {
                                            if isSendingGuidance {
                                                ProgressView().tint(OnyxTheme.actionFg).controlSize(.mini)
                                            } else {
                                                Text("发送")
                                            }
                                        }
                                        .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: false))
                                        .disabled(isSendingGuidance || guidanceText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                                    }

                                    if let fb = guidanceFeedback {
                                        Text(fb)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                }
                            }
                        }
                    }

                    // Browser Subagent Snapshot & Controls
                    if isBrowserSubagent && !subagent.conversationId.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "浏览器实时画面与拦截控制")) {
                                Button {
                                    Task { await loadBrowserSnapshot() }
                                } label: {
                                    Image(systemName: "arrow.clockwise")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                                .buttonStyle(.plain)
                            }

                            OnyxGroupedCard(padding: 13) {
                                VStack(alignment: .leading, spacing: 10) {
                                    if let url = browserState?.url, !url.isEmpty {
                                        Text(url)
                                            .font(OnyxFont.mono(OnyxFont.xs))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .lineLimit(2)
                                    }

                                    if let b64 = browserState?.imageBase64,
                                       let imgData = Data(base64Encoded: b64),
                                       let uiImg = UIImage(data: imgData) {
                                        Image(uiImage: uiImg)
                                            .resizable()
                                            .scaledToFit()
                                            .frame(maxHeight: 220)
                                            .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                                    }

                                    HStack(spacing: 10) {
                                        if let curUrl = browserState?.url, !curUrl.isEmpty {
                                            Button {
                                                whitelistCurrentURL(curUrl)
                                            } label: {
                                                HStack(spacing: 5) {
                                                    Image(systemName: "checkmark.shield")
                                                    Text("加白名单")
                                                }
                                            }
                                            .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true))
                                            .disabled(isBrowserActionBusy)
                                        }

                                        Button {
                                            skipCurrentBrowserStep()
                                        } label: {
                                            HStack(spacing: 5) {
                                                Image(systemName: "forward.frame")
                                                Text("跳过此步")
                                            }
                                        }
                                        .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true, foreground: OnyxTheme.warning))
                                        .disabled(isBrowserActionBusy)
                                    }

                                    Button {
                                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                        showBrowserViewer = true
                                    } label: {
                                        HStack(spacing: 6) {
                                            Image(systemName: "hand.tap")
                                            Text("实时接管浏览器")
                                        }
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                                    .sheet(isPresented: $showBrowserViewer) {
                                        BrowserViewerSheet(cascadeId: subagent.conversationId)
                                    }

                                    if let bfb = browserFeedback {
                                        Text(bfb)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                }
                            }
                        }
                    }

                    // Stop Subagent Button (if running)
                    if subagent.isRunning && onStopSubagent != nil {
                        Button {
                            Task {
                                isStopping = true
                                await onStopSubagent?(subagent)
                                isStopping = false
                                dismiss()
                            }
                        } label: {
                            HStack(spacing: 6) {
                                if isStopping {
                                    ProgressView().tint(.white).controlSize(.small)
                                }
                                Image(systemName: "stop.circle")
                                Text("终止该子代理")
                            }
                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                            .frame(maxWidth: .infinity, minHeight: 46)
                            .background(
                                radii.fieldShape
                                    .fill(OnyxTheme.error)
                            )
                            .foregroundColor(.white)
                        }
                        .buttonStyle(.plain)
                        .disabled(isStopping)
                        .padding(.top, 4)
                    }
                }
                .padding(16)
            }
        }
        .onyxSheetSurface()
        .presentationDetents([.medium, .large])
        .task {
            if isBrowserSubagent && !subagent.conversationId.isEmpty {
                await loadBrowserSnapshot()
            }
        }
    }

    private func copySubagentSessionId(_ id: String) {
        UIPasteboard.general.string = id
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copyResetTask?.cancel()
        withAnimation(.easeInOut(duration: 0.18)) {
            didCopySessionId = true
        }
        copyResetTask = Task {
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.easeInOut(duration: 0.18)) {
                    didCopySessionId = false
                }
            }
        }
    }

    private func sendGuidance() {
        let msg = guidanceText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !msg.isEmpty, let gwUrl = AppSettings.shared.gatewayURL else { return }
        isSendingGuidance = true
        Task {
            defer { isSendingGuidance = false }
            do {
                try await APIClient.shared.sendSubagentMessage(
                    recipient: subagent.conversationId,
                    content: msg,
                    baseURL: gwUrl
                )
                guidanceText = ""
                guidanceFeedback = String(localized: "指令已发送给子代理")
            } catch {
                guidanceFeedback = String(localized: "发送失败: \(error.localizedDescription)")
            }
        }
    }

    private func loadBrowserSnapshot() async {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        if let resp = try? await APIClient.shared.fetchBrowserSubagent(cascadeId: subagent.conversationId, baseURL: gwUrl) {
            browserState = resp
        }
    }

    private func whitelistCurrentURL(_ url: String) {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        isBrowserActionBusy = true
        Task {
            defer { isBrowserActionBusy = false }
            do {
                try await APIClient.shared.whitelistBrowserUrl(url: url, baseURL: gwUrl)
                browserFeedback = String(localized: "已加入站点白名单")
            } catch {
                browserFeedback = String(localized: "加白名单失败: \(error.localizedDescription)")
            }
        }
    }

    private func skipCurrentBrowserStep() {
        guard let gwUrl = AppSettings.shared.gatewayURL else { return }
        isBrowserActionBusy = true
        Task {
            defer { isBrowserActionBusy = false }
            do {
                try await APIClient.shared.skipBrowserSubagent(cascadeId: subagent.conversationId, baseURL: gwUrl)
                browserFeedback = String(localized: "已通知跳过当前浏览器拦截步骤")
                await loadBrowserSnapshot()
            } catch {
                browserFeedback = String(localized: "跳过失败: \(error.localizedDescription)")
            }
        }
    }
}
