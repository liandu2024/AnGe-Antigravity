import SwiftUI
import PhotosUI
import AVFoundation

extension ChatView {
    /// 悬浮在输入栏顶部横线上方、覆盖在会话界面底部的斜杠命令/技能选择气泡弹窗
    /// 独立为子 View 以隔离 viewModel.inputText 的 @Observable 订阅，避免每次按键重绘整个 ChatView.body 与历史消息列表
    @ViewBuilder
    var floatingSlashCommandPopup: some View {
        ChatFloatingSlashPopupHost(
            viewModel: viewModel,
            isSlashPickerDismissed: $isSlashPickerDismissed,
            currentViewportHeight: currentViewportHeight,
            onSelectWorkflow: {
                showWorkflowTemplateSheet = true
            }
        )
    }

    /// 悬浮在输入栏上方、覆盖在会话气泡底部的 @ 上下文引用选择浮窗
    @ViewBuilder
    var floatingMentionPopup: some View {
        ChatFloatingMentionPopupHost(
            viewModel: viewModel,
            currentViewportHeight: currentViewportHeight
        )
    }

    /// Official Antigravity 2.37.0 Dual-Layer Composer Dock:
    /// Outer #F9F9F9 frame with always-retained top context bar (Host | Project | Branch)
    /// + Inner #FFFFFF rounded box with textarea & bottom toolbar (+, frameless Model ⌄, Shield Permission ⌄, Mic).
    var inputBar: some View {
        let hostName = GatewayProfileStore.shared.activeProfile?.resolvedDisplayName ?? String(localized: "本机电脑")
        let projectName: String = {
            let ws = viewModel.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
            if !ws.isEmpty && ws.lowercased() != "chat" { return ws }
            return String(localized: "无项目")
        }()
        let currentBranch = (viewModel.gitBranch ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let hasDynamicTopRow = viewModel.isLatestMessageError
            || viewModel.canProceed
            || !viewModel.suggestedResponses.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty

        return VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 5) {
                // 1. Always-retained Outer Top Context Bar (Host ⌄ | Project ⌄ | Branch ⌄)
                HStack(spacing: 2) {
                    // Host switcher menu (anchored directly to button)
                    Menu {
                        let profiles = GatewayProfileStore.shared.profiles
                        let activeId = GatewayProfileStore.shared.activeProfile?.id
                        if profiles.isEmpty {
                            Button {} label: {
                                Label(String(localized: "本机电脑 (当前网关)"), systemImage: "checkmark")
                            }
                        } else {
                            ForEach(profiles) { profile in
                                Button {
                                    _ = GatewaySwitcher.shared.switchTo(profileId: profile.id, showToast: true)
                                } label: {
                                    if profile.id == activeId {
                                        Label(profile.resolvedDisplayName, systemImage: "checkmark")
                                    } else {
                                        Text(profile.resolvedDisplayName)
                                    }
                                }
                            }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "desktopcomputer")
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(OnyxTheme.inkMuted)
                            Text(hostName)
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                                .lineLimit(1)
                                .truncationMode(.tail)
                            Image(systemName: "chevron.down")
                                .font(.system(size: 9, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .padding(.horizontal, 7)
                        .frame(height: 26)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "切换电脑网关"))
                    .accessibilityValue(hostName)

                    // Project / Workspace menu (anchored directly to button)
                    Menu {
                        let cached = ProjectCacheManager.shared.loadProjects()
                        let canSwitchInPlace = viewModel.isDraftConversation && viewModel.messages.isEmpty
                        if canSwitchInPlace {
                            Button {
                                viewModel.switchDraftProject(.pureChat)
                            } label: {
                                Label(String(localized: "无项目 (Chat)"), systemImage: "bubble.left")
                            }
                            Divider()
                            ForEach(cached.prefix(15)) { project in
                                Button {
                                    viewModel.switchDraftProject(project)
                                } label: {
                                    Label(project.displayName, systemImage: "folder")
                                }
                            }
                            Divider()
                            Button {
                                showDraftWorkspaceSwitcher = true
                            } label: {
                                Label(String(localized: "更多工作区与克隆…"), systemImage: "folder.badge.plus")
                            }
                        } else {
                            Section(String(localized: "当前工作区")) {
                                Label(projectName, systemImage: "folder")
                            }
                            if viewModel.hasSessionChanges {
                                Button {
                                    viewModel.openChangesSheet()
                                } label: {
                                    Label(String(localized: "查看本会话改动 (Changes)"), systemImage: "doc.text.magnifyingglass")
                                }
                            }
                            if viewModel.hasGitChanges {
                                Button {
                                    viewModel.openGitSheet()
                                } label: {
                                    Label(String(localized: "Git 提交与状态"), systemImage: "arrow.triangle.branch")
                                }
                            }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "folder")
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(OnyxTheme.inkMuted)
                            Text(projectName)
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                                .lineLimit(1)
                                .truncationMode(.tail)
                            Image(systemName: "chevron.down")
                                .font(.system(size: 9, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .padding(.horizontal, 7)
                        .frame(height: 26)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "工作区与项目"))
                    .accessibilityValue(projectName)

                    // Git Branch menu (shown when workspace has a git branch)
                    if !currentBranch.isEmpty {
                        Menu {
                            if !viewModel.isDraftConversation {
                                Section(String(localized: "切换分支")) {
                                    if quickBranches.isEmpty {
                                        Button {
                                            refreshQuickBranches()
                                        } label: {
                                            Label(String(localized: "加载本地分支列表…"), systemImage: "arrow.clockwise")
                                        }
                                    } else {
                                        ForEach(quickBranches.prefix(18), id: \.self) { branch in
                                            Button {
                                                if branch != currentBranch {
                                                    checkoutQuickBranch(branch, create: false)
                                                }
                                            } label: {
                                                if branch == currentBranch {
                                                    Label(branch, systemImage: "checkmark")
                                                } else {
                                                    Text(branch)
                                                }
                                            }
                                        }
                                    }
                                }
                                Divider()
                                Button {
                                    newBranchDraftName = ""
                                    showNewBranchAlert = true
                                } label: {
                                    Label(String(localized: "新建并切换分支…"), systemImage: "plus")
                                }
                                Button {
                                    viewModel.openGitSheet()
                                } label: {
                                    Label(String(localized: "打开 Git 提交与 PR 面板"), systemImage: "tray.and.arrow.up")
                                }
                            } else {
                                Label(currentBranch, systemImage: "arrow.triangle.branch")
                            }
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                Text(currentBranch)
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                                if viewModel.hasUncommittedFiles {
                                    Circle()
                                        .fill(OnyxTheme.warning)
                                        .frame(width: 5, height: 5)
                                }
                                Image(systemName: "chevron.down")
                                    .font(.system(size: 9, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                            .padding(.horizontal, 7)
                            .frame(height: 26)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "切换 Git 分支"))
                        .accessibilityValue(currentBranch)
                        .task(id: "\(viewModel.cascadeId)|\(currentBranch)") {
                            refreshQuickBranches()
                        }
                    }

                    Spacer(minLength: 0)
                }
                .padding(.horizontal, 6)
                .padding(.top, 2)

                // 2. Inner Pure-White Rounded Composer Box
                VStack(alignment: .leading, spacing: 6) {
                    if hasDynamicTopRow {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(alignment: .center, spacing: 6) {
                                if viewModel.isLatestMessageError {
                                    Button(action: handleContinue) {
                                        HStack(spacing: 5) {
                                            Image(systemName: "play.fill").font(.system(size: 10, weight: .semibold))
                                            Text("Continue").font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                        }
                                        .foregroundColor(OnyxTheme.actionFg)
                                        .padding(.horizontal, 12)
                                        .frame(height: 28)
                                        .background(OnyxTheme.actionBg)
                                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                                    }
                                    .buttonStyle(.plain)
                                }

                                if viewModel.canProceed {
                                    Button(action: handleProceed) {
                                        HStack(spacing: 5) {
                                            Image(systemName: "play.fill").font(.system(size: 10, weight: .semibold))
                                            Text("Proceed").font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                        }
                                        .foregroundColor(OnyxTheme.actionFg)
                                        .padding(.horizontal, 12)
                                        .frame(height: 28)
                                        .background(OnyxTheme.actionBg)
                                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                                    }
                                    .buttonStyle(.plain)
                                }

                                ChatSuggestedReplyChipsHost(
                                    viewModel: viewModel,
                                    isInputFocused: $isInputFocused,
                                    maxChipWidth: suggestedChipMaxWidth,
                                    onSendSuggestion: { chosen in
                                        guard !viewModel.isSending else { return }
                                        guard viewModel.settings.serverURL != nil else { return }
                                        scrollHUD.enterFollowingBottom(clearEntrySettle: true)
                                        viewModel.suggestedResponses = []
                                        viewModel.suggestedResponseSource = ""
                                        viewModel.dismissedPredictedSuggestion = nil
                                        Task { _ = await viewModel.sendMessage(text: chosen) }
                                    }
                                )

                                ForEach(viewModel.selectedSlashCommands) { command in
                                    SlashCommandChipView(command: command) {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        withAnimation(.easeInOut(duration: 0.15)) {
                                            viewModel.removeSlashCommand(command)
                                        }
                                    }
                                }
                            }
                            .padding(.horizontal, 10)
                            .padding(.top, 6)
                        }
                        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { w in
                            if w > 0, abs(inputBarRowWidth - w) > 0.5 { inputBarRowWidth = w }
                        }
                    }

                    if !viewModel.selectedImageData.isEmpty {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 8) {
                                ForEach(Array(viewModel.selectedImageData.enumerated()), id: \.offset) { index, data in
                                    if let uiImage = UIImage(data: data) {
                                        ZStack(alignment: .topTrailing) {
                                            Button {
                                                isInputFocused = false
                                                let draftImages = viewModel.selectedImageData.compactMap { UIImage(data: $0) }.map { IdentifiableImage(image: $0) }
                                                previewDraftGallery = ImageGalleryData(items: draftImages, initialIndex: index)
                                            } label: {
                                                Image(uiImage: uiImage)
                                                    .resizable()
                                                    .scaledToFill()
                                                    .frame(width: 48, height: 48)
                                                    .clipShape(uiPrefs.fieldShape)
                                                    .overlay(
                                                        uiPrefs.fieldShape
                                                            .stroke(OnyxTheme.cardEdge, lineWidth: 1)
                                                    )
                                            }
                                            .buttonStyle(.plain)

                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                removeImage(at: index)
                                            } label: {
                                                Image(systemName: "xmark.circle.fill")
                                                    .font(.system(size: 16))
                                                    .foregroundColor(.white)
                                                    .background(Circle().fill(Color.black.opacity(0.65)))
                                            }
                                            .buttonStyle(.plain)
                                            .offset(x: 4, y: -4)
                                        }
                                        .padding(.top, 4)
                                        .padding(.trailing, 4)
                                    }
                                }
                            }
                            .padding(.horizontal, 10)
                        }
                    }

                    if !viewModel.selectedFiles.isEmpty {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(viewModel.selectedFiles) { file in
                                    DraftFileChipView(
                                        file: file,
                                        onRemove: { viewModel.removeFile(file.id) },
                                        onRetry: { viewModel.retryFileUpload(file.id) }
                                    )
                                }
                            }
                            .padding(.horizontal, 10)
                        }
                    }

                    if narrationPlayer.isPlaying {
                        NarrationPlayerBar(player: narrationPlayer)
                    }

                    if dictationManager.isDictating {
                        DictationActiveBar(triggerMode: dictationManager.triggerMode) {
                            dictationManager.stop()
                        }
                    }

                    if !viewModel.selectedContextItems.isEmpty {
                        ContextMentionsChipBar(
                            items: viewModel.selectedContextItems,
                            onRemove: { id in viewModel.removeContextItem(id: id) }
                        )
                    }

                    // Multiline Input Field + Black Action Circle (isolated child keeps 120fps typing)
                    ChatInputTextAndSendRow(
                        viewModel: viewModel,
                        voiceCall: voiceCall,
                        dictationManager: dictationManager,
                        isInputFocused: $isInputFocused,
                        isInputExpanded: $isInputExpanded,
                        isSlashPickerDismissed: $isSlashPickerDismissed,
                        bottomPadding: 2,
                        onSend: handleSend,
                        onCancel: handleCancel,
                        onStartVoiceCall: handleStartVoiceCall,
                        onStartDictation: { mode in
                            startDictationCheckingPermission(triggerMode: mode)
                        }
                    )

                    // Integrated Bottom Toolbar: + | Frameless Model ⌄  ...  🛡 Permission ⌄ | 🎤
                    HStack(spacing: 6) {
                        Menu {
                            Button {
                                isInputFocused = false
                                showAttachmentSheet = true
                            } label: {
                                Label(String(localized: "添加图片、拍照或文件"), systemImage: "paperclip")
                            }
                            Button {
                                viewModel.openMentionPicker(manual: true)
                            } label: {
                                Label(String(localized: "引用文件或上下文 (@)"), systemImage: "at")
                            }
                            Button {
                                isInputFocused = false
                                workflowSheetStartInEditMode = false
                                showWorkflowTemplateSheet = true
                            } label: {
                                Label(String(localized: "Workflow 提示词模板"), systemImage: "sparkles.rectangle.stack")
                            }
                            if viewModel.hasSessionChanges {
                                Divider()
                                Button {
                                    isInputFocused = false
                                    viewModel.openChangesSheet()
                                } label: {
                                    Label(String(localized: "查看本会话改动 (Changes)"), systemImage: "doc.text.magnifyingglass")
                                }
                            }
                            if viewModel.hasGitChanges {
                                Button {
                                    isInputFocused = false
                                    viewModel.openGitSheet()
                                } label: {
                                    Label(viewModel.gitChipLabel, systemImage: "arrow.triangle.branch")
                                }
                            }
                        } label: {
                            Image(systemName: "plus")
                                .font(.system(size: 15, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                                .frame(width: 30, height: 30)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "添加附件或上下文"))

                        // Frameless Antigravity Model Trigger (Single-tap opens anchored ModelPopoverPickerOverlay directly 6pt above!)
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isInputFocused = false
                            if modelPickerState.isPresented {
                                modelPickerState.dismiss()
                            } else {
                                modelPickerState.open(activeModel: viewModel.activeModel)
                            }
                        } label: {
                            HStack(spacing: 4) {
                                Text(viewModel.activeModelDisplayName)
                                    .font(.system(size: 13, weight: .medium))
                                    .foregroundColor(OnyxTheme.ink)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                                Image(systemName: "chevron.down")
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .rotationEffect(.degrees(modelPickerState.isPresented ? 180 : 0))
                            }
                            .padding(.horizontal, 6)
                            .frame(height: 30)
                            .background(
                                uiPrefs.fieldShape
                                    .fill(modelPickerState.isPresented ? OnyxTheme.muted : Color.clear)
                            )
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .background(
                            GeometryReader { proxy in
                                Color.clear
                                    .onAppear {
                                        modelPickerState.anchorRect = proxy.frame(in: .named("chatRoot"))
                                    }
                                    .onChange(of: proxy.frame(in: .named("chatRoot"))) { _, rect in
                                        if rect.width > 0 { modelPickerState.anchorRect = rect }
                                    }
                            }
                        )
                        .accessibilityLabel(String(localized: "选择模型"))

                        Spacer(minLength: 4)

                        // Shield Permission Preset Menu (controlled by settings.showInputBarPermissionChip)
                        if viewModel.settings.showInputBarPermissionChip {
                            Menu {
                                conversationPermissionMenuContent()
                            } label: {
                                HStack(spacing: 4) {
                                    Image(systemName: viewModel.effectiveConversationPermissionMode == "turbo" ? "bolt.shield" : "checkmark.shield")
                                        .font(.system(size: 14, weight: .medium))
                                        .foregroundColor(viewModel.effectiveConversationPermissionMode == "turbo" ? OnyxTheme.warning : OnyxTheme.inkSecondary)
                                    if horizontalSizeClass == .regular {
                                        Text(viewModel.conversationPermissionCompactLabel)
                                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                            .foregroundColor(OnyxTheme.inkSecondary)
                                            .lineLimit(1)
                                        Image(systemName: "chevron.down")
                                            .font(.system(size: 10, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                }
                                .padding(.horizontal, 6)
                                .frame(height: 30)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(String(localized: "审核权限模式"))
                        }

                        // Mic Dictation Button (always visible)
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            if dictationManager.isDictating {
                                dictationManager.stop()
                            } else {
                                startDictationCheckingPermission(triggerMode: .tap)
                            }
                        } label: {
                            Image(systemName: dictationManager.isDictating ? "mic.fill" : "mic")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(dictationManager.isDictating ? OnyxTheme.error : OnyxTheme.inkSecondary)
                                .frame(width: 30, height: 30)
                                .background(
                                    Circle().fill(dictationManager.isDictating ? OnyxTheme.error.opacity(0.14) : Color.clear)
                                )
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "语音听写"))
                    }
                    .padding(.horizontal, 8)
                    .padding(.bottom, 6)
                }
                .background(OnyxTheme.surface)
                .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                        .stroke(OnyxTheme.border, lineWidth: 1)
                )
            }
            .padding(5)
            .background(OnyxTheme.frame)
            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous)
                    .stroke(OnyxTheme.cardEdge, lineWidth: 1)
            )
            .padding(.horizontal, 10)
            .padding(.top, 6)
            .padding(.bottom, max(8, chatBottomPadding))
        }
        .readableChatWidth(horizontalSizeClass == .regular)
        .background(OnyxTheme.surface)
        .fullScreenCover(item: $previewDraftGallery) { gallery in
            ImageViewerSheet(gallery: gallery)
                .presentationBackground(.clear)
                .ignoresSafeArea()
        }
    }

    /// 非破坏性全屏长文编辑浮层（叠加在对话之上，不卸载消息列表与滚动位置）
    @ViewBuilder
    var expandedComposerOverlay: some View {
        ChatExpandedComposerOverlay(
            viewModel: viewModel,
            voiceCall: voiceCall,
            dictationManager: dictationManager,
            isInputFocused: $isInputFocused,
            isInputExpanded: $isInputExpanded,
            isSlashPickerDismissed: $isSlashPickerDismissed,
            isRegularWidth: horizontalSizeClass == .regular,
            bottomPadding: chatBottomPadding,
            chatAreaHeight: chatAreaHeight,
            onSelectWorkflow: {
                isInputExpanded = false
                showWorkflowTemplateSheet = true
            },
            onOpenAttachmentSheet: {
                isInputFocused = false
                showAttachmentSheet = true
            },
            onPreviewImageAt: { index in
                isInputFocused = false
                let draftImages = viewModel.selectedImageData.compactMap { UIImage(data: $0) }.map { IdentifiableImage(image: $0) }
                previewDraftGallery = ImageGalleryData(items: draftImages, initialIndex: index)
            },
            onRemoveImageAt: { index in
                removeImage(at: index)
            },
            onSend: handleSend,
            onCancel: handleCancel,
            onStartVoiceCall: handleStartVoiceCall,
            onStartDictation: { mode in
                startDictationCheckingPermission(triggerMode: mode)
            }
        )
    }
    // hasSendableDraft / isSendDisabled 仅在 ChatInputTextAndSendRow 内部计算：
    // 不要在 ChatView 上重新声明并在 body 中读取，否则会把 inputText 订阅带回 ChatView.body，打字时整页重绘。

    private var modelChipForegroundColor: Color {
        viewModel.activeModelProviderKind.accentColor
    }

    private var modelChipBackgroundColor: Color {
        modelChipForegroundColor.opacity(0.12)
    }

    private var modelChipBorderColor: Color {
        modelChipForegroundColor.opacity(0.35)
    }

    /// 建议气泡的最大宽度：优先沿首行向右延伸（顺势将模型胶囊挤出可视区），
    /// 直至占满 `+` 右侧整行可视宽度仍放不下时，再原地折成多行完整展示。
    private var suggestedChipMaxWidth: CGFloat {
        guard inputBarRowWidth > 0 else { return 300 }
        // 16pt 左侧外边距 + 34pt (+) + 8pt 间距 + 16pt 右侧可视留白 = 74pt
        let available = inputBarRowWidth - 74
        return max(180, available)
    }
}

private struct ChatFloatingSlashPopupHost: View {
    @Bindable var viewModel: ChatViewModel
    @Binding var isSlashPickerDismissed: Bool
    let currentViewportHeight: CGFloat
    var onSelectWorkflow: (() -> Void)? = nil

    private var activeCursorOffset: Int? {
        guard !viewModel.isInputMarkedTextActive, viewModel.inputSelectionUTF16.length == 0 else {
            return nil
        }
        let len = (viewModel.inputText as NSString).length
        let loc = viewModel.inputSelectionUTF16.location
        guard loc >= 0 && loc <= len else { return len }
        return loc
    }

    var body: some View {
        if GatewayCompatStore.shared.isAvailable(GatewayFeature.slash),
           !viewModel.showMentionPicker,
           !isSlashPickerDismissed,
           let cursor = activeCursorOffset,
           let slashMatch = SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: cursor) {
            let maxTotal = currentViewportHeight > 0 ? min(max(currentViewportHeight - 12, 120), 360) : 300
            let maxList = max(maxTotal - 46, 74)
            SlashCommandPickerView(
                commands: SlashCommandFilter.filter(viewModel.slashCommands, query: slashMatch.query),
                selectedNames: Set(viewModel.selectedSlashCommands.map(\.name)),
                isLoading: viewModel.isLoadingSlashCommands,
                maxListHeight: maxList,
                onSelect: { cmd in
                    isSlashPickerDismissed = false
                    if cmd.name.lowercased() == "workflow" {
                        viewModel.stripTrailingSlashQuery(cursorUTF16Offset: cursor)
                        onSelectWorkflow?()
                    } else {
                        viewModel.selectSlashCommand(cmd, cursorUTF16Offset: cursor)
                    }
                },
                onDismiss: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.easeOut(duration: 0.18)) {
                        isSlashPickerDismissed = true
                    }
                }
            )
            .padding(.horizontal, 12)
            .padding(.bottom, 8)
            .zIndex(100)
            .transition(
                .asymmetric(
                    insertion: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom)).combined(with: .offset(y: 6)),
                    removal: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom))
                )
            )
            .onAppear { viewModel.ensureSlashCommands() }
        }
    }
}

private struct ChatComposerActionButton: View {
    @Bindable var viewModel: ChatViewModel
    @ObservedObject var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    let compact: Bool
    let hasSendableDraft: Bool
    let isSendDisabled: Bool
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (AudioDictationManager.TriggerMode) -> Void

    var body: some View {
        let diameter: CGFloat = compact ? 36 : 44
        let arrowSize: CGFloat = compact ? 16 : 18
        let stopSize: CGFloat = compact ? 13 : 15

        // 按住说话期间（.hold）保持挂载 VoiceModeButton，避免流式回字瞬间卸载按钮打断手势；
        // 点击流式听写期间（.tap）只要已有可发内容（hasSendableDraft == true），立即让位给发送键走 handleSend -> stopAndFlush 一键发送。
        let isHoldDictating = dictationManager.isDictating && dictationManager.triggerMode == .hold
        let showVoiceModeButton = isHoldDictating
            || (dictationManager.isDictating && !hasSendableDraft)
            || (!voiceCall.isInCall
                && !hasSendableDraft
                && !viewModel.isSending
                && !viewModel.isActivelyRunning
                && AppSettings.shared.enableVoiceMode)

        if showVoiceModeButton {
            VoiceModeButton(
                diameter: diameter,
                isDictating: dictationManager.isDictating,
                dictationTriggerMode: dictationManager.triggerMode,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation,
                onStopDictation: {
                    if dictationManager.isDictating {
                        dictationManager.stop()
                    }
                }
            )
            .transition(.scale.combined(with: .opacity))
        } else if voiceCall.isInCall && !hasSendableDraft {
            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                voiceCall.endCall()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color.red)
                        .frame(width: diameter, height: diameter)
                        .shadow(color: Color.red.opacity(0.28), radius: 4, x: 0, y: 2)

                    Image(systemName: "phone.down.fill")
                        .font(.system(size: compact ? 14 : 16, weight: .bold))
                        .foregroundColor(.white)
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel("挂断实时语音通话")
            .transition(.scale.combined(with: .opacity))
        } else if hasSendableDraft {
            Button(action: onSend) {
                ZStack {
                    Circle()
                        .fill(isSendDisabled ? OnyxTheme.muted : OnyxTheme.actionBg)
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(OnyxTheme.border.opacity(isSendDisabled ? 1 : 0), lineWidth: 0.8)
                        )

                    Image(systemName: "arrow.up")
                        .font(.system(size: arrowSize, weight: .semibold))
                        .foregroundColor(isSendDisabled ? OnyxTheme.inkMuted : OnyxTheme.actionFg)
                }
            }
            .disabled(isSendDisabled)
            .buttonStyle(.plain)
            .keyboardShortcut(.return, modifiers: .command)
            .transition(.scale.combined(with: .opacity))
        } else if viewModel.isSending || (viewModel.isActivelyRunning && viewModel.isPostSendStopGuarded) {
            // 发送后的短暂防误触保护态（0.65s）：吞掉手指连点/二次回弹点击，防止把刚发出的消息误点成停止
            Button(action: {}) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: compact ? .tertiarySystemFill : .secondarySystemBackground))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.18), lineWidth: 0.8)
                        )

                    if viewModel.isSending {
                        ProgressView()
                            .controlSize(.small)
                            .tint(OnyxTheme.primary)
                    } else {
                        Image(systemName: "stop.fill")
                            .font(.system(size: stopSize, weight: .bold))
                            .foregroundColor(.secondary.opacity(0.38))
                    }
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "消息发送中"))
            .transition(.scale.combined(with: .opacity))
        } else if !viewModel.isActivelyRunning && !AppSettings.shared.enableVoiceMode {
            Button(action: onSend) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: .tertiarySystemFill))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.22), lineWidth: 0.8)
                        )

                    Image(systemName: "arrow.up")
                        .font(.system(size: arrowSize, weight: .semibold))
                        .foregroundColor(Color(uiColor: .tertiaryLabel))
                }
            }
            .disabled(true)
            .buttonStyle(.plain)
            .transition(.scale.combined(with: .opacity))
        } else {
            Button(action: onCancel) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: compact ? .tertiarySystemFill : .secondarySystemBackground))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.25), lineWidth: 0.8)
                        )

                    Image(systemName: "stop.fill")
                        .font(.system(size: stopSize, weight: .bold))
                        .foregroundColor(.red)
                }
            }
            .buttonStyle(.plain)
            .transition(.scale.combined(with: .opacity))
        }
    }
}

private struct ChatInputTextAndSendRow: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @Bindable var viewModel: ChatViewModel
    @ObservedObject var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    @Binding var isInputFocused: Bool
    @Binding var isInputExpanded: Bool
    @Binding var isSlashPickerDismissed: Bool
    let bottomPadding: CGFloat
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (AudioDictationManager.TriggerMode) -> Void

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    /// 仅当输入内容超过单行（含换行或较长草稿）时才在输入框右上角按需露出轻量的全屏展开图标；空框/短句保持零多余控件。
    private var shouldShowInlineExpandButton: Bool {
        !isInputExpanded && (viewModel.inputText.contains("\n") || viewModel.inputText.count >= 38)
    }

    private var placeholderText: String {
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路快问（不打断主对话）...")
        }
        if viewModel.isActivelyRunning {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "发送对 Agent 的指令...")
    }

    var body: some View {
        HStack(alignment: .bottom, spacing: 10) {
            ZStack(alignment: .topTrailing) {
                BracketPlaceholderUITextView(
                    text: $viewModel.inputText,
                    placeholder: placeholderText,
                    isFocused: $isInputFocused,
                    pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                    pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                    selectionUTF16: $viewModel.inputSelectionUTF16,
                    isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                    pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                    isExpanded: false,
                    isActiveHost: !isInputExpanded,
                    fontSize: 16,
                    textContainerInset: UIEdgeInsets(
                        top: 11,
                        left: 14,
                        bottom: 11,
                        right: shouldShowInlineExpandButton ? 38 : 14
                    )
                )
                .frame(maxWidth: .infinity)

                if shouldShowInlineExpandButton {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.spring(response: 0.28, dampingFraction: 0.88)) {
                            isInputExpanded = true
                        }
                    } label: {
                        Image(systemName: "arrow.up.left.and.arrow.down.right")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)
                            .frame(width: 24, height: 24)
                            .background(Color(uiColor: .tertiarySystemFill).opacity(0.8), in: Circle())
                            .contentShape(Circle())
                    }
                    .buttonStyle(.plain)
                    .padding(.top, 7)
                    .padding(.trailing, 7)
                    .transition(.opacity.combined(with: .scale(scale: 0.85)))
                    .accessibilityLabel(String(localized: "展开全屏编辑"))
                }
            }
            .frame(minHeight: 44)
            .background(Color(uiColor: .secondarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                    .stroke(Color.primary.opacity(0.06), lineWidth: 0.8)
            )
            .animation(.easeOut(duration: 0.16), value: shouldShowInlineExpandButton)

            ChatComposerActionButton(
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                compact: false,
                hasSendableDraft: hasSendableDraft,
                isSendDisabled: isSendDisabled,
                onSend: onSend,
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
        .padding(.horizontal, 16)
        .padding(.bottom, bottomPadding)
        .animation(.easeInOut(duration: 0.2), value: viewModel.isActivelyRunning)
        .animation(.easeInOut(duration: 0.2), value: voiceCall.isInCall)
        .animation(.easeInOut(duration: 0.18), value: hasSendableDraft)
        .onChange(of: viewModel.inputText) { oldText, newText in
            let len = (newText as NSString).length
            let cursor = viewModel.inputSelectionUTF16.length == 0
                ? max(0, min(viewModel.inputSelectionUTF16.location, len))
                : len
            let newMatch = SlashCommandFilter.match(in: newText, cursorUTF16Offset: cursor)
            if newMatch == nil {
                isSlashPickerDismissed = false
            } else if let m = newMatch, m.query.isEmpty, newText.count > oldText.count {
                // Newly typed "/" anywhere (start, middle, or end) always re-opens picker
                isSlashPickerDismissed = false
            }
            detectAtMentionTyping(oldText: oldText, newText: newText, cursorUTF16Offset: cursor)
        }
        .onChange(of: viewModel.inputSelectionUTF16) { _, newSelection in
            guard !viewModel.isInputMarkedTextActive else { return }
            guard newSelection.length == 0 else {
                isSlashPickerDismissed = false
                if viewModel.showMentionPicker && !viewModel.isMentionPickerManual {
                    viewModel.closeMentionPicker(userDismissed: false)
                }
                return
            }
            if SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: newSelection.location) == nil {
                isSlashPickerDismissed = false
            }
            detectAtMentionTyping(oldText: viewModel.inputText, newText: viewModel.inputText, cursorUTF16Offset: newSelection.location)
        }
    }

    private func detectAtMentionTyping(oldText: String, newText: String, cursorUTF16Offset: Int) {
        guard !viewModel.isInputMarkedTextActive else { return }
        if let query = SlashCommandFilter.atMentionQuery(of: newText, cursorUTF16Offset: cursorUTF16Offset) {
            if query.isEmpty && newText.count > oldText.count {
                // 刚敲出新的 "@" 时解除之前针对旧片段的关闭静音
                viewModel.isMentionPickerDismissedForCurrentAt = false
            }
            if viewModel.isMentionPickerDismissedForCurrentAt {
                return
            }
            if !viewModel.showMentionPicker {
                viewModel.openMentionPicker(query: query, manual: false)
            } else if !viewModel.isMentionPickerManual {
                viewModel.scheduleMentionSearch(query: query)
            }
            return
        }
        viewModel.isMentionPickerDismissedForCurrentAt = false
        if viewModel.showMentionPicker && !viewModel.isMentionPickerManual {
            viewModel.closeMentionPicker(userDismissed: false)
        }
    }
}

/// 独立隔离在子视图中的全屏浮层附件栏：只订阅附件数组，不订阅 inputText，打字绝不触发主线程图片解码。
private struct ChatExpandedAttachmentStrip: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @Bindable var viewModel: ChatViewModel
    let onPreviewImageAt: (Int) -> Void
    let onRemoveImageAt: (Int) -> Void

    private var hasAnyAttachment: Bool {
        !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    var body: some View {
        if hasAnyAttachment {
            VStack(alignment: .leading, spacing: 6) {
                if !viewModel.selectedImageData.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(Array(viewModel.selectedImageData.enumerated()), id: \.offset) { index, data in
                                if let uiImage = UIImage(data: data) {
                                    ZStack(alignment: .topTrailing) {
                                        Button {
                                            onPreviewImageAt(index)
                                        } label: {
                                            Image(uiImage: uiImage)
                                                .resizable()
                                                .scaledToFill()
                                                .frame(width: 44, height: 44)
                                                .clipShape(uiPrefs.fieldShape)
                                                .overlay(
                                                    uiPrefs.fieldShape
                                                        .stroke(Color.primary.opacity(0.14), lineWidth: 0.8)
                                                )
                                        }
                                        .buttonStyle(.plain)

                                        Button {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            onRemoveImageAt(index)
                                        } label: {
                                            Image(systemName: "xmark.circle.fill")
                                                .font(.system(size: 14))
                                                .foregroundColor(.white)
                                                .background(Circle().fill(Color.black.opacity(0.68)))
                                        }
                                        .buttonStyle(.plain)
                                        .offset(x: 4, y: -4)
                                        .accessibilityLabel(String(localized: "移除图片"))
                                    }
                                    .padding(.top, 4)
                                    .padding(.trailing, 4)
                                }
                            }
                        }
                        .padding(.horizontal, 16)
                    }
                }

                if !viewModel.selectedFiles.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(viewModel.selectedFiles) { file in
                                DraftFileChipView(
                                    file: file,
                                    onRemove: { viewModel.removeFile(file.id) },
                                    onRetry: { viewModel.retryFileUpload(file.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 16)
                    }
                }

                if !viewModel.selectedContextItems.isEmpty {
                    ContextMentionsChipBar(
                        items: viewModel.selectedContextItems,
                        onRemove: { id in viewModel.removeContextItem(id: id) }
                    )
                }
            }
            .padding(.top, 8)
            .padding(.bottom, 6)

            Divider().opacity(0.25)
        }
    }
}

/// 非破坏性全屏长文编辑浮层（叠加在对话上方，完整保留对话滚动位置、审批卡与所有 Sheet 宿主）
private struct ChatExpandedComposerOverlay: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @Bindable var viewModel: ChatViewModel
    @ObservedObject var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    @Binding var isInputFocused: Bool
    @Binding var isInputExpanded: Bool
    @Binding var isSlashPickerDismissed: Bool
    let isRegularWidth: Bool
    let bottomPadding: CGFloat
    let chatAreaHeight: CGFloat
    let onSelectWorkflow: () -> Void
    let onOpenAttachmentSheet: () -> Void
    let onPreviewImageAt: (Int) -> Void
    let onRemoveImageAt: (Int) -> Void
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (AudioDictationManager.TriggerMode) -> Void

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var activeCursorUTF16Offset: Int? {
        let len = (viewModel.inputText as NSString).length
        guard viewModel.inputSelectionUTF16.length == 0 else { return nil }
        return max(0, min(viewModel.inputSelectionUTF16.location, len))
    }

    private var expandedPlaceholderText: String {
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路快问（不打断主对话）...")
        }
        if viewModel.isActivelyRunning {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "输入较长指令，支持 @ 引用上下文或 / 调用命令...")
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.black.opacity(0.32)
                .ignoresSafeArea()
                .onTapGesture {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    isInputFocused = false
                    withAnimation(.spring(response: 0.26, dampingFraction: 0.90)) {
                        isInputExpanded = false
                    }
                }

            VStack(spacing: 0) {
                // 顶部极简栏：标题 + 收起按钮
                HStack(spacing: 10) {
                    Text(String(localized: "长文本编辑"))
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onOpenAttachmentSheet()
                    } label: {
                        Image(systemName: "paperclip")
                            .font(.system(size: 13, weight: .medium))
                            .foregroundColor(.secondary)
                            .frame(width: 28, height: 28)
                            .background(Color(uiColor: .tertiarySystemFill).opacity(0.7), in: Circle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "添加附件"))

                    Spacer(minLength: 8)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.spring(response: 0.26, dampingFraction: 0.90)) {
                            isInputExpanded = false
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.down.right.and.arrow.up.left")
                                .font(.system(size: 11, weight: .semibold))
                            Text(String(localized: "收起"))
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                        .foregroundColor(OnyxTheme.primary)
                        .padding(.horizontal, 10)
                        .frame(height: 28)
                        .background(OnyxTheme.primary.opacity(0.12), in: uiPrefs.fieldShape)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "收起全屏编辑"))
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)

                Divider().opacity(0.35)

                ChatExpandedAttachmentStrip(
                    viewModel: viewModel,
                    onPreviewImageAt: onPreviewImageAt,
                    onRemoveImageAt: onRemoveImageAt
                )

                ZStack(alignment: .bottom) {
                    BracketPlaceholderUITextView(
                        text: $viewModel.inputText,
                        placeholder: expandedPlaceholderText,
                        isFocused: $isInputFocused,
                        pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                        pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                        selectionUTF16: $viewModel.inputSelectionUTF16,
                        isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                        pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                        isExpanded: true,
                        isActiveHost: true,
                        fontSize: OnyxFont.lg,
                        textContainerInset: UIEdgeInsets(top: 12, left: 16, bottom: 16, right: 16)
                    )
                    .frame(maxWidth: .infinity, maxHeight: .infinity)

                    VStack(spacing: 0) {
                        ChatFloatingSlashPopupHost(
                            viewModel: viewModel,
                            isSlashPickerDismissed: $isSlashPickerDismissed,
                            currentViewportHeight: max(160, chatAreaHeight > 0 ? min(chatAreaHeight * 0.55, 300) : 240),
                            onSelectWorkflow: onSelectWorkflow
                        )
                        ChatFloatingMentionPopupHost(
                            viewModel: viewModel,
                            currentViewportHeight: max(160, chatAreaHeight > 0 ? min(chatAreaHeight * 0.55, 300) : 240)
                        )
                    }
                    .padding(.horizontal, 4)
                    .padding(.bottom, 4)
                }

                Divider().opacity(0.3)

                // 克制的底栏：@ 引用 / 命令 + 字数 + 收起键盘 + 发送/停止按钮（375pt 小屏同样从容不挤）
                HStack(spacing: 8) {
                    quickTriggerButton(symbol: "@", label: String(localized: "引用")) {
                        viewModel.isMentionPickerDismissedForCurrentAt = false
                        insertTriggerAtCursor("@")
                    }
                    quickTriggerButton(symbol: "/", label: String(localized: "命令")) {
                        isSlashPickerDismissed = false
                        insertTriggerAtCursor("/")
                    }

                    Spacer(minLength: 4)

                    if !viewModel.inputText.isEmpty {
                        Text(String(localized: "\(viewModel.inputText.count) 字"))
                            .font(OnyxFont.sans(OnyxFont.sm).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .fixedSize()
                    }

                    if isInputFocused {
                        Button {
                            isInputFocused = false
                        } label: {
                            Image(systemName: "keyboard.chevron.compact.down")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: 28, height: 28)
                                .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Circle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "收起键盘"))
                    }

                    ChatComposerActionButton(
                        viewModel: viewModel,
                        voiceCall: voiceCall,
                        dictationManager: dictationManager,
                        compact: true,
                        hasSendableDraft: hasSendableDraft,
                        isSendDisabled: isSendDisabled,
                        onSend: onSend,
                        onCancel: onCancel,
                        onStartVoiceCall: onStartVoiceCall,
                        onStartDictation: onStartDictation
                    )
                }
                .padding(.horizontal, 14)
                .padding(.top, 8)
                .padding(.bottom, max(bottomPadding, 10))
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color(uiColor: .systemBackground))
            .clipShape(UnevenRoundedRectangle(topLeadingRadius: uiPrefs.panelRadius, bottomLeadingRadius: 0, bottomTrailingRadius: 0, topTrailingRadius: uiPrefs.panelRadius, style: .continuous))
            .overlay(
                UnevenRoundedRectangle(topLeadingRadius: uiPrefs.panelRadius, bottomLeadingRadius: 0, bottomTrailingRadius: 0, topTrailingRadius: uiPrefs.panelRadius, style: .continuous)
                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
            )
            .shadow(color: Color.black.opacity(0.18), radius: 16, x: 0, y: -4)
            .readableChatWidth(isRegularWidth)
            .padding(.top, 12)
            .ignoresSafeArea(.container, edges: .bottom)
        }
        .onAppear {
            if !isInputFocused {
                isInputFocused = true
            }
        }
    }

    private func quickTriggerButton(symbol: String, label: String, action: @escaping () -> Void) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        } label: {
            HStack(spacing: 3) {
                Text(symbol)
                    .font(OnyxFont.mono(OnyxFont.compact, weight: .semibold))
                    .foregroundStyle(OnyxTheme.primary)
                Text(label)
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }
            .padding(.horizontal, 9)
            .frame(height: 28)
            .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: uiPrefs.fieldShape)
        }
        .buttonStyle(.plain)
    }

    private func insertTriggerAtCursor(_ symbol: String) {
        guard !viewModel.isInputMarkedTextActive else { return }
        let current = viewModel.inputText
        let cursorIdx = SlashCommandFilter.resolvedCursorIndex(in: current, utf16Offset: activeCursorUTF16Offset)
        let prefix = String(current[..<cursorIdx])
        let suffix = String(current[cursorIdx...])
        var toInsert = symbol
        if let prev = prefix.last {
            let needsBoundary: Bool
            if symbol == "@" {
                needsBoundary = (prev.isASCII && (prev.isLetter || prev.isNumber))
                    || prev == "@" || prev == "." || prev == "_" || prev == "-"
            } else {
                needsBoundary = (prev.isASCII && (prev.isLetter || prev.isNumber))
                    || prev == "/" || prev == ":" || prev == "." || prev == "_" || prev == "-"
            }
            if needsBoundary {
                toInsert = " " + symbol
            }
        }
        let updated = prefix + toInsert + suffix
        let nextOffset = (prefix + toInsert).utf16.count
        viewModel.inputText = updated
        viewModel.inputSelectionUTF16 = NSRange(location: nextOffset, length: 0)
        viewModel.pendingCursorUTF16Offset = nextOffset
        if !isInputFocused {
            isInputFocused = true
        }
    }
}

private struct NarrationPlayerBar: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    let player: NarrationAudioPlayer

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "speaker.wave.2.fill")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(OnyxTheme.primary)
            Text(player.statusLabel.isEmpty ? String(localized: "正在语音播报...") : player.statusLabel)
                .font(.system(size: 12, weight: .medium))
                .foregroundColor(.primary)
            Spacer()
            Button("停止") {
                player.stop()
            }
            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
            .foregroundColor(.red)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(OnyxTheme.primary.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
        .padding(.horizontal, 16)
    }
}

private struct VoiceModeButton: View {
    var diameter: CGFloat = 44
    let isDictating: Bool
    let dictationTriggerMode: AudioDictationManager.TriggerMode
    let onStartVoiceCall: () -> Void
    let onStartDictation: (AudioDictationManager.TriggerMode) -> Void
    let onStopDictation: () -> Void

    @State private var isPressing = false
    @State private var hasTriggeredDictation = false
    @State private var didStopDictationInCurrentPress = false
    @State private var holdTask: Task<Void, Never>? = nil
    @GestureState private var isGestureActive = false

    var body: some View {
        ZStack {
            Circle()
                .fill(isDictating ? OnyxTheme.primary : (isPressing ? OnyxTheme.primary.opacity(0.85) : OnyxTheme.voiceIdleBg))
                .frame(width: diameter, height: diameter)
                .overlay(
                    Circle()
                        .stroke(Color.white.opacity(isDictating ? 0.35 : 0.14), lineWidth: isDictating ? 1.5 : 0.8)
                )
                .shadow(color: isDictating ? OnyxTheme.primary.opacity(0.4) : Color.black.opacity(0.16), radius: isDictating ? 6 : 3, x: 0, y: isDictating ? 2 : 1.5)
                .scaleEffect(isDictating ? 1.08 : (isPressing ? 0.94 : 1.0))
                .animation(.spring(response: 0.25, dampingFraction: 0.7), value: isDictating)
                .animation(.spring(response: 0.2, dampingFraction: 0.7), value: isPressing)

            AntigravityVoiceShape()
                .fill(Color.white)
                .frame(width: round(diameter * 0.5), height: round(diameter * 0.5))
                .scaleEffect(isDictating ? 1.1 : 1.0)
        }
        .contentShape(Circle())
        .simultaneousGesture(
            DragGesture(minimumDistance: 0, coordinateSpace: .global)
                .updating($isGestureActive) { _, state, _ in
                    state = true
                }
                .onChanged { _ in
                    if !isPressing {
                        isPressing = true
                        hasTriggeredDictation = false
                        didStopDictationInCurrentPress = false
                        holdTask?.cancel()
                        holdTask = Task { @MainActor in
                            try? await Task.sleep(nanoseconds: 350_000_000)
                            if !Task.isCancelled && isPressing {
                                hasTriggeredDictation = true
                                UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                                onStartDictation(.hold)
                            }
                        }
                    }
                }
                .onEnded { _ in
                    holdTask?.cancel()
                    holdTask = nil
                    let wasDictating = isDictating || hasTriggeredDictation
                    let alreadyStopped = didStopDictationInCurrentPress
                    isPressing = false
                    hasTriggeredDictation = false
                    didStopDictationInCurrentPress = false

                    if wasDictating {
                        // 按住说话，松手结束；或点击听写中再次轻点停止
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStopDictation()
                    } else if !alreadyStopped {
                        // 短按 Tap (<350ms) -> 进入实时语音通话
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStartVoiceCall()
                    }
                }
        )
        .onChange(of: isGestureActive) { wasActive, nowActive in
            // 兜底：若系统/布局中断导致 DragGesture 被取消而未触发 onEnded，
            // @GestureState 仍会重置为 false，确保听写状态不会滞留。
            if wasActive && !nowActive {
                holdTask?.cancel()
                holdTask = nil
                if isPressing {
                    let wasDictating = isDictating || hasTriggeredDictation
                    isPressing = false
                    hasTriggeredDictation = false
                    if wasDictating {
                        didStopDictationInCurrentPress = true
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStopDictation()
                    }
                }
            }
        }
        .onDisappear {
            holdTask?.cancel()
            holdTask = nil
            if isPressing && (isDictating || hasTriggeredDictation) {
                onStopDictation()
            }
            isPressing = false
            hasTriggeredDictation = false
            didStopDictationInCurrentPress = false
        }
        .accessibilityLabel(
            isDictating
                ? (dictationTriggerMode == .hold ? String(localized: "正在流式听写，松开结束") : String(localized: "正在流式听写，点击停止"))
                : String(localized: "实时语音对话，按住流式听写")
        )
        .accessibilityHint("短按开始实时语音对话，按住说话可进行流式听写")
        .accessibilityAction(named: String(localized: "实时语音对话")) {
            onStartVoiceCall()
        }
        .accessibilityAction(named: isDictating ? String(localized: "停止语音听写") : String(localized: "开始语音听写")) {
            if isDictating {
                onStopDictation()
            } else {
                onStartDictation(.tap)
            }
        }
    }
}

private struct DictationActiveBar: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    let triggerMode: AudioDictationManager.TriggerMode
    let onStop: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            Circle()
                .fill(Color.red)
                .frame(width: 8, height: 8)
            Text(triggerMode == .hold
                 ? String(localized: "按住流式听写中，松开结束...")
                 : String(localized: "点击流式听写中，点击停止..."))
                .font(.system(size: 12, weight: .medium))
                .foregroundColor(.primary)
            Spacer()
            Button("完成") {
                onStop()
            }
            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
            .foregroundColor(OnyxTheme.primary)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(Color.red.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
        .padding(.horizontal, 16)
    }
}

/// 在 ScrollView(.horizontal) 传入 unspecified 宽度时，将建议气泡最大宽度封顶为 maxWidth：
/// 短内容按实际宽度贴合，超长内容先占满首行 maxWidth，再原地向下折成多行完整展示。
private struct ConstrainedMaxWidthLayout: Layout {
    let maxWidth: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else { return .zero }
        let safeMax = max(120, maxWidth)
        let limit = proposal.width.map { min($0, safeMax) } ?? safeMax
        let ideal = child.sizeThatFits(.unspecified)
        if ideal.width <= limit {
            return ideal
        }
        return child.sizeThatFits(ProposedViewSize(width: limit, height: nil))
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(
            at: bounds.origin,
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: bounds.height)
        )
    }
}

/// 独立子 View 隔离 viewModel.inputText 观察，避免打字时触发 ChatView.body 整页重绘
private struct ChatSuggestedReplyChipsHost: View {
    @Bindable var viewModel: ChatViewModel
    @Binding var isInputFocused: Bool
    let maxChipWidth: CGFloat
    let onSendSuggestion: (String) -> Void

    private var visibleSuggestions: [String] {
        guard !viewModel.suggestedResponses.isEmpty,
              viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              viewModel.selectedFiles.isEmpty,
              viewModel.selectedImageData.isEmpty,
              viewModel.selectedSlashCommands.isEmpty,
              viewModel.selectedContextItems.isEmpty,
              !viewModel.isActivelyRunning,
              viewModel.pendingInteraction == nil,
              !viewModel.canProceed,
              !viewModel.isLatestMessageError,
              !viewModel.showMentionPicker else {
            return []
        }
        return viewModel.suggestedResponses.filter { text in
            !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                && text != viewModel.dismissedPredictedSuggestion
        }
    }

    var body: some View {
        ForEach(visibleSuggestions, id: \.self) { text in
            ConstrainedMaxWidthLayout(maxWidth: maxChipWidth) {
                SuggestedReplyChipView(
                    text: text,
                    isPredicted: viewModel.isPredictedSuggestion,
                    onTapFill: {
                        viewModel.dismissedPredictedSuggestion = text
                        viewModel.inputText = text
                        isInputFocused = true
                    },
                    onHoldSend: {
                        onSendSuggestion(text)
                    },
                    onDismiss: {
                        withAnimation(.easeInOut(duration: 0.15)) {
                            viewModel.dismissedPredictedSuggestion = text
                            if viewModel.suggestedResponses.count > 1 {
                                viewModel.suggestedResponses.removeAll { $0 == text }
                            }
                        }
                    }
                )
            }
            .transition(.scale(scale: 0.9).combined(with: .opacity))
        }
    }
}

/// 建议回复气泡按钮：优先沿首行向右延伸（可把模型胶囊挤出可视区），占满整行后再折成多行完整展示，右上角带小叉；
/// 短按填入输入框，长按 1.5 秒配合实时进度条防呆确认后直接发送，提前松手自动取消。
private struct SuggestedReplyChipView: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    let text: String
    let isPredicted: Bool
    let onTapFill: () -> Void
    let onHoldSend: () -> Void
    let onDismiss: () -> Void

    @State private var isPressing = false
    @State private var holdEngaged = false
    @State private var didTriggerHoldSend = false
    @State private var holdProgress: CGFloat = 0
    @State private var holdGraceTask: Task<Void, Never>? = nil

    private static let totalHoldDuration: Double = 1.5
    private static let visualGraceDelay: Double = 0.18
    private static let fillAnimationDuration: Double = 1.32 // 0.18 + 1.32 = 1.50s

    private func resetHoldVisuals(animated: Bool) {
        holdGraceTask?.cancel()
        holdGraceTask = nil
        isPressing = false
        if animated {
            withAnimation(.easeOut(duration: 0.18)) {
                holdProgress = 0
            }
        } else {
            holdProgress = 0
        }
    }

    var body: some View {
        HStack(alignment: .top, spacing: 5) {
            if isPredicted {
                Image(systemName: "sparkles")
                    .font(.system(size: 12, weight: .semibold))
                    .opacity(0.95)
                    .padding(.top, 2.5)
                    .fixedSize()
            }
            Text(text)
                .font(.system(size: 13, weight: .medium))
                .lineSpacing(2)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
        }
        .foregroundColor(OnyxTheme.primary)
        .padding(.leading, 11)
        .padding(.trailing, 14)
        .padding(.vertical, 7)
        .frame(minHeight: 32, alignment: .leading)
        .background {
            ZStack(alignment: .leading) {
                OnyxTheme.primary.opacity(0.12)
                GeometryReader { geo in
                    let fillWidth = max(0, geo.size.width * holdProgress)
                    ZStack(alignment: .bottomLeading) {
                        OnyxTheme.primary.opacity(0.22)
                            .frame(width: fillWidth, height: geo.size.height)
                        Rectangle()
                            .fill(OnyxTheme.primary)
                            .frame(width: fillWidth, height: 2.5)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
                }
                .allowsHitTesting(false)
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                .stroke(
                    OnyxTheme.primary.opacity(holdEngaged ? 0.78 : 0.35),
                    lineWidth: holdEngaged ? 1.25 : 1
                )
        )
        .scaleEffect(holdEngaged ? 0.98 : 1.0)
        .animation(.easeOut(duration: 0.14), value: holdEngaged)
        .contentShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
        .onTapGesture {
            guard !didTriggerHoldSend && !holdEngaged else { return }
            resetHoldVisuals(animated: false)
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onTapFill()
        }
        .onLongPressGesture(minimumDuration: Self.totalHoldDuration, maximumDistance: 12) {
            holdGraceTask?.cancel()
            holdGraceTask = nil
            didTriggerHoldSend = true
            isPressing = false
            holdEngaged = false
            holdProgress = 1.0
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            onHoldSend()
        } onPressingChanged: { pressing in
            if pressing {
                didTriggerHoldSend = false
                holdEngaged = false
                isPressing = true
                holdProgress = 0
                holdGraceTask?.cancel()
                holdGraceTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: UInt64(Self.visualGraceDelay * 1_000_000_000))
                    guard !Task.isCancelled, isPressing, !didTriggerHoldSend else { return }
                    holdEngaged = true
                    UIImpactFeedbackGenerator(style: .soft).impactOccurred(intensity: 0.65)
                    withAnimation(.linear(duration: Self.fillAnimationDuration)) {
                        holdProgress = 1.0
                    }
                }
            } else {
                let wasCompleted = didTriggerHoldSend
                let wasEngaged = holdEngaged
                resetHoldVisuals(animated: !wasCompleted)
                if wasCompleted {
                    holdEngaged = false
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 120_000_000)
                        didTriggerHoldSend = false
                    }
                } else if wasEngaged {
                    // 提前松手取消发送：短暂保留标记拦截随后的 onTapGesture，避免误填入输入框
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 80_000_000)
                        if !isPressing {
                            holdEngaged = false
                        }
                    }
                }
            }
        }
        .onDisappear {
            holdGraceTask?.cancel()
            holdGraceTask = nil
            isPressing = false
            holdEngaged = false
            didTriggerHoldSend = false
            holdProgress = 0
        }
        .accessibilityElement(children: .ignore)
        .accessibilityAddTraits(.isButton)
        .accessibilityLabel(text)
        .accessibilityHint(String(localized: "轻点填入输入框，长按 1.5 秒直接发送"))
        .accessibilityAction(named: String(localized: "填入输入框")) {
            onTapFill()
        }
        .accessibilityAction(named: String(localized: "直接发送")) {
            onHoldSend()
        }
        .overlay(alignment: .topTrailing) {
            Button {
                resetHoldVisuals(animated: false)
                holdEngaged = false
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onDismiss()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: .systemBackground))
                        .frame(width: 16, height: 16)
                    Image(systemName: "xmark.circle.fill")
                        .font(.system(size: 14))
                        .foregroundStyle(.white, OnyxTheme.primary.opacity(0.85))
                }
                .frame(width: 24, height: 24)
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .offset(x: 9, y: -9)
            .accessibilityLabel("关闭建议")
        }
        .padding(.trailing, 4)
    }
}

private struct ContextMentionsChipBar: View {
    @Environment(\.onyxRadii) private var radii
    let items: [ContextMentionItem]
    let onRemove: (String) -> Void

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(items) { item in
                    HStack(spacing: 4) {
                        Image(systemName: item.type == "directory" ? "folder.fill" : (item.type == "conversation" ? "bubble.left.fill" : "doc.text.fill"))
                            .font(.system(size: 10))
                            .foregroundColor(OnyxTheme.primary)
                        Text("@\(item.label)")
                            .font(OnyxFont.mono(OnyxFont.sm, weight: .medium))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        Button {
                            onRemove(item.id)
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(OnyxTheme.primary.opacity(0.1))
                    .clipShape(radii.fieldShape)
                }
            }
            .padding(.horizontal, 16)
        }
    }
}

private struct ChatFloatingMentionPopupHost: View {
    @Bindable var viewModel: ChatViewModel
    let currentViewportHeight: CGFloat

    var body: some View {
        if viewModel.showMentionPicker {
            let maxTotal: CGFloat = currentViewportHeight > 0
                ? min(max(currentViewportHeight - 12, 168), 500)
                : 380
            let maxList = max(maxTotal - 96, 72)
            MentionPickerView(
                viewModel: viewModel,
                maxListHeight: maxList
            )
            .padding(.horizontal, 10)
            .padding(.bottom, 8)
            .zIndex(101)
            .transition(
                .asymmetric(
                    insertion: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom)).combined(with: .offset(y: 8)),
                    removal: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom))
                )
            )
        }
    }
}

private struct MentionPickerView: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @Bindable var viewModel: ChatViewModel
    var maxListHeight: CGFloat = 320

    @State private var contentHeight: CGFloat = 0

    private var effectiveListHeight: CGFloat {
        let clampedMax = max(maxListHeight, 72)
        let minComfortable = min(160, clampedMax)
        let fallback = CGFloat(max(viewModel.mentionCandidates.count, 1)) * 68
        let measured = contentHeight > 0 ? contentHeight : fallback
        return min(max(measured, minComfortable), clampedMax)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // 顶部标题栏 + 数量徽标 + 关闭按钮
            HStack(spacing: 8) {
                Image(systemName: "at.circle.fill")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundColor(OnyxTheme.primary)

                Text("引用文件或关联会话")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)

                if !viewModel.mentionCandidates.isEmpty {
                    Text("\(viewModel.mentionCandidates.count)")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(OnyxTheme.primary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(OnyxTheme.primary.opacity(0.14))
                        .clipShape(uiPrefs.microShape)
                }

                Spacer(minLength: 8)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    viewModel.closeMentionPicker(userDismissed: true)
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 12, weight: .bold))
                        .foregroundColor(.secondary)
                        .frame(width: 26, height: 26)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关闭引用选择浮窗")
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)

            // 搜索输入框
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(.secondary)
                TextField("搜索文件、目录或关联会话...", text: Binding(
                    get: { viewModel.mentionQuery },
                    set: { viewModel.scheduleMentionSearch(query: $0) }
                ))
                .font(.system(size: 14))
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                if viewModel.isLoadingMentions {
                    ProgressView().scaleEffect(0.8)
                } else if !viewModel.mentionQuery.isEmpty {
                    Button {
                        viewModel.scheduleMentionSearch(query: "")
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 14))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(uiColor: .tertiarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
            .padding(.horizontal, 12)
            .padding(.bottom, 10)

            Divider()
                .opacity(0.6)

            if viewModel.mentionCandidates.isEmpty {
                VStack(spacing: 10) {
                    if viewModel.isLoadingMentions {
                        ProgressView()
                            .scaleEffect(0.95)
                    } else {
                        Image(systemName: "doc.text.magnifyingglass")
                            .font(.system(size: 24))
                            .foregroundColor(.secondary.opacity(0.7))
                    }
                    Text(viewModel.isLoadingMentions ? String(localized: "正在检索工作区上下文...") : String(localized: "暂无匹配的文件、目录或关联会话"))
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .frame(height: min(200, max(maxListHeight, 72)))
            } else {
                ScrollView(.vertical, showsIndicators: true) {
                    LazyVStack(spacing: 0) {
                        ForEach(Array(viewModel.mentionCandidates.enumerated()), id: \.element.id) { index, item in
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                viewModel.selectMentionItem(item)
                            } label: {
                                mentionRow(item)
                            }
                            .buttonStyle(.plain)

                            if index < viewModel.mentionCandidates.count - 1 {
                                Divider()
                                    .padding(.leading, 60)
                                    .opacity(0.45)
                            }
                        }
                    }
                    .onGeometryChange(for: CGFloat.self) { proxy in
                        proxy.size.height
                    } action: { newHeight in
                        if newHeight > 0 && abs(contentHeight - newHeight) > 0.5 {
                            contentHeight = newHeight
                        }
                    }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: effectiveListHeight)
            }
        }
        .background(
            ZStack {
                Color(uiColor: .secondarySystemGroupedBackground)
                Rectangle().fill(.regularMaterial).opacity(0.55)
            }
        )
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous)
                .stroke(Color.primary.opacity(0.14), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.32), radius: 18, x: 0, y: 6)
    }

    private func mentionRow(_ item: ContextMentionItem) -> some View {
        let style = mentionStyle(for: item.type)
        let isAlreadySelected = viewModel.selectedContextItems.contains(where: { $0.id == item.id && $0.label == item.label })

        return HStack(alignment: .top, spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: uiPrefs.microRadius, style: .continuous)
                    .fill(style.color.opacity(0.13))
                    .frame(width: 34, height: 34)
                Image(systemName: style.icon)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(style.color)
            }
            .padding(.top, 1)

            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(item.label)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)

                    Text(style.tag)
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        .foregroundColor(style.color)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(style.color.opacity(0.12))
                        .clipShape(uiPrefs.microShape)
                }

                if let detail = item.detail ?? item.path, !detail.isEmpty {
                    Text(detail)
                        .font(.system(size: 12, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(2)
                        .truncationMode(.middle)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }

            Spacer(minLength: 4)

            if isAlreadySelected {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 16))
                    .foregroundColor(OnyxTheme.primary)
                    .padding(.top, 2)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .contentShape(Rectangle())
    }

    private func mentionStyle(for type: String) -> (icon: String, color: Color, tag: String) {
        switch type {
        case "directory":
            return ("folder.fill", .blue, String(localized: "目录"))
        case "conversation":
            return ("bubble.left.and.bubble.right.fill", .teal, String(localized: "会话"))
        default:
            return ("doc.text.fill", OnyxTheme.primary, String(localized: "file.singular", defaultValue: "文件"))
        }
    }
}

/// 1:1 对齐 Antigravity 桌面端（main.js tuc() 组件）的 3 波形条 + 4 芒星矢量图标
struct AntigravityVoiceShape: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path()
        let w = rect.width
        let h = rect.height
        let ox = rect.minX
        let oy = rect.minY
        
        // Bar 1: x: 167.8, y: -575.2, width: 82, height: 350, rx: 41
        let bar1 = CGRect(x: ox + w * 0.21021, y: oy + h * 0.35083, width: w * 0.08542, height: h * 0.36458)
        let r1 = w * 0.04271
        path.addRoundedRect(in: bar1, cornerSize: CGSize(width: r1, height: r1))
        
        // Bar 2: x: 359.8, y: -662.7, width: 82, height: 525, rx: 41
        let bar2 = CGRect(x: ox + w * 0.41021, y: oy + h * 0.25969, width: w * 0.08542, height: h * 0.54688)
        let r2 = w * 0.04271
        path.addRoundedRect(in: bar2, cornerSize: CGSize(width: r2, height: r2))
        
        // Bar 3: x: 551.8, y: -512.7, width: 82, height: 225, rx: 41
        let bar3 = CGRect(x: ox + w * 0.61021, y: oy + h * 0.41594, width: w * 0.08542, height: h * 0.23438)
        let r3 = w * 0.04271
        path.addRoundedRect(in: bar3, cornerSize: CGSize(width: r3, height: r3))
        
        // Sparkle 4-point star (upper-right)
        path.move(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.37400))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78158, y: oy + h * 0.36800), control: CGPoint(x: ox + w * 0.78358, y: oy + h * 0.37400))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.72416, y: oy + h * 0.26750), control: CGPoint(x: ox + w * 0.76635, y: oy + h * 0.30969))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.62366, y: oy + h * 0.21008), control: CGPoint(x: ox + w * 0.68197, y: oy + h * 0.22531))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.20208), control: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.20808))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.62366, y: oy + h * 0.19408), control: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.19508))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.72416, y: oy + h * 0.13666), control: CGPoint(x: ox + w * 0.68197, y: oy + h * 0.17885))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78158, y: oy + h * 0.03616), control: CGPoint(x: ox + w * 0.76635, y: oy + h * 0.09447))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.03016), control: CGPoint(x: ox + w * 0.78358, y: oy + h * 0.03016))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.79758, y: oy + h * 0.03616), control: CGPoint(x: ox + w * 0.79658, y: oy + h * 0.03016))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.85538, y: oy + h * 0.13669), control: CGPoint(x: ox + w * 0.81343, y: oy + h * 0.09447))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.95550, y: oy + h * 0.19409), control: CGPoint(x: ox + w * 0.89733, y: oy + h * 0.17891))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.20209), control: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.19509))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.95550, y: oy + h * 0.21009), control: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.20809))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.85500, y: oy + h * 0.26751), control: CGPoint(x: ox + w * 0.89719, y: oy + h * 0.22532))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.79758, y: oy + h * 0.36801), control: CGPoint(x: ox + w * 0.81281, y: oy + h * 0.30970))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.37401), control: CGPoint(x: ox + w * 0.79658, y: oy + h * 0.37401))
        path.closeSubpath()
        
        return path
    }
}

private final class DraftAwareUITextView: UITextView {
    private let backingTextStorage: NSTextStorage
    var pendingInitialBottomScroll: Bool = false
    var isExpandedMode: Bool = false
    let placeholderLabel = UILabel()
    private var hasFlashedInitialScroll = false

    init() {
        let storage = NSTextStorage()
        let layoutMgr = NSLayoutManager()
        storage.addLayoutManager(layoutMgr)
        let container = NSTextContainer(size: CGSize(width: 0, height: CGFloat.greatestFiniteMagnitude))
        container.widthTracksTextView = true
        container.heightTracksTextView = false
        layoutMgr.addTextContainer(container)
        self.backingTextStorage = storage
        super.init(frame: .zero, textContainer: container)

        isScrollEnabled = true
        contentInsetAdjustmentBehavior = .never
        delaysContentTouches = false
        canCancelContentTouches = true
        placeholderLabel.textColor = .placeholderText
        placeholderLabel.numberOfLines = 1
        placeholderLabel.lineBreakMode = .byTruncatingTail
        placeholderLabel.isUserInteractionEnabled = false
        addSubview(placeholderLabel)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override var intrinsicContentSize: CGSize {
        let refWidth = bounds.width > 40 ? bounds.width : 280
        return CGSize(width: UIView.noIntrinsicMetric, height: measuredTotalHeight(forWidth: refWidth))
    }

    override func layoutSubviews() {
        if !isScrollEnabled {
            isScrollEnabled = true
        }
        super.layoutSubviews()
        let x = textContainerInset.left + 1
        let y = textContainerInset.top
        let maxW = max(0, bounds.width - textContainerInset.left - textContainerInset.right - 2)
        let lineH = ceil(placeholderLabel.font?.lineHeight ?? 20)
        let wantLines = isExpandedMode ? 0 : 1
        if placeholderLabel.numberOfLines != wantLines {
            placeholderLabel.numberOfLines = wantLines
            placeholderLabel.lineBreakMode = isExpandedMode ? .byWordWrapping : .byTruncatingTail
        }
        let placeholderH: CGFloat
        if isExpandedMode && maxW > 0 {
            let maxH = max(lineH, bounds.height - y - textContainerInset.bottom)
            let fit = placeholderLabel.sizeThatFits(CGSize(width: maxW, height: maxH))
            placeholderH = min(maxH, max(lineH, ceil(fit.height)))
        } else {
            placeholderH = lineH
        }
        placeholderLabel.frame = CGRect(x: x, y: y, width: maxW, height: placeholderH)
        placeholderLabel.isHidden = !((text ?? "").isEmpty)

        if bounds.width > 1 && bounds.height > 1 {
            layoutManager.ensureLayout(for: textContainer)
            let overflows = contentSize.height > bounds.height + 1.5
            let allowBounce = isExpandedMode || overflows
            if alwaysBounceVertical != allowBounce {
                alwaysBounceVertical = allowBounce
            }
            if showsVerticalScrollIndicator != allowBounce {
                showsVerticalScrollIndicator = allowBounce
            }
            if !allowBounce && abs(contentOffset.y) > 0.5 && !isTracking && !isDragging && !isDecelerating {
                setContentOffset(.zero, animated: false)
            }
        }

        scrollToDraftBottomIfNeeded()
    }

    func updatePlaceholder(text placeholder: String, fontSize: CGFloat) {
        if placeholderLabel.text != placeholder {
            placeholderLabel.text = placeholder
        }
        if placeholderLabel.font?.pointSize != fontSize {
            placeholderLabel.font = .systemFont(ofSize: fontSize)
        }
        placeholderLabel.isHidden = !((self.text ?? "").isEmpty)
        setNeedsLayout()
    }

    /// 计算给定有限宽度下的真实排版总高度（绝不接受 infinity，亦不修改任何滚动状态）
    func measuredTotalHeight(forWidth width: CGFloat) -> CGFloat {
        let safeWidth = (width.isFinite && width > 40) ? width : (bounds.width > 40 ? bounds.width : 280)
        let currentStr = text ?? ""
        if currentStr.isEmpty {
            let lineH = ceil(font?.lineHeight ?? 20.5)
            return lineH + textContainerInset.top + textContainerInset.bottom
        }
        let fit = sizeThatFits(CGSize(width: safeWidth, height: .greatestFiniteMagnitude))
        return ceil(fit.height)
    }

    /// 确保当前光标（含底部内边距和末尾空行）完整滚动进可视区，不会卡在圆角底边之上
    func scrollSelectionToVisibleWithPadding(animated: Bool = false) {
        guard bounds.width > 1, bounds.height > 1 else { return }
        layoutManager.ensureLayout(for: textContainer)
        guard contentSize.height > bounds.height + 1 else { return }
        let nsLen = ((text ?? "") as NSString).length
        if selectedRange.location >= nsLen && selectedRange.length == 0 {
            let maxOffsetY = max(0, contentSize.height - bounds.height)
            if maxOffsetY > 0.5 && contentOffset.y < maxOffsetY - 1 {
                setContentOffset(CGPoint(x: 0, y: maxOffsetY), animated: animated)
            }
            return
        }
        if let endPos = selectedTextRange?.end {
            let caret = caretRect(for: endPos)
            if !caret.isNull && !caret.isInfinite {
                let padded = caret.insetBy(dx: 0, dy: -max(8, textContainerInset.bottom))
                scrollRectToVisible(padded, animated: animated)
                return
            }
        }
        scrollRangeToVisible(selectedRange)
    }

    func scrollToDraftBottomIfNeeded() {
        guard pendingInitialBottomScroll,
              bounds.width > 1,
              bounds.height > 1 else {
            return
        }
        layoutManager.ensureLayout(for: textContainer)
        let nsLen = ((text ?? "") as NSString).length
        let endRange = NSRange(location: nsLen, length: 0)
        if !isFirstResponder && nsLen > 0 {
            selectedRange = endRange
        }
        let maxOffsetY = max(0, contentSize.height - bounds.height)
        if maxOffsetY > 0.5 {
            setContentOffset(CGPoint(x: 0, y: maxOffsetY), animated: false)
            pendingInitialBottomScroll = false
            if !hasFlashedInitialScroll {
                hasFlashedInitialScroll = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) { [weak self] in
                    self?.flashScrollIndicators()
                }
            }
        } else {
            pendingInitialBottomScroll = false
        }
    }
}

private struct BracketPlaceholderUITextView: UIViewRepresentable {
    @Binding var text: String
    let placeholder: String
    @Binding var isFocused: Bool
    @Binding var pendingSelectFirstPlaceholder: Bool
    @Binding var pendingPlaceholderSearchStartUTF16: Int
    @Binding var selectionUTF16: NSRange
    @Binding var isMarkedTextActive: Bool
    @Binding var pendingCursorUTF16Offset: Int?
    var isExpanded: Bool = false
    var isActiveHost: Bool = true
    var maxCollapsedLines: Int = 5
    var fontSize: CGFloat = 16
    var textContainerInset: UIEdgeInsets = UIEdgeInsets(top: 11, left: 14, bottom: 11, right: 14)

    private static let placeholderRegex = try? NSRegularExpression(pattern: "\\[[^\\[\\]\\n]+\\]")

    static func bracketPlaceholderRanges(in text: String) -> [NSRange] {
        guard let regex = placeholderRegex, !text.isEmpty else { return [] }
        let fullRange = NSRange(location: 0, length: (text as NSString).length)
        return regex.matches(in: text, options: [], range: fullRange).map(\.range)
    }

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> DraftAwareUITextView {
        let textView = DraftAwareUITextView()
        textView.delegate = context.coordinator
        textView.font = .systemFont(ofSize: fontSize)
        textView.textColor = .label
        textView.backgroundColor = .clear
        textView.textContainerInset = textContainerInset
        textView.textContainer.lineFragmentPadding = 0
        textView.isExpandedMode = isExpanded
        textView.isScrollEnabled = true
        textView.alwaysBounceVertical = isExpanded
        textView.showsVerticalScrollIndicator = isExpanded
        textView.showsHorizontalScrollIndicator = false
        textView.isDirectionalLockEnabled = false
        textView.clipsToBounds = true
        textView.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        textView.updatePlaceholder(text: placeholder, fontSize: fontSize)

        if !text.isEmpty {
            textView.text = text
            let nsLen = (text as NSString).length
            let initialLoc = selectionUTF16.length == 0
                ? min(max(0, selectionUTF16.location), nsLen)
                : nsLen
            let targetRange = NSRange(location: initialLoc, length: 0)
            textView.selectedRange = targetRange
            textView.pendingInitialBottomScroll = !isExpanded && initialLoc >= nsLen
            DispatchQueue.main.async {
                if self.selectionUTF16 != targetRange {
                    self.selectionUTF16 = targetRange
                }
            }
        }

        if isActiveHost && isFocused {
            context.coordinator.lastParentFocused = true
            DispatchQueue.main.async {
                if self.isActiveHost && self.isFocused && !textView.isFirstResponder {
                    textView.becomeFirstResponder()
                    textView.scrollSelectionToVisibleWithPadding()
                }
            }
        }

        let tapGesture = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        tapGesture.numberOfTapsRequired = 1
        tapGesture.cancelsTouchesInView = false
        tapGesture.delegate = context.coordinator
        tapGesture.require(toFail: textView.panGestureRecognizer)
        textView.addGestureRecognizer(tapGesture)
        return textView
    }

    func updateUIView(_ uiView: DraftAwareUITextView, context: Context) {
        context.coordinator.parent = self
        uiView.isExpandedMode = isExpanded
        if !uiView.isScrollEnabled {
            uiView.isScrollEnabled = true
        }
        if uiView.font?.pointSize != fontSize {
            uiView.font = .systemFont(ofSize: fontSize)
        }
        if uiView.textContainerInset != textContainerInset {
            uiView.textContainerInset = textContainerInset
        }
        uiView.updatePlaceholder(text: placeholder, fontSize: fontSize)

        let wasExpanded = context.coordinator.lastExpandedState
        context.coordinator.lastExpandedState = isExpanded

        let parentFocused = isFocused
        let wasActiveHost = context.coordinator.lastIsActiveHost
        context.coordinator.lastIsActiveHost = isActiveHost
        let focusChangedFromParent = (parentFocused != context.coordinator.lastParentFocused) || (!wasActiveHost && isActiveHost)
        context.coordinator.lastParentFocused = parentFocused

        if !isActiveHost {
            if uiView.markedTextRange == nil && uiView.text != text {
                uiView.text = text
                uiView.placeholderLabel.isHidden = !text.isEmpty
                uiView.invalidateIntrinsicContentSize()
                uiView.setNeedsLayout()
            }
            return
        }

        if uiView.markedTextRange == nil && uiView.text != text {
            let requestedOffset = pendingCursorUTF16Offset
            let shouldScrollEnd = requestedOffset == nil && (!uiView.isFirstResponder || !context.coordinator.hasObservedUserTyping)
            uiView.text = text
            uiView.placeholderLabel.isHidden = !text.isEmpty
            let nsLen = (text as NSString).length
            if let req = requestedOffset {
                let clamped = min(max(0, req), nsLen)
                let targetRange = NSRange(location: clamped, length: 0)
                uiView.selectedRange = targetRange
                DispatchQueue.main.async {
                    self.pendingCursorUTF16Offset = nil
                    if self.selectionUTF16 != targetRange {
                        self.selectionUTF16 = targetRange
                    }
                }
            } else if !text.isEmpty && shouldScrollEnd {
                uiView.selectedRange = NSRange(location: nsLen, length: 0)
                uiView.pendingInitialBottomScroll = true
            } else {
                let currentSel = uiView.selectedRange
                if currentSel.location > nsLen || currentSel.location + currentSel.length > nsLen {
                    uiView.selectedRange = NSRange(location: nsLen, length: 0)
                }
            }
            uiView.invalidateIntrinsicContentSize()
            uiView.setNeedsLayout()
            DispatchQueue.main.async {
                if uiView.pendingInitialBottomScroll {
                    uiView.scrollToDraftBottomIfNeeded()
                } else {
                    uiView.scrollSelectionToVisibleWithPadding()
                }
            }
        } else if let req = pendingCursorUTF16Offset, uiView.markedTextRange == nil {
            let nsLen = ((uiView.text ?? "") as NSString).length
            let clamped = min(max(0, req), nsLen)
            let targetRange = NSRange(location: clamped, length: 0)
            if uiView.selectedRange != targetRange {
                uiView.selectedRange = targetRange
            }
            DispatchQueue.main.async {
                self.pendingCursorUTF16Offset = nil
                if self.selectionUTF16 != targetRange {
                    self.selectionUTF16 = targetRange
                }
                uiView.scrollSelectionToVisibleWithPadding()
            }
        }

        if wasExpanded != isExpanded {
            uiView.invalidateIntrinsicContentSize()
            uiView.setNeedsLayout()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) {
                uiView.scrollSelectionToVisibleWithPadding()
            }
        }

        if pendingSelectFirstPlaceholder {
            let currentText = uiView.text ?? text
            let searchStart = max(0, min(pendingPlaceholderSearchStartUTF16, (currentText as NSString).length))
            let firstRange = Self.bracketPlaceholderRanges(in: currentText).first { $0.location >= searchStart }
            DispatchQueue.main.async {
                self.pendingSelectFirstPlaceholder = false
                self.pendingPlaceholderSearchStartUTF16 = 0
            }
            if let firstRange {
                uiView.pendingInitialBottomScroll = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                    if !uiView.isFirstResponder {
                        uiView.becomeFirstResponder()
                    }
                    uiView.selectedRange = firstRange
                    uiView.scrollRangeToVisible(firstRange)
                }
                return
            }
        }

        if focusChangedFromParent {
            if parentFocused && !uiView.isFirstResponder {
                DispatchQueue.main.async {
                    if self.isActiveHost && self.isFocused && !uiView.isFirstResponder {
                        uiView.becomeFirstResponder()
                        if !context.coordinator.hasObservedUserTyping, let current = uiView.text, !current.isEmpty {
                            let endRange = NSRange(location: (current as NSString).length, length: 0)
                            uiView.selectedRange = endRange
                            uiView.scrollSelectionToVisibleWithPadding()
                        }
                    }
                }
            } else if !parentFocused && uiView.isFirstResponder {
                DispatchQueue.main.async {
                    if self.isActiveHost && !self.isFocused && uiView.isFirstResponder {
                        uiView.resignFirstResponder()
                    }
                }
            }
        }
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: DraftAwareUITextView, context: Context) -> CGSize? {
        let fallbackWidth = uiView.bounds.width > 40 ? uiView.bounds.width : 280
        let targetWidth: CGFloat
        if let w = proposal.width, w.isFinite, w > 40 {
            targetWidth = w
        } else {
            targetWidth = fallbackWidth
        }

        if isExpanded {
            let proposedH = proposal.height
            let targetHeight: CGFloat
            if let h = proposedH, h.isFinite, h > 0 {
                targetHeight = max(44, h)
            } else {
                targetHeight = 200
            }
            return CGSize(width: targetWidth, height: targetHeight)
        }

        let lineHeight = max(uiView.font?.lineHeight ?? 20, 20.5)
        let verticalInset = uiView.textContainerInset.top + uiView.textContainerInset.bottom
        let minHeight = max(44, ceil(lineHeight) + verticalInset)
        let maxHeight = ceil(lineHeight * CGFloat(maxCollapsedLines)) + verticalInset
        let naturalHeight = uiView.measuredTotalHeight(forWidth: targetWidth)
        let clampedHeight = min(max(minHeight, naturalHeight), maxHeight)
        return CGSize(width: targetWidth, height: clampedHeight)
    }

    final class Coordinator: NSObject, UITextViewDelegate, UIGestureRecognizerDelegate {
        var parent: BracketPlaceholderUITextView
        var lastParentFocused: Bool = false
        var lastExpandedState: Bool = false
        var lastIsActiveHost: Bool = true
        var hasObservedUserTyping: Bool = false

        init(parent: BracketPlaceholderUITextView) {
            self.parent = parent
        }

        func textViewDidChange(_ textView: UITextView) {
            hasObservedUserTyping = true
            if let draftView = textView as? DraftAwareUITextView {
                draftView.pendingInitialBottomScroll = false
                draftView.placeholderLabel.isHidden = !((textView.text ?? "").isEmpty)
            }
            let newText = textView.text ?? ""
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            if parent.isMarkedTextActive != marked {
                parent.isMarkedTextActive = marked
            }
            if parent.selectionUTF16 != sel {
                parent.selectionUTF16 = sel
            }
            if parent.text != newText {
                parent.text = newText
            }
            textView.invalidateIntrinsicContentSize()
            if let draftView = textView as? DraftAwareUITextView, draftView.isScrollEnabled {
                DispatchQueue.main.async {
                    draftView.scrollSelectionToVisibleWithPadding()
                }
            }
        }

        func textViewDidChangeSelection(_ textView: UITextView) {
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            DispatchQueue.main.async {
                guard self.parent.isActiveHost else { return }
                if self.parent.isMarkedTextActive != marked {
                    self.parent.isMarkedTextActive = marked
                }
                if self.parent.selectionUTF16 != sel {
                    self.parent.selectionUTF16 = sel
                }
            }
        }

        func textViewDidBeginEditing(_ textView: UITextView) {
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            DispatchQueue.main.async {
                guard self.parent.isActiveHost else { return }
                self.lastParentFocused = true
                if self.parent.isMarkedTextActive != marked {
                    self.parent.isMarkedTextActive = marked
                }
                if self.parent.selectionUTF16 != sel {
                    self.parent.selectionUTF16 = sel
                }
                if !self.parent.isFocused {
                    self.parent.isFocused = true
                }
            }
        }

        func textViewDidEndEditing(_ textView: UITextView) {
            DispatchQueue.main.async {
                self.lastParentFocused = false
                if self.parent.isActiveHost && self.parent.isFocused {
                    self.parent.isFocused = false
                }
            }
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            true
        }

        @objc func handleTap(_ recognizer: UITapGestureRecognizer) {
            guard let textView = recognizer.view as? UITextView,
                  let text = textView.text, !text.isEmpty else { return }
            let ranges = BracketPlaceholderUITextView.bracketPlaceholderRanges(in: text)
            guard !ranges.isEmpty else { return }

            var location = recognizer.location(in: textView)
            location.x -= textView.textContainerInset.left
            location.y -= textView.textContainerInset.top

            let layoutManager = textView.layoutManager
            let textContainer = textView.textContainer
            var fraction: CGFloat = 0
            let charIndex = layoutManager.characterIndex(
                for: location,
                in: textContainer,
                fractionOfDistanceBetweenInsertionPoints: &fraction
            )

            let matchedRange = ranges.first { range in
                if NSLocationInRange(charIndex, range) {
                    return true
                }
                if charIndex > 0 && fraction < 0.2 && NSLocationInRange(charIndex - 1, range) {
                    return true
                }
                return false
            }
            guard let targetRange = matchedRange else { return }

            let glyphRange = layoutManager.glyphRange(forCharacterRange: targetRange, actualCharacterRange: nil)
            var boundingRect = layoutManager.boundingRect(forGlyphRange: glyphRange, in: textContainer)
            boundingRect = boundingRect.insetBy(dx: -6, dy: -6)
            guard boundingRect.contains(location) else { return }

            DispatchQueue.main.async {
                if !textView.isFirstResponder {
                    textView.becomeFirstResponder()
                }
                textView.selectedRange = targetRange
            }
        }
    }
}
