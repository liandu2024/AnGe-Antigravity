import SwiftUI

/// 聊天顶部工具栏的微型轮次导轨胶囊（点击唤起大纲抽屉）
public struct TurnNavigatorPill: View {
    @Environment(\.onyxRadii) private var radii
    public let currentTurnIndex: Int
    public let totalTurns: Int
    public let isActive: Bool
    public let action: () -> Void
    
    public init(
        currentTurnIndex: Int,
        totalTurns: Int,
        isActive: Bool = false,
        action: @escaping () -> Void
    ) {
        self.currentTurnIndex = currentTurnIndex
        self.totalTurns = totalTurns
        self.isActive = isActive
        self.action = action
    }
    
    public var body: some View {
        Button(action: {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        }) {
            HStack(spacing: 4) {
                Image(systemName: "list.bullet.indent")
                    .font(.system(size: 11, weight: .semibold))
                
                Text("第 \(currentTurnIndex)/\(totalTurns) 轮")
                    .font(.system(size: 12, weight: .semibold))
                
                Image(systemName: "chevron.down")
                    .font(.system(size: 9, weight: .bold))
                    .foregroundColor(.secondary)
            }
            .foregroundColor(OnyxTheme.inkPrimary)
            .padding(.horizontal, 9)
            .padding(.vertical, 4.5)
            .background(OnyxTheme.surface)
            .clipShape(radii.fieldShape)
            .overlay(
                radii.fieldShape
                    .stroke(OnyxTheme.outlineBorder, lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel("当前第 \(currentTurnIndex) 轮，共 \(totalTurns) 轮，点击展开对话大纲")
    }
}
