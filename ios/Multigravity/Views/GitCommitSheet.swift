import SwiftUI

/// 默认提交信息：只列文件名，让用户在此基础上改写；真正有语义的信息交给用户或 Agent。
func suggestCommitMessage(for files: [GitFileStatus]) -> String {
    guard !files.isEmpty else { return "" }
    let names = files.map { ($0.path as NSString).lastPathComponent }
    return names.count <= 3 ? "update " + names.joined(separator: ", ") : "update \(names.count) files"
}

/// 直接调用网关提交 / 推送，不再消耗一轮 Agent 对话（Onyx v2 视觉规范）。
public struct GitCommitSheet: View {
    @Bindable var viewModel: ChatViewModel
    /// 「AI 生成 / 让 Agent 写提交信息并提交」：保留原有行为，由 ChatView 把指令放进输入框。
    let onDelegateToAgent: () -> Void
    @Environment(\.onyxRadii) private var radii
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL

    @State private var unchecked: Set<String> = []
    @State private var message: String = ""
    @State private var messageEdited = false
    @State private var detent: PresentationDetent = .large
    @State private var availableBranches: [String] = []
    @State private var showCreateBranchAlert: Bool = false
    @State private var newBranchName: String = ""
    @State private var fileToDiscard: GitFileStatus? = nil
    @State private var isMutatingGit: Bool = false
    @State private var isRefreshingBranch: Bool = false
    @State private var showPushConfirm: Bool = false
    @State private var pendingPushMessage: String = ""
    @State private var pendingPushPaths: [String] = []
    @State private var pendingPushBranch: String = ""
    @State private var pendingPushCount: Int = 0
    @State private var gitErrorMessage: String? = nil
    @State private var showWorktreePRSheet: Bool = false
    @State private var prTitleInput: String = ""
    @State private var prBodyInput: String = ""
    @State private var prDraftInput: Bool = false
    @State private var isCreatingPR: Bool = false
    @State private var createdPRURL: String? = nil

    public init(viewModel: ChatViewModel, onDelegateToAgent: @escaping () -> Void) {
        self.viewModel = viewModel
        self.onDelegateToAgent = onDelegateToAgent
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "提交改动"),
                onDismiss: { dismiss() }
            )

            Group {
                if let state = viewModel.gitSheet {
                    content(state)
                } else {
                    Color.clear
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .onyxSheetSurface()
        .presentationDetents([.large], selection: $detent)
        .task { await loadBranches() }
        .alert("新建并切换分支", isPresented: $showCreateBranchAlert) {
            TextField("输入新分支名（如 feat/xxx）", text: $newBranchName)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
            Button("取消", role: .cancel) { newBranchName = "" }
            Button("创建并切换") {
                let name = newBranchName.trimmingCharacters(in: .whitespacesAndNewlines)
                newBranchName = ""
                guard !name.isEmpty else { return }
                checkoutBranch(name, create: true)
            }
        }
        .alert("确定丢弃该文件改动？", isPresented: Binding(
            get: { fileToDiscard != nil },
            set: { if !$0 { fileToDiscard = nil } }
        )) {
            Button("取消", role: .cancel) { fileToDiscard = nil }
            Button("丢弃改动", role: .destructive) {
                if let file = fileToDiscard {
                    discardFile(file)
                }
                fileToDiscard = nil
            }
        } message: {
            Text(fileToDiscard?.path ?? "")
        }
        .confirmationDialog(
            "确认提交并推送？",
            isPresented: $showPushConfirm,
            titleVisibility: .visible
        ) {
            Button("确认提交并推送") {
                viewModel.commitGit(message: pendingPushMessage, paths: pendingPushPaths, push: true)
            }
            Button("仅本地提交") {
                viewModel.commitGit(message: pendingPushMessage, paths: pendingPushPaths, push: false)
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("将提交 \(pendingPushCount) 个文件的改动并推送到分支 \(pendingPushBranch) 的远程仓库。")
        }
        .alert("Git 操作失败", isPresented: Binding(
            get: { gitErrorMessage != nil },
            set: { if !$0 { gitErrorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { gitErrorMessage = nil }
        } message: {
            Text(gitErrorMessage ?? "")
        }
        .sheet(isPresented: $showWorktreePRSheet) {
            worktreePRSheetView
        }
    }

    private var worktreePRSheetView: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "创建 / 更新 Worktree PR"),
                onDismiss: { showWorktreePRSheet = false }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    OnyxSectionHeader(String(localized: "Pull Request 信息"))
                    OnyxGroupedCard(padding: 14) {
                        VStack(alignment: .leading, spacing: 12) {
                            TextField("PR 标题（留空自动生成）", text: $prTitleInput)
                                .font(OnyxFont.sans(OnyxFont.base))
                                .onyxInputField()

                            TextField("PR 说明（可选）", text: $prBodyInput, axis: .vertical)
                                .font(OnyxFont.sans(OnyxFont.base))
                                .lineLimit(3...6)
                                .onyxInputField()

                            OnyxHairlineDivider()

                            HStack {
                                Text("标记为草稿 PR (Draft)")
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                Toggle("", isOn: $prDraftInput)
                                    .labelsHidden()
                                    .tint(OnyxTheme.inkPrimary)
                            }
                        }
                    }

                    if let urlStr = createdPRURL, !urlStr.isEmpty {
                        OnyxSectionHeader(String(localized: "已创建 / 更新 PR"))
                        OnyxGroupedCard(padding: 14) {
                            Button {
                                if let u = URL(string: urlStr) { openURL(u) }
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: "arrow.up.right.square")
                                        .foregroundColor(OnyxTheme.primary)
                                    Text(urlStr)
                                        .font(OnyxFont.mono(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.primary)
                                        .lineLimit(2)
                                    Spacer()
                                }
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
            }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            OnyxBottomActionBar {
                Button {
                    submitWorktreePR()
                } label: {
                    Text(isCreatingPR ? String(localized: "提交中...") : (prDraftInput ? String(localized: "创建草稿 PR") : String(localized: "创建正式 PR")))
                }
                .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                .disabled(isCreatingPR)
            }
        }
        .onyxSheetSurface()
        .presentationDetents([.medium, .large])
    }

    private func loadBranches() async {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        if let resp = try? await APIClient.shared.gitListBranches(cascadeId: viewModel.cascadeId, baseURL: gwUrl) {
            availableBranches = resp.branches ?? []
        }
    }

    private func triggerRefreshBranches() {
        guard !isRefreshingBranch else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isRefreshingBranch = true
        Task {
            await loadBranches()
            viewModel.refreshGitStatus()
            try? await Task.sleep(nanoseconds: 350_000_000)
            isRefreshingBranch = false
        }
    }

    private func checkoutBranch(_ branch: String, create: Bool) {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        isMutatingGit = true
        Task {
            defer { isMutatingGit = false }
            do {
                _ = try await APIClient.shared.gitCheckoutBranch(
                    cascadeId: viewModel.cascadeId,
                    branch: branch,
                    create: create,
                    baseURL: gwUrl
                )
                await loadBranches()
                viewModel.refreshGitStatus()
            } catch {
                gitErrorMessage = error.localizedDescription
            }
        }
    }

    private func discardFile(_ file: GitFileStatus) {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        isMutatingGit = true
        Task {
            defer { isMutatingGit = false }
            do {
                try await APIClient.shared.gitDiscardFile(
                    cascadeId: viewModel.cascadeId,
                    path: file.path,
                    baseURL: gwUrl
                )
                viewModel.refreshGitStatus()
            } catch {
                gitErrorMessage = error.localizedDescription
            }
        }
    }

    private func submitWorktreePR() {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        isCreatingPR = true
        Task { @MainActor in
            defer { isCreatingPR = false }
            do {
                let resp = try await APIClient.shared.updateWorktreePR(
                    cascadeId: viewModel.cascadeId,
                    title: prTitleInput.trimmingCharacters(in: .whitespacesAndNewlines),
                    body: prBodyInput.trimmingCharacters(in: .whitespacesAndNewlines),
                    commitMessage: message.trimmingCharacters(in: .whitespacesAndNewlines),
                    draft: prDraftInput,
                    baseURL: gwUrl
                )
                createdPRURL = resp.prUrl
                viewModel.refreshGitStatus()
                if let urlStr = resp.prUrl, !urlStr.isEmpty, let u = URL(string: urlStr) {
                    openURL(u)
                }
            } catch {
                gitErrorMessage = error.localizedDescription
            }
        }
    }

    @ViewBuilder
    private func content(_ state: GitSheetState) -> some View {
        if let result = state.result, result.committed {
            committedView(result, state: state)
        } else if state.isLoading && state.status == nil {
            VStack(spacing: 12) {
                ProgressView()
                Text("正在读取 Git 状态...")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let err = state.error, state.status == nil {
            VStack(spacing: 14) {
                notice(err, icon: "exclamationmark.triangle", tint: OnyxTheme.warning)
                Button("改为让 Agent 提交") { onDelegateToAgent() }
                    .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: false))
            }
            .padding(24)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let status = state.status {
            statusView(status, state: state)
        }
    }

    // MARK: - 变更列表 + 提交

    private func statusView(_ status: GitStatusResponse, state: GitSheetState) -> some View {
        let selected = status.files.map(\.path).filter { !unchecked.contains($0) }
        let pathsArg = selected.count == status.files.count ? [] : selected
        let canCommit = !state.isWorking && !message.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !selected.isEmpty
        let allSelected = !status.files.isEmpty && unchecked.isEmpty

        return ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 14) {
                // 1. 分支同步条
                branchSyncBar(status)

                // 2. GitHub / Worktree PR 卡片（若有）
                if let prs = status.pullRequests, !prs.isEmpty {
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader("GitHub Pull Requests") {
                            if status.isWorktree == true {
                                Button("同步 PR") {
                                    createdPRURL = nil
                                    showWorktreePRSheet = true
                                }
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                .foregroundColor(OnyxTheme.inkPrimary)
                            }
                        }
                        OnyxGroupedCard {
                            ForEach(Array(prs.enumerated()), id: \.element.id) { idx, pr in
                                pullRequestRow(pr)
                                if idx < prs.count - 1 {
                                    OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                                }
                            }
                        }
                    }
                } else if status.isWorktree == true {
                    OnyxGroupedCard {
                        Button {
                            createdPRURL = nil
                            showWorktreePRSheet = true
                        } label: {
                            OnyxSettingsRow(
                                icon: "arrow.triangle.pull",
                                title: String(localized: "创建 / 更新 Worktree PR"),
                                showChevron: true
                            ) {
                                EmptyView()
                            }
                        }
                        .buttonStyle(.plain)
                    }
                }

                if status.clean {
                    OnyxGroupedCard(padding: 20) {
                        VStack(spacing: 12) {
                            notice(String(localized: "工作区没有可提交的改动"), icon: "checkmark.circle", tint: OnyxTheme.success)
                            if status.ahead > 0, status.upstream != nil {
                                Button {
                                    viewModel.retryGitPush()
                                } label: {
                                    Text(state.isWorking ? String(localized: "推送中...") : String(localized: "推送 \(status.ahead) 个未推送的提交"))
                                }
                                .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                                .disabled(state.isWorking)
                            }
                            if let err = state.actionError {
                                Text(err)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.error)
                            }
                        }
                        .frame(maxWidth: .infinity)
                    }
                } else {
                    // 3. 提交信息卡（含右上角 AI 生成微胶囊 + 草稿 PR 开关行）
                    OnyxGroupedCard {
                        VStack(alignment: .leading, spacing: 10) {
                            HStack(alignment: .center, spacing: 8) {
                                Text("提交信息")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                Spacer()
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    onDelegateToAgent()
                                } label: {
                                    HStack(spacing: 4) {
                                        Image(systemName: "sparkles")
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                        Text("AI 生成")
                                    }
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                                .disabled(state.isWorking)
                            }

                            TextField("输入提交信息，描述本次改动...", text: Binding(
                                get: { message },
                                set: { message = $0; messageEdited = true }
                            ), axis: .vertical)
                                .font(OnyxFont.sans(OnyxFont.base))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(3...6)
                                .frame(minHeight: 68, alignment: .topLeading)

                            if let err = state.actionError {
                                Text(err)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.error)
                            }
                        }
                        .padding(14)

                        OnyxHairlineDivider()

                        HStack {
                            Text("标记为草稿 PR (Draft)")
                                .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                                .foregroundColor(OnyxTheme.inkPrimary)
                            Spacer()
                            Toggle("", isOn: $prDraftInput)
                                .labelsHidden()
                                .tint(OnyxTheme.inkPrimary)
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                    }

                    // 4. 待提交文件勾选列表（单一纯白细框容器）
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "待提交改动 (\(status.files.count))")) {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if allSelected {
                                    unchecked = Set(status.files.map(\.path))
                                } else {
                                    unchecked.removeAll()
                                }
                            } label: {
                                Text(allSelected ? String(localized: "取消全选") : String(localized: "全选"))
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                            .buttonStyle(.plain)
                        }

                        OnyxGroupedCard {
                            ForEach(Array(status.files.enumerated()), id: \.element.id) { idx, file in
                                fileRow(file)
                                if idx < status.files.count - 1 {
                                    OnyxHairlineDivider(leadingInset: 44)
                                }
                            }
                        }
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 4)
            .padding(.bottom, 24)
        }
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if !status.clean {
                OnyxBottomActionBar {
                    HStack(spacing: 10) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            viewModel.commitGit(message: message, paths: pathsArg, push: false)
                        } label: {
                            Text("仅提交")
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                        .frame(maxWidth: 132)
                        .disabled(!canCommit)

                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            pendingPushMessage = message
                            pendingPushPaths = pathsArg
                            pendingPushBranch = status.branch
                            pendingPushCount = selected.count
                            showPushConfirm = true
                        } label: {
                            HStack(spacing: 6) {
                                if state.isWorking {
                                    ProgressView()
                                        .tint(OnyxTheme.actionFg)
                                        .controlSize(.small)
                                    Text("处理中...")
                                } else {
                                    Text("提交并推送")
                                }
                            }
                        }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                        .disabled(!canCommit)
                    }
                }
            }
        }
        .onAppear { refreshSuggestion(status) }
        .onChange(of: status.files) { _, _ in refreshSuggestion(status) }
        .onChange(of: unchecked) { _, _ in refreshSuggestion(status) }
    }

    private func refreshSuggestion(_ status: GitStatusResponse) {
        guard !messageEdited else { return }
        message = suggestCommitMessage(for: status.files.filter { !unchecked.contains($0.path) })
    }

    private func branchSyncBar(_ status: GitStatusResponse) -> some View {
        OnyxGroupedCard(padding: 12) {
            HStack(spacing: 8) {
                Image(systemName: "arrow.triangle.branch")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)

                Text(status.branch)
                    .font(OnyxFont.mono(OnyxFont.base, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)

                HStack(spacing: 5) {
                    Text("↑\(status.ahead)")
                        .font(OnyxFont.mono(OnyxFont.sm))
                        .foregroundColor(status.ahead > 0 ? OnyxTheme.inkSecondary : OnyxTheme.inkMuted)
                    Text("↓\(status.behind)")
                        .font(OnyxFont.mono(OnyxFont.sm))
                        .foregroundColor(status.behind > 0 ? OnyxTheme.warning : OnyxTheme.inkMuted)
                }
                .fixedSize(horizontal: true, vertical: false)

                Spacer(minLength: 6)

                Menu {
                    if availableBranches.isEmpty {
                        Text("暂无可选分支")
                    } else {
                        ForEach(availableBranches, id: \.self) { b in
                            Button {
                                checkoutBranch(b, create: false)
                            } label: {
                                Label(b, systemImage: b == status.branch ? "checkmark" : "arrow.triangle.branch")
                            }
                        }
                    }
                    Divider()
                    Button {
                        showCreateBranchAlert = true
                    } label: {
                        Label("新建分支...", systemImage: "plus")
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text("切分支")
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                        Image(systemName: "chevron.down")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .padding(.horizontal, 11)
                    .frame(minHeight: 32)
                    .background(radii.fieldShape.fill(OnyxTheme.surface))
                    .overlay(radii.fieldShape.stroke(OnyxTheme.outlineBorder, lineWidth: 0.85))
                }
                .disabled(isMutatingGit)

                Button {
                    triggerRefreshBranches()
                } label: {
                    HStack(spacing: 4) {
                        if isRefreshingBranch {
                            ProgressView().controlSize(.mini)
                        } else {
                            Image(systemName: "arrow.triangle.2.circlepath")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        }
                        Text("拉取")
                    }
                }
                .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                .disabled(isRefreshingBranch || isMutatingGit)
            }
        }
    }

    private func pullRequestRow(_ pr: GitPullRequestItem) -> some View {
        let stateUpper = pr.state.uppercased()
        let stateTone: OnyxBadgeTone = {
            switch stateUpper {
            case "MERGED": return .semantic(OnyxTheme.primary)
            case "DRAFT": return .muted
            case "CLOSED": return .semantic(OnyxTheme.error)
            default: return .semantic(OnyxTheme.success)
            }
        }()
        return Button {
            if let url = URL(string: pr.url) {
                openURL(url)
            }
        } label: {
            HStack(spacing: 10) {
                OnyxMonochromeBadge(stateUpper, tone: stateTone, isCapsule: false, isMonospaced: true)

                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 5) {
                        if pr.number > 0 {
                            Text("#\(pr.number)")
                                .font(OnyxFont.mono(OnyxFont.sm, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                        Text(pr.title)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                    }
                    if let head = pr.headRefName, let base = pr.baseRefName, !head.isEmpty, !base.isEmpty {
                        Text("\(head) → \(base)")
                            .font(OnyxFont.mono(OnyxFont.xs))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }
                }
                Spacer()
                if !pr.url.isEmpty {
                    Image(systemName: "arrow.up.right.square")
                        .font(OnyxFont.sans(OnyxFont.compact))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func fileRow(_ file: GitFileStatus) -> some View {
        let isOn = !unchecked.contains(file.path)
        let (label, tint): (String, Color) = {
            switch file.status {
            case "ADDED", "UNTRACKED": return ("A", OnyxTheme.success)
            case "DELETED": return ("D", OnyxTheme.error)
            case "RENAMED": return ("R", OnyxTheme.primary)
            case "CONFLICT": return ("!", OnyxTheme.error)
            default: return ("M", OnyxTheme.warning)
            }
        }()
        let dir = (file.path as NSString).deletingLastPathComponent
        return HStack(spacing: 10) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if isOn { unchecked.insert(file.path) } else { unchecked.remove(file.path) }
            } label: {
                HStack(spacing: 10) {
                    Image(systemName: isOn ? "checkmark.square.fill" : "square")
                        .font(OnyxFont.sans(OnyxFont.lg, weight: .medium))
                        .foregroundColor(isOn ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted)
                        .frame(width: 22, alignment: .center)

                    VStack(alignment: .leading, spacing: 2) {
                        Text((file.path as NSString).lastPathComponent)
                            .font(OnyxFont.mono(OnyxFont.compact, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                        if !dir.isEmpty {
                            Text(dir)
                                .font(OnyxFont.mono(OnyxFont.xs))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(1)
                                .truncationMode(.head)
                        }
                    }
                    Spacer(minLength: 4)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Text(label)
                .font(OnyxFont.mono(OnyxFont.xs, weight: .bold))
                .foregroundColor(tint)
                .frame(width: 18, alignment: .center)

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                fileToDiscard = file
            } label: {
                Image(systemName: "arrow.uturn.backward")
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .frame(width: 32, height: 32)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(isMutatingGit)
            .accessibilityLabel(String(localized: "丢弃文件改动"))
        }
        .padding(.leading, 14)
        .padding(.trailing, 8)
        .padding(.vertical, 10)
    }

    // MARK: - 提交完成

    private func committedView(_ result: GitCommitResponse, state: GitSheetState) -> some View {
        let line = committedSummary(result)
        return VStack(spacing: 16) {
            OnyxGroupedCard(padding: 20) {
                VStack(spacing: 14) {
                    notice(line, icon: "checkmark.circle", tint: OnyxTheme.success)
                    if let err = result.pushError ?? state.actionError {
                        notice(String(localized: "推送失败：\(err)"), icon: "exclamationmark.triangle", tint: OnyxTheme.warning)
                        Button {
                            viewModel.retryGitPush()
                        } label: {
                            Text(state.isWorking ? String(localized: "推送中...") : String(localized: "重试推送"))
                        }
                        .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                        .disabled(state.isWorking)
                    }
                    Button("完成") { dismiss() }
                        .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                }
                .frame(maxWidth: .infinity)
            }
        }
        .padding(20)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func committedSummary(_ result: GitCommitResponse) -> String {
        var line = String(localized: "已提交")
        if let id = result.commitId, !id.isEmpty { line += " \(id)" }
        if result.pushed { line += String(localized: "，已推送") }
        return line
    }

    private func notice(_ text: String, icon: String, tint: Color) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                .foregroundColor(tint)
            Text(text)
                .font(OnyxFont.sans(OnyxFont.base))
                .foregroundColor(OnyxTheme.inkSecondary)
        }
        .padding(.vertical, 4)
    }
}
