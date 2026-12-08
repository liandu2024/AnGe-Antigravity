import SwiftUI

public struct AccountQuotaSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.displayScale) private var displayScale
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.onyxRadii) private var radii
    @AppStorage("cockpit_email_masked") private var isMasked: Bool = false
    @State private var switchingAccountId: String? = nil
    @State private var pendingSwitch: CockpitAccountQuota? = nil
    @State private var showSwitchConfirm: Bool = false
    @State private var isRefreshing: Bool = false
    @State private var isSavingTokenHistory: Bool = false
    @State private var isSharingTokenHistory: Bool = false
    @State private var errorMessage: String? = nil
    @State private var alertTitle: String = String(localized: "操作失败")
    @State private var paceDetailItem: WeeklyPaceDetailItem? = nil
    @State private var selectedTab: Int = 0
    @State private var selectedHeatmapDate: String? = nil
    @State private var selectedChartType: TokenHistoryChartType
    @State private var hasInitializedChartType: Bool
    @State private var suppressNextChartPersist: Bool = false
    @State private var showTokenHistoryShareSheet: Bool = false
    @State private var showAllModelsSheet: Bool = false
    @State private var expandedInspectorModel: String? = nil
    @State private var isCockpitGuideExpanded: Bool = false
    @State private var copiedFeedbackText: String? = nil
    @State private var autoSwitchResponse: AutoSwitchResponse? = nil
    @State private var isAutoSwitchExpanded: Bool = false
    @State private var isSavingAutoSwitch: Bool = false
    @Binding public var quotaResponse: CockpitQuotaResponse?
    public let tokenHistory: TokenHistoryResponse?
    public let isLoadingTokenHistory: Bool
    public let onLoadTokenHistory: ((Bool) async -> Void)?
    public let onSwitch: ((String) async throws -> Void)?
    public let onRefresh: (() async throws -> Void)?
    public let onLazyRefresh: (() async -> Void)?
    public let onAppearFetch: (() async -> Void)?

    /// 是否显示账号切换按钮。网关会先退出电脑上的 Antigravity 再注入新账号。
    public let enableSwitchButton: Bool

    public init(
        quotaResponse: Binding<CockpitQuotaResponse?>,
        tokenHistory: TokenHistoryResponse? = nil,
        isLoadingTokenHistory: Bool = false,
        onLoadTokenHistory: ((Bool) async -> Void)? = nil,
        onSwitch: ((String) async throws -> Void)? = nil,
        onRefresh: (() async throws -> Void)? = nil,
        onLazyRefresh: (() async -> Void)? = nil,
        onAppearFetch: (() async -> Void)? = nil,
        enableSwitchButton: Bool = true,
        initialTab: Int = 0
    ) {
        self._quotaResponse = quotaResponse
        self.tokenHistory = tokenHistory
        self.isLoadingTokenHistory = isLoadingTokenHistory
        self.onLoadTokenHistory = onLoadTokenHistory
        self.onSwitch = onSwitch
        self.onRefresh = onRefresh
        self.onLazyRefresh = onLazyRefresh
        self.onAppearFetch = onAppearFetch
        self.enableSwitchButton = enableSwitchButton
        self._selectedTab = State(initialValue: initialTab)
        if let history = tokenHistory {
            let resolved = TokenHistoryChartType.resolveDefault(
                savedRawValue: AppSettings.shared.tokenHistoryChartType,
                activeDays: history.summary.activeDays
            )
            self._selectedChartType = State(initialValue: resolved)
            self._hasInitializedChartType = State(initialValue: true)
        } else {
            let fallback = TokenHistoryChartType(rawValue: AppSettings.shared.tokenHistoryChartType) ?? .dailyBars
            self._selectedChartType = State(initialValue: fallback)
            self._hasInitializedChartType = State(initialValue: false)
        }
    }

    private var currentAccount: CockpitAccountQuota? {
        quotaResponse?.currentAccount
    }

    private var otherAccounts: [CockpitAccountQuota] {
        guard let all = quotaResponse?.accounts else { return [] }
        if let cur = currentAccount {
            return all.filter { $0.id != cur.id }
        }
        return all
    }

    // MARK: - 精简折叠式「多账号与 Cockpit Tools」卡片

    private var cockpitInstallHintCard: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "多账号联动")) {
                OnyxMonochromeBadge(String(localized: "可选"), tone: .muted, isCapsule: false)
            }

            OnyxGroupedCard(padding: 14) {
                VStack(alignment: .leading, spacing: 14) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                            isCockpitGuideExpanded.toggle()
                        }
                    } label: {
                        HStack(spacing: 11) {
                            Image(systemName: "link")
                                .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                                .frame(width: 22, alignment: .center)

                            VStack(alignment: .leading, spacing: 3) {
                                Text("未检测到 Cockpit Tools")
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Text("单账号模式已正常工作；接入后支持一键切号")
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(2)
                            }

                            Spacer(minLength: 6)

                            Image(systemName: "chevron.right")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .rotationEffect(.degrees(isCockpitGuideExpanded ? 90 : 0))
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)

                    // 双带图标微描边复制按钮
                    HStack(spacing: 10) {
                        Button {
                            UIPasteboard.general.string = "https://github.com/jlcodes99/cockpit-tools"
                            UINotificationFeedbackGenerator().notificationOccurred(.success)
                            copiedFeedbackText = "github"
                            DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
                                if copiedFeedbackText == "github" { copiedFeedbackText = nil }
                            }
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: copiedFeedbackText == "github" ? "checkmark" : "doc.on.doc")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                Text(copiedFeedbackText == "github" ? String(localized: "已复制链接") : String(localized: "复制 GitHub 链接"))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)
                            }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true))

                        Button {
                            UIPasteboard.general.string = "agy cockpit"
                            UINotificationFeedbackGenerator().notificationOccurred(.success)
                            copiedFeedbackText = "cmd"
                            DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
                                if copiedFeedbackText == "cmd" { copiedFeedbackText = nil }
                            }
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: copiedFeedbackText == "cmd" ? "checkmark" : "doc.on.doc")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                Text(copiedFeedbackText == "cmd" ? String(localized: "已复制命令") : String(localized: "复制安装命令"))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)
                            }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true))
                    }

                    if isCockpitGuideExpanded {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("1. 从 GitHub Releases 安装 Cockpit Tools 桌面端，添加或登录备用账号；")
                            Text("2. 在网关电脑终端运行 agy cockpit，按提示开启本地联动报表与 Token；")
                            Text("3. 返回此处刷新，即可查看所有备用账号实时额度并一键切号。")
                        }
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .lineSpacing(2)
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(
                            RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                .fill(OnyxTheme.frame)
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.7)
                        )
                        .transition(.opacity.combined(with: .move(edge: .top)))
                    }
                }
            }
        }
    }

    private func maskEmail(_ email: String) -> String {
        let parts = email.split(separator: "@", maxSplits: 1, omittingEmptySubsequences: false)
        guard parts.count == 2 else { return email }
        let local = String(parts[0])
        let domain = String(parts[1])

        func maskPart(_ str: String) -> String {
            let chars = Array(str)
            guard chars.count > 0 else { return "" }
            if chars.count == 1 { return String(chars[0]) + "*" }
            if chars.count == 2 { return String(chars[0]) + "*" + String(chars[1]) }
            let middleCount = chars.count - 2
            return String(chars[0]) + String(repeating: "*", count: middleCount) + String(chars[chars.count - 1])
        }

        if let dotIdx = domain.lastIndex(of: ".") {
            let domainName = String(domain[..<dotIdx])
            let domainExt = String(domain[dotIdx...])
            return "\(maskPart(local))@\(maskPart(domainName))\(domainExt)"
        }
        return "\(maskPart(local))@\(maskPart(domain))"
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                centeredTitle: String(localized: "账户与用量"),
                onDismiss: { dismiss() },
                leading: {
                    if selectedTab == 0 {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isMasked.toggle()
                            AppSettings.shared.syncWidgetConfiguration()
                        } label: {
                            Image(systemName: isMasked ? "eye.slash.fill" : "eye.slash")
                                .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                                .foregroundColor(isMasked ? OnyxTheme.inkPrimary : OnyxTheme.inkSecondary)
                                .frame(width: 32, height: 32)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(isMasked ? String(localized: "显示邮箱") : String(localized: "隐藏邮箱"))
                    } else {
                        Button {
                            Task { await saveTokenHistory() }
                        } label: {
                            Group {
                                if isSavingTokenHistory {
                                    ProgressView().controlSize(.small)
                                } else {
                                    Image(systemName: "square.and.arrow.down")
                                        .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                }
                            }
                            .frame(width: 32, height: 32)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "保存到相册"))
                        .disabled(tokenHistory == nil || isLoadingTokenHistory || isSavingTokenHistory || isSharingTokenHistory)
                    }
                },
                trailing: {
                    if selectedTab == 0 {
                        Button {
                            Task { await performRefresh() }
                        } label: {
                            Group {
                                if isRefreshing {
                                    ProgressView().controlSize(.small)
                                } else {
                                    Image(systemName: "arrow.clockwise")
                                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkSecondary)
                                }
                            }
                            .frame(width: 32, height: 32)
                        }
                        .buttonStyle(.plain)
                        .disabled(isRefreshing || switchingAccountId != nil)
                        .accessibilityLabel(String(localized: "刷新配额"))
                    } else {
                        Button {
                            shareTokenHistory()
                        } label: {
                            Group {
                                if isLoadingTokenHistory || isSharingTokenHistory {
                                    ProgressView().controlSize(.small)
                                } else {
                                    Image(systemName: "square.and.arrow.up")
                                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkSecondary)
                                }
                            }
                            .frame(width: 32, height: 32)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "分享"))
                        .disabled(tokenHistory == nil || isLoadingTokenHistory || isSavingTokenHistory || isSharingTokenHistory)
                    }
                }
            )

            OnyxSegmentedControl(
                selection: $selectedTab,
                options: [
                    OnyxSegmentOption(0, title: String(localized: "实时配额")),
                    OnyxSegmentOption(1, title: String(localized: "Token 历史看板"))
                ],
                height: 34
            )
            .padding(.horizontal, 16)
            .padding(.bottom, 12)

            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    if selectedTab == 1 {
                        tokenHistorySection
                    } else {
                        if let current = currentAccount {
                            accountCard(for: current, isCurrent: true)
                        }

                        if quotaResponse?.needsCockpitInstall == true {
                            cockpitInstallHintCard
                        } else if !otherAccounts.isEmpty {
                            VStack(alignment: .leading, spacing: 10) {
                                OnyxSectionHeader(String(localized: "备用账号 (\(otherAccounts.count))"))
                                ForEach(otherAccounts) { acc in
                                    accountCard(for: acc, isCurrent: false)
                                }
                                autoSwitchSectionCard
                            }
                        }

                        if let updated = quotaResponse?.updatedAt, updated > 0 {
                            let date = Date(timeIntervalSince1970: Double(updated) / 1000.0)
                            let timeStr = date.formatted(date: .omitted, time: .standard)
                            Text("配额数据同步于 \(timeStr)")
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .monospacedDigit()
                                .foregroundColor(OnyxTheme.inkMuted)
                                .padding(.top, 4)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 2)
                .padding(.bottom, 28)
            }
            .modifier(DisableScrollEdgeEffectIfAvailable())
        }
        .onyxSheetSurface()
        .task {
            await loadAutoSwitchConfig()
            guard let onAppearFetch = onAppearFetch else { return }
            await onAppearFetch()
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 10_000_000_000)
                guard !Task.isCancelled else { break }
                await onAppearFetch()
            }
        }
        .task(id: selectedTab) {
            if selectedTab == 0 {
                await onLazyRefresh?()
                return
            }
            guard selectedTab == 1 else { return }
            await onLoadTokenHistory?(false)
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 60_000_000_000)
                guard !Task.isCancelled else { break }
                if scenePhase == .active {
                    await onLoadTokenHistory?(false)
                }
            }
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active && selectedTab == 1 {
                Task { await onLoadTokenHistory?(false) }
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
            if selectedTab == 1 {
                Task { await onLoadTokenHistory?(false) }
            }
        }
        .alert(alertTitle, isPresented: Binding(get: { errorMessage != nil }, set: { if !$0 { errorMessage = nil } })) {
            Button("好", role: .cancel) { errorMessage = nil }
        } message: {
            if let msg = errorMessage {
                Text(msg)
            }
        }
        .confirmationDialog(
            "确认切换账号",
            isPresented: $showSwitchConfirm,
            titleVisibility: .visible
        ) {
            Button("切换并重启桌面端") {
                if let acc = pendingSwitch {
                    Task { await performSwitch(to: acc) }
                }
                pendingSwitch = nil
            }
            Button("取消", role: .cancel) {
                pendingSwitch = nil
            }
        } message: {
            if let acc = pendingSwitch {
                Text("切换到 \(acc.email) 将关闭并重启电脑上的桌面客户端。")
            } else {
                Text("切换账号将关闭并重启电脑上的桌面客户端。")
            }
        }
        .sheet(item: $paceDetailItem) { item in
            WeeklyPaceDetailSheet(item: item)
                .presentationDetents([.fraction(0.54), .medium, .large])
                .presentationDragIndicator(.visible)
        }
        .sheet(isPresented: $showTokenHistoryShareSheet) {
            if let history = tokenHistory {
                let activeDate = selectedHeatmapDate
                    ?? history.dailyMatrix.last(where: { $0.total > 0 })?.date
                    ?? history.dailyMatrix.last?.date
                let selectedRec = history.dailyMatrix.first(where: { $0.date == activeDate })
                TokenHistoryShareCardSheet(
                    history: history,
                    selectedRecord: selectedRec,
                    chartType: selectedChartType
                )
            }
        }
        .sheet(isPresented: $showAllModelsSheet) {
            if let history = tokenHistory {
                let allModels = history.resolvedModelSummary
                if !allModels.isEmpty {
                    ModelUsageBreakdownSheet(models: allModels)
                        .presentationDetents([.large])
                        .presentationDragIndicator(.visible)
                }
            }
        }
    }

    private func performRefresh() async {
        guard !isRefreshing else { return }
        isRefreshing = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        do {
            if let onRefresh = onRefresh {
                try await onRefresh()
            }
            UINotificationFeedbackGenerator().notificationOccurred(.success)
        } catch {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            alertTitle = String(localized: "刷新配额失败")
            errorMessage = error.localizedDescription
        }
        isRefreshing = false
    }

    private func performSwitch(to acc: CockpitAccountQuota) async {
        guard let onSwitch = onSwitch else { return }
        switchingAccountId = acc.id
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        do {
            try await onSwitch(acc.id)
            UINotificationFeedbackGenerator().notificationOccurred(.success)
        } catch {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            alertTitle = String(localized: "切换账号失败")
            errorMessage = error.localizedDescription
        }
        switchingAccountId = nil
    }

    private func bucketPickerLabel(_ bucket: QuotaBucketKind) -> String {
        switch bucket {
        case .auto: return String(localized: "自动最紧")
        case .gemini5h: return "Gemini · 5h"
        case .geminiWeekly: return "Gemini · Weekly"
        case .claude5h: return "Claude · 5h"
        case .claudeWeekly: return "Claude · Weekly"
        }
    }

    // MARK: - 单层细框账号卡 + 2×2 对称细框配额格

    @ViewBuilder
    private func accountCard(for acc: CockpitAccountQuota, isCurrent: Bool) -> some View {
        OnyxGroupedCard {
            VStack(alignment: .leading, spacing: 0) {
                // 顶部账号头行
                HStack(alignment: .center, spacing: 10) {
                    VStack(alignment: .leading, spacing: 5) {
                        HStack(spacing: 7) {
                            let displayEmail = isMasked ? maskEmail(acc.email) : acc.email
                            Text(displayEmail)
                                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                                .truncationMode(.middle)

                            tierBadge(for: acc.subscriptionTier)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                        }

                        if isCurrent {
                            HStack(spacing: 5) {
                                Circle()
                                    .fill(OnyxTheme.success)
                                    .frame(width: 6, height: 6)
                                Text("使用中")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.success)
                            }
                        }
                    }

                    Spacer(minLength: 6)

                    if isCurrent {
                        let currentBucket = AppSettings.shared.selectedQuotaBucket
                        Menu {
                            ForEach([QuotaBucketKind.auto, .gemini5h, .geminiWeekly, .claude5h, .claudeWeekly], id: \.self) { kind in
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    withAnimation(.easeInOut(duration: 0.18)) {
                                        AppSettings.shared.selectedQuotaBucket = kind
                                    }
                                } label: {
                                    if currentBucket == kind {
                                        Label(bucketPickerLabel(kind), systemImage: "checkmark")
                                    } else {
                                        Text(bucketPickerLabel(kind))
                                    }
                                }
                            }
                        } label: {
                            HStack(spacing: 4) {
                                Text(bucketPickerLabel(currentBucket))
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                                Image(systemName: "chevron.down")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                            .padding(.horizontal, 11)
                            .padding(.vertical, 6)
                            .background(radii.fieldShape.fill(OnyxTheme.surface))
                            .overlay(radii.fieldShape.stroke(OnyxTheme.outlineBorder, lineWidth: 0.85))
                        }
                        .fixedSize(horizontal: true, vertical: false)
                    } else if enableSwitchButton && onSwitch != nil {
                        Button {
                            pendingSwitch = acc
                            showSwitchConfirm = true
                        } label: {
                            if switchingAccountId == acc.id {
                                ProgressView()
                                    .tint(OnyxTheme.actionFg)
                                    .controlSize(.mini)
                                    .frame(width: 44)
                            } else {
                                Text("切换")
                            }
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: false))
                        .disabled(switchingAccountId != nil)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 14)

                OnyxHairlineDivider(leadingInset: 16, trailingInset: 16)

                // 2×2 对称细框配额格
                let isFree = acc.isFreeTier
                let resolvedSelectedKind = isCurrent
                    ? acc.resolvedQuotaDisplay(preferred: AppSettings.shared.selectedQuotaBucket)?.kind
                    : nil

                VStack(spacing: 10) {
                    if isFree {
                        LazyVGrid(columns: [
                            GridItem(.flexible(), spacing: 10),
                            GridItem(.flexible(), spacing: 10)
                        ], spacing: 10) {
                            metricCell(
                                title: "Gemini · Weekly",
                                bucket: acc.geminiWeekly,
                                tier: acc.subscriptionTier,
                                kind: .geminiWeekly,
                                isCurrentAccount: isCurrent,
                                isSelected: isCurrent && resolvedSelectedKind == .geminiWeekly
                            )
                            metricCell(
                                title: "Claude · Weekly",
                                bucket: acc.claudeWeekly,
                                tier: acc.subscriptionTier,
                                kind: .claudeWeekly,
                                isCurrentAccount: isCurrent,
                                isSelected: isCurrent && resolvedSelectedKind == .claudeWeekly
                            )
                        }
                    } else {
                        LazyVGrid(columns: [
                            GridItem(.flexible(), spacing: 10),
                            GridItem(.flexible(), spacing: 10)
                        ], spacing: 10) {
                            metricCell(
                                title: "Gemini · 5h",
                                bucket: acc.gemini5h,
                                tier: acc.subscriptionTier,
                                kind: .gemini5h,
                                isCurrentAccount: isCurrent,
                                isSelected: isCurrent && resolvedSelectedKind == .gemini5h
                            )
                            metricCell(
                                title: "Gemini · Weekly",
                                bucket: acc.geminiWeekly,
                                tier: acc.subscriptionTier,
                                kind: .geminiWeekly,
                                isCurrentAccount: isCurrent,
                                isSelected: isCurrent && resolvedSelectedKind == .geminiWeekly
                            )
                            metricCell(
                                title: "Claude · 5h",
                                bucket: acc.claude5h,
                                tier: acc.subscriptionTier,
                                kind: .claude5h,
                                isCurrentAccount: isCurrent,
                                isSelected: isCurrent && resolvedSelectedKind == .claude5h
                            )
                            metricCell(
                                title: "Claude · Weekly",
                                bucket: acc.claudeWeekly,
                                tier: acc.subscriptionTier,
                                kind: .claudeWeekly,
                                isCurrentAccount: isCurrent,
                                isSelected: isCurrent && resolvedSelectedKind == .claudeWeekly
                            )
                        }
                    }

                    let resets = acc.activeBankedResets
                    if !resets.isEmpty {
                        OnyxHairlineDivider()
                            .padding(.top, 2)
                        bankedResetsSection(resets)
                    }
                }
                .padding(14)
            }
        }
    }

    @ViewBuilder
    private func bankedResetsSection(_ resets: [BankedQuotaReset]) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(Array(resets.enumerated()), id: \.offset) { _, card in
                let isReady = card.effectiveClaimable
                HStack(alignment: .center, spacing: 8) {
                    Image(systemName: "arrow.counterclockwise.circle")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                        .foregroundColor(isReady ? OnyxTheme.success : OnyxTheme.inkMuted)

                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 5) {
                            Text(card.resolvedTitle)
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                            OnyxMonochromeBadge(
                                "×\(card.remainingCount)",
                                tone: isReady ? .semantic(OnyxTheme.success) : .muted
                            )
                        }

                        if card.formattedBuckets != nil || card.formattedExpireLabel != nil {
                            HStack(spacing: 4) {
                                if let scope = card.formattedBuckets {
                                    Text(scope)
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .lineLimit(1)
                                }
                                if card.formattedBuckets != nil && card.formattedExpireLabel != nil {
                                    Text("·")
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                                if let exp = card.formattedExpireLabel {
                                    Text(exp)
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: card.isExpiringSoon ? .semibold : .regular))
                                        .foregroundColor(card.isExpiringSoon ? OnyxTheme.warning : OnyxTheme.inkMuted)
                                        .lineLimit(1)
                                }
                            }
                        }
                    }

                    Spacer(minLength: 4)

                    OnyxMonochromeBadge(
                        card.statusLabel,
                        tone: isReady ? .semantic(OnyxTheme.success) : .muted
                    )
                }
                .padding(.horizontal, 11)
                .padding(.vertical, 9)
                .background(
                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                        .fill(OnyxTheme.frame)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                        .stroke(OnyxTheme.border, lineWidth: 0.75)
                )
            }
        }
    }

    /// 黑白反色 ULTRA / 单色 PRO / 柔和 FREE 微标（彻底去除刺眼橙黄与渐变）
    @ViewBuilder
    private func tierBadge(for rawTier: String?) -> some View {
        let tier = rawTier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() ?? ""
        if tier == "ULTRA" {
            OnyxMonochromeBadge("ULTRA", tone: .inverted, isCapsule: false)
        } else if tier == "PRO" {
            OnyxMonochromeBadge("PRO", tone: .outlined, isCapsule: false)
        } else if tier == "FREE" {
            OnyxMonochromeBadge("FREE", tone: .muted, isCapsule: false)
        }
    }

    @ViewBuilder
    private func metricCell(
        title: String,
        bucket: CockpitQuotaBucket?,
        isArgon: Bool = false,
        isCarbon: Bool = false,
        tier: String? = nil,
        kind: QuotaBucketKind? = nil,
        isCurrentAccount: Bool = false,
        isSelected: Bool = false
    ) -> some View {
        let percent = bucket?.remainingPercent ?? 0.0
        let barColor = colorForPercent(percent)
        let pctTextColor: Color = percent <= 20.0 ? OnyxTheme.error : OnyxTheme.inkPrimary

        let isPaceSupported = title.localizedCaseInsensitiveContains("Weekly")
            || title.localizedCaseInsensitiveContains("5h")
            || isArgon
            || isCarbon
        let paceInfo = isPaceSupported ? bucket?.calculatePaceForTitle(title, tier: tier) : nil
        let showCursor = isPaceSupported && AppSettings.shared.shouldShowWeeklyPaceCursor && paceInfo != nil

        let displayTitle = Self.localizedMetricTitle(title)
        let corner = radii.sheetCardRadius
        let formattedPercent = percent.truncatingRemainder(dividingBy: 1) == 0
            ? "\(Int(percent))%"
            : String(format: "%.1f%%", percent)

        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .top, spacing: 6) {
                Text(displayTitle)
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                    .foregroundColor(OnyxTheme.inkSecondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 4)
                Text(formattedPercent)
                    .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                    .monospacedDigit()
                    .foregroundColor(pctTextColor)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }

            // 精致配额条 + 匀速刻度针
            GeometryReader { geo in
                ZStack(alignment: .leading) {
                    Capsule()
                        .fill(OnyxTheme.muted)
                    Capsule()
                        .fill(barColor)
                        .frame(width: max(0, min(geo.size.width, geo.size.width * CGFloat(percent / 100.0))))

                    if showCursor, let info = paceInfo {
                        let expectedFrac = CGFloat(info.expectedRemainingPercent / 100.0)
                        let needleOffset = max(0, min(geo.size.width - 1.5, geo.size.width * expectedFrac - 0.75))
                        Capsule()
                            .fill(info.isOverPacing ? OnyxTheme.warning : OnyxTheme.inkMuted)
                            .frame(width: 1.5, height: 10)
                            .offset(x: needleOffset, y: 0)
                    }
                }
                .frame(height: 10, alignment: .center)
            }
            .frame(height: 10)

            let displayText = resetCountdownDisplay(for: bucket)
            Text(displayText)
                .font(OnyxFont.sans(OnyxFont.xs))
                .monospacedDigit()
                .foregroundColor(OnyxTheme.inkMuted)
                .lineLimit(2)
                .fixedSize(horizontal: false, vertical: true)

            Spacer(minLength: 0)
        }
        .padding(12)
        .frame(maxWidth: .infinity, minHeight: 112, alignment: .topLeading)
        .background(
            RoundedRectangle(cornerRadius: corner, style: .continuous)
                .fill(OnyxTheme.surface)
        )
        .overlay(
            RoundedRectangle(cornerRadius: corner, style: .continuous)
                .stroke(
                    isSelected ? OnyxTheme.inkPrimary : OnyxTheme.border,
                    lineWidth: isSelected ? 1.5 : 0.85
                )
        )
        .contentShape(RoundedRectangle(cornerRadius: corner, style: .continuous))
        .onTapGesture {
            if isCurrentAccount, let kind, !isSelected {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.18)) {
                    AppSettings.shared.selectedQuotaBucket = kind
                }
                return
            }
            if isPaceSupported, let info = paceInfo {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                paceDetailItem = WeeklyPaceDetailItem(title: displayTitle, info: info, bucket: bucket)
            }
        }
    }

    static func localizedMetricTitle(_ raw: String) -> String {
        switch raw {
        case "Gemini · Weekly": return String(localized: "Gemini · Weekly")
        case "Claude · Weekly": return String(localized: "Claude · Weekly")
        case "Gemini · 5h": return String(localized: "Gemini · 5h")
        case "Claude · 5h": return String(localized: "Claude · 5h")
        default: return raw
        }
    }

    private static let usdFormatter: NumberFormatter = {
        let f = NumberFormatter()
        f.numberStyle = .decimal
        f.locale = Locale(identifier: "en_US_POSIX")
        f.usesGroupingSeparator = true
        f.minimumFractionDigits = 2
        f.maximumFractionDigits = 2
        return f
    }()

    static func formatUSD(_ amount: Double) -> String {
        let formatted = usdFormatter.string(from: NSNumber(value: amount)) ?? String(format: "%.2f", amount)
        return "$\(formatted)"
    }

    static func formatSecondaryCost(cny: Double) -> String {
        if AppUILanguage.current == .zhHans {
            let formatted = usdFormatter.string(from: NSNumber(value: (cny * 10).rounded() / 10))
            if let formatted, formatted.hasSuffix("0") {
                return "≈ ¥\(String(formatted.dropLast()))"
            }
            return String(format: "≈ ¥%.1f", cny)
        }
        return String(localized: "API 估算 (USD)")
    }

    private func resetCountdownDisplay(for bucket: CockpitQuotaBucket?) -> String {
        guard let friendly = bucket?.resetFriendly, !friendly.isEmpty else {
            return String(localized: "配额充足")
        }
        if friendly == "已就绪" {
            return String(localized: "已就绪")
        }
        if friendly == "未知" {
            return String(localized: "未知")
        }
        if friendly == "配额充足" {
            return String(localized: "配额充足")
        }
        if let timeStr = formatEstimatedResetTime(bucket?.resetTime) {
            return "\(friendly) \(timeStr)"
        }
        return friendly
    }

    private func formatEstimatedResetTime(_ resetTimeStr: String?) -> String? {
        guard let resetTimeStr = resetTimeStr, !resetTimeStr.isEmpty else {
            return nil
        }

        let date: Date?
        let fmtFraction = ISO8601DateFormatter()
        fmtFraction.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let d = fmtFraction.date(from: resetTimeStr) {
            date = d
        } else {
            let fmtStandard = ISO8601DateFormatter()
            fmtStandard.formatOptions = [.withInternetDateTime]
            if let d = fmtStandard.date(from: resetTimeStr) {
                date = d
            } else {
                let df = DateFormatter()
                df.locale = Locale(identifier: "en_US_POSIX")
                df.dateFormat = "yyyy-MM-dd'T'HH:mm:ssZ"
                date = df.date(from: resetTimeStr)
            }
        }

        guard let validDate = date else {
            return nil
        }

        let outputFormatter = DateFormatter()
        outputFormatter.locale = Locale(identifier: "en_US_POSIX")
        outputFormatter.timeZone = TimeZone.current
        outputFormatter.dateFormat = "MM/dd HH:mm"
        return "(\(outputFormatter.string(from: validDate)))"
    }

    private func colorForPercent(_ p: Double) -> Color {
        if p >= 50 {
            return OnyxTheme.success
        } else if p > 20 {
            return OnyxTheme.warning
        } else {
            return OnyxTheme.error
        }
    }

    // MARK: - Threshold Auto-Switch

    @ViewBuilder
    private var autoSwitchSectionCard: some View {
        let cfg = autoSwitchResponse?.config
        let st = autoSwitchResponse?.status
        let statusLabel: String = {
            switch st?.state ?? "disabled" {
            case "watching": return String(localized: "监控中")
            case "pending_debounce": return String(localized: "阈值确认中")
            case "waiting_idle": return String(localized: "等待生成结束")
            case "cooldown": return String(localized: "冷却中")
            case "no_candidates": return String(localized: "无充足备用号")
            case "switched": return String(localized: "已切号")
            case "error": return String(localized: "切号失败")
            default: return String(localized: "未开启")
            }
        }()

        OnyxDisclosureCard(
            isExpanded: $isAutoSwitchExpanded,
            title: String(localized: "阈值自动切号"),
            icon: "arrow.triangle.2.circlepath",
            trailingHint: statusLabel
        ) {
            VStack(alignment: .leading, spacing: 12) {
                Toggle(isOn: Binding(
                    get: { cfg?.enabled ?? false },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await updateAutoSwitch(["enabled": newVal]) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("额度低于阈值自动切号")
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                        Text("默认等当前生成空闲后再切换，避免打断运行中的任务")
                            .font(OnyxFont.sans(OnyxFont.xs))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                }
                .tint(OnyxTheme.inkPrimary)
                .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)

                if let cfg {
                    OnyxHairlineDivider()

                    HStack {
                        Text("监控池窗")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkSecondary)
                        Spacer()
                        let bucketOptions: [(id: String, label: String)] = [
                            ("gemini_5h", "Gemini · 5h"),
                            ("gemini_weekly", "Gemini · Weekly"),
                            ("claude_5h", "Claude · 5h"),
                            ("claude_weekly", "Claude · Weekly")
                        ]
                        let selectedBucketLabel = bucketOptions.first(where: { $0.id == cfg.targetBucket })?.label ?? cfg.targetBucket
                        Menu {
                            ForEach(bucketOptions, id: \.id) { opt in
                                Button {
                                    Task { await updateAutoSwitch(["target_bucket": opt.id]) }
                                } label: {
                                    if cfg.targetBucket == opt.id {
                                        Label(opt.label, systemImage: "checkmark")
                                    } else {
                                        Text(opt.label)
                                    }
                                }
                            }
                        } label: {
                            OnyxDropdownTrigger(text: selectedBucketLabel)
                        }
                        .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)
                    }

                    HStack {
                        Text("触发阈值")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkSecondary)
                        Spacer()
                        let thresholdVal = Int(cfg.thresholdPercent.rounded())
                        let controlsDisabled = isSavingAutoSwitch || AppSettings.shared.isDemoMode
                        OnyxIntStepper(
                            valueText: "≤ \(thresholdVal)%",
                            canDecrement: !controlsDisabled && thresholdVal > 5,
                            canIncrement: !controlsDisabled && thresholdVal < 30,
                            onDecrement: {
                                let next = max(5, thresholdVal - 5)
                                Task { await updateAutoSwitch(["threshold_percent": Double(next)]) }
                            },
                            onIncrement: {
                                let next = min(30, thresholdVal + 5)
                                Task { await updateAutoSwitch(["threshold_percent": Double(next)]) }
                            }
                        )
                    }

                    Toggle(isOn: Binding(
                        get: { cfg.waitUntilIdle },
                        set: { val in Task { await updateAutoSwitch(["wait_until_idle": val]) } }
                    )) {
                        Text("等本轮生成空闲再切")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkPrimary)
                    }
                    .tint(OnyxTheme.inkPrimary)
                    .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)

                    if let toEmail = st?.lastToEmail, !toEmail.isEmpty, let ts = st?.lastSwitchAt, ts > 0 {
                        let d = Date(timeIntervalSince1970: Double(ts) / 1000.0)
                        Text("最近切号：\(d.formatted(date: .omitted, time: .shortened)) → \(isMasked ? Self.maskEmailForDisplay(toEmail) : toEmail)")
                            .font(OnyxFont.sans(OnyxFont.xs))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                }
            }
        }
    }

    private static func maskEmailForDisplay(_ email: String) -> String {
        let parts = email.split(separator: "@", maxSplits: 1)
        guard parts.count == 2 else { return email }
        let local = String(parts[0])
        let prefix = local.count <= 2 ? String(local.prefix(1)) : String(local.prefix(2))
        return "\(prefix)***@\(parts[1])"
    }

    @MainActor
    private func loadAutoSwitchConfig() async {
        guard !AppSettings.shared.isDemoMode, let baseURL = AppSettings.shared.serverURL else { return }
        if let resp = try? await APIClient.shared.fetchAutoSwitchConfig(baseURL: baseURL) {
            autoSwitchResponse = resp
        }
    }

    @MainActor
    private func updateAutoSwitch(_ patch: [String: Any]) async {
        guard !AppSettings.shared.isDemoMode, let baseURL = AppSettings.shared.serverURL else { return }
        isSavingAutoSwitch = true
        defer { isSavingAutoSwitch = false }
        if let resp = try? await APIClient.shared.updateAutoSwitchConfig(baseURL: baseURL, body: patch) {
            autoSwitchResponse = resp
        }
    }
}

public struct WeeklyPaceDetailItem: Identifiable, Sendable {
    public let id = UUID()
    public let title: String
    public let info: WeeklyPaceInfo
    public let bucket: CockpitQuotaBucket?

    public init(title: String, info: WeeklyPaceInfo, bucket: CockpitQuotaBucket? = nil) {
        self.title = title
        self.info = info
        self.bucket = bucket
    }
}

private struct WeeklyPaceDetailSheet: View {
    @Environment(\.dismiss) private var dismiss
    let item: WeeklyPaceDetailItem

    var body: some View {
        let accent: Color = item.info.isOverPacing ? OnyxTheme.warning : OnyxTheme.success
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "\(item.title) 消耗节奏"),
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    OnyxGroupedCard(padding: 14, borderColor: accent.opacity(0.32), borderWidth: 0.9, fillColor: accent.opacity(0.07)) {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 6) {
                                Image(systemName: item.info.isOverPacing ? "exclamationmark.triangle" : "checkmark.circle")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                    .foregroundColor(accent)
                                Text(item.info.isOverPacing ? String(localized: "消耗偏快 (超速透支)") : String(localized: "节奏健康 (额度充裕)"))
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                    .foregroundColor(accent)
                            }
                            Text(item.info.isOverPacing
                                 ? String(localized: "当前额度已消耗 \(String(format: "%.1f%%", item.info.usedPercent))，快于 \(item.info.windowLabel)时间匀速基准线 (\(String(format: "%.1f%%", item.info.expectedUsedPercent)))。若保持此速率可能在周期结束前提前耗尽。")
                                 : String(localized: "当前额度已消耗 \(String(format: "%.1f%%", item.info.usedPercent))，低于或符合 \(item.info.windowLabel)时间匀速基准线 (\(String(format: "%.1f%%", item.info.expectedUsedPercent)))。剩余额度充足，无需担心断粮。"))
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkSecondary)
                                .lineSpacing(2)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }

                    OnyxGroupedCard {
                        detailRow(label: String(localized: "当前实际剩余"), value: String(format: "%.1f%%", item.info.actualRemainingPercent), isPrimary: true)
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        detailRow(label: String(localized: "当前实际已用"), value: String(format: "%.1f%%", item.info.usedPercent), isPrimary: true)
                        if let b = item.bucket, (b.estCycleUsedTokens ?? 0) > 0 || b.estReliable == true {
                            if let used = b.estCycleUsedTokens, used > 0 {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                detailRow(
                                    label: String(localized: "本周期观测已耗"),
                                    value: "~\(AccountQuotaSheet.formatTokensCompact(used))"
                                )
                            }
                            if b.estReliable == true, let rem = b.estRemainingTokens, rem > 0 {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                detailRow(
                                    label: String(localized: "本周期估算约剩"),
                                    value: "~\(AccountQuotaSheet.formatTokensCompact(rem))",
                                    isPrimary: true,
                                    color: OnyxTheme.primary
                                )
                            }
                        }
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        detailRow(label: String(localized: "\(item.info.windowLabel)匀速应剩 (游标位)"), value: String(format: "%.1f%%", item.info.expectedRemainingPercent))
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        detailRow(label: String(localized: "\(item.info.windowLabel)匀速应耗基准"), value: String(format: "%.1f%%", item.info.expectedUsedPercent))
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        detailRow(
                            label: String(localized: "节奏差值 (实际 - 理论)"),
                            value: (item.info.paceDeltaPercent >= 0 ? "+" : "") + String(format: "%.1f%%", item.info.paceDeltaPercent),
                            isPrimary: true,
                            color: accent
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        detailRow(label: String(localized: "重置倒计时"), value: item.info.resetCountdownDisplay)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 24)
            }
        }
        .onyxSheetSurface()
    }

    private func detailRow(label: String, value: String, isPrimary: Bool = false, color: Color? = nil) -> some View {
        HStack {
            Text(label)
                .font(OnyxFont.sans(OnyxFont.compact))
                .foregroundColor(OnyxTheme.inkSecondary)
            Spacer()
            Text(value)
                .font(OnyxFont.sans(OnyxFont.compact, weight: isPrimary ? .semibold : .medium))
                .monospacedDigit()
                .foregroundColor(color ?? (isPrimary ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted))
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
    }
}

extension AccountQuotaSheet {
    @ViewBuilder
    var tokenHistorySection: some View {
        if tokenHistory == nil && isLoadingTokenHistory {
            VStack(spacing: 12) {
                ProgressView()
                Text("正在统计本地 Transcript Token 历史...")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 48)
        } else if let history = tokenHistory {
            let s = history.summary
            let matrix = history.dailyMatrix
            let activeDate = selectedHeatmapDate
                ?? matrix.last(where: { $0.total > 0 })?.date
                ?? matrix.last?.date
            let selectedRec = matrix.first(where: { $0.date == activeDate })

            VStack(spacing: 14) {
                LazyVGrid(columns: [GridItem(.flexible(), spacing: 10), GridItem(.flexible(), spacing: 10)], spacing: 10) {
                    tokenKpiCard(title: String(localized: "今日消耗"), value: Self.formatTokensCompact(s.todayTokens), sub: String(localized: "\(s.activeDays) 活跃日"))
                    tokenKpiCard(title: String(localized: "近 7 日"), value: Self.formatTokensCompact(s.last7dTokens), sub: String(localized: "\(s.totalSteps) 轮采样"))
                    tokenKpiCard(title: String(localized: "累计总 Token"), value: Self.formatTokensCompact(s.totalTokens), sub: "IDE \(Self.formatTokensCompact(s.desktopTokens)) · CLI \(Self.formatTokensCompact(s.cliTokens))")
                    let costSubtitle: String = {
                        if let roi = s.monthlyRoiMultiple, roi > 0,
                           let tier = s.planTier, !tier.isEmpty,
                           let monthUsd = s.thisMonthCostUsd, monthUsd > 0 {
                            return String(localized: "本月 \(Self.formatUSD(monthUsd)) · \(tier) \(String(format: "%.1fx", roi))")
                        }
                        return Self.formatSecondaryCost(cny: s.estimatedCostCny)
                    }()
                    tokenKpiCard(title: String(localized: "API 折算"), value: Self.formatUSD(s.estimatedCostUsd), sub: costSubtitle)
                }

                if let eq = TokenBookEquivalent.resolve(from: history) {
                    OnyxGroupedCard(padding: 12) {
                        HStack(spacing: 11) {
                            ZStack {
                                RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                    .fill(OnyxTheme.frame)
                                    .frame(width: 34, height: 34)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                            .stroke(OnyxTheme.border, lineWidth: 0.75)
                                    )
                                Image(systemName: "books.vertical")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                            VStack(alignment: .leading, spacing: 2) {
                                Text(eq.sentence)
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(2)
                                Text(eq.authorOrigin)
                                    .font(OnyxFont.sans(OnyxFont.xs))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(1)
                            }
                            Spacer(minLength: 4)
                        }
                    }
                }

                let totalSrc = max(Int64(1), s.desktopTokens + s.cliTokens)
                let desktopPct = Int((Double(s.desktopTokens) * 100.0) / Double(totalSrc))
                let cliPct = s.cliTokens > 0 ? (100 - desktopPct) : 0
                OnyxGroupedCard(padding: 12) {
                    HStack {
                        Text("桌面客户端 \(desktopPct)% · CLI \(cliPct)%")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkSecondary)
                        Spacer()
                        Text(selectedChartType.statusBarLabel)
                            .font(OnyxFont.sans(OnyxFont.xs))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .contentTransition(.numericText())
                            .animation(.easeInOut(duration: 0.18), value: selectedChartType)
                    }
                }

                let allModels = history.resolvedModelSummary
                TokenHistoryChartCarouselCard(
                    matrix: matrix,
                    modelSummary: allModels,
                    selectedDate: activeDate,
                    selectedChart: $selectedChartType,
                    onSelectDate: { date in
                        selectedHeatmapDate = date
                        expandedInspectorModel = nil
                    },
                    onUserSelectChart: { chart in
                        AppSettings.shared.tokenHistoryChartType = chart.rawValue
                    },
                    onOpenAllModels: allModels.isEmpty ? nil : {
                        showAllModelsSheet = true
                    }
                )
                .onAppear {
                    if !hasInitializedChartType {
                        let resolved = TokenHistoryChartType.resolveDefault(
                            savedRawValue: AppSettings.shared.tokenHistoryChartType,
                            activeDays: s.activeDays
                        )
                        hasInitializedChartType = true
                        if resolved != selectedChartType {
                            suppressNextChartPersist = true
                            selectedChartType = resolved
                        }
                    }
                }
                .onChange(of: selectedChartType) { _, newValue in
                    if suppressNextChartPersist {
                        suppressNextChartPersist = false
                        return
                    }
                    if hasInitializedChartType {
                        AppSettings.shared.tokenHistoryChartType = newValue.rawValue
                    }
                }

                if let rec = selectedRec {
                    tokenInspectorCard(record: rec)
                }

                if history.updatedAt > 0 {
                    Text("本地历史扫描于 \(history.updatedAtDate.formatted(date: .omitted, time: .standard))")
                        .font(OnyxFont.sans(OnyxFont.xs))
                        .monospacedDigit()
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.top, 2)
                }
            }
        } else {
            VStack(spacing: 12) {
                Text("暂无 Token 历史数据")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                Button("点击加载") {
                    Task { await onLoadTokenHistory?(true) }
                }
                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 44)
        }
    }

    private func tokenKpiCard(title: String, value: String, sub: String) -> some View {
        OnyxGroupedCard(padding: 13) {
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .font(OnyxFont.sans(OnyxFont.xs))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                Text(value)
                    .font(OnyxFont.sans(OnyxFont.xl, weight: .bold))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .lineLimit(1)
                Text(sub)
                    .font(OnyxFont.sans(OnyxFont.xs))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                    .allowsTightening(true)
            }
        }
    }

    private func tokenInspectorCard(record: DailyTokenRecord) -> some View {
        let allDayModels = record.models.sorted { lhs, rhs in
            if lhs.value != rhs.value { return lhs.value > rhs.value }
            return lhs.key < rhs.key
        }
        return OnyxGroupedCard(padding: 14) {
            VStack(alignment: .leading, spacing: 10) {
                HStack {
                    Text("\(record.date) 用量明细")
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                    Spacer()
                    Text("\(Self.formatTokensCompact(record.total)) · $\(String(format: "%.3f", record.costUsd))")
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                        .monospacedDigit()
                        .foregroundColor(OnyxTheme.inkPrimary)
                }
                OnyxHairlineDivider()
                HStack {
                    inspectorCell(String(localized: "Input"), Self.formatTokensCompact(record.input))
                    Spacer()
                    inspectorCell(String(localized: "Cache Hit"), Self.formatTokensCompact(record.cacheRead))
                    Spacer()
                    inspectorCell(String(localized: "Output"), Self.formatTokensCompact(record.output))
                    Spacer()
                    inspectorCell(String(localized: "Thinking"), Self.formatTokensCompact(record.thinking))
                }
                if !allDayModels.isEmpty {
                    OnyxHairlineDivider()
                    VStack(spacing: 6) {
                        ForEach(allDayModels, id: \.key) { pair in
                            let detail = record.modelDetails?[pair.key]
                            let canExpand = detail.map { $0.input > 0 || $0.output > 0 || $0.cacheRead > 0 || $0.thinking > 0 } ?? false
                            let isExpanded = canExpand && expandedInspectorModel == pair.key
                            VStack(alignment: .leading, spacing: 5) {
                                HStack {
                                    Text(pair.key)
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: isExpanded ? .semibold : .regular))
                                        .foregroundColor(isExpanded ? OnyxTheme.inkPrimary : OnyxTheme.inkSecondary)
                                        .lineLimit(1)
                                    Spacer()
                                    Text(Self.formatTokensCompact(pair.value))
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                        .monospacedDigit()
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                }
                                if isExpanded, let detail {
                                    HStack {
                                        Text("In \(Self.formatTokensCompact(detail.input))")
                                        Spacer()
                                        Text("Cache \(Self.formatTokensCompact(detail.cacheRead))")
                                        Spacer()
                                        Text("Out \(Self.formatTokensCompact(detail.output))")
                                        if detail.thinking > 0 {
                                            Spacer()
                                            Text("Think \(Self.formatTokensCompact(detail.thinking))")
                                        }
                                    }
                                    .font(OnyxFont.sans(OnyxFont.xs))
                                    .monospacedDigit()
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 5)
                                    .background(OnyxTheme.frame)
                                    .clipShape(radii.fieldShape)
                                }
                            }
                            .contentShape(Rectangle())
                            .onTapGesture {
                                guard canExpand else { return }
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.easeInOut(duration: 0.16)) {
                                    expandedInspectorModel = isExpanded ? nil : pair.key
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    private func inspectorCell(_ label: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(OnyxFont.sans(OnyxFont.xs)).foregroundColor(OnyxTheme.inkMuted)
            Text(value).font(OnyxFont.sans(OnyxFont.sm, weight: .semibold)).monospacedDigit().foregroundColor(OnyxTheme.inkPrimary)
        }
    }

    public static func formatTokensCompact(_ tokens: Int64) -> String {
        if tokens >= 1_000_000_000 { return String(format: "%.2fB", Double(tokens) / 1_000_000_000.0) }
        if tokens >= 1_000_000 { return String(format: "%.2fM", Double(tokens) / 1_000_000.0) }
        if tokens >= 1_000 { return String(format: "%.1fK", Double(tokens) / 1_000.0) }
        return "\(tokens)"
    }

    @MainActor
    private func renderTokenHistoryImage(failureTitle: String) -> UIImage? {
        guard let history = tokenHistory else { return nil }

        let matrix = history.dailyMatrix
        let activeDate = selectedHeatmapDate
            ?? matrix.last(where: { $0.total > 0 })?.date
            ?? matrix.last?.date
        let selectedRec = matrix.first(where: { $0.date == activeDate })

        let card = TokenHistoryShareCardView(
            history: history,
            selectedRecord: selectedRec,
            chartType: selectedChartType,
            colorScheme: colorScheme,
            skin: AppSettings.shared.resolvedShareCardSkin(for: colorScheme),
            exportDate: Date()
        )

        guard let image = card.renderImage(displayScale: displayScale) else {
            alertTitle = failureTitle
            errorMessage = String(localized: "长图生成失败，请稍后重试")
            return nil
        }

        return image
    }

    @MainActor
    private func saveTokenHistory() async {
        guard !isSavingTokenHistory, !isSharingTokenHistory else { return }
        isSavingTokenHistory = true
        defer { isSavingTokenHistory = false }

        guard let image = renderTokenHistoryImage(failureTitle: String(localized: "保存失败")) else {
            return
        }

        if case .saved = await ImageActions.saveWithFeedback(image) {
            AppReviewManager.shared.recordHighValueDelight(.shareCardExported, deferUntilDismiss: true)
        }
    }

    @MainActor
    private func shareTokenHistory() {
        guard tokenHistory != nil, !isSavingTokenHistory, !isSharingTokenHistory else { return }
        showTokenHistoryShareSheet = true
    }
}

private struct ModelUsageBreakdownSheet: View {
    @Environment(\.dismiss) private var dismiss
    let models: [ModelTokenBreakdown]

    private var grandTotal: Int64 {
        max(1, models.reduce(Int64(0)) { $0 + $1.total })
    }

    private func dotColor(for idx: Int) -> Color {
        switch idx % 4 {
        case 0: return OnyxTheme.inkPrimary
        case 1: return OnyxTheme.primary
        case 2: return OnyxTheme.success
        default: return OnyxTheme.warning
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "模型用量明细"),
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                OnyxGroupedCard {
                    ForEach(Array(models.enumerated()), id: \.element.id) { idx, item in
                        let pct = Double(item.total) * 100.0 / Double(grandTotal)
                        let hasDetail = item.input > 0 || item.output > 0 || item.cacheRead > 0 || item.thinking > 0
                        VStack(alignment: .leading, spacing: 8) {
                            HStack(spacing: 7) {
                                Circle()
                                    .fill(dotColor(for: idx))
                                    .frame(width: 7, height: 7)
                                Text(item.model)
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                                Spacer(minLength: 6)
                                Text(AccountQuotaSheet.formatTokensCompact(item.total))
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .bold))
                                    .monospacedDigit()
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Text(String(format: "%.1f%%", pct))
                                    .font(OnyxFont.sans(OnyxFont.xs))
                                    .monospacedDigit()
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                            if hasDetail {
                                HStack {
                                    detailCell(String(localized: "Input"), AccountQuotaSheet.formatTokensCompact(item.input))
                                    Spacer()
                                    detailCell(String(localized: "Cache Hit"), AccountQuotaSheet.formatTokensCompact(item.cacheRead))
                                    Spacer()
                                    detailCell(String(localized: "Output"), AccountQuotaSheet.formatTokensCompact(item.output))
                                    Spacer()
                                    detailCell(String(localized: "Thinking"), AccountQuotaSheet.formatTokensCompact(item.thinking))
                                }
                                if item.steps > 0 || item.costUsd > 0 || (item.medianTps ?? 0) > 0 {
                                    HStack {
                                        Text("\(item.steps) 轮采样")
                                            .font(OnyxFont.sans(OnyxFont.xs))
                                            .monospacedDigit()
                                            .foregroundColor(OnyxTheme.inkMuted)
                                        if let tps = item.medianTps, tps > 0 {
                                            let ttftPart = (item.medianTtftSec ?? 0) > 0
                                                ? String(format: " · %.1fs", item.medianTtftSec ?? 0)
                                                : ""
                                            Text("· \(String(format: "%.1f", tps)) t/s\(ttftPart)")
                                                .font(OnyxFont.sans(OnyxFont.xs))
                                                .monospacedDigit()
                                                .foregroundColor(OnyxTheme.inkMuted)
                                        }
                                        Spacer()
                                        Text(String(format: "$%.3f", item.costUsd))
                                            .font(OnyxFont.sans(OnyxFont.xs))
                                            .monospacedDigit()
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                }
                            }
                        }
                        .padding(14)

                        if idx < models.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 24)
            }
        }
        .onyxSheetSurface()
    }

    private func detailCell(_ label: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(OnyxFont.sans(OnyxFont.xs)).foregroundColor(OnyxTheme.inkMuted)
            Text(value).font(OnyxFont.sans(OnyxFont.sm, weight: .semibold)).monospacedDigit().foregroundColor(OnyxTheme.inkPrimary)
        }
    }
}
