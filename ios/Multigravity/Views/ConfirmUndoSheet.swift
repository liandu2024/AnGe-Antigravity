import SwiftUI

public struct ConfirmUndoSheet: View {
    @Bindable var viewModel: ChatViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii
    @State private var viewingDiffFile: RevertPreviewFile? = nil
    
    public init(viewModel: ChatViewModel) {
        self.viewModel = viewModel
    }
    
    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "撤回确认"),
                showBottomDivider: true,
                onDismiss: { viewModel.cancelUndoSheet() }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    // Warning Banner
                    OnyxGroupedCard(padding: 14, borderColor: OnyxTheme.warning.opacity(0.32), borderWidth: 0.85, fillColor: OnyxTheme.warning.opacity(0.07)) {
                        HStack(alignment: .top, spacing: 11) {
                            Image(systemName: "arrow.uturn.backward.circle")
                                .font(OnyxFont.sans(20, weight: .medium))
                                .foregroundColor(OnyxTheme.warning)
                            VStack(alignment: .leading, spacing: 4) {
                                Text("确定要撤回到该消息吗？")
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Text("撤回将删除此消息及后续的所有对话历史与代码修改。该句话将被放回输入框，方便您重新编辑。")
                                    .font(OnyxFont.sans(OnyxFont.sm))
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }

                    // Undone message preview
                    if let msg = viewModel.activeUndoMessage {
                        VStack(alignment: .leading, spacing: 0) {
                            OnyxSectionHeader(String(localized: "撤回的内容"))
                            OnyxGroupedCard(padding: 14) {
                                Text(msg.content.isEmpty ? String(localized: "（图片消息）") : msg.content)
                                    .font(OnyxFont.sans(OnyxFont.base))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }
                        }
                    }

                    // Code rollback preview
                    if viewModel.isLoadingRevertPreview {
                        OnyxGroupedCard(padding: 16) {
                            HStack(spacing: 10) {
                                ProgressView().controlSize(.small)
                                Text("正在计算代码变更差异...")
                                    .font(OnyxFont.sans(OnyxFont.compact))
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                            .frame(maxWidth: .infinity)
                        }
                    } else if let preview = viewModel.revertPreview {
                        if preview.hasCodeChanges {
                            VStack(alignment: .leading, spacing: 0) {
                                OnyxSectionHeader(String(localized: "代码回退变更 · \(preview.files.count) 个文件"))
                                OnyxGroupedCard {
                                    ForEach(Array(preview.files.enumerated()), id: \.element.id) { idx, file in
                                        fileChangeRow(file)
                                        if idx < preview.files.count - 1 {
                                            OnyxHairlineDivider(leadingInset: 44)
                                        }
                                    }
                                }
                            }
                        } else {
                            OnyxGroupedCard(padding: 14) {
                                HStack(spacing: 8) {
                                    Image(systemName: "checkmark.circle")
                                        .foregroundColor(OnyxTheme.success)
                                    Text("无工作区代码变更（仅回退会话与指令记录）")
                                        .font(OnyxFont.sans(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                            }
                        }
                    }

                    if let err = viewModel.undoErrorMessage, !err.isEmpty {
                        OnyxGroupedCard(padding: 12, borderColor: OnyxTheme.error.opacity(0.32), fillColor: OnyxTheme.error.opacity(0.07)) {
                            HStack(spacing: 8) {
                                Image(systemName: "exclamationmark.triangle")
                                    .foregroundColor(OnyxTheme.error)
                                Text(err)
                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                    .foregroundColor(OnyxTheme.error)
                            }
                        }
                    }
                }
                .padding(16)
            }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            OnyxBottomActionBar {
                HStack(spacing: 10) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        viewModel.cancelUndoSheet()
                    } label: {
                        Text("取消")
                    }
                    .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                    .disabled(viewModel.isReverting)

                    Button {
                        viewModel.confirmUndo()
                    } label: {
                        HStack(spacing: 6) {
                            if viewModel.isReverting {
                                ProgressView().tint(.white).controlSize(.small)
                            }
                            Text(viewModel.isReverting ? String(localized: "正在撤回...") : String(localized: "确认撤回"))
                        }
                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                        .foregroundColor(.white)
                        .frame(maxWidth: .infinity, minHeight: 46)
                        .background(
                            radii.fieldShape
                                .fill(OnyxTheme.error)
                        )
                    }
                    .buttonStyle(.plain)
                    .disabled(viewModel.isReverting)
                }
            }
        }
        .onyxSheetSurface()
        .sheet(item: $viewingDiffFile) { file in
            DiffViewerSheet(file: file)
        }
    }

    @ViewBuilder
    private func fileChangeRow(_ file: RevertPreviewFile) -> some View {
        Button {
            viewingDiffFile = file
        } label: {
            HStack(spacing: 10) {
                Image(systemName: "doc.text")
                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                    .foregroundColor(OnyxTheme.inkSecondary)
                    .frame(width: 22, alignment: .center)

                VStack(alignment: .leading, spacing: 2) {
                    Text(file.fileName)
                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                    HStack(spacing: 6) {
                        actionBadge(file.actionType)
                        if file.additions > 0 {
                            Text("+\(file.additions)")
                                .font(OnyxFont.mono(OnyxFont.xs, weight: .semibold))
                                .foregroundColor(OnyxTheme.success)
                        }
                        if file.deletions > 0 {
                            Text("-\(file.deletions)")
                                .font(OnyxFont.mono(OnyxFont.xs, weight: .semibold))
                                .foregroundColor(OnyxTheme.error)
                        }
                    }
                }

                Spacer()

                OnyxMonochromeBadge(String(localized: "查看 Diff"), tone: .outlined)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func actionBadge(_ action: String) -> some View {
        let (tone, text): (OnyxBadgeTone, String) = {
            switch action.uppercased() {
            case "CREATE":
                return (.semantic(OnyxTheme.success), String(localized: "新增"))
            case "DELETE":
                return (.semantic(OnyxTheme.error), String(localized: "删除"))
            default:
                return (.muted, String(localized: "修改"))
            }
        }()

        OnyxMonochromeBadge(text, tone: tone, isCapsule: false)
    }
}

// MARK: - Apple Native Material Capsule Button Style (Matching Image 4)

public struct NativeMaterialCapsuleButtonStyle: ButtonStyle {
    @Environment(\.onyxRadii) private var radii
    public var isDestructive: Bool
    
    public init(isDestructive: Bool = false) {
        self.isDestructive = isDestructive
    }
    
    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .background(
                ZStack {
                    radii.fieldShape
                        .fill(.regularMaterial)
                    if isDestructive {
                        radii.fieldShape
                            .fill(Color.red.opacity(configuration.isPressed ? 0.12 : 0.06))
                    }
                }
            )
            .overlay(
                radii.fieldShape
                    .stroke(
                        isDestructive ? Color.red.opacity(configuration.isPressed ? 0.35 : 0.22) : Color.primary.opacity(0.08),
                        lineWidth: 0.5
                    )
            )
            .shadow(
                color: isDestructive ? Color.red.opacity(configuration.isPressed ? 0.05 : 0.12) : Color.black.opacity(configuration.isPressed ? 0.02 : 0.07),
                radius: configuration.isPressed ? 3 : 8,
                x: 0,
                y: configuration.isPressed ? 1 : 2.5
            )
            .scaleEffect(configuration.isPressed ? 0.98 : 1.0)
            .opacity(configuration.isPressed ? 0.88 : 1.0)
            .animation(.easeOut(duration: 0.15), value: configuration.isPressed)
    }
}

