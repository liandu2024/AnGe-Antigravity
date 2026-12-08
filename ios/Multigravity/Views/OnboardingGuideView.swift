import SwiftUI

public struct OnboardingGuideView: View {
    public var onScanTapped: () -> Void
    public var onManualInputTapped: (() -> Void)?
    public var onDemoTapped: (() -> Void)?
    public var onEasterEggTap: (() -> Void)?

    @Environment(\.openURL) private var openURL
    @Environment(\.onyxRadii) private var radii

    private enum CopyTarget {
        case agent
        case unix
        case win
    }

    private var agentInstallPrompt: String {
        String(localized: "请读取 https://github.com/liandu2024/AnGe-Antigravity#readme，在这台电脑上安装并配置 AnGe-Gravity (agy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。")
    }
    private var useChinaMirror: Bool {
        Locale.current.region?.identifier == "CN"
    }
    private var unixInstallCommand: String {
        let rawURL = "https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh"
        let url = useChinaMirror ? "https://ghfast.top/\(rawURL)" : rawURL
        return "curl -fsSL \(url) | bash"
    }
    private var winInstallCommand: String {
        let rawURL = "https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.ps1"
        let url = useChinaMirror ? "https://ghfast.top/\(rawURL)" : rawURL
        return "irm \(url) | iex"
    }
    private let runCommand = "mgy"
    @State private var isAgentCopied = false
    @State private var isUnixCopied = false
    @State private var isWinCopied = false
    @State private var showManualCommands = false
    @State private var manualCommandsHeight: CGFloat = 0

    public init(
        onScanTapped: @escaping () -> Void,
        onManualInputTapped: (() -> Void)? = nil,
        onDemoTapped: (() -> Void)? = nil,
        onEasterEggTap: (() -> Void)? = nil
    ) {
        self.onScanTapped = onScanTapped
        self.onManualInputTapped = onManualInputTapped
        self.onDemoTapped = onDemoTapped
        self.onEasterEggTap = onEasterEggTap
    }

    private func copyCommand(_ command: String, target: CopyTarget) {
        UIPasteboard.general.string = command
        let generator = UINotificationFeedbackGenerator()
        generator.notificationOccurred(.success)
        switch target {
        case .agent:
            isAgentCopied = true
        case .unix:
            isUnixCopied = true
        case .win:
            isWinCopied = true
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
            switch target {
            case .agent:
                isAgentCopied = false
            case .unix:
                isUnixCopied = false
            case .win:
                isWinCopied = false
            }
        }
    }

    public var body: some View {
        GeometryReader { geometry in
            ScrollView(.vertical, showsIndicators: false) {
                VStack(spacing: 16) {
                    // Header & Branding
                    VStack(spacing: 10) {
                        Image("AppLogo")
                            .resizable()
                            .aspectRatio(contentMode: .fit)
                            .frame(width: 66, height: 66)
                            .clipShape(RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                                    .stroke(OnyxTheme.border, lineWidth: 0.8)
                            )
                            .contentShape(Rectangle())
                            .onTapGesture {
                                onEasterEggTap?()
                            }

                        Text("欢迎使用 AnGe-Gravity")
                            .font(OnyxFont.sans(OnyxFont.xl, weight: .bold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .contentShape(Rectangle())
                            .onTapGesture {
                                onEasterEggTap?()
                            }

                        Text("本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令")
                            .font(OnyxFont.sans(OnyxFont.base))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .multilineTextAlignment(.center)
                            .lineSpacing(4)
                            .padding(.horizontal, 16)
                    }
                    .padding(.top, 8)

                    // Demo mode: understated entry above Step 1 for quick offline preview
                    if let onDemoTapped {
                        Button(action: onDemoTapped) {
                            OnyxGroupedCard(padding: 13) {
                                HStack(spacing: 11) {
                                    ZStack {
                                        RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                            .fill(OnyxTheme.frame)
                                            .frame(width: 34, height: 34)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                                                    .stroke(OnyxTheme.border, lineWidth: 0.6)
                                            )
                                        Image(systemName: "play")
                                            .font(OnyxFont.sans(14, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                    }
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text("体验演示模式（无需连接电脑）")
                                            .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .multilineTextAlignment(.leading)
                                            .fixedSize(horizontal: false, vertical: true)
                                        Text("离线预览完整会话、任务流、终端与项目切换")
                                            .font(OnyxFont.sans(OnyxFont.xs))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .multilineTextAlignment(.leading)
                                            .fixedSize(horizontal: false, vertical: true)
                                    }
                                    Spacer()
                                    Image(systemName: "chevron.right")
                                        .font(OnyxFont.sans(11, weight: .semibold))
                                        .foregroundColor(OnyxTheme.inkTertiary)
                                }
                            }
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("demoModeButton")
                        .padding(.horizontal, 16)
                    }

                    // Step 1: Download & Run Gateway
                    OnyxGroupedCard(padding: 16) {
                        VStack(alignment: .leading, spacing: 12) {
                            HStack(spacing: 10) {
                                stepBadge("1")
                                Text("在电脑上启动网关服务")
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }

                            Text("手机端需配合运行在 Mac、Linux 或 Windows 电脑上的开源本地网关协同工作，打通安全直连。")
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineSpacing(3.5)
                                .fixedSize(horizontal: false, vertical: true)

                            // Primary: One-click AI Agent setup prompt
                            VStack(alignment: .leading, spacing: 10) {
                                VStack(alignment: .leading, spacing: 7) {
                                    ViewThatFits(in: .horizontal) {
                                        HStack(spacing: 6) {
                                            HStack(spacing: 5) {
                                                Image(systemName: "sparkles")
                                                    .font(.system(size: 12, weight: .semibold))
                                                    .foregroundColor(OnyxTheme.inkPrimary)
                                                Text("发给电脑上的 AI Agent")
                                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                                    .foregroundColor(OnyxTheme.inkPrimary)
                                                    .lineLimit(1)
                                                    .fixedSize(horizontal: true, vertical: false)
                                                agentRecommendedBadge
                                            }
                                            Spacer(minLength: 4)
                                            agentCopyButton
                                        }

                                        HStack(alignment: .center, spacing: 6) {
                                            VStack(alignment: .leading, spacing: 3) {
                                                HStack(spacing: 5) {
                                                    Image(systemName: "sparkles")
                                                        .font(.system(size: 12, weight: .semibold))
                                                        .foregroundColor(OnyxTheme.inkPrimary)
                                                    Text("发给电脑上的 AI Agent")
                                                        .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                                                        .foregroundColor(OnyxTheme.inkPrimary)
                                                        .lineLimit(2)
                                                        .fixedSize(horizontal: false, vertical: true)
                                                }
                                                agentRecommendedBadge
                                            }
                                            Spacer(minLength: 4)
                                            agentCopyButton
                                        }
                                    }
                                    .frame(minHeight: 24)

                                    Button(action: { copyCommand(agentInstallPrompt, target: .agent) }) {
                                        Text(agentInstallPrompt)
                                            .font(OnyxFont.sans(OnyxFont.sm))
                                            .foregroundColor(OnyxTheme.inkPrimary)
                                            .lineSpacing(3.5)
                                            .multilineTextAlignment(.leading)
                                            .fixedSize(horizontal: false, vertical: true)
                                            .frame(maxWidth: .infinity, alignment: .leading)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 9)
                                            .background(
                                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                                    .fill(OnyxTheme.surface)
                                            )
                                            .overlay(
                                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                                    .stroke(OnyxTheme.border, lineWidth: 0.8)
                                            )
                                    }
                                    .buttonStyle(.plain)

                                    Text("支持 macOS / Windows / Linux · 自动安装并后台常驻")
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .fixedSize(horizontal: false, vertical: true)
                                        .padding(.horizontal, 2)
                                }

                                OnyxHairlineDivider()

                                // Collapsible fallback: manual terminal installation scripts
                                VStack(alignment: .leading, spacing: 0) {
                                    Button(action: {
                                        withAnimation(.easeInOut(duration: 0.24)) {
                                            showManualCommands.toggle()
                                        }
                                    }) {
                                        HStack(spacing: 6) {
                                            Image(systemName: "terminal")
                                                .font(.system(size: 11, weight: .medium))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                            Text("手动终端安装命令")
                                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                            Spacer()
                                            Image(systemName: "chevron.down")
                                                .font(.system(size: 11, weight: .semibold))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                                .rotationEffect(.degrees(showManualCommands ? 180 : 0))
                                        }
                                        .contentShape(Rectangle())
                                        .padding(.vertical, 2)
                                    }
                                    .buttonStyle(.plain)
                                    .zIndex(1)

                                    manualCommandsContent
                                        .padding(.top, 10)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .fixedSize(horizontal: false, vertical: true)
                                        .onGeometryChange(for: CGFloat.self) { proxy in
                                            proxy.size.height
                                        } action: { newHeight in
                                            if newHeight > 0 {
                                                manualCommandsHeight = newHeight
                                            }
                                        }
                                        .frame(
                                            height: showManualCommands ? (manualCommandsHeight > 0 ? manualCommandsHeight : nil) : 0,
                                            alignment: .top
                                        )
                                        .opacity(showManualCommands ? 1 : 0)
                                        .clipped()
                                        .allowsHitTesting(showManualCommands)
                                        .accessibilityHidden(!showManualCommands)
                                }
                            }
                            .padding(12)
                            .background(
                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                    .fill(OnyxTheme.frame)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                    .stroke(OnyxTheme.border, lineWidth: 0.6)
                            )
                        }
                    }
                    .padding(.horizontal, 16)

                    // Step 2: Scan QR Code & Pair
                    OnyxGroupedCard(padding: 16) {
                        VStack(alignment: .leading, spacing: 12) {
                            HStack(spacing: 10) {
                                stepBadge("2")
                                Text("扫码一键自动配对")
                                    .font(OnyxFont.sans(OnyxFont.md, weight: .bold))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }

                            Text("电脑终端运行网关后会自动生成复合二维码，手机扫码即可直接交换凭证并绑定，零手动配置。")
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)
                                .lineSpacing(3.5)
                                .fixedSize(horizontal: false, vertical: true)

                            Button(action: onScanTapped) {
                                HStack(spacing: 8) {
                                    Image(systemName: "qrcode.viewfinder")
                                        .font(.system(size: 16, weight: .semibold))
                                    Text("扫描电脑端配对二维码")
                                        .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                                }
                            }
                            .buttonStyle(OnyxPrimaryButtonStyle(isFullWidth: true, verticalPadding: 13))
                            .padding(.top, 2)

                            if let onManualInputTapped {
                                Button(action: onManualInputTapped) {
                                    HStack(spacing: 6) {
                                        Image(systemName: "link")
                                            .font(.system(size: 13, weight: .semibold))
                                        Text("粘贴配对链接或手动输入")
                                            .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    }
                                }
                                .buttonStyle(OnyxSecondaryButtonStyle(isFullWidth: true, verticalPadding: 11))
                            }
                        }
                    }
                    .padding(.horizontal, 16)

                    // GitHub guide button at the very bottom
                    Button(action: {
                        if let url = URL(string: "https://github.com/liandu2024/AnGe-Antigravity#readme") {
                            openURL(url)
                        }
                    }) {
                        OnyxGroupedCard(padding: 13) {
                            HStack(spacing: 10) {
                                Image(systemName: "arrow.down.circle")
                                    .font(.system(size: 15, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Text("查看 GitHub 部署指南与下载")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                                Spacer()
                                Image(systemName: "arrow.up.right")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkTertiary)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                    .padding(.horizontal, 16)
                }
                .padding(.top, 14)
                .padding(.bottom, 28)
                .frame(maxWidth: .infinity)
                .frame(minHeight: geometry.size.height)
            }
            .background(OnyxTheme.shell)
            .safeAreaInset(edge: .top, spacing: 0) {
                OnyxTheme.shell
                    .frame(height: 0.5)
                    .background(OnyxTheme.shell.ignoresSafeArea(edges: .top))
            }
            .onAppear {
                DiagnosticLogStore.shared.setCurrentScreen("Onboarding")
            }
        }
    }

    private func stepBadge(_ text: String) -> some View {
        Text(text)
            .font(OnyxFont.sans(OnyxFont.compact, weight: .bold))
            .monospacedDigit()
            .foregroundColor(OnyxTheme.actionFg)
            .frame(width: 24, height: 24)
            .background(OnyxTheme.actionBg)
            .clipShape(Circle())
    }

    private var agentRecommendedBadge: some View {
        OnyxMonochromeBadge(String(localized: "推荐"), tone: .inverted)
    }

    private func copyPillButton(copied: Bool, minWidth: CGFloat, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 4) {
                Image(systemName: copied ? "checkmark" : "doc.on.doc")
                    .font(.system(size: 11, weight: .semibold))
                    .frame(width: 13, height: 13)
                Text(copied ? String(localized: "已复制") : String(localized: "一键复制"))
                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                    .lineLimit(1)
            }
            .fixedSize(horizontal: true, vertical: false)
            .foregroundColor(copied ? OnyxTheme.success : OnyxTheme.inkPrimary)
            .padding(.horizontal, 9)
            .frame(minWidth: minWidth, minHeight: 24)
            .background(
                radii.fieldShape
                    .fill(copied ? OnyxTheme.success.opacity(0.10) : OnyxTheme.surface)
            )
            .overlay(
                radii.fieldShape
                    .stroke(copied ? OnyxTheme.success.opacity(0.35) : OnyxTheme.outlineBorder, lineWidth: 0.7)
            )
        }
        .buttonStyle(.plain)
        .animation(.easeInOut(duration: 0.2), value: copied)
    }

    private var agentCopyButton: some View {
        copyPillButton(copied: isAgentCopied, minWidth: 58) {
            copyCommand(agentInstallPrompt, target: .agent)
        }
    }

    private var manualCommandsContent: some View {
        VStack(alignment: .leading, spacing: 11) {
            // macOS / Linux
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    HStack(spacing: 4.5) {
                        Image(systemName: "applelogo")
                            .font(.system(size: 12))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .frame(width: 12, height: 12)
                        Text("macOS")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                        Text("/")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkMuted)
                        LinuxLogoView(size: 11.5)
                            .frame(width: 12, height: 12)
                        Text("Linux")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                    }
                    .lineLimit(1)
                    Spacer()
                    copyPillButton(copied: isUnixCopied, minWidth: 70) {
                        copyCommand(unixInstallCommand, target: .unix)
                    }
                }
                .frame(height: 24)

                Button(action: { copyCommand(unixInstallCommand, target: .unix) }) {
                    ScrollView(.horizontal, showsIndicators: false) {
                        Text(unixInstallCommand)
                            .font(OnyxFont.mono(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                            .padding(.horizontal, 9)
                            .padding(.vertical, 8.5)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(
                        radii.fieldShape
                            .fill(OnyxTheme.surface)
                    )
                    .overlay(
                        radii.fieldShape
                            .stroke(OnyxTheme.border, lineWidth: 0.7)
                    )
                }
                .buttonStyle(.plain)
            }

            // Windows (PowerShell)
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    HStack(spacing: 5) {
                        WindowsLogoView(size: 11.5)
                            .frame(width: 12, height: 12)
                        Text("Windows (PowerShell)")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                    }
                    Spacer()
                    copyPillButton(copied: isWinCopied, minWidth: 70) {
                        copyCommand(winInstallCommand, target: .win)
                    }
                }
                .frame(height: 24)

                Button(action: { copyCommand(winInstallCommand, target: .win) }) {
                    ScrollView(.horizontal, showsIndicators: false) {
                        Text(winInstallCommand)
                            .font(OnyxFont.mono(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkPrimary)
                            .lineLimit(1)
                            .padding(.horizontal, 9)
                            .padding(.vertical, 8.5)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(
                        radii.fieldShape
                            .fill(OnyxTheme.surface)
                    )
                    .overlay(
                        radii.fieldShape
                            .stroke(OnyxTheme.border, lineWidth: 0.7)
                    )
                }
                .buttonStyle(.plain)
            }

            // Run command helper row for mgy (no copy button)
            HStack(spacing: 6) {
                Text("若已安装网关，直接在终端执行")
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                Text(runCommand)
                    .font(OnyxFont.mono(OnyxFont.sm, weight: .bold))
                    .foregroundColor(OnyxTheme.inkPrimary)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(
                        RoundedRectangle(cornerRadius: radii.microRadius, style: .continuous)
                            .fill(OnyxTheme.surface)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: radii.microRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.6)
                    )
            }
            .padding(.horizontal, 2)
            .padding(.top, 2)
        }
    }
}

public struct WindowsLogoView: View {
    public var size: CGFloat
    public var color: Color?

    public init(size: CGFloat = 11.5, color: Color? = nil) {
        self.size = size
        self.color = color
    }

    public var body: some View {
        let gap: CGFloat = max(1.2, size * 0.14)
        let blockSize: CGFloat = (size - gap) / 2
        let cornerRadius: CGFloat = max(0.6, size * 0.08)
        let fillColor = color ?? OnyxTheme.inkMuted

        VStack(spacing: gap) {
            HStack(spacing: gap) {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
            }
            HStack(spacing: gap) {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
            }
        }
        .frame(width: size, height: size)
    }
}

public struct LinuxLogoView: View {
    public var size: CGFloat
    public var color: Color?

    public init(size: CGFloat = 11.5, color: Color? = nil) {
        self.size = size
        self.color = color
    }

    public var body: some View {
        Image("LinuxLogo")
            .renderingMode(.template)
            .resizable()
            .aspectRatio(contentMode: .fit)
            .foregroundColor(color ?? OnyxTheme.inkMuted)
            .frame(width: size, height: size)
    }
}
