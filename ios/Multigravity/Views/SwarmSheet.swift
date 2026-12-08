import SwiftUI

public typealias SwarmPageView = SwarmSheet

public struct SwarmSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.colorScheme) private var colorScheme
    @Namespace private var tabIndicatorNamespace
    @State private var settings = AppSettings.shared
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared

    public let cascadeId: String
    public let initialBrief: SwarmBrief?
    public let onSelectConversation: ((String) -> Void)?

    @State private var selectedTab: Tab = .overview
    @State private var snapshot: SwarmSnapshot? = nil
    @State private var isLoading: Bool = false
    @State private var isLoadingEarlier: Bool = false
    @State private var lastETag: String? = nil
    @State private var errorMessage: String? = nil
    @State private var consecutivePollFailures: Int = 0
    private let swarmPageSize = 80

    // Overview interactive state
    @State private var feedbackText: String = ""
    @State private var isSendingFeedback: Bool = false
    @FocusState private var isFeedbackFocused: Bool
    @State private var showAttentionDetails: Bool = false
    @State private var expandedWorkflowIds: Set<String> = []

    // Board & Members interactive state
    @State private var expandedSeqs: Set<Int> = []
    @State private var nudgingMembers: Set<String> = []
    @State private var showRetiredMembers: Bool = false
    @State private var toastMessage: String? = nil
    @State private var toastTask: Task<Void, Never>? = nil

    public enum Tab: String, CaseIterable, Identifiable {
        case overview = "综述"
        case board = "消息板"
        case members = "成员"
        case graph = "协作图"

        public var id: String { rawValue }

        public var localizedTitle: String {
            switch self {
            case .overview: return String(localized: "综述")
            case .board: return String(localized: "消息板")
            case .members: return String(localized: "成员")
            case .graph: return String(localized: "协作图")
            }
        }
    }

    public init(
        cascadeId: String,
        initialBrief: SwarmBrief? = nil,
        onSelectConversation: ((String) -> Void)? = nil
    ) {
        self.cascadeId = cascadeId
        self.initialBrief = initialBrief
        self.onSelectConversation = onSelectConversation
    }

    private var cardSurface: Color {
        colorScheme == .dark ? OnyxTheme.elevated : OnyxTheme.surface
    }

    private var pageBackground: Color {
        selectedTab == .board ? OnyxTheme.surface : OnyxTheme.shell
    }

    private var activeSynthesized: SwarmSynthesizedModel? {
        snapshot.map { SwarmHiveEngine.synthesize($0) }
    }

    private var visibleBoardMessages: [SwarmBoardMessage] {
        snapshot?.messages.filter { !$0.text.hasPrefix("[channel]") } ?? []
    }

    private var visibleBoardCount: Int {
        guard let snap = snapshot else { return initialBrief?.latestSeq ?? 0 }
        let localCount = visibleBoardMessages.count
        if snap.totalMessages > localCount {
            return snap.totalMessages
        }
        return localCount
    }

    private var taskMembers: [SwarmMemberInfo] {
        guard let snap = snapshot else { return [] }
        return snap.members.filter { !$0.roleWorker && !SwarmHelpers.isRoleWorker(name: $0.name, role: $0.role) }
    }

    private var activeMemberCount: Int {
        let count = taskMembers.filter { !$0.killed }.count
        if count > 0 { return count }
        return initialBrief?.totalMembers ?? taskMembers.count
    }

    public var body: some View {
        VStack(spacing: 0) {
            solidTopHeader
            underlineTabBar

            Rectangle()
                .fill(OnyxTheme.border)
                .frame(height: 0.5)

            Group {
                if isLoading && snapshot == nil {
                    loadingStateView
                } else if let error = errorMessage, snapshot == nil {
                    errorStateView(error)
                } else if let snap = snapshot {
                    switch selectedTab {
                    case .overview:
                        overviewTabView(snap)
                    case .board:
                        boardTabView(snap)
                    case .members:
                        membersTabView(snap)
                    case .graph:
                        SwarmGraphTabView(
                            snapshot: snap,
                            onSelectConversation: onSelectConversation,
                            onDismissSheet: { dismiss() }
                        )
                    }
                } else {
                    emptyStateView
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .background(pageBackground.ignoresSafeArea())
        .navigationBarBackButtonHidden(true)
        .toolbar(.hidden, for: .navigationBar)
        .background(
            SwipeBackEnabler(
                isDisabled: false,
                isSplitDetail: false
            )
        )
        .environment(\.currentCascadeId, cascadeId)
        .overlay(alignment: .bottom) {
            if let toast = toastMessage {
                toastBanner(toast)
                    .padding(.bottom, selectedTab == .overview ? 78 : 24)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .allowsHitTesting(false)
            }
        }
        .animation(.easeOut(duration: 0.18), value: toastMessage)
        .task {
            await loadSnapshot(silent: false)
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 3_000_000_000)
                if Task.isCancelled { break }
                if scenePhase != .active { continue }
                await loadSnapshot(silent: true)
            }
        }
        .onDisappear {
            toastTask?.cancel()
            toastTask = nil
        }
    }

    // MARK: - 1. Solid Opaque Header (44pt + Safe Area, Zero Blur)

    private var headerTitle: String {
        if let t = snapshot?.title.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty {
            return t
        }
        if let t = initialBrief?.title.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty {
            return t
        }
        return String(localized: "蜂群协同")
    }

    private var headerStatus: (label: String, color: Color) {
        if consecutivePollFailures >= 2 {
            return (String(localized: "重连中"), OnyxTheme.warning)
        }
        if let snap = snapshot {
            let synth = SwarmHiveEngine.synthesize(snap)
            let phaseLower = snap.brief.phase.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let hasWorking = taskMembers.contains { !$0.killed && $0.status.lowercased() == "working" }
                || snap.brief.workingCount > 0
            if synth.finished || phaseLower.contains("done") || phaseLower.contains("complete") || phaseLower.contains("完成") {
                if !hasWorking {
                    return (String(localized: "已完成"), OnyxTheme.success)
                }
            }
            if hasWorking || phaseLower.contains("exec") || phaseLower.contains("run") || phaseLower.contains("work") {
                return (String(localized: "执行中"), OnyxTheme.primary)
            }
            if phaseLower.contains("plan") || phaseLower.contains("规划") || (visibleBoardMessages.isEmpty && synth.totalTasksCount == 0) {
                return (String(localized: "规划中"), OnyxTheme.inkMuted)
            }
            if snap.brief.active {
                return (String(localized: "执行中"), OnyxTheme.primary)
            }
            return (String(localized: "已完成"), OnyxTheme.success)
        }
        if let badge = SwarmStatusPresentation.badge(for: initialBrief) {
            if badge.dotColor == OnyxTheme.success {
                return (String(localized: "已完成"), OnyxTheme.success)
            }
            if badge.dotColor == OnyxTheme.inkMuted {
                return (String(localized: "规划中"), OnyxTheme.inkMuted)
            }
            return (String(localized: "执行中"), OnyxTheme.primary)
        }
        return (String(localized: "规划中"), OnyxTheme.inkMuted)
    }

    private var solidTopHeader: some View {
        let status = headerStatus
        return HStack(spacing: 6) {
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

            Text(headerTitle)
                .font(.system(size: 16, weight: .semibold))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1)
                .truncationMode(.tail)
                .frame(maxWidth: .infinity, alignment: .leading)

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                Task { await loadSnapshot(silent: false) }
            } label: {
                HStack(spacing: 5) {
                    Circle()
                        .fill(status.color)
                        .frame(width: 6.5, height: 6.5)
                    Text(status.label)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(OnyxTheme.frame)
                .clipShape(uiPrefs.fieldShape)
                .overlay(
                    uiPrefs.fieldShape
                        .stroke(OnyxTheme.border, lineWidth: 0.75)
                )
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "刷新蜂群状态"))
        }
        .padding(.leading, 4)
        .padding(.trailing, 14)
        .frame(height: 44)
        .background(
            OnyxTheme.surface
                .ignoresSafeArea(.container, edges: .top)
        )
    }

    // MARK: - 2. Single-Row Four-Tab Bar (Matching Home "任务 | 项目" Underline Style)

    private var underlineTabBar: some View {
        let boardCount = visibleBoardCount
        let memberCount = activeMemberCount

        return HStack(spacing: 20) {
            ForEach(Tab.allCases) { tab in
                let isSelected = (selectedTab == tab)
                let countText: String? = {
                    switch tab {
                    case .board where boardCount > 0: return "\(boardCount)"
                    case .members where memberCount > 0: return "\(memberCount)"
                    default: return nil
                    }
                }()

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.easeInOut(duration: 0.16)) {
                        selectedTab = tab
                    }
                } label: {
                    VStack(spacing: 8) {
                        HStack(spacing: 4) {
                            Text(tab.localizedTitle)
                                .font(.system(size: 14, weight: isSelected ? .semibold : .medium))
                                .foregroundColor(isSelected ? OnyxTheme.ink : OnyxTheme.inkMuted)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)

                            if let countText {
                                Text(countText)
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: isSelected ? .semibold : .regular).monospacedDigit())
                                    .foregroundColor(isSelected ? OnyxTheme.ink : OnyxTheme.inkMuted)
                                    .lineLimit(1)
                            }
                        }

                        ZStack {
                            Rectangle()
                                .fill(Color.clear)
                                .frame(height: 2)
                            if isSelected {
                                Capsule()
                                    .fill(OnyxTheme.ink)
                                    .frame(height: 2)
                                    .matchedGeometryEffect(id: "swarmOnyxTabLine", in: tabIndicatorNamespace)
                            }
                        }
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .padding(.top, 8)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }

            Spacer(minLength: 0)
        }
        .padding(.horizontal, 16)
        .background(OnyxTheme.surface)
    }

    // MARK: - 3. Overview Tab (Goal & Progress, Attention Card, Workflows, Pinned Feedback Bar)

    private struct OverviewAttentionEntry: Identifiable, Equatable {
        let id: String
        let title: String
        let detail: String?
        let isStall: Bool
    }

    private struct OverviewWorkflowEntry: Identifiable, Equatable {
        enum Status: Equatable {
            case done
            case running
            case waiting
            case error
            case idle

            var label: String {
                switch self {
                case .done: return String(localized: "已完成")
                case .running: return String(localized: "进行中")
                case .waiting: return String(localized: "待处理")
                case .error: return String(localized: "异常")
                case .idle: return String(localized: "待命")
                }
            }

            var color: Color {
                switch self {
                case .done: return OnyxTheme.success
                case .running: return OnyxTheme.primary
                case .waiting: return OnyxTheme.warning
                case .error: return OnyxTheme.error
                case .idle: return OnyxTheme.inkMuted
                }
            }
        }

        let id: String
        let title: String
        let subtitle: String?
        let status: Status
        let owners: [String]
        let tasks: [SwarmSynthesizedTask]
    }

    private func buildAttentionEntries(snap: SwarmSnapshot, synth: SwarmSynthesizedModel) -> [OverviewAttentionEntry] {
        var items: [OverviewAttentionEntry] = []
        if let attentions = snap.view?.attention {
            for att in attentions {
                let t = att.title.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !t.isEmpty else { continue }
                items.append(OverviewAttentionEntry(
                    id: att.id,
                    title: t,
                    detail: att.why?.trimmingCharacters(in: .whitespacesAndNewlines),
                    isStall: false
                ))
            }
        }
        if let stallText = synth.stallText, !stallText.isEmpty {
            items.append(OverviewAttentionEntry(
                id: "stall-\(synth.stallSeq ?? 0)",
                title: String(localized: "蜂群暂停推进，等待新指令"),
                detail: stallText,
                isStall: true
            ))
        }
        return items
    }

    private func buildWorkflowEntries(snap: SwarmSnapshot, synth: SwarmSynthesizedModel) -> [OverviewWorkflowEntry] {
        if !synth.threads.isEmpty {
            return synth.threads.map { thread in
                let st: OverviewWorkflowEntry.Status = {
                    switch thread.state {
                    case .done: return .done
                    case .running: return .running
                    case .needs, .waiting: return .waiting
                    case .stuck: return .error
                    case .queued: return .idle
                    }
                }()
                var seen = Set<String>()
                var owners: [String] = []
                for task in thread.tasks {
                    for o in task.owners where seen.insert(o).inserted {
                        owners.append(o)
                    }
                }
                let sub = !thread.now.isEmpty ? thread.now : (!thread.goal.isEmpty ? thread.goal : nil)
                return OverviewWorkflowEntry(
                    id: thread.id,
                    title: thread.title,
                    subtitle: sub,
                    status: st,
                    owners: owners,
                    tasks: thread.tasks
                )
            }
        }
        if !synth.tasks.isEmpty {
            return synth.tasks.map { task in
                let st: OverviewWorkflowEntry.Status = {
                    switch task.state {
                    case .done: return .done
                    case .running: return .running
                    case .blocked:
                        return task.rawState == "failed" ? .error : .waiting
                    case .queued: return .idle
                    }
                }()
                let sub = task.liveActivity ?? (task.note.isEmpty ? nil : task.note)
                return OverviewWorkflowEntry(
                    id: task.id,
                    title: task.title,
                    subtitle: sub,
                    status: st,
                    owners: task.owners,
                    tasks: []
                )
            }
        }
        // Fallback: synthesize from non-coordinator workers when neither threads nor tasks are present
        let workers = taskMembers.filter { $0.name != "coordinator" && $0.role != "coordinator" }
        return workers.map { member in
            let lower = member.status.lowercased()
            let st: OverviewWorkflowEntry.Status = {
                if member.killed { return .done }
                if lower == "working" { return .running }
                if lower == "error" || lower == "stuck" { return .error }
                return .idle
            }()
            let hint = SwarmHelpers.extractRoleHint(for: member.name, role: member.role, messages: snap.messages)
            return OverviewWorkflowEntry(
                id: "member-\(member.name)",
                title: hint.isEmpty || hint == "worker" ? member.name : hint,
                subtitle: member.lastActivity,
                status: st,
                owners: [member.name],
                tasks: []
            )
        }
    }

    @ViewBuilder
    private func overviewTabView(_ snap: SwarmSnapshot) -> some View {
        let synth = SwarmHiveEngine.synthesize(snap)
        let attentions = buildAttentionEntries(snap: snap, synth: synth)
        let workflows = buildWorkflowEntries(snap: snap, synth: synth)

        let resolvedDone: Int = {
            if synth.totalTasksCount > 0 { return synth.doneCount }
            return workflows.filter { $0.status == .done }.count
        }()
        let resolvedTotal: Int = {
            if synth.totalTasksCount > 0 { return synth.totalTasksCount }
            return workflows.count
        }()

        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    // Card 1: Goal & Overall Progress Bar
                    overviewGoalProgressCard(
                        snap: snap,
                        synth: synth,
                        doneCount: resolvedDone,
                        totalCount: resolvedTotal
                    )

                    // Card 2: Pending Attention Card (Hidden when empty)
                    if !attentions.isEmpty {
                        overviewAttentionCard(attentions: attentions)
                    }

                    // Section 3: Workflows List
                    overviewWorkflowsSection(workflows: workflows, snap: snap)
                }
                .padding(.horizontal, 16)
                .padding(.top, 14)
                .padding(.bottom, 20)
            }
            .scrollDismissesKeyboard(.interactively)
            .modifier(DisableScrollEdgeEffectIfAvailable(edges: .all))
            .refreshable {
                await loadSnapshot(silent: false)
            }

            // Fixed Bottom-Pinned Feedback Input Bar
            overviewPinnedFeedbackBar
        }
        .background(OnyxTheme.shell)
    }

    private func overviewGoalProgressCard(
        snap: SwarmSnapshot,
        synth: SwarmSynthesizedModel,
        doneCount: Int,
        totalCount: Int
    ) -> some View {
        let primaryTitle: String = {
            if !synth.goalTitle.isEmpty { return synth.goalTitle }
            if !snap.title.isEmpty { return snap.title }
            return String(localized: "蜂群协同目标")
        }()
        let subtitle: String = {
            if !synth.goalLine.isEmpty && synth.goalLine != primaryTitle {
                return synth.goalLine
            }
            if !synth.runningSummary.isEmpty && synth.runningSummary != primaryTitle {
                return synth.runningSummary
            }
            if !snap.brief.headline.isEmpty && snap.brief.headline != primaryTitle {
                return snap.brief.headline
            }
            return ""
        }()
        let progress: Double = totalCount > 0 ? min(1.0, max(0.0, Double(doneCount) / Double(totalCount))) : (synth.finished ? 1.0 : 0.0)
        let isAllDone = (totalCount > 0 && doneCount >= totalCount) || synth.finished

        return VStack(alignment: .leading, spacing: 10) {
            Text(primaryTitle)
                .font(OnyxFont.sans(OnyxFont.lg, weight: .bold))
                .foregroundColor(OnyxTheme.ink)
                .lineSpacing(2)
                .fixedSize(horizontal: false, vertical: true)

            if !subtitle.isEmpty {
                Text(subtitle)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .firstTextBaseline) {
                    Text(String(localized: "整体进度"))
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                        .foregroundColor(OnyxTheme.inkMuted)

                    Spacer(minLength: 8)

                    HStack(spacing: 4) {
                        Text("\(doneCount) / \(totalCount)")
                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold).monospacedDigit())
                            .foregroundColor(OnyxTheme.ink)
                        Text(String(localized: "项已完成"))
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                            .foregroundColor(OnyxTheme.inkSecondary)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                }

                GeometryReader { geo in
                    let fillWidth = max(progress > 0 ? 6 : 0, geo.size.width * progress)
                    ZStack(alignment: .leading) {
                        Capsule()
                            .fill(OnyxTheme.badgeBg)
                            .frame(height: 6)

                        Capsule()
                            .fill(isAllDone ? OnyxTheme.success : OnyxTheme.primary)
                            .frame(width: fillWidth, height: 6)
                            .animation(.easeInOut(duration: 0.25), value: progress)
                    }
                }
                .frame(height: 6)
            }
            .padding(.top, 2)
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(cardSurface)
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                .stroke(OnyxTheme.border, lineWidth: 0.75)
        )
    }

    private func overviewAttentionCard(attentions: [OverviewAttentionEntry]) -> some View {
        let first = attentions[0]
        let summaryPrefix = String(localized: "待确认 \(attentions.count) 项")

        return VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                Image(systemName: "exclamationmark.circle")
                    .font(.system(size: 16, weight: .medium))
                    .foregroundColor(OnyxTheme.warning)

                Text("\(summaryPrefix) · \(first.title)")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                    .foregroundColor(OnyxTheme.ink)
                    .lineLimit(showAttentionDetails ? nil : 2)
                    .frame(maxWidth: .infinity, alignment: .leading)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    if first.isStall {
                        isFeedbackFocused = true
                    } else if attentions.count > 1 || (first.detail?.isEmpty == false) {
                        withAnimation(.easeInOut(duration: 0.18)) {
                            showAttentionDetails.toggle()
                        }
                    } else {
                        isFeedbackFocused = true
                    }
                } label: {
                    Text(String(localized: "去处理"))
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .padding(.horizontal, 11)
                        .padding(.vertical, 6)
                        .background(OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.75)
                        )
                }
                .buttonStyle(.plain)
            }
            .padding(.leading, 16)
            .padding(.trailing, 12)
            .padding(.vertical, 12)

            if showAttentionDetails {
                Rectangle()
                    .fill(OnyxTheme.border)
                    .frame(height: 0.5)
                    .padding(.leading, 16)

                VStack(alignment: .leading, spacing: 8) {
                    ForEach(attentions) { item in
                        VStack(alignment: .leading, spacing: 3) {
                            Text(item.title)
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(OnyxTheme.ink)
                            if let detail = item.detail, !detail.isEmpty {
                                Text(detail)
                                    .font(.system(size: 12))
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                        }
                    }

                    HStack(spacing: 10) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isFeedbackFocused = true
                        } label: {
                            Text(String(localized: "回复协调员"))
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(OnyxTheme.ink)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background(OnyxTheme.frame)
                                .clipShape(uiPrefs.fieldShape)
                                .overlay(uiPrefs.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
                        }
                        .buttonStyle(.plain)

                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.16)) {
                                selectedTab = .board
                            }
                        } label: {
                            Text(String(localized: "查看消息板"))
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(.top, 2)
                }
                .padding(.leading, 16)
                .padding(.trailing, 14)
                .padding(.vertical, 10)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(cardSurface)
        .overlay(alignment: .leading) {
            Rectangle()
                .fill(OnyxTheme.warning)
                .frame(width: 4)
        }
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                .stroke(OnyxTheme.border, lineWidth: 0.75)
        )
    }

    @ViewBuilder
    private func overviewWorkflowsSection(workflows: [OverviewWorkflowEntry], snap: SwarmSnapshot) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 6) {
                Text(String(localized: "工作流推进"))
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                Text("\(workflows.count)")
                    .font(.system(size: 13, weight: .semibold).monospacedDigit())
                    .foregroundColor(OnyxTheme.ink)
                Spacer()
            }
            .padding(.top, 2)

            if workflows.isEmpty {
                HStack(spacing: 8) {
                    Image(systemName: "point.3.connected.trianglepath.dotted")
                        .font(.system(size: 14))
                        .foregroundColor(OnyxTheme.inkMuted)
                    Text(String(localized: "协调员正在拆分任务工作流"))
                        .font(.system(size: 13))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .padding(14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(cardSurface)
                .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                        .stroke(OnyxTheme.border, lineWidth: 0.75)
                )
            } else {
                ForEach(workflows) { wf in
                    overviewWorkflowCard(wf, snap: snap)
                }
            }
        }
    }

    private func overviewWorkflowCard(_ wf: OverviewWorkflowEntry, snap: SwarmSnapshot) -> some View {
        let hasExpandableTasks = wf.tasks.count > 1
        let isExpanded = expandedWorkflowIds.contains(wf.id)

        return VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(wf.title)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(OnyxTheme.ink)
                    .lineLimit(2)
                    .frame(maxWidth: .infinity, alignment: .leading)

                HStack(spacing: 5) {
                    Circle()
                        .fill(wf.status.color)
                        .frame(width: 6.5, height: 6.5)
                    Text(wf.status.label)
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                        .foregroundColor(wf.status.color)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
            }

            if let subtitle = wf.subtitle, !subtitle.isEmpty, subtitle != wf.title {
                Text(subtitle)
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .truncationMode(.tail)
            }

            if !wf.owners.isEmpty {
                FlowLayout(horizontalSpacing: 6, verticalSpacing: 6) {
                    ForEach(wf.owners, id: \.self) { owner in
                        Button {
                            openMemberOrSwitchTab(owner, snap: snap)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: memberRoleIcon(for: owner))
                                    .font(.system(size: 11, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                Text(owner)
                                    .font(OnyxFont.mono(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .lineLimit(1)
                            }
                            .padding(.horizontal, 9)
                            .padding(.vertical, 4.5)
                            .background(OnyxTheme.frame)
                            .clipShape(uiPrefs.fieldShape)
                            .overlay(
                                uiPrefs.fieldShape
                                    .stroke(OnyxTheme.border, lineWidth: 0.6)
                            )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            if hasExpandableTasks && isExpanded {
                Rectangle()
                    .fill(OnyxTheme.border)
                    .frame(height: 0.5)
                    .padding(.top, 2)

                VStack(alignment: .leading, spacing: 7) {
                    ForEach(wf.tasks) { task in
                        HStack(spacing: 8) {
                            workflowTaskDot(state: task.state)
                            Text(task.title)
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .regular))
                                .foregroundColor(task.state == .done ? OnyxTheme.inkMuted : OnyxTheme.ink)
                                .lineLimit(2)
                            Spacer(minLength: 4)
                        }
                    }
                }
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(cardSurface)
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                .stroke(OnyxTheme.border, lineWidth: 0.75)
        )
        .contentShape(Rectangle())
        .onTapGesture {
            guard hasExpandableTasks else { return }
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.easeInOut(duration: 0.16)) {
                if isExpanded {
                    expandedWorkflowIds.remove(wf.id)
                } else {
                    expandedWorkflowIds.insert(wf.id)
                }
            }
        }
    }

    @ViewBuilder
    private func workflowTaskDot(state: SwarmTaskBucketState) -> some View {
        switch state {
        case .done:
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 12))
                .foregroundColor(OnyxTheme.success)
        case .running:
            Circle()
                .fill(OnyxTheme.primary)
                .frame(width: 7, height: 7)
                .frame(width: 12, height: 12)
        case .blocked:
            Image(systemName: "exclamationmark.circle")
                .font(.system(size: 12))
                .foregroundColor(OnyxTheme.warning)
        case .queued:
            Circle()
                .stroke(OnyxTheme.inkMuted, lineWidth: 1.2)
                .frame(width: 7, height: 7)
                .frame(width: 12, height: 12)
        }
    }

    private func memberRoleIcon(for name: String) -> String {
        let lower = name.lowercased()
        if lower.contains("coordinator") || lower.contains("lead") {
            return "point.3.connected.trianglepath.dotted"
        }
        if lower.contains("ios") || lower.contains("android") || lower.contains("mobile") {
            return "iphone"
        }
        if lower.contains("web") || lower.contains("ui") || lower.contains("front") || lower.contains("desktop") {
            return "macwindow"
        }
        if lower.contains("verif") || lower.contains("test") || lower.contains("qa") || lower.contains("check") {
            return "checkmark.seal"
        }
        if lower.contains("doc") || lower.contains("design") || lower.contains("plan") {
            return "doc.text"
        }
        return "terminal"
    }

    private var overviewPinnedFeedbackBar: some View {
        let trimmed = feedbackText.trimmingCharacters(in: .whitespacesAndNewlines)
        let canSend = !trimmed.isEmpty && !isSendingFeedback

        return VStack(spacing: 0) {
            Rectangle()
                .fill(OnyxTheme.border)
                .frame(height: 0.5)

            HStack(alignment: .bottom, spacing: 10) {
                TextField(
                    String(localized: "向协调员发送纠偏或补充指令..."),
                    text: $feedbackText,
                    axis: .vertical
                )
                .font(.system(size: 14))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1...4)
                .focused($isFeedbackFocused)
                .submitLabel(.send)
                .onSubmit {
                    if canSend { sendFeedback() }
                }
                .padding(.vertical, 6)

                Button(action: sendFeedback) {
                    ZStack {
                        Circle()
                            .fill(canSend ? OnyxTheme.actionBg : OnyxTheme.badgeBg)
                            .frame(width: 34, height: 34)

                        if isSendingFeedback {
                            ProgressView()
                                .scaleEffect(0.72)
                                .tint(OnyxTheme.actionFg)
                        } else {
                            Image(systemName: "arrow.up")
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundColor(canSend ? OnyxTheme.actionFg : OnyxTheme.inkMuted)
                        }
                    }
                }
                .buttonStyle(.plain)
                .disabled(!canSend)
                .accessibilityLabel(String(localized: "发送纠偏反馈"))
            }
            .padding(.leading, 14)
            .padding(.trailing, 8)
            .padding(.vertical, 7)
            .background(cardSurface)
            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous)
                    .stroke(OnyxTheme.cardEdge, lineWidth: 0.8)
            )
            .padding(.horizontal, 14)
            .padding(.top, 10)
            .padding(.bottom, 10)
        }
        .background(
            OnyxTheme.surface
                .ignoresSafeArea(.container, edges: .bottom)
        )
    }

    // MARK: - 4. Board Tab (Full-Width Solid Timeline Feed + Floating Scroll-to-Bottom Button)

    @ViewBuilder
    private func boardTabView(_ snap: SwarmSnapshot) -> some View {
        let messages = visibleBoardMessages
        if messages.isEmpty {
            VStack(spacing: 10) {
                Spacer()
                Image(systemName: "bubble.left.and.bubble.right")
                    .font(.system(size: 32, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted)
                Text(String(localized: "暂无协作留言"))
                    .font(.system(size: 14, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                Spacer()
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(OnyxTheme.surface)
        } else {
            SwarmBoardTimelineView(
                messages: messages,
                hasMoreBefore: snap.hasMoreBefore,
                isLoadingEarlier: isLoadingEarlier,
                onLoadEarlier: { Task { await loadEarlierMessages() } },
                onRefresh: { await loadSnapshot(silent: false) },
                rowBuilder: { msg in boardTimelineRow(msg) }
            )
            .background(OnyxTheme.surface)
        }
    }

    private func boardTimelineRow(_ msg: SwarmBoardMessage) -> some View {
        let targets = SwarmHelpers.targets(of: msg)
        let bodyText = targets.isEmpty ? msg.text : SwarmHelpers.stripLeadingMentions(msg.text)
        let isExpanded = expandedSeqs.contains(msg.seq)
        let needsClamp = SwarmHelpers.needsBoardClamp(bodyText)

        return VStack(alignment: .leading, spacing: 8) {
            // Routing header: @sender → @target   #seq  HH:mm
            HStack(alignment: .center, spacing: 6) {
                Text("@\(msg.agent)")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(OnyxTheme.ink)
                    .lineLimit(1)
                    .truncationMode(.tail)

                if !targets.isEmpty {
                    Text("→")
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                        .foregroundColor(OnyxTheme.inkMuted)

                    let shownTargets = Array(targets.prefix(2))
                    let extraTargets = max(0, targets.count - shownTargets.count)
                    HStack(spacing: 4) {
                        ForEach(shownTargets, id: \.self) { target in
                            Text("@\(target)")
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                .foregroundColor(OnyxTheme.inkSecondary)
                                .lineLimit(1)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 2.5)
                                .background(OnyxTheme.badgeBg)
                                .clipShape(uiPrefs.microShape)
                        }
                        if extraTargets > 0 {
                            Text("+\(extraTargets)")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium).monospacedDigit())
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                    }
                }

                Spacer(minLength: 8)

                HStack(spacing: 6) {
                    Text("#\(msg.seq)")
                        .font(.system(size: 12, weight: .regular).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkMuted)
                    Text(SwarmHelpers.formatClock(msg.time))
                        .font(.system(size: 12, weight: .regular).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .fixedSize(horizontal: true, vertical: false)
            }

            // Message body with [tag] badge, @mention & inline code highlighting
            SwarmBoardMessageBodyView(
                rawBody: bodyText,
                colorScheme: colorScheme,
                collapsed: needsClamp && !isExpanded
            )

            if needsClamp {
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        if isExpanded {
                            expandedSeqs.remove(msg.seq)
                        } else {
                            expandedSeqs.insert(msg.seq)
                        }
                    }
                } label: {
                    Text(isExpanded ? String(localized: "收起") : String(localized: "展开更多"))
                        .font(.system(size: 12, weight: .medium))
                        .foregroundColor(OnyxTheme.primary)
                }
                .buttonStyle(.plain)
                .padding(.top, 1)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
    }

    // MARK: - 5. Members Tab (Summary Header + Minimal Member Cards)

    @ViewBuilder
    private func membersTabView(_ snap: SwarmSnapshot) -> some View {
        let synth = SwarmHiveEngine.synthesize(snap)
        let activeList = orderedActiveMembers(from: taskMembers)
        let retiredList = taskMembers.filter { $0.killed }.sorted { $0.name < $1.name }

        let workingCount = activeList.filter { isMemberWorking($0, synth: synth) }.count
        let doneCount = activeList.filter { isMemberDone($0, synth: synth) }.count
        let waitingCount = max(0, activeList.count - workingCount - doneCount)

        let summaryText = buildMemberSummary(working: workingCount, waiting: waitingCount, done: doneCount)
        let lastMessageByAgent = buildLastMessageMap(from: snap.messages)

        if activeList.isEmpty && retiredList.isEmpty {
            VStack(spacing: 10) {
                Spacer()
                Image(systemName: "person.2")
                    .font(.system(size: 32, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted)
                Text(String(localized: "暂无蜂群成员信息"))
                    .font(.system(size: 14, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                Spacer()
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(OnyxTheme.shell)
        } else {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 10) {
                    // Active members summary header
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(String(localized: "活跃成员 \(activeList.count)"))
                            .font(.system(size: 13, weight: .medium).monospacedDigit())
                            .foregroundColor(OnyxTheme.inkMuted)

                        Spacer(minLength: 6)

                        if !summaryText.isEmpty {
                            Text(summaryText)
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .regular).monospacedDigit())
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(1)
                        }
                    }
                    .padding(.bottom, 2)

                    ForEach(activeList) { member in
                        memberOnyxCard(
                            member: member,
                            snap: snap,
                            synth: synth,
                            lastMessage: lastMessageByAgent[member.name]
                        )
                    }

                    if !retiredList.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            Button {
                                withAnimation(.easeInOut(duration: 0.16)) {
                                    showRetiredMembers.toggle()
                                }
                            } label: {
                                HStack(spacing: 6) {
                                    Text(String(localized: "已归档成员 \(retiredList.count)"))
                                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium).monospacedDigit())
                                        .foregroundColor(OnyxTheme.inkMuted)
                                    Image(systemName: showRetiredMembers ? "chevron.down" : "chevron.right")
                                        .font(.system(size: 10, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                    Spacer()
                                }
                                .padding(.top, 8)
                                .padding(.bottom, 2)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)

                            if showRetiredMembers {
                                ForEach(retiredList) { member in
                                    memberOnyxCard(
                                        member: member,
                                        snap: snap,
                                        synth: synth,
                                        lastMessage: lastMessageByAgent[member.name]
                                    )
                                }
                            }
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 14)
                .padding(.bottom, 24)
            }
            .modifier(DisableScrollEdgeEffectIfAvailable(edges: .all))
            .refreshable {
                await loadSnapshot(silent: false)
            }
            .background(OnyxTheme.shell)
        }
    }

    private func orderedActiveMembers(from members: [SwarmMemberInfo]) -> [SwarmMemberInfo] {
        members.filter { !$0.killed }.sorted { a, b in
            let aCoord = (a.name == "coordinator" || a.role == "coordinator")
            let bCoord = (b.name == "coordinator" || b.role == "coordinator")
            if aCoord != bCoord { return aCoord }
            let aWork = a.status.lowercased() == "working"
            let bWork = b.status.lowercased() == "working"
            if aWork != bWork { return aWork }
            return a.name < b.name
        }
    }

    private func isMemberWorking(_ member: SwarmMemberInfo, synth: SwarmSynthesizedModel) -> Bool {
        guard !member.killed, !synth.finished else { return false }
        return member.status.lowercased() == "working"
    }

    private func isMemberDone(_ member: SwarmMemberInfo, synth: SwarmSynthesizedModel) -> Bool {
        if member.killed { return true }
        let key = (member.role == "coordinator" || member.name == "coordinator") ? "coordinator" : member.name
        if synth.finished && key != "coordinator" { return true }
        let owned = synth.tasks.filter { $0.owners.contains(key) }
        return key != "coordinator" && !owned.isEmpty && owned.allSatisfy { $0.state == .done }
    }

    private func memberStatusDotColor(_ member: SwarmMemberInfo, synth: SwarmSynthesizedModel) -> Color {
        let lower = member.status.lowercased()
        if !member.killed && (lower == "error" || lower == "stuck") {
            return OnyxTheme.error
        }
        if isMemberWorking(member, synth: synth) {
            return OnyxTheme.primary
        }
        if isMemberDone(member, synth: synth) {
            return OnyxTheme.success
        }
        let key = (member.role == "coordinator" || member.name == "coordinator") ? "coordinator" : member.name
        if synth.members[key]?.status == "waiting_on" {
            return OnyxTheme.warning
        }
        return OnyxTheme.inkMuted
    }

    private func buildMemberSummary(working: Int, waiting: Int, done: Int) -> String {
        var parts: [String] = []
        if working > 0 { parts.append(String(localized: "\(working) 工作中")) }
        if waiting > 0 { parts.append(String(localized: "\(waiting) 等待")) }
        if done > 0 { parts.append(String(localized: "\(done) 完成")) }
        return parts.joined(separator: " · ")
    }

    private func buildLastMessageMap(from messages: [SwarmBoardMessage]) -> [String: SwarmBoardMessage] {
        var map: [String: SwarmBoardMessage] = [:]
        for msg in messages where !msg.text.hasPrefix("[channel]") {
            map[msg.agent] = msg
        }
        return map
    }

    private func memberOnyxCard(
        member: SwarmMemberInfo,
        snap: SwarmSnapshot,
        synth: SwarmSynthesizedModel,
        lastMessage: SwarmBoardMessage?
    ) -> some View {
        let isCoord = (member.name == "coordinator" || member.role == "coordinator")
        let dotColor = memberStatusDotColor(member, synth: synth)
        let roleBadge = isCoord ? String(localized: "协调员") : String(localized: "执行员")
        let isNudging = nudgingMembers.contains(member.name)
        let canOpenSession = !member.conversationId.isEmpty && onSelectConversation != nil

        let shortModel = SwarmHelpers.shortModel(member.model)
        let activityLine: String = {
            let synthKey = isCoord ? "coordinator" : member.name
            if let live = synth.members[synthKey]?.liveText, !live.isEmpty {
                return live
            }
            if let act = member.lastActivity?.trimmingCharacters(in: .whitespacesAndNewlines),
               !act.isEmpty,
               !act.contains("swarm_wait") {
                return act
            }
            if let now = synth.members[synthKey]?.now, !now.isEmpty {
                return now
            }
            if let post = lastMessage {
                return CompactMarkdownPreviewRenderer.normalize(SwarmHelpers.stripLeadingMentions(post.text))
            }
            return isCoord ? String(localized: "协调与分发任务") : String(localized: "待命中")
        }()

        let metaText: String = {
            if !shortModel.isEmpty && !activityLine.isEmpty {
                return "\(shortModel) · \(activityLine)"
            }
            return !shortModel.isEmpty ? shortModel : activityLine
        }()

        let clockText: String = {
            if let postTime = lastMessage?.time, !postTime.isEmpty {
                return SwarmHelpers.formatClock(postTime)
            }
            if let waitTime = member.waitSince, !waitTime.isEmpty {
                return SwarmHelpers.formatClock(waitTime)
            }
            return ""
        }()

        return VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .center, spacing: 7) {
                Circle()
                    .fill(dotColor)
                    .frame(width: 7, height: 7)

                Text(member.name)
                    .font(OnyxFont.mono(OnyxFont.base, weight: .bold))
                    .foregroundColor(member.killed ? OnyxTheme.inkMuted : OnyxTheme.ink)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .layoutPriority(1)

                Text(roleBadge)
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(OnyxTheme.badgeBg)
                    .clipShape(RoundedRectangle(cornerRadius: uiPrefs.microRadius, style: .continuous))

                Spacer(minLength: 4)

                if !member.killed {
                    Button {
                        nudgeMember(member.name)
                    } label: {
                        HStack(spacing: 4) {
                            if isNudging {
                                ProgressView()
                                    .scaleEffect(0.65)
                                    .frame(width: 12, height: 12)
                            } else {
                                Image(systemName: "bell")
                                    .font(.system(size: 12, weight: .medium))
                            }
                            Text(String(localized: "唤醒"))
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                .lineLimit(1)
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .padding(.horizontal, 9)
                        .padding(.vertical, 5)
                        .background(OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.75)
                        )
                    }
                    .buttonStyle(.plain)
                    .disabled(isNudging)
                }

                if canOpenSession {
                    if member.isCurrent {
                        Text(String(localized: "当前"))
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                            .padding(.horizontal, 9)
                            .padding(.vertical, 5)
                            .background(OnyxTheme.badgeBg)
                            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                    } else {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            dismiss()
                            onSelectConversation?(member.conversationId)
                        } label: {
                            HStack(spacing: 3) {
                                Text(String(localized: "查看"))
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .lineLimit(1)
                                Image(systemName: "chevron.right")
                                    .font(.system(size: 10, weight: .semibold))
                            }
                            .fixedSize(horizontal: true, vertical: false)
                            .foregroundColor(OnyxTheme.inkSecondary)
                            .padding(.horizontal, 9)
                            .padding(.vertical, 5)
                            .background(OnyxTheme.frame)
                            .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                                    .stroke(OnyxTheme.border, lineWidth: 0.75)
                            )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text(metaText)
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .frame(maxWidth: .infinity, alignment: .leading)

                if !clockText.isEmpty {
                    Text(clockText)
                        .font(.system(size: 12, weight: .regular).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkMuted)
                        .fixedSize(horizontal: true, vertical: false)
                }
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(cardSurface)
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                .stroke(OnyxTheme.border, lineWidth: 0.75)
        )
    }

    // MARK: - 6. States & Actions

    private var loadingStateView: some View {
        VStack(spacing: 12) {
            Spacer()
            ProgressView()
                .tint(OnyxTheme.inkMuted)
            Text(String(localized: "正在同步蜂群状态..."))
                .font(OnyxFont.sans(OnyxFont.base))
                .foregroundColor(OnyxTheme.inkMuted)
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var emptyStateView: some View {
        VStack(spacing: 10) {
            Spacer()
            Image(systemName: "point.3.connected.trianglepath.dotted")
                .font(.system(size: 34, weight: .regular))
                .foregroundColor(OnyxTheme.inkMuted)
            Text(String(localized: "未检测到当前会话的蜂群协作信息"))
                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                .foregroundColor(OnyxTheme.inkMuted)
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func errorStateView(_ message: String) -> some View {
        VStack(spacing: 12) {
            Spacer()
            Image(systemName: "exclamationmark.circle")
                .font(.system(size: 34, weight: .regular))
                .foregroundColor(OnyxTheme.warning)
            Text(String(localized: "加载蜂群快照失败"))
                .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                .foregroundColor(OnyxTheme.ink)
            Text(message)
                .font(OnyxFont.sans(OnyxFont.compact))
                .foregroundColor(OnyxTheme.inkMuted)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 32)
            Button {
                Task { await loadSnapshot(silent: false) }
            } label: {
                Text(String(localized: "重试"))
                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                    .foregroundColor(OnyxTheme.actionFg)
                    .padding(.horizontal, 18)
                    .padding(.vertical, 8)
                    .background(OnyxTheme.actionBg)
                    .clipShape(uiPrefs.fieldShape)
            }
            .buttonStyle(.plain)
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func toastBanner(_ text: String) -> some View {
        Text(text)
            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
            .foregroundColor(OnyxTheme.actionFg)
            .padding(.horizontal, 14)
            .padding(.vertical, 8)
            .background(OnyxTheme.actionBg)
            .clipShape(uiPrefs.fieldShape)
            .shadow(color: Color.black.opacity(0.14), radius: 8, y: 3)
    }

    private func showToast(_ msg: String) {
        toastTask?.cancel()
        toastMessage = msg
        toastTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_300_000_000)
            guard !Task.isCancelled else { return }
            if toastMessage == msg {
                toastMessage = nil
            }
        }
    }

    private func openMemberOrSwitchTab(_ memberName: String, snap: SwarmSnapshot) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        if let member = snap.members.first(where: { $0.name == memberName }),
           !member.conversationId.isEmpty,
           !member.isCurrent,
           let onSelectConversation {
            dismiss()
            onSelectConversation(member.conversationId)
            return
        }
        withAnimation(.easeInOut(duration: 0.16)) {
            selectedTab = .members
        }
    }

    private func loadSnapshot(silent: Bool) async {
        guard let url = settings.serverURL else {
            if !silent { errorMessage = String(localized: "未连接网关") }
            return
        }
        if !silent {
            isLoading = true
            errorMessage = nil
        }
        do {
            if silent, let existing = self.snapshot, let latestSeq = existing.messages.last?.seq, latestSeq > 0 {
                if let delta = try await APIClient.shared.fetchSwarmSnapshotIfModified(
                    cascadeId: cascadeId,
                    afterSeq: latestSeq,
                    etag: lastETag,
                    baseURL: url
                ) {
                    self.lastETag = delta.etag ?? self.lastETag
                    self.snapshot = existing.mergingMessages(from: delta, isOlderPage: false)
                }
            } else {
                let snap = try await APIClient.shared.fetchSwarmSnapshot(
                    cascadeId: cascadeId,
                    limit: swarmPageSize,
                    baseURL: url
                )
                self.lastETag = snap.etag
                self.snapshot = snap
            }
            self.errorMessage = nil
            self.consecutivePollFailures = 0
        } catch {
            self.consecutivePollFailures += 1
            if !silent || self.snapshot == nil {
                self.errorMessage = error.localizedDescription
            }
        }
        if !silent {
            isLoading = false
        }
    }

    private func loadEarlierMessages() async {
        guard !isLoadingEarlier,
              let url = settings.serverURL,
              let existing = self.snapshot,
              existing.hasMoreBefore else { return }
        let oldest = existing.oldestSeq > 0 ? existing.oldestSeq : (existing.messages.first?.seq ?? 0)
        guard oldest > 0 else { return }
        isLoadingEarlier = true
        defer { isLoadingEarlier = false }
        do {
            let older = try await APIClient.shared.fetchSwarmSnapshot(
                cascadeId: cascadeId,
                beforeSeq: oldest,
                limit: swarmPageSize,
                baseURL: url
            )
            self.snapshot = existing.mergingMessages(from: older, isOlderPage: true)
        } catch {
            showToast(error.localizedDescription)
        }
    }

    private func sendFeedback() {
        guard let url = settings.serverURL else {
            showToast(String(localized: "未连接网关"))
            return
        }
        let text = feedbackText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !isSendingFeedback else { return }

        isSendingFeedback = true
        isFeedbackFocused = false
        let coordId = snapshot?.coordinatorId.isEmpty == false ? snapshot?.coordinatorId : nil
        Task {
            do {
                try await APIClient.shared.sendSwarmFeedback(
                    cascadeId: cascadeId,
                    coordinatorId: coordId,
                    content: text,
                    baseURL: url
                )
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                feedbackText = ""
                showToast(String(localized: "反馈已发送至协调员"))
                await loadSnapshot(silent: true)
            } catch {
                showToast(String(localized: "发送失败: \(error.localizedDescription)"))
            }
            isSendingFeedback = false
        }
    }

    private func nudgeMember(_ member: String) {
        guard let url = settings.serverURL else {
            showToast(String(localized: "未连接网关"))
            return
        }
        nudgingMembers.insert(member)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        let coordId = snapshot?.coordinatorId.isEmpty == false ? snapshot?.coordinatorId : nil

        Task {
            do {
                try await APIClient.shared.nudgeSwarmMember(
                    cascadeId: cascadeId,
                    coordinatorId: coordId,
                    member: member,
                    baseURL: url
                )
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                showToast(String(localized: "已唤醒 @\(member)"))
                await loadSnapshot(silent: true)
            } catch {
                showToast(String(localized: "唤醒失败: \(error.localizedDescription)"))
            }
            nudgingMembers.remove(member)
        }
    }
}

// MARK: - Board Timeline Container with Solid Floating Scroll-to-Bottom Button

private struct SwarmBoardTimelineView<RowContent: View>: View {
    @Environment(\.colorScheme) private var colorScheme

    let messages: [SwarmBoardMessage]
    let hasMoreBefore: Bool
    let isLoadingEarlier: Bool
    let onLoadEarlier: () -> Void
    let onRefresh: () async -> Void
    @ViewBuilder let rowBuilder: (SwarmBoardMessage) -> RowContent

    @State private var showScrollToBottom: Bool = false
    @State private var scrollToBottomTask: Task<Void, Never>? = nil

    private let bottomAnchorID = "SWARM_BOARD_BOTTOM"

    var body: some View {
        ScrollViewReader { proxy in
            ZStack(alignment: .bottomTrailing) {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        if hasMoreBefore {
                            HStack {
                                Spacer()
                                Button(action: onLoadEarlier) {
                                    HStack(spacing: 6) {
                                        if isLoadingEarlier {
                                            ProgressView()
                                                .scaleEffect(0.75)
                                                .tint(OnyxTheme.inkMuted)
                                        }
                                        Text(isLoadingEarlier ? String(localized: "正在加载更早消息...") : String(localized: "加载更早消息"))
                                            .font(.system(size: 13, weight: .regular))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 8)
                                }
                                .buttonStyle(.plain)
                                .disabled(isLoadingEarlier)
                                Spacer()
                            }
                            .padding(.top, 8)
                            .padding(.bottom, 4)
                        }

                        ForEach(Array(messages.enumerated()), id: \.element.id) { idx, msg in
                            rowBuilder(msg)
                            if idx < messages.count - 1 {
                                Rectangle()
                                    .fill(OnyxTheme.border)
                                    .frame(height: 0.5)
                                    .padding(.horizontal, 16)
                            }
                        }

                        Color.clear
                            .frame(maxWidth: .infinity)
                            .frame(height: 1)
                            .id(bottomAnchorID)
                    }
                    .padding(.bottom, 24)
                }
                .modifier(DisableScrollEdgeEffectIfAvailable(edges: .all))
                .refreshable {
                    await onRefresh()
                }
                .onScrollPhaseChange { _, newPhase in
                    if newPhase == .interacting {
                        scrollToBottomTask?.cancel()
                        scrollToBottomTask = nil
                    }
                }
                .onScrollGeometryChange(for: Bool.self) { geo in
                    let totalHeight = geo.contentSize.height + geo.contentInsets.top + geo.contentInsets.bottom
                    let viewportHeight = geo.containerSize.height
                    guard viewportHeight > 0, totalHeight > viewportHeight + 40 else { return false }
                    let distanceFromBottom = (geo.contentSize.height + geo.contentInsets.bottom) - (geo.contentOffset.y + viewportHeight)
                    return distanceFromBottom > 80
                } action: { _, shouldShow in
                    if showScrollToBottom != shouldShow {
                        withAnimation(.easeInOut(duration: 0.16)) {
                            showScrollToBottom = shouldShow
                        }
                    }
                }

                if showScrollToBottom {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        scrollToBottom(proxy: proxy)
                    } label: {
                        Image(systemName: "arrow.down")
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(OnyxTheme.ink)
                            .frame(width: 42, height: 42)
                            .background(colorScheme == .dark ? OnyxTheme.elevated : OnyxTheme.surface)
                            .clipShape(Circle())
                            .overlay(
                                Circle()
                                    .stroke(OnyxTheme.cardEdge, lineWidth: 0.8)
                            )
                            .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.32 : 0.08), radius: 6, x: 0, y: 2)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "直达底部"))
                    .padding(.trailing, 16)
                    .padding(.bottom, 18)
                    .transition(.opacity.combined(with: .scale(scale: 0.9)))
                }
            }
            .onDisappear {
                scrollToBottomTask?.cancel()
                scrollToBottomTask = nil
            }
        }
    }

    private func scrollToBottom(proxy: ScrollViewProxy) {
        scrollToBottomTask?.cancel()
        let lastId = messages.last?.id
        withAnimation(.easeOut(duration: 0.24)) {
            proxy.scrollTo(bottomAnchorID, anchor: .bottom)
        }
        scrollToBottomTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 260_000_000)
            guard !Task.isCancelled else { return }
            if showScrollToBottom {
                if let lastId {
                    proxy.scrollTo(lastId, anchor: .bottom)
                }
                withAnimation(.easeOut(duration: 0.16)) {
                    proxy.scrollTo(bottomAnchorID, anchor: .bottom)
                }
            }
        }
    }
}

// MARK: - Board Message Body Renderer ([tag] Badge + @mention / `code` Pills)

private struct SwarmBoardMessageBodyView: View {
    @Environment(\.onyxRadii) private var radii
    let rawBody: String
    let colorScheme: ColorScheme
    let collapsed: Bool

    private static let leadingTagRegex = try? NSRegularExpression(
        pattern: #"^\[([A-Za-z0-9_\-\.]{1,24})\]\s*"#
    )
    private static let inlineTokenRegex = try? NSRegularExpression(
        pattern: #"`([^`\n]+)`|(@[A-Za-z0-9_\-\.]+)"#
    )

    private var extractedTagAndRemainder: (tag: String?, remainder: String) {
        let trimmed = rawBody.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let regex = Self.leadingTagRegex else { return (nil, trimmed) }
        let ns = trimmed as NSString
        guard let match = regex.firstMatch(in: trimmed, range: NSRange(location: 0, length: ns.length)),
              match.numberOfRanges >= 2 else {
            return (nil, trimmed)
        }
        let tag = ns.substring(with: match.range(at: 1))
        let restStart = match.range.location + match.range.length
        let rest = restStart < ns.length ? ns.substring(from: restStart) : ""
        return (tag, rest)
    }

    private var isComplexMarkdown: Bool {
        let t = rawBody
        return t.contains("```")
            || t.contains("~~~")
            || t.contains("\n# ")
            || t.contains("\n## ")
            || t.contains("\n### ")
            || t.hasPrefix("# ")
            || t.hasPrefix("## ")
            || t.hasPrefix("### ")
            || t.contains("\n| ")
            || t.contains("\n- ")
            || t.contains("\n1. ")
    }

    var body: some View {
        let parsed = extractedTagAndRemainder

        if isComplexMarkdown {
            VStack(alignment: .leading, spacing: 6) {
                if let tag = parsed.tag {
                    Text("[\(tag)]")
                        .font(OnyxFont.mono(OnyxFont.sm, weight: .semibold))
                        .foregroundColor(OnyxTheme.actionFg)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2.5)
                        .background(OnyxTheme.actionBg)
                        .clipShape(RoundedRectangle(cornerRadius: radii.microRadius, style: .continuous))
                }
                SwarmMarkdownBodyView(
                    markdown: parsed.remainder.isEmpty ? rawBody : parsed.remainder,
                    collapsed: collapsed,
                    maxCollapsedHeight: 120,
                    fadeColor: OnyxTheme.surface,
                    scaleMultiplier: 0.92,
                    blockSpacing: 6
                )
            }
        } else {
            Text(buildAttributedBody(tag: parsed.tag, body: parsed.remainder))
                .lineSpacing(4)
                .lineLimit(collapsed ? 5 : nil)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func buildAttributedBody(tag: String?, body: String) -> AttributedString {
        let isDark = (colorScheme == .dark)
        let inkColor = isDark
            ? Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255)
            : Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255)
        let pillBg = isDark
            ? Color.white.opacity(0.095)
            : Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255, opacity: 0.055)
        let tagBg = isDark
            ? Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255)
            : Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255)
        let tagFg = isDark
            ? Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255)
            : Color.white

        var output = AttributedString()
        if let tag {
            var badge = AttributedString("\u{00A0}[\(tag)]\u{00A0}")
            badge.font = OnyxFont.mono(OnyxFont.sm, weight: .semibold)
            badge.foregroundColor = tagFg
            badge.backgroundColor = tagBg
            output.append(badge)

            var gap = AttributedString(" ")
            gap.font = OnyxFont.sans(OnyxFont.base)
            output.append(gap)
        }

        let cleanBody = body.replacingOccurrences(of: "**", with: "")
        guard let regex = Self.inlineTokenRegex else {
            var plain = AttributedString(cleanBody)
            plain.font = OnyxFont.sans(OnyxFont.base)
            plain.foregroundColor = inkColor
            output.append(plain)
            return output
        }

        let ns = cleanBody as NSString
        let matches = regex.matches(in: cleanBody, range: NSRange(location: 0, length: ns.length))
        var cursor = 0

        for match in matches {
            if match.range.location > cursor {
                let segment = ns.substring(with: NSRange(location: cursor, length: match.range.location - cursor))
                var plain = AttributedString(segment)
                plain.font = OnyxFont.sans(OnyxFont.base)
                plain.foregroundColor = inkColor
                output.append(plain)
            }

            if match.range(at: 1).location != NSNotFound {
                // Inline `code`
                let codeText = ns.substring(with: match.range(at: 1))
                var codeAttr = AttributedString("\u{00A0}\(codeText)\u{00A0}")
                codeAttr.font = OnyxFont.mono(OnyxFont.compact, weight: .medium)
                codeAttr.foregroundColor = inkColor
                codeAttr.backgroundColor = pillBg
                output.append(codeAttr)
            } else if match.range(at: 2).location != NSNotFound {
                // @mention capsule
                let mentionText = ns.substring(with: match.range(at: 2))
                var mentionAttr = AttributedString("\u{00A0}\(mentionText)\u{00A0}")
                mentionAttr.font = OnyxFont.sans(OnyxFont.compact, weight: .medium)
                mentionAttr.foregroundColor = inkColor
                mentionAttr.backgroundColor = pillBg
                output.append(mentionAttr)
            }

            cursor = match.range.location + match.range.length
        }

        if cursor < ns.length {
            let tail = ns.substring(from: cursor)
            var plain = AttributedString(tail)
            plain.font = OnyxFont.sans(OnyxFont.base)
            plain.foregroundColor = inkColor
            output.append(plain)
        }

        return output
    }
}
