import SwiftUI
import UIKit

/// 设备配对鉴权弹窗（Onyx v2：安全通道条 + 扫码配对英雄卡 + 手动配对凭据卡）。
public struct ManualPairingSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii

    public var onPair: (PairingInfo) -> Void

    @State private var quickCredential: String = ""
    @State private var host: String = ""
    @State private var port: String = "58900"
    @State private var code: String = ""
    @State private var ssl: Bool = false
    @State private var showAdvancedFields: Bool = false
    @State private var showCameraScanner: Bool = false
    @State private var parsedPairingInfo: PairingInfo? = nil
    @State private var parsedSnapshot: (host: String, port: String, code: String, ssl: Bool)? = nil
    @State private var errorMessage: String? = nil

    public init(onPair: @escaping (PairingInfo) -> Void) {
        self.onPair = onPair
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: String(localized: "设备配对鉴权"),
                showBottomDivider: true,
                onDismiss: { dismiss() }
            )

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    // 1. 安全通道状态条
                    OnyxGroupedCard(padding: 13) {
                        HStack(spacing: 10) {
                            Image(systemName: "checkmark.shield")
                                .font(OnyxFont.sans(OnyxFont.md, weight: .medium))
                                .foregroundColor(OnyxTheme.inkPrimary)
                            Text("本地免配对 / E2EE 端到端加密")
                                .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.inkPrimary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Spacer(minLength: 6)
                            OnyxMonochromeBadge(
                                String(localized: "安全通道就绪"),
                                tone: .semantic(OnyxTheme.success),
                                dotColor: OnyxTheme.success
                            )
                        }
                    }

                    // 2. 扫码英雄卡
                    OnyxGroupedCard(padding: 20) {
                        VStack(spacing: 14) {
                            ZStack {
                                RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                                    .fill(OnyxTheme.frame)
                                    .frame(width: 56, height: 56)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: radii.sheetCardRadius, style: .continuous)
                                            .stroke(OnyxTheme.border, lineWidth: 0.8)
                                    )
                                Image(systemName: "qrcode")
                                    .font(OnyxFont.sans(24, weight: .regular))
                                    .foregroundColor(OnyxTheme.inkPrimary)
                            }

                            VStack(spacing: 6) {
                                Text("扫描桌面端配对二维码")
                                    .font(OnyxFont.sans(OnyxFont.lg, weight: .semibold))
                                    .foregroundColor(OnyxTheme.inkPrimary)

                                HStack(spacing: 5) {
                                    Text("在电脑终端运行")
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                    OnyxMonochromeBadge("agy pair", tone: .muted, isCapsule: false, isMonospaced: true)
                                    Text("获取临时一次性配对码")
                                        .font(OnyxFont.sans(OnyxFont.sm))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                }
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                            }

                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                showCameraScanner = true
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: "camera")
                                        .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    Text("打开相机扫码")
                                }
                            }
                            .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                            .padding(.top, 2)
                        }
                        .frame(maxWidth: .infinity)
                    }

                    // 3. 手动输入配对凭据
                    VStack(alignment: .leading, spacing: 0) {
                        OnyxSectionHeader(String(localized: "手动输入配对凭据"))

                        OnyxGroupedCard(padding: 16) {
                            VStack(alignment: .leading, spacing: 12) {
                                Text("配对码或配对链接")
                                    .font(OnyxFont.sans(OnyxFont.base, weight: .medium))
                                    .foregroundColor(OnyxTheme.inkPrimary)

                                HStack(spacing: 8) {
                                    TextField("agy://pair?code=... 或 6 位配对码", text: $quickCredential)
                                        .font(OnyxFont.mono(OnyxFont.compact))
                                        .foregroundColor(OnyxTheme.inkPrimary)
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .onChange(of: quickCredential) { _, newVal in
                                            if PairingService.shared.extractPairingURI(from: newVal) != nil {
                                                parseAndPopulate(from: newVal)
                                            } else {
                                                code = newVal
                                            }
                                        }

                                    PasteButton(payloadType: String.self) { strings in
                                        handlePastedPayloads(strings)
                                    }
                                    .labelStyle(.titleOnly)
                                    .buttonBorderShape(.roundedRectangle(radius: radii.fieldRadius))
                                    .controlSize(.small)
                                    .tint(OnyxTheme.inkPrimary)
                                }
                                .padding(.leading, 12)
                                .padding(.trailing, 8)
                                .padding(.vertical, 8)
                                .background(
                                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                        .fill(OnyxTheme.frame)
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                        .stroke(OnyxTheme.border, lineWidth: 0.85)
                                )

                                // 可展开直连地址选项
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    withAnimation(.spring(response: 0.26, dampingFraction: 0.86)) {
                                        showAdvancedFields.toggle()
                                    }
                                } label: {
                                    HStack(spacing: 6) {
                                        Text("自定义网关地址与端口")
                                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                        Spacer()
                                        if !host.isEmpty {
                                            Text("\(host):\(port)")
                                                .font(OnyxFont.mono(OnyxFont.xs))
                                                .foregroundColor(OnyxTheme.inkSecondary)
                                                .lineLimit(1)
                                        }
                                        Image(systemName: "chevron.right")
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                            .foregroundColor(OnyxTheme.inkMuted)
                                            .rotationEffect(.degrees(showAdvancedFields ? 90 : 0))
                                    }
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)

                                if showAdvancedFields {
                                    VStack(alignment: .leading, spacing: 10) {
                                        OnyxHairlineDivider()

                                        VStack(alignment: .leading, spacing: 5) {
                                            Text("网关 IP 或域名 (Host)")
                                                .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                                .foregroundColor(OnyxTheme.inkMuted)
                                            HStack(spacing: 8) {
                                                Image(systemName: "network")
                                                    .font(OnyxFont.sans(OnyxFont.compact))
                                                    .foregroundColor(OnyxTheme.inkMuted)
                                                    .frame(width: 18)
                                                TextField("例如 192.168.1.100 或 [2408:...]", text: $host)
                                                    .font(OnyxFont.mono(OnyxFont.compact))
                                                    .textInputAutocapitalization(.never)
                                                    .autocorrectionDisabled()
                                                    .onChange(of: host) { _, newVal in
                                                        if PairingService.shared.extractPairingURI(from: newVal) != nil {
                                                            parseAndPopulate(from: newVal)
                                                        }
                                                    }
                                                if !host.isEmpty {
                                                    Button { host = "" } label: {
                                                        Image(systemName: "xmark.circle.fill")
                                                            .foregroundColor(OnyxTheme.inkMuted)
                                                    }
                                                    .buttonStyle(.plain)
                                                }
                                            }
                                            .onyxInputField(verticalPadding: 9, horizontalPadding: 11)
                                        }

                                        HStack(spacing: 10) {
                                            VStack(alignment: .leading, spacing: 5) {
                                                Text("端口号 (Port)")
                                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                                    .foregroundColor(OnyxTheme.inkMuted)
                                                HStack(spacing: 6) {
                                                    TextField("58900", text: $port)
                                                        .font(OnyxFont.mono(OnyxFont.compact))
                                                        .keyboardType(.numberPad)
                                                        .textInputAutocapitalization(.never)
                                                        .autocorrectionDisabled()
                                                    if !port.isEmpty && port != "58900" {
                                                        Button("重置") { port = "58900" }
                                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                                            .foregroundColor(OnyxTheme.primary)
                                                    }
                                                }
                                                .onyxInputField(verticalPadding: 9, horizontalPadding: 11)
                                            }

                                            VStack(alignment: .leading, spacing: 5) {
                                                Text("HTTPS / SSL")
                                                    .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                                                    .foregroundColor(OnyxTheme.inkMuted)
                                                HStack {
                                                    Text(ssl ? String(localized: "开启") : String(localized: "关闭"))
                                                        .font(OnyxFont.sans(OnyxFont.compact))
                                                        .foregroundColor(OnyxTheme.inkSecondary)
                                                    Spacer()
                                                    Toggle("", isOn: $ssl)
                                                        .labelsHidden()
                                                        .tint(OnyxTheme.inkPrimary)
                                                }
                                                .padding(.horizontal, 10)
                                                .padding(.vertical, 5)
                                                .background(
                                                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                                        .fill(OnyxTheme.frame)
                                                )
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: radii.sheetControlRadius, style: .continuous)
                                                        .stroke(OnyxTheme.border, lineWidth: 0.85)
                                                )
                                            }
                                            .frame(width: 132)
                                        }
                                    }
                                    .transition(.opacity.combined(with: .move(edge: .top)))
                                }

                                if isFormValid {
                                    Button(action: submitManualPairing) {
                                        Text("验证并绑定设备")
                                    }
                                    .buttonStyle(OnyxPrimaryButtonStyle(compact: false, fullWidth: true))
                                } else {
                                    Button(action: submitManualPairing) {
                                        Text("验证并绑定设备")
                                    }
                                    .buttonStyle(OnyxSecondaryButtonStyle(compact: false, fullWidth: true))
                                    .disabled(!canAttemptSubmit)
                                }
                            }
                        }
                    }

                    // 4. 底部安全存储说明
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "lock")
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .padding(.top, 2)
                        Text("设备密钥仅存储于本机安全存储区，可随时在设置中一键解绑。")
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 4)
                }
                .padding(.horizontal, 16)
                .padding(.top, 14)
                .padding(.bottom, 28)
            }
            .modifier(DisableScrollEdgeEffectIfAvailable())
        }
        .onyxSheetSurface()
        .sheet(isPresented: $showCameraScanner) {
            QRScannerView { info in
                showCameraScanner = false
                dismiss()
                onPair(info)
            }
        }
        .alert("输入错误", isPresented: Binding(
            get: { errorMessage != nil },
            set: { if !$0 { errorMessage = nil } }
        )) {
            Button("好", role: .cancel) {}
        } message: {
            Text(errorMessage ?? "")
        }
        .presentationDetents([.large])
    }

    private var effectiveCode: String {
        let trimmedCode = code.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedCode.isEmpty { return trimmedCode }
        return quickCredential.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var isFormValid: Bool {
        if parsedPairingInfo != nil { return true }
        return !host.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !effectiveCode.isEmpty
    }

    private var canAttemptSubmit: Bool {
        !quickCredential.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isFormValid
    }

    private func handlePastedPayloads(_ strings: [String]) {
        let combined = strings.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !combined.isEmpty else {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            errorMessage = String(localized: "剪贴板中未找到有效的配对链接（需包含 agy://pair）")
            return
        }
        if let extracted = PairingService.shared.extractPairingURI(from: combined) {
            handleQuickPair(from: extracted)
        } else {
            quickCredential = combined
            code = combined
            showAdvancedFields = true
        }
    }

    private func handleQuickPair(from uri: String) {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        switch PairingService.shared.parsePairingURI(uri) {
        case .success(let info):
            dismiss()
            onPair(info)
        case .failure(let err):
            errorMessage = err.localizedDescription
        }
    }

    private func parseAndPopulate(from uri: String) {
        switch PairingService.shared.parsePairingURI(uri) {
        case .success(let info):
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            let portStr = String(info.port)
            self.parsedPairingInfo = info
            self.parsedSnapshot = (host: info.host, port: portStr, code: info.code, ssl: info.ssl)
            self.host = info.host
            self.port = portStr
            self.code = info.code
            self.ssl = info.ssl
            self.showAdvancedFields = true
        case .failure:
            break
        }
    }

    private func submitManualPairing() {
        let rawCred = quickCredential.trimmingCharacters(in: .whitespacesAndNewlines)
        if let extracted = PairingService.shared.extractPairingURI(from: rawCred) {
            handleQuickPair(from: extracted)
            return
        }

        let trimmedHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedCode = effectiveCode
        let parsedPort = Int(port.trimmingCharacters(in: .whitespacesAndNewlines)) ?? 58900

        guard !trimmedHost.isEmpty else {
            showAdvancedFields = true
            errorMessage = String(localized: "请输入网关 IP 或域名，或直接粘贴完整的 agy://pair 配对链接")
            return
        }
        guard !trimmedCode.isEmpty else {
            errorMessage = String(localized: "请输入配对码")
            return
        }

        UIImpactFeedbackGenerator(style: .medium).impactOccurred()

        if let parsed = parsedPairingInfo,
           let snap = parsedSnapshot,
           trimmedHost == snap.host,
           String(parsedPort) == snap.port,
           trimmedCode == snap.code,
           ssl == snap.ssl {
            dismiss()
            onPair(parsed)
            return
        }

        let info = PairingInfo.fromManualInput(
            rawHost: trimmedHost,
            rawPort: parsedPort,
            rawCode: trimmedCode,
            ssl: ssl
        )

        dismiss()
        onPair(info)
    }
}
