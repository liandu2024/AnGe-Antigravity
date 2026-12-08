import SwiftUI

extension LinkHealthState {
    var dotColor: Color {
        switch self {
        case .unknown: return Color.gray
        case .connected: return Color.green
        case .attention: return Color.orange
        case .disconnected: return Color.red
        }
    }

    var title: String {
        switch self {
        case .unknown: return String(localized: "连接中")
        case .connected: return String(localized: "已连接电脑")
        case .attention: return String(localized: "连接不稳或电脑端未就绪")
        case .disconnected: return String(localized: "未连接")
        }
    }
}

/// Small heartbeat dot for the home quota capsule / bar. Pulses on every gateway heartbeat.
struct LinkHealthDot: View {
    let monitor: ConversationEventsClient
    var compact: Bool = false
    @State private var pulse = false

    private func dotColor(for state: LinkHealthState) -> Color {
        guard compact else { return state.dotColor }
        switch state {
        case .unknown: return OnyxTheme.inkMuted.opacity(0.65)
        case .connected: return OnyxTheme.success
        case .attention: return OnyxTheme.warning
        case .disconnected: return OnyxTheme.error
        }
    }

    var body: some View {
        let outerSize: CGFloat = compact ? 10 : 14
        let innerSize: CGFloat = compact ? 6.5 : 7
        TimelineView(.periodic(from: .now, by: 1)) { context in
            let state = monitor.linkState(at: context.date)
            let color = dotColor(for: state)
            ZStack {
                Circle()
                    .fill(color.opacity(0.28))
                    .frame(width: outerSize, height: outerSize)
                    .scaleEffect(pulse && state == .connected ? 1.0 : 0.55)
                    .opacity(pulse && state == .connected ? 0.0 : 1.0)
                Circle()
                    .fill(color)
                    .frame(width: innerSize, height: innerSize)
            }
            .frame(width: outerSize, height: outerSize)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(state.accessibilityText)
        }
        .onChange(of: monitor.beatCount) { _, _ in
            pulse = false
            withAnimation(.easeOut(duration: 0.8)) { pulse = true }
        }
    }
}

/// Connection detail card shown at the top of the quota sheet.
struct LinkHealthDetailCard: View {
    @Environment(\.onyxRadii) private var radii
    let monitor: ConversationEventsClient

    private func ageText(_ date: Date?, now: Date) -> String {
        guard let date else { return "—" }
        let s = max(0, Int(now.timeIntervalSince(date)))
        return s < 2 ? String(localized: "刚刚") : String(localized: "\(s) 秒前")
    }

    private var desktopText: String {
        switch monitor.desktopState {
        case "ok": return String(localized: "已就绪")
        case "down": return String(localized: "未就绪（请确认电脑桌面客户端已打开）")
        default: return String(localized: "未知")
        }
    }

    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { context in
            let state = monitor.linkState(at: context.date)
            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 8) {
                    Circle().fill(state.dotColor).frame(width: 9, height: 9)
                    Text(state.title)
                        .font(.system(size: 14, weight: .semibold))
                    Spacer()
                    Button {
                        monitor.reconnect()
                    } label: {
                        Label("立即重连", systemImage: "arrow.clockwise")
                            .font(.system(size: 12, weight: .medium))
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }
                Text("最近心跳 \(ageText(monitor.lastBeatAt, now: context.date)) · 电脑端 \(desktopText)")
                    .font(.system(size: 12))
                    .foregroundColor(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .background(Color(uiColor: .secondarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: radii.cardRadius, style: .continuous))
        }
    }
}
