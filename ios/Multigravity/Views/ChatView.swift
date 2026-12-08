import SwiftUI
import PhotosUI
import AVFoundation

public struct ChatView: View {
    @Environment(\.dismiss) var dismiss
    @Environment(\.scenePhase) var scenePhase
    @State var viewModel: ChatViewModel
    @Environment(\.isSplitDetail) var isSplitDetail
    @Environment(\.horizontalSizeClass) var horizontalSizeClass
    @State var isInputFocused: Bool = false
    @State var isInputExpanded: Bool = false
    @State var hasInitiallyAligned = false
    /// 进入子代理等子页面再返回时，保持原滚动位置，不重新对齐到底部。
    @State var preserveScrollOnReturn = false
    @State var scrollHUD: ChatScrollHUDState
    @State var currentViewportHeight: CGFloat = 0
    /// 锁定当前会话列表容器类型（VStack vs LazyVStack），避免流式跨过阈值瞬间整棵子树与 WKWebView 被销毁重建。
    @State var useLazyMessagesStack = false
    /// 区分首进 `.task` 与子页面返回触发的 `.onAppear`，避免首进时与 `resumeActiveSession()` 重复拉取和重连流。
    @State var hasStartedInitialTask = false
    @State var showCameraPicker = false
    @State var showDocumentScanner = false
    @State var showCameraUnavailableAlert = false
    @State var showCameraPermissionAlert = false
    @State var showMicrophonePermissionAlert = false
    @State var showOtherSessionRecordingAlert = false
    @State var showSendQueuedNowConfirmAlert = false
    @State var queuedItemToSendNow: QueuedMessageItem? = nil
    @ObservedObject var audioRecorder = AudioRecorderManager.shared
    @ObservedObject var voiceCall = VoiceCallManager.shared
    @ObservedObject var uiPrefs = OnyxUIPrefs.shared
    @State var dictationManager = AudioDictationManager()
    @State var narrationPlayer = NarrationAudioPlayer()
    @State var showVoiceTroubleshootBubble = false
    @State var previewDraftGallery: ImageGalleryData? = nil
    @State var showAttachmentSheet = false
    @State var showNavigatorSheet = false
    @State var showMcpSkillsSheet = false
    @State var showActiveTasksPage = false
    @State var mcpSkillsInitialTabOverride: McpSkillsSheet.Tab? = nil
    @State var showSwarmPage = false
    @State var showContextAuditSheet = false
    @State var showErrorTroubleshootSheet = false
    @State var showWorkflowTemplateSheet = false
    @State var showDraftWorkspaceSwitcher = false
    @State var showAutoPermissionConfirm = false
    @State var pendingForkStepIndex: Int? = nil
    @State var workflowSheetStartInEditMode = false
    @State var modelPickerState = ModelSlidePickerState()
    @State var permissionPickerState = PermissionSlidePickerState()
    @State var workflowPickerState = WorkflowSlidePickerState()
    @State var commitPickerState = CommitSlidePickerState()
    @State var selectedSubagentDetail: SubagentItem? = nil
    @State var btwSheetPresentation: BtwSheetPresentation? = nil
    @State var showSharedBranchContext: Bool = false
    @State var selectedGitHubPRItem: IdentifiableURL? = nil
    @State var isSlashPickerDismissed: Bool = false
    @State var highlightedTurnMessageId: String? = nil
    @State var targetScrollTurnId: String? = nil
    @State var jumpingToTurnIndex: Int? = nil
    @State var jumpTransitionDimmed: Bool = false
    @State var activeTurnJumpTask: Task<Void, Never>? = nil
    @State var chatAreaHeight: CGFloat = 0
    @State var inputBarRowWidth: CGFloat = 0
    @State var outerBottomSafeArea: CGFloat = 0
    @State var isDockedKeyboardVisible: Bool = false
    let shouldAutoFocus: Bool
    let initialConversation: ConversationItem?
    let initialStatus: ConversationItem.ConversationStatus?
    /// 进入会话瞬间锁存的内存级阅读位置书签（用 @State 锁定本次挂载周期，防止父视图重绘覆盖）。
    @State var entryBookmark: ChatScrollBookmark?
    /// 区分真正的新挂载与父视图重绘/子页面返回（防止在 ChatView.init 中误重置正在活跃的 scrollHUD）。
    @State var hasMountedScrollSession: Bool
    let sessionStore: ChatSessionStore
    let sessionKey: String
    let restoredFromSessionStore: Bool
    let initialLaunchAction: HomeScreenQuickAction.ChatLaunchAction?
    let onConsumeLaunchAction: (() -> Void)?
    @State var initialLoadCompletedTick: Int = 0
    @State var hasAutoFocused = false
    @State var initialKeyboardLatch: Bool
    @State var hasConsumedLaunchAction = false
    @State var shouldFocusInputAfterCaptureDismiss = false
    @State var isViewAppeared = false
    @State var autoFocusTask: Task<Void, Never>? = nil
    @State var pendingLaunchActionTask: Task<Void, Never>? = nil
    @State var shownModelTipThisVisit = false
    @State var showToolsPermissionTip = false
    @State var toolsPermissionTipTask: Task<Void, Never>? = nil
    @State var copyToastMessage: String? = nil
    @State var copyToastTask: Task<Void, Never>? = nil
    @State var quickBranches: [String] = []
    @State var isLoadingQuickBranches: Bool = false
    @State var showNewBranchAlert: Bool = false
    @State var newBranchDraftName: String = ""
    @State var isHeaderTrayExpanded: Bool = false
    
    var hasPendingInitialLaunchAction: Bool {
        initialLaunchAction != nil && !hasConsumedLaunchAction
    }
    
    public init(
        conversation: ConversationItem,
        isNewConversation: Bool = false,
        sessionStore: ChatSessionStore? = nil,
        initialLaunchAction: HomeScreenQuickAction.ChatLaunchAction? = nil,
        onConsumeLaunchAction: (() -> Void)? = nil
    ) {
        let resolvedStore = sessionStore ?? ChatSessionStore.shared
        self.initialConversation = conversation
        self.initialStatus = conversation.status
        let resolvedBookmark: ChatScrollBookmark? = (!conversation.isDraft && !conversation.id.isEmpty)
            ? ChatScrollBookmarkStore.shared.bookmark(for: conversation.id)
            : nil
        _entryBookmark = State(initialValue: resolvedBookmark)
        self.sessionStore = resolvedStore
        self.sessionKey = conversation.id
        self.initialLaunchAction = initialLaunchAction
        self.onConsumeLaunchAction = onConsumeLaunchAction

        if let retained = resolvedStore.peek(sessionKey: conversation.id) {
            // 纯只读 peek：严禁在 ChatView.init 中修改 retained.scrollHUD，
            // 避免父视图 ConversationListView 重绘触发 init 时破坏当前活跃会话的滚动状态。
            self.restoredFromSessionStore = true
            self.shouldAutoFocus = false
            _initialKeyboardLatch = State(initialValue: false)
            _hasMountedScrollSession = State(initialValue: false)
            _viewModel = State(initialValue: retained.viewModel)
            _scrollHUD = State(initialValue: retained.scrollHUD)
            _hasInitiallyAligned = State(initialValue: false)
            _useLazyMessagesStack = State(initialValue: Self.shouldUseLazyStack(for: retained.viewModel.messages))
            return
        }

        self.restoredFromSessionStore = false
        let initialHUD = ChatScrollHUDState()
        initialHUD.prepareForFreshVisit(bookmark: resolvedBookmark)
        _hasMountedScrollSession = State(initialValue: true)
        _scrollHUD = State(initialValue: initialHUD)
        if conversation.isDraft {
            self.shouldAutoFocus = true
            _initialKeyboardLatch = State(initialValue: initialLaunchAction == nil)
            if let draftSession = CacheManager.shared.getLocalDraftSession(id: conversation.id) {
                // 内存图片已由 getLocalDraftSession 同步附带；磁盘草稿图片延后由 restoreDraftsIfNeeded 异步加载，避免推入动画首帧主线程磁盘 I/O
                _viewModel = State(initialValue: ChatViewModel(draftSession: draftSession))
            } else if let project = conversation.draftProject {
                let session = LocalDraftSession(
                    id: conversation.id,
                    project: project,
                    draftText: CacheManager.shared.getDraft(for: conversation.id)
                )
                _viewModel = State(initialValue: ChatViewModel(draftSession: session))
            } else {
                let isNewOrEmpty = isNewConversation || conversation.stepCount == 0
                let vm = ChatViewModel(
                    cascadeId: conversation.id,
                    initialTitle: conversation.title,
                    workspaceName: conversation.workspaceName,
                    isScheduledTask: conversation.isScheduledTask,
                    isNewConversation: isNewOrEmpty,
                    isUnread: conversation.isUnread,
                    conversationStatus: conversation.status
                )
                _viewModel = State(initialValue: vm)
                _useLazyMessagesStack = State(initialValue: Self.shouldUseLazyStack(for: vm.messages))
            }
        } else {
            let isNewOrEmpty = isNewConversation || conversation.stepCount == 0
            self.shouldAutoFocus = isNewOrEmpty
            _initialKeyboardLatch = State(initialValue: isNewOrEmpty && initialLaunchAction == nil)
            let seededBranchOrigin: SideQuestionOrigin? = {
                guard let parentId = conversation.branchParentId, !parentId.isEmpty else { return nil }
                return SideQuestionOrigin(
                    parentCascadeId: parentId,
                    parentTitle: conversation.branchParentTitle,
                    forkStepIndex: conversation.forkStepIndex ?? 0,
                    forkTurnNumber: nil,
                    isSideQuestion: conversation.isSideQuestion
                )
            }()
            let vm = ChatViewModel(
                cascadeId: conversation.id,
                initialTitle: conversation.title,
                workspaceName: conversation.workspaceName,
                isScheduledTask: conversation.isScheduledTask,
                isNewConversation: isNewOrEmpty,
                isUnread: conversation.isUnread,
                conversationStatus: conversation.status,
                initialBranchOrigin: seededBranchOrigin
            )
            _viewModel = State(initialValue: vm)
            _useLazyMessagesStack = State(initialValue: Self.shouldUseLazyStack(for: vm.messages))
        }
    }

    /// 根据实际渲染消息数与正文字符数判定是否启用 LazyVStack：
    /// 折叠态工具批次在 AccordionRevealContainer 下为 O(1) 单行视图，不再因 toolCount 误切 LazyVStack；
    /// 中短会话与常规尾窗（15 条）保持确定性零估算误差的 VStack，仅超长历史启用 LazyVStack。
    static func shouldUseLazyStack(for messages: [ChatMessage]) -> Bool {
        if messages.count > 80 {
            return true
        }
        var totalChars = 0
        for msg in messages {
            totalChars += msg.content.count
            if totalChars > 60_000 {
                return true
            }
        }
        return false
    }
    
    public init(draftSession: LocalDraftSession, sessionStore: ChatSessionStore? = nil) {
        let resolvedStore = sessionStore ?? ChatSessionStore.shared
        self.initialConversation = nil
        self.initialStatus = nil
        _entryBookmark = State(initialValue: nil)
        self.sessionStore = resolvedStore
        self.sessionKey = draftSession.id
        self.initialLaunchAction = nil
        self.onConsumeLaunchAction = nil
        if let retained = resolvedStore.peek(sessionKey: draftSession.id) {
            self.restoredFromSessionStore = true
            self.shouldAutoFocus = false
            _initialKeyboardLatch = State(initialValue: false)
            _hasMountedScrollSession = State(initialValue: false)
            _viewModel = State(initialValue: retained.viewModel)
            _scrollHUD = State(initialValue: retained.scrollHUD)
            _hasInitiallyAligned = State(initialValue: false)
        } else {
            self.restoredFromSessionStore = false
            self.shouldAutoFocus = true
            _initialKeyboardLatch = State(initialValue: true)
            let initialHUD = ChatScrollHUDState()
            initialHUD.prepareForFreshVisit(bookmark: nil)
            _hasMountedScrollSession = State(initialValue: true)
            _scrollHUD = State(initialValue: initialHUD)
            _viewModel = State(initialValue: ChatViewModel(
                draftSession: draftSession
            ))
        }
    }
    
    public init(draftProject: ProjectItem, sessionStore: ChatSessionStore? = nil) {
        let resolvedStore = sessionStore ?? ChatSessionStore.shared
        self.initialConversation = nil
        self.initialStatus = nil
        _entryBookmark = State(initialValue: nil)
        self.sessionStore = resolvedStore
        self.sessionKey = ""
        self.restoredFromSessionStore = false
        self.initialLaunchAction = nil
        self.onConsumeLaunchAction = nil
        self.shouldAutoFocus = true
        _initialKeyboardLatch = State(initialValue: true)
        let initialHUD = ChatScrollHUDState()
        initialHUD.prepareForFreshVisit(bookmark: nil)
        _hasMountedScrollSession = State(initialValue: true)
        _scrollHUD = State(initialValue: initialHUD)
        _viewModel = State(initialValue: ChatViewModel(
            draftProject: draftProject
        ))
    }
    
    public var body: some View {
        applyPresentationModifiers(
            applyLifecycleModifiers(rootChatLayout)
        )
    }

    var chatBottomPadding: CGFloat {
        ChatBottomBarLayout.bottomPadding(
            outerBottomSafeArea: outerBottomSafeArea,
            isDockedKeyboardVisible: isDockedKeyboardVisible
        )
    }

    @ViewBuilder
    private var rootChatLayout: some View {
        ZStack(alignment: .top) {
            Color.clear
                .allowsHitTesting(false)
                .onGeometryChange(for: CGFloat.self) { proxy in
                    proxy.safeAreaInsets.bottom.rounded()
                } action: { newInset in
                    if abs(outerBottomSafeArea - newInset) > 0.5 {
                        outerBottomSafeArea = newInset
                    }
                }

            VStack(spacing: 0) {
                if !isSplitDetail {
                    mobileSolidCollapsibleHeader
                        .zIndex(50)
                }
                ZStack(alignment: .bottom) {
                    VStack(spacing: 0) {
                        if let brief = viewModel.swarmBrief, brief.active {
                            SwarmBannerView(brief: brief) {
                                isInputFocused = false
                                showSwarmPage = true
                            }
                            .padding(.horizontal, 16)
                            .padding(.vertical, 6)
                        }
                        contentArea
                        errorBanner
                        floatingCards
                            .readableChatWidth(horizontalSizeClass == .regular)
                            .layoutPriority(showVoiceTroubleshootBubble && !voiceCall.isInCall ? 1 : 0)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .clipped()
                    
                    if !isInputExpanded {
                        floatingSlashCommandPopup
                            .readableChatWidth(horizontalSizeClass == .regular)
                        
                        floatingMentionPopup
                            .readableChatWidth(horizontalSizeClass == .regular)
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .onGeometryChange(for: CGFloat.self) { proxy in
                    proxy.size.height
                } action: { newHeight in
                    if newHeight > 0, abs(chatAreaHeight - newHeight) > 1 {
                        chatAreaHeight = newHeight
                    }
                }
                if viewModel.isSubagentSession || initialConversation?.isSubagent == true {
                    SubagentReadOnlyBar(
                        role: viewModel.subagentRole,
                        isRunning: viewModel.isRunning,
                        canStop: GatewayCompatStore.shared.isAvailable(GatewayFeature.subagents),
                        bottomPadding: chatBottomPadding,
                        onStop: {
                            let me = SubagentItem(conversationId: viewModel.cascadeId, status: "running")
                            Task { await viewModel.stopSubagent(me) }
                        }
                    )
                } else {
                    inputBar
                }
            }
            .background(OnyxTheme.surface.ignoresSafeArea())
            .ignoresSafeArea(.container, edges: .bottom)
            .coordinateSpace(name: "chatRoot")
            .onGeometryChange(for: CGSize.self) { proxy in
                proxy.size
            } action: { newSize in
                if modelPickerState.containerSize != newSize {
                    modelPickerState.containerSize = newSize
                }
                if permissionPickerState.containerSize != newSize {
                    permissionPickerState.containerSize = newSize
                }
                if workflowPickerState.containerSize != newSize {
                    workflowPickerState.containerSize = newSize
                }
                if commitPickerState.containerSize != newSize {
                    commitPickerState.containerSize = newSize
                }
            }
            .overlay {
                ModelPopoverPickerOverlay(
                    state: modelPickerState,
                    isRunning: viewModel.isRunning,
                    onSelectModel: { modelId in
                        withAnimation(.easeInOut(duration: 0.15)) {
                            viewModel.selectModel(modelId)
                        }
                    },
                    onOpenQuota: {
                        NotificationCenter.default.post(name: .openAccountQuotaSheet, object: nil)
                    }
                )
                PermissionSlidePickerOverlay(state: permissionPickerState, isRunning: viewModel.isRunning) { chosen in
                    markChatToolsPermissionTipSeen()
                    Task {
                        await viewModel.updateConversationPermissionMode(chosen, triggerHaptic: false)
                    }
                }
                WorkflowSlidePickerOverlay(
                    state: workflowPickerState,
                    onSelectTemplate: { templatePrompt in
                        viewModel.applyWorkflowTemplate(templatePrompt)
                        isInputFocused = true
                    },
                    onOpenSetup: {
                        isInputFocused = false
                        workflowSheetStartInEditMode = true
                        showWorkflowTemplateSheet = true
                    }
                )
                CommitSlidePickerOverlay(
                    state: commitPickerState,
                    onSelect: { action in
                        viewModel.inputText = action
                        isInputFocused = true
                    }
                )
            }
            .overlay(alignment: .topTrailing) {
                if showToolsPermissionTip {
                    let tipMaxW = modelPickerState.containerSize.width > 0
                        ? min(280, max(180, modelPickerState.containerSize.width - 28))
                        : 280
                    DiscoveryTooltipBubbleView(
                        icon: "hand.tap.fill",
                        text: String(localized: "长按可快切 Agent 权限"),
                        arrowEdge: .top,
                        arrowHorizontalAlignment: .trailing,
                        arrowHorizontalInset: 14,
                        maxWidth: tipMaxW,
                        onDismiss: dismissToolsPermissionTip
                    )
                    .padding(.top, isSplitDetail ? 4 : 48)
                    .padding(.trailing, 14)
                    .transition(.asymmetric(
                        insertion: .scale(scale: 0.88, anchor: .topTrailing).combined(with: .opacity),
                        removal: .opacity
                    ))
                    .zIndex(450)
                }
            }

            if isInputExpanded {
                expandedComposerOverlay
                    .transition(.opacity.combined(with: .move(edge: .bottom)))
                    .zIndex(420)
            }

            if let toastText = copyToastMessage {
                HStack(spacing: 6) {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(OnyxTheme.success)
                    Text(toastText)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(OnyxTheme.ink)
                        .lineLimit(1)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .background(OnyxTheme.elevated, in: uiPrefs.fieldShape)
                .overlay(
                    uiPrefs.fieldShape
                        .stroke(OnyxTheme.cardEdge, lineWidth: 0.75)
                )
                .shadow(color: Color.black.opacity(0.08), radius: 8, x: 0, y: 3)
                .padding(.top, isSplitDetail ? 10 : 52)
                .allowsHitTesting(false)
                .transition(.move(edge: .top).combined(with: .opacity))
                .zIndex(600)
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.85), value: copyToastMessage)
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
            let docked = ChatBottomBarLayout.isKeyboardDocked(from: notif)
            if isDockedKeyboardVisible != docked {
                isDockedKeyboardVisible = docked
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
            if isDockedKeyboardVisible {
                isDockedKeyboardVisible = false
            }
        }
        .onChange(of: modelPickerState.isPresented) { _, presented in
            if presented {
                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                if commitPickerState.isPresented { commitPickerState.dismiss() }
            }
        }
        .onChange(of: permissionPickerState.isPresented) { _, presented in
            if presented {
                if modelPickerState.isPresented { modelPickerState.dismiss() }
                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                if commitPickerState.isPresented { commitPickerState.dismiss() }
            }
        }
        .onChange(of: workflowPickerState.isPresented) { _, presented in
            if presented {
                if modelPickerState.isPresented { modelPickerState.dismiss() }
                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                if commitPickerState.isPresented { commitPickerState.dismiss() }
            }
        }
        .onChange(of: commitPickerState.isPresented) { _, presented in
            if presented {
                if modelPickerState.isPresented { modelPickerState.dismiss() }
                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
            }
        }
        .navigationTitle(viewModel.currentTitle)
        .navigationBarTitleDisplayMode(.inline)
        .navigationBarBackButtonHidden(true)
        .toolbar(isSplitDetail ? .visible : .hidden, for: .navigationBar)
        .toolbarBackground(OnyxTheme.surface, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .toolbar {
            chatToolbarContent
        }
        .alert(String(localized: "新建并切换 Git 分支"), isPresented: $showNewBranchAlert) {
            TextField(String(localized: "输入新分支名称"), text: $newBranchDraftName)
            Button(String(localized: "取消"), role: .cancel) {
                newBranchDraftName = ""
            }
            Button(String(localized: "创建并切换")) {
                let target = newBranchDraftName.trimmingCharacters(in: .whitespacesAndNewlines)
                newBranchDraftName = ""
                if !target.isEmpty {
                    checkoutQuickBranch(target, create: true)
                }
            }
        }
    }

    func showBriefBannerToast(_ text: String) {
        copyToastTask?.cancel()
        withAnimation(.spring(response: 0.25, dampingFraction: 0.85)) {
            copyToastMessage = text
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.easeOut(duration: 0.2)) {
                    copyToastMessage = nil
                }
            }
        }
    }

    func refreshQuickBranches() {
        guard !viewModel.isDraftConversation, !viewModel.cascadeId.isEmpty, let url = AppSettings.shared.gatewayURL else { return }
        guard !isLoadingQuickBranches else { return }
        isLoadingQuickBranches = true
        Task {
            defer { Task { @MainActor in isLoadingQuickBranches = false } }
            if let resp = try? await APIClient.shared.gitListBranches(cascadeId: viewModel.cascadeId, baseURL: url) {
                await MainActor.run {
                    quickBranches = resp.branches ?? []
                }
            }
        }
    }

    func checkoutQuickBranch(_ branch: String, create: Bool) {
        guard !viewModel.isDraftConversation, !viewModel.cascadeId.isEmpty, let url = AppSettings.shared.gatewayURL else { return }
        Task {
            do {
                try await APIClient.shared.gitCheckoutBranch(
                    cascadeId: viewModel.cascadeId,
                    branch: branch,
                    create: create,
                    baseURL: url
                )
                await viewModel.refreshActionAvailability()
                await MainActor.run {
                    showBriefBannerToast(String(localized: "已切换至分支 \(branch)"))
                }
                refreshQuickBranches()
            } catch {
                await MainActor.run {
                    showBriefBannerToast(error.localizedDescription)
                }
            }
        }
    }

    // MARK: - 移动端窄屏实底无模糊可折叠顶栏 (< 项目名称 / 对话标题  ⌄)

    private var headerWorkspaceDisplayName: String? {
        let ws = viewModel.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        if !ws.isEmpty && ws.lowercased() != "chat" {
            return ws
        }
        return nil
    }

    private var hasHeaderContextWarning: Bool {
        guard let meter = viewModel.contextMeter else { return false }
        let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
        let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
        return meter.isOverflow == true
            || meter.percentage >= 70
            || meter.hasCacheWarning(isRunning: isRunning, hasPendingInteraction: hasPending)
    }

    private var hasHeaderTrayAttention: Bool {
        viewModel.hasSessionChanges
            || viewModel.hasUncommittedFiles
            || viewModel.hasAnyBackgroundTasks
            || viewModel.isSwarmActive
            || hasHeaderContextWarning
    }

    private var isHeaderTrayWarningTone: Bool {
        viewModel.hasUncommittedFiles
            || hasHeaderContextWarning
            || viewModel.effectiveConversationPermissionMode == "turbo"
    }

    /// 100% 不透明实底可折叠顶栏（非分栏窄屏）：彻底物理隔离顶部安全区与滚动内容，杜绝毛玻璃模糊与边缘羽化。
    private var mobileSolidCollapsibleHeader: some View {
        VStack(spacing: 0) {
            // 1. 极简主行（44pt 纯实底）：左 `<` + 中宽幅单行 `项目名称 / 对话标题` + 右唯一 `⌄`
            HStack(spacing: 4) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    dismiss()
                } label: {
                    Image(systemName: "chevron.left")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundColor(OnyxTheme.ink)
                        .frame(width: 40, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "返回"))

                mobileHeaderBreadcrumbTitle
                    .frame(maxWidth: .infinity, alignment: .leading)

                ActiveTasksHeaderPillView(
                    taskCount: viewModel.runningTasks.count,
                    subagentCount: viewModel.isSubagentSession ? 0 : viewModel.subagents.filter(\.isRunning).count,
                    compact: true
                ) {
                    isInputFocused = false
                    isHeaderTrayExpanded = false
                    showActiveTasksPage = true
                }

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.spring(response: 0.26, dampingFraction: 0.88)) {
                        isHeaderTrayExpanded.toggle()
                    }
                } label: {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .rotationEffect(.degrees(isHeaderTrayExpanded ? 180 : 0))
                        .frame(width: 40, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(isHeaderTrayExpanded ? String(localized: "收起操作栏") : String(localized: "展开操作栏"))
            }
            .padding(.horizontal, 4)
            .frame(height: 44)
            .background(
                OnyxTheme.surface
                    .ignoresSafeArea(.container, edges: .top)
            )

            Rectangle()
                .fill(OnyxTheme.border)
                .frame(height: 0.5)

            // 2. 平滑展开次级操作行（紧凑 38pt 实底浅灰，单行横向可滚动）
            VStack(spacing: 0) {
                if isHeaderTrayExpanded {
                    mobileHeaderActionTray
                        .transition(.move(edge: .top).combined(with: .opacity))
                }
            }
            .clipped()
        }
    }

    @ViewBuilder
    private var mobileHeaderBreadcrumbTitle: some View {
        let canOpenOutline = viewModel.turns.count >= 2
        let titleContent = HStack(spacing: 5) {
            if let ws = headerWorkspaceDisplayName {
                Text(ws)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .layoutPriority(0)
                Text("/")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                    .fixedSize()
            }
            Text(viewModel.currentTitle)
                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1)
                .truncationMode(.tail)
                .layoutPriority(1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .frame(height: 44)
        .contentShape(Rectangle())

        if canOpenOutline {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                showNavigatorSheet = true
            } label: {
                titleContent
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "\(viewModel.currentTitle)，共 \(viewModel.turns.count) 轮，点击打开大纲"))
        } else {
            titleContent
        }
    }

    private var mobileHeaderActionTray: some View {
        let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
        let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
        let hasGitEntry = !viewModel.isDraftConversation && (
            viewModel.hasGitChanges ||
            viewModel.hasUncommittedFiles ||
            !(viewModel.gitBranch ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        )
        let isTurboPermission = viewModel.effectiveConversationPermissionMode == "turbo"
        let trayMinWidth = max(0, modelPickerState.containerSize.width - 24)

        return VStack(spacing: 0) {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    // 1. 上下文进度圆环胶囊
                    if let meter = viewModel.contextMeter,
                       !viewModel.isDraftConversation || meter.percentage > 0 {
                        ContextRingCapsuleView(
                            meter: meter,
                            isRunning: isRunning,
                            hasPendingInteraction: hasPending
                        ) {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showContextAuditSheet = true
                        }
                    }

                    // 2. 旁路回主会话 / 轮次大纲胶囊
                    ChatHeaderTurnTrayPill(
                        viewModel: viewModel,
                        scrollHUD: scrollHUD,
                        onOpenNavigator: {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showNavigatorSheet = true
                        }
                    )

                    // 3. 活跃蜂群入口
                    if let brief = viewModel.swarmBrief, brief.active {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isInputFocused = false
                            isHeaderTrayExpanded = false
                            showSwarmPage = true
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "point.3.connected.trianglepath.dotted")
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundColor(OnyxTheme.ink)
                                Circle()
                                    .fill(brief.workingCount > 0 ? OnyxTheme.primary : OnyxTheme.success)
                                    .frame(width: 5.5, height: 5.5)
                                Text(brief.totalMembers > 0 ? "\(brief.workingCount)/\(brief.totalMembers)" : String(localized: "蜂群"))
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold).monospacedDigit())
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .lineLimit(1)
                            }
                            .fixedSize(horizontal: true, vertical: false)
                            .padding(.horizontal, 9)
                            .frame(height: 26)
                            .background(OnyxTheme.surface)
                            .clipShape(uiPrefs.fieldShape)
                            .overlay(uiPrefs.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "打开蜂群协同视图"))
                    }

                    Spacer(minLength: 8)

                    // 4. 本会话改动 (Changes)
                    if viewModel.hasSessionChanges {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            viewModel.openChangesSheet()
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "doc.text.magnifyingglass")
                                    .font(.system(size: 14, weight: .medium))
                                Circle()
                                    .fill(OnyxTheme.primary)
                                    .frame(width: 5, height: 5)
                            }
                            .foregroundColor(OnyxTheme.inkSecondary)
                            .padding(.horizontal, 7)
                            .frame(height: 28)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "查看本会话改动"))
                    }

                    // 5. Git 状态 / 提交
                    if hasGitEntry {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            viewModel.openGitSheet()
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 14, weight: .medium))
                                if viewModel.uncommittedFileCount > 0 {
                                    Text("\(viewModel.uncommittedFileCount)")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold).monospacedDigit())
                                }
                            }
                            .foregroundColor(viewModel.hasUncommittedFiles ? OnyxTheme.ink : OnyxTheme.inkSecondary)
                            .padding(.horizontal, 7)
                            .frame(height: 28)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "打开 Git 状态与提交"))
                    }

                    // 6. 工具与任务看板
                    Button {
                        dismissToolsPermissionTip()
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showMcpSkillsSheet = true
                    } label: {
                        ZStack(alignment: .topTrailing) {
                            Image(systemName: viewModel.hasAnyBackgroundTasks ? "terminal" : "wrench.and.screwdriver")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(isTurboPermission ? OnyxTheme.warning : OnyxTheme.inkSecondary)
                                .frame(width: 30, height: 28)
                            if viewModel.hasAnyBackgroundTasks {
                                Circle()
                                    .fill(OnyxTheme.primary)
                                    .frame(width: 5, height: 5)
                                    .offset(x: -3, y: 4)
                            }
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(viewModel.hasAnyBackgroundTasks ? String(localized: "打开后台任务与工具看板") : String(localized: "打开工具与任务看板"))

                    // 7. 审核模式 / 更多操作菜单
                    Menu {
                        chatActionOverflowMenuContent
                    } label: {
                        Image(systemName: "ellipsis")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkSecondary)
                            .frame(width: 30, height: 28)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "更多操作与审核模式"))
                }
                .frame(minWidth: trayMinWidth)
                .padding(.horizontal, 12)
                .frame(height: 38)
            }
            .background(OnyxTheme.frame)

            Rectangle()
                .fill(OnyxTheme.border)
                .frame(height: 0.5)
        }
    }

    @ViewBuilder
    func conversationPermissionMenuContent(markTipSeen: Bool = false) -> some View {
        let curSessionMode = viewModel.effectiveConversationPermissionMode
        let hasSessionOverride = viewModel.isConversationPermissionOverridden
        let runningPermSuffix = viewModel.isRunning ? String(localized: " · 下轮生效") : ""
        let globalCompact = PermissionStateResponse.compactChipLabel(forMode: viewModel.permissionState.effectiveGlobalMode)

        Section(String(localized: "当前对话审核模式 (\(viewModel.conversationPermissionCompactLabel))\(runningPermSuffix)")) {
            Button {
                if markTipSeen { markChatToolsPermissionTipSeen() }
                Task { await viewModel.updateConversationPermissionMode("inherit", triggerHaptic: true) }
            } label: {
                Label(
                    String(localized: "跟随全局默认 (\(globalCompact))"),
                    systemImage: !hasSessionOverride ? "checkmark" : "arrow.triangle.branch"
                )
            }
            Button {
                if markTipSeen { markChatToolsPermissionTipSeen() }
                Task { await viewModel.updateConversationPermissionMode("strict", triggerHaptic: true) }
            } label: {
                Label(String(localized: "严格审批"), systemImage: (hasSessionOverride && curSessionMode == "strict") ? "checkmark" : "lock.shield")
            }
            Button {
                if markTipSeen { markChatToolsPermissionTipSeen() }
                Task { await viewModel.updateConversationPermissionMode("default", triggerHaptic: true) }
            } label: {
                Label(String(localized: "默认沙箱"), systemImage: (hasSessionOverride && curSessionMode == "default") ? "checkmark" : "shield.lefthalf.filled")
            }
            Button {
                if markTipSeen { markChatToolsPermissionTipSeen() }
                Task { await viewModel.updateConversationPermissionMode("auto", triggerHaptic: true) }
            } label: {
                Label(String(localized: "智能自动 (沙箱)"), systemImage: (hasSessionOverride && curSessionMode == "auto") ? "checkmark" : "sparkles")
            }
            Button {
                if markTipSeen { markChatToolsPermissionTipSeen() }
                if curSessionMode == "turbo" {
                    Task { await viewModel.updateConversationPermissionMode("turbo", triggerHaptic: true) }
                } else {
                    showAutoPermissionConfirm = true
                }
            } label: {
                Label(String(localized: "全自动 (无沙箱)"), systemImage: (hasSessionOverride && curSessionMode == "turbo") ? "checkmark" : "bolt.shield")
            }
        }
    }

    @ViewBuilder
    private var chatActionOverflowMenuContent: some View {
        conversationPermissionMenuContent(markTipSeen: true)
        Divider()
        if viewModel.hasSessionChanges {
            Button {
                viewModel.openChangesSheet()
            } label: {
                Label(String(localized: "查看本会话改动"), systemImage: "doc.text.magnifyingglass")
            }
        }
        if viewModel.hasGitChanges || viewModel.hasUncommittedFiles {
            Button {
                viewModel.openGitSheet()
            } label: {
                Label(String(localized: "Git 提交与状态"), systemImage: "arrow.triangle.branch")
            }
        }
        Button {
            markChatToolsPermissionTipSeen()
            btwSheetPresentation = BtwSheetPresentation()
        } label: {
            Label("旁路快问", systemImage: "questionmark.bubble")
        }
        if !viewModel.isDraftConversation && !viewModel.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            Button {
                markChatToolsPermissionTipSeen()
                copyCurrentCascadeId()
            } label: {
                Label("复制会话 ID", systemImage: "doc.on.doc")
            }
        }
        Button {
            markChatToolsPermissionTipSeen()
            showMcpSkillsSheet = true
        } label: {
            Label("打开工具与任务看板", systemImage: "wrench.and.screwdriver")
        }
    }

    @ToolbarContentBuilder
    private var chatToolbarContent: some ToolbarContent {
        if isSplitDetail {
            ToolbarItem(placement: .principal) {
                ChatToolbarPrincipalView(
                    viewModel: viewModel,
                    scrollHUD: scrollHUD,
                    onOpenNavigator: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showNavigatorSheet = true
                    },
                    onOpenContextAudit: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showContextAuditSheet = true
                    }
                )
            }

            ToolbarItem(placement: .topBarTrailing) {
                let isTurboPermission = viewModel.effectiveConversationPermissionMode == "turbo"
                HStack(spacing: 10) {
                    ActiveTasksHeaderPillView(
                        taskCount: viewModel.runningTasks.count,
                        subagentCount: viewModel.isSubagentSession ? 0 : viewModel.subagents.filter(\.isRunning).count,
                        compact: false
                    ) {
                        isInputFocused = false
                        showActiveTasksPage = true
                    }
                    if let brief = viewModel.swarmBrief, brief.active {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isInputFocused = false
                            showSwarmPage = true
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "point.3.connected.trianglepath.dotted")
                                    .font(.system(size: 13, weight: .medium))
                                if brief.totalMembers > 0 {
                                    Text("\(brief.workingCount)/\(brief.totalMembers)")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold).monospacedDigit())
                                }
                            }
                            .foregroundColor(OnyxTheme.inkSecondary)
                        }
                        .accessibilityLabel(String(localized: "打开蜂群协同视图"))
                    }
                    if viewModel.hasSessionChanges {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            viewModel.openChangesSheet()
                        } label: {
                            Image(systemName: "doc.text.magnifyingglass")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                        }
                        .accessibilityLabel(String(localized: "查看本会话改动"))
                    }
                    if viewModel.hasGitChanges || viewModel.hasUncommittedFiles {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            viewModel.openGitSheet()
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 14, weight: .medium))
                                if viewModel.uncommittedFileCount > 0 {
                                    Text("\(viewModel.uncommittedFileCount)")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold).monospacedDigit())
                                }
                            }
                            .foregroundColor(OnyxTheme.inkSecondary)
                        }
                        .accessibilityLabel(String(localized: "打开 Git 状态与提交"))
                    }
                    Menu {
                        chatActionOverflowMenuContent
                    } label: {
                        let iconName: String = {
                            if viewModel.hasAnyBackgroundTasks { return "terminal" }
                            return isTurboPermission ? "bolt.shield.fill" : "wrench.and.screwdriver"
                        }()
                        Image(systemName: iconName)
                            .font(.system(size: 14, weight: .medium))
                            .foregroundColor(isTurboPermission ? OnyxTheme.warning : OnyxTheme.inkSecondary)
                    } primaryAction: {
                        dismissToolsPermissionTip()
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showMcpSkillsSheet = true
                    }
                    .accessibilityLabel(viewModel.hasAnyBackgroundTasks ? String(localized: "打开后台任务与工具看板") : String(localized: "打开已连接工具与技能看板"))
                    .accessibilityValue(viewModel.conversationPermissionLabel)
                    .accessibilityHint(String(localized: "短按打开工具与任务看板，长按切换当前对话审核模式"))
                }
            }
        }
    }

    private func copyCurrentCascadeId() {
        let cid = viewModel.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !viewModel.isDraftConversation, !cid.isEmpty else { return }
        UIPasteboard.general.string = cid
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        copyToastTask?.cancel()
        withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
            copyToastMessage = String(localized: "已复制会话 ID")
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: 1_600_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                    copyToastMessage = nil
                }
            }
        }
    }

    func ensureFreshVisitPrepared() {
        guard !hasMountedScrollSession else { return }
        hasMountedScrollSession = true
        scrollHUD.prepareForFreshVisit(bookmark: entryBookmark)
    }

    private func runInitialChatTask() async {
        ensureFreshVisitPrepared()
        hasStartedInitialTask = true
        ChatViewModel.activeCascadeId = viewModel.cascadeId
        if restoredFromSessionStore && (!viewModel.messages.isEmpty || viewModel.isDraftConversation) {
            // Re-attached after a live container resize or quick re-entry:
            // keep live stream intact and let unified one-shot alignment commit once for the new ScrollView.
            if !viewModel.isDraftConversation && !viewModel.messages.isEmpty {
                initialLoadCompletedTick &+= 1
            } else {
                scrollHUD.finishEntryPhase()
            }
            viewModel.connectStream()
            Task { await viewModel.refreshPermissionSettings() }
            return
        }
        // 新建本地草稿页：让路给 350ms 导航横向推入动画，落定后再并发拉取模型/模板/权限/信任状态，避免推入中途主线程布局抖动。
        if viewModel.isDraftConversation {
            try? await Task.sleep(nanoseconds: 420_000_000)
            guard !Task.isCancelled else { return }
        }
        if let url = AppSettings.shared.serverURL {
            Task { @MainActor in
                await ModelCatalogStore.shared.refreshIfNeeded(settings: AppSettings.shared, baseURL: url)
                if !viewModel.isDraftConversation && !viewModel.hasUserManuallySelectedModel && !viewModel.hasResolvedSessionModel,
                   let desktopModel = ModelCatalogStore.shared.catalog?.desktopActiveModel,
                   !desktopModel.isEmpty {
                    viewModel.syncModel(from: desktopModel)
                    if let dName = ModelCatalogStore.shared.catalog?.desktopActiveModelName, !dName.isEmpty {
                        viewModel.activeModelName = dName
                    }
                }
            }
            Task {
                await WorkflowTemplateStore.shared.refresh()
            }
        }
        Task {
            await viewModel.refreshPermissionSettings()
            await viewModel.refreshProjectTrust()
        }
        await viewModel.loadMessages()
        if !viewModel.isDraftConversation && !viewModel.messages.isEmpty {
            initialLoadCompletedTick &+= 1
        } else {
            scrollHUD.finishEntryPhase()
        }
        viewModel.connectStream()
    }

    @ViewBuilder
    private func applyLifecycleModifiers<Content: View>(_ content: Content) -> some View {
        content
            .background(
                SwipeBackEnabler(
                    isDisabled: isInputExpanded || modelPickerState.isPresented || permissionPickerState.isPresented || workflowPickerState.isPresented || commitPickerState.isPresented,
                    isSplitDetail: isSplitDetail,
                    onPushTransitionComplete: {
                        handlePushTransitionComplete()
                    }
                )
            )
            .onChange(of: ShareInbox.shared.deliveryTick) { _, _ in
                consumeSharedFiles()
            }
            .onAppear {
                handleViewAppear()
            }
            .task {
                await runInitialChatTask()
            }
            .onReceive(NotificationCenter.default.publisher(for: .permissionPresetDidChange)) { notif in
                if let state = notif.object as? PermissionStateResponse {
                    if viewModel.permissionState.hasConversationOverride {
                        viewModel.permissionState = PermissionStateResponse(
                            ok: state.ok,
                            preset: viewModel.permissionState.preset,
                            mode: viewModel.permissionState.effectiveMode,
                            label: viewModel.permissionState.localizedLabel,
                            isUnlocked: viewModel.permissionState.isUnlocked,
                            globalMode: state.effectiveMode,
                            globalLabel: state.localizedLabel,
                            cascadeId: viewModel.cascadeId,
                            cascadeMode: viewModel.permissionState.cascadeMode ?? viewModel.permissionState.effectiveMode,
                            isCascadeOverride: true
                        )
                    } else {
                        viewModel.permissionState = state
                    }
                    viewModel.lastConfirmedPermissionState = viewModel.permissionState
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .btwInsertedIntoParentDraft)) { notif in
                guard let info = notif.userInfo,
                      let targetId = info["cascadeId"] as? String,
                      targetId == viewModel.cascadeId,
                      let merged = info["text"] as? String else { return }
                viewModel.inputText = merged
                viewModel.focusInputTrigger &+= 1
            }
            .onChange(of: viewModel.cascadeId) { _, _ in
                dictationManager.stop()
                showSharedBranchContext = false
                showSwarmPage = false
                showActiveTasksPage = false
                if isHeaderTrayExpanded {
                    isHeaderTrayExpanded = false
                }
                if isInputExpanded {
                    isInputExpanded = false
                }
            }
            .onChange(of: viewModel.pendingInteraction != nil) { _, hasPending in
                if hasPending {
                    if isInputExpanded {
                        isInputExpanded = false
                    }
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            }
            .onChange(of: showVoiceTroubleshootBubble) { _, showing in
                if showing {
                    if isInputExpanded {
                        isInputExpanded = false
                    }
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            }
            .onChange(of: audioRecorder.isRecording) { _, recording in
                if recording && isInputExpanded {
                    isInputExpanded = false
                }
            }
            .onChange(of: scenePhase) { _, newPhase in
                handleScenePhaseChange(newPhase)
            }
            .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
                handleAppDidBecomeActive()
            }
            .onReceive(NotificationCenter.default.publisher(for: UIApplication.didEnterBackgroundNotification)) { _ in
                handleAppDidEnterBackground()
            }
            .onReceive(NotificationCenter.default.publisher(for: .audioRecordingDidFinishFromLiveActivity)) { notif in
                handleLiveActivityRecordingFinished(notif)
            }
            .onDisappear {
                handleViewDisappear()
            }
            .onChange(of: voiceCall.callState) { _, newState in
                handleVoiceCallStateChange(newState)
            }
            .onChange(of: voiceCall.isInCall) { _, inCall in
                if inCall {
                    showVoiceTroubleshootBubble = false
                    if isInputExpanded {
                        isInputExpanded = false
                    }
                }
            }
            .onChange(of: viewModel.activeModel) { _, _ in
                if voiceCall.isInCall {
                    voiceCall.updatePlanModel(viewModel.activeModel)
                }
            }
            .environment(\.openURL, OpenURLAction { url in
                handleURLTap(url)
            })
            .environment(\.currentCascadeId, viewModel.cascadeId)
            .environment(\.currentSwarmBrief, viewModel.swarmBrief)
    }

    @ViewBuilder
    private func applyPresentationModifiers<Content: View>(_ content: Content) -> some View {
        applySecondarySheetsAndAlerts(applyPrimarySheets(content))
    }

    @ViewBuilder
    private func applyPrimarySheets<Content: View>(_ content: Content) -> some View {
        content
            .sheet(isPresented: $showAttachmentSheet) {
                AttachmentPickerSheet(
                    remainingImageSlots: max(0, ChatViewModel.maxDraftImages - viewModel.selectedImageData.count),
                    remainingFileSlots: max(0, AttachmentRules.maxFilesPerMessage - viewModel.selectedFiles.count),
                    onPhotosPicked: { assets in handlePickedAssets(assets) },
                    onOpenAudioRecorder: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { handleAudioRecordAction() }
                    },
                    onOpenCamera: {
                        // Wait for the sheet to finish dismissing before presenting the camera.
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { handleCameraAction() }
                    },
                    onOpenDocumentScanner: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { handleDocumentScannerAction() }
                    },
                    onFilesPicked: { urls in viewModel.addFiles(from: urls) }
                )
            }
            .alert("无法添加文件", isPresented: isAttachmentNoticePresented) {
                Button("好", role: .cancel) {}
            } message: {
                Text(viewModel.attachmentNotice ?? "")
            }
            .alert("视频超过上传上限", isPresented: isOversizedVideoAlertPresented) {
                Button("压缩并上传") {
                    viewModel.confirmCompressOversizedVideos()
                }
                Button("取消", role: .cancel) {
                    viewModel.dismissOversizedVideos()
                }
            } message: {
                Text(oversizedVideoAlertMessage)
            }
            .sheet(item: $viewModel.viewingMarkdownFile, onDismiss: {
                viewModel.closeMarkdownViewer()
            }) { (item: MarkdownFileViewerData) in
                renderMarkdownViewer(data: item)
                    .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: isQuickLookPresented) {
                if let qlURL = viewModel.quickLookURL {
                    QuickLookPreviewSheet(url: qlURL, title: viewModel.quickLookTitle) {
                        viewModel.closeQuickLook()
                    }
                    .presentationDragIndicator(.visible)
                }
            }
            .sheet(isPresented: isHtmlPreviewPresented) {
                if let htmlURL = viewModel.htmlPreviewURL {
                    HTMLPreviewSheet(url: htmlURL, title: viewModel.htmlPreviewTitle) {
                        viewModel.closeHTMLPreview()
                    }
                    .presentationDragIndicator(.visible)
                }
            }
            .fullScreenCover(item: $viewModel.weChatArchiveItem) { item in
                WeChatChatArchiveSheet(
                    item: item,
                    apiClient: viewModel.apiClient,
                    baseURL: viewModel.settings.serverURL,
                    cascadeId: viewModel.cascadeId,
                    onFallbackToQuickLook: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                            viewModel.downloadAndPreviewDocument(uri: item.uri, fileName: item.fileName, isHTML: false)
                        }
                    },
                    onDismiss: {
                        viewModel.closeWeChatArchive()
                    }
                )
                .presentationBackground(.clear)
            }
            .sheet(isPresented: $showNavigatorSheet) {
                ConversationNavigatorSheet(
                    turns: viewModel.turns,
                    chapters: viewModel.chapters,
                    currentTurnIndex: scrollHUD.currentVisibleTurnIndex,
                    isLoadingChapterTitles: viewModel.isLoadingChapterTitles,
                    onSelectTurn: { turn in
                        jumpToTurn(turn)
                    },
                    onJumpToTop: {
                        if let firstTurn = viewModel.turns.first {
                            jumpToTurn(firstTurn)
                        } else if let firstId = viewModel.messages.first?.id {
                            scrollHUD.lockedTurnIndex = 1
                            scrollHUD.currentVisibleTurnIndex = 1
                            targetScrollTurnId = firstId
                        }
                    },
                    onJumpToBottom: {
                        let lastTurn = viewModel.turns.last?.turnIndex ?? 1
                        scrollHUD.lockedTurnIndex = nil
                        scrollHUD.currentVisibleTurnIndex = lastTurn
                        targetScrollTurnId = "BOTTOM_ANCHOR"
                    }
                )
                .onAppear {
                    viewModel.refreshChapterTitles()
                }
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
    }

    @ViewBuilder
    private func applySecondarySheetsAndAlerts<Content: View>(_ content: Content) -> some View {
        content
            .sheet(item: inAppBrowserItem) { item in
                SafariWebViewSheet(url: item.url) {
                    viewModel.closeInAppBrowser()
                }
                .ignoresSafeArea()
            }
            .sheet(item: $selectedGitHubPRItem) { item in
                GitHubPRDetailSheet(url: item.url) { browserURL in
                    viewModel.openInAppBrowser(url: browserURL)
                }
            }
            .sheet(item: $btwSheetPresentation) { ctx in
                BtwSideQuestionSheet(
                    parentCascadeId: viewModel.cascadeId,
                    parentTitle: viewModel.currentTitle,
                    anchorStepIndex: ctx.anchorStepIndex,
                    anchorPreview: ctx.anchorPreview,
                    existingBranches: viewModel.sideQuestions,
                    onOpenBranch: { targetId in
                        NotificationCenter.default.post(
                            name: .openConversationById,
                            object: targetId
                        )
                    },
                    onStartBranch: { question, stepIdx in
                        await viewModel.startBtwAndOpen(question: question, stepIndex: stepIdx)
                    }
                )
            }
            .sheet(isPresented: $showMcpSkillsSheet, onDismiss: {
                mcpSkillsInitialTabOverride = nil
            }) {
                McpSkillsSheet(
                    initialTab: mcpSkillsInitialTabOverride ?? (viewModel.hasAnyBackgroundTasks ? .tasks : .mcp),
                    currentConversationId: viewModel.cascadeId,
                    hasActiveSwarm: viewModel.isSwarmActive,
                    onSelectConversation: { targetId in
                        NotificationCenter.default.post(
                            name: .openConversationFromTaskCenter,
                            object: targetId
                        )
                    },
                    onTasksChanged: { updated in
                        viewModel.globalBackgroundTasks = updated
                    },
                    onOpenSwarm: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                            showSwarmPage = true
                        }
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .navigationDestination(isPresented: $showSwarmPage) {
                SwarmSheet(
                    cascadeId: viewModel.cascadeId,
                    initialBrief: viewModel.swarmBrief,
                    onSelectConversation: { targetId in
                        showSwarmPage = false
                        NotificationCenter.default.post(
                            name: .openConversationFromTaskCenter,
                            object: targetId
                        )
                    }
                )
            }
            .navigationDestination(isPresented: $showActiveTasksPage) {
                ActiveTasksDetailView(
                    viewModel: viewModel,
                    onOpenGlobalTasks: {
                        showActiveTasksPage = false
                        mcpSkillsInitialTabOverride = .tasks
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                            showMcpSkillsSheet = true
                        }
                    }
                )
            }
            .sheet(isPresented: $showContextAuditSheet) {
                if let meter = viewModel.contextMeter {
                    let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
                    let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
                    ContextAuditSheetView(
                        meter: meter,
                        isRunning: isRunning,
                        hasPendingInteraction: hasPending,
                        canCompact: !viewModel.cascadeId.hasPrefix("local_draft_") && !viewModel.isSubagentSession,
                        onCompact: {
                            Task { _ = await viewModel.sendCompactCommand() }
                        },
                        onStartNewSession: {
                            NotificationCenter.default.post(
                                name: .startNewSessionForWorkspace,
                                object: viewModel.workspaceName
                            )
                        },
                        onJumpToMessage: { msgId in
                            if viewModel.messages.contains(where: { $0.id == msgId }) {
                                targetScrollTurnId = msgId
                            } else if let matchTurn = viewModel.turns.first(where: { $0.firstMessageId == msgId || $0.messages.contains(where: { $0.id == msgId }) }) {
                                jumpToTurn(matchTurn)
                            }
                        }
                    )
                }
            }
            .overlay {
                if viewModel.isDownloadingDocument {
                    ZStack {
                        Color.black.opacity(0.12)
                            .ignoresSafeArea()
                            .onTapGesture {
                                viewModel.cancelDocumentDownload()
                            }

                        VStack(spacing: 12) {
                            Text("正在下载文件")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(.primary)

                            ZStack {
                                if viewModel.downloadBytesTotal > 0 {
                                    ProgressView(value: viewModel.downloadProgress)
                                        .progressViewStyle(.linear)
                                        .tint(.accentColor)
                                        .animation(.easeInOut(duration: 0.15), value: viewModel.downloadProgress)
                                } else {
                                    ProgressView()
                                        .progressViewStyle(.linear)
                                        .tint(.accentColor)
                                }
                            }
                            .frame(width: 150, height: 4)
                        }
                        .padding(.horizontal, 24)
                        .padding(.vertical, 16)
                        .background(.ultraThinMaterial)
                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous))
                        .shadow(color: .black.opacity(0.12), radius: 12, y: 4)
                    }
                    .transition(.opacity)
                    .animation(.easeInOut(duration: 0.15), value: viewModel.isDownloadingDocument)
                }
            }
            .fullScreenCover(isPresented: $showCameraPicker, onDismiss: {
                handleCaptureOverlayDismissed()
            }) {
                CameraPickerView { capturedImage in
                    handleCapturedImage(capturedImage)
                }
                .ignoresSafeArea()
            }
            .fullScreenCover(isPresented: $showDocumentScanner, onDismiss: {
                handleCaptureOverlayDismissed()
            }) {
                DocumentScannerView(
                    onScanned: { scannedImages in
                        handleScannedImages(scannedImages)
                    },
                    onCancel: {
                        showDocumentScanner = false
                    }
                )
                .ignoresSafeArea()
            }
            .modifier(ChatPermissionAlertsModifier(
                showCameraUnavailableAlert: $showCameraUnavailableAlert,
                showCameraPermissionAlert: $showCameraPermissionAlert,
                showMicrophonePermissionAlert: $showMicrophonePermissionAlert,
                showOtherSessionRecordingAlert: $showOtherSessionRecordingAlert,
                audioRecorder: audioRecorder
            ))
            .alert("后台任务正在执行", isPresented: $showSendQueuedNowConfirmAlert) {
                Button("取消", role: .cancel) {
                    queuedItemToSendNow = nil
                }
                Button("仍要立即发送", role: .destructive) {
                    if let item = queuedItemToSendNow {
                        Task {
                            await viewModel.sendQueuedMessageNow(item: item)
                        }
                    }
                    queuedItemToSendNow = nil
                }
            } message: {
                Text("当前有正在运行的后台命令或子代理。立即发送将提前触发下一轮对话，可能会导致后台任务被中断或产生冲突。确定仍要立即发送吗？")
            }
            .alert("开启全自动 (无沙箱)？", isPresented: $showAutoPermissionConfirm) {
                Button("取消", role: .cancel) {}
                Button("确认开启", role: .destructive) {
                    Task {
                        await viewModel.updateConversationPermissionMode("turbo")
                    }
                }
            } message: {
                Text(String(localized: "开启后当前对话中的 Agent 将自动执行终端命令并访问工作区外文件（仅作用于当前对话，不影响其他会话）。"))
            }
            .confirmationDialog(
                "从该步骤分叉新会话",
                isPresented: Binding(
                    get: { pendingForkStepIndex != nil },
                    set: { if !$0 { pendingForkStepIndex = nil } }
                ),
                titleVisibility: .visible
            ) {
                Button("独立 Worktree 分叉") {
                    if let stepIdx = pendingForkStepIndex {
                        pendingForkStepIndex = nil
                        Task { await viewModel.forkConversation(at: stepIdx, createWorktree: true) }
                    }
                }
                Button("当前分支分叉") {
                    if let stepIdx = pendingForkStepIndex {
                        pendingForkStepIndex = nil
                        Task { await viewModel.forkConversation(at: stepIdx, createWorktree: false) }
                    }
                }
                Button("取消", role: .cancel) {
                    pendingForkStepIndex = nil
                }
            } message: {
                Text(String(localized: "请选择在当前工作区直接分叉，还是创建隔离的独立 Git Worktree 分叉。"))
            }
            .onReceive(NotificationCenter.default.publisher(for: .dismissAllPresentedModals)) { _ in
                dismissChatModals()
            }
    }

    private func dismissChatModals() {
        dictationManager.stop()
        isInputExpanded = false
        showAttachmentSheet = false
        showNavigatorSheet = false
        showMcpSkillsSheet = false
        showActiveTasksPage = false
        mcpSkillsInitialTabOverride = nil
        showSwarmPage = false
        showContextAuditSheet = false
        showWorkflowTemplateSheet = false
        workflowSheetStartInEditMode = false
        showCameraPicker = false
        showDocumentScanner = false
        shouldFocusInputAfterCaptureDismiss = false
        pendingLaunchActionTask?.cancel()
        pendingLaunchActionTask = nil
        btwSheetPresentation = nil
        selectedSubagentDetail = nil
        selectedGitHubPRItem = nil
        previewDraftGallery = nil
        showCameraUnavailableAlert = false
        showCameraPermissionAlert = false
        showMicrophonePermissionAlert = false
        showOtherSessionRecordingAlert = false
        showSendQueuedNowConfirmAlert = false
        queuedItemToSendNow = nil
        showAutoPermissionConfirm = false
        pendingForkStepIndex = nil
        if modelPickerState.isPresented { modelPickerState.dismiss() }
        if permissionPickerState.isPresented { permissionPickerState.dismiss() }
        if workflowPickerState.isPresented { workflowPickerState.dismiss() }
        if commitPickerState.isPresented { commitPickerState.dismiss() }

        viewModel.closeMarkdownViewer()
        viewModel.closeQuickLook()
        viewModel.closeHTMLPreview()
        viewModel.closeWeChatArchive()
        viewModel.closeInAppBrowser()
        viewModel.closeChangesSheet()
        viewModel.closeGitSheet()
        viewModel.cancelUndoSheet()
        viewModel.exportedMarkdownFile = nil
    }
    
    private func checkPendingLiveRecording() {
        if let pending = audioRecorder.pendingLiveRecording, pending.cascadeId == viewModel.draftKey {
            audioRecorder.pendingLiveRecording = nil
            viewModel.addFiles(from: [pending.url])
            viewModel.saveCurrentDraft()
            if pending.sendImmediately {
                sendRecordedAudioWhenReady()
            }
        }
    }

    private func handleScenePhaseChange(_ newPhase: ScenePhase) {
        if newPhase == .active {
            viewModel.restoreDraftsIfNeeded()
            Task {
                await viewModel.resumeActiveSession()
            }
        } else if newPhase == .background || newPhase == .inactive {
            viewModel.saveCurrentDraft()
            if newPhase == .background {
                dictationManager.stop()
                viewModel.handleAppBackground()
            }
        }
    }

    private func handleAppDidBecomeActive() {
        if !viewModel.cascadeId.isEmpty {
            PushNotificationManager.shared.clearDeliveredNotifications(for: viewModel.cascadeId, approvalOnly: true)
        }
        viewModel.restoreDraftsIfNeeded()
        Task {
            await viewModel.resumeActiveSession()
        }
    }

    private func handleAppDidEnterBackground() {
        dictationManager.stop()
        viewModel.saveCurrentDraft()
        viewModel.handleAppBackground()
    }

    private func handleLiveActivityRecordingFinished(_ notif: Notification) {
        guard let userInfo = notif.userInfo,
              let targetCascadeId = userInfo["cascadeId"] as? String,
              targetCascadeId == viewModel.draftKey,
              let fileURL = userInfo["url"] as? URL else { return }
        
        audioRecorder.pendingLiveRecording = nil
        let sendImmediately = userInfo["sendImmediately"] as? Bool ?? false
        viewModel.addFiles(from: [fileURL])
        viewModel.saveCurrentDraft()
        if sendImmediately {
            sendRecordedAudioWhenReady()
        }
    }

    private func sendRecordedAudioWhenReady() {
        Task {
            for _ in 0..<100 {
                if viewModel.selectedFiles.allSatisfy({ $0.isUploaded }) { break }
                try? await Task.sleep(nanoseconds: 100_000_000)
            }
            handleSend()
        }
    }

    private var isAttachmentNoticePresented: Binding<Bool> {
        Binding(
            get: { viewModel.attachmentNotice != nil },
            set: { if !$0 { viewModel.attachmentNotice = nil } }
        )
    }

    private var isOversizedVideoAlertPresented: Binding<Bool> {
        Binding(
            get: { !viewModel.pendingOversizedVideos.isEmpty },
            set: { if !$0 { viewModel.dismissOversizedVideos() } }
        )
    }

    private var oversizedVideoAlertMessage: String {
        guard let first = viewModel.pendingOversizedVideos.first else { return "" }
        let capMB = max(Int64(1), first.maxBytes / 1_048_576)
        let channelHint = first.isRelay
            ? String(localized: "当前通过中继连接，单文件上限 \(capMB)MB（局域网直连最高支持 200MB）。")
            : String(localized: "当前单文件上限 \(capMB)MB。")
        if viewModel.pendingOversizedVideos.count == 1 {
            let sizeStr = formatFileSize(first.sizeBytes)
            return "\(channelHint)\n\n" + String(localized: "「\(first.name)」(\(sizeStr)) 超出上限，是否自动压缩为 MP4 后上传？")
        }
        let count = viewModel.pendingOversizedVideos.count
        return "\(channelHint)\n\n" + String(localized: "已选的 \(count) 个视频超出上限，是否自动压缩为 MP4 后上传？")
    }

    private var isQuickLookPresented: Binding<Bool> {
        Binding(
            get: { viewModel.quickLookURL != nil },
            set: { if !$0 { viewModel.closeQuickLook() } }
        )
    }

    private var isHtmlPreviewPresented: Binding<Bool> {
        Binding(
            get: { viewModel.htmlPreviewURL != nil },
            set: { if !$0 { viewModel.closeHTMLPreview() } }
        )
    }

    private var inAppBrowserItem: Binding<IdentifiableURL?> {
        Binding<IdentifiableURL?>(
            get: { viewModel.inAppBrowserURL.map { IdentifiableURL(url: $0) } },
            set: { _ in viewModel.closeInAppBrowser() }
        )
    }

    private func handleViewAppear() {
        DiagnosticLogStore.shared.setCurrentScreen(viewModel.isDraftConversation ? "ChatDraft" : "Chat")
        ensureFreshVisitPrepared()
        sessionStore.markMounted(sessionKey: sessionKey, viewModel: viewModel, scrollHUD: scrollHUD)
        isViewAppeared = true
        if !viewModel.cascadeId.isEmpty {
            PushNotificationManager.shared.clearDeliveredNotifications(for: viewModel.cascadeId)
        }
        if preserveScrollOnReturn {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { preserveScrollOnReturn = false }
        }
        let isFreshEmptyDraft = viewModel.isDraftConversation
            && !restoredFromSessionStore
            && viewModel.inputText.isEmpty
            && viewModel.selectedImageData.isEmpty
            && viewModel.selectedFiles.isEmpty
            && viewModel.draftSession.map { Date().timeIntervalSince($0.createdAt) < 2.0 } ?? false
        if !isFreshEmptyDraft {
            viewModel.restoreDraftsIfNeeded()
        }
        consumeSharedFiles()
        checkPendingLiveRecording()
        if let launchAction = initialLaunchAction, !hasConsumedLaunchAction {
            initialKeyboardLatch = false
            scheduleInitialLaunchAction(launchAction)
        } else if shouldAutoFocus && !hasAutoFocused && viewModel.pendingInteraction == nil {
            // 首帧保持 initialKeyboardLatch = true 直接锁定 2×2 速发态（零闪动）；
            // 推入动画期间不抢先 becomeFirstResponder（避免键盘 XPC 阻塞横向推入帧），
            // 在 UINavigationController 横向推入视觉落定（~0.36s 或 transitionCoordinator 完成，取更早者）瞬间拉起键盘。
            autoFocusTask?.cancel()
            autoFocusTask = Task { @MainActor in
                try? await Task.sleep(nanoseconds: 360_000_000)
                guard !Task.isCancelled else { return }
                handlePushTransitionComplete()
            }
        }
        // 仅在从子页面返回当前已启动会话时恢复流与增量同步；首次进入由 `.task { runInitialChatTask() }` 单路径负责，避免并发双拉与强重连。
        if hasStartedInitialTask && !restoredFromSessionStore && !viewModel.messages.isEmpty {
            Task {
                await viewModel.resumeActiveSession()
            }
        }
        scheduleToolsPermissionTipIfNeeded()
    }

    func markChatToolsPermissionTipSeen() {
        DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
        dismissToolsPermissionTip()
    }

    private func dismissToolsPermissionTip() {
        toolsPermissionTipTask?.cancel()
        toolsPermissionTipTask = nil
        guard showToolsPermissionTip else { return }
        DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
        withAnimation(.easeOut(duration: 0.18)) {
            showToolsPermissionTip = false
        }
    }

    private func scheduleToolsPermissionTipIfNeeded() {
        guard !viewModel.isSubagentSession,
              initialConversation?.isSubagent != true,
              !AppSettings.shared.isDemoMode,
              viewModel.pendingInteraction == nil else {
            return
        }
        toolsPermissionTipTask?.cancel()
        toolsPermissionTipTask = Task { @MainActor in
            // Wait for push transition and bottom model tooltip check to settle so we never overlap.
            try? await Task.sleep(nanoseconds: 950_000_000)
            guard !Task.isCancelled,
                  isViewAppeared,
                  viewModel.pendingInteraction == nil,
                  DiscoveryTooltipStore.shared.canShowChatToolsPermissionTip(
                    shownModelTipThisVisit: shownModelTipThisVisit
                  ) else {
                return
            }
            DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
            withAnimation(.spring(response: 0.36, dampingFraction: 0.78)) {
                showToolsPermissionTip = true
            }
            try? await Task.sleep(nanoseconds: 5_500_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.18)) {
                showToolsPermissionTip = false
            }
        }
    }

    @MainActor
    private func handlePushTransitionComplete() {
        guard shouldAutoFocus, !hasAutoFocused, isViewAppeared, initialKeyboardLatch,
              viewModel.messages.isEmpty, viewModel.pendingInteraction == nil else {
            return
        }
        hasAutoFocused = true
        autoFocusTask?.cancel()
        isInputFocused = true
        autoFocusTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 700_000_000)
            if !Task.isCancelled {
                initialKeyboardLatch = false
            }
        }
    }

    private func scheduleInitialLaunchAction(_ action: HomeScreenQuickAction.ChatLaunchAction) {
        pendingLaunchActionTask?.cancel()
        pendingLaunchActionTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 220_000_000)
            guard !Task.isCancelled, isViewAppeared, !hasConsumedLaunchAction else { return }
            hasConsumedLaunchAction = true
            onConsumeLaunchAction?()
            switch action {
            case .camera:
                handleCameraAction(focusAfterDismiss: true)
            case .documentScanner:
                handleDocumentScannerAction(focusAfterDismiss: true)
            }
        }
    }

    private func handleCaptureOverlayDismissed() {
        guard shouldFocusInputAfterCaptureDismiss else { return }
        shouldFocusInputAfterCaptureDismiss = false
        guard viewModel.pendingInteraction == nil else { return }
        hasAutoFocused = false
        scheduleAutoFocus(delay: 0.28)
    }

    private func handleViewDisappear() {
        // 离开页面无条件停麦，避免后台持续采音泄漏
        dictationManager.stop()
        // 离开前再同步采集一次当前阅读锚点（滚动停稳时已实时更新，此处仅在底层 UIScrollView 仍挂载时补采最后瞬间的位置）。
        captureLiveBookmarkIfNeeded(allowWhenNotSettled: false)
        if !viewModel.cascadeId.isEmpty && !viewModel.isDraftConversation && !viewModel.isActivelyRunning {
            CacheManager.shared.markConversationAsRead(cascadeId: viewModel.cascadeId)
        }
        isViewAppeared = false
        let keepScrollOnSubpage = hasInitiallyAligned && (!isSplitDetail || showSwarmPage || showActiveTasksPage)
        if keepScrollOnSubpage {
            // 压入子页面（如子代理会话）：保留滚动状态，返回时留在原位置
            preserveScrollOnReturn = true
        } else {
            hasInitiallyAligned = false
            currentViewportHeight = 0
        }
        scrollHUD.isUserDragging = false
        scrollHUD.isScrollMoving = false
        scrollHUD.lastKeyboardOverlapHeight = 0
        scrollHUD.cancelEntryPhaseTask()
        scrollHUD.cancelScrollHealAndJumpTasks()
        activeTurnJumpTask?.cancel()
        activeTurnJumpTask = nil
        jumpTransitionDimmed = false
        jumpingToTurnIndex = nil
        scrollHUD.stepperDimTask?.cancel()
        scrollHUD.stepperDimTask = nil
        scrollHUD.stepperHideTask?.cancel()
        scrollHUD.stepperHideTask = nil
        autoFocusTask?.cancel()
        autoFocusTask = nil
        pendingLaunchActionTask?.cancel()
        pendingLaunchActionTask = nil
        toolsPermissionTipTask?.cancel()
        toolsPermissionTipTask = nil
        showToolsPermissionTip = false
        isHeaderTrayExpanded = false
        viewModel.saveCurrentDraft()

        let activeVM = viewModel
        let activeHUD = scrollHUD
        let voice = voiceCall
        sessionStore.markUnmounted(sessionKey: sessionKey, viewModel: activeVM) {
            if !keepScrollOnSubpage {
                activeHUD.resetForUnmount()
            }
            if voice.isInCall {
                voice.endCall()
            }
            activeVM.saveCurrentDraft()
            activeVM.disconnectStream()
        }
    }
}

private struct ChatPermissionAlertsModifier: ViewModifier {
    @Binding var showCameraUnavailableAlert: Bool
    @Binding var showCameraPermissionAlert: Bool
    @Binding var showMicrophonePermissionAlert: Bool
    @Binding var showOtherSessionRecordingAlert: Bool
    let audioRecorder: AudioRecorderManager

    func body(content: Content) -> some View {
        content
            .alert("无法使用相机", isPresented: $showCameraUnavailableAlert) {
                Button("好", role: .cancel) {}
            } message: {
                Text("当前设备或模拟器未检测到可用相机。")
            }
            .alert("需要相机权限", isPresented: $showCameraPermissionAlert) {
                Button("前往设置") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("请在系统设置中允许 AnGe-Gravity 访问相机以拍照。")
            }
            .alert("需要麦克风权限", isPresented: $showMicrophonePermissionAlert) {
                Button("前往设置") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("请在系统设置中允许 AnGe-Gravity 访问麦克风以录制语音。")
            }
            .alert("已有会话正在录音", isPresented: $showOtherSessionRecordingAlert) {
                Button("前往该会话") {
                    let targetId = audioRecorder.currentCascadeId
                    if !targetId.isEmpty, let url = URL(string: "antigravity://cascade/\(targetId)") {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("当前已有另一个会话正在使用麦克风录音，请先结束该录音后再开启新录音。")
            }
    }
}


// MARK: - iPad split view support

private struct SplitDetailKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    /// True when the chat is shown in the detail column of the iPad split view.
    var isSplitDetail: Bool {
        get { self[SplitDetailKey.self] }
        set { self[SplitDetailKey.self] = newValue }
    }
}

/// Maximum width of chat content on wide screens (keeps lines readable, like Messages / Notes on iPad).
let chatReadableMaxWidth: CGFloat = 820

extension View {
    /// Caps the content at the readable chat width and centers it (no-op on compact widths).
    @ViewBuilder
    func readableChatWidth(_ enabled: Bool) -> some View {
        if enabled {
            self
                .frame(maxWidth: chatReadableMaxWidth)
                .frame(maxWidth: .infinity)
        } else {
            self
        }
    }
}

/// Shared bottom bar spacing rules aligned with native iOS 27 Messages (~22pt on curved/home-indicator
/// edges when resting, tightening to 12pt above a docked keyboard or on flat zero-safe-area windows).
enum ChatBottomBarLayout {
    static let restingSafeAreaPadding: CGFloat = 22
    static let compactPadding: CGFloat = 12

    static func bottomPadding(outerBottomSafeArea: CGFloat, isDockedKeyboardVisible: Bool) -> CGFloat {
        if isDockedKeyboardVisible {
            return compactPadding
        }
        return (outerBottomSafeArea > 0 && outerBottomSafeArea < 50)
            ? restingSafeAreaPadding
            : compactPadding
    }

    struct KeyboardFrameInfo {
        let overlapHeight: CGFloat
        let isDocked: Bool
        let duration: Double
        let animationOptions: UIView.AnimationOptions
    }

    @MainActor
    static func keyboardFrameInfo(from notification: Notification) -> KeyboardFrameInfo {
        let duration = max(0, (notification.userInfo?[UIResponder.keyboardAnimationDurationUserInfoKey] as? Double) ?? 0.25)
        let rawCurve = (notification.userInfo?[UIResponder.keyboardAnimationCurveUserInfoKey] as? UInt) ?? 7
        let animationOptions = UIView.AnimationOptions(rawValue: rawCurve << 16)
        guard let endFrame = notification.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect,
              endFrame.height > 1 else {
            return KeyboardFrameInfo(
                overlapHeight: 0,
                isDocked: false,
                duration: duration,
                animationOptions: animationOptions
            )
        }
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        guard let window = windows.first(where: \.isKeyWindow) ?? windows.first else {
            return KeyboardFrameInfo(
                overlapHeight: endFrame.height,
                isDocked: endFrame.height > 20,
                duration: duration,
                animationOptions: animationOptions
            )
        }
        let frameInWindow = window.convert(endFrame, from: nil)
        let overlap = window.bounds.intersection(frameInWindow)
        let overlapHeight = overlap.isNull ? 0 : max(0, overlap.height)
        let isDocked = overlapHeight > 20
            && abs(overlap.maxY - window.bounds.maxY) < 4
            && overlap.width >= window.bounds.width * 0.5
        return KeyboardFrameInfo(
            overlapHeight: overlapHeight,
            isDocked: isDocked,
            duration: duration,
            animationOptions: animationOptions
        )
    }

    @MainActor
    static func isKeyboardDocked(from notification: Notification) -> Bool {
        keyboardFrameInfo(from: notification).isDocked
    }
}

struct ContextRingCapsuleView: View {
    let meter: ContextMeterItem
    let isRunning: Bool
    var hasPendingInteraction: Bool = false
    let onTap: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.onyxRadii) private var radii

    private var clampedPct: Double {
        min(max(meter.percentage, 0), 100)
    }

    private var staleIdleMinutes: Int? {
        meter.staleIdleMinutes(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    private var hasCacheWarning: Bool {
        meter.isCacheMissStreak || staleIdleMinutes != nil
    }

    private var shouldPulse: Bool {
        !reduceMotion && isRunning && (meter.isOverflow == true || clampedPct >= 90)
    }

    private var ringColor: Color {
        if meter.isOverflow == true || clampedPct >= 90 {
            return colorScheme == .light ? Color(red: 0.78, green: 0.12, blue: 0.12) : .red
        }
        if clampedPct >= 70 || hasCacheWarning {
            return colorScheme == .light ? Color(red: 0.76, green: 0.38, blue: 0.0) : .orange
        }
        return colorScheme == .light ? Color(red: 0.08, green: 0.52, blue: 0.22) : .green
    }

    private var accentWarningColor: Color {
        colorScheme == .light ? Color(red: 0.76, green: 0.38, blue: 0.0) : .orange
    }

    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 4) {
                ZStack {
                    Circle()
                        .stroke(ringColor.opacity(colorScheme == .light ? 0.26 : 0.22), lineWidth: 2)
                    Circle()
                        .trim(from: 0, to: clampedPct / 100.0)
                        .stroke(ringColor, style: StrokeStyle(lineWidth: 2, lineCap: .round))
                        .rotationEffect(.degrees(-90))
                }
                .frame(width: 12, height: 12)

                Text("\(Int(clampedPct))%")
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .bold))
                    .monospacedDigit()
                    .foregroundColor(ringColor)

                if meter.isCacheMissStreak {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundColor(accentWarningColor)
                } else if staleIdleMinutes != nil {
                    Image(systemName: "snowflake")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundColor(accentWarningColor)
                }

                if let tps = meter.tokensPerSecond, tps > 0.1,
                   (isRunning || (meter.streamingDurationSec ?? 0) > 0) {
                    HStack(spacing: 1) {
                        Image(systemName: "bolt.fill")
                            .font(.system(size: 9))
                            .foregroundColor(accentWarningColor)
                        Text(String(format: "%.0f t/s", tps))
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                            .monospacedDigit()
                            .foregroundColor(colorScheme == .light ? .primary.opacity(0.75) : .secondary)
                    }
                }
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 1.5)
            .background(ringColor.opacity(colorScheme == .light ? 0.14 : 0.12))
            .overlay(
                radii.fieldShape.stroke(ringColor.opacity(colorScheme == .light ? 0.42 : 0.35), lineWidth: 0.6)
            )
            .clipShape(radii.fieldShape)
            .pulsingOpacity(isActive: shouldPulse, minOpacity: 0.55, period: 1.4)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "上下文占用 \(Int(clampedPct))%，点击查看详情与压缩"))
    }
}

/// 客户端风格的上下收缩双箭头图标（一键压缩）
public struct CompactChevronsIcon: View {
    var size: CGFloat = 8
    var weight: Font.Weight = .bold

    public init(size: CGFloat = 8, weight: Font.Weight = .bold) {
        self.size = size
        self.weight = weight
    }

    public var body: some View {
        VStack(spacing: 1.5) {
            Image(systemName: "chevron.down")
                .font(.system(size: size, weight: weight))
            Image(systemName: "chevron.up")
                .font(.system(size: size, weight: weight))
        }
    }
}

struct ContextAuditSheetView: View {
    private enum DistributionTab: Hashable {
        case turn
        case session
    }

    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @Environment(\.dismiss) private var dismiss
    @State private var isBreakdownExpanded: Bool = false
    @State private var distributionTab: DistributionTab = .turn
    @State private var selectedDetent: PresentationDetent = .large
    let meter: ContextMeterItem
    var isRunning: Bool = false
    var hasPendingInteraction: Bool = false
    let canCompact: Bool
    let onCompact: () -> Void
    let onStartNewSession: () -> Void
    var onJumpToMessage: ((String) -> Void)? = nil

    init(
        meter: ContextMeterItem,
        isRunning: Bool = false,
        hasPendingInteraction: Bool = false,
        canCompact: Bool,
        onCompact: @escaping () -> Void,
        onStartNewSession: @escaping () -> Void,
        onJumpToMessage: ((String) -> Void)? = nil
    ) {
        self.meter = meter
        self.isRunning = isRunning
        self.hasPendingInteraction = hasPendingInteraction
        self.canCompact = canCompact
        self.onCompact = onCompact
        self.onStartNewSession = onStartNewSession
        self.onJumpToMessage = onJumpToMessage
    }

    private static func hasBreakdownContent(_ breakdown: ContextBreakdownSummary?) -> Bool {
        guard let breakdown else { return false }
        return !(breakdown.categories ?? []).isEmpty || !(breakdown.topConsumers ?? []).isEmpty
    }

    private var clampedPct: Double {
        min(max(meter.percentage, 0), 100)
    }

    private var staleIdleMinutes: Int? {
        meter.staleIdleMinutes(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    private var hasCacheWarning: Bool {
        meter.isCacheMissStreak || staleIdleMinutes != nil
    }

    private var pctBadgeTone: OnyxBadgeTone {
        if meter.isOverflow == true || clampedPct >= 90 {
            return .semantic(OnyxTheme.error)
        }
        if clampedPct >= 70 || hasCacheWarning {
            return .semantic(OnyxTheme.warning)
        }
        return .outlined
    }

    private var primaryTrackColor: Color {
        if meter.isOverflow == true || clampedPct >= 90 {
            return OnyxTheme.error
        }
        if clampedPct >= 85 {
            return OnyxTheme.warning
        }
        return OnyxTheme.inkPrimary
    }

    private static func formatGroupedInt(_ value: Int64) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .decimal
        formatter.groupingSeparator = ","
        return formatter.string(from: NSNumber(value: value)) ?? "\(value)"
    }

    private var sessionTabTitle: String {
        if let steps = meter.sessionSteps, steps > 0 {
            return String(localized: "会话累计 · \(steps) 步")
        }
        return String(localized: "会话累计")
    }

    private var sessionTotalTokens: Int64 {
        let a: Int64 = meter.sessionInputTokens ?? 0
        let b: Int64 = meter.sessionCacheReadTokens ?? 0
        let c: Int64 = meter.sessionOutputTokens ?? 0
        let d: Int64 = meter.sessionThinkingTokens ?? 0
        return a + b + c + d
    }

    private var sessionFooterText: String? {
        guard meter.hasSessionTotals else { return nil }
        let totalText = AccountQuotaSheet.formatTokensCompact(sessionTotalTokens)
        if let cost = meter.sessionCostUsd, cost >= 0.01 {
            let costStr = String(format: "$%.2f", cost)
            return String(localized: "本会话累计 \(totalText) tokens · 估算 ≈ \(costStr)")
        }
        return String(localized: "本会话累计 \(totalText) tokens")
    }

    private var heroSummaryLine: String {
        var parts: [String] = []
        if let rate = meter.effectiveCacheHitRate {
            parts.append(String(localized: "缓存命中 \(Int(rate.rounded()))%"))
        }
        let inputText = AccountQuotaSheet.formatTokensCompact(meter.inputTokens ?? 0)
        let outputTotal = (meter.outputTokens ?? 0) + (meter.thinkingTokens ?? 0)
        let outputText = AccountQuotaSheet.formatTokensCompact(outputTotal)
        parts.append(String(localized: "输入 \(inputText)"))
        parts.append(String(localized: "输出 \(outputText)"))
        return parts.joined(separator: " · ")
    }

    private var cacheHitValueColor: Color {
        if meter.isCacheMissStreak {
            return OnyxTheme.warning
        }
        if let rate = meter.effectiveCacheHitRate, meter.usedTokens >= 24_000, rate < 20 {
            return OnyxTheme.warning
        }
        return OnyxTheme.inkPrimary
    }

    private static func formatIdleDuration(_ minutes: Int) -> String {
        if minutes < 60 {
            return String(localized: "\(minutes) 分钟")
        }
        let hours = minutes / 60
        let rem = minutes % 60
        if rem == 0 {
            return String(localized: "\(hours) 小时")
        }
        return String(localized: "\(hours) 小时 \(rem) 分钟")
    }

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "实时上下文"),
                subtitle: String(localized: "物理窗口与 Token 遥测"),
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                VStack(spacing: 14) {
                    // 1. 单张纯白细框窗口英雄卡（大号读数 + 三段式轨道 + 底边 3 列细竖线遥测条）
                    heroWindowCard

                    // 2. 缓存/上限预警（按需显示）
                    noticeBannerIfNeeded

                    // 3. 本轮分布 / 会话累计 双分段明细卡
                    if meter.hasSessionTotals {
                        OnyxSegmentedControl(
                            selection: $distributionTab,
                            options: [
                                OnyxSegmentOption(.turn, title: String(localized: "本轮分布")),
                                OnyxSegmentOption(.session, title: sessionTabTitle)
                            ],
                            height: 34
                        )
                    } else {
                        OnyxSectionHeader(String(localized: "本轮分布"))
                    }

                    distributionCard

                    // 4. 线性旋转 chevron 折叠「上下文占用分布」
                    if let breakdown = meter.breakdown,
                       Self.hasBreakdownContent(breakdown) {
                        OnyxDisclosureCard(
                            isExpanded: $isBreakdownExpanded,
                            title: String(localized: "上下文占用分布"),
                            icon: "chart.pie",
                            trailingHint: String(localized: "系统 · 历史 · 工具")
                        ) {
                            breakdownExpandedContent(breakdown)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 24)
            }
            .modifier(DisableScrollEdgeEffectIfAvailable())
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            OnyxBottomActionBar {
                HStack(spacing: 10) {
                    if canCompact {
                        Button {
                            dismiss()
                            onStartNewSession()
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "plus")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                Text("新会话")
                                    .lineLimit(1)
                            }
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: false))

                        Button {
                            dismiss()
                            onCompact()
                        } label: {
                            HStack(spacing: 8) {
                                CompactChevronsIcon(size: 8, weight: .bold)
                                Text("压缩上下文 (/compact)")
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    } else {
                        Button {
                            dismiss()
                            onStartNewSession()
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "plus")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                Text("开启新会话")
                                    .lineLimit(1)
                            }
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                    }
                }
            }
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .tint(OnyxTheme.inkPrimary)
        .presentationDetents([.large], selection: $selectedDetent)
        .presentationDragIndicator(.visible)
    }

    private var heroWindowCard: some View {
        OnyxGroupedCard {
            VStack(alignment: .leading, spacing: 12) {
                HStack(alignment: .center, spacing: 8) {
                    Text("当前上下文窗口")
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                        .foregroundColor(OnyxTheme.inkMuted)
                    if meter.compacted == true {
                        OnyxMonochromeBadge(
                            String(localized: "已压缩"),
                            tone: .semantic(OnyxTheme.success)
                        )
                    }
                    Spacer(minLength: 8)
                    OnyxMonochromeBadge(
                        String(format: "%.1f%%", clampedPct),
                        tone: pctBadgeTone,
                        fontSize: OnyxFont.sm
                    )
                }

                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(Self.formatGroupedInt(meter.usedTokens))
                        .font(OnyxFont.sans(28, weight: .bold))
                        .monospacedDigit()
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.75)
                    Text("/ \(AccountQuotaSheet.formatTokensCompact(meter.maxTokens)) tokens")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                        .monospacedDigit()
                        .foregroundColor(OnyxTheme.inkMuted)
                        .lineLimit(1)
                }

                segmentedCapacityTrack

                Text(heroSummaryLine)
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
            }
            .padding(16)

            OnyxHairlineDivider()

            HStack(spacing: 0) {
                telemetryColumn(
                    title: String(localized: "首字延迟"),
                    value: (meter.timeToFirstTokenSec ?? 0) > 0
                        ? String(format: "%.2fs", meter.timeToFirstTokenSec ?? 0)
                        : "--"
                )
                Rectangle()
                    .fill(OnyxTheme.hairline)
                    .frame(width: 0.5)
                    .padding(.vertical, 10)
                telemetryColumn(
                    title: String(localized: "输出速度"),
                    value: (meter.tokensPerSecond ?? 0) > 0
                        ? String(format: "%.1f t/s", meter.tokensPerSecond ?? 0)
                        : "--"
                )
                Rectangle()
                    .fill(OnyxTheme.hairline)
                    .frame(width: 0.5)
                    .padding(.vertical, 10)
                telemetryColumn(
                    title: String(localized: "生成耗时"),
                    value: (meter.streamingDurationSec ?? 0) > 0
                        ? String(format: "%.2fs", meter.streamingDurationSec ?? 0)
                        : "--"
                )
            }
        }
    }

    private var segmentedCapacityTrack: some View {
        let maxTok = max(Double(meter.maxTokens), 1.0)
        let cacheVal = Double(meter.cacheReadTokens ?? 0)
        let inputVal = Double(meter.inputTokens ?? 0)
        let outputVal = Double((meter.outputTokens ?? 0) + (meter.thinkingTokens ?? 0))
        let hasSplit = (cacheVal + inputVal + outputVal) > 0

        let cacheRatio: CGFloat = hasSplit ? CGFloat(min(1.0, cacheVal / maxTok)) : CGFloat(clampedPct / 100.0)
        let inputRatio: CGFloat = hasSplit ? CGFloat(min(max(0, 1.0 - Double(cacheRatio)), inputVal / maxTok)) : 0
        let outputRatio: CGFloat = hasSplit ? CGFloat(min(max(0, 1.0 - Double(cacheRatio + inputRatio)), outputVal / maxTok)) : 0

        return GeometryReader { geo in
            let width = max(geo.size.width, 1)
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(OnyxTheme.muted)
                HStack(spacing: 2) {
                    if cacheRatio > 0 {
                        Capsule()
                            .fill(primaryTrackColor)
                            .frame(width: max(4, width * cacheRatio))
                    }
                    if inputRatio > 0 {
                        RoundedRectangle(cornerRadius: min(2, uiPrefs.microRadius), style: .continuous)
                            .fill(OnyxTheme.primary)
                            .frame(width: max(3, width * inputRatio))
                    }
                    if outputRatio > 0 {
                        RoundedRectangle(cornerRadius: min(2, uiPrefs.microRadius), style: .continuous)
                            .fill(OnyxTheme.inkMuted.opacity(0.65))
                            .frame(width: max(3, width * outputRatio))
                    }
                }
            }
        }
        .frame(height: 7)
        .clipShape(Capsule())
    }

    private func telemetryColumn(title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(OnyxFont.sans(OnyxFont.xs, weight: .regular))
                .foregroundColor(OnyxTheme.inkMuted)
                .lineLimit(1)
            Text(value)
                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                .monospacedDigit()
                .foregroundColor(OnyxTheme.inkPrimary)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }

    private var distributionCard: some View {
        let isSession = (distributionTab == .session && meter.hasSessionTotals)
        let promptVal = isSession ? (meter.sessionInputTokens ?? 0) : (meter.inputTokens ?? 0)
        let cacheVal = isSession ? (meter.sessionCacheReadTokens ?? 0) : (meter.cacheReadTokens ?? 0)
        let cacheRate = isSession ? meter.effectiveSessionCacheHitRate : meter.effectiveCacheHitRate
        let outputVal = isSession ? (meter.sessionOutputTokens ?? 0) : (meter.outputTokens ?? 0)
        let thinkingVal = isSession ? (meter.sessionThinkingTokens ?? 0) : (meter.thinkingTokens ?? 0)

        return OnyxGroupedCard {
            distributionRow(
                title: String(localized: "输入 Tokens (Prompt)"),
                value: Self.formatGroupedInt(promptVal)
            )
            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
            distributionRow(
                title: String(localized: "缓存命中 (Cache Read)"),
                value: Self.formatGroupedInt(cacheVal),
                badge: cacheRate.map { "\(Int($0.rounded()))%" },
                valueColor: isSession ? OnyxTheme.inkPrimary : cacheHitValueColor
            )
            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
            distributionRow(
                title: String(localized: "模型输出 (Output)"),
                value: Self.formatGroupedInt(outputVal)
            )
            OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
            distributionRow(
                title: String(localized: "深度思考 (Thinking)"),
                value: Self.formatGroupedInt(thinkingVal)
            )

            if let footer = sessionFooterText {
                OnyxHairlineDivider()
                Text(footer)
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkMuted)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 11)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(OnyxTheme.frame.opacity(0.6))
            }
        }
    }

    private func distributionRow(
        title: String,
        value: String,
        badge: String? = nil,
        valueColor: Color = OnyxTheme.inkPrimary
    ) -> some View {
        HStack(spacing: 8) {
            Text(title)
                .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                .foregroundColor(OnyxTheme.inkPrimary)
                .lineLimit(1)
                .minimumScaleFactor(0.85)
            Spacer(minLength: 8)
            if let badge {
                OnyxMonochromeBadge(badge, tone: .muted, isCapsule: false)
            }
            Text(value)
                .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                .monospacedDigit()
                .foregroundColor(valueColor)
                .lineLimit(1)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 13)
    }

    @ViewBuilder
    private var noticeBannerIfNeeded: some View {
        if meter.isCacheMissStreak {
            let streak = max(meter.cacheMissStreak ?? 2, 2)
            let uncached = AccountQuotaSheet.formatTokensCompact(meter.cacheMissTokens ?? (meter.inputTokens ?? 0))
            cacheNoticeBanner(
                icon: "exclamationmark.triangle",
                tint: OnyxTheme.warning,
                text: String(localized: "近 \(streak) 步均未命中缓存（累计重算 \(uncached)），可能正在加速消耗周额度，建议压缩或开启新会话。")
            )
        } else if let idleMins = staleIdleMinutes {
            let idleText = Self.formatIdleDuration(idleMins)
            let usedText = AccountQuotaSheet.formatTokensCompact(meter.usedTokens)
            cacheNoticeBanner(
                icon: "snowflake",
                tint: OnyxTheme.warning,
                text: String(localized: "已闲置 \(idleText)，约 \(usedText) 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。")
            )
        } else if meter.isOverflow == true || clampedPct >= 95 {
            let pctInt = Int(clampedPct.rounded())
            cacheNoticeBanner(
                icon: "exclamationmark.circle",
                tint: OnyxTheme.error,
                text: String(localized: "上下文窗口已接近上限（\(pctInt)%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。")
            )
        } else if clampedPct >= 75 {
            let pctInt = Int(clampedPct.rounded())
            cacheNoticeBanner(
                icon: "arrow.down.right.and.arrow.up.left",
                tint: OnyxTheme.warning,
                text: String(localized: "上下文已用 \(pctInt)%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。")
            )
        }
    }

    @ViewBuilder
    private func breakdownExpandedContent(_ breakdown: ContextBreakdownSummary) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            if let cats = breakdown.categories, !cats.isEmpty {
                GeometryReader { geo in
                    let gap: CGFloat = 2
                    let usable = max(1, geo.size.width - gap * CGFloat(max(0, cats.count - 1)))
                    HStack(spacing: gap) {
                        ForEach(cats) { cat in
                            RoundedRectangle(cornerRadius: uiPrefs.microRadius, style: .continuous)
                                .fill(Self.breakdownColor(for: cat.key))
                                .frame(width: max(4, usable * CGFloat(cat.percent / 100.0)), height: 8)
                        }
                    }
                }
                .frame(height: 8)
                .clipShape(Capsule())

                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 8) {
                    ForEach(cats) { cat in
                        HStack(spacing: 6) {
                            Circle()
                                .fill(Self.breakdownColor(for: cat.key))
                                .frame(width: 6, height: 6)
                            Text(Self.breakdownLabel(for: cat.key))
                                .font(OnyxFont.sans(OnyxFont.xs))
                                .foregroundColor(OnyxTheme.inkMuted)
                            Spacer(minLength: 2)
                            Text("\(AccountQuotaSheet.formatTokensCompact(cat.tokens)) (\(Int(cat.percent.rounded()))%)")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                .monospacedDigit()
                                .foregroundColor(OnyxTheme.inkPrimary)
                        }
                    }
                }
            }

            if let top = breakdown.topConsumers, !top.isEmpty {
                OnyxHairlineDivider()
                Text("占用最高步骤 (Top \(top.count))")
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkMuted)
                VStack(spacing: 0) {
                    ForEach(Array(top.enumerated()), id: \.element.id) { idx, item in
                        Button {
                            guard let msgId = item.messageId, !msgId.isEmpty else { return }
                            dismiss()
                            onJumpToMessage?(msgId)
                        } label: {
                            HStack(spacing: 8) {
                                OnyxMonochromeBadge("S\(item.stepIndex)", tone: .muted, isCapsule: false)
                                Text(item.label)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                                Spacer(minLength: 4)
                                Text("~\(AccountQuotaSheet.formatTokensCompact(item.tokens))")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                    .monospacedDigit()
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                if item.messageId != nil {
                                    Image(systemName: "chevron.right")
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                                }
                            }
                            .padding(.vertical, 8)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        if idx < top.count - 1 {
                            OnyxHairlineDivider()
                        }
                    }
                }
            }
        }
    }

    private static func breakdownColor(for key: String) -> Color {
        switch key {
        case "tools": return OnyxTheme.warning
        case "conversation": return OnyxTheme.primary
        case "thinking": return OnyxTheme.inkPrimary
        default: return OnyxTheme.inkMuted
        }
    }

    private static func breakdownLabel(for key: String) -> String {
        switch key {
        case "tools": return String(localized: "工具返回")
        case "conversation": return String(localized: "对话正文")
        case "thinking": return String(localized: "深度思考")
        default: return String(localized: "系统与附件")
        }
    }

    private func cacheNoticeBanner(icon: String, tint: Color, text: String) -> some View {
        OnyxGroupedCard(padding: 12, borderColor: tint.opacity(0.28), borderWidth: 0.8, fillColor: tint.opacity(0.07)) {
            HStack(alignment: .top, spacing: 9) {
                Image(systemName: icon)
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                    .foregroundColor(tint)
                    .padding(.top, 1)
                Text(text)
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 0)
            }
        }
    }
}

/// 移动端折叠操作行内的轮次大纲 / 旁路回主会话胶囊：
/// 独立观察 `scrollHUD.currentVisibleTurnIndex`，避免滚动切换轮次时重绘 `ChatView.body`。
private struct ChatHeaderTurnTrayPill: View {
    @Environment(\.onyxRadii) private var radii
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let onOpenNavigator: () -> Void

    var body: some View {
        if let origin = viewModel.branchOrigin, origin.isSideQuestion {
            Button {
                if !origin.parentCascadeId.isEmpty {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    NotificationCenter.default.post(name: .openConversationById, object: origin.parentCascadeId)
                }
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "questionmark.bubble")
                        .font(.system(size: 11, weight: .medium))
                    Text(String(localized: "回主会话"))
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        .lineLimit(1)
                }
                .foregroundColor(OnyxTheme.primary)
                .padding(.horizontal, 8)
                .frame(height: 26)
                .background(OnyxTheme.surface)
                .clipShape(radii.fieldShape)
                .overlay(radii.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "旁路快问，点击返回主会话"))
        } else if viewModel.turns.count >= 2 {
            Button(action: onOpenNavigator) {
                HStack(spacing: 3) {
                    Text(String(localized: "第 \(scrollHUD.currentVisibleTurnIndex)/\(viewModel.turns.count) 轮"))
                        .font(.system(size: 11, weight: .medium).monospacedDigit())
                        .lineLimit(1)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 8, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .foregroundColor(OnyxTheme.inkSecondary)
                .padding(.horizontal, 8)
                .frame(height: 26)
                .background(OnyxTheme.surface)
                .clipShape(radii.fieldShape)
                .overlay(radii.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "当前第 \(scrollHUD.currentVisibleTurnIndex) 轮，共 \(viewModel.turns.count) 轮，点击打开步骤大纲"))
        }
    }
}

/// 独立观察 `scrollHUD.currentVisibleTurnIndex` 的顶部导航栏标题组件（iPad 分栏单行顶栏），
/// 避免滚动切换可见轮次时触发 `ChatView.body` 与整条消息列表重新求值。
private struct ChatToolbarPrincipalView: View {
    @Environment(\.onyxRadii) private var radii
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let onOpenNavigator: () -> Void
    let onOpenContextAudit: () -> Void
    @State private var settings = AppSettings.shared

    private var workspaceDisplayName: String? {
        let ws = viewModel.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        if !ws.isEmpty && ws.lowercased() != "chat" {
            return ws
        }
        return nil
    }

    var body: some View {
        // Do not pass an oversized idealWidth (e.g. 10_000): after a cancelled interactive swipe-back
        // on iOS 26/27, UIKit re-measures the principal UIKitBarItemHost at its idealWidth without
        // clamping, shifting centered content off-screen.
        principalContent
            .frame(maxWidth: .infinity, alignment: .center)
    }

    @ViewBuilder
    private var breadcrumbTitle: some View {
        HStack(spacing: 5) {
            if let ws = workspaceDisplayName {
                Text(ws)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .truncationMode(.tail)
                Text("/")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                    .fixedSize()
            }
            Text(viewModel.currentTitle)
                .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1)
                .truncationMode(.tail)
        }
    }

    @ViewBuilder
    private var principalContent: some View {
        let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
        let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
        HStack(spacing: 8) {
            if viewModel.turns.count >= 2 {
                Button(action: onOpenNavigator) {
                    breadcrumbTitle
                }
                .buttonStyle(.plain)
            } else {
                breadcrumbTitle
            }

            if let origin = viewModel.branchOrigin, origin.isSideQuestion {
                Button {
                    if !origin.parentCascadeId.isEmpty {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        NotificationCenter.default.post(name: .openConversationById, object: origin.parentCascadeId)
                    }
                } label: {
                    HStack(spacing: 3) {
                        Image(systemName: "questionmark.bubble")
                            .font(.system(size: 10, weight: .medium))
                        Text(String(localized: "回主会话"))
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                            .lineLimit(1)
                    }
                    .foregroundColor(OnyxTheme.primary)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(OnyxTheme.frame)
                    .clipShape(radii.fieldShape)
                    .overlay(radii.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
                }
                .buttonStyle(.plain)
            } else if viewModel.turns.count >= 2 {
                Button(action: onOpenNavigator) {
                    HStack(spacing: 3) {
                        Text(String(localized: "第 \(scrollHUD.currentVisibleTurnIndex)/\(viewModel.turns.count) 轮"))
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium).monospacedDigit())
                            .foregroundColor(OnyxTheme.inkSecondary)
                            .lineLimit(1)
                        Image(systemName: "chevron.down")
                            .font(.system(size: 8, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(OnyxTheme.frame)
                    .clipShape(radii.fieldShape)
                    .overlay(radii.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "当前第 \(scrollHUD.currentVisibleTurnIndex) 轮，共 \(viewModel.turns.count) 轮，点击打开步骤大纲"))
            }

            if let meter = viewModel.contextMeter,
               settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                ContextRingCapsuleView(
                    meter: meter,
                    isRunning: isRunning,
                    hasPendingInteraction: hasPending
                ) {
                    onOpenContextAudit()
                }
            }
        }
    }
}
