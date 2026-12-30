import SwiftUI

struct ContentView: View {
    @ObservedObject var store: GatewayStore
    @Binding var showHostManager: Bool
    @Binding var showQRScanner: Bool

    @Environment(\.colorScheme) private var systemColorScheme
    @State private var webTheme: WebThemeUpdate?
    @State private var loadProgress: Double = 0
    @State private var isLoading = false
    @State private var loadError: String?
    @State private var showQRPhotoPicker = false
    @State private var webScanAttempt: UUID?
    @State private var qrDelivery: WebQRDelivery?
    @State private var toast: NativeTopToastItem?

    private var backdropColor: Color {
        if let hex = webTheme?.backgroundHex, let parsed = Color(hex: hex) {
            return parsed
        }
        if (webTheme?.isDark ?? (systemColorScheme == .dark)) {
            return Color(red: 0.055, green: 0.059, blue: 0.071)
        }
        return Color(red: 0.98, green: 0.98, blue: 0.98)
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
                    qrDelivery: qrDelivery?.attempt == attempt ? qrDelivery : nil,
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
                    onOpenQRScanner: {
                        webScanAttempt = attempt
                        showQRScanner = true
                    },
                    onPickQRPhoto: {
                        webScanAttempt = attempt
                        showQRPhotoPicker = true
                    },
                    onPairCodeConsumed: { attempt, pageURL, gatewayID in
                        store.completePairing(attempt: attempt, pageURL: pageURL, gatewayID: gatewayID)
                    },
                    canDeliver: { attempt, pageURL, gatewayID in
                        store.reloadToken == attempt &&
                            PairingLinkParser.sameOrigin(pageURL, store.buildLaunchURL()) &&
                            store.canDeliverNotificationToActiveGateway(gatewayID: gatewayID)
                    },
                    onError: { message in
                        toast = NativeTopToastItem(message: message, isError: true)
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
                    onOpenScanner: { showQRScanner = true },
                    onPickQRPhoto: { showQRPhotoPicker = true },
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
        .sheet(isPresented: $showHostManager) {
            GatewaySetupView(
                store: store,
                isModal: true,
                onOpenScanner: {
                    showHostManager = false
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        showQRScanner = true
                    }
                },
                onPickQRPhoto: {
                    showHostManager = false
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        showQRPhotoPicker = true
                    }
                },
                onDismiss: { showHostManager = false }
            )
            .presentationDragIndicator(.visible)
        }
        .fullScreenCover(isPresented: $showQRScanner, onDismiss: { webScanAttempt = nil }) {
            QRScannerSheet { [webScanAttempt] scanned in
                handleScannedQR(scanned, attempt: webScanAttempt)
            }
        }
        .sheet(isPresented: $showQRPhotoPicker, onDismiss: { webScanAttempt = nil }) {
            QRPhotoPickerSheet { [webScanAttempt] result in
                switch result {
                case .success(let scanned):
                    handleScannedQR(scanned, attempt: webScanAttempt)
                case .failure(let error):
                    let msg = error.localizedDescription
                    if webScanAttempt == store.reloadToken, store.activeProfile != nil {
                        qrDelivery = WebQRDelivery(attempt: store.reloadToken, code: nil, errorMessage: msg)
                    } else {
                        toast = NativeTopToastItem(message: msg, isError: true)
                    }
                }
            }
        }
    }

    private func handleScannedQR(_ raw: String, attempt: UUID?) {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        if let attempt, attempt != store.reloadToken { return }

        let isCode = PairingLinkParser.isBareScanCode(trimmed)
        if !isCode, let parsed = PairingLinkParser.parse(trimmed) {
            // A complete URI starts its own pairing attempt even if two
            // gateways share a hostname or this endpoint is a fallback.
            qrDelivery = nil
            loadError = nil
            store.connect(parsed: parsed)
        } else if isCode, attempt != nil, store.activeProfile != nil {
            // Bare pairing code scanned while already on a gateway pairing page.
            qrDelivery = WebQRDelivery(attempt: store.reloadToken, code: trimmed, errorMessage: nil)
        } else {
            toast = NativeTopToastItem(message: "无法识别该配对二维码，请扫描电脑端 aggy pair 生成的二维码", isError: true)
        }
    }

    private func offlineOverlay() -> some View {
        let isDark = webTheme?.isDark ?? false
        let cardBg = isDark ? Color(red: 0.082, green: 0.09, blue: 0.11) : Color.white
        let border = isDark ? Color.white.opacity(0.1) : Color(red: 0.894, green: 0.894, blue: 0.906)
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
                            .foregroundStyle(.white)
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
                        Text("切换主机 / 重新扫码")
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
            .background(cardBg, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).stroke(border, lineWidth: 1))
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
