import SwiftUI

struct ContentView: View {
    @ObservedObject var store: GatewayStore
    @Binding var showHostManager: Bool

    @Environment(\.colorScheme) private var systemColorScheme
    @State private var webTheme: WebThemeUpdate?
    @State private var loadProgress: Double = 0
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var toast: NativeTopToastItem?

    private var backdropColor: Color {
        if let hex = webTheme?.backgroundHex, let parsed = Color(hex: hex) {
            return parsed
        }
        if (webTheme?.isDark ?? (systemColorScheme == .dark)) {
            return Color(red: 0.043, green: 0.047, blue: 0.055) // #0B0C0E
        }
        return Color(red: 0.98, green: 0.98, blue: 0.98) // #FAFAFA
    }

    var body: some View {
        ZStack {
            backdropColor.ignoresSafeArea()

            if let launchURL = store.buildLaunchURL() {
                let attempt = store.reloadToken
                DesktopWorkbenchWebView(
                    url: launchURL,
                    reloadToken: attempt,
                    verifiedGatewayID: store.activeProfile?.verifiedGatewayID,
                    allowedHosts: store.currentAllowedHosts,
                    hasLoadError: loadError != nil,
                    onThemeChanged: { update in
                        webTheme = update
                    },
                    onProgressChanged: { progress in
                        guard store.reloadToken == attempt else { return }
                        loadProgress = progress
                    },
                    onLoadingChanged: { loading in
                        guard store.reloadToken == attempt else { return }
                        isLoading = loading
                        if loading {
                            loadError = nil
                        }
                    },
                    onLoadSucceeded: { store.recordLoadSuccess(attempt: attempt) },
                    onLoadFailed: { message in
                        guard store.reloadToken == attempt, !store.tryAutomaticFallback(attempt: attempt) else { return }
                        loadError = message
                        toast = NativeTopToastItem(message: message, isError: true)
                    },
                    onOpenHostManager: {
                        showHostManager = true
                    },
                    onAuthSessionChanged: { attemptID, pageURL, gatewayID, gatewayName, username, authenticated in
                        store.recordAuthSession(
                            attempt: attemptID,
                            pageURL: pageURL,
                            gatewayID: gatewayID,
                            gatewayName: gatewayName,
                            username: username,
                            authenticated: authenticated
                        )
                    },
                    canDeliver: { attemptID, pageURL, gatewayID in
                        store.reloadToken == attemptID &&
                            PairingLinkParser.sameOrigin(pageURL, store.buildLaunchURL()) &&
                            store.canDeliverNotificationToActiveGateway(gatewayID: gatewayID)
                    },
                    onToast: { message, isError in
                        toast = NativeTopToastItem(message: message, isError: isError)
                    }
                )
                .id(attempt)
                .ignoresSafeArea(.container)
                .onChange(of: store.reloadToken) { _, _ in
                    loadError = nil
                }

                if isLoading && loadProgress > 0 && loadProgress < 0.98 {
                    VStack(spacing: 0) {
                        GeometryReader { geo in
                            Rectangle()
                                .fill(Color(red: 0.059, green: 0.463, blue: 0.431))
                                .frame(width: geo.size.width * max(0.08, loadProgress), height: 2)
                                .animation(.easeOut(duration: 0.2), value: loadProgress)
                        }
                        .frame(height: 2)
                        Spacer()
                    }
                }

                if loadError != nil {
                    offlineOverlay()
                }
            } else {
                GatewaySetupView(
                    store: store,
                    isModal: false,
                    onDismiss: nil
                )
            }
        }
        .overlay(alignment: .top) {
            NativeTopFloatingToastBanner(
                toast: toast,
                isDark: webTheme?.isDark ?? (systemColorScheme == .dark),
                onDismiss: { toast = nil }
            )
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.86), value: toast)
        .onChange(of: store.retiredLinkNotice) { _, notice in
            guard let notice, !notice.isEmpty else { return }
            toast = NativeTopToastItem(message: notice, isError: true)
            store.clearRetiredLinkNotice()
        }
        .sheet(isPresented: $showHostManager) {
            GatewaySetupView(
                store: store,
                isModal: true,
                onDismiss: { showHostManager = false }
            )
            .presentationDragIndicator(.visible)
        }
    }

    private func offlineOverlay() -> some View {
        let isDark = webTheme?.isDark ?? (systemColorScheme == .dark)
        let cardBg = isDark ? Color(red: 0.078, green: 0.082, blue: 0.098) : Color.white
        let border = isDark ? Color.white.opacity(0.09) : Color(red: 0.894, green: 0.894, blue: 0.906)
        let titleColor = isDark ? Color(red: 0.957, green: 0.957, blue: 0.961) : Color(red: 0.094, green: 0.094, blue: 0.106)
        let subColor = isDark ? Color(red: 0.631, green: 0.631, blue: 0.667) : Color(red: 0.322, green: 0.322, blue: 0.357)
        let teal = isDark ? Color(red: 0.176, green: 0.831, blue: 0.749) : Color(red: 0.059, green: 0.463, blue: 0.431)

        return ZStack {
            backdropColor.opacity(0.96).ignoresSafeArea()
            VStack(spacing: 16) {
                Image(systemName: "wifi.exclamationmark")
                    .font(.system(size: 32, weight: .light))
                    .foregroundStyle(subColor)

                VStack(spacing: 6) {
                    Text("无法连接到桌面网关")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(titleColor)
                    if let currentURL = store.currentBaseURLString {
                        Text(currentURL)
                            .font(.system(size: 12, design: .monospaced))
                            .foregroundStyle(subColor)
                    }
                }

                VStack(spacing: 10) {
                    Button {
                        loadError = nil
                        store.triggerReload()
                    } label: {
                        Text("重新连接")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(isDark ? Color(red: 0.043, green: 0.047, blue: 0.055) : .white)
                            .frame(maxWidth: .infinity)
                            .frame(height: 44)
                            .background(teal, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                    .buttonStyle(.plain)

                    if let fallback = store.nextFallbackEndpoint() {
                        Button {
                            loadError = nil
                            store.switchEndpoint(to: fallback)
                        } label: {
                            Text("切换备用地址")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundStyle(titleColor)
                                .frame(maxWidth: .infinity)
                                .frame(height: 42)
                                .background(cardBg, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                                .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(border, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                    }

                    Button {
                        showHostManager = true
                    } label: {
                        Text("切换主机 / 管理网关")
                            .font(.system(size: 13, weight: .medium))
                            .foregroundStyle(subColor)
                            .frame(maxWidth: .infinity)
                            .frame(height: 38)
                    }
                    .buttonStyle(.plain)
                }
                .padding(.top, 4)
            }
            .padding(24)
            .frame(maxWidth: 340)
            .background(cardBg, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).stroke(border, lineWidth: 1))
            .padding(.horizontal, 24)
        }
    }
}

private extension Color {
    init?(hex: String) {
        var cleaned = hex.trimmingCharacters(in: .whitespacesAndNewlines)
        if cleaned.hasPrefix("#") {
            cleaned.removeFirst()
        }
        guard cleaned.count == 6, let value = UInt64(cleaned, radix: 16) else {
            return nil
        }
        let r = Double((value >> 16) & 0xFF) / 255.0
        let g = Double((value >> 8) & 0xFF) / 255.0
        let b = Double(value & 0xFF) / 255.0
        self.init(red: r, green: g, blue: b)
    }
}
