import ActivityKit
import SwiftUI
import UIKit
import UserNotifications

public struct SettingsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @State private var settings = AppSettings.shared
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @State private var connectionManager = ConnectionManager.shared
    @State private var pushManager = PushNotificationManager.shared
    @State private var aiAssist = AIAssistManager.shared
    @State private var showClearCacheAlert: Bool = false
    @State private var showUnpairAlert: Bool = false
    @State private var showPairingSheet: Bool = false
    @State private var isPairingInProgress: Bool = false
    @State private var pairingErrorMessage: String? = nil
    @State private var isProbingHero: Bool = false
    @State private var isRefreshingModels: Bool = false
    @State private var lanAddress: String = ""
    @State private var customAddress: String = ""
    @State private var modelCatalog = ModelCatalogStore.shared
    @State private var showMcpSkillsSheet: Bool = false
    @State private var webSheetURL: IdentifiableURL? = nil
    @State private var showPrivacyPolicySheet: Bool = false
    @State private var showLicensesSheet: Bool = false
    @State private var desktopUpdateStatus: DesktopUpdateStatus? = nil
    @State private var gatewayUpdateStatus: GatewaySelfUpdateStatus? = nil
    @State private var permissionPreset: String = AppSettings.shared.cachedPermissionPreset
    @State private var confirmedPermissionPreset: String = AppSettings.shared.cachedPermissionPreset
    @State private var showAutoPermissionConfirm: Bool = false
    @State private var permissionErrorMessage: String? = nil
    @State private var probeTask: Task<Void, Never>? = nil
    public let linkMonitor: ConversationEventsClient?

    public init(linkMonitor: ConversationEventsClient? = nil) {
        self.linkMonitor = linkMonitor
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: String(localized: "设置"),
                    onDismiss: { dismiss() }
                )

                ScrollView(showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 18) {
                        // MARK: - 1. 顶部融合网关 + 配对英雄卡
                        gatewayPairingHeroCard

                        // MARK: - 2. 模型偏好
                        modelPreferencesSection

                        // MARK: - 3. 界面与交互
                        interfaceAndInteractionSection

                        // MARK: - 4. AnGe-Gravity 跨端偏好
                        angeGravitySyncSection

                        // MARK: - 5. 网络直连配置
                        networkEndpointsSection

                        // MARK: - 6. 通知、语音与手势
                        notificationsAndVoiceSection

                        // MARK: - 7. 存储与设备操作
                        storageAndDeviceSection

                        // MARK: - 8. 关于
                        aboutSection
                    }
                    .padding(.horizontal, 16)
                    .padding(.top, 4)
                    .padding(.bottom, 32)
                }
                .modifier(DisableScrollEdgeEffectIfAvailable())
            }
            .background(OnyxTheme.shell.ignoresSafeArea())
            .tint(OnyxTheme.inkPrimary)
            .toolbar(.hidden, for: .navigationBar)
        }
        .tint(OnyxTheme.inkPrimary)
        .presentationDragIndicator(.visible)
        .onAppear {
            lanAddress = settings.lanServerURL ?? ""
            customAddress = settings.customServerURL ?? ""
            let normCached = PermissionStateResponse.canonicalMode(from: settings.cachedPermissionPreset)
            permissionPreset = normCached
            confirmedPermissionPreset = normCached
        }
        .onDisappear {
            probeTask?.cancel()
            let normCustom = normalizeURLString(customAddress)
            if normCustom != (settings.customServerURL ?? "") {
                settings.customServerURL = normCustom.isEmpty ? nil : normCustom
            }
            let normLan = normalizeURLString(lanAddress)
            if normLan != (settings.lanServerURL ?? "") {
                settings.lanServerURL = normLan.isEmpty ? nil : normLan
            }
        }
        .task {
            DiagnosticLogStore.shared.setCurrentScreen("Settings")
            async let authRefresh: Void = pushManager.refreshAuthorizationStatus()
            _ = await connectionManager.probeEndpoints()
            await authRefresh
            await aiAssist.fetchStatus()
            await pushManager.fetchAlertPreferences()

            guard !Task.isCancelled else { return }
            if let url = settings.serverURL {
                await modelCatalog.refresh(settings: settings, baseURL: url, force: true)
            }
            if let gwUrl = settings.gatewayURL {
                async let uiPrefsRefresh: Void = OnyxUIPrefs.shared.syncFromGateway(baseURL: gwUrl)
                if let state = try? await APIClient.shared.fetchPermissionSettings(baseURL: gwUrl) {
                    settings.cachedPermissionPreset = state.effectiveMode
                    confirmedPermissionPreset = state.effectiveMode
                    permissionPreset = state.effectiveMode
                }
                if !settings.isDemoMode {
                    async let desktopUpd = try? APIClient.shared.fetchDesktopUpdateStatus(baseURL: gwUrl)
                    async let gwUpd = try? APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: gwUrl, refresh: false)
                    if let upd = await desktopUpd {
                        desktopUpdateStatus = upd
                    }
                    if let gUpd = await gwUpd {
                        gatewayUpdateStatus = gUpd
                    }
                }
                _ = await uiPrefsRefresh
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
            Task {
                await pushManager.refreshAuthorizationStatus()
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .permissionPresetDidChange)) { notif in
            if let state = notif.object as? PermissionStateResponse {
                settings.cachedPermissionPreset = state.effectiveMode
                confirmedPermissionPreset = state.effectiveMode
                permissionPreset = state.effectiveMode
            }
        }
        .alert("开启全自动 (无沙箱)？", isPresented: $showAutoPermissionConfirm) {
            Button("取消", role: .cancel) {
                permissionPreset = confirmedPermissionPreset
            }
            Button("确认开启", role: .destructive) {
                applyPermissionPreset("turbo")
            }
        } message: {
            Text("开启后 Agent 将关闭终端沙箱并自动执行命令与工作区外写入（同步作用于桌面端全部会话）。日常离席推荐改用「智能自动 (沙箱)」。")
        }
        .alert("权限设置更新失败", isPresented: Binding(
            get: { permissionErrorMessage != nil },
            set: { if !$0 { permissionErrorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { permissionErrorMessage = nil }
        } message: {
            Text(permissionErrorMessage ?? "")
        }
        .alert("配对失败", isPresented: Binding(
            get: { pairingErrorMessage != nil },
            set: { if !$0 { pairingErrorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { pairingErrorMessage = nil }
        } message: {
            Text(pairingErrorMessage ?? "")
        }
        .alert(settings.isDemoMode ? String(localized: "确定退出演示模式？") : String(localized: "确定解除设备配对？"), isPresented: $showUnpairAlert) {
            Button("取消", role: .cancel) {}
            Button(settings.isDemoMode ? String(localized: "退出演示") : String(localized: "解除配对"), role: .destructive) {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                if settings.isDemoMode {
                    settings.unpair()
                    CacheManager.shared.clearCache()
                    DocumentCacheManager.shared.clearCache()
                    NotificationCenter.default.post(name: .deviceTokenRevoked, object: nil, userInfo: ["epoch": GatewayRuntimeState.shared.epoch])
                } else {
                    let hasRemaining = settings.unpairActiveProfile()
                    if !hasRemaining {
                        CacheManager.shared.clearCache()
                        DocumentCacheManager.shared.clearCache()
                        NotificationCenter.default.post(name: .deviceTokenRevoked, object: nil, userInfo: ["epoch": GatewayRuntimeState.shared.epoch])
                    }
                }
                dismiss()
            }
        } message: {
            if settings.isDemoMode {
                Text(String(localized: "将退出演示模式并回到欢迎页，演示数据会被清除。"))
            } else if GatewayProfileStore.shared.hasMultipleGateways,
                      let hostName = GatewayProfileStore.shared.activeProfile?.resolvedDisplayName {
                Text(String(localized: "解除与「\(hostName)」的配对将通知该网关清理此设备绑定，并自动切换至其他已配对主机。"))
            } else {
                Text(String(localized: "解除配对将通知网关清理此设备绑定，并清除本地访问令牌与网关配置。"))
            }
        }
        .alert("确定清空本地缓存？", isPresented: $showClearCacheAlert) {
            Button("取消", role: .cancel) {}
            Button("清空", role: .destructive) {
                CacheManager.shared.clearCache()
                DocumentCacheManager.shared.clearCache()
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            }
        } message: {
            Text("本地缓存的会话消息、方案及离线文档将被清理，下次访问时将从网关重新拉取。")
        }
        .sheet(isPresented: $showPairingSheet) {
            ManualPairingSheet { info in
                performPairing(info: info)
            }
        }
        .sheet(isPresented: $showMcpSkillsSheet) {
            McpSkillsSheet()
        }
        .sheet(item: $webSheetURL) { item in
            SafariWebViewSheet(url: item.url)
        }
        .sheet(isPresented: $showPrivacyPolicySheet) {
            PrivacyPolicySheet(onOpenWeb: { url in
                showPrivacyPolicySheet = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                    webSheetURL = IdentifiableURL(url: url)
                }
            })
        }
        .sheet(isPresented: $showLicensesSheet) {
            OpenSourceLicensesSheet()
        }
    }

    // MARK: - Section 1: 顶部融合网关 + 配对英雄卡

    private var gatewayPairingHeroCard: some View {
        TimelineView(.periodic(from: .now, by: 1)) { context in
            let hero = resolveGatewayHeroStatus(at: context.date)
            OnyxGroupedCard(padding: 16) {
                VStack(alignment: .leading, spacing: 14) {
                    // 状态行
                    HStack(spacing: 8) {
                        Circle()
                            .fill(hero.dotColor)
                            .frame(width: 8, height: 8)
                        Text(hero.title)
                            .font(OnyxFont.sans(OnyxFont.lg, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                        Spacer(minLength: 8)
                        OnyxMonochromeBadge(
                            hero.badgeText,
                            tone: hero.badgeTone,
                            isCapsule: false
                        )
                    }

                    // 端点/端口紧凑行 + 双微描边按钮
                    HStack(alignment: .center, spacing: 8) {
                        Text(hero.metaLine)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .minimumScaleFactor(0.85)

                        Spacer(minLength: 6)

                        Button {
                            triggerHeroProbe()
                        } label: {
                            HStack(spacing: 4) {
                                if isProbingHero || connectionManager.isProbing {
                                    ProgressView()
                                        .controlSize(.mini)
                                } else {
                                    Image(systemName: "arrow.clockwise")
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                }
                                Text("重新嗅探")
                                    .lineLimit(1)
                            }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                        .disabled(isProbingHero)

                        NavigationLink {
                            NetworkDiagnosticsSettingsView(linkMonitor: linkMonitor)
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "doc.text")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                Text("诊断日志")
                                    .lineLimit(1)
                            }
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .padding(.horizontal, 11)
                            .frame(minHeight: 32)
                            .background(
                                RoundedRectangle(cornerRadius: uiPrefs.radii.sheetIconRadius, style: .continuous)
                                    .fill(OnyxTheme.surface)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: uiPrefs.radii.sheetIconRadius, style: .continuous)
                                    .stroke(OnyxTheme.outlineBorder, lineWidth: 0.85)
                            )
                        }
                        .buttonStyle(.plain)
                    }

                    // 满宽实黑配对按钮
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showPairingSheet = true
                    } label: {
                        HStack(spacing: 8) {
                            if isPairingInProgress {
                                ProgressView()
                                    .tint(OnyxTheme.actionFg)
                                    .controlSize(.small)
                                Text("正在配对连接...")
                            } else {
                                Image(systemName: "key")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                Text("输入配对码或扫码配对")
                            }
                        }
                    }
                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    .disabled(isPairingInProgress)
                }
            }
        }
    }

    private struct GatewayHeroSnapshot {
        let dotColor: Color
        let title: String
        let badgeText: String
        let badgeTone: OnyxBadgeTone
        let metaLine: String
    }

    private func resolveGatewayHeroStatus(at now: Date) -> GatewayHeroSnapshot {
        let gwStore = GatewayProfileStore.shared
        let activeHostLabel = gwStore.activeProfile?.resolvedDisplayName ?? settings.gatewayPlatformDisplayName
        let activeURL = settings.serverURL
        let portString = activeURL?.port.map { "\($0)" } ?? (activeURL?.scheme == "https" ? "443" : "58900")
        let activeStatus = connectionManager.endpointStatus(for: activeURL?.absoluteString)
        let latencyText: String = {
            guard let st = activeStatus, st.isReachable, st.latencyMs > 0 else { return "" }
            return " · \(max(1, Int(st.latencyMs.rounded())))ms"
        }()

        if settings.isDemoMode {
            return GatewayHeroSnapshot(
                dotColor: OnyxTheme.success,
                title: String(localized: "演示模式运行中"),
                badgeText: String(localized: "演示模式"),
                badgeTone: .muted,
                metaLine: String(localized: "本地模拟网关 · 端口 \(portString)")
            )
        }

        guard settings.isPaired else {
            return GatewayHeroSnapshot(
                dotColor: OnyxTheme.inkMuted,
                title: String(localized: "网关未配对"),
                badgeText: String(localized: "未配对"),
                badgeTone: .muted,
                metaLine: String(localized: "端口 \(portString) · 等待设备配对")
            )
        }

        let route = activeURL.map {
            AppSettings.classifyRoute(
                url: $0,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
        }
        let hostShort = route?.shortLabel ?? activeHostLabel
        let meta = String(localized: "端口 \(portString) · \(hostShort)\(latencyText)")

        if let monitor = linkMonitor {
            switch monitor.linkState(at: now) {
            case .connected:
                return GatewayHeroSnapshot(
                    dotColor: OnyxTheme.success,
                    title: String(localized: "网关已连接"),
                    badgeText: gwStore.hasMultipleGateways ? activeHostLabel : String(localized: "已配对"),
                    badgeTone: .semantic(OnyxTheme.success),
                    metaLine: meta
                )
            case .attention:
                let title = monitor.desktopState == "down"
                    ? String(localized: "电脑端未就绪")
                    : (monitor.isConnected ? String(localized: "连接不稳") : String(localized: "网关重连中"))
                return GatewayHeroSnapshot(
                    dotColor: OnyxTheme.warning,
                    title: title,
                    badgeText: String(localized: "已配对"),
                    badgeTone: .semantic(OnyxTheme.warning),
                    metaLine: meta
                )
            case .disconnected:
                return GatewayHeroSnapshot(
                    dotColor: OnyxTheme.error,
                    title: String(localized: "网关未连接"),
                    badgeText: String(localized: "已配对"),
                    badgeTone: .semantic(OnyxTheme.error),
                    metaLine: meta
                )
            case .unknown:
                break
            }
        }

        if let st = activeStatus {
            if st.isReachable {
                return GatewayHeroSnapshot(
                    dotColor: OnyxTheme.success,
                    title: String(localized: "网关已连接"),
                    badgeText: gwStore.hasMultipleGateways ? activeHostLabel : String(localized: "已配对"),
                    badgeTone: .semantic(OnyxTheme.success),
                    metaLine: meta
                )
            }
            return GatewayHeroSnapshot(
                dotColor: OnyxTheme.error,
                title: String(localized: "网关未连接"),
                badgeText: String(localized: "已配对"),
                badgeTone: .semantic(OnyxTheme.error),
                metaLine: meta
            )
        }

        return GatewayHeroSnapshot(
            dotColor: OnyxTheme.inkMuted,
            title: connectionManager.isProbing ? String(localized: "正在探活网关...") : String(localized: "网关连接中"),
            badgeText: String(localized: "已配对"),
            badgeTone: .muted,
            metaLine: meta
        )
    }

    private func triggerHeroProbe() {
        guard !isProbingHero else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isProbingHero = true
        Task {
            _ = await connectionManager.probeEndpoints(forceLanProbe: true)
            linkMonitor?.reconnect()
            isProbingHero = false
        }
    }

    private func performPairing(info: PairingInfo) {
        isPairingInProgress = true
        Task { @MainActor in
            defer { isPairingInProgress = false }
            do {
                _ = try await PairingService.shared.pair(with: info)
                settings.refreshPairedState()
                lanAddress = settings.lanServerURL ?? ""
                customAddress = settings.customServerURL ?? ""
                _ = await connectionManager.probeEndpoints(forceLanProbe: true)
                linkMonitor?.reconnect()
                if let url = settings.serverURL {
                    await modelCatalog.refresh(settings: settings, baseURL: url, force: true)
                }
                UINotificationFeedbackGenerator().notificationOccurred(.success)
            } catch {
                UINotificationFeedbackGenerator().notificationOccurred(.error)
                pairingErrorMessage = error.localizedDescription
            }
        }
    }

    // MARK: - Section 2: 模型偏好

    private var modelPreferencesSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "模型偏好")) {
                Button {
                    refreshModelCatalog()
                } label: {
                    HStack(spacing: 4) {
                        if isRefreshingModels || modelCatalog.isLoading {
                            ProgressView()
                                .controlSize(.mini)
                        } else {
                            Image(systemName: "arrow.triangle.2.circlepath")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        }
                        Text("刷新列表")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                    }
                    .foregroundColor(OnyxTheme.inkMuted)
                }
                .buttonStyle(.plain)
                .disabled(isRefreshingModels)
            }

            OnyxGroupedCard {
                favoriteModelPicker(
                    icon: "cpu",
                    title: String(localized: "首选模型"),
                    selection: $settings.favoriteModel1,
                    onSelect: { selectedID in
                        modelCatalog.saveFavoriteModels(
                            favorite1: selectedID,
                            favorite2: settings.favoriteModel2,
                            settings: settings,
                            baseURL: settings.serverURL
                        )
                    }
                )
                OnyxHairlineDivider(leadingInset: 46)
                favoriteModelPicker(
                    icon: "square.stack.3d.up",
                    title: String(localized: "次选模型"),
                    selection: $settings.favoriteModel2,
                    onSelect: { selectedID in
                        modelCatalog.saveFavoriteModels(
                            favorite1: settings.favoriteModel1,
                            favorite2: selectedID,
                            settings: settings,
                            baseURL: settings.serverURL
                        )
                    }
                )
            }

            sectionFooter(favoriteModelFooter)
        }
    }

    private func refreshModelCatalog() {
        guard !isRefreshingModels else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isRefreshingModels = true
        Task {
            if let url = settings.serverURL {
                await modelCatalog.refresh(settings: settings, baseURL: url, force: true)
            }
            isRefreshingModels = false
        }
    }

    // MARK: - Section 3: 界面与交互

    private var themeDisplayLabel: String {
        switch settings.themeMode {
        case "light": return String(localized: "浅色")
        case "dark": return String(localized: "深色")
        default: return String(localized: "跟随系统")
        }
    }

    private var interfaceAndInteractionSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "界面与交互"))

            OnyxGroupedCard {
                // 界面外观
                Menu {
                    ForEach([
                        ("system", String(localized: "跟随系统")),
                        ("light", String(localized: "浅色")),
                        ("dark", String(localized: "深色"))
                    ], id: \.0) { mode, label in
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            settings.themeMode = mode
                            settings.applyAppearance()
                        } label: {
                            if settings.themeMode == mode {
                                Label(label, systemImage: "checkmark")
                            } else {
                                Text(label)
                            }
                        }
                    }
                } label: {
                    OnyxSettingsRow(
                        icon: "sun.max",
                        title: String(localized: "界面外观"),
                        value: themeDisplayLabel,
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 字号缩放
                Menu {
                    ForEach(AppSettings.FontSizeScale.allCases) { scale in
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            settings.fontSizeScale = scale
                        } label: {
                            if settings.fontSizeScale == scale {
                                Label(scale.displayName, systemImage: "checkmark")
                            } else {
                                Text(scale.displayName)
                            }
                        }
                    }
                } label: {
                    OnyxSettingsRow(
                        icon: "textformat.size",
                        title: String(localized: "字号缩放"),
                        value: settings.fontSizeScale.displayName,
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 输入栏权限护盾
                OnyxSettingsRow(icon: "shield", title: String(localized: "输入栏权限护盾")) {
                    Toggle("", isOn: $settings.showInputBarPermissionChip)
                        .labelsHidden()
                        .tint(OnyxTheme.inkPrimary)
                        .onChange(of: settings.showInputBarPermissionChip) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                }

                OnyxHairlineDivider(leadingInset: 46)

                // Agent 权限模式
                NavigationLink {
                    AgentPermissionSettingsView(
                        confirmedPermissionPreset: $confirmedPermissionPreset,
                        onApplyPreset: { next in
                            applyPermissionPreset(next)
                        }
                    )
                } label: {
                    OnyxSettingsRow(
                        icon: "shield.lefthalf.filled",
                        title: String(localized: "Agent 权限模式"),
                        showChevron: true
                    ) {
                        Text(PermissionStateResponse.compactChipLabel(forMode: confirmedPermissionPreset))
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(confirmedPermissionPreset == "turbo" ? OnyxTheme.warning : OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 工具与扩展中心 (MCP · 技能)
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showMcpSkillsSheet = true
                } label: {
                    OnyxSettingsRow(
                        icon: "puzzlepiece.extension",
                        title: String(localized: "工具与扩展中心"),
                        value: String(localized: "MCP · 技能"),
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 智能辅助
                NavigationLink {
                    AIAssistSettingsView()
                } label: {
                    OnyxSettingsRow(
                        icon: "sparkles",
                        title: String(localized: "智能辅助"),
                        value: aiAssist.summaryText,
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 界面显示
                NavigationLink {
                    InterfaceDisplaySettingsView()
                } label: {
                    OnyxSettingsRow(
                        icon: "slider.horizontal.3",
                        title: String(localized: "界面显示"),
                        value: interfaceDisplaySummary,
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)
            }
        }
    }

    // MARK: - Section 4: AnGe-Gravity 跨端偏好

    private var angeGravitySyncSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader("AnGe-Gravity")

            OnyxGroupedCard {
                Menu {
                    ForEach(Self.completedTaskDismissChoices(current: uiPrefs.completedTaskDismissMinutes), id: \.minutes) { opt in
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            uiPrefs.setCompletedTaskDismissMinutes(opt.minutes)
                        } label: {
                            if uiPrefs.completedTaskDismissMinutes == opt.minutes {
                                Label(opt.label, systemImage: "checkmark")
                            } else {
                                Text(opt.label)
                            }
                        }
                    }
                } label: {
                    OnyxSettingsRow(
                        icon: "clock.arrow.circlepath",
                        title: String(localized: "已完成任务消失时间"),
                        showChevron: true
                    ) {
                        Text(Self.completedTaskDismissLabel(for: uiPrefs.completedTaskDismissMinutes))
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)

                AnGeCornerRadiusSettingsRow(uiPrefs: uiPrefs)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 12)
            }

            sectionFooter(String(localized: "已完成任务停留时间与全局圆角将通过网关跨端实时同步（桌面端 / Web / iOS / Android）。"))
        }
    }

    // MARK: - Section 5: 网络直连地址

    private var networkEndpointsSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "网络直连地址"))

            OnyxGroupedCard {
                // 局域网
                endpointEditorRow(
                    title: String(localized: "局域网"),
                    placeholder: String(localized: "如 http://192.168.1.50:58900"),
                    text: $lanAddress,
                    savedValue: settings.lanServerURL,
                    onSave: saveLanAddress
                )

                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)

                // 自定义
                endpointEditorRow(
                    title: String(localized: "自定义"),
                    placeholder: String(localized: "如 http://100.x.x.x:58900"),
                    text: $customAddress,
                    savedValue: settings.customServerURL,
                    onSave: saveCustomAddress
                )

                if let id = settings.deviceID, !id.isEmpty {
                    OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                    OnyxSettingsRow(icon: "cpu.fill", title: String(localized: "设备 ID")) {
                        Text(id)
                            .font(OnyxFont.mono(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
            }

            sectionFooter(String(localized: "配置局域网或自定义节点直连地址（如 Tailscale/VPN/DDNS）。点击「保存」即可保存并立即测速探活。"))
        }
    }

    private func endpointEditorRow(
        title: String,
        placeholder: String,
        text: Binding<String>,
        savedValue: String?,
        onSave: @escaping () -> Void
    ) -> some View {
        let isDirty = normalizeURLString(text.wrappedValue) != (savedValue ?? "")
        return VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(title)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                    .foregroundColor(OnyxTheme.inkPrimary)
                Spacer()
                Button(action: onSave) {
                    if !isDirty && savedValue != nil {
                        HStack(spacing: 3) {
                            Image(systemName: "checkmark")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                            Text("已保存")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                        }
                        .foregroundColor(OnyxTheme.inkMuted)
                    } else {
                        Text("保存")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(isDirty ? OnyxTheme.actionFg : OnyxTheme.inkPrimary)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 4)
                            .background(
                                uiPrefs.fieldShape
                                    .fill(isDirty ? OnyxTheme.actionBg : OnyxTheme.muted)
                            )
                            .overlay(
                                uiPrefs.fieldShape
                                    .stroke(isDirty ? Color.clear : OnyxTheme.border, lineWidth: 0.75)
                            )
                    }
                }
                .buttonStyle(.plain)
            }

            TextField(placeholder, text: text)
                .font(OnyxFont.mono(OnyxFont.compact))
                .foregroundColor(OnyxTheme.inkPrimary)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .keyboardType(.URL)
                .onyxInputField(verticalPadding: 8, horizontalPadding: 10)
                .onSubmit(onSave)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }

    // MARK: - Section 6: 通知、语音与手势

    private var notificationsAndVoiceSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "通知与语音"))

            OnyxGroupedCard {
                // 推送通知
                if settings.isDemoMode {
                    OnyxSettingsRow(
                        icon: "bell",
                        title: String(localized: "推送通知"),
                        value: String(localized: "配对网关后可用")
                    )
                } else if pushManager.authorizationStatus == .denied {
                    Button {
                        if let url = URL(string: UIApplication.openSettingsURLString) {
                            UIApplication.shared.open(url)
                        }
                    } label: {
                        OnyxSettingsRow(
                            icon: "bell.slash",
                            title: String(localized: "推送通知"),
                            showChevron: true
                        ) {
                            Text("前往系统设置开启")
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.primary)
                        }
                    }
                    .buttonStyle(.plain)
                } else if pushManager.authorizationStatus == .notDetermined {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task {
                            _ = await pushManager.requestAuthorizationAndRegister()
                        }
                    } label: {
                        OnyxSettingsRow(
                            icon: "bell",
                            title: String(localized: "开启推送通知"),
                            value: String(localized: "未开启"),
                            showChevron: true
                        )
                    }
                    .buttonStyle(.plain)
                } else {
                    OnyxSettingsRow(icon: "bell", title: String(localized: "推送通知")) {
                        Toggle("", isOn: $settings.enablePushNotifications)
                            .labelsHidden()
                            .tint(OnyxTheme.inkPrimary)
                            .onChange(of: settings.enablePushNotifications) { _, enabled in
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if enabled {
                                    pushManager.syncAllTokensIfPaired(force: true)
                                } else {
                                    pushManager.syncPreferencesWithGateway()
                                }
                            }
                    }
                }

                OnyxHairlineDivider(leadingInset: 46)

                // 灵动岛与实时活动
                OnyxSettingsRow(icon: "sparkles.rectangle.stack", title: String(localized: "灵动岛与实时活动")) {
                    Toggle("", isOn: $settings.enableLiveActivities)
                        .labelsHidden()
                        .tint(OnyxTheme.inkPrimary)
                        .onChange(of: settings.enableLiveActivities) { _, enabled in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            if !enabled {
                                ActivityManager.shared.endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
                            }
                            pushManager.syncPreferencesWithGateway()
                        }
                }

                OnyxHairlineDivider(leadingInset: 46)

                // 提醒内容
                NavigationLink {
                    NotificationAlertsSettingsView()
                } label: {
                    OnyxSettingsRow(
                        icon: "bell.badge",
                        title: String(localized: "提醒内容"),
                        value: pushManager.alertPreferencesSummary,
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 通知提示音
                NavigationLink {
                    NotificationSoundSettingsView()
                } label: {
                    OnyxSettingsRow(
                        icon: "speaker.wave.2",
                        title: String(localized: "通知提示音"),
                        value: notificationSoundSummary,
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)

                // 实时语音对话
                OnyxSettingsRow(
                    icon: "waveform",
                    title: String(localized: "实时语音对话"),
                    subtitle: String(localized: "输入框空闲时支持单击双工语音通话与长按听写")
                ) {
                    Toggle("", isOn: $settings.enableVoiceMode)
                        .labelsHidden()
                        .tint(OnyxTheme.inkPrimary)
                        .onChange(of: settings.enableVoiceMode) { _, enabled in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            if !enabled && VoiceCallManager.shared.isInCall {
                                VoiceCallManager.shared.endCall()
                            }
                        }
                }

                OnyxHairlineDivider(leadingInset: 46)

                // 功能速查与手势指南
                NavigationLink {
                    TipsAndGesturesGuideView()
                } label: {
                    OnyxSettingsRow(
                        icon: "hand.tap",
                        title: String(localized: "功能速查与手势指南"),
                        subtitle: String(localized: "会话手势、模型切换、文件夹过滤与工具看板"),
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)
            }
        }
    }

    // MARK: - Section 7: 存储与设备操作

    private var storageAndDeviceSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "存储与设备"))

            OnyxGroupedCard {
                Button {
                    showClearCacheAlert = true
                } label: {
                    OnyxSettingsRow(
                        icon: "trash",
                        iconColor: OnyxTheme.error,
                        title: String(localized: "清空本地缓存"),
                        subtitle: String(localized: "清理本地缓存的会话与离线文档，下次访问重新拉取")
                    ) {
                        EmptyView()
                    }
                }
                .buttonStyle(.plain)

                if settings.isPaired || settings.isDemoMode {
                    OnyxHairlineDivider(leadingInset: 46)
                    Button {
                        showUnpairAlert = true
                    } label: {
                        HStack(spacing: 11) {
                            Image(systemName: "rectangle.portrait.and.arrow.right")
                                .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                                .foregroundColor(OnyxTheme.error)
                                .frame(width: 22, alignment: .center)
                            Text(settings.isDemoMode ? String(localized: "退出演示模式") : String(localized: "解除设备配对"))
                                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                .foregroundColor(OnyxTheme.error)
                            Spacer()
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 13)
                        .frame(minHeight: 46)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    // MARK: - Section 8: 关于

    private var aboutSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "关于"))

            OnyxGroupedCard {
                OnyxSettingsRow(
                    icon: "app.badge",
                    title: String(localized: "应用名称"),
                    value: "AnGe-Gravity"
                )

                OnyxHairlineDivider(leadingInset: 46)

                OnyxSettingsRow(
                    icon: "info.circle",
                    title: String(localized: "版本"),
                    value: Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.3.0"
                )

                if settings.isPaired && !settings.isDemoMode {
                    let anyHostUpdate = (desktopUpdateStatus?.hasUpdate == true) || (gatewayUpdateStatus?.hasUpdate == true)
                    let hasHostStatus = (desktopUpdateStatus != nil) || (gatewayUpdateStatus != nil)
                    OnyxHairlineDivider(leadingInset: 46)
                    NavigationLink {
                        DesktopUpdateSheet(
                            initialStatus: desktopUpdateStatus,
                            initialGatewayStatus: gatewayUpdateStatus,
                            onStatusUpdated: { dStatus, gStatus in
                                if let dStatus { desktopUpdateStatus = dStatus }
                                if let gStatus { gatewayUpdateStatus = gStatus }
                            }
                        )
                    } label: {
                        OnyxSettingsRow(
                            icon: "arrow.down.circle",
                            title: String(localized: "宿主机更新"),
                            showChevron: true
                        ) {
                            if anyHostUpdate {
                                OnyxMonochromeBadge(String(localized: "有新版"), tone: .inverted)
                            } else if hasHostStatus {
                                Text("已是最新")
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                }

                if let shareURL = appShareURL {
                    OnyxHairlineDivider(leadingInset: 46)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        NativeSharePresenter.shareURL(
                            shareURL,
                            title: "AnGe-Gravity",
                            subject: "AnGe-Gravity",
                            message: appShareMessage,
                            icon: UIImage(named: "AppLogo")
                        )
                    } label: {
                        OnyxSettingsRow(icon: "square.and.arrow.up", title: String(localized: "分享此应用"), showChevron: true) {
                            EmptyView()
                        }
                    }
                    .buttonStyle(.plain)
                }

                OnyxHairlineDivider(leadingInset: 46)
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    if let url = URL(string: "https://github.com/liandu2024/AnGe-Antigravity") {
                        openURL(url)
                    }
                } label: {
                    OnyxSettingsRow(
                        icon: "chevron.left.forwardslash.chevron.right",
                        title: String(localized: "支持与源代码"),
                        value: "GitHub",
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)
                Button {
                    showPrivacyPolicySheet = true
                } label: {
                    OnyxSettingsRow(
                        icon: "hand.raised",
                        title: String(localized: "隐私政策"),
                        showChevron: true
                    ) {
                        EmptyView()
                    }
                }
                .buttonStyle(.plain)

                OnyxHairlineDivider(leadingInset: 46)
                Button {
                    showLicensesSheet = true
                } label: {
                    OnyxSettingsRow(
                        icon: "doc.plaintext",
                        title: String(localized: "开源许可"),
                        value: "MIT",
                        showChevron: true
                    )
                }
                .buttonStyle(.plain)
            }
        }
    }

    private func sectionFooter(_ text: String) -> some View {
        Text(text)
            .font(OnyxFont.sans(OnyxFont.sm))
            .foregroundColor(OnyxTheme.inkMuted)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 4)
            .padding(.top, 7)
    }

    // MARK: - Helpers

    private func normalizeURLString(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !trimmed.isEmpty else { return "" }
        if !trimmed.lowercased().hasPrefix("http://") && !trimmed.lowercased().hasPrefix("https://") {
            return "http://" + trimmed
        }
        return trimmed
    }

    private func saveLanAddress() {
        let normalized = normalizeURLString(lanAddress)
        lanAddress = normalized
        settings.lanServerURL = normalized.isEmpty ? nil : normalized
        scheduleProbeEndpoints()
    }

    private func saveCustomAddress() {
        let normalized = normalizeURLString(customAddress)
        customAddress = normalized
        settings.customServerURL = normalized.isEmpty ? nil : normalized
        scheduleProbeEndpoints()
    }

    private func scheduleProbeEndpoints() {
        probeTask?.cancel()
        probeTask = Task {
            try? await Task.sleep(nanoseconds: 500_000_000)
            guard !Task.isCancelled else { return }
            await connectionManager.probeEndpoints(forceLanProbe: true)
        }
    }

    private func applyPermissionPreset(_ preset: String) {
        guard let url = settings.gatewayURL else {
            permissionPreset = confirmedPermissionPreset
            return
        }
        Task {
            do {
                let state = try await APIClient.shared.updatePermissionPreset(preset: preset, baseURL: url)
                settings.cachedPermissionPreset = state.effectiveMode
                confirmedPermissionPreset = state.effectiveMode
                permissionPreset = state.effectiveMode
                NotificationCenter.default.post(name: .permissionPresetDidChange, object: state)
            } catch {
                permissionPreset = confirmedPermissionPreset
                permissionErrorMessage = error.localizedDescription
            }
        }
    }

    private var interfaceDisplaySummary: String {
        let states = [
            settings.showToolExecutionDetails,
            settings.showRunningTasksExpanded,
            settings.showAlwaysContextMeter,
            settings.newChatLaunchpadEnabled,
            settings.weeklyPaceCursorEnabled,
            settings.modelPickerQuotaEnabled
        ]
        let count = states.filter { $0 }.count
        if count == states.count {
            return String(localized: "全部开启")
        } else if count == 0 {
            return String(localized: "全部关闭")
        }
        return String(localized: "已开 \(count)/6")
    }

    private var notificationSoundSummary: String {
        let completeName = NotificationSoundOption.displayName(
            for: settings.notificationCompleteSound,
            in: NotificationSoundOption.completeOptions
        )
        let actionName = NotificationSoundOption.displayName(
            for: settings.notificationActionSound,
            in: NotificationSoundOption.actionOptions
        )
        return "\(completeName) · \(actionName)"
    }

    private var appShareURL: URL? {
        URL(string: "https://github.com/liandu2024/AnGe-Antigravity")
    }

    private var appShareMessage: String {
        String(localized: "推荐 AnGe-Gravity —— Google Antigravity 原生移动客户端，支持实时审批、任务进度与额度监控")
    }

    private static func completedTaskDismissChoices(current: Int) -> [(minutes: Int, label: String)] {
        var list: [(minutes: Int, label: String)] = [
            (0, String(localized: "立即消失")),
            (5, String(localized: "5 分钟")),
            (15, String(localized: "15 分钟")),
            (30, String(localized: "30 分钟（默认）")),
            (60, String(localized: "1 小时")),
            (120, String(localized: "2 小时")),
            (1440, String(localized: "24 小时")),
            (-1, String(localized: "不自动消失"))
        ]
        if !OnyxUIPrefs.dismissPresetOptions.contains(current) {
            list.append((current, String(localized: "\(current) 分钟")))
        }
        return list
    }

    private static func completedTaskDismissLabel(for minutes: Int) -> String {
        switch minutes {
        case 0: return String(localized: "立即消失")
        case 5: return String(localized: "5 分钟")
        case 15: return String(localized: "15 分钟")
        case 30: return String(localized: "30 分钟（默认）")
        case 60: return String(localized: "1 小时")
        case 120: return String(localized: "2 小时")
        case 1440: return String(localized: "24 小时")
        case -1: return String(localized: "不自动消失")
        default: return String(localized: "\(minutes) 分钟")
        }
    }
}

// MARK: - AnGe-Gravity 全局圆角（Open-Box 三档调节与嵌套示意）

private struct AnGeCornerRadiusSettingsRow: View {
    @ObservedObject var uiPrefs: OnyxUIPrefs
    @Environment(\.colorScheme) private var colorScheme

    private var presets: [(value: Int, label: String)] {
        [
            (12, String(localized: "紧凑 12")),
            (18, String(localized: "标准 18")),
            (24, String(localized: "大圆角 24"))
        ]
    }

    var body: some View {
        let baseRadius = uiPrefs.globalCornerRadius
        let isDefault = (baseRadius == OnyxUIPrefs.defaultGlobalCornerRadius)
        let segmentTrackRadius = uiPrefs.fieldRadius
        let segmentItemRadius = uiPrefs.innerFieldRadius

        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                HStack(spacing: 11) {
                    Image(systemName: "square.on.square")
                        .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .frame(width: 22, alignment: .center)
                    Text("全局圆角")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                }

                Spacer(minLength: 4)

                if !isDefault {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        uiPrefs.resetGlobalCornerRadius()
                    } label: {
                        Text("恢复默认")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .foregroundColor(OnyxTheme.primary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 4)
                    }
                    .buttonStyle(.borderless)
                }

                OnyxIntStepper(
                    valueText: "\(baseRadius) pt",
                    canDecrement: baseRadius > OnyxUIPrefs.minGlobalCornerRadius,
                    canIncrement: baseRadius < OnyxUIPrefs.maxGlobalCornerRadius,
                    onDecrement: { uiPrefs.stepGlobalCornerRadius(by: -1) },
                    onIncrement: { uiPrefs.stepGlobalCornerRadius(by: 1) }
                )
            }

            // 3 档快捷分段按钮：紧凑 12 / 标准 18 / 大圆角 24
            HStack(spacing: 4) {
                ForEach(presets, id: \.value) { preset in
                    let isSelected = (baseRadius == preset.value)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        uiPrefs.setGlobalCornerRadius(preset.value, debounce: false)
                    } label: {
                        Text(preset.label)
                            .font(OnyxFont.sans(OnyxFont.compact, weight: isSelected ? .semibold : .medium).monospacedDigit())
                            .foregroundColor(isSelected ? OnyxTheme.inkPrimary : OnyxTheme.inkSecondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.82)
                            .frame(maxWidth: .infinity)
                            .frame(height: 32)
                            .background(
                                RoundedRectangle(cornerRadius: segmentItemRadius, style: .continuous)
                                    .fill(isSelected ? OnyxTheme.surface : Color.clear)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: segmentItemRadius, style: .continuous)
                                    .stroke(isSelected ? OnyxTheme.cardEdge : Color.clear, lineWidth: 0.75)
                            )
                            .shadow(
                                color: isSelected && colorScheme != .dark ? Color.black.opacity(0.04) : .clear,
                                radius: 2,
                                x: 0,
                                y: 1
                            )
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.borderless)
                }
            }
            .padding(3)
            .background(
                RoundedRectangle(cornerRadius: segmentTrackRadius, style: .continuous)
                    .fill(OnyxTheme.muted)
            )

            // 实时三档摘要 + 迷你嵌套圆角示意预览
            VStack(alignment: .leading, spacing: 8) {
                Text(String(localized: "控件 \(Int(uiPrefs.fieldRadius))pt · 卡片 \(Int(uiPrefs.cardRadius))pt · 面板 \(Int(uiPrefs.panelRadius))pt"))
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .regular).monospacedDigit())
                    .foregroundColor(OnyxTheme.inkMuted)

                VStack(alignment: .leading, spacing: 8) {
                    HStack(spacing: 5) {
                        Image(systemName: "rectangle.inset.filled")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                            .foregroundColor(OnyxTheme.inkMuted)
                        Text("面板")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                            .foregroundColor(OnyxTheme.inkMuted)
                        Spacer(minLength: 4)
                        Text("\(Int(uiPrefs.panelRadius))pt")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .regular).monospacedDigit())
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .padding(.horizontal, 2)

                    HStack(spacing: 10) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("卡片")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                            Text("\(Int(uiPrefs.cardRadius))pt")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .regular).monospacedDigit())
                                .foregroundColor(OnyxTheme.inkMuted)
                        }

                        Spacer(minLength: 8)

                        HStack(spacing: 4) {
                            Image(systemName: "sparkle")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                            Text(String(localized: "控件 \(Int(uiPrefs.fieldRadius))pt"))
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold).monospacedDigit())
                        }
                        .foregroundColor(OnyxTheme.actionFg)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 6)
                        .background(
                            RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                                .fill(OnyxTheme.actionBg)
                        )
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                            .fill(OnyxTheme.surface)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.85)
                    )
                }
                .padding(10)
                .background(
                    RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous)
                        .fill(OnyxTheme.frame)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous)
                        .stroke(OnyxTheme.cardEdge, lineWidth: 0.9)
                )
            }
        }
        .animation(.spring(response: 0.24, dampingFraction: 0.86), value: uiPrefs.globalCornerRadius)
    }
}

// MARK: - 网络连接与诊断二级页

private struct NetworkCandidateRowModel: Identifiable {
    let id: String
    let title: String
    let urlString: String
    let hostDisplay: String
    let isActive: Bool
    let isLanOnly: Bool
}

private struct NetworkDiagnosticsSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var connectionManager = ConnectionManager.shared
    let linkMonitor: ConversationEventsClient?

    @State private var isReconnecting = false
    @State private var isRunningDiagnostic = false
    @State private var isCopyingDiagnostic = false
    @State private var diagnosticHops: [DiagnosticHopResult] = []
    @State private var copiedDiagnostic = false
    @State private var nowDate = Date()

    private static func normalizedKey(_ raw: String?) -> String? {
        guard let trimmed = raw?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased(),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    private func beatAgeText(_ date: Date?, now: Date) -> String {
        guard let date else { return "—" }
        let seconds = max(0, Int(now.timeIntervalSince(date)))
        return seconds < 2 ? String(localized: "刚刚") : String(localized: "\(seconds) 秒前")
    }

    private var deviceNetworkText: String {
        if !connectionManager.isConnectedToNetwork {
            return String(localized: "无网络连接")
        }
        if connectionManager.isWifi {
            return connectionManager.isVpnActive ? "Wi-Fi (VPN)" : "Wi-Fi"
        }
        if connectionManager.isCellular {
            return connectionManager.isVpnActive
                ? String(localized: "蜂窝网络 (VPN)")
                : String(localized: "蜂窝网络")
        }
        if connectionManager.isVpnActive {
            return "VPN"
        }
        return String(localized: "已联网")
    }

    private func desktopStatusPresentation(desktopState: String?) -> (text: String, color: Color) {
        switch desktopState {
        case "ok":
            return (String(localized: "已就绪"), OnyxTheme.success)
        case "down":
            return (String(localized: "未就绪（请确认桌面端已打开）"), OnyxTheme.warning)
        default:
            return (String(localized: "未知"), OnyxTheme.inkMuted)
        }
    }

    private func candidateRoutes(activeURL: URL?) -> [NetworkCandidateRowModel] {
        let activeKey = Self.normalizedKey(activeURL?.absoluteString)
        var seen = Set<String>()
        var items: [NetworkCandidateRowModel] = []

        func appendCandidate(idPrefix: String, title: String, raw: String?) {
            guard let rawTrimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !rawTrimmed.isEmpty,
                  let normalizedURL = AppSettings.normalize(raw: rawTrimmed) else {
                return
            }
            let normalizedStr = normalizedURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            guard let key = Self.normalizedKey(normalizedStr), seen.insert(key).inserted else {
                return
            }
            let desc = AppSettings.classifyRoute(
                url: normalizedURL,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
            items.append(
                NetworkCandidateRowModel(
                    id: "\(idPrefix):\(key)",
                    title: title,
                    urlString: normalizedStr,
                    hostDisplay: desc.hostDisplay,
                    isActive: activeKey != nil && activeKey == key,
                    isLanOnly: NetworkTransport.isLanOnlyHost(normalizedStr)
                )
            )
        }

        appendCandidate(idPrefix: "lan", title: String(localized: "局域网"), raw: settings.lanServerURL)
        appendCandidate(idPrefix: "custom", title: String(localized: "自定义"), raw: settings.customServerURL)
        let cloudRaw = settings.primaryCloudURL ?? settings.relayServerURL
        appendCandidate(idPrefix: "cloud", title: String(localized: "云端中继"), raw: cloudRaw)
        if let activeURL {
            appendCandidate(idPrefix: "active", title: String(localized: "当前网关"), raw: activeURL.absoluteString)
        } else if items.isEmpty {
            appendCandidate(idPrefix: "raw", title: String(localized: "默认网关"), raw: settings.rawServerURL)
        }
        return items
    }

    private func candidateStatusBadge(
        for item: NetworkCandidateRowModel,
        strictlyAvoidLan: Bool,
        activeIsReachableLan: Bool
    ) -> (text: String, color: Color) {
        if strictlyAvoidLan && item.isLanOnly {
            return (String(localized: "蜂窝已跳过"), OnyxTheme.inkMuted)
        }
        if let status = connectionManager.endpointStatus(for: item.urlString) {
            if status.isReachable {
                let ms = max(1, Int(status.latencyMs.rounded()))
                if item.isActive {
                    return ("\(ms) ms", OnyxTheme.success)
                }
                return (String(localized: "备用 · \(ms) ms"), OnyxTheme.inkMuted)
            }
            let detail: String
            if let err = status.errorMessage, err.hasPrefix("HTTP ") {
                detail = err
            } else {
                detail = String(localized: "不可达")
            }
            return (detail, item.isActive ? OnyxTheme.error : OnyxTheme.warning)
        }
        if connectionManager.isProbing {
            return (String(localized: "测速中..."), OnyxTheme.inkMuted)
        }
        if !item.isActive && activeIsReachableLan {
            return (String(localized: "待命"), OnyxTheme.inkMuted)
        }
        return (item.isActive ? String(localized: "待测速") : String(localized: "备用"), OnyxTheme.inkMuted)
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                if settings.isDemoMode {
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "当前连接"))
                        OnyxGroupedCard(padding: 14) {
                            HStack(spacing: 8) {
                                Circle().fill(OnyxTheme.success).frame(width: 8, height: 8)
                                Text("演示模式")
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                OnyxMonochromeBadge(String(localized: "本地模拟"), tone: .muted)
                            }
                        }
                        Text("当前为演示模式，所有会话与心跳状态均为本地模拟，未连接真实电脑网关。")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.horizontal, 4)
                            .padding(.top, 6)
                    }
                } else if !settings.isPaired {
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "当前连接"))
                        OnyxGroupedCard(padding: 14) {
                            HStack(spacing: 8) {
                                Circle().fill(OnyxTheme.inkMuted).frame(width: 8, height: 8)
                                Text("未配对")
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                        }
                        Text("请先完成与电脑端网关的扫码或手动配对。")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.horizontal, 4)
                            .padding(.top, 6)
                    }
                } else {
                    let activeURL = settings.serverURL
                    let route = activeURL.map {
                        AppSettings.classifyRoute(
                            url: $0,
                            lanURL: settings.lanServerURL,
                            customURL: settings.customServerURL
                        )
                    }
                    let activeStatus = connectionManager.endpointStatus(for: activeURL?.absoluteString)
                    let strictlyAvoidLanNow = connectionManager.strictlyAvoidLan
                    let activeIsReachableLan = (route?.kind == .lan) && (activeStatus?.isReachable == true)
                    let linkState: LinkHealthState = {
                        if let monitor = linkMonitor {
                            return monitor.linkState(at: nowDate)
                        }
                        if let st = activeStatus {
                            return st.isReachable ? .connected : .disconnected
                        }
                        return .unknown
                    }()
                    let desktop = desktopStatusPresentation(desktopState: linkMonitor?.desktopState)

                    // 当前连接
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "当前连接"))
                        OnyxGroupedCard {
                            HStack(spacing: 8) {
                                Circle().fill(linkState.dotColor).frame(width: 9, height: 9)
                                Text(linkState.title)
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                if isReconnecting || connectionManager.isProbing {
                                    ProgressView().controlSize(.small)
                                }
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 13)

                            if let route {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                diagRow(title: String(localized: "当前链路"), value: route.shortLabel)
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                diagRow(title: String(localized: "目标地址"), value: route.hostDisplay, isMono: true)
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                diagRow(title: String(localized: "传输安全"), value: route.securityLabel, valueColor: route.isE2EEActive ? OnyxTheme.success : OnyxTheme.inkMuted)
                            }

                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            diagRow(title: String(localized: "本机网络"), value: deviceNetworkText, valueColor: connectionManager.isConnectedToNetwork ? OnyxTheme.inkMuted : OnyxTheme.error)

                            if let monitor = linkMonitor {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                diagRow(title: String(localized: "最近心跳"), value: beatAgeText(monitor.lastBeatAt, now: nowDate))
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                diagRow(title: String(localized: "电脑端状态"), value: desktop.text, valueColor: desktop.color)
                            }

                            if let st = activeStatus, st.isReachable, st.latencyMs > 0 {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                diagRow(title: String(localized: "探活延迟"), value: "\(max(1, Int(st.latencyMs.rounded()))) ms")
                            }

                            OnyxHairlineDivider()

                            Button {
                                triggerReconnectAndProbe()
                            } label: {
                                HStack(spacing: 6) {
                                    if isReconnecting {
                                        ProgressView().controlSize(.small)
                                        Text("测速重连中...")
                                    } else {
                                        Image(systemName: "arrow.clockwise")
                                            .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                        Text("重新测速并重连")
                                    }
                                }
                            }
                            .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true))
                            .disabled(isReconnecting)
                            .padding(12)
                        }
                        Text("每 5 秒同步一次网关心跳；切换 Wi-Fi 与蜂窝网络时会自动重新选举最优链路。")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.horizontal, 4)
                            .padding(.top, 6)
                    }

                    // 候选路由
                    let candidates = candidateRoutes(activeURL: activeURL)
                    if !candidates.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "候选路由"))
                            OnyxGroupedCard {
                                ForEach(Array(candidates.enumerated()), id: \.element.id) { idx, item in
                                    let badge = candidateStatusBadge(
                                        for: item,
                                        strictlyAvoidLan: strictlyAvoidLanNow,
                                        activeIsReachableLan: activeIsReachableLan
                                    )
                                    HStack(alignment: .center, spacing: 10) {
                                        VStack(alignment: .leading, spacing: 3) {
                                            HStack(spacing: 6) {
                                                Text(item.title)
                                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                                    .foregroundColor(OnyxTheme.inkPrimary)
                                                if item.isActive {
                                                    OnyxMonochromeBadge(String(localized: "当前生效"), tone: .inverted)
                                                }
                                            }
                                            Text(item.hostDisplay)
                                                .font(OnyxFont.mono(OnyxFont.sm))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                                .lineLimit(1)
                                                .truncationMode(.middle)
                                        }
                                        Spacer(minLength: 8)
                                        Text(badge.text)
                                            .font(OnyxFont.sans(OnyxFont.compact, weight: item.isActive ? .semibold : .regular))
                                            .monospacedDigit()
                                            .foregroundColor(badge.color)
                                            .lineLimit(1)
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 12)

                                    if idx < candidates.count - 1 {
                                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                    }
                                }
                            }
                            Text("优先级顺序：局域网（Wi-Fi / VPN）→ 自定义 → 云端中继。命中局域网时会跳过公网测速以节省耗时。")
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .padding(.horizontal, 4)
                                .padding(.top, 6)
                        }
                    }

                    // 四步链路自检
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "四步链路自检"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(spacing: 12) {
                                Button {
                                    runFullDiagnostic()
                                } label: {
                                    HStack(spacing: 6) {
                                        if isRunningDiagnostic {
                                            ProgressView()
                                                .tint(OnyxTheme.actionFg)
                                                .controlSize(.small)
                                            Text("检测中...")
                                        } else {
                                            Image(systemName: "stethoscope")
                                                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                            Text(diagnosticHops.isEmpty ? String(localized: "开始链路自检") : String(localized: "重新自检"))
                                        }
                                    }
                                }
                                .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                                .disabled(isRunningDiagnostic)

                                if !diagnosticHops.isEmpty || isRunningDiagnostic {
                                    DiagnosticProbeCard(hops: diagnosticHops, isProbing: isRunningDiagnostic)
                                }

                                if !diagnosticHops.isEmpty && !isRunningDiagnostic {
                                    Button {
                                        copyDiagnosticReport(route: route)
                                    } label: {
                                        HStack(spacing: 6) {
                                            if isCopyingDiagnostic {
                                                ProgressView().controlSize(.small)
                                            } else {
                                                Image(systemName: copiedDiagnostic ? "checkmark" : "doc.on.doc")
                                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                            }
                                            Text(copiedDiagnostic ? String(localized: "已复制诊断报告") : String(localized: "复制诊断报告"))
                                        }
                                    }
                                    .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: true, foreground: copiedDiagnostic ? OnyxTheme.success : OnyxTheme.inkPrimary))
                                    .disabled(isCopyingDiagnostic)
                                }
                            }
                        }
                        Text("依次检测本机网络、网关连通性、加密凭证与电脑端 Antigravity 上游服务状态。")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.horizontal, 4)
                            .padding(.top, 6)
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .navigationTitle("网络连接与诊断")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            DiagnosticLogStore.shared.setCurrentScreen("NetworkDiagnostics")
        }
        .task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                guard !Task.isCancelled else { break }
                nowDate = Date()
            }
        }
        .task {
            guard settings.isPaired, !settings.isDemoMode else { return }
            let stale = connectionManager.lastProbeDate.map { Date().timeIntervalSince($0) > 15 } ?? true
            if stale {
                _ = await connectionManager.probeEndpoints()
            }
        }
    }

    private func diagRow(title: String, value: String, isMono: Bool = false, valueColor: Color = OnyxTheme.inkMuted) -> some View {
        HStack(spacing: 8) {
            Text(title)
                .font(OnyxFont.sans(OnyxFont.base))
                .foregroundColor(OnyxTheme.inkPrimary)
                .layoutPriority(1)
            Spacer(minLength: 8)
            Text(value)
                .font(isMono ? OnyxFont.mono(OnyxFont.sm) : OnyxFont.sans(OnyxFont.compact))
                .monospacedDigit()
                .foregroundColor(valueColor)
                .lineLimit(1)
                .truncationMode(.middle)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
    }

    private func triggerReconnectAndProbe() {
        guard !isReconnecting else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isReconnecting = true
        Task {
            _ = await connectionManager.probeEndpoints(forceLanProbe: true)
            linkMonitor?.reconnect()
            isReconnecting = false
        }
    }

    private func runFullDiagnostic() {
        guard !isRunningDiagnostic else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isRunningDiagnostic = true
        Task {
            diagnosticHops = await LinkDiagnosticRunner.runFullProbe()
            isRunningDiagnostic = false
        }
    }

    private func copyDiagnosticReport(route: GatewayRouteDescriptor?) {
        guard !isCopyingDiagnostic else { return }
        let routeSummary = route.map { "\($0.shortLabel) (\($0.hostDisplay)) · \($0.securityLabel)" } ?? ""
        isCopyingDiagnostic = true
        Task { @MainActor in
            _ = await DiagnosticLogStore.shared.copyFieldLogsToClipboard(
                routeSummaryOverride: routeSummary,
                probeHops: diagnosticHops
            )
            isCopyingDiagnostic = false
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            copiedDiagnostic = true
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            copiedDiagnostic = false
        }
    }
}

// MARK: - 提醒内容二级页

private struct NotificationAlertsSettingsView: View {
    @State private var pushManager = PushNotificationManager.shared
    @State private var settings = AppSettings.shared

    private var stallThresholdMinutes: Int {
        let m = pushManager.alertPreferences.stallMinutes
        return m > 0 ? m : 8
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "任务与会话提醒"))
                    OnyxGroupedCard {
                        alertToggleRow(
                            title: String(localized: "任务完成与失败"),
                            subtitle: String(localized: "任务执行完毕或异常终止时提醒"),
                            key: "task_completion",
                            isOn: pushManager.alertPreferences.taskCompletion
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        alertToggleRow(
                            title: String(localized: "长任务疑似卡死"),
                            subtitle: String(localized: "连续 \(stallThresholdMinutes) 分钟无新输出或步骤推进时提醒"),
                            key: "task_stall",
                            isOn: pushManager.alertPreferences.taskStall
                        )
                        if pushManager.alertPreferences.isCacheMissLive {
                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            alertToggleRow(
                                title: String(localized: "缓存连续未命中"),
                                subtitle: String(localized: "长任务连续 3 步大上下文未命中缓存时提醒"),
                                key: "cache_miss",
                                isOn: pushManager.alertPreferences.cacheMiss
                            )
                        }
                    }
                    Text("审批请求与 Agent 提问在推送开启时始终提醒，确保离席不漏批。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }

                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "额度与配额提醒"))
                    OnyxGroupedCard {
                        alertToggleRow(
                            title: String(localized: "低额度预警"),
                            subtitle: String(localized: "任一额度池降至 20% 或 5% 以下时提醒"),
                            key: "quota_low",
                            isOn: pushManager.alertPreferences.quotaLow
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        alertToggleRow(
                            title: String(localized: "额度提前重置提醒"),
                            subtitle: String(localized: "检测到官方非周期提前回满额度时提醒"),
                            key: "quota_bonus_reset",
                            isOn: pushManager.alertPreferences.quotaBonusReset
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        alertToggleRow(
                            title: String(localized: "异常骤降与静默扣额"),
                            subtitle: String(localized: "短时骤降或无活跃会话却发生扣额时提醒"),
                            key: "quota_anomaly",
                            isOn: pushManager.alertPreferences.quotaAnomaly
                        )
                    }
                    Text(
                        pushManager.alertPreferencesSyncError
                            ?? (settings.isDemoMode
                                ? String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
                                : String(localized: "开关实时同步至本机网关并跨设备生效。"))
                    )
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .padding(.horizontal, 4)
                    .padding(.top, 6)
                }

                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "实时活动与灵动岛"))
                    OnyxGroupedCard(padding: 14) {
                        VStack(alignment: .leading, spacing: 10) {
                            HStack(spacing: 6) {
                                Text("标题与摘要显示")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                if settings.liveActivitySummaryVisibility == .always {
                                    OnyxMonochromeBadge(String(localized: "默认"), tone: .muted)
                                }
                            }

                            OnyxSegmentedControl(
                                selection: $settings.liveActivitySummaryVisibility,
                                options: LiveActivitySummaryVisibility.allCases.map {
                                    OnyxSegmentOption($0, title: $0.displayName)
                                }
                            )
                            .onChange(of: settings.liveActivitySummaryVisibility) { _, _ in
                                ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                            }
                        }
                    }
                    Text(settings.liveActivitySummaryVisibility.footerDescription)
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .tint(OnyxTheme.inkPrimary)
        .navigationTitle("提醒内容")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await pushManager.fetchAlertPreferences()
        }
    }

    private func alertToggleRow(title: String, subtitle: String, key: String, isOn: Bool) -> some View {
        OnyxSettingsRow(title: title, subtitle: subtitle) {
            Toggle("", isOn: Binding(
                get: { isOn },
                set: { newValue in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    Task {
                        await pushManager.updateAlertPreference(key: key, value: newValue)
                    }
                }
            ))
            .labelsHidden()
            .tint(OnyxTheme.inkPrimary)
        }
    }
}

private extension LiveActivitySummaryVisibility {
    var displayName: String {
        switch self {
        case .always:
            return String(localized: "全部显示")
        case .lockScreenHidden:
            return String(localized: "锁屏隐藏")
        case .never:
            return String(localized: "全部隐藏")
        }
    }

    var footerDescription: String {
        switch self {
        case .always:
            return String(localized: "锁屏实时活动与灵动岛均显示会话标题、命令与操作进度（默认）。仅在本机生效，切换后立即刷新。")
        case .lockScreenHidden:
            return String(localized: "锁屏卡片仅展示通用状态与步数并收起审批按钮，隐藏会话标题与详情；使用手机时长按顶部灵动岛仍可查看完整进展。仅在本机生效。")
        case .never:
            return String(localized: "锁屏实时活动与灵动岛均仅展示通用状态与步数，隐藏会话标题、命令与摘要，待审批操作需进入 App 确认。仅在本机生效。")
        }
    }
}

// MARK: - 通知提示音二级页

private struct NotificationSoundSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var pushManager = PushNotificationManager.shared

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "任务完成"))
                    OnyxGroupedCard {
                        ForEach(Array(NotificationSoundOption.completeOptions.enumerated()), id: \.element.id) { idx, option in
                            soundRow(
                                option: option,
                                isSelected: settings.notificationCompleteSound == option.id
                            ) {
                                selectCompleteSound(option.id)
                            }
                            if idx < NotificationSoundOption.completeOptions.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            }
                        }
                    }
                    Text("AI 完成全部步骤时播放。点击任意选项可立即试听并自动同步至网关。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }

                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "需要确认"))
                    OnyxGroupedCard {
                        ForEach(Array(NotificationSoundOption.actionOptions.enumerated()), id: \.element.id) { idx, option in
                            soundRow(
                                option: option,
                                isSelected: settings.notificationActionSound == option.id
                            ) {
                                selectActionSound(option.id)
                            }
                            if idx < NotificationSoundOption.actionOptions.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            }
                        }
                    }
                    Text("命令审批、文件权限或计划待确认时播放，建议使用辨识度较高的提醒音。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }

                if settings.notificationCompleteSound != "glass" || settings.notificationActionSound != "alarm" {
                    Button {
                        settings.notificationActionSound = "alarm"
                        selectCompleteSound("glass")
                    } label: {
                        Text("恢复默认提示音（叮叮 / 滴嘟）")
                    }
                    .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .navigationTitle("通知提示音")
        .navigationBarTitleDisplayMode(.inline)
    }

    @ViewBuilder
    private func soundRow(
        option: NotificationSoundOption,
        isSelected: Bool,
        onTap: @escaping () -> Void
    ) -> some View {
        Button(action: onTap) {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(option.displayName)
                        .font(OnyxFont.sans(OnyxFont.base, weight: isSelected ? .semibold : .regular))
                        .foregroundColor(OnyxTheme.inkPrimary)
                    Text(option.subtitle)
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                }

                Spacer()

                if option.id != "silence" {
                    Image(systemName: isSelected ? "speaker.wave.2.fill" : "speaker.wave.2")
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(isSelected ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted.opacity(0.6))
                }

                Image(systemName: "checkmark")
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .opacity(isSelected ? 1 : 0)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func selectCompleteSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationCompleteSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }

    private func selectActionSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationActionSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }
}

// MARK: - 界面显示二级页

private struct InterfaceDisplaySettingsView: View {
    @State private var settings = AppSettings.shared

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "对话界面"))
                    OnyxGroupedCard {
                        displayToggle(
                            title: String(localized: "工具执行详情"),
                            subtitle: String(localized: "展开检索与命令步骤；关闭后收起为单行摘要"),
                            isOn: $settings.showToolExecutionDetails
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        displayToggle(
                            title: String(localized: "底部任务辅助栏"),
                            subtitle: String(localized: "完整展示运行中的任务；关闭后单行折叠并保留终止按钮"),
                            isOn: $settings.showRunningTasksExpanded
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        displayToggle(
                            title: String(localized: "常驻上下文胶囊"),
                            subtitle: String(localized: "顶栏始终显示占用比例；关闭后仅在 ≥ 70% 或预警时显示"),
                            isOn: $settings.showAlwaysContextMeter
                        )
                    }
                }

                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "新建对话"))
                    OnyxGroupedCard {
                        displayToggle(
                            title: String(localized: "新建对话启动台"),
                            subtitle: String(localized: "展示快捷指令与常用模板；关闭后切回空白态并自动拉起键盘"),
                            isOn: $settings.newChatLaunchpadEnabled
                        )
                    }
                }

                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "额度显示"))
                    OnyxGroupedCard {
                        displayToggle(
                            title: String(localized: "配额条匀速刻度针"),
                            subtitle: String(localized: "在首页与配额条上显示时间均速基准刻度针"),
                            isOn: $settings.weeklyPaceCursorEnabled
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        displayToggle(
                            title: String(localized: "模型选择器余量"),
                            subtitle: String(localized: "展开模型选择器时，在各模型右侧显示剩余百分比（低于 20% 标红）"),
                            isOn: $settings.modelPickerQuotaEnabled
                        )
                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        OnyxSettingsRow(title: String(localized: "余量窗口")) {
                            OnyxSegmentedControl(
                                selection: $settings.modelPickerQuotaWeekly,
                                options: [
                                    OnyxSegmentOption(false, title: String(localized: "5h")),
                                    OnyxSegmentOption(true, title: String(localized: "每周"))
                                ],
                                height: 28
                            )
                            .frame(width: 140)
                        }
                        .disabled(!settings.modelPickerQuotaEnabled)
                        .opacity(settings.modelPickerQuotaEnabled ? 1.0 : 0.45)
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .tint(OnyxTheme.inkPrimary)
        .navigationTitle("界面显示")
        .navigationBarTitleDisplayMode(.inline)
    }

    @ViewBuilder
    private func displayToggle(
        title: String,
        subtitle: String,
        isOn: Binding<Bool>
    ) -> some View {
        OnyxSettingsRow(title: title, subtitle: subtitle) {
            Toggle("", isOn: isOn)
                .labelsHidden()
                .tint(OnyxTheme.inkPrimary)
                .onChange(of: isOn.wrappedValue) { _, _ in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
        }
    }
}

// MARK: - 模型

extension SettingsSheet {
    fileprivate var favoriteModelFooter: String {
        if modelCatalog.isLoading && modelCatalog.catalog == nil { return String(localized: "正在读取可用模型...") }
        if modelCatalog.loadFailed && modelCatalog.catalog == nil {
            return String(localized: "暂时无法读取实时模型列表，已回退至内置列表；新会话默认使用首选模型，轻点输入栏模型名称可随时切换。")
        }
        return String(localized: "新会话默认使用首选模型，轻点输入栏模型名称可随时切换。")
    }

    private func providerSectionTitle(_ key: String) -> String {
        switch key {
        case "gemini": return "Gemini"
        case "claude": return "Claude"
        case "orchestrator": return "Orchestrator"
        default: return String(localized: "其他模型")
        }
    }

    /// 列表来自网关实时取到的全部可用模型（离线回退到内置列表），按厂商分组并保留全部思考强度。
    @ViewBuilder
    fileprivate func favoriteModelPicker(
        icon: String,
        title: String,
        subtitle: String? = nil,
        selection: Binding<String>,
        onSelect: ((String) -> Void)? = nil
    ) -> some View {
        let all = modelCatalog.allOptions
        let groups: [(key: String, items: [ModelOption])] = ["gemini", "claude", "orchestrator", "other"].compactMap { key in
            let items = all.filter { opt in
                let kind = ModelDefaultsLogic.providerKind(forID: opt.id).rawValue
                let resolved = (kind == "orchestrator" || opt.provider.isEmpty) ? kind : opt.provider.lowercased()
                if key == "other" {
                    return !["gemini", "claude", "orchestrator"].contains(resolved)
                }
                return resolved == key
            }
            return items.isEmpty ? nil : (key, items)
        }
        let selectedDisplayLabel: String = {
            if let opt = all.first(where: { $0.id == selection.wrappedValue }) {
                return ModelDefaultsLogic.formatPickerLabel(name: opt.name, tag: opt.tag)
            }
            return modelCatalog.resolvedDisplayName(forID: selection.wrappedValue)
        }()

        OnyxSettingsRow(icon: icon, title: title, subtitle: subtitle) {
            Menu {
                if !all.contains(where: { $0.id == selection.wrappedValue }) {
                    Button {
                        if let onSelect {
                            onSelect(selection.wrappedValue)
                        } else {
                            selection.wrappedValue = selection.wrappedValue
                        }
                    } label: {
                        Label(modelCatalog.resolvedDisplayName(forID: selection.wrappedValue), systemImage: "checkmark")
                    }
                }
                ForEach(groups, id: \.key) { group in
                    Section(providerSectionTitle(group.key)) {
                        ForEach(group.items) { option in
                            let label = ModelDefaultsLogic.formatPickerLabel(name: option.name, tag: option.tag)
                            Button {
                                if let onSelect {
                                    onSelect(option.id)
                                } else {
                                    selection.wrappedValue = option.id
                                }
                            } label: {
                                if selection.wrappedValue == option.id {
                                    Label(label, systemImage: "checkmark")
                                } else {
                                    Text(label)
                                }
                            }
                        }
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Text(selectedDisplayLabel)
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.82)
                    Image(systemName: "chevron.down")
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .padding(.horizontal, 11)
                .padding(.vertical, 6)
                .background(
                    RoundedRectangle(cornerRadius: uiPrefs.radii.sheetIconRadius, style: .continuous)
                        .fill(OnyxTheme.frame)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: uiPrefs.radii.sheetIconRadius, style: .continuous)
                        .stroke(OnyxTheme.border, lineWidth: 0.8)
                )
            }
            .disabled(all.isEmpty)
        }
    }
}

// MARK: - 隐私政策与开源许可

private struct PrivacyPolicySheet: View {
    @Environment(\.dismiss) private var dismiss
    let onOpenWeb: (URL) -> Void

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "隐私政策"),
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    policyCard(
                        title: String(localized: "数据收集与连接方式"),
                        body: String(localized: "AnGe-Gravity 不包含任何第三方广告 SDK、行为追踪或开发者云端遥测服务。所有会话消息、项目文件与终端输出仅在您的 iOS 设备与您手动配对的自托管网关之间直接传输。")
                    )
                    policyCard(
                        title: String(localized: "本地存储"),
                        body: String(localized: "设备仅在本地保存网关主机地址、TLS 选项、配对鉴权凭证以及会话/UI 偏好缓存。您可以随时在设置中清空缓存或解除配对。")
                    )
                    policyCard(
                        title: String(localized: "系统权限用途"),
                        body: String(localized: "相机仅用于扫描配对二维码；本地网络仅用于发现与连接局域网/VPN 网关；麦克风与语音识别仅用于语音输入；相册仅用于选取附件或保存图片。")
                    )
                    policyCard(
                        title: String(localized: "演示模式"),
                        body: String(localized: "开启演示模式时，所有示例工程与会话均在设备本地离线生成，不会发起网络请求。")
                    )

                    Button {
                        if let url = URL(string: "https://github.com/liandu2024/AnGe-Antigravity/blob/main/PRIVACY.md") {
                            onOpenWeb(url)
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Text("在浏览器中查看完整英文/中文隐私政策")
                            Image(systemName: "arrow.up.right.square")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                        }
                    }
                    .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 28)
            }
        }
        .onyxSheetSurface()
    }

    private func policyCard(title: String, body: String) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(title)
            OnyxGroupedCard(padding: 14) {
                Text(body)
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

private struct OpenSourceLicensesSheet: View {
    @Environment(\.dismiss) private var dismiss
    private let items: [(name: String, license: String, summary: String)] = [
        ("AnGe-Gravity", "MIT License", "Copyright (c) 2026 AnGe-Gravity Contributors"),
        ("ZLPhotoBrowser", "MIT License", "Lightweight iOS photo picker framework used for attachment selection."),
        ("Mermaid", "MIT License", "Diagram and flowchart rendering engine bundled for offline preview."),
        ("highlight.js", "BSD-3-Clause License", "Syntax highlighting library used in code and file preview."),
        ("Bark Sounds", "MIT License", "Notification alert sound effects by Finb/Bark.")
    ]

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "开源许可"),
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                OnyxGroupedCard {
                    ForEach(Array(items.enumerated()), id: \.element.name) { idx, item in
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 8) {
                                Text(item.name)
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                OnyxMonochromeBadge(item.license, tone: .muted)
                            }
                            Text(item.summary)
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 13)

                        if idx < items.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 28)
            }
        }
        .onyxSheetSurface()
    }
}

private struct AgentPermissionSettingsView: View {
    @Bindable var settings = AppSettings.shared
    @Binding var confirmedPermissionPreset: String
    @State private var showTurboConfirm = false
    let onApplyPreset: (String) -> Void

    private struct PresetOption: Identifiable {
        let id: String
        let title: String
        let subtitle: String
        let icon: String
        let tint: Color
    }

    private var presetOptions: [PresetOption] {
        [
            PresetOption(
                id: "strict",
                title: String(localized: "严格审批"),
                subtitle: String(localized: "命令与文件修改前均需确认"),
                icon: "lock.shield",
                tint: OnyxTheme.inkSecondary
            ),
            PresetOption(
                id: "default",
                title: String(localized: "默认沙箱"),
                subtitle: String(localized: "安全命令自动执行，其余需确认"),
                icon: "shield.lefthalf.filled",
                tint: OnyxTheme.inkPrimary
            ),
            PresetOption(
                id: "auto",
                title: String(localized: "智能自动 (沙箱)"),
                subtitle: String(localized: "在终端沙箱保护下自动推进"),
                icon: "sparkles",
                tint: OnyxTheme.primary
            ),
            PresetOption(
                id: "turbo",
                title: String(localized: "全自动 (无沙箱)"),
                subtitle: String(localized: "关闭终端沙箱并自动放行命令与跨区写入"),
                icon: "bolt.shield",
                tint: OnyxTheme.warning
            )
        ]
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "全局默认权限"))
                    OnyxGroupedCard {
                        ForEach(Array(presetOptions.enumerated()), id: \.element.id) { idx, opt in
                            let isSelected = confirmedPermissionPreset == opt.id
                            Button {
                                guard !isSelected else { return }
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if opt.id == "turbo" {
                                    showTurboConfirm = true
                                } else {
                                    onApplyPreset(opt.id)
                                }
                            } label: {
                                HStack(spacing: 12) {
                                    Image(systemName: opt.icon)
                                        .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                                        .foregroundColor(opt.tint)
                                        .frame(width: 24)
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(opt.title)
                                            .font(OnyxFont.sans(OnyxFont.base, weight: isSelected ? .semibold : .regular))
                                            .foregroundColor(opt.id == "turbo" && isSelected ? OnyxTheme.warning : OnyxTheme.inkPrimary)
                                        Text(opt.subtitle)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                    Spacer()
                                    if isSelected {
                                        Image(systemName: "checkmark")
                                            .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                            .foregroundColor(opt.id == "turbo" ? OnyxTheme.warning : OnyxTheme.inkPrimary)
                                    }
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 13)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)

                            if idx < presetOptions.count - 1 {
                                OnyxHairlineDivider(leadingInset: 50)
                            }
                        }
                    }
                    Text("同步作用于电脑端所有未单独覆盖权限的会话。进入单个对话后，轻点输入栏权限护盾可按需单独调整该对话权限。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }

                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "会话内快捷入口"))
                    OnyxGroupedCard {
                        OnyxSettingsRow(icon: "shield", title: String(localized: "输入栏显示单会话权限胶囊")) {
                            Toggle("", isOn: $settings.showInputBarPermissionChip)
                                .labelsHidden()
                                .tint(OnyxTheme.inkPrimary)
                                .onChange(of: settings.showInputBarPermissionChip) { _, _ in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                }
                        }
                    }
                    Text("开启后在聊天底边栏显示当前对话权限护盾，轻点即可切换四种权限；关闭时保持底边栏简洁。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .navigationTitle("Agent 权限模式")
        .navigationBarTitleDisplayMode(.inline)
        .alert("开启全自动 (无沙箱)？", isPresented: $showTurboConfirm) {
            Button("取消", role: .cancel) {}
            Button("确认开启", role: .destructive) {
                onApplyPreset("turbo")
            }
        } message: {
            Text("开启后 Agent 将关闭终端沙箱并自动执行命令与工作区外写入（同步作用于桌面端全部会话）。日常离席推荐改用「智能自动 (沙箱)」。")
        }
    }
}
