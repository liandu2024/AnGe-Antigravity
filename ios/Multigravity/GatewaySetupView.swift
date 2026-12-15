import SwiftUI
import UIKit
import WebKit

struct GatewaySetupView: View {
    @ObservedObject var store: GatewayStore
    let isModal: Bool
    let onOpenScanner: () -> Void
    let onPickQRPhoto: () -> Void
    let onDismiss: (() -> Void)?

    @Environment(\.colorScheme) private var colorScheme
    @State private var addressInput = ""
    @State private var pairCodeInput = ""
    @State private var errorMessage: String?
    @State private var cacheCleared = false

    private var bgBase: Color {
        colorScheme == .dark ? Color(red: 0.055, green: 0.059, blue: 0.071) : Color(red: 0.98, green: 0.98, blue: 0.98)
    }

    private var bgSurface: Color {
        colorScheme == .dark ? Color(red: 0.082, green: 0.09, blue: 0.11) : .white
    }

    private var borderHairline: Color {
        colorScheme == .dark ? Color.white.opacity(0.1) : Color(red: 0.894, green: 0.894, blue: 0.906)
    }

    private var textPrimary: Color {
        colorScheme == .dark ? Color(red: 0.957, green: 0.957, blue: 0.961) : Color(red: 0.094, green: 0.094, blue: 0.106)
    }

    private var textSecondary: Color {
        colorScheme == .dark ? Color(red: 0.631, green: 0.631, blue: 0.667) : Color(red: 0.322, green: 0.322, blue: 0.357)
    }

    private var accentTeal: Color {
        colorScheme == .dark ? Color(red: 0.176, green: 0.831, blue: 0.749) : Color(red: 0.059, green: 0.463, blue: 0.431)
    }

    private var primaryButtonBg: Color {
        colorScheme == .dark ? Color(red: 0.957, green: 0.957, blue: 0.961) : Color(red: 0.094, green: 0.094, blue: 0.106)
    }

    private var primaryButtonFg: Color {
        colorScheme == .dark ? Color(red: 0.094, green: 0.094, blue: 0.106) : .white
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    headerSection
                    scanPrimaryButton
                    manualConnectCard

                    if !store.profiles.isEmpty {
                        savedHostsSection
                    }

                    if isModal && store.activeProfile != nil {
                        utilitiesSection
                    }
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 20)
                .frame(maxWidth: 560)
                .frame(maxWidth: .infinity)
            }
            .background(bgBase.ignoresSafeArea())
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
    }

    private var headerSection: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 10) {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(primaryButtonBg)
                    .frame(width: 34, height: 34)
                    .overlay(
                        Image(systemName: "desktopcomputer")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundStyle(primaryButtonFg)
                    )
                VStack(alignment: .leading, spacing: 2) {
                    Text("AnGe-Gravity")
                        .font(.system(size: 20, weight: .bold))
                        .foregroundStyle(textPrimary)
                    Text("桌面端工作台 · 原生客户端")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(textSecondary)
                }
            }
            Text("扫码或输入电脑网关地址，直接以原生全屏模式运行完整 Desktop PWA 工作台。")
                .font(.system(size: 13))
                .foregroundStyle(textSecondary)
                .padding(.top, 4)
        }
    }

    private var scanPrimaryButton: some View {
        VStack(spacing: 10) {
            Button {
                errorMessage = nil
                onOpenScanner()
            } label: {
                HStack(spacing: 12) {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(primaryButtonFg.opacity(0.12))
                        .frame(width: 38, height: 38)
                        .overlay(
                            Image(systemName: "qrcode.viewfinder")
                                .font(.system(size: 18, weight: .semibold))
                        )
                    VStack(alignment: .leading, spacing: 2) {
                        Text("扫描配对二维码")
                            .font(.system(size: 15, weight: .semibold))
                        Text("识别电脑端 agy pair 二维码")
                            .font(.system(size: 12))
                            .opacity(0.72)
                    }
                    Spacer()
                    Image(systemName: "chevron.right")
                        .font(.system(size: 13, weight: .semibold))
                        .opacity(0.65)
                }
                .foregroundStyle(primaryButtonFg)
                .padding(.horizontal, 14)
                .frame(height: 62)
                .background(primaryButtonBg, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            }
            .buttonStyle(.plain)

            Button {
                errorMessage = nil
                onPickQRPhoto()
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: "photo")
                        .font(.system(size: 15, weight: .medium))
                    Text("从相册识别二维码")
                        .font(.system(size: 14, weight: .medium))
                }
                .foregroundStyle(textPrimary)
                .frame(maxWidth: .infinity)
                .frame(height: 44)
                .background(bgSurface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(borderHairline, lineWidth: 1))
            }
            .buttonStyle(.plain)
        }
    }

    private var manualConnectCard: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text("连接网关地址")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(textPrimary)
                Spacer()
                Button {
                    if let pasted = UIPasteboard.general.string?.trimmingCharacters(in: .whitespacesAndNewlines), !pasted.isEmpty {
                        addressInput = pasted
                        errorMessage = nil
                    }
                } label: {
                    Label("粘贴", systemImage: "doc.on.clipboard")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(accentTeal)
                }
                .buttonStyle(.plain)
            }

            VStack(alignment: .leading, spacing: 6) {
                Text("配对链接或地址")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(textSecondary)
                TextField("agy://pair?... 或 https://... 或 192.168.1.10:58900", text: $addressInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .font(.system(size: 14, design: .monospaced))
                    .padding(.horizontal, 12)
                    .frame(height: 44)
                    .background(bgBase, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(borderHairline, lineWidth: 1))
            }

            VStack(alignment: .leading, spacing: 6) {
                Text("配对码（选填）")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(textSecondary)
                TextField("已配对的网关可留空", text: $pairCodeInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .font(.system(size: 14, design: .monospaced))
                    .padding(.horizontal, 12)
                    .frame(height: 44)
                    .background(bgBase, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(borderHairline, lineWidth: 1))
            }

            if let errorMessage {
                Text(errorMessage)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Color(red: 0.725, green: 0.11, blue: 0.11))
            }

            Button {
                submitManualConnect()
            } label: {
                Text("进入工作台")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
                    .background(accentTeal, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            .buttonStyle(.plain)
            .disabled(addressInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            .opacity(addressInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? 0.45 : 1)
        }
        .padding(16)
        .background(bgSurface, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).stroke(borderHairline, lineWidth: 1))
    }

    private var savedHostsSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("已保存的主机")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(textSecondary)
                .padding(.horizontal, 2)

            VStack(spacing: 0) {
                ForEach(Array(store.profiles.enumerated()), id: \.element.id) { index, profile in
                    let isActive = profile.id == store.activeProfileID
                    HStack(spacing: 12) {
                        Button {
                            store.selectProfile(profile.id)
                            onDismiss?()
                        } label: {
                            HStack(spacing: 12) {
                                Circle()
                                    .fill(isActive ? accentTeal : borderHairline)
                                    .frame(width: 8, height: 8)
                                VStack(alignment: .leading, spacing: 3) {
                                    HStack(spacing: 6) {
                                        Text(profile.name)
                                            .font(.system(size: 14, weight: .semibold))
                                            .foregroundStyle(textPrimary)
                                            .lineLimit(1)
                                        if isActive {
                                            Text("当前")
                                                .font(.system(size: 11, weight: .semibold))
                                                .foregroundStyle(accentTeal)
                                                .padding(.horizontal, 6)
                                                .padding(.vertical, 2)
                                                .background(accentTeal.opacity(0.12), in: Capsule())
                                        }
                                    }
                                    Text(profile.primaryURL)
                                        .font(.system(size: 12, design: .monospaced))
                                        .foregroundStyle(textSecondary)
                                        .lineLimit(1)
                                    if let fallback = profile.fallbackURL {
                                        Text("备用：\(fallback)")
                                            .font(.system(size: 11, design: .monospaced))
                                            .foregroundStyle(textSecondary.opacity(0.8))
                                            .lineLimit(1)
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
                                .foregroundStyle(textSecondary)
                                .frame(width: 32, height: 32)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 12)

                    if index < store.profiles.count - 1 {
                        Divider().background(borderHairline).padding(.leading, 34)
                    }
                }
            }
            .background(bgSurface, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).stroke(borderHairline, lineWidth: 1))
        }
    }

    private var utilitiesSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("工作台维护")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(textSecondary)
                .padding(.horizontal, 2)

            VStack(spacing: 0) {
                Button {
                    store.triggerReload()
                    onDismiss?()
                } label: {
                    HStack {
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
                    Divider().background(borderHairline).padding(.leading, 40)
                    Button {
                        store.switchEndpoint(to: nextFallback)
                        onDismiss?()
                    } label: {
                        HStack {
                            Image(systemName: "arrow.triangle.2.circlepath")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundStyle(accentTeal)
                            VStack(alignment: .leading, spacing: 1) {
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

                Divider().background(borderHairline).padding(.leading, 40)

                Button {
                    clearWebCaches()
                } label: {
                    HStack {
                        Image(systemName: "sparkles")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(textSecondary)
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
            .background(bgSurface, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).stroke(borderHairline, lineWidth: 1))
        }
    }

    private func submitManualConnect() {
        guard let parsed = PairingLinkParser.parse(addressInput, overrideCode: pairCodeInput) else {
            errorMessage = "无法解析该地址，请输入 agy://pair 链接或 http(s):// 网关地址"
            return
        }
        errorMessage = nil
        store.connect(parsed: parsed)
        addressInput = ""
        pairCodeInput = ""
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
                store.triggerReload()
            }
        }
    }
}
