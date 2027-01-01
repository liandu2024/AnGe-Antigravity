import SwiftUI
import UIKit
import WebKit

struct NativeTopToastItem: Equatable, Identifiable {
    let id = UUID()
    let message: String
    let isError: Bool
}

struct NativeTopFloatingToastBanner: View {
    let toast: NativeTopToastItem?
    let isDark: Bool
    let onDismiss: () -> Void

    private var bgColor: Color {
        guard let toast else { return .clear }
        if toast.isError {
            return isDark
                ? Color(red: 0.863, green: 0.149, blue: 0.149) // #DC2626
                : Color(red: 0.725, green: 0.110, blue: 0.110) // #B91C1C
        }
        return isDark
            ? Color(red: 0.086, green: 0.639, blue: 0.290) // #16A34A
            : Color(red: 0.082, green: 0.502, blue: 0.239) // #15803D
    }

    var body: some View {
        if let toast {
            HStack(spacing: 8) {
                Image(systemName: toast.isError ? "exclamationmark.circle.fill" : "checkmark.circle.fill")
                    .font(.system(size: 14, weight: .semibold))
                Text(toast.message)
                    .font(.system(size: 13, weight: .medium))
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
            }
            .foregroundStyle(Color.white)
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(bgColor, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            .shadow(color: Color.black.opacity(0.18), radius: 10, x: 0, y: 4)
            .padding(.horizontal, 16)
            .padding(.top, 10)
            .contentShape(Rectangle())
            .onTapGesture {
                onDismiss()
            }
            .transition(.move(edge: .top).combined(with: .opacity))
            .task(id: toast.id) {
                try? await Task.sleep(nanoseconds: 3_000_000_000)
                guard !Task.isCancelled else { return }
                onDismiss()
            }
        }
    }
}

struct GatewaySetupView: View {
    @ObservedObject var store: GatewayStore
    let isModal: Bool
    let onDismiss: (() -> Void)?

    @Environment(\.colorScheme) private var colorScheme
    @State private var addressInput = ""
    @State private var fallbackInput = ""
    @State private var isProbing = false
    @State private var probeResult: GatewayProbeResult?
    @State private var probeTask: Task<Void, Never>?
    @State private var floatingToast: NativeTopToastItem?
    @State private var cacheCleared = false

    private var appVersion: String {
        let raw = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return raw.isEmpty ? "2.0.0" : raw
    }

    // Warm Precision tokens (.stitch/DESIGN.md & mobile-host-setup-v2)
    private var bgBase: Color {
        colorScheme == .dark ? Color(red: 0.043, green: 0.047, blue: 0.055) : Color(red: 0.98, green: 0.98, blue: 0.98)
    }

    private var bgSurface: Color {
        colorScheme == .dark ? Color(red: 0.078, green: 0.082, blue: 0.098) : .white
    }

    private var bgFog: Color {
        colorScheme == .dark ? Color(red: 0.114, green: 0.122, blue: 0.145) : Color(red: 0.957, green: 0.957, blue: 0.961)
    }

    private var borderHairline: Color {
        colorScheme == .dark ? Color.white.opacity(0.09) : Color(red: 0.894, green: 0.894, blue: 0.906)
    }

    private var textPrimary: Color {
        colorScheme == .dark ? Color(red: 0.957, green: 0.957, blue: 0.961) : Color(red: 0.094, green: 0.094, blue: 0.106)
    }

    private var textSecondary: Color {
        colorScheme == .dark ? Color(red: 0.631, green: 0.631, blue: 0.667) : Color(red: 0.322, green: 0.322, blue: 0.357)
    }

    private var textMuted: Color {
        colorScheme == .dark ? Color(red: 0.443, green: 0.443, blue: 0.478) : Color(red: 0.443, green: 0.443, blue: 0.478)
    }

    private var accentTeal: Color {
        colorScheme == .dark ? Color(red: 0.176, green: 0.831, blue: 0.749) : Color(red: 0.059, green: 0.463, blue: 0.431)
    }

    private var accentTextOnFill: Color {
        colorScheme == .dark ? Color(red: 0.043, green: 0.047, blue: 0.055) : .white
    }

    private var statusPositive: Color {
        colorScheme == .dark ? Color(red: 0.290, green: 0.871, blue: 0.502) : Color(red: 0.082, green: 0.502, blue: 0.239)
    }

    private var statusError: Color {
        colorScheme == .dark ? Color(red: 0.973, green: 0.443, blue: 0.443) : Color(red: 0.725, green: 0.110, blue: 0.110)
    }

    private var brandIconBg: Color {
        colorScheme == .dark ? Color(red: 0.957, green: 0.957, blue: 0.961) : Color(red: 0.094, green: 0.094, blue: 0.106)
    }

    private var brandIconFg: Color {
        colorScheme == .dark ? Color(red: 0.094, green: 0.094, blue: 0.106) : .white
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    headerSection
                    connectCard

                    if !store.profiles.isEmpty {
                        savedHostsSection
                    }

                    if isModal && store.activeProfile != nil {
                        utilitiesSection
                    }
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 24)
                .frame(maxWidth: 480)
                .frame(maxWidth: .infinity)
            }
            .background(bgBase.ignoresSafeArea())
            .overlay(alignment: .top) {
                NativeTopFloatingToastBanner(
                    toast: floatingToast,
                    isDark: colorScheme == .dark,
                    onDismiss: { dismissToast() }
                )
                .zIndex(100)
            }
            .animation(.spring(response: 0.28, dampingFraction: 0.86), value: floatingToast)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if isModal, let onDismiss {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button("完成") {
                            onDismiss()
                        }
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(textPrimary)
                    }
                }
            }
        }
        .onDisappear {
            probeTask?.cancel()
        }
    }

    private var headerSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 12) {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(brandIconBg)
                    .frame(width: 44, height: 44)
                    .overlay(
                        Image(systemName: "square.grid.2x2")
                            .font(.system(size: 20, weight: .medium))
                            .foregroundStyle(brandIconFg)
                    )
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 8) {
                        Text("AnGe-Gravity")
                            .font(.system(size: 22, weight: .semibold))
                            .tracking(-0.4)
                            .foregroundStyle(textPrimary)
                        Text("v\(appVersion)")
                            .font(.system(size: 11, weight: .medium, design: .monospaced))
                            .foregroundStyle(textSecondary)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 2)
                            .background(bgFog, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                            .overlay(RoundedRectangle(cornerRadius: 6, style: .continuous).stroke(borderHairline, lineWidth: 1))
                    }
                    Text("多用户移动工作台")
                        .font(.system(size: 13))
                        .foregroundStyle(textSecondary)
                }
            }
            Text("输入电脑或服务器网关地址，连接后直接通过账号密码或 OIDC 登录。")
                .font(.system(size: 13))
                .foregroundStyle(textSecondary)
        }
    }

    private var placeholderAddressHint: String {
        let sep = ":" + "//"
        return "https\(sep)agy.example.com 或 192.168.1.50:58900"
    }

    private var placeholderFallbackHint: String {
        let sep = ":" + "//"
        return "http\(sep)192.168.1.50:58900"
    }

    private var connectCard: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                Text("连接新主机")
                    .font(.system(size: 17, weight: .semibold))
                    .foregroundStyle(textPrimary)
                Spacer()
                Button {
                    if let pasted = UIPasteboard.general.string?.trimmingCharacters(in: .whitespacesAndNewlines), !pasted.isEmpty {
                        if PairingLinkParser.isRetiredPairingScheme(pasted) {
                            showToast("旧版二维码配对链接已在 v2.0 下线，请粘贴 http(s) 网关地址", isError: true)
                            return
                        }
                        addressInput = pasted
                        dismissToast()
                        scheduleProbe(for: pasted)
                        showToast("已粘贴剪贴板地址", isError: false)
                    } else {
                        showToast("剪贴板中没有可用内容", isError: true)
                    }
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "doc.on.clipboard")
                            .font(.system(size: 13, weight: .medium))
                        Text("粘贴")
                            .font(.system(size: 12, weight: .medium))
                    }
                    .foregroundStyle(textSecondary)
                    .padding(.horizontal, 12)
                    .frame(height: 36)
                    .background(bgSurface, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(borderHairline, lineWidth: 1))
                }
                .buttonStyle(.plain)
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("网关地址")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(textPrimary)
                TextField(placeholderAddressHint, text: $addressInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .submitLabel(.next)
                    .font(.system(size: 13, design: .monospaced))
                    .padding(.horizontal, 12)
                    .frame(height: 44)
                    .background(bgSurface, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(borderHairline, lineWidth: 1))
                    .onChange(of: addressInput) { _, newValue in
                        scheduleProbe(for: newValue)
                    }

                if isProbing {
                    HStack(spacing: 6) {
                        ProgressView()
                            .scaleEffect(0.7)
                        Text("正在探测网关状态…")
                            .font(.system(size: 12))
                            .foregroundStyle(textSecondary)
                    }
                    .padding(.top, 2)
                } else if let probe = probeResult {
                    HStack(spacing: 6) {
                        Circle()
                            .fill(probe.reachable && probe.isAccountsV2 ? statusPositive : statusError)
                            .frame(width: 7, height: 7)
                        Text(probe.statusSummary)
                            .font(.system(size: 12))
                            .foregroundStyle(probe.reachable && probe.isAccountsV2 ? statusPositive : statusError)
                            .lineLimit(2)
                    }
                    .padding(.top, 2)
                }
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("备用地址（选填）")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(textSecondary)
                TextField(placeholderFallbackHint, text: $fallbackInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .submitLabel(.go)
                    .onSubmit {
                        submitConnect()
                    }
                    .font(.system(size: 13, design: .monospaced))
                    .padding(.horizontal, 12)
                    .frame(height: 44)
                    .background(bgSurface, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(borderHairline, lineWidth: 1))
            }

            Button {
                submitConnect()
            } label: {
                Text("连接并进入登录")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(accentTextOnFill)
                    .frame(maxWidth: .infinity)
                    .frame(height: 48)
                    .background(accentTeal, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            .buttonStyle(.plain)
            .disabled(addressInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            .opacity(addressInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? 0.45 : 1)
        }
        .padding(16)
        .background(bgSurface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(borderHairline, lineWidth: 1))
    }

    private var savedHostsSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("已保存的主机")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(textSecondary)
                .padding(.horizontal, 4)

            VStack(spacing: 0) {
                ForEach(Array(store.profiles.enumerated()), id: \.element.id) { index, profile in
                    let isActive = profile.id == store.activeProfileID
                    HStack(alignment: .top, spacing: 12) {
                        Button {
                            store.selectProfile(profile.id)
                            onDismiss?()
                        } label: {
                            HStack(alignment: .top, spacing: 12) {
                                Circle()
                                    .fill(isActive ? statusPositive : textMuted)
                                    .frame(width: 9, height: 9)
                                    .padding(.top, 5)
                                VStack(alignment: .leading, spacing: 5) {
                                    HStack(spacing: 6) {
                                        Text(profile.name)
                                            .font(.system(size: 15, weight: .medium))
                                            .foregroundStyle(textPrimary)
                                            .lineLimit(1)
                                        if isActive {
                                            Text("当前")
                                                .font(.system(size: 11, weight: .medium))
                                                .foregroundStyle(accentTeal)
                                                .padding(.horizontal, 7)
                                                .padding(.vertical, 2)
                                                .background(accentTeal.opacity(0.12), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                                        }
                                    }
                                    Text(profile.primaryURL)
                                        .font(.system(size: 12, design: .monospaced))
                                        .foregroundStyle(textSecondary)
                                        .lineLimit(1)
                                    if let fallback = profile.fallbackURL {
                                        Text("备用：\(fallback)")
                                            .font(.system(size: 11, design: .monospaced))
                                            .foregroundStyle(textMuted)
                                            .lineLimit(1)
                                    }
                                    if let user = profile.loggedInUsername, !user.isEmpty {
                                        HStack(spacing: 5) {
                                            Image(systemName: "person")
                                                .font(.system(size: 11, weight: .medium))
                                                .foregroundStyle(textSecondary)
                                            Text("已登录 · \(user)")
                                                .font(.system(size: 11, weight: .medium))
                                                .foregroundStyle(textSecondary)
                                        }
                                        .padding(.horizontal, 8)
                                        .padding(.vertical, 4)
                                        .background(bgFog, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                                        .overlay(RoundedRectangle(cornerRadius: 6, style: .continuous).stroke(borderHairline, lineWidth: 1))
                                        .padding(.top, 2)
                                    } else {
                                        Text("未登录")
                                            .font(.system(size: 11, weight: .medium))
                                            .foregroundStyle(textMuted)
                                    }
                                }
                                Spacer()
                            }
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)

                        Button {
                            store.removeProfile(profile.id)
                        } label: {
                            Image(systemName: "trash")
                                .font(.system(size: 14))
                                .foregroundStyle(textMuted)
                                .frame(width: 40, height: 40)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 14)

                    if index < store.profiles.count - 1 {
                        Divider().background(borderHairline)
                    }
                }
            }
            .background(bgSurface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(borderHairline, lineWidth: 1))
        }
    }

    private var utilitiesSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("工作台维护")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(textSecondary)
                .padding(.horizontal, 4)

            VStack(spacing: 0) {
                Button {
                    store.triggerReload()
                    onDismiss?()
                } label: {
                    HStack(spacing: 10) {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(textPrimary)
                        Text("重新加载桌面工作台")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(textPrimary)
                        Spacer()
                    }
                    .padding(.horizontal, 14)
                    .frame(height: 46)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if let nextFallback = store.nextFallbackEndpoint() {
                    Divider().background(borderHairline).padding(.leading, 38)
                    Button {
                        store.switchEndpoint(to: nextFallback)
                        onDismiss?()
                    } label: {
                        HStack(spacing: 10) {
                            Image(systemName: "arrow.triangle.2.circlepath")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundStyle(accentTeal)
                            VStack(alignment: .leading, spacing: 2) {
                                Text("切换到备用线路")
                                    .font(.system(size: 14, weight: .medium))
                                    .foregroundStyle(textPrimary)
                                Text(nextFallback)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundStyle(textSecondary)
                                    .lineLimit(1)
                            }
                            Spacer()
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }

                Divider().background(borderHairline).padding(.leading, 38)

                Button {
                    clearWebCaches()
                } label: {
                    HStack(spacing: 10) {
                        Image(systemName: "sparkles")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(cacheCleared ? accentTeal : textSecondary)
                        Text(cacheCleared ? "已清理静态资源缓存" : "清理静态资源缓存（保留登录态）")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(cacheCleared ? accentTeal : textPrimary)
                        Spacer()
                    }
                    .padding(.horizontal, 14)
                    .frame(height: 46)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
            .background(bgSurface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(borderHairline, lineWidth: 1))
        }
    }

    private func showToast(_ message: String, isError: Bool) {
        withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
            floatingToast = NativeTopToastItem(message: message, isError: isError)
        }
    }

    private func dismissToast() {
        guard floatingToast != nil else { return }
        withAnimation(.easeOut(duration: 0.2)) {
            floatingToast = nil
        }
    }

    private func scheduleProbe(for raw: String) {
        probeTask?.cancel()
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let parsed = PairingLinkParser.parseGatewayURL(trimmed) else {
            isProbing = false
            probeResult = nil
            return
        }
        probeTask = Task {
            try? await Task.sleep(nanoseconds: 450_000_000)
            guard !Task.isCancelled else { return }
            isProbing = true
            let result = await GatewayProber.probe(baseURL: parsed.primaryURL)
            guard !Task.isCancelled else { return }
            isProbing = false
            probeResult = result
        }
    }

    private func submitConnect() {
        let trimmedPrimary = addressInput.trimmingCharacters(in: .whitespacesAndNewlines)
        if PairingLinkParser.isRetiredPairingScheme(trimmedPrimary) {
            showToast("二维码配对已在 v2.0 下线，请输入 http(s) 网关地址或局域网 IP", isError: true)
            return
        }
        guard let parsed = PairingLinkParser.parseGatewayURL(trimmedPrimary) else {
            let sep = ":" + "//"
            showToast("无法解析该网关地址，请输入 https\(sep) 域名或局域网 IP:端口", isError: true)
            return
        }

        let trimmedFallback = fallbackInput.trimmingCharacters(in: .whitespacesAndNewlines)
        var resolvedFallback: String? = nil
        if !trimmedFallback.isEmpty {
            guard let parsedFallback = PairingLinkParser.parseGatewayURL(trimmedFallback) else {
                showToast("备用地址格式无效，请检查后重试", isError: true)
                return
            }
            resolvedFallback = parsedFallback.primaryURL
        }

        if let probe = probeResult, probe.baseURL == parsed.primaryURL, probe.isLegacyV1 {
            showToast("检测到旧版 v1 网关，请先升级电脑端 aggy 至 v2.0.0+", isError: true)
            return
        }

        let matchedProbe = (probeResult?.baseURL == parsed.primaryURL && probeResult?.isAccountsV2 == true) ? probeResult : nil
        dismissToast()
        store.connectHost(
            primaryURL: parsed.primaryURL,
            fallbackURL: resolvedFallback,
            name: matchedProbe?.gatewayName ?? parsed.name,
            gatewayID: matchedProbe?.gatewayID ?? parsed.gatewayID,
            verified: matchedProbe?.gatewayID != nil
        )
        addressInput = ""
        fallbackInput = ""
        probeResult = nil
        onDismiss?()
    }

    private func clearWebCaches() {
        let types: Set<String> = [
            WKWebsiteDataTypeDiskCache,
            WKWebsiteDataTypeMemoryCache,
            WKWebsiteDataTypeFetchCache,
            WKWebsiteDataTypeOfflineWebApplicationCache
        ]
        WKWebsiteDataStore.default().removeData(ofTypes: types, modifiedSince: .distantPast) {
            Task { @MainActor in
                cacheCleared = true
                showToast("已清理静态资源缓存（保留登录态）", isError: false)
                store.triggerReload()
            }
        }
    }
}
