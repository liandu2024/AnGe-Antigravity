import Combine
import Foundation
import SwiftUI
import UIKit

/// AnGe-Gravity — 1:1 Google Antigravity 2.37.0 Onyx Inset Color & Surface Tokens
public enum OnyxTheme {
    private static func dynamic(light: UIColor, dark: UIColor) -> Color {
        Color(uiColor: UIColor { traits in
            traits.userInterfaceStyle == .dark ? dark : light
        })
    }

    private static func hex(_ value: UInt32, alpha: CGFloat = 1.0) -> UIColor {
        let r = CGFloat((value >> 16) & 0xFF) / 255.0
        let g = CGFloat((value >> 8) & 0xFF) / 255.0
        let b = CGFloat(value & 0xFF) / 255.0
        return UIColor(red: r, green: g, blue: b, alpha: alpha)
    }

    /// Outer shell & sidebar canvas (#FAFAFA / #0F1117)
    public static let shell = dynamic(light: hex(0xFAFAFA), dark: hex(0x0F1117))
    /// Dual-layer composer outer frame well (#F9F9F9 / #161A23)
    public static let frame = dynamic(light: hex(0xF9F9F9), dark: hex(0x161A23))
    /// Pure-white Inset workspace sheet & inner cards (#FFFFFF / #141720)
    public static let surface = dynamic(light: hex(0xFFFFFF), dark: hex(0x141720))
    /// Floating anchored popover cards (#FFFFFF / #181C26)
    public static let elevated = dynamic(light: hex(0xFFFFFF), dark: hex(0x181C26))

    /// Subtle hover/recessed fill
    public static let muted = dynamic(
        light: hex(0x0A0A0C, alpha: 0.045),
        dark: hex(0xFFFFFF, alpha: 0.06)
    )
    /// Selected sidebar row / active menu item fill
    public static let selectedRow = dynamic(
        light: hex(0x0A0A0C, alpha: 0.068),
        dark: hex(0xFFFFFF, alpha: 0.095)
    )
    /// Hairline interior border
    public static let border = dynamic(
        light: hex(0x0A0A0C, alpha: 0.075),
        dark: hex(0xFFFFFF, alpha: 0.09)
    )
    /// Inset sheet & floating card outline
    public static let cardEdge = dynamic(
        light: hex(0x0A0A0C, alpha: 0.115),
        dark: hex(0xFFFFFF, alpha: 0.135)
    )

    /// Primary ink (#0A0A0C / #F4F4F5)
    public static let ink = dynamic(light: hex(0x0A0A0C), dark: hex(0xF4F4F5))
    /// Semantic alias for primary monochrome ink
    public static let inkPrimary = ink
    /// Secondary ink (#3F3F46 / #D4D4D8)
    public static let inkSecondary = dynamic(light: hex(0x3F3F46), dark: hex(0xD4D4D8))
    /// Muted metadata ink (#71717A / #9393A0)
    public static let inkMuted = dynamic(light: hex(0x71717A), dark: hex(0x9393A0))
    /// Tertiary placeholder & disclosure chevron ink (#A1A1AA / #6B7280)
    public static let inkTertiary = dynamic(light: hex(0xA1A1AA), dark: hex(0x6B7280))
    /// Subtle hairline divider inside grouped cards
    public static let hairline = dynamic(
        light: hex(0x0A0A0C, alpha: 0.065),
        dark: hex(0xFFFFFF, alpha: 0.08)
    )
    /// Crisp outline border for secondary buttons and badges
    public static let outlineBorder = dynamic(
        light: hex(0x0A0A0C, alpha: 0.13),
        dark: hex(0xFFFFFF, alpha: 0.15)
    )

    /// Signature solid monochrome action circle (#0A0A0C in light, #F4F4F5 in dark)
    public static let actionBg = dynamic(light: hex(0x0A0A0C), dark: hex(0xF4F4F5))
    public static let actionFg = dynamic(light: hex(0xFFFFFF), dark: hex(0x0A0A0C))
    /// Idle fill for the circular voice mode button (#435155 light / #475558 dark)
    public static let voiceIdleBg = dynamic(light: hex(0x435155), dark: hex(0x475558))

    /// Calibrated Antigravity functional blue (links, file chips, focus only)
    public static let primary = dynamic(light: hex(0x2F75C3), dark: hex(0x60A5FA))
    /// Active running task indicator blue (#2563EB light / #60A5FA dark)
    public static let runningBlue = dynamic(light: hex(0x2563EB), dark: hex(0x60A5FA))
    public static let link = dynamic(light: hex(0x1D588E), dark: hex(0x93C5FD))
    public static let badgeBg = dynamic(
        light: hex(0x0A0A0C, alpha: 0.055),
        dark: hex(0xFFFFFF, alpha: 0.085)
    )

    public static let success = dynamic(light: hex(0x58983F), dark: hex(0x4ADE80))
    public static let warning = dynamic(light: hex(0xAC830B), dark: hex(0xFBBF24))
    public static let error = dynamic(light: hex(0xF05151), dark: hex(0xF87171))
}

/// AnGe-Gravity — Unified 8-Step Integer Typography Scale (Google Antigravity 2.37.0 Parity)
/// Strictly uses system sans-serif (`.default`) and monospace (`.monospaced`); zero `.rounded`, zero `.serif` in UI.
public enum OnyxFont {
    // MARK: - 8-Step Integer Type Scale (pt)

    /// 11pt — 微型角标、状态胶囊、计数徽章
    public static let xs: CGFloat = 11
    /// 12pt — 时间戳、次级元数据、分组小标题、代码块
    public static let sm: CGFloat = 12
    /// 13pt — 列表/会话行标题、标签页、上下文选择条、操作菜单项、行内代码、工具摘要
    public static let compact: CGFloat = 13
    /// 14pt — 界面基础正文、聊天流常规正文、输入框、顶栏标题、按钮主文案
    public static let base: CGFloat = 14
    /// 15pt — 移动端阅读流正文、次级标题、Markdown H4
    public static let md: CGFloat = 15
    /// 16pt — Sheet/页面主标题、Markdown H3
    public static let lg: CGFloat = 16
    /// 18pt — 品牌词标 AnGe-Gravity、Markdown H2
    public static let xl: CGFloat = 18
    /// 20pt — 欢迎页大标题、Markdown H1
    public static let xxl: CGFloat = 20

    // MARK: - 4 Standard Weights

    public static let regular: Font.Weight = .regular
    public static let medium: Font.Weight = .medium
    public static let semibold: Font.Weight = .semibold
    public static let bold: Font.Weight = .bold

    // MARK: - Font Builders (Strictly .default Sans-Serif & .monospaced)

    public static func sans(_ size: CGFloat, weight: Font.Weight = .regular) -> Font {
        .system(size: size, weight: weight, design: .default)
    }

    public static func mono(_ size: CGFloat, weight: Font.Weight = .regular) -> Font {
        .system(size: size, weight: weight, design: .monospaced)
    }
}

// MARK: - AnGe-Gravity UI Preferences & Open-Box 3-Tier Corner Radius

public struct UIPrefsResponse: Codable, Equatable, Sendable {
    public let version: Int?
    public let completedTaskDismissMinutes: Int?
    public let globalCornerRadius: Int?
    public let updatedAt: Int64?

    public init(
        version: Int? = 1,
        completedTaskDismissMinutes: Int? = nil,
        globalCornerRadius: Int? = nil,
        updatedAt: Int64? = nil
    ) {
        self.version = version
        self.completedTaskDismissMinutes = completedTaskDismissMinutes
        self.globalCornerRadius = globalCornerRadius
        self.updatedAt = updatedAt
    }
}

public struct UIPrefsUpdateRequest: Encodable, Sendable {
    public let completedTaskDismissMinutes: Int?
    public let globalCornerRadius: Int?

    public init(completedTaskDismissMinutes: Int? = nil, globalCornerRadius: Int? = nil) {
        self.completedTaskDismissMinutes = completedTaskDismissMinutes
        self.globalCornerRadius = globalCornerRadius
    }

    enum CodingKeys: String, CodingKey {
        case completedTaskDismissMinutes
        case globalCornerRadius
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        if let dismiss = completedTaskDismissMinutes {
            try container.encode(dismiss, forKey: .completedTaskDismissMinutes)
        }
        if let radius = globalCornerRadius {
            try container.encode(radius, forKey: .globalCornerRadius)
        }
    }
}

/// Value-type snapshot of Open-Box 3-tier global corner radii (+ micro tier) for SwiftUI Environment injection.
public struct OnyxCornerRadii: Equatable, Sendable {
    public let base: Int

    public init(base: Int = OnyxUIPrefs.defaultGlobalCornerRadius) {
        self.base = OnyxUIPrefs.clampCornerRadius(base)
    }

    public var fieldRadius: CGFloat {
        base == 0 ? 0 : CGFloat(base)
    }

    /// 同心内圆角（`max(0, field - 2)`），供分段控制条滑块等嵌套控件使用
    public var innerFieldRadius: CGFloat {
        base == 0 ? 0 : max(0, fieldRadius - 2)
    }

    public var cardRadius: CGFloat {
        base == 0 ? 0 : CGFloat(base + 1)
    }

    public var panelRadius: CGFloat {
        base == 0 ? 0 : CGFloat(base + 3)
    }

    public var microRadius: CGFloat {
        base == 0 ? 0 : CGFloat(min(8, max(4, Int((Double(base) * 0.45).rounded()))))
    }

    public var fieldShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: fieldRadius, style: .continuous)
    }

    public var innerFieldShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: innerFieldRadius, style: .continuous)
    }

    public var cardShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: cardRadius, style: .continuous)
    }

    public var panelShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: panelRadius, style: .continuous)
    }

    public var microShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: microRadius, style: .continuous)
    }
}

private struct OnyxCornerRadiiEnvironmentKey: EnvironmentKey {
    static let defaultValue = OnyxCornerRadii()
}

public extension EnvironmentValues {
    var onyxRadii: OnyxCornerRadii {
        get { self[OnyxCornerRadiiEnvironmentKey.self] }
        set { self[OnyxCornerRadiiEnvironmentKey.self] = newValue }
    }
}

/// Cross-device synced AnGe-Gravity UI preferences (persisted in UserDefaults and synced via `/gateway/ui-prefs` + `/gateway/events`).
@MainActor
public final class OnyxUIPrefs: ObservableObject {
    public static let shared = OnyxUIPrefs()

    nonisolated public static let defaultCompletedTaskDismissMinutes: Int = 30
    nonisolated public static let minCompletedTaskDismissMinutes: Int = -1
    nonisolated public static let maxCompletedTaskDismissMinutes: Int = 1440

    nonisolated public static let defaultGlobalCornerRadius: Int = 18
    nonisolated public static let minGlobalCornerRadius: Int = 0
    nonisolated public static let maxGlobalCornerRadius: Int = 32

    nonisolated public static let dismissPresetOptions: [Int] = [0, 5, 15, 30, 60, 120, 1440, -1]
    nonisolated public static let cornerRadiusPresets: [Int] = [12, 18, 24]

    private enum Keys {
        static let completedTaskDismissMinutes = "ange.ui_prefs.completed_task_dismiss_minutes"
        static let globalCornerRadius = "ange.ui_prefs.global_corner_radius"
        static let updatedAt = "ange.ui_prefs.updated_at"
    }

    @Published public private(set) var completedTaskDismissMinutes: Int
    @Published public private(set) var globalCornerRadius: Int
    @Published public private(set) var updatedAt: Int64

    private let defaults: UserDefaults
    private var localMutationGeneration: UInt64 = 0
    private var pendingPushTask: Task<Void, Never>? = nil
    private var inFlightSyncTask: Task<Void, Never>? = nil
    private var pendingRemoteTimestamp: Int64 = 0
    private var pendingDismissPush: Int? = nil
    private var pendingRadiusPush: Int? = nil

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        if defaults.object(forKey: Keys.completedTaskDismissMinutes) != nil {
            self.completedTaskDismissMinutes = Self.clampDismissMinutes(
                defaults.integer(forKey: Keys.completedTaskDismissMinutes)
            )
        } else {
            self.completedTaskDismissMinutes = Self.defaultCompletedTaskDismissMinutes
        }
        if defaults.object(forKey: Keys.globalCornerRadius) != nil {
            self.globalCornerRadius = Self.clampCornerRadius(
                defaults.integer(forKey: Keys.globalCornerRadius)
            )
        } else {
            self.globalCornerRadius = Self.defaultGlobalCornerRadius
        }
        if let storedUpdatedAt = defaults.object(forKey: Keys.updatedAt) as? NSNumber {
            self.updatedAt = max(0, storedUpdatedAt.int64Value)
        } else {
            self.updatedAt = 0
        }
        QuotaWidgetConstants.writeGlobalCornerRadius(self.globalCornerRadius)
    }

    nonisolated public static func clampDismissMinutes(_ value: Int) -> Int {
        if value < 0 { return minCompletedTaskDismissMinutes }
        return min(maxCompletedTaskDismissMinutes, value)
    }

    nonisolated public static func clampCornerRadius(_ value: Int) -> Int {
        min(maxGlobalCornerRadius, max(minGlobalCornerRadius, value))
    }

    // MARK: - Open-Box 3-Tier Derived Radii

    public var fieldRadius: CGFloat {
        globalCornerRadius == 0 ? 0 : CGFloat(globalCornerRadius)
    }

    public var innerFieldRadius: CGFloat {
        globalCornerRadius == 0 ? 0 : max(0, fieldRadius - 2)
    }

    public var cardRadius: CGFloat {
        globalCornerRadius == 0 ? 0 : CGFloat(globalCornerRadius + 1)
    }

    public var panelRadius: CGFloat {
        globalCornerRadius == 0 ? 0 : CGFloat(globalCornerRadius + 3)
    }

    public var microRadius: CGFloat {
        globalCornerRadius == 0 ? 0 : CGFloat(min(8, max(4, Int((Double(globalCornerRadius) * 0.45).rounded()))))
    }

    public var radii: OnyxCornerRadii {
        OnyxCornerRadii(base: globalCornerRadius)
    }

    public var fieldShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: fieldRadius, style: .continuous)
    }

    public var innerFieldShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: innerFieldRadius, style: .continuous)
    }

    public var cardShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: cardRadius, style: .continuous)
    }

    public var panelShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: panelRadius, style: .continuous)
    }

    public var microShape: RoundedRectangle {
        RoundedRectangle(cornerRadius: microRadius, style: .continuous)
    }

    // MARK: - Local Mutation & Async Gateway Sync

    public func setCompletedTaskDismissMinutes(_ minutes: Int) {
        let clamped = Self.clampDismissMinutes(minutes)
        if completedTaskDismissMinutes != clamped {
            completedTaskDismissMinutes = clamped
            defaults.set(clamped, forKey: Keys.completedTaskDismissMinutes)
        }
        localMutationGeneration &+= 1
        pendingDismissPush = clamped
        schedulePush(debounceMs: 0)
    }

    public func setGlobalCornerRadius(_ radius: Int, debounce: Bool = false) {
        let clamped = Self.clampCornerRadius(radius)
        if globalCornerRadius != clamped {
            globalCornerRadius = clamped
            defaults.set(clamped, forKey: Keys.globalCornerRadius)
            QuotaWidgetConstants.writeGlobalCornerRadius(clamped)
        }
        localMutationGeneration &+= 1
        pendingRadiusPush = clamped
        schedulePush(debounceMs: debounce ? 160 : 0)
    }

    public func stepGlobalCornerRadius(by delta: Int) {
        setGlobalCornerRadius(globalCornerRadius + delta, debounce: true)
    }

    public func resetGlobalCornerRadius() {
        setGlobalCornerRadius(Self.defaultGlobalCornerRadius, debounce: false)
    }

    public func resetAllToDefaults() {
        completedTaskDismissMinutes = Self.defaultCompletedTaskDismissMinutes
        globalCornerRadius = Self.defaultGlobalCornerRadius
        defaults.set(completedTaskDismissMinutes, forKey: Keys.completedTaskDismissMinutes)
        defaults.set(globalCornerRadius, forKey: Keys.globalCornerRadius)
        QuotaWidgetConstants.writeGlobalCornerRadius(globalCornerRadius)
        localMutationGeneration &+= 1
        pendingDismissPush = nil
        pendingRadiusPush = nil
        pendingPushTask?.cancel()
        pendingPushTask = nil

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode,
              let baseURL = settings.gatewayURL ?? settings.serverURL else {
            return
        }
        let gen = localMutationGeneration
        let epoch = GatewayRuntimeState.shared.epoch
        pendingPushTask = Task { [weak self] in
            guard let self else { return }
            if let resp = try? await APIClient.shared.resetUIPrefs(baseURL: baseURL) {
                guard GatewayRuntimeState.shared.epoch == epoch,
                      self.localMutationGeneration == gen else { return }
                self.applyRemoteResponse(resp, force: true)
            }
        }
    }

    /// Triggered by `/gateway/events` `hello` / `changed` / `beat` frames carrying `uiPrefsUpdatedAt`.
    public func handleEventTimestamp(_ remoteUpdatedAt: Int64?) {
        guard let remoteUpdatedAt, remoteUpdatedAt > 0 else { return }
        guard remoteUpdatedAt > updatedAt else { return }
        guard remoteUpdatedAt > pendingRemoteTimestamp || inFlightSyncTask == nil else { return }
        pendingRemoteTimestamp = remoteUpdatedAt
        inFlightSyncTask?.cancel()
        inFlightSyncTask = Task { [weak self] in
            guard let self else { return }
            await self.syncFromGateway(force: false)
            self.inFlightSyncTask = nil
        }
    }

    public func resetForGatewaySwitch() {
        pendingPushTask?.cancel()
        pendingPushTask = nil
        inFlightSyncTask?.cancel()
        inFlightSyncTask = nil
        pendingDismissPush = nil
        pendingRadiusPush = nil
        pendingRemoteTimestamp = 0
        updatedAt = 0
        defaults.set(Int64(0), forKey: Keys.updatedAt)
    }

    public func syncFromGateway(baseURL: URL? = nil, force: Bool = false) async {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        guard let url = baseURL ?? settings.gatewayURL ?? settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let startGen = localMutationGeneration
        do {
            let remote = try await APIClient.shared.fetchUIPrefs(baseURL: url)
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == startEpoch,
                  self.localMutationGeneration == startGen else { return }
            applyRemoteResponse(remote, force: force)
        } catch {
            // Silently ignore network errors or older gateways that do not yet expose /gateway/ui-prefs.
        }
    }

    private func schedulePush(debounceMs: UInt64) {
        pendingPushTask?.cancel()
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else {
            pendingDismissPush = nil
            pendingRadiusPush = nil
            return
        }
        let gen = localMutationGeneration
        let epoch = GatewayRuntimeState.shared.epoch
        pendingPushTask = Task { [weak self] in
            if debounceMs > 0 {
                try? await Task.sleep(nanoseconds: debounceMs * 1_000_000)
            }
            guard !Task.isCancelled, let self else { return }
            guard GatewayRuntimeState.shared.epoch == epoch else { return }
            guard let url = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else { return }
            let dismissToSend = self.pendingDismissPush
            let radiusToSend = self.pendingRadiusPush
            guard dismissToSend != nil || radiusToSend != nil else { return }
            self.pendingDismissPush = nil
            self.pendingRadiusPush = nil
            do {
                let resp = try await APIClient.shared.updateUIPrefs(
                    completedTaskDismissMinutes: dismissToSend,
                    globalCornerRadius: radiusToSend,
                    baseURL: url
                )
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == epoch else { return }
                if let remoteTs = resp.updatedAt, remoteTs > self.updatedAt {
                    self.updatedAt = remoteTs
                    self.defaults.set(remoteTs, forKey: Keys.updatedAt)
                }
                if self.localMutationGeneration == gen {
                    self.applyRemoteResponse(resp, force: true)
                }
            } catch {
                // Keep optimistic local values; will sync on next modification or reconnect.
            }
        }
    }

    private func applyRemoteResponse(_ remote: UIPrefsResponse, force: Bool) {
        let remoteUpdatedAt = remote.updatedAt ?? 0
        if !force {
            guard remoteUpdatedAt > updatedAt else { return }
        } else if remoteUpdatedAt == 0 && updatedAt > 0 {
            return
        }

        if let dismiss = remote.completedTaskDismissMinutes {
            let clamped = Self.clampDismissMinutes(dismiss)
            if completedTaskDismissMinutes != clamped {
                completedTaskDismissMinutes = clamped
            }
            defaults.set(clamped, forKey: Keys.completedTaskDismissMinutes)
        }
        if let radius = remote.globalCornerRadius {
            let clamped = Self.clampCornerRadius(radius)
            if globalCornerRadius != clamped {
                globalCornerRadius = clamped
            }
            defaults.set(clamped, forKey: Keys.globalCornerRadius)
            QuotaWidgetConstants.writeGlobalCornerRadius(clamped)
        }
        if remoteUpdatedAt > 0 {
            updatedAt = remoteUpdatedAt
            defaults.set(remoteUpdatedAt, forKey: Keys.updatedAt)
        }
    }
}

/// 在 iOS 26+ 禁用滚动视图边缘 Liquid Glass 羽化模糊，保证顶部/底部实底清晰无虚化。
public struct DisableScrollEdgeEffectIfAvailable: ViewModifier {
    private let edges: Edge.Set

    public init(edges: Edge.Set = .all) {
        self.edges = edges
    }

    public func body(content: Content) -> some View {
        #if compiler(>=6.2)
        if #available(iOS 26.0, *) {
            content.scrollEdgeEffectHidden(true, for: edges)
        } else {
            content
        }
        #else
        content
        #endif
    }
}

/// 原生 Antigravity 2x2 四点顺时针脉冲运行态指示器（1.4s 周期，相位 0 / -1.05 / -0.35 / -0.7s）
public struct OnyxRunningDotsView: View {
    public var size: CGFloat = 14
    public var color: Color = OnyxTheme.inkMuted

    public init(size: CGFloat = 14, color: Color = OnyxTheme.inkMuted) {
        self.size = size
        self.color = color
    }

    private static let phaseOffsets: [Double] = [0.0, 0.75, 0.25, 0.5]

    private func dotOpacity(at t: Double, offset: Double) -> Double {
        let cycle = (t / 1.4 + offset).truncatingRemainder(dividingBy: 1.0)
        if cycle < 0.3 {
            let p = cycle / 0.3
            let eased = 0.5 - 0.5 * cos(p * .pi)
            return 0.2 + 0.8 * eased
        } else {
            let p = (cycle - 0.3) / 0.7
            let eased = 0.5 - 0.5 * cos(p * .pi)
            return 1.0 - 0.8 * eased
        }
    }

    public var body: some View {
        let dotSize = max(3, round(size / 4))
        let spacing = max(2, round(size / 8))
        TimelineView(.animation(minimumInterval: 1.0 / 30.0)) { context in
            let t = context.date.timeIntervalSinceReferenceDate
            VStack(spacing: spacing) {
                HStack(spacing: spacing) {
                    Circle().fill(color).frame(width: dotSize, height: dotSize).opacity(dotOpacity(at: t, offset: Self.phaseOffsets[0]))
                    Circle().fill(color).frame(width: dotSize, height: dotSize).opacity(dotOpacity(at: t, offset: Self.phaseOffsets[1]))
                }
                HStack(spacing: spacing) {
                    Circle().fill(color).frame(width: dotSize, height: dotSize).opacity(dotOpacity(at: t, offset: Self.phaseOffsets[2]))
                    Circle().fill(color).frame(width: dotSize, height: dotSize).opacity(dotOpacity(at: t, offset: Self.phaseOffsets[3]))
                }
            }
            .frame(width: size, height: size)
        }
        .accessibilityHidden(true)
    }
}

/// 双层进行中动态小蓝点（中心实心 6pt #2563EB / 深色 #60A5FA + 外圈 1.8s easeOut 缩放淡出涟漪脉冲）
public struct OnyxRunningBlueDotView: View {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    public var dotSize: CGFloat

    public init(dotSize: CGFloat = 6) {
        self.dotSize = dotSize
    }

    public var body: some View {
        ZStack {
            if reduceMotion {
                Circle()
                    .fill(OnyxTheme.runningBlue.opacity(0.24))
                    .frame(width: dotSize + 4, height: dotSize + 4)
            } else {
                TimelineView(.animation(minimumInterval: 1.0 / 30.0)) { context in
                    let t = context.date.timeIntervalSinceReferenceDate
                    let raw = (t / 1.8).truncatingRemainder(dividingBy: 1.0)
                    let progress = raw < 0 ? raw + 1.0 : raw
                    let eased = 1.0 - pow(1.0 - progress, 3.0)
                    Circle()
                        .fill(OnyxTheme.runningBlue.opacity(0.55 * (1.0 - eased)))
                        .frame(width: dotSize, height: dotSize)
                        .scaleEffect(1.0 + 1.45 * eased)
                }
            }
            Circle()
                .fill(OnyxTheme.runningBlue)
                .frame(width: dotSize, height: dotSize)
        }
        .frame(width: max(8, dotSize + 2), height: max(8, dotSize + 2))
        .accessibilityHidden(true)
    }
}

/// 项目分组文件夹图标（无进行中任务为原生中性灰；有进行中任务为蓝色 #2563EB / 深色 #60A5FA + 2.0s easeInOut 呼吸脉冲与轻蓝光晕）
public struct OnyxProjectFolderIconView: View {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    public let isRunning: Bool
    public var systemName: String
    public var size: CGFloat

    public init(isRunning: Bool, systemName: String = "folder", size: CGFloat = 14) {
        self.isRunning = isRunning
        self.systemName = systemName
        self.size = size
    }

    public var body: some View {
        if !isRunning {
            Image(systemName: systemName)
                .font(OnyxFont.sans(size, weight: .regular))
                .foregroundColor(OnyxTheme.inkMuted)
        } else if reduceMotion {
            Image(systemName: systemName)
                .font(OnyxFont.sans(size, weight: .medium))
                .foregroundColor(OnyxTheme.runningBlue)
                .shadow(color: OnyxTheme.runningBlue.opacity(0.28), radius: 3, x: 0, y: 0)
        } else {
            TimelineView(.animation(minimumInterval: 1.0 / 30.0)) { context in
                let t = context.date.timeIntervalSinceReferenceDate
                let raw = (t / 2.0).truncatingRemainder(dividingBy: 1.0)
                let phase = raw < 0 ? raw + 1.0 : raw
                let wave = 0.5 - 0.5 * cos(phase * 2.0 * .pi)
                Image(systemName: systemName)
                    .font(OnyxFont.sans(size, weight: .medium))
                    .foregroundColor(OnyxTheme.runningBlue)
                    .opacity(0.72 + 0.28 * wave)
                    .scaleEffect(1.0 + 0.08 * wave)
                    .shadow(color: OnyxTheme.runningBlue.opacity(0.16 + 0.30 * wave), radius: 2 + 3 * wave, x: 0, y: 0)
            }
        }
    }
}

// MARK: - Unified Onyx Form & Selection Controls

public struct OnyxSegmentOption<Selection: Hashable>: Identifiable {
    public let value: Selection
    public let title: String
    public let badge: String?
    public var id: Selection { value }

    public init(_ value: Selection, title: String, badge: String? = nil) {
        self.value = value
        self.title = title
        self.badge = badge
    }
}

/// 统一 Onyx 风格分段控件（严格接入全局 OnyxCornerRadii，无默认系统灰蓝控件感）
public struct OnyxSegmentedControl<Selection: Hashable>: View {
    @Environment(\.onyxRadii) private var radii
    @Environment(\.colorScheme) private var colorScheme
    @Binding public var selection: Selection
    public let options: [OnyxSegmentOption<Selection>]
    public var height: CGFloat

    public init(
        selection: Binding<Selection>,
        options: [OnyxSegmentOption<Selection>],
        height: CGFloat = 32
    ) {
        self._selection = selection
        self.options = options
        self.height = height
    }

    public var body: some View {
        HStack(spacing: 3) {
            ForEach(options) { option in
                let isSelected = (selection == option.value)
                Button {
                    if selection != option.value {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.easeInOut(duration: 0.18)) {
                            selection = option.value
                        }
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text(option.title)
                            .font(OnyxFont.sans(OnyxFont.compact, weight: isSelected ? .semibold : .medium))
                            .foregroundColor(isSelected ? OnyxTheme.ink : OnyxTheme.inkSecondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                        if let badge = option.badge, !badge.isEmpty {
                            Text(badge)
                                .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                .monospacedDigit()
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                    }
                    .padding(.horizontal, 6)
                    .frame(maxWidth: .infinity)
                    .frame(height: height)
                    .background(
                        radii.innerFieldShape
                            .fill(isSelected ? OnyxTheme.surface : Color.clear)
                    )
                    .overlay(
                        radii.innerFieldShape
                            .stroke(isSelected ? OnyxTheme.cardEdge : Color.clear, lineWidth: 0.7)
                    )
                    .shadow(
                        color: isSelected && colorScheme != .dark ? Color.black.opacity(0.04) : .clear,
                        radius: 2,
                        x: 0,
                        y: 1
                    )
                    .contentShape(radii.innerFieldShape)
                }
                .buttonStyle(.borderless)
            }
        }
        .padding(3)
        .background(
            radii.fieldShape
                .fill(OnyxTheme.muted)
        )
        .overlay(
            radii.fieldShape
                .stroke(OnyxTheme.border, lineWidth: 0.6)
        )
    }
}

/// 统一 Onyx 风格下拉菜单触发胶囊（配合 SwiftUI `Menu` 使用，接入 `onyxRadii.fieldRadius`）
public struct OnyxDropdownTrigger: View {
    @Environment(\.onyxRadii) private var radii
    public let text: String
    public var maxWidth: CGFloat?

    public init(text: String, maxWidth: CGFloat? = nil) {
        self.text = text
        self.maxWidth = maxWidth
    }

    public var body: some View {
        HStack(spacing: 5) {
            Text(text)
                .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1)
                .minimumScaleFactor(0.82)
            Image(systemName: "chevron.up.chevron.down")
                .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                .foregroundColor(OnyxTheme.inkMuted)
        }
        .frame(maxWidth: maxWidth, alignment: .trailing)
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(
            radii.fieldShape
                .fill(OnyxTheme.muted)
        )
        .overlay(
            radii.fieldShape
                .stroke(OnyxTheme.border, lineWidth: 0.8)
        )
        .contentShape(radii.fieldShape)
    }
}

/// 统一 Onyx 风格整数步进器（替代原生系统 Stepper）
public struct OnyxIntStepper: View {
    @Environment(\.onyxRadii) private var radii
    public let valueText: String
    public let canDecrement: Bool
    public let canIncrement: Bool
    public let onDecrement: () -> Void
    public let onIncrement: () -> Void

    public init(
        valueText: String,
        canDecrement: Bool,
        canIncrement: Bool,
        onDecrement: @escaping () -> Void,
        onIncrement: @escaping () -> Void
    ) {
        self.valueText = valueText
        self.canDecrement = canDecrement
        self.canIncrement = canIncrement
        self.onDecrement = onDecrement
        self.onIncrement = onIncrement
    }

    public var body: some View {
        HStack(spacing: 0) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onDecrement()
            } label: {
                Image(systemName: "minus")
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                    .foregroundColor(canDecrement ? OnyxTheme.ink : OnyxTheme.inkMuted.opacity(0.45))
                    .frame(width: 30, height: 28)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)
            .disabled(!canDecrement)

            Text(valueText)
                .font(OnyxFont.sans(OnyxFont.compact, weight: .semibold).monospacedDigit())
                .foregroundColor(OnyxTheme.ink)
                .frame(minWidth: 42)
                .multilineTextAlignment(.center)
                .contentTransition(.numericText())

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onIncrement()
            } label: {
                Image(systemName: "plus")
                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                    .foregroundColor(canIncrement ? OnyxTheme.ink : OnyxTheme.inkMuted.opacity(0.45))
                    .frame(width: 30, height: 28)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)
            .disabled(!canIncrement)
        }
        .background(
            radii.fieldShape
                .fill(OnyxTheme.muted)
        )
        .overlay(
            radii.fieldShape
                .stroke(OnyxTheme.border, lineWidth: 0.8)
        )
    }
}

/// 统一 Onyx 风格文本输入框装饰器（替代 `.textFieldStyle(.roundedBorder)` 与裸文本框）
public struct OnyxInputFieldModifier: ViewModifier {
    @Environment(\.onyxRadii) private var radii
    public var verticalPadding: CGFloat
    public var horizontalPadding: CGFloat

    public init(verticalPadding: CGFloat = 8, horizontalPadding: CGFloat = 10) {
        self.verticalPadding = verticalPadding
        self.horizontalPadding = horizontalPadding
    }

    public func body(content: Content) -> some View {
        content
            .textFieldStyle(.plain)
            .padding(.horizontal, horizontalPadding)
            .padding(.vertical, verticalPadding)
            .background(
                radii.fieldShape
                    .fill(OnyxTheme.frame)
            )
            .overlay(
                radii.fieldShape
                    .stroke(OnyxTheme.border, lineWidth: 0.85)
            )
    }
}

public extension View {
    func onyxInputField(verticalPadding: CGFloat = 8, horizontalPadding: CGFloat = 10) -> some View {
        modifier(OnyxInputFieldModifier(verticalPadding: verticalPadding, horizontalPadding: horizontalPadding))
    }

    /// 统一二级页面壳背景与实底滚动边沿设置
    func onyxSheetSurface(showDragIndicator: Bool = true) -> some View {
        self
            .background(OnyxTheme.shell.ignoresSafeArea())
            .tint(OnyxTheme.inkPrimary)
            .modifier(DisableScrollEdgeEffectIfAvailable())
            .presentationDragIndicator(showDragIndicator ? .visible : .hidden)
    }
}

// MARK: - Onyx v2 Shared Secondary-Page Primitives

public extension OnyxCornerRadii {
    /// 二级页面分组卡片与大容器圆角（严格跟随全局 cardRadius，完整响应 0/12/18/24/32pt）
    var sheetCardRadius: CGFloat {
        cardRadius
    }

    /// 二级页面常规按钮、输入框圆角（严格跟随全局 fieldRadius，完整响应 0/12/18/24/32pt）
    var sheetControlRadius: CGFloat {
        fieldRadius
    }

    /// 顶部紧凑图标按钮圆角（严格跟随全局 fieldRadius，完整响应 0/12/18/24/32pt）
    var sheetIconRadius: CGFloat {
        fieldRadius
    }
}

/// Onyx v2 统一弹窗顶栏：左对齐大标题+可选副标题+右上角微描边「完成」按钮（亦支持居中标题+左侧按钮）
public struct OnyxSheetHeader<Leading: View, Trailing: View>: View {
    @Environment(\.onyxRadii) private var radii
    private let title: String
    private let subtitle: String?
    private let subtitleMonospaced: Bool
    private let centered: Bool
    private let doneTitle: String
    private let showBottomDivider: Bool
    private let onDismiss: (() -> Void)?
    private let leading: Leading
    private let trailing: Trailing

    public init(
        title: String,
        subtitle: String? = nil,
        subtitleMonospaced: Bool = false,
        doneTitle: String = String(localized: "完成"),
        showBottomDivider: Bool = false,
        onDismiss: (() -> Void)? = nil,
        @ViewBuilder trailing: () -> Trailing
    ) where Leading == EmptyView {
        self.title = title
        self.subtitle = subtitle
        self.subtitleMonospaced = subtitleMonospaced
        self.centered = false
        self.doneTitle = doneTitle
        self.showBottomDivider = showBottomDivider
        self.onDismiss = onDismiss
        self.leading = EmptyView()
        self.trailing = trailing()
    }

    public init(
        title: String,
        subtitle: String? = nil,
        subtitleMonospaced: Bool = false,
        doneTitle: String = String(localized: "完成"),
        showBottomDivider: Bool = false,
        onDismiss: (() -> Void)? = nil
    ) where Leading == EmptyView, Trailing == EmptyView {
        self.title = title
        self.subtitle = subtitle
        self.subtitleMonospaced = subtitleMonospaced
        self.centered = false
        self.doneTitle = doneTitle
        self.showBottomDivider = showBottomDivider
        self.onDismiss = onDismiss
        self.leading = EmptyView()
        self.trailing = EmptyView()
    }

    public init(
        centeredTitle: String,
        doneTitle: String = String(localized: "完成"),
        showBottomDivider: Bool = false,
        onDismiss: (() -> Void)? = nil,
        @ViewBuilder leading: () -> Leading,
        @ViewBuilder trailing: () -> Trailing
    ) {
        self.title = centeredTitle
        self.subtitle = nil
        self.subtitleMonospaced = false
        self.centered = true
        self.doneTitle = doneTitle
        self.showBottomDivider = showBottomDivider
        self.onDismiss = onDismiss
        self.leading = leading()
        self.trailing = trailing()
    }

    public init(
        centeredTitle: String,
        doneTitle: String = String(localized: "完成"),
        showBottomDivider: Bool = false,
        onDismiss: (() -> Void)? = nil,
        @ViewBuilder leading: () -> Leading
    ) where Trailing == EmptyView {
        self.title = centeredTitle
        self.subtitle = nil
        self.subtitleMonospaced = false
        self.centered = true
        self.doneTitle = doneTitle
        self.showBottomDivider = showBottomDivider
        self.onDismiss = onDismiss
        self.leading = leading()
        self.trailing = EmptyView()
    }

    public var body: some View {
        VStack(spacing: 0) {
            if centered {
                ZStack {
                    Text(title)
                        .font(OnyxFont.sans(OnyxFont.lg, weight: .bold))
                        .foregroundColor(OnyxTheme.inkPrimary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .padding(.horizontal, 78)

                    HStack(spacing: 8) {
                        leading
                        Spacer(minLength: 8)
                        trailing
                        if let onDismiss {
                            doneCapsule(action: onDismiss)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 14)
                .padding(.bottom, 12)
            } else {
                HStack(alignment: subtitle == nil ? .center : .top, spacing: 10) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text(title)
                            .font(OnyxFont.sans(OnyxFont.xxl, weight: .bold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                        if let subtitle, !subtitle.isEmpty {
                            Text(subtitle)
                                .font(subtitleMonospaced ? OnyxFont.mono(OnyxFont.sm) : OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                    }
                    Spacer(minLength: 8)
                    HStack(spacing: 8) {
                        trailing
                        if let onDismiss {
                            doneCapsule(action: onDismiss)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 16)
                .padding(.bottom, 12)
            }

            if showBottomDivider {
                OnyxHairlineDivider()
            }
        }
        .background(OnyxTheme.shell)
    }

    private func doneCapsule(action: @escaping () -> Void) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        } label: {
            Text(doneTitle)
                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                .foregroundColor(OnyxTheme.inkPrimary)
                .padding(.horizontal, 14)
                .frame(minHeight: 32)
                .background(radii.fieldShape.fill(OnyxTheme.surface))
                .overlay(radii.fieldShape.stroke(OnyxTheme.outlineBorder, lineWidth: 0.85))
                .contentShape(radii.fieldShape)
        }
        .buttonStyle(.plain)
    }
}

/// 顶栏及工具区紧凑单线图标方框按钮（纯白/深 Onyx 细描边）
public struct OnyxIconActionButton: View {
    @Environment(\.onyxRadii) private var radii
    public let systemName: String
    public var accessibilityLabel: String
    public var size: CGFloat
    public var isDisabled: Bool
    public let action: () -> Void

    public init(
        systemName: String,
        accessibilityLabel: String,
        size: CGFloat = 32,
        isDisabled: Bool = false,
        action: @escaping () -> Void
    ) {
        self.systemName = systemName
        self.accessibilityLabel = accessibilityLabel
        self.size = size
        self.isDisabled = isDisabled
        self.action = action
    }

    public init(
        systemName: String,
        isDisabled: Bool,
        accessibilityLabel: String,
        size: CGFloat = 32,
        action: @escaping () -> Void
    ) {
        self.init(
            systemName: systemName,
            accessibilityLabel: accessibilityLabel,
            size: size,
            isDisabled: isDisabled,
            action: action
        )
    }

    public var body: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        } label: {
            Image(systemName: systemName)
                .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                .foregroundColor(isDisabled ? OnyxTheme.inkMuted.opacity(0.45) : OnyxTheme.inkPrimary)
                .frame(width: size, height: size)
                .background(
                    radii.fieldShape
                        .fill(OnyxTheme.surface)
                )
                .overlay(
                    radii.fieldShape
                        .stroke(OnyxTheme.outlineBorder, lineWidth: 0.85)
                )
                .contentShape(radii.fieldShape)
        }
        .buttonStyle(.plain)
        .disabled(isDisabled)
        .accessibilityLabel(accessibilityLabel)
    }
}

/// 分区小标题行（支持右侧附加内联按钮或微标）
public struct OnyxSectionHeader<Trailing: View>: View {
    private let title: String
    private let trailing: Trailing

    public init(_ title: String, @ViewBuilder trailing: () -> Trailing) {
        self.title = title
        self.trailing = trailing()
    }

    public init(_ title: String) where Trailing == EmptyView {
        self.title = title
        self.trailing = EmptyView()
    }

    public var body: some View {
        HStack(alignment: .center, spacing: 8) {
            Text(title)
                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                .monospacedDigit()
                .foregroundColor(OnyxTheme.inkMuted)
            Spacer(minLength: 8)
            trailing
        }
        .padding(.horizontal, 4)
        .padding(.top, 2)
        .padding(.bottom, 6)
    }
}

/// 单一纯白/深 Onyx 细边框分组容器（彻底替代原生 Form/List 厚灰皂块）
public struct OnyxGroupedCard<Content: View>: View {
    @Environment(\.onyxRadii) private var radii
    private let contentPadding: CGFloat
    private let borderColor: Color?
    private let borderWidth: CGFloat
    private let fillColor: Color?
    private let content: Content

    public init(
        padding: CGFloat = 0,
        borderColor: Color? = nil,
        borderWidth: CGFloat = 0.8,
        fillColor: Color? = nil,
        @ViewBuilder content: () -> Content
    ) {
        self.contentPadding = padding
        self.borderColor = borderColor
        self.borderWidth = borderWidth
        self.fillColor = fillColor
        self.content = content()
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            content
        }
        .padding(contentPadding)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            radii.cardShape
                .fill(fillColor ?? OnyxTheme.surface)
        )
        .clipShape(radii.cardShape)
        .overlay(
            radii.cardShape
                .stroke(borderColor ?? OnyxTheme.border, lineWidth: borderWidth)
        )
    }
}

/// 卡片行间极细分隔线
public struct OnyxHairlineDivider: View {
    public var leadingInset: CGFloat
    public var trailingInset: CGFloat

    public init(leadingInset: CGFloat = 0, trailingInset: CGFloat = 0) {
        self.leadingInset = leadingInset
        self.trailingInset = trailingInset
    }

    public var body: some View {
        Rectangle()
            .fill(OnyxTheme.hairline)
            .frame(height: 0.5)
            .padding(.leading, leadingInset)
            .padding(.trailing, trailingInset)
    }
}

/// 实黑高对比主按钮样式（深色模式自动翻亮底黑字）
public struct OnyxPrimaryButtonStyle: ButtonStyle {
    @Environment(\.onyxRadii) private var radii
    @Environment(\.isEnabled) private var isEnabled
    public var compact: Bool
    public var fullWidth: Bool
    public var isCapsule: Bool
    public var verticalPadding: CGFloat?
    public var horizontalPadding: CGFloat?

    public init(compact: Bool = false, fullWidth: Bool = true, isCapsule: Bool = false) {
        self.compact = compact
        self.fullWidth = fullWidth
        self.isCapsule = isCapsule
        self.verticalPadding = nil
        self.horizontalPadding = nil
    }

    public init(
        isFullWidth: Bool,
        verticalPadding: CGFloat? = nil,
        horizontalPadding: CGFloat? = nil,
        isCapsule: Bool = false
    ) {
        let isCompact = (verticalPadding ?? 12) <= 9
        self.compact = isCompact
        self.fullWidth = isFullWidth
        self.isCapsule = isCapsule
        self.verticalPadding = verticalPadding
        self.horizontalPadding = horizontalPadding
    }

    public func makeBody(configuration: Configuration) -> some View {
        let hPad = horizontalPadding ?? (compact ? 14 : 16)
        let vPad = verticalPadding ?? (compact ? 8 : 12)
        let minH: CGFloat = verticalPadding != nil ? 0 : (compact ? 34 : 46)
        configuration.label
            .font(OnyxFont.sans(compact ? OnyxFont.compact : OnyxFont.base, weight: .semibold))
            .foregroundColor(OnyxTheme.actionFg)
            .padding(.horizontal, hPad)
            .padding(.vertical, vPad)
            .frame(maxWidth: fullWidth ? .infinity : nil, minHeight: minH)
            .background(
                radii.fieldShape
                    .fill(OnyxTheme.actionBg)
            )
            .opacity(!isEnabled ? 0.38 : (configuration.isPressed ? 0.86 : 1.0))
            .scaleEffect(configuration.isPressed ? 0.988 : 1.0)
            .animation(.easeOut(duration: 0.14), value: configuration.isPressed)
            .contentShape(radii.fieldShape)
    }
}

/// 微描边次按钮样式（浅色纯白细框、深色深 Onyx 细框）
public struct OnyxSecondaryButtonStyle: ButtonStyle {
    @Environment(\.onyxRadii) private var radii
    @Environment(\.isEnabled) private var isEnabled
    public var compact: Bool
    public var fullWidth: Bool
    public var isCapsule: Bool
    public var foreground: Color?
    public var borderColor: Color?
    public var verticalPadding: CGFloat?
    public var horizontalPadding: CGFloat?

    public init(
        compact: Bool = false,
        fullWidth: Bool = false,
        isCapsule: Bool = false,
        foreground: Color? = nil
    ) {
        self.compact = compact
        self.fullWidth = fullWidth
        self.isCapsule = isCapsule
        self.foreground = foreground
        self.borderColor = nil
        self.verticalPadding = nil
        self.horizontalPadding = nil
    }

    public init(
        isFullWidth: Bool,
        verticalPadding: CGFloat? = nil,
        horizontalPadding: CGFloat? = nil,
        isCapsule: Bool = false,
        isDestructive: Bool = false
    ) {
        let isCompact = (verticalPadding ?? 11) <= 9
        self.compact = isCompact
        self.fullWidth = isFullWidth
        self.isCapsule = isCapsule
        self.foreground = isDestructive ? OnyxTheme.error : nil
        self.borderColor = isDestructive ? OnyxTheme.error.opacity(0.32) : nil
        self.verticalPadding = verticalPadding
        self.horizontalPadding = horizontalPadding
    }

    public func makeBody(configuration: Configuration) -> some View {
        let hPad = horizontalPadding ?? (compact ? 11 : 16)
        let vPad = verticalPadding ?? (compact ? 6 : 11)
        let minH: CGFloat = verticalPadding != nil ? 0 : (compact ? 32 : 46)
        configuration.label
            .font(OnyxFont.sans(compact ? OnyxFont.compact : OnyxFont.base, weight: .medium))
            .foregroundColor(foreground ?? OnyxTheme.inkPrimary)
            .padding(.horizontal, hPad)
            .padding(.vertical, vPad)
            .frame(maxWidth: fullWidth ? .infinity : nil, minHeight: minH)
            .background(
                radii.fieldShape
                    .fill(configuration.isPressed ? OnyxTheme.muted : OnyxTheme.surface)
            )
            .overlay(
                radii.fieldShape
                    .stroke(borderColor ?? OnyxTheme.outlineBorder, lineWidth: 0.85)
            )
            .opacity(isEnabled ? 1.0 : 0.42)
            .scaleEffect(configuration.isPressed ? 0.988 : 1.0)
            .animation(.easeOut(duration: 0.14), value: configuration.isPressed)
            .contentShape(radii.fieldShape)
    }
}

/// 极简单色与克制语义微标（黑白反色 ULTRA、淡灰标签、极细框数值/M/A/D、语义状态胶囊）
public enum OnyxBadgeTone {
    case inverted
    case muted
    case outlined
    case semantic(Color)
}

public struct OnyxMonochromeBadge: View {
    @Environment(\.onyxRadii) private var radii
    public let text: String
    public var tone: OnyxBadgeTone
    public var isCapsule: Bool
    public var isMonospaced: Bool
    public var dotColor: Color?
    public var fontSize: CGFloat

    public init(
        _ text: String,
        tone: OnyxBadgeTone = .muted,
        isCapsule: Bool = false,
        isMonospaced: Bool = false,
        dotColor: Color? = nil,
        fontSize: CGFloat = OnyxFont.xs
    ) {
        self.text = text
        self.tone = tone
        self.isCapsule = isCapsule
        self.isMonospaced = isMonospaced
        self.dotColor = dotColor
        self.fontSize = fontSize
    }

    public init(
        _ text: String,
        tone: OnyxBadgeTone = .muted,
        monospaced: Bool,
        isCapsule: Bool = false,
        dotColor: Color? = nil,
        fontSize: CGFloat = OnyxFont.xs
    ) {
        self.init(
            text,
            tone: tone,
            isCapsule: isCapsule,
            isMonospaced: monospaced,
            dotColor: dotColor,
            fontSize: fontSize
        )
    }

    private var foregroundColor: Color {
        switch tone {
        case .inverted:
            return OnyxTheme.actionFg
        case .muted:
            return OnyxTheme.inkMuted
        case .outlined:
            return OnyxTheme.inkPrimary
        case .semantic(let color):
            return color
        }
    }

    private var backgroundColor: Color {
        switch tone {
        case .inverted:
            return OnyxTheme.actionBg
        case .muted:
            return OnyxTheme.muted
        case .outlined:
            return OnyxTheme.surface
        case .semantic(let color):
            return color.opacity(0.11)
        }
    }

    private var strokeColor: Color {
        switch tone {
        case .inverted:
            return .clear
        case .muted:
            return OnyxTheme.border
        case .outlined:
            return OnyxTheme.outlineBorder
        case .semantic(let color):
            return color.opacity(0.24)
        }
    }

    public var body: some View {
        HStack(spacing: 4) {
            if let dotColor {
                Circle()
                    .fill(dotColor)
                    .frame(width: 6, height: 6)
            }
            Text(text)
                .font(
                    isMonospaced
                        ? OnyxFont.mono(fontSize, weight: .semibold)
                        : OnyxFont.sans(fontSize, weight: .semibold)
                )
                .monospacedDigit()
                .foregroundColor(foregroundColor)
                .lineLimit(1)
        }
        .padding(.horizontal, 7)
        .padding(.vertical, 3)
        .background(
            radii.microShape
                .fill(backgroundColor)
        )
        .overlay(
            radii.microShape
                .stroke(strokeColor, lineWidth: 0.7)
        )
    }
}

/// 线性旋转 chevron 折叠卡片（彻底替代原生三角 DisclosureGroup）
public struct OnyxDisclosureCard<Content: View>: View {
    @Binding public var isExpanded: Bool
    public let title: String
    public var subtitle: String?
    public var icon: String?
    public var trailingHint: String?
    public let content: Content

    public init(
        isExpanded: Binding<Bool>,
        title: String,
        subtitle: String? = nil,
        icon: String? = nil,
        trailingHint: String? = nil,
        @ViewBuilder content: () -> Content
    ) {
        self._isExpanded = isExpanded
        self.title = title
        self.subtitle = subtitle
        self.icon = icon
        self.trailingHint = trailingHint
        self.content = content()
    }

    public var body: some View {
        OnyxGroupedCard {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                    isExpanded.toggle()
                }
            } label: {
                HStack(spacing: 10) {
                    if let icon {
                        Image(systemName: icon)
                            .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                            .foregroundColor(OnyxTheme.inkSecondary)
                            .frame(width: 22, alignment: .center)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text(title)
                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                            .foregroundColor(OnyxTheme.inkPrimary)
                        if let subtitle, !subtitle.isEmpty {
                            Text(subtitle)
                                .font(OnyxFont.sans(OnyxFont.sm))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineLimit(2)
                        }
                    }
                    Spacer(minLength: 8)
                    if let trailingHint, !trailingHint.isEmpty {
                        Text(trailingHint)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                    }
                    Image(systemName: "chevron.right")
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .rotationEffect(.degrees(isExpanded ? 90 : 0))
                        .animation(.spring(response: 0.26, dampingFraction: 0.85), value: isExpanded)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 13)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isExpanded {
                OnyxHairlineDivider(leadingInset: 14, trailingInset: 14)
                VStack(alignment: .leading, spacing: 0) {
                    content
                }
                .padding(14)
                .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
    }
}

/// 弹窗底部实底固定操作栏（无毛玻璃模糊，顶部 0.5pt hairline 分隔）
public struct OnyxBottomActionBar<Content: View>: View {
    private let content: Content

    public init(@ViewBuilder content: () -> Content) {
        self.content = content()
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxHairlineDivider()
            content
                .padding(.horizontal, 16)
                .padding(.top, 12)
                .padding(.bottom, 12)
        }
        .background(OnyxTheme.surface.ignoresSafeArea(edges: .bottom))
    }
}

/// 分组卡片内的标准设置/菜单行（左侧固定宽度单线图标 + 标题/副标题 + 右侧值/控件/箭头）
public struct OnyxSettingsRow<Trailing: View>: View {
    public let icon: String?
    public let iconColor: Color
    public let title: String
    public let subtitle: String?
    public let showChevron: Bool
    private let trailing: Trailing

    public init(
        icon: String? = nil,
        iconColor: Color = OnyxTheme.inkSecondary,
        title: String,
        subtitle: String? = nil,
        showChevron: Bool = false,
        @ViewBuilder trailing: () -> Trailing
    ) {
        self.icon = icon
        self.iconColor = iconColor
        self.title = title
        self.subtitle = subtitle
        self.showChevron = showChevron
        self.trailing = trailing()
    }

    public init(
        icon: String? = nil,
        iconColor: Color = OnyxTheme.inkSecondary,
        title: String,
        subtitle: String? = nil,
        value: String? = nil,
        showChevron: Bool = false
    ) where Trailing == AnyView {
        self.icon = icon
        self.iconColor = iconColor
        self.title = title
        self.subtitle = subtitle
        self.showChevron = showChevron
        if let value {
            self.trailing = AnyView(
                Text(value)
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .lineLimit(1)
            )
        } else {
            self.trailing = AnyView(EmptyView())
        }
    }

    public var body: some View {
        HStack(spacing: 11) {
            if let icon {
                Image(systemName: icon)
                    .font(OnyxFont.sans(OnyxFont.md, weight: .regular))
                    .foregroundColor(iconColor)
                    .frame(width: 22, alignment: .center)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .regular))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .lineLimit(2)
                if let subtitle, !subtitle.isEmpty {
                    Text(subtitle)
                        .font(OnyxFont.sans(OnyxFont.sm))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            Spacer(minLength: 8)
            trailing
            if showChevron {
                Image(systemName: "chevron.right")
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkMuted.opacity(0.65))
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(minHeight: 46)
        .contentShape(Rectangle())
    }
}
