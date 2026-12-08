import SwiftUI

/// 语音连接失败后的提示气泡：给出三条自查建议，并允许一键让智能体排查。
public struct VoiceTroubleshootBubbleView: View {
    @Environment(\.onyxRadii) private var radii
    var maxAvailableHeight: CGFloat? = nil
    let onRetry: () -> Void
    let onTroubleshoot: () -> Void

    public init(
        maxAvailableHeight: CGFloat? = nil,
        onRetry: @escaping () -> Void,
        onTroubleshoot: @escaping () -> Void
    ) {
        self.maxAvailableHeight = maxAvailableHeight
        self.onRetry = onRetry
        self.onTroubleshoot = onTroubleshoot
    }

    @ViewBuilder
    private var stepsContent: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("请先在电脑上依次检查：")
                .font(.system(size: 14, weight: .medium))
                .foregroundColor(.secondary)

            VStack(alignment: .leading, spacing: 7) {
                HStack(alignment: .top, spacing: 8) {
                    Text("1.")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .bold))
                        .monospacedDigit()
                        .foregroundColor(.orange)
                    Text("**重新登录**：退出桌面客户端账号，完全关闭后重新打开并登录，授权页勾选全部权限")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .lineSpacing(2.5)
                }
                HStack(alignment: .top, spacing: 8) {
                    Text("2.")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .bold))
                        .monospacedDigit()
                        .foregroundColor(.orange)
                    Text("**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .lineSpacing(2.5)
                }
                HStack(alignment: .top, spacing: 8) {
                    Text("3.")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .bold))
                        .monospacedDigit()
                        .foregroundColor(.orange)
                    Text("**检查电脑麦克风**：系统麦克风权限已开启，默认录音设备正常且未被占用")
                        .font(OnyxFont.sans(OnyxFont.base))
                        .lineSpacing(2.5)
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
    }

    public var body: some View {
        let needsCompactScroll = (maxAvailableHeight ?? .infinity) < 440
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .foregroundColor(.orange)
                    .font(.system(size: 17, weight: .semibold))
                Text("当前无法连接语音")
                    .font(.system(size: 16, weight: .bold))
                    .lineLimit(2)
            }

            if needsCompactScroll {
                ViewThatFits(in: .vertical) {
                    stepsContent
                    ScrollView(.vertical, showsIndicators: true) {
                        stepsContent
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
            } else {
                stepsContent
            }

            Text("如果都不行，是否让智能体自动排查？")
                .font(.system(size: 14, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 2)

            HStack(spacing: 12) {
                Spacer()
                Button(action: onRetry) {
                    Text("我再试试")
                        .font(.system(size: 14, weight: .medium))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                        .background(radii.fieldShape.fill(Color.secondary.opacity(0.15)))
                }
                .buttonStyle(.plain)

                Button(action: onTroubleshoot) {
                    Text("一键排查")
                        .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .foregroundColor(OnyxTheme.actionFg)
                        .padding(.horizontal, 18)
                        .padding(.vertical, 8)
                        .background(radii.fieldShape.fill(OnyxTheme.actionBg))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(16)
        .frame(maxHeight: maxAvailableHeight)
        .background(
            RoundedRectangle(cornerRadius: radii.panelRadius, style: .continuous)
                .fill(.ultraThinMaterial)
                .overlay(
                    RoundedRectangle(cornerRadius: radii.panelRadius, style: .continuous)
                        .stroke(Color.orange.opacity(0.4), lineWidth: 1)
                )
                .shadow(color: Color.black.opacity(0.08), radius: 8, x: 0, y: 3)
        )
        .padding(.horizontal, 12)
        .padding(.bottom, 6)
    }
}
