import SwiftUI

/// 对话导轨与大纲导航抽屉（对齐 Antigravity 2.28.1 官方时间线导轨规范）
public struct ConversationNavigatorSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    public let turns: [ConversationTurn]
    public let chapters: [ConversationChapter]
    public let currentTurnIndex: Int?
    public let isLoadingChapterTitles: Bool
    public let onSelectTurn: (ConversationTurn) -> Void
    public let onJumpToTop: () -> Void
    public let onJumpToBottom: () -> Void
    
    @State private var collapsedChapterIds: Set<String> = []
    @State private var selectedChapterId: String? = nil
    
    private struct ScrollTarget: Equatable {
        let id: String
        let anchor: UnitPoint
        let token: UUID = UUID()
    }
    @State private var scrollTarget: ScrollTarget? = nil
    
    private var allCollapsed: Bool {
        guard chapters.count > 1 else { return false }
        return chapters.allSatisfy { collapsedChapterIds.contains($0.id) }
    }
    
    private var activeChapterId: String? {
        if let selected = selectedChapterId, chapters.contains(where: { $0.id == selected }) {
            return selected
        }
        if let cur = currentTurnIndex,
           let matched = chapters.first(where: { ch in ch.turns.contains(where: { $0.turnIndex == cur }) }) {
            return matched.id
        }
        return chapters.first?.id
    }
    
    public init(
        turns: [ConversationTurn],
        chapters: [ConversationChapter],
        currentTurnIndex: Int? = nil,
        isLoadingChapterTitles: Bool = false,
        onSelectTurn: @escaping (ConversationTurn) -> Void,
        onJumpToTop: @escaping () -> Void,
        onJumpToBottom: @escaping () -> Void
    ) {
        self.turns = turns
        self.chapters = chapters
        self.currentTurnIndex = currentTurnIndex
        self.isLoadingChapterTitles = isLoadingChapterTitles
        self.onSelectTurn = onSelectTurn
        self.onJumpToTop = onJumpToTop
        self.onJumpToBottom = onJumpToBottom
    }
    
    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "对话大纲与步骤导轨"),
                showBottomDivider: true,
                onDismiss: { dismiss() }
            )

            VStack(alignment: .leading, spacing: 12) {
                VStack(alignment: .leading, spacing: 12) {
                    headerSummaryBanner

                    if chapters.count > 1 {
                        chapterJumpBar
                    } else if let first = chapters.first, first.isAiTitled {
                        singleChapterAIBanner(first)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 12)

                ScrollView(.vertical, showsIndicators: false) {
                    ScrollViewReader { verticalScrollProxy in
                        LazyVStack(alignment: .leading, spacing: 16) {
                            if chapters.count > 1 {
                                ForEach(chapters) { chapter in
                                    chapterSection(chapter: chapter)
                                        .id(chapter.id)
                                }
                            } else {
                                turnsTimelineList(turns: turns)
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.top, 2)
                        .padding(.bottom, 36)
                        .onChange(of: scrollTarget) { _, target in
                            guard let target = target else { return }
                            withAnimation(.easeInOut(duration: 0.28)) {
                                verticalScrollProxy.scrollTo(target.id, anchor: target.anchor)
                            }
                            DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                                withAnimation(.easeOut(duration: 0.18)) {
                                    verticalScrollProxy.scrollTo(target.id, anchor: target.anchor)
                                }
                            }
                        }
                        .onAppear {
                            if selectedChapterId == nil {
                                selectedChapterId = activeChapterId
                            }
                            if let cur = currentTurnIndex, let target = turns.first(where: { $0.turnIndex == cur }) {
                                DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                                    verticalScrollProxy.scrollTo(target.id, anchor: .center)
                                }
                                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22) {
                                    withAnimation(.easeOut(duration: 0.2)) {
                                        verticalScrollProxy.scrollTo(target.id, anchor: .center)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        .onyxSheetSurface()
        .presentationDetents([.large])
    }

    // MARK: - Summary Banner

    @ViewBuilder
    private var headerSummaryBanner: some View {
        OnyxGroupedCard(padding: 13) {
            HStack(spacing: 12) {
                ZStack {
                    RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                        .fill(OnyxTheme.frame)
                        .frame(width: 34, height: 34)
                        .overlay(
                            RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.75)
                        )
                    Image(systemName: "point.filled.topleft.down.curvedto.point.bottomright.up")
                        .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                }

                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(chapters.count > 1 ? String(localized: "共 \(chapters.count) 个章节 · \(turns.count) 轮问答") : String(localized: "共 \(turns.count) 轮问答步骤"))
                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkPrimary)
                        if isLoadingChapterTitles {
                            ProgressView().controlSize(.mini)
                        }
                    }

                    Text("点击任意步骤即可平滑瞬达对应提问与上下文")
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                }

                Spacer()

                if chapters.count > 1 {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.easeInOut(duration: 0.25)) {
                            if allCollapsed {
                                collapsedChapterIds.removeAll()
                            } else {
                                collapsedChapterIds = Set(chapters.map(\.id))
                            }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: allCollapsed ? "chevron.down.2" : "chevron.up.2")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                            Text(allCollapsed ? String(localized: "展开全部") : String(localized: "折叠全部"))
                                .lineLimit(1)
                        }
                    }
                    .buttonStyle(OnyxSecondaryButtonStyle(compact: true, fullWidth: false))
                    .layoutPriority(1)
                }
            }
        }
    }

    // MARK: - Chapter TOC Jump Bar & Single Chapter AI Banner

    @ViewBuilder
    private var chapterJumpBar: some View {
        ScrollViewReader { tabScrollProxy in
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(Array(chapters.enumerated()), id: \.element.id) { idx, chapter in
                        let isSelected = (chapter.id == activeChapterId)
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            selectedChapterId = chapter.id
                            collapsedChapterIds.remove(chapter.id)
                            withAnimation(.easeInOut(duration: 0.22)) {
                                tabScrollProxy.scrollTo("tab-\(chapter.id)", anchor: .center)
                            }
                            scrollTarget = ScrollTarget(id: chapter.id, anchor: .top)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: chapter.isAiTitled ? "sparkles" : "bookmark")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                    .foregroundColor(isSelected ? OnyxTheme.actionFg : OnyxTheme.inkSecondary)
                                Text("§\(idx + 1) \(chapter.title)")
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(isSelected ? OnyxTheme.actionFg : OnyxTheme.inkPrimary)
                                    .lineLimit(1)
                            }
                            .padding(.horizontal, 11)
                            .padding(.vertical, 6)
                            .frame(maxWidth: 220)
                            .background(isSelected ? OnyxTheme.actionBg : OnyxTheme.surface)
                            .clipShape(radii.fieldShape)
                            .overlay(
                                radii.fieldShape
                                    .stroke(isSelected ? Color.clear : OnyxTheme.outlineBorder, lineWidth: 0.8)
                            )
                        }
                        .buttonStyle(.plain)
                        .id("tab-\(chapter.id)")
                    }
                }
                .padding(.vertical, 2)
            }
            .onAppear {
                if let activeId = activeChapterId {
                    tabScrollProxy.scrollTo("tab-\(activeId)", anchor: .center)
                }
            }
        }
    }

    @ViewBuilder
    private func singleChapterAIBanner(_ chapter: ConversationChapter) -> some View {
        OnyxGroupedCard(padding: 11, fillColor: OnyxTheme.frame) {
            HStack(spacing: 8) {
                Image(systemName: "sparkles")
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                Text(chapter.title)
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .lineLimit(2)
                Spacer()
            }
        }
    }

    // MARK: - Chapter Section

    @ViewBuilder
    private func chapterSection(chapter: ConversationChapter) -> some View {
        let isCollapsed = collapsedChapterIds.contains(chapter.id)
        let containsCurrent = chapter.turns.contains(where: { $0.turnIndex == currentTurnIndex })
        let isSelectedChapter = (chapter.id == activeChapterId)
        let containsError = chapter.turns.contains(where: { $0.hasError })
        let containsActive = chapter.turns.contains(where: { $0.isActive })

        VStack(alignment: .leading, spacing: 8) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.22)) {
                    if isCollapsed {
                        selectedChapterId = chapter.id
                        collapsedChapterIds.remove(chapter.id)
                    } else {
                        collapsedChapterIds.insert(chapter.id)
                    }
                }
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: chapter.isAiTitled ? "sparkles" : (chapter.dateText != nil ? "calendar" : "bookmark"))
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        .foregroundColor(containsCurrent || isSelectedChapter ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted)

                    VStack(alignment: .leading, spacing: 1.5) {
                        Text(chapter.title)
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                            .foregroundColor(containsCurrent || isSelectedChapter ? OnyxTheme.inkPrimary : OnyxTheme.inkSecondary)
                            .lineLimit(1)
                        if let sub = chapter.subtitle, !sub.isEmpty {
                            Text(sub)
                                .font(OnyxFont.sans(OnyxFont.xs))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(1)
                        }
                    }

                    Spacer()

                    HStack(spacing: 5) {
                        if containsCurrent {
                            OnyxMonochromeBadge(String(localized: "当前"), tone: .inverted)
                        }
                        if containsActive {
                            OnyxMonochromeBadge(String(localized: "进行中"), tone: .semantic(OnyxTheme.primary))
                        }
                        if containsError {
                            OnyxMonochromeBadge(String(localized: "异常"), tone: .semantic(OnyxTheme.warning))
                        }
                        OnyxMonochromeBadge(String(localized: "\(chapter.turns.count) 轮"), tone: .muted)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .layoutPriority(1)

                    Image(systemName: "chevron.right")
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .rotationEffect(.degrees(isCollapsed ? 0 : 90))
                        .animation(.easeInOut(duration: 0.22), value: isCollapsed)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 10)
                .background(OnyxTheme.surface)
                .clipShape(RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                        .stroke(OnyxTheme.border, lineWidth: 0.8)
                )
            }
            .buttonStyle(.plain)

            if !isCollapsed {
                turnsTimelineList(turns: chapter.turns)
                    .clipped()
                    .transition(.opacity)
            }
        }
        .clipped()
    }
    
    // MARK: - Timeline List
    
    @ViewBuilder
    private func turnsTimelineList(turns: [ConversationTurn]) -> some View {
        VStack(spacing: 0) {
            ForEach(Array(turns.enumerated()), id: \.element.id) { index, turn in
                let isCurrent = (turn.turnIndex == currentTurnIndex)
                let isFirst = (index == 0)
                let isLast = (index == turns.count - 1)
                
                HStack(alignment: .top, spacing: 14) {
                    // 左侧垂直时间线导轨
                    timelineNode(turn: turn, isCurrent: isCurrent, isFirst: isFirst, isLast: isLast)
                    
                    // 右侧内容卡片
                    turnCard(turn: turn, isCurrent: isCurrent)
                        .id(turn.id)
                }
            }
        }
    }
    
    // MARK: - Timeline Node & Track
    
    @ViewBuilder
    private func timelineNode(turn: ConversationTurn, isCurrent: Bool, isFirst: Bool, isLast: Bool) -> some View {
        VStack(spacing: 0) {
            // 上半段连接线
            Rectangle()
                .fill(isFirst ? Color.clear : Color.secondary.opacity(0.25))
                .frame(width: 2, height: 14)
            
            // 节点指示器
            ZStack {
                if isCurrent {
                    Circle()
                        .fill(OnyxTheme.inkPrimary.opacity(0.14))
                        .frame(width: 22, height: 22)
                }

                Circle()
                    .fill(nodeColor(for: turn, isCurrent: isCurrent))
                    .frame(width: isCurrent ? 13 : 9, height: isCurrent ? 13 : 9)
                    .overlay(
                        Circle()
                            .stroke(OnyxTheme.shell, lineWidth: isCurrent ? 2 : 1.5)
                    )
                
                if turn.hasError {
                    Image(systemName: "exclamationmark")
                        .font(.system(size: 7, weight: .bold))
                        .foregroundColor(.white)
                }
            }
            .frame(width: 22, height: 22)
            
            // 下半段连接线
            Rectangle()
                .fill(isLast ? Color.clear : Color.secondary.opacity(0.25))
                .frame(width: 2)
                .frame(maxHeight: .infinity)
        }
        .frame(width: 22)
    }
    
    private func nodeColor(for turn: ConversationTurn, isCurrent: Bool) -> Color {
        if turn.hasError {
            return OnyxTheme.warning
        }
        if turn.isActive {
            return OnyxTheme.primary
        }
        if isCurrent {
            return OnyxTheme.inkPrimary
        }
        return OnyxTheme.inkMuted.opacity(0.6)
    }

    // MARK: - Turn Card

    @ViewBuilder
    private func turnCard(turn: ConversationTurn, isCurrent: Bool) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            dismiss()
            onSelectTurn(turn)
        } label: {
            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .center, spacing: 8) {
                    OnyxMonochromeBadge(
                        String(localized: "第 \(turn.turnIndex) 轮"),
                        tone: isCurrent ? .inverted : .muted
                    )

                    if let model = turn.modelName {
                        Text(model)
                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }

                    Spacer(minLength: 4)

                    if turn.isActive {
                        HStack(spacing: 4) {
                            ProgressView().controlSize(.mini)
                            Text("处理中")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                .foregroundColor(OnyxTheme.primary)
                                .lineLimit(1)
                        }
                        .fixedSize(horizontal: true, vertical: false)
                    } else if turn.hasError {
                        HStack(spacing: 3) {
                            Image(systemName: "exclamationmark.triangle")
                                .font(OnyxFont.sans(OnyxFont.xs))
                            Text("异常")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                .lineLimit(1)
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundColor(OnyxTheme.warning)
                    }

                    Image(systemName: "chevron.right")
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted.opacity(0.55))
                }

                if turn.isVoiceTurn {
                    HStack(alignment: .center, spacing: 8) {
                        HStack(spacing: 5) {
                            AntigravityVoiceShape()
                                .fill(OnyxTheme.actionFg)
                                .frame(width: 12, height: 12)
                            Text("语音交互")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                .foregroundColor(OnyxTheme.actionFg)
                        }
                        .padding(.horizontal, 8)
                        .padding(.vertical, 3)
                        .background(OnyxTheme.actionBg)
                        .clipShape(radii.microShape)

                        if !turn.promptSummary.isEmpty {
                            Text(turn.promptSummary)
                                .font(OnyxFont.sans(OnyxFont.base, weight: isCurrent ? .semibold : .medium))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                        }
                    }
                } else if turn.isScheduledTask {
                    HStack(alignment: .center, spacing: 8) {
                        HStack(spacing: 5) {
                            Image(systemName: "alarm")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                .foregroundColor(OnyxTheme.actionFg)
                            Text("定时任务")
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                .foregroundColor(OnyxTheme.actionFg)
                        }
                        .padding(.horizontal, 8)
                        .padding(.vertical, 3)
                        .background(OnyxTheme.actionBg)
                        .clipShape(radii.microShape)

                        if !turn.promptSummary.isEmpty {
                            Text(turn.promptSummary)
                                .font(OnyxFont.sans(OnyxFont.base, weight: isCurrent ? .semibold : .medium))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                        }
                    }
                } else {
                    Text(turn.promptSummary)
                        .font(OnyxFont.sans(OnyxFont.base, weight: isCurrent ? .semibold : .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                }

                if !turn.artifacts.isEmpty || turn.totalTools > 0 {
                    HStack(spacing: 6) {
                        if !turn.artifacts.isEmpty {
                            OnyxMonochromeBadge(String(localized: "\(turn.artifacts.count) 个产物"), tone: .muted, isCapsule: false)
                        }
                        if turn.totalTools > 0 {
                            OnyxMonochromeBadge(String(localized: "\(turn.totalTools) 次工具调用"), tone: .semantic(OnyxTheme.success), isCapsule: false)
                        }
                        Spacer()
                    }
                }
            }
            .padding(13)
            .background(OnyxTheme.surface)
            .clipShape(RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                    .stroke(isCurrent ? OnyxTheme.inkPrimary : OnyxTheme.border, lineWidth: isCurrent ? 1.5 : 0.8)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.bottom, 10)
    }
}
