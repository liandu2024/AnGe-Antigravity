import SwiftUI
import UIKit

struct AIAssistSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared

    private var devLang: DeviceTitleTargetLanguage { manager.deviceLanguage }

    private var translationSectionHeader: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "智能翻译"
        case .traditionalChinese:
            return "智慧翻譯"
        case .japanese:
            return "スマート翻訳"
        default:
            return "Smart Translation"
        }
    }

    private var titleToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "会话标题翻译"
        case .traditionalChinese:
            return "對話標題翻譯"
        case .japanese:
            return "会話タイトルの翻訳"
        default:
            return "Conversation Title Translation"
        }
    }

    private var titleToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "新会话生成英文标题后自动翻译为简体中文并覆盖"
        case .traditionalChinese:
            return "新對話產生英文標題後自動翻譯為繁體中文並覆寫"
        case .japanese:
            return "新しい会話の英語タイトルを日本語に自動翻訳して上書き"
        default:
            return "Auto-translate new English titles into \(devLang.englishDisplayName)"
        }
    }

    private var chapterToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "导轨标题翻译"
        case .traditionalChinese:
            return "大綱標題翻譯"
        case .japanese:
            return "アウトライン見出しの翻訳"
        default:
            return "Outline Chapter Translation"
        }
    }

    private var chapterToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "打开对话大纲时将英文章节标题翻译为简体中文"
        case .traditionalChinese:
            return "開啟對話大綱時將英文章節標題翻譯為繁體中文"
        case .japanese:
            return "会話アウトラインを開いた時に英語の見出しを日本語に翻訳"
        default:
            return "Translate English chapter titles into \(devLang.englishDisplayName) when opening the outline"
        }
    }

    private var liveStatusToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "实时状态翻译"
        case .traditionalChinese:
            return "即時狀態翻譯"
        case .japanese:
            return "リアルタイム状況の翻訳"
        default:
            return "Live Status Translation"
        }
    }

    private var liveStatusToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "将执行中的英文状态摘要与步骤清单翻译为简体中文（含灵动岛）"
        case .traditionalChinese:
            return "將執行中的英文狀態摘要與步驟清單翻譯為繁體中文（含動態島）"
        case .japanese:
            return "実行中の英語ステータスとステップ一覧を日本語に翻訳（Dynamic Island 含む）"
        default:
            return "Translate live working status and step checklists into \(devLang.englishDisplayName) (incl. Live Activity)"
        }
    }

    private var stepDetailToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "执行步骤翻译"
        case .traditionalChinese:
            return "執行步驟翻譯"
        case .japanese:
            return "実行ステップの翻訳"
        default:
            return "Execution Step Translation"
        }
    }

    private var stepDetailToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "展开执行步骤与思考过程时将英文内容翻译为简体中文"
        case .traditionalChinese:
            return "展開執行步驟與思考過程時將英文內容翻譯為繁體中文"
        case .japanese:
            return "実行ステップや思考プロセスを展開した時に英語内容を日本語に翻訳"
        default:
            return "Translate English details into \(devLang.englishDisplayName) when expanding steps and thoughts"
        }
    }

    private var translationSectionFooter: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "会话标题翻译仅覆盖开启后的新会话，不改动已有会话；其余翻译仅在客户端与灵动岛展示译文，不修改桌面端原始记录。"
        case .traditionalChinese:
            return "對話標題翻譯僅覆寫開啟後的新對話，不改動既有對話；其餘翻譯僅在用戶端與動態島顯示譯文，不修改電腦端原始記錄。"
        case .japanese:
            return "会話タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。その他の翻訳は表示のみで、元の記録は保持されます。"
        default:
            return "Title translation overwrites new conversations going forward without modifying existing ones. Other translations are display-only."
        }
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                // MARK: - 1. 智能翻译
                if manager.shouldShowSmartTranslation {
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(translationSectionHeader)
                        OnyxGroupedCard {
                            aiToggleRow(title: titleToggleLabel, subtitle: titleToggleSubtitle, isOn: Binding(
                                get: { manager.prefs.titleTranslateEnabled },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await manager.setTitleTranslateEnabled(newVal) }
                                }
                            ))
                            .disabled(settings.isDemoMode || !manager.isAvailable)
                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            aiToggleRow(title: chapterToggleLabel, subtitle: chapterToggleSubtitle, isOn: Binding(
                                get: { manager.prefs.chapterTitleTranslateEnabled },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await manager.setChapterTitleTranslateEnabled(newVal) }
                                }
                            ))
                            .disabled(settings.isDemoMode || !manager.isAvailable)
                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            aiToggleRow(title: liveStatusToggleLabel, subtitle: liveStatusToggleSubtitle, isOn: Binding(
                                get: { manager.prefs.liveStatusTranslateEnabled },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await manager.setLiveStatusTranslateEnabled(newVal) }
                                }
                            ))
                            .disabled(settings.isDemoMode || !manager.isAvailable)
                            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                            aiToggleRow(title: stepDetailToggleLabel, subtitle: stepDetailToggleSubtitle, isOn: Binding(
                                get: { manager.prefs.stepDetailTranslateEnabled },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await manager.setStepDetailTranslateEnabled(newVal) }
                                }
                            ))
                            .disabled(settings.isDemoMode || !manager.isAvailable)
                        }
                        Text(translationSectionFooter)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.horizontal, 4)
                            .padding(.top, 6)
                    }
                }

                // MARK: - 2. 下一步提示词建议
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "提示词建议"))
                    OnyxGroupedCard {
                        aiToggleRow(
                            title: String(localized: "下一步提示词建议"),
                            subtitle: String(localized: "每轮回复完成后轻量预测 1 条建议胶囊"),
                            isOn: Binding(
                                get: { manager.prefs.nextPromptEnabled },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await manager.setNextPromptEnabled(newVal) }
                                }
                            )
                        )
                        .disabled(settings.isDemoMode || !manager.isAvailable)
                    }
                    Text("存在审批卡片、Proceed/Continue 按钮或输入框已有草稿时自动隐藏，避免打扰。")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }

                // MARK: - 3. 压缩后上下文回灌
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "长会话防失忆"))
                    OnyxGroupedCard {
                        aiToggleRow(
                            title: String(localized: "压缩后自动回灌上下文"),
                            subtitle: String(localized: "长对话触发 /compact 后自动恢复工作脉络与关键文件"),
                            isOn: Binding(
                                get: { manager.prefs.postCompactRehydrateEnabled },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await manager.setPostCompactRehydrateEnabled(newVal) }
                                }
                            )
                        )
                        .disabled(settings.isDemoMode)
                    }
                    Text(
                        manager.rehydrateHookInstalled
                            ? String(localized: "已通过本机 PreInvocation Hook 注册。对话发生压缩后，自动回灌用户目标、近期摘要与活跃工作区文件，并自动脱敏凭据。")
                            : String(localized: "开启后由网关向本机 ~/.gemini/config/hooks.json 注册轻量级 PreInvocation Hook，零额外依赖、仅在压缩后触发。")
                    )
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .padding(.horizontal, 4)
                    .padding(.top, 6)
                }

                // MARK: - 4. 推理通道
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "推理通道"))
                    OnyxGroupedCard {
                        NavigationLink {
                            AIAssistEngineSettingsView()
                        } label: {
                            OnyxSettingsRow(
                                icon: "cpu",
                                title: String(localized: "推理引擎与 API 来源"),
                                showChevron: true
                            ) {
                                Text(manager.engineSummaryLabel)
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: manager.usingCustomEngine ? .semibold : .regular))
                                    .foregroundColor(manager.usingCustomEngine ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted)
                                    .lineLimit(1)
                            }
                        }
                        .buttonStyle(.plain)
                    }
                    Text(mainEngineFooterText)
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
        .navigationTitle("智能辅助")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await manager.fetchStatus()
        }
    }

    private func aiToggleRow(title: String, subtitle: String, isOn: Binding<Bool>) -> some View {
        OnyxSettingsRow(title: title, subtitle: subtitle) {
            Toggle("", isOn: isOn)
                .labelsHidden()
                .tint(OnyxTheme.inkPrimary)
        }
    }

    private var mainEngineFooterText: String {
        if let err = manager.syncError {
            return err
        }
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        if !manager.isAvailable && manager.prefs.resolvedEngineMode == .builtin {
            return String(localized: "当前 Antigravity 版本不支持原生 GetModelResponse 接口，您可点进上方配置自有 API Key 继续使用全部智能辅助能力。")
        }
        return String(localized: "默认使用 Antigravity 内置通道，按需在二级页配置自有 API Key。")
    }
}

// MARK: - 二级子页：推理通道与自有 API Key 配置

struct AIAssistEngineSettingsView: View {
    @Environment(\.onyxRadii) private var radii
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared

    @State private var selectedEngineMode: AIAssistEngineMode = .builtin
    @State private var draftApiKey: String = ""
    @State private var draftBaseURL: String = ""
    @State private var draftModel: String = ""
    @State private var revealApiKey: Bool = false
    @State private var hasSyncedDraftFromServer: Bool = false
    @State private var showRemoteModelSheet: Bool = false

    private var activeProviderSpec: AIAssistProviderSpec? {
        manager.providerSpec(for: selectedEngineMode)
    }

    private var gatewayEndpointPresets: [AIAssistEndpointPreset] {
        activeProviderSpec?.endpointPresets ?? []
    }

    private var modelQuickPresets: [String] {
        activeProviderSpec?.recommendedModels ?? []
    }

    private var currentSlotKey: String {
        manager.originSlotKey(mode: selectedEngineMode, baseURL: draftBaseURL)
    }

    private var currentSlotSavedMaskedKey: String? {
        manager.savedMaskedKey(for: selectedEngineMode, baseURL: draftBaseURL)
    }

    private var hasCachedRemoteModelsForCurrentSlot: Bool {
        !manager.remoteModels.isEmpty && manager.remoteModelsSlotKey == currentSlotKey
    }

    private func localizedProviderTitle(for spec: AIAssistProviderSpec) -> String {
        switch spec.id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "builtin":
            return AIAssistEngineMode.builtin.displayTitle
        case "gemini", "google":
            return AIAssistEngineMode.gemini.displayTitle
        case "openai", "openai-compatible", "compatible":
            return AIAssistEngineMode.openai.displayTitle
        case "anthropic", "claude":
            return AIAssistEngineMode.anthropic.displayTitle
        default:
            return spec.name
        }
    }

    private var selectedProviderTitle: String {
        if let spec = activeProviderSpec {
            return localizedProviderTitle(for: spec)
        }
        return selectedEngineMode.displayTitle
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "引擎来源"))
                    OnyxGroupedCard {
                        OnyxSettingsRow(title: String(localized: "服务商")) {
                            Menu {
                                ForEach(manager.availableProviders) { spec in
                                    let mode = AIAssistEngineMode.from(spec.id)
                                    let title = localizedProviderTitle(for: spec)
                                    Button {
                                        selectedEngineMode = mode
                                    } label: {
                                        if selectedEngineMode == mode {
                                            Label(title, systemImage: "checkmark")
                                        } else {
                                            Text(title)
                                        }
                                    }
                                }
                            } label: {
                                OnyxDropdownTrigger(text: selectedProviderTitle)
                            }
                            .disabled(settings.isDemoMode)
                        }
                        .onChange(of: selectedEngineMode) { oldMode, newMode in
                            guard hasSyncedDraftFromServer, oldMode != newMode else { return }
                            manager.clearTestFeedback()
                            manager.clearRemoteModels()
                            draftApiKey = ""
                            if newMode == .builtin {
                                return
                            }
                            let newSpec = manager.providerSpec(for: newMode)
                            if manager.prefs.resolvedEngineMode == newMode {
                                draftBaseURL = manager.prefs.customBaseUrl ?? (newSpec?.defaultBaseUrl ?? newMode.defaultBaseURLPlaceholder)
                                draftModel = manager.prefs.customModel ?? (newSpec?.defaultModel ?? newMode.defaultModelPlaceholder)
                            } else {
                                draftBaseURL = newSpec?.defaultBaseUrl ?? newMode.defaultBaseURLPlaceholder
                                draftModel = newSpec?.defaultModel ?? newMode.defaultModelPlaceholder
                            }
                        }

                        OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)

                        OnyxSettingsRow(title: String(localized: "当前生效模型"), value: manager.modelName)

                        if selectedEngineMode == .builtin && manager.prefs.resolvedEngineMode != .builtin {
                            OnyxHairlineDivider()
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task {
                                    await manager.updateCustomEngine(
                                        mode: .builtin,
                                        baseURL: "",
                                        model: "",
                                        newApiKey: nil,
                                        testConnection: false
                                    )
                                }
                            } label: {
                                Text(String(localized: "切换回内置通道"))
                            }
                            .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: true))
                            .disabled(settings.isDemoMode)
                            .padding(12)
                        }
                    }
                    Text(engineFooterText)
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.horizontal, 4)
                        .padding(.top, 6)
                }

                if selectedEngineMode != .builtin {
                    if !gatewayEndpointPresets.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "网关下发的服务商预设"))
                            OnyxGroupedCard(padding: 12) {
                                ScrollView(.horizontal, showsIndicators: false) {
                                    HStack(spacing: 8) {
                                        ForEach(gatewayEndpointPresets) { preset in
                                            let isSelected = draftBaseURL.trimmingCharacters(in: .whitespacesAndNewlines) == preset.baseUrl
                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                draftBaseURL = preset.baseUrl
                                                draftModel = preset.defaultModel
                                                draftApiKey = ""
                                                manager.clearTestFeedback()
                                                manager.clearRemoteModels()
                                            } label: {
                                                Text(preset.label)
                                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                                    .foregroundColor(isSelected ? OnyxTheme.actionFg : OnyxTheme.inkPrimary)
                                                    .padding(.horizontal, 11)
                                                    .padding(.vertical, 6)
                                                    .background(radii.fieldShape.fill(isSelected ? OnyxTheme.actionBg : OnyxTheme.frame))
                                                    .overlay(radii.fieldShape.stroke(isSelected ? Color.clear : OnyxTheme.outlineBorder, lineWidth: 0.75))
                                            }
                                            .buttonStyle(.plain)
                                        }
                                    }
                                }
                            }
                        }
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "凭据与接口"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 14) {
                                VStack(alignment: .leading, spacing: 6) {
                                    HStack(spacing: 6) {
                                        Text(verbatim: "API Key")
                                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .fixedSize()
                                        Spacer(minLength: 6)
                                        if let masked = currentSlotSavedMaskedKey, draftApiKey.isEmpty {
                                            HStack(spacing: 6) {
                                                Text(String(localized: "已保存 \(masked)"))
                                                    .font(OnyxFont.mono(OnyxFont.xs, weight: .medium))
                                                    .foregroundColor(OnyxTheme.success)
                                                    .lineLimit(1)
                                                    .truncationMode(.middle)
                                                Button(String(localized: "清除")) {
                                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                    Task {
                                                        await manager.updateCustomEngine(
                                                            mode: selectedEngineMode,
                                                            baseURL: draftBaseURL,
                                                            model: draftModel,
                                                            newApiKey: "",
                                                            testConnection: false
                                                        )
                                                    }
                                                }
                                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                                .foregroundColor(OnyxTheme.error)
                                                .fixedSize()
                                                .buttonStyle(.plain)
                                            }
                                        } else if draftApiKey.isEmpty {
                                            Text(String(localized: "本域未保存"))
                                                .font(OnyxFont.sans(OnyxFont.xs))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                        }
                                    }

                                    HStack(spacing: 8) {
                                        Group {
                                            if revealApiKey {
                                                TextField(apiKeyPlaceholder, text: $draftApiKey)
                                            } else {
                                                SecureField(apiKeyPlaceholder, text: $draftApiKey)
                                            }
                                        }
                                        .font(OnyxFont.mono(OnyxFont.compact))
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .onChange(of: draftApiKey) { _, _ in
                                            manager.clearTestFeedback()
                                        }

                                        if !draftApiKey.isEmpty {
                                            Button { draftApiKey = "" } label: {
                                                Image(systemName: "xmark.circle.fill")
                                                    .foregroundColor(OnyxTheme.inkMuted)
                                            }
                                            .buttonStyle(.plain)
                                        }

                                        Button { revealApiKey.toggle() } label: {
                                            Image(systemName: revealApiKey ? "eye.slash" : "eye")
                                                .font(OnyxFont.sans(OnyxFont.base))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                        }
                                        .buttonStyle(.plain)
                                    }
                                    .onyxInputField(verticalPadding: 8, horizontalPadding: 10)
                                }

                                VStack(alignment: .leading, spacing: 6) {
                                    Text(String(localized: "接口地址 Base URL（留空使用默认官方地址）"))
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                    TextField(activeProviderSpec?.defaultBaseUrl ?? selectedEngineMode.defaultBaseURLPlaceholder, text: $draftBaseURL)
                                        .font(OnyxFont.mono(OnyxFont.compact))
                                        .keyboardType(.URL)
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .onyxInputField(verticalPadding: 8, horizontalPadding: 10)
                                        .onChange(of: draftBaseURL) { _, _ in
                                            manager.clearTestFeedback()
                                            if manager.remoteModelsSlotKey != currentSlotKey {
                                                manager.clearRemoteModels()
                                            }
                                        }
                                }

                                VStack(alignment: .leading, spacing: 6) {
                                    HStack(spacing: 6) {
                                        Text(String(localized: "模型 ID"))
                                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .fixedSize()
                                        Spacer(minLength: 6)
                                        if activeProviderSpec?.supportsModelFetch ?? true {
                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                if hasCachedRemoteModelsForCurrentSlot {
                                                    showRemoteModelSheet = true
                                                } else {
                                                    Task {
                                                        let ok = await manager.fetchRemoteModels(
                                                            mode: selectedEngineMode,
                                                            baseURL: draftBaseURL,
                                                            apiKeyInput: draftApiKey
                                                        )
                                                        if ok { showRemoteModelSheet = true }
                                                    }
                                                }
                                            } label: {
                                                HStack(spacing: 4) {
                                                    if manager.isFetchingRemoteModels {
                                                        ProgressView().controlSize(.mini).scaleEffect(0.75)
                                                    } else {
                                                        Image(systemName: "arrow.triangle.2.circlepath")
                                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                                    }
                                                    Text(
                                                        hasCachedRemoteModelsForCurrentSlot
                                                            ? String(localized: "选择模型 (\(manager.remoteModels.count))")
                                                            : String(localized: "拉取可用模型")
                                                    )
                                                    .lineLimit(1)
                                                }
                                            }
                                            .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                                            .disabled(settings.isDemoMode || manager.isFetchingRemoteModels)
                                        }
                                    }

                                    TextField(activeProviderSpec?.defaultModel ?? selectedEngineMode.defaultModelPlaceholder, text: $draftModel)
                                        .font(OnyxFont.mono(OnyxFont.compact))
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .onyxInputField(verticalPadding: 8, horizontalPadding: 10)
                                        .onChange(of: draftModel) { _, _ in
                                            manager.clearTestFeedback()
                                        }

                                    if let fetchErr = manager.remoteModelsError, !fetchErr.isEmpty {
                                        Text(fetchErr)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.warning)
                                            .fixedSize(horizontal: false, vertical: true)
                                    }

                                    if !modelQuickPresets.isEmpty {
                                        ScrollView(.horizontal, showsIndicators: false) {
                                            HStack(spacing: 6) {
                                                ForEach(modelQuickPresets, id: \.self) { m in
                                                    let active = draftModel == m
                                                    Button {
                                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                        draftModel = m
                                                    } label: {
                                                        Text(m)
                                                            .font(OnyxFont.mono(OnyxFont.xs, weight: active ? .semibold : .regular))
                                                            .foregroundColor(active ? OnyxTheme.actionFg : OnyxTheme.inkSecondary)
                                                            .padding(.horizontal, 9)
                                                            .padding(.vertical, 4)
                                                            .background(radii.fieldShape.fill(active ? OnyxTheme.actionBg : OnyxTheme.frame))
                                                            .overlay(radii.fieldShape.stroke(active ? Color.clear : OnyxTheme.border, lineWidth: 0.7))
                                                    }
                                                    .buttonStyle(.plain)
                                                }
                                            }
                                        }
                                    }
                                }

                                HStack(spacing: 10) {
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        saveCustomConfig(testAfterSave: false)
                                    } label: {
                                        Text(String(localized: "仅保存"))
                                    }
                                    .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                                    .disabled(settings.isDemoMode || manager.isTestingConnection)

                                    Button {
                                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                        saveCustomConfig(testAfterSave: true)
                                    } label: {
                                        HStack(spacing: 5) {
                                            if manager.isTestingConnection {
                                                ProgressView().tint(OnyxTheme.actionFg).controlSize(.small)
                                            } else {
                                                Image(systemName: "bolt.horizontal")
                                            }
                                            Text(String(localized: "保存并测试"))
                                        }
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                                    .disabled(settings.isDemoMode || manager.isTestingConnection)
                                }

                                if let testOk = manager.lastTestSucceeded, let msg = manager.lastTestMessage {
                                    HStack(alignment: .top, spacing: 6) {
                                        Image(systemName: testOk ? "checkmark.circle" : "exclamationmark.triangle")
                                            .foregroundColor(testOk ? OnyxTheme.success : OnyxTheme.error)
                                            .font(OnyxFont.sans(OnyxFont.base))
                                        Text(msg)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(testOk ? OnyxTheme.success : OnyxTheme.error)
                                            .fixedSize(horizontal: false, vertical: true)
                                    }
                                }
                            }
                        }
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .tint(OnyxTheme.inkPrimary)
        .navigationTitle(String(localized: "推理通道"))
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $showRemoteModelSheet) {
            AIAssistRemoteModelPickerSheet(
                models: manager.remoteModels,
                selectedModelID: draftModel,
                isRefreshing: manager.isFetchingRemoteModels,
                onRefresh: {
                    Task {
                        _ = await manager.fetchRemoteModels(
                            mode: selectedEngineMode,
                            baseURL: draftBaseURL,
                            apiKeyInput: draftApiKey
                        )
                    }
                }
            ) { chosen in
                draftModel = chosen
                showRemoteModelSheet = false
            }
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
        .task {
            await manager.fetchStatus()
            syncDraftFieldsFromManager()
        }
        .onDisappear {
            manager.clearTestFeedback()
        }
    }

    private var apiKeyPlaceholder: String {
        if currentSlotSavedMaskedKey != nil {
            return String(localized: "已保存在本机网关，留空仅在同域名复用")
        }
        if let ph = activeProviderSpec?.keyPlaceholder, !ph.isEmpty {
            return ph
        }
        switch selectedEngineMode {
        case .gemini:
            return "AIzaSy..."
        case .openai:
            return "sk-..."
        case .anthropic:
            return "sk-ant-..."
        case .builtin:
            return ""
        }
    }

    private var engineFooterText: String {
        if let err = manager.syncError {
            return err
        }
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        if selectedEngineMode != .builtin {
            return String(localized: "API Key 仅以 0600 文件权限保存在您的电脑本机网关（~/.agy/ai_assist_prefs.json），按服务商与域名独立隔离、不回传明文，也不会在切换域名或厂商时复用。")
        }
        if !manager.isAvailable {
            return String(localized: "当前 Antigravity 版本不支持原生 GetModelResponse 接口，您可在上方切换为自有 API Key 继续使用全部智能辅助能力。")
        }
        return String(localized: "默认通过本机 Antigravity 原生接口无状态执行，微量共享当前账号 Gemini 额度；也可切换为自有 API Key 独立计费。")
    }

    private func syncDraftFieldsFromManager() {
        selectedEngineMode = manager.prefs.resolvedEngineMode
        let spec = manager.providerSpec(for: selectedEngineMode)
        draftBaseURL = manager.prefs.customBaseUrl ?? ""
        draftModel = manager.prefs.customModel ?? ""
        if selectedEngineMode != .builtin {
            if draftBaseURL.isEmpty {
                draftBaseURL = spec?.defaultBaseUrl ?? selectedEngineMode.defaultBaseURLPlaceholder
            }
            if draftModel.isEmpty {
                draftModel = spec?.defaultModel ?? selectedEngineMode.defaultModelPlaceholder
            }
        }
        hasSyncedDraftFromServer = true
    }

    private func saveCustomConfig(testAfterSave: Bool) {
        let trimmedNewKey = draftApiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let keyParam: String? = trimmedNewKey.isEmpty ? nil : trimmedNewKey
        Task {
            await manager.updateCustomEngine(
                mode: selectedEngineMode,
                baseURL: draftBaseURL,
                model: draftModel,
                newApiKey: keyParam,
                testConnection: testAfterSave
            )
            if manager.syncError == nil && !trimmedNewKey.isEmpty {
                draftApiKey = ""
            }
        }
    }
}

private struct AIAssistRemoteModelPickerSheet: View {
    @Environment(\.dismiss) private var dismiss
    let models: [AIAssistRemoteModelItem]
    let selectedModelID: String
    let isRefreshing: Bool
    let onRefresh: () -> Void
    let onSelect: (String) -> Void

    @State private var query: String = ""

    private var filtered: [AIAssistRemoteModelItem] {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return models }
        return models.filter {
            $0.id.lowercased().contains(q) || $0.displayName.lowercased().contains(q)
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "选择可用模型"),
                showBottomDivider: true,
                onDismiss: { dismiss() }
            ) {
                OnyxIconActionButton(
                    systemName: "arrow.clockwise",
                    accessibilityLabel: String(localized: "刷新"),
                    isDisabled: isRefreshing
                ) {
                    onRefresh()
                }
            }

            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
                TextField(String(localized: "搜索模型 ID..."), text: $query)
                    .font(OnyxFont.sans(OnyxFont.base))
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
            }
            .onyxInputField(verticalPadding: 9, horizontalPadding: 12)
            .padding(.horizontal, 16)
            .padding(.vertical, 10)

            ScrollView(showsIndicators: false) {
                OnyxGroupedCard {
                    ForEach(Array(filtered.enumerated()), id: \.element.id) { idx, item in
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onSelect(item.id)
                        } label: {
                            HStack(spacing: 10) {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(item.id)
                                        .font(OnyxFont.mono(OnyxFont.compact, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .lineLimit(1)
                                    if item.displayName != item.id {
                                        Text(item.displayName)
                                            .font(OnyxFont.sans(OnyxFont.xs))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .lineLimit(1)
                                    }
                                }
                                Spacer(minLength: 6)
                                if item.id == selectedModelID {
                                    Image(systemName: "checkmark")
                                        .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                }
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 12)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)

                        if idx < filtered.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 24)
            }
        }
        .onyxSheetSurface()
    }
}
