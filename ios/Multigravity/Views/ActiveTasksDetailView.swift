import SwiftUI

/// 聊天顶栏极简状态胶囊（对齐 Antigravity 网页版）：
/// 聊天底部彻底不占位，有运行中任务或子代理时仅在顶栏显示轻量微胶囊，点击推入「运行中任务」下一页。
public struct ActiveTasksHeaderPillView: View {
    @Environment(\.onyxRadii) private var radii
    public let taskCount: Int
    public let subagentCount: Int
    public let compact: Bool
    public let onTap: () -> Void

    public init(
        taskCount: Int,
        subagentCount: Int,
        compact: Bool = false,
        onTap: @escaping () -> Void
    ) {
        self.taskCount = taskCount
        self.subagentCount = subagentCount
        self.compact = compact
        self.onTap = onTap
    }

    private var totalCount: Int { taskCount + subagentCount }

    private var labelText: String {
        if compact && taskCount > 0 && subagentCount > 0 {
            return String(localized: "\(totalCount) 运行中")
        }
        if taskCount > 0 && subagentCount > 0 {
            return String(localized: "\(taskCount) 任务 · \(subagentCount) 子代理")
        }
        if taskCount > 0 {
            return String(localized: "\(taskCount) 任务")
        }
        return String(localized: "\(subagentCount) 子代理")
    }

    public var body: some View {
        if totalCount > 0 {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onTap()
            } label: {
                HStack(spacing: 5) {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(OnyxTheme.primary)
                        .scaleEffect(0.78)
                        .frame(width: 11, height: 11)

                    Text(labelText)
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .lineLimit(1)

                    Image(systemName: "chevron.right")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted)
                }
                .fixedSize(horizontal: true, vertical: false)
                .padding(.leading, 8)
                .padding(.trailing, 6)
                .frame(height: 26)
                .background(OnyxTheme.surface)
                .clipShape(radii.fieldShape)
                .overlay(radii.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.75))
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "查看运行中的任务与子代理"))
        }
    }
}

/// 当前会话「运行中任务与子代理」详情下一页（NavigationStack 推入页）。
/// 完整保留任务命令查看/复制、转后台、交互终端、终止，以及子代理点击进入与关停能力。
public struct ActiveTasksDetailView: View {
    public let viewModel: ChatViewModel
    public let onOpenGlobalTasks: () -> Void
    @Environment(\.onyxRadii) private var radii

    public init(
        viewModel: ChatViewModel,
        onOpenGlobalTasks: @escaping () -> Void
    ) {
        self.viewModel = viewModel
        self.onOpenGlobalTasks = onOpenGlobalTasks
    }

    private var runningSubagents: [SubagentItem] {
        guard !viewModel.isSubagentSession else { return [] }
        return viewModel.subagents.filter { $0.isRunning }
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                if let err = viewModel.errorMessage, !err.isEmpty {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 13))
                            .foregroundColor(OnyxTheme.error)
                            .padding(.top, 1)
                        Text(err)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.ink)
                            .fixedSize(horizontal: false, vertical: true)
                        Spacer(minLength: 4)
                        Button {
                            viewModel.errorMessage = nil
                        } label: {
                            Image(systemName: "xmark")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .frame(width: 24, height: 24)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "关闭提示"))
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 9)
                    .background(OnyxTheme.error.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: radii.fieldRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: radii.fieldRadius, style: .continuous)
                            .stroke(OnyxTheme.error.opacity(0.25), lineWidth: 0.8)
                    )
                }

                if viewModel.runningTasks.isEmpty && runningSubagents.isEmpty {
                    OnyxGroupedCard(padding: 24) {
                        VStack(spacing: 12) {
                            Image(systemName: "checkmark.circle")
                                .font(OnyxFont.sans(28, weight: .light))
                                .foregroundColor(OnyxTheme.inkMuted)

                            Text(String(localized: "当前会话暂无运行中的任务或子代理"))
                                .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .multilineTextAlignment(.center)

                            Text(String(localized: "任务执行完毕后会自动收敛，保持对话界面清爽"))
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .regular))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .multilineTextAlignment(.center)

                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onOpenGlobalTasks()
                            } label: {
                                Text(String(localized: "查看终端与全局后台任务"))
                            }
                            .buttonStyle(OnyxPrimaryButtonStyle(compact: true, fullWidth: false))
                            .padding(.top, 4)
                        }
                        .frame(maxWidth: .infinity)
                    }
                    .padding(.top, 12)
                } else {
                    if !viewModel.runningTasks.isEmpty {
                        RunningTasksCardView(
                            cascadeId: viewModel.cascadeId,
                            items: viewModel.runningTasks,
                            initiallyExpanded: true,
                            stoppingTaskKeys: viewModel.stoppingTaskKeys,
                            backgroundingStepIndices: viewModel.backgroundingTaskStepIndices,
                            onStop: { task in
                                let key = ChatViewModel.taskOperationKey(for: task)
                                guard !viewModel.stoppingTaskKeys.contains(key) else { return }
                                Task {
                                    await viewModel.stopTask(task)
                                }
                            },
                            onSendToBackground: { task in
                                guard !viewModel.backgroundingTaskStepIndices.contains(task.stepIndex) else { return }
                                Task {
                                    await viewModel.sendTaskToBackground(stepIndices: [task.stepIndex])
                                }
                            }
                        )
                    }

                    if !runningSubagents.isEmpty {
                        SubagentsCardView(
                            items: runningSubagents,
                            canStop: GatewayCompatStore.shared.isAvailable(GatewayFeature.subagents),
                            onStop: { item in
                                Task {
                                    await viewModel.stopSubagent(item)
                                }
                            }
                        )
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .navigationTitle(String(localized: "运行中任务"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onOpenGlobalTasks()
                } label: {
                    Text(String(localized: "终端与全局"))
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                        .foregroundColor(OnyxTheme.primary)
                }
            }
        }
    }
}
