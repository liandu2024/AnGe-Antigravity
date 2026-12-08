import SwiftUI

/// "投递到…" sheet shown when files are shared into the app from outside (Onyx v2).
struct ShareTargetSheet: View {
    @Environment(\.onyxRadii) private var radii
    @Bindable var inbox: ShareInbox
    let conversations: [ConversationItem]
    let currentConversationId: String?
    let onSelectProject: (ProjectItem) -> Void
    let onSelectConversation: (ConversationItem) -> Void

    private enum Tab: Hashable { case new, existing }
    @State private var tab: Tab
    @State private var query = ""
    @State private var projects: [ProjectItem] = ProjectCacheManager.shared.loadProjects()

    init(
        inbox: ShareInbox,
        conversations: [ConversationItem],
        currentConversationId: String?,
        onSelectProject: @escaping (ProjectItem) -> Void,
        onSelectConversation: @escaping (ConversationItem) -> Void
    ) {
        self.inbox = inbox
        self.conversations = conversations
        self.currentConversationId = currentConversationId
        self.onSelectProject = onSelectProject
        self.onSelectConversation = onSelectConversation
        _tab = State(initialValue: currentConversationId == nil ? .new : .existing)
    }

    private var deliverableCount: Int { inbox.files.filter { $0.isDeliverable }.count }

    private var filteredConversations: [ConversationItem] {
        let q = query.trimmingCharacters(in: .whitespaces).lowercased()
        return conversations
            .filter { !$0.isSubagent && $0.id != currentConversationId }
            .filter { q.isEmpty || $0.title.lowercased().contains(q) || $0.workspaceName.lowercased().contains(q) }
            .sorted { a, b in
                if (a.status == .running) != (b.status == .running) { return a.status == .running }
                return (a.lastModified ?? .distantPast) > (b.lastModified ?? .distantPast)
            }
            .prefix(50)
            .map { $0 }
    }

    var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "投递 \(deliverableCount) 个文件到…"),
                doneTitle: String(localized: "全部丢弃"),
                showBottomDivider: true,
                onDismiss: { inbox.discardAll() }
            )

            fileList

            OnyxSegmentedControl(
                selection: $tab,
                options: [
                    OnyxSegmentOption(.new, title: String(localized: "新对话")),
                    OnyxSegmentOption(.existing, title: String(localized: "现有对话"))
                ],
                height: 34
            )
            .padding(.horizontal, 16)
            .padding(.vertical, 10)

            if deliverableCount == 0 {
                Text("没有可投递的文件")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if tab == .new {
                newConversationList
            } else {
                existingConversationList
            }
        }
        .onyxSheetSurface()
        .presentationDetents([.large])
        .task {
            let fetched = await ProjectCacheManager.shared.fetchAndCacheProjects()
            if !fetched.isEmpty { projects = fetched }
        }
    }

    @ViewBuilder
    private var fileList: some View {
        if inbox.files.count <= 3 {
            fileRows
        } else {
            ScrollView { fileRows }
                .scrollBounceBehavior(.basedOnSize)
                .frame(maxHeight: 260)
        }
    }

    private var fileRows: some View {
        OnyxGroupedCard {
            ForEach(Array(inbox.files.enumerated()), id: \.element.id) { idx, f in
                HStack(spacing: 12) {
                    FileTypeBadge(fileName: f.name, size: 42)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(f.name)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(2)
                        Text(f.rejectReason ?? (FileIconResolver.isWeChatChatArchive(f.name) ? String(localized: "微信聊天记录 · \(formatFileSize(f.size))") : formatFileSize(f.size)))
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(f.rejectReason == nil ? OnyxTheme.inkMuted : OnyxTheme.error)
                            .lineLimit(2)
                    }
                    Spacer(minLength: 4)
                    Button { inbox.remove(f.id) } label: {
                        Image(systemName: "xmark")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .frame(width: 32, height: 32)
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 12)

                if idx < inbox.files.count - 1 {
                    OnyxHairlineDivider(leadingInset: 68)
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 10)
    }

    private var newConversationList: some View {
        let workspaces = projects.filter { !$0.isPureChat }
        return ScrollView(showsIndicators: false) {
            VStack(spacing: 12) {
                OnyxGroupedCard {
                    targetRow(
                        icon: "bubble.left",
                        title: String(localized: "纯对话 (Chat)"),
                        subtitle: String(localized: "不关联任何工作区")
                    ) {
                        onSelectProject(ProjectItem.pureChat)
                    }
                    ForEach(workspaces) { p in
                        OnyxHairlineDivider(leadingInset: 46)
                        targetRow(
                            icon: "folder",
                            title: p.alias?.isEmpty == false ? p.alias! : p.name,
                            subtitle: p.path,
                            subtitleMonospaced: true
                        ) {
                            onSelectProject(p)
                        }
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.bottom, 24)
        }
    }

    private var existingConversationList: some View {
        VStack(spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
                TextField("搜索会话或工作区", text: $query)
                    .font(OnyxFont.sans(OnyxFont.base))
                    .textFieldStyle(.plain)
            }
            .onyxInputField(verticalPadding: 9, horizontalPadding: 12)
            .padding(.horizontal, 16)

            ScrollView(showsIndicators: false) {
                OnyxGroupedCard {
                    let currentItem = (currentConversationId != nil && query.isEmpty)
                        ? conversations.first(where: { $0.id == currentConversationId })
                        : nil

                    if let current = currentItem {
                        targetRow(
                            icon: "bubble.left.fill",
                            iconColor: OnyxTheme.success,
                            title: String(localized: "当前对话"),
                            subtitle: current.title
                        ) {
                            onSelectConversation(current)
                        }
                        if !filteredConversations.isEmpty {
                            OnyxHairlineDivider(leadingInset: 46)
                        }
                    }
                    ForEach(Array(filteredConversations.enumerated()), id: \.element.id) { idx, c in
                        targetRow(
                            icon: "bubble.left",
                            title: c.title,
                            subtitle: [c.isPureChat ? String(localized: "Chat") : c.workspaceName, c.status == .running ? String(localized: "运行中") : nil]
                                .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
                        ) {
                            onSelectConversation(c)
                        }
                        if idx < filteredConversations.count - 1 {
                            OnyxHairlineDivider(leadingInset: 46)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 24)
            }
        }
    }

    private func targetRow(
        icon: String,
        iconColor: Color = OnyxTheme.inkSecondary,
        title: String,
        subtitle: String,
        subtitleMonospaced: Bool = false,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 12) {
                Image(systemName: icon)
                    .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                    .foregroundColor(iconColor)
                    .frame(width: 22, alignment: .center)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                    if !subtitle.isEmpty {
                        Text(subtitle)
                            .font(subtitleMonospaced ? OnyxFont.mono(OnyxFont.xs) : OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                Spacer()
                Image(systemName: "chevron.right")
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}
