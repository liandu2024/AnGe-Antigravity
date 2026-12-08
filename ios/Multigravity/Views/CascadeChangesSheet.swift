import SwiftUI

/// 「本会话改动」：Agent 在当前会话里累计改动了哪些文件，点开可看正向 diff（Onyx v2 极简 IDE 列表风格）。
public struct CascadeChangesSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii

    private enum SheetTab: String, CaseIterable {
        case changes = "改动"
        case code = "搜代码"
        case files = "搜文件"
    }

    private enum ChangeFilter: String, CaseIterable {
        case all
        case modify
        case create
        case delete

        var title: String {
            switch self {
            case .all: return String(localized: "全部改动")
            case .modify: return String(localized: "仅修改 (M)")
            case .create: return String(localized: "仅新增 (A)")
            case .delete: return String(localized: "仅删除 (D)")
            }
        }
    }

    @Bindable var viewModel: ChatViewModel
    @State private var selectedTab: SheetTab = .changes
    @State private var changeFilter: ChangeFilter = .all
    @State private var groupByFolder: Bool = false
    @State private var viewingDiffFile: RevertPreviewFile? = nil

    public init(viewModel: ChatViewModel) {
        self.viewModel = viewModel
    }

    private var changesCountBadge: String? {
        guard let count = viewModel.changesSheet?.data?.files.count, count > 0 else { return nil }
        return "\(count)"
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "本会话改动"),
                onDismiss: { dismiss() }
            )

            OnyxSegmentedControl(
                selection: $selectedTab,
                options: [
                    OnyxSegmentOption(.changes, title: String(localized: "改动"), badge: changesCountBadge),
                    OnyxSegmentOption(.code, title: String(localized: "搜代码")),
                    OnyxSegmentOption(.files, title: String(localized: "搜文件"))
                ],
                height: 34
            )
            .padding(.horizontal, 16)
            .padding(.bottom, 10)

            Group {
                switch selectedTab {
                case .changes:
                    if let state = viewModel.changesSheet {
                        content(state)
                    } else {
                        Color.clear
                    }
                case .code:
                    WorkspaceSearchTabView(cascadeId: viewModel.cascadeId, mode: .code)
                case .files:
                    WorkspaceSearchTabView(cascadeId: viewModel.cascadeId, mode: .files)
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .onyxSheetSurface()
        .sheet(item: $viewingDiffFile) { file in
            DiffViewerSheet(file: file)
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
        }
    }

    @ViewBuilder
    private func content(_ state: ChangesSheetState) -> some View {
        if state.isLoading {
            VStack(spacing: 12) {
                ProgressView()
                Text("正在汇总代码改动...")
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let err = state.error {
            notice(err, icon: "exclamationmark.triangle", tint: OnyxTheme.warning)
        } else if let data = state.data, data.hasChanges {
            let filteredFiles = filterFiles(data.files)
            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 10) {
                    // 汇总条 + 筛选/目录视图切换
                    HStack(spacing: 10) {
                        Text("\(filteredFiles.count) 个文件")
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.inkSecondary)

                        Text("+\(Self.formatNumber(data.additions))")
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.success)

                        Text("-\(Self.formatNumber(data.deletions))")
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.error)

                        Spacer(minLength: 8)

                        Menu {
                            ForEach(ChangeFilter.allCases, id: \.self) { opt in
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    changeFilter = opt
                                } label: {
                                    if changeFilter == opt {
                                        Label(opt.title, systemImage: "checkmark")
                                    } else {
                                        Text(opt.title)
                                    }
                                }
                            }
                        } label: {
                            Image(systemName: "line.3.horizontal.decrease")
                                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                .foregroundColor(changeFilter == .all ? OnyxTheme.inkMuted : OnyxTheme.inkPrimary)
                                .frame(width: 30, height: 28)
                                .contentShape(Rectangle())
                        }
                        .accessibilityLabel(String(localized: "按改动类型筛选"))

                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.2)) {
                                groupByFolder.toggle()
                            }
                        } label: {
                            Image(systemName: groupByFolder ? "list.bullet" : "rectangle.3.group")
                                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                .foregroundColor(groupByFolder ? OnyxTheme.inkPrimary : OnyxTheme.inkMuted)
                                .frame(width: 30, height: 28)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "切换分组视图"))
                    }
                    .padding(.horizontal, 4)

                    if filteredFiles.isEmpty {
                        OnyxGroupedCard(padding: 20) {
                            Text("当前筛选条件下没有改动文件")
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .frame(maxWidth: .infinity, alignment: .center)
                        }
                    } else if groupByFolder {
                        let groups = groupedByDirectory(filteredFiles)
                        ForEach(groups, id: \.dir) { group in
                            VStack(alignment: .leading, spacing: 0) {
                                OnyxSectionHeader(group.dir)
                                OnyxGroupedCard {
                                    ForEach(Array(group.files.enumerated()), id: \.element.id) { idx, file in
                                        fileRow(file)
                                        if idx < group.files.count - 1 {
                                            OnyxHairlineDivider(leadingInset: 44)
                                        }
                                    }
                                }
                            }
                        }
                    } else {
                        // 单一纯白细框 IDE 文件列表容器（行间 hairline 分隔，零独立厚灰卡片）
                        OnyxGroupedCard {
                            ForEach(Array(filteredFiles.enumerated()), id: \.element.id) { idx, file in
                                fileRow(file)
                                if idx < filteredFiles.count - 1 {
                                    OnyxHairlineDivider(leadingInset: 44)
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
        } else {
            notice(String(localized: "本会话没有产生文件改动"), icon: "checkmark.circle", tint: OnyxTheme.success)
        }
    }

    private func filterFiles(_ files: [RevertPreviewFile]) -> [RevertPreviewFile] {
        switch changeFilter {
        case .all: return files
        case .modify: return files.filter { !["CREATE", "DELETE"].contains($0.actionType.uppercased()) }
        case .create: return files.filter { $0.actionType.uppercased() == "CREATE" }
        case .delete: return files.filter { $0.actionType.uppercased() == "DELETE" }
        }
    }

    private func groupedByDirectory(_ files: [RevertPreviewFile]) -> [(dir: String, files: [RevertPreviewFile])] {
        var map: [String: [RevertPreviewFile]] = [:]
        var order: [String] = []
        for file in files {
            let dir = Self.compactDirectoryPath(for: file)
            let key = dir.isEmpty ? "/" : dir
            if map[key] == nil {
                order.append(key)
            }
            map[key, default: []].append(file)
        }
        return order.map { ($0, map[$0] ?? []) }
    }

    private func notice(_ text: String, icon: String, tint: Color) -> some View {
        VStack(spacing: 10) {
            Image(systemName: icon)
                .font(OnyxFont.sans(28, weight: .light))
                .foregroundColor(tint)
            Text(text)
                .font(OnyxFont.sans(OnyxFont.base))
                .foregroundColor(OnyxTheme.inkMuted)
                .multilineTextAlignment(.center)
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func fileRow(_ file: RevertPreviewFile) -> some View {
        let dirPath = Self.compactDirectoryPath(for: file)
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            viewingDiffFile = file
        } label: {
            HStack(spacing: 10) {
                Image(systemName: Self.fileSymbol(for: file.fileName))
                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                    .foregroundColor(OnyxTheme.inkSecondary)
                    .frame(width: 22, alignment: .center)

                VStack(alignment: .leading, spacing: 2) {
                    Text(file.fileName)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                    if !dirPath.isEmpty {
                        Text(dirPath)
                            .font(OnyxFont.mono(OnyxFont.xs))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                .layoutPriority(1)

                Spacer(minLength: 6)

                actionLetterBadge(file.actionType)

                HStack(spacing: 4) {
                    if file.additions > 0 {
                        Text("+\(file.additions)")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.success)
                    }
                    if file.deletions > 0 {
                        Text("-\(file.deletions)")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .monospacedDigit()
                            .foregroundColor(OnyxTheme.error)
                    }
                }
                .fixedSize(horizontal: true, vertical: false)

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

    private func actionLetterBadge(_ action: String) -> some View {
        let (letter, fg): (String, Color) = {
            switch action.uppercased() {
            case "CREATE": return ("A", OnyxTheme.success)
            case "DELETE": return ("D", OnyxTheme.error)
            default: return ("M", OnyxTheme.inkSecondary)
            }
        }()
        return Text(letter)
            .font(OnyxFont.mono(OnyxFont.xs, weight: .semibold))
            .foregroundColor(fg)
            .frame(width: 22, height: 22)
            .background(
                RoundedRectangle(cornerRadius: radii.microRadius, style: .continuous)
                    .fill(OnyxTheme.frame)
            )
            .overlay(
                RoundedRectangle(cornerRadius: radii.microRadius, style: .continuous)
                    .stroke(OnyxTheme.border, lineWidth: 0.75)
            )
    }

    private static func fileSymbol(for fileName: String) -> String {
        let ext = (fileName as NSString).pathExtension.lowercased()
        switch ext {
        case "md", "markdown", "txt", "rst":
            return "doc.text"
        case "json", "yaml", "yml", "toml", "plist", "xml":
            return "curlybraces"
        case "png", "jpg", "jpeg", "webp", "svg", "gif":
            return "photo"
        default:
            return "chevron.left.forwardslash.chevron.right"
        }
    }

    private static func compactDirectoryPath(for file: RevertPreviewFile) -> String {
        var raw = file.fileUri
        if raw.hasPrefix("file://") {
            raw = URL(string: raw)?.path ?? String(raw.dropFirst("file://".count))
        }
        let dir = (raw as NSString).deletingLastPathComponent
        let parts = dir.split(separator: "/").map(String.init)
        guard !parts.isEmpty else { return "" }
        if parts.count <= 3 {
            return parts.joined(separator: "/")
        }
        return "\(parts[parts.count - 3])/\(parts[parts.count - 2])/\(parts[parts.count - 1])"
    }

    private static func formatNumber(_ value: Int) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .decimal
        formatter.groupingSeparator = ","
        return formatter.string(from: NSNumber(value: value)) ?? "\(value)"
    }
}
