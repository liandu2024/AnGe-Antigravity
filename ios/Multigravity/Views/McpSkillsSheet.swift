import SwiftUI

public struct McpSkillsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    @State private var settings = AppSettings.shared
    
    @State private var selectedTab: Tab = .mcp
    @State private var searchText: String = ""
    @State private var isLoading: Bool = false
    @State private var errorMessage: String? = nil
    
    @State private var mcpServers: [McpServerState] = []
    @State private var skills: [SkillInfo] = []
    @State private var plugins: [CascadePluginItem] = []
    @State private var pluginProviders: [PluginAuthProviderItem] = []
    @State private var pluginPermissionGrants: [PluginPermissionGrantItem] = []
    @State private var revokingGrantIds: Set<String> = []
    @State private var automations: [AutomationSidecarItem] = []
    @State private var automationEvents: [AutomationEventItem] = []
    @State private var backgroundTasks: [GlobalBackgroundTaskItem] = []
    
    @State private var expandedServerNames: Set<String> = []
    @State private var expandedToolIds: Set<String> = []
    @State private var viewingSkill: SkillInfo? = nil
    @State private var installingPluginIds: Set<String> = []
    @State private var managingAutomationNames: Set<String> = []
    
    @State private var expandedLogTaskIds: Set<String> = []
    @State private var taskLogs: [String: String] = [:]
    @State private var loadingLogTaskIds: Set<String> = []
    @State private var stoppingTaskIds: Set<String> = []
    @State private var copiedTaskId: String? = nil

    // Phase 3 State (MCP toggle, Agent Memories CRUD, Automation CRUD)
    @State private var togglingMcpNames: Set<String> = []
    @State private var memories: [MemoryRuleItem] = []
    @State private var showMemoryEditor: Bool = false
    @State private var editingMemory: MemoryRuleItem? = nil
    @State private var pendingDeleteMemory: MemoryRuleItem? = nil
    @State private var memScope: String = "memory"
    @State private var memTitle: String = ""
    @State private var memContent: String = ""
    @State private var isSavingMemory: Bool = false
    @State private var showCreateAutomation: Bool = false
    @State private var pendingDeleteAutomation: AutomationSidecarItem? = nil
    private struct AutomationNavSelection: Hashable {
        let sidecarId: String
        let openPromptEditor: Bool
    }
    @State private var selectedAutomation: AutomationNavSelection? = nil
    @State private var showStopAllTasksConfirm: Bool = false
    @State private var pendingStopDaemonTask: GlobalBackgroundTaskItem? = nil
    @State private var actionErrorMessage: String? = nil
    @State private var noticeToastMessage: String? = nil
    @State private var noticeToastSeq: Int = 0

    // Phase 4 State (Marketplace search, Plugin uninstall, Plugin/MCP OAuth)
    private struct OAuthSheetContext: Identifiable {
        let id = UUID()
        let title: String
        let authUrl: String
        let isLoopbackCallback: Bool
        let mcpServerName: String?
    }
    @State private var marketplaceItems: [MarketplaceItem] = []
    @State private var isLoadingMarketplace: Bool = false
    @State private var hasLoadedMarketplace: Bool = false
    @State private var marketplaceDisabledReason: String? = nil
    @State private var pendingDeletePlugin: CascadePluginItem? = nil
    @State private var deletingPluginIds: Set<String> = []
    @State private var oauthSheetContext: OAuthSheetContext? = nil
    @State private var busyAuthKeys: Set<String> = []
    
    private let currentConversationId: String?
    private let hasActiveSwarm: Bool
    private let onSelectConversation: ((String) -> Void)?
    private let onTasksChanged: (([GlobalBackgroundTaskItem]) -> Void)?
    private let onOpenSwarm: (() -> Void)?
    
    public enum Tab: String, CaseIterable, Identifiable {
        case mcp = "MCP"
        case skills = "技能"
        case plugins = "插件"
        case automations = "定时"
        case tasks = "任务"
        public var id: String { rawValue }
    }
    
    public init(
        initialTab: Tab = .mcp,
        currentConversationId: String? = nil,
        hasActiveSwarm: Bool = false,
        onSelectConversation: ((String) -> Void)? = nil,
        onTasksChanged: (([GlobalBackgroundTaskItem]) -> Void)? = nil,
        onOpenSwarm: (() -> Void)? = nil
    ) {
        self._selectedTab = State(initialValue: initialTab)
        self._mcpServers = State(initialValue: CacheManager.shared.loadMcpServers())
        self._skills = State(initialValue: CacheManager.shared.loadSkills())
        self.currentConversationId = currentConversationId
        self.hasActiveSwarm = hasActiveSwarm
        self.onSelectConversation = onSelectConversation
        self.onTasksChanged = onTasksChanged
        self.onOpenSwarm = onOpenSwarm
    }
    
    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: String(localized: "工具与任务看板"),
                    showBottomDivider: false,
                    onDismiss: { dismiss() }
                ) {
                    OnyxIconActionButton(
                        systemName: "arrow.clockwise",
                        isDisabled: isLoading,
                        accessibilityLabel: String(localized: "刷新")
                    ) {
                        Task { await loadData() }
                    }
                }

                // Segmented control
                OnyxSegmentedControl(
                    selection: $selectedTab,
                    options: [
                        OnyxSegmentOption(.mcp, title: "MCP"),
                        OnyxSegmentOption(.skills, title: String(localized: "技能")),
                        OnyxSegmentOption(.plugins, title: String(localized: "插件")),
                        OnyxSegmentOption(.automations, title: String(localized: "定时")),
                        OnyxSegmentOption(.tasks, title: String(localized: "任务"))
                    ]
                )
                .onChange(of: selectedTab) { _, newTab in
                    if newTab == .plugins && !hasLoadedMarketplace && !isLoadingMarketplace {
                        Task { await loadMarketplace(query: searchText) }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 2)
                .padding(.bottom, 8)

                // Onyx Search bar
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundColor(OnyxTheme.inkTertiary)
                    TextField(searchPrompt, text: $searchText)
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    if !searchText.isEmpty {
                        Button {
                            searchText = ""
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .font(.system(size: 14))
                                .foregroundColor(OnyxTheme.inkTertiary)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 11)
                .padding(.vertical, 8)
                .background(OnyxTheme.surface)
                .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                        .stroke(OnyxTheme.border, lineWidth: 0.7)
                )
                .padding(.horizontal, 16)
                .padding(.bottom, 10)

                OnyxHairlineDivider()

                // Content
                if isLoading && mcpServers.isEmpty && skills.isEmpty && backgroundTasks.isEmpty {
                    Spacer()
                    ProgressView("正在检测已连接服务与后台任务...")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkMuted)
                    Spacer()
                } else if let error = errorMessage, mcpServers.isEmpty && skills.isEmpty && plugins.isEmpty && automations.isEmpty && backgroundTasks.isEmpty {
                    errorStateView(error)
                } else {
                    ScrollView(showsIndicators: false) {
                        LazyVStack(alignment: .leading, spacing: 16) {
                            switch selectedTab {
                            case .mcp:
                                mcpServersSection
                            case .skills:
                                skillsSection
                            case .plugins:
                                pluginsSection
                            case .automations:
                                automationsSection
                            case .tasks:
                                backgroundTasksSection
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.top, 14)
                        .padding(.bottom, 28)
                    }
                    .refreshable {
                        await loadData()
                    }
                }
            }
            .background(OnyxTheme.shell.ignoresSafeArea())
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(item: $selectedAutomation) { nav in
                if let sidecar = automations.first(where: { $0.id == nav.sidecarId }) {
                    AutomationDetailView(
                        sidecar: sidecar,
                        allEvents: automationEvents,
                        initialEditPrompt: nav.openPromptEditor,
                        onRefresh: {
                            await refreshAutomations()
                        },
                        onDeleted: {
                            selectedAutomation = nil
                        },
                        onSelectConversation: { cid in
                            dismiss()
                            onSelectConversation?(cid)
                        }
                    )
                } else {
                    Text("任务不存在或已删除")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
            }
            .sheet(item: $viewingSkill) { skill in
                skillDetailSheet(skill)
            }
            .sheet(isPresented: $showMemoryEditor) {
                memoryEditorSheet
            }
            .sheet(isPresented: $showCreateAutomation) {
                CreateAutomationSheet(
                    existingIds: Set(automations.map(\.id)),
                    onCreated: {
                        await refreshAutomations()
                    }
                )
            }
            .sheet(item: $oauthSheetContext) { ctx in
                OAuthHybridSheet(
                    title: ctx.title,
                    authUrl: ctx.authUrl,
                    isLoopbackCallback: ctx.isLoopbackCallback,
                    mcpServerName: ctx.mcpServerName,
                    onCompleted: {
                        Task { await loadData() }
                    }
                )
            }
            .confirmationDialog(
                "确认卸载插件？",
                isPresented: Binding(
                    get: { pendingDeletePlugin != nil },
                    set: { if !$0 { pendingDeletePlugin = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingDeletePlugin
            ) { plugin in
                Button("卸载", role: .destructive) {
                    uninstallPlugin(plugin)
                    pendingDeletePlugin = nil
                }
                Button("取消", role: .cancel) {
                    pendingDeletePlugin = nil
                }
            } message: { plugin in
                Text("将从电脑端移除插件「\(plugin.name)」。")
            }
            .alert(
                "确认删除记忆条目？",
                isPresented: Binding(
                    get: { pendingDeleteMemory != nil },
                    set: { if !$0 { pendingDeleteMemory = nil } }
                ),
                presenting: pendingDeleteMemory
            ) { item in
                Button("取消", role: .cancel) {
                    pendingDeleteMemory = nil
                }
                Button("删除", role: .destructive) {
                    deleteMemoryItem(item)
                    pendingDeleteMemory = nil
                }
            } message: { item in
                Text("确定要删除「\(item.title)」吗？这会同时删除电脑端对应的规则或记忆文件。")
            }
            .confirmationDialog(
                "确认删除定时任务？",
                isPresented: Binding(
                    get: { pendingDeleteAutomation != nil },
                    set: { if !$0 { pendingDeleteAutomation = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingDeleteAutomation
            ) { item in
                Button("删除", role: .destructive) {
                    deleteAutomationItem(item)
                    pendingDeleteAutomation = nil
                }
                Button("取消", role: .cancel) {
                    pendingDeleteAutomation = nil
                }
            } message: { item in
                Text("确定要删除定时任务「\(item.name)」吗？删除后将停止调度并移除该任务配置。")
            }
            .confirmationDialog(
                "停止全部后台任务？",
                isPresented: $showStopAllTasksConfirm,
                titleVisibility: .visible
            ) {
                Button("全部停止", role: .destructive) {
                    let list = filteredBackgroundTasks
                    Task { await stopAllBackgroundTasks(list) }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("将终止当前列表中所有会话的运行命令与常驻守护进程，未保存的运行状态可能会中断。")
            }
            .confirmationDialog(
                "停止常驻服务？",
                isPresented: Binding(
                    get: { pendingStopDaemonTask != nil },
                    set: { if !$0 { pendingStopDaemonTask = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingStopDaemonTask
            ) { task in
                Button("停止服务", role: .destructive) {
                    Task { await stopSingleTask(task) }
                    pendingStopDaemonTask = nil
                }
                Button("取消", role: .cancel) {
                    pendingStopDaemonTask = nil
                }
            } message: { task in
                Text("「\(task.displayTitle)」为常驻守护任务，终止后对应本地服务或监听端口将下线。")
            }
            .alert("操作失败", isPresented: Binding(
                get: { actionErrorMessage != nil },
                set: { if !$0 { actionErrorMessage = nil } }
            )) {
                Button("确定", role: .cancel) { actionErrorMessage = nil }
            } message: {
                Text(actionErrorMessage ?? "")
            }
            .task {
                await loadData()
            }
        }
        .overlay(alignment: .center) {
            if let msg = noticeToastMessage {
                HStack(spacing: 8) {
                    Image(systemName: "info.circle.fill")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.orange)
                    Text(msg)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundColor(.primary)
                        .lineLimit(2)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .background(.ultraThinMaterial)
                .clipShape(radii.fieldShape)
                .overlay(
                    radii.fieldShape
                        .stroke(Color.primary.opacity(0.1), lineWidth: 0.7)
                )
                .shadow(color: Color.black.opacity(0.18), radius: 14, x: 0, y: 6)
                .padding(.horizontal, 24)
                .allowsHitTesting(false)
                .transition(.scale(scale: 0.88).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.3, dampingFraction: 0.82), value: noticeToastMessage)
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
    }
    
    private var searchPrompt: String {
        switch selectedTab {
        case .mcp: return String(localized: "搜索 MCP 服务或工具名称")
        case .skills: return String(localized: "搜索技能名称或描述")
        case .plugins: return String(localized: "搜索插件名称或描述")
        case .automations: return String(localized: "搜索定时任务或表达式")
        case .tasks: return String(localized: "搜索命令、会话标题或工作区")
        }
    }
    
    // MARK: - MCP Servers Section
    
    private var filteredMcpServers: [McpServerState] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return mcpServers }
        return mcpServers.filter { server in
            server.spec.serverName.lowercased().contains(q) ||
            (server.serverInfo?.name?.lowercased().contains(q) == true) ||
            (server.instructions?.lowercased().contains(q) == true) ||
            (server.tools?.contains { tool in
                tool.name.lowercased().contains(q) || (tool.description?.lowercased().contains(q) == true)
            } == true)
        }
    }
    
    @ViewBuilder
    private var mcpServersSection: some View {
        if filteredMcpServers.isEmpty {
            OnyxGroupedCard(padding: 24) {
                VStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 28))
                        .foregroundColor(OnyxTheme.inkTertiary)
                    Text("未找到匹配的 MCP 服务或工具")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .frame(maxWidth: .infinity)
            }
        } else {
            ForEach(filteredMcpServers) { server in
                let isToolsExpanded = expandedServerNames.contains(server.spec.serverName) || !searchText.isEmpty
                OnyxGroupedCard {
                    // Server summary row
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            Text(server.spec.serverName)
                                .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)

                            if let ver = server.serverInfo?.version, !ver.isEmpty {
                                OnyxMonochromeBadge("v\(ver)", tone: .muted, monospaced: true)
                            }

                            Spacer(minLength: 4)

                            HStack(spacing: 4) {
                                Circle()
                                    .fill(server.isReady ? OnyxTheme.success : OnyxTheme.warning)
                                    .frame(width: 6, height: 6)
                                Text(server.statusTitle)
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                    .lineLimit(1)
                                    .foregroundColor(server.isReady ? OnyxTheme.success : OnyxTheme.warning)
                            }
                            .fixedSize(horizontal: true, vertical: false)
                            .layoutPriority(1)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 3)
                            .background((server.isReady ? OnyxTheme.success : OnyxTheme.warning).opacity(0.1))
                            .clipShape(radii.microShape)

                            Toggle("", isOn: Binding(
                                get: { server.spec.disabled != true },
                                set: { nextEnabled in
                                    toggleMcp(server.spec.serverName, enabled: nextEnabled)
                                }
                            ))
                            .labelsHidden()
                            .tint(OnyxTheme.inkPrimary)
                            .scaleEffect(0.84)
                            .disabled(togglingMcpNames.contains(server.spec.serverName))
                        }

                        if let instructions = server.instructions, !instructions.isEmpty {
                            Text(instructions)
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(2)
                        }

                        if let cmd = server.spec.command, !cmd.isEmpty {
                            Text(cmd.split(separator: "/").last.map(String.init) ?? cmd)
                                .font(OnyxFont.mono(OnyxFont.xs))
                                .foregroundColor(OnyxTheme.inkTertiary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                    }
                    .padding(14)
                    .contextMenu {
                        Button {
                            startMcpOAuthFlow(serverName: server.spec.serverName)
                        } label: {
                            Label("OAuth 授权 / 重连", systemImage: "key.fill")
                        }
                        Button(role: .destructive) {
                            disconnectMcpOAuthFlow(serverName: server.spec.serverName)
                        } label: {
                            Label("断开 OAuth", systemImage: "xmark.shield")
                        }
                    }

                    OnyxHairlineDivider()

                    // Tools list
                    if let tools = server.tools, !tools.isEmpty {
                        Button {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                if expandedServerNames.contains(server.spec.serverName) {
                                    expandedServerNames.remove(server.spec.serverName)
                                } else {
                                    expandedServerNames.insert(server.spec.serverName)
                                }
                            }
                        } label: {
                            HStack(spacing: 8) {
                                Image(systemName: "wrench.and.screwdriver")
                                    .font(.system(size: 13, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Text("可用工具清单 (\(tools.count))")
                                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                Image(systemName: "chevron.down")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkTertiary)
                                    .rotationEffect(.degrees(isToolsExpanded ? 180 : 0))
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 11)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)

                        if isToolsExpanded {
                            OnyxHairlineDivider()
                            VStack(spacing: 0) {
                                ForEach(Array(tools.enumerated()), id: \.element.id) { idx, tool in
                                    toolItemView(tool)
                                        .padding(.horizontal, 14)
                                        .padding(.vertical, 10)
                                    if idx < tools.count - 1 {
                                        OnyxHairlineDivider(leadingInset: 14)
                                    }
                                }
                            }
                        }
                    } else {
                        Text("暂无注册工具")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 11)
                    }
                }
            }
        }
    }

    // MARK: - Tool Item View

    private func toolItemView(_ tool: McpToolDefinition) -> some View {
        let isExpanded = expandedToolIds.contains(tool.id)
        let params = tool.parsedParameters

        return VStack(alignment: .leading, spacing: 6) {
            Button(action: {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if isExpanded {
                    expandedToolIds.remove(tool.id)
                } else {
                    expandedToolIds.insert(tool.id)
                }
            }) {
                HStack(alignment: .top, spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text(tool.name)
                                .font(OnyxFont.mono(OnyxFont.compact, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)

                            if !params.isEmpty {
                                OnyxMonochromeBadge("\(params.count) 参数", tone: .muted)
                            }
                        }

                        if let desc = tool.description, !desc.isEmpty {
                            Text(desc)
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(isExpanded ? nil : 2)
                        }
                    }

                    Spacer()

                    Image(systemName: "chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkTertiary)
                        .rotationEffect(.degrees(isExpanded ? 180 : 0))
                        .padding(.top, 4)
                }
            }
            .buttonStyle(.plain)

            // Expanded Parameters List
            if isExpanded {
                if params.isEmpty {
                    Text("无输入参数（直接调用）")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkTertiary)
                        .padding(.leading, 8)
                        .padding(.vertical, 4)
                } else {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("参数定义：")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkMuted)

                        ForEach(params, id: \.name) { param in
                            HStack(alignment: .top, spacing: 6) {
                                Text(param.name)
                                    .font(OnyxFont.mono(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)

                                if param.isRequired {
                                    OnyxMonochromeBadge(String(localized: "必填"), tone: .semantic(OnyxTheme.error))
                                }

                                Text("(\(param.type))")
                                    .font(OnyxFont.mono(OnyxFont.xs))
                                    .foregroundColor(OnyxTheme.inkMuted)

                                Spacer()

                                if let def = param.defaultValue {
                                    Text("默认: \(def)")
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkTertiary)
                                }
                            }

                            if !param.description.isEmpty {
                                Text(param.description)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .padding(.leading, 8)
                            }

                            OnyxHairlineDivider()
                        }
                    }
                    .padding(10)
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

    // MARK: - Skills Section

    private var filteredSkills: [SkillInfo] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return skills }
        return skills.filter {
            $0.name.lowercased().contains(q) ||
            ($0.description?.lowercased().contains(q) == true)
        }
    }

    @ViewBuilder
    private var skillsSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "Agent 记忆与规则库 (\(memories.count))")) {
                Button("+ 添加") {
                    editingMemory = nil
                    memScope = "memory"
                    memTitle = ""
                    memContent = ""
                    showMemoryEditor = true
                }
                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 4, horizontalPadding: 10))
            }

            OnyxGroupedCard {
                if memories.isEmpty {
                    Text("暂无全局或记忆条目，可点击「+ 添加」创建")
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(14)
                } else {
                    ForEach(Array(memories.enumerated()), id: \.element.id) { idx, item in
                        VStack(alignment: .leading, spacing: 5) {
                            HStack(spacing: 6) {
                                OnyxMonochromeBadge(item.scope, tone: .outlined)
                                Text(item.title)
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                                Spacer()
                                if !item.isReadOnly {
                                    Button("编辑") {
                                        editingMemory = item
                                        memScope = item.scope
                                        memTitle = item.title
                                        memContent = item.content
                                        showMemoryEditor = true
                                    }
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .buttonStyle(.plain)
                                    Button("删除", role: .destructive) {
                                        pendingDeleteMemory = item
                                    }
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.error)
                                    .buttonStyle(.plain)
                                }
                            }
                            if !item.content.isEmpty {
                                Text(item.content)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(3)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 11)

                        if idx < memories.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
            }
        }

        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "已装载技能 (\(filteredSkills.count))"))

            if filteredSkills.isEmpty {
                OnyxGroupedCard(padding: 24) {
                    VStack(spacing: 8) {
                        Image(systemName: "sparkles")
                            .font(.system(size: 28))
                            .foregroundColor(OnyxTheme.inkTertiary)
                        Text("未找到匹配的技能")
                            .font(OnyxFont.sans(OnyxFont.base))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .frame(maxWidth: .infinity)
                }
            } else {
                OnyxGroupedCard {
                    ForEach(Array(filteredSkills.enumerated()), id: \.element.id) { idx, skill in
                        Button(action: {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            viewingSkill = skill
                        }) {
                            VStack(alignment: .leading, spacing: 5) {
                                HStack(alignment: .center, spacing: 8) {
                                    Text(skill.name)
                                        .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                                        .foregroundColor(OnyxTheme.inkPrimary)

                                    OnyxMonochromeBadge(
                                        skill.locationCategory,
                                        tone: skill.isBuiltin ? .muted : .outlined
                                    )

                                    Spacer()

                                    Image(systemName: "chevron.right")
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkTertiary)
                                }

                                if let desc = skill.description, !desc.isEmpty {
                                    Text(desc)
                                        .font(OnyxFont.sans(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .lineLimit(3)
                                }

                                if let path = skill.path, !path.isEmpty {
                                    Text(path)
                                        .font(OnyxFont.mono(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkTertiary)
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                }
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 12)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)

                        if idx < filteredSkills.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
            }
        }
    }

    // MARK: - Skill Detail Sheet

    private func skillDetailSheet(_ skill: SkillInfo) -> some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: skill.name,
                subtitle: skill.path,
                subtitleMonospaced: true,
                showBottomDivider: true,
                onDismiss: { viewingSkill = nil }
            ) {
                OnyxMonochromeBadge(skill.locationCategory, tone: skill.isBuiltin ? .muted : .outlined)
            }

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    if let desc = skill.description, !desc.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "概述"))
                            OnyxGroupedCard(padding: 14) {
                                Text(desc)
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                    }

                    if let content = skill.content, !content.isEmpty {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "SKILL.md 规则指令"))
                            OnyxGroupedCard(padding: 14) {
                                Text(content)
                                    .font(OnyxFont.mono(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .textSelection(.enabled)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                    }
                }
                .padding(16)
            }
        }
        .onyxSheetSurface()
    }
    
    // MARK: - Plugins Section

    private var filteredPlugins: [CascadePluginItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return plugins }
        return plugins.filter { p in
            p.id.lowercased().contains(q) ||
            p.name.lowercased().contains(q) ||
            p.description.lowercased().contains(q)
        }
    }

    @ViewBuilder
    private var pluginsSection: some View {
        if !pluginProviders.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                OnyxSectionHeader(String(localized: "已授权服务账号"))
                OnyxGroupedCard {
                    ForEach(Array(pluginProviders.enumerated()), id: \.element.id) { idx, provider in
                        VStack(alignment: .leading, spacing: 6) {
                            HStack {
                                Image(systemName: (provider.signedIn && !provider.needsAuth) ? "checkmark.seal.fill" : "exclamationmark.circle")
                                    .foregroundColor((provider.signedIn && !provider.needsAuth) ? OnyxTheme.success : OnyxTheme.warning)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(provider.name)
                                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                    if let ident = provider.identity, !ident.isEmpty {
                                        Text(ident)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .lineLimit(1)
                                    }
                                }
                                Spacer()
                                if busyAuthKeys.contains(provider.id) {
                                    ProgressView().scaleEffect(0.75)
                                } else {
                                    Button(provider.signedIn && !provider.needsAuth ? String(localized: "重连") : String(localized: "登录")) {
                                        startPluginAuthFlow(provider: provider, accountId: nil, addAccount: false)
                                    }
                                    .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 10))
                                }
                            }

                            if !provider.accounts.isEmpty {
                                ForEach(provider.accounts) { acc in
                                    HStack(spacing: 6) {
                                        Image(systemName: acc.isDefault == true ? "checkmark.circle.fill" : "person.circle")
                                            .font(.system(size: 12))
                                            .foregroundColor(acc.isDefault == true ? OnyxTheme.success : OnyxTheme.inkMuted)
                                        Text(acc.displayLabel)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .lineLimit(1)
                                        Spacer()
                                        if acc.isDefault != true {
                                            Button("设为默认") {
                                                setDefaultPluginAccount(provider: provider, accountId: acc.accountId)
                                            }
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .buttonStyle(.plain)
                                        }
                                    }
                                    .padding(.leading, 22)
                                }
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)
                        .contextMenu {
                            Button {
                                startPluginAuthFlow(provider: provider, accountId: nil, addAccount: false)
                            } label: {
                                Label("OAuth 重新授权", systemImage: "key.fill")
                            }
                            Button {
                                startPluginAuthFlow(provider: provider, accountId: nil, addAccount: true)
                            } label: {
                                Label("添加新账号", systemImage: "person.badge.plus")
                            }
                            if provider.signedIn {
                                Button(role: .destructive) {
                                    signOutPluginAuthFlow(provider: provider, accountId: nil)
                                } label: {
                                    Label("退出登录", systemImage: "rectangle.portrait.and.arrow.right")
                                }
                            }
                        }

                        if idx < pluginProviders.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
            }
        }

        if !pluginPermissionGrants.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                OnyxSectionHeader(String(localized: "已授权插件权限 (\(pluginPermissionGrants.count))"))
                OnyxGroupedCard {
                    ForEach(Array(pluginPermissionGrants.enumerated()), id: \.element.id) { idx, item in
                        HStack(alignment: .center, spacing: 10) {
                            VStack(alignment: .leading, spacing: 3) {
                                HStack(spacing: 6) {
                                    Text(item.displayTitle)
                                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .lineLimit(2)
                                    OnyxMonochromeBadge(item.scopeLabel, tone: .outlined)
                                }
                                if let res = item.resourceName, !res.isEmpty {
                                    Text(res)
                                        .font(OnyxFont.mono(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .lineLimit(1)
                                } else if item.anyResource {
                                    Text("全部资源")
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                            }
                            Spacer(minLength: 8)
                            Button(role: .destructive) {
                                revokePluginGrant(item)
                            } label: {
                                if revokingGrantIds.contains(item.id) {
                                    ProgressView().scaleEffect(0.7)
                                } else {
                                    Text("撤销")
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                }
                            }
                            .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 10, isDestructive: true))
                            .disabled(revokingGrantIds.contains(item.id))
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)

                        if idx < pluginPermissionGrants.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
            }
        }

        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(String(localized: "已装载插件 (\(filteredPlugins.count))"))
            if filteredPlugins.isEmpty {
                OnyxGroupedCard(padding: 24) {
                    VStack(spacing: 8) {
                        Image(systemName: "puzzlepiece.extension")
                            .font(.system(size: 28))
                            .foregroundColor(OnyxTheme.inkTertiary)
                        Text("暂无插件或未找到匹配项")
                            .font(OnyxFont.sans(OnyxFont.base))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .frame(maxWidth: .infinity)
                }
            } else {
                OnyxGroupedCard {
                    ForEach(Array(filteredPlugins.enumerated()), id: \.element.id) { idx, plugin in
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(alignment: .center, spacing: 8) {
                                Text(plugin.name)
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.9)

                                Spacer(minLength: 8)

                                if !plugin.installed {
                                    Button(action: { installPlugin(plugin.id) }) {
                                        if installingPluginIds.contains(plugin.id) {
                                            ProgressView().scaleEffect(0.7)
                                        } else {
                                            Text("安装")
                                                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                                .lineLimit(1)
                                        }
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 12))
                                    .fixedSize(horizontal: true, vertical: false)
                                    .layoutPriority(1)
                                    .disabled(installingPluginIds.contains(plugin.id))
                                } else if (plugin.id.lowercased() == "swarm" || plugin.name.lowercased() == "swarm"),
                                          hasActiveSwarm,
                                          let onOpenSwarm {
                                    Button(action: {
                                        dismiss()
                                        onOpenSwarm()
                                    }) {
                                        Text("打开看板")
                                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 12))
                                    .fixedSize(horizontal: true, vertical: false)
                                    .layoutPriority(1)
                                }
                            }

                            HStack(spacing: 6) {
                                if plugin.installed {
                                    OnyxMonochromeBadge(
                                        plugin.enabled ? String(localized: "已启用") : String(localized: "已停用"),
                                        tone: plugin.enabled ? .semantic(OnyxTheme.success) : .muted
                                    )
                                }

                                if let ver = plugin.version, !ver.isEmpty {
                                    Text("v\(ver)")
                                        .font(OnyxFont.mono(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .fixedSize(horizontal: true, vertical: false)
                                }

                                Text(plugin.id)
                                    .font(OnyxFont.mono(OnyxFont.xs))
                                    .foregroundColor(OnyxTheme.inkTertiary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }

                            if !plugin.description.isEmpty {
                                Text(plugin.description)
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(3)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)
                        .contextMenu {
                            if plugin.installed && plugin.kind != "builtin" {
                                Button(role: .destructive) {
                                    pendingDeletePlugin = plugin
                                } label: {
                                    Label("卸载插件", systemImage: "trash")
                                }
                            }
                        }

                        if idx < filteredPlugins.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
            }
        }

        // Agent Marketplace Discovery & Search
        VStack(alignment: .leading, spacing: 0) {
            OnyxSectionHeader(
                searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                    ? String(localized: "插件市场推荐")
                    : String(localized: "插件市场搜索结果")
            ) {
                Button(isLoadingMarketplace ? String(localized: "加载中...") : String(localized: "搜索市场")) {
                    Task { await loadMarketplace(query: searchText) }
                }
                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                .foregroundColor(OnyxTheme.inkPrimary)
                .buttonStyle(.plain)
                .disabled(isLoadingMarketplace)
            }

            OnyxGroupedCard {
                if let disabledMsg = marketplaceDisabledReason {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "lock.shield")
                            .font(.system(size: 14))
                            .foregroundColor(OnyxTheme.warning)
                        Text(disabledMsg)
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .padding(14)
                } else if isLoadingMarketplace && marketplaceItems.isEmpty {
                    HStack(spacing: 8) {
                        ProgressView().scaleEffect(0.8)
                        Text("正在查询官方插件市场...")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(14)
                } else if marketplaceItems.isEmpty {
                    Button {
                        Task { await loadMarketplace(query: searchText) }
                    } label: {
                        HStack(spacing: 8) {
                            Image(systemName: "bag.badge.plus")
                                .font(.system(size: 14, weight: .medium))
                            Text(
                                searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                                    ? String(localized: "点击浏览官方精选插件")
                                    : String(localized: "在官方市场中搜索「\(searchText)」")
                            )
                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                            Spacer()
                            Image(systemName: "chevron.right")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkTertiary)
                        }
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .padding(14)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                } else {
                    ForEach(Array(marketplaceItems.enumerated()), id: \.element.id) { idx, item in
                        VStack(alignment: .leading, spacing: 5) {
                            HStack(spacing: 8) {
                                Text(item.name)
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                                Spacer()
                                if item.isInstalled {
                                    OnyxMonochromeBadge(String(localized: "已安装"), tone: .semantic(OnyxTheme.success))
                                } else {
                                    Button {
                                        installPlugin(item.id)
                                    } label: {
                                        if installingPluginIds.contains(item.id) {
                                            ProgressView().scaleEffect(0.7)
                                        } else {
                                            Text("安装")
                                                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                        }
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 5, horizontalPadding: 11))
                                    .disabled(installingPluginIds.contains(item.id))
                                }
                            }
                            if let desc = item.description, !desc.isEmpty {
                                Text(desc)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(2)
                            }
                            HStack(spacing: 8) {
                                if let author = item.author, !author.isEmpty {
                                    Text(author)
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                                Text(item.id)
                                    .font(OnyxFont.mono(OnyxFont.xs))
                                    .foregroundColor(OnyxTheme.inkTertiary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)

                        if idx < marketplaceItems.count - 1 {
                            OnyxHairlineDivider(leadingInset: 14)
                        }
                    }
                }
            }
        }
    }

    @MainActor
    private func loadMarketplace(query: String) async {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        isLoadingMarketplace = true
        defer { isLoadingMarketplace = false; hasLoadedMarketplace = true }
        do {
            marketplaceDisabledReason = nil
            marketplaceItems = try await APIClient.shared.searchMarketplace(query: query, baseURL: url)
        } catch {
            let desc = error.localizedDescription
            let guide = ErrorDiagnostics.diagnose(message: desc)
            let lower = desc.lowercased()
            let isPolicyBlocked = guide.category == .policyBlocked
                || lower.contains("marketplace_disabled")
                || lower.contains("admin_policy_blocked")
                || lower.contains("administrator")
                || lower.contains("禁用插件市场")
                || lower.contains("停用外掛市場")
                || lower.contains("policy")
            if isPolicyBlocked {
                marketplaceDisabledReason = guide.category == .policyBlocked ? guide.summary : desc
                marketplaceItems = []
            } else if case APIError.serverError(let sc, _) = error, sc == 403 {
                marketplaceDisabledReason = String(localized: "管理员策略已禁用官方插件市场")
                marketplaceItems = []
            } else {
                actionErrorMessage = desc
            }
        }
    }

    private func uninstallPlugin(_ plugin: CascadePluginItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        deletingPluginIds.insert(plugin.id)
        Task { @MainActor in
            defer { deletingPluginIds.remove(plugin.id) }
            do {
                try await APIClient.shared.deletePlugin(pluginId: plugin.id, baseURL: url)
                plugins.removeAll { $0.id == plugin.id }
                showNoticeToast(String(localized: "已卸载插件 \(plugin.name)"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func startPluginAuthFlow(provider: PluginAuthProviderItem, accountId: String?, addAccount: Bool) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                let resp = try await APIClient.shared.startPluginAuthSignIn(
                    plugin: pluginKey,
                    provider: providerKey,
                    accountId: accountId,
                    addAccount: addAccount,
                    baseURL: url
                )
                if let authUrl = resp.authUrl, !authUrl.isEmpty {
                    oauthSheetContext = OAuthSheetContext(
                        title: provider.name,
                        authUrl: authUrl,
                        isLoopbackCallback: resp.isLoopbackCallback ?? false,
                        mcpServerName: nil
                    )
                } else {
                    actionErrorMessage = String(localized: "未获取到插件授权链接，请点击重试。")
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func signOutPluginAuthFlow(provider: PluginAuthProviderItem, accountId: String?) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                try await APIClient.shared.signOutPluginAuth(plugin: pluginKey, provider: providerKey, accountId: accountId, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已退出 \(provider.name)"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func setDefaultPluginAccount(provider: PluginAuthProviderItem, accountId: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                try await APIClient.shared.setDefaultPluginAuthAccount(plugin: pluginKey, provider: providerKey, accountId: accountId, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已切换默认账号"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func startMcpOAuthFlow(serverName: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        Task { @MainActor in
            do {
                let resp = try await APIClient.shared.startMcpOAuth(serverName: serverName, baseURL: url)
                if let authUrl = resp.authUrl, !authUrl.isEmpty {
                    oauthSheetContext = OAuthSheetContext(
                        title: "MCP: \(serverName)",
                        authUrl: authUrl,
                        isLoopbackCallback: resp.isLoopbackCallback ?? false,
                        mcpServerName: serverName
                    )
                } else {
                    actionErrorMessage = String(localized: "未获取到 MCP 授权链接，请点击重试。")
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func disconnectMcpOAuthFlow(serverName: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        Task { @MainActor in
            do {
                try await APIClient.shared.disconnectMcpOAuth(serverName: serverName, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已断开 \(serverName) OAuth"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func installPlugin(_ id: String) {
        guard let url = settings.serverURL else { return }
        installingPluginIds.insert(id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            _ = try? await APIClient.shared.installPlugin(id: id, conversationId: currentConversationId, autoResume: true, baseURL: url)
            if let refreshed = try? await APIClient.shared.fetchPlugins(baseURL: url) {
                self.plugins = refreshed.plugins
                self.pluginProviders = refreshed.providers
                self.pluginPermissionGrants = refreshed.permissionGrants
            }
            installingPluginIds.remove(id)
        }
    }

    private func revokePluginGrant(_ item: PluginPermissionGrantItem) {
        guard let url = settings.serverURL else { return }
        revokingGrantIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            do {
                try await APIClient.shared.revokePluginPermissionGrant(item, baseURL: url)
                self.pluginPermissionGrants.removeAll { $0.id == item.id }
            } catch {
                self.errorMessage = error.localizedDescription
            }
            revokingGrantIds.remove(item.id)
        }
    }

    // MARK: - Automations Section

    private var filteredAutomations: [AutomationSidecarItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return automations }
        return automations.filter { a in
            a.name.lowercased().contains(q) ||
            (a.description?.lowercased().contains(q) == true) ||
            (a.cronExpression?.lowercased().contains(q) == true) ||
            (a.prompt?.lowercased().contains(q) == true)
        }
    }

    private var scheduledAutomations: [AutomationSidecarItem] {
        filteredAutomations
            .filter { $0.isRunning }
            .sorted { a, b in
                let da = a.nextRunAt.flatMap(AutomationCronHelper.parseDate) ?? .distantFuture
                let db = b.nextRunAt.flatMap(AutomationCronHelper.parseDate) ?? .distantFuture
                if da != db { return da < db }
                return a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            }
    }

    private var pausedAutomations: [AutomationSidecarItem] {
        filteredAutomations
            .filter { !$0.isRunning }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    @ViewBuilder
    private var automationsSection: some View {
        // Desktop-aligned dual creation bar: Create with Prompt (primary) + Manual New
        HStack(spacing: 10) {
            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                dismiss()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                    NotificationCenter.default.post(name: .startAutomationPromptSession, object: nil)
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 13, weight: .semibold))
                    Text("通过提示词创建")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
            }
            .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                showCreateAutomation = true
            } label: {
                HStack(spacing: 5) {
                    Image(systemName: "plus")
                        .font(.system(size: 12, weight: .semibold))
                    Text("手动新建")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
            }
            .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 11, horizontalPadding: 14))
        }

        if filteredAutomations.isEmpty && automationEvents.isEmpty {
            OnyxGroupedCard(padding: 24) {
                VStack(spacing: 8) {
                    Image(systemName: "clock.arrow.2.circlepath")
                        .font(.system(size: 28))
                        .foregroundColor(OnyxTheme.inkTertiary)
                    Text("暂无定时自动化任务或未找到匹配项")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .frame(maxWidth: .infinity)
            }
        } else {
            if !scheduledAutomations.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "计划运行 (\(scheduledAutomations.count))"))
                    OnyxGroupedCard {
                        ForEach(Array(scheduledAutomations.enumerated()), id: \.element.id) { idx, sidecar in
                            automationRow(sidecar)
                                .padding(.horizontal, 14)
                                .padding(.vertical, 12)
                            if idx < scheduledAutomations.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14)
                            }
                        }
                    }
                }
            }

            if !pausedAutomations.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "已暂停 (\(pausedAutomations.count))"))
                    OnyxGroupedCard {
                        ForEach(Array(pausedAutomations.enumerated()), id: \.element.id) { idx, sidecar in
                            automationRow(sidecar)
                                .padding(.horizontal, 14)
                                .padding(.vertical, 12)
                            if idx < pausedAutomations.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14)
                            }
                        }
                    }
                }
            }

            if !automationEvents.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "最近触发记录"))
                    OnyxGroupedCard {
                        ForEach(Array(automationEvents.enumerated()), id: \.element.id) { idx, ev in
                            Button(action: {
                                handleAutomationEventTap(ev)
                            }) {
                                VStack(alignment: .leading, spacing: 4) {
                                    HStack(spacing: 6) {
                                        Circle()
                                            .fill(ev.effectiveRunStatus == "failed" ? OnyxTheme.error : (ev.effectiveRunStatus == "needs_input" ? OnyxTheme.warning : (ev.effectiveRunStatus == "running" ? OnyxTheme.primary : OnyxTheme.success)))
                                            .frame(width: 7, height: 7)
                                        Text(ev.scheduleId)
                                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .lineLimit(1)
                                        Spacer()
                                        if !ev.timestamp.isEmpty {
                                            Text(AutomationCronHelper.formatTimestamp(ev.timestamp))
                                                .font(OnyxFont.sans(OnyxFont.xs))
                                                .monospacedDigit()
                                                .foregroundColor(OnyxTheme.inkMuted)
                                        }
                                    }
                                    let sub = (ev.conversationTitle?.isEmpty == false ? ev.conversationTitle : ev.message) ?? ""
                                    if !sub.isEmpty {
                                        Text(sub)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(ev.effectiveRunStatus == "failed" ? OnyxTheme.error : OnyxTheme.inkMuted)
                                            .lineLimit(2)
                                    }
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 11)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .disabled(ev.conversationId?.isEmpty != false)

                            if idx < automationEvents.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14)
                            }
                        }
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func automationRow(_ sidecar: AutomationSidecarItem) -> some View {
        let isBusy = managingAutomationNames.contains(sidecar.id)
        let hasError = sidecar.status.uppercased() == "ERROR" || (sidecar.lastError?.isEmpty == false)
        let previewText = [sidecar.description, sidecar.prompt]
            .compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }
            .first { !$0.isEmpty }

        HStack(alignment: .center, spacing: 8) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: false)
            } label: {
                VStack(alignment: .leading, spacing: 5) {
                    HStack(spacing: 6) {
                        Text(sidecar.name)
                            .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(2)
                            .fixedSize(horizontal: false, vertical: true)
                        if hasError {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 12))
                                .foregroundColor(OnyxTheme.error)
                        }
                    }

                    HStack(spacing: 6) {
                        if let cron = sidecar.cronExpression, !cron.isEmpty {
                            HStack(spacing: 3) {
                                Image(systemName: "clock")
                                    .font(.system(size: 10))
                                Text(AutomationCronHelper.humanSummary(cron))
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .lineLimit(1)
                            }
                            .foregroundColor(OnyxTheme.inkMuted)
                        }
                        if let projectName = sidecar.projectName, !projectName.isEmpty {
                            Text("· \(projectName)")
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(1)
                        }
                    }

                    if sidecar.nextRunAt?.isEmpty == false || sidecar.lastRunAt?.isEmpty == false {
                        HStack(spacing: 10) {
                            if sidecar.isRunning, let next = sidecar.nextRunAt, !next.isEmpty {
                                Text("下次: \(AutomationCronHelper.formatTimestamp(next))")
                                    .font(OnyxFont.sans(OnyxFont.xs))
                                    .monospacedDigit()
                                    .foregroundColor(OnyxTheme.inkMuted)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                            if let last = sidecar.lastRunAt, !last.isEmpty {
                                Text("上次: \(AutomationCronHelper.formatTimestamp(last))")
                                    .font(OnyxFont.sans(OnyxFont.xs))
                                    .monospacedDigit()
                                    .foregroundColor(OnyxTheme.inkTertiary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                        }
                    }

                    if let preview = previewText {
                        Text(preview)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(2)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            HStack(spacing: 6) {
                if sidecar.isRunning {
                    Button {
                        runNowAutomation(sidecar)
                    } label: {
                        Image(systemName: "play.fill")
                            .font(.system(size: 10, weight: .semibold))
                            .frame(width: 28, height: 28)
                            .background(OnyxTheme.frame)
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .clipShape(Circle())
                            .overlay(Circle().stroke(OnyxTheme.outlineBorder, lineWidth: 0.7))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "立即运行 \(sidecar.name)"))
                    .disabled(isBusy)
                }

                if isBusy {
                    ProgressView().scaleEffect(0.75)
                        .frame(width: 44)
                } else {
                    Toggle("", isOn: Binding(
                        get: { sidecar.isRunning },
                        set: { _ in toggleAutomation(sidecar) }
                    ))
                    .labelsHidden()
                    .tint(OnyxTheme.inkPrimary)
                    .scaleEffect(0.82)
                    .frame(width: 44)
                }

                Image(systemName: "chevron.right")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkTertiary)
            }
        }
        .contextMenu {
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: true)
            } label: {
                Label("编辑执行指令", systemImage: "pencil")
            }
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: false)
            } label: {
                Label("任务详情", systemImage: "info.circle")
            }
            if sidecar.isRunning {
                Button {
                    runNowAutomation(sidecar)
                } label: {
                    Label("立即运行", systemImage: "play.fill")
                }
            }
            Divider()
            Button(role: .destructive) {
                pendingDeleteAutomation = sidecar
            } label: {
                Label("删除任务", systemImage: "trash")
            }
        }
    }

    private func handleAutomationEventTap(_ ev: AutomationEventItem) {
        guard let cid = ev.conversationId, !cid.isEmpty else { return }
        if ev.conversationExists == false {
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
            showNoticeToast(String(localized: "该触发记录对应的会话已删除"))
            return
        }
        dismiss()
        onSelectConversation?(cid)
    }

    private func showNoticeToast(_ msg: String) {
        noticeToastSeq += 1
        let seq = noticeToastSeq
        withAnimation(.spring(response: 0.3, dampingFraction: 0.82)) {
            noticeToastMessage = msg
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.2) {
            if noticeToastSeq == seq {
                withAnimation(.easeOut(duration: 0.2)) {
                    noticeToastMessage = nil
                }
            }
        }
    }

    private func toggleAutomation(_ sidecar: AutomationSidecarItem) {
        guard let url = settings.serverURL else { return }
        let action = sidecar.isRunning ? "stop" : "start"
        managingAutomationNames.insert(sidecar.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { managingAutomationNames.remove(sidecar.id) }
            do {
                _ = try await APIClient.shared.manageAutomation(action: action, sidecarId: sidecar.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    self.automations = refreshed.automations
                    self.automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func runNowAutomation(_ sidecar: AutomationSidecarItem) {
        guard let url = settings.serverURL else { return }
        managingAutomationNames.insert(sidecar.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { managingAutomationNames.remove(sidecar.id) }
            do {
                _ = try await APIClient.shared.manageAutomation(action: "run_now", sidecarId: sidecar.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    self.automations = refreshed.automations
                    self.automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    // MARK: - Background Tasks Section

    private var filteredBackgroundTasks: [GlobalBackgroundTaskItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return backgroundTasks }
        return backgroundTasks.filter { t in
            t.displayTitle.lowercased().contains(q) ||
            t.commandLine.lowercased().contains(q) ||
            t.conversationTitle.lowercased().contains(q) ||
            (t.workspaceName?.lowercased().contains(q) == true)
        }
    }

    @ViewBuilder
    private var backgroundTasksSection: some View {
        let list = filteredBackgroundTasks
        if isLoading && backgroundTasks.isEmpty {
            OnyxGroupedCard(padding: 28) {
                VStack(spacing: 10) {
                    ProgressView()
                    Text("正在同步后台任务...")
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .frame(maxWidth: .infinity)
            }
        } else if list.isEmpty {
            OnyxGroupedCard(padding: 28) {
                VStack(spacing: 10) {
                    Image(systemName: "terminal")
                        .font(.system(size: 28))
                        .foregroundColor(OnyxTheme.inkTertiary)
                    Text(searchText.isEmpty ? String(localized: "当前没有正在运行的后台任务") : String(localized: "未找到匹配的后台任务"))
                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                    if searchText.isEmpty {
                        Text("各会话中执行的后台终端命令、常驻开发服务器与定时任务会实时汇总在此处")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 16)
                    }
                }
                .frame(maxWidth: .infinity)
            }
        } else {
            if list.count > 1 {
                Button(role: .destructive) {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    showStopAllTasksConfirm = true
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "stop.circle")
                        Text("一键停止全部后台任务 (\(list.count))")
                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                    }
                }
                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11, isDestructive: true))
            }

            let currentTasks = list.filter { $0.conversationId == currentConversationId }
            let otherTasks = list.filter { $0.conversationId != currentConversationId }

            if !currentTasks.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "当前会话任务 (\(currentTasks.count))"))
                    OnyxGroupedCard {
                        ForEach(Array(currentTasks.enumerated()), id: \.element.id) { idx, task in
                            backgroundTaskRow(task, isCurrentSession: true)
                                .padding(.horizontal, 14)
                                .padding(.vertical, 12)
                            if idx < currentTasks.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14)
                            }
                        }
                    }
                }
            }

            if !otherTasks.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(currentConversationId != nil ? String(localized: "其他会话任务 (\(otherTasks.count))") : String(localized: "正在运行的后台任务 (\(otherTasks.count))"))
                    OnyxGroupedCard {
                        ForEach(Array(otherTasks.enumerated()), id: \.element.id) { idx, task in
                            backgroundTaskRow(task, isCurrentSession: false)
                                .padding(.horizontal, 14)
                                .padding(.vertical, 12)
                            if idx < otherTasks.count - 1 {
                                OnyxHairlineDivider(leadingInset: 14)
                            }
                        }
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func backgroundTaskRow(_ task: GlobalBackgroundTaskItem, isCurrentSession: Bool) -> some View {
        let isStopping = stoppingTaskIds.contains(task.id)
        let isLogExpanded = expandedLogTaskIds.contains(task.id)
        let isLoadingLog = loadingLogTaskIds.contains(task.id)
        let isCopied = copiedTaskId == task.id

        VStack(alignment: .leading, spacing: 8) {
            // 1. Header: Type Badge + Title + Elapsed + Stop Button
            HStack(alignment: .center, spacing: 6) {
                let badgeTitle = task.isDaemon ? String(localized: "常驻守护") : (task.toolName == "schedule" ? String(localized: "定时任务") : String(localized: "后台命令"))
                let badgeTone: OnyxBadgeTone = task.isDaemon ? .semantic(OnyxTheme.primary) : (task.toolName == "schedule" ? .semantic(OnyxTheme.warning) : .outlined)

                OnyxMonochromeBadge(badgeTitle, tone: badgeTone)

                Text(task.displayTitle)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .lineLimit(1)

                if let elapsed = task.elapsedText {
                    OnyxMonochromeBadge(elapsed, tone: .muted)
                }

                Spacer()

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if task.isDaemon {
                        pendingStopDaemonTask = task
                    } else {
                        Task { await stopSingleTask(task) }
                    }
                } label: {
                    if isStopping {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: "stop.circle.fill")
                            .font(.system(size: 20))
                            .foregroundColor(OnyxTheme.error.opacity(0.9))
                    }
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "停止任务 \(task.displayTitle)"))
                .disabled(isStopping)
            }

            // 2. Session & Workspace Bar (Clickable to jump when not current session)
            Button {
                guard !isCurrentSession, let onSelect = onSelectConversation else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                dismiss()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) {
                    onSelect(task.conversationId)
                }
            } label: {
                HStack(spacing: 5) {
                    Image(systemName: isCurrentSession ? "bubble.left" : "folder")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                    if let ws = task.workspaceName, !ws.isEmpty {
                        Text(ws)
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                        Text("·")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    Text(task.conversationTitle)
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .lineLimit(1)
                    Spacer()
                    if !isCurrentSession && onSelectConversation != nil {
                        HStack(spacing: 2) {
                            Text("跳转会话")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                .lineLimit(1)
                            Image(systemName: "chevron.right")
                                .font(.system(size: 10, weight: .bold))
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(OnyxTheme.inkPrimary)
                    }
                }
                .padding(.horizontal, 9)
                .padding(.vertical, 6)
                .background(OnyxTheme.frame)
                .clipShape(radii.fieldShape)
                .overlay(
                    radii.fieldShape
                        .stroke(OnyxTheme.border, lineWidth: 0.6)
                )
            }
            .buttonStyle(.plain)

            // 3. Command Line + Copy + Log Toggle
            if !task.commandLine.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Text(task.commandLine)
                        .font(OnyxFont.mono(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(3)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(9)
                        .background(OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.6)
                        )

                    HStack(spacing: 12) {
                        Button {
                            UIPasteboard.general.string = task.commandLine
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            copiedTaskId = task.id
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                if copiedTaskId == task.id { copiedTaskId = nil }
                            }
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                                    .font(.system(size: 11))
                                Text(isCopied ? String(localized: "已复制命令") : String(localized: "复制命令"))
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                            .foregroundColor(isCopied ? OnyxTheme.success : OnyxTheme.inkMuted)
                        }
                        .buttonStyle(.plain)

                        if let logUri = task.logUri, !logUri.isEmpty {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if isLogExpanded {
                                    expandedLogTaskIds.remove(task.id)
                                } else {
                                    expandedLogTaskIds.insert(task.id)
                                    Task { await fetchTaskLog(task) }
                                }
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "text.alignleft")
                                        .font(.system(size: 11))
                                    Text(isLogExpanded ? String(localized: "收起终端日志") : String(localized: "查看最新终端日志"))
                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                }
                                .foregroundColor(OnyxTheme.inkPrimary)
                            }
                            .buttonStyle(.plain)
                        }

                        if isLogExpanded {
                            Spacer(minLength: 4)
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await fetchTaskLog(task) }
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "arrow.clockwise")
                                        .font(.system(size: 11, weight: .semibold))
                                    Text("刷新")
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                        .lineLimit(1)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .foregroundColor(OnyxTheme.inkMuted)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }

            // 4. Expanded Log Output Tail
            if isLogExpanded {
                VStack(alignment: .leading, spacing: 4) {
                    if isLoadingLog && taskLogs[task.id] == nil {
                        HStack(spacing: 6) {
                            ProgressView().controlSize(.small)
                            Text("正在读取日志尾部...")
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        .padding(8)
                    } else {
                        let logText = (taskLogs[task.id] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        ScrollView(.vertical, showsIndicators: true) {
                            Text(logText.isEmpty ? String(localized: "（暂无终端日志输出）") : logText)
                                .font(OnyxFont.mono(OnyxFont.xs))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .textSelection(.enabled)
                        }
                        .frame(maxHeight: 160)
                        .padding(10)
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

    private func fetchTaskLog(_ task: GlobalBackgroundTaskItem) async {
        guard let url = settings.serverURL else { return }
        loadingLogTaskIds.insert(task.id)
        defer { loadingLogTaskIds.remove(task.id) }
        if let resp = try? await APIClient.shared.fetchBackgroundTaskLog(
            conversationId: task.conversationId,
            taskId: task.taskId,
            logUri: task.logUri,
            baseURL: url
        ) {
            taskLogs[task.id] = resp.content
        }
    }

    private func stopSingleTask(_ task: GlobalBackgroundTaskItem) async {
        guard let url = settings.serverURL else { return }
        stoppingTaskIds.insert(task.id)
        defer { stoppingTaskIds.remove(task.id) }
        do {
            try await APIClient.shared.stopTask(
                cascadeId: task.conversationId,
                stepIndex: task.stepIndex,
                taskId: task.taskId,
                baseURL: url
            )
            backgroundTasks.removeAll { $0.id == task.id }
            onTasksChanged?(backgroundTasks)
            if let refreshed = try? await APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url) {
                backgroundTasks = refreshed
                onTasksChanged?(refreshed)
            }
        } catch {
            actionErrorMessage = error.localizedDescription
        }
    }

    private func stopAllBackgroundTasks(_ tasks: [GlobalBackgroundTaskItem]) async {
        guard let url = settings.serverURL else { return }
        for t in tasks {
            stoppingTaskIds.insert(t.id)
        }
        var firstError: Error? = nil
        for t in tasks {
            do {
                try await APIClient.shared.stopTask(
                    cascadeId: t.conversationId,
                    stepIndex: t.stepIndex,
                    taskId: t.taskId,
                    baseURL: url
                )
            } catch {
                if firstError == nil { firstError = error }
            }
        }
        stoppingTaskIds.removeAll()
        if let refreshed = try? await APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url) {
            backgroundTasks = refreshed
            onTasksChanged?(refreshed)
        } else if firstError == nil {
            backgroundTasks.removeAll()
            onTasksChanged?([])
        }
        if let firstError {
            actionErrorMessage = firstError.localizedDescription
        }
    }

    // MARK: - Error View
    
    private func errorStateView(_ msg: String) -> some View {
        VStack(spacing: 12) {
            Spacer()
            Image(systemName: "exclamationmark.triangle")
                .font(.system(size: 34))
                .foregroundColor(OnyxTheme.warning)
            Text("加载工具与技能失败")
                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                .foregroundColor(OnyxTheme.inkPrimary)
            Text(msg)
                .font(OnyxFont.sans(OnyxFont.compact))
                .foregroundColor(OnyxTheme.inkMuted)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 32)

            Button("重试") {
                Task {
                    await loadData()
                }
            }
            .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 10, horizontalPadding: 24))
            .padding(.top, 8)
            Spacer()
        }
    }
    
    // MARK: - Data Loading
    
    private func loadData() async {
        isLoading = true
        errorMessage = nil
        
        // Offline Fallback when serverURL is missing
        if settings.serverURL == nil {
            applyDemoData()
            isLoading = false
            return
        }
        
        guard let url = settings.serverURL else {
            if mcpServers.isEmpty && skills.isEmpty {
                errorMessage = String(localized: "未连接网关")
            }
            isLoading = false
            return
        }
        
        async let fetchTasks = try? APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url)
        async let fetchMcp = try? APIClient.shared.fetchMcpServerStates(baseURL: url)
        async let fetchSkills = try? APIClient.shared.fetchAllSkills(baseURL: url)
        async let fetchPlugins = try? APIClient.shared.fetchPlugins(baseURL: url)
        async let fetchAutomations = try? APIClient.shared.fetchAutomations(baseURL: url)
        async let fetchMemories = try? APIClient.shared.fetchMemories(baseURL: url)
        
        let (tasksResult, mcpResult, skillsResult, pluginsResult, automationsResult, memoriesResult) = await (fetchTasks, fetchMcp, fetchSkills, fetchPlugins, fetchAutomations, fetchMemories)
        
        if let tasksResult {
            self.backgroundTasks = tasksResult
            self.onTasksChanged?(tasksResult)
        }
        if let mcpResult {
            self.mcpServers = mcpResult
            CacheManager.shared.saveMcpServers(mcpResult)
        }
        if let skillsResult {
            self.skills = skillsResult
            CacheManager.shared.saveSkills(skillsResult)
        }
        if let pluginsResult {
            self.plugins = pluginsResult.plugins
            self.pluginProviders = pluginsResult.providers
            self.pluginPermissionGrants = pluginsResult.permissionGrants
        }
        if let automationsResult {
            self.automations = automationsResult.automations
            self.automationEvents = automationsResult.events
        }
        if let memoriesResult {
            self.memories = memoriesResult
        }
        
        if mcpResult == nil && skillsResult == nil && mcpServers.isEmpty && skills.isEmpty {
            if settings.isDemoMode {
                applyDemoData()
            } else if backgroundTasks.isEmpty {
                errorMessage = String(localized: "无法获取 MCP 服务与技能清单，请检查网关连接")
            }
        }
        isLoading = false
    }
    
    private func applyDemoData() {
        self.mcpServers = [
            McpServerState(
                spec: McpServerSpec(serverName: "github", command: "npx -y @modelcontextprotocol/server-github"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(
                        name: "search_repositories",
                        description: DemoGateway.t(
                            "检索 GitHub 开源仓库、Issue 与 Pull Request 上下文",
                            "Search GitHub repositories, issues, and pull requests",
                            "GitHub リポジトリ・Issue・Pull Request のコンテキストを検索"
                        ),
                        serverName: "github",
                        jsonSchemaString: "{\"properties\":{\"query\":{\"type\":\"string\",\"description\":\"Search query\"}},\"required\":[\"query\"]}"
                    ),
                    McpToolDefinition(
                        name: "get_file_contents",
                        description: DemoGateway.t(
                            "按分支与路径读取仓库源码文件内容",
                            "Read file contents by branch and path from a repository",
                            "ブランチとパスを指定してリポジトリのソースファイルを読み取り"
                        ),
                        serverName: "github",
                        jsonSchemaString: "{\"properties\":{\"owner\":{\"type\":\"string\"},\"repo\":{\"type\":\"string\"},\"path\":{\"type\":\"string\"}},\"required\":[\"owner\",\"repo\",\"path\"]}"
                    )
                ],
                serverInfo: McpServerInfoDetail(name: "github-mcp", version: "2.4.0"),
                instructions: DemoGateway.t(
                    "GitHub 仓库检索与 PR 协作工具集",
                    "GitHub repository search and pull request integration",
                    "GitHub リポジトリ検索および PR 連携ツールセット"
                )
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "weather", command: "uv run weather-server"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(
                        name: "get_current_weather",
                        description: DemoGateway.t(
                            "获取指定城市的当前实时天气情况",
                            "Fetch current weather conditions for a city",
                            "指定した都市の現在の天気情報を取得"
                        ),
                        serverName: "weather",
                        jsonSchemaString: "{\"properties\":{\"city\":{\"type\":\"string\",\"description\":\"City name\"}},\"required\":[\"city\"]}"
                    )
                ],
                serverInfo: McpServerInfoDetail(name: "weather-service", version: "1.2.0"),
                instructions: DemoGateway.t(
                    "全球实时与未来天气查询",
                    "Global real-time and forecast weather service",
                    "世界のリアルタイム天気・予報検索サービス"
                )
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "postgres", command: "uvx mcp-postgres-readonly"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(
                        name: "explain_query",
                        description: DemoGateway.t(
                            "执行只读 EXPLAIN ANALYZE 查询计划诊断",
                            "Run read-only EXPLAIN ANALYZE query plan diagnostics",
                            "読み取り専用の EXPLAIN ANALYZE 実行計画診断を実行"
                        ),
                        serverName: "postgres",
                        jsonSchemaString: "{\"properties\":{\"sql\":{\"type\":\"string\"}},\"required\":[\"sql\"]}"
                    )
                ],
                serverInfo: McpServerInfoDetail(name: "postgres-mcp", version: "1.8.0"),
                instructions: DemoGateway.t(
                    "PostgreSQL 只读 Schema 与执行计划排查",
                    "Read-only PostgreSQL schema and query-plan inspector",
                    "PostgreSQL 読み取り専用スキーマ＆実行計画インスペクター"
                )
            )
        ]
        self.skills = [
            SkillInfo(
                name: "chart-generator",
                description: DemoGateway.t(
                    "自动化图表生成与多维度可视化分析",
                    "Automated data visualization and chart rendering",
                    "自動グラフ生成と多次元データ可視化"
                ),
                path: "builtin/skills/chart-generator/SKILL.md",
                content: DemoGateway.t(
                    "# Chart Generator\n自动根据输入数据渲染交互图表",
                    "# Chart Generator\nRender interactive charts directly from structured datasets.",
                    "# Chart Generator\n構造化データからインタラクティブなグラフを自動描画します。"
                )
            ),
            SkillInfo(
                name: "sql-inspector",
                description: DemoGateway.t(
                    "SQL 查询调优与执行计划诊断",
                    "SQL query tuning and execution plan diagnostics",
                    "SQL クエリチューニングと実行計画診断"
                ),
                path: "builtin/skills/sql-inspector/SKILL.md",
                content: DemoGateway.t(
                    "# SQL Inspector\n分析 SQL 慢查询并提出索引优化方案",
                    "# SQL Inspector\nAnalyze slow SQL queries and recommend safe indexing strategies.",
                    "# SQL Inspector\nスロークエリを解析し、安全なインデックス最適化案を提案します。"
                )
            ),
            SkillInfo(
                name: "swift-concurrency-audit",
                description: DemoGateway.t(
                    "Swift 6 并发模型与 Actor 隔离静态审查",
                    "Swift 6 concurrency and actor-isolation audit workflow",
                    "Swift 6 並行処理モデルと Actor 分離の静的監査"
                ),
                path: "config/skills/swift-concurrency-audit/SKILL.md",
                content: DemoGateway.t(
                    "# Swift Concurrency Audit\n检查 @MainActor 隔离、Sendable 合规性与取消传递",
                    "# Swift Concurrency Audit\nVerify @MainActor isolation, Sendable conformance, and task cancellation.",
                    "# Swift Concurrency Audit\n@MainActor 分離・Sendable 準拠・キャンセル伝播を検証します。"
                )
            )
        ]
    }

    // MARK: - Phase 3 Helpers & Sheets

    private func toggleMcp(_ name: String, enabled: Bool) {
        guard let url = settings.gatewayURL else { return }
        togglingMcpNames.insert(name)
        Task {
            defer { togglingMcpNames.remove(name) }
            do {
                try await APIClient.shared.toggleMcpServer(serverName: name, enabled: enabled, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchMcpServerStates(baseURL: url) {
                    self.mcpServers = refreshed
                    CacheManager.shared.saveMcpServers(refreshed)
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func deleteMemoryItem(_ item: MemoryRuleItem) {
        guard let url = settings.gatewayURL else { return }
        Task {
            do {
                let updated = try await APIClient.shared.deleteMemory(path: item.path, baseURL: url)
                memories = updated
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func saveMemoryEditor() {
        guard let url = settings.gatewayURL else { return }
        let title = memTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        let content = memContent.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty, !content.isEmpty else { return }
        isSavingMemory = true
        Task {
            defer { isSavingMemory = false }
            do {
                let updated = try await APIClient.shared.upsertMemory(
                    scope: memScope,
                    title: title,
                    content: content,
                    path: editingMemory?.path,
                    baseURL: url
                )
                memories = updated
                showMemoryEditor = false
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func refreshAutomations() async {
        guard let url = settings.serverURL else { return }
        if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
            self.automations = refreshed.automations
            self.automationEvents = refreshed.events
        }
    }

    private func deleteAutomationItem(_ item: AutomationSidecarItem) {
        guard let url = settings.gatewayURL else { return }
        managingAutomationNames.insert(item.id)
        Task {
            defer { managingAutomationNames.remove(item.id) }
            do {
                try await APIClient.shared.deleteAutomation(sidecarId: item.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    automations = refreshed.automations
                    automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private var memoryEditorSheet: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: editingMemory == nil ? String(localized: "新建记忆条目") : String(localized: "编辑记忆条目"),
                doneTitle: String(localized: "取消"),
                showBottomDivider: true,
                onDismiss: { showMemoryEditor = false }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    if editingMemory == nil {
                        OnyxSegmentedControl(
                            selection: $memScope,
                            options: [
                                OnyxSegmentOption("memory", title: String(localized: "Agent 记忆")),
                                OnyxSegmentOption("global", title: String(localized: "全局规则"))
                            ]
                        )
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "标题"))
                        OnyxGroupedCard(padding: 12) {
                            TextField("规则或记忆标题", text: $memTitle)
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkPrimary)
                        }
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "内容"))
                        OnyxGroupedCard(padding: 12) {
                            TextEditor(text: $memContent)
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .scrollContentBackground(.hidden)
                                .frame(minHeight: 160)
                        }
                    }
                }
                .padding(16)
            }

            OnyxBottomActionBar {
                Button(isSavingMemory ? String(localized: "保存中...") : String(localized: "保存")) {
                    saveMemoryEditor()
                }
                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 12))
                .disabled(isSavingMemory || memTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || memContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .onyxSheetSurface()
        .presentationDetents([.medium, .large])
    }
}
