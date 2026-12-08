import SwiftUI

// MARK: - Automation Detail View (Aligned with Antigravity Desktop 2.35.2 TAd / nzd / pzd / qzd)

/// 定时任务详情与编辑页（对齐 Antigravity 桌面端 Automations Detail）
struct AutomationDetailView: View {
    let sidecar: AutomationSidecarItem
    let allEvents: [AutomationEventItem]
    let initialEditPrompt: Bool
    let onRefresh: () async -> Void
    let onDeleted: () -> Void
    let onSelectConversation: ((String) -> Void)?

    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    @State private var settings = AppSettings.shared

    // Busy / feedback state
    @State private var isToggling = false
    @State private var isRunningNow = false
    @State private var isRestarting = false
    @State private var isSavingTitle = false
    @State private var isSavingSchedule = false
    @State private var isDeleting = false
    @State private var errorMessage: String? = nil
    @State private var toastMessage: String? = nil
    @State private var noticeToastMessage: String? = nil
    @State private var noticeToastSeq: Int = 0

    // Title editor
    @State private var isEditingTitle = false
    @State private var draftTitle = ""

    // Schedule / Model / Project editor
    @State private var isEditingSchedule = false
    @State private var scheduleDraft = AutomationScheduleDraft()
    @State private var draftModel = ""
    @State private var draftProjectId = ""
    @State private var availableProjects: [ProjectItem] = []

    // Prompt viewing & full-screen editor sheet
    @State private var isPromptExpanded = false
    @State private var showPromptEditorSheet = false
    @State private var didApplyInitialEditPrompt = false

    // Run history expansion
    @State private var showAllEvents = false

    // Logs sheet (supports multi-file switching)
    @State private var showLogsSheet = false
    @State private var logsLoading = false
    @State private var logsText = ""
    @State private var logsError: String? = nil
    @State private var logsTruncated = false
    @State private var logFiles: [String] = []
    @State private var selectedLogFile: String = "sidecar.log"

    // Delete confirm
    @State private var showDeleteConfirm = false

    init(
        sidecar: AutomationSidecarItem,
        allEvents: [AutomationEventItem],
        initialEditPrompt: Bool = false,
        onRefresh: @escaping () async -> Void,
        onDeleted: @escaping () -> Void,
        onSelectConversation: ((String) -> Void)? = nil
    ) {
        self.sidecar = sidecar
        self.allEvents = allEvents
        self.initialEditPrompt = initialEditPrompt
        self.onRefresh = onRefresh
        self.onDeleted = onDeleted
        self.onSelectConversation = onSelectConversation
    }

    private var taskEvents: [AutomationEventItem] {
        allEvents.filter { $0.matches(sidecar: sidecar) }
    }

    private var visibleEvents: [AutomationEventItem] {
        if showAllEvents || taskEvents.count <= 8 {
            return taskEvents
        }
        return Array(taskEvents.prefix(8))
    }

    private var isAnyBusy: Bool {
        isToggling || isRunningNow || isRestarting || isDeleting
    }

    private var modelOptions: [ModelOption] {
        let live = ModelCatalogStore.shared.allOptions
        return live.isEmpty ? ModelDefaultsLogic.fallbackOptions : live
    }

    private var currentModelDisplay: String {
        guard let m = sidecar.model, !m.isEmpty else {
            return String(localized: "默认模型")
        }
        return ModelDefaultsLogic.displayName(forID: m, options: modelOptions)
    }

    private var boundProjectDisplayName: String? {
        if let pn = sidecar.projectName, !pn.isEmpty {
            return pn
        }
        if let pid = sidecar.projectId, !pid.isEmpty,
           let matched = availableProjects.first(where: { $0.rawId == pid || $0.id == pid }),
           matched.displayName.caseInsensitiveCompare(sidecar.id) != .orderedSame {
            return matched.displayName
        }
        if let uri = sidecar.workspaceUri, !uri.isEmpty {
            let cleaned = uri.replacingOccurrences(of: "file://", with: "").removingPercentEncoding ?? uri
            let base = (cleaned as NSString).lastPathComponent
            return base.isEmpty ? cleaned : base
        }
        return nil
    }

    private var detectedReadsSummary: String? {
        let info = AutomationDataSourceExtractor.extract(
            prompt: sidecar.prompt ?? "",
            accessGrants: sidecar.accessGrants ?? []
        )
        guard !info.sources.isEmpty else { return nil }
        let joined = info.sources.joined(separator: ", ")
        return info.readOnly ? "\(joined) (\(String(localized: "只读")))" : joined
    }

    private var selectableProjects: [ProjectItem] {
        availableProjects.filter { !$0.isPureChat && ($0.rawId?.isEmpty == false) }
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                // MARK: - Top Status & Primary Controls
                OnyxGroupedCard(padding: 15) {
                    VStack(alignment: .leading, spacing: 12) {
                        if isEditingTitle {
                            HStack(spacing: 8) {
                                TextField("任务名称", text: $draftTitle)
                                    .font(OnyxFont.sans(OnyxFont.lg, weight: .semibold))
                                    .onyxInputField(verticalPadding: 7, horizontalPadding: 10)
                                Button("保存") {
                                    saveTitle()
                                }
                                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 6, horizontalPadding: 12))
                                .disabled(isSavingTitle || draftTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                                Button("取消") {
                                    isEditingTitle = false
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 6, horizontalPadding: 10))
                            }
                        } else {
                            HStack(alignment: .center, spacing: 8) {
                                Text(sidecar.name)
                                    .font(OnyxFont.sans(OnyxFont.xl, weight: .bold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .fixedSize(horizontal: false, vertical: true)
                                Button {
                                    draftTitle = sidecar.name
                                    isEditingTitle = true
                                } label: {
                                    Image(systemName: "pencil")
                                        .font(.system(size: 13, weight: .medium))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .frame(width: 28, height: 28)
                                        .background(OnyxTheme.frame)
                                        .clipShape(Circle())
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel("编辑任务名称")
                                Spacer()
                            }
                        }

                        // Status + Run Now + Toggle
                        HStack(spacing: 10) {
                            statusBadge
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)

                            Spacer()

                            Button {
                                runNow()
                            } label: {
                                HStack(spacing: 5) {
                                    if isRunningNow {
                                        ProgressView().scaleEffect(0.75)
                                    } else {
                                        Image(systemName: "play.fill")
                                            .font(.system(size: 10))
                                    }
                                    Text("立即运行")
                                        .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                        .lineLimit(1)
                                }
                            }
                            .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 6, horizontalPadding: 12))
                            .disabled(!sidecar.isRunning || isAnyBusy)

                            Toggle(isOn: Binding(
                                get: { sidecar.isRunning },
                                set: { newVal in
                                    toggleEnabled(newVal)
                                }
                            )) {
                                EmptyView()
                            }
                            .labelsHidden()
                            .tint(OnyxTheme.inkPrimary)
                            .disabled(isAnyBusy)
                        }

                        if let lastErr = sidecar.lastError, !lastErr.isEmpty {
                            HStack(alignment: .top, spacing: 6) {
                                Image(systemName: "exclamationmark.triangle")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(OnyxTheme.error)
                                    .padding(.top, 2)
                                Text(lastErr)
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.error)
                            }
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(OnyxTheme.error.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                    .stroke(OnyxTheme.error.opacity(0.24), lineWidth: 0.6)
                            )
                        }

                        if let toast = toastMessage {
                            HStack(spacing: 5) {
                                Image(systemName: "checkmark.circle.fill")
                                    .font(.system(size: 12))
                                Text(toast)
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            }
                            .foregroundColor(OnyxTheme.success)
                        }
                    }
                }

                // MARK: - Schedule, Model & Project Pipeline Config
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "调度与配置")) {
                        if !isEditingSchedule {
                            Button {
                                beginEditingSchedule()
                            } label: {
                                Label("编辑", systemImage: "pencil")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    OnyxGroupedCard(padding: 14) {
                        if isEditingSchedule {
                            scheduleEditorView
                        } else {
                            VStack(alignment: .leading, spacing: 10) {
                                scheduleSummaryView
                            }
                        }
                    }
                }

                // MARK: - Instructions / Prompt
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "执行指令")) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showPromptEditorSheet = true
                        } label: {
                            Label("编辑", systemImage: "pencil")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                        }
                        .buttonStyle(.plain)
                    }

                    OnyxGroupedCard(padding: 14) {
                        VStack(alignment: .leading, spacing: 10) {
                            if let desc = sidecar.description?.trimmingCharacters(in: .whitespacesAndNewlines), !desc.isEmpty {
                                Text(desc)
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkMuted)
                                OnyxHairlineDivider()
                            }
                            if let reads = detectedReadsSummary {
                                HStack(spacing: 5) {
                                    Image(systemName: "doc.text.magnifyingglass")
                                        .font(.system(size: 12))
                                    Text("读取范围：\(reads)")
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                }
                                .foregroundColor(OnyxTheme.inkMuted)
                            }

                            let promptText = (sidecar.prompt ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                            if promptText.isEmpty {
                                Button {
                                    showPromptEditorSheet = true
                                } label: {
                                    HStack(spacing: 6) {
                                        Image(systemName: "plus.circle")
                                        Text("暂无执行指令，点击编写")
                                    }
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .padding(.vertical, 4)
                                }
                                .buttonStyle(.plain)
                            } else {
                                let isLongPrompt = promptText.count > 480
                                ZStack(alignment: .bottom) {
                                    MarkdownContentView(content: promptText)
                                        .environment(\.markdownFontScaleMultiplier, 0.92)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .frame(maxHeight: (isLongPrompt && !isPromptExpanded) ? 200 : nil, alignment: .top)
                                        .clipped()

                                    if isLongPrompt && !isPromptExpanded {
                                        LinearGradient(
                                            colors: [OnyxTheme.surface.opacity(0), OnyxTheme.surface],
                                            startPoint: .top,
                                            endPoint: .bottom
                                        )
                                        .frame(height: 44)
                                        .allowsHitTesting(false)
                                    }
                                }

                                if isLongPrompt {
                                    Button {
                                        withAnimation(.easeInOut(duration: 0.2)) {
                                            isPromptExpanded.toggle()
                                        }
                                    } label: {
                                        HStack(spacing: 4) {
                                            Text(isPromptExpanded ? String(localized: "收起") : String(localized: "展开全部"))
                                                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                            Image(systemName: isPromptExpanded ? "chevron.up" : "chevron.down")
                                                .font(.system(size: 10, weight: .semibold))
                                        }
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                    }
                                    .buttonStyle(.plain)
                                    .padding(.top, 2)
                                }
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }

                // MARK: - Run History
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "运行历史 (\(taskEvents.count))"))

                    OnyxGroupedCard {
                        if taskEvents.isEmpty {
                            Text(sidecar.isRunning ? String(localized: "暂无运行记录") : String(localized: "任务已暂停，启用后触发记录将显示在此处"))
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(14)
                        } else {
                            ForEach(Array(visibleEvents.enumerated()), id: \.element.id) { idx, ev in
                                Button {
                                    guard let cid = ev.conversationId, !cid.isEmpty else { return }
                                    if ev.conversationExists == false {
                                        UINotificationFeedbackGenerator().notificationOccurred(.warning)
                                        showNoticeToast(String(localized: "该触发记录对应的会话已删除"))
                                        return
                                    }
                                    onSelectConversation?(cid)
                                } label: {
                                    HStack(alignment: .top, spacing: 10) {
                                        runStatusIcon(for: ev)
                                            .frame(width: 16, height: 16)
                                            .padding(.top, 2)

                                        VStack(alignment: .leading, spacing: 3) {
                                            HStack(spacing: 6) {
                                                Text(AutomationCronHelper.formatTimestamp(ev.timestamp))
                                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                                    .monospacedDigit()
                                                    .foregroundColor(OnyxTheme.inkPrimary)
                                                if let badge = runStatusPillText(for: ev) {
                                                    OnyxMonochromeBadge(badge.text, tone: .semantic(badge.color))
                                                }
                                            }
                                            if let summary = eventSummaryLine(for: ev) {
                                                Text(summary)
                                                    .font(OnyxFont.sans(OnyxFont.sm))
                                                    .foregroundColor(ev.effectiveRunStatus == "failed" ? OnyxTheme.error : OnyxTheme.inkMuted)
                                                    .lineLimit(2)
                                            }
                                        }
                                        Spacer(minLength: 4)
                                        if ev.conversationId?.isEmpty == false {
                                            Image(systemName: "chevron.right")
                                                .font(.system(size: 11, weight: .semibold))
                                                .foregroundColor(OnyxTheme.inkTertiary)
                                                .padding(.top, 4)
                                        }
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 12)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .disabled(ev.conversationId?.isEmpty != false)

                                if idx < visibleEvents.count - 1 || taskEvents.count > 8 {
                                    OnyxHairlineDivider(leadingInset: 40)
                                }
                            }

                            if taskEvents.count > 8 {
                                Button {
                                    showAllEvents.toggle()
                                } label: {
                                    Text(showAllEvents ? String(localized: "收起记录") : String(localized: "查看全部 (\(taskEvents.count))"))
                                        .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .frame(maxWidth: .infinity, alignment: .center)
                                        .padding(.vertical, 11)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 14)
            .padding(.bottom, 28)
        }
        .background(OnyxTheme.shell)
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
        .navigationTitle("任务详情")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Button {
                        showPromptEditorSheet = true
                    } label: {
                        Label("编辑执行指令", systemImage: "pencil")
                    }

                    Button {
                        restartTask()
                    } label: {
                        Label("重启任务", systemImage: "arrow.clockwise")
                    }
                    .disabled(!sidecar.isRunning || isAnyBusy)

                    Button {
                        selectedLogFile = "sidecar.log"
                        showLogsSheet = true
                        loadLogs()
                    } label: {
                        Label("查看日志", systemImage: "doc.text")
                    }

                    Divider()

                    Button(role: .destructive) {
                        showDeleteConfirm = true
                    } label: {
                        Label("删除任务", systemImage: "trash")
                    }
                    .disabled(isAnyBusy)
                } label: {
                    Image(systemName: "ellipsis.circle")
                        .font(.system(size: 17))
                }
            }
        }
        .task {
            await loadProjectsIfNeeded()
            if initialEditPrompt && !didApplyInitialEditPrompt {
                didApplyInitialEditPrompt = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) {
                    showPromptEditorSheet = true
                }
            }
        }
        .refreshable {
            await onRefresh()
        }
        .sheet(isPresented: $showPromptEditorSheet) {
            AutomationPromptEditorSheet(
                taskName: sidecar.name,
                initialPrompt: sidecar.prompt ?? "",
                onSave: { updatedPrompt in
                    guard let url = settings.serverURL else { return }
                    try await APIClient.shared.updateAutomation(
                        sidecarId: sidecar.id,
                        prompt: updatedPrompt,
                        baseURL: url
                    )
                    await onRefresh()
                    showToast(String(localized: "执行指令已保存"))
                }
            )
        }
        .sheet(isPresented: $showLogsSheet) {
            logsSheetView
        }
        .confirmationDialog(
            "确认删除定时任务？",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("删除", role: .destructive) {
                deleteTask()
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("确定要删除定时任务「\(sidecar.name)」吗？删除后将停止调度并移除该任务配置。")
        }
        .alert("操作失败", isPresented: Binding(
            get: { errorMessage != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { errorMessage = nil }
        } message: {
            Text(errorMessage ?? "")
        }
    }

    // MARK: - Subviews

    private var statusBadge: some View {
        let isErr = sidecar.status.uppercased() == "ERROR"
        let label = isErr ? String(localized: "异常") : (sidecar.isRunning ? String(localized: "运行中") : String(localized: "已暂停"))
        let color: Color = isErr ? .red : (sidecar.isRunning ? .green : .secondary)
        return HStack(spacing: 5) {
            Circle()
                .fill(color)
                .frame(width: 7, height: 7)
            Text(label)
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(color)
        }
        .padding(.horizontal, 9)
        .padding(.vertical, 4)
        .background(color.opacity(0.12))
        .clipShape(radii.microShape)
    }

    @ViewBuilder
    private func runStatusIcon(for ev: AutomationEventItem) -> some View {
        switch ev.effectiveRunStatus {
        case "running":
            ProgressView().scaleEffect(0.7)
        case "needs_input":
            Circle()
                .fill(Color.orange)
                .frame(width: 9, height: 9)
                .overlay(Circle().stroke(Color.orange.opacity(0.35), lineWidth: 3))
        case "failed":
            Image(systemName: "exclamationmark.circle.fill")
                .font(.system(size: 14))
                .foregroundColor(.red)
        default:
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 14))
                .foregroundColor(.green)
        }
    }

    private func runStatusPillText(for ev: AutomationEventItem) -> (text: String, color: Color)? {
        switch ev.effectiveRunStatus {
        case "running":
            return (String(localized: "运行中"), OnyxTheme.primary)
        case "needs_input":
            return (String(localized: "等待确认"), OnyxTheme.warning)
        default:
            return nil
        }
    }

    private func eventSummaryLine(for ev: AutomationEventItem) -> String? {
        if ev.effectiveRunStatus == "failed" {
            return ev.message?.isEmpty == false ? ev.message : String(localized: "执行失败")
        }
        if let title = ev.conversationTitle?.trimmingCharacters(in: .whitespacesAndNewlines),
           !title.isEmpty,
           title.caseInsensitiveCompare(sidecar.name.trimmingCharacters(in: .whitespacesAndNewlines)) != .orderedSame {
            return title
        }
        if let msg = ev.message?.trimmingCharacters(in: .whitespacesAndNewlines), !msg.isEmpty {
            return msg
        }
        return nil
    }

    @ViewBuilder
    private var scheduleSummaryView: some View {
        let rawCron = sidecar.cronExpression ?? ""
        let readable = AutomationCronHelper.humanSummary(rawCron)

        Button {
            beginEditingSchedule()
        } label: {
            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 10) {
                    Image(systemName: "clock")
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .frame(width: 20)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(readable)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                        if !rawCron.isEmpty {
                            Text(rawCron)
                                .font(OnyxFont.mono(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                    }
                    Spacer()
                    Image(systemName: "chevron.right")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkTertiary)
                }

                OnyxHairlineDivider()

                HStack(spacing: 10) {
                    Image(systemName: "sparkles")
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .frame(width: 20)
                    Text("执行模型")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkMuted)
                    Spacer()
                    Text(currentModelDisplay)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                }

                if let projectDisplay = boundProjectDisplayName {
                    OnyxHairlineDivider()
                    HStack(spacing: 10) {
                        Image(systemName: "folder")
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .frame(width: 20)
                        Text("绑定工作区")
                            .font(OnyxFont.sans(OnyxFont.base))
                            .foregroundColor(OnyxTheme.inkMuted)
                        Spacer()
                        Text(projectDisplay)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                    }
                }
            }
            .padding(.vertical, 2)
        }
        .buttonStyle(.plain)

        OnyxHairlineDivider()

        HStack(spacing: 10) {
            Image(systemName: "calendar.badge.clock")
                .foregroundColor(OnyxTheme.inkPrimary)
                .frame(width: 20)
            Text("下次运行")
                .font(OnyxFont.sans(OnyxFont.base))
                .foregroundColor(OnyxTheme.inkMuted)
            Spacer()
            if !sidecar.isRunning {
                Text("已暂停")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
            } else if let next = sidecar.nextRunAt, !next.isEmpty {
                Text(AutomationCronHelper.formatTimestamp(next))
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkPrimary)
            } else {
                Text("等待调度")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
            }
        }

        if let last = sidecar.lastRunAt, !last.isEmpty {
            OnyxHairlineDivider()
            HStack(spacing: 10) {
                Image(systemName: "clock.arrow.circlepath")
                    .foregroundColor(OnyxTheme.inkMuted)
                    .frame(width: 20)
                Text("上次运行")
                    .font(OnyxFont.sans(OnyxFont.base))
                    .foregroundColor(OnyxTheme.inkMuted)
                Spacer()
                Text(AutomationCronHelper.formatTimestamp(last))
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkMuted)
            }
        }
    }

    @ViewBuilder
    private var scheduleEditorView: some View {
        VStack(alignment: .leading, spacing: 12) {
            AutomationScheduleEditorView(draft: $scheduleDraft)

            Divider()

            HStack(spacing: 8) {
                Text("执行模型")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.ink)
                Spacer(minLength: 8)
                let modelLabel = draftModel.isEmpty
                    ? String(localized: "默认模型")
                    : (modelOptions.first(where: { $0.id == draftModel })?.name ?? draftModel)
                Menu {
                    Button {
                        draftModel = ""
                    } label: {
                        if draftModel.isEmpty {
                            Label("默认模型", systemImage: "checkmark")
                        } else {
                            Text("默认模型")
                        }
                    }
                    ForEach(modelOptions) { opt in
                        Button {
                            draftModel = opt.id
                        } label: {
                            if draftModel == opt.id {
                                Label(opt.name, systemImage: "checkmark")
                            } else {
                                Text(opt.name)
                            }
                        }
                    }
                    if !draftModel.isEmpty && !modelOptions.contains(where: { $0.id == draftModel }) {
                        Button {
                            draftModel = draftModel
                        } label: {
                            Label(draftModel, systemImage: "checkmark")
                        }
                    }
                } label: {
                    OnyxDropdownTrigger(text: modelLabel)
                }
            }

            if !selectableProjects.isEmpty {
                HStack(spacing: 8) {
                    Text("绑定项目")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                        .foregroundColor(OnyxTheme.ink)
                    Spacer(minLength: 8)
                    let projLabel = draftProjectId.isEmpty
                        ? String(localized: "默认 / 不指定")
                        : (selectableProjects.first(where: { $0.rawId == draftProjectId })?.displayName ?? boundProjectDisplayName ?? draftProjectId)
                    Menu {
                        Button {
                            draftProjectId = ""
                        } label: {
                            if draftProjectId.isEmpty {
                                Label("默认 / 不指定", systemImage: "checkmark")
                            } else {
                                Text("默认 / 不指定")
                            }
                        }
                        ForEach(selectableProjects) { proj in
                            if let pid = proj.rawId {
                                Button {
                                    draftProjectId = pid
                                } label: {
                                    if draftProjectId == pid {
                                        Label(proj.displayName, systemImage: "checkmark")
                                    } else {
                                        Text(proj.displayName)
                                    }
                                }
                            }
                        }
                    } label: {
                        OnyxDropdownTrigger(text: projLabel)
                    }
                }
            }

            HStack(spacing: 10) {
                Button {
                    saveScheduleAndModel()
                } label: {
                    Text(isSavingSchedule ? String(localized: "保存中...") : String(localized: "保存配置"))
                }
                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: false, verticalPadding: 8, horizontalPadding: 14))
                .disabled(isSavingSchedule || scheduleDraft.resolvedCron().isEmpty)

                Button("取消") {
                    isEditingSchedule = false
                }
                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: false, verticalPadding: 8, horizontalPadding: 12))
                Spacer()
            }
        }
        .padding(.vertical, 4)
    }

    private var logsSheetView: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "运行日志"),
                subtitle: selectedLogFile,
                subtitleMonospaced: true,
                doneTitle: String(localized: "关闭"),
                showBottomDivider: true,
                onDismiss: { showLogsSheet = false }
            ) {
                HStack(spacing: 8) {
                    if !logsText.isEmpty {
                        OnyxIconActionButton(systemName: "doc.on.doc", accessibilityLabel: String(localized: "复制")) {
                            UIPasteboard.general.string = logsText
                            CopiedHUD.show(String(localized: "已复制"))
                        }
                    }
                    OnyxIconActionButton(systemName: "arrow.clockwise", isDisabled: logsLoading, accessibilityLabel: String(localized: "刷新")) {
                        loadLogs()
                    }
                }
            }

            if logFiles.count > 1 {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(logFiles, id: \.self) { file in
                            let active = file == selectedLogFile
                            Button {
                                selectedLogFile = file
                                loadLogs()
                            } label: {
                                Text(file)
                                    .font(OnyxFont.mono(OnyxFont.sm, weight: active ? .semibold : .regular))
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 5)
                                    .background(active ? OnyxTheme.actionBg : OnyxTheme.surface)
                                    .foregroundColor(active ? OnyxTheme.actionFg : OnyxTheme.inkMuted)
                                    .clipShape(radii.fieldShape)
                                    .overlay(
                                        radii.fieldShape.stroke(active ? Color.clear : OnyxTheme.border, lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                }
                OnyxHairlineDivider()
            }

            Group {
                if logsLoading && logsText.isEmpty {
                    VStack(spacing: 10) {
                        Spacer()
                        ProgressView()
                        Text("正在加载运行日志...")
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                        Spacer()
                    }
                } else if let err = logsError {
                    VStack(spacing: 8) {
                        Spacer()
                        Image(systemName: "exclamationmark.triangle")
                            .font(.system(size: 28))
                            .foregroundColor(OnyxTheme.warning)
                        Text(err)
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 24)
                        Spacer()
                    }
                } else if logsText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    VStack {
                        Spacer()
                        Text("暂无日志输出")
                            .font(OnyxFont.sans(OnyxFont.base))
                            .foregroundColor(OnyxTheme.inkMuted)
                        Spacer()
                    }
                } else {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 8) {
                            if logsTruncated {
                                Text("仅展示最近 200 行日志")
                                    .font(OnyxFont.sans(OnyxFont.xs))
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                            OnyxGroupedCard(padding: 12) {
                                Text(logsText)
                                    .font(OnyxFont.mono(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .textSelection(.enabled)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                        .padding(16)
                    }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .onyxSheetSurface()
        .presentationDetents([.medium, .large])
    }

    // MARK: - Actions

    private func loadProjectsIfNeeded() async {
        let cached = ProjectCacheManager.shared.loadProjects()
        if !cached.isEmpty {
            availableProjects = cached
        }
        if let url = settings.serverURL, let live = try? await APIClient.shared.fetchProjects(baseURL: url), !live.isEmpty {
            availableProjects = live
        }
    }

    private func beginEditingSchedule() {
        scheduleDraft = AutomationScheduleDraft.from(
            cronExpression: sidecar.cronExpression ?? "0 9 * * *",
            fallbackTimeZone: sidecar.timeZone
        )
        draftModel = sidecar.model ?? ""
        draftProjectId = sidecar.projectId ?? ""
        isEditingSchedule = true
    }

    private func showToast(_ msg: String) {
        toastMessage = msg
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.5) {
            if toastMessage == msg { toastMessage = nil }
        }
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

    private func toggleEnabled(_ enabled: Bool) {
        guard let url = settings.serverURL else { return }
        isToggling = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { isToggling = false }
            do {
                try await APIClient.shared.manageAutomation(action: enabled ? "start" : "stop", sidecarId: sidecar.id, baseURL: url)
                await onRefresh()
                showToast(enabled ? String(localized: "已启用定时任务") : String(localized: "已暂停定时任务"))
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func runNow() {
        guard sidecar.isRunning, let url = settings.serverURL else { return }
        isRunningNow = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { isRunningNow = false }
            do {
                try await APIClient.shared.manageAutomation(action: "run_now", sidecarId: sidecar.id, baseURL: url)
                await onRefresh()
                showToast(String(localized: "已触发立即运行"))
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func restartTask() {
        guard sidecar.isRunning, let url = settings.serverURL else { return }
        isRestarting = true
        Task {
            defer { isRestarting = false }
            do {
                try await APIClient.shared.manageAutomation(action: "restart", sidecarId: sidecar.id, baseURL: url)
                await onRefresh()
                showToast(String(localized: "已重启任务"))
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func saveTitle() {
        guard let url = settings.serverURL else { return }
        let trimmed = draftTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        isSavingTitle = true
        Task {
            defer { isSavingTitle = false }
            do {
                try await APIClient.shared.updateAutomation(sidecarId: sidecar.id, name: trimmed, baseURL: url)
                await onRefresh()
                isEditingTitle = false
                showToast(String(localized: "已更新任务名称"))
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func saveScheduleAndModel() {
        guard let url = settings.serverURL else { return }
        let cronStr = scheduleDraft.resolvedCron()
        guard !cronStr.isEmpty else { return }
        let origProject = sidecar.projectId ?? ""
        let changedProject: String? = (draftProjectId != origProject) ? draftProjectId : nil
        isSavingSchedule = true
        Task {
            defer { isSavingSchedule = false }
            do {
                try await APIClient.shared.updateAutomation(
                    sidecarId: sidecar.id,
                    cron: cronStr,
                    model: draftModel,
                    projectId: changedProject,
                    baseURL: url
                )
                await onRefresh()
                isEditingSchedule = false
                showToast(String(localized: "调度配置已保存"))
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func deleteTask() {
        guard let url = settings.serverURL else { return }
        isDeleting = true
        Task {
            defer { isDeleting = false }
            do {
                try await APIClient.shared.deleteAutomation(sidecarId: sidecar.id, baseURL: url)
                await onRefresh()
                onDeleted()
                dismiss()
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func loadLogs() {
        guard let url = settings.serverURL else { return }
        logsLoading = true
        logsError = nil
        let targetFile = selectedLogFile
        Task {
            defer { logsLoading = false }
            do {
                let res = try await APIClient.shared.fetchAutomationLogs(
                    sidecarId: sidecar.id,
                    tail: 200,
                    file: targetFile,
                    baseURL: url
                )
                logsText = res.logs
                logsTruncated = res.truncated
                if !res.files.isEmpty {
                    logFiles = res.files
                }
                if !res.filename.isEmpty {
                    selectedLogFile = res.filename
                }
            } catch {
                logsError = error.localizedDescription
            }
        }
    }
}

// MARK: - Full-Height Native Prompt Editor Sheet

struct AutomationPromptEditorSheet: View {
    let taskName: String
    let initialPrompt: String
    let onSave: (String) async throws -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var draftPrompt: String
    @State private var isSaving = false
    @State private var errorMessage: String? = nil
    @FocusState private var isFocused: Bool

    init(taskName: String, initialPrompt: String, onSave: @escaping (String) async throws -> Void) {
        self.taskName = taskName
        self.initialPrompt = initialPrompt
        self.onSave = onSave
        self._draftPrompt = State(initialValue: initialPrompt)
    }

    private var trimmedDraft: String {
        draftPrompt.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var isDirty: Bool {
        trimmedDraft != initialPrompt.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "编辑执行指令"),
                subtitle: taskName,
                doneTitle: String(localized: "取消"),
                showBottomDivider: true,
                onDismiss: { if !isSaving { dismiss() } }
            ) {
                Text("\(trimmedDraft.count) \(String(localized: "字符"))")
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                    .monospacedDigit()
                    .foregroundColor(OnyxTheme.inkMuted)
            }

            ZStack(alignment: .topLeading) {
                if draftPrompt.isEmpty {
                    Text("输入每次触发时交给 Agent 执行的完整指令…")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .foregroundColor(OnyxTheme.inkTertiary)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 14)
                        .allowsHitTesting(false)
                }
                TextEditor(text: $draftPrompt)
                    .font(OnyxFont.sans(OnyxFont.base))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .scrollContentBackground(.hidden)
                    .focused($isFocused)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(OnyxTheme.surface)

            OnyxBottomActionBar {
                HStack(spacing: 10) {
                    Button(String(localized: "取消")) {
                        dismiss()
                    }
                    .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                    .disabled(isSaving)

                    Button(isSaving ? String(localized: "保存中...") : String(localized: "保存")) {
                        submit()
                    }
                    .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                    .disabled(isSaving || trimmedDraft.isEmpty || !isDirty)
                }
            }
        }
        .onyxSheetSurface()
        .alert("保存失败", isPresented: Binding(
            get: { errorMessage != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { errorMessage = nil }
        } message: {
            Text(errorMessage ?? "")
        }
        .onAppear {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.2) {
                isFocused = true
            }
        }
        .presentationDetents([.large])
    }

    private func submit() {
        guard !trimmedDraft.isEmpty else { return }
        isSaving = true
        Task {
            defer { isSaving = false }
            do {
                try await onSave(trimmedDraft)
                dismiss()
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }
}

// MARK: - Structured Create Automation Sheet (Desktop `tBd` equivalent)

struct CreateAutomationSheet: View {
    let existingIds: Set<String>
    let onCreated: () async -> Void

    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    @State private var settings = AppSettings.shared

    @State private var name: String = ""
    @State private var scheduleDraft: AutomationScheduleDraft = {
        var d = AutomationScheduleDraft()
        d.timeZone = TimeZone.current.identifier
        return d
    }()
    @State private var selectedModel: String = ""
    @State private var selectedProjectId: String = ""
    @State private var prompt: String = ""
    @State private var availableProjects: [ProjectItem] = []
    @State private var isCreating: Bool = false
    @State private var errorMessage: String? = nil

    private var modelOptions: [ModelOption] {
        let live = ModelCatalogStore.shared.allOptions
        return live.isEmpty ? ModelDefaultsLogic.fallbackOptions : live
    }

    private var selectableProjects: [ProjectItem] {
        availableProjects.filter { !$0.isPureChat && ($0.rawId?.isEmpty == false) }
    }

    private var slugPreview: String {
        AutomationSlugHelper.slug(for: name)
    }

    private var isDuplicateName: Bool {
        let slug = slugPreview
        guard !slug.isEmpty else { return false }
        return existingIds.contains(slug) || existingIds.contains("schedule-\(slug)")
    }

    private var canSubmit: Bool {
        !isCreating &&
        !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
        !isDuplicateName &&
        !scheduleDraft.resolvedCron().isEmpty &&
        !prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "新建定时任务"),
                doneTitle: String(localized: "取消"),
                showBottomDivider: true,
                onDismiss: { if !isCreating { dismiss() } }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 18) {
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "任务名称"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 8) {
                                TextField("例如：晨间 PR 汇总", text: $name)
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .onyxInputField(verticalPadding: 9, horizontalPadding: 11)
                                if isDuplicateName {
                                    Label("已存在同名任务（ID: \(slugPreview)），请更换名称", systemImage: "exclamationmark.triangle.fill")
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.error)
                                } else if !slugPreview.isEmpty {
                                    Text("ID: \(slugPreview)")
                                        .font(OnyxFont.mono(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                            }
                        }
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "执行频率与时间"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 10) {
                                AutomationScheduleEditorView(draft: $scheduleDraft)
                                let cronPreview = scheduleDraft.resolvedCron()
                                if !cronPreview.isEmpty {
                                    OnyxHairlineDivider()
                                    HStack(spacing: 6) {
                                        Image(systemName: "clock")
                                            .font(.system(size: 12))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                        Text(AutomationCronHelper.humanSummary(cronPreview))
                                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                        Spacer()
                                    }
                                    .padding(.top, 2)
                                }
                            }
                        }
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "运行环境"))
                        OnyxGroupedCard(padding: 14) {
                            VStack(alignment: .leading, spacing: 12) {
                                HStack(spacing: 8) {
                                    Text("执行模型")
                                        .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                    Spacer(minLength: 8)
                                    let modelLabel = selectedModel.isEmpty
                                        ? String(localized: "默认模型")
                                        : (modelOptions.first(where: { $0.id == selectedModel })?.name ?? selectedModel)
                                    Menu {
                                        Button {
                                            selectedModel = ""
                                        } label: {
                                            if selectedModel.isEmpty {
                                                Label("默认模型", systemImage: "checkmark")
                                            } else {
                                                Text("默认模型")
                                            }
                                        }
                                        ForEach(modelOptions) { opt in
                                            Button {
                                                selectedModel = opt.id
                                            } label: {
                                                if selectedModel == opt.id {
                                                    Label(opt.name, systemImage: "checkmark")
                                                } else {
                                                    Text(opt.name)
                                                }
                                            }
                                        }
                                    } label: {
                                        OnyxDropdownTrigger(text: modelLabel)
                                    }
                                }
                                if !selectableProjects.isEmpty {
                                    OnyxHairlineDivider()
                                    HStack(spacing: 8) {
                                        Text("绑定项目")
                                            .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                        Spacer(minLength: 8)
                                        let projLabel = selectedProjectId.isEmpty
                                            ? String(localized: "默认 / 不指定")
                                            : (selectableProjects.first(where: { $0.rawId == selectedProjectId })?.displayName ?? selectedProjectId)
                                        Menu {
                                            Button {
                                                selectedProjectId = ""
                                            } label: {
                                                if selectedProjectId.isEmpty {
                                                    Label("默认 / 不指定", systemImage: "checkmark")
                                                } else {
                                                    Text("默认 / 不指定")
                                                }
                                            }
                                            ForEach(selectableProjects) { proj in
                                                if let pid = proj.rawId {
                                                    Button {
                                                        selectedProjectId = pid
                                                    } label: {
                                                        if selectedProjectId == pid {
                                                            Label(proj.displayName, systemImage: "checkmark")
                                                        } else {
                                                            Text(proj.displayName)
                                                        }
                                                    }
                                                }
                                            }
                                        } label: {
                                            OnyxDropdownTrigger(text: projLabel)
                                        }
                                    }
                                }
                            }
                        }
                    }

                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "执行指令"))
                        OnyxGroupedCard(padding: 12) {
                            ZStack(alignment: .topLeading) {
                                if prompt.isEmpty {
                                    Text("描述每次触发时 Agent 需要完成的任务、数据源和输出格式…")
                                        .font(OnyxFont.sans(OnyxFont.base))
                                        .foregroundColor(OnyxTheme.inkTertiary)
                                        .padding(.top, 8)
                                        .padding(.leading, 4)
                                        .allowsHitTesting(false)
                                }
                                TextEditor(text: $prompt)
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                    .scrollContentBackground(.hidden)
                                    .frame(minHeight: 150)
                            }
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 14)
                .padding(.bottom, 24)
            }

            OnyxBottomActionBar {
                Button(isCreating ? String(localized: "创建中...") : String(localized: "创建")) {
                    submitCreate()
                }
                .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 12))
                .disabled(!canSubmit)
            }
        }
        .onyxSheetSurface()
        .task {
            let cached = ProjectCacheManager.shared.loadProjects()
            if !cached.isEmpty { availableProjects = cached }
            if let url = settings.serverURL, let live = try? await APIClient.shared.fetchProjects(baseURL: url), !live.isEmpty {
                availableProjects = live
            }
        }
        .alert("创建失败", isPresented: Binding(
            get: { errorMessage != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { errorMessage = nil }
        } message: {
            Text(errorMessage ?? "")
        }
        .presentationDetents([.large])
    }

    private func submitCreate() {
        guard let url = settings.gatewayURL else { return }
        let trimmedName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let cronStr = scheduleDraft.resolvedCron()
        let trimmedPrompt = prompt.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedName.isEmpty, !cronStr.isEmpty, !trimmedPrompt.isEmpty else { return }
        isCreating = true
        Task {
            defer { isCreating = false }
            do {
                try await APIClient.shared.createAutomation(
                    name: trimmedName,
                    schedule: cronStr,
                    prompt: trimmedPrompt,
                    model: selectedModel,
                    projectId: selectedProjectId,
                    baseURL: url
                )
                await onCreated()
                dismiss()
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }
}

// MARK: - Shared Visual Schedule Editor (Desktop `Cyd` equivalent)

struct AutomationScheduleDraft: Equatable {
    enum Frequency: String, CaseIterable, Identifiable {
        case hourly = "每小时"
        case daily = "每天"
        case weekdays = "工作日"
        case weekly = "每周"
        case custom = "自定义"
        var id: String { rawValue }
    }

    enum CustomUnit: String, CaseIterable, Identifiable {
        case everyHours = "每隔几小时"
        case multiWeekday = "每周多选"
        case monthly = "每月"
        case rawCron = "Cron 表达式"
        var id: String { rawValue }
    }

    var frequency: Frequency = .daily
    var hour: Int = 9
    var minute: Int = 0
    var weekday: Int = 1 // 1=Mon ... 6=Sat, 0=Sun
    var customUnit: CustomUnit = .everyHours
    var everyHours: Int = 2
    var multiWeekdays: Set<Int> = [1, 3, 5]
    var dayOfMonth: Int = 1
    var rawCron: String = "0 9 * * *"
    var timeZone: String = ""

    static let everyHourChoices = [2, 3, 4, 6, 8, 12]
    static let orderedWeekdays = [1, 2, 3, 4, 5, 6, 0]

    static func from(cronExpression: String, fallbackTimeZone: String? = nil) -> AutomationScheduleDraft {
        var d = AutomationScheduleDraft()
        let parsed = AutomationCronHelper.splitTimeZone(cronExpression)
        d.timeZone = parsed.timeZone ?? (fallbackTimeZone ?? "")
        d.rawCron = cronExpression.trimmingCharacters(in: .whitespacesAndNewlines)

        let parts = parsed.cron.split(whereSeparator: \.isWhitespace).map(String.init)
        guard parts.count == 5 else {
            d.frequency = .custom
            d.customUnit = .rawCron
            return d
        }
        let minStr = parts[0], hourStr = parts[1], domStr = parts[2], monStr = parts[3], dowStr = parts[4]

        if minStr == "0" && hourStr == "*" && domStr == "*" && monStr == "*" && dowStr == "*" {
            d.frequency = .hourly
            return d
        }
        if minStr == "0", hourStr.hasPrefix("*/"),
           let step = Int(hourStr.dropFirst(2)), everyHourChoices.contains(step),
           domStr == "*" && monStr == "*" && dowStr == "*" {
            d.frequency = .custom
            d.customUnit = .everyHours
            d.everyHours = step
            return d
        }
        if let m = Int(minStr), (0...59).contains(m),
           let h = Int(hourStr), (0...23).contains(h),
           monStr == "*" {
            d.hour = h
            d.minute = m
            if domStr == "*" && dowStr == "*" {
                d.frequency = .daily
                return d
            }
            if domStr == "*" && dowStr == "1-5" {
                d.frequency = .weekdays
                return d
            }
            if domStr == "*", let dow = Int(dowStr), (0...7).contains(dow) {
                d.frequency = .weekly
                d.weekday = (dow == 7) ? 0 : dow
                return d
            }
            if domStr == "*", dowStr.contains(",") {
                let rawDays = dowStr.split(separator: ",").compactMap { Int($0) }.filter { (0...7).contains($0) }.map { $0 == 7 ? 0 : $0 }
                if !rawDays.isEmpty {
                    d.frequency = .custom
                    d.customUnit = .multiWeekday
                    d.multiWeekdays = Set(rawDays)
                    return d
                }
            }
            if dowStr == "*", let dom = Int(domStr), (1...28).contains(dom) {
                d.frequency = .custom
                d.customUnit = .monthly
                d.dayOfMonth = dom
                return d
            }
        }

        d.frequency = .custom
        d.customUnit = .rawCron
        return d
    }

    func resolvedCron() -> String {
        switch frequency {
        case .hourly:
            return AutomationCronHelper.combine(timeZone: timeZone, cron: "0 * * * *")
        case .daily:
            return AutomationCronHelper.combine(timeZone: timeZone, cron: "\(minute) \(hour) * * *")
        case .weekdays:
            return AutomationCronHelper.combine(timeZone: timeZone, cron: "\(minute) \(hour) * * 1-5")
        case .weekly:
            return AutomationCronHelper.combine(timeZone: timeZone, cron: "\(minute) \(hour) * * \(weekday)")
        case .custom:
            switch customUnit {
            case .everyHours:
                return AutomationCronHelper.combine(timeZone: timeZone, cron: "0 */\(everyHours) * * *")
            case .multiWeekday:
                let sorted = Self.orderedWeekdays.filter { multiWeekdays.contains($0) }
                let list = sorted.isEmpty ? "1" : sorted.map(String.init).joined(separator: ",")
                return AutomationCronHelper.combine(timeZone: timeZone, cron: "\(minute) \(hour) * * \(list)")
            case .monthly:
                return AutomationCronHelper.combine(timeZone: timeZone, cron: "\(minute) \(hour) \(dayOfMonth) * *")
            case .rawCron:
                return rawCron.trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
    }
}

struct AutomationScheduleEditorView: View {
    @Environment(\.onyxRadii) private var radii
    @Binding var draft: AutomationScheduleDraft

    private var needsTimePicker: Bool {
        switch draft.frequency {
        case .hourly: return false
        case .daily, .weekdays, .weekly: return true
        case .custom: return draft.customUnit == .multiWeekday || draft.customUnit == .monthly
        }
    }

    private var timeBinding: Binding<Date> {
        Binding(
            get: {
                var comps = Calendar.current.dateComponents([.year, .month, .day], from: Date())
                comps.hour = draft.hour
                comps.minute = draft.minute
                return Calendar.current.date(from: comps) ?? Date()
            },
            set: { newDate in
                let comps = Calendar.current.dateComponents([.hour, .minute], from: newDate)
                draft.hour = comps.hour ?? 9
                draft.minute = comps.minute ?? 0
            }
        )
    }

    private static func weekdayLabel(_ day: Int) -> String {
        switch day {
        case 1: return String(localized: "周一")
        case 2: return String(localized: "周二")
        case 3: return String(localized: "周三")
        case 4: return String(localized: "周四")
        case 5: return String(localized: "周五")
        case 6: return String(localized: "周六")
        default: return String(localized: "周日")
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Text("执行频率")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.ink)
                Spacer(minLength: 8)
                Menu {
                    ForEach(AutomationScheduleDraft.Frequency.allCases) { f in
                        Button {
                            draft.frequency = f
                        } label: {
                            if draft.frequency == f {
                                Label(LocalizedStringKey(f.rawValue), systemImage: "checkmark")
                            } else {
                                Text(LocalizedStringKey(f.rawValue))
                            }
                        }
                    }
                } label: {
                    OnyxDropdownTrigger(text: NSLocalizedString(draft.frequency.rawValue, comment: ""))
                }
            }

            if draft.frequency == .hourly {
                Text("每小时整点自动执行（0 * * * *）")
                    .font(.system(size: 13))
                    .foregroundColor(.secondary)
            } else if draft.frequency == .weekly {
                HStack(spacing: 8) {
                    Text("星期")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                        .foregroundColor(OnyxTheme.ink)
                    Spacer(minLength: 8)
                    Menu {
                        ForEach([1, 2, 3, 4, 5, 6, 0], id: \.self) { day in
                            Button {
                                draft.weekday = day
                            } label: {
                                if draft.weekday == day {
                                    Label(Self.weekdayLabel(day), systemImage: "checkmark")
                                } else {
                                    Text(Self.weekdayLabel(day))
                                }
                            }
                        }
                    } label: {
                        OnyxDropdownTrigger(text: Self.weekdayLabel(draft.weekday))
                    }
                }
            } else if draft.frequency == .custom {
                HStack(spacing: 8) {
                    Text("重复方式")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                        .foregroundColor(OnyxTheme.ink)
                    Spacer(minLength: 8)
                    Menu {
                        ForEach(AutomationScheduleDraft.CustomUnit.allCases) { u in
                            Button {
                                draft.customUnit = u
                            } label: {
                                if draft.customUnit == u {
                                    Label(LocalizedStringKey(u.rawValue), systemImage: "checkmark")
                                } else {
                                    Text(LocalizedStringKey(u.rawValue))
                                }
                            }
                        }
                    } label: {
                        OnyxDropdownTrigger(text: NSLocalizedString(draft.customUnit.rawValue, comment: ""))
                    }
                }

                switch draft.customUnit {
                case .everyHours:
                    HStack(spacing: 8) {
                        Text("间隔小时")
                            .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                            .foregroundColor(OnyxTheme.ink)
                        Spacer(minLength: 8)
                        Menu {
                            ForEach(AutomationScheduleDraft.everyHourChoices, id: \.self) { n in
                                Button {
                                    draft.everyHours = n
                                } label: {
                                    if draft.everyHours == n {
                                        Label("每 \(n) 小时", systemImage: "checkmark")
                                    } else {
                                        Text("每 \(n) 小时")
                                    }
                                }
                            }
                        } label: {
                            OnyxDropdownTrigger(text: String(localized: "每 \(draft.everyHours) 小时"))
                        }
                    }
                case .multiWeekday:
                    HStack(spacing: 6) {
                        ForEach(AutomationScheduleDraft.orderedWeekdays, id: \.self) { day in
                            let selected = draft.multiWeekdays.contains(day)
                            Button {
                                if selected && draft.multiWeekdays.count > 1 {
                                    draft.multiWeekdays.remove(day)
                                } else {
                                    draft.multiWeekdays.insert(day)
                                }
                            } label: {
                                Text(AutomationCronHelper.shortWeekdayName(day))
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: selected ? .semibold : .medium))
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 6)
                                    .background(selected ? OnyxTheme.actionBg : OnyxTheme.muted)
                                    .foregroundColor(selected ? OnyxTheme.actionFg : OnyxTheme.ink)
                                    .clipShape(RoundedRectangle(cornerRadius: radii.fieldRadius, style: .continuous))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: radii.fieldRadius, style: .continuous)
                                            .stroke(selected ? Color.clear : OnyxTheme.border, lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.borderless)
                        }
                    }
                case .monthly:
                    HStack(spacing: 8) {
                        Text("每月日期")
                            .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                            .foregroundColor(OnyxTheme.ink)
                        Spacer(minLength: 8)
                        Menu {
                            ForEach(1...28, id: \.self) { day in
                                Button {
                                    draft.dayOfMonth = day
                                } label: {
                                    if draft.dayOfMonth == day {
                                        Label("每月 \(day) 日", systemImage: "checkmark")
                                    } else {
                                        Text("每月 \(day) 日")
                                    }
                                }
                            }
                        } label: {
                            OnyxDropdownTrigger(text: String(localized: "每月 \(draft.dayOfMonth) 日"))
                        }
                    }
                case .rawCron:
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Cron 表达式")
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                        TextField("例如 0 9 * * *", text: $draft.rawCron)
                            .font(OnyxFont.mono(OnyxFont.base))
                            .onyxInputField(verticalPadding: 7, horizontalPadding: 10)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                    }
                }
            }

            if needsTimePicker {
                DatePicker("触发时间", selection: timeBinding, displayedComponents: .hourAndMinute)
                    .datePickerStyle(.compact)
            }

            if !draft.timeZone.isEmpty && !(draft.frequency == .custom && draft.customUnit == .rawCron) {
                Text("时区：\(draft.timeZone)")
                    .font(.system(size: 12))
                    .foregroundColor(.secondary)
            }
        }
    }
}

// MARK: - Helpers (Slug, DataSource Extraction, Cron Parsing & Formatting)

enum AutomationSlugHelper {
    static func slug(for raw: String) -> String {
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !lower.isEmpty else { return "" }
        var out = ""
        var prevDash = false
        for scalar in lower.unicodeScalars {
            if CharacterSet.alphanumerics.contains(scalar) && scalar.isASCII {
                out.unicodeScalars.append(scalar)
                prevDash = false
            } else if !prevDash && !out.isEmpty {
                out.append("-")
                prevDash = true
            }
        }
        return out.trimmingCharacters(in: CharacterSet(charactersIn: "-"))
    }
}

enum AutomationDataSourceExtractor {
    private static let patterns: [(regex: String, label: String)] = [
        (#"\bgcalendar\b|calendar"#, "Calendar"),
        (#"\bgmail\b"#, "Gmail"),
        (#"\bgchat\b|google chat"#, "Chat"),
        (#"\bgdocs\b|google docs"#, "Docs"),
        (#"\bgdrive\b|google drive"#, "Drive"),
        (#"\bgsheets\b"#, "Sheets"),
        (#"\bgh\s+|github"#, "GitHub")
    ]

    static func extract(prompt: String, accessGrants: [String]) -> (sources: [String], readOnly: Bool) {
        let corpus = ([prompt] + accessGrants).joined(separator: "\n")
        var found: [String] = []
        for entry in patterns {
            if let re = try? NSRegularExpression(pattern: entry.regex, options: [.caseInsensitive]),
               re.firstMatch(in: corpus, range: NSRange(corpus.startIndex..., in: corpus)) != nil {
                found.append(entry.label)
            }
        }
        let readOnly = !accessGrants.isEmpty && accessGrants.allSatisfy { grant in
            grant.hasPrefix("read_file(") || grant.hasPrefix("read_url(")
        }
        return (found, readOnly)
    }
}

enum AutomationCronHelper {
    private static let isoFractional: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoPlain: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let sqlParser: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd HH:mm:ss"
        return f
    }()

    private static let compactDisplay: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = .autoupdatingCurrent
        f.dateFormat = "MM/dd HH:mm"
        return f
    }()

    static func shortWeekdayName(_ day: Int) -> String {
        switch day {
        case 1: return String(localized: "周一")
        case 2: return String(localized: "周二")
        case 3: return String(localized: "周三")
        case 4: return String(localized: "周四")
        case 5: return String(localized: "周五")
        case 6: return String(localized: "周六")
        default: return String(localized: "周日")
        }
    }

    static func parseDate(_ raw: String) -> Date? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        return isoFractional.date(from: trimmed)
            ?? isoPlain.date(from: trimmed)
            ?? sqlParser.date(from: trimmed)
    }

    /// Formats ISO-8601 UTC or SQL timestamps into compact local `MM/dd HH:mm` for cron cards & details.
    static func formatTimestamp(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return raw }
        if let date = parseDate(trimmed) {
            return compactDisplay.string(from: date)
        }
        return trimmed
    }

    static func splitTimeZone(_ raw: String) -> (timeZone: String?, cron: String) {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let prefixes = ["CRON_TZ=", "TZ="]
        for pref in prefixes {
            if trimmed.hasPrefix(pref) {
                let rest = String(trimmed.dropFirst(pref.count))
                if let spaceIdx = rest.firstIndex(where: { $0.isWhitespace }) {
                    let tz = String(rest[..<spaceIdx])
                    let cron = rest[spaceIdx...].trimmingCharacters(in: .whitespacesAndNewlines)
                    return (tz, cron)
                }
            }
        }
        return (nil, trimmed)
    }

    static func combine(timeZone: String, cron: String) -> String {
        let tz = timeZone.trimmingCharacters(in: .whitespacesAndNewlines)
        let c = cron.trimmingCharacters(in: .whitespacesAndNewlines)
        return tz.isEmpty ? c : "CRON_TZ=\(tz) \(c)"
    }

    static func humanSummary(_ raw: String) -> String {
        let (tz, cron) = splitTimeZone(raw)
        let parts = cron.split(whereSeparator: \.isWhitespace).map(String.init)
        var base = cron.isEmpty ? String(localized: "未配置调度") : cron
        if parts.count == 5 {
            let min = parts[0], hour = parts[1], dom = parts[2], mon = parts[3], dow = parts[4]
            if min == "0" && hour == "*" && dom == "*" && mon == "*" && dow == "*" {
                base = String(localized: "每小时整点")
            } else if min == "0", hour.hasPrefix("*/"), let step = Int(hour.dropFirst(2)), dom == "*" && mon == "*" && dow == "*" {
                base = String(localized: "每 \(step) 小时")
            } else if let m = Int(min), let h = Int(hour), (0...59).contains(m), (0...23).contains(h), mon == "*" {
                let hm = String(format: "%02d:%02d", h, m)
                if dom == "*" {
                    if dow == "*" {
                        base = String(localized: "每天 \(hm)")
                    } else if dow == "1-5" {
                        base = String(localized: "工作日 \(hm)")
                    } else if let d = Int(dow), (0...7).contains(d) {
                        let name = shortWeekdayName(d == 7 ? 0 : d)
                        base = String(localized: "每\(name) \(hm)")
                    } else if dow.contains(",") {
                        let days = dow.split(separator: ",").compactMap { Int($0) }.filter { (0...7).contains($0) }.map { shortWeekdayName($0 == 7 ? 0 : $0) }
                        if !days.isEmpty {
                            let sep = AppUILanguage.current.usesIdeographicComma ? "、" : ", "
                            base = "\(days.joined(separator: sep)) \(hm)"
                        }
                    }
                } else if dow == "*", let dayNum = Int(dom), (1...31).contains(dayNum) {
                    base = String(localized: "每月 \(dayNum) 日 \(hm)")
                }
            }
        }
        if let tz, !tz.isEmpty {
            return "\(base) (\(tz))"
        }
        return base
    }
}
