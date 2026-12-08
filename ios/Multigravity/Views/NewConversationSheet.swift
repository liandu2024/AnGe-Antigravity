import SwiftUI

public struct NewConversationSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii

    public var onSelectProject: ((ProjectItem) -> Void)?
    public var onCreated: ((String, ConversationItem) -> Void)?

    @State private var projects: [ProjectItem]
    @State private var isLoading: Bool
    @State private var errorMessage: String? = nil
    @State private var editingAliasProject: ProjectItem? = nil
    @State private var aliasInputText: String = ""
    @State private var showClonePage: Bool = false
    @State private var showAddWorkspacePage: Bool = false
    @State private var isCreatingWorktree: Bool = false

    public init(
        onSelectProject: ((ProjectItem) -> Void)? = nil,
        onCreated: ((String, ConversationItem) -> Void)? = nil
    ) {
        self.onSelectProject = onSelectProject
        self.onCreated = onCreated
        let cached = ProjectCacheManager.shared.loadProjects()
        _projects = State(initialValue: cached)
        _isLoading = State(initialValue: cached.isEmpty)
    }

    private var workspaceProjects: [ProjectItem] {
        projects.filter { !$0.isPureChat }
    }

    private var pureChatSessionCount: Int {
        projects.first(where: { $0.isPureChat })?.sessionCount ?? 0
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                OnyxSheetHeader(
                    title: String(localized: "新建会话"),
                    showBottomDivider: true,
                    onDismiss: { dismiss() }
                ) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showClonePage = true
                    } label: {
                        Image("file_icon_github")
                            .renderingMode(.template)
                            .resizable()
                            .aspectRatio(contentMode: .fit)
                            .frame(width: 17, height: 17)
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .frame(width: 32, height: 32)
                            .background(
                                RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                    .fill(OnyxTheme.surface)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                    .stroke(OnyxTheme.outlineBorder, lineWidth: 0.85)
                            )
                    }
                    .buttonStyle(.plain)
                    .disabled(isCreatingWorktree)
                    .accessibilityLabel(String(localized: "克隆 GitHub 仓库"))

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showAddWorkspacePage = true
                    } label: {
                        Group {
                            if isCreatingWorktree {
                                ProgressView().controlSize(.mini)
                            } else {
                                Image(systemName: "folder.badge.plus")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                        }
                        .frame(width: 32, height: 32)
                        .background(
                            RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                .fill(OnyxTheme.surface)
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                .stroke(OnyxTheme.outlineBorder, lineWidth: 0.85)
                        )
                    }
                    .buttonStyle(.plain)
                    .disabled(isCreatingWorktree)
                    .accessibilityLabel(String(localized: "添加本地工作区"))
                }

                ScrollView(.vertical, showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 18) {
                        if let err = errorMessage {
                            OnyxGroupedCard(padding: 12, borderColor: OnyxTheme.warning.opacity(0.32), borderWidth: 0.8, fillColor: OnyxTheme.warning.opacity(0.07)) {
                                HStack(spacing: 8) {
                                    Image(systemName: "exclamationmark.triangle")
                                        .foregroundColor(OnyxTheme.warning)
                                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                    Text(err)
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .lineLimit(2)
                                    Spacer()
                                }
                            }
                        }

                        // 1. 纯白「纯对话 (Chat)」行（0 紫蓝微底）
                        chatCard

                        // 2. 本地工作区单一纯白细框合集列表（底部内嵌自定义目录行）
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(
                                workspaceProjects.isEmpty
                                    ? String(localized: "本地工作区")
                                    : String(localized: "本地工作区 · \(workspaceProjects.count)")
                            )

                            OnyxGroupedCard {
                                if isLoading && workspaceProjects.isEmpty {
                                    HStack(spacing: 10) {
                                        ProgressView().controlSize(.small)
                                        Text("正在拉取工作区列表...")
                                            .font(OnyxFont.sans(OnyxFont.compact))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 24)
                                } else {
                                    ForEach(Array(workspaceProjects.enumerated()), id: \.element.id) { idx, project in
                                        projectRow(for: project)
                                        OnyxHairlineDivider(leadingInset: 46)
                                    }
                                }

                                // 底部内嵌「指定自定义目录路径...」行
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    showAddWorkspacePage = true
                                } label: {
                                    HStack(spacing: 12) {
                                        Image(systemName: "folder.badge.plus")
                                            .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .frame(width: 22, alignment: .center)
                                        Text("指定自定义目录路径...")
                                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                        Spacer()
                                        Image(systemName: "chevron.right")
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 14)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                            }
                        }

                        // 3. 紧凑 SSH 远端主机卡片
                        RemoteSSHSectionView {
                            Task {
                                await refreshProjectsInBackground()
                            }
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.top, 14)
                    .padding(.bottom, 28)
                }
                .modifier(DisableScrollEdgeEffectIfAvailable())
            }
            .background(OnyxTheme.shell.ignoresSafeArea())
            .tint(OnyxTheme.inkPrimary)
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(isPresented: $showClonePage) {
                CloneGitHubRepoView(
                    onProjectReady: { created in
                        handleNewProjectRegistered(created)
                    },
                    onStartConversation: { project in
                        selectProject(for: project)
                    }
                )
            }
            .navigationDestination(isPresented: $showAddWorkspacePage) {
                AddLocalWorkspaceView(
                    onProjectReady: { created in
                        handleNewProjectRegistered(created)
                    },
                    onStartConversation: { project in
                        selectProject(for: project)
                    }
                )
            }
        }
        .tint(OnyxTheme.inkPrimary)
        .presentationDragIndicator(.visible)
        .task {
            await refreshProjectsInBackground()
        }
        .alert("设置工作区备注", isPresented: Binding(
            get: { editingAliasProject != nil },
            set: { if !$0 { editingAliasProject = nil } }
        )) {
            TextField("输入中文备注（留空恢复默认）", text: $aliasInputText)
            Button("取消", role: .cancel) { editingAliasProject = nil }
            Button("保存") {
                if let project = editingAliasProject {
                    saveAlias(aliasInputText, for: project)
                }
                editingAliasProject = nil
            }
        } message: {
            Text("原文件夹：\(editingAliasProject?.name ?? "")")
        }
    }

    private var chatCard: some View {
        Button {
            selectProject(for: .pureChat)
        } label: {
            OnyxGroupedCard(padding: 14) {
                HStack(spacing: 12) {
                    ZStack {
                        RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                            .fill(OnyxTheme.frame)
                            .frame(width: 40, height: 40)
                            .overlay(
                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                    .stroke(OnyxTheme.border, lineWidth: 0.75)
                            )
                        Image(systemName: "bubble.left")
                            .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                    }

                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text("纯对话 (Chat)")
                                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                            if pureChatSessionCount > 0 {
                                OnyxMonochromeBadge(String(localized: "\(pureChatSessionCount) 会话"), tone: .muted)
                            }
                        }
                        Text("不关联任何工作区，即开即聊")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }

                    Spacer()

                    Image(systemName: "chevron.right")
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                }
            }
        }
        .buttonStyle(.plain)
    }

    private func projectRow(for project: ProjectItem) -> some View {
        HStack(spacing: 0) {
            Button {
                selectProject(for: project)
            } label: {
                HStack(spacing: 12) {
                    Image(systemName: project.isWorkspace ? "briefcase" : "folder")
                        .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .frame(width: 22, alignment: .center)

                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text(project.displayName)
                                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                                .truncationMode(.tail)

                            if project.sessionCount > 0 {
                                OnyxMonochromeBadge("\(project.sessionCount)", tone: .muted)
                            }
                        }

                        Text(project.hasCustomAlias ? "\(project.name) · \(project.path)" : project.path)
                            .font(OnyxFont.mono(OnyxFont.xs))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }

                    Spacer(minLength: 4)
                }
                .padding(.leading, 14)
                .padding(.vertical, 12)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            // 保持 44×44pt 独立热区 `···`
            Menu {
                Button {
                    startWorktreeSession(for: project)
                } label: {
                    Label("在独立 Worktree 开启会话", systemImage: "arrow.triangle.branch")
                }

                Button {
                    aliasInputText = project.alias ?? AppSettings.shared.workspaceNote(for: project.path.isEmpty ? project.uri : project.path)
                    editingAliasProject = project
                } label: {
                    Label("设置工作区备注", systemImage: "pencil")
                }
            } label: {
                Image(systemName: "ellipsis")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "工作区更多操作"))

            Button {
                selectProject(for: project)
            } label: {
                Image(systemName: "chevron.right")
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
                    .padding(.trailing, 14)
                    .frame(height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHidden(true)
        }
        .contextMenu {
            Button {
                startWorktreeSession(for: project)
            } label: {
                Label("在独立 Worktree 开启会话", systemImage: "arrow.triangle.branch")
            }

            Button {
                aliasInputText = project.alias ?? AppSettings.shared.workspaceNote(for: project.path.isEmpty ? project.uri : project.path)
                editingAliasProject = project
            } label: {
                Label("设置工作区备注", systemImage: "pencil")
            }
        }
    }

    private func startWorktreeSession(for project: ProjectItem) {
        guard let url = AppSettings.shared.gatewayURL, !isCreatingWorktree else { return }
        let wsPath = project.path.isEmpty ? project.uri : project.path
        let repoUri = project.uri.isEmpty ? (wsPath.hasPrefix("/") ? "file://\(wsPath)" : wsPath) : project.uri
        isCreatingWorktree = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { isCreatingWorktree = false }
            do {
                let resp = try await APIClient.shared.createWorktreeSession(
                    repoUri: repoUri,
                    workspacePath: wsPath,
                    startSession: true,
                    baseURL: url
                )
                if let cid = resp.cascadeId, !cid.isEmpty {
                    dismiss()
                    NotificationCenter.default.post(name: .openConversationById, object: cid)
                } else if let err = resp.error, !err.isEmpty {
                    errorMessage = err
                } else {
                    await refreshProjectsInBackground()
                }
            } catch {
                errorMessage = String(localized: "创建 Worktree 失败: \(error.localizedDescription)")
            }
        }
    }

    private func handleNewProjectRegistered(_ created: ProjectItem) {
        withAnimation(.easeInOut(duration: 0.2)) {
            projects.removeAll {
                $0.id == created.id
                    || $0.uri == created.uri
                    || (!created.path.isEmpty && $0.path == created.path)
            }
            projects.insert(created, at: 0)
        }
        ProjectCacheManager.shared.saveProjects(projects)
        Task {
            await refreshProjectsInBackground()
        }
    }

    private func saveAlias(_ text: String, for project: ProjectItem) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        let newAlias: String? = trimmed.isEmpty ? nil : trimmed
        let targetPath = project.path.isEmpty ? project.uri : project.path
        AppSettings.shared.setWorkspaceNote(trimmed, for: targetPath)

        projects = projects.map { item in
            var copy = item
            let itemPath = item.path.isEmpty ? item.uri : item.path
            if itemPath == targetPath || item.id == project.id {
                copy.alias = newAlias
            }
            return copy
        }
        ProjectCacheManager.shared.saveProjects(projects)

        guard let url = AppSettings.shared.gatewayURL else { return }
        Task {
            do {
                try await APIClient.shared.updateProjectAlias(path: targetPath, alias: trimmed, baseURL: url)
            } catch {
                errorMessage = String(localized: "同步工作区备注失败: \(error.localizedDescription)")
            }
        }
    }

    private func selectProject(for project: ProjectItem) {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        dismiss()
        onSelectProject?(project)
    }

    private func refreshProjectsInBackground() async {
        guard let url = AppSettings.shared.gatewayURL else {
            if projects.isEmpty {
                errorMessage = String(localized: "请先在设置中配置有效网关地址")
                isLoading = false
            }
            return
        }

        do {
            let fetched = try await APIClient.shared.fetchProjects(baseURL: url)
            if !fetched.isEmpty {
                if fetched != projects {
                    withAnimation(.easeInOut(duration: 0.2)) {
                        self.projects = fetched
                    }
                }
                ProjectCacheManager.shared.saveProjects(fetched)
            }
            isLoading = false
            errorMessage = nil
        } catch {
            if projects.isEmpty {
                errorMessage = String(localized: "拉取项目列表失败: \(error.localizedDescription)")
            }
            isLoading = false
        }
    }
}
